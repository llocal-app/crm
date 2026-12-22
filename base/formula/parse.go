package formula

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	maxChars  = 5000
	maxDepth  = 100
	maxTokens = 10000 // across the formula and every formula field put in its place
	maxFields = 5
)

type parser struct {
	src   string
	toks  []token
	i     int
	cat   Catalog
	at    Place
	path  []string // the lookups from the formula's record to this formula field's
	stack []string // the formula fields being put in place, as object.field
	depth int
	share *shared
}

// shared is what a formula and the formula fields put in its place add up together.
type shared struct {
	tokens int
	names  []Name
}

// Parse checks a formula and makes it ready. A refusal is an *Error.
func Parse(source string, catalog Catalog, at Place) (*Formula, error) {
	p := &parser{cat: catalog, at: at, share: &shared{}}
	root, err := p.parse(source)
	if err != nil {
		return nil, err
	}
	f := &Formula{root: root, gives: root.t, names: p.share.names}
	seen := map[string]bool{}
	var walk func(*node)
	walk = func(n *node) {
		r := n.ref
		if n.op == opChanged {
			r = n.stored
		}
		if (n.op == opField || n.op == opPrior || n.op == opChanged) && !seen[r.String()] {
			seen[r.String()] = true
			f.reads = append(f.reads, r)
		}
		if (n.op == opNew || n.op == opChanged || n.op == opPrior) && f.before == "" {
			f.before = n.name
		}
		for _, a := range n.args {
			walk(a)
		}
	}
	walk(root)
	return f, nil
}

func (p *parser) parse(src string) (*node, error) {
	if utf8.RuneCountInString(src) > maxChars {
		return nil, &Error{Text: "A formula can be 5,000 characters at most."}
	}
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	if len(toks) == 1 {
		return nil, &Error{Text: "A formula needs something in it."}
	}
	if p.share.tokens += len(toks); p.share.tokens > maxTokens {
		return nil, &Error{Text: "This formula is too large once the formula fields it reads are put in place.", keep: true}
	}
	p.src, p.toks = src, toks
	n, err := p.or()
	if err != nil {
		return nil, err
	}
	if t := p.peek(); t.kind != 0 {
		return nil, p.after(t, "or the end")
	}
	switch {
	case n.t == 0 && p.at.Gives != 0:
		n.t = p.at.Gives
	case n.t == 0:
		n.t = Text
	case p.at.Gives != 0 && n.t != p.at.Gives:
		return nil, &Error{Text: fmt.Sprintf("This formula gives %s, and here it must give %s.", words(n.t), words(p.at.Gives))}
	}
	return n, nil
}

func (p *parser) peek() token { return p.toks[p.i] }

func (p *parser) next() token {
	t := p.toks[p.i]
	p.i++
	return t
}

func (p *parser) isOp(ops ...string) bool {
	t := p.peek()
	return t.kind == 'o' && slices.Contains(ops, t.s) || slices.Contains(ops, spelled[strings.ToUpper(t.s)]) && p.spelt(t)
}

// spelled are AND, OR and NOT written as words between values, as a Salesforce Admin types a
// condition: "Amount > 50000 AND ISCHANGED(StageName)". The functions AND(a, b), OR and NOT
// are unchanged.
var spelled = map[string]string{"AND": "&&", "OR": "||", "NOT": "!"}

// spelt says a name is one of the spelled operators where it stands: AND and OR between two
// values; NOT before one, when it is not the function NOT( ).
func (p *parser) spelt(t token) bool {
	if t.kind != 'a' {
		return false
	}
	if spelled[strings.ToUpper(t.s)] != "!" {
		return true
	}
	n := p.toks[p.i+1]
	return n.kind == 'a' || n.kind == 'n' || n.kind == 's' || n.kind == 'o' && (n.s == "$" || n.s == "!" || n.s == "-")
}

// take is the next token, a spelled operator as its symbol.
func (p *parser) take() token {
	t := p.next()
	if t.kind == 'a' {
		t.kind, t.s = 'o', spelled[strings.ToUpper(t.s)]
	}
	return t
}

func (p *parser) misplaced(t token) error {
	if t.kind == 0 {
		if p.i > 0 {
			if op := p.toks[p.i-1]; op.kind == 'o' && slices.Contains([]string{"+", "-", "*", "/", "&", "=", "==", "<>", "!=", "<", ">", "<=", ">=", "&&", "||"}, op.s) {
				return errNear(p.src, op.pos, "Nothing follows "+op.s+": put a value or a field after it, or take it away.")
			}
		}
		return &Error{Text: "The formula stops too soon."}
	}
	return errAt(p.src, t.pos, p.src[t.pos:t.end]+" cannot come here.")
}

// after refuses what stands where a value has ended, saying what may come there.
func (p *parser) after(t token, then string) error {
	what := p.src[t.pos:t.end]
	switch {
	case t.kind == 'o' && t.s == ")":
		return errAt(p.src, t.pos, ") cannot come here: no bracket before it is open.")
	case t.kind == 'o' && slices.Contains([]string{"=", "==", "<>", "!=", "<", "<=", ">", ">="}, t.s):
		return errAt(p.src, t.pos, what+" cannot come here: join two comparisons with AND or OR, like Amount > 0 AND Amount < 100.")
	}
	return errAt(p.src, t.pos, what+" cannot come here. After a value comes AND, OR, a comparison like = or >, a sign like + or &, "+then+".")
}

func (p *parser) chain(sub func() (*node, error), ops ...string) (*node, error) {
	a, err := sub()
	for err == nil && p.isOp(ops...) {
		t := p.take()
		var b *node
		if b, err = sub(); err == nil {
			a, err = p.binary(t, a, b)
		}
	}
	return a, err
}

func (p *parser) or() (*node, error)      { return p.chain(p.and, "||") }
func (p *parser) and() (*node, error)     { return p.chain(p.not, "&&") }
func (p *parser) join() (*node, error)    { return p.chain(p.sum, "&") }
func (p *parser) sum() (*node, error)     { return p.chain(p.product, "+", "-") }
func (p *parser) product() (*node, error) { return p.chain(p.unary, "*", "/") }

func (p *parser) not() (*node, error)   { return p.prefix("!", p.comparison) }
func (p *parser) unary() (*node, error) { return p.prefix("-", p.primary) }

// comparison does not chain: a second comparison is out of place.
func (p *parser) comparison() (*node, error) {
	a, err := p.join()
	if err != nil || !p.isOp("=", "==", "<>", "!=", "<", "<=", ">", ">=") {
		return a, err
	}
	t := p.next()
	b, err := p.join()
	if err != nil {
		return nil, err
	}
	return p.binary(t, a, b)
}

func (p *parser) prefix(sym string, sub func() (*node, error)) (*node, error) {
	var ops []token
	for p.isOp(sym) {
		ops = append(ops, p.take())
	}
	n, err := sub()
	o, want := opNot, Checkbox
	if sym == "-" {
		o, want = opNeg, Number
	}
	for i := len(ops) - 1; i >= 0 && err == nil; i-- {
		if n.t != 0 && n.t != want {
			return nil, errNear(p.src, ops[i].pos, fmt.Sprintf("%s cannot be used on %s.", p.src[ops[i].pos:ops[i].end], words(n.t)))
		}
		n.t = want
		n = &node{op: o, t: want, args: []*node{n}}
	}
	return n, err
}

func (p *parser) primary() (*node, error) {
	t := p.peek()
	switch {
	case t.kind == 'n':
		p.next()
		f, _ := strconv.ParseFloat(t.s, 64)
		lit := t.s
		if lit[0] == '.' {
			lit = "0" + lit
		}
		if !strings.Contains(lit, ".") {
			lit += ".0"
		}
		return &node{op: opLit, t: Number, v: val{n: f}, lit: lit}, nil
	case t.kind == 's':
		p.next()
		return &node{op: opLit, t: Text, v: val{s: t.s}, lit: quote(t.s), quoted: true}, nil
	case t.kind == 'a' && p.toks[p.i+1].kind == 'o' && p.toks[p.i+1].s == "(":
		p.next()
		args, err := p.brackets(true)
		if err != nil {
			return nil, err
		}
		return p.call(t, args)
	case t.kind == 'a':
		switch strings.ToUpper(t.s) {
		case "TRUE":
			p.next()
			return &node{op: opLit, t: Checkbox, v: val{b: true}, lit: "1"}, nil
		case "FALSE":
			p.next()
			return &node{op: opLit, t: Checkbox, lit: "0"}, nil
		case "NULL":
			p.next()
			return &node{op: opLit, v: val{null: true}, lit: "NULL"}, nil
		}
		return p.field()
	case t.kind == 'o' && t.s == "(":
		args, err := p.brackets(false)
		if err != nil {
			return nil, err
		}
		return args[0], nil
	case t.kind == 'o' && t.s == "$":
		return p.global()
	}
	return nil, p.misplaced(t)
}

// brackets reads ( formula ) or, for a call, ( [ formula { , formula } ] ).
func (p *parser) brackets(call bool) ([]*node, error) {
	open := p.next()
	if p.depth++; p.depth > maxDepth {
		return nil, &Error{Text: "The formula is nested too deeply."}
	}
	var args []*node
	for !call || !p.isOp(")") || len(args) > 0 {
		a, err := p.or()
		if err != nil {
			return nil, err
		}
		args = append(args, a)
		if !call || !p.isOp(",") {
			break
		}
		p.next()
	}
	switch t := p.peek(); {
	case t.kind == 0:
		return nil, errAt(p.src, open.pos, "this bracket is never closed.")
	case !p.isOp(")"):
		if call {
			return nil, p.after(t, "a comma, or )")
		}
		return nil, p.after(t, "or )")
	}
	p.next()
	p.depth--
	return args, nil
}

func (p *parser) word() (token, error) {
	if t := p.peek(); t.kind != 'a' {
		return t, p.misplaced(t)
	}
	return p.next(), nil
}

func (p *parser) global() (*node, error) {
	start := p.next()
	obj, err := p.word()
	if err != nil {
		return nil, err
	}
	if !p.isOp(".") {
		return nil, p.misplaced(p.peek())
	}
	p.next()
	field, err := p.word()
	if err != nil {
		return nil, err
	}
	which := strings.ToLower(field.s)
	if !strings.EqualFold(obj.s, "User") || !slices.Contains([]string{"id", "name", "email", "roles"}, which) {
		return nil, errNear(p.src, start.pos, fmt.Sprintf("$%s.%s is not available. $User.Id, $User.Name, $User.Email and $User.Roles are.", obj.s, field.s))
	}
	if !p.at.User {
		return nil, errNear(p.src, start.pos, "$User cannot be used here: nobody is signed in when this is worked out.")
	}
	n := &node{op: opUser, t: Text, name: which}
	switch which {
	case "id":
		n.t = ID
	case "roles":
		n.kind = MultiPicklist
	}
	return n, nil
}

func (p *parser) field() (*node, error) {
	parts := []token{p.next()}
	for p.isOp(".") {
		p.next()
		t, err := p.word()
		if err != nil {
			return nil, err
		}
		parts = append(parts, t)
	}
	if len(parts) > 3 {
		var whole []string
		for _, t := range parts {
			whole = append(whole, t.s)
		}
		return nil, errNear(p.src, parts[0].pos, strings.Join(whole, ".")+" reaches too far: a formula follows two lookups at most.")
	}
	object, path := p.at.Object, slices.Clone(p.path)
	for _, t := range parts[:len(parts)-1] {
		f := lookup(p.cat.Fields(object), t.s)
		if f == nil {
			return nil, errNear(p.src, t.pos, fmt.Sprintf("%s has no lookup %s.", p.cat.Label(object), t.s))
		}
		p.name(t, path, object, f.Name)
		path, object = append(slices.Clone(path), f.Name), f.Target
	}
	t := parts[len(parts)-1]
	f := find(p.cat.Fields(object), t.s)
	if f == nil {
		return nil, errNear(p.src, t.pos, fmt.Sprintf("%s has no field %s.", p.cat.Label(object), t.s))
	}
	p.name(t, path, object, f.Name)
	if f.Formula != "" {
		return p.inline(t, path, object, f)
	}
	n := &node{op: opField, t: f.Type, kind: f.Kind, ref: Ref{path, object, f.Name}, own: len(parts) == 1}
	switch f.Kind {
	case Currency:
		n.scale = math.Pow10(p.cat.CurrencyDigits())
	case Percent:
		n.scale = 100
	case Stage:
		n.t, n.ref = Text, Ref{append(slices.Clone(path), f.Name), f.Target, "name"}
	}
	n.stored = Ref{path, object, f.Name}
	return n, nil
}

func (p *parser) name(t token, path []string, object, field string) {
	if len(p.stack) == 0 {
		p.share.names = append(p.share.names, Name{Ref{path, object, field}, t.pos, t.end})
	}
}

// inline parses a formula field's formula in its place.
func (p *parser) inline(t token, path []string, object string, f *Field) (*node, error) {
	key := object + "." + f.Name
	switch {
	case slices.Contains(p.stack, key):
		return nil, &Error{Pos: charAt(p.src, t.pos), Text: t.s + " is worked out from this one, so this formula cannot read it.", keep: true}
	case len(p.stack) == maxFields:
		return nil, &Error{Text: "Formula fields can build on one another five deep at most.", keep: true}
	}
	in := &parser{cat: p.cat, at: Place{Object: object, Gives: f.Type, User: p.at.User}, path: path, stack: append(slices.Clone(p.stack), key), share: p.share}
	n, err := in.parse(f.Formula)
	if err != nil {
		e := err.(*Error)
		pos := charAt(p.src, t.pos)
		if e.keep {
			return nil, &Error{Pos: pos, Text: e.Text, keep: true}
		}
		return nil, &Error{Pos: pos, Text: t.s + " is a formula that no longer works: " + e.Text}
	}
	return n, nil
}

// find is the field a name stands for, by the four rules of Names.
func find(fields []Field, name string) *Field {
	rules := []func(f Field) bool{
		func(f Field) bool { return strings.EqualFold(f.Name, name) },
		func(f Field) bool { return f.Alias != "" && strings.EqualFold(f.Alias, name) },
		func(f Field) bool { return !f.Custom && strings.EqualFold(strings.ReplaceAll(f.Name, "_", ""), name) },
		func(f Field) bool {
			return f.Label != "" && strings.EqualFold(strings.Join(strings.Fields(f.Label), ""), name)
		},
	}
	return first(fields, rules)
}

// lookup is the lookup field a name before a dot stands for.
func lookup(fields []Field, name string) *Field {
	rules := []func(f Field) bool{
		func(f Field) bool {
			return !f.Custom && strings.EqualFold(strings.ReplaceAll(strings.TrimSuffix(f.Name, "_id"), "_", ""), name)
		},
		func(f Field) bool {
			a := f.Alias
			return len(a) > 2 && strings.EqualFold(a[len(a)-2:], "id") && strings.EqualFold(a[:len(a)-2], name)
		},
		func(f Field) bool {
			return f.Custom && (strings.EqualFold(f.Name, name) || strings.EqualFold(strings.TrimSuffix(f.Name, "__c")+"__r", name))
		},
	}
	var lookups []Field
	for _, f := range fields {
		if f.Target != "" {
			lookups = append(lookups, f)
		}
	}
	return first(lookups, rules)
}

// Named is the field a name stands for in a text: as a formula reads it, or the record a lookup points at.
func Named(fields []Field, name string) *Field {
	if f := find(fields, name); f != nil {
		return f
	}
	return lookup(fields, name)
}

func first(fields []Field, rules []func(Field) bool) *Field {
	for _, rule := range rules {
		for i := range fields {
			if rule(fields[i]) {
				return &fields[i]
			}
		}
	}
	return nil
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func words(t Type) string {
	return [...]string{"", "a number", "text", "a date", "a date and time", "yes or no", "a record"}[t]
}

// anyOf names types in a sentence: "a date or a date and time".
func anyOf(ts []Type) string {
	var w []string
	for _, t := range ts {
		w = append(w, words(t))
	}
	if len(w) == 1 {
		return w[0]
	}
	return strings.Join(w[:len(w)-1], ", ") + " or " + w[len(w)-1]
}
