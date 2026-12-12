package app

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// What a salesperson's first day with mail found: a booking made beside its settings ends on
// the booker's own page, which carries Move and Cancel; its host moves or cancels it from the
// CRM; a sequence's count of what was sent never goes down, and says what a practice mailbox
// kept; a task step can be a call; anyone can learn what the CRM is joined to and ask for more;
// and the words a salesperson brings from elsewhere find their place.

func TestABookedMeetingMovesOrCancelsFromEitherSide(t *testing.T) {
	c, f := google(t)
	vic := signed{ID: "v1c", Name: "Vic Lund", Email: "vic@northwind.example", Roles: []string{"viewer"}}
	c.roster(ana, ben, vic)
	c.get(ana, "POST", "/api/booking-pages", map[string]any{"slug": "ana", "name": "Intro call", "minutes": []int{30}, "notice_minutes": 0, "days_ahead": 14, "meeting": "none"})
	_, page, _ := c.visit("GET", "/book/ana", nil, "203.0.113.60")
	times := c.times(page)
	_, _, to := c.visit("POST", "/book/ana", url.Values{"minutes": {"30"}, "start": {times[0]}, "name": {"Kim Park"}, "email": {"kim@kim.example"}, "tz": {"UTC"}}, "203.0.113.60")
	token := managed.FindStringSubmatch(to)[1]

	// The booker's page after booking may stand in the frame beside the page's settings, as the page did.
	r := httptest.NewRequest("GET", "/book/manage/"+token+"?booked=1&tz=UTC", nil)
	r.Header.Set("X-Real-IP", "203.0.113.60")
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	if policy := w.Header().Get("Content-Security-Policy"); w.Code != 200 || !strings.Contains(policy, "frame-ancestors 'self'") || !strings.Contains(w.Body.String(), "You’re booked") {
		t.Errorf("the booker's page: %d, framed by %q", w.Code, policy)
	}

	var event float64
	c.DB.QueryRow(`SELECT id FROM event WHERE booking_page_id IS NOT NULL`).Scan(&event)
	path := fmt.Sprintf("/api/events/%.0f/booking", event)
	if b := c.get(ana, "GET", path, nil); b["page"] != "Intro call" || b["may"] != true {
		t.Errorf("the host reads the booking as %v", b)
	}
	if status, said, _ := c.ask(vic, "POST", path+"/cancel", nil); status != 403 && status != 404 {
		t.Errorf("someone who may not change the event cancelled it: %d %s", status, said)
	}
	if status, _, fields := c.ask(ana, "POST", path+"/move", map[string]any{"start": "2020-01-01T10:00:00Z"}); status != 400 || fields != "start" {
		t.Errorf("a meeting moved into the past: %d", status)
	}
	at := time.Now().UTC().Add(72 * time.Hour).Truncate(time.Hour)
	if status, said, _ := c.ask(ana, "POST", path+"/move", map[string]any{"start": at.Format(time.RFC3339)}); status != 204 {
		t.Fatalf("moving: %d %s", status, said)
	}
	if got := c.text(`SELECT start_at || ' ' || end_at FROM event WHERE id = ?`, event); got != at.Format(time.RFC3339)+" "+at.Add(30*time.Minute).Format(time.RFC3339) {
		t.Errorf("moved to %s", got)
	}
	if status, said, _ := c.ask(ana, "POST", path+"/cancel", nil); status != 204 {
		t.Fatalf("cancelling: %d %s", status, said)
	}
	if n := c.count(`SELECT count(*) FROM record WHERE id = ? AND deleted_at IS NULL`, event); n != 0 {
		t.Error("a cancelled meeting is still an event")
	}
	c.sync()
	said := map[string]bool{}
	for _, m := range f.sent() {
		if strings.Contains(m.Headers["To"], "kim@kim.example") {
			said[strings.SplitN(m.Headers["Subject"], ":", 2)[0]] = strings.Contains(m.Text, "/book/")
		}
	}
	if !said["Moved"] || !said["Cancelled"] {
		t.Errorf("the booker was told %v", said)
	}
	if _, page, _ := c.visit("GET", "/book/manage/"+token, nil, "203.0.113.60"); !strings.Contains(page, "cancelled") {
		t.Error("the booker's page does not say the host cancelled it")
	}
}

func TestASequencesCountOfWhatWentNeverGoesDown(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	c.get(ana, "POST", "/api/connections/practice", map[string]any{})
	tpl := c.get(ana, "POST", "/api/templates", map[string]any{"name": "Hi", "subject": "Hi", "body": "Hi."})
	seq := c.get(ana, "POST", "/api/sequences", map[string]any{"name": "Two", "send_days": "0123456", "from_minute": 0, "to_minute": 1440, "steps": []map[string]any{
		{"kind": "mail", "email_template_id": tpl["id"]}, {"kind": "task", "wait_days": 2, "task_subject": "Call about the show", "task_type": "Call"}}})
	dana := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Diaz", "email": "dana@acme.example"}})
	kim := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Park", "email": "kim@kim.example"}})
	c.get(ana, "POST", fmt.Sprintf("/api/sequences/%.0f/enrol", seq["id"]), map[string]any{"people": []any{dana["id"], kim["id"]}})
	c.sync()
	step := func() map[string]any {
		return c.get(ana, "GET", "/api/sequences", nil)["list"].([]any)[0].(map[string]any)["steps"].([]any)[0].(map[string]any)
	}
	// One went at once through the practice mailbox, to nobody; the other waits its two minutes.
	if s := step(); s["sent"] != float64(1) || s["waiting"] != float64(1) || s["practice"] != float64(1) {
		t.Errorf("the first step says %v sent, %v waiting, %v to nobody", s["sent"], s["waiting"], s["practice"])
	}
	var waiting, gone float64
	for _, p := range c.get(ana, "GET", fmt.Sprintf("/api/sequences/%.0f/people", seq["id"]), nil)["people"].([]any) {
		p := p.(map[string]any)
		if c.count(`SELECT count(*) FROM outbox WHERE state = 'waiting' AND enrolment_id = ?`, p["id"]) == 1 {
			waiting = p["id"].(float64)
		} else {
			gone = p["id"].(float64)
		}
	}
	c.ask(ana, "DELETE", fmt.Sprintf("/api/enrolments/%.0f", gone), nil)
	if s := step(); s["sent"] != float64(1) {
		t.Errorf("stopping someone whose mail went took it off the count: %v sent", s["sent"])
	}
	c.ask(ana, "DELETE", fmt.Sprintf("/api/enrolments/%.0f", waiting), nil)
	if s := step(); s["sent"] != float64(1) || s["waiting"] != float64(0) {
		t.Errorf("after the stop of mail that waited: %v sent, %v waiting", s["sent"], s["waiting"])
	}
	// A task step makes a task of its kind; a kind the task has not is refused.
	if steps := c.get(ana, "GET", "/api/sequences", nil)["list"].([]any)[0].(map[string]any)["steps"].([]any); steps[1].(map[string]any)["task_type"] != "Call" {
		t.Errorf("the call step reads back as %v", steps[1])
	}
	if status, _, fields := c.ask(ana, "PATCH", fmt.Sprintf("/api/sequences/%.0f", seq["id"]), map[string]any{"name": "Two", "steps": []map[string]any{
		{"kind": "task", "task_subject": "Wave", "task_type": "Semaphore"}}}); status != 400 || fields != "steps.0" {
		t.Errorf("a task of no kind the task has: %d %s", status, fields)
	}
	lee := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Lee", "email": "lee@lee.example"}})
	call := c.get(ana, "POST", "/api/sequences", map[string]any{"name": "Call first", "send_days": "0123456", "from_minute": 0, "to_minute": 1440, "steps": []map[string]any{
		{"kind": "task", "task_subject": "Call Lee", "task_type": "Call"}}})
	c.get(ana, "POST", fmt.Sprintf("/api/sequences/%.0f/enrol", call["id"]), map[string]any{"people": []any{lee["id"]}})
	c.sync()
	if got := c.text(`SELECT coalesce(type, '') FROM task WHERE subject = 'Call Lee'`); got != "Call" {
		t.Errorf("the call step made a task of type %q", got)
	}
}

func TestAnyoneLearnsWhatTheCRMIsJoinedTo(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	got := c.get(ben, "GET", "/api/connections", nil)
	kinds := map[string]string{}
	for _, j := range got["joined"].([]any) {
		kinds[j.(map[string]any)["kind"].(string)] = j.(map[string]any)["state"].(string)
	}
	if kinds["slack"] != "off" || kinds["teams"] != "off" || kinds["zoom"] != "off" || fmt.Sprint(got["admins"]) != "[Ana Ortiz]" || got["apps"] != nil {
		t.Errorf("someone who is no Admin reads %v, Admins %v", kinds, got["admins"])
	}
	first := c.get(ben, "POST", "/api/connections/ask", map[string]any{"about": "chat"})["asked_at"]
	if again := c.get(ben, "POST", "/api/connections/ask", map[string]any{"about": "chat"})["asked_at"]; again != first {
		t.Error("asking twice in a day told the Admins twice")
	}
	if n := c.count(`SELECT count(*) FROM notification WHERE kind = 'mail_asked' AND body = 'chat'`); n != 1 {
		t.Errorf("%d Admins were told of the ask about chat", n)
	}
	if c.get(ben, "GET", "/api/connections", nil)["mail_asked_at"] != nil {
		t.Error("asking about chat reads as asking about mail")
	}
	if status, _, fields := c.ask(ben, "POST", "/api/connections/ask", map[string]any{"about": "fax"}); status != 400 || fields != "about" {
		t.Errorf("asking about anything else: %d", status)
	}
}

func TestTheWordsASalespersonBringsFindTheirPlace(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	for typed, want := range map[string]string{"slack": "page joined", "teams": "page joined", "zoom": "page joined", "integrations": "page joined", "connections": "page joined",
		"meetings link": "page booking", "meeting link": "page booking", "deals board": "object opportunity", "workflows": "page sequences", "email tracking": "page connections",
		"open tracking": "page connections", "snippets": "page templates", "unsubscribe": "page sequences"} {
		found := c.get(ben, "GET", "/api/search?q="+url.QueryEscape(typed), nil)["go"].([]any)
		if len(found) == 0 {
			t.Errorf("%q finds nothing", typed)
			continue
		}
		p := found[0].(map[string]any)
		if fmt.Sprint(p["kind"], " ", p["name"]) != want || typed != "connections" && typed != "meeting link" && p["says"] == nil {
			t.Errorf("%q goes to %v, want %s with a line", typed, p, want)
		}
	}
	// An Admin finds Slack where it is set up, and Workflows in Flows.
	for typed, want := range map[string]string{"slack": "setup connections", "workflows": "setup flows", "integrations": "setup connections"} {
		found := c.get(ana, "GET", "/api/search?q="+typed, nil)["go"].([]any)
		var all []string
		for _, p := range found {
			all = append(all, fmt.Sprint(p.(map[string]any)["kind"], " ", p.(map[string]any)["name"]))
		}
		if !strings.Contains(strings.Join(all, ","), want) || strings.Contains(strings.Join(all, ","), "page joined") {
			t.Errorf("an Admin's %q goes to %v", typed, all)
		}
	}
}
