package engine

import (
	"context"
	"crypto/ecdh"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"slices"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/base/push"
)

// Device is a browser somebody is told on with the app's pages closed.
type Device struct {
	ID      int64  `json:"id"`
	Browser string `json:"browser"`
	System  string `json:"system"`
	IsApp   bool   `json:"is_app"`
	IsLost  bool   `json:"is_lost"` // its maker knows it no more, until the app is opened there
	SeenAt  string `json:"seen_at"`
}

// Subscribed is a browser as it says of itself, each time the app is opened there.
type Subscribed struct {
	Address string
	Key     []byte
	Secret  []byte
	Session string
	Device
	Asked bool // somebody pressed for it just now
}

// Saved is what became of it: ID is 0 where the person has removed it since, and Again says that its maker knows this
// subscription no more, so it makes another.
type Saved struct {
	ID    int64    `json:"id"`
	Again bool     `json:"again,omitempty"`
	There []string `json:"there"` // the topics that are still news
}

const devicesMost = 20

func (e *Engine) SaveDevice(ctx context.Context, v *Viewer, s Subscribed) (Saved, error) {
	out := Saved{There: []string{}}
	if _, err := ecdh.P256().NewPublicKey(s.Key); err != nil || len(s.Secret) != 16 || !push.Known(s.Address) {
		return out, Refusing(400, i18n.T("push.unknown", "This browser’s notifications don’t come by a maker {app} knows: Apple, Google, Microsoft or Mozilla."))
	}
	if !v.Present() || s.Session == "" {
		return out, Refusing(http.StatusForbidden, i18n.T("push.whose", "Only somebody signed in at a browser is told there."))
	}
	err := e.Atomic(ctx, v, func(ctx context.Context, tx *sql.Tx) error {
		var state, address string
		err := tx.QueryRowContext(ctx, `SELECT id, state, address FROM push_device WHERE user_id = ?1 AND (id = ?2 OR address = ?3) ORDER BY id = ?2 DESC`, v.ID, s.ID, s.Address).Scan(&out.ID, &state, &address)
		switch {
		case err != nil && !errors.Is(err, sql.ErrNoRows):
			return err
		case state == "removed" && !s.Asked:
			_, err := tx.ExecContext(ctx, `DELETE FROM push_device WHERE id = ?`, out.ID)
			out.ID = 0
			return err
		case state == "lost" && address == s.Address:
			out.Again = true
			return nil
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM push_device WHERE address = ? AND id <> ?`, s.Address, out.ID); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO push_device (id, user_id, session, address, public_key, auth, browser, system_name, is_app, seen_at) VALUES (nullif(?, 0), ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET session = excluded.session, address = excluded.address, public_key = excluded.public_key, auth = excluded.auth, browser = excluded.browser, system_name = excluded.system_name, is_app = excluded.is_app,
			state = 'on', seen_at = excluded.seen_at RETURNING id`, out.ID, v.ID, s.Session, s.Address, s.Key, s.Secret, s.Browser, s.System, s.IsApp, e.Stamp()).Scan(&out.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM push_device WHERE user_id = ?1 AND id NOT IN (SELECT id FROM push_device WHERE user_id = ?1 ORDER BY seen_at DESC, id DESC LIMIT ?2)`, v.ID, devicesMost); err != nil {
			return err
		}
		return Each(ctx, tx, `SELECT topic FROM push WHERE device_id = ? AND say NOT LIKE '{"back"%'`, []any{out.ID}, func(rows *sql.Rows) error {
			var topic string
			err := rows.Scan(&topic)
			out.There = append(out.There, topic)
			return err
		})
	})
	return out, err
}

func (e *Engine) Devices(ctx context.Context, v *Viewer) ([]Device, error) {
	out := []Device{}
	err := Each(ctx, e.db, `SELECT id, browser, system_name, is_app, state = 'lost', seen_at FROM push_device WHERE user_id = ? AND state <> 'removed' ORDER BY seen_at DESC, id DESC`, []any{v.Self()}, func(rows *sql.Rows) error {
		var d Device
		err := rows.Scan(&d.ID, &d.Browser, &d.System, &d.IsApp, &d.IsLost, &d.SeenAt)
		out = append(out, d)
		return err
	})
	return out, err
}

// RemoveDevice keeps its row until the browser hears of it, or it would save itself again.
func (e *Engine) RemoveDevice(ctx context.Context, v *Viewer, id int64) error {
	return e.Atomic(ctx, v, func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE push_device SET state = 'removed' WHERE id = ? AND user_id = ?`, id, v.Self()); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM push WHERE device_id IN (SELECT id FROM push_device WHERE id = ? AND state = 'removed')`, id)
		return err
	})
}

// EndDevices is for sign-ins that ended.
func (e *Engine) EndDevices(ctx context.Context, sessions []string) error {
	all, _ := json.Marshal(sessions)
	_, err := e.db.ExecContext(ctx, `DELETE FROM push_device WHERE session IN (SELECT value FROM json_each(?))`, string(all))
	return err
}

// PushKey is the public half of what the app signs with, made the first time it is asked for. With another seal key it is
// made anew, and each browser subscribes again as the app is opened there.
func (e *Engine) PushKey(ctx context.Context) (string, error) {
	key, err := e.pushKey(ctx)
	if err != nil {
		return "", err
	}
	return key.Public()
}

func (e *Engine) pushKey(ctx context.Context) (push.Key, error) {
	p := e.pushing
	p.making.Lock()
	defer p.making.Unlock()
	if p.key != nil {
		return *p.key, nil
	}
	var sealed []byte
	if err := e.db.QueryRowContext(ctx, `SELECT secret FROM push_key`).Scan(&sealed); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return push.Key{}, err
	}
	anew := sealed != nil
	if anew && e.Sealing() {
		if secret, err := e.Unseal(sealed, "push"); err != nil {
			log.Printf("the key pushes are signed with can't be opened, so it is made anew: %v", err)
		} else {
			key, err := push.KeyOf(secret)
			p.key = &key
			return key, err
		}
	}
	key, err := push.NewKey()
	if err != nil {
		return key, err
	}
	secret, err := key.Secret()
	if err != nil {
		return key, err
	}
	if sealed, err = e.Seal(secret, "push"); err != nil {
		return key, err
	}
	err = e.Atomic(ctx, nil, func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO push_key (id, secret) VALUES (1, ?) ON CONFLICT DO UPDATE SET secret = excluded.secret`, sealed); err != nil {
			return err
		}
		if anew {
			_, err := tx.ExecContext(ctx, `UPDATE push_device SET state = 'lost' WHERE state = 'on'`)
			return err
		}
		return nil
	})
	if err == nil {
		p.key = &key
	}
	return key, err
}

// BrowserOf names a browser as its person would. An iPad says it is a Mac, but for being touched.
func BrowserOf(agent string, touched bool) (browser, system string) {
	is := func(names [][2]string) string {
		at := slices.IndexFunc(names, func(name [2]string) bool { return strings.Contains(agent, name[0]) })
		if at < 0 {
			return ""
		}
		return names[at][1]
	}
	browser = is([][2]string{{"Edg", "Edge"}, {"OPR/", "Opera"}, {"SamsungBrowser", "Samsung Internet"}, {"Firefox", "Firefox"}, {"FxiOS", "Firefox"}, {"CriOS", "Chrome"}, {"Chrome", "Chrome"}, {"Safari", "Safari"}, {"iPhone", "Safari"}, {"iPad", "Safari"}, {"Macintosh", "Safari"}})
	if system = is([][2]string{{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android"}, {"CrOS", "ChromeOS"}, {"Windows", "Windows"}, {"Macintosh", "Mac"}, {"Linux", "Linux"}}); system == "Mac" && touched {
		system = "iPad"
	}
	return browser, system
}
