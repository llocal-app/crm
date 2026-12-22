package engine

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"io"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

// Message is one mail, as a mailbox gives it and takes it.
type Message struct {
	ID         string // its Message-ID, with the angle brackets
	From, Name string
	To, Cc     []string
	Bcc        []string // on the way out only: who else it goes to, unseen by the rest
	Subject    string
	Text       string // the plain text
	InReplyTo  string
	References []string
	Date       time.Time
	// Headers are the ones a loop is known by: Auto-Submitted, Precedence, X-Autoreply,
	// X-Autorespond, X-Loop; on the way out, List-Unsubscribe too.
	Headers map[string]string
	Files   []Attachment
	// ContentType is the message's own Content-Type: a delivery report is known by it.
	ContentType string
	// MIME is the whole message, where the system hands it over whole: the stand-in's.
	MIME []byte
	// Key is the system's own id of the message, Thread its thread there ("gmail:<id>",
	// "graph:<id>"), and URL where a person opens the whole of it: Open in Gmail, in Outlook.
	Key, Thread, URL string
	// Vouched: the system it arrived at says it is from who it says.
	Vouched bool
	// Filed: the system put it away from the person's own mail, as Gmail does what it files
	// under Updates, Promotions, Social or Forums.
	Filed bool
}

// Header is one of a message's headers, in lower case, however it is spelled.
func (m Message) Header(name string) string {
	for k, v := range m.Headers {
		if strings.EqualFold(k, name) {
			return strings.ToLower(strings.TrimSpace(v))
		}
	}
	return ""
}

// Automatic says its headers mark a message as an automatic reply or bulk.
func (m Message) Automatic() bool {
	auto := m.Header("Auto-Submitted")
	return auto != "" && auto != "no" || slices.Contains([]string{"bulk", "junk", "list", "auto_reply"}, m.Header("Precedence")) ||
		m.Header("X-Autoreply") != "" || m.Header("X-Autorespond") != ""
}

func (m Message) sender() string {
	if a, err := mail.ParseAddress(m.From); err == nil {
		return strings.ToLower(a.Address)
	}
	return strings.ToLower(strings.TrimSpace(m.From))
}

// Attachment is a file a message carries: its name, its size as the system says, and how to
// read it. The CRM opens it once, when it keeps the message, and copies it straight to disk,
// never more than the largest file it keeps; it never holds one in memory.
type Attachment struct {
	Name string
	Size int64
	Open func() (io.ReadCloser, error)
}

// Carried is an attachment whose bytes are already in hand: the stand-in's, and the tests'.
func Carried(name string, body []byte) Attachment {
	return Attachment{name, int64(len(body)), func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(body)), nil }}
}

// Mailbox is one mailbox at the system that holds it.
//
//   - Start is the position of now, from which Fetch reads what comes after.
//   - Fetch is what is new since a position, and the position after it.
//   - Window is what arrived between two times, newest first, a page at a time: page "" is
//     the first, and an answer of "" the last. A first sync reads back through it a week at a time.
//   - Send sends a message from it, threaded by its In-Reply-To and References, and answers
//     the Message-ID it went with.
//   - Raw is the whole of a message as the system keeps it (RFC 5322), by its Key.
//
// What a system must honour, so a slice of mail never takes more than a few MB of the app's
// 512 MB: Fetch and Window answer at most fetchMost messages and, beyond the first, at most
// fetchBytes of their text in all; a message's text may be cut at 1 MB; an attachment comes
// as its name, size and Open, and its bytes are read only through Open, as a stream. Send
// reads each attachment through Open, once, as it sends.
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

// Box is a mailbox as its row has it: the system it is at, and whose it is, a person's (personal)
// or the company's, with the team that has it.
type Box struct {
	ID, Connection        int64
	Address, System, Kind string
	Team, User            sql.NullInt64
	Position              string
}

// BoxOf is a mailbox that is on and connected, of a kind ("" for any); nil otherwise.
func (e *Engine) BoxOf(ctx context.Context, id int64, kind string) (*Box, error) {
	b := &Box{}
	err := e.db.QueryRowContext(ctx, `SELECT m.id, m.connection_id, m.address, i.kind, m.kind, m.team_id, m.user_id, m.mail_position FROM mailbox m JOIN connection n ON n.id = m.connection_id
		JOIN integration i ON i.id = n.integration_id WHERE m.id = ? AND (m.kind = ?2 OR ?2 = '') AND m.is_active = 1 AND n.state = 'connected'`, id, kind).Scan(
		&b.ID, &b.Connection, &b.Address, &b.System, &b.Kind, &b.Team, &b.User, &b.Position)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return b, err
}

// OpenBox is a mailbox at its system; ErrReconnect when its connection must be made again.
func (e *Engine) OpenBox(ctx context.Context, b *Box) (Mailbox, error) {
	if b.System == "standin" {
		return standInBox{e.StandIn, b.Address}, nil
	}
	c, err := e.Conn(ctx, b.Connection)
	if err != nil {
		return nil, err
	}
	if b.System == "google" {
		return gmail{e, c, b.Address}, nil
	}
	return outlook{e, c, b.Address}, nil
}

// Joined registers what an app does as a mailbox is connected.
func (e *Engine) Joined(step func(*Work, *Box) error) { e.boxJoined = append(e.boxJoined, step) }

func (w *Work) boxJoined(b *Box) error {
	for _, step := range w.e.boxJoined {
		if err := step(w, b); err != nil {
			return err
		}
	}
	return nil
}

// JobBox is the mailbox a job reads, of a kind, opened, and due again in a minute; nil while there
// is none to read, and the job done with once the mailbox is off.
func (e *Engine) JobBox(ctx context.Context, j *Job, kind string) (*Box, Mailbox, error) {
	id, _ := strconv.ParseInt(j.About, 10, 64)
	b, err := e.BoxOf(ctx, id, kind)
	if err != nil || b == nil {
		j.Done = b == nil && err == nil
		return nil, nil, err
	}
	j.Next = e.Now().Add(time.Minute)
	box, err := e.OpenBox(ctx, b)
	if err == ErrReconnect {
		return nil, nil, nil
	}
	return b, box, err
}

// ReadNew hands on what is new in a mailbox until a time, moving its position past each page taken,
// and says whether it read. A mailbox never read starts from now.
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
	return true, nil
}

// WaitOr is what a slice does with an error from its system: a request to wait moves the job
// to then; a position too old starts again from now; anything else is the mailbox's error.
func (e *Engine) WaitOr(ctx context.Context, j *Job, b *Box, err error) error {
	var wait *RateLimited
	switch {
	case errors.As(err, &wait):
		j.Next = e.Now().Add(wait.After)
		return nil
	case err == ErrGone:
		_, err = e.db.ExecContext(ctx, `UPDATE mailbox SET mail_position = '' WHERE id = ?`, b.ID)
		return err
	}
	return e.BoxFailed(ctx, b, err)
}

// BoxFailed notes why a mailbox could not be read or written: a token no longer honoured is
// its connection's to be made again, anything else the mailbox's.
func (e *Engine) BoxFailed(ctx context.Context, b *Box, err error) error {
	if err == ErrReconnect {
		return nil
	}
	_, uerr := e.db.ExecContext(ctx, `UPDATE mailbox SET failures = failures + 1, error = ? WHERE id = ?`, Cut(i18n.T("mailbox.unread", "The mailbox could not be read: {why}", "why", err.Error()).String(), 500), b.ID)
	e.Changed(Event{Object: "connection", ID: 0})
	return CmpErr(uerr, err)
}

// MessageID makes a new Message-ID at the domain of the address it is sent from.
func MessageID(from string) string {
	_, domain, _ := strings.Cut(from, "@")
	return "<" + strings.ToLower(rand.Text()) + "@" + cmp.Or(domain, "mail.invalid") + ">"
}

// MailRef is the key a message is kept by, whatever mailbox it is seen in.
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
