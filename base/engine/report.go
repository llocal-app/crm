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
)

// Report is a question asked of an object's records: which of them, grouped how, and what is
// worked out of each group. It is data, kept as it is written here, and is answered by the
// query builder like any list: with what the reader may see, and nothing else.
type Report struct {
	Object string `json:"object"`
	// With is the one related object. "account_id", a lookup of this object, is the record it
	// points at, whose fields are then written "account_id.industry". "opportunity.account_id",
	// another object's lookup to this one, is the records that point here: a row for each, their
	// fields written "opportunity.amount". "history" is each stay in a stage, from the record's
	// history: "history.stage", "history.days", "history.entered_at".
	With    string   `json:"with,omitempty"`
	Columns []string `json:"columns,omitempty"`
	Filters []Filter `json:"filters,omitempty"`
	// Scope is whose records: all, mine, my_teams or team:<id>. Whoever knows the teams turns
	// it into Whose.
	Scope string `json:"scope,omitempty"`
	// Date is the field a dashboard's period is put on: created_at unless set, none for "-".
	Date   string    `json:"date,omitempty"`
	Rows   []By      `json:"rows,omitempty"`   // up to two
	Across *By       `json:"across,omitempty"` // and one across: a matrix
	Values []Measure `json:"values,omitempty"`
	// Sort is "-value" for the largest group first, "value" for the smallest, "-group" for the
	// groups' own order backwards; left out, the groups stand in their own order: stages as
	// the pipeline has them, days as they come.
	Sort string `json:"sort,omitempty"`
	// Chart is how it is drawn (number, bars, stacked, line, ring, funnel, table); left out,
	// the shape of the answer chooses. Running adds each point of a line to those before it.
	Chart   string `json:"chart,omitempty"`
	Running bool   `json:"running,omitempty"`

	Whose  *Whose `json:"-"`
	Sample bool   `json:"-"` // of the newest records only: a builder's quick look
}

// By is a field records are grouped by. A day is grouped by its day, week, month (unless
// said), quarter or year, or by its age: how long ago it was.
type By struct {
	Field string `json:"field"`
	By    string `json:"by,omitempty"`
}

// Measure is a figure worked out of each group: count, sum, avg, min or max of a field, or
// share, the percent of records where the field is ticked or filled in. With Since, a day,
// it is of the time from that day to the field's, in minutes.
type Measure struct {
	Fn    string `json:"fn"`
	Field string `json:"field,omitempty"`
	Since string `json:"since,omitempty"`
	Label string `json:"label,omitempty"`
}

// Whose narrows a report to what these people have and what is with these teams.
type Whose struct {
	Users []int64
	Teams []int64
}

// Answer is a report's figures: a row for each group, with the groups inside it where there
// are two, each with its figure across where there is a field across; and the totals. Hidden
// names the fields the report reads that the reader may not see: then nothing else is given.
type Answer struct {
	Object string `json:"object"`
	// Lists is the object whose records are the rows, and Noun what one and several are called.
	Lists   string    `json:"lists"`
	Noun    [2]string `json:"noun"`
	Count   int64     `json:"count"`
	Levels  []Level   `json:"levels"`
	Across  *Level    `json:"across,omitempty"`
	Columns []Key     `json:"columns,omitempty"`
	Values  []Figure  `json:"values"`
	Rows    []*Bucket `json:"rows"`
	Totals  *Cell     `json:"totals"`
	// Down are the totals of each column across.
	Down   []*Cell  `json:"down,omitempty"`
	Hidden []string `json:"hidden,omitempty"`
	// Apart are the totals of the open, won and lost stages each alone, where the rows are stages
	// of more than one of them: one total over all would add what is won to what may yet be.
	Apart []*Part `json:"apart,omitempty"`
	// Unseen names the fields of figures and columns hidden from the reader, which are left out.
	Unseen  []string `json:"unseen,omitempty"`
	Sampled bool     `json:"sampled,omitempty"`
}

// Level is what one grouping is: its field's label, the kind of value, and for a day how it
// is cut.
type Level struct {
	Field string `json:"field"`
	Label string `json:"label"`
	Kind  string `json:"kind"`
	By    string `json:"by,omitempty"`
}

// Figure is what one measure is: its words, and whether it is a number, money, a percent, a
// length of time in minutes, or a day.
type Figure struct {
	Label string `json:"label"`
	Kind  string `json:"kind"`
	Fn    string `json:"fn"`
	Field string `json:"field,omitempty"`
	// Hours is "business" where a length of time is counted in business hours only.
	Hours string `json:"hours,omitempty"`
}

// Key is one group's value and what it reads as. Tone is a stage's category or a picklist
// value's meaning, and Color a picklist value's own: what a chart colours it by.
type Key struct {
	Value any    `json:"value"`
	Label string `json:"label"`
	Tone  string `json:"tone,omitempty"`
	Color string `json:"color,omitempty"`
}

// Part is the total of the stages of one kind: open, won or lost.
type Part struct {
	Tone string `json:"tone"`
	Cell
}

type Cell struct {
	Count  int64 `json:"count"`
	Values []any `json:"values"`
	// Of is, for each average, how many of the records had a value to average where that is
	// fewer than Count (a case not answered has no time to its first reply); absent when none is.
	Of   []any `json:"of,omitempty"`
	figs []fig
}

// work sets a cell's figures from what was added up.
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
	Cells    []*Cell   `json:"cells,omitempty"` // one for each column across; nil where there is none
	Children []*Bucket `json:"children,omitempty"`
	byKey    map[any]*Bucket
	across   map[any]*Cell
}

// fig is a measure being added up: a and b are what its function sums (an average's sum and
// how many), v the least or the most so far.
type fig struct {
	a, b float64
	v    any
}

const (
	reportGroups = 5000
	sampleOf     = 2000
)

// ratingField is a case's rating, whose Good and Bad are drawn as what they mean.
const ratingField = 1719

var ages = []string{"Today", "1 to 3 days", "4 to 7 days", "8 to 30 days", "Over 30 days"}

// plan is a report made ready: the object whose records are its rows, how each name it uses
// is written for that object, and which of them are hidden from the reader.
type plan struct {
	e     *Engine
	c     *Catalog
	v     *Viewer
	def   *Report
	asked *Object // the object the report is of
	root  *Object // the object whose records are its rows
	down  *Field  // down: the rows' lookup to the object asked for
	up    *Field  // up: the lookup followed
	stays *Field  // history: the stage whose stays are joined
	// listing: the records are asked for, not their figures: each once, however many stays it has.
	listing bool
	at      []*At
	hidden  []string // what decides its records, hidden from the reader: then nothing is given
	unseen  []string // its figures' and columns' fields hidden from the reader, left out
}

// At is one group's value, to read the rows behind it; nil in a list is any value.
type At struct {
	Value any `json:"value"`
}

// grouping is one field grouped by, in a statement.
type grouping struct {
	expr, label string
	f           *Field
	by          string
	kind        string
}

func (e *Engine) Ready(c *Catalog, v *Viewer, def *Report) (*plan, error) {
	o, err := c.Object(def.Object)
	if err != nil {
		return nil, err
	}
	if o.Kind != "record" && o.Kind != "detail" && o.Kind != "talk" {
		return nil, Refuse(400, "A report is of an object with records, like opportunity: %s is none.", o.Name)
	}
	p := &plan{e: e, c: c, v: v, def: def, asked: o, root: o}
	switch child, lookup, down := strings.Cut(def.With, "."); {
	case def.With == "":
	case def.With == "history":
		if p.stays = StageOf(o); p.stays == nil {
			return nil, Refuse(400, "%s have no stage, so no time in each.", o.Plural)
		}
	case down:
		x := c.ByName[child]
		if x == nil || x.RemovedAt != "" || !x.Stored() || x.byName[lookup] == nil || !slices.Contains(c.family(x.byName[lookup].lookupOr()), o) {
			return nil, Refuse(400, "%s is no lookup to %s.", def.With, strings.ToLower(o.Plural))
		}
		p.root, p.down = x, x.byName[lookup]
	default:
		f := o.byName[def.With]
		if f == nil || f.Target == nil || f.Type == "stage" {
			return nil, Refuse(400, "%s have no lookup called %s.", o.Plural, def.With)
		}
		p.up = f
	}
	for _, x := range []*Object{p.asked, p.root} {
		if !e.readable(c, v, x) {
			return nil, Refuse(403, "%s aren’t yours to see.", x.Plural)
		}
	}
	if len(def.Rows) > 2 {
		return nil, Refuse(400, "A report's rows are grouped by two fields at most.")
	}
	// A funnel counts each record in every stage up to the furthest it reached: its table and the
	// records behind each step are read the same way.
	if st := StageOf(p.root); def.Chart == "funnel" && st != nil && p.down == nil && p.stays == nil && len(def.Rows) == 1 && def.Rows[0].Field == st.Name && def.Across == nil {
		def.Rows = []By{{Field: st.Name, By: "reached"}}
		for _, m := range def.Values {
			if m.Fn != "count" && m.Fn != "sum" {
				return nil, Refuse(400, "A funnel counts or adds up what reached each stage: it has no %s.", m.Fn)
			}
		}
	}
	if len(def.Values) > 6 || len(def.Columns) > 40 {
		return nil, Refuse(400, "A report has 6 figures and 40 columns at most.")
	}
	// What decides which records and how they group is read whole or not at all; a figure or a
	// column of a field hidden from the reader is left out, and the rest is answered.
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
	for _, f := range def.Filters {
		names = append(names, f.Field)
	}
	for _, by := range def.Rows {
		names = append(names, by.Field)
	}
	if def.Across != nil {
		names = append(names, def.Across.Field)
	}
	for _, m := range def.Values {
		if !slices.Contains([]string{"count", "sum", "avg", "min", "max", "share"}, m.Fn) {
			return nil, Refuse(400, "%q is not a figure: use count, sum, avg, min, max or share.", m.Fn)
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
			// A figure with words of its own is left out by them: "Weighted", as everywhere else.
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

func (f *Field) lookupOr() *Object {
	if f.Target == nil {
		return &Object{}
	}
	return f.Target
}

// written is a name of the report's as the rows' object writes it, and whether it is one of
// the stays in a stage.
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
		// A record's stage is its own: its category and place are no second object.
		return name, false, nil
	case dotted && (p.up == nil || head != p.up.Name || strings.Contains(rest, ".")):
		return "", false, Refuse(400, "%s is not a field of %s or of the one object beside them.", name, strings.ToLower(p.asked.Plural))
	}
	return name, false, nil
}

var stay = map[string]*Field{
	"stage":      {Name: "stage", Label: "Stage", Type: "stage"},
	"days":       {Name: "days", Label: "Time in stage", Type: "number"},
	"entered_at": {Name: "entered_at", Label: "Entered", Type: "datetime"},
}

// fields are the fields a name goes through: the lookups on its way and the one it ends at.
func (p *plan) fields(name string) ([]*Field, error) {
	path, history, err := p.written(name)
	if err != nil {
		return nil, err
	}
	if history {
		if stay[path] == nil {
			return nil, Refuse(400, "A stay in a stage has its stage, days and entered_at, not %s.", path)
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
			said := fmt.Sprintf("%s have no field called %s.", o.Plural, part)
			for _, g := range p.c.gone {
				if g.Name == part && (g.Object == o || g.Object == o.base) {
					said = g.Label + " was removed, and this report reads it."
				}
			}
			return nil, &Error{Status: 400, Fields: []FieldError{{name, said}}}
		case !last && f.Target == nil:
			return nil, Refuse(400, "%s is not a lookup, so nothing follows it in %s.", f.Label, name)
		}
		if fields = append(fields, f); f.Target != nil {
			o = f.Target
		}
	}
	return fields, nil
}

// path is a name of the report's in a statement: where its value is, and its field.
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

// query is the report as the builder takes it: its filters, written for the rows' object.
func (p *plan) query() (Query, error) {
	q := Query{Object: p.root.Name, report: p}
	for _, f := range p.def.Filters {
		path, history, err := p.written(f.Field)
		if err != nil {
			return q, err
		}
		if history {
			return q, Refuse(400, "A report is filtered by its records' fields, not by %s.", f.Field)
		}
		q.Filters = append(q.Filters, Filter{path, f.Op, f.Value})
	}
	return q, nil
}

// narrow adds to a statement what only a report asks: that a row has the record it belongs
// beside, each stay in a stage, whose records they are, the newest only, and one group's rows.
func (p *plan) narrow(s *Select) error {
	owner := s.root
	if p.down != nil {
		owner = s.follow(s.root, p.down)
		s.Where = append(s.Where, owner.rec+".id IS NOT NULL")
	}
	stays := ""
	if p.stays != nil {
		// Each stay: the stage a record was made in (its first change's old value, or where it
		// is if it never moved), then every change, each until the next.
		stays = fmt.Sprintf(`(SELECT rec, stage, at, lead(at) OVER (PARTITION BY rec ORDER BY at, n) AS until FROM (
			SELECT hr.id AS rec, 0 AS n, hr.created_at AS at, coalesce((SELECT h.old_value FROM field_history h WHERE h.record_id = hr.id AND +h.field_id = %[1]d
				ORDER BY h.changed_at, h.id LIMIT 1), ht.%[2]s) AS stage FROM record hr JOIN %[3]s ht ON ht.id = hr.id WHERE hr.object_id = %[4]d AND hr.deleted_at IS NULL
			UNION ALL SELECT h.record_id, h.id, h.changed_at, h.new_value FROM field_history h WHERE h.field_id = %[1]d)) sh`,
			p.stays.ID, Ident(p.stays.Column), Ident(p.root.Table), p.root.ID)
		if !p.listing {
			// A stage that ends the path (won, lost, closed) is where a record stopped, not one it
			// passed through: it has no stay to time.
			ends := []int64{0}
			for _, pl := range p.c.Pipelines {
				for _, st := range pl.Stages {
					if st.Category == "won" || st.Category == "lost" || st.Category == "closed" {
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
			return Refuse(400, "A group's value is one value: text, a number, true or false, or none.")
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

// group is a field grouped by, in a statement: what the rows are grouped on and what each
// group reads as, where its value alone does not say.
func (p *plan) group(s *Select, by By) (*grouping, error) {
	x, f, err := p.path(s, by.Field)
	if err != nil {
		return nil, err
	}
	g := &grouping{expr: x, f: f, by: by.By, kind: f.As()}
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
		// The day is worked out once a row, as d, however often its cut reads it.
		of := func(cut string) string { return "(SELECT " + cut + " FROM (SELECT " + day + " AS d))" }
		expr, ok := map[string]string{
			"day": day, "": "substr(" + day + ", 1, 7)", "month": "substr(" + day + ", 1, 7)", "year": "substr(" + day + ", 1, 4)",
			"week":    of("date(d, '-' || strftime('%w', d) || ' days')"),
			"quarter": of("substr(d, 1, 4) || '-Q' || ((CAST(substr(d, 6, 2) AS INTEGER) + 2) / 3)"),
			"age":     of("CASE WHEN d IS NULL THEN NULL WHEN julianday(:today) - julianday(d) < 1 THEN 0 WHEN julianday(:today) - julianday(d) < 4 THEN 1 WHEN julianday(:today) - julianday(d) < 8 THEN 2 WHEN julianday(:today) - julianday(d) < 31 THEN 3 ELSE 4 END"),
		}[by.By]
		if !ok {
			return nil, Refuse(400, "A day is grouped by day, week, month, quarter, year or age, not by %s.", by.By)
		}
		g.expr, g.kind, g.by = expr, "date", cmp.Or(by.By, "month")
	case as == "long_text" || as == "rich_text":
		return nil, Refuse(400, "%s is too long a text to group by.", f.Label)
	case f.Target != nil:
		// By the record a lookup points at, as far as the reader may read it: what they may
		// not is one group with no name.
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

// passed are the stages of the rows' object a record can pass through on its way, each pipeline's
// in its order: every stage but those where a record is lost or closed.
func (p *plan) passed() [][]*Stage {
	var out [][]*Stage
	for _, pl := range p.c.Pipelines {
		if pl.Object != p.root.Name {
			continue
		}
		var on []*Stage
		for _, st := range pl.Stages {
			if st.Active && st.Category != "lost" && st.Category != "closed" {
				on = append(on, st)
			}
		}
		out = append(out, on)
	}
	return out
}

// onFrom are a stage and those after it on its pipeline's way: what a record that reached it has.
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

// furthest is the furthest stage a record reached on its way, from its stage now and every
// stage its history names; one made where it was lost, with no history, reached the first.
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

// reach turns a funnel's groups, each the records whose furthest stage it is, into each stage's
// records that reached it: those whose furthest is it or a stage after it on its way.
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

// localDay is the day, in the company's time zone, of a time kept as UTC text, worked out by
// SQLite itself: for each stretch between two changes of the clock, the time shifted by that
// stretch's hours. Thirty years back and five on; a time outside them is asked of the formula
// language's own function, which is right for any time and slower.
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

// measure is a figure in a statement: the one or two sums it is worked out from.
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
	numeric, day := as == "number" || as == "currency" || as == "percent", as == "date" || as == "datetime"
	// "Average amount", and "Average ARR": a word is lowered, never an acronym.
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
			return "", "", fig, Refuse(400, "The time from %s to %s is averaged, or its least or most taken, and both are days.", since.Label, f.Label)
		}
		x, numeric, fig.Kind = "(julianday("+x+") - julianday("+from+")) * 1440.0", true, "duration"
		label = words + "time to " + lowered(f.Label)
	} else if f.Unit == "business_minutes" {
		fig.Kind, fig.Hours = "duration", "business"
	} else if f == stay["days"] {
		// A stay's days are a length of time like any other: in minutes, so it is written as one.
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
			return "", "", fig, Refuse(400, "%s is neither a number nor a day, so it has no least or most.", f.Label)
		}
		return m.Fn + "(" + x + ")", "NULL", fig, nil
	}
	if !numeric {
		return "", "", fig, Refuse(400, "%s is not a number, so it has no %s.", f.Label, map[string]string{"sum": "sum", "avg": "average"}[m.Fn])
	}
	if m.Fn == "avg" {
		return "sum(" + x + ")", "count(" + x + ")", fig, nil
	}
	return "sum(" + x + ")", "NULL", fig, nil
}

// Report answers a report's figures, for the viewer: grouped and totalled over the records
// they may read, and with nothing at all where it reads a field hidden from them.
func (e *Engine) Report(ctx context.Context, v *Viewer, def Report) (_ *Answer, err error) {
	c := e.Catalog()
	p, err := e.Ready(c, v, &def)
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
			return Refuse(400, "That makes over %d groups. Group by something with fewer values, or add a filter.", reportGroups)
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
		// The row adds to the whole, to its group and to the group inside that, and in each to
		// its column across.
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
	// The groups in their own order, each with what it reads as; then the figures worked out.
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
	if def.Sort == "-group" {
		slices.Reverse(total.Children)
	}
	if by := def.Sort; (by == "value" || by == "-value") && groups[0] != nil {
		figure := func(b *Bucket) float64 {
			if len(b.Values) == 0 {
				return float64(b.Count)
			}
			f, _ := number(b.Values[0])
			return f
		}
		slices.SortStableFunc(total.Children, func(a, b *Bucket) int {
			if by == "value" {
				return cmp.Compare(figure(a), figure(b))
			}
			return cmp.Compare(figure(b), figure(a))
		})
	}
	out.Count, out.Totals, out.Down = total.Count, &Cell{Count: total.Count, Values: total.Values, Of: total.Of}, total.Cells
	if groups[0] != nil && groups[0].kind == "stage" && groups[0].by != "reached" {
		out.Apart = byKind(out.Values, total.Children)
	}
	if out.Rows = total.Children; out.Rows == nil {
		out.Rows = []*Bucket{}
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

// byKind are the totals of stages by their kind, where there is more than one kind among them
// and one of them ends the path.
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

// text is a value as a map can key it and JSON carries it: bytes as text.
func text(v any) any {
	if b, ok := v.([]byte); ok {
		return string(b)
	}
	return v
}

// reportSQL is the statement for a report's figures: a row for each group there is.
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
		l := Level{Field: b.Field, Label: g.f.Label, Kind: g.kind, By: g.by}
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
		// The + keeps an index on the field out of the grouping: read in the index's order, every
		// row would be fetched on its own, which is slower than reading them all as they lie.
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

// worked are a group's figures from what was added up: money and whole numbers whole, an
// average to two places, nothing where there was nothing to work from.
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

// key is a group's value with what it reads as.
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
		if g.f.Name == "forecast_category" && value == "closed" {
			k.Tone = "won"
		}
		if g.f.ID == ratingField {
			k.Tone = strings.ToLower(fmt.Sprint(value))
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

// sort puts a grouping's keys in their own order: stages as their pipelines have them, a
// picklist's values as it lists them, days and numbers as they come, anything else by what
// it reads as; blank last.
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

// ReportRows is a page of the records behind a report, or behind one of its groups: at is a
// value for each grouping in turn, the rows' two and then the one across, nil for any.
func (e *Engine) ReportRows(ctx context.Context, v *Viewer, def Report, at []*At, sort []string, after string, limit int) (*Page, error) {
	c := e.Catalog()
	p, err := e.Ready(c, v, &def)
	if err != nil {
		return nil, err
	}
	if len(p.hidden) > 0 {
		return nil, Refuse(403, "%s is hidden from you, and this report reads it.", strings.Join(p.hidden, ", "))
	}
	p.at, p.listing = at, true
	q, err := p.query()
	if err != nil {
		return nil, err
	}
	// Each column as the report names it and as the rows' object writes it.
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
	// Whether each record is over goes with it, so a closed deal's day is never read as late.
	if p.root.Field("is_closed") != nil {
		q.Fields = append(q.Fields, "is_closed")
	}
	for _, name := range sort {
		path, history, err := p.written(strings.TrimPrefix(name, "-"))
		if err != nil || history {
			return nil, cmp.Or[error](err, Refuse(400, "Rows are sorted by their records' fields."))
		}
		q.Sort = append(q.Sort, name[:len(name)-len(strings.TrimPrefix(name, "-"))]+path)
	}
	q.After, q.Limit = after, limit
	page, err := e.ListIn(ctx, e.db, c, v, q)
	if err != nil {
		return nil, err
	}
	// A row is given by the report's own names, with the object it is a record of.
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
