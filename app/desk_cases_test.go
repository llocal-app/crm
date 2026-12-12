package app

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/llocal-app/crm/engine"
)

// A case is New only while nobody has it and nobody has answered: answered, taken, given to
// someone or made by its owner, it is Open, and letting it go does not make it New again.
func TestACaseIsNewUntilAnsweredOrOwned(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	c.ask(ana, "PATCH", fmt.Sprintf("/api/setup/access/teams/%d", c.team("Support")), map[string]any{"objects": []string{"case"}})
	made := func(subject string) float64 {
		return c.get(sue, "POST", "/api/records/case", map[string]any{"values": map[string]any{"subject": subject, "owner_id": nil, "owner_team_id": c.team("Support")}})["id"].(float64)
	}
	status := func(id float64) any {
		return c.get(sue, "GET", fmt.Sprintf("/api/records/case/%.0f", id), nil)["stage_id.name"]
	}
	replied, taken, handed, noted, given := made("Mixer bowl won't lock"), made("Griddle has a cold spot"), made("Range knob broken"), made("Freezer alarm at night"), made("Coffee brewer drips slowly")
	if status(replied) != "New" {
		t.Fatalf("a case just made is %v", status(replied))
	}
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/reply", replied), map[string]any{"body": "Unplug it for a minute, then lock the bowl before switching on."})
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/submit", taken), map[string]any{"values": map[string]any{"owner_id": c.number(sue)}})
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/submit", handed), map[string]any{"values": map[string]any{"owner_id": c.number(ana)}})
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/note", noted), map[string]any{"body": "Same unit as last winter."})
	// Given from the list, as the queue's owner menu and its dark bar do.
	c.get(sue, "PATCH", fmt.Sprintf("/api/records/case/%.0f", given), map[string]any{"values": map[string]any{"owner_id": c.number(ana)}})
	own := c.get(sue, "POST", "/api/records/case", map[string]any{"values": map[string]any{"subject": "Slicer blade guard cracked", "origin": "Phone"}})["id"].(float64)
	for id, want := range map[float64]string{replied: "Open", taken: "Open", handed: "Open", noted: "New", given: "Open", own: "Open"} {
		if got := status(id); got != want {
			t.Errorf("case %.0f is %v, not %s", id, got, want)
		}
	}
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/submit", taken), map[string]any{"values": map[string]any{"owner_id": nil, "owner_team_id": c.team("Support")}})
	if got := status(taken); got != "Open" {
		t.Errorf("a case let go back to its team is %v", got)
	}
	// What a case was moved through says so: New, then Open, by whoever gave it.
	if n := c.count(`SELECT count(*) FROM field_history h JOIN _field f ON f.id = h.field_id WHERE h.record_id = ? AND f.name = 'stage_id'`, int64(given)); n != 1 {
		t.Errorf("a case given to someone has %d changes of status in its history, not one", n)
	}
	pending := made("Proofer door won't latch")
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/reply", pending), map[string]any{"body": "Which model is it?", "status": "pending"})
	if got := status(pending); got != "Pending" {
		t.Errorf("a first reply submitted as Pending left the case %v", got)
	}
}

// The queue's order is the clock: late first, then soonest to run out, then the cases whose
// clocks are stopped, those waiting longest first, each with what its clock has left.
func TestTheQueueIsInTheClocksOrder(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	rule := c.get(ana, "POST", "/api/setup/sla", map[string]any{"name": "Every case", "first_reply_minutes": 60, "resolution_minutes": 240, "warning_minutes": 15, "is_active": true})["id"]
	now := time.Now().UTC()
	at := func(ago time.Duration, subject string, status string) float64 {
		c.e.Now = func() time.Time { return now.Add(-ago) }
		id := c.get(sue, "POST", "/api/records/case", map[string]any{"values": map[string]any{"subject": subject, "owner_id": c.number(sue)}})["id"].(float64)
		if status != "" {
			c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/reply", id), map[string]any{"body": "Could you send a photo of the plate inside the door?", "status": status})
		}
		return id
	}
	waitedLong := at(5*time.Hour, "Salamander heats slowly", "pending")
	soon := at(10*time.Minute, "Coffee brewer drips slowly", "")
	late := at(3*time.Hour, "Wrong model delivered", "")
	waited := at(2*time.Hour, "Booking a service visit", "on_hold")
	c.e.Now = time.Now
	page := c.get(sue, "GET", "/api/cases?view=mine", nil)["records"].([]any)
	var order []float64
	for _, r := range page {
		order = append(order, r.(map[string]any)["id"].(float64))
	}
	if fmt.Sprint(order) != fmt.Sprint([]float64{late, soon, waitedLong, waited}) {
		t.Errorf("the queue's order: %v, not late %.0f, soon %.0f, then waiting longest %.0f, %.0f", order, late, soon, waitedLong, waited)
	}
	for _, r := range page {
		row := r.(map[string]any)
		if row["id"] == waited && row["clock_left"] == nil {
			t.Errorf("a case waiting on its customer has no clock: %v", row)
		}
		// A running clock empties against its own promise, not the case's age.
		if row["id"] == soon && row["clock_minutes"] != float64(60) {
			t.Errorf("a case's first reply, promised in an hour, is drawn against %v", row["clock_minutes"])
		}
		if row["clock_in_hours"] != false {
			t.Errorf("a promise that counts every hour says it counts open hours only: %v", row)
		}
	}
	// A promise that counts open hours says so on every row, running or stopped: what is left is in those hours.
	var week []map[string]int
	for day := 0; day <= 6; day++ {
		week = append(week, map[string]int{"weekday": day, "from_minute": 0, "to_minute": 24 * 60})
	}
	c.get(ana, "PUT", "/api/setup/company", map[string]any{"name": "Northwind", "currency": "USD", "time_zone": "UTC", "hours": week})
	c.get(ana, "PATCH", fmt.Sprintf("/api/setup/sla/%v", rule), map[string]any{"name": "Every case", "first_reply_minutes": 60, "resolution_minutes": 240, "warning_minutes": 15, "is_active": true, "business_hours": true})
	for _, r := range c.get(sue, "GET", "/api/cases?view=mine", nil)["records"].([]any) {
		if row := r.(map[string]any); row["clock_in_hours"] != true {
			t.Errorf("a promise that counts open hours only doesn't say so: %v", row)
		}
	}
}

// What a customer is told matches what will happen: with only a test address standing in for
// a mailbox, a case from the form is answered on its page, and the page they land on gives
// them its link there and then; a case that came in through the test address is answered
// through it. No link a reply keeps names the CRM's own address.
func TestNoMailIsPromisedThatWontCome(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	c.get(ana, "POST", "/api/setup/mailboxes", map[string]any{"address": "support@northwind.example", "team_id": c.team("Support")})
	c.get(ana, "POST", "/api/setup/forms", map[string]any{"name": "Contact us", "object": "case", "thanks_text": "Thanks, we have it.",
		"fields": []map[string]any{{"field": "supplied_name"}, {"field": "supplied_email", "required": true}, {"field": "subject"}}})
	_, page, _ := c.visit("POST", "/forms/contact-us", url.Values{"supplied_name": {"June Park"}, "supplied_email": {"june@parkdeli.example"}, "subject": {"Slicer guard cracked"}}, "198.51.100.30")
	if !strings.Contains(page, `href="/help/requests/`) || strings.Contains(page, "write back") || strings.Contains(page, "by mail") {
		t.Errorf("the form's page, with no mailbox for it: %s", page)
	}
	form := c.caseOf("Slicer guard cracked")
	links := c.get(ana, "GET", fmt.Sprintf("/api/cases/%.0f/customer-links", form["id"]), nil)
	if links["mail"] != nil {
		t.Errorf("a form's case would be mailed through the test address: %v", links)
	}
	if got := c.get(ana, "POST", fmt.Sprintf("/api/cases/%.0f/reply", form["id"]), map[string]any{"body": "We'll send a new guard."})["submitted"].(map[string]any); got["mail"] != "none" {
		t.Errorf("a reply to the form's case: %v", got)
	}

	c.e.StandIn.Deliver("support@northwind.example", engine.Message{ID: "<fan@acme.example>", From: "dana@acme.example", Name: "Dana Reyes", Subject: "Hood fan is loud", Text: "It rattles at high speed."})
	c.work()
	mailed := c.caseOf("Hood fan is loud")
	art := c.get(ana, "POST", "/api/records/article", map[string]any{"values": map[string]any{"title": "Quiet a hood fan", "visibility": "public", "body": "<p>Tighten the four mounting bolts.</p>"}})
	c.get(ana, "POST", fmt.Sprintf("/api/articles/%.0f/publish", art["id"]), nil)
	put := c.get(ana, "GET", fmt.Sprintf("/api/articles/%.0f/insert", art["id"]), nil)
	got := c.get(ana, "POST", fmt.Sprintf("/api/cases/%.0f/reply", mailed["id"]), map[string]any{"body": "Try this first:\n\n" + put["title"].(string) + ": " + put["url"].(string)})["submitted"].(map[string]any)
	if got["mail"] != "waiting" {
		t.Errorf("a reply to a case that came in through the test address: %v", got)
	}
	c.work()
	sent := c.e.StandIn.Sent("support@northwind.example")
	if len(sent) == 0 || !strings.Contains(sent[len(sent)-1].Text, "https://crm.example.llocal.app/help/articles/quiet-a-hood-fan") {
		t.Errorf("the mail carries the article's whole address: %v", sent)
	}
	if n := c.count(`SELECT count(*) FROM item WHERE body LIKE '%://%'`); n != 0 {
		t.Errorf("%d messages keep an address of the CRM's own", n)
	}
	_, request, _ := c.visit("GET", linkOf(t, sent[len(sent)-1]), nil, "198.51.100.31")
	if !strings.Contains(request, `<a href="/help/articles/quiet-a-hood-fan">Quiet a hood fan</a>`) || !strings.Contains(request, "We&#39;re on it") {
		t.Errorf("the customer's page: %s", request)
	}
}

// A reply that did not reach the customer goes out again, to the address the case has now.
func TestAReplyThatDidNotArriveIsSentAgain(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	c.mailbox("support@northwind.example", "Support")
	c.e.StandIn.Deliver("support@northwind.example", engine.Message{ID: "<oven@acme.example>", From: "dana@acme.example", Name: "Dana Reyes", Subject: "Oven door won't close", Text: "The hinge is bent."})
	c.work()
	kase := c.caseOf("Oven door won't close")
	item := c.get(ana, "POST", fmt.Sprintf("/api/cases/%.0f/reply", kase["id"]), map[string]any{"body": "A new hinge ships today."})["submitted"].(map[string]any)["item_id"].(float64)
	if status, _, _ := c.ask(ana, "POST", fmt.Sprintf("/api/cases/%.0f/replies/%.0f/resend", kase["id"], item), nil); status != 409 {
		t.Errorf("a reply on its way was sent again: %d", status)
	}
	c.DB.Exec(`UPDATE item SET delivery = 'bounced' WHERE id = ?`, item)
	before := len(c.e.StandIn.Sent("support@northwind.example"))
	if status, said, _ := c.ask(ana, "POST", fmt.Sprintf("/api/cases/%.0f/replies/%.0f/resend", kase["id"], item), nil); status != 204 {
		t.Fatalf("sending a reply that came back again: %d %s", status, said)
	}
	c.work()
	if n := len(c.e.StandIn.Sent("support@northwind.example")); n != before+1 {
		t.Errorf("the reply that came back was sent %d more times", n-before)
	}
	if n := c.count(`SELECT count(*) FROM item WHERE id = ? AND delivery = 'sent'`, item); n != 1 {
		t.Error("the reply sent again does not say it was mailed")
	}
}

// A customer's case form takes a file, kept on their first message as mail's are: named for
// itself whatever path it came with, typed by its bytes. The line under Send says how they will
// hear back, and with only a practice mailbox it never promises mail.
func TestTheCaseFormTakesAFile(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	c.get(ana, "POST", "/api/setup/mailboxes", map[string]any{"address": "support@northwind.example", "team_id": c.team("Support")})
	c.get(ana, "POST", "/api/setup/forms", map[string]any{"name": "Contact us", "object": "case", "thanks_text": "Thanks, we have it.",
		"fields": []map[string]any{{"field": "supplied_name"}, {"field": "supplied_email", "required": true}, {"field": "subject"}, {"field": "description"}}})
	_, page, _ := c.visit("GET", "/forms/contact-us", nil, "198.51.100.40")
	if !strings.Contains(page, `enctype="multipart/form-data"`) || !strings.Contains(page, `type="file" name="file"`) || !strings.Contains(page, "We'll answer on your request's page.") || strings.Contains(page, "by mail") {
		t.Errorf("the case form, with only a practice mailbox: %s", page)
	}
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	for k, v := range map[string]string{"supplied_name": "June Park", "supplied_email": "june@parkdeli.example", "subject": "Proofer door bent", "description": "The door no longer closes."} {
		m.WriteField(k, v)
	}
	part, _ := m.CreateFormFile("file", `..\..\door<script>.png`)
	part.Write(append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 64)...))
	m.Close()
	r := httptest.NewRequest("POST", "/forms/contact-us", &body)
	r.Header.Set("Content-Type", m.FormDataContentType())
	r.Header.Set("X-Real-IP", "198.51.100.40")
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Thanks, we have it.") {
		t.Fatalf("sending the form with a file: %d %s", w.Code, w.Body.String())
	}
	said := c.get(ana, "GET", fmt.Sprintf("/api/cases/%.0f/conversation", c.caseOf("Proofer door bent")["id"]), nil)["items"].([]any)
	first := said[0].(map[string]any)
	files, _ := first["files"].([]any)
	if len(files) != 1 || files[0].(map[string]any)["name"] != "door<script>.png" || files[0].(map[string]any)["media_type"] != "image/png" || !strings.Contains(first["body"].(string), "no longer closes") {
		t.Errorf("the customer's first message and its file: %v", first)
	}

	c.mailbox("help@northwind.example", "Support")
	if _, page, _ := c.visit("GET", "/forms/contact-us", nil, "198.51.100.41"); !strings.Contains(page, "We'll answer by mail and on your request's page.") {
		t.Errorf("the case form, with a real mailbox: %s", page)
	}
}

// A merge loses nothing of the case that goes: every message, note and reply with its files
// is in the conversation of the one that stays, which also answers its ratings; the files on
// the case itself and what its customer said when it was made stay on it, where it is linked.
func TestAMergeLosesNothing(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	c.mailbox("support@northwind.example", "Support")
	c.e.StandIn.Deliver("support@northwind.example", engine.Message{ID: "<m1@mail.acme.example>", From: "dana@acme.example", Name: "Dana Reyes",
		To: []string{"support@northwind.example"}, Subject: "Walk-in cooler alarm", Text: "The alarm sounds every few minutes.",
		Files: []engine.Attachment{engine.Carried("alarm.png", append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte("x"), 2000)...))}})
	c.work()
	goes := c.caseOf("Walk-in cooler alarm")
	at := func(id any, rest string) string { return fmt.Sprintf("/api/cases/%.0f%s", id, rest) }
	c.get(sue, "POST", at(goes["id"], "/reply"), map[string]any{"body": "Is the door gasket torn?"})
	c.get(sue, "POST", at(goes["id"], "/note"), map[string]any{"body": "Same unit as last winter."})
	if w := c.upload(sue, "POST", fmt.Sprintf("/api/records/case/%.0f/files?name=wiring.pdf", goes["id"]), []byte("%PDF-1.4 wiring")); w.Code != 201 && w.Code != 200 {
		t.Fatalf("a file on the case: %d %s", w.Code, w.Body.String())
	}
	c.get(sue, "POST", at(goes["id"], "/solve"), map[string]any{"body": "The new gasket is on its way."})
	c.work()
	var rate string
	for _, m := range c.e.StandIn.Sent("support@northwind.example") {
		if strings.HasPrefix(m.Subject, "How did we do?") {
			rate = linkOf(t, m)
		}
	}
	if status, _, _ := c.visit("POST", rate, url.Values{"score": {"bad"}, "remark": {"It took a week."}}, "203.0.113.9"); status != 303 {
		t.Fatalf("Dana's rating: %d", status)
	}
	stays := c.get(sue, "POST", "/api/records/case", map[string]any{"values": map[string]any{"subject": "Cooler alarm again", "contact_id": goes["contact_id"], "origin": "Phone", "description": "It is sounding again tonight."}})
	c.get(sue, "POST", at(stays["id"], "/reply"), map[string]any{"body": "A technician comes at nine."})

	files := func(said []map[string]any) (n int) {
		for _, s := range said {
			n += len(s["files"].([]any))
		}
		return n
	}
	before, own := c.conversation(sue, goes["id"]), c.conversation(sue, stays["id"])
	c.get(sue, "POST", at(goes["id"], "/merge"), map[string]any{"into": stays["id"]})
	after := c.conversation(sue, stays["id"])
	if len(after) != len(before)+len(own)+2 {
		t.Errorf("the conversation that stays has %d items, not its own %d, the other's %d and a line on each about the merge", len(after), len(own), len(before))
	}
	from := map[string]int{}
	for _, s := range after {
		if s["case_id"] == goes["id"] {
			from[s["kind"].(string)]++
		}
	}
	// The mail, the reply, the solving reply and the flow's answer if any; the note and the line about the merge.
	for kind, n := range map[string]int{"customer": 1, "note": 2} {
		if from[kind] != n {
			t.Errorf("%d of the other case's %s items moved, not %d: %v", from[kind], kind, n, from)
		}
	}
	if from["reply"] < 2 {
		t.Errorf("the other case's replies did not move: %v", from)
	}
	if files(after) != files(before)+files(own) || files(before) != 1 {
		t.Errorf("files in the conversation: %d after, %d and %d before", files(after), files(before), files(own))
	}
	if got := c.get(sue, "GET", at(stays["id"], "/ratings"), nil)["list"].([]any); len(got) != 1 || got[0].(map[string]any)["remark"] != "It took a week." {
		t.Errorf("the ratings of the case that stays: %v", got)
	}
	// The case that went was folded in, not solved again: the solved view has the one that was rated, not the fold.
	for _, r := range c.get(sue, "GET", "/api/cases?view=solved", nil)["records"].([]any) {
		if r.(map[string]any)["id"] == goes["id"] {
			t.Errorf("a case merged into another is listed as solved: %v", r)
		}
	}
	gone := c.get(sue, "GET", fmt.Sprintf("/api/records/case/%.0f?fields=merged_into_id,description,stage_id", goes["id"]), nil)
	if gone["merged_into_id"] != stays["id"] || gone["stage_id.name"] != "Closed" {
		t.Errorf("the case that went: %v", gone)
	}
	if kept := c.get(sue, "GET", fmt.Sprintf("/api/records/case/%.0f/files", goes["id"]), nil); !strings.Contains(fmt.Sprint(kept), "wiring.pdf") {
		t.Errorf("the file on the case that went: %v", kept)
	}
}

// The queue says the last thing a case's customer and we said to each other, in a line: the
// customer's own words without what their mail quotes, ours with who wrote them, never a note,
// and never the path of an article. A case taken by phone says what was written down as it
// was made, unless that field is hidden from the reader.
func TestTheQueueSaysTheLastWords(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	c.mailbox("support@northwind.example", "Support")
	said := func(who signed, view string) map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, r := range c.get(who, "GET", "/api/cases?view="+view, nil)["records"].([]any) {
			out[r.(map[string]any)["subject"].(string)] = r.(map[string]any)
		}
		return out
	}
	c.e.StandIn.Deliver("support@northwind.example", engine.Message{ID: "<fan@acme.example>", From: "dana@acme.example", Name: "Dana Reyes", Subject: "Hood fan is loud",
		Text: "It rattles at high speed.\n\nIt is fine on low.\n\nOn Monday Sue wrote:\n> Is it the fan over the fryers?"})
	c.work()
	fan := c.caseOf("Hood fan is loud")
	if got := said(sue, "unassigned")["Hood fan is loud"]; got["said"] != "It rattles at high speed. It is fine on low." || got["said_by"] != nil || got["said_at"] == nil {
		t.Errorf("a case just mailed in says %v by %v at %v", got["said"], got["said_by"], got["said_at"])
	}
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/reply", fan["id"]), map[string]any{"body": "Try this first:\n\nQuiet a hood fan: /help/articles/quiet-a-hood-fan", "values": map[string]any{"owner_id": c.number(sue)}})
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/note", fan["id"]), map[string]any{"body": "The belt was changed in March."})
	if got := said(sue, "mine")["Hood fan is loud"]; got["said"] != "Try this first: Quiet a hood fan" || got["said_by"] != "Sue Kim" {
		t.Errorf("once we answered, and noted something after, it says %q by %v", got["said"], got["said_by"])
	}
	c.get(sue, "POST", "/api/records/case", map[string]any{"values": map[string]any{"subject": "Range knob broken", "description": "A burner knob snapped off.", "origin": "Phone"}})
	if got := said(sue, "mine")["Range knob broken"]; got["said"] != "A burner knob snapped off." || got["said_by"] != nil {
		t.Errorf("a case taken by phone says %v by %v", got["said"], got["said_by"])
	}
	// The view's place is asked for by id alone, and says nothing.
	if got := c.get(sue, "GET", "/api/cases?view=mine&fields=subject", nil)["records"].([]any)[0].(map[string]any); got["said"] != nil {
		t.Errorf("a queue asked for one field says %v", got["said"])
	}
	if status, told, _ := c.ask(ana, "PATCH", "/api/setup/access/fields/case/description", map[string]any{"roles": map[string]string{"support": "hidden"}}); status != 204 {
		t.Fatalf("hiding a case's description: %d %s", status, told)
	}
	got := said(sue, "mine")
	if got["Range knob broken"]["said"] != nil {
		t.Errorf("what a customer said on the phone is hidden from Support, and the queue says %q", got["Range knob broken"]["said"])
	}
	if got["Hood fan is loud"]["said"] != "Try this first: Quiet a hood fan" {
		t.Errorf("with the description hidden, a case's own conversation says %v", got["Hood fan is loud"]["said"])
	}
}

// An article edited since it was published says so by its words against what readers see,
// never by when each was written: with the clock stopped, where every moment is one second,
// an edit after publishing is still an edit, and words put back as they were are no change.
func TestAnArticleEditedSinceIsToldByItsWords(t *testing.T) {
	c := start(t)
	c.roster(ana)
	at := time.Now()
	c.e.Now = func() time.Time { return at }
	made := c.get(ana, "POST", "/api/records/article", map[string]any{"values": map[string]any{"title": "Descale a steamer", "visibility": "public", "body": "<p>Run the descaling cycle every month.</p>"}})
	on := fmt.Sprintf("/api/records/article/%.0f", made["id"])
	edited := func() any {
		listed := c.get(ana, "GET", "/api/records/article?fields=title,published_at", nil)["records"].([]any)[0].(map[string]any)
		if one := c.get(ana, "GET", on, nil)["is_edited"]; one != listed["is_edited"] {
			t.Errorf("the article says %v by itself and %v in the list", one, listed["is_edited"])
		}
		return listed["is_edited"]
	}
	if got := edited(); got != nil {
		t.Errorf("a draft never published says it is edited since: %v", got)
	}
	c.get(ana, "POST", fmt.Sprintf("/api/articles/%.0f/publish", made["id"]), nil)
	if got := edited(); got != false {
		t.Errorf("just published, it says it is edited since: %v", got)
	}
	c.get(ana, "PATCH", on, map[string]any{"values": map[string]any{"body": "<p>Run the descaling cycle every month. Rinse twice afterwards.</p>"}})
	if got := edited(); got != true {
		t.Errorf("edited in the second it was published, it says: %v", got)
	}
	c.get(ana, "PATCH", on, map[string]any{"values": map[string]any{"body": "<p>Run the descaling cycle every month.</p>"}})
	if got := edited(); got != false {
		t.Errorf("with its words put back as readers see them, it says: %v", got)
	}
}

// An agent from another desk finds this one by the words they bring: tickets, the queue,
// suspended tickets.
func TestTheDeskIsFoundByTheNamesAgentsBring(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	for _, typed := range []string{"tickets", "queue", "suspended", "case"} {
		found := false
		for _, p := range c.get(sue, "GET", "/api/search?q="+typed, nil)["go"].([]any) {
			found = found || p.(map[string]any)["name"] == "case"
		}
		if !found {
			t.Errorf("%q does not find Cases", typed)
		}
	}
}
