package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"slices"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

// A person's mailbox, kept in step: new mail first, then the first sync working back a week a
// slice to the company's mail_days, then any week that failed, again. What is kept of each
// message is capture's decision (capture.go): internal mail, mail never captured and noise are
// never written, not even their addresses.

// fetchFor is how long a slice of a mailbox's sync talks to its system: well inside a tick.
const fetchFor = 3 * time.Second

// syncMail is a slice of a person's mailbox. It comes back in a minute, sooner while there is
// more to read.
func (e *Engine) syncMail(ctx context.Context, j *base.Job) error {
	mailbox, box, err := e.JobBox(ctx, j, "personal")
	if err != nil || mailbox == nil {
		return err
	}
	b := &supportBox{Box: mailbox}
	until := time.Now().Add(fetchFor)
	if b.Position == "" {
		if b.Position, err = box.Start(ctx); err != nil {
			return e.WaitOr(ctx, j, b.Box, err)
		}
		var days int
		if err := e.DB().QueryRowContext(ctx, `SELECT mail_days FROM company`).Scan(&days); err != nil {
			return err
		}
		// A first sync fills back from now (a minute on, for clocks apart); one started again after
		// a gap fills the gap.
		if _, err := e.DB().ExecContext(ctx, `UPDATE mailbox SET mail_position = ?1, fill_back_to_at = coalesce(synced_at, ?3), filled_back_to_at = ?2 WHERE id = ?4`,
			b.Position, e.Now().Add(time.Minute).UTC().Format(base.Stamp), e.Now().AddDate(0, 0, -days).UTC().Format(base.Stamp), b.ID); err != nil {
			return err
		}
	}
	if read, err := e.ReadNew(ctx, j, b.Box, box, until, func(m Message) error { return e.keepMail(ctx, b, box, m, true) }); err != nil || !read {
		return err
	}
	more, err := e.fillBack(ctx, j, b, box, until)
	if err != nil || j.Next.After(e.Now().Add(b.Again())) {
		return err
	}
	if more {
		j.Next = e.Now()
	}
	return e.retrySlices(ctx, j, b, box, until)
}

// fillBack reads back a week a slice, newest first, from where the first sync got to: a week
// that fails is noted as a failed slice and passed over. It says whether more is left.
func (e *Engine) fillBack(ctx context.Context, j *base.Job, b *supportBox, box base.Mailbox, until time.Time) (bool, error) {
	for time.Now().Before(until) {
		var filled, to sql.NullString
		var page string
		if err := e.DB().QueryRowContext(ctx, `SELECT m.filled_back_to_at, m.fill_back_to_at, n.sync_position FROM mailbox m JOIN connection n ON n.id = m.connection_id WHERE m.id = ?`, b.ID).Scan(
			&filled, &to, &page); err != nil {
			return false, err
		}
		if !filled.Valid || !to.Valid || filled.String <= to.String {
			return false, nil
		}
		end := instant(filled.String)
		start := end.AddDate(0, 0, -7)
		if limit := instant(to.String); start.Before(limit) {
			start = limit
		}
		got, next, err := box.Window(ctx, start, end, page)
		var wait *base.RateLimited
		switch {
		case errors.As(err, &wait):
			j.Next = e.Now().Add(wait.After)
			return true, nil
		case err == base.ErrReconnect:
			return false, nil
		case err != nil:
			if _, err := e.DB().ExecContext(ctx, `INSERT INTO sync_failure (connection_id, mailbox_id, stream, slice_from, slice_to, error, failed_at, retry_at)
				VALUES (?, ?, 'mail', ?, ?, ?, ?, ?) ON CONFLICT DO UPDATE SET tries = tries + 1, error = excluded.error, failed_at = excluded.failed_at, retry_at = excluded.retry_at`,
				b.Connection, b.ID, start.UTC().Format(base.Stamp), end.UTC().Format(base.Stamp), base.Cut(err.Error(), 500), e.Stamp(), e.Now().Add(5*time.Minute).UTC().Format(base.Stamp)); err != nil {
				return false, err
			}
			next = ""
			got = nil
			e.Changed(base.Event{Object: "connection", ID: 0})
		}
		for _, m := range got {
			if err := e.keepMail(ctx, b, box, m, false); err != nil {
				return false, err
			}
		}
		if next == "" {
			_, err = e.DB().ExecContext(ctx, `UPDATE mailbox SET filled_back_to_at = ? WHERE id = ?`, start.UTC().Format(base.Stamp), b.ID)
		} else {
			_, err = e.DB().ExecContext(ctx, `UPDATE connection SET sync_position = ? WHERE id = ?`, next, b.Connection)
		}
		if err == nil && next == "" {
			_, err = e.DB().ExecContext(ctx, `UPDATE connection SET sync_position = '' WHERE id = ?`, b.Connection)
		}
		if err != nil {
			return false, err
		}
	}
	return true, nil
}

// weekMost is how many pages a week is read to, at twenty messages each: a server can say there is always another.
const weekMost = 500

// retrySlices reads again each failed week whose time has come, whole: one that works is
// gone; one that fails again waits longer, and after five tries waits for Retry in Setup.
func (e *Engine) retrySlices(ctx context.Context, j *base.Job, b *supportBox, box base.Mailbox, until time.Time) error {
	type failed struct {
		id       int64
		from, to string
		tries    int
	}
	var due []failed
	if err := base.Each(ctx, e.DB(), `SELECT id, slice_from, slice_to, tries FROM sync_failure WHERE mailbox_id = ? AND stream = 'mail' AND retry_at <= ? ORDER BY slice_to DESC LIMIT 5`,
		[]any{b.ID, e.Stamp()}, func(rows *sql.Rows) error {
			var f failed
			err := rows.Scan(&f.id, &f.from, &f.to, &f.tries)
			due = append(due, f)
			return err
		}); err != nil {
		return err
	}
	for _, f := range due {
		if !time.Now().Before(until) {
			j.Next = e.Now()
			return nil
		}
		page, err := "", error(nil)
		for pages := 0; ; pages++ {
			if pages == weekMost {
				err = base.Refusing(400, i18n.T("mail.week_too_much", "More mail than a week holds."))
				break
			}
			var got []Message
			if got, page, err = box.Window(ctx, instant(f.from), instant(f.to), page); err != nil {
				break
			}
			for _, m := range got {
				if err := e.keepMail(ctx, b, box, m, false); err != nil {
					return err
				}
			}
			if page == "" {
				break
			}
		}
		var wait *base.RateLimited
		switch {
		case errors.As(err, &wait):
			j.Next = e.Now().Add(wait.After)
			return nil
		case err == nil:
			_, err = e.DB().ExecContext(ctx, `DELETE FROM sync_failure WHERE id = ?`, f.id)
		default:
			var retry any
			if f.tries < 5 {
				retry = e.Now().Add(time.Duration(f.tries*f.tries) * 5 * time.Minute).UTC().Format(base.Stamp)
			}
			_, err = e.DB().ExecContext(ctx, `UPDATE sync_failure SET tries = tries + 1, error = ?, failed_at = ?, retry_at = ? WHERE id = ?`, base.Cut(err.Error(), 500), e.Stamp(), retry, f.id)
		}
		if err != nil {
			return err
		}
		e.Changed(base.Event{Object: "connection", ID: 0})
	}
	return nil
}

// RetrySlice sets a failed slice to be read again at once. For the person whose mailbox it
// is, or an Admin.
func (e *Engine) RetrySlice(ctx context.Context, v *base.Viewer, id int64) error {
	if v == nil || v.ID == 0 {
		return refuse(403, "Sign in to retry a mailbox's sync.")
	}
	return e.write(ctx, v, func(w *work) error {
		var box sql.NullInt64
		var stream string
		if err := w.Tx.QueryRowContext(w.Ctx, `UPDATE sync_failure SET retry_at = ? WHERE id = ? AND connection_id IN (SELECT id FROM connection WHERE user_id = ? OR ?)
			RETURNING mailbox_id, stream`, w.Now, id, v.ID, v.Admin).Scan(&box, &stream); err != nil {
			return base.CmpErr(base.Ignore(err, sql.ErrNoRows), refuse(404, "There's no such failed slice."))
		}
		w.Events = append(w.Events, base.Event{Object: "connection", ID: 0})
		if stream == "meetings" {
			// A pass over every Zoom user reads the window again from where the last whole one got to.
			return e.Queue(w.Ctx, w.Tx, "zoom_meetings", "", e.Now())
		}
		return e.Queue(w.Ctx, w.Tx, "sync_mail", fmt.Sprint(box.Int64), e.Now())
	})
}

// answersMine says the message an answer names, as the mailbox has it, is the person's own.
func answersMine(ctx context.Context, box base.Mailbox, b *supportBox, k *capturer, id string) (bool, error) {
	r, err := box.Raw(ctx, id)
	var gone *base.Error
	if errors.As(err, &gone) && gone.Status == 404 {
		return false, nil
	} else if err != nil {
		return false, err
	}
	defer r.Close()
	head, err := mail.ReadMessage(r)
	if err != nil {
		return false, nil
	}
	from, err := base.ParseAddress(head.Header.Get("From"))
	if err != nil {
		return false, nil
	}
	a := strings.ToLower(from.Address)
	return a == b.Address || k.yours[a], nil
}

// keepMail keeps one message of a person's mailbox if capture's decision keeps it: with someone
// the CRM knows, on them, their accounts and those accounts' open opportunities, with the
// reason for each; with strangers only, as the person's alone and on nothing, held a while
// when the stranger wrote first. A sender nobody knows at a known account's domain is offered
// as a contact. The bell rings for a new one someone the CRM knows wrote.
func (e *Engine) keepMail(ctx context.Context, b *supportBox, box base.Mailbox, m Message, fresh bool) error {
	if a, err := base.ParseAddress(m.From); err == nil {
		m.From, m.Name = strings.ToLower(a.Address), cmp.Or(m.Name, a.Name)
	}
	m.From = strings.ToLower(strings.TrimSpace(m.From))
	if m.Date.IsZero() || m.Date.After(e.Now()) {
		m.Date = e.Now()
	}
	if report(m) {
		return e.undelivered(ctx, b, m)
	}
	if m.ID == "" || !base.EmailForm.MatchString(m.From) {
		return nil
	}
	if b.capture == nil {
		var err error
		if b.capture, err = e.capturing(ctx, b.User.Int64); err != nil {
			return err
		}
		var only sql.NullString
		if err := e.DB().QueryRowContext(ctx, `SELECT strangers FROM mailbox WHERE id = ?`, b.ID).Scan(&only); err != nil {
			return err
		}
		if only.Valid {
			b.only = []string{}
			json.Unmarshal([]byte(only.String), &b.only)
		}
	}
	k, sender := b.capture, m.From
	visitor := k.form(m)
	if visitor != nil {
		// Gmail puts every visitor's mail from one form in one thread.
		m.From, m.Name, m.Thread = visitor.Address, visitor.Name, ""
	}
	var all, primary []string
	for i, a := range slices.Concat([]string{m.From}, m.To, m.Cc) {
		if a = strings.ToLower(strings.TrimSpace(a)); base.EmailForm.MatchString(a) && !slices.Contains(all, a) && len(all) < 50 {
			all = append(all, a)
			if i <= len(m.To) {
				primary = append(primary, a)
			}
		}
	}
	listed, _ := json.Marshal(all)
	var seen, ignored int
	var thread sql.NullInt64
	r := base.MailRef(m.ID)
	var written int64
	if own := base.MailRef(m.WrittenAs); own != "" && m.From == b.Address {
		// Gmail gave what was written here an id of its own as it sent it.
		written = base.RefKey(own)
	}
	if err := e.DB().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM item WHERE ref_key = ?1 AND ref = ?2 OR ref_key = ?6 AND ?6 <> 0), EXISTS (SELECT 1 FROM endpoint WHERE kind = 'email' AND is_ignored = 1 AND address IN (SELECT value FROM json_each(?5)))
		OR EXISTS (SELECT 1 FROM capture_gone WHERE ref IN (?2, ?3)),
		coalesce((SELECT min(c.id) FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE c.kind = 'email' AND (i.ref_key IN (SELECT value FROM json_each(?4)) OR i.first_key IN (SELECT value FROM json_each(?4)))),
		(SELECT min(id) FROM conversation WHERE kind = 'email' AND thread_ref = ?3 AND ?3 <> ''))`, base.RefKey(r), r, m.Thread, refKeys(m), string(listed), written).Scan(&seen, &ignored, &thread); err != nil {
		return err
	}
	if seen == 1 && m.Thread != "" {
		// What was written here learns its thread at the mailbox once it is read back: an answer is found by it whatever ids it names.
		_, err := e.DB().ExecContext(ctx, `UPDATE conversation SET thread_ref = ? WHERE kind = 'email' AND thread_ref IS NULL AND id = (SELECT conversation_id FROM item WHERE ref_key IN (?, ?) AND mailbox_id = ?)`, m.Thread, base.RefKey(r), written, b.ID)
		return err
	}
	if seen == 1 || ignored == 1 {
		return nil
	}
	var outside []string
	for _, a := range all {
		if !k.inside(a) && a != b.Address && !k.self(a, map[bool]string{true: m.Name}[a == m.From]) {
			outside = append(outside, a)
		}
	}
	// Internal, never, noise: nothing is written, not even an address.
	if len(outside) == 0 || slices.ContainsFunc(outside, k.shut) || bulk(m) && visitor == nil || slices.ContainsFunc(all, k.noisy) {
		return nil
	}
	people := map[string]known{}
	accounts := map[string]int64{}
	for _, a := range outside {
		p, ok, err := e.whose(ctx, a)
		if err != nil {
			return err
		}
		if ok {
			if p.off {
				return nil
			}
			people[a] = p
			continue
		}
		account, on, err := e.accountAt(ctx, a)
		if err != nil || !on {
			return err
		}
		if account != 0 {
			accounts[a] = account
		}
	}
	// The person wrote it, from this mailbox or another address of theirs; the company wrote to them when anyone in it did.
	mine := m.From == b.Address || k.yours[m.From]
	twoWay := mine || k.inside(m.From)
	if !twoWay && len(people) == 0 && len(accounts) == 0 {
		var err error
		if twoWay, err = e.met(ctx, b.User.Int64, outside); err != nil {
			return err
		}
		// Mail is read back newest first, so a stranger's answer comes before what the person wrote them.
		if !twoWay && !thread.Valid && m.InReplyTo != "" {
			if twoWay, err = answersMine(ctx, box, b, k, m.InReplyTo); err != nil {
				return err
			}
		}
	}
	strangers := len(people) == 0 && len(accounts) == 0
	if strangers && !thread.Valid && b.only != nil && !among(b.only, append(all, sender)...) {
		return nil
	}
	if strangers && !twoWay && !thread.Valid && (m.Filed && visitor == nil || m.Date.Before(e.Now().Add(-heldFor))) {
		// A stranger's mail is held a fortnight from when it came: older mail read back is not held at all,
		// nor what their mailbox filed away from their own mail, unless it is a form's.
		return nil
	}
	var shared sql.NullString
	if err := e.DB().QueryRowContext(ctx, `SELECT personal_mail FROM company`).Scan(&shared); err != nil {
		return err
	}
	owner := &base.Viewer{ID: b.User.Int64, Admin: true, Through: "mail"}
	if visitor != nil {
		owner.Through = sender
	}
	var item int64
	err := e.write(ctx, owner, func(w *work) error {
		conversation := thread.Int64
		subject := strings.TrimSpace(replied.ReplaceAllString(m.Subject, ""))
		if !thread.Valid {
			var private, held any
			if strangers || shared.String != "shared" {
				private = b.User.Int64
			}
			if strangers && !twoWay {
				held = m.Date.Add(heldFor).UTC().Format(base.Stamp)
			}
			if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO conversation (kind, subject, private_user_id, thread_ref, held_until, created_at) VALUES ('email', ?, ?, nullif(?, ''), ?, ?) RETURNING id`,
				base.Cut(subject, 255), private, m.Thread, held, w.Now).Scan(&conversation); err != nil {
				return err
			}
		} else if !strangers || twoWay {
			if err := w.Exec(`UPDATE conversation SET held_until = NULL WHERE id = ? AND held_until IS NOT NULL`, conversation); err != nil {
				return err
			}
		}
		ends := map[string]int64{}
		for _, a := range all {
			name := ""
			if a == m.From {
				name = m.Name
			}
			id, _, _, err := w.address(a, base.Cut(name, 255))
			if err != nil {
				return err
			}
			ends[a] = id
		}
		// The mailbox's own addresses are its person's: what came through it, they were on.
		if err := w.Exec(`UPDATE endpoint SET user_id = ? WHERE kind = 'email' AND address IN (SELECT address FROM mailbox_address WHERE mailbox_id = ?) AND person_id IS NULL AND user_id IS NULL`, b.User.Int64, b.ID); err != nil {
			return err
		}
		pick := func(list []string) []int64 {
			var out []int64
			for _, a := range list {
				if id := ends[strings.ToLower(strings.TrimSpace(a))]; id != 0 {
					out = append(out, id)
				}
			}
			return out
		}
		direction := "in"
		if mine {
			direction = "out"
		}
		var err error
		item, err = w.say(conversation, said{kind: "email", direction: direction, public: true, at: m.Date.UTC().Format(base.Stamp), subject: "", ref: r, replyTo: base.MailRef(m.InReplyTo),
			mailbox: b.ID, files: len(m.Files) > 0, attached: attachedOf(m.Files), body: base.Cut(newPart(m.Text), 32<<10), from: ends[m.From], to: pick(m.To), cc: pick(m.Cc)})
		if err != nil || item == 0 {
			return err
		}
		if err := w.Exec(`UPDATE item SET url = nullif(?, '') WHERE id = ?`, base.Cut(m.URL, 2000), item); err != nil {
			return err
		}
		if strangers {
			w.Events = append(w.Events, base.Event{Object: "unfiled", ID: b.User.Int64})
		}
		if mine {
			if err := w.wroteBack(b.User.Int64, conversation); err != nil {
				return err
			}
		} else if p, ok := people[m.From]; ok && fresh {
			if err := w.wrote(b.User.Int64, conversation, p.id, subject); err != nil {
				return err
			}
		} else if strangers && fresh && !twoWay && b.only != nil {
			if err := w.strangerWrote(b.User.Int64, conversation, cmp.Or(m.Name, m.From), subject); err != nil {
				return err
			}
		}
		// Who it is with ranks: the people it is from and to put its account's open opportunities
		// on it; those only copied, only when nobody it is from or to is known; an account's
		// domain only when nobody on it is.
		deals := slices.ContainsFunc(primary, func(a string) bool { _, ok := people[a]; return ok })
		for a, p := range people {
			if err := w.Exec(`UPDATE endpoint SET person_id = ? WHERE kind = 'email' AND address = ? AND person_id IS NULL AND user_id IS NULL`, p.id, a); err != nil {
				return err
			}
			if err := w.link(conversation, p.id, "participant", nil); err != nil {
				return err
			}
			if err := w.Exec(`UPDATE record SET last_activity_at = ? WHERE id = ?`, m.Date.UTC().Format(base.Stamp), p.id); err != nil {
				return err
			}
			w.Events = append(w.Events, base.Event{Object: "activity", ID: 0})
			if !p.account.Valid {
				continue
			}
			if err := w.link(conversation, p.account.Int64, "account", p.id); err != nil {
				return err
			}
			if deals && !slices.Contains(primary, a) {
				continue
			}
			var open []int64
			if err := base.Each(w.Ctx, w.Tx, `SELECT o.id FROM opportunity o JOIN record r ON r.id = o.id WHERE o.account_id = ? AND o.closed_at IS NULL AND r.deleted_at IS NULL LIMIT 20`,
				[]any{p.account.Int64}, func(rows *sql.Rows) error {
					var id int64
					err := rows.Scan(&id)
					open = append(open, id)
					return err
				}); err != nil {
				return err
			}
			for _, o := range open {
				if err := w.link(conversation, o, "opportunity", p.account.Int64); err != nil {
					return err
				}
			}
		}
		if len(people) == 0 {
			for _, account := range accounts {
				if err := w.link(conversation, account, "domain", nil); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil || item == 0 {
		return err
	}
	if _, ok := people[m.From]; !ok && accounts[m.From] != 0 {
		if err := e.offer(ctx, b, accounts[m.From], m); err != nil {
			return err
		}
	}
	if p, ok := people[m.From]; ok && !mine {
		return e.stopFor(ctx, p.id, "replied", item)
	}
	return nil
}

// attachedOf is what is kept of the files a message arrived with: their names and sizes, as
// JSON, at most fifty; the files stay at the provider.
func attachedOf(files []Attachment) string {
	type one struct {
		Name string `json:"name"`
		Size int64  `json:"size"`
	}
	out := []one{}
	for _, f := range files[:min(len(files), 50)] {
		out = append(out, one{base.Cut(strings.Join(strings.Fields(f.Name), " "), 255), f.Size})
	}
	b, _ := json.Marshal(out)
	return string(b)
}

// refKeys are the keys of the messages a message answers, as JSON.
func refKeys(m Message) string {
	keys := []string{}
	for _, id := range append([]string{m.InReplyTo}, m.References...) {
		if r := base.MailRef(id); r != "" {
			keys = append(keys, fmt.Sprint(base.RefKey(r)))
		}
	}
	return "[" + strings.Join(keys, ",") + "]"
}

// link puts a conversation on a record, with why and what it was worked out from.
func (w *work) link(conversation, record int64, reason string, via any) error {
	return w.Exec(`INSERT INTO conversation_link (conversation_id, record_id, reason, via_record_id, created_at) VALUES (?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		conversation, record, reason, via, w.Now)
}

// offer keeps the sender of mail from a known account's domain who is no lead or contact, so
// that they can be made a contact.
func (e *Engine) offer(ctx context.Context, b *supportBox, account int64, m Message) error {
	return e.write(ctx, &base.Viewer{Admin: true, Through: "mail"}, func(w *work) error {
		end, _, _, err := w.address(m.From, base.Cut(m.Name, 255))
		if err != nil {
			return err
		}
		return w.Exec(`INSERT INTO contact_offer (endpoint_id, account_id, user_id, seen_at) VALUES (?, ?, ?, ?) ON CONFLICT DO UPDATE SET seen_at = excluded.seen_at`, end, account, b.User, w.Now)
	})
}

// mails readies mail and calendars: their jobs, and events sent to their owners' calendars.
func (e *Engine) mails() {
	e.StandIn = newStandIn(e.Engine.StandIn)
	e.connections()
	e.Before("event", e.eventSteps)
	e.Deleting("event", func(w *base.Work, id int64) error {
		// An event taken off here comes off its owner's calendar too.
		if !w.V.Does("calendar") {
			return e.Queue(w.Ctx, w.Tx, "cancel_event", fmt.Sprint(id), e.Now())
		}
		return nil
	})
	e.Handle("sync_mail", e.syncMail)
	e.Handle("chase", e.chase)
	e.Handle("sync_calendar", e.syncCalendar)
	e.Handle("push_event", e.pushEvent)
	e.Handle("booking_reminder", e.remindBooking)
	e.Handle("cancel_event", e.cancelled)
	e.Standing("sync_mail", "sync_calendar")
	e.JobWords(map[string]string{"sync_mail": "Reading a person's mailbox", "chase": "Reminding of mail nobody answered", "sync_calendar": "Reading a person's calendar", "push_event": "Sending an event to a calendar",
		"cancel_event": "Taking an event off a calendar", "booking_reminder": "Reminding of a booked meeting", "sequence": "Sending sequences' steps"})
	e.Roads("message", base.ByOwnBox)
	e.Roads("sequence", base.ByOwnBox)
	e.Roads("booking", base.ByOwnBox, base.BySharedBox)
	e.Sending(e.sending)
	e.captures()
	e.Signal("unfiled", true)
	e.Signal("sequence", false)
	e.Repeat("sequence", e.runSequences, e.In(time.Minute))
	e.Falls("sequence", `SELECT n.next_at FROM enrolment n JOIN sequence s ON s.id = n.sequence_id WHERE n.state = 'active' AND n.next_at IS NOT NULL AND s.is_active = 1 ORDER BY n.next_at LIMIT 1`)
}

// automatic are the kinds of mail no one wrote by hand to the person it goes to: what someone who
// asked for no automatic mail is never sent. A booking's mail they asked for; a notice and a
// report go to colleagues.
var automatic = []string{"flow", "sequence", "csat"}

// lateAfter is how long a letter a person wrote may wait for their mailbox and still go by itself.
const lateAfter = 24 * time.Hour

func (e *Engine) sending(ctx context.Context, o *base.Outgoing) (string, error) {
	if o.Purpose == "message" {
		err := e.Exists(ctx, e.DB(), `SELECT 1 FROM outbox WHERE id = ? AND tries = 0 AND send_at < ?`, o.ID, e.Now().Add(-lateAfter).UTC().Format(base.Stamp))
		if err == nil {
			return "Not sent: it waited more than a day for your mailbox. Send it again if it still holds.", nil
		}
		return "", base.Ignore(err, sql.ErrNoRows)
	}
	if !slices.Contains(automatic, o.Purpose) {
		return "", nil
	}
	// Whoever asked for no automatic mail since it was queued is not sent it.
	var opted []string
	for _, a := range slices.Concat(o.Mail.To, o.Mail.Cc) {
		if no, err := e.optedOut(ctx, e.DB(), a); err != nil {
			return "", err
		} else if no {
			opted = append(opted, a)
		}
	}
	if len(opted) > 0 {
		return "Not sent: " + strings.Join(opted, ", ") + " asked for no automatic mail.", nil
	}
	if o.Purpose != "sequence" {
		return "", nil
	}
	var enrolment int64
	if err := e.DB().QueryRowContext(ctx, `SELECT enrolment_id FROM outbox WHERE id = ?`, o.ID).Scan(&enrolment); err != nil {
		return "", err
	}
	link, err := e.unsubscribeLink(ctx, enrolment)
	o.Mail.Headers["List-Unsubscribe"], o.Mail.Headers["List-Unsubscribe-Post"] = "<"+link+">", "List-Unsubscribe=One-Click"
	return "", err
}
