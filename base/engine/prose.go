package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/base/rich"
)

// Prose is what someone writes: Markdown, or a document as an editor makes one.
type Prose string

func (p *Prose) UnmarshalJSON(raw []byte) error {
	if raw[0] == '{' {
		*p = Prose(raw)
		return nil
	}
	return json.Unmarshal(raw, (*string)(p))
}

type reading struct {
	rich.Node
	text string
	doc  any
}

func (w *Work) read(words Prose) (reading, error) {
	text := strings.TrimSpace(string(words))
	doc, err := rich.From(text)
	if err != nil {
		return reading{}, RefusingOn("body", i18n.T("talk.not_a_document", "These words can't be read: {why}.", "why", err.Error()))
	}
	if doc.Empty() {
		return reading{Node: doc}, nil
	}
	called, err := names(w.Ctx, w.Tx, doc)
	if err != nil {
		return reading{}, err
	}
	s := reading{Node: doc, text: strings.TrimSpace(doc.Plain(called))}
	if !doc.Simple() {
		s.doc = document(doc)
	} else if strings.Join(strings.Fields(s.text), " ") == strings.Join(strings.Fields(text), " ") {
		s.text = text
	}
	return s, nil
}

func document(doc rich.Node) string {
	raw, _ := json.Marshal(doc)
	return string(raw)
}

func names(ctx context.Context, q Queryer, docs ...rich.Node) (func(rich.Attrs) string, error) {
	called := map[rich.Attrs]string{}
	var people, teams []int64
	for _, doc := range docs {
		p, t := doc.Mentions()
		people, teams = append(people, p...), append(teams, t...)
	}
	for _, in := range []struct {
		table string
		ids   []int64
		as    func(int64) rich.Attrs
	}{{"_user", people, func(id int64) rich.Attrs { return rich.Attrs{Person: id} }}, {"_group", teams, func(id int64) rich.Attrs { return rich.Attrs{Team: id} }}} {
		if len(in.ids) == 0 {
			continue
		}
		if err := Each(ctx, q, fmt.Sprintf(`SELECT id, name FROM %s WHERE id IN (%s)`, in.table, Ints(in.ids)), nil, func(rows *sql.Rows) error {
			var id int64
			var name string
			err := rows.Scan(&id, &name)
			called[in.as(id)] = name
			return err
		}); err != nil {
			return nil, err
		}
	}
	return func(a rich.Attrs) string { return called[a] }, nil
}

// An agent, a key and a flow read Markdown; a person's screen reads the document.
func (v *Viewer) readsMarkdown() bool { return v != nil && v.Through != "" && !v.Documents }

func (e *Engine) shownRich(ctx context.Context, q Queryer, v *Viewer, records []map[string]any, fields ...string) error {
	markdown := v.readsMarkdown()
	var docs []rich.Node
	for _, r := range records {
		for _, name := range fields {
			text, ok := r[name].(string)
			if !ok {
				continue
			}
			doc := rich.Stored(text)
			if r[name] = json.RawMessage(document(doc)); markdown {
				r[name], docs = doc, append(docs, doc)
			}
		}
	}
	if len(docs) == 0 {
		return nil
	}
	called, err := names(ctx, q, docs...)
	for _, r := range records {
		for _, name := range fields {
			if doc, ok := r[name].(rich.Node); ok {
				r[name] = doc.Markdown(called)
			}
		}
	}
	return err
}

func parseRich(f *Field, raw any) (any, error) {
	text, ok := raw.(string)
	if !ok {
		b, _ := json.Marshal(raw)
		text = string(b)
	}
	doc, err := rich.From(strings.TrimSpace(text))
	if err != nil {
		return nil, Refusing(400, i18n.T("value.rich", "{field} can't be read: {why}.", "field", f.Label, "why", err.Error()))
	}
	if doc.Empty() {
		return nil, nil
	}
	if text = document(doc); len(text) > rich.MaxBytes {
		return nil, Refusing(400, i18n.T("value.rich_long", "{field} is too long: keep it under 1 MB.", "field", f.Label))
	}
	return text, nil
}

func unnamed(rich.Attrs) string { return "" }

func plainly(text string) string { return rich.Stored(text).Plain(unnamed) }

// sameRich compares what someone sends with what is stored, as they read it: an agent reads Markdown.
func (w *Work) sameRich(sent, stored any) (bool, error) {
	if sent == nil || stored == nil {
		return sent == stored, nil
	}
	doc := rich.Stored(Str(stored))
	if sent == document(doc) || !w.V.readsMarkdown() {
		return sent == document(doc), nil
	}
	called, err := names(w.Ctx, w.Tx, doc)
	return sent == document(rich.FromMarkdown(doc.Markdown(called))), err
}

func excerptOf(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(text) > 80 {
		text = string([]rune(text)[:79]) + "…"
	}
	return text
}

// keptFiles makes the files drafted for a document part of what holds it.
func (w *Work) keptFiles(doc rich.Node, records []int64, item, by any) error {
	files := doc.Files()
	if len(files) == 0 {
		return nil
	}
	return w.Exec(fmt.Sprintf(`UPDATE file SET is_draft = 0, item_id = ? WHERE id IN (%s) AND record_id IN (%s) AND is_draft = 1 AND created_by IS ?`, Ints(files), Ints(records)), item, by)
}

func (w *Work) namedIn(ch *Change, f *Field) error {
	now, was := rich.Stored(Str(ch.Values[f.Name])), rich.Node{}
	if old, ok := ch.Old[f.Name].(string); ok {
		was = rich.Stored(old)
	}
	if err := w.keptFiles(now, []int64{ch.ID}, nil, w.Me()); err != nil {
		return err
	}
	people, teams := now.Mentions()
	before, theirs := was.Mentions()
	people = slices.DeleteFunc(people, func(id int64) bool { return slices.Contains(before, id) })
	teams = slices.DeleteFunc(teams, func(id int64) bool { return slices.Contains(theirs, id) })
	them, err := w.members(people, teams)
	if err != nil {
		return err
	}
	for _, id := range them {
		as := *w
		if as.V, err = w.e.People(w.Ctx, id); err != nil {
			return err
		}
		if row, err := as.Row(ch.Object, ch.ID, "read"); err != nil {
			return err
		} else if row == nil || w.e.Access.Field(as.V, f) == "hidden" {
			continue
		}
		if err := w.Notify(id, "mentioned", ch.ID, fmt.Sprintf("field:%d:%d:%s", ch.ID, f.ID, w.Now)); err != nil {
			return err
		}
	}
	return nil
}

func (w *Work) members(people, teams []int64) ([]int64, error) {
	if len(people)+len(teams) == 0 {
		return nil, nil
	}
	return w.IDs(fmt.Sprintf(`SELECT id FROM _user WHERE gone_at IS NULL AND (id IN (%s) OR id IN (SELECT user_id FROM _user_group WHERE group_id IN (%s))) ORDER BY id`, Ints(append(people, 0)), Ints(append(teams, 0))))
}
