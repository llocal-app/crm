package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/llocal-app/crm/engine"
)

// What an audit of mail found, each proven: an opt-out binds every automatic mail; a delivery
// report is read for real and is never a message; Microsoft takes large files through an
// upload session; an event deleted or moved here is cancelled or moved at the calendar; a
// notice goes by mail and says so; scoring counts replies and meetings; search finds what
// was said.

// dsn is a delivery report as a mail system sends one back (RFC 3464).
func dsn(failed, original string) []byte {
	return []byte("From: Mail Delivery Subsystem <mailer-daemon@googlemail.com>\r\nTo: ana@northwind.example\r\nSubject: Delivery Status Notification (Failure)\r\n" +
		"Message-ID: <dsn-" + failed + "@mx.example>\r\nMIME-Version: 1.0\r\nContent-Type: multipart/report; report-type=delivery-status; boundary=\"b1\"\r\n\r\n" +
		"--b1\r\nContent-Type: text/plain\r\n\r\nWords any mail system may choose.\r\n" +
		"--b1\r\nContent-Type: message/delivery-status\r\n\r\nReporting-MTA: dns; mx.example\r\n\r\nFinal-Recipient: rfc822; " + failed + "\r\nAction: failed\r\nStatus: 5.1.1\r\n\r\n" +
		"--b1\r\nContent-Type: text/rfc822-headers\r\n\r\nMessage-ID: " + original + "\r\nTo: " + failed + "\r\nSubject: Ovens\r\n\r\n--b1--\r\n")
}

const reportType = `multipart/report; report-type=delivery-status; boundary="b1"`

func TestAnOptOutBindsEveryAutomaticMail(t *testing.T) {
	c, f := google(t)
	dana := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"first_name": "Dana", "last_name": "Diaz", "email": "dana@acme.example"}})
	tpl := c.get(ana, "POST", "/api/templates", map[string]any{"name": "Hello", "subject": "Hello", "body": "Hello."})
	seq := c.get(ana, "POST", "/api/sequences", map[string]any{"name": "Intro", "send_days": "0123456", "from_minute": 0, "to_minute": 1440, "steps": []map[string]any{
		{"kind": "mail", "email_template_id": tpl["id"], "wait_days": 1}}})
	c.get(ana, "POST", fmt.Sprintf("/api/sequences/%.0f/enrol", seq["id"]), map[string]any{"people": []any{dana["id"]}})
	// Opted out by hand meanwhile: the step comes due and stops instead.
	c.get(ana, "PATCH", fmt.Sprintf("/api/records/contact/%.0f", dana["id"]), map[string]any{"values": map[string]any{"has_opted_out_of_email": true}})
	c.DB.Exec(`UPDATE enrolment SET next_at = ?`, time.Now().Add(-time.Minute).UTC().Format(time.RFC3339))
	// A flow's mail to her is skipped, and its run says why.
	flow := c.get(ana, "POST", "/api/setup/flows", map[string]any{"name": "Thank changed contacts", "object": "contact", "trigger": "changed",
		"steps": []any{map[string]any{"do": "mail", "template": tpl["id"]}}})
	c.get(ana, "POST", fmt.Sprintf("/api/setup/flows/%.0f/switch", flow["id"]), map[string]any{"on": true})
	c.get(ana, "PATCH", fmt.Sprintf("/api/records/contact/%.0f", dana["id"]), map[string]any{"values": map[string]any{"title": "Owner"}})
	c.drain()
	// A row already waiting for her is refused by the outbox itself.
	c.DB.Exec(`INSERT INTO outbox (purpose, user_id, to_addresses, subject, body) VALUES ('flow', 1, json_array('dana@acme.example'), 'Queued before', 'x')`)
	c.sync()
	for _, m := range f.sent() {
		if strings.Contains(m.Headers["To"], "dana@") {
			t.Errorf("automatic mail went to someone who opted out: %s", m.Headers["Subject"])
		}
	}
	if why := c.text(`SELECT stop_reason FROM enrolment`); why != "unsubscribed" {
		t.Errorf("her sequence: %q", why)
	}
	if n := c.count(`SELECT count(*) FROM flow_run WHERE steps_done LIKE '%asked for no automatic mail%'`); n != 1 {
		t.Error("the flow's run doesn't say why it sent nothing")
	}
	if got := c.text(`SELECT error FROM outbox WHERE subject = 'Queued before'`); !strings.Contains(got, "asked for no automatic mail") {
		t.Errorf("the outbox's row for her: %q", got)
	}
	// Mail a person writes still goes, and the draft names her beside the To line.
	draft := c.get(ana, "POST", "/api/mail/draft", map[string]any{"record_id": dana["id"], "subject": "Hi", "body": "A word."})
	if fmt.Sprint(draft["opted_out"]) != "[dana@acme.example]" {
		t.Errorf("the draft's opt-outs: %v", draft["opted_out"])
	}
	c.get(ana, "POST", "/api/mail/send", map[string]any{"record_id": dana["id"], "subject": "Hi", "body": "A word."})
	c.sync()
	if n := len(f.sent()); n != 1 {
		t.Errorf("a person's own mail to her: %d sent", n)
	}
}

func TestADeliveryReportIsReadForReal(t *testing.T) {
	c, f := google(t)
	dana := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Diaz", "email": "dana@acme.example"}})
	tpl := c.get(ana, "POST", "/api/templates", map[string]any{"name": "Hello", "subject": "Hello", "body": "Hello."})
	seq := c.get(ana, "POST", "/api/sequences", map[string]any{"name": "Intro", "send_days": "0123456", "from_minute": 0, "to_minute": 1440, "steps": []map[string]any{
		{"kind": "mail", "email_template_id": tpl["id"]}, {"kind": "mail", "email_template_id": tpl["id"], "wait_days": 2}}})
	c.get(ana, "POST", fmt.Sprintf("/api/sequences/%.0f/enrol", seq["id"]), map[string]any{"people": []any{dana["id"]}})
	c.sync()
	sent := f.sent()
	if len(sent) != 1 {
		t.Fatalf("%d sent", len(sent))
	}
	items := c.count(`SELECT count(*) FROM item`)
	// A notice in words alone, with no report's structure, is mail like any other: not a bounce.
	f.add(&fakeMessage{Date: time.Now(), Headers: map[string]string{"Message-ID": "<words@mx.example>", "From": "mailer-daemon@googlemail.com", "To": "ana@northwind.example",
		"Subject": "Undeliverable"}, Text: "Delivery to dana@acme.example failed permanently."})
	f.add(&fakeMessage{Date: time.Now(), Headers: map[string]string{"Message-ID": "<dsn@mx.example>", "From": "mailer-daemon@googlemail.com", "To": "ana@northwind.example",
		"Subject": "Delivery Status Notification (Failure)", "Content-Type": reportType}, Text: "x", MIME: dsn("dana@acme.example", sent[0].Headers["Message-ID"])})
	c.sync()
	if got := c.text(`SELECT delivery FROM item WHERE ref = ?`, "rfc822:"+sent[0].Headers["Message-ID"]); got != "bounced" {
		t.Errorf("the message the report is about: %q", got)
	}
	if why := c.text(`SELECT stop_reason FROM enrolment`); why != "bounced" {
		t.Errorf("the sequence after a bounce: %q", why)
	}
	if c.text(`SELECT email_bounced_at FROM person WHERE id = ?`, dana["id"]) == "" {
		t.Error("her address is not marked bounced")
	}
	if n := c.count(`SELECT count(*) FROM item`) - items; n != 0 {
		t.Errorf("the report became %d messages", n)
	}

	// At a support mailbox: the reply it bounces is marked, and it is no case and no held mail.
	c.mailbox("support@northwind.example", "Sales")
	c.e.StandIn.Deliver("support@northwind.example", engine.Message{ID: "<k1@kim.example>", From: "kim@kim.example", Subject: "Oven", Text: "Help."})
	c.work()
	kase := c.caseOf("Oven")
	c.get(ana, "POST", fmt.Sprintf("/api/cases/%.0f/reply", kase["id"]), map[string]any{"body": "On our way."})
	c.work()
	out := c.e.StandIn.Sent("support@northwind.example")
	cases, held := c.count(`SELECT count(*) FROM support_case`), c.count(`SELECT count(*) FROM suspended_mail`)
	c.e.StandIn.Deliver("support@northwind.example", engine.Message{ID: "<dsn2@mx.example>", From: "postmaster@kim.example", Subject: "Undelivered Mail Returned to Sender",
		ContentType: reportType, MIME: dsn("kim@kim.example", out[len(out)-1].ID), Headers: map[string]string{"Auto-Submitted": "auto-replied"}})
	c.work()
	if got := c.text(`SELECT delivery FROM item WHERE ref = ?`, "rfc822:"+out[len(out)-1].ID); got != "bounced" {
		t.Errorf("the case's reply after its report: %q", got)
	}
	if c.count(`SELECT count(*) FROM support_case`) != cases || c.count(`SELECT count(*) FROM suspended_mail`) != held {
		t.Error("a delivery report became a case or held mail")
	}
}

func TestMicrosoftTakesALargeFile(t *testing.T) {
	c := start(t)
	c.roster(ana)
	f := newFake(t, "microsoft", "ana@northwind.example")
	c.e.Hosts = f.hosts()
	c.get(ana, "PUT", "/api/setup/connections/microsoft", map[string]any{"tenant": "72f988bf-86f1-41af-91ab-2d7cd011db47", "client_id": "8e1f2c3a-4b5d-4e6f-8a9b-0c1d2e3f4a5b"})
	f.upload(c.get(ana, "GET", "/api/setup/connections", nil)["apps"].([]any)[1].(map[string]any)["certificate"].(string))
	c.connect(ana, "microsoft", "personal", nil)
	dana := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Diaz", "email": "dana@acme.example"}})
	big := bytes.Repeat([]byte("%PDF-1.7 plan "), 9<<20/14)
	w := c.upload(ana, "POST", fmt.Sprintf("/api/records/contact/%.0f/files?name=plans.pdf", dana["id"]), big)
	var file map[string]any
	json.Unmarshal(w.Body.Bytes(), &file)
	if w.Code != 200 {
		t.Fatalf("attaching: %d %s", w.Code, w.Body)
	}
	c.get(ana, "POST", "/api/mail/send", map[string]any{"record_id": dana["id"], "subject": "Plans", "body": "Attached.", "file_ids": []any{file["id"]}})
	c.sync()
	f.mu.Lock()
	defer f.mu.Unlock()
	var got []byte
	for _, b := range f.uploaded {
		got = b
	}
	if !bytes.Equal(got, big) || f.pieces < 3 {
		t.Errorf("the upload session took %d bytes of %d in %d pieces", len(got), len(big), f.pieces)
	}
	if n := c.count(`SELECT count(*) FROM outbox WHERE state = 'sent'`); n != 1 {
		t.Error("the mail with a large file was not sent")
	}
}

func TestAnEventMovedOrDeletedHereMovesThere(t *testing.T) {
	c, f := google(t)
	dana := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Diaz", "email": "dana@acme.example"}})
	start := time.Now().Add(72 * time.Hour).UTC().Truncate(time.Hour)
	ev := c.get(ana, "POST", "/api/records/event", map[string]any{"values": map[string]any{"subject": "Walkthrough", "type": "Meeting", "who_id": dana["id"],
		"start_at": start.Format(time.RFC3339), "end_at": start.Add(time.Hour).Format(time.RFC3339)}})
	c.sync()
	at := func() *fakeEvent {
		f.mu.Lock()
		defer f.mu.Unlock()
		for _, x := range f.events {
			if x.Summary == "Walkthrough" {
				return x
			}
		}
		return nil
	}
	moved := start.Add(24 * time.Hour)
	c.get(ana, "PATCH", fmt.Sprintf("/api/records/event/%.0f", ev["id"]), map[string]any{"values": map[string]any{"start_at": moved.Format(time.RFC3339), "end_at": moved.Add(time.Hour).Format(time.RFC3339)}})
	c.sync()
	if got := at(); got == nil || got.Start != moved.Format(time.RFC3339) {
		t.Fatalf("moved here, at the calendar: %+v", got)
	}
	if status, said, _ := c.ask(ana, "DELETE", fmt.Sprintf("/api/records/event/%.0f", ev["id"]), nil); status != 204 {
		t.Fatalf("delete: %d %s", status, said)
	}
	c.sync()
	if got := at(); got.Status != "cancelled" {
		t.Errorf("deleted here, at the calendar: %+v", got)
	}
}

func TestANoticeGoesByMailAndSaysSo(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	c.mailbox("support@northwind.example", "Sales")
	var benID int64
	c.DB.QueryRow(`SELECT id FROM _user WHERE llocal_id = ?`, ben.ID).Scan(&benID)
	c.DB.Exec(`INSERT INTO user_setting (user_id, notify) VALUES (?, '{"assigned": "mail"}')`, benID)
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme", "owner_id": benID}})
	c.work()
	var told bool
	for _, m := range c.e.StandIn.Sent("support@northwind.example") {
		told = told || slicesContains(m.To, ben.Email) && strings.Contains(m.Subject, "Acme")
	}
	if !told || c.count(`SELECT count(*) FROM notification WHERE user_id = ? AND record_id = ? AND mailed_at IS NOT NULL`, benID, acme["id"]) != 1 {
		t.Errorf("a notice Ben chose by mail: mailed %v", told)
	}
}

// A letter names a record only to someone who may open it, as the bell does: not a deal followed
// once and handed to someone else since.
func TestNoLetterNamesARecordItsReaderCantOpen(t *testing.T) {
	c := start(t)
	c.roster(ana, rep)
	c.DB.Exec(`INSERT INTO user_setting (user_id, notify) SELECT id, '{"followed": "mail"}' FROM _user WHERE llocal_id = ?`, rep.ID)
	deal := c.get(rep, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Privatemark", "close_date": "2027-01-31", "stage_id": "Prospecting"}})
	at := fmt.Sprintf("/api/records/opportunity/%.0f", deal["id"])
	c.get(rep, "POST", at+"/follow", nil)
	letters := func(stage string) int {
		c.get(ana, "PATCH", at, map[string]any{"values": map[string]any{"stage_id": stage}})
		return c.count(`SELECT count(*) FROM outbox WHERE to_addresses LIKE '%' || ? || '%' AND subject LIKE '%Privatemark%'`, rep.Email)
	}
	if n := letters("Qualification"); n != 1 {
		t.Fatalf("%d letters to someone who may read the deal: the test proves nothing", n)
	}
	c.get(ana, "PATCH", at, map[string]any{"values": map[string]any{"owner_id": c.count(`SELECT id FROM _user WHERE llocal_id = ?`, ana.ID)}})
	if status, _, _ := c.ask(rep, "GET", at, nil); status != 404 {
		t.Fatalf("the deal is still the rep's to read: %d", status)
	}
	if n := letters("Needs Analysis"); n != 1 {
		t.Errorf("a letter named a deal its reader can't open")
	}
	c.mailbox("support@northwind.example", "Sales")
	c.work()
	if sent := c.e.StandIn.Sent("support@northwind.example"); len(sent) != 0 {
		t.Errorf("a letter that waited went after the deal left its reader's sight: %q", sent[0].Subject)
	}
}

// Nor does one that waited go to someone who has left since.
func TestNoLetterGoesToSomeoneWhoLeft(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	c.DB.Exec(`INSERT INTO user_setting (user_id, notify) SELECT id, '{"assigned": "mail"}' FROM _user WHERE llocal_id = ?`, ben.ID)
	c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Privatemark", "owner_id": c.count(`SELECT id FROM _user WHERE llocal_id = ?`, ben.ID)}})
	if n := c.count(`SELECT count(*) FROM outbox WHERE state = 'waiting' AND subject LIKE '%Privatemark%'`); n != 1 {
		t.Fatalf("%d letters wait: the test proves nothing", n)
	}
	c.roster(ana)
	c.mailbox("support@northwind.example", "Sales")
	c.work()
	if sent := c.e.StandIn.Sent("support@northwind.example"); len(sent) != 0 {
		t.Errorf("sent to someone who left: %q", sent[0].Subject)
	}
}

func slicesContains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// A case's saved reply takes its words from a template: the one home of words to send.
func TestASavedReplyUsesATemplate(t *testing.T) {
	c := start(t)
	c.roster(ana)
	c.mailbox("support@northwind.example", "Sales")
	c.e.StandIn.Deliver("support@northwind.example", engine.Message{ID: "<t1@kim.example>", From: "kim@kim.example", Subject: "Hinge", Text: "Broken."})
	c.work()
	tpl := c.get(ana, "POST", "/api/templates", map[string]any{"name": "Hinge fix", "folder": "Support", "object": "case", "subject": "x", "body": "About {{Case.Subject}}: a new hinge ships today."})
	macro := c.get(ana, "POST", "/api/macros", map[string]any{"name": "Hinge", "whose": "everyone", "actions": []map[string]any{{"do": "template", "template": tpl["id"]}}})
	got := c.get(ana, "GET", fmt.Sprintf("/api/cases/%.0f/macros/%.0f", c.caseOf("Hinge")["id"], macro["id"]), nil)
	if got["text"] != "About Hinge: a new hinge ships today." {
		t.Errorf("the saved reply's words: %v", got["text"])
	}
}

func TestScoringCountsRepliesAndMeetings(t *testing.T) {
	c, f := google(t)
	replied := c.get(ana, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"last_name": "Reply", "company": "R Co", "email": "r@r.example"}})
	met := c.get(ana, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"last_name": "Met", "company": "M Co", "email": "m@m.example"}})
	quiet := c.get(ana, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"last_name": "Quiet", "company": "Q Co", "email": "q@q.example"}})
	c.ask(ana, "PUT", "/api/setup/scoring", map[string]any{"rules": []map[string]any{{"name": "Wrote back", "activity": "replied", "points": 20}, {"name": "Met us", "activity": "booked", "points": 35}}})
	f.add(&fakeMessage{Date: time.Now(), Headers: map[string]string{"Message-ID": "<r1@r.example>", "From": "r@r.example", "To": "ana@northwind.example", "Subject": "Yes"}, Text: "Interested."})
	c.get(ana, "POST", "/api/records/event", map[string]any{"values": map[string]any{"subject": "Intro", "type": "Meeting", "who_id": met["id"],
		"start_at": time.Now().Add(-3 * time.Hour).UTC().Format(time.RFC3339), "end_at": time.Now().Add(-2 * time.Hour).UTC().Format(time.RFC3339)}})
	c.get(ana, "POST", "/api/records/event", map[string]any{"values": map[string]any{"subject": "Later", "type": "Meeting", "who_id": quiet["id"],
		"start_at": time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339), "end_at": time.Now().Add(49 * time.Hour).UTC().Format(time.RFC3339)}})
	c.sync()
	c.DB.Exec(`UPDATE job SET run_at = ? WHERE kind = 'score'`, time.Now().UTC().Format(time.RFC3339))
	c.drain()
	for _, want := range []struct {
		lead  map[string]any
		score int
	}{{replied, 20}, {met, 35}, {quiet, 0}} {
		if got := c.count(`SELECT score FROM person WHERE id = ?`, want.lead["id"]); got != want.score {
			t.Errorf("%s scores %d, not %d", want.lead["name"], got, want.score)
		}
	}
}

func TestSearchFindsWhatWasSaid(t *testing.T) {
	c, f := google(t)
	dana := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Diaz", "email": "dana@acme.example"}})
	f.add(&fakeMessage{Date: time.Now(), Headers: map[string]string{"Message-ID": "<z1@acme.example>", "From": "dana@acme.example", "To": "ana@northwind.example", "Subject": "Kitchens"},
		Text: "We also need a zebrawood counter for the second kitchen."})
	c.sync()
	c.get(ana, "POST", fmt.Sprintf("/api/records/contact/%.0f/activities", dana["id"]), map[string]any{"kind": "note", "body": "Quinoamark: she prefers mornings."})
	hits := c.get(ana, "GET", "/api/search?q="+url.QueryEscape("zebrawood"), nil)["records"].([]any)
	if len(hits) != 1 || hits[0].(map[string]any)["id"] != dana["id"] || !strings.Contains(fmt.Sprint(hits[0].(map[string]any)["said"]), "zebrawood counter") {
		t.Errorf("searching words in her mail: %v", hits)
	}
	if hits := c.get(ana, "GET", "/api/search?q=quinoamark", nil)["records"].([]any); len(hits) != 1 {
		t.Errorf("searching words in a note: %v", hits)
	}
	// Ana's mail is hers alone until the company shares personal mail: Ben finds nothing by it.
	if hits := c.get(ben, "GET", "/api/search?q=zebrawood", nil)["records"].([]any); len(hits) != 0 {
		t.Errorf("Ben finds Ana's private mail: %v", hits)
	}
}
