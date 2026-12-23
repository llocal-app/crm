package engine

import (
	"context"
	"database/sql"
	"encoding/json"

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

func (e *Engine) sendsAs(ctx context.Context, mailbox int64) ([]SendsAs, error) {
	out := []SendsAs{}
	err := Each(ctx, e.db, `SELECT a.address, coalesce(nullif(a.name, ''), u.name, ''), a.is_default, a.server IS NOT NULL, a.error FROM mailbox_address a JOIN mailbox m ON m.id = a.mailbox_id LEFT JOIN _user u ON u.id = m.user_id
		WHERE a.mailbox_id = ? ORDER BY a.is_default DESC, a.address`, []any{mailbox}, func(rows *sql.Rows) error {
		var s SendsAs
		err := rows.Scan(&s.Address, &s.Name, &s.Default, &s.Own, &s.Error)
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
	return nil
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
