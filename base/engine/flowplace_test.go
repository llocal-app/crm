package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// Cal keeps the berth A4 and no other. A flow kept to it reads the boats there and none elsewhere.
func TestAFlowKeptToAPlace(t *testing.T) {
	y := newQuay(t)
	ctx := t.Context()
	far := y.make("berth", map[string]any{"name": "B1"})
	heron := y.make("boat", map[string]any{"name": "Heron", "length": 20, "berth_id": far})
	y.FlowsKeptTo(FlowPlaces{
		Object: "berth",
		Of: func(o *Object, row map[string]any) int64 {
			if o.Name == "boat" {
				return Num(row["berth_id"])
			}
			return 0
		},
		Keeps: func(_ context.Context, _ Queryer, v *Viewer, place int64) (bool, error) {
			return v.ID == y.cal.ID && place == y.berth, nil
		},
		Acts: func(_ context.Context, _ Queryer, f FlowSpec, _ *Viewer) (*Viewer, error) {
			return &Viewer{Name: f.Name, Roles: []string{"captain"}, Teams: f.Within}, nil
		},
	})
	y.Scope("boat", func(s *Select, rec string, _ Act) string {
		if s.Viewer().Admin {
			return ""
		}
		return fmt.Sprintf("EXISTS (SELECT 1 FROM boat x WHERE x.id = %s.id AND x.berth_id IN (%s))", rec, Ints(append([]int64{0}, s.Viewer().Teams...)))
	})
	log := []Step{{Do: "each", Object: "boat", Steps: []Step{{Do: "log", Message: "{{Name}}"}}}}
	spec := FlowSpec{Name: "Here", Object: "boat", Trigger: "changed", Within: []int64{y.berth}, Steps: log}
	id, err := y.SaveFlow(ctx, y.cal, spec)
	if err == nil {
		err = y.SwitchFlow(ctx, y.cal, id, true, 0)
	}
	if err != nil {
		t.Fatal(err)
	}
	company := y.on(FlowSpec{Name: "Here", Object: "boat", Trigger: "changed", Steps: []Step{{Do: "log", Message: "any"}}})
	for _, boat := range []int64{y.tern, heron} {
		if err := y.Update(ctx, y.ada, "boat", boat, map[string]any{"length": 9}, nil); err != nil {
			t.Fatal(err)
		}
	}
	y.drain()
	if got := y.said(id); got != "done:\n2 boats\nDid it for 2 records\n- GullGull\n- TernTern" {
		t.Errorf("a flow of the berth A4 did %s", got)
	}
	if got := y.said(company); got != "done:\nany\ndone:\nany" {
		t.Errorf("one of the company's, of the same name, did %s", got)
	}

	refuses := func(does, want string, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", does, err)
		}
	}
	elsewhere := spec
	elsewhere.Name, elsewhere.Within = "There", []int64{far}
	_, err = y.SaveFlow(ctx, y.cal, elsewhere)
	refuses("a flow for another berth", "whoever looks after it", err)
	elsewhere.Within = nil
	_, err = y.SaveFlow(ctx, y.cal, elsewhere)
	refuses("a flow of the company's", "Only an Admin", err)
	moved := spec
	moved.ID, moved.Within = id, []int64{far, y.berth}
	if _, err := y.SaveFlow(ctx, y.cal, moved); err != nil || y.one(`SELECT within FROM flow WHERE id = ?`, id) != fmt.Sprintf("[%d]", y.berth) {
		t.Errorf("Cal moved the flow: %v", err)
	}
	calls := spec
	calls.ID, calls.Steps = id, []Step{{Do: "call", Webhook: 1}}
	_, err = y.SaveFlow(ctx, y.cal, calls)
	refuses("a call out", "Only an Admin lets a flow call", err)
	roles := spec
	roles.ID, roles.Roles = id, []string{"admin"}
	_, err = y.SaveFlow(ctx, y.cal, roles)
	refuses("the app's own roles", "holds what it is given there", err)
	for does, try := range map[string]func(flow int64) error{
		"reads":      func(flow int64) error { _, err := y.Flow(ctx, y.cal, flow); return err },
		"switches":   func(flow int64) error { return y.SwitchFlow(ctx, y.cal, flow, false, 0) },
		"removes":    func(flow int64) error { return y.RemoveFlow(ctx, y.cal, flow) },
		"gives a":    func(flow int64) error { _, err := y.FlowAddress(ctx, y.cal, flow); return err },
		"reads runs": func(flow int64) error { _, err := y.Runs(ctx, y.cal, flow, 0, 0); return err },
	} {
		mine, gone := try(company), try(999)
		if mine == nil || gone == nil || mine.Error() != gone.Error() {
			t.Errorf("Cal %s one of the company's flows: %v, and one that isn't there: %v", does, mine, gone)
		}
	}
	page, err := y.FlowLog(ctx, y.cal, 0, y.berth, "", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range page.Entries {
		if e.Run != nil && e.Run.Flow != id || e.Change != nil && e.Change.Flow != id {
			t.Errorf("the berth's log tells of another flow: %+v", e)
		}
	}
	all, err := y.Flows(ctx, y.cal, y.berth)
	if err != nil || len(all) != 2 || all[0].Change == all[1].Change {
		t.Errorf("the berth's flows: %+v, %v", all, err)
	}
}

// A bundle from before a flow had a place says nothing of one, and its flows are the company's.
func TestAFlowFromABundleHasItsPlaceOrStays(t *testing.T) {
	flow := setupTables[slices.IndexFunc(setupTables, func(s SetupTable) bool { return s.Table == "flow" })]
	for name, x := range map[string]struct {
		row   map[string]any
		comes bool
	}{
		"from before":     {map[string]any{}, true},
		"the company's":   {map[string]any{"within": []any{}}, true},
		"of what is gone": {map[string]any{"within": []any{map[string]any{"record": "berth:1"}}}, false},
		"a bare number":   {map[string]any{"within": "[1]"}, false},
	} {
		flow.IDs(nil, x.row, func(string, any) any { return nil })
		if err := flow.Fits(t.Context(), nil, x.row); (err == nil) != x.comes {
			t.Errorf("%s: %v", name, err)
		}
	}
}
