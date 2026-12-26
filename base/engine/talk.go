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

	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/base/rich"
)

func (s *Select) heard(c, i string) string {
	if s.free {
		return "1"
	}
	return s.ofBoth(func() string { return s.hears(c, i) })
}

func (s *Select) hears(c, i string) string {
	return fmt.Sprintf("%[5]s AND CASE WHEN %[1]s.private_user_id IS NOT NULL THEN %[1]s.private_user_id = %[2]d WHEN (%[3]s) IS 1 THEN 1 ELSE %[4]s END",
		c, s.v.Self(), s.thread(c), s.own(i), s.audience(c))
}

func (s *Select) me() int64 {
	if s.v == nil {
		return 0
	}
	return s.v.ID
}

func (s *Select) thread(c string) string {
	may := s.Whichever("lr")
	switch {
	case s.me() == 0 && !s.v.Does("flow") || may == "0":
		return "0"
	case may == "1":
		return "1"
	}
	links := fmt.Sprintf("SELECT 1 FROM conversation_link l JOIN record lr ON lr.id = l.record_id WHERE l.conversation_id = %s.id AND ", c)
	return fmt.Sprintf(`CASE WHEN EXISTS (SELECT 1 FROM conversation_link l WHERE l.conversation_id = %[1]s.id AND l.reason IN (%[4]s))
		THEN NOT EXISTS (%[2]s l.reason IN (%[4]s) AND (%[3]s) IS NOT 1)
		ELSE EXISTS (%[2]s l.reason IN (%[5]s) AND lr.deleted_at IS NULL AND (%[3]s) IS 1) END`, c, links, may, s.e.talk.placed(), inList(s.e.talk.Matched))
}

func (s *Select) own(i string) string {
	me := s.v.Self()
	if me == 0 {
		return "0"
	}
	wrote := fmt.Sprintf(`%s.created_by = %d`, i, me)
	if s.e.talk.Present == nil {
		return wrote
	}
	return "(" + wrote + " OR " + s.e.talk.Present(i, me) + ")"
}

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

func (e *Engine) Hears(ctx context.Context, v *Viewer, item int64) bool {
	var one int
	return e.db.QueryRowContext(ctx, e.HearsSQL(e.Catalog(), v), item).Scan(&one) == nil
}

func (e *Engine) HearsSQL(c *Catalog, v *Viewer) string {
	s := e.Select(c, v, c.ByName["record"], false)
	return fmt.Sprintf(`SELECT 1 FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.id = ? AND (%s) IS 1`, s.heard("c", "i"))
}

type Note struct {
	Records    []int64 `json:"records"`
	Subject    string  `json:"subject"`
	Body       Prose   `json:"body"`
	OccurredAt string  `json:"occurred_at"`
	Mentions   []int64 `json:"mentions"`
	Audience   string  `json:"audience"`
	Passes     string  `json:"passes"` // the linked app it is said in too, on what is bound to the record there
	Answers    int64   `json:"answers"`
}

type Manner struct {
	Kind      string
	Direction any
	Duration  *int64
	Outcome   string
	With      func(item int64, link func(record int64, reason string, via any) error) error
}

func (e *Engine) WriteNote(ctx context.Context, v *Viewer, n Note) (item int64, err error) {
	if n.Passes != "" {
		if err := e.MayPass(ctx, v, n.Passes, n.Records...); err != nil {
			return 0, err
		}
	}
	err = e.Write(ctx, v, func(w *Work) error {
		item, err = w.Note(n, Manner{Kind: "note"})
		return err
	})
	return item, err
}

const noteMost = 32 << 10

func (w *Work) Note(n Note, how Manner) (int64, error) {
	n.Subject = strings.TrimSpace(n.Subject)
	body, err := w.Reads(n.Body)
	if err != nil {
		return 0, err
	}
	switch {
	case w.V == nil || w.V.ID == 0 && !w.V.Admin && w.V.Machine == "" && w.Ctx.Value(running{}) == nil:
		return 0, Refusing(403, i18n.T("talk.signed_in", "Only someone signed in writes on a record."))
	case len(n.Records) == 0 || len(n.Records) > 20:
		return 0, Refusing(400, i18n.T("talk.records", "Put it on 1 to 20 records."))
	case how.Kind == "note" && body.Text == "":
		return 0, RefusingOn("body", i18n.T("talk.empty", "Write the note."))
	case len(body.Text) > noteMost:
		return 0, RefusingOn("body", i18n.T("talk.long", "Keep it under 32 KB."))
	case len(n.Subject) > 255:
		return 0, RefusingOn("subject", i18n.T("talk.subject", "Keep the subject under 255 characters."))
	case len(n.Mentions) > 20:
		return 0, Refusing(400, i18n.T("talk.people", "Name 20 people at most."))
	case n.Passes != "" && n.Audience != "":
		return 0, Refusing(400, i18n.T("bond.kept", "What is kept to some here isn’t said in a linked app too. Choose one."))
	}
	at := w.Now
	if n.OccurredAt != "" {
		t, err := time.Parse(time.RFC3339, n.OccurredAt)
		if err != nil {
			return 0, RefusingOn("occurred_at", i18n.T("talk.when", "When it happened is a time like 2026-12-05T15:04:05Z."))
		}
		at = t.UTC().Format(Stamp)
	}
	thread, err := w.thread(&n)
	if err != nil {
		return 0, err
	}
	placed := map[int64]*Object{}
	for _, id := range n.Records {
		o, err := w.Readable(id)
		if err != nil {
			return 0, err
		}
		placed[id] = o
	}
	if err := w.guarded(n.Records...); err != nil {
		return 0, err
	}
	if err := w.counts(); err != nil {
		return 0, err
	}
	conversation := thread
	if thread != 0 {
		err = w.Exec(`UPDATE conversation SET item_count = item_count + 1, last_item_at = max(coalesce(last_item_at, ''), ?) WHERE id = ?`, at, thread)
	} else if err = w.mayKeep(n.Audience, n.Records[0]); err == nil {
		err = w.Tx.QueryRowContext(w.Ctx, `INSERT INTO conversation (kind, subject, audience, item_count, last_item_at, created_at) VALUES (?, ?, ?, 1, ?, ?) RETURNING id`, how.Kind, n.Subject, Nullable(n.Audience), at, w.Now).Scan(&conversation)
	}
	if err != nil {
		return 0, err
	}
	res, err := w.Tx.ExecContext(w.Ctx, `INSERT INTO item (conversation_id, answers_id, kind, direction, is_public, occurred_at, duration_seconds, outcome, created_by, created_through, created_at, body)
		VALUES (?, ?, ?, ?, 0, ?, ?, ?, ?, ?, ?, ?)`, conversation, NullID(n.Answers), how.Kind, how.Direction, at, how.Duration, Nullable(how.Outcome), w.Me(), w.Through(), w.Now, body.Text)
	if err != nil {
		return 0, err
	}
	item, _ := res.LastInsertId()
	w.Heard = append(w.Heard, item)
	if err := w.Exec(`INSERT INTO item_search (rowid, body) VALUES (?, ?)`, item, strings.TrimSpace(n.Subject+" "+body.Sought)); err != nil {
		return 0, err
	}
	if err := w.spoke(item, body.Text); err != nil {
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
	if thread != 0 {
		if linked, err = w.IDs(`SELECT record_id FROM conversation_link WHERE conversation_id = ?`, thread); err != nil {
			return 0, err
		}
	} else if w.e.talk.Above != nil {
		for _, id := range n.Records {
			row, err := w.Row(placed[id], id, "")
			if err != nil {
				return 0, err
			}
			if err := w.Above(placed[id], id, row, link); err != nil {
				return 0, err
			}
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
	if err := w.scoped("item", item, ToMake, i18n.T("talk.cant_write", "You can't comment here.")); err != nil {
		return 0, err
	}
	if err := w.Takes(item, body, n.Mentions, n.Records); err != nil {
		return 0, err
	}
	if !w.e.notices.own[placed[n.Records[0]].Name] {
		if err := w.tellFollowers(n.Records, "followed", itemOnce(item), func(user int64) (bool, error) {
			if n.Audience == "" {
				return true, nil
			}
			return w.mayHear(user, item)
		}); err != nil {
			return 0, err
		}
	}
	if err := w.spokenOf(Spoken{item, how.Kind, "written", n.Records, n.Audience, n.Answers}); err != nil {
		return 0, err
	}
	for _, id := range n.Records {
		if err := w.workedOn(placed[id], id, nil); err != nil {
			return 0, err
		}
	}
	if n.Passes != "" {
		if err := w.PassOn(n.Passes, item, n.Body, n.Records...); err != nil {
			return 0, err
		}
	}
	w.Events = append(w.Events, Event{Object: "activity", ID: item})
	return item, nil
}

var ofItsThread = i18n.T("talk.reply_takes", "A reply takes its subject and its readers from what it answers.")

// thread is the conversation a reply joins: that of the note it answers, or, of a reply, of the note that one answers. It is on
// what that is on, and read by whoever reads it.
func (w *Work) thread(n *Note) (id int64, err error) {
	if n.Answers == 0 {
		return 0, nil
	}
	var kept string
	s := w.e.Select(w.C, w.V, w.C.ByName["record"], false)
	err = w.Tx.QueryRowContext(w.Ctx, fmt.Sprintf(`SELECT c.id, coalesce(i.answers_id, i.id), coalesce(c.audience, '') FROM item i JOIN conversation c ON c.id = i.conversation_id
		WHERE i.id = ? AND c.kind = 'note' AND (%s) IS 1 AND EXISTS (SELECT 1 FROM conversation_link l WHERE l.conversation_id = c.id AND l.record_id = ? AND l.reason IN ('put', 'source'))`, s.heard("c", "i")),
		n.Answers, n.Records[0]).Scan(&id, &n.Answers, &kept)
	if err != nil {
		return 0, CmpErr(Ignore(err, sql.ErrNoRows), Refusing(404, i18n.T("talk.none", "There's no such activity, or it isn't yours to see.")))
	} else if n.Subject != "" || n.Audience != "" && n.Audience != kept {
		return 0, Refusing(400, ofItsThread)
	}
	n.Audience = kept
	n.Records, err = w.IDs(placedOn, id)
	return id, err
}

const placedOn = `SELECT record_id FROM conversation_link WHERE conversation_id = ? AND reason IN ('put', 'source') ORDER BY created_at, record_id`

func (w *Work) Above(o *Object, id int64, row map[string]any, link func(record int64, reason string, via any) error) error {
	t := &w.e.talk
	if t.Above == nil {
		return nil
	}
	if over := t.Above(o, row); over != 0 {
		return link(over, t.Through, id)
	}
	return nil
}

func (w *Work) Readable(id int64) (*Object, error) {
	o, err := w.Kind(id)
	if err != nil || o == nil || !o.Stored() {
		return nil, CmpErr(Ignore(err, sql.ErrNoRows), Refusing(404, i18n.T("talk.no_record", "There's no such record, or it isn't yours to see.")))
	}
	row, err := w.Row(o, id, "read")
	if err != nil || row == nil || row["_deleted_at"] != nil {
		return nil, CmpErr(err, Refusing(404, i18n.T("talk.no_record", "There's no such record, or it isn't yours to see.")))
	}
	return o, nil
}

func itemOnce(item int64) string { return fmt.Sprint("item:", item) }

func (w *Work) mention(item int64, people, teams, records []int64) error {
	members, err := w.members(nil, teams)
	if err != nil {
		return err
	}
	for _, id := range people {
		if err := w.mentionable(id, item, records); err != nil {
			return err
		}
	}
	for _, id := range append(people, members...) {
		if named := slices.Contains(people, id); named {
			if err := w.Exec(`INSERT INTO item_mention (item_id, user_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, item, id); err != nil {
				return err
			}
		} else if may, err := w.mayHear(id, item); err != nil {
			return err
		} else if !may {
			continue
		}
		if err := w.Notify(id, "mentioned", records[0], itemOnce(item)); err != nil {
			return err
		}
	}
	return nil
}

func (w *Work) mayHear(user, item int64) (bool, error) {
	them, err := w.person(user)
	if err != nil {
		return false, Ignore(err, sql.ErrNoRows)
	}
	return w.hears(them, item)
}

func (w *Work) mentionable(id, item int64, records []int64) error {
	finds, err := w.e.finds(w.Ctx, w.Tx, w.C, w.V)
	if err != nil {
		return err
	}
	var name string
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT name FROM _user WHERE id = ? AND gone_at IS NULL`, id).Scan(&name); err != nil || !finds(id) {
		return CmpErr(Ignore(err, sql.ErrNoRows), RefusingOn("mentions", i18n.T("talk.mention", "Mention someone who may open {app}.")))
	}
	them, err := w.person(id)
	if err != nil {
		return err
	}
	as := *w
	as.V = them
	for _, record := range records {
		o, err := w.Kind(record)
		if err != nil {
			return err
		}
		if row, err := as.Row(o, record, "read"); err != nil {
			return err
		} else if row == nil {
			return RefusingOn("mentions", i18n.T("talk.mention_unseen", "{name} can't see this record, so they can't be mentioned.", "name", name))
		}
	}
	if hears, err := w.hears(them, item); err != nil {
		return err
	} else if !hears {
		return RefusingOn("mentions", i18n.T("talk.mention_unheard", "{name} isn't one of those this is kept to, so they can't be mentioned.", "name", name))
	}
	return nil
}

// Spoken is a note written, changed or about to go, for whoever follows from it.
type Spoken struct {
	Item     int64
	Kind     string
	Did      string // written, changed or removed
	Records  []int64
	Audience string
	Answers  int64
}

func (e *Engine) Spoken(step func(*Work, Spoken) error) { e.spoken = append(e.spoken, step) }

func (w *Work) spokenOf(s Spoken) error {
	// Of words kept to some, those they are kept from aren't even told that there are any.
	if s.Audience == "" {
		if err := w.watchers(map[bool]string{true: "said", false: "changed"}[s.Did == "written"], s.Item, `c.record_id IN (`+Ints(s.Records)+`)`); err != nil {
			return err
		}
	}
	for _, step := range w.e.spoken {
		if err := step(w, s); err != nil {
			return err
		}
	}
	return nil
}

type Edit struct {
	Subject  *string `json:"subject"`
	Body     *Prose  `json:"body"`
	Audience *string `json:"audience"`
}

func (e *Engine) ChangeActivity(ctx context.Context, v *Viewer, id int64, change Edit) error {
	return e.Write(ctx, v, func(w *Work) error {
		kind, conversation, err := w.authored(id, ToChange)
		if err != nil {
			return err
		}
		records, err := w.IDs(placedOn, conversation)
		if err != nil {
			return err
		}
		s, err := w.spoken(id, kind, "changed", records)
		if err != nil {
			return err
		}
		if s.Answers != 0 && (change.Subject != nil || change.Audience != nil && *change.Audience != s.Audience) {
			return Refusing(400, ofItsThread)
		}
		if written := w.e.talk.Written; !slices.Contains(written, kind) {
			theirs := make([]string, len(written))
			for i, k := range written {
				theirs[i] = "a " + k + "'s"
			}
			return Refusing(400, i18n.T("talk.cant_change", "Only {kinds} words are changed after they are written.", "kinds", either(theirs)))
		}
		if change.Audience != nil && s.Answers == 0 {
			if err := w.mayKeep(*change.Audience, records[0]); err != nil {
				return err
			}
			if err := w.Exec(`UPDATE conversation SET audience = ? WHERE id = ?`, Nullable(*change.Audience), conversation); err != nil {
				return err
			}
			s.Audience = *change.Audience
		}
		if change.Body != nil {
			if err := w.rewrite(id, kind, records, *change.Body); err != nil {
				return err
			}
		}
		if change.Subject != nil {
			if err := w.Exec(`UPDATE conversation SET subject = ? WHERE id = ?`, strings.TrimSpace(*change.Subject), conversation); err != nil {
				return err
			}
		}
		if err := w.found(id); err != nil {
			return err
		}
		w.Events = append(w.Events, Event{Object: "activity", ID: id})
		return w.spokenOf(s)
	})
}

func (w *Work) spoken(item int64, kind, did string, records []int64) (Spoken, error) {
	s := Spoken{Item: item, Kind: kind, Did: did, Records: records}
	return s, w.Tx.QueryRowContext(w.Ctx, `SELECT coalesce(c.audience, ''), coalesce(i.answers_id, 0) FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.id = ?`, item).Scan(&s.Audience, &s.Answers)
}

func (w *Work) found(item int64) error {
	var text, doc string
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT trim(c.subject || ' ' || i.body), coalesce(i.doc, '') FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.id = ?`, item).Scan(&text, &doc); err != nil {
		return Ignore(err, sql.ErrNoRows)
	}
	if doc != "" {
		text = sought(text, rich.Stored(doc))
	}
	return w.Exec(`INSERT OR REPLACE INTO item_search (rowid, body) VALUES (?, ?)`, item, text)
}

func (w *Work) rewrite(item int64, kind string, records []int64, words Prose) error {
	body, err := w.Reads(words)
	if err != nil {
		return err
	}
	if kind == "note" && body.Text == "" || len(body.Text) > noteMost {
		return RefusingOn("body", i18n.T("talk.words", "A note has words, under 32 KB."))
	}
	if err := w.Exec(`UPDATE item SET body = ?, doc = NULL, updated_at = ? WHERE id = ?`, body.Text, w.Now, item); err != nil {
		return err
	}
	if err := w.spoke(item, body.Text); err != nil {
		return err
	}
	if people, _ := body.Mentions(); len(people) > 0 {
		if err := w.Exec(fmt.Sprintf(`DELETE FROM item_mention WHERE item_id = ? AND user_id NOT IN (%s)`, Ints(people)), item); err != nil {
			return err
		}
	}
	return w.Takes(item, body, nil, records)
}

func (e *Engine) React(ctx context.Context, v *Viewer, id int64, emoji string, on bool) error {
	if v == nil || v.ID == 0 {
		return Refusing(403, i18n.T("talk.signed_in", "Only someone signed in writes on a record."))
	}
	if face, err := e.Face(ctx, emoji); err == nil {
		emoji = face
	} else if on {
		return err
	}
	return e.Write(ctx, v, func(w *Work) error {
		if may, err := w.hears(v, id); err != nil {
			return err
		} else if !may {
			return Refusing(404, i18n.T("talk.none", "There's no such activity, or it isn't yours to see."))
		} else if err := w.spokenOn(id); err != nil {
			return err
		}
		w.Events = append(w.Events, Event{Object: "activity", ID: id})
		if on {
			return w.Exec(`INSERT INTO item_reaction (item_id, emoji, user_id, created_at) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING`, id, emoji, v.ID, w.Now)
		}
		return w.Exec(`DELETE FROM item_reaction WHERE item_id = ? AND emoji = ? AND user_id = ?`, id, emoji, v.ID)
	})
}

func (e *Engine) DeleteActivity(ctx context.Context, v *Viewer, id int64) error {
	return e.Write(ctx, v, func(w *Work) error {
		kind, conversation, err := w.authored(id, ToDelete)
		if err != nil {
			return err
		}
		records, err := w.IDs(placedOn, conversation)
		if err != nil {
			return err
		}
		if s, err := w.spoken(id, kind, "removed", records); err != nil {
			return err
		} else if err := w.spokenOf(s); err != nil {
			return err
		}
		var others int
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT count(*) FROM item WHERE conversation_id = ? AND id <> ?`, conversation, id).Scan(&others); err != nil {
			return err
		}
		if err := w.binItem(id, conversation, others == 0); err != nil {
			return err
		}
		told, err := w.Tx.QueryContext(w.Ctx, `DELETE FROM notification WHERE once = ? AND record_id IN (SELECT record_id FROM conversation_link WHERE conversation_id = ?) RETURNING user_id`, itemOnce(id), conversation)
		if err != nil {
			return err
		}
		for told.Next() {
			var user int64
			if err := told.Scan(&user); err != nil {
				told.Close()
				return err
			}
			w.Events = append(w.Events, Event{Object: "notification", ID: user})
		}
		if err := cmp.Or(told.Err(), told.Close()); err != nil {
			return err
		}
		w.Events = append(w.Events, Event{Object: "activity", ID: id})
		if err := w.Exec(`DELETE FROM item WHERE id = ?`, id); err != nil {
			return err
		}
		return w.Exec(`DELETE FROM conversation WHERE id = ? AND NOT EXISTS (SELECT 1 FROM item WHERE conversation_id = ?1) AND `+w.e.talk.loose(), conversation)
	})
}

func (w *Work) authored(id int64, act Act) (string, int64, error) {
	var kind string
	var conversation int64
	var by any
	c := w.C
	s := w.e.Select(c, w.V, c.ByName["record"], false)
	err := w.Tx.QueryRowContext(w.Ctx, fmt.Sprintf(`SELECT i.kind, i.conversation_id, i.created_by FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.id = ? AND (%s) IS 1`,
		s.heard("c", "i")), id).Scan(&kind, &conversation, &by)
	switch {
	case err == sql.ErrNoRows:
		return "", 0, Refusing(404, i18n.T("talk.none", "There's no such activity, or it isn't yours to see."))
	case err != nil:
		return "", 0, err
	case w.e.scoped["item"] != nil:
		err := CmpErr(w.scoped("item", id, act, i18n.T("talk.cant_touch", "You can't change or remove this comment.")), w.spokenOn(id))
		return kind, conversation, err
	case by == nil || by != w.Me() && !w.V.Admin:
		return "", 0, Refusing(403, i18n.T("talk.not_yours", "Only whoever wrote it changes or removes it."))
	}
	return kind, conversation, w.spokenOn(id)
}

func Nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func RefKey(ref string) int64 {
	sum := sha256.Sum256([]byte(ref))
	return int64(binary.BigEndian.Uint64(sum[:8]))
}
