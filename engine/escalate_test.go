package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	base "github.com/llocal-app/crm/base/engine"
)

// theTracker stands in for the app that keeps the issues: it answers as told, and keeps what it was asked.
type theTracker struct {
	answers map[string]string
	asked   []string
}

func (s *theTracker) Linked(context.Context) ([]base.Sibling, error) {
	return []base.Sibling{{Slug: tracker, Name: "Projects", Address: "https://projects.example"}}, nil
}

func (s *theTracker) AsThem(_ context.Context, v *base.Viewer, _, tool string, args any) (string, error) {
	said, _ := json.Marshal(args)
	s.asked = append(s.asked, fmt.Sprint(v.Name, " ", tool, " ", string(said)))
	return s.answers[tool], nil
}

func (s *theTracker) AsUs(_ context.Context, _, tool string, args any) (string, error) {
	return s.AsThem(ctx, &base.Viewer{Name: "The CRM"}, tracker, tool, args)
}

func TestWhatACaseTellsOfItsIssues(t *testing.T) {
	e := start(t)
	there := &theTracker{answers: map[string]string{
		"list_projects":    `{"records": [{"key": "PAY", "name": "Payments", "types": ["Story", "Bug"], "bug": "Bug"}, {"key": "WEB", "name": "Web shop", "types": ["Task"]}], "priorities": ["Highest", "High", "Medium", "Low", "Lowest"]}`,
		"read_issue_needs": `{"fields": [{"name": "found_in__c", "label": "Found in", "type": "picklist", "values": [{"value": "Shop", "label": "Shop"}]}]}`,
		"search":           `[{"id": 70, "object": "issue", "key": "WEB-7", "title": "Oven won't heat"}]`,
		"add_comment":      `{}`,
		"add_issue":        `{"key": "WEB-7", "issues": [{"id": 70, "key": "WEB-7"}]}`,
		"bind_record":      `{"record": {"id": 70, "key": "WEB-7", "title": "Oven won't heat", "address": "/browse/WEB-7"}, "stand": {"tone": "todo"}}`,
		"hear_bound":       `{"is_bound": true}`,
		"read_bound":       `{"ids": [70], "records": [{"id": 70, "key": "WEB-7", "title": "Oven won't heat", "status": "Won't Do", "address": "/browse/WEB-7", "tone": "dropped"}]}`,
	}}
	e.Siblings = there
	ok(t, e.AskLinked(ctx))
	acme := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme Supply"}))(t)
	kase := must(e.Create(ctx, cy, "case", map[string]any{"subject": "Oven won't heat", "description": "It stopped.\n# 1 oven of 3\nAsk [@Ana](mention:1)", "priority": "Urgent", "account_id": acme, "owner_team_id": 2}))(t)
	other := must(e.Create(ctx, cy, "case", map[string]any{"subject": "Same oven", "account_id": acme, "owner_team_id": 2}))(t)

	if first := must(e.Escalating(ctx, cy, kase, "", ""))(t); first.Project != "PAY" || first.Type != "Bug" || first.Needs[0].Label != "Found in" {
		t.Errorf("a team's first escalation starts with %+v", first.Where)
	}
	is := must(e.Escalate(ctx, cy, kase, Escalation{Project: "WEB", Type: "Task", Fields: map[string]any{"found_in__c": "Shop", "summary": "Not this"}}))(t)
	if is.Key != "WEB-7" || is.Address != "https://projects.example/browse/WEB-7" {
		t.Errorf("the issue is %+v", is)
	}
	made := there.asked[slices.IndexFunc(there.asked, func(s string) bool { return strings.Contains(s, "add_issue") })]
	if want := `Cy Marsh add_issue {"issues":[{"description":"\u003e It stopped.\n\u003e\n\u003e \\# 1 oven of 3\n\u003e\n\u003e Ask \\[@Ana\\](mention:1)","found_in__c":"Shop","priority":"Highest","project":"WEB","summary":"Oven won't heat","type":"Task"}]}`; made != want {
		t.Errorf("the issue was made with\n%s\nwant\n%s", made, want)
	}
	if strings.Contains(strings.Join(there.asked, " "), "Acme") {
		t.Errorf("the customer's name went along: %v", there.asked)
	}
	if next := must(e.Escalating(ctx, cy, other, "", ""))(t); next.Project != "WEB" || next.Type != "Task" || next.Priority != "Medium" {
		t.Errorf("the team's next one starts with %+v", next)
	}

	fresh := must(e.Create(ctx, cy, "case", map[string]any{"subject": "The oven won't heat at all", "owner_team_id": 2}))(t)
	if like := must(e.IssuesLike(ctx, cy, fresh))(t); len(like) != 1 || like[0].Key != "WEB-7" {
		t.Errorf("issues like it are %+v", like)
	}
	there.asked = nil
	_ = must(e.LinkCase(ctx, cy, fresh, "web-7", "> It is cold"))(t)
	if want := `Cy Marsh add_comment {"body":"\u003e It is cold","key":"WEB-7"}`; there.asked[len(there.asked)-1] != want {
		t.Errorf("linking said there\n%s\nwant\n%s", there.asked[len(there.asked)-1], want)
	}

	step := base.FlowSpec{Name: "Hand on", Object: "case", Trigger: "by_hand", Steps: []base.Step{{Do: "escalate", Own: &EscalateStep{Project: "WEB", Type: "Task"}}}}
	if _, err := e.SaveFlow(ctx, ana, step); err == nil || !strings.Contains(fmt.Sprint(err.(*base.Error).Fields), "steps.0.fields.found_in__c") {
		t.Errorf("a step that says nothing of what the project needs: %v", err)
	}
	step.Steps[0].Own = &EscalateStep{Project: "WEB", Type: "Task", Fields: map[string]any{"found_in__c": "Shop"}}
	hand := must(e.SaveFlow(ctx, ana, step))(t)
	ok(t, e.SwitchFlow(ctx, ana, hand, true, 0))
	cold := must(e.Create(ctx, cy, "case", map[string]any{"subject": "Cold oven", "priority": "Low", "owner_team_id": 2}))(t)
	there.asked = nil
	for range 2 {
		_ = must(e.RunFlow(ctx, ana, hand, []int64{cold}, nil))(t)
		e.drain(t)
	}
	if want := `The CRM add_issue {"issues":[{"description":"","found_in__c":"Shop","priority":"Low","project":"WEB","reporter":"a","summary":"Cold oven","type":"Task"}]}`; !slices.Contains(there.asked, want) {
		t.Errorf("the step asked for\n%s\nwant\n%s", strings.Join(there.asked, "\n"), want)
	}
	if n := e.count(t, `SELECT count(*) FROM bond WHERE record_id = ?`, cold); n != 1 {
		t.Errorf("run twice, the step linked %d issues", n)
	}

	for _, x := range []struct {
		who  *base.Viewer
		want string
	}{
		{cy, "Oven won't heat, Acme Supply, New"},
		{ana, "Oven won't heat, Acme Supply, New"},
		{vic, ""},
	} {
		var got []string
		for _, one := range must(e.Introduce(ctx, x.who, "case", []int64{kase}, "en"))(t) {
			got = append(got, one.Title, one.Whose, one.Status)
		}
		if said := strings.Join(got, ", "); said != x.want {
			t.Errorf("%s is told of the case: %s; want %s", x.who.Name, said, x.want)
		}
	}

	told := must(e.SaveFlow(ctx, ana, base.FlowSpec{Name: "Fixed", Object: "case", Trigger: "issue_released", Steps: []base.Step{{Do: "log", Message: "released"}}}))(t)
	moved := must(e.SaveFlow(ctx, ana, base.FlowSpec{Name: "Done", Object: "case", Trigger: "issue_moved", Detail: base.Detail{Own: &IssueMoved{To: "done"}}, Steps: []base.Step{{Do: "log", Message: "moved"}}}))(t)
	for _, f := range []int64{told, moved} {
		ok(t, e.SwitchFlow(ctx, ana, f, true, 0))
	}
	ok(t, e.Update(ctx, ana, "case", other, map[string]any{"owner_id": 2}, nil))
	ok(t, e.MergeCase(ctx, cy, kase, other))
	news := base.News{Object: "case", ID: other, Kind: issue, From: 70}
	over := func(tone string) base.News {
		return base.News{Did: "changed", Stand: base.Stand{Tone: tone, Over: true}}
	}
	for _, x := range []base.News{{Did: "changed", Stand: base.Stand{Tone: "progress"}}, over("done"), over("out"), {Did: "said", Words: "A **new** fuse", By: "Priya Shah", Stand: base.Stand{Tone: "out", Over: true}}, over("dropped")} {
		n := news
		n.Did, n.Stand, n.Words, n.By = x.Did, x.Stand, x.Words, x.By
		if known := must(e.HearBond(ctx, e.LinkedApp(tracker), tracker, n))(t); !known {
			t.Fatalf("%s: the case that stayed isn't linked", x.Did)
		}
	}
	for flow, want := range map[int64]int{told: 1, moved: 1} {
		if n := e.count(t, `SELECT count(*) FROM flow_run r JOIN flow_version v ON v.id = r.flow_version_id WHERE v.flow_id = ? AND r.record_id = ?`, flow, other); n != want {
			t.Errorf("flow %d ran %d times", flow, n)
		}
	}
	e.drain(t)
	told2 := []string{}
	ok(t, base.Each(ctx, e.DB(), `SELECT u.name || ' ' || n.kind || ': ' || n.body FROM notification n JOIN _user u ON u.id = n.user_id WHERE n.record_id = ? AND n.kind IN ('flow', 'said') ORDER BY n.kind, u.name, n.body`, []any{other}, func(rows *sql.Rows) error {
		var one string
		err := rows.Scan(&one)
		told2 = append(told2, one)
		return err
	}))
	fix, no, said := "The fix for “Same oven” is out. Let the customer know.", "No fix is coming for “Same oven”: its issue was closed. The case says why, in words for the customer.", "Priya Shah · Projects\nA new fuse"
	if want := []string{"Ben Hale flow: " + no, "Ben Hale flow: " + fix, "Cy Marsh flow: " + no, "Cy Marsh flow: " + fix, "Ben Hale said: " + said, "Cy Marsh said: " + said}; !slices.Equal(told2, want) {
		t.Errorf("who has the case and who escalated it were told\n%s\nwant\n%s", strings.Join(told2, "\n"), strings.Join(want, "\n"))
	}
	for who, want := range map[*base.Viewer]string{cy: "dropped Cy Marsh", ben: " Cy Marsh"} {
		if who == cy {
			_ = must(e.Sight(ctx, who))(t)
		}
		row := must(e.Get(ctx, who, "case", other, []string{"fix", "escalated_by_id"}))(t)
		if got := fmt.Sprint(base.Str(row["fix"]), " ", row["escalated_by_id.name"]); got != want {
			t.Errorf("%s's case says of its fix: %q; want %q", who.Name, got, want)
		}
	}
	news.Did, news.Stand = "changed", base.Stand{Tone: "out", Over: true}
	must(e.HearBond(ctx, e.LinkedApp(tracker), tracker, news))(t)
	for who, want := range map[*base.Viewer]int{cy: 1, ben: 0} {
		n := 0
		for _, view := range must(e.CaseViews(ctx, who, 0))(t) {
			if view.Name == "fixed" {
				n = int(view.Count)
			}
		}
		if page := must(e.CaseQueue(ctx, who, "fixed", 0, nil, "", 0))(t); n != want || len(page.Records) != want {
			t.Errorf("%s has %d cases whose fix is out, %d in the list; want %d", who.Name, n, len(page.Records), want)
		}
	}
	notes := must(e.CaseConversation(ctx, cy, other, 0, 0))(t).Items
	if last := notes[len(notes)-1]; last.Kind != "note" || !strings.Contains(fmt.Sprintf("%+v", last), "Priya Shah · Projects") || !strings.Contains(fmt.Sprintf("%+v", last), "new") {
		t.Errorf("what was written for support arrived as %+v", last)
	}
}
