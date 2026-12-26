package rich

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	MaxBytes = 1 << 20
	// MaxText is the most Markdown that is read: a byte of it can make a node.
	MaxText  = 128 << 10
	MaxDepth = 50
)

// Emoji is what one of a company's own may be called.
var Emoji = regexp.MustCompile(`^[\pL\pN_+'-]{1,100}$`)

type shape struct {
	holds []string
	attrs func(a Attrs) (Attrs, bool)
}

var (
	blocks = []string{"paragraph", "heading", "bulletList", "orderedList", "taskList", "codeBlock", "blockquote", "panel", "expand", "rule", "table", "media"}
	inline = []string{"text", "hardBreak", "mention", "emoji", "date", "status", "file"}
	kinds  = []string{"info", "note", "success", "warning", "error", "decision"}
	colors = []string{"neutral", "purple", "blue", "red", "yellow", "green"}
)

var shapes = map[string]shape{
	"doc":        {holds: blocks},
	"paragraph":  {holds: inline},
	"heading":    {inline, func(a Attrs) (Attrs, bool) { return Attrs{Level: a.Level}, 1 <= a.Level && a.Level <= 6 }},
	"bulletList": {holds: []string{"listItem"}},
	"orderedList": {[]string{"listItem"}, func(a Attrs) (Attrs, bool) {
		return Attrs{Start: unsaid(a.Start)}, 0 <= a.Start && a.Start < 1e9
	}},
	"listItem":    {holds: blocks},
	"taskList":    {holds: []string{"taskItem"}},
	"taskItem":    {blocks, func(a Attrs) (Attrs, bool) { return Attrs{Done: a.Done}, true }},
	"codeBlock":   {[]string{"text"}, func(a Attrs) (Attrs, bool) { return Attrs{Language: a.Language}, len(a.Language) <= 40 }},
	"blockquote":  {holds: blocks},
	"panel":       {blocks, func(a Attrs) (Attrs, bool) { return Attrs{Kind: a.Kind}, slices.Contains(kinds, a.Kind) }},
	"expand":      {blocks, func(a Attrs) (Attrs, bool) { return Attrs{Title: a.Title}, true }},
	"rule":        {},
	"table":       {holds: []string{"tableRow"}},
	"tableRow":    {holds: []string{"tableHeader", "tableCell"}},
	"tableHeader": {blocks, spans},
	"tableCell":   {blocks, spans},
	"media": {nil, func(a Attrs) (Attrs, bool) {
		return Attrs{File: a.File, Name: a.Name, Width: a.Width}, a.File > 0 && 0 <= a.Width && a.Width <= 10_000
	}},

	"text":      {},
	"hardBreak": {},
	"file":      {nil, func(a Attrs) (Attrs, bool) { return Attrs{File: a.File, Name: a.Name}, a.File > 0 }},
	"emoji":     {nil, func(a Attrs) (Attrs, bool) { return Attrs{Name: a.Name}, Emoji.MatchString(a.Name) }},
	"date": {nil, func(a Attrs) (Attrs, bool) {
		_, err := time.Parse(time.DateOnly, a.Day)
		return Attrs{Day: a.Day}, err == nil
	}},
	"status": {nil, func(a Attrs) (Attrs, bool) {
		return Attrs{Text: a.Text, Color: a.Color}, a.Text != "" && slices.Contains(colors, a.Color)
	}},
	"mention": {nil, func(a Attrs) (Attrs, bool) {
		switch {
		case a.Person != 0:
			return Attrs{Person: a.Person}, a.Person > 0
		case a.Team != 0:
			return Attrs{Team: a.Team}, a.Team > 0
		case a.Record != 0:
			return Attrs{Record: a.Record}, a.Record > 0
		}
		return Attrs{Name: a.Name}, a.Name != ""
	}},
}

var marks = []string{"link", "strong", "em", "underline", "strike", "sub", "sup", "color", "code"}

func spans(a Attrs) (Attrs, bool) {
	return Attrs{Colspan: unsaid(a.Colspan), Rowspan: unsaid(a.Rowspan)}, 0 <= a.Colspan && a.Colspan <= 100 && 0 <= a.Rowspan && a.Rowspan <= 1000
}

func unsaid(n int) int {
	if n == 1 {
		return 0
	}
	return n
}

func parsed(raw []byte) (Node, error) {
	var n Node
	if len(raw) > MaxBytes {
		return n, errors.New("this text is too long")
	}
	if err := json.Unmarshal(raw, &n); err != nil {
		return n, fmt.Errorf("this text is not a document: %w", err)
	}
	if n.Type != "doc" {
		return n, errors.New("a document starts with a doc")
	}
	return n, n.check(1)
}

func (n *Node) check(depth int) error {
	s := shapes[n.Type]
	ok := true
	if a := n.Attrs.Said(); s.attrs == nil {
		n.Attrs = nil
	} else if a, ok = s.attrs(a); ok {
		n.Attrs = With(a)
	} else {
		return fmt.Errorf("a %s has attributes it cannot have", n.Type)
	}
	if (n.Type == "text") != (n.Text != "") {
		return fmt.Errorf("a %s and its words do not go together", n.Type)
	}
	if depth > MaxDepth {
		return errors.New("this text has too many parts, one inside another")
	}
	if len(n.Content) == 0 && slices.Contains(s.holds, "paragraph") {
		n.Content = []Node{{Type: "paragraph"}}
	}
	if len(n.Content) == 0 && (strings.HasSuffix(n.Type, "List") || n.Type == "table") {
		return fmt.Errorf("a %s has something in it", n.Type)
	}
	for i := range n.Content {
		c := &n.Content[i]
		if !slices.Contains(s.holds, c.Type) {
			return fmt.Errorf("a %s cannot hold a %q", n.Type, c.Type)
		}
		if len(c.Marks) > 0 && (n.Type == "codeBlock" || !slices.Contains(inline, c.Type)) {
			return fmt.Errorf("a %s in a %s takes no marks", c.Type, n.Type)
		}
		if err := errors.Join(c.checkMarks(), c.check(depth+1)); err != nil {
			return err
		}
	}
	return nil
}

func (n *Node) checkMarks() error {
	for i := range n.Marks {
		m := &n.Marks[i]
		href, color := m.Attrs.Said().Href, m.Attrs.Said().Color
		m.Attrs = nil
		switch {
		case !slices.Contains(marks, m.Type):
			return fmt.Errorf("there is no mark called %q", m.Type)
		case m.Type == "link" && !Safe(href):
			return fmt.Errorf("%q is not an address a link can go to", href)
		case m.Type == "link":
			m.Attrs = &Attrs{Href: href}
		case m.Type == "color" && !slices.Contains(colors, color):
			return fmt.Errorf("%q is not a colour words can have", color)
		case m.Type == "color":
			m.Attrs = &Attrs{Color: color}
		}
	}
	slices.SortStableFunc(n.Marks, outward)
	n.Marks = slices.CompactFunc(n.Marks, func(a, b Mark) bool { return a.Type == b.Type })
	return nil
}

func outward(a, b Mark) int { return slices.Index(marks, a.Type) - slices.Index(marks, b.Type) }

func Safe(href string) bool {
	u, err := url.Parse(href)
	if err != nil {
		return false
	}
	switch u.Scheme {
	case "http", "https":
		return u.Host != ""
	case "mailto", "tel":
		return u.Opaque != ""
	}
	return false
}
