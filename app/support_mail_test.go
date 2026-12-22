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
