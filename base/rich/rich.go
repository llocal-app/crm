package rich

import (
	"regexp"
	"slices"
	"strings"
)

// Most words have no attributes: a pointer keeps a long text from being a hundred times its size.
type Node struct {
	Type    string `json:"type"`
	Attrs   *Attrs `json:"attrs,omitempty"`
	Content []Node `json:"content,omitempty"`
	Text    string `json:"text,omitempty"`
	Marks   []Mark `json:"marks,omitempty"`
}

type Mark struct {
	Type  string `json:"type"`
	Attrs *Attrs `json:"attrs,omitempty"`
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
	Team     int64  `json:"team,omitempty"`
	Record   int64  `json:"record,omitempty"`
	File     int64  `json:"file,omitempty"`
	Name     string `json:"name,omitempty"`
	Width    int    `json:"width,omitempty"`
	Day      string `json:"day,omitempty"`
	Text     string `json:"text,omitempty"`
	Color    string `json:"color,omitempty"`
	Href     string `json:"href,omitempty"`
}

// Said are the attributes, none of them said where there are none.
func (a *Attrs) Said() Attrs {
	if a == nil {
		return Attrs{}
	}
	return *a
}

// With gives a node or a mark its attributes, where any of them is said.
func With(a Attrs) *Attrs {
	if a == (Attrs{}) {
		return nil
	}
	return &a
}

func Doc(blocks ...Node) Node {
	if len(blocks) == 0 {
		blocks = []Node{{Type: "paragraph"}}
	}
	return Node{Type: "doc", Content: blocks}
}

func Blocks(mixed []Node) []Node {
	var nodes []Node
	from := 0
	flush := func(upTo int) {
		if run := trimmed(mixed[from:upTo:upTo]); len(run) > 0 {
			nodes = append(nodes, Node{Type: "paragraph", Content: run})
		}
		from = upTo + 1
	}
	for i, n := range mixed {
		if !slices.Contains(inline, n.Type) {
			flush(i)
			nodes = append(nodes, n)
		}
	}
	flush(len(mixed))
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

// Simple says that its plain words are all there is to it: paragraphs of text and bare addresses.
func (n Node) Refiled(to map[int64]int64) Node {
	if id := to[n.Attrs.Said().File]; id != 0 {
		a := *n.Attrs
		a.File, n.Attrs = id, &a
	}
	n.Content = slices.Clone(n.Content)
	for i, c := range n.Content {
		n.Content[i] = c.Refiled(to)
	}
	return n
}

// Loose is the document for another app, which has its own people and files: here they are only what they are called.
func (n Node) Loose(name func(Attrs) string) Node {
	switch {
	case n.Type == "mention":
		return Text(n.Attrs.Said().called(name))
	case n.Type == "media":
		return Node{Type: "paragraph", Content: []Node{Text(n.Attrs.Said().Name)}}
	case n.Attrs.Said().File != 0:
		return Text(n.Attrs.Name)
	}
	n.Content = slices.Clone(n.Content)
	for i, c := range n.Content {
		n.Content[i] = c.Loose(name)
	}
	return n
}

func (n Node) Simple() bool {
	simple := true
	n.Walk(func(n Node) {
		bare := len(n.Marks) == 0 || len(n.Marks) == 1 && n.Marks[0].Attrs.Said().Href == n.Text && n.Text != ""
		simple = simple && bare && slices.Contains([]string{"doc", "paragraph", "text", "hardBreak"}, n.Type)
	})
	return simple
}

func (n Node) Empty() bool {
	empty := true
	n.Walk(func(n Node) {
		empty = empty && strings.TrimSpace(n.Text) == "" && !slices.Contains([]string{"mention", "emoji", "date", "status", "file", "media", "rule", "table"}, n.Type)
	})
	return empty
}

func (n Node) Mentions() (people, teams []int64) {
	return n.mentioned(func(a Attrs) int64 { return a.Person }), n.mentioned(func(a Attrs) int64 { return a.Team })
}

// Records are those it mentions, as #general does a channel.
func (n Node) Records() []int64 { return n.mentioned(func(a Attrs) int64 { return a.Record }) }

func (n Node) mentioned(id func(Attrs) int64) []int64 {
	return gather(n, func(n Node) []int64 {
		if n.Type == "mention" && id(n.Attrs.Said()) != 0 {
			return []int64{id(*n.Attrs)}
		}
		return nil
	})
}

func (n Node) Files() []int64 {
	return gather(n, func(n Node) []int64 {
		if n.Attrs.Said().File != 0 {
			return []int64{n.Attrs.File}
		}
		return nil
	})
}

// Keyed finds a record's key, as pattern writes one, where it stands as a word of its own.
func Keyed(pattern string) *regexp.Regexp {
	return regexp.MustCompile(`(^|[^\pL\pN_/&=.-])(` + pattern + `)\b`)
}

func (n Node) Keys(key *regexp.Regexp) []string {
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
