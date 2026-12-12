package app

import (
	"fmt"
	"strings"
	"testing"
)

// A desk an agent from another one sits down at: a case is found by its number as they type
// it, a merge keeps the higher priority, a saved reply sets the status and gives the case to a
// person, and the words they bring lead to what does that job here.
func TestADeskAnAgentFromAnotherFinds(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	c.ask(ana, "PATCH", fmt.Sprintf("/api/setup/access/teams/%d", c.team("Support")), map[string]any{"objects": []string{"case", "contact"}})
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme"}})
	dana := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Reyes", "email": "dana@acme.example", "account_id": acme["id"]}})
	made := func(subject, priority string) map[string]any {
		return c.get(sue, "POST", "/api/records/case", map[string]any{"values": map[string]any{"subject": subject, "priority": priority, "contact_id": dana["id"]}})
	}
	invoice := made("Invoice shows the wrong tax rate", "Normal")
	n := strings.TrimLeft(fmt.Sprint(invoice["number"]), "0")

	// Its number, as 529 or #529, finds it, in "Search or go to" and in a list's search; the hit says its subject.
	for _, typed := range []string{n, "#" + n} {
		hits := c.get(sue, "GET", "/api/search?q="+strings.ReplaceAll(typed, "#", "%23"), nil)["records"].([]any)
		if len(hits) == 0 || hits[0].(map[string]any)["id"] != invoice["id"] || hits[0].(map[string]any)["title"] != "Invoice shows the wrong tax rate" {
			t.Errorf("%q finds %v", typed, hits)
		}
		if got := c.get(sue, "GET", "/api/records/case?q="+strings.ReplaceAll(typed, "#", "%23")+"&fields=subject", nil)["records"].([]any); len(got) != 1 || got[0].(map[string]any)["id"] != invoice["id"] {
			t.Errorf("a list of cases searched for %q: %v", typed, got)
		}
	}
	if hits := c.get(sue, "GET", "/api/search?q=invoice", nil)["records"].([]any); len(hits) == 0 || hits[0].(map[string]any)["title"] != "Invoice shows the wrong tax rate" {
		t.Errorf("a case found by its words is called by its subject: %v", hits)
	}

	// Folding an urgent case into a high one keeps it urgent, and the case's history says so.
	high, urgent := made("Walk-in cooler alarm", "High"), made("Walk-in freezer reads 20°F", "Urgent")
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/merge", urgent["id"]), map[string]any{"into": high["id"]})
	if kept := c.get(sue, "GET", fmt.Sprintf("/api/records/case/%.0f", high["id"]), nil); kept["priority"] != "Urgent" {
		t.Errorf("the case that stays is %v, not Urgent", kept["priority"])
	}
	if n := c.count(`SELECT count(*) FROM field_history h JOIN _field f ON f.id = h.field_id WHERE h.record_id = ? AND f.name = 'priority' AND h.new_value = 'Urgent'`, int64(high["id"].(float64))); n != 1 {
		t.Errorf("the raised priority is in the history %d times", n)
	}
	// And a low one folded into a high one leaves it high.
	low := made("Shelf clips", "Low")
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/merge", low["id"]), map[string]any{"into": invoice["id"]})
	if kept := c.get(sue, "GET", fmt.Sprintf("/api/records/case/%.0f", invoice["id"]), nil); kept["priority"] != "Normal" {
		t.Errorf("a low case folded in made it %v", kept["priority"])
	}

	// A saved reply that asks for the serial leaves the case Pending and gives it to Ana.
	var pending float64
	c.DB.QueryRow(`SELECT s.id FROM stage s JOIN pipeline p ON p.id = s.pipeline_id JOIN _object o ON o.id = p.object_id WHERE o.name = 'case' AND s.category = 'pending' ORDER BY s.position LIMIT 1`).Scan(&pending)
	macro := c.get(ana, "POST", "/api/macros", map[string]any{"name": "Ask for the serial", "whose": "everyone", "actions": []map[string]any{
		{"do": "text", "text": "Could you send the serial number?"}, {"do": "set", "values": map[string]any{"stage_id": pending}}, {"do": "assign", "user": c.number(ana)}}})
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/submit", invoice["id"]), map[string]any{"kind": "reply", "body": "Could you send the serial number?", "macro_id": macro["id"]})
	if done := c.get(ana, "GET", fmt.Sprintf("/api/records/case/%.0f", invoice["id"]), nil); done["stage_id.name"] != "Pending" || done["owner_id.name"] != "Ana Ortiz" {
		t.Errorf("the saved reply left the case %v, %v", done["stage_id.name"], done["owner_id.name"])
	}

	// The words a Zendesk agent brings lead to what does that job here, with a line saying so.
	for typed, want := range map[string]string{"macro": "page saved-replies Macros: saved replies", "ticket": "object case Tickets: cases", "views": "object case Views: the queue’s tabs",
		"sla": "object case SLA: each case’s promised times", "csat": "page reports Satisfaction:", "follow-up": "object case Follow-up:", "split": "object case Split:", "split ticket": "object case Split:", "split case": "object case Split:", "side conversation": "object case Side conversations are not here",
		"suspended tickets": "object case Suspended tickets: Held mail", "keyboard shortcuts": "page o/case Keyboard shortcuts:"} {
		places := c.get(sue, "GET", "/api/search?q="+strings.ReplaceAll(typed, " ", "+"), nil)["go"].([]any)
		if len(places) == 0 {
			t.Errorf("%q leads nowhere", typed)
			continue
		}
		p := places[0].(map[string]any)
		if got := fmt.Sprint(p["kind"], " ", p["name"], " ", p["says"]); !strings.HasPrefix(got, want) {
			t.Errorf("%q goes to %s, want %s", typed, got, want)
		}
	}
	for typed, want := range map[string]string{"trigger": "setup flows Triggers and automations", "automations": "setup flows Triggers and automations", "sla polic": "setup promises SLA policies"} {
		p := c.get(ana, "GET", "/api/search?q="+strings.ReplaceAll(typed, " ", "+"), nil)["go"].([]any)[0].(map[string]any)
		if got := fmt.Sprint(p["kind"], " ", p["name"], " ", p["says"]); !strings.HasPrefix(got, want) {
			t.Errorf("an Admin's %q goes to %s, want %s", typed, got, want)
		}
	}
}

// A second day at the desk: a case takes its customer's account, the queue says which promise
// its time is about, what a priority would do to the promises is said before it is changed,
// and a case handed to another team stays the agent's to read and find where the company lets
// everyone in support read every case.
func TestASecondDayAtTheDesk(t *testing.T) {
	c := start(t)
	c.roster(ana, sue, bea)
	for _, team := range []string{"Support", "Billing"} {
		c.ask(ana, "PATCH", fmt.Sprintf("/api/setup/access/teams/%d", c.team(team)), map[string]any{"objects": []string{"case", "contact"}})
	}
	c.get(ana, "POST", "/api/setup/sla", map[string]any{"name": "Urgent", "criteria": `ISPICKVAL(priority, "Urgent")`, "first_reply_minutes": 15, "resolution_minutes": 120, "position": 1})
	c.get(ana, "POST", "/api/setup/sla", map[string]any{"name": "Every case", "first_reply_minutes": 600, "resolution_minutes": 2400, "position": 2})
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme"}})
	dana := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Reyes", "email": "dana@acme.example", "account_id": acme["id"]}})

	// Picked by the contact alone, the case is filed under the contact's account.
	kase := c.get(sue, "POST", "/api/records/case", map[string]any{"values": map[string]any{"subject": "Invoice shows the wrong tax rate", "contact_id": dana["id"]}})
	if kase["account_id"] != acme["id"] || kase["account_id.name"] != "Acme" {
		t.Errorf("a case with a contact is filed under %v (%v)", kase["account_id"], kase["account_id.name"])
	}
	id := int64(kase["id"].(float64))

	// The queue says which promise its time counts.
	if row := c.get(sue, "GET", "/api/cases?view=mine", nil)["records"].([]any)[0].(map[string]any); row["clock_metric"] != "first_reply" {
		t.Errorf("the queue's time is about %v", row["clock_metric"])
	}

	// A merge's notes name each case as everyone writes its number, never with its padding.
	twin := c.get(sue, "POST", "/api/records/case", map[string]any{"values": map[string]any{"subject": "Invoice still wrong", "contact_id": dana["id"]}})
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/merge", twin["id"]), map[string]any{"into": kase["id"]})
	if said := c.text(`SELECT group_concat(i.body, '|') FROM item i JOIN support_case s ON s.conversation_id = i.conversation_id WHERE s.id = ? AND i.body LIKE '%merged%'`, id); said != "#"+strings.TrimLeft(fmt.Sprint(twin["number"]), "0")+" was merged into this case." {
		t.Errorf("the merge is told as %q", said)
	}

	// Urgent would bring the reply's promise to 15 minutes: said, and nothing changes.
	var would []map[string]any
	if c.writes(func() {
		for _, k := range c.get(sue, "GET", fmt.Sprintf("/api/cases/%d/clocks?priority=Urgent", id), nil)["list"].([]any) {
			would = append(would, k.(map[string]any))
		}
	}) {
		t.Error("saying what a priority would do wrote to the file")
	}
	if len(would) != 2 || would[0]["metric"] != "first_reply" || would[0]["target_minutes"] != float64(15) || would[1]["target_minutes"] != float64(120) {
		t.Errorf("urgent would make the promises %v", would)
	}
	if status, said, _ := c.ask(sue, "GET", fmt.Sprintf("/api/cases/%d/clocks?priority=Sometime", id), nil); status != 400 || said != "Sometime is not a value of the case's priority." {
		t.Errorf("a priority that is none: %d %s", status, said)
	}

	// With every case readable in support, a case handed to Billing is still Sue's to read and find, and no longer hers to change.
	if status, said, _ := c.ask(ana, "PATCH", "/api/setup/access/objects/case", map[string]any{"default_access": "read"}); status != 204 {
		t.Fatalf("every case readable: %d %s", status, said)
	}
	handed := c.get(sue, "POST", fmt.Sprintf("/api/cases/%d/submit", id), map[string]any{"kind": "note", "body": "Billing sets the tax rate.", "values": map[string]any{"owner_id": nil, "owner_team_id": c.team("Billing")}})
	if handed["case"] == nil || handed["case"].(map[string]any)["owner_team_id.name"] != "Billing" {
		t.Fatalf("handed to Billing, Sue reads %v", handed["case"])
	}
	n := strings.TrimLeft(fmt.Sprint(kase["number"]), "0")
	if hits := c.get(sue, "GET", "/api/search?q=%23"+n, nil)["records"].([]any); len(hits) == 0 || hits[0].(map[string]any)["id"] != kase["id"] {
		t.Errorf("#%s finds %v", n, hits)
	}
	if status, _, _ := c.ask(sue, "PATCH", fmt.Sprintf("/api/records/case/%d", id), map[string]any{"values": map[string]any{"priority": "High"}}); status != 403 && status != 404 {
		t.Errorf("Sue changed a case Billing has: %d", status)
	}
}
