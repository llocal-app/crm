package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

// move sends a file as Setup's Import page does, in pieces, and does the work it starts.
func (c *crm) move(who signed, name string, raw []byte, piece int) map[string]any {
	c.t.Helper()
	run := c.get(who, "POST", "/api/setup/imports", map[string]any{"file_name": name, "total_bytes": len(raw)})
	id := run["id"].(float64)
	for at := 0; at < len(raw); at += piece {
		w := c.upload(who, "PUT", fmt.Sprintf("/api/setup/imports/%.0f/upload?offset=%d", id, at), raw[at:min(at+piece, len(raw))])
		if w.Code != 200 {
			c.t.Fatalf("a piece at %d: %d %s", at, w.Code, w.Body)
		}
	}
	c.settle()
	return c.get(who, "GET", fmt.Sprintf("/api/setup/imports/%.0f", id), nil)
}

func (c *crm) settle() {
	c.t.Helper()
	for range 1_000_000 {
		more, err := c.e.Work(context.Background())
		if err != nil {
			c.t.Fatal(err)
		}
		if !more {
			return
		}
	}
}

// load saves a plan's mapping as it stands, loads it (or tries it), and answers the run after.
func (c *crm) load(who signed, plan map[string]any, dry, flows bool) map[string]any {
	c.t.Helper()
	id := plan["run"].(map[string]any)["id"].(float64)
	if status, said, _ := c.ask(who, "PUT", fmt.Sprintf("/api/setup/imports/%.0f/mapping", id), plan["mapping"]); status != 200 {
		c.t.Fatalf("the mapping: %d %s", status, said)
	}
	c.get(who, "POST", fmt.Sprintf("/api/setup/imports/%.0f/load", id), map[string]any{"dry_run": dry, "flows_on": flows})
	c.settle()
	return c.get(who, "GET", fmt.Sprintf("/api/setup/imports/%.0f", id), nil)["run"].(map[string]any)
}

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, body := range files {
		w, _ := z.Create(name)
		w.Write([]byte(body))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// The whole road through the API, as the page and an agent take it: an upload cut off and
// carried on, the mapping, a trial, the move, the check with its CSV, Undo; every route an
// Admin's alone.
func TestTheMoveThroughTheAPI(t *testing.T) {
	c := start(t)
	c.roster(ana, rep)
	raw := generated(t, 400, 7)
	run := c.get(ana, "POST", "/api/setup/imports", map[string]any{"file_name": "northwind.zip", "total_bytes": len(raw)})
	id := run["id"].(float64)
	piece := func(at, end int) (int, string) {
		w := c.upload(ana, "PUT", fmt.Sprintf("/api/setup/imports/%.0f/upload?offset=%d", id, at), raw[at:end])
		return w.Code, strings.TrimSpace(w.Body.String())
	}
	half := len(raw) / 2
	if status, said := piece(0, half); status != 200 {
		t.Fatalf("the first half: %d %s", status, said)
	}
	// The connection drops; the page, refreshed, sends from where it thinks it was, and is told where the upload is.
	if status, said := piece(10, half); status != 409 || said != fmt.Sprintf("The upload is at %d bytes: send from there.", half) {
		t.Errorf("a piece from the wrong place: %d %s", status, said)
	}
	if status, said := piece(half, len(raw)); status != 200 {
		t.Fatalf("the rest: %d %s", status, said)
	}
	c.settle()
	plan := c.get(ana, "GET", fmt.Sprintf("/api/setup/imports/%.0f", id), nil)
	if r := plan["run"].(map[string]any); r["state"] != "mapping" || plan["problems"] != float64(0) {
		t.Fatalf("after the upload: %v, %v problems", r, plan["problems"])
	}
	for _, who := range []signed{rep} {
		for _, ask := range [][2]string{{"GET", "/api/setup/imports"}, {"GET", fmt.Sprintf("/api/setup/imports/%.0f", id)}, {"POST", fmt.Sprintf("/api/setup/imports/%.0f/load", id)},
			{"GET", fmt.Sprintf("/api/setup/imports/%.0f/report", id)}, {"POST", fmt.Sprintf("/api/setup/imports/%.0f/undo", id)}, {"GET", fmt.Sprintf("/api/setup/imports/%.0f/refused.csv", id)},
			{"GET", "/api/setup/export"}, {"DELETE", fmt.Sprintf("/api/setup/imports/%.0f", id)}, {"POST", "/api/setup/imports"},
			{"POST", fmt.Sprintf("/api/setup/imports/%.0f/look", id)}, {"GET", fmt.Sprintf("/api/setup/imports/%.0f/owned?person=u1", id)},
			{"GET", fmt.Sprintf("/api/setup/imports/%.0f/rows?object=Account", id)}, {"GET", fmt.Sprintf("/api/setup/imports/%.0f/empty-links", id)}, {"POST", fmt.Sprintf("/api/setup/imports/%.0f/retry", id)},
			{"PUT", fmt.Sprintf("/api/setup/imports/%.0f/source", id)}} {
			if status, said, _ := c.ask(who, ask[0], ask[1], map[string]any{}); status != 403 && status != 400 {
				t.Errorf("%s %s by a Sales rep: %d %s", ask[0], ask[1], status, said)
			}
		}
		if w := c.upload(who, "PUT", fmt.Sprintf("/api/setup/imports/%.0f/upload?offset=0", id), []byte("x")); w.Code != 403 {
			t.Errorf("a piece from a Sales rep: %d", w.Code)
		}
	}
	trial := c.load(ana, plan, true, false)
	if trial["state"] != "ready" || !strings.HasPrefix(trial["line"].(string), "All 380 records would come across") {
		t.Errorf("the trial: %v %v", trial, c.get(ana, "GET", fmt.Sprintf("/api/setup/imports/%.0f/report", id), nil)["refused"])
	}
	done := c.load(ana, plan, false, false)
	if done["state"] != "done" || done["line"] != "All 380 records came across." {
		t.Errorf("the move: %v", done)
	}
	report := c.get(ana, "GET", fmt.Sprintf("/api/setup/imports/%.0f/report", id), nil)
	if report["came"] != float64(380) || len(report["samples"].([]any)) == 0 || report["differ"] != float64(0) {
		t.Errorf("the report: %v %v %v", report["came"], len(report["samples"].([]any)), report["differ"])
	}
	if text, failed := c.call(ana, "import_report", map[string]any{"id": id}); failed || !strings.Contains(text, `"line":"All 380 records came across."`) {
		t.Errorf("the report, as an agent reads it: %.300s", text)
	}
	if text, failed := c.call(ana, "list_imports", nil); failed || !strings.Contains(text, `"state":"done"`) {
		t.Errorf("the imports, as an agent reads them: %.300s", text)
	}
	if w := c.upload(ana, "GET", fmt.Sprintf("/api/setup/imports/%.0f/refused.csv", id), nil); w.Code != 200 || w.Body.String() != "object,id,why\n" {
		t.Errorf("the CSV of what needs a look: %d %q", w.Code, w.Body)
	}
	if text, failed := c.call(ana, "undo_import", map[string]any{"id": id}); failed {
		t.Fatalf("undo: %s", text)
	}
	c.settle()
	if r := c.get(ana, "GET", fmt.Sprintf("/api/setup/imports/%.0f", id), nil)["run"].(map[string]any); r["state"] != "undone" {
		t.Errorf("after Undo: %v", r)
	}
	if n := c.e.Catalog(); n == nil {
		t.Fatal("no catalog")
	}
	if page := c.get(ana, "GET", "/api/records/account?totals=", nil); page["count"] != float64(0) {
		t.Errorf("accounts left after Undo: %v", page["count"])
	}
}

// A sheet: its headers to fields, a lookup by name, an owner by email, and two rows that are
// one person; once updating what is here, once leaving it.
func TestASpreadsheetWithDuplicates(t *testing.T) {
	c := start(t)
	c.roster(ana, rep)
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme Supply"}})
	c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Reyes", "email": "dana@acme.example", "account_id": acme["id"]}})
	sheet := []byte("First Name,Last Name,Email,Account,Phone,Owner,Favourite Colour\n" +
		"Dana,Reyes,dana@acme.example,Acme Supply,555-0100,bo@northwind.example,Teal\n" +
		"Lou,Park,lou@granite.example,Granite Works,555-0101,nobody@elsewhere.example,Red\n" +
		"Lou,Park,LOU@granite.example,,555-0199,,Red\n")
	plan := c.move(ana, "Contacts.csv", sheet, 1<<20)
	mapping := plan["mapping"].(map[string]any)["objects"].([]any)[0].(map[string]any)
	got := map[string]string{}
	for _, f := range mapping["fields"].([]any) {
		fm := f.(map[string]any)
		got[fm["source"].(string)] = fmt.Sprint(fm["to"], fm["make"])
	}
	if mapping["to"] != "contact" || mapping["duplicates"] != "update" || got["First Name"] != "first_name<nil>" || got["Account"] != "account_id<nil>" ||
		got["Owner"] != "owner_id<nil>" || got["Favourite Colour"] != "favourite_colour__ctrue" {
		t.Fatalf("the sheet's mapping: %v %v", mapping["to"], got)
	}
	run := c.load(ana, plan, false, false)
	if run["line"] != "All 3 rows came across, as 2 records." {
		t.Errorf("the sheet: %v", run)
	}
	report := c.get(ana, "GET", fmt.Sprintf("/api/setup/imports/%.0f/report", run["id"]), nil)
	if o := report["objects"].([]any)[0].(map[string]any); o["made"] != float64(1) || o["updated"] != float64(2) {
		t.Errorf("made and updated: %v", o)
	}
	people := c.get(ana, "GET", "/api/records/contact?fields=name,email,phone,account_id,owner_id,favourite_colour__c&sort=email", nil)["records"].([]any)
	if len(people) != 2 {
		t.Fatalf("contacts: %v", people)
	}
	dana, lou := people[0].(map[string]any), people[1].(map[string]any)
	// Dana was here: she keeps her owner, and takes what she lacked. Lou is the sheet's own: his
	// first row, which the second, in the file again, only adds to.
	if dana["phone"] != "555-0100" || dana["owner_id.name"] != "Ana Ortiz" || dana["favourite_colour__c"] != "Teal" || lou["phone"] != "555-0101" || lou["account_id"] != nil {
		t.Errorf("Dana %v, Lou %v", dana, lou)
	}
	// The same sheet again, told to leave duplicates alone: nothing changes.
	again := c.move(ana, "Contacts.csv", sheet, 1<<20)
	for _, o := range again["mapping"].(map[string]any)["objects"].([]any) {
		o.(map[string]any)["duplicates"] = "skip"
	}
	run = c.load(ana, again, false, false)
	if run["line"] != "All 3 rows came across, as 2 records already here: nothing changed." {
		t.Errorf("the sheet again: %v\n%s", run, differs(c.get(ana, "GET", fmt.Sprintf("/api/setup/imports/%.0f/report?samples=all", run["id"]), nil)))
	}

	// A workbook, one object a sheet, with a day and a number in it.
	book := zipOf(t, map[string]string{
		"xl/workbook.xml":            `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Accounts" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/styles.xml":              `<styleSheet><cellXfs><xf numFmtId="0"/><xf numFmtId="14"/></cellXfs></styleSheet>`,
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row r="1"><c t="inlineStr"><is><t>Account Name</t></is></c><c t="inlineStr"><is><t>Annual Revenue</t></is></c><c t="inlineStr"><is><t>Since</t></is></c></row>` +
			`<row r="2"><c t="inlineStr"><is><t>Granite Works</t></is></c><c><v>2500000.5</v></c><c s="1"><v>46361</v></c></row></sheetData></worksheet>`,
	})
	plan = c.move(ana, "Book.xlsx", book, 1<<20)
	run = c.load(ana, plan, false, false)
	if run["line"] != "The one record came across." {
		t.Errorf("the workbook: %v", run)
	}
	granite := c.get(ana, "GET", "/api/records/account?filter=name+%3D+Granite+Works&fields=annual_revenue,since__c", nil)["records"].([]any)
	if len(granite) != 1 || granite[0].(map[string]any)["annual_revenue"] != float64(250000050) || granite[0].(map[string]any)["since__c"] != "2026-12-05" {
		t.Errorf("Granite Works from the workbook: %v", granite)
	}
	// What a workbook can't be read safely as is refused with what to do.
	bad := zipOf(t, map[string]string{"xl/workbook.xml": `<!DOCTYPE x [<!ENTITY a "a">]><workbook/>`})
	if r := c.move(ana, "Bad.xlsx", bad, 1<<20)["run"].(map[string]any); r["state"] != "failed" || !strings.Contains(r["error"].(string), "Save each sheet as CSV") {
		t.Errorf("a workbook with a DTD: %v", r)
	}
}

// A load ends as a person's saves would: rules refuse, roll-ups and scores are worked out,
// the owner's access holds, a record waiting for an approval is not changed; and flows and
// the bell stay quiet unless asked.
func TestALoadEndsAsTheEngineLeavesIt(t *testing.T) {
	c := start(t)
	c.roster(ana, rep)
	c.get(ana, "POST", "/api/setup/fields", map[string]any{"object": "account", "label": "Open Total", "type": "rollup",
		"rollup": map[string]any{"fn": "sum", "object": "opportunity", "lookup": "account_id", "field": "amount"}})
	c.get(ana, "POST", "/api/setup/rules/account", map[string]any{"name": "A web address", "criteria": `AND(ISBLANK(Website), Name = "No Site")`, "message": "Give its web address.", "field": "website", "is_active": true})
	if status, said, _ := c.ask(ana, "PUT", "/api/setup/scoring", map[string]any{"rules": []map[string]any{{"name": "Has an email", "criteria": "NOT(ISBLANK(email))", "points": 10}}}); status != 204 {
		t.Fatal(said)
	}
	flow := c.get(ana, "POST", "/api/setup/flows", map[string]any{"name": "Welcome", "object": "account", "trigger": "made", "steps": []map[string]any{{"do": "set", "values": map[string]any{"description": "welcomed"}}}})
	c.get(ana, "POST", fmt.Sprintf("/api/setup/flows/%.0f/switch", flow["id"]), map[string]any{"on": true})
	c.settle()
	bundle := func(amount, more string) []byte {
		return zipOf(t, map[string]string{
			"manifest.json": `{"version": 1, "source": "test:parity", "users": [{"id": "u1", "name": "Bo Rhee", "email": "bo@northwind.example"}],
				"objects": [{"name": "Account", "count": 2, "fields": [{"name": "Name", "type": "text"}]},
				{"name": "Lead", "count": 1, "fields": [{"name": "LastName", "type": "text"}, {"name": "Email", "type": "email"}]},
				{"name": "Opportunity", "count": 2, "fields": [{"name": "Name", "type": "text"}, {"name": "Amount", "type": "currency"}, {"name": "CloseDate", "type": "date"}, {"name": "AccountId", "type": "lookup", "lookup": "Account"}]}]}`,
			"objects/Account.ndjson": `{"id": "a1", "fields": {"Name": "Granite Works"}, "owner": "u1"}` + "\n" + `{"id": "a2", "fields": {"Name": "No Site"}}` + "\n" + more,
			"objects/Lead.ndjson":    `{"id": "l1", "fields": {"LastName": "Okafor", "Email": "sam@new.example"}, "owner": "u1"}` + "\n",
			"objects/Opportunity.ndjson": `{"id": "o1", "fields": {"Name": "Crushers", "Amount": ` + amount + `, "CloseDate": "2027-01-31"}, "refs": {"AccountId": "a1"}, "owner": "u1"}` + "\n" +
				`{"id": "o2", "fields": {"Name": "Belts", "Amount": 500, "CloseDate": "2027-01-31"}, "refs": {"AccountId": "a1"}, "owner": "u1"}` + "\n",
		})
	}
	run := c.load(ana, c.move(ana, "parity.zip", bundle("1000", ""), 1<<20), false, false)
	if run["line"] != "4 of 5 records came across. 1 needs a look." {
		t.Errorf("the load: %v", run)
	}
	csv := c.upload(ana, "GET", fmt.Sprintf("/api/setup/imports/%.0f/refused.csv", run["id"]), nil).Body.String()
	if csv != "object,id,why\nAccount,a2,Give its web address.\n" {
		t.Errorf("what needs a look: %q", csv)
	}
	granite := c.get(rep, "GET", "/api/records/account?fields=name,open_total__c,description,owner_id", nil)["records"].([]any)
	if len(granite) != 1 || granite[0].(map[string]any)["open_total__c"] != float64(150000) || granite[0].(map[string]any)["description"] != nil ||
		granite[0].(map[string]any)["owner_id.name"] != "Bo Rhee" {
		t.Errorf("Granite Works, as its owner reads it: %v", granite)
	}
	if lead := c.get(ana, "GET", "/api/records/lead?fields=score", nil)["records"].([]any); len(lead) != 1 || lead[0].(map[string]any)["score"] != float64(10) {
		t.Errorf("the lead's score: %v", lead)
	}
	var runs, told int
	c.DB.QueryRow(`SELECT count(*) FROM flow_run`).Scan(&runs)
	c.DB.QueryRow(`SELECT count(*) FROM notification`).Scan(&told)
	if runs != 0 || told != 0 {
		t.Errorf("a quiet load started %d runs and told %d", runs, told)
	}

	// A deal waiting for an approval is not changed by the next run, which says why.
	ask := c.get(ana, "POST", "/api/setup/flows", map[string]any{"name": "Big deals", "object": "opportunity", "trigger": "changed", "criteria": "Amount > 5000",
		"steps": []map[string]any{{"do": "ask", "user": 1, "message": "May it?"}}})
	c.get(ana, "POST", fmt.Sprintf("/api/setup/flows/%.0f/switch", ask["id"]), map[string]any{"on": true})
	var crushers float64
	for _, d := range c.get(ana, "GET", "/api/records/opportunity?fields=name", nil)["records"].([]any) {
		if d.(map[string]any)["name"] == "Crushers" {
			crushers = d.(map[string]any)["id"].(float64)
		}
	}
	if status, said, _ := c.ask(rep, "PATCH", fmt.Sprintf("/api/records/opportunity/%.0f", crushers), map[string]any{"values": map[string]any{"amount": 900000}}); status != 200 || !strings.Contains(said, "held") {
		t.Fatalf("a held change: %d %s", status, said)
	}
	run = c.load(ana, c.move(ana, "parity.zip", bundle("2000", `{"id": "a3", "fields": {"Name": "River Mill"}}`+"\n"), 1<<20), false, true)
	csv = c.upload(ana, "GET", fmt.Sprintf("/api/setup/imports/%.0f/refused.csv", run["id"]), nil).Body.String()
	if !strings.Contains(csv, `Opportunity,o1,"This opportunity waits for Ana Ortiz to approve it`) {
		t.Errorf("a run over a held deal: %q", csv)
	}
	// Asked to, a load lets flows run: the account it made is welcomed.
	c.settle()
	c.DB.QueryRow(`SELECT count(*) FROM flow_run WHERE flow_version_id IN (SELECT id FROM flow_version WHERE flow_id = ?)`, flow["id"]).Scan(&runs)
	if mill := c.get(ana, "GET", "/api/records/account?filter=name+%3D+River+Mill&fields=description", nil)["records"].([]any); runs != 1 || len(mill) != 1 || mill[0].(map[string]any)["description"] != "welcomed" {
		t.Errorf("with flows on: %d runs; River Mill %v", runs, mill)
	}
}

// What leaves loads back: an export of a company, into a fresh CRM, checks even.
func TestAnExportComesBackEven(t *testing.T) {
	c := start(t)
	c.roster(ana, rep)
	c.get(ana, "POST", "/api/setup/fields", map[string]any{"object": "account", "label": "Tier", "type": "picklist", "values": []map[string]any{{"value": "Gold"}, {"value": "Silver"}}})
	c.get(ana, "POST", "/api/setup/objects", map[string]any{"label": "Site", "plural_label": "Sites", "fields": []map[string]any{{"label": "Account", "type": "lookup", "lookup": "account"}, {"label": "Budget", "type": "currency"}}})
	for i := range 6 {
		acct := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": fmt.Sprint("Account ", i), "tier__c": []string{"Gold", "Silver"}[i%2], "annual_revenue": 100050 * (i + 1), "owner_id": nil}})
		contact := c.get(rep, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"first_name": "Pat", "last_name": fmt.Sprint("Person ", i), "email": fmt.Sprintf("pat%d@acme.example", i), "account_id": acct["id"]}})
		c.get(rep, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": fmt.Sprint("Deal ", i), "amount": 123456 * (i + 1), "close_date": "2027-01-31", "account_id": acct["id"],
			"stage_id": []string{"Prospecting", "Qualification", "Closed Won"}[i%3]}})
		c.get(ana, "POST", "/api/records/site__c", map[string]any{"values": map[string]any{"name": fmt.Sprint("Site ", i), "account__c": acct["id"], "budget__c": 999 * i}})
		c.get(rep, "POST", fmt.Sprintf("/api/records/contact/%.0f/activities", contact["id"]), map[string]any{"kind": "note", "body": fmt.Sprint("Met them, ", i)})
		if i == 0 {
			c.upload(ana, "POST", fmt.Sprintf("/api/records/account/%.0f/files?name=plan.txt", acct["id"]), []byte("the plan"))
		}
	}
	c.get(ana, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"last_name": "Person 1", "email": "pat1@acme.example", "company": "Account 1"}})
	// How it is set up, which leaves with it: a flow that asks a person, a validation rule, a
	// scoring rule, a list view, a saved report on a dashboard, a response-time policy, a
	// saved reply, a template, who may see what, the audit, and the history of changes.
	an := c.number(ana)
	c.get(ana, "POST", "/api/setup/flows", map[string]any{"name": "Discounts", "object": "opportunity", "trigger": "changed", "criteria": "ISCHANGED(Amount)",
		"steps": []map[string]any{{"do": "ask", "user": an, "message": "{{Name}} changed"}}})
	c.get(ana, "POST", "/api/setup/rules/account", map[string]any{"name": "Tier needed", "criteria": `ISBLANK(TEXT(tier__c)) && annual_revenue > 1000000000`, "message": "Big accounts need a tier."})
	if status, said, _ := c.ask(ana, "PUT", "/api/setup/scoring", map[string]any{"rules": []map[string]any{{"name": "Has an email", "criteria": "NOT(ISBLANK(email))", "points": 10}}}); status != 204 {
		t.Fatal(said)
	}
	c.get(ana, "POST", "/api/views/account", map[string]any{"name": "Gold accounts", "scope": "all", "columns": []string{"name", "tier__c"}, "filters": []map[string]any{{"field": "tier__c", "op": "=", "value": "Gold"}}})
	kept := c.get(ana, "POST", "/api/reports", map[string]any{"name": "Revenue by tier", "folder": "Team reports", "definition": map[string]any{"object": "account", "rows": []map[string]any{{"field": "tier__c"}}, "values": []map[string]any{{"fn": "sum", "field": "annual_revenue"}}}})
	board := c.get(ana, "POST", "/api/dashboards", map[string]any{"name": "Tiers", "folder": "Team reports"})
	if status, said, _ := c.ask(ana, "POST", fmt.Sprintf("/api/dashboards/%.0f/tiles", board["id"]), map[string]any{"report_id": kept["id"], "title": "Revenue by tier", "chart": "bars"}); status >= 300 {
		t.Fatal(said)
	}
	c.get(ana, "POST", "/api/setup/sla", map[string]any{"name": "Gold promise", "first_reply_minutes": 30, "resolution_minutes": 240, "business_hours": false})
	// Two sets of business hours, the first the default, a holiday kept by both and one by one,
	// a team's hours, and a promise that names its own.
	week := []map[string]int{{"weekday": 1, "from_minute": 540, "to_minute": 1020}, {"weekday": 2, "from_minute": 540, "to_minute": 1020}}
	c.get(ana, "POST", "/api/setup/hours", map[string]any{"name": "Weekdays", "time_zone": "America/Denver", "week": week})
	europe := c.get(ana, "POST", "/api/setup/hours", map[string]any{"name": "Europe", "time_zone": "Europe/Berlin", "week": week[:1]})
	c.get(ana, "POST", "/api/setup/holidays", map[string]any{"name": "New Year", "start_date": "2027-01-01"})
	c.get(ana, "POST", "/api/setup/holidays", map[string]any{"name": "Unity Day", "start_date": "2027-10-03", "business_hours_ids": []any{europe["id"]}})
	var sales int
	c.DB.QueryRow(`SELECT id FROM _group WHERE name = 'Sales'`).Scan(&sales)
	if status, said, _ := c.ask(ana, "PUT", fmt.Sprintf("/api/setup/teams/%d/hours", sales), map[string]any{"business_hours_id": europe["id"]}); status >= 300 {
		t.Fatal(said)
	}
	c.get(ana, "POST", "/api/setup/sla", map[string]any{"name": "Europe promise", "criteria": `ISPICKVAL(priority, "Urgent")`, "first_reply_minutes": 60, "business_hours_id": europe["id"]})
	c.get(ana, "POST", "/api/macros", map[string]any{"name": "Thanks", "whose": "everyone", "actions": []map[string]any{{"do": "text", "text": "Thanks for writing."}}, "is_active": true})
	c.get(ana, "POST", "/api/templates", map[string]any{"name": "Hello", "object": "contact", "subject": "Hello {{Contact.FirstName}}", "body": "Shall we talk?"})
	if status, said, _ := c.ask(ana, "PATCH", "/api/setup/access/objects/campaign", map[string]any{"default_access": "private"}); status >= 300 {
		t.Fatal(said)
	}
	hook := c.get(ana, "POST", "/api/setup/webhooks", map[string]any{"name": "Billing", "url": "https://93.184.215.14/hook"})
	w := c.upload(ana, "GET", "/api/setup/export", nil)
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("the export: %d %s", w.Code, w.Body)
	}
	exported := w.Body.Bytes()
	if secret, _ := hook["secret"].(string); secret == "" || bytes.Contains(exported, []byte(secret)) || bytes.Contains(exported, []byte("93.184.215.14")) {
		t.Error("the export carries an address a flow calls, or its secret")
	}
	if sheets := c.upload(ana, "GET", "/api/setup/export?as=csv", nil); sheets.Code != 200 || !bytes.Contains(sheets.Body.Bytes(), []byte("account.csv")) {
		t.Errorf("the CSV export: %d", sheets.Code)
	}

	fresh := start(t)
	fresh.roster(ana)
	plan := fresh.move(ana, "crm.zip", exported, 300<<10)
	if plan["problems"] != float64(0) {
		t.Fatalf("a fresh CRM's mapping of an export has problems: %s", must(json.Marshal(plan["mapping"])))
	}
	run := fresh.load(ana, plan, false, false)
	if run["state"] != "done" {
		var job string
		fresh.DB.QueryRow(`SELECT kind || ': ' || error FROM job WHERE error <> ''`).Scan(&job)
		t.Fatalf("the fresh load: %v; %s", run, job)
	}
	report := fresh.get(ana, "GET", fmt.Sprintf("/api/setup/imports/%.0f/report", run["id"]), nil)
	if !strings.HasPrefix(run["line"].(string), "All ") || report["differ"] != float64(0) {
		t.Errorf("an export loaded fresh: %v; refused %v\n%s", run["line"], report["refused"], differs(report))
	}
	for _, s := range report["sums"].([]any) {
		if sc := s.(map[string]any); sc["there"] != sc["here"] {
			t.Errorf("a total differs: %v", sc)
		}
	}
	if sites := fresh.get(ana, "GET", "/api/records/site__c?totals=budget__c", nil); sites["count"] != float64(6) {
		t.Errorf("the custom object came across as %v", sites)
	}
	// Each part of setup is here as it was there: the same rows, by what they say.
	for table, says := range map[string]string{"flow": "name", "flow_version": "criteria", "_validation_rule": "name || message", "score_rule": "name || points",
		"_list_view WHERE is_standard = 0": "name || (SELECT group_concat(f.name) FROM json_each(columns) j JOIN _field f ON f.id = j.value) || (SELECT group_concat(f.name || (j.value->>'op') || (j.value->>'value')) FROM json_each(filters) j JOIN _field f ON f.id = j.value->>'field')", "report": "name || definition", "dashboard": "name", "dashboard_tile": "title", "share WHERE kind <> 'view'": "kind || audience", "sla_policy": "name || first_reply_minutes || is_all_day || coalesce((SELECT name FROM business_hours WHERE id = business_hours_id), '')",
		"business_hours WHERE is_booking = 0": "name || time_zone || (SELECT group_concat(weekday || ':' || from_minute || '-' || to_minute) FROM business_hours_interval WHERE business_hours_id = business_hours.id) || (business_hours.id IS (SELECT business_hours_id FROM company))", "holiday": "name || start_date || (SELECT count(*) FROM holiday_hours WHERE holiday_id = holiday.id)", "team_hours": "(SELECT name FROM _group WHERE id = team_id) || (SELECT name FROM business_hours WHERE id = business_hours_id)",
		"macro": "name || actions", "email_template": "name || subject", "object_access": "role || can_view_all || can_modify_all", "folder": "name"} {
		query := fmt.Sprintf(`SELECT coalesce(group_concat(x, '|'), '') FROM (SELECT %s AS x FROM %s ORDER BY 1)`, says, table)
		if !strings.Contains(table, "WHERE") {
			query = fmt.Sprintf(`SELECT coalesce(group_concat(x, '|'), '') FROM (SELECT %s AS x FROM %s ORDER BY 1)`, says, table)
		}
		var there, here string
		c.DB.QueryRow(query).Scan(&there)
		fresh.DB.QueryRow(query).Scan(&here)
		if there != here {
			t.Errorf("%s: there %q, here %q", table, there, here)
		}
	}
	for _, table := range []string{"field_history", "setup_audit"} {
		var there, here int
		c.DB.QueryRow(`SELECT count(*) FROM ` + table).Scan(&there)
		fresh.DB.QueryRow(`SELECT count(*) FROM ` + table + ` WHERE id <= (SELECT max(id) FROM ` + table + `)`).Scan(&here)
		if here < there {
			t.Errorf("%s: %d rows there, %d here", table, there, here)
		}
	}
	var approver int
	fresh.DB.QueryRow(`SELECT count(*) FROM flow_version v JOIN flow f ON f.id = v.flow_id, json_each(v.steps) s WHERE f.name = 'Discounts' AND s.value->>'user' = ?`, fresh.number(ana)).Scan(&approver)
	if approver != 1 {
		t.Error("the flow's step that asks Ana doesn't ask her here")
	}
}

// differs says which sampled values are not the same on both sides.
func differs(report map[string]any) string {
	var out []string
	samples, _ := report["samples"].([]any)
	for _, s := range samples {
		for _, p := range s.(map[string]any)["fields"].([]any) {
			if pm := p.(map[string]any); pm["is_same"] != true {
				out = append(out, fmt.Sprintf("%v %v.%v: %#v / %#v", s.(map[string]any)["source_id"], s.(map[string]any)["object"], pm["field"], pm["there"], pm["here"]))
			}
		}
	}
	sums, _ := report["sums"].([]any)
	pipeline, _ := report["pipeline"].([]any)
	for _, x := range append(sums, pipeline...) {
		if m := x.(map[string]any); m["there"] != m["here"] {
			out = append(out, fmt.Sprint(m))
		}
	}
	return strings.Join(out, "\n")
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// generated is a bundle of n records, as another CRM would export them: accounts with twenty
// fields of their own, contacts, leads and opportunities with five each, two objects of the
// company's own pointing at accounts, and calls on the contacts; owners among twenty people.
func generated(t testing.TB, n int, seed int64) []byte {
	var buf bytes.Buffer
	if err := generate(&buf, n, seed); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func generate(out io.Writer, n int, seed int64) error {
	rng := rand.New(rand.NewSource(seed))
	z := zip.NewWriter(out)
	share := []struct {
		name   string
		of     float64
		fields []map[string]any
	}{
		{"Account", 0.10, nil}, {"Contact", 0.30, nil}, {"Lead", 0.20, nil}, {"Opportunity", 0.20, nil}, {"Project__c", 0.10, nil}, {"Visit__c", 0.05, nil}, {"Task", 0.05, nil},
	}
	types := []string{"text", "number", "currency", "date", "picklist", "checkbox", "text", "email", "percent", "long_text"}
	custom := func(name string, i int) map[string]any {
		f := map[string]any{"name": fmt.Sprintf("%s_%d__c", name, i), "label": fmt.Sprintf("%s %d", name, i), "type": types[i%len(types)], "is_custom": true}
		if f["type"] == "picklist" {
			f["values"] = []string{"Alpha", "Beta", "Gamma", "Delta"}
		}
		return f
	}
	share[0].fields = []map[string]any{{"name": "Name", "type": "text"}, {"name": "Industry", "type": "picklist", "values": []string{"Agriculture", "Construction", "Retail"}}, {"name": "AnnualRevenue", "type": "currency"}}
	for i := range 20 {
		share[0].fields = append(share[0].fields, custom("Extra", i))
	}
	share[1].fields = []map[string]any{{"name": "FirstName", "type": "text"}, {"name": "LastName", "type": "text"}, {"name": "Email", "type": "email"}, {"name": "AccountId", "type": "lookup", "lookup": "Account"}}
	share[2].fields = []map[string]any{{"name": "FirstName", "type": "text"}, {"name": "LastName", "type": "text"}, {"name": "Email", "type": "email"}, {"name": "Company", "type": "text"}}
	share[3].fields = []map[string]any{{"name": "Name", "type": "text"}, {"name": "Amount", "type": "currency"}, {"name": "CloseDate", "type": "date"},
		{"name": "StageName", "type": "stage"}, {"name": "AccountId", "type": "lookup", "lookup": "Account"}, {"name": "ClosedReason", "type": "picklist", "values": []string{"Went elsewhere", "No budget"}}}
	for i := range 5 {
		share[1].fields = append(share[1].fields, custom("Contact Extra", i))
		share[3].fields = append(share[3].fields, custom("Deal Extra", i))
	}
	for i := range 5 {
		share[2].fields = append(share[2].fields, custom("Lead Extra", i))
	}
	share[4].fields = []map[string]any{{"name": "Name", "type": "text"}, {"name": "Budget__c", "label": "Budget", "type": "currency", "is_custom": true},
		{"name": "Account__c", "label": "Account", "type": "lookup", "lookup": "Account", "is_custom": true}}
	share[5].fields = []map[string]any{{"name": "Name", "type": "text"}, {"name": "Visited__c", "label": "Visited", "type": "date", "is_custom": true},
		{"name": "Account__c", "label": "Account", "type": "lookup", "lookup": "Account", "is_custom": true}}
	share[6].fields = []map[string]any{{"name": "Subject", "type": "text"}, {"name": "Type", "type": "picklist"}, {"name": "Description", "type": "long_text"},
		{"name": "ActivityDate", "type": "datetime"}, {"name": "WhoId", "type": "lookup", "lookup": "*"}}
	counts := make([]int, len(share))
	left := n
	for i := range share {
		counts[i] = int(float64(n) * share[i].of)
		left -= counts[i]
	}
	counts[1] += left
	var objects []map[string]any
	stages := []string{"Prospecting", "Qualification", "Proposal/Price Quote", "Negotiation/Review", "Closed Won", "Closed Lost"}
	words := strings.Fields("granite river north south mill quarry farm supply works field stone harbor ridge valley cedar maple")
	word := func() string { return words[rng.Intn(len(words))] }
	for k, s := range share {
		o := map[string]any{"name": s.name, "count": counts[k], "fields": s.fields}
		if strings.HasSuffix(s.name, "__c") {
			o["is_custom"], o["label"] = true, strings.TrimSuffix(s.name, "__c")
		}
		if s.name == "Task" {
			o["becomes"] = "activity"
		}
		objects = append(objects, o)
		w, err := z.Create("objects/" + s.name + ".ndjson")
		if err != nil {
			return err
		}
		enc := json.NewEncoder(w)
		for i := range counts[k] {
			fields, refs := map[string]any{}, map[string]string{}
			for _, f := range s.fields {
				name := f["name"].(string)
				switch f["type"] {
				case "lookup":
					switch {
					case f["lookup"] == "*":
						refs[name] = fmt.Sprintf("Contact:%d", rng.Intn(max(counts[1], 1)))
					case counts[0] > 0:
						refs[name] = fmt.Sprint(rng.Intn(counts[0]))
					}
				case "text":
					fields[name] = cases(word()) + " " + cases(word()) + " " + strconv.Itoa(i)
				case "long_text":
					fields[name] = strings.Repeat(word()+" ", 12)
				case "number", "percent":
					fields[name] = json.Number(strconv.Itoa(rng.Intn(1000)))
				case "currency":
					fields[name] = json.Number(fmt.Sprintf("%d.%02d", rng.Intn(500000), rng.Intn(100)))
				case "date":
					fields[name] = time.Date(2020+rng.Intn(7), time.Month(1+rng.Intn(12)), 1+rng.Intn(28), 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
				case "datetime":
					fields[name] = time.Date(2025, time.Month(1+rng.Intn(12)), 1+rng.Intn(28), rng.Intn(24), 0, 0, 0, time.UTC).Format(time.RFC3339)
				case "checkbox":
					fields[name] = rng.Intn(2) == 0
				case "email":
					fields[name] = fmt.Sprintf("%s.%d.%d@%s.example", word(), k, i, word())
				case "picklist":
					if v, ok := f["values"].([]string); ok {
						fields[name] = v[rng.Intn(len(v))]
					} else {
						fields[name] = []string{"Call", "Email", "Meeting"}[rng.Intn(3)]
					}
				case "stage":
					fields[name] = stages[rng.Intn(len(stages))]
				}
			}
			if s.name == "Opportunity" && fields["StageName"] != "Closed Lost" {
				delete(fields, "ClosedReason")
			}
			line := map[string]any{"id": strconv.Itoa(i), "fields": fields, "owner": fmt.Sprint("u", rng.Intn(20)),
				"created_at": time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(rng.Intn(1000*24)) * time.Hour).Format(time.RFC3339)}
			if len(refs) > 0 {
				line["refs"] = refs
			}
			if err := enc.Encode(line); err != nil {
				return err
			}
		}
	}
	var users []map[string]any
	for i := range 20 {
		users = append(users, map[string]any{"id": fmt.Sprint("u", i), "name": fmt.Sprint("Rep ", i), "email": fmt.Sprintf("rep%d@northwind.example", i)})
	}
	stagesOut := []map[string]any{}
	for _, s := range stages {
		stagesOut = append(stagesOut, map[string]any{"name": s, "category": map[bool]string{true: "won", false: map[bool]string{true: "lost", false: "open"}[s == "Closed Lost"]}[s == "Closed Won"]})
	}
	w, err := z.Create("manifest.json")
	if err != nil {
		return err
	}
	if err := json.NewEncoder(w).Encode(map[string]any{"version": 1, "source": "generated:test", "name": "A generated CRM", "users": users, "objects": objects,
		"pipelines": []map[string]any{{"object": "Opportunity", "field": "StageName", "name": "Sales", "stages": stagesOut}}}); err != nil {
		return err
	}
	return z.Close()
}

func cases(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

// A generated bundle of 200,000 records, as the ticket of record asks of a load: no tick over
// four minutes, the memory a Basic app has, and the disk it takes measured. It takes minutes,
// so it runs only with CRM_IMPORT_BIG set to how many records (200000).
func TestALargeMove(t *testing.T) {
	n, _ := strconv.Atoi(os.Getenv("CRM_IMPORT_BIG"))
	if n == 0 {
		t.Skip("set CRM_IMPORT_BIG=200000 to load a generated bundle of that many records")
	}
	debug.SetMemoryLimit(512 << 20)
	c := start(t)
	c.roster(ana)
	if os.Getenv("CRM_SAME_OFF") != "" {
		// The same load without the duplicate rules: what they cost.
		for _, r := range c.get(ana, "GET", "/api/same/rules", nil)["rules"].([]any) {
			r := r.(map[string]any)
			c.get(ana, "PUT", fmt.Sprintf("/api/same/rules/%.0f", r["id"]), map[string]any{"name": r["name"], "parts": r["parts"], "action": r["action"], "is_active": false})
		}
	}
	path := filepath.Join(t.TempDir(), "big.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := generate(f, n, 1); err != nil {
		t.Fatal(err)
	}
	f.Close()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	size := func(names ...string) (total int64) {
		for _, name := range names {
			matches, _ := filepath.Glob(filepath.Join(c.data, name))
			for _, m := range matches {
				if info, err := os.Stat(m); err == nil {
					total += info.Size()
				}
			}
		}
		return total
	}
	db := func() int64 {
		var pages, free, page int64
		c.DB.QueryRow(`SELECT (SELECT page_count FROM pragma_page_count()), (SELECT freelist_count FROM pragma_freelist_count()), (SELECT page_size FROM pragma_page_size())`).Scan(&pages, &free, &page)
		return (pages - free) * page
	}
	before := db()
	t0 := time.Now()
	run := c.get(ana, "POST", "/api/setup/imports", map[string]any{"file_name": "big.zip", "total_bytes": len(raw)})
	id := run["id"].(float64)
	for at := 0; at < len(raw); at += base.ImportPieceMost {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("PUT", fmt.Sprintf("/api/setup/imports/%.0f/upload?offset=%d", id, at), bytes.NewReader(raw[at:min(at+base.ImportPieceMost, len(raw))]))
		c.sign(r, ana)
		c.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("a piece: %d %s", w.Code, w.Body)
		}
	}
	raw = nil
	upload := time.Since(t0)
	var peak uint64
	var slowest time.Duration
	tick := func() (time.Duration, bool) {
		start := time.Now()
		for time.Since(start) < 4*time.Minute {
			s := time.Now()
			more, err := c.e.Work(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			slowest = max(slowest, time.Since(s))
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			peak = max(peak, m.Sys-m.HeapReleased)
			if !more {
				return time.Since(start), false
			}
		}
		return time.Since(start), true
	}
	staged, _ := tick()
	stagingBytes := size("files/import/*.db", "files/import/*.db-wal")
	plan := c.get(ana, "GET", fmt.Sprintf("/api/setup/imports/%.0f", id), nil)
	if plan["problems"] != float64(0) {
		t.Fatalf("the generated bundle's mapping has problems: %v", plan["mapping"])
	}
	c.ask(ana, "PUT", fmt.Sprintf("/api/setup/imports/%.0f/mapping", id), plan["mapping"])
	estimate := int64(plan["need_bytes"].(float64))
	c.get(ana, "POST", fmt.Sprintf("/api/setup/imports/%.0f/load", id), map[string]any{})
	t1 := time.Now()
	var ticks []time.Duration
	for more := true; more; {
		var d time.Duration
		d, more = tick()
		ticks = append(ticks, d)
	}
	load := time.Since(t1)
	after := db()
	r := c.get(ana, "GET", fmt.Sprintf("/api/setup/imports/%.0f", id), nil)["run"].(map[string]any)
	longest := time.Duration(0)
	for _, d := range ticks {
		longest = max(longest, d)
	}
	per := func(x float64) float64 { return x * 10000 / float64(n) }
	t.Logf("%d records: %v", n, r["line"])
	t.Logf("upload %s; staging %s; load %s in %d ticks, the longest %s; the slowest slice %s; peak memory %d MB",
		upload.Round(time.Millisecond), staged.Round(time.Millisecond), load.Round(time.Second), len(ticks), longest.Round(time.Second), slowest.Round(time.Millisecond), peak>>20)
	t.Logf("per 10,000 records: %.1fs to load; %.1f MB of records and search; %.1f MB of staging; %.1f MB of upload",
		per(load.Seconds()), per(float64(after-before))/(1<<20), per(float64(stagingBytes))/(1<<20), per(float64(len(raw)+int(size("files/import/*.upload"))))/(1<<20))
	t.Logf("the estimate said %d MB; it took %d MB of records and search, %d MB of staging, %d MB of upload", estimate>>20, (after-before)>>20, stagingBytes>>20, size("files/import/*.upload")>>20)
	if longest > 4*time.Minute+time.Minute || r["state"] != "done" {
		t.Errorf("a tick took %s, or it did not finish: %v", longest, r)
	}
}
