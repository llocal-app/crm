package formula

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Every example in docs/FORMULAS.md's "The examples" is worked out both ways on the sample records
// and must come to what the document says, so the document and the code cannot drift.
func TestDocumentExamples(t *testing.T) {
	doc := readDoc()
	rows := docTable(doc, "| # | For | Formula | Comes to |", 4)
	for _, h := range []string{"The next eight", "The last fourteen"} {
		rows = append(rows, docTable(doc[strings.Index(doc, h):], "| # |", 4)...)
	}
	if len(rows) != 34 {
		t.Fatalf("read %d examples, not 34", len(rows))
	}
	for _, row := range rows {
		n, what, src, answer := row[0], row[1], strings.Trim(row[2], "`"), row[3]
		at, object := examplePlace(n, what)
		t.Run(n, func(t *testing.T) {
			f, err := Parse(src, testCatalog, at)
			if err != nil {
				t.Fatalf("%s: %v", src, err)
			}
			want := exampleAnswer(answer)
			got, err := f.Eval(record(object, nil))
			if err != nil {
				t.Fatalf("%s: %v", src, err)
			}
			if !same(got, want) {
				t.Errorf("%s: %#v, and the document says %s", src, got, answer)
			}
			if inSQL, ok := sqlReading(t, f, object, nil, ben); ok && !same(inSQL, got) {
				t.Errorf("%s: the SQL reading gives %#v, Eval %#v", src, inSQL, got)
			} else if !ok && !strings.Contains(src, "ISCHANGED") && !strings.Contains(src, "ISNEW") {
				t.Errorf("%s has no SQL reading", src)
			}
		})
	}
}

// examplePlace reads where an example is used from what the document says it is for.
func examplePlace(n, what string) (Place, string) {
	object := "opportunity"
	if i, _ := strconv.Atoi(n); i >= 13 && i <= 22 || i == 34 {
		for _, w := range []struct{ word, object string }{{"line item", "opportunity_line_item"}, {"case", "case"},
			{"quote", "quote"}, {"lead", "lead"}, {"person", "lead"}, {"title", "lead"}} {
			if strings.Contains(what, w.word) {
				object = w.object
				break
			}
		}
	}
	at := Place{Object: object, User: true}
	switch {
	case strings.HasPrefix(what, "Validation") || strings.HasPrefix(what, "A flow's condition"):
		at.Gives, at.Before = Checkbox, true
	case strings.Contains(what, "filter") || strings.Contains(what, "SLA") || strings.Contains(what, "scoring") || strings.Contains(what, "flow step"):
		at.Gives, at.User = Checkbox, false
	}
	if m := regexp.MustCompile(`\((?:.*, )?(number|currency|percent|text|date)\)$`).FindStringSubmatch(what); m != nil {
		at.Gives = map[string]Type{"number": Number, "currency": Number, "percent": Number, "text": Text, "date": Date}[m[1]]
	}
	return at, object
}

// exampleAnswer reads "Comes to": a number, yes or no before any words after it, blank, or text.
func exampleAnswer(s string) any {
	if s == "two thirds, shown as 67%" {
		return 2.0 / 3
	}
	if x, err := strconv.ParseFloat(s, 64); err == nil {
		return x
	}
	for _, b := range []string{"true", "false"} {
		if s == b || strings.HasPrefix(s, b+":") || strings.HasPrefix(s, b+" ") {
			return b == "true"
		}
	}
	if s == "blank" {
		return nil
	}
	return s
}

// Formulas given with their answer in the document's prose: "`1 + 2 * 3` is 7,". The one
// that reads a field is said of "an opportunity with no amount".
func TestDocumentProse(t *testing.T) {
	found := regexp.MustCompile("`([^`]*[ (][^`]*)` is (-?[0-9.]+|true|false)[,.;]").FindAllStringSubmatch(readDoc(), -1)
	if len(found) < 6 {
		t.Fatalf("found %d formulas with answers in the prose", len(found))
	}
	for _, m := range found {
		f, err := Parse(m[1], testCatalog, Place{Object: "opportunity"})
		if err != nil {
			t.Fatalf("%s: %v", m[1], err)
		}
		got, err := f.Eval(record("opportunity", noAmount))
		want := exampleAnswer(strings.TrimSuffix(m[2], "."))
		if err != nil || !same(got, want) {
			t.Errorf("%s: %#v %v, and the document says %s", m[1], got, err, m[2])
		}
		if inSQL, _ := sqlReading(t, f, "opportunity", noAmount, ben); !same(inSQL, got) {
			t.Errorf("%s: the SQL reading gives %#v", m[1], inSQL)
		}
	}
	t.Logf("%d formulas from the prose", len(found))
}

var noAmount = map[string]any{"amount": nil}

// The refusals the document's table shows by example come with its sentences.
func TestDocumentRefusals(t *testing.T) {
	for src, want := range map[string]string{
		"1 ^ 2":                   "Character 3: ^ cannot be used in a formula.",
		"#":                       "Character 1: # cannot be used in a formula.",
		"{":                       "Character 1: { cannot be used in a formula.",
		"IF(TRUE, 1,)":            "Character 12: ) cannot come here.",
		"1 2":                     "Character 3: 2 cannot come here. After a value comes AND, OR, a comparison like = or >, a sign like + or &, or the end.",
		`StageName is "Won"`:      "Character 11: is cannot come here. After a value comes AND, OR, a comparison like = or >, a sign like + or &, or the end.",
		"1)":                      "Character 2: ) cannot come here: no bracket before it is open.",
		"1 < 2 < 3":               "Character 7: < cannot come here: join two comparisons with AND or OR, like Amount > 0 AND Amount < 100.",
		"Amount *":                "Nothing follows *: put a value or a field after it, or take it away.",
		"TODAY() - CreatedDate":   "- cannot be used between a date and a date and time. DATEVALUE() gives the day of a date and time.",
		`"5" + 1`:                 "+ cannot be used between text and a number. TEXT() turns a number into text.",
		"YEAR(CreatedDate)":       "YEAR: value 1 must be a date, and it is a date and time.",
		"MAX(1, 2)":               "MAX is not a function here.",
		"a.b.c.d":                 "a.b.c.d reaches too far: a formula follows two lookups at most.",
		"$Profile.Name":           "$Profile.Name is not available. $User.Id, $User.Name, $User.Email and $User.Roles are.",
		"ROUND(Amount, Seats__c)": "ROUND: its second value is a whole number from -9 to 9, written out.",
	} {
		_, err := Parse(src, testCatalog, Place{Object: "opportunity", User: true})
		if err == nil || !strings.HasSuffix(err.Error(), want) {
			t.Errorf("%s: %v, not %q", src, err, want)
		}
	}
}
