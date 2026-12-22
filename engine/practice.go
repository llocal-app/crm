package engine

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	base "github.com/llocal-app/crm/base/engine"
)

// A practice mailbox: a person's own mailbox and calendar at the stand-in, for trying mail
// out before the company's Google or Microsoft app is set up. What is written through it is
// kept on its record and goes to nobody; what is made to arrive in it is read as any mail is.

// soon makes a job that is waiting its turn due now, so the page's next request for due work
// does it: mail just written goes, mail just arrived is read.
func (e *Engine) soon(ctx context.Context, kind, about string) error {
	if err := e.Queue(ctx, e.DB(), kind, about, e.Now()); err != nil {
		return err
	}
	_, err := e.DB().ExecContext(ctx, `UPDATE job SET run_at = ?1 WHERE kind = ?2 AND about = ?3 AND failed_at IS NULL AND run_at > ?1 AND lease_ends_at IS NULL`, e.Stamp(), kind, about)
	return err
}

// Practice connects a practice mailbox and calendar at the person's own address. For an
// Admin, as a support mailbox at the stand-in is.
func (e *Engine) Practice(ctx context.Context, v *base.Viewer) (int64, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return 0, err
	}
	address := strings.ToLower(strings.TrimSpace(v.Email))
	if !base.EmailForm.MatchString(address) {
		return 0, base.Refuse(409, "A practice mailbox takes your own address, and llocal hasn't said what it is.")
	}
	var connection int64
	err := e.write(ctx, v, func(w *work) error {
		var integration, box int64
		if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO integration (kind, state, created_at, created_by, updated_at) VALUES ('standin', 'ready', ?1, ?2, ?1)
			ON CONFLICT (kind) DO UPDATE SET updated_at = excluded.updated_at RETURNING id`, w.Now, w.Me()).Scan(&integration); err != nil {
			return err
		}
		if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO connection (integration_id, user_id, account, granted, connected_at) VALUES (?, ?, ?, 'mail calendar', ?)
			ON CONFLICT (integration_id, account) WHERE state <> 'disconnected' DO UPDATE SET state = 'connected', error = '' RETURNING id`, integration, v.ID, address, w.Now).Scan(&connection); err != nil {
			return err
		}
		err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO mailbox (connection_id, address, kind, user_id) VALUES (?, ?, 'personal', ?)
			ON CONFLICT (address) DO UPDATE SET connection_id = excluded.connection_id, is_active = 1, failures = 0, error = '' WHERE mailbox.kind = 'personal' AND mailbox.user_id = excluded.user_id
			RETURNING id`, connection, address, v.ID).Scan(&box)
		if err == sql.ErrNoRows {
			return base.Refuse(409, "%s is connected already, by someone else or as another kind of mailbox.", address)
		} else if err != nil {
			return err
		}
		_, domain, _ := strings.Cut(address, "@")
		if err := w.Exec(`INSERT INTO company_domain (domain) SELECT ? WHERE ? = 1 ON CONFLICT DO NOTHING`, domain, !slices.Contains(base.FreeMailDomains, domain)); err != nil {
			return err
		}
		for _, kind := range []string{"sync_mail", "sync_calendar"} {
			if err := e.Queue(w.Ctx, w.Tx, kind, fmt.Sprint(box), e.Now()); err != nil {
				return err
			}
		}
		w.Events = append(w.Events, base.Event{Object: "connection", ID: 0})
		return w.Audit("connection", "made", address, map[string]any{"system": "standin", "mailbox": "personal"})
	})
	if err != nil {
		return 0, err
	}
	return connection, e.Load(ctx)
}

// PracticeMail is a message made to arrive in a practice mailbox, as if someone outside had
// written it.
type PracticeMail struct {
	To      string `json:"to"` // the practice mailbox it arrives in
	From    string `json:"from"`
	Name    string `json:"name"`
	Subject string `json:"subject"`
	Text    string `json:"text"`
	ReplyTo int64  `json:"reply_to"` // a message here that it answers, in its thread
}

// Arrive has a message arrive in a practice mailbox. For an Admin; never in a mailbox at
// Google or Microsoft, which only their own senders reach.
func (e *Engine) Arrive(ctx context.Context, v *base.Viewer, m PracticeMail) error {
	if err := base.OnlyAdmin(v); err != nil {
		return err
	}
	m.To, m.From = strings.ToLower(strings.TrimSpace(m.To)), strings.ToLower(strings.TrimSpace(m.From))
	var box int64
	var kind string
	if err := e.DB().QueryRowContext(ctx, `SELECT m.id, m.kind FROM mailbox m JOIN connection n ON n.id = m.connection_id JOIN integration g ON g.id = n.integration_id
		WHERE m.address = ? AND g.kind = 'standin' AND m.is_active = 1 AND n.state = 'connected'`, m.To).Scan(&box, &kind); err != nil {
		return base.CmpErr(base.Ignore(err, sql.ErrNoRows), &base.Error{Status: 400, Fields: []base.FieldError{{Field: "to", Text: "Mail is made to arrive only in a practice mailbox."}}})
	}
	if !base.EmailForm.MatchString(m.From) || len(m.From) > 254 || len(m.Name) > 255 || len(m.Subject) > 255 || len(m.Text) > 64<<10 {
		return &base.Error{Status: 400, Fields: []base.FieldError{{Field: "from", Text: "It is from an email address, with a subject of 255 characters and 64 KB of text at most."}}}
	}
	out := Message{ID: messageID(m.From), From: m.From, Name: m.Name, To: []string{m.To}, Subject: m.Subject, Text: m.Text, Date: e.Now()}
	if m.ReplyTo != 0 {
		var ref sql.NullString
		if !e.Hears(ctx, v, m.ReplyTo) || e.DB().QueryRowContext(ctx, `SELECT ref FROM item WHERE id = ? AND kind = 'email'`, m.ReplyTo).Scan(&ref) != nil || !ref.Valid {
			return &base.Error{Status: 400, Fields: []base.FieldError{{Field: "reply_to", Text: "It answers a message in a mail thread you can read."}}}
		}
		out.InReplyTo = strings.TrimPrefix(ref.String, "rfc822:")
		out.References = []string{out.InReplyTo}
	}
	e.StandIn.Deliver(m.To, out)
	return e.soon(ctx, map[string]string{"personal": "sync_mail", "support": "fetch_mail"}[kind], fmt.Sprint(box))
}
