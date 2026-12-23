package bundle

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"time"
)

type entry struct {
	name, body string
	mode       fs.FileMode
}

func zipOf(t *testing.T, entries ...entry) *bytes.Reader {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if e.mode != 0 {
			h.SetMode(e.mode)
		}
		w, err := z.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(e.body))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(buf.Bytes())
}

const manifest = `{"version": 1, "source": "test:one", "users": [{"id": "u1", "name": "Erin Voss", "email": "erin@northwind.example"}],
	"objects": [{"name": "Account", "count": 3, "fields": [{"name": "Name", "type": "text"}, {"name": "Revenue", "type": "currency"}]}]}`

func open(t *testing.T, entries ...entry) (*Bundle, error) {
	t.Helper()
	r := zipOf(t, entries...)
	return Read(r, r.Size())
}

func TestABundleIsRead(t *testing.T) {
	b, err := open(t, entry{name: "manifest.json", body: manifest}, entry{name: "objects/Account.ndjson", body: `{"id": "a1", "fields": {"Name": "Granite Works", "Revenue": 12500.5}, "owner": "u1"}

{"id": "a2", "fields": {"Name": "Lou's"}} {"id": "a3"}
not json
{"fields": {"Name": "No id"}}
{"id": "a4", "fields": {"Name": "Last, with no newline"}}`}, entry{name: "files/a1/contract.pdf", body: "%PDF"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	err = b.Lines("Account", 1, func(n int64, l Line, err error) error {
		if err != nil {
			got = append(got, fmt.Sprint(n, " ", err))
		} else {
			got = append(got, fmt.Sprint(n, " ", l.ID, " ", l.Fields["Name"], " ", l.Fields["Revenue"]))
		}
		return nil
	})
	want := []string{"1 a1 Granite Works 12500.5", "3 line 3 isn't a record: something follows the record on the same line", "4 line 4 isn't a record: invalid character 'o' in literal null (expecting 'u')",
		"5 line 5 has no id", "6 a4 Last, with no newline <nil>"}
	if err != nil || strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the lines read:\n%s\nwant\n%s\n(%v)", strings.Join(got, "\n"), strings.Join(want, "\n"), err)
	}
	var from []int64
	b.Lines("Account", 5, func(n int64, _ Line, _ error) error { from = append(from, n); return nil })
	if fmt.Sprint(from) != "[5 6]" {
		t.Errorf("reading on from line 5 read %v", from)
	}
	rc, size, err := b.File("files/a1/contract.pdf")
	if err != nil || size != 4 {
		t.Fatalf("a file: %d %v", size, err)
	}
	rc.Close()
}

// Every way a zip can lie or climb out is refused before anything is read.
func TestAHostileBundleIsRefused(t *testing.T) {
	m := entry{name: "manifest.json", body: manifest}
	bomb := entry{name: "objects/Account.ndjson", body: strings.Repeat("0", 64<<20)}
	for want, entries := range map[string][]entry{
		"points outside it":             {m, {name: "../evil", body: "x"}},
		"points outside it ":            {m, {name: "/etc/passwd", body: "x"}},
		"points outside it  ":           {m, {name: "files/a/../../../x", body: "x"}},
		"points outside it   ":          {m, {name: `files\..\x`, body: "x"}},
		"points outside it    ":         {m, {name: "files/./x", body: "x"}},
		"a link or a device":            {m, {name: "files/link", body: "/etc/passwd", mode: fs.ModeSymlink | 0o777}},
		"twice":                         {m, {name: "files/a", body: "1"}, {name: "files/A", body: "2"}},
		"swells to":                     {m, bomb},
		"has no manifest.json":          {{name: "objects/Account.ndjson", body: "{}"}},
		"can't be read":                 {{name: "manifest.json", body: `{"version": 1, "source": "x"} {"more": 1}`}},
		"version 3 is the newest":       {{name: "manifest.json", body: `{"version": 9, "source": "x"}`}},
		"says no version":               {{name: "manifest.json", body: `{"source": "x"}`}},
		"needs a source":                {{name: "manifest.json", body: `{"version": 1}`}},
		"of the type":                   {{name: "manifest.json", body: `{"version": 1, "source": "x", "objects": [{"name": "A", "fields": [{"name": "F", "type": "blob"}]}]}`}},
		"doesn't say what it is":        {m, {name: "objects/Secret.ndjson", body: "{}"}},
		"names an object":               {{name: "manifest.json", body: `{"version": 1, "source": "x", "objects": [{"name": "../A", "fields": []}]}`}},
		"has a name no object can have": {m, {name: "objects/a;b.ndjson", body: "{}"}},
		"twice ":                        {{name: "manifest.json", body: `{"version": 1, "source": "x", "objects": [{"name": "A", "fields": []}, {"name": "A", "fields": []}]}`}},
	} {
		_, err := open(t, entries...)
		if _, ok := err.(*Refusal); !ok || !strings.Contains(err.Error(), strings.TrimSpace(want)) {
			t.Errorf("%q: %v", want, err)
		}
	}
	r := bytes.NewReader([]byte("PK\x03\x04 not really"))
	if _, err := Read(r, r.Size()); err == nil || !strings.Contains(err.Error(), "isn't a zip") {
		t.Errorf("a file that isn't a zip: %v", err)
	}
}

// A line too long to be a record is that line's problem, and the next is read.
func TestALongLineIsItsOwnProblem(t *testing.T) {
	long := `{"id": "big", "fields": {"Name": "` + strings.Repeat("x", MostLine) + `"}}`
	b, err := open(t, entry{name: "manifest.json", body: manifest}, entry{name: "objects/Account.ndjson", body: long + "\n" + `{"id": "after"}` + "\n"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	b.Lines("Account", 1, func(n int64, l Line, err error) error { got = append(got, fmt.Sprint(n, l.ID, err)); return nil })
	if strings.Join(got, "|") != "0line 1 is over 4 MB|2after<nil>" && strings.Join(got, "|") != "1line 1 is over 4 MB|2after<nil>" {
		t.Errorf("a long line: %v", got)
	}
}

func TestAWrittenBundleReadsBack(t *testing.T) {
	var buf bytes.Buffer
	w := NewWriter(&buf, time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC))
	if err := w.Object("account"); err != nil {
		t.Fatal(err)
	}
	w.Line(Line{ID: "7", Fields: map[string]any{"name": "Acme <&>"}, Owner: "1"})
	w.File("7/a.txt", strings.NewReader("hi"))
	if err := w.Close(Manifest{Source: "crm:x", Objects: []Object{{Name: "account", Count: 1, Fields: []Field{{Name: "name", Type: "text"}}}}}); err != nil {
		t.Fatal(err)
	}
	b, err := Read(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	b.Lines("account", 1, func(_ int64, l Line, err error) error {
		if err != nil || l.Fields["name"] != "Acme <&>" || l.Owner != "1" {
			t.Errorf("the line read back: %+v %v", l, err)
		}
		return nil
	})

	var csvs bytes.Buffer
	s := NewCSVs(&csvs, time.Now())
	s.Sheet("account", []string{"id", "name", "amount"})
	s.Row([]any{int64(7), "=HYPERLINK(\"x\")", int64(-5)})
	s.Close()
	z, _ := zip.NewReader(bytes.NewReader(csvs.Bytes()), int64(csvs.Len()))
	rc, _ := z.File[0].Open()
	var out bytes.Buffer
	out.ReadFrom(rc)
	if out.String() != "id,name,amount\n7,\"'=HYPERLINK(\"\"x\"\")\",-5\n" {
		t.Errorf("a CSV written: %q", out.String())
	}
}

func sheetOf(t *testing.T, name, body string) (*Spreadsheet, error) {
	t.Helper()
	r := strings.NewReader(body)
	return Sheets(name, "spreadsheet:"+name, r, r.Size())
}

func TestACSVIsASheet(t *testing.T) {
	s, err := sheetOf(t, "Leads.csv", "\ufeffFirst Name;Email;Created;Email;;Score\nDana;dana@acme.example;12/5/2026;d2@acme.example;x;12\n\n\"Lou\nPark\";lou@granite.example;1/3/2026;;;7,5\n")
	if err != nil {
		t.Fatal(err)
	}
	o := s.About().Objects[0]
	var fields []string
	for _, f := range o.Fields {
		fields = append(fields, f.Name+":"+f.Type)
	}
	if o.Name != "Leads" || o.Count != 2 || strings.Join(fields, " ") != "First Name:text Email:email Created:date Email (2):email Column E:text Score:number" {
		t.Errorf("the sheet: %s %d %v", o.Name, o.Count, fields)
	}
	var got []string
	s.Lines("Leads", 1, func(n int64, l Line, err error) error {
		got = append(got, fmt.Sprint(n, " ", l.ID, " ", l.Fields["First Name"], " ", l.Fields["Created"], " ", l.Fields["Score"], err))
		return nil
	})
	if strings.Join(got, "|") != "2 row 2 Dana 2026-12-05 12<nil>|4 row 4 Lou\nPark 2026-01-03 7.5<nil>" {
		t.Errorf("the rows: %q", got)
	}
	ids, _ := sheetOf(t, "People.csv", "ID,Name\n003A,Dana\n,Nobody\n")
	ids.Lines("People", 1, func(n int64, l Line, err error) error {
		if want := map[int64]string{2: "003A", 3: "row 3"}[n]; l.ID != want {
			t.Errorf("row %d's id is %q, want %q", n, l.ID, want)
		}
		return nil
	})
	for file, want := range map[string]string{"Price;Of\n1.250,50;a\n0,125;b\n": "1250.50 0.125 ", "Price;Of\n1250.50;a\n0.125;b\n": "1250.50 0.125 ", "Price,Of\n\"1,250\",a\n": "1,250 "} {
		got := ""
		if s, err := sheetOf(t, "Prices.csv", file); err != nil || s.About().Objects[0].Fields[0].Type != "number" {
			t.Errorf("%q isn't a sheet of numbers: %v", file, err)
		} else {
			s.Lines("Prices", 1, func(_ int64, l Line, _ error) error { got += fmt.Sprint(l.Fields["Price"], " "); return nil })
		}
		if got != want {
			t.Errorf("%q says %q, want %q", file, got, want)
		}
	}
	if _, err := sheetOf(t, "x.csv", "a,b\n\"never closed"+strings.Repeat("x\n", 9<<20)); err == nil || !strings.Contains(err.Error(), "never closed") {
		t.Errorf("a quote never closed: %v", err)
	}
	if _, err := sheetOf(t, "x.csv", "a,b\n"); err == nil || !strings.Contains(err.Error(), "no rows") {
		t.Errorf("headers alone: %v", err)
	}
	if _, err := sheetOf(t, "x.numbers", "a"); err == nil || !strings.Contains(err.Error(), "Save it as one of those") {
		t.Errorf("a kind it doesn't read: %v", err)
	}
	if _, err := sheetOf(t, "x.csv", "\xff\xfe\x00a\x00,\x00b"); err == nil || !strings.Contains(err.Error(), "UTF-8") {
		t.Errorf("a file that isn't UTF-8: %v", err)
	}
}

func workbook(t *testing.T, sheet string, extra ...entry) *bytes.Reader {
	return zipOf(t, append([]entry{
		{name: "[Content_Types].xml", body: `<Types/>`},
		{name: "xl/workbook.xml", body: `<?xml version="1.0"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Accounts" sheetId="1" r:id="rId1"/><sheet name="Chart" sheetId="2" r:id="rId9"/></sheets></workbook>`},
		{name: "xl/_rels/workbook.xml.rels", body: `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Target="worksheets/sheet1.xml"/><Relationship Id="rId9" Target="https://evil.example/x" TargetMode="External"/></Relationships>`},
		{name: "xl/sharedStrings.xml", body: `<sst><si><t>Name</t></si><si><t>Opened</t></si><si><r><t>Granite </t></r><r><t>Works</t></r><rPh><t>gr</t></rPh></si></sst>`},
		{name: "xl/styles.xml", body: `<styleSheet><numFmts><numFmt numFmtId="164" formatCode="&quot;Day&quot; yyyy-mm-dd"/><numFmt numFmtId="165" formatCode="[Red]0.00"/></numFmts><cellXfs><xf numFmtId="0"/><xf numFmtId="164"/><xf numFmtId="165"/><xf numFmtId="14"/></cellXfs></styleSheet>`},
		{name: "xl/worksheets/sheet1.xml", body: sheet},
	}, extra...)...)
}

func TestAnXLSXIsSheets(t *testing.T) {
	r := workbook(t, `<worksheet><sheetData>
		<row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c><c r="C1" t="inlineStr"><is><t>Paid</t></is></c><c r="D1" t="inlineStr"><is><t>Amount</t></is></c></row>
		<row r="3"><c r="A3" t="s"><v>2</v></c><c r="B3" s="1"><v>46361</v></c><c r="C3" t="b"><v>1</v></c><c r="D3" s="2"><v>1250.5</v></c></row>
		<row r="4"><c r="A4" t="inlineStr"><is><t>Lou</t></is></c><c r="C4" t="b"><v>0</v></c><c r="D4" t="e"><v>#DIV/0!</v></c></row>
	</sheetData></worksheet>`)
	s, err := Sheets("Book.xlsx", "spreadsheet:Book.xlsx", r, r.Size())
	if err != nil {
		t.Fatal(err)
	}
	if len(s.About().Objects) != 1 || s.About().Objects[0].Name != "Accounts" || s.About().Objects[0].Count != 2 {
		t.Fatalf("the workbook: %+v", s.About().Objects)
	}
	var got []string
	s.Lines("Accounts", 1, func(n int64, l Line, err error) error {
		got = append(got, fmt.Sprint(n, "|", l.Fields["Name"], "|", l.Fields["Opened"], "|", l.Fields["Paid"], "|", l.Fields["Amount"], err))
		return nil
	})
	if strings.Join(got, "\n") != "3|Granite Works|2026-12-05|true|1250.5<nil>\n4|Lou|<nil>|false|<nil> <nil>" {
		t.Errorf("the rows:\n%s", strings.Join(got, "\n"))
	}
	for want, sheet := range map[string]string{
		"DTD":                     `<?xml version="1.0"?><!DOCTYPE x [<!ENTITY a "aaaa">]><worksheet><sheetData><row><c t="inlineStr"><is><t>&a;</t></is></c></row></sheetData></worksheet>`,
		"type, z, is one":         `<worksheet><sheetData><row><c t="z"><v>1</v></c></row></sheetData></worksheet>`,
		"text the workbook":       `<worksheet><sheetData><row><c t="s"><v>99</v></c></row></sheetData></worksheet>`,
		"beyond column 500":       `<worksheet><sheetData><row><c r="ZZZ1" t="b"><v>1</v></c></row></sheetData></worksheet>`,
		"says it is a number and": `<worksheet><sheetData><row><c><v>nope</v></c></row></sheetData></worksheet>`,
	} {
		r := workbook(t, sheet)
		if _, err := Sheets("Book.xlsx", "x", r, r.Size()); err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "CSV") {
			t.Errorf("%s: %v", want, err)
		}
	}
	r = bytes.NewReader([]byte("\xd0\xcf\x11\xe0 an old .xls"))
	if _, err := Sheets("Old.xlsx", "x", r, r.Size()); err == nil || !strings.Contains(err.Error(), "Save each sheet as CSV") {
		t.Errorf("an old or locked workbook: %v", err)
	}
}
