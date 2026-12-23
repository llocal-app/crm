package engine

import (
	"context"
	"database/sql"
	"fmt"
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

// Practice connects a practice mailbox and calendar at the person's own address, which writes
// as the others too. For an Admin, as a support mailbox at the stand-in is.
func (e *Engine) Practice(ctx context.Context, v *base.Viewer, others ...string) (int64, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return 0, err
	}
	address := strings.ToLower(strings.TrimSpace(v.Email))
	if !base.EmailForm.MatchString(address) {
		return 0, refuse(409, "A practice mailbox takes your own address, and llocal hasn't said what it is.")
	}
	return e.Engine.Practice(ctx, v, "personal", address, others...)
}

// PracticeMail is a message made to arrive in a practice mailbox, as if someone outside had
// written it.
type PracticeMail struct {
	To      string `json:"to"` // the practice mailbox it arrives in, by any address of its own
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
	var kind, address string
	if err := e.DB().QueryRowContext(ctx, `SELECT m.id, m.kind, m.address FROM mailbox_address a JOIN mailbox m ON m.id = a.mailbox_id JOIN connection n ON n.id = m.connection_id JOIN integration g ON g.id = n.integration_id
		WHERE a.address = ? AND g.kind = 'standin' AND m.is_active = 1 AND n.state = 'connected'`, m.To).Scan(&box, &kind, &address); err != nil {
		return base.CmpErr(base.Ignore(err, sql.ErrNoRows), &base.Error{Status: 400, Fields: []base.FieldError{{Field: "to", Text: "Mail is made to arrive only in a practice mailbox."}}})
	}
	if !base.EmailForm.MatchString(m.From) || len(m.From) > 254 || len(m.Name) > 255 || len(m.Subject) > 255 || len(m.Text) > 64<<10 {
		return &base.Error{Status: 400, Fields: []base.FieldError{{Field: "from", Text: "It is from an email address, with a subject of 255 characters and 64 KB of text at most."}}}
	}
	out := Message{ID: base.MessageID(m.From), From: m.From, Name: m.Name, To: []string{m.To}, Subject: m.Subject, Text: m.Text, Date: e.Now()}
	if m.ReplyTo != 0 {
		var ref sql.NullString
		if !e.Hears(ctx, v, m.ReplyTo) || e.DB().QueryRowContext(ctx, `SELECT ref FROM item WHERE id = ? AND kind = 'email'`, m.ReplyTo).Scan(&ref) != nil || !ref.Valid {
			return &base.Error{Status: 400, Fields: []base.FieldError{{Field: "reply_to", Text: "It answers a message in a mail thread you can read."}}}
		}
		out.InReplyTo = strings.TrimPrefix(ref.String, "rfc822:")
		out.References = []string{out.InReplyTo}
	}
	e.StandIn.Deliver(address, out)
	return e.soon(ctx, map[string]string{"personal": "sync_mail", "support": "fetch_mail"}[kind], fmt.Sprint(box))
}
