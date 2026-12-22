package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

// Booking pages: a person's link, or a team's taken in turn, at the open path /book/<slug>.
// A stranger sees only the times the page offers that are free, inside its hours and its days
// ahead, and nothing of why another time is not; booking makes the event with a link to the
// meeting, makes or matches the lead, stops their sequences, and mails a confirmation and a
// reminder with links to move or cancel it.

// BookingPage is a booking page as Setup and its owner keep it.
type BookingPage struct {
	ID      int64  `json:"id"`
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	User    *int64 `json:"user_id"`
	Team    *int64 `json:"team_id"`
	Minutes []int  `json:"minutes"`
	Hours   *int64 `json:"business_hours_id"`
	// Week is when it offers times, a row for each stretch of a weekday: read, the page's own
	// hours or else the company's; saved, hours of the page's own, or with none the company's.
	Week      []base.Hours `json:"week"`
	Gap       int          `json:"gap_minutes"`
	Notice    int          `json:"notice_minutes"`
	DaysAhead int          `json:"days_ahead"`
	Questions []Question   `json:"questions"`
	About     string       `json:"about"`   // what to expect, as the stranger reads it
	Place     string       `json:"place"`   // where it happens, when in person
	Meeting   string       `json:"meeting"` // none, meet, teams, zoom
	Active    bool         `json:"is_active"`
	URL       string       `json:"url,omitempty"`
	// Links are what each kind of link to join would be for its bookings, as they stand now.
	Links []MeetingLink `json:"links,omitempty"`
}

// MeetingLink says whether a page's bookings get a link of a kind to join: ready; practice,
// from a practice calendar, which leads nowhere; or off, with why and where that is put right
// (fix: app, the company's app in Connections; mailbox, a host's own calendar in My mailbox).
type MeetingLink struct {
	Kind  string `json:"kind"`
	State string `json:"state"`
	Why   string `json:"why,omitempty"`
	Fix   string `json:"fix,omitempty"`
	// Longest is how many minutes Zoom lets its meetings run for whom the page books: 40 for a
	// Basic user, where a longer length is said in amber; 0 for no end.
	Longest int `json:"longest,omitempty"`
}

// meetingLinks are the kinds of link a page's bookings would get: Google Meet and Teams from
// each host's own connected calendar, Google's or Microsoft 365's; Zoom from the company's app.
func (e *Engine) meetingLinks(ctx context.Context, p *BookingPage) ([]MeetingLink, error) {
	hosts, err := e.pageHosts(ctx, p)
	if err != nil {
		return nil, err
	}
	ready := map[string]bool{}
	if err := base.Each(ctx, e.DB(), `SELECT kind FROM integration WHERE state = 'ready'`, nil, func(rows *sql.Rows) error {
		var kind string
		err := rows.Scan(&kind)
		ready[kind] = true
		return err
	}); err != nil {
		return nil, err
	}
	calendars := map[int64]string{}
	for _, h := range hosts {
		var kind string
		if err := base.Ignore(e.DB().QueryRowContext(ctx, `SELECT g.kind FROM mailbox m JOIN connection n ON n.id = m.connection_id JOIN integration g ON g.id = n.integration_id
			WHERE m.kind = 'personal' AND m.user_id = ? AND m.is_active = 1 AND n.state = 'connected' ORDER BY m.id LIMIT 1`, h).Scan(&kind), sql.ErrNoRows); err != nil {
			return nil, err
		}
		calendars[h] = kind
	}
	var host string
	if p.User != nil {
		e.DB().QueryRowContext(ctx, `SELECT name FROM _user WHERE id = ?`, *p.User).Scan(&host)
	}
	out := []MeetingLink{}
	for _, k := range []struct{ kind, system, link, calendar string }{{"meet", "google", "Google Meet", "Google"}, {"teams", "microsoft", "Teams", "Microsoft 365"}} {
		l := MeetingLink{Kind: k.kind, State: "ready"}
		for _, h := range hosts {
			switch calendars[h] {
			case k.system:
			case "standin":
				if l.State != "off" {
					l.State = "practice"
				}
			default:
				l.State = "off"
			}
		}
		switch {
		case l.State != "off" && len(hosts) > 0:
		case !ready[k.system]:
			l.State, l.Fix, l.Why = "off", "app", fmt.Sprintf("Bookings get no %s link until %s is set up in Connections.", k.link, k.calendar)
		case host != "":
			l.State, l.Fix, l.Why = "off", "mailbox", fmt.Sprintf("Bookings get no %s link until %s connects a %s calendar.", k.link, host, k.calendar)
		default:
			l.State, l.Fix, l.Why = "off", "mailbox", fmt.Sprintf("Bookings get no %s link until everyone taking them connects a %s calendar.", k.link, k.calendar)
		}
		out = append(out, l)
	}
	zoom := MeetingLink{Kind: "zoom", State: "ready"}
	if !ready["zoom"] {
		zoom.State, zoom.Fix, zoom.Why = "off", "app", "Bookings get no Zoom link until Zoom is set up in Connections."
	}
	return append(out, zoom), nil
}

// linkOf is how a page's bookings would get a link of a kind.
func linkOf(links []MeetingLink, kind string) MeetingLink {
	for _, l := range links {
		if l.Kind == kind {
			return l
		}
	}
	return MeetingLink{Kind: kind, State: "ready"}
}

// Question is one a booking page asks.
type Question struct {
	Label    string `json:"label"`
	Required bool   `json:"required"`
}

var slugForm = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,60}$`)

func scanPage(rows interface{ Scan(...any) error }) (*BookingPage, error) {
	p := &BookingPage{}
	var minutes, questions string
	if err := rows.Scan(&p.ID, &p.Slug, &p.Name, &p.User, &p.Team, &minutes, &p.Hours, &p.Gap, &p.Notice, &p.DaysAhead, &questions, &p.About, &p.Place, &p.Meeting, &p.Active); err != nil {
		return nil, err
	}
	json.Unmarshal([]byte(minutes), &p.Minutes)
	json.Unmarshal([]byte(questions), &p.Questions)
	return p, nil
}

const pageSQL = `SELECT id, slug, name, user_id, team_id, minutes, business_hours_id, gap_minutes, notice_minutes, days_ahead, questions, about, place, meeting, is_active FROM booking_page`

// BookingPages are the person's own pages and their teams', or for an Admin every one.
func (e *Engine) BookingPages(ctx context.Context, v *base.Viewer) ([]BookingPage, error) {
	if v == nil || v.ID == 0 {
		return nil, refuse(403, "Sign in to see booking pages.")
	}
	out := []BookingPage{}
	err := base.Each(ctx, e.DB(), pageSQL+` WHERE ? OR user_id = ? OR team_id IN (SELECT value FROM json_each(?)) ORDER BY name`, []any{v.Admin, v.ID, jsonInts(v.Teams)}, func(rows *sql.Rows) error {
		p, err := scanPage(rows)
		if err == nil {
			p.URL = strings.TrimSuffix(e.URL, "/") + "/book/" + p.Slug
			out = append(out, *p)
		}
		return err
	})
	for i := range out {
		p := &out[i]
		if err == nil {
			p.Links, err = e.meetingLinks(ctx, p)
		}
		p.Week = []base.Hours{}
		if err == nil {
			err = base.Each(ctx, e.DB(), `SELECT i.weekday, i.from_minute, i.to_minute FROM business_hours_interval i WHERE i.business_hours_id = coalesce(?, (SELECT business_hours_id FROM company))
				ORDER BY i.weekday, i.from_minute`, []any{p.Hours}, func(rows *sql.Rows) error {
				var h base.Hours
				err := rows.Scan(&h.Weekday, &h.From, &h.To)
				p.Week = append(p.Week, h)
				return err
			})
		}
		if len(p.Week) == 0 {
			for d := 1; d <= 5; d++ {
				p.Week = append(p.Week, base.Hours{Weekday: d, From: 9 * 60, To: 17 * 60})
			}
		}
	}
	if err == nil {
		err = e.zoomAdvice(ctx, out)
	}
	return out, err
}

// ownHours is the name of the hours a booking page keeps for itself.
func ownHours(page int64) string { return fmt.Sprintf("Booking page %d", page) }

func jsonInts(ids []int64) string {
	raw, _ := json.Marshal(append([]int64{}, ids...))
	return string(raw)
}

// SaveBookingPage makes or changes a booking page: a person's own, or a team's, which only an
// Admin makes or changes.
func (e *Engine) SaveBookingPage(ctx context.Context, v *base.Viewer, p BookingPage) (int64, error) {
	if v == nil || v.ID == 0 {
		return 0, refuse(403, "Sign in to make a booking page.")
	}
	var bad []base.FieldError
	p.Slug, p.Name, p.About, p.Place = strings.ToLower(strings.TrimSpace(p.Slug)), strings.TrimSpace(p.Name), strings.TrimSpace(p.About), strings.Join(strings.Fields(p.Place), " ")
	if !slugForm.MatchString(p.Slug) {
		bad = append(bad, base.FieldError{Field: "slug", Text: "The page's address is 2 to 61 small letters, digits and dashes, like dana or demo-call."})
	}
	if p.Name == "" || len(p.Name) > 120 {
		bad = append(bad, base.FieldError{Field: "name", Text: "A booking page needs a name, of 120 characters at most."})
	}
	if len(p.Minutes) == 0 || len(p.Minutes) > 6 || slices.ContainsFunc(p.Minutes, func(m int) bool { return m < 5 || m > 480 }) {
		bad = append(bad, base.FieldError{Field: "minutes", Text: "Offer one to six lengths, each from 5 minutes to 8 hours."})
	}
	if p.Gap < 0 || p.Gap > 240 || p.Notice < 0 || p.Notice > 14*24*60 || p.DaysAhead < 1 || p.DaysAhead > 90 {
		bad = append(bad, base.FieldError{Field: "days_ahead", Text: "A gap is up to 4 hours, the notice up to 14 days, and a page offers 1 to 90 days ahead."})
	}
	if len(p.About) > 500 {
		bad = append(bad, base.FieldError{Field: "about", Text: "What to expect is 500 characters at most."})
	}
	if len(p.Place) > 200 {
		bad = append(bad, base.FieldError{Field: "place", Text: "Where it happens is 200 characters at most."})
	}
	if len(p.Questions) > 10 || slices.ContainsFunc(p.Questions, func(q Question) bool { return strings.TrimSpace(q.Label) == "" || len(q.Label) > 200 }) {
		bad = append(bad, base.FieldError{Field: "questions", Text: "Ask up to ten questions, each of 200 characters at most."})
	}
	if !slices.Contains([]string{"none", "meet", "teams", "zoom"}, p.Meeting) {
		bad = append(bad, base.FieldError{Field: "meeting", Text: "A meeting link is none, meet, teams or zoom."})
	}
	if p.Team != nil && !v.Admin {
		bad = append(bad, base.FieldError{Field: "team_id", Text: "Only an Admin makes a team's booking page."})
	}
	if len(p.Week) > 28 || slices.ContainsFunc(p.Week, func(h base.Hours) bool {
		return h.Weekday < 0 || h.Weekday > 6 || h.From < 0 || h.To > 1440 || h.From >= h.To
	}) {
		bad = append(bad, base.FieldError{Field: "week", Text: "A page's hours are up to four stretches a day, each ending after it starts."})
	}
	if len(bad) > 0 {
		return 0, &base.Error{Status: 400, Fields: bad}
	}
	// A kind of link that can't be made never becomes a page's way to meet; one it has already is kept, and said where it is chosen.
	var had string
	if err := base.Ignore(e.DB().QueryRowContext(ctx, `SELECT meeting FROM booking_page WHERE id = ?`, p.ID).Scan(&had), sql.ErrNoRows); err != nil {
		return 0, err
	}
	if p.Meeting != "none" && p.Meeting != had {
		whose := p
		if p.Team == nil {
			whose.User = &v.ID
		}
		links, err := e.meetingLinks(ctx, &whose)
		if err != nil {
			return 0, err
		}
		if l := linkOf(links, p.Meeting); l.State == "off" {
			return 0, &base.Error{Status: 400, Fields: []base.FieldError{{Field: "meeting", Text: l.Why}}}
		}
		if p.Meeting == "zoom" {
			if err := e.zoomHosts(ctx, &whose); err != nil {
				return 0, err
			}
		}
	}
	var user any = v.ID
	if p.Team != nil {
		user = nil
	}
	minutes, _ := json.Marshal(p.Minutes)
	questions, _ := json.Marshal(p.Questions)
	id := p.ID
	err := e.write(ctx, v, func(w *work) error {
		var err error
		if id == 0 {
			err = w.Tx.QueryRowContext(w.Ctx, `INSERT INTO booking_page (slug, name, user_id, team_id, minutes, business_hours_id, gap_minutes, notice_minutes, days_ahead, questions, about, place, meeting, is_active, created_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?) RETURNING id`, p.Slug, p.Name, user, p.Team, string(minutes), p.Hours, p.Gap, p.Notice, p.DaysAhead, string(questions), p.About, p.Place, p.Meeting, w.Now).Scan(&id)
		} else {
			var res sql.Result
			res, err = w.Tx.ExecContext(w.Ctx, `UPDATE booking_page SET slug = ?, name = ?, minutes = ?, business_hours_id = ?, gap_minutes = ?, notice_minutes = ?, days_ahead = ?, questions = ?, about = ?, place = ?,
				meeting = ?, is_active = ? WHERE id = ? AND (user_id = ? OR ? AND team_id IS NOT NULL)`, p.Slug, p.Name, string(minutes), p.Hours, p.Gap, p.Notice, p.DaysAhead, string(questions), p.About, p.Place, p.Meeting, p.Active, id, v.ID, v.Admin)
			if n, _ := res.RowsAffected(); err == nil && n == 0 {
				return refuse(404, "There's no such booking page of yours.")
			}
		}
		if err != nil && strings.Contains(err.Error(), "UNIQUE") {
			return &base.Error{Status: 400, Fields: []base.FieldError{{Field: "slug", Text: "Another booking page has this address."}}}
		}
		if err != nil || p.Week == nil {
			return err
		}
		var hours int64
		if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO business_hours (name, time_zone, is_booking) VALUES (?, (SELECT time_zone FROM company), 1) ON CONFLICT (name) DO UPDATE SET time_zone = excluded.time_zone RETURNING id`,
			ownHours(id)).Scan(&hours); err != nil {
			return err
		}
		if err := w.Exec(`UPDATE booking_page SET business_hours_id = ? WHERE id = ?`, hours, id); err != nil {
			return err
		}
		if err := w.Exec(`DELETE FROM business_hours_interval WHERE business_hours_id = ?`, hours); err != nil {
			return err
		}
		for _, h := range p.Week {
			if _, err := w.Tx.ExecContext(w.Ctx, `INSERT INTO business_hours_interval (business_hours_id, weekday, from_minute, to_minute) VALUES (?, ?, ?, ?)`, hours, h.Weekday, h.From, h.To); err != nil {
				return &base.Error{Status: 400, Fields: []base.FieldError{{Field: "week", Text: "Two of a day's hours start at the same minute."}}}
			}
		}
		return nil
	})
	return id, err
}

// RemoveBookingPage removes a booking page of the person's own, or for an Admin a team's;
// meetings booked through it stay.
func (e *Engine) RemoveBookingPage(ctx context.Context, v *base.Viewer, id int64) error {
	if v == nil || v.ID == 0 {
		return refuse(403, "Sign in to change booking pages.")
	}
	return e.write(ctx, v, func(w *work) error {
		res, err := w.Tx.ExecContext(w.Ctx, `DELETE FROM booking_page WHERE id = ? AND (user_id = ? OR ? AND team_id IS NOT NULL)`, id, v.ID, v.Admin)
		if n, _ := res.RowsAffected(); err == nil && n == 0 {
			return refuse(404, "There's no such booking page of yours.")
		}
		if err != nil {
			return err
		}
		return w.Exec(`DELETE FROM business_hours WHERE name = ?`, ownHours(id))
	})
}

// pageHosts are the people a page books, in turn after whoever took the last one.
func (e *Engine) pageHosts(ctx context.Context, p *BookingPage) ([]int64, error) {
	if p.User != nil {
		return []int64{*p.User}, nil
	}
	var last sql.NullInt64
	if err := base.Ignore(e.DB().QueryRowContext(ctx, `SELECT last_user_id FROM booking_page WHERE id = ?`, p.ID).Scan(&last), sql.ErrNoRows); err != nil {
		return nil, err
	}
	var out []int64
	err := base.Each(ctx, e.DB(), `SELECT g.user_id FROM _user_group g JOIN _user u ON u.id = g.user_id WHERE g.group_id = ? AND u.gone_at IS NULL ORDER BY g.user_id`, []any{*p.Team}, func(rows *sql.Rows) error {
		var id int64
		err := rows.Scan(&id)
		out = append(out, id)
		return err
	})
	if at := slices.Index(out, last.Int64); at >= 0 {
		out = append(out[at+1:], out[:at+1]...)
	}
	return out, err
}

// FreeTimes are the starts of the times of a length a person is free, from the soonest a
// page would offer, inside hours (the company's when none), keeping a gap either side.
func (e *Engine) freeTimes(ctx context.Context, user int64, hours *int64, from, to time.Time, minutes, gap int) ([]time.Time, error) {
	c := e.Catalog()
	var h sql.NullInt64
	if hours != nil {
		h = sql.NullInt64{Int64: *hours, Valid: true}
	} else if err := e.DB().QueryRowContext(ctx, `SELECT business_hours_id FROM company`).Scan(&h); err != nil {
		return nil, err
	}
	k, err := base.OpenHoursOf(ctx, e.DB(), h)
	if err != nil {
		return nil, err
	}
	if k == nil {
		k = &base.OpenHours{Zone: c.Zone()}
		for d := time.Monday; d <= time.Friday; d++ {
			k.Week[d] = [][2]int{{9 * 60, 17 * 60}}
		}
	}
	busy, err := e.busy(ctx, user, from.Add(-time.Duration(gap)*time.Minute), to.Add(time.Duration(gap+minutes)*time.Minute))
	if err != nil {
		return nil, err
	}
	length, pad := time.Duration(minutes)*time.Minute, time.Duration(gap)*time.Minute
	step := 15 * time.Minute
	if minutes >= 30 {
		step = 30 * time.Minute
	}
	var out []time.Time
	k.Spans(from, func(start, end time.Time) bool {
		if !start.Before(to) {
			return false
		}
		for s := start.Truncate(step); !s.Add(length).After(end) && s.Before(to) && len(out) < 400; s = s.Add(step) {
			if s.Before(start) {
				continue
			}
			taken := slices.ContainsFunc(busy, func(b [2]time.Time) bool { return s.Add(-pad).Before(b[1]) && s.Add(length+pad).After(b[0]) })
			if !taken {
				out = append(out, s.UTC())
			}
		}
		return len(out) < 400
	})
	return out, nil
}

// FreeTimes are when the person asking is free over the next days, for a meeting of a length;
// with colleagues named, when all of them are.
func (e *Engine) FreeTimes(ctx context.Context, v *base.Viewer, days, minutes int, with []int64) ([]string, error) {
	if v == nil || v.ID == 0 {
		return nil, refuse(403, "Sign in to see your free time.")
	}
	if len(with) > 20 {
		return nil, refuse(400, "Find a time with 20 colleagues at most.")
	}
	days, minutes = min(max(cmp.Or(days, 7), 1), 14), min(max(cmp.Or(minutes, 30), 5), 480)
	got, err := e.freeTimes(ctx, v.ID, nil, e.Now(), e.Now().AddDate(0, 0, days), minutes, 0)
	for _, user := range with {
		if err != nil {
			break
		}
		if e.Exists(ctx, e.DB(), `SELECT 1 FROM _user WHERE id = ? AND gone_at IS NULL`, user) != nil {
			return nil, &base.Error{Status: 400, Fields: []base.FieldError{{Field: "with", Text: "Find a time with colleagues who may open the CRM."}}}
		}
		var theirs []time.Time
		if theirs, err = e.freeTimes(ctx, user, nil, e.Now(), e.Now().AddDate(0, 0, days), minutes, 0); err == nil {
			got = slices.DeleteFunc(got, func(t time.Time) bool { return !slices.ContainsFunc(theirs, t.Equal) })
		}
	}
	out := make([]string, len(got))
	for i, t := range got {
		out[i] = t.Format(base.Stamp)
	}
	return out, err
}

// Bookable is a booking page as a stranger sees it: its name, whose it is, its lengths and
// questions, and for one length the days with free times and one day's times. Nothing else of
// anyone's calendar.
type Bookable struct {
	Slug      string
	Name      string
	Host      string
	Minutes   []int
	Length    int
	Questions []Question
	Zone      string
	About     string      // what to expect
	Place     string      // where it happens, when in person
	Days      []string    // the days with a free time, as 2026-12-08, in the page's zone
	Day       string      // the day shown
	Times     []time.Time // its free times
	Meeting   string
}

func (e *Engine) pageBySlug(ctx context.Context, slug string) (*BookingPage, error) {
	p, err := scanPage(e.DB().QueryRowContext(ctx, pageSQL+` WHERE slug = ? AND is_active = 1`, strings.ToLower(slug)))
	if err == sql.ErrNoRows {
		return nil, refuse(404, "There's no such booking page.")
	}
	return p, err
}

// offered are the free times a page offers for a length, every host's together, each with a
// host who is free then, the next in turn first.
func (e *Engine) offered(ctx context.Context, p *BookingPage, minutes int) (map[time.Time]int64, error) {
	hosts, err := e.pageHosts(ctx, p)
	if err != nil {
		return nil, err
	}
	from := e.Now().Add(time.Duration(p.Notice) * time.Minute)
	to := e.Now().AddDate(0, 0, p.DaysAhead)
	var closed [][2]string
	if err := base.Each(ctx, e.DB(), `SELECT h.start_date, h.end_date FROM holiday h JOIN holiday_hours x ON x.holiday_id = h.id JOIN company c ON c.business_hours_id = x.business_hours_id WHERE h.end_date >= ?`, []any{e.Now().AddDate(0, 0, -1).Format(time.DateOnly)}, func(rows *sql.Rows) error {
		var d [2]string
		err := rows.Scan(&d[0], &d[1])
		closed = append(closed, d)
		return err
	}); err != nil {
		return nil, err
	}
	// A day the company keeps as a holiday is closed on every page, whoever's hours it keeps.
	shut := func(t time.Time) bool {
		day := t.In(e.Catalog().Zone()).Format(time.DateOnly)
		return slices.ContainsFunc(closed, func(d [2]string) bool { return day >= d[0] && day <= d[1] })
	}
	out := map[time.Time]int64{}
	for _, h := range hosts {
		times, err := e.freeTimes(ctx, h, p.Hours, from, to, minutes, p.Gap)
		if err != nil {
			return nil, err
		}
		for _, t := range times {
			if _, taken := out[t]; !taken && !shut(t) {
				out[t] = h
			}
		}
	}
	return out, nil
}

// ErrTaken is a time somebody else booked first.
var ErrTaken = refuse(409, "That time was just taken. Pick another.")

var zoneForm = regexp.MustCompile(`^(?:UTC|[A-Z][A-Za-z]+(?:/[A-Za-z0-9_+-]+){1,2})$`)

// VisitorZone is the time zone a stranger's browser named, or the company's when it named none
// the CRM knows: a page is drawn in the time of whoever reads it.
func (e *Engine) VisitorZone(name string) *time.Location {
	if len(name) <= 64 && zoneForm.MatchString(name) {
		if loc, err := time.LoadLocation(name); err == nil {
			return loc
		}
	}
	return e.Catalog().Zone()
}

// BookingView is a page as a stranger sees it, for a length and a day, in the stranger's zone.
func (e *Engine) BookingView(ctx context.Context, slug string, minutes int, day string, zone *time.Location) (*Bookable, error) {
	p, err := e.pageBySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(p.Minutes, minutes) {
		minutes = p.Minutes[0]
	}
	b := &Bookable{Slug: p.Slug, Name: p.Name, Minutes: p.Minutes, Length: minutes, Questions: p.Questions, Zone: zone.String(), Meeting: p.Meeting, About: p.About, Place: p.Place}
	// A stranger is promised only the call their booking will get.
	if p.Meeting != "none" {
		links, err := e.meetingLinks(ctx, p)
		if err != nil {
			return nil, err
		}
		if linkOf(links, p.Meeting).State == "off" {
			b.Meeting = "none"
		}
	}
	if p.User != nil {
		e.DB().QueryRowContext(ctx, `SELECT name FROM _user WHERE id = ?`, *p.User).Scan(&b.Host)
	} else {
		e.DB().QueryRowContext(ctx, `SELECT name FROM _group WHERE id = ?`, *p.Team).Scan(&b.Host)
	}
	free, err := e.offered(ctx, p, minutes)
	if err != nil {
		return nil, err
	}
	var times []time.Time
	for t := range free {
		times = append(times, t)
	}
	slices.SortFunc(times, func(a, c time.Time) int { return a.Compare(c) })
	for _, t := range times {
		if d := t.In(zone).Format(time.DateOnly); !slices.Contains(b.Days, d) {
			b.Days = append(b.Days, d)
		}
	}
	if b.Day = day; !slices.Contains(b.Days, day) && len(b.Days) > 0 {
		b.Day = b.Days[0]
	}
	for _, t := range times {
		if t.In(zone).Format(time.DateOnly) == b.Day {
			b.Times = append(b.Times, t.In(zone))
		}
	}
	return b, nil
}

// Booking is what a stranger sends to book a time.
type Booking struct {
	Minutes int
	Start   string // as 2026-12-08T15:00:00Z
	Name    string
	Email   string
	Answers []string
	By      int64 // the colleague who booked it, signed in on the page: nobody is told of their own booking
}

// Booked is a booking as its booker sees it behind their link.
type Booked struct {
	Token, Page, Slug, Host, Subject, MeetingURL, Zone string
	Place                                              string // where it happens, when in person
	Start, End                                         time.Time
	Minutes                                            int
	Cancelled                                          bool
	Open                                               bool   // its page still takes bookings
	Email                                              string // the booker's, where its mail goes
	Mailed                                             bool   // its mail reaches the booker: from a mailbox that sends, never a practice one
}

// Book books a time on a page, if it is still free: the event on the host's calendar, with a
// link to the meeting; the lead it is with, made or matched; and the confirmation mailed with
// links to move or cancel it. It answers the booker's token.
func (e *Engine) Book(ctx context.Context, slug string, in Booking) (string, error) {
	p, err := e.pageBySlug(ctx, slug)
	if err != nil {
		return "", err
	}
	var bad []base.FieldError
	in.Name, in.Email = strings.Join(strings.Fields(in.Name), " "), strings.ToLower(strings.TrimSpace(in.Email))
	if in.Name == "" || len(in.Name) > 120 {
		bad = append(bad, base.FieldError{Field: "name", Text: "Your name, please."})
	}
	if !base.EmailForm.MatchString(in.Email) || len(in.Email) > 254 {
		bad = append(bad, base.FieldError{Field: "email", Text: "An email address we can send the confirmation to."})
	}
	for i, q := range p.Questions {
		if answer := ""; i < len(in.Answers) {
			answer = strings.TrimSpace(in.Answers[i])
			in.Answers[i] = base.Cut(answer, 2000)
			if q.Required && answer == "" {
				bad = append(bad, base.FieldError{Field: fmt.Sprintf("q%d", i), Text: q.Label + ": an answer, please."})
			}
		} else if q.Required {
			bad = append(bad, base.FieldError{Field: fmt.Sprintf("q%d", i), Text: q.Label + ": an answer, please."})
		}
	}
	start, err := time.Parse(time.RFC3339, in.Start)
	if err != nil || !slices.Contains(p.Minutes, in.Minutes) {
		bad = append(bad, base.FieldError{Field: "start", Text: "Pick one of the times shown."})
	}
	if len(bad) > 0 {
		return "", &base.Error{Status: 400, Fields: bad}
	}
	free, err := e.offered(ctx, p, in.Minutes)
	if err != nil {
		return "", err
	}
	host, ok := free[start.UTC()]
	if !ok {
		return "", ErrTaken
	}
	var id int64
	var lines []string
	for i, q := range p.Questions {
		if i < len(in.Answers) && in.Answers[i] != "" {
			lines = append(lines, q.Label+"\n"+in.Answers[i])
		}
	}
	// A colleague signed in on the page books as themselves: theirs to know of, never to be told.
	err = e.write(ctx, &base.Viewer{Admin: true, Through: "booking", Doing: "booking", ID: in.By}, func(w *work) error {
		person, err := w.lead(in.Email, in.Name, host)
		if err != nil {
			return err
		}
		if id, err = w.Create("event", map[string]any{"subject": base.Cut(p.Name+" with "+in.Name, 255), "type": "Meeting", "start_at": start.UTC().Format(base.Stamp),
			"end_at": start.Add(time.Duration(in.Minutes) * time.Minute).UTC().Format(base.Stamp), "who_id": person, "owner_id": host, "description": base.Nullable(strings.Join(lines, "\n\n")), "location": base.Nullable(p.Place), "show_as": "busy"}); err != nil {
			return err
		}
		end, err := w.endpointOf(person)
		if err != nil {
			return err
		}
		if err := w.Exec(`UPDATE event SET booking_page_id = ? WHERE id = ?`, p.ID, id); err != nil {
			return err
		}
		if err := w.Exec(`INSERT INTO event_attendee (event_id, endpoint_id, response) VALUES (?, ?, 'accepted') ON CONFLICT DO NOTHING`, id, end); err != nil {
			return err
		}
		if err := w.Exec(`UPDATE booking_page SET last_user_id = ? WHERE id = ?`, host, p.ID); err != nil {
			return err
		}
		if err := w.NotifyWith(host, "booking", person, "", bookingSaid("booked", p.Name, start, time.Time{})); err != nil {
			return err
		}
		reminder := start.Add(-24 * time.Hour)
		if reminder.Before(e.Now()) {
			reminder = start.Add(-time.Hour)
		}
		if reminder.After(e.Now()) {
			return e.Queue(w.Ctx, w.Tx, "booking_reminder", fmt.Sprint(id), reminder)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	var person int64
	if err := e.DB().QueryRowContext(ctx, `SELECT who_id FROM event WHERE id = ?`, id).Scan(&person); err != nil {
		return "", err
	}
	if err := e.stopFor(ctx, person, "booked", 0); err != nil {
		return "", err
	}
	link := ""
	switch p.Meeting {
	case "meet", "teams":
		link, err = e.push(ctx, id, p.Meeting)
	case "zoom":
		// Without Zoom the booking stands with no link, never another system's.
		if link, err = e.zoomMeeting(ctx, id); err == nil {
			err = e.write(ctx, &base.Viewer{Admin: true, Through: "booking", Doing: "booking"}, func(w *work) error { return w.Update("event", id, map[string]any{"meeting_url": link}, nil) })
		}
		if err != nil {
			link = ""
		}
		_, err = e.push(ctx, id, "none")
	default:
		_, err = e.push(ctx, id, "")
	}
	if err != nil {
		// The booking stands: the calendar is tried again by the tick.
		e.Queue(ctx, e.DB(), "push_event", fmt.Sprint(id), e.Now().Add(time.Minute))
	}
	token, err := e.sign("booking", id)
	if err != nil {
		return "", err
	}
	return token, e.mailBooking(ctx, id, "confirm", link)
}

// lead is the person a booker is: a contact or lead with their address, else a new lead
// owned by the host.
func (w *work) lead(email, name string, owner int64) (int64, error) {
	var id int64
	err := w.Tx.QueryRowContext(w.Ctx, `SELECT p.id FROM person p JOIN record r ON r.id = p.id WHERE p.email = ? AND r.deleted_at IS NULL ORDER BY r.object_id = ? DESC, p.id LIMIT 1`,
		email, w.C.ByName["contact"].ID).Scan(&id)
	if err != sql.ErrNoRows {
		return id, err
	}
	first, last, _ := strings.Cut(name, " ")
	if last == "" {
		first, last = "", first
	}
	_, domain, _ := strings.Cut(email, "@")
	company := domain
	if slices.Contains(base.FreeMailDomains, domain) {
		company = name
	}
	return w.Create("lead", map[string]any{"first_name": base.Nullable(first), "last_name": base.Cut(last, 80), "email": email, "company": base.Cut(company, 255), "owner_id": owner})
}

// booked reads a booking behind a booker's token.
func (e *Engine) booked(ctx context.Context, token string) (*Booked, error) {
	id := e.signed("booking", token)
	b := &Booked{Token: token, Zone: e.Catalog().Zone().String()}
	var start, end string
	var url sql.NullString
	var gone sql.NullString
	var host int64
	err := e.DB().QueryRowContext(ctx, `SELECT p.name, p.slug, p.is_active, coalesce(u.name, ''), coalesce(r.owner_id, 0), x.subject, x.meeting_url, coalesce(x.location, ''), x.start_at, x.end_at, r.deleted_at,
		coalesce((SELECT email FROM person WHERE id = x.who_id), '') FROM event x JOIN record r ON r.id = x.id
		JOIN booking_page p ON p.id = x.booking_page_id LEFT JOIN _user u ON u.id = r.owner_id WHERE x.id = ?`, id).Scan(&b.Page, &b.Slug, &b.Open, &b.Host, &host, &b.Subject, &url, &b.Place, &start, &end, &gone, &b.Email)
	if err == sql.ErrNoRows || id == 0 {
		return nil, refuse(404, "This link isn't one we sent.")
	} else if err != nil {
		return nil, err
	}
	b.Start, b.End, b.MeetingURL, b.Cancelled = instant(start), instant(end), url.String, gone.Valid
	b.Minutes = int(b.End.Sub(b.Start) / time.Minute)
	b.Mailed, err = e.mailGoes(ctx, host)
	return b, err
}

// mailGoes is whether a booking's mail from its host reaches whom it is to: it goes through the
// host's own mailbox, or else the first support mailbox, and a practice one sends to nobody.
func (e *Engine) mailGoes(ctx context.Context, host int64) (bool, error) {
	var system string
	err := e.DB().QueryRowContext(ctx, `SELECT g.kind FROM mailbox m JOIN connection n ON n.id = m.connection_id JOIN integration g ON g.id = n.integration_id
		WHERE m.is_active = 1 AND n.state = 'connected' AND (m.kind = 'personal' AND m.user_id = ? OR m.kind = 'support') ORDER BY m.kind = 'support', m.id LIMIT 1`, host).Scan(&system)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return system != "standin", err
}

// bookingSaid is a booking notice's body: what happened, on which page, when the meeting is,
// and for a move when it was.
func bookingSaid(did, page string, at, was time.Time) string {
	said := map[string]string{"did": did, "page": page, "at": at.UTC().Format(base.Stamp)}
	if !was.IsZero() {
		said["was"] = was.UTC().Format(base.Stamp)
	}
	raw, _ := json.Marshal(said)
	return string(raw)
}

// toldOfMeeting puts a booked meeting's move or cancel in the history of whom it is with, by
// whoever did it (nobody here, when the customer did), and in its host's bell unless the host
// did it. to is where a move takes it.
func (w *work) toldOfMeeting(id int64, did string, to time.Time) error {
	var person, host sql.NullInt64
	var page, at string
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT x.who_id, r.owner_id, b.name, x.start_at FROM event x JOIN record r ON r.id = x.id JOIN booking_page b ON b.id = x.booking_page_id WHERE x.id = ?`,
		id).Scan(&person, &host, &page, &at); err != nil || !person.Valid {
		return base.Ignore(err, sql.ErrNoRows)
	}
	var after any
	said := bookingSaid(did, page, instant(at), time.Time{})
	if did == "moved" {
		after, said = to.UTC().Format(base.Stamp), bookingSaid(did, page, to, instant(at))
	}
	if err := w.Exec(`INSERT INTO field_history (record_id, event, old_value, new_value, changed_at, changed_by) VALUES (?, 'meeting', ?, ?, ?, ?)`, person.Int64, at+" "+page, after, w.Now, w.Me()); err != nil {
		return err
	}
	return w.NotifyWith(host.Int64, "booking", person.Int64, "", said)
}

// BookingByToken is a booking as its booker sees it.
func (e *Engine) BookingByToken(ctx context.Context, token string) (*Booked, error) {
	return e.booked(ctx, token)
}

// MoveBooking moves a booking to another time its page offers, with the same host when they
// are free then. by is the colleague signed in on the booker's page, if one is: it is their act.
func (e *Engine) MoveBooking(ctx context.Context, token, to string, by int64) error {
	b, err := e.booked(ctx, token)
	if err != nil {
		return err
	}
	if b.Cancelled || b.Start.Before(e.Now()) {
		return refuse(409, "This meeting can't be moved now.")
	}
	p, err := e.pageBySlug(ctx, b.Slug)
	if err != nil {
		return err
	}
	start, err := time.Parse(time.RFC3339, to)
	if err != nil {
		return &base.Error{Status: 400, Fields: []base.FieldError{{Field: "start", Text: "Pick one of the times shown."}}}
	}
	// Its own time is free to it.
	free, err := e.offered(ctx, p, b.Minutes)
	if err != nil {
		return err
	}
	if _, ok := free[start.UTC()]; !ok && !start.Equal(b.Start) {
		return ErrTaken
	}
	return e.moveBooked(ctx, &base.Viewer{Admin: true, Through: "booking", Doing: "booking", ID: by}, e.signed("booking", token), start, b.Minutes)
}

// moveBooked moves a booked meeting: the event, its reminder, the host's calendar, and the
// booker told with their link.
func (e *Engine) moveBooked(ctx context.Context, v *base.Viewer, id int64, start time.Time, minutes int) error {
	if err := e.write(ctx, v, func(w *work) error {
		if err := w.toldOfMeeting(id, "moved", start); err != nil {
			return err
		}
		if err := w.Update("event", id, map[string]any{"start_at": start.UTC().Format(base.Stamp), "end_at": start.Add(time.Duration(minutes) * time.Minute).UTC().Format(base.Stamp)}, nil); err != nil {
			return err
		}
		reminder := start.Add(-24 * time.Hour)
		if reminder.Before(e.Now()) {
			reminder = start.Add(-time.Hour)
		}
		return e.Queue(w.Ctx, w.Tx, "booking_reminder", fmt.Sprint(id), reminder)
	}); err != nil {
		return err
	}
	if _, err := e.push(ctx, id, ""); err != nil {
		e.Queue(ctx, e.DB(), "push_event", fmt.Sprint(id), e.Now().Add(time.Minute))
	}
	return e.mailBooking(ctx, id, "moved", "")
}

// CancelBooking cancels a booking: off the host's calendar, and the event in the bin. by is as
// MoveBooking's.
func (e *Engine) CancelBooking(ctx context.Context, token string, by int64) error {
	b, err := e.booked(ctx, token)
	if err != nil {
		return err
	}
	if b.Cancelled {
		return nil
	}
	return e.cancelBooked(ctx, &base.Viewer{Admin: true, Through: "booking", Doing: "booking", ID: by}, e.signed("booking", token))
}

// cancelBooked cancels a booked meeting: off the host's calendar, the booker told, and the
// event in the bin.
func (e *Engine) cancelBooked(ctx context.Context, v *base.Viewer, id int64) error {
	if err := e.cancelEvent(ctx, id); err != nil {
		return err
	}
	if err := e.mailBooking(ctx, id, "cancelled", ""); err != nil {
		return err
	}
	return e.write(ctx, v, func(w *work) error {
		if err := w.Exec(`DELETE FROM job WHERE kind = 'booking_reminder' AND about = ?`, fmt.Sprint(id)); err != nil {
			return err
		}
		if err := w.toldOfMeeting(id, "cancelled", time.Time{}); err != nil {
			return err
		}
		return w.Delete("event", id)
	})
}

// HostBooking is what the CRM shows of a booked meeting to who may change its event: the page
// it was booked on; who booked it is the event's Name. Nil for an event nobody booked.
type HostBooking struct {
	Page   string `json:"page"`
	Slug   string `json:"slug"`
	May    bool   `json:"may"`           // the viewer may move or cancel it
	Mailed bool   `json:"mailed"`        // what the booker is sent reaches them: their host's mail sends
	URL    string `json:"url,omitempty"` // the booker's own page, for who may move or cancel it
}

// BookingOf is the booking behind an event the viewer may read; nil when nobody booked it.
func (e *Engine) BookingOf(ctx context.Context, v *base.Viewer, id int64) (*HostBooking, error) {
	if _, err := e.Get(ctx, v, "event", id, []string{"id"}); err != nil {
		return nil, err
	}
	b := &HostBooking{}
	var host int64
	err := e.DB().QueryRowContext(ctx, `SELECT p.name, p.slug, coalesce(r.owner_id, 0) FROM event x JOIN record r ON r.id = x.id JOIN booking_page p ON p.id = x.booking_page_id WHERE x.id = ?`, id).Scan(&b.Page, &b.Slug, &host)
	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	if b.May = e.MayChange(ctx, v, "event", id); b.May {
		token, err := e.sign("booking", id)
		if err != nil {
			return nil, err
		}
		b.URL = strings.TrimSuffix(e.URL, "/") + "/book/manage/" + token
	}
	b.Mailed, err = e.mailGoes(ctx, host)
	return b, err
}

// MoveBookingAs moves a booked meeting from the CRM, to any time still to come: its host knows
// their own day. The booker is mailed the new time with their link, as when they move it.
func (e *Engine) MoveBookingAs(ctx context.Context, v *base.Viewer, id int64, to string) error {
	b, err := e.BookingOf(ctx, v, id)
	if err != nil {
		return err
	}
	if b == nil || !b.May {
		return refuse(403, "You may not move this meeting.")
	}
	var start, end string
	if err := e.DB().QueryRowContext(ctx, `SELECT start_at, end_at FROM event WHERE id = ?`, id).Scan(&start, &end); err != nil {
		return err
	}
	at, err := time.Parse(time.RFC3339, to)
	if err != nil || !at.After(e.Now()) {
		return &base.Error{Status: 400, Fields: []base.FieldError{{Field: "start", Text: "Pick a time still to come."}}}
	}
	return e.moveBooked(ctx, v, id, at, int(instant(end).Sub(instant(start))/time.Minute))
}

// CancelBookingAs cancels a booked meeting from the CRM; the booker is mailed, as when they cancel.
func (e *Engine) CancelBookingAs(ctx context.Context, v *base.Viewer, id int64) error {
	b, err := e.BookingOf(ctx, v, id)
	if err != nil {
		return err
	}
	if b == nil || !b.May {
		return refuse(403, "You may not cancel this meeting.")
	}
	return e.cancelBooked(ctx, v, id)
}

// mailBooking puts a booking's mail to its booker in the outbox, from its host: confirmed,
// moved, cancelled or a reminder, with the links to move or cancel it.
func (e *Engine) mailBooking(ctx context.Context, id int64, what, link string) error {
	var email, subject, start, page string
	var host int64
	var url sql.NullString
	if err := e.DB().QueryRowContext(ctx, `SELECT p.email, x.subject, x.start_at, r.owner_id, x.meeting_url, b.name FROM event x JOIN record r ON r.id = x.id JOIN person p ON p.id = x.who_id
		JOIN booking_page b ON b.id = x.booking_page_id WHERE x.id = ?`, id).Scan(&email, &subject, &start, &host, &url, &page); err != nil {
		return err
	}
	token, err := e.sign("booking", id)
	if err != nil {
		return err
	}
	manage := strings.TrimSuffix(e.URL, "/") + "/book/manage/" + token
	zone := e.Catalog().Zone()
	when := instant(start).In(zone).Format("Monday 2 January at 15:04") + " (" + zone.String() + ")"
	link = cmp.Or(link, url.String)
	head := map[string]string{"confirm": "Booked: ", "moved": "Moved: ", "cancelled": "Cancelled: ", "remind": "Reminder: "}[what]
	body := map[string]string{"confirm": "You're booked for " + when + ".", "moved": "Your meeting is now " + when + ".",
		"cancelled": "Your meeting on " + when + " is cancelled.", "remind": "A reminder: " + when + "."}[what]
	if link != "" && what != "cancelled" {
		body += "\n\nJoin: " + link
	}
	if what == "cancelled" {
		body += "\n\nBook another time: " + strings.TrimSuffix(e.URL, "/") + "/book/" + e.slugOf(ctx, id)
	} else {
		body += "\n\nMove or cancel it: " + manage
	}
	_, err = e.DB().ExecContext(ctx, `INSERT INTO outbox (purpose, user_id, to_addresses, subject, body, created_at, send_at) VALUES ('booking', ?, json_array(?), ?, ?, ?, ?)`,
		host, email, head+subject, body, e.Stamp(), e.Stamp())
	if err == nil {
		err = e.Queue(ctx, e.DB(), "send_mail", "", e.Now())
	}
	return err
}

func (e *Engine) slugOf(ctx context.Context, id int64) string {
	var slug string
	e.DB().QueryRowContext(ctx, `SELECT b.slug FROM event x JOIN booking_page b ON b.id = x.booking_page_id WHERE x.id = ?`, id).Scan(&slug)
	return slug
}

// remindBooking mails a booking's reminder, unless it was cancelled.
func (e *Engine) remindBooking(ctx context.Context, j *base.Job) error {
	id, _ := strconv.ParseInt(j.About, 10, 64)
	j.Done = true
	var gone sql.NullString
	if err := e.DB().QueryRowContext(ctx, `SELECT deleted_at FROM record WHERE id = ?`, id).Scan(&gone); err != nil || gone.Valid {
		return base.Ignore(err, sql.ErrNoRows)
	}
	return e.mailBooking(ctx, id, "remind", "")
}
