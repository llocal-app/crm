// Package i18n renders sentences in a reader's language, from the same catalogs the screens read:
// one JSON file a language, each key a message in ICU's MessageFormat (its arguments, plural,
// select, number, and date for a day like 2027-05-01). The English is written in the code beside each key; en.json is extracted from
// the code, and every other file translates it. Catalogs stands under an app's own (Lay).
package i18n

import (
	"embed"
	"encoding/json"
	"io/fs"
	"maps"
	"math"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

//go:embed *.json
var Catalogs embed.FS

// Msg is one sentence: its key, its English, and the values it carries, so it can be said in
// any language at the edge where the reader is known.
type Msg struct {
	Key  string         `json:"key"`
	Text string         `json:"-"`
	Args map[string]any `json:"args,omitempty"`
}

// T makes a message: T("approval.waits", "This {object, lower} waits…", "object", "Opportunity").
func T(key, english string, pairs ...any) Msg {
	m := Msg{Key: key, Text: english}
	if len(pairs) > 0 {
		m.Args = map[string]any{}
		for i := 0; i+1 < len(pairs); i += 2 {
			m.Args[pairs[i].(string)] = pairs[i+1]
		}
	}
	return m
}

// Shown is a message a screen says, by its key: its English is written there.
func Shown(key string, pairs ...any) Msg {
	english, some := loaded["en"][key]
	if !some {
		panic("no screen says " + key)
	}
	return T(key, english, pairs...)
}

// String is the message in English: what logs and tests read.
func (m Msg) String() string { return m.In("en") }

// App is what {app} stands for in every message: an app says its own name as it starts.
var App = T("app.name", "the app")

// Calls says a message's English in the app's own words, where its people know a thing by another name.
var Calls = func(english string) string { return english }

// Pattern is the message's pattern in a language: its translation, or the English.
func (m Msg) Pattern(lang string) string {
	p := m.pattern(lang)
	if !strings.Contains(p, "{app") {
		return p
	}
	name := App.pattern(lang)
	first, size := utf8.DecodeRuneInString(name)
	return strings.NewReplacer("{app}", name, "{app, upper}", string(unicode.ToUpper(first))+name[size:]).Replace(p)
}

func (m Msg) pattern(lang string) string {
	if p, ok := catalog(lang)[m.Key]; ok {
		return p
	}
	return Calls(m.Text)
}

// In says the message in a language.
func (m Msg) In(lang string) string { return Format(lang, m.Pattern(lang), m.Args) }

// Given is the message's arguments for a page to put in: a message among them is said in the language.
func (m Msg) Given(lang string) map[string]any {
	given := maps.Clone(m.Args)
	for name, v := range given {
		if said, ok := v.(Msg); ok {
			given[name] = said.In(lang)
		}
	}
	return given
}

// The pseudo-locales: English accented and a third longer, so a sentence that missed the
// catalog shows in a screenshot; and English laid out right to left.
const (
	Pseudo = "en-XA"
	Mirror = "ar-XB"
)

var loaded = map[string]map[string]string{}

func init() { lay(Catalogs, "*.json") }

// Lay puts an app's catalogs, i18n/<lang>.json in its files, over the ones here.
func Lay(files fs.FS) { lay(files, "i18n/*.json") }

func lay(files fs.FS, at string) {
	names, _ := fs.Glob(files, at)
	for _, name := range names {
		b, _ := fs.ReadFile(files, name)
		m := map[string]string{}
		if err := json.Unmarshal(b, &m); err != nil {
			panic(name + ": " + err.Error())
		}
		delete(m, "@")
		lang := strings.TrimSuffix(path.Base(name), ".json")
		if loaded[lang] == nil {
			loaded[lang] = map[string]string{}
		}
		maps.Copy(loaded[lang], m)
	}
}

func catalog(lang string) map[string]string {
	if lang == "en" || lang == Pseudo || lang == Mirror {
		return nil
	}
	return loaded[lang]
}

// Has says there is a catalog for a language (the pseudo-locales always are).
func Has(lang string) bool {
	return lang == "en" || lang == Pseudo || lang == Mirror || loaded[lang] != nil
}

// English is every message, in English.
func English() map[string]string { return loaded["en"] }

// RTL says a language is written right to left.
func RTL(lang string) bool {
	switch strings.SplitN(lang, "-", 2)[0] {
	case "ar", "he", "fa", "ur", "ps", "yi":
		return true
	}
	return false
}

// Pick is the language a reader gets: their own choice where the company offers it, else the
// first of their browser's languages the company offers, else the company's own.
func Pick(choice, acceptLanguage string, offered []string, company string) string {
	if choice != "" && (contains(offered, choice) || choice == Pseudo || choice == Mirror) {
		return choice
	}
	for _, part := range strings.Split(acceptLanguage, ",") {
		tag := strings.TrimSpace(strings.SplitN(part, ";", 2)[0])
		if strings.HasSuffix(part, "q=0") || tag == "" {
			continue
		}
		for _, l := range offered {
			if strings.EqualFold(l, tag) {
				return l
			}
		}
		for _, l := range offered {
			if strings.EqualFold(l, strings.SplitN(tag, "-", 2)[0]) {
				return l
			}
		}
	}
	return company
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

var accents = func() map[rune]rune {
	from, to := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ", "ȧƀƈḓḗƒɠħīĵķŀḿƞǿƥɋřşŧŭṽẇẋẏẑȦƁƇḒḖƑƓĦĪĴĶĿḾȠǾƤɊŘŞŦŬṼẆẊẎẐ"
	m := map[rune]rune{}
	t := []rune(to)
	for i, r := range from {
		m[r] = t[i]
	}
	return m
}()

// Format renders a pattern: {name}, {n, number}, {n, number, percent}, {s, lower},
// {n, plural, =0 {…} one {# …} other {# …}} and {s, select, a {…} other {…}}.
// In the pseudo-locale the words are accented and the sentence a third longer, its values
// left as they are.
func Format(lang, pattern string, args map[string]any) string {
	var out strings.Builder
	format(&out, lang, pattern, args, nil)
	if lang != Pseudo {
		return out.String()
	}
	return "[" + out.String() + strings.Repeat("~", (utf8.RuneCountInString(out.String())+2)/3) + "]"
}

func format(out *strings.Builder, lang, p string, args map[string]any, hash *float64) {
	for i := 0; i < len(p); {
		c := p[i]
		if c == '#' && hash != nil {
			out.WriteString(Number(lang, *hash))
			i++
			continue
		}
		if c != '{' {
			r, n := utf8.DecodeRuneInString(p[i:])
			if a, ok := accents[r]; ok && lang == Pseudo {
				r = a
			}
			out.WriteRune(r)
			i += n
			continue
		}
		end := closing(p, i)
		arg := p[i+1 : end]
		i = end + 1
		parts := strings.SplitN(arg, ",", 3)
		name := strings.TrimSpace(parts[0])
		v := args[name]
		if len(parts) == 1 {
			out.WriteString(text(lang, v))
			continue
		}
		switch kind := strings.TrimSpace(parts[1]); kind {
		case "number":
			n := number(v)
			if len(parts) == 3 && strings.TrimSpace(parts[2]) == "percent" {
				out.WriteString(Number(lang, math.Round(n*100)) + "%")
			} else {
				out.WriteString(Number(lang, n))
			}
		case "date":
			out.WriteString(Day(lang, text(lang, v)))
		case "lower":
			s := text(lang, v)
			r, size := utf8.DecodeRuneInString(s)
			out.WriteString(string(unicode.ToLower(r)) + s[size:])
		case "plural", "select":
			opts := options(parts[2])
			if kind == "select" {
				body, ok := opts[text(lang, v)]
				if !ok {
					body = opts["other"]
				}
				format(out, lang, body, args, hash)
				continue
			}
			n := number(v)
			body, ok := opts["="+strconv.FormatFloat(n, 'f', -1, 64)]
			if !ok {
				if body, ok = opts[Plural(lang, n)]; !ok {
					body = opts["other"]
				}
			}
			format(out, lang, body, args, &n)
		default:
			panic("i18n: no type " + kind + " in " + p)
		}
	}
}

func closing(p string, open int) int {
	depth := 0
	for i := open; i < len(p); i++ {
		switch p[i] {
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	panic("i18n: unclosed { in " + p)
}

func options(s string) map[string]string {
	out := map[string]string{}
	for i := 0; i < len(s); {
		open := strings.IndexByte(s[i:], '{')
		if open < 0 {
			break
		}
		name := strings.TrimSpace(s[i : i+open])
		end := closing(s, i+open)
		out[name] = s[i+open+1 : end]
		i = end + 1
	}
	return out
}

func text(lang string, v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case int, int64, float64:
		return Number(lang, number(x))
	case Msg:
		return x.In(lang)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func number(v any) float64 {
	switch x := v.(type) {
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case float64:
		return x
	}
	panic("i18n: not a number")
}

// separators are each language's decimal sign and group sign, and the fewest digits a
// number has before it is grouped, as CLDR has them.
var separators = map[string]struct {
	decimal, group string
	least          int
}{"en": {".", ",", 4}, "pl": {",", " ", 5}, "ar": {"٫", "٬", 4}}

// Number writes a number the language's way, to two places at most.
func Number(lang string, n float64) string {
	s, ok := separators[strings.SplitN(lang, "-", 2)[0]]
	if !ok || lang == Mirror {
		s = separators["en"]
	}
	neg := n < 0
	whole := strconv.FormatFloat(math.Abs(n), 'f', 2, 64)
	digits, frac, _ := strings.Cut(whole, ".")
	frac = strings.TrimRight(frac, "0")
	if len(digits) >= s.least {
		var g []string
		for len(digits) > 3 {
			g = append([]string{digits[len(digits)-3:]}, g...)
			digits = digits[:len(digits)-3]
		}
		digits = strings.Join(append([]string{digits}, g...), s.group)
	}
	if frac != "" {
		digits += s.decimal + frac
	}
	if neg {
		digits = "-" + digits
	}
	return digits
}

// Day is a day like 2027-05-01 as a sentence says it.
func Day(lang, date string) string {
	day, err := time.Parse(time.DateOnly, date)
	switch {
	case err != nil:
		return date
	case lang == "pl":
		return strconv.Itoa(day.Day()) + " " + strings.Fields("sty lut mar kwi maj cze lip sie wrz paź lis gru")[day.Month()-1]
	}
	return day.Format("Jan 2")
}

// Clock is a time of day as a sentence says it.
func Clock(lang string, at time.Time) string {
	if lang == "pl" {
		return at.Format("15:04")
	}
	return at.Format("3:04 PM")
}

// Plural is the plural category CLDR gives a number in a language.
func Plural(lang string, n float64) string {
	whole := n == math.Trunc(n)
	i := int64(math.Abs(n))
	switch strings.SplitN(lang, "-", 2)[0] {
	case "pl":
		switch {
		case !whole:
			return "other"
		case i == 1:
			return "one"
		case i%10 >= 2 && i%10 <= 4 && (i%100 < 12 || i%100 > 14):
			return "few"
		}
		return "many"
	case "ar":
		if lang == Mirror {
			break
		}
		switch {
		case !whole:
			return "other"
		case i == 0:
			return "zero"
		case i == 1:
			return "one"
		case i == 2:
			return "two"
		case i%100 >= 3 && i%100 <= 10:
			return "few"
		case i%100 >= 11:
			return "many"
		}
		return "other"
	}
	if whole && i == 1 {
		return "one"
	}
	return "other"
}

// Names are the arguments a pattern uses, each once.
func Names(pattern string) []string {
	seen := map[string]bool{}
	var walk func(p string)
	walk = func(p string) {
		for i := 0; i < len(p); i++ {
			if p[i] != '{' {
				continue
			}
			end := closing(p, i)
			parts := strings.SplitN(p[i+1:end], ",", 3)
			seen[strings.TrimSpace(parts[0])] = true
			if len(parts) == 3 {
				for _, body := range options(parts[2]) {
					walk(body)
				}
			}
			i = end
		}
	}
	walk(pattern)
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
