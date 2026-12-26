package rich

import (
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const mostOpen = 64

type piece struct {
	Node
	sign  string
	count int
}

type opening struct {
	at   int
	sign string
	// marked is how far what follows has each of its marks: a run of signs marks the same words once for each.
	marked map[string]int
}

type phrases struct {
	out      []piece
	text     strings.Builder
	opened   []opening
	brackets []int
	// unsafe is where an address that can't be a link ended: what is in it isn't tried again.
	unsafe int
}

var (
	address = regexp.MustCompile(`^https?://[^\s<>"\[\]]+`)
	target  = regexp.MustCompile(`^\(\s*(?:<([^<>\n]*)>|((?:[^\s()]|\([^\s()]*\))*))(?:\s+"[^"\n]*")?\s*\)`)
	tag     = regexp.MustCompile(`(?i)^<(/?)([a-z]+)(?:\s+color="?(\w+)"?)?\s*/?>`)
	angled  = regexp.MustCompile(`^<([^<>\s]+)>`)
	chipped = regexp.MustCompile(`^(mention|date|status|file):`)
)

var tags = map[string]string{
	"u": "underline", "ins": "underline", "s": "strike", "del": "strike", "b": "strong", "strong": "strong",
	"i": "em", "em": "em", "sub": "sub", "sup": "sup", "code": "code", "kbd": "code", "font": "color",
}

func phrase(s string) []Node {
	p := &phrases{}
	for i := 0; i < len(s); {
		i += p.step(s, i)
	}
	return p.done()
}

func (p *phrases) step(s string, i int) int {
	rest := s[i:]
	before, _ := utf8.DecodeLastRuneInString(s[:i])
	switch c := rest[0]; {
	case c == '\\' && len(rest) > 1 && rest[1] == '\n':
		p.node(Node{Type: "hardBreak"})
		return 2
	case c == '\\' && len(rest) > 1 && rest[1] < utf8.RuneSelf && unicode.In(rune(rest[1]), unicode.P, unicode.S):
		p.text.WriteByte(rest[1])
		return 2
	case c == '\n':
		return p.line(rest)
	case c == '`':
		return p.code(rest)
	case c == '*' || c == '_' || strings.HasPrefix(rest, "~~"):
		return p.delimiter(rest, before)
	case c == '[' || strings.HasPrefix(rest, "!["):
		n := strings.IndexByte(rest, '[') + 1
		p.node(Text(rest[:n]))
		p.brackets = append(p.brackets, len(p.out)-1)
		return n
	case c == ']' && len(p.brackets) > 0:
		return p.link(rest)
	case c == '<':
		return p.tag(rest)
	case c == '&':
		if e := entity.FindString(rest); e != "" {
			p.text.WriteString(html.UnescapeString(e))
			return len(e)
		}
	case c == 'h' && !wordy(before) && i >= p.unsafe:
		found := address.FindString(rest)
		if url := bareURL(found); url != "" {
			p.node(Text(url, Mark{"link", &Attrs{Href: url}}))
			return len(url)
		}
		p.unsafe = i + len(found)
	}
	_, n := utf8.DecodeRuneInString(rest)
	p.text.WriteString(rest[:n])
	return n
}

func bareURL(found string) string {
	url := strings.TrimRight(found, ".,:;!?'*_~")
	for more := strings.Count(url, ")") - strings.Count(url, "("); more > 0 && strings.HasSuffix(url, ")"); more-- {
		url = strings.TrimRight(url[:len(url)-1], ".,:;!?'*_~")
	}
	if !Safe(url) {
		return ""
	}
	return url
}

func (p *phrases) flush() {
	if p.text.Len() > 0 {
		p.out = append(p.out, piece{Node: Text(p.text.String())})
		p.text.Reset()
	}
}

func (p *phrases) node(n Node) {
	p.flush()
	p.out = append(p.out, piece{Node: n})
}

func (p *phrases) line(rest string) int {
	text := p.text.String()
	p.text.Reset()
	p.text.WriteString(strings.TrimRight(text, " "))
	p.flush()
	if strings.HasSuffix(text, "  ") {
		p.node(Node{Type: "hardBreak"})
	} else {
		p.text.WriteByte(' ')
	}
	return len(rest) - len(strings.TrimLeft(rest, "\n \t"))
}

func (p *phrases) code(rest string) int {
	n := len(rest) - len(strings.TrimLeft(rest, "`"))
	for at := n; ; {
		next := strings.IndexByte(rest[at:], '`')
		if next < 0 {
			p.text.WriteString(rest[:n])
			return n
		}
		at += next
		run := len(rest[at:]) - len(strings.TrimLeft(rest[at:], "`"))
		if run == n {
			text := strings.ReplaceAll(rest[n:at], "\n", " ")
			if len(text) > 2 && text[0] == ' ' && text[len(text)-1] == ' ' && strings.TrimSpace(text) != "" {
				text = text[1 : len(text)-1]
			}
			p.node(Text(text, Mark{Type: "code"}))
			return at + n
		}
		at += run
	}
}

func (p *phrases) delimiter(rest string, before rune) int {
	sign := rest[:1]
	n := len(rest) - len(strings.TrimLeft(rest, sign))
	after, _ := utf8.DecodeRuneInString(rest[n:])
	opens, ends := n < len(rest) && !unicode.IsSpace(after), before != utf8.RuneError && !unicode.IsSpace(before)
	if sign == "_" {
		opens, ends = opens && !wordy(before), ends && !wordy(after)
	}
	left := n
	if ends {
		left = p.close(sign, n)
	}
	if left > 0 {
		p.open(sign, sign, left, opens)
	}
	return n
}

func (p *phrases) open(text, sign string, count int, opens bool) {
	p.node(Node{Type: "text"})
	p.out[len(p.out)-1].sign, p.out[len(p.out)-1].count = text, count
	if opens {
		p.opened = append(p.opened, opening{at: len(p.out) - 1, sign: sign})
		p.opened = p.opened[max(0, len(p.opened)-mostOpen):]
	}
}

func (p *phrases) close(sign string, count int) int {
	for count > 0 {
		i := len(p.opened) - 1
		for i >= 0 && p.opened[i].sign != sign {
			i--
		}
		if i < 0 {
			break
		}
		opener := &p.out[p.opened[i].at]
		mark, n := sign, 1
		switch {
		case sign == "~":
			mark, n = "strike", 2
		case (sign == "*" || sign == "_") && count > 1 && opener.count > 1:
			mark, n = "strong", 2
		case sign == "*" || sign == "_":
			mark = "em"
		}
		if n > count || n > opener.count {
			break
		}
		p.mark(max(p.opened[i].at+1, p.opened[i].marked[mark]), Mark{mark, opener.Attrs})
		if p.opened[i].marked == nil {
			p.opened[i].marked = map[string]int{}
		}
		p.opened[i].marked[mark] = len(p.out)
		opener = &p.out[p.opened[i].at]
		opener.count -= n
		count -= n
		p.opened = p.opened[:i+1]
		if opener.count == 0 {
			p.opened = p.opened[:i]
		}
	}
	return count
}

func (p *phrases) mark(from int, m Mark) {
	p.flush()
	for i := from; i < len(p.out); i++ {
		n := &p.out[i]
		if n.Type == "media" {
			continue
		}
		n.Marks = slices.DeleteFunc(n.Marks, func(was Mark) bool { return was.Type == m.Type })
		n.Marks = append(n.Marks, m)
	}
}

func (p *phrases) link(rest string) int {
	at := p.brackets[len(p.brackets)-1]
	p.brackets = p.brackets[:len(p.brackets)-1]
	m := target.FindStringSubmatch(rest[1:])
	if m == nil {
		p.text.WriteByte(']')
		return 1
	}
	to := strings.TrimSpace(html.UnescapeString(m[1] + m[2]))
	picture := p.out[at].Text == "!["
	p.flush()
	if chipped.MatchString(to) {
		var label strings.Builder
		for _, inner := range p.out[at+1:] {
			label.WriteString(inner.Text + strings.Repeat(inner.sign, inner.count))
		}
		chip, ok := chip(label.String(), to, picture)
		if !ok {
			p.brackets = nil
			p.text.WriteByte(']')
			return 1
		}
		p.out = append(p.out[:at], piece{Node: chip})
		for _, o := range p.opened {
			for mark, upTo := range o.marked {
				o.marked[mark] = min(upTo, at)
			}
		}
	} else if Safe(to) {
		if len(p.out) == at+1 {
			p.node(Text(to))
		}
		p.mark(at+1, Mark{"link", &Attrs{Href: to}})
		p.out[at].Text = ""
		p.brackets = nil // a link is in no other
	} else {
		p.text.WriteByte(']')
		return 1
	}
	p.opened = slices.DeleteFunc(p.opened, func(o opening) bool { return o.at >= at })
	return 1 + len(m[0])
}

func chip(label, to string, picture bool) (Node, bool) {
	kind, value, _ := strings.Cut(to, ":")
	n, a := Node{Type: kind}, &Attrs{}
	n.Attrs = a
	switch kind {
	case "mention":
		a.Name = strings.TrimPrefix(label, "@")
		if team, ok := strings.CutPrefix(value, "team-"); ok {
			a.Team, _ = strconv.ParseInt(team, 10, 64)
		} else if record, ok := strings.CutPrefix(value, "record-"); ok {
			a.Record, _ = strconv.ParseInt(record, 10, 64)
		} else {
			a.Person, _ = strconv.ParseInt(value, 10, 64)
		}
	case "date":
		a.Day = value
	case "status":
		a.Text, a.Color = label, value
	case "file":
		id, width, _ := strings.Cut(value, "?width=")
		a.File, _ = strconv.ParseInt(id, 10, 64)
		a.Width, _ = strconv.Atoi(width)
		a.Name = label
		if picture {
			n.Type = "media"
		}
	default:
		return n, false
	}
	return n, n.check(1) == nil
}

func (p *phrases) tag(rest string) int {
	if m := tag.FindStringSubmatch(rest); m != nil {
		name := strings.ToLower(m[2])
		switch mark := tags[name]; {
		case name == "br":
			p.node(Node{Type: "hardBreak"})
			return len(m[0])
		case mark == "color" && m[1] == "" && !slices.Contains(colors, m[3]):
			return len(m[0])
		case mark != "" && m[1] == "":
			p.open(m[0], mark, 1, true)
			p.out[len(p.out)-1].Attrs = With(Attrs{Color: m[3]})
			return len(m[0])
		case mark != "" && p.close(mark, 1) == 0 || mark == "color":
			return len(m[0])
		}
	}
	if m := angled.FindStringSubmatch(rest); m != nil && Safe(m[1]) {
		p.node(Text(m[1], Mark{"link", &Attrs{Href: m[1]}}))
		return len(m[0])
	}
	p.text.WriteByte('<')
	return 1
}

func (p *phrases) done() []Node {
	p.flush()
	nodes := make([]Node, 0, len(p.out))
	var text strings.Builder
	for i, n := range p.out {
		slices.SortFunc(n.Marks, outward)
		if n.Type != "text" {
			nodes = append(nodes, n.Node)
			continue
		}
		text.WriteString(n.Text + strings.Repeat(n.sign, n.count))
		if i+1 < len(p.out) && p.out[i+1].Type == "text" && alike(n.Marks, p.out[i+1].Marks) {
			continue
		}
		if text.Len() > 0 {
			nodes = append(nodes, Text(text.String(), n.Marks...))
			text.Reset()
		}
	}
	return nodes
}

func alike(a, b []Mark) bool {
	return len(a) == len(b) && !slices.ContainsFunc(a, func(m Mark) bool {
		return !slices.ContainsFunc(b, func(other Mark) bool { return m.is(other) })
	})
}

func (m Mark) is(other Mark) bool {
	return m.Type == other.Type && (m.Attrs == other.Attrs || m.Attrs.Said() == other.Attrs.Said())
}
