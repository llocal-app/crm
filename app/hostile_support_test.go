package app

import (
	"bytes"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/llocal-app/crm/engine"
)

// The support half driven by someone out to break it: a customer whose case was merged into
// another customer's, a flooder who lies about when they wrote, a colleague of another team at
// the held mail, a link to a case in the bin, and a subject that carries a header of its own.

func (c *crm) pageOf(kase any) string {
	c.t.Helper()
	return strings.TrimPrefix(c.get(sue, "GET", fmt.Sprintf("/api/cases/%.0f/customer-links", kase), nil)["request"].(string), "https://crm.example.llocal.app")
}

// Dana's case merged into Kim's: what Dana writes afterwards, from her page or by mail, is
// never on Kim's page, though the agents on Kim's case read it.
func TestAMergedCustomerNeverWritesOnAnothersPage(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	c.mailbox("support@northwind.example", "Support")
	deliver := func(m engine.Message) {
		c.e.StandIn.Deliver("support@northwind.example", m)
		c.work()
	}
	deliver(engine.Message{ID: "<k1@kim.example>", From: "kim@kim.example", Subject: "Kim's oven", Text: "Kimmark."})
	deliver(engine.Message{ID: "<d1@acme.example>", From: "dana@acme.example", Subject: "Dana's oven", Text: "Mine."})
	kim, dana := c.caseOf("Kim's oven"), c.caseOf("Dana's oven")
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/merge", dana["id"]), map[string]any{"into": kim["id"]})
	danas := c.pageOf(dana["id"])
	c.visit("POST", danas, url.Values{"body": {"Danamark from her page: my card ends 4242."}}, "198.51.100.9")
	deliver(engine.Message{ID: "<d2@acme.example>", From: "dana@acme.example", InReplyTo: "<d1@acme.example>", Subject: "Re: Dana's oven", Text: "Danamark by mail: my address is 1 Elm St."})
	if _, body, _ := c.visit("GET", c.pageOf(kim["id"]), nil, "198.51.100.10"); strings.Contains(body, "Danamark") {
		t.Errorf("Kim's page shows what Dana wrote: %.600s", body)
	}
	var seen int
	for _, s := range c.conversation(sue, kim["id"]) {
		if strings.Contains(s["body"].(string), "Danamark") {
			seen++
		}
	}
	if seen != 2 {
		t.Errorf("the agents on Kim's case read %d of Dana's two messages", seen)
	}
}

// A sender who dates their mail years back is counted all the same: the twenty-first in an
// hour is held, whatever its Date says.
func TestABackdatedFloodIsHeld(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	c.mailbox("support@northwind.example", "Support")
	old := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range 25 {
		c.e.StandIn.Deliver("support@northwind.example", engine.Message{ID: fmt.Sprintf("<b%d@flood.example>", i), From: "flood@flood.example", Date: old,
			Subject: fmt.Sprintf("Backdated %d", i), Text: "Again."})
	}
	c.work()
	if made, held := c.count(`SELECT count(*) FROM support_case`), c.count(`SELECT count(*) FROM suspended_mail WHERE cause = 'too_many'`); made != 20 || held != 5 {
		t.Errorf("25 backdated mails from one sender: %d cases, %d held", made, held)
	}
}

// Bea answers Billing's mail. Mail held back at Support's address is Support's: she neither
// reads it, nor releases it, nor deletes it.
func TestHeldMailIsItsTeams(t *testing.T) {
	c := start(t)
	c.roster(ana, sue, bea)
	c.mailbox("support@northwind.example", "Support")
	c.e.StandIn.Deliver("support@northwind.example", engine.Message{ID: "<o1@acme.example>", From: "dana@acme.example", Subject: "Out of office", Text: "Heldmark: my account number is 991.",
		Headers: map[string]string{"Auto-Submitted": "auto-replied"}})
	c.e.StandIn.Deliver("support@northwind.example", engine.Message{ID: "<o2@acme.example>", From: "dana@acme.example", Subject: "Real", Text: "A case of Support's."})
	c.work()
	if status, _, _ := c.ask(bea, "GET", fmt.Sprintf("/api/records/case/%.0f", c.caseOf("Real")["id"]), nil); status != 404 {
		t.Fatalf("Bea reads Support's case: %d", status)
	}
	held := c.get(sue, "GET", "/api/suspended", nil)["list"].([]any)
	if len(held) != 1 {
		t.Fatalf("Sue's held mail: %v", held)
	}
	id := held[0].(map[string]any)["id"]
	if _, said, _ := c.ask(bea, "GET", "/api/suspended", nil); strings.Contains(said, "Heldmark") {
		t.Errorf("Bea reads Support's held mail: %s", said)
	}
	if status, said, _ := c.ask(bea, "POST", fmt.Sprintf("/api/suspended/%.0f/release", id), nil); status < 400 {
		t.Errorf("Bea released Support's held mail: %d %s", status, said)
	}
	if status, said, _ := c.ask(bea, "DELETE", fmt.Sprintf("/api/suspended/%.0f?block=true", id), nil); status < 400 {
		t.Errorf("Bea deleted Support's held mail: %d %s", status, said)
	}
	if len(c.get(sue, "GET", "/api/suspended", nil)["list"].([]any)) != 1 || c.count(`SELECT count(*) FROM endpoint WHERE is_blocked = 1`) != 0 {
		t.Error("Bea's tries changed Support's held mail")
	}
}

// A case merged into one that is then put in the bin: its link reads nothing of the binned
// case and writes nothing on it, and its customer's mail makes a case again.
func TestALinkIntoTheBinIsNoLink(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	c.mailbox("support@northwind.example", "Support")
	deliver := func(m engine.Message) {
		c.e.StandIn.Deliver("support@northwind.example", m)
		c.work()
	}
	deliver(engine.Message{ID: "<a1@acme.example>", From: "dana@acme.example", Subject: "First", Text: "First."})
	deliver(engine.Message{ID: "<a2@acme.example>", From: "dana@acme.example", Subject: "Second", Text: "Second."})
	first, second := c.caseOf("First"), c.caseOf("Second")
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/note", second["id"]), map[string]any{"body": "x"})
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/reply", second["id"]), map[string]any{"body": "Binmark: our answer on the case that goes to the bin."})
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/merge", first["id"]), map[string]any{"into": second["id"]})
	page := c.pageOf(first["id"])
	if status, said, _ := c.ask(ana, "DELETE", fmt.Sprintf("/api/records/case/%.0f", second["id"]), nil); status != 204 {
		t.Fatalf("the bin: %d %s", status, said)
	}
	if status, body, _ := c.visit("GET", page, nil, "198.51.100.11"); strings.Contains(body, "Binmark") {
		t.Errorf("a link reads a case in the bin: %d %.400s", status, body)
	}
	c.visit("POST", page, url.Values{"body": {"Lostmark from the page."}}, "198.51.100.11")
	deliver(engine.Message{ID: "<a3@acme.example>", From: "dana@acme.example", InReplyTo: "<a1@acme.example>", Subject: "Re: First", Text: "Lostmark by mail."})
	if n := c.count(`SELECT count(*) FROM item i JOIN support_case s ON s.conversation_id = i.conversation_id WHERE s.id = ? AND i.body LIKE 'Lostmark%'`, second["id"]); n != 0 {
		t.Errorf("%d of Dana's messages went into a case in the bin", n)
	}
	if n := c.count(`SELECT count(*) FROM item i JOIN support_case s ON s.conversation_id = i.conversation_id JOIN record r ON r.id = s.id
		WHERE r.deleted_at IS NULL AND i.body = 'Lostmark by mail.'`); n != 1 {
		t.Errorf("Dana's mail to a case in the bin is on %d live cases", n)
	}
}

// A subject with a line break in it, from a web form, is never a header of its own in the
// mail the CRM sends.
func TestNoHeaderIsWrittenThroughASubject(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	c.mailbox("support@northwind.example", "Support")
	c.get(ana, "POST", "/api/setup/forms", map[string]any{"name": "Contact us", "object": "case",
		"fields": []map[string]any{{"field": "supplied_name"}, {"field": "supplied_email", "required": true}, {"field": "subject"}, {"field": "description"}}})
	c.visit("POST", "/forms/contact-us", url.Values{"supplied_name": {"Eve\r\nBcc: list@evil.example"}, "supplied_email": {"eve@evil.example"},
		"subject": {"Help\r\nBcc: all@evil.example"}, "description": {"Words."}}, "198.51.100.12")
	var id int64
	c.DB.QueryRow(`SELECT id FROM support_case`).Scan(&id)
	c.get(ana, "POST", fmt.Sprintf("/api/cases/%d/solve", id), map[string]any{"body": "Done."})
	c.work()
	sent := c.e.StandIn.Sent("support@northwind.example")
	if len(sent) == 0 {
		t.Fatal("nothing was sent")
	}
	for _, m := range sent {
		for _, h := range append([]string{m.Subject, m.From, m.Name, m.ID, m.InReplyTo}, append(append(m.To, m.Cc...), m.References...)...) {
			if strings.ContainsAny(h, "\r\n") {
				t.Errorf("a header of a mail sent carries a line break: %q", h)
			}
		}
	}
}

// A storm that changes its address with every mail gets past a limit by sender: past 200 new
// cases in an hour at one address, the rest is held.
func TestAStormOfSendersIsHeld(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	c.mailbox("support@northwind.example", "Support")
	for i := range 205 {
		c.e.StandIn.Deliver("support@northwind.example", engine.Message{ID: fmt.Sprintf("<s%d@storm.example>", i), From: fmt.Sprintf("bounce-%d@storm.example", i),
			Subject: fmt.Sprintf("Storm %d", i), Text: "Again."})
	}
	for c.count(`SELECT count(*) FROM support_case`)+c.count(`SELECT count(*) FROM suspended_mail`) < 205 {
		c.work()
	}
	if made, held := c.count(`SELECT count(*) FROM support_case`), c.count(`SELECT count(*) FROM suspended_mail WHERE cause = 'too_many'`); made != 200 || held != 5 {
		t.Errorf("205 mails from 205 addresses: %d cases, %d held", made, held)
	}
}

// Strangers' attachments are kept up to a budget a day, so mail alone never fills the disk the
// file of records shares: past 200 MB in a day, an attachment is named in its message and dropped.
func TestMailNeverFillsTheDisk(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	c.mailbox("support@northwind.example", "Support")
	for i := range 9 {
		body := bytes.Repeat([]byte{byte('a' + i)}, 23<<20)
		c.e.StandIn.Deliver("support@northwind.example", engine.Message{ID: fmt.Sprintf("<h%d@heavy.example>", i), From: fmt.Sprintf("heavy%d@heavy.example", i),
			Subject: fmt.Sprintf("Heavy %d", i), Text: "Files.", Files: []engine.Attachment{engine.Carried(fmt.Sprintf("big%d.bin", i), body)}})
	}
	c.work()
	if kept := c.count(`SELECT coalesce(sum(size), 0) >> 20 FROM file`); kept > 200 {
		t.Errorf("mail from strangers kept %d MB of files in a day", kept)
	}
	if n := c.count(`SELECT count(*) FROM item WHERE body LIKE '%big8.bin was not kept%'`); n != 1 {
		t.Errorf("the attachment over the budget is named in %d messages", n)
	}
}

// The case form asks /help/suggest at each keystroke, and anyone may ask it or search as
// often as the gateway lets them: neither works every article out again each time.
func TestSearchingTheHelpCenterIsCheap(t *testing.T) {
	if testing.Short() {
		t.Skip("it is held to a clock")
	}
	c := start(t)
	c.roster(ana)
	body := "<p>" + strings.Repeat("Hold the reset key for five seconds and wait for the beep. <strong>Then</strong> <em>open</em> the door. ", 80) + "</p>"
	for i := range 200 {
		a := c.get(ana, "POST", "/api/records/article", map[string]any{"values": map[string]any{"title": fmt.Sprintf("Article %d", i), "visibility": "public", "body": body}})
		c.get(ana, "POST", fmt.Sprintf("/api/articles/%.0f/publish", a["id"]), nil)
	}
	c.visit("GET", "/help/suggest?q=beep", nil, "198.51.100.13")
	took := time.Now()
	for range 20 {
		c.visit("GET", "/help/suggest?q=zzz", nil, "198.51.100.13")
	}
	if each := time.Since(took) / 20; each > 100*time.Millisecond {
		t.Errorf("a suggestion over 200 articles took %v", each)
	}
}

// A mail whose sender is no address, or an address with a name around it, never stops the
// mailbox: the mail after it is read. A mail with no address is no one's: never a contact who
// has no email.
func TestAMalformedSenderStopsNothing(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	c.mailbox("support@northwind.example", "Support")
	zoe := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"first_name": "Zoe", "last_name": "Noemail"}})
	for i, from := range []string{"<>", "nobody", "a@", "Dana Reyes <dana@acme.example>", ""} {
		c.e.StandIn.Deliver("support@northwind.example", engine.Message{ID: fmt.Sprintf("<p%d@x.example>", i), From: from, Subject: fmt.Sprintf("Odd %d", i), Text: "x"})
	}
	c.e.StandIn.Deliver("support@northwind.example", engine.Message{ID: "<long@x.example>", From: "long@x.example", Name: strings.Repeat("x", 5000) + " y", Subject: "Long name", Text: "x",
		Files: []engine.Attachment{engine.Carried("invoice‮gpj.exe", []byte("MZ"))}})
	c.e.StandIn.Deliver("support@northwind.example", engine.Message{ID: "<huge@x.example>", From: "huge@x.example", Subject: "Huge", Text: strings.Repeat("words ", 200000)})
	c.e.StandIn.Deliver("support@northwind.example", engine.Message{ID: "<after@acme.example>", From: "kim@kim.example", Subject: "After", Text: "Fine."})
	c.work()
	c.caseOf("After")
	if n := c.count(`SELECT count(*) FROM file WHERE name LIKE '%' || char(0x202e) || '%'`); n != 0 {
		t.Error("a file's name keeps a character that turns its words around: invoice.exe shows as invoiceexe.jpg")
	}
	if got := c.caseOf("Odd 3"); got["contact_id"] == nil {
		t.Errorf("a sender written with a name was not taken for who they are: %v", got)
	}
	if n := c.count(`SELECT count(*) FROM support_case WHERE contact_id = ?`, zoe["id"]); n != 0 {
		t.Errorf("%d mails with no address became Zoe's", n)
	}
}
