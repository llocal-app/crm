package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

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

// Reading is prose as an item keeps it: its plain words, and the document where that says more. A record it mentions is only
// what kind of thing it is in Text, which all who read the item may see, and goes by its id in Sought, the words to find it by.
type Reading struct {
	rich.Node
	Text   string
	Doc    any
	Sought string
}

func (w *Work) Reads(words Prose) (Reading, error) {
	text := strings.TrimSpace(string(words))
	doc, err := rich.From(text)
	if err != nil {
		return Reading{}, RefusingOn("body", i18n.T("talk.not_a_document", "These words can't be read: {why}.", "why", err.Error()))
	}
	if doc.Empty() {
		return Reading{Node: doc}, nil
	}
	called, err := names(w.Ctx, w.Tx, doc)
	if err != nil {
		return Reading{}, err
	}
	s := Reading{Node: doc, Text: strings.TrimSpace(doc.Plain(called))}
	s.Sought = sought(s.Text, doc)
	if !doc.Simple() {
		s.Doc = document(doc)
	} else if strings.Join(strings.Fields(s.Text), " ") == strings.Join(strings.Fields(text), " ") {
		s.Text, s.Sought = text, text
	}
	return s, nil
}

// Abroad is what someone wrote as another app may have it: Markdown with nobody and no file of this app's in it.
func Abroad(ctx context.Context, q Queryer, words Prose) (string, error) {
	doc, err := rich.From(strings.TrimSpace(string(words)))
	if err != nil {
		return "", RefusingOn("body", i18n.T("talk.not_a_document", "These words can't be read: {why}.", "why", err.Error()))
	}
	called, err := names(ctx, q, doc)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(doc.Loose(called).Markdown(unnamed)), nil
}

func document(doc rich.Node) string {
	raw, _ := json.Marshal(doc)
	return string(raw)
}

func names(ctx context.Context, q Queryer, docs ...rich.Node) (func(rich.Attrs) string, error) {
	called := map[rich.Attrs]string{}
	var people, teams, records []int64
	for _, doc := range docs {
		p, t := doc.Mentions()
		people, teams, records = append(people, p...), append(teams, t...), append(records, doc.Records()...)
	}
	for _, in := range []struct {
		named string
		ids   []int64
		as    func(int64) rich.Attrs
	}{
		{"_user", people, func(id int64) rich.Attrs { return rich.Attrs{Person: id} }},
		{"_group", teams, func(id int64) rich.Attrs { return rich.Attrs{Team: id} }},
		{"(SELECT r.id, '#' || lower(replace(o.label, ' ', '-')) AS name FROM record r JOIN _object o ON o.id = r.object_id)", records, func(id int64) rich.Attrs { return rich.Attrs{Record: id} }},
	} {
		if len(in.ids) == 0 {
			continue
		}
		if err := Each(ctx, q, fmt.Sprintf(`SELECT id, name FROM %s WHERE id IN (%s)`, in.named, Ints(in.ids)), nil, func(rows *sql.Rows) error {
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

// NamesFor says what those a document mentions are called to a reader: a record they may not see is only what kind of thing it is.
func (e *Engine) NamesFor(ctx context.Context, v *Viewer, docs ...rich.Node) (func(rich.Attrs) string, error) {
	called, err := names(ctx, e.Reader(ctx), docs...)
	var records []int64
	for _, doc := range docs {
		records = append(records, doc.Records()...)
	}
	if err != nil || len(records) == 0 {
		return called, err
	}
	known, err := e.recordsTo(ctx, v, records)
	return func(a rich.Attrs) string {
		if a.Record != 0 {
			return known[a.Record].word()
		}
		return called(a)
	}, err
}

// WordsFor are the plain words of what was said as a reader may have them, from the body and the document it is kept with.
func (e *Engine) WordsFor(ctx context.Context, v *Viewer, body, doc string) (string, error) {
	if !strings.Contains(doc, `"record":`) {
		return body, nil
	}
	read := rich.Stored(doc)
	called, err := e.NamesFor(ctx, v, read)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(read.Plain(called)), nil
}

// sought has each record a document mentions by its id, so that nobody finds by its name what they may not see.
func sought(text string, doc rich.Node) string {
	for _, id := range doc.Records() {
		text += " " + recordWord(id)
	}
	return text
}

func recordWord(id int64) string { return fmt.Sprintf("zzr%d", id) }

// An agent, a key and a flow read Markdown; a person's screen reads the document.
func (v *Viewer) readsMarkdown() bool { return v != nil && v.Through != "" && !v.Documents }

// InMarkdown is the same reader of what is written to a file.
func (v *Viewer) InMarkdown() *Viewer {
	as := *v
	as.Through, as.Documents = "export", false
	return &as
}

func (e *Engine) shownRich(ctx context.Context, v *Viewer, records []map[string]any, fields ...string) error {
	markdown := v.readsMarkdown()
	var docs []rich.Node
	for _, r := range records {
		for _, name := range fields {
			text, ok := r[name].(string)
			if !ok {
				continue
			}
			if !markdown {
				r[name] = rich.Shown(text)
				continue
			}
			doc := rich.Stored(text)
			r[name], docs = doc, append(docs, doc)
		}
	}
	if len(docs) == 0 {
		return nil
	}
	called, err := e.NamesFor(ctx, v, docs...)
	for _, r := range records {
		for _, name := range fields {
			if doc, ok := r[name].(rich.Node); ok {
				r[name] = doc.Markdown(called)
			}
		}
	}
	return err
}

// RichFor is one stored text as its reader gets it: a document, or Markdown.
func (e *Engine) RichFor(ctx context.Context, v *Viewer, stored string) (any, error) {
	one := map[string]any{"text": stored}
	err := e.shownRich(ctx, v, []map[string]any{one}, "text")
	return one["text"], err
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

func (f *Field) asWords(v any) any {
	if text, ok := v.(string); ok {
		return f.words(text)
	}
	return v
}

func (f *Field) words(text string) string {
	if f.Type == "rich_text" && text != "" {
		return plainly(text)
	}
	return text
}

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
	return sent == document(rich.FromLines(doc.Markdown(called))), err
}

// Takes gives an item what its words hold beside them: the document, the files put in it and whom it names.
func (w *Work) Takes(item int64, body Reading, mentions, records []int64) error {
	if body.Doc != nil {
		if err := w.Exec(`UPDATE item SET doc = ? WHERE id = ?`, body.Doc, item); err != nil {
			return err
		}
	}
	if err := w.keptFiles(body.Node, records, item, w.Me()); err != nil {
		return err
	}
	people, teams := body.Mentions()
	return w.mention(item, append(mentions, people...), teams, records)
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
	finds, err := w.e.finds(w.Ctx, w.Tx, w.C, w.V)
	if err != nil {
		return err
	}
	var none bool
	if err := w.Tx.QueryRowContext(w.Ctx, fmt.Sprintf(`SELECT (SELECT count(*) FROM _user WHERE id IN (%s)) < ? OR (SELECT count(*) FROM _group WHERE id IN (%s)) < ?`, Ints(people), Ints(teams)), len(people), len(teams)).Scan(&none); err != nil {
		return err
	} else if none || slices.ContainsFunc(people, func(id int64) bool { return !finds(id) }) {
		return RefusingOn(f.Name, i18n.T("talk.mention", "Mention someone who may open {app}."))
	}
	them, err := w.members(people, teams)
	if err != nil {
		return err
	}
	for _, id := range them {
		as := *w
		if as.V, err = w.person(id); err != nil {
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
