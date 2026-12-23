package engine

import (
	"bufio"
	"cmp"
	"context"
	"database/sql"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"net/textproto"
	"strings"

	base "github.com/llocal-app/crm/base/engine"
)

// Delivery reports: the notice a mail system sends back when mail could not be delivered
// (RFC 3464), known by its structure alone, never by its words: a multipart/report of
// report-type delivery-status, whose message/delivery-status part names each recipient with
// its Action, and whose text/rfc822-headers or message/rfc822 part is the message it is about.
// One marks that message bounced, marks the address, and stops any sequence to it; it is never
// a case, held mail or a message in a conversation.

// report says a message is a delivery report, by its own Content-Type.
func report(m Message) bool {
	kind, params, err := mime.ParseMediaType(m.ContentType)
	return err == nil && kind == "multipart/report" && strings.EqualFold(params["report-type"], "delivery-status")
}

// failure is what a delivery report says: the addresses that failed, and the Message-ID of
// the message they failed for.
type failure struct {
	failed   []string
	original string
}

// readReport reads a delivery report's parts, as RFC 3464 lays them out.
func readReport(raw io.Reader) (*failure, error) {
	msg, err := mail.ReadMessage(io.LimitReader(raw, 4<<20))
	if err != nil {
		return nil, err
	}
	_, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil {
		return nil, err
	}
	f := &failure{}
	parts := multipart.NewReader(msg.Body, params["boundary"])
	for {
		part, err := parts.NextPart()
		if err == io.EOF {
			return f, nil
		} else if err != nil {
			return nil, err
		}
		kind, _, _ := mime.ParseMediaType(part.Header.Get("Content-Type"))
		switch kind {
		case "message/delivery-status", "message/global-delivery-status":
			// A block of fields for the message, then one for each recipient.
			fields := textproto.NewReader(bufio.NewReader(io.LimitReader(part, 64<<10)))
			for {
				block, err := fields.ReadMIMEHeader()
				if recipient := block.Get("Final-Recipient"); recipient != "" && strings.EqualFold(strings.TrimSpace(block.Get("Action")), "failed") {
					if _, address, ok := strings.Cut(recipient, ";"); ok {
						f.failed = append(f.failed, strings.ToLower(strings.Trim(strings.TrimSpace(address), "<>")))
					}
				}
				if err != nil {
					break
				}
			}
		case "text/rfc822-headers", "message/rfc822", "message/global-headers":
			if original, err := textproto.NewReader(bufio.NewReader(io.LimitReader(part, 256<<10))).ReadMIMEHeader(); err == nil || len(original) > 0 {
				f.original = strings.TrimSpace(original.Get("Message-Id"))
			}
		}
	}
}

// undelivered takes a delivery report read from a mailbox: the message it is about is marked
// bounced, each address that failed is marked and its sequences stop. A report that can't be
// read is let go: it is never anything else.
func (e *Engine) undelivered(ctx context.Context, b *supportBox, m Message) error {
	box, err := e.OpenBox(ctx, b.Box)
	if err != nil {
		return err
	}
	raw, err := box.Raw(ctx, cmp.Or(m.Key, m.ID))
	if err != nil {
		return nil
	}
	defer raw.Close()
	f, err := readReport(raw)
	if err != nil {
		return nil
	}
	if f.original != "" {
		r := base.MailRef(f.original)
		var item int64
		if err := e.DB().QueryRowContext(ctx, `UPDATE item SET delivery = 'bounced' WHERE (ref_key = ?1 AND ref = ?2 OR first_key = ?1) AND direction = 'out' RETURNING id`, base.RefKey(r), r).Scan(&item); err == nil {
			e.Changed(base.Event{Object: "activity", ID: item})
		} else if err != sql.ErrNoRows {
			return err
		}
	}
	for _, a := range f.failed {
		var people []int64
		if err := base.Each(ctx, e.DB(), `SELECT p.id FROM person p JOIN record r ON r.id = p.id WHERE p.email = ? AND r.deleted_at IS NULL`, []any{a}, func(rows *sql.Rows) error {
			var id int64
			err := rows.Scan(&id)
			people = append(people, id)
			return err
		}); err != nil {
			return err
		}
		for _, p := range people {
			if _, err := e.DB().ExecContext(ctx, `UPDATE person SET email_bounced_at = ? WHERE id = ?`, e.Stamp(), p); err != nil {
				return err
			}
			if err := e.stopFor(ctx, p, "bounced", 0); err != nil {
				return err
			}
		}
	}
	return nil
}
