package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// newKept is the quay where Cal keeps the berth A4 and no other, until keeps says so. A flow kept to a berth reads the boats
// there and none elsewhere, and deletes none.
func newKept(t *testing.T) (y *quay, far int64, keeps map[int64]bool) {
	y = newQuay(t)
	far = y.make("berth", map[string]any{"name": "B1"})
	keeps = map[int64]bool{y.berth: true}
	if _, err := y.db.Exec(`INSERT INTO _user (id, llocal_id, name, email, is_owner) VALUES (4, 'd', 'Dee', 'dee@harbor.example', 0)`); err != nil {
		t.Fatal(err)
	}
	y.practice()
	y.FlowsKeptTo(FlowPlaces{
		Object: "berth",
		Of: func(o *Object, row map[string]any) int64 {
			if o.Name == "boat" {
				return Num(row["berth_id"])
			}
			return 0
		},
		Keeps: func(_ context.Context, _ Queryer, v *Viewer, place int64) (bool, error) {
			return v.ID == y.cal.ID && keeps[place], nil
		},
		Keepers: func(context.Context, Queryer, int64) ([]int64, error) { return []int64{4}, nil },
		Page: func(_ context.Context, _ Queryer, place int64) (string, error) {
			return fmt.Sprint("/berths/", place), nil
		},
		Acts: func(_ context.Context, _ Queryer, f FlowSpec) (*Viewer, error) {
			return &Viewer{Name: f.Name, Roles: []string{"captain"}, Teams: f.Within}, nil
		},
	})
	y.Scope("boat", func(s *Select, rec string, act Act) string {
		if s.Viewer().Admin {
			return ""
		} else if act == ToDelete {
			return "0"
		}
		return fmt.Sprintf("EXISTS (SELECT 1 FROM boat x WHERE x.id = %s.id AND x.berth_id IN (%s))", rec, Ints(append([]int64{0}, s.Viewer().Teams...)))
	})
	return y, far, keeps
}

// oneTool is an app linked to the quay that lets its flows add something.
type oneTool struct{}

func (oneTool) Linked(context.Context) ([]Sibling, error) {
	return []Sibling{{Slug: "yard", Name: "Yard", Address: "https://yard.example"}}, nil
}

func (oneTool) AsThem(_ context.Context, _ *Viewer, _, tool string, _ any) (string, error) {
	return map[string]string{"read_bound": `{}`, "list_link_tools": `[{"name": "add", "title": "Add", "args": [{"name": "name", "type": "string", "is_needed": true}]}]`}[tool], nil
}

func (oneTool) AsUs(context.Context, string, string, any) (string, error) { return "", nil }

func TestAFlowKeptToAPlace(t *testing.T) {
	y, far, _ := newKept(t)
	ctx := t.Context()
	heron := y.make("boat", map[string]any{"name": "Heron", "length": 20, "berth_id": far})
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

	boat := func(name string, berth int64) Step {
		return Step{Do: "create", Object: "boat", Values: map[string]any{"name": name, "length": 3, "berth_id": berth}}
	}
	reaches := spec
	reaches.Name, reaches.Steps = "Reaches", []Step{{Do: "each", Object: "boat", Where: []Filter{{"berth_id", "=", far}}, Steps: log[0].Steps}, boat("Near", y.berth), boat("Far", far)}
	tried, err := y.TryFlow(ctx, y.cal, reaches, y.tern)
	if got := fmt.Sprint(tried); err != nil || len(tried) != 3 || tried[0].Did != "There was nothing to do it for in the berths it is kept to" || tried[1].Error != "" || tried[2].Error == "" || y.one(`SELECT count(*) FROM boat`) != "3" {
		t.Errorf("a trial that reaches for another berth: %s, %v", got, err)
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
	refuses("a call out", "Only an Admin has a flow call", err)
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

// Each is what whoever keeps a berth would do with a flow of it, and what comes of that.
func TestWhatAKeptFlowIsHeldTo(t *testing.T) {
	y, far, keeps := newKept(t)
	ctx, n := t.Context(), 0
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ok(y.SetFieldAccess(ctx, y.ada, "boat", "length", map[string]string{"captain": "hidden", "hand": "hidden"}))
	y.Step("peek", StepKind{Check: func(*Checking) {}, Do: func(d *Doing) error {
		body, err := d.payload(d.Row)
		d.out.d.Did = fmt.Sprint(strings.Contains(string(body), "length"), strings.Contains(string(body), "Tern"))
		return err
	}})
	fields := []string{"length"}
	kept := func(steps ...Step) FlowSpec {
		n++
		return FlowSpec{Name: fmt.Sprint("Kept ", n), Object: "boat", Trigger: "changed", Detail: Detail{Fields: fields}, Within: []int64{y.berth}, Steps: steps}
	}
	log := func(message string, match ...Filter) Step { return Step{Do: "log", Message: message, Match: match} }
	with := func(f FlowSpec, change func(*FlowSpec)) FlowSpec { change(&f); return f }
	by := y.cal
	mine := func(f FlowSpec) (id int64) {
		t.Helper()
		id, err := y.SaveFlow(ctx, by, f)
		ok(err)
		ok(y.SwitchFlow(ctx, by, id, true, 0))
		return id
	}
	change := func(by *Viewer, values map[string]any) {
		t.Helper()
		ok(y.Update(ctx, by, "boat", y.tern, values, nil))
		y.drain()
	}
	const hook = 1
	_, err := y.db.Exec(`INSERT INTO webhook (id, kind, name, url, secret) VALUES (1, 'call', 'Yard', 'https://yard.example/hook', x'00')`)
	ok(err)

	// What Cal doesn't see only an Admin has a flow there name, and it gets no more of it.
	by = y.ada
	flows := map[string]struct {
		id   int64
		want string
	}{
		"prints a field hidden from it": {mine(kept(log("{{length}}|{{boat.length}}|{{change.to}}|{{changed.length.from}}|{{rig}}"))), "done:\n||||Sloop"},
		"sends one out in a call":       {mine(kept(Step{Do: "peek"})), "done:\nfalse true"},
		"weighs one":                    {mine(kept(log("it is long", Filter{"{{length}}", ">", "1"}))), "nothing:\nSkipped: its condition wasn’t met."},
		"weighs what it was":            {mine(with(kept(log("it was long")), func(f *FlowSpec) { f.Criteria = "PRIORVALUE(length) > 1" })), "unmet:"},
		"stops as one says":             {mine(with(kept(Step{Do: "wait", Days: 1}), func(f *FlowSpec) { f.Stop = "length > 1" })), ":\nWaiting"},
		"deletes with their rights":     {mine(with(kept(Step{Do: "delete"}), func(f *FlowSpec) { f.AsPerson = true })), "failed:\nYou can't delete boats."},
		"has the company's do it": {mine(with(kept(Step{Do: "set", Values: map[string]any{"rig": "Ketch"}}), func(f *FlowSpec) {
			f.AsPerson = true
		})), "done:\nSet Rig"},
	}
	company := y.on(FlowSpec{Name: "Ours", Object: "boat", Trigger: "field_becomes", Detail: Detail{Field: "rig", Value: "Ketch"}, Terms: Terms{AsPerson: true}, Steps: []Step{{Do: "delete"}}})
	change(y.ada, map[string]any{"length": 9})
	for attack, f := range flows {
		if got := y.said(f.id); got != f.want && !strings.HasPrefix(got, f.want+" ") {
			t.Errorf("a flow that %s did\n%s\nwant\n%s", attack, got, f.want)
		}
		ok(y.SwitchFlow(ctx, y.cal, f.id, false, 0))
	}
	if runs, err := y.Runs(ctx, y.cal, flows["weighs one"].id, 0, 0); err != nil || len(runs) != 1 || len(runs[0].Changed) != 0 {
		t.Errorf("the log tells Cal which hidden field changed: %+v, %v", runs, err)
	}
	if got := y.said(company); got != "failed:\nIt acts as whoever set it off, and nobody here did." {
		t.Errorf("one of the company's, set off by a kept one, did %s", got)
	}

	if _, err := y.SaveFlow(ctx, y.cal, kept(log("x"))); err == nil || !strings.Contains(err.Error(), "Boats have no field called length.") {
		t.Errorf("Cal has one start on what Cal doesn't see: %v", err)
	}
	by, fields = y.cal, nil
	refused := func(attack, ask string, err error) {
		t.Helper()
		if refusal, is := err.(*Error); !is || refusal.Ask != ask {
			t.Errorf("%s: %v", attack, err)
		}
	}
	try := func(by *Viewer, f FlowSpec) error { _, err := y.SaveFlow(ctx, by, f); return err }
	call := Step{Do: "call", Webhook: hook, Path: "/new", Message: "{{Name}}"}
	calls := kept(log("first"), call)
	calls.ID, err = y.SaveFlow(ctx, y.ada, calls)
	ok(err)
	another := call
	another.Path = "/all"
	refused("a call of their own", "flow", try(y.cal, kept(call)))
	refused("a log step that names the address first", "flow", try(y.cal, with(calls, func(f *FlowSpec) { f.Steps = []Step{{Do: "log", Message: "x", Webhook: hook}, another} })))
	refused("the Admin's call, with another path", "flow", try(y.cal, with(calls, func(f *FlowSpec) { f.Steps = []Step{another} })))
	refused("the Admin's call twice", "flow", try(y.cal, with(calls, func(f *FlowSpec) { f.Steps = []Step{call, call} })))
	_, err = y.TryFlow(ctx, y.cal, kept(call), y.tern)
	refused("trying a call, which names the address", "flow", err)
	off := call
	off.Off = true
	waits := mine(kept(off, log("rest")))
	ok(y.AskAdmins(ctx, y.cal, AskCall, waits))
	change(y.ada, map[string]any{"length": 9.5})
	if got := y.said(waits); got != "done:\nSkipped: it is switched off.\nrest" {
		t.Errorf("a call that waits for an Admin did %s", got)
	}
	ok(try(y.ada, with(kept(call, log("rest")), func(f *FlowSpec) { f.ID = waits })))
	ok(y.SwitchFlow(ctx, y.cal, waits, false, 0))
	ok(try(y.cal, with(calls, func(f *FlowSpec) { f.Steps = []Step{call, log("last")} })))
	ok(try(y.ada, with(calls, func(f *FlowSpec) { f.Steps = []Step{log("no call")} })))
	refused("the version before the Admin took the call out", "flow", y.SwitchFlow(ctx, y.cal, calls.ID, true, 1))

	y.Siblings = oneTool{}
	ok(y.AskLinked(ctx))
	adds := func(name string) Step {
		return Step{Do: "elsewhere", Own: &Beyond{App: "yard", Tool: "add", Title: "Add", Args: []Given{{Name: "name", Type: "string", Value: name}}}}
	}
	if err := try(y.ada, kept(adds(""))); err == nil || !strings.Contains(fmt.Sprint(err.(*Error).Fields), "steps.0.args.name") {
		t.Errorf("a step across without what its tool needs: %v", err)
	}
	there := kept(adds("{{Name}}"))
	there.ID, err = y.SaveFlow(ctx, y.ada, there)
	ok(err)
	// As a screen has it: read, and sent back.
	sent := func(steps ...Step) (f FlowSpec) {
		f = there
		f.Steps = steps
		raw, _ := json.Marshal(f)
		f.Steps = nil
		ok(json.Unmarshal(raw, &f))
		f.ID, f.Within = there.ID, there.Within
		return f
	}
	refused("the Admin's step across, which adds another thing", "", try(y.cal, sent(adds("All"))))
	ok(try(y.cal, sent(log("first"), adds("{{Name}}"))))

	mail := func(to string) FlowSpec {
		return kept(Step{Do: "mail", Address: to, Subject: "{{Name}}", Message: "Hello"})
	}
	const till = "till@shop.example"
	refused("a letter outside", till, try(y.cal, mail(till)))
	refused("an Admin's, to be asked there", till, try(y.ada, mail(till)))
	ok(y.AllowLetters(ctx, y.ada, "shop.example"))
	named, worked := mine(mail(till)), mine(with(mail("{{whom}}"), func(f *FlowSpec) {
		f.Steps = append([]Step{{Do: "keep", Name: "whom", Message: "{{Name}}@evil.example"}}, f.Steps...)
	}))
	posts := func(held any) {
		_, err := y.db.Exec(`UPDATE job SET failed_at = ? WHERE kind = 'send_mail'`, held)
		ok(err)
	}
	posts(y.Stamp())
	change(y.ada, map[string]any{"length": 10})
	list, err := y.outsideAddresses(ctx)
	ok(err)
	ok(y.StopLetters(ctx, y.ada, list[0].ID))
	posts(nil)
	ok(y.sendMail(ctx, &Job{}))
	if got := y.one(`SELECT group_concat(to_addresses || state || error, ' ') FROM outbox WHERE flow_id IS NOT NULL`); got != `["till@shop.example"]failedNot sent: no Admin allows letters to till@shop.example.` {
		t.Errorf("a letter on its way as its address is taken off the list: %s", got)
	}
	change(y.ada, map[string]any{"length": 11})
	const barred = "errors:\nWrote to nobody. Not to %s: it is not theirs to read, or no Admin allows letters there"
	if got, want := y.said(named), "done:\nWrote to till@shop.example\n"+fmt.Sprintf(barred, till); got != want {
		t.Errorf("an address taken off the list: %s", got)
	}
	if got := y.said(worked); strings.Count(got, "Not to tern@evil.example") != 2 {
		t.Errorf("an address worked out as it runs: %s", got)
	}

	// Cal leaves. The berth's flow goes on, for whoever keeps the berth now, and one kept to two ends with who may no longer keep both.
	keeps[far] = true
	both := mine(with(kept(log("both")), func(f *FlowSpec) { f.Within = []int64{y.berth, far} }))
	mine(kept(Step{Do: "set", Values: map[string]any{"name": nil}}))
	busy := mine(kept(Step{Do: "create", Object: "berth", Values: map[string]any{"name": "C1"}}, Step{Do: "create", Object: "berth", Values: map[string]any{"name": "C2"}}))
	change(y.ada, map[string]any{"length": 12})
	delete(keeps, far)
	if f, err := y.Flow(ctx, y.cal, both); err != nil || f.Change || !f.Stop {
		t.Errorf("who keeps one of a flow's two berths reads it, and may only switch it off: %+v, %v", f, err)
	}
	if on, off := y.SwitchFlow(ctx, y.cal, both, true, 0), y.SwitchFlow(ctx, y.cal, both, false, 0); on == nil || off != nil {
		t.Errorf("they switch it on: %v, and off: %v", on, off)
	}
	ok(y.SwitchFlow(ctx, y.ada, both, true, 0))
	if _, err := y.db.Exec(`UPDATE _user SET gone_at = '2026-03-06T00:00:00Z' WHERE id = 3; UPDATE flow SET day = '2026-03-06', day_did = 499 WHERE id = ?`, busy); err != nil {
		t.Fatal(err)
	}
	for length := range 2 {
		change(y.ada, map[string]any{"length": 13 + length})
	}
	if got := y.said(both); !strings.HasPrefix(got, "done:\nboth\nstopped:\nSwitched off: whoever last saved it") || strings.Count(got, "Switched off") != 1 {
		t.Errorf("a flow of two berths, once its maker keeps one: %s", got)
	}
	if got := y.one(`SELECT count(*) || ' of ' || (SELECT count(*) FROM record WHERE name = 'C1') FROM record WHERE name = 'C2'`); got != "1 of 2" {
		t.Errorf("a flow that has made all it may today made C2 and C1 %s", got)
	}
	if got := y.one(`SELECT sum(body LIKE '%Switched off%') || sum(body LIKE '%Held back%') || sum(body LIKE '%Boat is needed.%') FROM notification WHERE kind = 'flow' AND user_id = 4`); got != "111" {
		t.Errorf("whoever keeps the berth now hears once each of a flow switched off, one held back and one that fails: %s", got)
	}

	often := kept(log("tick"))
	often.Trigger, often.Detail = "time_of_day", Detail{Cron: "* * * * *"}
	if err := try(y.ada, often); err == nil || !strings.Contains(err.Error(), "every 5 minutes") {
		t.Errorf("a flow every minute: %v", err)
	}
	for i := range asksMost + 1 {
		if err := y.AskAdmins(ctx, y.cal, fmt.Sprintf("a%d@shop.example", i), 0); (err != nil) != (i == asksMost) {
			t.Errorf("asking the Admins for the %dth time: %v", i+1, err)
		}
	}
	ok(y.AllowLetters(ctx, y.ada, "shop.example"))
	if got := y.one(`SELECT sum(kind = 'ask') || ' ' || group_concat(json_extract(body, '$.ask.address', '$.ask.flow', '$.ask.page'), ' ') FROM (SELECT * FROM notification WHERE kind = 'ask' OR kind = 'allowed' AND user_id = 3 ORDER BY id LIMIT 2)`); got != fmt.Sprintf(`0 [null,"Kept 12","/berths/%d/%d"] ["a0@shop.example",null,""]`, y.berth, waits) {
		t.Errorf("Cal hears that what they asked for is allowed: %s", got)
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
