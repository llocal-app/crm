package words

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var (
	tmplBlock   = regexp.MustCompile("(?s)template: `(.*?)`")
	interp      = regexp.MustCompile(`(?s)\{\{.*?\}\}`)
	tags        = regexp.MustCompile(`<[a-zA-Z/!](?:[^>"']|"[^"]*"|'[^']*')*>`)
	control     = regexp.MustCompile(`@(?:let [^;]*;|[a-z]+(?:\s+if)?\s*(?:\((?:[^()]|\((?:[^()]|\([^()]*\))*\))*\))?)`)
	wordy       = regexp.MustCompile(`\p{L}{2,}`)
	textAttr    = regexp.MustCompile(`\s(?:aria-label|title|placeholder|label|line|alt)="([^"]*)"`)
	bound       = regexp.MustCompile(`\[(?:attr\.)?(?:aria-label|title|placeholder|label|line|alt|what|words)\]="([^"]*)"`)
	literal     = regexp.MustCompile(`'(?:[^'\\\n]|\\.)*'|"(?:[^"\\\n]|\\.)*"`)
	tmplLiteral = regexp.MustCompile("`(?:[^`\\\\]|\\\\.)*`")
	callT       = regexp.MustCompile(`\b(?:t|parts)\(\s*'[a-z0-9_.]+'\s*,\s*('(?:[^'\\]|\\.)*'|"(?:[^"\\]|\\.)*")`)
	comments    = regexp.MustCompile(`(?m)^\s*//.*$|/\*(?s:.*?)\*/`)
	notWords    = regexp.MustCompile(`^(?:Enter|Escape|Tab|Backspace|Delete|Home|End|Space|Arrow(?:Up|Down|Left|Right)|Page(?:Up|Down)|Meta|Shift|Control|Alt|X-[\w-]+|[A-Z][a-z]+(?:-[A-Z][a-z]+)+|[A-Z][a-z]+[A-Z]\w*)$`)
)

// prose says a literal reads as words a person sees: it starts with a capital and a small
// letter, or it is part of a sentence, words with one of the small words sentences are made of.
func prose(s string) bool {
	s = strings.TrimSpace(s)
	if notWords.MatchString(s) || !wordy.MatchString(s) {
		return false
	}
	if capital.MatchString(s) {
		return true
	}
	words := strings.Fields(strings.ToLower(s))
	return len(words) > 1 && slices.ContainsFunc(words, func(w string) bool { return joiners[strings.Trim(w, ",.:;!?’'")] })
}

var (
	capital = regexp.MustCompile(`^\p{Lu}\p{Ll}`)
	joiners = map[string]bool{"the": true, "a": true, "an": true, "to": true, "of": true, "in": true, "on": true, "for": true, "and": true, "or": true, "is": true,
		"are": true, "was": true, "by": true, "with": true, "from": true, "at": true, "you": true, "your": true, "it": true, "this": true, "that": true, "no": true,
		"not": true, "be": true, "has": true, "have": true, "me": true, "my": true, "we": true, "can": true, "will": true}
)

// bare lists the words a file says without the catalog.
func bare(file string, src string) []string {
	var out []string
	if strings.HasSuffix(file, ".ts") {
		code := comments.ReplaceAllString(src, "")
		for _, m := range tmplBlock.FindAllStringSubmatch(code, -1) {
			html := callT.ReplaceAllString(m[1], "t()")
			for _, a := range textAttr.FindAllStringSubmatch(html, -1) {
				if wordy.MatchString(a[1]) {
					out = append(out, a[1])
				}
			}
			exprs := interp.FindAllString(html, -1)
			for _, m := range bound.FindAllStringSubmatch(html, -1) {
				exprs = append(exprs, m[1])
			}
			for _, x := range exprs {
				for _, l := range literal.FindAllString(x, -1) {
					if prose(l[1 : len(l)-1]) {
						out = append(out, l)
					}
				}
			}
			text := control.ReplaceAllString(tags.ReplaceAllString(interp.ReplaceAllString(html, " "), " "), " ")
			text = regexp.MustCompile(`&\w+;|&#\d+;`).ReplaceAllString(text, " ")
			for _, line := range strings.Split(text, "\n") {
				if w := strings.TrimSpace(line); wordy.MatchString(w) {
					out = append(out, w)
				}
			}
			code = strings.Replace(code, m[0], "", 1)
		}
		code = callT.ReplaceAllString(code, "t()")
		code = regexp.MustCompile(`(?m)^import .*$|new Error\([^)]*\)|selector: '[^']*'|styleUrl: '[^']*'`).ReplaceAllString(code, "")
		for _, l := range tmplLiteral.FindAllString(code, -1) {
			parts := regexp.MustCompile(`\$\{[^}]*\}`).Split(l[1:len(l)-1], -1)
			joined := strings.Join(parts, " ")
			if prose(joined) {
				out = append(out, l)
			}
		}
		code = tmplLiteral.ReplaceAllString(code, "``")
		for _, at := range literal.FindAllStringIndex(code, -1) {
			l := code[at[0]+1 : at[1]-1]
			if prose(l) {
				out = append(out, code[at[0]:at[1]])
			}
			for _, inner := range literal.FindAllString(l, -1) { // a binding in a host: '"Scores " + n()'
				if strings.Contains(l, "+") && prose(inner[1:len(inner)-1]) {
					out = append(out, inner)
				}
			}
		}
		return out
	}
	f, err := parser.ParseFile(token.NewFileSet(), file, src, 0)
	if err != nil {
		panic(err)
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			if strings.EqualFold(named(x.Fun), "refuse") && len(x.Args) > 1 {
				if l, ok := x.Args[1].(*ast.BasicLit); ok {
					out = append(out, l.Value)
				}
			}
		case *ast.KeyValueExpr:
			if k, ok := x.Key.(*ast.Ident); ok && k.Name == "Text" {
				ast.Inspect(x.Value, func(n ast.Node) bool {
					if l, ok := n.(*ast.BasicLit); ok && l.Kind == token.STRING && wordy.MatchString(l.Value) {
						out = append(out, l.Value)
					}
					return true
				})
			}
		case *ast.CompositeLit:
			if name := named(x.Type); name == "FieldError" || name == "state" {
				for _, e := range x.Elts {
					if l, ok := e.(*ast.BasicLit); ok && l.Kind == token.STRING && prose(l.Value[1:len(l.Value)-1]) {
						out = append(out, l.Value)
					}
				}
			}
		case *ast.BasicLit:
			if x.Kind == token.STRING && strings.HasPrefix(x.Value, "`") && strings.Contains(x.Value, "{{define") {
				html, _ := strconv.Unquote(x.Value)
				html = tmplMsg.ReplaceAllString(html, "{{t}}")
				for _, a := range textAttr.FindAllStringSubmatch(html, -1) {
					if wordy.MatchString(a[1]) && !strings.Contains(a[1], "{{") {
						out = append(out, a[1])
					}
				}
				html = regexp.MustCompile(`(?s)<style>.*?</style>|<script.*?</script>|\{\{[^}]*\}\}`).ReplaceAllString(html, " ")
				for _, w := range strings.Split(tags.ReplaceAllString(html, "\n"), "\n") {
					if w = strings.TrimSpace(w); wordy.MatchString(w) {
						out = append(out, w)
					}
				}
			}
		}
		return true
	})
	return out
}

// named is what an expression names, whichever package it is from.
func named(x ast.Expr) string {
	switch x := x.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return x.Sel.Name
	}
	return ""
}

// Swept fails on a file that writes its words into the code, unless its layer's
// i18n/unconverted.txt lists it as one still to put through the catalog. Those together write most
// words at most, a number that only goes down.
func Swept(t *testing.T, most int, layers ...Layer) {
	total := 0
	for _, l := range layers {
		list, err := os.ReadFile(l.at("i18n/unconverted.txt"))
		if err != nil {
			t.Fatal(err)
		}
		waiting := map[string]bool{}
		for _, line := range strings.Split(string(list), "\n") {
			if f := strings.Fields(line); len(f) > 0 && !strings.HasPrefix(f[0], "#") {
				waiting[f[0]] = true
			}
		}
		for _, file := range l.sources(t) {
			src, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			found := bare(file, string(src))
			if waiting[file] {
				total += len(found)
				if len(found) > 0 {
					delete(waiting, file)
				}
				continue
			}
			if len(found) > 0 {
				t.Errorf("%s writes %d words outside the catalog: t('key', 'English') in a screen, i18n.T in Go. They are %q", file, len(found), found)
			}
		}
		for file := range waiting {
			t.Errorf("%s lists %s, which is gone or says nothing outside the catalog now: take it off", l.at("i18n/unconverted.txt"), file)
		}
	}
	if total > most {
		t.Errorf("the files still to convert write %d words outside the catalog, more than the %d they may: new words go through it", total, most)
	}
}
