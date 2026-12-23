package values

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/days"
)

type Object interface {
	Get(name string) (value any, known bool)
	String() string
}

type Day struct{ time.Time }

type Said struct {
	Value any
	Words string
}

type Any struct{}

type Writer struct {
	Say       func(value any) (words string, own bool)
	calendar  days.Calendar
	word      func(string) string
	functions map[string][]function
	over      bool // what was worked out last came to too much
	Allowed   *Allowance
}

func New(calendar days.Calendar, word func(english string) string) *Writer {
	w := &Writer{calendar: calendar, word: word, functions: map[string][]function{}, Allowed: &Allowance{Work: WorkMost}}
	for _, table := range []map[string][]any{texts, numbers, w.lists(), w.dates(), w.patterns()} {
		for name, all := range table {
			for _, f := range all {
				w.functions[name] = append(w.functions[name], fitted(f))
			}
		}
	}
	return w
}

func (w *Writer) Fill(text string, from Object) (string, []Unread) {
	p := w.reads(text)
	nodes := p.nodes("")
	f := &fill{Writer: w, parser: p, left: 100_000}
	f.write(nodes, []any{from})
	return f.out.String(), p.unread
}

func (w *Writer) reads(text string) *parser {
	p := &parser{rest: text}
	if !w.Allowed.Take(len(text)) {
		p.refuse(text, TooLong, "")
		p.rest = ""
	}
	return p
}

type Piece struct {
	Text, Tag string
	Block     bool
}

func Pieces(text string) (all []Piece) {
	p := &parser{rest: text}
	for p.rest != "" {
		at := strings.Index(p.rest, "{{")
		if at < 0 {
			return append(all, Piece{Text: p.rest})
		}
		for strings.HasPrefix(p.rest[at+2:], "{") {
			at++
		}
		inner, length := tag(p.rest[at:])
		if length == 0 {
			return append(all, Piece{Text: p.rest})
		}
		if at > 0 {
			all = append(all, Piece{Text: p.rest[:at]})
		}
		from, block := p.rest[at:], strings.HasPrefix(inner, "#") || strings.HasPrefix(inner, "^")
		p.rest = from[length:]
		if block {
			p.nodes(from[:length])
		}
		all = append(all, Piece{Tag: from[:len(from)-len(p.rest)], Block: block})
	}
	return all
}

func (w *Writer) Read(tag string, from Object) (any, []Unread) {
	p := w.reads(tag)
	for _, n := range p.nodes("") {
		if n.of == nil {
			continue
		}
		value, wrong := w.value(n.of, []any{from})
		if wrong != nil {
			p.refuse(n.written, wrong.Why, wrong.Name)
		}
		return value, p.unread
	}
	return nil, p.unread
}

type fill struct {
	*Writer
	*parser
	out  strings.Builder
	left int
}

func (f *fill) write(nodes []node, scope []any) {
	for _, n := range nodes {
		if !f.goes(n, scope) {
			return
		}
		if n.of == nil {
			f.put(n, n.text)
			continue
		}
		value, wrong := f.value(n.of, scope)
		if wrong != nil {
			f.refuse(n.written, wrong.Why, wrong.Name)
			continue
		}
		switch n.block {
		case '#':
			f.each(n, value, scope)
		case '^':
			if empty(value) {
				f.write(n.inside, scope)
			}
		default:
			if _, is := value.(span); is {
				f.refuse(n.written, NoValue, n.of.steps[len(n.of.steps)-1].name)
				continue
			}
			f.put(n, f.text(value))
		}
	}
}

// goes counts what is written and each time round a list, which may have nothing in it to write.
func (f *fill) goes(n node, scope []any) bool {
	if f.left <= 0 {
		return false
	}
	if f.left--; f.left == 0 || !f.Allowed.Take(20+2*len(scope)) {
		f.left = 0
		f.refuse(n.written, TooLong, "")
		return false
	}
	return true
}

func (f *fill) put(n node, text string) {
	if f.out.Len()+len(text) > TextMost {
		f.refuse(n.written, TooLong, "")
		f.left = 0
		return
	}
	f.out.WriteString(text)
}

func (f *fill) each(n node, value any, scope []any) {
	if list, is := value.([]any); is {
		for i, item := range list {
			if !f.goes(n, scope) {
				return
			}
			f.write(n.inside, append(scope[:len(scope):len(scope)], place{i, len(list)}, item))
		}
	} else if !empty(value) {
		f.write(n.inside, append(scope[:len(scope):len(scope)], value))
	}
}

type place struct{ at, of int }

func (p place) Get(name string) (any, bool) {
	switch name {
	case "index":
		return float64(p.at), true
	case "first":
		return p.at == 0, true
	case "last":
		return p.at == p.of-1, true
	}
	return nil, false
}

func (p place) String() string { return strconv.Itoa(p.at) }

func empty(value any) bool {
	if said, is := value.(Said); is {
		value = said.Value
	}
	list, is := value.([]any)
	return value == nil || value == "" || value == false || is && len(list) == 0
}

func (w *Writer) value(e *expression, scope []any) (any, *Unread) {
	value := scope[len(scope)-1]
	for n, s := range e.steps {
		if n == 0 && s.called {
			return nil, &Unread{Why: NoFunction, Name: s.name}
		} else if !w.Allowed.Take(50 + len(scope)) {
			return nil, &Unread{Why: TooLong, Name: s.name}
		}
		args := make([]any, len(s.args))
		for i, a := range s.args {
			if inner, is := a.(*expression); is {
				var wrong *Unread
				if a, wrong = w.value(inner, scope); wrong != nil {
					return nil, wrong
				}
			}
			args[i] = a
		}
		known := false
		if n == 0 {
			for i := len(scope) - 1; i >= 0 && !known; i-- {
				value, known = w.get(scope[i], s.name)
			}
		} else {
			value, known = w.step(value, s, args)
		}
		if !known {
			why := NoValue
			if w.over {
				why, w.over = TooLong, false
			} else if s.called {
				why = NoFunction
			}
			return nil, &Unread{Why: why, Name: s.name}
		}
	}
	if part, is := value.(Part); is {
		value = w.plain(part.List)
	}
	if inner, is := e.or.(*expression); is && empty(value) {
		return w.value(inner, scope)
	} else if e.or != nil && empty(value) {
		return e.or, nil
	}
	return value, nil
}

func (w *Writer) get(from any, name string) (value any, known bool) {
	switch from := from.(type) {
	case Object:
		if value, known = from.Get(name); !known && name == "fields" {
			return from, true
		}
	case map[string]any:
		value, known = from[name]
	case Any:
		return from, true
	}
	return w.plain(value), known
}

func (w *Writer) plain(value any) any {
	switch v := value.(type) {
	case time.Time:
		return v.In(w.calendar.Zone)
	case Day:
		y, m, d := v.Date()
		return Day{time.Date(y, m, d, 0, 0, 0, 0, w.calendar.Zone)}
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case []any:
		w.Allowed.Take(len(v))
		list := make([]any, len(v))
		for i, item := range v {
			list[i] = w.plain(item)
		}
		return list
	}
	return value
}

// Part is the first of a longer list, whose size is Of.
type Part struct {
	List []any
	Of   int
}

func (w *Writer) step(value any, s step, args []any) (any, bool) {
	if part, is := value.(Part); is {
		if s.name == "size" {
			return float64(part.Of), true
		}
		value = w.plain(part.List)
	}
	if said, is := value.(Said); is {
		value = w.plain(said.Value)
	}
	for i, a := range args {
		if said, is := a.(Said); is {
			args[i] = w.plain(said.Value)
		}
	}
	if value == (Any{}) || slices.Contains(args, any(Any{})) {
		return Any{}, !s.called || w.functions[s.name] != nil
	}
	if !s.called {
		if found, known := w.get(value, s.name); known {
			return found, true
		}
	}
	for _, f := range w.functions[s.name] {
		if result, fits := f(append([]any{value}, args...)); fits {
			w.over = result == endless{}
			return result, w.takes(value, result)
		}
	}
	if value == nil {
		return nil, !s.called || w.functions[s.name] != nil
	}
	if named, is := value.(Object); is && w.functions[s.name] != nil {
		return w.step(named.String(), s, args)
	}
	list, is := value.([]any)
	if !is {
		return nil, false
	}
	found, room := []any{}, max(TextMost, weight(list))
	for _, item := range list {
		one, known := w.step(item, s, args)
		if room -= 8 + weight(one); room < 0 {
			w.over = true
			return nil, false
		}
		if !known {
			return nil, false
		}
		if inner, is := one.([]any); is {
			found = append(found, inner...)
		} else if one != nil {
			found = append(found, one)
		}
	}
	return found, true
}

func (w *Writer) text(value any) string {
	if w.Say != nil {
		if words, own := w.Say(value); own {
			return words
		}
	}
	switch v := value.(type) {
	case nil, Any:
		return ""
	case Said:
		return v.Words
	case string:
		return v
	case float64:
		return strings.TrimRight(strings.TrimRight(strconv.FormatFloat(v, 'f', 9, 64), "0"), ".")
	case Day:
		return v.Format(time.DateOnly)
	case time.Time:
		return v.Format("2006-01-02T15:04:05.0-0700")
	case []any:
		all := make([]string, len(v))
		for i, item := range v {
			all[i] = w.text(item)
		}
		return strings.Join(all, ", ")
	case map[string]any:
		text, _ := json.Marshal(v)
		return string(text)
	}
	return fmt.Sprint(value)
}
