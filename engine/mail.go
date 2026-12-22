package engine

import (
	"bytes"
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/mail"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/llocal-app/crm/i18n"
)

// Mail, at a seam. A mailbox is a row with its address, whose it is (a person's, or a support
// address and the team its cases go to) and its state; a Mailbox is how its messages are
// fetched and sent, whatever system holds it: Google's (google.go), Microsoft's
// (microsoft.go), or the stand-in, which answers the same calls and is what the tests and the
// demo use. Every mail the CRM sends goes through the outbox, a job at a time; every mail a
// mailbox receives is fetched by a job, a slice at a time.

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
	notKept []string // held mail's attachments, named in it when it is released
	// ContentType is the message's own Content-Type: a delivery report is known by it.
	ContentType string
	// MIME is the whole message, where the system hands it over whole: the stand-in's.
	MIME []byte
	// Key is the system's own id of the message, Thread its thread there ("gmail:<id>",
	// "graph:<id>"), and URL where a person opens the whole of it: Open in Gmail, in Outlook.
	Key, Thread, URL string
	// Filed: the system put it away from the person's own mail, as Gmail does what it files
	// under Updates, Promotions, Social or Forums.
	Filed bool
	// Sent: the mailbox sent it, as Gmail's label or Outlook's folder says; it never arrived.
	Sent bool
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

// StandIn is a mail and calendar system held in memory: mail delivered to an address is
// fetched from it, mail that arrived before it was connected is read back by a first sync,
// mail sent from one is kept to be read back, and each address has a calendar.
type StandIn struct {
	mu            sync.Mutex
	in, out, past map[string][]Message
	cal           map[string]*standInCalendar
	Unhealthy     error // when set, every call fails with it
	// Real makes it stand for a real mailbox, which answers every case, as the tests of mail
	// need. Unset, as in the demo, it answers only the cases that came in through it.
	Real bool
}

func newStandIn() *StandIn {
	return &StandIn{in: map[string][]Message{}, out: map[string][]Message{}, past: map[string][]Message{}, cal: map[string]*standInCalendar{}}
}

// Deliver puts a message in the mailbox at an address, as if it had arrived.
func (s *StandIn) Deliver(to string, m Message) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.in[strings.ToLower(to)] = append(s.in[strings.ToLower(to)], m)
}

// Arrived puts a message in the mailbox at an address as if it had arrived before the CRM
// connected it, for a first sync to read back.
func (s *StandIn) Arrived(to string, m Message) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.past[strings.ToLower(to)] = append(s.past[strings.ToLower(to)], m)
}

// Sent is what was sent from an address, oldest first.
func (s *StandIn) Sent(from string) []Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.out[strings.ToLower(from)])
}

type standInBox struct {
	s       *StandIn
	address string
}

func (b standInBox) Start(context.Context) (string, error) { return "0", nil }

func (b standInBox) Fetch(_ context.Context, position string) ([]Message, string, error) {
	b.s.mu.Lock()
	defer b.s.mu.Unlock()
	if b.s.Unhealthy != nil {
		return nil, position, b.s.Unhealthy
	}
	from, _ := strconv.Atoi(position)
	all := b.s.in[b.address]
	// A position past the end is from before the stand-in was last started: what it holds now is all new.
	if from > len(all) {
		from = 0
	}
	got := page(all[from:])
	return got, strconv.Itoa(from + len(got)), nil
}

// page is the first messages of a list that a call may answer.
func page(all []Message) []Message {
	var got []Message
	for size := 0; len(got) < len(all) && len(got) < fetchMost && (len(got) == 0 || size+len(all[len(got)].Text) <= fetchBytes); {
		size += len(all[len(got)].Text)
		got = append(got, all[len(got)])
	}
	return got
}

func (b standInBox) Window(_ context.Context, from, to time.Time, at string) ([]Message, string, error) {
	b.s.mu.Lock()
	defer b.s.mu.Unlock()
	if b.s.Unhealthy != nil {
		return nil, at, b.s.Unhealthy
	}
	var in []Message
	for _, m := range b.s.past[b.address] {
		if !m.Date.Before(from) && m.Date.Before(to) {
			in = append(in, m)
		}
	}
	slices.SortStableFunc(in, func(x, y Message) int { return y.Date.Compare(x.Date) })
	skip, _ := strconv.Atoi(at)
	got := page(in[min(skip, len(in)):])
	if skip+len(got) >= len(in) {
		return got, "", nil
	}
	return got, strconv.Itoa(skip + len(got)), nil
}

func (b standInBox) Send(_ context.Context, m Message) (string, error) {
	b.s.mu.Lock()
	defer b.s.mu.Unlock()
	if b.s.Unhealthy != nil {
		return "", b.s.Unhealthy
	}
	b.s.out[b.address] = append(b.s.out[b.address], m)
	return m.ID, nil
}

func (b standInBox) Raw(_ context.Context, key string) (io.ReadCloser, error) {
	b.s.mu.Lock()
	defer b.s.mu.Unlock()
	for _, m := range slices.Concat(b.s.in[b.address], b.s.past[b.address], b.s.out[b.address]) {
		if (m.Key == key || m.ID == key) && m.MIME != nil {
			return io.NopCloser(bytes.NewReader(m.MIME)), nil
		}
		if m.Key == key || m.ID == key {
			return io.NopCloser(strings.NewReader(fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMessage-ID: %s\r\n\r\n%s", m.From, strings.Join(m.To, ", "), m.Subject, m.ID, m.Text))), nil
		}
	}
	return nil, refuse(404, "The mailbox no longer has that message.")
}

// openMailbox is the Mailbox of a mailbox row, by the system it is connected through.
func (e *Engine) openMailbox(ctx context.Context, kind, address string, connection int64) (Mailbox, error) {
	if kind == "standin" {
		return standInBox{e.StandIn, address}, nil
	}
	c, err := e.conn(ctx, connection)
	if err != nil {
		return nil, err
	}
	if kind == "google" {
		return gmail{e, c, address}, nil
	}
	return outlook{e, c, address}, nil
}

// messageID makes a new Message-ID at the domain of the address it is sent from.
func messageID(from string) string {
	_, domain, _ := strings.Cut(from, "@")
	return "<" + strings.ToLower(rand.Text()) + "@" + cmp.Or(domain, "crm.invalid") + ">"
}

// linkKey is what the links a customer is sent are signed with: worked out from the sealing
// key, which is never in the data folder, so neither the database nor a copy of it signs anything.
func (e *Engine) linkKey() ([]byte, error) {
	if len(e.key) == 0 {
		return nil, errNoKey
	}
	mac := hmac.New(sha256.New, e.key)
	mac.Write([]byte("crm links"))
	return mac.Sum(nil), nil
}

func (e *Engine) sign(purpose string, id int64) (string, error) {
	key, err := e.linkKey()
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, key)
	fmt.Fprintf(mac, "%s:%d", purpose, id)
	return fmt.Sprintf("%d-%s", id, hex.EncodeToString(mac.Sum(nil)[:16])), nil
}

// signed reads a token a customer brings: the id it names, if it was signed for this purpose.
// The signature is compared in constant time; anything else is no id.
func (e *Engine) signed(purpose, token string) int64 {
	head, _, ok := strings.Cut(token, "-")
	id, err := strconv.ParseInt(head, 10, 64)
	if !ok || err != nil || id <= 0 || len(token) > 64 {
		return 0
	}
	want, err := e.sign(purpose, id)
	if err != nil || !hmac.Equal([]byte(want), []byte(token)) {
		return 0
	}
	return id
}

// link is the address of a customer's page: their request, or their rating of it.
func (e *Engine) link(purpose string, id int64) (string, error) {
	token, err := e.sign(purpose, id)
	path := map[string]string{"request": "/help/requests/", "rate": "/help/rate/", "quote": "/quotes/"}[purpose]
	return strings.TrimSuffix(e.URL, "/") + path + token, err
}

// CustomerLinks are the pages a case's customer is sent, for someone who may change it: to
// see what the customer sees, or send it by hand. With them, the address a reply would be
// mailed from and the system it goes through (mail, mail_system), absent when a reply would
// only be kept on the case and their page.
func (e *Engine) CustomerLinks(ctx context.Context, v *Viewer, id int64) (map[string]string, error) {
	if _, err := e.get(ctx, v, "case", id, []string{"id"}); err != nil {
		return nil, err
	}
	if mine, err := e.list(ctx, e.db, e.Catalog(), v, Query{Object: "case", Fields: []string{"id"}, id: id, Sort: []string{"id"}, Change: true}); err != nil {
		return nil, err
	} else if len(mine.Records) == 0 {
		return nil, refuse(403, "Only someone who may change this case has its customer's links.")
	}
	out := map[string]string{}
	var err error
	if out["request"], err = e.link("request", id); err != nil {
		return nil, err
	}
	k, err := e.kase(ctx, e.db, id)
	if err != nil {
		return nil, err
	}
	if box, address, err := e.mailboxFor(ctx, e.db, k); err != nil {
		return nil, err
	} else if box != 0 && k.email != "" {
		var system string
		if err := e.db.QueryRowContext(ctx, `SELECT g.kind FROM mailbox b JOIN connection n ON n.id = b.connection_id JOIN integration g ON g.id = n.integration_id WHERE b.id = ?`, box).Scan(&system); err != nil {
			return nil, err
		}
		out["mail"], out["mail_system"] = address, system
	}
	var rating int64
	if err := e.db.QueryRowContext(ctx, `SELECT id FROM csat WHERE case_id = ? AND answered_at IS NULL ORDER BY id DESC LIMIT 1`, id).Scan(&rating); err == nil {
		out["rating"], err = e.link("rate", rating)
		return out, err
	} else if err != sql.ErrNoRows {
		return nil, err
	}
	return out, nil
}

// askRating asks a case's customer how it went, when it is solved: a row to answer, shown on
// their page, and where a mailbox can send it, a mail with Good and Bad.
func (e *Engine) askRating(ctx context.Context, tx *sql.Tx, ch *Change) error {
	var email string
	var team, box sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT coalesce((SELECT nullif(email, '') FROM person WHERE id = ?), ?, ''), (SELECT owner_team_id FROM record WHERE id = ?3),
		(SELECT mailbox_id FROM support_case WHERE id = ?3)`, ch.Values["contact_id"], ch.Values["supplied_email"], ch.ID).Scan(&email, &team, &box); err != nil {
		return err
	}
	if email == "" {
		return nil
	}
	var rating int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO csat (case_id, person_id, asked_at) VALUES (?, ?, ?) RETURNING id`, ch.ID, ch.Values["contact_id"], e.now()).Scan(&rating); err != nil {
		return err
	}
	mailbox, _, err := e.mailboxFor(ctx, tx, &kase{id: ch.ID, team: team, mailbox: box})
	if err != nil || mailbox == 0 {
		return err
	}
	stranger, allowed, err := e.automatic(ctx, tx, email)
	if err != nil || !allowed {
		return err
	}
	if opted, err := e.optedOut(ctx, tx, email); err != nil || opted {
		return err
	}
	rate, err := e.link("rate", rating)
	if err != nil {
		return err
	}
	request, err := e.link("request", ch.ID)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO outbox (purpose, mailbox_id, to_addresses, subject, body, created_at, send_at) VALUES ('csat', ?, json_array(?), ?, ?, ?, ?)`,
		mailbox, email, fmt.Sprintf("How did we do? [#%s]", str(ch.Values["number"])),
		fmt.Sprintf("Your request %s is solved. How did we do?\n\nGood: %s?score=good\nBad: %s?score=bad\n\n--\nView this request online: %s",
			map[bool]string{true: "#" + str(ch.Values["number"]), false: fmt.Sprintf("%q", str(ch.Values["subject"]))}[stranger], rate, rate, request),
		e.now(), e.now())
	return err
}

// automatic says how an automatic mail (a flow's reply, a rating asked) may go to an address:
// to a stranger, one that has never written to the company but was typed into a form, it
// carries none of their words; and no stranger is sent more than one a day. Writing in by mail,
// or from their page, makes them no stranger.
func (e *Engine) automatic(ctx context.Context, q queryer, address string) (stranger, allowed bool, err error) {
	var wrote, sent int
	err = q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM endpoint ep JOIN participant p ON p.endpoint_id = ep.id AND p.role = 'from' JOIN item i ON i.id = p.item_id
		WHERE ep.kind = 'email' AND ep.address = ?1 AND i.direction = 'in' AND (i.kind = 'email' OR i.created_through = 'customer')),
		(SELECT count(*) FROM outbox WHERE purpose IN ('flow', 'csat') AND to_addresses = json_array(?1) AND created_at > ?2)`,
		strings.ToLower(address), e.Now().AddDate(0, 0, -1).UTC().Format(stamp)).Scan(&wrote, &sent)
	return wrote == 0, wrote > 0 || sent == 0, err
}

// Mailboxes ------------------------------------------------------------------------------

// SupportMailbox is a support address, the team its cases go to, how it gives them out there
// (turn, fewest, or nil: the team holds them until someone takes one), and its state.
type SupportMailbox struct {
	ID       int64  `json:"id"`
	Address  string `json:"address"`
	Team     any    `json:"team_id"`
	TeamName any    `json:"team_id.name"`
	GiveOut  any    `json:"give_out"`
	System   string `json:"system"` // google, microsoft, standin
	State    string `json:"state"`  // connected, failing, reconnect, disconnected
	Active   bool   `json:"is_active"`
	Error    string `json:"error"`
	SyncedAt any    `json:"synced_at"`
}

// Mailboxes are the support mailboxes, for an Admin.
func (e *Engine) Mailboxes(ctx context.Context, v *Viewer) ([]SupportMailbox, error) {
	if err := admin(v); err != nil {
		return nil, err
	}
	out := []SupportMailbox{}
	err := each(ctx, e.db, `SELECT m.id, m.address, m.team_id, g.name, m.give_out, i.kind, n.state, m.is_active, m.error, m.synced_at FROM mailbox m JOIN connection n ON n.id = m.connection_id
		JOIN integration i ON i.id = n.integration_id LEFT JOIN _group g ON g.id = m.team_id WHERE m.kind = 'support' ORDER BY m.address`, nil, func(rows *sql.Rows) error {
		var m SupportMailbox
		err := rows.Scan(&m.ID, &m.Address, &m.Team, &m.TeamName, &m.GiveOut, &m.System, &m.State, &m.Active, &m.Error, &m.SyncedAt)
		out = append(out, m)
		return err
	})
	return out, err
}

// MailboxSpec is a support mailbox as Setup sends it: its address and team, how it gives
// cases out there ("" for not at all; left out, as it was), whether it is on, and for a new one
// the system it is connected through. Only the stand-in connects here yet.
type MailboxSpec struct {
	ID      int64   `json:"id"`
	Address string  `json:"address"`
	Team    *int64  `json:"team_id"`
	GiveOut *string `json:"give_out"`
	System  string  `json:"system"`
	Active  *bool   `json:"is_active"`
}

// SaveMailbox connects a support mailbox, or with an id changes its team or switches it off.
// For an Admin.
func (e *Engine) SaveMailbox(ctx context.Context, v *Viewer, m MailboxSpec) (int64, error) {
	if err := admin(v); err != nil {
		return 0, err
	}
	m.Address = strings.ToLower(strings.TrimSpace(m.Address))
	if m.ID == 0 && !emailForm.MatchString(m.Address) {
		return 0, &Error{Status: 400, Fields: []FieldError{{"address", "A mailbox's address is an email address, like support@example.com."}}}
	}
	if m.ID == 0 && cmp.Or(m.System, "standin") != "standin" {
		return 0, &Error{Status: 400, Fields: []FieldError{{"system", "Google and Microsoft mailboxes are connected in Connections, once they are here; the stand-in connects now."}}}
	}
	if m.GiveOut != nil && !slices.Contains([]string{"", "turn", "fewest"}, *m.GiveOut) || m.GiveOut != nil && *m.GiveOut != "" && m.Team == nil {
		return 0, refusingOn("give_out", i18n.T("mailbox.give_out", "A mailbox gives its cases out to its team, in turn or to whoever has fewest open: choose the team first."))
	}
	id := m.ID
	e.setup.Lock()
	defer e.setup.Unlock()
	err := e.write(ctx, v, func(w *work) error {
		if m.Team != nil {
			var one int
			if err := w.tx.QueryRowContext(w.ctx, `SELECT 1 FROM _group WHERE id = ?`, *m.Team).Scan(&one); err != nil {
				return cmpErr(ignore(err, sql.ErrNoRows), &Error{Status: 400, Fields: []FieldError{{"team_id", "There's no such team."}}})
			}
			// The team a mailbox's cases go to holds cases, and the customers who write to it.
			if err := w.exec(`INSERT OR IGNORE INTO team_object (team_id, object_id) VALUES (?1, ?2), (?1, ?3)`, *m.Team, w.c.objects["case"].ID, w.c.objects["contact"].ID); err != nil {
				return err
			}
		}
		if id != 0 {
			res, err := w.tx.ExecContext(w.ctx, `UPDATE mailbox SET team_id = ?1, give_out = iif(?1 IS NULL, NULL, nullif(coalesce(?2, give_out), '')), is_active = coalesce(?3, is_active)
				WHERE id = ?4 AND kind = 'support'`, m.Team, m.GiveOut, m.Active, id)
			if n, _ := res.RowsAffected(); err == nil && n == 0 {
				return refuse(404, "There's no such mailbox.")
			} else if err != nil {
				return err
			}
			return w.audit("connection", "changed", fmt.Sprint("mailbox ", id), m)
		}
		var integration int64
		if err := w.tx.QueryRowContext(w.ctx, `INSERT INTO integration (kind, state, created_at, created_by, updated_at) VALUES ('standin', 'ready', ?1, ?2, ?1)
			ON CONFLICT (kind) DO UPDATE SET updated_at = excluded.updated_at RETURNING id`, w.now, w.me()).Scan(&integration); err != nil {
			return err
		}
		var connection int64
		if err := w.tx.QueryRowContext(w.ctx, `INSERT INTO connection (integration_id, user_id, account, connected_at) VALUES (?, ?, ?, ?) RETURNING id`,
			integration, w.me(), m.Address, w.now).Scan(&connection); err != nil {
			return cmpErr(nil, &Error{Status: 400, Fields: []FieldError{{"address", "That address is connected already."}}})
		}
		err := w.tx.QueryRowContext(w.ctx, `INSERT INTO mailbox (connection_id, address, kind, team_id, give_out, user_id) VALUES (?, ?, 'support', ?, nullif(?, ''), ?) RETURNING id`,
			connection, m.Address, m.Team, m.GiveOut, w.me()).Scan(&id)
		if err != nil && strings.Contains(err.Error(), "UNIQUE") {
			return &Error{Status: 400, Fields: []FieldError{{"address", "That address is connected already."}}}
		} else if err != nil {
			return err
		}
		// Mail between the company's own addresses is never a customer's.
		_, domain, _ := strings.Cut(m.Address, "@")
		if err := w.exec(`INSERT INTO company_domain (domain) SELECT ? WHERE ? = 1 ON CONFLICT DO NOTHING`, domain, !slices.Contains(freeMail, domain)); err != nil {
			return err
		}
		if err := e.Queue(w.ctx, w.tx, "fetch_mail", fmt.Sprint(id), e.Now()); err != nil {
			return err
		}
		return w.audit("connection", "made", m.Address, map[string]any{"team_id": m.Team, "give_out": m.GiveOut, "system": "standin"})
	})
	if err != nil {
		return 0, err
	}
	return id, e.load(ctx)
}

// The way in ---------------------------------------------------------------------------

type supportBox struct {
	id, connection         int64
	address, kind, purpose string // kind: the system it is at; purpose: personal or support
	team, user             sql.NullInt64
	position               string
	give                   sql.NullString // how its cases are given out in its team, if they are
	capture                *capturer      // what a personal mailbox's mail is judged by, read once a slice
}

// boxOf is a mailbox that is on and connected, of a purpose ("" for either); nil otherwise.
func (e *Engine) boxOf(ctx context.Context, id int64, purpose string) (*supportBox, error) {
	b := &supportBox{}
	err := e.db.QueryRowContext(ctx, `SELECT m.id, m.connection_id, m.address, i.kind, m.kind, m.team_id, m.user_id, m.mail_position, m.give_out FROM mailbox m JOIN connection n ON n.id = m.connection_id
		JOIN integration i ON i.id = n.integration_id WHERE m.id = ? AND (m.kind = ?2 OR ?2 = '') AND m.is_active = 1 AND n.state = 'connected'`, id, purpose).Scan(
		&b.id, &b.connection, &b.address, &b.kind, &b.purpose, &b.team, &b.user, &b.position, &b.give)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return b, err
}

func (e *Engine) supportBox(ctx context.Context, id int64) (*supportBox, error) {
	return e.boxOf(ctx, id, "support")
}

// open is a mailbox's Mailbox; a connection that must be made again leaves it alone.
func (e *Engine) open(ctx context.Context, b *supportBox) (Mailbox, error) {
	return e.openMailbox(ctx, b.kind, b.address, b.connection)
}

// failedBox notes why a mailbox could not be read or written: a token no longer honoured is
// its connection's to be made again, anything else the mailbox's.
func (e *Engine) failedBox(ctx context.Context, b *supportBox, err error) error {
	if err == errReconnect {
		return nil
	}
	_, uerr := e.db.ExecContext(ctx, `UPDATE mailbox SET failures = failures + 1, error = ? WHERE id = ?`, cut("The mailbox could not be read: "+err.Error(), 500), b.id)
	e.Changed(Event{"connection", 0})
	return cmpErr(uerr, err)
}

// fetchMail reads what is new in a support mailbox, a message at a time, and moves its
// position past each one taken; then waits a minute. A support mailbox's first read starts
// from now: mail that arrived before it was connected is never made into cases.
func (e *Engine) fetchMail(ctx context.Context, j *Job) error {
	id, _ := strconv.ParseInt(j.About, 10, 64)
	b, err := e.supportBox(ctx, id)
	if err != nil || b == nil {
		j.Done = b == nil
		return err
	}
	j.Next = e.Now().Add(time.Minute)
	box, err := e.open(ctx, b)
	if err == errReconnect {
		return nil
	} else if err != nil {
		return err
	}
	if b.position == "" && b.kind != "standin" {
		if b.position, err = box.Start(ctx); err != nil {
			return e.waitOr(ctx, j, b, err)
		}
	}
	until := time.Now().Add(slice)
	for time.Now().Before(until) {
		got, next, err := box.Fetch(ctx, b.position)
		if err != nil {
			return e.waitOr(ctx, j, b, err)
		}
		for _, m := range got {
			if err := e.takeOrHold(ctx, b, m); err != nil {
				return err
			}
		}
		if _, err := e.db.ExecContext(ctx, `UPDATE mailbox SET mail_position = ?, synced_at = ?, failures = 0, error = '' WHERE id = ?`, next, e.now(), b.id); err != nil {
			return err
		}
		if b.position = next; len(got) == 0 {
			break
		}
	}
	return nil
}

// waitOr is what a slice does with an error from its system: a request to wait moves the job
// to then; a position too old starts again from now; anything else is the mailbox's error.
func (e *Engine) waitOr(ctx context.Context, j *Job, b *supportBox, err error) error {
	var wait *rateLimited
	switch {
	case errors.As(err, &wait):
		j.Next = e.Now().Add(wait.after)
		return nil
	case err == errGone:
		_, err = e.db.ExecContext(ctx, `UPDATE mailbox SET mail_position = '' WHERE id = ?`, b.id)
		return err
	}
	return e.failedBox(ctx, b, err)
}

var (
	marker  = regexp.MustCompile(`\[#([0-9A-Za-z-]{1,20})\]`)
	replied = regexp.MustCompile(`(?i)^\s*((re|fwd?|aw|sv)\s*:\s*)+`)
	quoted  = regexp.MustCompile(`(?m)^(On .+ wrote:|-----Original Message-----|From: .+ <[^>]+>)\s*$`)
)

// newPart is what a message added: its text above the thread it quotes.
func newPart(text string) string {
	if at := quoted.FindStringIndex(text); at != nil {
		text = text[:at[0]]
	}
	var kept []string
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), ">") {
			kept = append(kept, line)
		}
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}

// guard says why a message waits in the suspended list rather than becoming a case: from a
// blocked sender, an automatic reply, a loop of our own mail, or too many in an hour, from one
// sender or new cases at one address. "" lets it in.
func (e *Engine) guard(ctx context.Context, b *supportBox, m Message) (string, error) {
	h := lowered(m.Headers)
	from := strings.ToLower(m.From)
	var ours, blocked, lately, made int
	if err := e.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM mailbox WHERE address IN (?1, ?2)), coalesce((SELECT is_blocked FROM endpoint WHERE kind = 'email' AND address = ?1), 0),
		(SELECT count(*) FROM participant p JOIN endpoint ep ON ep.id = p.endpoint_id JOIN item i ON i.id = p.item_id WHERE ep.kind = 'email' AND ep.address = ?1 AND p.role = 'from' AND coalesce(i.created_at, i.occurred_at) > ?3)
		+ (SELECT count(*) FROM suspended_mail WHERE from_address = ?1 AND received_at > ?3),
		(SELECT count(*) FROM record r JOIN support_case s ON s.id = r.id WHERE r.object_id = ?4 AND r.deleted_at IS NULL AND r.created_at > ?3 AND s.mailbox_id = ?5)`,
		from, h["x-loop"], e.Now().Add(-time.Hour).UTC().Format(stamp), e.Catalog().objects["case"].ID, b.id).Scan(&ours, &blocked, &lately, &made); err != nil {
		return "", err
	}
	auto := autoSent(h)
	switch {
	case ours > 0:
		return "loop", nil
	case blocked == 1:
		return "blocked", nil
	case auto:
		return "automatic", nil
	case lately >= 20, made >= 200: // by one sender, or a storm that changes its address
		return "too_many", nil
	}
	return "", nil
}

// takeOrHold takes a message, and holds one it can't take as unreadable, with why, so that no
// message ever stops its mailbox.
func (e *Engine) takeOrHold(ctx context.Context, b *supportBox, m Message) (err error) {
	if report(m) {
		return e.undelivered(ctx, b, m)
	}
	defer func() {
		if failed := recover(); failed != nil {
			err = fmt.Errorf("%v", failed)
		}
		if err != nil && ctx.Err() == nil {
			why := "The desk could not read it."
			var refusal *Error
			if errors.As(err, &refusal) {
				why = refusal.Error()
			}
			err = e.hold(ctx, b, m, "unreadable", why)
		}
	}()
	return e.take(ctx, b, m, true)
}

// heldMost is how many held mails a mailbox keeps the words of in a day; past it, a held mail
// keeps who sent it, when, its subject and why.
const heldMost = 500

// hold puts a message in the suspended list, for a cause.
func (e *Engine) hold(ctx context.Context, b *supportBox, m Message, cause, reason string) error {
	var today int
	if err := e.db.QueryRowContext(ctx, `SELECT count(*) FROM suspended_mail WHERE mailbox_id = ? AND received_at > ?`, b.id, e.Now().AddDate(0, 0, -1).UTC().Format(stamp)).Scan(&today); err != nil {
		return err
	}
	body, isCut := cut(newPart(m.Text), 32<<10), today >= heldMost
	if isCut {
		body = ""
	}
	var names []string
	for _, a := range m.Files {
		names = append(names, cut(strings.Join(strings.Fields(a.Name), " "), 255))
	}
	_, err := e.db.ExecContext(ctx, `INSERT INTO suspended_mail (mailbox_id, cause, reason, from_address, from_name, subject, body, is_cut, dropped, ref, reply_to_ref, received_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, nullif(?, ''), nullif(?, ''), ?)`, b.id, cause, cut(reason, 1000), cut(m.From, 320), cut(m.Name, 255), cut(m.Subject, 255), body, isCut,
		cut(strings.Join(names, "\n"), 4000), cut(ref(m.ID), 1000), cut(ref(m.InReplyTo), 1000), e.now())
	return err
}

// answers is the case a person answered from the mailbox itself, in Gmail or Outlook: the one
// a message it sent names, when it went to that case's customer. 0 for any other mail it sent:
// the CRM's own, which says X-Loop or is on its case already, an automatic reply, or mail to
// someone else.
func (e *Engine) answers(ctx context.Context, m Message) (id int64, err error) {
	if bulk(m) || lowered(m.Headers)["x-loop"] != "" {
		return 0, nil
	}
	to, _ := json.Marshal(slices.Concat(m.To, m.Cc))
	err = e.db.QueryRowContext(ctx, `SELECT s.id FROM item i JOIN support_case s ON s.conversation_id = i.conversation_id JOIN record r ON r.id = s.id LEFT JOIN person p ON p.id = s.contact_id
		WHERE i.ref_key IN (SELECT value FROM json_each(?1)) AND r.deleted_at IS NULL AND NOT EXISTS (SELECT 1 FROM item WHERE ref_key = ?2)
		AND EXISTS (SELECT 1 FROM endpoint ep WHERE ep.kind = 'email' AND ep.address IN (SELECT value FROM json_each(?3)) AND (ep.person_id = s.contact_id OR ep.address = coalesce(nullif(p.email, ''), s.supplied_email)))
		ORDER BY i.id DESC LIMIT 1`, refKeys(m), refKey(ref(m.ID)), string(to)).Scan(&id)
	return id, ignore(err, sql.ErrNoRows)
}

// take turns one message to a support mailbox into what it is: held back, a new case, or a
// reply on its case; one it sent is our reply on its case, or nothing. With guarded false it
// was released from the suspended list.
func (e *Engine) take(ctx context.Context, b *supportBox, m Message, guarded bool) error {
	// A sender is an address, or with a name around it the address in it; anything else is
	// no one, whose mail makes a case of no one's.
	if a, err := mail.ParseAddress(m.From); err == nil {
		m.From, m.Name = a.Address, cmp.Or(m.Name, a.Name)
	}
	m.Name = cut(strings.TrimSpace(m.Name), 255)
	if m.From = strings.ToLower(strings.TrimSpace(m.From)); !emailForm.MatchString(m.From) {
		m.From = ""
	}
	if m.Date.IsZero() || m.Date.After(e.Now()) {
		m.Date = e.Now()
	}
	text := newPart(m.Text)
	var answered int64
	if m.Sent {
		var err error
		if answered, err = e.answers(ctx, m); err != nil || answered == 0 {
			return err
		}
	} else if guarded {
		cause, err := e.guard(ctx, b, m)
		if err != nil || cause != "" {
			return cmpErr(err, e.hold(ctx, b, m, cause, ""))
		}
	}
	files, dropped, err := e.arriving(ctx, m.Files)
	defer e.unstage(files)
	if err != nil {
		return err
	}
	if len(m.notKept) > 0 {
		dropped = append([]string{"These attachments were not kept while this mail was held: " + strings.Join(m.notKept, ", ") + "."}, dropped...)
	}
	if len(dropped) > 0 {
		text = strings.TrimSpace(text + "\n\n" + strings.Join(dropped, "\n"))
	}
	filing.Lock()
	defer filing.Unlock()
	for _, f := range files {
		if err := e.keep(f.info, f.part); err != nil {
			return err
		}
	}
	system := &Viewer{Admin: true, Through: "mail"}
	return e.write(ctx, system, func(w *work) error {
		w.ctx = context.WithValue(w.ctx, joined{}, w)
		if m.ID != "" {
			var seen int
			if err := w.tx.QueryRowContext(w.ctx, `SELECT count(*) FROM item WHERE ref_key = ? AND ref = ?`, refKey(ref(m.ID)), ref(m.ID)).Scan(&seen); err != nil || seen > 0 {
				return err
			}
		}
		var from int64
		var person sql.NullInt64
		var contact any
		var err error
		if m.From != "" {
			if from, person, _, err = w.address(m.From, m.Name); err != nil {
				return err
			}
		}
		var found *kase
		if m.Sent {
			found, err = w.e.kase(w.ctx, w.tx, answered)
		} else {
			found, err = w.threadOf(m, from)
		}
		if err != nil {
			return err
		}
		k, err := w.e.survivor(w.ctx, w.tx, found)
		if err != nil {
			return err
		}
		if m.From != "" && !m.Sent {
			if contact, err = w.customer(m.From, m.Name, person); err != nil {
				return err
			}
		}
		var parent any
		if k != nil && !m.Sent && category(w.c.stageOf(k.stage)) == "closed" {
			parent, k = k.id, nil
		}
		made := k == nil
		if made {
			subject := strings.TrimSpace(marker.ReplaceAllString(replied.ReplaceAllString(m.Subject, ""), ""))
			values := map[string]any{"subject": cut(cmp.Or(subject, "(no subject)"), 255), "description": cut(text, 32<<10), "origin": "Email", "contact_id": contact, "parent_id": parent}
			if values["account_id"], err = w.accountOf(contact); err != nil {
				return err
			}
			if b.team.Valid {
				values["owner_team_id"] = b.team.Int64
			} else if b.user.Valid {
				values["owner_id"] = b.user.Int64
			}
			if contact == nil {
				values["supplied_email"], values["supplied_name"] = nullable(m.From), cut(m.Name, 255)
			}
			id, err := w.create("case", values)
			if err != nil {
				return err
			}
			if err := w.exec(`UPDATE support_case SET mailbox_id = ?, customer_replied_at = ? WHERE id = ?`, b.id, m.Date.UTC().Format(stamp), id); err != nil {
				return err
			}
			if b.team.Valid && b.give.Valid {
				if _, _, err := w.give(id, b.team.Int64, b.give.String, turn{mailbox: b.id}); err != nil {
					return err
				}
			}
			if k, err = w.e.kase(w.ctx, w.tx, id); err != nil {
				return err
			}
		}
		into := k.conversation
		if !made && apart(found, k) {
			into = found.conversation
		}
		var to, cc []int64
		for _, list := range []struct {
			in  []string
			out *[]int64
		}{{m.To, &to}, {m.Cc, &cc}} {
			for _, a := range list.in {
				if emailForm.MatchString(strings.ToLower(strings.TrimSpace(a))) {
					end, _, _, err := w.address(a, "")
					if err != nil {
						return err
					}
					*list.out = append(*list.out, end)
				}
			}
		}
		subject := m.Subject
		if strings.EqualFold(strings.TrimSpace(replied.ReplaceAllString(marker.ReplaceAllString(subject, ""), "")), k.subject) {
			subject = ""
		}
		direction, delivery := "in", any(nil)
		if m.Sent {
			direction, delivery = "out", "sent"
		}
		item, err := w.say(into, said{kind: "email", direction: direction, public: true, at: m.Date.UTC().Format(stamp), subject: cut(subject, 255), ref: ref(m.ID),
			replyTo: ref(m.InReplyTo), mailbox: b.id, delivery: delivery, files: len(files) > 0, body: text, from: from, to: to, cc: cc})
		if err != nil {
			return err
		}
		for _, f := range files {
			f.info.Record = k.id
			if err := w.file(f.info, item); err != nil {
				return err
			}
		}
		if contact != nil {
			if err := w.exec(`INSERT INTO conversation_link (conversation_id, record_id, reason, created_at) VALUES (?, ?, 'participant', ?) ON CONFLICT DO NOTHING`, into, contact, w.now); err != nil {
				return err
			}
		}
		if err := w.exec(`UPDATE record SET last_activity_at = ? WHERE id = ?`, w.now, k.id); err != nil {
			return err
		}
		w.events = append(w.events, Event{"case", k.id})
		if made {
			return nil
		}
		if m.Sent {
			return w.answeredThere(k)
		}
		return w.customerWrote(k)
	})
}

// arrived is a customer's file staged on its way in: what it is, and its bytes beside the store.
type arrived struct {
	info *FileInfo
	part string
}

// arriving stages the files a customer sends, by mail or with a form, each read once and
// never more than the largest file the CRM keeps, and no more in a day than mailFilesMost;
// what is not kept is named in a sentence for the message it came with. unstage removes what
// keep did not put in the store.
func (e *Engine) arriving(ctx context.Context, list []Attachment) ([]arrived, []string, error) {
	var files []arrived
	var dropped []string
	var today int64
	if err := e.db.QueryRowContext(ctx, `SELECT coalesce(sum(f.size), 0) FROM file f JOIN item i ON i.id = f.item_id WHERE i.direction = 'in' AND f.created_at > ?`,
		e.Now().AddDate(0, 0, -1).UTC().Format(stamp)).Scan(&today); err != nil {
		return files, nil, err
	}
	for _, a := range list {
		over := fmt.Sprintf("%s was over 25 MB, so it was not kept.", a.Name)
		if a.Size > FileMost {
			dropped = append(dropped, over)
			continue
		}
		if today+a.Size > mailFilesMost {
			dropped = append(dropped, fmt.Sprintf("%s was not kept: more files than the CRM keeps in a day came by mail.", a.Name))
			continue
		}
		body, err := a.Open()
		if err != nil {
			return files, nil, err
		}
		info, part, err := e.stage(a.Name, body)
		body.Close()
		var refusal *Error
		if errors.As(err, &refusal) {
			if e.Data.Remove(part); refusal.Status == 413 {
				dropped = append(dropped, over)
			}
			continue
		}
		if part != "" {
			files = append(files, arrived{info, part})
		}
		if err != nil {
			return files, nil, err
		}
		today += info.Size
	}
	return files, dropped, nil
}

func (e *Engine) unstage(files []arrived) {
	for _, f := range files {
		e.Data.Remove(f.part)
	}
}

// mailFilesMost is what mail may bring in files in a day, so that strangers never fill the
// disk the records share.
const mailFilesMost = 200 << 20

func ref(id string) string {
	if id = strings.TrimSpace(id); id == "" {
		return ""
	}
	if !strings.HasPrefix(id, "<") {
		id = "<" + id + ">"
	}
	return "rfc822:" + id
}

func cut(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// threadOf is the case a message answers: by the mail's own headers, then by the marker in
// its subject. A reply joins only a case its sender is already on (the customer, or someone on
// its mail), so a forged header joins nothing.
func (w *work) threadOf(m Message, from int64) (*kase, error) {
	var found *kase
	ids := []string{m.InReplyTo}
	for i := len(m.References) - 1; i >= 0; i-- {
		ids = append(ids, m.References[i])
	}
	for _, id := range ids {
		r := ref(id)
		if r == "" {
			continue
		}
		var c int64
		err := w.tx.QueryRowContext(w.ctx, `SELECT s.id FROM item i JOIN support_case s ON s.conversation_id = i.conversation_id WHERE i.ref_key = ? AND i.ref = ?`, refKey(r), r).Scan(&c)
		if err == sql.ErrNoRows {
			continue
		} else if err != nil {
			return nil, err
		}
		if found, err = w.e.kase(w.ctx, w.tx, c); err != nil {
			return nil, err
		}
		break
	}
	if found == nil {
		if mk := marker.FindStringSubmatch(m.Subject); mk != nil {
			var c int64
			if err := w.tx.QueryRowContext(w.ctx, `SELECT id FROM support_case WHERE number = ?`, mk[1]).Scan(&c); err != nil && err != sql.ErrNoRows {
				return nil, err
			} else if err == nil {
				if found, err = w.e.kase(w.ctx, w.tx, c); err != nil {
					return nil, err
				}
			}
		}
	}
	if found == nil || found.deleted {
		return nil, nil
	}
	var on int
	if err := w.tx.QueryRowContext(w.ctx, `SELECT count(*) FROM endpoint ep WHERE ep.id = ?1 AND (ep.person_id IS ?2 AND ?2 IS NOT NULL OR ep.address = ?3
		OR EXISTS (SELECT 1 FROM participant p JOIN item i ON i.id = p.item_id WHERE p.endpoint_id = ?1 AND i.conversation_id = ?4))`,
		from, found.contact, found.email, found.conversation).Scan(&on); err != nil || on == 0 {
		return nil, err
	}
	return found, nil
}

// accountOf is the account a customer belongs to, which their case is filed under too.
func (w *work) accountOf(contact any) (any, error) {
	var account any
	err := w.tx.QueryRowContext(w.ctx, `SELECT account_id FROM person WHERE id = ?`, contact).Scan(&account)
	return account, ignore(err, sql.ErrNoRows)
}

// customer is the contact a sender is: the person their address already belongs to if that
// is a contact, else a contact with that email, else one made for them, at the account whose
// domain they write from. nil for an address at the company's own domain.
func (w *work) customer(address, name string, person sql.NullInt64) (any, error) {
	_, domain, _ := strings.Cut(address, "@")
	var own int
	if err := w.tx.QueryRowContext(w.ctx, `SELECT count(*) FROM company_domain WHERE domain = ?`, domain).Scan(&own); err != nil || own > 0 {
		return nil, err
	}
	contact := w.c.objects["contact"]
	if person.Valid {
		if o, err := w.readable(person.Int64); err == nil && o == contact {
			return person.Int64, nil
		}
	}
	found, err := w.e.list(w.ctx, w.tx, w.c, nil, Query{Object: "contact", Fields: []string{"id"}, Filters: []Filter{{"email", "=", address}}, Sort: []string{"id"}, Limit: 1, free: true})
	if err != nil {
		return nil, err
	}
	var id int64
	if len(found.Records) == 1 {
		id = found.Records[0]["id"].(int64)
	} else {
		first, last, _ := strings.Cut(strings.TrimSpace(name), " ")
		if last == "" {
			first, last = "", cmp.Or(first, strings.SplitN(address, "@", 2)[0])
		}
		values := map[string]any{"first_name": nullable(first), "last_name": cut(last, 80), "email": address, "source": nil}
		var account int64
		if err := w.tx.QueryRowContext(w.ctx, `SELECT account_id FROM account_domain WHERE domain = ?`, domain).Scan(&account); err == nil {
			values["account_id"] = account
		} else if err != sql.ErrNoRows {
			return nil, err
		}
		delete(values, "source")
		if id, err = w.create("contact", values); err != nil {
			return nil, err
		}
	}
	return id, w.exec(`UPDATE endpoint SET person_id = ? WHERE kind = 'email' AND address = ? AND user_id IS NULL`, id, address)
}

// The way out ---------------------------------------------------------------------------

// automatic are the outbox's purposes no one wrote by hand to the person it goes to: what
// someone who asked for no automatic mail is never sent. A booking's mail they asked for; a
// notice and a report go to colleagues.
var automatic = map[string]bool{"flow": true, "sequence": true, "csat": true}

// sendMail sends what waits in the outbox through its mailbox, threaded, and marks the item
// that logs it as sent; a send that fails is tried again, five times in all. Mail goes through
// the mailbox it names; else a person's mail (a message, a sequence's, a booking's) through
// its sender's own mailbox, a notice or a report through the mailbox Setup names for them,
// and the rest through the first support mailbox. Mail with no mailbox to go through waits for
// one. Then it waits a minute.
func (e *Engine) sendMail(ctx context.Context, j *Job) error {
	j.Next = e.Now().Add(time.Minute)
	type out struct {
		id, tries                         int64
		mailbox, item, enrolment          sql.NullInt64
		to, cc, subject, body, files, ref string
		purpose, bcc                      string
	}
	var waiting []out
	if err := each(ctx, e.db, `SELECT o.id, o.tries, coalesce(o.mailbox_id,
			CASE WHEN o.purpose IN ('message', 'sequence', 'booking') THEN (SELECT m.id FROM mailbox m JOIN connection n ON n.id = m.connection_id WHERE m.kind = 'personal' AND m.user_id = o.user_id AND m.is_active = 1 AND n.state = 'connected' ORDER BY m.id LIMIT 1) END,
			CASE WHEN o.purpose IN ('notice', 'report') THEN (SELECT m.id FROM company c JOIN mailbox m ON m.id = c.notice_mailbox_id JOIN connection n ON n.id = m.connection_id WHERE m.is_active = 1 AND n.state = 'connected') END,
			CASE WHEN o.purpose NOT IN ('message', 'sequence') THEN (SELECT m.id FROM mailbox m JOIN connection n ON n.id = m.connection_id WHERE m.kind = 'support' AND m.is_active = 1 AND n.state = 'connected' ORDER BY m.id LIMIT 1) END),
		o.item_id, o.enrolment_id, o.to_addresses, o.cc_addresses, o.subject, o.body, o.file_ids, coalesce(o.reply_to_ref, ''), o.purpose, o.bcc_addresses FROM outbox o WHERE o.state = 'waiting' AND o.send_at <= ? ORDER BY o.send_at, o.id LIMIT 50`,
		[]any{e.now()}, func(rows *sql.Rows) error {
			var o out
			err := rows.Scan(&o.id, &o.tries, &o.mailbox, &o.item, &o.enrolment, &o.to, &o.cc, &o.subject, &o.body, &o.files, &o.ref, &o.purpose, &o.bcc)
			waiting = append(waiting, o)
			return err
		}); err != nil {
		return err
	}
	for _, o := range waiting {
		if automatic[o.purpose] {
			// Whoever asked for no automatic mail since it was queued is not sent it.
			var opted []string
			for _, a := range addressesOf(o.to, o.cc) {
				if no, err := e.optedOut(ctx, e.db, a); err != nil {
					return err
				} else if no {
					opted = append(opted, a)
				}
			}
			if len(opted) > 0 {
				if _, err := e.db.ExecContext(ctx, `UPDATE outbox SET state = 'failed', error = ? WHERE id = ?`, "Not sent: "+strings.Join(opted, ", ")+" asked for no automatic mail.", o.id); err != nil {
					return err
				}
				if o.item.Valid {
					if _, err := e.db.ExecContext(ctx, `UPDATE item SET delivery = 'failed' WHERE id = ?`, o.item.Int64); err != nil {
						return err
					}
				}
				continue
			}
		}
		if !o.mailbox.Valid {
			continue
		}
		b, err := e.boxOf(ctx, o.mailbox.Int64, "")
		if err != nil {
			return err
		}
		if b == nil {
			continue
		}
		box, err := e.open(ctx, b)
		if err == errReconnect {
			continue
		} else if err != nil {
			return err
		}
		m := Message{From: b.address, Subject: strings.Join(strings.Fields(o.subject), " "), Text: o.body, Date: e.Now(), Headers: map[string]string{"X-Loop": b.address, "Auto-Submitted": "no"}}
		json.Unmarshal([]byte(o.to), &m.To)
		json.Unmarshal([]byte(o.cc), &m.Cc)
		json.Unmarshal([]byte(o.bcc), &m.Bcc)
		if b.purpose == "personal" {
			m.Headers = map[string]string{}
		}
		var id string
		if o.item.Valid {
			if err := e.db.QueryRowContext(ctx, `SELECT coalesce(ref, '') FROM item WHERE id = ?`, o.item.Int64).Scan(&id); err != nil {
				return err
			}
			if err := each(ctx, e.db, `SELECT ref FROM item WHERE conversation_id = (SELECT conversation_id FROM item WHERE id = ?1) AND ref IS NOT NULL AND id < ?1 ORDER BY id DESC LIMIT 10`,
				[]any{o.item.Int64}, func(rows *sql.Rows) error {
					var r string
					err := rows.Scan(&r)
					m.References = append([]string{strings.TrimPrefix(r, "rfc822:")}, m.References...)
					return err
				}); err != nil {
				return err
			}
		}
		if o.enrolment.Valid {
			link, err := e.unsubscribeLink(ctx, o.enrolment.Int64)
			if err != nil {
				return err
			}
			m.Headers["List-Unsubscribe"], m.Headers["List-Unsubscribe-Post"] = "<"+link+">", "List-Unsubscribe=One-Click"
		}
		m.ID = cmp.Or(strings.TrimPrefix(id, "rfc822:"), messageID(b.address))
		m.InReplyTo = strings.TrimPrefix(o.ref, "rfc822:")
		var files []int64
		json.Unmarshal([]byte(o.files), &files)
		for _, f := range files {
			info, _, err := e.file(ctx, e.db, f)
			if err != nil {
				continue
			}
			m.Files = append(m.Files, Attachment{info.Name, info.Size, func() (io.ReadCloser, error) { return e.Data.Open(stored(info.sha)) }})
		}
		state, delivery, problem := "sent", "sent", ""
		var sent any = e.now()
		went, err := box.Send(ctx, m)
		var wait *rateLimited
		if errors.As(err, &wait) {
			j.Next = e.Now().Add(wait.after)
			return nil
		}
		if err != nil {
			state, delivery, problem, sent = "waiting", "waiting", err.Error(), nil
			if o.tries >= 4 || err == errReconnect {
				state, delivery = "failed", "failed"
			}
		}
		if _, err := e.db.ExecContext(ctx, `UPDATE outbox SET state = ?, tries = tries + 1, error = ?, sent_at = ?, body_html = '' WHERE id = ?`, state, problem, sent, o.id); err != nil {
			return err
		}
		if state == "sent" {
			if _, err := e.db.ExecContext(ctx, `UPDATE notification SET mailed_at = ? WHERE id = (SELECT notification_id FROM outbox WHERE id = ?)`, sent, o.id); err != nil {
				return err
			}
		}
		if o.item.Valid {
			// The system may send it with a Message-ID of its own: that is what a reply names.
			if went != "" && "rfc822:"+went != ref(m.ID) {
				if _, err := e.db.ExecContext(ctx, `UPDATE item SET ref = ?1, ref_key = ?2 WHERE id = ?3 AND NOT EXISTS (SELECT 1 FROM item WHERE ref_key = ?2)`, ref(went), refKey(ref(went)), o.item.Int64); err != nil {
					return err
				}
			}
			if _, err := e.db.ExecContext(ctx, `UPDATE item SET delivery = ? WHERE id = ?`, delivery, o.item.Int64); err != nil {
				return err
			}
			e.Changed(Event{"activity", o.item.Int64})
		}
	}
	return nil
}

// Held back ---------------------------------------------------------------------------

// Held is mail a support mailbox received and did not make a case of, and why.
type Held struct {
	ID       int64  `json:"id"`
	Mailbox  string `json:"mailbox"`
	Cause    string `json:"cause"`  // blocked, automatic, loop, too_many, unreadable
	Reason   string `json:"reason"` // unreadable: why the desk could not take it
	From     string `json:"from_address"`
	Name     string `json:"from_name"`
	Subject  string `json:"subject"`
	Body     string `json:"body"`
	Cut      bool   `json:"is_cut"`  // held past the mailbox's share for a day: its words were not kept
	Dropped  string `json:"dropped"` // the attachments it came with, one a line, which held mail does not keep
	Received string `json:"received_at"`
}

// handles says the viewer handles a support desk's mail: an Admin, or a role that makes cases.
// Answered with the condition on a held mail's mailbox (aliased m) that it is theirs: any for
// an Admin, else one of their teams' or one with no team, while it is still a desk's.
func (e *Engine) handles(v *Viewer) (string, error) {
	if v == nil || !e.Access.May(v, e.Catalog().objects["case"], "create") {
		return "", refuse(403, "Only someone who makes cases sees held mail.")
	}
	if v.Admin {
		return "1", nil
	}
	return fmt.Sprintf("(m.kind = 'support' AND (m.team_id IS NULL OR m.team_id IN (%s)))", ints(append([]int64{0}, v.Teams...))), nil
}

// Suspended is the mail held back, newest first.
func (e *Engine) Suspended(ctx context.Context, v *Viewer) ([]Held, error) {
	theirs, err := e.handles(v)
	if err != nil {
		return nil, err
	}
	out := []Held{}
	err = each(ctx, e.db, `SELECT s.id, m.address, s.cause, s.reason, s.from_address, s.from_name, s.subject, s.body, s.is_cut, s.dropped, s.received_at FROM suspended_mail s JOIN mailbox m ON m.id = s.mailbox_id
		WHERE `+theirs+` ORDER BY s.received_at DESC, s.id DESC LIMIT 200`, nil, func(rows *sql.Rows) error {
		var h Held
		err := rows.Scan(&h.ID, &h.Mailbox, &h.Cause, &h.Reason, &h.From, &h.Name, &h.Subject, &h.Body, &h.Cut, &h.Dropped, &h.Received)
		out = append(out, h)
		return err
	})
	return out, err
}

// Release makes held mail what it would have been, a case or a reply on one, and lets its
// sender in again if they were blocked.
func (e *Engine) Release(ctx context.Context, v *Viewer, id int64) error {
	theirs, err := e.handles(v)
	if err != nil {
		return err
	}
	var m Message
	var box int64
	var received string
	var replyTo, refText sql.NullString
	var dropped string
	if err := e.db.QueryRowContext(ctx, `SELECT s.mailbox_id, s.from_address, s.from_name, s.subject, s.body, s.dropped, s.ref, s.reply_to_ref, s.received_at FROM suspended_mail s
		JOIN mailbox m ON m.id = s.mailbox_id WHERE s.id = ? AND `+theirs, id).Scan(
		&box, &m.From, &m.Name, &m.Subject, &m.Text, &dropped, &refText, &replyTo, &received); err != nil {
		return cmpErr(ignore(err, sql.ErrNoRows), refuse(404, "There's no such held mail."))
	}
	m.ID, m.InReplyTo, m.Date = strings.TrimPrefix(refText.String, "rfc822:"), strings.TrimPrefix(replyTo.String, "rfc822:"), instant(received)
	if dropped != "" {
		m.notKept = strings.Split(dropped, "\n")
	}
	b, err := e.supportBox(ctx, box)
	if err != nil {
		return err
	}
	if b == nil {
		return refuse(409, "Its mailbox is switched off: switch it on to release its mail.")
	}
	if _, err := e.db.ExecContext(ctx, `UPDATE endpoint SET is_blocked = 0 WHERE kind = 'email' AND address = ?`, m.From); err != nil {
		return err
	}
	if err := e.take(ctx, b, m, false); err != nil {
		return err
	}
	_, err = e.db.ExecContext(ctx, `DELETE FROM suspended_mail WHERE id = ?`, id)
	return err
}

// Discard deletes held mail, and with block, keeps its sender's mail held from now on.
func (e *Engine) Discard(ctx context.Context, v *Viewer, id int64, block bool) error {
	theirs, err := e.handles(v)
	if err != nil {
		return err
	}
	return e.write(ctx, v, func(w *work) error {
		var from string
		if err := w.tx.QueryRowContext(w.ctx, `DELETE FROM suspended_mail WHERE id = ? AND mailbox_id IN (SELECT id FROM mailbox m WHERE `+theirs+`) RETURNING from_address`, id).Scan(&from); err != nil {
			return cmpErr(ignore(err, sql.ErrNoRows), refuse(404, "There's no such held mail."))
		}
		if !block {
			return nil
		}
		_, _, _, err := w.address(from, "")
		if err == nil {
			err = w.exec(`UPDATE endpoint SET is_blocked = 1 WHERE kind = 'email' AND address = ?`, from)
		}
		return err
	})
}

// Resend puts a reply that did not reach its customer (it failed, or came back) in the outbox
// again, to the address the case has now, for someone who may change the case.
func (e *Engine) Resend(ctx context.Context, v *Viewer, id, item int64) error {
	return e.write(ctx, v, func(w *work) error {
		if _, _, err := w.mine("case", id); err != nil {
			return err
		}
		k, err := e.kase(w.ctx, w.tx, id)
		if err != nil {
			return err
		}
		if k.email == "" {
			return refuse(409, "The customer has no address: add one, then try again.")
		}
		var outbox int64
		err = w.tx.QueryRowContext(w.ctx, `SELECT o.id FROM outbox o JOIN item i ON i.id = o.item_id WHERE i.id = ? AND i.conversation_id = ? AND i.delivery IN ('failed', 'bounced')`,
			item, k.conversation).Scan(&outbox)
		if err == sql.ErrNoRows {
			return refuse(409, "Only a reply that did not reach the customer is sent again.")
		} else if err != nil {
			return err
		}
		if err := w.exec(`UPDATE outbox SET state = 'waiting', tries = 0, error = '', send_at = ?, to_addresses = json_array(?) WHERE id = ?`, w.now, k.email, outbox); err != nil {
			return err
		}
		w.events = append(w.events, Event{"case", id})
		return w.exec(`UPDATE item SET delivery = 'waiting' WHERE id = ?`, item)
	})
}

// addressesOf are the addresses of an outbox row's To and Cc, as JSON.
func addressesOf(lists ...string) []string {
	var out []string
	for _, l := range lists {
		var got []string
		json.Unmarshal([]byte(l), &got)
		out = append(out, got...)
	}
	return out
}
