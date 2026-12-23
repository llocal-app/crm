package rich

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	heading = regexp.MustCompile(`^ {0,3}(#{1,6})(?:\s+(.*?))??(?:\s+#+)?\s*$`)
	fence   = regexp.MustCompile("^\\s*(`{3,}|~{3,})\\s*([\\w+#.-]{0,40})[^`]*$")
	ruler   = regexp.MustCompile(`^ {0,3}(?:(?:\*\s*){3,}|(?:-\s*){3,}|(?:_\s*){3,})$`)
	item    = regexp.MustCompile(`^(\s*)([-*+]|(\d{1,9})[.)])(\s+|$)`)
	task    = regexp.MustCompile(`^\[([ xX])\](?:\s+|$)`)
	alert   = regexp.MustCompile(`^\s*\[!(\w+)\]\s*$`)
	columns = regexp.MustCompile(`^\s*\|?\s*:?-+:?\s*(?:\|\s*:?-+:?\s*)*\|?\s*$`)
	folded  = regexp.MustCompile(`(?i)^\s*<details[^>]*>`)
	summary = regexp.MustCompile(`(?is)^\s*<summary>(.*?)</summary>`)
	under   = regexp.MustCompile(`^ {0,3}(=+|-+)\s*$`)
)

const (
	deepest = MaxDepth - 8
	widest  = 100
	// padded is how many cells a table's short rows are filled up to: one of a thousand columns costs a row two bytes.
	padded = 10_000
	// widestOf is how many cells a table has at the most: what comes after them stays the lines it is.
	widestOf = 2 * padded
)

// kept is whether a paragraph's lines stay lines, as in what people type, or run on as in a file.
type kept bool

func (k kept) doc(text string) Node {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\x00", "")
	return Doc(k.read(strings.Split(text, "\n"), 1)...)
}

var broken = regexp.MustCompile(`(?:^|[^\\])(?:\\\\)*\\$|  $`)

func (k kept) join(lines []string) string {
	var b strings.Builder
	for i, line := range lines {
		b.WriteString(line)
		if i == len(lines)-1 {
			break
		}
		if bool(k) && !broken.MatchString(line) {
			b.WriteByte('\\')
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func (k kept) read(lines []string, depth int) []Node {
	var nodes []Node
	add := func(n ...Node) { nodes = append(nodes, n...) }
	if depth > deepest {
		return paragraphs(strings.Join(lines, "\n"))
	}
	for i := 0; i < len(lines); {
		line := lines[i]
		from := i
		i++
		switch {
		case strings.TrimSpace(line) == "":
		case strings.HasPrefix(strings.TrimSpace(line), "<!--"):
			for i--; i < len(lines) && !strings.Contains(lines[i], "-->"); i++ {
			}
			i++
		case indent(line) >= 4:
			for i < len(lines) && (indent(lines[i]) >= 4 || strings.TrimSpace(lines[i]) == "") {
				i++
			}
			add(code("", strings.TrimRight(strings.Join(dedent(lines[from:i], 4), "\n"), "\n ")))
		case fence.MatchString(line):
			m := fence.FindStringSubmatch(line)
			for i < len(lines) && !closes(lines[i], m[1]) {
				i++
			}
			add(code(m[2], strings.Join(dedent(lines[from+1:i], indent(line)), "\n")))
			i++
		case heading.MatchString(line):
			m := heading.FindStringSubmatch(line)
			add(Node{Type: "heading", Attrs: &Attrs{Level: len(m[1])}, Content: flat(phrase(m[2]))})
		case ruler.MatchString(line):
			add(Node{Type: "rule"})
		case folded.MatchString(line):
			for open := opens(line); i < len(lines) && open > 0; i++ {
				open += opens(lines[i])
			}
			add(k.expand(lines[from:i], depth))
		case strings.HasPrefix(strings.TrimSpace(line), ">"):
			for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), ">") {
				i++
			}
			add(k.quoted(lines[from:i], depth))
		case item.MatchString(line):
			var list Node
			list, i = k.readList(lines, from, depth)
			add(list)
		case tabled(lines[from:]):
			wide := len(cells(line))
			for i++; i < len(lines) && strings.Contains(lines[i], "|") && (i-from)*wide < widestOf; i++ {
			}
			add(readTable(lines[from:i]))
		default:
			for i < len(lines) && !interrupts(lines[i:]) && !under.MatchString(lines[i]) {
				i++
			}
			text := k.join(lines[from:i])
			if i < len(lines) && under.MatchString(lines[i]) {
				level := 1
				if strings.Contains(lines[i], "-") {
					level = 2
				}
				add(Node{Type: "heading", Attrs: &Attrs{Level: level}, Content: flat(phrase(text))})
				i++
			} else {
				add(paragraphs(text)...)
			}
		}
	}
	return nodes
}

func interrupts(lines []string) bool {
	line := strings.TrimSpace(lines[0])
	if first, _ := utf8.DecodeRuneInString(line); unicode.IsLetter(first) {
		return tabled(lines)
	}
	m := item.FindStringSubmatch(line)
	return line == "" || line[0] == '>' || strings.HasPrefix(line, "<!--") || m != nil && len(line) > len(m[0]) && (m[3] == "" || m[3] == "1") ||
		heading.MatchString(line) || fence.MatchString(line) || ruler.MatchString(line) || folded.MatchString(line) || tabled(lines)
}

func (k kept) readList(lines []string, i, depth int) (Node, int) {
	var list Node
	base := indent(lines[i])
	for i < len(lines) {
		m := item.FindStringSubmatch(lines[i])
		if m == nil || indent(lines[i]) >= base+2 && list.Type != "" || ruler.MatchString(lines[i]) {
			break
		}
		own := []string{lines[i][len(m[0]):]}
		kind, entry := "bulletList", Node{Type: "listItem"}
		if m[3] != "" {
			kind = "orderedList"
		} else if done := task.FindStringSubmatch(own[0]); done != nil {
			kind, entry = "taskList", Node{Type: "taskItem", Attrs: With(Attrs{Done: done[1] != " "})}
			own[0] = own[0][len(done[0]):]
		}
		if list.Type == "" {
			list.Type = kind
			if start, _ := strconv.Atoi(m[3]); start != 1 {
				list.Attrs = With(Attrs{Start: start})
			}
		} else if list.Type != kind {
			break
		}
		for i++; i < len(lines); i++ {
			next := filledLine(lines, i)
			inside := next < len(lines) && indent(lines[next]) >= base+2
			if !inside && (next > i || item.MatchString(lines[i]) || interrupts(lines[i:])) {
				break
			}
			own = append(own, dedent(lines[i:next+1], len(m[0]))...)
			i = next
		}
		entry.Content = filled(k.read(own, depth+2))
		list.Content = append(list.Content, entry)
		if next := filledLine(lines, i); next < len(lines) && item.MatchString(lines[next]) {
			i = next
		}
	}
	return list, i
}

func filledLine(lines []string, i int) int {
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	return i
}

func (k kept) quoted(lines []string, depth int) Node {
	inner := make([]string, len(lines))
	for i, line := range lines {
		inner[i] = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(line), ">"), " ")
	}
	if m := alert.FindStringSubmatch(inner[0]); m != nil {
		for kind, name := range alerts {
			if strings.EqualFold(name, m[1]) {
				return Node{Type: "panel", Attrs: &Attrs{Kind: kind}, Content: filled(k.read(inner[1:], depth+1))}
			}
		}
	}
	return Node{Type: "blockquote", Content: filled(k.read(inner, depth+1))}
}

func opens(line string) int {
	line = strings.ToLower(line)
	return strings.Count(line, "<details") - strings.Count(line, "</details>")
}

func (k kept) expand(lines []string, depth int) Node {
	text := strings.Join(lines, "\n")
	text = text[len(folded.FindString(text)):]
	text = strings.TrimSuffix(strings.TrimSpace(text), "</details>")
	n := Node{Type: "expand"}
	if m := summary.FindStringSubmatch(text); m != nil {
		n.Attrs = With(Attrs{Title: words(Node{Content: phrase(m[1])})})
		text = text[len(m[0]):]
	}
	n.Content = filled(k.read(strings.Split(text, "\n"), depth+1))
	return n
}

func tabled(lines []string) bool {
	return len(lines) > 1 && strings.Contains(lines[0], "|") && strings.Count(lines[0], "|") <= widest && columns.MatchString(lines[1]) && len(cells(lines[0])) == len(cells(lines[1]))
}

func readTable(lines []string) Node {
	table := Node{Type: "table"}
	wide := len(cells(lines[0]))
	for i, line := range lines {
		texts := cells(line)
		if i*wide <= padded {
			texts = append(texts, make([]string, wide)...)
		}
		texts = texts[:min(wide, len(texts))]
		kind := "tableCell"
		if i == 0 {
			kind = "tableHeader"
		}
		if i == 1 || i == 0 && len(lines) > 2 && strings.Join(texts, "") == "" {
			continue
		}
		row := Node{Type: "tableRow"}
		for _, text := range texts {
			row.Content = append(row.Content, Node{Type: kind, Content: filled(paragraphs(text))})
		}
		table.Content = append(table.Content, row)
	}
	return table
}

func cells(line string) []string {
	line = strings.TrimPrefix(strings.TrimSpace(line), "|")
	if strings.HasSuffix(line, "|") && !strings.HasSuffix(line, `\|`) {
		line = line[:len(line)-1]
	}
	texts := strings.Split(strings.ReplaceAll(line, `\|`, "\x00"), "|")
	for i, text := range texts {
		texts[i] = strings.TrimSpace(strings.ReplaceAll(text, "\x00", "|"))
	}
	return texts
}

func code(language, text string) Node {
	n := Node{Type: "codeBlock", Attrs: With(Attrs{Language: language})}
	if text != "" {
		n.Content = []Node{Text(text)}
	}
	return n
}

func filled(nodes []Node) []Node { return Doc(nodes...).Content }

func paragraphs(text string) []Node { return Blocks(phrase(text)) }

func trimmed(nodes []Node) []Node {
	if len(nodes) > 0 && nodes[0].Type == "text" {
		nodes[0].Text = strings.TrimLeft(nodes[0].Text, " ")
	}
	if last := len(nodes) - 1; last >= 0 && nodes[last].Type == "text" {
		nodes[last].Text = strings.TrimRight(nodes[last].Text, " ")
	}
	return slices.DeleteFunc(nodes, func(n Node) bool { return n.Type == "text" && n.Text == "" })
}

func flat(nodes []Node) []Node {
	for i, n := range nodes {
		if n.Type == "media" {
			nodes[i] = Node{Type: "file", Attrs: &Attrs{File: n.Attrs.File, Name: n.Attrs.Name}}
		}
	}
	return trimmed(nodes)
}

func closes(line, mark string) bool {
	line = strings.TrimSpace(line)
	return len(line) >= len(mark) && strings.Trim(line, mark[:1]) == ""
}

func indent(line string) int {
	n := 0
	for _, r := range line {
		switch r {
		case ' ':
			n++
		case '\t':
			n += 4
		default:
			return n
		}
	}
	return n
}

func dedent(lines []string, n int) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		for left := n; left > 0 && line != "" && (line[0] == ' ' || line[0] == '\t'); line = line[1:] {
			if left--; line[0] == '\t' {
				left -= 3
			}
		}
		out[i] = line
	}
	return out
}
