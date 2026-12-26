package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/llocal-app/crm/base/i18n"
)

type Query struct {
	Object  string
	Fields  []string
	Filters []Filter
	Scope   string
	Words   string
	Sort    []string
	After   string
	// Skip passes over so many before the page begins, for whoever counts from the start.
	Skip  int
	Limit int
	// Long takes a Limit of up to Longest, for what the app reads whole: page after page asks all of it again each time.
	Long   bool
	Bin    bool
	Change bool
	Tag    string

	ID   int64
	Free bool
	// Every lists what is set aside too.
	Every  bool
	any    bool
	acts   bool
	total  bool
	whole  bool
	Busy   bool
	Crew   []int64
	report *plan
	to     Act
}

func (q *Query) act() Act {
	if q.Change {
		return ToChange
	}
	return cmp.Or(q.to, ToRead)
}

const Longest = 20_000

type Page struct {
	Records []map[string]any `json:"records"`
	Next    string           `json:"next,omitempty"`
}

type Select struct {
	e      *Engine
	c      *Catalog
	v      *Viewer
	free   bool
	root   *node
	nodes  map[string]*node
	joins  []string
	Where  []string
	args   []any
	subs   int
	conds  int
	search bool
	page   string
	prefix string
	object int
	narrow bool
	hint   string
	busy   bool
	alone  bool
	// Kept is what a scope read to say who may see what, once for the statement, so every part of it goes by the same.
	Kept any
}

type node struct {
	o        *Object
	rec, tbl string
	joined   bool
	path     string
}

type column struct {
	key, expr string
	f         *Field
	object    bool
	may       bool
}

var (
	sinceField = &Field{Name: "waiting_since", Label: "Waiting since", Type: "datetime"}
	idField    = &Field{Name: "id", Label: "Id", Type: "number"}
	nameField  = &Field{Name: "name", Label: "Name", Type: "text"}

	positionField = &Field{Name: "position", Label: "Position", Type: "number"}
	blankField    = &Field{Name: "blank", Label: "Blank", Type: "number"}
)

func (e *Engine) Select(c *Catalog, v *Viewer, o *Object, free bool) *Select {
	s := &Select{e: e, c: c, v: v, free: free, nodes: map[string]*node{}}
	s.root = &node{o: o, rec: "r", tbl: "t"}
	if o.unregistered() {
		s.root.tbl, s.root.joined = "r", true
	}
	return s
}

func (o *Object) unregistered() bool { return o.Kind == "kit" || o.Kind == "talk" }

func (s *Select) Arg(v any) string {
	name := fmt.Sprintf("%s%d", cmp.Or(s.prefix, "a"), len(s.args)+1)
	s.args = append(s.args, sql.Named(name, v))
	return ":" + name
}

func (s *Select) SQL(selects, tail string) (string, []any) {
	from := "record r" + s.hint
	if s.root.o.unregistered() {
		from = Ident(s.root.o.Table) + " r"
	}
	switch {
	case s.search:
		from = "search JOIN " + from + " ON r.id = search.rowid"
	case s.page != "":
		from = "(" + s.page + ") page JOIN " + from + " ON r.id = page.id"
	}
	if s.alone {
		from = Ident(s.root.o.Table) + " t"
	} else if s.root.joined && !s.root.o.unregistered() {
		from += " JOIN " + Ident(s.root.o.Table) + " t ON t.id = r.id"
	}
	return "SELECT " + selects + " FROM " + from + " " + strings.Join(s.joins, " ") + " WHERE " + strings.Join(s.Where, " AND ") + tail,
		append(s.args, s.e.Params(s.c, s.v)...)
}

var ofRegistry = regexp.MustCompile(`\br\.`)

// unregister has the object's own table answer a count by itself, by an index of its own where one holds all that is asked,
// if nothing asks more of the registry than what is in the bin.
func (s *Select) unregister(selects string) {
	at, o := s.object, s.root.o
	if !s.root.joined || s.search || s.page != "" || !o.Stored() || o.base != nil || len(s.Where) < at+2 || s.Where[at+1] != "r.deleted_at IS NULL" || s.asksRegistry() {
		return
	} else if ofRegistry.MatchString(selects + strings.Join(s.joins, " ")) {
		s.Where[at] = "+" + s.Where[at]
		return
	}
	s.alone, s.Where = true, slices.Concat(s.Where[:at], []string{"t.id NOT IN (SELECT id FROM record WHERE deleted_at IS NOT NULL)"}, s.Where[at+2:])
}

// asksRegistry is whether a condition beside which object it is, and that it isn't in the bin, is on the registry, whose indexes then find it.
func (s *Select) asksRegistry() bool {
	return s.narrow || ofRegistry.MatchString(strings.Join(slices.Concat(s.Where[:s.object], s.Where[min(s.object+2, len(s.Where)):]), " "))
}

func (s *Select) column(n *node, f *Field) string {
	if f.Object.Name == "record" {
		return n.rec + "." + Ident(f.Column)
	}
	if !n.joined {
		n.joined = true
		if n != s.root {
			s.joins = append(s.joins, fmt.Sprintf("LEFT JOIN %s %s ON %[2]s.id = %[3]s.id", Ident(n.o.Table), n.tbl, n.rec))
		}
	}
	x := n.tbl + "." + Ident(f.Column)
	if gone := s.absent(n, f); gone != "" {
		return "CASE WHEN " + gone + " THEN NULL ELSE " + x + " END"
	}
	return x
}

func (s *Select) lacks(n *node, f *Field) bool {
	return f.Object != nil && f.Column != "" && s.absent(n, f) != ""
}

func (s *Select) absent(n *node, f *Field) string {
	when := s.e.traits[n.o.Name].Absent
	if when == nil || f.Object.Name == "record" {
		return ""
	}
	return when(f, func(path string) string {
		was, m, parts := s.free, n, strings.Split(path, ".")
		s.free = true
		defer func() { s.free = was }()
		for _, p := range parts[:len(parts)-1] {
			m = s.follow(m, m.o.byName[p])
		}
		return s.column(m, m.o.byName[parts[len(parts)-1]])
	})
}

// found is whether a query of a field's own tables finds the record: never, where the record has no such field.
func (s *Select) found(n *node, f *Field, in, query string) string {
	at := n.rec
	if n.joined {
		// Of the same table as what stands beside it in an OR, whose arms SQLite then answers each by an index.
		at = n.tbl
	}
	x, gone := fmt.Sprintf("%s.id %s (%s)", at, in, query), s.absent(n, f)
	switch {
	case gone == "":
		return x
	case in == "IN":
		return "(" + x + " AND (" + gone + ") IS NOT TRUE)"
	}
	return "(" + x + " OR (" + gone + ") IS TRUE)"
}

// present leaves out the rows of a past whose record has no such field, of the fields asked for or of any.
func (e *Engine) present(c *Catalog, o *Object, record, field string, asked ...int64) string {
	s, arms := e.Select(c, nil, o, true), ""
	var some []int64
	for _, f := range o.Fields {
		if len(asked) > 0 && !slices.Contains(asked, f.ID) {
			continue
		}
		if gone := s.absent(s.root, f); gone != "" {
			arms, some = arms+fmt.Sprintf(" WHEN %d THEN %s", f.ID, gone), append(some, f.ID)
		}
	}
	if arms == "" {
		return ""
	}
	s.Where = []string{"r.id = " + record, "CASE " + field + arms + " END"}
	query, _ := s.SQL("1", "")
	return fmt.Sprintf(" AND (%s NOT IN (%s) OR NOT EXISTS (%s))", field, Ints(some), query)
}

func (s *Select) Col(field string) string { return s.column(s.root, s.root.o.byName[field]) }

func (s *Select) value(n *node, f *Field) string {
	switch {
	case f.IsName && !n.o.unregistered():
		return n.rec + ".name"
	case f.bond != nil && f.Name == f.bond.Stands:
		return s.stands(f.bond, n.rec)
	case f.bond != nil:
		return s.waits(f.bond, n.rec)
	case f.Type != "formula":
		return s.column(n, f)
	case f.parsed == nil:
		return "NULL"
	}
	was := s.free
	s.free = true
	defer func() { s.free = was }()
	whole, read := f.Custom && s.e.traits[n.o.Name].Whole, f.parsed.SQL
	if whole {
		read = f.parsed.Whole
	}
	x, err := read(func(ref Ref) string {
		m := n
		for _, p := range ref.Path {
			m = s.follow(m, m.o.byName[p])
		}
		if ref.Field == "id" {
			return m.rec + ".id"
		}
		to := m.o.byName[ref.Field]
		if whole && to.Rollup != nil && to.Rollup.Fn == "count" {
			return "coalesce(" + s.column(m, to) + ", 0)"
		}
		return to.plain(s.column(m, to))
	})
	// In SQL a formula's yes or no may come out as NULL, which is no, and its text as '', which is blank.
	switch {
	case err != nil:
		return "NULL"
	case f.FormulaType == "currency":
		x = fmt.Sprintf("CAST(round((%s) * %d) AS INTEGER)", x, int64(math.Pow10(s.c.Company.Digits)))
	case f.FormulaType == "percent":
		x = "((" + x + ") * 100.0)"
	case f.FormulaType == "checkbox":
		x = "coalesce(" + x + ", 0)"
	case f.FormulaType == "text":
		x = "nullif(" + x + ", '')"
	}
	if gone := s.absent(n, f); gone != "" {
		return "CASE WHEN " + gone + " THEN NULL ELSE " + x + " END"
	}
	return x
}

func (s *Select) follow(n *node, f *Field) *node {
	key := fmt.Sprintf("%v:%s%s.", s.free, n.path, f.Name)
	if m := s.nodes[key]; m != nil {
		return m
	}
	// Reading the column may join a record too, which takes the next name.
	at := s.column(n, f)
	a := fmt.Sprintf("j%d", len(s.nodes)+1)
	m := &node{o: f.Target, rec: a, tbl: a + "t", path: n.path + f.Name + "."}
	on := fmt.Sprintf("LEFT JOIN record %s ON %[1]s.id = %s AND %[1]s.deleted_at IS NULL", a, at)
	if f.Target.Kind == "kit" {
		m.tbl, m.joined = a, true
		on = fmt.Sprintf("LEFT JOIN %s %s ON %[2]s.id = %s", Ident(f.Target.Table), a, at)
	} else if t := s.Test(f.Target, a, false); t != "" {
		on += " AND " + t
	}
	s.joins, s.nodes[key] = append(s.joins, on), m
	return m
}

func (s *Select) path(p string) (string, *Field, error) {
	n, f, x, err := s.find(p)
	if err == nil && s.guarded(f) {
		x = s.shown(n, f)
	}
	return x, f, err
}

func (s *Select) shown(n *node, f *Field) string {
	if s.guarded(f) {
		return s.follow(n, f).rec + ".id"
	}
	return s.value(n, f)
}

func (s *Select) find(p string) (*node, *Field, string, error) {
	n := s.root
	parts := strings.Split(p, ".")
	for i, name := range parts {
		f := n.o.byName[name]
		if f == nil && n.o.Stored() {
			if f, x := s.beside(n.rec, strings.Join(parts[i:], ".")); f != nil {
				return n, f, x, nil
			}
		}
		last := i == len(parts)-1
		switch {
		case last && name == "id":
			return n, idField, n.rec + ".id", nil
		case last && name == "name" && f == nil && !n.o.unregistered():
			if n.o.name != nil && !s.free && s.e.Access.Field(s.v, n.o.name) == "hidden" {
				return n, nameField, "NULL", nil
			}
			return n, nameField, n.rec + ".name", nil
		case f == nil || !s.free && s.e.Access.Field(s.v, f) == "hidden":
			return nil, nil, "", Refusing(400, i18n.T("field.none", "{plural} have no field called {name}.", "plural", n.o.Plural, "name", name))
		case last:
			return n, f, s.value(n, f), nil
		case f.Of != nil && i == len(parts)-2 && parts[i+1] == "name":
			return n, namesField, s.names(s.column(n, f), f), nil
		case f.As() == "picklist" && i == len(parts)-2 && parts[i+1] == "position":
			return n, positionField, s.position(n, f), nil
		case i == len(parts)-2 && parts[i+1] == "blank":
			return n, blankField, "(" + s.shown(n, f) + " IS NULL)", nil
		case f.Target == nil:
			return nil, nil, "", Refusing(400, i18n.T("query.not_lookup", "{field} is not a lookup, so nothing follows it in {path}.", "field", f.Label, "path", p))
		case i == 2:
			return nil, nil, "", Refusing(400, i18n.T("query.too_deep", "{path} goes through more than two lookups.", "path", p))
		}
		n = s.follow(n, f)
	}
	return nil, nil, "", Refusing(400, i18n.T("query.name_field", "Name a field."))
}

func owned(rec string, r Reach) string {
	var parts []string
	if len(r.Users) > 0 {
		parts = append(parts, fmt.Sprintf("%s.owner_id IN (%s)", rec, Ints(r.Users)))
	}
	if len(r.Teams) > 0 {
		parts = append(parts, fmt.Sprintf("%s.owner_team_id IN (%s)", rec, Ints(r.Teams)))
	}
	if len(parts) == 0 {
		return "0"
	}
	return "(" + strings.Join(parts, " OR ") + ")"
}

func (s *Select) Test(o *Object, rec string, change bool) string {
	if change {
		return s.Allows(o, rec, ToChange)
	}
	return s.Allows(o, rec, ToRead)
}

func (s *Select) private(o *Object, rec string) string {
	flag := s.e.traits[o.Name].Private
	if flag == "" || s.free || s.busy || s.v != nil && s.v.Admin {
		return ""
	}
	return fmt.Sprintf("(%s.owner_id IS %d OR NOT EXISTS (SELECT 1 FROM %s pe WHERE pe.id = %[1]s.id AND pe.%[4]s = 1))", rec, s.v.Self(), Ident(o.Table), Ident(flag))
}

func (s *Select) reached(o *Object, rec string, act Act) string {
	if s.free || o.Kind == "kit" {
		return ""
	}
	if o.Kind == "base" {
		var open []int64
		var some []string
		every := true
		for _, x := range s.c.family(o) {
			switch t := s.Allows(x, rec, act); t {
			case "":
				open = append(open, x.ID)
			case "0":
				every = false
			default:
				every = false
				some = append(some, fmt.Sprintf("(%s.object_id = %d AND %s)", rec, x.ID, t))
			}
		}
		if every {
			return ""
		}
		if len(open) > 0 {
			some = append(some, fmt.Sprintf("%s.object_id IN (%s)", rec, Ints(open)))
		}
		if len(some) == 0 {
			return "0"
		}
		return "(" + strings.Join(some, " OR ") + ")"
	}
	var reach Reach
	if o.Kind == "record" {
		if reach = s.e.Access.Reach(s.v, o, act != ToRead); reach.All {
			return ""
		} else if reach.None() {
			return "0"
		}
	}
	if o.parent == nil {
		return owned(rec, reach)
	}
	s.subs++
	child, parent := fmt.Sprintf("c%d", s.subs), fmt.Sprintf("p%d", s.subs)
	theirs := s.Test(o.parent.Target, parent, act != ToRead)
	if o.Kind == "detail" && theirs == "" {
		return ""
	}
	link := fmt.Sprintf("SELECT 1 FROM %[1]s %[2]s JOIN record %[3]s ON %[3]s.id = %[2]s.%[4]s AND %[3]s.deleted_at IS NULL WHERE %[2]s.id = %[5]s.id",
		Ident(o.Table), child, parent, Ident(o.parent.Column), rec)
	has := "EXISTS (" + link + ")"
	if theirs != "" {
		has = "EXISTS (" + link + " AND " + theirs + ")"
	}
	if o.Kind == "detail" {
		return has
	}
	return fmt.Sprintf("(%s OR (%s AND NOT EXISTS (%s)))", has, owned(rec, reach), link)
}

func (s *Select) restrict(q *Query) {
	o := s.root.o
	s.busy = q.Busy
	if o.Kind == "kit" {
		s.Where = append(s.Where, cmp.Or(map[string]string{"stage": "1"}[o.Name], s.e.traits[o.Name].Pick, "r.gone_at IS NULL"))
		if o.Name != "user" {
			return
		}
		if found := s.finds("r"); found != "" {
			s.Where = append(s.Where, found)
		}
		return
	}
	if o.Kind == "talk" {
		s.joins = append(s.joins, "JOIN conversation cv ON cv.id = r.conversation_id")
		s.Where = append(s.Where, "("+s.heard("cv", "r")+") IS 1")
		return
	}
	if became := s.c.ByName[s.e.traits[o.Name].Became]; q.report != nil && became != nil && !q.Bin && !q.any {
		s.object = len(s.Where)
		arm := func(x *Object, more string) string {
			t := s.Test(x, "r", q.Change)
			if s.free || t == "" {
				t = "1"
			}
			return fmt.Sprintf("r.object_id = %d AND %s%s", x.ID, t, more)
		}
		s.Where = append(s.Where, "r.deleted_at IS NULL", "("+arm(o, "")+" OR "+arm(became, " AND "+s.column(s.root, o.over)+" IS NOT NULL")+")")
		return
	}
	var ids []int64
	for _, x := range s.c.family(o) {
		ids = append(ids, x.ID)
	}
	object := fmt.Sprintf("r.object_id = %d", ids[0])
	if len(ids) != 1 {
		object = fmt.Sprintf("r.object_id IN (%s)", Ints(ids))
	}
	switch {
	case o.Name == "record":
		object = "1"
	case q.total:
		// What is read whole starts from its narrowest index, and what SQLite knows of the registry is an average over every object.
		object = fmt.Sprintf("likelihood(%s, 0.25)", object)
	}
	s.object = len(s.Where)
	switch {
	case q.Bin:
		s.Where = append(s.Where, object, "r.deleted_at IS NOT NULL", "r.deleted_with_id IS NULL")
	case q.any:
		s.Where = append(s.Where, object)
	default:
		s.Where = append(s.Where, object, "r.deleted_at IS NULL")
	}
	if s.free {
		return
	}
	reach := Reach{All: true}
	if o.Kind == "record" && o.parent == nil && !q.Bin && !q.any && s.e.scoped[o.Name] == nil {
		reach = s.e.Access.Reach(s.v, o, q.Change)
	}
	switch {
	case reach.None():
		s.Where = append(s.Where, "0")
	case !reach.All:
		// Two whole arms, which SQLite answers from both indexes: one arm with an OR inside it reads every record.
		var arms []string
		head := fmt.Sprintf("(r.object_id = %d AND r.deleted_at IS NULL AND ", o.ID)
		if len(reach.Users) > 0 {
			arms = append(arms, head+fmt.Sprintf("r.owner_id IS NOT NULL AND r.owner_id IN (%s))", Ints(reach.Users)))
		}
		if len(reach.Teams) > 0 {
			arms = append(arms, head+fmt.Sprintf("r.owner_team_id IS NOT NULL AND r.owner_team_id IN (%s))", Ints(reach.Teams)))
		}
		if s.narrow = true; q.total {
			// Beside the arms, the object's own test tempts SQLite to walk every record of it.
			s.Where = s.Where[:s.object]
		}
		s.Where = append(s.Where, "("+strings.Join(arms, " OR ")+")")
		if p := s.private(o, "r"); p != "" {
			s.Where = append(s.Where, p)
		}
	default:
		if t := s.Allows(o, "r", q.act()); t != "" && !(q.whole && s.e.scoped[o.Name] != nil && !s.e.forAll[o.Name]) {
			s.Where = append(s.Where, t)
		}
	}
	if !q.Bin && !q.any && !q.Every && q.ID == 0 {
		s.leaveAside(o, q)
	}
}

func (s *Select) leaveAside(o *Object, q *Query) {
	named := map[string]bool{}
	eachLeaf(q.Filters, func(f Filter) (Filter, error) { named[f.Field] = true; return f, nil })
	family := s.c.family(o)
	for _, x := range family {
		// Told by the row itself where it is read. The + keeps out an index of what is hardly ever set, which finds nearly every row.
		row, set := s.root.tbl, []string{}
		if len(family) > 1 {
			row = "a"
		}
		for _, path := range s.e.traits[x.Name].Aside {
			field, over, through := strings.Cut(path, ".")
			switch f := x.byName[field]; {
			case named[path] || through && !q.acts && aboutOne(q.Filters, field):
			case through:
				set = append(set, fmt.Sprintf("%s.%s IN (SELECT id FROM %s WHERE %s IS NOT NULL)", row, Ident(f.Column), Ident(f.Target.Table), Ident(f.Target.byName[over].Column)))
			default:
				set = append(set, fmt.Sprintf("+%s.%s IS NOT NULL", row, Ident(f.Column)))
			}
		}
		switch out := strings.Join(set, " OR "); {
		case out == "":
		case row == "a":
			s.Where = append(s.Where, fmt.Sprintf("NOT EXISTS (SELECT 1 FROM %s a WHERE a.id = r.id AND (%s))", Ident(x.Table), out))
		default:
			s.root.joined = true
			s.Where = append(s.Where, "("+out+") IS NOT TRUE")
		}
	}
}

// aboutOne says whether all that filters let through is of one record, which a field names. What is asked of one alone is asked of
// it even where it is set aside, but for what a flow would act on.
func aboutOne(filters []Filter, field string) bool {
	return slices.ContainsFunc(filters, func(f Filter) bool {
		if f.Op == "and" {
			in, err := f.within()
			return err == nil && aboutOne(in, field)
		}
		among, _ := f.Value.([]any)
		return f.Field == field && (f.Op == "=" || f.Op == "in" && len(among) == 1)
	})
}

type key struct {
	expr     string
	desc     bool
	nullable bool
}

func (s *Select) keys(q *Query) ([]key, error) {
	var keys []key
	for _, name := range q.Sort {
		p, desc := strings.CutPrefix(name, "-")
		x, f, err := s.path(p)
		if err != nil {
			return nil, err
		}
		if by := map[bool]string{true: ".position", false: ".name"}[f.Type == "stage"]; f.Target != nil || f.Of != nil {
			if x, _, err = s.path(p + by); err != nil {
				return nil, err
			}
		}
		if x != "r.id" {
			keys = append(keys, key{x, desc, x != "r.name" && x != `r."created_at"` && x != `r."updated_at"`})
		}
	}
	unordered := q.Long && slices.Equal(q.Sort, []string{"id"})
	if len(keys) == 0 && !unordered {
		switch {
		case q.Scope == "recent":
			keys = append(keys, key{"rv.viewed_at", true, false})
		case q.Scope == "worked":
			keys = append(keys, key{"rw.worked_at", true, false})
		case q.Scope == "waiting":
			keys = append(keys, key{fmt.Sprintf("(r.owner_id IS NOT %d)", s.me()), false, false}, key{"wt.since", false, false})
		case q.Bin:
			keys = append(keys, key{"r.deleted_at", true, false})
		case s.root.o.Kind == "talk":
			keys = append(keys, key{"r.occurred_at", true, false})
		case s.root.o.ranked() != nil:
			keys = append(keys, key{s.column(s.root, s.root.o.ranked()), false, true})
		case s.root.o.name != nil && (s.free || s.e.Access.Field(s.v, s.root.o.name) != "hidden") || s.root.o.Kind == "base":
			keys = append(keys, key{"r.name", false, false})
		}
	}
	// The + keeps the registry's indexes out where neither the order nor a filter is of the registry: they would only find every record of
	// the object. In the order of one column with an index SQLite then walks that, and stops at the page's end.
	id := "r.id"
	if unordered {
		// What is read whole is found first and put in order after.
		id = "+r.id"
	}
	if !s.asksRegistry() && (len(keys) > 0 || unordered) && !slices.ContainsFunc(keys, func(k key) bool { return ofRegistry.MatchString(k.expr) }) {
		s.Where[s.object] = "+" + s.Where[s.object]
		if len(keys) == 1 && strings.HasPrefix(keys[0].expr, "t.") && s.c.Ordered[strings.ReplaceAll(strings.Replace(keys[0].expr, "t.", s.root.o.Table+".", 1), `"`, "")] {
			id = "t.id"
		}
	}
	return append(keys, key{id, len(keys) > 0 && keys[len(keys)-1].desc, false}), nil
}

func (s *Select) after(keys []key, last []any) string {
	var arms []string
	for i, k := range keys {
		var parts []string
		for j, before := range keys[:i] {
			parts = append(parts, before.expr+" IS "+s.Arg(last[j]))
		}
		switch {
		case last[i] == nil && k.desc:
			continue
		case last[i] == nil:
			parts = append(parts, k.expr+" IS NOT NULL")
		case k.desc && k.nullable:
			parts = append(parts, "("+k.expr+" < "+s.Arg(last[i])+" OR "+k.expr+" IS NULL)")
		case k.desc:
			parts = append(parts, k.expr+" < "+s.Arg(last[i]))
		default:
			parts = append(parts, k.expr+" > "+s.Arg(last[i]))
		}
		arms = append(arms, "("+strings.Join(parts, " AND ")+")")
	}
	cond := "(" + strings.Join(arms, " OR ") + ")"
	if k := keys[0]; last[0] != nil && !k.desc {
		cond = k.expr + " >= " + s.Arg(last[0]) + " AND " + cond
	} else if last[0] != nil && !k.nullable {
		cond = k.expr + " <= " + s.Arg(last[0]) + " AND " + cond
	}
	return cond
}

func (s *Select) columns(paths []string) ([]column, error) {
	cols := []column{{key: "id", expr: "r.id", f: idField}}
	seen := map[string]bool{"id": true}
	for _, p := range paths {
		if seen[p] {
			continue
		}
		seen[p] = true
		x, f, err := s.path(p)
		if err != nil {
			return nil, err
		}
		cols = append(cols, column{key: p, expr: x, f: f})
		if (f.Target != nil || f.Of != nil) && strings.Count(p, ".") < 2 {
			name, called, err := s.path(p + ".name")
			if err != nil {
				name, called = "NULL", nameField
			} else if f.Target != nil && f.Target.Name == "user" {
				n, _, _, err := s.find(p)
				if err != nil {
					return nil, err
				}
				name = fmt.Sprintf(`coalesce(%s, (SELECT so.name FROM pending_user pu JOIN source_owner so ON so.id = pu.source_owner_id WHERE pu.record_id = %s.id AND pu.field_id = %d))`, name, n.rec, f.ID)
			}
			cols = append(cols, column{key: p + ".name", expr: name, f: called})
			if f.Target != nil && f.Target.Kind == "base" {
				n := s.root
				for _, part := range strings.Split(p, ".") {
					n = s.follow(n, n.o.byName[part])
				}
				cols = append(cols, column{key: p + ".object", expr: n.rec + ".object_id", object: true})
			}
		}
	}
	return cols, nil
}

func (e *Engine) Prepare(c *Catalog, v *Viewer, q *Query) (*Select, error) {
	o, err := c.Object(q.Object)
	if err != nil {
		return nil, err
	}
	hung := q.Words != "" || q.Tag != "" || q.Scope != "" && q.Scope != "all"
	if o.Kind == "talk" && q.report == nil || o.Kind == "base" && !q.Free && !q.Bin || o.Kind == "kit" && hung {
		return nil, Refusing(400, i18n.T("query.not_listed", "{plural} are not listed this way.", "plural", o.Plural))
	}
	s := e.Select(c, v, o, q.Free)
	s.restrict(q)
	if q.ID != 0 {
		s.Where = append(s.Where, fmt.Sprintf("r.id = %d", q.ID))
	}
	s.narrow = s.narrow || q.ID != 0 || q.Scope != "" && q.Scope != "all" || q.Words != ""
	me, teams := int64(0), []int64(nil)
	if v != nil {
		me, teams = v.ID, v.Teams
	}
	switch q.Scope {
	case "", "all":
	case "mine":
		s.Where = append(s.Where, fmt.Sprintf("r.owner_id = %d", me))
	case "my_teams":
		s.Where = append(s.Where, fmt.Sprintf("r.owner_team_id IS NOT NULL AND r.owner_team_id IN (%s)", Ints(append([]int64{0}, teams...))))
	case "team":
		if q.Crew == nil {
			return nil, e.noScope()
		}
		head := fmt.Sprintf("(r.object_id = %d AND r.deleted_at IS NULL AND ", o.ID)
		s.Where = append(s.Where, "("+head+fmt.Sprintf("r.owner_id IS NOT NULL AND r.owner_id IN (%s)) OR ", Ints(q.Crew))+
			head+fmt.Sprintf("r.owner_team_id IS NOT NULL AND r.owner_team_id IN (%s)))", Ints(append([]int64{0}, teams...))))
	case "recent":
		s.joins = append(s.joins, fmt.Sprintf("JOIN recent_view rv ON rv.record_id = r.id AND rv.user_id = %d", me))
	case "watched":
		s.joins = append(s.joins, fmt.Sprintf("JOIN follower fw ON fw.record_id = r.id AND fw.user_id = %d", me))
	case "worked":
		s.joins = append(s.joins, fmt.Sprintf("JOIN recent_work rw ON rw.record_id = r.id AND rw.user_id = %d", me))
	case "starred":
		s.joins = append(s.joins, fmt.Sprintf("JOIN star ON star.thing = r.id AND star.kind = '%s' AND star.user_id = %d", starredRecord, me))
	case "waiting":
		if e.talk.Waiting == nil {
			return nil, e.noScope()
		}
		s.joins = append(s.joins, fmt.Sprintf("JOIN (%s) wt ON wt.record_id = r.id", e.talk.Waiting(s.v.Self(), s.e.Stamp())))
	default:
		return nil, e.noScope()
	}
	if len(q.Filters) > 50 {
		return nil, Refusing(400, i18n.T("query.filters_most", "A list takes 50 filters at most."))
	}
	for _, f := range q.Filters {
		if err := s.filter(f); err != nil {
			return nil, err
		}
	}
	if q.report != nil {
		if err := q.report.narrow(s); err != nil {
			return nil, err
		}
	}
	if q.Tag != "" {
		s.Where, s.narrow = append(s.Where, "r.id IN (SELECT rt.record_id FROM tag g JOIN record_tag rt ON rt.tag_id = g.id WHERE g.name = "+s.Arg(q.Tag)+")"), true
	}
	if q.Words != "" {
		match := matching(q.Words, false)
		if match == "" {
			s.Where = append(s.Where, "0")
		} else {
			s.search = true
			s.Where = append(s.Where, "search MATCH "+s.Arg(orNumbered(c, o, q.Words, match)))
			s.unhidden(o, q.Words)
		}
	}
	return s, nil
}

func (e *Engine) scopes() []string {
	scopes := []string{"all", "mine", "my_teams", "recent", "watched", "worked", "starred"}
	if e.talk.Waiting != nil {
		scopes = append(scopes, "waiting")
	}
	return scopes
}

func (e *Engine) noScope() error {
	return Refusing(400, i18n.T("query.scopes", "A list is of {scopes}.", "scopes", either(e.scopes())))
}

// unhidden has whoever a field was just hidden from find what search holds of it no more: until a record is written there again,
// they find it by its name alone. Nobody else misses anything meanwhile.
func (s *Select) unhidden(among *Object, words string) {
	if s.free || s.v == nil {
		return
	}
	hidden := func(f *Field) bool { return f != nil && f.unsearched && s.e.Access.Field(s.v, f) == "hidden" }
	for _, o := range s.c.family(among) {
		if !slices.ContainsFunc(o.Fields, hidden) {
			continue
		}
		written := fmt.Sprintf("r.object_id <> %d OR NOT EXISTS (SELECT 1 FROM job WHERE kind = '%s' AND about = '%[1]d' AND coalesce(progress ->> '$.after', 0) < r.id)", o.ID, hiding)
		if !hidden(o.name) {
			written += " OR r.id IN (SELECT rowid FROM search WHERE search MATCH " + s.Arg(matching(words, true)) + ")"
		}
		s.Where = append(s.Where, "("+written+")")
	}
}

const ranked = "bm25(search, 10.0, 1.0)"

func matching(words string, names bool) string {
	var terms []string
	for _, w := range strings.FieldsFunc(words, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		terms = append(terms, `"`+w+`"*`)
	}
	if len(terms) == 0 {
		return ""
	}
	if names {
		return "name : (" + strings.Join(terms, " ") + ")"
	}
	return strings.Join(terms, " ")
}

type listing struct {
	SQL   string
	Args  []any
	cols  []column
	keys  int
	paged bool
	limit int
}

func (e *Engine) ListSQL(c *Catalog, v *Viewer, q Query) (*listing, error) {
	s, err := e.Prepare(c, v, &q)
	if err != nil {
		return nil, err
	}
	keys, err := s.keys(&q)
	if err != nil {
		return nil, err
	}
	l := &listing{paged: true, limit: q.Limit}
	if most := map[bool]int{false: 200, true: Longest}[q.Long]; l.limit <= 0 || l.limit > most {
		l.limit = 50
	}
	if s.search && len(q.Sort) == 0 {
		keys, l.paged = []key{{expr: ranked}}, false
	}
	if q.After != "" {
		var last []any
		raw, err := base64.RawURLEncoding.DecodeString(q.After)
		if err != nil || json.Unmarshal(raw, &last) != nil || len(last) != len(keys) || !l.paged {
			return nil, Refusing(400, i18n.T("query.page_gone", "That page is no longer there: start the list again."))
		}
		for i, v := range last {
			switch n := v.(type) {
			case float64:
				if n == math.Trunc(n) {
					last[i] = int64(n)
				}
			case []any, map[string]any:
				return nil, Refusing(400, i18n.T("query.page_gone", "That page is no longer there: start the list again."))
			}
		}
		s.Where = append(s.Where, s.after(keys, last))
	}
	found, order, sorted := []string{"r.id AS id"}, make([]string, len(keys)), make([]string, len(keys))
	if q.Scope == "waiting" {
		found = append(found, "wt.since AS since")
	}
	for i, k := range keys {
		found = append(found, fmt.Sprintf("%s AS k%d", k.expr, i))
		order[i] = k.expr + map[bool]string{true: " DESC"}[k.desc]
		sorted[i] = fmt.Sprintf("page.k%d%s", i, map[bool]string{true: " DESC"}[k.desc])
	}
	page, args := s.SQL(strings.Join(found, ", "), fmt.Sprintf(" ORDER BY %s LIMIT %d OFFSET %d", strings.Join(order, ", "), l.limit+1, max(q.Skip, 0)))

	out := e.Select(c, v, s.root.o, q.Free)
	out.page, out.prefix, out.Where = page, "b", []string{"1"}
	if len(q.Fields) == 0 && len(out.root.o.Views) > 0 {
		for _, name := range out.root.o.Views[0].Columns {
			if _, _, err := out.path(name); err == nil {
				q.Fields = append(q.Fields, name)
			}
		}
	}
	if l.cols, err = out.columns(q.Fields); err != nil {
		return nil, err
	}
	if o := out.root.o; o.Stored() && !q.Free && !q.Bin {
		may, remove := orEvery(out.Allows(o, "r", ToChange)), orEvery(out.Allows(o, "r", ToDelete))
		if o.Kind == "detail" && e.scoped[o.Name] == nil {
			remove = may
		}
		if remove != may {
			may = "coalesce(" + may + ", 0) + 2 * coalesce(" + remove + ", 0)"
		} else {
			may = "3 * coalesce(" + may + ", 0)"
		}
		l.cols = append(l.cols, column{key: "_may", expr: may, may: true})
	}
	if q.Scope == "waiting" {
		l.cols = append(l.cols, column{key: "waiting_since", expr: "page.since", f: sinceField})
	}
	selects := make([]string, 0, len(l.cols)+len(keys))
	for _, col := range l.cols {
		selects = append(selects, col.expr)
	}
	for i := range keys {
		selects = append(selects, fmt.Sprintf("page.k%d", i))
	}
	var more []any
	l.SQL, more = out.SQL(strings.Join(selects, ", "), " ORDER BY "+strings.Join(sorted, ", "))
	l.Args, l.keys = append(args, more...), len(keys)
	return l, nil
}

func (e *Engine) List(ctx context.Context, v *Viewer, q Query) (*Page, error) {
	page, err := e.ListIn(ctx, e.Reader(ctx), e.Catalog(), v, q)
	if dress := e.traits[q.Object].Dress; err == nil && dress != nil {
		err = dress(ctx, page, q)
	}
	return page, err
}

func (e *Engine) ListIn(ctx context.Context, db Queryer, c *Catalog, v *Viewer, q Query) (page *Page, err error) {
	l, err := e.ListSQL(c, v, q)
	if err != nil {
		return nil, err
	}
	ctx, done := Bounded(ctx, &err)
	defer done()
	cols, limit := l.cols, l.limit
	page = &Page{Records: []map[string]any{}}
	var richly []string
	for _, col := range cols {
		if col.f != nil && col.f.Type == "rich_text" && !q.Free {
			richly = append(richly, col.key)
		}
	}
	var last []any
	err = Each(ctx, db, l.SQL, l.Args, func(rows *sql.Rows) error {
		values, into := make([]any, len(cols)+l.keys), make([]any, len(cols)+l.keys)
		for i := range values {
			into[i] = &values[i]
		}
		if err := rows.Scan(into...); err != nil {
			return err
		}
		if len(page.Records) == limit {
			if raw, _ := json.Marshal(last); l.paged {
				page.Next = base64.RawURLEncoding.EncodeToString(raw)
			}
			return nil
		}
		record := make(map[string]any, len(cols))
		for i, col := range cols {
			switch {
			case col.may:
				may := Num(values[i])
				record[col.key] = map[string]bool{"change": may&1 != 0, "delete": may&2 != 0}
			case col.object && values[i] != nil:
				record[col.key] = c.ByID[Num(values[i])].Name
			case col.object || q.Free:
				record[col.key] = values[i]
			default:
				record[col.key] = Shown(col.f, values[i])
			}
		}
		page.Records, last = append(page.Records, record), values[len(cols):]
		return nil
	})
	if err == nil && len(richly) > 0 {
		err = e.shownRich(ctx, v, page.Records, richly...)
	}
	return page, err
}

// IDs are the records a query finds, all of them and in no order.
func (e *Engine) IDs(ctx context.Context, v *Viewer, q Query) (ids []int64, err error) {
	query, args, err := e.idsSQL(e.Catalog(), v, q)
	if err != nil {
		return nil, err
	}
	ctx, done := Bounded(ctx, &err)
	defer done()
	err = Each(ctx, e.Reader(ctx), query, args, func(rows *sql.Rows) error {
		var id int64
		err := rows.Scan(&id)
		ids = append(ids, id)
		return err
	})
	return ids, err
}

func (e *Engine) idsSQL(c *Catalog, v *Viewer, q Query) (string, []any, error) {
	q.total = true
	s, err := e.Prepare(c, v, &q)
	if err != nil {
		return "", nil, err
	}
	id := "r.id"
	if s.unregister(""); s.alone {
		id = "t.id"
	}
	query, args := s.SQL(id, "")
	return query, args, nil
}

func (e *Engine) Get(ctx context.Context, v *Viewer, object string, id int64, fields []string) (map[string]any, error) {
	c := e.Catalog()
	o, err := c.Object(object)
	if err != nil {
		return nil, err
	}
	if len(fields) == 0 {
		for _, f := range o.Fields {
			if e.Access.Field(v, f) != "hidden" {
				fields = append(fields, f.Name)
			}
		}
	}
	page, err := e.List(ctx, v, Query{Object: object, Fields: fields, ID: cmp.Or(id, -1), Sort: []string{"id"}})
	if err != nil {
		return nil, err
	}
	if len(page.Records) == 0 {
		return nil, noRecord(o)
	}
	return page.Records[0], nil
}

// IsRecord refuses what is no record, or none the viewer may read. What hangs on a record is kept by its number alone, and people, teams
// and hours have numbers of their own: whatever takes an object and a number to it asks this first.
func (e *Engine) IsRecord(ctx context.Context, v *Viewer, object string, id int64) error {
	o, err := e.Catalog().Object(object)
	if err == nil && !o.Stored() {
		err = noRecord(o)
	}
	if err == nil {
		_, err = e.Get(ctx, v, object, id, []string{"id"})
	}
	return err
}

func noRecord(o *Object) error {
	return Refusing(404, i18n.T("record.none", "There's no such {object}, or it isn't yours to see.", "object", strings.ToLower(o.Label)))
}

func (e *Engine) ValueAt(ctx context.Context, db Queryer, c *Catalog, v *Viewer, o *Object, id int64, path string) (any, error) {
	s := e.Select(c, v, o, v == nil)
	x, f, err := s.path(path)
	var hidden *Error
	if v != nil && errors.As(err, &hidden) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	s.Where = append(s.Where, fmt.Sprintf("r.id = %d", id))
	if o.Kind != "kit" {
		s.Where = append(s.Where, "r.deleted_at IS NULL")
	}
	if t := s.Test(o, "r", false); t != "" {
		s.Where = append(s.Where, t)
	}
	query, args := s.SQL(x, "")
	var got any
	if err := db.QueryRowContext(ctx, query, args...).Scan(&got); err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	return f.number(got), nil
}

func (e *Engine) Sees(ctx context.Context, v *Viewer, ev Event) bool {
	if of, bound := strings.CutPrefix(ev.Object, "bond "); bound {
		return e.seesBond(ctx, v, of, ev.ID)
	}
	if address, stale := strings.CutPrefix(ev.Object, "card "); stale {
		return e.showsCards(ctx, v, address)
	}
	c := e.Catalog()
	o := c.ByName[ev.Object]
	own, signal := e.signals[ev.Object]
	switch {
	case ev.Object == "catalog":
		return true
	case signal && own:
		return ev.ID == 0 || v != nil && v.ID == ev.ID
	case signal:
		return v != nil && v.ID != 0
	case ev.Object == "activity" && ev.ID != 0:
		return e.Hears(ctx, v, ev.ID)
	case o == nil || o.RemovedAt != "":
		return false
	case ev.ID == 0:
		return e.readable(c, v, o)
	}
	s := e.Select(c, v, o, false)
	may := s.Test(o, "r", false)
	if may == "" || may == "0" {
		return may == ""
	}
	s.Where = append(s.Where, fmt.Sprintf("r.id = %d", ev.ID), may)
	query, args := s.SQL("1", "")
	var one int
	return e.db.QueryRowContext(ctx, query, args...).Scan(&one) == nil
}

type Totals struct {
	Count  int64          `json:"count"`
	Sums   map[string]any `json:"sums,omitempty"`
	Groups []*Group       `json:"groups,omitempty"`
	Rest   []*Group       `json:"rest,omitempty"`
}

type Group struct {
	Value   any              `json:"value"`
	Label   string           `json:"label"`
	Count   int64            `json:"count"`
	Sums    map[string]any   `json:"sums,omitempty"`
	Records []map[string]any `json:"records,omitempty"`
	Next    string           `json:"next,omitempty"`
}

func (e *Engine) TotalsSQL(c *Catalog, v *Viewer, q Query, sums []string, group string) (string, []any, *Field, error) {
	q.total = true
	s, err := e.Prepare(c, v, &q)
	if err != nil {
		return "", nil, nil, err
	}
	selects, tail := []string{"count(*) AS n"}, ""
	for _, name := range sums {
		x, f, err := s.path(name)
		if err != nil {
			return "", nil, nil, err
		}
		if !f.countable() {
			return "", nil, nil, Refusing(400, i18n.T("query.no_sum", "{field} is not a number, so it has no sum.", "field", f.Label))
		}
		selects = append(selects, fmt.Sprintf("sum(%s) AS s%d", x, len(selects)))
	}
	var by *Field
	whole := "%s"
	if group != "" {
		_, f, x, err := s.find(group)
		if err != nil {
			return "", nil, nil, err
		}
		by, tail = f, " GROUP BY 1"
		if o := f.Target; o != nil && o.Stored() {
			// Who may see one, and what it is called, is asked once of each, and not of every record that names it.
			value, label, add := "every.g", "g.name", "sum(n)"
			if s.guarded(f) {
				value = "g.id"
			}
			if o.name != nil && !q.Free && e.Access.Field(v, o.name) == "hidden" {
				label = "NULL"
			}
			for i := range sums {
				add += fmt.Sprintf(", sum(s%d)", i+1)
			}
			whole = fmt.Sprintf("SELECT %s, max(%s), %s FROM (%%s) every LEFT JOIN record g ON g.id = every.g AND g.deleted_at IS NULL%s GROUP BY 1", value, label, add, s.seen(o, "g"))
			selects = append([]string{x + " AS g"}, selects...)
		} else {
			label := "NULL"
			if o != nil && f.Type != "stage" {
				if label, _, err = s.path(group + ".name"); err != nil {
					label = "NULL"
				}
			}
			selects = append([]string{x, "max(" + label + ")"}, selects...)
		}
	}
	if !s.narrow && !s.root.joined && len(s.joins) == 0 && len(s.Where) == 2 && s.root.o.Stored() {
		// By an index, which SQLite takes for dearer than reading the whole table and is twice as quick.
		s.hint = " INDEXED BY record_created"
	}
	s.unregister(strings.Join(selects, ", "))
	query, args := s.SQL(strings.Join(selects, ", "), tail)
	return strings.Replace(whole, "%s", query, 1), args, by, nil
}

func (e *Engine) Totals(ctx context.Context, v *Viewer, q Query, sums []string, group string) (_ *Totals, err error) {
	c := e.Catalog()
	query, args, by, err := e.TotalsSQL(c, v, q, sums, group)
	if err != nil {
		return nil, err
	}
	ctx, done := Bounded(ctx, &err)
	defer done()
	total := &Totals{Sums: map[string]any{}}
	found := map[any]*Group{}
	err = Each(ctx, e.db, query, args, func(rows *sql.Rows) error {
		g := &Group{Sums: map[string]any{}}
		values := make([]any, len(sums))
		into := []any{&g.Count}
		var label sql.NullString
		if by != nil {
			into = []any{&g.Value, &label, &g.Count}
		}
		for i := range values {
			into = append(into, &values[i])
		}
		if err := rows.Scan(into...); err != nil {
			return err
		}
		g.Label = label.String
		total.Count += g.Count
		for i, name := range sums {
			g.Sums[name] = values[i]
			switch n := values[i].(type) {
			case int64:
				sum, _ := total.Sums[name].(int64)
				total.Sums[name] = sum + n
			case float64:
				sum, _ := total.Sums[name].(float64)
				total.Sums[name] = sum + n
			}
		}
		found[g.Value] = g
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, name := range sums {
		if _, f, _ := e.Select(c, v, c.ByName[q.Object], q.Free).path(name); f.As() == "decimal" {
			total.Sums[name] = Shown(f, total.Sums[name])
			for _, g := range found {
				g.Sums[name] = Shown(f, g.Sums[name])
			}
		}
	}
	if by == nil {
		return total, nil
	}
	take := func(value any, label string) {
		g := found[value]
		if g == nil {
			g = &Group{Value: value, Sums: map[string]any{}}
		}
		delete(found, value)
		g.Label, g.Value = label, Shown(by, value)
		total.Groups = append(total.Groups, g)
	}
	switch {
	case by.Type == "stage":
		for _, p := range c.Pipelines {
			for _, st := range p.Stages {
				if p.Object == q.Object && (st.Active || found[st.ID] != nil) {
					take(st.ID, st.Name)
				}
			}
		}
	case by.As() == "picklist":
		for _, pv := range by.Values {
			if pv.Active || found[pv.Value] != nil {
				take(pv.Value, pv.Label)
			}
		}
	}
	rest := slices.SortedFunc(maps.Keys(found), func(a, b any) int {
		switch {
		case a == nil:
			return 1
		case b == nil:
			return -1
		}
		return cmp.Or(cmp.Compare(strings.ToLower(found[a].Label), strings.ToLower(found[b].Label)), cmp.Compare(fmt.Sprint(a), fmt.Sprint(b)))
	})
	for _, value := range rest {
		take(value, cmp.Or(found[value].Label, fmt.Sprint(Shown(by, value))))
	}
	return total, nil
}

const (
	groupsMost = 500
	groupsRead = 25
)

func (e *Engine) Board(ctx context.Context, v *Viewer, q Query, sums []string, group string, each int) (*Totals, error) {
	if o := e.Catalog().ByName[q.Object]; o != nil {
		if f := o.byName[group]; f == nil || f.Type != "stage" && f.As() != "picklist" {
			return nil, Refusing(400, i18n.T("query.board", "A board's columns are a stage or a picklist of {plural}.", "plural", strings.ToLower(o.Plural)))
		}
	}
	return e.Groups(ctx, v, q, sums, group, each)
}

func (e *Engine) Groups(ctx context.Context, v *Viewer, q Query, sums []string, group string, each int) (*Totals, error) {
	if o := e.Catalog().ByName[q.Object]; o != nil {
		if f := o.byName[group]; f == nil || !f.groups() {
			return nil, ungrouped(group)
		}
	}
	total, err := e.Totals(ctx, v, q, sums, group)
	if err != nil {
		return nil, err
	}
	if len(total.Groups) > groupsMost {
		return nil, Refusing(400, i18n.T("query.groups_most", "That makes over {n} groups. Group by something with fewer values, or add a filter.", "n", groupsMost))
	}
	for i, g := range total.Groups {
		if g.Count == 0 || i >= groupsRead || each < 0 {
			continue
		}
		of := q
		of.Limit, of.Filters = each, append(append([]Filter{}, q.Filters...), Filter{group, "=", g.Value})
		if g.Value == nil {
			of.Filters[len(of.Filters)-1] = Filter{Field: group, Op: "blank"}
		}
		page, err := e.List(ctx, v, of)
		if err != nil {
			return nil, err
		}
		g.Records, g.Next = page.Records, page.Next
	}
	return total, nil
}

type RelatedList struct {
	Object  string           `json:"object"`
	Field   string           `json:"field"`
	Label   string           `json:"label"`
	Count   int64            `json:"count"`
	Records []map[string]any `json:"records"`
	Next    string           `json:"next,omitempty"`
}

func (e *Engine) Related(ctx context.Context, v *Viewer, object string, id int64, limit int) ([]RelatedList, error) {
	if err := e.IsRecord(ctx, v, object, id); err != nil {
		return nil, err
	}
	c := e.Catalog()
	lists := []RelatedList{}
	for _, r := range c.ByName[object].Related {
		child := c.ByName[r.Object]
		if !e.readable(c, v, child) || e.Access.Field(v, child.byName[r.Field]) == "hidden" {
			continue
		}
		q := Query{Object: r.Object, Filters: []Filter{{r.Field, "=", id}}, Limit: limit}
		page, err := e.List(ctx, v, q)
		if err != nil {
			return nil, err
		}
		list := RelatedList{Object: r.Object, Field: r.Field, Label: child.Plural, Count: int64(len(page.Records)), Records: page.Records, Next: page.Next}
		if page.Next != "" {
			total, err := e.Totals(ctx, v, q, nil, "")
			if err != nil {
				return nil, err
			}
			list.Count = total.Count
		}
		lists = append(lists, list)
	}
	return lists, nil
}

type Hit struct {
	ID     int64  `json:"id"`
	Object string `json:"object"`
	Name   string `json:"name"`
	Title  string `json:"title,omitempty"`
	Said   *Found `json:"said,omitempty"`
}

type Found struct {
	Item    int64  `json:"item"`
	Kind    string `json:"kind"`
	Excerpt string `json:"excerpt"`
	At      string `json:"at"`
	By      string `json:"by"`
}

func (e *Engine) Find(ctx context.Context, v *Viewer, words, object string, names bool, limit int) (_ []Hit, err error) {
	ctx, done := Bounded(ctx, &err)
	defer done()
	c := e.Catalog()
	hits := []Hit{}
	o, err := c.Object(cmp.Or(object, "record"))
	if err != nil || matching(words, names) == "" {
		return hits, err
	}
	if o.name != nil && o.name.Type == "auto_number" && names {
		if n, err := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(words), "#")); err == nil && n > 0 {
			words = numbered.ReplaceAllStringFunc(o.name.Format, func(zeros string) string { return fmt.Sprintf("%0*d", len(zeros)-2, n) })
		} else {
			names = false
		}
	}
	if o.Kind == "kit" {
		page, err := e.List(ctx, v, Query{Object: object, Fields: []string{"name"}, Filters: []Filter{{"name", "contains", words}}, Limit: limit})
		if err != nil {
			return nil, err
		}
		for _, r := range page.Records {
			hits = append(hits, Hit{ID: Num(r["id"]), Object: object, Name: Str(r["name"])})
		}
		return hits, nil
	}
	titled := names && o.title != nil
	if hits, err = e.byKey(ctx, c, v, o, words); err != nil {
		return nil, err
	}
	keyed := len(hits)
	query, args := e.FindSQL(c, v, o, words, names && !titled, limit)
	err = Each(ctx, e.db, query, args, func(rows *sql.Rows) error {
		var h Hit
		var kind int64
		if err := rows.Scan(&h.ID, &kind, &h.Name); err != nil {
			return err
		}
		h.Object, h.Name = c.ByID[kind].Name, e.Called(v, c.ByID[kind], h.Name)
		if keyed == 0 || h.ID != hits[0].ID {
			hits = append(hits, h)
		}
		return nil
	})
	if err != nil || names && !titled {
		return hits, err
	}
	if len(hits) < limit && !titled {
		if hits, err = e.findSaid(ctx, c, v, o, words, limit, hits); err != nil {
			return nil, err
		}
	}
	return hits, e.titled(ctx, v, hits)
}

func (e *Engine) titled(ctx context.Context, v *Viewer, hits []Hit) error {
	c, ids := e.Catalog(), map[string][]any{}
	for _, h := range hits {
		if x := c.ByName[h.Object]; x != nil && x.title != nil {
			ids[h.Object] = append(ids[h.Object], h.ID)
		}
	}
	for object, in := range ids {
		page, err := e.List(ctx, v, Query{Object: object, Fields: []string{c.ByName[object].title.Name}, Filters: []Filter{{"id", "in", in}}, Limit: len(in)})
		if err != nil {
			return err
		}
		for _, r := range page.Records {
			for i := range hits {
				if hits[i].Object == object && hits[i].ID == Num(r["id"]) {
					hits[i].Title = Str(r[c.ByName[object].title.Name])
				}
			}
		}
	}
	return nil
}

// Numbered is each name a record of the object may have by its number, as 529 or #529.
func (c *Catalog) Numbered(o *Object, words string) []string {
	n, err := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(words), "#"))
	if err != nil || n <= 0 {
		return nil
	}
	var out []string
	for _, x := range c.family(o) {
		if x.name != nil && x.name.Type == "auto_number" {
			out = append(out, numbered.ReplaceAllStringFunc(x.name.Format, func(zeros string) string { return fmt.Sprintf("%0*d", len(zeros)-2, n) }))
		}
	}
	return out
}

func orNumbered(c *Catalog, o *Object, words, match string) string {
	for _, n := range c.Numbered(o, words) {
		match = fmt.Sprintf(`(%s) OR name : "%s"`, match, strings.ReplaceAll(n, `"`, ""))
	}
	return match
}

func (e *Engine) findSaid(ctx context.Context, c *Catalog, v *Viewer, o *Object, words string, limit int, hits []Hit) ([]Hit, error) {
	s := e.Select(c, v, c.ByName["record"], false)
	kinds := []int64{0}
	for _, x := range c.family(o) {
		kinds = append(kinds, x.ID)
	}
	author := "NULL"
	if e.talk.Author != nil {
		author = e.talk.Author("i")
	}
	query := fmt.Sprintf(`SELECT lr.id, lr.object_id, lr.name, i.id, i.kind, i.body, coalesce(i.doc, ''), i.occurred_at,
		coalesce((SELECT name FROM _user WHERE id = i.created_by), %s, '') FROM item_search JOIN item i ON i.id = item_search.rowid JOIN conversation c ON c.id = i.conversation_id
		JOIN conversation_link l ON l.conversation_id = c.id JOIN record lr ON lr.id = l.record_id AND lr.deleted_at IS NULL
		WHERE item_search MATCH ? AND lr.object_id IN (%s) AND (%s) IS 1 AND (%s) IS 1 ORDER BY item_search.rank, i.id DESC LIMIT 200`, author, Ints(kinds), s.heard("c", "i"), s.Whichever("lr"))
	seen := map[int64]bool{}
	for _, h := range hits {
		seen[h.ID] = true
	}
	terms := strings.FieldsFunc(strings.ToLower(words), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	match, err := e.matchingSaid(ctx, v, words)
	if err != nil {
		return nil, err
	}
	err = Each(ctx, e.db, query, append([]any{match}, s.args...), func(rows *sql.Rows) error {
		var h Hit
		var kind int64
		var body, doc string
		said := &Found{}
		if err := rows.Scan(&h.ID, &kind, &h.Name, &said.Item, &said.Kind, &body, &doc, &said.At, &said.By); err != nil {
			return err
		}
		if seen[h.ID] || len(hits) >= limit {
			return nil
		}
		seen[h.ID] = true
		if body, err = e.WordsFor(ctx, v, body, doc); err != nil {
			return err
		}
		said.Excerpt = excerpt(body, terms)
		h.Object, h.Name, h.Said = c.ByID[kind].Name, e.Called(v, c.ByID[kind], h.Name), said
		hits = append(hits, h)
		return nil
	})
	return hits, err
}

// matchingSaid finds what mentions a record by the name it has now too, for whoever may see it.
func (e *Engine) matchingSaid(ctx context.Context, v *Viewer, words string) (string, error) {
	var terms []string
	for _, w := range strings.FieldsFunc(words, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		either := []string{`"` + w + `"*`}
		ids, err := e.RecordsCalled(ctx, v, w)
		if err != nil {
			return "", err
		}
		for _, id := range ids {
			either = append(either, `"`+recordWord(id)+`"`)
		}
		terms = append(terms, "("+strings.Join(either, " OR ")+")")
	}
	return strings.Join(terms, " AND "), nil
}

func excerpt(body string, terms []string) string {
	text := []rune(strings.Join(strings.Fields(body), " "))
	lower, at := strings.ToLower(string(text)), -1
	for _, t := range terms {
		if i := strings.Index(lower, t); i >= 0 && (at < 0 || i < at) {
			at = i
		}
	}
	start := 0
	if at > 0 {
		start = max(0, len([]rune(lower[:at]))-40)
	}
	end := min(len(text), start+120)
	out := string(text[start:end])
	if start > 0 {
		out = "…" + out
	}
	if end < len(text) {
		out += "…"
	}
	return out
}

func (e *Engine) Binned(ctx context.Context, v *Viewer, limit int) ([]map[string]any, error) {
	if limit <= 0 || limit > 200 {
		limit = 200
	}
	c := e.Catalog()
	s := e.Select(c, v, c.ByName["record"], false)
	s.restrict(&Query{Bin: true})
	s.joins = append(s.joins, `LEFT JOIN "_user" u ON u.id = r.deleted_by`)
	query, args := s.SQL("r.id, r.object_id, r.name, r.deleted_at, r.deleted_by, u.name", fmt.Sprintf(" ORDER BY r.deleted_at DESC, r.id DESC LIMIT %d", limit))
	binned := []map[string]any{}
	err := Each(ctx, e.db, query, args, func(rows *sql.Rows) error {
		var id, kind int64
		var name, at string
		var by, who any
		err := rows.Scan(&id, &kind, &name, &at, &by, &who)
		binned = append(binned, map[string]any{"id": id, "object": c.ByID[kind].Name, "name": e.Called(v, c.ByID[kind], name), "deleted_at": at, "deleted_by": by, "deleted_by.name": who})
		return err
	})
	return binned, err
}

func (e *Engine) FindSQL(c *Catalog, v *Viewer, o *Object, words string, names bool, limit int) (string, []any) {
	s := e.Select(c, v, o, false)
	s.restrict(&Query{})
	s.search = true
	match := matching(words, names)
	if !names {
		match = orNumbered(c, o, words, match)
	}
	s.Where = append(s.Where, "search MATCH "+s.Arg(match))
	s.unhidden(o, words)
	if names {
		return s.SQL("r.id, r.object_id, r.name", fmt.Sprintf(" LIMIT %d", limit))
	}
	return s.SQL("r.id, r.object_id, r.name", fmt.Sprintf(" ORDER BY %s%s LIMIT %d", overLast(c), ranked, limit))
}

func overLast(c *Catalog) string {
	over := map[string][]int64{}
	for _, p := range c.Pipelines {
		for _, st := range p.Stages {
			if st.Over {
				over[p.Object] = append(over[p.Object], st.ID)
			}
		}
	}
	var whens []string
	for name, ids := range over {
		o := c.ByName[name]
		if f := StageOf(o); f != nil && !o.unregistered() {
			whens = append(whens, fmt.Sprintf("WHEN %d THEN (SELECT %s FROM %s WHERE id = r.id) IN (%s)", o.ID, Ident(f.Column), Ident(o.Table), Ints(ids)))
		}
	}
	if len(whens) == 0 {
		return ""
	}
	slices.Sort(whens)
	return "CASE r.object_id " + strings.Join(whens, " ") + " ELSE 0 END, "
}

// ReadFor is as long as one read may take: enough for a report whose records are all still on the disk.
var ReadFor = 5 * time.Second

func Bounded(ctx context.Context, err *error) (context.Context, func()) {
	timed, cancel := context.WithTimeout(ctx, ReadFor)
	return timed, func() {
		if *err != nil && errors.Is(*err, context.DeadlineExceeded) && ctx.Err() == nil {
			*err = Refusing(400, i18n.T("query.too_many", "This took too long to read. Add a filter, or try again."))
		}
		cancel()
	}
}
