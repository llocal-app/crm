package engine

import (
	"cmp"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

// Login is a mailbox's servers and what signs in to them, kept sealed as every connection's token is.
type Login struct {
	User     string `json:"user"`
	Password string `json:"password"`
	IMAP     string `json:"imap,omitempty"`
	SMTP     string `json:"smtp"`

	given bool // a server was given the password
}

// verdict is who says at a server whether a message is from whom it says: only where that is known is it believed.
func (l *Login) verdict() string { return map[string]string{"imap.gmail.com": "mx.google.com"}[l.IMAP] }

// keepsSent is a server that puts what it sends in the mailbox itself, where it can be looked for.
func (l *Login) keepsSent() bool {
	return l.IMAP == "imap.gmail.com" && strings.HasPrefix(l.SMTP, "smtp.gmail.com:")
}

var errShared = Refusing(403, i18n.T("connect.shared", "Here a mailbox is the company's: an Admin connects it."))

// SharedMail has an app take the company's mailboxes alone, and nobody's own.
func (e *Engine) SharedMail() { e.shared = true }

// ByPassword is a mailbox to connect with its address and a password.
type ByPassword struct {
	Address  string `json:"address"`
	Mailbox  string `json:"mailbox"` // personal or support
	Team     *int64 `json:"team_id"`
	User     string `json:"user"` // where it isn't the address
	Password string `json:"password"`
	IMAP     string `json:"imap"`
	SMTP     string `json:"smtp"`
}

const refusedMost, refusedByAll = 5, 20

// appPasswords is the provider whose servers take only a password made for an app.
func (l *Login) appPasswords() string {
	host, _, _ := net.SplitHostPort(l.SMTP)
	for _, p := range providers {
		if p.Page != "" && (l.IMAP == p.IMAP || host == strings.TrimSuffix(p.SMTP, ":587")) {
			return p.Name
		}
	}
	return ""
}

var errPasswordsOff = Refusing(403, i18n.T("mail.passwords_off", "An Admin has switched mailboxes by password off."))

// One password is tried at a time, so that how many were refused is known before the next.
var errTrying = Refusing(409, i18n.T("mail.trying", "Another mailbox is being connected: try again in a moment."))

// spaced is a password for an app as Google and Apple show one, in groups that are no part of it.
var spaced = regexp.MustCompile(`^[a-z]{4}([ -][a-z]{4}){3}$`)

func withPort(server string) string {
	if server = strings.ToLower(strings.TrimSpace(server)); strings.Contains(server, ":") {
		return server
	}
	return server + ":465"
}

func pasted(password string) string {
	password = strings.TrimSpace(password)
	if spaced.MatchString(password) && strings.Contains(password, " ") {
		return strings.ReplaceAll(password, " ", "")
	}
	return password
}

// ConnectByPassword connects a mailbox once both its servers have taken its password. One is tried once: a mail host that
// bans an address for bad passwords bans it for every app that goes out by it.
func (e *Engine) ConnectByPassword(ctx context.Context, v *Viewer, in ByPassword) (int64, error) {
	switch {
	case v == nil || v.ID == 0:
		return 0, Refusing(403, i18n.T("connect.signed_in", "Only someone signed in connects a mailbox."))
	case in.Mailbox != "personal" && in.Mailbox != "support":
		return 0, Refusing(400, i18n.T("connect.which", "Connect a personal mailbox, a support mailbox or a test."))
	case in.Mailbox == "personal" && e.shared:
		return 0, errShared
	case in.Mailbox == "support" && !v.Admin:
		return 0, Refusing(403, i18n.T("connect.admins", "Only an Admin connects a support mailbox or tests the company's app."))
	}
	in.Address = strings.ToLower(strings.TrimSpace(in.Address))
	l := &Login{User: cmp.Or(strings.TrimSpace(in.User), in.Address), Password: pasted(in.Password), IMAP: strings.ToLower(strings.TrimSpace(in.IMAP)), SMTP: withPort(in.SMTP)}
	if l.verdict() != "" {
		// Its word for who wrote is believed, so the mailbox is the address's own.
		l.User = in.Address
	}
	if err := e.mayOwn(ctx, v, in.Address, in.Mailbox); err != nil {
		return 0, err
	}
	if in.Mailbox == "support" && in.Team != nil {
		if err := e.Exists(ctx, e.db, `SELECT 1 FROM _group WHERE id = ? AND gone_at IS NULL`, *in.Team); err != nil {
			return 0, RefusingOn("team_id", i18n.T("connect.no_team", "There's no such team."))
		}
	}
	if err := e.tryPassword(ctx, l, func(ctx context.Context) error {
		if err := e.asks(ctx, v, l, "imap", l.IMAP, func() error { _, err := e.openIMAP(ctx, l); return err }); err != nil {
			return err
		}
		return e.asksSMTP(ctx, v, l)
	}); err != nil {
		return 0, err
	}
	granted := "mail"
	if l.verdict() != "" {
		granted += " vouched"
	}
	j := joining{kind: "imap", account: in.Address, mailbox: in.Mailbox, granted: granted, tok: Grant{Login: l}}
	if in.Team != nil {
		j.team = sql.NullInt64{Int64: *in.Team, Valid: true}
	}
	return e.join(ctx, v, j)
}

// tryPassword has servers asked whether they take a password, if an Admin allows them.
func (e *Engine) tryPassword(ctx context.Context, l *Login, ask func(context.Context) error) error {
	if l.Password == "" || len(l.Password) > 500 || len(l.User) > 320 {
		return RefusingOn("password", i18n.T("mail.need_password", "Paste the password."))
	}
	if !e.trying.TryLock() {
		return errTrying
	}
	defer e.trying.Unlock()
	if on, err := e.Passwords(ctx); err != nil || !on {
		return CmpErr(err, errPasswordsOff)
	}
	during, over := context.WithTimeout(ctx, time.Minute)
	defer over()
	return ask(during)
}

func (e *Engine) asksSMTP(ctx context.Context, v *Viewer, l *Login) error {
	host, _, _ := net.SplitHostPort(l.SMTP)
	return e.asks(ctx, v, l, "smtp", host, func() error { _, err := e.openSMTP(ctx, l); return err })
}

// asks is one server asked once, if it refused few enough of late: a person's, and everybody's, since all of them come
// from one address. A name of the server's own is no way round, as each server asked is counted by itself.
func (e *Engine) asks(ctx context.Context, v *Viewer, l *Login, field, host string, open func() error) error {
	var mine, all int
	if err := e.db.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE user_id = ?), count(*) FROM connect_state WHERE kind = 'imap' AND verifier = ? AND created_at > ?`,
		v.ID, host, e.Now().Add(-time.Hour).UTC().Format(Stamp)).Scan(&mine, &all); err != nil {
		return err
	}
	if mine >= refusedMost || all >= refusedByAll {
		return Refusing(429, i18n.T("mail.refused_often", "{server} refused {n} passwords in the last hour. Wait an hour, so it doesn't shut {app} out.", "server", host, "n", all))
	}
	// It counts as refused from before a server is asked: whoever hangs up meanwhile has tried it all the same.
	kept, id := context.WithoutCancel(ctx), rand.Text()
	if _, err := e.db.ExecContext(kept, `INSERT INTO connect_state (state_hash, user_id, kind, mailbox, verifier, created_at, used_at) VALUES (?1, ?2, 'imap', 'personal', ?3, ?4, ?4)`, id, v.ID, host, e.Stamp()); err != nil {
		return err
	}
	l.given = false
	err := open()
	if err == nil || !l.given {
		if _, err := e.db.ExecContext(kept, `DELETE FROM connect_state WHERE state_hash = ?`, id); err != nil {
			return err
		}
	}
	return untaken(field, host, l, err)
}

// untaken says in the form what a server would not have.
func untaken(server, host string, l *Login, err error) error {
	var no *shut
	var wait *RateLimited
	var refused *Error
	switch {
	case errors.As(err, &no):
		if name := l.appPasswords(); name != "" {
			return RefusingOn("password", i18n.T("mail.not_app_password", "{name} refused it. Make an app password there and paste that, not your own.", "name", name))
		}
		return RefusingOn("password", no.why)
	case errors.As(err, &wait) && wait.NoName:
		return RefusingOn(server, i18n.T("mail.no_server", "Nothing answers to {server}: check the name.", "server", host))
	case errors.As(err, &wait):
		return RefusingOn(server, i18n.T("mail.try_later", "{why} Nothing was kept: try again later.", "why", wait.Error()))
	case errors.As(err, &refused) && refused.Msg != nil:
		return RefusingOn(server, *refused.Msg)
	case err == errTooMuch || err == errUnread:
		return RefusingOn(server, i18n.T("mail.try_later", "{why} Nothing was kept: try again later.", "why", err.Error()))
	}
	return err
}

// Owns has the app say no to an address that can't be someone's own, as a customer's.
func (e *Engine) Owns(check func(ctx context.Context, v *Viewer, address string) error) {
	e.owns = append(e.owns, check)
}

// mayOwn is no to an address that is, or was, somebody else's here: whoever types one has shown nothing of whose it is,
// and what is kept of its mail goes with it. An Admin may pass on one that nobody has any more.
func (e *Engine) mayOwn(ctx context.Context, v *Viewer, address, kind string) error {
	if !EmailForm.MatchString(address) || len(address) > 254 {
		return RefusingOn("address", i18n.T("mailbox.address", "A mailbox's address is an email address, like support@example.com."))
	}
	if e.Exists(ctx, e.db, `SELECT 1 FROM _user WHERE lower(email) = ?1 AND id <> ?2 AND (gone_at IS NULL OR NOT ?3)
		UNION ALL SELECT 1 FROM mailbox_address a JOIN mailbox m ON m.id = a.mailbox_id WHERE a.address = ?1 AND (m.is_active = 1 AND m.user_id <> ?2 OR NOT ?3 AND (m.user_id IS NOT ?2 OR m.kind <> ?4))`, address, v.ID, v.Admin, kind) == nil {
		return RefusingOn("address", i18n.T("mail.colleagues", "{address} is a colleague's.", "address", address))
	}
	for _, check := range e.owns {
		if err := check(ctx, v, address); err != nil {
			return err
		}
	}
	return nil
}

// Passwords is whether mailboxes may be connected with one.
func (e *Engine) Passwords(ctx context.Context) (on bool, err error) {
	err = e.db.QueryRowContext(ctx, `SELECT NOT EXISTS (SELECT 1 FROM integration WHERE kind = 'imap' AND state = 'draft')`).Scan(&on)
	return on, err
}

// AllowPasswords switches mailboxes by password on, or off: then every one there is ends, and its password is forgotten.
func (e *Engine) AllowPasswords(ctx context.Context, v *Viewer, on bool) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	return e.Write(ctx, v, func(w *Work) error {
		if err := w.Exec(`INSERT INTO integration (kind, state, created_at, created_by, updated_at) VALUES ('imap', ?1, ?2, ?3, ?2) ON CONFLICT (kind) DO UPDATE SET state = excluded.state, updated_at = excluded.updated_at`,
			map[bool]string{true: "ready", false: "draft"}[on], w.Now, w.Me()); err != nil {
			return err
		}
		if !on {
			if err := w.passwordsEnd(); err != nil {
				return err
			}
		}
		w.Events = append(w.Events, Event{Object: "connection", ID: 0})
		return w.Audit("connection", "changed", "mailboxes by password", map[string]any{"on": on})
	})
}

// passwordsEnd tells whoever connected a mailbox by password that it has stopped, and why.
func (w *Work) passwordsEnd() error {
	type box struct {
		id, user int64
		account  string
	}
	var ended []box
	if err := Each(w.Ctx, w.Tx, `SELECT id, user_id, account FROM connection WHERE state <> 'disconnected' AND integration_id = (SELECT id FROM integration WHERE kind = 'imap')`, nil, func(rows *sql.Rows) error {
		var b box
		err := rows.Scan(&b.id, &b.user, &b.account)
		ended = append(ended, b)
		return err
	}); err != nil {
		return err
	}
	why := i18n.T("mail.stopped_by", "An Admin switched mailboxes by password off.").In(w.C.Company.Language)
	for _, b := range ended {
		if err := w.unjoin(`id = ?`, b.id); err != nil {
			return err
		}
		if err := w.Exec(`UPDATE connection SET error = ? WHERE id = ?`, why, b.id); err != nil {
			return err
		}
		if b.user != w.V.ID {
			if err := w.Ring(b.user, "passwords_off", nil, w.Me(), "", b.account); err != nil {
				return err
			}
		}
	}
	return nil
}

// unjoin ends the connections a condition names: what signed them in is forgotten, what they brought stays.
func (w *Work) unjoin(which string, args ...any) error {
	return w.Exec(`UPDATE connection SET state = 'disconnected', token = NULL, disconnected_at = '`+w.Now+`', error = '' WHERE state <> 'disconnected' AND `+which, args...)
}

var ownStays = i18n.T("mail.own_stays", "A mailbox always writes as its own address.")

// AnAddress is another address a mailbox by password writes as: through its own server, or one that is that address's alone.
type AnAddress struct {
	Address  string `json:"address"`
	Name     string `json:"name"`
	SMTP     string `json:"smtp"`
	User     string `json:"user"`
	Password string `json:"password"`
}

func byPasswordOf(ctx context.Context, q Queryer, v *Viewer, mailbox int64) (address string, err error) {
	err = q.QueryRowContext(ctx, `SELECT m.address FROM mailbox m JOIN connection n ON n.id = m.connection_id JOIN integration g ON g.id = n.integration_id
		WHERE m.id = ? AND m.is_active = 1 AND n.state <> 'disconnected' AND g.kind = 'imap' AND (m.user_id = ? OR m.kind <> 'personal' AND ?)`, mailbox, v.Self(), v != nil && v.Admin).Scan(&address)
	if err == sql.ErrNoRows {
		err = Refusing(404, i18n.T("connect.none", "There's no such connection."))
	}
	return address, err
}

func boundAddress(mailbox int64, address string) string {
	return fmt.Sprintf("address %d %s", mailbox, address)
}

// WriteAs has a mailbox by password write as another address too, which new letters then go from.
func (e *Engine) WriteAs(ctx context.Context, v *Viewer, mailbox int64, a AnAddress) error {
	own, err := byPasswordOf(ctx, e.db, v, mailbox)
	if err != nil {
		return err
	}
	switch a.Address = strings.ToLower(strings.TrimSpace(a.Address)); {
	case a.Address == own:
		return RefusingOn("address", ownStays)
	case len(a.Name) > 200:
		return RefusingOn("name", i18n.T("mail.long_name", "A name is 200 characters at most."))
	}
	if err := e.mayOwn(ctx, v, a.Address, "personal"); err != nil {
		return err
	}
	var sealed any
	if strings.TrimSpace(a.SMTP) != "" {
		l := &Login{User: cmp.Or(strings.TrimSpace(a.User), a.Address), Password: pasted(a.Password), SMTP: withPort(a.SMTP)}
		if err := e.tryPassword(ctx, l, func(ctx context.Context) error { return e.asksSMTP(ctx, v, l) }); err != nil {
			return err
		}
		raw, _ := json.Marshal(l)
		body, err := e.Seal(raw, boundAddress(mailbox, a.Address))
		if err != nil {
			return err
		}
		sealed = body
	}
	return e.Write(ctx, v, func(w *Work) error {
		// It may have been switched off while the server was asked.
		if _, err := byPasswordOf(w.Ctx, w.Tx, v, mailbox); err != nil {
			return err
		}
		if err := w.Exec(`UPDATE mailbox_address SET is_default = 0 WHERE mailbox_id = ?`, mailbox); err != nil {
			return err
		}
		if err := w.Exec(`INSERT INTO mailbox_address (mailbox_id, address, name, is_default, server) VALUES (?, ?, ?, 1, ?)
			ON CONFLICT DO UPDATE SET name = excluded.name, is_default = 1, server = excluded.server, error = ''`, mailbox, a.Address, strings.TrimSpace(a.Name), sealed); err != nil {
			return err
		}
		if err := w.nowWrites(mailbox, a.Address); err != nil {
			return err
		}
		e.proven.Delete(boundAddress(mailbox, a.Address))
		w.Events = append(w.Events, Event{Object: "connection", ID: 0})
		return w.Audit("connection", "changed", a.Address, map[string]any{"writes_as": true, "own_server": sealed != nil})
	})
}

// WriteFirst is which of a mailbox's addresses a new letter goes from.
func (e *Engine) WriteFirst(ctx context.Context, v *Viewer, mailbox int64, address string) error {
	return e.Write(ctx, v, func(w *Work) error {
		if _, err := byPasswordOf(w.Ctx, w.Tx, v, mailbox); err != nil {
			return err
		}
		if err := e.Exists(w.Ctx, w.Tx, `SELECT 1 FROM mailbox_address a WHERE a.mailbox_id = ? AND a.address = ? AND `+MayWrite, mailbox, address); err != nil {
			return CmpErr(Ignore(err, sql.ErrNoRows), Refusing(404, i18n.T("mail.not_writes", "The mailbox doesn't write as {address}.", "address", address)))
		}
		w.Events = append(w.Events, Event{Object: "connection", ID: 0})
		return w.Exec(`UPDATE mailbox_address SET is_default = address = ? WHERE mailbox_id = ?`, address, mailbox)
	})
}

func (e *Engine) WriteAsNoMore(ctx context.Context, v *Viewer, mailbox int64, address string) error {
	own, err := byPasswordOf(ctx, e.db, v, mailbox)
	if err != nil {
		return err
	}
	if address == own {
		return Refusing(400, ownStays)
	}
	return e.Write(ctx, v, func(w *Work) error {
		if err := w.Exec(`DELETE FROM mailbox_address WHERE mailbox_id = ? AND address = ?`, mailbox, address); err != nil {
			return err
		}
		w.Events = append(w.Events, Event{Object: "connection", ID: 0})
		return w.Exec(`UPDATE mailbox_address SET is_default = 1 WHERE mailbox_id = ?1 AND address = ?2 AND NOT EXISTS (SELECT 1 FROM mailbox_address WHERE mailbox_id = ?1 AND is_default = 1)`, mailbox, own)
	})
}

// serverOf is what a letter from one of a mailbox's addresses goes out through.
func (e *Engine) serverOf(ctx context.Context, b *imapBox, from string) (l *Login, own bool, err error) {
	var sealed []byte
	var works bool
	if err := e.db.QueryRowContext(ctx, `SELECT a.server, a.server IS NOT NULL, `+MayWrite+` FROM mailbox_address a WHERE a.mailbox_id = ? AND a.address = ?`, b.id, from).Scan(&sealed, &own, &works); err != nil {
		return nil, false, err
	}
	if works && !own {
		return b.c.tok.Login, false, nil
	}
	if !works && !own {
		return nil, false, Refusing(400, i18n.T("mail.stopped_as", "Not sent: Gmail puts another address in place of {address}. Add it in Gmail under Send mail as, then in Connections again.", "address", from))
	}
	if !works {
		return nil, true, Refusing(400, i18n.T("mail.own_refused", "Not sent: the server of {address} refused its password. Give it a new one in Connections.", "address", from))
	}
	plain, err := e.Unseal(sealed, boundAddress(b.id, from))
	if err != nil {
		return nil, true, err
	}
	return l, true, json.Unmarshal(plain, &l)
}

// ownRefused stops an address whose own server refused its password, and it alone.
func (e *Engine) ownRefused(ctx context.Context, b *imapBox, from string, err error) error {
	var no *shut
	if !errors.As(err, &no) {
		return err
	}
	if _, err := e.db.ExecContext(ctx, `UPDATE mailbox_address SET error = ? WHERE mailbox_id = ? AND address = ?`, no.Error(), b.id, from); err != nil {
		return err
	}
	e.Changed(Event{Object: "connection", ID: 0})
	return Refusing(400, i18n.T("mail.own_refused", "Not sent: the server of {address} refused its password. Give it a new one in Connections.", "address", from))
}
