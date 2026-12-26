package engine

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

type Sender interface {
	Send(ctx context.Context, m Message) (string, error)
}

type Road string

const (
	ByOwnBox    Road = "own"
	ByNoticeBox Road = "notices"
	BySharedBox Road = "shared"
	ByHost      Road = "host"
)

type Outgoing struct {
	ID                                  int64
	Purpose                             string
	Mail                                Message
	tries                               int
	files, from, at                     string
	mailbox, user, item, reader, record sql.NullInt64
	notice, about, flow                 sql.NullInt64
	told                                []int64
	audience                            string
}

func (e *Engine) Roads(purpose string, by ...Road) { e.roads[purpose] = by }

func (e *Engine) Sending(step func(context.Context, *Outgoing) (refused string, err error)) {
	e.sending = append(e.sending, step)
}

// Post has a letter leave as soon as what it is written in is done, or once it has waited.
func (e *Engine) Post(ctx context.Context, q Queryer, purpose string, l Letter) error {
	at := e.Now().Add(l.Wait).UTC().Format(Stamp)
	if _, err := q.ExecContext(ctx, `UPDATE job SET run_at = min(run_at, ?) WHERE kind = 'send_mail'`, at); err != nil {
		return err
	}
	_, err := q.ExecContext(ctx, `INSERT INTO outbox (purpose, user_id, to_addresses, subject, body, body_html, notification_id, record_id, flow_id, created_at, send_at) VALUES (?, ?, json_array(?), ?, ?, ?, ?, ?, ?, ?, ?)`,
		purpose, NullID(l.From), l.To, l.Subject, l.Body, l.HTML, NullID(l.Notice), NullID(l.About), NullID(l.Flow), e.Stamp(), at)
	return err
}

// Carries refuses files that are too much for one letter: no mailbox sends more.
func (w *Work) Carries(files []int64) error {
	var size int64
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT coalesce(sum(size), 0) FROM file WHERE id IN (`+Ints(files)+`)`).Scan(&size); err != nil || size <= FileMost {
		return err
	}
	return RefusingOn("file_ids", i18n.T("mail.heavy", "These files come to {size}, and a letter carries 25 MB. Leave some out, or send a link.", "size", Bytes(size)))
}

func (e *Engine) mail() {
	e.mailSystems()
	e.Sending(e.unseen)
	e.Sending(e.astray)
	e.Sending(e.disowned)
	e.Repeat("send_mail", e.sendMail, e.In(time.Minute))
	e.Falls("send_mail", `SELECT min(send_at) FROM outbox WHERE state = 'waiting'`)
}

// staleAfter is how long a letter nobody wrote by hand waits for a mailbox. Later it is no news.
const staleAfter = 24 * time.Hour

// sendingFor is when no further letter is begun, and sendingMost when the last is given up: before a job's lease ends,
// so that no other runner takes the same letters up.
const sendingFor, sendingMost = time.Minute, 210 * time.Second

func (e *Engine) sendMail(ctx context.Context, j *Job) error {
	j.Next = e.Now().Add(time.Minute)
	if _, err := e.db.ExecContext(ctx, `UPDATE outbox SET state = 'failed', error = 'Not sent: it waited more than a day for a mailbox.' WHERE state = 'waiting' AND tries = 0 AND item_id IS NULL AND send_at < ?`, e.Now().Add(-staleAfter).UTC().Format(Stamp)); err != nil {
		return err
	}
	waiting, err := e.outgoing(ctx)
	if err != nil {
		return err
	}
	boxes, began := map[int64]Sender{}, time.Now()
	out, over := context.WithTimeout(ctx, sendingMost)
	defer over()
	// What came of a letter is written down whatever else is given up.
	kept := context.WithoutCancel(ctx)
	sent := false
	for _, o := range waiting {
		if time.Since(began) > sendingFor || e.hands.stopping.Load() {
			j.Next = e.Now()
			return nil
		}
		if refused, err := e.refused(ctx, o); err != nil {
			return err
		} else if refused {
			continue
		}
		road, box, err := e.sender(ctx, o)
		if err != nil {
			return err
		} else if road == nil || box != nil && e.boxes.left(box.ID, e.Now()) != nil {
			continue
		}
		if box != nil {
			// One connection serves every letter of a mailbox's.
			if boxes[box.ID] == nil {
				boxes[box.ID] = road
			}
			road = boxes[box.ID]
		}
		if says, err := e.written(ctx, o, box != nil && box.vouches()); err != nil {
			return err
		} else if !says {
			if _, err := e.db.ExecContext(ctx, `DELETE FROM outbox WHERE id = ?`, o.ID); err != nil {
				return err
			}
			continue
		}
		if err := e.dress(ctx, o, box); err != nil {
			return err
		}
		if o.tries >= triesMost {
			if err := e.went(kept, o, "", Refusing(500, i18n.T("job.lost", "The app stopped each of the {n} times this was tried.", "n", triesMost))); err != nil {
				return err
			}
			continue
		}
		// A try counts as it begins: the app may stop before the host answers, and the letter have gone.
		if _, err := e.db.ExecContext(ctx, `UPDATE outbox SET tries = tries + 1 WHERE id = ?`, o.ID); err != nil {
			return err
		}
		went, err := road.Send(out, o.Mail)
		var wait *RateLimited
		if err == ErrReconnect {
			// It goes once the mailbox is connected again.
			wait = &RateLimited{Why: ErrReconnect.Text}
		}
		if wait != nil || errors.As(err, &wait) {
			if err := e.held(kept, o, box, wait); err != nil {
				return err
			}
			continue
		}
		sent = sent || err == nil
		if err := e.went(kept, o, went, err); err != nil {
			return err
		}
	}
	// What was told while these went is next.
	if sent && e.Exists(ctx, e.db, `SELECT 1 FROM outbox WHERE state = 'waiting' AND tries = 0 AND send_at <= ?`, e.Stamp()) == nil {
		j.Next = e.Now()
	}
	return nil
}

// pauses are the mailboxes, or the mail hosts, to be left a while, each until when. The letters of one wait, and hold up nobody else's.
type pauses[K comparable] struct {
	mu sync.Mutex
	of map[K]pause
}

type pause struct {
	until time.Time
	why   string
}

func (r *pauses[K]) take(one K, until time.Time, why string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.of == nil {
		r.of = map[K]pause{}
	}
	r.of[one] = pause{until, why}
}

// left is how much longer one is to be left, and why; nil when it isn't.
func (r *pauses[K]) left(one K, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if at := r.of[one]; now.Before(at.until) {
		return &RateLimited{After: at.until.Sub(now), Why: at.why}
	}
	return nil
}

func (r *pauses[K]) all(now time.Time) (out []K) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for one, at := range r.of {
		if now.Before(at.until) {
			out = append(out, one)
		}
	}
	return out
}

func (e *Engine) held(ctx context.Context, o *Outgoing, b *Box, wait *RateLimited) error {
	if b != nil {
		e.boxes.take(b.ID, e.Now().Add(wait.After), wait.Why)
	}
	_, err := e.db.ExecContext(ctx, `UPDATE outbox SET error = ?, tries = ? WHERE id = ?`, Cut(wait.Why, 500), o.tries, o.ID)
	return err
}

func (e *Engine) outgoing(ctx context.Context) ([]*Outgoing, error) {
	var out []*Outgoing
	err := Each(ctx, e.db, `SELECT o.id, o.tries, o.purpose, o.mailbox_id, o.user_id, o.item_id, o.to_addresses, o.cc_addresses, o.bcc_addresses, o.subject, o.body, o.body_html, o.file_ids, coalesce(o.reply_to_ref, ''), coalesce(o.from_address, ''), o.tries > 0 OR o.error <> '', o.created_at,
		n.user_id, n.record_id, n.id, o.record_id, o.flow_id FROM outbox o LEFT JOIN notification n ON n.id = o.notification_id WHERE o.state = 'waiting' AND o.send_at <= ? AND coalesce(o.mailbox_id, 0) NOT IN (`+Ints(append(e.boxes.all(e.Now()), -1))+`) ORDER BY o.send_at, o.id LIMIT 50`,
		[]any{e.Stamp()}, func(rows *sql.Rows) error {
			o := &Outgoing{Mail: Message{Headers: map[string]string{}}}
			var to, cc, bcc string
			if err := rows.Scan(&o.ID, &o.tries, &o.Purpose, &o.mailbox, &o.user, &o.item, &to, &cc, &bcc, &o.Mail.Subject, &o.Mail.Text, &o.Mail.HTML, &o.files, &o.Mail.InReplyTo, &o.from, &o.Mail.Again, &o.at, &o.reader, &o.record, &o.notice, &o.about, &o.flow); err != nil {
				return err
			}
			o.Mail.Subject, o.Mail.InReplyTo = strings.Join(strings.Fields(o.Mail.Subject), " "), messageOf(o.Mail.InReplyTo)
			out = append(out, o)
			return cmp.Or(json.Unmarshal([]byte(to), &o.Mail.To), json.Unmarshal([]byte(cc), &o.Mail.Cc), json.Unmarshal([]byte(bcc), &o.Mail.Bcc))
		})
	return out, err
}

// While a notice's letter waited its reader can have left, or lost sight of the record it names.
func (e *Engine) unseen(ctx context.Context, o *Outgoing) (string, error) {
	if !o.reader.Valid {
		return "", nil
	}
	var here bool
	if err := e.db.QueryRowContext(ctx, `SELECT gone_at IS NULL FROM _user WHERE id = ?`, o.reader).Scan(&here); err != nil {
		return "", err
	} else if !here {
		return "Not sent: its reader has left.", nil
	} else if !o.record.Valid {
		return "", nil
	}
	them, err := e.People(ctx, o.reader.Int64)
	if err != nil {
		return "", err
	}
	page, err := e.PageOf(ctx, them, o.record.Int64)
	if err != nil || page != "" {
		return "", err
	}
	return "Not sent: its reader can no longer open the record.", nil
}

func (e *Engine) refused(ctx context.Context, o *Outgoing) (bool, error) {
	for _, step := range e.sending {
		why, err := step(ctx, o)
		if err != nil {
			return false, err
		} else if why == "" {
			continue
		}
		if _, err := e.db.ExecContext(ctx, `UPDATE outbox SET state = 'failed', error = ? WHERE id = ?`, why, o.ID); err != nil {
			return false, err
		}
		if _, err := e.db.ExecContext(ctx, `UPDATE item SET delivery = 'failed' WHERE id = ?`, o.item); err != nil {
			return false, err
		}
		return true, e.untold(ctx, o)
	}
	return false, nil
}

func (e *Engine) sender(ctx context.Context, o *Outgoing) (Sender, *Box, error) {
	id, host, err := o.mailbox.Int64, false, error(nil)
	if id == 0 {
		id, host, err = e.goesBy(ctx, e.db, o.Purpose, o.user.Int64)
	}
	if err != nil || id == 0 && !host {
		return nil, nil, err
	}
	if host {
		return hosted{e}, nil, nil
	}
	b, err := e.BoxOf(ctx, id, "")
	if err != nil || b == nil {
		return nil, nil, err
	}
	box, err := e.OpenBox(ctx, b)
	if err == ErrReconnect {
		return nil, nil, nil
	}
	return box, b, err
}

var errOutside = Refusing(400, i18n.T("mail.outside", "Only a connected mailbox writes to an address outside {app}."))

type hosted struct{ e *Engine }

func (h hosted) Send(ctx context.Context, m Message) (string, error) {
	if ours, err := h.e.ours(ctx, m.To); err != nil {
		return "", err
	} else if !ours {
		return "", errOutside
	}
	Outward(ctx)
	return h.e.Host.Send(ctx, m)
}

func (e *Engine) dress(ctx context.Context, o *Outgoing, b *Box) error {
	m := &o.Mail
	m.Date = e.Now()
	if b == nil {
		m.ID, m.Headers["Auto-Submitted"] = e.letterID(o), "auto-generated"
	} else {
		var name string
		if err := e.db.QueryRowContext(ctx, `SELECT a.address, coalesce(nullif(a.name, ''), u.name, '') FROM mailbox_address a JOIN mailbox m ON m.id = a.mailbox_id LEFT JOIN _user u ON u.id = m.user_id
			WHERE m.id = ? ORDER BY a.address = ? DESC, `+MayWrite+` DESC, (m.kind = 'personal' OR ?) AND a.is_default DESC, a.address = m.address DESC LIMIT 1`, b.ID, o.from, b.System == "imap").Scan(&m.From, &name); err != nil {
			return err
		}
		m.ID, m.Name = e.letterID(o), cmp.Or(m.Name, name)
		if b.Kind != "personal" {
			m.Headers["X-Loop"], m.Headers["Auto-Submitted"] = b.Address, "no"
		}
	}
	var files []int64
	if err := json.Unmarshal([]byte(o.files), &files); err != nil {
		return err
	}
	for _, id := range files {
		f, _, err := e.FileRow(ctx, e.db, id)
		if err != nil {
			continue
		}
		m.Files = append(m.Files, Attachment{f.Name, f.Size, func() (io.ReadCloser, error) { return e.OpenFile(f) }})
	}
	if !o.item.Valid {
		return e.thread(ctx, o)
	}
	var ref string
	if err := e.db.QueryRowContext(ctx, `SELECT coalesce(ref, '') FROM item WHERE id = ?`, o.item).Scan(&ref); err != nil {
		return err
	}
	m.ID = cmp.Or(messageOf(ref), m.ID)
	return e.before(ctx, m, `SELECT substr(ref, 8) FROM item WHERE conversation_id = (SELECT conversation_id FROM item WHERE id = ?1) AND ref LIKE 'rfc822:%' AND id < ?1 ORDER BY id DESC LIMIT 10`, o.item)
}

// letterID is a letter's own, whichever try it goes at: one that may have gone can be looked for, and two copies told for one.
func (e *Engine) letterID(o *Outgoing) string {
	if o.ID == 0 {
		return MessageID(o.Mail.From)
	}
	mac := hmac.New(sha256.New, e.key)
	fmt.Fprint(mac, "letter ", o.ID, " ", o.at)
	_, domain, _ := strings.Cut(o.Mail.From, "@")
	return fmt.Sprintf("<%x@%s>", mac.Sum(nil)[:16], cmp.Or(domain, "mail.invalid"))
}

func (e *Engine) before(ctx context.Context, m *Message, query string, args ...any) error {
	err := Each(ctx, e.db, query, args, func(rows *sql.Rows) error {
		var id string
		err := rows.Scan(&id)
		m.References = append(m.References, id)
		return err
	})
	slices.Reverse(m.References)
	return err
}

func (e *Engine) went(ctx context.Context, o *Outgoing, went string, failed error) error {
	state, why, at := "sent", "", any(e.Stamp())
	if failed != nil {
		if state, why, at = "waiting", failed.Error(), nil; o.tries >= 4 || TurnedDown(failed) {
			state = "failed"
		}
	}
	if _, err := e.db.ExecContext(ctx, `UPDATE outbox SET state = ?, error = ?, sent_at = ?, body_html = '' WHERE id = ?`, state, why, at, o.ID); err != nil {
		return err
	}
	if state == "sent" {
		if _, err := e.db.ExecContext(ctx, `UPDATE notification SET mailed_at = ? WHERE id IN (`+Ints(append(o.told, o.notice.Int64))+`)`, at); err != nil {
			return err
		}
		if err := e.threaded(ctx, o, cmp.Or(went, o.Mail.ID)); err != nil {
			return err
		}
	}
	if !o.item.Valid {
		return nil
	}
	// The system may send it with a Message-ID of its own: that is what a reply names.
	if ref := MailRef(went); ref != "" && ref != MailRef(o.Mail.ID) {
		if _, err := e.db.ExecContext(ctx, `UPDATE item SET ref = ?1, ref_key = ?2, first_key = ref_key WHERE id = ?3 AND NOT EXISTS (SELECT 1 FROM item WHERE ref_key = ?2)`, ref, RefKey(ref), o.item); err != nil {
			return err
		}
	}
	if _, err := e.db.ExecContext(ctx, `UPDATE item SET delivery = ? WHERE id = ?`, state, o.item); err != nil {
		return err
	}
	e.Changed(Event{Object: "activity", ID: o.item.Int64})
	if state != "failed" {
		return nil
	}
	return e.untold(ctx, o)
}

// WritersHear has whoever wrote a letter of one of these purposes told when it could not be sent.
func (e *Engine) WritersHear(purposes ...string) { e.heard = append(e.heard, purposes...) }

func (e *Engine) untold(ctx context.Context, o *Outgoing) error {
	if !o.item.Valid || !o.user.Valid || !slices.Contains(e.heard, o.Purpose) {
		return nil
	}
	return e.Write(ctx, &Viewer{Admin: true, Through: "mail"}, func(w *Work) error {
		return w.Ring(o.user.Int64, "unsent", o.about, nil, fmt.Sprint("unsent:", o.ID, ":", o.tries), o.Mail.Subject)
	})
}
