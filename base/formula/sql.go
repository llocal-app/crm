package formula

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// SQL gives the formula as one SQLite expression. column says what stands for a stored
// value: a column, or whatever the engine has joined up for it. An error only for a formula
// that uses ISNEW, ISCHANGED or PRIORVALUE, which has no SQL reading.
func (f *Formula) SQL(column func(Ref) string) (string, error) {
	return f.sql(reading{column: column})
}

// Whole is SQL for a formula that comes to nothing where a number it works with is blank, in place of taking that for zero.
func (f *Formula) Whole(column func(Ref) string) (string, error) {
	return f.sql(reading{column: column, whole: true})
}

func (f *Formula) sql(r reading) (string, error) {
	if f.before != "" {
		return "", &Error{Text: f.before + " has no reading in a query: it is worked out on the record being saved."}
	}
	return f.root.sql(r), nil
}

type reading struct {
	column func(Ref) string
	whole  bool
}

func (r reading) nz(x string) string {
	if r.whole {
		return x
	}
	return "coalesce(" + x + ", 0.0)"
}
func sz(x string) string { return "coalesce(" + x + ", '')" }
func bz(x string) string { return "coalesce(" + x + ", 0)" }

var sqlOps = map[op]string{opAdd: "+", opSub: "-", opMul: "*", opEq: "=", opLt: "<", opLe: "<=", opGt: ">", opGe: ">="}

func (n *node) sql(r reading) string {
	arg := func(i int) string { return n.args[i].sql(r) }
	switch n.op {
	case opLit:
		return n.lit
	case opField:
		if n.scale != 0 {
			return "(" + r.column(n.ref) + " / " + strconv.FormatFloat(n.scale, 'f', 1, 64) + ")"
		}
		return r.column(n.ref)
	case opUser:
		return ":user_" + n.name
	case opToday:
		return ":today"
	case opNow:
		return ":now"
	case opNeg:
		return "(-" + r.nz(arg(0)) + ")"
	case opNot:
		return "(NOT " + bz(arg(0)) + ")"
	case opAnd, opOr:
		var parts []string
		for i := range n.args {
			parts = append(parts, bz(arg(i)))
		}
		return "(" + strings.Join(parts, map[op]string{opAnd: " AND ", opOr: " OR "}[n.op]) + ")"
	case opAdd, opSub, opMul:
		return "(" + r.nz(arg(0)) + " " + sqlOps[n.op] + " " + r.nz(arg(1)) + ")"
	case opDiv:
		return "(" + r.nz(arg(0)) + " * 1.0 / nullif(" + r.nz(arg(1)) + ", 0.0))"
	case opJoin:
		return "(" + sz(arg(0)) + " || " + sz(arg(1)) + ")"
	case opDayDiff:
		return "(julianday(" + arg(0) + ") - julianday(" + arg(1) + "))"
	case opTimeDiff:
		return "((unixepoch(" + arg(0) + ") - unixepoch(" + arg(1) + ")) / 86400.0)"
	case opDays, opSeconds:
		k := r.nz(arg(1))
		if n.neg {
			k = "-" + k
		}
		if n.op == opDays {
			return "date(" + arg(0) + ", CAST(" + k + " AS INTEGER) || ' days')"
		}
		return "strftime('%Y-%m-%dT%H:%M:%SZ', unixepoch(" + arg(0) + ") + CAST(round(" + k + " * 86400.0) AS INTEGER), 'unixepoch')"
	case opEq, opNe, opLt, opLe, opGt, opGe:
		return n.compareSQL(r, n.op, arg(0), arg(1))
	case opIf:
		return "CASE WHEN " + bz(arg(0)) + " THEN " + arg(1) + " ELSE " + arg(2) + " END"
	case opCase:
		var b strings.Builder
		b.WriteString("CASE")
		x, last := arg(0), len(n.args)-1
		for i := 1; i < last; i += 2 {
			fmt.Fprintf(&b, " WHEN %s THEN %s", n.compareSQL(r, opEq, x, arg(i)), arg(i+1))
		}
		return b.String() + " ELSE " + arg(last) + " END"
	case opIsBlank:
		switch n.ct {
		case Text:
			return "(" + sz(arg(0)) + " = '')"
		case Checkbox:
			return "0"
		}
		return "(" + arg(0) + " IS NULL)"
	case opBlankValue:
		switch n.ct {
		case Text:
			return "CASE WHEN " + sz(arg(0)) + " = '' THEN " + arg(1) + " ELSE " + arg(0) + " END"
		case Checkbox:
			return bz(arg(0))
		}
		return "coalesce(" + arg(0) + ", " + arg(1) + ")"
	case opContains:
		return "(" + sz(arg(1)) + " = '' OR instr(" + sz(arg(0)) + ", " + sz(arg(1)) + ") > 0)"
	case opBegins:
		return "(substr(" + sz(arg(0)) + ", 1, length(" + sz(arg(1)) + ")) = " + sz(arg(1)) + " COLLATE BINARY)"
	case opLen:
		return "length(" + sz(arg(0)) + ")"
	case opLower:
		return "formula_lower(" + sz(arg(0)) + ")"
	case opText:
		switch n.ct {
		case Number:
			return "formula_text(" + arg(0) + ")"
		case DateTime:
			return "replace(" + arg(0) + ", 'T', ' ')"
		}
		return arg(0)
	case opIsPickval:
		return "(" + sz(arg(0)) + " = " + quote(n.v.s) + " COLLATE BINARY)"
	case opIncludes:
		return "(instr(';' || " + sz(arg(0)) + " || ';', " + quote(";"+n.v.s+";") + ") > 0)"
	case opRound:
		return "formula_round(" + r.nz(arg(0)) + ", " + strconv.FormatInt(n.v.i, 10) + ")"
	case opDateValue:
		if n.ct == Text {
			return "formula_datevalue(" + arg(0) + ")"
		}
		return "formula_day(" + arg(0) + ", :zone)"
	case opDate:
		return "formula_date(" + r.nz(arg(0)) + ", " + r.nz(arg(1)) + ", " + r.nz(arg(2)) + ")"
	case opYear:
		return "CAST(substr(" + arg(0) + ", 1, 4) AS INTEGER)"
	case opMonth:
		return "CAST(substr(" + arg(0) + ", 6, 2) AS INTEGER)"
	case opDay:
		return "CAST(substr(" + arg(0) + ", 9, 2) AS INTEGER)"
	case opAddMonths:
		return "formula_addmonths(" + arg(0) + ", " + r.nz(arg(1)) + ", :zone)"
	}
	panic(fmt.Sprintf("formula: op %d has no SQL reading", n.op))
}

func (n *node) compareSQL(r reading, o op, a, b string) string {
	if o == opNe {
		return "(NOT " + n.compareSQL(r, opEq, a, b) + ")"
	}
	switch n.ct {
	case Number:
		switch o {
		case opEq:
			return "(abs(" + r.nz(a) + " - " + r.nz(b) + ") < 5e-10)"
		case opLt:
			return "(" + r.nz(a) + " - " + r.nz(b) + " <= -5e-10)"
		case opLe:
			return "(" + r.nz(a) + " - " + r.nz(b) + " < 5e-10)"
		case opGt:
			return "(" + r.nz(b) + " - " + r.nz(a) + " <= -5e-10)"
		}
		return "(" + r.nz(b) + " - " + r.nz(a) + " < 5e-10)"
	case Text:
		return "(" + sz(a) + " " + sqlOps[o] + " " + sz(b) + " COLLATE BINARY)"
	case Checkbox:
		return "(" + bz(a) + " = " + bz(b) + ")"
	}
	return "coalesce(" + a + " " + sqlOps[o] + " " + b + ", 0)"
}

// SQLFunc is a function the SQL reading calls. The engine gives each to SQLite, as
// deterministic, before it opens the database. Values are int64, float64, string or nil.
type SQLFunc struct {
	Name string
	Args int
	Call func(args []any) (any, error)
}

func SQLFuncs() []SQLFunc {
	return []SQLFunc{
		{"formula_lower", 1, func(a []any) (any, error) {
			s, ok := a[0].(string)
			return text(ok, strings.ToLower(s), a[0])
		}},
		{"formula_text", 1, func(a []any) (any, error) {
			x, ok := float(a[0])
			return text(ok, textNumber(x), a[0])
		}},
		{"formula_round", 2, func(a []any) (any, error) {
			x, ok := float(a[0])
			p, okp := float(a[1])
			if a[0] == nil || !ok || !okp {
				return wrong(a[0], a[1])
			}
			return round(x, int(p)), nil
		}},
		{"formula_day", 2, func(a []any) (any, error) {
			s, ok := a[0].(string)
			z, err := sqlZone(a[1])
			if a[0] == nil || err != nil || !ok {
				return wrong(a[0], err)
			}
			t, ok := parseDateTime(s)
			return dateText(dayIn(t, z), ok), nil
		}},
		{"formula_datevalue", 1, func(a []any) (any, error) {
			s, ok := a[0].(string)
			if a[0] == nil || !ok {
				return wrong(a[0])
			}
			return dateText(parseDate(s)), nil
		}},
		{"formula_date", 3, func(a []any) (any, error) {
			y, ok1 := float(a[0])
			m, ok2 := float(a[1])
			d, ok3 := float(a[2])
			if slices.Contains(a, nil) {
				return nil, nil
			}
			if !ok1 || !ok2 || !ok3 {
				return wrong(a...)
			}
			return dateText(date(y, m, d)), nil
		}},
		{"formula_addmonths", 3, func(a []any) (any, error) {
			s, ok := a[0].(string)
			months, okm := float(a[1])
			z, err := sqlZone(a[2])
			if a[0] == nil || !ok || !okm || err != nil {
				return wrong(a[0], a[1], err)
			}
			if d, ok := parseDate(s); ok {
				return dateText(addMonthsDate(d, months)), nil
			}
			t, ok := parseDateTime(s)
			if !ok {
				return nil, nil
			}
			t, ok = addMonthsTime(t, months, z)
			if v := timeVal(t, ok); !v.null {
				return formatDateTime(v.i), nil
			}
			return nil, nil
		}},
	}
}

// text is a function's text result: NULL for NULL, an error for a value of the wrong kind.
func text(ok bool, s string, arg any) (any, error) {
	if arg == nil {
		return nil, nil
	}
	if !ok {
		return wrong(arg)
	}
	return s, nil
}

func dateText(d int64, ok bool) any {
	if v := dateVal(d, ok); !v.null {
		return formatDate(v.i)
	}
	return nil
}

func float(x any) (float64, bool) {
	switch v := x.(type) {
	case int64:
		return float64(v), true
	case float64:
		return v, true
	}
	return 0, false
}

func sqlZone(x any) (*time.Location, error) {
	name, _ := x.(string)
	return zone(name)
}

// wrong is NULL when the first value is NULL, and otherwise says what the function was given.
func wrong(args ...any) (any, error) {
	if args[0] == nil {
		return nil, nil
	}
	return nil, fmt.Errorf("a formula function was given %v", args)
}
