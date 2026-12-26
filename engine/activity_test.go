package engine

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

// talking is an engine with somewhere to keep files.
func talking(t *testing.T) *Engine {
	t.Helper()
	e := start(t)
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	e.Data = root
	return e
}

var vic = &base.Viewer{ID: 5, Name: "Vic Lund", Roles: []string{"viewer"}}

// at is a fixed clock.
func at(e *Engine, when string) {
	now, _ := time.Parse(base.Stamp, when)
	e.Now = func() time.Time { return now }
}

// sweepActivity is every way activities read, for the sweep: the timeline, a record's own, files, tags,
// followers and attendees of every record already seen, the views of tasks, the calendar,
// the bell, and every file by its id.
func sweepActivity(t *testing.T, e *Engine, v *base.Viewer, seen map[int64]bool) []any {
	t.Helper()
	var all []any
	c := e.Catalog()
	for _, id := range keysOf(seen) {
		var kind int64
		if err := e.DB().QueryRow(`SELECT object_id FROM record WHERE id = ? AND deleted_at IS NULL`, id).Scan(&kind); err != nil {
			continue
		}
		object := c.ByID[kind].Name
		for after := ""; ; {
			line := must(e.Timeline(ctx, v, object, id, nil, after, 2))(t)
			all = append(all, line)
			for _, one := range append(line.Next, line.Past...) {
				if one["kind"] == "task" || one["kind"] == "event" {
					seen[one["id"].(int64)] = true
				}
				if one["kind"] == "note" || one["kind"] == "call" {
					all = append(all, must(e.ItemPage(ctx, v, one["id"].(int64)))(t))
				}
			}
			if after = line.After; after == "" {
				break
			}
		}
		all = append(all, must(e.TimelineOf(ctx, v, object, id, nil, "", 100, true))(t))
		all = append(all, must(e.Files(ctx, v, object, id))(t), must(e.Tags(ctx, v, object, id))(t), must(e.Followers(ctx, v, object, id))(t), must(e.Readers(ctx, v, object, id, ""))(t), must(e.Audiences(ctx, v, object, id))(t))
		if object == "event" {
			all = append(all, must(e.Attendees(ctx, v, id))(t))
		}
	}
	for _, view := range []string{"today", "overdue", "upcoming", "done"} {
		for _, whose := range []string{"mine", "team"} {
			tasks := must(e.Tasks(ctx, v, view, whose, "", 200))(t)
			for _, r := range tasks.Records {
				seen[r["id"].(int64)] = true
			}
			all = append(all, tasks)
		}
	}
	for _, view := range []string{"day", "week", "month"} {
		for _, whose := range []string{"mine", "team"} {
			page := must(e.Calendar(ctx, v, view, "", whose, ""))(t)
			for _, r := range page.Records {
				seen[r["id"].(int64)] = true
			}
			all = append(all, page)
		}
	}
	notices, unread, err := e.Bell(ctx, v, 0, 100)
	ok(t, err)
	all = append(all, notices, unread)
	rows, err := e.DB().Query(`SELECT id FROM file`)
	ok(t, err)
	var files []int64
	for rows.Next() {
		var id int64
		rows.Scan(&id)
		files = append(files, id)
	}
	rows.Close()
	for _, id := range files {
		if f, bytes, err := e.File(ctx, v, id); err == nil {
			bytes.Close()
			all = append(all, f)
		}
		if _, f, err := e.Small(ctx, v, id); err == nil {
			all = append(all, f)
		}
	}
	return all
}

func keysOf(m map[int64]bool) []int64 {
	var out []int64
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// the scene most tests start from: Ben's account, its contact, and his deal on it.
func scene(t *testing.T, e *Engine) (acme, dana, deal int64) {
	t.Helper()
	acme = must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme"}))(t)
	dana = must(e.Create(ctx, ben, "contact", map[string]any{"first_name": "Dana", "last_name": "Reyes", "email": "dana@acme.example", "phone": "+1 307 555 0100", "account_id": acme}))(t)
	deal = must(e.Create(ctx, ben, "opportunity", map[string]any{"name": "Walk-in cooler", "account_id": acme, "close_date": "2027-01-31", "amount": 4850000, "next_step": "Call Dana"}))(t)
	return
}

func kinds(line []map[string]any) string {
	var out []string
	for _, one := range line {
		out = append(out, fmt.Sprint(one["kind"]))
	}
	return strings.Join(out, " ")
}

// A timeline shows each kind in order: what is next first, then the past newest first, by
// page; an account's has its people's and its deals'; a mention notifies once.
func TestATimelineShowsEachKindInOrder(t *testing.T) {
	e := talking(t)
	acme, dana, deal := scene(t, e)
	ok(t, second(e.DB().Exec(`INSERT INTO follower (record_id, user_id) VALUES (?, 1)`, deal)))
	note := must(e.LogActivity(ctx, ben, Activity{Kind: "note", Records: []int64{deal}, Body: "Wants it before the January closure.", Mentions: []int64{1},
		OccurredAt: "2026-12-01T09:00:00Z"}))(t)
	call := must(e.LogActivity(ctx, ben, Activity{Kind: "call", Records: []int64{deal}, Who: []int64{dana}, Outcome: "Reached", Duration: ptr(int64(240)), Body: "Delivery in two weeks",
		OccurredAt: "2026-12-02T09:00:00Z", Task: map[string]any{"subject": "Send the quote", "due_date": "2099-01-01"}}))(t)
	must(e.LogActivity(ctx, ben, Activity{Kind: "meeting", Records: []int64{acme}, Who: []int64{dana}, Subject: "Site visit", OccurredAt: "2026-12-03T09:00:00Z"}))(t)
	held := must(e.Create(ctx, ben, "event", map[string]any{"subject": "Walk-through", "what_id": deal, "start_at": "2026-12-04T09:00:00Z", "end_at": "2026-12-04T10:00:00Z"}))(t)
	coming := must(e.Create(ctx, ben, "event", map[string]any{"subject": "Install", "what_id": deal, "start_at": "2099-01-02T09:00:00Z", "end_at": "2099-01-02T10:00:00Z"}))(t)
	done := must(e.Create(ctx, ben, "task", map[string]any{"subject": "Measure", "what_id": deal, "due_date": "2026-11-30"}))(t)
	ok(t, e.CompleteTask(ctx, ben, done))
	ok(t, e.Update(ctx, ben, "opportunity", deal, map[string]any{"stage_id": "Qualification"}, nil))

	line := must(e.Timeline(ctx, ben, "opportunity", deal, nil, "", 0))(t)
	if got := kinds(line.Next); got != "task event" || line.Next[0]["subject"] != "Send the quote" || line.Next[1]["id"] != coming || line.Next[0]["overdue"] != false {
		t.Errorf("the deal's next: %s %v", got, line.Next)
	}
	if got := kinds(line.Past); got != "task change event call note" || line.Past[3]["id"] != call.Item || line.Past[4]["id"] != note.Item || line.Past[2]["id"] != held {
		t.Errorf("the deal's past: %s", got)
	}
	if m := string(line.Past[4]["mentions"].(json.RawMessage)); m != `[{"id":1,"name":"Ana Ortiz"}]` {
		t.Errorf("the note's mentions: %s", m)
	}
	if change := line.Past[1]; change["field"] != "stage_id" || change["new_value.name"] != "Qualification" || change["old_value.name"] != "Prospecting" || change["can_undo"] != false {
		t.Errorf("the stage's change: %v", change)
	}
	account := must(e.Timeline(ctx, ben, "account", acme, nil, "", 0))(t)
	if got := kinds(account.Past); got != "task event meeting call note" {
		t.Errorf("the account's past: %s", got)
	}
	if via := account.Past[4]["via"].(map[string]any); via["id"] != deal || via["name"] != "Walk-in cooler" {
		t.Errorf("the note, on the account, says it came through %v", via)
	}
	if got := kinds(must(e.Timeline(ctx, ben, "contact", dana, nil, "", 0))(t).Past); got != "meeting call" {
		t.Errorf("Dana's past: %s", got)
	}
	if got := kinds(must(e.Timeline(ctx, ben, "account", acme, []string{"note", "task"}, "", 0))(t).Past); got != "task note" {
		t.Errorf("the account's notes and tasks: %s", got)
	}
	var paged []string
	for after := ""; ; {
		page := must(e.Timeline(ctx, ben, "account", acme, nil, after, 2))(t)
		if after != "" && len(page.Next) != 0 {
			t.Error("a later page repeats what is next")
		}
		paged = append(paged, kinds(page.Past))
		if after = page.After; after == "" {
			break
		}
	}
	if strings.Join(paged, " | ") != "task event | meeting call | note" {
		t.Errorf("the account's past by pages of two: %v", paged)
	}
	refused(t, second(e.Timeline(ctx, ben, "account", acme, []string{"gossip"}, "", 0)), 400, "no kind")
	refused(t, second(e.Timeline(ctx, ben, "account", acme, nil, "bm9wZQ", 0)), 400, "start the timeline again")

	// The mention and the follow are one line on Ana's bell; the call and the stage's move one each.
	if notices, unread := must2(e.Bell(ctx, ana, 0, 0))(t); unread != 3 || notices[2].Kind != "mentioned" || notices[1].Kind != "followed" || notices[2].ActorName != "Ben Hale" {
		t.Errorf("Ana's bell: %d unread, %+v", unread, notices)
	}
	refused(t, second(e.LogActivity(ctx, ben, Activity{Kind: "note", Records: []int64{deal}, Body: "x", Mentions: []int64{3}})), 400, "Cy Marsh can't see this record")
	refused(t, second(e.LogActivity(ctx, ben, Activity{Kind: "email", Records: []int64{deal}, Body: "x"})), 400, "own channels")

	// A note or a call is changed and removed by whoever wrote it, or an Admin; removed, it waits in the Recycle Bin and comes back whole.
	body := "Wants it before the closure in January."
	if err, is := e.ChangeActivity(ctx, cy, note.Item, base.Edit{Body: ptr(base.Prose(body))}).(*base.Error); !is || err.Status != 403 && err.Status != 404 {
		t.Errorf("Cy changes Ben's note: %v", err)
	}
	ok(t, e.ChangeActivity(ctx, ben, note.Item, base.Edit{Body: ptr(base.Prose(body))}))
	ok(t, e.ChangeActivity(ctx, ben, call.Item, base.Edit{Body: ptr(base.Prose(body))}))
	ok(t, e.DeleteActivity(ctx, ana, note.Item))
	if e.count(t, `SELECT count(*) FROM conversation c JOIN item i ON i.conversation_id = c.id WHERE i.id = ?`, note.Item) != 0 {
		t.Error("a removed note's thread stayed")
	}
	for _, v := range []*base.Viewer{ana, ben} {
		if binned := must(e.BinnedActivities(ctx, v))(t); len(binned) != 1 || binned[0]["id"] != note.Item || binned[0]["said"] == "" {
			t.Errorf("%s's bin of notes: %v", v.Name, binned)
		}
	}
	refused(t, e.RestoreActivity(ctx, cy, note.Item), 404, "isn't in the Recycle Bin")
	ok(t, e.RestoreActivity(ctx, ben, note.Item))
	if past := must(e.Timeline(ctx, ben, "opportunity", deal, []string{"note"}, "", 0))(t).Past; len(past) != 1 || past[0]["body"] != body || e.count(t, `SELECT count(*) FROM item_mention WHERE item_id = ?`, note.Item) != 1 {
		t.Errorf("the note restored: %v", past)
	}
	ok(t, e.DeleteActivity(ctx, ben, note.Item))
	if got := e.count(t, `SELECT count(*) FROM record WHERE id IN (?, ?, ?) AND last_activity_at >= '2026-12-02T09:00:00Z'`, deal, acme, dana); got != 3 {
		t.Errorf("%d of the three were touched by the call", got)
	}
}

func ptr[T any](v T) *T { return &v }

func must2[A, B any](a A, b B, err error) func(testing.TB) (A, B) {
	return func(t testing.TB) (A, B) {
		t.Helper()
		ok(t, err)
		return a, b
	}
}

// An agent's change is undone from the timeline, unless it was changed again since.
func TestAnAgentsChangeIsUndone(t *testing.T) {
	e := talking(t)
	_, _, deal := scene(t, e)
	agent := *ben
	agent.Through = "Claude"
	ok(t, e.Update(ctx, &agent, "opportunity", deal, map[string]any{"stage_id": "Qualification"}, nil))
	change := must(e.Timeline(ctx, ben, "opportunity", deal, []string{"change"}, "", 0))(t).Past[0]
	if change["can_undo"] != true || change["through"] != "Claude" {
		t.Fatalf("an agent's change: %v", change)
	}
	ok(t, e.Undo(ctx, ben, "opportunity", deal, change["id"].(int64)))
	if got := must(e.Get(ctx, ben, "opportunity", deal, []string{"stage_id"}))(t); got["stage_id.name"] != "Prospecting" {
		t.Errorf("after the undo: %v", got)
	}
	ok(t, e.Update(ctx, ben, "opportunity", deal, map[string]any{"stage_id": "Needs Analysis"}, nil))
	refused(t, e.Undo(ctx, ben, "opportunity", deal, change["id"].(int64)), 409, "changed while you were editing")
	refused(t, e.Undo(ctx, cy, "opportunity", deal, change["id"].(int64)), 404, "")
}

// Tasks: what is today and overdue is the person's own day; a repeat makes its next; doing
// a record's next step moves it on; the person given one, or whose one is due, is told.
func TestTasks(t *testing.T) {
	e := talking(t)
	acme, dana, deal := scene(t, e)
	at(e, "2026-12-05T12:00:00Z")
	ok(t, second(e.DB().Exec(`INSERT INTO user_setting (user_id, time_zone) VALUES (2, 'Pacific/Kiritimati')`))) // already the 6th there
	task := func(values map[string]any) int64 {
		values["owner_id"] = int64(2)
		return must(e.Create(ctx, ana, "task", values))(t)
	}
	late := task(map[string]any{"subject": "Late", "due_date": "2026-12-05"})
	today := task(map[string]any{"subject": "Call Dana", "due_date": "2026-12-06", "what_id": deal, "who_id": dana, "recurrence": "weekly", "reminder_at": "2026-12-06T08:00:00Z"})
	task(map[string]any{"subject": "Send the quote", "due_date": "2026-12-08", "what_id": deal})
	if got := must(e.Get(ctx, ben, "task", today, []string{"account_id"}))(t); got["account_id"] != acme {
		t.Errorf("a task about the deal belongs to %v", got["account_id"])
	}
	count := func(view, whose string, v *base.Viewer) int {
		return len(must(e.Tasks(ctx, v, view, whose, "", 0))(t).Records)
	}
	if count("today", "mine", ben) != 1 || count("overdue", "mine", ben) != 1 || count("upcoming", "mine", ben) != 1 || count("done", "mine", ben) != 0 {
		t.Errorf("Ben's day: today %d, overdue %d, upcoming %d", count("today", "mine", ben), count("overdue", "mine", ben), count("upcoming", "mine", ben))
	}
	// For Ana, in the company's time zone, it is still the 5th: Late is today's.
	if count("today", "mine", ana) != 0 || count("today", "team", ana) != 1 || count("overdue", "team", ana) != 0 {
		t.Errorf("Ana's team, on the 5th: today %d, overdue %d", count("today", "team", ana), count("overdue", "team", ana))
	}
	if _, unread := must2(e.Bell(ctx, ben, 0, 0))(t); unread != 3 {
		t.Errorf("Ben was given three tasks and told of %d", unread)
	}

	ok(t, e.CompleteTask(ctx, ben, today))
	day := must(e.Tasks(ctx, ben, "today", "mine", "", 0))(t)
	if *day.Done != 1 || *day.Total != 1 || count("done", "mine", ben) != 1 {
		t.Errorf("Ben's day after one done: %d of %d", *day.Done, *day.Total)
	}
	upcoming := must(e.Tasks(ctx, ben, "upcoming", "mine", "", 0))(t).Records
	if len(upcoming) != 2 || upcoming[1]["subject"] != "Call Dana" || upcoming[1]["due_date"] != "2026-12-13" || upcoming[1]["reminder_at"] != "2026-12-13T08:00:00Z" {
		t.Errorf("the next of a weekly task: %v", upcoming)
	}
	if got := must(e.Get(ctx, ben, "opportunity", deal, []string{"next_step", "last_activity_at"}))(t); got["next_step"] != "Send the quote" || got["last_activity_at"] != "2026-12-05T12:00:00Z" {
		t.Errorf("the deal's next step, once Call Dana was done: %v", got)
	}
	if got := must(e.Get(ctx, ben, "task", today, []string{"completed_at", "status"}))(t); got["completed_at"] != "2026-12-05T12:00:00Z" {
		t.Errorf("a completed task: %v", got)
	}
	ok(t, e.Update(ctx, ben, "task", today, map[string]any{"status": "In Progress"}, nil))
	if got := must(e.Get(ctx, ben, "task", today, []string{"completed_at"}))(t); got["completed_at"] != nil {
		t.Errorf("a task opened again keeps its completed_at: %v", got)
	}

	// Due: the reminder that came, and the day that began for Ben, each told once.
	task(map[string]any{"subject": "Begun in Kiritimati", "due_date": "2026-12-06"})
	task(map[string]any{"subject": "Not yet", "due_date": "2026-12-07"})
	ok(t, e.Update(ctx, ben, "task", late, map[string]any{"reminder_at": "2026-12-05T11:59:00Z"}, nil))
	ok(t, e.Read(ctx, ben, 0))
	for range 2 {
		ok(t, e.due(ctx, &base.Job{Progress: map[string]int64{"at": time.Date(2026, 12, 5, 11, 0, 0, 0, time.UTC).Unix()}}))
	}
	notices, unread := must2(e.Bell(ctx, ben, 0, 0))(t)
	if unread != 2 || notices[0].Kind != "task_due" || notices[1].Kind != "task_due" {
		t.Errorf("what came due for Ben: %d, %+v", unread, notices)
	}
}

// Today is what is due today and still open, and whatever was ticked today, whatever day it
// was due; a task ticked on another day is on Done with that day, never on Today.
// A deal's next step follows its open tasks: one made about a deal with none becomes it; done,
// it moves on to none; opened again, it is the next step once more; one written by hand stays.
func TestTheNextStepFollowsItsTasks(t *testing.T) {
	e := talking(t)
	acme, _, _ := scene(t, e)
	at(e, "2026-12-05T12:00:00Z")
	deal := must(e.Create(ctx, ben, "opportunity", map[string]any{"name": "Ice machine", "account_id": acme, "close_date": "2027-02-28"}))(t)
	step := func() any { return must(e.Get(ctx, ben, "opportunity", deal, []string{"next_step"}))(t)["next_step"] }
	visit := must(e.Create(ctx, ben, "task", map[string]any{"subject": "Measure the alcove", "due_date": "2026-12-09", "what_id": deal}))(t)
	if got := step(); got != "Measure the alcove" {
		t.Errorf("a task made about a deal with no next step: %v", got)
	}
	ok(t, e.CompleteTask(ctx, ben, visit))
	if got := step(); got != nil {
		t.Errorf("done, with nothing else open: %v", got)
	}
	ok(t, e.Update(ctx, ben, "task", visit, map[string]any{"status": "Not Started"}, nil))
	if got := step(); got != "Measure the alcove" {
		t.Errorf("opened again: %v", got)
	}
	ok(t, e.Update(ctx, ben, "opportunity", deal, map[string]any{"next_step": "Send the drawings"}, nil))
	must(e.Create(ctx, ben, "task", map[string]any{"subject": "Call the chef", "what_id": deal}))(t)
	if got := step(); got != "Send the drawings" {
		t.Errorf("a next step written by hand is kept: %v", got)
	}
}

func TestTodayIsWhatIsOpenAndWhatWasTickedToday(t *testing.T) {
	e := talking(t)
	ok(t, second(e.DB().Exec(`INSERT INTO user_setting (user_id, time_zone) VALUES (2, 'UTC')`)))
	at(e, "2026-12-04T12:00:00Z")
	early := must(e.Create(ctx, ben, "task", map[string]any{"subject": "Ticked early", "due_date": "2026-12-05"}))(t)
	ok(t, e.CompleteTask(ctx, ben, early))
	at(e, "2026-12-05T12:00:00Z")
	late := must(e.Create(ctx, ben, "task", map[string]any{"subject": "Late, ticked today", "due_date": "2026-12-03"}))(t)
	ok(t, e.CompleteTask(ctx, ben, late))
	must(e.Create(ctx, ben, "task", map[string]any{"subject": "Open today", "due_date": "2026-12-05"}))(t)
	day := must(e.Tasks(ctx, ben, "today", "mine", "", 0))(t)
	var subjects []string
	for _, r := range day.Records {
		subjects = append(subjects, fmt.Sprint(r["subject"], " ", r["completed_at"]))
	}
	if strings.Join(subjects, ", ") != "Late, ticked today 2026-12-05T12:00:00Z, Open today <nil>" || *day.Total != 2 || *day.Done != 1 {
		t.Errorf("Ben's today: %v, %d of %d done", subjects, *day.Done, *day.Total)
	}
	first := must(e.Tasks(ctx, ben, "today", "mine", "", 1))(t)
	if rest := must(e.Tasks(ctx, ben, "today", "mine", first.Next, 1))(t); len(first.Records) != 1 || len(rest.Records) != 1 || rest.Records[0]["subject"] != "Open today" {
		t.Errorf("today a page at a time: %v, then %v", first.Records, rest.Records)
	}
	done := must(e.Tasks(ctx, ben, "done", "mine", "", 0))(t).Records
	if len(done) != 2 || done[1]["id"] != early || done[1]["completed_at"] != "2026-12-04T12:00:00Z" {
		t.Errorf("Ben's done: %v", done)
	}
}

// A line of the bell about a task gives its day while it is open and what it is about, and
// about a case, its subject beside its number; none where the field is hidden from the reader.
func TestTheBellSaysATasksDayAndACasesSubject(t *testing.T) {
	e := talking(t)
	acme, _, _ := scene(t, e)
	task := must(e.Create(ctx, ben, "task", map[string]any{"subject": "Call Dana", "due_date": "2026-12-04", "what_id": acme}))(t)
	oven := must(e.Create(ctx, ben, "case", map[string]any{"subject": "Oven not heating"}))(t)
	for _, line := range [][2]any{{"task_due", task}, {"sla_breach", oven}} {
		ok(t, second(e.DB().Exec(`INSERT INTO notification (user_id, kind, record_id, created_at) VALUES (?, ?, ?, '2026-12-05T00:05:00Z')`, ben.ID, line[0], line[1])))
	}
	lines := func() map[string]base.Notice {
		out := map[string]base.Notice{}
		notices, _ := must2(e.Bell(ctx, ben, 0, 0))(t)
		for _, n := range notices {
			out[n.Kind] = n
		}
		return out
	}
	got := lines()
	if got["task_due"].Due != "2026-12-04" || got["task_due"].About != "Acme" || got["sla_breach"].Subject != "Oven not heating" || got["sla_breach"].Name == "" || got["task_due"].Subject != "" || got["sla_breach"].Due != "" {
		t.Errorf("the bell: %+v", got)
	}
	e.Access = fence{reach: func(*base.Viewer, *base.Object, bool) base.Reach { return base.Reach{All: true} }, fields: map[string]string{"task.due_date": "hidden", "case.subject": "hidden", "task.what_id": "hidden"}}
	if got := lines(); got["task_due"].Due != "" || got["sla_breach"].Subject != "" || got["task_due"].About != "" {
		t.Errorf("the bell, the fields hidden: %+v", got)
	}
	e.Access = everyone{}
	ok(t, e.CompleteTask(ctx, ben, task))
	if got := lines(); got["task_due"].Due != "" {
		t.Errorf("a done task's line still says when it is due: %+v", got["task_due"])
	}
}

// The calendar's day, week and month, mine or my team's, with all-day events as days and
// another person's private event as busy time.
func TestTheCalendar(t *testing.T) {
	e := talking(t)
	at(e, "2026-12-05T12:00:00Z") // a Saturday
	event := func(v *base.Viewer, subject, start, end string, more map[string]any) {
		values := map[string]any{"subject": subject, "start_at": start, "end_at": end}
		for k, v := range more {
			values[k] = v
		}
		must(e.Create(ctx, v, "event", values))(t)
	}
	event(ben, "Saturday", "2026-12-05T10:00:00Z", "2026-12-05T11:00:00Z", nil)
	event(ben, "Thursday", "2026-12-03T10:00:00Z", "2026-12-03T11:00:00Z", nil)
	event(ben, "Sunday, all day", "2026-12-06T00:00:00Z", "2026-12-06T00:00:00Z", map[string]any{"is_all_day": true})
	event(ben, "Late in the month", "2026-12-20T10:00:00Z", "2026-12-20T11:00:00Z", nil)
	event(ben, "Last year", "2025-12-05T10:00:00Z", "2025-12-05T11:00:00Z", nil)
	event(ana, "Ana's dentist", "2026-12-05T15:00:00Z", "2026-12-05T16:00:00Z", map[string]any{"is_private": true, "location": "Main St"})
	event(cy, "Cy's, in another team", "2026-12-05T15:00:00Z", "2026-12-05T16:00:00Z", nil)
	subjects := func(view, date, whose string) string {
		var out []string
		for _, r := range must(e.Calendar(ctx, ben, view, date, whose, ""))(t).Records {
			out = append(out, fmt.Sprint(r["subject"]))
		}
		return strings.Join(out, ", ")
	}
	for _, c := range [][4]string{
		{"day", "", "mine", "Saturday"},
		{"day", "2026-12-06", "mine", "Sunday, all day"},
		{"week", "", "mine", "Thursday, Saturday"},
		{"week", "2026-12-06", "mine", "Sunday, all day"},
		{"month", "", "mine", "Thursday, Saturday, Sunday, all day, Late in the month"},
		{"day", "", "team", "Saturday, Busy"},
	} {
		if got := subjects(c[0], c[1], c[2]); got != c[3] {
			t.Errorf("%s %s, %s: %q, want %q", c[0], c[1], c[2], got, c[3])
		}
	}
	busy := must(e.Calendar(ctx, ben, "day", "", "team", ""))(t).Records[1]
	if busy["location"] != nil || busy["start_at"] != "2026-12-05T15:00:00Z" {
		t.Errorf("Ana's private event, to Ben: %v", busy)
	}
	refused(t, second(e.Calendar(ctx, ben, "year", "", "", "")), 400, "a day, a week or a month")
}

// Who is asked to an event: colleagues and people, by their addresses.
func TestAnEventsAttendees(t *testing.T) {
	e := talking(t)
	_, dana, deal := scene(t, e)
	meeting := must(e.Create(ctx, ben, "event", map[string]any{"subject": "Walk-through", "what_id": deal, "start_at": "2026-12-04T09:00:00Z", "end_at": "2026-12-04T10:00:00Z"}))(t)
	ok(t, e.Invite(ctx, ben, meeting, []int64{1}, []int64{dana}))
	if got := must(e.Attendees(ctx, ben, meeting))(t); len(got) != 2 || got[1].Name != "Dana Reyes" || got[0].Name != "Ana Ortiz" || got[0].Address != "ana@northwind.example" {
		t.Errorf("who is asked: %+v", got)
	}
	ok(t, e.Invite(ctx, ben, meeting, nil, []int64{dana}))
	if got := must(e.Attendees(ctx, ben, meeting))(t); len(got) != 1 {
		t.Errorf("after Ana was taken off: %+v", got)
	}
}

// The bell runs newest first by when each line was made, whatever order the rows went in, and
// its next page takes up after the last line shown, missing none and repeating none.
func TestTheBellIsNewestFirst(t *testing.T) {
	e := talking(t)
	_, _, deal := scene(t, e)
	var ids []int64
	for _, at := range []string{"2026-12-06T10:00:00Z", "2026-12-06T12:00:00Z", "2026-12-06T09:00:00Z", "2026-12-06T11:00:00Z", "2026-12-06T12:00:00Z"} {
		res := must(e.DB().Exec(`INSERT INTO notification (user_id, kind, record_id, actor_id, created_at) VALUES (?, 'mentioned', ?, ?, ?)`, ana.ID, deal, ben.ID, at))(t)
		ids = append(ids, must(res.LastInsertId())(t))
	}
	var got, want []int64
	for _, i := range []int{4, 1, 3, 0, 2} {
		want = append(want, ids[i])
	}
	before := int64(0)
	for range 3 {
		page, _ := must2(e.Bell(ctx, ana, before, 2))(t)
		for _, n := range page {
			if n.Kind == "mentioned" && n.Actor == ben.ID {
				got = append(got, n.ID)
			}
		}
		if len(page) > 0 {
			before = page[len(page)-1].ID
		}
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("the bell's order: %v, want %v", got, want)
	}
}

// The bell: a followed record's stage moves, told once; read one, read all; a line about a
// record the person can no longer read is not theirs; and 90 days on it is trimmed.
func TestTheBell(t *testing.T) {
	e := talking(t)
	_, _, deal := scene(t, e)
	ok(t, second(e.DB().Exec(`INSERT INTO follower (record_id, user_id) VALUES (?, 1), (?, 3)`, deal, deal)))
	ok(t, e.Update(ctx, ben, "opportunity", deal, map[string]any{"stage_id": "Qualification"}, nil))
	ok(t, e.Update(ctx, ben, "opportunity", deal, map[string]any{"stage_id": "Qualification", "amount": 1}, nil))
	ok(t, e.Update(ctx, ben, "opportunity", deal, map[string]any{"stage_id": "Needs Analysis"}, nil))
	notices, unread := must2(e.Bell(ctx, ana, 0, 0))(t)
	if unread != 2 || notices[0].Name != "Walk-in cooler" || notices[0].Object != "opportunity" {
		t.Errorf("Ana's bell: %d, %+v", unread, notices)
	}
	if _, unread := must2(e.Bell(ctx, cy, 0, 0))(t); unread != 0 || e.count(t, `SELECT count(*) FROM notification WHERE user_id = 3`) != 2 {
		t.Errorf("Cy, who may not read the deal, is shown %d of its lines", unread)
	}
	ok(t, e.Read(ctx, ana, notices[1].ID))
	if n := must(e.Unread(ctx, ana))(t); n != 1 {
		t.Errorf("after one read: %d", n)
	}
	refused(t, e.Read(ctx, cy, notices[0].ID), 404, "no such notification")
	ok(t, e.Read(ctx, ana, 0))
	if n := must(e.Unread(ctx, ana))(t); n != 0 {
		t.Errorf("after all read: %d", n)
	}
	if got := must(e.Followers(ctx, ben, "opportunity", deal))(t); len(got) != 2 {
		t.Errorf("the deal's followers: %v", got)
	}
	refused(t, second(e.Followers(ctx, cy, "opportunity", deal)), 404, "isn't yours to see")
	ok(t, second(e.DB().Exec(`UPDATE notification SET created_at = '2026-01-01T00:00:00Z' WHERE id = ?`, notices[1].ID)))
	ok(t, e.TrimBell(ctx, &base.Job{Progress: map[string]int64{}}))
	if left := e.count(t, `SELECT count(*) FROM notification`); left != 3 {
		t.Errorf("%d notifications after the trim", left)
	}
}

// Files: any type, decided by its bytes; kept once; only an image shows in the page; as large
// as the company lets one be; read only by whoever may read the record.
func TestFiles(t *testing.T) {
	e := talking(t)
	acme, _, deal := scene(t, e)
	zip := append([]byte("PK\x03\x04"), bytes.Repeat([]byte("seats "), 20<<20/6)...)
	big := must(e.AddFile(ctx, ben, "opportunity", deal, "quote.zip", bytes.NewReader(zip)))(t)
	if big.Type != "application/zip" || big.Size != int64(len(zip)) || big.Inline {
		t.Errorf("a zip of 20 MB: %+v", big)
	}
	f, read, err := e.File(ctx, ben, big.ID)
	ok(t, err)
	got, _ := io.ReadAll(read)
	read.Close()
	if !bytes.Equal(got, zip) || f.Name != "quote.zip" {
		t.Error("the zip came back changed")
	}
	for name, c := range map[string]struct {
		body, kind string
		inline     bool
	}{
		"photo.png":    {"<!DOCTYPE html><script>alert(1)</script>", "text/html", false},
		"logo.svg":     {`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`, "text/xml", false},
		"notes.txt.js": {"\x89PNG\r\n\x1a\n" + strings.Repeat("x", 100), "image/png", true},
	} {
		if got := must(e.AddFile(ctx, ben, "account", acme, name, strings.NewReader(c.body)))(t); got.Type != c.kind || got.Inline != c.inline || got.Name != name {
			t.Errorf("%s is %+v", name, got)
		}
	}
	company := must(e.Company(ctx, ana))(t)
	company.LargestFile = 2
	ok(t, e.SetCompany(ctx, ana, *company))
	refused(t, second(e.AddFile(ctx, ben, "account", acme, "big.bin", io.LimitReader(zeros{}, 3<<20))), 413, "over 2 MB")
	company.LargestFile = 250
	ok(t, e.SetCompany(ctx, ana, *company))
	refused(t, second(e.AddFile(ctx, ben, "account", acme, "empty", strings.NewReader(""))), 400, "empty")
	if got := must(e.AddFile(ctx, ben, "account", acme, "../../etc/passwd", strings.NewReader("x")))(t); got.Name != "passwd" {
		t.Errorf("a name with a path in it: %q", got.Name)
	}

	// The same bytes on two records are kept once, and go when neither has them.
	twice := must(e.AddFile(ctx, ben, "account", acme, "again.zip", bytes.NewReader(zip)))(t)
	if e.count(t, `SELECT count(DISTINCT sha256) FROM file WHERE id IN (?, ?)`, big.ID, twice.ID) != 1 {
		t.Error("the same bytes were kept twice")
	}
	ok(t, e.RemoveFile(ctx, ben, big.ID))
	if _, err := e.OpenFile(big); err != nil {
		t.Error("bytes another file has were removed")
	}
	refused(t, e.RemoveFile(ctx, vic, twice.ID), 403, "change this account")
	ok(t, e.RemoveFile(ctx, ana, twice.ID))
	if _, err := e.OpenFile(big); err == nil {
		t.Error("bytes no file has were kept")
	}
	secret := must(e.AddFile(ctx, ben, "opportunity", deal, "terms.pdf", strings.NewReader("%PDF-1.7 secret terms")))(t)
	for _, id := range []int64{secret.ID, 999999} {
		refused(t, second3(e.File(ctx, cy, id)), 404, "There's no such file, or it isn't yours to see.")
	}
	refused(t, e.RemoveFile(ctx, cy, secret.ID), 404, "There's no such file, or it isn't yours to see.")
	refused(t, second(e.AddFile(ctx, cy, "opportunity", deal, "mine.txt", strings.NewReader("x"))), 404, "")
	refused(t, second(e.Files(ctx, cy, "opportunity", deal)), 404, "")
	s := must(e.Storage(ctx, ana))(t)
	if s.Count != 5 || s.Files < 100 || s.Database < 1<<20 {
		t.Errorf("storage: %+v", s)
	}
	// Every object that holds records is counted, the fullest first, an opportunity among them;
	// the kit's people are not records of the company's.
	var deals int64
	for i, h := range s.Objects {
		if i > 0 && h.Count > s.Objects[i-1].Count || h.Object == "user" {
			t.Errorf("storage's objects: %+v", s.Objects)
		}
		if h.Object == "opportunity" {
			deals = h.Count
		}
	}
	if deals == 0 {
		t.Errorf("storage counts no opportunity: %+v", s.Objects)
	}
}

func second3[A, B any](_ A, _ B, err error) error { return err }

// Tags on any record: put on and taken off by whoever may change it, read by whoever may read
// it, and a list filtered by one.
func TestTags(t *testing.T) {
	e := talking(t)
	acme, _, deal := scene(t, e)
	ok(t, e.Tag(ctx, ben, "account", acme, "  VIP "))
	ok(t, e.Tag(ctx, ben, "account", acme, "vip"))
	ok(t, e.Tag(ctx, ben, "opportunity", deal, "Rush"))
	if got := must(e.Tags(ctx, cy, "account", acme))(t); len(got) != 1 || got[0].Name != "VIP" {
		t.Errorf("Acme's tags: %v", got)
	}
	if got := ids(must(e.List(ctx, ben, base.Query{Object: "account", Tag: "vip"}))(t)); len(got) != 1 || got[0] != acme {
		t.Errorf("accounts tagged vip: %v", got)
	}
	if got := ids(must(e.List(ctx, cy, base.Query{Object: "opportunity", Tag: "rush"}))(t)); len(got) != 0 {
		t.Errorf("Cy finds Ben's deal by its tag: %v", got)
	}
	refused(t, e.Tag(ctx, cy, "opportunity", deal, "Mine"), 404, "")
	refused(t, e.Tag(ctx, vic, "account", acme, "Mine"), 403, "")
	refused(t, e.Tag(ctx, ben, "account", acme, strings.Repeat("x", 41)), 400, "1 to 40")
	if got := must(e.TagNames(ctx, ben, "r"))(t); len(got) != 1 || got[0].Name != "Rush" {
		t.Errorf("the tags that start with r: %v", got)
	}
	if got := must(e.TagNames(ctx, cy, "r"))(t); len(got) != 0 {
		t.Errorf("Cy is offered the tag of Ben's deal: %v", got)
	}
	ok(t, e.Untag(ctx, ben, "account", acme, "vip"))
	if got := must(e.Tags(ctx, ben, "account", acme))(t); len(got) != 0 {
		t.Errorf("after the tag came off: %v", got)
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }

// Erasing a person: they are in no table and no search afterwards, their mail with us goes
// and other people's mail stays without them, a colleague's note and a case's conversation
// stay, their files' bytes go, and one line that names nobody says it was done.
func TestErasingAPerson(t *testing.T) {
	e := talking(t)
	e.Before("case", func(ctx context.Context, tx *sql.Tx, ch *base.Change) error {
		if !ch.New {
			return nil
		}
		var id int64
		if err := tx.QueryRowContext(ctx, `INSERT INTO conversation (kind) VALUES ('case') RETURNING id`).Scan(&id); err != nil {
			return err
		}
		ch.Columns["conversation_id"] = id
		_, err := tx.ExecContext(ctx, `INSERT INTO conversation_link (conversation_id, record_id, reason) VALUES (?, ?, 'case')`, id, ch.ID)
		return err
	})
	acme, dana, deal := scene(t, e)
	lead := must(e.Create(ctx, ben, "lead", map[string]any{"first_name": "Dana", "last_name": "Reyes", "company": "Acme", "email": "dana@acme.example"}))(t)
	kase := must(e.Create(ctx, ana, "case", map[string]any{"subject": "Export fails", "contact_id": dana, "account_id": acme}))(t)
	ok(t, second(e.DB().Exec(`UPDATE person SET contact_id = ?1 WHERE id = ?2;
		INSERT INTO company_domain (domain) VALUES ('northwind.example');
		INSERT INTO endpoint (id, kind, address, name, person_id) VALUES (101, 'email', 'dana@acme.example', 'Dana Reyes', ?1);
		INSERT INTO endpoint (id, kind, address, name, user_id) VALUES (102, 'email', 'ben@northwind.example', 'Ben Hale', 2);
		INSERT INTO endpoint (id, kind, address, name) VALUES (103, 'email', 'pat@elsewhere.example', 'Pat Moss');
		INSERT INTO conversation (id, kind, subject) VALUES (901, 'email', 'Pricing'), (902, 'email', 'Lunch');
		INSERT INTO item (id, conversation_id, kind, direction, occurred_at, body) VALUES
		  (9001, 901, 'email', 'in', '2026-11-01T09:00:00Z', 'A pricing question from Dana Reyes, 307 555 0100'),
		  (9002, 902, 'email', 'in', '2026-11-02T09:00:00Z', 'Lunch on Friday?'),
		  (9003, (SELECT conversation_id FROM support_case WHERE id = ?3), 'email', 'in', '2026-11-03T09:00:00Z', 'The export button does nothing'),
		  (9004, (SELECT conversation_id FROM support_case WHERE id = ?3), 'note', NULL, '2026-11-03T10:00:00Z', 'It fails in Firefox only');
		UPDATE item SET is_public = 0, created_by = 3 WHERE id = 9004;
		INSERT INTO item_search (rowid, body) SELECT id, body FROM item WHERE id >= 9001;
		INSERT INTO participant (item_id, endpoint_id, role) VALUES (9001, 101, 'from'), (9001, 102, 'to'), (9002, 103, 'from'), (9002, 102, 'to'), (9002, 101, 'cc'), (9003, 101, 'from');
		INSERT INTO conversation_link (conversation_id, record_id, reason) VALUES (901, ?1, 'participant'), (902, ?1, 'participant'), (901, ?4, 'account');`,
		dana, lead, kase, acme)))
	call := must(e.LogActivity(ctx, ben, Activity{Kind: "call", Records: []int64{deal}, Who: []int64{dana}, Body: "Talked through the install"}))(t)
	note := must(e.LogActivity(ctx, cy, Activity{Kind: "note", Records: []int64{acme}, Body: "Their firewall blocks our mail"}))(t)
	onHer := must(e.AddFile(ctx, ben, "contact", dana, "passport.jpg", strings.NewReader("\xff\xd8\xff\xe0 her passport")))(t)
	onMail := must(e.AddFile(ctx, ben, "account", acme, "signed.pdf", strings.NewReader("%PDF-1.7 signed by her")))(t)
	ok(t, second(e.DB().Exec(`UPDATE file SET item_id = 9001 WHERE id = ?; INSERT INTO follower (record_id, user_id) VALUES (?, 1)`, onMail.ID, dana)))
	ok(t, e.Tag(ctx, ben, "contact", dana, "Champion"))
	ok(t, e.Update(ctx, ben, "contact", dana, map[string]any{"owner_id": int64(1)}, nil))
	ok(t, e.Viewed(ctx, ana, "contact", dana))
	// What colleagues write on other records is theirs, and stays: here it names nobody.
	ok(t, e.Update(ctx, ben, "opportunity", deal, map[string]any{"next_step": "Call back"}, nil))

	// Before it, what would go is counted, its messages by kind: her two emails with nobody else
	// from outside, and the call she was on; the lunch Pat was on too stays.
	counted := must(e.Erasing(ctx, ana, dana))(t)
	if fmt.Sprint(counted.Kinds) != "map[call:1 email:2]" || counted.Goes["messages"] != 3 || counted.Stays["messages"] != 1 {
		t.Errorf("what an erase would take: %v, by kind %v, leaving %v", counted.Goes, counted.Kinds, counted.Stays)
	}
	refused(t, second(e.Erase(ctx, ben, dana)), 403, "Only an Admin")
	refused(t, second(e.Erase(ctx, ana, acme)), 404, "no such lead or contact")
	if done := must(e.Erase(ctx, ana, dana))(t); !done {
		t.Fatal("a small erase is not done at once")
	}
	for what, query := range map[string]string{
		"she is in no table of people":  fmt.Sprintf(`SELECT count(*) = 0 FROM record WHERE id IN (%d, %d)`, dana, lead),
		"her address is nowhere":        `SELECT count(*) = 0 FROM endpoint WHERE address = 'dana@acme.example' OR person_id IS NOT NULL`,
		"her mail is gone":              fmt.Sprintf(`SELECT count(*) = 0 FROM item WHERE id IN (9001, 9003, %d)`, call.Item),
		"her mail's thread is gone":     `SELECT count(*) = 0 FROM conversation WHERE id = 901`,
		"Pat's mail stays without her":  `SELECT count(*) = 2 FROM participant WHERE item_id = 9002`,
		"a colleague's note stays":      fmt.Sprintf(`SELECT count(*) = 2 FROM item WHERE id IN (9004, %d)`, note.Item),
		"the case's conversation stays": fmt.Sprintf(`SELECT count(*) = 1 FROM support_case s JOIN conversation c ON c.id = s.conversation_id WHERE s.id = %d AND s.contact_id IS NULL AND c.item_count = 1`, kase),
		"search does not find her":      `SELECT count(*) = 0 FROM search WHERE search MATCH 'dana OR reyes'`,
		"nor her words":                 `SELECT count(*) = 0 FROM item_search WHERE item_search MATCH 'pricing OR export OR install'`,
		"the colleagues' words stay":    `SELECT count(*) = 2 FROM item_search WHERE item_search MATCH 'firefox OR firewall'`,
		"her files went":                fmt.Sprintf(`SELECT count(*) = 0 FROM file WHERE id IN (%d, %d)`, onHer.ID, onMail.ID),
		"nobody is told of her":         fmt.Sprintf(`SELECT count(*) = 0 FROM notification WHERE record_id = %d`, dana),
		"a line says it was done":       `SELECT count(*) = 1 FROM setup_audit WHERE operation = 'erased' AND user_id = 1 AND target = 'a contact' AND detail = '{}'`,
	} {
		if e.count(t, query) != 1 {
			t.Error(what)
		}
	}
	for _, f := range []*base.FileInfo{onHer, onMail} {
		if _, err := e.OpenFile(f); err == nil {
			t.Errorf("the bytes of %s are still on disk", f.Name)
		}
	}
	// Every text of every table, searched for her.
	rows, err := e.DB().Query(`SELECT m.name, c.name FROM sqlite_schema m JOIN pragma_table_info(m.name) c WHERE m.type = 'table' AND m.sql NOT LIKE 'CREATE VIRTUAL%'
		AND m.name NOT LIKE 'sqlite%' AND m.name NOT LIKE 'search%' AND m.name NOT LIKE 'item_search%'`)
	ok(t, err)
	var columns [][2]string
	for rows.Next() {
		var c [2]string
		rows.Scan(&c[0], &c[1])
		columns = append(columns, c)
	}
	rows.Close()
	for _, c := range columns {
		for _, her := range []string{"dana", "reyes", "5550100", "555 0100", "passport"} {
			if n := e.count(t, fmt.Sprintf(`SELECT count(*) FROM %s WHERE CAST(%s AS TEXT) LIKE '%%%s%%'`, base.Ident(c[0]), base.Ident(c[1]), her)); n > 0 {
				t.Errorf("%s.%s still says %s", c[0], c[1], her)
			}
		}
	}
}

// Nobody overhears: as a Viewer, and as a rep in another team, a private deal's notes, call,
// file, tag and followers are not on its account's or its contact's timeline, not found by
// search, not on the bell, not mentionable, not followable, not readable by a file's id, not
// in a list by its tag, and not heard over the stream.
func TestTalkIsNeverOverheard(t *testing.T) {
	e := talking(t)
	cast(t, e)
	acme, dana, deal := scene(t, e)
	ok(t, second(e.DB().Exec(`INSERT INTO follower (record_id, user_id) VALUES (?, 1)`, deal)))
	note := must(e.LogActivity(ctx, ben, Activity{Kind: "note", Records: []int64{deal}, Subject: "privmark subject", Body: "privmark note", Mentions: []int64{1}}))(t)
	call := must(e.LogActivity(ctx, ben, Activity{Kind: "call", Records: []int64{deal}, Who: []int64{dana}, Body: "privmark call", Task: map[string]any{"subject": "Follow up"}}))(t)
	file := must(e.AddFile(ctx, ben, "opportunity", deal, "privmark.txt", strings.NewReader("privmark bytes")))(t)
	ok(t, e.Tag(ctx, ben, "opportunity", deal, "privmark"))
	ok(t, second(e.DB().Exec(`INSERT INTO notification (user_id, kind, record_id, actor_id, once) VALUES (3, 'mentioned', ?1, 2, 'item:1'), (5, 'followed', ?1, 2, 'item:1')`, deal)))
	open := must(e.LogActivity(ctx, ben, Activity{Kind: "note", Records: []int64{acme}, Body: "Everyone may read this"}))(t)
	for _, v := range []*base.Viewer{ana, ben} {
		if !e.Sees(ctx, v, base.Event{Object: "activity", ID: note.Item}) || len(must(e.Timeline(ctx, v, "account", acme, nil, "", 0))(t).Past) != 3 {
			t.Errorf("%s does not hear the deal's note", v.Name)
		}
	}
	for _, v := range []*base.Viewer{vic, cy} {
		account := must(e.Timeline(ctx, v, "account", acme, nil, "", 0))(t)
		if len(account.Past) != 1 || account.Past[0]["id"] != open.Item {
			t.Errorf("%s reads on the account's timeline: %v", v.Name, account.Past)
		}
		if past := must(e.Timeline(ctx, v, "contact", dana, nil, "", 0))(t).Past; len(past) != 0 {
			t.Errorf("%s reads the call on Dana's timeline: %v", v.Name, past)
		}
		for _, item := range []int64{note.Item, call.Item} {
			if e.Sees(ctx, v, base.Event{Object: "activity", ID: item}) {
				t.Errorf("%s is told of the deal's activity %d", v.Name, item)
			}
		}
		for what, err := range map[string]error{
			"the deal's timeline":   second(e.Timeline(ctx, v, "opportunity", deal, nil, "", 0)),
			"its followers":         second(e.Followers(ctx, v, "opportunity", deal)),
			"who may read it":       second(e.Readers(ctx, v, "opportunity", deal, "")),
			"its files":             second(e.Files(ctx, v, "opportunity", deal)),
			"its file by id":        second3(e.File(ctx, v, file.ID)),
			"a small one of it":     second3(e.Small(ctx, v, file.ID)),
			"its tags":              second(e.Tags(ctx, v, "opportunity", deal)),
			"a note on it":          second(e.LogActivity(ctx, v, Activity{Kind: "note", Records: []int64{deal}, Body: "x"})),
			"a note through it":     second(e.LogActivity(ctx, v, Activity{Kind: "note", Records: []int64{acme, deal}, Body: "x"})),
			"changing its note":     e.ChangeActivity(ctx, v, note.Item, base.Edit{Body: ptr(base.Prose("x"))}),
			"removing its note":     e.DeleteActivity(ctx, v, note.Item),
			"restoring its note":    e.RestoreActivity(ctx, v, note.Item),
			"undoing its changes":   e.Undo(ctx, v, "opportunity", deal, 1),
			"tagging it":            e.Tag(ctx, v, "opportunity", deal, "x"),
			"a file added to it":    second(e.AddFile(ctx, v, "opportunity", deal, "x", strings.NewReader("x"))),
			"a file for a draft":    second(e.DraftFile(ctx, v, "opportunity", deal, "x", strings.NewReader("x"))),
			"who a note is kept to": second(e.Audiences(ctx, v, "opportunity", deal)),
			"a mark on its note":    e.React(ctx, v, note.Item, "👍", true),
			"following it":          e.Follow(ctx, v, "opportunity", deal, v.ID, true),
		} {
			if refusal, is := err.(*base.Error); !is || refusal.Status != 404 || strings.Contains(refusal.Error(), "privmark") || strings.Contains(refusal.Error(), "cooler") {
				t.Errorf("%s, for %s: %v", what, v.Name, err)
			}
		}
		refused(t, second(e.LogActivity(ctx, ben, Activity{Kind: "note", Records: []int64{deal}, Body: "x", Mentions: []int64{v.ID}})), 400, "can't see this record")
		if notices, unread := must2(e.Bell(ctx, v, 0, 0))(t); len(notices) != 0 || unread != 0 {
			t.Errorf("%s's bell: %v", v.Name, notices)
		}
		if hits := must(e.Find(ctx, v, "privmark", "", false, 20))(t); len(hits) != 0 {
			t.Errorf("%s finds %v", v.Name, hits)
		}
		if tagged := must(e.List(ctx, v, base.Query{Object: "opportunity", Tag: "privmark"}))(t); len(tagged.Records) != 0 {
			t.Errorf("%s lists the deal by its tag", v.Name)
		}
		if _, text := sweep(t, e, v); strings.Contains(strings.ToLower(text), "privmark") {
			at := strings.Index(strings.ToLower(text), "privmark")
			t.Errorf("what %s was given says privmark: ...%s...", v.Name, text[max(0, at-200):min(len(text), at+60)])
		}
	}
}

// A lead converted into a contact who is already here hands its threads, links, followers,
// files and tags to the contact; a merge does the same with the one that goes.
func TestActivitiesGoWhereTheirRecordGoes(t *testing.T) {
	e := talking(t)
	acme, dana, deal := scene(t, e)
	lead := must(e.Create(ctx, ben, "lead", map[string]any{"first_name": "Dana", "last_name": "Reyes", "company": "Acme"}))(t)
	note := must(e.LogActivity(ctx, ben, Activity{Kind: "note", Records: []int64{lead}, Body: "Met at the show"}))(t)
	task := must(e.Create(ctx, ben, "task", map[string]any{"subject": "Follow up", "who_id": lead}))(t)
	ok(t, second(e.DB().Exec(`INSERT INTO record_link (record_id, related_id) VALUES (?1, ?2); INSERT INTO follower (record_id, user_id) VALUES (?2, 1)`, deal, lead)))
	file := must(e.AddFile(ctx, ben, "lead", lead, "card.txt", strings.NewReader("her card")))(t)
	ok(t, e.Tag(ctx, ben, "lead", lead, "Show"))
	ok(t, e.Repoint(ctx, ben, "lead", lead, "contact", dana))
	for what, query := range map[string]string{
		"the note's thread": fmt.Sprintf(`SELECT count(*) FROM conversation_link l JOIN item i ON i.conversation_id = l.conversation_id WHERE i.id = %d AND l.record_id = %d`, note.Item, dana),
		"the second person": fmt.Sprintf(`SELECT count(*) FROM record_link WHERE record_id = %d AND related_id = %d`, deal, dana),
		"the follower":      fmt.Sprintf(`SELECT count(*) FROM follower WHERE record_id = %d`, dana),
		"the file":          fmt.Sprintf(`SELECT count(*) FROM file WHERE id = %d AND record_id = %d`, file.ID, dana),
		"the tag":           fmt.Sprintf(`SELECT count(*) FROM record_tag WHERE record_id = %d`, dana),
		"the task's person": fmt.Sprintf(`SELECT count(*) FROM task WHERE id = %d AND who_id = %d`, task, dana),
	} {
		if e.count(t, query) != 1 {
			t.Errorf("%s did not go to the contact", what)
		}
	}
	if past := must(e.Timeline(ctx, ben, "contact", dana, []string{"note"}, "", 0))(t).Past; len(past) != 1 {
		t.Errorf("Dana's timeline after the convert: %v", past)
	}
	other := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme Inc"}))(t)
	moved := must(e.LogActivity(ctx, ben, Activity{Kind: "note", Records: []int64{other}, Body: "Same company"}))(t)
	ok(t, e.Merge(ctx, ana, "account", acme, other, nil))
	if line := must(e.Timeline(ctx, ben, "account", acme, []string{"note"}, "", 0))(t).Past; len(line) != 1 || line[0]["id"] != moved.Item {
		t.Errorf("the merged account's note: %v", line)
	}
}

// A task on another record's timeline is shown only to whoever may read the task: a private
// task's subject never shows through the account it is about.
func TestATimelineShowsOnlyTasksTheReaderMayRead(t *testing.T) {
	e := talking(t)
	acme, _, _ := scene(t, e)
	settings := must(e.Settings(ana))(t)
	for _, o := range settings.Objects {
		if o.Object == "task" {
			o.DefaultAccess = "private"
			ok(t, e.SetObjectAccess(ctx, ana, "task", o))
		}
	}
	mine := must(e.Create(ctx, cy, "task", map[string]any{"subject": "Cy's own", "what_id": acme, "due_date": "2099-01-01"}))(t)
	if next := must(e.Timeline(ctx, ben, "account", acme, nil, "", 0))(t).Next; len(next) != 0 {
		t.Errorf("Ben sees Cy's private task on Acme: %v", next)
	}
	if next := must(e.Timeline(ctx, cy, "account", acme, nil, "", 0))(t).Next; len(next) != 1 || next[0]["id"] != mine {
		t.Errorf("Cy's own task on Acme, to him: %v", next)
	}
}

// Whom a record may be named to is asked of the rules as each colleague, as a mention is:
// the read says ahead what the mention then allows. Who may not read it as it is, but reads
// what they own, is offered to hand it to; who reads nothing of it is not offered at all.
func TestWhoMayReadARecord(t *testing.T) {
	e := talking(t)
	_, _, deal := scene(t, e)
	readers := must(e.Readers(ctx, ben, "opportunity", deal, ""))(t)
	seen := map[int64]bool{}
	for _, r := range readers {
		seen[r.ID] = true
		_, err := e.LogActivity(ctx, ben, Activity{Kind: "note", Records: []int64{deal}, Body: "x", Mentions: []int64{r.ID}})
		if r.Reads != (err == nil) {
			t.Errorf("%s reads it: %v; mentioning them: %v", r.Name, r.Reads, err)
		}
	}
	if !seen[ana.ID] || !seen[ben.ID] || !seen[cy.ID] {
		t.Errorf("who may read Ben's deal, or hold it: %+v", readers)
	}
	ok(t, e.SetObjectAccess(ctx, ana, "opportunity", base.ObjectAccess{Rights: map[string]base.Rights{"viewer": {}}}))
	for _, r := range must(e.Readers(ctx, ben, "opportunity", deal, ""))(t) {
		if r.ID == vic.ID {
			t.Errorf("a Viewer who may not read opportunities is offered: %+v", r)
		}
	}
	refused(t, second(e.Readers(ctx, cy, "opportunity", deal, "")), 404, "isn't yours to see")
}

// What came to an account through a case is named by the case's subject, not its number.
func TestACaseOnAnAccountsTimelineIsCalledByItsSubject(t *testing.T) {
	e := talking(t)
	acme, _, _ := scene(t, e)
	oven := must(e.Create(ctx, ben, "case", map[string]any{"subject": "Oven not heating", "account_id": acme}))(t)
	must(e.LogActivity(ctx, ben, Activity{Kind: "note", Records: []int64{oven}, Body: "Same fault as March.", OccurredAt: "2026-12-01T09:00:00Z"}))(t)
	past := must(e.Timeline(ctx, ben, "account", acme, nil, "", 0))(t).Past
	for _, one := range past {
		if one["kind"] == "note" {
			if via := one["via"].(map[string]any); via["id"] != oven || via["name"] != "Oven not heating" {
				t.Errorf("the note says it came through %v", via)
			}
			return
		}
	}
	t.Errorf("the account's timeline has no note: %s", kinds(past))
}

// Waiting for reply lists the records a customer's mail waits on an answer at: they wrote last
// on a linked thread lately; the reader's own first, the longest wait next. A thread answered,
// one only someone else reads, one gone quiet and one with an answer waiting to go are not.
func TestWaitingForReplyListsWhereACustomerWroteLast(t *testing.T) {
	e := talking(t)
	at(e, "2026-12-07T12:00:00Z")
	acme, dana, deal := scene(t, e)
	lee := must(e.Create(ctx, ana, "contact", map[string]any{"first_name": "Lee", "last_name": "Park", "account_id": acme}))(t)
	ok(t, second(e.DB().Exec(`
		INSERT INTO conversation (id, kind, subject, last_item_at, private_user_id) VALUES
		  (801, 'email', 'Delivery date', '2026-12-05T09:00:00Z', NULL), (802, 'email', 'Quote', '2026-12-06T09:00:00Z', NULL),
		  (803, 'email', 'Old question', '2026-11-01T09:00:00Z', NULL), (804, 'email', 'Private', '2026-12-06T09:00:00Z', 3),
		  (805, 'email', 'Install', '2026-12-01T09:00:00Z', NULL), (806, 'email', 'Later', '2026-12-08T08:00:00Z', NULL);
		INSERT INTO item (id, conversation_id, kind, direction, occurred_at, body) VALUES
		  (8011, 801, 'email', 'out', '2026-12-04T09:00:00Z', 'When suits?'), (8012, 801, 'email', 'in', '2026-12-05T09:00:00Z', 'Tuesday?'),
		  (8021, 802, 'email', 'in', '2026-12-05T09:00:00Z', 'Price?'), (8022, 802, 'email', 'out', '2026-12-06T09:00:00Z', 'Here it is'),
		  (8031, 803, 'email', 'in', '2026-11-01T09:00:00Z', 'Anyone?'),
		  (8041, 804, 'email', 'in', '2026-12-06T09:00:00Z', 'Just for Cy'),
		  (8051, 805, 'email', 'in', '2026-12-01T09:00:00Z', 'Who installs?'),
		  (8061, 806, 'email', 'in', '2026-12-06T09:00:00Z', 'Can we talk?'), (8062, 806, 'email', 'out', '2026-12-08T08:00:00Z', 'Goes tomorrow');
		INSERT INTO conversation_link (conversation_id, record_id, reason) VALUES
		  (801, ?1, 'participant'), (802, ?2, 'put'), (803, ?1, 'participant'), (804, ?2, 'put'), (805, ?3, 'participant'), (806, ?2, 'put');`,
		dana, deal, lee)))
	page := must(e.List(ctx, ben, base.Query{Object: "contact", Scope: "waiting", Fields: []string{"name"}}))(t)
	var got []string
	for _, r := range page.Records {
		got = append(got, fmt.Sprint(r["name"], " ", r["waiting_since"]))
	}
	// Ben's Dana first though Lee has waited longer.
	if want := []string{"Dana Reyes 2026-12-05T09:00:00Z", "Lee Park 2026-12-01T09:00:00Z"}; !slices.Equal(got, want) {
		t.Errorf("contacts waiting for Ben: %v", got)
	}
	if deals := must(e.List(ctx, ben, base.Query{Object: "opportunity", Scope: "waiting"}))(t); len(deals.Records) != 0 {
		t.Errorf("a deal answered, a thread only Cy reads and one with an answer waiting to go still wait: %v", deals.Records)
	}
	if n := must(e.Totals(ctx, ben, base.Query{Object: "contact", Scope: "waiting"}, nil, ""))(t).Count; n != 2 {
		t.Errorf("counted: %d", n)
	}
}
