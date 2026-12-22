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
)

func newApp(t *testing.T, parts ...func(*Engine)) *Engine {
	t.Helper()
	Register()
	at := filepath.Join(t.TempDir(), "app.db")
	open := func(how string) *sql.DB {
		db, err := sql.Open("sqlite", at+"?_pragma=synchronous(OFF)&_txlock=immediate"+how)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		return db
	}
	raw := open("")
	doc, _ := os.ReadFile("../../docs/SCHEMA.md")
	_, kit, _ := strings.Cut(string(doc), "```sql kit\n")
	kit, _, _ = strings.Cut(kit, "```")
	files, _ := filepath.Glob("../../db/migrations/*.sql")
	slices.Sort(files)
	setup := []string{`PRAGMA journal_mode = WAL`, kit}
	for _, f := range files {
		body, _ := os.ReadFile(f)
		setup = append(setup, string(body))
	}
	for _, s := range append(setup, `INSERT INTO _user (id, llocal_id, name, email, is_owner) VALUES (1, 'a', 'Ada', 'ada@harbor.example', 1), (2, 'b', 'Bo', 'bo@harbor.example', 1), (3, 'c', 'Cal', 'cal@harbor.example', 0)`) {
		if _, err := raw.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	e, err := Open(context.Background(), open("&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"), "harbor", time.Now, parts...)
	if err != nil {
		t.Fatal(err)
	}
	if e.Data, err = os.OpenRoot(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	e.People = func(_ context.Context, id int64) (*Viewer, error) {
		return &Viewer{ID: id, Name: map[int64]string{1: "Ada", 2: "Bo", 3: "Cal"}[id], Admin: id < 3}, nil
	}
	return e
}

func TestAnAppOfBoats(t *testing.T) {
	e, ctx := newApp(t), context.Background()
	ada, _ := e.People(ctx, 1)
	bo, _ := e.People(ctx, 2)
	cal, _ := e.People(ctx, 3)
	var boat, note int64
	stern := func() any {
		row, err := e.Get(ctx, ada, "boat__c", boat, []string{"berth__c"})
		if err != nil {
			t.Fatal(err)
		}
		return row["berth__c"]
	}
	for _, step := range []struct {
		does string
		do   func() (any, error)
		want string
	}{
		{"an object is made", func() (any, error) {
			o, err := e.MakeObject(ctx, ada, ObjectSpec{Label: "Boat"})
			return o.Name, err
		}, "boat__c"},
		{"with fields", func() (any, error) {
			for _, f := range []FieldSpec{{Label: "Length", Type: "number", Required: true}, {Label: "Rig", Type: "picklist", Values: []Value{{Value: "Sloop"}, {Value: "Ketch"}}}, {Label: "Berth", Type: "text"}} {
				f.Object = "boat__c"
				if _, err := e.MakeField(ctx, ada, f); err != nil {
					return nil, err
				}
			}
			return len(e.Catalog().ByName["boat__c"].Field("rig__c").Values), nil
		}, "2"},
		{"a record is made", func() (any, error) {
			for i, rig := range []string{"Sloop", "Sloop", "Ketch"} {
				var err error
				if boat, err = e.Create(ctx, ada, "boat__c", map[string]any{"name": fmt.Sprint("Tern ", i), "length__c": 8 + i, "rig__c": rig}); err != nil {
					return nil, err
				}
			}
			return boat > 0, nil
		}, "true"},
		{"but not without what it needs", func() (any, error) {
			_, err := e.Create(ctx, ada, "boat__c", map[string]any{"name": "Gull", "rig__c": "Yawl"})
			return err.(*Error).In("pl"), nil
		}, "Potrzebne jest pole Length.\nRig musi mieć jedną z wartości: Sloop, Ketch."},
		{"it is listed and counted", func() (any, error) {
			page, err := e.List(ctx, bo, Query{Object: "boat__c", Filters: []Filter{{Field: "length__c", Op: ">", Value: 8}}})
			if err != nil {
				return nil, err
			}
			sums, err := e.Totals(ctx, bo, Query{Object: "boat__c"}, []string{"length__c"}, "")
			return fmt.Sprint(len(page.Records), " of ", sums.Count), err
		}, "2 of 3"},
		{"and reported on", func() (any, error) {
			a, err := e.Report(ctx, ada, Report{Object: "boat__c", Rows: []By{{Field: "rig__c"}}, Values: []Measure{{Fn: "sum", Field: "length__c"}}})
			return len(a.Rows), err
		}, "2"},
		{"by those who may read it", func() (any, error) {
			page, err := e.List(ctx, cal, Query{Object: "boat__c"})
			return len(page.Records), err
		}, "0"},
		{"a flow asks before a change", func() (any, error) {
			id, err := e.SaveFlow(ctx, ada, FlowSpec{Name: "Berths", Object: "boat__c", Trigger: "changed", Criteria: `NOT(ISBLANK(Berth__c))`, Runs: "each",
				Steps: []Step{{Do: "ask", User: 2, Message: "May {{Name}} have {{Berth__c}}?"}}})
			if err != nil {
				return nil, err
			}
			if err = e.SwitchFlow(ctx, ada, id, true, 0); err != nil {
				return nil, err
			}
			err = e.Update(ctx, ada, "boat__c", boat, map[string]any{"berth__c": "A4"}, nil)
			return stern(), err
		}, "<nil>"},
		{"and makes it once approved", func() (any, error) {
			asked, err := e.Approvals(ctx, bo)
			if err != nil {
				return nil, err
			}
			err = e.Decide(ctx, bo, asked[0].ID, true, "")
			return fmt.Sprint(asked[0].Request, " ", stern()), err
		}, "May Tern 2 have A4? A4"},
		{"a mention reaches the bell", func() (any, error) {
			var err error
			if note, err = e.WriteNote(ctx, ada, Note{Records: []int64{boat}, Body: "Bo, see her keel", Mentions: []int64{2}}); err != nil {
				return nil, err
			}
			rung, _, err := e.Bell(ctx, bo, 0, 10)
			return fmt.Sprint(rung[0].Kind, " ", rung[0].Name), err
		}, "mentioned Tern 2"},
		{"and the timeline has it", func() (any, error) {
			line, err := e.Timeline(ctx, ada, "boat__c", boat, []string{"note"}, "", 10)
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
			return slices.ContainsFunc(z.File, func(f *zip.File) bool { return f.Name == "objects/boat__c.ndjson" }), err
		}, "true"},
	} {
		if got, err := step.do(); err != nil || fmt.Sprint(got) != step.want {
			t.Fatalf("%s: %v, %v; want %s", step.does, got, err, step.want)
		}
	}
}
