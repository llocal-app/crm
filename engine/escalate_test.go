package engine

import (
	"context"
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
		"list_projects": `{"records": [{"key": "PAY", "name": "Payments", "types": ["Story", "Bug"]}, {"key": "WEB", "name": "Web shop", "types": ["Task"]}], "priorities": ["Highest", "High", "Medium", "Low", "Lowest"]}`,
		"add_issue":     `{"key": "WEB-7", "issues": [{"id": 70, "key": "WEB-7"}]}`,
		"bind_record":   `{"record": {"id": 70, "key": "WEB-7", "title": "Oven won't heat", "address": "/browse/WEB-7"}, "stand": {"tone": "todo"}}`,
		"hear_bound":    `{"is_bound": true}`,
	}}
	e.Siblings = there
	ok(t, e.AskLinked(ctx))
	acme := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme Supply"}))(t)
	kase := must(e.Create(ctx, cy, "case", map[string]any{"subject": "Oven won't heat", "description": "It stopped.\n# 1 oven of 3\nAsk [@Ana](mention:1)", "priority": "Urgent", "account_id": acme, "owner_team_id": 2}))(t)
	other := must(e.Create(ctx, cy, "case", map[string]any{"subject": "Same oven", "account_id": acme, "owner_team_id": 2}))(t)

	is := must(e.Escalate(ctx, cy, kase, Escalation{Project: "WEB", Type: "Task"}))(t)
	if is.Key != "WEB-7" || is.Address != "https://projects.example/browse/WEB-7" {
		t.Errorf("the issue is %+v", is)
	}
	made := there.asked[slices.IndexFunc(there.asked, func(s string) bool { return strings.Contains(s, "add_issue") })]
	if want := `Cy Marsh add_issue {"issues":[{"description":"\u003e It stopped.\n\u003e\n\u003e \\# 1 oven of 3\n\u003e\n\u003e Ask \\[@Ana\\](mention:1)","priority":"Highest","project":"WEB","summary":"Oven won't heat","type":"Task"}]}`; made != want {
		t.Errorf("the issue was made with\n%s\nwant\n%s", made, want)
	}
	if strings.Contains(strings.Join(there.asked, " "), "Acme") {
		t.Errorf("the customer's name went along: %v", there.asked)
	}
	if next := must(e.Escalating(ctx, cy, other))(t); next.Project != "WEB" || next.Type != "Task" || next.Priority != "Medium" {
		t.Errorf("the team's next one starts with %+v", next.Escalation)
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
	ok(t, e.MergeCase(ctx, cy, kase, other))
	news := base.News{Object: "case", ID: other, Kind: issue, From: 70}
	for _, x := range []base.News{{Did: "changed", Stand: base.Stand{Tone: "progress"}}, {Did: "changed", Stand: base.Stand{Tone: "done", Over: true}}, {Did: "released", Stand: base.Stand{Tone: "done", Over: true}}, {Did: "said", Words: "A **new** fuse", By: "Priya Shah"}} {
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
	notes := must(e.CaseConversation(ctx, cy, other, 0, 0))(t).Items
	if last := notes[len(notes)-1]; last.Kind != "note" || !strings.Contains(fmt.Sprintf("%+v", last), "Priya Shah · Projects") || !strings.Contains(fmt.Sprintf("%+v", last), "new") {
		t.Errorf("what was written for support arrived as %+v", last)
	}
}
