package engine

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/base/rich"
)

type Gadget struct {
	Kind         string
	Title, About i18n.Msg
	Inputs       []Question
	Run          func(context.Context, *Asking) (any, error)
}

func (e *Engine) Gadgets(kinds ...Gadget) {
	for _, g := range kinds {
		if _, again := e.gadgets[g.Kind]; !again {
			e.gadgetNames = append(e.gadgetNames, g.Kind)
		}
		e.gadgets[g.Kind] = g
	}
}

func (e *Engine) GadgetKinds() []Gadget {
	out := make([]Gadget, len(e.gadgetNames))
	for i, name := range e.gadgetNames {
		out[i] = e.gadgets[name]
	}
	return out
}

func (e *Engine) Gadget(kind string) (Gadget, error) {
	g, ok := e.gadgets[kind]
	if !ok {
		return g, Refusing(400, i18n.T("gadget.none", "There’s no gadget called {name} here.", "name", kind))
	}
	return g, nil
}

func (e *Engine) RunGadget(ctx context.Context, v *Viewer, kind string, settings map[string]any, lang string) (any, error) {
	g, err := e.Gadget(kind)
	if err != nil {
		return nil, err
	}
	a := &Asking{E: e, V: v, Lang: lang}
	if a.Inputs, err = e.Told(ctx, v, g.Inputs, settings); err != nil {
		return nil, err
	}
	if g.Run == nil {
		return map[string]any{}, nil
	}
	return g.Run(ctx, a)
}

type Shortlist struct {
	Object  string           `json:"object"`
	View    int64            `json:"view,omitempty"`
	Name    string           `json:"name,omitempty"`
	Scope   string           `json:"scope"`
	Columns []string         `json:"columns"`
	Records []map[string]any `json:"records"`
	Count   int64            `json:"count"`
}

func (e *Engine) showing() {
	object := Question{Name: "object", Label: i18n.T("gadget.of", "Of"), Type: "object"}
	rows := Question{Name: "rows", Label: i18n.T("gadget.rows", "Rows"), Type: "number", Default: int64(8)}
	e.Gadgets(
		Gadget{Kind: "report", Title: i18n.T("gadget.report", "Report"), About: i18n.T("gadget.report_about", "A saved report, drawn")},
		Gadget{Kind: "list", Title: i18n.T("gadget.list", "List"), About: i18n.T("gadget.list_about", "The first rows of a saved view"),
			Inputs: []Question{{Name: "view", Label: i18n.T("gadget.view", "View"), Type: "view", Required: true}, rows},
			Run: func(ctx context.Context, a *Asking) (any, error) {
				o, view := e.viewOf(a.V, Num(a.Inputs["view"]))
				if view == nil {
					return nil, Refusing(404, e.things["view"].None)
				}
				return e.listed(ctx, a, Shortlist{Object: o.Name, View: view.ID, Name: o.Plural + " · " + view.Name, Scope: view.Scope, Columns: view.Columns}, view.Filters, view.Sort)
			}},
		Gadget{Kind: "mine", Title: i18n.T("gadget.mine", "My records"), About: i18n.T("gadget.mine_about", "What is yours and still open"), Inputs: []Question{object, rows},
			Run: func(ctx context.Context, a *Asking) (any, error) { return e.listedOf(ctx, a, "mine") }},
		Gadget{Kind: "watched", Title: i18n.T("gadget.watched", "Watched"), About: i18n.T("gadget.watched_about", "What you follow"), Inputs: []Question{object, rows},
			Run: func(ctx context.Context, a *Asking) (any, error) { return e.listedOf(ctx, a, "watched") }},
		Gadget{Kind: "stream", Title: i18n.T("gadget.stream", "Activity"), About: i18n.T("gadget.stream_about", "What everyone changed and said, latest first"),
			Inputs: []Question{{Name: "view", Label: i18n.T("gadget.view", "View"), Type: "view"}, {Name: "by", Label: i18n.T("gadget.by", "Who"), Type: "lookup", Lookup: "user"}},
			Run:    func(ctx context.Context, a *Asking) (any, error) { return e.stream(ctx, a) }},
		Gadget{Kind: "starred", Title: i18n.T("gadget.starred", "Starred views"), About: i18n.T("gadget.starred_about", "Your starred views, with how many are in each"),
			Run: func(ctx context.Context, a *Asking) (any, error) { return e.starredViews(ctx, a.V) }},
		Gadget{Kind: "note", Title: i18n.T("gadget.note", "Note"), About: i18n.T("gadget.note_about", "Words, links and lists, in Markdown"),
			Inputs: []Question{{Name: "text", Label: i18n.T("gadget.text", "Text"), Type: "long_text", Required: true}},
			Run: func(ctx context.Context, a *Asking) (any, error) {
				return map[string]string{"html": rich.FromMarkdown(Str(a.Inputs["text"])).HTML(rich.View{
					Person: func(id int64) string { return "" }, Day: func(day string) string { return day },
					File: func(int64) (string, bool) { return "", false }, Key: func(string) string { return "" }})}, nil
			}})
}

func (e *Engine) viewOf(v *Viewer, id int64) (*Object, *View) {
	for _, o := range e.For(v).Objects {
		if at := slices.IndexFunc(o.Views, func(x *View) bool { return x.ID == id }); at >= 0 {
			return o, o.Views[at]
		}
	}
	return nil, nil
}

func (e *Engine) listedOf(ctx context.Context, a *Asking, scope string) (any, error) {
	c := e.For(a.V)
	at := slices.IndexFunc(c.Objects, func(o *Object) bool { return o.Name == a.Inputs["object"] })
	if at < 0 {
		return nil, RefusingOn("object", i18n.T("gadget.object", "There’s nothing here it could list."))
	}
	o := c.Objects[at]
	var filters []Filter
	if o.byName["is_closed"] != nil {
		filters = []Filter{{"is_closed", "=", false}}
	}
	return e.listed(ctx, a, Shortlist{Object: o.Name, Name: o.Plural, Scope: scope, Columns: o.Views[0].Columns}, filters, nil)
}

func (e *Engine) listed(ctx context.Context, a *Asking, l Shortlist, filters []Filter, sort []string) (any, error) {
	q := Query{Object: l.Object, Scope: l.Scope, Fields: l.Columns, Filters: filters, Sort: sort, Limit: int(min(max(WholeNum(a.Inputs["rows"]), 1), 50))}
	page, err := e.List(ctx, a.V, q)
	if err != nil {
		return nil, err
	}
	total, err := e.Totals(ctx, a.V, q, nil, "")
	if err != nil {
		return nil, err
	}
	l.Records, l.Count = page.Records, total.Count
	return l, nil
}

type Starred struct {
	ID     int64  `json:"id"`
	Object string `json:"object"`
	Name   string `json:"name"`
	Count  int64  `json:"count"`
}

func (e *Engine) starredViews(ctx context.Context, v *Viewer) ([]Starred, error) {
	ids, err := e.Starred(ctx, v, "view")
	out := []Starred{}
	for _, id := range ids {
		o, view := e.viewOf(v, id)
		if view == nil || len(out) == 20 {
			continue
		}
		total, err := e.Totals(ctx, v, Query{Object: o.Name, Scope: view.Scope, Filters: view.Filters}, nil, "")
		if err != nil {
			return nil, err
		}
		out = append(out, Starred{id, o.Name, view.Name, total.Count})
	}
	return out, err
}

func (e *Engine) offerings(v *Viewer, i Question) (out []Value) {
	if i.Type != "object" && i.Type != "view" {
		return nil
	}
	c := e.For(v)
	for _, o := range c.Objects {
		if o.Kind != "record" || len(o.Views) == 0 {
			continue
		}
		if i.Type == "object" {
			out = append(out, Value{Value: o.Name, Label: o.Plural, Active: true})
			continue
		}
		for _, view := range o.Views {
			out = append(out, Value{Value: strconv.FormatInt(view.ID, 10), Label: o.Plural + ": " + view.Name, Active: true})
		}
	}
	if i.Type == "object" {
		slices.SortStableFunc(out, func(a, b Value) int { return cmp.Compare(e.tabOf(c, a.Value), e.tabOf(c, b.Value)) })
	}
	return out
}

func (e *Engine) tabOf(c *Catalog, object string) int {
	if at := slices.IndexFunc(c.Tabs, func(t Tab) bool { return t.Object == object }); at >= 0 {
		return at
	}
	return len(c.Tabs)
}

func (e *Engine) portableSaved(ctx context.Context, c *Catalog, table string, row map[string]any) (err error) {
	switch table {
	case "share", "star":
		row["thing"] = map[string]any{"row": row["thing"], "table": e.things[Str(row["kind"])].Table}
		if to := map[any]string{"user": "_user", "team": "_group"}[row["audience"]]; to != "" {
			id, _ := strconv.ParseInt(Str(row["whom"]), 10, 64)
			row["whom"], err = e.portable(ctx, c, to, id)
		}
	case "report":
		row["definition"], err = e.eachInput(Str(row["definition"]), e.portableInput(ctx, c))
	case "dashboard_tile":
		row["settings"], err = e.gadgetInputs(Str(row["kind"]), Str(row["settings"]), e.portableInput(ctx, c))
	}
	return err
}

func (e *Engine) portableInput(ctx context.Context, c *Catalog) func(Question, any) (any, error) {
	return func(i Question, raw any) (any, error) {
		id, err := strconv.ParseInt(fmt.Sprint(raw), 10, 64)
		switch {
		case err != nil:
			return raw, nil
		case i.Type == "view":
			return map[string]any{"row": id, "table": "_list_view"}, nil
		}
		return e.portable(ctx, c, cmp.Or(map[string]string{"user": "_user", "team": "_group"}[i.Lookup], "record"), id)
	}
}

func (l *loader) restoreSaved(ctx context.Context, table string, row map[string]any) string {
	restore := func(_ Question, raw any) (any, error) {
		ref, ok := raw.(map[string]any)
		if !ok {
			return raw, nil
		}
		if ref["table"] != nil {
			id, found := l.mapped(ctx, Str(ref["table"]), WholeNum(ref["row"]))
			return map[bool]any{true: id}[found], nil
		}
		id, _, _ := l.resolve(ctx, l.c, ref)
		return id, nil
	}
	var out string
	if table == "report" {
		out, _ = l.e.eachInput(Str(row["definition"]), restore)
	} else {
		out, _ = l.e.gadgetInputs(Str(row["kind"]), Str(row["settings"]), restore)
	}
	return out
}

func (e *Engine) eachInput(definition string, do func(Question, any) (any, error)) (string, error) {
	var def map[string]any
	if err := unpacked(definition, &def); err != nil || def["kind"] == nil {
		return definition, err
	}
	err := swapped(e.reports[Str(def["kind"])].Inputs, def["inputs"], do)
	return encoded(def), err
}

func (e *Engine) gadgetInputs(kind, settings string, do func(Question, any) (any, error)) (string, error) {
	var told map[string]any
	if err := unpacked(settings, &told); err != nil {
		return settings, err
	}
	if def, ok := told["definition"].(map[string]any); ok {
		err := swapped(e.reports[Str(def["kind"])].Inputs, def["inputs"], do)
		return encoded(told), err
	}
	err := swapped(e.gadgets[kind].Inputs, told, do)
	return encoded(told), err
}

func swapped(inputs []Question, values any, do func(Question, any) (any, error)) error {
	told, _ := values.(map[string]any)
	for _, i := range inputs {
		if told[i.Name] == nil || i.Type != "lookup" && i.Type != "view" {
			continue
		}
		to, err := do(i, told[i.Name])
		if err != nil {
			return err
		}
		told[i.Name] = to
	}
	return nil
}

func unpacked(raw string, into any) error {
	d := json.NewDecoder(strings.NewReader(raw))
	d.UseNumber()
	return d.Decode(into)
}

func encoded(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}
