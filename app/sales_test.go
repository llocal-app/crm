package app

import (
	"context"
	"fmt"
	"maps"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	base "github.com/llocal-app/crm/base/engine"
)

// send posts a form from the open web: nobody signed in, from an address.
func (c *crm) send(slug string, fields url.Values, from string) (int, string) {
	c.t.Helper()
	r := httptest.NewRequest("POST", "/forms/"+slug, strings.NewReader(fields.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("X-Real-IP", from)
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

func (c *crm) count(query string, args ...any) (n int) {
	c.t.Helper()
	if err := c.DB.QueryRow(query, args...).Scan(&n); err != nil {
		c.t.Fatal(err, query)
	}
	return n
}

func num(v any) int64 { return int64(v.(float64)) }

// What the screens do from a form to a quote: a submission makes a lead, a second one
// matches it, a trap and a flood are dropped; the lead is caught as a duplicate, converted
// into an account by its domain with an opportunity; products are added and the amount
// follows them; a move that lacks a reason is refused with what it needs; the deal is won;
// a quote is made and printed.
func TestFromAFormToAQuote(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	campaign := c.get(ana, "POST", "/api/records/campaign", map[string]any{"values": map[string]any{"name": "Webinar", "type": "Webinar"}})
	form := c.get(ana, "POST", "/api/setup/forms", map[string]any{"name": "Talk to sales", "object": "lead", "consent_text": "You may email me.",
		"campaign_id": campaign["id"], "fields": []map[string]any{{"field": "first_name", "label": "First name"}, {"field": "last_name", "required": true},
			{"field": "email", "required": true}, {"field": "company"}, {"field": "industry"}}})
	if form["slug"] != "talk-to-sales" || form["link"] != "https://crm.example.llocal.app/forms/talk-to-sales" || !strings.Contains(form["snippet"].(string), "<iframe") {
		t.Fatalf("a form: %v", form)
	}
	form["name"] = "Ask sales"
	delete(form, "slug")
	if named := c.get(ana, "PATCH", fmt.Sprint("/api/setup/forms/", form["id"]), form); named["name"] != "Ask sales" || named["slug"] != "talk-to-sales" {
		t.Errorf("a form of another name moved to another address: %v", named)
	}
	page := httptest.NewRecorder()
	c.ServeHTTP(page, httptest.NewRequest("GET", "/forms/talk-to-sales", nil))
	if page.Code != 200 || !strings.Contains(page.Body.String(), `name="email"`) || !strings.Contains(page.Body.String(), "Retail") || !strings.Contains(page.Body.String(), "homepage") {
		t.Fatalf("the form's page: %d %s", page.Code, page.Body)
	}
	dana := url.Values{"first_name": {"Dana"}, "last_name": {"Reyes"}, "email": {"Dana@Acme.example"}, "company": {"Acme Supply"}, "industry": {"Retail"},
		"consent": {"true"}, "owner_id": {"2"}, "description": {"not a field of this form"}}
	status, thanks := c.send("talk-to-sales", dana, "198.51.100.7")
	if status != 200 || !strings.Contains(thanks, "Thank you") {
		t.Fatalf("a submission: %d %s", status, thanks)
	}
	again, said := c.send("talk-to-sales", dana, "198.51.100.7")
	if again != status || said != thanks {
		t.Errorf("a second submission is told something else: %d %s", again, said)
	}
	if code, _ := c.send("talk-to-sales", url.Values{"last_name": {"Bot"}, "email": {"bot@spam.example"}, "homepage": {"http://spam.example"}}, "198.51.100.8"); code != 200 {
		t.Errorf("a filled trap: %d", code)
	}
	if code, body := c.send("talk-to-sales", url.Values{"first_name": {"No"}}, "198.51.100.9"); code != 400 || !strings.Contains(body, "Last name is needed.") || !strings.Contains(body, `value="No"`) {
		t.Errorf("a submission without what is needed: %d %s", code, body)
	}
	for i := range 12 {
		code, _ := c.send("talk-to-sales", url.Values{"last_name": {"Flood"}, "email": {fmt.Sprintf("f%d@flood.example", i)}}, "203.0.113.5")
		if i >= 10 && code != 429 || i < 10 && code != 200 {
			t.Errorf("submission %d from one address: %d", i+1, code)
		}
	}
	leads := c.get(ana, "GET", "/api/records/lead?filter=email+%3D+dana%40acme.example&fields=name,source,owner_id", nil)["records"].([]any)
	// It is the form's, given to whoever made the form, whatever owner the sender sent.
	if len(leads) != 1 || leads[0].(map[string]any)["source"] != "Web" || leads[0].(map[string]any)["owner_id.name"] != "Ana Ortiz" {
		t.Fatalf("the leads a form made: %v", leads)
	}
	lead := num(leads[0].(map[string]any)["id"])
	if n := c.count(`SELECT count(*) FROM record WHERE created_through = 'form' AND object_id = 6`); n != 11 {
		t.Errorf("%d leads came through the form; one is Dana's, ten the flood's", n)
	}
	if n := c.count(`SELECT count(*) FROM form_submission WHERE record_id = ? AND consent_text = 'You may email me.' AND answers NOT LIKE '%owner%'`, lead); n != 2 {
		t.Errorf("Dana's submissions kept: %d", n)
	}
	if summary := c.get(ana, "GET", fmt.Sprint("/api/campaigns/", campaign["id"], "/summary"), nil); summary["members"].(map[string]any)["count"] != float64(11) || summary["leads"] != float64(11) {
		t.Errorf("the campaign: %v", summary)
	}

	// Ben makes the same person by hand: "this looks like Dana Reyes".
	looks := c.get(ben, "GET", "/api/duplicates/lead?first_name=Dana&last_name=Reyes&email=dana%40acme.example", nil)["matches"].([]any)
	if len(looks) != 1 || looks[0].(map[string]any)["name"] != "Dana Reyes" || looks[0].(map[string]any)["account"] != "Acme Supply" || looks[0].(map[string]any)["why"] != "email" {
		t.Errorf("a duplicate on create: %v", looks)
	}

	// Convert, into the account that has her domain, with an opportunity.
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme"}})
	c.get(ana, "PUT", fmt.Sprint("/api/accounts/", acme["id"], "/domains"), map[string]any{"domains": []string{"acme.example"}})
	offer := c.get(ben, "GET", fmt.Sprint("/api/leads/", lead, "/convert"), nil)
	if accounts := offer["accounts"].([]any); len(accounts) != 1 || accounts[0].(map[string]any)["why"] != "domain" || offer["account"].(map[string]any)["industry"] != "Retail" {
		t.Errorf("what Convert offers: %v", offer)
	}
	done := c.get(ben, "POST", fmt.Sprint("/api/leads/", lead, "/convert"), map[string]any{"account_id": acme["id"], "opportunity": map[string]any{"name": "Acme: 40 seats", "close_date": "2027-01-31"}})
	if done["contact"].(map[string]any)["name"] != "Dana Reyes" || done["account"].(map[string]any)["name"] != "Acme" || done["opportunity"].(map[string]any)["name"] != "Acme: 40 seats" {
		t.Fatalf("a conversion: %v", done)
	}
	deal := num(done["opportunity"].(map[string]any)["id"])
	contact := c.get(ben, "GET", fmt.Sprint("/api/records/contact/", lead), nil)
	if contact["account_id"] != acme["id"] || contact["converted_at"] == nil || num(contact["converted_opportunity_id"]) != deal {
		t.Errorf("the contact she became: %v", contact)
	}
	if listed := c.get(ben, "GET", "/api/records/lead?filter=is_converted+%3D+false&q=reyes", nil)["records"].([]any); len(listed) != 0 {
		t.Errorf("a converted lead is still listed: %v", listed)
	}
	if status, said, _ := c.ask(ben, "POST", fmt.Sprint("/api/leads/", lead, "/convert"), map[string]any{}); status != 404 {
		t.Errorf("converting a contact: %d %s", status, said)
	}
	roles := c.get(ben, "GET", fmt.Sprint("/api/records/opportunity_contact_role?filter=opportunity_id+%3D+", deal, "&fields=contact_id,is_primary"), nil)["records"].([]any)
	if len(roles) != 1 || roles[0].(map[string]any)["is_primary"] != true {
		t.Errorf("her role on the deal: %v", roles)
	}

	// Products from a price book; the amount is their total, and is typed only while there are none.
	c.get(ben, "PATCH", fmt.Sprint("/api/records/opportunity/", deal), map[string]any{"values": map[string]any{"amount": 900000}})
	seat := c.get(ana, "POST", "/api/records/product", map[string]any{"values": map[string]any{"name": "Seat, annual", "code": "SEAT-Y"}})
	entry := c.get(ana, "POST", "/api/records/price_book_entry", map[string]any{"values": map[string]any{"price_book_id": 1, "product_id": seat["id"], "unit_price": 12000}})
	lines := c.get(ben, "POST", fmt.Sprint("/api/opportunities/", deal, "/products"), map[string]any{"lines": []map[string]any{
		{"entry_id": entry["id"], "quantity": 40, "unit_price": 11000, "discount_percent": 5}, {"name": "Onboarding", "unit_price": 50000}}})
	got := lines["lines"].([]any)
	if amount := lines["opportunity"].(map[string]any)["amount"]; amount != float64(468000) || len(got) != 2 || got[0].(map[string]any)["list_price"] != float64(12000) ||
		got[0].(map[string]any)["total"] != float64(418000) || got[0].(map[string]any)["subtotal"] != float64(440000) {
		t.Fatalf("lines added over a typed amount: %v", lines)
	}
	read := func() map[string]any {
		return c.get(ben, "GET", fmt.Sprint("/api/records/opportunity/", deal, "?fields=amount,has_manual_amount"), nil)
	}
	amount := func() any { return read()["amount"] }
	seats, onboarding := num(got[0].(map[string]any)["id"]), num(got[1].(map[string]any)["id"])
	c.get(ben, "PATCH", fmt.Sprint("/api/records/opportunity_line_item/", onboarding), map[string]any{"values": map[string]any{"quantity": 2}})
	if amount() != float64(518000) {
		t.Errorf("a line's quantity changed: the amount is %v", amount())
	}
	c.get(ben, "PATCH", fmt.Sprint("/api/records/opportunity_line_item/", seats), map[string]any{"values": map[string]any{"discount_percent": 10}})
	if amount() != float64(496000) {
		t.Errorf("a line's discount changed: the amount is %v", amount())
	}
	if status, said, fields := c.ask(ben, "PATCH", fmt.Sprint("/api/records/opportunity/", deal), map[string]any{"values": map[string]any{"amount": 500000}}); status != 400 ||
		said != "This opportunity’s amount is its products’ total. Change a product to change it." || fields != "amount" {
		t.Errorf("an amount typed over its products: %d %s %s", status, said, fields)
	}
	if text, failed := c.call(ben, "update_record", map[string]any{"object": "opportunity", "id": deal, "values": map[string]any{"amount": nil}}); !failed || !strings.Contains(text, "its products’ total") {
		t.Errorf("an amount blanked by a tool: %s", text)
	}
	c.get(ben, "PATCH", fmt.Sprint("/api/records/opportunity/", deal), map[string]any{"values": map[string]any{"amount": 496000, "next_step": "Call"}})
	if got := read(); got["amount"] != float64(496000) || got["has_manual_amount"] != false {
		t.Errorf("a deal with products: %v", got)
	}
	c.ask(ben, "DELETE", fmt.Sprint("/api/records/opportunity_line_item/", onboarding), nil)
	if amount() != float64(396000) {
		t.Errorf("a line removed: the amount is %v", amount())
	}
	// With its last line gone the amount stays, and is typed from then on.
	c.ask(ben, "DELETE", fmt.Sprint("/api/records/opportunity_line_item/", seats), nil)
	if got := read(); got["amount"] != float64(396000) || got["has_manual_amount"] != true {
		t.Errorf("a deal whose products are gone: %v", got)
	}
	c.get(ben, "PATCH", fmt.Sprint("/api/records/opportunity/", deal), map[string]any{"values": map[string]any{"amount": 418000}})
	lines = c.get(ben, "POST", fmt.Sprint("/api/opportunities/", deal, "/products"), map[string]any{"lines": []map[string]any{
		{"entry_id": entry["id"], "quantity": 40, "unit_price": 11000, "discount_percent": 5}}})
	if amount() != float64(418000) {
		t.Errorf("a line added back: the amount is %v", amount())
	}

	// Path and the filled button: the next stage is a move that can run.
	next := c.get(ben, "GET", fmt.Sprint("/api/records/opportunity/", deal, "/next"), nil)
	if act := next["filled"].(map[string]any); act["kind"] != "move" || act["stage"] != "Qualification" {
		t.Errorf("what the filled button is: %v", next)
	}
	// Closing as lost asks why; the record is left as it was.
	moved := c.get(ben, "POST", fmt.Sprint("/api/records/opportunity/", deal, "/move"), map[string]any{"stage": "Closed Lost"})
	needs := moved["needs"].([]any)
	if moved["moved"] != false || len(needs) != 1 || needs[0].(map[string]any)["field"] != "closed_reason" || needs[0].(map[string]any)["can_do_now"] != true {
		t.Fatalf("a move without its reason: %v", moved)
	}
	if text, failed := c.call(ben, "update_record", map[string]any{"object": "opportunity", "id": deal, "values": map[string]any{"stage_id": "Closed Lost"}}); !failed ||
		text != "Fill in Closed reason to move it to Closed Lost." {
		t.Errorf("the same move through a tool's plain change: %s", text)
	}
	if text, _ := c.call(ben, "move_stage", map[string]any{"object": "opportunity", "id": deal, "stage": "Closed Lost"}); !strings.Contains(text, `"moved":false`) || !strings.Contains(text, "closed_reason") {
		t.Errorf("the move as a tool: %s", text)
	}
	won := c.get(ben, "POST", fmt.Sprint("/api/records/opportunity/", deal, "/move"), map[string]any{"stage": "Closed Won", "values": map[string]any{"closed_reason": "Price"}})
	if record := won["record"].(map[string]any); won["moved"] != true || record["probability"] != float64(100) || record["forecast_category"] != "closed" || record["closed_at"] == nil || record["is_won"] != true {
		t.Errorf("won: %v", won)
	}
	path := c.get(ben, "GET", fmt.Sprint("/api/records/opportunity/", deal, "/path"), nil)
	if stages := path["stages"].([]any); len(stages) != 7 || stages[5].(map[string]any)["is_current"] != true || len(path["spans"].([]any)) != 2 ||
		len(stages[6].(map[string]any)["needs"].([]any)) != 2 {
		t.Errorf("the path: %v", path)
	}

	// The quote, numbered, from the lines, taxed at the company's rate, and the page it prints.
	settings := c.get(ana, "GET", "/api/setup/company", nil)
	settings["tax_rate"] = 8
	c.get(ana, "PUT", "/api/setup/company", settings)
	quote := c.get(ben, "POST", fmt.Sprint("/api/opportunities/", deal, "/quote"), map[string]any{"values": map[string]any{"terms": "Net 30"}})
	q := quote["quote"].(map[string]any)
	if q["number"] != "Q-1" || q["total"] != float64(418000) || q["grand_total"] != float64(451440) || q["contact_id"] != float64(lead) || q["status"] != "Draft" ||
		len(quote["lines"].([]any)) != 1 || quote["account"].(map[string]any)["name"] != "Acme" || quote["company"] == nil {
		t.Fatalf("a quote: %v", quote)
	}
	if text, failed := c.call(ben, "make_quote", map[string]any{"id": deal}); failed || !strings.Contains(text, `"number":"Q-2"`) {
		t.Errorf("a quote through a tool: %s", text)
	}
	printed := c.get(ben, "GET", fmt.Sprint("/api/quotes/", q["id"], "/print"), nil)
	if printed["quote"].(map[string]any)["terms"] != "Net 30" || printed["lines"].([]any)[0].(map[string]any)["name"] != "Seat, annual" {
		t.Errorf("a quote's page: %v", printed)
	}
	// What was sent does not change when the deal does.
	c.get(ben, "POST", fmt.Sprint("/api/opportunities/", deal, "/products"), map[string]any{"lines": []map[string]any{{"name": "Extra", "unit_price": 100}}})
	if again := c.get(ben, "GET", fmt.Sprint("/api/quotes/", q["id"], "/print"), nil); len(again["lines"].([]any)) != 1 {
		t.Errorf("a quote's lines followed the deal's")
	}
	if summary := c.get(ana, "GET", fmt.Sprint("/api/accounts/", acme["id"], "/summary"), nil); summary["people"].(map[string]any)["count"] != float64(1) ||
		summary["opportunities"].(map[string]any)["count"] != float64(0) || summary["domains"].([]any)[0] != "acme.example" {
		t.Errorf("the account's page: %v", summary)
	}
}

// A lead converted into a contact who is already here stays a lead, converted, and the
// contact takes what hung on it; a lead marked Unqualified says why.
func TestConvertIntoAContactAlreadyHere(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	acme := c.get(ben, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme"}})
	dana := c.get(ben, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"first_name": "Dana", "last_name": "Reyes", "email": "dana@acme.example", "account_id": acme["id"]}})
	lead := c.get(ben, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"first_name": "Dana", "last_name": "Reyes", "email": "dana@acme.example", "company": "Acme", "source": "Phone Inquiry"}})
	task := c.get(ben, "POST", "/api/records/task", map[string]any{"values": map[string]any{"subject": "Call back", "who_id": lead["id"]}})
	offer := c.get(ben, "GET", fmt.Sprint("/api/leads/", lead["id"], "/convert"), nil)
	if contacts := offer["contacts"].([]any); len(contacts) != 1 || contacts[0].(map[string]any)["id"] != dana["id"] {
		t.Fatalf("Convert offers %v", offer)
	}
	done := c.get(ben, "POST", fmt.Sprint("/api/leads/", lead["id"], "/convert"), map[string]any{"account_id": acme["id"], "contact_id": dana["id"]})
	if done["contact"].(map[string]any)["id"] != dana["id"] || done["opportunity"] != nil {
		t.Errorf("converted into Dana: %v", done)
	}
	still := c.get(ben, "GET", fmt.Sprint("/api/records/lead/", lead["id"]), nil)
	if still["status"] != "Qualified" || still["contact_id"] != dana["id"] || still["source"] != "Phone Inquiry" || still["converted_at"] == nil {
		t.Errorf("the lead after: %v", still)
	}
	if got := c.get(ben, "GET", fmt.Sprint("/api/records/task/", task["id"]), nil); got["who_id"] != dana["id"] {
		t.Errorf("the task stayed with the lead: %v", got)
	}
	other := c.get(ben, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"last_name": "Junk"}})
	status, said, fields := c.ask(ben, "PATCH", fmt.Sprint("/api/records/lead/", other["id"]), map[string]any{"values": map[string]any{"status": "Unqualified"}})
	if status != 400 || said != "Say why it is unqualified." || fields != "unqualified_reason" {
		t.Errorf("unqualified with no reason: %d %s %s", status, said, fields)
	}
	c.get(ben, "PATCH", fmt.Sprint("/api/records/lead/", other["id"]), map[string]any{"values": map[string]any{"status": "Unqualified", "unqualified_reason": "Junk"}})
	if next := c.get(ben, "GET", fmt.Sprint("/api/records/lead/", other["id"], "/next"), nil); next["filled"].(map[string]any)["kind"] != "convert" {
		t.Errorf("a lead's filled button: %v", next)
	}
}

// A merge folds two contacts, or two accounts, field by field, and moves what pointed at the
// one that goes, activities included.
func TestAMergeMovesActivities(t *testing.T) {
	c := start(t)
	c.roster(ana)
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme"}})
	again := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme Inc", "phone": "307-555-0100"}})
	c.get(ana, "PUT", fmt.Sprint("/api/accounts/", again["id"], "/domains"), map[string]any{"domains": []string{"acme.example"}})
	keep := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Reyes", "account_id": acme["id"]}})
	lose := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"first_name": "Dana", "last_name": "Reyes", "email": "dana@acme.example", "account_id": again["id"]}})
	call := c.get(ana, "POST", "/api/records/task", map[string]any{"values": map[string]any{"subject": "Call Dana", "who_id": lose["id"], "what_id": again["id"]}})
	looks := c.get(ana, "GET", fmt.Sprint("/api/duplicates/contact?last_name=Reyes&account_id=", acme["id"], "&except=", keep["id"]), nil)["matches"].([]any)
	if len(looks) != 0 {
		t.Errorf("a different account is no duplicate: %v", looks)
	}
	c.get(ana, "POST", fmt.Sprint("/api/records/contact/", keep["id"], "/merge"), map[string]any{"from": lose["id"], "values": map[string]any{"first_name": "Dana", "email": "dana@acme.example"}})
	c.get(ana, "POST", fmt.Sprint("/api/records/account/", acme["id"], "/merge"), map[string]any{"from": again["id"], "values": map[string]any{"phone": "307-555-0100"}})
	task := c.get(ana, "GET", fmt.Sprint("/api/records/task/", call["id"]), nil)
	if task["who_id"] != keep["id"] || task["what_id"] != acme["id"] {
		t.Errorf("the task after both merges: %v", task)
	}
	if summary := c.get(ana, "GET", fmt.Sprint("/api/accounts/", acme["id"], "/summary"), nil); summary["domains"].([]any)[0] != "acme.example" || summary["account"].(map[string]any)["phone"] != "307-555-0100" {
		t.Errorf("the account after the merge: %v", summary)
	}
}

// Points for field values, for joining a campaign and for each activity, kept by the job, and what earned them.
func TestLeadScoring(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	if status, said, _ := c.ask(ana, "PUT", "/api/setup/scoring", map[string]any{"rules": []map[string]any{{"name": "Hot", "criteria": `ISPICKVAL(rating, "Hot")`, "points": 50},
		{"name": "Retail", "criteria": `ISPICKVAL(industry, "Retail")`, "points": 15}, {"name": "Joined a campaign", "activity": "joined_campaign", "points": 10},
		{"name": "Talked", "activity": "had_activity", "points": 5}}}); status != 204 {
		t.Fatalf("scoring set: %d %s", status, said)
	}
	if status, said, _ := c.ask(ana, "PUT", "/api/setup/scoring", map[string]any{"rules": []map[string]any{{"name": "Bad", "criteria": "nothing__c = 1", "points": 1}}}); status != 400 || !strings.Contains(said, "Bad") {
		t.Errorf("a rule that can't be read: %d %s", status, said)
	}
	if status, _, _ := c.ask(ben, "PUT", "/api/setup/scoring", map[string]any{"rules": []map[string]any{}}); status != 403 {
		t.Errorf("scoring set by someone who is no Admin: %d", status)
	}
	hot := c.get(ben, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"last_name": "Hot", "rating": "Hot", "industry": "Retail"}})
	campaign := c.get(ana, "POST", "/api/records/campaign", map[string]any{"values": map[string]any{"name": "Webinar"}})
	if added := c.get(ana, "POST", fmt.Sprint("/api/campaigns/", campaign["id"], "/members"), map[string]any{"person_ids": []any{hot["id"], hot["id"]}}); added["added"] != float64(1) || added["already"] != float64(1) {
		t.Errorf("members added: %v", added)
	}
	c.get(ben, "POST", fmt.Sprint("/api/records/lead/", hot["id"], "/activities"), map[string]any{"kind": "note", "body": "Asked for the catalog"})
	c.get(ben, "POST", fmt.Sprint("/api/records/lead/", hot["id"], "/activities"), map[string]any{"kind": "note", "body": "Called back"})
	for c.get(ana, "POST", "/api/work", nil)["more"] == true {
	}
	score := c.get(ben, "GET", fmt.Sprint("/api/records/lead/", hot["id"], "/score"), nil)
	if score["score"] != float64(85) || score["rating"] != "Hot" || len(score["reasons"].([]any)) != 4 || score["reasons"].([]any)[0].(map[string]any)["name"] != "Hot" {
		t.Errorf("the score: %v", score)
	}

	// What a change to the rules would do, before it is saved: how the leads would fall across
	// scores, and how many each rule touches. A rule switched off, and one about a contact's
	// field, earn a lead nothing. Nothing is written.
	c.get(ben, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"last_name": "Cold"}})
	rules := []map[string]any{{"name": "Hot", "criteria": `ISPICKVAL(rating, "Hot")`, "points": 60}, {"name": "Anyone", "criteria": "NOT(ISBLANK(last_name))", "points": 5},
		{"name": "Off", "criteria": "NOT(ISBLANK(last_name))", "points": 100, "is_active": false}, {"name": "A contact's", "criteria": "NOT(ISBLANK(department))", "points": 7}}
	spread := c.get(ana, "POST", "/api/setup/scoring/spread", map[string]any{"rules": rules})
	if fmt.Sprint(spread["records"], spread["scores"], spread["touches"]) != "2 [[5 1] [65 1]] [1 2 0 0]" {
		t.Errorf("the spread: %v", spread)
	}
	if status, said, _ := c.ask(ana, "POST", "/api/setup/scoring/spread", map[string]any{"rules": []map[string]any{{"name": "Bad", "criteria": "nothing__c = 1", "points": 1}}}); status != 400 || !strings.Contains(said, "Bad") {
		t.Errorf("the spread of a rule that can't be read: %d %s", status, said)
	}
	if status, _, _ := c.ask(ben, "POST", "/api/setup/scoring/spread", map[string]any{"rules": rules}); status != 403 {
		t.Errorf("the spread, for someone who is no Admin: %d", status)
	}
	if again := c.get(ben, "GET", fmt.Sprint("/api/records/lead/", hot["id"], "/score"), nil); again["score"] != float64(85) {
		t.Errorf("a spread wrote a score: %v", again)
	}

	// Where Warm and Hot begin is the company's: 40 and 70 until it says otherwise.
	if set := c.get(ana, "GET", "/api/setup/scoring", nil); set["warm"] != float64(40) || set["hot"] != float64(70) {
		t.Errorf("the bands at first: %v %v", set["warm"], set["hot"])
	}
	saved := c.get(ana, "GET", "/api/setup/scoring", nil)["rules"]
	if status, said, _ := c.ask(ana, "PUT", "/api/setup/scoring", map[string]any{"rules": saved, "warm": 50, "hot": 90}); status != 204 {
		t.Fatalf("bands set: %d %s", status, said)
	}
	if status, said, _ := c.ask(ana, "PUT", "/api/setup/scoring", map[string]any{"rules": saved, "warm": 90, "hot": 50}); status != 400 || said != "Warm begins above nothing, and Hot above Warm." {
		t.Errorf("Hot under Warm: %d %s", status, said)
	}
	if again := c.get(ben, "GET", fmt.Sprint("/api/records/lead/", hot["id"], "/score"), nil); again["rating"] != "Warm" {
		t.Errorf("85 with Hot from 90: %v", again["rating"])
	}
}

// Setup's pipelines: a second one with its own stages, needs and fields; its board.
func TestASecondPipeline(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	saved := c.get(ana, "PUT", "/api/setup/pipelines", map[string]any{"object": "opportunity", "name": "Renewals", "fields": []string{"name", "amount", "close_date", "next_step"},
		"stages": []map[string]any{{"name": "Due", "category": "open", "probability": 50, "forecast_category": "commit", "needs": []map[string]any{{"field": "next_step", "is_blocking": true}}},
			{"name": "Renewed", "category": "won", "probability": 100, "forecast_category": "closed"}, {"name": "Lapsed", "category": "lost", "probability": 0, "forecast_category": "omitted"}}})
	pipelines := c.get(ana, "GET", "/api/setup/pipelines/opportunity", nil)["list"].([]any)
	if len(pipelines) != 2 || len(pipelines[1].(map[string]any)["fields"].([]any)) != 4 {
		t.Fatalf("the pipelines: %v", pipelines)
	}
	status, said, _ := c.ask(ben, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Renewal", "close_date": "2027-03-31", "stage_id": "Due", "amount": 1000}})
	if status != 400 || said != "Fill in Next step to move it to Due." {
		t.Errorf("made in a stage that asks for a next step: %d %s", status, said)
	}
	c.get(ben, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Renewal", "close_date": "2027-03-31", "stage_id": "Due", "amount": 1000, "next_step": "Call"}})
	c.get(ben, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "New deal", "close_date": "2027-03-31", "amount": 5000}})
	board := c.get(ben, "GET", fmt.Sprint("/api/board/opportunity?pipeline=", saved["id"]), nil)
	columns := board["columns"].([]any)
	if len(columns) != 1 || columns[0].(map[string]any)["label"] != "Due" || board["open"].(map[string]any)["sums"].(map[string]any)["amount"] != float64(1000) ||
		len(board["won"].([]any)) != 1 || len(board["lost"].([]any)) != 1 {
		t.Errorf("the renewals' board: %v", board)
	}
	if record := c.get(ben, "GET", "/api/board/opportunity", nil)["columns"].([]any)[0].(map[string]any); record["count"] != float64(1) || record["records"].([]any)[0].(map[string]any)["name"] != "New deal" {
		t.Errorf("the default board: %v", record)
	}
}

// The sales tools an agent has: each is its route, and those that read write nothing.
func TestTheSalesTools(t *testing.T) {
	c := start(t)
	c.roster(ana)
	lead := c.get(ana, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"last_name": "Reyes", "email": "dana@acme.example", "company": "Acme"}})
	c.call(ana, "find_duplicates", map[string]any{"object": "lead", "email": "x@y.example"})
	if c.writes(func() {
		for tool, arguments := range map[string]map[string]any{"find_duplicates": {"object": "lead", "email": "dana@acme.example"}, "read_forecast": {"months": 1}} {
			if text, failed := c.call(ana, tool, arguments); failed || tool == "find_duplicates" && !strings.Contains(text, `"why":"email"`) {
				t.Errorf("%s: %s", tool, text)
			}
		}
	}) {
		t.Error("a sales tool that reads wrote to the file")
	}
	text, failed := c.call(ana, "convert_lead", map[string]any{"id": lead["id"], "opportunity": map[string]any{"name": "Acme: seats", "close_date": "2027-01-31"}})
	if failed || !strings.Contains(text, `"name":"Acme: seats"`) {
		t.Fatalf("convert_lead: %s", text)
	}
	var deal float64
	c.DB.QueryRow(`SELECT id FROM record WHERE object_id = 8`).Scan(&deal)
	if text, failed := c.call(ana, "add_products", map[string]any{"id": deal, "lines": []map[string]any{{"name": "Onboarding", "unit_price": 50000, "quantity": 2}}}); failed ||
		!strings.Contains(text, `"amount":100000`) {
		t.Errorf("add_products: %s", text)
	}
}

// The filled button reads a record's open tasks as its timeline does: a call about a lead or
// a contact is tied to them by who_id, a task on a deal by what_id.
func TestTheFilledButtonFindsATaskByWhoItIsWith(t *testing.T) {
	c := start(t)
	c.roster(ana)
	lead := c.get(ana, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"last_name": "Castillo", "company": "Castillo Catering"}})
	c.get(ana, "POST", "/api/tasks", map[string]any{"subject": "Call Renee back", "type": "Call", "due_date": "2026-01-02", "who_id": lead["id"]})
	next := c.get(ana, "GET", fmt.Sprint("/api/records/lead/", lead["id"], "/next"), nil)
	if filled := next["filled"].(map[string]any); filled["kind"] != "task" || filled["task"].(map[string]any)["subject"] != "Call Renee back" {
		t.Errorf("a lead's overdue call is not its filled button: %v", next)
	}
	contact := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Reyes"}})
	c.get(ana, "POST", "/api/tasks", map[string]any{"subject": "Email Dana", "type": "Email", "due_date": "2099-01-02", "who_id": contact["id"]})
	if next := c.get(ana, "GET", fmt.Sprint("/api/records/contact/", contact["id"], "/next"), nil); next["next_task"] == nil || next["next_task"].(map[string]any)["subject"] != "Email Dana" {
		t.Errorf("a contact's next task: %v", next)
	}
}

// A lead is scored in the write that makes or changes it, whichever way it comes: the API
// (which the tools and an import call), a bulk change, a form, a flow's step, and a convert.
// Nothing waits for the hourly walk.
func TestALeadIsScoredHoweverItComes(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	if status, said, _ := c.ask(ana, "PUT", "/api/setup/scoring", map[string]any{"rules": []map[string]any{{"name": "Web", "criteria": `ISPICKVAL(source, "Web")`, "points": 25},
		{"name": "Retail", "criteria": `ISPICKVAL(industry, "Retail")`, "points": 10}}}); status != 204 {
		t.Fatalf("scoring set: %d %s", status, said)
	}
	score := func(id any) any {
		return c.get(ana, "GET", fmt.Sprint("/api/records/lead/", id, "?fields=score"), nil)["score"]
	}

	made := c.get(ben, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"last_name": "Okafor", "source": "Web"}})
	if s := score(made["id"]); s != float64(25) {
		t.Errorf("made through the API: %v", s)
	}
	if status, said, _ := c.ask(ben, "POST", "/api/records/lead/bulk", map[string]any{"ids": []any{made["id"]}, "values": map[string]any{"industry": "Retail"}}); status != 204 {
		t.Fatalf("bulk: %d %s", status, said)
	}
	if s := score(made["id"]); s != float64(35) {
		t.Errorf("changed in bulk: %v", s)
	}

	c.get(ana, "POST", "/api/setup/forms", map[string]any{"name": "Ask us", "object": "lead", "fields": []map[string]any{{"field": "last_name", "required": true}, {"field": "email", "required": true}}})
	if status, said := c.send("ask-us", url.Values{"last_name": {"Varga"}, "email": {"ana.varga@example.com"}}, "198.51.100.9"); status != 200 {
		t.Fatalf("a submission: %d %s", status, said)
	}
	var formed int64
	if err := c.DB.QueryRow(`SELECT record_id FROM form_submission ORDER BY id DESC LIMIT 1`).Scan(&formed); err != nil {
		t.Fatal(err)
	}
	if s := score(formed); s != float64(25) {
		t.Errorf("made by a form, whose leads come from the web: %v", s)
	}

	flow := c.get(ana, "POST", "/api/setup/flows", map[string]any{"name": "Retail leads", "object": "lead", "trigger": "made", "criteria": `company = "Juniper Catering"`,
		"steps": []any{map[string]any{"do": "set", "values": map[string]any{"industry": "Retail"}}}})
	c.get(ana, "POST", fmt.Sprint("/api/setup/flows/", flow["id"], "/switch"), map[string]any{"on": true})
	flowed := c.get(ben, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"last_name": "Abara", "company": "Juniper Catering"}})
	for c.get(ana, "POST", "/api/work", nil)["more"] == true {
	}
	if s := score(flowed["id"]); s != float64(10) {
		t.Errorf("changed by a flow's step: %v", s)
	}

	done := c.get(ben, "POST", fmt.Sprint("/api/leads/", made["id"], "/convert"), map[string]any{"account": map[string]any{"name": "Okafor Kitchens"}})
	contact, _ := done["contact"].(map[string]any)
	if contact == nil {
		t.Fatalf("convert: %v", done)
	}
	var kept int64
	if err := c.DB.QueryRow(`SELECT score FROM person WHERE id = ?`, num(contact["id"])).Scan(&kept); err != nil || kept != 35 {
		t.Errorf("converted: %d %v", kept, err)
	}
}

// A form names who gets what it makes: a team in turn, or a person, and left to itself the
// person who saved it, so a web lead always has an owner.
func TestAFormsLeadsHaveAnOwner(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	var sales int64
	if err := c.DB.QueryRow(`SELECT id FROM _group WHERE name = 'Sales'`).Scan(&sales); err != nil {
		t.Fatal(err)
	}
	owner := func(email string) any {
		var id int64
		if err := c.DB.QueryRow(`SELECT s.record_id FROM form_submission s WHERE s.answers LIKE ? ORDER BY s.id DESC LIMIT 1`, "%"+email+"%").Scan(&id); err != nil {
			t.Fatal(err)
		}
		return c.get(ana, "GET", fmt.Sprint("/api/records/lead/", id, "?fields=owner_id"), nil)["owner_id.name"]
	}
	fields := []map[string]any{{"field": "last_name", "required": true}, {"field": "email", "required": true}}
	if status, said, _ := c.ask(ana, "POST", "/api/setup/forms", map[string]any{"name": "Both", "object": "lead", "fields": fields, "owner_id": 1, "owner_team_id": sales}); status != 400 {
		t.Errorf("a form for a person and a team: %d %s", status, said)
	}
	mine := c.get(ana, "POST", "/api/setup/forms", map[string]any{"name": "Ask Ana", "object": "lead", "fields": fields})
	if mine["owner_id"] == nil {
		t.Errorf("a form saved naming nobody is its maker's: %v", mine)
	}
	c.send("ask-ana", url.Values{"last_name": {"Okafor"}, "email": {"a.okafor@example.com"}}, "198.51.100.20")
	if got := owner("a.okafor@example.com"); got != "Ana Ortiz" {
		t.Errorf("a lead from Ana's form is %v's", got)
	}
	c.get(ana, "POST", "/api/setup/forms", map[string]any{"name": "Talk to sales", "object": "lead", "fields": fields, "owner_team_id": sales})
	var got []any
	for i, email := range []string{"one@example.com", "two@example.com", "three@example.com"} {
		c.send("talk-to-sales", url.Values{"last_name": {"Visitor"}, "email": {email}}, fmt.Sprint("198.51.100.", 30+i))
		got = append(got, owner(email))
	}
	if got[0] == got[1] || got[0] != got[2] || got[0] == nil {
		t.Errorf("a team's leads, in turn: %v", got)
	}
}

// A lead or a contact needs a name or an email, either one, as the form says: the server holds
// every way in to the same rule, and taking both away later is refused too.
func TestAPersonNeedsANameOrAnEmail(t *testing.T) {
	c := start(t)
	c.roster(ana)
	for object, more := range map[string]map[string]any{"contact": {}, "lead": {"company": "Juniper Deli"}} {
		status, said, fields := c.ask(ana, "POST", "/api/records/"+object, map[string]any{"values": map[string]any{"title": "Chef", "first_name": "  "}})
		if status != 400 || said != "Add a name or an email." || fields != "first_name" {
			t.Errorf("a %s with neither: %d %q %q", object, status, said, fields)
		}
		named := func(values map[string]any) map[string]any {
			maps.Copy(values, more)
			return c.get(ana, "POST", "/api/records/"+object, map[string]any{"values": values})
		}
		byMail := named(map[string]any{"email": "chef@" + object + ".example"})
		named(map[string]any{"last_name": "Okafor"})
		if status, said, _ := c.ask(ana, "PATCH", fmt.Sprint("/api/records/", object, "/", byMail["id"]), map[string]any{"values": map[string]any{"email": nil}}); status != 400 || said != "Add a name or an email." {
			t.Errorf("a %s's one address taken away: %d %q", object, status, said)
		}
	}
}

// A move a rule refuses never names a field hidden from the person moving: neither the rule's
// own field nor one its criteria read. The move is still refused, in words that name nothing.
func TestARefusalNamesNoHiddenField(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	admin := &base.Viewer{ID: 1, Name: ana.Name, Roles: ana.Roles, Admin: true}
	for _, r := range []base.Rule{
		{Name: "Negotiation needs a next step", Criteria: `AND(ISPICKVAL(stage_id, "Negotiation/Review"), ISBLANK(next_step))`, Message: "Negotiation can’t start without a next step.", Field: "next_step", Active: true},
		{Name: "Big deals close with a reason", Criteria: `AND(ISPICKVAL(stage_id, "Negotiation/Review"), amount > 1000, ISBLANK(description))`, Message: "A deal over $10 in Amount says why in its description.", Field: "description", Active: true},
	} {
		if _, err := c.e.SaveRule(context.Background(), admin, "opportunity", r); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"next_step", "amount"} {
		if status, said, _ := c.ask(ana, "PATCH", "/api/setup/access/fields/opportunity/"+f, map[string]any{"roles": map[string]string{"sales": "hidden", "manager": "hidden"}}); status != 204 {
			t.Fatalf("hiding %s: %d %s", f, status, said)
		}
	}
	deal := c.get(ana, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Range line", "stage_id": "Proposal/Price Quote", "close_date": "2027-03-01", "amount": 500000, "owner_id": 2}})
	moved := c.get(ben, "POST", fmt.Sprint("/api/records/opportunity/", deal["id"], "/move"), map[string]any{"stage": "Negotiation/Review"})
	said := fmt.Sprint(moved)
	if moved["moved"] != false || strings.Contains(strings.ToLower(said), "next step") || strings.Contains(said, "next_step") || strings.Contains(said, "Amount") {
		t.Errorf("a move refused over hidden fields: %s", said)
	}
	if status, said, fields := c.ask(ben, "PATCH", fmt.Sprint("/api/records/opportunity/", deal["id"]), map[string]any{"values": map[string]any{"stage_id": "Negotiation/Review"}}); status != 400 ||
		strings.Contains(strings.ToLower(said), "next step") || strings.Contains(said, "Amount") || strings.Contains(fields, "next_step") {
		t.Errorf("the same move as a change: %d %s %s", status, said, fields)
	}
	if next := fmt.Sprint(c.get(ben, "GET", fmt.Sprint("/api/records/opportunity/", deal["id"], "/next"), nil)); strings.Contains(strings.ToLower(next), "next step") || strings.Contains(next, "Amount") {
		t.Errorf("what the next stage asks, told to a role that can't see it: %s", next)
	}
	// Ana sees every field: she is told the rule's own words.
	if moved := fmt.Sprint(c.get(ana, "POST", fmt.Sprint("/api/records/opportunity/", deal["id"], "/move"), map[string]any{"stage": "Negotiation/Review"})); !strings.Contains(moved, "without a next step") {
		t.Errorf("an Admin's refusal: %s", moved)
	}
}
