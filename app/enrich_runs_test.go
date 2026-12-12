package app

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

const crmAt = "https://crm.example.llocal.app"

// agentRun is read_company_data_run as an agent reads it.
type agentRun struct {
	ID      int64
	Asked   string
	Planned *int64
	Through *string
	Counts  map[string]int
	URL     string
	Lines   []runLine
}

type runLine struct {
	ID      int64
	Object  string
	Record  int64 `json:"record_id"`
	Name    string
	State   string
	Reason  string
	Kept    []string
	Sources []string
	Domains []struct {
		Domain string
		There  bool `json:"is_there"`
	}
	Values []struct {
		ID    int64
		Field string
		Value any
		State string
	}
	Matches []struct {
		Name   string
		Values map[string]any
	}
	DecidedBy *string `json:"decided_by.name"`
	CanUndo   bool    `json:"can_undo"`
}

func (c *crm) run(who signed, id any) (agentRun, bool) {
	c.t.Helper()
	said, failed := c.call(who, "read_company_data_run", map[string]any{"id": id})
	var out agentRun
	if !failed {
		json.Unmarshal([]byte(said), &out)
	}
	return out, !failed
}

func (r agentRun) line(name string) int {
	return slices.IndexFunc(r.Lines, func(l runLine) bool { return l.Name == name })
}

// A run of the agent is seen as it works, as a vendor's enrichment history is: who asked,
// through which agent, what for; each record it looked at with what it filled and from which
// pages, what it skipped and why, and the companies it was unsure of, waiting for the person.
// Every fill joins the run its answer named, and the tools give the run's page and each
// record's as whole addresses. Undo takes back a value, from the run or the record's history
// alike, a record's values, or the whole run, leaving what was changed since; a match the
// person takes fills the record as theirs, under the run.
func TestARunIsSeenAsTheAgentWorks(t *testing.T) {
	c := start(t)
	c.roster(ana, rep)
	now := time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)
	c.e.Now = func() time.Time { return now }
	account := func(name string) float64 {
		now = now.Add(time.Minute)
		return c.get(rep, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": name}})["id"].(float64)
	}
	blank, acme, quiet, twice := account("Blank Supply"), account("Acme"), account("Quiet Co"), account("Twice Co")

	filled, refused := c.fill(rep, map[string]any{"object": "account", "id": blank, "values": map[string]any{"industry": "Technology", "employees": 120, "description": "Makes blank forms."},
		"domains": []string{"blank.example"}, "sources": []string{"https://blank.example/about"}, "asked": "Fill in our new accounts", "planned": 4})
	at := fmt.Sprintf("%s/o/account/%.0f", crmAt, blank)
	if refused != "" || filled["state"] != "filled" || filled["url"] != at || filled["run_url"] != fmt.Sprintf("%s/company-data/%.0f", crmAt, filled["run"]) {
		t.Fatalf("the first fill: %v %s", filled, refused)
	}
	id := filled["run"]
	offered := c.gaps(rep, map[string]any{"object": "account", "run": id})
	var raw map[string]any
	said, _ := c.call(rep, "find_company_gaps", map[string]any{"object": "account", "run": id})
	json.Unmarshal([]byte(said), &raw)
	if raw["run_url"] != filled["run_url"] || raw["url"] != crmAt+"/company-data" || len(offered.Records) != 3 || offered.Records[0]["url"] != fmt.Sprintf("%s/o/account/%.0f", crmAt, offered.Records[0]["id"]) {
		t.Errorf("the gaps name the run's page and each record's: %v", said)
	}
	unsure, refused := c.fill(rep, map[string]any{"object": "account", "id": acme, "run": id, "skipped": "Two companies by that name in Wyoming", "matches": []map[string]any{
		{"name": "Acme Freight", "values": map[string]any{"website": "https://acmefreight.example", "industry": "Transportation"}, "sources": []string{"https://acmefreight.example"}},
		{"name": "Acme Tools", "values": map[string]any{"website": "https://acmetools.example"}, "domains": []string{"acmetools.example"}, "sources": []string{"https://acmetools.example/about"}},
	}})
	if refused != "" || unsure["state"] != "unsure" || unsure["run"] != id {
		t.Errorf("a company it is unsure of: %v %s", unsure, refused)
	}
	// A fill that names no run, and no new ask, joins the person's last within the hour.
	if skipped, _ := c.fill(rep, map[string]any{"object": "account", "id": quiet, "skipped": "Nothing published"}); skipped["state"] != "skipped" || skipped["run"] != id {
		t.Errorf("a skip: %v", skipped)
	}
	c.fill(rep, map[string]any{"object": "account", "id": twice, "run": id, "matches": []map[string]any{{"name": "Twice Holdings", "values": map[string]any{"phone": "+1 307 555 0100"}, "sources": []string{"https://twice.example"}}}})
	if _, refused := c.fill(rep, map[string]any{"object": "account", "id": quiet, "run": id, "values": map[string]any{"phone": "1"}, "sources": []string{"https://x.example"},
		"matches": []map[string]any{{"name": "Quiet", "values": map[string]any{"phone": "2"}, "sources": []string{"https://x.example"}}}}); refused == "" {
		t.Error("values and matches both")
	}

	got, ok := c.run(rep, id)
	b, a, q := got.line("Blank Supply"), got.line("Acme"), got.line("Quiet Co")
	if !ok || got.URL != filled["run_url"] || got.Asked != "Fill in our new accounts" || *got.Planned != 4 || *got.Through != "Claude" || len(got.Lines) != 4 || b < 0 || a < 0 || q < 0 ||
		fmt.Sprint(got.Counts) != "map[filled:1 skipped:1 unsure:2]" {
		t.Fatalf("the run: %+v", got)
	}
	if l := got.Lines[b]; l.State != "filled" || len(l.Values) != 3 || fmt.Sprint(l.Sources) != "[https://blank.example/about]" || fmt.Sprint(l.Domains) != "[{blank.example true}]" || !l.CanUndo {
		t.Errorf("what it filled: %+v", l)
	}
	if l := got.Lines[a]; l.State != "unsure" || l.Reason != "Two companies by that name in Wyoming" || len(l.Matches) != 2 || l.Matches[1].Name != "Acme Tools" {
		t.Errorf("what waits for the person: %+v", l)
	}
	if l := got.Lines[q]; l.State != "skipped" || l.Reason != "Nothing published" || len(l.Values) != 0 {
		t.Errorf("what it skipped: %+v", l)
	}

	// The record says which of its values the agent filled, from which pages, in which run.
	on := fmt.Sprintf("/api/records/account/%.0f", blank)
	mine := func() map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, v := range c.get(rep, "GET", on+"/filled", nil)["list"].([]any) {
			out[v.(map[string]any)["field"].(string)] = v.(map[string]any)
		}
		return out
	}
	if f := mine(); len(f) != 3 || f["industry"]["run"] != id || fmt.Sprint(f["industry"]["sources"]) != "[https://blank.example/about]" || f["industry"]["through"] != "Claude" {
		t.Errorf("the record's own: %v", f)
	}

	// One value taken back from the run's page, another from the record's history: both say so on the run.
	value := func(field string) float64 {
		got, _ := c.run(rep, id)
		for _, v := range got.Lines[got.line("Blank Supply")].Values {
			if v.Field == field {
				return float64(v.ID)
			}
		}
		return 0
	}
	if back := c.get(rep, "POST", fmt.Sprintf("/api/enrich/values/%.0f/undo", value("industry")), nil); back["run"] != id {
		t.Errorf("an undo answers its run: %v", back)
	}
	for _, line := range c.get(rep, "GET", on+"/timeline", nil)["past"].([]any) {
		if line := line.(map[string]any); line["field"] == "employees" {
			c.get(rep, "POST", fmt.Sprintf("%s/history/%.0f/undo", on, line["id"]), nil)
		}
	}
	if status, _, _ := c.ask(rep, "POST", fmt.Sprintf("/api/enrich/values/%.0f/undo", value("industry")), nil); status != 409 {
		t.Errorf("a value taken back twice: %d", status)
	}
	got, _ = c.run(rep, id)
	states := map[string]string{}
	for _, v := range got.Lines[got.line("Blank Supply")].Values {
		states[v.Field] = v.State
	}
	if fmt.Sprint(states) != "map[description:in employees:undone industry:undone]" || len(mine()) != 1 {
		t.Errorf("after two undos: %v %v", states, mine())
	}

	// The person takes one of the companies the agent was unsure of, and turns down the other's.
	took := c.get(rep, "POST", fmt.Sprintf("/api/enrich/lines/%d/take", got.Lines[got.line("Acme")].ID), map[string]any{"match": 1})
	if took["state"] != "filled" || fmt.Sprint(took["filled"], took["domains"]) != "[website] [acmetools.example]" {
		t.Errorf("a match taken: %v", took)
	}
	if acmeNow := c.get(rep, "GET", fmt.Sprintf("/api/records/account/%.0f", acme), nil); acmeNow["website"] != "https://acmetools.example" || acmeNow["industry"] != nil {
		t.Errorf("Acme after its match was taken: %v", acmeNow)
	}
	c.get(rep, "POST", fmt.Sprintf("/api/enrich/lines/%d/reject", got.Lines[got.line("Twice Co")].ID), nil)
	if status, _, _ := c.ask(rep, "POST", fmt.Sprintf("/api/enrich/lines/%d/reject", got.Lines[got.line("Twice Co")].ID), nil); status != 409 {
		t.Errorf("decided twice: %d", status)
	}
	got, _ = c.run(rep, id)
	if l := got.Lines[got.line("Acme")]; l.State != "filled" || *l.DecidedBy != "Bo Rhee" || fmt.Sprint(got.Counts) != "map[filled:2 skipped:2 unsure:0]" {
		t.Errorf("after the person chose: %+v %v", l, got.Counts)
	}

	// The whole run taken back, but for what the person changed since.
	c.get(rep, "PATCH", on, map[string]any{"values": map[string]any{"description": "Our own words."}})
	undone, failed := c.call(rep, "undo_company_data_run", map[string]any{"id": id})
	var counts map[string]any
	json.Unmarshal([]byte(undone), &counts)
	if failed || counts["undone"] != float64(3) || counts["left"] != float64(1) || counts["url"] != filled["run_url"] {
		t.Errorf("the run undone: %s", undone)
	}
	if page := c.get(rep, "GET", fmt.Sprintf("/api/accounts/%.0f/summary", blank), nil); fmt.Sprint(page["domains"]) != "[]" {
		t.Errorf("its domain stays: %v", page["domains"])
	}
	if got := c.get(rep, "GET", on, nil); got["description"] != "Our own words." {
		t.Errorf("the person's own words were taken back: %v", got)
	}
}

// A run is seen by whoever may read a record of it, and of it only those records: the
// asker's own runs always, someone else's never when it holds none of theirs, and what it was
// asked only by who may read all it looked at.
func TestARunShowsOnlyWhatThePersonMayRead(t *testing.T) {
	c := start(t)
	cy := signed{ID: "c7", Name: "Cy Marsh", Email: "cy@northwind.example", Roles: []string{"sales"}}
	c.roster(ana, rep, cy)
	if status, said, _ := c.ask(ana, "PATCH", "/api/setup/access/objects/account", map[string]any{"default_access": "private"}); status != 204 {
		t.Fatalf("private accounts: %d %s", status, said)
	}
	hers := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Zorblax Holdings"}})["id"]
	his := c.get(cy, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Cy Supply"}})["id"]
	first, _ := c.fill(ana, map[string]any{"object": "account", "id": hers, "values": map[string]any{"industry": "Retail"}, "sources": []string{"https://zorblax.example"}, "asked": "Fill in Zorblax Holdings and Cy Supply"})
	c.fill(ana, map[string]any{"object": "account", "id": his, "run": first["run"], "values": map[string]any{"industry": "Banking"}, "sources": []string{"https://cysupply.example"}})

	if got, ok := c.run(ana, first["run"]); !ok || len(got.Lines) != 2 || got.Asked == "" {
		t.Errorf("Ana's own run: %+v", got)
	}
	got, ok := c.run(cy, first["run"])
	if !ok || len(got.Lines) != 1 || got.Lines[0].Name != "Cy Supply" || got.Asked != "" || fmt.Sprint(got.Counts) != "map[filled:1 skipped:0 unsure:0]" || strings.Contains(fmt.Sprint(got), "Zorblax") {
		t.Errorf("Cy reads the run of his record alone: %+v", got)
	}
	if got, ok := c.run(rep, first["run"]); ok {
		t.Errorf("Bo reads a run with nothing of his: %+v", got)
	}
	for who, want := range map[*signed]int{&ana: 1, &cy: 1, &rep: 0} {
		if runs := c.get(*who, "GET", "/api/enrich/runs", nil)["list"].([]any); len(runs) != want || strings.Contains(fmt.Sprint(runs), "Zorblax") && who != &ana {
			t.Errorf("%s lists %v", who.Name, runs)
		}
	}
	zl, _ := c.run(ana, first["run"])
	line := zl.Lines[zl.line("Zorblax Holdings")]
	for _, path := range []string{fmt.Sprintf("/api/enrich/lines/%d/undo", line.ID), fmt.Sprintf("/api/enrich/values/%d/undo", line.Values[0].ID)} {
		if status, said, _ := c.ask(cy, "POST", path, nil); status != 404 || strings.Contains(said, "Zorblax") {
			t.Errorf("Cy at Ana's record, %s: %d %s", path, status, said)
		}
	}
	if status, _, _ := c.ask(rep, "GET", fmt.Sprintf("/api/records/account/%.0f/filled", hers), nil); status != 404 {
		t.Errorf("Bo reads what filled Ana's record: %d", status)
	}
	// Cy undoing the run takes back his own record's value and leaves Ana's alone.
	if undone := c.get(cy, "POST", fmt.Sprintf("/api/enrich/runs/%.0f/undo", first["run"]), nil); undone["undone"] != float64(1) || undone["left"] != float64(0) {
		t.Errorf("Cy undid %v", undone)
	}
	if got := c.get(ana, "GET", fmt.Sprintf("/api/records/account/%.0f", hers), nil); got["industry"] != "Retail" {
		t.Errorf("Ana's record after Cy's undo: %v", got)
	}
}

// Every tool that changes something answers url, the whole address of the page where the
// person sees what it did, and so do the reading tools of one place.
func TestEveryChangeSaysWhereToLook(t *testing.T) {
	c := start(t)
	c.roster(ana)
	const version = "2026-07-28"
	r := httptest.NewRequest("POST", "/_mcp", strings.NewReader(`{"jsonrpc": "2.0", "id": 1, "method": "tools/list", "params": {"_meta": {"io.modelcontextprotocol/protocolVersion": "`+version+`"}}}`))
	c.sign(r, signed{ID: ana.ID, Name: ana.Name, Email: ana.Email, Roles: ana.Roles, Owner: true, Agent: "Claude"})
	r.Header.Set("Mcp-Protocol-Version", version)
	r.Header.Set("Mcp-Method", "tools/list")
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	var listed struct {
		Result struct {
			Tools []struct {
				Name string
				Meta map[string]string `json:"_meta"`
			}
		}
	}
	json.Unmarshal(w.Body.Bytes(), &listed)
	if len(listed.Result.Tools) < 100 {
		t.Fatalf("the tools: %s", w.Body)
	}
	for _, tool := range listed.Result.Tools {
		method, route, _ := strings.Cut(tool.Meta["app.llocal/route"], " ")
		if method == "GET" {
			continue
		}
		if !slices.ContainsFunc(seenAt, func(p struct{ method, route, page string }) bool {
			return (p.method == "" || p.method == method) && (route == p.route || strings.HasPrefix(route, p.route+"/"))
		}) {
			t.Errorf("%s (%s %s) says nowhere a person sees what it did: give its route a page in seenAt", tool.Name, method, route)
		}
	}

	answer := func(tool string, arguments map[string]any) map[string]any {
		t.Helper()
		said, failed := c.call(ana, tool, arguments)
		var out map[string]any
		if failed || json.Unmarshal([]byte(said), &out) != nil {
			t.Fatalf("%s: %s", tool, said)
		}
		return out
	}
	made := answer("create_record", map[string]any{"object": "account", "values": map[string]any{"name": "Linked Co"}})
	at := fmt.Sprintf("%s/o/account/%.0f", crmAt, made["id"])
	note := answer("log_activity", map[string]any{"object": "account", "id": made["id"], "kind": "note", "body": "Called them."})
	for _, want := range []struct {
		tool string
		args map[string]any
		url  string
	}{
		{"create_record", nil, at},
		{"update_record", map[string]any{"object": "account", "id": made["id"], "values": map[string]any{"phone": "555"}}, at},
		{"log_activity", nil, at},
		{"change_activity", map[string]any{"id": note["id"], "body": "Called them twice."}, at},
		{"add_task", map[string]any{"subject": "Call back", "what_id": made["id"]}, ""},
		{"begin_import", map[string]any{"file_name": "Accounts.csv", "total_bytes": 10}, ""},
		{"get_record", map[string]any{"object": "account", "id": made["id"]}, at},
		{"find_records", map[string]any{"object": "account"}, crmAt + "/o/account"},
		{"delete_record", map[string]any{"object": "account", "id": made["id"]}, crmAt + "/bin"},
		{"restore_record", map[string]any{"id": made["id"]}, at},
	} {
		got := made
		switch want.tool {
		case "log_activity":
			got = note
		case "create_record":
		default:
			got = answer(want.tool, want.args)
		}
		switch want.tool {
		case "add_task":
			want.url = fmt.Sprintf("%s/o/task/%.0f", crmAt, got["id"])
		case "begin_import":
			want.url = fmt.Sprintf("%s/setup/import/%.0f", crmAt, got["id"])
		}
		if got["url"] != want.url {
			t.Errorf("%s answers url %v, not %s", want.tool, got["url"], want.url)
		}
	}
	// A person at a screen is not given it: the page is where they are.
	if _, has := c.get(ana, "PATCH", fmt.Sprintf("/api/records/account/%.0f", made["id"]), map[string]any{"values": map[string]any{"phone": "556"}})["url"]; has {
		t.Error("a screen's answer carries the url an agent is given")
	}
}
