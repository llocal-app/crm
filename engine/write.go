package engine

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
)

// Change is one record being made or changed, as a step registered with Before sees it.
type Change struct {
	Object *Object
	ID     int64
	New    bool
	Old    map[string]any // its stored values before, by field name; nil for a new record
	Values map[string]any // its stored values as they will be: a step may set any of them
	// Columns are columns of the object's own table that are no field: the engine's own.
	Columns map[string]any
	// Viewer is who makes the change: nil for nobody.
	Viewer *Viewer
	// input is what was sent to change it, which an Ask may hold until answered.
	input map[string]any
	// Event is deleted or restored when the record went to the Recycle Bin or came back; empty for a save.
	Event string

	problems []FieldError
}

// Changed says the write changes a field's value.
func (c *Change) Changed(field string) bool { return !same(c.Old[field], c.Values[field]) }

// work is one transaction of writes on the kit's one writer.
type work struct {
	e      *Engine
	c      *Catalog
	v      *Viewer
	ctx    context.Context
	tx     *sql.Tx
	now    string
	events []Event
	// stale are the roll-ups to work out again before the transaction ends.
	stale map[stale]bool
	// touched are the changes it made, whose tallies are worked out again before it ends.
	touched []*Change
	// held says, for each change an Ask held, whom it was sent to; self are the flows whose
	// Ask the person making the change would answer, so it is made and noted as theirs.
	held []string
	self []int64
	// filling is the record an agent's company data fill changes: each field it changes keeps
	// its history, tracked or not, long text's words too, so Undo can take it back.
	filling int64
	// heard are the activities it wrote, which may start flows once their links are made.
	heard []int64
}

type stale struct {
	rollup *Field
	parent int64
}

func (e *Engine) write(ctx context.Context, v *Viewer, do func(*work) error) error {
	if w, ok := ctx.Value(joined{}).(*work); ok && w.e == e {
		return w.within(ctx, v, do)
	}
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	w := &work{e: e, c: e.Catalog(), v: v, ctx: ctx, tx: tx, now: e.now(), stale: map[stale]bool{}}
	if err := do(w); err != nil {
		return err
	}
	if err := w.hear(); err != nil {
		return err
	}
	if err := w.rollUp(); err != nil {
		return err
	}
	if err := w.retally(); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if held, ok := ctx.Value(heldKey{}).(*[]string); ok {
		*held = append(*held, w.held...)
	}
	e.Changed(w.events...)
	return nil
}

func (w *work) exec(query string, args ...any) error {
	if _, err := w.tx.ExecContext(w.ctx, query, args...); err != nil {
		return fmt.Errorf("%w: %s", err, query)
	}
	return nil
}

func (w *work) me() any {
	if w.v == nil || w.v.ID == 0 {
		return nil
	}
	return w.v.ID
}

// tellable says a refusal may name another record the viewer may read: they are a person, or an
// import's report an Admin reads; never a stranger at a web form, a mail or a booking page.
func (w *work) tellable() bool {
	return w.v != nil && (w.v.ID != 0 || w.v.Through == "import")
}

func (w *work) through() any {
	if w.v == nil || w.v.Through == "" {
		return nil
	}
	return w.v.Through
}

// row is a record as it is stored, in the bin or not: every field that has a column, by
// name, with _object, _name and _deleted_at beside them. how is whose read it is: "read"
// or "change" for the viewer's, "" for the engine's own. nil: not there, or not theirs.
func (w *work) row(o *Object, id int64, how string) (map[string]any, error) {
	query, args, keys := w.e.rowSQL(w.c, w.v, o, id, how)
	values, into := make([]any, len(keys)), make([]any, len(keys))
	for i := range values {
		into[i] = &values[i]
	}
	if err := w.tx.QueryRowContext(w.ctx, query, args...).Scan(into...); err != nil {
		return nil, ignore(err, sql.ErrNoRows)
	}
	row := make(map[string]any, len(keys))
	for i, k := range keys {
		row[k] = values[i]
	}
	return row, nil
}

func (e *Engine) rowSQL(c *Catalog, v *Viewer, o *Object, id int64, how string) (string, []any, []string) {
	s := e.sel(c, v, o, how == "")
	s.restrict(&Query{any: true, Change: how == "change"})
	s.where = append(s.where, fmt.Sprintf("r.id = %d", id))
	keys, cols := []string{"id", "_object", "_name", "_deleted_at"}, []string{"r.id", "r.object_id", "r.name", "r.deleted_at"}
	for _, f := range o.Fields {
		if f.Column != "" {
			keys, cols = append(keys, f.Name), append(cols, s.column(s.root, f))
		}
	}
	query, args := s.sql(strings.Join(cols, ", "), "")
	return query, args, keys
}

// mine finds a record the viewer is about to change or delete, and refuses with the right
// sentence when it is not there, in the bin, or not theirs to change.
func (w *work) mine(object string, id int64) (*Object, map[string]any, error) {
	o, err := w.c.Object(object)
	if err != nil {
		return nil, nil, err
	}
	if !o.stored() {
		return nil, nil, refuse(400, "%s can't be changed here.", o.Plural)
	}
	row, err := w.row(o, id, "change")
	if err == nil && row != nil && row["_deleted_at"] == nil {
		err = w.pending(o, id)
	}
	if err != nil || row != nil && row["_deleted_at"] == nil {
		return o, row, err
	}
	if seen, err := w.row(o, id, "read"); err != nil || seen == nil || seen["_deleted_at"] != nil {
		return nil, nil, cmpErr(err, refuse(404, "There's no such %s.", strings.ToLower(o.Label)))
	}
	return nil, nil, refuse(403, "You can't change this %s.", strings.ToLower(o.Label))
}

func cmpErr(err error, or error) error {
	if err != nil {
		return err
	}
	return or
}

// take reads what was sent into the change, a field at a time. What is wrong with it, and
// what the viewer may not set, is kept to be said with everything else that is wrong.
func (w *work) take(ch *Change, input map[string]any) {
	problems := &ch.problems
	for _, name := range slices.Sorted(maps.Keys(input)) {
		f := ch.Object.byName[name]
		access := ""
		if f != nil {
			access = w.e.Access.Field(w.v, f)
		}
		switch {
		case f == nil || access == "hidden":
			*problems = append(*problems, FieldError{name, fmt.Sprintf("%s have no field called %s.", ch.Object.Plural, name)})
			continue
		case f.Column == "" || f.ReadOnly && f.manual == nil:
			*problems = append(*problems, FieldError{name, f.Label + " is worked out, not set."})
			continue
		case access == "read_only":
			*problems = append(*problems, FieldError{name, "You can't change " + f.Label + "."})
			continue
		}
		v, err := w.c.value(f, input[name], false)
		if err != nil {
			*problems = append(*problems, FieldError{name, err.Error()})
			continue
		}
		ch.Values[name] = v
	}
}

var numbered = regexp.MustCompile(`\{(0+)\}`)

// defaults fills what a new record was not given: a field's default, a picklist's, the
// first stage of the object's default pipeline, the next number, and the viewer as its owner.
func (w *work) defaults(ch *Change) error {
	o := ch.Object
	for _, f := range o.Fields {
		if _, given := ch.Values[f.Name]; given || f.Column == "" {
			continue
		}
		switch {
		case strings.HasPrefix(f.Default, "="):
			formula, err := Parse(f.Default[1:], formulas{c: w.c}, Place{Object: o.Name, Gives: gives[f.as()], User: true})
			if err != nil {
				return fmt.Errorf("the default of %s: %w", f.Label, err)
			}
			v, err := formula.Eval(w.e.on(w.ctx, w.tx, w.c, w.v, o, ch.Values, nil))
			if err != nil {
				return err
			}
			if ch.Values[f.Name], err = w.c.parse(f, v, true); err != nil {
				return err
			}
		case f.Default != "":
			var err error
			if ch.Values[f.Name], err = w.c.value(f, f.Default, true); err != nil {
				return err
			}
		case f.Type == "picklist":
			for _, v := range f.Values {
				if v.Default && v.Active {
					ch.Values[f.Name] = v.Value
				}
			}
		case f.Type == "stage":
			for _, p := range w.c.Pipelines {
				for _, st := range p.Stages {
					if p.Object == o.Name && p.Default && st.Active && ch.Values[f.Name] == nil {
						ch.Values[f.Name] = st.ID
					}
				}
			}
		case f.Type == "auto_number":
			var n int64
			if err := w.tx.QueryRowContext(w.ctx, `UPDATE _field SET next_number = coalesce(next_number, 1) + 1 WHERE id = ? RETURNING next_number - 1`, f.ID).Scan(&n); err != nil {
				return err
			}
			ch.Values[f.Name] = numbered.ReplaceAllStringFunc(f.Format, func(zeros string) string { return fmt.Sprintf("%0*d", len(zeros)-2, n) })
		case f.Name == "owner_id" && f.object.Name == "record" && ch.Values["owner_team_id"] == nil:
			ch.Values[f.Name] = w.me()
		}
	}
	return nil
}

// Create makes a record and answers its id.
func (e *Engine) Create(ctx context.Context, v *Viewer, object string, values map[string]any) (id int64, err error) {
	err = e.write(ctx, v, func(w *work) error {
		id, err = w.create(object, values)
		return err
	})
	return id, err
}

func (w *work) create(object string, input map[string]any) (int64, error) {
	o, err := w.c.Object(object)
	if err != nil {
		return 0, err
	}
	if !o.stored() {
		return 0, refuse(400, "%s are not made here.", o.Plural)
	}
	if o.Kind == "record" && !w.e.Access.May(w.v, o, "create") {
		return 0, refuse(403, "You can't make %s.", strings.ToLower(o.Plural))
	}
	ch := &Change{Object: o, New: true, Values: map[string]any{}, Columns: map[string]any{}, Viewer: w.v, input: input}
	w.take(ch, input)
	if err := w.defaults(ch); err != nil {
		return 0, err
	}
	// A case someone makes for themselves is with their team, so it stands in that team's queue,
	// unless they named another team or none.
	if _, named := input["owner_team_id"]; o.Name == "case" && !named && w.v.Through != "import" && ch.Values["owner_id"] == w.me() {
		for _, team := range w.v.Teams {
			if slices.Contains(o.Teams, team) {
				ch.Values["owner_team_id"] = team
				break
			}
		}
	}
	res, err := w.tx.ExecContext(w.ctx, `INSERT INTO record (object_id, owner_id, owner_team_id, created_at, created_by, created_through, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, o.ID, ch.Values["owner_id"], ch.Values["owner_team_id"], w.now, w.me(), w.through(), w.now, w.me())
	if err != nil {
		return 0, mended(err, o)
	}
	ch.ID, _ = res.LastInsertId()
	return ch.ID, w.settle(ch)
}

// Update changes a record's fields. was is what the person saw of the fields they are
// changing: where one of them has since become something else, the change is refused,
// field by field, so two people editing one record never silently overwrite each other.
func (e *Engine) Update(ctx context.Context, v *Viewer, object string, id int64, values, was map[string]any) error {
	return e.write(ctx, v, func(w *work) error { return w.update(object, id, values, was) })
}

func (w *work) update(object string, id int64, input, was map[string]any) error {
	o, old, err := w.mine(object, id)
	if err != nil {
		return err
	}
	ch := &Change{Object: o, ID: id, Old: old, Values: maps.Clone(old), Columns: map[string]any{}, Viewer: w.v, input: input}
	w.take(ch, input)
	for _, f := range o.Fields {
		if f.manual != nil && old[f.manual.Name] == int64(0) && ch.Changed(f.Name) {
			return refusingOn(f.Name, i18n.T("record.products_total", "This {object, lower}’s {field, lower} is its products’ total. Change a product to change it.", "object", o.Label, "field", f.Label))
		}
	}
	var clashes []FieldError
	for _, name := range slices.Sorted(maps.Keys(was)) {
		f := o.byName[name]
		if _, changing := input[name]; f == nil || !changing {
			continue
		}
		seen, err := w.c.value(f, was[name], true)
		if err != nil {
			return refuse(400, "What was says %s was is not a value it can hold. Read the record again, then save.", f.Label)
		}
		if !same(seen, old[name]) && !same(ch.Values[name], old[name]) {
			clashes = append(clashes, FieldError{name, fmt.Sprintf("%s was changed while you were editing: it is now %v. Check it, then save again.", f.Label, cmpAny(shown(f, old[name]), "blank"))})
		}
	}
	if len(clashes) > 0 {
		return &Error{Status: 409, Fields: clashes}
	}
	return w.settle(ch)
}

func cmpAny(v, or any) any {
	if v == nil {
		return or
	}
	return v
}

// settle finishes a create or a change: the object's own steps, every check, the rows, the
// registry's copy of the name, history, search and the roll-ups above it.
func (w *work) settle(ch *Change) error {
	o := ch.Object
	ch.Values["id"] = ch.ID
	for _, step := range w.e.before[o.Name] {
		if err := step(w.ctx, w.tx, ch); err != nil {
			return err
		}
	}
	var changed []*Field
	problems := ch.problems
	for _, f := range o.Fields {
		if f.Column == "" {
			continue
		}
		if ch.Changed(f.Name) {
			changed = append(changed, f)
		}
		// A change by someone a required field is hidden from is not refused over it: that would
		// tell them it is blank.
		if f.Required && ch.Values[f.Name] == nil && (ch.New || w.e.Access.Field(w.v, f) != "hidden") {
			problems = append(problems, FieldError{f.Name, f.Label + " is needed."})
		}
	}
	if !ch.New && len(changed) == 0 && len(ch.Columns) == 0 && len(problems) == 0 {
		return nil
	}
	unread := false // a lookup points at something the viewer may not read
	for _, f := range changed {
		v := ch.Values[f.Name]
		if v == nil {
			continue
		}
		if id, _ := v.(int64); f.lookup != nil {
			if ok, err := w.points(o, f, id); err != nil {
				return err
			} else if !ok {
				unread = true
				problems = append(problems, FieldError{f.Name, fmt.Sprintf("%s: there's no such %s, or it isn't yours to see.", f.Label, strings.ToLower(f.lookup.Label))})
			}
		}
		if f.Unique {
			rows, err := table(w.ctx, w.tx, fmt.Sprintf(`SELECT r.id, r.name, r.deleted_at FROM %s t JOIN record r ON r.id = t.id WHERE t.%s = ? AND t.id <> ? LIMIT 1`,
				ident(f.object.Table), ident(f.Column)), v, ch.ID)
			if err != nil {
				return err
			}
			var seen map[string]any
			if len(rows) > 0 && rows[0]["deleted_at"] != nil && w.tellable() {
				if seen, err = w.row(o, num(rows[0]["id"]), "read"); err != nil {
					return err
				}
			}
			if seen != nil {
				problems = append(problems, FieldError{f.Name, fmt.Sprintf("%s: %s, which is in the Recycle Bin, has this value. Restore it, or use another.", f.Label,
					cmp.Or(w.e.called(w.v, o, str(rows[0]["name"])), fmt.Sprint("record ", rows[0]["id"])))})
			} else if len(rows) > 0 {
				problems = append(problems, FieldError{f.Name, fmt.Sprintf("Another %s already has this %s.", strings.ToLower(o.Label), f.Label)})
			}
		}
	}
	if team, ok := ch.Values["owner_team_id"].(int64); ok && ch.Changed("owner_team_id") && !slices.Contains(o.Teams, team) {
		problems = append(problems, FieldError{"owner_team_id", fmt.Sprintf("%s can't be with that team: Setup says which teams may hold them.", o.Plural)})
	}
	for _, f := range o.Fields {
		// Where either of the two is hidden from the viewer, a refusal would tell them its value.
		if ctl := f.controlling; ctl != nil && ch.Values[f.Name] != nil && (ch.Changed(f.Name) || ch.Changed(ctl.Name)) &&
			w.e.Access.Field(w.v, f) != "hidden" && w.e.Access.Field(w.v, ctl) != "hidden" {
			if bad := f.unoffered(ch.Values[f.Name], ch.Values[ctl.Name]); bad != "" {
				problems = append(problems, FieldError{f.Name, fmt.Sprintf("%s can't be %s when %s is %v.", f.Label, bad, ctl.Label, cmpAny(ch.Values[ctl.Name], "blank"))})
			}
		}
	}
	if o.Kind == "detail" && o.parent != nil && (ch.New || ch.Changed(o.parent.Name)) {
		// What belongs to another record is made and moved by whoever may change that one.
		if id, ok := ch.Values[o.parent.Name].(int64); ok {
			if row, err := w.row(o.parent.lookup, id, "change"); err != nil {
				return err
			} else if row == nil || row["_deleted_at"] != nil {
				return refuse(403, "You can't change that %s, so you can't add to it.", strings.ToLower(o.parent.lookup.Label))
			}
		}
	}
	on := w.e.on(w.ctx, w.tx, w.c, w.v, o, ch.Values, ch.Old)
	for _, r := range o.rules() {
		// A rule's answer about a record the viewer may not read would tell them of it.
		if !r.Active || r.criteria == nil || unread {
			continue
		}
		broken, err := r.criteria.Eval(on)
		if err != nil {
			return fmt.Errorf("the rule %s: %w", r.Name, err)
		}
		if broken == true && w.e.Hides(w.v, o, r) {
			problems = append(problems, FieldError{"", i18n.T("record.rule_unseen", "A rule stops this, about something your role can’t see. Ask an Admin.").String()})
		} else if broken == true {
			problems = append(problems, FieldError{r.Field, r.Message})
		}
	}
	if len(problems) > 0 {
		// In the order the fields are on the object, so a form's first problem is its first.
		at := func(p FieldError) int {
			return slices.IndexFunc(o.Fields, func(f *Field) bool { return f.Name == p.Field })
		}
		slices.SortStableFunc(problems, func(a, b FieldError) int { return at(a) - at(b) })
		return &Error{Status: 400, Fields: problems}
	}
	if held, err := w.holds(ch, ch.input); err != nil || held {
		return err
	}

	var own, registry []string
	var ownArgs, registryArgs []any
	for _, f := range changed {
		if f.object.Name == "record" {
			registry, registryArgs = append(registry, ident(f.Column)), append(registryArgs, ch.Values[f.Name])
		} else {
			own, ownArgs = append(own, ident(f.Column)), append(ownArgs, ch.Values[f.Name])
		}
	}
	for _, col := range slices.Sorted(maps.Keys(ch.Columns)) {
		own, ownArgs = append(own, ident(col)), append(ownArgs, ch.Columns[col])
	}
	var err error
	switch {
	case ch.New:
		err = w.exec(fmt.Sprintf(`INSERT INTO %s (%s) VALUES (?%s)`, ident(o.Table), strings.Join(append([]string{"id"}, own...), ", "), strings.Repeat(", ?", len(own))),
			append([]any{ch.ID}, ownArgs...)...)
	case len(own) > 0:
		err = w.exec(fmt.Sprintf(`UPDATE %s SET %s = ? WHERE id = ?`, ident(o.Table), strings.Join(own, " = ?, ")), append(ownArgs, ch.ID)...)
	}
	if err != nil {
		return mended(err, o)
	}
	if ch.New {
		// What the columns' own defaults filled in is part of the record too.
		if ch.Values, err = w.row(o, ch.ID, ""); err != nil {
			return err
		}
	}
	name := ""
	if o.name != nil && o.name.parsed != nil {
		v, err := o.name.parsed.Eval(w.e.on(w.ctx, w.tx, w.c, w.v, o, ch.Values, nil))
		if err != nil {
			return err
		}
		name, _ = v.(string)
	} else if o.name != nil {
		name, _ = ch.Values[o.name.Name].(string)
	}
	registry, registryArgs = append(registry, "name", "updated_at", "updated_by"), append(registryArgs, name, w.now, w.me(), ch.ID)
	if err := w.exec(`UPDATE record SET `+strings.Join(registry, " = ?, ")+` = ? WHERE id = ?`, registryArgs...); err != nil {
		return mended(err, o)
	}
	if err := w.sameAfter(ch, name); err != nil {
		return err
	}
	for _, f := range changed {
		filling := w.filling == ch.ID
		if !f.Tracked && !filling || ch.New {
			continue
		}
		before, after := kept(ch.Old[f.Name]), kept(ch.Values[f.Name])
		if (f.Type == "long_text" || f.Type == "rich_text") && !filling {
			before, after = nil, nil
		}
		if err := w.exec(`INSERT INTO field_history (record_id, field_id, old_value, new_value, changed_at, changed_by, through) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			ch.ID, f.ID, before, after, w.now, w.me(), w.through()); err != nil {
			return err
		}
	}
	if err := w.index(o, ch.ID, name, ch.Values); err != nil {
		return err
	}
	if err := w.told(ch, changed); err != nil {
		return err
	}
	if err := w.started(ch); err != nil {
		return err
	}
	if !ch.New {
		if err := w.watch(o, ch.ID, ch.Values); err != nil {
			return err
		}
	}
	w.touched = append(w.touched, ch)
	w.touch(o, ch.Old, ch.Values)
	w.events = append(w.events, Event{o.Name, ch.ID})
	return nil
}

// index keeps the record's row in search: its name and the text of its searchable fields.
// A record that belongs to another is there only if one of its fields is searchable.
func (w *work) index(o *Object, id int64, name string, values map[string]any) error {
	if o.Kind != "record" && !slices.ContainsFunc(o.Fields, func(f *Field) bool { return f.Searchable }) {
		return nil
	}
	if o.name != nil && o.name.unsearched {
		name = ""
	}
	return w.exec(`INSERT OR REPLACE INTO search (rowid, name, body) VALUES (?, ?, ?)`, id, name, searchText(o, values))
}

// points says a lookup's new value is something there, of the right kind, that the viewer
// may read.
func (w *work) points(o *Object, f *Field, id int64) (bool, error) {
	if f.Type == "stage" {
		st := w.c.stages[id]
		return st != nil && st.pipeline.Object == o.Name, nil
	}
	s := w.e.sel(w.c, w.v, f.lookup, false)
	s.restrict(&Query{})
	s.where = append(s.where, fmt.Sprintf("r.id = %d", id))
	query, args := s.sql("1", "")
	rows, err := table(w.ctx, w.tx, query, args...)
	return len(rows) == 1, err
}

// touch notes the roll-ups over a record's object that the write may have changed: those of
// the record it pointed at and of the one it points at now.
func (w *work) touch(o *Object, rows ...map[string]any) {
	for _, r := range o.rollups {
		for _, row := range rows {
			if id, ok := row[r.Rollup.lookup.Name].(int64); ok {
				w.stale[stale{r, id}] = true
			}
		}
	}
}

// touchAll is touch for records of an object that went to the bin, or came back, with another.
func (w *work) touchAll(o *Object, ids []int64) error {
	for _, r := range o.rollups {
		for chunk := range slices.Chunk(ids, 500) {
			err := each(w.ctx, w.tx, fmt.Sprintf(`SELECT DISTINCT %s FROM %s WHERE id IN (%s) AND %[1]s IS NOT NULL`,
				ident(r.Rollup.lookup.Column), ident(r.Rollup.lookup.object.Table), ints(chunk)), nil, func(rows *sql.Rows) error {
				var parent int64
				err := rows.Scan(&parent)
				w.stale[stale{r, parent}] = true
				return err
			})
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// rollUp works each stale roll-up out again from the records under it: one statement each,
// the sum read through the builder, for nobody.
//
// A roll-up over a roll-up (an account's sum of its opportunities' amounts, each a sum of
// lines) is worked out in turn, a level at a time, while values change.
func (w *work) rollUp() error {
	for round := 0; len(w.stale) > 0; round++ {
		if round == 10 {
			return fmt.Errorf("roll-ups that roll each other up never settle: %s is one", w.e.Catalog().fields[slices.Collect(maps.Keys(w.stale))[0].rollup.ID].Label)
		}
		batch := w.stale
		w.stale = map[stale]bool{}
		for st := range batch {
			o, err := w.kind(st.parent)
			if err == sql.ErrNoRows {
				continue
			} else if err != nil {
				return err
			}
			value := fmt.Sprintf(`SELECT %s FROM %s WHERE id = ?`, ident(st.rollup.Column), ident(st.rollup.object.Table))
			var before, after any
			if len(o.rollups) > 0 {
				if err := w.tx.QueryRowContext(w.ctx, value, st.parent).Scan(&before); err != nil {
					return err
				}
			}
			query, args, err := w.e.rollupSQL(w.c, st.rollup, st.parent)
			if err != nil {
				return err
			}
			if err := w.exec(query, args...); err != nil {
				return err
			}
			w.events = append(w.events, Event{o.Name, st.parent})
			if len(o.rollups) == 0 {
				continue
			}
			if err := w.tx.QueryRowContext(w.ctx, value, st.parent).Scan(&after); err != nil {
				return err
			}
			if !same(before, after) {
				row, err := w.row(o, st.parent, "")
				if err != nil {
					return err
				}
				w.touch(o, row)
			}
		}
	}
	return nil
}

func (e *Engine) rollupSQL(c *Catalog, r *Field, parent int64) (string, []any, error) {
	s := e.sel(c, nil, c.objects[r.Rollup.Object], true)
	s.restrict(&Query{free: true})
	s.where = append(s.where, s.column(s.root, r.Rollup.lookup)+" = "+s.arg(parent))
	if r.filter != nil {
		x, err := r.filter.SQL(func(ref Ref) string {
			n := s.root
			for _, p := range ref.Path {
				n = s.follow(n, n.o.byName[p])
			}
			return s.column(n, n.o.byName[ref.Field])
		})
		if err != nil {
			return "", nil, err
		}
		s.where = append(s.where, x)
	}
	over := "count(*)"
	if r.Rollup.Fn != "count" {
		over = r.Rollup.Fn + "(" + s.column(s.root, r.Rollup.field) + ")"
	}
	set := ident(r.Column) + " = x.v"
	switch {
	case r.manual != nil:
		// A roll-up that may be typed follows its records while it has any; with none, it keeps
		// its value, and that is typed from then on.
		set = fmt.Sprintf("%[1]s = iif(x.n > 0, x.v, %[1]s), %[2]s = x.n = 0", ident(r.Column), ident(r.manual.Column))
	case r.Rollup.Fn == "sum":
		set = ident(r.Column) + " = coalesce(x.v, 0)"
	}
	query, args := s.sql(over+" AS v, count(*) AS n", "")
	return fmt.Sprintf(`UPDATE %[1]s SET %[2]s FROM (%[3]s) x WHERE %[1]s.id = :parent`, ident(r.object.Table), set, query), append(args, sql.Named("parent", parent)), nil
}

// mended turns SQLite's refusal of a row into a sentence: the constraints hold whatever
// writes, and a person is told which one in words.
func mended(err error, o *Object) error {
	text := err.Error()
	_, what, _ := strings.Cut(text, "constraint failed: ")
	what, _, _ = strings.Cut(what, " (")
	switch {
	case strings.Contains(text, "UNIQUE constraint failed"):
		return refuse(400, "That %s is already there: another has the same %s.", strings.ToLower(o.Label), strings.ReplaceAll(strings.ReplaceAll(what, o.Table+".", ""), "_", " "))
	case strings.Contains(text, "CHECK constraint failed"):
		return refuse(400, "A value is not one the %s can hold (%s).", strings.ToLower(o.Label), strings.ReplaceAll(what, "_", " "))
	case strings.Contains(text, "FOREIGN KEY constraint failed"):
		return refuse(400, "The %s points at something that isn't there.", strings.ToLower(o.Label))
	case strings.Contains(text, "NOT NULL constraint failed"):
		return refuse(400, "The %s needs its %s.", strings.ToLower(o.Label), strings.ReplaceAll(strings.ReplaceAll(what, o.Table+".", ""), "_", " "))
	}
	return err
}

// pointing is a lookup field that can point at records of an object, with the objects
// whose records have it.
type pointing struct {
	f       *Field
	objects []int64
}

func (c *Catalog) pointing(o *Object) []pointing {
	var out []pointing
	at := map[*Field]int{}
	for _, x := range c.Objects {
		if !x.stored() {
			continue
		}
		for _, f := range x.Fields {
			if f.Type != "lookup" || f.object.Name == "record" || !slices.Contains(c.family(f.lookup), o) {
				continue
			}
			if _, ok := at[f]; !ok {
				at[f], out = len(out), append(out, pointing{f: f})
			}
			out[at[f]].objects = append(out[at[f]].objects, x.ID)
		}
	}
	return out
}

// Delete moves a record to the Recycle Bin, with every record whose lookup to it says
// cascade. A record that belongs to another (a line, a member) is deleted for good.
func (e *Engine) Delete(ctx context.Context, v *Viewer, object string, id int64) error {
	return e.write(ctx, v, func(w *work) error { return w.delete(object, id) })
}

func (w *work) delete(object string, id int64) error {
	o, old, err := w.mine(object, id)
	if err != nil {
		return err
	}
	w.touch(o, old)
	if o.Kind == "detail" {
		if parent, ok := old[o.parent.Name].(int64); ok {
			if kind, _ := w.kind(parent); kind != nil {
				w.events = append(w.events, Event{kind.Name, parent})
			}
		}
		w.events = append(w.events, Event{Object: o.Name})
		return w.exec(`DELETE FROM record WHERE id = ?`, id)
	}
	if !w.e.Access.May(w.v, o, "delete") {
		return refuse(403, "You can't delete %s.", strings.ToLower(o.Plural))
	}
	if o.Name == "event" && (w.v == nil || w.v.Through != "calendar") {
		// An event taken off here comes off its owner's calendar too.
		if err := w.e.Queue(w.ctx, w.tx, "cancel_event", fmt.Sprint(id), w.e.Now()); err != nil {
			return err
		}
	}
	if o.Name == "event" {
		if err := w.e.followZoom(w.ctx, w.tx, id); err != nil {
			return err
		}
	}
	for _, p := range w.c.pointing(o) {
		if p.f.OnDelete != "restrict" {
			continue
		}
		// Said without how many, or of what: some may be records the viewer may not read.
		var n int
		if err := w.tx.QueryRowContext(w.ctx, fmt.Sprintf(`SELECT count(*) FROM (SELECT 1 FROM %s t JOIN record r ON r.id = t.id WHERE t.%s = ? AND r.deleted_at IS NULL LIMIT 1)`,
			ident(p.f.object.Table), ident(p.f.Column)), id).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return refuse(400, "%s can't be deleted while other records point at it. Move or delete them first.", cmp.Or(w.e.called(w.v, o, str(old["_name"])), "This "+strings.ToLower(o.Label)))
		}
	}
	if err := w.exec(`UPDATE record SET deleted_at = ?, deleted_by = ? WHERE id = ?`, w.now, w.me(), id); err != nil {
		return err
	}
	// What goes with it: a level at a time, each record marked with the one that took it.
	level := map[*Object][]int64{o: {id}}
	for len(level) > 0 {
		next := map[*Object][]int64{}
		for parent, ids := range level {
			for _, p := range w.c.pointing(parent) {
				if p.f.OnDelete != "cascade" {
					continue
				}
				for chunk := range slices.Chunk(ids, 500) {
					err := each(w.ctx, w.tx, fmt.Sprintf(`UPDATE record SET deleted_at = ?, deleted_by = ?, deleted_with_id = ?
						WHERE deleted_at IS NULL AND object_id IN (%s) AND id IN (SELECT id FROM %s WHERE %s IN (%s)) RETURNING id, object_id`,
						ints(p.objects), ident(p.f.object.Table), ident(p.f.Column), ints(chunk)), []any{w.now, w.me(), id}, func(rows *sql.Rows) error {
						var child, kind int64
						if err := rows.Scan(&child, &kind); err != nil {
							return err
						}
						next[w.c.byID[kind]] = append(next[w.c.byID[kind]], child)
						return nil
					})
					if err != nil {
						return err
					}
				}
			}
		}
		for kind, ids := range next {
			if err := w.touchAll(kind, ids); err != nil {
				return err
			}
			w.events = append(w.events, Event{Object: kind.Name})
		}
		level = next
	}
	w.events = append(w.events, Event{o.Name, id})
	if err := w.started(&Change{Object: o, ID: id, Old: old, Values: old, Event: "deleted"}); err != nil {
		return err
	}
	return w.exec(`INSERT INTO field_history (record_id, event, changed_at, changed_by, through) VALUES (?, 'deleted', ?, ?, ?)`, id, w.now, w.me(), w.through())
}

// kind is the object a record is.
func (w *work) kind(id int64) (*Object, error) {
	var object int64
	err := w.tx.QueryRowContext(w.ctx, `SELECT object_id FROM record WHERE id = ?`, id).Scan(&object)
	return w.c.byID[object], err
}

// Restore brings a record back from the Recycle Bin, with what went with it.
func (e *Engine) Restore(ctx context.Context, v *Viewer, id int64) error {
	return e.write(ctx, v, func(w *work) error {
		var binned bool
		o, err := w.kind(id)
		if err == nil {
			err = w.tx.QueryRowContext(w.ctx, `SELECT deleted_at IS NOT NULL AND deleted_with_id IS NULL FROM record WHERE id = ?`, id).Scan(&binned)
		}
		if err == sql.ErrNoRows || err == nil && !binned {
			return refuse(404, "That isn't in the Recycle Bin.")
		} else if err != nil {
			return err
		}
		row, err := w.row(o, id, "change")
		if err != nil {
			return err
		}
		if row == nil {
			// What the viewer may not read is, to them, not in the bin at all.
			if seen, err := w.row(o, id, "read"); err != nil || seen == nil {
				return cmpErr(err, refuse(404, "That isn't in the Recycle Bin."))
			}
			return refuse(403, "You can't restore this %s.", strings.ToLower(o.Label))
		}
		if !w.e.Access.May(w.v, o, "delete") {
			return refuse(403, "You can't restore %s.", strings.ToLower(o.Plural))
		}
		back := map[*Object][]int64{}
		err = each(w.ctx, w.tx, `UPDATE record SET deleted_at = NULL, deleted_by = NULL, deleted_with_id = NULL WHERE id = ?1 OR deleted_with_id = ?1 RETURNING id, object_id`,
			[]any{id}, func(rows *sql.Rows) error {
				var one, kind int64
				if err := rows.Scan(&one, &kind); err != nil {
					return err
				}
				back[w.c.byID[kind]] = append(back[w.c.byID[kind]], one)
				w.events = append(w.events, Event{w.c.byID[kind].Name, one})
				return nil
			})
		if err != nil {
			return err
		}
		for kind, ids := range back {
			if err := w.touchAll(kind, ids); err != nil {
				return err
			}
		}
		if err := w.started(&Change{Object: o, ID: id, Old: row, Values: row, Event: "restored"}); err != nil {
			return err
		}
		return w.exec(`INSERT INTO field_history (record_id, event, changed_at, changed_by, through) VALUES (?, 'restored', ?, ?, ?)`, id, w.now, w.me(), w.through())
	})
}

// repoint makes whatever points at lose, by a foreign key or by a lookup the engine keeps,
// point at keep; what cannot (the same tag on both) stays where it was. Its history stays,
// and unless refs, so do the ids other systems know it by; with refs they move first.
func (w *work) repoint(o *Object, keep, lose int64, refs bool) error {
	var moves []pointer
	if refs {
		moves = append(moves, pointer{"external_ref", "record_id", "record"})
	}
	for _, p := range w.c.pointers {
		if p.table != "field_history" && p.table != "external_ref" && (p.parent == "record" || p.parent == o.Table) {
			moves = append(moves, p)
		}
	}
	for _, p := range w.c.pointing(o) {
		if p.f.Custom {
			moves = append(moves, pointer{p.f.object.Table, p.f.Column, ""})
		}
	}
	for _, p := range moves {
		if err := w.exec(fmt.Sprintf(`UPDATE OR IGNORE %s SET %[2]s = ? WHERE %[2]s = ?`, ident(p.table), ident(p.column)), keep, lose); err != nil {
			return err
		}
		if p.table == o.Table {
			if err := w.exec(fmt.Sprintf(`UPDATE %s SET %[2]s = NULL WHERE id = ? AND %[2]s = ?`, ident(p.table), ident(p.column)), keep, keep); err != nil {
				return err
			}
		}
	}
	return nil
}

// Bulk changes or deletes a selection of an object's records, all of them or none.
func (e *Engine) Bulk(ctx context.Context, v *Viewer, object string, ids []int64, values map[string]any, remove bool) error {
	if len(ids) == 0 || len(ids) > 200 {
		return refuse(400, "Pick from 1 to 200 records at a time.")
	}
	return e.write(ctx, v, func(w *work) error {
		for _, id := range ids {
			var err error
			if remove {
				err = w.delete(object, id)
			} else {
				err = w.update(object, id, values, nil)
			}
			if refused, ok := err.(*Error); ok && len(ids) > 1 {
				// A record the viewer may not read is named by the id they sent, never by its name.
				name := fmt.Sprint(id)
				if o := w.c.objects[object]; refused.Status != 404 && o != nil {
					var called string
					w.tx.QueryRowContext(w.ctx, `SELECT name FROM record WHERE id = ?`, id).Scan(&called)
					name = cmp.Or(w.e.called(w.v, o, called), name)
				}
				return &Error{Status: refused.Status, Text: fmt.Sprintf("Nothing was changed. %s: %s", name, strings.ReplaceAll(refused.Error(), "\n", " "))}
			} else if err != nil {
				return err
			}
		}
		return nil
	})
}

// Viewed notes that the viewer opened a record: what "Recently viewed" lists. A request of
// its own, since a read never writes. Each person's newest 200 are kept.
func (e *Engine) Viewed(ctx context.Context, v *Viewer, object string, id int64) error {
	if _, err := e.get(ctx, v, object, id, []string{"id"}); err != nil || v == nil || v.ID == 0 {
		return err
	}
	return e.write(ctx, v, func(w *work) error {
		if err := w.exec(`INSERT INTO recent_view (record_id, user_id, viewed_at) VALUES (?, ?, ?)
			ON CONFLICT (record_id, user_id) DO UPDATE SET viewed_at = excluded.viewed_at`, id, v.ID, w.now); err != nil {
			return err
		}
		return w.exec(`DELETE FROM recent_view WHERE user_id = ?1 AND viewed_at < (SELECT viewed_at FROM recent_view WHERE user_id = ?1 ORDER BY viewed_at DESC LIMIT 1 OFFSET 200)`, v.ID)
	})
}

// Past is one line of a record's history.
type Past struct {
	Event  string `json:"event"`
	Field  string `json:"field,omitempty"`
	Label  string `json:"label,omitempty"`
	Old    any    `json:"old_value"`
	New    any    `json:"new_value"`
	At     string `json:"changed_at"`
	By     any    `json:"changed_by"`
	ByName any    `json:"changed_by.name"`
	Via    any    `json:"through,omitempty"`
}

// History is what happened to a record and to its tracked fields, newest first, without
// the fields hidden from the viewer.
func (e *Engine) History(ctx context.Context, v *Viewer, object string, id int64) ([]Past, error) {
	if _, err := e.get(ctx, v, object, id, []string{"id"}); err != nil {
		return nil, err
	}
	c := e.Catalog()
	past := []Past{}
	err := each(ctx, e.db, `SELECT h.event, h.field_id, h.old_value, h.new_value, h.changed_at, h.changed_by, u.name, h.through
		FROM field_history h LEFT JOIN _user u ON u.id = h.changed_by WHERE h.record_id = ? ORDER BY h.changed_at DESC, h.id DESC LIMIT 200`, []any{id}, func(rows *sql.Rows) error {
		var p Past
		var field sql.NullInt64
		if err := rows.Scan(&p.Event, &field, &p.Old, &p.New, &p.At, &p.By, &p.ByName, &p.Via); err != nil {
			return err
		}
		if f := c.fields[field.Int64]; f != nil {
			if e.Access.Field(v, f) == "hidden" {
				return nil
			}
			p.Field, p.Label = f.Name, f.Label
		}
		if (p.Event == "merged" || p.Event == "split") && e.called(v, c.objects[object], "x") == "" {
			// "<id> <name>" of the record merged in, or of the case split from or into: its id alone, where names are hidden.
			for _, at := range []*any{&p.Old, &p.New} {
				if said, ok := (*at).(string); ok {
					*at, _, _ = strings.Cut(said, " ")
				}
			}
		}
		past = append(past, p)
		return nil
	})
	return past, err
}
