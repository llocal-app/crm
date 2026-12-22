package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"time"
)

type Sender interface {
	Send(ctx context.Context, m Message) (string, error)
}

type Road string

const (
	ByOwnBox    Road = "own"
	ByNoticeBox Road = "notices"
	BySharedBox Road = "shared"
)

type Outgoing struct {
	ID                                  int64
	Purpose                             string
	Mail                                Message
	tries                               int
	files                               string
	mailbox, user, item, reader, record sql.NullInt64
}

func (e *Engine) Roads(purpose string, by ...Road) { e.roads[purpose] = by }

func (e *Engine) Sending(step func(context.Context, *Outgoing) (refused string, err error)) {
	e.sending = append(e.sending, step)
}

func (e *Engine) Post(ctx context.Context, q Queryer, purpose string, l Letter) error {
	_, err := q.ExecContext(ctx, `INSERT INTO outbox (purpose, user_id, to_addresses, subject, body, notification_id, created_at, send_at) VALUES (?, ?, json_array(?), ?, ?, ?, ?7, ?7)`,
		purpose, NullID(l.From), l.To, l.Subject, l.Body, NullID(l.Notice), e.Stamp())
	return err
}

func (e *Engine) mail() {
	e.mailSystems()
	e.Sending(e.unseen)
	e.Repeat("send_mail", e.sendMail, e.In(time.Minute))
}

func (e *Engine) sendMail(ctx context.Context, j *Job) error {
	j.Next = e.Now().Add(time.Minute)
	waiting, err := e.outgoing(ctx)
	if err != nil {
		return err
	}
	for _, o := range waiting {
		if refused, err := e.refused(ctx, o); err != nil {
			return err
		} else if refused {
			continue
		}
		road, box, err := e.sender(ctx, o)
		if err != nil {
			return err
		} else if road == nil {
			continue
		}
		if err := e.dress(ctx, o, box); err != nil {
			return err
		}
		went, err := road.Send(ctx, o.Mail)
		var wait *RateLimited
		if errors.As(err, &wait) {
			j.Next = e.Now().Add(wait.After)
			return nil
		}
		if err := e.went(ctx, o, went, err); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) outgoing(ctx context.Context) ([]*Outgoing, error) {
	var out []*Outgoing
	err := Each(ctx, e.db, `SELECT o.id, o.tries, o.purpose, o.mailbox_id, o.user_id, o.item_id, o.to_addresses, o.cc_addresses, o.bcc_addresses, o.subject, o.body, o.file_ids, coalesce(o.reply_to_ref, ''),
		n.user_id, n.record_id FROM outbox o LEFT JOIN notification n ON n.id = o.notification_id WHERE o.state = 'waiting' AND o.send_at <= ? ORDER BY o.send_at, o.id LIMIT 50`,
		[]any{e.Stamp()}, func(rows *sql.Rows) error {
			o := &Outgoing{Mail: Message{Headers: map[string]string{}}}
			var to, cc, bcc string
			if err := rows.Scan(&o.ID, &o.tries, &o.Purpose, &o.mailbox, &o.user, &o.item, &to, &cc, &bcc, &o.Mail.Subject, &o.Mail.Text, &o.files, &o.Mail.InReplyTo, &o.reader, &o.record); err != nil {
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
		_, err = e.db.ExecContext(ctx, `UPDATE item SET delivery = 'failed' WHERE id = ?`, o.item)
		return true, err
	}
	return false, nil
}

func (e *Engine) sender(ctx context.Context, o *Outgoing) (Sender, *Box, error) {
	id, roads := o.mailbox, e.roads[o.Purpose]
	if roads == nil {
		roads = []Road{BySharedBox}
	}
	for _, road := range roads {
		if id.Valid {
			break
		}
		if err := Ignore(e.db.QueryRowContext(ctx, `SELECT m.id FROM mailbox m JOIN connection n ON n.id = m.connection_id WHERE m.is_active = 1 AND n.state = 'connected'
			AND CASE ?1 WHEN 'own' THEN m.kind = 'personal' AND m.user_id = ?2 WHEN 'notices' THEN m.id = (SELECT notice_mailbox_id FROM company) ELSE m.kind = 'support' END ORDER BY m.id LIMIT 1`,
			string(road), o.user).Scan(&id), sql.ErrNoRows); err != nil {
			return nil, nil, err
		}
	}
	if !id.Valid {
		return nil, nil, nil
	}
	b, err := e.BoxOf(ctx, id.Int64, "")
	if err != nil || b == nil {
		return nil, nil, err
	}
	box, err := e.OpenBox(ctx, b)
	if err == ErrReconnect {
		return nil, nil, nil
	}
	return box, b, err
}

func (e *Engine) dress(ctx context.Context, o *Outgoing, b *Box) error {
	m := &o.Mail
	m.ID, m.From, m.Date = MessageID(b.Address), b.Address, e.Now()
	if b.Kind != "personal" {
		m.Headers["X-Loop"], m.Headers["Auto-Submitted"] = b.Address, "no"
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
		if state, why, at = "waiting", failed.Error(), nil; o.tries >= 4 || failed == ErrReconnect {
			state = "failed"
		}
	}
	if _, err := e.db.ExecContext(ctx, `UPDATE outbox SET state = ?, tries = tries + 1, error = ?, sent_at = ?, body_html = '' WHERE id = ?`, state, why, at, o.ID); err != nil {
		return err
	}
	if state == "sent" {
		if _, err := e.db.ExecContext(ctx, `UPDATE notification SET mailed_at = ? WHERE id = (SELECT notification_id FROM outbox WHERE id = ?)`, at, o.ID); err != nil {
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
		if _, err := e.db.ExecContext(ctx, `UPDATE item SET ref = ?1, ref_key = ?2 WHERE id = ?3 AND NOT EXISTS (SELECT 1 FROM item WHERE ref_key = ?2)`, ref, RefKey(ref), o.item); err != nil {
			return err
		}
	}
	if _, err := e.db.ExecContext(ctx, `UPDATE item SET delivery = ? WHERE id = ?`, state, o.item); err != nil {
		return err
	}
	e.Changed(Event{Object: "activity", ID: o.item.Int64})
	return nil
}
