package engine

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Timeline is a record's activity: what is coming and overdue (Next, on the first page
// only: its open tasks, the overdue first, and its events still to come), then the past,
// newest first, a page at a time (Past, with After for the page after it): what was said,
// tasks done, events held, and its fields' changes.
type Timeline struct {
	Next  []map[string]any `json:"next"`
	Past  []map[string]any `json:"past"`
	After string           `json:"after,omitempty"`
}

// Timeline is a record's timeline, of every kind or of those named (note, call, meeting,
// email, chat, sms, form, task, event, change). An account's has what was said with its
// people and on its deals, and their tasks and events. Nothing is on it that the viewer may
// not read: an item by the rule for talk, a task or an event as a record, a change to a
// field hidden from them not at all.
func (e *Engine) Timeline(ctx context.Context, v *Viewer, object string, id int64, kinds []string, after string, limit int) (*Timeline, error) {
	return e.TimelineOf(ctx, v, object, id, kinds, after, limit, false)
}

// TimelineOf is Timeline, or with own a record's own only: on an account, what was written on
// it, with it or from its domain, and its own tasks and events, without what came through its
// people and its opportunities.
func (e *Engine) TimelineOf(ctx context.Context, v *Viewer, object string, id int64, kinds []string, after string, limit int, own bool) (_ *Timeline, err error) {
	if _, err := e.Get(ctx, v, object, id, []string{"id"}); err != nil {
		return nil, err
	}
	ctx, done := Bounded(ctx, &err)
	defer done()
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	want := map[string]bool{}
	every := slices.Clone(e.talk.Kinds)
	for _, x := range e.comings {
		every = append(every, x.Object)
	}
	every = append(every, "change")
	for _, k := range kinds {
		if !slices.Contains(every, k) {
			return nil, Refuse(400, "%q is no kind on a timeline: %s.", k, either(every))
		}
		want[k] = true
	}
	wants := func(k string) bool { return len(want) == 0 || want[k] }
	var cursor []any
	if after != "" {
		raw, err := base64.RawURLEncoding.DecodeString(after)
		if err != nil || json.Unmarshal(raw, &cursor) != nil || len(cursor) != 3 {
			return nil, Refuse(400, "That page is no longer there: start the timeline again.")
		}
		at, okAt := cursor[0].(string)
		source, okSource := cursor[1].(string)
		n, okID := cursor[2].(float64)
		if !okAt || !okSource || !okID {
			return nil, Refuse(400, "That page is no longer there: start the timeline again.")
		}
		cursor = []any{at, source, int64(n)}
	}
	c := e.Catalog()
	o := c.ByName[object]
	query, args := e.PastSQL(c, v, o, id, wants, cursor, limit, own)
	type moment struct {
		source, at string
		id         int64
	}
	var page []moment
	if err := Each(ctx, e.db, query, args, func(rows *sql.Rows) error {
		var m moment
		err := rows.Scan(&m.source, &m.at, &m.id)
		page = append(page, m)
		return err
	}); err != nil {
		return nil, err
	}
	t := &Timeline{Next: []map[string]any{}, Past: []map[string]any{}}
	if len(page) > limit {
		last := page[limit-1]
		raw, _ := json.Marshal([]any{last.at, last.source, last.id})
		t.After, page = base64.RawURLEncoding.EncodeToString(raw), page[:limit]
	}
	by := map[string][]int64{}
	for _, m := range page {
		by[m.source] = append(by[m.source], m.id)
	}
	found := map[string]map[int64]map[string]any{}
	if found["item"], err = e.items(ctx, c, v, id, by["item"]); err != nil {
		return nil, err
	}
	for _, x := range e.comings {
		if found[x.Object], err = e.byIDs(ctx, v, &x, by[x.Object]); err != nil {
			return nil, err
		}
	}
	if found["change"], err = e.changes(ctx, c, v, o, id, by["change"]); err != nil {
		return nil, err
	}
	for _, m := range page {
		if one := found[m.source][m.id]; one != nil {
			one["at"] = m.at
			t.Past = append(t.Past, one)
		}
	}
	if after == "" {
		t.Next, err = e.next(ctx, c, v, id, wants, own)
	}
	return t, err
}

// theirs leaves out, for a record's own timeline, what came to it through another record.
func (t *Talk) theirs(own bool) string {
	if own && t.Through != "" {
		return " AND l.reason <> '" + t.Through + "'"
	}
	return ""
}

// pastSQL is the statement for a page of a timeline's past: each kind's newest, from its
// own index, then merged in order. It gives each moment's kind of row, time and id.
func (e *Engine) PastSQL(c *Catalog, v *Viewer, o *Object, id int64, wants func(string) bool, cursor []any, limit int, own bool) (string, []any) {
	args := []any{sql.Named("rec", id), sql.Named("moment", e.Stamp())}
	if cursor != nil {
		args = append(args, sql.Named("cat", cursor[0]), sql.Named("csource", cursor[1]), sql.Named("cid", cursor[2]))
	}
	before := func(at, source, id string) string {
		if cursor == nil {
			return ""
		}
		return fmt.Sprintf(" AND (%[1]s < :cat OR %[1]s = :cat AND ('%[2]s' < :csource OR '%[2]s' = :csource AND %[3]s < :cid))", at, source, id)
	}
	tail := fmt.Sprintf(" ORDER BY at DESC, id DESC LIMIT %d", limit+1)
	var arms []string
	var talk []string
	for _, k := range e.talk.Kinds {
		if wants(k) {
			talk = append(talk, "'"+k+"'")
		}
	}
	if len(talk) > 0 {
		s := e.Select(c, v, c.ByName["record"], false)
		// Whether a thread may be read is worked out once for each thread, then for its items
		// only what is their own: who wrote them and who was on them.
		arms = append(arms, fmt.Sprintf(`WITH lc AS MATERIALIZED (SELECT l.conversation_id AS id, c.private_user_id AS private, (%s) AS ok
			FROM conversation_link l JOIN conversation c ON c.id = l.conversation_id WHERE l.record_id = :rec%s)
			SELECT 'item' AS source, i.occurred_at AS at, i.id AS id FROM lc JOIN item i ON i.conversation_id = lc.id
			WHERE i.kind IN (%s) AND CASE WHEN lc.private IS NOT NULL THEN lc.private = %d WHEN lc.ok IS 1 THEN 1 ELSE %s END`,
			s.thread("c"), e.talk.theirs(own), strings.Join(talk, ", "), s.v.Self(), s.own("i"))+before("i.occurred_at", "item", "i.id")+tail)
	}
	var along []string
	for _, x := range e.comings {
		if !wants(x.Object) {
			continue
		}
		s := e.Select(c, v, c.ByName[x.Object], false)
		s.prefix = x.Object
		s.restrict(&Query{})
		at := s.Col(x.At)
		s.Where = append(s.Where, x.Over(s.Col), "r.id IN ("+x.About(":rec", own)+")"+before(at, x.Object, "r.id"))
		query, more := s.SQL(fmt.Sprintf("'%s' AS source, %s AS at, r.id AS id", x.Object, at), tail)
		arms, args = append(arms, query), append(args, more...)
		if x.History != "" {
			along = append(along, "'"+x.History+"'")
		}
	}
	if wants("change") || len(along) > 0 {
		shown, only := []int64{0}, ""
		for _, f := range o.Fields {
			if e.Access.Field(v, f) != "hidden" {
				shown = append(shown, f.ID)
			}
		}
		if !wants("change") {
			only = " AND h.event IN (" + strings.Join(along, ", ") + ")"
		}
		arms = append(arms, fmt.Sprintf(`SELECT 'change' AS source, h.changed_at AS at, h.id AS id FROM field_history h WHERE h.record_id = :rec AND (h.field_id IS NULL OR h.field_id IN (%s))%s`,
			Ints(shown), only)+before("h.changed_at", "change", "h.id")+tail)
	}
	for i, arm := range arms {
		arms[i] = "SELECT * FROM (" + arm + ")"
	}
	return "SELECT source, at, id FROM (" + strings.Join(arms, " UNION ALL ") + fmt.Sprintf(") ORDER BY at DESC, source DESC, id DESC LIMIT %d", limit+1),
		append(args, e.Params(c, v)...)
}

// items are what was said, by id, as a timeline shows them: with who wrote it, whom it
// mentions, and on an account's timeline the record of the account's it came through, where
// the viewer may read that record.
func (e *Engine) items(ctx context.Context, c *Catalog, v *Viewer, rec int64, ids []int64) (map[int64]map[string]any, error) {
	out := map[int64]map[string]any{}
	if len(ids) == 0 {
		return out, nil
	}
	query, args := e.ItemsSQL(c, v, rec, ids)
	err := Each(ctx, e.db, query, args, func(rows *sql.Rows) error {
		var id, public int64
		var kind, at, body, mentions string
		var direction, subject, duration, outcome, by, byName, through, updated, conversation, url, reason, via, viaKind, viaName any
		if err := rows.Scan(&id, &kind, &direction, &public, &at, &subject, &body, &duration, &outcome, &by, &byName, &through, &updated, &conversation, &url, &reason,
			&via, &viaKind, &viaName, &mentions); err != nil {
			return err
		}
		one := map[string]any{"id": id, "kind": kind, "direction": direction, "is_public": public == 1, "occurred_at": at, "subject": subject, "body": body,
			"duration_seconds": duration, "outcome": outcome, "created_by": by, "created_by.name": byName, "through": through, "updated_at": updated,
			"conversation_id": conversation, "url": url, "reason": reason, "mentions": json.RawMessage(mentions)}
		if o := c.ByID[Num(viaKind)]; via != nil && o != nil {
			one["via"] = map[string]any{"id": via, "object": o.Name, "name": e.Called(v, o, Str(viaName))}
		}
		out[id] = one
		return nil
	})
	if err != nil {
		return nil, err
	}
	if e.talk.Dress != nil {
		err = e.talk.Dress(ctx, v, out)
	}
	return out, err
}

func (e *Engine) ItemsSQL(c *Catalog, v *Viewer, rec int64, ids []int64) (string, []any) {
	s := e.Select(c, v, c.ByName["record"], false)
	may := s.Whichever("vr")
	called := e.calledBy(c, v, "vr")
	return fmt.Sprintf(`SELECT i.id, i.kind, i.direction, i.is_public, i.occurred_at, nullif(coalesce(i.subject, c.subject), ''), i.body, i.duration_seconds, i.outcome,
		i.created_by, u.name, i.created_through, i.updated_at, i.conversation_id, i.url, l.reason, vr.id, vr.object_id, `+called+`,
		(SELECT json_group_array(json_object('id', m.user_id, 'name', mu.name)) FROM item_mention m JOIN _user mu ON mu.id = m.user_id WHERE m.item_id = i.id)
		FROM item i JOIN conversation c ON c.id = i.conversation_id LEFT JOIN _user u ON u.id = i.created_by
		LEFT JOIN conversation_link l ON l.conversation_id = i.conversation_id AND l.record_id = ?
		LEFT JOIN record vr ON vr.id = l.via_record_id AND vr.deleted_at IS NULL AND (%s) IS 1
		WHERE i.id IN (%s)`, may, Ints(ids)), append([]any{rec}, e.Params(c, v)...)
}

// title is the subject of the record aliased rec where its object names it by a number and the
// viewer may read it, or "" where no object does.
func (e *Engine) title(c *Catalog, v *Viewer, rec string) string {
	var said []string
	for _, o := range c.Objects {
		if f := o.title(); f != nil && e.Access.Field(v, f) != "hidden" {
			said = append(said, fmt.Sprintf("(SELECT s.%s FROM %s s WHERE s.id = %s.id)", Ident(f.Column), Ident(o.Table), rec))
		}
	}
	if len(said) > 1 {
		return "coalesce(" + strings.Join(said, ", ") + ")"
	}
	return strings.Join(said, "")
}

// calledBy is the record aliased rec as a line names it: by its subject, where a number is its name.
func (e *Engine) calledBy(c *Catalog, v *Viewer, rec string) string {
	if title := e.title(c, v, rec); title != "" {
		return fmt.Sprintf("coalesce(%s, %s.name)", title, rec)
	}
	return rec + ".name"
}

// byIDs are records that lie on timelines, by id, read through the builder.
func (e *Engine) byIDs(ctx context.Context, v *Viewer, x *Coming, ids []int64) (map[int64]map[string]any, error) {
	out := map[int64]map[string]any{}
	if len(ids) == 0 {
		return out, nil
	}
	in := make([]any, len(ids))
	for i, id := range ids {
		in[i] = id
	}
	page, err := e.List(ctx, v, Query{Object: x.Object, Fields: x.Fields, Filters: []Filter{{"id", "in", in}}, Limit: 200})
	if err != nil {
		return nil, err
	}
	for _, r := range page.Records {
		r["kind"] = x.Object
		out[r["id"].(int64)] = r
	}
	return out, nil
}

// changes are lines of a record's history, by id, as a timeline shows them: a stage and a
// person by name, and Undo where it was an agent's change the viewer may take back.
func (e *Engine) changes(ctx context.Context, c *Catalog, v *Viewer, o *Object, rec int64, ids []int64) (map[int64]map[string]any, error) {
	out := map[int64]map[string]any{}
	if len(ids) == 0 {
		return out, nil
	}
	mine, err := e.ListIn(ctx, e.db, c, v, Query{Object: o.Name, Fields: []string{"id"}, ID: rec, Sort: []string{"id"}, Change: true})
	if err != nil {
		return nil, err
	}
	people := map[string]string{}
	err = Each(ctx, e.db, fmt.Sprintf(`SELECT h.id, h.event, h.field_id, h.old_value, h.new_value, h.changed_at, h.changed_by, u.name, h.through
		FROM field_history h LEFT JOIN _user u ON u.id = h.changed_by WHERE h.id IN (%s)`, Ints(ids)), nil, func(rows *sql.Rows) error {
		var id int64
		var event, at string
		var field sql.NullInt64
		var old, now, by, byName, through any
		if err := rows.Scan(&id, &event, &field, &old, &now, &at, &by, &byName, &through); err != nil {
			return err
		}
		one := map[string]any{"id": id, "kind": "change", "event": event, "old_value": old, "new_value": now, "changed_at": at, "changed_by": by, "changed_by.name": byName, "through": through}
		if f := c.FieldByID[field.Int64]; f != nil {
			one["field"], one["label"] = f.Name, f.Label
			one["can_undo"] = through != nil && len(mine.Records) == 1 && f.Column != "" && !f.ReadOnly && e.Access.Field(v, f) == ""
			for _, side := range []string{"old_value", "new_value"} {
				n, _ := strconv.ParseInt(Str(one[side]), 10, 64)
				switch {
				case f.Type == "stage" && c.StageByID[n] != nil:
					one[side+".name"] = c.StageByID[n].Name
				case f.Target != nil && f.Target.Name == "user" && n != 0:
					people[Str(one[side])] = ""
					one[side+".name"] = Str(one[side])
				}
			}
		}
		if merged, ok := old.(string); ok && event == "merged" && e.Called(v, o, "x") == "" {
			one["old_value"], _, _ = strings.Cut(merged, " ")
		}
		out[id] = one
		return nil
	})
	if err != nil || len(people) == 0 {
		return out, err
	}
	err = Each(ctx, e.db, `SELECT id, name FROM _user WHERE id IN (SELECT value FROM json_each(?))`, []any{"[" + strings.Join(slices.Collect(maps.Keys(people)), ",") + "]"}, func(rows *sql.Rows) error {
		var id, name string
		err := rows.Scan(&id, &name)
		people[id] = name
		return err
	})
	for _, one := range out {
		for _, side := range []string{"old_value", "new_value"} {
			if key, ok := one[side+".name"].(string); ok && one["field"] != nil && c.ByName[o.Name].byName[Str(one["field"])].Type != "stage" {
				one[side+".name"] = people[key]
			}
		}
	}
	return out, err
}

// next is what is coming on a record, by day; 50 of each object at most.
func (e *Engine) next(ctx context.Context, c *Catalog, v *Viewer, rec int64, wants func(string) bool, own bool) ([]map[string]any, error) {
	out := []map[string]any{}
	zone := c.zone
	if v != nil {
		var err error
		if zone, err = e.ZoneOf(ctx, v.ID); err != nil {
			return nil, err
		}
	}
	today := e.Now().In(zone).Format(time.DateOnly)
	ahead := make([][]map[string]any, len(e.comings))
	for i, x := range e.comings {
		if !wants(x.Object) {
			continue
		}
		query, args := e.NextSQL(c, v, x.Object, rec, own)
		var ids []int64
		if err := Each(ctx, e.db, query, args, func(rows *sql.Rows) error {
			var id int64
			err := rows.Scan(&id)
			ids = append(ids, id)
			return err
		}); err != nil {
			return nil, err
		}
		found, err := e.byIDs(ctx, v, &x, ids)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			if one := found[id]; one != nil {
				if x.Dress != nil {
					x.Dress(one, today)
				}
				ahead[i] = append(ahead[i], one)
			}
		}
	}
	for {
		first := -1
		for i, x := range e.comings {
			if len(ahead[i]) > 0 && (first < 0 || x.Day(ahead[i][0], zone) < e.comings[first].Day(ahead[first][0], zone)) {
				first = i
			}
		}
		if first < 0 {
			return out, nil
		}
		out, ahead[first] = append(out, ahead[first][0]), ahead[first][1:]
	}
}

// nextSQL is the statement for a record's records to come of one object: their ids, in order.
func (e *Engine) NextSQL(c *Catalog, v *Viewer, object string, rec int64, own bool) (string, []any) {
	x := e.comings[slices.IndexFunc(e.comings, func(x Coming) bool { return x.Object == object })]
	s := e.Select(c, v, c.ByName[x.Object], false)
	s.restrict(&Query{})
	order := x.Order(s.Col)
	s.Where = append(s.Where, x.Ahead(s.Col), "r.id IN ("+x.About(":rec", own)+")")
	query, args := s.SQL("r.id", " ORDER BY "+order+", r.id LIMIT 50")
	return query, append(args, sql.Named("rec", rec), sql.Named("moment", e.Stamp()))
}

// Undo takes back a change to a field shown on a timeline: the field is set to what it was,
// unless it has since been changed again, which is refused as any change made over another is.
func (e *Engine) Undo(ctx context.Context, v *Viewer, object string, id, change int64) error {
	if _, err := e.Get(ctx, v, object, id, []string{"id"}); err != nil {
		return err
	}
	c := e.Catalog()
	var field sql.NullInt64
	var old, now any
	err := e.db.QueryRowContext(ctx, `SELECT field_id, old_value, new_value FROM field_history WHERE id = ? AND record_id = ? AND event = 'changed'`, change, id).Scan(&field, &old, &now)
	if err == sql.ErrNoRows {
		return Refuse(404, "There's no such change to take back.")
	} else if err != nil {
		return err
	}
	f := c.FieldByID[field.Int64]
	if o := c.ByName[object]; o == nil || f == nil || o.byName[f.Name] != f || e.Access.Field(v, f) == "hidden" {
		return Refuse(404, "There's no such change to take back.")
	}
	return e.Write(ctx, v, func(w *Work) error {
		if err := w.Update(object, id, map[string]any{f.Name: old}, map[string]any{f.Name: now}); err != nil {
			return err
		}
		for _, do := range w.e.undone {
			if err := do(w, change); err != nil {
				return err
			}
		}
		return nil
	})
}
