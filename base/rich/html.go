package rich

import (
	"fmt"
	"html"
	"regexp"
	"strings"
)

type View struct {
	Name  func(Attrs) string
	Day   func(day string) string
	File  func(id int64) (href string, shown bool)
	Keyed *regexp.Regexp
	Key   func(key string) string
}

func (n Node) HTML(v View) string {
	var b strings.Builder
	v.all(&b, n.Content)
	return b.String()
}

var plainTags = map[string]string{
	"paragraph": "p", "bulletList": "ul", "listItem": "li", "blockquote": "blockquote", "tableRow": "tr",
	"strong": "strong", "em": "em", "underline": "u", "strike": "s", "sub": "sub", "sup": "sup", "code": "code",
}

var tints = map[string]string{"info": "#1d7afc", "note": "#8270db", "success": "#22a06b", "warning": "#e2b203", "error": "#e34935", "decision": "#22a06b"}

var inks = map[string]string{"neutral": "#44546f", "purple": "#5e4db2", "blue": "#0055cc", "red": "#ae2e24", "yellow": "#7f5f01", "green": "#216e4e"}

func (v View) all(b *strings.Builder, nodes []Node) {
	for _, n := range nodes {
		v.one(b, n)
	}
}

func (v View) one(b *strings.Builder, n Node) {
	a := n.Attrs.Said()
	around := func(tag, attrs string) {
		b.WriteString("<" + tag + attrs + ">")
		v.all(b, n.Content)
		b.WriteString("</" + tag + ">")
	}
	switch n.Type {
	case "heading":
		around(fmt.Sprintf("h%d", a.Level), "")
	case "orderedList":
		around("ol", fmt.Sprintf(` start="%d"`, max(a.Start, 1)))
	case "taskList":
		around("ul", ` style="list-style:none;padding-left:0"`)
	case "taskItem":
		box := "☐ "
		if a.Done {
			box = "☑ "
		}
		b.WriteString(`<li style="display:flex;gap:8px"><span>` + box + `</span><div>`)
		v.all(b, n.Content)
		b.WriteString("</div></li>")
	case "codeBlock":
		b.WriteString("<pre><code>" + html.EscapeString(words(n)) + "</code></pre>")
	case "panel":
		around("div", ` style="border-left:4px solid `+tints[a.Kind]+`;padding:4px 16px;margin:12px 0"`)
	case "expand":
		b.WriteString("<div><p><strong>" + html.EscapeString(a.Title) + "</strong></p>")
		v.all(b, n.Content)
		b.WriteString("</div>")
	case "rule":
		b.WriteString("<hr>")
	case "table":
		around("table", ` border="1" cellpadding="8" style="border-collapse:collapse"`)
	case "tableHeader", "tableCell":
		around(map[string]string{"tableHeader": "th", "tableCell": "td"}[n.Type], fmt.Sprintf(` colspan="%d" rowspan="%d"`, max(a.Colspan, 1), max(a.Rowspan, 1)))
	case "media":
		b.WriteString("<p>" + v.file(n) + "</p>")
	case "text", "hardBreak", "mention", "emoji", "date", "status", "file":
		v.inline(b, n)
	default:
		around(plainTags[n.Type], "")
	}
}

func (v View) inline(b *strings.Builder, n Node) {
	shut := ""
	for _, m := range n.Marks {
		tag, attrs := plainTags[m.Type], ""
		switch m.Type {
		case "link":
			tag, attrs = "a", ` href="`+html.EscapeString(m.Attrs.Said().Href)+`" rel="noopener noreferrer" target="_blank"`
		case "color":
			tag, attrs = "span", ` style="color:`+inks[m.Attrs.Said().Color]+`"`
		}
		b.WriteString("<" + tag + attrs + ">")
		shut = "</" + tag + ">" + shut
	}
	a := n.Attrs.Said()
	switch n.Type {
	case "hardBreak":
		b.WriteString("<br>")
	case "mention":
		b.WriteString("<strong>" + html.EscapeString(a.called(v.Name)) + "</strong>")
	case "emoji":
		b.WriteString(":" + html.EscapeString(a.Name) + ":")
	case "date":
		b.WriteString(`<time datetime="` + a.Day + `">` + html.EscapeString(v.Day(a.Day)) + "</time>")
	case "status":
		b.WriteString(`<strong style="color:` + inks[a.Color] + `">` + html.EscapeString(a.Text) + "</strong>")
	case "file":
		b.WriteString(v.file(n))
	default:
		if n.Has("link") || n.Has("code") {
			b.WriteString(html.EscapeString(n.Text))
		} else {
			b.WriteString(v.keyed(n.Text))
		}
	}
	b.WriteString(shut)
}

func (v View) keyed(text string) string {
	var b strings.Builder
	at := 0
	if v.Keyed == nil {
		return html.EscapeString(text)
	}
	for _, m := range v.Keyed.FindAllStringSubmatchIndex(text, -1) {
		from, to := m[4], m[5]
		if href := v.Key(text[from:to]); href != "" {
			b.WriteString(html.EscapeString(text[at:from]) + `<a href="` + html.EscapeString(href) + `">` + text[from:to] + "</a>")
			at = to
		}
	}
	return b.String() + html.EscapeString(text[at:])
}

func (v View) file(n Node) string {
	href, shown := v.File(n.Attrs.Said().File)
	name := html.EscapeString(n.Attrs.Said().Name)
	href = html.EscapeString(href)
	size := ""
	if n.Attrs.Said().Width > 0 {
		size = fmt.Sprintf(` width="%d"`, n.Attrs.Said().Width)
	}
	switch {
	case href == "":
		return name
	case n.Type == "media" && shown:
		return `<img src="` + href + `" alt="` + name + `"` + size + ` style="max-width:100%">`
	}
	return `<a href="` + href + `">` + name + "</a>"
}
