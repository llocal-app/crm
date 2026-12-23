package engine

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

// drain works every job that is due, as ticks would, until none is.
func (e *Engine) drain(t testing.TB) {
	t.Helper()
	for range 5000 {
		did, err := e.Work(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !did {
			return
		}
	}
	t.Fatal("the jobs never finished")
}

// at sets the engine's clock.
func (e *Engine) at(when string) {
	t, _ := time.Parse(base.Stamp, when)
	e.Now = func() time.Time { return t }
}

// switched saves a flow and switches it on.
func (e *Engine) switched(t testing.TB, spec base.FlowSpec) int64 {
	t.Helper()
	id := must(e.SaveFlow(ctx, ana, spec))(t)
	ok(t, e.SwitchFlow(ctx, ana, id, true, 0))
	return id
}

func (e *Engine) dbFile(t testing.TB) string {
	var file string
	if err := e.DB().QueryRow(`SELECT file FROM pragma_database_list WHERE name = 'main'`).Scan(&file); err != nil {
		t.Fatal(err)
	}
	return file
}

func (e *Engine) runStates(t testing.TB, flow int64) string {
	t.Helper()
	var states string
	e.DB().QueryRow(`SELECT coalesce(group_concat(r.state || ':' || r.step, ' '), '') FROM (SELECT r.* FROM flow_run r JOIN flow_version v ON v.id = r.flow_version_id WHERE r.outcome <> 'unmet' AND v.flow_id = ? ORDER BY r.id) r`, flow).Scan(&states)
	return states
}

// cases gives an engine the step the app adds to every new case: its conversation.
func (e *Engine) cases() *Engine {
	e.Before("case", func(ctx context.Context, tx *sql.Tx, ch *base.Change) error {
		if !ch.New {
			return nil
		}
		made, err := tx.ExecContext(ctx, `INSERT INTO conversation (kind, subject) VALUES ('case', '')`)
		ch.Columns["conversation_id"], _ = made.LastInsertId()
		return err
	})
	return e
}

var form = &base.Viewer{Admin: true, Roles: []string{"admin"}, Through: "form"}

// A job cut off in the middle of a slice is due again when its lease lapses and goes on
// from where its last slice got to; two workers at once never work one job twice; a job
// that fails backs off, gives up after five tries, is listed with its error, and Retry
// sets it going again.
func TestTheRunner(t *testing.T) {
	e := start(t)
	e.at("2026-12-05T15:00:00Z")
	var slices []int64
	e.Handle("count", func(_ context.Context, j *base.Job) error {
		slices = append(slices, j.Progress["n"])
		if j.Progress["n"]++; j.Progress["n"] == 4 {
			j.Done = true
		}
		return nil
	})
	ok(t, e.Queue(ctx, e.DB(), "count", "", e.Now()))
	must(e.Work(ctx))(t)
	must(e.Work(ctx))(t)
	// A worker takes the lease and the app stops in the middle of its slice.
	if _, err := e.DB().Exec(`UPDATE job SET lease_ends_at = '2026-12-05T15:05:00Z' WHERE kind = 'count'`); err != nil {
		t.Fatal(err)
	}
	if did := must(e.Work(ctx))(t); did {
		t.Fatal("a leased job was worked again before its lease lapsed")
	}
	e.at("2026-12-05T15:06:00Z")
	e.drain(t)
	if fmt.Sprint(slices) != "[0 1 2 3]" {
		t.Errorf("the slices began at %v", slices)
	}

	// Eight workers at once on two hundred jobs: each job is worked once.
	var mu sync.Mutex
	worked := map[string]int{}
	e.Handle("once", func(_ context.Context, j *base.Job) error {
		mu.Lock()
		worked[j.About]++
		mu.Unlock()
		j.Done = true
		return nil
	})
	for i := range 200 {
		ok(t, e.Queue(ctx, e.DB(), "once", fmt.Sprint(i), e.Now()))
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				if more, err := e.Work(ctx); err != nil {
					t.Error(err)
					return
				} else if !more {
					return
				}
			}
		}()
	}
	wg.Wait()
	for i := range 200 {
		if worked[fmt.Sprint(i)] != 1 {
			t.Fatalf("job %d was worked %d times", i, worked[fmt.Sprint(i)])
		}
	}

	e.Handle("broken", func(context.Context, *base.Job) error { return fmt.Errorf("The mailbox would not answer.") })
	ok(t, e.Queue(ctx, e.DB(), "broken", "", e.Now()))
	for try := 1; try <= 5; try++ {
		if !must(e.Work(ctx))(t) {
			t.Fatalf("try %d was not due", try)
		}
		var runAt string
		e.DB().QueryRow(`SELECT run_at FROM job WHERE kind = 'broken'`).Scan(&runAt)
		if at, _ := time.Parse(base.Stamp, runAt); try < 5 && at.Sub(e.Now()) != time.Duration(try*try)*time.Minute {
			t.Errorf("after try %d it waits until %s", try, runAt)
		}
		e.at(e.Now().Add(30 * time.Minute).Format(base.Stamp))
	}
	stuck := must(e.GaveUp(ctx, ana))(t)
	if len(stuck) != 1 || stuck[0].Error != "The mailbox would not answer." || stuck[0].Tries != 5 {
		t.Fatalf("what gave up: %+v", stuck)
	}
	e.Handle("broken", func(context.Context, *base.Job) error { panic("no letter") })
	ok(t, e.RetryJob(ctx, ana, stuck[0].ID))
	must(e.Work(ctx))(t)
	var crash string
	if e.DB().QueryRow(`SELECT error FROM job WHERE kind = 'broken' AND tries = 1`).Scan(&crash); crash != "it broke off: no letter" {
		t.Errorf("a crash is told as %q", crash)
	}
	refused(t, e.RetryJob(ctx, ana, stuck[0].ID), 404, "no such job")
	if state := must(e.WorkState(ctx, ana))(t); state.Due != 1 || state.GaveUp != 0 || state.ByItself {
		t.Errorf("the state of work: %+v", state)
	}
	if _, _, err := e.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if state := must(e.WorkState(ctx, ana))(t); !state.ByItself || *state.TickedAt != e.Stamp() {
		t.Errorf("after a tick: %+v", state)
	}
	// The schedule calls every fifteen minutes: a tick late by a few is still the schedule.
	ticked, now := e.Now(), e.Now
	t.Cleanup(func() { e.Now = now })
	for after, by := range map[time.Duration]bool{19 * time.Minute: true, 21 * time.Minute: false} {
		e.Now = func() time.Time { return ticked.Add(after) }
		if state := must(e.WorkState(ctx, ana))(t); state.ByItself != by {
			t.Errorf("%s after a tick, runs by itself is %v", after, state.ByItself)
		}
	}
}

// The example in docs/SCHEMA.md: a lead made from a form is given to someone in Sales in turn,
// skipping whoever is away; a task is made to call; three days on, if it is still not
// converted, the follow-up waits in the outbox. The wait is two rows, and outlives the app.
func TestALeadFollowedUpAfterThreeDays(t *testing.T) {
	e := start(t)
	e.at("2026-12-05T15:00:00Z")
	if _, err := e.DB().Exec(`INSERT INTO email_template (id, name, object_id, subject, body) VALUES (2, 'Lead follow-up', 6, 'Still interested, {{Lead.FirstName}}?', 'Hi {{FirstName}}, ...');
		INSERT INTO user_setting (user_id, is_away) VALUES (1, 1)`); err != nil {
		t.Fatal(err)
	}
	flow := e.switched(t, base.FlowSpec{Name: "New lead follow-up", Object: "lead", Trigger: "made", Criteria: "NOT(ISBLANK(Email))", Steps: []base.Step{
		{Do: "assign", Round: 1},
		{Do: "create", Object: "task", Values: map[string]any{"subject": "Call the new lead", "who_id": "=Id", "due_date": "=TODAY() + 1"}},
		{Do: "wait", Days: 3},
		{Do: "mail", Own: &MailStep{Template: 2}, If: "ISBLANK(ConvertedDate)"},
	}})
	sam := must(e.Create(ctx, form, "lead", map[string]any{"first_name": "Sam", "last_name": "Ito", "email": "sam@ito.example"}))(t)
	must(e.Create(ctx, form, "lead", map[string]any{"last_name": "No address"}))(t)
	if e.count(t, `SELECT count(*) FROM job WHERE kind = 'flow_run'`) != 1 {
		t.Fatal("the save did not queue its run in its own transaction")
	}
	e.at("2026-12-05T15:01:00Z")
	e.drain(t)
	got := must(e.Get(ctx, ana, "lead", sam, []string{"owner_id"}))(t)
	if got["owner_id"] != int64(2) {
		t.Errorf("the lead went to %v: Ana is away, so it is Ben's turn", got["owner_id"])
	}
	if e.count(t, `SELECT count(*) FROM field_history WHERE record_id = ? AND through = 'flow: New lead follow-up' AND changed_by IS NULL`, sam) != 1 {
		t.Error("the change of owner is not marked as the flow's")
	}
	if e.count(t, `SELECT count(*) FROM task t JOIN record r ON r.id = t.id WHERE t.who_id = ? AND t.due_date = '2026-12-06' AND r.owner_id = 2 AND r.created_through = 'flow: New lead follow-up'`, sam) != 1 {
		t.Error("no task to call, for Ben, due tomorrow")
	}
	if e.count(t, `SELECT count(*) FROM notification WHERE user_id = 2 AND kind = 'assigned' AND record_id = ?`, sam) != 1 {
		t.Error("Ben was not told the lead is his")
	}
	if states := e.runStates(t, flow); states != "waiting:3" {
		t.Fatalf("the run: %s", states)
	}
	var wake string
	e.DB().QueryRow(`SELECT run_at FROM job WHERE kind = 'flow_run'`).Scan(&wake)
	if wake != "2026-12-08T15:01:00Z" {
		t.Errorf("its job is due at %s", wake)
	}

	// The app sleeps and starts again: nothing was held in memory.
	again := reopen(t, e.dbFile(t))
	again.at("2026-12-07T15:00:00Z")
	again.drain(t)
	if again.count(t, `SELECT count(*) FROM outbox`) != 0 {
		t.Fatal("the mail went before the wait was over")
	}
	again.at("2026-12-08T15:05:00Z")
	again.drain(t)
	var to, subject, body string
	if err := again.DB().QueryRow(`SELECT to_addresses, subject, body FROM outbox WHERE purpose = 'flow' AND user_id = 2`).Scan(&to, &subject, &body); err != nil || to != `["sam@ito.example"]` || subject != "Still interested, Sam?" || body != "Hi Sam, ..." {
		t.Errorf("the outbox holds %s %q %q (%v)", to, subject, body, err)
	}
	if states := again.runStates(t, flow); states != "done:4" {
		t.Errorf("the run: %s", states)
	}

	// With Ana back, the turn after Ben's is hers.
	again.DB().Exec(`UPDATE user_setting SET is_away = 0`)
	next := must(again.Create(ctx, form, "lead", map[string]any{"last_name": "Next", "email": "next@ito.example"}))(t)
	again.drain(t)
	if got := must(again.Get(ctx, ana, "lead", next, []string{"owner_id"}))(t); got["owner_id"] != int64(1) {
		t.Errorf("the next lead went to %v", got["owner_id"])
	}
}

// Each trigger starts a run when it should and only then.
func TestEachTrigger(t *testing.T) {
	e := start(t).cases()
	e.at("2026-12-05T08:00:00Z")
	tell := []base.Step{{Do: "tell", User: 2, Message: "{{Name}}"}}
	made := e.switched(t, base.FlowSpec{Name: "Made", Object: "account", Trigger: "made", Steps: tell})
	changed := e.switched(t, base.FlowSpec{Name: "Changed", Object: "account", Trigger: "changed", Criteria: "ISCHANGED(Phone)", Steps: tell})
	either := e.switched(t, base.FlowSpec{Name: "Either", Object: "account", Trigger: "made_or_changed", Steps: tell})
	becomes := e.switched(t, base.FlowSpec{Name: "Becomes", Object: "lead", Trigger: "field_becomes", Detail: base.Detail{Field: "status", Value: "Working"}, Steps: tell})
	acme := must(e.Create(ctx, ana, "account", map[string]any{"name": "Acme"}))(t)
	ok(t, e.Update(ctx, ana, "account", acme, map[string]any{"website": "acme.example"}, nil))
	ok(t, e.Update(ctx, ana, "account", acme, map[string]any{"phone": "307-555-0100"}, nil))
	lead := must(e.Create(ctx, ana, "lead", map[string]any{"last_name": "Reyes"}))(t)
	ok(t, e.Update(ctx, ana, "lead", lead, map[string]any{"status": "Working"}, nil))
	ok(t, e.Update(ctx, ana, "lead", lead, map[string]any{"rating": "Hot"}, nil))
	e.drain(t)
	for flow, want := range map[int64]string{made: "done:1", changed: "done:1", either: "done:1 done:1 done:1", becomes: "done:1"} {
		if got := e.runStates(t, flow); got != want {
			t.Errorf("flow %d ran %q, want %q", flow, got, want)
		}
	}
	if e.count(t, `SELECT count(*) FROM notification WHERE user_id = 2 AND kind = 'flow' AND body = 'Acme'`) != 5 {
		t.Error("the messages, with their merge field, did not reach Ben")
	}

	// A date seven days away, at nine in the company's time zone; each record once a date.
	ok(t, e.SetCompany(ctx, ana, base.CompanySettings{Name: "Northwind", Currency: "USD", Zone: "America/Denver"}))
	soon := must(e.Create(ctx, ana, "opportunity", map[string]any{"name": "Soon", "close_date": "2026-12-12"}))(t)
	must(e.Create(ctx, ana, "opportunity", map[string]any{"name": "Later", "close_date": "2026-12-20"}))(t)
	near := e.switched(t, base.FlowSpec{Name: "Closing soon", Object: "opportunity", Trigger: "date_near", Detail: base.Detail{Field: "close_date", Days: 7, Hour: 9}, Steps: tell})
	e.at("2026-12-05T15:00:00Z") // 08:00 in Denver
	e.drain(t)
	if got := e.runStates(t, near); got != "" {
		t.Fatalf("it ran before nine: %s", got)
	}
	e.at("2026-12-05T16:30:00Z")
	e.drain(t)
	if got := e.runStates(t, near); got != "done:1" {
		t.Fatalf("at nine: %s", got)
	}
	// A date and time two days past: a case not touched for two days.
	waiting := must(e.Create(ctx, ana, "case", map[string]any{"subject": "Stuck"}))(t)
	e.DB().Exec(`UPDATE record SET updated_at = '2026-12-04T20:00:00Z' WHERE id = ?`, waiting) // the 4th in Denver
	left := e.switched(t, base.FlowSpec{Name: "Left", Object: "case", Trigger: "date_near", Detail: base.Detail{Field: "updated_at", Days: -2, Hour: 9}, Criteria: "NOT(IsClosed)", Steps: tell})
	// Its day started again from the beginning starts nothing twice.
	e.DB().Exec(`UPDATE job SET progress = '{}', run_at = ? WHERE kind = 'flow_clock'`, e.Stamp())
	e.drain(t)
	e.at("2026-12-06T17:00:00Z")
	e.drain(t)
	if got := e.runStates(t, near); got != "done:1" {
		t.Errorf("the next day: %s", got)
	}
	var once string
	e.DB().QueryRow(`SELECT once FROM flow_run WHERE record_id = ?`, soon).Scan(&once)
	if once != fmt.Sprintf("date:%d:%d:2026-12-12", near, soon) {
		t.Errorf("once is %s", once)
	}
	e.at("2026-12-06T17:30:00Z")
	e.drain(t)
	if got := e.runStates(t, left); got != "done:1" {
		t.Errorf("a case left waiting: %q", got)
	}
	// A time of day, about no record: once a day, and a missed day is not made up.
	morning := e.switched(t, base.FlowSpec{Name: "Morning", Trigger: "time_of_day", Detail: base.Detail{Hour: 7, Minute: 30}, Steps: []base.Step{{Do: "tell", User: 2, Message: "Good morning"}}})
	for _, now := range []string{"2026-12-07T14:31:00Z", "2026-12-07T20:00:00Z", "2026-12-10T15:00:00Z"} {
		e.at(now)
		e.drain(t)
	}
	if got := e.runStates(t, morning); got != "done:1 done:1" {
		t.Errorf("mornings: %q", got)
	}

	// A form comes in.
	if _, err := e.DB().Exec(`INSERT INTO form (id, name, slug, object_id) VALUES (1, 'Contact us', 'contact', 6)`); err != nil {
		t.Fatal(err)
	}
	sent := e.switched(t, base.FlowSpec{Name: "From the form", Object: "lead", Trigger: "form", Detail: base.Detail{Own: &FormStart{Form: 1}}, Criteria: "NOT(ISBLANK(Email))", Steps: tell})
	ok(t, e.Atomic(ctx, form, func(ctx context.Context, _ *sql.Tx) error {
		id, err := e.Create(ctx, form, "lead", map[string]any{"last_name": "Web", "email": "web@example.com"})
		if err == nil {
			err = e.Submitted(ctx, 1, id)
		}
		return err
	}))
	e.drain(t)
	if got := e.runStates(t, sent); got != "done:1" {
		t.Errorf("a form: %q", got)
	}
	_, err := e.SaveFlow(ctx, ana, base.FlowSpec{Name: "Mail", Object: "case", Trigger: "mail_on_case", Steps: tell})
	refused(t, err, 400, "once a support mailbox is connected")
}

// What each step does, and what a failed one says.
func TestEachStep(t *testing.T) {
	e := start(t)
	e.DB().Exec(`INSERT INTO email_template (id, name, object_id, subject, body) VALUES (3, 'Deal note', 8, '{{Name}}', '')`)
	e.at("2026-12-05T15:00:00Z")
	flow := e.switched(t, base.FlowSpec{Name: "Big deals", Object: "opportunity", Trigger: "made", Criteria: "Amount > 1000", Steps: []base.Step{
		{Do: "set", Values: map[string]any{"next_step": "Call them", "amount": "=Amount * 2", "probability": "=0.5"}},
		{Do: "create", Object: "task", Values: map[string]any{"subject": `="About " & Name`, "what_id": "=Id"}},
		{Do: "tell", Team: 1, Message: "{{Name}} is worth {{Amount}}"},
		{Do: "tell", Role: "manager", Message: "Look"},
		{Do: "tell", Owner: true, Message: "Yours"},
		{Do: "assign", Team: 2, If: "Amount > 1000000"},
		{Do: "wait", Until: "CloseDate - 30"},
		{Do: "mail", Own: &MailStep{Template: 3, To: "NextStep"}},
	}})
	deal := must(e.Create(ctx, ben, "opportunity", map[string]any{"name": "Seats", "amount": 468000, "close_date": "2027-01-31"}))(t)
	e.drain(t)
	got := must(e.Get(ctx, ana, "opportunity", deal, []string{"next_step", "amount", "probability", "owner_id", "owner_team_id"}))(t)
	if got["next_step"] != "Call them" || got["amount"] != int64(936000) || fmt.Sprint(got["probability"]) != "50" || got["owner_id"] != int64(2) || got["owner_team_id"] != nil {
		t.Errorf("the deal after the flow: %v", got)
	}
	if e.count(t, `SELECT count(*) FROM task t JOIN record r ON r.id = t.id WHERE t.subject = 'About Seats' AND t.what_id = ? AND r.owner_id = 2`, deal) != 1 {
		t.Error("the task, given to the deal's owner")
	}
	// Team 1 is Ana and Ben; the managers are nobody here; the owner is Ben.
	if n := e.count(t, `SELECT count(*) FROM notification WHERE kind = 'flow' AND body = 'Seats is worth $9,360'`); n != 2 {
		t.Errorf("the team was told %d times", n)
	}
	if e.count(t, `SELECT count(*) FROM notification WHERE kind = 'flow' AND body = 'Yours' AND user_id = 2`) != 1 {
		t.Error("the owner was not told")
	}
	run := must(e.Runs(ctx, ana, flow, 0, 10))(t)[0]
	if run.State != "waiting" || run.Next != 7 || *run.WakeAt != "2027-01-01T07:00:00Z" && *run.WakeAt != "2027-01-01T00:00:00Z" {
		t.Fatalf("the run: %+v", run)
	}
	if run.Steps[5].Did != "Skipped: its condition wasn’t met." || run.Steps[1].Object != "task" || run.Steps[1].Name != "About Seats" {
		t.Errorf("its steps: %+v", run.Steps)
	}
	// Its next step is no address, so the step fails, in words.
	e.at("2027-01-02T00:00:00Z")
	e.drain(t)
	run = *must(e.Run(ctx, ana, run.ID))(t)
	if run.State != "failed" || run.Error != "The opportunity has no email address to send Deal note to." || run.Next != 7 || !run.CanRetry {
		t.Fatalf("the failed run: %+v", run)
	}
	if e.count(t, `SELECT count(*) FROM notification WHERE user_id = 1 AND kind = 'flow' AND body LIKE '{"flow":%"Big deals"%"failed","step":8,%'`) != 1 {
		t.Error("the Admin was not told the run failed")
	}
	if list := must(e.Flows(ctx, ana, 0))(t); !strings.Contains(fmt.Sprintf("%+v", list), "Big deals") {
		t.Errorf("flows: %+v", list)
	}
	ok(t, e.RetryRun(ctx, ana, run.ID))
	e.drain(t)
	if run = *must(e.Run(ctx, ana, run.ID))(t); run.State != "failed" || len(run.Steps) != 9 {
		t.Errorf("tried again, it failed again at the same step: %+v", run)
	}
	refused(t, e.RetryRun(ctx, ana, 99999), 404, "no such run")
}

// A task step makes a task tied to the record that started the flow, for its owner, the
// owner's manager (a Manager who shares a team with them), a person or a team, due some days on.
func TestATaskStep(t *testing.T) {
	e := start(t)
	e.DB().Exec(`INSERT INTO _user_role (user_id, role) VALUES (1, 'manager')`)
	e.at("2026-12-05T15:00:00Z")
	e.switched(t, base.FlowSpec{Name: "Big deal tasks", Object: "opportunity", Trigger: "made", Steps: []base.Step{
		{Do: "task", Owner: true, Message: "Call about {{Name}}", Days: 2},
		{Do: "task", Manager: true, Message: "Look at {{Name}}"},
		{Do: "task", Round: 2, Message: "Ready {{Name}}"},
	}})
	deal := must(e.Create(ctx, ben, "opportunity", map[string]any{"name": "Seats", "amount": 468000, "close_date": "2027-01-31"}))(t)
	e.drain(t)
	for _, want := range []string{
		`t.subject = 'Call about Seats' AND t.due_date = '2026-12-07' AND r.owner_id = 2`,
		`t.subject = 'Look at Seats' AND t.due_date = '2026-12-05' AND r.owner_id = 1`,
		`t.subject = 'Ready Seats' AND r.owner_id = 3`,
	} {
		if e.count(t, `SELECT count(*) FROM task t JOIN record r ON r.id = t.id WHERE t.what_id = ? AND `+want, deal) != 1 {
			t.Errorf("no task where %s", want)
		}
	}
	lead := must(e.Create(ctx, ana, "lead", map[string]any{"last_name": "Reyes", "company": "Acme"}))(t)
	e.switched(t, base.FlowSpec{Name: "New lead task", Object: "lead", Trigger: "made", Steps: []base.Step{{Do: "task", Owner: true, Message: "Ring {{LastName}}"}}})
	lead2 := must(e.Create(ctx, ben, "lead", map[string]any{"last_name": "Okafor", "company": "Wren"}))(t)
	e.drain(t)
	if e.count(t, `SELECT count(*) FROM task WHERE subject = 'Ring Okafor' AND who_id = ?`, lead2) != 1 || e.count(t, `SELECT count(*) FROM task WHERE who_id = ?`, lead) != 0 {
		t.Error("a lead's task is with the lead")
	}
	_, problems := e.Compile(ctx, e.DB(), e.Catalog(), base.FlowSpec{Name: "x", Object: "opportunity", Trigger: "made", Steps: []base.Step{{Do: "task", Role: "sales", Message: ""}}})
	if fmt.Sprint(problems) != "[{steps.0 A task is for one person, the record's owner, their manager or a team's members in turn.} {steps.0.message Say what the task is.}]" {
		t.Errorf("a task's refusals: %v", problems)
	}
}

// While a record waits for an approval nobody changes it, in any way; the approver alone
// answers, the answer goes on its history and to the asker, and the run goes on down the
// step for that answer.
func TestApprovals(t *testing.T) {
	e := start(t)
	e.at("2026-12-05T15:00:00Z")
	flow := e.switched(t, base.FlowSpec{Name: "Discounts", Object: "opportunity", Trigger: "changed", Criteria: "ISCHANGED(Amount) && Amount < PRIORVALUE(Amount)", Steps: []base.Step{
		{Do: "ask", User: 3, Message: "{{Name}} goes down to {{Amount}}"},
		{Do: "set", On: "approved", Values: map[string]any{"next_step": "Approved"}},
		{Do: "set", On: "rejected", Values: map[string]any{"next_step": "Rejected"}},
	}})
	deal := must(e.Create(ctx, ana, "opportunity", map[string]any{"name": "Seats", "amount": 500000, "close_date": "2027-01-31"}))(t)
	// The Ask holds the change that set it off: the deal keeps its amount until Cy answers.
	ok(t, e.Update(ctx, ana, "opportunity", deal, map[string]any{"amount": 400000}, nil))
	e.drain(t)
	if got := must(e.Get(ctx, ana, "opportunity", deal, []string{"amount"}))(t); fmt.Sprint(got["amount"]) != "500000" {
		t.Errorf("while it waits, the amount is %v", got["amount"])
	}
	refused(t, e.Update(ctx, ana, "opportunity", deal, map[string]any{"name": "Mine"}, nil), 400, "This opportunity waits for Cy Marsh to approve it")
	for what, err := range map[string]error{
		"deleted":   e.Delete(ctx, ana, "opportunity", deal),
		"in bulk":   e.Bulk(ctx, ana, "opportunity", []int64{deal}, map[string]any{"name": "x"}, false),
		"merged":    e.Merge(ctx, ana, "opportunity", deal, must(e.Create(ctx, ana, "opportunity", map[string]any{"name": "Other", "close_date": "2027-01-31"}))(t), nil),
		"by a flow": e.Update(ctx, base.FlowViewer("Another"), "opportunity", deal, map[string]any{"name": "x"}, nil),
	} {
		if refusal, is := err.(*base.Error); !is || !strings.Contains(refusal.Error(), "waits for Cy Marsh") {
			t.Errorf("%s while waiting: %v", what, err)
		}
	}
	if waiting := must(e.Approvals(ctx, ben))(t); len(waiting) != 0 {
		t.Errorf("Ben's list: %+v", waiting)
	}
	refused(t, e.Decide(ctx, ben, 1, true, "mine"), 404, "no such approval")
	waiting := must(e.Approvals(ctx, cy))(t)
	if len(waiting) != 1 || waiting[0].Request != "Seats goes down to $4,000" || *waiting[0].ByName != "Ana Ortiz" || *waiting[0].Flow != "Discounts" || waiting[0].Name != "" {
		t.Fatalf("Cy's list: %+v", waiting) // the deal is Ana's and private: Cy may not read its name
	}
	if waiting[0].Changed != nil || waiting[0].Figure != nil {
		t.Errorf("Cy may not read the deal, and is shown its change: %+v", waiting[0])
	}
	// What is being approved, to whoever may read the record: the change that asked, and its money.
	asked := must(e.Pending(ctx, ana, "opportunity", deal))(t)
	if was := asked.Changed["amount"]; asked.Name != "Seats" || len(asked.Changed) != 1 || fmt.Sprint(was) != "[500000 400000]" || asked.FigureField != "amount" || fmt.Sprint(asked.Figure) != "500000" {
		t.Errorf("what Ana sees waits: %+v", asked)
	}
	if e.count(t, `SELECT count(*) FROM notification WHERE user_id = 3 AND kind = 'approval'`) != 1 {
		t.Error("Cy's bell was not told")
	}
	ok(t, e.Decide(ctx, cy, waiting[0].ID, true, "Fine this once"))
	refused(t, e.Decide(ctx, cy, waiting[0].ID, false, ""), 409, "answered already")
	e.drain(t)
	if got := must(e.Get(ctx, ana, "opportunity", deal, []string{"next_step", "amount"}))(t); got["next_step"] != "Approved" || fmt.Sprint(got["amount"]) != "400000" {
		t.Errorf("after the yes, the change is made and the flow goes on: %v", got)
	}
	if e.count(t, `SELECT count(*) FROM field_history WHERE record_id = ? AND event = 'approval' AND old_value = 'approved' AND new_value = 'Fine this once' AND changed_by = 3`, deal) != 1 {
		t.Error("the answer is not on the record's history")
	}
	if e.count(t, `SELECT count(*) FROM notification WHERE user_id = 1 AND kind = 'approval' AND body = 'Cy Marsh approved it. Fine this once'`) != 1 {
		t.Error("the asker was not told the answer")
	}
	steps := must(e.Run(ctx, ana, 1))(t).Steps
	if len(steps) != 4 || steps[1].Answer != "approved" || steps[3].Did != "Skipped: only if declined." {
		t.Errorf("the run's steps: %+v", steps)
	}
	ok(t, e.Update(ctx, ana, "opportunity", deal, map[string]any{"amount": 300000}, nil))
	e.drain(t)
	ok(t, e.Decide(ctx, ana, must(e.Approvals(ctx, cy))(t)[0].ID, false, "")) // an Admin answers any, so none waits on someone gone
	e.drain(t)
	if got := must(e.Get(ctx, ana, "opportunity", deal, []string{"next_step", "amount"}))(t); got["next_step"] != "Rejected" || fmt.Sprint(got["amount"]) != "400000" {
		t.Errorf("after the no, the record stays as it was: %v", got)
	}
	if got := e.runStates(t, flow); got != "done:3 done:3" {
		t.Errorf("the runs: %s", got)
	}
}

// A flow's own writes do not start it again, and flows starting flows stop five deep.
func TestFlowsStartingFlowsStop(t *testing.T) {
	e := start(t)
	e.at("2026-12-05T15:00:00Z")
	for i := 1; i <= 8; i++ {
		must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: fmt.Sprint("F", i), Type: "text"}))(t)
	}
	var chain []int64
	for i := 1; i <= 7; i++ {
		chain = append(chain, e.switched(t, base.FlowSpec{Name: fmt.Sprint("Chain ", i), Object: "account", Trigger: "changed", Criteria: fmt.Sprintf("ISCHANGED(f%d__c)", i),
			Steps: []base.Step{{Do: "set", Values: map[string]any{fmt.Sprintf("f%d__c", i+1): "x", "description": "=Description & \"!\""}}}}))
	}
	acme := must(e.Create(ctx, ana, "account", map[string]any{"name": "Acme"}))(t)
	ok(t, e.Update(ctx, ana, "account", acme, map[string]any{"f1__c": "go"}, nil))
	e.drain(t)
	got := must(e.Get(ctx, ana, "account", acme, []string{"f7__c", "f8__c", "description"}))(t)
	if got["f7__c"] != "x" || got["f8__c"] != nil || got["description"] != "!!!!!!" {
		t.Errorf("the chain ran to %v", got)
	}
	if e.count(t, `SELECT max(depth) FROM flow_run`) != 5 || e.runStates(t, chain[6]) != "" {
		t.Error("a sixth flow deep was started")
	}
	if steps := must(e.Runs(ctx, ana, chain[5], 0, 1))(t)[0].Steps; !strings.Contains(steps[0].Did, "Did not start Chain 7: flows start flows five deep at most") {
		t.Errorf("the sixth's step: %+v", steps)
	}
	// Two flows that start each other stop too, and one that changes what starts it starts once.
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Ping", Type: "text"}))(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Pong", Type: "text"}))(t)
	e.switched(t, base.FlowSpec{Name: "Ping", Object: "account", Trigger: "changed", Criteria: "ISCHANGED(ping__c)", Steps: []base.Step{{Do: "set", Values: map[string]any{"pong__c": `=Ping__c & "."`}}}})
	e.switched(t, base.FlowSpec{Name: "Pong", Object: "account", Trigger: "changed", Criteria: "ISCHANGED(pong__c)", Steps: []base.Step{{Do: "set", Values: map[string]any{"ping__c": `=Pong__c & "."`}}}})
	self := e.switched(t, base.FlowSpec{Name: "Self", Object: "account", Trigger: "changed", Criteria: "ISCHANGED(Phone)", Steps: []base.Step{{Do: "set", Values: map[string]any{"phone": "=Phone & \"0\""}}}})
	before := e.count(t, `SELECT count(*) FROM flow_run WHERE outcome <> 'unmet'`)
	ok(t, e.Update(ctx, ana, "account", acme, map[string]any{"ping__c": "a", "phone": "1"}, nil))
	e.drain(t)
	if n := e.count(t, `SELECT count(*) FROM flow_run WHERE outcome <> 'unmet'`) - before; n != 7 {
		t.Errorf("a loop made %d runs: Ping and Pong six, Self one", n)
	}
	if e.runStates(t, self) != "done:1" {
		t.Error("a flow's own write started it again")
	}
}

// A run is started in the save's transaction and each step commits with the run moved past
// it, so a crash between the save and the job, or between two steps, does nothing twice and
// leaves nothing out.
func TestExactlyOnceAcrossACrash(t *testing.T) {
	e := start(t)
	e.at("2026-12-05T15:00:00Z")
	e.switched(t, base.FlowSpec{Name: "Twice", Object: "account", Trigger: "made", Steps: []base.Step{
		{Do: "create", Object: "task", Values: map[string]any{"subject": "First", "what_id": "=Id"}},
		{Do: "create", Object: "task", Values: map[string]any{"subject": "Second", "what_id": "=Id"}},
		{Do: "tell", User: 2, Message: "Done"},
	}})
	must(e.Create(ctx, ana, "account", map[string]any{"name": "Acme"}))(t)
	// The app stops before any job is worked; started again, the run is there and done once.
	again := reopen(t, e.dbFile(t))
	again.at("2026-12-05T15:00:00Z")
	again.drain(t)
	again.drain(t)
	if again.count(t, `SELECT count(*) FROM task`) != 2 || again.count(t, `SELECT count(*) FROM notification WHERE body = 'Done'`) != 1 {
		t.Fatal("the run after a restart did not do each step once")
	}
	// Now a crash after the first step: the lease is held, the slice never ends.
	must(again.Create(ctx, ana, "account", map[string]any{"name": "Globex"}))(t)
	if _, err := again.DB().Exec(`UPDATE job SET lease_ends_at = '2026-12-05T15:05:00Z' WHERE kind = 'flow_run'`); err != nil {
		t.Fatal(err)
	}
	r, err := again.LoadRun(ctx, again.DB(), 2)
	if err != nil {
		t.Fatal(err)
	}
	must(again.DoStep(ctx, r))(t)
	third := reopen(t, again.dbFile(t))
	third.at("2026-12-05T15:06:00Z")
	third.drain(t)
	if third.count(t, `SELECT count(*) FROM task`) != 4 || third.count(t, `SELECT count(*) FROM notification WHERE body = 'Done'`) != 2 {
		t.Errorf("after a crash between steps: %d tasks", third.count(t, `SELECT count(*) FROM task`))
	}
}

// A call outside is made to public addresses only, signed with a secret the Admin saw once.
func TestCallingOut(t *testing.T) {
	e := start(t)
	e.at("2026-12-05T15:00:00Z")
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e.Data = root
	var got *http.Request
	var body []byte
	far := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, body = r, must(io.ReadAll(r.Body))(t)
		w.WriteHeader(204)
	}))
	defer far.Close()
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("a signed delivery followed a redirect to another host: %s", r.Header.Get("X-CRM-Signature"))
	}))
	defer elsewhere.Close()
	away := httptest.NewServer(http.RedirectHandler(elsewhere.URL+"/crm", http.StatusTemporaryRedirect))
	defer away.Close()
	// In the test the far server, the one that redirects and the one it redirects to stand for
	// public addresses.
	port := func(s *httptest.Server) uint16 {
		return netip.MustParseAddrPort(strings.TrimPrefix(s.URL, "http://")).Port()
	}
	e.Outside = func(ap netip.AddrPort) bool {
		return base.PublicAddress(ap) || ap.Port() == port(far) || ap.Port() == port(away) || ap.Port() == port(elsewhere)
	}

	hook, secret := func() (int64, string) {
		id, secret, err := e.SaveWebhook(ctx, ana, "Billing", far.URL+"/crm")
		ok(t, err)
		return id, secret
	}()
	if len(secret) != 64 || e.count(t, `SELECT count(*) FROM webhook WHERE instr(secret, ?) > 0`, secret) != 0 {
		t.Fatal("the secret is kept in the clear")
	}
	if listed, _ := json.Marshal(must(e.Webhooks(ctx, ana))(t)); strings.Contains(string(listed), secret) || strings.Contains(string(listed), "/crm") {
		t.Fatalf("the secret, or the whole address, is given out again: %s", listed)
	}
	flow := e.switched(t, base.FlowSpec{Name: "Tell billing", Object: "account", Trigger: "made", Steps: []base.Step{{Do: "call", Webhook: hook}}})
	must(e.Create(ctx, ana, "account", map[string]any{"name": "Acme"}))(t)
	e.drain(t)
	if got == nil {
		t.Fatal("nothing was called")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(got.Header.Get("X-CRM-Timestamp") + "." + string(body)))
	if got.Header.Get("X-CRM-Signature") != "sha256="+hex.EncodeToString(mac.Sum(nil)) || !strings.Contains(string(body), `"name":"Acme"`) || got.Header.Get("X-CRM-Delivery") != "1.0" {
		t.Errorf("the call: %v %s", got.Header, body)
	}
	if run := must(e.Runs(ctx, ana, flow, 0, 1))(t)[0]; run.State != "done" || run.Steps[0].Did != "Called Billing: it answered 204" {
		t.Errorf("the run: %+v", run)
	}
	if h := must(e.Webhooks(ctx, ana))(t)[0]; h.UsedBy != 1 || h.CalledAt == "" || h.CallError != "" {
		t.Errorf("the address does not say it is used and was called: %+v", h)
	}

	// A redirect to another host, which could replay the signed delivery here, and a name that
	// resolves to a private address only once saved.
	redirect, _ := func() (int64, string) {
		id, s, err := e.SaveWebhook(ctx, ana, "Away", away.URL)
		ok(t, err)
		return id, s
	}()
	e.switched(t, base.FlowSpec{ID: flow, Name: "Tell billing", Object: "account", Trigger: "made", Steps: []base.Step{{Do: "call", Webhook: redirect}}})
	must(e.Create(ctx, ana, "account", map[string]any{"name": "Globex"}))(t)
	e.drain(t)
	if run := must(e.Runs(ctx, ana, flow, 0, 1))(t)[0]; run.State != "failed" || run.Error != "Away: It redirected to 127.0.0.1: give the address it ends at." {
		t.Errorf("a redirect to another host: %+v", run)
	}
	for _, h := range must(e.Webhooks(ctx, ana))(t) {
		if h.Name == "Away" && (h.UsedBy != 1 || !strings.Contains(h.CallError, "redirected")) || h.Name == "Billing" && h.UsedBy != 0 {
			t.Errorf("after the flow moved to Away: %+v", h)
		}
	}
	e.Outside = base.PublicAddress
	must(e.Create(ctx, ana, "account", map[string]any{"name": "Initech"}))(t)
	e.drain(t)
	e.switched(t, base.FlowSpec{ID: flow, Name: "Tell billing", Object: "account", Trigger: "made", Steps: []base.Step{{Do: "call", Webhook: hook}}})
	must(e.Create(ctx, ana, "account", map[string]any{"name": "Umbrella"}))(t)
	e.drain(t)
	if run := must(e.Runs(ctx, ana, flow, 0, 1))(t)[0]; run.State != "failed" || !strings.Contains(run.Error, "not a public one") {
		t.Errorf("an address that became private: %+v", run)
	}
	for _, private := range []string{"http://localhost/", "http://127.0.0.1:8080/", "http://10.1.2.3/", "http://169.254.169.254/latest", "http://0.0.0.0/", "http://[::1]/",
		"http://[::ffff:127.0.0.1]/", "http://[::ffff:a01:203]/", "http://[fe80::1]/", "http://[fd00::1]/", "http://[64:ff9b::7f00:1]/", "http://[::7f00:1]/", "http://[::ffff:0:7f00:1]/", "http://[100::1]/", "http://100.64.0.1/", "ftp://example.com/", "https://u:p@example.com/"} {
		if _, _, err := e.SaveWebhook(ctx, ana, private, private); err == nil {
			t.Errorf("%s was kept as an address to call", private)
		}
	}
	ok(t, e.RemoveWebhook(ctx, ana, hook))
	if e.count(t, `SELECT length(secret) FROM webhook WHERE id = ?`, hook) != 0 {
		t.Error("a removed address keeps its secret")
	}
}

// Setup's checks when a flow is saved: each sentence against where it is.
func TestAFlowIsCheckedWhenSaved(t *testing.T) {
	e := start(t)
	_, err := e.SaveFlow(ctx, ana, base.FlowSpec{Name: "Bad", Object: "lead", Trigger: "made", Criteria: "Emial = 'x'", Steps: []base.Step{
		{Do: "set", Values: map[string]any{"status": "Gone", "nope": 1}},
		{Do: "tell", Message: "hi"},
		{Do: "wait", If: "ISCHANGED(Email)", Days: 1},
		{Do: "fly"},
	}})
	refusal, _ := err.(*base.Error)
	if refusal == nil {
		t.Fatal("a bad flow was saved")
	}
	var at []string
	for _, f := range refusal.Fields {
		at = append(at, f.Field)
	}
	if fmt.Sprint(at) != "[criteria:1 steps.0.values.nope steps.0.values.status steps.1 steps.2.if:1 steps.3.do]" && fmt.Sprint(at) != "[criteria:1 steps.0.values.status steps.0.values.nope steps.1 steps.2.if:1 steps.3.do]" {
		t.Errorf("the problems are about %v: %v", at, refusal)
	}
	id := must(e.SaveFlow(ctx, ana, base.FlowSpec{Name: "Good", Object: "lead", Trigger: "made", Steps: []base.Step{{Do: "wait", Days: 1}}}))(t)
	_, err = e.SaveFlow(ctx, ana, base.FlowSpec{ID: id, Name: "Good", Object: "case", Trigger: "made", Steps: []base.Step{{Do: "wait", Days: 1}}})
	refused(t, err, 400, "A flow's object can't change")
	must(e.SaveFlow(ctx, ana, base.FlowSpec{ID: id, Name: "Good", Object: "lead", Trigger: "made", Steps: []base.Step{{Do: "wait", Days: 2}}}))(t)
	f := must(e.Flow(ctx, ana, id))(t)
	if f.On || f.Live != nil || f.Latest != 2 || len(f.Versions) != 2 || f.Versions[0].Steps[0].Days != 2 {
		t.Errorf("a flow saved twice: %+v", f)
	}
	ok(t, e.SwitchFlow(ctx, ana, id, true, 1))
	must(e.SaveFlow(ctx, ana, base.FlowSpec{ID: id, Name: "Good", Object: "lead", Trigger: "made", Steps: []base.Step{{Do: "wait", Days: 3}}}))(t)
	if f = must(e.Flow(ctx, ana, id))(t); !f.On || *f.Live != 1 || f.Latest != 3 {
		t.Errorf("an edit of a flow that runs: %+v", f)
	}
}

// The ready-made flows are there, switched off; those that hand records round wait for a team.
func TestTheReadyMadeFlows(t *testing.T) {
	e := start(t).cases()
	flows := must(e.Flows(ctx, ana, 0))(t)
	if len(flows) != 12 {
		t.Fatalf("ready-made: %+v", flows)
	}
	for _, f := range flows {
		one := must(e.Flow(ctx, ana, f.ID))(t)
		// Those that hand records round wait for a team; Slack's alerts, for a channel.
		round := *f.Template == "lead_assignment" || *f.Template == "case_assignment" || strings.HasPrefix(*f.Template, "slack_")
		if f.On || round != (len(one.Versions[0].Problems) > 0) {
			t.Errorf("%s: on %v, problems %v", f.Name, f.On, one.Versions[0].Problems)
		}
	}
	refused(t, e.SwitchFlow(ctx, ana, 1, true, 0), 400, "Say whom")
	e.at("2026-12-05T15:00:00Z")
	ok(t, e.SwitchFlow(ctx, ana, 6, true, 0))
	ok(t, e.SwitchFlow(ctx, ana, 3, true, 0))
	deal := must(e.Create(ctx, ben, "opportunity", map[string]any{"name": "Seats", "close_date": "2027-01-31"}))(t)
	ok(t, e.Update(ctx, ben, "opportunity", deal, map[string]any{"stage_id": "Qualification"}, nil))
	dana := must(e.Create(ctx, ana, "contact", map[string]any{"last_name": "Reyes", "email": "dana@acme.example"}))(t)
	must(e.Create(ctx, ana, "case", map[string]any{"subject": "Cannot export", "contact_id": dana}))(t)
	e.drain(t)
	if e.count(t, `SELECT count(*) FROM task t JOIN record r ON r.id = t.id WHERE t.subject = 'Follow up: Qualification' AND r.owner_id = 2 AND t.due_date = '2026-12-07'`) != 1 {
		t.Error("no task on the stage change")
	}
	// Mail about a case is a reply on it, which with no mailbox connected is kept on the case
	// and shown on the customer's page.
	if e.count(t, `SELECT count(*) FROM item i JOIN support_case s ON s.conversation_id = i.conversation_id WHERE s.number = '00000001' AND i.direction = 'out'
		AND i.is_public = 1 AND i.created_through = 'flow: Reply to a new case' AND i.body LIKE 'Hello,%case 00000001%'`) != 1 {
		t.Error("no reply to the new case")
	}
}

// A dry run says what each step would do, and does nothing; a run's steps name a record only
// to whoever may read it; runs are trimmed 90 days after they end.
func TestTryRunsAndTrim(t *testing.T) {
	e := start(t)
	e.at("2026-12-05T15:00:00Z")
	deal := must(e.Create(ctx, ana, "opportunity", map[string]any{"name": "Secret deal", "amount": 500000, "close_date": "2027-01-31"}))(t)
	spec := base.FlowSpec{Name: "Try", Object: "opportunity", Trigger: "made", Criteria: "Amount > 1000", Steps: []base.Step{
		{Do: "set", Values: map[string]any{"next_step": "x"}}, {Do: "assign", Round: 1}, {Do: "wait", Days: 2}, {Do: "ask", Team: 1, Message: "?"},
		{Do: "create", Object: "task", Values: map[string]any{"subject": "y", "what_id": "=Id"}, On: "approved"},
	}}
	tried := must(e.TryFlow(ctx, ana, spec, deal))(t)
	said := ""
	for _, d := range tried {
		said += d.Did + "|"
	}
	if said != "Would set Next step|Would give it to Ana Ortiz, whose turn it was|Would wait until 2026-12-07T15:00:00Z|Would ask someone in Sales to approve, and wait|Would make a task|" {
		t.Errorf("the dry run said %s", said)
	}
	if e.count(t, `SELECT count(*) FROM approval`)+e.count(t, `SELECT count(*) FROM task`)+e.count(t, `SELECT count(*) FROM flow_run`) != 0 {
		t.Error("the dry run wrote")
	}
	_, err := e.TryFlow(ctx, ana, spec, 99999)
	refused(t, err, 404, "no such opportunity")

	flow := e.switched(t, base.FlowSpec{Name: "Made", Object: "opportunity", Trigger: "made", Steps: []base.Step{{Do: "create", Object: "task", Values: map[string]any{"subject": "Private", "what_id": "=Id", "owner_id": 1}}}})
	must(e.Create(ctx, ana, "opportunity", map[string]any{"name": "Ana's own", "close_date": "2027-01-31"}))(t)
	e.drain(t)
	for v, want := range map[*base.Viewer]string{ana: "Ana's own", cy: ""} {
		runs, err := e.RunsOf(ctx, v, base.RunsSQL+` WHERE v.flow_id = ?`, flow)
		ok(t, err)
		// The task it made is everyone's to read; the deal is Ana's.
		if runs[0].Name != want || runs[0].Steps[0].Record == 0 || runs[0].Steps[0].Name != "Private" {
			t.Errorf("%s reads the run as %+v", v.Name, runs[0])
		}
	}
	e.at("2027-03-10T15:00:00Z")
	e.drain(t)
	if e.count(t, `SELECT count(*) FROM flow_run`) != 0 {
		t.Error("a run that ended 95 days ago is kept")
	}
}

// A change that changed nothing is not kept in the audit; one that changed something is.
func TestTheAuditKeepsOnlyRealChanges(t *testing.T) {
	for _, c := range []struct {
		op, detail string
		same       bool
	}{
		{"changed", `{"was":{"rights":{"sales":{"read":true}}},"now":{"rights":{"sales":{"read":true}}}}`, true},
		{"changed", `{"was":{"label":"Region"},"now":{"label":"Area"}}`, false},
		{"made", `{"was":null,"now":null}`, false},
		{"changed", `{}`, false},
	} {
		if base.Unchanged(c.op, []byte(c.detail)) != c.same {
			t.Errorf("%s %s: unchanged is %v", c.op, c.detail, !c.same)
		}
	}
}

// Ben's template, sent by Ana's flow, which merges as its Admin. Ben changes it afterwards: his
// new words go, but a merge field Ana never saw (one of a field hidden from him) is left out,
// until an Admin saves the flow again and so takes it on.
func TestATemplateChangedUnderAFlow(t *testing.T) {
	e := start(t)
	e.at("2026-12-05T15:00:00Z")
	welcome := EmailTemplate{Name: "Welcome", Object: "lead", Subject: "Welcome", Body: "Hello {{FirstName}}."}
	welcome.ID = must(e.SaveTemplate(ctx, ben, welcome))(t)
	spec := base.FlowSpec{Name: "Welcome leads", Object: "lead", Trigger: "made", Steps: []base.Step{{Do: "mail", Own: &MailStep{Template: welcome.ID}}}}
	spec.ID = e.switched(t, spec)
	e.Access = fence{reach: func(*base.Viewer, *base.Object, bool) base.Reach { return base.Reach{All: true} }, fields: map[string]string{"person.industry": "hidden"}}
	welcome.Body = `Hello {{FirstName}}, of {{Industry}}{{record.industry.replace("}", "")}}.`
	must(e.SaveTemplate(ctx, ben, welcome))(t)
	sent := func(name string) string {
		must(e.Create(ctx, ana, "lead", map[string]any{"first_name": name, "last_name": "Ito", "email": strings.ToLower(name) + "@ito.example", "industry": "Energy"}))(t)
		e.drain(t)
		var body string
		ok(t, e.DB().QueryRow(`SELECT body FROM outbox WHERE to_addresses = json_array(?)`, strings.ToLower(name)+"@ito.example").Scan(&body))
		return body
	}
	if body := sent("Sam"); body != "Hello Sam, of ." {
		t.Errorf("the mail after Ben's change: %q", body)
	}
	e.switched(t, spec)
	if body := sent("Kai"); body != "Hello Kai, of EnergyEnergy." {
		t.Errorf("the mail once Ana saved the flow again: %q", body)
	}
}
