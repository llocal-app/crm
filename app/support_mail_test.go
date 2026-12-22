package app

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// A support desk whose mailbox is a real provider's, which reads back what the mailbox sent
// beside what it was sent: Gmail lists it in its history, Graph keeps it in Sent Items.

// supportAt is a CRM whose support mailbox, support@northwind.example, is connected at a provider.
func supportAt(t *testing.T, kind string) (*crm, *fakeProvider) {
	c := start(t)
	c.roster(ana, sue, bea)
	f := newFake(t, kind, "support@northwind.example")
	c.e.Hosts = f.hosts()
	if kind == "google" {
		c.get(ana, "PUT", "/api/setup/connections/google", map[string]any{"client_file": googleClient})
	} else {
		c.get(ana, "PUT", "/api/setup/connections/microsoft", map[string]any{"tenant": "72f988bf-86f1-41af-91ab-2d7cd011db47", "client_id": "8e1f2c3a-4b5d-4e6f-8a9b-0c1d2e3f4a5b"})
		f.upload(c.get(ana, "GET", "/api/setup/connections", nil)["apps"].([]any)[1].(map[string]any)["certificate"].(string))
	}
	c.get(ana, "POST", "/api/setup/sla", map[string]any{"name": "Every case", "first_reply_minutes": 60, "next_reply_minutes": 60, "position": 1})
	if to := c.connect(ana, kind, "support", c.team("Support")); !strings.Contains(to, "connected=") {
		t.Fatalf("connecting the support mailbox went to %s", to)
	}
	c.work()
	return c, f
}

// mail puts a message in the provider's mailbox: one it received, or with label SENT, one it sent.
func (f *fakeProvider) mail(label, id, from, to, subject, text string, headers map[string]string) {
	h := map[string]string{"Message-ID": id, "From": from, "To": to, "Subject": subject}
	for k, v := range headers {
		h[k] = v
	}
	f.add(&fakeMessage{Date: time.Now(), Labels: []string{label}, Headers: h, Text: text})
}

// held is why each mail waiting in Held mail waits.
func (c *crm) held() []string {
	c.t.Helper()
	out := []string{}
	for _, m := range c.get(ana, "GET", "/api/suspended", nil)["list"].([]any) {
		out = append(out, m.(map[string]any)["cause"].(string)+": "+m.(map[string]any)["subject"].(string))
	}
	return out
}

func TestTheDesksOwnMailIsNotHeld(t *testing.T) {
	for _, kind := range []string{"google", "microsoft"} {
		t.Run(kind, func(t *testing.T) {
			c, f := supportAt(t, kind)
			f.mail("INBOX", "<q1@acme.example>", "Dana Reyes <dana@acme.example>", "support@northwind.example", "Oven won't light", "It clicks and goes out.", nil)
			c.work()
			kase := c.caseOf("Oven won't light")
			c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/submit", kase["id"]), map[string]any{"kind": "reply", "body": "Clean the igniter first.", "status": "solved"})
			c.work()
			if sent := f.sent(); len(sent) == 0 {
				t.Fatal("the reply never went")
			}
			if got := c.held(); len(got) != 0 {
				t.Errorf("the desk's own mail is held: %v", got)
			}
			said := c.conversation(sue, kase["id"])
			if len(said) != 2 || said[1]["kind"] != "reply" || said[1]["mail"] != "sent" {
				t.Errorf("the case's conversation: %v", said)
			}
			if got := c.caseOf("Oven won't light")["stage_id.name"]; got != "Solved" {
				t.Errorf("the case the desk solved is %v", got)
			}
			if n := c.count(`SELECT count(*) FROM support_case`); n != 1 {
				t.Errorf("%d cases, not one", n)
			}
		})
	}
}

// A reply a person writes in Gmail, not here, is the desk's: it is on the case as sent, meets
// its clocks and never opens it again. Mail to someone else, and Gmail's own automatic answer,
// are not the case's.
func TestAReplyWrittenInGmailIsTheDesks(t *testing.T) {
	c, f := supportAt(t, "google")
	const dana, us = "Dana Reyes <dana@acme.example>", "Support <support@northwind.example>"
	f.mail("INBOX", "<q1@acme.example>", dana, "support@northwind.example", "Oven won't light", "It clicks and goes out.", nil)
	c.work()
	kase := c.caseOf("Oven won't light")
	waiting := func(metric string) int {
		return c.count(`SELECT count(*) FROM sla_timer WHERE case_id = ? AND metric = ? AND met_at IS NULL`, int64(kase["id"].(float64)), metric)
	}
	f.mail("SENT", "<a0@mail.gmail.com>", us, "dana@acme.example", "Re: Oven won't light", "We are away until Monday.", map[string]string{"In-Reply-To": "<q1@acme.example>", "Auto-Submitted": "auto-replied"})
	f.mail("SENT", "<a1@mail.gmail.com>", us, "parts@supplier.example", "Fwd: Oven won't light", "Do you stock this igniter?", map[string]string{"In-Reply-To": "<q1@acme.example>"})
	f.mail("SENT", "<a2@mail.gmail.com>", us, "dana@acme.example", "Our summer hours", "We close at four in July.", nil)
	c.work()
	if said := c.conversation(sue, kase["id"]); len(said) != 1 || waiting("first_reply") != 1 {
		t.Errorf("mail that answers nobody on the case: %v, %d first reply clocks running", said, waiting("first_reply"))
	}
	f.mail("SENT", "<a3@mail.gmail.com>", us, "dana@acme.example", "Re: Oven won't light", "Clean the igniter first.\n\nOn Monday Dana wrote:\n> It clicks", map[string]string{"In-Reply-To": "<q1@acme.example>"})
	c.work()
	said := c.conversation(sue, kase["id"])
	if len(said) != 2 || said[1]["kind"] != "reply" || said[1]["mail"] != "sent" || said[1]["body"] != "Clean the igniter first." {
		t.Fatalf("the reply written in Gmail: %v", said)
	}
	if waiting("first_reply") != 0 || c.caseOf("Oven won't light")["stage_id.name"] != "Open" {
		t.Errorf("answered from Gmail, the case is %v with %d first reply clocks running", c.caseOf("Oven won't light")["stage_id.name"], waiting("first_reply"))
	}
	f.mail("INBOX", "<q2@acme.example>", dana, "support@northwind.example", "Re: Oven won't light", "Still nothing.", map[string]string{"In-Reply-To": "<a3@mail.gmail.com>"})
	c.work()
	if waiting("next_reply") != 1 || len(c.conversation(sue, kase["id"])) != 3 {
		t.Errorf("Dana's answer to it is not on the case, waiting on us")
	}
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/submit", kase["id"]), map[string]any{"status": "solved"})
	f.mail("SENT", "<a4@mail.gmail.com>", us, "dana@acme.example", "Re: Oven won't light", "A new igniter is on its way.", map[string]string{"In-Reply-To": "<q2@acme.example>"})
	c.work()
	if waiting("next_reply") != 0 || c.caseOf("Oven won't light")["stage_id.name"] != "Solved" {
		t.Errorf("our reply left the solved case %v with %d next reply clocks running", c.caseOf("Oven won't light")["stage_id.name"], waiting("next_reply"))
	}
	if got := c.held(); len(got) != 0 {
		t.Errorf("held: %v", got)
	}
	if n := c.count(`SELECT count(*) FROM person WHERE email = 'support@northwind.example'`) + c.count(`SELECT count(*) FROM support_case`); n != 1 {
		t.Errorf("our own mail made a contact or a case")
	}
}

// Our own words that arrive are still a loop, wherever they come from.
func TestARealLoopIsStillHeld(t *testing.T) {
	for _, kind := range []string{"google", "microsoft"} {
		t.Run(kind, func(t *testing.T) {
			c, f := supportAt(t, kind)
			c.mailbox("billing@northwind.example", "Billing")
			f.mail("INBOX", "<l1@relay.example>", "support@northwind.example", "support@northwind.example", "Back again", "We have your request.", nil)
			f.mail("INBOX", "<l2@relay.example>", "billing@northwind.example", "support@northwind.example", "From billing", "We have your request.", nil)
			c.work()
			got := c.held()
			slices.Sort(got)
			if !slices.Equal(got, []string{"loop: Back again", "loop: From billing"}) {
				t.Errorf("held: %v", got)
			}
			if n := c.count(`SELECT count(*) FROM support_case`); n != 0 {
				t.Errorf("a loop made %d cases", n)
			}
		})
	}
}

// disconnect ends the connection the CRM has.
func (c *crm) disconnect() {
	c.t.Helper()
	var id int64
	if err := c.DB.QueryRow(`SELECT id FROM connection WHERE state = 'connected'`).Scan(&id); err != nil {
		c.t.Fatal(err)
	}
	if status, said, _ := c.ask(ana, "DELETE", fmt.Sprintf("/api/connections/%d", id), nil); status != 204 {
		c.t.Fatalf("disconnecting: %d %s", status, said)
	}
}

// A person's own address, disconnected and connected again as a support mailbox, is one: its
// new mail makes its team's cases. What it kept while it was theirs stays theirs alone, what
// came in between is nobody's case, and the person has no way in to the desk's mail by it.
func TestAPersonsAddressBecomesASupportMailbox(t *testing.T) {
	c, f := google(t)
	c.roster(ana, ben, sue, bea)
	c.disconnect()
	f.account = "ben@northwind.example"
	if to := c.connect(ben, "google", "personal", nil); strings.Contains(to, "refused") {
		t.Fatalf("Ben connecting: %s", to)
	}
	dana := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Diaz", "email": "dana@acme.example"}})
	timeline := fmt.Sprintf("/api/records/contact/%.0f/timeline", dana["id"])
	c.sync()
	f.mail("INBOX", "<p1@acme.example>", "dana@acme.example", f.account, "Lunch", "Privatemark", nil)
	c.sync()
	if !strings.Contains(c.raw(ben, timeline), "Privatemark") || strings.Contains(c.raw(sue, timeline), "Privatemark") {
		t.Fatal("Ben's mail isn't his alone to begin with: the test proves nothing")
	}
	c.disconnect()
	f.mail("INBOX", "<p2@acme.example>", "dana@acme.example", f.account, "Dinner", "Betweenmark", nil)
	if to := c.connect(ana, "google", "support", c.team("Support")); strings.Contains(to, "refused") {
		t.Fatalf("connecting it as a support mailbox: %s", to)
	}
	c.work()
	if got := c.get(ana, "GET", "/api/setup/mailboxes", nil)["list"].([]any); len(got) != 1 || got[0].(map[string]any)["team_id.name"] != "Support" {
		t.Fatalf("the support mailboxes: %v", got)
	}
	f.mail("INBOX", "<p3@acme.example>", "dana@acme.example", f.account, "Oven won't light", "Deskmark", nil)
	c.work()
	if n := c.count(`SELECT count(*) FROM support_case`); n != 1 {
		t.Errorf("%d cases, not the one from the mail since", n)
	}
	kase := c.caseOf("Oven won't light")
	if kase["owner_team_id"] != float64(c.team("Support")) || kase["owner_id"] != nil {
		t.Errorf("its case is not its team's: %v", kase)
	}
	if said := c.raw(sue, timeline); strings.Contains(said, "Privatemark") || strings.Contains(said, "Betweenmark") {
		t.Error("the team reads mail from when the address was Ben's")
	}
	if said := c.raw(ben, timeline); !strings.Contains(said, "Privatemark") || strings.Contains(said, "Deskmark") {
		t.Error("Ben lost his own mail, or reads the desk's")
	}
	// Connected again as what it is, it goes on from where it was, for its team or the one picked.
	for _, again := range []struct{ to, now any }{{nil, "Support"}, {c.team("Billing"), "Billing"}} {
		c.disconnect()
		subject := fmt.Sprint("While away, now ", again.now)
		f.mail("INBOX", fmt.Sprintf("<w%v@acme.example>", again.now), "dana@acme.example", f.account, subject, "Still broken.", nil)
		c.connect(ana, "google", "support", again.to)
		c.work()
		if got := c.caseOf(subject); got["owner_team_id"] != float64(c.team(again.now.(string))) {
			t.Errorf("connected again, its cases go to %v, not %v", got["owner_team_id"], again.now)
		}
	}
}

// A person's sequences stop when the address they send from becomes a support mailbox, and say
// why: one under way, and one at its end whose last mail waits. That mail is taken back; a mail
// the person wrote still goes, and so does another person's sequence.
func TestSequencesStopWhenTheirAddressIsTheDesks(t *testing.T) {
	c, f := google(t)
	c.roster(ana, ben, sue, bea)
	people := map[string]any{}
	for _, name := range []string{"dana", "kim", "lee"} {
		people[name] = c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": name, "email": name + "@acme.example"}})["id"]
	}
	enrol := func(who signed, name string, waits ...int) {
		tpl := c.get(who, "POST", "/api/templates", map[string]any{"name": "For " + name, "subject": "Hello", "body": "Hello."})
		steps := []map[string]any{}
		for _, days := range waits {
			steps = append(steps, map[string]any{"kind": "mail", "email_template_id": tpl["id"], "wait_days": days})
		}
		seq := c.get(who, "POST", "/api/sequences", map[string]any{"name": "For " + name, "send_days": "0123456", "from_minute": 0, "to_minute": 1440, "steps": steps})
		if got := c.get(who, "POST", fmt.Sprintf("/api/sequences/%.0f/enrol", seq["id"]), map[string]any{"people": []any{people[name]}}); got["enrolled"] != float64(1) {
			t.Fatalf("enrolling %s: %v", name, got)
		}
	}
	enrol(ana, "dana", 0, 2, 2)
	enrol(ana, "kim", 1)
	c.sync()
	c.get(ana, "POST", "/api/mail/send", map[string]any{"record_id": people["kim"], "subject": "Lunch", "body": "On Monday?"})
	c.disconnect()
	f.account = "ben@northwind.example"
	c.connect(ben, "google", "personal", nil)
	enrol(ben, "lee", 1)
	c.disconnect()
	c.DB.Exec(`UPDATE enrolment SET next_at = ?`, time.Now().Add(-time.Minute).UTC().Format(time.RFC3339))
	c.sync()
	waiting := func(purpose string) int {
		return c.count(`SELECT count(*) FROM outbox WHERE state = 'waiting' AND purpose = ?`, purpose)
	}
	if len(f.sent()) != 1 || waiting("sequence") != 3 || waiting("message") != 1 {
		t.Fatalf("%d sent, %d of sequences and %d of Ana's waiting: the test proves nothing", len(f.sent()), waiting("sequence"), waiting("message"))
	}

	f.account = "ana@northwind.example"
	if to := c.connect(ana, "google", "support", c.team("Support")); strings.Contains(to, "refused") {
		t.Fatalf("connecting it as a support mailbox: %s", to)
	}
	for name, done := range map[string]float64{"dana": 1, "kim": 0} {
		got := c.get(ana, "GET", fmt.Sprintf("/api/records/contact/%.0f/enrolments", people[name]), nil)["list"].([]any)[0].(map[string]any)
		if got["state"] != "stopped" || got["stop_reason"] != "support_mailbox" || got["steps_done"] != done {
			t.Errorf("%s's sequence, on the record: %v", name, got)
		}
	}
	if n := c.count(`SELECT count(*) FROM enrolment WHERE state = 'stopped'`); n != 2 || waiting("sequence") != 1 || waiting("message") != 1 {
		t.Errorf("%d stopped, %d of sequences and %d of Ana's waiting", n, waiting("sequence"), waiting("message"))
	}
	past := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	c.DB.Exec(`UPDATE enrolment SET next_at = ? WHERE next_at IS NOT NULL`, past)
	c.DB.Exec(`UPDATE outbox SET send_at = ? WHERE state = 'waiting'`, past)
	c.sync()
	sent := []string{}
	for _, m := range f.sent() {
		sent = append(sent, m.Headers["Subject"]+" to "+m.Headers["To"])
	}
	if len(sent) != 2 || !strings.Contains(sent[1], "Lunch") {
		t.Errorf("sent from the address: %v", sent)
	}
}

// A support address that becomes a person's own makes no more cases of their mail, and what
// was held for its team is not shown to the others. No sequence sends from one, so none stops.
func TestASupportAddressBecomesAPersons(t *testing.T) {
	c, f := supportAt(t, "google")
	c.roster(ana, ben, sue, bea)
	f.mail("INBOX", "<s1@acme.example>", "dana@acme.example", f.account, "Out of office", "Heldmark", map[string]string{"Auto-Submitted": "auto-replied"})
	f.mail("INBOX", "<s2@acme.example>", "dana@acme.example", f.account, "Oven won't light", "It clicks.", nil)
	c.work()
	tpl := c.get(ana, "POST", "/api/templates", map[string]any{"name": "Hello", "subject": "Hello", "body": "Hello."})
	seq := c.get(ana, "POST", "/api/sequences", map[string]any{"name": "Intro", "steps": []map[string]any{{"kind": "mail", "email_template_id": tpl["id"]}}})
	if status, said, _ := c.ask(ana, "POST", fmt.Sprintf("/api/sequences/%.0f/enrol", seq["id"]), map[string]any{"people": []any{c.count(`SELECT max(id) FROM person`)}}); status != 409 {
		t.Errorf("a sequence from the support mailbox: %d %s", status, said)
	}
	c.disconnect()
	if to := c.connect(ben, "google", "personal", nil); strings.Contains(to, "refused") {
		t.Fatalf("Ben connecting: %s", to)
	}
	c.sync()
	f.mail("INBOX", "<s3@acme.example>", "dana@acme.example", f.account, "Lunch", "Privatemark", nil)
	c.work()
	c.sync()
	if n := c.count(`SELECT count(*) FROM support_case`); n != 1 {
		t.Errorf("Ben's own mail made %d cases", n-1)
	}
	if n := c.count(`SELECT count(*) FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.body = 'Privatemark' AND c.private_user_id = (SELECT id FROM _user WHERE email = ?)`, ben.Email); n != 1 {
		t.Error("Ben's own mail isn't kept as his alone")
	}
	if got := c.held(); len(got) != 1 {
		t.Errorf("held, as an Admin reads it: %v", got)
	}
	if strings.Contains(c.raw(bea, "/api/suspended"), "Heldmark") {
		t.Error("Bea, in another team, reads what was held for Support")
	}
}
