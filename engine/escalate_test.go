package engine

import (
	"cmp"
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
	if want := fmt.Sprintf(`The CRM add_issue {"for":{"id":%d,"kind":"case"},"issues":[{"description":"","found_in__c":"Shop","priority":"Low","project":"WEB","reporter":"a","summary":"Cold oven","type":"Task"}]}`, cold); !slices.Contains(there.asked, want) {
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
		if heard := must(e.HearBond(ctx, e.LinkedApp(tracker), tracker, n))(t); !heard.Bound {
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

// theMaker is a tracker that makes issues, one for each case it is asked for, and fails once where it is told to.
type theMaker struct {
	*theTracker
	shut  bool // to an app that comes by itself
	fails string
	made  map[string]int
	bound []string
}

func (s *theMaker) AsUs(_ context.Context, _, tool string, args any) (string, error) {
	raw, _ := json.Marshal(args)
	var in struct {
		For json.RawMessage
		ID  int
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return "", err
	}
	broken := s.fails == tool
	if broken {
		s.fails = ""
	}
	switch tool {
	case "list_projects":
		if s.shut {
			return `{"records": [{"key": "WEB", "name": "Web shop", "types": ["Task"]}]}`, nil
		}
	case "add_issue":
		of := cmp.Or(string(in.For), fmt.Sprint("nobody's ", len(s.made)))
		if s.made[of] == 0 {
			s.made[of] = 440 + len(s.made)
		}
		if broken {
			return "", &base.Error{Status: 504, Text: "It didn’t answer in time."}
		}
		return fmt.Sprintf(`{"issues": [{"id": %d, "key": "PAY-%[1]d"}]}`, s.made[of]), nil
	case "bind_record":
		if broken {
			return "", &base.Error{Status: 403, Text: "Not with nobody there."}
		}
		s.bound = append(s.bound, fmt.Sprint("PAY-", in.ID))
		return `{"stand": {"tone": "todo"}}`, nil
	}
	return s.answers[tool], nil
}

// However the step is stopped between making its issue and linking it, trying again links that issue, and none is made beside it.
func TestAStepTriedAgainMakesNoSecondIssue(t *testing.T) {
	e := start(t)
	there := &theMaker{theTracker: &theTracker{answers: map[string]string{
		"list_projects":    `{"records": [{"key": "WEB", "name": "Web shop", "types": ["Task"]}, {"key": "PAY", "name": "Payments", "types": ["Bug", "Task"], "bug": "Bug"}]}`,
		"read_issue_needs": `{"fields": []}`, "hear_bound": `{"is_bound": true}`,
	}}, made: map[string]int{}}
	e.Siblings = there
	ok(t, e.AskLinked(ctx))
	step := func(own *EscalateStep) base.FlowSpec {
		return base.FlowSpec{Name: "Hand on", Object: "case", Trigger: "by_hand", Steps: []base.Step{{Do: "escalate", Own: own}}}
	}
	const letIn = "PAY isn’t open to the CRM by itself yet. In Projects, add it under that project’s Access"
	there.shut = true
	if _, err := e.SaveFlow(ctx, ana, step(&EscalateStep{Project: "PAY"})); err == nil || !strings.Contains(fmt.Sprint(err.(*base.Error).Fields), "steps.0.project") || !strings.Contains(fmt.Sprint(err.(*base.Error).Fields), letIn) {
		t.Errorf("a step into a project that isn't open to the app by itself: %v", err)
	}
	there.shut = false
	if _, err := e.SaveFlow(ctx, ana, step(&EscalateStep{Project: "PAY", Type: "Epic"})); err == nil || !strings.Contains(fmt.Sprint(err.(*base.Error).Fields), "steps.0.type PAY has no Epic") {
		t.Errorf("a step that makes what the project has none of: %v", err)
	}
	if _, err := e.Escalating(ctx, cy, must(e.Create(ctx, cy, "case", map[string]any{"subject": "Elsewhere", "owner_team_id": 2}))(t), "SHUT", ""); err == nil || !strings.Contains(err.Error(), "You can’t make issues in SHUT") {
		t.Errorf("a case escalated to a project that takes none from its agent: %v", err)
	}
	flow := must(e.SaveFlow(ctx, ana, step(&EscalateStep{Project: "PAY"})))(t)
	ok(t, e.SwitchFlow(ctx, ana, flow, true, 0))
	for i, x := range []struct{ what, fails, says string }{
		{"linking is refused", "bind_record", "PAY-440 was made, but linking it to the case failed: Not with nobody there."},
		{"the answer is lost", "add_issue", "didn’t answer in time"},
		{"the app isn't let in", "", letIn},
	} {
		kase := must(e.Create(ctx, cy, "case", map[string]any{"subject": x.what, "owner_team_id": 2}))(t)
		there.fails, there.shut = x.fails, x.fails == ""
		_ = must(e.RunFlow(ctx, ana, flow, []int64{kase}, nil))(t)
		e.drain(t)
		var run int64
		var said string
		ok(t, e.DB().QueryRow(`SELECT id, error FROM flow_run WHERE record_id = ? AND state = 'failed'`, kase).Scan(&run, &said))
		if !strings.Contains(said, x.says) {
			t.Errorf("%s: the run says %q; want %q", x.what, said, x.says)
		}
		there.shut = false
		ok(t, e.RetryRun(ctx, ana, run))
		e.drain(t)
		if n := e.count(t, `SELECT count(*) FROM bond WHERE record_id = ? AND ref = ?`, kase, 440+i); n != 1 || len(there.made) != i+1 {
			t.Errorf("%s: tried again, it is linked to %d, and %v were made", x.what, n, there.made)
		}
	}
}

// Closed as the same as another, an issue brings no fix and rules none out: its case's owner and whoever escalated it are told that much,
// each reads which one it is as the tracker lets them, and they hear of the end when that comes.
func TestAnIssueThatIsTheSameAsAnother(t *testing.T) {
	e := start(t)
	there := &theTracker{answers: map[string]string{"hear_bound": `{"is_bound": true}`,
		"bind_record": `{"record": {"id": 70, "key": "PAY-7", "title": "Same oven"}, "stand": {"tone": "progress"}}`,
		"read_bound":  `{"ids": [70], "records": [{"id": 70, "key": "PAY-7", "title": "Same oven", "status": "Duplicate", "note": "The same as PAY-399, In progress", "tone": "same"}]}`,
	}}
	e.Siblings = there
	ok(t, e.AskLinked(ctx))
	kase := must(e.Create(ctx, cy, "case", map[string]any{"subject": "Oven won't heat", "owner_team_id": 2}))(t)
	must(e.Bind(ctx, cy, "case", kase, tracker, issue, 70))(t)
	ok(t, e.Update(ctx, ana, "case", kase, map[string]any{"owner_id": 2}, nil))
	hears := func(tone string, over bool) {
		must(e.HearBond(ctx, e.LinkedApp(tracker), tracker, base.News{Object: "case", ID: kase, Kind: issue, From: 70, Did: "changed", Stand: base.Stand{Tone: tone, Over: over}}))(t)
		e.drain(t)
	}
	told := func() string {
		out := []string{}
		ok(t, base.Each(ctx, e.DB(), `SELECT u.name || ' ' || n.kind || ' ' || n.body FROM notification n JOIN _user u ON u.id = n.user_id WHERE n.record_id = ? AND n.kind IN ('flow', 'same_issue') ORDER BY n.id, u.name`, []any{kase}, func(rows *sql.Rows) error {
			var one string
			err := rows.Scan(&one)
			out = append(out, one)
			return err
		}))
		if _, err := e.DB().Exec(`DELETE FROM notification`); err != nil {
			t.Fatal(err)
		}
		return strings.Join(out, ", ")
	}
	for _, x := range []struct {
		tone string
		over bool
		want string
	}{
		{"same", false, "Ben Hale same_issue , Cy Marsh same_issue "},
		{"same", false, ""},
		{"out", true, "Ben Hale flow The fix for “Oven won't heat” is out. Let the customer know., Cy Marsh flow The fix for “Oven won't heat” is out. Let the customer know."},
		{"same", false, "Ben Hale same_issue , Cy Marsh same_issue "},
		{"dropped", true, "Ben Hale flow No fix is coming for “Oven won't heat”: its issue was closed. The case says why, in words for the customer., Cy Marsh flow No fix is coming for “Oven won't heat”: its issue was closed. The case says why, in words for the customer."},
	} {
		hears(x.tone, x.over)
		if got := told(); got != x.want {
			t.Errorf("once it is %s they are told %q; want %q", x.tone, got, x.want)
		}
	}
	hears("same", false)
	says := func() any {
		bell, _, err := e.Bell(ctx, cy, 0, 10)
		if err != nil || len(bell) != 1 {
			t.Fatalf("Cy's bell has %+v, %v", bell, err)
		}
		return bell[0].Says
	}
	if got := says(); got != "PAY-7: The same as PAY-399, In progress" {
		t.Errorf("Cy's bell says %v", got)
	}
	there.answers["read_bound"] = `{"ids": [], "records": []}`
	if got := says(); got != nil {
		t.Errorf("to someone who may not read it there, the bell says %v", got)
	}
}

// Beside a linked app's sample, two of the sample's cases are linked to that one's issues: whichever came first, once, and to nothing real.
// A sample taken out goes from both sides, and leaves no word of it.
func TestTheSampleMeetsTheTrackers(t *testing.T) {
	e, theirs := moving(t), &theirIssues{}
	e.Siblings = theirs
	ok(t, e.AskLinked(ctx))
	must(e.LoadSample(ctx, ana))(t)
	namesake := must(e.Create(ctx, ana, "case", map[string]any{"subject": "Two invoices for one order"}))(t)
	links := func(when string, want int, refs string) {
		t.Helper()
		n := must(e.LinkSample(ctx, ana))(t)
		var got string
		ok(t, e.DB().QueryRow(`SELECT coalesce(group_concat(ref, ' '), '') FROM (SELECT ref FROM bond WHERE gone_at IS NULL ORDER BY ref)`).Scan(&got))
		if stray := e.count(t, `SELECT count(*) FROM bond WHERE record_id = ?`, namesake); n != want || got != refs || stray != 0 {
			t.Errorf("%s: %d linked, to %q, %d of a real case; want %d, to %q", when, n, got, stray, want, refs)
		}
	}
	of := func(ref int64) (kase int64) {
		ok(t, e.DB().QueryRow(`SELECT record_id FROM bond WHERE ref = ?`, ref).Scan(&kase))
		return
	}
	links("with no sample there", 0, "")
	theirs.from = 900
	links("once there is one", 2, "932 943")
	links("asked again", 0, "932 943")
	ok(t, e.Part(ctx, ana, "case", of(943), tracker, issue, 943))
	links("one of them unlinked by Ana", 0, "932")
	kase := of(932)
	must(e.HearBond(ctx, e.LinkedApp(tracker), tracker, base.News{Object: "case", ID: kase, Kind: issue, From: 932, Did: "gone"}))(t)
	if n := e.count(t, `SELECT (SELECT count(*) FROM bond WHERE record_id = ?1) + (SELECT count(*) FROM field_history WHERE event = 'bond' AND record_id = ?1)`, kase); n != 0 {
		t.Errorf("%d lines are left of a link to a sample that was taken out there", n)
	}
	theirs.from = 1900
	links("a sample put in there anew", 1, "1932")
	e.drain(t)
	theirs.told = nil
	must(e.RemoveSample(ctx, ana))(t)
	if e.drain(t); fmt.Sprint(theirs.told) != "[gone 1932]" {
		t.Errorf("the sample taken out here, the linked app was told %v", theirs.told)
	}
}

// theirIssues stands in for the linked app's sample: beside each record of it there is a real one of the same name, which comes first.
type theirIssues struct {
	from int64 // the first of its ids, or none of it is in
	told []string
}

func (s *theirIssues) Linked(context.Context) ([]base.Sibling, error) {
	return []base.Sibling{{Slug: tracker, Name: "Projects", Address: "https://projects.example"}}, nil
}

func (s *theirIssues) AsThem(_ context.Context, _ *base.Viewer, _, tool string, args any) (string, error) {
	raw, _ := json.Marshal(args)
	var in struct {
		Q, Object string
		ID        int64
		IDs       []int64
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return "", err
	}
	var out any
	switch tool {
	case "search":
		out = []map[string]any{{"id": 5, "object": in.Object, "title": in.Q}, {"id": s.from + int64(len(in.Q)), "object": in.Object, "title": in.Q, "is_sample": s.from > 0}}
	case "bind_record":
		out = base.Taken{Record: base.LinkedRecord{ID: in.ID}, Stand: base.Stand{Tone: "progress"}}
	default:
		records := []base.LinkedRecord{}
		for _, id := range in.IDs {
			records = append(records, base.LinkedRecord{ID: id, Title: "Theirs"})
		}
		out = map[string]any{"ids": in.IDs, "records": records}
	}
	said, err := json.Marshal(out)
	return string(said), err
}

func (s *theirIssues) AsUs(_ context.Context, _, _ string, args any) (string, error) {
	n := args.(base.News)
	s.told = append(s.told, fmt.Sprint(n.Did, " ", n.ID))
	return `{"is_bound": true}`, nil
}
