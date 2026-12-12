package app

import (
	"fmt"
	"testing"
)

// The forecast equals a sum done by hand on seeded deals: by person and by team, by month and
// by quarter, each category apart; quotas and a manager's call beside them; and each person
// sees only what they may.
func TestTheForecastIsASumByHand(t *testing.T) {
	c := start(t)
	c.roster(ana, ben, rep, dee)
	deal := func(who signed, name, stage, close string, amount int, more ...any) {
		t.Helper()
		values := map[string]any{"name": name, "stage_id": stage, "close_date": close, "amount": amount}
		for i := 0; i < len(more); i += 2 {
			values[more[i].(string)] = more[i+1]
		}
		c.get(who, "POST", "/api/records/opportunity", map[string]any{"values": values})
	}
	deal(ben, "B1", "Prospecting", "2027-01-15", 1000)
	deal(ben, "B2", "Proposal/Price Quote", "2027-02-10", 20000)
	deal(ben, "B3", "Negotiation/Review", "2027-03-31", 300000, "probability", 60)
	deal(ben, "B4", "Closed Won", "2027-01-20", 4000000)
	deal(ben, "B5", "Negotiation/Review", "2027-04-01", 50000000)
	deal(ben, "B6", "Closed Lost", "2027-02-01", 600, "closed_reason", "Price")
	deal(rep, "R1", "Negotiation/Review", "2027-02-14", 7000, "forecast_category", "best_case")
	deal(rep, "R2", "Closed Won", "2027-03-01", 80000)
	deal(rep, "R3", "Proposal/Price Quote", "2026-12-31", 900000)

	var benID, repID, team float64
	c.DB.QueryRow(`SELECT id FROM _user WHERE llocal_id = ?`, ben.ID).Scan(&benID)
	c.DB.QueryRow(`SELECT id FROM _user WHERE llocal_id = ?`, rep.ID).Scan(&repID)
	c.DB.QueryRow(`SELECT id FROM _group WHERE name = 'Sales'`).Scan(&team)
	figures := func(f any) string {
		t.Helper()
		m := f.(map[string]any)
		out := ""
		for _, k := range categories {
			x := m[k].(map[string]any)
			out += fmt.Sprintf("%s %v/%v ", k, x["count"], x["amount"])
		}
		return out
	}
	quarter := c.get(ben, "GET", "/api/forecast?start=2027-02-15&months=3", nil)
	if got, want := figures(quarter["figures"]), "closed 1/4e+06 commit 1/300000 best_case 1/20000 pipeline 1/1000 omitted 1/600 "; got != want || quarter["start"] != "2027-01-01" {
		t.Errorf("Ben's quarter: %s, want %s", got, want)
	}
	if deals := quarter["deals"].([]any); len(deals) != 2 || deals[0].(map[string]any)["name"] != "B2" || deals[1].(map[string]any)["name"] != "B3" {
		t.Errorf("the deals behind it: %v", deals)
	}
	month := c.get(ben, "GET", "/api/forecast?start=2027-01-01&months=1", nil)
	if got, want := figures(month["figures"]), "closed 1/4e+06 commit 0/0 best_case 0/0 pipeline 1/1000 omitted 0/0 "; got != want {
		t.Errorf("Ben's January: %s, want %s", got, want)
	}

	// Quotas: an Admin's to set, or a Manager's for the people in their teams.
	for month, amount := range map[string]int{"2027-01-01": 1000000, "2027-02-01": 1000000, "2027-03-15": 2000000} {
		if status, said, _ := c.ask(ana, "PUT", "/api/forecast/quotas", map[string]any{"user_id": benID, "month_date": month, "amount": amount}); status != 204 {
			t.Fatalf("a quota: %d %s", status, said)
		}
	}
	if status, _, _ := c.ask(dee, "PUT", "/api/forecast/quotas", map[string]any{"user_id": repID, "month_date": "2027-02-01", "amount": 50000}); status != 204 {
		t.Errorf("a Manager's quota for someone in their team: %d", status)
	}
	if status, _, _ := c.ask(rep, "PUT", "/api/forecast/quotas", map[string]any{"user_id": benID, "month_date": "2027-02-01", "amount": 1}); status != 403 {
		t.Errorf("a rep's quota for another: %d", status)
	}
	if status, _, _ := c.ask(dee, "PUT", "/api/forecast/calls", map[string]any{"user_id": benID, "start_date": "2027-01-01", "months": 3, "amount": 4500000}); status != 204 {
		t.Errorf("a Manager's call: %d", status)
	}
	if status, _, _ := c.ask(rep, "PUT", "/api/forecast/calls", map[string]any{"user_id": benID, "start_date": "2027-01-01", "months": 3, "amount": 1}); status != 403 {
		t.Errorf("a rep's call on another: %d", status)
	}

	// Dee manages the Sales team: each person, with their quota and her call.
	sales := c.get(dee, "GET", fmt.Sprintf("/api/forecast?start=2027-01-01&months=3&team=%.0f", team), nil)
	if got, want := figures(sales["figures"]), "closed 2/4.08e+06 commit 1/300000 best_case 2/27000 pipeline 1/1000 omitted 1/600 "; got != want || sales["quota"] != float64(4050000) {
		t.Errorf("the team's quarter: %s (quota %v), want %s", got, sales["quota"], want)
	}
	people := map[string]map[string]any{}
	for _, p := range sales["people"].([]any) {
		people[p.(map[string]any)["name"].(string)] = p.(map[string]any)
	}
	if b := people["Ben Hale"]; len(people) != 4 || b["quota"] != float64(4000000) || b["call"].(map[string]any)["amount"] != float64(4500000) ||
		b["call"].(map[string]any)["called_by.name"] != "Dee Park" || figures(b["figures"]) != figures(quarter["figures"]) {
		t.Errorf("Ben, as Dee sees him: %v", b)
	}
	// What the team will close is one figure: each person's won and commit, or the call over it.
	if sales["expected"] != float64(4500000+80000) || sales["called"] != true {
		t.Errorf("the team's expected: %v (called %v), want 4580000 with a call in it", sales["expected"], sales["called"])
	}
	if q := people["Ben Hale"]["quotas"].(map[string]any); q["2027-01-01"] != float64(1000000) || q["2027-03-01"] != float64(2000000) || len(q) != 2+1 {
		t.Errorf("Ben's quota month by month: %v", q)
	}
	if bo := people["Bo Rhee"]; figures(bo["figures"]) != "closed 1/80000 commit 0/0 best_case 1/7000 pipeline 0/0 omitted 0/0 " || bo["quota"] != float64(50000) {
		t.Errorf("Bo, as Dee sees him: %v", bo)
	}

	// Each sees only what they may.
	for _, path := range []string{fmt.Sprintf("/api/forecast?team=%.0f", team), fmt.Sprintf("/api/forecast?user=%.0f", benID)} {
		if status, _, _ := c.ask(rep, "GET", path, nil); status != 403 {
			t.Errorf("a rep asks %s: %d", path, status)
		}
	}
	if mine := c.get(rep, "GET", "/api/forecast?start=2027-01-01&months=3", nil); figures(mine["figures"]) != "closed 1/80000 commit 0/0 best_case 1/7000 pipeline 0/0 omitted 0/0 " {
		t.Errorf("Bo's own: %v", mine["figures"])
	}
	if text, failed := c.call(dee, "set_quota", map[string]any{"user_id": repID, "month_date": "2027-03-01", "amount": 70000}); failed {
		t.Errorf("a quota set as a tool: %s", text)
	}
	if bo := c.get(dee, "GET", fmt.Sprintf("/api/forecast?start=2027-01-01&months=3&user=%.0f", repID), nil); bo["quota"] != float64(120000) {
		t.Errorf("Bo's quota after the tool: %v", bo["quota"])
	}
	if text, failed := c.call(ben, "read_forecast", map[string]any{"start": "2027-01-01", "months": 3}); failed || len(text) == 0 {
		t.Errorf("the forecast as a tool: %s", text)
	}
}
