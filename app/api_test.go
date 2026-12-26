package app

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	base "github.com/llocal-app/crm/base/engine"

	"llocal.app/kit"
	"llocal.app/kit/identity"

	"github.com/llocal-app/crm/engine"
)

// crm is the app on a new, empty file, as main starts it, and a way to ask it things as
// someone: from their browser, or with agent as their AI agent.
type crm struct {
	*kit.App
	api  *api
	e    *engine.Engine
	t    *testing.T
	key  ed25519.PrivateKey
	data string
}

func start(t *testing.T) *crm {
	pub, key, _ := ed25519.GenerateKey(nil)
	data := t.TempDir()
	t.Setenv("PORT", "8080")
	t.Setenv("LLOCAL_URL", "https://crm.example.llocal.app")
	t.Setenv("LLOCAL_JWKS", string(identity.Keys{"k": pub}.JWKS()))
	t.Setenv("LLOCAL_DATA", data)
	t.Setenv("CRM_SEAL_KEY", testKey)
	base.Register()
	installed(t, filepath.Join(data, "app.db"))
	app := kit.New()
	t.Cleanup(func() { app.DB.Close() })
	a, err := setup(app)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := base.Pinned(context.Background(), a.e.DB()); err != nil {
			t.Errorf("a connection was left held to an old snapshot:\n%v", err)
		}
	})
	return &crm{app, a, a.e, t, key, data}
}

var migrated []byte

func installed(t *testing.T, db string) {
	if migrated != nil {
		if err := os.WriteFile(db, migrated, 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	kit.New().DB.Close()
	var err error
	if migrated, err = os.ReadFile(db); err != nil {
		t.Fatal(err)
	}
}

// ask sends a request as a person and answers the status, the body and the fields a
// refusal is about.
func (c *crm) ask(who signed, method, path string, body any) (int, string, string) {
	c.t.Helper()
	raw, _ := json.Marshal(body)
	r := httptest.NewRequest(method, path, strings.NewReader(string(raw)))
	c.sign(r, who)
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	return w.Code, strings.TrimSpace(w.Body.String()), w.Header().Get("X-Fields")
}

// sign makes a request come from a person's browser.
func (c *crm) sign(r *http.Request, who signed) {
	if who.Name != "" {
		r.Header.Set(identity.Header, identity.Sign("k", c.key, identity.Claims{Subject: who.ID, Audience: "crm.example.llocal.app",
			Expires: time.Now().Add(time.Minute).Unix(), Name: who.Name, Email: who.Email, Groups: who.Groups, Owner: who.Owner, Agent: who.Agent, Roles: who.Roles}))
	}
}

// opens has a person's page open its stream, until the test ends or what it gives back is called.
func (c *crm) opens(who signed, page string) (shut func()) {
	at := httptest.NewServer(c)
	r, _ := http.NewRequest("GET", at.URL+"/api/events?page="+page, nil)
	r.Header.Set("Accept", "text/event-stream")
	c.sign(r, who)
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		c.t.Fatal(err)
	}
	shut = sync.OnceFunc(func() { resp.Body.Close(); at.Close() })
	c.t.Cleanup(shut)
	return shut
}

// get asks and reads the JSON that answers.
func (c *crm) get(who signed, method, path string, body any) map[string]any {
	c.t.Helper()
	status, said, _ := c.ask(who, method, path, body)
	if status != 200 {
		c.t.Fatalf("%s %s answered %d: %s", method, path, status, said)
	}
	var out map[string]any
	if strings.HasPrefix(said, "[") {
		said = `{"list": ` + said + `}`
	}
	if err := json.Unmarshal([]byte(said), &out); err != nil {
		c.t.Fatalf("%s %s answered %s", method, path, said)
	}
	return out
}

// call calls a tool through the app's door, as the person's agent, and answers what the
// agent is told and whether the tool failed.
func (c *crm) call(who signed, tool string, arguments map[string]any) (string, bool) {
	c.t.Helper()
	who.Agent = "Claude"
	const version = "2026-07-28"
	raw, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": tool, "arguments": arguments, "_meta": map[string]string{"io.modelcontextprotocol/protocolVersion": version}}})
	r := httptest.NewRequest("POST", "/_mcp", strings.NewReader(string(raw)))
	r.Header.Set(identity.Header, identity.Sign("k", c.key, identity.Claims{Subject: who.ID, Audience: "crm.example.llocal.app",
		Expires: time.Now().Add(time.Minute).Unix(), Name: who.Name, Email: who.Email, Agent: who.Agent, Roles: who.Roles, Owner: who.Owner}))
	r.Header.Set("Mcp-Protocol-Version", version)
	r.Header.Set("Mcp-Method", "tools/call")
	r.Header.Set("Mcp-Name", tool)
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	var answer struct {
		Result struct {
			Content []struct{ Text string }
			IsError bool
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &answer); err != nil || len(answer.Result.Content) != 1 {
		c.t.Fatalf("%s answered %d %s", tool, w.Code, w.Body)
	}
	return answer.Result.Content[0].Text, answer.Result.IsError
}

// writes says whether anything was committed to the file while do ran, as another
// connection sees it.
func (c *crm) writes(do func()) bool {
	db, err := sql.Open("sqlite", filepath.Join(c.data, "app.db"))
	if err != nil {
		c.t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var before, after int
	db.QueryRow(`PRAGMA data_version`).Scan(&before)
	do()
	db.QueryRow(`PRAGMA data_version`).Scan(&after)
	return before != after
}

// testKey is the CRM_SEAL_KEY of the tests and the demo: never one for real data.
const testKey = "demo-only-seal-key-never-for-real-data-5f3a9c"

type signed struct {
	ID, Name, Email, Agent string
	Groups, Roles          []string
	Owner                  bool
}

var (
	ana = signed{ID: "5f0c1a9e", Name: "Ana Ortiz", Email: "ana@northwind.example", Groups: []string{"Sales"}, Owner: true,
		Roles: []string{"admin", "manager", "sales", "support", "viewer"}}
	ben = signed{ID: "9a3e7c15", Name: "Ben Hale", Email: "ben@northwind.example", Groups: []string{"Sales", "West"}, Roles: []string{"sales", "manager"}}
)

func TestTheAPI(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	if status, said, _ := c.ask(signed{}, "GET", "/api/catalog", nil); status != 401 || said != "Sign in to use the CRM." {
		t.Errorf("with nobody signed in: %d %s", status, said)
	}

	// The catalog: one call draws any object.
	catalog := c.get(ana, "GET", "/api/catalog", nil)
	if len(catalog["objects"].([]any)) != 21 || len(catalog["tabs"].([]any)) != 9 || len(catalog["pipelines"].([]any)) != 2 ||
		catalog["me"].(map[string]any)["name"] != "Ana Ortiz" || catalog["company"].(map[string]any)["currency"] != "USD" {
		t.Errorf("the catalog has %d objects, %d tabs, %d pipelines; me is %v", len(catalog["objects"].([]any)), len(catalog["tabs"].([]any)), len(catalog["pipelines"].([]any)), catalog["me"])
	}

	// Records: made, read, listed, changed, refused with sentences tied to fields.
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme Supply", "industry": "Retail", "annual_revenue": 125000000}})
	id := int64(acme["id"].(float64))
	if acme["owner_id.name"] != "Ana Ortiz" || acme["annual_revenue"] != float64(125000000) {
		t.Errorf("a new account: %v", acme)
	}
	status, said, fields := c.ask(ana, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Seats", "amount": "a lot", "account_id": id}})
	if status != 400 || fields != "amount,close_date" || !strings.HasPrefix(said, "Amount is money") || !strings.HasSuffix(said, "\nClose Date is needed.") {
		t.Errorf("a refused opportunity: %d, about %q: %s", status, fields, said)
	}
	deal := c.get(ana, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Seats", "amount": 468000, "account_id": id, "close_date": "2027-01-31"}})
	dealID := int64(deal["id"].(float64))
	status, said, fields = c.ask(ben, "PATCH", fmt.Sprint("/api/records/opportunity/", dealID), map[string]any{"values": map[string]any{"amount": 500000}, "was": map[string]any{"amount": 400000}})
	if status != 409 || fields != "amount" || !strings.Contains(said, "it is now 468000") {
		t.Errorf("a change over someone else's: %d, about %q: %s", status, fields, said)
	}
	changed := c.get(ben, "PATCH", fmt.Sprint("/api/records/opportunity/", dealID), map[string]any{"values": map[string]any{"stage_id": "Negotiation/Review"}, "was": map[string]any{"stage_id": deal["stage_id"]}})
	if changed["stage_id.name"] != "Negotiation/Review" || changed["updated_by.name"] != "Ben Hale" {
		t.Errorf("a changed opportunity: %v", changed)
	}
	if status, said, _ := c.ask(ana, "GET", "/api/records/widget", nil); status != 404 || said != "There's no object called widget." {
		t.Errorf("an object that is not there: %d %s", status, said)
	}
	if status, said, _ := c.ask(ana, "GET", "/api/records/account/99999", nil); status != 404 {
		t.Errorf("a record that is not there: %d %s", status, said)
	}
	if status, _, _ := c.ask(ana, "POST", "/api/records/account", "not json"); status != 400 {
		t.Errorf("a body that is not an object: %d", status)
	}

	// A list: by a saved view, by filters as JSON or as text, with its totals, and as a board.
	var board float64
	for _, o := range catalog["objects"].([]any) {
		views, _ := o.(map[string]any)["views"].([]any)
		for _, v := range views {
			if view := v.(map[string]any); o.(map[string]any)["name"] == "opportunity" && view["layout"] == "board" {
				board = view["id"].(float64)
			}
		}
	}
	for path, want := range map[string]int{
		"/api/records/opportunity":                                                                              1,
		fmt.Sprint("/api/records/opportunity?view=", board):                                                     1,
		"/api/records/opportunity?scope=mine":                                                                   1,
		"/api/records/opportunity?filter=amount+>+400000":                                                       1,
		"/api/records/opportunity?filter=amount+>+500000":                                                       0,
		"/api/records/opportunity?q=seat&sort=-amount":                                                          1,
		"/api/records/opportunity?filter=account_id.industry+in+Retail,Banking&fields=name,account_id.industry": 1,
		`/api/records/opportunity?filter=[{"field":"close_date","op":">","value":"today"},{"field":"is_closed","op":"=","value":false}]`: 1,
	} {
		if got := c.get(ana, "GET", strings.ReplaceAll(path, `"`, "%22"), nil)["records"].([]any); len(got) != want {
			t.Errorf("%s lists %d records, want %d", path, len(got), want)
		}
	}
	if totals := c.get(ana, "GET", "/api/records/opportunity?totals=amount", nil); totals["count"] != float64(1) || totals["sums"].(map[string]any)["amount"] != float64(468000) {
		t.Errorf("a list's foot: %v", totals)
	}
	columns := c.get(ana, "GET", "/api/records/opportunity?group=stage_id&totals=amount&each=5", nil)["groups"].([]any)
	if column := columns[4].(map[string]any); len(columns) != 7 || column["label"] != "Negotiation/Review" || column["count"] != float64(1) || len(column["records"].([]any)) != 1 {
		t.Errorf("a board: %v", columns)
	}
	related := c.get(ana, "GET", fmt.Sprint("/api/records/account/", id, "/related"), nil)["list"].([]any)
	if deals := related[2].(map[string]any); deals["object"] != "opportunity" || deals["count"] != float64(1) {
		t.Errorf("an account's related lists: %v", related)
	}
	if past := c.get(ana, "GET", fmt.Sprint("/api/records/opportunity/", dealID, "/history"), nil)["list"].([]any); len(past) != 1 || past[0].(map[string]any)["changed_by.name"] != "Ben Hale" {
		t.Errorf("an opportunity's history: %v", past)
	}

	// "Search or go to": places by their names here and where people came from, and records.
	found := c.get(ana, "GET", "/api/search?q=acme", nil)
	if hit := found["records"].([]any)[0].(map[string]any); hit["object"] != "account" || hit["name"] != "Acme Supply" || len(found["go"].([]any)) != 0 {
		t.Errorf("a search for a record: %v", found)
	}
	for typed, want := range map[string]string{"opp": "object opportunity", "profiles": "setup access", "page lay": "setup sections", "invite": "people people", "recycle": "bin bin", "service": "app service", "quotas": "page forecast", "calendar": "page calendar"} {
		places := c.get(ana, "GET", "/api/search?q="+strings.ReplaceAll(typed, " ", "+"), nil)["go"].([]any)
		if len(places) == 0 || fmt.Sprint(places[0].(map[string]any)["kind"], " ", places[0].(map[string]any)["name"]) != want {
			t.Errorf("%q goes to %v, want %s", typed, places, want)
		}
	}
	// A word from Salesforce leads to what does its job here, with one line saying so; each word the lines know is some place's other name.
	for typed, want := range map[string]string{"record type": "setup pipelines Record types: a pipeline", "master-detail": "setup fields Master-detail: a field", "master detail": "setup fields Master-detail: a field",
		"permission set": "setup access Permission sets: give", "process builder": "setup flows Workflow rules and Process Builder", "approval process": "setup approvals Approval processes:",
		"chatter": "home home Chatter is not here", "sandbox": "setup export Sandboxes are not here", "login history": "setup people Sign-in is llocal’s"} {
		p := c.get(ana, "GET", "/api/search?q="+strings.ReplaceAll(typed, " ", "+"), nil)["go"].([]any)[0].(map[string]any)
		if got := fmt.Sprint(p["kind"], " ", p["name"], " ", p["says"]); !strings.HasPrefix(got, want) {
			t.Errorf("%q goes to %s, want %s", typed, got, want)
		}
	}
	// HubSpot's words for how a workflow starts and stops find Flows, with the line that says where.
	for _, typed := range []string{"re-enrollment", "unenroll", "goal", "manual enrollment", "enroll in workflow", "trigger on reply", "keyword alert", "escalation"} {
		p := c.get(ana, "GET", "/api/search?q="+strings.ReplaceAll(typed, " ", "+"), nil)["go"].([]any)[0].(map[string]any)
		if p["kind"] != "setup" || p["name"] != "flows" || p["says"] == "" {
			t.Errorf("%q goes to %v", typed, p)
		}
	}
	for word := range elsewhere {
		if got := c.get(ana, "GET", "/api/search?q="+strings.ReplaceAll(word, " ", "+"), nil)["go"].([]any); len(got) == 0 {
			t.Errorf("%s has a line but leads nowhere", word)
		}
	}
	if ahead := c.get(ana, "GET", "/api/search?q=ac&object=account&names=1", nil)["records"].([]any); len(ahead) != 1 {
		t.Errorf("a lookup's type-ahead: %v", ahead)
	}

	// Recently viewed is a request of its own; the bin and back.
	if status, _, _ := c.ask(ana, "POST", fmt.Sprint("/api/records/account/", id, "/view"), nil); status != 204 {
		t.Errorf("a view noted: %d", status)
	}
	if recent := c.get(ana, "GET", "/api/records/account?scope=recent", nil)["records"].([]any); len(recent) != 1 {
		t.Errorf("recently viewed: %v", recent)
	}
	if status, said, _ := c.ask(ana, "DELETE", fmt.Sprint("/api/records/account/", id), nil); status != 204 {
		t.Errorf("a delete: %d %s", status, said)
	}
	bin := c.get(ana, "GET", "/api/bin", nil)["list"].([]any)
	if len(bin) != 1 || bin[0].(map[string]any)["name"] != "Acme Supply" || bin[0].(map[string]any)["deleted_by.name"] != "Ana Ortiz" {
		t.Errorf("the bin: %v", bin)
	}
	if status, said, _ := c.ask(ana, "POST", fmt.Sprint("/api/bin/", id, "/restore"), nil); status != 204 {
		t.Errorf("a restore: %d %s", status, said)
	}
	other := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "ACME Supply Inc"}})
	if status, said, _ := c.ask(ana, "POST", fmt.Sprint("/api/records/account/", id, "/merge"), map[string]any{"from": other["id"], "values": map[string]any{"phone": "307-555-0100"}}); status != 200 {
		t.Errorf("a merge: %d %s", status, said)
	}
	if status, said, _ := c.ask(ana, "POST", "/api/records/opportunity/bulk", map[string]any{"ids": []int64{dealID}, "values": map[string]any{"next_step": "Call"}}); status != 204 {
		t.Errorf("a change to a selection: %d %s", status, said)
	}

	// A case has its conversation from the start.
	kase := c.get(ana, "POST", "/api/records/case", map[string]any{"values": map[string]any{"subject": "Cannot export"}})
	var links int
	c.DB.QueryRow(`SELECT count(*) FROM conversation_link l JOIN conversation c ON c.id = l.conversation_id WHERE l.record_id = ? AND l.reason = 'case' AND c.subject = 'Cannot export'`, kase["id"]).Scan(&links)
	if kase["number"] != "00000001" || kase["name"] != nil && kase["stage_id.name"] != "New" || links != 1 {
		t.Errorf("a new case: %v, with %d conversations", kase, links)
	}

	// Setup: a custom object and its fields, a field changed, a view saved.
	project := c.get(ana, "POST", "/api/setup/objects", map[string]any{"label": "Project", "tab": "sales", "fields": []map[string]any{
		{"label": "Account", "type": "lookup", "lookup": "account"}, {"label": "Phase", "type": "picklist", "values": []string{"Plan", "Build"}}}})
	if project["name"] != "project__c" || len(project["fields"].([]any)) < 4 {
		t.Errorf("a custom object: %v", project)
	}
	made := c.get(ana, "POST", "/api/records/project__c", map[string]any{"values": map[string]any{"name": "Rollout", "account__c": id, "phase__c": "Build"}})
	if made["account__c.name"] != "Acme Supply" {
		t.Errorf("a record of a custom object: %v", made)
	}
	if status, said, _ := c.ask(ana, "PATCH", "/api/setup/fields/project__c/phase__c", map[string]any{"label": "Stage", "values": []string{"Plan", "Build", "Done"}, "is_tracked": true}); status != 204 {
		t.Errorf("a field changed: %d %s", status, said)
	}
	view := c.get(ben, "POST", "/api/views/project__c", map[string]any{"name": "Building", "is_mine": true, "columns": []string{"name", "phase__c", "account__c.industry"},
		"filters": []map[string]any{{"field": "phase__c", "op": "=", "value": "Build"}}, "sort": []string{"-updated_at"}})
	if listed := c.get(ben, "GET", fmt.Sprint("/api/records/project__c?view=", view["id"]), nil)["records"].([]any); len(listed) != 1 || listed[0].(map[string]any)["account__c.industry"] != "Retail" {
		t.Errorf("a saved view lists %v", listed)
	}
	if status, said, _ := c.ask(ben, "DELETE", fmt.Sprint("/api/views/", view["id"]), nil); status != 204 {
		t.Errorf("a view removed: %d %s", status, said)
	}

	// Work is asked for by the page; llocal's schedule is the only caller of the tick.
	if more := c.get(ana, "POST", "/api/work", nil); more["more"] != false {
		t.Errorf("due work on a new file: %v", more)
	}
	if status, _, _ := c.ask(ana, "POST", "/_tick", nil); status != 403 {
		t.Errorf("the tick, called by a person: %d", status)
	}
}

// What a person does on a screen their agent does through the tools, as them: each tool is
// one of the routes, and one that reads writes nothing once the kit has recorded the person.
func TestTheTools(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	told := func(tool string, arguments map[string]any) string {
		t.Helper()
		text, failed := c.call(ana, tool, arguments)
		if failed {
			t.Fatalf("%s failed: %s", tool, text)
		}
		return text
	}
	c.call(ben, "describe_crm", nil)
	if c.writes(func() {
		for tool, arguments := range map[string]map[string]any{"describe_crm": nil, "find_records": {"object": "account"}, "search_crm": {"q": "acme"}, "list_bin": nil} {
			if text, failed := c.call(ben, tool, arguments); failed {
				t.Errorf("%s: %s", tool, text)
			}
		}
	}) {
		t.Error("a tool that reads wrote to the file")
	}
	if objects := told("describe_crm", nil); !strings.Contains(objects, `"name":"opportunity"`) || strings.Contains(objects, `"fields"`) {
		t.Errorf("the objects: %s", objects)
	}
	if fields := told("describe_crm", map[string]any{"object": "opportunity"}); !strings.Contains(fields, `"name":"close_date","label":"Close Date","type":"date","required":true`) ||
		!strings.Contains(fields, `"stages":["Prospecting"`) {
		t.Errorf("an object's fields: %s", fields)
	}
	acme := told("create_record", map[string]any{"object": "account", "values": map[string]any{"name": "Acme Supply", "industry": "Retail"}})
	var account struct{ ID int64 }
	json.Unmarshal([]byte(acme), &account)
	deal := told("create_record", map[string]any{"object": "opportunity", "values": map[string]any{"name": "Seats", "account_id": account.ID, "close_date": "2027-01-31", "amount": 468000}})
	var opportunity struct{ ID int64 }
	json.Unmarshal([]byte(deal), &opportunity)
	if text, failed := c.call(ana, "create_record", map[string]any{"object": "opportunity", "values": map[string]any{"name": "Nothing"}}); !failed || text != "Close Date is needed." {
		t.Errorf("a refusal, as the agent is told it: %s", text)
	}
	told("update_record", map[string]any{"object": "opportunity", "id": opportunity.ID, "values": map[string]any{"stage_id": "Closed Won"}, "was": map[string]any{"stage_id": "Prospecting"}})
	found := told("find_records", map[string]any{"object": "opportunity", "filter": []string{"amount > 100000", "is_won = true", "account_id.industry = Retail"}, "fields": "name,amount,stage_id"})
	if !strings.Contains(found, `"stage_id.name":"Closed Won"`) || !strings.Contains(found, `"amount":468000`) {
		t.Errorf("found: %s", found)
	}
	if counted := told("find_records", map[string]any{"object": "opportunity", "totals": "amount"}); !strings.Contains(counted, `"count":1`) {
		t.Errorf("counted: %s", counted)
	}
	if got := told("get_record", map[string]any{"object": "opportunity", "id": opportunity.ID}); !strings.Contains(got, `"is_won":true`) {
		t.Errorf("got: %s", got)
	}
	if hits := told("search_crm", map[string]any{"q": "acme"}); !strings.Contains(hits, `"name":"Acme Supply"`) {
		t.Errorf("search: %s", hits)
	}
	if past := told("read_history", map[string]any{"object": "opportunity", "id": opportunity.ID}); !strings.Contains(past, `"through":"Claude"`) {
		t.Errorf("a change through an agent is not marked so: %s", past)
	}
	told("save_rule", map[string]any{"object": "account", "name": "A web address", "criteria": "ISBLANK(Website)", "message": "Give its web address.", "field": "website"})
	if text, failed := c.call(ana, "update_record", map[string]any{"object": "account", "id": account.ID, "values": map[string]any{"phone": "+1 307 555 0100"}}); !failed || text != "Give its web address." {
		t.Errorf("a saved rule, as the agent is told it: %s", text)
	}
	if fields := told("describe_crm", map[string]any{"object": "account"}); !strings.Contains(fields, `"criteria":"ISBLANK(Website)"`) {
		t.Errorf("an object's rules: %s", fields)
	}
	told("add_field", map[string]any{"object": "account", "label": "Renewal Date", "type": "date"})
	told("update_record", map[string]any{"object": "account", "id": account.ID, "values": map[string]any{"renewal_date__c": "2027-06-01", "website": "acme.example"}})
	told("delete_record", map[string]any{"object": "opportunity", "id": opportunity.ID})
	if bin := told("list_bin", nil); !strings.Contains(bin, `"name":"Seats"`) {
		t.Errorf("the bin: %s", bin)
	}
	told("restore_record", map[string]any{"id": opportunity.ID})
	if related := told("list_related", map[string]any{"object": "account", "id": account.ID}); !strings.Contains(related, `"object":"opportunity","field":"account_id","label":"Opportunities","count":1`) {
		t.Errorf("related: %s", related)
	}
}

// The people are the kit's: llocal's roster puts everyone who may open the CRM in its
// tables, with their roles and groups, and the CRM reads them and writes none of them.
func TestThePeopleAreTheKits(t *testing.T) {
	c := start(t)
	c.roster(ana, ben, signed{ID: "c41d", Name: "Cy Marsh", Email: "cy@northwind.example", Roles: []string{"support"}})
	rows := func(query string) (n int) {
		c.DB.QueryRow(query).Scan(&n)
		return
	}
	if rows(`SELECT count(*) FROM _user`) != 3 || rows(`SELECT count(*) FROM _user_group`) != 3 {
		t.Fatal("the roster did not fill the kit's tables")
	}
	// Someone llocal lists is given a record before they have ever opened the CRM.
	var cy int64
	c.DB.QueryRow(`SELECT id FROM _user WHERE llocal_id = 'c41d'`).Scan(&cy)
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme", "owner_id": cy}})
	if acme["owner_id.name"] != "Cy Marsh" {
		t.Errorf("an account given to someone who has not visited: %v", acme)
	}
	me := c.get(ben, "GET", "/api/catalog", nil)["me"].(map[string]any)
	if fmt.Sprint(me["roles"]) != "[manager sales]" || len(me["teams"].([]any)) != 2 || me["is_admin"] != false {
		t.Errorf("Ben, as the kit hands him over: %v", me)
	}
	// Someone llocal has not named is no one here; once named with no role, they are a Viewer.
	dee := signed{ID: "d00", Name: "Dee", Email: "dee@northwind.example"}
	if status, said, _ := c.ask(dee, "GET", "/api/catalog", nil); status != 401 {
		t.Errorf("someone llocal has not named answered %d %s", status, said)
	}
	c.roster(ana, ben, signed{ID: "c41d", Name: "Cy Marsh", Email: "cy@northwind.example", Roles: []string{"support"}}, dee)
	if me := c.get(dee, "GET", "/api/catalog", nil)["me"].(map[string]any); fmt.Sprint(me["roles"]) != "[viewer]" {
		t.Errorf("someone given no role holds %v", me["roles"])
	}
	if c.writes(func() {
		for _, path := range []string{"/api/catalog", "/api/records/account", "/api/search?q=acme", "/api/bin", "/api/describe?object=account"} {
			c.get(ben, "GET", path, nil)
		}
	}) {
		t.Error("a request that only reads wrote to the file")
	}
}

// roster is llocal's call that tells the CRM who may open it: each person with their roles,
// and their groups, made as they are named.
func (c *crm) roster(who ...signed) {
	c.t.Helper()
	type person struct {
		ID     string   `json:"id"`
		Name   string   `json:"name"`
		Email  string   `json:"email"`
		Owner  bool     `json:"owner"`
		Roles  []string `json:"roles"`
		Groups []string `json:"groups"`
	}
	type group struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	in := struct {
		People []person `json:"people"`
		Groups []group  `json:"groups"`
	}{People: []person{}, Groups: []group{}}
	seen := map[string]bool{}
	for _, p := range who {
		in.People = append(in.People, person{p.ID, p.Name, p.Email, p.Owner, append([]string{}, p.Roles...), append([]string{}, p.Groups...)})
		for _, g := range p.Groups {
			if !seen[g] {
				seen[g], in.Groups = true, append(in.Groups, group{g, g})
			}
		}
	}
	body, _ := json.Marshal(in)
	r := httptest.NewRequest("POST", identity.PeoplePath, strings.NewReader(string(body)))
	r.Header.Set(identity.PeopleHeader, identity.SignPeople("k", c.key, identity.People{Audience: "crm.example.llocal.app", Digest: identity.Digest(body),
		IssuedAt: time.Now().Unix(), Expires: time.Now().Add(time.Minute).Unix()}))
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	if w.Code != 204 {
		c.t.Fatalf("the roster answered %d %s", w.Code, w.Body)
	}
}

// The tables the kit makes for its people are the ones the document gives it.
func TestThePeopleTablesAreTheDocuments(t *testing.T) {
	c := start(t)
	doc, _ := os.ReadFile("docs/SCHEMA.md")
	_, block, _ := strings.Cut(string(doc), "```sql kit\n")
	block, _, _ = strings.Cut(block, "```")
	plain := func(ddl string) string {
		ddl = regexp.MustCompile(`--[^\n]*`).ReplaceAllString(strings.ReplaceAll(ddl, "IF NOT EXISTS ", ""), "")
		return strings.Join(strings.Fields(strings.ReplaceAll(strings.ReplaceAll(ddl, "(", " ( "), ")", " ) ")), " ")
	}
	var made []string
	rows, _ := c.DB.Query(`SELECT sql || ';' FROM sqlite_schema WHERE name IN ('_user', '_user_role', '_group', '_user_group', '_user_group_group') ORDER BY rowid`)
	for rows.Next() {
		var ddl string
		rows.Scan(&ddl)
		made = append(made, ddl)
	}
	rows.Close()
	if plain(block) != plain(strings.Join(made, "\n")) {
		t.Errorf("the kit makes\n%s\nand docs/SCHEMA.md says\n%s", plain(strings.Join(made, "\n")), plain(block))
	}
}

// Only the engine names a record table in SQL, or a table that holds what records say
// (search, their history, their links): everything else asks its builder, which is what
// makes the reader's access a filter that cannot be skipped. Every package is read but the
// engine's, the screens, which have no SQL, and the seeds, which speak the old systems' own.
func TestOnlyTheEngineNamesARecordTable(t *testing.T) {
	doc, _ := os.ReadFile("docs/SCHEMA.md")
	tables := []string{"record", "search", "item_search", "field_history", "record_link", `[a-z0-9_]+__c`}
	for _, m := range regexp.MustCompile(`CREATE TABLE (\w+) \([^\n]*\n\s+id\s+INTEGER PRIMARY KEY REFERENCES record\(id\)`).FindAllStringSubmatch(string(doc), -1) {
		tables = append(tables, m[1])
	}
	if len(tables) < 22 {
		t.Fatalf("only %d record tables were read from the document", len(tables))
	}
	named := regexp.MustCompile(`(?i)\b(FROM|JOIN|INTO|UPDATE|TABLE)\s+("?main"?\.)?"?(` + strings.Join(tables, "|") + `)\b`)
	// What hangs on a record (its files, tags, followers, approvals, notes and mail) is read
	// only through the engine too, by whoever may read that record. A person's own follow is
	// the one row of these read here, after the engine has read the record for them.
	var hanging []string
	for _, m := range regexp.MustCompile(`(?s)CREATE TABLE (\w+) \((.*?)\) STRICT`).FindAllStringSubmatch(string(doc), -1) {
		if strings.Contains(m[2], "REFERENCES record(id)") || slices.Contains([]string{"item", "conversation", "participant"}, m[1]) {
			hanging = append(hanging, m[1])
		}
	}
	read := regexp.MustCompile(`\b(FROM|JOIN)\s+("?main"?\.)?"?(` + strings.Join(hanging, "|") + `)\b`)
	own := regexp.MustCompile(`\b(FROM|JOIN)\s+follower WHERE record_id = \? AND user_id = \?`)
	// A table named by a value put into the SQL could be any of them.
	pieces := regexp.MustCompile("\\b(FROM|JOIN|INTO|UPDATE|TABLE)\\s+(%[a-z]|\"\\s*\\+|`\\s*\\+)")
	files := 0
	filepath.WalkDir(".", func(path string, d os.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && (path == "engine" || path == "base/engine" || path == "web" || path == "scripts/seed" || strings.HasPrefix(d.Name(), ".")) && path != ".":
			return filepath.SkipDir
		case d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go"):
			return nil
		}
		source, _ := os.ReadFile(path)
		files++
		if m := named.FindString(string(source)); m != "" {
			t.Errorf("%s names a record table in SQL (%q): ask the engine", path, m)
		}
		if m := read.FindString(own.ReplaceAllString(string(source), "")); m != "" {
			t.Errorf("%s reads what hangs on a record (%q): ask the engine", path, m)
		}
		if m := pieces.FindString(string(source)); m != "" {
			t.Errorf("%s builds the table its SQL names (%q): name it, or ask the engine", path, m)
		}
		return nil
	})
	if files < 10 {
		t.Errorf("only %d Go files were read", files)
	}
}

// What fails inside the CRM is said to the person in a sentence, and its detail (a
// statement, a table's name) stays in the server's log. An Admin is never told to tell an Admin.
func TestAFailureGivesNoDetail(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme"}})
	if _, err := c.DB.Exec(`DROP TABLE recent_view; DROP TABLE field_history`); err != nil {
		t.Fatal(err)
	}
	for _, ask := range [][2]string{{"GET", "/api/records/account?scope=recent"}, {"DELETE", fmt.Sprintf("/api/records/account/%.0f", acme["id"])}} {
		status, said, _ := c.ask(ana, ask[0], ask[1], nil)
		if status != 500 || said != "Something went wrong in the CRM. If it keeps failing, its page at llocal shows why." {
			t.Errorf("%s %s failed with %d: %s", ask[0], ask[1], status, said)
		}
	}
	if status, said, _ := c.ask(ben, "GET", "/api/records/account?scope=recent", nil); status != 500 || said != "Something went wrong in the CRM. If it keeps happening, tell its Admin." {
		t.Errorf("to someone who is not an Admin, a failure says %d: %s", status, said)
	}
}
