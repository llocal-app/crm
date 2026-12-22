package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

type yard struct {
	*Engine
	ctx     context.Context
	readers [3]*Viewer
	ids     map[string]int64
}

func newYard(t *testing.T) *yard {
	t.Helper()
	y := &yard{Engine: newApp(t), ctx: context.Background(), ids: map[string]int64{}}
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
		{Label: "State", Type: "picklist", Values: []Value{{Value: "Waiting"}, {Value: "Doing"}, {Value: "Ashore"}}}, {Label: "Cost", Type: "currency"}} {
		f.Object = "job__c"
		_, err := y.MakeField(y.ctx, ada, f)
		ok(err)
	}
	ok(y.SetFieldAccess(y.ctx, ada, "job__c", "cost__c", map[string]string{"viewer": "hidden"}))
	make := func(object, name string, values map[string]any) {
		t.Helper()
		values["name"] = name
		for field, v := range values {
			if id := y.ids[fmt.Sprint(v)]; id != 0 && field != "name" {
				values[field] = id
			}
		}
		id, err := y.Create(y.ctx, ada, object, values)
		ok(err)
		y.ids[name] = id
	}
	make("boat__c", "Tern", map[string]any{"owner_id": 2})
	make("boat__c", "Gull", map[string]any{})
	make("job__c", "Refit", map[string]any{"boat__c": "Tern", "state__c": "Doing", "lead__c": 1, "cost__c": 900})
	make("job__c", "Hull", map[string]any{"boat__c": "Tern", "state__c": "Doing", "lead__c": 2, "under__c": "Refit", "cost__c": 500})
	make("job__c", "Sand", map[string]any{"state__c": "Ashore", "lead__c": 2, "under__c": "Hull", "cost__c": 500})
	make("job__c", "Rig", map[string]any{"boat__c": "Gull", "state__c": "Waiting", "cost__c": 100})
	make("job__c", "Mast", map[string]any{"boat__c": "Gull", "state__c": "Ashore", "lead__c": 1, "under__c": "Rig"})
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
		{`[{"field": "state__c.position", "op": ">=", "value": 1}]`, "-state__c.position,lead__c.name,-name", "Mast Sand Refit Hull", "Mast Sand Refit Hull", "Mast Sand Refit Hull"},
		{`[]`, "boat__c.name,-cost__c", "Sand Rig Mast Refit Hull", "Sand Rig Mast Refit Hull", "no field"},
	} {
		q := Query{Object: "job__c", Fields: []string{"name"}, Filters: y.filters(t, x.filters)}
		if x.sort != "" {
			q.Sort = strings.Split(x.sort, ",")
		}
		for i, want := range []string{x.ada, x.bo, x.cal} {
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
				t.Errorf("%s by %q for %s: %s; want %s", x.filters, x.sort, y.readers[i].Name, said, want)
			}
		}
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
