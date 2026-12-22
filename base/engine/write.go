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
func (c *Change) Changed(field string) bool { return !Same(c.Old[field], c.Values[field]) }

// Given says the change was sent a value for a field.
func (c *Change) Given(field string) bool {
	_, given := c.input[field]
	return given
}

// work is one transaction of writes on the kit's one writer.
type Work struct {
	e      *Engine
	C      *Catalog
	V      *Viewer
	Ctx    context.Context
	Tx     *sql.Tx
	Now    string
	Events []Event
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
	Filling int64
	// heard are the activities it wrote, which may start flows once their links are made.
	Heard []int64
}

type stale struct {
	rollup *Field
	parent int64
}

func (e *Engine) Write(ctx context.Context, v *Viewer, do func(*Work) error) error {
	if w, ok := ctx.Value(joined{}).(*Work); ok && w.e == e {
		return w.within(ctx, v, do)
	}
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	w := &Work{e: e, C: e.Catalog(), V: v, Ctx: ctx, Tx: tx, Now: e.Stamp(), stale: map[stale]bool{}}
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
	e.Changed(w.Events...)
	return nil
}

func (w *Work) Exec(query string, args ...any) error {
	if _, err := w.Tx.ExecContext(w.Ctx, query, args...); err != nil {
		return fmt.Errorf("%w: %s", err, query)
	}
	return nil
}

func (w *Work) Me() any {
	if w.V == nil || w.V.ID == 0 {
		return nil
	}
	return w.V.ID
}

// tellable says a refusal may name another record the viewer may read: they are a person, or an
// import's report an Admin reads; never a stranger at a web form, a mail or a booking page.
func (w *Work) tellable() bool {
	return w.V != nil && (w.V.ID != 0 || w.V.Through == "import")
}

func (w *Work) Through() any {
	if w.V == nil || w.V.Through == "" {
		return nil
	}
	return w.V.Through
}

// row is a record as it is stored, in the bin or not: every field that has a column, by
// name, with _object, _name and _deleted_at beside them. how is whose read it is: "read"
// or "change" for the viewer's, "" for the engine's own. nil: not there, or not theirs.
func (w *Work) Row(o *Object, id int64, how string) (map[string]any, error) {
	query, args, keys := w.e.RowSQL(w.C, w.V, o, id, how)
	values, into := make([]any, len(keys)), make([]any, len(keys))
	for i := range values {
		into[i] = &values[i]
	}
	if err := w.Tx.QueryRowContext(w.Ctx, query, args...).Scan(into...); err != nil {
		return nil, Ignore(err, sql.ErrNoRows)
	}
	row := make(map[string]any, len(keys))
	for i, k := range keys {
		row[k] = values[i]
	}
	return row, nil
}

func (e *Engine) RowSQL(c *Catalog, v *Viewer, o *Object, id int64, how string) (string, []any, []string) {
	s := e.Select(c, v, o, how == "")
	s.restrict(&Query{any: true, Change: how == "change"})
	s.Where = append(s.Where, fmt.Sprintf("r.id = %d", id))
	keys, cols := []string{"id", "_object", "_name", "_deleted_at"}, []string{"r.id", "r.object_id", "r.name", "r.deleted_at"}
	for _, f := range o.Fields {
		if f.Column != "" {
			keys, cols = append(keys, f.Name), append(cols, s.column(s.root, f))
		}
	}
	query, args := s.SQL(strings.Join(cols, ", "), "")
	return query, args, keys
}

// mine finds a record the viewer is about to change or delete, and refuses with the right
// sentence when it is not there, in the bin, or not theirs to change.
func (w *Work) Mine(object string, id int64) (*Object, map[string]any, error) {
	o, err := w.C.Object(object)
	if err != nil {
		return nil, nil, err
	}
	if !o.Stored() {
		return nil, nil, Refuse(400, "%s can't be changed here.", o.Plural)
	}
	row, err := w.Row(o, id, "change")
	if err == nil && row != nil && row["_deleted_at"] == nil {
		err = w.pending(o, id)
	}
	if err != nil || row != nil && row["_deleted_at"] == nil {
		return o, row, err
	}
	if seen, err := w.Row(o, id, "read"); err != nil || seen == nil || seen["_deleted_at"] != nil {
		return nil, nil, CmpErr(err, Refuse(404, "There's no such %s.", strings.ToLower(o.Label)))
	}
	return nil, nil, Refuse(403, "You can't change this %s.", strings.ToLower(o.Label))
}

func CmpErr(err error, or error) error {
	if err != nil {
		return err
	}
	return or
}

// take reads what was sent into the change, a field at a time. What is wrong with it, and
// what the viewer may not set, is kept to be said with everything else that is wrong.
func (w *Work) take(ch *Change, input map[string]any) {
	problems := &ch.problems
	for _, name := range slices.Sorted(maps.Keys(input)) {
		f := ch.Object.byName[name]
		access := ""
		if f != nil {
			access = w.e.Access.Field(w.V, f)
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
		v, err := w.C.Value(f, input[name], false)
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
func (w *Work) defaults(ch *Change) error {
	o := ch.Object
	for _, f := range o.Fields {
		if _, given := ch.Values[f.Name]; given || f.Column == "" {
			continue
		}
		switch {
		case strings.HasPrefix(f.Default, "="):
			formula, err := w.C.Formula(f.Default[1:], Place{Object: o.Name, Gives: gives[f.As()], User: true})
			if err != nil {
				return fmt.Errorf("the default of %s: %w", f.Label, err)
			}
			v, err := formula.Eval(w.e.OnRow(w.Ctx, w.Tx, w.C, w.V, o, ch.Values, nil))
			if err != nil {
				return err
			}
			if ch.Values[f.Name], err = w.C.parse(f, v, true); err != nil {
				return err
			}
		case f.Default != "":
			var err error
			if ch.Values[f.Name], err = w.C.Value(f, f.Default, true); err != nil {
				return err
			}
		case f.Type == "picklist":
			for _, v := range f.Values {
				if v.Default && v.Active {
					ch.Values[f.Name] = v.Value
				}
			}
		case f.Type == "stage":
			for _, p := range w.C.Pipelines {
				for _, st := range p.Stages {
					if p.Object == o.Name && p.Default && st.Active && ch.Values[f.Name] == nil {
						ch.Values[f.Name] = st.ID
					}
				}
			}
		case f.Type == "auto_number":
			var n int64
			if err := w.Tx.QueryRowContext(w.Ctx, `UPDATE _field SET next_number = coalesce(next_number, 1) + 1 WHERE id = ? RETURNING next_number - 1`, f.ID).Scan(&n); err != nil {
				return err
			}
			ch.Values[f.Name] = numbered.ReplaceAllStringFunc(f.Format, func(zeros string) string { return fmt.Sprintf("%0*d", len(zeros)-2, n) })
		case f.Name == "owner_id" && f.Object.Name == "record" && ch.Values["owner_team_id"] == nil:
			ch.Values[f.Name] = w.Me()
		}
	}
	return nil
}

// Create makes a record and answers its id.
func (e *Engine) Create(ctx context.Context, v *Viewer, object string, values map[string]any) (id int64, err error) {
	err = e.Write(ctx, v, func(w *Work) error {
		id, err = w.Create(object, values)
		return err
	})
	return id, err
}

func (w *Work) Create(object string, input map[string]any) (int64, error) {
	o, err := w.C.Object(object)
	if err != nil {
		return 0, err
	}
	if !o.Stored() {
		return 0, Refuse(400, "%s are not made here.", o.Plural)
	}
	if o.Kind == "record" && !w.e.Access.May(w.V, o, "create") {
		return 0, Refuse(403, "You can't make %s.", strings.ToLower(o.Plural))
	}
	ch := &Change{Object: o, New: true, Values: map[string]any{}, Columns: map[string]any{}, Viewer: w.V, input: input}
	w.take(ch, input)
	if err := w.defaults(ch); err != nil {
		return 0, err
	}
	for _, step := range w.e.hook(o.Name).making {
		if err := step(w, ch); err != nil {
			return 0, err
		}
	}
	res, err := w.Tx.ExecContext(w.Ctx, `INSERT INTO record (object_id, owner_id, owner_team_id, created_at, created_by, created_through, updated_at, updated_by)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, o.ID, ch.Values["owner_id"], ch.Values["owner_team_id"], w.Now, w.Me(), w.Through(), w.Now, w.Me())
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
	return e.Write(ctx, v, func(w *Work) error { return w.Update(object, id, values, was) })
}

func (w *Work) Update(object string, id int64, input, was map[string]any) error {
	o, old, err := w.Mine(object, id)
	if err != nil {
		return err
	}
	ch := &Change{Object: o, ID: id, Old: old, Values: maps.Clone(old), Columns: map[string]any{}, Viewer: w.V, input: input}
	w.take(ch, input)
	for _, f := range o.Fields {
		if f.manual != nil && old[f.manual.Name] == int64(0) && ch.Changed(f.Name) {
			return RefusingOn(f.Name, i18n.T("record.products_total", "This {object, lower}’s {field, lower} is its products’ total. Change a product to change it.", "object", o.Label, "field", f.Label))
		}
	}
	var clashes []FieldError
	for _, name := range slices.Sorted(maps.Keys(was)) {
		f := o.byName[name]
		if _, changing := input[name]; f == nil || !changing {
			continue
		}
		seen, err := w.C.Value(f, was[name], true)
		if err != nil {
			return Refuse(400, "What was says %s was is not a value it can hold. Read the record again, then save.", f.Label)
		}
		if !Same(seen, old[name]) && !Same(ch.Values[name], old[name]) {
			clashes = append(clashes, FieldError{name, fmt.Sprintf("%s was changed while you were editing: it is now %v. Check it, then save again.", f.Label, cmpAny(Shown(f, old[name]), "blank"))})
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
func (w *Work) settle(ch *Change) error {
	o := ch.Object
	ch.Values["id"] = ch.ID
	for _, step := range w.e.hook(o.Name).before {
		if err := step(w.Ctx, w.Tx, ch); err != nil {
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
		if f.Required && ch.Values[f.Name] == nil && (ch.New || w.e.Access.Field(w.V, f) != "hidden") {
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
		if id, _ := v.(int64); f.Target != nil {
			if ok, err := w.points(o, f, id); err != nil {
				return err
			} else if !ok {
				unread = true
				problems = append(problems, FieldError{f.Name, fmt.Sprintf("%s: there's no such %s, or it isn't yours to see.", f.Label, strings.ToLower(f.Target.Label))})
			}
		}
		if f.Unique {
			rows, err := Table(w.Ctx, w.Tx, fmt.Sprintf(`SELECT r.id, r.name, r.deleted_at FROM %s t JOIN record r ON r.id = t.id WHERE t.%s = ? AND t.id <> ? LIMIT 1`,
				Ident(f.Object.Table), Ident(f.Column)), v, ch.ID)
			if err != nil {
				return err
			}
			var seen map[string]any
			if len(rows) > 0 && rows[0]["deleted_at"] != nil && w.tellable() {
				if seen, err = w.Row(o, Num(rows[0]["id"]), "read"); err != nil {
					return err
				}
			}
			if seen != nil {
				problems = append(problems, FieldError{f.Name, fmt.Sprintf("%s: %s, which is in the Recycle Bin, has this value. Restore it, or use another.", f.Label,
					cmp.Or(w.e.Called(w.V, o, Str(rows[0]["name"])), fmt.Sprint("record ", rows[0]["id"])))})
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
			w.e.Access.Field(w.V, f) != "hidden" && w.e.Access.Field(w.V, ctl) != "hidden" {
			if bad := f.unoffered(ch.Values[f.Name], ch.Values[ctl.Name]); bad != "" {
				problems = append(problems, FieldError{f.Name, fmt.Sprintf("%s can't be %s when %s is %v.", f.Label, bad, ctl.Label, cmpAny(ch.Values[ctl.Name], "blank"))})
			}
		}
	}
	if o.Kind == "detail" && o.parent != nil && (ch.New || ch.Changed(o.parent.Name)) {
		// What belongs to another record is made and moved by whoever may change that one.
		if id, ok := ch.Values[o.parent.Name].(int64); ok {
			if row, err := w.Row(o.parent.Target, id, "change"); err != nil {
				return err
			} else if row == nil || row["_deleted_at"] != nil {
				return Refuse(403, "You can't change that %s, so you can't add to it.", strings.ToLower(o.parent.Target.Label))
			}
		}
	}
	on := w.e.OnRow(w.Ctx, w.Tx, w.C, w.V, o, ch.Values, ch.Old)
	for _, r := range o.rules() {
		// A rule's answer about a record the viewer may not read would tell them of it.
		if !r.Active || r.criteria == nil || unread {
			continue
		}
		broken, err := r.criteria.Eval(on)
		if err != nil {
			return fmt.Errorf("the rule %s: %w", r.Name, err)
		}
		if broken == true && w.e.Hides(w.V, o, r) {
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
		if f.Object.Name == "record" {
			registry, registryArgs = append(registry, Ident(f.Column)), append(registryArgs, ch.Values[f.Name])
		} else {
			own, ownArgs = append(own, Ident(f.Column)), append(ownArgs, ch.Values[f.Name])
		}
	}
	for _, col := range slices.Sorted(maps.Keys(ch.Columns)) {
		own, ownArgs = append(own, Ident(col)), append(ownArgs, ch.Columns[col])
	}
	var err error
	switch {
	case ch.New:
		err = w.Exec(fmt.Sprintf(`INSERT INTO %s (%s) VALUES (?%s)`, Ident(o.Table), strings.Join(append([]string{"id"}, own...), ", "), strings.Repeat(", ?", len(own))),
			append([]any{ch.ID}, ownArgs...)...)
	case len(own) > 0:
		err = w.Exec(fmt.Sprintf(`UPDATE %s SET %s = ? WHERE id = ?`, Ident(o.Table), strings.Join(own, " = ?, ")), append(ownArgs, ch.ID)...)
	}
	if err != nil {
		return mended(err, o)
	}
	if ch.New {
		// What the columns' own defaults filled in is part of the record too.
		if ch.Values, err = w.Row(o, ch.ID, ""); err != nil {
			return err
		}
	}
	name := ""
	if o.name != nil && o.name.parsed != nil {
		v, err := o.name.parsed.Eval(w.e.OnRow(w.Ctx, w.Tx, w.C, w.V, o, ch.Values, nil))
		if err != nil {
			return err
		}
		name, _ = v.(string)
	} else if o.name != nil {
		name, _ = ch.Values[o.name.Name].(string)
	}
	registry, registryArgs = append(registry, "name", "updated_at", "updated_by"), append(registryArgs, name, w.Now, w.Me(), ch.ID)
	if err := w.Exec(`UPDATE record SET `+strings.Join(registry, " = ?, ")+` = ? WHERE id = ?`, registryArgs...); err != nil {
		return mended(err, o)
	}
	if err := w.sameAfter(ch, name); err != nil {
		return err
	}
	for _, f := range changed {
		filling := w.Filling == ch.ID
		if !f.Tracked && !filling || ch.New {
			continue
		}
		before, after := kept(ch.Old[f.Name]), kept(ch.Values[f.Name])
		if (f.Type == "long_text" || f.Type == "rich_text") && !filling {
			before, after = nil, nil
		}
		if err := w.Exec(`INSERT INTO field_history (record_id, field_id, old_value, new_value, changed_at, changed_by, through) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			ch.ID, f.ID, before, after, w.Now, w.Me(), w.Through()); err != nil {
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
	w.Events = append(w.Events, Event{o.Name, ch.ID})
	return nil
}

// index keeps the record's row in search: its name and the text of its searchable fields.
// A record that belongs to another is there only if one of its fields is searchable.
func (w *Work) index(o *Object, id int64, name string, values map[string]any) error {
	if o.Kind != "record" && !slices.ContainsFunc(o.Fields, func(f *Field) bool { return f.Searchable }) {
		return nil
	}
	if o.name != nil && o.name.unsearched {
		name = ""
	}
	return w.Exec(`INSERT OR REPLACE INTO search (rowid, name, body) VALUES (?, ?, ?)`, id, name, searchText(o, values))
}

// points says a lookup's new value is something there, of the right kind, that the viewer
// may read.
func (w *Work) points(o *Object, f *Field, id int64) (bool, error) {
	if f.Type == "stage" {
		st := w.C.StageByID[id]
		return st != nil && st.Pipeline.Object == o.Name, nil
	}
	s := w.e.Select(w.C, w.V, f.Target, false)
	s.restrict(&Query{})
	s.Where = append(s.Where, fmt.Sprintf("r.id = %d", id))
	query, args := s.SQL("1", "")
	rows, err := Table(w.Ctx, w.Tx, query, args...)
	return len(rows) == 1, err
}

// touch notes the roll-ups over a record's object that the write may have changed: those of
// the record it pointed at and of the one it points at now.
func (w *Work) touch(o *Object, rows ...map[string]any) {
	for _, r := range o.rollups {
		for _, row := range rows {
			if id, ok := row[r.Rollup.lookup.Name].(int64); ok {
				w.stale[stale{r, id}] = true
			}
		}
	}
}

// touchAll is touch for records of an object that went to the bin, or came back, with another.
func (w *Work) touchAll(o *Object, ids []int64) error {
	for _, r := range o.rollups {
		for chunk := range slices.Chunk(ids, 500) {
			err := Each(w.Ctx, w.Tx, fmt.Sprintf(`SELECT DISTINCT %s FROM %s WHERE id IN (%s) AND %[1]s IS NOT NULL`,
				Ident(r.Rollup.lookup.Column), Ident(r.Rollup.lookup.Object.Table), Ints(chunk)), nil, func(rows *sql.Rows) error {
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
func (w *Work) rollUp() error {
	for round := 0; len(w.stale) > 0; round++ {
		if round == 10 {
			return fmt.Errorf("roll-ups that roll each other up never settle: %s is one", w.e.Catalog().FieldByID[slices.Collect(maps.Keys(w.stale))[0].rollup.ID].Label)
		}
		batch := w.stale
		w.stale = map[stale]bool{}
		for st := range batch {
			o, err := w.Kind(st.parent)
			if err == sql.ErrNoRows {
				continue
			} else if err != nil {
				return err
			}
			value := fmt.Sprintf(`SELECT %s FROM %s WHERE id = ?`, Ident(st.rollup.Column), Ident(st.rollup.Object.Table))
			var before, after any
			if len(o.rollups) > 0 {
				if err := w.Tx.QueryRowContext(w.Ctx, value, st.parent).Scan(&before); err != nil {
					return err
				}
			}
			query, args, err := w.e.RollupSQL(w.C, st.rollup, st.parent)
			if err != nil {
				return err
			}
			if err := w.Exec(query, args...); err != nil {
				return err
			}
			w.Events = append(w.Events, Event{o.Name, st.parent})
			if len(o.rollups) == 0 {
				continue
			}
			if err := w.Tx.QueryRowContext(w.Ctx, value, st.parent).Scan(&after); err != nil {
				return err
			}
			if !Same(before, after) {
				row, err := w.Row(o, st.parent, "")
				if err != nil {
					return err
				}
				w.touch(o, row)
			}
		}
	}
	return nil
}

func (e *Engine) RollupSQL(c *Catalog, r *Field, parent int64) (string, []any, error) {
	s := e.Select(c, nil, c.ByName[r.Rollup.Object], true)
	s.restrict(&Query{Free: true})
	s.Where = append(s.Where, s.column(s.root, r.Rollup.lookup)+" = "+s.Arg(parent))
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
		s.Where = append(s.Where, x)
	}
	over := "count(*)"
	if r.Rollup.Fn != "count" {
		over = r.Rollup.Fn + "(" + s.column(s.root, r.Rollup.field) + ")"
	}
	set := Ident(r.Column) + " = x.v"
	switch {
	case r.manual != nil:
		// A roll-up that may be typed follows its records while it has any; with none, it keeps
		// its value, and that is typed from then on.
		set = fmt.Sprintf("%[1]s = iif(x.n > 0, x.v, %[1]s), %[2]s = x.n = 0", Ident(r.Column), Ident(r.manual.Column))
	case r.Rollup.Fn == "sum":
		set = Ident(r.Column) + " = coalesce(x.v, 0)"
	}
	query, args := s.SQL(over+" AS v, count(*) AS n", "")
	return fmt.Sprintf(`UPDATE %[1]s SET %[2]s FROM (%[3]s) x WHERE %[1]s.id = :parent`, Ident(r.Object.Table), set, query), append(args, sql.Named("parent", parent)), nil
}

// mended turns SQLite's refusal of a row into a sentence: the constraints hold whatever
// writes, and a person is told which one in words.
func mended(err error, o *Object) error {
	text := err.Error()
	_, what, _ := strings.Cut(text, "constraint failed: ")
	what, _, _ = strings.Cut(what, " (")
	switch {
	case strings.Contains(text, "UNIQUE constraint failed"):
		return Refuse(400, "That %s is already there: another has the same %s.", strings.ToLower(o.Label), strings.ReplaceAll(strings.ReplaceAll(what, o.Table+".", ""), "_", " "))
	case strings.Contains(text, "CHECK constraint failed"):
		return Refuse(400, "A value is not one the %s can hold (%s).", strings.ToLower(o.Label), strings.ReplaceAll(what, "_", " "))
	case strings.Contains(text, "FOREIGN KEY constraint failed"):
		return Refuse(400, "The %s points at something that isn't there.", strings.ToLower(o.Label))
	case strings.Contains(text, "NOT NULL constraint failed"):
		return Refuse(400, "The %s needs its %s.", strings.ToLower(o.Label), strings.ReplaceAll(strings.ReplaceAll(what, o.Table+".", ""), "_", " "))
	}
	return err
}

// pointing is a lookup field that can point at records of an object, with the objects
// whose records have it.
type PointingField struct {
	Field   *Field
	objects []int64
}

func (c *Catalog) Pointing(o *Object) []PointingField {
	var out []PointingField
	at := map[*Field]int{}
	for _, x := range c.Objects {
		if !x.Stored() {
			continue
		}
		for _, f := range x.Fields {
			if f.Type != "lookup" || f.Object.Name == "record" || !slices.Contains(c.family(f.Target), o) {
				continue
			}
			if _, ok := at[f]; !ok {
				at[f], out = len(out), append(out, PointingField{Field: f})
			}
			out[at[f]].objects = append(out[at[f]].objects, x.ID)
		}
	}
	return out
}

// Delete moves a record to the Recycle Bin, with every record whose lookup to it says
// cascade. A record that belongs to another (a line, a member) is deleted for good.
func (e *Engine) Delete(ctx context.Context, v *Viewer, object string, id int64) error {
	return e.Write(ctx, v, func(w *Work) error { return w.Delete(object, id) })
}

func (w *Work) Delete(object string, id int64) error {
	o, old, err := w.Mine(object, id)
	if err != nil {
		return err
	}
	w.touch(o, old)
	if o.Kind == "detail" {
		if parent, ok := old[o.parent.Name].(int64); ok {
			if kind, _ := w.Kind(parent); kind != nil {
				w.Events = append(w.Events, Event{kind.Name, parent})
			}
		}
		w.Events = append(w.Events, Event{Object: o.Name})
		return w.Exec(`DELETE FROM record WHERE id = ?`, id)
	}
	if !w.e.Access.May(w.V, o, "delete") {
		return Refuse(403, "You can't delete %s.", strings.ToLower(o.Plural))
	}
	for _, step := range w.e.hook(o.Name).deleting {
		if err := step(w, id); err != nil {
			return err
		}
	}
	for _, p := range w.C.Pointing(o) {
		if p.Field.OnDelete != "restrict" {
			continue
		}
		// Said without how many, or of what: some may be records the viewer may not read.
		var n int
		if err := w.Tx.QueryRowContext(w.Ctx, fmt.Sprintf(`SELECT count(*) FROM (SELECT 1 FROM %s t JOIN record r ON r.id = t.id WHERE t.%s = ? AND r.deleted_at IS NULL LIMIT 1)`,
			Ident(p.Field.Object.Table), Ident(p.Field.Column)), id).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return Refuse(400, "%s can't be deleted while other records point at it. Move or delete them first.", cmp.Or(w.e.Called(w.V, o, Str(old["_name"])), "This "+strings.ToLower(o.Label)))
		}
	}
	if err := w.Exec(`UPDATE record SET deleted_at = ?, deleted_by = ? WHERE id = ?`, w.Now, w.Me(), id); err != nil {
		return err
	}
	// What goes with it: a level at a time, each record marked with the one that took it.
	level := map[*Object][]int64{o: {id}}
	for len(level) > 0 {
		next := map[*Object][]int64{}
		for parent, ids := range level {
			for _, p := range w.C.Pointing(parent) {
				if p.Field.OnDelete != "cascade" {
					continue
				}
				for chunk := range slices.Chunk(ids, 500) {
					err := Each(w.Ctx, w.Tx, fmt.Sprintf(`UPDATE record SET deleted_at = ?, deleted_by = ?, deleted_with_id = ?
						WHERE deleted_at IS NULL AND object_id IN (%s) AND id IN (SELECT id FROM %s WHERE %s IN (%s)) RETURNING id, object_id`,
						Ints(p.objects), Ident(p.Field.Object.Table), Ident(p.Field.Column), Ints(chunk)), []any{w.Now, w.Me(), id}, func(rows *sql.Rows) error {
						var child, kind int64
						if err := rows.Scan(&child, &kind); err != nil {
							return err
						}
						next[w.C.ByID[kind]] = append(next[w.C.ByID[kind]], child)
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
			w.Events = append(w.Events, Event{Object: kind.Name})
		}
		level = next
	}
	w.Events = append(w.Events, Event{o.Name, id})
	if err := w.started(&Change{Object: o, ID: id, Old: old, Values: old, Event: "deleted"}); err != nil {
		return err
	}
	return w.Exec(`INSERT INTO field_history (record_id, event, changed_at, changed_by, through) VALUES (?, 'deleted', ?, ?, ?)`, id, w.Now, w.Me(), w.Through())
}

// kind is the object a record is.
func (w *Work) Kind(id int64) (*Object, error) {
	var object int64
	err := w.Tx.QueryRowContext(w.Ctx, `SELECT object_id FROM record WHERE id = ?`, id).Scan(&object)
	return w.C.ByID[object], err
}

// Restore brings a record back from the Recycle Bin, with what went with it.
func (e *Engine) Restore(ctx context.Context, v *Viewer, id int64) error {
	return e.Write(ctx, v, func(w *Work) error {
		var binned bool
		o, err := w.Kind(id)
		if err == nil {
			err = w.Tx.QueryRowContext(w.Ctx, `SELECT deleted_at IS NOT NULL AND deleted_with_id IS NULL FROM record WHERE id = ?`, id).Scan(&binned)
		}
		if err == sql.ErrNoRows || err == nil && !binned {
			return Refuse(404, "That isn't in the Recycle Bin.")
		} else if err != nil {
			return err
		}
		row, err := w.Row(o, id, "change")
		if err != nil {
			return err
		}
		if row == nil {
			// What the viewer may not read is, to them, not in the bin at all.
			if seen, err := w.Row(o, id, "read"); err != nil || seen == nil {
				return CmpErr(err, Refuse(404, "That isn't in the Recycle Bin."))
			}
			return Refuse(403, "You can't restore this %s.", strings.ToLower(o.Label))
		}
		if !w.e.Access.May(w.V, o, "delete") {
			return Refuse(403, "You can't restore %s.", strings.ToLower(o.Plural))
		}
		back := map[*Object][]int64{}
		err = Each(w.Ctx, w.Tx, `UPDATE record SET deleted_at = NULL, deleted_by = NULL, deleted_with_id = NULL WHERE id = ?1 OR deleted_with_id = ?1 RETURNING id, object_id`,
			[]any{id}, func(rows *sql.Rows) error {
				var one, kind int64
				if err := rows.Scan(&one, &kind); err != nil {
					return err
				}
				back[w.C.ByID[kind]] = append(back[w.C.ByID[kind]], one)
				w.Events = append(w.Events, Event{w.C.ByID[kind].Name, one})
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
		return w.Exec(`INSERT INTO field_history (record_id, event, changed_at, changed_by, through) VALUES (?, 'restored', ?, ?, ?)`, id, w.Now, w.Me(), w.Through())
	})
}

// repoint makes whatever points at lose, by a foreign key or by a lookup the engine keeps,
// point at keep; what cannot (the same tag on both) stays where it was. Its history stays,
// and unless refs, so do the ids other systems know it by; with refs they move first.
func (w *Work) repoint(o *Object, keep, lose int64, refs bool) error {
	var moves []pointer
	if refs {
		moves = append(moves, pointer{"external_ref", "record_id", "record"})
	}
	for _, p := range w.C.pointers {
		if p.table != "field_history" && p.table != "external_ref" && (p.parent == "record" || p.parent == o.Table) {
			moves = append(moves, p)
		}
	}
	for _, p := range w.C.Pointing(o) {
		if p.Field.Custom {
			moves = append(moves, pointer{p.Field.Object.Table, p.Field.Column, ""})
		}
	}
	for _, p := range moves {
		if err := w.Exec(fmt.Sprintf(`UPDATE OR IGNORE %s SET %[2]s = ? WHERE %[2]s = ?`, Ident(p.table), Ident(p.column)), keep, lose); err != nil {
			return err
		}
		if p.table == o.Table {
			if err := w.Exec(fmt.Sprintf(`UPDATE %s SET %[2]s = NULL WHERE id = ? AND %[2]s = ?`, Ident(p.table), Ident(p.column)), keep, keep); err != nil {
				return err
			}
		}
	}
	return nil
}

// Bulk changes or deletes a selection of an object's records, all of them or none.
func (e *Engine) Bulk(ctx context.Context, v *Viewer, object string, ids []int64, values map[string]any, remove bool) error {
	if len(ids) == 0 || len(ids) > 200 {
		return Refuse(400, "Pick from 1 to 200 records at a time.")
	}
	return e.Write(ctx, v, func(w *Work) error {
		for _, id := range ids {
			var err error
			if remove {
				err = w.Delete(object, id)
			} else {
				err = w.Update(object, id, values, nil)
			}
			if refused, ok := err.(*Error); ok && len(ids) > 1 {
				// A record the viewer may not read is named by the id they sent, never by its name.
				name := fmt.Sprint(id)
				if o := w.C.ByName[object]; refused.Status != 404 && o != nil {
					var called string
					w.Tx.QueryRowContext(w.Ctx, `SELECT name FROM record WHERE id = ?`, id).Scan(&called)
					name = cmp.Or(w.e.Called(w.V, o, called), name)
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
	if _, err := e.Get(ctx, v, object, id, []string{"id"}); err != nil || v == nil || v.ID == 0 {
		return err
	}
	return e.Write(ctx, v, func(w *Work) error {
		if err := w.Exec(`INSERT INTO recent_view (record_id, user_id, viewed_at) VALUES (?, ?, ?)
			ON CONFLICT (record_id, user_id) DO UPDATE SET viewed_at = excluded.viewed_at`, id, v.ID, w.Now); err != nil {
			return err
		}
		return w.Exec(`DELETE FROM recent_view WHERE user_id = ?1 AND viewed_at < (SELECT viewed_at FROM recent_view WHERE user_id = ?1 ORDER BY viewed_at DESC LIMIT 1 OFFSET 200)`, v.ID)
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
	if _, err := e.Get(ctx, v, object, id, []string{"id"}); err != nil {
		return nil, err
	}
	c := e.Catalog()
	past := []Past{}
	err := Each(ctx, e.db, `SELECT h.event, h.field_id, h.old_value, h.new_value, h.changed_at, h.changed_by, u.name, h.through
		FROM field_history h LEFT JOIN _user u ON u.id = h.changed_by WHERE h.record_id = ? ORDER BY h.changed_at DESC, h.id DESC LIMIT 200`, []any{id}, func(rows *sql.Rows) error {
		var p Past
		var field sql.NullInt64
		if err := rows.Scan(&p.Event, &field, &p.Old, &p.New, &p.At, &p.By, &p.ByName, &p.Via); err != nil {
			return err
		}
		if f := c.FieldByID[field.Int64]; f != nil {
			if e.Access.Field(v, f) == "hidden" {
				return nil
			}
			p.Field, p.Label = f.Name, f.Label
		}
		if (p.Event == "merged" || p.Event == "split") && e.Called(v, c.ByName[object], "x") == "" {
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
