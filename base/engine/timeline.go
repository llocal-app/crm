package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

type Timeline struct {
	Next  []map[string]any `json:"next"`
	Past  []map[string]any `json:"past"`
	After string           `json:"after,omitempty"`
}

func (e *Engine) Timeline(ctx context.Context, v *Viewer, object string, id int64, kinds []string, after string, limit int) (*Timeline, error) {
	return e.TimelineOf(ctx, v, object, id, kinds, after, limit, false)
}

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
			return nil, Refusing(400, i18n.T("timeline.kinds", `"{kind}" is no kind on a timeline: {kinds}.`, "kind", k, "kinds", either(every)))
		}
		want[k] = true
	}
	wants := func(k string) bool { return len(want) == 0 || want[k] }
	var cursor []any
	if after != "" {
		raw, err := base64.RawURLEncoding.DecodeString(after)
		if err != nil || json.Unmarshal(raw, &cursor) != nil || len(cursor) != 3 {
			return nil, Refusing(400, i18n.T("timeline.page_gone", "That page is no longer there: start the timeline again."))
		}
		at, okAt := cursor[0].(string)
		source, okSource := cursor[1].(string)
		n, okID := cursor[2].(float64)
		if !okAt || !okSource || !okID {
			return nil, Refusing(400, i18n.T("timeline.page_gone", "That page is no longer there: start the timeline again."))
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
	if found["item"], err = e.withReplies(ctx, c, v, id, by["item"]); err != nil {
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

func (t *Talk) theirs(own bool) string {
	if own && t.Through != "" {
		return " AND l.reason <> '" + t.Through + "'"
	}
	return ""
}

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
		// Replies whose first note is in the bin keep its place.
		const at = `iif(i.answers_id IS NULL, i.occurred_at, coalesce((SELECT b.kept->>'$.item[0].occurred_at' FROM item_bin b WHERE b.id = i.answers_id), i.occurred_at))`
		arms = append(arms, fmt.Sprintf(`WITH lc AS MATERIALIZED (SELECT l.conversation_id AS id, c.private_user_id AS private, (%s) AS ok
			FROM conversation_link l JOIN conversation c ON c.id = l.conversation_id WHERE l.record_id = :rec%s AND %s)
			SELECT 'item' AS source, `+at+` AS at, i.id AS id FROM lc JOIN item i ON i.conversation_id = lc.id
			WHERE i.kind IN (%s) AND (i.answers_id IS NULL OR i.id = (SELECT min(x.id) FROM item x WHERE x.conversation_id = lc.id)) AND CASE WHEN lc.private IS NOT NULL THEN lc.private = %d WHEN lc.ok IS 1 THEN 1 ELSE %s END`,
			s.thread("c"), e.talk.theirs(own), s.audience("c"), strings.Join(talk, ", "), s.v.Self(), s.own("i"))+before(at, "item", "i.id")+tail)
	}
	var along []string
	for _, x := range e.comings {
		if !wants(x.Object) {
			continue
		}
		s := e.Select(c, v, c.ByName[x.Object], false)
		s.prefix = x.Object
		s.restrict(&Query{total: true})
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
		arms = append(arms, fmt.Sprintf(`SELECT 'change' AS source, h.changed_at AS at, h.id AS id FROM field_history h WHERE h.record_id = :rec AND (h.field_id IS NULL OR h.field_id IN (%s))%s%s`,
			Ints(shown), only, e.present(c, o, "h.record_id", "h.field_id"))+before("h.changed_at", "change", "h.id")+tail)
	}
	for i, arm := range arms {
		arms[i] = "SELECT * FROM (" + arm + ")"
	}
	return "SELECT source, at, id FROM (" + strings.Join(arms, " UNION ALL ") + fmt.Sprintf(") ORDER BY at DESC, source DESC, id DESC LIMIT %d", limit+1),
		append(args, e.Params(c, v)...)
}

// withReplies are items, each with what answers it, the oldest first. Where the note they answer is in the bin, one that is gone stands for it.
func (e *Engine) withReplies(ctx context.Context, c *Catalog, v *Viewer, rec int64, ids []int64) (map[int64]map[string]any, error) {
	out, err := e.items(ctx, c, v, rec, ids)
	at := map[int64]int64{}
	for id, one := range out {
		at[Num(one["conversation_id"])] = id
	}
	if err != nil || len(at) == 0 {
		return out, err
	}
	answers, err := idsIn(ctx, e.db, `SELECT id FROM item WHERE answers_id IS NOT NULL AND conversation_id IN (`+Ints(slices.Collect(maps.Keys(at)))+`) ORDER BY occurred_at, id`)
	if err != nil {
		return nil, err
	}
	found, err := e.items(ctx, c, v, rec, answers)
	for _, id := range answers {
		one := found[id]
		one["at"] = one["occurred_at"]
		first := at[Num(one["conversation_id"])]
		if out[first]["answers"] != nil {
			out[first] = map[string]any{"id": one["answers"], "kind": one["kind"], "is_gone": true, "conversation_id": one["conversation_id"], "mentions": []any{}}
		}
		replies, _ := out[first]["replies"].([]map[string]any)
		out[first]["replies"] = append(replies, one)
	}
	return out, err
}

func (e *Engine) items(ctx context.Context, c *Catalog, v *Viewer, rec int64, ids []int64) (map[int64]map[string]any, error) {
	out := map[int64]map[string]any{}
	if len(ids) == 0 {
		return out, nil
	}
	query, args := e.ItemsSQL(c, v, rec, ids)
	err := Each(ctx, e.db, query, args, func(rows *sql.Rows) error {
		var id, public int64
		var kind, at, body, mentions, reactions string
		var direction, subject, duration, outcome, by, byName, through, updated, conversation, url, reason, via, viaKind, viaName, doc, audience, keptTo, answers any
		if err := rows.Scan(&id, &kind, &direction, &public, &at, &subject, &body, &duration, &outcome, &by, &byName, &through, &updated, &conversation, &url, &reason,
			&via, &viaKind, &viaName, &mentions, &reactions, &doc, &audience, &keptTo, &answers); err != nil {
			return err
		}
		one := map[string]any{"id": id, "kind": kind, "direction": direction, "is_public": public == 1, "occurred_at": at, "subject": subject, "body": body,
			"duration_seconds": duration, "outcome": outcome, "created_by": by, "created_by.name": byName, "through": through, "updated_at": updated,
			"conversation_id": conversation, "url": url, "reason": reason, "mentions": json.RawMessage(mentions)}
		if slices.Contains(e.talk.Written, kind) {
			one["reactions"] = json.RawMessage(reactions)
		}
		if doc != nil {
			one["doc"] = doc
		}
		if answers != nil {
			one["answers"] = answers
			delete(one, "subject")
		}
		if audience != nil {
			one["audience"] = Kept{Str(audience), Str(keptTo)}
		}
		if o := c.ByID[Num(viaKind)]; via != nil && o != nil {
			one["via"] = map[string]any{"id": via, "object": o.Name, "name": e.Called(v, o, Str(viaName))}
		}
		out[id] = one
		return nil
	})
	if err == nil {
		err = e.shownRich(ctx, e.db, v, slices.Collect(maps.Values(out)), "doc")
	}
	if err != nil {
		return nil, err
	}
	if v.readsMarkdown() {
		for _, one := range out {
			if doc, ok := one["doc"]; ok {
				one["body"] = doc
				delete(one, "doc")
			}
		}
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
		i.created_by, `+wrote("i")+`, i.created_through, i.updated_at, i.conversation_id, i.url, l.reason, vr.id, vr.object_id, `+called+`,
		(SELECT json_group_array(json_object('id', m.user_id, 'name', mu.name)) FROM item_mention m JOIN _user mu ON mu.id = m.user_id WHERE m.item_id = i.id),
		(SELECT json_group_array(json_object('emoji', x.emoji, 'people', json(x.people))) FROM (SELECT ir.emoji, json_group_array(json_object('id', ir.user_id, 'name', iu.name)) AS people
			FROM item_reaction ir JOIN _user iu ON iu.id = ir.user_id WHERE ir.item_id = i.id GROUP BY ir.emoji ORDER BY min(ir.created_at), ir.emoji) x),
		i.doc, c.audience, `+e.audienceName("c")+`, i.answers_id
		FROM item i JOIN conversation c ON c.id = i.conversation_id LEFT JOIN _user u ON u.id = i.created_by
		LEFT JOIN conversation_link l ON l.conversation_id = i.conversation_id AND l.record_id = ?
		LEFT JOIN record vr ON vr.id = l.via_record_id AND vr.deleted_at IS NULL AND (%s) IS 1
		WHERE i.id IN (%s)`, may, Ints(ids)), append([]any{rec}, e.Params(c, v)...)
}

func (e *Engine) title(c *Catalog, v *Viewer, rec string) string {
	var said []string
	for _, o := range c.Objects {
		if f := o.title; f != nil && e.Access.Field(v, f) != "hidden" {
			said = append(said, fmt.Sprintf("(SELECT s.%s FROM %s s WHERE s.id = %s.id)", Ident(f.Column), Ident(o.Table), rec))
		}
	}
	if len(said) > 1 {
		return "coalesce(" + strings.Join(said, ", ") + ")"
	}
	return strings.Join(said, "")
}

func (e *Engine) calledBy(c *Catalog, v *Viewer, rec string) string {
	if title := e.title(c, v, rec); title != "" {
		return fmt.Sprintf("coalesce(%s, %s.name)", title, rec)
	}
	return rec + ".name"
}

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

func (e *Engine) changes(ctx context.Context, c *Catalog, v *Viewer, o *Object, rec int64, ids []int64) (map[int64]map[string]any, error) {
	out := map[int64]map[string]any{}
	if len(ids) == 0 {
		return out, nil
	}
	mine, err := e.ListIn(ctx, e.db, c, v, Query{Object: o.Name, Fields: []string{"id"}, ID: rec, Sort: []string{"id"}, Change: true})
	if err != nil {
		return nil, err
	}
	to := newPointed()
	err = Each(ctx, e.db, fmt.Sprintf(`SELECT h.id, h.event, h.field_id, h.old_value, h.new_value, h.changed_at, h.changed_by, `+wrote("h")+`, h.through
		FROM field_history h LEFT JOIN _user u ON u.id = h.changed_by WHERE h.id IN (%s)`, Ints(ids)), nil, func(rows *sql.Rows) error {
		var id int64
		var event, at string
		var field sql.NullInt64
		var old, now, by, byName, through any
		if err := rows.Scan(&id, &event, &field, &old, &now, &at, &by, &byName, &through); err != nil {
			return err
		}
		one := map[string]any{"id": id, "kind": "change", "event": event, "old_value": old, "new_value": now, "changed_at": at, "changed_by": by, "changed_by.name": byName, "through": through}
		if event == "bond" {
			one["old_value"], one["app"] = nil, e.bondApp(old)
		}
		if f := c.FieldByID[field.Int64]; f != nil {
			one["field"], one["label"] = f.Name, f.Label
			one["old_value"], one["new_value"] = f.asWords(old), f.asWords(now)
			if f.Of != nil || e.traits[o.Name].History {
				one["added"], one["removed"] = f.moves(old, now)
			}
			one["can_undo"] = through != nil && len(mine.Records) == 1 && f.Column != "" && !f.ReadOnly && e.Access.Field(v, f) == ""
			to.ask(f, old, now)
		}
		if merged, ok := old.(string); ok && event == "merged" && e.Called(v, o, "x") == "" {
			one["old_value"], _, _ = strings.Cut(merged, " ")
		}
		if event == "approval" && old == "changed" {
			one["new_value"] = e.unhidden(v, o, Str(now))
		}
		out[id] = one
		return nil
	})
	if err == nil {
		err = to.find(ctx, e, v)
	}
	for _, one := range out {
		if f := o.byName[Str(one["field"])]; f != nil && cmp.Or(f.Target, f.Of) != nil {
			one["old_value.name"], one["new_value.name"] = to.called(f, one["old_value"]), to.called(f, one["new_value"])
		}
	}
	return out, err
}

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

func (e *Engine) NextSQL(c *Catalog, v *Viewer, object string, rec int64, own bool) (string, []any) {
	x := e.comings[slices.IndexFunc(e.comings, func(x Coming) bool { return x.Object == object })]
	s := e.Select(c, v, c.ByName[x.Object], false)
	s.restrict(&Query{total: true})
	order := x.Order(s.Col)
	s.Where = append(s.Where, x.Ahead(s.Col), "r.id IN ("+x.About(":rec", own)+")")
	query, args := s.SQL("r.id", " ORDER BY "+order+", r.id LIMIT 50")
	return query, append(args, sql.Named("rec", rec), sql.Named("moment", e.Stamp()))
}

func (e *Engine) Undo(ctx context.Context, v *Viewer, object string, id, change int64) error {
	if _, err := e.Get(ctx, v, object, id, []string{"id"}); err != nil {
		return err
	}
	c := e.Catalog()
	var field sql.NullInt64
	var old, now any
	err := e.db.QueryRowContext(ctx, `SELECT field_id, old_value, new_value FROM field_history WHERE id = ? AND record_id = ? AND event = 'changed'`, change, id).Scan(&field, &old, &now)
	if err == sql.ErrNoRows {
		return Refusing(404, i18n.T("timeline.no_change", "There's no such change to take back."))
	} else if err != nil {
		return err
	}
	f := c.FieldByID[field.Int64]
	if o := c.ByName[object]; o == nil || f == nil || o.byName[f.Name] != f || e.Access.Field(v, f) == "hidden" {
		return Refusing(404, i18n.T("timeline.no_change", "There's no such change to take back."))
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
