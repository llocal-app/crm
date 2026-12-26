package rich

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
	"time"
)

func called(a Attrs) string {
	return map[Attrs]string{{Person: 12}: "Ana Silva", {Team: 3}: "Billing", {Record: 17}: "#general"}[a]
}

func golden(t *testing.T, name string) string {
	t.Helper()
	text, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(string(text), "\n")
}

func same(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s\n got %s\nwant %s", what, got, want)
	}
}

var keys = Keyed(`[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,8}`)

func TestEverything(t *testing.T) {
	t.Parallel()
	text := golden(t, "everything.md")
	raw, err := json.Marshal(FromMarkdown(text))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := Read(raw)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "as Markdown", doc.Markdown(called), text)
	same(t, "as words", doc.Plain(called), golden(t, "everything.txt"))
	same(t, "as HTML", strings.ReplaceAll(doc.HTML(View{
		Name:  called,
		Day:   func(string) string { return "31 December" },
		File:  func(id int64) (string, bool) { return fmt.Sprintf("/files/%d", id), true },
		Keyed: keys,
		Key:   func(key string) string { return "/browse/" + key },
	}), "><", ">\n<"), golden(t, "everything.html"))
	people, teams := doc.Mentions()
	same(t, "what it names", fmt.Sprint(people, teams, doc.Records(), doc.Files(), doc.Keys(keys)), "[12] [3] [17] [7 9] [PAY-12]")
}

func TestMarkdownAsPeopleWriteIt(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"":                                            "",
		"Title\n===\nand\nSub\n---":                   "# Title\n\n## and Sub",
		"__bold__ _em_ ***both*** snake_case":         "**bold** *em* ***both*** snake_case",
		"**a***b* 2*3*4":                              "**a***b* 2*3*4",
		"* a\n* b\n\n+ c\n1) d\n2) e":                 "- a\n- b\n- c\n\n1. d\n2. e",
		"1. a\n  - b\nlazy\n\n   after":               "1. a\n   - b lazy\n\n   after",
		"text\n- a\n- [ ] b\n    code":                "text\n\n- a\n\n- [ ] b code",
		"    code\n\n\tmore\n~~~ js x\ny\n~~~":        "```\ncode\n\nmore\n```\n\n```js\ny\n```",
		"a|b\n:-|-:\n1|2|3\n4":                        "| a | b |\n| --- | --- |\n| 1 | 2 |\n\n4",
		"||\n|-|\n|x|":                                "|  |\n| --- |\n| x |",
		"see (https://a.b/c_(d)), <br/>next":          "see (<https://a.b/c_(d)>), \\\nnext",
		"![cat](https://a.b/c.png) in ![s](file:3) x": "[cat](https://a.b/c.png) in\n\n![s](file:3)\n\nx",
		"# In ![s](file:3) a heading #":               "# In [s](file:3) a heading",
		"[x](javascript:alert(1)) <script>":           `\[x\](javascript:alert(1)) \<script>`,
		"[x](file:0) [y](status:pink) [z](/a)":        `\[x\](file:0) \[y\](status:pink) \[z\](/a)`,
		"\\# no\n\\- list 1\\. &amp;amp; &lt;b":       "\\# no - list 1. \\&amp; \\<b",
		"\\- a\\\n1\\. b":                             "\\- a\\\n1\\. b",
		"``a`b`` ` <b>x <i>y</b> z":                   "``a`b`` \\` **x \\<i>y** z",
		"a <!-- b\n<!-- c\n--> d\ne":                  "a \\<!-- b\n\ne",
		"> [!tip]\n> yes\n>\n> - so\n\n> [!X]":        "> [!TIP]\n> yes\n>\n> - so\n\n> \\[!X]",
		"<details>\n<summary>S</summary>\na\n<details>\nb\n</details>\n</details>\nc": "<details><summary>S</summary>\n\na\n\n<details><summary></summary>\n\nb\n\n</details>\n\n</details>\n\nc",
		strings.Repeat(">", 400) + " deep":                                            strings.Repeat("> ", deepest) + `\` + strings.Repeat(">", 400-deepest) + " deep",
	} {
		doc := FromMarkdown(text)
		raw, _ := json.Marshal(doc)
		if _, err := Read(raw); err != nil {
			t.Errorf("%q makes %s: %v", text, raw, err)
		}
		same(t, text, doc.Markdown(called), want)
	}
}

func TestWhatIsSent(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"Called Dana\nshe agrees\\\nto **all**\n- one\n  two\n\n```\na\nb\n```": "Called Dana\\\nshe agrees\\\nto **all**\n\n- one\\\n  two\n\n```\na\nb\n```",
		`<p>a</p>`: "a",
		`{"content":[{"type":"heading","attrs":{"level":2},"content":[{"type":"text","text":"b"}]}],"type":"doc"}`: "## b",
		`{"a": 1}`: `{"a": 1}`,
		`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"emoji","attrs":{"name":"żagiel"}},{"type":"text","text":" up"}]}]}`: ":żagiel: up",
	} {
		doc, err := From(text)
		if err != nil {
			t.Error(err)
		}
		same(t, text, doc.Markdown(called), want)
		if again, _ := From(want); again.Markdown(called) != want {
			t.Errorf("%q read again is %q", want, again.Markdown(called))
		}
	}
	for text, want := range map[string]bool{"a\n\nb\nhttps://a.b/c": true, "a *b*": false, "- a": false, "[a](https://a.b)": false} {
		if doc, _ := From(text); doc.Simple() != want {
			t.Errorf("%q is simple: %v", text, !want)
		}
	}
}

func TestAPageOfHTML(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"plain &amp; <b>simple</b>":                                               "plain & **simple**",
		"<h2>Refunds</h2><p>Go  to\n<i>Billing</i>.<br>Then ask.":                 "## Refunds\n\nGo to *Billing*.\\\nThen ask.",
		"<div>one<div>two <a href='https://a.b'>it</a></div>three</div>":          "one\n\ntwo [it](https://a.b)\n\nthree",
		"<ul><li>a<ul><li>b</li></ul></li><ol start=2><li>c</ol><li><p>d</ul>e":   "- a\n  - b\n\n  2. c\n- d\n\ne",
		"<pre><code>a &lt; b\n  c</code></pre><hr><blockquote>x</blockquote>":     "```\na < b\n  c\n```\n\n---\n\n> x",
		"<table><thead><tr><th>A<th>B<tbody><tr><td>1<td><b>2</b></table>":        "| A | B |\n| --- | --- |\n| 1 | **2** |",
		"<p onclick=x>a<script>alert(1)</script><style>p{}</style><!-- c -->b":    "ab",
		"<p><a href=\"javascript:alert(1)\">x</a><img src=https://a.b/c alt=cat>": "x[cat](https://a.b/c)",
		"2 < 3 <unknown>and</unknown> </li></p></table>on":                        "2 < 3 and on",
		strings.Repeat("<blockquote>", 400) + "deep":                              strings.Repeat("> ", deepest-1) + "deep",
	} {
		raw, _ := json.Marshal(FromHTML(text))
		doc, err := Read(raw)
		if err != nil {
			t.Errorf("%q makes %s: %v", text, raw, err)
		}
		same(t, text, doc.Markdown(called), want)
	}
}

func TestWhatComesFromOutside(t *testing.T) {
	t.Parallel()
	in := func(node string) string { return `{"type":"doc","content":[` + node + `]}` }
	words := func(node string) string { return in(`{"type":"paragraph","content":[` + node + `]}`) }
	link := func(href string) string {
		return words(`{"type":"text","text":"x","marks":[{"type":"link","attrs":{"href":"` + href + `"}}]}`)
	}
	deep := strings.Repeat(`{"type":"blockquote","content":[`, 60) + strings.Repeat(`]}`, 60)
	for raw, want := range map[string]string{
		in(`{"type":"heading","attrs":{"level":2,"id":"x"}}`): "",
		in(`{"type":"codeBlock","attrs":{"language":null}}`):  "",
		link("https://a.b") + " ":                             "",
		link("mailto:a@b.c"):                                  "",
		link("JaVaScRiPt:alert(1)"):                           "not an address",
		link(` javascript:alert(1)`):                          "not an address",
		link("data:text/html,x"):                              "not an address",
		link("//a.b/c"):                                       "not an address",
		`{"type":"paragraph"}`:                                "starts with a doc",
		`[1]`:                                                 "not a document",
		in(`{"type":"script"}`):                               `cannot hold a "script"`,
		in(`{"type":"text","text":"x"}`):                      `cannot hold a "text"`,
		in(`{"type":"bulletList","content":[{"type":"paragraph"}]}`):      "cannot hold",
		in(`{"type":"heading","attrs":{"level":7}}`):                      "attributes",
		in(`{"type":"panel","attrs":{"kind":"x;background:url(//a.b)"}}`): "attributes",
		in(`{"type":"media","attrs":{"file":-1}}`):                        "attributes",
		in(`{"type":"rule","marks":[{"type":"em"}]}`):                     "no marks",
		words(`{"type":"text","text":""}`):                                "words",
		words(`{"type":"date","attrs":{"day":"31/12/2026"}}`):             "attributes",
		words(`{"type":"mention","attrs":{"team":-1}}`):                   "attributes",
		words(`{"type":"mention","attrs":{"record":-1}}`):                 "attributes",
		words(`{"type":"emoji","attrs":{"name":"a\"onload=x"}}`):          "attributes",
		words(`{"type":"status","attrs":{"text":"x","color":"red;x"}}`):   "attributes",
		words(`{"type":"text","text":"x","marks":[{"type":"onclick"}]}`):  "no mark called",
		in(deep): "one inside another",
		words(`{"type":"text","text":"` + strings.Repeat("x", MaxBytes) + `"}`): "too long",
	} {
		_, err := Read([]byte(raw))
		if (err == nil) != (want == "") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("%.200s: %v; want %q", raw, err, want)
		}
	}
}

// Whatever is sent is read by one pass over it: what looks further at each of its signs would hold everybody's writes for
// minutes, and then this test.
func TestNoTextTakesLong(t *testing.T) {
	defer debug.SetMaxStack(debug.SetMaxStack(64 << 20))
	defer debug.SetMemoryLimit(debug.SetMemoryLimit(512 << 20))
	const size = 256 << 10
	full := func(s string) string { return strings.Repeat(s, size/len(s)) }
	for name, text := range map[string]string{
		"signs that open": full(" *a"), "one opening closed again and again": strings.Repeat("*", size/4) + full("a* "), "two signs of it": strings.Repeat("**", size/4) + full("a** "), "brackets": full("["),
		"links in links": strings.Repeat("[", size/12) + full("a](http://a)"), "names in names": strings.Repeat("[", size/8) + full("a](date:x)"), "addresses that are none": full("https://%"), "an address and brackets": "https://a" + full(")") + full(")"),
		"a fence in code": "~~~\n" + full("`") + "\n~~~", "ticks in code": "~~~\n" + full("` `` ") + "\n~~~", "quotes": full(">"), "lists": full("- "), "folds": full("<details>\n"), "tags": full("<b>a"),
	} {
		done := make(chan struct{})
		go func() {
			defer close(done)
			FromLines(text).Markdown(called)
		}()
		select {
		case <-done:
		case <-time.After(8 * time.Second):
			t.Fatalf("%s: still reading", name)
		}
	}
	if _, err := From(full("a\n") + "a"); err == nil {
		t.Error("a text of any length is read")
	}
	for name, table := range map[string]string{"short rows": strings.Repeat("|a", 90) + "\n" + strings.Repeat("|-", 90) + "\n" + strings.Repeat("|\n", 1000), "one column": "|a|\n|-|\n" + strings.Repeat("|\n", 60_000), "wide": strings.Repeat("|a", 400) + "\n" + strings.Repeat("|-", 400) + "\n" + strings.Repeat("|\n", 400)} {
		cells := 0
		FromLines(table).Walk(func(n Node) {
			if strings.HasPrefix(n.Type, "tableCell") {
				cells++
			}
		})
		if cells > 2*padded {
			t.Errorf("%s: %d bytes make %d cells", name, len(table), cells)
		}
	}
}

// A note is read in memory that stands in some proportion to it: eight at once would fill a small machine.
func TestATextIsNoGreatLoad(t *testing.T) {
	made := func() uint64 {
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return m.TotalAlloc
	}
	for _, bit := range []string{"**a** _b_ `c` ", "*a", "a<br>", "- a\n", "|a|b|\n|-|-|\n"} {
		was := made()
		if _, err := From(strings.Repeat(bit, MaxText/len(bit))); err != nil {
			t.Fatal(err)
		}
		if took := made() - was; took > 100<<20 {
			t.Errorf("%d KB of %q takes %d MB", MaxText>>10, bit, took>>20)
		}
	}
}
