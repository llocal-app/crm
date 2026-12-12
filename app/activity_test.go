package app

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"llocal.app/kit/identity"
)

// send is a request with a body of bytes as someone, answered whole.
func (c *crm) upload(who signed, method, path string, body []byte) *httptest.ResponseRecorder {
	c.t.Helper()
	r := httptest.NewRequest(method, path, bytes.NewReader(body))
	r.Header.Set(identity.Header, identity.Sign("k", c.key, identity.Claims{Subject: who.ID, Audience: "crm.example.llocal.app",
		Expires: time.Now().Add(time.Minute).Unix(), Name: who.Name, Email: who.Email, Groups: who.Groups, Owner: who.Owner, Roles: who.Roles}))
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	return w
}

// What the record page, Home and the calendar ask, through the API: the composer's note and
// call with its task, the timeline, tasks done, the bell, tags, a 20 MB zip attached and
// downloaded, an HTML file never rendered, and a person erased.
func TestActivitiesThroughTheAPI(t *testing.T) {
	c := start(t)
	c.roster(ana, rep)
	var bo float64
	c.DB.QueryRow(`SELECT id FROM _user WHERE llocal_id = ?`, rep.ID).Scan(&bo)
	acme := c.get(rep, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme"}})
	dana := c.get(rep, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"first_name": "Dana", "last_name": "Reyes", "email": "dana@acme.example", "account_id": acme["id"]}})
	deal := c.get(rep, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Seats", "close_date": "2027-01-31", "account_id": acme["id"], "next_step": "Call Dana"}})
	on := func(record map[string]any, object, rest string) string {
		return fmt.Sprintf("/api/records/%s/%.0f%s", object, record["id"], rest)
	}

	c.get(ana, "POST", on(deal, "opportunity", "/follow"), nil)
	logged := c.get(rep, "POST", on(deal, "opportunity", "/activities"), map[string]any{"kind": "call", "who": []any{dana["id"]}, "outcome": "Reached",
		"duration_seconds": 300, "body": "Wants a quote", "task": map[string]any{"subject": "Send the quote", "due_date": "2099-01-01"}})
	if logged["id"] == nil || logged["task_id"] == nil {
		t.Fatalf("a logged call: %v", logged)
	}
	if status, said, fields := c.ask(rep, "POST", on(deal, "opportunity", "/activities"), map[string]any{"kind": "note", "body": " "}); status != 400 || fields != "body" {
		t.Errorf("an empty note: %d %s %s", status, said, fields)
	}
	line := c.get(ana, "GET", on(acme, "account", "/timeline"), nil)
	if past := line["past"].([]any); len(past) != 1 || past[0].(map[string]any)["outcome"] != "Reached" || len(line["next"].([]any)) != 1 {
		t.Errorf("the account's timeline: %v", line)
	}
	task := c.get(rep, "POST", "/api/tasks", map[string]any{"subject": "Call Dana", "what_id": deal["id"], "due_date": "2026-12-01"})
	if done := c.get(rep, "POST", fmt.Sprintf("/api/tasks/%.0f/complete", task["id"]), nil); done["status"] != "Completed" {
		t.Errorf("a completed task: %v", done)
	}
	if got := c.get(rep, "GET", on(deal, "opportunity", "?fields=next_step"), nil); got["next_step"] != "Send the quote" {
		t.Errorf("the deal's next step: %v", got["next_step"])
	}
	if done := c.get(rep, "GET", "/api/tasks?view=done", nil)["records"].([]any); len(done) != 1 {
		t.Errorf("Bo's done tasks: %v", done)
	}
	if status, _, _ := c.ask(rep, "GET", "/api/tasks?view=someday", nil); status != 400 {
		t.Errorf("a view that is none: %d", status)
	}
	if got := c.get(rep, "GET", "/api/calendar?view=month&date=2026-12-05", nil); got["records"] == nil {
		t.Errorf("a month: %v", got)
	}
	bell := c.get(ana, "GET", "/api/notifications", nil)
	if bell["unread"] != float64(1) || c.get(ana, "GET", "/api/notifications/count", nil)["unread"] != float64(1) {
		t.Errorf("Ana's bell: %v", bell)
	}
	if status, _, _ := c.ask(ana, "POST", "/api/notifications/read", nil); status != 204 || c.get(ana, "GET", "/api/notifications/count", nil)["unread"] != float64(0) {
		t.Errorf("read all: %d", status)
	}
	if followers := c.get(rep, "GET", on(deal, "opportunity", "/followers"), nil)["list"].([]any); len(followers) != 1 {
		t.Errorf("the deal's followers: %v", followers)
	}

	// Tags, and a list filtered by one.
	c.get(rep, "POST", on(acme, "account", "/tags"), map[string]any{"name": "Key account"})
	if tagged := c.get(rep, "GET", "/api/records/account?tag=key+account", nil)["records"].([]any); len(tagged) != 1 {
		t.Errorf("accounts tagged: %v", tagged)
	}
	if names := c.get(rep, "GET", "/api/tags?q=ke", nil)["list"].([]any); len(names) != 1 {
		t.Errorf("tag names: %v", names)
	}
	if left := c.get(rep, "DELETE", on(acme, "account", "/tags/Key%20account"), nil)["list"].([]any); len(left) != 0 {
		t.Errorf("after the tag came off: %v", left)
	}

	// A 20 MB zip attaches and downloads; an HTML file, named as an image, is never rendered.
	zip := append([]byte("PK\x03\x04"), bytes.Repeat([]byte{7, 0, 1}, 20<<20/3)...)
	w := c.upload(rep, "POST", on(deal, "opportunity", "/files?name=quote.zip"), zip)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"media_type":"application/zip"`) {
		t.Fatalf("a 20 MB zip: %d %.300s", w.Code, w.Body)
	}
	var zipID float64
	fmt.Sscanf(w.Body.String()[strings.Index(w.Body.String(), `"id":`)+5:], "%f", &zipID)
	got := c.upload(ana, "GET", fmt.Sprintf("/api/files/%.0f", zipID), nil)
	if got.Code != 200 || !bytes.Equal(got.Body.Bytes(), zip) || got.Header().Get("Content-Type") != "application/octet-stream" ||
		got.Header().Get("Content-Disposition") != `attachment; filename=quote.zip` {
		t.Errorf("the zip downloaded: %d, %d bytes, %v", got.Code, got.Body.Len(), got.Header())
	}
	page := c.upload(rep, "POST", on(acme, "account", "/files?name=cat.png"), []byte("<!doctype html><html><script>fetch('/api/records/account')</script></html>"))
	var pageID float64
	fmt.Sscanf(page.Body.String()[strings.Index(page.Body.String(), `"id":`)+5:], "%f", &pageID)
	html := c.upload(ana, "GET", fmt.Sprintf("/api/files/%.0f", pageID), nil)
	if h := html.Header(); html.Code != 200 || h.Get("Content-Type") != "application/octet-stream" || !strings.HasPrefix(h.Get("Content-Disposition"), "attachment") ||
		h.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("an HTML file, as it is served: %d %v", html.Code, h)
	}
	if files := c.get(ana, "GET", on(acme, "account", "/files"), nil)["list"].([]any); len(files) != 1 || files[0].(map[string]any)["media_type"] != "text/html" {
		t.Errorf("Acme's files: %v", files)
	}
	if storage := c.get(ana, "GET", "/api/setup/storage", nil); storage["files"] != float64(2) {
		t.Errorf("storage: %v", storage)
	}

	// Erase: an Admin's, for a lead or a contact.
	if status, _, _ := c.ask(rep, "POST", on(dana, "contact", "/erase"), nil); status != 403 {
		t.Errorf("Bo erasing: %d", status)
	}
	if status, _, _ := c.ask(ana, "POST", on(acme, "account", "/erase"), nil); status != 400 {
		t.Errorf("erasing an account: %d", status)
	}
	// Before it, the Admin is shown who, and what goes and what stays, counted.
	before := c.get(ana, "GET", on(dana, "contact", "/erase"), nil)
	if !strings.Contains(fmt.Sprint(before["confirm"]), "What colleagues wrote on other records stays") || before["person"].(map[string]any)["name"] == nil {
		t.Errorf("what an Admin confirms before an erase: %v", before)
	}
	if goes, stays := before["goes"].(map[string]any), before["stays"].(map[string]any); goes["records"] != float64(1) || stays["cases"] != float64(0) || goes["messages"] == nil {
		t.Errorf("what an erase would take and leave: %v, %v", goes, stays)
	}
	// The messages that go, by kind, add up to them all: mail, calls and meetings named apart.
	var kinds float64
	for _, n := range before["kinds"].(map[string]any) {
		kinds += n.(float64)
	}
	if kinds != before["goes"].(map[string]any)["messages"] {
		t.Errorf("the messages that go, by kind: %v of %v", before["kinds"], before["goes"])
	}
	if status, _, _ := c.ask(rep, "GET", on(dana, "contact", "/erase"), nil); status != 403 {
		t.Errorf("Bo reading what an erase would do: %d", status)
	}
	if done := c.get(ana, "POST", on(dana, "contact", "/erase"), nil); done["done"] != true {
		t.Errorf("an erase: %v", done)
	}
	if status, _, _ := c.ask(ana, "GET", on(dana, "contact", ""), nil); status != 404 {
		t.Errorf("Dana after the erase: %d", status)
	}
	if past := c.get(ana, "GET", on(acme, "account", "/timeline"), nil)["past"].([]any); len(past) != 1 || past[0].(map[string]any)["kind"] != "task" {
		t.Errorf("the call with Dana is still on Acme: %v", past)
	}
}

// log_activity, add_task, complete_task and timeline are the routes the screens use, and
// timeline writes nothing.
func TestTheActivityTools(t *testing.T) {
	c := start(t)
	c.roster(ana)
	told := func(tool string, arguments map[string]any) string {
		t.Helper()
		text, failed := c.call(ana, tool, arguments)
		if failed {
			t.Fatalf("%s failed: %s", tool, text)
		}
		return text
	}
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme"}})
	id := int64(acme["id"].(float64))
	told("log_activity", map[string]any{"object": "account", "id": id, "kind": "note", "body": "Renewal is in March"})
	task := told("add_task", map[string]any{"subject": "Call about the renewal", "what_id": id, "due_date": "2027-02-01", "recurrence": "monthly"})
	var made struct{ ID int64 }
	fmt.Sscanf(task[strings.Index(task, `"id":`)+5:], "%d", &made.ID)
	if done := told("complete_task", map[string]any{"id": made.ID}); !strings.Contains(done, `"status":"Completed"`) {
		t.Errorf("complete_task: %s", done)
	}
	c.call(ana, "timeline", map[string]any{"object": "account", "id": id})
	if c.writes(func() {
		if line := told("timeline", map[string]any{"object": "account", "id": id, "kind": []string{"note", "task"}}); !strings.Contains(line, "Renewal is in March") ||
			!strings.Contains(line, `"due_date":"2027-03-01"`) {
			t.Errorf("timeline: %s", line)
		}
	}) {
		t.Error("timeline wrote to the file")
	}
	if text, failed := c.call(ana, "log_activity", map[string]any{"object": "account", "id": id, "kind": "email", "body": "x"}); !failed || !strings.Contains(text, "own channels") {
		t.Errorf("an email through log_activity: %s", text)
	}
}

// A new item reaches the open screens of those who may read it, and nobody else's.
func TestANewItemIsHeardOnlyByItsReaders(t *testing.T) {
	c := start(t)
	c.roster(ana, rep, cy)
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme"}})
	deal := c.get(rep, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Bo's", "close_date": "2027-01-31", "account_id": acme["id"]}})
	stream := func(who signed) (func(string) bool, func()) {
		r := httptest.NewRequest("GET", "/api/events", nil)
		r.Header.Set("Accept", "text/event-stream")
		r.Header.Set(identity.Header, identity.Sign("k", c.key, identity.Claims{Subject: who.ID, Audience: "crm.example.llocal.app",
			Expires: time.Now().Add(time.Minute).Unix(), Name: who.Name, Email: who.Email, Groups: who.Groups, Roles: who.Roles, Owner: who.Owner}))
		ctx, stop := context.WithCancel(r.Context())
		page := &streamPage{header: http.Header{}, heard: make(chan string, 64)}
		go c.ServeHTTP(page, r.WithContext(ctx))
		<-page.heard
		return func(what string) bool {
			for {
				select {
				case line := <-page.heard:
					if strings.Contains(line, what) {
						return true
					}
				case <-time.After(300 * time.Millisecond):
					return false
				}
			}
		}, stop
	}
	anaHears, stopAna := stream(ana)
	defer stopAna()
	cyHears, stopCy := stream(cy)
	defer stopCy()
	note := c.get(rep, "POST", fmt.Sprintf("/api/records/opportunity/%.0f/activities", deal["id"]), map[string]any{"kind": "note", "body": "Only for the deal's readers", "mentions": []any{1}})
	item := fmt.Sprintf("activity %.0f", note["id"])
	if !anaHears(item) {
		t.Error("Ana, who reads the deal, is not told of its note")
	}
	if cyHears(item) || cyHears("notification") {
		t.Error("Cy, who may not read the deal, is told of its note")
	}
	c.get(rep, "POST", fmt.Sprintf("/api/records/account/%.0f/activities", acme["id"]), map[string]any{"kind": "note", "body": "For everyone"})
	if !cyHears("activity ") {
		t.Error("Cy is not told of a note on an account he reads")
	}
}

// What is written on a case's timeline is for colleagues: only a reply, sent as mail, is the customer's.
func TestANoteOnACaseIsInternal(t *testing.T) {
	c := start(t)
	c.roster(ana)
	kase := c.get(ana, "POST", "/api/records/case", map[string]any{"values": map[string]any{"subject": "Oven shows E-34"}})
	on := fmt.Sprintf("/api/records/case/%.0f", kase["id"])
	c.get(ana, "POST", on+"/activities", map[string]any{"kind": "note", "body": "Same fault as in March"})
	c.get(ana, "POST", on+"/activities", map[string]any{"kind": "call", "body": "Talked it through"})
	for _, item := range c.get(ana, "GET", on+"/timeline", nil)["past"].([]any) {
		if one := item.(map[string]any); one["is_public"] != false {
			t.Errorf("a %s on a case is public: %v", one["kind"], one)
		}
	}
}

// A note deleted takes back what it told: the bell no longer says someone was mentioned in words
// that are gone, nor counts them unread, and a note still standing keeps its notice.
func TestADeletedNoteTakesBackItsMentions(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	deal := c.get(ben, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Gonemark", "close_date": "2099-01-31"}})
	on := fmt.Sprintf("/api/records/opportunity/%.0f/activities", deal["id"])
	gone := c.get(ben, "POST", on, map[string]any{"kind": "note", "body": "Can you check the date?", "mentions": []any{c.number(ana)}})
	c.get(ben, "POST", on, map[string]any{"kind": "note", "body": "And the warranty?", "mentions": []any{c.number(ana)}})
	mentions := func() int {
		n := 0
		for _, x := range c.get(ana, "GET", "/api/notifications", nil)["notifications"].([]any) {
			if x.(map[string]any)["kind"] == "mentioned" && x.(map[string]any)["record_id"] == deal["id"] {
				n++
			}
		}
		return n
	}
	if mentions() != 2 {
		t.Fatalf("two notes that mention Ana: %d notices", mentions())
	}
	if status, said, _ := c.ask(ben, "DELETE", fmt.Sprintf("/api/activities/%.0f", gone["id"]), nil); status != 204 {
		t.Fatalf("the note deleted: %d %s", status, said)
	}
	if mentions() != 1 || c.get(ana, "GET", "/api/notifications/count", nil)["unread"].(float64) != 1 {
		t.Errorf("after the note was deleted: %d notices, %v unread", mentions(), c.get(ana, "GET", "/api/notifications/count", nil)["unread"])
	}
}
