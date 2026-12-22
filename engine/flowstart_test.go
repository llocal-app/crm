package engine

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

// A flow runs for a record each time, once ever, or at most once a calendar day or week; a
// new version keeps what the flow ran, and what ran once is never trimmed.
func TestAFlowRunsOncePerRecord(t *testing.T) {
	e := start(t)
	e.at("2026-12-07T15:00:00Z") // a Monday
	tell := []base.Step{{Do: "tell", User: 2, Message: "{{LastName}}"}}
	flows := map[string]int64{}
	for _, runs := range []string{"each", "once", "day", "week"} {
		flows[runs] = e.switched(t, base.FlowSpec{Name: "Rated " + runs, Object: "lead", Trigger: "changed", Criteria: "ISCHANGED(Rating)", Runs: runs, Steps: tell})
	}
	lead := must(e.Create(ctx, ana, "lead", map[string]any{"last_name": "Reyes"}))(t)
	rate := func(at string, ratings ...string) {
		e.at(at)
		for _, r := range ratings {
			ok(t, e.Update(ctx, ana, "lead", lead, map[string]any{"rating": r}, nil))
		}
		e.drain(t)
	}
	rate("2026-12-07T15:00:00Z", "Hot", "Warm")
	rate("2026-12-08T15:00:00Z", "Cold")
	// The flow that runs once, changed: its new version keeps what the flow ran.
	must(e.SaveFlow(ctx, ana, base.FlowSpec{ID: flows["once"], Name: "Rated once", Object: "lead", Trigger: "changed", Criteria: "ISCHANGED(Rating)", Runs: "once", Steps: tell}))(t)
	ok(t, e.SwitchFlow(ctx, ana, flows["once"], true, 0))
	rate("2026-12-14T15:00:00Z", "Hot")
	for runs, want := range map[string]int{"each": 4, "once": 1, "day": 3, "week": 2} {
		if got := len(strings.Fields(e.runStates(t, flows[runs]))); got != want {
			t.Errorf("runs %s: %d runs, want %d", runs, got, want)
		}
	}
	if e.count(t, `SELECT count(*) FROM flow_run WHERE once = ?`, fmt.Sprintf("one:%d:%d", flows["once"], lead)) != 1 {
		t.Error("the run that ran once is not keyed to its flow and record")
	}
	if spec := must(e.Flow(ctx, ana, flows["week"]))(t).Versions[0]; spec.Runs != "week" {
		t.Errorf("the version says it runs %q", spec.Runs)
	}
	e.at("2027-04-01T15:00:00Z")
	ok(t, e.TrimRuns(ctx, &base.Job{Progress: map[string]int64{}}))
	if e.count(t, `SELECT count(*) FROM flow_run`) != 1 || e.count(t, `SELECT count(*) FROM flow_run WHERE once LIKE 'one:%'`) != 1 {
		t.Error("the trim took the run that says the flow ran once, or kept the others")
	}
	_, problems := e.Compile(ctx, e.DB(), e.Catalog(), base.FlowSpec{Name: "x", Trigger: "time_of_day", Runs: "once", Steps: []base.Step{{Do: "tell", User: 2, Message: "Hi"}}})
	if fmt.Sprint(problems) != "[{runs A flow about no record runs once a day already.}]" {
		t.Errorf("a flow about no record, once: %v", problems)
	}
}

// A run under way stops once its record meets the flow's Stop when: when the record is saved,
// before its next step, and when an activity written on it brings it there. An approval it
// waits on is withdrawn and the record freed. The run says why it stopped.
func TestAWaitingRunStopsWhenMet(t *testing.T) {
	e := start(t)
	e.at("2026-12-07T15:00:00Z")
	flow := e.switched(t, base.FlowSpec{Name: "Nurture", Object: "lead", Trigger: "made", Stop: `ISPICKVAL(Rating, "Cold")`, Steps: []base.Step{
		{Do: "wait", Days: 2}, {Do: "tell", User: 2, Message: "Call {{LastName}}"}}})
	saved := must(e.Create(ctx, ana, "lead", map[string]any{"last_name": "Saved"}))(t)
	quiet := must(e.Create(ctx, ana, "lead", map[string]any{"last_name": "Quiet"}))(t)
	kept := must(e.Create(ctx, ana, "lead", map[string]any{"last_name": "Kept"}))(t)
	e.drain(t)
	ok(t, e.Update(ctx, ana, "lead", saved, map[string]any{"rating": "Cold"}, nil))
	if _, err := e.DB().Exec(`UPDATE person SET rating = 'Cold' WHERE id = ?`, quiet); err != nil {
		t.Fatal(err)
	}
	e.at("2026-12-09T16:00:00Z")
	e.drain(t)
	if got := e.runStates(t, flow); got != "stopped:1 stopped:1 done:2" {
		t.Errorf("the runs: %s", got)
	}
	if e.count(t, `SELECT count(*) FROM notification WHERE body LIKE 'Call %'`) != 1 || e.count(t, `SELECT count(*) FROM notification WHERE body = 'Call Kept'`) != 1 {
		t.Error("a stopped run went on")
	}
	runs := must(e.Runs(ctx, ana, flow, 0, 10))(t)
	for _, r := range runs {
		if r.State != "stopped" {
			continue
		}
		last := r.Steps[len(r.Steps)-1]
		if last.Did != "Stopped: its Stop when held" || last.Held != `ISPICKVAL(Rating, "Cold")` || last.Step != 1 || r.EndedAt == nil || r.Trigger != "made" {
			t.Errorf("a stopped run says %+v", r)
		}
	}
	_ = kept
	if e.count(t, `SELECT count(*) FROM job WHERE kind = 'flow_run'`) != 0 {
		t.Error("a stopped run left its job")
	}

	// An Ask's run, stopped by a note logged on the deal: the approval is withdrawn.
	asking := e.switched(t, base.FlowSpec{Name: "Check", Object: "opportunity", Trigger: "made", Stop: "NOT(ISBLANK(last_activity_at))", Steps: []base.Step{{Do: "ask", User: 3, Message: "{{Name}}"}}})
	deal := must(e.Create(ctx, ana, "opportunity", map[string]any{"name": "Seats", "close_date": "2027-01-31"}))(t)
	e.drain(t)
	if len(must(e.Approvals(ctx, cy))(t)) != 1 {
		t.Fatal("no approval to stop")
	}
	must(e.LogActivity(ctx, ana, Activity{Kind: "note", Records: []int64{deal}, Body: "They signed."}))(t)
	if got := e.runStates(t, asking); got != "stopped:1" || len(must(e.Approvals(ctx, cy))(t)) != 0 {
		t.Errorf("after a note, the run %s and the approval still waits: %v", got, must(e.Approvals(ctx, cy))(t))
	}
	ok(t, e.Update(ctx, ana, "opportunity", deal, map[string]any{"name": "Seats again"}, nil))
	_, problems := e.Compile(ctx, e.DB(), e.Catalog(), base.FlowSpec{Name: "x", Object: "lead", Trigger: "made", Stop: "Nope", Steps: []base.Step{{Do: "wait", Days: 1}}})
	if len(problems) != 1 || !strings.HasPrefix(problems[0].Field, "stop_when") {
		t.Errorf("a Stop when that can't be read: %v", problems)
	}
}

// An activity written on a record starts a flow: of the kinds it names, saying any of its
// words whole and in any case, and with at least so many such in so many days on the account.
// What happened over a day before it was written starts nothing.
func TestAnActivityStartsAFlow(t *testing.T) {
	e := start(t)
	e.at("2026-12-07T15:00:00Z")
	said := e.switched(t, base.FlowSpec{Name: "Churn words", Object: "contact", Trigger: "activity", Detail: base.Detail{Kinds: []string{"note", "call"}, Words: []string{"cancel", "price increase"}},
		Steps: []base.Step{{Do: "tell", User: 2, Message: "{{LastName}} said it"}}})
	busy := e.switched(t, base.FlowSpec{Name: "Busy account", Object: "account", Trigger: "activity", Detail: base.Detail{Kinds: []string{"call"}, AtLeast: 3, Days: 7},
		Steps: []base.Step{{Do: "tell", User: 2, Message: "{{Name}} is busy"}}})
	acme := must(e.Create(ctx, ana, "account", map[string]any{"name": "Acme"}))(t)
	dana := must(e.Create(ctx, ana, "contact", map[string]any{"last_name": "Reyes", "account_id": acme}))(t)
	log := func(kind, body string, at string) {
		must(e.LogActivity(ctx, ana, Activity{Kind: kind, Records: []int64{dana}, Body: base.Prose(body), OccurredAt: at}))(t)
	}
	log("note", "They talked about a cancellation.", "")
	log("meeting", "They will cancel.", "")
	log("note", "A PRICE \n increase, they said", "")
	log("call", "They may cancel!", "")
	log("call", "They will cancel.", "2026-12-04T15:00:00Z") // logged three days late
	if got := e.runStates(t, said); got != "running:0 running:0" {
		t.Errorf("the words started %q", got)
	}
	if got := e.runStates(t, busy); got != "" {
		t.Errorf("two calls on time started %q", got)
	}
	log("call", "Hello again.", "")
	if got := e.runStates(t, busy); got != "running:0" {
		t.Errorf("the third call in a week started %q", got)
	}
	runs := must(e.Runs(ctx, ana, said, 0, 10))(t)
	if len(runs) != 2 || runs[0].Trigger != "activity" || fmt.Sprint(runs[0].Cause["kind"], " ", runs[0].Cause["words"]) != "call [cancel]" || fmt.Sprint(runs[1].Cause["words"]) != "[price increase]" {
		t.Errorf("why they started: %+v %+v", runs[0].Cause, runs[1].Cause)
	}
	if c := must(e.Runs(ctx, ana, busy, 0, 10))(t)[0].Cause; fmt.Sprint(c["count"]) != "3" {
		t.Errorf("the busy account's run: %v", c)
	}
	e.drain(t)
	if e.count(t, `SELECT count(*) FROM notification WHERE body = 'Reyes said it'`) != 2 || e.count(t, `SELECT count(*) FROM notification WHERE body = 'Acme is busy'`) != 1 {
		t.Error("the runs did not tell Ben")
	}
	_, problems := e.Compile(ctx, e.DB(), e.Catalog(), base.FlowSpec{Name: "x", Object: "contact", Trigger: "activity", Detail: base.Detail{Kinds: []string{"sms"}, Words: []string{" "}, AtLeast: 3},
		Steps: []base.Step{{Do: "wait", Days: 1}}})
	if len(problems) != 3 {
		t.Errorf("an activity's refusals: %v", problems)
	}
}

// A promise that warns or breaks starts a flow once for the case and the promise, however
// often and late the tick runs; the ready-made one makes the case Urgent, tells its owner and
// gives the owner's manager a task.
func TestABreachStartsAFlowOnce(t *testing.T) {
	e := start(t)
	now := local("2026-12-07 09:00")
	e.Now = func() time.Time { return now }
	if _, err := e.DB().Exec(`INSERT INTO _user_role (user_id, role) VALUES (1, 'manager'); INSERT INTO _user_group (user_id, group_id) VALUES (1, 2)`); err != nil {
		t.Fatal(err)
	}
	must(e.SaveSLAPolicy(ctx, ana, SLAPolicy{Name: "Fast", First: mins(60), Warning: 15}))(t)
	e.drain(t)
	tell := []base.Step{{Do: "tell", User: 2, Message: "{{CaseNumber}}"}}
	warned := e.switched(t, base.FlowSpec{Name: "Warned", Object: "case", Trigger: "response_time", Detail: base.Detail{Own: &ResponseTime{Metric: "first_reply", Warning: true}}, Steps: tell})
	solving := e.switched(t, base.FlowSpec{Name: "Late solving", Object: "case", Trigger: "response_time", Detail: base.Detail{Own: &ResponseTime{Metric: "resolution"}}, Steps: tell})
	var ready int64
	e.DB().QueryRow(`SELECT id FROM flow WHERE template = 'case_breach'`).Scan(&ready)
	ok(t, e.SwitchFlow(ctx, ana, ready, true, 0))
	id := must(e.Create(ctx, cy, "case", map[string]any{"subject": "Oven not heating"}))(t)
	for _, at := range []string{"2026-12-07 09:30", "2026-12-07 09:50", "2026-12-07 09:52", "2026-12-07 13:00", "2026-12-07 13:15"} {
		now = local(at)
		ok(t, e.slaTick(ctx, &base.Job{Progress: map[string]int64{}}))
	}
	e.drain(t)
	for flow, want := range map[int64]string{warned: "done:1", solving: "", ready: "done:3"} {
		if got := e.runStates(t, flow); got != want {
			t.Errorf("flow %d ran %q, want %q", flow, got, want)
		}
	}
	got := must(e.Get(ctx, ana, "case", id, []string{"priority", "number"}))(t)
	if got["priority"] != "Urgent" || e.count(t, `SELECT count(*) FROM notification WHERE user_id = 3 AND kind = 'flow' AND body LIKE 'Case % missed its promise: Oven not heating'`) != 1 ||
		e.count(t, `SELECT count(*) FROM task t JOIN record r ON r.id = t.id WHERE t.what_id = ? AND r.owner_id = 1`, id) != 1 {
		t.Errorf("the ready-made escalation: %v", got)
	}
	if r := must(e.Runs(ctx, ana, warned, 0, 1))(t)[0]; r.Cause["metric"] != "first_reply" || r.Cause["warning"] != true {
		t.Errorf("why the warned run started: %v", r.Cause)
	}
	_, problems := e.Compile(ctx, e.DB(), e.Catalog(), base.FlowSpec{Name: "x", Object: "lead", Trigger: "response_time", Steps: tell})
	if len(problems) == 0 || problems[0].Field != "object" {
		t.Errorf("a promise on leads: %v", problems)
	}
}

// A wait in open hours counts the case's business hours, or the company's: hours open, and
// days that are open, to the same time of day.
func TestAWaitCountsOpenHours(t *testing.T) {
	e := start(t)
	now := local("2026-12-04 15:00") // a Friday afternoon in Denver
	_, berlin := hoursCompany(t, e, &now)
	e.switched(t, base.FlowSpec{Name: "Four hours", Object: "lead", Trigger: "made", Steps: []base.Step{{Do: "wait", Hours: 4, Open: true}, {Do: "tell", User: 2, Message: "4"}}})
	e.switched(t, base.FlowSpec{Name: "A day", Object: "lead", Trigger: "made", Steps: []base.Step{{Do: "wait", Days: 1, Open: true}, {Do: "tell", User: 2, Message: "1"}}})
	e.switched(t, base.FlowSpec{Name: "Berlin's day", Object: "case", Trigger: "made", Steps: []base.Step{{Do: "wait", Days: 1, Open: true}, {Do: "tell", User: 2, Message: "B"}}})
	must(e.Create(ctx, ana, "lead", map[string]any{"last_name": "Reyes"}))(t)
	e.drain(t)
	now = local("2026-12-07 02:00") // ten in the morning in Berlin
	must(e.Create(ctx, ana, "case", map[string]any{"subject": "Oven", "business_hours_id": berlin}))(t)
	e.drain(t)
	var wakes []string
	rows := must(e.DB().Query(`SELECT r.wake_at FROM flow_run r JOIN flow_version v ON v.id = r.flow_version_id ORDER BY v.flow_id`))(t)
	for rows.Next() {
		var at string
		rows.Scan(&at)
		wakes = append(wakes, at)
	}
	rows.Close()
	// Monday 11:00 and 15:00 in Denver; in Berlin the 8th is a holiday, so the 9th at 10:00 there.
	if want := []string{"2026-12-07T18:00:00Z", "2026-12-07T22:00:00Z", "2026-12-09T09:00:00Z"}; !slices.Equal(wakes, want) {
		t.Errorf("the waits end at %v, want %v", wakes, want)
	}
	_, problems := e.Compile(ctx, e.DB(), e.Catalog(), base.FlowSpec{Name: "x", Object: "lead", Trigger: "made", Steps: []base.Step{{Do: "wait", Until: "TODAY() + 1", Open: true}}})
	if len(problems) != 1 {
		t.Errorf("open hours until a date: %v", problems)
	}
}

// A wait until a condition holds goes on when the record is saved to meet it, when an hour's
// look finds it met, or, at its limit, without it.
func TestAWaitEndsWhenItsConditionHolds(t *testing.T) {
	e := start(t)
	e.at("2026-12-07T15:00:00Z")
	flow := e.switched(t, base.FlowSpec{Name: "Until worked", Object: "lead", Trigger: "made", Steps: []base.Step{
		{Do: "wait", Holds: `ISPICKVAL(Status, "Working")`, Days: 3}, {Do: "tell", User: 2, Message: "{{LastName}}"}}})
	saved := must(e.Create(ctx, ana, "lead", map[string]any{"last_name": "Saved"}))(t)
	looked := must(e.Create(ctx, ana, "lead", map[string]any{"last_name": "Looked"}))(t)
	must(e.Create(ctx, ana, "lead", map[string]any{"last_name": "Never"}))(t)
	e.drain(t)
	if got := e.runStates(t, flow); got != "waiting:0 waiting:0 waiting:0" {
		t.Fatalf("the runs wait: %s", got)
	}
	ok(t, e.Update(ctx, ana, "lead", saved, map[string]any{"status": "Working"}, nil))
	e.drain(t)
	if _, err := e.DB().Exec(`UPDATE person SET status = 'Working' WHERE id = ?`, looked); err != nil {
		t.Fatal(err)
	}
	e.drain(t)
	if got := e.runStates(t, flow); got != "done:2 waiting:0 waiting:0" {
		t.Errorf("after a save: %s", got)
	}
	e.at("2026-12-07T16:01:00Z")
	e.drain(t)
	if got := e.runStates(t, flow); got != "done:2 done:2 waiting:0" {
		t.Errorf("after an hour: %s", got)
	}
	e.at("2026-12-10T15:01:00Z")
	e.drain(t)
	if got := e.runStates(t, flow); got != "done:2 done:2 done:2" {
		t.Errorf("after three days: %s", got)
	}
	var lines []string
	for _, r := range must(e.Runs(ctx, ana, flow, 0, 10))(t) {
		lines = append(lines, r.Steps[1].Did)
		if len(r.Steps) != 3 {
			t.Errorf("a run's lines: %+v", r.Steps)
		}
	}
	if want := []string{"It didn’t hold in time, so it went on", "It held, so it went on", "It held, so it went on"}; !slices.Equal(lines, want) {
		t.Errorf("the waits say %q", lines)
	}
	if e.count(t, `SELECT count(*) FROM notification WHERE user_id = 2 AND kind = 'flow'`) != 3 {
		t.Error("the step after the wait did not run each time")
	}
}

// An Ask may go to the owner's manager: a Manager sharing a team with the record's owner. With
// none, the run says so; and an Ask that holds a change asks the manager too.
func TestAnAskGoesToTheOwnersManager(t *testing.T) {
	e := start(t)
	e.at("2026-12-07T15:00:00Z")
	if _, err := e.DB().Exec(`INSERT INTO _user_role (user_id, role) VALUES (1, 'manager')`); err != nil {
		t.Fatal(err)
	}
	made := e.switched(t, base.FlowSpec{Name: "Big deals", Object: "opportunity", Trigger: "made", Steps: []base.Step{{Do: "ask", Manager: true, Message: "{{Name}}"}}})
	must(e.Create(ctx, ben, "opportunity", map[string]any{"name": "Seats", "close_date": "2027-01-31"}))(t)
	must(e.Create(ctx, cy, "opportunity", map[string]any{"name": "Ovens", "close_date": "2027-01-31"}))(t)
	e.drain(t)
	if asked := must(e.Approvals(ctx, ana))(t); len(asked) != 1 || asked[0].Request != "Seats" {
		t.Errorf("Ana, Ben's manager, is asked %+v", asked)
	}
	if got := e.runStates(t, made); got != "waiting:1 failed:0" {
		t.Errorf("the runs: %s", got)
	}
	if r := must(e.Runs(ctx, ana, made, 0, 1))(t)[0]; r.Error != "Cy Marsh has no Manager in a team of theirs to ask." {
		t.Errorf("the run with no manager says %q", r.Error)
	}
	ok(t, e.SwitchFlow(ctx, ana, made, false, 0))
	e.switched(t, base.FlowSpec{Name: "Discounts", Object: "opportunity", Trigger: "changed", Criteria: "ISCHANGED(Amount)", Steps: []base.Step{{Do: "ask", Manager: true, Message: "{{Name}} changed"}}})
	deal := must(e.Create(ctx, ben, "opportunity", map[string]any{"name": "Desks", "close_date": "2027-01-31", "amount": 5000}))(t)
	ok(t, e.Update(ctx, ben, "opportunity", deal, map[string]any{"amount": 4000}, nil))
	if asked := must(e.Approvals(ctx, ana))(t); len(asked) != 2 || asked[0].Request != "Desks changed" && asked[1].Request != "Desks changed" {
		t.Errorf("the held change asks %+v", asked)
	}
}

// An If with an Otherwise: the steps on its yes side run when it holds, those on its no side
// when it doesn't, and those after either way. One level only.
func TestAnIfWithAnOtherwise(t *testing.T) {
	e := start(t)
	e.at("2026-12-07T15:00:00Z")
	spec := base.FlowSpec{Name: "Sizes", Object: "opportunity", Trigger: "made", Steps: []base.Step{
		{Do: "branch", If: "Amount > 1000"},
		{Do: "set", On: "yes", Values: map[string]any{"next_step": "Big"}},
		{Do: "set", On: "no", Values: map[string]any{"next_step": "Small"}},
		{Do: "tell", User: 2, Message: "{{Name}}"},
	}}
	flow := e.switched(t, spec)
	big := must(e.Create(ctx, ana, "opportunity", map[string]any{"name": "Big", "amount": 500000, "close_date": "2027-01-31"}))(t)
	small := must(e.Create(ctx, ana, "opportunity", map[string]any{"name": "Small", "amount": 5000, "close_date": "2027-01-31"}))(t)
	e.drain(t)
	for id, want := range map[int64]string{big: "Big", small: "Small"} {
		if got := must(e.Get(ctx, ana, "opportunity", id, []string{"next_step"}))(t); got["next_step"] != want {
			t.Errorf("%s: %v", want, got)
		}
	}
	if got := e.runStates(t, flow); got != "done:4 done:4" || e.count(t, `SELECT count(*) FROM notification WHERE user_id = 2 AND kind = 'flow'`) != 2 {
		t.Errorf("the runs: %s", got)
	}
	tried := must(e.TryFlow(ctx, ana, spec, small))(t)
	if tried[0].Did != "It doesn’t hold: the Otherwise steps would run" || !strings.HasPrefix(tried[1].Did, "Skipped") || tried[2].Did != "Would set Next step" {
		t.Errorf("a try: %+v", tried)
	}
	_, problems := e.Compile(ctx, e.DB(), e.Catalog(), base.FlowSpec{Name: "x", Object: "opportunity", Trigger: "made", Steps: []base.Step{
		{Do: "set", On: "yes", Values: map[string]any{"next_step": "x"}}, {Do: "branch"}, {Do: "branch", If: "Amount > 1", On: "no"}}})
	if fmt.Sprint(problems) != "[{steps.0.on A step runs on one side of an If that comes before it.} {steps.1.if Say what the If asks of the record.} {steps.2.on An If inside an If isn’t offered: give the step its own Only if.}]" {
		t.Errorf("an If's refusals: %v", problems)
	}
}
