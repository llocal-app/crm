package engine

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

type quay struct {
	*Engine
	t                *testing.T
	ada, cal         *Viewer
	berth, tern, old int64
}

func newQuay(t *testing.T) *quay {
	t.Parallel()
	y := &quay{Engine: newApp(t)(harbor), t: t}
	y.at("2026-03-06T09:00:00Z")
	y.ada, _ = y.People(t.Context(), 1)
	y.cal, _ = y.People(t.Context(), 3)
	if _, err := y.db.Exec(`INSERT INTO _group (id, llocal_id, name) VALUES (1, 'g', 'Crew'); INSERT INTO _user_group (user_id, group_id) VALUES (1, 1), (2, 1)`); err != nil {
		t.Fatal(err)
	}
	y.berth = y.make("berth", map[string]any{"name": "A4"})
	y.tern = y.make("boat", map[string]any{"name": "Tern", "length": 8, "berth_id": y.berth})
	y.old = y.make("boat", map[string]any{"name": "Gull", "length": 12, "berth_id": y.berth, "rig": "Ketch", "owner_id": 2})
	for _, hours := range []int{2, 5, 9} {
		y.make("repair", map[string]any{"boat_id": y.tern, "hours": hours})
	}
	return y
}

func (y *quay) at(when string) {
	now, _ := time.Parse(Stamp, when)
	y.Now = func() time.Time { return now }
}

func (y *quay) make(object string, values map[string]any) int64 {
	y.t.Helper()
	id, err := y.Create(y.t.Context(), y.ada, object, values)
	if err != nil {
		y.t.Fatal(err)
	}
	return id
}

func (y *quay) on(spec FlowSpec) int64 {
	y.t.Helper()
	id, err := y.SaveFlow(y.t.Context(), y.ada, spec)
	if err == nil {
		err = y.SwitchFlow(y.t.Context(), y.ada, id, true, 0)
	}
	if err != nil {
		y.t.Fatalf("%s: %v", spec.Name, err)
	}
	return id
}

func (y *quay) drain() {
	y.t.Helper()
	for range 5000 {
		if did, err := y.Work(y.t.Context()); err != nil {
			y.t.Fatal(err)
		} else if !did {
			return
		}
	}
	y.t.Fatal("the jobs never finished")
}

func (y *quay) practice() {
	y.t.Helper()
	if _, err := y.Practice(y.t.Context(), y.ada, "support", "yard@harbor.example"); err != nil {
		y.t.Fatal(err)
	}
}

func (y *quay) one(query string, args ...any) string {
	var got sql.NullString
	if err := y.db.QueryRow(query, args...).Scan(&got); err != nil && err != sql.ErrNoRows {
		y.t.Fatal(err)
	}
	return got.String
}

func (y *quay) said(flow int64) string {
	runs, err := y.RunsOf(y.t.Context(), y.ada, RunsSQL+` WHERE v.flow_id = ? ORDER BY r.id`, flow)
	if err != nil {
		y.t.Fatal(err)
	}
	var out []string
	for _, r := range runs {
		out = append(out, r.Outcome+":")
		for _, s := range r.Steps {
			out = append(out, s.Did+s.Error)
		}
		lines, err := y.RunLines(y.t.Context(), y.ada, r.ID, 0, false)
		if err != nil {
			y.t.Fatal(err)
		}
		for _, l := range lines {
			out = append(out, "- "+l.AboutName+l.Did+l.Error)
		}
	}
	return strings.Join(out, "\n")
}

func TestWhatAFlowDoes(t *testing.T) {
	long := []Filter{{"length", ">", 10}}
	log := func(message string) []Step { return []Step{{Do: "log", Message: message}} }
	const noMailbox = "a mail with no mailbox"
	for _, c := range []struct {
		does  string
		steps []Step
		said  string
		sql   string
		want  string
	}{
		{"if, else if and else", []Step{{Do: "if", Ways: []Way{{If: "length > 10", Steps: log("long")}, {Match: []Filter{{"rig", "=", "Sloop"}}, Steps: []Step{
			{Do: "if", Ways: []Way{{If: "length > 9", Steps: log("no")}, {Steps: log("small sloop")}}}, {Do: "log", Message: "after"}}}, {Steps: log("other")}}}, {Do: "log", Message: "end"}},
			"done:\nIts Else if held: its steps ran\nNothing held: Else ran\nsmall sloop\nafter\nend", "", ""},
		{"nothing to do", []Step{{Do: "if", Ways: []Way{{If: "length > 10", Steps: log("long")}}}}, "nothing:\nIt didn’t hold, so nothing in it ran", "", ""},
		{"each record under this one", []Step{{Do: "each", Over: "repair:boat_id", Where: []Filter{{"hours", ">", 2}}, Steps: []Step{{Do: "set", Values: map[string]any{"hours": "=Hours * 10"}}}}},
			"done:\n2 repairs\nDid it for 2 records\n- Set Hours\n- Set Hours", `SELECT sum(hours) FROM repair`, "142"},
		{"each a query finds, one of them refused", []Step{{Do: "each", Object: "boat", Sort: "-length", Steps: []Step{{Do: "set", Match: long, Values: map[string]any{"stage_id": "Laid up", "length": nil}}}}},
			"errors:\n2 boats\nDid it for 2 records, 1 of them refused\n- GullLength is needed.\n- TernSkipped: its condition wasn’t met.", "", ""},
		{"each it has just made, and what it is at", []Step{{Do: "create", Object: "voyage", Values: map[string]any{"boat_id": "=Id"}}, {Do: "clone", Values: map[string]any{"name": "{{Name}} II"}},
			{Do: "each", Over: "made", Object: "voyage", Steps: []Step{{Do: "delete"}}}, {Do: "each", Over: "berth_id", Steps: []Step{{Do: "log", Message: "{{Name}} has {{Boats}}, {{boat.name}} is {{boat.length}}"}}}},
			"done:\nMade a voyage\nMade a copy of the boat\nOne voyage\nDid it for 1 record\nOne berth\nDid it for 1 record\n- V-001Deleted the voyage\n- A4A4 has 3, Tern is 8", `SELECT count(*) FROM record WHERE name = 'Tern II' AND deleted_at IS NULL`, "1"},
		{"what is looked up, written one a line", []Step{{Do: "find", Object: "boat", Where: []Filter{{"berth_id", "=", "{{Berth.Id}}"}}, Sort: "name"},
			{Do: "log", Message: "{{found.size}}:{{#found}} {{Name}} {{length.multiply(2)}}{{^last}},{{/}}{{/}}"}}, "done:\nFound 2 boats\n2: Gull 24, Tern 16", "", ""},
		{"a value kept, and a formula", []Step{{Do: "keep", Name: "double", Message: "=length * 2"}, {Do: "set", Values: map[string]any{"length": "{{double.plus(1)}}"}}},
			"done:\nKept 16 as double\nSet Length", `SELECT length FROM boat WHERE id = $boat`, "17"},
		{"a link", []Step{{Do: "link", Object: "boat", Where: long, Name: "sisters"}}, "done:\nLinked it to one boat", `SELECT label FROM record_link WHERE record_id = $boat`, "sisters"},
		{"a comment", []Step{{Do: "comment", Message: "{{person.name}} looked on {{now.format(\"yyyy-MM-dd\")}}"}}, "done:\nWrote “Ada looked on 2026-03-06”", `SELECT body FROM item`, "Ada looked on 2026-03-06"},
		{"a mail", []Step{{Do: "mail", Address: "yard@harbor.example", Subject: "{{Name}}", Message: "{{#record.repair:boat_id}}{{hours}} {{/}}"}, {Do: "mail", Team: 1, Subject: "x", Message: "y"}},
			"done:\nWrote to yard@harbor.example\nWrote to ada@harbor.example and bo@harbor.example", `SELECT subject || ' ' || body FROM outbox ORDER BY id`, "Tern 2 5 9 "},
		{noMailbox, []Step{{Do: "mail", Address: "yard@harbor.example", Subject: "x", Message: "y"}}, "errors:\nCan’t write to yard@harbor.example: no mailbox is connected", `SELECT count(*) FROM outbox`, "0"},
		{"watchers", []Step{{Do: "watch", Team: 1}, {Do: "unwatch", Person: true}}, "done:\nAdded Ada and Bo to its watchers\nTook Ada off its watchers", `SELECT user_id FROM follower`, "2"},
		{"whoever has fewest", []Step{{Do: "clone"}, {Do: "assign", Round: 1, How: "fewest"}}, "done:\nMade a copy of the boat\nGave it to Bo, who had fewest open", `SELECT owner_id FROM record WHERE id = $boat`, "2"},
		{"as a related record is", []Step{{Do: "each", Object: "boat", Where: long, Steps: []Step{{Do: "assign", Users: []int64{3}}}}, {Do: "assign", Field: "owner_id"}},
			"done:\nOne boat\nDid it for 1 record\nGave it to Ada\n- GullGave it to Cal, whose turn it was", "", ""},
		{"two values compared, by a pattern", []Step{{Do: "log", Message: "yes", Match: []Filter{{"{{Name}}{{length}}", "matches", "^T.*[0-9]$"}, {"{{length}}", "<", "10"}}}}, "done:\nyes", "", ""},
		{"who set it off", []Step{{Do: "log", Message: "crew", Match: []Filter{{"@person", "in_team", 1}, {"@person", "is", "owner_id"}, {"@files", "none", nil}}}, {Do: "log", Message: "no", Match: []Filter{{"@person", "has_role", "captain"}}}},
			"done:\ncrew\nSkipped: its condition wasn’t met.", "", ""},
	} {
		t.Run(c.does, func(t *testing.T) {
			y := newQuay(t)
			if c.does != noMailbox {
				y.practice()
			}
			flow := y.on(FlowSpec{Name: "Flow", Object: "boat", Trigger: "by_hand", Steps: c.steps})
			const records = `SELECT count(*) FROM record`
			before := y.one(records)
			if _, err := y.TryFlow(t.Context(), y.ada, FlowSpec{Name: "Flow", Object: "boat", Trigger: "by_hand", Steps: c.steps}, y.tern); err != nil || y.one(records) != before {
				t.Fatalf("a trial left %s records of %s, %v", y.one(records), before, err)
			}
			if _, err := y.RunFlow(t.Context(), y.ada, flow, []int64{y.tern}, nil); err != nil {
				t.Fatal(err)
			}
			y.drain()
			if got := y.said(flow); got != c.said {
				t.Errorf("said\n%s\nwant\n%s", got, c.said)
			}
			if got := y.one(cmpStr(strings.ReplaceAll(c.sql, "$boat", fmt.Sprint(y.tern)), "SELECT ''")); got != c.want {
				t.Errorf("%s: %s, want %s", c.sql, got, c.want)
			}
		})
	}
}

// a and b are two values a field may hold, and - is nothing, said by name. The same flows start whoever changes it: one person,
// a change of many records, or what is pulled in.
func TestWhatAFieldBecomes(t *testing.T) {
	t.Parallel()
	y, there := newYard(t), newApp(t)(harborYard)
	ada := y.readers[0]
	there.Now = y.Now
	ok := func(err error) {
		if t.Helper(); err != nil {
			t.Fatal(err)
		}
	}
	two := func(a, b string) *strings.Replacer { return strings.NewReplacer("a", a, "b", b, "-", "") }
	fields := []struct {
		name    string
		holds   *strings.Replacer
		several bool
	}{{"crew", two("1", "2"), true}, {"lead", two("1", "2"), false}, {"gear", two("Rope", "Paint"), true}, {"wear", two("4", "5"), false}, {"state", two("Waiting", "Doing"), false}}
	starts := []struct{ from, to, by string }{
		{"", "a", "b→a b→a;b made →a"},
		{"a", "", "a;b→b a→ a→b"},
		{"a", "b", "a→b"},
		{"", "a;b", "a→a;b a→b b→a b→a;b made →a"},
		{"", "-", "a→"},
		{"", "", "a;b→b a→ a→a;b a→b b→a b→a;b →a"},
	}

	var changes []func()
	for _, f := range fields {
		chore := func(name, value string) int64 {
			id, err := y.Create(y.ctx, ada, "chore", map[string]any{"name": name, f.name: f.holds.Replace(value)})
			ok(err)
			return id
		}
		for _, change := range strings.Fields("→a a→ a→a a→b b→a a→a;b b→a;b a;b→b") {
			if was, is, _ := strings.Cut(change, "→"); f.several || !strings.Contains(change, ";") {
				alone, among, values := chore("one "+change, was), []int64{chore("many "+change, was), chore("many "+change, was)}, map[string]any{f.name: f.holds.Replace(is)}
				changes = append(changes, func() { ok(y.Update(y.ctx, ada, "chore", alone, values, nil)) }, func() { ok(y.Bulk(y.ctx, ada, "chore", among, values, false)) })
			}
		}
		changes = append(changes, func() { chore("one made", "a"); chore("many made", "a") })
	}
	y.carry(t, there, false)
	for _, e := range []*Engine{y.Engine, there} {
		for _, f := range fields {
			for _, s := range starts {
				named := func(letters string) (all []any) {
					for one := range strings.FieldsFuncSeq(letters, func(r rune) bool { return r == ';' }) {
						all = append(all, f.holds.Replace(one))
					}
					return all
				}
				id, err := e.SaveFlow(y.ctx, ada, FlowSpec{Name: f.name + " " + s.from + "→" + s.to, Object: "chore", Trigger: "field_becomes",
					Detail: Detail{Field: f.name, From: named(s.from), Value: named(s.to)}, Steps: []Step{{Do: "log", Message: "ok"}}})
				ok(err)
				ok(e.SwitchFlow(y.ctx, ada, id, true, 0))
			}
		}
	}
	for _, change := range changes {
		change()
	}
	y.carry(t, there, true)

	for _, e := range []*Engine{y.Engine, there} {
		for _, f := range fields {
			for _, s := range starts {
				want := slices.DeleteFunc(strings.Fields(s.by), func(change string) bool { return !f.several && strings.Contains(change, ";") })
				for _, by := range []string{"one", "many"} {
					rows, err := Table(y.ctx, e.db, `SELECT DISTINCT substr(c.name, length(?1) + 2) AS change FROM flow_run r JOIN flow_version v ON v.id = r.flow_version_id JOIN flow f ON f.id = v.flow_id
						JOIN record c ON c.id = r.record_id WHERE f.name = ?2 AND c.name LIKE ?1 || ' %' ORDER BY change`, by, f.name+" "+s.from+"→"+s.to)
					ok(err)
					var got []string
					for _, r := range rows {
						got = append(got, Str(r["change"]))
					}
					if !slices.Equal(got, want) {
						t.Errorf("pulled in %v, by %s, %s from %q to %q starts on %q, want %q", e == there, by, f.name, s.from, s.to, got, want)
					}
				}
			}
		}
	}
}

func TestAForEachIsWorkedInSlices(t *testing.T) {
	y := newQuay(t)
	err := y.Write(t.Context(), y.ada, func(w *Work) error {
		for i := range 500 {
			if _, err := w.Create("repair", map[string]any{"boat_id": y.old, "hours": i}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	flow := y.on(FlowSpec{Name: "Each", Object: "boat", Trigger: "by_hand", Steps: []Step{{Do: "each", Over: "repair:boat_id", Steps: []Step{{Do: "set", Values: map[string]any{"hours": 1}}, {Do: "log", Message: "ok"}}}, {Do: "comment", Message: "done"}}})
	if _, err := y.RunFlow(t.Context(), y.ada, flow, []int64{y.old}, nil); err != nil {
		t.Fatal(err)
	}
	// The app stops with some of them done; what starts again goes on from there.
	if _, err := y.Work(t.Context()); err != nil {
		t.Fatal(err)
	}
	r, err := y.LoadRun(t.Context(), y.db, 1)
	if err != nil || r.kept.Each == nil || r.kept.Each.At == 0 {
		t.Fatalf("after one slice: %+v, %v", r, err)
	}
	behind := *r
	if _, err := y.DoStep(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	if _, err := y.DoStep(t.Context(), &behind); err != errTaken {
		t.Errorf("a step taken twice: %v", err)
	}
	y.drain()
	if got := y.one(`SELECT outcome || turn || (SELECT count(*) || ':' || count(DISTINCT record_id) FROM flow_line) || (SELECT sum(hours) FROM repair WHERE boat_id = ?) || (SELECT count(*) FROM item) FROM flow_run`, y.old); got != "done1003"+"1000:500"+"500.0"+"1" {
		t.Errorf("five hundred: %s", got)
	}
	if log, err := y.FlowLog(t.Context(), y.ada, flow, 0, "done", "", 1); err != nil || fmt.Sprint(log.Entries[0].Run.Inner) != "[1 2]" {
		t.Errorf("the steps it did for each are not told: %+v, %v", log, err)
	}
}

func TestWhatStartsAFlow(t *testing.T) {
	y := newQuay(t)
	flows, address := map[string]int64{}, ""
	for _, f := range []struct {
		name string
		FlowSpec
	}{
		{"rig or berth", FlowSpec{Trigger: "changed", Detail: Detail{Fields: []string{"rig", "berth_id"}}, Steps: []Step{{Do: "log", Message: "{{change.field}} {{change.from}} {{change.to}}"}}}},
		{"back afloat", FlowSpec{Trigger: "field_becomes", Detail: Detail{Field: "stage_id", From: []any{"Laid up", "Wrecked"}, Value: "Afloat"}, Steps: []Step{{Do: "log", Message: "{{change.from}}"}}}},
		{"assigned", FlowSpec{Trigger: "assigned", Terms: Terms{Match: []Filter{{"length", ">", 10}}}, Steps: []Step{{Do: "log", Message: "{{Owner.Name}}"}}}},
		{"said", FlowSpec{Trigger: "activity", Steps: []Step{{Do: "log", Message: "{{comment.author}}: {{comment.body}}"}}}},
		{"linked", FlowSpec{Trigger: "linked", Detail: Detail{Value: "sisters"}, Steps: []Step{{Do: "log", Message: "{{trigger.linked}}"}}}},
		{"asked", FlowSpec{Trigger: "by_hand", Detail: Detail{Inputs: []Input{{Name: "why", Label: "Why", Kind: "choice", Choices: []string{"Rot"}, Needed: true}}}, Terms: Terms{RunTeams: []int64{1}}, Steps: []Step{{Do: "log", Message: "{{input.why}}"}}}},
		{"weekdays", FlowSpec{Trigger: "time_of_day", Detail: Detail{Cron: "*/30 9-17 * * mon-fri", Since: true}, Terms: Terms{Match: []Filter{{"length", ">", 5}}}, Steps: []Step{{Do: "log", Message: "{{Name}}"}}}},
		{"called", FlowSpec{Trigger: "called", Terms: Terms{Match: []Filter{{"name", "=", "{{sent.boat}}"}}}, Steps: []Step{{Do: "log", Message: "{{Name}} {{sent.why}}"}}}},
	} {
		f.Name, f.Object = f.name, "boat"
		flows[f.name] = y.on(f.FlowSpec)
	}
	ctx, tern := t.Context(), y.tern
	change := func(id int64, values map[string]any) func() error {
		return func() error { return y.Update(ctx, y.ada, "boat", id, values, nil) }
	}
	for _, c := range []struct {
		does string
		do   func() error
		want string
	}{
		{"another field", change(tern, map[string]any{"name": "Tern"}), ""},
		{"one of its fields", change(tern, map[string]any{"rig": "Ketch", "length": 7}), "rig or berth: Rig Sloop Ketch"},
		{"a stage it does not start from", change(tern, map[string]any{"stage_id": "Laid up"}), ""},
		{"back from one it does", change(tern, map[string]any{"stage_id": "Afloat"}), "back afloat: Laid up"},
		{"given to someone, too short", change(tern, map[string]any{"owner_id": 2}), "assigned: turned away"},
		{"given to someone", change(y.old, map[string]any{"owner_id": 3}), "assigned: Cal"},
		{"a comment", func() error {
			_, err := y.WriteNote(ctx, y.ada, Note{Records: []int64{tern}, Body: "Rot in the keel"})
			return err
		}, "said: Ada: Rot in the keel"},
		{"a link of another kind", func() error {
			return y.Write(ctx, y.ada, func(w *Work) error { return w.Link(y.old, tern, "rivals") })
		}, ""},
		{"a link", func() error {
			return y.Write(ctx, y.ada, func(w *Work) error { return w.Link(tern, y.old, "sisters") })
		}, "linked: Gull"},
		{"by hand, with nothing given", func() error {
			_, err := y.RunFlow(ctx, y.ada, flows["asked"], []int64{tern}, nil)
			if err == nil || err.Error() != "Why is needed." {
				return fmt.Errorf("asked nothing: %v", err)
			}
			return nil
		}, ""},
		{"by hand, by someone of its team", func() error {
			bo := &Viewer{ID: 2, Name: "Bo", Roles: []string{"captain"}, Teams: []int64{1}}
			_, err := y.RunFlow(ctx, bo, flows["asked"], []int64{tern}, map[string]any{"why": "Rot"})
			return err
		}, "asked: Rot"},
		{"a call to its address", func() (err error) {
			if address, err = y.FlowAddress(ctx, y.ada, flows["called"]); err != nil {
				return err
			}
			_, token, _ := strings.Cut(address, "/in/")
			took, err := y.Receive(ctx, token, "application/json", nil, []byte(`{"boat": "Gull", "why": "{{Name}}"}`))
			if len(took) != 1 || took[0].Outcome != "started" {
				return fmt.Errorf("took %v, %v", took, err)
			}
			return err
		}, "called: Gull {{Name}}"},
		{"its time, for those changed since", func() error {
			y.at("2026-03-06T09:31:00Z")
			return nil
		}, "weekdays: Gull\nweekdays: Tern"},
		{"its time, with nothing changed", func() error { y.at("2026-03-06T10:01:00Z"); return nil }, ""},
		{"a day it keeps quiet", func() error {
			y.at("2026-03-07T10:01:00Z")
			return y.Update(ctx, y.ada, "boat", tern, map[string]any{"name": "Tern"}, nil)
		}, ""},
	} {
		if err := c.do(); err != nil {
			t.Fatalf("%s: %v", c.does, err)
		}
		y.drain()
		var got []string
		if err := Each(ctx, y.db, `SELECT f.name, r.steps_done, r.id FROM flow_run r JOIN flow_version v ON v.id = r.flow_version_id JOIN flow f ON f.id = v.flow_id ORDER BY r.id`, nil, func(rows *sql.Rows) error {
			var name, done string
			var id int64
			var lines []Done
			err := rows.Scan(&name, &done, &id)
			json.Unmarshal([]byte(done), &lines)
			if len(lines) == 0 {
				lines = []Done{{Did: "turned away"}}
			}
			got = append(got, name+": "+lines[len(lines)-1].Did+lines[len(lines)-1].Error)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		slices.Sort(got)
		if said := strings.Join(got, "\n"); said != c.want {
			t.Errorf("%s: %q, want %q", c.does, said, c.want)
		}
		if _, err := y.db.Exec(`DELETE FROM flow_run`); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWhomAFlowActsAs(t *testing.T) {
	y := newQuay(t)
	if _, err := y.db.Exec(`INSERT INTO machine_key (id, name, role, hash, hint, created_at, created_by) VALUES (7, 'Tide', 'captain', x'00', 'x', '2026-03-01T12:00:00Z', 1); UPDATE record SET owner_id = 2 WHERE name = 'Gull'`); err != nil {
		t.Fatal(err)
	}
	key, err := y.machine(t.Context(), y.db, "key:7")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		does, object string
		record       int64
		terms        Terms
		want         string
	}{
		{"with no roles of its own, as an Admin", "boat", y.tern, Terms{}, "done:\nSet Boat"},
		{"with a role that may not see it", "boat", y.tern, Terms{Roles: []string{"captain"}}, "failed:\nIts roles don’t let the flow see this boat."},
		{"with a role that may only read", "berth", y.berth, Terms{Roles: []string{"hand"}}, "failed:\nYou can't change this berth."},
		{"as whoever set it off", "boat", y.tern, Terms{AsPerson: true}, "done:\nSet Boat"},
		{"as the key that set it off, and not as who made the key", "berth", y.berth, Terms{AsPerson: true}, "done:\nOne boat\nDid it for 1 record\n- as the key that set it off, and not as who made the keySet Boat"},
	} {
		c.terms.Alone = true
		by, steps := y.ada, []Step{{Do: "set", Values: map[string]any{"name": c.does}}}
		if strings.Contains(c.does, "key") {
			by, steps = key, []Step{{Do: "each", Over: "boat:berth_id", Steps: steps}}
		}
		flow := y.on(FlowSpec{Name: c.does, Object: c.object, Trigger: "by_hand", RunBy: []string{"captain"}, Terms: c.terms, Steps: steps})
		if _, err := y.RunFlow(t.Context(), by, flow, []int64{c.record}, nil); err != nil {
			t.Fatal(err)
		}
		y.drain()
		if got := y.said(flow); got != c.want {
			t.Errorf("%s: %s", c.does, got)
		}
	}
	if got := y.one(`SELECT u.name FROM record r JOIN _user u ON u.id = r.updated_by WHERE r.id = ?`, y.tern); got != "Ada" {
		t.Errorf("what it wrote as a person is %q's", got)
	}
}

func TestAFlowThatWouldLoop(t *testing.T) {
	y := newQuay(t)
	longer := []Step{{Do: "set", Values: map[string]any{"length": "=length + 1"}}}
	itself := y.on(FlowSpec{Name: "Itself", Object: "boat", Trigger: "changed", Criteria: "length < 100", Steps: longer})
	alone := y.on(FlowSpec{Name: "Alone", Object: "berth", Trigger: "changed", Terms: Terms{Alone: true}, Steps: []Step{{Do: "each", Over: "boat:berth_id", Steps: longer}}})
	if err := y.Update(t.Context(), y.ada, "boat", y.tern, map[string]any{"length": 9}, nil); err != nil {
		t.Fatal(err)
	}
	if err := y.Update(t.Context(), y.ada, "berth", y.berth, map[string]any{"name": "A5"}, nil); err != nil {
		t.Fatal(err)
	}
	y.drain()
	if got := y.said(itself); got != "loop:\nSet Length" {
		t.Errorf("a flow that sets itself off: %s", got)
	}
	if got := y.said(alone); got != "done:\n2 boats\nDid it for 2 records\n- GullSet Length\n- TernSet Length" {
		t.Errorf("a flow that sets off no other: %s", got)
	}
	log, err := y.FlowLog(t.Context(), y.ada, itself, 0, "", "", 2)
	if err != nil || len(log.Entries) != 2 || log.Next == "" || log.Entries[0].Run == nil && log.Entries[1].Run == nil {
		t.Errorf("its log: %+v, %v", log, err)
	}
}

func TestWhatAFlowIsRefused(t *testing.T) {
	y := newQuay(t)
	log := func(message string) Step { return Step{Do: "log", Message: message} }
	for want, step := range map[string]Step{
		"steps.0.message The merge field {{Nmae}}: Boat has no field Nmae.":                                      log("{{Nmae}}"),
		"steps.0.message {{comment.body}}: there is nothing called comment to read here.":                        log("{{comment.body}}"),
		"steps.0.message {{Name.rot13()}}: rot13 can’t be done to that.":                                         log("{{Name.rot13()}}"),
		"steps.0.message {{length.toLowerCase()}}: toLowerCase can’t be done to that.":                           log("{{length.toLowerCase()}}"),
		"steps.0.over name joins no records to Boats.":                                                           {Do: "each", Over: "name", Steps: []Step{log("x")}},
		"steps.1.do A For each isn’t put inside another.":                                                        {Do: "each", Over: "berth_id", Steps: []Step{{Do: "each", Object: "boat", Steps: []Step{log("x")}}}},
		"steps.1.do This step stops the whole run, so it isn’t put inside a For each.":                           {Do: "each", Over: "berth_id", Steps: []Step{{Do: "wait", Days: 1}}},
		"steps.0.over No step before this one looks records up or makes them.":                                   {Do: "link", Over: "found"},
		"steps.0.ways.0 Say when this way is taken. Only the last may be for all else.":                          {Do: "if", Ways: []Way{{Steps: []Step{log("x")}}}},
		"steps.0.match.0 Boats have no field called depth.":                                                      {Do: "log", Message: "x", Match: []Filter{{"depth", ">", 1}}},
		"steps.0.name Name what is kept with letters, figures and _, and not as something a flow reads already.": {Do: "keep", Name: "record", Message: "x"},
	} {
		_, problems := y.Compile(t.Context(), y.db, y.Catalog(), FlowSpec{Name: "x", Object: "boat", Trigger: "made", Steps: []Step{step}})
		if len(problems) != 1 || problems[0].Field+" "+problems[0].Text != want {
			t.Errorf("%v\nwant %s", problems, want)
		}
	}
}

// A flow that can't run is named before its field is deleted, and told of once after, as one that fails is.
func TestWhatAWriteLeavesDueIsDoneAtOnce(t *testing.T) {
	y := newQuay(t)
	y.on(FlowSpec{Name: "Measure", Object: "boat", Trigger: "changed", Detail: Detail{Fields: []string{"name"}}, Steps: []Step{{Do: "set", Values: map[string]any{"length": 9}}}})
	y.AtOnce()
	if err := y.Update(t.Context(), y.ada, "boat", y.tern, map[string]any{"name": "Tern II"}, nil); err != nil {
		t.Fatal(err)
	}
	for y.hurried.Load() > 0 {
		runtime.Gosched()
	}
	if got := y.one(`SELECT length || ' ' || (SELECT count(*) FROM job WHERE kind = 'flow_run') FROM boat WHERE id = ?`, y.tern); got != "9.0 0" {
		t.Errorf("without a page or the tick she is %s", got)
	}
}

func TestWhatBecomesOfAFlowIsTold(t *testing.T) {
	y := newQuay(t)
	ctx := t.Context()
	_, err := y.MakeField(ctx, y.ada, FieldSpec{Object: "boat", Label: "Colour", Type: "text"})
	if err != nil {
		t.Fatal(err)
	}
	on := func(name string, last Step) int64 {
		return y.on(FlowSpec{Name: name, Object: "boat", Trigger: "changed", Steps: []Step{{Do: "log", Message: "x"}, last}})
	}
	paints := on("Paints", Step{Do: "log", Message: "{{colour__c}}"})
	fails := on("Fails", Step{Do: "set", Values: map[string]any{"name": nil}})
	off, err := y.SaveFlow(ctx, y.ada, FlowSpec{Name: "Off", Object: "boat", Trigger: "changed", Detail: Detail{Fields: []string{"colour__c"}}, Steps: []Step{{Do: "log", Message: "x"}}})
	if err != nil {
		t.Fatal(err)
	}
	for n := range 3 {
		if err := y.Update(ctx, y.ada, "boat", y.tern, map[string]any{"length": 20 + n}, nil); err != nil {
			t.Fatal(err)
		}
		y.drain()
	}
	if stop, err := y.FlowsWithout(ctx, y.ada, "boat", "colour__c"); err != nil || fmt.Sprint(stop) != fmt.Sprintf("[{%d Off} {%d Paints}]", off, paints) {
		t.Errorf("the flows that use a boat's colour are %v, %v", stop, err)
	}
	if err := y.RemoveField(ctx, y.ada, "boat", "colour__c"); err != nil {
		t.Fatal(err)
	}
	y.drain()
	var told []string
	all, err := y.Rang(ctx, y.ada, Rung{})
	for _, n := range all {
		told = append(told, fmt.Sprintf("%s %s: %s %s", n.Flow.Name, n.Flow.Did, n.Body, n.Page))
	}
	want := fmt.Sprintf("Paints broken: The field “Colour” was deleted. /setup/flows/%d?step=1\nFails failed: Boat is needed. /setup/flows/%d?step=1", paints, fails)
	if got := strings.Join(told, "\n"); err != nil || got != want {
		t.Errorf("Ada is told\n%s\n%v", got, err)
	}
	flows, err := y.Flows(ctx, y.ada, 0)
	if err != nil || len(flows) != 3 || flows[0].Broken != nil || flows[2].Broken[0].At != "steps.1.message" {
		t.Errorf("the flows are marked %+v, %v", flows, err)
	}
}
