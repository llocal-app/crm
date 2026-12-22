package engine

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

// Calendars, at a seam of the same kind as mail's: a person's calendar at the system that
// holds it, read for what changed since a position, asked when it is busy, and written to
// for events about the CRM's records.

// CalEvent is one event as a calendar gives it and takes it.
type CalEvent struct {
	ID          string // the system's own id; empty for one not there yet
	Subject     string
	Description string
	Location    string
	Start, End  time.Time
	AllDay      bool
	Attendees   []string // their addresses
	Organizer   string
	Names       map[string]string // the name each attendee or the organizer came with, by address
	Private     bool              // marked private at the calendar: never captured
	Mine        string            // the calendar's own person's answer: organizer, accepted, tentative, declined or none
	Busy        bool
	Cancelled   bool
	Meeting     string // asked of Put: "meet" or "teams" makes a link to the meeting; "none" makes none
	MeetingURL  string // the link to join it
	URL         string // where a person opens it at the system
}

// Calendar is one person's calendar.
//
//   - Changes is what changed since a position, a page at a time, and the position after:
//     "" reads from 30 days back; a position the system no longer knows is base.ErrGone.
//   - Busy is when the calendar is taken between two times; it says nothing else of them.
//   - Put makes an event, or with an ID changes one, and answers it as the system has it.
//   - Cancel removes one, telling its attendees.
type Calendar interface {
	Changes(ctx context.Context, position string) ([]CalEvent, string, error)
	Busy(ctx context.Context, from, to time.Time) ([][2]time.Time, error)
	Put(ctx context.Context, ev CalEvent) (CalEvent, error)
	Cancel(ctx context.Context, id string) error
}

// openCalendar is the Calendar of a person's mailbox, by the system it is connected through.
func (e *Engine) openCalendar(ctx context.Context, b *supportBox) (Calendar, error) {
	switch b.System {
	case "standin":
		return e.StandIn.calendar(b.Address), nil
	case "google":
		c, err := e.Conn(ctx, b.Connection)
		return googleCalendar{e, c}, err
	}
	c, err := e.Conn(ctx, b.Connection)
	return outlookCalendar{e, c, b.Address}, err
}

// StandIn is the stand-in with a calendar at each address.
type StandIn struct {
	*base.StandIn
	mu  sync.Mutex
	cal map[string]*standInCalendar
	// Real makes it stand for a real mailbox, which answers every case, as the tests of mail
	// need. Unset, as in the demo, it answers only the cases that came in through it.
	Real bool
}

func newStandIn(mail *base.StandIn) *StandIn {
	return &StandIn{StandIn: mail, cal: map[string]*standInCalendar{}}
}

// standInCalendar is an address's calendar held in memory: every change is kept in order,
// and a position is how many have been read.
type standInCalendar struct {
	s       *StandIn
	address string
	log     []CalEvent
	n       int
}

func (s *StandIn) calendar(address string) *standInCalendar {
	s.mu.Lock()
	defer s.mu.Unlock()
	address = strings.ToLower(address)
	if s.cal[address] == nil {
		s.cal[address] = &standInCalendar{s: s, address: address}
	}
	return s.cal[address]
}

// Schedule puts an event on an address's calendar, as if someone had made it there.
func (s *StandIn) Schedule(address string, ev CalEvent) CalEvent {
	got, _ := s.calendar(address).Put(context.Background(), ev)
	return got
}

// Events are an address's events as its calendar has them now.
func (s *StandIn) Events(address string) []CalEvent {
	k := s.calendar(address)
	s.mu.Lock()
	defer s.mu.Unlock()
	return k.now()
}

func (k *standInCalendar) now() []CalEvent {
	latest := map[string]CalEvent{}
	var order []string
	for _, ev := range k.log {
		if _, seen := latest[ev.ID]; !seen {
			order = append(order, ev.ID)
		}
		latest[ev.ID] = ev
	}
	var out []CalEvent
	for _, id := range order {
		if !latest[id].Cancelled {
			out = append(out, latest[id])
		}
	}
	return out
}

func (k *standInCalendar) Changes(_ context.Context, position string) ([]CalEvent, string, error) {
	k.s.mu.Lock()
	defer k.s.mu.Unlock()
	if k.s.Unhealthy != nil {
		return nil, position, k.s.Unhealthy
	}
	from, _ := strconv.Atoi(position)
	from = min(from, len(k.log))
	got := k.log[from:min(from+50, len(k.log))]
	return slices.Clone(got), strconv.Itoa(from + len(got)), nil
}

func (k *standInCalendar) Busy(_ context.Context, from, to time.Time) ([][2]time.Time, error) {
	k.s.mu.Lock()
	defer k.s.mu.Unlock()
	if k.s.Unhealthy != nil {
		return nil, k.s.Unhealthy
	}
	var out [][2]time.Time
	for _, ev := range k.now() {
		if ev.Busy && ev.Start.Before(to) && ev.End.After(from) {
			out = append(out, [2]time.Time{ev.Start, ev.End})
		}
	}
	return out, nil
}

func (k *standInCalendar) Put(_ context.Context, ev CalEvent) (CalEvent, error) {
	k.s.mu.Lock()
	defer k.s.mu.Unlock()
	if k.s.Unhealthy != nil {
		return ev, k.s.Unhealthy
	}
	if ev.ID == "" {
		k.n++
		ev.ID = fmt.Sprintf("ev%d", k.n)
		ev.Busy = true
	}
	if (ev.Meeting == "meet" || ev.Meeting == "teams") && ev.MeetingURL == "" {
		ev.MeetingURL = "https://meet.example/" + ev.ID
	}
	ev.Meeting, ev.URL = "", "https://calendar.example/"+ev.ID
	k.log = append(k.log, ev)
	return ev, nil
}

func (k *standInCalendar) Cancel(_ context.Context, id string) error {
	k.s.mu.Lock()
	defer k.s.mu.Unlock()
	if k.s.Unhealthy != nil {
		return k.s.Unhealthy
	}
	k.log = append(k.log, CalEvent{ID: id, Cancelled: true})
	return nil
}
