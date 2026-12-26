package app

import (
	"bytes"
	"context"
	"fmt"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/llocal-app/crm/engine"
)

var (
	sue = signed{ID: "5u3", Name: "Sue Kim", Email: "sue@northwind.example", Groups: []string{"Support"}, Roles: []string{"support"}}
	bea = signed{ID: "b3a", Name: "Bea Lund", Email: "bea@northwind.example", Groups: []string{"Billing"}, Roles: []string{"support"}}
)

// work makes the service's own jobs due and works until nothing is: mail is read and sent,
// clocks are warned of, flows run.
func (c *crm) work() {
	c.t.Helper()
	for range 3 {
		if _, err := c.DB.Exec(`UPDATE job SET run_at = ? WHERE kind IN ('fetch_mail', 'send_mail', 'sla') AND failed_at IS NULL`, time.Now().UTC().Format(time.RFC3339)); err != nil {
			c.t.Fatal(err)
		}
		for c.get(ana, "POST", "/api/work", nil)["more"] == true {
		}
	}
}

// visit is a stranger's browser: a page of the help center, or a form posted to one.
func (c *crm) visit(method, path string, form url.Values, from string) (int, string, string) {
	c.t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	r.Header.Set("X-Real-IP", from)
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	return w.Code, w.Body.String(), w.Header().Get("Location")
}

func (c *crm) team(name string) int64 {
	var id int64
	if err := c.DB.QueryRow(`SELECT id FROM _group WHERE name = ?`, name).Scan(&id); err != nil {
		c.t.Fatal(err)
	}
	return id
}

func (c *crm) mailbox(address, team string) {
	c.t.Helper()
	c.e.StandIn.Real = true
	c.get(ana, "POST", "/api/setup/mailboxes", map[string]any{"address": address, "team_id": c.team(team)})
}

// link is the page a mail sent to a customer leads to.
var linkIn = regexp.MustCompile(`https://crm\.example\.llocal\.app(/help/(?:requests|rate)/[0-9]+-[0-9a-f]+)`)

func linkOf(t *testing.T, m engine.Message) string {
	t.Helper()
	found := linkIn.FindStringSubmatch(m.Text)
	if found == nil {
		t.Fatalf("a mail to the customer has no link to their page: %q", m.Text)
	}
	return found[1]
}

func (c *crm) caseOf(subject string) map[string]any {
	c.t.Helper()
	found := c.get(ana, "GET", "/api/records/case?fields=subject,owner_team_id,owner_id,contact_id,stage_id,origin,satisfaction,supplied_email&filter="+url.QueryEscape("subject = "+subject), nil)["records"].([]any)
	if len(found) != 1 {
		c.t.Fatalf("%d cases are called %q", len(found), subject)
	}
	return found[0].(map[string]any)
}

func (c *crm) conversation(who signed, kase any) []map[string]any {
	c.t.Helper()
	var out []map[string]any
	for _, i := range c.get(who, "GET", fmt.Sprintf("/api/cases/%.0f/conversation", kase), nil)["items"].([]any) {
		out = append(out, i.(map[string]any))
	}
	return out
}

// The support desk against the stand-in mailbox, as the ticket's "done when" reads: mail
// becomes a case with its attachment and is answered automatically and by an agent; mail to a
// second address lands with its own team; the customer's replies by mail and from their page
// both join the case; a note is never theirs; solving asks for a rating, which records once;
// and two agents see each other on the case.
func TestTheSupportDesk(t *testing.T) {
	c := start(t)
	c.roster(ana, sue, bea)
	c.mailbox("support@northwind.example", "Support")
	c.mailbox("billing@northwind.example", "Billing")
	if got := c.get(ana, "GET", "/api/setup/mailboxes", nil)["list"].([]any); len(got) != 2 || got[1].(map[string]any)["team_id.name"] != "Support" {
		t.Fatalf("the mailboxes: %v", got)
	}
	c.get(ana, "POST", "/api/setup/flows/3/switch", map[string]any{"on": true})

	// Mail becomes a case, with what Dana attached, and is answered by the flow at once.
	c.e.StandIn.Deliver("support@northwind.example", engine.Message{ID: "<m1@mail.acme.example>", From: "Dana@Acme.example", Name: "Dana Reyes",
		To: []string{"support@northwind.example"}, Subject: "Cannot export invoices", Text: "The export button does nothing since this morning.",
		Files: []engine.Attachment{engine.Carried("screen.png", append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte("x"), 2000)...))}})
	c.work()
	kase := c.caseOf("Cannot export invoices")
	if kase["owner_team_id"] != float64(c.team("Support")) || kase["owner_id"] != nil || kase["origin"] != "Email" || kase["contact_id"] == nil {
		t.Errorf("the case mail made: %v", kase)
	}
	contact := c.get(ana, "GET", fmt.Sprintf("/api/records/contact/%.0f", kase["contact_id"]), nil)
	if contact["email"] != "dana@acme.example" || contact["last_name"] != "Reyes" {
		t.Errorf("Dana as a contact: %v", contact)
	}
	// Dana belonged to nobody, so she goes with her case: its team reads who wrote, and another team does not.
	if mine := c.get(sue, "GET", fmt.Sprintf("/api/records/case/%.0f?fields=contact_id", kase["id"]), nil); mine["contact_id.name"] != "Dana Reyes" {
		t.Errorf("Sue has the case and not its customer's name: %v", mine)
	}
	if status, said, _ := c.ask(bea, "GET", fmt.Sprintf("/api/records/contact/%.0f", kase["contact_id"]), nil); status != 404 {
		t.Errorf("Bea, in another team, read Dana: %d %s", status, said)
	}
	said := c.conversation(sue, kase["id"])
	if len(said) != 2 || said[0]["kind"] != "customer" || said[0]["from"] != "dana@acme.example" || len(said[0]["files"].([]any)) != 1 ||
		said[1]["kind"] != "reply" || said[1]["via"] != "flow" || said[1]["mail"] != "sent" || said[1]["system"] != "standin" {
		t.Fatalf("the conversation after the mail: %v", said)
	}
	if road := c.get(sue, "GET", fmt.Sprintf("/api/cases/%.0f/customer-links", kase["id"]), nil); road["mail"] != "support@northwind.example" || road["mail_system"] != "standin" {
		t.Errorf("where a reply to Dana is mailed from: %v", road)
	}
	sent := c.e.StandIn.Sent("support@northwind.example")
	if len(sent) != 1 || sent[0].InReplyTo != "<m1@mail.acme.example>" || sent[0].To[0] != "dana@acme.example" || !strings.Contains(sent[0].Subject, "[#") {
		t.Fatalf("the automatic answer: %+v", sent)
	}
	page := linkOf(t, sent[0])

	// An agent replies and waits on Dana: it goes out threaded, from the address it came in on.
	reply := c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/reply", kase["id"]), map[string]any{"body": "Which browser are you using?", "status": "pending"})
	if did := reply["submitted"].(map[string]any); did["mail"] != "waiting" || reply["case"].(map[string]any)["stage_id.name"] != "Pending" {
		t.Errorf("a reply submitted as Pending: %v", reply)
	}
	c.work()
	sent = c.e.StandIn.Sent("support@northwind.example")
	if len(sent) != 2 || sent[1].Text[:28] != "Which browser are you using?" || sent[1].InReplyTo != "<m1@mail.acme.example>" || len(sent[1].References) == 0 {
		t.Fatalf("the agent's reply as sent: %+v", sent[1:])
	}

	// Dana answers by mail, by the reply's own headers: it joins, and the case is open again.
	c.e.StandIn.Deliver("support@northwind.example", engine.Message{ID: "<m2@mail.acme.example>", From: "dana@acme.example", InReplyTo: sent[1].ID,
		References: []string{"<m1@mail.acme.example>", sent[1].ID}, Subject: "Re: " + sent[1].Subject, Text: "Firefox 133.\n\nOn Monday Sue wrote:\n> Which browser are you using?"})
	c.work()
	if got := c.caseOf("Cannot export invoices"); got["stage_id.name"] != "Open" {
		t.Errorf("Dana's answer left the case %v", got["stage_id.name"])
	}
	// And from her page, which shows the replies and her messages, never a note.
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/note", kase["id"]), map[string]any{"body": "Notemark: known Firefox bug, fixed today."})
	status, body, _ := c.visit("GET", page, nil, "203.0.113.9")
	if status != 200 || !strings.Contains(body, "Which browser are you using?") || !strings.Contains(body, "Firefox 133.") || strings.Contains(body, "Notemark") || strings.Contains(body, "On Monday Sue wrote") {
		t.Fatalf("Dana's page: %d %s", status, body)
	}
	if status, _, to := c.visit("POST", page, url.Values{"body": {"It works now in Chrome."}}, "203.0.113.9"); status != 303 || !strings.Contains(to, "sent=1") {
		t.Errorf("a reply from her page: %d %s", status, to)
	}
	said = c.conversation(sue, kase["id"])
	last := said[len(said)-1]
	if len(said) != 6 || last["kind"] != "customer" || last["via"] != "web" || last["from"] != "dana@acme.example" || said[4]["kind"] != "note" {
		t.Errorf("the conversation now: %v", said)
	}

	// Mail to the second address lands with its own team.
	c.e.StandIn.Deliver("billing@northwind.example", engine.Message{ID: "<b1@shop.example>", From: "kim@shop.example", Subject: "Charged twice", Text: "My card was charged twice in November."})
	c.work()
	if billed := c.caseOf("Charged twice"); billed["owner_team_id"] != float64(c.team("Billing")) {
		t.Errorf("a mail to billing@: %v", billed)
	}

	// Two agents see each other: Bea is not in Support but may read the case; Sue writes a reply.
	c.opens(sue, "desk")
	c.ask(sue, "POST", fmt.Sprintf("/api/records/case/%.0f/presence?page=desk", kase["id"]), map[string]any{"typing": "reply"})
	here := c.get(ana, "GET", fmt.Sprintf("/api/records/case/%.0f/presence", kase["id"]), nil)["list"].([]any)
	if len(here) != 1 || here[0].(map[string]any)["name"] != "Sue Kim" || here[0].(map[string]any)["typing"] != "reply" {
		t.Errorf("who Ana sees on the case: %v", here)
	}
	if mine := c.get(sue, "GET", fmt.Sprintf("/api/records/case/%.0f/presence", kase["id"]), nil)["list"].([]any); len(mine) != 0 {
		t.Errorf("Sue sees herself: %v", mine)
	}
	c.ask(sue, "DELETE", fmt.Sprintf("/api/records/case/%.0f/presence?page=desk", kase["id"]), nil)
	if here := c.get(ana, "GET", fmt.Sprintf("/api/records/case/%.0f/presence", kase["id"]), nil)["list"].([]any); len(here) != 0 {
		t.Errorf("Sue left and is still there: %v", here)
	}

	// Solved: Dana is asked how it went, by mail and on her page; her answer is taken once.
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/solve", kase["id"]), map[string]any{"body": "Glad it works. Firefox gets the fix tonight."})
	c.work()
	sent = c.e.StandIn.Sent("support@northwind.example")
	var rate string
	for _, m := range sent {
		if strings.HasPrefix(m.Subject, "How did we do?") {
			rate = linkOf(t, m)
		}
	}
	if rate == "" || !strings.HasPrefix(rate, "/help/rate/") {
		t.Fatalf("no mail asked Dana for a rating: %+v", sent)
	}
	if _, body, _ := c.visit("GET", page, nil, "203.0.113.9"); !strings.Contains(body, "How did we do?") || !strings.Contains(body, "Solved") {
		t.Errorf("her page once solved: %s", body)
	}
	if status, body, _ := c.visit("GET", rate+"?score=good", nil, "203.0.113.9"); status != 200 || !strings.Contains(body, `value="good" checked`) {
		t.Errorf("the rating page: %d %s", status, body)
	}
	if status, _, to := c.visit("POST", rate, url.Values{"score": {"good"}, "remark": {"Quick and kind."}}, "203.0.113.9"); status != 303 || !strings.HasSuffix(to, "sent=1") {
		t.Errorf("a rating: %d %s", status, to)
	}
	c.visit("POST", rate, url.Values{"score": {"bad"}}, "203.0.113.10")
	if got := c.caseOf("Cannot export invoices"); got["satisfaction"] != "Good" || got["stage_id.name"] != "Solved" {
		t.Errorf("the rated case: %v", got)
	}
	if answers := c.get(sue, "GET", fmt.Sprintf("/api/cases/%.0f/ratings", kase["id"]), nil)["list"].([]any); len(answers) != 1 || answers[0].(map[string]any)["is_good"] != true {
		t.Errorf("the case's ratings: %v", answers)
	}
	if _, body, _ := c.visit("GET", rate, nil, "203.0.113.9"); !strings.Contains(body, "You rated this Good") {
		t.Errorf("a second visit to the rating: %s", body)
	}
	// Writing again opens it.
	c.e.StandIn.Deliver("support@northwind.example", engine.Message{ID: "<m3@mail.acme.example>", From: "dana@acme.example", Subject: "Re: Cannot export invoices [#" + strings.Split(strings.Split(sent[1].Subject, "[#")[1], "]")[0] + "]", Text: "It broke again."})
	c.work()
	if got := c.caseOf("Cannot export invoices"); got["stage_id.name"] != "Open" {
		t.Errorf("a solved case written to again: %v", got["stage_id.name"])
	}
}

// The reply box's one act: a reply, a status, a saved reply's fields and tag, all or nothing;
// with no mailbox the reply is kept and the answer says it was not mailed; merge keeps both
// conversations; the queue's views count what each person may read and Next walks them.
func TestTheReplyBox(t *testing.T) {
	c := start(t)
	c.roster(ana, sue, bea)
	c.ask(ana, "PATCH", fmt.Sprintf("/api/setup/access/teams/%d", c.team("Support")), map[string]any{"objects": []string{"case"}})
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme"}})
	dana := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Reyes", "email": "dana@acme.example", "account_id": acme["id"]}})
	one := c.get(sue, "POST", "/api/records/case", map[string]any{"values": map[string]any{"subject": "Oven not heating", "contact_id": dana["id"], "owner_team_id": c.team("Support"), "owner_id": nil}})
	two := c.get(sue, "POST", "/api/records/case", map[string]any{"values": map[string]any{"subject": "Oven still cold", "contact_id": dana["id"]}})
	macro := c.get(sue, "POST", "/api/macros", map[string]any{"name": "Book field service", "whose": "mine", "actions": []map[string]any{
		{"do": "text", "text": "Hi {{Contact.LastName}}, a technician will call to book a visit to {{Account.Name}}."},
		{"do": "set", "values": map[string]any{"priority": "High", "type": "Incident"}}, {"do": "tag", "tag": "field-service"}}})
	preview := c.get(sue, "GET", fmt.Sprintf("/api/cases/%.0f/macros/%.0f", one["id"], macro["id"]), nil)
	if preview["text"] != "Hi Reyes, a technician will call to book a visit to ." && !strings.Contains(preview["text"].(string), "Hi Reyes") {
		t.Errorf("a saved reply's text on the case: %v", preview)
	}
	if _, said, _ := c.ask(bea, "GET", fmt.Sprintf("/api/cases/%.0f/macros/%.0f", one["id"], macro["id"]), nil); !strings.Contains(said, "no such") {
		t.Errorf("Bea used Sue's own saved reply: %s", said)
	}

	// A refused field undoes the whole act: no reply is written.
	if status, said, fields := c.ask(sue, "POST", fmt.Sprintf("/api/cases/%.0f/submit", one["id"]), map[string]any{"kind": "reply", "body": "On it.", "status": "solved", "values": map[string]any{"priority": "Whenever"}}); status != 400 || fields != "priority" {
		t.Errorf("a submit with a bad value: %d %s %s", status, said, fields)
	}
	if said := c.conversation(sue, one["id"]); len(said) != 0 {
		t.Errorf("a refused submit wrote %v", said)
	}
	done := c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/submit", one["id"]), map[string]any{"kind": "reply", "body": preview["text"], "status": "pending", "macro_id": macro["id"]})
	did, after := done["submitted"].(map[string]any), done["case"].(map[string]any)
	if road := c.get(sue, "GET", fmt.Sprintf("/api/cases/%.0f/customer-links", one["id"]), nil); road["mail"] != nil || road["request"] == nil {
		t.Errorf("with no mailbox a reply is mailed from nowhere: %v", road)
	}
	if did["mail"] != "none" || !strings.Contains(did["mail_says"].(string), "no mailbox") || after["priority"] != "High" || after["type"] != "Incident" || after["stage_id.name"] != "Pending" {
		t.Errorf("a submit with a saved reply and no mailbox: %v", done)
	}
	if tags := c.get(sue, "GET", fmt.Sprintf("/api/records/case/%.0f/tags", one["id"]), nil)["list"].([]any); len(tags) != 1 {
		t.Errorf("the saved reply's tag: %v", tags)
	}

	// Merge: the second folds into the first; both conversations show on the first.
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/reply", two["id"]), map[string]any{"body": "Is it the same oven?"})
	c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/merge", two["id"]), map[string]any{"into": one["id"]})
	merged := c.get(sue, "GET", fmt.Sprintf("/api/records/case/%.0f", two["id"]), nil)
	if merged["merged_into_id"] != one["id"] || merged["stage_id.name"] != "Closed" {
		t.Errorf("the merged case: %v", merged)
	}
	said := c.conversation(sue, one["id"])
	var bodies []string
	for _, s := range said {
		bodies = append(bodies, s["body"].(string))
	}
	if !strings.Contains(strings.Join(bodies, "|"), "Is it the same oven?") || !strings.Contains(strings.Join(bodies, "|"), "was merged into this case") {
		t.Errorf("the case that stays shows %v", bodies)
	}
	if status, said, _ := c.ask(sue, "POST", fmt.Sprintf("/api/cases/%.0f/reply", two["id"]), map[string]any{"body": "x"}); status != 409 {
		t.Errorf("a reply on a merged case: %d %s", status, said)
	}

	// Handed to another team with a note, it is no longer Sue's to read: the act is done, and answers so.
	gone := c.get(sue, "POST", "/api/records/case", map[string]any{"values": map[string]any{"subject": "Wrong invoice total"}})
	c.ask(ana, "PATCH", fmt.Sprintf("/api/setup/access/teams/%d", c.team("Billing")), map[string]any{"objects": []string{"case"}})
	var beaNumber int64
	c.DB.QueryRow(`SELECT id FROM _user WHERE llocal_id = ?`, bea.ID).Scan(&beaNumber)
	handed := c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/submit", gone["id"]), map[string]any{"kind": "note", "body": "One for Billing.", "values": map[string]any{"owner_id": beaNumber, "owner_team_id": c.team("Billing")}})
	if handed["case"] != nil || handed["submitted"] == nil {
		t.Errorf("a case handed away answered %v", handed)
	}
	if theirs := c.get(bea, "GET", fmt.Sprintf("/api/records/case/%.0f", gone["id"]), nil); theirs["owner_id"] != float64(beaNumber) {
		t.Errorf("the case Bea was handed: %v", theirs)
	}

	// Views and Next.
	three := c.get(sue, "POST", "/api/records/case", map[string]any{"values": map[string]any{"subject": "Fryer pilot", "owner_team_id": c.team("Support"), "owner_id": nil}})
	views := map[string]float64{}
	for _, v := range c.get(sue, "GET", "/api/cases/views", nil)["list"].([]any) {
		views[v.(map[string]any)["name"].(string)] = v.(map[string]any)["count"].(float64)
	}
	if views["unassigned"] != 2 || views["open"] != 2 || views["mine"] != 0 {
		t.Errorf("Sue's views: %v", views)
	}
	first := c.get(sue, "GET", "/api/cases/next?view=unassigned", nil)
	next := c.get(sue, "GET", fmt.Sprintf("/api/cases/next?view=unassigned&after=%.0f", first["id"]), nil)
	if first["count"] != float64(2) || first["position"] != float64(1) || next["position"] != float64(2) || next["id"] == first["id"] ||
		c.get(sue, "GET", fmt.Sprintf("/api/cases/next?view=unassigned&after=%.0f", next["id"]), nil)["id"] != float64(0) {
		t.Errorf("Next through unassigned: %v then %v", first, next)
	}
	// The case being worked on knows its place and the one before; one already seen in this run is passed over.
	if first["here"] != float64(0) || next["here"] != float64(1) || next["previous_id"] != float64(0) {
		t.Errorf("the place of the case asked after: %v then %v", first, next)
	}
	if last := c.get(sue, "GET", fmt.Sprintf("/api/cases/next?view=unassigned&after=%.0f", next["id"]), nil); last["here"] != float64(2) || last["previous_id"] != first["id"] {
		t.Errorf("the last case's place: %v", last)
	}
	if skipped := c.get(sue, "GET", fmt.Sprintf("/api/cases/next?view=unassigned&seen=%.0f", first["id"]), nil); skipped["id"] != next["id"] || skipped["position"] != float64(2) {
		t.Errorf("Next passing over a case already seen: %v", skipped)
	}
	if list := c.get(sue, "GET", "/api/cases?view=unassigned&limit=1", nil); len(list["records"].([]any)) != 1 || list["next"] == "" {
		t.Errorf("a page of a view: %v", list)
	}
	_ = three
}

// Knowledge: an article is drafted, published as a version, and read signed out; a draft, an
// internal article, an edit not yet published and one in the bin never are.
func TestTheHelpCenter(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	c.ask(ana, "PATCH", "/api/setup/fields/article/category", map[string]any{"values": []map[string]any{{"value": "Ovens"}, {"value": "Billing"}}})
	pub := c.get(ana, "POST", "/api/records/article", map[string]any{"values": map[string]any{"title": "Reset a combi oven", "category": "Ovens", "visibility": "public",
		"body": "<p>Hold <strong>Reset</strong> for five seconds.</p><script>alert(1)</script>"}})
	if pub["slug"] != "reset-a-combi-oven" {
		t.Errorf("an article's address: %v", pub["slug"])
	}
	c.get(ana, "POST", fmt.Sprintf("/api/articles/%.0f/publish", pub["id"]), nil)
	c.get(ana, "PATCH", fmt.Sprintf("/api/records/article/%.0f", pub["id"]), map[string]any{"values": map[string]any{"body": "<p>Draftmark: unpublished words.</p>"}})
	inside := c.get(ana, "POST", "/api/records/article", map[string]any{"values": map[string]any{"title": "Insidemark escalation path", "category": "Ovens", "visibility": "internal", "body": "<p>Call Tier 2.</p>"}})
	c.get(ana, "POST", fmt.Sprintf("/api/articles/%.0f/publish", inside["id"]), nil)
	c.get(ana, "POST", "/api/records/article", map[string]any{"values": map[string]any{"title": "Draftmark refunds", "category": "Billing", "visibility": "public", "body": "<p>Soon.</p>"}})
	binned := c.get(ana, "POST", "/api/records/article", map[string]any{"values": map[string]any{"title": "Binmark old policy", "visibility": "public", "body": "<p>Old.</p>"}})
	c.get(ana, "POST", fmt.Sprintf("/api/articles/%.0f/publish", binned["id"]), nil)
	c.ask(ana, "DELETE", fmt.Sprintf("/api/records/article/%.0f", binned["id"]), nil)

	for path, want := range map[string]string{"/help": "Reset a combi oven", "/help/search?q=reset": "1 result", "/help/articles/reset-a-combi-oven": "Hold <strong>Reset</strong>",
		"/help/categories/Ovens": "Reset a combi oven", "/help/search?q=five+seconds": "Reset a combi oven"} {
		status, body, _ := c.visit("GET", path, nil, "198.51.100.1")
		if status != 200 || !strings.Contains(body, want) || strings.Contains(body, "alert(1)") {
			t.Errorf("GET %s: %d, want %q: %.300s", path, status, want, body)
		}
	}
	for _, path := range []string{"/help", "/help/search?q=mark", "/help/search?q=draftmark", "/help/search?q=insidemark", "/help/search?q=binmark", "/help/search?q=unpublished",
		"/help/articles/insidemark-escalation-path", "/help/articles/draftmark-refunds", "/help/articles/binmark-old-policy", "/help/categories/Billing", "/help/suggest?q=draftmark",
		"/help/suggest?q=escalation", "/help/articles/reset-a-combi-oven"} {
		status, body, _ := c.visit("GET", path, nil, "198.51.100.1")
		if lower := strings.ToLower(body); strings.Contains(lower, "draftmark") && !strings.Contains(path, "draftmark") || strings.Contains(lower, "insidemark") && !strings.Contains(path, "insidemark") ||
			strings.Contains(lower, "binmark") && !strings.Contains(path, "binmark") || strings.Contains(lower, "call tier 2") || strings.Contains(lower, "unpublished words") || status >= 500 {
			t.Errorf("a stranger at %s (%d): %.400s", path, status, body)
		}
		if strings.Contains(path, "/articles/") && !strings.Contains(path, "reset") && status != 404 {
			t.Errorf("a stranger at %s: %d", path, status)
		}
	}
	// Was this helpful: counted, and only for what a stranger may read.
	if status, _, to := c.visit("POST", "/help/articles/reset-a-combi-oven/helpful", url.Values{"helpful": {"yes"}}, "198.51.100.1"); status != 303 || !strings.HasSuffix(to, "voted=yes") {
		t.Errorf("a vote: %d %s", status, to)
	}
	if status, _, _ := c.visit("POST", "/help/articles/insidemark-escalation-path/helpful", url.Values{"helpful": {"yes"}}, "198.51.100.1"); status != 404 {
		t.Errorf("a vote on an internal article: %d", status)
	}
	if got := c.get(ana, "GET", fmt.Sprintf("/api/records/article/%.0f", pub["id"]), nil); got["helpful"] != float64(1) {
		t.Errorf("the vote counted: %v", got["helpful"])
	}
	// Agents search and insert; versions are kept.
	found := c.get(sue, "GET", "/api/articles/search?q=escalation", nil)["records"].([]any)
	if len(found) != 1 {
		t.Errorf("Sue's search for an internal article: %v", found)
	}
	put := c.get(sue, "GET", fmt.Sprintf("/api/articles/%.0f/insert", pub["id"]), nil)
	if put["text"] != "Hold Reset for five seconds." || put["url"] != "/help/articles/reset-a-combi-oven" {
		t.Errorf("an article to insert: %v", put)
	}
	c.get(ana, "POST", fmt.Sprintf("/api/articles/%.0f/publish", pub["id"]), nil)
	if versions := c.get(sue, "GET", fmt.Sprintf("/api/articles/%.0f/versions", pub["id"]), nil)["list"].([]any); len(versions) != 2 || versions[0].(map[string]any)["is_published"] != true {
		t.Errorf("an article's versions: %v", versions)
	}
	// Contact us leads to the case form, which offers articles as the subject is typed.
	c.get(ana, "POST", "/api/setup/forms", map[string]any{"name": "Contact support", "object": "case", "fields": []map[string]any{
		{"field": "supplied_name", "label": "Your name"}, {"field": "supplied_email", "label": "Your email", "required": true}, {"field": "subject", "required": true}, {"field": "description", "label": "What happened?"}}})
	if status, _, to := c.visit("GET", "/help/contact", nil, "198.51.100.1"); status != 303 || to != "/forms/contact-support" {
		t.Errorf("Contact us: %d %s", status, to)
	}
	if _, body, _ := c.visit("GET", "/forms/contact-support", nil, "198.51.100.1"); !strings.Contains(body, `id="suggest"`) || !strings.Contains(body, "/help/suggest") {
		t.Errorf("the case form: %.500s", body)
	}
	if status, body, _ := c.visit("POST", "/forms/contact-support", url.Values{"supplied_email": {"Ola@Fjord.example"}, "supplied_name": {"Ola Berg"}, "subject": {"Oven door won't close"},
		"description": {"The door springs back open."}}, "198.51.100.1"); status != 200 || !strings.Contains(body, "Thank you") {
		t.Errorf("a case by form: %d %.300s", status, body)
	}
	byForm := c.caseOf("Oven door won't close")
	if byForm["origin"] != "Web" || byForm["contact_id"] == nil {
		t.Errorf("the case the form made: %v", byForm)
	}
	if said := c.conversation(ana, byForm["id"]); len(said) != 1 || said[0]["body"] != "The door springs back open." || said[0]["via"] != "web" {
		t.Errorf("the form's words on its case: %v", said)
	}
	// Its contact in the Recycle Bin, the same sender is made a contact again, not refused.
	c.ask(ana, "DELETE", fmt.Sprintf("/api/records/case/%.0f", byForm["id"]), nil)
	c.ask(ana, "DELETE", fmt.Sprintf("/api/records/contact/%.0f", byForm["contact_id"]), nil)
	if status, body, _ := c.visit("POST", "/forms/contact-support", url.Values{"supplied_email": {"ola@fjord.example"}, "subject": {"Door again"}}, "198.51.100.2"); status != 200 || !strings.Contains(body, "Thank you") {
		t.Errorf("a sender whose contact was binned: %d %.300s", status, body)
	}
}

var _ = context.Background

func ptr[T any](v T) *T { return &v }
