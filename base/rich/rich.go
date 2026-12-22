package rich

import (
	"regexp"
	"slices"
)

type Node struct {
	Type    string `json:"type"`
	Attrs   Attrs  `json:"attrs,omitzero"`
	Content []Node `json:"content,omitempty"`
	Text    string `json:"text,omitempty"`
	Marks   []Mark `json:"marks,omitempty"`
}

type Mark struct {
	Type  string `json:"type"`
	Attrs Attrs  `json:"attrs,omitzero"`
}

type Attrs struct {
	Level    int    `json:"level,omitempty"`
	Start    int    `json:"start,omitempty"`
	Done     bool   `json:"done,omitempty"`
	Language string `json:"language,omitempty"`
	Kind     string `json:"kind,omitempty"`
	Title    string `json:"title,omitempty"`
	Colspan  int    `json:"colspan,omitempty"`
	Rowspan  int    `json:"rowspan,omitempty"`
	Person   int64  `json:"person,omitempty"`
	File     int64  `json:"file,omitempty"`
	Name     string `json:"name,omitempty"`
	Width    int    `json:"width,omitempty"`
	Day      string `json:"day,omitempty"`
	Text     string `json:"text,omitempty"`
	Color    string `json:"color,omitempty"`
	Href     string `json:"href,omitempty"`
}

func Doc(blocks ...Node) Node {
	if len(blocks) == 0 {
		blocks = []Node{{Type: "paragraph"}}
	}
	return Node{Type: "doc", Content: blocks}
}

func Blocks(mixed []Node) []Node {
	var nodes, run []Node
	flush := func() {
		if run = trimmed(run); len(run) > 0 {
			nodes = append(nodes, Node{Type: "paragraph", Content: run})
		}
		run = nil
	}
	for _, n := range mixed {
		if slices.Contains(inline, n.Type) {
			run = append(run, n)
		} else {
			flush()
			nodes = append(nodes, n)
		}
	}
	flush()
	return nodes
}

func Text(text string, marks ...Mark) Node { return Node{Type: "text", Text: text, Marks: marks} }

func (n Node) Has(mark string) bool {
	return slices.ContainsFunc(n.Marks, func(m Mark) bool { return m.Type == mark })
}

func (n Node) Walk(visit func(Node)) {
	visit(n)
	for _, c := range n.Content {
		c.Walk(visit)
	}
}

func (n Node) Mentions() []int64 {
	return gather(n, func(n Node) []int64 {
		if n.Type == "mention" && n.Attrs.Person != 0 {
			return []int64{n.Attrs.Person}
		}
		return nil
	})
}

func (n Node) Files() []int64 {
	return gather(n, func(n Node) []int64 {
		if n.Attrs.File != 0 {
			return []int64{n.Attrs.File}
		}
		return nil
	})
}

var key = regexp.MustCompile(`(^|[^\pL\pN_/&=.-])([A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,8})\b`)

func (n Node) Keys() []string {
	return gather(n, func(n Node) []string {
		var keys []string
		if n.Type == "text" && !n.Has("code") && !n.Has("link") {
			for _, m := range key.FindAllStringSubmatch(n.Text, -1) {
				keys = append(keys, m[2])
			}
		}
		return keys
	})
}

func gather[T comparable](n Node, of func(Node) []T) []T {
	var all []T
	seen := map[T]bool{}
	n.Walk(func(n Node) {
		for _, v := range of(n) {
			if !seen[v] {
				all, seen[v] = append(all, v), true
			}
		}
	})
	return all
}
