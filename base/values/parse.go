package values

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type node struct {
	text    string
	written string
	of      *expression
	block   byte
	inside  []node
}

type expression struct {
	steps []step
	or    any
}

type step struct {
	name   string
	called bool
	args   []any
}

type Unread struct {
	Written string `json:"written"`
	Why     Why    `json:"why"`
	Name    string `json:"name"`
}

type Why string

const (
	NoValue    Why = "no_value"
	NoFunction Why = "no_function"
	Formula    Why = "formula"
	Malformed  Why = "malformed"
	TooLong    Why = "too_long"
)

type parser struct {
	rest   string
	unread []Unread
	deep   int
}

func (p *parser) nodes(within string) (list []node) {
	if p.deep++; p.deep > deepest {
		p.refuse(within, TooLong, "")
		p.rest = ""
		return nil
	}
	defer func() { p.deep-- }()
	for {
		at := strings.Index(p.rest, "{{")
		if at < 0 {
			if within != "" {
				p.refuse(within, Malformed, "")
			}
			list, p.rest = append(list, node{text: p.rest}), ""
			return list
		}
		for strings.HasPrefix(p.rest[at+2:], "{") {
			at++
		}
		list = append(list, node{text: p.rest[:at]})
		inner, length := tag(p.rest[at:])
		if length == 0 {
			p.refuse(p.rest[at:], Malformed, "")
			list, p.rest = append(list, node{text: p.rest[at:]}), ""
			return list
		}
		n := node{written: p.rest[at : at+length]}
		p.rest = p.rest[at+length:]
		if strings.HasPrefix(inner, "/") {
			if within == "" {
				p.refuse(n.written, Malformed, "")
				continue
			}
			return list
		}
		if strings.HasPrefix(inner, "#") || strings.HasPrefix(inner, "^") {
			n.block, inner = inner[0], strings.TrimSpace(inner[1:])
			n.inside = p.nodes(n.written)
		}
		if inner == "=" {
			p.refuse(n.written, Formula, "")
			continue
		}
		if n.of = expressed(inner); n.of == nil {
			p.refuse(n.written, Malformed, "")
			continue
		}
		list = append(list, n)
	}
}

func (p *parser) refuse(written string, why Why, name string) {
	if u := (Unread{written, why, name}); !slices.Contains(p.unread, u) {
		p.unread = append(p.unread, u)
	}
}

func tag(text string) (inner string, length int) {
	quoted := false
	for n := 2; n < len(text); n++ {
		switch {
		case quoted && text[n] == '\\':
			n++
		case text[n] == '"':
			quoted = !quoted
		case !quoted && strings.HasPrefix(text[n:], "}}"):
			return strings.TrimSpace(text[2:n]), n + 2
		}
	}
	return "", 0
}

var (
	numbered = regexp.MustCompile(`^\s*(-?\d+(?:\.\d+)?)\s*(?:[,)]|$)`)
	spoken   = regexp.MustCompile(`^\s*"((?:[^"\\]|\\.)*)"\s*`)
	named    = regexp.MustCompile(`^\s*([^."(),|{}=]+)`)
	written  = strings.NewReplacer(`\"`, `"`, `\n`, "\n", `\t`, "\t")
)

func expressed(text string) *expression {
	if text == "." {
		return &expression{}
	} else if strings.Count(text, "(") > 4*deepest {
		return nil
	}
	e, rest := path(text)
	if e == nil {
		return nil
	}
	if after, or := strings.CutPrefix(rest, "|"); or {
		if e.or, rest = argument(after); e.or == nil {
			return nil
		}
	}
	if strings.TrimSpace(rest) != "" {
		return nil
	}
	return e
}

func path(text string) (*expression, string) {
	e := &expression{}
	for {
		m := named.FindStringSubmatch(text)
		if m == nil {
			return nil, text
		}
		s := step{name: strings.TrimSpace(m[1])}
		text = text[len(m[0]):]
		if after, opens := strings.CutPrefix(text, "("); opens {
			if s.called, text = true, strings.TrimLeft(after, " "); strings.HasPrefix(text, ")") {
				text = text[1:]
			} else if s.args, text = arguments(text); s.args == nil {
				return nil, text
			}
		}
		e.steps = append(e.steps, s)
		if text = strings.TrimLeft(text, " "); !strings.HasPrefix(text, ".") {
			return e, text
		}
		text = text[1:]
	}
}

func arguments(text string) (list []any, rest string) {
	for {
		a, rest := argument(text)
		if a == nil || rest == "" {
			return nil, rest
		}
		list = append(list, a)
		switch text = rest[1:]; rest[0] {
		case ')':
			return list, text
		case ',':
		default:
			return nil, rest
		}
	}
}

func argument(text string) (any, string) {
	if m := numbered.FindStringSubmatchIndex(text); m != nil {
		n, _ := strconv.ParseFloat(text[m[2]:m[3]], 64)
		return n, strings.TrimLeft(text[m[3]:], " ")
	}
	if m := spoken.FindStringSubmatch(text); m != nil {
		return written.Replace(m[1]), text[len(m[0]):]
	}
	if e, rest := path(text); e != nil {
		return e, rest
	}
	return nil, text
}
