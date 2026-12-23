package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

// Writer is an address a person writes as, and the system of the mailbox it goes through.
type Writer struct {
	base.SendsAs
	System string `json:"system"`
	box    int64
}

// writers are the addresses a person may write as, of every mailbox of theirs. The first is the
// one a message goes from: the one asked for; for an answer, the one that was written to; else
// what their first mailbox writes from by itself.
func (e *Engine) writers(ctx context.Context, v *base.Viewer, d Draft) ([]Writer, error) {
	out := []Writer{}
	if err := base.Each(ctx, e.DB(), `SELECT m.id, g.kind, a.address, coalesce(nullif(a.name, ''), ?2), a.is_default FROM mailbox_address a JOIN mailbox m ON m.id = a.mailbox_id
		JOIN connection n ON n.id = m.connection_id JOIN integration g ON g.id = n.integration_id WHERE m.kind = 'personal' AND m.user_id = ?1 AND m.is_active = 1 AND n.state = 'connected' AND `+base.MayWrite+`
		ORDER BY a.address = lower(?3) DESC, EXISTS (SELECT 1 FROM participant p JOIN endpoint ep ON ep.id = p.endpoint_id WHERE p.item_id = ?4 AND ep.address = a.address) DESC, m.id, a.is_default DESC, a.address`,
		[]any{v.ID, v.Name, d.From, d.ReplyTo}, func(rows *sql.Rows) error {
			var w Writer
			err := rows.Scan(&w.box, &w.System, &w.Address, &w.Name, &w.Default)
			out = append(out, w)
			return err
		}); err != nil {
		return nil, err
	}
	if d.From != "" && (len(out) == 0 || !strings.EqualFold(out[0].Address, d.From)) {
		return nil, base.RefusingOn("from", i18n.T("mail.from", "{address} isn’t an address your mailbox may write as.", "address", d.From))
	}
	return out, nil
}

// KeepStrangers sets which mail a person's own mailbox keeps of people the CRM doesn't know: all of
// it for nil, else what is to or from one of these. What that leaves out goes from their From outside
// list at once; what the choice before left out is read back.
func (e *Engine) KeepStrangers(ctx context.Context, v *base.Viewer, mailbox int64, only []string) error {
	if v == nil || v.ID == 0 {
		return base.Refusing(403, i18n.T("capture.sign_in_change", "Sign in to change what is captured."))
	}
	var kept any
	if only != nil {
		list, bad := patterns(only, "only")
		if bad != nil {
			return bad
		}
		raw, _ := json.Marshal(list)
		only, kept = list, string(raw)
	}
	err := e.write(ctx, v, func(w *work) error {
		var was sql.NullString
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT strangers FROM mailbox WHERE id = ? AND kind = 'personal' AND user_id = ?`, mailbox, v.ID).Scan(&was); err != nil {
			return base.CmpErr(base.Ignore(err, sql.ErrNoRows), base.Refusing(404, i18n.T("capture.no_mailbox", "That isn’t a mailbox of yours.")))
		}
		if err := w.Exec(`UPDATE mailbox SET strangers = ? WHERE id = ?`, kept, mailbox); err != nil {
			return err
		}
		if was.Valid {
			if err := w.readBack(mailbox); err != nil {
				return err
			}
		}
		w.Events = append(w.Events, base.Event{Object: "connection", ID: 0}, base.Event{Object: "unfiled", ID: v.ID})
		if only == nil {
			return nil
		}
		var out []int64
		if err := base.Each(w.Ctx, w.Tx, `SELECT i.id, (SELECT json_group_array(a) FROM (SELECT ep.address AS a FROM item x JOIN participant p ON p.item_id = x.id JOIN endpoint ep ON ep.id = p.endpoint_id WHERE x.conversation_id = c.id
			UNION SELECT created_through FROM item WHERE conversation_id = c.id)) FROM item i JOIN conversation c ON c.id = i.conversation_id
			WHERE i.mailbox_id = ? AND i.delivery IS NULL AND c.kind = 'email' AND c.private_user_id = ? AND NOT EXISTS (SELECT 1 FROM conversation_link WHERE conversation_id = c.id)`,
			[]any{mailbox, v.ID}, func(rows *sql.Rows) error {
				var item int64
				var raw string
				err := rows.Scan(&item, &raw)
				var on []string
				json.Unmarshal([]byte(raw), &on)
				if !among(only, on...) {
					out = append(out, item)
				}
				return err
			}); err != nil {
			return err
		}
		return w.forget(base.Ints(out))
	})
	if err != nil {
		return err
	}
	return e.soon(ctx, "sync_mail", fmt.Sprint(mailbox))
}

// writesAs is an address a mailbox comes to write as: where only some strangers' mail is kept, what comes to its domain is.
func (w *work) writesAs(mailbox int64, address string) error {
	_, domain, _ := strings.Cut(address, "@")
	var raw sql.NullString
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT strangers FROM mailbox WHERE id = ?`, mailbox).Scan(&raw); err != nil || !raw.Valid {
		return err
	}
	only := []string{}
	json.Unmarshal([]byte(raw.String), &only)
	if among(only, address) {
		return nil
	}
	add := "*@" + domain
	if slices.Contains(base.FreeMailDomains, domain) {
		add = address
	}
	listed, _ := json.Marshal(append(only, add))
	if err := w.Exec(`UPDATE mailbox SET strangers = ? WHERE id = ?`, string(listed), mailbox); err != nil {
		return err
	}
	if err := w.readBack(mailbox); err != nil {
		return err
	}
	return w.e.Queue(w.Ctx, w.Tx, "sync_mail", fmt.Sprint(mailbox), w.e.Now())
}

// readBack has a mailbox read back again as a first sync does.
func (w *work) readBack(mailbox int64) error {
	now := w.e.Now().UTC()
	if err := w.Exec(`UPDATE mailbox SET filled_back_to_at = ?2, fill_back_to_at = strftime('%Y-%m-%dT%H:%M:%SZ', ?2, '-' || (SELECT mail_days FROM company) || ' days') WHERE id = ?1`,
		mailbox, now.Add(time.Minute).Format(base.Stamp)); err != nil {
		return err
	}
	return w.Exec(`UPDATE connection SET sync_position = '' WHERE id = (SELECT connection_id FROM mailbox WHERE id = ?)`, mailbox)
}
