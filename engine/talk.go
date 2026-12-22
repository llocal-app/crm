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
func (s *Select) heard(c, i string) string {
	if s.free {
		return "1"
	}
	return fmt.Sprintf("CASE WHEN %[1]s.private_user_id IS NOT NULL THEN %[1]s.private_user_id = %[2]d WHEN (%[3]s) IS 1 THEN 1 ELSE %[4]s END",
		c, s.v.Self(), s.thread(c), s.own(i))
}

func (s *Select) me() int64 {
	if s.v == nil {
		return 0
	}
	return s.v.ID
}

// thread is the part of heard that is the same for every item of a conversation that is not
// private: whether the records it is on let the viewer read it.
func (s *Select) thread(c string) string {
	may := s.Whichever("lr")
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
func (s *Select) own(i string) string {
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
func (s *Select) Whichever(rec string) string {
	var open []int64
	var some []string
	for _, x := range s.c.family(s.c.ByName["record"]) {
		switch t := s.Test(x, rec, false); t {
		case "":
			open = append(open, x.ID)
		case "0":
		default:
			some = append(some, fmt.Sprintf("WHEN %s.object_id = %d THEN coalesce(%s, 0)", rec, x.ID, t))
		}
	}
	if len(some) == 0 && len(open) == len(s.c.family(s.c.ByName["record"])) {
		return "1"
	}
	if len(some) == 0 && len(open) == 0 {
		return "0"
	}
	return fmt.Sprintf("CASE WHEN %s.object_id IN (%s) THEN 1 %s ELSE 0 END", rec, Ints(append([]int64{0}, open...)), strings.Join(some, " "))
}

// hears says the viewer may read an item.
func (e *Engine) Hears(ctx context.Context, v *Viewer, item int64) bool {
	var one int
	return e.db.QueryRowContext(ctx, e.HearsSQL(e.Catalog(), v), item).Scan(&one) == nil
}

func (e *Engine) HearsSQL(c *Catalog, v *Viewer) string {
	s := e.Select(c, v, c.ByName["record"], false)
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
type Manner struct {
	Kind      string
	Direction any
	Duration  *int64
	Outcome   string
	With      func(item int64, link func(record int64, reason string, via any) error) error
}

// WriteNote writes a note, with the colleagues it mentions, and answers its id.
func (e *Engine) WriteNote(ctx context.Context, v *Viewer, n Note) (item int64, err error) {
	mentioned, err := e.Mentioned(ctx, n.Mentions)
	if err != nil {
		return 0, err
	}
	err = e.write(ctx, v, func(w *work) error {
		item, err = w.Note(n, Manner{Kind: "note"}, mentioned)
		return err
	})
	return item, err
}

// mentioned are the people a note names. They are read before the writer's turn is taken: a read
// on the kit's connections while a transaction holds one waits behind every write queued for it.
func (e *Engine) Mentioned(ctx context.Context, ids []int64) (map[int64]*Viewer, error) {
	out := map[int64]*Viewer{}
	for _, id := range ids {
		var err error
		if out[id], err = e.People(ctx, id); err != nil && err != sql.ErrNoRows {
			return nil, err
		}
	}
	return out, nil
}

func (w *work) Note(n Note, how Manner, mentioned map[int64]*Viewer) (int64, error) {
	n.Subject, n.Body = strings.TrimSpace(n.Subject), strings.TrimSpace(n.Body)
	switch {
	case w.V == nil || w.V.ID == 0:
		return 0, Refuse(403, "Only someone signed in writes on a record.")
	case len(n.Records) == 0 || len(n.Records) > 20:
		return 0, Refuse(400, "Put it on 1 to 20 records.")
	case how.Kind == "note" && n.Body == "":
		return 0, &Error{Status: 400, Fields: []FieldError{{"body", "Write the note."}}}
	case len(n.Body) > 32<<10:
		return 0, &Error{Status: 400, Fields: []FieldError{{"body", "Keep it under 32 KB."}}}
	case len(n.Subject) > 255:
		return 0, &Error{Status: 400, Fields: []FieldError{{"subject", "Keep the subject under 255 characters."}}}
	case len(n.Mentions) > 20:
		return 0, Refuse(400, "Name 20 people at most.")
	}
	at := w.Now
	if n.OccurredAt != "" {
		t, err := time.Parse(time.RFC3339, n.OccurredAt)
		if err != nil {
			return 0, &Error{Status: 400, Fields: []FieldError{{"occurred_at", "When it happened is a time like 2026-12-05T15:04:05Z."}}}
		}
		at = t.UTC().Format(Stamp)
	}
	placed := map[int64]*Object{}
	for _, id := range n.Records {
		o, err := w.Readable(id)
		if err != nil {
			return 0, err
		}
		placed[id] = o
	}
	for _, id := range n.Mentions {
		if err := w.Mentionable(id, mentioned[id], n.Records, placed); err != nil {
			return 0, err
		}
	}

	res, err := w.Tx.ExecContext(w.Ctx, `INSERT INTO conversation (kind, subject, item_count, last_item_at, created_at) VALUES (?, ?, 1, ?, ?)`, how.Kind, n.Subject, at, w.Now)
	if err != nil {
		return 0, err
	}
	conversation, _ := res.LastInsertId()
	// What is written here is for colleagues: only what is sent is the customer's.
	res, err = w.Tx.ExecContext(w.Ctx, `INSERT INTO item (conversation_id, kind, direction, is_public, occurred_at, duration_seconds, outcome, created_by, created_through, created_at, body)
		VALUES (?, ?, ?, 0, ?, ?, ?, ?, ?, ?, ?)`, conversation, how.Kind, how.Direction, at, how.Duration, Nullable(how.Outcome), w.Me(), w.Through(), w.Now, n.Body)
	if err != nil {
		return 0, err
	}
	item, _ := res.LastInsertId()
	w.Heard = append(w.Heard, item)
	if err := w.Exec(`INSERT INTO item_search (rowid, body) VALUES (?, ?)`, item, strings.TrimSpace(n.Subject+" "+n.Body)); err != nil {
		return 0, err
	}
	linked := []int64{}
	link := func(record int64, reason string, via any) error {
		res, err := w.Tx.ExecContext(w.Ctx, `INSERT INTO conversation_link (conversation_id, record_id, reason, via_record_id, created_at, created_by) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT DO NOTHING`, conversation, record, reason, via, w.Now, w.Me())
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
		row, err := w.Row(placed[id], id, "")
		if err != nil {
			return 0, err
		}
		if err := w.Above(placed[id], id, row, link); err != nil {
			return 0, err
		}
	}
	if how.With != nil {
		if err := how.With(item, link); err != nil {
			return 0, err
		}
	}
	if err := w.Exec(fmt.Sprintf(`UPDATE record SET last_activity_at = ? WHERE id IN (%s) AND (last_activity_at IS NULL OR last_activity_at < ?)`, Ints(linked)), at, at); err != nil {
		return 0, err
	}
	once := fmt.Sprint("item:", item)
	for _, id := range n.Mentions {
		if err := w.Exec(`INSERT INTO item_mention (item_id, user_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, item, id); err != nil {
			return 0, err
		}
		if err := w.Notify(id, "mentioned", n.Records[0], once); err != nil {
			return 0, err
		}
	}
	// Who follows a record it is put on is told of it, once, unless a mention told them.
	if err := w.TellFollowers(n.Records, "followed", once); err != nil {
		return 0, err
	}
	w.Events = append(w.Events, Event{"activity", item})
	return item, nil
}

// above links to the record above one what is said on it.
func (w *work) Above(o *Object, id int64, row map[string]any, link func(record int64, reason string, via any) error) error {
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
func (w *work) Readable(id int64) (*Object, error) {
	o, err := w.Kind(id)
	if err != nil || o == nil || !o.Stored() {
		return nil, CmpErr(Ignore(err, sql.ErrNoRows), Refuse(404, "There's no such record, or it isn't yours to see."))
	}
	row, err := w.Row(o, id, "read")
	if err != nil || row == nil || row["_deleted_at"] != nil {
		return nil, CmpErr(err, Refuse(404, "There's no such record, or it isn't yours to see."))
	}
	return o, nil
}

// mentionable is a colleague who may read every record a note is put on.
func (w *work) Mentionable(id int64, them *Viewer, records []int64, placed map[int64]*Object) error {
	var name string
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT name FROM _user WHERE id = ? AND gone_at IS NULL`, id).Scan(&name); err != nil {
		return CmpErr(Ignore(err, sql.ErrNoRows), &Error{Status: 400, Fields: []FieldError{{"mentions", "Mention someone who may open the CRM."}}})
	}
	as := *w
	as.V = them
	for _, record := range records {
		if row, err := as.Row(placed[record], record, "read"); err != nil {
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
			return Refuse(400, "Only %s words are changed after they are written.", either(theirs))
		}
		if body != nil {
			if kind == "note" && strings.TrimSpace(*body) == "" || len(*body) > 32<<10 {
				return &Error{Status: 400, Fields: []FieldError{{"body", "A note has words, under 32 KB."}}}
			}
			if err := w.Exec(`UPDATE item SET body = ?, updated_at = ? WHERE id = ?`, strings.TrimSpace(*body), w.Now, id); err != nil {
				return err
			}
		}
		if subject != nil {
			if err := w.Exec(`UPDATE conversation SET subject = ? WHERE id = ?`, strings.TrimSpace(*subject), conversation); err != nil {
				return err
			}
		}
		if err := w.Exec(`INSERT OR REPLACE INTO item_search (rowid, body) SELECT i.id, trim(c.subject || ' ' || i.body) FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.id = ?`, id); err != nil {
			return err
		}
		w.Events = append(w.Events, Event{"activity", id})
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
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT count(*) FROM item WHERE conversation_id = ? AND id <> ?`, conversation, id).Scan(&others); err != nil {
			return err
		}
		if err := w.binItem(id, conversation, others == 0); err != nil {
			return err
		}
		// What it told the bell goes with it: nobody is sent to words that are gone.
		told, err := w.Tx.QueryContext(w.Ctx, `DELETE FROM notification WHERE once = ? AND record_id IN (SELECT record_id FROM conversation_link WHERE conversation_id = ?) RETURNING user_id`, fmt.Sprint("item:", id), conversation)
		if err != nil {
			return err
		}
		for told.Next() {
			var user int64
			if err := told.Scan(&user); err != nil {
				told.Close()
				return err
			}
			w.Events = append(w.Events, Event{"notification", user})
		}
		if err := cmp.Or(told.Err(), told.Close()); err != nil {
			return err
		}
		w.Events = append(w.Events, Event{"activity", id})
		if err := w.Exec(`DELETE FROM item WHERE id = ?`, id); err != nil {
			return err
		}
		return w.Exec(`DELETE FROM conversation WHERE id = ? AND NOT EXISTS (SELECT 1 FROM item WHERE conversation_id = ?1) AND `+w.e.talk.loose(), conversation)
	})
}

// authored finds an item written here that the viewer wrote, or with admin, that an Admin
// may remove.
func (w *work) authored(id int64, admin bool) (string, int64, error) {
	var kind string
	var conversation int64
	var by any
	c := w.C
	s := w.e.Select(c, w.V, c.ByName["record"], false)
	err := w.Tx.QueryRowContext(w.Ctx, fmt.Sprintf(`SELECT i.kind, i.conversation_id, i.created_by FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.id = ? AND (%s) IS 1`,
		s.heard("c", "i")), id).Scan(&kind, &conversation, &by)
	switch {
	case err == sql.ErrNoRows:
		return "", 0, Refuse(404, "There's no such activity, or it isn't yours to see.")
	case err != nil:
		return "", 0, err
	case by == nil || by != w.Me() && !(admin && w.V.Admin):
		return "", 0, Refuse(403, "Only whoever wrote it changes or removes it.")
	}
	return kind, conversation, nil
}

func Nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// refKey is what an item is found by from its source's own id.
func RefKey(ref string) int64 {
	sum := sha256.Sum256([]byte(ref))
	return int64(binary.BigEndian.Uint64(sum[:8]))
}
