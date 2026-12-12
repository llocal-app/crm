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

// A customer raises a second problem on an open case, and support splits it off: what they
// wrote about it moves to a new case of its own, files and all, for the same customer and
// account; the case keeps its start, and a line where each message stood; both say so in their
// history; each case's clocks count from what it holds now; a later mail answering either part
// joins that part; each case's page shows its own; nobody is mailed; and once the new case is
// written on, it stays.
func TestASecondProblemIsSplitIntoACaseOfItsOwn(t *testing.T) {
	c := start(t)
	c.roster(ana, sue, rep)
	c.mailbox("support@northwind.example", "Support")
	c.get(ana, "POST", "/api/setup/flows/3/switch", map[string]any{"on": true})
	c.get(ana, "POST", "/api/setup/sla", map[string]any{"name": "Every case", "first_reply_minutes": 60, "next_reply_minutes": 30, "resolution_minutes": 480, "warning_minutes": 15, "is_active": true})
	base := time.Now().UTC().Truncate(time.Minute).Add(48 * time.Hour)
	when := func(minutes int) string { return base.Add(time.Duration(minutes) * time.Minute).Format(time.RFC3339) }
	at := func(minutes int) {
		c.e.Now = func() time.Time { return base.Add(time.Duration(minutes) * time.Minute) }
	}
	defer func() { c.e.Now = time.Now }()
	deliver := func(m engine.Message) {
		c.e.StandIn.Deliver("support@northwind.example", m)
		c.work()
	}
	at(0)
	deliver(engine.Message{ID: "<o1@acme.example>", From: "dana@acme.example", Name: "Dana Reyes", Subject: "Oven door will not close", Text: "The oven door will not close since Monday."})
	id := c.caseOf("Oven door will not close")["id"].(float64)
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme Kitchens"}})["id"]
	oven := c.get(ana, "PATCH", fmt.Sprintf("/api/records/case/%.0f", id), map[string]any{"values": map[string]any{"account_id": acme}})
	at(5)
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/reply", id), map[string]any{"body": "A technician comes Thursday."})
	at(20)
	deliver(engine.Message{ID: "<o2@acme.example>", From: "dana@acme.example", InReplyTo: "<o1@acme.example>", Subject: "Re: Oven door will not close", Text: "Also, the ice machine in the bar leaks water.",
		Files: []engine.Attachment{engine.Carried("puddle.jpg", append([]byte("\xff\xd8\xff\xe0"), bytes.Repeat([]byte("p"), 500)...))}})
	at(25)
	deliver(engine.Message{ID: "<o3@acme.example>", From: "dana@acme.example", InReplyTo: "<o2@acme.example>", Subject: "Re: Oven door will not close", Text: "The leak is worse this morning."})
	said := c.conversation(sue, id)
	var opening, ice, worse float64
	for _, s := range said {
		switch s["body"] {
		case "The oven door will not close since Monday.":
			opening = s["id"].(float64)
		case "Also, the ice machine in the bar leaks water.":
			ice = s["id"].(float64)
		case "The leak is worse this morning.":
			worse = s["id"].(float64)
		}
	}
	if opening == 0 || ice == 0 || worse == 0 {
		t.Fatalf("the case before the split: %v", said)
	}
	mailed := len(c.e.StandIn.Sent("support@northwind.example"))

	// Someone who may not change the case splits nothing.
	if status, _, _ := c.ask(rep, "POST", fmt.Sprintf("/api/cases/%.0f/split", id), map[string]any{"item_ids": []float64{ice}}); status < 400 {
		t.Errorf("a rep split a case: %d", status)
	}
	// What is not the customer's own on this case is no message to take.
	if status, said, field := c.ask(sue, "POST", fmt.Sprintf("/api/cases/%.0f/split", id), map[string]any{"item_ids": []float64{ice, said[1]["id"].(float64)}}); status != 400 || field != "item_ids" {
		t.Errorf("a split of our own reply: %d %s %s", status, field, said)
	}

	at(30)
	made := c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/split", id), map[string]any{"item_ids": []float64{ice, worse}})
	split := made["id"].(float64)
	kase := c.get(sue, "GET", fmt.Sprintf("/api/records/case/%.0f", split), nil)
	if kase["number"] != made["number"] || kase["split_from_id"] != id || kase["contact_id"] != oven["contact_id"] || kase["account_id"] != acme || kase["subject"] != "Also, the ice machine in the bar leaks water." ||
		kase["owner_team_id"] != float64(c.team("Support")) || kase["owner_id"] != nil || kase["stage_id.name"] != "New" || kase["origin"] != "Email" {
		t.Errorf("the case the split made: %v", kase)
	}
	// The messages moved, the picture with its message; the case keeps its start, and a line where each stood.
	var bodies []string
	for _, s := range c.conversation(sue, split) {
		bodies = append(bodies, fmt.Sprint(s["kind"], ":", s["body"], ":", len(s["files"].([]any))))
	}
	if got := strings.Join(bodies, " | "); got != "customer:Also, the ice machine in the bar leaks water.:1 | customer:The leak is worse this morning.:0" {
		t.Errorf("the new case says: %s", got)
	}
	if n := c.count(`SELECT count(*) FROM file WHERE record_id = ? AND name = 'puddle.jpg'`, int64(split)); n != 1 {
		t.Errorf("the picture is on the new case %d times", n)
	}
	var kept []string
	for _, s := range c.conversation(sue, id) {
		line := fmt.Sprint(s["kind"], ":", s["body"])
		if to, ok := s["moved_to"].(map[string]any); ok {
			line = fmt.Sprint("moved:", to["id"] == split, ":", to["number"] == made["number"])
		}
		kept = append(kept, line)
	}
	if got := strings.Join(kept, " | "); !strings.HasPrefix(got, "customer:The oven door will not close since Monday. | reply:") || !strings.HasSuffix(got, "reply:A technician comes Thursday. | moved:true:true | moved:true:true") {
		t.Errorf("the case it was split from says: %s", got)
	}
	// Each says so in its history, who did it and when.
	for _, h := range []struct {
		on        float64
		old, said any
	}{{id, nil, fmt.Sprintf("%.0f %s", split, made["number"])}, {split, fmt.Sprintf("%.0f %s", id, oven["number"]), nil}} {
		found := false
		for _, p := range c.get(sue, "GET", fmt.Sprintf("/api/records/case/%.0f/history", h.on), nil)["list"].([]any) {
			p := p.(map[string]any)
			found = found || p["event"] == "split" && p["old_value"] == h.old && p["new_value"] == h.said && p["changed_by.name"] == "Sue Kim" && p["changed_at"] == when(30)
		}
		if !found {
			t.Errorf("case %.0f's history has no split by Sue at the moment it was made", h.on)
		}
	}
	// The new case's promises count from when the first of what it took came in; the case it left
	// no longer waits on a reply to what moved.
	clocks := func(kase float64) map[string]string {
		out := map[string]string{}
		for _, k := range c.get(sue, "GET", fmt.Sprintf("/api/cases/%.0f/clocks", kase), nil)["list"].([]any) {
			k := k.(map[string]any)
			if k["met_at"] == nil {
				out[k["metric"].(string)] = fmt.Sprint(k["started_at"], " ", k["due_at"])
			}
		}
		return out
	}
	if got := clocks(split); got["first_reply"] != when(20)+" "+when(80) || got["resolution"] != when(20)+" "+when(500) {
		t.Errorf("the new case's promises: %v", got)
	}
	if got := clocks(id); len(got) != 1 || got["resolution"] != when(0)+" "+when(480) {
		t.Errorf("the case split from still waits: %v", got)
	}
	if got := c.text(`SELECT customer_replied_at FROM support_case WHERE id = ?`, int64(id)); got != when(0) {
		t.Errorf("the case split from says its customer last wrote at %s", got)
	}
	// It mailed nobody, the ready-made reply to a new case among them.
	c.work()
	if n := len(c.e.StandIn.Sent("support@northwind.example")); n != mailed || c.count(`SELECT count(*) FROM item i JOIN support_case s ON s.conversation_id = i.conversation_id WHERE s.id = ? AND i.direction = 'out'`, int64(split)) != 0 {
		t.Errorf("the split mailed %d", n-mailed)
	}

	// A later mail answering a moved message joins the new case; one answering the rest, the case it left.
	at(40)
	deliver(engine.Message{ID: "<o4@acme.example>", From: "dana@acme.example", InReplyTo: "<o3@acme.example>", References: []string{"<o1@acme.example>", "<o2@acme.example>", "<o3@acme.example>"},
		Subject: "Re: Oven door will not close", Text: "The model number is IM-40."})
	deliver(engine.Message{ID: "<o5@acme.example>", From: "dana@acme.example", InReplyTo: "<o1@acme.example>", Subject: "Re: Oven door will not close", Text: "Thursday works."})
	last := func(kase float64) any { s := c.conversation(sue, kase); return s[len(s)-1]["body"] }
	if last(split) != "The model number is IM-40." || last(id) != "Thursday works." {
		t.Errorf("later mail landed: %v on the new case, %v on the other", last(split), last(id))
	}
	// Each case's page is its own.
	for page, want := range map[string][2]string{c.pageOf(id): {"Thursday works.", "ice machine"}, c.pageOf(split): {"IM-40", "oven door will not close"}} {
		if _, body, _ := c.visit("GET", page, nil, "198.51.100.9"); !strings.Contains(body, want[0]) || strings.Contains(strings.ToLower(body), want[1]) {
			t.Errorf("a page shows %q, or not %q: %.300s", want[1], want[0], body)
		}
	}
	// Written on, it stays.
	if status, said, _ := c.ask(sue, "POST", fmt.Sprintf("/api/cases/%.0f/split/undo", split), nil); status != 409 || !strings.Contains(said, "has been written on since the split") {
		t.Errorf("an undo of a case written on: %d %s", status, said)
	}
	if text, failed := c.call(sue, "undo_split", map[string]any{"id": split}); !failed || !strings.Contains(text, "Merge it back instead") {
		t.Errorf("an agent's undo of a case written on: %s", text)
	}
}

// Undo, while nobody has written on the new case, puts every message back where it stood and
// removes the new case outright: its conversation, its history, its line in the other's; the
// case it left waits again on what came back. A case's first message, taken, is copied: the
// case still reads from its start, and Undo takes only the copy away. An agent splits as the
// person does.
func TestASplitIsUndone(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	c.mailbox("support@northwind.example", "Support")
	c.get(ana, "POST", "/api/setup/sla", map[string]any{"name": "Every case", "first_reply_minutes": 60, "next_reply_minutes": 30, "is_active": true})
	base := time.Now().UTC().Truncate(time.Minute).Add(48 * time.Hour)
	when := func(minutes int) string { return base.Add(time.Duration(minutes) * time.Minute).Format(time.RFC3339) }
	at := func(minutes int) {
		c.e.Now = func() time.Time { return base.Add(time.Duration(minutes) * time.Minute) }
	}
	defer func() { c.e.Now = time.Now }()
	deliver := func(m engine.Message) {
		c.e.StandIn.Deliver("support@northwind.example", m)
		c.work()
	}
	at(0)
	deliver(engine.Message{ID: "<g1@acme.example>", From: "dana@acme.example", Subject: "Griddle runs cold", Text: "The left side of the griddle runs cold. The fryer smokes too."})
	id := c.caseOf("Griddle runs cold")["id"].(float64)
	at(5)
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/reply", id), map[string]any{"body": "Is the pilot lit?"})
	at(10)
	deliver(engine.Message{ID: "<g2@acme.example>", From: "dana@acme.example", InReplyTo: "<g1@acme.example>", Subject: "Re: Griddle runs cold", Text: "The fryer smoke smells of oil."})
	before := c.conversation(sue, id)
	first, smoke := before[0]["id"].(float64), before[len(before)-1]["id"].(float64)

	at(15)
	text, failed := c.call(sue, "split_case", map[string]any{"id": id, "item_ids": []float64{first, smoke}, "values": map[string]any{"subject": "Fryer smokes", "priority": "High"}})
	if failed {
		t.Fatalf("an agent's split: %s", text)
	}
	var made struct{ ID float64 }
	json.Unmarshal([]byte(text), &made)
	split := made.ID
	kase := c.get(sue, "GET", fmt.Sprintf("/api/records/case/%.0f", split), nil)
	if kase["subject"] != "Fryer smokes" || kase["priority"] != "High" || kase["split_from_id"] != id {
		t.Errorf("the case an agent split off: %v", kase)
	}
	// The first message is copied and stays; the copy carries no ref, so mail answering it finds the case it opened.
	var there []string
	for _, s := range c.conversation(sue, split) {
		there = append(there, fmt.Sprint(s["body"], ":", s["id"] == smoke, ":", s["id"] == first))
	}
	if strings.Join(there, " | ") != "The fryer smoke smells of oil.:true:false | The left side of the griddle runs cold. The fryer smokes too.:false:false" {
		t.Errorf("the new case: %v", there)
	}
	if got := c.conversation(sue, id); got[0]["id"] != first || got[len(got)-1]["kind"] != "moved" || len(got) != len(before) {
		t.Errorf("the case split from: %v", got)
	}
	if n := c.count(`SELECT count(*) FROM item i JOIN support_case s ON s.conversation_id = i.conversation_id WHERE s.id = ? AND i.ref IS NOT NULL`, int64(split)); n != 1 {
		t.Errorf("%d messages of the new case have a ref", n)
	}
	// Its promises count from the first message it took: when the case came in.
	if got := c.text(`SELECT started_at FROM sla_timer WHERE case_id = ? AND metric = 'first_reply'`, int64(split)); got != when(0) {
		t.Errorf("the new case's first reply counts from %s", got)
	}

	at(16)
	back := c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/split/undo", split), nil)
	if back["id"] != id {
		t.Errorf("Undo answered %v", back)
	}
	if got := c.conversation(sue, id); fmt.Sprint(len(got), got[len(got)-1]["id"], got[len(got)-1]["kind"]) != fmt.Sprint(len(before), smoke, "customer") {
		t.Errorf("after Undo the case says: %v", got)
	}
	for what, n := range map[string]int{
		"the case":           c.count(`SELECT count(*) FROM record WHERE id = ?`, int64(split)),
		"its conversation":   c.count(`SELECT count(*) FROM conversation c WHERE NOT EXISTS (SELECT 1 FROM support_case s WHERE s.conversation_id = c.id) AND c.kind = 'case'`),
		"the copy":           c.count(`SELECT count(*) FROM item WHERE body = 'The left side of the griddle runs cold. The fryer smokes too.'`) - 1,
		"what it took":       c.count(`SELECT count(*) FROM split_item`),
		"its line elsewhere": c.count(`SELECT count(*) FROM field_history WHERE event = 'split'`),
		"the copy's files":   c.count(`SELECT count(*) FROM file WHERE record_id = ?`, int64(split)),
	} {
		if n != 0 {
			t.Errorf("after Undo %s is left: %d", what, n)
		}
	}
	if status, _, _ := c.ask(sue, "GET", fmt.Sprintf("/api/records/case/%.0f", split), nil); status != 404 {
		t.Errorf("the case Undo removed answers %d", status)
	}
	// The case waits again on what came back: a next reply from when it came in.
	if got := c.text(`SELECT started_at || ' ' || due_at FROM sla_timer WHERE case_id = ? AND metric = 'next_reply' AND met_at IS NULL`, int64(id)); got != when(10)+" "+when(40) {
		t.Errorf("after Undo the case's next reply is %q", got)
	}
}

// A case taken by phone begins with what its customer said as it was taken, which no message
// carries: every message of theirs after it may go, and the case still reads from its start.
// What they wrote from their page in the very second of our reply is still after it.
func TestACaseTakenByPhoneIsSplitAndPutBack(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	c.ask(ana, "PATCH", fmt.Sprintf("/api/setup/access/teams/%d", c.team("Support")), map[string]any{"objects": []string{"case"}})
	c.get(ana, "POST", "/api/setup/sla", map[string]any{"name": "Every case", "first_reply_minutes": 60, "next_reply_minutes": 30, "is_active": true})
	id := c.get(sue, "POST", "/api/records/case", map[string]any{"values": map[string]any{"subject": "Steamer will not build pressure", "origin": "Phone",
		"description": "It never gets up to pressure.", "owner_team_id": c.team("Support"), "owner_id": nil}})["id"].(float64)
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/reply", id), map[string]any{"body": "A technician comes Thursday."})
	page := c.pageOf(id)
	for _, b := range []string{"Also, the ice machine leaks.", "The puddle grows."} {
		c.visit("POST", page, url.Values{"body": {b}}, "198.51.100.7")
	}
	said := c.conversation(sue, id)
	ice, puddle := said[len(said)-2]["id"].(float64), said[len(said)-1]["id"].(float64)
	owed := func() int {
		return c.count(`SELECT count(*) FROM sla_timer WHERE case_id = ? AND metric = 'next_reply' AND met_at IS NULL`, int64(id))
	}
	if owed() != 1 {
		t.Fatal("the customer's messages after our reply owe none")
	}
	made := c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/split", id), map[string]any{"item_ids": []float64{ice, puddle},
		"values": map[string]any{"subject": "Ice machine leaks", "priority": "High", "owner_team_id": c.team("Support"), "owner_id": nil}})
	if n := c.count(`SELECT count(*) FROM split_item WHERE is_copy = 1`); n != 0 || owed() != 0 {
		t.Errorf("a case taken by phone had %d messages copied, and owes %d next replies", n, owed())
	}
	if kase := c.get(sue, "GET", fmt.Sprintf("/api/records/case/%.0f", made["id"]), nil); kase["description"] != "Also, the ice machine leaks." || kase["priority"] != "High" {
		t.Errorf("the case split off: %v", kase)
	}
	if status, said, _ := c.ask(sue, "POST", fmt.Sprintf("/api/cases/%.0f/split/undo", made["id"]), nil); status != 200 {
		t.Fatalf("Undo: %d %s", status, said)
	}
	if got := c.conversation(sue, id); len(got) != len(said) || got[len(got)-1]["id"] != puddle || owed() != 1 {
		t.Errorf("after Undo the case owes %d next replies and says %v", owed(), got)
	}
}
