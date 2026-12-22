package app

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/llocal-app/crm/i18n"
)

// The words every screen, page and refusal says go through the catalog (docs/LANGUAGES.md). These
// tests extract the English from the code into i18n/en.json (I18N_WRITE=1 writes it), hold
// every other catalog to it, and fail on words written into a screen or a sentence any other way.

var (
	tsMessage = regexp.MustCompile("\\b(?:t|parts)\\(\\s*'([a-z0-9_.]+)'\\s*,\\s*('(?:[^'\\\\]|\\\\.)*'|\"(?:[^\"\\\\]|\\\\.)*\")")
	tmplMsg   = regexp.MustCompile(`\{\{t \$?\.Lang "([a-z0-9_.]+)" "((?:[^"\\]|\\.)*)"(?: [^{}]*)?\}?\}?`)
)

// sources are the files the CRM's words are written in.
func sources(t *testing.T) []string {
	var out []string
	for _, root := range []string{".", "app", "engine", "web/src/app"} {
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && path != root && (root == "." || strings.Contains(path, "node_modules")) {
				return filepath.SkipDir
			}
			if !d.IsDir() && (strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, ".ts") && !strings.HasSuffix(path, ".spec.ts")) {
				out = append(out, filepath.ToSlash(path))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	sort.Strings(out)
	return out
}

// extract is every message the code says, by key, with its English.
func extract(t *testing.T) map[string]string {
	out := map[string]string{}
	put := func(file, key, english string) {
		if was, ok := out[key]; ok && was != english {
			t.Errorf("%s: %s says %q here and %q elsewhere: one key, one sentence", file, key, english, was)
		}
		out[key] = english
	}
	for _, file := range sources(t) {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(file, ".ts") {
			for _, m := range tsMessage.FindAllStringSubmatch(string(src), -1) {
				english := m[2][1 : len(m[2])-1]
				english = strings.NewReplacer(`\'`, `'`, `\"`, `"`, `\\`, `\`).Replace(english)
				put(file, m[1], english)
			}
			continue
		}
		for _, m := range tmplMsg.FindAllStringSubmatch(string(src), -1) {
			english, _ := strconv.Unquote(`"` + m[2] + `"`)
			put(file, m[1], english)
		}
		f, err := parser.ParseFile(token.NewFileSet(), file, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) < 2 {
				return true
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); !ok || sel.Sel.Name != "T" || fmt.Sprint(sel.X) != "i18n" {
				return true
			}
			if _, forward := call.Args[0].(*ast.Ident); forward {
				return true // the templates' t, which hands on what a template wrote
			}
			key, k := call.Args[0].(*ast.BasicLit)
			english, e := call.Args[1].(*ast.BasicLit)
			if !k || !e {
				t.Errorf("%s: i18n.T takes its key and its English as written, so they can be extracted", file)
				return true
			}
			ks, _ := strconv.Unquote(key.Value)
			es, _ := strconv.Unquote(english.Value)
			put(file, ks, es)
			return true
		})
	}
	return out
}

func readCatalog(t *testing.T, lang string) map[string]string {
	b, err := os.ReadFile("i18n/" + lang + ".json")
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]string{}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	delete(m, "@")
	return m
}

const enHeader = "English, extracted from the code by I18N_WRITE=1 go test -run TestTheCatalog . Never edit it by hand: change the English where it is written."

// TestTheCatalog holds en.json to the code: every key the code uses is in it with the English
// the code gives, and every key in it is used. Every other catalog translates only keys in it,
// with the same values, and each of its patterns says a sentence.
func TestTheCatalog(t *testing.T) {
	code := extract(t)
	if os.Getenv("I18N_WRITE") != "" {
		out := map[string]string{"@": enHeader}
		for k, v := range code {
			out[k] = v
		}
		b, _ := json.MarshalIndent(out, "", "  ")
		b = []byte(strings.NewReplacer(`<`, "<", `>`, ">", `&`, "&").Replace(string(b)))
		if err := os.WriteFile("i18n/en.json", append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	base := readCatalog(t, "en")
	for k, v := range code {
		if base[k] != v {
			t.Errorf("%s is %q in the code but %q in i18n/en.json: run I18N_WRITE=1 go test -run TestTheCatalog .", k, v, base[k])
		}
	}
	for k := range base {
		if _, ok := code[k]; !ok {
			t.Errorf("i18n/en.json has %s, which no code uses: run I18N_WRITE=1 go test -run TestTheCatalog .", k)
		}
	}
	names, _ := filepath.Glob("i18n/*.json")
	for _, name := range names {
		lang := strings.TrimSuffix(filepath.Base(name), ".json")
		if lang == "en" {
			continue
		}
		for k, pattern := range readCatalog(t, lang) {
			english, ok := base[k]
			if !ok {
				t.Errorf("%s has %s, which English has not", name, k)
				continue
			}
			for _, a := range argsOf(pattern) {
				if !slices.Contains(argsOf(english), a) {
					t.Errorf("%s: %s uses {%s}, which its English does not give", name, k, a)
				}
			}
			for _, n := range []int{0, 1, 2, 5, 22, 1000} {
				said(t, lang, k, pattern, n)
			}
		}
	}
}

func argsOf(pattern string) []string { return i18n.Names(pattern) }

func said(t *testing.T, lang, key, pattern string, n int) {
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("%s in %s does not say a sentence: %v", key, lang, r)
		}
	}()
	values := map[string]any{}
	for _, a := range argsOf(pattern) {
		values[a] = n
	}
	i18n.Format(lang, pattern, values)
}

// TestPolishSaysTheProof: the proof's second language covers every key of the slice, in its
// own plurals and order.
func TestPolishSaysTheProof(t *testing.T) {
	pl := readCatalog(t, "pl")
	for k := range readCatalog(t, "en") {
		if _, ok := pl[k]; !ok && !strings.HasPrefix(k, "sweep.") {
			t.Errorf("pl.json lacks %s", k)
		}
	}
	waits := func(object string) i18n.Msg {
		return i18n.T("approval.waits", i18n.Base()["approval.waits"], "object", object, "whom", "Bo Rhee", "team", "no", "days", 3)
	}
	if got, want := waits("Opportunity").In("en"), "This opportunity has waited 3 days for Bo Rhee to approve it, and can't be changed until they answer."; got != want {
		t.Errorf("en: %q, want %q", got, want)
	}
	if got, want := waits("Szansa").In("pl"), "Rekord „Szansa” od 3 dni czeka na zatwierdzenie i nie można go zmienić, dopóki nie padnie odpowiedź. Zatwierdza: Bo Rhee."; got != want {
		t.Errorf("pl: %q, want %q", got, want)
	}
	for n, want := range map[int]string{1: "1 artykuł", 3: "3 artykuły", 5: "5 artykułów", 22: "22 artykuły", 12: "12 artykułów"} {
		if got := i18n.T("help.home.articles", "", "n", n).In("pl"); got != want {
			t.Errorf("%d: %q, want %q", n, got, want)
		}
	}
	if got := i18n.Number("pl", 48500); got != "48 500" {
		t.Errorf("pl groups 48500 as %q", got)
	}
	if got := i18n.T("help.home.articles", "{n, plural, one {# article} other {# articles}}", "n", 2).In(i18n.Pseudo); !strings.HasPrefix(got, "[2 ȧřŧīƈŀḗş") {
		t.Errorf("the pseudo-locale says %q", got)
	}
}

func TestALanguageIsPicked(t *testing.T) {
	offered := []string{"en", "pl"}
	for _, c := range []struct{ choice, accept, want string }{
		{"", "pl-PL,pl;q=0.9,en;q=0.8", "pl"},
		{"", "de-DE,de;q=0.9", "en"},
		{"en", "pl-PL", "en"},
		{"de", "pl", "pl"},
		{i18n.Pseudo, "", i18n.Pseudo},
		{"", "fr, pl;q=0.5", "pl"},
	} {
		if got := i18n.Pick(c.choice, c.accept, offered, "en"); got != c.want {
			t.Errorf("%q %q: %s, want %s", c.choice, c.accept, got, c.want)
		}
	}
}

// --- The tripwire: words written straight into a screen, a page or a sentence. ---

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
			if id, ok := x.Fun.(*ast.Ident); ok && id.Name == "refuse" && len(x.Args) > 1 {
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
			if id, ok := x.Type.(*ast.Ident); ok && (id.Name == "FieldError" || id.Name == "state") {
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

// unconverted are the files the sweep has yet to put through the catalog. The list may only
// shrink: this is how long it was when the catalog arrived, with the files of the branches
// that were written beside it and merged after or cut from one since (twenty-one so far), and
// marks-shell.ts, the part of marks.ts the first load carries, whose words (the glyphs' names)
// were marks.ts's.
const unconvertedMost = 162

func unconverted(t *testing.T) []string {
	b, err := os.ReadFile("i18n/unconverted.txt")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, line := range strings.Split(string(b), "\n") {
		if f := strings.Fields(line); len(f) > 0 && !strings.HasPrefix(f[0], "#") {
			out = append(out, f[0])
		}
	}
	return out
}

// TestNoWordsOutsideTheCatalog fails on a screen, page or refusal that writes its words into
// the code, unless its file is one the sweep has yet to convert.
func TestNoWordsOutsideTheCatalog(t *testing.T) {
	waiting := unconverted(t)
	report := os.Getenv("I18N_COUNT") != ""
	for _, file := range sources(t) {
		if strings.HasPrefix(file, "i18n/") || strings.HasPrefix(file, "web/src/app/ui/") {
			continue // the catalog itself, and the kit's design system, which the CRM uses and never changes
		}
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		found := bare(file, string(src))
		if report && len(found) > 0 {
			fmt.Printf("%4d %s\n", len(found), file)
		}
		if slices.Contains(waiting, file) {
			if len(found) == 0 {
				t.Errorf("%s says nothing outside the catalog now: take it off i18n/unconverted.txt", file)
			}
			continue
		}
		for _, w := range found {
			t.Errorf("%s writes %q outside the catalog: t('key', 'English') in a screen, i18n.T in Go (docs/LANGUAGES.md)", file, w)
		}
	}
}

// TestTheSweepOnlyShrinks: a file is never added to the list of those waiting for the sweep.
func TestTheSweepOnlyShrinks(t *testing.T) {
	waiting := unconverted(t)
	if len(waiting) > unconvertedMost {
		t.Errorf("i18n/unconverted.txt lists %d files, more than the %d it may: a new file goes through the catalog from its first line", len(waiting), unconvertedMost)
	}
	for _, f := range waiting {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("i18n/unconverted.txt lists %s, which is gone: take it off", f)
		}
	}
}

// TestTheServerSpeaksTheReadersLanguage: a company that offers Polish has its refusals said in
// Polish to a person whose browser asks for it or who chose it, with the pattern and values for
// the screen to format; its help center in a customer's browser's language; and English to
// everyone else.
func TestTheServerSpeaksTheReadersLanguage(t *testing.T) {
	c := start(t)
	c.roster(ana, rep)
	week := []map[string]int{{"weekday": 1, "from_minute": 540, "to_minute": 1020}}
	if status, said, field := c.ask(ana, "PUT", "/api/setup/company", map[string]any{"name": "Northwind", "currency": "USD", "time_zone": "UTC", "hours": week, "languages": []string{"en", "xx"}}); status != 400 || field != "languages" {
		t.Errorf("a language the CRM has no words in: %d %s %s", status, field, said)
	}
	c.get(ana, "PUT", "/api/setup/company", map[string]any{"name": "Northwind", "currency": "USD", "time_zone": "UTC", "hours": week, "languages": []string{"en", "pl"}})
	if co := c.get(ana, "GET", "/api/catalog", nil)["company"].(map[string]any); co["language"] != "en" || fmt.Sprint(co["languages"]) != "[en pl]" {
		t.Errorf("the company's languages: %v", co)
	}
	c.get(ana, "PUT", "/api/setup/company", map[string]any{"name": "Northwind", "currency": "USD", "time_zone": "UTC", "hours": week})
	if co := c.get(ana, "GET", "/api/catalog", nil)["company"].(map[string]any); fmt.Sprint(co["languages"]) != "[en pl]" {
		t.Errorf("a save that leaves languages out kept them: %v", co)
	}

	an := c.number(ana)
	flow := c.get(ana, "POST", "/api/setup/flows", map[string]any{"name": "Discounts", "object": "opportunity", "trigger": "changed", "criteria": "ISCHANGED(Amount)",
		"steps": []map[string]any{{"do": "ask", "user": an, "message": "{{Name}}"}}})
	c.get(ana, "POST", fmt.Sprintf("/api/setup/flows/%.0f/switch", flow["id"]), map[string]any{"on": true})
	deal := c.get(rep, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Seats", "amount": 500000, "close_date": "2027-01-31"}})
	path := fmt.Sprintf("/api/records/opportunity/%.0f", deal["id"])
	c.get(rep, "PATCH", path, map[string]any{"values": map[string]any{"amount": 400000}})
	c.drain()
	if _, err := c.DB.Exec(`UPDATE approval SET requested_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now', '-3 days')`); err != nil {
		t.Fatal(err)
	}

	change := func(lang string) (string, string) {
		raw, _ := json.Marshal(map[string]any{"values": map[string]any{"name": "Mine"}})
		r := httptest.NewRequest("PATCH", path, strings.NewReader(string(raw)))
		c.sign(r, rep)
		r.Header.Set("Accept-Language", lang)
		w := httptest.NewRecorder()
		c.ServeHTTP(w, r)
		said, _ := url.QueryUnescape(w.Header().Get("X-Said"))
		return strings.TrimSpace(w.Body.String()), said
	}
	if body, said := change("de-DE,de"); body != "This opportunity has waited 3 days for Ana Ortiz to approve it, and can't be changed until they answer." ||
		!strings.Contains(said, `"days":3`) || !strings.Contains(said, `"whom":"Ana Ortiz"`) {
		t.Errorf("in English: %s / %s", body, said)
	}
	if body, said := change("pl-PL,pl;q=0.9"); body != "Rekord „Opportunity” od 3 dni czeka na zatwierdzenie i nie można go zmienić, dopóki nie padnie odpowiedź. Zatwierdza: Ana Ortiz." || !strings.Contains(said, "Zatwierdza: {team, select") {
		t.Errorf("in Polish: %s / %s", body, said)
	}
	c.get(rep, "PATCH", "/api/me/settings", map[string]any{"language": "en"})
	if body, _ := change("pl-PL"); !strings.HasPrefix(body, "This opportunity") {
		t.Errorf("a person's own choice is over their browser's: %s", body)
	}
	if status, _, field := c.ask(rep, "PATCH", "/api/me/settings", map[string]any{"language": "fr"}); status != 400 || field != "language" {
		t.Errorf("a language the company doesn't offer: %d %s", status, field)
	}
	c.get(rep, "PATCH", "/api/me/settings", map[string]any{"language": i18n.Pseudo})
	if body, _ := change(""); !strings.HasPrefix(body, "[Ŧħīş opportunity ħȧş ẇȧīŧḗḓ 3 ḓȧẏş ƒǿř Ana Ortiz") {
		t.Errorf("in the pseudo-locale: %s", body)
	}
	if me := c.get(rep, "GET", "/api/catalog", nil)["me"].(map[string]any); me["language"] != i18n.Pseudo || me["language_chosen"] != true {
		t.Errorf("the catalog says the person's language: %v", me)
	}

	help := func(lang string) string {
		r := httptest.NewRequest("GET", "/help", nil)
		r.Header.Set("Accept-Language", lang)
		r.Header.Set("X-Real-IP", "198.51.100.1")
		w := httptest.NewRecorder()
		c.ServeHTTP(w, r)
		return w.Body.String()
	}
	if page := help("pl"); !strings.Contains(page, `<html lang="pl" dir="ltr">`) || !strings.Contains(page, "<title>Pomoc · Northwind</title>") || !strings.Contains(page, "Nie ma jeszcze artykułów") || !strings.Contains(page, `placeholder="Szukaj w pomocy"`) {
		t.Errorf("the help center in Polish: %.2000s", page)
	}
	if page := help("fr-FR,fr"); !strings.Contains(page, `<html lang="en"`) || !strings.Contains(page, "How can we help?") {
		t.Errorf("the help center in English for a language not offered: %.600s", page)
	}
}
