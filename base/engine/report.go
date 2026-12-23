package engine

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

type Report struct {
	Object  string    `json:"object"`
	With    string    `json:"with,omitempty"`
	Columns []string  `json:"columns,omitempty"`
	Filters []Filter  `json:"filters,omitempty"`
	Scope   string    `json:"scope,omitempty"`
	Date    string    `json:"date,omitempty"`
	Rows    []By      `json:"rows,omitempty"`
	Across  *By       `json:"across,omitempty"`
	Values  []Measure `json:"values,omitempty"`
	Sort    string    `json:"sort,omitempty"`
	Chart   string    `json:"chart,omitempty"`
	Running bool      `json:"running,omitempty"`

	Kind   string         `json:"kind,omitempty"`
	Inputs map[string]any `json:"inputs,omitempty"`
	During string         `json:"during,omitempty"`
	Query  string         `json:"query,omitempty"`

	Whose  *Whose `json:"-"`
	Sample bool   `json:"-"`
	Lang   string `json:"-"`
	only   []int64
	asked  []Filter
}

type By struct {
	Field string `json:"field"`
	By    string `json:"by,omitempty"`
}

type Measure struct {
	Fn    string `json:"fn"`
	Field string `json:"field,omitempty"`
	Since string `json:"since,omitempty"`
	Label string `json:"label,omitempty"`
}

type Whose struct {
	Users []int64
	Teams []int64
}

type Answer struct {
	Object  string    `json:"object"`
	Lists   string    `json:"lists"`
	Noun    [2]string `json:"noun"`
	Count   int64     `json:"count"`
	Levels  []Level   `json:"levels"`
	Across  *Level    `json:"across,omitempty"`
	Columns []Key     `json:"columns,omitempty"`
	Values  []Figure  `json:"values"`
	Rows    []*Bucket `json:"rows"`
	Totals  *Cell     `json:"totals"`
	Down    []*Cell   `json:"down,omitempty"`
	Hidden  []string  `json:"hidden,omitempty"`
	Apart   []*Part   `json:"apart,omitempty"`
	Unseen  []string  `json:"unseen,omitempty"`
	Sampled bool      `json:"sampled,omitempty"`

	Kind   string         `json:"kind,omitempty"`
	Chart  string         `json:"chart,omitempty"`
	Inputs map[string]any `json:"inputs,omitempty"`
	During string         `json:"during,omitempty"`
	Says   []Saying       `json:"says,omitempty"`
	Off    [][2]string    `json:"off,omitempty"`
	Marks  []Key          `json:"marks,omitempty"`
	Usual  *float64       `json:"usual,omitempty"`

	of   []int64
	like *Report
}

type Level struct {
	Field string `json:"field"`
	Label string `json:"label"`
	Kind  string `json:"kind"`
	By    string `json:"by,omitempty"`

	Several bool `json:"several,omitempty"`
}

type Figure struct {
	Label string `json:"label"`
	Kind  string `json:"kind"`
	Fn    string `json:"fn"`
	Field string `json:"field,omitempty"`
	Hours string `json:"hours,omitempty"`
	Tone  string `json:"tone,omitempty"`
}

type Key struct {
	Value any    `json:"value"`
	Label string `json:"label"`
	Tone  string `json:"tone,omitempty"`
	Color string `json:"color,omitempty"`
	On    string `json:"on,omitempty"`
}

type Part struct {
	Tone string `json:"tone"`
	Cell
}

type Cell struct {
	Count  int64  `json:"count"`
	Values []any  `json:"values"`
	Of     []any  `json:"of,omitempty"`
	Query  string `json:"query,omitempty"`
	figs   []fig

	records func() []int64
}

func (c *Cell) work(values []Figure) {
	c.Values, c.Of = worked(values, c.figs), nil
	for i, m := range values {
		if n := int64(c.figs[i].b); m.Fn == "avg" && n != c.Count {
			if c.Of == nil {
				c.Of = make([]any, len(values))
			}
			c.Of[i] = n
		}
	}
}

type Bucket struct {
	Key
	Cell
	Cells    []*Cell   `json:"cells,omitempty"`
	Children []*Bucket `json:"children,omitempty"`
	byKey    map[any]*Bucket
	across   map[any]*Cell
}

type fig struct {
	a, b float64
	v    any
}

const (
	reportGroups = 5000
	sampleOf     = 2000
)

var ages = []string{"Today", "1 to 3 days", "4 to 7 days", "8 to 30 days", "Over 30 days"}

type plan struct {
	e       *Engine
	c       *Catalog
	v       *Viewer
	def     *Report
	asked   *Object
	root    *Object
	down    *Field
	up      *Field
	stays   *Field
	listing bool
	at      []*At
	hidden  []string
	unseen  []string
}

type At struct {
	Value any `json:"value"`
}

type grouping struct {
	expr, label string
	f           *Field
	by          string
	kind        string
	several     bool
}

func (e *Engine) Ready(c *Catalog, v *Viewer, def *Report) (*plan, error) {
	o, err := c.Object(def.Object)
	if err != nil {
		return nil, err
	}
	if o.Kind != "record" && o.Kind != "detail" && o.Kind != "talk" {
		return nil, Refusing(400, i18n.T("report.object", "A report is of an object with records: {object} is none.", "object", o.Name))
	}
	p := &plan{e: e, c: c, v: v, def: def, asked: o, root: o}
	switch child, lookup, down := strings.Cut(def.With, "."); {
	case def.With == "":
	case def.With == "history":
		if p.stays = StageOf(o); p.stays == nil {
			return nil, Refusing(400, i18n.T("report.no_stage", "{plural} have no stage, so no time in each.", "plural", o.Plural))
		}
	case down:
		x := c.ByName[child]
		if x == nil || x.RemovedAt != "" || !x.Stored() || x.byName[lookup] == nil || !slices.Contains(c.family(x.byName[lookup].lookupOr()), o) {
			return nil, Refusing(400, i18n.T("report.with_no_lookup", "{field} is no lookup to {plural}.", "field", def.With, "plural", strings.ToLower(o.Plural)))
		}
		p.root, p.down = x, x.byName[lookup]
	default:
		f := o.byName[def.With]
		if f == nil || f.Target == nil || f.Type == "stage" {
			return nil, Refusing(400, i18n.T("report.no_lookup", "{plural} have no lookup called {name}.", "plural", o.Plural, "name", def.With))
		}
		p.up = f
	}
	for _, x := range []*Object{p.asked, p.root} {
		if !e.readable(c, v, x) {
			return nil, Refusing(403, i18n.T("report.not_yours", "{plural} aren’t yours to see.", "plural", x.Plural))
		}
	}
	if len(def.Rows) > 2 {
		return nil, Refusing(400, i18n.T("report.groups_most", "A report's rows are grouped by two fields at most."))
	}
	if st := StageOf(p.root); def.Chart == "funnel" && st != nil && p.down == nil && p.stays == nil && len(def.Rows) == 1 && def.Rows[0].Field == st.Name && def.Across == nil {
		def.Rows = []By{{Field: st.Name, By: "reached"}}
		for _, m := range def.Values {
			if m.Fn != "count" && m.Fn != "sum" {
				return nil, Refusing(400, i18n.T("report.funnel", "A funnel counts or adds up what reached each stage: it has no {fn}.", "fn", m.Fn))
			}
		}
	}
	if len(def.Values) > 6 || len(def.Columns) > 40 {
		return nil, Refusing(400, i18n.T("report.most", "A report has 6 figures and 40 columns at most."))
	}
	hidden := func(names ...string) ([]string, error) {
		var out []string
		read := []*Field{}
		for _, name := range names {
			fields, err := p.fields(name)
			if err != nil {
				return nil, err
			}
			read = append(read, fields...)
		}
		for _, f := range read {
			if f != nil && e.Access.Field(v, f) == "hidden" && !slices.Contains(out, f.Label) {
				out = append(out, f.Label)
			}
		}
		return out, nil
	}
	var names []string
	if _, err := eachLeaf(def.Filters, func(f Filter) (Filter, error) {
		if _, related := nested(f.Op); !related && f.Op != "matches" {
			names = append(names, f.Field)
		}
		return f, nil
	}); err != nil {
		return nil, err
	}
	for _, by := range def.Rows {
		names = append(names, by.Field)
	}
	if def.Across != nil {
		names = append(names, def.Across.Field)
	}
	for _, m := range def.Values {
		if !slices.Contains([]string{"count", "sum", "avg", "min", "max", "share"}, m.Fn) {
			return nil, Refusing(400, i18n.T("report.figures", `"{fn}" is not a figure: use count, sum, avg, min, max or share.`, "fn", m.Fn))
		}
	}
	if def.Date != "" && def.Date != "-" {
		names = append(names, def.Date)
	}
	if p.stays != nil {
		names = append(names, p.stays.Name)
	}

	if p.hidden, err = hidden(names...); err != nil {
		return nil, err
	}
	for _, f := range []*Field{p.down, p.up} {
		if f != nil && e.Access.Field(v, f) == "hidden" && !slices.Contains(p.hidden, f.Label) {
			p.hidden = append(p.hidden, f.Label)
		}
	}
	values, columns := []Measure{}, []string{}
	for _, m := range def.Values {
		by := []string{m.Field, m.Since}
		if m.Fn == "count" && m.Field == "" {
			by = nil
		} else if m.Since == "" {
			by = by[:1]
		}
		gone, err := hidden(by...)
		if err != nil {
			return nil, err
		}
		if len(gone) > 0 && m.Label != "" {
			gone = []string{m.Label}
		}
		if p.unseen = append(p.unseen, gone...); len(gone) == 0 {
			values = append(values, m)
		}
	}
	for _, c := range def.Columns {
		gone, err := hidden(c)
		if err != nil {
			return nil, err
		}
		if p.unseen = append(p.unseen, gone...); len(gone) == 0 {
			columns = append(columns, c)
		}
	}
	p.def.Values, p.def.Columns = values, columns
	slices.Sort(p.unseen)
	p.unseen = slices.Compact(p.unseen)
	return p, nil
}

// AsQuery reads an app's own query language: what a query of an object's records asks of whoever reads it.
type AsQuery func(ctx context.Context, v *Viewer, query string) ([]Filter, error)

func (e *Engine) Queries(object string, read AsQuery) { e.queries[object] = read }

func (e *Engine) ready(ctx context.Context, c *Catalog, v *Viewer, def *Report) (*plan, error) {
	p, err := e.Ready(c, v, def)
	if err != nil || def.Query == "" {
		return p, err
	}
	read := e.queries[p.root.Name]
	if read == nil {
		return nil, Refusing(400, i18n.T("report.no_query", "{plural} aren’t asked for by a query.", "plural", p.root.Plural))
	}
	def.asked, err = read(ctx, v, def.Query)
	return p, err
}

func (f *Field) lookupOr() *Object {
	if f.Target == nil {
		return &Object{}
	}
	return f.Target
}

func (p *plan) written(name string) (string, bool, error) {
	head, rest, dotted := strings.Cut(name, ".")
	switch {
	case p.stays != nil && head == "history" && dotted:
		return rest, true, nil
	case p.down != nil && dotted && head == p.root.Name:
		return rest, false, nil
	case p.down != nil && !dotted:
		return p.down.Name + "." + name, false, nil
	case p.down == nil && dotted && p.root.byName[head] != nil && p.root.byName[head].Type == "stage" && !strings.Contains(rest, "."):
		return name, false, nil
	case dotted && (p.up == nil || head != p.up.Name || strings.Contains(rest, ".")):
		return "", false, Refusing(400, i18n.T("report.no_field", "{name} is not a field of {plural} or of the one object beside them.", "name", name, "plural", strings.ToLower(p.asked.Plural)))
	}
	return name, false, nil
}

var stay = map[string]*Field{
	"stage":      {Name: "stage", Label: "Stage", Type: "stage"},
	"days":       {Name: "days", Label: "Time in stage", Type: "number"},
	"entered_at": {Name: "entered_at", Label: "Entered", Type: "datetime"},
}

func (p *plan) fields(name string) ([]*Field, error) {
	path, history, err := p.written(name)
	if err != nil {
		return nil, err
	}
	if history {
		if stay[path] == nil {
			return nil, Refusing(400, i18n.T("report.stay", "A stay in a stage has its stage, days and entered_at, not {name}.", "name", path))
		}
		return nil, nil
	}
	o, parts := p.root, strings.Split(path, ".")
	var fields []*Field
	for i, part := range parts {
		f := o.byName[part]
		switch last := i == len(parts)-1; {
		case last && part == "id":
			return fields, nil
		case last && part == "name" && f == nil && o.name != nil:
			f = o.name
		case f == nil:
			said := i18n.T("field.none", "{plural} have no field called {name}.", "plural", o.Plural, "name", part)
			for _, g := range p.c.gone {
				if g.Name == part && (g.Object == o || g.Object == o.base) {
					said = i18n.T("report.field_gone", "{field} was removed, and this report reads it.", "field", g.Label)
				}
			}
			return nil, RefusingOn(name, said)
		case !last && f.Target == nil:
			return nil, Refusing(400, i18n.T("query.not_lookup", "{field} is not a lookup, so nothing follows it in {path}.", "field", f.Label, "path", name))
		}
		if fields = append(fields, f); f.Target != nil {
			o = f.Target
		}
	}
	return fields, nil
}

func (p *plan) path(s *Select, name string) (string, *Field, error) {
	path, history, err := p.written(name)
	if err != nil {
		return "", nil, err
	}
	if !history {
		return s.path(path)
	}
	return map[string]string{"stage": "CAST(sh.stage AS INTEGER)", "days": "round(julianday(coalesce(sh.until, :now)) - julianday(sh.at), 1)", "entered_at": "sh.at"}[path], stay[path], nil
}

func (p *plan) query() (Query, error) {
	q := Query{Object: p.root.Name, report: p}
	var err error
	q.Filters, err = eachLeaf(p.def.Filters, func(f Filter) (Filter, error) {
		path, history, err := p.written(f.Field)
		if err == nil && history {
			err = Refusing(400, i18n.T("report.filter", "A report is filtered by its records' fields, not by {name}.", "name", f.Field))
		}
		return Filter{path, f.Op, f.Value}, err
	})
	q.Filters = append(q.Filters, p.def.asked...)
	return q, err
}

func (p *plan) narrow(s *Select) error {
	owner := s.root
	if p.down != nil {
		owner = s.follow(s.root, p.down)
		s.Where = append(s.Where, owner.rec+".id IS NOT NULL")
	}
	stays := ""
	if p.stays != nil {
		stays = fmt.Sprintf(`(SELECT rec, stage, at, lead(at) OVER (PARTITION BY rec ORDER BY at, n) AS until FROM (
			SELECT hr.id AS rec, 0 AS n, hr.created_at AS at, coalesce((SELECT h.old_value FROM field_history h WHERE h.record_id = hr.id AND +h.field_id = %[1]d
				ORDER BY h.changed_at, h.id LIMIT 1), ht.%[2]s) AS stage FROM record hr JOIN %[3]s ht ON ht.id = hr.id WHERE hr.object_id = %[4]d AND hr.deleted_at IS NULL
			UNION ALL SELECT h.record_id, h.id, h.changed_at, h.new_value FROM field_history h WHERE h.field_id = %[1]d)) sh`,
			p.stays.ID, Ident(p.stays.Column), Ident(p.root.Table), p.root.ID)
		if !p.listing {
			ends := []int64{0}
			for _, pl := range p.c.Pipelines {
				for _, st := range pl.Stages {
					if st.kind.Ended {
						ends = append(ends, st.ID)
					}
				}
			}
			s.joins = append(s.joins, "JOIN "+stays+" ON sh.rec = r.id AND CAST(sh.stage AS INTEGER) NOT IN ("+Ints(ends)+")")
		}
	}
	if w := p.def.Whose; w != nil {
		switch {
		case p.root.Kind == "talk":
			s.Where = append(s.Where, fmt.Sprintf("r.created_by IN (%s)", Ints(append([]int64{0}, w.Users...))))
		case root(owner.o).Kind == "record" && owner.o.Kind == "record":
			s.Where = append(s.Where, fmt.Sprintf("(%[1]s.owner_id IN (%[2]s) OR %[1]s.owner_team_id IN (%[3]s))", owner.rec, Ints(append([]int64{0}, w.Users...)), Ints(append([]int64{0}, w.Teams...))))
			s.narrow = s.narrow || owner == s.root
		}
	}
	if p.def.only != nil {
		s.Where = append(s.Where, "r.id IN ("+Ints(p.def.only)+")")
	}
	if p.def.Sample && p.root.Stored() {
		s.Where = append(s.Where, fmt.Sprintf(`r.created_at >= coalesce((SELECT created_at FROM record INDEXED BY record_created WHERE object_id = %d AND deleted_at IS NULL
			ORDER BY created_at DESC LIMIT 1 OFFSET %d), '')`, p.root.ID, sampleOf-1))
	}
	if len(p.at) == 0 {
		return nil
	}
	bys := slices.Clone(p.def.Rows)
	if p.def.Across != nil {
		bys = append(bys, By{}, By{})[:2]
		bys = append(bys, *p.def.Across)
	}
	for i, at := range p.at {
		if at == nil || i >= len(bys) || bys[i].Field == "" {
			continue
		}
		g, err := p.group(s, bys[i])
		if err != nil {
			return err
		}
		var cond string
		switch value := at.Value.(type) {
		case nil:
			cond = g.expr + " IS NULL"
		case bool:
			cond = "coalesce(" + g.expr + ", 0) = " + map[bool]string{true: "1", false: "0"}[value]
		case float64:
			if cond = g.expr + " = " + s.Arg(value); value == math.Trunc(value) {
				cond = g.expr + " = " + s.Arg(int64(value))
			}
		case string:
			cond = g.expr + " = " + s.Arg(value)
		default:
			return Refusing(400, i18n.T("report.group_value", "A group's value is one value: text, a number, true or false, or none."))
		}
		if stage, _ := number(at.Value); g.by == "reached" {
			cond = g.expr + " IN (" + Ints(append([]int64{0}, p.onFrom(int64(stage))...)) + ")"
		}
		if _, history, _ := p.written(bys[i].Field); history {
			cond = "r.id IN (SELECT sh.rec FROM " + stays + " WHERE " + cond + ")"
		}
		s.Where = append(s.Where, cond)
	}
	return nil
}

func (p *plan) group(s *Select, by By) (*grouping, error) {
	x, f, err := p.path(s, by.Field)
	if err != nil {
		return nil, err
	}
	g := &grouping{expr: f.plain(x), f: f, by: by.By, kind: f.As()}
	switch as := f.As(); {
	case f.Type == "stage" && by.By == "reached":
		g.expr, g.kind = p.furthest(s, x, f), "stage"
	case f.Type == "stage":
		g.kind, g.by = "stage", ""
	case as == "date" || as == "datetime":
		day := x
		if as == "datetime" {
			day = LocalDay(s.c.zone, x, s.e.Now())
		}
		of := func(cut string) string { return "(SELECT " + cut + " FROM (SELECT " + day + " AS d))" }
		expr, ok := map[string]string{
			"day": day, "": "substr(" + day + ", 1, 7)", "month": "substr(" + day + ", 1, 7)", "year": "substr(" + day + ", 1, 4)",
			"week":    of(fmt.Sprintf("date(d, '-' || ((strftime('%%w', d) + %d) %% 7) || ' days')", (7-s.c.Company.WeekStart%7)%7)),
			"quarter": of("substr(d, 1, 4) || '-Q' || ((CAST(substr(d, 6, 2) AS INTEGER) + 2) / 3)"),
			"age":     of("CASE WHEN d IS NULL THEN NULL WHEN julianday(:today) - julianday(d) < 1 THEN 0 WHEN julianday(:today) - julianday(d) < 4 THEN 1 WHEN julianday(:today) - julianday(d) < 8 THEN 2 WHEN julianday(:today) - julianday(d) < 31 THEN 3 ELSE 4 END"),
		}[by.By]
		if !ok {
			return nil, Refusing(400, i18n.T("report.day_by", "A day is grouped by day, week, month, quarter, year or age, not by {by}.", "by", by.By))
		}
		g.expr, g.kind, g.by = expr, "date", cmp.Or(by.By, "month")
	case as == "long_text" || as == "rich_text":
		return nil, Refusing(400, i18n.T("report.long_text", "{field} is too long a text to group by.", "field", f.Label))
	case f.several():
		path, _, _ := p.written(by.Field)
		n, _, _, _ := s.find(path)
		g.by, g.several = "", true
		s.each(n, f, x, g)
	case f.Target != nil:
		path, _, _ := p.written(by.Field)
		n := s.root
		for _, part := range strings.Split(path, ".") {
			n = s.follow(n, n.o.byName[part])
		}
		g.expr, g.kind, g.by = n.rec+".id", "lookup", ""
		if g.label, _, err = s.path(path + ".name"); err != nil {
			g.label = "NULL"
		}
	default:
		g.by = ""
	}
	return g, nil
}

func (s *Select) each(n *node, f *Field, x string, g *grouping) {
	s.subs++
	one := fmt.Sprintf("e%d", s.subs)
	if f.Of == nil {
		s.joins = append(s.joins, fmt.Sprintf(`LEFT JOIN json_each('[' || replace(json_quote(%s), ';', '","') || ']') %s`, x, one))
		g.expr, g.kind = one+".value", "picklist"
		return
	}
	to := &node{o: f.Of, rec: one + "r", tbl: one + "t"}
	on := fmt.Sprintf("record %s ON %[1]s.id = %s.target AND %[1]s.deleted_at IS NULL", to.rec, one)
	if f.Of.Kind == "kit" {
		on = fmt.Sprintf("%s %s ON %[2]s.id = %s.target", Ident(f.Of.Table), to.rec, one)
	} else if t := s.Test(f.Of, to.rec, false); t != "" {
		on += " AND " + t
	}
	s.joins = append(s.joins, fmt.Sprintf("LEFT JOIN (field_link %s JOIN %s) ON %[1]s.field_id = %[3]d AND %[1]s.record_id = %[4]s.id", one, on, f.ID, n.rec))
	g.expr, g.kind, g.label = to.rec+".id", "lookup", to.rec+".name"
	if f.Of.name != nil && s.e.Access.Field(s.v, f.Of.name) == "hidden" {
		g.label = "NULL"
	}
}

func (p *plan) passed() [][]*Stage {
	var out [][]*Stage
	for _, pl := range p.c.Pipelines {
		if pl.Object != p.root.Name {
			continue
		}
		var on []*Stage
		for _, st := range pl.Stages {
			if st.Active && !st.kind.Aside {
				on = append(on, st)
			}
		}
		out = append(out, on)
	}
	return out
}

func (p *plan) onFrom(stage int64) []int64 {
	for _, on := range p.passed() {
		for i, st := range on {
			if st.ID == stage {
				var out []int64
				for _, x := range on[i:] {
					out = append(out, x.ID)
				}
				return out
			}
		}
	}
	return nil
}

func (p *plan) furthest(s *Select, x string, f *Field) string {
	var place, first strings.Builder
	var ids []int64
	for _, on := range p.passed() {
		for i, st := range on {
			fmt.Fprintf(&place, " WHEN %d THEN %d", st.ID, i)
			ids = append(ids, st.ID)
		}
	}
	for _, pl := range p.c.Pipelines {
		if pl.Object == p.root.Name && len(pl.Stages) > 0 {
			for _, st := range pl.Stages {
				fmt.Fprintf(&first, " WHEN %d THEN %d", st.ID, pl.Stages[0].ID)
			}
		}
	}
	rec := s.root.rec + ".id"
	return fmt.Sprintf(`coalesce((SELECT v FROM (SELECT %[1]s AS v UNION ALL SELECT CAST(h.old_value AS INTEGER) FROM field_history h WHERE h.record_id = %[2]s AND +h.field_id = %[3]d
		UNION ALL SELECT CAST(h.new_value AS INTEGER) FROM field_history h WHERE h.record_id = %[2]s AND +h.field_id = %[3]d) WHERE v IN (%[4]s) ORDER BY CASE v%[5]s END DESC LIMIT 1), CASE %[1]s%[6]s END)`,
		x, rec, f.ID, Ints(append([]int64{0}, ids...)), place.String(), first.String())
}

func (p *plan) reach(g *grouping, values []Figure, rows []*Bucket) []*Bucket {
	at := map[any]*Bucket{}
	for _, b := range rows {
		at[b.Value] = b
	}
	var out []*Bucket
	for _, on := range p.passed() {
		if !slices.ContainsFunc(on, func(st *Stage) bool { return at[st.ID] != nil }) {
			continue
		}
		for i, st := range on {
			b := &Bucket{Key: p.key(g, st.ID, "")}
			b.figs = make([]fig, len(values))
			for _, later := range on[i:] {
				if x := at[later.ID]; x != nil {
					b.Count += x.Count
					for k := range values {
						b.figs[k].a, b.figs[k].b = b.figs[k].a+x.figs[k].a, b.figs[k].b+x.figs[k].b
					}
				}
			}
			b.work(values)
			out = append(out, b)
		}
	}
	return out
}

func LocalDay(zone *time.Location, x string, now time.Time) string {
	var b strings.Builder
	fmt.Fprintf(&b, "CASE WHEN %s >= '%s' THEN formula_day(%s, :zone)", x, now.AddDate(5, 0, 0).UTC().Format(Stamp), x)
	since := now.AddDate(-30, 0, 0)
	for t := now.AddDate(5, 0, 0).In(zone); ; {
		start, _ := t.ZoneBounds()
		_, offset := t.Zone()
		fmt.Fprintf(&b, " WHEN %s >= '%s' THEN date(%s, '%+d seconds')", x, maxTime(start, since).UTC().Format(Stamp), x, offset)
		if !start.After(since) {
			break
		}
		t = start.Add(-time.Second)
	}
	return b.String() + " ELSE formula_day(" + x + ", :zone) END"
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func (p *plan) measure(s *Select, m Measure) (string, string, Figure, error) {
	fig := Figure{Label: m.Label, Kind: "number", Fn: m.Fn, Field: m.Field}
	if m.Fn == "count" && m.Field == "" {
		fig.Label = cmp.Or(fig.Label, "Count")
		return "count(*)", "NULL", fig, nil
	}
	x, f, err := p.path(s, m.Field)
	if err != nil {
		return "", "", fig, err
	}
	as := f.As()
	numeric, day := f.countable(), as == "date" || as == "datetime"
	lowered := func(label string) string {
		if len(label) > 1 && strings.ToLower(label[1:2]) == label[1:2] {
			return strings.ToLower(label[:1]) + label[1:]
		}
		return label
	}
	words := map[string]string{"avg": "Average ", "min": "Least ", "max": "Most "}[m.Fn]
	label := f.Label
	if words != "" {
		label = words + lowered(f.Label)
	}
	if fig.Kind = as; m.Since != "" {
		from, since, err := p.path(s, m.Since)
		if err != nil {
			return "", "", fig, err
		}
		if a := since.As(); !day || a != "date" && a != "datetime" || m.Fn == "sum" || m.Fn == "count" || m.Fn == "share" {
			return "", "", fig, Refusing(400, i18n.T("report.time_between", "The time from {since} to {field} is averaged, or its least or most taken, and both are days.", "since", since.Label, "field", f.Label))
		}
		x, numeric, fig.Kind = "(julianday("+x+") - julianday("+from+")) * 1440.0", true, "duration"
		label = words + "time to " + lowered(f.Label)
	} else if f.Unit == "business_minutes" {
		fig.Kind, fig.Hours = "duration", "business"
	} else if as == "decimal" {
		x, fig.Kind = f.plain(x), "number"
	} else if as == "duration" {
		x, fig.Kind = x+" / 60.0", "hours"
	} else if f == stay["days"] {
		x, fig.Kind = "("+x+") * 1440.0", "duration"
	}
	fig.Label = cmp.Or(fig.Label, label)
	switch m.Fn {
	case "count":
		fig.Kind, fig.Hours = "number", ""
		return "count(" + x + ")", "NULL", fig, nil
	case "share":
		fig.Kind, fig.Hours = "percent", ""
		held := x + " IS NOT NULL"
		if as == "checkbox" {
			held = "coalesce(" + x + ", 0) <> 0"
		}
		return "sum(" + held + ")", "count(*)", fig, nil
	case "min", "max":
		if !numeric && !day {
			return "", "", fig, Refusing(400, i18n.T("report.no_least", "{field} is neither a number nor a day, so it has no least or most.", "field", f.Label))
		}
		return m.Fn + "(" + x + ")", "NULL", fig, nil
	}
	if !numeric {
		return "", "", fig, Refusing(400, i18n.T("report.no_figure", "{field} is not a number, so it has no {fn, select, avg {average} other {sum}}.", "field", f.Label, "fn", m.Fn))
	}
	if m.Fn == "avg" {
		return "sum(" + x + ")", "count(" + x + ")", fig, nil
	}
	return "sum(" + x + ")", "NULL", fig, nil
}

func (e *Engine) Report(ctx context.Context, v *Viewer, def Report) (_ *Answer, err error) {
	if def.Kind != "" {
		return e.compute(ctx, v, &def)
	}
	c := e.Catalog()
	p, err := e.ready(ctx, c, v, &def)
	if err != nil {
		return nil, err
	}
	out := &Answer{Object: p.asked.Name, Lists: p.root.Name, Noun: [2]string{strings.ToLower(p.root.Label), strings.ToLower(p.root.Plural)}, Rows: []*Bucket{}, Levels: []Level{}, Values: []Figure{}}
	if p.stays != nil {
		out.Noun = [2]string{"stage move", "stage moves"}
	}
	if out.Hidden, out.Unseen = p.hidden, p.unseen; len(p.hidden) > 0 {
		return out, nil
	}
	query, args, groups, err := e.ReportSQL(c, v, p, out)
	if err != nil {
		return nil, err
	}
	ctx, done := Bounded(ctx, &err)
	defer done()
	measures := len(out.Values)
	total := &Bucket{byKey: map[any]*Bucket{}, across: map[any]*Cell{}}
	total.figs = make([]fig, measures)
	labels := make([]map[any]string, 3)
	for i := range labels {
		labels[i] = map[any]string{}
	}
	var columns []any
	n := 0
	err = Each(ctx, e.db, query, args, func(rows *sql.Rows) error {
		if n++; n > reportGroups {
			return Refusing(400, i18n.T("report.groups_over", "That makes over {n} groups. Group by something with fewer values, or add a filter.", "n", reportGroups))
		}
		keys, said := make([]any, 3), make([]sql.NullString, 3)
		var count int64
		figs := make([]any, 2*measures)
		into := []any{&keys[0], &said[0], &keys[1], &said[1], &keys[2], &said[2], &count}
		for i := range figs {
			into = append(into, &figs[i])
		}
		if err := rows.Scan(into...); err != nil {
			return err
		}
		for i, g := range groups {
			if g == nil {
				continue
			}
			if keys[i] = text(keys[i]); g.kind == "checkbox" {
				keys[i] = keys[i] != nil && keys[i] != int64(0)
			}
			labels[i][keys[i]] = said[i].String
		}
		add := func(to *Cell) {
			if to.figs == nil {
				to.figs = make([]fig, measures)
			}
			to.Count += count
			for i, m := range out.Values {
				to.figs[i].add(m.Fn, figs[2*i], figs[2*i+1])
			}
		}
		path := []*Bucket{total}
		for i := 0; i < 2 && groups[i] != nil; i++ {
			at := path[len(path)-1]
			next := at.byKey[keys[i]]
			if next == nil {
				next = &Bucket{Key: Key{Value: keys[i]}, byKey: map[any]*Bucket{}, across: map[any]*Cell{}}
				at.byKey[keys[i]], at.Children = next, append(at.Children, next)
			}
			path = append(path, next)
		}
		for _, b := range path {
			add(&b.Cell)
			if groups[2] == nil {
				continue
			}
			cell := b.across[keys[2]]
			if cell == nil {
				cell = &Cell{}
				if b.across[keys[2]] = cell; b == total {
					columns = append(columns, keys[2])
				}
			}
			add(cell)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	order := func(i int, values []any) []Key {
		keys := make([]Key, len(values))
		for k, value := range values {
			keys[k] = p.key(groups[i], value, labels[i][value])
		}
		p.sort(groups[i], keys)
		return keys
	}
	if groups[2] != nil {
		out.Columns = order(2, columns)
	}
	var finish func(b *Bucket, level int)
	finish = func(b *Bucket, level int) {
		b.work(out.Values)
		for _, col := range out.Columns {
			cell := b.across[col.Value]
			if cell != nil {
				cell.work(out.Values)
			}
			b.Cells = append(b.Cells, cell)
		}
		if level > 1 || groups[level] == nil {
			b.Children = nil
			return
		}
		values := make([]any, len(b.Children))
		for i, child := range b.Children {
			values[i] = child.Value
		}
		sorted := make([]*Bucket, len(values))
		for i, key := range order(level, values) {
			sorted[i] = b.byKey[key.Value]
			sorted[i].Key = key
			finish(sorted[i], level+1)
		}
		b.Children = sorted
	}
	finish(total, 0)
	if groups[0] != nil && groups[0].by == "reached" {
		total.Children = p.reach(groups[0], out.Values, total.Children)
	}
	out.Count, out.Totals, out.Down = total.Count, &Cell{Count: total.Count, Values: total.Values, Of: total.Of}, total.Cells
	if groups[0] != nil && groups[0].kind == "stage" && groups[0].by != "reached" {
		out.Apart = byKind(out.Values, total.Children)
	}
	if out.Rows = total.Children; out.Rows == nil {
		out.Rows = []*Bucket{}
	}
	if slices.ContainsFunc(groups, func(g *grouping) bool { return g != nil && g.several }) {
		if err := e.once(ctx, v, def, out); err != nil {
			return nil, err
		}
	}
	if def.Sort == "-group" {
		slices.Reverse(out.Rows)
	}
	if by := def.Sort; (by == "value" || by == "-value") && groups[0] != nil {
		figure := func(b *Bucket) float64 {
			if len(b.Values) == 0 {
				return float64(b.Count)
			}
			f, _ := number(b.Values[0])
			return f
		}
		slices.SortStableFunc(out.Rows, func(a, b *Bucket) int {
			if by == "value" {
				return cmp.Compare(figure(a), figure(b))
			}
			return cmp.Compare(figure(b), figure(a))
		})
	}
	if def.Sample && p.root.Stored() {
		var more int
		if err := e.db.QueryRowContext(ctx, `SELECT count(*) FROM (SELECT 1 FROM record INDEXED BY record_created WHERE object_id = ? AND deleted_at IS NULL LIMIT ?)`, p.root.ID, sampleOf+1).Scan(&more); err != nil {
			return nil, err
		}
		out.Sampled = more > sampleOf
	}
	return out, nil
}

func byKind(values []Figure, rows []*Bucket) []*Part {
	kind := func(tone string) string {
		switch tone {
		case "won", "lost":
			return tone
		case "closed":
			return "lost"
		}
		return "open"
	}
	var out []*Part
	ends := false
	for _, b := range rows {
		ends = ends || b.Tone == "won" || b.Tone == "lost"
		i := slices.IndexFunc(out, func(x *Part) bool { return x.Tone == kind(b.Tone) })
		if i < 0 {
			i, out = len(out), append(out, &Part{Tone: kind(b.Tone), Cell: Cell{figs: make([]fig, len(values))}})
		}
		x := out[i]
		x.Count += b.Count
		for k := range values {
			x.figs[k].a, x.figs[k].b = x.figs[k].a+b.figs[k].a, x.figs[k].b+b.figs[k].b
			if values[k].Fn == "min" || values[k].Fn == "max" {
				x.figs[k].add(values[k].Fn, b.figs[k].v, nil)
			}
		}
	}
	if !ends || len(out) < 2 {
		return nil
	}
	slices.SortFunc(out, func(a, b *Part) int {
		return cmp.Compare(slices.Index([]string{"open", "won", "lost"}, a.Tone), slices.Index([]string{"open", "won", "lost"}, b.Tone))
	})
	for _, x := range out {
		x.work(values)
	}
	return out
}

func text(v any) any {
	if b, ok := v.([]byte); ok {
		return string(b)
	}
	return v
}

func (e *Engine) ReportSQL(c *Catalog, v *Viewer, p *plan, out *Answer) (string, []any, []*grouping, error) {
	q, err := p.query()
	if err != nil {
		return "", nil, nil, err
	}
	q.total = true
	s, err := e.Prepare(c, v, &q)
	if err != nil {
		return "", nil, nil, err
	}
	groups, selects, by := make([]*grouping, 3), []string{}, []string{}
	level := func(i int, b By) error {
		g, err := p.group(s, b)
		if err != nil {
			return err
		}
		groups[i] = g
		l := Level{Field: b.Field, Label: g.f.Label, Kind: g.kind, By: g.by, Several: g.several}
		if i == 2 {
			out.Across = &l
		} else {
			out.Levels = append(out.Levels, l)
		}
		return nil
	}
	for i, b := range p.def.Rows {
		if err := level(i, b); err != nil {
			return "", nil, nil, err
		}
	}
	if p.def.Across != nil {
		if err := level(2, *p.def.Across); err != nil {
			return "", nil, nil, err
		}
	}
	for i, g := range groups {
		if g == nil {
			selects = append(selects, "NULL", "NULL")
			continue
		}
		// The + keeps an index out of the grouping: in its order every row is fetched on its own.
		selects, by = append(selects, "+("+g.expr+")", "max("+cmp.Or(g.label, "NULL")+")"), append(by, strconv.Itoa(2*i+1))
	}
	selects = append(selects, "count(*)")
	for _, m := range p.def.Values {
		a, b, fig, err := p.measure(s, m)
		if err != nil {
			return "", nil, nil, err
		}
		selects, out.Values = append(selects, a, b), append(out.Values, fig)
	}
	tail := fmt.Sprintf(" LIMIT %d", reportGroups+1)
	if len(by) > 0 {
		tail = " GROUP BY " + strings.Join(by, ", ") + tail
	}
	s.unregister(strings.Join(selects, ", "))
	query, args := s.SQL(strings.Join(selects, ", "), tail)
	return query, args, groups, nil
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case int64:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

func (f *fig) add(fn string, a, b any) {
	if fn == "min" || fn == "max" {
		switch {
		case a == nil:
		case f.v == nil:
			f.v = a
		default:
			x, isNumber := number(a)
			y, _ := number(f.v)
			less := isNumber && x < y || !isNumber && fmt.Sprint(a) < fmt.Sprint(f.v)
			if less == (fn == "min") && fmt.Sprint(a) != fmt.Sprint(f.v) {
				f.v = a
			}
		}
		return
	}
	x, _ := number(a)
	y, _ := number(b)
	f.a, f.b = f.a+x, f.b+y
}

func worked(values []Figure, figs []fig) []any {
	out := make([]any, len(values))
	for i, m := range values {
		f := figs[i]
		round := func(x float64) any {
			if m.Kind == "currency" || m.Kind == "duration" || x == math.Trunc(x) {
				return int64(math.Round(x))
			}
			return math.Round(x*100) / 100
		}
		switch m.Fn {
		case "min", "max":
			if n, ok := number(f.v); ok {
				out[i] = round(n)
			} else {
				out[i] = text(f.v)
			}
		case "avg":
			if f.b > 0 {
				out[i] = round(f.a / f.b)
			}
		case "share":
			if f.b > 0 {
				out[i] = math.Round(f.a/f.b*1000) / 10
			}
		default:
			out[i] = round(f.a)
		}
	}
	return out
}

func (p *plan) key(g *grouping, value any, said string) Key {
	k := Key{Value: value, Label: said}
	switch {
	case value == nil:
		k.Label = ""
	case g.kind == "stage":
		if st := p.c.StageByID[Num(value)]; st != nil {
			k.Label, k.Tone = st.Name, st.Category
		}
	case g.kind == "picklist":
		k.Label = fmt.Sprint(value)
		for _, pv := range g.f.Values {
			if pv.Value == value {
				k.Label, k.Tone, k.Color = pv.Label, pv.Meaning, pv.Color
			}
		}
	case g.kind == "checkbox":
		k.Label = map[bool]string{true: "Yes", false: "No"}[value == true]
	case g.by == "age":
		k.Label = ages[Num(value)]
	case g.kind != "lookup":
		k.Label = fmt.Sprint(value)
	}
	return k
}

func (p *plan) sort(g *grouping, keys []Key) {
	place := map[any]int{}
	switch g.kind {
	case "stage":
		for _, pl := range p.c.Pipelines {
			for _, st := range pl.Stages {
				place[st.ID] = len(place)
			}
		}
	case "picklist":
		for i, pv := range g.f.Values {
			place[pv.Value] = i
		}
	}
	slices.SortStableFunc(keys, func(a, b Key) int {
		switch {
		case a.Value == nil || b.Value == nil:
			return cmp.Compare(map[bool]int{true: 1}[a.Value == nil], map[bool]int{true: 1}[b.Value == nil])
		case g.kind == "stage" || g.kind == "picklist":
			pa, okA := place[a.Value]
			pb, okB := place[b.Value]
			if okA && okB {
				return cmp.Compare(pa, pb)
			}
			return cmp.Or(cmp.Compare(map[bool]int{false: 1}[okA], map[bool]int{false: 1}[okB]), cmp.Compare(a.Label, b.Label))
		case g.kind == "checkbox":
			return cmp.Compare(map[bool]int{false: 1}[a.Value == true], map[bool]int{false: 1}[b.Value == true])
		case g.kind == "lookup":
			return cmp.Compare(strings.ToLower(a.Label), strings.ToLower(b.Label))
		}
		x, isX := number(a.Value)
		y, isY := number(b.Value)
		if isX && isY {
			return cmp.Compare(x, y)
		}
		return cmp.Compare(strings.ToLower(fmt.Sprint(a.Value)), strings.ToLower(fmt.Sprint(b.Value)))
	})
}

func (e *Engine) ReportRows(ctx context.Context, v *Viewer, def Report, at []*At, sort []string, after string, limit int) (*Page, error) {
	if def.Kind != "" {
		return e.computedRows(ctx, v, def, at, sort, after, limit)
	}
	c := e.Catalog()
	p, err := e.ready(ctx, c, v, &def)
	if err != nil {
		return nil, err
	}
	if len(p.hidden) > 0 {
		return nil, hiddenFrom(p.hidden)
	}
	p.at, p.listing = at, true
	q, err := p.query()
	if err != nil {
		return nil, err
	}
	var columns [][2]string
	for _, name := range def.Columns {
		path, history, err := p.written(name)
		if err != nil {
			return nil, err
		}
		if !history {
			columns, q.Fields = append(columns, [2]string{name, path}), append(q.Fields, path)
		}
	}
	if len(q.Fields) == 0 && len(p.root.Views) > 0 {
		for _, name := range p.root.Views[0].Columns {
			if _, _, err := e.Select(c, v, p.root, false).path(name); err == nil && !strings.Contains(name, ".") {
				q.Fields = append(q.Fields, name)
				columns = append(columns, [2]string{map[bool]string{true: p.root.Name + "."}[p.down != nil] + name, name})
			}
		}
	}
	became := e.traits[p.root.Name].Became
	if became != "" {
		q.Fields = append(q.Fields, p.root.over.Name)
	}
	if p.root.Field("is_closed") != nil {
		q.Fields = append(q.Fields, "is_closed")
	}
	for _, name := range sort {
		path, history, err := p.written(strings.TrimPrefix(name, "-"))
		if err != nil || history {
			return nil, cmp.Or[error](err, Refusing(400, i18n.T("report.sort", "Rows are sorted by their records' fields.")))
		}
		q.Sort = append(q.Sort, name[:len(name)-len(strings.TrimPrefix(name, "-"))]+path)
	}
	q.After, q.Limit = after, limit
	page, err := e.ListIn(ctx, e.db, c, v, q)
	if err != nil {
		return nil, err
	}
	for i, r := range page.Records {
		row := map[string]any{"id": r["id"], "_object": p.root.Name}
		if closed, ok := r["is_closed"]; ok {
			row["is_closed"] = closed
		}
		if became != "" && r[p.root.over.Name] != nil {
			row["_object"] = became
		}
		for _, col := range columns {
			for _, part := range []string{"", ".name", ".object"} {
				if value, ok := r[col[1]+part]; ok {
					row[col[0]+part] = value
				}
			}
		}
		page.Records[i] = row
	}
	return page, nil
}
