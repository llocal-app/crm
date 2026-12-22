package engine

import (
	"fmt"
	"testing"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

var berlin, _ = time.LoadLocation("Europe/Berlin")

// hoursCompany is a company with two sets of business hours, nine to five on weekdays in Denver
// (its default) and in Berlin, where the 8th of December is a holiday; Support's cases count
// Berlin's, Sales's the default; and one promise in business hours. It answers the two.
func hoursCompany(t *testing.T, e *Engine, now *time.Time) (denverHours, berlinHours int64) {
	t.Helper()
	e.Now = func() time.Time { return *now }
	var week []base.Hours
	for d := 1; d <= 5; d++ {
		week = append(week, base.Hours{Weekday: d, From: 540, To: 1020})
	}
	denverHours = must(e.SaveSchedule(ctx, ana, Schedule{Name: "Denver", Zone: "America/Denver", Week: week}))(t)
	berlinHours = must(e.SaveSchedule(ctx, ana, Schedule{Name: "Berlin", Zone: "Europe/Berlin", Week: week}))(t)
	must(e.SaveHoliday(ctx, ana, Holiday{Name: "Berlin closed", Start: "2026-12-08", Hours: []int64{berlinHours}}))(t)
	ok(t, e.SetTeamObjects(ctx, ana, 1, []string{"lead", "opportunity", "case"}))
	ok(t, e.SetTeamHours(ctx, ana, 2, &berlinHours))
	must(e.SaveSLAPolicy(ctx, ana, SLAPolicy{Name: "Standard", First: mins(60), Resolution: mins(480), Hours: true}))(t)
	e.drain(t)
	return
}

// dueIn is when a case's clock of a kind runs out, read now, at the minute in the zone given.
func (e *Engine) dueIn(t *testing.T, id int64, metric string, in *time.Location) string {
	t.Helper()
	for _, k := range must(e.Clocks(ctx, ana, id))(t) {
		if k.Metric == metric {
			return instant(k.Due.(string)).In(in).Format("Mon 2006-01-02 15:04") + " " + k.Hours + " " + k.Zone
		}
	}
	return "none"
}

// Two sets of hours in two zones, a holiday kept by one only: a case counts in its team's, the
// other team's in the default, and each clock says which hours and zone it counts.
func TestTwoSchedulesInTwoZones(t *testing.T) {
	e := start(t)
	now := local("2026-12-07 16:30") // a Monday afternoon in Denver, past midnight in Berlin
	_, berlinHours := hoursCompany(t, e, &now)
	support := must(e.Create(ctx, cy, "case", map[string]any{"subject": "Export fails"}))(t)
	sales := must(e.Create(ctx, ana, "case", map[string]any{"subject": "Invoice wrong"}))(t)
	if got := e.dueIn(t, support, "first_reply", berlin); got != "Wed 2026-12-09 10:00 Berlin Europe/Berlin" {
		t.Errorf("Support's case, over Berlin's holiday: %s", got)
	}
	if got := e.dueIn(t, sales, "first_reply", denver); got != "Tue 2026-12-08 09:30 Denver America/Denver" {
		t.Errorf("Sales's case, in the default: %s", got)
	}
	// The queue counts the same hours as the case.
	row := must(e.List(ctx, ana, base.Query{Object: "case", Fields: []string{"sla_due_at", "business_hours_id.name"}, Filters: []base.Filter{{Field: "id", Op: "=", Value: support}}}))(t).Records[0]
	if row["business_hours_id.name"] != "Berlin" || row["clock_in_hours"] != true || row["clock_left"] != int64(60) {
		t.Errorf("the queue's row of Support's case: %v", row)
	}
	// A promise that names its own hours counts in those, whatever the case's.
	urgent := must(e.SaveSLAPolicy(ctx, ana, SLAPolicy{Name: "Urgent", Position: -1, Criteria: `ISPICKVAL(priority, "Urgent")`, First: mins(30), HoursID: &berlinHours}))(t)
	ok(t, e.Update(ctx, ana, "case", sales, map[string]any{"priority": "Urgent"}, nil))
	if got := e.dueIn(t, sales, "first_reply", berlin); got != "Wed 2026-12-09 09:30 Berlin Europe/Berlin" {
		t.Errorf("a promise naming Berlin's hours, on a case of the default's: %s", got)
	}
	// A promise that runs all day counts every hour, and names no hours.
	must(e.SaveSLAPolicy(ctx, ana, SLAPolicy{ID: urgent, Name: "Urgent", Position: -1, Criteria: `ISPICKVAL(priority, "Urgent")`, First: mins(30)}))(t)
	ok(t, e.Update(ctx, ana, "case", sales, map[string]any{"subject": "Invoice wrong again"}, nil))
	if got := e.dueIn(t, sales, "first_reply", denver); got != "Mon 2026-12-07 17:00  " {
		t.Errorf("a promise that runs all day: %s", got)
	}
}

// A case handed to another team takes that team's hours and its clocks are worked out again;
// hours chosen by hand stay through any handing on, until they are cleared.
func TestACaseTakesItsTeamsHours(t *testing.T) {
	e := start(t)
	now := local("2026-12-07 16:30")
	denverHours, berlinHours := hoursCompany(t, e, &now)
	id := must(e.Create(ctx, ana, "case", map[string]any{"subject": "Invoice wrong"}))(t)
	hours := func() (int64, bool) {
		return int64(e.count(t, `SELECT business_hours_id FROM support_case WHERE id = ?`, id)), e.count(t, `SELECT is_hours_chosen FROM support_case WHERE id = ?`, id) == 1
	}
	if h, chosen := hours(); h != denverHours || chosen {
		t.Fatalf("a case of Sales, which has no hours of its own: %d, chosen %v", h, chosen)
	}
	now = local("2026-12-07 16:45")
	ok(t, e.Update(ctx, ana, "case", id, map[string]any{"owner_team_id": int64(2)}, nil))
	if h, _ := hours(); h != berlinHours {
		t.Errorf("handed to Support, it counts in %d", h)
	}
	// Its clock ran from when it came in, now counted in Berlin's hours.
	if got := e.dueIn(t, id, "first_reply", berlin); got != "Wed 2026-12-09 10:00 Berlin Europe/Berlin" {
		t.Errorf("handed on, its first reply is due %s", got)
	}

	ok(t, e.Update(ctx, ana, "case", id, map[string]any{"business_hours_id": denverHours}, nil))
	if h, chosen := hours(); h != denverHours || !chosen {
		t.Errorf("chosen by hand: %d, chosen %v", h, chosen)
	}
	if got := e.dueIn(t, id, "first_reply", denver); got != "Tue 2026-12-08 09:30 Denver America/Denver" {
		t.Errorf("its hours chosen, its first reply is due %s", got)
	}
	for _, team := range []int64{1, 2} {
		ok(t, e.Update(ctx, ana, "case", id, map[string]any{"owner_team_id": team}, nil))
		if h, chosen := hours(); h != denverHours || !chosen {
			t.Errorf("chosen by hand, then handed to team %d: %d, chosen %v", team, h, chosen)
		}
	}
	// Saving the hours it has, as a form sends every field, chooses nothing.
	other := must(e.Create(ctx, cy, "case", map[string]any{"subject": "Export fails"}))(t)
	ok(t, e.Update(ctx, ana, "case", other, map[string]any{"business_hours_id": berlinHours, "subject": "Export fails again"}, nil))
	if e.count(t, `SELECT is_hours_chosen FROM support_case WHERE id = ?`, other) != 0 {
		t.Error("saving the hours a case had chose them")
	}
	// None chosen: its team's again.
	ok(t, e.Update(ctx, ana, "case", id, map[string]any{"business_hours_id": nil}, nil))
	if h, chosen := hours(); h != berlinHours || chosen {
		t.Errorf("cleared, with Support: %d, chosen %v", h, chosen)
	}
	// A flow, a form or an import that names the hours chooses them too.
	made := must(e.Create(ctx, cy, "case", map[string]any{"subject": "Login", "business_hours_id": denverHours}))(t)
	if e.count(t, `SELECT business_hours_id FROM support_case WHERE id = ?`, made) != int(denverHours) || e.count(t, `SELECT is_hours_chosen FROM support_case WHERE id = ?`, made) != 1 {
		t.Error("a case made with hours named does not keep them")
	}
	// A flow sets them as a person would, and they stay chosen.
	e.switched(t, base.FlowSpec{Name: "Urgent to Berlin", Object: "case", Trigger: "made", Criteria: `ISPICKVAL(Priority, "Urgent")`, Steps: []base.Step{
		{Do: "set", Values: map[string]any{"business_hours_id": berlinHours}}}})
	urgent := must(e.Create(ctx, ana, "case", map[string]any{"subject": "Freezer warm", "priority": "Urgent"}))(t)
	e.drain(t)
	if e.count(t, `SELECT business_hours_id FROM support_case WHERE id = ?`, urgent) != int(berlinHours) || e.count(t, `SELECT is_hours_chosen FROM support_case WHERE id = ?`, urgent) != 1 {
		t.Error("a flow's choice of hours did not hold")
	}
	// A booking page's own hours are no schedule to count in.
	ok(t, e.DB().QueryRow(`INSERT INTO business_hours (name, time_zone, is_booking) VALUES ('Booking page 9', 'UTC', 1) RETURNING id`).Scan(new(int64)))
	booked := int64(e.count(t, `SELECT id FROM business_hours WHERE is_booking = 1`))
	refused(t, e.Update(ctx, ana, "case", id, map[string]any{"business_hours_id": booked}, nil), 400, "there's no such business hours")
}

// A change to one set of hours, its week or its holidays, works out again the clocks that
// count in it, and no others; removing it moves its cases to the default.
func TestAScheduleChangesOnlyItsCases(t *testing.T) {
	e := start(t)
	now := local("2026-12-07 16:30")
	denverHours, berlinHours := hoursCompany(t, e, &now)
	support := must(e.Create(ctx, cy, "case", map[string]any{"subject": "Export fails"}))(t)
	sales := must(e.Create(ctx, ana, "case", map[string]any{"subject": "Invoice wrong"}))(t)
	stored := func(id int64) string {
		var due string
		ok(t, e.DB().QueryRow(`SELECT due_at FROM sla_timer WHERE case_id = ? AND metric = 'first_reply'`, id).Scan(&due))
		return due
	}
	// Each case's stored due time is set aside: only a case worked out again gets a true one back.
	mark := func() {
		if _, err := e.DB().Exec(`UPDATE sla_timer SET due_at = '2030-01-01T00:00:00Z' WHERE metric = 'first_reply'`); err != nil {
			t.Fatal(err)
		}
	}
	var week []base.Hours
	for d := 1; d <= 5; d++ {
		week = append(week, base.Hours{Weekday: d, From: 480, To: 960})
	}
	mark()
	must(e.SaveSchedule(ctx, ana, Schedule{ID: berlinHours, Name: "Berlin", Zone: "Europe/Berlin", Week: week}))(t)
	e.drain(t)
	if got := instant(stored(support)).In(berlin).Format("Mon 15:04"); got != "Wed 09:00" {
		t.Errorf("Berlin's week now opens at eight: Support's case is due %s", got)
	}
	if got := stored(sales); got != "2030-01-01T00:00:00Z" {
		t.Errorf("a change to Berlin's week worked out a case in Denver's again: %s", got)
	}

	mark()
	must(e.SaveHoliday(ctx, ana, Holiday{Name: "Denver closed", Start: "2026-12-08", Hours: []int64{denverHours}}))(t)
	e.drain(t)
	if got := instant(stored(sales)).In(denver).Format("Mon 15:04"); got != "Wed 09:30" {
		t.Errorf("a holiday on Denver's hours: Sales's case is due %s", got)
	}
	if got := stored(support); got != "2030-01-01T00:00:00Z" {
		t.Errorf("a holiday on Denver's hours worked out a case in Berlin's again: %s", got)
	}
	// The holiday, typed once, kept by Berlin's hours too.
	holiday := int64(e.count(t, `SELECT id FROM holiday WHERE name = 'Denver closed'`))
	must(e.SaveHoliday(ctx, ana, Holiday{ID: holiday, Name: "Closed", Start: "2026-12-09", Hours: []int64{denverHours, berlinHours}}))(t)
	e.drain(t)
	if n := e.count(t, `SELECT count(*) FROM holiday_hours WHERE holiday_id = ?`, holiday); n != 2 {
		t.Errorf("one holiday kept by both hours is %d rows", n)
	}

	schedules := must(e.Schedules(ctx, ana))(t)
	if len(schedules) != 2 || !schedules[0].Default || schedules[0].Name != "Denver" || schedules[1].Open != 1 || fmt.Sprint(schedules[1].Teams) != "[2]" || len(schedules[1].Holidays) != 2 {
		t.Errorf("the hours as Setup reads them: %+v", schedules)
	}
	refused(t, e.RemoveSchedule(ctx, ana, denverHours), 400, "default hours")
	ok(t, e.MakeDefault(ctx, ana, berlinHours))
	refused(t, e.RemoveSchedule(ctx, ana, berlinHours), 400, "default hours")
	ok(t, e.RemoveSchedule(ctx, ana, denverHours))
	e.drain(t)
	if e.count(t, `SELECT business_hours_id FROM support_case WHERE id = ?`, sales) != int(berlinHours) {
		t.Error("the case of hours removed does not count in the default")
	}
	// Berlin is closed on the 8th and, as Denver is, the 9th, and opens at eight.
	if got := e.dueIn(t, sales, "first_reply", berlin); got != "Thu 2026-12-10 09:00 Berlin Europe/Berlin" {
		t.Errorf("moved to Berlin's hours, the case is due %s", got)
	}
}
