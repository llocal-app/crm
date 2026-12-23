package engine

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

type ReportKind struct {
	Name         string
	Title, About i18n.Msg
	How          i18n.Msg
	Object       string
	Chart        string
	Inputs       []Question
	During       string
	Reads        string
	Run          func(context.Context, *Asking) error
	// Off is where the company has nothing for it to tell of.
	Off func() bool
}

type Question struct {
	Name     string
	Label    i18n.Msg
	Type     string
	Lookup   string
	Of       []string
	Choices  []Choice
	Required bool
	Default  any
	Blank    i18n.Msg
	// Several is one that may be told more than one of what is offered, in the order they were chosen.
	Several bool
}

type Choice struct {
	Value string
	Label i18n.Msg
}

type Asking struct {
	*Answer
	E        *Engine
	V        *Viewer
	Query    Query
	Inputs   map[string]any
	From, To time.Time
	Lang     string
	def      *Report
}

type Saying struct {
	Text string `json:"text"`
	Tone string `json:"tone,omitempty"`
}

func (e *Engine) Reports(kinds ...ReportKind) {
	for _, k := range kinds {
		if _, again := e.reports[k.Name]; !again {
			e.reportNames = append(e.reportNames, k.Name)
		}
		e.reports[k.Name] = k
	}
}

func (e *Engine) ReportKind(name string) (ReportKind, bool) {
	k, ok := e.reports[name]
	return k, ok
}

func (e *Engine) ReportKinds(v *Viewer) (out []ReportKind) {
	c := e.Catalog()
	for _, name := range e.reportNames {
		if off := e.reports[name].Off; off != nil && off() {
			continue
		}
		if o := c.ByName[e.reports[name].Object]; o != nil && o.RemovedAt == "" && e.readable(c, v, o) {
			out = append(out, e.reports[name])
		}
	}
	return out
}

func (i Question) saved() string {
	switch i.Type {
	case "view":
		return "view"
	case "saved":
		return i.Lookup
	}
	return ""
}

func (i Question) offered() bool { return i.saved() != "" || i.named() }

// named is one whose values are what the catalog has, by name or number.
func (i Question) named() bool { return i.Type == "object" || i.Type == "field" || i.Type == "stage" }

func (i Question) field(c *Catalog, lang string) *Field {
	f := &Field{Name: i.Name, Label: i.Label.In(lang), Type: i.Type, Lookup: i.Lookup, Required: i.Required, Blank: i.Blank.In(lang), Target: c.ByName[i.Lookup]}
	for _, one := range i.Choices {
		f.Values = append(f.Values, Value{Value: one.Value, Label: one.Label.In(lang), Default: one.Value == i.Default, Active: true})
	}
	return f
}

func (e *Engine) Asks(ctx context.Context, v *Viewer, inputs []Question, lang string) ([]*Field, error) {
	out := make([]*Field, len(inputs))
	for i, one := range inputs {
		out[i] = one.field(e.Catalog(), lang)
		if !one.offered() {
			continue
		}
		values, err := e.offerings(ctx, v, one)
		if err != nil {
			return nil, err
		}
		if out[i].Type, out[i].Values = "picklist", values; one.Several {
			out[i].Type = "multi_picklist"
		}
		for n := range values {
			values[n].Default = values[n].Value == one.Default
		}
	}
	return out, nil
}

func (e *Engine) Told(ctx context.Context, v *Viewer, inputs []Question, given map[string]any) (map[string]any, error) {
	c, out := e.Catalog(), map[string]any{}
	for name := range given {
		if !slices.ContainsFunc(inputs, func(i Question) bool { return i.Name == name }) {
			return nil, RefusingOn(name, i18n.T("asks.none", "It asks for nothing called {name}.", "name", name))
		}
	}
	for _, i := range inputs {
		raw, f := given[i.Name], i.field(c, "en")
		if raw == nil || raw == "" {
			raw = i.Default
		}
		var of []Value
		if i.named() {
			var err error
			if of, err = e.offerings(ctx, v, i); err != nil {
				return nil, err
			}
		}
		if raw == nil && i.Type == "object" && len(of) > 0 {
			raw = of[0].Value
		}
		if raw == nil && !i.Required {
			continue
		}
		if raw == nil {
			return nil, RefusingOn(i.Name, i18n.T("asks.needed", "Choose {what, lower} first.", "what", i.Label.String()))
		}
		if raw == "me" && i.Lookup == "user" {
			raw = v.Self()
		}
		if i.Several {
			// One that is gone since, or isn't this reader's to see, is left out.
			if held := severalOf(raw, of); len(held) > 0 {
				out[i.Name] = held
			}
			continue
		}
		switch f.Type {
		case "view", "saved":
			f.Type = "lookup"
		case "object", "field", "stage":
			f.Type, f.Values = "picklist", of
		case "query":
			f.Type = "long_text"
		}
		value, err := c.Value(f, raw, false)
		if err != nil {
			return nil, &Error{Status: 400, Fields: []FieldError{WrongAs(i.Name, err)}}
		}
		if id := Num(value); i.Type == "lookup" {
			row, err := e.Get(ctx, v, i.Lookup, id, []string{"name"})
			if err != nil {
				return nil, &Error{Status: 400, Fields: []FieldError{WrongAs(i.Name, err)}}
			}
			out[i.Name+".name"] = row["name"]
		} else if kind := i.saved(); kind != "" {
			if _, err := e.Thing(ctx, v, kind, id); err != nil {
				return nil, &Error{Status: 400, Fields: []FieldError{WrongAs(i.Name, err)}}
			}
			if out[i.Name+".name"], err = e.thingName(ctx, kind, id); err != nil {
				return nil, err
			}
		}
		out[i.Name] = value
	}
	return out, nil
}

func severalOf(raw any, of []Value) []string {
	given, _ := raw.([]any)
	out := []string{}
	for _, one := range given {
		if said := fmt.Sprint(one); !slices.Contains(out, said) && slices.ContainsFunc(of, func(v Value) bool { return v.Value == said }) {
			out = append(out, said)
		}
	}
	return out
}

func (e *Engine) compute(ctx context.Context, v *Viewer, def *Report) (_ *Answer, err error) {
	k, ok := e.reports[def.Kind]
	if !ok {
		return nil, Refusing(400, i18n.T("report.no_kind", "There’s no report called {name} here.", "name", def.Kind))
	}
	c := e.Catalog()
	def.Object = k.Object
	p, err := e.ready(ctx, c, v, &Report{Object: k.Object, Filters: def.Filters, Query: def.Query, Columns: def.Columns, Whose: def.Whose})
	if err != nil {
		return nil, err
	}
	o := p.root
	out := &Answer{Object: o.Name, Lists: o.Name, Noun: [2]string{strings.ToLower(o.Label), strings.ToLower(o.Plural)}, Kind: k.Name, Chart: k.Chart,
		Rows: []*Bucket{}, Levels: []Level{}, Values: []Figure{}, Hidden: p.hidden, Unseen: p.unseen}
	def.Columns = p.def.Columns
	for _, name := range strings.Fields(k.Reads) {
		if f := o.byName[name]; e.Access.Field(v, f) == "hidden" {
			out.Hidden = append(out.Hidden, f.Label)
		}
	}
	if len(out.Hidden) > 0 {
		return out, nil
	}
	a := &Asking{Answer: out, E: e, V: v, Lang: cmp.Or(def.Lang, c.Company.Language), def: def}
	if a.Inputs, err = e.Told(ctx, v, k.Inputs, def.Inputs); err != nil {
		return nil, err
	}
	out.Inputs = a.Inputs
	if during := cmp.Or(def.During, k.During); k.During != "" {
		if a.From, a.To, ok = c.days(during, e.Now()); !ok {
			return nil, Refusing(400, i18n.T("report.period", "{period} is not a period: use this_quarter, last_quarter, this_month, last_month, this_year, last_30_days or the like.", "period", during))
		}
		out.During = during
	}
	if a.Query, err = p.query(); err != nil {
		return nil, err
	}
	ctx, done := Bounded(ctx, &err)
	defer done()
	if err = k.Run(ctx, a); err != nil {
		return nil, err
	}
	if out.like == nil {
		out.Count = int64(len(out.behind()))
	}
	if out.Totals == nil {
		out.Totals = &Cell{Count: out.Count, Values: make([]any, len(out.Values))}
	}
	return out, nil
}

func (a *Asking) Say(m i18n.Msg) string { return m.In(a.Lang) }

func (a *Asking) Tell(m i18n.Msg, tone string) {
	a.Says = append(a.Says, Saying{Text: a.Say(m), Tone: tone})
}

func Behind(records []int64, values ...any) *Cell {
	return Point(int64(len(records)), func() []int64 { return records }, values...)
}

// Point is one whose records are looked for only once it is pressed. A report of such points says with Of which records it is of.
func Point(n int64, records func() []int64, values ...any) *Cell {
	all := make([]any, len(values))
	for i, v := range values {
		all[i] = whole(v)
	}
	return &Cell{Count: n, Values: all, records: records}
}

func (a *Answer) Of(records []int64) { a.of = records }

// Like answers with a report of the records themselves, narrowed as this one was asked.
func (a *Asking) Like(ctx context.Context, def Report) error {
	def.Object, def.Filters, def.Query, def.Whose = a.Object, slices.Concat(a.def.Filters, def.Filters), a.def.Query, a.def.Whose
	answer, err := a.E.Report(ctx, a.V, def)
	if err != nil {
		return err
	}
	answer.Kind, answer.Chart, answer.Inputs, answer.During, answer.Says, answer.like = a.Kind, a.Chart, a.Answer.Inputs, a.During, a.Says, &def
	*a.Answer = *answer
	return nil
}

func (a *Answer) Row(key Key, cell *Cell, across ...*Cell) *Bucket {
	key.Value = whole(key.Value)
	b := &Bucket{Key: key, Cell: *cell, Cells: across}
	a.Rows = append(a.Rows, b)
	return b
}

func (a *Answer) behind() []int64 {
	if a.of != nil {
		return a.of
	}
	all := map[int64]bool{}
	for _, b := range a.Rows {
		for _, cell := range append([]*Cell{&b.Cell}, b.Cells...) {
			for _, id := range cell.of() {
				all[id] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(all))
}

func (c *Cell) of() []int64 {
	if c == nil || c.records == nil {
		return nil
	}
	return c.records()
}

func (a *Answer) at(at []*At) []int64 {
	if len(at) == 0 || at[0] == nil {
		return a.behind()
	}
	for _, b := range a.Rows {
		if !Same(b.Value, at[0].Value) {
			continue
		}
		if len(at) < 3 || at[2] == nil {
			return b.of()
		}
		if i := slices.IndexFunc(a.Columns, func(k Key) bool { return Same(k.Value, at[2].Value) }); i >= 0 && i < len(b.Cells) {
			return b.Cells[i].of()
		}
	}
	return nil
}

func (e *Engine) computedRows(ctx context.Context, v *Viewer, def Report, at []*At, sort []string, after string, limit int) (*Page, error) {
	answer, err := e.compute(ctx, v, &def)
	if err != nil {
		return nil, err
	}
	if len(answer.Hidden) > 0 {
		return nil, hiddenFrom(answer.Hidden)
	}
	if answer.like != nil {
		answer.like.Columns = def.Columns
		return e.ReportRows(ctx, v, *answer.like, at, sort, after, limit)
	}
	return e.ReportRows(ctx, v, Report{Object: def.Object, Columns: def.Columns, only: append([]int64{0}, answer.at(at)...)}, nil, sort, after, limit)
}

func hiddenFrom(fields []string) error {
	return Refusing(403, i18n.T("report.hidden", "{fields} is hidden from you, and this report reads it.", "fields", strings.Join(fields, ", ")))
}

func (e *Engine) once(ctx context.Context, v *Viewer, def Report, a *Answer) error {
	ask := func(rows ...By) (*Answer, error) {
		less := def
		less.Rows, less.Across, less.Sort, less.Chart = rows, nil, "", ""
		return e.Report(ctx, v, less)
	}
	whole, err := ask()
	if err != nil {
		return err
	}
	a.Count, a.Totals, a.Apart = whole.Count, whole.Totals, nil
	if a.Across == nil && len(a.Levels) < 2 {
		return nil
	}
	rows, err := ask(def.Rows[:min(1, len(def.Rows))]...)
	if err != nil {
		return err
	}
	for _, to := range a.Rows {
		for _, from := range rows.Rows {
			if from.Value == to.Value {
				to.Count, to.Values, to.Of = from.Count, from.Values, from.Of
			}
		}
	}
	if a.Across == nil {
		return nil
	}
	down, err := ask(*def.Across)
	if err != nil {
		return err
	}
	for i, k := range a.Columns {
		for _, from := range down.Rows {
			if from.Value == k.Value {
				a.Down[i] = &from.Cell
			}
		}
	}
	return nil
}

func (l *loader) openToAll(ctx context.Context, table string, id int64) error {
	for _, t := range l.e.things {
		if t.Table == table {
			_, err := l.e.db.ExecContext(ctx, `INSERT INTO share (kind, thing, audience) VALUES (?, ?, 'everyone') ON CONFLICT DO NOTHING`, t.Kind, id)
			return err
		}
	}
	return nil
}

type Usual struct {
	Average, Low, High float64
	Far                bool
}

func UsualOf(took []float64) []Usual {
	out, sorted := make([]Usual, len(took)), slices.Sorted(slices.Values(took))
	if len(took) == 0 {
		return out
	}
	at := func(q float64) float64 { return sorted[int(q*float64(len(sorted)-1)+0.5)] }
	far, around := at(0.75)+1.5*(at(0.75)-at(0.25)), max(2, len(took)/10)
	for i := range took {
		near := slices.DeleteFunc(slices.Clone(took[max(0, i-around):min(len(took), i+around+1)]), func(x float64) bool { return x > far })
		if len(near) == 0 {
			near = took[i : i+1]
		}
		var sum, square float64
		for _, x := range near {
			sum += x
		}
		mean := sum / float64(len(near))
		for _, x := range near {
			square += (x - mean) * (x - mean)
		}
		off := math.Sqrt(square / float64(len(near)))
		out[i] = Usual{mean, max(0, mean-off), mean + off, took[i] > far}
	}
	return out
}
