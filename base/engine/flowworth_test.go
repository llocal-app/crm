package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/llocal-app/crm/base/values"
)

// slowly is a text of so much work, and little to show for it.
func slowly(work int) string {
	const each = 90_000
	return `{{name.replace("Tern", "` + strings.Repeat("a", each) + `")` + strings.Repeat(".reverse", work/each/2) + `.length}}`
}

// A text that takes long is worked out while nobody waits for it, all of a run's take no more than a run may, and what the Ifs
// of flows take of somebody's change has an end.
func TestNobodyWaitsForAText(t *testing.T) {
	y := newQuay(t)
	defer func(was time.Duration) { moment = was }(moment)
	moment = time.Hour
	var asked []bool
	length := 100
	y.Fact("moment", Fact{Sample: "x", Read: func(d *Doing) (any, error) {
		asked = append(asked, d.W != nil)
		return "now", nil
	}})
	change := func() {
		t.Helper()
		length++
		if err := y.Update(t.Context(), y.ada, "boat", y.tern, map[string]any{"length": length}, nil); err != nil {
			t.Fatal(err)
		}
	}
	runs := func(what string, spec FlowSpec, want string, during ...bool) string {
		t.Helper()
		asked = nil
		spec.Name, spec.Object, spec.Trigger = what, "boat", "changed"
		flow := y.on(spec)
		change()
		y.drain()
		if got := y.said(flow); !strings.HasPrefix(got, want) {
			t.Errorf("%s: %.300s; want %s", what, got, want)
		}
		if fmt.Sprint(asked) != fmt.Sprint(during) {
			t.Errorf("%s: asked in its write %v, want %v", what, asked, during)
		}
		if err := y.SwitchFlow(t.Context(), y.ada, flow, false, 0); err != nil {
			t.Fatal(err)
		}
		return y.said(flow)
	}
	logs := func(message string) []Step { return []Step{{Do: "log", Message: message}} }
	runs("a short text", FlowSpec{Steps: logs("It is {{moment}}")}, "done:\nIt is now", true)
	runs("a long one", FlowSpec{Steps: logs(slowly(3*momentWork) + " {{moment}}")}, "done:\n90000 now", false)
	runs("a long one in an If", FlowSpec{Steps: []Step{{Do: "log", Message: "yes", Match: []Filter{{slowly(3*momentWork) + "{{moment}}", "matches", "^90000now$"}}}}}, "done:\nyes", false, false)
	runs("more than a run may", FlowSpec{Steps: append(logs(strings.Repeat(slowly(values.WorkMost), 3)), logs("then")...)}, "held:\nHeld back: its texts take more work than one run of a flow may do")
	for range 60 {
		y.make("repair", map[string]any{"boat_id": y.tern, "hours": 1})
	}
	said := runs("a little for each of many", FlowSpec{Steps: []Step{{Do: "each", Over: "repair:boat_id", Steps: logs(strings.ReplaceAll(slowly(runWork/40), "{{name", "{{boat.name"))}}}, "held:\n63 repairs")
	if n := strings.Count(said, "90000"); n < 10 || n > 41 {
		t.Errorf("it went on for %d of them", n)
	}

	asked = nil
	for n := range 12 {
		y.on(FlowSpec{Name: fmt.Sprint("If ", n), Object: "boat", Trigger: "changed", Terms: Terms{Match: []Filter{{slowly(700_000) + "{{moment}}", "=", "never"}}}, Steps: logs("x")})
	}
	light := y.on(FlowSpec{Name: "Light", Object: "boat", Trigger: "changed", Terms: Terms{Match: []Filter{{"{{Name}}", "=", "tern"}}}, Steps: logs("light")})
	change()
	y.drain()
	if len(asked) == 0 || len(asked) > 3 {
		t.Errorf("the change waited for the Ifs of %d flows", len(asked))
	}
	if got := y.said(light); got != "done:\nlight" {
		t.Errorf("a flow with a light If: %s", got)
	}
	if got := y.one(`SELECT count(*) FROM flow_run WHERE outcome = 'unmet' AND error = ?`, errIf.Text); got != fmt.Sprint(12-len(asked)+1) {
		t.Errorf("%s flows say that their If took too long, and %d were asked whole", got, len(asked)-1)
	}
}

// A flow with much to work out has other work go first between its texts, and works none of them out twice.
func TestOtherWorkGoesBetweenTexts(t *testing.T) {
	y, order := newQuay(t), []string{}
	defer func(was time.Duration) { apiece = was }(apiece)
	apiece = 0
	for _, name := range []string{"one", "two", "three"} {
		y.Fact(name, Fact{Sample: "x", Read: func(d *Doing) (any, error) { order = append(order, name); return name, nil }})
	}
	flow := y.on(FlowSpec{Name: "Much", Object: "boat", Trigger: "changed", Steps: []Step{{Do: "log", Message: slowly(textWork/3) + " {{three}}",
		Match: []Filter{{slowly(textWork/3) + "{{one}}", "=", "90000one"}, {slowly(textWork/3) + "{{two}}", "=", "90000two"}}}}})
	y.Handle("mail", func(_ context.Context, j *Job) error {
		order, j.Next = append(order, "mail"), y.Now()
		return nil
	})
	if err := y.Queue(t.Context(), y.db, "mail", "", y.Now()); err != nil {
		t.Fatal(err)
	}
	if err := y.Update(t.Context(), y.ada, "boat", y.tern, map[string]any{"length": 9}, nil); err != nil {
		t.Fatal(err)
	}
	for range 40 {
		if _, err := y.Work(t.Context()); err != nil {
			t.Fatal(err)
		}
		now := y.Now().Add(time.Second)
		y.Now = func() time.Time { return now }
	}
	texts := slices.DeleteFunc(slices.Clone(order), func(what string) bool { return what == "mail" })
	if y.said(flow) != "done:\n90000 three" || fmt.Sprint(slices.Compact(texts)) != "[one two three]" {
		t.Errorf("%s, having worked out %v", y.said(flow), texts)
	}
	if all := strings.Join(slices.Compact(order), " "); !strings.Contains(all, "one mail two mail three") {
		t.Errorf("mail waits: %s", all)
	}
}

// What was worked out before the write is of the record as it was then. Where that, or another it read, has changed since, it is
// worked out anew, and never acted on.
func TestAnIfIsAskedOfWhatStands(t *testing.T) {
	y, times := newQuay(t), 0
	var change func()
	y.Fact("meanwhile", Fact{Sample: "", Read: func(d *Doing) (any, error) {
		if d.W == nil {
			times++
			change()
		}
		return "", nil
	}})
	set := func(object string, id int64, values map[string]any) {
		t.Helper()
		if err := y.Update(t.Context(), y.ada, object, id, values, nil); err != nil {
			t.Fatal(err)
		}
	}
	// Each If is read once to be checked and once for what it says: this comes after both, the first time.
	first := func(do func()) func() {
		return func() {
			if times == 2 {
				do()
			}
		}
	}
	for what, x := range map[string]struct {
		asks, holds string
		change      func()
		want        string
		times       int
	}{
		"nothing changes":          {"{{Length}}", "5", func() {}, "done:\nsmall", 1},
		"the record changes":       {"{{Length}}", "5", first(func() { set("boat", y.tern, map[string]any{"length": 50_000}) }), "nothing:\nSkipped: its condition wasn’t met.", 2},
		"another it reads changes": {"{{berth.name}}", "A4", first(func() { set("berth", y.berth, map[string]any{"name": "Z9"}) }), "nothing:\nSkipped: its condition wasn’t met.", 2},
		"it changes each time":     {"{{Length}}", "5", func() { set("boat", y.tern, map[string]any{"length": 100 + times}) }, "held:\nHeld back: what its texts read changed each time they were worked out", againMost + 1},
		"one it doesn't read does": {"{{Length}}", "5", func() { set("boat", y.old, map[string]any{"length": 100 + times}) }, "done:\nsmall", 1},
	} {
		flow := y.on(FlowSpec{Name: what, Object: "boat", Trigger: "field_becomes", Detail: Detail{Field: "rig", Value: "Ketch"},
			Steps: []Step{{Do: "log", Message: "small", Match: []Filter{{slowly(3*momentWork) + " " + x.asks + "{{meanwhile}}", "=", "90000 " + x.holds}}}}})
		change = func() {}
		set("berth", y.berth, map[string]any{"name": "A4"})
		set("boat", y.tern, map[string]any{"length": 5, "rig": "Sloop"})
		times, change = 0, x.change
		set("boat", y.tern, map[string]any{"rig": "Ketch"})
		y.drain()
		if got := y.said(flow); got != x.want || times != 2*x.times {
			t.Errorf("%s: worked out %d times, and then %s; want %d, %s", what, times/2, got, x.times, x.want)
		}
		if err := y.SwitchFlow(t.Context(), y.ada, flow, false, 0); err != nil {
			t.Fatal(err)
		}
	}
}

// A run's log is for reading: it has an end, and so has a page of runs.
func TestALogHasAnEnd(t *testing.T) {
	y := newQuay(t)
	long := strings.Repeat("é", 60_000)
	var steps []Step
	for range 45 {
		steps = append(steps, Step{Do: "log", Message: long})
	}
	many := y.on(FlowSpec{Name: "Many steps", Object: "boat", Trigger: "changed", Steps: steps})
	each := y.on(FlowSpec{Name: "Each", Object: "berth", Trigger: "changed", Steps: []Step{{Do: "each", Over: "boat:berth_id", Steps: steps[:40]}}})
	for n := range 8 {
		y.make("boat", map[string]any{"name": fmt.Sprint("Boat ", n), "berth_id": y.berth, "length": 7})
		if err := y.Update(t.Context(), y.ada, "boat", y.tern, map[string]any{"length": n + 20}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := y.Update(t.Context(), y.ada, "berth", y.berth, map[string]any{"name": "B1"}, nil); err != nil {
		t.Fatal(err)
	}
	y.drain()
	size := func(what any, err error) int {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(what)
		return len(raw)
	}
	runs, err := y.Runs(t.Context(), y.ada, many, 0, 0)
	if n := size(runs, err); len(runs) != 8 || n < logMost || n > 4*logMost {
		t.Errorf("a page of %d runs is %d KB", len(runs), n>>10)
	}
	if n := size(y.FlowLog(t.Context(), y.ada, many, 0, "", "", 0)); n > 4*logMost {
		t.Errorf("a page of the log is %d KB", n>>10)
	}
	last, err := y.Run(t.Context(), y.ada, runs[7].ID)
	if n := size(last, err); n < 45*saidMost || len([]rune(last.Steps[44].Did)) != saidMost+1 {
		t.Errorf("one run by itself is %d KB, its last line %d letters", n>>10, len(last.Steps[44].Did))
	}
	if got := y.one(`SELECT sum(length(line)) < 2 * ? AND count(*) = 400 FROM flow_line l JOIN flow_run r ON r.id = l.flow_run_id JOIN flow_version v ON v.id = r.flow_version_id WHERE v.flow_id = ?`, logMost, each); got != "1" {
		t.Errorf("the log of one that did much is %s KB", y.one(`SELECT count(*) || ' lines, ' || sum(length(line)) / 1000 FROM flow_line`))
	}
}
