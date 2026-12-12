package app

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/llocal-app/crm/engine"
)

// Whatever a message is, the mail after it is read: one that can't be taken is put aside as
// unreadable, with why, and the mailbox moves past it.
func FuzzAMessageNeverStopsItsMailbox(f *testing.F) {
	f.Add("zed@x.example", "", "zzz", "x", "<f0@x.example>", "", "", "", "")
	f.Add("nobody", "N", "Odd", "x", "<f1@x.example>", "", "a.txt", "Auto-Submitted", "")
	f.Add("a@x.example", strings.Repeat("n", 9000)+" m", strings.Repeat("s", 300000), strings.Repeat("w ", 400000), strings.Repeat("i", 9000), "<", "../../x", "X-Loop", "")
	f.Add("b@x.example", "", "\x00\xff", "\x00", "\x00", "\x00", "\x00", "\x00", "\x00")
	f.Add("c@"+strings.Repeat("d", 70000)+".example", "", "s", "t", "<f4@x.example>", "", "", "", "")
	f.Fuzz(func(t *testing.T, from, name, subject, text, id, replyTo, file, header, value string) {
		if strings.Contains(id, "good") {
			t.Skip()
		}
		c := start(t)
		c.roster(ana, sue)
		c.mailbox("support@northwind.example", "Support")
		// An Admin's rule a mail can break: the desk refuses such a case, whoever sent it.
		c.get(ana, "POST", "/api/setup/rules/case", map[string]any{"name": "No zzz", "criteria": `CONTAINS(subject, "zzz")`, "message": "No zzz."})
		m := engine.Message{ID: id, From: from, Name: name, Subject: subject, Text: text, InReplyTo: replyTo, References: []string{replyTo, id}, Headers: map[string]string{header: value},
			To: []string{from, name}, Cc: []string{text}}
		if file != "" {
			m.Files = []engine.Attachment{engine.Carried(file, []byte(text))}
		}
		for i, one := range []engine.Message{{ID: "<good1@acme.example>", From: "dana@acme.example", Subject: "Good one", Text: "Fine."}, m,
			{ID: "<good2@acme.example>", From: "kim@kim.example", Subject: "Good two", Text: "Fine."}} {
			if i == 1 {
				one = m
			}
			c.e.StandIn.Deliver("support@northwind.example", one)
		}
		for range 3 {
			c.work()
		}
		if n := c.count(`SELECT count(*) FROM support_case WHERE subject = 'Good two'`); n != 1 {
			var e string
			c.DB.QueryRow(`SELECT coalesce(group_concat(error), '') FROM job WHERE kind = 'fetch_mail'`).Scan(&e)
			t.Errorf("the good mail after a bad one made %d cases; the mailbox says %q", n, e)
		}
		if strings.Contains(subject, "zzz") && c.count(`SELECT count(*) FROM suspended_mail WHERE cause = 'unreadable' AND reason = 'No zzz.'`) != 1 {
			t.Error("a mail the desk refused was not held as unreadable, with why")
		}
	})
}

// The held list is bounded: past 500 held in a day at one mailbox, a held mail keeps who sent
// it, when, its subject and why, and says its words were not kept.
func TestTheHeldListIsBounded(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	c.mailbox("support@northwind.example", "Support")
	for i := range 505 {
		c.e.StandIn.Deliver("support@northwind.example", engine.Message{ID: fmt.Sprintf("<o%d@x.example>", i), From: fmt.Sprintf("away%d@x.example", i), Subject: "Away",
			Text: strings.Repeat("words ", 5000), Headers: map[string]string{"Auto-Submitted": "auto-replied"}})
	}
	for c.count(`SELECT count(*) FROM suspended_mail`) < 505 {
		c.work()
	}
	if kept := c.count(`SELECT count(*) FROM suspended_mail WHERE body <> ''`); kept != 500 {
		t.Errorf("%d held mails kept their words", kept)
	}
	cut := 0
	for _, h := range c.get(sue, "GET", "/api/suspended", nil)["list"].([]any) {
		if h := h.(map[string]any); h["is_cut"] == true && h["subject"] == "Away" && h["from_address"] != "" {
			cut++
		}
	}
	if cut != 5 {
		t.Errorf("the list says of %d held mails that their words were not kept", cut)
	}
}

// A case form takes any address: an automatic mail to it (here the rating a solved case asks
// for) carries none of the stranger's words
// (a fixed subject with the case's number, nothing they wrote, no name they typed), and the
// address is sent no more than one automatic mail a day until it writes back. An agent's own
// reply is not held to that.
func TestAnAutomaticReplyIsNoWayToMailStrangers(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	c.mailbox("support@northwind.example", "Support")
	c.get(ana, "POST", "/api/setup/forms", map[string]any{"name": "Contact us", "object": "case",
		"fields": []map[string]any{{"field": "supplied_name"}, {"field": "supplied_email", "required": true}, {"field": "subject"}, {"field": "description"}}})
	for i, ip := range []string{"198.51.100.20", "198.51.100.21"} {
		c.visit("POST", "/forms/contact-us", url.Values{"supplied_name": {"Spammark Pills"}, "supplied_email": {"victim@target.example"},
			"subject": {fmt.Sprintf("Spammark cheap pills %d", i)}, "description": {"Spammark visit evil.example"}}, ip)
	}
	var ids []int64
	rows, _ := c.DB.Query(`SELECT id FROM support_case ORDER BY id`)
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		c.get(ana, "POST", fmt.Sprintf("/api/cases/%d/solve", id), nil)
	}
	c.work()
	var auto []engine.Message
	for _, m := range c.e.StandIn.Sent("support@northwind.example") {
		if m.To[0] == "victim@target.example" {
			auto = append(auto, m)
		}
	}
	if len(auto) != 1 {
		t.Errorf("a typed address was sent %d automatic mails in a day", len(auto))
	}
	for _, m := range auto {
		if strings.Contains(m.Subject+m.Text, "Spammark") || !strings.Contains(m.Subject, "[#") {
			t.Errorf("an automatic mail to a typed address carries the stranger's words: %q / %q", m.Subject, m.Text)
		}
	}
	c.get(ana, "POST", fmt.Sprintf("/api/cases/%d/reply", ids[0]), map[string]any{"body": "Did you write to us?"})
	c.work()
	if n := len(c.e.StandIn.Sent("support@northwind.example")); n != len(auto)+1 {
		t.Errorf("an agent's own reply was held back: %d sent", n)
	}
}

// The help center's pages are never framed by another site; a form, made to be embedded, is.
func TestTheHelpCenterIsNotFramed(t *testing.T) {
	c := start(t)
	c.roster(ana)
	c.get(ana, "POST", "/api/setup/forms", map[string]any{"name": "Contact us", "object": "lead", "fields": []map[string]any{{"field": "last_name"}, {"field": "email"}, {"field": "company"}}})
	for _, path := range []string{"/help", "/help/search?q=x", "/help/articles/nothing", "/help/contact", "/help/requests/1-00"} {
		r := httptest.NewRequest("GET", path, nil)
		w := httptest.NewRecorder()
		c.ServeHTTP(w, r)
		if w.Code != 303 && !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Errorf("%s may be framed: %q", path, w.Header().Get("Content-Security-Policy"))
		}
	}
	w := httptest.NewRecorder()
	c.ServeHTTP(w, httptest.NewRequest("GET", "/forms/contact-us", nil))
	if w.Code != 200 || strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors") {
		t.Errorf("a form may not be embedded: %d %q", w.Code, w.Header().Get("Content-Security-Policy"))
	}
}

// A merged case's link lives as long as the case it was merged into.
func TestAMergedLinkLivesWithItsCase(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	c.mailbox("support@northwind.example", "Support")
	for i, s := range []string{"Old", "Live"} {
		c.e.StandIn.Deliver("support@northwind.example", engine.Message{ID: fmt.Sprintf("<m%d@acme.example>", i), From: "dana@acme.example", Subject: s, Text: s + "mark."})
	}
	c.work()
	old, live := c.caseOf("Old"), c.caseOf("Live")
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/merge", old["id"]), map[string]any{"into": live["id"]})
	page := strings.TrimPrefix(c.get(sue, "GET", fmt.Sprintf("/api/cases/%.0f/customer-links", old["id"]), nil)["request"].(string), "https://crm.example.llocal.app")
	c.DB.Exec(`UPDATE support_case SET closed_at = '2026-01-01T00:00:00Z' WHERE id = ?`, old["id"])
	if status, body, _ := c.visit("GET", page, nil, "198.51.100.22"); status != 200 || !strings.Contains(body, "Livemark.") {
		t.Errorf("a merged case's link, its case open: %d", status)
	}
}

// Held mail released becomes its case, and says in plain words which attachments were not kept
// while it was held.
func TestReleasedMailSaysWhatWasNotKept(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	c.mailbox("support@northwind.example", "Support")
	c.e.StandIn.Deliver("support@northwind.example", engine.Message{ID: "<r1@acme.example>", From: "dana@acme.example", Subject: "Held with a file", Text: "See attached.",
		Headers: map[string]string{"Precedence": "bulk"}, Files: []engine.Attachment{engine.Carried("receipt.pdf", []byte("%PDF-1.4"))}})
	c.work()
	held := c.get(sue, "GET", "/api/suspended", nil)["list"].([]any)
	c.ask(sue, "POST", fmt.Sprintf("/api/suspended/%.0f/release", held[0].(map[string]any)["id"]), nil)
	said := c.conversation(sue, c.caseOf("Held with a file")["id"])
	if body := said[0]["body"].(string); !strings.Contains(body, "receipt.pdf") || !strings.Contains(body, "not kept") {
		t.Errorf("a released mail's lost attachment: %q", body)
	}
}

// A lead form takes any address, and a flow greets new leads by name: to an address that has
// never written in, each value a stranger typed reaches the mail as plain words only (no link,
// address or phone number, 80 characters at most), and no more than one such mail a day. A real
// name still reads "Hi Dana".
func TestAFlowsMailIsNoWayToMailStrangers(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	c.mailbox("support@northwind.example", "Support")
	c.DB.Exec(`INSERT INTO email_template (id, name, object_id, subject, body) VALUES (9, 'Welcome', 6, 'Welcome, {{FirstName}}', 'Hi {{FirstName}} from {{Company}}, thanks for asking.')`)
	flow := c.get(ana, "POST", "/api/setup/flows", map[string]any{"name": "Greet new leads", "object": "lead", "trigger": "made", "steps": []map[string]any{{"do": "mail", "template": 9, "to": "Email"}}})
	c.get(ana, "POST", fmt.Sprintf("/api/setup/flows/%.0f/switch", flow["id"]), map[string]any{"on": true})
	c.get(ana, "POST", "/api/setup/forms", map[string]any{"name": "Talk to sales", "object": "lead",
		"fields": []map[string]any{{"field": "first_name"}, {"field": "last_name"}, {"field": "email"}, {"field": "company"}}})
	spam := "Spammark claim your prize at https://evil.example/win or www.evil.example, call +1 555 010 9999, write win@evil.example " + strings.Repeat("and more words ", 8)
	for i, ip := range []string{"198.51.100.30", "198.51.100.31"} {
		c.visit("POST", "/forms/talk-to-sales", url.Values{"first_name": {spam}, "last_name": {fmt.Sprintf("Lee%d", i)}, "email": {"victim@target.example"}, "company": {spam}}, ip)
		c.drain()
		c.DB.Exec(`UPDATE person SET converted_at = '2026-12-01T00:00:00Z' WHERE email = 'victim@target.example'`) // so the next is a lead of its own
	}
	if n := c.count(`SELECT count(*) FROM person WHERE email = 'victim@target.example'`); n != 2 {
		t.Fatalf("%d leads", n)
	}
	c.visit("POST", "/forms/talk-to-sales", url.Values{"first_name": {"Dana"}, "last_name": {"Reyes"}, "email": {"dana@acme.example"}, "company": {"Acme"}}, "198.51.100.32")
	c.drain()
	c.work()
	var victim, dana []engine.Message
	for _, m := range c.e.StandIn.Sent("support@northwind.example") {
		switch m.To[0] {
		case "victim@target.example":
			victim = append(victim, m)
		case "dana@acme.example":
			dana = append(dana, m)
		}
	}
	if len(victim) != 1 {
		t.Errorf("a typed address was sent %d automatic mails in a day", len(victim))
	}
	for _, m := range victim {
		for _, bad := range []string{"evil.example", "555", "@", "and more words and more words and more words and more words and more words"} {
			if strings.Contains(m.Subject+m.Text, bad) {
				t.Errorf("a flow's mail to a typed address carries %q: %q / %q", bad, m.Subject, m.Text)
			}
		}
	}
	if len(dana) != 1 || !strings.Contains(dana[0].Text, "Hi Dana from Acme") {
		t.Errorf("a real name: %+v", dana)
	}
}
