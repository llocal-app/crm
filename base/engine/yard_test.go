package engine

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/llocal-app/crm/base/define"
)

type yard struct {
	*Engine
	ctx     context.Context
	readers [3]*Viewer
	ids     map[string]int64
	day     string
}

var harborYard = define.App{
	Roles: []define.Role{{Name: "hand", May: "create read edit delete"}, {Name: "guest", May: "read"}},
	Objects: []define.Object{
		{Name: "boat", Label: "Boat", Access: "private", Fields: []define.Field{define.Text("name", "Boat"), define.Date("sold", "Sold")}},
		{Name: "chore", Label: "Chore", History: true, Words: true, AnyTeam: true, Spans: "state lead crew cost", Near: "boat", Aside: "shelved boat.sold", Fields: []define.Field{
			define.Text("name", "Chore").Searched(),
			define.Lookup("boat", "Boat", "boat"),
			define.Lookup("under", "Under", "chore"),
			define.Person("lead", "Lead"),
			define.Pick("state", "State", "Waiting", "Doing", "Ashore"),
			define.Money("cost", "Cost"),
			define.People("crew", "Crew"),
			define.Lookups("beside", "Beside", "boat"),
			define.Groups("gangs", "Gangs"),
			define.Duration("time", "Time"),
			define.Decimal("weight", "Weight"),
			define.Rank("place", "Place"),
			define.LongText("notes", "Notes").Searched(),
			define.Text("remark", "Remark").Searched(),
			define.Date("shelved", "Shelved"),
			define.Pick("work", "Work", "Hull", "Rig").Under("Hull", "Paint", "Other").Under("Rig", "Other"),
			define.Picks("gear", "Gear", "Rope", "Paint"),
			define.Rating("wear", "Wear"),
			define.Slider("ready", "Ready"),
			define.Formula("worry", "Worry", "number", "wear * (100 - ready) / 100"),
		}},
	},
}

func newYard(t *testing.T) *yard {
	t.Helper()
	y := &yard{Engine: newApp(t)(harborYard), ctx: context.Background(), ids: map[string]int64{}, day: "2026-03-01"}
	y.Now = func() time.Time {
		at, _ := time.Parse(time.DateTime, y.day+" 18:00:00")
		return at
	}
	y.readers = [3]*Viewer{{ID: 1, Name: "Ada", Admin: true}, {ID: 2, Name: "Bo", Roles: []string{"hand"}, Teams: []int64{1}}, {ID: 3, Name: "Cal", Roles: []string{"guest"}}}
	ada := y.readers[0]
	if _, err := y.db.Exec(`INSERT INTO _group (id, llocal_id, name) VALUES (1, 'yard', 'Yard'), (2, 'office', 'Office'); INSERT INTO _user_group VALUES (1, 2), (2, 1)`); err != nil {
		t.Fatal(err)
	}
	ok := func(err error) {
		if t.Helper(); err != nil {
			t.Fatal(err)
		}
	}
	for _, hidden := range []string{"cost", "remark"} {
		ok(y.SetFieldAccess(y.ctx, ada, "chore", hidden, map[string]string{"guest": "hidden"}))
	}
	make := func(object, name string, values map[string]any) {
		t.Helper()
		values["name"] = name
		for field, v := range values {
			if text, ok := v.(string); ok && field != "name" {
				values[field] = y.named(text)
			}
		}
		id, err := y.Create(y.ctx, ada, object, values)
		ok(err)
		y.ids[name] = id
	}
	make("boat", "Tern", map[string]any{"owner_id": 2})
	make("boat", "Gull", map[string]any{})
	make("chore", "Refit", map[string]any{"boat": "#Tern", "state": "Doing", "lead": 1, "cost": 900, "crew": []any{1, 2}, "beside": "#Tern;#Gull", "time": "1d 4h", "work": "Hull", "notes": "Painting the topsides, then management signs", "remark": "late payer"})
	make("chore", "Hull", map[string]any{"boat": "#Tern", "state": "Doing", "lead": 2, "under": "#Refit", "cost": 500, "crew": 2, "work": "Hull/Other", "weight": 12.5, "wear": 4, "ready": 50})
	make("chore", "Sand", map[string]any{"state": "Ashore", "lead": 2, "under": "#Hull", "cost": 500, "crew": []any{3}, "beside": "#Gull", "time": 1800, "work": "Hull/Paint", "notes": "Topsides: two coats of paint"})
	make("chore", "Rig", map[string]any{"boat": "#Gull", "state": "Waiting", "cost": 100, "work": "Rig/Other", "weight": "0.1"})
	make("chore", "Mast", map[string]any{"boat": "#Gull", "state": "Ashore", "lead": 1, "under": "#Rig"})
	_, err := y.WriteNote(y.ctx, y.readers[1], Note{Records: []int64{y.ids["Rig"]}, Body: "Shrouds need painting"})
	ok(err)
	return y
}

// carry pulls all this app holds into another, whose flows run or are quiet while it does.
func (y *yard) carry(t *testing.T, there *Engine, flows bool) {
	t.Helper()
	ada, out := y.readers[0], bytes.Buffer{}
	ok := func(err error) {
		if t.Helper(); err != nil {
			t.Fatal(err)
		}
	}
	drain := func() {
		for more := true; more; {
			var err error
			more, err = there.Work(y.ctx)
			ok(err)
		}
	}
	ok(y.Export(y.ctx, ada, &out, false))
	run, err := there.StartImport(y.ctx, ada, "yard.zip", int64(out.Len()))
	ok(err)
	_, err = there.AddImportPiece(y.ctx, ada, run.ID, 0, &out)
	ok(err)
	drain()
	plan, err := there.ImportMapping(y.ctx, ada, run.ID)
	ok(err)
	_, err = there.SaveImportMapping(y.ctx, ada, run.ID, plan.Mapping)
	ok(err)
	_, err = there.LoadImport(y.ctx, ada, run.ID, false, flows)
	ok(err)
	drain()
}

func (y *yard) named(names string) string {
	for name, id := range y.ids {
		names = strings.ReplaceAll(names, "#"+name, fmt.Sprint(id))
	}
	return names
}

func (y *yard) filters(t *testing.T, text string) (filters []Filter) {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(y.named(text)))
	dec.UseNumber()
	if err := dec.Decode(&filters); err != nil {
		t.Fatal(err, text)
	}
	return filters
}

func (y *yard) finds(t *testing.T, filters, sort string, wants ...string) {
	t.Helper()
	q := Query{Object: "chore", Fields: []string{"name"}, Filters: y.filters(t, filters), Sort: strings.Split(cmp.Or(sort, "name"), ",")}
	for i, want := range wants {
		page, err := y.List(y.ctx, y.readers[i], q)
		got := []string{}
		if err != nil {
			got = append(got, err.Error())
		} else {
			for _, r := range page.Records {
				got = append(got, Str(r["name"]))
			}
		}
		if said := strings.Join(got, " "); said != want && want != "*" && (want != "no field" || !strings.Contains(said, "have no field called")) {
			t.Errorf("%s by %q for %s: %s; want %s", filters, sort, y.readers[i].Name, said, want)
		}
	}
}

func TestWhatAFilterFinds(t *testing.T) {
	y := newYard(t)
	if _, err := y.db.Exec(y.named(`INSERT INTO follower (record_id, user_id) VALUES (#Sand, 2), (#Sand, 3), (#Hull, 2)`)); err != nil {
		t.Fatal(err)
	}
	if err := y.Viewed(y.ctx, y.readers[1], "chore", y.ids["Rig"]); err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct{ filters, sort, ada, bo, cal string }{
		{`[{"field": "state", "op": "=", "value": "Doing"}, {"field": "lead", "op": "=", "value": "me"}]`, "", "Refit", "Hull", ""},
		{`[{"op": "or", "value": [{"field": "state", "op": "=", "value": "Waiting"}, {"op": "and", "value": [{"field": "state", "op": "=", "value": "Ashore"}, {"field": "under.name", "op": "=", "value": "Hull"}]}]}]`, "", "Rig Sand", "Rig Sand", "Rig Sand"},
		{`[{"op": "not", "value": [{"field": "lead", "op": "=", "value": 2}]}]`, "", "Mast Refit Rig", "Mast Refit Rig", "Mast Refit Rig"},
		{`[{"field": "boat.name", "op": "=", "value": "Gull"}]`, "", "Mast Rig", "", ""},
		{`[{"op": "not", "value": [{"field": "boat.name", "op": "=", "value": "Gull"}]}, {"field": "boat", "op": "not_blank"}]`, "", "Hull Refit", "Hull Mast Refit Rig", "Hull Mast Refit Rig"},
		{`[{"field": "cost", "op": ">", "value": 200}]`, "", "Hull Refit Sand", "Hull Refit Sand", "no field"},
		{`[{"op": "or", "value": [{"field": "state", "op": "=", "value": "Waiting"}, {"field": "cost", "op": ">", "value": 200}]}]`, "", "Hull Refit Rig Sand", "Hull Refit Rig Sand", "no field"},
		{`[{"field": "chore:under", "op": "some", "value": [{"field": "state", "op": "=", "value": "Ashore"}]}]`, "", "Hull Rig", "Hull Rig", "Hull Rig"},
		{`[{"field": "chore:under*", "op": "some", "value": [{"field": "state", "op": "=", "value": "Ashore"}]}]`, "", "Hull Refit Rig", "Hull Refit Rig", "Hull Refit Rig"},
		{`[{"field": "chore:under*", "op": "all", "value": [{"field": "state", "op": "=", "value": "Ashore"}]}, {"field": "chore:under", "op": "count > 0", "value": []}]`, "", "Hull Rig", "Hull Rig", "Hull Rig"},
		{`[{"field": "chore:under*", "op": "count >= 2", "value": []}]`, "", "Refit", "Refit", "Refit"},
		{`[{"field": "chore:under", "op": "count = 0", "value": []}]`, "", "Mast Sand", "Mast Sand", "Mast Sand"},
		{`[{"field": "boat.chore:boat", "op": "none", "value": [{"field": "state", "op": "=", "value": "Waiting"}]}]`, "", "Hull Refit", "Hull Refit", ""},
		{`[{"field": "chore:under", "op": "some", "value": [{"field": "cost", "op": ">", "value": 200}]}]`, "", "Hull Refit", "Hull Refit", "no field"},
		{`[{"field": "under", "op": "under", "value": #Refit}]`, "", "Hull Sand", "Hull Sand", "Hull Sand"},
		{`[{"field": "lead", "op": "member_of", "value": 1}]`, "", "Hull Sand", "Hull Sand", "Hull Sand"},
		{`[{"field": "lead", "op": "member_of", "value": "mine"}]`, "", "", "Hull Sand", ""},
		{`[{"field": "crew", "op": "includes", "value": "me"}]`, "", "Refit", "Hull Refit", "Sand"},
		{`[{"field": "crew", "op": "in", "value": [1, 3]}]`, "", "Refit Sand", "Refit Sand", "Refit Sand"},
		{`[{"field": "crew", "op": "member_of", "value": 1}]`, "", "Hull Refit", "Hull Refit", "Hull Refit"},
		{`[{"field": "beside", "op": "some", "value": [{"field": "name", "op": "=", "value": "Gull"}]}]`, "", "Refit Sand", "", ""},
		{`[{"field": "beside", "op": "count >= 2", "value": []}]`, "", "Refit", "", ""},
		{`[{"field": "beside", "op": "count < 2", "value": []}, {"field": "beside", "op": "not_blank"}]`, "", "Sand", "Refit Sand", "Refit Sand"},
		{`[{"field": "under.crew", "op": "some", "value": [{"field": "name", "op": "=", "value": "Ada"}]}]`, "", "Hull", "Hull", "Hull"},
		{`[{"field": "work", "op": "under", "value": "Hull"}, {"field": "time", "op": "<=", "value": "30m"}]`, "", "Sand", "Sand", "Sand"},
		{`[{"field": "weight", "op": "=", "value": "0.10"}]`, "", "Rig", "Rig", "Rig"},
		{`[{"op": "matches", "value": "paint"}]`, "", "Refit Rig Sand", "Refit Rig Sand", "Refit Rig Sand"},
		{`[{"field": "notes", "op": "matches", "value": "paints topside"}]`, "", "Refit Sand", "Refit Sand", "Refit Sand"},
		{`[{"field": "notes", "op": "matches", "value": "\"painting the topsides\""}]`, "", "Refit", "Refit", "Refit"},
		{`[{"field": "notes", "op": "matches", "value": "manageme* sign"}]`, "", "Refit", "Refit", "Refit"},
		{`[{"field": "talk", "op": "matches", "value": "shroud"}]`, "", "Rig", "Rig", "Rig"},
		{`[{"op": "matches", "value": "payer"}]`, "", "Refit", "Refit", ""},
		{`[{"op": "matches", "value": "coat payer"}]`, "", "", "", ""},
		{`[{"field": "remark", "op": "matches", "value": "payer"}]`, "", "Refit", "Refit", "no field"},
		{`[{"field": "notes", "op": "matches", "value": "man?gement s*ns"}]`, "", "Refit", "Refit", "Refit"},
		{`[{"field": "notes", "op": "matches", "value": "co?t"}]`, "", "", "", ""},
		{`[{"field": "followers", "op": "includes", "value": "me"}]`, "", "", "Hull Sand", "Sand"},
		{`[{"field": "followers", "op": "member_of", "value": 2}]`, "", "", "", ""},
		{`[{"field": "followers.count", "op": ">=", "value": 2}]`, "", "Sand", "Sand", "Sand"},
		{`[{"field": "followers", "op": "blank"}, {"field": "files.count", "op": "=", "value": 0}]`, "-lead.blank", "Rig Mast Refit", "Rig Mast Refit", "Rig Mast Refit"},
		{`[{"field": "viewed_at", "op": "not_blank"}]`, "-viewed_at", "", "Rig", ""},
		{`[{"field": "viewed_at.blank", "op": "=", "value": 0}]`, "viewed_at.blank,-viewed_at", "", "Rig", ""},
		{`[{"op": "touched", "value": {"by": 2}}]`, "", "Rig", "Rig", "Rig"},
		{`[{"op": "touched", "value": {"by": 1, "before": "2026-03-01"}}]`, "", "", "", ""},
		{`[{"field": "state.position", "op": ">=", "value": 1}]`, "-state.position,lead.name,-name", "Mast Sand Refit Hull", "Mast Sand Refit Hull", "Mast Sand Refit Hull"},
		{`[]`, "boat.name,-cost", "Sand Rig Mast Refit Hull", "Sand Rig Mast Refit Hull", "no field"},
	} {
		y.finds(t, x.filters, x.sort, x.ada, x.bo, x.cal)
	}
	const kept = `[{"op":"or","value":[{"field":"cost","op":"=","value":200},{"field":"chore:under*","op":"some","value":[{"field":"under.state","op":"in","value":["Doing"]}]}]}]`
	if _, err := y.SaveView(y.ctx, y.readers[0], "chore", View{Name: "Dear", Filters: y.filters(t, kept)}); err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{kept, kept, ""} {
		got := ""
		for _, o := range y.For(y.readers[i]).Objects {
			for _, view := range o.Views {
				if view.Name == "Dear" {
					raw, _ := json.Marshal(view.Filters)
					got = string(raw)
				}
			}
		}
		if got != want {
			t.Errorf("the saved view for %s: %s", y.readers[i].Name, got)
		}
	}
}

func TestWhatIsSetAside(t *testing.T) {
	y := newYard(t)
	ada := y.readers[0]
	if err := y.Update(y.ctx, ada, "chore", y.ids["Sand"], map[string]any{"shelved": "2026-02-01", "owner_team_id": 2}, nil); err != nil {
		t.Fatal(err)
	}
	if err := y.Update(y.ctx, ada, "boat", y.ids["Gull"], map[string]any{"sold": "2026-02-01"}, nil); err != nil {
		t.Fatal(err)
	}
	y.finds(t, `[]`, "", "Hull Refit")
	y.finds(t, `[{"field": "shelved", "op": "not_blank"}]`, "", "Sand")
	y.finds(t, `[{"op": "or", "value": [{"field": "boat.sold", "op": "not_blank"}, {"field": "state", "op": "=", "value": "Doing"}]}]`, "", "Hull Mast Refit Rig")
	if hits, err := y.Find(y.ctx, ada, "sand", "", false, 10); err != nil || len(hits) != 0 {
		t.Errorf("a search finds what was set aside: %v, %v", hits, err)
	}
	y.finds(t, `[{"op": "and", "value": [{"field": "boat", "op": "=", "value": #Gull}]}]`, "", "Mast Rig")
	y.finds(t, `[{"field": "boat", "op": "in", "value": [#Gull]}]`, "", "Mast Rig")
	y.finds(t, `[{"field": "boat", "op": "in", "value": [#Gull, #Tern]}]`, "", "Hull Refit")
	if acts, _, err := y.idsOf(y.ctx, y.db, y.Catalog(), ada, Query{Object: "chore", Filters: y.filters(t, `[{"field": "boat", "op": "=", "value": #Gull}]`)}, 10); err != nil || len(acts) != 0 {
		t.Errorf("a flow acts on what was set aside: %v, %v", acts, err)
	}
	if _, err := y.Get(y.ctx, ada, "chore", y.ids["Sand"], []string{"name"}); err != nil {
		t.Errorf("what was set aside still opens: %v", err)
	}
	y.Guard(func(_ *Work, id int64) error {
		if id == y.ids["Gull"] {
			return errors.New("sold")
		}
		return nil
	})
	for _, boat := range []string{"Gull", "Tern"} {
		_, said := y.WriteNote(y.ctx, ada, Note{Records: []int64{y.ids[boat]}, Body: Prose("Ahoy")})
		for road, err := range map[string]error{"a note": said, "a follower": y.Follow(y.ctx, ada, "boat", y.ids[boat], ada.ID, true)} {
			if (err == nil) != (boat == "Tern") {
				t.Errorf("%s on %s: %v", road, boat, err)
			}
		}
	}
}

func TestAFieldARecordDoesNotHave(t *testing.T) {
	y := newYard(t)
	ada, hull := y.readers[0], y.ids["Hull"]
	for _, values := range []map[string]any{{"cost": 700, "crew": []any{2, 3}, "beside": y.ids["Gull"], "notes": "Paint it twice"}, {"boat": y.ids["Gull"]}} {
		if err := y.Update(y.ctx, ada, "chore", hull, values, nil); err != nil {
			t.Fatal(err)
		}
	}
	trait := y.traits["chore"]
	trait.Absent = func(f *Field, at func(string) string) string {
		if slices.Contains([]string{"cost", "crew", "beside", "notes", "worry"}, f.Name) {
			return at("boat.name") + " = 'Gull'"
		}
		return ""
	}
	y.Trait("chore", trait)
	if err := y.Queue(y.ctx, y.db, "reindex", fmt.Sprint(y.Catalog().ByName["chore"].ID), y.Now()); err != nil {
		t.Fatal(err)
	}
	for more := true; more; {
		var err error
		if more, err = y.Work(y.ctx); err != nil {
			t.Fatal(err)
		}
	}
	for _, x := range []struct{ filters, sort, ada string }{
		{`[{"field": "cost", "op": ">", "value": 0}]`, "-cost", "Refit Sand"},
		{`[{"field": "cost", "op": "blank"}]`, "", "Hull Mast Rig"},
		{`[{"field": "crew", "op": "in", "value": [2, 3]}]`, "", "Refit Sand"},
		{`[{"field": "crew", "op": "was", "value": 2}]`, "", "Refit"},
		{`[{"field": "crew", "op": "was_not", "value": 2}]`, "", "Hull Mast Rig Sand"},
		{`[{"field": "cost", "op": "changed", "value": {}}]`, "", ""},
		{`[{"field": "beside", "op": "count = 0", "value": []}]`, "", "Hull Mast Rig"},
		{`[{"field": "under.cost", "op": "=", "value": 700}]`, "", ""},
		{`[{"field": "worry", "op": "blank"}]`, "", "Hull Mast Rig"},
		{`[{"field": "notes", "op": "matches", "value": "paint"}]`, "", "Refit Sand"},
		{`[{"op": "matches", "value": "twice"}]`, "", ""},
	} {
		y.finds(t, x.filters, x.sort, x.ada)
	}
	if list, err := y.ListSQL(y.Catalog(), ada, Query{Object: "chore", Filters: []Filter{{Field: "cost", Op: ">", Value: 0}}}); err != nil || !strings.Contains(list.SQL, `t."cost" > `) {
		t.Error("no index could answer", list.SQL, err)
	}
	row, err := y.Get(y.ctx, ada, "chore", hull, []string{"cost", "crew", "crew.name", "state"})
	if err != nil || row["cost"] != nil || row["crew"] != nil || row["state"] != "Doing" {
		t.Error(row, err)
	}
	past, err := y.History(y.ctx, ada, "chore", hull)
	turns, second := y.Turns(y.ctx, ada, Query{Object: "chore"}, "cost", "boat")
	if err != nil || second != nil || len(past) != 1 || past[0].Field != "boat" || len(turns) != 1 {
		t.Error(past, turns, err, second)
	}
	if err := y.Update(y.ctx, ada, "chore", hull, map[string]any{"boat": y.ids["Tern"]}, nil); err != nil {
		t.Fatal(err)
	}
	y.finds(t, `[{"field": "cost", "op": "=", "value": 700}, {"field": "crew", "op": "includes", "value": 3}, {"field": "worry", "op": "=", "value": 2}]`, "", "Hull")
}

func TestEachKindOfField(t *testing.T) {
	y := newYard(t)
	ada, rig := y.readers[0], y.ids["Rig"]
	for _, x := range []struct{ field, set, shown, said, refused string }{
		{"crew", `[2, 1, 2]`, `[1,2] ["Ada","Bo"]`, "Ada, Bo", `[9]`},
		{"beside", `"#Gull;#Tern"`, `[#Tern,#Gull] ["Tern","Gull"]`, "Tern, Gull", `"Gull"`},
		{"gangs", `[2]`, `[2] ["Office"]`, "Office", `[3]`},
		{"time", `"2h 30m"`, `9000`, "2h 30m", `"soon"`},
		{"weight", `"1234.000001"`, `1234.000001`, "1,234.000001", `0.0000001`},
		{"work", `"Hull/Paint"`, `"Hull/Paint"`, "Hull / Paint", `"Paint/Hull"`},
		{"wear", `4`, `4`, "4", `4.5`},
		{"wear", `5`, `5`, "5", `6`},
		{"ready", `0`, `0`, "0", `101`},
	} {
		set := func(raw string) error {
			var v any
			json.Unmarshal([]byte(y.named(raw)), &v)
			return y.Update(y.ctx, ada, "chore", rig, map[string]any{x.field: v}, nil)
		}
		if err := set(x.set); err != nil {
			t.Fatal(x.field, err)
		}
		row, err := y.Get(y.ctx, ada, "chore", rig, []string{x.field})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(row[x.field])
		got := string(raw)
		if names, ok := row[x.field+".name"].(json.RawMessage); ok {
			got += " " + string(names)
		}
		var stored any
		y.db.QueryRow(fmt.Sprintf(`SELECT %s FROM chore WHERE id = ?`, x.field), rig).Scan(&stored)
		said := y.Catalog().Said(y.ctx, y.db, y.Catalog().ByName["chore"].Field(x.field), stored)
		if got != y.named(x.shown) || said != x.said || set(x.refused) == nil {
			t.Errorf("%s: shown %s, said %q; want %s, %q, and %s refused", x.field, got, said, y.named(x.shown), x.said, x.refused)
		}
	}
	for _, x := range []struct{ access, names string }{{"", `["Tern",null]`}, {"hidden", `[null,null]`}} {
		if err := y.SetFieldAccess(y.ctx, ada, "boat", "name", map[string]string{"hand": x.access}); err != nil {
			t.Fatal(err)
		}
		row, err := y.Get(y.ctx, y.readers[1], "chore", y.ids["Refit"], []string{"beside"})
		if err != nil || fmt.Sprintf("%s", row["beside.name"]) != x.names {
			t.Errorf("the boats' names for Bo, their name %q: %s, %v", x.access, row["beside.name"], err)
		}
	}
	for _, f := range []FieldSpec{{Label: "Grade", Type: "picklist", Values: []Value{{Value: "Good"}, {Value: "Fair", Parent: "Good"}}}, {Label: "Draft", Type: "decimal"}} {
		f.Object = "chore"
		if _, err := y.MakeField(y.ctx, ada, f); err != nil {
			t.Fatal(err)
		}
	}
	if err := y.Update(y.ctx, ada, "chore", y.ids["Refit"], map[string]any{"grade__c": "Good/Fair", "draft__c": 1.25}, nil); err != nil {
		t.Fatal(err)
	}
	if err := y.Rank(y.ctx, ada, "chore", []int64{y.ids["Sand"]}, Beside{Before: y.ids["Refit"]}); err != nil {
		t.Fatal(err)
	}
	theirs := newApp(t)(harborYard)
	theirs.db.Exec(`INSERT INTO _group (id, llocal_id, name) VALUES (7, 'office', 'Office')`)
	y.carry(t, theirs, false)
	fields := []string{"name", "crew.name", "gangs.name", "time", "weight", "work", "grade__c", "draft__c"}
	records := func(e *Engine) string {
		page, err := e.List(y.ctx, ada, Query{Object: "chore", Fields: fields, Filters: y.filters(t, `[{"field": "beside", "op": "some", "value": [{"field": "name", "op": "=", "value": "Gull"}]}]`)})
		if err != nil {
			t.Fatal(err)
		}
		var said strings.Builder
		for _, r := range page.Records {
			for _, f := range fields {
				raw, _ := json.Marshal(r[f])
				said.Write(append(raw, ' '))
			}
		}
		return said.String()
	}
	if ours, got := records(y.Engine), records(theirs); got != ours {
		t.Errorf("moved to another app they read\n%s\nnot\n%s", got, ours)
	}
	if values := theirs.Catalog().ByName["chore"].Field("grade__c").Values; values[1].Parent != "Good" || values[1].Label != "Fair" {
		t.Errorf("a choice in two steps moved as %v", values)
	}
}

func TestWhatThePastSays(t *testing.T) {
	y := newYard(t)
	for _, step := range []struct {
		day string
		who int
		job string
		set map[string]any
	}{
		{"2026-03-02", 0, "Rig", map[string]any{"state": "Doing"}},
		{"2026-03-03", 1, "Rig", map[string]any{"state": "Ashore", "crew": "1;2"}},
		{"2026-03-04", 1, "Rig", map[string]any{"crew": "2;3"}},
		{"2026-03-05", 0, "Rig", map[string]any{"state": "Doing", "lead": 2}},
		{"2026-03-05", 0, "Rig", map[string]any{"state": "Waiting"}},
		{"2026-03-05", 0, "Rig", map[string]any{"state": "Doing"}},
		{"2026-03-05", 0, "Hull", map[string]any{"lead": 1, "weight": 13.5, "cost": 600}},
		{"2026-03-06", 0, "Rig", map[string]any{"crew": nil}},
		{"2026-03-06", 0, "Mast", map[string]any{"remark": "late"}},
	} {
		y.day = step.day
		if err := y.Update(y.ctx, y.readers[step.who], "chore", y.ids[step.job], step.set, nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, x := range []struct{ filter, ada, bo, cal string }{
		{`{"field": "state", "op": "was", "value": "Ashore"}`, "Mast Rig Sand", "Mast Rig Sand", "Mast Rig Sand"},
		{`{"field": "state", "op": "was", "value": {"is": "Ashore", "before": "2026-03-03"}}`, "Mast Sand", "Mast Sand", "Mast Sand"},
		{`{"field": "state", "op": "was", "value": {"is": ["Ashore", "Waiting"], "by": "me"}}`, "Mast Rig Sand", "Rig", ""},
		{`{"field": "state", "op": "was_not", "value": ["Ashore", "Waiting"]}`, "Hull Refit", "Hull Refit", "Hull Refit"},
		{`{"field": "state", "op": "changed"}`, "Rig", "Rig", "Rig"},
		{`{"field": "state", "op": "changed", "value": {"from": "Waiting", "to": "Ashore"}}`, "", "", ""},
		{`{"field": "state", "op": "changed", "value": {"from": "Doing", "to": "Ashore", "on": "2026-03-03", "by": 2}}`, "Rig", "Rig", "Rig"},
		{`{"field": "state", "op": "changed", "value": {"from": "Ashore", "after": "2026-03-04", "before": "2026-03-05T19:00:00Z"}}`, "Rig", "Rig", "Rig"},
		{`{"field": "crew", "op": "was", "value": {"is": 1, "during": ["2026-03-03", "2026-03-04"]}}`, "Refit Rig", "Refit Rig", "Refit Rig"},
		{`{"field": "crew", "op": "changed", "value": {"to": 3, "by": "me"}}`, "", "Rig", ""},
		{`{"field": "crew", "op": "changed", "value": {"from": 1}}`, "Rig", "Rig", "Rig"},
		{`{"field": "lead", "op": "was", "value": null}`, "Rig", "Rig", "Rig"},
		{`{"field": "lead", "op": "was", "value": {"is": 2, "after": "2026-03-05"}}`, "Rig Sand", "Rig Sand", "Rig Sand"},
		{`{"field": "under.state", "op": "was", "value": "Waiting"}`, "Mast", "Mast", "Mast"},
		{`{"field": "weight", "op": "changed", "value": {"to": 13.5}}`, "Hull", "Hull", "Hull"},
		{`{"field": "cost", "op": "was", "value": 500}`, "Hull Sand", "Hull Sand", "no field"},
		{`{"op": "touched", "value": {"by": 1, "after": "2026-03-04"}}`, "Hull Mast Rig", "Hull Mast Rig", "Hull Rig"},
		{`{"op": "touched", "value": {"by": "me", "on": "2026-03-03"}}`, "", "Rig", ""},
	} {
		y.finds(t, "["+x.filter+"]", "", x.ada, x.bo, x.cal)
	}
	spans := func() string {
		held, err := y.Spans(y.ctx, y.readers[2], Query{Object: "chore", Filters: y.filters(t, `[{"field": "name", "op": "=", "value": "Rig"}]`)}, "state", "crew")
		if err != nil {
			t.Fatal(err)
		}
		var said []string
		for _, h := range held {
			said = append(said, strings.Trim(fmt.Sprint(h.Value, " ", h.From[8:10], "-", strings.TrimSuffix(h.Until, "T18:00:00Z")), "-"))
		}
		return strings.ReplaceAll(strings.Join(said, ", "), "2026-03-", "")
	}
	const want = "Waiting 01-02, <nil> 01-03, Doing 02-03, Ashore 03-05, 1 03-04, 2 03-06, 3 04-06, Doing 05-05, Waiting 05-05, Doing 05, <nil> 06"
	if got := spans(); got != want {
		t.Errorf("Rig's spans are\n%s\nnot\n%s", got, want)
	}
	if err := y.Write(y.ctx, y.readers[0], func(w *Work) error { return w.Replay("chore", y.ids["Rig"]) }); err != nil || spans() != want {
		t.Errorf("played again from the history they are\n%s (%v)", spans(), err)
	}
	past, err := y.History(y.ctx, y.readers[0], "chore", y.ids["Rig"])
	if err != nil || fmt.Sprint(past[len(past)-4].Added, past[len(past)-4].Gone) != "[3] [1]" {
		t.Errorf("the crew's second change: %+v, %v", past, err)
	}
	turns, err := y.Turns(y.ctx, y.readers[0], Query{Object: "chore"}, "weight", "cost")
	if said := fmt.Sprint(turns); err != nil || said != fmt.Sprintf("[{%d cost 500 600 2026-03-05T18:00:00Z 1} {%[1]d weight 12.5 13.5 2026-03-05T18:00:00Z 1}]", y.ids["Hull"]) {
		t.Errorf("the turns are %s, %v", said, err)
	}
}

func TestThePastNamesWhatItsReaderMaySee(t *testing.T) {
	y := newYard(t)
	rig := y.ids["Rig"]
	for _, set := range []map[string]any{{"boat": y.ids["Tern"]}, {"lead": 2}, {"beside": []int64{y.ids["Gull"], y.ids["Tern"]}}, {"under": y.ids["Hull"]}} {
		if err := y.Update(y.ctx, y.readers[0], "chore", rig, set, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := y.Delete(y.ctx, y.readers[0], "boat", y.ids["Tern"]); err != nil {
		t.Fatal(err)
	}
	for who, want := range []string{
		`lead: null to "Bo", beside: [] to ["Tern","Gull"], under: null to "Hull", boat: "Gull" to "Tern"`,
		`lead: null to "Bo", beside: [] to ["Tern",null], under: null to "Hull", boat: null to "Tern"`,
		`lead: null to "Bo", beside: [] to [null,null], under: null to "Hull", boat: null to null`,
	} {
		past, err := y.History(y.ctx, y.readers[who], "chore", rig)
		if err != nil {
			t.Fatal(err)
		}
		line, err := y.Timeline(y.ctx, y.readers[who], "chore", rig, []string{"change"}, "", 0)
		if err != nil {
			t.Fatal(err)
		}
		listed, drawn := map[string]string{}, map[string]string{}
		for _, p := range past {
			listed[p.Field] = fmt.Sprintf("%s: %s to %s", p.Field, asJSON(p.Was), asJSON(p.Is))
		}
		for _, one := range line.Past {
			drawn[Str(one["field"])] = fmt.Sprintf("%s: %s to %s", one["field"], asJSON(one["old_value.name"]), asJSON(one["new_value.name"]))
		}
		for _, said := range strings.Split(want, ", ") {
			if field, _, _ := strings.Cut(said, ":"); listed[field] != said || drawn[field] != said {
				t.Errorf("%s reads %q and %q; want %q", y.readers[who].Name, listed[field], drawn[field], said)
			}
		}
	}
	for _, c := range []struct {
		who     int
		person  int64
		refused bool
	}{{0, 3, false}, {1, 3, false}, {2, 3, false}, {2, 2, true}} {
		if err := y.Follow(y.ctx, y.readers[c.who], "chore", rig, c.person, true); TurnedDown(err) != c.refused {
			t.Errorf("%s has %d follow: %v", y.readers[c.who].Name, c.person, err)
		}
	}
	if err := y.Follow(y.ctx, y.readers[0], "boat", y.ids["Gull"], 3, true); !TurnedDown(err) {
		t.Errorf("someone follows what they can't see: %v", err)
	}
}

func TestWhatSomeoneKeepsNear(t *testing.T) {
	y := newYard(t)
	bo, rig, gull := y.readers[1], y.ids["Rig"], y.ids["Gull"]
	near := func(object, scope string) string {
		t.Helper()
		page, err := y.List(y.ctx, bo, Query{Object: object, Scope: scope, Fields: []string{"name"}})
		if err != nil {
			t.Fatal(err)
		}
		names := []string{}
		for _, r := range page.Records {
			names = append(names, Str(r["name"]))
		}
		return strings.Join(names, " ")
	}
	if err := y.Star(y.ctx, bo, "chore", rig, true); err != nil {
		t.Fatal(err)
	}
	if err := y.Star(y.ctx, bo, "boat", gull, true); !TurnedDown(err) {
		t.Errorf("a boat Bo can't see is starred: %v", err)
	}
	kept, err := y.StarredRecords(y.ctx, bo)
	if err != nil {
		t.Fatal(err)
	}
	if got := near("chore", "starred") + ", " + near("chore", "worked") + ", " + asJSON(kept); got != fmt.Sprintf(`Rig, Rig, [{"id":%d,"object":"chore","name":"Rig"}]`, rig) {
		t.Errorf("starred and written about: %s", got)
	}
	if err := y.Star(y.ctx, bo, "chore", rig, false); err != nil || near("chore", "starred") != "" {
		t.Errorf("a star taken off stays: %v", err)
	}
}

func TestTheOrderAndTheBoard(t *testing.T) {
	y := newYard(t)
	ada := y.readers[0]
	order := func(q Query) string {
		t.Helper()
		q.Object, q.Fields = "chore", []string{"name"}
		page, err := y.List(y.ctx, ada, q)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, r := range page.Records {
			names = append(names, Str(r["name"]))
		}
		return strings.Join(names, " ")
	}
	move := func(who int, names string, beside string) error {
		var ids []int64
		for _, name := range strings.Fields(names) {
			ids = append(ids, y.ids[name])
		}
		var b Beside
		if name, before := strings.CutPrefix(beside, "<"); before {
			b.Before = y.ids[name]
		} else {
			b.After = y.ids[beside]
		}
		return y.Rank(y.ctx, y.readers[who], "chore", ids, b)
	}
	for _, x := range []struct {
		who                 int
		move, beside, order string
	}{
		{0, "Mast", "Refit", "Refit Mast Hull Sand Rig"},
		{1, "Refit", "Rig", "Mast Hull Sand Rig Refit"},
		{0, "Sand Mast", "<Refit", "Hull Rig Mast Sand Refit"},
		{0, "Refit Hull", "<Hull", "Refit Hull Rig Mast Sand"},
		{2, "Sand", "Refit", "refused"},
		{0, "Sand", "Tern", "refused"},
	} {
		if err := move(x.who, x.move, x.beside); (err != nil) != (x.order == "refused") {
			t.Fatal(x, err)
		} else if got := order(Query{}); err == nil && got != x.order {
			t.Fatalf("%s beside %s: %s; want %s", x.move, x.beside, got, x.order)
		}
	}
	for i := range 90 {
		if err := move(0, []string{"Rig", "Mast"}[i%2], "Refit"); err != nil {
			t.Fatal(err)
		}
	}
	defer func(n int) { evenAtOnce = n }(evenAtOnce)
	evenAtOnce = 2
	longest := func() (n int) {
		y.db.QueryRow(`SELECT max(length(place)) FROM chore`).Scan(&n)
		return n
	}
	grown := longest()
	for more, moved := true, false; more; {
		var err error
		if more, err = y.Work(y.ctx); err != nil {
			t.Fatal(err)
		}
		if !moved {
			if moved, err = true, move(0, "Hull", "Mast"); err != nil {
				t.Fatal(err)
			}
		}
	}
	if got := order(Query{}); got != "Refit Mast Hull Rig Sand" || grown <= longRank || longest() > 8 {
		t.Errorf("evened out: %s, from %d letters to %d", got, grown, longest())
	}
	columns := []Column{{Name: "Under way", Values: []any{"Doing", nil}}, {Name: "Done", Values: []any{"Ashore"}}, {Name: "New"}}
	board, err := y.Columns(y.ctx, ada, Query{Object: "chore", Fields: []string{"name"}}, []string{"cost"}, "state", columns, 1)
	if err != nil {
		t.Fatal(err)
	}
	said := ""
	for _, g := range append(board.Groups, board.Rest...) {
		said += fmt.Sprint(g.Label, " ", g.Count, " ", g.Sums["cost"])
		if len(g.Records) > 0 {
			said += fmt.Sprint(" ", g.Records[0]["name"])
		}
		said += "; "
	}
	next := order(Query{Filters: []Filter{columns[0].of("state")}, After: board.Groups[0].Next, Limit: 1})
	if said != "Under way 2 1400 Refit; Done 2 500 Mast; New 0 <nil>; Waiting 1 100; " || next != "Hull" {
		t.Errorf("the board is %sthen %s", said, next)
	}
}

func TestAnAppAsksForMoreLater(t *testing.T) {
	open, ctx, ada := newApp(t), context.Background(), &Viewer{ID: 1, Admin: true}
	app := func(o define.Object) define.App {
		o.Name, o.Label = "chore", "Chore"
		o.Fields = append([]define.Field{define.Text("name", "Chore"), define.Pick("state", "State", "Open", "Shut").Tracked(), define.LongText("notes", "Notes").Searched(),
			define.Lookup("boat", "Boat", "boat"), define.Lookups("beside", "Beside", "boat")}, o.Fields...)
		return define.App{Objects: []define.Object{{Name: "boat", Label: "Boat"}, o}}
	}
	e := open(app(define.Object{}))
	made := func(object string, values map[string]any) int64 {
		id, err := e.Create(ctx, ada, object, values)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	boat := made("boat", map[string]any{"name": "Tern"})
	one := made("chore", map[string]any{"name": "One", "state": "Open", "notes": "mending sails", "boat": boat, "beside": boat})
	two := made("chore", map[string]any{"name": "Two", "state": "Open"})
	if err := e.Update(ctx, ada, "chore", one, map[string]any{"state": "Shut"}, nil); err != nil {
		t.Fatal(err)
	}
	e = open(app(define.Object{Words: true, Spans: "state", Fields: []define.Field{define.Rank("place", "Place")}}))
	work := func() {
		for more, err := true, error(nil); more; {
			if more, err = e.Work(ctx); err != nil {
				t.Fatal(err)
			}
		}
	}
	work()
	if err := e.Rank(ctx, ada, "chore", []int64{two}, Beside{Before: one}); err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		f    Filter
		want string
	}{{Filter{"state", "was", "Open"}, "[Two One]"}, {Filter{"notes", "matches", "mend"}, "[One]"}} {
		page, err := e.List(ctx, ada, Query{Object: "chore", Fields: []string{"name"}, Filters: []Filter{x.f}})
		if err != nil {
			t.Fatal(err)
		}
		var names []any
		for _, r := range page.Records {
			names = append(names, r["name"])
		}
		if fmt.Sprint(names) != x.want {
			t.Errorf("%v finds %v; want %s", x.f, names, x.want)
		}
	}
	if err := e.Delete(ctx, ada, "boat", boat); err != nil {
		t.Fatal(err)
	}
	e.Now = func() time.Time { return time.Now().AddDate(0, 0, 40) }
	for range 20 {
		if _, err := e.Work(ctx); err != nil {
			t.Fatal(err)
		}
	}
	row, err := e.Get(ctx, ada, "chore", one, []string{"boat", "beside"})
	if err != nil || row["boat"] != nil || row["beside"] != nil {
		t.Errorf("once its boat is gone for good, a chore still has %v, %v", row, err)
	}
	if _, err := Open(ctx, e.db, "harbor", time.Now, func(e *Engine) { e.Define(define.App{Objects: []define.Object{{Name: "job", Label: "Job"}}}) }); err == nil {
		t.Error("an object took the name of a table every app shares")
	}
}
