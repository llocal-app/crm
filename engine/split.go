package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/i18n"
)

// Splitting a case: a second problem a customer raises on an open case becomes a case of its
// own, for the same customer and account, owned and timed on its own. The messages of theirs
// it takes move to the new case with their files and keep their place on the case they left
// as a line saying where they went; the case's first message is copied, never taken, so the
// case still reads from its start. A split mails nobody.

// Split is what a split takes: the customer's messages, and the new case's fields as the new
// case form gives them. Left out, its subject is the first message's, its priority and team
// the case's, and nobody on the team has it yet.
type Split struct {
	Items  []int64        `json:"item_ids"`
	Values map[string]any `json:"values"`
}

// CaseRef is a case by its id and number: the one a split made, and where a message went.
type CaseRef struct {
	ID     int64  `json:"id"`
	Number string `json:"number"`
}

// splitting carries, to the step that makes the case a split makes, what it has of the case it
// came from; the first case made in the act is that one, and nothing a flow makes in it.
type splitting struct{}

type splitFrom struct {
	same map[string]any
	made bool
}

// cameAt is when a message came in, by the CRM's clock where it kept one: what a clock counts from.
const cameAt = "coalesce(created_at, occurred_at)"

// SplitCase makes a new case of some of the customer's messages on a case the viewer may change,
// for someone who may make cases, and answers it.
func (e *Engine) SplitCase(ctx context.Context, v *base.Viewer, id int64, s Split) (*CaseRef, error) {
	slices.Sort(s.Items)
	if s.Items = slices.Compact(s.Items); len(s.Items) == 0 || len(s.Items) > 100 {
		return nil, base.RefusingOn("item_ids", i18n.T("case.split_pick", "Pick the customer’s messages the new case takes, 100 at most."))
	}
	made := &CaseRef{}
	err := e.write(ctx, v, func(w *work) error {
		w.Join()
		if _, _, err := w.Mine("case", id); err != nil {
			return err
		}
		k, err := e.kase(w.Ctx, w.Tx, id)
		if err != nil {
			return err
		}
		if k.merged.Valid {
			return base.Refusing(409, i18n.T("case.split_merged", "This case was merged into another: split it there."))
		}
		type message struct {
			id                  int64
			came, body, subject string
		}
		var taken []message
		if err := base.Each(w.Ctx, w.Tx, fmt.Sprintf(`SELECT id, %s, body, coalesce(subject, '') FROM item WHERE conversation_id = ? AND direction = 'in' AND is_public = 1 AND id IN (%s)
			ORDER BY occurred_at, id`, cameAt, base.Ints(s.Items)), []any{k.conversation}, func(rows *sql.Rows) error {
			var m message
			err := rows.Scan(&m.id, &m.came, &m.body, &m.subject)
			taken = append(taken, m)
			return err
		}); err != nil {
			return err
		}
		if len(taken) != len(s.Items) {
			return base.RefusingOn("item_ids", i18n.T("case.split_theirs", "A split takes only the customer’s own messages on this case."))
		}
		opening, err := w.opening(k.conversation)
		if err != nil {
			return err
		}
		// What the new case has of this one is the engine's to copy, whatever of it the viewer's role sees.
		var contact, account, origin, email, name, priority, team any
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT s.contact_id, s.account_id, s.origin, s.supplied_email, s.supplied_name, s.priority, r.owner_team_id
			FROM support_case s JOIN record r ON r.id = s.id WHERE s.id = ?`, id).Scan(&contact, &account, &origin, &email, &name, &priority, &team); err != nil {
			return err
		}
		lead, since, last := taken[0], taken[0].came, taken[0].came
		for _, m := range taken {
			since, last = min(since, m.came), max(last, m.came)
		}
		values := maps.Clone(s.Values)
		if values == nil {
			values = map[string]any{}
		}
		same := map[string]any{"split_from_id": id, "contact_id": contact, "account_id": account, "origin": origin, "supplied_email": email, "supplied_name": name, "description": lead.body}
		if strings.TrimSpace(base.Str(values["subject"])) == "" {
			delete(values, "subject")
			same["subject"] = subjectOf(lead.subject, lead.body, k.subject)
		}
		if _, given := values["priority"]; !given {
			same["priority"] = priority
		}
		if _, given := values["owner_team_id"]; !given {
			values["owner_team_id"] = team
		}
		if _, given := values["owner_id"]; !given && values["owner_team_id"] != nil {
			values["owner_id"] = nil
		}
		w.Ctx = context.WithValue(w.Ctx, splitting{}, &splitFrom{same: same})
		if made.ID, err = w.Create("case", values); err != nil {
			return err
		}
		to, err := e.kase(w.Ctx, w.Tx, made.ID)
		if err != nil {
			return err
		}
		made.Number = to.number
		var moved []int64
		for _, m := range taken {
			if m.id != opening {
				moved = append(moved, m.id)
				continue
			}
			copied, err := w.copyMessage(m.id, to.conversation, made.ID)
			if err != nil {
				return err
			}
			if err := w.Exec(`INSERT INTO split_item (item_id, case_id, to_case_id, is_copy) VALUES (?, ?, ?, 1)`, copied, id, made.ID); err != nil {
				return err
			}
		}
		if len(moved) > 0 {
			in := base.Ints(moved)
			if err := w.Exec(fmt.Sprintf(`UPDATE item SET conversation_id = ? WHERE id IN (%s)`, in), to.conversation); err != nil {
				return err
			}
			if err := w.Exec(fmt.Sprintf(`UPDATE file SET record_id = ? WHERE item_id IN (%s)`, in), made.ID); err != nil {
				return err
			}
			if err := w.Exec(fmt.Sprintf(`INSERT INTO split_item (item_id, case_id, to_case_id) SELECT id, ?, ? FROM item WHERE id IN (%s)`, in), id, made.ID); err != nil {
				return err
			}
		}
		if err := w.recount(k.conversation, to.conversation); err != nil {
			return err
		}
		if contact != nil {
			if err := w.Exec(`INSERT INTO conversation_link (conversation_id, record_id, reason, created_at) VALUES (?, ?, 'participant', ?) ON CONFLICT DO NOTHING`, to.conversation, contact, w.Now); err != nil {
				return err
			}
		}
		if err := w.Exec(`UPDATE support_case SET mailbox_id = ?, customer_replied_at = ? WHERE id = ?`, k.mailbox, last, made.ID); err != nil {
			return err
		}
		if err := w.Exec(`UPDATE record SET last_activity_at = ? WHERE id = ?`, last, made.ID); err != nil {
			return err
		}
		if err := w.Exec(`INSERT INTO field_history (record_id, event, old_value, new_value, changed_at, changed_by, through) VALUES (?1, 'split', NULL, ?2, ?5, ?6, ?7), (?3, 'split', ?4, NULL, ?5, ?6, ?7)`,
			id, fmt.Sprint(made.ID, " ", to.number), made.ID, fmt.Sprint(id, " ", k.number), w.Now, w.Me(), w.Through()); err != nil {
			return err
		}
		if err := w.countFrom(made.ID, since); err != nil {
			return err
		}
		if err := w.rewait(id, k.conversation, opening); err != nil {
			return err
		}
		w.Events = append(w.Events, base.Event{Object: "case", ID: id}, base.Event{Object: "case", ID: made.ID})
		return nil
	})
	return made, err
}

// UndoSplit takes a split back while nothing but what it brought is on the case it made: each
// message goes back where it stood, and the case it made is removed outright, with its line in
// the other's history. Answers the case it was split from.
func (e *Engine) UndoSplit(ctx context.Context, v *base.Viewer, id int64) (int64, error) {
	var from int64
	err := e.write(ctx, v, func(w *work) error {
		w.Join()
		o, _, err := w.Mine("case", id)
		if err != nil {
			return err
		}
		var source sql.NullInt64
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT split_from_id FROM support_case WHERE id = ?`, id).Scan(&source); err != nil {
			return err
		}
		if from = source.Int64; !source.Valid {
			return base.Refusing(400, i18n.T("case.split_none", "This case wasn’t made by a split."))
		}
		if _, _, err := w.Mine("case", from); err != nil {
			return err
		}
		k, err := e.kase(w.Ctx, w.Tx, from)
		if err != nil {
			return err
		}
		made, err := e.kase(w.Ctx, w.Tx, id)
		if err != nil {
			return err
		}
		var since int
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT (SELECT count(*) FROM item WHERE conversation_id = ?1 AND id NOT IN (SELECT item_id FROM split_item WHERE to_case_id = ?2))
			+ (SELECT count(*) FROM split_item WHERE case_id = ?2) + (SELECT count(*) FROM support_case WHERE merged_into_id = ?2 OR id = ?2 AND merged_into_id IS NOT NULL)`,
			made.conversation, id).Scan(&since); err != nil {
			return err
		}
		if since > 0 {
			return base.Refusing(409, i18n.T("case.split_written", "{number} has been written on since the split, so it stays. Merge it back instead.", "number", "#"+strings.TrimLeft(made.number, "0")))
		}
		moved, err := w.IDs(`SELECT item_id FROM split_item WHERE to_case_id = ? AND is_copy = 0`, id)
		if err != nil {
			return err
		}
		if len(moved) > 0 {
			in := base.Ints(moved)
			if err := w.Exec(fmt.Sprintf(`UPDATE item SET conversation_id = ? WHERE id IN (%s)`, in), k.conversation); err != nil {
				return err
			}
			if err := w.Exec(fmt.Sprintf(`UPDATE file SET record_id = ? WHERE item_id IN (%s)`, in), from); err != nil {
				return err
			}
		}
		if err := w.Exec(`DELETE FROM field_history WHERE record_id = ? AND event = 'split' AND new_value = ?`, from, fmt.Sprint(id, " ", made.number)); err != nil {
			return err
		}
		// A custom lookup is no foreign key: the engine empties it, as the key would have.
		for _, p := range w.C.Pointing(o) {
			if p.Field.Custom {
				if err := w.Exec(fmt.Sprintf(`UPDATE %s SET %s = NULL WHERE %[2]s = ?`, base.Ident(p.Field.Object.Table), base.Ident(p.Field.Column)), id); err != nil {
					return err
				}
			}
		}
		if err := w.Exec(`DELETE FROM record WHERE id = ?`, id); err != nil {
			return err
		}
		if err := w.Exec(`DELETE FROM conversation WHERE id = ?`, made.conversation); err != nil {
			return err
		}
		if err := w.recount(k.conversation); err != nil {
			return err
		}
		opening, err := w.opening(k.conversation)
		if err != nil {
			return err
		}
		if err := w.rewait(from, k.conversation, opening); err != nil {
			return err
		}
		w.Events = append(w.Events, base.Event{Object: "case", ID: from}, base.Event{Object: "case", ID: id})
		return nil
	})
	return from, err
}

// movedLines are the lines a page of a case's conversation shows where a split took one of its
// customer's messages to another case, in the message's place: those from the page's earliest
// item (none before it while it is the first page) to the one it ends before. A message brought
// back, by a merge, is shown and not its line.
func (e *Engine) movedLines(ctx context.Context, v *base.Viewer, id, from, before int64, shown map[int64]*Said) ([]Said, error) {
	out := []Said{}
	if err := base.Each(ctx, e.DB(), `SELECT m.item_id, i.occurred_at, m.case_id, m.to_case_id FROM split_item m JOIN item i ON i.id = m.item_id
		WHERE m.case_id IN (SELECT s.id FROM conversation_link l JOIN support_case s ON s.conversation_id = l.conversation_id WHERE l.record_id = ? AND l.reason = 'case')
		  AND m.is_copy = 0 AND m.item_id >= ? AND m.item_id < ? ORDER BY m.item_id`, []any{id, from, before}, func(rows *sql.Rows) error {
		s := Said{Kind: "moved", Via: "split", To: []string{}, Cc: []string{}, Files: []base.FileInfo{}, Mentions: json.RawMessage("[]"), Moved: &CaseRef{}}
		if err := rows.Scan(&s.ID, &s.At, &s.Case, &s.Moved.ID); err != nil || shown[s.ID] != nil {
			return err
		}
		out = append(out, s)
		return nil
	}); err != nil {
		return nil, err
	}
	for _, s := range out {
		got, err := e.Get(ctx, v, "case", s.Moved.ID, []string{"number"})
		var refused *base.Error
		switch {
		case err == nil:
			s.Moved.Number = base.Str(got["number"])
		case errors.As(err, &refused):
			s.Moved.ID = 0
		default:
			return nil, err
		}
	}
	return out, nil
}

// subjectOf is a new case's subject from the message it starts with: the message's own subject
// where it has one other than its case's, else its first words.
func subjectOf(subject, body, kase string) string {
	if s := strings.TrimSpace(marker.ReplaceAllString(replied.ReplaceAllString(subject, ""), "")); s != "" && !strings.EqualFold(s, kase) {
		return base.Cut(s, 255)
	}
	return cmp.Or(wholeWords(firstWords(body), 80), kase)
}

// opening is the message a case was opened by: its customer's first, where the case's
// description is that message's words or it has none. 0 for a case that began otherwise, as
// one taken by phone does, whose description is its start.
func (w *work) opening(conversation int64) (int64, error) {
	var id int64
	var body, description string
	err := w.Tx.QueryRowContext(w.Ctx, `SELECT i.id, i.body, coalesce(s.description, '') FROM item i JOIN support_case s ON s.conversation_id = i.conversation_id
		WHERE i.conversation_id = ? AND i.direction = 'in' ORDER BY i.occurred_at, i.id LIMIT 1`, conversation).Scan(&id, &body, &description)
	if d := strings.TrimSpace(description); err != nil || d != "" && d != strings.TrimSpace(body) {
		return 0, base.Ignore(err, sql.ErrNoRows)
	}
	return id, nil
}

// copyMessage copies a customer's message into another case's conversation, with whom it was
// from and to and its files: without its ref, so mail answering it still finds the one it answers.
func (w *work) copyMessage(item, conversation, kase int64) (int64, error) {
	var copied int64
	if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO item (conversation_id, kind, direction, is_public, occurred_at, subject, reply_to_ref, mailbox_id, has_attachments, created_by, created_through, created_at, body, attached)
		SELECT ?, kind, direction, is_public, occurred_at, subject, reply_to_ref, mailbox_id, has_attachments, created_by, created_through, created_at, body, attached FROM item WHERE id = ? RETURNING id`,
		conversation, item).Scan(&copied); err != nil {
		return 0, err
	}
	if err := w.Exec(`INSERT INTO participant (item_id, endpoint_id, role, seconds) SELECT ?, endpoint_id, role, seconds FROM participant WHERE item_id = ?`, copied, item); err != nil {
		return 0, err
	}
	if err := w.Exec(`INSERT INTO item_search (rowid, body) SELECT i.id, trim(coalesce(nullif(i.subject, ''), c.subject) || ' ' || i.body) FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.id = ?`, copied); err != nil {
		return 0, err
	}
	return copied, w.Exec(`INSERT INTO file (record_id, item_id, name, sha256, size, media_type, created_at, created_by, created_through)
		SELECT ?, ?, name, sha256, size, media_type, created_at, created_by, created_through FROM file WHERE item_id = ? ORDER BY id`, kase, copied, item)
}

// recount keeps each conversation's count and latest moment after items left it or came to it.
func (w *work) recount(conversations ...int64) error {
	return w.Exec(fmt.Sprintf(`UPDATE conversation SET item_count = (SELECT count(*) FROM item WHERE conversation_id = conversation.id),
		last_item_at = (SELECT max(occurred_at) FROM item WHERE conversation_id = conversation.id) WHERE id IN (%s)`, base.Ints(conversations)))
}

// countFrom sets a new case's promises back to a moment: what a split takes has waited since its
// customer wrote it.
func (w *work) countFrom(id int64, at string) error {
	type clock struct {
		id, target int64
		running    bool
		hours      sql.NullInt64
	}
	var all []clock
	if err := base.Each(w.Ctx, w.Tx, `SELECT t.id, t.target_minutes, t.running_since_at IS NOT NULL, p.business_hours_id FROM sla_timer t LEFT JOIN sla_policy p ON p.id = t.sla_policy_id
		WHERE t.case_id = ? AND t.met_at IS NULL`, []any{id}, func(rows *sql.Rows) error {
		var c clock
		err := rows.Scan(&c.id, &c.target, &c.running, &c.hours)
		all = append(all, c)
		return err
	}); err != nil {
		return err
	}
	for _, c := range all {
		k, err := base.OpenHoursOf(w.Ctx, w.Tx, c.hours)
		if err != nil {
			return err
		}
		var running, due any
		if c.running {
			running, due = at, k.Add(instant(at), time.Duration(c.target)*time.Minute).Format(base.Stamp)
		}
		if err := w.Exec(`UPDATE sla_timer SET started_at = ?, running_since_at = ?, due_at = ? WHERE id = ?`, at, running, due, c.id); err != nil {
			return err
		}
	}
	return w.e.soonest(w.Ctx, w.Tx, id)
}

// rewait works out what a case waits on from the customer's messages it holds now, after a split
// took some or its Undo brought them back: when they last wrote, and a next reply owed from the
// first of theirs after our last reply (in the order they were written here, which a moved
// message keeps), but for the one that opened the case, whose answer is the first reply. With
// none, it owes no next reply.
func (w *work) rewait(id, conversation, opening int64) error {
	var since sql.NullString
	var stage any
	var policy sql.NullInt64
	if err := w.Tx.QueryRowContext(w.Ctx, fmt.Sprintf(`SELECT (SELECT min(%s) FROM item WHERE conversation_id = ?1 AND direction = 'in' AND id <> ?2
		  AND id > coalesce((SELECT max(id) FROM item WHERE conversation_id = ?1 AND direction = 'out' AND is_public = 1 AND created_by IS NOT NULL), 0)),
		s.stage_id, s.sla_policy_id FROM support_case s WHERE s.id = ?3`, cameAt), conversation, opening, id).Scan(&since, &stage, &policy); err != nil {
		return err
	}
	p, err := w.e.policyByID(w.Ctx, w.Tx, w.C, policy)
	if err != nil {
		return err
	}
	var hours sql.NullInt64
	if p != nil {
		hours = p.hours
	}
	k, err := base.OpenHoursOf(w.Ctx, w.Tx, hours)
	if err != nil {
		return err
	}
	var timer, length int64
	var started string
	var running sql.NullString
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT id, target_minutes, started_at, running_since_at FROM sla_timer WHERE case_id = ? AND metric = 'next_reply' AND met_at IS NULL`, id).Scan(&timer, &length, &started, &running); err != nil && err != sql.ErrNoRows {
		return err
	}
	is := category(stageFor(w.C, stage))
	target, owed := p.target("next_reply")
	switch {
	case timer != 0 && !since.Valid:
		err = w.Exec(`DELETE FROM sla_timer WHERE id = ?`, timer)
	case timer != 0 && started == since.String:
	case timer != 0 && running.Valid:
		err = w.Exec(`UPDATE sla_timer SET started_at = ?1, running_since_at = ?1, used_minutes = 0, due_at = ?2 WHERE id = ?3`,
			since.String, k.Add(instant(since.String), time.Duration(length)*time.Minute).Format(base.Stamp), timer)
	case timer != 0:
		err = w.Exec(`UPDATE sla_timer SET started_at = ? WHERE id = ?`, since.String, timer)
	case since.Valid && owed && is != "solved" && is != "closed":
		err = w.e.startTimer(w.Ctx, w.Tx, k, id, p.id, "next_reply", target, instant(since.String), is == "pending" || is == "on_hold")
	}
	if err != nil {
		return err
	}
	if err := w.Exec(fmt.Sprintf(`UPDATE support_case SET customer_replied_at = (SELECT max(%s) FROM item WHERE conversation_id = ? AND direction = 'in') WHERE id = ?`, cameAt), conversation, id); err != nil {
		return err
	}
	return w.Exec(`UPDATE support_case SET sla_due_at = (SELECT min(due_at) FROM sla_timer WHERE case_id = ?1 AND met_at IS NULL),
		breached_at = (SELECT min(breached_at) FROM sla_timer WHERE case_id = ?1) WHERE id = ?1`, id)
}
