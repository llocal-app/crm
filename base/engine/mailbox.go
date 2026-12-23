package engine

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

type Message struct {
	ID               string
	From, Name       string
	To, Cc           []string
	Bcc              []string
	Subject          string
	Text, HTML       string
	InReplyTo        string
	References       []string
	ReplyTo          string
	WrittenAs        string // the id it was handed over under, where its server gave it another
	WrittenFrom      string // whom it was from as it was handed over, where its server put another in
	Again            bool   // it was tried before, and may have gone
	Date             time.Time
	Headers          map[string]string
	Files            []Attachment
	ContentType      string
	MIME             []byte
	Key, Thread, URL string
	Vouched          bool
	Filed            bool
	Sent             bool
}

func (m Message) Header(name string) string {
	for k, v := range m.Headers {
		if strings.EqualFold(k, name) {
			return strings.ToLower(strings.TrimSpace(v))
		}
	}
	return ""
}

func (m Message) Automatic() bool {
	auto := m.Header("Auto-Submitted")
	return auto != "" && auto != "no" || slices.Contains([]string{"bulk", "junk", "list", "auto_reply"}, m.Header("Precedence")) ||
		m.Header("X-Autoreply") != "" || m.Header("X-Autorespond") != ""
}

func (m Message) sender() string {
	if a, err := ParseAddress(m.From); err == nil {
		return strings.ToLower(a.Address)
	}
	return strings.ToLower(strings.TrimSpace(m.From))
}

type Attachment struct {
	Name string
	Size int64
	Open func() (io.ReadCloser, error)
}

func Carried(name string, body []byte) Attachment {
	return Attachment{name, int64(len(body)), func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }}
}

type Mailbox interface {
	Start(ctx context.Context) (string, error)
	Fetch(ctx context.Context, position string) ([]Message, string, error)
	Window(ctx context.Context, from, to time.Time, page string) ([]Message, string, error)
	Send(ctx context.Context, m Message) (string, error)
	Raw(ctx context.Context, key string) (io.ReadCloser, error)
}

const (
	fetchMost  = 20
	fetchBytes = 4 << 20
)

type Box struct {
	ID, Connection        int64
	Address, System, Kind string
	Team, User            sql.NullInt64
	Position              string
	Passed                bool // to Joined: until now the address was someone else's, or another kind of mailbox
	granted               string
}

// vouches is whether a mailbox's system says if a message is from whom it says, so that an answer in it can be taken as theirs.
func (b *Box) vouches() bool { return b.System != "imap" || strings.Contains(b.granted, "vouched") }

func (e *Engine) BoxOf(ctx context.Context, id int64, kind string) (*Box, error) {
	b := &Box{}
	err := e.db.QueryRowContext(ctx, `SELECT m.id, m.connection_id, m.address, i.kind, m.kind, m.team_id, m.user_id, m.mail_position, n.granted FROM mailbox m JOIN connection n ON n.id = m.connection_id
		JOIN integration i ON i.id = n.integration_id WHERE m.id = ? AND (m.kind = ?2 OR ?2 = '') AND m.is_active = 1 AND n.state = 'connected'`, id, kind).Scan(
		&b.ID, &b.Connection, &b.Address, &b.System, &b.Kind, &b.Team, &b.User, &b.Position, &b.granted)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return b, err
}

// Again is how soon a mailbox is looked at again. At a mail server each look is a sign-in, and hosts count those.
func (b *Box) Again() time.Duration {
	if b.System == "imap" {
		return 3 * time.Minute
	}
	return time.Minute
}

func (e *Engine) OpenBox(ctx context.Context, b *Box) (Mailbox, error) {
	if b.System == "standin" {
		return standInBox{e.StandIn, b.Address}, nil
	}
	c, err := e.Conn(ctx, b.Connection)
	if err != nil {
		return nil, err
	}
	switch b.System {
	case "google":
		return gmail{e, c, b.Address}, nil
	case "imap":
		return &imapBox{e: e, c: c, id: b.ID, address: b.Address, until: time.Now().Add(boxFor), outside: map[string]*submission{}}, nil
	}
	return outlook{e, c, b.Address}, nil
}

func (e *Engine) Joined(step func(*Work, *Box) error) { e.boxJoined = append(e.boxJoined, step) }

func (w *Work) boxJoined(b *Box) error {
	if b.Passed {
		if err := w.Exec(`DELETE FROM mailbox_address WHERE mailbox_id = ? AND address <> ?`, b.ID, b.Address); err != nil {
			return err
		}
	}
	for _, step := range w.e.boxJoined {
		if err := step(w, b); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) JobBox(ctx context.Context, j *Job, kind string) (*Box, Mailbox, error) {
	id, _ := strconv.ParseInt(j.About, 10, 64)
	b, err := e.BoxOf(ctx, id, kind)
	if err != nil || b == nil {
		j.Done = b == nil && err == nil
		return nil, nil, err
	}
	j.Next = e.Now().Add(b.Again())
	box, err := e.OpenBox(ctx, b)
	if err == ErrReconnect {
		return nil, nil, nil
	}
	return b, box, err
}

func (e *Engine) ReadNew(ctx context.Context, j *Job, b *Box, box Mailbox, until time.Time, take func(Message) error) (bool, error) {
	if b.Position == "" {
		var err error
		if b.Position, err = box.Start(ctx); err != nil {
			return false, e.WaitOr(ctx, j, b, err)
		}
	}
	for time.Now().Before(until) {
		got, next, err := box.Fetch(ctx, b.Position)
		if err != nil {
			return false, e.WaitOr(ctx, j, b, err)
		}
		for _, m := range got {
			if err := e.fromAnother(ctx, b, m); err != nil {
				return false, err
			}
			if err := take(m); err != nil {
				return false, err
			}
		}
		if _, err := e.db.ExecContext(ctx, `UPDATE mailbox SET mail_position = ?, synced_at = ?, failures = 0, error = '' WHERE id = ?`, next, e.Stamp(), b.ID); err != nil {
			return false, err
		}
		if b.Position = next; len(got) == 0 {
			break
		}
	}
	if err := e.readAddresses(ctx, b, box); err != nil {
		return false, e.WaitOr(ctx, j, b, err)
	}
	return true, nil
}

func (e *Engine) WaitOr(ctx context.Context, j *Job, b *Box, err error) error {
	var wait *RateLimited
	switch {
	case errors.As(err, &wait):
		if j.Next = e.Now().Add(wait.After); wait.Why == "" {
			return nil
		}
		_, err := e.db.ExecContext(ctx, `UPDATE mailbox SET error = ? WHERE id = ?`, Cut(wait.Why, 500), b.ID)
		e.Changed(Event{Object: "connection", ID: 0})
		return err
	case err == ErrGone:
		_, err = e.db.ExecContext(ctx, `UPDATE mailbox SET mail_position = '' WHERE id = ?`, b.ID)
		return err
	}
	return e.BoxFailed(ctx, b, err)
}

func (e *Engine) BoxFailed(ctx context.Context, b *Box, err error) error {
	if err == ErrReconnect {
		return nil
	}
	_, uerr := e.db.ExecContext(ctx, `UPDATE mailbox SET failures = failures + 1, error = ? WHERE id = ?`, Cut(i18n.T("mailbox.unread", "The mailbox could not be read: {why}", "why", err.Error()).String(), 500), b.ID)
	e.Changed(Event{Object: "connection", ID: 0})
	return CmpErr(uerr, err)
}

func MessageID(from string) string {
	_, domain, _ := strings.Cut(from, "@")
	return "<" + strings.ToLower(rand.Text()) + "@" + cmp.Or(domain, "mail.invalid") + ">"
}

func MailRef(id string) string {
	if id = strings.TrimSpace(id); id == "" {
		return ""
	}
	if !strings.HasPrefix(id, "<") {
		id = "<" + id + ">"
	}
	return "rfc822:" + id
}

func messageOf(ref string) string {
	return strings.TrimPrefix(MailRef(strings.TrimPrefix(ref, "rfc822:")), "rfc822:")
}
