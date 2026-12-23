package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	base "github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/mailtest"
)

// What becomes of a letter after Send, and of mail from people nobody knows yet: a reminder set on
// an answer, a letter that couldn't go, a business address added after its filter, a form's mail.
func TestAfterALetterIsSent(t *testing.T) {
	ada := signed{ID: "7d1e0b42", Name: "Ada Pine", Email: "ada.pine@gmail.com", Owner: true}
	const own = "ada@pine.example"
	c := start(t)
	c.roster(ada)
	host, err := mailtest.New(t.TempDir(), ada.Email, "practice only", true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(host.Close)
	host.Aliases = []string{own}
	c.e.Hosts = host.Stands("imap.gmail.com", "smtp.gmail.com")
	form := map[string]any{"address": ada.Email, "mailbox": "personal", "password": "practice only", "imap": "imap.gmail.com", "smtp": "smtp.gmail.com"}
	arrive := func(id, from, to, more string) {
		host.Arrive(fmt.Sprintf("From: %s\nTo: %s\nSubject: %s\nMessage-ID: <%s@shop.example>\n%s\n%s\n", from, to, id, id, more, id), time.Now())
	}
	kept := func(id string) int { return c.count(`SELECT count(*) FROM item WHERE body = ?`, id) }
	rung := func(kind string) int {
		return c.count(`SELECT count(*) FROM notification WHERE kind = ? AND read_at IS NULL`, kind)
	}
	mail := func(record any, body string) map[string]any {
		line := c.get(ada, "GET", fmt.Sprintf("/api/records/lead/%v/timeline?kinds=email", record), nil)
		var found map[string]any
		var look func(v any)
		look = func(v any) {
			switch v := v.(type) {
			case map[string]any:
				if m, ok := v["mail"].(map[string]any); ok && v["body"] == body {
					found = m
				}
				for _, x := range v {
					look(x)
				}
			case []any:
				for _, x := range v {
					look(x)
				}
			}
		}
		look(line)
		if found == nil {
			t.Fatalf("%q is not on the record", body)
		}
		return found
	}
	c.get(ada, "POST", "/api/connections/password", form)
	c.sync()

	// Only business: the address added after the filter is what the filter is for.
	box := c.count(`SELECT id FROM mailbox`)
	c.ask(ada, "PUT", fmt.Sprintf("/api/capture/mailboxes/%d", box), map[string]any{"only": []string{}})
	c.ask(ada, "POST", fmt.Sprintf("/api/mailboxes/%d/addresses", box), map[string]any{"address": own, "name": "Ada"})
	arrive("bench", "Lee Park <lee@park.example>", own, "")
	arrive("lunch", "mum@home.example", ada.Email, "")
	arrive("form", "Pine website <no-reply@squareforms.example>", own, "Reply-To: rosa@diaz.example\nAuto-Submitted: auto-generated\n")
	arrive("away", "no-reply@squareforms.example", own, "Reply-To: tom@diaz.example\nAuto-Submitted: auto-replied\n")
	c.sync()
	if got := fmt.Sprint(kept("bench"), kept("lunch"), kept("form"), kept("away"), rung("stranger")); got != "1 0 1 0 2" {
		t.Errorf("kept of a customer, a relative, a form and a machine's answer, and rung: %s", got)
	}

	// A reminder on an answer, which is on its lead already.
	carol := c.get(ada, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"last_name": "Reed", "company": "Reed Shelves", "email": "carol@shop.example"}})["id"]
	arrive("shelves", "Carol Reed <carol@shop.example>", own, "")
	c.sync()
	first := c.count(`SELECT id FROM item WHERE body = 'shelves'`)
	answer := func(body string) int {
		c.get(ada, "POST", "/api/mail/send", map[string]any{"record_id": carol, "subject": "Shelves", "body": body, "reply_to": first, "remind_days": 3})
		return c.count(`SELECT id FROM item WHERE body = ?`, body)
	}
	due := func(item int, read time.Duration) string {
		c.DB.Exec(`UPDATE mailbox SET synced_at = ?`, time.Now().Add(-read).UTC().Format(base.Stamp))
		for range 2 {
			c.DB.Exec(`UPDATE job SET run_at = ? WHERE kind = 'chase' AND about = ?`, time.Now().Add(-time.Second).UTC().Format(base.Stamp), fmt.Sprint(item))
			if err := c.e.WorkOn(t.Context(), int64(c.count(`SELECT coalesce(max(id), 0) FROM job WHERE kind = 'chase' AND about = ?`, fmt.Sprint(item)))); err != nil {
				t.Fatal(err)
			}
		}
		var said string
		c.DB.QueryRow(`SELECT coalesce(group_concat(t.subject || ' ' || (t.who_id IS ?)), '') FROM task t`, carol).Scan(&said)
		c.DB.Exec(`DELETE FROM task`)
		return said
	}
	one := answer("Two weeks")
	if at := mail(carol, "Two weeks")["remind_at"]; at == nil {
		t.Error("the thread doesn't say when a reminder comes")
	}
	if said := due(one, time.Minute); said != "Follow up with Carol Reed: no answer yet 1" {
		t.Errorf("a reminder on an answer: %q", said)
	}
	if said := due(answer("Three weeks"), 48*time.Hour); !strings.Contains(said, "couldn’t be read") {
		t.Errorf("a reminder while the mailbox isn't read: %q", said)
	}
	two := answer("Four weeks")
	c.ask(ada, "DELETE", fmt.Sprintf("/api/mail/%d/reminder", two), nil)
	if said := due(two, time.Minute); said != "" || mail(carol, "Four weeks")["remind_at"] != nil {
		t.Errorf("a reminder taken back came: %q", said)
	}
	later := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	c.get(ada, "POST", "/api/mail/send", map[string]any{"record_id": carol, "subject": "Shelves", "body": "Later on", "reply_to": first, "send_at": later})
	if back := c.get(ada, "DELETE", fmt.Sprintf("/api/mail/%d", c.count(`SELECT id FROM item WHERE body = 'Later on'`)), nil); back["record_id"] != carol {
		t.Errorf("an answer taken back was on %v", back["record_id"])
	}

	// A letter that can't go is told, and goes again.
	c.sync()
	c.get(ada, "POST", "/api/mail/send", map[string]any{"record_id": carol, "to": []string{"nobody@shop.example"}, "subject": "Oak", "body": "To nobody"})
	c.sync()
	lost := c.count(`SELECT id FROM item WHERE body = 'To nobody'`)
	if m := mail(carol, "To nobody"); m["delivery"] != "failed" || m["again"] != true || rung("unsent") != 1 {
		t.Errorf("a letter refused: %v, rung %d", m, rung("unsent"))
	}
	c.DB.Exec(`UPDATE outbox SET to_addresses = '["carol@shop.example"]' WHERE item_id = ?`, lost)
	c.ask(ada, "POST", fmt.Sprintf("/api/mail/%d/again", lost), nil)
	c.sync()
	if m := mail(carol, "To nobody"); m["delivery"] != "sent" || rung("unsent") != 0 {
		t.Errorf("sent again: %v", m)
	}
	host.Change("another")
	c.get(ada, "POST", "/api/mail/send", map[string]any{"record_id": carol, "subject": "Oak", "body": "Waits"})
	c.sync()
	if m := mail(carol, "Waits"); m["delivery"] != "waiting" || !strings.Contains(fmt.Sprint(m["error"]), "connected again") {
		t.Errorf("a letter whose mailbox needs its password: %v", m)
	}
	form["password"] = "another"
	c.get(ada, "POST", "/api/connections/password", form)
	c.sync()
	if m := mail(carol, "Waits"); m["delivery"] != "sent" {
		t.Errorf("connected again, it is %v", m)
	}
	letters := host.Letters()
	if from := letters[len(letters)-1].Header("From"); !strings.Contains(from, own) {
		t.Errorf("connected again, letters go from %s", from)
	}

	// One that waited more than a day asks before it goes.
	host.Change("a third")
	c.get(ada, "POST", "/api/mail/send", map[string]any{"record_id": carol, "subject": "Oak", "body": "Too late"})
	c.sync()
	c.DB.Exec(`UPDATE outbox SET send_at = ? WHERE state = 'waiting'`, time.Now().Add(-25*time.Hour).UTC().Format(base.Stamp))
	form["password"] = "a third"
	c.get(ada, "POST", "/api/connections/password", form)
	c.sync()
	if m := mail(carol, "Too late"); m["delivery"] != "failed" || m["again"] != true || rung("unsent") != 1 {
		t.Errorf("a letter a day late: %v, rung %d", m, rung("unsent"))
	}
	c.ask(ada, "POST", fmt.Sprintf("/api/mail/%d/again", c.count(`SELECT id FROM item WHERE body = 'Too late'`)), nil)
	c.sync()
	if m := mail(carol, "Too late"); m["delivery"] != "sent" {
		t.Errorf("sent after all, it is %v", m)
	}
}
