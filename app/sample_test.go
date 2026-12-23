package app

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// Sample data: in with one press, into a CRM with nothing in it, as the move of a bundle the
// CRM writes for the day; Home and both ready-made dashboards filled with work dated around
// today; every record marked; a move refused while it is in; out with one press, taking what
// was changed in it and leaving what a person made beside it.
func TestSampleData(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	count := func(query string, args ...any) (n int) {
		t.Helper()
		if err := c.DB.QueryRow(query, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return
	}
	if status, said, _ := c.ask(ben, "POST", "/api/setup/sample", nil); status != 403 {
		t.Errorf("sample data, by a Sales rep: %d %s", status, said)
	}
	run := c.get(ana, "POST", "/api/setup/sample", nil)
	if run["state"] != "done" || run["kind"] != "sample" || !strings.HasPrefix(fmt.Sprint(run["line"]), "All ") || run["undo_until"] != nil {
		var job string
		c.DB.QueryRow(`SELECT kind || ': ' || error FROM job WHERE error <> ''`).Scan(&job)
		report := c.get(ana, "GET", fmt.Sprintf("/api/setup/imports/%.0f/report", run["id"]), nil)
		t.Fatalf("the sample: %v; %s\nrefused %v\n%s", run, job, report["refused"], differs(report))
	}
	if c.get(ana, "GET", "/api/catalog", nil)["sample"] != run["id"] {
		t.Error("the catalog doesn't say sample data is in")
	}
	for object, want := range map[string]int{"account": 10, "contact": 13, "lead": 6, "opportunity": 24, "case": 12, "task": 7, "event": 3} {
		if got := c.get(ana, "GET", "/api/records/"+object+"?totals=id", nil)["count"]; got != float64(want) {
			t.Errorf("%s: %v of %d", object, got, want)
		}
	}
	marked := count(`SELECT count(*) FROM record_tag rt JOIN tag g ON g.id = rt.tag_id WHERE g.name = 'Sample'`)
	if all := count(`SELECT count(*) FROM external_ref WHERE import_run_id = ?`, run["id"]); marked != all || all != 75 {
		t.Errorf("%d records are marked Sample, of %d", marked, all)
	}
	if mine := count(`SELECT count(*) FROM record WHERE id IN (SELECT record_id FROM external_ref WHERE import_run_id = ?) AND owner_id = ?`, run["id"], userID(c, ana)); mine != 75 {
		t.Errorf("%d of the sample's records are Ana's", mine)
	}

	// The board shows each of its marks: an open deal gone quiet (its close date still ahead, which
	// would be said instead), and one with no next step.
	var quiet, bare []string
	for _, r := range c.get(ana, "GET", "/api/records/opportunity?scope=all&fields=name,next_step,last_activity_at,close_date,is_closed&limit=50", nil)["records"].([]any) {
		d := r.(map[string]any)
		if d["is_closed"] == true {
			continue
		}
		if at, err := time.Parse(time.RFC3339, fmt.Sprint(d["last_activity_at"])); err == nil && time.Since(at) > 14*24*time.Hour && fmt.Sprint(d["close_date"]) > time.Now().Format(time.DateOnly) {
			quiet = append(quiet, d["name"].(string))
		}
		if d["next_step"] == nil {
			bare = append(bare, d["name"].(string))
		}
	}
	if fmt.Sprint(quiet) != "[Iced seafood display case]" || fmt.Sprint(bare) != "[Cafeteria salad bar]" {
		t.Errorf("open deals gone quiet: %v; with no next step: %v", quiet, bare)
	}

	ids := map[string]float64{}
	for _, r := range c.get(ana, "GET", "/api/reports", nil)["reports"].([]any) {
		ids[r.(map[string]any)["template"].(string)] = r.(map[string]any)["id"].(float64)
	}
	for _, template := range []string{"pipeline_by_stage", "forecast_by_month", "won_by_week", "won_by_person", "leads_by_source", "won_lost_by_reason", "time_in_stage",
		"cases_by_status", "open_cases", "time_to_reply", "ratings", "backlog_age", "cases_by_week", "activities_by_person"} {
		got := figures(c.get(ana, "GET", fmt.Sprint("/api/reports/run?id=", ids[template]), nil))
		// Each draws something: a figure to every value, a reply and a solve time to each case
		// that had them, worked out from the conversation and the day it was solved there.
		if !strings.Contains(got, "all: ") || strings.Contains(got, "all: 0 ") || strings.Contains(strings.SplitAfter(got, "all: ")[1], "<nil>") {
			t.Errorf("%s draws nothing:\n%s", template, got)
		}
	}
	if n := count(`SELECT count(*) FROM support_case WHERE first_reply_minutes BETWEEN 1 AND 180`); n != 8 {
		t.Errorf("%d of the sample's answered cases took a believable time to answer", n)
	}

	// A move waits until it is out.
	if status, said, _ := c.ask(ana, "POST", "/api/setup/imports", map[string]any{"file_name": "accounts.csv", "total_bytes": 10}); status != 409 ||
		said != "Sample data is in: remove it first, so what you move in is never mixed with it." {
		t.Errorf("a move while sample data is in: %d %s", status, said)
	}
	if status, _, _ := c.ask(ana, "POST", "/api/setup/sample", nil); status != 409 {
		t.Errorf("sample data twice: %d", status)
	}

	// Ana tries it: moves a sample deal on, logs a call on it, and makes an account of her own
	// with a task about a sample deal.
	var deal float64
	c.DB.QueryRow(`SELECT x.record_id FROM external_ref x JOIN record r ON r.id = x.record_id JOIN _object o ON o.id = r.object_id WHERE o.name = 'opportunity' AND r.name = 'Blast chiller'`).Scan(&deal)
	c.get(ana, "PATCH", fmt.Sprint("/api/records/opportunity/", deal), map[string]any{"values": map[string]any{"next_step": "Deliver on Friday"}})
	c.get(ana, "POST", fmt.Sprint("/api/records/opportunity/", deal, "/activities"), map[string]any{"kind": "call", "subject": "Booked the delivery", "occurred_at": time.Now().Format(time.RFC3339)})
	own := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Granite Works"}})
	task := c.get(ana, "POST", "/api/records/task", map[string]any{"values": map[string]any{"subject": "Ask Granite Works about a chiller", "what_id": deal}})

	out := c.get(ana, "DELETE", "/api/setup/sample", nil)
	if out["state"] != "undone" || out["undo"].(map[string]any)["removed"] != float64(75) || out["undo"].(map[string]any)["kept"] != float64(0) {
		t.Errorf("the sample, removed: %v", out)
	}
	if c.get(ana, "GET", "/api/catalog", nil)["sample"] != float64(0) {
		t.Error("the catalog says sample data is still in")
	}
	if n := count(`SELECT count(*) FROM record r JOIN _object o ON o.id = r.object_id WHERE o.name IN ('account', 'contact', 'lead', 'opportunity', 'case', 'task', 'event')`); n != 2 {
		t.Errorf("%d records are left, where Ana's own two should be", n)
	}
	if got := c.get(ana, "GET", fmt.Sprint("/api/records/task/", task["id"]), nil); got["what_id"] != nil {
		t.Errorf("Ana's task still points at the sample's deal: %v", got["what_id"])
	}
	c.get(ana, "GET", fmt.Sprint("/api/records/account/", own["id"]), nil)
	if n := count(`SELECT count(*) FROM conversation`) + count(`SELECT count(*) FROM item`) + count(`SELECT count(*) FROM tag`); n != 0 {
		t.Errorf("%d conversations, items and tags are left of the sample", n)
	}
	if status, said, _ := c.ask(ana, "POST", "/api/setup/sample", nil); status != 409 || !strings.Contains(said, "nothing in it yet") {
		t.Errorf("sample data into a CRM with records: %d %s", status, said)
	}
	if status, said, _ := c.ask(ana, "POST", "/api/setup/imports", map[string]any{"file_name": "accounts.csv", "total_bytes": 10}); status != 200 {
		t.Errorf("a move once the sample is out: %d %s", status, said)
	}
}
