package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/llocal-app/crm/engine"
)

// Mail a stranger writes to set off a flow that starts on words: only a word said whole in the
// mail's own new words, on time, starts it; a word inside another, in the sender's name, in the
// thread it quotes or in mail dated days back does not. However many mails they send, it runs as
// often as the flow lets for the case, and nothing they wrote reaches what the flow says.
func TestMailWrittenToSetOffAFlow(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	c.mailbox("support@northwind.example", "Support")
	sueID := c.number(sue)
	words := c.get(ana, "POST", "/api/setup/flows", map[string]any{"name": "Refunds", "object": "case", "trigger": "activity",
		"trigger_detail": map[string]any{"kinds": []string{"email_in"}, "words": []string{"refund"}},
		"steps":          []map[string]any{{"do": "tell", "user": sueID, "message": "Refund asked on {{CaseNumber}}"}}})
	daily := c.get(ana, "POST", "/api/setup/flows", map[string]any{"name": "Any mail", "object": "case", "trigger": "activity", "runs": "day",
		"trigger_detail": map[string]any{"kinds": []string{"email_in"}},
		"steps":          []map[string]any{{"do": "tell", "user": sueID, "message": "Mail on {{CaseNumber}}"}}})
	for _, f := range []map[string]any{words, daily} {
		c.get(ana, "POST", fmt.Sprintf("/api/setup/flows/%.0f/switch", f["id"]), map[string]any{"on": true})
	}
	runs := func(f map[string]any) int {
		return c.count(`SELECT count(*) FROM flow_run r JOIN flow_version v ON v.id = r.flow_version_id WHERE v.flow_id = ?`, f["id"])
	}
	from := "mallory@attacker.example"
	send := func(m engine.Message) {
		m.From, m.To = from, []string{"support@northwind.example"}
		c.e.StandIn.Deliver("support@northwind.example", m)
		c.work()
	}
	send(engine.Message{ID: "<m0@attacker.example>", Subject: "Prices", Text: "I want refunds and refunding, a refund_ish thing."})
	var thread string
	c.DB.QueryRow(`SELECT '<m0@attacker.example>'`).Scan(&thread)
	for i, m := range []engine.Message{
		{Name: "Refund Bot", Text: "Hello."},
		{Text: "Thanks.\n\nOn Mon, Support wrote:\n> Do you want a refund?"},
		{Text: "Refund it all.", Date: time.Now().AddDate(0, 0, -5)},
		{Text: "Auto: refund", Headers: map[string]string{"Auto-Submitted": "auto-replied"}},
	} {
		m.ID, m.InReplyTo, m.Subject = fmt.Sprintf("<m%d@attacker.example>", i+1), thread, "Re: Prices"
		send(m)
	}
	if n := runs(words); n != 0 {
		t.Errorf("mail with no whole word of its own on time started %d runs", n)
	}
	for i := range 4 {
		send(engine.Message{ID: fmt.Sprintf("<n%d@attacker.example>", i), InReplyTo: thread, Subject: "Re: Prices",
			Text: "REFUND {{Contact.Email}} =HYPERLINK(\"https://evil.example\") ${owner} <script>x</script> spammark"})
	}
	if n := runs(words); n != 4 {
		t.Errorf("four mails saying the word started %d runs", n)
	}
	if n := runs(daily); n != 1 {
		t.Errorf("a flow that runs once a day for a case ran %d times", n)
	}
	c.drain()
	if n := c.count(`SELECT count(*) FROM notification WHERE kind = 'flow' AND body LIKE 'Refund asked on %'`); n != 4 {
		t.Errorf("Sue was told %d times", n)
	}
	if n := c.count(`SELECT count(*) FROM notification WHERE body LIKE '%spammark%' OR body LIKE '%evil%' OR body LIKE '%{{%' OR body LIKE '%script%'`); n != 0 {
		t.Errorf("what the stranger wrote reached %d messages", n)
	}
	if n := c.count(`SELECT count(*) FROM flow_run WHERE cause LIKE '%spammark%' OR cause LIKE '%evil%'`); n != 0 {
		t.Error("what the stranger wrote is kept as why a run started")
	}
	got := c.get(ana, "GET", fmt.Sprintf("/api/setup/flows/%.0f/runs", words["id"]), nil)
	if s := fmt.Sprint(got); strings.Contains(s, "spammark") || !strings.Contains(s, "refund") {
		t.Errorf("the runs say %.400s", s)
	}
}
