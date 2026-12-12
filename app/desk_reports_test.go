package app

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/llocal-app/crm/engine"
)

// Each support report reads what the desk wrote as it worked: mail in through the stand-in,
// replies, a promise met and others run out across a weekend, solutions and the customer's
// Good and Bad. The company works Monday to Friday, nine to five, UTC; it promises a first
// reply within an hour and a solution within a working day (480 minutes), both in those hours.
// It is read on Tuesday 16 February 2027 at noon.
func TestSupportReportsReadTheDesk(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	var week []map[string]int
	for day := 1; day <= 5; day++ {
		week = append(week, map[string]int{"weekday": day, "from_minute": 9 * 60, "to_minute": 17 * 60})
	}
	c.get(ana, "PUT", "/api/setup/company", map[string]any{"name": "Northwind", "currency": "USD", "time_zone": "UTC", "hours": week})
	c.get(ana, "POST", "/api/setup/sla", map[string]any{"name": "Standard", "first_reply_minutes": 60, "resolution_minutes": 480, "business_hours": true})
	c.mailbox("support@northwind.example", "Support")

	at := func(day, hour, minute int) {
		c.e.Now = func() time.Time { return time.Date(2027, 2, day, hour, minute, 0, 0, time.UTC) }
	}
	cases := map[string]float64{}
	mail := func(subject, from string) {
		c.e.StandIn.Deliver("support@northwind.example", engine.Message{ID: "<" + strings.ReplaceAll(subject, " ", ".") + "@mail.example>", From: from, Subject: subject, Text: subject + ", since this morning.", Date: c.e.Now()})
		c.work()
		cases[subject] = c.caseOf(subject)["id"].(float64)
	}
	act := func(what, subject string, body map[string]any) {
		c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/%s", cases[subject], what), body)
		c.work()
	}
	rate := func(subject, score string) {
		link := strings.TrimPrefix(c.get(sue, "GET", fmt.Sprintf("/api/cases/%.0f/customer-links", cases[subject]), nil)["rating"].(string), "https://crm.example.llocal.app")
		if status, _, _ := c.visit("POST", link, url.Values{"score": {score}}, "203.0.113.7"); status != 303 {
			t.Fatalf("rating %s: %d", subject, status)
		}
	}

	// Friday the 12th. The oven at 16:30 is answered at 16:50: twenty minutes, inside the hour.
	// The fryer at 16:00 waits the weekend: its hour ran out at 17:00 on Friday.
	at(12, 16, 0)
	mail("Fryer pilot keeps going out", "kim@fryhouse.example")
	at(12, 16, 30)
	mail("Oven will not heat", "dana@acme.example")
	at(12, 16, 50)
	act("reply", "Oven will not heat", map[string]any{"body": "Which model is it?", "values": map[string]any{"priority": "Normal"}})

	// Monday the 15th. The fryer is answered at 10:30 (an hour on Friday and ninety minutes:
	// 150) and solved at 11:00 (180, inside the day). The ice maker comes in at 9:30 and is
	// not answered; the dish machine at 13:00 is answered at 13:10 and waits on its customer.
	at(15, 9, 30)
	mail("Ice maker leaks", "lee@cafe.example")
	c.get(ana, "PATCH", fmt.Sprintf("/api/records/case/%.0f", cases["Ice maker leaks"]), map[string]any{"values": map[string]any{"priority": "Urgent"}})
	at(15, 10, 30)
	act("reply", "Fryer pilot keeps going out", map[string]any{"body": "Dry the thermocouple for an hour.", "values": map[string]any{"priority": "High"}})
	at(15, 11, 0)
	act("solve", "Fryer pilot keeps going out", map[string]any{"body": "Glad it lights now."})
	at(15, 13, 0)
	mail("Dish machine will not drain", "mo@diner.example")
	at(15, 13, 10)
	act("reply", "Dish machine will not drain", map[string]any{"body": "Lift out the drain ball and rinse it.", "status": "pending", "values": map[string]any{"priority": "Normal"}})
	// The tick at five: the oven's working day ran out at 16:30, the ice maker's hour at 10:30.
	at(15, 17, 0)
	c.work()

	// Tuesday the 16th. The oven is solved at 10:00: thirty minutes on Friday, a day on Monday
	// and an hour today, 570. Its customer rates Good; the fryer's, Bad.
	at(16, 10, 0)
	act("solve", "Oven will not heat", map[string]any{"body": "The new element is in."})
	rate("Oven will not heat", "good")
	rate("Fryer pilot keeps going out", "bad")
	at(16, 12, 0)

	// What each case keeps, as anyone opening it reads it.
	for subject, want := range map[string]string{
		"Oven will not heat":          "20 570 2027-02-15T16:30:00Z Good",
		"Fryer pilot keeps going out": "150 180 2027-02-12T17:00:00Z Bad",
		"Ice maker leaks":             "<nil> <nil> 2027-02-15T10:30:00Z <nil>",
		"Dish machine will not drain": "10 <nil> <nil> <nil>",
	} {
		r := c.get(ana, "GET", fmt.Sprintf("/api/records/case/%.0f", cases[subject]), nil)
		if got := fmt.Sprint(r["first_reply_minutes"], " ", r["solve_minutes"], " ", r["breached_at"], " ", r["satisfaction"]); got != want {
			t.Errorf("%s keeps %s; by hand %s", subject, got, want)
		}
	}
	clocks := c.get(ana, "GET", fmt.Sprintf("/api/cases/%.0f/clocks", cases["Oven will not heat"]), nil)["list"].([]any)
	if len(clocks) != 2 || clocks[0].(map[string]any)["is_breached"] != false || clocks[1].(map[string]any)["is_breached"] != true {
		t.Errorf("the oven's clocks: first reply met, solution breached: %v", clocks)
	}

	ids := map[string]float64{}
	for _, r := range c.get(ana, "GET", "/api/reports", nil)["reports"].([]any) {
		ids[r.(map[string]any)["template"].(string)] = r.(map[string]any)["id"].(float64)
	}
	for template, want := range map[string]string{
		// By the week each came in: (20 + 150) / 2 and (570 + 180) / 2; then the dish machine's 10.
		"time_to_reply":   "2027-02-07: 2 [85 375]\n2027-02-14: 2 [10 <nil>]\nall: 4 [60 375]",
		"breaches":        "Normal: 1 [1]\nHigh: 1 [1]\nUrgent: 1 [1]\nall: 3 [3]",
		"ratings":         "Good: 1 [1]\nBad: 1 [1]\nall: 2 [2]",
		"open_cases":      "New: 1 [1]\nPending: 1 [1]\nall: 2 [2]",
		"cases_by_week":   "2027-02-07: 2 [2]\n2027-02-14: 2 [2]\nall: 4 [4]",
		"backlog_age":     "1 to 3 days: 2 [2] | Normal 1 [1] | Urgent 1 [1]\nall: 2 [2] | Normal 1 [1] | Urgent 1 [1]",
		"cases_by_status": "New: 1 [1] | Normal - | High - | Urgent 1 [1]\nPending: 1 [1] | Normal 1 [1] | High - | Urgent -\nSolved: 2 [2] | Normal 1 [1] | High 1 [1] | Urgent -\nall: 4 [4] | Normal 2 [2] | High 1 [1] | Urgent 1 [1]",
	} {
		t.Run(template, func(t *testing.T) {
			answer := c.get(ana, "GET", fmt.Sprint("/api/reports/run?id=", ids[template]), nil)
			if got := figures(answer); got != want {
				t.Errorf("the report:\n%s\nby hand:\n%s", got, want)
			}
			// Each group's records are exactly those it counts.
			for _, r := range answer["rows"].([]any) {
				row := r.(map[string]any)
				key, _ := json.Marshal([]any{map[string]any{"value": row["value"]}})
				listed := c.get(ana, "GET", fmt.Sprint("/api/reports/rows?id=", ids[template], "&at=", url.QueryEscape(string(key))), nil)["records"].([]any)
				if float64(len(listed)) != row["count"] {
					t.Errorf("%v counts %v and lists %d", row["label"], row["count"], len(listed))
				}
			}
		})
	}
	if figure := c.get(ana, "GET", fmt.Sprint("/api/reports/run?id=", ids["time_to_reply"]), nil)["values"].([]any)[0].(map[string]any); figure["kind"] != "duration" || figure["hours"] != "business" {
		t.Errorf("time to first reply is a length of business time: %v", figure)
	}
}
