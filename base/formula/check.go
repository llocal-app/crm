package formula

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

type op int

const (
	opLit op = iota
	opField
	opUser
	opNeg
	opNot
	opAnd
	opOr
	opAdd
	opSub
	opMul
	opDiv
	opJoin
	opDays     // a Date and a number of days
	opSeconds  // a Date/Time and a number of days
	opDayDiff  // Date - Date
	opTimeDiff // Date/Time - Date/Time
	opEq
	opNe
	opLt
	opLe
	opGt
	opGe
	opIf
	opCase
	opIsBlank
	opBlankValue
	opContains
	opBegins
	opLen
	opLower
	opText
	opIsPickval
	opIncludes
	opRound
	opToday
	opNow
	opDateValue
	opDate
	opYear
	opMonth
	opDay
	opAddMonths
	opNew
	opChanged
	opPrior
)

// val is one value as it is worked out: a Number in n, Text in s, a Checkbox in b, a Date
// (days since 1970-01-01), a Date/Time (seconds since 1970) or an Id in i. A blank's other
// fields are zero, which is what a blank Number, Text and Checkbox are as an operand.
type val struct {
	n    float64
	s    string
	i    int64
	b    bool
	null bool
}

type node struct {
	op     op
	t      Type // what it gives; 0 for a NULL whose type nothing says yet
	ct     Type // what the values it compares, tests or turns into text are
	kind   Kind
	args   []*node
	ref    Ref     // what a field or PRIORVALUE reads
	stored Ref     // the stored field itself, which ISCHANGED compares
	own    bool    // a field named plainly, with no dot
	scale  float64 // a currency or percent field is divided by it
	v      val     // a literal's value; ISPICKVAL's and INCLUDES' text; ROUND's places in i
	lit    string  // a literal as SQL writes it
	quoted bool    // a literal written in quotes
	name   string  // a function's name; $User's field
	neg    bool    // a Date or Date/Time minus a number
}

var compares = map[string]op{"=": opEq, "==": opEq, "<>": opNe, "!=": opNe, "<": opLt, "<=": opLe, ">": opGt, ">=": opGe}

func (p *parser) binary(t token, a, b *node) (*node, error) {
	ta, tb := a.t, b.t
	switch {
	case ta == 0 && tb == 0 && (t.s == "&&" || t.s == "||"):
		ta, tb = Checkbox, Checkbox
	case ta == 0 && tb == 0 && (t.s == "*" || t.s == "/" || t.s == "-"):
		ta, tb = Number, Number
	case ta == 0 && tb == 0:
		ta, tb = Text, Text
	case tb == 0 && t.s == "+" && (ta == Date || ta == DateTime):
		tb = Number
	case tb == 0:
		tb = ta
	case ta == 0:
		ta = tb
	}
	a.t, b.t = ta, tb
	n := &node{args: []*node{a, b}, ct: ta}
	pair := func(x, y Type) bool { return ta == x && tb == y }
	switch t.s {
	case "&&", "||":
		if pair(Checkbox, Checkbox) {
			n.op, n.t = map[string]op{"&&": opAnd, "||": opOr}[t.s], Checkbox
		}
	case "&":
		if pair(Text, Text) {
			n.op, n.t = opJoin, Text
		}
	case "+", "-":
		n.neg = t.s == "-"
		switch {
		case pair(Number, Number):
			n.op, n.t = map[string]op{"+": opAdd, "-": opSub}[t.s], Number
		case pair(Text, Text) && t.s == "+":
			n.op, n.t = opJoin, Text
		case pair(Date, Number):
			n.op, n.t = opDays, Date
		case pair(DateTime, Number):
			n.op, n.t = opSeconds, DateTime
		case pair(Date, Date) && t.s == "-":
			n.op, n.t = opDayDiff, Number
		case pair(DateTime, DateTime) && t.s == "-":
			n.op, n.t = opTimeDiff, Number
		}
	case "*", "/":
		if pair(Number, Number) {
			n.op, n.t = map[string]op{"*": opMul, "/": opDiv}[t.s], Number
		}
	default:
		n.op = compares[t.s]
		if ta == tb && (n.op == opEq || n.op == opNe || ta != Checkbox && ta != ID) {
			n.t = Checkbox
		}
	}
	if n.t != 0 {
		return n, nil
	}
	text := fmt.Sprintf("%s cannot be used between %s and %s.", p.src[t.pos:t.end], words(ta), words(tb))
	switch {
	case pair(Text, Number) || pair(Number, Text):
		text += " TEXT() turns a number into text."
	case pair(Date, DateTime) || pair(DateTime, Date):
		text += " DATEVALUE() gives the day of a date and time."
	}
	return nil, errNear(p.src, t.pos, text)
}

// arity is how many values each function takes; -1 for any number.
var arity = map[string][2]int{
	"IF": {3, 3}, "CASE": {4, -1}, "AND": {1, -1}, "OR": {1, -1}, "NOT": {1, 1},
	"ISBLANK": {1, 1}, "BLANKVALUE": {2, 2}, "CONTAINS": {2, 2}, "BEGINS": {2, 2}, "LEN": {1, 1},
	"LOWER": {1, 1}, "TEXT": {1, 1}, "ISPICKVAL": {2, 2}, "INCLUDES": {2, 2}, "ROUND": {2, 2},
	"TODAY": {0, 0}, "NOW": {0, 0}, "DATEVALUE": {1, 1}, "DATE": {3, 3}, "YEAR": {1, 1},
	"MONTH": {1, 1}, "DAY": {1, 1}, "ADDMONTHS": {2, 2}, "ISNEW": {0, 0}, "ISCHANGED": {1, 1},
	"PRIORVALUE": {1, 1},
}

var simple = map[string]op{
	"CONTAINS": opContains, "BEGINS": opBegins, "LEN": opLen, "LOWER": opLower, "TODAY": opToday,
	"NOW": opNow, "DATE": opDate, "YEAR": opYear, "MONTH": opMonth, "DAY": opDay, "NOT": opNot,
	"AND": opAnd, "OR": opOr,
}

func (p *parser) call(t token, args []*node) (*node, error) {
	name := strings.ToUpper(t.s)
	fn := map[string]string{"ISNULL": "ISBLANK", "NULLVALUE": "BLANKVALUE"}[name]
	if fn == "" {
		fn = name
	}
	at := func(text string) error { return errNear(p.src, t.pos, text) }
	lim, ok := arity[fn]
	if !ok {
		return nil, at(name + " is not a function here.")
	}
	if n := len(args); n < lim[0] || lim[1] >= 0 && n > lim[1] || fn == "CASE" && n%2 == 1 {
		count := map[int]string{0: "no values", 1: "1 value"}[lim[0]]
		switch {
		case fn == "CASE":
			count = "an even number of values, 4 or more"
		case lim[1] < 0:
			count += " or more"
		case lim[0] > 1:
			count = fmt.Sprintf("%d values", lim[0])
		}
		return nil, at(fmt.Sprintf("%s takes %s, and this has %d.", name, count, n))
	}
	if (fn == "ISNEW" || fn == "ISCHANGED" || fn == "PRIORVALUE") && !p.at.Before {
		return nil, at(name + " can be used in a validation rule or a flow's condition, not here.")
	}
	want := func(i int, ts ...Type) error {
		a := args[i]
		if a.t == 0 {
			a.t = ts[0]
		}
		for _, t := range ts {
			if a.t == t {
				return nil
			}
		}
		return at(fmt.Sprintf("%s: value %d must be %s, and it is %s.", name, i+1, anyOf(ts), words(a.t)))
	}
	same := func(a, b Type) (Type, error) {
		switch {
		case a == 0:
			return b, nil
		case b == 0 || a == b:
			return a, nil
		}
		return 0, at(fmt.Sprintf("%s: its results must be one kind of value, and these are %s and %s.", name, words(a), words(b)))
	}
	types := map[string][]Type{
		"CONTAINS": {Text, Text}, "BEGINS": {Text, Text}, "LEN": {Text}, "LOWER": {Text},
		"DATE": {Number, Number, Number}, "YEAR": {Date}, "MONTH": {Date}, "DAY": {Date},
	}
	gives := map[string]Type{
		"CONTAINS": Checkbox, "BEGINS": Checkbox, "LEN": Number, "LOWER": Text, "TODAY": Date,
		"NOW": DateTime, "DATE": Date, "YEAR": Number, "MONTH": Number, "DAY": Number,
		"NOT": Checkbox, "AND": Checkbox, "OR": Checkbox,
	}
	n := &node{op: simple[fn], t: gives[fn], args: args, name: name}
	switch fn {
	case "NOT", "AND", "OR":
		for i := range args {
			if err := want(i, Checkbox); err != nil {
				return nil, err
			}
		}
	case "IF":
		if err := want(0, Checkbox); err != nil {
			return nil, err
		}
		r, err := same(args[1].t, args[2].t)
		n.op, n.t = opIf, r
		return n, err
	case "CASE":
		if err := want(0, Number, Text, Date); err != nil {
			return nil, err
		}
		n.op, n.ct = opCase, args[0].t
		last := len(args) - 1
		for i := 1; i < last; i += 2 {
			if err := want(i, n.ct); err != nil {
				return nil, err
			}
		}
		for i := 2; i <= last+1; i += 2 { // the results, then the otherwise
			r, err := same(n.t, args[min(i, last)].t)
			if err != nil {
				return nil, err
			}
			n.t = r
		}
	case "ISBLANK":
		if args[0].t == 0 {
			args[0].t = Text
		}
		n.op, n.t, n.ct = opIsBlank, Checkbox, args[0].t
	case "BLANKVALUE":
		r, err := same(args[0].t, args[1].t)
		n.op, n.t, n.ct = opBlankValue, r, r
		if r == 0 {
			n.ct = Text
		}
		return n, err
	case "TEXT":
		if err := want(0, Number, Text, Date, DateTime); err != nil {
			return nil, err
		}
		n.op, n.t, n.ct = opText, Text, args[0].t
	case "ISPICKVAL", "INCLUDES":
		f, v := args[0], args[1]
		kinds := map[string][]Kind{"ISPICKVAL": {Picklist, Stage}, "INCLUDES": {MultiPicklist}}[fn]
		if f.op != opField && f.op != opPrior && f.op != opUser || !slices.Contains(kinds, f.kind) || !v.quoted {
			what := map[string]string{"ISPICKVAL": "a picklist field", "INCLUDES": "a multi-select picklist field"}[fn]
			return nil, at(fmt.Sprintf("%s needs %s, then a value in quotes.", name, what))
		}
		n.op, n.t, n.args, n.v = map[string]op{"ISPICKVAL": opIsPickval, "INCLUDES": opIncludes}[fn], Checkbox, args[:1], v.v
	case "ROUND":
		if err := want(0, Number); err != nil {
			return nil, err
		}
		pl := args[1]
		sign := 1.0
		if pl.op == opNeg {
			pl, sign = pl.args[0], -1
		}
		if pl.op != opLit || pl.t != Number || pl.v.n != math.Trunc(pl.v.n) || math.Abs(pl.v.n) > 9 {
			return nil, at("ROUND: its second value is a whole number from -9 to 9, written out.")
		}
		n.op, n.t, n.args, n.v.i = opRound, Number, args[:1], int64(sign*pl.v.n)
	case "DATEVALUE":
		if err := want(0, DateTime, Text); err != nil {
			return nil, err
		}
		n.op, n.t, n.ct = opDateValue, Date, args[0].t
	case "ADDMONTHS":
		if err := want(0, Date, DateTime); err != nil {
			return nil, err
		}
		if err := want(1, Number); err != nil {
			return nil, err
		}
		n.op, n.t, n.ct = opAddMonths, args[0].t, args[0].t
	case "ISNEW":
		n.op, n.t = opNew, Checkbox
	case "ISCHANGED", "PRIORVALUE":
		f := args[0]
		if f.op != opField || !f.own {
			return nil, at(name + " needs one of this record's own fields.")
		}
		if fn == "ISCHANGED" {
			return &node{op: opChanged, t: Checkbox, stored: f.stored, name: name}, nil
		}
		prior := *f
		prior.op, prior.name = opPrior, name
		return &prior, nil
	default:
		for i, t := range types[fn] {
			if err := want(i, t); err != nil {
				return nil, err
			}
		}
	}
	return n, nil
}
