package formula

import (
	"strings"
	"testing"
)

// Whatever is typed, Parse and Eval never panic, and the work they do stays in proportion to the
// tokens Parse allows. The seeds run in the normal suite; go test -fuzz FuzzFormula ./formula/
// searches further.
func FuzzFormula(f *testing.F) {
	doc := readDoc()
	for _, h := range []string{"| # | For | Formula | Comes to |", "The next eight", "The last fourteen"} {
		for _, row := range docTable(doc[strings.Index(doc, h):], "| #", 4) {
			f.Add(strings.Trim(row[2], "`"))
		}
	}
	for _, s := range monsters() {
		f.Add(s)
	}
	for _, s := range []string{"", "(", ")", `"`, "'\\", "/*", "$", "$User.", "a.b.c.d", "1..2", "ROUND(1, -0)",
		"DATE(1e308, 1, 1)", "CloseDate + 99999999999999999999", "CreatedDate - 1/0", "ADDMONTHS(CloseDate, 1/0)",
		"TEXT(1000000000000000000000000000000 * 1000000000000000000000000000000)", "ROUND(1000000000000000000000, 9)",
		"Seats__c / (Seats__c - 40)", "\xff", "\"\xff\"", "IF(TRUE, IF(FALSE, NULL, NULL), NULL) = NULL"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		formula, err := Parse(src, fuzzCatalog, anywhere)
		if err != nil {
			if _, ok := err.(*Error); !ok {
				t.Fatalf("%q: a refusal that is not an *Error: %v", src, err)
			}
			return
		}
		if nodes := size(formula.root); nodes > maxTokens {
			t.Fatalf("%q became %d nodes", src, nodes)
		}
		on, reads := record("opportunity", nil), 0
		value := on.Value
		on.Value = func(r Ref) (any, error) {
			reads++
			v, err := value(r)
			if err != nil {
				return nil, nil
			}
			return v, nil
		}
		if _, err := formula.Eval(on); err != nil {
			t.Fatalf("%q: %v", src, err)
		}
		if reads > maxTokens {
			t.Fatalf("%q read %d values", src, reads)
		}
		if sql, _ := formula.SQL(func(r Ref) string { return r.String() }); len(sql) > 100*maxTokens {
			t.Fatalf("%q became %d bytes of SQL", src, len(sql))
		}
	})
}

func size(n *node) int {
	total := 1
	for _, a := range n.args {
		total += size(a)
	}
	return total
}

var fuzzCatalog = formulaCatalog(
	Field{Name: "margin__c", Custom: true, Type: Number, Formula: "Amount * 0.2"},
	Field{Name: "loop__c", Custom: true, Type: Number, Formula: "loop__c + 1"},
	Field{Name: "wide__c", Custom: true, Type: Number, Formula: strings.TrimSuffix(strings.Repeat("Margin__c + ", 400), " + ")},
)

// monsters are formulas pasted to stall a request: as long, as deep and as wide as allowed,
// and just over.
func monsters() []string {
	return []string{
		strings.Repeat("1+", 2499) + "1",
		strings.Repeat("!", 4996) + "TRUE",
		strings.Repeat("-", 4994) + "Amount",
		strings.Repeat("(", 100) + "1" + strings.Repeat(")", 100),
		strings.Repeat("IF(TRUE,", 100) + "1" + strings.Repeat(",0)", 100),
		strings.Repeat("(", 2500) + strings.Repeat(")", 2500),
		`"` + strings.Repeat("x", 4998) + `"`,
		strings.TrimSuffix(strings.Repeat(`LOWER(Name & Name) & `, 230), " & "),
		strings.TrimSuffix(strings.Repeat("wide__c + ", 400), " + "),
		"AND(" + strings.TrimSuffix(strings.Repeat("TRUE,", 999), ",") + ")",
		"CASE(1," + strings.Repeat("1,2,", 600) + "0)",
		strings.Repeat("/*", 2500),
		strings.Repeat(" ", 5001),
		strings.Repeat("é", 5000),
	}
}
