package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
)

// SendsAs is an address a mailbox may write as, with the name that goes beside it.
type SendsAs struct {
	Address string `json:"address"`
	Name    string `json:"name"`
	Default bool   `json:"is_default"`
	Own     bool   `json:"own_server,omitempty"` // it goes out through a server of its own
	Error   string `json:"error,omitempty"`
}

// MayWrite is whether a letter can go from a mailbox's address a: nothing was wrong with it when last one did, and the key
// of its own server, if it has one, is here.
const MayWrite = `(a.error = '' AND a.server IS NOT x'')`

// Writes is told of each address a mailbox comes to write as.
func (e *Engine) Writes(step func(w *Work, mailbox int64, address string) error) {
	e.writes = append(e.writes, step)
}

func (w *Work) nowWrites(mailbox int64, address string) error {
	for _, step := range w.e.writes {
		if err := step(w, mailbox, address); err != nil {
			return err
		}
	}
	return nil
}

// fromAnother stops an address its mail host puts another in place of: a letter would go on showing its reader that one.
func (e *Engine) fromAnother(ctx context.Context, b *Box, m Message) error {
	was, err := ParseAddress(m.WrittenFrom)
	if !m.Sent || m.WrittenFrom == "" || err != nil || strings.EqualFold(was.Address, m.sender()) {
		return nil
	}
	return e.Write(ctx, &Viewer{Admin: true, Through: "mail"}, func(w *Work) error {
		address := strings.ToLower(was.Address)
		res, err := w.Tx.ExecContext(w.Ctx, `UPDATE mailbox_address SET error = ? WHERE mailbox_id = ? AND address = ? AND error = '' AND server IS NULL`,
			i18n.T("mail.from_another", "Gmail sent it from {other} instead. Add it in Gmail under Send mail as, then here again.", "other", m.sender()).In(w.C.Company.Language), b.ID, address)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		w.Events = append(w.Events, Event{Object: "connection", ID: 0})
		var user int64
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT user_id FROM connection WHERE id = ?`, b.Connection).Scan(&user); err != nil {
			return err
		}
		return w.Ring(user, "from_another", nil, nil, "", address)
	})
}

func (e *Engine) sendsAs(ctx context.Context, mailbox int64) ([]SendsAs, error) {
	out := []SendsAs{}
	err := Each(ctx, e.db, `SELECT a.address, coalesce(nullif(a.name, ''), u.name, ''), a.is_default, a.server IS NOT NULL, a.error, a.server IS x'' FROM mailbox_address a JOIN mailbox m ON m.id = a.mailbox_id LEFT JOIN _user u ON u.id = m.user_id
		WHERE a.mailbox_id = ? ORDER BY a.is_default DESC, a.address`, []any{mailbox}, func(rows *sql.Rows) error {
		var s SendsAs
		var forgotten bool
		err := rows.Scan(&s.Address, &s.Name, &s.Default, &s.Own, &s.Error, &forgotten)
		if forgotten {
			s.Error = i18n.T("mail.key_again", "The key of its own server went as the mailbox was disconnected: add it again.").String()
		}
		out = append(out, s)
		return err
	})
	return out, err
}

// readAddresses asks for them at each pass: one just added there is looked for here at once.
func (e *Engine) readAddresses(ctx context.Context, b *Box, box Mailbox) error {
	s, ok := box.(interface {
		sendsAs(context.Context) ([]SendsAs, error)
	})
	if !ok {
		return nil
	}
	got, err := s.sendsAs(ctx)
	if err != nil || len(got) == 0 {
		return Ignore(err, ErrGone)
	}
	listed, _ := json.Marshal(got)
	var more []string
	if err := Each(ctx, e.db, `SELECT value ->> 'address' FROM json_each(?2) WHERE value ->> 'address' NOT IN (SELECT address FROM mailbox_address WHERE mailbox_id = ?1)`, []any{b.ID, string(listed)}, func(rows *sql.Rows) error {
		more = append(more, "")
		return rows.Scan(&more[len(more)-1])
	}); err != nil {
		return err
	}
	changed := int64(0)
	for _, q := range []string{`DELETE FROM mailbox_address WHERE mailbox_id = ?1 AND address NOT IN (SELECT value ->> 'address' FROM json_each(?2))`,
		`INSERT INTO mailbox_address (mailbox_id, address, name, is_default) SELECT ?1, value ->> 'address', value ->> 'name', value ->> 'is_default' FROM json_each(?2) WHERE true
		ON CONFLICT DO UPDATE SET name = excluded.name, is_default = excluded.is_default WHERE name <> excluded.name OR is_default <> excluded.is_default`} {
		res, err := e.db.ExecContext(ctx, q, b.ID, string(listed))
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		changed += n
	}
	if changed > 0 {
		e.Changed(Event{Object: "connection", ID: 0})
	}
	if len(more) == 0 || len(e.writes) == 0 {
		return nil
	}
	return e.Write(ctx, &Viewer{ID: b.User.Int64, Admin: true, Through: "mail"}, func(w *Work) error {
		for _, address := range more {
			if err := w.nowWrites(b.ID, address); err != nil {
				return err
			}
		}
		return nil
	})
}

func (e *Engine) disowned(ctx context.Context, o *Outgoing) (string, error) {
	if o.from == "" {
		return "", nil
	}
	err := e.Exists(ctx, e.db, `SELECT 1 FROM mailbox_address WHERE mailbox_id = ? AND address = ?`, o.mailbox, o.from)
	if err == sql.ErrNoRows {
		return i18n.T("mail.disowned", "Not sent: its mailbox may no longer write as {address}.", "address", o.from).String(), nil
	}
	return "", err
}
