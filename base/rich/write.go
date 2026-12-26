package rich

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

type writer struct {
	name  func(Attrs) string
	plain bool
}

// Plain and Markdown are given what a mention's person or team is called now, and a record with its sign: #general.
func (n Node) Plain(name func(Attrs) string) string {
	return writer{name, true}.blocks(n.Content, false)
}

func (n Node) Markdown(name func(Attrs) string) string {
	return writer{name, false}.blocks(n.Content, false)
}

func (a Attrs) called(name func(Attrs) string) string {
	switch {
	case a.Record != 0:
		return name(a)
	case a.Person == 0 && a.Team == 0:
		return "@" + a.Name
	}
	return "@" + name(a)
}

func (w writer) blocks(nodes []Node, tight bool) string {
	var b strings.Builder
	for i, n := range nodes {
		switch {
		case i == 0:
		case tight && i == 1 && strings.HasSuffix(n.Type, "List") && n.Attrs.Said().Start == 0 && nodes[0].Type == "paragraph":
			b.WriteString("\n")
		default:
			b.WriteString("\n\n")
		}
		b.WriteString(w.block(n))
	}
	return b.String()
}

func (w writer) block(n Node) string {
	switch n.Type {
	case "paragraph":
		text := w.line(n.Content)
		if w.plain {
			return text
		}
		if ends, ok := strings.CutSuffix(text, "\\\n"); ok {
			text = ends + "<br>"
		}
		return starts.ReplaceAllString(text, `$1\$2`)
	case "heading":
		return w.only(strings.Repeat("#", n.Attrs.Said().Level)+" ") + strings.ReplaceAll(w.line(n.Content), "\\\n", " ")
	case "bulletList", "orderedList", "taskList":
		return w.list(n)
	case "codeBlock":
		code := words(n)
		if w.plain {
			return code
		}
		fence := strings.Repeat("`", max(3, ticks(code)+1))
		return fence + n.Attrs.Said().Language + "\n" + code + "\n" + fence
	case "blockquote":
		return hang(w.blocks(n.Content, false), "> ", "> ")
	case "panel":
		if w.plain {
			return w.blocks(n.Content, false)
		}
		return hang("[!"+alerts[n.Attrs.Said().Kind]+"]\n"+w.blocks(n.Content, false), "> ", "> ")
	case "expand":
		if w.plain {
			return n.Attrs.Said().Title + "\n\n" + w.blocks(n.Content, false)
		}
		return "<details><summary>" + w.escape(n.Attrs.Said().Title, true) + "</summary>\n\n" + w.blocks(n.Content, false) + "\n\n</details>"
	case "rule":
		return "---"
	case "table":
		return w.table(n)
	case "media":
		if w.plain {
			return n.Attrs.Said().Name
		}
		size := ""
		if n.Attrs.Said().Width > 0 {
			size = fmt.Sprintf("?width=%d", n.Attrs.Said().Width)
		}
		return fmt.Sprintf("![%s](file:%d%s)", w.escape(n.Attrs.Said().Name, true), n.Attrs.Said().File, size)
	}
	panic("rich: no way to write a " + n.Type)
}

var alerts = map[string]string{"info": "NOTE", "note": "IMPORTANT", "success": "TIP", "warning": "WARNING", "error": "CAUTION", "decision": "DECISION"}

func (w writer) only(markdown string) string {
	if w.plain {
		return ""
	}
	return markdown
}

func (w writer) list(n Node) string {
	items := make([]string, len(n.Content))
	for i, item := range n.Content {
		mark := "- "
		switch {
		case n.Type == "orderedList":
			mark = fmt.Sprintf("%d. ", max(n.Attrs.Said().Start, 1)+i)
		case item.Type == "taskItem" && item.Attrs.Said().Done:
			mark = w.only("- ") + "[x] "
		case item.Type == "taskItem":
			mark = w.only("- ") + "[ ] "
		}
		indent := len(mark)
		if item.Type == "taskItem" {
			indent = 2
		}
		items[i] = hang(w.blocks(item.Content, true), mark, strings.Repeat(" ", indent))
	}
	return strings.Join(items, "\n")
}

func (w writer) table(n Node) string {
	var lines []string
	for i, row := range n.Content {
		var cells []string
		for _, c := range row.Content {
			cells = append(cells, w.cell(c))
			for range c.Attrs.Said().Colspan - 1 {
				cells = append(cells, "")
			}
		}
		if w.plain {
			lines = append(lines, strings.Join(cells, "\t"))
			continue
		}
		ruler := "|" + strings.Repeat(" --- |", len(cells))
		if i == 0 && len(row.Content) > 0 && row.Content[0].Type == "tableCell" {
			lines = append(lines, "|"+strings.Repeat("  |", len(cells)), ruler)
		}
		lines = append(lines, "| "+strings.Join(cells, " | ")+" |")
		if len(lines) == 1 {
			lines = append(lines, ruler)
		}
	}
	return strings.Join(lines, "\n")
}

func (w writer) cell(n Node) string {
	text := w.blocks(n.Content, false)
	if w.plain {
		return strings.ReplaceAll(text, "\n", " ")
	}
	return strings.NewReplacer("\\\n", "<br>", "\n\n", "<br>", "\n", "<br>", "|", `\|`).Replace(text)
}

func (w writer) line(nodes []Node) string { return w.marked(nodes, marks) }

func (w writer) marked(nodes []Node, left []string) string {
	var b strings.Builder
	if len(left) == 0 {
		for _, n := range nodes {
			b.WriteString(w.leaf(n))
		}
		return b.String()
	}
	for len(nodes) > 0 {
		m, ok := nodes[0].mark(left[0])
		run := 1
		for run < len(nodes) {
			if next, also := nodes[run].mark(left[0]); !next.is(m) || also != ok {
				break
			}
			run++
		}
		text := w.marked(nodes[:run], left[1:])
		if ok {
			text = w.wrap(m, text, nodes[:run])
		}
		b.WriteString(text)
		nodes = nodes[run:]
	}
	return b.String()
}

func (n Node) mark(kind string) (Mark, bool) {
	for _, m := range n.Marks {
		if m.Type == kind {
			return m, true
		}
	}
	return Mark{}, false
}

var signs = map[string][2]string{
	"strong": {"**", "**"}, "em": {"*", "*"}, "strike": {"~~", "~~"},
	"underline": {"<u>", "</u>"}, "sub": {"<sub>", "</sub>"}, "sup": {"<sup>", "</sup>"},
}

func (w writer) wrap(m Mark, text string, nodes []Node) string {
	bare := words(Node{Content: nodes}) == m.Attrs.Said().Href
	switch {
	case w.plain && m.Type == "link" && !bare:
		return text + " (" + m.Attrs.Said().Href + ")"
	case w.plain:
		return text
	case m.Type == "link" && bare:
		return "<" + m.Attrs.Said().Href + ">"
	case m.Type == "link" && strings.ContainsAny(m.Attrs.Said().Href, "() "):
		return "[" + text + "](<" + m.Attrs.Said().Href + ">)"
	case m.Type == "link":
		return "[" + text + "](" + m.Attrs.Said().Href + ")"
	case m.Type == "code":
		fence := strings.Repeat("`", ticks(text)+1)
		if strings.HasPrefix(text, "`") || strings.HasSuffix(text, "`") {
			text = " " + text + " "
		}
		return fence + text + fence
	}
	inner := strings.TrimSpace(text)
	if inner == "" {
		return text
	}
	open, shut := signs[m.Type][0], signs[m.Type][1]
	if m.Type == "color" {
		open, shut = `<font color="`+m.Attrs.Said().Color+`">`, "</font>"
	}
	before, after, _ := strings.Cut(text, inner)
	return before + open + inner + shut + after
}

func (w writer) leaf(n Node) string {
	a := n.Attrs.Said()
	label, to := "", ""
	switch n.Type {
	case "hardBreak":
		if w.plain {
			return "\n"
		}
		return "\\\n"
	case "emoji":
		return ":" + a.Name + ":"
	case "mention":
		label, to = a.called(w.name), "mention:"
		switch {
		case a.Person != 0:
			to = fmt.Sprintf("mention:%d", a.Person)
		case a.Team != 0:
			to = fmt.Sprintf("mention:team-%d", a.Team)
		case a.Record != 0:
			to = fmt.Sprintf("mention:record-%d", a.Record)
		}
	case "date":
		label, to = a.Day, "date:"+a.Day
	case "status":
		label, to = a.Text, "status:"+a.Color
	case "file":
		label, to = a.Name, fmt.Sprintf("file:%d", a.File)
	default:
		if n.Has("code") {
			return n.Text
		}
		return w.escape(n.Text, n.Has("link"))
	}
	if w.plain {
		return label
	}
	return "[" + w.escape(label, true) + "](" + to + ")"
}

var (
	entity = regexp.MustCompile(`^&#?\w+;`)
	starts = regexp.MustCompile(`(?m)^( *\d{0,9})((?:#{1,6}|[-+.)])(?:\s|$)|>|-{3}|=+$|\[[ xX]\]\s|\[!)`)
)

func (w writer) escape(text string, label bool) string {
	if w.plain {
		return text
	}
	label = label || strings.Contains(text, "](")
	var b strings.Builder
	prev := ' '
	for i, r := range text {
		next, _ := utf8.DecodeRuneInString(text[i+utf8.RuneLen(r):])
		switch {
		case strings.ContainsRune("\\`*", r),
			r == '_' && !(wordy(prev) && wordy(next)),
			r == '~' && (prev == '~' || next == '~'),
			r == '<' && (unicode.IsLetter(next) || strings.ContainsRune("/!", next)),
			r == '&' && entity.MatchString(text[i:]),
			label && (r == '[' || r == ']'):
			b.WriteByte('\\')
		}
		b.WriteRune(r)
		prev = r
	}
	return b.String()
}

// ticks is the longest run of them.
func ticks(text string) (most int) {
	run := 0
	for i := range len(text) {
		if run++; text[i] != '`' {
			run = 0
		}
		most = max(most, run)
	}
	return most
}

func wordy(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func words(n Node) string {
	var b strings.Builder
	n.Walk(func(n Node) { b.WriteString(n.Text) })
	return b.String()
}

func hang(text, first, rest string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		switch {
		case i == 0:
			lines[i] = first + line
		case line == "":
			lines[i] = strings.TrimRight(rest, " ")
		default:
			lines[i] = rest + line
		}
	}
	return strings.Join(lines, "\n")
}
