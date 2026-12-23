package app

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// One person with one Gmail that also writes as an address at a domain of their own, through that
// domain's relay: letters leave from the address the lead knows, answers find their thread whatever
// ids they name, the bell rings for a lead and not for a relative, and of strangers' mail only what
// is business is kept.
func TestOneGmailAndADomainOfOnesOwn(t *testing.T) {
	ada := signed{ID: "7d1e0b42", Name: "Ada Pine", Email: "ada.pine@gmail.com", Owner: true}
	const gmail, own = "ada.pine@gmail.com", "ada@pine.example"
	c := start(t)
	c.roster(ada)
	f := newFake(t, "google", gmail)
	f.writesAs = []map[string]any{{"sendAsEmail": "Ada@pine.example", "displayName": "Ada at Pine", "isDefault": true, "verificationStatus": "accepted"},
		{"sendAsEmail": "late@pine.example", "verificationStatus": "pending"}}
	c.e.Hosts = f.hosts()
	carol := c.get(ada, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"last_name": "Reed", "company": "Reed Shelves", "email": "carol@shop.example"}})["id"]
	dan := c.get(ada, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Mill", "email": "dan@mill.example"}})["id"]

	mail := func(from, to, text string, headers ...string) (id string) {
		id = "<" + strings.ReplaceAll(text, " ", ".") + "@else.example>"
		m := &fakeMessage{Date: time.Now(), Labels: []string{"INBOX"}, Text: text, Headers: map[string]string{"Message-ID": id, "From": from, "To": to, "Subject": "Shelves"}}
		for i := 0; i+1 < len(headers); i += 2 {
			switch headers[i] {
			case "thread":
				m.Thread = headers[i+1]
			case "label":
				m.Labels = append(m.Labels, headers[i+1])
			default:
				m.Headers[headers[i]] = headers[i+1]
			}
		}
		f.add(m)
		return id
	}
	var answer string
	kept := func(text string) int { return c.count(`SELECT count(*) FROM item WHERE body = ?`, text) }
	thread := func(text string) int {
		return c.count(`SELECT coalesce(max(conversation_id), 0) FROM item WHERE body = ?`, text)
	}
	item := func(text string) int { return c.count(`SELECT id FROM item WHERE body = ?`, text) }
	rung := func(kind string) int {
		return c.count(`SELECT count(*) FROM notification WHERE kind = ? AND read_at IS NULL`, kind)
	}
	write := func(record any, text string, more map[string]any) map[string]any {
		values := map[string]any{"record_id": record, "subject": "Shelves", "body": text}
		for k, v := range more {
			values[k] = v
		}
		return c.get(ada, "POST", "/api/mail/send", values)
	}

	mail("Carol Reed <carol@shop.example>", own, "From before")
	mail("Mum <mum@home.example>", gmail, "Sunday lunch")
	c.get(ada, "PUT", "/api/setup/connections/google", map[string]any{"client_file": googleClient})
	c.connect(ada, "google", "personal", nil)
	c.sync()
	conn := c.get(ada, "GET", "/api/connections", nil)["connections"].([]any)[0].(map[string]any)
	box := conn["mailboxes"].([]any)[0].(map[string]any)
	if got := fmt.Sprint(box["sends_as"]); got != fmt.Sprintf("[map[address:%s is_default:true name:Ada at Pine] map[address:%s is_default:false name:Ada Pine]]", own, gmail) {
		t.Errorf("what the mailbox writes as: %s", got)
	}
	if conn["expires_at"] != nil || kept("From before") != 1 || kept("Sunday lunch") != 1 || rung("wrote") != 0 {
		t.Errorf("after a first sync: expires %v, %d and %d kept, %d rung", conn["expires_at"], kept("From before"), kept("Sunday lunch"), rung("wrote"))
	}

	t.Run("from", func(t *testing.T) {
		mail("dan@mill.example", gmail, "To her Gmail")
		mail("dan@mill.example", own, "To her own")
		c.sync()
		for _, want := range []struct {
			ask  map[string]any
			from string
		}{{nil, own}, {map[string]any{"from": gmail}, gmail}, {map[string]any{"reply_to": item("To her Gmail")}, gmail}, {map[string]any{"reply_to": item("To her own")}, own}} {
			ask := map[string]any{"record_id": dan}
			for k, v := range want.ask {
				ask[k] = v
			}
			if d := c.get(ada, "POST", "/api/mail/draft", ask); d["from"] != want.from || len(d["writers"].([]any)) != 2 {
				t.Errorf("asked %v, a letter goes from %v", want.ask, d["from"])
			}
		}
		if status, said, fields := c.ask(ada, "POST", "/api/mail/draft", map[string]any{"record_id": dan, "from": "late@pine.example"}); status != 400 || fields != "from" {
			t.Errorf("written as an address not verified: %d %s", status, said)
		}
	})

	t.Run("threads", func(t *testing.T) {
		write(carol, "First to Carol", nil)
		write(dan, "First to Dan", map[string]any{"remind_days": 3})
		c.sync()
		sent := f.sent()
		if raw := string(sent[0].Raw); !strings.HasPrefix(raw, "From: \"Ada at Pine\" <"+own+">\r\n") {
			t.Errorf("the letter as it left: %s", raw)
		}
		named := sent[0].Headers["References"]
		if named == "" || named == sent[0].Headers["Message-ID"] {
			t.Fatalf("a first letter names itself as %q", named)
		}
		answer = mail("carol@shop.example", own, "Carol answers", "In-Reply-To", "<1@relay.example>", "References", named+" <1@relay.example>", "thread", "another")
		mail("dan@mill.example", own, "Dan answers", "In-Reply-To", "<2@relay.example>", "thread", sent[1].Thread)
		c.sync()
		if thread("Carol answers") != thread("First to Carol") || thread("Dan answers") != thread("First to Dan") {
			t.Error("an answer that names the relay's id is not in its thread")
		}
	})

	t.Run("bell", func(t *testing.T) {
		mail("carol@shop.example", own, "Carol again", "References", "<1@relay.example> "+answer)
		c.sync()
		if n := c.count(`SELECT count(*) FROM notification WHERE kind = 'wrote' AND record_id = ?`, carol); n != 1 {
			t.Errorf("Carol wrote twice in a thread: rung %d times", n)
		}
		c.ask(ada, "POST", "/api/notifications/read", nil)
		mail("carol@shop.example", own, "Carol once more", "References", answer)
		mail("Mum <mum@home.example>", gmail, "Bring cake")
		c.sync()
		if rung("wrote") != 1 {
			t.Errorf("a lead wrote after the bell was read, and a stranger: rung %d times", rung("wrote"))
		}
		write(carol, "Answered", map[string]any{"reply_to": item("Carol once more")})
		if rung("wrote") != 0 {
			t.Error("a thread answered still rings")
		}
	})

	t.Run("business", func(t *testing.T) {
		if kept("Bring cake") != 1 {
			t.Error("strangers' mail is not kept as it was before anyone chose")
		}
		choose := func(only any) {
			if status, said, _ := c.ask(ada, "PUT", fmt.Sprintf("/api/capture/mailboxes/%.0f", box["id"]), map[string]any{"only": only}); status != 204 {
				t.Fatalf("choosing %v: %d %s", only, status, said)
			}
		}
		choose([]string{"pine.example"})
		mail("Mum <mum@home.example>", gmail, "Bring wine")
		mail("dan@mill.example", gmail, "Dan to her Gmail")
		mail("Lee <lee@new.example>", own, "A stranger's question")
		mail("Pine forms <forms@pine.example>", gmail, "Vic asks", "Reply-To", "Vic Lane <vic@visitor.example>", "label", "CATEGORY_UPDATES", "thread", "forms")
		mail("no-reply@forms.example", own, "Una asks", "Reply-To", "una@visitor.example", "thread", "forms")
		mail("no-reply@news.example", own, "News", "Reply-To", "editor@news.example", "List-Id", "<news.example>")
		mail("carol@shop.example", own, "Carol as spam", "label", "SPAM")
		mail(gmail, "mum@home.example", "Dear Mum", "label", "SENT")
		mail(own, "dan@mill.example", "Answer me elsewhere", "Reply-To", "ada@elsewhere.example", "label", "SENT")
		c.sync()
		if n := c.count(`SELECT count(*) FROM item WHERE body = 'Answer me elsewhere' AND direction = 'out'`); n != 1 {
			t.Error("a letter of hers that has answers go elsewhere was taken for a form's")
		}
		for text, want := range map[string]int{"Dear Mum": 0, "Sunday lunch": 0, "Bring cake": 0, "Bring wine": 0, "Dan to her Gmail": 1, "A stranger's question": 1, "Vic asks": 1, "Una asks": 1, "News": 0, "Carol as spam": 0} {
			if kept(text) != want {
				t.Errorf("%q: %d kept", text, kept(text))
			}
		}
		choose(nil)
		c.sync()
		if kept("Bring cake") != 1 || kept("Bring wine") != 1 || kept("News") != 0 {
			t.Error("keeping it all again does not read back what was left out")
		}
		choose([]string{"pine.example"})
		from := map[string]any{}
		for _, one := range c.get(ada, "GET", "/api/unfiled", nil)["items"].([]any) {
			u := one.(map[string]any)
			from[u["address"].(string)] = u["id"]
		}
		if len(from) != 3 || from["vic@visitor.example"] == nil || from["una@visitor.example"] == nil {
			t.Fatalf("From outside: %v", from)
		}
		lead := c.get(ada, "POST", fmt.Sprintf("/api/unfiled/thread/%.0f", from["vic@visitor.example"]), map[string]any{"act": "lead"})
		if got := c.get(ada, "GET", fmt.Sprintf("/api/records/lead/%.0f", lead["record_id"]), nil); got["email"] != "vic@visitor.example" || got["name"] != "Vic Lane" {
			t.Errorf("a form's lead: %v", got)
		}
	})

	t.Run("flows", func(t *testing.T) {
		flow := c.get(ada, "POST", "/api/setup/flows", map[string]any{"name": "Mail in", "object": "contact", "trigger": "activity", "trigger_detail": map[string]any{"kinds": []string{"email_in"}},
			"steps": []map[string]any{{"do": "set", "values": map[string]any{"title": "Wrote"}}}})
		c.get(ada, "POST", fmt.Sprintf("/api/setup/flows/%.0f/switch", flow["id"]), map[string]any{"on": true})
		runs := func(text string) int {
			mail("dan@mill.example", own, text)
			c.sync()
			return c.count(`SELECT count(*) FROM flow_run`)
		}
		if n := runs("Heard"); n != 1 {
			t.Errorf("the only person's own mail set off %d runs", n)
		}
		c.roster(ada, ben)
		if n := runs("Not heard"); n != 1 {
			t.Errorf("with a colleague here, mail its person alone reads set off a flow")
		}
		c.roster(ada)
	})

	t.Run("reminder", func(t *testing.T) {
		write(carol, "No answer to this", map[string]any{"remind_days": 3})
		back := write(carol, "Taken back", map[string]any{"remind_days": 5, "from": gmail, "send_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)})
		if d := c.get(ada, "DELETE", fmt.Sprintf("/api/mail/%.0f", back["id"]), nil); d["remind_days"] != float64(5) || d["from"] != gmail {
			t.Errorf("taken back, a letter is %v", d)
		}
		c.sync()
		c.e.Now = func() time.Time { return time.Now().AddDate(0, 0, 6) }
		c.sync()
		c.e.Now = time.Now
		if n, on := c.count(`SELECT count(*) FROM task`), c.count(`SELECT count(*) FROM task WHERE who_id = ? AND subject LIKE 'Follow up with %'`, carol); n != 1 || on != 1 {
			t.Errorf("one letter had no answer: %d tasks, %d on its lead", n, on)
		}
	})

	t.Run("lost", func(t *testing.T) {
		write(dan, "Too late", map[string]any{"from": own, "send_at": time.Now().Add(time.Minute).UTC().Format(time.RFC3339)})
		f.mu.Lock()
		f.writesAs = nil
		f.mu.Unlock()
		c.sync()
		c.e.Now = func() time.Time { return time.Now().Add(2 * time.Minute) }
		c.sync()
		c.e.Now = time.Now
		if why := c.text(`SELECT state || ': ' || error FROM outbox WHERE body = 'Too late'`); !strings.HasPrefix(why, "failed: ") || !strings.Contains(why, own) {
			t.Errorf("a letter from an address taken away at Gmail: %s", why)
		}
		f.mu.Lock()
		f.revoked, f.lasts = true, 7*24*3600
		f.mu.Unlock()
		c.sync()
		c.sync()
		if rung("mailbox") != 1 {
			t.Errorf("a mailbox Google no longer opens: rung %d times", rung("mailbox"))
		}
		c.connect(ada, "google", "personal", nil)
		if rung("mailbox") != 0 {
			t.Error("a mailbox connected again still rings")
		}
		if ends := c.text(`SELECT expires_at FROM connection WHERE state = 'connected'`); ends[:10] != time.Now().UTC().AddDate(0, 0, 7).Format(time.DateOnly) {
			t.Errorf("Google said it holds a week: it ends %s", ends)
		}
	})
}
