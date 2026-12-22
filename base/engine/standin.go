package engine

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

// StandIn is a mail system held in memory: mail delivered to an address is fetched from it, mail
// that arrived before it was connected is read back by a first sync, and mail sent from one is
// kept to be read back.
type StandIn struct {
	mu            sync.Mutex
	in, out, past map[string][]Message
	Unhealthy     error // when set, every call fails with it
}

func newStandIn() *StandIn {
	return &StandIn{in: map[string][]Message{}, out: map[string][]Message{}, past: map[string][]Message{}}
}

// Deliver puts a message in the mailbox at an address, as if it had arrived.
func (s *StandIn) Deliver(to string, m Message) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.in[strings.ToLower(to)] = append(s.in[strings.ToLower(to)], m)
}

// Arrived puts a message in the mailbox at an address as if it had arrived before it was
// connected, for a first sync to read back.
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
	return nil, Refusing(404, i18n.T("mailbox.gone", "The mailbox no longer has that message."))
}

// Practice connects a mailbox at the stand-in, a person's own or the company's, for trying mail out
// before the company's app is set up. For an Admin.
func (e *Engine) Practice(ctx context.Context, v *Viewer, kind, address string) (connection int64, err error) {
	if err := OnlyAdmin(v); err != nil {
		return 0, err
	}
	b := &Box{Address: strings.ToLower(strings.TrimSpace(address)), System: "standin", Kind: kind, User: sql.NullInt64{Int64: v.ID, Valid: kind == "personal"}}
	if !EmailForm.MatchString(b.Address) {
		return 0, RefusingOn("address", i18n.T("mailbox.address", "A mailbox's address is an email address, like support@example.com."))
	}
	err = e.Write(ctx, v, func(w *Work) error {
		var integration int64
		if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO integration (kind, state, created_at, created_by, updated_at) VALUES ('standin', 'ready', ?1, ?2, ?1)
			ON CONFLICT (kind) DO UPDATE SET updated_at = excluded.updated_at RETURNING id`, w.Now, w.Me()).Scan(&integration); err != nil {
			return err
		}
		if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO connection (integration_id, user_id, account, granted, connected_at) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (integration_id, account) WHERE state <> 'disconnected' DO UPDATE SET state = 'connected', error = '' RETURNING id`,
			integration, v.ID, b.Address, strings.Join(e.system("standin").Scopes, " "), w.Now).Scan(&b.Connection); err != nil {
			return err
		}
		if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO mailbox (connection_id, address, kind, user_id) VALUES (?, ?, ?, ?)
			ON CONFLICT (address) DO UPDATE SET connection_id = excluded.connection_id, is_active = 1, failures = 0, error = '' WHERE mailbox.kind = excluded.kind AND mailbox.user_id IS excluded.user_id
			RETURNING id`, b.Connection, b.Address, kind, b.User).Scan(&b.ID); err != nil {
			return CmpErr(Ignore(err, sql.ErrNoRows), taken(b.Address))
		}
		if err := w.boxJoined(b); err != nil {
			return err
		}
		w.Events = append(w.Events, Event{Object: "connection", ID: 0})
		return w.Audit("connection", "made", b.Address, map[string]any{"system": "standin", "mailbox": kind})
	})
	if err != nil {
		return 0, err
	}
	return b.Connection, e.Load(ctx)
}
