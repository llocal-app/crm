package engine

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

// Keys for machines: an Admin makes one for a named machine (Zapier, a warehouse system, a
// company's own code) with one of the CRM's roles. It is shown once and only its hash is
// kept. A request with it is that machine, with that role's access and no person's: what it
// writes is marked in history as it, and the records it makes are its maker's unless they
// name another owner. Revoked, it stops at once.

// MachineKey is a key for a machine, as Setup shows it: never the key itself.
type MachineKey struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	Role      string  `json:"role"`
	Hint      string  `json:"hint"` // its last four characters
	CreatedAt string  `json:"created_at"`
	By        *string `json:"created_by.name"`
	UsedAt    *string `json:"used_at"`
}

// keyPrefix starts every key, so one pasted somewhere it shouldn't be is known for what it is.
const keyPrefix = "crm_"

// Keys are the keys for machines not revoked, by name. For an Admin.
func (e *Engine) Keys(ctx context.Context, v *Viewer) ([]MachineKey, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	out := []MachineKey{}
	err := Each(ctx, e.db, `SELECT k.id, k.name, k.role, k.hint, k.created_at, u.name, k.used_at FROM machine_key k LEFT JOIN _user u ON u.id = k.created_by
		WHERE k.revoked_at IS NULL ORDER BY k.name COLLATE NOCASE`, nil, func(rows *sql.Rows) error {
		var k MachineKey
		err := rows.Scan(&k.ID, &k.Name, &k.Role, &k.Hint, &k.CreatedAt, &k.By, &k.UsedAt)
		out = append(out, k)
		return err
	})
	return out, err
}

// MakeKey makes a key for a named machine with one of the CRM's roles, and answers it, shown
// this once. For an Admin.
func (e *Engine) MakeKey(ctx context.Context, v *Viewer, name, role string) (id int64, key string, err error) {
	if err := OnlyAdmin(v); err != nil {
		return 0, "", err
	}
	var bad []FieldError
	if name = strings.TrimSpace(name); name == "" || len(name) > 120 {
		bad = append(bad, FieldError{"name", i18n.T("key.name", "Name the machine that uses it, in 120 characters at most.").String()})
	}
	if role != "admin" && !slices.Contains(e.Catalog().roles, role) {
		bad = append(bad, FieldError{"role", i18n.T("key.role", "Pick the role whose access it has.").String()})
	}
	if len(bad) > 0 {
		return 0, "", &Error{Status: 400, Fields: bad}
	}
	key = keyPrefix + newToken()
	err = e.Write(ctx, v, func(w *Work) error {
		res, err := w.Tx.ExecContext(w.Ctx, `INSERT INTO machine_key (name, role, hash, hint, created_at, created_by) VALUES (?, ?, ?, ?, ?, ?)`,
			name, role, hashed(key), key[len(key)-4:], w.Now, w.Me())
		if err != nil && strings.Contains(err.Error(), "UNIQUE") {
			return RefusingOn("name", i18n.T("key.taken", "Another key has this name."))
		} else if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		return w.Audit("key", "made", name, map[string]string{"role": role})
	})
	return id, key, err
}

// RevokeKey stops a key at once: a machine that sends it is refused from then on. For an Admin.
func (e *Engine) RevokeKey(ctx context.Context, v *Viewer, id int64) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	return e.Write(ctx, v, func(w *Work) error {
		var name string
		if err := w.Tx.QueryRowContext(w.Ctx, `UPDATE machine_key SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL RETURNING name`, w.Now, id).Scan(&name); err != nil {
			return CmpErr(Ignore(err, sql.ErrNoRows), Refusing(404, i18n.T("key.none", "There’s no such key.")))
		}
		return w.Audit("key", "removed", name, map[string]any{})
	})
}

// Holder is the machine a key is, as the engine knows a viewer: its role, its name in
// history, whose the records it makes are. A key that isn't one, or was revoked, is refused.
// Its use is noted at most once an hour, so a machine that only reads hardly writes.
func (e *Engine) Holder(ctx context.Context, key string) (*Viewer, int64, error) {
	var id, by int64
	var name, role string
	var used sql.NullString
	err := e.db.QueryRowContext(ctx, `SELECT id, name, role, coalesce(created_by, 0), used_at FROM machine_key WHERE hash = ? AND revoked_at IS NULL`, hashed(key)).Scan(&id, &name, &role, &by, &used)
	if err == sql.ErrNoRows || !strings.HasPrefix(key, keyPrefix) {
		return nil, 0, Refusing(401, i18n.T("key.refused", "That key isn’t one of this CRM’s, or it was revoked."))
	} else if err != nil {
		return nil, 0, err
	}
	if at, _ := time.Parse(Stamp, used.String); e.Now().Sub(at) >= time.Hour {
		if _, err := e.db.ExecContext(ctx, `UPDATE machine_key SET used_at = ? WHERE id = ?`, e.Stamp(), id); err != nil {
			return nil, 0, err
		}
	}
	return asMachine("API: "+name, role, by), id, nil
}
