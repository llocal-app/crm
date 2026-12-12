package app

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// Mail written from a record through a practice mailbox: a merge field with nothing to fill
// it stops the send, a message sent twice goes once, a hidden copy stays its writer's to see,
// and a customer's answer joins its thread with everything a thread shows.
func TestMailFromARecord(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	if status, _, _ := c.ask(ben, "POST", "/api/connections/practice", map[string]any{}); status != 403 {
		t.Errorf("someone who is no Admin connected a practice mailbox: %d", status)
	}
	c.get(ana, "POST", "/api/connections/practice", map[string]any{})
	dana := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"first_name": "Dana", "last_name": "Diaz", "email": "dana@acme.example"}})

	draft := c.get(ana, "POST", "/api/mail/draft", map[string]any{"record_id": dana["id"], "subject": "Ovens for {{Contact.FirstName}}", "body": "Hello {{Contact.FirstName}}, as {{Contact.Title}}."})
	if draft["subject"] != "Ovens for Dana" || draft["body"] != "Hello Dana, as {{Contact.Title}}." || fmt.Sprint(draft["unfilled"]) != "[{{Contact.Title}}]" || draft["from"] != "ana@northwind.example" {
		t.Errorf("a draft with a merge field the record has nothing for: %v", draft)
	}
	if status, said, fields := c.ask(ana, "POST", "/api/mail/send", map[string]any{"record_id": dana["id"], "subject": "Ovens", "body": "Hello, as {{Contact.Title}}."}); status != 400 || fields != "body" {
		t.Errorf("sending with a merge field left: %d %s", status, said)
	}
	send := map[string]any{"record_id": dana["id"], "subject": "Ovens", "body": "Hello Dana.", "bcc": []string{"boss@elsewhere.example"}, "key": "one-press"}
	first := c.get(ana, "POST", "/api/mail/send", send)
	if again := c.get(ana, "POST", "/api/mail/send", send); again["id"] != first["id"] || c.count(`SELECT count(*) FROM outbox WHERE send_key = 'one-press'`) != 1 {
		t.Errorf("a message sent twice with one key: %v then %v", first, again)
	}
	c.sync()
	sent := c.e.StandIn.Sent("ana@northwind.example")
	if len(sent) != 1 || !slices.Contains(sent[0].Bcc, "boss@elsewhere.example") || slices.Contains(sent[0].To, "boss@elsewhere.example") {
		t.Fatalf("what went: %+v", sent)
	}

	answer := map[string]any{"to": "ana@northwind.example", "from": "dana@acme.example", "name": "Dana Diaz", "subject": "Re: Ovens", "text": "Yes, Thursday.\n\nOn Monday Ana wrote:\n> Hello Dana.", "reply_to": first["id"]}
	if status, _, _ := c.ask(ben, "POST", "/api/practice/mail", answer); status != 403 {
		t.Errorf("someone who is no Admin made mail arrive: %d", status)
	}
	if status, _, fields := c.ask(ana, "POST", "/api/practice/mail", map[string]any{"to": "dana@acme.example", "from": "x@y.example", "text": "x"}); status != 400 || fields != "to" {
		t.Errorf("mail made to arrive in no practice mailbox: %d", status)
	}
	if status, said, _ := c.ask(ana, "POST", "/api/practice/mail", answer); status != 204 {
		t.Fatalf("the customer's answer: %d %s", status, said)
	}
	c.sync()
	timeline := fmt.Sprintf("/api/records/contact/%.0f/timeline", dana["id"])
	past := c.get(ana, "GET", timeline, nil)["past"].([]any)
	var ours, theirs map[string]any
	for _, p := range past {
		if one := p.(map[string]any); one["kind"] == "email" && one["direction"] == "out" {
			ours = one
		} else if one["kind"] == "email" {
			theirs = one
		}
	}
	if ours == nil || theirs == nil || ours["conversation_id"] != theirs["conversation_id"] {
		t.Fatalf("the thread on the timeline: %v", past)
	}
	mine, hers := ours["mail"].(map[string]any), theirs["mail"].(map[string]any)
	if mine["delivery"] != "sent" || mine["is_mine"] != true || mine["system"] != "standin" || !strings.Contains(fmt.Sprint(mine["bcc"]), "boss@elsewhere.example") || !strings.Contains(fmt.Sprint(mine["to"]), "dana@acme.example") {
		t.Errorf("what the thread shows of the mail sent: %v", mine)
	}
	if !strings.Contains(fmt.Sprint(mine["to"]), "Dana Diaz") {
		t.Errorf("who a mail went to, named as their record names them: %v", mine["to"])
	}
	if theirs["body"] != "Yes, Thursday." || !strings.Contains(fmt.Sprint(hers["from"]), "Dana Diaz") {
		t.Errorf("what the thread shows of the answer: %v %v", theirs["body"], hers)
	}
	// A hidden copy is its writer's to see: a colleague who reads the thread is not told of it.
	if status, said, _ := c.ask(ben, "GET", timeline, nil); status == 200 && strings.Contains(said, "boss@elsewhere.example") {
		t.Error("a colleague reads who was copied unseen")
	}

	// Who is in a sequence, by name, for whoever may read them.
	tpl := c.get(ana, "POST", "/api/templates", map[string]any{"name": "Hello", "object": "contact", "subject": "Ovens", "body": "Hello {{Contact.FirstName}}"})
	seq := c.get(ana, "POST", "/api/sequences", map[string]any{"name": "Intro", "send_days": "0123456", "from_minute": 0, "to_minute": 1440, "steps": []map[string]any{{"kind": "mail", "email_template_id": tpl["id"]}}})
	c.get(ana, "POST", fmt.Sprintf("/api/sequences/%.0f/enrol", seq["id"]), map[string]any{"people": []any{dana["id"]}})
	in := c.get(ana, "GET", fmt.Sprintf("/api/sequences/%.0f/people", seq["id"]), nil)
	if people := in["people"].([]any); len(people) != 1 || people[0].(map[string]any)["name"] != "Dana Diaz" || people[0].(map[string]any)["state"] != "active" {
		t.Errorf("who is in the sequence: %v", in)
	}
	// A sequence changed after it has run keeps each step's report where the step stands, and takes a new step after them.
	path := fmt.Sprintf("/api/sequences/%.0f", seq["id"])
	c.sync()
	c.get(ana, "PATCH", path, map[string]any{"name": "Intro, then a call", "is_active": false, "steps": []map[string]any{
		{"kind": "mail", "email_template_id": tpl["id"]}, {"kind": "task", "wait_days": 2, "task_subject": "Call them"}}})
	changed := c.get(ana, "GET", "/api/sequences", nil)["list"].([]any)[0].(map[string]any)
	if steps := changed["steps"].([]any); changed["name"] != "Intro, then a call" || changed["is_active"] != false || len(steps) != 2 || steps[0].(map[string]any)["sent"] != float64(1) || steps[1].(map[string]any)["kind"] != "task" {
		t.Errorf("the sequence after a change: %v", changed)
	}
	c.get(ana, "PATCH", path, map[string]any{"name": "Intro, then a call", "steps": []map[string]any{{"kind": "mail", "email_template_id": tpl["id"]}}})
	if steps := c.get(ana, "GET", "/api/sequences", nil)["list"].([]any)[0].(map[string]any)["steps"].([]any); len(steps) != 1 || steps[0].(map[string]any)["sent"] != float64(1) {
		t.Errorf("the sequence with its last step taken out: %v", steps)
	}

	if status, _, fields := c.ask(ana, "GET", "/api/calendar/free?with=987654", nil); status != 400 || fields != "with" {
		t.Errorf("free times with nobody: %d", status)
	}

	// A booking page keeps hours of its own, or with none offers the company's.
	page := c.get(ana, "POST", "/api/booking-pages", map[string]any{"slug": "ana", "name": "Intro call", "week": []map[string]any{{"weekday": 2, "from_minute": 600, "to_minute": 720}}})
	if got := c.get(ana, "GET", "/api/booking-pages", nil)["list"].([]any)[0].(map[string]any); fmt.Sprint(got["week"]) != "[map[from_minute:600 to_minute:720 weekday:2]]" || got["business_hours_id"] == nil {
		t.Errorf("a page's own hours: %v", got)
	}
	if status, _, fields := c.ask(ana, "PATCH", fmt.Sprintf("/api/booking-pages/%.0f", page["id"]), map[string]any{"slug": "ana", "name": "Intro call", "week": []map[string]any{{"weekday": 2, "from_minute": 700, "to_minute": 600}}}); status != 400 || fields != "week" {
		t.Errorf("hours that end before they start: %d", status)
	}
	c.get(ana, "PATCH", fmt.Sprintf("/api/booking-pages/%.0f", page["id"]), map[string]any{"slug": "ana", "name": "Intro call"})
	if got := c.get(ana, "GET", "/api/booking-pages", nil)["list"].([]any)[0].(map[string]any); got["business_hours_id"] != nil || len(got["week"].([]any)) != 5 {
		t.Errorf("a page back on the company's hours: %v", got)
	}
	c.ask(ana, "DELETE", fmt.Sprintf("/api/booking-pages/%.0f", page["id"]), nil)
	if c.count(`SELECT count(*) FROM business_hours WHERE name LIKE 'Booking page %'`) != 0 {
		t.Error("a removed page's hours stayed")
	}
}

// Mail taken back before it goes comes back as it was written: whom it was to, its subject,
// words and files, and the message it answered, to be written again. Nothing is sent.
func TestMailTakenBackIsGivenBack(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	c.get(ana, "POST", "/api/connections/practice", map[string]any{})
	dana := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"first_name": "Dana", "last_name": "Diaz", "email": "dana@acme.example"}})
	on := fmt.Sprintf("/api/records/contact/%.0f", dana["id"])
	put := c.upload(ana, "POST", on+"/files?name=plan.pdf", []byte("%PDF-1.4 a plan"))
	var file float64
	fmt.Sscanf(put.Body.String()[strings.Index(put.Body.String(), `"id":`)+5:], "%f", &file)
	tomorrow := time.Now().Add(26 * time.Hour).UTC().Format("2006-01-02T15:04:05Z")
	later := c.get(ana, "POST", "/api/mail/send", map[string]any{"record_id": dana["id"], "to": []string{"dana@acme.example"}, "cc": []string{"pat@acme.example"},
		"bcc": []string{"boss@elsewhere.example"}, "subject": "The plan", "body": "Hello Dana,\n\nThe plan is attached.", "file_ids": []any{file}, "send_at": tomorrow})
	if status, _, _ := c.ask(ben, "DELETE", fmt.Sprintf("/api/mail/%.0f", later["id"]), nil); status != 409 {
		t.Errorf("someone else took back Ana's mail: %d", status)
	}
	back := c.get(ana, "DELETE", fmt.Sprintf("/api/mail/%.0f", later["id"]), nil)
	if back["record_id"] != dana["id"] || fmt.Sprint(back["to"]) != "[dana@acme.example]" || fmt.Sprint(back["cc"]) != "[pat@acme.example]" || fmt.Sprint(back["bcc"]) != "[boss@elsewhere.example]" ||
		back["subject"] != "The plan" || back["body"] != "Hello Dana,\n\nThe plan is attached." || fmt.Sprint(back["file_ids"]) != fmt.Sprintf("[%.0f]", file) || back["reply_to"] != float64(0) || back["object"] != "contact" {
		t.Errorf("what came back: %v", back)
	}
	if c.count(`SELECT count(*) FROM outbox`) != 0 || c.count(`SELECT count(*) FROM item WHERE kind = 'email'`) != 0 {
		t.Error("the mail taken back is still waiting")
	}
	if status, _, _ := c.ask(ana, "DELETE", fmt.Sprintf("/api/mail/%.0f", later["id"]), nil); status != 409 {
		t.Errorf("mail taken back twice: %d", status)
	}
	c.sync()
	if sent := c.e.StandIn.Sent("ana@northwind.example"); len(sent) != 0 {
		t.Errorf("mail taken back went: %+v", sent)
	}

	// A reply written to go later comes back to the message it answers.
	first := c.get(ana, "POST", "/api/mail/send", map[string]any{"record_id": dana["id"], "to": []string{"dana@acme.example"}, "subject": "Ovens", "body": "Hello."})
	c.sync()
	reply := c.get(ana, "POST", "/api/mail/send", map[string]any{"record_id": dana["id"], "to": []string{"dana@acme.example"}, "subject": "Re: Ovens", "body": "And the vents.", "reply_to": first["id"], "send_at": tomorrow})
	if back := c.get(ana, "DELETE", fmt.Sprintf("/api/mail/%.0f", reply["id"]), nil); back["reply_to"] != first["id"] || back["body"] != "And the vents." {
		t.Errorf("a reply taken back: %v", back)
	}
}
