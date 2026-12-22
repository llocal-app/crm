package bundle

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"path"
	"strconv"
	"strings"
)

// An XLSX workbook is a zip of XML: the workbook names its sheets, its relationships say
// which file each is, shared strings hold the text cells point at, and styles say which
// number cells are days. Only that much is read, with the standard library; anything a sheet
// holds that can't be read safely refuses the workbook with a sentence that says to send CSV.

const (
	mostSheetXML   = 512 << 20
	mostStrings    = 128 << 20
	mostSmallXML   = 16 << 20
	saveAsCSV      = " Save each sheet as CSV and send those."
	relationshipNS = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
)

type book struct {
	z        *zip.Reader
	files    map[string]*zip.File
	sheets   []bookSheet
	strings  []string
	dayStyle []bool
	from1904 bool
}

type bookSheet struct{ name, file string }

func openBook(r io.ReaderAt, size int64) (*book, error) {
	z, err := zip.NewReader(r, size)
	if err != nil {
		return nil, refuse("That isn't a workbook the CRM can read (it may be protected by a password, or an older .xls)." + saveAsCSV)
	}
	b := &book{z: z, files: map[string]*zip.File{}}
	for _, f := range z.File {
		if f.Mode().Type() != 0 && !f.Mode().IsDir() || f.UncompressedSize64 > ratioFrom && f.UncompressedSize64 > f.CompressedSize64*mostRatio {
			return nil, refuse("The workbook holds something that isn't a plain file, or swells past any workbook." + saveAsCSV)
		}
		b.files[strings.TrimPrefix(f.Name, "/")] = f
	}
	var wb struct {
		Pr struct {
			Date1904 string `xml:"date1904,attr"`
		} `xml:"workbookPr"`
		Sheets []struct {
			Name string `xml:"name,attr"`
			ID   string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := b.decode("xl/workbook.xml", mostSmallXML, &wb); err != nil {
		return nil, err
	}
	b.from1904 = wb.Pr.Date1904 == "1" || wb.Pr.Date1904 == "true"
	var rels struct {
		List []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
			Mode   string `xml:"TargetMode,attr"`
		} `xml:"Relationship"`
	}
	if err := b.decode("xl/_rels/workbook.xml.rels", mostSmallXML, &rels); err != nil {
		return nil, err
	}
	targets := map[string]string{}
	for _, r := range rels.List {
		if r.Mode == "External" {
			continue
		}
		t := r.Target
		if strings.HasPrefix(t, "/") {
			t = strings.TrimPrefix(t, "/")
		} else {
			t = path.Join("xl", t)
		}
		targets[r.ID] = path.Clean(t)
	}
	for _, s := range wb.Sheets {
		file := targets[s.ID]
		if b.files[file] == nil {
			continue // a chart sheet, or a sheet the workbook names and lacks
		}
		b.sheets = append(b.sheets, bookSheet{s.Name, file})
	}
	if b.files["xl/sharedStrings.xml"] != nil {
		if err := b.readStrings(); err != nil {
			return nil, err
		}
	}
	if b.files["xl/styles.xml"] != nil {
		if err := b.readStyles(); err != nil {
			return nil, err
		}
	}
	return b, nil
}

// open gives an XML file of the workbook to read, refusing one larger than most and any DTD:
// a workbook never needs one, and one is how entities are smuggled in.
func (b *book) open(name string, most int64) (*xml.Decoder, io.Closer, error) {
	f := b.files[name]
	if f == nil {
		return nil, nil, refuse("The workbook has no %s, so it can't be read."+saveAsCSV, path.Base(name))
	}
	if f.UncompressedSize64 > uint64(most) {
		return nil, nil, refuse("The workbook's %s is larger than the CRM reads (%d MB)."+saveAsCSV, path.Base(name), most>>20)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, nil, refuse("The workbook can't be opened: %s."+saveAsCSV, tidy(err))
	}
	d := xml.NewDecoder(io.LimitReader(rc, most))
	d.Strict = true
	return d, rc, nil
}

func (b *book) decode(name string, most int64, into any) error {
	d, rc, err := b.open(name, most)
	if err != nil {
		return err
	}
	defer rc.Close()
	for {
		t, err := token(d)
		if err == io.EOF {
			return refuse("The workbook's %s ends before it should."+saveAsCSV, path.Base(name))
		} else if err != nil {
			return err
		}
		if start, ok := t.(xml.StartElement); ok {
			if err := d.DecodeElement(into, &start); err != nil {
				return refuse("The workbook's %s can't be read: %s."+saveAsCSV, path.Base(name), tidy(err))
			}
			return nil
		}
	}
}

// token is the next piece of XML, io.EOF at the end, and a refusal for a DTD: a workbook
// never needs one, and one is how entities are smuggled in.
func token(d *xml.Decoder) (xml.Token, error) {
	t, err := d.Token()
	if err == io.EOF {
		return nil, err
	} else if err != nil {
		return nil, refuse("The workbook can't be read: %s."+saveAsCSV, tidy(err))
	}
	if dir, ok := t.(xml.Directive); ok && strings.HasPrefix(strings.ToUpper(strings.TrimSpace(string(dir))), "DOCTYPE") {
		return nil, refuse("The workbook carries a DTD, which the CRM doesn't read." + saveAsCSV)
	}
	return t, nil
}

// readStrings reads the shared strings: a cell of type s is an index into them. A string in
// pieces (rich text) is its pieces joined; its phonetic guide is left out.
func (b *book) readStrings() error {
	d, rc, err := b.open("xl/sharedStrings.xml", mostStrings)
	if err != nil {
		return err
	}
	defer rc.Close()
	var cur strings.Builder
	in, inT, phonetic := false, false, 0
	for {
		t, err := token(d)
		if err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
		switch t := t.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "si":
				in = true
				cur.Reset()
			case "rPh":
				phonetic++
			case "t":
				inT = true
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "si":
				in = false
				b.strings = append(b.strings, cur.String())
			case "rPh":
				phonetic--
			case "t":
				inT = false
			}
		case xml.CharData:
			if in && inT && phonetic == 0 {
				cur.Write(t)
			}
		}
	}
}

// readStyles finds which cell styles show a number as a day: the built-in day and time
// formats, and any custom format with a day, month or year in it outside quotes.
func (b *book) readStyles() error {
	var st struct {
		Formats []struct {
			ID   int    `xml:"numFmtId,attr"`
			Code string `xml:"formatCode,attr"`
		} `xml:"numFmts>numFmt"`
		Cells []struct {
			Format int `xml:"numFmtId,attr"`
		} `xml:"cellXfs>xf"`
	}
	if err := b.decode("xl/styles.xml", mostSmallXML, &st); err != nil {
		return err
	}
	custom := map[int]bool{}
	for _, f := range st.Formats {
		// What is quoted, escaped or in brackets ([Red], [$-409]) is shown as it is, not read as a day.
		var plain strings.Builder
		quoted, bracket, escaped := false, false, false
		for _, r := range strings.ToLower(f.Code) {
			switch {
			case escaped:
				escaped = false
			case r == '\\':
				escaped = true
			case r == '"':
				quoted = !quoted
			case quoted:
			case r == '[':
				bracket = true
			case r == ']':
				bracket = false
			case !bracket:
				plain.WriteRune(r)
			}
		}
		custom[f.ID] = strings.ContainsAny(plain.String(), "dy")
	}
	for _, x := range st.Cells {
		id := x.Format
		b.dayStyle = append(b.dayStyle, id >= 14 && id <= 22 || id >= 45 && id <= 47 || custom[id])
	}
	return nil
}

// rows reads a sheet a row at a time, its cells in their columns (one skipped is blank), each
// row numbered as the sheet numbers it.
func (b *book) rows(s bookSheet, each func(int64, []string) error) error {
	d, rc, err := b.open(s.file, mostSheetXML)
	if err != nil {
		return err
	}
	defer rc.Close()
	var row []string
	var n int64
	var col int
	var kind, style string
	var value strings.Builder
	inCell, inV, inT := false, false, false
	for {
		t, err := token(d)
		if err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
		switch t := t.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "row":
				row, col = row[:0], 0
				n++
				if r := attr(t, "r"); r != "" {
					if i, err := strconv.ParseInt(r, 10, 64); err == nil && i >= n {
						n = i
					}
				}
			case "c":
				inCell, kind, style = true, attr(t, "t"), attr(t, "s")
				value.Reset()
				if ref := attr(t, "r"); ref != "" {
					col = cellColumn(ref)
				}
				if col >= mostColumns {
					return refuse("%s has a cell beyond column %d, the most the CRM reads."+saveAsCSV, s.name, mostColumns)
				}
			case "v":
				inV = inCell
			case "t":
				inT = inCell && kind == "inlineStr"
			}
		case xml.CharData:
			if inV || inT {
				if value.Len()+len(t) > mostRecord {
					return refuse("%s has a cell over 16 MB."+saveAsCSV, s.name)
				}
				value.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "v":
				inV = false
			case "t":
				inT = false
			case "c":
				inCell = false
				text, err := b.cell(kind, style, value.String())
				if err != nil {
					return refuse("%s, cell %s%d: %s."+saveAsCSV, s.name, column(col), n, err.Error())
				}
				for len(row) < col {
					row = append(row, "")
				}
				row = append(row, text)
				col++
			case "row":
				if n > mostRows+1 {
					return refuse("%s has more than %d rows. Split it into sheets of fewer.", s.name, mostRows)
				}
				if err := each(n, row); err != nil {
					return err
				}
			case "sheetData":
				return nil
			}
		}
	}
}

// cell is a cell's value as text: its shared string, its inline text, yes or no, a day or a
// time where its style shows one, a number as written. An error cell is blank.
func (b *book) cell(kind, style, v string) (string, error) {
	switch kind {
	case "s":
		i, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || i < 0 || i >= len(b.strings) {
			return "", refuseText("it points at text the workbook doesn't have")
		}
		return b.strings[i], nil
	case "inlineStr", "str", "d":
		return v, nil
	case "b":
		return map[bool]string{true: "true", false: "false"}[strings.TrimSpace(v) == "1"], nil
	case "e":
		return "", nil
	case "", "n":
		if v == "" {
			return "", nil
		}
		x, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return "", refuseText("it says it is a number and isn't one")
		}
		if s, err := strconv.Atoi(style); err == nil && s >= 0 && s < len(b.dayStyle) && b.dayStyle[s] {
			t, ok := serial(x, b.from1904)
			if !ok {
				return "", refuseText("it is a day the CRM can't place")
			}
			if x == float64(int64(x)) {
				return t.Format("2006-01-02"), nil
			}
			return t.Format("2006-01-02T15:04:05Z"), nil
		}
		return strconv.FormatFloat(x, 'f', -1, 64), nil
	}
	return "", refuseText("its type, " + kind + ", is one the CRM doesn't read")
}

type refuseText string

func (r refuseText) Error() string { return string(r) }

func attr(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Local == name && (a.Name.Space == "" || a.Name.Space == relationshipNS) {
			return a.Value
		}
	}
	return ""
}

// cellColumn is a cell reference's column from 0: "C12" is 2.
func cellColumn(ref string) int {
	n := 0
	for _, r := range ref {
		if r < 'A' || r > 'Z' {
			break
		}
		n = n*26 + int(r-'A'+1)
		if n > mostColumns+1 {
			return mostColumns
		}
	}
	return n - 1
}
