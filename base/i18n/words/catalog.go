// Package words holds an app's words to its catalogs, for the app's own tests: Hold extracts the
// English from the code into en.json and checks every language against it, and Swept fails on
// words written into a screen, a page or a refusal any other way.
package words

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/llocal-app/crm/base/i18n"
)

// Layer is a part of an app that keeps catalogs of its own, in i18n/ under Dir. Not is what under
// Dir is another's: a layer of its own, a copy, code that says nothing.
type Layer struct {
	Dir string
	Not []string
}

func (l Layer) at(name string) string { return path.Join(l.Dir, name) }

func (l Layer) sources(t *testing.T) []string {
	var out []string
	err := filepath.WalkDir(l.Dir, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		under, _ := filepath.Rel(l.Dir, file)
		if d.IsDir() && under != "." && (strings.HasPrefix(d.Name(), ".") || slices.Contains(l.Not, filepath.ToSlash(under))) {
			return filepath.SkipDir
		}
		if ext := path.Ext(file); (ext == ".go" || ext == ".ts") && !strings.HasSuffix(file, "_test.go") && !strings.HasSuffix(file, ".spec.ts") {
			out = append(out, filepath.ToSlash(file))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

var (
	tsMessage = regexp.MustCompile("\\b(?:t|parts)\\(\\s*'([a-z0-9_.]+)'\\s*,\\s*('(?:[^'\\\\]|\\\\.)*'|\"(?:[^\"\\\\]|\\\\.)*\")")
	tmplMsg   = regexp.MustCompile(`\{\{t \$?\.Lang "([a-z0-9_.]+)" "((?:[^"\\]|\\.)*)"(?: [^{}]*)?\}?\}?`)
)

// messages are what the layer's code says, by key, each with its English; said is what the layers
// under it say.
func (l Layer) messages(t *testing.T, said map[string]string) map[string]string {
	out := map[string]string{}
	put := func(file, key, english string) {
		was, under := said[key]
		if !under {
			was = out[key]
		}
		if was != "" && was != english {
			t.Errorf("%s: %s says %q here and %q elsewhere: one key, one sentence", file, key, english, was)
		}
		if !under {
			out[key] = english
		}
	}
	for _, file := range l.sources(t) {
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

const header = "English, extracted from the code by I18N_WRITE=1 go test -run TestTheCatalog ./app. Never edit it by hand: change the English where it is written."

// languages are the layer's catalogs, each by its language, with what each says of itself ("@").
func (l Layer) languages(t *testing.T) map[string]map[string]string {
	out := map[string]map[string]string{}
	names, _ := filepath.Glob(l.at("i18n/*.json"))
	for _, name := range names {
		b, _ := os.ReadFile(name)
		m := map[string]string{}
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		out[strings.TrimSuffix(path.Base(name), ".json")] = m
	}
	return out
}

func (l Layer) write(t *testing.T, lang string, messages map[string]string) {
	b, _ := json.MarshalIndent(messages, "", "  ")
	b = []byte(strings.NewReplacer(`\u003c`, "<", `\u003e`, ">", `\u0026`, "&").Replace(string(b)))
	if err := os.WriteFile(l.at("i18n/"+lang+".json"), append(b, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Hold checks each layer's catalogs, the lowest first: en.json has just what the layer's code says
// and no layer under it does, but for what an app calls by a name of its own (i18n.Calls), and every other language says all of it,
// with the same values. said is
// the English of what lies under them all. With I18N_WRITE set it writes en.json first, and moves
// a message's translations to the layer its code is in now.
func Hold(t *testing.T, said map[string]string, layers ...Layer) {
	said = maps.Clone(said)
	if said == nil {
		said = map[string]string{}
	}
	translated := map[string]map[string]string{}
	for _, l := range layers {
		for lang, messages := range l.languages(t) {
			if translated[lang] == nil {
				translated[lang] = map[string]string{}
			}
			maps.Copy(translated[lang], messages)
		}
	}
	for _, l := range layers {
		code := l.messages(t, said)
		for key, english := range said {
			if own := i18n.Calls(english); own != english && key != "@" {
				code[key] = own
			}
		}
		code["@"] = header
		if os.Getenv("I18N_WRITE") != "" {
			l.write(t, "en", code)
			for lang, messages := range translated {
				if lang != "en" {
					here := maps.Clone(messages)
					maps.DeleteFunc(here, func(key, _ string) bool { _, ok := code[key]; return !ok })
					l.write(t, lang, here)
				}
			}
		}
		languages := l.languages(t)
		for key, english := range code {
			if languages["en"][key] != english {
				t.Errorf("%s is %q in the code but %q in %s: run I18N_WRITE=1 go test -run TestTheCatalog ./app", key, english, languages["en"][key], l.at("i18n/en.json"))
			}
		}
		for lang, messages := range languages {
			for key, pattern := range messages {
				english, ok := code[key]
				if !ok {
					t.Errorf("%s has %s, which no code of its says: run I18N_WRITE=1 go test -run TestTheCatalog ./app", l.at("i18n/"+lang+".json"), key)
					continue
				}
				if key == "@" {
					continue
				}
				for _, name := range i18n.Names(pattern) {
					if !slices.Contains(i18n.Names(english), name) {
						t.Errorf("%s in %s uses {%s}, which its English does not give", key, lang, name)
					}
				}
				for _, n := range []int{0, 1, 2, 5, 22, 1000} {
					say(t, lang, key, pattern, n)
				}
			}
			for key := range code {
				if _, ok := messages[key]; !ok && lang != "en" {
					t.Errorf("%s lacks %s", l.at("i18n/"+lang+".json"), key)
				}
			}
		}
		maps.Copy(said, code)
	}
}

func say(t *testing.T, lang, key, pattern string, n int) {
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("%s in %s does not say a sentence: %v", key, lang, r)
		}
	}()
	values := map[string]any{}
	for _, name := range i18n.Names(pattern) {
		values[name] = n
	}
	i18n.Msg{Text: pattern, Args: values}.In(lang)
}
