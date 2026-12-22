package engine

import (
	"fmt"
	"html"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/base/rich"
)

// A row of text_stem and text_start is one field of one record, or, at the last place, one item.
const (
	places = 1 << 20
	spoken = places - 1
)

var typed = regexp.MustCompile(`"([^"]*)"|\S+`)

func readable(text string) string {
	if strings.HasPrefix(text, "{") {
		if doc, err := rich.Read([]byte(text)); err == nil {
			return doc.Plain(func(int64) string { return "" })
		}
	}
	return text
}

func (e *Engine) worded(o *Object) bool { return e.traits[o.Name].Words }

func (w *Work) words(o *Object, id int64, fields []*Field, values map[string]any) error {
	if !w.e.worded(o) {
		return nil
	}
	for _, f := range fields {
		if !f.Searchable {
			continue
		}
		text := Str(values[f.Name])
		if f.Type == "rich_text" && !strings.HasPrefix(text, "{") {
			text = html.UnescapeString(AnyTag.ReplaceAllString(text, " "))
		}
		if err := w.word(id*places+f.ID, readable(text)); err != nil {
			return err
		}
	}
	return nil
}

func (w *Work) spoke(item int64, text string) error {
	for _, t := range w.e.traits {
		if t.Words {
			return w.word(item*places+spoken, readable(text))
		}
	}
	return nil
}

func (w *Work) word(row int64, text string) error {
	for _, table := range []string{"text_stem", "text_start"} {
		if err := w.Exec(`DELETE FROM `+table+` WHERE rowid = ?`, row); err != nil {
			return err
		}
		if text == "" {
			continue
		}
		if err := w.Exec(`INSERT INTO `+table+` (rowid, text) VALUES (?, ?)`, row, text); err != nil {
			return err
		}
	}
	return nil
}

func termed(text string) (stems, starts string) {
	var stem, start []string
	for _, m := range typed.FindAllStringSubmatch(text, -1) {
		words := strings.FieldsFunc(m[0], func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		if len(words) > 0 && m[1] == "" && strings.HasSuffix(m[0], "*") {
			start = append(start, `"`+words[len(words)-1]+`"*`)
			words = words[:len(words)-1]
		}
		if len(words) > 0 {
			stem = append(stem, `"`+strings.Join(words, " ")+`"`)
		}
	}
	return strings.Join(stem, " AND "), strings.Join(start, " AND ")
}

func (s *Select) matches(f Filter) (string, error) {
	stems, starts := termed(Str(f.Value))
	n, in := s.root, []int64{}
	switch f.Field {
	case "talk":
	case "":
		for _, x := range n.o.Fields {
			if x.Searchable && (s.free || s.e.Access.Field(s.v, x) != "hidden") {
				in = append(in, x.ID)
			}
		}
	default:
		at, x, _, err := s.find(f.Field)
		if err != nil {
			return "", err
		} else if !x.Searchable {
			return "", Refusing(400, i18n.T("query.not_searched", "{field} isn't searched by its words.", "field", x.Label))
		}
		n, in = at, append(in, x.ID)
	}
	if !s.e.worded(n.o) {
		return "", Refusing(400, i18n.T("query.no_words", "{plural} aren't searched by their words.", "plural", n.o.Plural))
	} else if stems == "" && starts == "" {
		return "0", nil
	}
	var found []string
	for table, words := range map[string]string{"text_stem": stems, "text_start": starts} {
		if words != "" {
			found = append(found, fmt.Sprintf("SELECT rowid AS at FROM %s WHERE %[1]s MATCH %s", table, s.Arg(words)))
		}
	}
	slices.Sort(found)
	rows := strings.Join(found, " INTERSECT ")
	arms := []string{fmt.Sprintf("SELECT at / %d FROM (%s) WHERE at %% %[1]d IN (%[3]s)", places, rows, Ints(in))}
	if f.Field == "talk" || f.Field == "" {
		// CROSS keeps the words first: SQLite would take each conversation and match again for it.
		arms = append(arms, fmt.Sprintf(`SELECT cl.record_id FROM (%s) CROSS JOIN item i ON i.id = at / %d CROSS JOIN conversation c ON c.id = i.conversation_id
			CROSS JOIN conversation_link cl ON cl.conversation_id = c.id WHERE at %% %[2]d = %d AND (%s) IS 1`, rows, places, spoken, s.heard("c", "i")))
	}
	return fmt.Sprintf("%s.id IN (%s)", n.rec, strings.Join(arms, " UNION ")), nil
}
