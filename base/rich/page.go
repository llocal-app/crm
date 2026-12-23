package rich

import (
	"encoding/json"
	"errors"
	"html"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	unread    = regexp.MustCompile(`(?is)<!--.*?(-->|$)|<(?:script|style|head|title|template|svg)\b.*?(</(?:script|style|head|title|template|svg)\s*>|$)`)
	element   = regexp.MustCompile(`^<(/?)([a-zA-Z][a-zA-Z0-9]*)((?:[^<>"']|"[^"]*"|'[^']*')*)>`)
	attribute = regexp.MustCompile(`(?i)([a-z]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	paged     = regexp.MustCompile(`(?i)^\s*<(p|div|h[1-6]|ul|ol|blockquote|pre|table|section|article|html|body|meta|br|!doctype)\b[^>]*>`)
	spaces    = regexp.MustCompile(`[ \t\r\n\f]+`)
)

// From reads what is sent: a document, a web page's HTML, or Markdown with its lines as they were typed.
func From(text string) (Node, error) {
	var head struct{ Type string }
	switch {
	case strings.HasPrefix(text, "{") && json.Unmarshal([]byte(text), &head) == nil && head.Type == "doc":
		return Read([]byte(text))
	case paged.MatchString(text):
		doc := FromHTML(text)
		return doc, doc.check(1)
	}
	if len(text) > MaxText {
		return Node{}, errors.New("this text is too long")
	}
	return FromLines(text), nil
}

// Stored reads what a table holds: a document, or the HTML kept before there were any.
func Stored(text string) Node {
	if doc, err := Read([]byte(text)); err == nil {
		return doc
	}
	return FromHTML(text)
}

var holders = map[string]string{"blockquote": "blockquote", "ul": "bulletList", "ol": "orderedList", "li": "listItem", "pre": "codeBlock",
	"table": "table", "tr": "tableRow", "th": "tableHeader", "td": "tableCell"}

type page struct {
	open  []Node
	marks []Mark
}

func FromHTML(text string) Node {
	p := &page{open: []Node{{Type: "doc"}}}
	for text = unread.ReplaceAllString(text, ""); text != ""; {
		at := strings.IndexByte(text, '<')
		if at < 0 {
			at = len(text)
		}
		if at == 0 {
			if m := element.FindStringSubmatch(text); m != nil {
				p.tag(strings.ToLower(m[2]), m[1] == "/", m[3])
				text = text[len(m[0]):]
				continue
			}
			at = 1
		}
		p.words(html.UnescapeString(text[:at]))
		text = text[at:]
	}
	for len(p.open) > 1 {
		p.shut()
	}
	return Doc(p.filled(p.open[0]).Content...)
}

func (p *page) last() *Node { return &p.open[len(p.open)-1] }

func (p *page) words(text string) {
	in := p.last()
	if in.Type == "codeBlock" {
		in.Content = append(in.Content, Text(text))
		return
	}
	text = spaces.ReplaceAllString(text, " ")
	if text != "" {
		in.Content = append(in.Content, Text(text, slices.SortedStableFunc(slices.Values(p.marks), outward)...))
	}
}

func (p *page) tag(name string, end bool, rest string) {
	kind, mark := holders[name], tags[name]
	switch {
	case p.last().Type == "codeBlock" && kind != "codeBlock":
		if name == "br" {
			p.words("\n")
		}
	case name == "br":
		p.last().Content = append(p.last().Content, Node{Type: "hardBreak"})
	case name == "hr" || name == "img":
		p.alone(name, rest)
	case len(name) == 2 && name[0] == 'h' && name[1] >= '1' && name[1] <= '6':
		p.block("heading", end, Attrs{Level: int(name[1] - '0')})
	case kind != "":
		p.block(kind, end, numbers(kind, rest))
	case slices.Contains([]string{"p", "div", "section", "header", "footer", "dd", "dt"}, name):
		p.block("paragraph", end, Attrs{})
	case name == "a" || mark != "" && mark != "color":
		p.mark(name, mark, end, rest)
	}
}

func (p *page) alone(name, rest string) {
	if name == "hr" {
		p.block("paragraph", true, Attrs{})
		p.last().Content = append(p.last().Content, Node{Type: "rule"})
		return
	}
	if set := settings(rest); Safe(set["src"]) && set["alt"] != "" {
		p.last().Content = append(p.last().Content, Text(set["alt"], Mark{"link", &Attrs{Href: set["src"]}}))
	}
}

func (p *page) mark(name, mark string, end bool, rest string) {
	if name == "a" {
		mark = "link"
	}
	p.marks = slices.DeleteFunc(p.marks, func(m Mark) bool { return m.Type == mark })
	if href := strings.TrimSpace(settings(rest)["href"]); !end && (mark != "link" || Safe(href)) {
		p.marks = append(p.marks, Mark{mark, saying(Attrs{Href: href})})
	}
}

// A line is a paragraph or a heading: whatever opens after one ends it.
func line(kind string) bool { return kind == "paragraph" || kind == "heading" }

func (p *page) block(kind string, end bool, attrs Attrs) {
	if line(p.last().Type) {
		p.shut()
	}
	if end {
		if at := p.nearest(kind); at > 0 && !line(kind) {
			for len(p.open) > at {
				p.shut()
			}
		}
		return
	}
	if within := map[string][]string{"listItem": {"bulletList", "orderedList"}, "tableRow": {"table"}, "tableCell": {"tableRow"}, "tableHeader": {"tableRow"}}[kind]; within != nil {
		at := 0
		for _, holder := range within {
			at = max(at, p.nearest(holder))
		}
		if at == 0 {
			return
		}
		for len(p.open) > at+1 {
			p.shut()
		}
	}
	if len(p.open) < deepest {
		p.open = append(p.open, Node{Type: kind, Attrs: saying(attrs)})
	}
}

func (p *page) nearest(kind string) int {
	for i := len(p.open) - 1; i > 0; i-- {
		if p.open[i].Type == kind {
			return i
		}
	}
	return 0
}

func (p *page) shut() {
	n := p.filled(*p.last())
	p.open = p.open[:len(p.open)-1]
	if line(n.Type) && len(n.Content) == 0 || shapes[n.Type].holds != nil && !line(n.Type) && n.Type != "codeBlock" && len(n.Content) == 0 {
		return
	}
	p.last().Content = append(p.last().Content, n)
}

func (p *page) filled(n Node) Node {
	switch n.Type {
	case "paragraph", "heading":
		n.Content = trimmed(n.Content)
	case "codeBlock":
		if text := strings.Trim(words(n), "\n"); text != "" {
			n.Content = []Node{Text(text)}
		} else {
			n.Content = nil
		}
	case "doc", "blockquote", "listItem", "tableCell", "tableHeader":
		if n.Content = Blocks(n.Content); n.Type != "doc" {
			n.Content = filled(n.Content)
		}
	default:
		var kept []Node
		for _, c := range n.Content {
			if slices.Contains(shapes[n.Type].holds, c.Type) {
				kept = append(kept, c)
			} else if strings.HasSuffix(c.Type, "List") && len(kept) > 0 {
				kept[len(kept)-1].Content = append(kept[len(kept)-1].Content, c)
			}
		}
		n.Content = kept
	}
	return n
}

func settings(rest string) map[string]string {
	set := map[string]string{}
	for _, m := range attribute.FindAllStringSubmatch(rest, -1) {
		set[strings.ToLower(m[1])] = html.UnescapeString(m[2] + m[3] + m[4])
	}
	return set
}

func numbers(kind, rest string) Attrs {
	if shapes[kind].attrs == nil {
		return Attrs{}
	}
	set := settings(rest)
	number := func(name string) int { n, _ := strconv.Atoi(set[name]); return n }
	a, ok := shapes[kind].attrs(Attrs{Colspan: number("colspan"), Rowspan: number("rowspan"), Start: number("start")})
	if !ok {
		return Attrs{}
	}
	return a
}
