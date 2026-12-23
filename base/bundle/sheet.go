package bundle

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Source is what a run is staged from: a bundle, or a spreadsheet read into the same shape.
type Source interface {
	About() *Manifest
	Lines(object string, from int64, each func(n int64, l Line, err error) error) error
}

func (b *Bundle) About() *Manifest { return &b.Manifest }

// Spreadsheet is a CSV file, or an XLSX workbook, as a bundle: each sheet an object, each
// header a field whose type is judged from its values, each row a record. A row's id is its
// sheet's id column where there is one, and its row number where not.
type Spreadsheet struct {
	m      Manifest
	sheets map[string]*sheet
	how    How
}

type sheet struct {
	headers  []string
	ids      []int // the columns of a row's own id, the one it is kept by first
	dayFirst map[string]bool
	comma    map[string]bool
	rows     func(each func(row int64, cells []string) error) error
}

// How a sheet is read, by an app that reads one its own way.
type How struct {
	Folds    bool           // a header given again is the same field, with several values
	Zone     *time.Location // where a time is that doesn't say
	DayFirst bool           // what 5/12/2026 is, in a column whose every value could be either
	IDs      []string       // the headers of a row's own id, in small letters, the best first
	Picks    bool           // a column of a few words again and again is a choice of them
	Mostly   bool           // a column that is mostly days is one of days, what else is in it as it was
	Comma    bool           // 1,5 is a half more than one, as in a file split by semicolons
}

var UsualHow = How{IDs: []string{"id", "record id", "external id", "row id"}}

// NewSpreadsheet is one with no sheets yet, for a reader that adds them.
func NewSpreadsheet(m Manifest) *Spreadsheet {
	return &Spreadsheet{m: m, sheets: map[string]*sheet{}, how: UsualHow}
}

func (s *Spreadsheet) About() *Manifest { return &s.m }

// Call names a file's one sheet, and where it is from, by what its rows are and not by the file.
func (s *Spreadsheet) Call(name, source string) {
	was := s.m.Objects[0].Name
	s.sheets[name] = s.sheets[was]
	s.m.Objects[0].Name, s.m.Source = name, source
}

// Rows hands on a sheet's rows as they are written, its headers first.
func (s *Spreadsheet) Rows(sheet string, each func(row int64, cells []string) error) error {
	return s.sheets[sheet].rows(each)
}

const (
	mostColumns = 5000
	mostHeaders = 500
	mostRows    = 2_000_000
	mostRecord  = 16 << 20
	judged      = 2000 // values of a column read to judge its type
)

// Sheets reads a spreadsheet: name says which kind (.csv, .tsv, .txt or .xlsx). source is what
// its rows' keys start with, so a second run of the same file finds the first's records.
func Sheets(name, source string, r io.ReaderAt, size int64) (*Spreadsheet, error) {
	return UsualHow.Sheets(name, source, r, size)
}

func (how How) Sheets(name, source string, r io.ReaderAt, size int64) (*Spreadsheet, error) {
	s := NewSpreadsheet(Manifest{Version: Version, Source: source, Name: name})
	s.how = how
	ext := strings.ToLower(path.Ext(name))
	base := strings.TrimSuffix(path.Base(strings.ReplaceAll(name, `\`, "/")), path.Ext(name))
	switch ext {
	case ".csv", ".tsv", ".txt":
		open := func() io.Reader { return io.NewSectionReader(r, 0, size) }
		head := make([]byte, 4096)
		n, _ := r.ReadAt(head, 0)
		s.how.Comma = sniff(head[:n]) == ';'
		if err := s.Add(sheetName(base), func(each func(int64, []string) error) error { return ReadCSV(open(), each) }); err != nil {
			return nil, err
		}
	case ".xlsx", ".xlsm":
		book, err := openBook(r, size)
		if err != nil {
			return nil, err
		}
		for _, sh := range book.sheets {
			if err := s.Add(sheetName(sh.name), func(each func(int64, []string) error) error { return book.rows(sh, each) }); err != nil {
				return nil, err
			}
		}
		if len(s.m.Objects) == 0 {
			return nil, refuse("The workbook has no sheet with rows in it.")
		}
	default:
		return nil, refuse("Only a bundle (.zip), a CSV file or an Excel workbook (.xlsx) can be read. Save it as one of those.")
	}
	return s, nil
}

var notName = regexp.MustCompile(`[^A-Za-z0-9_. -]+`)

func sheetName(name string) string {
	name = strings.TrimSpace(notName.ReplaceAllString(name, " "))
	if len(name) > 80 {
		name = name[:80]
	}
	if name == "" || !objectFile.MatchString(name) {
		name = "Sheet"
	}
	return name
}

// Add reads a sheet once: its headers, how many rows, and the type each column's values have.
func (s *Spreadsheet) Add(name string, rows func(each func(int64, []string) error) error) error {
	for s.sheets[name] != nil {
		name += " 2"
	}
	sh := &sheet{rows: rows, dayFirst: map[string]bool{}, comma: map[string]bool{}}
	guess := map[string]*judge{}
	var fields []string
	var count int64
	err := rows(func(n int64, cells []string) error {
		at := map[string]bool{}
		if sh.headers == nil {
			if blank(cells) {
				return nil
			}
			sh.headers = headers(cells, s.how.Folds)
			for _, h := range sh.headers {
				if guess[h] == nil {
					guess[h], fields = &judge{how: s.how}, append(fields, h)
				}
			}
			if len(fields) > mostHeaders {
				return refuse("%s has %d columns; the most is %d.", name, len(fields), mostHeaders)
			}
			for _, id := range s.how.IDs {
				if i := slices.IndexFunc(sh.headers, func(h string) bool { return strings.EqualFold(h, id) }); i >= 0 {
					sh.ids = append(sh.ids, i)
				}
			}
			return nil
		}
		if blank(cells) {
			return nil
		}
		if count++; count > mostRows {
			return refuse("%s has more than %d rows. Split it into sheets of fewer.", name, mostRows)
		}
		for i, c := range cells {
			if i < len(sh.headers) && guess[sh.headers[i]].seen < judged && strings.TrimSpace(c) != "" {
				h := sh.headers[i]
				guess[h].see(c)
				guess[h].several, at[h] = guess[h].several || at[h], true
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if sh.headers == nil || count == 0 {
		if strings.HasSuffix(s.m.Name, ".xlsx") || strings.HasSuffix(s.m.Name, ".xlsm") {
			return nil
		}
		return refuse("%s has no rows under its headers.", name)
	}
	o := Object{Name: name, Label: name, Count: count}
	for _, h := range fields {
		f := Field{Name: h, Label: h, ID: slices.ContainsFunc(sh.ids, func(i int) bool { return sh.headers[i] == h })}
		f.Type, sh.dayFirst[h], f.Unsure = guess[h].kind()
		sh.comma[h] = guess[h].comma()
		if f.Empty = guess[h].seen == 0; s.how.Picks && f.Type == "text" && guess[h].again() {
			f.Type = "picklist"
			if guess[h].several {
				f.Type = "multi_picklist"
			}
		}
		o.Fields = append(o.Fields, f)
	}
	s.m.Objects, s.sheets[name] = append(s.m.Objects, o), sh
	return nil
}

// Headers are a header row's names, each made one of its own.
func Headers(cells []string) []string { return headers(cells, false) }

func headers(cells []string, fold bool) []string {
	out := make([]string, len(cells))
	seen := map[string]string{}
	for i, c := range cells {
		h := strings.Join(strings.Fields(strings.TrimPrefix(c, "\ufeff")), " ")
		if len(h) > 200 {
			h = h[:200]
		}
		if h == "" {
			h = "Column " + column(i)
		}
		if was := seen[strings.ToLower(h)]; was != "" && fold {
			out[i] = was
			continue
		}
		for base, n := h, 2; seen[strings.ToLower(h)] != ""; n++ {
			h = fmt.Sprintf("%s (%d)", base, n)
		}
		seen[strings.ToLower(h)], out[i] = h, h
	}
	return out
}

func column(i int) string {
	s := ""
	for i++; i > 0; i = (i - 1) / 26 {
		s = string(rune('A'+(i-1)%26)) + s
	}
	return s
}

func blank(cells []string) bool {
	for _, c := range cells {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

// Lines hands each row of a sheet on as a record: its id, and its cells by their headers.
// Dates are written as they are kept, whatever the sheet's own form was.
func (s *Spreadsheet) Lines(object string, from int64, each func(n int64, l Line, err error) error) error {
	sh := s.sheets[object]
	if sh == nil {
		return nil
	}
	types := map[string]string{}
	for _, o := range s.m.Objects {
		if o.Name == object {
			for _, f := range o.Fields {
				types[f.Name] = f.Type
			}
		}
	}
	how := func(h string) How {
		how := s.how
		how.DayFirst = sh.dayFirst[h]
		return how
	}
	first := true
	return sh.rows(func(row int64, cells []string) error {
		if first {
			first = blank(cells)
			return nil
		}
		if row < from || blank(cells) {
			return nil
		}
		l := Line{Fields: map[string]any{}}
		for _, i := range sh.ids {
			if i >= len(cells) || strings.TrimSpace(cells[i]) == "" {
				continue
			}
			if id := strings.TrimSpace(cells[i]); l.ID == "" {
				l.ID = id
			} else if id != l.ID {
				l.Also = append(l.Also, id)
			}
		}
		if l.ID == "" {
			l.ID = fmt.Sprint("row ", row)
		}
		for i, c := range cells {
			if c = strings.TrimSpace(c); c == "" || i >= len(sh.headers) {
				continue
			}
			h := sh.headers[i]
			switch types[h] {
			case "number":
				if sh.comma[h] {
					c = unmarked.Replace(c)
				}
			case "date":
				c = how(h).Day(c)
			case "datetime":
				c = how(h).Day(how(h).Moment(c))
			}
			switch had := l.Fields[h].(type) {
			case nil:
				l.Fields[h] = c
			case []any:
				l.Fields[h] = append(had, c)
			default:
				l.Fields[h] = []any{had, c}
			}
		}
		if len(l.ID) > 255 {
			return each(row, l, fmt.Errorf("row %d has an id over 255 characters", row))
		}
		return each(row, l, nil)
	})
}

// ReadCSV reads CSV rows, each numbered by the line of the file it starts on, whichever of comma, semicolon or tab it is split by.
func ReadCSV(r io.Reader, each func(int64, []string) error) error {
	in := bufio.NewReaderSize(r, 64<<10)
	head, _ := in.Peek(4096)
	head = bytes.TrimPrefix(head, []byte("\ufeff"))
	if !utf8.Valid(head[:max(0, len(head)-4)]) {
		return refuse("The file isn't text that can be read. Save it as CSV in UTF-8 and send that.")
	}
	if bytes.HasPrefix(head, []byte("\ufeff")) {
		in.Discard(3)
	}
	c := &capped{r: in}
	cr := csv.NewReader(c)
	cr.Comma = sniff(head)
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	cr.ReuseRecord = true
	for {
		cells, err := cr.Read()
		c.mark = c.read
		n, _ := cr.FieldPos(0)
		if err == io.EOF {
			return nil
		}
		var refusal *Refusal
		if errors.As(err, &refusal) {
			return err
		}
		if err != nil {
			return refuse("The file can't be read: %s. Save it again as CSV and send that.", tidy(err))
		}
		if len(cells) > mostColumns {
			return refuse("Line %d has %d columns; the most is %d.", n, len(cells), mostColumns)
		}
		if err := each(int64(n), cells); err != nil {
			return err
		}
	}
}

// capped stops a CSV row that runs on past what any row would: a quote never closed must not
// fill the memory.
type capped struct {
	r          io.Reader
	read, mark int64
}

func (c *capped) Read(p []byte) (int, error) {
	if c.read-c.mark > mostRecord {
		return 0, refuse("A row of the file runs on past 16 MB: a quote is never closed. Fix it, or save it again as CSV.")
	}
	n, err := c.r.Read(p)
	c.read += int64(n)
	return n, err
}

func sniff(head []byte) rune {
	line, _, _ := bytes.Cut(head, []byte("\n"))
	best, most := ',', 0
	for _, c := range []rune{',', ';', '\t'} {
		if n := bytes.Count(line, []byte(string(c))); n > most {
			best, most = c, n
		}
	}
	return best
}

// judge works out a column's type from its values: the narrowest one every value fits.
type judge struct {
	how                                        How
	seen, days, moments                        int
	notNumber, notBool, notEmail, notURL, long bool
	notComma, hasComma                         bool
	notMonthFirst, notDayFirst, two            bool
	said                                       map[string]bool
	several, wordy                             bool
}

const (
	fewWords  = 12
	shortWord = 60
)

func (j *judge) again() bool {
	return !j.wordy && len(j.said) > 0 && len(j.said) <= fewWords && j.seen >= 3*len(j.said)
}

var (
	emailLike = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	urlLike   = regexp.MustCompile(`^(https?://|www\.)\S+$`)
	// numberLike is a number as a sheet writes one: a sign, a dollar, thousands set off by commas.
	numberLike = regexp.MustCompile(`^[-+]?\$?(\d{1,3}(,\d{3})+|\d+)(\.\d+)?$`)
	// commaLike is one where the comma is the decimal mark, and thousands are set off by points or spaces.
	commaLike = regexp.MustCompile(`^[-+]?(\d{1,3}([. \x{a0}\x{202f}]\d{3})+|\d+)(,\d+)?$`)
	unmarked  = strings.NewReplacer(".", "", " ", "", "\u00a0", "", "\u202f", "", ",", ".")
)

func (j *judge) see(c string) {
	if c = strings.TrimSpace(c); c == "" {
		return
	}
	j.seen++
	j.notNumber = j.notNumber || !numberLike.MatchString(c)
	j.notComma, j.hasComma = j.notComma || !commaLike.MatchString(c), j.hasComma || strings.Contains(c, ",")
	reads := func(as func(How, string) (string, bool)) bool {
		month, day := j.how, j.how
		month.DayFirst, day.DayFirst = false, true
		one, monthFirst := as(month, c)
		other, dayFirst := as(day, c)
		if monthFirst || dayFirst {
			j.notMonthFirst, j.notDayFirst, j.two = j.notMonthFirst || !monthFirst, j.notDayFirst || !dayFirst, j.two || one != other
		}
		return monthFirst || dayFirst
	}
	if reads(How.day) {
		j.days++
	}
	if reads(How.moment) {
		j.moments++
	}
	l := strings.ToLower(c)
	j.notBool = j.notBool || !(l == "true" || l == "false" || l == "yes" || l == "no")
	j.notEmail = j.notEmail || !emailLike.MatchString(c)
	j.notURL = j.notURL || !urlLike.MatchString(c)
	j.long = j.long || utf8.RuneCountInString(c) > 255
	if j.said == nil {
		j.said = map[string]bool{}
	}
	if len(j.said) <= fewWords {
		j.said[c] = true
	}
	j.wordy = j.wordy || len(c) > shortWord
}

// comma is whether the column's numbers have a comma for their decimal mark. Where none has one, 1.250 stays the number it always was.
func (j *judge) comma() bool { return j.how.Comma && j.hasComma && !j.notComma }

func (j *judge) kind() (kind string, dayFirst, unsure bool) {
	days := !(j.notMonthFirst && j.notDayFirst)
	dayFirst = j.notMonthFirst || !j.notDayFirst && j.how.DayFirst
	unsure = j.two && !j.notMonthFirst && !j.notDayFirst
	switch {
	case j.seen == 0:
	case !j.notBool:
		return "checkbox", false, false
	case !j.notNumber, j.comma():
		return "number", false, false
	case days && j.days == j.seen:
		return "date", dayFirst, unsure
	case days && j.moments == j.seen:
		return "datetime", dayFirst, unsure
	case days && j.how.Mostly && 2*(j.days+j.moments) > j.seen:
		return map[bool]string{true: "datetime", false: "date"}[j.moments > 0], dayFirst, unsure
	case !j.notEmail:
		return "email", false, false
	case !j.notURL:
		return "url", false, false
	case j.long:
		return "long_text", false, false
	}
	return "text", false, false
}

var (
	dayForms   = []string{time.DateOnly, "2006/01/02", "2-Jan-2006", "2/Jan/06", "2/Jan/2006", "Jan 2, 2006", "2 Jan 2006", "January 2, 2006", "2.1.2006"}
	monthFirst = []string{"1/2/2006", "1/2/06"}
	dayFirst   = []string{"2/1/2006", "2/1/06"}
	clocks     = []string{" 15:04", " 15:04:05", " 3:04 PM", " 3:04:05 PM"}
	stamps     = []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04:05.000-0700", "2006-01-02T15:04:05-0700"}
)

func (h How) forms() []string {
	return slices.Concat(dayForms, map[bool][]string{true: dayFirst, false: monthFirst}[h.DayFirst])
}

func (h How) day(c string) (string, bool) {
	for _, f := range h.forms() {
		if t, err := time.Parse(f, c); err == nil {
			return t.Format(time.DateOnly), true
		}
	}
	return c, false
}

func (h How) moment(c string) (string, bool) {
	zone := h.Zone
	if zone == nil {
		zone = time.UTC
	}
	forms := slices.Clone(stamps)
	for _, day := range h.forms() {
		for _, clock := range clocks {
			forms = append(forms, day+clock)
		}
	}
	for _, f := range forms {
		if t, err := time.ParseInLocation(f, c, zone); err == nil {
			return t.UTC().Format("2006-01-02T15:04:05Z"), true
		}
	}
	return c, false
}

// Day is a day as it is kept, 2026-12-05, from the forms sheets use; anything else as it was.
func (h How) Day(c string) string { c, _ = h.day(c); return c }

// Moment is a time as it is kept, in UTC, from the forms sheets use; anything else as it was.
func (h How) Moment(c string) string { c, _ = h.moment(c); return c }

// serial is a spreadsheet's day number as a time: days since the last day of 1899 (or of
// 1903, in a workbook that says so), with Lotus's leap day of 1900 kept.
func serial(v float64, from1904 bool) (time.Time, bool) {
	if math.IsNaN(v) || v < 0 || v > 2958465 {
		return time.Time{}, false
	}
	base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	if from1904 {
		base = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	return base.Add(time.Duration(math.Round(v*86400)) * time.Second), true
}
