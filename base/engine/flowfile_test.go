package engine

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// A flow leaves as a file and comes in switched off, naming by name what has another number there, and gives whoever brings
// it in nothing they could not have made themselves.
func TestAFlowTravelsAlone(t *testing.T) {
	there, farThere, _ := newKept(t)
	ctx := t.Context()
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const hook = `INSERT INTO webhook (id, kind, name, url, secret) VALUES (%d, 'call', 'Yard', 'https://yard.example/hook', x'00')`
	_, err := there.db.Exec(fmt.Sprintf(hook, 1))
	ok(err)
	away := there.make("berth", map[string]any{"name": "C2"})
	flow, err := there.SaveFlow(ctx, there.ada, FlowSpec{Name: "Move her", Object: "boat", Trigger: "changed", Criteria: "length > 8", Steps: []Step{
		{Do: "set", Values: map[string]any{"berth_id": away, "stage_id": there.Catalog().stageNamed("boat", "Laid up").ID, "owner_id": 2}}, {Do: "call", Webhook: 1, Path: "/moved"}, {Do: "create", Object: "voyage", Values: map[string]any{"boat_id": there.old}}}})
	ok(err)
	ok(there.LabelFlow(ctx, there.ada, flow, []string{" Winter  yard ", "winter yard", "Moves"}))
	out, err := there.FlowOut(ctx, there.ada, flow)
	ok(err)
	raw, _ := json.Marshal(out)
	if strings.Contains(string(raw), "yard.example") || fmt.Sprint(out.Labels) != "[Winter yard Moves]" {
		t.Errorf("the file: %s", raw)
	}
	carried := func(change func(*FlowFile)) FlowFile {
		var f FlowFile
		ok(json.Unmarshal(raw, &f))
		change(&f)
		return f
	}
	// Elsewhere what has these names has other numbers.
	for _, sql := range []string{`UPDATE webhook SET name = 'Old yard'`, fmt.Sprintf(hook, 5), `UPDATE _user SET email = 'x' || email WHERE id = 2`, `UPDATE _user SET email = 'bo@harbor.example' WHERE id = 4`} {
		_, err := there.db.Exec(sql)
		ok(err)
	}
	ok(there.Update(ctx, there.ada, "berth", away, map[string]any{"name": "C3"}, nil))
	slip := there.make("berth", map[string]any{"name": "C2"})
	in, err := there.FlowIn(ctx, there.ada, carried(func(*FlowFile) {}), nil)
	ok(err)
	f, err := there.Flow(ctx, there.ada, in)
	ok(err)
	step := f.Versions[0].Steps
	if f.On || f.Name != "Move her 2" || len(f.Versions[0].Problems) > 0 || fmt.Sprint(f.Labels) != "[Winter yard Moves]" || WholeNum(step[0].Values["berth_id"]) != slip || WholeNum(step[0].Values["owner_id"]) != 4 || step[1].Webhook != 5 || WholeNum(step[2].Values["boat_id"]) != there.old || f.Versions[0].Criteria != "length > 8" {
		t.Errorf("it came in as %+v", f)
	}

	// Whoever keeps a berth brings one in for it: what only an Admin has a flow do is there, and doesn't start.
	kept, err := there.FlowIn(ctx, there.cal, carried(func(f *FlowFile) {}), []int64{there.berth})
	ok(err)
	mine, err := there.Flow(ctx, there.cal, kept)
	ok(err)
	if step := mine.Versions[0].Steps; mine.On || step[1].Webhook != 0 || step[2].Values["boat_id"] != nil {
		t.Errorf("Cal's flow names what he can't see: %+v", mine.Versions[0])
	}
	if err := there.SwitchFlow(ctx, there.cal, kept, true, 0); err == nil {
		t.Error("Cal's flow calls out")
	}
	named := carried(func(f *FlowFile) {
		f.Steps = json.RawMessage(`[{"do": "call", "webhook": 5}, {"do": "set", "values": {"owner_id": 1}}]`)
	})
	byNumber, err := there.FlowIn(ctx, there.cal, named, []int64{there.berth})
	ok(err)
	if f, _ := there.Flow(ctx, there.cal, byNumber); f.Versions[0].Steps[0].Webhook != 0 || f.Versions[0].Steps[1].Values["owner_id"] != nil {
		t.Errorf("a number in a file means whatever has it here: %+v", f.Versions[0].Steps)
	}
	if n := there.one(`SELECT count(*) FROM flow_version v JOIN flow f ON f.id = v.flow_id WHERE by_admin = 1 AND f.id IN (?, ?)`, in, kept); n != "0" {
		t.Errorf("%s brought in count as an Admin's own words", n)
	}

	for attack, try := range map[string]struct {
		as     *Viewer
		within []int64
		file   FlowFile
		want   string
	}{
		"one of the company's by whoever keeps a berth": {there.cal, nil, carried(func(*FlowFile) {}), "Only an Admin"},
		"one for a berth that isn't theirs":             {there.cal, []int64{farThere}, carried(func(*FlowFile) {}), "whoever looks after it"},
		"another app's":                                 {there.ada, nil, carried(func(f *FlowFile) { f.App = "crm" }), "no flow of"},
		"no flow at all":                                {there.ada, nil, FlowFile{App: "harbor"}, "needs a name"},
		"a start nobody knows":                          {there.ada, nil, carried(func(f *FlowFile) { f.Trigger = "exec" }), "When is one of"},
		"steps that are none":                           {there.ada, nil, carried(func(f *FlowFile) { f.Steps = json.RawMessage(`{"do": 1}`) }), "can’t be read"},
		"more steps than a flow has": {there.ada, nil, carried(func(f *FlowFile) {
			f.Steps = json.RawMessage("[" + strings.Repeat(`{"do": "log"},`, 50) + `{"do": "log"}]`)
		}), "1 to 50"},
		"the app's own roles": {there.cal, []int64{there.berth}, carried(func(f *FlowFile) { f.Terms = json.RawMessage(`{"roles": ["admin"]}`) }), "holds what it is given there"},
		"labels without end":  {there.ada, nil, carried(func(f *FlowFile) { f.Labels = []string{strings.Repeat("a", 41)} }), "40 characters"},
	} {
		if _, err := there.FlowIn(ctx, try.as, try.file, try.within); err == nil || !strings.Contains(err.Error(), try.want) {
			t.Errorf("%s: %v", attack, err)
		}
	}
	for does, err := range map[string]error{"labels": there.LabelFlow(ctx, there.cal, in, nil), "takes out": func() error { _, err := there.FlowOut(ctx, there.cal, in); return err }()} {
		if err == nil || err.Error() != notThere().Error() {
			t.Errorf("Cal %s one of the company's: %v", does, err)
		}
	}
}
