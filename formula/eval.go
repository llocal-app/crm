package formula

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"
)

var blank = val{null: true}

func num(x float64) val {
	if math.IsNaN(x) {
		return blank
	}
	return val{n: x}
}

func dateVal(d int64, ok bool) val {
	if !ok || !inRange(d) {
		return blank
	}
	return val{i: d}
}

func timeVal(s int64, ok bool) val {
	if !ok || s < firstDay*86400 || s >= (lastDay+1)*86400 {
		return blank
	}
	return val{i: s}
}

// read turns a stored value into what the field reads as.
func (n *node) read(x any) (val, error) {
	if x == nil {
		return blank, nil
	}
	switch v := x.(type) {
	case int64:
		switch n.t {
		case Number:
			return n.number(float64(v)), nil
		case Checkbox:
			return val{b: v != 0}, nil
		case ID:
			return val{i: v}, nil
		}
	case float64:
		if n.t == Number {
			return n.number(v), nil
		}
	case string:
		switch n.t {
		case Text:
			return val{s: v}, nil
		case Date:
			if d, ok := parseDate(v); ok {
				return val{i: d}, nil
			}
		case DateTime:
			if s, ok := parseDateTime(v); ok {
				return val{i: s}, nil
			}
		}
	}
	return val{}, fmt.Errorf("The value stored for %s, %v, is not %s.", n.ref, x, words(n.t))
}

func (n *node) number(x float64) val {
	if n.scale != 0 {
		x /= n.scale
	}
	return num(x)
}

func (n *node) eval(e *Record) (val, error) {
	switch n.op {
	case opLit:
		return n.v, nil
	case opField:
		x, err := e.Value(n.ref)
		if err != nil {
			return val{}, err
		}
		return n.read(x)
	case opPrior:
		get := e.Before
		if e.New {
			get = e.Value
		}
		x, err := get(n.ref)
		if err != nil {
			return val{}, err
		}
		return n.read(x)
	case opChanged:
		if e.New {
			return val{}, nil
		}
		now, err := e.Value(n.stored)
		if err != nil {
			return val{}, err
		}
		before, err := e.Before(n.stored)
		if err != nil {
			return val{}, err
		}
		same, err := sameStored(n.stored, now, before)
		return val{b: !same}, err
	case opNew:
		return val{b: e.New}, nil
	case opUser:
		u := e.User
		if u == nil {
			return blank, nil
		}
		switch n.name {
		case "id":
			return val{i: u.ID}, nil
		case "name":
			return val{s: u.Name}, nil
		case "email":
			return val{s: u.Email}, nil
		}
		return val{s: strings.Join(u.Roles, ";")}, nil
	case opToday:
		return val{i: dayIn(e.Now.Unix(), e.Zone)}, nil
	case opNow:
		return val{i: e.Now.Unix()}, nil
	case opAnd, opOr:
		for _, a := range n.args {
			v, err := a.eval(e)
			if err != nil || v.b == (n.op == opOr) {
				return v, err
			}
		}
		return val{b: n.op == opAnd}, nil
	case opIf:
		t, err := n.args[0].eval(e)
		if err != nil {
			return val{}, err
		}
		if t.b {
			return n.args[1].eval(e)
		}
		return n.args[2].eval(e)
	case opCase:
		x, err := n.args[0].eval(e)
		if err != nil {
			return val{}, err
		}
		last := len(n.args) - 1
		for i := 1; i < last; i += 2 {
			v, err := n.args[i].eval(e)
			if err != nil {
				return val{}, err
			}
			if compare(opEq, n.ct, x, v) {
				return n.args[i+1].eval(e)
			}
		}
		return n.args[last].eval(e)
	case opBlankValue:
		x, err := n.args[0].eval(e)
		if err != nil || !isBlank(n.ct, x) {
			return x, err
		}
		return n.args[1].eval(e)
	}

	var xs [3]val
	for i, arg := range n.args {
		v, err := arg.eval(e)
		if err != nil {
			return val{}, err
		}
		xs[i] = v
	}
	a, b, c := xs[0], xs[1], xs[2]
	switch n.op {
	case opNeg:
		return val{n: -a.n}, nil
	case opNot:
		return val{b: !a.b}, nil
	case opAdd:
		return num(a.n + b.n), nil
	case opSub:
		return num(a.n - b.n), nil
	case opMul:
		return num(a.n * b.n), nil
	case opDiv:
		if b.n == 0 {
			return blank, nil
		}
		return num(a.n / b.n), nil
	case opJoin:
		return val{s: a.s + b.s}, nil
	case opDays, opSeconds:
		if a.null {
			return blank, nil
		}
		k := b.n
		if n.neg {
			k = -k
		}
		if n.op == opSeconds {
			_, ok := days(k)
			return timeVal(a.i+int64(sqlRound(k*86400)), ok), nil
		}
		d, ok := days(k)
		return dateVal(a.i+d, ok), nil
	case opDayDiff, opTimeDiff:
		if a.null || b.null {
			return blank, nil
		}
		if n.op == opTimeDiff {
			return val{n: float64(a.i-b.i) / 86400.0}, nil
		}
		return val{n: float64(a.i - b.i)}, nil
	case opEq, opNe, opLt, opLe, opGt, opGe:
		return val{b: compare(n.op, n.ct, a, b)}, nil
	case opIsBlank:
		return val{b: isBlank(n.ct, a)}, nil
	case opContains:
		return val{b: strings.Contains(a.s, b.s)}, nil
	case opBegins:
		return val{b: strings.HasPrefix(a.s, b.s)}, nil
	case opLen:
		return val{n: float64(utf8.RuneCountInString(a.s))}, nil
	case opLower:
		return val{s: strings.ToLower(a.s)}, nil
	case opText:
		switch {
		case n.ct == Text:
			return a, nil
		case a.null:
			return blank, nil
		case n.ct == Number:
			return val{s: textNumber(a.n)}, nil
		case n.ct == Date:
			return val{s: formatDate(a.i)}, nil
		}
		return val{s: strings.Replace(formatDateTime(a.i), "T", " ", 1)}, nil
	case opIsPickval:
		return val{b: a.s == n.v.s}, nil
	case opIncludes:
		return val{b: strings.Contains(";"+a.s+";", ";"+n.v.s+";")}, nil
	case opRound:
		return num(round(a.n, int(n.v.i))), nil
	case opDateValue:
		if n.ct == Text {
			return dateVal(parseDate(a.s)), nil
		}
		if a.null {
			return blank, nil
		}
		return val{i: dayIn(a.i, e.Zone)}, nil
	case opDate:
		return dateVal(date(a.n, b.n, c.n)), nil
	case opYear, opMonth, opDay:
		if a.null {
			return blank, nil
		}
		y, m, d := civil(a.i).Date()
		switch n.op {
		case opYear:
			return val{n: float64(y)}, nil
		case opMonth:
			return val{n: float64(m)}, nil
		}
		return val{n: float64(d)}, nil
	case opAddMonths:
		if a.null {
			return blank, nil
		}
		if n.ct == Date {
			return dateVal(addMonthsDate(a.i, b.n)), nil
		}
		return timeVal(addMonthsTime(a.i, b.n, e.Zone)), nil
	}
	panic(fmt.Sprintf("formula: op %d has no evaluation", n.op))
}

func isBlank(t Type, v val) bool {
	switch t {
	case Text:
		return v.s == ""
	case Checkbox:
		return false
	}
	return v.null
}

// compare is a comparison of two values of type t, a blank read as the Blanks table says.
func compare(o op, t Type, a, b val) bool {
	if o == opNe {
		return !compare(opEq, t, a, b)
	}
	switch t {
	case Number:
		d := a.n - b.n
		switch o {
		case opEq:
			return math.Abs(d) < 5e-10
		case opLt:
			return d <= -5e-10
		case opLe:
			return d < 5e-10
		case opGt:
			return -d <= -5e-10
		}
		return -d < 5e-10
	case Text:
		switch o {
		case opEq:
			return a.s == b.s
		case opLt:
			return a.s < b.s
		case opLe:
			return a.s <= b.s
		case opGt:
			return a.s > b.s
		}
		return a.s >= b.s
	case Checkbox:
		return a.b == b.b
	}
	if a.null || b.null {
		return false
	}
	switch o {
	case opEq:
		return a.i == b.i
	case opLt:
		return a.i < b.i
	case opLe:
		return a.i <= b.i
	case opGt:
		return a.i > b.i
	}
	return a.i >= b.i
}

// sameStored is whether ISCHANGED sees no change: blank and blank are the same.
func sameStored(r Ref, a, b any) (bool, error) {
	if a == "" {
		a = nil
	}
	if b == "" {
		b = nil
	}
	for _, x := range []any{a, b} {
		switch x.(type) {
		case nil, int64, float64, string:
		default:
			return false, fmt.Errorf("The value stored for %s, %v, is not one a formula reads.", r, x)
		}
	}
	return a == b, nil
}
