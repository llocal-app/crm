package engine

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

// Anyone may name a mail server, so what one sends is counted as it is read: an answer to one command holds
// so many bytes, so many words and lists, and lists so deep, and has so long to come.
const (
	answerMost = 8 << 20
	wordsMost  = 200_000
	deepMost   = 40
	lineMost   = 8 << 10
	openFor    = 90 * time.Second // what is kept open longer holds up everyone else's jobs
	restFor    = 5 * time.Minute

	// Every app on a host may share one address to go out by, so a sign-in is never pressed.
	signInAgain = 15 * time.Minute
)

// answerIn is how long one answer may take, however it trickles in.
var answerIn = 30 * time.Second

var (
	errTooMuch = said(i18n.T("mail.too_much", "The mail server sent more than one ever should."))
	errUnread  = said(i18n.T("mail.unread", "The mail server's answer couldn't be read."))
)

// dialMail opens a connection to a mail server by its name, over TLS but for port 587, which turns to it before
// anything is said. Where the name leads is asked as it is dialled, so it can't lead elsewhere a moment later.
func (e *Engine) dialMail(ctx context.Context, at string) (net.Conn, *tls.Config, error) {
	host, port, _ := net.SplitHostPort(at)
	if !slices.Contains([]string{"993", "465", "587"}, port) || !serverName.MatchString(host) {
		return nil, nil, Refusing(400, i18n.T("mail.server_name", "{server} isn't a mail server's name.", "server", host))
	}
	if err := e.hosts.left(host, e.Now()); err != nil {
		return nil, nil, err
	}
	to, config := at, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	if stand, _ := url.Parse(e.Hosts[at]); stand != nil && stand.Host != "" {
		ca, err := os.ReadFile(stand.Query().Get("ca"))
		if err != nil {
			return nil, nil, err
		}
		to, config.RootCAs = stand.Host, x509.NewCertPool()
		config.RootCAs.AppendCertsFromPEM(ca)
	}
	dial := &net.Dialer{Timeout: 5 * time.Second, Resolver: e.DNS, Control: func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil || !PublicAddress(netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port())) && !e.standsIn(address) {
			return ErrPrivate
		}
		return nil
	}}
	Outward(ctx)
	conn, err := dial.DialContext(ctx, "tcp", to)
	if errors.Is(err, ErrPrivate) {
		return nil, nil, ErrPrivate
	} else if no := new(net.DNSError); errors.As(err, &no) && no.IsNotFound {
		return nil, nil, &RateLimited{restFor, i18n.T("mail.no_server", "Nothing answers to {server}: check the name.", "server", host).String(), true}
	} else if err != nil {
		return nil, nil, leave(i18n.T("mail.unreached", "{server} couldn't be reached.", "server", host))
	}
	if port == "587" {
		return conn, config, nil
	}
	secure := tls.Client(conn, config)
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	if err := secure.HandshakeContext(ctx); err != nil {
		conn.Close()
		return nil, nil, unproven(host, err)
	}
	return secure, config, nil
}

func unproven(host string, err error) error {
	var wrong *tls.CertificateVerificationError
	if errors.As(err, &wrong) {
		return leave(i18n.T("mail.unproven", "{server} couldn't show that it is who it says.", "server", host))
	}
	return leave(i18n.T("mail.insecure", "{server} didn't answer over a secure connection.", "server", host))
}

// leave is a server to be left a while, which no try is counted against.
func leave(why i18n.Msg) error { return &RateLimited{After: restFor, Why: why.String()} }

// imap is one connection, signed in.
type imap struct {
	conn        net.Conn
	r           *bufio.Reader
	tag         int
	until       time.Time
	left, words int
	can         map[string]bool
	folder      string
}

// refusal is a command the server would not do, in its words.
type refusal struct{ code, text string }

func (r *refusal) said() i18n.Msg {
	return i18n.T("mail.server_said", "The mail server said: {why}", "why", Cut(PlainWords(r.text), 200))
}

func (r *refusal) Error() string { return r.said().String() }

// of is what a refusal says of a sign-in: that its password is wrong, or that there were too many.
func (r *refusal) of() error {
	if r.throttled() {
		return &crowded{r.said()}
	}
	return &shut{r.said()}
}

// throttled is a sign-in turned away for how many there were, and not for its password.
func (r *refusal) throttled() bool {
	return r.code != "AUTHENTICATIONFAILED" && (slices.Contains([]string{"UNAVAILABLE", "INUSE", "LIMIT", "SERVERBUG"}, r.code) || mentions(r.text, "too many", "rate limit", "throttl", "temporar"))
}

func mentions(words string, any ...string) bool {
	words = strings.ToLower(words)
	return slices.ContainsFunc(any, func(s string) bool { return strings.Contains(words, s) })
}

func (e *Engine) openIMAP(ctx context.Context, l *Login) (*imap, error) {
	conn, _, err := e.dialMail(ctx, net.JoinHostPort(l.IMAP, "993"))
	if err != nil {
		return nil, err
	}
	context.AfterFunc(ctx, func() { conn.Close() })
	c := &imap{conn: conn, r: bufio.NewReader(conn), can: map[string]bool{}, until: time.Now().Add(openFor)}
	if err := c.signIn(l); err != nil {
		conn.Close()
		return nil, e.pressed(l.IMAP, err)
	}
	return c, nil
}

// pressed leaves a whole host alone once it says that there were too many sign-ins, whoever's they were.
func (e *Engine) pressed(host string, err error) error {
	var many *crowded
	if !errors.As(err, &many) {
		return err
	}
	e.hosts.take(host, e.Now().Add(signInAgain), many.why.String())
	return &RateLimited{After: signInAgain, Why: many.why.String()}
}

// crowded is a sign-in turned away for how many there were.
type crowded struct{ why i18n.Msg }

func (c *crowded) Error() string { return c.why.String() }

func (c *imap) signIn(l *Login) error {
	c.begin()
	if _, status, err := c.answer(); err != nil {
		return err
	} else if status != nil && status.kind != "OK" {
		return leave((&refusal{"", status.text}).said())
	}
	if strings.ContainsAny(l.User+l.Password, "\r\n\x00") {
		return errUnread
	}
	l.given = true
	_, err := c.do("LOGIN %s %s", inQuotes(l.User), inQuotes(l.Password))
	var no *refusal
	if errors.As(err, &no) {
		return no.of()
	} else if err != nil {
		return err
	}
	got, err := c.do("CAPABILITY")
	for _, line := range got {
		for _, word := range line {
			c.can[strings.ToUpper(Str(word))] = true
		}
	}
	return err
}

// shut is a password the server would not take.
type shut struct{ why i18n.Msg }

func (s *shut) Error() string { return s.why.String() }

func inQuotes(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

func (c *imap) begin() {
	c.left, c.words = answerMost, wordsMost
	c.conn.SetDeadline(sooner(time.Now().Add(answerIn), c.until))
}

// do gives a command and has every line the server says before it is done, each as its words: a string, a
// []any for a list, nil for NIL.
func (c *imap) do(command string, args ...any) ([][]any, error) {
	c.begin()
	if err := c.write(fmt.Sprintf(command, args...)); err != nil {
		return nil, err
	}
	got, err := c.done()
	if _, refused := err.(*refusal); err != nil && !refused {
		c.spent()
	}
	return got, err
}

// spent is a connection left in the middle of an answer: whatever is asked next goes over another.
func (c *imap) spent() { c.until = time.Time{} }

func (c *imap) write(command string) error {
	c.tag++
	_, err := fmt.Fprintf(c.conn, "A%d %s\r\n", c.tag, command)
	return dropped(err)
}

func (c *imap) done() ([][]any, error) {
	var out [][]any
	for {
		line, status, err := c.answer()
		if err != nil {
			return nil, err
		}
		if status == nil {
			if len(line) > 0 {
				out = append(out, line)
			}
			continue
		}
		if status.tag != "A"+strconv.Itoa(c.tag) {
			if status.kind == "BYE" {
				return nil, leave((&refusal{"", status.text}).said())
			}
			continue
		}
		if status.kind == "OK" {
			return out, nil
		}
		return nil, &refusal{status.code, status.text}
	}
}

type status struct{ tag, kind, code, text string }

func (c *imap) answer() (line []any, s *status, err error) {
	if c.words--; c.words < 0 {
		return nil, nil, errTooMuch
	}
	tag, err := c.atom()
	if err != nil {
		return nil, nil, err
	}
	if tag == "+" {
		_, err := c.rest()
		return nil, &status{tag: tag}, err
	}
	for {
		b, err := c.peek()
		if err != nil {
			return nil, nil, err
		}
		switch b {
		case ' ':
			if _, err := c.next(); err != nil {
				return nil, nil, err
			}
			continue
		case '\r', '\n':
			_, err := c.rest()
			return line, nil, err
		}
		word, err := c.value(0)
		if err != nil {
			return nil, nil, err
		}
		if kind := strings.ToUpper(Str(word)); len(line) == 0 && slices.Contains([]string{"OK", "NO", "BAD", "BYE", "PREAUTH"}, kind) {
			said, err := c.rest()
			s := &status{tag: tag, kind: kind, text: strings.TrimSpace(said)}
			if code, after, ok := strings.Cut(s.text, "]"); ok && strings.HasPrefix(code, "[") {
				s.code, _, _ = strings.Cut(strings.ToUpper(code[1:]), " ")
				s.text = strings.TrimSpace(after)
			}
			return nil, s, err
		}
		line = append(line, word)
	}
}

// dropped is a connection that ended, or an answer that took too long.
func dropped(err error) error {
	if err == nil {
		return nil
	}
	return leave(i18n.T("mail.dropped", "The mail server stopped answering."))
}

func (c *imap) peek() (byte, error) {
	b, err := c.r.Peek(1)
	if err != nil {
		return 0, dropped(err)
	}
	return b[0], nil
}

func (c *imap) next() (byte, error) {
	if c.left--; c.left < 0 {
		return 0, errTooMuch
	}
	b, err := c.r.ReadByte()
	return b, dropped(err)
}

// rest is what is left of a line, as it stands.
func (c *imap) rest() (string, error) {
	var out []byte
	for {
		b, err := c.next()
		if err != nil {
			return "", err
		}
		if b == '\n' {
			return strings.TrimSuffix(string(out), "\r"), nil
		}
		if out = append(out, b); len(out) > lineMost {
			return "", errTooMuch
		}
	}
}

func (c *imap) value(depth int) (any, error) {
	if c.words--; c.words < 0 || depth > deepMost {
		return nil, errTooMuch
	}
	b, err := c.peek()
	if err != nil {
		return nil, err
	}
	switch b {
	case '(':
		if _, err := c.next(); err != nil {
			return nil, err
		}
		list := []any{}
		for {
			b, err := c.peek()
			if err != nil {
				return nil, err
			}
			switch b {
			case ')':
				_, err := c.next()
				return list, err
			case ' ':
				if _, err := c.next(); err != nil {
					return nil, err
				}
				continue
			case '\r', '\n':
				return nil, errUnread
			}
			v, err := c.value(depth + 1)
			if err != nil {
				return nil, err
			}
			list = append(list, v)
		}
	case '"':
		if _, err := c.next(); err != nil {
			return nil, err
		}
		return c.quote()
	case '{':
		return c.literal()
	}
	word, err := c.atom()
	if err == nil && strings.EqualFold(word, "NIL") {
		return nil, nil
	}
	return word, err
}

func (c *imap) quote() (string, error) {
	var out []byte
	for {
		b, err := c.next()
		if err == nil && b == '\\' {
			b, err = c.next()
		} else if err == nil && b == '"' {
			return string(out), nil
		}
		if err != nil {
			return "", err
		}
		if b == '\r' || b == '\n' {
			return "", errUnread
		}
		out = append(out, b)
	}
}

// A literal says how long it is, which is believed only as far as the answer may still go.
func (c *imap) literal() (string, error) {
	head, err := c.rest()
	if err != nil {
		return "", err
	}
	n, err := strconv.Atoi(strings.TrimSuffix(strings.Trim(head, "{}"), "+"))
	if err != nil || n < 0 {
		return "", errUnread
	}
	if n > c.left {
		return "", errTooMuch
	}
	c.left -= n
	out := make([]byte, n)
	_, err = io.ReadFull(c.r, out)
	return string(out), dropped(err)
}

// An atom ends at a space or a bracket of a list, but for what stands in square brackets, as in BODY[HEADER.FIELDS (FROM)].
func (c *imap) atom() (string, error) {
	var out []byte
	for inside := false; ; {
		b, err := c.peek()
		if err != nil {
			return "", err
		}
		if b == '\r' || b == '\n' || !inside && strings.IndexByte(` ()"`, b) >= 0 {
			if len(out) == 0 {
				return "", errUnread
			}
			return string(out), nil
		}
		switch b {
		case '[':
			inside = true
		case ']':
			inside = false
		}
		if _, err := c.next(); err != nil {
			return "", err
		}
		if out = append(out, b); len(out) > lineMost {
			return "", errTooMuch
		}
	}
}
