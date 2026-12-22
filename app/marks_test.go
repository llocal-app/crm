package app

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func screenFiles() []string {
	var out []string
	for _, in := range []string{"base/web/*.ts", "base/web/*/*.ts", "web/src/app/*.ts", "web/src/app/crm/*.ts"} {
		files, _ := filepath.Glob(in)
		out = append(out, files...)
	}
	return out
}

// The dictionary of marks (docs/DESIGN-CRM.md, section 4) is one table, in the screens' code. This
// holds the table to itself and the screens to the table: a drawing is in one entry and a
// meaning in one entry, so neither can come to mean two things; every drawing is drawn and
// nothing is drawn that the table lacks; no two marks are of one kind; every mark is in the
// document; and no screen writes a mark's or a glyph's class by hand. (A screen that asks for
// a meaning the table lacks does not compile.)
func TestTheDictionaryOfMarks(t *testing.T) {
	read := func(path string) string {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	table, drawn, doc := read("base/web/marks/marks-shell.ts")+read("base/web/marks/marks.ts"), read("base/web/marks/glyphs-shell.css")+read("base/web/marks/glyphs.css"), read("docs/DESIGN-CRM.md")

	glyphs := regexp.MustCompile(`(?m)^  \['([\w-]+)', '[^']+', \[([^\]]+)\]\],$`).FindAllStringSubmatch(table, -1)
	if len(glyphs) < 80 {
		t.Fatalf("only %d glyphs were read from the table", len(glyphs))
	}
	drawings, meanings := map[string]bool{}, map[string]string{}
	for _, g := range glyphs {
		if drawings[g[1]] {
			t.Errorf("the drawing %s is in two entries, so it would mean two things", g[1])
		}
		drawings[g[1]] = true
		if !strings.Contains(drawn, ".i-"+g[1]+"{") {
			t.Errorf("the drawing %s is in the table and not in glyphs.css", g[1])
		}
		for _, m := range regexp.MustCompile(`'([\w-]+)'`).FindAllStringSubmatch(g[2], -1) {
			if other := meanings[m[1]]; other != "" {
				t.Errorf("the meaning %q is given twice: %s and %s", m[1], other, g[1])
			}
			meanings[m[1]] = g[1]
		}
	}
	for _, rule := range regexp.MustCompile(`(?m)^\.i-([\w-]+)\{`).FindAllStringSubmatch(drawn, -1) {
		if !drawings[rule[1]] {
			t.Errorf("glyphs.css draws %s, which the table lacks", rule[1])
		}
	}

	marks := regexp.MustCompile(`(?m)^  \['([\w-]+)', '([^']+)', '([^']+)'\],$`).FindAllStringSubmatch(table, -1)
	if len(marks) < 30 {
		t.Fatalf("only %d marks were read from the table", len(marks))
	}
	kinds, classes := map[string]string{}, []string{}
	for _, m := range marks {
		if other := kinds[m[3]]; other != "" {
			t.Errorf("%q and %q are both a %s: marks differ in kind, not in degree", m[2], other, m[3])
		}
		kinds[m[3]] = m[2]
		if !strings.Contains(doc, "| "+m[2]+" |") {
			t.Errorf("the mark %q is in the table and not in docs/DESIGN-CRM.md", m[2])
		}
		classes = append(classes, m[1])
	}

	// The screens: every file of the app but the dictionary itself and the kit's own.
	byHand := regexp.MustCompile(`class="(?:[^"]* )?(` + strings.Join(classes, "|") + `|i-[a-z][\w-]*)(?: [^"]*)?"`)
	for _, file := range screenFiles() {
		if strings.HasSuffix(file, "marks.ts") || strings.HasSuffix(file, "marks-shell.ts") {
			continue
		}
		for n, line := range strings.Split(read(file), "\n") {
			if m := byHand.FindStringSubmatch(line); m != nil {
				t.Errorf("%s:%d writes the mark %q by hand: ask for it by its component", file, n+1, m[1])
			}
		}
	}
}

// The first load carries only what the shell draws: its Glyph (marks-shell.ts) and the drawings
// it can be asked for (glyphs-shell.css). Every other drawing comes with the screens' Glyph, from
// marks.ts, in glyphs.css. So a drawing is in one sheet with its heavier cut beside it, every
// meaning the shell's files name is drawn in the first sheet, and only the shell asks for its Glyph.
func TestTheFirstLoadDrawsTheShell(t *testing.T) {
	read := func(path string) string {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	table, after, _ := strings.Cut(read("base/web/marks/marks-shell.ts"), "] as const;")
	drawingOf := map[string]string{}
	for _, g := range regexp.MustCompile(`(?m)^  \['([\w-]+)', '[^']+', \[([^\]]+)\]\],$`).FindAllStringSubmatch(table, -1) {
		for _, m := range regexp.MustCompile(`'([\w-]+)'`).FindAllStringSubmatch(g[2], -1) {
			drawingOf[m[1]] = g[1]
		}
	}
	rules := regexp.MustCompile(`(?m)^\.i-([\w-]+)(\.b)?\{`)
	sheets := map[string]map[string]bool{}
	for _, sheet := range []string{"glyphs-shell.css", "glyphs.css"} {
		sheets[sheet] = map[string]bool{}
		for _, r := range rules.FindAllStringSubmatch(read("base/web/marks/"+sheet), -1) {
			sheets[sheet][r[1]+r[2]] = true
		}
	}
	for rule := range sheets["glyphs-shell.css"] {
		if sheets["glyphs.css"][strings.TrimSuffix(rule, ".b")] || sheets["glyphs.css"][strings.TrimSuffix(rule, ".b")+".b"] {
			t.Errorf("%s is drawn in both glyphs-shell.css and glyphs.css", strings.TrimSuffix(rule, ".b"))
		}
	}

	named := after
	for _, f := range []string{"app.ts", "shell.ts", "launcher.ts"} {
		named += read("base/web/shell/" + f)
	}
	for _, w := range regexp.MustCompile(`['"]([\w-]+)['"]`).FindAllStringSubmatch(named, -1) {
		if d, ok := drawingOf[w[1]]; ok && !sheets["glyphs-shell.css"][d] {
			t.Errorf("the shell names %q, drawn as %s, which glyphs-shell.css does not draw: the first load has only that sheet", w[1], d)
		}
	}

	shellOnly := map[string]bool{"base/web/shell/app.ts": true, "base/web/shell/launcher.ts": true, "base/web/marks/marks.ts": true}
	for _, file := range screenFiles() {
		if strings.Contains(read(file), "marks-shell'") && !shellOnly[file] {
			t.Errorf("%s asks for marks-shell.ts: a screen asks for its marks from marks.ts, whose Glyph brings the screens' drawings", file)
		}
	}
}
