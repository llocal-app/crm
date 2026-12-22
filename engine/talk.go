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
	return fmt.Sprintf(`CASE WHEN EXISTS (SELECT 1 FROM conversation_link l WHERE l.conversation_id = %[1]s.id AND l.reason IN (%[4]s))
		THEN NOT EXISTS (%[2]s l.reason IN (%[4]s) AND (%[3]s) IS NOT 1)
		ELSE EXISTS (%[2]s l.reason IN (%[5]s) AND lr.deleted_at IS NULL AND (%[3]s) IS 1) END`, c, links, may, s.e.talk.placed(), inList(s.e.talk.Matched))
}

// own is the part of heard that is the item's: the viewer wrote it, or was on it.
func (s *sel) own(i string) string {
	if s.me() == 0 {
		return "0"
	}
	wrote := fmt.Sprintf(`%s.created_by = %d`, i, s.me())
	if s.e.talk.Present == nil {
		return wrote
	}
	return "(" + wrote + " OR " + s.e.talk.Present(i, s.me()) + ")"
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

// Note is something said here on records the writer may read, for colleagues.
type Note struct {
	Records    []int64 `json:"records"` // the records it is put on, the one it was written on first
	Subject    string  `json:"subject"`
	Body       string  `json:"body"`
	OccurredAt string  `json:"occurred_at"` // when it was; now unless said
	Mentions   []int64 `json:"mentions"`    // colleagues named with @, by their number
}

// manner is how something written here was said, where it was more than a note. with ties it to
// whoever else it was with, by link.
type manner struct {
	kind      string
	direction any
	duration  *int64
	outcome   string
	with      func(item int64, link func(record int64, reason string, via any) error) error
}

// WriteNote writes a note, with the colleagues it mentions, and answers its id.
func (e *Engine) WriteNote(ctx context.Context, v *Viewer, n Note) (item int64, err error) {
	mentioned, err := e.mentioned(ctx, n.Mentions)
	if err != nil {
		return 0, err
	}
	err = e.write(ctx, v, func(w *work) error {
		item, err = w.note(n, manner{kind: "note"}, mentioned)
		return err
	})
	return item, err
}

// mentioned are the people a note names. They are read before the writer's turn is taken: a read
// on the kit's connections while a transaction holds one waits behind every write queued for it.
func (e *Engine) mentioned(ctx context.Context, ids []int64) (map[int64]*Viewer, error) {
	out := map[int64]*Viewer{}
	for _, id := range ids {
		var err error
		if out[id], err = e.People(ctx, id); err != nil && err != sql.ErrNoRows {
			return nil, err
		}
	}
	return out, nil
}

func (w *work) note(n Note, how manner, mentioned map[int64]*Viewer) (int64, error) {
	n.Subject, n.Body = strings.TrimSpace(n.Subject), strings.TrimSpace(n.Body)
	switch {
	case w.v == nil || w.v.ID == 0:
		return 0, refuse(403, "Only someone signed in writes on a record.")
	case len(n.Records) == 0 || len(n.Records) > 20:
		return 0, refuse(400, "Put it on 1 to 20 records.")
	case how.kind == "note" && n.Body == "":
		return 0, &Error{Status: 400, Fields: []FieldError{{"body", "Write the note."}}}
	case len(n.Body) > 32<<10:
		return 0, &Error{Status: 400, Fields: []FieldError{{"body", "Keep it under 32 KB."}}}
	case len(n.Subject) > 255:
		return 0, &Error{Status: 400, Fields: []FieldError{{"subject", "Keep the subject under 255 characters."}}}
	case len(n.Mentions) > 20:
		return 0, refuse(400, "Name 20 people at most.")
	}
	at := w.now
	if n.OccurredAt != "" {
		t, err := time.Parse(time.RFC3339, n.OccurredAt)
		if err != nil {
			return 0, &Error{Status: 400, Fields: []FieldError{{"occurred_at", "When it happened is a time like 2026-12-05T15:04:05Z."}}}
		}
		at = t.UTC().Format(stamp)
	}
	placed := map[int64]*Object{}
	for _, id := range n.Records {
		o, err := w.readable(id)
		if err != nil {
			return 0, err
		}
		placed[id] = o
	}
	for _, id := range n.Mentions {
		if err := w.mentionable(id, mentioned[id], n.Records, placed); err != nil {
			return 0, err
		}
	}

	res, err := w.tx.ExecContext(w.ctx, `INSERT INTO conversation (kind, subject, item_count, last_item_at, created_at) VALUES (?, ?, 1, ?, ?)`, how.kind, n.Subject, at, w.now)
	if err != nil {
		return 0, err
	}
	conversation, _ := res.LastInsertId()
	// What is written here is for colleagues: only what is sent is the customer's.
	res, err = w.tx.ExecContext(w.ctx, `INSERT INTO item (conversation_id, kind, direction, is_public, occurred_at, duration_seconds, outcome, created_by, created_through, created_at, body)
		VALUES (?, ?, ?, 0, ?, ?, ?, ?, ?, ?, ?)`, conversation, how.kind, how.direction, at, how.duration, nullable(how.outcome), w.me(), w.through(), w.now, n.Body)
	if err != nil {
		return 0, err
	}
	item, _ := res.LastInsertId()
	w.heard = append(w.heard, item)
	if err := w.exec(`INSERT INTO item_search (rowid, body) VALUES (?, ?)`, item, strings.TrimSpace(n.Subject+" "+n.Body)); err != nil {
		return 0, err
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
	for _, id := range n.Records {
		if err := link(id, "put", nil); err != nil {
			return 0, err
		}
	}
	for _, id := range n.Records {
		row, err := w.row(placed[id], id, "")
		if err != nil {
			return 0, err
		}
		if err := w.above(placed[id], id, row, link); err != nil {
			return 0, err
		}
	}
	if how.with != nil {
		if err := how.with(item, link); err != nil {
			return 0, err
		}
	}
	if err := w.exec(fmt.Sprintf(`UPDATE record SET last_activity_at = ? WHERE id IN (%s) AND (last_activity_at IS NULL OR last_activity_at < ?)`, ints(linked)), at, at); err != nil {
		return 0, err
	}
	once := fmt.Sprint("item:", item)
	for _, id := range n.Mentions {
		if err := w.exec(`INSERT INTO item_mention (item_id, user_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, item, id); err != nil {
			return 0, err
		}
		if err := w.notify(id, "mentioned", n.Records[0], once); err != nil {
			return 0, err
		}
	}
	// Who follows a record it is put on is told of it, once, unless a mention told them.
	if err := w.toFollowers(n.Records, "followed", once); err != nil {
		return 0, err
	}
	w.events = append(w.events, Event{"activity", item})
	return item, nil
}

// above links to the record above one what is said on it.
func (w *work) above(o *Object, id int64, row map[string]any, link func(record int64, reason string, via any) error) error {
	t := &w.e.talk
	if t.Above == nil {
		return nil
	}
	if over := t.Above(o, row); over != 0 {
		return link(over, t.Through, id)
	}
	return nil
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

// ChangeActivity changes the words of what its writer wrote here, or for an Admin anyone's.
func (e *Engine) ChangeActivity(ctx context.Context, v *Viewer, id int64, subject, body *string) error {
	return e.write(ctx, v, func(w *work) error {
		kind, conversation, err := w.authored(id, true)
		if err != nil {
			return err
		}
		if written := w.e.talk.Written; !slices.Contains(written, kind) {
			theirs := make([]string, len(written))
			for i, k := range written {
				theirs[i] = "a " + k + "'s"
			}
			return refuse(400, "Only %s words are changed after they are written.", either(theirs))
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

// DeleteActivity moves what was written here to the Recycle Bin, for its writer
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
		return w.exec(`DELETE FROM conversation WHERE id = ? AND NOT EXISTS (SELECT 1 FROM item WHERE conversation_id = ?1) AND `+w.e.talk.loose(), conversation)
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
