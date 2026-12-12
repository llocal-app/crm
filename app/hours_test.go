package app

import (
	"fmt"
	"strings"
	"testing"
)

// Business hours through the API and the tools: an Admin makes two sets and gives one to a
// team, an agent sees which hours a case counts and changes them on a case they may change,
// and nobody else reads or changes either, through a screen or an agent.
func TestBusinessHoursAreSetAndChosen(t *testing.T) {
	c := start(t)
	c.roster(ana, rep, cy)
	week := []map[string]int{{"weekday": 1, "from_minute": 540, "to_minute": 1020}, {"weekday": 2, "from_minute": 540, "to_minute": 1020}}
	listOf := func(who signed, method, path string, body any) []map[string]any {
		var out []map[string]any
		for _, x := range c.get(who, method, path, body)["list"].([]any) {
			out = append(out, x.(map[string]any))
		}
		return out
	}
	told := func(who signed, tool string, arguments map[string]any) string {
		t.Helper()
		text, failed := c.call(who, tool, arguments)
		if failed {
			t.Fatalf("%s failed: %s", tool, text)
		}
		return text
	}
	told(ana, "save_business_hours", map[string]any{"name": "Weekdays", "time_zone": "America/Denver", "week": week})
	europe := c.get(ana, "POST", "/api/setup/hours", map[string]any{"name": "Europe", "time_zone": "Europe/Berlin", "week": week})["id"].(float64)
	support := float64(c.team("Support"))
	c.ask(ana, "PATCH", fmt.Sprintf("/api/setup/access/teams/%.0f", support), map[string]any{"objects": []string{"case"}})
	told(ana, "set_team_hours", map[string]any{"id": support, "business_hours_id": europe})
	told(ana, "save_holiday", map[string]any{"name": "Unity Day", "start_date": "2027-10-03", "business_hours_ids": []any{europe}})
	c.get(ana, "POST", "/api/setup/sla", map[string]any{"name": "Standard", "first_reply_minutes": 60, "business_hours": true})
	if c.writes(func() { told(ana, "read_business_hours", nil) }) {
		t.Error("reading the business hours wrote to the file")
	}
	if all := told(ana, "read_business_hours", nil); !strings.Contains(all, `"name":"Weekdays","time_zone":"America/Denver"`) || !strings.Contains(all, `"is_default":true`) ||
		!strings.Contains(all, fmt.Sprintf(`"team_ids":[%.0f]`, support)) || strings.Count(all, `"holiday_ids":[`) != 2 {
		t.Errorf("the business hours, read by an agent: %s", all)
	}

	// A case Cy makes counts in Support's hours, and says so; Cy may choose others for it.
	kase := c.get(cy, "POST", "/api/records/case", map[string]any{"values": map[string]any{"subject": "Export fails"}})
	at := fmt.Sprintf("/api/cases/%.0f", kase["id"])
	clocks := listOf(cy, "GET", at+"/clocks", nil)
	if len(clocks) == 0 || clocks[0]["hours"] != "Europe" || clocks[0]["time_zone"] != "Europe/Berlin" || clocks[0]["is_case_hours"] != true {
		t.Errorf("a case of Support's: %v", clocks)
	}
	hours := c.get(cy, "GET", "/api/records/business_hours?fields=name,time_zone", nil)["records"].([]any)
	if len(hours) != 2 {
		t.Errorf("the hours an agent may pick from: %v", hours)
	}
	var weekdays float64
	for _, h := range hours {
		if h.(map[string]any)["name"] == "Weekdays" {
			weekdays = h.(map[string]any)["id"].(float64)
		}
	}
	if picked := listOf(cy, "PUT", at+"/hours", map[string]any{"business_hours_id": weekdays}); picked[0]["hours"] != "Weekdays" {
		t.Errorf("hours chosen on the case: %v", picked)
	}
	if text := told(cy, "set_case_hours", map[string]any{"id": kase["id"]}); !strings.Contains(text, `"hours":"Europe"`) {
		t.Errorf("none chosen, the case takes its team's again: %s", text)
	}

	// Bo, in Sales, may not read the case, nor Setup's hours; nor may Cy change Setup's.
	if status, _, _ := c.ask(rep, "PUT", at+"/hours", map[string]any{"business_hours_id": weekdays}); status != 404 {
		t.Errorf("Bo choosing the hours of a case he can't read: %d", status)
	}
	if text, failed := c.call(rep, "set_case_hours", map[string]any{"id": kase["id"], "business_hours_id": weekdays}); !failed {
		t.Errorf("Bo's agent chose a case's hours: %s", text)
	}
	for _, ask := range []struct{ method, path string }{{"GET", "/api/setup/hours"}, {"POST", "/api/setup/hours"}, {"POST", fmt.Sprintf("/api/setup/hours/%.0f/default", europe)},
		{"DELETE", fmt.Sprintf("/api/setup/hours/%.0f", europe)}, {"PUT", fmt.Sprintf("/api/setup/teams/%.0f/hours", support)}} {
		if status, _, _ := c.ask(cy, ask.method, ask.path, map[string]any{"name": "Mine", "time_zone": "UTC"}); status != 403 {
			t.Errorf("Cy at %s %s: %d", ask.method, ask.path, status)
		}
	}
	if text, failed := c.call(cy, "make_default_hours", map[string]any{"id": europe}); !failed {
		t.Errorf("Cy's agent made hours the default: %s", text)
	}

	// The default stays until another is made the default; then the hours removed leave their cases in it.
	if status, said, _ := c.ask(ana, "DELETE", fmt.Sprintf("/api/setup/hours/%.0f", weekdays), nil); status != 400 || !strings.Contains(said, "default") {
		t.Errorf("removing the default: %d %s", status, said)
	}
	told(ana, "make_default_hours", map[string]any{"id": europe})
	told(ana, "remove_business_hours", map[string]any{"id": weekdays})
	if left := listOf(ana, "GET", "/api/setup/hours", nil); len(left) != 1 || left[0]["name"] != "Europe" || left[0]["is_default"] != true {
		t.Errorf("after the removal: %v", left)
	}
}
