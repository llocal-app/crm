package app

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// toWork is prospecting_queue as an agent reads it.
type toWork struct {
	Count    int64
	Playbook bool
	URL      string
	People   []map[string]any
}

func (c *crm) queue(who signed, arguments map[string]any) toWork {
	c.t.Helper()
	var out toWork
	said, failed := c.call(who, "prospecting_queue", arguments)
	if err := json.Unmarshal([]byte(said), &out); failed || err != nil {
		c.t.Fatalf("prospecting_queue: %s", said)
	}
	return out
}

func (w toWork) names() []string {
	var out []string
	for _, p := range w.People {
		out = append(out, p["name"].(string))
	}
	return out
}

// tool calls a tool that changes something and answers what it said, or the refusal.
func (c *crm) tool(who signed, name string, arguments map[string]any) (map[string]any, string) {
	c.t.Helper()
	said, failed := c.call(who, name, arguments)
	if failed {
		return nil, said
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(said), &out); err != nil {
		c.t.Fatalf("%s answered %s", name, said)
	}
	return out, ""
}

// page is the Prospecting page as a person's browser reads it, by name.
func (c *crm) page(who signed, query string) (map[string]map[string]any, map[string]any) {
	c.t.Helper()
	got := c.get(who, "GET", "/api/prospecting"+query, nil)
	out := map[string]map[string]any{}
	for _, p := range got["people"].([]any) {
		out[p.(map[string]any)["name"].(string)] = p.(map[string]any)
	}
	return out, got
}

// aPlaybook is what an Admin writes on Setup's Prospecting.
var aPlaybook = map[string]any{"sells": "Walk-in coolers and their installation.", "buyers": "Restaurants and grocers, owners and kitchen managers.",
	"problems": "Food lost when a cooler fails.", "proof": "Installed in 140 kitchens.", "tone": "Plain and friendly.", "never": "Never promise a delivery date."}

// The queue: a rep's own leads and contacts worth writing to now, each with why, in the order
// of their cues (they wait on a reply, sent a form, booked, looked at a quote, a deal stalled,
// new at an account with an open deal, never written to, gone quiet), by score within one;
// never someone opted out, not to be called, bounced, without an address, in a sequence,
// unqualified, or another rep's; and it writes nothing.
func TestTheProspectingQueue(t *testing.T) {
	c := start(t)
	c.roster(ana, rep)
	c.get(ana, "POST", "/api/connections/practice", map[string]any{})
	now := time.Now().UTC()
	ago := func(d time.Duration) string { return now.Add(-d).Format(time.RFC3339) }
	person := func(object string, values map[string]any) float64 {
		return c.get(ana, "POST", "/api/records/"+object, map[string]any{"values": values})["id"].(float64)
	}
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme Kitchens", "website": "https://acme.example"}})["id"]
	stalled := c.get(ana, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Acme cooler", "account_id": acme, "close_date": "2027-03-01"}})["id"]
	bright := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Brightwater Grocers"}})["id"]
	c.get(ana, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Brightwater freezer", "account_id": bright, "close_date": "2027-03-01"}})

	una := person("lead", map[string]any{"last_name": "Una", "company": "Una Diner", "email": "una@unadiner.example"})
	ula := person("lead", map[string]any{"last_name": "Ula", "company": "Ula Cafe", "email": "ula@gmail.com", "title": "Owner"})
	fay := person("lead", map[string]any{"last_name": "Fay", "company": "Fay Foods", "email": "fay@fayfoods.example"})
	wade := person("contact", map[string]any{"last_name": "Wade", "account_id": bright, "email": "wade@brightwater.example"})
	bea := person("contact", map[string]any{"last_name": "Bea", "email": "bea@booked.example"})
	quincy := person("contact", map[string]any{"last_name": "Quincy", "account_id": acme, "email": "quincy@acme.example"})
	stu := person("contact", map[string]any{"last_name": "Stu", "account_id": acme, "email": "stu@acme.example"})
	nia := person("contact", map[string]any{"last_name": "Nia", "account_id": bright, "email": "nia@brightwater.example"})
	quinn := person("contact", map[string]any{"last_name": "Quinn", "email": "quinn@quiet.example"})
	for _, left := range []map[string]any{
		{"last_name": "Opal", "email": "opal@x.example", "has_opted_out_of_email": true},
		{"last_name": "Dan", "email": "dan@x.example", "is_do_not_call": true},
		{"last_name": "Nomail"},
		{"last_name": "Gone", "email": "gone@x.example", "status": "Unqualified", "unqualified_reason": "Junk"},
	} {
		person("lead", left)
	}
	sean := person("lead", map[string]any{"last_name": "Sean", "email": "sean@x.example"})
	c.get(rep, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"last_name": "Bos", "email": "bos@x.example"}})

	// What the CRM knows of each: a message waiting on an answer, a form, a booking, a quote
	// looked at, a stalled deal, a call long ago, a sequence, a score.
	if status, said, _ := c.ask(ana, "POST", "/api/practice/mail", map[string]any{"to": "ana@northwind.example", "from": "wade@brightwater.example", "name": "Wade", "subject": "Prices", "text": "What would a cooler cost us?"}); status != 204 {
		t.Fatalf("Wade's mail: %d %s", status, said)
	}
	c.sync()
	form := c.count(`SELECT id FROM _object WHERE name = 'lead'`)
	if _, err := c.DB.Exec(`INSERT INTO form (name, slug, object_id) VALUES ('Contact us', 'contact-us', ?)`, form); err != nil {
		t.Fatal(err)
	}
	if _, err := c.DB.Exec(`INSERT INTO form_submission (form_id, record_id, answers, submitted_at) VALUES ((SELECT id FROM form WHERE slug = 'contact-us'), ?, ?, ?)`, fay,
		`{"email": "fay@fayfoods.example", "phone": "555 0100", "description": "Two coolers for a new site?"}`, ago(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	meeting := c.get(ana, "POST", "/api/records/event", map[string]any{"values": map[string]any{"subject": "Intro", "who_id": bea, "start_at": ago(-48 * time.Hour), "end_at": ago(-49 * time.Hour)}})["id"]
	page := c.get(ana, "POST", "/api/booking-pages", map[string]any{"slug": "ana", "name": "Intro call"})["id"]
	quote := c.get(ana, "POST", "/api/records/quote", map[string]any{"values": map[string]any{"name": "Acme quote", "opportunity_id": stalled, "contact_id": quincy}})["id"]
	call := c.get(ana, "POST", fmt.Sprintf("/api/records/contact/%.0f/activities", quinn), map[string]any{"kind": "call", "subject": "Called", "occurred_at": ago(40 * 24 * time.Hour), "who": []any{quinn}})
	for _, sql := range []struct {
		query string
		args  []any
	}{
		{`UPDATE event SET booking_page_id = ? WHERE id = ?`, []any{page, meeting}},
		{`INSERT INTO quote_version (quote_id, n, sheet, fingerprint, sent_at, viewed_at, views) VALUES (?, 1, '{}', 'x', ?, ?, 1)`, []any{quote, ago(72 * time.Hour), ago(48 * time.Hour)}},
		{`UPDATE record SET last_activity_at = ? WHERE id = ?`, []any{ago(20 * 24 * time.Hour), stalled}},
		{`UPDATE person SET score = 60 WHERE id = ?`, []any{ula}},
	} {
		if _, err := c.DB.Exec(sql.query, sql.args...); err != nil {
			t.Fatal(sql.query, err)
		}
	}
	if call == nil {
		t.Fatal("the call")
	}
	tpl := c.get(ana, "POST", "/api/templates", map[string]any{"name": "Hello", "subject": "Hello", "body": "Hello"})
	seq := c.get(ana, "POST", "/api/sequences", map[string]any{"name": "Intro", "send_days": "0123456", "from_minute": 0, "to_minute": 1440, "steps": []map[string]any{{"kind": "mail", "email_template_id": tpl["id"]}}})
	c.get(ana, "POST", fmt.Sprintf("/api/sequences/%.0f/enrol", seq["id"]), map[string]any{"people": []any{sean}})

	var got toWork
	if c.writes(func() { got = c.queue(ana, nil) }) {
		t.Error("prospecting_queue wrote to the file")
	}
	want := []string{"Wade", "Fay", "Bea", "Quincy", "Stu", "Nia", "Ula", "Una", "Quinn"}
	if !slices.Equal(got.names(), want) || got.Count != 9 || got.Playbook || got.URL != "https://crm.example.llocal.app/prospecting" {
		t.Fatalf("the queue: %d %v %v, want %v", got.Count, got.Playbook, got.names(), want)
	}
	cues := map[string]string{}
	for _, p := range got.People {
		var kinds []string
		for _, cue := range p["cues"].([]any) {
			about, _ := cue.(map[string]any)["about"].(string)
			kinds = append(kinds, fmt.Sprint(cue.(map[string]any)["kind"], ":", about))
		}
		cues[p["name"].(string)] = strings.Join(kinds, " ")
	}
	for name, want := range map[string]string{"Wade": "waiting: replied: new_at_account:Brightwater freezer", "Fay": "form:Contact us", "Bea": "booked:", "Quincy": "quote:Acme quote stalled:Acme cooler new_at_account:Acme cooler",
		"Stu": "stalled:Acme cooler new_at_account:Acme cooler", "Ula": "untouched:", "Quinn": "quiet:"} {
		if cues[name] != want {
			t.Errorf("%s's cues: %q, want %q", name, cues[name], want)
		}
	}
	wadeIs := got.People[0]
	if wadeIs["reply_to"] == nil || wadeIs["url"] != fmt.Sprintf("https://crm.example.llocal.app/o/contact/%.0f", wade) || wadeIs["account_id.name"] != "Brightwater Grocers" {
		t.Errorf("Wade in the queue: %v", wadeIs)
	}
	for _, p := range got.People {
		if p["email"] != nil || strings.Contains(fmt.Sprint(p), "@") {
			t.Errorf("an address in the queue: %v", p)
		}
	}
	if said := got.People[1]["cues"].([]any)[0].(map[string]any)["said"]; fmt.Sprint(said) != "map[description:Two coolers for a new site?]" {
		t.Errorf("what Fay wrote in the form, without her address or phone: %v", said)
	}
	if ulaIs := got.People[6]; ulaIs["email_domain"] != nil || ulaIs["title"] != "Owner" {
		t.Errorf("a lead at a free mail address: %v", ulaIs)
	}
	if n := c.queue(ana, map[string]any{"limit": 0}); n.Count != 9 || len(n.People) != 0 {
		t.Errorf("how many: %+v", n)
	}
	if two := c.queue(ana, map[string]any{"limit": 2}); !slices.Equal(two.names(), want[:2]) {
		t.Errorf("the first two: %v", two.names())
	}
	if mine := c.queue(rep, nil); !slices.Equal(mine.names(), []string{"Bos"}) {
		t.Errorf("Bo's queue: %v", mine.names())
	}
	_, _, _ = una, nia, stu
}

// A draft waits for its rep: it is written from the playbook in use, leaves one note on the
// person with what was found and the pages read, is changed, sent from the rep's mailbox only
// when they send it (once), or discarded; a person passed over is noted with why; each leaves
// the queue for 30 days, and the page follows each through to a reply.
func TestADraftWaitsForItsRep(t *testing.T) {
	c := start(t)
	c.roster(ana, rep)
	c.get(ana, "POST", "/api/connections/practice", map[string]any{})
	lead := func(name, email string) float64 {
		return c.get(ana, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"last_name": name, "company": name + " Co", "email": email}})["id"].(float64)
	}
	una, fay, quinn, ula := lead("Una", "una@una.example"), lead("Fay", "fay@fay.example"), lead("Quinn", "quinn@quinn.example"), lead("Ula", "ula@ula.example")
	draft := func(person float64, more map[string]any) map[string]any {
		args := map[string]any{"person_id": person, "cue": "untouched", "subject": "Coolers for your kitchen", "body": "Hello, a line about your kitchen.",
			"why": "New lead, never written to; they run a diner.", "found": "A diner in Laramie, open since 2019.", "sources": []string{"https://una.example/about"}}
		for k, v := range more {
			args[k] = v
		}
		return args
	}

	if _, refused := c.tool(ana, "draft_outreach", draft(una, nil)); !strings.Contains(refused, "no playbook") {
		t.Errorf("a draft with no playbook to write from: %s", refused)
	}
	c.get(ana, "PUT", "/api/prospecting/playbook", aPlaybook)

	started, refused := c.tool(ana, "start_prospect", map[string]any{"person_id": una, "cue": "untouched"})
	if refused != "" || started["state"] != "researching" || started["url"] != fmt.Sprintf("https://crm.example.llocal.app/prospecting?id=%.0f", started["id"]) {
		t.Fatalf("researching: %v %s", started, refused)
	}
	if people, _ := c.page(ana, ""); people["Una"]["state"] != "researching" {
		t.Errorf("the page while researching: %v", people["Una"])
	}
	left, refused := c.tool(ana, "draft_outreach", draft(una, nil))
	if refused != "" || left["state"] != "waiting" || left["id"] != started["id"] || left["note_id"] == nil || !strings.HasPrefix(left["url"].(string), "https://crm.example.llocal.app/prospecting?id=") {
		t.Fatalf("a draft: %v %s", left, refused)
	}
	if c.count(`SELECT count(*) FROM outbox`) != 0 {
		t.Error("a draft went before its rep sent it")
	}
	var note map[string]any
	for _, line := range c.get(ana, "GET", fmt.Sprintf("/api/records/lead/%.0f/timeline", una), nil)["past"].([]any) {
		if line.(map[string]any)["kind"] == "note" {
			note = line.(map[string]any)
		}
	}
	if note == nil || note["subject"] != "Prospecting" || note["through"] != "Claude" {
		t.Fatalf("the note: %v", note)
	}
	for _, want := range []string{"A diner in Laramie", "Why now: New lead", "Drafted for you to send: Coolers for your kitchen", "https://una.example/about"} {
		if !strings.Contains(note["body"].(string), want) {
			t.Errorf("the note lacks %q:\n%s", want, note["body"])
		}
	}
	if _, refused := c.tool(ana, "draft_outreach", draft(una, nil)); !strings.Contains(refused, "already waits") {
		t.Errorf("a second draft to Una: %s", refused)
	}
	if q := c.queue(ana, nil); slices.Contains(q.names(), "Una") {
		t.Errorf("Una is offered with a draft waiting: %v", q.names())
	}

	// Changed by its rep alone, then sent, once.
	at := fmt.Sprintf("/api/prospecting/%.0f", left["id"])
	if status, _, _ := c.ask(rep, "PUT", at, map[string]any{"subject": "Mine", "body": "Mine"}); status != 404 && status != 403 {
		t.Errorf("Bo changed Ana's draft: %d", status)
	}
	c.get(ana, "PUT", at, map[string]any{"subject": "Coolers for Una Diner", "body": "Hello Una, a line about your kitchen."})
	sent := c.get(ana, "POST", "/api/prospecting/send", map[string]any{"ids": []any{left["id"]}})
	if fmt.Sprint(sent["sent"], sent["refused"]) != fmt.Sprintf("[%v] []", left["id"]) {
		t.Fatalf("sent: %v", sent)
	}
	if again := c.get(ana, "POST", "/api/prospecting/send", map[string]any{"ids": []any{left["id"]}}); len(again["refused"].([]any)) != 1 {
		t.Errorf("sent twice: %v", again)
	}
	c.sync()
	if went := c.e.StandIn.Sent("ana@northwind.example"); len(went) != 1 || went[0].Subject != "Coolers for Una Diner" || !strings.Contains(went[0].Text, "Hello Una") {
		t.Fatalf("what went: %+v", went)
	}

	// Passed over, with why; discarded; and refused once they asked for no mail.
	skipped, refused := c.tool(ana, "draft_outreach", map[string]any{"person_id": quinn, "skip": "Two companies by this name; not sure which.", "found": "Quinn Co in Ohio and Quinn Co in Peru."})
	if refused != "" || skipped["state"] != "skipped" {
		t.Errorf("skipped: %v %s", skipped, refused)
	}
	dropped, _ := c.tool(ana, "draft_outreach", draft(ula, nil))
	if gone, refused := c.tool(ana, "discard_outreach", map[string]any{"id": dropped["id"]}); refused != "" || gone["state"] != "discarded" {
		t.Errorf("discarded: %v %s", gone, refused)
	}
	held, _ := c.tool(ana, "draft_outreach", draft(fay, nil))
	c.get(ana, "PATCH", fmt.Sprintf("/api/records/lead/%.0f", fay), map[string]any{"values": map[string]any{"has_opted_out_of_email": true}})
	if out := c.get(ana, "POST", "/api/prospecting/send", map[string]any{"ids": []any{held["id"]}}); len(out["sent"].([]any)) != 0 || !strings.Contains(fmt.Sprint(out["refused"]), "asked not to be contacted") {
		t.Errorf("sent to someone who asked for no mail: %v", out)
	}
	if q := c.queue(ana, nil); q.Count != 0 {
		t.Errorf("worked, each leaves the queue for 30 days: %v", q.names())
	}

	// Una answers: the page says so.
	c.ask(ana, "POST", "/api/practice/mail", map[string]any{"to": "ana@northwind.example", "from": "una@una.example", "name": "Una", "subject": "Re: Coolers for Una Diner", "text": "Tell me more."})
	c.sync()
	people, whole := c.page(ana, "")
	for name, state := range map[string]string{"Una": "replied", "Quinn": "skipped", "Ula": "discarded", "Fay": "waiting"} {
		if people[name]["state"] != state {
			t.Errorf("%s on the page: %v, want %s", name, people[name]["state"], state)
		}
	}
	if q := people["Quinn"]; q["why"] != "Two companies by this name; not sure which." || q["found"] != "Quinn Co in Ohio and Quinn Co in Peru." {
		t.Errorf("why Quinn was skipped: %v", q)
	}
	if counts := whole["counts"].(map[string]any); counts["replied"] != float64(1) || counts["waiting"] != float64(1) || whole["playbook"] != true {
		t.Errorf("the page's counts: %v", whole)
	}

	// What it never does.
	for what, args := range map[string]map[string]any{
		"an account":          draft(c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme"}})["id"].(float64), nil),
		"a page that is none": draft(lead("Pat", "pat@pat.example"), map[string]any{"sources": []string{"javascript:alert(1)"}}),
		"no why":              draft(lead("Sam", "sam@sam.example"), map[string]any{"why": ""}),
		"a two-line subject":  draft(lead("Lou", "lou@lou.example"), map[string]any{"subject": "One\nTwo"}),
		"a cue of its own":    draft(lead("Kim", "kim@kim.example"), map[string]any{"cue": "hunch"}),
		"an essay":            draft(lead("Ray", "ray@ray.example"), map[string]any{"body": strings.Repeat("Long words. ", 500)}),
	} {
		if _, refused := c.tool(ana, "draft_outreach", args); refused == "" {
			t.Errorf("%s was drafted", what)
		}
	}
}

// A draft held as a sequence's first step enrols its person held: nothing of the sequence
// runs until the rep sends it; then its first mail is the draft's words. Discarded, the held
// enrolment goes, never having started.
func TestAHeldEnrolmentStartsOnlyWhenSent(t *testing.T) {
	c := start(t)
	c.roster(ana)
	c.get(ana, "POST", "/api/connections/practice", map[string]any{})
	c.get(ana, "PUT", "/api/prospecting/playbook", aPlaybook)
	tpl := c.get(ana, "POST", "/api/templates", map[string]any{"name": "Follow up", "subject": "Following up", "body": "Following up."})
	seq := c.get(ana, "POST", "/api/sequences", map[string]any{"name": "Intro", "send_days": "0123456", "from_minute": 0, "to_minute": 1440,
		"steps": []map[string]any{{"kind": "mail", "email_template_id": tpl["id"]}, {"kind": "mail", "wait_days": 3, "email_template_id": tpl["id"]}}})
	calls := c.get(ana, "POST", "/api/sequences", map[string]any{"name": "Calls first", "steps": []map[string]any{{"kind": "task", "task_subject": "Call them"}}})
	nia := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Nia", "email": "nia@bright.example"}})["id"]
	stu := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Stu", "email": "stu@acme.example"}})["id"]
	draft := func(person, sequence any) map[string]any {
		return map[string]any{"person_id": person, "sequence_id": sequence, "subject": "Your new freezer", "body": "Hello, a line about the freezer.", "why": "New at an account with an open deal.", "found": "Grocer in Denver."}
	}

	if _, refused := c.tool(ana, "draft_outreach", draft(nia, calls["id"])); !strings.Contains(refused, "first step is mail") {
		t.Errorf("a sequence that starts with a call: %s", refused)
	}
	held, refused := c.tool(ana, "draft_outreach", draft(nia, seq["id"]))
	if refused != "" || held["state"] != "waiting" {
		t.Fatalf("held: %v %s", held, refused)
	}
	in := c.get(ana, "GET", fmt.Sprintf("/api/sequences/%.0f/people", seq["id"]), nil)["people"].([]any)
	if len(in) != 1 || in[0].(map[string]any)["state"] != "active" || in[0].(map[string]any)["held"] != true || in[0].(map[string]any)["next_at"] != nil {
		t.Fatalf("enrolled and held: %v", in)
	}
	c.drain()
	if n := c.count(`SELECT count(*) FROM outbox WHERE purpose = 'sequence'`); n != 0 {
		t.Errorf("a held sequence sent %d", n)
	}
	if people, _ := c.page(ana, ""); people["Nia"]["sequence"] != "Intro" {
		t.Errorf("the page names the sequence: %v", people["Nia"])
	}
	c.tool(ana, "discard_outreach", map[string]any{"id": held["id"]})
	if n := c.count(`SELECT count(*) FROM enrolment`); n != 0 {
		t.Errorf("a discarded draft left its enrolment: %d", n)
	}

	sending, _ := c.tool(ana, "draft_outreach", draft(stu, seq["id"]))
	c.drain()
	if n := c.count(`SELECT count(*) FROM outbox WHERE purpose = 'sequence'`); n != 0 {
		t.Errorf("before it was sent: %d", n)
	}
	if out, refused := c.tool(ana, "send_outreach", map[string]any{"ids": []any{sending["id"]}}); refused != "" || len(out["sent"].([]any)) != 1 {
		t.Fatalf("sent: %v %s", out, refused)
	}
	c.drain()
	c.sync()
	went := c.e.StandIn.Sent("ana@northwind.example")
	if len(went) != 1 || went[0].Subject != "Your new freezer" || !strings.Contains(went[0].Text, "a line about the freezer") || !strings.Contains(went[0].Text, "Unsubscribe") {
		t.Fatalf("the sequence's first mail: %+v", went)
	}
	if next := c.get(ana, "GET", fmt.Sprintf("/api/sequences/%.0f/people", seq["id"]), nil)["people"].([]any)[0].(map[string]any); next["held"] != false || next["steps_done"] != float64(1) || next["next_at"] == nil {
		t.Errorf("after it went: %v", next)
	}
}

// A rep's prospecting is theirs: another rep reads neither their queue nor their page unless
// their role reads that rep's leads and contacts (a Manager of their team, an Admin), and
// nobody but the rep changes, sends or discards their drafts or drafts to people they may not
// change.
func TestProspectingIsTheRepsOwn(t *testing.T) {
	c := start(t)
	vic := signed{ID: "v1c", Name: "Vic Lund", Email: "vic@northwind.example", Roles: []string{"viewer"}}
	c.roster(ana, rep, dee, vic)
	for _, object := range []string{"lead", "account"} {
		if status, said, _ := c.ask(ana, "PATCH", "/api/setup/access/objects/"+object, map[string]any{"default_access": "private"}); status != 204 {
			t.Fatalf("%s: %d %s", object, status, said)
		}
	}
	c.get(ana, "PUT", "/api/prospecting/playbook", aPlaybook)
	hers := c.get(ana, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"last_name": "Zorblax", "email": "z@zorblax.example"}})["id"]
	his := c.get(rep, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"last_name": "Bob", "email": "bob@bob.example"}})["id"]
	draft := func(person any) map[string]any {
		return map[string]any{"person_id": person, "subject": "Hello", "body": "Hello.", "why": "Never written to.", "found": "A shop."}
	}
	mine, _ := c.tool(ana, "draft_outreach", draft(hers))
	bos, _ := c.tool(rep, "draft_outreach", draft(his))

	if q := c.queue(rep, nil); q.Count != 0 {
		t.Errorf("Bo's queue: %v", q.names())
	}
	for _, path := range []string{fmt.Sprintf("/api/prospecting/queue?owner=%.0f", c.number(ana)), fmt.Sprintf("/api/prospecting?owner=%.0f", c.number(ana))} {
		if status, said, _ := c.ask(rep, "GET", path, nil); status != 403 || strings.Contains(said, "Zorblax") {
			t.Errorf("Bo read Ana's %s: %d %s", path, status, said)
		}
	}
	if _, refused := c.tool(rep, "draft_outreach", draft(hers)); refused == "" || strings.Contains(refused, "Zorblax") {
		t.Errorf("Bo's agent drafted to Ana's lead: %s", refused)
	}
	if _, refused := c.tool(rep, "start_prospect", map[string]any{"person_id": hers}); refused == "" {
		t.Error("Bo's agent researched Ana's lead")
	}
	if out := c.get(rep, "POST", "/api/prospecting/send", map[string]any{"ids": []any{mine["id"]}}); len(out["sent"].([]any)) != 0 {
		t.Errorf("Bo sent Ana's draft: %v", out)
	}
	if status, _, _ := c.ask(rep, "POST", fmt.Sprintf("/api/prospecting/%.0f/discard", mine["id"]), nil); status != 404 {
		t.Errorf("Bo discarded Ana's draft: %d", status)
	}
	// Dee manages Bo's team, and Ana is an Admin: each reads Bo's page; neither sends for him.
	for _, who := range []signed{dee, ana} {
		people, _ := c.page(who, fmt.Sprintf("?owner=%.0f", c.number(rep)))
		if people["Bob"] == nil || len(people) != 1 {
			t.Errorf("%s reads Bo's page as %v", who.Name, people)
		}
		if out := c.get(who, "POST", "/api/prospecting/send", map[string]any{"ids": []any{bos["id"]}}); len(out["sent"].([]any)) != 0 {
			t.Errorf("%s sent Bo's draft: %v", who.Name, out)
		}
	}
	if status, _, _ := c.ask(vic, "GET", "/api/prospecting/queue", nil); status != 403 {
		t.Errorf("someone who makes no leads or contacts has a queue: %d", status)
	}
}

// The playbook: an Admin's is in use at once; an agent's, an Admin's or a rep's, is a draft that
// waits until an Admin approves it; a rep at a screen writes none, and none is without what the
// company sells and to whom.
func TestThePlaybook(t *testing.T) {
	c := start(t)
	c.roster(ana, rep)
	if status, _, _ := c.ask(rep, "PUT", "/api/prospecting/playbook", aPlaybook); status != 403 {
		t.Errorf("a rep wrote the playbook: %d", status)
	}
	if status, _, fields := c.ask(ana, "PUT", "/api/prospecting/playbook", map[string]any{"sells": "", "buyers": "Grocers"}); status != 400 || fields != "sells" {
		t.Errorf("a playbook that sells nothing: %d %s", status, fields)
	}
	drafted, refused := c.tool(rep, "write_playbook", map[string]any{"sells": "Coolers.", "buyers": "Grocers.", "sources": []string{"https://northwind.example"}})
	if refused != "" || drafted["in_use"] != nil || drafted["waiting"] == nil || drafted["url"] != "https://crm.example.llocal.app/setup/prospecting" {
		t.Fatalf("an agent's draft: %v %s", drafted, refused)
	}
	if _, refused := c.tool(rep, "approve_playbook", map[string]any{"approve": true}); refused == "" {
		t.Error("a rep's agent approved the playbook")
	}
	approved := c.get(ana, "POST", "/api/prospecting/playbook/decide", map[string]any{"approve": true})
	if in := approved["in_use"].(map[string]any); in["sells"] != "Coolers." || in["written_through"] != "Claude" || approved["waiting"] != nil {
		t.Errorf("approved: %v", approved)
	}
	c.tool(ana, "write_playbook", aPlaybook)
	if read, _ := c.tool(rep, "read_playbook", nil); read["in_use"].(map[string]any)["sells"] != "Coolers." || read["waiting"].(map[string]any)["sells"] != aPlaybook["sells"] {
		t.Errorf("an Admin's agent's draft waits too: %v", read)
	}
	saved := c.get(ana, "PUT", "/api/prospecting/playbook", aPlaybook)
	if saved["in_use"].(map[string]any)["tone"] != "Plain and friendly." || saved["waiting"] != nil {
		t.Errorf("an Admin's own, in use at once: %v", saved)
	}
	if status, _, _ := c.ask(ana, "POST", "/api/prospecting/playbook/decide", map[string]any{"approve": false}); status != 404 {
		t.Errorf("no draft to discard: %d", status)
	}
}

// The skill names the CRM's own tools, and search finds the page by the names it has elsewhere.
func TestTheProspectingSkillIsTheCRMs(t *testing.T) {
	c := start(t)
	c.roster(ana, rep)
	const version = "2026-07-28"
	r := httptest.NewRequest("POST", "/_mcp", strings.NewReader(`{"jsonrpc": "2.0", "id": 1, "method": "tools/list", "params": {"_meta": {"io.modelcontextprotocol/protocolVersion": "`+version+`"}}}`))
	c.sign(r, signed{ID: ana.ID, Name: ana.Name, Email: ana.Email, Roles: ana.Roles, Owner: true, Agent: "Claude"})
	r.Header.Set("Mcp-Protocol-Version", version)
	r.Header.Set("Mcp-Method", "tools/list")
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	md, _ := os.ReadFile("skills/crm-prospecting/SKILL.md")
	for _, tool := range []string{"read_playbook", "write_playbook", "prospecting_queue", "start_prospect", "draft_outreach", "list_prospects", "find_company_gaps", "fill_company_data"} {
		if !strings.Contains(string(md), "`"+tool+"`") || !strings.Contains(w.Body.String(), `"name":"`+tool+`"`) {
			t.Errorf("%s: named by the skill, a tool of the CRM's (%d)", tool, w.Code)
		}
	}
	for _, never := range []string{"send_outreach", "approve_playbook"} {
		if !strings.Contains(string(md), "`"+never+"`") {
			t.Errorf("the skill doesn't say when %s is used", never)
		}
	}
	for _, who := range []signed{ana, rep} {
		for _, typed := range []string{"prospecting", "prospecting agent", "breeze", "agentforce sdr", "ai sdr", "outreach"} {
			found := false
			for _, p := range c.get(who, "GET", "/api/search?q="+strings.ReplaceAll(typed, " ", "+"), nil)["go"].([]any) {
				found = found || p.(map[string]any)["name"] == "prospecting" && p.(map[string]any)["kind"] == "page"
			}
			if !found {
				t.Errorf("%s: %q doesn't lead to Prospecting", who.Name, typed)
			}
		}
	}
}
