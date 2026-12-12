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

	"github.com/llocal-app/crm/engine"
)

// gaps is find_company_gaps as an agent reads it.
type gaps struct {
	Count  int64
	Fields []struct {
		Name   string
		Values []string
	}
	Records []map[string]any
}

func (c *crm) gaps(who signed, arguments map[string]any) gaps {
	c.t.Helper()
	var out gaps
	said, failed := c.call(who, "find_company_gaps", arguments)
	if err := json.Unmarshal([]byte(said), &out); failed || err != nil {
		c.t.Fatalf("find_company_gaps: %s", said)
	}
	return out
}

func (g gaps) names() []string {
	var out []string
	for _, r := range g.Records {
		name, _ := r["name"].(string)
		company, _ := r["company"].(string)
		out = append(out, name+company)
	}
	return out
}

// fill is fill_company_data as an agent calls it, and what it answered.
func (c *crm) fill(who signed, arguments map[string]any) (map[string]any, string) {
	c.t.Helper()
	said, failed := c.call(who, "fill_company_data", arguments)
	if failed {
		return nil, said
	}
	var out map[string]any
	json.Unmarshal([]byte(said), &out)
	return out, ""
}

// An agent's way to company data. find_company_gaps offers only what the person may change with
// a company field blank, the open pipeline first and then the newest, and writes nothing;
// fill_company_data fills only what is blank (what is filled only when the person asked for that
// record), as the person through their agent, each value a line of history Undo takes back, with
// one note naming each value and the pages it came from on the day they were read; and a record
// looked for, found or not, is offered again only 30 days on.
func TestAnAgentFillsOnlyWhatIsBlank(t *testing.T) {
	c := start(t)
	c.roster(ana, rep)
	now := time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)
	c.e.Now = func() time.Time { return now }
	account := func(values map[string]any) float64 {
		now = now.Add(time.Hour)
		return c.get(rep, "POST", "/api/records/account", map[string]any{"values": values})["id"].(float64)
	}
	works := account(map[string]any{"name": "Pipeline Works", "website": "https://pipeline.example"})
	c.get(rep, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Big one", "account_id": works, "amount": 5000000, "close_date": "2027-03-01"}})
	blank := account(map[string]any{"name": "Blank Supply", "website": "https://blank.example"})
	full := account(map[string]any{"name": "Full Co", "website": "https://full.example", "industry": "Retail", "employees": 9, "phone": "+1 307 555 0100",
		"billing_street": "1 Main St", "billing_city": "Laramie", "billing_state": "WY", "billing_postal_code": "82070", "billing_country": "United States",
		"description": "Sells things.", "parent_id": works, "annual_revenue": 100})
	partly := account(map[string]any{"name": "Partly Co", "industry": "Retail"})

	var offered gaps
	if c.writes(func() { offered = c.gaps(rep, map[string]any{"object": "account"}) }) {
		t.Error("find_company_gaps wrote to the file")
	}
	if got := offered.names(); offered.Count != 3 || !slices.Equal(got, []string{"Pipeline Works", "Partly Co", "Blank Supply"}) {
		t.Errorf("the open pipeline first, then the newest: %d %v", offered.Count, got)
	}
	if r := offered.Records[1]; fmt.Sprint(r["blank"]) != "[website employees phone billing_street billing_city billing_state billing_postal_code billing_country description parent_id annual_revenue]" {
		t.Errorf("what Partly Co lacks: %v", r["blank"])
	}
	if i := slices.IndexFunc(offered.Fields, func(f struct {
		Name   string
		Values []string
	}) bool {
		return f.Name == "industry"
	}); i < 0 || !slices.Contains(offered.Fields[i].Values, "Technology") || len(offered.Fields) != 12 {
		t.Errorf("the fields to fill: %+v", offered.Fields)
	}
	if one := c.gaps(rep, map[string]any{"object": "account", "id": full}); one.Count != 1 || one.Records[0]["name"] != "Full Co" || fmt.Sprint(one.Records[0]["blank"]) != "[]" {
		t.Errorf("one record, asked for by its id: %+v", one)
	}
	if n := c.gaps(rep, map[string]any{"object": "account", "limit": 0}); n.Count != 3 || len(n.Records) != 0 {
		t.Errorf("how many: %+v", n)
	}

	// Filled, with the pages it came from: only the blank fields, as Bo through his agent.
	filled, refused := c.fill(rep, map[string]any{"object": "account", "id": blank, "values": map[string]any{"industry": "Technology", "employees": 120,
		"billing_city": "Laramie", "description": "Makes blank forms for small offices.", "website": "https://elsewhere.example"},
		"domains": []string{"blank.example"}, "sources": []string{"https://blank.example/about", "https://en.wikipedia.org/wiki/Blank_Supply"}})
	if refused != "" || fmt.Sprint(filled["filled"], filled["kept"], filled["domains"]) != "[industry employees billing_city description] [website] [blank.example]" || filled["note_id"] == nil {
		t.Fatalf("a fill: %v %s", filled, refused)
	}
	at := fmt.Sprintf("/api/records/account/%.0f", blank)
	got := c.get(rep, "GET", at, nil)
	if got["industry"] != "Technology" || got["employees"] != float64(120) || got["website"] != "https://blank.example" {
		t.Errorf("the account after the fill: %v", got)
	}
	if page := c.get(rep, "GET", fmt.Sprintf("/api/accounts/%.0f/summary", blank), nil); fmt.Sprint(page["domains"]) != "[blank.example]" {
		t.Errorf("its domains: %v", page["domains"])
	}
	changes, note := map[string]map[string]any{}, map[string]any(nil)
	for _, line := range c.get(rep, "GET", at+"/timeline", nil)["past"].([]any) {
		line := line.(map[string]any)
		switch line["kind"] {
		case "change":
			changes[line["field"].(string)] = line
		case "note":
			note = line
		}
	}
	for _, field := range []string{"industry", "employees", "billing_city", "description"} {
		if l := changes[field]; l == nil || l["through"] != "Claude" || l["changed_by"] != c.number(rep) || l["can_undo"] != true {
			t.Errorf("the history of %s: %v", field, l)
		}
	}
	if note == nil || note["subject"] != "Company data" || note["through"] != "Claude" {
		t.Fatalf("the note: %v", note)
	}
	for _, want := range []string{"read on 2026-12-09", "Industry: Technology", "Employees: 120", "Billing City: Laramie", "Description: Makes blank forms", "Email domains: blank.example",
		"https://blank.example/about", "https://en.wikipedia.org/wiki/Blank_Supply"} {
		if !strings.Contains(note["body"].(string), want) {
			t.Errorf("the note lacks %q:\n%s", want, note["body"])
		}
	}
	// Undo takes a value back, a description's words too.
	for _, field := range []string{"industry", "description"} {
		c.get(rep, "POST", fmt.Sprintf("%s/history/%.0f/undo", at, changes[field]["id"]), nil)
	}
	if got := c.get(rep, "GET", at, nil); got["industry"] != nil || got["description"] != nil || got["employees"] != float64(120) {
		t.Errorf("after two undos: %v", got)
	}

	// What is filled is left unless the person asked for this record and said to replace it.
	if kept, _ := c.fill(rep, map[string]any{"object": "account", "id": partly, "values": map[string]any{"industry": "Technology"}, "sources": []string{"https://partly.example"}}); fmt.Sprint(kept["filled"], kept["kept"], kept["note_id"]) != "[] [industry] <nil>" {
		t.Errorf("a filled field without replace: %v", kept)
	}
	if replaced, _ := c.fill(rep, map[string]any{"object": "account", "id": partly, "values": map[string]any{"industry": "Technology"}, "sources": []string{"https://partly.example"}, "replace": true}); fmt.Sprint(replaced["filled"]) != "[industry]" {
		t.Errorf("replaced as asked: %v", replaced)
	}

	// Looked for and nothing found: that is all it notes, and it is left for 30 days with the rest.
	if none, refused := c.fill(rep, map[string]any{"object": "account", "id": works}); refused != "" || fmt.Sprint(none["filled"], none["note_id"]) != "[] <nil>" {
		t.Errorf("nothing found: %v %s", none, refused)
	}
	if left := c.gaps(rep, map[string]any{"object": "account"}); left.Count != 0 {
		t.Errorf("after each was looked for: %v", left.names())
	}
	now = now.Add(31 * 24 * time.Hour)
	if again := c.gaps(rep, map[string]any{"object": "account"}); again.Count != 3 {
		t.Errorf("31 days on: %v", again.names())
	}

	// What it never does.
	for what, call := range map[string]map[string]any{
		"an owner":              {"object": "account", "id": blank, "values": map[string]any{"owner_id": c.number(ana)}, "sources": []string{"https://x.example"}},
		"a rating":              {"object": "account", "id": blank, "values": map[string]any{"rating": "Hot"}, "sources": []string{"https://x.example"}},
		"a value from nowhere":  {"object": "account", "id": blank, "values": map[string]any{"phone": "+1 307 555 0199"}},
		"an emptied field":      {"object": "account", "id": blank, "values": map[string]any{"employees": nil}, "sources": []string{"https://x.example"}},
		"a page that is none":   {"object": "account", "id": blank, "values": map[string]any{"phone": "1"}, "sources": []string{"javascript:alert(1)"}},
		"an essay":              {"object": "account", "id": blank, "values": map[string]any{"description": strings.Repeat("Long. ", 100)}, "sources": []string{"https://x.example"}},
		"a deal":                {"object": "opportunity", "id": blank, "values": map[string]any{"name": "x"}, "sources": []string{"https://x.example"}},
		"a domain that is none": {"object": "account", "id": works, "domains": []string{"gmail.com"}, "sources": []string{"https://x.example"}},
	} {
		if _, refused := c.fill(rep, call); refused == "" {
			t.Errorf("%s was filled", what)
		}
	}
}

// What a person may not see or change, their agent neither reads nor fills: a field hidden
// from their role is not offered and is refused, another's private account is not offered and
// is refused, and a lead is offered by its company, never the person, while it is open.
func TestAnAgentFillsOnlyWhatThePersonMay(t *testing.T) {
	c := start(t)
	c.roster(ana, rep)
	for path, body := range map[string]map[string]any{
		"/api/setup/access/objects/account":               {"default_access": "private"},
		"/api/setup/access/fields/account/annual_revenue": {"roles": map[string]string{"sales": "hidden"}},
	} {
		if status, said, _ := c.ask(ana, "PATCH", path, body); status != 204 {
			t.Fatalf("%s: %d %s", path, status, said)
		}
	}
	c.get(ana, "POST", "/api/setup/fields", map[string]any{"object": "account", "label": "Ticker", "type": "text"})
	c.get(ana, "POST", "/api/setup/fields", map[string]any{"object": "account", "label": "Partner", "type": "checkbox"})
	hers := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Zorblax Holdings"}})["id"]
	his := c.get(rep, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Bo Supply"}})["id"]

	offered := c.gaps(rep, map[string]any{"object": "account", "fields": "ticker__c"})
	if fmt.Sprint(offered.names()) != "[Bo Supply]" || strings.Contains(fmt.Sprint(offered), "annual_revenue") || !strings.Contains(fmt.Sprint(offered.Fields), "ticker__c") {
		t.Errorf("Bo is offered %+v", offered)
	}
	if mine := c.gaps(ana, map[string]any{"object": "account"}); mine.Count != 2 {
		t.Errorf("Ana is offered %v", mine.names())
	}
	if _, refused := c.fill(rep, map[string]any{"object": "account", "id": his, "values": map[string]any{"annual_revenue": 100}, "sources": []string{"https://x.example"}}); refused == "" {
		t.Error("Bo's agent filled a field hidden from him")
	}
	if _, refused := c.fill(rep, map[string]any{"object": "account", "id": his, "values": map[string]any{"partner__c": true}, "sources": []string{"https://x.example"}}); !strings.Contains(refused, "isn’t company data") {
		t.Errorf("a checkbox of the company's own: %s", refused)
	}
	if filled, refused := c.fill(rep, map[string]any{"object": "account", "id": his, "values": map[string]any{"ticker__c": "BOS"}, "sources": []string{"https://x.example"}}); refused != "" || fmt.Sprint(filled["filled"]) != "[ticker__c]" {
		t.Errorf("a field of the company's own, named: %v %s", filled, refused)
	}
	if _, refused := c.fill(rep, map[string]any{"object": "account", "id": hers, "values": map[string]any{"industry": "Retail"}, "sources": []string{"https://x.example"}}); refused == "" || strings.Contains(refused, "Zorblax") {
		t.Errorf("Bo's agent at Ana's account: %s", refused)
	}
	if got := c.get(ana, "GET", fmt.Sprintf("/api/records/account/%.0f", hers), nil); got["industry"] != nil {
		t.Errorf("Ana's account: %v", got)
	}

	lead := c.get(rep, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"first_name": "Pat", "last_name": "Lane", "company": "Lane Freight",
		"email": "pat@lanefreight.example", "phone": "+1 307 555 0142", "city": "Cheyenne"}})["id"]
	c.get(rep, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"last_name": "Gone", "company": "Gone Co", "status": "Unqualified", "unqualified_reason": "Junk"}})
	leads := c.gaps(rep, map[string]any{"object": "lead"})
	if len(leads.Records) != 1 || leads.Records[0]["company"] != "Lane Freight" || leads.Records[0]["email_domain"] != "lanefreight.example" {
		t.Fatalf("the open leads: %+v", leads)
	}
	for _, theirs := range []string{"Pat", "Lane\"", "pat@", "555", "Cheyenne"} {
		if strings.Contains(fmt.Sprint(leads.Records), theirs) {
			t.Errorf("a lead is offered with %s of the person's own: %v", theirs, leads.Records)
		}
	}
	if _, refused := c.fill(rep, map[string]any{"object": "lead", "id": lead, "values": map[string]any{"phone": "+1 307 555 0100"}, "sources": []string{"https://x.example"}}); refused == "" {
		t.Error("an agent filled a lead's own phone")
	}
	if filled, refused := c.fill(rep, map[string]any{"object": "lead", "id": lead, "values": map[string]any{"industry": "Transportation", "website": "https://lanefreight.example"},
		"sources": []string{"https://lanefreight.example"}}); refused != "" || fmt.Sprint(filled["filled"]) != "[industry website]" {
		t.Errorf("a lead's company: %v %s", filled, refused)
	}
}

// The skill names the CRM's own tools, and says it fills the fields the tools fill.
func TestTheEnrichSkillIsTheCRMs(t *testing.T) {
	c := start(t)
	c.roster(ana)
	const version = "2026-07-28"
	r := httptest.NewRequest("POST", "/_mcp", strings.NewReader(`{"jsonrpc": "2.0", "id": 1, "method": "tools/list", "params": {"_meta": {"io.modelcontextprotocol/protocolVersion": "`+version+`"}}}`))
	c.sign(r, signed{ID: ana.ID, Name: ana.Name, Email: ana.Email, Roles: ana.Roles, Owner: true, Agent: "Claude"})
	r.Header.Set("Mcp-Protocol-Version", version)
	r.Header.Set("Mcp-Method", "tools/list")
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	md, _ := os.ReadFile("skills/crm-enrich-companies/SKILL.md")
	for _, tool := range []string{"find_company_gaps", "fill_company_data", "search_crm", "read_company_data_run", "undo_company_value", "undo_company_data_record", "undo_company_data_run"} {
		if !strings.Contains(string(md), "`"+tool+"`") || !strings.Contains(w.Body.String(), `"name":"`+tool+`"`) {
			t.Errorf("%s: named by the skill, a tool of the CRM's (%d)", tool, w.Code)
		}
	}
	for object, fields := range engine.CompanyFields {
		o, _ := c.e.Catalog().Object(object)
		for _, name := range fields {
			label := strings.ToLower(strings.TrimPrefix(strings.TrimSuffix(o.Field(name).Label, " Account"), "Billing "))
			if !strings.Contains(strings.ToLower(strings.Join(strings.Fields(string(md)), " ")), label) {
				t.Errorf("the skill doesn't say it fills a %s's %s", object, label)
			}
		}
	}
}

// The names it goes by elsewhere find its page, Company data, for anyone who may read
// accounts, with the sentence that says how it is done here.
func TestEnrichmentIsFoundByItsOtherNames(t *testing.T) {
	c := start(t)
	c.roster(ana, rep)
	for who, want := range map[*signed]string{&ana: "page company-data Enrichment: your own AI agent", &rep: "page company-data Enrichment: your own AI agent"} {
		for _, typed := range []string{"enrich", "data enrichment", "clearbit", "breeze intelligence", "zoominfo", "data.com", "company insights", "data agent"} {
			places := c.get(*who, "GET", "/api/search?q="+strings.ReplaceAll(typed, " ", "+"), nil)["go"].([]any)
			found := false
			for _, p := range places {
				p := p.(map[string]any)
				found = found || strings.HasPrefix(fmt.Sprint(p["kind"], " ", p["name"], " ", p["says"]), want)
			}
			if !found {
				t.Errorf("%s: %q leads to %v, not %s", who.Name, typed, places, want)
			}
		}
	}
}
