package app

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// A stranger books a meeting on a person's page; a sequence mails from its enroller's own
// mailbox and stops on a reply; unsubscribing works signed out.

var (
	offered = regexp.MustCompile(`time=([0-9TZ:%A-Fa-f-]+)"`)
	managed = regexp.MustCompile(`/book/manage/([0-9]+-[0-9a-f]+)`)
	optOut  = regexp.MustCompile(`/unsubscribe/([0-9]+-[0-9a-f]+)`)
)

func (c *crm) times(page string) []string {
	c.t.Helper()
	var out []string
	for _, m := range offered.FindAllStringSubmatch(page, -1) {
		t, _ := url.QueryUnescape(m[1])
		out = append(out, t)
	}
	return out
}

func TestAStrangerBooksAMeeting(t *testing.T) {
	c, f := google(t)
	c.get(ana, "POST", "/api/booking-pages", map[string]any{"slug": "ana", "name": "Intro call", "minutes": []int{30, 60}, "notice_minutes": 0, "days_ahead": 14,
		"questions": []map[string]any{{"label": "What would you like to cover?", "required": true}}, "meeting": "meet"})
	status, page, _ := c.visit("GET", "/book/ana", nil, "203.0.113.20")
	times := c.times(page)
	if status != 200 || len(times) == 0 || !strings.Contains(page, "Intro call") {
		t.Fatalf("the booking page: %d, %d times", status, len(times))
	}
	// A busy time at the calendar is not offered, and nothing of it is shown.
	first, _ := time.Parse(time.RFC3339, times[0])
	f.schedule("Secretmark board meeting", first, 60)
	_, page, _ = c.visit("GET", "/book/ana?day="+first.Format(time.DateOnly), nil, "203.0.113.20")
	if strings.Contains(page, "Secretmark") || strings.Contains(page, url.QueryEscape(times[0])+`"`) || strings.Contains(page, times[0]+`"`) {
		t.Error("the page offers or shows a time the calendar has taken")
	}
	times = c.times(page)
	form := url.Values{"minutes": {"30"}, "start": {times[0]}, "name": {"Kim Park"}, "email": {"Kim@Kim.example"}}
	if status, page, _ := c.visit("POST", "/book/ana", form, "203.0.113.21"); status != 400 || !strings.Contains(page, "an answer, please") {
		t.Errorf("a booking with a required question left out: %d", status)
	}
	form.Set("q0", "Ovens for three kitchens.")
	status, _, to := c.visit("POST", "/book/ana", form, "203.0.113.21")
	if status != 303 || !managed.MatchString(to) {
		t.Fatalf("booking answered %d to %q", status, to)
	}
	token := managed.FindStringSubmatch(to)[1]
	if n := c.count(`SELECT count(*) FROM event x JOIN person p ON p.id = x.who_id JOIN record r ON r.id = p.id JOIN _object o ON o.id = r.object_id
		WHERE x.booking_page_id IS NOT NULL AND p.email = 'kim@kim.example' AND o.name = 'lead' AND x.description LIKE '%three kitchens%'`); n != 1 {
		t.Error("the booking made no event with a new lead")
	}
	var meet string
	for _, ev := range f.events {
		if strings.HasPrefix(ev.Summary, "Intro call with Kim") {
			meet = ev.Link
		}
	}
	if meet == "" {
		t.Error("the meeting is not on the host's calendar with a Meet link")
	}
	// The same time again is taken.
	if status, page, _ := c.visit("POST", "/book/ana", form, "203.0.113.22"); status != 409 || !strings.Contains(page, "just taken") {
		t.Errorf("a time booked twice: %d", status)
	}
	c.sync()
	var confirmation string
	for _, m := range f.sent() {
		if strings.Contains(m.Headers["To"], "kim@kim.example") {
			confirmation = m.Text
		}
	}
	if !strings.Contains(confirmation, "/book/manage/"+token) || !strings.Contains(confirmation, meet) {
		t.Errorf("the confirmation: %q", confirmation)
	}
	if _, page, _ := c.visit("GET", "/book/manage/"+token+"?booked=1", nil, "203.0.113.21"); !strings.Contains(page, "You’re booked") {
		t.Error("the booker's page does not say they're booked")
	}
	// The booking as a file for the booker's own calendar: the meeting and its link, under an id that is not the link.
	if status, file, _ := c.visit("GET", "/book/manage/"+token+"/meeting.ics", nil, "203.0.113.21"); status != 200 || !strings.Contains(file, "BEGIN:VEVENT") || !strings.Contains(file, "LOCATION:"+meet) ||
		!strings.Contains(file, "DTSTART:") || strings.Contains(file, "UID:"+token) {
		t.Errorf("the calendar file: %d %q", status, file)
	}
	// Moved, then cancelled, from the booker's link: to the same weekday a week on, a whole day of times whatever the hour now.
	_, page, _ = c.visit("GET", "/book/manage/"+token+"?move=1&day="+first.AddDate(0, 0, 7).Format(time.DateOnly), nil, "203.0.113.21")
	moves := regexp.MustCompile(`name="start" value="([^"]+)"`).FindAllStringSubmatch(page, -1)
	if len(moves) < 2 {
		t.Fatalf("no times to move to: %d", len(moves))
	}
	if status, _, _ := c.visit("POST", "/book/manage/"+token, url.Values{"start": {moves[1][1]}}, "203.0.113.21"); status != 303 {
		t.Errorf("moving: %d", status)
	}
	if got := c.text(`SELECT start_at FROM event WHERE booking_page_id IS NOT NULL`); got != moves[1][1] {
		t.Errorf("moved to %s, not %s", got, moves[1][1])
	}
	if status, _, _ := c.visit("POST", "/book/manage/"+token, url.Values{"do": {"cancel"}}, "203.0.113.21"); status != 303 {
		t.Errorf("cancelling: %d", status)
	}
	if _, page, _ := c.visit("GET", "/book/manage/"+token, nil, "203.0.113.21"); !strings.Contains(page, "cancelled") {
		t.Error("the booker's page does not say it's cancelled")
	}
	if status, file, _ := c.visit("GET", "/book/manage/"+token+"/meeting.ics", nil, "203.0.113.21"); status != 404 || strings.Contains(file, "VEVENT") {
		t.Errorf("a cancelled meeting's calendar file: %d", status)
	}
	if n := c.count(`SELECT count(*) FROM event x JOIN record r ON r.id = x.id WHERE x.booking_page_id IS NOT NULL AND r.deleted_at IS NULL`); n != 0 {
		t.Error("a cancelled booking is still an event")
	}
}

// A page's link to join is one its bookings will really get: Meet from a Google calendar, Teams
// from Microsoft 365's, Zoom from the company's Zoom. One that can't be made is refused as the
// page's way to meet, said where it is chosen with why, and never promised to a stranger.
func TestABookingPageNeverPromisesACallNothingWillMake(t *testing.T) {
	c, _ := google(t)
	linkOf := func(who signed, slug, kind string) map[string]any {
		t.Helper()
		for _, p := range c.get(who, "GET", "/api/booking-pages", nil)["list"].([]any) {
			if p := p.(map[string]any); p["slug"] == slug {
				for _, l := range p["links"].([]any) {
					if l := l.(map[string]any); l["kind"] == kind {
						return l
					}
				}
			}
		}
		t.Fatalf("%s's %s link is not said", slug, kind)
		return nil
	}
	if status, said, fields := c.ask(ana, "POST", "/api/booking-pages", map[string]any{"slug": "ana-zoom", "name": "Intro", "minutes": []int{30}, "meeting": "zoom"}); status != 400 || fields != "meeting" || !strings.Contains(said, "Zoom") {
		t.Errorf("a page meeting by Zoom, never set up: %d %s %s", status, fields, said)
	}
	c.get(ana, "POST", "/api/booking-pages", map[string]any{"slug": "ana", "name": "Intro call", "minutes": []int{30}, "notice_minutes": 0, "days_ahead": 14, "meeting": "meet"})
	if l := linkOf(ana, "ana", "meet"); l["state"] != "ready" {
		t.Errorf("Meet from Ana's own Google calendar: %v", l)
	}
	if l := linkOf(ana, "ana", "teams"); l["state"] != "off" || l["fix"] != "app" || !strings.Contains(l["why"].(string), "Microsoft 365") {
		t.Errorf("Teams, with Microsoft 365 never set up: %v", l)
	}
	if l := linkOf(ana, "ana", "zoom"); l["state"] != "off" || l["fix"] != "app" || !strings.Contains(l["why"].(string), "Zoom") {
		t.Errorf("Zoom, never set up: %v", l)
	}
	if _, page, _ := c.visit("GET", "/book/ana?tz=UTC", nil, "203.0.113.50"); !strings.Contains(page, "Video call") {
		t.Error("a page whose bookings get a Meet link does not say it is a video call")
	}
	// Ben's calendar isn't connected: a page of his kept from before at Meet says so, and promises no call.
	page := c.get(ben, "POST", "/api/booking-pages", map[string]any{"slug": "ben", "name": "Site visit", "minutes": []int{120}, "notice_minutes": 0, "days_ahead": 14})
	c.DB.Exec(`UPDATE booking_page SET meeting = 'meet' WHERE id = ?`, page["id"])
	if l := linkOf(ben, "ben", "meet"); l["state"] != "off" || l["fix"] != "mailbox" || !strings.Contains(l["why"].(string), "Google") {
		t.Errorf("Meet for Ben, whose calendar isn't connected: %v", l)
	}
	if _, shown, _ := c.visit("GET", "/book/ben?tz=UTC", nil, "203.0.113.50"); strings.Contains(shown, "Video call") || !strings.Contains(shown, "Site visit") {
		t.Error("a page whose bookings get no link promises a video call")
	}
	// What it already has is not refused when the rest of the page changes.
	if status, said, _ := c.ask(ben, "PATCH", fmt.Sprintf("/api/booking-pages/%.0f", page["id"]), map[string]any{"slug": "ben", "name": "Site visit, two hours", "minutes": []int{120}, "days_ahead": 14, "meeting": "meet", "is_active": true}); status != 200 {
		t.Errorf("renaming a page whose link waits on its host: %d %s", status, said)
	}
	// A practice calendar makes practice links, and says so.
	p := start(t)
	p.roster(ana)
	p.get(ana, "POST", "/api/connections/practice", nil)
	p.get(ana, "POST", "/api/booking-pages", map[string]any{"slug": "ana", "name": "Intro call", "minutes": []int{30}, "meeting": "meet"})
	for _, x := range p.get(ana, "GET", "/api/booking-pages", nil)["list"].([]any) {
		for _, l := range x.(map[string]any)["links"].([]any) {
			if l := l.(map[string]any); l["kind"] != "zoom" && l["state"] != "practice" {
				t.Errorf("a link from a practice calendar: %v", l)
			}
		}
	}
}

// A page says what to expect and, for a meeting in person, where: beside its times, on the
// booker's ticket, on the meeting in the host's calendar and in the booker's calendar file.
func TestABookingPageSaysWhatAndWhere(t *testing.T) {
	c, _ := google(t)
	if status, _, fields := c.ask(ana, "POST", "/api/booking-pages", map[string]any{"slug": "visit", "name": "Site visit", "minutes": []int{60}, "about": strings.Repeat("x", 501)}); status != 400 || fields != "about" {
		t.Errorf("what to expect, too long: %d %s", status, fields)
	}
	c.get(ana, "POST", "/api/booking-pages", map[string]any{"slug": "visit", "name": "Site visit", "minutes": []int{60}, "notice_minutes": 0, "days_ahead": 14,
		"about": "We measure the room and look at the gas line.", "place": "  At your   kitchen "})
	_, page, _ := c.visit("GET", "/book/visit?tz=UTC", nil, "203.0.113.60")
	if !strings.Contains(page, "We measure the room") || !strings.Contains(page, "At your kitchen") {
		t.Fatal("the page does not say what to expect and where")
	}
	times := c.times(page)
	status, _, to := c.visit("POST", "/book/visit", url.Values{"minutes": {"60"}, "start": {times[0]}, "name": {"Kim Park"}, "email": {"kim@kim.example"}}, "203.0.113.61")
	if status != 303 {
		t.Fatalf("booking: %d", status)
	}
	if where := c.text(`SELECT location FROM event WHERE booking_page_id IS NOT NULL`); where != "At your kitchen" {
		t.Errorf("the meeting's place: %q", where)
	}
	token := managed.FindStringSubmatch(to)[1]
	if _, ticket, _ := c.visit("GET", "/book/manage/"+token+"?booked=1&tz=UTC", nil, "203.0.113.61"); !strings.Contains(ticket, "At your kitchen") || !strings.Contains(ticket, `class="what">Site visit`) {
		t.Error("the ticket does not say what was booked and where")
	}
	if _, file, _ := c.visit("GET", "/book/manage/"+token+"/meeting.ics", nil, "203.0.113.61"); !strings.Contains(file, "LOCATION:At your kitchen") {
		t.Errorf("the calendar file: %q", file)
	}
}

// A booking page flooded, asked for another person's calendar, or for times it does not
// offer, gives nothing away and books nothing.
// A day the company keeps as a holiday is offered on no booking page.
func TestABookingPageKeepsTheCompanysHolidays(t *testing.T) {
	c, _ := google(t)
	var week []map[string]int
	for day := range 7 {
		week = append(week, map[string]int{"weekday": day, "from_minute": 0, "to_minute": 1440})
	}
	c.get(ana, "PUT", "/api/setup/company", map[string]any{"name": "Northwind", "currency": "USD", "time_zone": "UTC", "hours": week})
	// The page keeps hours of its own, painted: the company's holidays close it all the same.
	c.get(ana, "POST", "/api/booking-pages", map[string]any{"slug": "ana", "name": "Intro call", "minutes": []int{30}, "notice_minutes": 0, "days_ahead": 14, "week": week})
	_, page, _ := c.visit("GET", "/book/ana", nil, "203.0.113.20")
	times := c.times(page)
	if len(times) == 0 {
		t.Fatal("the page offers nothing")
	}
	first, _ := time.Parse(time.RFC3339, times[0])
	day := first.In(c.e.Catalog().Zone()).Format(time.DateOnly)
	c.get(ana, "POST", "/api/setup/holidays", map[string]any{"name": "Closed", "start_date": day, "end_date": day})
	_, page, _ = c.visit("GET", "/book/ana?day="+day, nil, "203.0.113.20")
	for _, at := range c.times(page) {
		if t2, _ := time.Parse(time.RFC3339, at); t2.In(c.e.Catalog().Zone()).Format(time.DateOnly) == day {
			t.Fatalf("the page offers %s, on the company's holiday", at)
		}
	}
	if strings.Contains(page, "day="+day+`"`) {
		t.Error("the holiday is still a day to pick")
	}
}

func TestABookingPageGivesNothingAway(t *testing.T) {
	c, f := google(t)
	c.get(ana, "POST", "/api/booking-pages", map[string]any{"slug": "ana-two", "name": "Demo", "minutes": []int{30}, "notice_minutes": 0, "days_ahead": 3})
	f.schedule("Privatemark", time.Now().Add(10*24*time.Hour), 60)
	// Each answer has a script nonce of its own; nothing else may differ.
	nonce := regexp.MustCompile(`nonce="[^"]*"`)
	_, plain, _ := c.visit("GET", "/book/ana-two?tz=UTC", nil, "203.0.113.30")
	_, other, _ := c.visit("GET", "/book/ana-two?tz=UTC&user=2&user_id=2&team_id=1&days_ahead=90", nil, "203.0.113.30")
	if nonce.ReplaceAllString(plain, "") != nonce.ReplaceAllString(other, "") || strings.Contains(plain, "Privatemark") {
		t.Error("the page answers what it was asked beyond its own settings")
	}
	if status, _, _ := c.visit("GET", "/book/nobody", nil, "203.0.113.30"); status != 404 {
		t.Errorf("a page that isn't there: %d", status)
	}
	night := time.Now().AddDate(0, 0, 1).Truncate(24 * time.Hour).Add(3 * time.Hour).UTC().Format(time.RFC3339)
	for _, start := range []string{night, time.Now().AddDate(0, 0, 10).UTC().Format(time.RFC3339), "not a time", time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)} {
		form := url.Values{"minutes": {"30"}, "start": {start}, "name": {"Mallory"}, "email": {"m@evil.example"}}
		if status, _, _ := c.visit("POST", "/book/ana-two", form, "203.0.113.31"); status == 303 {
			t.Errorf("a time the page does not offer was booked: %s", start)
		}
	}
	var last int
	for i := range 12 {
		form := url.Values{"minutes": {"30"}, "start": {"x"}, "name": {fmt.Sprint("F", i)}, "email": {"f@evil.example"}}
		last, _, _ = c.visit("POST", "/book/ana-two", form, "203.0.113.32")
	}
	if last != 429 {
		t.Errorf("twelve bookings in a row from one address: the last answered %d", last)
	}
	if n := c.count(`SELECT count(*) FROM event WHERE booking_page_id IS NOT NULL`); n != 0 {
		t.Errorf("%d bookings were made", n)
	}
	for _, bad := range []string{"1-00", "abc", "999999-0123456789abcdef0123456789abcdef", ""} {
		if status, page, _ := c.visit("GET", "/book/manage/"+bad, nil, "203.0.113.33"); status != 404 && status != 301 || strings.Contains(page, "Demo with") {
			t.Errorf("a made-up link %q: %d", bad, status)
		}
		if status, file, _ := c.visit("GET", "/book/manage/"+bad+"/meeting.ics", nil, "203.0.113.33"); status == 200 || strings.Contains(file, "VEVENT") {
			t.Errorf("a made-up link's calendar file %q: %d", bad, status)
		}
	}
}

func TestASequenceStopsOnAReply(t *testing.T) {
	c, f := google(t)
	dana := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"first_name": "Dana", "last_name": "Diaz", "email": "dana@acme.example"}})
	kim := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"first_name": "Kim", "last_name": "Park", "email": "kim@kim.example"}})
	tpl := c.get(ana, "POST", "/api/templates", map[string]any{"name": "Hello", "object": "contact", "subject": "Ovens for {{Contact.FirstName}}", "body": "Hello {{Contact.FirstName}}, shall we talk?"})
	if status, said, fields := c.ask(ana, "POST", "/api/templates", map[string]any{"name": "Broken", "object": "contact", "subject": "x", "body": "{{Contact.Nothing}}"}); status != 400 || fields != "body" {
		t.Errorf("a template with a merge field that is no field: %d %s", status, said)
	}
	seq := c.get(ana, "POST", "/api/sequences", map[string]any{"name": "Intro", "send_days": "0123456", "from_minute": 0, "to_minute": 1440, "steps": []map[string]any{
		{"kind": "mail", "wait_days": 0, "email_template_id": tpl["id"]}, {"kind": "task", "wait_days": 2, "task_subject": "Call them"}, {"kind": "mail", "wait_days": 3, "email_template_id": tpl["id"], "is_reply": true}}})
	path := fmt.Sprintf("/api/sequences/%.0f/enrol", seq["id"])
	many := make([]int, 251)
	if status, said, _ := c.ask(ana, "POST", path, map[string]any{"people": many}); status != 400 || !strings.Contains(said, "newsletter") {
		t.Errorf("enrolling 251: %d %s", status, said)
	}
	got := c.get(ana, "POST", path, map[string]any{"people": []any{dana["id"], kim["id"]}})
	if got["enrolled"] != float64(2) {
		t.Fatalf("enrolled: %v", got)
	}
	c.sync()
	if n := c.count(`SELECT count(*) FROM outbox a JOIN outbox b ON b.id > a.id WHERE a.purpose = 'sequence' AND b.purpose = 'sequence' AND b.send_at >= strftime('%Y-%m-%dT%H:%M:%SZ', a.send_at, '+2 minutes')`); n != 1 {
		t.Error("a mailbox's sequence mail is not spaced two minutes apart")
	}
	c.DB.Exec(`UPDATE outbox SET send_at = ? WHERE state = 'waiting'`, time.Now().UTC().Format(time.RFC3339))
	c.sync()
	var toDana, toKim *fakeMessage
	for _, m := range f.sent() {
		switch {
		case strings.Contains(m.Headers["To"], "dana@"):
			toDana = m
		case strings.Contains(m.Headers["To"], "kim@"):
			toKim = m
		}
	}
	if toDana == nil || toKim == nil {
		t.Fatalf("the first step sent %d mails", len(f.sent()))
	}
	// Asked about people in hand, each sequence says which of them are in it now, and how far along.
	among := func(people ...any) []any {
		t.Helper()
		got, _ := c.get(ana, "GET", fmt.Sprintf("/api/sequences?people=%.0f,%.0f", people...), nil)["list"].([]any)[0].(map[string]any)["among"].([]any)
		return got
	}
	if in := among(dana["id"], kim["id"]); len(in) != 2 || in[0].(map[string]any)["steps_done"] != float64(1) {
		t.Errorf("the people in hand who are in the sequence: %v", in)
	}
	if !strings.Contains(toDana.Text, "Hello Dana") || !strings.Contains(string(toDana.Raw), "List-Unsubscribe: <https://crm.example.llocal.app/unsubscribe/") || !optOut.MatchString(toDana.Text) {
		t.Errorf("a sequence mail: %s", toDana.Raw)
	}
	// Dana answers: her sequence stops, and the step's report counts the reply.
	f.add(&fakeMessage{Date: time.Now(), Labels: []string{"INBOX"}, Headers: map[string]string{"Message-ID": "<reply@acme.example>", "From": "dana@acme.example", "To": "ana@northwind.example",
		"Subject": "Re: Ovens for Dana", "In-Reply-To": toDana.Headers["Message-ID"]}, Text: "Yes, Thursday."})
	c.sync()
	if why := c.text(`SELECT stop_reason FROM enrolment WHERE person_id = ?`, dana["id"]); why != "replied" {
		t.Errorf("Dana's enrolment after her reply: %q", why)
	}
	if in := among(dana["id"], kim["id"]); len(in) != 1 || in[0].(map[string]any)["id"] != kim["id"] {
		t.Errorf("after Dana's reply, the people in hand in the sequence: %v", in)
	}
	steps := c.get(ana, "GET", "/api/sequences", nil)["list"].([]any)[0].(map[string]any)["steps"].([]any)
	if s := steps[0].(map[string]any); s["sent"] != float64(2) || s["replied"] != float64(1) {
		t.Errorf("the first step's report: %v", s)
	}
	// Kim's own link unsubscribes Kim, signed out; the same link shaped for Dana does nothing.
	token := optOut.FindStringSubmatch(toKim.Text)[1]
	forged := fmt.Sprintf("%.0f-%s", dana["id"], strings.SplitN(token, "-", 2)[1])
	if status, page, _ := c.visit("GET", "/unsubscribe/"+token, nil, "203.0.113.40"); status != 200 || !strings.Contains(page, "Unsubscribe?") || c.count(`SELECT count(*) FROM person WHERE has_opted_out_of_email = 1`) != 0 {
		t.Error("opening the link unsubscribed before the press, or did not ask")
	} else if !strings.Contains(page, "k•••@kim.example") || strings.Contains(page, "kim@") {
		t.Error("the page does not show whose address it is, hidden but for its first letter")
	}
	if status, page, _ := c.visit("GET", "/unsubscribe/"+forged, nil, "203.0.113.40"); status != 404 || strings.Contains(page, "acme.example") || strings.Contains(page, "kim.example") {
		t.Errorf("a forged link's page: %d, or it names an address", status)
	}
	if status, page, _ := c.visit("POST", "/unsubscribe/"+forged, url.Values{}, "203.0.113.40"); status != 404 || strings.Contains(page, "re unsubscribed") {
		t.Errorf("Kim's link shaped for Dana: %d", status)
	}
	if status, page, _ := c.visit("POST", "/unsubscribe/"+token, url.Values{"List-Unsubscribe": {"One-Click"}}, "203.0.113.40"); status != 200 || !strings.Contains(page, "re unsubscribed") {
		t.Errorf("unsubscribing: %d", status)
	}
	if n := c.count(`SELECT count(*) FROM person WHERE has_opted_out_of_email = 1 AND id = ?`, kim["id"]); n != 1 || c.count(`SELECT count(*) FROM person WHERE has_opted_out_of_email = 1`) != 1 {
		t.Error("the wrong people are unsubscribed")
	}
	if why := c.text(`SELECT stop_reason FROM enrolment WHERE person_id = ?`, kim["id"]); why != "unsubscribed" {
		t.Errorf("Kim's enrolment: %q", why)
	}
	again := c.get(ana, "POST", path, map[string]any{"people": []any{kim["id"]}})
	if again["enrolled"] != float64(0) || !strings.Contains(fmt.Sprint(again["skipped"]), "unsubscribed") {
		t.Errorf("enrolling someone unsubscribed: %v", again)
	}
}

// A mailbox sends no more sequence mail in a day than Setup allows; the rest wait for the
// next day's sending hours.
func TestASequenceKeepsToItsDailyNumber(t *testing.T) {
	c, f := google(t)
	if status, said, _ := c.ask(ana, "PUT", "/api/setup/mail", map[string]any{"mail_days": 90, "sequence_daily_limit": 1}); status != 204 {
		t.Fatalf("mail settings: %d %s", status, said)
	}
	tpl := c.get(ana, "POST", "/api/templates", map[string]any{"name": "Hi", "subject": "Hi", "body": "Hi."})
	seq := c.get(ana, "POST", "/api/sequences", map[string]any{"name": "Daily", "send_days": "0123456", "from_minute": 0, "to_minute": 1440, "steps": []map[string]any{
		{"kind": "mail", "email_template_id": tpl["id"]}}})
	var people []any
	for i := range 3 {
		p := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "P" + strconv.Itoa(i), "email": fmt.Sprintf("p%d@people.example", i)}})
		people = append(people, p["id"])
	}
	c.get(ana, "POST", fmt.Sprintf("/api/sequences/%.0f/enrol", seq["id"]), map[string]any{"people": people})
	c.sync()
	if n := len(f.sent()); n != 1 {
		t.Errorf("a mailbox allowed one a day sent %d", n)
	}
	if n := c.count(`SELECT count(*) FROM enrolment WHERE state = 'active' AND next_at > ?`, time.Now().UTC().Format(time.RFC3339)); n != 2 {
		t.Errorf("%d enrolments wait for tomorrow", n)
	}
}

// Stopping a person takes back their mail that has not gone: it is never sent, its step's
// report does not count it, and a mailbox's day is counted in its sender's own time zone.
func TestAStopTakesBackWhatHasNotGone(t *testing.T) {
	c, f := google(t)
	c.get(ana, "PATCH", "/api/me/settings", map[string]any{"time_zone": "America/Denver"})
	// Late afternoon in Denver, on a day still ahead: what the test makes due by the real clock is due by this one too.
	now := time.Now().UTC().Truncate(24 * time.Hour).Add(47 * time.Hour)
	c.e.Now = func() time.Time { return now }
	tpl := c.get(ana, "POST", "/api/templates", map[string]any{"name": "Hi", "subject": "Hi", "body": "Hi."})
	seq := c.get(ana, "POST", "/api/sequences", map[string]any{"name": "Two", "send_days": "0123456", "from_minute": 0, "to_minute": 1440, "steps": []map[string]any{
		{"kind": "mail", "email_template_id": tpl["id"]}, {"kind": "task", "wait_days": 2, "task_subject": "Call"}}})
	dana := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Diaz", "email": "dana@acme.example"}})
	kim := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Park", "email": "kim@kim.example"}})
	c.get(ana, "POST", fmt.Sprintf("/api/sequences/%.0f/enrol", seq["id"]), map[string]any{"people": []any{dana["id"], kim["id"]}})
	c.sync()
	var waiting float64
	for _, p := range c.get(ana, "GET", fmt.Sprintf("/api/sequences/%.0f/people", seq["id"]), nil)["people"].([]any) {
		if p := p.(map[string]any); p["person_id"] == kim["id"] {
			waiting = p["id"].(float64)
		}
	}
	if c.count(`SELECT count(*) FROM outbox WHERE state = 'waiting' AND enrolment_id = ?`, waiting) != 1 {
		t.Fatal("Kim's mail is not the one waiting its two minutes")
	}
	// Dana's was due at once, and went at once, as mail a person writes does: the clock has not moved.
	if n := c.count(`SELECT count(*) FROM outbox WHERE state = 'sent' AND purpose = 'sequence'`); n != 1 {
		t.Errorf("%d sequence mails went when one was due", n)
	}
	if status, said, _ := c.ask(ana, "DELETE", fmt.Sprintf("/api/enrolments/%.0f", waiting), nil); status != 204 {
		t.Fatalf("stopping Kim: %d %s", status, said)
	}
	now = now.Add(10 * time.Minute)
	c.sync()
	for _, m := range f.sent() {
		if strings.Contains(m.Headers["To"], "kim@") {
			t.Error("Kim was sent the mail after being stopped")
		}
	}
	if n := c.count(`SELECT count(*) FROM item WHERE kind = 'email' AND direction = 'out'`); n != 1 {
		t.Errorf("%d mails are kept as written; one went", n)
	}
	if s := c.get(ana, "GET", "/api/sequences", nil)["list"].([]any)[0].(map[string]any)["steps"].([]any)[0].(map[string]any); s["sent"] != float64(1) {
		t.Errorf("the first step says %v sent", s["sent"])
	}
	now = now.Truncate(24 * time.Hour).Add(25 * time.Hour) // past midnight in UTC, still the same day in Denver
	var today float64 = -1
	for _, cn := range c.get(ana, "GET", "/api/connections", nil)["connections"].([]any) {
		for _, m := range cn.(map[string]any)["mailboxes"].([]any) {
			if m := m.(map[string]any); m["kind"] == "personal" {
				today = m["sequence_sent_today"].(float64)
			}
		}
	}
	if today != 1 {
		t.Errorf("the mailbox says %v sequence mails today in Denver; one went", today)
	}
}

// A flow enrols the contact it is about, from its owner's mailbox.
func TestAFlowEnrols(t *testing.T) {
	c, _ := google(t)
	tpl := c.get(ana, "POST", "/api/templates", map[string]any{"name": "Welcome", "subject": "Welcome", "body": "Welcome."})
	seq := c.get(ana, "POST", "/api/sequences", map[string]any{"name": "Welcome", "steps": []map[string]any{{"kind": "mail", "email_template_id": tpl["id"]}}})
	if status, said, fields := c.ask(ana, "POST", "/api/setup/flows", map[string]any{"name": "Bad enrol", "object": "account", "trigger": "made",
		"steps": []any{map[string]any{"do": "enrol", "sequence": seq["id"]}}}); status != 400 || fields != "steps.0" {
		t.Errorf("a flow enrolling an account: %d %s %s", status, fields, said)
	}
	flow := c.get(ana, "POST", "/api/setup/flows", map[string]any{"name": "Enrol new contacts", "object": "contact", "trigger": "made",
		"steps": []any{map[string]any{"do": "enrol", "sequence": seq["id"]}}})
	c.get(ana, "POST", fmt.Sprintf("/api/setup/flows/%.0f/switch", flow["id"]), map[string]any{"on": true})
	kim := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Park", "email": "kim@kim.example"}})
	c.drain()
	if n := c.count(`SELECT count(*) FROM enrolment WHERE person_id = ? AND sequence_id = ?`, kim["id"], seq["id"]); n != 1 {
		t.Errorf("the flow made %d enrolments", n)
	}
}

// A new sequence writes to nobody at night or at the weekend: it sends on the company's working
// days and in its hours, unless its owner says otherwise.
func TestANewSequenceKeepsTheCompanysHours(t *testing.T) {
	c := start(t)
	c.roster(ana)
	for _, q := range []string{`INSERT INTO business_hours (id, name, time_zone) VALUES (90, 'Office', 'UTC')`,
		`INSERT INTO business_hours_interval (business_hours_id, weekday, from_minute, to_minute) VALUES (90, 1, 540, 1080), (90, 2, 540, 1080), (90, 3, 540, 1080), (90, 4, 540, 1080), (90, 5, 540, 1020), (90, 6, 600, 840)`,
		`UPDATE company SET business_hours_id = 90`} {
		if _, err := c.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	made := c.get(ana, "POST", "/api/sequences", map[string]any{"name": "Hello", "steps": []map[string]any{{"kind": "task", "task_subject": "Call"}}})
	var days string
	var from, to int
	if err := c.DB.QueryRow(`SELECT send_days, from_minute, to_minute FROM sequence WHERE id = ?`, made["id"]).Scan(&days, &from, &to); err != nil || days != "123456" || from != 540 || to != 1080 {
		t.Errorf("a new sequence sends on %q from %d to %d, not the company's days and hours", days, from, to)
	}
	if sends := c.get(ana, "GET", "/api/connections", nil)["sequence_sends"]; fmt.Sprint(sends) != "map[from_minute:540 send_days:123456 to_minute:1080]" {
		t.Errorf("a new sequence on the screen sends %v", sends)
	}
}

// A meeting booked, moved or cancelled by its customer reaches its host: a line in the bell
// that says which, never that something was handed over, and for a move or a cancel a line in
// the history of whom it is with. What each card says of that meeting follows it, and the
// customer is told only what will happen: a confirmation only from a mailbox that sends.
func TestTheHostIsToldOfABookingMovedOrCancelled(t *testing.T) {
	c, _ := google(t)
	c.get(ana, "POST", "/api/booking-pages", map[string]any{"slug": "ana", "name": "Intro call", "minutes": []int{30}, "notice_minutes": 0, "days_ahead": 14, "meeting": "none"})
	kim := c.get(ana, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"first_name": "Kim", "last_name": "Park", "email": "kim@kim.example", "company": "Kim's"}})
	tpl := c.get(ana, "POST", "/api/templates", map[string]any{"name": "Hello", "object": "lead", "subject": "Hello", "body": "Hello, shall we talk?"})
	seq := c.get(ana, "POST", "/api/sequences", map[string]any{"name": "Intro", "send_days": "0123456", "from_minute": 0, "to_minute": 1440, "steps": []map[string]any{{"kind": "mail", "wait_days": 0, "email_template_id": tpl["id"]}}})
	c.get(ana, "POST", fmt.Sprintf("/api/sequences/%.0f/enrol", seq["id"]), map[string]any{"people": []any{kim["id"]}})
	c.DB.Exec(`DELETE FROM notification`)
	notices := func(kind string) []map[string]any {
		t.Helper()
		var out []map[string]any
		for _, n := range c.get(ana, "GET", "/api/notifications", nil)["notifications"].([]any) {
			if n := n.(map[string]any); n["kind"] == kind {
				out = append(out, n)
			}
		}
		return out
	}
	times := c.times(func() string { _, page, _ := c.visit("GET", "/book/ana", nil, "203.0.113.30"); return page }())
	_, _, to := c.visit("POST", "/book/ana", url.Values{"minutes": {"30"}, "start": {times[0]}, "name": {"Kim Park"}, "email": {"kim@kim.example"}}, "203.0.113.30")
	token := managed.FindStringSubmatch(to)[1]
	if got := notices("booking"); len(got) != 1 || got[0]["record_id"] != kim["id"] || !strings.Contains(fmt.Sprint(got[0]["body"]), `"did":"booked"`) || len(notices("assigned")) != 0 {
		t.Errorf("the host's bell after a booking: %v, and %d handed over", got, len(notices("assigned")))
	}
	if _, page, _ := c.visit("GET", "/book/manage/"+token+"?booked=1", nil, "203.0.113.30"); !strings.Contains(page, "A confirmation is on its way to kim@kim.example.") {
		t.Error("a booking from a mailbox that sends does not say the confirmation is on its way")
	}
	enrolment := func() map[string]any {
		t.Helper()
		return c.get(ana, "GET", fmt.Sprintf("/api/records/lead/%.0f/enrolments", kim["id"]), nil)["list"].([]any)[0].(map[string]any)
	}
	if n := enrolment(); n["stop_reason"] != "booked" || fmt.Sprint(n["meeting"]) != fmt.Sprint(map[string]any{"start_at": times[0], "cancelled": false}) {
		t.Errorf("the sequence's card after the booking: %v", n)
	}
	// Moved by the customer: the page says from when to when, the host is told, and the lead's history has it.
	_, page, _ := c.visit("GET", "/book/manage/"+token+"?move=1&day="+times[0][:10], nil, "203.0.113.30")
	moves := regexp.MustCompile(`name="start" value="([^"]+)"`).FindAllStringSubmatch(page, -1)
	_, _, to = c.visit("POST", "/book/manage/"+token, url.Values{"start": {moves[1][1]}}, "203.0.113.30")
	if !strings.Contains(to, "moved="+url.QueryEscape(times[0])) {
		t.Fatalf("a move went to %s", to)
	}
	if _, page, _ := c.visit("GET", to, nil, "203.0.113.30"); !strings.Contains(page, "Your meeting is moved") || !strings.Contains(page, "Moved from ") || !strings.Contains(page, "The new time is on its way to kim@kim.example.") {
		t.Error("the booker's page after a move does not say it moved, from when to when")
	}
	if got := notices("booking"); len(got) != 2 || !strings.Contains(fmt.Sprint(got[0]["body"]), `"did":"moved"`) || !strings.Contains(fmt.Sprint(got[0]["body"]), `"was":"`+times[0]) {
		t.Errorf("the host's bell after a move: %v", got)
	}
	meetings := func() []map[string]any {
		t.Helper()
		var out []map[string]any
		for _, line := range c.get(ana, "GET", fmt.Sprintf("/api/records/lead/%.0f/timeline?kind=meeting,event", kim["id"]), nil)["past"].([]any) {
			if line := line.(map[string]any); line["event"] == "meeting" {
				out = append(out, line)
			}
		}
		return out
	}
	if got := meetings(); len(got) != 1 || got[0]["old_value"] != times[0]+" Intro call" || got[0]["new_value"] != moves[1][1] || got[0]["changed_by"] != nil {
		t.Errorf("the lead's meetings after a move: %v", got)
	}
	// Cancelled: the same, and the sequence's card says the meeting that stopped it is cancelled.
	c.visit("POST", "/book/manage/"+token, url.Values{"do": {"cancel"}}, "203.0.113.30")
	if got := notices("booking"); len(got) != 3 || !strings.Contains(fmt.Sprint(got[0]["body"]), `"did":"cancelled"`) {
		t.Errorf("the host's bell after a cancel: %v", got)
	}
	if got := meetings(); len(got) != 2 || got[0]["new_value"] != nil {
		t.Errorf("the lead's meetings after a cancel: %v", got)
	}
	if n := enrolment(); n["meeting"].(map[string]any)["cancelled"] != true {
		t.Errorf("the sequence's card after the cancel: %v", n)
	}
	// The host booking on their own page, signed in, is told nothing of it.
	_, page, _ = c.visit("GET", "/book/ana", nil, "203.0.113.31")
	r := httptest.NewRequest("POST", "/book/ana", strings.NewReader(url.Values{"minutes": {"30"}, "start": {c.times(page)[0]}, "name": {"Lee Ray"}, "email": {"lee@lee.example"}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("X-Real-IP", "203.0.113.31")
	c.sign(r, ana)
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	if w.Code != 303 || len(notices("booking")) != 3 || len(notices("assigned")) != 0 {
		t.Errorf("a host's own booking: %d, %d booking notices, %d handed over", w.Code, len(notices("booking")), len(notices("assigned")))
	}
	// And cancelled by her on its own page, signed in: hers too, and in the history as hers.
	r = httptest.NewRequest("POST", w.Header().Get("Location"), strings.NewReader(url.Values{"do": {"cancel"}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("X-Real-IP", "203.0.113.31")
	c.sign(r, ana)
	w = httptest.NewRecorder()
	c.ServeHTTP(w, r)
	if w.Code != 303 || len(notices("booking")) != 3 || c.count(`SELECT count(*) FROM field_history WHERE event = 'meeting' AND new_value IS NULL AND changed_by = (SELECT id FROM _user WHERE email = 'ana@northwind.example')`) != 1 {
		t.Errorf("a host's own cancel: %d, %d booking notices", w.Code, len(notices("booking")))
	}
}

// A host whose mail goes to nobody, a practice mailbox's, never promises the customer a
// confirmation: the page says how to come back to it instead.
func TestAPracticeHostPromisesNoConfirmation(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	c.get(ana, "POST", "/api/connections/practice", map[string]any{})
	c.get(ana, "POST", "/api/booking-pages", map[string]any{"slug": "ana", "name": "Intro call", "minutes": []int{30}, "notice_minutes": 0, "days_ahead": 14, "meeting": "none"})
	_, page, _ := c.visit("GET", "/book/ana", nil, "203.0.113.40")
	_, _, to := c.visit("POST", "/book/ana", url.Values{"minutes": {"30"}, "start": {c.times(page)[0]}, "name": {"Kim Park"}, "email": {"kim@kim.example"}}, "203.0.113.40")
	if _, page, _ := c.visit("GET", to, nil, "203.0.113.40"); strings.Contains(page, "on its way") || !strings.Contains(page, "Keep this page’s address") {
		t.Error("a practice host's booking promises a confirmation")
	}
	event := c.text(`SELECT id FROM event WHERE booking_page_id IS NOT NULL`)
	if b := c.get(ana, "GET", "/api/events/"+event+"/booking", nil); b["mailed"] != false || !strings.Contains(fmt.Sprint(b["url"]), "/book/manage/") {
		t.Errorf("the host's side of a practice booking: %v", b)
	}
}

// Email Opt Out is kept in a person's changes, with who turned it and when: by a colleague, or
// by the unsubscribe link, which is nobody here. Salesforce's words for it find it.
func TestAnOptOutIsInThePersonsChanges(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	kim := c.get(ana, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"first_name": "Kim", "last_name": "Park", "email": "kim@kim.example", "company": "Kim's", "owner_id": c.text(`SELECT id FROM _user WHERE email = 'ben@northwind.example'`)}})
	c.get(ben, "PATCH", fmt.Sprintf("/api/records/lead/%.0f", kim["id"]), map[string]any{"values": map[string]any{"has_opted_out_of_email": true}, "was": map[string]any{"has_opted_out_of_email": false}})
	var line map[string]any
	for _, l := range c.get(ana, "GET", fmt.Sprintf("/api/records/lead/%.0f/timeline?kind=change", kim["id"]), nil)["past"].([]any) {
		if l := l.(map[string]any); l["field"] == "has_opted_out_of_email" {
			line = l
		}
	}
	if line == nil || line["changed_by.name"] != "Ben Hale" || line["new_value"] != "1" || line["changed_at"] == nil {
		t.Errorf("Email Opt Out turned on, in the lead's changes: %v", line)
	}
	found := false
	for _, p := range c.get(ben, "GET", "/api/search?q="+url.QueryEscape("Email Opt Out"), nil)["go"].([]any) {
		if p := p.(map[string]any); p["name"] == "lead" && strings.Contains(fmt.Sprint(p["says"]), "menu") {
			found = true
		}
	}
	if !found {
		t.Error("Email Opt Out, searched, does not lead to where it is turned on")
	}
}
