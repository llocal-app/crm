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
}

type sheet struct {
	headers []string
	id      int // the id column, or -1
	rows    func(each func(row int64, cells []string) error) error
}

// NewSpreadsheet is one with no sheets yet, for a reader that adds them.
func NewSpreadsheet(m Manifest) *Spreadsheet {
	return &Spreadsheet{m: m, sheets: map[string]*sheet{}}
}

func (s *Spreadsheet) About() *Manifest { return &s.m }

// Rows hands on a sheet's rows as they are written, its headers first.
func (s *Spreadsheet) Rows(sheet string, each func(row int64, cells []string) error) error {
	return s.sheets[sheet].rows(each)
}

const (
	mostColumns = 500
	mostRows    = 2_000_000
	mostRecord  = 16 << 20
	judged      = 2000 // values of a column read to judge its type
)

// Sheets reads a spreadsheet: name says which kind (.csv, .tsv, .txt or .xlsx). source is what
// its rows' keys start with, so a second run of the same file finds the first's records.
func Sheets(name, source string, r io.ReaderAt, size int64) (*Spreadsheet, error) {
	s := NewSpreadsheet(Manifest{Version: Version, Source: source, Name: name})
	ext := strings.ToLower(path.Ext(name))
	base := strings.TrimSuffix(path.Base(strings.ReplaceAll(name, `\`, "/")), path.Ext(name))
	switch ext {
	case ".csv", ".tsv", ".txt":
		open := func() io.Reader { return io.NewSectionReader(r, 0, size) }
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
	sh := &sheet{id: -1, rows: rows}
	var guess []*judge
	var count int64
	err := rows(func(n int64, cells []string) error {
		if sh.headers == nil {
			if blank(cells) {
				return nil
			}
			sh.headers = Headers(cells)
			guess = make([]*judge, len(sh.headers))
			for i := range guess {
				guess[i] = &judge{}
			}
			for i, h := range sh.headers {
				if l := strings.ToLower(h); sh.id < 0 && (l == "id" || l == "record id" || l == "external id" || l == "row id") {
					sh.id = i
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
			if i < len(guess) && guess[i].seen < judged {
				guess[i].see(c)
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
	for i, h := range sh.headers {
		o.Fields = append(o.Fields, Field{Name: h, Label: h, Type: guess[i].kind(), ID: i == sh.id})
	}
	s.m.Objects, s.sheets[name] = append(s.m.Objects, o), sh
	return nil
}

// Headers are a header row's names, each made one of its own.
func Headers(cells []string) []string {
	out := make([]string, len(cells))
	seen := map[string]bool{}
	for i, c := range cells {
		h := strings.Join(strings.Fields(strings.TrimPrefix(c, "\ufeff")), " ")
		if len(h) > 200 {
			h = h[:200]
		}
		if h == "" {
			h = "Column " + column(i)
		}
		for base, n := h, 2; seen[strings.ToLower(h)]; n++ {
			h = fmt.Sprintf("%s (%d)", base, n)
		}
		seen[strings.ToLower(h)], out[i] = true, h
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
// Dates are written as the CRM writes them, whatever the sheet's own form was.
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
	first := true
	return sh.rows(func(row int64, cells []string) error {
		if first {
			first = blank(cells)
			return nil
		}
		if row < from || blank(cells) {
			return nil
		}
		l := Line{ID: fmt.Sprint("row ", row), Fields: map[string]any{}}
		if sh.id >= 0 && sh.id < len(cells) && strings.TrimSpace(cells[sh.id]) != "" {
			l.ID = strings.TrimSpace(cells[sh.id])
		}
		for i, c := range cells {
			if c = strings.TrimSpace(c); c == "" || i >= len(sh.headers) {
				continue
			}
			h := sh.headers[i]
			switch types[h] {
			case "date":
				c = day(c)
			case "datetime":
				c = moment(c)
			}
			l.Fields[h] = c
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
	seen                                                          int
	notNumber, notDay, notMoment, notBool, notEmail, notURL, long bool
	any                                                           bool
}

var (
	emailLike = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	urlLike   = regexp.MustCompile(`^(https?://|www\.)\S+$`)
	// numberLike is a number as a sheet writes one: a sign, a dollar, thousands set off by commas.
	numberLike = regexp.MustCompile(`^[-+]?\$?(\d{1,3}(,\d{3})+|\d+)(\.\d+)?$`)
)

func (j *judge) see(c string) {
	if c = strings.TrimSpace(c); c == "" {
		return
	}
	j.seen++
	j.any = true
	j.notNumber = j.notNumber || !numberLike.MatchString(c)
	j.notDay = j.notDay || day(c) == c && !isDay(c)
	j.notMoment = j.notMoment || moment(c) == c && !isMoment(c)
	l := strings.ToLower(c)
	j.notBool = j.notBool || !(l == "true" || l == "false" || l == "yes" || l == "no")
	j.notEmail = j.notEmail || !emailLike.MatchString(c)
	j.notURL = j.notURL || !urlLike.MatchString(c)
	j.long = j.long || utf8.RuneCountInString(c) > 255
}

func (j *judge) kind() string {
	switch {
	case !j.any:
		return "text"
	case !j.notBool:
		return "checkbox"
	case !j.notNumber:
		return "number"
	case !j.notDay:
		return "date"
	case !j.notMoment:
		return "datetime"
	case !j.notEmail:
		return "email"
	case !j.notURL:
		return "url"
	case j.long:
		return "long_text"
	}
	return "text"
}

func isDay(c string) bool {
	_, err := time.Parse(time.DateOnly, c)
	return err == nil
}

func isMoment(c string) bool {
	_, err := time.Parse(time.RFC3339, c)
	return err == nil
}

var dayForms = []string{time.DateOnly, "1/2/2006", "01/02/2006", "1/2/06", "2006/01/02", "2-Jan-2006", "Jan 2, 2006", "2 Jan 2006", "January 2, 2006"}

// day is a day as the CRM writes one, 2026-12-05, from the forms sheets use; anything else as it was.
func day(c string) string {
	for _, f := range dayForms {
		if t, err := time.Parse(f, c); err == nil {
			return t.Format(time.DateOnly)
		}
	}
	return c
}

var momentForms = []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05", "1/2/2006 15:04", "1/2/2006 3:04 PM", "2006-01-02 15:04"}

// moment is a time as the CRM writes one, in UTC, from the forms sheets use; anything else as it was.
func moment(c string) string {
	for _, f := range momentForms {
		if t, err := time.Parse(f, c); err == nil {
			return t.UTC().Format("2006-01-02T15:04:05Z")
		}
	}
	return c
}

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
