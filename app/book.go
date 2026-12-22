package app

import (
	"crypto/sha256"
	"encoding/hex"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	base "github.com/llocal-app/crm/base/engine"

	"llocal.app/kit"

	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/engine"
)

// The open paths of mail and meetings, which llocal.json names: a booking page at
// /book/<slug>, a booking behind its booker's link at /book/manage/<token>, and the link
// every sequence mail carries at /unsubscribe/<token>. Rendered here in the help center's
// look, each state its own page. Everything a stranger sends is hostile: a page shows only
// the free times it offers; a link names one booking or one person, signed; what an address
// may ask and send is limited.

var (
	bookViews    = &limiter{sent: map[[32]byte][]time.Time{}, most: 240}
	bookings     = &limiter{sent: map[[32]byte][]time.Time{}, most: 10}
	unsubscribes = &limiter{sent: map[[32]byte][]time.Time{}, most: 30}
)

func bookRoutes(app *kit.App, a *api) {
	app.Get("/book/{slug}", a.bookPage)
	app.Post("/book/{slug}", a.book)
	app.Get("/book/manage/{token}", a.managePage)
	app.Post("/book/manage/{token}", a.manage)
	app.Get("/book/manage/{token}/meeting.ics", a.calendarFile)
	app.Get("/unsubscribe/{token}", a.unsubscribePage)
	app.Post("/unsubscribe/{token}", a.unsubscribe)
}

func private(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex")
}

// bookState is a page that says what happened. With no next step of its own it offers the
// company's public way to reach it, never anything of the CRM's: a stranger has no Help here.
func (a *api) bookState(w http.ResponseWriter, r *http.Request, status int, mark, title, line, next, to string) {
	a.draw(w, r, status, "bookstate", shown{Title: title, State: &state{mark, title, line, next, to}})
}

// badLink is what a link the CRM never sent opens: whose it is can't be known, so the company's own address.
func (a *api) badLink(w http.ResponseWriter, r *http.Request, line string) {
	a.bookState(w, r, http.StatusNotFound, "gone", "This link isn’t one we sent", line, "", "")
}

// visitor is the zone a page is drawn in, as its link carries it.
func (a *api) visitor(r *http.Request) *time.Location { return a.e.VisitorZone(r.FormValue("tz")) }

// calendarFile is a booking as a file any calendar takes: the meeting, its link, and the way
// back to move or cancel it. For whoever holds the booking's own link.
func (a *api) calendarFile(w http.ResponseWriter, r *http.Request) {
	private(w)
	b, err := a.e.BookingByToken(r.Context(), r.PathValue("token"))
	if !bookViews.allow(sender(r), time.Now()) || err != nil || b.Cancelled {
		a.badLink(w, r, "Check the link in your confirmation.")
		return
	}
	text := strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r", "", "\n", `\n`).Replace
	utc := func(t time.Time) string { return t.UTC().Format("20060102T150405Z") }
	manage := strings.TrimSuffix(a.e.URL, "/") + "/book/manage/" + b.Token
	// The event's id is worked out from the link, never the link itself: calendars pass ids on.
	id := sha256.Sum256([]byte(b.Token))
	lines := []string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//llocal//CRM//EN", "METHOD:PUBLISH", "BEGIN:VEVENT", "UID:" + hex.EncodeToString(id[:16]) + "@booking", "DTSTAMP:" + utc(time.Now()),
		"DTSTART:" + utc(b.Start), "DTEND:" + utc(b.End), "SUMMARY:" + text(b.Page+" with "+b.Host), "DESCRIPTION:" + text("Move or cancel: "+manage)}
	if b.MeetingURL != "" {
		lines = append(lines, "LOCATION:"+text(b.MeetingURL))
		// A link is no text to escape: one that isn't a whole web address is left off.
		if u, err := url.Parse(b.MeetingURL); err == nil && (u.Scheme == "https" || u.Scheme == "http") {
			lines = append(lines, "URL:"+u.String())
		}
	} else if b.Place != "" {
		lines = append(lines, "LOCATION:"+text(b.Place))
	}
	lines = append(lines, "END:VEVENT", "END:VCALENDAR")
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="meeting.ics"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	io.WriteString(w, strings.Join(lines, "\r\n")+"\r\n")
}

func (a *api) bookPage(w http.ResponseWriter, r *http.Request) {
	if !bookViews.allow(sender(r), time.Now()) {
		a.bookState(w, r, http.StatusTooManyRequests, "pause", "That’s a lot at once", "Try again in an hour.", "Try again", r.URL.Path)
		return
	}
	q := r.URL.Query()
	minutes, _ := strconv.Atoi(q.Get("minutes"))
	b, err := a.e.BookingView(r.Context(), r.PathValue("slug"), minutes, q.Get("day"), a.visitor(r))
	if err != nil {
		a.bookRefused(w, r, err)
		return
	}
	s := shown{Title: b.Name, Book: &booking{Bookable: b, Picked: q.Get("time"), Ask: !q.Has("tz")}}
	if s.Book.Picked != "" {
		if t, err := time.Parse(time.RFC3339, s.Book.Picked); err == nil {
			s.Book.At = t.In(zoneOf(b.Zone))
		} else {
			s.Book.Picked = ""
		}
	}
	a.draw(w, r, http.StatusOK, "book", s)
}

// booking is a booking page as drawn: the page, and a time picked from it.
type booking struct {
	*engine.Bookable
	Picked      string
	At          time.Time
	Booker      string
	BookerEmail string
	Said        string
	Taken       bool      // the time picked was just taken: the page's times again, to pick another
	Went        time.Time // and when that was
	Ask         bool      // the visitor's browser has yet to say its zone
}

// Pick is the page's days and times as its picker draws them.
func (b *booking) Pick() picker {
	return picking(b.Bookable, "?minutes="+strconv.Itoa(b.Length)+"&tz="+url.QueryEscape(b.Zone)+"&day=", b.Went)
}

func (a *api) bookRefused(w http.ResponseWriter, r *http.Request, err error) {
	if refusal, ok := err.(*base.Error); ok && refusal.Status == http.StatusNotFound {
		a.bookState(w, r, http.StatusNotFound, "gone", "This page isn’t here", "The link may be old, or the page was turned off.", "", "")
		return
	}
	failed(w, r, err, false)
}

func (a *api) book(w http.ResponseWriter, r *http.Request) {
	if !bookings.allow(sender(r), time.Now()) {
		a.bookState(w, r, http.StatusTooManyRequests, "pause", "That’s a lot at once", "Try again in an hour.", "Back", r.URL.Path)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "That was too much to send.", http.StatusBadRequest)
		return
	}
	minutes, _ := strconv.Atoi(r.PostForm.Get("minutes"))
	var answers []string
	for i := range 10 {
		answers = append(answers, r.PostForm.Get("q"+strconv.Itoa(i)))
	}
	in := engine.Booking{Minutes: minutes, Start: r.PostForm.Get("start"), Name: r.PostForm.Get("name"), Email: r.PostForm.Get("email"), Answers: answers}
	if v, err := a.people.viewer(r); err == nil && v != nil {
		in.By = v.ID
	}
	token, err := a.e.Book(r.Context(), r.PathValue("slug"), in)
	refusal, refused := err.(*base.Error)
	switch {
	case err == nil:
		private(w)
		http.Redirect(w, r, "/book/manage/"+token+"?booked=1&tz="+url.QueryEscape(a.visitor(r).String()), http.StatusSeeOther)
	case err == engine.ErrTaken || refused && refusal.Status == http.StatusBadRequest:
		zone := a.visitor(r)
		at, _ := time.Parse(time.RFC3339, in.Start)
		taken := err == engine.ErrTaken
		day := ""
		if taken {
			day = at.In(zone).Format(time.DateOnly)
		}
		b, verr := a.e.BookingView(r.Context(), r.PathValue("slug"), minutes, day, zone)
		if verr != nil {
			a.bookRefused(w, r, verr)
			return
		}
		s := &booking{Bookable: b, Taken: taken}
		if taken {
			s.Went = at.In(zone)
		}
		if !taken {
			s.Picked, s.At, s.Booker, s.BookerEmail, s.Said = in.Start, at.In(zone), in.Name, in.Email, refusal.Error()
		}
		status := http.StatusBadRequest
		if taken {
			status = http.StatusConflict
		}
		a.draw(w, r, status, "book", shown{Title: b.Name, Book: s})
	default:
		a.bookRefused(w, r, err)
	}
}

func (a *api) managePage(w http.ResponseWriter, r *http.Request) {
	private(w)
	if !bookViews.allow(sender(r), time.Now()) {
		a.bookState(w, r, http.StatusTooManyRequests, "pause", "That’s a lot at once", "Try again in an hour.", "Try again", r.URL.Path)
		return
	}
	a.drawBooked(w, r, http.StatusOK, r.URL.Query().Get("move") == "1", r.URL.Query().Get("day"), "")
}

// drawBooked draws a booking behind its link: as it stands, or with the times it may move to.
func (a *api) drawBooked(w http.ResponseWriter, r *http.Request, status int, move bool, day string, taken string) {
	b, err := a.e.BookingByToken(r.Context(), r.PathValue("token"))
	if err != nil {
		a.badLink(w, r, "Check the link in your confirmation.")
		return
	}
	zone := a.visitor(r)
	b.Zone = zone.String()
	s := shown{Title: b.Subject, Booked: &bookedShown{Booked: b, Just: r.URL.Query().Get("booked") == "1", Taken: taken != "", Ask: r.Method == http.MethodGet && !r.URL.Query().Has("tz")}}
	if at, err := time.Parse(time.RFC3339, taken); err == nil {
		s.Booked.Went = at.In(zone)
	}
	if was, err := time.Parse(time.RFC3339, r.URL.Query().Get("moved")); err == nil && !b.Cancelled && !was.Equal(b.Start) {
		s.Booked.Was = was.In(zone)
	}
	if move && !b.Cancelled {
		view, err := a.e.BookingView(r.Context(), b.Slug, b.Minutes, day, zone)
		if err != nil {
			a.bookRefused(w, r, err)
			return
		}
		s.Booked.Move = view
	}
	a.draw(w, r, status, "manage", s)
}

// bookedShown is a booking as its booker's page draws it.
type bookedShown struct {
	*engine.Booked
	Just  bool
	Move  *engine.Bookable
	Taken bool
	Went  time.Time
	Ask   bool
	Was   time.Time // where it was before the move that brought the booker here
}

// Pick is the times the booking may move to, as the picker draws them.
func (b *bookedShown) Pick() picker {
	p := picking(b.Move, "/book/manage/"+b.Token+"?move=1&tz="+url.QueryEscape(b.Zone)+"&day=", b.Went)
	p.Move, p.Action = true, "/book/manage/"+b.Token
	return p
}

// zones are the time zones a stranger may pick to read a page in, west to east, by a city
// people know; theirs and the company's are added when not among them.
var zones = []string{"Pacific/Honolulu", "America/Anchorage", "America/Los_Angeles", "America/Phoenix", "America/Denver", "America/Mexico_City", "America/Chicago", "America/Bogota",
	"America/New_York", "America/Halifax", "America/Sao_Paulo", "America/Argentina/Buenos_Aires", "UTC", "Europe/London", "Europe/Dublin", "Europe/Lisbon", "Africa/Lagos", "Europe/Paris",
	"Europe/Berlin", "Europe/Warsaw", "Africa/Johannesburg", "Africa/Cairo", "Europe/Athens", "Europe/Istanbul", "Africa/Nairobi", "Asia/Dubai", "Asia/Karachi", "Asia/Kolkata", "Asia/Dhaka",
	"Asia/Bangkok", "Asia/Singapore", "Asia/Shanghai", "Asia/Tokyo", "Asia/Seoul", "Australia/Perth", "Australia/Sydney", "Pacific/Auckland"}

// zoned is the choice of time zone a page's times are shown in: a form that keeps everything
// else the page's address says.
type zoned struct {
	Action, Zone, Lang string
	Keep               [][2]string
	Zones              []string
}

// Zoned is the picker's choice of time zone.
func (p picker) Zoned() zoned {
	u, _ := url.Parse(p.Href + p.Day)
	z := zoned{Action: u.Path, Zone: p.Zone, Lang: p.Lang, Zones: zones}
	if !slices.Contains(zones, p.Zone) {
		z.Zones = append([]string{p.Zone}, zones...)
	}
	for k, v := range u.Query() {
		if k != "tz" {
			z.Keep = append(z.Keep, [2]string{k, v[0]})
		}
	}
	slices.SortFunc(z.Keep, func(a, b [2]string) int { return strings.Compare(a[0], b[0]) })
	return z
}

// picker is a page's free days as a month to pick from (a strip of days on a phone) and the
// chosen day's times. Taken is a time that just went, and Near the free time nearest it.
type picker struct {
	*engine.Bookable
	Lang       string
	Move       bool
	Action     string
	Href       string
	Title      string
	Heads      []string
	Weeks      [][]calDay
	Prev, Next string
	Went, Near time.Time
}

type calDay struct {
	Date       string
	Num        int
	Free, Here bool
}

func picking(b *engine.Bookable, href string, went time.Time) picker {
	p := picker{Bookable: b, Href: href, Went: went}
	for _, t := range b.Times {
		if !went.IsZero() && !t.Before(went) {
			p.Near = t
			break
		}
	}
	if len(b.Days) == 0 {
		return p
	}
	day, _ := time.Parse(time.DateOnly, b.Day)
	first := time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC)
	p.Title = first.Format("January 2006")
	for i := range 7 {
		p.Heads = append(p.Heads, time.Weekday((i + 1) % 7).String()[:2])
	}
	at := first.AddDate(0, 0, -((int(first.Weekday()) + 6) % 7))
	for at.Before(first.AddDate(0, 1, 0)) {
		var week []calDay
		for range 7 {
			d := at.Format(time.DateOnly)
			if at.Month() == first.Month() {
				week = append(week, calDay{Date: d, Num: at.Day(), Free: slices.Contains(b.Days, d), Here: d == b.Day})
			} else {
				week = append(week, calDay{})
			}
			at = at.AddDate(0, 0, 1)
		}
		p.Weeks = append(p.Weeks, week)
	}
	// The months before and after, each opened at its first free day.
	month, before := first.Format("2006-01"), ""
	for _, d := range b.Days {
		if d[:7] < month && d[:7] != before {
			before, p.Prev = d[:7], d
		} else if d[:7] > month && p.Next == "" {
			p.Next = d
		}
	}
	return p
}

func (a *api) manage(w http.ResponseWriter, r *http.Request) {
	private(w)
	if !bookings.allow(sender(r), time.Now()) {
		a.bookState(w, r, http.StatusTooManyRequests, "pause", "That’s a lot at once", "Try again in an hour.", "Back", r.URL.Path)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "That was too much to send.", http.StatusBadRequest)
		return
	}
	token := r.PathValue("token")
	var by int64
	if v, err := a.people.viewer(r); err == nil && v != nil {
		by = v.ID
	}
	var err error
	moved := ""
	if r.PostForm.Get("do") == "cancel" {
		err = a.e.CancelBooking(r.Context(), token, by)
	} else {
		var was *engine.Booked
		if was, err = a.e.BookingByToken(r.Context(), token); err == nil {
			if err = a.e.MoveBooking(r.Context(), token, r.PostForm.Get("start"), by); err == nil {
				moved = "&moved=" + url.QueryEscape(was.Start.UTC().Format(time.RFC3339))
			}
		}
	}
	refusal, refused := err.(*base.Error)
	switch {
	case err == nil:
		http.Redirect(w, r, "/book/manage/"+token+"?tz="+url.QueryEscape(a.visitor(r).String())+moved, http.StatusSeeOther)
	case refused && refusal.Status == http.StatusNotFound:
		a.badLink(w, r, "Check the link in your confirmation.")
	case err == engine.ErrTaken:
		day := ""
		if at, err := time.Parse(time.RFC3339, r.PostForm.Get("start")); err == nil {
			day = at.In(a.visitor(r)).Format(time.DateOnly)
		}
		a.drawBooked(w, r, http.StatusConflict, true, day, r.PostForm.Get("start"))
	case refused:
		a.bookState(w, r, refusal.Status, "clock", refusal.Error(), "Nothing was changed.", "Back to your meeting", "/book/manage/"+token)
	default:
		failed(w, r, err, false)
	}
}

func (a *api) unsubscribePage(w http.ResponseWriter, r *http.Request) {
	private(w)
	if !unsubscribes.allow(sender(r), time.Now()) {
		a.bookState(w, r, http.StatusTooManyRequests, "pause", "That’s a lot at once", "Try again in an hour.", "Try again", r.URL.Path)
		return
	}
	to, err := a.e.Unsubscriber(r.Context(), r.PathValue("token"))
	switch {
	case err != nil:
		failed(w, r, err, false)
	case to == "":
		a.badLink(w, r, "Nothing was changed. Write to us and we’ll stop the mail by hand.")
	default:
		a.draw(w, r, http.StatusOK, "unsubscribe", shown{Title: "Unsubscribe", Token: r.PathValue("token"), Said: to})
	}
}

func (a *api) unsubscribe(w http.ResponseWriter, r *http.Request) {
	private(w)
	if !unsubscribes.allow(sender(r), time.Now()) {
		a.bookState(w, r, http.StatusTooManyRequests, "pause", "That’s a lot at once", "Try again in an hour.", "Try again", r.URL.Path)
		return
	}
	good, err := a.e.Unsubscribe(r.Context(), r.PathValue("token"))
	switch {
	case err != nil:
		failed(w, r, err, false)
	case !good:
		a.badLink(w, r, "Nothing was changed. Write to us and we’ll stop the mail by hand.")
	default:
		a.bookState(w, r, http.StatusOK, "done", "You’re unsubscribed", "No more follow-up mail like that one. Mail someone writes to you still arrives.", "", "")
	}
}

func init() {
	template.Must(pages.Funcs(template.FuncMap{
		"rfc": func(t time.Time) string { return t.UTC().Format(time.RFC3339) },
		// The hours as the product writes them in English, "9:00 AM", and on a 24-hour clock in the other languages.
		"clock": func(lang string, t time.Time) string {
			if strings.HasPrefix(lang, "en") {
				return t.Format("3:04 PM")
			}
			return t.Format("15:04")
		},
		"bookday":  func(d string) string { t, _ := time.Parse(time.DateOnly, d); return t.Format("Mon, Jan 2") },
		"bookdate": func(t time.Time) string { return t.Format("Monday, January 2") },
		"at": func(lang string, t time.Time) string {
			if strings.HasPrefix(lang, "en") {
				return t.Format("Mon, Jan 2, 3:04 PM")
			}
			return t.Format("2006-01-02 15:04")
		},
		"inzone":    func(t time.Time, zone string) time.Time { return t.In(zoneOf(zone)) },
		"long":      long,
		"dayof":     func(t time.Time) string { return t.Format(time.DateOnly) },
		"weekday":   func(d string) string { t, _ := time.Parse(time.DateOnly, d); return t.Format("Mon") },
		"daynum":    func(d string) int { t, _ := time.Parse(time.DateOnly, d); return t.Day() },
		"monthname": func(d string) string { t, _ := time.Parse(time.DateOnly, d); return t.Format("Jan") },
		"withLang":  func(b *engine.Bookable, lang string) sided { return sided{b, lang} },
		"pickLang":  func(p picker, lang string) picker { p.Lang = lang; return p },
		// A person as their face says them: the first letters of their first two names.
		"initials": func(name string) string {
			out := ""
			for _, w := range strings.Fields(name)[:min(2, len(strings.Fields(name)))] {
				r, _ := utf8.DecodeRuneInString(w)
				out += strings.ToUpper(string(r))
			}
			return out
		},
		// A zone as people name it, by its city: "America/Denver" is Denver time.
		"where": func(lang, zone string) string {
			return i18n.T("book.zone", "{city} time", "city", strings.ReplaceAll(zone[strings.LastIndex(zone, "/")+1:], "_", " ")).In(lang)
		},
		"tel": func(phone string) template.URL {
			return template.URL("tel:" + strings.Map(func(r rune) rune {
				if r == '+' || r >= '0' && r <= '9' {
					return r
				}
				return -1
			}, phone))
		},
	}).Parse(bookPages))
}

// sided is a booking page's who and what, drawn in a language.
type sided struct {
	*engine.Bookable
	Lang string
}

// long is a length of time as a customer reads it: "30 minutes", "1 hour 30 minutes".
func long(lang string, minutes int) string {
	switch h, m := minutes/60, minutes%60; {
	case h == 0:
		return i18n.T("book.minutes", "{m, plural, one {# minute} other {# minutes}}", "m", m).In(lang)
	case m == 0:
		return i18n.T("book.hours", "{h, plural, one {# hour} other {# hours}}", "h", h).In(lang)
	default:
		return i18n.T("book.hours_minutes", "{h, plural, one {# hour} other {# hours}} {m, plural, one {# minute} other {# minutes}}", "h", h, "m", m).In(lang)
	}
}

const bookPages = `
{{define "bookcss"}}<style>
.chips{display:flex;gap:8px;flex-wrap:wrap}
.chip{display:inline-flex;align-items:center;justify-content:center;min-height:44px;padding:0 16px;border-radius:999px;border:1px solid var(--rule);background:#fff;color:var(--ink);font:inherit;font-weight:600;white-space:nowrap;cursor:pointer}
.chip:hover{text-decoration:none;background:var(--ground)}.chip.on{background:var(--wash);border-color:var(--aink,var(--accent));color:var(--aink,var(--accent))}
.chip.near{box-shadow:0 0 0 2px var(--aink,var(--accent));border-color:transparent}
.times{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:8px}
.times .chip{width:100%;padding:0 8px}
.host{display:grid;place-items:center;flex:none;width:48px;height:48px;border-radius:50%;background:#eef0f3;color:var(--soft);font-style:normal;font-weight:650;font-size:15px}
.who{display:flex;align-items:center;gap:12px;min-width:0}.who>div{min-width:0}
.side h1{font-size:22px}
.picked{display:flex;align-items:center;justify-content:space-between;gap:12px;background:var(--ground);border-radius:12px;padding:10px 14px;font-weight:600}
.picked a,.when>span:first-child{white-space:nowrap}
.now{display:grid;gap:2px;padding:10px 14px;border-radius:12px;background:var(--ground)}
.now s{color:var(--mute);font-weight:600;text-decoration-thickness:1.5px}.now .row{justify-content:space-between}
.sr{position:absolute;width:1px;height:1px;overflow:hidden;clip-path:inset(50%);white-space:nowrap}
.sec{display:grid;gap:10px;align-content:start}.pick{display:grid;gap:20px}.tday{display:flex;flex-wrap:wrap;align-items:center;column-gap:4px}.tday h2{color:var(--soft)}
.tz select{width:auto;field-sizing:content;min-height:36px;padding:4px 30px 4px 10px;border:0;border-radius:999px;background-color:transparent;background-position:right 8px center;color:var(--mute);font-size:13px;font-weight:600}
[dir=rtl] .tz select{padding:4px 10px 4px 30px;background-position:left 8px center}
.tz select:hover{background-color:var(--ground);color:var(--ink)}
@media (max-width:639.98px){.tz select{min-height:44px;font-size:16px}}
.what{margin:0;color:var(--ink);font-weight:650}
.about{display:grid;gap:8px;color:var(--soft)}.about p{margin:0;white-space:pre-line;overflow-wrap:anywhere}
.where{display:flex;align-items:flex-start;justify-content:inherit;gap:6px;margin:0;color:var(--soft)}.where svg{flex:none;width:18px;height:18px;margin-top:2px;color:var(--mute)}.sec>h2{color:var(--soft)}
.bookcard,.bookcard .side,.bookcard .main{display:grid;gap:18px;align-content:start;min-width:0}
.when{display:flex;flex-wrap:wrap;column-gap:8px}
.q{min-height:44px;resize:none;field-sizing:content}
@supports not (field-sizing:content){.q{min-height:64px;resize:vertical}}
.strip{display:flex;gap:8px;overflow-x:auto;scroll-snap-type:x mandatory;scroll-padding-inline:16px;scrollbar-width:none;margin-inline:-16px;padding:2px 16px;mask-image:linear-gradient(to right,#000 85%,transparent)}
.strip::-webkit-scrollbar{display:none}
.strip a{display:grid;justify-items:center;flex:none;width:56px;padding:8px 0;border-radius:14px;border:1px solid var(--rule);background:#fff;color:var(--ink);scroll-snap-align:start;line-height:1.2}
.strip a:hover{text-decoration:none}.strip small{color:var(--mute);font-size:12px;font-weight:600}.strip b{font-size:18px;font-weight:650}
.strip a.on{background:var(--wash);border-color:var(--aink,var(--accent));color:var(--aink,var(--accent))}.strip a.on small{color:inherit}
.cal{display:none}
.cal .mon{display:flex;align-items:center;justify-content:space-between;gap:8px;font-weight:650}
.cal .mon a,.cal .mon i{display:grid;place-items:center;width:44px;height:44px;border-radius:50%;color:var(--ink)}.cal .mon a:hover{background:var(--ground)}
[dir=rtl] .cal .mon svg{transform:scaleX(-1)}
.cal .grid{display:grid;grid-template-columns:repeat(7,44px);gap:4px 6px;justify-content:space-between}
.cal .grid>*{display:grid;place-items:center;height:44px;border-radius:50%;font-variant-numeric:tabular-nums}
.cal .grid>small{height:24px;color:var(--mute);font-size:12px;font-weight:600}
.cal .grid>span{color:#a9aeb7}
.cal .grid>a{position:relative;color:var(--ink);font-weight:650}
.cal .grid>a::after{content:"";position:absolute;bottom:7px;width:4px;height:4px;border-radius:50%;background:var(--aink,var(--accent))}
.cal .grid>a:hover{text-decoration:none;background:var(--ground)}
.cal .grid>a.on{background:var(--fill,var(--accent));color:#fff}.cal .grid>a.on::after{background:#fff}
@media (min-width:860px){main:has(.bookcard),body:has(.bookcard) .bar{max-width:1000px}main:has(.bookcard){padding-top:40px}.bookcard{grid-template-columns:300px minmax(0,1fr);column-gap:36px;padding:32px}
.bookcard .who{display:grid;gap:14px}.bookcard .who .host{width:64px;height:64px;font-size:20px}
.bookcard .side{position:sticky;top:24px;padding-inline-end:32px;border-inline-end:1px solid var(--rule);align-self:stretch}
.pick{display:grid;grid-template-columns:auto minmax(0,1fr);column-gap:36px;align-items:start}.strip{display:none}.cal{display:grid;gap:8px}
.pick .times{grid-template-columns:repeat(2,minmax(0,1fr))}}
@media (max-width:639.98px){form.stack .row .btn.fill{width:100%}.acts .row{width:100%}.acts .row .btn{flex:1 1 0;min-width:max-content}.acts .row .btn.fill{flex-basis:100%}}
.acts{display:grid;justify-items:center;gap:6px;margin-top:6px}
.quiet{min-height:44px;padding:0 12px;border:0;background:none;color:var(--mute);font:inherit;font-weight:600;text-decoration:underline;text-underline-offset:.2em;cursor:pointer}
.quiet:hover{color:var(--ink)}
@media (min-width:760px) and (min-height:560px){main:has(.state){align-content:center;min-height:calc(100dvh - 84px);padding-bottom:12vh}}
.mk.m-check,.mk.m-done{background:var(--good-wash);color:var(--good)}.mk.m-cancel,.mk.m-blocks{background:#eef0f3;color:var(--mute)}
.taken{display:flex;align-items:center;gap:8px;margin:0;padding:10px 14px;border-radius:12px;background:var(--warn-wash);color:var(--warn);font-weight:600}
.leaf{position:relative;display:grid;justify-items:center;width:92px;overflow:hidden;border-radius:16px;background:#fff;box-shadow:0 0 0 1px var(--rule),0 6px 16px rgb(21 23 28/.06);line-height:1.1}
.leaf span{width:100%;padding:5px 0;background:var(--fill,var(--accent));color:#fff;font-size:12px;font-weight:700;letter-spacing:.08em;text-transform:uppercase;text-align:center}
.leaf b{padding:8px 0 0;font-size:36px;font-weight:700}.leaf small{padding:0 0 10px;color:var(--mute);font-size:12px;font-weight:650;text-transform:uppercase;letter-spacing:.06em}
.cancelled .leaf span{background:#c4c8cf}.cancelled .leaf b,.cancelled .big{color:var(--mute);text-decoration:line-through;text-decoration-thickness:2px}
.ticket{gap:12px}.leafed{position:relative;margin-bottom:6px}.ticket .mk{position:absolute;inset-inline-end:-22px;top:-18px;width:36px;height:36px;border-radius:50%;box-shadow:0 0 0 3px #fff}.ticket .mk svg{width:20px;height:20px}.ticket h2{font-size:18px}
.ticket .big{margin:4px 0 0;color:var(--ink);font-size:28px;font-weight:700;letter-spacing:-.01em;white-space:nowrap}
.ticket .with{display:flex;align-items:center;gap:10px;color:var(--soft)}.ticket .with .host{width:32px;height:32px;font-size:12px}
.was{margin:0;color:var(--soft);font-weight:600}
.whose{display:inline-flex;padding:6px 14px;border-radius:999px;background:var(--ground);color:var(--ink);font-weight:650}
</style>{{end}}

{{define "zone"}}<script nonce="{{.}}">(function(){var z=Intl.DateTimeFormat().resolvedOptions().timeZone,u=new URL(location.href);if(z){u.searchParams.set("tz",z);location.replace(u.href)}})()</script>{{end}}

{{define "reach"}}{{if .Reach.Email}}<a class="btn fill" href="mailto:{{.Reach.Email}}">{{t .Lang "book.write" "Write to {company}" "company" .Company}}</a>{{else if .Reach.Phone}}<a class="btn fill" href="{{tel .Reach.Phone}}">{{t .Lang "book.call" "Call {company}" "company" .Company}}</a>{{end}}{{end}}

{{define "bookstate"}}{{template "head" .}}{{template "bookcss"}}
<section class="card state"><div class="mk m-{{.State.Mark}}">{{template "mark" .State.Mark}}</div><h2>{{.State.Title}}</h2><p>{{.State.Line}}</p>{{if .State.Go}}<a class="btn fill" href="{{.State.Go}}">{{.State.Next}}</a>{{else if eq .State.Mark "done"}}{{with .Reach.Email}}<p class="meta">{{t $.Lang "book.mistake" "A mistake?"}} <a href="mailto:{{.}}">{{t $.Lang "book.write" "Write to {company}" "company" $.Company}}</a></p>{{end}}{{else if ne .State.Mark "blocks"}}{{template "reach" .}}{{end}}</section>
{{template "tail"}}{{end}}

{{define "side"}}<div class="who"><i class="host" aria-hidden="true">{{initials .Host}}</i><div><h1>{{.Name}}</h1><div class="meta">{{.Host}}{{if eq (len .Minutes) 1}} · {{long .Lang .Length}}{{end}}{{if ne .Meeting "none"}} · {{t .Lang "book.video" "Video call"}}{{end}}</div></div></div>
{{if or .About .Place}}<div class="about">{{with .About}}<p>{{.}}</p>{{end}}{{with .Place}}<p class="where">{{template "mark" "place"}}<span>{{.}}</span></p>{{end}}</div>{{end}}{{end}}

{{define "pick"}}<div class="pick">
<div class="sec"><h2 class="sr">Day</h2>
<nav class="strip" aria-label="Days">{{range .Days}}<a href="{{$.Href}}{{.}}"{{if eq . $.Day}} class="on" aria-current="date"{{end}}><small>{{weekday .}}</small><b>{{daynum .}}</b><small>{{monthname .}}</small></a>{{end}}</nav>
<div class="cal"><div class="mon">{{if .Prev}}<a href="{{.Href}}{{.Prev}}" aria-label="Earlier month">{{template "turn" "back"}}</a>{{else}}<i></i>{{end}}<span>{{.Title}}</span>{{if .Next}}<a href="{{.Href}}{{.Next}}" aria-label="Later month">{{template "turn" "on"}}</a>{{else}}<i></i>{{end}}</div>
<div class="grid" role="group" aria-label="{{.Title}}">{{range .Heads}}<small>{{.}}</small>{{end}}{{range .Weeks}}{{range .}}{{if .Free}}<a href="{{$.Href}}{{.Date}}"{{if .Here}} class="on" aria-current="date"{{end}} aria-label="{{bookday .Date}}">{{.Num}}</a>{{else if .Num}}<span>{{.Num}}</span>{{else}}<i></i>{{end}}{{end}}{{end}}</div></div></div>
<div class="sec"><div class="tday"><h2>{{bookday .Day}}</h2>{{template "tz" .Zoned}}</div><div class="times">{{template "slots" .}}</div></div>
</div>{{end}}

{{define "tz"}}<form class="tz" method="get" action="{{.Action}}">{{range .Keep}}<input type="hidden" name="{{index . 0}}" value="{{index . 1}}">{{end}}<label><span class="sr">{{t .Lang "book.zone_pick" "Time zone"}}</span><select name="tz" data-go>{{range .Zones}}<option value="{{.}}"{{if eq . $.Zone}} selected{{end}}>{{where $.Lang .}}</option>{{end}}</select></label><noscript><button class="quiet" type="submit">{{t .Lang "book.zone_show" "Show"}}</button></noscript></form>{{end}}

{{define "go"}}<script nonce="{{.}}">document.querySelectorAll('select[data-go]').forEach(function(s){s.addEventListener('change',function(){s.form.submit()})})</script>{{end}}

{{define "turn"}}<svg width="18" height="18" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">{{if eq . "back"}}<path d="M10 3.5 5.5 8l4.5 4.5"/>{{else}}<path d="M6 3.5 10.5 8 6 12.5"/>{{end}}</svg>{{end}}

{{define "book"}}{{template "head" .}}{{template "bookcss"}}{{with .Book}}{{if .Ask}}{{template "zone" $.Nonce}}{{end}}
<section class="card bookcard{{if not (or .Picked .Days)}} alone{{end}}">
<div class="side">{{template "side" (withLang .Bookable $.Lang)}}
{{if gt (len .Minutes) 1}}<div class="chips" role="group" aria-label="Length">{{range .Minutes}}<a class="chip{{if eq . $.Book.Length}} on{{end}}" href="?minutes={{.}}&amp;tz={{$.Book.Zone}}">{{long $.Lang .}}</a>{{end}}</div>{{end}}</div>
<div class="main">{{if .Picked}}
<form class="stack" method="post" action="/book/{{path .Slug}}">
<div class="picked"><span class="when"><span>{{bookdate .At}}, {{clock $.Lang .At}}</span><span class="meta">{{where $.Lang .Zone}}</span></span><a href="?minutes={{.Length}}&amp;day={{.Day}}&amp;tz={{.Zone}}">Change</a></div>
{{with .Said}}<p class="said" role="alert">{{.}}</p>{{end}}
<input type="hidden" name="minutes" value="{{.Length}}"><input type="hidden" name="start" value="{{.Picked}}"><input type="hidden" name="tz" value="{{.Zone}}">
<label>Your name<input type="text" name="name" value="{{.Booker}}" maxlength="120" autocomplete="name" required></label>
<label>Your email<input type="email" name="email" value="{{.BookerEmail}}" maxlength="254" autocomplete="email" required></label>
{{range $i, $q := .Questions}}<label><span>{{$q.Label}}{{if not $q.Required}} <span class="meta">· optional</span>{{end}}</span><textarea class="q" name="q{{$i}}" rows="1" maxlength="2000"{{if $q.Required}} required{{end}}></textarea></label>{{end}}
<div class="row" style="justify-content:flex-end"><button class="btn fill" type="submit">Book it</button></div>
</form>
{{else if .Days}}
{{if .Taken}}<p class="taken" role="alert">{{template "mark" "clock"}}{{t $.Lang "book.went" "{time} was just taken. Pick another." "time" (clock $.Lang .Went)}}</p>{{end}}
{{template "bookpick" (pickLang .Pick $.Lang)}}
{{else}}
<div class="state" style="padding:24px 0"><div class="mk">{{template "mark" "clock"}}</div><h2>No free times right now</h2><p>Check back soon, or write to us.</p>{{template "reach" $}}</div>
{{end}}</div>
</section>{{template "go" $.Nonce}}{{end}}
{{template "tail"}}{{end}}

{{define "bookpick"}}{{template "pick" .}}{{end}}
{{define "slots"}}{{if .Move}}{{range .Times}}<form method="post" action="{{$.Action}}" style="display:contents"><input type="hidden" name="start" value="{{rfc .}}"><input type="hidden" name="tz" value="{{$.Zone}}"><button class="chip{{if $.Near.Equal .}} near{{end}}" type="submit">{{clock $.Lang .}}</button></form>{{end}}{{else}}{{range .Times}}<a class="chip{{if $.Near.Equal .}} near{{end}}" href="/book/{{path $.Slug}}?minutes={{$.Length}}&amp;day={{$.Day}}&amp;tz={{$.Zone}}&amp;time={{rfc .}}">{{clock $.Lang .}}</a>{{end}}{{end}}{{end}}

{{define "manage"}}{{template "head" .}}{{template "bookcss"}}{{with .Booked}}{{if .Ask}}{{template "zone" $.Nonce}}{{end}}
{{if .Cancelled}}<section class="card state ticket cancelled"><div class="leafed">{{template "leaf" (inzone .Start .Zone)}}<div class="mk m-cancel">{{template "mark" "cancel"}}</div></div><h2>This meeting is cancelled</h2><p class="big">{{clock $.Lang (inzone .Start .Zone)}}</p><p>{{.Page}} · {{where $.Lang .Zone}}</p><p class="with"><i class="host" aria-hidden="true">{{initials .Host}}</i>{{t $.Lang "book.with" "With {host}" "host" .Host}}</p>{{if .Open}}<a class="btn fill" href="/book/{{path .Slug}}?tz={{.Zone}}">Book another time</a>{{else}}<p>{{t $.Lang "book.ask_for" "To meet another time, ask for {host}." "host" .Host}}</p>{{template "reach" $}}{{end}}</section>
{{else if .Move}}<section class="card bookcard"><div class="side">{{template "side" (withLang .Move $.Lang)}}
<div class="now"><span class="meta">{{t $.Lang "book.moving" "Moving"}}</span><div class="row"><s>{{bookday (dayof (inzone .Start .Zone))}}, {{clock $.Lang (inzone .Start .Zone)}}</s><a href="/book/manage/{{.Token}}?tz={{.Zone}}">Keep it</a></div></div></div>
<div class="main"><h2 class="sr">Move your meeting</h2>{{template "go" $.Nonce}}
{{if .Taken}}<p class="taken" role="alert">{{template "mark" "clock"}}{{t $.Lang "book.went" "{time} was just taken. Pick another." "time" (clock $.Lang .Went)}}</p>{{end}}
{{if .Move.Days}}{{template "pick" (pickLang .Pick $.Lang)}}
{{else}}<div class="state" style="padding:24px 0"><div class="mk">{{template "mark" "clock"}}</div><h2>No other free times right now</h2><p>Your meeting stays as it is.</p></div>{{end}}</div></section>
{{else}}{{$moved := not .Was.IsZero}}<section class="card state ticket"><div class="leafed">{{template "leaf" (inzone .Start .Zone)}}<div class="mk{{if or .Just $moved}} m-check{{end}}">{{template "mark" (or (and (or .Just $moved) "check") "clock")}}</div></div><h2>{{if .Just}}You’re booked{{else if $moved}}{{t $.Lang "book.moved" "Your meeting is moved"}}{{else}}{{.Page}}{{end}}</h2>
<p class="big">{{clock $.Lang (inzone .Start .Zone)}}</p>{{if $moved}}<p class="was">{{t $.Lang "book.moved_from" "Moved from {was} to {now}" "was" (at $.Lang .Was) "now" (at $.Lang (inzone .Start .Zone))}}</p>{{end}}{{if or .Just $moved}}<p class="what">{{.Page}}</p>{{end}}<p>{{long $.Lang .Minutes}} · {{where $.Lang .Zone}}</p>{{with .Place}}<p class="where">{{template "mark" "place"}}<span>{{.}}</span></p>{{end}}<p class="with"><i class="host" aria-hidden="true">{{initials .Host}}</i>{{t $.Lang "book.with" "With {host}" "host" .Host}}</p>{{if or .Just $moved}}<p class="meta">{{if not .Mailed}}{{t $.Lang "book.keep" "Keep this page’s address: it is how you move or cancel."}}{{else if .Just}}{{t $.Lang "book.mailed" "A confirmation is on its way to {email}." "email" .Email}}{{else}}{{t $.Lang "book.mailed_moved" "The new time is on its way to {email}." "email" .Email}}{{end}}</p>{{end}}
<div class="acts"><div class="row" style="justify-content:center">{{if .MeetingURL}}<a class="btn fill" href="{{.MeetingURL}}" rel="noopener noreferrer">Join the call</a><a class="btn" href="/book/manage/{{.Token}}/meeting.ics">Add to calendar</a>{{else}}<a class="btn fill" href="/book/manage/{{.Token}}/meeting.ics">Add to calendar</a>{{end}}<a class="btn" href="/book/manage/{{.Token}}?move=1&amp;tz={{.Zone}}">Move</a></div>
<form method="post" action="/book/manage/{{.Token}}"><input type="hidden" name="do" value="cancel"><input type="hidden" name="tz" value="{{.Zone}}"><button class="quiet" type="submit">Cancel this meeting</button></form></div></section>{{end}}
{{end}}{{template "tail"}}{{end}}

{{define "leaf"}}<div class="leaf" role="img" aria-label="{{.Format "Monday, January 2"}}"><span>{{.Format "Jan"}}</span><b>{{.Day}}</b><small>{{.Format "Mon"}}</small></div>{{end}}

{{define "unsubscribe"}}{{template "head" .}}{{template "bookcss"}}
<form class="card state" method="post" action="/unsubscribe/{{.Token}}"><div class="mk m-blocks">{{template "mark" "blocks"}}</div><h2>Unsubscribe?</h2><p class="whose">{{.Said}}</p><p>No more follow-up mail like the one that brought&nbsp;you&nbsp;here.</p><button class="btn fill" type="submit">Unsubscribe</button></form>
{{template "tail"}}{{end}}
`

func zoneOf(name string) *time.Location {
	if loc, err := time.LoadLocation(name); err == nil {
		return loc
	}
	return time.UTC
}
