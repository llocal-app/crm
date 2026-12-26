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
	"github.com/llocal-app/crm/base/rich"
	"github.com/llocal-app/crm/base/values"
)

type Change struct {
	Object  *Object
	ID      int64
	New     bool
	Old     map[string]any
	Values  map[string]any
	Columns map[string]any
	Viewer  *Viewer
	Work    *Work
	input   map[string]any
	line    int64 // of the history it left, that of its stage before any other
	Event   string

	problems []FieldError
	seen     map[string]any
}

func (c *Change) Changed(field string) bool { return !Same(c.Old[field], c.Values[field]) }

func (c *Change) Given(field string) bool {
	_, given := c.input[field]
	return given
}

// Input is what whoever writes gave, as they gave it.
func (c *Change) Input() map[string]any { return c.input }

// Refuse stops the write, and says why beside whatever else is wrong with it.
func (c *Change) Refuse(problems ...FieldError) { c.problems = append(c.problems, problems...) }

type Work struct {
	e       *Engine
	C       *Catalog
	V       *Viewer
	Ctx     context.Context
	Tx      *sql.Tx
	Now     string
	Events  []Event
	stale   map[stale]bool
	touched []*Change
	held    []string
	self    []int64
	merging bool
	Filling int64
	Heard   []int64
	unmets  int
	ifs     *values.Allowance
	soon    bool
	rereads bool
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
	w := &Work{e: e, C: e.Catalog().within(tx), V: v, Ctx: ctx, Tx: tx, Now: e.Stamp(), stale: map[stale]bool{}}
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
	if w.rereads {
		if err := e.Load(ctx); err != nil {
			return err
		}
		w.Events = append(w.Events, Event{Object: "catalog"})
	}
	if len(w.Events) > 0 {
		e.Changed(w.Events...)
	}
	if e.hurry(); w.soon {
		e.later()
	}
	return nil
}

// Rereads has the catalog read again once this is in, where what an app keeps beside it comes of what is written here.
func (w *Work) Rereads() { w.rereads = true }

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

func (w *Work) tellable() bool {
	return w.V != nil && (w.V.ID != 0 || w.V.Does("import"))
}

func (w *Work) Through() any {
	if w.V == nil || w.V.Through == "" {
		return nil
	}
	return w.V.Through
}

func (w *Work) Row(o *Object, id int64, how string, only ...string) (map[string]any, error) {
	query, args, keys := w.e.RowSQL(w.C, w.V, o, id, how, only...)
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

func (e *Engine) RowSQL(c *Catalog, v *Viewer, o *Object, id int64, how string, only ...string) (string, []any, []string) {
	s := e.Select(c, v, o, how == "")
	s.restrict(&Query{any: true, to: Act(how)})
	s.Where = append(s.Where, fmt.Sprintf("r.id = %d", id))
	keys, cols := []string{"id", "_object", "_name", "_deleted_at"}, []string{"r.id", "r.object_id", "r.name", "r.deleted_at"}
	for _, f := range o.Fields {
		if f.Column != "" && (only == nil || slices.Contains(only, f.Name)) {
			keys, cols = append(keys, f.Name), append(cols, s.column(s.root, f))
		}
	}
	query, args := s.SQL(strings.Join(cols, ", "), "")
	return query, args, keys
}

func (w *Work) Mine(object string, id int64) (*Object, map[string]any, error) {
	return w.mine(object, id, ToChange)
}

func (w *Work) mine(object string, id int64, act Act) (*Object, map[string]any, error) {
	o, err := w.C.Object(object)
	if err != nil {
		return nil, nil, err
	}
	if !o.Stored() {
		return nil, nil, Refusing(400, i18n.T("record.not_here", "{plural} can't be changed here.", "plural", o.Plural))
	}
	row, err := w.Row(o, id, string(act))
	if err == nil && row != nil && row["_deleted_at"] == nil {
		err = w.pending(o, id)
	}
	if err != nil || row != nil && row["_deleted_at"] == nil {
		return o, row, err
	}
	if seen, err := w.Row(o, id, "read"); err != nil || seen == nil || seen["_deleted_at"] != nil {
		return nil, nil, CmpErr(err, Refusing(404, i18n.T("merge.no_record", "There's no such {object}.", "object", strings.ToLower(o.Label))))
	}
	if act == ToDelete {
		return nil, nil, Refusing(403, i18n.T("record.cant_delete", "You can't delete {plural}.", "plural", strings.ToLower(o.Plural)))
	}
	return nil, nil, Refusing(403, i18n.T("record.cant_change", "You can't change this {object}.", "object", strings.ToLower(o.Label)))
}

func CmpErr(err error, or error) error {
	if err != nil {
		return err
	}
	return or
}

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
			*problems = append(*problems, Wrong(name, i18n.T("field.none", "{plural} have no field called {name}.", "plural", ch.Object.Plural, "name", name)))
			continue
		case f.Column == "" || f.ReadOnly && f.manual == nil:
			*problems = append(*problems, Wrong(name, i18n.T("field.worked_out", "{field} is worked out, not set.", "field", f.Label)))
			continue
		case access == "read_only":
			*problems = append(*problems, Wrong(name, i18n.T("field.read_only", "You can't change {field}.", "field", f.Label)))
			continue
		}
		v, err := w.C.Value(f, input[name], false)
		if err != nil {
			*problems = append(*problems, WrongAs(name, err))
			continue
		}
		ch.Values[name] = v
	}
}

var numbered = regexp.MustCompile(`\{(0+)\}`)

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
		case f.Type == "rank":
			var err error
			if ch.Values[f.Name], err = w.lastRank(f); err != nil {
				return err
			}
		case f.Name == "owner_id" && f.Object.Name == "record" && ch.Values["owner_team_id"] == nil:
			ch.Values[f.Name] = w.Me()
		}
	}
	return nil
}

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
		return 0, Refusing(400, i18n.T("flow.not_made", "{plural} are not made here.", "plural", o.Plural))
	}
	if o.Kind == "record" && w.e.scoped[o.Name] == nil && !w.e.Access.May(w.V, o, "create") {
		return 0, Refusing(403, i18n.T("record.cant_make", "You can't make {plural}.", "plural", strings.ToLower(o.Plural)))
	}
	if w.e.scoped[o.Name] != nil && w.e.Select(w.C, w.V, o, false).Allows(o, "r", ToMake) == "0" {
		return 0, Refusing(403, i18n.T("record.cant_make", "You can't make {plural}.", "plural", strings.ToLower(o.Plural)))
	}
	if err := w.counts(); err != nil {
		return 0, err
	}
	ch := &Change{Object: o, New: true, Values: map[string]any{}, Columns: map[string]any{}, Viewer: w.V, Work: w, input: input}
	w.take(ch, input)
	if err := w.sees(ch); err != nil {
		return 0, err
	}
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

func (e *Engine) Update(ctx context.Context, v *Viewer, object string, id int64, values, was map[string]any) error {
	return e.Write(ctx, v, func(w *Work) error { return w.Update(object, id, values, was) })
}

func (w *Work) Update(object string, id int64, input, was map[string]any) error {
	o, old, err := w.Mine(object, id)
	if err != nil {
		return err
	}
	ch := &Change{Object: o, ID: id, Old: old, Values: maps.Clone(old), Columns: map[string]any{}, Viewer: w.V, Work: w, input: input}
	w.take(ch, input)
	for _, f := range o.Fields {
		if f.Type == "rich_text" && ch.Changed(f.Name) {
			if same, err := w.sameRich(ch.Values[f.Name], old[f.Name]); err != nil {
				return err
			} else if same {
				ch.Values[f.Name] = old[f.Name]
			}
		}
		if f.manual != nil && old[f.manual.Name] == int64(0) && ch.Changed(f.Name) {
			of := w.C.ByName[f.Rollup.Object]
			return RefusingOn(f.Name, i18n.T("record.rolled_up", "This {object, lower}’s {field, lower} is its {parts, lower}’ total. Change a {part, lower} to change it.",
				"object", o.Label, "field", f.Label, "parts", strings.TrimPrefix(of.Plural, o.Label+" "), "part", strings.TrimPrefix(of.Label, o.Label+" ")))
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
			return Refusing(400, i18n.T("record.bad_was", "What was says {field} was is not a value it can hold. Read the record again, then save.", "field", f.Label))
		}
		is := old[name]
		if f.Target != nil && w.e.scoped[f.Target.Name] != nil && is != nil {
			if ok, err := w.points(o, f, Num(is)); err != nil {
				return err
			} else if !ok {
				is = nil
			}
		}
		same, now := Same(seen, is), Shown(f, is)
		if f.Type == "rich_text" && now != nil {
			if same, err = w.sameRich(seen, is); err != nil {
				return err
			}
			doc := rich.Stored(Str(is))
			called, err := names(w.Ctx, w.Tx, doc)
			if err != nil {
				return err
			}
			now = excerpt(doc.Plain(called), nil)
		}
		if !same && !Same(ch.Values[name], old[name]) {
			clashes = append(clashes, Wrong(name, i18n.T("record.changed", "{field} was changed while you were editing: it is now {value}. Check it, then save again.", "field", f.Label, "value", fmt.Sprint(cmpAny(now, "blank")))))
		}
	}
	if len(clashes) > 0 {
		return &Error{Status: 409, Fields: clashes}
	}
	if err := w.sees(ch); err != nil {
		return err
	}
	return w.settle(ch)
}

func cmpAny(v, or any) any {
	if v == nil {
		return or
	}
	return v
}

// sees refuses what names a record the writer can't read, before a step can say anything of that record.
func (w *Work) sees(ch *Change) error {
	ch.seen = map[string]any{}
	var unseen []FieldError
	for _, f := range ch.Object.Fields {
		if to := cmp.Or(f.Target, f.Of); to == nil || w.e.scoped[to.Name] == nil || !ch.Given(f.Name) || !ch.Changed(f.Name) || ch.Values[f.Name] == nil {
			continue
		}
		wrong, err := w.unseen(ch, f)
		if err != nil {
			return err
		}
		unseen, ch.seen[f.Name] = append(unseen, wrong...), ch.Values[f.Name]
	}
	if len(unseen) == 0 {
		return nil
	}
	return ch.Object.wrong(append(ch.problems, unseen...))
}

func (w *Work) unseen(ch *Change, f *Field) (wrong []FieldError, err error) {
	to := cmp.Or(f.Target, f.Of)
	for _, id := range f.newly(ch.Old[f.Name], ch.Values[f.Name]) {
		if ok, err := w.points(ch.Object, f, id); err != nil {
			return nil, err
		} else if !ok {
			wrong = append(wrong, Wrong(f.Name, i18n.T("field.no_target", "{field}: there's no such {object}, or it isn't yours to see.", "field", f.Label, "object", strings.ToLower(to.Label))))
		}
	}
	return wrong, nil
}

func (o *Object) wrong(problems []FieldError) *Error {
	at := func(p FieldError) int {
		return slices.IndexFunc(o.Fields, func(f *Field) bool { return f.Name == p.Field })
	}
	slices.SortStableFunc(problems, func(a, b FieldError) int { return at(a) - at(b) })
	return &Error{Status: 400, Fields: problems}
}

func (w *Work) settle(ch *Change) error {
	o := ch.Object
	ch.Values["id"] = ch.ID
	if err := w.hangs(o, ch.Old, ch.Values); err != nil {
		return err
	}
	for _, step := range w.e.hook(o.Name).before {
		if err := step(w.Ctx, w.Tx, ch); err != nil {
			return err
		}
	}
	var changed []*Field
	problems, unread := ch.problems, false
	for _, f := range o.Fields {
		if f.Column == "" {
			continue
		}
		if ch.Changed(f.Name) {
			changed = append(changed, f)
		}
		// Refusing would tell them the field is blank.
		if f.Required && ch.Values[f.Name] == nil && (ch.New || w.e.Access.Field(w.V, f) != "hidden") {
			problems = append(problems, Wrong(f.Name, i18n.T("field.needed", "{field} is needed.", "field", f.Label)))
		}
	}
	if !ch.New && len(changed) == 0 && len(ch.Columns) == 0 && len(problems) == 0 {
		return nil
	}
	for _, f := range changed {
		v := ch.Values[f.Name]
		if v == nil {
			continue
		}
		if to := cmp.Or(f.Target, f.Of); to != nil && (w.e.scoped[to.Name] == nil || ch.Given(f.Name) || f.Default != "" && w.e.forAll[to.Name]) && !Same(v, ch.seen[f.Name]) {
			wrong, err := w.unseen(ch, f)
			if err != nil {
				return err
			}
			unread, problems = unread || len(wrong) > 0, append(problems, wrong...)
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
				problems = append(problems, Wrong(f.Name, i18n.T("field.binned_has", "{field}: {name}, which is in the Recycle Bin, has this value. Restore it, or use another.", "field", f.Label, "name", cmp.Or(w.e.Called(w.V, o, Str(rows[0]["name"])), fmt.Sprint("record ", rows[0]["id"])))))
			} else if len(rows) > 0 {
				problems = append(problems, Wrong(f.Name, i18n.T("field.other_has", "Another {object} already has this {field}.", "object", strings.ToLower(o.Label), "field", f.Label)))
			}
		}
	}
	if team, ok := ch.Values["owner_team_id"].(int64); ok && ch.Changed("owner_team_id") && !w.e.traits[o.Name].AnyTeam && !slices.Contains(o.Teams, team) {
		problems = append(problems, Wrong("owner_team_id", i18n.T("record.team", "{plural} can't be with that team: Setup says which teams may hold them.", "plural", o.Plural)))
	}
	for _, f := range o.Fields {
		// Refusing would tell them a value hidden from them.
		if ctl := f.controlling; ctl != nil && ch.Values[f.Name] != nil && (ch.Changed(f.Name) || ch.Changed(ctl.Name)) &&
			w.e.Access.Field(w.V, f) != "hidden" && w.e.Access.Field(w.V, ctl) != "hidden" {
			if bad := f.unoffered(ch.Values[f.Name], ch.Values[ctl.Name]); bad != "" {
				problems = append(problems, Wrong(f.Name, i18n.T("field.unoffered", "{field} can't be {value} when {other} is {when}.", "field", f.Label, "value", bad, "other", ctl.Label, "when", fmt.Sprint(cmpAny(ch.Values[ctl.Name], "blank")))))
			}
		}
	}
	if o.Kind == "detail" && o.parent != nil && w.e.scoped[o.Name] == nil && (ch.New || ch.Changed(o.parent.Name)) {
		if id, ok := ch.Values[o.parent.Name].(int64); ok {
			if row, err := w.Row(o.parent.Target, id, "change"); err != nil {
				return err
			} else if row == nil || row["_deleted_at"] != nil {
				return Refusing(403, i18n.T("record.cant_add", "You can't change that {object}, so you can't add to it.", "object", strings.ToLower(o.parent.Target.Label)))
			}
		}
	}
	on := w.e.OnRow(w.Ctx, w.Tx, w.C, w.V, o, ch.Values, ch.Old)
	for _, r := range o.rules() {
		// A rule's answer would tell them of a record they may not read.
		if !r.Active || r.criteria == nil || unread {
			continue
		}
		broken, err := r.criteria.Eval(on)
		if err != nil {
			return fmt.Errorf("the rule %s: %w", r.Name, err)
		}
		if broken == true && w.e.Hides(w.V, o, r) {
			problems = append(problems, Wrong("", i18n.T("record.rule_unseen", "A rule stops this, about something your role can’t see. Ask an Admin.")))
		} else if broken == true {
			problems = append(problems, FieldError{Field: r.Field, Text: r.Message})
		}
	}
	if len(problems) > 0 {
		return o.wrong(problems)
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
	if w.e.scoped[o.Name] != nil && (ch.New || o.parent != nil && ch.Changed(o.parent.Name)) {
		if made, err := w.reaches(o, ch.ID, &Query{any: true, to: ToMake}); err != nil || !made {
			return CmpErr(err, Refusing(403, i18n.T("record.cant_make_there", "You can't add {plural} there.", "plural", strings.ToLower(o.Plural))))
		}
	}
	if ch.New {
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
	registry, registryArgs = append(registry, "name", "updated_at"), append(registryArgs, name, w.Now)
	// What a move brings is nobody's change here: whoever changed the record since stays said, and what they did stays through an undo.
	if !w.V.Does("import") {
		registry, registryArgs = append(registry, "updated_by"), append(registryArgs, w.Me())
	}
	registryArgs = append(registryArgs, ch.ID)
	if err := w.Exec(`UPDATE record SET `+strings.Join(registry, " = ?, ")+` = ? WHERE id = ?`, registryArgs...); err != nil {
		return mended(err, o)
	}
	if err := w.sameAfter(ch, name); err != nil {
		return err
	}
	if err := w.remember(ch, changed); err != nil {
		return err
	}
	if err := w.index(o, ch.ID, name, ch.Values); err != nil {
		return err
	}
	if err := w.words(o, ch.ID, changed, ch.Values); err != nil {
		return err
	}
	if err := w.told(ch, changed); err != nil {
		return err
	}
	for _, f := range changed {
		if f.Type == "rich_text" {
			if err := w.namedIn(ch, f); err != nil {
				return err
			}
		}
	}
	if err := w.started(ch); err != nil {
		return err
	}
	if !ch.New {
		if err := w.movedOn(ch, changed); err != nil {
			return err
		}
		if err := w.watch(o, ch.ID, ch.Values); err != nil {
			return err
		}
	}
	if err := w.workedOn(o, ch.ID, ch.Values); err != nil {
		return err
	}
	w.touched = append(w.touched, ch)
	w.touch(o, ch.Old, ch.Values)
	w.Events = append(w.Events, Event{Object: o.Name, ID: ch.ID})
	return nil
}

func (w *Work) index(o *Object, id int64, name string, values map[string]any) error {
	if o.Kind != "record" && !slices.ContainsFunc(o.Fields, func(f *Field) bool { return f.Searchable }) {
		return nil
	}
	if o.name != nil && o.name.unsearched {
		name = ""
	}
	return w.Exec(`INSERT OR REPLACE INTO search (rowid, name, body) VALUES (?, ?, ?)`, id, name, searchText(o, values))
}

func (w *Work) points(o *Object, f *Field, id int64) (bool, error) {
	if f.Type == "stage" {
		st := w.C.StageByID[id]
		return st != nil && st.Pipeline.Object == o.Name, nil
	}
	to := cmp.Or(f.Target, f.Of)
	if w.e.keepsPlaces && w.V.Does("import") && (to.Name == "user" || to.Name == "team") {
		return true, nil
	}
	// What a move brings may rest on what is set aside, and the guard says in its own words why nothing else hangs on it.
	return w.reaches(to, id, &Query{Every: w.V.Does("import") || f.OnDelete == "cascade" && w.e.guard != nil})
}

func (w *Work) reaches(o *Object, id int64, q *Query) (bool, error) {
	s := w.e.Select(w.C, w.V, o, false)
	s.restrict(q)
	s.Where = append(s.Where, fmt.Sprintf("r.id = %d", id))
	query, args := s.SQL("1", "")
	rows, err := Table(w.Ctx, w.Tx, query, args...)
	return len(rows) == 1, err
}

func (w *Work) touch(o *Object, rows ...map[string]any) {
	for _, r := range o.rollups {
		for _, row := range rows {
			if id, ok := row[r.Rollup.lookup.Name].(int64); ok {
				w.stale[stale{r, id}] = true
			}
		}
	}
}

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
			w.Events = append(w.Events, Event{Object: o.Name, ID: st.parent})
			if err := w.watchers("changed", 0, `c.record_id = ?`, st.parent); err != nil {
				return err
			}
			if len(o.rollups) == 0 {
				continue
			}
			if err := w.Tx.QueryRowContext(w.Ctx, value, st.parent).Scan(&after); err != nil {
				return err
			}
			if !Same(before, after) {
				var over []string
				for _, r := range o.rollups {
					over = append(over, r.Rollup.lookup.Name)
				}
				row, err := w.Row(o, st.parent, "", over...)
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
	if may := s.Allows(s.root.o, "r", ToRead); may != "" {
		s.Where = append(s.Where, may)
	}
	// The parent's own few: left to choose, SQLite may walk every record of the object instead.
	s.hint = " NOT INDEXED"
	s.Where = append(s.Where, s.column(s.root, r.Rollup.lookup)+" = "+s.Arg(parent))
	if r.filter != nil {
		x, err := r.filter.SQL(func(ref Ref) string {
			n := s.root
			for _, p := range ref.Path {
				n = s.follow(n, n.o.byName[p])
			}
			return n.o.byName[ref.Field].plain(s.column(n, n.o.byName[ref.Field]))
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
		set = fmt.Sprintf("%[1]s = iif(x.n > 0, x.v, %[1]s), %[2]s = x.n = 0", Ident(r.Column), Ident(r.manual.Column))
	case r.Rollup.Fn == "sum":
		set = Ident(r.Column) + " = coalesce(x.v, 0)"
	}
	query, args := s.SQL(over+" AS v, count(*) AS n", "")
	return fmt.Sprintf(`UPDATE %[1]s SET %[2]s FROM (%[3]s) x WHERE %[1]s.id = :parent`, Ident(r.Object.Table), set, query), append(args, sql.Named("parent", parent)), nil
}

func mended(err error, o *Object) error {
	text := err.Error()
	_, what, _ := strings.Cut(text, "constraint failed: ")
	what, _, _ = strings.Cut(what, " (")
	switch {
	case strings.Contains(text, "UNIQUE constraint failed"):
		return Refusing(400, i18n.T("record.exists", "That {object} is already there: another has the same {what}.", "object", strings.ToLower(o.Label), "what", strings.ReplaceAll(strings.ReplaceAll(what, o.Table+".", ""), "_", " ")))
	case strings.Contains(text, "CHECK constraint failed"):
		return Refusing(400, i18n.T("record.bad_value", "A value is not one the {object} can hold ({what}).", "object", strings.ToLower(o.Label), "what", strings.ReplaceAll(what, "_", " ")))
	case strings.Contains(text, "FOREIGN KEY constraint failed"):
		return Refusing(400, i18n.T("record.bad_pointer", "The {object} points at something that isn't there.", "object", strings.ToLower(o.Label)))
	case strings.Contains(text, "NOT NULL constraint failed"):
		return Refusing(400, i18n.T("record.needs", "The {object} needs its {what}.", "object", strings.ToLower(o.Label), "what", strings.ReplaceAll(strings.ReplaceAll(what, o.Table+".", ""), "_", " ")))
	}
	return err
}

type PointingField struct {
	Field   *Field
	objects []int64
}

func (c *Catalog) keyed(f *Field) bool {
	return slices.ContainsFunc(c.pointers, func(p pointer) bool { return p.table == f.Object.Table && p.column == f.Column })
}

// A lookup made here is no foreign key: what points at a record is emptied as the key would have done.
func (c *Catalog) Forget(ctx context.Context, q Queryer, o *Object, id int64) error {
	for _, p := range c.Pointing(o) {
		if c.keyed(p.Field) {
			continue
		}
		if _, err := q.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET %s = NULL WHERE %[2]s = ?`, Ident(p.Field.Object.Table), Ident(p.Field.Column)), id); err != nil {
			return err
		}
	}
	for _, f := range c.holding(o) {
		if err := swap(ctx, q, f, id, nil, ""); err != nil {
			return err
		}
	}
	return nil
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

func (e *Engine) Delete(ctx context.Context, v *Viewer, object string, id int64) error {
	return e.Write(ctx, v, func(w *Work) error { return w.Delete(object, id) })
}

func (w *Work) Delete(object string, id int64) error {
	act := ToChange
	if w.e.scoped[object] != nil {
		act = ToDelete
	}
	o, old, err := w.mine(object, id, act)
	if err != nil {
		return err
	}
	if o.Kind != "detail" && act == ToChange && !w.e.Access.May(w.V, o, "delete") {
		return Refusing(403, i18n.T("record.cant_delete", "You can't delete {plural}.", "plural", strings.ToLower(o.Plural)))
	}
	if err := w.hangs(o, old); err != nil {
		return err
	}
	for _, step := range w.e.hook(o.Name).deleting {
		if err := step(w, id); err != nil {
			return err
		}
	}
	w.touch(o, old)
	if o.Kind == "detail" {
		if parent, ok := old[o.parent.Name].(int64); ok {
			if kind, _ := w.Kind(parent); kind != nil {
				w.Events = append(w.Events, Event{Object: kind.Name, ID: parent})
			}
		}
		w.Events = append(w.Events, Event{Object: o.Name})
		return w.Exec(`DELETE FROM record WHERE id = ?`, id)
	}
	for _, p := range w.C.Pointing(o) {
		if p.Field.OnDelete != "restrict" {
			continue
		}
		// Said without how many, or of what: some may be records they may not read.
		var n int
		if err := w.Tx.QueryRowContext(w.Ctx, fmt.Sprintf(`SELECT count(*) FROM (SELECT 1 FROM %s t JOIN record r ON r.id = t.id WHERE t.%s = ? AND r.deleted_at IS NULL LIMIT 1)`,
			Ident(p.Field.Object.Table), Ident(p.Field.Column)), id).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return Refusing(400, i18n.T("record.pointed_at", "{name} can't be deleted while other records point at it. Move or delete them first.", "name", cmp.Or(w.e.Called(w.V, o, Str(old["_name"])), "This "+strings.ToLower(o.Label))))
		}
	}
	if err := w.Exec(`UPDATE record SET deleted_at = ?, deleted_by = ? WHERE id = ?`, w.Now, w.Me(), id); err != nil {
		return err
	}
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
	w.Events = append(w.Events, Event{Object: o.Name, ID: id})
	if err := CmpErr(w.relayGone(id), w.watchers("gone", 0, `r.id = ? OR r.deleted_with_id = ?`, id, id)); err != nil {
		return err
	}
	if err := w.started(&Change{Object: o, ID: id, Old: old, Values: old, Event: "deleted"}); err != nil {
		return err
	}
	return w.Exec(`INSERT INTO field_history (record_id, event, changed_at, changed_by, through) VALUES (?, 'deleted', ?, ?, ?)`, id, w.Now, w.Me(), w.Through())
}

func (w *Work) Kind(id int64) (*Object, error) {
	var object int64
	err := w.Tx.QueryRowContext(w.Ctx, `SELECT object_id FROM record WHERE id = ?`, id).Scan(&object)
	return w.C.ByID[object], err
}

func (e *Engine) Restore(ctx context.Context, v *Viewer, id int64) error {
	return e.Write(ctx, v, func(w *Work) error {
		var binned bool
		o, err := w.Kind(id)
		if err == nil {
			err = w.Tx.QueryRowContext(w.Ctx, `SELECT deleted_at IS NOT NULL AND deleted_with_id IS NULL FROM record WHERE id = ?`, id).Scan(&binned)
		}
		if err == sql.ErrNoRows || err == nil && !binned {
			return Refusing(404, i18n.T("bin.not_there", "That isn't in the Recycle Bin."))
		} else if err != nil {
			return err
		}
		act := ToChange
		if w.e.scoped[o.Name] != nil {
			act = ToDelete
		}
		row, err := w.Row(o, id, string(act))
		if err != nil {
			return err
		}
		if row == nil {
			if seen, err := w.Row(o, id, "read"); err != nil || seen == nil {
				return CmpErr(err, Refusing(404, i18n.T("bin.not_there", "That isn't in the Recycle Bin.")))
			}
			return Refusing(403, i18n.T("record.cant_restore", "You can't restore this {object}.", "object", strings.ToLower(o.Label)))
		}
		if act == ToChange && !w.e.Access.May(w.V, o, "delete") {
			return Refusing(403, i18n.T("record.cant_restore_any", "You can't restore {plural}.", "plural", strings.ToLower(o.Plural)))
		}
		if err := w.hangs(o, row); err != nil {
			return err
		}
		const those = `r.id = ? OR r.deleted_with_id = ?`
		if err := CmpErr(w.relay("changed", those, id, id), w.watchers("changed", 0, those, id, id)); err != nil {
			return err
		}
		back := map[*Object][]int64{}
		err = Each(w.Ctx, w.Tx, `UPDATE record SET deleted_at = NULL, deleted_by = NULL, deleted_with_id = NULL WHERE id = ?1 OR deleted_with_id = ?1 RETURNING id, object_id`,
			[]any{id}, func(rows *sql.Rows) error {
				var one, kind int64
				if err := rows.Scan(&one, &kind); err != nil {
					return err
				}
				back[w.C.ByID[kind]] = append(back[w.C.ByID[kind]], one)
				w.Events = append(w.Events, Event{Object: w.C.ByID[kind].Name, ID: one})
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
		if !w.C.keyed(p.Field) {
			moves = append(moves, pointer{p.Field.Object.Table, p.Field.Column, ""})
		}
	}
	for _, f := range w.C.holding(o) {
		if err := swap(w.Ctx, w.Tx, f, lose, keep, ""); err != nil {
			return err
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

func (e *Engine) Bulk(ctx context.Context, v *Viewer, object string, ids []int64, values map[string]any, remove bool) error {
	if len(ids) == 0 || len(ids) > 200 {
		return Refusing(400, i18n.T("bulk.most", "Pick from 1 to 200 records at a time."))
	}
	if len(ids) > 1 {
		if err := e.many(ctx, v); err != nil {
			return err
		}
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
				name := fmt.Sprint(id)
				if o := w.C.ByName[object]; refused.Status != 404 && o != nil {
					var called string
					w.Tx.QueryRowContext(w.Ctx, `SELECT name FROM record WHERE id = ?`, id).Scan(&called)
					name = cmp.Or(w.e.Called(w.V, o, called), name)
				}
				return Refusing(refused.Status, i18n.T("bulk.none", "Nothing was changed. {name}: {why}", "name", name, "why", strings.ReplaceAll(refused.Error(), "\n", " ")))
			} else if err != nil {
				return err
			}
		}
		return nil
	})
}

func (e *Engine) Viewed(ctx context.Context, v *Viewer, object string, id int64) error {
	if err := e.IsRecord(ctx, v, object, id); err != nil || v == nil || v.ID == 0 {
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

func (w *Work) workedOn(o *Object, id int64, values map[string]any) error {
	if o.Kind == "detail" && o.parent != nil {
		o, id = o.parent.Target, Num(values[o.parent.Name])
	}
	if o.Kind != "record" || id == 0 || w.Me() == nil || w.merging || w.V.Does("import") {
		return nil
	}
	if err := w.Exec(`INSERT INTO recent_work (record_id, user_id, worked_at) VALUES (?, ?, ?)
		ON CONFLICT (record_id, user_id) DO UPDATE SET worked_at = excluded.worked_at`, id, w.Me(), w.Now); err != nil {
		return err
	}
	return w.Exec(`DELETE FROM recent_work WHERE user_id = ?1 AND worked_at < (SELECT worked_at FROM recent_work WHERE user_id = ?1 ORDER BY worked_at DESC LIMIT 1 OFFSET 200)`, w.Me())
}

type Past struct {
	ID     int64  `json:"id"`
	Event  string `json:"event"`
	App    string `json:"app,omitempty"` // a bond's: BoundTo has its name, by the line's id
	Field  string `json:"field,omitempty"`
	Label  string `json:"label,omitempty"`
	Old    any    `json:"old_value"`
	New    any    `json:"new_value"`
	Was    any    `json:"old_value.name,omitempty"`
	Is     any    `json:"new_value.name,omitempty"`
	Added  []any  `json:"added,omitempty"`
	Gone   []any  `json:"removed,omitempty"`
	At     string `json:"changed_at"`
	By     any    `json:"changed_by"`
	ByName any    `json:"changed_by.name"`
	Via    any    `json:"through,omitempty"`
}

// unhidden is a list of fields as somebody may read it: without those hidden from them.
func (e *Engine) unhidden(v *Viewer, o *Object, names string) string {
	return strings.Join(slices.DeleteFunc(strings.Fields(names), func(name string) bool {
		f := o.byName[name]
		return f == nil || e.Access.Field(v, f) == "hidden"
	}), " ")
}

func (e *Engine) History(ctx context.Context, v *Viewer, object string, id int64) ([]Past, error) {
	if err := e.IsRecord(ctx, v, object, id); err != nil {
		return nil, err
	}
	c := e.Catalog()
	past, to := []Past{}, newPointed()
	err := Each(ctx, e.db, `SELECT h.id, h.event, h.field_id, h.old_value, h.new_value, h.changed_at, h.changed_by, `+wrote("h")+`, h.through
		FROM field_history h LEFT JOIN _user u ON u.id = h.changed_by WHERE h.record_id = ?`+e.present(c, c.ByName[object], "h.record_id", "h.field_id")+` ORDER BY h.changed_at DESC, h.id DESC LIMIT 200`, []any{id}, func(rows *sql.Rows) error {
		var p Past
		var field sql.NullInt64
		if err := rows.Scan(&p.ID, &p.Event, &field, &p.Old, &p.New, &p.At, &p.By, &p.ByName, &p.Via); err != nil {
			return err
		}
		if p.Event == "bond" {
			p.Old, p.App = nil, e.bondApp(p.Old)
		}
		if f := c.FieldByID[field.Int64]; f != nil {
			if e.Access.Field(v, f) == "hidden" {
				return nil
			}
			p.Field, p.Label = f.Name, f.Label
			p.Old, p.New = f.asWords(p.Old), f.asWords(p.New)
			to.ask(f, p.Old, p.New)
			if f.Of != nil || e.traits[object].History {
				p.Added, p.Gone = f.moves(p.Old, p.New)
			}
		}
		if p.Event == "approval" && p.Old == "changed" {
			p.New = e.unhidden(v, c.ByName[object], Str(p.New))
		}
		if (p.Event == "merged" || p.Event == "split") && e.Called(v, c.ByName[object], "x") == "" {
			for _, at := range []*any{&p.Old, &p.New} {
				if said, ok := (*at).(string); ok {
					*at, _, _ = strings.Cut(said, " ")
				}
			}
		}
		past = append(past, p)
		return nil
	})
	if err == nil {
		err = to.find(ctx, e, v)
	}
	for i, p := range past {
		if f := c.ByName[object].byName[p.Field]; f != nil && cmp.Or(f.Target, f.Of) != nil {
			past[i].Was, past[i].Is = to.called(f, p.Old), to.called(f, p.New)
		}
	}
	return past, err
}
