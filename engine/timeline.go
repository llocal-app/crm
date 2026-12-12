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

// talkKinds are the kinds of item: what was said.
var talkKinds = []string{"note", "call", "meeting", "email", "chat", "sms", "form"}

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
	if _, err := e.get(ctx, v, object, id, []string{"id"}); err != nil {
		return nil, err
	}
	ctx, done := bounded(ctx, &err)
	defer done()
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	want := map[string]bool{}
	for _, k := range kinds {
		if !slices.Contains(talkKinds, k) && k != "task" && k != "event" && k != "change" {
			return nil, refuse(400, "%q is no kind on a timeline: note, call, meeting, email, chat, sms, form, task, event or change.", k)
		}
		want[k] = true
	}
	wants := func(k string) bool { return len(want) == 0 || want[k] }
	var cursor []any
	if after != "" {
		raw, err := base64.RawURLEncoding.DecodeString(after)
		if err != nil || json.Unmarshal(raw, &cursor) != nil || len(cursor) != 3 {
			return nil, refuse(400, "That page is no longer there: start the timeline again.")
		}
		at, okAt := cursor[0].(string)
		source, okSource := cursor[1].(string)
		n, okID := cursor[2].(float64)
		if !okAt || !okSource || !okID {
			return nil, refuse(400, "That page is no longer there: start the timeline again.")
		}
		cursor = []any{at, source, int64(n)}
	}
	c := e.Catalog()
	o := c.objects[object]
	query, args := e.pastSQL(c, v, o, id, wants, cursor, limit, own)
	type moment struct {
		source, at string
		id         int64
	}
	var page []moment
	if err := each(ctx, e.db, query, args, func(rows *sql.Rows) error {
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
	for _, kind := range []string{"task", "event"} {
		if found[kind], err = e.byIDs(ctx, v, kind, by[kind]); err != nil {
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

// theirs leaves out, for a record's own timeline, what came to it through its people and its
// opportunities.
func theirs(own bool) string {
	if own {
		return " AND l.reason <> 'account'"
	}
	return ""
}

// aboutOf is about, or with own only the tasks or events about the record itself.
func aboutOf(table, rec string, own bool) string {
	if own {
		return fmt.Sprintf(`SELECT id FROM %s WHERE what_id = %s`, table, rec)
	}
	return about(table, rec)
}

// about is the tasks or events of a record: those about it, with it, of its account, or
// linked to it as a second person or record.
func about(table, rec string) string {
	return fmt.Sprintf(`SELECT id FROM %[1]s WHERE what_id = %[2]s UNION SELECT id FROM %[1]s WHERE who_id = %[2]s UNION SELECT id FROM %[1]s WHERE account_id = %[2]s
		UNION SELECT record_id FROM record_link WHERE related_id = %[2]s`, table, rec)
}

// pastSQL is the statement for a page of a timeline's past: each kind's newest, from its
// own index, then merged in order. It gives each moment's kind of row, time and id.
func (e *Engine) pastSQL(c *Catalog, v *Viewer, o *Object, id int64, wants func(string) bool, cursor []any, limit int, own bool) (string, []any) {
	args := []any{sql.Named("rec", id), sql.Named("moment", e.now())}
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
	for _, k := range talkKinds {
		if wants(k) {
			talk = append(talk, "'"+k+"'")
		}
	}
	if len(talk) > 0 {
		s := e.sel(c, v, c.objects["record"], false)
		// Whether a thread may be read is worked out once for each thread, then for its items
		// only what is their own: who wrote them and who was on them.
		arms = append(arms, fmt.Sprintf(`WITH lc AS MATERIALIZED (SELECT l.conversation_id AS id, c.private_user_id AS private, (%s) AS ok
			FROM conversation_link l JOIN conversation c ON c.id = l.conversation_id WHERE l.record_id = :rec%s)
			SELECT 'item' AS source, i.occurred_at AS at, i.id AS id FROM lc JOIN item i ON i.conversation_id = lc.id
			WHERE i.kind IN (%s) AND CASE WHEN lc.private IS NOT NULL THEN lc.private = %d WHEN lc.ok IS 1 THEN 1 ELSE %s END`,
			s.thread("c"), theirs(own), strings.Join(talk, ", "), s.v.self(), s.own("i"))+before("i.occurred_at", "item", "i.id")+tail)
	}
	for _, kind := range []string{"task", "event"} {
		if !wants(kind) {
			continue
		}
		s := e.sel(c, v, c.objects[kind], false)
		s.prefix = kind[:2]
		s.restrict(&Query{})
		var at string
		if kind == "task" {
			at = s.column(s.root, c.objects[kind].byName["completed_at"])
			s.where = append(s.where, at+" IS NOT NULL")
		} else {
			at = s.column(s.root, c.objects[kind].byName["start_at"])
			s.where = append(s.where, s.column(s.root, c.objects[kind].byName["end_at"])+" < :moment")
		}
		s.where = append(s.where, "r.id IN ("+aboutOf(kind, ":rec", own)+")"+before(at, kind, "r.id"))
		query, more := s.sql(fmt.Sprintf("'%s' AS source, %s AS at, r.id AS id", kind, at), tail)
		arms, args = append(arms, query), append(args, more...)
	}
	// A booked meeting moved or cancelled is a change of the record's, and a meeting's too.
	if wants("change") || wants("event") {
		shown, only := []int64{0}, ""
		for _, f := range o.Fields {
			if e.Access.Field(v, f) != "hidden" {
				shown = append(shown, f.ID)
			}
		}
		if !wants("change") {
			only = " AND h.event = 'meeting'"
		}
		arms = append(arms, fmt.Sprintf(`SELECT 'change' AS source, h.changed_at AS at, h.id AS id FROM field_history h WHERE h.record_id = :rec AND (h.field_id IS NULL OR h.field_id IN (%s))%s`,
			ints(shown), only)+before("h.changed_at", "change", "h.id")+tail)
	}
	for i, arm := range arms {
		arms[i] = "SELECT * FROM (" + arm + ")"
	}
	return "SELECT source, at, id FROM (" + strings.Join(arms, " UNION ALL ") + fmt.Sprintf(") ORDER BY at DESC, source DESC, id DESC LIMIT %d", limit+1),
		append(args, e.named(c, v)...)
}

// items are what was said, by id, as a timeline shows them: with who wrote it, whom it
// mentions, and on an account's timeline the record of the account's it came through, where
// the viewer may read that record.
func (e *Engine) items(ctx context.Context, c *Catalog, v *Viewer, rec int64, ids []int64) (map[int64]map[string]any, error) {
	out := map[int64]map[string]any{}
	if len(ids) == 0 {
		return out, nil
	}
	query, args := e.itemsSQL(c, v, rec, ids)
	err := each(ctx, e.db, query, args, func(rows *sql.Rows) error {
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
		if o := c.byID[num(viaKind)]; via != nil && o != nil {
			one["via"] = map[string]any{"id": via, "object": o.Name, "name": e.called(v, o, str(viaName))}
		}
		out[id] = one
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, e.mailOf(ctx, v, out)
}

// mailOf adds to each mail what a thread shows of it: who wrote it and to whom, whether it
// went, when one waiting goes, its files, whether its thread is its owner's alone, and whether
// it came through the viewer's own mailbox, which is what lets them make it private or save
// the whole of it. A meeting gets who came and for how long. Bcc is its writer's to see.
func (e *Engine) mailOf(ctx context.Context, v *Viewer, items map[int64]map[string]any) error {
	var ids []int64
	for id, one := range items {
		if one["kind"] == "email" || one["kind"] == "meeting" || one["kind"] == "chat" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	// A message from Slack: its files, each a name and a link there.
	if err := each(ctx, e.db, fmt.Sprintf(`SELECT id, attached FROM item WHERE kind = 'chat' AND id IN (%s)`, ints(ids)), nil, func(rows *sql.Rows) error {
		var id int64
		var attached string
		err := rows.Scan(&id, &attached)
		items[id]["attached"] = json.RawMessage(attached)
		return err
	}); err != nil {
		return err
	}
	var me int64
	if v != nil {
		me = v.ID
	}
	mail := map[int64]map[string]any{}
	if err := each(ctx, e.db, fmt.Sprintf(`SELECT i.id, coalesce(i.delivery, ''), i.has_attachments, c.private_user_id IS NOT NULL, coalesce(m.kind = 'personal' AND m.user_id = ?, 0), coalesce(g.kind, ''),
		coalesce(o.send_at, ''), coalesce(o.error, ''), coalesce(o.file_ids, '[]'), i.attached FROM item i JOIN conversation c ON c.id = i.conversation_id LEFT JOIN mailbox m ON m.id = i.mailbox_id
		LEFT JOIN connection n ON n.id = m.connection_id LEFT JOIN integration g ON g.id = n.integration_id LEFT JOIN outbox o ON o.item_id = i.id WHERE i.kind = 'email' AND i.id IN (%s)`, ints(ids)),
		[]any{me}, func(rows *sql.Rows) error {
			var id int64
			var delivery, system, sendAt, problem, files, arrived string
			var has, private, mine bool
			if err := rows.Scan(&id, &delivery, &has, &private, &mine, &system, &sendAt, &problem, &files, &arrived); err != nil {
				return err
			}
			one := map[string]any{"delivery": delivery, "has_attachments": has, "is_private": private, "is_mine": mine, "system": system, "error": problem, "to": []any{}, "cc": []any{}, "bcc": []any{}, "files": []any{},
				"attached": json.RawMessage(arrived)}
			if delivery == "waiting" {
				one["send_at"] = sendAt
			}
			var attached []int64
			json.Unmarshal([]byte(files), &attached)
			if len(attached) > 0 {
				one["file_ids"] = attached
			}
			mail[id] = one
			items[id]["mail"] = one
			return nil
		}); err != nil {
		return err
	}
	var files []int64
	for _, one := range mail {
		if of, ok := one["file_ids"].([]int64); ok {
			files = append(files, of...)
		}
	}
	if len(files) > 0 {
		named := map[int64]map[string]any{}
		if err := each(ctx, e.db, fmt.Sprintf(`SELECT id, name, size FROM file WHERE id IN (%s)`, ints(files)), nil, func(rows *sql.Rows) error {
			var id, size int64
			var name string
			err := rows.Scan(&id, &name, &size)
			named[id] = map[string]any{"id": id, "name": name, "size": size}
			return err
		}); err != nil {
			return err
		}
		for _, one := range mail {
			of, _ := one["file_ids"].([]int64)
			list := []any{}
			for _, id := range of {
				if f := named[id]; f != nil {
					list = append(list, f)
				}
			}
			one["files"] = list
			delete(one, "file_ids")
		}
	}
	// A lead or contact is named as their record names them, where the viewer may read it, and otherwise by the name
	// their mail came with. Whether they may is asked once a person, not once a message.
	c := e.Catalog()
	may := e.sel(c, v, c.objects["record"], false).test(c.objects["person"], "pr", false)
	if may == "" {
		may = "1"
	}
	known, lead := map[int64]string{}, map[int64]bool{}
	if err := each(ctx, e.db, fmt.Sprintf(`SELECT pr.id, coalesce(pr.name, ''), pr.object_id = (SELECT id FROM _object WHERE name = 'lead') FROM record pr
		WHERE pr.id IN (SELECT ep.person_id FROM participant p JOIN endpoint ep ON ep.id = p.endpoint_id WHERE p.item_id IN (%s) AND ep.user_id IS NULL)
		AND pr.deleted_at IS NULL AND (%s) IS 1`, ints(ids), may), e.named(c, v), func(rows *sql.Rows) error {
		var id int64
		var name string
		var isLead bool
		err := rows.Scan(&id, &name, &isLead)
		known[id], lead[id] = name, isLead
		return err
	}); err != nil {
		return err
	}
	guessed := map[int64][]map[string]any{}
	if err := each(ctx, e.db, fmt.Sprintf(`SELECT p.item_id, p.role, ep.address, coalesce(u.name, ''), coalesce(ep.name, ''), ep.person_id, ep.user_id, p.seconds, i.created_by, p.endpoint_id, coalesce(p.guess_person_id, 0)
		FROM participant p JOIN item i ON i.id = p.item_id JOIN endpoint ep ON ep.id = p.endpoint_id LEFT JOIN _user u ON u.id = ep.user_id WHERE p.item_id IN (%s) ORDER BY p.item_id, p.endpoint_id`, ints(ids)), nil, func(rows *sql.Rows) error {
		var id, endpoint, guess int64
		var role, address, name, given string
		var person, user, seconds, by sql.NullInt64
		if err := rows.Scan(&id, &role, &address, &name, &given, &person, &user, &seconds, &by, &endpoint, &guess); err != nil {
			return err
		}
		if name == "" {
			name = cmp.Or(known[person.Int64], given)
		}
		who := map[string]any{"address": address, "name": name}
		// Anyone may have an address there: Not sales offers no rule for its domain.
		if _, d, _ := strings.Cut(address, "@"); slices.Contains(freeMail, d) {
			who["free"] = true
		}
		if user.Valid {
			who["user_id"] = user.Int64
		}
		// A contact the viewer may read is named as the record it is, so a deal can offer the people its mail is with.
		if _, reads := known[person.Int64]; reads && !lead[person.Int64] {
			who["contact_id"] = person.Int64
		}
		switch one := mail[id]; {
		case role == "attendee":
			if seconds.Valid {
				who["seconds"] = seconds.Int64
			}
			// A guest known only by name, guessed to be a contact: the guess is said, with a question mark, to whoever may read that contact.
			if who["endpoint_id"] = endpoint; guess != 0 {
				guessed[guess] = append(guessed[guess], who)
			}
			came, _ := items[id]["attended"].([]any)
			items[id]["attended"] = append(came, who)
		case items[id]["kind"] == "chat" && role == "from":
			items[id]["from"] = who
		case one == nil || role == "bcc" && (!by.Valid || by.Int64 != me):
		case role == "from":
			one["from"] = who
		default:
			one[role] = append(one[role].([]any), who)
		}
		return nil
	}); err != nil || len(guessed) == 0 {
		return err
	}
	ofGuess := []int64{}
	for id := range guessed {
		ofGuess = append(ofGuess, id)
	}
	return each(ctx, e.db, fmt.Sprintf(`SELECT pr.id, coalesce(pr.name, '') FROM record pr WHERE pr.id IN (%s) AND pr.deleted_at IS NULL AND (%s) IS 1`, ints(ofGuess), may), e.named(c, v), func(rows *sql.Rows) error {
		var id int64
		var name string
		err := rows.Scan(&id, &name)
		for _, who := range guessed[id] {
			who["guess"] = map[string]any{"id": id, "name": name}
		}
		return err
	})
}

func (e *Engine) itemsSQL(c *Catalog, v *Viewer, rec int64, ids []int64) (string, []any) {
	s := e.sel(c, v, c.objects["record"], false)
	may := s.whichever("vr")
	called := e.caseCalled(c, v, "vr")
	return fmt.Sprintf(`SELECT i.id, i.kind, i.direction, i.is_public, i.occurred_at, nullif(coalesce(i.subject, c.subject), ''), i.body, i.duration_seconds, i.outcome,
		i.created_by, u.name, i.created_through, i.updated_at, i.conversation_id, i.url, l.reason, vr.id, vr.object_id, `+called+`,
		(SELECT json_group_array(json_object('id', m.user_id, 'name', mu.name)) FROM item_mention m JOIN _user mu ON mu.id = m.user_id WHERE m.item_id = i.id)
		FROM item i JOIN conversation c ON c.id = i.conversation_id LEFT JOIN _user u ON u.id = i.created_by
		LEFT JOIN conversation_link l ON l.conversation_id = i.conversation_id AND l.record_id = ?
		LEFT JOIN record vr ON vr.id = l.via_record_id AND vr.deleted_at IS NULL AND (%s) IS 1
		WHERE i.id IN (%s)`, may, ints(ids)), append([]any{rec}, e.named(c, v)...)
}

// caseCalled is the name of the record aliased rec as a line names it: a case by what it is
// about rather than its number, where the viewer may read its subject.
func (e *Engine) caseCalled(c *Catalog, v *Viewer, rec string) string {
	if o := c.objects["case"]; o != nil && o.Field("subject") != nil && e.Access.Field(v, o.Field("subject")) != "hidden" {
		return fmt.Sprintf("coalesce((SELECT sc.subject FROM support_case sc WHERE sc.id = %[1]s.id), %[1]s.name)", rec)
	}
	return rec + ".name"
}

// byIDs are tasks or events by id, read through the builder.
func (e *Engine) byIDs(ctx context.Context, v *Viewer, object string, ids []int64) (map[int64]map[string]any, error) {
	out := map[int64]map[string]any{}
	if len(ids) == 0 {
		return out, nil
	}
	in := make([]any, len(ids))
	for i, id := range ids {
		in[i] = id
	}
	fields := map[string][]string{"task": TaskFields, "event": EventFields}[object]
	page, err := e.List(ctx, v, Query{Object: object, Fields: fields, Filters: []Filter{{"id", "in", in}}, Limit: 200})
	if err != nil {
		return nil, err
	}
	for _, r := range page.Records {
		r["kind"] = object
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
	mine, err := e.list(ctx, e.db, c, v, Query{Object: o.Name, Fields: []string{"id"}, id: rec, Sort: []string{"id"}, Change: true})
	if err != nil {
		return nil, err
	}
	people := map[string]string{}
	err = each(ctx, e.db, fmt.Sprintf(`SELECT h.id, h.event, h.field_id, h.old_value, h.new_value, h.changed_at, h.changed_by, u.name, h.through
		FROM field_history h LEFT JOIN _user u ON u.id = h.changed_by WHERE h.id IN (%s)`, ints(ids)), nil, func(rows *sql.Rows) error {
		var id int64
		var event, at string
		var field sql.NullInt64
		var old, now, by, byName, through any
		if err := rows.Scan(&id, &event, &field, &old, &now, &at, &by, &byName, &through); err != nil {
			return err
		}
		one := map[string]any{"id": id, "kind": "change", "event": event, "old_value": old, "new_value": now, "changed_at": at, "changed_by": by, "changed_by.name": byName, "through": through}
		if f := c.fields[field.Int64]; f != nil {
			one["field"], one["label"] = f.Name, f.Label
			one["can_undo"] = through != nil && len(mine.Records) == 1 && f.Column != "" && !f.ReadOnly && e.Access.Field(v, f) == ""
			for _, side := range []string{"old_value", "new_value"} {
				n, _ := strconv.ParseInt(str(one[side]), 10, 64)
				switch {
				case f.Type == "stage" && c.stages[n] != nil:
					one[side+".name"] = c.stages[n].Name
				case f.lookup != nil && f.lookup.Name == "user" && n != 0:
					people[str(one[side])] = ""
					one[side+".name"] = str(one[side])
				}
			}
		}
		if merged, ok := old.(string); ok && event == "merged" && e.called(v, o, "x") == "" {
			one["old_value"], _, _ = strings.Cut(merged, " ")
		}
		out[id] = one
		return nil
	})
	if err != nil || len(people) == 0 {
		return out, err
	}
	err = each(ctx, e.db, `SELECT id, name FROM _user WHERE id IN (SELECT value FROM json_each(?))`, []any{"[" + strings.Join(slices.Collect(maps.Keys(people)), ",") + "]"}, func(rows *sql.Rows) error {
		var id, name string
		err := rows.Scan(&id, &name)
		people[id] = name
		return err
	})
	for _, one := range out {
		for _, side := range []string{"old_value", "new_value"} {
			if key, ok := one[side+".name"].(string); ok && one["field"] != nil && c.objects[o.Name].byName[str(one["field"])].Type != "stage" {
				one[side+".name"] = people[key]
			}
		}
	}
	return out, err
}

// next is what is coming on a record: its open tasks, by due date with the overdue first and
// those with no date last, and its events still to come, by start; 50 of each at most.
func (e *Engine) next(ctx context.Context, c *Catalog, v *Viewer, rec int64, wants func(string) bool, own bool) ([]map[string]any, error) {
	out := []map[string]any{}
	zone := c.zone
	if v != nil {
		var err error
		if zone, err = e.zone(ctx, v.ID); err != nil {
			return nil, err
		}
	}
	today := e.Now().In(zone).Format(time.DateOnly)
	var tasks, events []map[string]any
	for _, kind := range []string{"task", "event"} {
		if !wants(kind) {
			continue
		}
		query, args := e.nextSQL(c, v, kind, rec, own)
		var ids []int64
		if err := each(ctx, e.db, query, args, func(rows *sql.Rows) error {
			var id int64
			err := rows.Scan(&id)
			ids = append(ids, id)
			return err
		}); err != nil {
			return nil, err
		}
		found, err := e.byIDs(ctx, v, kind, ids)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			if one := found[id]; one != nil {
				if kind == "task" {
					one["overdue"] = one["due_date"] != nil && str(one["due_date"]) < today
					tasks = append(tasks, one)
				} else {
					events = append(events, one)
				}
			}
		}
	}
	// Merged by day: a task on the day of an event comes before it.
	day := func(one map[string]any) string {
		if one["kind"] == "task" {
			return cmp.Or(str(one["due_date"]), "9999")
		}
		at, _ := time.Parse(stamp, str(one["start_at"]))
		return at.In(zone).Format(time.DateOnly) + "~"
	}
	for len(tasks) > 0 || len(events) > 0 {
		if len(events) == 0 || len(tasks) > 0 && day(tasks[0]) <= day(events[0]) {
			out, tasks = append(out, tasks[0]), tasks[1:]
		} else {
			out, events = append(out, events[0]), events[1:]
		}
	}
	return out, nil
}

// nextSQL is the statement for a record's open tasks, or its events to come: their ids, in order.
func (e *Engine) nextSQL(c *Catalog, v *Viewer, kind string, rec int64, own bool) (string, []any) {
	o := c.objects[kind]
	s := e.sel(c, v, o, false)
	s.restrict(&Query{})
	var order string
	if kind == "task" {
		order = s.column(s.root, o.byName["due_date"])
		s.where = append(s.where, s.column(s.root, o.byName["completed_at"])+" IS NULL")
		order = order + " IS NULL, " + order
	} else {
		order = s.column(s.root, o.byName["start_at"])
		s.where = append(s.where, s.column(s.root, o.byName["end_at"])+" >= :moment")
	}
	s.where = append(s.where, "r.id IN ("+aboutOf(kind, ":rec", own)+")")
	query, args := s.sql("r.id", " ORDER BY "+order+", r.id LIMIT 50")
	return query, append(args, sql.Named("rec", rec), sql.Named("moment", e.now()))
}

// Undo takes back a change to a field shown on a timeline: the field is set to what it was,
// unless it has since been changed again, which is refused as any change made over another is.
func (e *Engine) Undo(ctx context.Context, v *Viewer, object string, id, change int64) error {
	if _, err := e.get(ctx, v, object, id, []string{"id"}); err != nil {
		return err
	}
	c := e.Catalog()
	var field sql.NullInt64
	var old, now any
	err := e.db.QueryRowContext(ctx, `SELECT field_id, old_value, new_value FROM field_history WHERE id = ? AND record_id = ? AND event = 'changed'`, change, id).Scan(&field, &old, &now)
	if err == sql.ErrNoRows {
		return refuse(404, "There's no such change to take back.")
	} else if err != nil {
		return err
	}
	f := c.fields[field.Int64]
	if o := c.objects[object]; o == nil || f == nil || o.byName[f.Name] != f || e.Access.Field(v, f) == "hidden" {
		return refuse(404, "There's no such change to take back.")
	}
	return e.write(ctx, v, func(w *work) error {
		if err := w.update(object, id, map[string]any{f.Name: old}, map[string]any{f.Name: now}); err != nil {
			return err
		}
		return w.undone(change)
	})
}
