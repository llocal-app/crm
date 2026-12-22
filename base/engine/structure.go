package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// FieldSpec is a custom field to make.
type FieldSpec struct {
	Object      string  `json:"object"`
	Name        string  `json:"name"` // from the label when left out; "__c" is added
	Label       string  `json:"label"`
	Help        string  `json:"help"`
	Type        string  `json:"type"`
	Length      int64   `json:"length"`
	Scale       *int64  `json:"scale"`
	Lookup      string  `json:"lookup"`
	OnDelete    string  `json:"on_delete"`
	Values      []Value `json:"values"`
	Controlling string  `json:"controlling_field"` // a picklist whose value says which of these values are offered (each value's when)
	Format      string  `json:"format"`
	Formula     string  `json:"formula"`
	FormulaType string  `json:"formula_type"`
	Rollup      *Rollup `json:"rollup"`
	Default     string  `json:"default_value"`
	Alias       string  `json:"alias"`
	Required    bool    `json:"is_required"`
	Unique      bool    `json:"is_unique"`
	Indexed     bool    `json:"is_indexed"`
	Tracked     bool    `json:"is_tracked"`
	Searchable  bool    `json:"is_searchable"`
}

// A picklist's value may be sent as its text alone.
func (v *Value) UnmarshalJSON(raw []byte) error {
	type plain Value
	p := plain{Active: true}
	if json.Unmarshal(raw, &p.Value) != nil {
		if err := json.Unmarshal(raw, &p); err != nil {
			return err
		}
	}
	*v = Value(p)
	return nil
}

// ObjectSpec is a custom object to make.
type ObjectSpec struct {
	Name          string `json:"name"`
	Label         string `json:"label"`
	Plural        string `json:"plural_label"`
	Icon          string `json:"icon"`
	DefaultAccess string `json:"default_access"` // edit unless set
	NameLabel     string `json:"name_label"`     // "<Label> Name" unless set
	NameFormat    string `json:"name_format"`    // set: records are numbered, like "P-{0000}"
	Tab           string `json:"tab"`            // "sales" or "service": a tab there
}

var (
	// Above these many rows an index is made by a job at a quiet hour, not in Setup's
	// transaction, and a removed field's column is renamed and left rather than dropped.
	IndexRows, DropRows = 200000, 50000

	CustomName = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*__c$`)
	notName    = regexp.MustCompile(`[^a-z0-9]+`)
	columnType = map[string]string{"text": "TEXT", "long_text": "TEXT", "rich_text": "TEXT", "number": "REAL", "currency": "INTEGER", "percent": "REAL",
		"date": "TEXT", "datetime": "TEXT", "checkbox": "INTEGER NOT NULL DEFAULT 0", "picklist": "TEXT", "multi_picklist": "TEXT", "email": "TEXT",
		"phone": "TEXT", "url": "TEXT", "lookup": "INTEGER", "stage": "INTEGER", "auto_number": "TEXT", "rollup": "REAL"}
)

// named gives a custom thing its name: the one asked for or one made from its label,
// ending __c.
func named(name, label string) (string, error) {
	stem := strings.Trim(notName.ReplaceAllString(strings.ToLower(strings.TrimSuffix(cmp.Or(name, label), "__c")), "_"), "_")
	if name = stem + "__c"; !CustomName.MatchString(name) || len(name) > 43 {
		return "", Refuse(400, "Give it a name of letters, digits and single underscores that starts with a letter, 40 characters at most.")
	}
	return name, nil
}

// indexes are the statements that make the indexes a run-time column needs: a plain one
// for a lookup or a field filtered often, a partial unique one for a unique field.
// labelFree refuses a label another field of these objects has: each label an admin sees is
// its object's alone.
func labelFree(in []*Object, label string, self *Field) error {
	for _, x := range in {
		for _, f := range x.Fields {
			if f != self && strings.EqualFold(f.Label, strings.TrimSpace(label)) {
				return &Error{Status: 400, Fields: []FieldError{{"label", fmt.Sprintf("%s already have a field labelled %s. Give this one a label of its own.", x.Plural, f.Label)}}}
			}
		}
	}
	return nil
}

// objectLabelFree refuses a label or plural another object has.
func (c *Catalog) objectLabelFree(label, plural string, self *Object) error {
	for _, x := range c.Objects {
		if x != self && x.RemovedAt == "" && (strings.EqualFold(x.Label, strings.TrimSpace(label)) || strings.EqualFold(x.Plural, strings.TrimSpace(plural))) {
			return &Error{Status: 400, Fields: []FieldError{{"label", fmt.Sprintf("There is already an object called %s. Give this one a name of its own.", x.Label)}}}
		}
	}
	return nil
}

// showing are the objects a field is on: its own and those that share its table.
func (c *Catalog) showing(f *Field) []*Object {
	var in []*Object
	for _, x := range c.Objects {
		if x.byName[f.Name] == f {
			in = append(in, x)
		}
	}
	return in
}

func indexes(tableName, column string, plain, unique bool) []string {
	var ddl []string
	if plain {
		ddl = append(ddl, fmt.Sprintf(`CREATE INDEX IF NOT EXISTS %s ON %s (%s)`, Ident(tableName+"__"+column), Ident(tableName), Ident(column)))
	}
	if unique {
		ddl = append(ddl, fmt.Sprintf(`CREATE UNIQUE INDEX IF NOT EXISTS %s ON %s (%[3]s) WHERE %[3]s IS NOT NULL`, Ident(tableName+"__"+column+"__u"), Ident(tableName), Ident(column)))
	}
	return ddl
}

// change is one change to the catalog: a transaction on the one writer, a line in
// setup_audit, and then the catalog read again and every open page told.
func (e *Engine) change(ctx context.Context, v *Viewer, area, operation string, do func(tx *sql.Tx, c *Catalog) (target string, err error)) error {
	return e.ChangeAs(ctx, v, area, operation, func(tx *sql.Tx, c *Catalog) (string, any, error) {
		target, err := do(tx, c)
		return target, map[string]any{}, err
	})
}

// unchanged is a change whose detail says it was what it is now: nothing to keep in the audit.
func Unchanged(operation string, detail []byte) bool {
	var d struct{ Was, Now any }
	if operation != "changed" || json.Unmarshal(detail, &d) != nil || d.Was == nil && d.Now == nil {
		return false
	}
	was, _ := json.Marshal(d.Was)
	now, _ := json.Marshal(d.Now)
	return string(was) == string(now)
}

// changeAs is change with what was and what is now kept in the audit's detail.
func (e *Engine) ChangeAs(ctx context.Context, v *Viewer, area, operation string, do func(tx *sql.Tx, c *Catalog) (target string, detail any, err error)) error {
	if v == nil || !v.Admin {
		return Refuse(403, "Only an Admin changes Setup.")
	}
	e.SettingUp.Lock()
	defer e.SettingUp.Unlock()
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	target, detail, err := do(tx, e.Catalog())
	if err != nil {
		return err
	}
	said, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	var by, through any
	if v.ID != 0 {
		by = v.ID
	}
	if v.Through != "" {
		through = v.Through
	}
	if !Unchanged(operation, said) {
		if _, err := tx.ExecContext(ctx, `INSERT INTO setup_audit (changed_at, user_id, through, area, operation, target, detail) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			e.Stamp(), by, through, area, operation, target, string(said)); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if err := e.Load(ctx); err != nil {
		return err
	}
	e.Changed(Event{Object: "catalog"})
	return nil
}

func run(ctx context.Context, tx *sql.Tx, statements ...string) error {
	for _, s := range statements {
		if s == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, s); err != nil {
			return fmt.Errorf("%w: %s", err, s)
		}
	}
	return nil
}

// MakeObject makes a custom object: its row in the catalog with a name field, a section,
// its standard list views, what each role may do with it, and its table and trigger.
func (e *Engine) MakeObject(ctx context.Context, v *Viewer, spec ObjectSpec) (*Object, error) {
	name, err := named(spec.Name, spec.Label)
	if err != nil {
		return nil, err
	}
	err = e.change(ctx, v, "object", "made", func(tx *sql.Tx, c *Catalog) (string, error) {
		access := cmp.Or(spec.DefaultAccess, "edit")
		switch {
		case spec.Label == "":
			return "", Refuse(400, "Give the object a label, like Project.")
		case c.ByName[name] != nil:
			return "", Refuse(400, "There is already an object called %s.", name)
		case !slices.Contains([]string{"edit", "read", "private"}, access):
			return "", Refuse(400, "An object's records are open to edit, to read, or private.")
		case spec.Tab != "" && spec.Tab != "sales" && spec.Tab != "service":
			return "", Refuse(400, "A tab is in sales or in service.")
		}
		if err := c.objectLabelFree(spec.Label, cmp.Or(spec.Plural, spec.Label+"s"), nil); err != nil {
			return "", err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO _object (name, table_name, kind, default_access, label, plural_label, icon, is_custom, created_at, created_by)
			VALUES (?, ?, 'record', ?, ?, ?, ?, 1, ?, nullif(?, 0))`, name, name, access, spec.Label, cmp.Or(spec.Plural, spec.Label+"s"), spec.Icon, e.Stamp(), v.ID)
		if err != nil {
			return "", err
		}
		id, _ := res.LastInsertId()
		kind, format, next, required := "text", any(nil), any(nil), 1
		if spec.NameFormat != "" {
			if !numbered.MatchString(spec.NameFormat) {
				return "", Refuse(400, "A number's format has a run of zeros in braces where the number goes, like P-{0000}.")
			}
			kind, format, next, required = "auto_number", spec.NameFormat, 1, 0
		}
		res, err = tx.ExecContext(ctx, `INSERT INTO _field (object_id, name, column_name, label, type, format, next_number, is_required, is_unique, is_name, is_read_only, is_searchable)
			VALUES (?, 'name', 'name', ?, ?, ?, ?, ?, ?, 1, ?, 1)`, id, cmp.Or(spec.NameLabel, spec.Label+" Name"), kind, format, next, required, 1-required, 1-required)
		if err != nil {
			return "", err
		}
		field, _ := res.LastInsertId()
		owner := c.ByName["record"].byName["owner_id"].ID
		columns, tab := fmt.Sprintf("[%d, %d]", field, owner), ""
		if spec.Tab != "" {
			tab = fmt.Sprintf(`INSERT INTO _tab (app, object_id, position) SELECT '%s', %d, coalesce(max(position), 0) + 1 FROM _tab WHERE app = '%[1]s'`, spec.Tab, id)
		}
		return name, run(ctx, tx,
			fmt.Sprintf(`CREATE TABLE %s (id INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE, name TEXT) STRICT`, Ident(name)),
			fmt.Sprintf(`CREATE TRIGGER %s AFTER DELETE ON %s BEGIN DELETE FROM record WHERE id = OLD.id; END`, Ident(name+"_gone"), Ident(name)),
			strings.Join(indexes(name, "name", false, required == 0), ""),
			fmt.Sprintf(`INSERT INTO _section (object_id, label, position) VALUES (%d, 'Details', 1)`, id),
			fmt.Sprintf(`INSERT INTO _section_field (section_id, field_id, position) SELECT last_insert_rowid(), column1, column2 FROM (VALUES (%d, 1), (%d, 2))`, field, owner),
			fmt.Sprintf(`INSERT INTO _list_view (object_id, name, scope, columns, position, is_standard) VALUES
				(%[1]d, 'All', 'all', '%[2]s', 1, 1), (%[1]d, 'Mine', 'mine', '%[2]s', 2, 1), (%[1]d, 'Recently viewed', 'recent', '%[2]s', 3, 1)`, id, columns),
			fmt.Sprintf(`INSERT INTO object_access (role, object_id, can_create, can_read, can_edit, can_delete) VALUES
				('manager', %[1]d, 1, 1, 1, 1), ('sales', %[1]d, 1, 1, 1, 0), ('support', %[1]d, 1, 1, 1, 0), ('viewer', %[1]d, 0, 1, 0, 0)`, id), tab)
	})
	return e.Catalog().ByName[name], err
}

// MakeField makes a custom field: its row in the catalog and, in the same transaction, its
// column, with the index a lookup, a unique field or one filtered often needs. On a table
// of over 200,000 rows the index is left to a job at a quiet hour.
func (e *Engine) MakeField(ctx context.Context, v *Viewer, spec FieldSpec) (*Field, error) {
	name, err := named(spec.Name, spec.Label)
	if err != nil {
		return nil, err
	}
	var id int64
	err = e.change(ctx, v, "field", "made", func(tx *sql.Tx, c *Catalog) (string, error) {
		o, err := c.Object(spec.Object)
		if err != nil {
			return "", err
		}
		home, only := o, any(nil)
		if o.base != nil {
			home, only = o.base, o.ID
		}
		kind := columnType[spec.Type]
		switch {
		case o.Kind == "kit" || o.Name == "record":
			return "", Refuse(400, "%s take no fields of your own.", o.Plural)
		case spec.Label == "":
			return "", Refuse(400, "Give the field a label.")
		case kind == "" && spec.Type != "formula":
			return "", Refuse(400, "%q is not a type of field.", spec.Type)
		case spec.Unique && !slices.Contains([]string{"text", "number", "email", "phone", "url", "auto_number"}, spec.Type):
			return "", Refuse(400, "Only a text, a number, an email, a phone, a web address or a number given in order can be unique.")
		}
		var in []*Object
		for _, x := range c.Objects {
			if x == o || x.base == o {
				if x.byName[name] != nil {
					return "", Refuse(400, "%s already have a field called %s.", x.Plural, name)
				}
				in = append(in, x)
			}
		}
		if err := labelFree(in, spec.Label, nil); err != nil {
			return "", err
		}
		var lookup, onDelete, formulaType, format, next, fn, over, by, of, filter any
		switch spec.Type {
		case "lookup":
			target := c.ByName[spec.Lookup]
			if target == nil || target.RemovedAt != "" || target.Kind == "talk" {
				return "", Refuse(400, "Say what the lookup points at: an object's name, like account.")
			}
			if lookup, onDelete = target.ID, cmp.Or(spec.OnDelete, "clear"); !slices.Contains([]string{"clear", "cascade", "restrict"}, spec.OnDelete) && spec.OnDelete != "" {
				return "", Refuse(400, "When what it points at is deleted, a lookup is cleared (clear), goes with it (cascade), or stops it (restrict).")
			}
		case "formula":
			if formulaType = spec.FormulaType; gives[spec.FormulaType] == 0 {
				return "", Refuse(400, "Say what the formula gives: text, number, currency, percent, date, datetime or checkbox.")
			}
			// The catalog it is read against has the field itself, so one that reads itself is caught.
			self := &Field{Name: name, Type: "formula", Formula: spec.Formula, FormulaType: spec.FormulaType, Custom: true}
			if _, err := Parse(spec.Formula, formulas{c, o, self}, Place{Object: o.Name, Gives: gives[spec.FormulaType], User: true}); err != nil {
				return "", Refuse(400, "%s", err)
			}
		case "auto_number":
			if format, next = cmp.Or(spec.Format, "{0000}"), 1; !numbered.MatchString(format.(string)) {
				return "", Refuse(400, "A number's format has a run of zeros in braces where the number goes, like INV-{0000}.")
			}
			spec.Unique = true
		case "rollup":
			r := spec.Rollup
			if r == nil || c.ByName[r.Object] == nil || !slices.Contains([]string{"count", "sum", "min", "max"}, r.Fn) {
				return "", Refuse(400, "A roll-up counts, sums or takes the min or max (fn) of the records of an object that look up to this one.")
			}
			child := c.ByName[r.Object]
			link, field := child.byName[r.Lookup], child.byName[r.Field]
			switch {
			case link == nil || link.Type != "lookup" || !slices.Contains(c.family(link.Target), o):
				return "", Refuse(400, "Say which lookup of %s points here.", child.Plural)
			case r.Fn != "count" && (field == nil || field.Column == "" || !slices.Contains([]string{"number", "currency", "percent", "date", "datetime"}, field.As())):
				return "", Refuse(400, "Say which number, money or date field of %s to take.", child.Plural)
			}
			if fn, over, by = r.Fn, child.ID, link.ID; r.Fn != "count" {
				of = field.ID
			}
			if r.Fn == "count" || r.Fn == "sum" && field.As() == "currency" {
				kind = "INTEGER"
			} else if strings.HasPrefix(field.As(), "date") {
				kind = "TEXT"
			}
			if r.Filter != "" {
				if _, err := c.Formula(r.Filter, Place{Object: child.Name, Gives: Checkbox}); err != nil {
					return "", Refuse(400, "%s", err)
				}
				filter = r.Filter
			}
		}
		probe := &Field{Name: name, Label: spec.Label, Type: spec.Type, Length: spec.Length, Scale: spec.Scale, Values: spec.Values, FormulaType: spec.FormulaType}
		if err := c.checkDefault(o, probe, spec.Default); err != nil {
			return "", err
		}
		// Its column's name is given once: the field's name, or with _2, _3 where the table
		// already has that one.
		var column any
		if spec.Type != "formula" {
			taken := map[string]bool{}
			if err := Each(ctx, tx, `SELECT name FROM pragma_table_info(?)`, []any{home.Table}, func(rows *sql.Rows) error {
				var col string
				err := rows.Scan(&col)
				taken[col] = true
				return err
			}); err != nil {
				return "", err
			}
			col := name
			for n := 2; taken[col]; n++ {
				col = fmt.Sprintf("%s_%d__c", strings.TrimSuffix(name, "__c"), n)
			}
			column = col
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO _field (object_id, name, column_name, alias, only_for_id, label, help, type, length, scale, lookup_object_id, on_delete,
			format, next_number, formula, formula_type, rollup_fn, rollup_object_id, rollup_lookup_id, rollup_field_id, rollup_filter, default_value,
			is_required, is_unique, is_indexed, is_tracked, is_searchable, is_read_only, is_custom, created_at, created_by)
			VALUES (?, ?, ?, nullif(?, ''), ?, ?, ?, ?, nullif(?, 0), ?, ?, ?, ?, ?, nullif(?, ''), ?, ?, ?, ?, ?, ?, nullif(?, ''), ?, ?, ?, ?, ?, ?, 1, ?, nullif(?, 0))`,
			home.ID, name, column, spec.Alias, only, spec.Label, spec.Help, spec.Type, spec.Length, spec.Scale, lookup, onDelete,
			format, next, spec.Formula, formulaType, fn, over, by, of, filter, spec.Default,
			spec.Required, spec.Unique, spec.Indexed, spec.Tracked, spec.Searchable, spec.Type == "formula" || spec.Type == "auto_number" || spec.Type == "rollup", e.Stamp(), v.ID)
		if err != nil {
			return "", err
		}
		id, _ = res.LastInsertId()
		for n, value := range spec.Values {
			if _, err := tx.ExecContext(ctx, `INSERT INTO _picklist_value (field_id, value, label, position, color, is_default) VALUES (?, ?, ?, ?, ?, ?)`,
				id, value.Value, cmp.Or(value.Label, value.Value), n+1, value.Color, value.Default); err != nil {
				return "", Refuse(400, "A picklist's values are each there once, with no ; in them, and one default at most.")
			}
		}
		if spec.Controlling != "" || slices.ContainsFunc(spec.Values, func(v Value) bool { return len(v.When) > 0 }) {
			if err := depend(ctx, tx, o, &Field{ID: id, Type: spec.Type}, spec.Controlling, spec.Values); err != nil {
				return "", err
			}
		}
		// It goes at the end of the first section of each object that has it.
		var has []int64
		for _, x := range c.Objects {
			if x == o || x.base == o {
				has = append(has, x.ID)
			}
		}
		if err := run(ctx, tx, fmt.Sprintf(`INSERT INTO _section_field (section_id, field_id, position)
			SELECT s.id, %d, (SELECT coalesce(max(position), 0) + 1 FROM _section_field WHERE section_id = s.id) FROM _section s
			WHERE s.id IN (SELECT min(id) FROM _section WHERE object_id IN (%s) GROUP BY object_id)`, id, Ints(has))); err != nil {
			return "", err
		}
		// A custom object's own fields stand in its lists too, in the order they were made, up to eight columns.
		if o.Custom {
			if err := run(ctx, tx, fmt.Sprintf(`UPDATE _list_view SET columns = json_insert(columns, '$[#]', %d)
				WHERE object_id = %d AND is_standard = 1 AND json_array_length(columns) < 8`, id, o.ID)); err != nil {
				return "", err
			}
		}
		if column == nil {
			return o.Name + "." + name, nil
		}
		if err := run(ctx, tx, fmt.Sprintf(`ALTER TABLE %s ADD COLUMN %s %s`, Ident(home.Table), Ident(column.(string)), kind)); err != nil {
			return "", err
		}
		ddl := indexes(home.Table, column.(string), spec.Type == "lookup" || spec.Indexed, spec.Unique)
		if n, err := e.rows(ctx, tx, home.Table, IndexRows); err != nil {
			return "", err
		} else if n > IndexRows && len(ddl) > 0 {
			return o.Name + "." + name, e.Queue(ctx, tx, "index", fmt.Sprint(id), e.Quiet(c, e.Now()))
		}
		return o.Name + "." + name, run(ctx, tx, ddl...)
	})
	return e.Catalog().FieldByID[id], err
}

// holder is somewhere a formula is kept, with the object it is written for.
type holder struct {
	table, column string
	id            int64
	source        string
	object        string
	what          string
}

// holders are the formulas the catalog keeps: formula fields, defaults, roll-ups' filters
// and validation rules.
func (c *Catalog) holders(ctx context.Context, q Queryer) ([]holder, error) {
	var all []holder
	for _, f := range c.FieldByID {
		var object string
		for _, o := range c.Objects {
			if o.Stored() && o.byName[f.Name] == f {
				object = o.Name
				break
			}
		}
		if object == "" {
			continue
		}
		if f.Formula != "" {
			all = append(all, holder{"_field", "formula", f.ID, f.Formula, object, f.Label})
		}
		if strings.HasPrefix(f.Default, "=") {
			all = append(all, holder{"_field", "default_value", f.ID, f.Default, object, "the default of " + f.Label})
		}
		if f.Rollup != nil && f.Rollup.Filter != "" {
			all = append(all, holder{"_field", "rollup_filter", f.ID, f.Rollup.Filter, f.Rollup.Object, f.Label})
		}
	}
	rules, err := Table(ctx, q, `SELECT id, object_id, name, criteria FROM _validation_rule`)
	for _, r := range rules {
		for _, o := range c.family(c.ByID[Num(r["object_id"])]) {
			all = append(all, holder{"_validation_rule", "criteria", Num(r["id"]), Str(r["criteria"]), o.Name, "the rule " + Str(r["name"])})
			break
		}
	}
	return all, err
}

// naming finds where the formulas the catalog keeps name a field: what a rename rewrites,
// and what stops a removal.
func (c *Catalog) naming(ctx context.Context, q Queryer, f *Field, each func(h holder, at [][2]int) error) error {
	holders, err := c.holders(ctx, q)
	if err != nil {
		return err
	}
	for _, h := range holders {
		source, lead := strings.TrimPrefix(h.source, "="), len(h.source)-len(strings.TrimPrefix(h.source, "="))
		parsed, err := c.Formula(source, Place{Object: h.object, Before: true, User: true})
		if err != nil {
			continue
		}
		var at [][2]int
		for _, n := range parsed.Names() {
			if o := c.ByName[n.Object]; o != nil && o.byName[n.Field] == f {
				at = append(at, [2]int{n.Pos + lead, n.End + lead})
			}
		}
		if len(at) > 0 {
			if err := each(h, at); err != nil {
				return err
			}
		}
	}
	return nil
}

// relabel rewrites the formulas that name a field by its label, written without its spaces,
// to its new label, so a label changed never breaks one.
func (c *Catalog) relabel(ctx context.Context, tx *sql.Tx, f *Field, label string) error {
	flat := func(s string) string { return strings.Join(strings.Fields(s), "") }
	return c.naming(ctx, tx, f, func(h holder, at [][2]int) error {
		source := h.source
		for i := len(at) - 1; i >= 0; i-- {
			if strings.EqualFold(source[at[i][0]:at[i][1]], flat(f.Label)) && !strings.EqualFold(flat(f.Label), f.Name) && !strings.EqualFold(flat(f.Label), f.Alias) && !(!f.Custom && strings.EqualFold(flat(f.Label), strings.ReplaceAll(f.Name, "_", ""))) {
				source = source[:at[i][0]] + flat(label) + source[at[i][1]:]
			}
		}
		if source == h.source {
			return nil
		}
		_, err := tx.ExecContext(ctx, `UPDATE `+h.table+` SET `+h.column+` = ? WHERE id = ?`, source, h.id)
		return err
	})
}

// ChangeField changes what may change of a field: its label and help, whether it is
// required, tracked, searchable or filtered often, its default, a formula field's formula,
// a picklist's values, and a custom field's name, which rewrites every formula that names it.
func (e *Engine) ChangeField(ctx context.Context, v *Viewer, object, name string, patch map[string]any) error {
	return e.ChangeAs(ctx, v, "field", "changed", func(tx *sql.Tx, c *Catalog) (string, any, error) {
		target, err := e.changeField(ctx, tx, c, object, name, patch)
		if err != nil {
			return "", nil, err
		}
		// What it was, in the patch's own words, read from the field as it stood.
		var all map[string]any
		raw, _ := json.Marshal(c.ByName[object].byName[name])
		json.Unmarshal(raw, &all)
		was := map[string]any{}
		for key := range patch {
			was[key] = all[key]
		}
		return target, map[string]any{"was": was, "now": patch}, nil
	})
}

func (e *Engine) changeField(ctx context.Context, tx *sql.Tx, c *Catalog, object, name string, patch map[string]any) (string, error) {
	{
		o, err := c.Object(object)
		if err != nil {
			return "", err
		}
		f := o.byName[name]
		if f == nil || f.Object.Name == "record" {
			return "", Refuse(404, "%s have no field of their own called %s.", o.Plural, name)
		}
		for _, key := range slices.Sorted(maps.Keys(patch)) {
			value := patch[key]
			text, _ := value.(string)
			yes, _ := value.(bool)
			switch key {
			case "label", "help", "default_value":
				set := key + " = ?"
				if key == "label" && text == "" {
					return "", Refuse(400, "A field has a label.")
				} else if key == "label" {
					if err := labelFree(c.showing(f), text, f); err != nil {
						return "", err
					}
				} else if key == "default_value" {
					if err := c.checkDefault(o, f, text); err != nil {
						return "", err
					}
					set = key + " = nullif(?, '')"
				}
				if _, err := tx.ExecContext(ctx, `UPDATE _field SET `+set+` WHERE id = ?`, text, f.ID); err != nil {
					return "", err
				}
				if key == "label" {
					if err := c.relabel(ctx, tx, f, text); err != nil {
						return "", err
					}
				}
			case "is_required", "is_tracked", "is_searchable":
				if _, err := tx.ExecContext(ctx, `UPDATE _field SET `+key+` = ? WHERE id = ?`, yes, f.ID); err != nil {
					return "", err
				}
				if key == "is_searchable" {
					for _, x := range c.Objects {
						if x.Stored() && x.byName[f.Name] == f {
							if err := e.Queue(ctx, tx, "reindex", fmt.Sprint(x.ID), e.Now()); err != nil {
								return "", err
							}
						}
					}
				}
			case "is_indexed":
				if !f.Custom || f.Column == "" {
					return "", Refuse(400, "Only a custom field with a column is marked as filtered often.")
				}
				ddl := "DROP INDEX IF EXISTS " + Ident(f.Object.Table+"__"+f.Column)
				if yes {
					ddl = indexes(f.Object.Table, f.Column, true, false)[0]
				}
				if n, err := e.rows(ctx, tx, f.Object.Table, IndexRows); err != nil {
					return "", err
				} else if n > IndexRows && yes {
					ddl = "SELECT 1"
					if err := e.Queue(ctx, tx, "index", fmt.Sprint(f.ID), e.Quiet(c, e.Now())); err != nil {
						return "", err
					}
				}
				if f.Type != "lookup" {
					if err := run(ctx, tx, ddl); err != nil {
						return "", err
					}
				}
				if _, err := tx.ExecContext(ctx, `UPDATE _field SET is_indexed = ? WHERE id = ?`, yes, f.ID); err != nil {
					return "", err
				}
			case "is_unique":
				if !f.Custom || f.Column == "" || yes && !slices.Contains([]string{"text", "number", "email", "phone", "url", "auto_number"}, f.Type) {
					return "", Refuse(400, "Only a custom text, number, email, phone, web address or number given in order can be unique.")
				}
				if _, err := tx.ExecContext(ctx, `UPDATE _field SET is_unique = ? WHERE id = ?`, yes, f.ID); err != nil {
					return "", err
				}
				ddl := "DROP INDEX IF EXISTS " + Ident(f.Object.Table+"__"+f.Column+"__u")
				if yes {
					ddl = indexes(f.Object.Table, f.Column, false, true)[0]
				}
				if n, err := e.rows(ctx, tx, f.Object.Table, IndexRows); err != nil {
					return "", err
				} else if n > IndexRows && yes {
					if err := e.Queue(ctx, tx, "index", fmt.Sprint(f.ID), e.Quiet(c, e.Now())); err != nil {
						return "", err
					}
				} else if err := run(ctx, tx, ddl); err != nil && strings.Contains(err.Error(), "UNIQUE") {
					return "", Refuse(400, "Two %s share a value of %s, so it can't be unique until one changes.", strings.ToLower(o.Plural), f.Label)
				} else if err != nil {
					return "", err
				}
			case "formula":
				if f.Type != "formula" {
					return "", Refuse(400, "%s is not a formula field.", f.Label)
				}
				self := *f
				self.Formula = text
				if _, err := Parse(text, formulas{c, o, &self}, Place{Object: o.Name, Gives: gives[f.FormulaType], User: true}); err != nil {
					return "", Refuse(400, "%s", err)
				}
				if _, err := tx.ExecContext(ctx, `UPDATE _field SET formula = ? WHERE id = ?`, text, f.ID); err != nil {
					return "", err
				}
			case "values":
				raw, _ := json.Marshal(value)
				var values []Value
				if json.Unmarshal(raw, &values) != nil || f.Type != "picklist" && f.Type != "multi_picklist" || f.valuesOf != 0 {
					return "", Refuse(400, "Give a picklist of its own its values, in order.")
				}
				// A value left out is retired, never deleted: the rows that have it keep it.
				if _, err := tx.ExecContext(ctx, `UPDATE _picklist_value SET is_active = 0, is_default = 0 WHERE field_id = ?`, f.ID); err != nil {
					return "", err
				}
				for n, pv := range values {
					if _, err := tx.ExecContext(ctx, `INSERT INTO _picklist_value (field_id, value, label, position, color, is_default, is_active) VALUES (?, ?, ?, ?, ?, ?, ?)
						ON CONFLICT (field_id, value) DO UPDATE SET label = excluded.label, position = excluded.position, color = excluded.color,
						is_default = excluded.is_default, is_active = excluded.is_active`, f.ID, pv.Value, cmp.Or(pv.Label, pv.Value), n+1, pv.Color, pv.Default, pv.Active); err != nil {
						return "", Refuse(400, "A picklist's values are each there once, with no ; in them, and one default at most.")
					}
				}
				controlling := f.Controlling
				if name, ok := patch["controlling_field"]; ok {
					controlling, _ = name.(string)
				}
				if err := depend(ctx, tx, o, f, controlling, values); err != nil {
					return "", err
				}
			case "controlling_field":
				// A new controlling field starts every value offered: its when goes with values.
				if _, ok := patch["values"]; !ok {
					if err := depend(ctx, tx, o, f, text, nil); err != nil {
						return "", err
					}
				}
			case "name":
				renamed, err := named(text, "")
				switch {
				case err != nil:
					return "", err
				case !f.Custom:
					return "", Refuse(400, "Only a custom field is renamed. A standard field's label can change.")
				}
				for _, x := range c.Objects {
					if x.byName[f.Name] == f && x.byName[renamed] != nil && renamed != f.Name {
						return "", Refuse(400, "%s already have a field called %s.", x.Plural, renamed)
					}
				}
				// The column keeps its name: only the catalog and the formulas change.
				err = c.naming(ctx, tx, f, func(h holder, at [][2]int) error {
					source := h.source
					for i := len(at) - 1; i >= 0; i-- {
						source = source[:at[i][0]] + renamed + source[at[i][1]:]
					}
					_, err := tx.ExecContext(ctx, `UPDATE `+h.table+` SET `+h.column+` = ? WHERE id = ?`, source, h.id)
					return err
				})
				if err != nil {
					return "", err
				}
				if _, err := tx.ExecContext(ctx, `UPDATE _field SET name = ? WHERE id = ?`, renamed, f.ID); err != nil {
					return "", err
				}
			default:
				return "", Refuse(400, "%s can't be changed on a field. Its label, help, default_value, name, formula, values, controlling_field, is_required, is_unique, is_tracked, is_searchable and is_indexed can.", key)
			}
		}
		return o.Name + "." + name, nil
	}
}

// checkDefault reads a field's default as a new record will: a formula that gives what the
// field holds, or a value it can hold.
func (c *Catalog) checkDefault(o *Object, f *Field, def string) error {
	switch {
	case def == "":
		return nil
	case f.Type == "formula" || f.Type == "rollup" || f.Type == "auto_number":
		return Refuse(400, "%s is worked out, so it has no default.", f.Label)
	case strings.HasPrefix(def, "="):
		if _, err := c.Formula(def[1:], Place{Object: o.Name, Gives: gives[f.As()], User: true}); err != nil {
			return Refuse(400, "The default of %s: %s", f.Label, err)
		}
		return nil
	}
	_, err := c.Value(f, def, false)
	return err
}

// depend makes a picklist's values depend on another picklist of the object, or with no
// controlling field on none: each value is then offered only while the controlling field
// holds one of the values in its when, or always when its when is empty.
func depend(ctx context.Context, tx *sql.Tx, o *Object, f *Field, controlling string, values []Value) error {
	var ctl any
	if controlling != "" {
		c := o.byName[controlling]
		if c == nil || c.Type != "picklist" || c.ID == f.ID || f.Type != "picklist" && f.Type != "multi_picklist" {
			return Refuse(400, "A picklist's values depend on another picklist of %s: say which in controlling_field.", strings.ToLower(o.Plural))
		}
		ctl = c.ID
	}
	if _, err := tx.ExecContext(ctx, `UPDATE _field SET controlling_field_id = ? WHERE id = ?`, ctl, f.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM _picklist_dependency WHERE value_id IN (SELECT id FROM _picklist_value WHERE field_id = ?)`, f.ID); err != nil {
		return err
	}
	for _, v := range values {
		for _, when := range v.When {
			res, err := tx.ExecContext(ctx, `INSERT INTO _picklist_dependency (value_id, controlling_value_id) SELECT v.id, c.id FROM _picklist_value v, _picklist_value c
				WHERE v.field_id = ? AND v.value = ? AND c.field_id = (SELECT coalesce(values_field_id, id) FROM _field WHERE id = ?) AND c.value = ?`, f.ID, v.Value, ctl, when)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return Refuse(400, "%s's when names %s, which is not a value of the field it depends on (controlling_field).", v.Value, when)
			}
		}
	}
	return nil
}

// RemoveField puts a custom field in Setup's bin: gone from every screen and its name free
// at once, its column and values kept for 30 days, then dropped by a job.
func (e *Engine) RemoveField(ctx context.Context, v *Viewer, object, name string) error {
	return e.change(ctx, v, "field", "removed", func(tx *sql.Tx, c *Catalog) (string, error) {
		o, err := c.Object(object)
		if err != nil {
			return "", err
		}
		f := o.byName[name]
		if f == nil || !f.Custom {
			return "", Refuse(400, "Only a custom field is removed, and %s have none called %s.", o.Plural, name)
		}
		err = c.naming(ctx, tx, f, func(h holder, _ [][2]int) error {
			if h.table == "_field" && h.id == f.ID {
				return nil
			}
			return Refuse(400, "%s is named in the formula of %s. Change that first.", f.Label, h.what)
		})
		if err != nil {
			return "", err
		}
		for _, other := range c.FieldByID {
			if r := other.Rollup; other.RemovedAt == "" && (other.valuesOf == f.ID || other.controlling == f || r != nil && (r.lookup == f || r.field == f)) {
				return "", Refuse(400, "%s uses %s. Remove that first.", other.Label, f.Label)
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE _field SET removed_at = ? WHERE id = ?`, e.Stamp(), f.ID); err != nil {
			return "", err
		}
		return o.Name + "." + name, e.Queue(ctx, tx, "drop_field", fmt.Sprint(f.ID), e.Quiet(c, e.Now().AddDate(0, 0, 30)))
	})
}

// RestoreField brings a field back from Setup's bin, values and all.
func (e *Engine) RestoreField(ctx context.Context, v *Viewer, id int64) error {
	return e.change(ctx, v, "field", "restored", func(tx *sql.Tx, c *Catalog) (string, error) {
		f := c.FieldByID[id]
		if f == nil || f.RemovedAt == "" {
			return "", Refuse(404, "That field isn't in Setup's bin.")
		}
		for _, x := range c.Objects {
			if x != f.Object && (x.base != f.Object || f.onlyFor != 0 && f.onlyFor != x.ID) {
				continue
			}
			if x.byName[f.Name] != nil {
				return "", Refuse(400, "%s have a field called %s now. Rename that one, then restore this.", x.Plural, f.Name)
			}
			if err := labelFree([]*Object{x}, f.Label, f); err != nil {
				return "", err
			}
		}
		return f.Object.Name + "." + f.Name, run(ctx, tx, fmt.Sprintf(`UPDATE _field SET removed_at = NULL WHERE id = %d`, id),
			fmt.Sprintf(`DELETE FROM job WHERE kind = 'drop_field' AND about = '%d'`, id))
	})
}

// ChangeObject changes an object's label, plural label, icon or default access.
func (e *Engine) ChangeObject(ctx context.Context, v *Viewer, name string, patch map[string]string) error {
	return e.change(ctx, v, "object", "changed", func(tx *sql.Tx, c *Catalog) (string, error) {
		o, err := c.Object(name)
		if err != nil {
			return "", err
		}
		if err := c.objectLabelFree(cmp.Or(patch["label"], o.Label), cmp.Or(patch["plural_label"], o.Plural), o); err != nil {
			return "", err
		}
		for key, value := range patch {
			if !slices.Contains([]string{"label", "plural_label", "icon", "default_access"}, key) || key != "icon" && value == "" || key == "default_access" && o.Kind != "record" {
				return "", Refuse(400, "An object's label, plural_label, icon and default_access can be changed.")
			}
			if _, err := tx.ExecContext(ctx, `UPDATE _object SET `+key+` = ? WHERE id = ?`, value, o.ID); err != nil {
				return "", Refuse(400, "An object's records are open to edit, to read, private, or follow a parent.")
			}
		}
		return name, nil
	})
}

// RemoveObject puts a custom object in Setup's bin; 30 days on a job deletes its records,
// its table and its rows in the catalog. RestoreObject brings it back before then.
func (e *Engine) RemoveObject(ctx context.Context, v *Viewer, name string) error {
	return e.change(ctx, v, "object", "removed", func(tx *sql.Tx, c *Catalog) (string, error) {
		o, err := c.Object(name)
		if err != nil {
			return "", err
		}
		if !o.Custom {
			return "", Refuse(400, "Only a custom object is removed.")
		}
		for _, f := range c.FieldByID {
			if r := f.Rollup; f.RemovedAt == "" && f.Object != o && f.Object.RemovedAt == "" && (f.Target == o || r != nil && r.Object == o.Name) {
				return "", Refuse(400, "%s on %s points at %s. Remove that field first.", f.Label, f.Object.Plural, o.Plural)
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE _object SET removed_at = ? WHERE id = ?`, e.Stamp(), o.ID); err != nil {
			return "", err
		}
		return name, e.Queue(ctx, tx, "drop_object", fmt.Sprint(o.ID), e.Quiet(c, e.Now().AddDate(0, 0, 30)))
	})
}

func (e *Engine) RestoreObject(ctx context.Context, v *Viewer, name string) error {
	return e.change(ctx, v, "object", "restored", func(tx *sql.Tx, c *Catalog) (string, error) {
		o := c.ByName[name]
		if o == nil || o.RemovedAt == "" {
			return "", Refuse(404, "That object isn't in Setup's bin.")
		}
		if err := c.objectLabelFree(o.Label, o.Plural, o); err != nil {
			return "", err
		}
		return name, run(ctx, tx, fmt.Sprintf(`UPDATE _object SET removed_at = NULL WHERE id = %d`, o.ID),
			fmt.Sprintf(`DELETE FROM job WHERE kind = 'drop_object' AND about = '%d'`, o.ID))
	})
}

// SaveRule makes a validation rule on an object, or changes the one with its id. Its criteria
// are read as a formula that gives yes or no and may ask what the save changes.
func (e *Engine) SaveRule(ctx context.Context, v *Viewer, object string, r Rule) (id int64, err error) {
	err = e.change(ctx, v, "rule", map[bool]string{true: "changed", false: "made"}[r.ID != 0], func(tx *sql.Tx, c *Catalog) (string, error) {
		o, err := c.Object(object)
		if err != nil {
			return "", err
		}
		var field any
		switch f := o.byName[r.Field]; {
		case !o.Stored():
			return "", Refuse(400, "%s take no rules.", o.Plural)
		case strings.TrimSpace(r.Name) == "" || strings.TrimSpace(r.Message) == "":
			return "", Refuse(400, "A rule has a name, and a message that tells people what to change.")
		case r.Field != "" && f == nil:
			return "", Refuse(400, "%s have no field called %s to show the message beside.", o.Plural, r.Field)
		case f != nil:
			field = f.ID
		}
		criteria, err := c.Formula(r.Criteria, Place{Object: o.Name, Gives: Checkbox, Before: true, User: true})
		if err != nil {
			return "", Refuse(400, "%s", err)
		}
		// A roll-up is worked out after the rules, so what a save changes of it is not known to them.
		for _, n := range criteria.Names() {
			before := strings.ToUpper(strings.TrimRight(r.Criteria[:n.Pos], " \t\n"))
			if f := o.byName[n.Field]; len(n.Path) == 0 && f != nil && f.Rollup != nil && f.manual == nil &&
				(strings.HasSuffix(before, "ISCHANGED(") || strings.HasSuffix(before, "PRIORVALUE(")) {
				return "", Refuse(400, "%s is worked out after the rules, so a rule can't ask what a save changes of it. Compare its value instead.", f.Label)
			}
		}
		if r.ID == 0 {
			err = tx.QueryRowContext(ctx, `INSERT INTO _validation_rule (object_id, name, criteria, message, field_id, is_active) VALUES (?, ?, ?, ?, ?, ?) RETURNING id`,
				o.ID, r.Name, r.Criteria, r.Message, field, r.Active).Scan(&id)
		} else {
			err = tx.QueryRowContext(ctx, `UPDATE _validation_rule SET name = ?, criteria = ?, message = ?, field_id = ?, is_active = ? WHERE id = ? AND object_id = ? RETURNING id`,
				r.Name, r.Criteria, r.Message, field, r.Active, r.ID, o.ID).Scan(&id)
		}
		switch {
		case err == sql.ErrNoRows:
			return "", Refuse(404, "%s have no such rule.", o.Plural)
		case err != nil && strings.Contains(err.Error(), "UNIQUE"):
			return "", Refuse(400, "%s already have a rule called %s.", o.Plural, r.Name)
		}
		return o.Name + "." + r.Name, err
	})
	return id, err
}

// RemoveRule deletes a validation rule.
func (e *Engine) RemoveRule(ctx context.Context, v *Viewer, id int64) error {
	return e.change(ctx, v, "rule", "removed", func(tx *sql.Tx, c *Catalog) (string, error) {
		var name string
		if err := tx.QueryRowContext(ctx, `DELETE FROM _validation_rule WHERE id = ? RETURNING name`, id).Scan(&name); err == sql.ErrNoRows {
			return "", Refuse(404, "There's no such rule.")
		} else if err != nil {
			return "", err
		}
		return name, nil
	})
}

// SaveView makes a list view, or changes the one with its id. A view is the viewer's own
// unless shared, which is an Admin's to make and change.
func (e *Engine) SaveView(ctx context.Context, v *Viewer, object string, view View) (int64, error) {
	c := e.Catalog()
	o, err := c.Object(object)
	if err != nil {
		return 0, err
	}
	if v == nil || v.ID == 0 && view.Mine || !v.Admin && !view.Mine {
		return 0, Refuse(403, "A view everyone sees is an Admin's to save. Save it as your own.")
	}
	// The builder reads it once, so a view that could not be listed is never saved.
	if _, err := e.ListSQL(c, v, Query{Object: object, Fields: view.Columns, Filters: view.Filters, Sort: view.Sort, Scope: view.Scope}); err != nil {
		return 0, err
	}
	type filter struct {
		Field any    `json:"field"`
		Op    string `json:"op"`
		Value any    `json:"value"`
	}
	type sorted struct {
		Field any  `json:"field"`
		Desc  bool `json:"desc"`
	}
	filters, columns, sorts := []filter{}, []any{}, []sorted{}
	for _, f := range view.Filters {
		ids, _ := c.idsOf(o, f.Field)
		filters = append(filters, filter{ids, f.Op, f.Value})
	}
	for _, col := range view.Columns {
		ids, _ := c.idsOf(o, col)
		columns = append(columns, ids)
	}
	for _, s := range view.Sort {
		path, desc := strings.CutPrefix(s, "-")
		ids, _ := c.idsOf(o, path)
		sorts = append(sorts, sorted{ids, desc})
	}
	var board, user any
	if f := o.byName[view.Board]; view.Layout == "board" && (f == nil || f.Type != "stage" && f.As() != "picklist") {
		return 0, Refuse(400, "A board's columns are a stage or a picklist: say which in board_field.")
	} else if view.Layout == "board" {
		board = f.ID
	}
	if view.Mine {
		user = v.ID
	}
	fj, _ := json.Marshal(filters)
	cj, _ := json.Marshal(columns)
	sj, _ := json.Marshal(sorts)
	e.SettingUp.Lock()
	defer e.SettingUp.Unlock()
	id := view.ID
	if id == 0 {
		err = e.db.QueryRowContext(ctx, `INSERT INTO _list_view (object_id, name, user_id, scope, filters, columns, sort, layout, board_field_id, position, created_at, updated_at)
			SELECT ?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, coalesce(max(position), 0) + 1, ?10, ?10 FROM _list_view WHERE object_id = ?1 RETURNING id`,
			o.ID, view.Name, user, cmp.Or(view.Scope, "all"), string(fj), string(cj), string(sj), cmp.Or(view.Layout, "table"), board, e.Stamp()).Scan(&id)
	} else {
		// Only its own: another person's view, or a shared one for someone who is no Admin, is not found.
		err = e.db.QueryRowContext(ctx, `UPDATE _list_view SET name = ?, scope = ?, filters = ?, columns = ?, sort = ?, layout = ?, board_field_id = ?, updated_at = ?
			WHERE id = ? AND object_id = ? AND (user_id = ? OR user_id IS NULL AND ?) RETURNING id`,
			view.Name, cmp.Or(view.Scope, "all"), string(fj), string(cj), string(sj), cmp.Or(view.Layout, "table"), board, e.Stamp(), id, o.ID, v.ID, v.Admin).Scan(&id)
	}
	if err == sql.ErrNoRows {
		return 0, Refuse(404, "There's no such view of yours.")
	} else if err != nil {
		return 0, mended(err, o)
	}
	// The catalog is read again before pages are told: one that reads it at once finds the view.
	if err := e.Load(ctx); err != nil {
		return 0, err
	}
	e.Changed(Event{Object: "catalog"})
	return id, nil
}

// DeleteView removes a saved view: one's own, or for an Admin a shared one. The standard
// views stay.
func (e *Engine) DeleteView(ctx context.Context, v *Viewer, id int64) error {
	if v == nil {
		return Refuse(403, "Sign in to remove a view.")
	}
	e.SettingUp.Lock()
	defer e.SettingUp.Unlock()
	res, err := e.db.ExecContext(ctx, `DELETE FROM _list_view WHERE id = ? AND is_standard = 0 AND (user_id = ? OR user_id IS NULL AND ?)`, id, v.ID, v.Admin)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Refuse(404, "There's no such view of yours to remove. All, Mine and Recently viewed stay.")
	}
	if err := e.Load(ctx); err != nil {
		return err
	}
	e.Changed(Event{Object: "catalog"})
	return nil
}

// Reconcile makes whatever the catalog names and the file lacks: a custom object's table,
// a record table's trigger, a custom field's column. A missing index it queues as a job.
// It never drops anything, and what it cannot make it logs and leaves, so it never stops a
// start. It answers how many things it made.
func (e *Engine) Reconcile(ctx context.Context) (int, error) {
	c := e.Catalog()
	have := map[string]bool{}
	err := Each(ctx, e.db, `SELECT m.name, coalesce(p.name, '') FROM sqlite_schema m LEFT JOIN pragma_table_info(m.name) p ON m.type = 'table'`, nil, func(rows *sql.Rows) error {
		var name, col string
		err := rows.Scan(&name, &col)
		have[name], have[name+"."+col] = true, true
		return err
	})
	if err != nil {
		return 0, err
	}
	var ddl []string
	var index []int64
	for _, o := range c.Objects {
		if !o.Stored() || o.base != nil || o.RemovedAt != "" {
			continue
		}
		if o.Custom && !have[o.Table] {
			ddl = append(ddl, fmt.Sprintf(`CREATE TABLE %s (id INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE) STRICT`, Ident(o.Table)))
		}
		if !have[o.Table+"_gone"] {
			ddl = append(ddl, fmt.Sprintf(`CREATE TRIGGER %s AFTER DELETE ON %s BEGIN DELETE FROM record WHERE id = OLD.id; END`, Ident(o.Table+"_gone"), Ident(o.Table)))
		}
	}
	for _, id := range slices.Sorted(maps.Keys(c.FieldByID)) {
		f := c.FieldByID[id]
		if f.Column == "" || f.RemovedAt != "" || f.Object.RemovedAt != "" || !f.Custom && !f.Object.Custom {
			continue
		}
		if !have[f.Object.Table+"."+f.Column] {
			kind := columnType[f.Type]
			if as := f.As(); f.Rollup != nil && (f.Rollup.Fn == "count" || f.Rollup.Fn == "sum" && as == "currency") {
				kind = "INTEGER"
			} else if f.Rollup != nil && strings.HasPrefix(as, "date") {
				kind = "TEXT"
			}
			ddl = append(ddl, fmt.Sprintf(`ALTER TABLE %s ADD COLUMN %s %s`, Ident(f.Object.Table), Ident(f.Column), kind))
		}
		if (f.Type == "lookup" || f.Indexed) && !have[f.Object.Table+"__"+f.Column] || (f.Unique && !have[f.Object.Table+"__"+f.Column+"__u"]) {
			index = append(index, id)
		}
	}
	var purge int
	e.db.QueryRowContext(ctx, `SELECT 1 FROM job WHERE kind = 'purge_bin'`).Scan(&purge)
	if len(ddl) == 0 && len(index) == 0 && purge == 1 {
		return 0, nil
	}
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	for _, statement := range ddl {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			log.Printf("reconcile: %v: %s", err, statement)
		}
	}
	for _, id := range index {
		if err := e.Queue(ctx, tx, "index", fmt.Sprint(id), e.Now()); err != nil {
			return 0, err
		}
	}
	if err := e.Queue(ctx, tx, "purge_bin", "", e.Quiet(c, e.Now())); err != nil {
		return 0, err
	}
	return len(ddl) + len(index), tx.Commit()
}
