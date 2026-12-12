package app

import (
	"encoding/json"
	"fmt"
	"net/url"
	"testing"
	"time"
)

// A company's year can start in any month, and everything that says "this quarter", "last
// quarter" or "this year" follows it: the forecast's period, a list's relative dates (Home's
// "Won this quarter" is one), and a report's and a dashboard's period. On 20 January 2027, a
// year starting in February is in its fourth quarter, November to January, of the year that
// began in February 2026; one starting in July is in its third, January to March, of the year
// that began in July 2026.
func TestTheYearStartsInAnyMonth(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	c.e.Now = func() time.Time { return time.Date(2027, 1, 20, 12, 0, 0, 0, time.UTC) }
	for _, close := range []string{"2026-07-15", "2026-08-15", "2026-10-31", "2026-11-01", "2027-01-31", "2027-02-01", "2027-03-31", "2027-06-30", "2027-07-01"} {
		c.get(ben, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Won " + close, "stage_id": "Closed Won", "close_date": close, "amount": 100}})
	}
	if status, said, _ := c.ask(ana, "PUT", "/api/setup/company", map[string]any{"name": "Northwind", "currency": "USD", "time_zone": "UTC", "fiscal_year_month": 13, "hours": []any{}}); status != 400 {
		t.Errorf("a year starting in a thirteenth month: %d %s", status, said)
	}
	if status, _, _ := c.ask(ben, "PUT", "/api/setup/company", map[string]any{"name": "Northwind", "currency": "USD", "time_zone": "UTC", "fiscal_year_month": 2, "hours": []any{}}); status != 403 {
		t.Errorf("Ben, no Admin, set the company's year: %d", status)
	}
	won := func(period string) string {
		t.Helper()
		filter, _ := json.Marshal([]map[string]any{{"field": "close_date", "op": "=", "value": period}})
		page := c.get(ben, "GET", "/api/records/opportunity?fields=close_date&sort=close_date&limit=50&filter="+url.QueryEscape(string(filter)), nil)
		out := ""
		for _, r := range page["records"].([]any) {
			out += r.(map[string]any)["close_date"].(string) + " "
		}
		return out
	}
	report := func(period string) string {
		t.Helper()
		got := c.get(ben, "GET", "/api/reports/run?period="+period+"&definition="+url.QueryEscape(`{"object": "opportunity", "date": "close_date", "values": [{"fn": "count"}]}`), nil)
		return figures(got)
	}
	for _, year := range []struct {
		month                           int
		quarter, last, thisYear, report string
		forecast                        [2]string
	}{
		{2, "2026-11-01 2027-01-31 ", "2026-08-15 2026-10-31 ", "2026-07-15 2026-08-15 2026-10-31 2026-11-01 2027-01-31 ", "all: 2 [2]", [2]string{"2026-11-01", "2027-02-01"}},
		{7, "2027-01-31 2027-02-01 2027-03-31 ", "2026-10-31 2026-11-01 ", "2026-07-15 2026-08-15 2026-10-31 2026-11-01 2027-01-31 2027-02-01 2027-03-31 2027-06-30 ", "all: 3 [3]", [2]string{"2027-01-01", "2027-04-01"}},
	} {
		t.Run(fmt.Sprint("starting in month ", year.month), func(t *testing.T) {
			settings := c.get(ana, "GET", "/api/setup/company", nil)
			settings["fiscal_year_month"] = year.month
			if got := c.get(ana, "PUT", "/api/setup/company", settings); got["fiscal_year_month"] != float64(year.month) {
				t.Fatalf("the year was not set: %v", got)
			}
			if got := c.get(ben, "GET", "/api/catalog", nil)["company"].(map[string]any)["fiscal_year_month"]; got != float64(year.month) {
				t.Errorf("the catalog's year starts in %v", got)
			}
			if got := won("this_quarter"); got != year.quarter {
				t.Errorf("won this quarter: %s, want %s", got, year.quarter)
			}
			if got := won("last_quarter"); got != year.last {
				t.Errorf("won last quarter: %s, want %s", got, year.last)
			}
			if got := won("this_year"); got != year.thisYear {
				t.Errorf("won this year: %s, want %s", got, year.thisYear)
			}
			if got := report("this_quarter"); got != year.report {
				t.Errorf("a report's (and so a dashboard's) this quarter: %s, want %s", got, year.report)
			}
			f := c.get(ben, "GET", "/api/forecast", nil)
			if f["start"] != year.forecast[0] || f["end"] != year.forecast[1] {
				t.Errorf("the forecast's quarter: %v to %v, want %v", f["start"], f["end"], year.forecast)
			}
			if next := c.get(ben, "GET", "/api/forecast?start=2027-03-01", nil); year.month == 2 && next["start"] != "2027-02-01" {
				t.Errorf("the quarter March is in: %v", next["start"])
			}
		})
	}
}

// Beside the company's quarters and years, which follow its fiscal year, a filter and a period
// may name the calendar's, and the fiscal ones by the names Salesforce gives them. On 20
// January 2027, with a year starting in February, the fiscal quarter is November to January
// and the calendar's January to March.
func TestFiscalAndCalendarQuartersSideBySide(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	c.e.Now = func() time.Time { return time.Date(2027, 1, 20, 12, 0, 0, 0, time.UTC) }
	for _, close := range []string{"2026-07-15", "2026-08-15", "2026-10-31", "2026-11-01", "2027-01-31", "2027-02-01", "2027-03-31", "2027-06-30", "2027-07-01"} {
		c.get(ben, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Won " + close, "stage_id": "Closed Won", "close_date": close, "amount": 100}})
	}
	settings := c.get(ana, "GET", "/api/setup/company", nil)
	settings["fiscal_year_month"] = 2
	c.get(ana, "PUT", "/api/setup/company", settings)
	for period, want := range map[string]string{
		"this_fiscal_quarter":   "2026-11-01 2027-01-31 ",
		"this_quarter":          "2026-11-01 2027-01-31 ",
		"last_fiscal_quarter":   "2026-08-15 2026-10-31 ",
		"next_fiscal_quarter":   "2027-02-01 2027-03-31 ",
		"this_fiscal_year":      "2026-07-15 2026-08-15 2026-10-31 2026-11-01 2027-01-31 ",
		"last_fiscal_year":      "",
		"this_calendar_quarter": "2027-01-31 2027-02-01 2027-03-31 ",
		"last_calendar_quarter": "2026-10-31 2026-11-01 ",
		"next_calendar_quarter": "2027-06-30 ",
		"this_calendar_year":    "2027-01-31 2027-02-01 2027-03-31 2027-06-30 2027-07-01 ",
		"last_calendar_year":    "2026-07-15 2026-08-15 2026-10-31 2026-11-01 ",
	} {
		filter, _ := json.Marshal([]map[string]any{{"field": "close_date", "op": "=", "value": period}})
		page := c.get(ben, "GET", "/api/records/opportunity?fields=close_date&sort=close_date&limit=50&filter="+url.QueryEscape(string(filter)), nil)
		got := ""
		for _, r := range page["records"].([]any) {
			got += r.(map[string]any)["close_date"].(string) + " "
		}
		if got != want {
			t.Errorf("won %s: %q, want %q", period, got, want)
		}
	}
	got := c.get(ben, "GET", "/api/reports/run?period=this_calendar_quarter&definition="+url.QueryEscape(`{"object": "opportunity", "date": "close_date", "values": [{"fn": "count"}]}`), nil)
	if figures(got) != "all: 3 [3]" {
		t.Errorf("a report over this calendar quarter: %s", figures(got))
	}
}

// A new CRM's time zone is UTC until someone says otherwise, and every time it shows is told
// in it: "Tested at 3:30 AM" for half past eight in Denver. Its first Admin's browser gives it
// the zone it is in, once; Setup shows it and changes it as any other, and after that no
// browser moves it.
func TestANewCompanyTakesItsFirstAdminsZone(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	company := func() map[string]any { return c.get(ana, "GET", "/api/catalog", nil)["company"].(map[string]any) }
	if co := company(); co["time_zone"] != "UTC" || co["zone_unset"] != true {
		t.Fatalf("a new company: %v", co)
	}
	if status, _, _ := c.ask(ben, "POST", "/api/setup/zone", map[string]any{"time_zone": "Asia/Tokyo"}); status != 403 || company()["time_zone"] != "UTC" {
		t.Errorf("Ben, no Admin, gave the company his zone: %d", status)
	}
	if status, _, field := c.ask(ana, "POST", "/api/setup/zone", map[string]any{"time_zone": "Mars/Olympus"}); status != 400 || field != "time_zone" {
		t.Errorf("a zone that isn't one: %d %s", status, field)
	}
	learn := func(zone string) {
		t.Helper()
		if status, said, _ := c.ask(ana, "POST", "/api/setup/zone", map[string]any{"time_zone": zone}); status != 204 {
			t.Fatalf("learning %s: %d %s", zone, status, said)
		}
	}
	learn("America/Denver")
	if co := company(); co["time_zone"] != "America/Denver" || co["zone_unset"] != nil {
		t.Errorf("the first Admin's zone was not taken: %v", co)
	}
	if got := c.get(ana, "GET", "/api/setup/company", nil); got["time_zone"] != "America/Denver" {
		t.Errorf("Setup shows %v", got["time_zone"])
	}
	if n := c.count(`SELECT count(*) FROM setup_audit WHERE area = 'company' AND user_id = (SELECT id FROM _user WHERE email = ?) AND detail LIKE '%America/Denver%'`, ana.Email); n != 1 {
		t.Error("taking the zone is not in the audit trail as Ana's")
	}
	learn("Asia/Tokyo")
	settings := c.get(ana, "GET", "/api/setup/company", nil)
	if settings["time_zone"] != "America/Denver" {
		t.Errorf("a second browser moved the zone: %v", settings["time_zone"])
	}
	settings["time_zone"] = "Europe/Berlin"
	c.get(ana, "PUT", "/api/setup/company", settings)
	learn("Asia/Tokyo")
	if co := company(); co["time_zone"] != "Europe/Berlin" {
		t.Errorf("a browser moved a zone already chosen: %v", co["time_zone"])
	}
}
