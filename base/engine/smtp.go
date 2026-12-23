package engine

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/smtp"
	"net/textproto"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

// submission is a server letters are handed to, signed in and kept for the letters after.
type submission struct {
	conn   *limited
	client *smtp.Client
}

// limited is a connection a letter at a time: so many bytes to hear, and so long for each thing said.
type limited struct {
	net.Conn
	left  int
	until time.Time
}

const (
	heardMost = 256 << 10
	handedIn  = 3 * time.Minute // a connection, with every letter that goes by it
	takenIn   = 2 * time.Minute // a server may look through a letter before it says it has it
)

func (l *limited) Read(p []byte) (int, error) {
	n, err := l.Conn.Read(p[:min(len(p), max(l.left, 1))])
	if l.left -= n; l.left < 0 {
		return 0, errTooMuch
	}
	return n, err
}

func (l *limited) Write(p []byte) (int, error) {
	l.SetWriteDeadline(sooner(time.Now().Add(answerIn), l.until))
	return l.Conn.Write(p)
}

func (e *Engine) openSMTP(ctx context.Context, l *Login) (*submission, error) {
	conn, config, err := e.dialMail(ctx, l.SMTP)
	if err != nil {
		return nil, err
	}
	context.AfterFunc(ctx, func() { conn.Close() })
	s := &submission{conn: &limited{conn, heardMost, time.Now().Add(handedIn)}}
	if err := s.signIn(l, e.hello(), config); err != nil {
		conn.Close()
		return nil, e.pressed(config.ServerName, err)
	}
	return s, nil
}

func (e *Engine) hello() string {
	if u, err := url.Parse(e.URL); err == nil && serverName.MatchString(u.Hostname()) {
		return u.Hostname()
	}
	return "localhost"
}

func (s *submission) signIn(l *Login, hello string, config *tls.Config) error {
	host, port, _ := net.SplitHostPort(l.SMTP)
	s.conn.SetDeadline(time.Now().Add(answerIn))
	c, err := smtp.NewClient(s.conn, host)
	if err != nil {
		return smtpSaid(err)
	}
	if err := c.Hello(hello); err != nil {
		return smtpSaid(err)
	}
	if port == "587" {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return Refusing(400, i18n.T("mail.no_tls", "{server} doesn't offer a secure connection, so nothing was sent to it.", "server", host))
		}
		if err := c.StartTLS(config); err != nil {
			return unproven(host, err)
		}
	}
	ok, ways := c.Extension("AUTH")
	if !ok {
		return Refusing(400, i18n.T("mail.no_password", "{server} takes no password.", "server", host))
	}
	auth := smtp.PlainAuth("", l.User, l.Password, host)
	if !slices.Contains(strings.Fields(strings.ToUpper(ways)), "PLAIN") {
		auth = byLogin{l.User, l.Password}
	}
	l.given = true
	// net/smtp sees the connection it was given, which is secure already on port 465.
	err = c.Auth(secured{auth})
	var no *textproto.Error
	if errors.As(err, &no) {
		said := &refusal{"", no.Msg}
		if no.Code < 500 {
			return &crowded{said.said()}
		}
		return said.of()
	}
	s.client = c
	return smtpSaid(err)
}

type secured struct{ smtp.Auth }

func (s secured) Start(server *smtp.ServerInfo) (string, []byte, error) {
	known := *server
	known.TLS = true
	return s.Auth.Start(&known)
}

// byLogin is the older way to give a password, which some servers know alone.
type byLogin struct{ user, password string }

func (byLogin) Start(*smtp.ServerInfo) (string, []byte, error) { return "LOGIN", nil, nil }

func (l byLogin) Next(asked []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	if strings.HasPrefix(strings.ToLower(string(asked)), "pass") {
		return []byte(l.password), nil
	}
	return []byte(l.user), nil
}

// smtpSaid sorts what a server said: one that is busy, over its day's number or gone quiet is left a while; what it
// will not have is refused for good.
func smtpSaid(err error) error {
	var no *textproto.Error
	switch {
	case err == nil || errors.Is(err, errTooMuch):
		return err
	case !errors.As(err, &no):
		return dropped(err)
	}
	why := (&refusal{"", no.Msg}).said()
	if no.Code < 500 || mentions(no.Msg, "5.4.5", "too many", "rate limit", "quota", "limit exceeded", "sending limit") {
		return leave(why)
	}
	return Refusing(400, why)
}

// errUnsure is a letter handed over whole to a server that then said nothing: it may have gone.
var errUnsure = errors.New("the mail server stopped answering as it took the letter")

func (s *submission) send(from string, to []string, letter io.Reader) error {
	s.conn.left = heardMost
	s.conn.SetDeadline(time.Now().Add(answerIn))
	if err := s.client.Mail(from); err != nil {
		return smtpSaid(err)
	}
	for _, a := range to {
		if err := s.client.Rcpt(a); err != nil {
			s.client.Reset()
			return smtpSaid(err)
		}
	}
	w, err := s.client.Data()
	if err != nil {
		return smtpSaid(err)
	}
	if _, err := io.Copy(w, letter); err != nil {
		return dropped(err)
	}
	s.conn.SetDeadline(sooner(time.Now().Add(takenIn), s.conn.until))
	err = w.Close()
	var no *textproto.Error
	if err != nil && !errors.As(err, &no) {
		return errUnsure
	}
	return smtpSaid(err)
}

// Send hands a letter to its mailbox's server, or to the one its address sends through, and leaves a copy in Sent
// where the server doesn't.
func (b *imapBox) Send(ctx context.Context, m Message) (string, error) {
	server, own, err := b.e.serverOf(ctx, b, m.From)
	if err != nil {
		return "", err
	}
	if m.Again {
		// The last try may have gone, whatever came back of it.
		if _, uid, err := b.findSent(ctx, m.ID); err != nil {
			return "", err
		} else if uid != 0 {
			return m.ID, nil
		}
	}
	letter, err := os.CreateTemp("", "letter-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(letter.Name())
	defer letter.Close()
	to := slices.Concat(m.To, m.Cc, m.Bcc)
	if m.Bcc = nil; len(m.References) == 0 {
		m.References = []string{m.ID}
	}
	out := bufio.NewWriter(letter)
	if err := rfc5322(out, m); err != nil {
		return "", err
	}
	if err := out.Flush(); err != nil {
		return "", err
	}
	if _, err := letter.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	s := b.outside[server.SMTP+" "+server.User]
	if s == nil {
		if s, err = b.e.openSMTP(ctx, server); err != nil {
			if own {
				return "", b.e.ownRefused(ctx, b, m.From, err)
			}
			return "", b.ended(ctx, err)
		}
		b.outside[server.SMTP+" "+server.User] = s
	}
	if err := s.send(m.From, to, letter); err != nil {
		var no *Error
		if !errors.As(err, &no) {
			s.client.Close()
			delete(b.outside, server.SMTP+" "+server.User)
		}
		if err != errUnsure {
			return "", err
		}
		if !own && server.keepsSent() {
			return "", dropped(err)
		}
		return "", Refusing(400, i18n.T("mail.unsure", "The mail server stopped answering as it took this, so it may have gone. Ask before you send it again."))
	}
	if own || !server.keepsSent() {
		// It went: a copy that can't be put away is no reason to send it again.
		if err := b.keepSent(ctx, m, letter); err != nil {
			log.Printf("mail: a letter went, but not into the mailbox's Sent: %v", err)
		}
	}
	b.prove(ctx, m, own)
	return m.ID, nil
}

// prove looks once at how Gmail sent a letter from another address than the mailbox's own: it takes any, and puts the
// mailbox's own in place of one it doesn't know. Where the copy isn't there yet, reading the mailbox comes upon it.
func (b *imapBox) prove(ctx context.Context, m Message, own bool) {
	key := boundAddress(b.id, m.From)
	if _, known := b.e.proven.Load(key); known || own || m.From == b.address || !b.c.tok.Login.keepsSent() {
		return
	}
	name, uid, err := b.findSent(ctx, m.ID)
	if err == nil && uid != 0 {
		var got []Message
		if got, _, err = b.messages(ctx, folder{name: name}, []uint32{uid}); err == nil && len(got) == 1 {
			b.e.proven.Store(key, true)
			got[0].Sent, got[0].WrittenFrom = true, m.From
			err = b.e.fromAnother(ctx, &Box{ID: b.id, Connection: b.c.id}, got[0])
		}
	}
	if err != nil {
		log.Printf("mail: whom a letter was sent from is not known: %v", err)
	}
}

func (b *imapBox) findSent(ctx context.Context, id string) (string, uint32, error) {
	folders, err := b.folders(ctx)
	if err != nil {
		return "", 0, err
	}
	for _, f := range folders {
		if f.holds != "" {
			uids, err := b.search(ctx, f.name, b.byID(id))
			if err != nil || len(uids) > 0 {
				return f.name, append(uids, 0)[0], err
			}
		}
	}
	return "", 0, nil
}

func (b *imapBox) keepSent(ctx context.Context, m Message, letter *os.File) error {
	if _, uid, err := b.findSent(ctx, m.ID); err != nil || uid != 0 {
		return err
	}
	if b.sent == "" {
		return nil
	}
	err := b.on.put(b.sent, letter)
	if err != nil {
		b.on.spent()
	}
	return err
}

// put is the one thing ever written to a mailbox: a copy of what went out.
func (c *imap) put(folder string, letter *os.File) error {
	size, err := letter.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if _, err := letter.Seek(0, io.SeekStart); err != nil {
		return err
	}
	c.begin()
	if err := c.write(fmt.Sprintf(`APPEND %s (\Seen) {%d}`, inQuotes(folder), size)); err != nil {
		return err
	}
	if _, s, err := c.answer(); err != nil {
		return err
	} else if s == nil || s.tag != "+" {
		return errUnread
	}
	c.conn.SetDeadline(c.until)
	if _, err := io.Copy(c.conn, letter); err != nil {
		return dropped(err)
	}
	if _, err := io.WriteString(c.conn, "\r\n"); err != nil {
		return dropped(err)
	}
	_, err = c.done()
	return err
}
