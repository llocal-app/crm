package engine

import "testing"

// An account's timeline is its own and its people's and opportunities' together, each line
// naming the record it came through; asked for its own, it is only what was written on it,
// with it, and its own tasks.
func TestAnAccountsOwnTimeline(t *testing.T) {
	e := talking(t)
	acme, dana, deal := scene(t, e)
	must(e.LogActivity(ctx, ben, Activity{Kind: "note", Records: []int64{deal}, Body: "On the deal.", OccurredAt: "2026-12-01T09:00:00Z"}))(t)
	must(e.LogActivity(ctx, ben, Activity{Kind: "call", Records: []int64{dana}, Who: []int64{dana}, Outcome: "Reached", Body: "With Dana.", OccurredAt: "2026-12-02T09:00:00Z"}))(t)
	must(e.LogActivity(ctx, ben, Activity{Kind: "note", Records: []int64{acme}, Body: "On the account.", OccurredAt: "2026-12-03T09:00:00Z"}))(t)
	theirs := must(e.Create(ctx, ben, "task", map[string]any{"subject": "Measure", "what_id": deal, "due_date": "2026-11-30"}))(t)
	ok(t, e.CompleteTask(ctx, ben, theirs))
	ours := must(e.Create(ctx, ben, "task", map[string]any{"subject": "Renew the plan", "what_id": acme, "due_date": "2099-01-01"}))(t)
	must(e.Create(ctx, ben, "task", map[string]any{"subject": "Send the quote", "what_id": deal, "due_date": "2099-01-02"}))(t)

	all := must(e.Timeline(ctx, ben, "account", acme, nil, "", 0))(t)
	if got := kinds(all.Past); got != "task note call note" {
		t.Fatalf("the account's past: %s", got)
	}
	// What was said names the record it came through; a task, what it is about.
	if all.Past[0]["what_id"] != deal {
		t.Errorf("the deal's task, on the account, is about %v", all.Past[0]["what_id"])
	}
	for i, from := range []int64{0, 0, dana, deal} {
		if via, _ := all.Past[i]["via"].(map[string]any); from != 0 && (via == nil || via["id"] != from) {
			t.Errorf("line %d of the account's past came through %v, not %d", i, all.Past[i]["via"], from)
		}
	}
	if len(all.Next) != 2 {
		t.Errorf("what is next on the account, with its deal's: %v", all.Next)
	}
	own := must(e.TimelineOf(ctx, ben, "account", acme, nil, "", 0, true))(t)
	if got := kinds(own.Past); got != "note" || own.Past[0]["body"] != "On the account." {
		t.Errorf("the account's own past: %s %v", got, own.Past)
	}
	if len(own.Next) != 1 || own.Next[0]["id"] != ours {
		t.Errorf("what is next on the account's own: %v", own.Next)
	}
}
