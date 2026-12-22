package engine

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/llocal-app/crm/base/define"
	schema "github.com/llocal-app/crm/base/sql"
)

const people = `
CREATE TABLE _user (id INTEGER PRIMARY KEY, llocal_id TEXT NOT NULL UNIQUE, name TEXT NOT NULL, email TEXT NOT NULL, is_owner INTEGER NOT NULL, gone_at TEXT) STRICT;
CREATE TABLE _user_role (user_id INTEGER NOT NULL REFERENCES _user(id), role TEXT NOT NULL, PRIMARY KEY (user_id, role)) STRICT, WITHOUT ROWID;
CREATE TABLE _group (id INTEGER PRIMARY KEY, llocal_id TEXT NOT NULL UNIQUE, name TEXT NOT NULL, gone_at TEXT) STRICT;
CREATE TABLE _user_group (user_id INTEGER NOT NULL REFERENCES _user(id), group_id INTEGER NOT NULL REFERENCES _group(id), PRIMARY KEY (user_id, group_id)) STRICT, WITHOUT ROWID;
INSERT INTO _user (id, llocal_id, name, email, is_owner) VALUES (1, 'a', 'Ada', 'ada@harbor.example', 1), (2, 'b', 'Bo', 'bo@harbor.example', 1), (3, 'c', 'Cal', 'cal@harbor.example', 0);
`

var harbor = define.App{
	Roles: []define.Role{{Name: "captain", May: "create read edit delete"}, {Name: "hand", May: "read"}},
	Tabs:  []define.Tabs{{Group: "harbor", Objects: "boat berth"}},
	Stages: map[string]define.Kind{
		"afloat": define.Open, "ashore": define.Done, "sunk": define.Lost,
	},
	Objects: []define.Object{
		{
			Name: "berth", Label: "Berth", Icon: "anchor",
			Fields: []define.Field{
				define.Text("name", "Berth"),
				define.Count("boats", "Boats", "boat", "berth_id"),
			},
		},
		{
			Name: "boat", Label: "Boat", Icon: "boat", Access: "private",
			Fields: []define.Field{
				define.Text("name", "Boat"),
				define.Number("length", "Length").Required(),
				define.Pick("rig", "Rig", "Sloop", "Ketch").Color("Ketch", "blue").Default("Sloop"),
				define.Section("Harbor"),
				define.Lookup("berth_id", "Berth", "berth").Tracked(),
				define.Stage("stage_id", "Season").Tracked(),
				define.Sum("mended", "Hours mended", "repair", "boat_id", "hours"),
			},
			Pipelines: []define.Pipeline{{Name: "Season", Steps: []define.Step{
				{Name: "Afloat", Category: "afloat"},
				{Name: "Laid up", Category: "ashore", Needs: "berth_id"},
				{Name: "Wrecked", Category: "sunk", Color: "red"},
			}}},
			Views: []define.View{
				{Name: "Long", Filters: []define.Filter{define.Where("length", ">", 8)}, Sort: "-length"},
				{Name: "Season", Board: "stage_id"},
			},
		},
		{
			Name: "repair", Label: "Repair", Of: "boat_id",
			Fields: []define.Field{
				define.Lookup("boat_id", "Boat", "boat").Required().Cascades(),
				define.Number("hours", "Hours").Required(),
			},
		},
		{
			Name: "voyage", Label: "Voyage", Under: "boat_id",
			Fields: []define.Field{
				define.Numbered("number", "Number", "V-{000}").Named(),
				define.Lookup("boat_id", "Boat", "boat").Required().Cascades(),
			},
		},
	},
}

func newApp(t *testing.T) (open func(define.App, ...func(*Engine)) *Engine) {
	t.Helper()
	Register()
	at, files := filepath.Join(t.TempDir(), "app.db"), t.TempDir()
	open = func(app define.App, parts ...func(*Engine)) *Engine {
		db, err := sql.Open("sqlite", at+"?_pragma=journal_mode(WAL)&_pragma=synchronous(OFF)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		if _, err := os.Stat(at); err != nil {
			if _, err := db.Exec(people + schema.All()); err != nil {
				t.Fatal(err)
			}
		}
		e, err := Open(context.Background(), db, "harbor", time.Now, append(parts, func(e *Engine) { e.Define(app) })...)
		if err != nil {
			t.Fatal(err)
		}
		if e.Data, err = os.OpenRoot(files); err != nil {
			t.Fatal(err)
		}
		e.People = func(_ context.Context, id int64) (*Viewer, error) {
			return &Viewer{ID: id, Name: map[int64]string{1: "Ada", 2: "Bo", 3: "Cal"}[id], Admin: id < 3, Roles: []string{"hand"}}, nil
		}
		return e
	}
	return open
}

func later() define.App {
	app := harbor
	app.Objects = slices.Clone(harbor.Objects)
	boat := &app.Objects[1]
	boat.Fields = slices.Clone(boat.Fields)
	boat.Fields[1] = define.Number("length", "Length overall").Required()
	boat.Fields[2] = define.Pick("rig", "Rigging", "Sloop", "Yawl").Default("Sloop")
	boat.Fields = append(boat.Fields, define.Date("launched", "Launched"))
	boat.Views = []define.View{{Name: "Long", Filters: []define.Filter{define.Where("length", ">", 9)}}, boat.Views[1]}
	return app
}

func TestARollUpReadsItsParentsOwn(t *testing.T) {
	e := newApp(t)(harbor)
	query, args, err := e.RollupSQL(e.Catalog(), e.Catalog().ByName["boat"].Field("mended"), 1)
	if err != nil {
		t.Fatal(err)
	}
	steps, err := Table(t.Context(), e.db, "EXPLAIN QUERY PLAN "+query, args...)
	if said := fmt.Sprint(steps); err != nil || !strings.Contains(said, "repair__boat_id") || strings.Contains(said, "record_") {
		t.Errorf("a roll-up walks more than its parent's own: %s, %v", said, err)
	}
}

func TestAnAppOfBoats(t *testing.T) {
	open, ctx := newApp(t), context.Background()
	e := open(harbor)
	ada, _ := e.People(ctx, 1)
	bo, _ := e.People(ctx, 2)
	cal, _ := e.People(ctx, 3)
	var berth, boat, note int64
	length := func() any {
		row, err := e.Get(ctx, ada, "boat", boat, []string{"length"})
		if err != nil {
			t.Fatal(err)
		}
		return row["length"]
	}
	listed := func(v *Viewer, q Query) (any, error) {
		page, err := e.List(ctx, v, q)
		if err != nil {
			return nil, err
		}
		return len(page.Records), nil
	}
	for _, step := range []struct {
		does string
		do   func() (any, error)
		want string
	}{
		{"a record is made", func() (any, error) {
			var err error
			if berth, err = e.Create(ctx, ada, "berth", map[string]any{"name": "A4"}); err != nil {
				return nil, err
			}
			for i, rig := range []any{"Sloop", nil, "Ketch"} {
				if boat, err = e.Create(ctx, ada, "boat", map[string]any{"name": fmt.Sprint("Tern ", i), "length": 8 + i, "rig": rig, "berth_id": berth}); err != nil {
					return nil, err
				}
				if _, err = e.Create(ctx, ada, "repair", map[string]any{"boat_id": boat, "hours": 2 + i}); err != nil {
					return nil, err
				}
			}
			row, err := e.Get(ctx, ada, "boat", boat, []string{"berth_id.boats", "mended", "stage_id.name"})
			return fmt.Sprintln(row["berth_id.boats"], row["mended"], row["stage_id.name"]), err
		}, "3 4 Afloat\n"},
		{"but not without what it needs", func() (any, error) {
			_, err := e.Create(ctx, ada, "boat", map[string]any{"name": "Gull", "rig": "Yawl"})
			return err.(*Error).In("pl"), nil
		}, "Potrzebne jest pole Length.\nRig musi mieć jedną z wartości: Sloop, Ketch."},
		{"its views list it", func() (any, error) {
			views := e.Catalog().ByName["boat"].Views
			long := views[slices.IndexFunc(views, func(v *View) bool { return v.Name == "Long" })]
			return listed(bo, Query{Object: "boat", Filters: long.Filters, Sort: long.Sort, Fields: long.Columns})
		}, "2"},
		{"it is reported on", func() (any, error) {
			a, err := e.Report(ctx, ada, Report{Object: "boat", Rows: []By{{Field: "rig"}}, Values: []Measure{{Fn: "sum", Field: "length"}}})
			return len(a.Rows), err
		}, "3"},
		{"a private one is its owner's alone", func() (any, error) { return listed(cal, Query{Object: "boat"}) }, "0"},
		{"and so is what is under it", func() (any, error) {
			id, err := e.Create(ctx, ada, "voyage", map[string]any{"boat_id": boat})
			if err != nil {
				return nil, err
			}
			row, err := e.Get(ctx, ada, "voyage", id, []string{"number"})
			if err != nil {
				return nil, err
			}
			seen, err := listed(cal, Query{Object: "voyage"})
			return fmt.Sprint(row["number"], " ", seen), err
		}, "V-001 0"},
		{"an open one is everyone's who may read it", func() (any, error) { return listed(cal, Query{Object: "berth"}) }, "1"},
		{"a flow asks before a change", func() (any, error) {
			id, err := e.SaveFlow(ctx, ada, FlowSpec{Name: "Long ones", Object: "boat", Trigger: "changed", Criteria: `length > 20`, Runs: "each",
				Steps: []Step{{Do: "ask", User: 2, Message: "May {{Name}} be {{Length}} long?"}}})
			if err != nil {
				return nil, err
			}
			if err = e.SwitchFlow(ctx, ada, id, true, 0); err != nil {
				return nil, err
			}
			err = e.Update(ctx, ada, "boat", boat, map[string]any{"length": 21}, nil)
			return length(), err
		}, "10"},
		{"and makes it once approved", func() (any, error) {
			asked, err := e.Approvals(ctx, bo)
			if err != nil {
				return nil, err
			}
			err = e.Decide(ctx, bo, asked[0].ID, true, "")
			return fmt.Sprint(asked[0].Request, " ", length()), err
		}, "May Tern 2 be 21 long? 21"},
		{"a mention reaches the bell", func() (any, error) {
			var err error
			if note, err = e.WriteNote(ctx, ada, Note{Records: []int64{boat}, Body: "Bo, see her keel", Mentions: []int64{2}}); err != nil {
				return nil, err
			}
			rung, _, err := e.Bell(ctx, bo, 0, 10)
			return fmt.Sprint(rung[0].Kind, " ", rung[0].Name), err
		}, "mentioned Tern 2"},
		{"and the timeline has it", func() (any, error) {
			line, err := e.Timeline(ctx, ada, "boat", boat, []string{"note"}, "", 10)
			return len(line.Past) == 1 && line.Past[0]["id"] == note, err
		}, "true"},
		{"working hours are kept", func() (any, error) {
			week := []Hours{}
			for day := 1; day < 6; day++ {
				week = append(week, Hours{Weekday: day, From: 9 * 60, To: 17 * 60})
			}
			id, err := e.SaveSchedule(ctx, ada, Schedule{Name: "Yard", Zone: "UTC", Week: week})
			if err != nil {
				return nil, err
			}
			if _, err := e.SaveHoliday(ctx, ada, Holiday{Name: "Launch day", Start: "2026-12-14"}); err != nil {
				return nil, err
			}
			hours, err := OpenHoursOf(ctx, e.db, sql.NullInt64{Int64: id, Valid: true})
			return hours.later(time.Date(2026, 12, 11, 16, 0, 0, 0, time.UTC), 0, 2).Format("Mon 15:04"), err
		}, "Tue 10:00"},
		{"it is exported", func() (any, error) {
			var out bytes.Buffer
			if err := e.Export(ctx, ada, &out, false); err != nil {
				return nil, err
			}
			z, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
			return slices.ContainsFunc(z.File, func(f *zip.File) bool { return f.Name == "objects/boat.ndjson" }), err
		}, "true"},
		{"an object made in Setup has a tab and the roles", func() (any, error) {
			o, err := e.MakeObject(ctx, ada, ObjectSpec{Label: "Crew", Tab: "harbor"})
			if err != nil {
				return nil, err
			}
			return fmt.Sprint(o.Name, len(e.Catalog().Tabs), o.access["captain"].Delete, o.access["hand"].Edit), nil
		}, "crew__c3 true false"},
		{"a later definition comes in beside what an admin changed", func() (any, error) {
			if err := e.ChangeField(ctx, ada, "boat", "length", map[string]any{"label": "Length, m"}); err != nil {
				return nil, err
			}
			e = open(later())
			o := e.Catalog().ByName["boat"]
			if err := e.Update(ctx, ada, "boat", boat, map[string]any{"launched": "2026-05-01", "rig": "Yawl"}, nil); err != nil {
				return nil, err
			}
			var rigs []string
			for _, v := range o.Field("rig").Values {
				rigs = append(rigs, fmt.Sprint(v.Value, v.Active))
			}
			return fmt.Sprint(o.Field("length").Label, "; ", o.Field("rig").Label, rigs, o.Sections[1].Fields, o.Views[3].Filters), nil
		}, "Length, m; Rigging[Slooptrue Ketchfalse Yawltrue] [berth_id stage_id mended launched] [{length > 9}]"},
		{"and nothing is lost", func() (any, error) { return listed(ada, Query{Object: "boat"}) }, "3"},
	} {
		if got, err := step.do(); err != nil || fmt.Sprint(got) != step.want {
			t.Fatalf("%s: %v, %v; want %s", step.does, got, err, step.want)
		}
	}
}
