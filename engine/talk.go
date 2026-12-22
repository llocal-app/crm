package engine

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
	"time"
)

// heard is the condition that the viewer may read item i of conversation c: the rule for
// talk in docs/SCHEMA.md. A private thread is its person's alone; a person reads what they wrote
// or were on; a thread placed on records is read by whoever may read every one of them, a
// binned one included; one only matched is read by whoever may read a record it is matched
// to that is not in the bin, a domain's link counting for nothing.
func (s *sel) heard(c, i string) string {
	if s.free {
		return "1"
	}
	return fmt.Sprintf("CASE WHEN %[1]s.private_user_id IS NOT NULL THEN %[1]s.private_user_id = %[2]d WHEN (%[3]s) IS 1 THEN 1 ELSE %[4]s END",
		c, s.v.self(), s.thread(c), s.own(i))
}

func (s *sel) me() int64 {
	if s.v == nil {
		return 0
	}
	return s.v.ID
}

// thread is the part of heard that is the same for every item of a conversation that is not
// private: whether the records it is on let the viewer read it.
func (s *sel) thread(c string) string {
	may := s.whichever("lr")
	switch {
	case s.me() == 0 || may == "0":
		return "0"
	case may == "1":
		return "1"
	}
	links := fmt.Sprintf("SELECT 1 FROM conversation_link l JOIN record lr ON lr.id = l.record_id WHERE l.conversation_id = %s.id AND ", c)
	return fmt.Sprintf(`CASE WHEN EXISTS (SELECT 1 FROM conversation_link l WHERE l.conversation_id = %[1]s.id AND l.reason IN ('put', 'case', 'source'))
		THEN NOT EXISTS (%[2]s l.reason IN ('put', 'case', 'source') AND (%[3]s) IS NOT 1)
		ELSE EXISTS (%[2]s l.reason IN ('participant', 'account', 'opportunity') AND lr.deleted_at IS NULL AND (%[3]s) IS 1) END`, c, links, may)
}

// own is the part of heard that is the item's: the viewer wrote it, or was on it.
func (s *sel) own(i string) string {
	if s.me() == 0 {
		return "0"
	}
	return fmt.Sprintf(`(%[1]s.created_by = %[2]d OR EXISTS (SELECT 1 FROM participant p JOIN endpoint pe ON pe.id = p.endpoint_id WHERE p.item_id = %[1]s.id AND pe.user_id = %[2]d))`, i, s.me())
}

// whichever is the condition that the viewer may read the record whose registry row is
// aliased rec, whatever its object: "1" for every record, "0" for none. Each object's own test
// is asked only of that object's records, so a test of a record that belongs to another is
// never worked out for the whole file.
func (s *sel) whichever(rec string) string {
	var open []int64
	var some []string
	for _, x := range s.c.family(s.c.objects["record"]) {
		switch t := s.test(x, rec, false); t {
		case "":
			open = append(open, x.ID)
		case "0":
		default:
			some = append(some, fmt.Sprintf("WHEN %s.object_id = %d THEN coalesce(%s, 0)", rec, x.ID, t))
		}
	}
	if len(some) == 0 && len(open) == len(s.c.family(s.c.objects["record"])) {
		return "1"
	}
	if len(some) == 0 && len(open) == 0 {
		return "0"
	}
	return fmt.Sprintf("CASE WHEN %s.object_id IN (%s) THEN 1 %s ELSE 0 END", rec, ints(append([]int64{0}, open...)), strings.Join(some, " "))
}

// hears says the viewer may read an item.
func (e *Engine) hears(ctx context.Context, v *Viewer, item int64) bool {
	var one int
	return e.db.QueryRowContext(ctx, e.hearsSQL(e.Catalog(), v), item).Scan(&one) == nil
}

func (e *Engine) hearsSQL(c *Catalog, v *Viewer) string {
	s := e.sel(c, v, c.objects["record"], false)
	return fmt.Sprintf(`SELECT 1 FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.id = ? AND (%s) IS 1`, s.heard("c", "i"))
}

// Activity is something said or done, written here: a note, a logged call or a meeting.
// Mail, a case's replies and chat arrive through their channels, not this way.
type Activity struct {
	Kind       string  `json:"kind"`    // note, call or meeting
	Records    []int64 `json:"records"` // the records it is put on, the one it was written on first
	Who        []int64 `json:"who"`     // the leads and contacts it was with
	Subject    string  `json:"subject"`
	Body       string  `json:"body"`
	OccurredAt string  `json:"occurred_at"` // when it happened; now unless said
	Direction  string  `json:"direction"`   // a call: out (the default) or in
	Duration   *int64  `json:"duration_seconds"`
	Outcome    string  `json:"outcome"`  // a call: Reached, No answer, Left a message, or any words
	Mentions   []int64 `json:"mentions"` // colleagues named with @, by their number
	// Task is a follow-up task made in the same act, as create_record takes its values; it is
	// about the first record and the first person unless it says otherwise.
	Task map[string]any `json:"task"`
}

// Logged is what LogActivity made.
type Logged struct {
	Item int64 `json:"id"`
	Task int64 `json:"task_id,omitempty"`
}

// LogActivity writes a note, a logged call or a meeting on records the viewer may read, with
// the people it was with, the colleagues it mentions and a follow-up task, in one act.
func (e *Engine) LogActivity(ctx context.Context, v *Viewer, a Activity) (got Logged, err error) {
	// Who a mention names is read before the writer's turn is taken: a read on the kit's
	// connections while a transaction holds one waits behind every write queued for the turn.
	mentioned := map[int64]*Viewer{}
	for _, id := range a.Mentions {
		if mentioned[id], err = e.People(ctx, id); err != nil && err != sql.ErrNoRows {
			return got, err
		}
	}
	err = e.write(ctx, v, func(w *work) error {
		got, err = w.logActivity(a, mentioned)
		return err
	})
	return got, err
}

func (w *work) logActivity(a Activity, mentioned map[int64]*Viewer) (Logged, error) {
	var got Logged
	a.Subject, a.Body, a.Outcome = strings.TrimSpace(a.Subject), strings.TrimSpace(a.Body), strings.TrimSpace(a.Outcome)
	switch {
	case w.v == nil || w.v.ID == 0:
		return got, refuse(403, "Only someone signed in writes on a record.")
	case !slices.Contains([]string{"note", "call", "meeting"}, a.Kind):
		return got, refuse(400, "Log a note, a call or a meeting. Mail, case replies and chat arrive through their own channels.")
	case len(a.Records) == 0 || len(a.Records) > 20:
		return got, refuse(400, "Put it on 1 to 20 records.")
	case a.Kind == "note" && a.Body == "":
		return got, &Error{Status: 400, Fields: []FieldError{{"body", "Write the note."}}}
	case len(a.Body) > 32<<10:
		return got, &Error{Status: 400, Fields: []FieldError{{"body", "Keep it under 32 KB."}}}
	case len(a.Subject) > 255:
		return got, &Error{Status: 400, Fields: []FieldError{{"subject", "Keep the subject under 255 characters."}}}
	case a.Kind != "call" && (a.Direction != "" || a.Outcome != ""):
		return got, refuse(400, "Only a call has a direction and an outcome.")
	case a.Kind == "note" && (a.Duration != nil || len(a.Who) > 0):
		return got, refuse(400, "A note has no length and no people on it: mention colleagues, or log a call or a meeting.")
	case a.Duration != nil && (*a.Duration < 0 || *a.Duration > 86400):
		return got, &Error{Status: 400, Fields: []FieldError{{"duration_seconds", "A length is 0 to 86,400 seconds."}}}
	case len(a.Who) > 20 || len(a.Mentions) > 20:
		return got, refuse(400, "Name 20 people at most.")
	}
	at := w.now
	if a.OccurredAt != "" {
		t, err := time.Parse(time.RFC3339, a.OccurredAt)
		if err != nil {
			return got, &Error{Status: 400, Fields: []FieldError{{"occurred_at", "When it happened is a time like 2026-12-05T15:04:05Z."}}}
		}
		at = t.UTC().Format(stamp)
	}
	var direction any
	if a.Kind == "call" {
		direction = cmp.Or(a.Direction, "out")
		if direction != "out" && direction != "in" {
			return got, &Error{Status: 400, Fields: []FieldError{{"direction", "A call is in or out."}}}
		}
	}
	placed := map[int64]*Object{}
	for _, id := range a.Records {
		o, err := w.readable(id)
		if err != nil {
			return got, err
		}
		placed[id] = o
	}
	people := map[int64]map[string]any{}
	for _, id := range a.Who {
		o, err := w.readable(id)
		if err != nil {
			return got, err
		}
		if o.Table != "person" {
			return got, &Error{Status: 400, Fields: []FieldError{{"who", "Who it was with are leads and contacts."}}}
		}
		if people[id], err = w.row(o, id, ""); err != nil {
			return got, err
		}
	}
	for _, id := range a.Mentions {
		if err := w.mentionable(id, mentioned[id], a.Records, placed); err != nil {
			return got, err
		}
	}

	res, err := w.tx.ExecContext(w.ctx, `INSERT INTO conversation (kind, subject, item_count, last_item_at, created_at) VALUES (?, ?, 1, ?, ?)`, a.Kind, a.Subject, at, w.now)
	if err != nil {
		return got, err
	}
	conversation, _ := res.LastInsertId()
	// What is logged here is for colleagues: only a reply sent as mail is the customer's.
	res, err = w.tx.ExecContext(w.ctx, `INSERT INTO item (conversation_id, kind, direction, is_public, occurred_at, duration_seconds, outcome, created_by, created_through, created_at, body)
		VALUES (?, ?, ?, 0, ?, ?, ?, ?, ?, ?, ?)`, conversation, a.Kind, direction, at, a.Duration, nullable(a.Outcome), w.me(), w.through(), w.now, a.Body)
	if err != nil {
		return got, err
	}
	got.Item, _ = res.LastInsertId()
	w.heard = append(w.heard, got.Item)
	if err := w.exec(`INSERT INTO item_search (rowid, body) VALUES (?, ?)`, got.Item, strings.TrimSpace(a.Subject+" "+a.Body)); err != nil {
		return got, err
	}
	linked := []int64{}
	link := func(record int64, reason string, via any) error {
		res, err := w.tx.ExecContext(w.ctx, `INSERT INTO conversation_link (conversation_id, record_id, reason, via_record_id, created_at, created_by) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT DO NOTHING`, conversation, record, reason, via, w.now, w.me())
		if n, _ := res.RowsAffected(); err == nil && n == 1 {
			linked = append(linked, record)
		}
		return err
	}
	// The account of what it is on, or of whom it was with, has it too: an account's page is
	// the timeline of its people and its deals.
	accountOf := func(o *Object, id int64, row map[string]any) error {
		f := o.byName["account_id"]
		if f == nil || f.lookup == nil || f.lookup.Name != "account" {
			return nil
		}
		if row == nil {
			var err error
			if row, err = w.row(o, id, ""); err != nil {
				return err
			}
		}
		if account, ok := row["account_id"].(int64); ok {
			return link(account, "account", id)
		}
		return nil
	}
	for _, id := range a.Records {
		if err := link(id, "put", nil); err != nil {
			return got, err
		}
	}
	for _, id := range a.Records {
		if err := accountOf(placed[id], id, nil); err != nil {
			return got, err
		}
	}
	role := map[string]string{"call": "to", "meeting": "attendee"}[a.Kind]
	if direction == "in" {
		role = "from"
	}
	for _, id := range a.Who {
		if endpoint, err := w.endpoint(id, people[id]); err != nil {
			return got, err
		} else if endpoint != 0 {
			if err := w.exec(`INSERT INTO participant (item_id, endpoint_id, role) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, got.Item, endpoint, role); err != nil {
				return got, err
			}
		}
		if err := link(id, "participant", nil); err != nil {
			return got, err
		}
		o, _ := w.kind(id)
		if err := accountOf(o, id, people[id]); err != nil {
			return got, err
		}
	}
	if err := w.exec(fmt.Sprintf(`UPDATE record SET last_activity_at = ? WHERE id IN (%s) AND (last_activity_at IS NULL OR last_activity_at < ?)`, ints(linked)), at, at); err != nil {
		return got, err
	}
	once := fmt.Sprint("item:", got.Item)
	for _, id := range a.Mentions {
		if err := w.exec(`INSERT INTO item_mention (item_id, user_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, got.Item, id); err != nil {
			return got, err
		}
		if err := w.notify(id, "mentioned", a.Records[0], once); err != nil {
			return got, err
		}
	}
	// Who follows a record it is put on is told of it, once, unless a mention told them.
	if err := w.toFollowers(a.Records, "followed", once); err != nil {
		return got, err
	}
	if a.Task != nil {
		values := map[string]any{"what_id": a.Records[0]}
		if len(a.Who) > 0 {
			values["who_id"] = a.Who[0]
		}
		for k, v := range a.Task {
			values[k] = v
		}
		if got.Task, err = w.create("task", values); err != nil {
			return got, err
		}
	}
	w.events = append(w.events, Event{"activity", got.Item})
	return got, nil
}

// readable is the object of a record the viewer may read, and not in the bin; a sentence
// that names nothing otherwise.
func (w *work) readable(id int64) (*Object, error) {
	o, err := w.kind(id)
	if err != nil || o == nil || !o.stored() {
		return nil, cmpErr(ignore(err, sql.ErrNoRows), refuse(404, "There's no such record, or it isn't yours to see."))
	}
	row, err := w.row(o, id, "read")
	if err != nil || row == nil || row["_deleted_at"] != nil {
		return nil, cmpErr(err, refuse(404, "There's no such record, or it isn't yours to see."))
	}
	return o, nil
}

// mentionable is a colleague who may read every record a note is put on.
func (w *work) mentionable(id int64, them *Viewer, records []int64, placed map[int64]*Object) error {
	var name string
	if err := w.tx.QueryRowContext(w.ctx, `SELECT name FROM _user WHERE id = ? AND gone_at IS NULL`, id).Scan(&name); err != nil {
		return cmpErr(ignore(err, sql.ErrNoRows), &Error{Status: 400, Fields: []FieldError{{"mentions", "Mention someone who may open the CRM."}}})
	}
	as := *w
	as.v = them
	for _, record := range records {
		if row, err := as.row(placed[record], record, "read"); err != nil {
			return err
		} else if row == nil {
			return &Error{Status: 400, Fields: []FieldError{{"mentions", name + " can't see this record, so they can't be mentioned."}}}
		}
	}
	return nil
}

// endpoint is the address a person is reached at, made if it is new: their email, or their
// phone. 0 when they have neither.
func (w *work) endpoint(person int64, row map[string]any) (int64, error) {
	kind, address := "email", strings.ToLower(str(row["email"]))
	if address == "" {
		kind, address = "phone", dialable(cmp.Or(str(row["phone"]), str(row["mobile"])))
	}
	if strings.Trim(address, "+") == "" {
		return 0, nil
	}
	var id int64
	err := w.tx.QueryRowContext(w.ctx, `INSERT INTO endpoint (kind, address, name, person_id, created_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (kind, address) DO UPDATE SET person_id = CASE WHEN endpoint.user_id IS NULL THEN coalesce(endpoint.person_id, excluded.person_id) END RETURNING id`,
		kind, address, str(row["_name"]), person, w.now).Scan(&id)
	return id, err
}

// dialable is a number as an endpoint keeps it: its digits, after a leading +.
func dialable(s string) string {
	out := ""
	for _, r := range s {
		if r >= '0' && r <= '9' || r == '+' && out == "" {
			out += string(r)
		}
	}
	return out
}

// ChangeActivity changes the words of a note, call or meeting its writer wrote here, or for an
// Admin anyone's.
func (e *Engine) ChangeActivity(ctx context.Context, v *Viewer, id int64, subject, body *string) error {
	return e.write(ctx, v, func(w *work) error {
		kind, conversation, err := w.authored(id, true)
		if err != nil {
			return err
		}
		if !slices.Contains([]string{"note", "call", "meeting"}, kind) {
			return refuse(400, "Only a note's, a call's or a meeting's words are changed after they are written.")
		}
		if body != nil {
			if kind == "note" && strings.TrimSpace(*body) == "" || len(*body) > 32<<10 {
				return &Error{Status: 400, Fields: []FieldError{{"body", "A note has words, under 32 KB."}}}
			}
			if err := w.exec(`UPDATE item SET body = ?, updated_at = ? WHERE id = ?`, strings.TrimSpace(*body), w.now, id); err != nil {
				return err
			}
		}
		if subject != nil {
			if err := w.exec(`UPDATE conversation SET subject = ? WHERE id = ?`, strings.TrimSpace(*subject), conversation); err != nil {
				return err
			}
		}
		if err := w.exec(`INSERT OR REPLACE INTO item_search (rowid, body) SELECT i.id, trim(c.subject || ' ' || i.body) FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.id = ?`, id); err != nil {
			return err
		}
		w.events = append(w.events, Event{"activity", id})
		return nil
	})
}

// DeleteActivity moves a note, call or meeting written here to the Recycle Bin, for its writer
// or an Admin, and its thread with it once nothing else is in it.
func (e *Engine) DeleteActivity(ctx context.Context, v *Viewer, id int64) error {
	return e.write(ctx, v, func(w *work) error {
		_, conversation, err := w.authored(id, true)
		if err != nil {
			return err
		}
		var others int
		if err := w.tx.QueryRowContext(w.ctx, `SELECT count(*) FROM item WHERE conversation_id = ? AND id <> ?`, conversation, id).Scan(&others); err != nil {
			return err
		}
		if err := w.binItem(id, conversation, others == 0); err != nil {
			return err
		}
		// What it told the bell goes with it: nobody is sent to words that are gone.
		told, err := w.tx.QueryContext(w.ctx, `DELETE FROM notification WHERE once = ? AND record_id IN (SELECT record_id FROM conversation_link WHERE conversation_id = ?) RETURNING user_id`, fmt.Sprint("item:", id), conversation)
		if err != nil {
			return err
		}
		for told.Next() {
			var user int64
			if err := told.Scan(&user); err != nil {
				told.Close()
				return err
			}
			w.events = append(w.events, Event{"notification", user})
		}
		if err := cmp.Or(told.Err(), told.Close()); err != nil {
			return err
		}
		w.events = append(w.events, Event{"activity", id})
		if err := w.exec(`DELETE FROM item WHERE id = ?`, id); err != nil {
			return err
		}
		return w.exec(`DELETE FROM conversation WHERE id = ? AND kind <> 'case' AND NOT EXISTS (SELECT 1 FROM item WHERE conversation_id = ?1)`, conversation)
	})
}

// authored finds an item written here that the viewer wrote, or with admin, that an Admin
// may remove.
func (w *work) authored(id int64, admin bool) (string, int64, error) {
	var kind string
	var conversation int64
	var by any
	c := w.c
	s := w.e.sel(c, w.v, c.objects["record"], false)
	err := w.tx.QueryRowContext(w.ctx, fmt.Sprintf(`SELECT i.kind, i.conversation_id, i.created_by FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.id = ? AND (%s) IS 1`,
		s.heard("c", "i")), id).Scan(&kind, &conversation, &by)
	switch {
	case err == sql.ErrNoRows:
		return "", 0, refuse(404, "There's no such activity, or it isn't yours to see.")
	case err != nil:
		return "", 0, err
	case by == nil || by != w.me() && !(admin && w.v.Admin):
		return "", 0, refuse(403, "Only whoever wrote it changes or removes it.")
	}
	return kind, conversation, nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// refKey is what an item is found by from its source's own id.
func refKey(ref string) int64 {
	sum := sha256.Sum256([]byte(ref))
	return int64(binary.BigEndian.Uint64(sum[:8]))
}
