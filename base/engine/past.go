package engine

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

func (e *Engine) spanned(o *Object, f *Field) bool {
	return slices.Contains(e.traits[o.Name].Spans, f.Name)
}

func (e *Engine) remembers(o *Object, f *Field) bool {
	return f.Tracked || e.traits[o.Name].History || e.spanned(o, f)
}

func (f *Field) several() bool { return f.Of != nil || f.Type == "multi_picklist" }

func (f *Field) parts(text any) []string {
	if text == nil {
		return []string{""}
	} else if f.several() {
		return strings.Split(Str(text), ";")
	}
	return []string{Str(text)}
}

func (f *Field) part(text string) any {
	as := columnType[f.Type]
	if f.Of != nil {
		as = "INTEGER"
	}
	switch {
	case text == "":
		return nil
	case f.Type == "decimal":
	case strings.HasPrefix(as, "INTEGER"):
		n, _ := strconv.ParseInt(text, 10, 64)
		return n
	case as == "REAL":
		x, _ := strconv.ParseFloat(text, 64)
		return x
	}
	return text
}

func without(from, these []string) []string {
	return slices.DeleteFunc(slices.Clone(from), func(one string) bool { return slices.Contains(these, one) })
}

func (w *Work) remember(ch *Change, changed []*Field) error {
	for _, f := range changed {
		filling := w.Filling == ch.ID
		if ch.New || !filling && !w.e.remembers(ch.Object, f) {
			continue
		}
		before, after := f.kept(ch.Old[f.Name]), f.kept(ch.Values[f.Name])
		if (f.Type == "long_text" || f.Type == "rich_text") && !filling && !w.e.traits[ch.Object.Name].History {
			before, after = nil, nil
		}
		var line int64
		if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO field_history (record_id, field_id, old_value, new_value, changed_at, changed_by, through) VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id`,
			ch.ID, f.ID, before, after, w.Now, w.Me(), w.Through()).Scan(&line); err != nil {
			return err
		}
		if ch.line == 0 || f.Type == "stage" {
			ch.line = line
		}
	}
	for _, name := range w.e.traits[ch.Object.Name].Spans {
		f, err := ch.Object.byName[name], error(nil)
		if now := f.kept(ch.Values[name]); ch.New {
			err = w.begin(ch.ID, f, now, w.Now, w.Me())
		} else if ch.Changed(name) {
			err = w.turn(ch.ID, f, f.kept(ch.Old[name]), now, w.Now, w.Me())
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (w *Work) begin(id int64, f *Field, text any, at string, by any) error {
	for _, value := range f.parts(text) {
		if err := w.Exec(`INSERT INTO field_span (record_id, field_id, value, from_at, from_by) VALUES (?, ?, ?, ?, ?)`, id, f.ID, value, at, by); err != nil {
			return err
		}
	}
	return nil
}

func (w *Work) began(o *Object, id int64) error {
	if len(w.e.traits[o.Name].Spans) == 0 {
		return nil
	}
	return w.Exec(`UPDATE field_span SET (from_at, from_by) = (SELECT created_at, created_by FROM record WHERE id = ?1) WHERE record_id = ?1 AND was IS NULL`, id)
}

func (w *Work) handed(ids []int64, from, to int64) error {
	if !slices.ContainsFunc(slices.Collect(maps.Values(w.e.traits)), func(t Trait) bool { return slices.Contains(t.Spans, "owner_id") }) {
		return nil
	}
	for _, id := range ids {
		o, err := w.Kind(id)
		if err != nil {
			return err
		}
		if f := o.byName["owner_id"]; w.e.spanned(o, f) {
			if err := w.turn(id, f, fmt.Sprint(from), fmt.Sprint(to), w.Now, w.Me()); err != nil {
				return err
			}
		}
	}
	return nil
}

func (w *Work) turn(id int64, f *Field, was, now any, at string, by any) error {
	gone, come := without(f.parts(was), f.parts(now)), without(f.parts(now), f.parts(was))
	for _, value := range gone {
		if err := w.Exec(`UPDATE field_span SET until_at = ?, until_by = ? WHERE record_id = ? AND field_id = ? AND until_at IS NULL AND value = ?`, at, by, id, f.ID, value); err != nil {
			return err
		}
	}
	for _, value := range come {
		if err := w.Exec(`INSERT INTO field_span (record_id, field_id, value, was, from_at, from_by) VALUES (?, ?, ?, ?, ?, ?)`, id, f.ID, value, strings.Join(gone, ";"), at, by); err != nil {
			return err
		}
	}
	return nil
}

func (w *Work) Replay(object string, id int64) error {
	o, err := w.C.Object(object)
	if err != nil {
		return err
	}
	names := w.e.traits[o.Name].Spans
	if len(names) == 0 {
		return nil
	}
	row, err := w.Row(o, id, "", append([]string{"created_at", "created_by"}, names...)...)
	if err != nil || row == nil {
		return err
	}
	var fields []int64
	for _, name := range names {
		fields = append(fields, o.byName[name].ID)
	}
	turns, err := Table(w.Ctx, w.Tx, fmt.Sprintf(`SELECT field_id, old_value, new_value, changed_at, changed_by FROM field_history WHERE record_id = ? AND field_id IN (%s) ORDER BY changed_at, id`, Ints(fields)), id)
	if err != nil {
		return err
	}
	type span struct {
		value                       string
		was, from, by, until, ended any
	}
	var args []any
	for _, name := range names {
		f := o.byName[name]
		var spans []*span
		hold := func(values []string, was, at, by any) {
			for _, value := range values {
				spans = append(spans, &span{value: value, was: was, from: at, by: by})
			}
		}
		for _, t := range turns {
			if Num(t["field_id"]) != f.ID {
				continue
			}
			if spans == nil {
				hold(f.parts(t["old_value"]), nil, row["created_at"], row["created_by"])
			}
			was, now := f.parts(t["old_value"]), f.parts(t["new_value"])
			gone := without(was, now)
			for _, s := range spans {
				if s.until == nil && slices.Contains(gone, s.value) {
					s.until, s.ended = t["changed_at"], t["changed_by"]
				}
			}
			hold(without(now, was), strings.Join(gone, ";"), t["changed_at"], t["changed_by"])
		}
		if spans == nil {
			hold(f.parts(f.kept(row[name])), nil, row["created_at"], row["created_by"])
		}
		for _, s := range spans {
			args = append(args, id, f.ID, s.value, s.was, s.from, s.by, s.until, s.ended)
		}
	}
	if err := w.Exec(`DELETE FROM field_span WHERE record_id = ?`, id); err != nil {
		return err
	}
	return w.Exec(`INSERT INTO field_span (record_id, field_id, value, was, from_at, from_by, until_at, until_by) VALUES `+strings.Repeat("(?, ?, ?, ?, ?, ?, ?, ?), ", len(args)/8-1)+`(?, ?, ?, ?, ?, ?, ?, ?)`, args...)
}

func (s *Select) texts(f *Field, value any) (string, error) {
	list, many := value.([]any)
	if !many {
		list = []any{value}
	}
	one := f
	if to := f.Of; to != nil {
		one = &Field{Label: f.Label, Type: "lookup", Target: to}
	}
	out := make([]string, len(list))
	for i, raw := range list {
		if raw == "me" && one.Target != nil && one.Target.Name == "user" {
			raw = s.me()
		}
		v, err := s.c.Value(one, raw, true)
		if err != nil {
			return "", err
		}
		text := ""
		if v != nil {
			text = one.kept(v).(string)
		}
		out[i] = s.Arg(text)
	}
	return strings.Join(out, ", "), nil
}

func (s *Select) moment(raw any) (from, to string, err error) {
	at, end, ok := s.c.days(Str(raw), s.e.Now())
	if !ok {
		if at, err = time.Parse(time.RFC3339, Str(raw)); err != nil {
			return "", "", Refusing(400, i18n.T("query.when", "{value} is not a day or a time, like 2026-12-05 or 2026-12-05T15:04:05Z.", "value", fmt.Sprint(raw)))
		}
		end = at.Add(time.Second)
	}
	return at.UTC().Format(Stamp), end.UTC().Format(Stamp), nil
}

func (s *Select) window(when map[string]any) (since, until string, err error) {
	for _, word := range []string{"before", "after", "on", "during"} {
		raw, given := when[word]
		if !given {
			continue
		}
		ends := []any{raw, raw}
		if word == "during" {
			if ends, _ = raw.([]any); len(ends) != 2 {
				return "", "", Refusing(400, i18n.T("query.during", "During takes two days: the first and the last."))
			}
		}
		first, past, err := s.moment(ends[0])
		if err != nil {
			return "", "", err
		}
		_, last, err := s.moment(ends[1])
		if err != nil {
			return "", "", err
		}
		switch word {
		case "before":
			until = s.Arg(first)
		case "after":
			since = s.Arg(past)
		default:
			since, until = s.Arg(first), s.Arg(last)
		}
	}
	return since, until, nil
}

func (s *Select) past(n *node, f *Field, op string, value any) (string, error) {
	when, ok := value.(map[string]any)
	if !ok && op != "changed" {
		when = map[string]any{"is": value}
	}
	since, until, wrong := s.window(when)
	among := func(key, column string) string {
		raw, given := when[key]
		if !given {
			return ""
		}
		list := s.texts
		if key == "by" {
			list = func(f *Field, raw any) (string, error) { return s.ids(f, "user", raw) }
		}
		in, err := list(f, raw)
		if err != nil {
			wrong = err
		}
		return fmt.Sprintf(" AND %s IN (%s)", column, in)
	}
	at := func(column string) (cond string) {
		if since != "" {
			cond = " AND " + column + " >= " + since
		}
		if until != "" {
			cond += " AND " + column + " < " + until
		}
		return cond
	}
	_, is := when["is"]
	_, from := when["from"]
	_, to := when["to"]
	in, query, spanned := "IN", fmt.Sprintf("SELECT record_id FROM field_span WHERE field_id = %d", f.ID), s.e.spanned(n.o, f)
	switch {
	case !s.e.remembers(n.o, f) || !spanned && (op != "changed" || f.several() && (from || to)):
		return "", Refusing(400, i18n.T("query.no_past", "What {field} was is not kept, so it can't be asked.", "field", f.Label))
	case op != "changed" && !is:
		return "", Refusing(400, i18n.T("query.was", "Say what {field} was.", "field", f.Label))
	case op != "changed":
		if op == "was_not" {
			in = "NOT IN"
		}
		query += among("is", "value") + among("by", "from_by")
		if until != "" {
			query += " AND from_at < " + until
		}
		if since != "" {
			query += " AND (until_at IS NULL OR until_at > " + since + ")"
		}
	case to && spanned:
		query += among("to", "value") + " AND was IS NOT NULL" + among("from", "was") + among("by", "from_by") + at("from_at")
	case from && spanned:
		query += among("from", "value") + " AND until_at IS NOT NULL" + among("by", "until_by") + at("until_at")
	default:
		query = fmt.Sprintf("SELECT record_id FROM field_history WHERE field_id = %d", f.ID) +
			among("from", "coalesce(old_value, '')") + among("to", "coalesce(new_value, '')") + among("by", "changed_by") + at("changed_at")
	}
	return s.found(n, f, in, query), wrong
}

type Held struct {
	Record int64  `json:"record"`
	Field  string `json:"field"`
	Value  any    `json:"value"`
	From   string `json:"from"`
	Until  string `json:"until,omitempty"`
	By     any    `json:"by,omitempty"`
}

type Turn struct {
	Record int64  `json:"record"`
	Field  string `json:"field"`
	Old    any    `json:"old_value"`
	New    any    `json:"new_value"`
	At     string `json:"changed_at"`
	By     any    `json:"changed_by"`
}

func (e *Engine) heldSQL(c *Catalog, v *Viewer, q Query, fields []string, columns string) (string, []any, error) {
	records, args, err := e.idsSQL(c, v, q)
	if err != nil {
		return "", nil, err
	}
	s, ids := e.Select(c, v, c.ByName[q.Object], q.Free), make([]int64, len(fields))
	for i, name := range fields {
		_, f, err := s.path(name)
		if err != nil {
			return "", nil, err
		}
		ids[i] = f.ID
	}
	return fmt.Sprintf(`SELECT record_id, field_id, %s WHERE record_id IN (%s) AND field_id IN (%s)%s ORDER BY record_id, 5, id`, columns, records, Ints(ids), e.present(c, s.root.o, "record_id", "field_id", ids...)), args, nil
}

const (
	spanColumns = "value, until_at, from_at, from_by FROM field_span"
	turnColumns = "old_value, new_value, changed_at, changed_by FROM field_history"
)

func (e *Engine) Spans(ctx context.Context, v *Viewer, q Query, fields ...string) ([]Held, error) {
	out := []Held{}
	return out, e.pastOf(ctx, v, q, fields, spanColumns, func(record int64, f *Field, value, until any, from string, by any) {
		out = append(out, Held{record, f.Name, f.part(Str(value)), from, Str(until), by})
	})
}

func (e *Engine) Turns(ctx context.Context, v *Viewer, q Query, fields ...string) ([]Turn, error) {
	out := []Turn{}
	return out, e.pastOf(ctx, v, q, fields, turnColumns, func(record int64, f *Field, was, now any, at string, by any) {
		out = append(out, Turn{record, f.Name, f.whole(was), f.whole(now), at, by})
	})
}

func (e *Engine) pastOf(ctx context.Context, v *Viewer, q Query, fields []string, columns string, each func(int64, *Field, any, any, string, any)) (err error) {
	c := e.Catalog()
	query, args, err := e.heldSQL(c, v, q, fields, columns)
	if err != nil {
		return err
	}
	ctx, done := Bounded(ctx, &err)
	defer done()
	return Each(ctx, e.db, query, args, func(rows *sql.Rows) error {
		var record, field int64
		var one, two, by any
		var at string
		if err := rows.Scan(&record, &field, &one, &two, &at, &by); err != nil {
			return err
		}
		each(record, c.FieldByID[field], one, two, at, by)
		return nil
	})
}

func (f *Field) moves(was, now any) (added, gone []any) {
	if !f.several() {
		return nil, nil
	}
	for _, one := range without(f.parts(now), append(f.parts(was), "")) {
		added = append(added, f.part(one))
	}
	for _, one := range without(f.parts(was), append(f.parts(now), "")) {
		gone = append(gone, f.part(one))
	}
	return added, gone
}

func (f *Field) whole(text any) any {
	if !f.several() {
		return f.part(Str(text))
	}
	out := []any{}
	for _, one := range f.parts(text) {
		if one != "" {
			out = append(out, f.part(one))
		}
	}
	return out
}
