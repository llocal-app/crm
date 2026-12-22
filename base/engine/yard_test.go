package engine

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

type yard struct {
	*Engine
	ctx     context.Context
	readers [3]*Viewer
	ids     map[string]int64
	day     string
}

func newYard(t *testing.T) *yard {
	t.Helper()
	y := &yard{Engine: newApp(t, func(e *Engine) {
		e.Trait("job__c", Trait{History: true, Spans: []string{"state__c", "lead__c", "crew__c", "cost__c"}, Near: []string{"boat__c"}, Words: true})
	}), ctx: context.Background(), ids: map[string]int64{}, day: "2026-03-01"}
	y.Now = func() time.Time {
		at, _ := time.Parse(time.DateTime, y.day+" 18:00:00")
		return at
	}
	y.readers = [3]*Viewer{{ID: 1, Name: "Ada", Admin: true}, {ID: 2, Name: "Bo", Roles: []string{"sales"}, Teams: []int64{1}}, {ID: 3, Name: "Cal", Roles: []string{"viewer"}}}
	ada := y.readers[0]
	if _, err := y.db.Exec(`INSERT INTO _group (id, llocal_id, name) VALUES (1, 'yard', 'Yard'), (2, 'office', 'Office'); INSERT INTO _user_group VALUES (1, 2), (2, 1)`); err != nil {
		t.Fatal(err)
	}
	ok := func(err error) {
		if t.Helper(); err != nil {
			t.Fatal(err)
		}
	}
	for _, o := range []ObjectSpec{{Label: "Boat", DefaultAccess: "private"}, {Label: "Job"}} {
		_, err := y.MakeObject(y.ctx, ada, o)
		ok(err)
	}
	for _, f := range []FieldSpec{{Label: "Boat", Type: "lookup", Lookup: "boat__c"}, {Label: "Under", Type: "lookup", Lookup: "job__c"}, {Label: "Lead", Type: "lookup", Lookup: "user"},
		{Label: "State", Type: "picklist", Values: []Value{{Value: "Waiting"}, {Value: "Doing"}, {Value: "Ashore"}}}, {Label: "Cost", Type: "currency"},
		{Label: "Crew", Type: "multi_lookup", Lookup: "user"}, {Label: "Beside", Type: "multi_lookup", Lookup: "boat__c"}, {Label: "Gangs", Type: "multi_lookup", Lookup: "team"}, {Label: "Time", Type: "duration"}, {Label: "Weight", Type: "decimal"}, {Label: "Place", Type: "rank"}, {Label: "Notes", Type: "long_text", Searchable: true}, {Label: "Remark", Type: "text", Searchable: true},
		{Label: "Work", Type: "picklist", Values: []Value{{Value: "Hull"}, {Value: "Paint", Parent: "Hull"}, {Value: "Other", Parent: "Hull"}, {Value: "Rig"}, {Value: "Other", Parent: "Rig"}}}} {
		f.Object = "job__c"
		_, err := y.MakeField(y.ctx, ada, f)
		ok(err)
	}
	for _, hidden := range []string{"cost__c", "remark__c"} {
		ok(y.SetFieldAccess(y.ctx, ada, "job__c", hidden, map[string]string{"viewer": "hidden"}))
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
	make("boat__c", "Tern", map[string]any{"owner_id": 2})
	make("boat__c", "Gull", map[string]any{})
	make("job__c", "Refit", map[string]any{"boat__c": "#Tern", "state__c": "Doing", "lead__c": 1, "cost__c": 900, "crew__c": []any{1, 2}, "beside__c": "#Tern;#Gull", "time__c": "1d 4h", "work__c": "Hull", "notes__c": "Painting the topsides, then management signs", "remark__c": "late payer"})
	make("job__c", "Hull", map[string]any{"boat__c": "#Tern", "state__c": "Doing", "lead__c": 2, "under__c": "#Refit", "cost__c": 500, "crew__c": 2, "work__c": "Hull/Other", "weight__c": 12.5})
	make("job__c", "Sand", map[string]any{"state__c": "Ashore", "lead__c": 2, "under__c": "#Hull", "cost__c": 500, "crew__c": []any{3}, "beside__c": "#Gull", "time__c": 1800, "work__c": "Hull/Paint", "notes__c": "Topsides: two coats of paint"})
	make("job__c", "Rig", map[string]any{"boat__c": "#Gull", "state__c": "Waiting", "cost__c": 100, "work__c": "Rig/Other", "weight__c": "0.1"})
	make("job__c", "Mast", map[string]any{"boat__c": "#Gull", "state__c": "Ashore", "lead__c": 1, "under__c": "#Rig"})
	_, err := y.WriteNote(y.ctx, y.readers[1], Note{Records: []int64{y.ids["Rig"]}, Body: "Shrouds need painting"})
	ok(err)
	return y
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
	q := Query{Object: "job__c", Fields: []string{"name"}, Filters: y.filters(t, filters), Sort: strings.Split(cmp.Or(sort, "name"), ",")}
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
		if said := strings.Join(got, " "); said != want && (want != "no field" || !strings.Contains(said, "have no field called")) {
			t.Errorf("%s by %q for %s: %s; want %s", filters, sort, y.readers[i].Name, said, want)
		}
	}
}

func TestWhatAFilterFinds(t *testing.T) {
	y := newYard(t)
	for _, x := range []struct{ filters, sort, ada, bo, cal string }{
		{`[{"field": "state__c", "op": "=", "value": "Doing"}, {"field": "lead__c", "op": "=", "value": "me"}]`, "", "Refit", "Hull", ""},
		{`[{"op": "or", "value": [{"field": "state__c", "op": "=", "value": "Waiting"}, {"op": "and", "value": [{"field": "state__c", "op": "=", "value": "Ashore"}, {"field": "under__c.name", "op": "=", "value": "Hull"}]}]}]`, "", "Rig Sand", "Rig Sand", "Rig Sand"},
		{`[{"op": "not", "value": [{"field": "lead__c", "op": "=", "value": 2}]}]`, "", "Mast Refit Rig", "Mast Refit Rig", "Mast Refit Rig"},
		{`[{"field": "boat__c.name", "op": "=", "value": "Gull"}]`, "", "Mast Rig", "", ""},
		{`[{"op": "not", "value": [{"field": "boat__c.name", "op": "=", "value": "Gull"}]}, {"field": "boat__c", "op": "not_blank"}]`, "", "Hull Refit", "Hull Mast Refit Rig", "Hull Mast Refit Rig"},
		{`[{"field": "cost__c", "op": ">", "value": 200}]`, "", "Hull Refit Sand", "Hull Refit Sand", "no field"},
		{`[{"op": "or", "value": [{"field": "state__c", "op": "=", "value": "Waiting"}, {"field": "cost__c", "op": ">", "value": 200}]}]`, "", "Hull Refit Rig Sand", "Hull Refit Rig Sand", "no field"},
		{`[{"field": "job__c:under__c", "op": "some", "value": [{"field": "state__c", "op": "=", "value": "Ashore"}]}]`, "", "Hull Rig", "Hull Rig", "Hull Rig"},
		{`[{"field": "job__c:under__c*", "op": "some", "value": [{"field": "state__c", "op": "=", "value": "Ashore"}]}]`, "", "Hull Refit Rig", "Hull Refit Rig", "Hull Refit Rig"},
		{`[{"field": "job__c:under__c*", "op": "all", "value": [{"field": "state__c", "op": "=", "value": "Ashore"}]}, {"field": "job__c:under__c", "op": "count > 0", "value": []}]`, "", "Hull Rig", "Hull Rig", "Hull Rig"},
		{`[{"field": "job__c:under__c*", "op": "count >= 2", "value": []}]`, "", "Refit", "Refit", "Refit"},
		{`[{"field": "job__c:under__c", "op": "count = 0", "value": []}]`, "", "Mast Sand", "Mast Sand", "Mast Sand"},
		{`[{"field": "boat__c.job__c:boat__c", "op": "none", "value": [{"field": "state__c", "op": "=", "value": "Waiting"}]}]`, "", "Hull Refit", "Hull Refit", ""},
		{`[{"field": "job__c:under__c", "op": "some", "value": [{"field": "cost__c", "op": ">", "value": 200}]}]`, "", "Hull Refit", "Hull Refit", "no field"},
		{`[{"field": "under__c", "op": "under", "value": #Refit}]`, "", "Hull Sand", "Hull Sand", "Hull Sand"},
		{`[{"field": "lead__c", "op": "member_of", "value": 1}]`, "", "Hull Sand", "Hull Sand", "Hull Sand"},
		{`[{"field": "lead__c", "op": "member_of", "value": "mine"}]`, "", "", "Hull Sand", ""},
		{`[{"field": "crew__c", "op": "includes", "value": "me"}]`, "", "Refit", "Hull Refit", "Sand"},
		{`[{"field": "crew__c", "op": "in", "value": [1, 3]}]`, "", "Refit Sand", "Refit Sand", "Refit Sand"},
		{`[{"field": "crew__c", "op": "member_of", "value": 1}]`, "", "Hull Refit", "Hull Refit", "Hull Refit"},
		{`[{"field": "beside__c", "op": "some", "value": [{"field": "name", "op": "=", "value": "Gull"}]}]`, "", "Refit Sand", "", ""},
		{`[{"field": "beside__c", "op": "count >= 2", "value": []}]`, "", "Refit", "", ""},
		{`[{"field": "beside__c", "op": "count < 2", "value": []}, {"field": "beside__c", "op": "not_blank"}]`, "", "Sand", "Refit Sand", "Refit Sand"},
		{`[{"field": "under__c.crew__c", "op": "some", "value": [{"field": "name", "op": "=", "value": "Ada"}]}]`, "", "Hull", "Hull", "Hull"},
		{`[{"field": "work__c", "op": "under", "value": "Hull"}, {"field": "time__c", "op": "<=", "value": "30m"}]`, "", "Sand", "Sand", "Sand"},
		{`[{"field": "weight__c", "op": "=", "value": "0.10"}]`, "", "Rig", "Rig", "Rig"},
		{`[{"op": "matches", "value": "paint"}]`, "", "Refit Rig Sand", "Refit Rig Sand", "Refit Rig Sand"},
		{`[{"field": "notes__c", "op": "matches", "value": "paints topside"}]`, "", "Refit Sand", "Refit Sand", "Refit Sand"},
		{`[{"field": "notes__c", "op": "matches", "value": "\"painting the topsides\""}]`, "", "Refit", "Refit", "Refit"},
		{`[{"field": "notes__c", "op": "matches", "value": "manageme* sign"}]`, "", "Refit", "Refit", "Refit"},
		{`[{"field": "talk", "op": "matches", "value": "shroud"}]`, "", "Rig", "Rig", "Rig"},
		{`[{"op": "matches", "value": "payer"}]`, "", "Refit", "Refit", ""},
		{`[{"op": "matches", "value": "coat payer"}]`, "", "", "", ""},
		{`[{"field": "remark__c", "op": "matches", "value": "payer"}]`, "", "Refit", "Refit", "no field"},
		{`[{"field": "state__c.position", "op": ">=", "value": 1}]`, "-state__c.position,lead__c.name,-name", "Mast Sand Refit Hull", "Mast Sand Refit Hull", "Mast Sand Refit Hull"},
		{`[]`, "boat__c.name,-cost__c", "Sand Rig Mast Refit Hull", "Sand Rig Mast Refit Hull", "no field"},
	} {
		y.finds(t, x.filters, x.sort, x.ada, x.bo, x.cal)
	}
	const kept = `[{"op":"or","value":[{"field":"cost__c","op":"=","value":200},{"field":"job__c:under__c*","op":"some","value":[{"field":"under__c.state__c","op":"in","value":["Doing"]}]}]}]`
	if _, err := y.SaveView(y.ctx, y.readers[0], "job__c", View{Name: "Dear", Filters: y.filters(t, kept)}); err != nil {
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

func TestEachKindOfField(t *testing.T) {
	y := newYard(t)
	ada, rig := y.readers[0], y.ids["Rig"]
	for _, x := range []struct{ field, set, shown, said, refused string }{
		{"crew__c", `[2, 1, 2]`, `[1,2] ["Ada","Bo"]`, "Ada, Bo", `[9]`},
		{"beside__c", `"#Gull;#Tern"`, `[#Tern,#Gull] ["Tern","Gull"]`, "Tern, Gull", `"Gull"`},
		{"gangs__c", `[2]`, `[2] ["Office"]`, "Office", `[3]`},
		{"time__c", `"2h 30m"`, `9000`, "2h 30m", `"soon"`},
		{"weight__c", `"1234.000001"`, `1234.000001`, "1,234.000001", `0.0000001`},
		{"work__c", `"Hull/Paint"`, `"Hull/Paint"`, "Hull / Paint", `"Paint/Hull"`},
	} {
		set := func(raw string) error {
			var v any
			json.Unmarshal([]byte(y.named(raw)), &v)
			return y.Update(y.ctx, ada, "job__c", rig, map[string]any{x.field: v}, nil)
		}
		if err := set(x.set); err != nil {
			t.Fatal(x.field, err)
		}
		row, err := y.Get(y.ctx, ada, "job__c", rig, []string{x.field})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(row[x.field])
		got := string(raw)
		if names, ok := row[x.field+".name"].(json.RawMessage); ok {
			got += " " + string(names)
		}
		var stored any
		y.db.QueryRow(fmt.Sprintf(`SELECT %s FROM job__c WHERE id = ?`, x.field), rig).Scan(&stored)
		said := y.Catalog().Said(y.ctx, y.db, y.Catalog().ByName["job__c"].Field(x.field), stored)
		if got != y.named(x.shown) || said != x.said || set(x.refused) == nil {
			t.Errorf("%s: shown %s, said %q; want %s, %q, and %s refused", x.field, got, said, y.named(x.shown), x.said, x.refused)
		}
	}
	for _, x := range []struct{ access, names string }{{"", `["Tern",null]`}, {"hidden", `[null,null]`}} {
		if err := y.SetFieldAccess(y.ctx, ada, "boat__c", "name", map[string]string{"sales": x.access}); err != nil {
			t.Fatal(err)
		}
		row, err := y.Get(y.ctx, y.readers[1], "job__c", y.ids["Refit"], []string{"beside__c"})
		if err != nil || fmt.Sprintf("%s", row["beside__c.name"]) != x.names {
			t.Errorf("the boats' names for Bo, their name %q: %s, %v", x.access, row["beside__c.name"], err)
		}
	}
	var out bytes.Buffer
	if err := y.Export(y.ctx, ada, &out, false); err != nil {
		t.Fatal(err)
	}
	theirs := newApp(t)
	theirs.db.Exec(`INSERT INTO _group (id, llocal_id, name) VALUES (7, 'office', 'Office')`)
	run, err := theirs.StartImport(y.ctx, ada, "yard.zip", int64(out.Len()))
	drain := func() {
		for more := true; more && err == nil; {
			more, err = theirs.Work(y.ctx)
		}
		if err != nil {
			t.Helper()
			t.Fatal(err)
		}
	}
	if err == nil {
		_, err = theirs.AddImportPiece(y.ctx, ada, run.ID, 0, &out)
	}
	drain()
	plan, err := theirs.ImportMapping(y.ctx, ada, run.ID)
	if err == nil {
		plan, err = theirs.SaveImportMapping(y.ctx, ada, run.ID, plan.Mapping)
	}
	if err == nil {
		_, err = theirs.LoadImport(y.ctx, ada, run.ID, false, false)
	}
	drain()
	fields := []string{"name", "crew__c.name", "gangs__c.name", "time__c", "weight__c", "work__c"}
	records := func(e *Engine) string {
		page, err := e.List(y.ctx, ada, Query{Object: "job__c", Fields: fields, Sort: []string{"name"}, Filters: y.filters(t, `[{"field": "beside__c", "op": "some", "value": [{"field": "name", "op": "=", "value": "Gull"}]}]`)})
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
	if values := theirs.Catalog().ByName["job__c"].Field("work__c").Values; values[1].Parent != "Hull" || values[1].Label != "Paint" {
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
		{"2026-03-02", 0, "Rig", map[string]any{"state__c": "Doing"}},
		{"2026-03-03", 1, "Rig", map[string]any{"state__c": "Ashore", "crew__c": "1;2"}},
		{"2026-03-04", 1, "Rig", map[string]any{"crew__c": "2;3"}},
		{"2026-03-05", 0, "Rig", map[string]any{"state__c": "Doing", "lead__c": 2}},
		{"2026-03-05", 0, "Rig", map[string]any{"state__c": "Waiting"}},
		{"2026-03-05", 0, "Rig", map[string]any{"state__c": "Doing"}},
		{"2026-03-05", 0, "Hull", map[string]any{"lead__c": 1, "weight__c": 13.5, "cost__c": 600}},
		{"2026-03-06", 0, "Rig", map[string]any{"crew__c": nil}},
	} {
		y.day = step.day
		if err := y.Update(y.ctx, y.readers[step.who], "job__c", y.ids[step.job], step.set, nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, x := range []struct{ filter, ada, bo, cal string }{
		{`{"field": "state__c", "op": "was", "value": "Ashore"}`, "Mast Rig Sand", "Mast Rig Sand", "Mast Rig Sand"},
		{`{"field": "state__c", "op": "was", "value": {"is": "Ashore", "before": "2026-03-03"}}`, "Mast Sand", "Mast Sand", "Mast Sand"},
		{`{"field": "state__c", "op": "was", "value": {"is": ["Ashore", "Waiting"], "by": "me"}}`, "Mast Rig Sand", "Rig", ""},
		{`{"field": "state__c", "op": "was_not", "value": ["Ashore", "Waiting"]}`, "Hull Refit", "Hull Refit", "Hull Refit"},
		{`{"field": "state__c", "op": "changed"}`, "Rig", "Rig", "Rig"},
		{`{"field": "state__c", "op": "changed", "value": {"from": "Waiting", "to": "Ashore"}}`, "", "", ""},
		{`{"field": "state__c", "op": "changed", "value": {"from": "Doing", "to": "Ashore", "on": "2026-03-03", "by": 2}}`, "Rig", "Rig", "Rig"},
		{`{"field": "state__c", "op": "changed", "value": {"from": "Ashore", "after": "2026-03-04", "before": "2026-03-05T19:00:00Z"}}`, "Rig", "Rig", "Rig"},
		{`{"field": "crew__c", "op": "was", "value": {"is": 1, "during": ["2026-03-03", "2026-03-04"]}}`, "Refit Rig", "Refit Rig", "Refit Rig"},
		{`{"field": "crew__c", "op": "changed", "value": {"to": 3, "by": "me"}}`, "", "Rig", ""},
		{`{"field": "crew__c", "op": "changed", "value": {"from": 1}}`, "Rig", "Rig", "Rig"},
		{`{"field": "lead__c", "op": "was", "value": null}`, "Rig", "Rig", "Rig"},
		{`{"field": "lead__c", "op": "was", "value": {"is": 2, "after": "2026-03-05"}}`, "Rig Sand", "Rig Sand", "Rig Sand"},
		{`{"field": "under__c.state__c", "op": "was", "value": "Waiting"}`, "Mast", "Mast", "Mast"},
		{`{"field": "weight__c", "op": "changed", "value": {"to": 13.5}}`, "Hull", "Hull", "Hull"},
		{`{"field": "cost__c", "op": "was", "value": 500}`, "Hull Sand", "Hull Sand", "no field"},
	} {
		y.finds(t, "["+x.filter+"]", "", x.ada, x.bo, x.cal)
	}
	spans := func() string {
		held, err := y.Spans(y.ctx, y.readers[2], Query{Object: "job__c", Filters: y.filters(t, `[{"field": "name", "op": "=", "value": "Rig"}]`)}, "state__c", "crew__c")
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
	if err := y.Write(y.ctx, y.readers[0], func(w *Work) error { return w.Replay("job__c", y.ids["Rig"]) }); err != nil || spans() != want {
		t.Errorf("played again from the history they are\n%s (%v)", spans(), err)
	}
	past, err := y.History(y.ctx, y.readers[0], "job__c", y.ids["Rig"])
	if err != nil || fmt.Sprint(past[len(past)-4].Added, past[len(past)-4].Gone) != "[3] [1]" {
		t.Errorf("the crew's second change: %+v, %v", past, err)
	}
	turns, err := y.Turns(y.ctx, y.readers[0], Query{Object: "job__c"}, "weight__c", "cost__c")
	if said := fmt.Sprint(turns); err != nil || said != fmt.Sprintf("[{%d cost__c 500 600 2026-03-05T18:00:00Z 1} {%[1]d weight__c 12.5 13.5 2026-03-05T18:00:00Z 1}]", y.ids["Hull"]) {
		t.Errorf("the turns are %s, %v", said, err)
	}
}

func TestTheOrderAndTheBoard(t *testing.T) {
	y := newYard(t)
	ada := y.readers[0]
	order := func(q Query) string {
		t.Helper()
		q.Object, q.Fields = "job__c", []string{"name"}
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
		return y.Rank(y.ctx, y.readers[who], "job__c", ids, b)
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
		y.db.QueryRow(`SELECT max(length(place__c)) FROM job__c`).Scan(&n)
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
	board, err := y.Columns(y.ctx, ada, Query{Object: "job__c", Fields: []string{"name"}}, []string{"cost__c"}, "state__c", columns, 1)
	if err != nil {
		t.Fatal(err)
	}
	said := ""
	for _, g := range append(board.Groups, board.Rest...) {
		said += fmt.Sprint(g.Label, " ", g.Count, " ", g.Sums["cost__c"])
		if len(g.Records) > 0 {
			said += fmt.Sprint(" ", g.Records[0]["name"])
		}
		said += "; "
	}
	next := order(Query{Filters: []Filter{columns[0].of("state__c")}, After: board.Groups[0].Next, Limit: 1})
	if said != "Under way 2 1400 Refit; Done 2 500 Mast; New 0 <nil>; Waiting 1 100; " || next != "Hull" {
		t.Errorf("the board is %sthen %s", said, next)
	}
}
