package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Query is what is asked of an object's records. Every read of a record is one of these,
// and the builder adds to each what the viewer may see.
type Query struct {
	Object string
	// Fields are names, and paths to fields of a record this one looks up to: "amount",
	// "account_id.industry". None: the columns of the object's All view.
	Fields  []string
	Filters []Filter // all of them must hold
	Scope   string   // "all", "mine", "my_teams", "recent" or "waiting"; the engine's own "team", with crew
	Words   string   // only records these words are found in
	Sort    []string // "name", "-close_date"
	After   string   // a page's Next: the records after it
	Limit   int      // 50 unless set, 200 at most
	Bin     bool     // the Recycle Bin: what was deleted, without what went with it
	Change  bool     // only what the viewer may change
	Tag     string   // only records with this tag

	id    int64
	free  bool // the engine's own read, for nobody: no access is applied
	any   bool // deleted or not
	total bool // counted and summed, not listed
	busy  bool // the calendar's read: another's private meeting too, which it shows only as time taken
	// crew are the people whose records the "team" scope reads beside what the viewer's teams
	// hold: the viewer and everyone in a team with them.
	crew []int64
	// report is the report asking: activities may be read this way, a lead who became a
	// contact still counts as one, and the report adds its own joins and conditions.
	report *plan
}

type Filter struct {
	Field string `json:"field"`
	Op    string `json:"op"` // = != < <= > >= contains starts in includes blank not_blank
	Value any    `json:"value"`
}

type Page struct {
	Records []map[string]any `json:"records"`
	Next    string           `json:"next,omitempty"`
}

// sel is one SELECT being put together. Everything that reads a record is made by it, so
// that nothing can leave out the test of what the viewer may see.
type sel struct {
	e      *Engine
	c      *Catalog
	v      *Viewer
	free   bool
	root   *node
	nodes  map[string]*node
	joins  []string
	where  []string
	args   []any
	subs   int
	search bool
	// page is a statement that finds the ids to read, where this one only reads their columns.
	page   string
	prefix string
	// object is where the test of the record's object is among the conditions, and narrow
	// says the registry itself narrows the records: an owner, a scope, words, an id. hint is
	// an index SQLite is told to use.
	object int
	narrow bool
	hint   string
	busy   bool
}

// node is a record in the statement: the one asked for, or one it looks up to.
type node struct {
	o        *Object
	rec, tbl string // the aliases of its registry row and of its own table's row
	joined   bool   // its own table is in the statement
	path     string
}

type column struct {
	key, expr string
	f         *Field
	object    bool // an object's id, given as its name
	may       bool // whether the viewer may change the record: a row's _may
}

var (
	sinceField = &Field{Name: "waiting_since", Label: "Waiting since", Type: "datetime"}
	idField    = &Field{Name: "id", Label: "Id", Type: "number"}
	nameField  = &Field{Name: "name", Label: "Name", Type: "text"}
)

func (e *Engine) sel(c *Catalog, v *Viewer, o *Object, free bool) *sel {
	s := &sel{e: e, c: c, v: v, free: free, nodes: map[string]*node{}}
	s.root = &node{o: o, rec: "r", tbl: "t"}
	if o.unregistered() {
		s.root.tbl, s.root.joined = "r", true
	}
	return s
}

// unregistered says the object's rows are its own table's alone, with none in the registry:
// the kit's people and teams, and what was said.
func (o *Object) unregistered() bool { return o.Kind == "kit" || o.Kind == "talk" }

func (s *sel) arg(v any) string {
	name := fmt.Sprintf("%s%d", cmp.Or(s.prefix, "a"), len(s.args)+1)
	s.args = append(s.args, sql.Named(name, v))
	return ":" + name
}

// sql is the statement: what to select, and what follows the conditions.
func (s *sel) sql(selects, tail string) (string, []any) {
	from := "record r" + s.hint
	if s.root.o.unregistered() {
		from = ident(s.root.o.Table) + " r"
	}
	switch {
	case s.search:
		from = "search JOIN " + from + " ON r.id = search.rowid"
	case s.page != "":
		from = "(" + s.page + ") page JOIN " + from + " ON r.id = page.id"
	}
	if s.root.joined && !s.root.o.unregistered() {
		from += " JOIN " + ident(s.root.o.Table) + " t ON t.id = r.id"
	}
	return "SELECT " + selects + " FROM " + from + " " + strings.Join(s.joins, " ") + " WHERE " + strings.Join(s.where, " AND ") + tail,
		append(s.args, s.e.named(s.c, s.v)...)
}

// column is where a field's value is kept in the statement.
func (s *sel) column(n *node, f *Field) string {
	if f.object.Name == "record" {
		return n.rec + "." + ident(f.Column)
	}
	if !n.joined {
		n.joined = true
		if n != s.root {
			s.joins = append(s.joins, fmt.Sprintf("LEFT JOIN %s %s ON %[2]s.id = %[3]s.id", ident(n.o.Table), n.tbl, n.rec))
		}
	}
	return n.tbl + "." + ident(f.Column)
}

// value is a field as it reads: its column, the registry's copy of a name, or a formula
// worked out in SQL.
func (s *sel) value(n *node, f *Field) string {
	switch {
	case f.IsName && !n.o.unregistered():
		return n.rec + ".name"
	case f.Type != "formula":
		return s.column(n, f)
	case f.parsed == nil:
		return "NULL"
	}
	// What a formula reads is not the viewer's to be refused: it gives the same answer to everyone.
	was := s.free
	s.free = true
	defer func() { s.free = was }()
	x, err := f.parsed.SQL(func(ref Ref) string {
		m := n
		for _, p := range ref.Path {
			m = s.follow(m, m.o.byName[p])
		}
		if ref.Field == "id" {
			return m.rec + ".id"
		}
		return s.column(m, m.o.byName[ref.Field])
	})
	// In SQL a formula's yes or no may come out as NULL, which is no, and its text as '',
	// which is blank.
	switch {
	case err != nil:
		return "NULL"
	case f.FormulaType == "currency":
		return fmt.Sprintf("CAST(round((%s) * %d) AS INTEGER)", x, int64(math.Pow10(s.c.Company.Digits)))
	case f.FormulaType == "percent":
		return "((" + x + ") * 100.0)"
	case f.FormulaType == "checkbox":
		return "coalesce(" + x + ", 0)"
	case f.FormulaType == "text":
		return "nullif(" + x + ", '')"
	}
	return x
}

// follow joins the record a lookup points at, once, and only if the viewer may read it:
// what they may not read is as good as blank.
func (s *sel) follow(n *node, f *Field) *node {
	key := fmt.Sprintf("%v:%s%s.", s.free, n.path, f.Name)
	if m := s.nodes[key]; m != nil {
		return m
	}
	a := fmt.Sprintf("j%d", len(s.nodes)+1)
	m := &node{o: f.lookup, rec: a, tbl: a + "t", path: n.path + f.Name + "."}
	on := fmt.Sprintf("LEFT JOIN record %s ON %[1]s.id = %s AND %[1]s.deleted_at IS NULL", a, s.column(n, f))
	if f.lookup.Kind == "kit" {
		m.tbl, m.joined = a, true
		on = fmt.Sprintf("LEFT JOIN %s %s ON %[2]s.id = %s", ident(f.lookup.Table), a, s.column(n, f))
	} else if t := s.test(f.lookup, a, false); t != "" {
		on += " AND " + t
	}
	s.joins, s.nodes[key] = append(s.joins, on), m
	return m
}

// path is a field by name, or a field of a record one or two lookups away.
func (s *sel) path(p string) (string, *Field, error) {
	n := s.root
	parts := strings.Split(p, ".")
	for i, name := range parts {
		f := n.o.byName[name]
		last := i == len(parts)-1
		switch {
		case last && name == "id":
			return n.rec + ".id", idField, nil
		case last && name == "name" && f == nil && !n.o.unregistered():
			// What a record is called, whatever its name field is called: the registry's copy.
			if n.o.name != nil && !s.free && s.e.Access.Field(s.v, n.o.name) == "hidden" {
				return "NULL", nameField, nil
			}
			return n.rec + ".name", nameField, nil
		case f == nil || !s.free && s.e.Access.Field(s.v, f) == "hidden":
			return "", nil, refuse(400, "%s have no field called %s.", n.o.Plural, name)
		case last:
			return s.value(n, f), f, nil
		case f.lookup == nil:
			return "", nil, refuse(400, "%s is not a lookup, so nothing follows it in %s.", f.Label, p)
		case i == 2:
			return "", nil, refuse(400, "%s goes through more than two lookups.", p)
		}
		n = s.follow(n, f)
	}
	return "", nil, refuse(400, "Name a field.")
}

func owned(rec string, r Reach) string {
	var parts []string
	if len(r.Users) > 0 {
		parts = append(parts, fmt.Sprintf("%s.owner_id IN (%s)", rec, ints(r.Users)))
	}
	if len(r.Teams) > 0 {
		parts = append(parts, fmt.Sprintf("%s.owner_team_id IN (%s)", rec, ints(r.Teams)))
	}
	if len(parts) == 0 {
		return "0"
	}
	return "(" + strings.Join(parts, " OR ") + ")"
}

// test is the condition that the viewer may read (or change) the record whose registry row
// is aliased rec, a record of object o: "" when they may every one, "0" when none. It is a
// test of one row already found. A record that belongs to another, or follows another's
// access, is tested through that one.
func (s *sel) test(o *Object, rec string, change bool) string {
	t, p := s.reached(o, rec, change), s.private(o, rec)
	switch {
	case p == "" || t == "0":
		return t
	case t == "":
		return p
	}
	return "(" + t + " AND " + p + ")"
}

// private hides another's private meeting, whatever else lets the viewer read it: only its
// owner reads it, and the calendar, which shows its time as taken and nothing more. An Admin
// reads it as they read everything.
func (s *sel) private(o *Object, rec string) string {
	if o.Name != "event" || s.free || s.busy || s.v != nil && s.v.Admin {
		return ""
	}
	return fmt.Sprintf("(%s.owner_id IS %d OR NOT EXISTS (SELECT 1 FROM %s pe WHERE pe.id = %[1]s.id AND pe.is_private = 1))", rec, s.v.self(), ident(o.Table))
}

// reached is test's part that is the viewer's reach.
func (s *sel) reached(o *Object, rec string, change bool) string {
	if s.free || o.Kind == "kit" {
		return ""
	}
	if o.Kind == "base" {
		var open []int64
		var some []string
		every := true
		for _, x := range s.c.family(o) {
			switch t := s.test(x, rec, change); t {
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
			some = append(some, fmt.Sprintf("%s.object_id IN (%s)", rec, ints(open)))
		}
		if len(some) == 0 {
			return "0"
		}
		return "(" + strings.Join(some, " OR ") + ")"
	}
	var reach Reach
	if o.Kind == "record" {
		if reach = s.e.Access.Reach(s.v, o, change); reach.All {
			return ""
		} else if reach.none() {
			return "0"
		}
	}
	if o.parent == nil {
		return owned(rec, reach)
	}
	s.subs++
	child, parent := fmt.Sprintf("c%d", s.subs), fmt.Sprintf("p%d", s.subs)
	theirs := s.test(o.parent.lookup, parent, change)
	if o.Kind == "detail" && theirs == "" {
		return ""
	}
	link := fmt.Sprintf("SELECT 1 FROM %[1]s %[2]s JOIN record %[3]s ON %[3]s.id = %[2]s.%[4]s AND %[3]s.deleted_at IS NULL WHERE %[2]s.id = %[5]s.id",
		ident(o.Table), child, parent, ident(o.parent.Column), rec)
	has := "EXISTS (" + link + ")"
	if theirs != "" {
		has = "EXISTS (" + link + " AND " + theirs + ")"
	}
	if o.Kind == "detail" {
		return has
	}
	// By the private rule when the lookup is blank, or what it points at is gone.
	return fmt.Sprintf("(%s OR (%s AND NOT EXISTS (%s)))", has, owned(rec, reach), link)
}

// restrict limits the statement to the object's records, in the bin or out of it, that the
// viewer may read. Where the viewer reads only what some people and teams have, the records
// are found as the union of two index ranges (record_owner, record_team), never by testing
// every record of the object.
func (s *sel) restrict(q *Query) {
	o := s.root.o
	s.busy = q.busy
	if o.Kind == "kit" {
		// Someone who is gone is in no picker; a stage is never gone; a booking page's own hours are no schedule.
		s.where = append(s.where, cmp.Or(map[string]string{"stage": "1", "business_hours": "r.is_booking = 0"}[o.Name], "r.gone_at IS NULL"))
		return
	}
	if o.Kind == "talk" {
		// What was said is read by the rule for talk, whatever asks.
		s.joins = append(s.joins, "JOIN conversation cv ON cv.id = r.conversation_id")
		s.where = append(s.where, "("+s.heard("cv", "r")+") IS 1")
		return
	}
	if contact := s.c.objects["contact"]; q.report != nil && o.Name == "lead" && contact != nil && !q.Bin && !q.any {
		// A report on leads counts everyone who is or was one: a lead who became a contact is
		// read by the contact's own rule.
		s.object = len(s.where)
		arm := func(x *Object, more string) string {
			t := s.test(x, "r", q.Change)
			if s.free || t == "" {
				t = "1"
			}
			return fmt.Sprintf("r.object_id = %d AND %s%s", x.ID, t, more)
		}
		s.where = append(s.where, "r.deleted_at IS NULL", "("+arm(o, "")+" OR "+arm(contact, " AND "+s.column(s.root, o.byName["converted_at"])+" IS NOT NULL")+")")
		return
	}
	var ids []int64
	for _, x := range s.c.family(o) {
		ids = append(ids, x.ID)
	}
	object := fmt.Sprintf("r.object_id = %d", ids[0])
	if len(ids) != 1 {
		object = fmt.Sprintf("r.object_id IN (%s)", ints(ids))
	}
	if o.Name == "record" {
		object = "1"
	}
	s.object = len(s.where)
	switch {
	case q.Bin:
		s.where = append(s.where, object, "r.deleted_at IS NOT NULL", "r.deleted_with_id IS NULL")
	case q.any:
		s.where = append(s.where, object)
	default:
		s.where = append(s.where, object, "r.deleted_at IS NULL")
	}
	if s.free {
		return
	}
	reach := Reach{All: true}
	if o.Kind == "record" && o.parent == nil && !q.Bin && !q.any {
		reach = s.e.Access.Reach(s.v, o, q.Change)
	}
	switch {
	case reach.none():
		s.where = append(s.where, "0")
	case !reach.All:
		// Two whole arms, each naming the object and what is not deleted: the form SQLite
		// answers from both indexes at once (its plan says MULTI-INDEX OR), a record in both
		// arms once. One arm with an OR inside it would read every record of the object.
		var arms []string
		head := fmt.Sprintf("(r.object_id = %d AND r.deleted_at IS NULL AND ", o.ID)
		if len(reach.Users) > 0 {
			arms = append(arms, head+fmt.Sprintf("r.owner_id IS NOT NULL AND r.owner_id IN (%s))", ints(reach.Users)))
		}
		if len(reach.Teams) > 0 {
			arms = append(arms, head+fmt.Sprintf("r.owner_team_id IS NOT NULL AND r.owner_team_id IN (%s))", ints(reach.Teams)))
		}
		if s.narrow = true; q.total {
			// Counted, the arms alone: beside them the object's own test tempts SQLite to walk it.
			s.where = s.where[:s.object]
		}
		s.where = append(s.where, "("+strings.Join(arms, " OR ")+")")
		if p := s.private(o, "r"); p != "" {
			s.where = append(s.where, p)
		}
	default:
		if t := s.test(o, "r", q.Change); t != "" {
			s.where = append(s.where, t)
		}
	}
}

// filter adds one condition on a field.
func (s *sel) filter(f Filter) error {
	if arms, ok := f.Value.([][]Filter); ok && f.Op == "any" {
		// The engine's own "or": any of the arms holds, each arm all of its filters.
		before, ors := len(s.where), []string{}
		for _, arm := range arms {
			for _, g := range arm {
				if err := s.filter(g); err != nil {
					return err
				}
			}
			ors = append(ors, "("+strings.Join(s.where[before:], " AND ")+")")
			s.where = s.where[:before]
		}
		s.where = append(s.where, "("+strings.Join(ors, " OR ")+")")
		return nil
	}
	x, field, err := s.path(f.Field)
	if err != nil {
		return err
	}
	as := field.as()
	blank := false
	bind := func(raw any) (string, error) {
		if raw == "me" && field.lookup != nil && field.lookup.Name == "user" && s.v != nil {
			raw = s.v.ID
		}
		v, err := s.c.value(field, raw, true)
		if err != nil {
			return "", err
		}
		blank = v == nil
		return s.arg(v), nil
	}
	if token, ok := f.Value.(string); ok && (as == "date" || as == "datetime") {
		if strings.Contains("< <= > >=", f.Op) && f.Op != "" && token == "now" && as == "datetime" {
			// Before or after this moment: a promise already missed, a meeting still to come.
			s.where = append(s.where, x+" "+f.Op+" :now")
			return nil
		}
		if from, to, ok := s.c.days(token, s.e.Now()); ok {
			if as == "datetime" {
				from, to = from.UTC(), to.UTC()
			}
			layout := map[string]string{"date": "2006-01-02", "datetime": stamp}[as]
			a, b := s.arg(from.Format(layout)), s.arg(to.Format(layout))
			cond, ok := map[string]string{"=": x + " >= " + a + " AND " + x + " < " + b, "!=": "(" + x + " IS NULL OR " + x + " < " + a + " OR " + x + " >= " + b + ")",
				"<": x + " < " + a, "<=": x + " < " + b, ">": x + " >= " + b, ">=": x + " >= " + a}[f.Op]
			if !ok {
				return refuse(400, "%s can't be filtered with %q and %s.", field.Label, f.Op, token)
			}
			s.where = append(s.where, cond)
			return nil
		}
	}
	var cond string
	switch f.Op {
	case "blank":
		cond = x + " IS NULL"
	case "not_blank":
		cond = x + " IS NOT NULL"
	case "=", "!=", "<", "<=", ">", ">=":
		p, err := bind(f.Value)
		if err != nil {
			return err
		}
		// "=" is written = and not IS, which is what lets a partial index on the column answer it.
		if cond = x + " " + map[string]string{"!=": "IS NOT"}[f.Op] + strings.Trim(f.Op, "!") + " " + p; f.Op == "!=" {
			cond = x + " IS NOT " + p
		} else if blank {
			cond = x + " IS NULL"
		}
	case "contains", "starts":
		text, _ := f.Value.(string)
		pattern := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(text) + "%"
		if f.Op == "contains" {
			pattern = "%" + pattern
		}
		cond = x + " LIKE " + s.arg(pattern) + ` ESCAPE '\'`
	case "includes":
		cond = "instr(';' || " + x + " || ';', ';' || " + s.arg(fmt.Sprint(f.Value)) + " || ';') > 0"
	case "in":
		list, _ := f.Value.([]any)
		if len(list) == 0 || len(list) > 1000 {
			return refuse(400, "Give %s a list of 1 to 1,000 values to be one of.", field.Label)
		}
		params := make([]string, len(list))
		for i, raw := range list {
			if params[i], err = bind(raw); err != nil {
				return err
			}
		}
		cond = x + " IN (" + strings.Join(params, ", ") + ")"
	default:
		return refuse(400, "%q is not a way to filter: use =, !=, <, <=, >, >=, contains, starts, in, includes, blank or not_blank.", f.Op)
	}
	s.where, s.narrow = append(s.where, cond), s.narrow || strings.HasPrefix(x, "r.")
	return nil
}

// key is one thing a list is sorted by.
type key struct {
	expr     string
	desc     bool
	nullable bool
}

func (s *sel) keys(q *Query) ([]key, error) {
	var keys []key
	for _, name := range q.Sort {
		p, desc := strings.CutPrefix(name, "-")
		x, f, err := s.path(p)
		if err != nil {
			return nil, err
		}
		// A lookup sorts by the name of what it points at, a stage by its place in the pipeline.
		if by := map[bool]string{true: ".position", false: ".name"}[f.Type == "stage"]; f.lookup != nil {
			if x, _, err = s.path(p + by); err != nil {
				return nil, err
			}
		}
		if x != "r.id" {
			keys = append(keys, key{x, desc, x != "r.name" && x != `r."created_at"` && x != `r."updated_at"`})
		}
	}
	if len(keys) == 0 {
		switch {
		case q.Scope == "recent":
			keys = append(keys, key{"rv.viewed_at", true, false})
		case q.Scope == "waiting":
			// The person's own first, then the longest wait.
			keys = append(keys, key{fmt.Sprintf("(r.owner_id IS NOT %d)", s.me()), false, false}, key{"wt.since", false, false})
		case q.Bin:
			keys = append(keys, key{"r.deleted_at", true, false})
		case s.root.o.Kind == "talk":
			keys = append(keys, key{"r.occurred_at", true, false})
		case s.root.o.name != nil && (s.free || s.e.Access.Field(s.v, s.root.o.name) != "hidden") || s.root.o.Kind == "base":
			// A page's cursor carries its keys: a name hidden from the reader is no key.
			keys = append(keys, key{"r.name", false, false})
		}
	}
	// The last key is the id. Where the list is in the order of one column of the object's
	// own table that an index leads with, and the registry narrows nothing, the id is read
	// from that table too and the registry's indexes are kept out of it (the +), so SQLite
	// walks that index in order and stops at the page's end.
	id := "r.id"
	if len(keys) == 1 && !s.narrow && s.c.ordered[strings.ReplaceAll(strings.Replace(keys[0].expr, "t.", s.root.o.Table+".", 1), `"`, "")] && strings.HasPrefix(keys[0].expr, "t.") {
		id, s.where[s.object] = "t.id", "+"+s.where[s.object]
	}
	return append(keys, key{id, len(keys) > 0 && keys[len(keys)-1].desc, false}), nil
}

// after is the condition that a row comes after the one a page ended on, in the order of
// the keys, and with it whatever bound lets an index start there.
func (s *sel) after(keys []key, last []any) string {
	var arms []string
	for i, k := range keys {
		var parts []string
		for j, before := range keys[:i] {
			parts = append(parts, before.expr+" IS "+s.arg(last[j]))
		}
		switch {
		case last[i] == nil && k.desc:
			continue // blanks come last going down: nothing follows one
		case last[i] == nil:
			parts = append(parts, k.expr+" IS NOT NULL")
		case k.desc && k.nullable:
			parts = append(parts, "("+k.expr+" < "+s.arg(last[i])+" OR "+k.expr+" IS NULL)")
		case k.desc:
			parts = append(parts, k.expr+" < "+s.arg(last[i]))
		default:
			parts = append(parts, k.expr+" > "+s.arg(last[i]))
		}
		arms = append(arms, "("+strings.Join(parts, " AND ")+")")
	}
	cond := "(" + strings.Join(arms, " OR ") + ")"
	if k := keys[0]; last[0] != nil && !k.desc {
		cond = k.expr + " >= " + s.arg(last[0]) + " AND " + cond
	} else if last[0] != nil && !k.nullable {
		cond = k.expr + " <= " + s.arg(last[0]) + " AND " + cond
	}
	return cond
}

// columns are what a list gives for each record: the fields asked for, and beside a lookup
// the name of what it points at (and what kind of record, where that varies).
func (s *sel) columns(paths []string) ([]column, error) {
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
		if f.lookup != nil && strings.Count(p, ".") < 2 {
			name, _, err := s.path(p + ".name")
			if err != nil {
				// What it points at has a name field hidden from the reader.
				name = "NULL"
			}
			cols = append(cols, column{key: p + ".name", expr: name, f: nameField})
			if f.lookup.Kind == "base" {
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

// prepare makes the statement for a query, up to its conditions.
func (e *Engine) prepare(c *Catalog, v *Viewer, q *Query) (*sel, error) {
	o, err := c.Object(q.Object)
	if err != nil {
		return nil, err
	}
	if o.Kind == "talk" && q.report == nil || o.Kind == "base" && !q.free && !q.Bin {
		return nil, refuse(400, "%s are not listed this way.", o.Plural)
	}
	s := e.sel(c, v, o, q.free)
	s.restrict(q)
	if q.id != 0 {
		s.where = append(s.where, fmt.Sprintf("r.id = %d", q.id))
	}
	s.narrow = s.narrow || q.id != 0 || q.Scope != "" && q.Scope != "all" || q.Words != ""
	me, teams := int64(0), []int64(nil)
	if v != nil {
		me, teams = v.ID, v.Teams
	}
	switch q.Scope {
	case "", "all":
	case "mine":
		s.where = append(s.where, fmt.Sprintf("r.owner_id = %d", me))
	case "my_teams":
		s.where = append(s.where, fmt.Sprintf("r.owner_team_id IS NOT NULL AND r.owner_team_id IN (%s)", ints(append([]int64{0}, teams...))))
	case "team":
		if q.crew == nil {
			return nil, refuse(400, "A list is of all, mine, my_teams, recent or waiting.")
		}
		// The crew's records and their teams' own, as two whole arms, as restrict writes them.
		head := fmt.Sprintf("(r.object_id = %d AND r.deleted_at IS NULL AND ", o.ID)
		s.where = append(s.where, "("+head+fmt.Sprintf("r.owner_id IS NOT NULL AND r.owner_id IN (%s)) OR ", ints(q.crew))+
			head+fmt.Sprintf("r.owner_team_id IS NOT NULL AND r.owner_team_id IN (%s)))", ints(append([]int64{0}, teams...))))
	case "recent":
		s.joins = append(s.joins, fmt.Sprintf("JOIN recent_view rv ON rv.record_id = r.id AND rv.user_id = %d", me))
	case "waiting":
		s.joins = append(s.joins, awaited(s.v.self(), s.e.now()))
	default:
		return nil, refuse(400, "A list is of all, mine, my_teams, recent or waiting.")
	}
	if len(q.Filters) > 50 {
		return nil, refuse(400, "A list takes 50 filters at most.")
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
		s.where, s.narrow = append(s.where, "r.id IN (SELECT rt.record_id FROM tag g JOIN record_tag rt ON rt.tag_id = g.id WHERE g.name = "+s.arg(q.Tag)+")"), true
	}
	if q.Words != "" {
		match := matching(q.Words, false)
		if match == "" {
			s.where = append(s.where, "0")
		} else {
			s.search = true
			s.where = append(s.where, "search MATCH "+s.arg(orNumbered(c, o, q.Words, match)), unindexed)
		}
	}
	return s, nil
}

// unindexed keeps out of a search the records whose object is being written into search
// again: what they hold there may be a field since hidden.
const unindexed = "r.object_id NOT IN (SELECT CAST(about AS INTEGER) FROM job WHERE kind = 'reindex')"

// ranked is the order of what a search finds: best first, a word in a record's name
// counting for ten in its other fields.
const ranked = "bm25(search, 10.0, 1.0)"

// matching turns what a person typed into an FTS5 query: every word, each as the start of
// one. names keeps it to records' names, for a lookup's type-ahead.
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

// listing is the statement for a page of a list, and how to read its rows.
type listing struct {
	query string
	args  []any
	cols  []column
	keys  int  // after the columns: what the page is sorted by, for the next page's start
	paged bool // more pages can follow
	limit int
}

// listSQL is the statement for a page of a list, in two steps. The inner one finds the
// page: the ids, in order, of the records that pass the conditions and the viewer's access,
// reading no more than they need (the registry alone, where nothing asked of the object's
// own table). The outer one then reads the page's columns, for those ids only.
func (e *Engine) listSQL(c *Catalog, v *Viewer, q Query) (*listing, error) {
	s, err := e.prepare(c, v, &q)
	if err != nil {
		return nil, err
	}
	keys, err := s.keys(&q)
	if err != nil {
		return nil, err
	}
	l := &listing{paged: true, limit: q.Limit}
	if l.limit <= 0 || l.limit > 200 {
		l.limit = 50
	}
	if s.search && len(q.Sort) == 0 {
		// Best first, and no further pages: narrow the words instead.
		keys, l.paged = []key{{expr: ranked}}, false
	}
	if q.After != "" {
		var last []any
		raw, err := base64.RawURLEncoding.DecodeString(q.After)
		if err != nil || json.Unmarshal(raw, &last) != nil || len(last) != len(keys) || !l.paged {
			return nil, refuse(400, "That page is no longer there: start the list again.")
		}
		for i, v := range last {
			switch n := v.(type) {
			case float64:
				if n == math.Trunc(n) {
					last[i] = int64(n)
				}
			case []any, map[string]any:
				return nil, refuse(400, "That page is no longer there: start the list again.")
			}
		}
		s.where = append(s.where, s.after(keys, last))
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
	page, args := s.sql(strings.Join(found, ", "), fmt.Sprintf(" ORDER BY %s LIMIT %d", strings.Join(order, ", "), l.limit+1))

	out := e.sel(c, v, s.root.o, q.free)
	out.page, out.prefix, out.where = page, "b", []string{"1"}
	if len(q.Fields) == 0 && len(out.root.o.Views) > 0 {
		// The columns of the object's All view, without what is hidden from the viewer.
		for _, name := range out.root.o.Views[0].Columns {
			if _, _, err := out.path(name); err == nil {
				q.Fields = append(q.Fields, name)
			}
		}
	}
	if l.cols, err = out.columns(q.Fields); err != nil {
		return nil, err
	}
	if o := out.root.o; o.stored() && !q.free && !q.Bin {
		// What the viewer may do with each row, from its registry row already read: the test of
		// change, which for a record that follows another's is that one's.
		may := map[string]string{"": "1", "0": "0"}[out.test(o, "r", true)]
		if may == "" {
			may = out.test(o, "r", true)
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
	l.query, more = out.sql(strings.Join(selects, ", "), " ORDER BY "+strings.Join(sorted, ", "))
	l.args, l.keys = append(args, more...), len(keys)
	return l, nil
}

// List is a page of an object's records; a case's carry the clock its screens draw, and an
// article's whether its draft is what readers see.
func (e *Engine) List(ctx context.Context, v *Viewer, q Query) (*Page, error) {
	page, err := e.list(ctx, e.db, e.Catalog(), v, q)
	switch {
	case err != nil:
		return page, err
	case q.Object == "case":
		return page, e.clocks(ctx, page, q.Fields)
	case q.Object == "article":
		return page, e.edited(ctx, page)
	}
	return page, nil
}

func (e *Engine) list(ctx context.Context, db queryer, c *Catalog, v *Viewer, q Query) (page *Page, err error) {
	l, err := e.listSQL(c, v, q)
	if err != nil {
		return nil, err
	}
	ctx, done := bounded(ctx, &err)
	defer done()
	cols, limit := l.cols, l.limit
	page = &Page{Records: []map[string]any{}}
	var last []any
	o := c.objects[q.Object]
	deletes := o.Kind == "detail" || e.Access.May(v, o, "delete")
	err = each(ctx, db, l.query, l.args, func(rows *sql.Rows) error {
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
				change := values[i] == int64(1)
				record[col.key] = map[string]bool{"change": change, "delete": change && deletes}
			case col.object && values[i] != nil:
				record[col.key] = c.byID[num(values[i])].Name
			case col.object || q.free:
				record[col.key] = values[i]
			default:
				record[col.key] = shown(col.f, values[i])
			}
		}
		page.Records, last = append(page.Records, record), values[len(cols):]
		return nil
	})
	return page, err
}

// Get is one record, with the fields asked for, or every field the viewer may see, and in
// _may whether they may change it and delete it.
func (e *Engine) Get(ctx context.Context, v *Viewer, object string, id int64, fields []string) (map[string]any, error) {
	return e.get(ctx, v, object, id, fields)
}

// get is one record, with what the viewer may do with it as every row of a list has it.
func (e *Engine) get(ctx context.Context, v *Viewer, object string, id int64, fields []string) (map[string]any, error) {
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
	page, err := e.list(ctx, e.db, c, v, Query{Object: object, Fields: fields, id: id, Sort: []string{"id"}})
	if err != nil {
		return nil, err
	}
	if len(page.Records) == 0 {
		return nil, refuse(404, "There's no such %s, or it isn't yours to see.", strings.ToLower(o.Label))
	}
	if object == "article" {
		err = e.edited(ctx, page)
	}
	return page.Records[0], err
}

// reach is one value of one record, at the end of a path from it. With no viewer it is the
// engine's own read, for a formula; for a viewer, it is blank where a field on the way is
// hidden from them or a record on the way is not theirs to read.
func (e *Engine) reach(ctx context.Context, db queryer, c *Catalog, v *Viewer, o *Object, id int64, path string) (any, error) {
	s := e.sel(c, v, o, v == nil)
	x, _, err := s.path(path)
	var hidden *Error
	if v != nil && errors.As(err, &hidden) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	s.where = append(s.where, fmt.Sprintf("r.id = %d", id))
	if o.Kind != "kit" {
		s.where = append(s.where, "r.deleted_at IS NULL")
	}
	if t := s.test(o, "r", false); t != "" {
		s.where = append(s.where, t)
	}
	query, args := s.sql(x, "")
	var got any
	if err := db.QueryRowContext(ctx, query, args...).Scan(&got); err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	return got, nil
}

// Sees says the viewer may be told of an event: that they may read the record it is about,
// in the bin or not, or some record of the object it is about.
func (e *Engine) Sees(ctx context.Context, v *Viewer, ev Event) bool {
	c := e.Catalog()
	o := c.objects[ev.Object]
	switch {
	case ev.Object == "catalog":
		return true
	case ev.Object == "notification" || ev.Object == "unfiled":
		return ev.ID == 0 || v != nil && v.ID == ev.ID
	case ev.Object == "connection" || ev.Object == "sequence" || ev.Object == "same" || ev.Object == "enrichment" || ev.Object == "prospect" || ev.Object == "playbook":
		return v != nil && v.ID != 0
	case ev.Object == "activity" && ev.ID != 0:
		return e.hears(ctx, v, ev.ID)
	case o == nil || o.RemovedAt != "":
		return false
	case ev.ID == 0:
		return e.readable(c, v, o)
	}
	s := e.sel(c, v, o, false)
	may := s.test(o, "r", false)
	if may == "" || may == "0" {
		return may == ""
	}
	s.where = append(s.where, fmt.Sprintf("r.id = %d", ev.ID), may)
	query, args := s.sql("1", "")
	var one int
	return e.db.QueryRowContext(ctx, query, args...).Scan(&one) == nil
}

// Totals is how many records a query finds, the sums of its number and money fields, and
// the same for each value of a field when grouped: a list's foot and a board's columns.
type Totals struct {
	Count  int64          `json:"count"`
	Sums   map[string]any `json:"sums,omitempty"`
	Groups []*Group       `json:"groups,omitempty"`
}

type Group struct {
	Value   any              `json:"value"`
	Label   string           `json:"label"`
	Count   int64            `json:"count"`
	Sums    map[string]any   `json:"sums,omitempty"`
	Records []map[string]any `json:"records,omitempty"`
	Next    string           `json:"next,omitempty"`
}

// totalsSQL is the statement for a query's count and sums, by group when one is named.
func (e *Engine) totalsSQL(c *Catalog, v *Viewer, q Query, sums []string, group string) (string, []any, *Field, error) {
	q.total = true
	s, err := e.prepare(c, v, &q)
	if err != nil {
		return "", nil, nil, err
	}
	selects, tail := []string{"count(*)"}, ""
	for _, name := range sums {
		x, f, err := s.path(name)
		if err != nil {
			return "", nil, nil, err
		}
		if as := f.as(); as != "number" && as != "currency" && as != "percent" {
			return "", nil, nil, refuse(400, "%s is not a number, so it has no sum.", f.Label)
		}
		selects = append(selects, "sum("+x+")")
	}
	var by *Field
	if group != "" {
		x, f, err := s.path(group)
		if err != nil {
			return "", nil, nil, err
		}
		selects, tail, by = append([]string{x}, selects...), " GROUP BY 1", f
	}
	if !s.narrow && !s.root.joined && len(s.joins) == 0 && len(s.where) == 2 && s.root.o.stored() {
		// Every record of the object, counted from the registry: by an index, which SQLite
		// takes for dearer than reading the whole table and is twice as quick.
		s.hint = " INDEXED BY record_created"
	}
	query, args := s.sql(strings.Join(selects, ", "), tail)
	return query, args, by, nil
}

func (e *Engine) Totals(ctx context.Context, v *Viewer, q Query, sums []string, group string) (_ *Totals, err error) {
	c := e.Catalog()
	query, args, by, err := e.totalsSQL(c, v, q, sums, group)
	if err != nil {
		return nil, err
	}
	ctx, done := bounded(ctx, &err)
	defer done()
	total := &Totals{Sums: map[string]any{}}
	found := map[any]*Group{}
	err = each(ctx, e.db, query, args, func(rows *sql.Rows) error {
		g := &Group{Sums: map[string]any{}}
		values := make([]any, len(sums))
		into := []any{&g.Count}
		if by != nil {
			into = []any{&g.Value, &g.Count}
		}
		for i := range values {
			into = append(into, &values[i])
		}
		if err := rows.Scan(into...); err != nil {
			return err
		}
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
	if err != nil || by == nil {
		return total, err
	}
	// A board has a column for each stage and each value there is, in their order, records
	// or none; then whatever else the records hold.
	take := func(value any, label string) {
		g := found[value]
		if g == nil {
			g = &Group{Value: value, Sums: map[string]any{}}
		}
		delete(found, value)
		g.Label, g.Value = label, shown(by, value)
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
	case by.as() == "picklist":
		for _, pv := range by.Values {
			if pv.Active || found[pv.Value] != nil {
				take(pv.Value, pv.Label)
			}
		}
	}
	for value := range found {
		take(value, fmt.Sprint(shown(by, value)))
	}
	return total, nil
}

// Board is Totals by a field with the first records of each group: a board's columns.
func (e *Engine) Board(ctx context.Context, v *Viewer, q Query, sums []string, group string, each int) (*Totals, error) {
	// A column is one list read, so a board's columns are the few of a stage or a picklist.
	if o := e.Catalog().objects[q.Object]; o != nil {
		if f := o.byName[group]; f == nil || f.Type != "stage" && f.as() != "picklist" {
			return nil, refuse(400, "A board's columns are a stage or a picklist of %s.", strings.ToLower(o.Plural))
		}
	}
	total, err := e.Totals(ctx, v, q, sums, group)
	if err != nil {
		return nil, err
	}
	for _, g := range total.Groups {
		if g.Count == 0 {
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

// RelatedList is the records of one object that look up to a record.
type RelatedList struct {
	Object  string           `json:"object"`
	Field   string           `json:"field"`
	Label   string           `json:"label"`
	Count   int64            `json:"count"`
	Records []map[string]any `json:"records"`
	Next    string           `json:"next,omitempty"`
}

// Related is a record's related lists: for each lookup that points at its object, the
// first records that point at it, with the columns of their All view, and how many there are.
func (e *Engine) Related(ctx context.Context, v *Viewer, object string, id int64, limit int) ([]RelatedList, error) {
	if _, err := e.get(ctx, v, object, id, []string{"id"}); err != nil {
		return nil, err
	}
	c := e.Catalog()
	lists := []RelatedList{}
	for _, r := range c.objects[object].Related {
		child := c.objects[r.Object]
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

// Hit is a record a search found.
type Hit struct {
	ID     int64  `json:"id"`
	Object string `json:"object"`
	Name   string `json:"name"`
	// Title is what a record named by a number (a case) is called by: its subject.
	Title string `json:"title,omitempty"`
	// Said is the message the words were found in, when they were found in what was said on
	// the record and not in the record itself.
	Said *Found `json:"said,omitempty"`
}

// Found is a message a search found: its item, its kind (email, note, call, ..) and the words
// around what matched.
type Found struct {
	Item    int64  `json:"item"`
	Kind    string `json:"kind"`
	Excerpt string `json:"excerpt"`
	At      string `json:"at"` // when it was said
	By      string `json:"by"` // who said it: the colleague who wrote it, or the name it came from
}

// Find searches records by their names and searchable fields: across every object, or in
// one. names is a lookup's type-ahead: what the names start with. It is one statement, the
// index joined to the registry with what the viewer may see, then the limit.
func (e *Engine) Find(ctx context.Context, v *Viewer, words, object string, names bool, limit int) (_ []Hit, err error) {
	ctx, done := bounded(ctx, &err)
	defer done()
	c := e.Catalog()
	hits := []Hit{}
	o, err := c.Object(cmp.Or(object, "record"))
	if err != nil || matching(words, names) == "" {
		return hits, err
	}
	if o.name != nil && o.name.Type == "auto_number" && names {
		// A record named by a number (a case) is found by what people type for it: its number
		// as 3 or #3, or the words it holds, its subject.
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
			hits = append(hits, Hit{ID: num(r["id"]), Object: object, Name: str(r["name"])})
		}
		return hits, nil
	}
	query, args := e.findSQL(c, v, o, words, names, limit)
	err = each(ctx, e.db, query, args, func(rows *sql.Rows) error {
		var h Hit
		var kind int64
		if err := rows.Scan(&h.ID, &kind, &h.Name); err != nil {
			return err
		}
		h.Object, h.Name = c.byID[kind].Name, e.called(v, c.byID[kind], h.Name)
		hits = append(hits, h)
		return nil
	})
	if err != nil || names {
		return hits, err
	}
	if len(hits) < limit {
		if hits, err = e.findSaid(ctx, c, v, o, words, limit, hits); err != nil {
			return nil, err
		}
	}
	return hits, e.titled(ctx, v, hits)
}

// titled gives each hit named by a number its subject, read as the viewer may read it.
func (e *Engine) titled(ctx context.Context, v *Viewer, hits []Hit) error {
	c, ids := e.Catalog(), map[string][]any{}
	for _, h := range hits {
		if x := c.objects[h.Object]; x != nil && x.name != nil && x.name.Type == "auto_number" && x.byName["subject"] != nil {
			ids[h.Object] = append(ids[h.Object], h.ID)
		}
	}
	for object, in := range ids {
		page, err := e.List(ctx, v, Query{Object: object, Fields: []string{"subject"}, Filters: []Filter{{"id", "in", in}}, Limit: len(in)})
		if err != nil {
			return err
		}
		for _, r := range page.Records {
			for i := range hits {
				if hits[i].Object == object && hits[i].ID == num(r["id"]) {
					hits[i].Title = str(r["subject"])
				}
			}
		}
	}
	return nil
}

// numberedAs is what was typed for a record named by a number, a case's 529 or #529, as each
// such object of o's family writes its names ("00529"): none when it is not a number.
func numberedAs(c *Catalog, o *Object, words string) []string {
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

// orNumbered lets an FTS query also find a record by its number, written as its name is.
func orNumbered(c *Catalog, o *Object, words, match string) string {
	for _, n := range numberedAs(c, o, words) {
		match = fmt.Sprintf(`(%s) OR name : "%s"`, match, strings.ReplaceAll(n, `"`, ""))
	}
	return match
}

// findSaid adds to what a search found the records whose conversations hold the words: only
// messages the viewer may hear (never a private thread or a note they may not read), on
// records they may read, each record once, with the message that matched.
func (e *Engine) findSaid(ctx context.Context, c *Catalog, v *Viewer, o *Object, words string, limit int, hits []Hit) ([]Hit, error) {
	s := e.sel(c, v, c.objects["record"], false)
	kinds := []int64{0}
	for _, x := range c.family(o) {
		kinds = append(kinds, x.ID)
	}
	query := fmt.Sprintf(`SELECT lr.id, lr.object_id, lr.name, i.id, i.kind, i.body, i.occurred_at,
		coalesce((SELECT name FROM _user WHERE id = i.created_by), (SELECT x.name FROM participant p JOIN endpoint x ON x.id = p.endpoint_id WHERE p.item_id = i.id AND p.role = 'from' LIMIT 1), '') FROM item_search JOIN item i ON i.id = item_search.rowid JOIN conversation c ON c.id = i.conversation_id
		JOIN conversation_link l ON l.conversation_id = c.id JOIN record lr ON lr.id = l.record_id AND lr.deleted_at IS NULL
		WHERE item_search MATCH ? AND lr.object_id IN (%s) AND (%s) IS 1 AND (%s) IS 1 ORDER BY item_search.rank, i.id DESC LIMIT 200`, ints(kinds), s.heard("c", "i"), s.whichever("lr"))
	seen := map[int64]bool{}
	for _, h := range hits {
		seen[h.ID] = true
	}
	terms := strings.FieldsFunc(strings.ToLower(words), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	err := each(ctx, e.db, query, append([]any{matching(words, false)}, s.args...), func(rows *sql.Rows) error {
		var h Hit
		var kind int64
		var body string
		said := &Found{}
		if err := rows.Scan(&h.ID, &kind, &h.Name, &said.Item, &said.Kind, &body, &said.At, &said.By); err != nil {
			return err
		}
		if seen[h.ID] || len(hits) >= limit {
			return nil
		}
		seen[h.ID] = true
		said.Excerpt = excerpt(body, terms)
		h.Object, h.Name, h.Said = c.byID[kind].Name, e.called(v, c.byID[kind], h.Name), said
		hits = append(hits, h)
		return nil
	})
	return hits, err
}

// excerpt is about 120 characters of a message around the first word that matched.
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

// Binned is the Recycle Bin: what was deleted, newest first, without what went with it,
// limit at most (200 unless set lower), and who deleted it.
func (e *Engine) Binned(ctx context.Context, v *Viewer, limit int) ([]map[string]any, error) {
	if limit <= 0 || limit > 200 {
		limit = 200
	}
	c := e.Catalog()
	s := e.sel(c, v, c.objects["record"], false)
	s.restrict(&Query{Bin: true})
	s.joins = append(s.joins, `LEFT JOIN "_user" u ON u.id = r.deleted_by`)
	query, args := s.sql("r.id, r.object_id, r.name, r.deleted_at, r.deleted_by, u.name", fmt.Sprintf(" ORDER BY r.deleted_at DESC, r.id DESC LIMIT %d", limit))
	binned := []map[string]any{}
	err := each(ctx, e.db, query, args, func(rows *sql.Rows) error {
		var id, kind int64
		var name, at string
		var by, who any
		err := rows.Scan(&id, &kind, &name, &at, &by, &who)
		binned = append(binned, map[string]any{"id": id, "object": c.byID[kind].Name, "name": e.called(v, c.byID[kind], name), "deleted_at": at, "deleted_by": by, "deleted_by.name": who})
		return err
	})
	return binned, err
}

func (e *Engine) findSQL(c *Catalog, v *Viewer, o *Object, words string, names bool, limit int) (string, []any) {
	s := e.sel(c, v, o, false)
	s.restrict(&Query{})
	s.search = true
	match := matching(words, names)
	if !names {
		match = orNumbered(c, o, words, match)
	}
	s.where = append(s.where, "search MATCH "+s.arg(match), unindexed)
	if names {
		// A lookup's type-ahead takes the first names that match, and does not rank them all.
		return s.sql("r.id, r.object_id, r.name", fmt.Sprintf(" LIMIT %d", limit))
	}
	return s.sql("r.id, r.object_id, r.name", fmt.Sprintf(" ORDER BY %s%s LIMIT %d", overLast(c), ranked, limit))
}

// overLast puts what is over (a solved or closed case, a won or lost deal) after open work,
// each in the order the search ranks it: the case being worked on is never behind old ones.
func overLast(c *Catalog) string {
	over := map[string][]int64{}
	for _, p := range c.Pipelines {
		for _, st := range p.Stages {
			if slices.Contains([]string{"won", "lost", "solved", "closed"}, st.Category) {
				over[p.Object] = append(over[p.Object], st.ID)
			}
		}
	}
	var whens []string
	for name, ids := range over {
		o := c.objects[name]
		if f := o.byName["stage_id"]; f != nil && !o.unregistered() {
			whens = append(whens, fmt.Sprintf("WHEN %d THEN (SELECT %s FROM %s WHERE id = r.id) IN (%s)", o.ID, ident(f.Column), ident(o.Table), ints(ids)))
		}
	}
	if len(whens) == 0 {
		return ""
	}
	slices.Sort(whens)
	return "CASE r.object_id " + strings.Join(whens, " ") + " ELSE 0 END, "
}

// readFor is the longest a read of records may take, so that one person's filter on a field
// no index answers, over millions of records, cannot hold a small server's reads.
var readFor = 2 * time.Second

// bounded gives a read its time, and when done turns running out of it into a sentence.
func bounded(ctx context.Context, err *error) (context.Context, func()) {
	timed, cancel := context.WithTimeout(ctx, readFor)
	return timed, func() {
		if *err != nil && errors.Is(*err, context.DeadlineExceeded) && ctx.Err() == nil {
			*err = refuse(400, "Too many matches to read at once. Add a filter to narrow them.")
		}
		cancel()
	}
}

// awaited is the join that keeps a list to the records a customer's mail waits on an answer
// at: a mail thread linked to the record, which the reader may read, whose last message came
// in within the last 14 days, with nothing of ours after it, not even waiting to go; since is
// when the oldest of those came.
func awaited(me int64, now string) string {
	from, _ := time.Parse(time.RFC3339, now)
	return fmt.Sprintf(`JOIN (SELECT l.record_id, min(c.last_item_at) AS since FROM conversation_link l
		JOIN conversation c ON c.id = l.conversation_id AND c.kind = 'email' AND (c.private_user_id IS NULL OR c.private_user_id = %d) AND c.last_item_at >= '%s'
		WHERE (SELECT i.direction FROM item i WHERE i.conversation_id = c.id ORDER BY i.occurred_at DESC, i.id DESC LIMIT 1) = 'in'
		GROUP BY l.record_id) wt ON wt.record_id = r.id`, me, from.AddDate(0, 0, -14).UTC().Format(time.RFC3339))
}
