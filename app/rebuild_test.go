package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// What a move left behind, rebuilt by an agent with the CRM's tools: a template, a sequence, a
// flow, a form, a report and a dashboard, each made switched off where it can be, noted against
// the move so To rebuild shows it and a rebuild done again finds it, and removed in one go,
// except what was switched on since.
func TestTheRebuildTools(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	run := c.get(ana, "POST", "/api/setup/sample", nil)["id"]
	told := func(tool string, arguments map[string]any) map[string]any {
		t.Helper()
		said, failed := c.call(ana, tool, arguments)
		var out map[string]any
		if failed || json.Unmarshal([]byte(said), &out) != nil {
			t.Fatalf("%s: %s", tool, said)
		}
		return out
	}
	keep := func(kind, name, source, made string) map[string]any {
		t.Helper()
		return told("keep_rebuilt", map[string]any{"id": run, "kind": kind, "name": name, "source_id": source, "made": made, "does": "In HubSpot."})
	}
	made := func(kind string, out map[string]any) string { return fmt.Sprintf("%s:%.0f", kind, out["id"]) }

	template := told("make_template", map[string]any{"name": "Hello", "folder": "From HubSpot", "object": "lead", "subject": "Hello {{Lead.FirstName}}", "body": "Glad you wrote."})
	told("change_template", map[string]any{"id": template["id"], "name": "Hello", "folder": "From HubSpot", "object": "lead", "subject": "Hi {{Lead.FirstName}}", "body": "Glad you wrote."})
	steps := []map[string]any{{"kind": "mail", "wait_days": 0, "email_template_id": template["id"]}, {"kind": "task", "wait_days": 2, "task_subject": "Call them"}}
	sequence := told("make_sequence", map[string]any{"name": "New leads", "steps": steps, "is_active": false})
	if !strings.HasSuffix(fmt.Sprint(sequence["url"]), fmt.Sprintf("/sequences?id=%.0f", sequence["id"])) {
		t.Errorf("a sequence made says where to see it: %v", sequence["url"])
	}
	told("change_sequence", map[string]any{"id": sequence["id"], "name": "New web leads", "steps": steps, "is_active": false})
	var sequences []struct {
		Name   string
		Active bool `json:"is_active"`
		Steps  []any
	}
	said, _ := c.call(ana, "list_sequences", nil)
	if json.Unmarshal([]byte(said), &sequences); len(sequences) != 1 || sequences[0].Name != "New web leads" || sequences[0].Active || len(sequences[0].Steps) != 2 {
		t.Errorf("a rebuilt sequence is off, with its steps: %s", said)
	}
	flow := told("save_flow", map[string]any{"name": "Welcome", "object": "lead", "trigger": "made", "steps": []map[string]any{{"do": "tell", "owner": true, "message": "A new lead"}}})
	form := told("make_form", map[string]any{"name": "Contact us", "object": "lead", "is_active": false,
		"fields": []map[string]any{{"field": "last_name", "required": true}, {"field": "company", "required": true}, {"field": "email"}}})
	report := told("save_report", map[string]any{"name": "Leads by source", "folder": "From HubSpot", "definition": map[string]any{"object": "lead", "rows": []map[string]any{{"field": "source"}}}})
	board := told("make_dashboard", map[string]any{"name": "Marketing", "folder": "From HubSpot", "tiles": []map[string]any{{"report_id": report["id"], "width": 2}}})
	if tiles := board["tiles"].([]any); len(tiles) != 1 || !strings.HasSuffix(fmt.Sprint(board["url"]), fmt.Sprintf("/dashboards/%.0f", board["id"])) {
		t.Errorf("a dashboard made with its tile: %v", board)
	}

	at := fmt.Sprintf("%s/setup/import/%.0f/rebuild", crmAt, run)
	if kept := keep("flow", "Welcome", "101", made("flow", flow)); kept["url"] != at || kept["place"] != float64(0) {
		t.Errorf("a thing noted as rebuilt says where to see it: %v", kept)
	}
	for _, x := range [][3]string{{"sequence", "New web leads", made("sequence", sequence)}, {"template", "Hello", made("template", template)}, {"form", "Contact us", made("form", form)},
		{"report", "Leads by source", made("report", report)}, {"dashboard", "Marketing", made("dashboard", board)}, {"report", "Funnel", "none"}} {
		keep(x[0], x[1], "", x[2])
	}
	// Done again, a rebuild finds what it made: the same place, the newer note.
	if again := told("keep_rebuilt", map[string]any{"id": run, "kind": "flow", "name": "Welcome, renamed there", "source_id": "101", "made": made("flow", flow), "note": "Its branch is a second flow."}); again["place"] != float64(0) {
		t.Errorf("a thing noted twice is one: %v", again)
	}
	plan := told("import_status", map[string]any{"id": run})
	listed := plan["not_moved"].([]any)
	if len(listed) != 7 || listed[0].(map[string]any)["note"] != "Its branch is a second flow." || listed[0].(map[string]any)["id"] != "101" {
		t.Errorf("what was rebuilt, as To rebuild lists it: %v", listed)
	}
	if drafted := plan["drafted"].(map[string]any); drafted["0"] != made("flow", flow) || drafted["6"] != "none:by_hand" {
		t.Errorf("what each became: %v", drafted)
	}
	// Only what the rebuild made is noted: a ready-made flow was there before the move.
	var ready float64
	c.DB.QueryRow(`SELECT id FROM flow WHERE template IS NOT NULL LIMIT 1`).Scan(&ready)
	if said, failed := c.call(ana, "keep_rebuilt", map[string]any{"id": run, "kind": "flow", "name": "Old", "made": fmt.Sprintf("flow:%.0f", ready)}); !failed || !strings.Contains(said, "since the move began") {
		t.Errorf("a flow made before the move, noted as rebuilt: %s", said)
	}
	if said, failed := c.call(ben, "keep_rebuilt", map[string]any{"id": run, "kind": "flow", "name": "Welcome", "made": made("flow", flow)}); !failed {
		t.Errorf("a Sales rep noted a rebuild: %s", said)
	}
	if said, failed := c.call(ana, "read_old_system", map[string]any{"id": run, "path": "/automation/v4/flows"}); !failed || !strings.Contains(said, "came from a file") {
		t.Errorf("reading the system a file came from: %s", said)
	}

	// Undo removes all of it but the flow switched on since, which stays noted.
	c.get(ana, "POST", fmt.Sprintf("/api/setup/flows/%.0f/switch", flow["id"]), map[string]any{"on": true})
	undone := told("undo_rebuild", map[string]any{"id": run})
	if undone["removed"] != float64(5) || fmt.Sprint(undone["kept"]) != fmt.Sprintf("[map[made:flow:%.0f name:Welcome why:on]]", flow["id"]) || undone["url"] != at {
		t.Errorf("undone: %v", undone)
	}
	for table, id := range map[string]any{"sequence": sequence["id"], "email_template": template["id"], "form": form["id"], "report": report["id"], "dashboard": board["id"], "flow": flow["id"]} {
		var n int
		c.DB.QueryRow(`SELECT count(*) FROM `+table+` WHERE id = ?`, id).Scan(&n)
		if n != map[bool]int{true: 1, false: 0}[table == "flow"] {
			t.Errorf("after undo, %s %v: %d", table, id, n)
		}
	}
	if drafted := told("import_status", map[string]any{"id": run})["drafted"].(map[string]any); len(drafted) != 1 || drafted["0"] != made("flow", flow) {
		t.Errorf("after undo, what is still noted: %v", drafted)
	}
}
