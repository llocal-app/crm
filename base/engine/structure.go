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
	"unicode/utf8"

	"github.com/llocal-app/crm/base/define"
	"github.com/llocal-app/crm/base/i18n"
)

type FieldSpec struct {
	Object      string  `json:"object"`
	Name        string  `json:"name"`
	Label       string  `json:"label"`
	Help        string  `json:"help"`
	Type        string  `json:"type"`
	Length      int64   `json:"length"`
	Scale       *int64  `json:"scale"`
	Lookup      string  `json:"lookup"`
	OnDelete    string  `json:"on_delete"`
	Values      []Value `json:"values"`
	Controlling string  `json:"controlling_field"`
	Format      string  `json:"format"`
	Kind        string  `json:"kind"`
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
	// With is what is written with the new field, or it isn't made.
	With func(tx *sql.Tx, field int64) error `json:"-"`
}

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

type ObjectSpec struct {
	Name          string `json:"name"`
	Label         string `json:"label"`
	Plural        string `json:"plural_label"`
	Icon          string `json:"icon"`
	DefaultAccess string `json:"default_access"`
	NameLabel     string `json:"name_label"`
	NameFormat    string `json:"name_format"`
	Tab           string `json:"tab"`
}

var (
	IndexRows, DropRows = 200000, 50000

	CustomName = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*__c$`)
	notName    = regexp.MustCompile(`[^a-z0-9]+`)
	layouts    = []string{"table", "board"}
	columnType = map[string]string{"text": "TEXT", "long_text": "TEXT", "rich_text": "TEXT", "number": "REAL", "currency": "INTEGER", "percent": "REAL",
		"date": "TEXT", "datetime": "TEXT", "checkbox": "INTEGER NOT NULL DEFAULT 0", "picklist": "TEXT", "multi_picklist": "TEXT", "email": "TEXT",
		"phone": "TEXT", "url": "TEXT", "lookup": "INTEGER", "stage": "INTEGER", "auto_number": "TEXT", "rollup": "REAL",
		"multi_lookup": "TEXT", "rank": "TEXT", "duration": "INTEGER", "decimal": "INTEGER"}
)

func named(name, label string) (string, error) {
	stem := strings.Trim(notName.ReplaceAllString(strings.ToLower(strings.TrimSuffix(cmp.Or(name, label), "__c")), "_"), "_")
	if name = stem + "__c"; !CustomName.MatchString(name) || len(name) > 43 {
		return "", Refusing(400, i18n.T("object.name", "Give it a name of letters, digits and single underscores that starts with a letter, 40 characters at most."))
	}
	return name, nil
}

func labelFree(in []*Object, label string, self *Field) error {
	for _, x := range in {
		for _, f := range x.Fields {
			if f != self && strings.EqualFold(f.Label, strings.TrimSpace(label)) {
				return RefusingOn("label", i18n.T("field.label_taken", "{plural} already have a field labelled {label}. Give this one a label of its own.", "plural", x.Plural, "label", f.Label))
			}
		}
	}
	return nil
}

func (c *Catalog) objectLabelFree(label, plural string, self *Object) error {
	for _, x := range c.Objects {
		if x != self && x.RemovedAt == "" && (strings.EqualFold(x.Label, strings.TrimSpace(label)) || strings.EqualFold(x.Plural, strings.TrimSpace(plural))) {
			return RefusingOn("label", i18n.T("object.label_taken", "There is already an object called {name}. Give this one a name of its own.", "name", x.Label))
		}
	}
	return nil
}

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

func (e *Engine) change(ctx context.Context, v *Viewer, area, operation string, do func(tx *sql.Tx, c *Catalog) (target string, err error)) error {
	return e.ChangeAs(ctx, v, area, operation, func(tx *sql.Tx, c *Catalog) (string, any, error) {
		target, err := do(tx, c)
		return target, map[string]any{}, err
	})
}

func Unchanged(operation string, detail []byte) bool {
	var d struct{ Was, Now any }
	if operation != "changed" || json.Unmarshal(detail, &d) != nil || d.Was == nil && d.Now == nil {
		return false
	}
	was, _ := json.Marshal(d.Was)
	now, _ := json.Marshal(d.Now)
	return string(was) == string(now)
}

func (e *Engine) ChangeAs(ctx context.Context, v *Viewer, area, operation string, do func(tx *sql.Tx, c *Catalog) (target string, detail any, err error)) error {
	if v == nil || !v.Admin {
		return Refusing(403, i18n.T("setup.admin", "Only an Admin changes Setup."))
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
		if err := e.audited(ctx, tx, v, area, operation, target, said); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE job SET run_at = ? WHERE kind = 'flow_check' AND EXISTS (SELECT 1 FROM flow WHERE is_active = 1)`, e.Stamp()); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if err := e.Load(ctx); err != nil {
		return err
	}
	e.Changed(Event{Object: "catalog"})
	e.hurry()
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

func (e *Engine) tabGroups() []string {
	var groups []string
	for _, tabs := range e.tabs {
		groups = append(groups, tabs.Group)
	}
	return groups
}

func (e *Engine) MakeObject(ctx context.Context, v *Viewer, spec ObjectSpec) (*Object, error) {
	name, err := named(spec.Name, spec.Label)
	if err != nil {
		return nil, err
	}
	err = e.change(ctx, v, "object", "made", func(tx *sql.Tx, c *Catalog) (string, error) {
		access := cmp.Or(spec.DefaultAccess, "edit")
		switch {
		case spec.Label == "":
			return "", Refusing(400, i18n.T("object.label", "Give the object a label, like Project."))
		case c.ByName[name] != nil:
			return "", Refusing(400, i18n.T("object.taken", "There is already an object called {name}.", "name", name))
		case !slices.Contains([]string{"edit", "read", "private"}, access):
			return "", Refusing(400, i18n.T("object.access", "An object's records are open to edit, to read, or private."))
		case spec.Tab != "" && !slices.Contains(e.tabGroups(), spec.Tab):
			return "", Refusing(400, i18n.T("object.tab", "A tab is in {groups}.", "groups", either(e.tabGroups())))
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
				return "", Refusing(400, i18n.T("object.number", "A number's format has a run of zeros in braces where the number goes, like {example}.", "example", "P-{0000}"))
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
		if err := run(ctx, tx,
			fmt.Sprintf(`CREATE TABLE %s (id INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE, name TEXT) STRICT`, Ident(name)),
			fmt.Sprintf(`CREATE TRIGGER %s AFTER DELETE ON %s BEGIN DELETE FROM record WHERE id = OLD.id; END`, Ident(name+"_gone"), Ident(name)),
			strings.Join(indexes(name, "name", false, required == 0), ""),
			fmt.Sprintf(`INSERT INTO _section (object_id, label, position) VALUES (%d, 'Details', 1)`, id),
			fmt.Sprintf(`INSERT INTO _section_field (section_id, field_id, position) SELECT last_insert_rowid(), column1, column2 FROM (VALUES (%d, 1), (%d, 2))`, field, owner),
			fmt.Sprintf(`INSERT INTO _list_view (object_id, name, scope, columns, position, is_standard) VALUES
				(%[1]d, 'All', 'all', '%[2]s', 1, 1), (%[1]d, 'Mine', 'mine', '%[2]s', 2, 1), (%[1]d, 'Recently viewed', 'recent', '%[2]s', 3, 1)`, id, columns),
			tab); err != nil {
			return "", err
		}
		may := settled{Object: define.Object{Name: name, May: map[string]string{}}}
		for _, role := range e.roles {
			may.May[role.Name] = role.May
		}
		return name, carry(ctx, tx, nil, accessFacts(may))
	})
	return e.Catalog().ByName[name], err
}

func (e *Engine) MakeField(ctx context.Context, v *Viewer, spec FieldSpec) (*Field, error) {
	name, err := named(spec.Name, spec.Label)
	if err != nil {
		return nil, err
	}
	var id int64
	err = e.change(ctx, v, "field", "made", func(tx *sql.Tx, c *Catalog) (target string, err error) {
		defer func() {
			if err == nil && spec.With != nil {
				err = spec.With(tx, id)
			}
		}()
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
			return "", Refusing(400, i18n.T("field.none_custom", "{plural} take no fields of your own.", "plural", o.Plural))
		case spec.Label == "":
			return "", Refusing(400, i18n.T("field.needs_label", "Give the field a label."))
		case kind == "" && spec.Type != "formula":
			return "", Refusing(400, i18n.T("field.no_type", `"{type}" is not a type of field.`, "type", spec.Type))
		case spec.Unique && !slices.Contains([]string{"text", "number", "email", "phone", "url", "auto_number"}, spec.Type):
			return "", Refusing(400, i18n.T("field.unique_kinds", "Only a text, a number, an email, a phone, a web address or a number given in order can be unique."))
		}
		var in []*Object
		for _, x := range c.Objects {
			if x == o || x.base == o {
				if x.byName[name] != nil {
					return "", Refusing(400, i18n.T("field.taken", "{plural} already have a field called {name}.", "plural", x.Plural, "name", name))
				}
				in = append(in, x)
			}
		}
		if err := labelFree(in, spec.Label, nil); err != nil {
			return "", err
		}
		var lookup, onDelete, formulaType, format, next, fn, over, by, of, filter any
		if spec.Values, err = stepped(spec.Values); err != nil {
			return "", err
		}
		switch spec.Type {
		case "lookup", "multi_lookup":
			target := c.ByName[spec.Lookup]
			if target == nil || target.RemovedAt != "" || target.Kind == "talk" {
				return "", Refusing(400, i18n.T("field.lookup_to", "Say what the lookup points at: an object's name, like {example}.", "example", o.Name))
			}
			if lookup = target.ID; spec.Type == "lookup" {
				onDelete = cmp.Or(spec.OnDelete, "clear")
			}
			if !slices.Contains([]string{"clear", "cascade", "restrict"}, spec.OnDelete) && spec.OnDelete != "" {
				return "", Refusing(400, i18n.T("field.lookup_end", "When what it points at is deleted, a lookup is cleared (clear), goes with it (cascade), or stops it (restrict)."))
			}
		case "formula":
			if formulaType = spec.FormulaType; gives[spec.FormulaType] == 0 {
				return "", Refusing(400, i18n.T("field.formula_gives", "Say what the formula gives: text, number, currency, percent, date, datetime or checkbox."))
			}
			self := &Field{Name: name, Type: "formula", Formula: spec.Formula, FormulaType: spec.FormulaType, Custom: true}
			if _, err := Parse(spec.Formula, formulas{c, o, self}, Place{Object: o.Name, Gives: gives[spec.FormulaType], User: true}); err != nil {
				return "", &Error{Status: 400, Text: err.Error()}
			}
		case "auto_number":
			if format, next = cmp.Or(spec.Format, "{0000}"), 1; !numbered.MatchString(format.(string)) {
				return "", Refusing(400, i18n.T("field.number", "A number's format has a run of zeros in braces where the number goes, like {example}.", "example", "INV-{0000}"))
			}
			spec.Unique = true
		case "rollup":
			r := spec.Rollup
			if r == nil || c.ByName[r.Object] == nil || !slices.Contains([]string{"count", "sum", "min", "max"}, r.Fn) {
				return "", Refusing(400, i18n.T("field.rollup", "A roll-up counts, sums or takes the min or max (fn) of the records of an object that look up to this one."))
			}
			child := c.ByName[r.Object]
			link, field := child.byName[r.Lookup], child.byName[r.Field]
			switch {
			case link == nil || link.Type != "lookup" || !slices.Contains(c.family(link.Target), o):
				return "", Refusing(400, i18n.T("field.rollup_by", "Say which lookup of {plural} points here.", "plural", child.Plural))
			case r.Fn != "count" && (field == nil || field.Column == "" || !field.countable() && field.As() != "date" && field.As() != "datetime"):
				return "", Refusing(400, i18n.T("field.rollup_of", "Say which number, money or date field of {plural} to take.", "plural", child.Plural))
			}
			if fn, over, by = r.Fn, child.ID, link.ID; r.Fn != "count" {
				of = field.ID
			}
			if r.Fn == "count" || r.Fn == "sum" && strings.HasPrefix(columnType[field.As()], "INTEGER") {
				kind = "INTEGER"
			} else if strings.HasPrefix(field.As(), "date") {
				kind = "TEXT"
			}
			if r.Filter != "" {
				if _, err := c.Formula(r.Filter, Place{Object: child.Name, Gives: Checkbox}); err != nil {
					return "", &Error{Status: 400, Text: err.Error()}
				}
				filter = r.Filter
			}
		}
		probe := &Field{Name: name, Label: spec.Label, Type: spec.Type, Length: spec.Length, Scale: spec.Scale, Values: spec.Values, FormulaType: spec.FormulaType}
		if err := c.checkDefault(o, probe, spec.Default); err != nil {
			return "", err
		}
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
			is_required, is_unique, is_indexed, is_tracked, is_searchable, is_read_only, is_custom, kind, created_at, created_by)
			VALUES (?, ?, ?, nullif(?, ''), ?, ?, ?, ?, nullif(?, 0), ?, ?, ?, ?, ?, nullif(?, ''), ?, ?, ?, ?, ?, ?, nullif(?, ''), ?, ?, ?, ?, ?, ?, 1, nullif(?, ''), ?, nullif(?, 0))`,
			home.ID, name, column, spec.Alias, only, spec.Label, spec.Help, spec.Type, spec.Length, spec.Scale, lookup, onDelete,
			format, next, spec.Formula, formulaType, fn, over, by, of, filter, spec.Default,
			spec.Required, spec.Unique, spec.Indexed, spec.Tracked, spec.Searchable, spec.Type == "formula" || spec.Type == "auto_number" || spec.Type == "rollup" || spec.Type == "rank", spec.Kind, e.Stamp(), v.ID)
		if err != nil {
			return "", err
		}
		id, _ = res.LastInsertId()
		for n, value := range spec.Values {
			if _, err := tx.ExecContext(ctx, `INSERT INTO _picklist_value (field_id, value, label, position, color, is_default) VALUES (?, ?, ?, ?, ?, ?)`,
				id, value.Value, cmp.Or(value.Label, value.Value), n+1, value.Color, value.Default); err != nil {
				return "", Refusing(400, i18n.T("field.picklist", "A picklist's values are each there once, with no ; in them, and one default at most."))
			}
		}
		if err := nest(ctx, tx, id, spec.Values); err != nil {
			return "", err
		}
		if spec.Controlling != "" || slices.ContainsFunc(spec.Values, func(v Value) bool { return len(v.When) > 0 }) {
			if err := depend(ctx, tx, o, &Field{ID: id, Type: spec.Type}, spec.Controlling, spec.Values); err != nil {
				return "", err
			}
		}
		if spec.Type == "rank" {
			ddl := append([]string{fmt.Sprintf(`ALTER TABLE %s ADD COLUMN %s %s`, Ident(home.Table), Ident(column.(string)), kind), ranking(home.Table, column.(string))},
				indexes(home.Table, column.(string), true, false)...)
			for _, index := range e.near(o, column.(string)) {
				ddl = append(ddl, index.ddl)
			}
			return o.Name + "." + name, run(ctx, tx, ddl...)
		}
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
		if spec.Type == "multi_lookup" {
			return o.Name + "." + name, run(ctx, tx, linking(home.Table, column.(string), id)...)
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

type holder struct {
	table, column string
	id            int64
	source        string
	object        string
	what          string
}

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

func (e *Engine) ChangeField(ctx context.Context, v *Viewer, object, name string, patch map[string]any) error {
	return e.ChangeAs(ctx, v, "field", "changed", func(tx *sql.Tx, c *Catalog) (string, any, error) {
		target, err := e.changeField(ctx, tx, c, object, name, patch)
		if err != nil {
			return "", nil, err
		}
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
			return "", Refusing(404, i18n.T("field.none_own", "{plural} have no field of their own called {name}.", "plural", o.Plural, "name", name))
		}
		for _, key := range slices.Sorted(maps.Keys(patch)) {
			value := patch[key]
			text, _ := value.(string)
			yes, _ := value.(bool)
			switch key {
			case "label", "help", "default_value":
				set := key + " = ?"
				if key == "label" && text == "" {
					return "", Refusing(400, i18n.T("field.has_label", "A field has a label."))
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
					return "", Refusing(400, i18n.T("field.index_custom", "Only a custom field with a column is marked as filtered often."))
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
					return "", Refusing(400, i18n.T("field.unique_custom", "Only a custom text, number, email, phone, web address or number given in order can be unique."))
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
					return "", Refusing(400, i18n.T("field.shared_value", "Two {plural} share a value of {field}, so it can't be unique until one changes.", "plural", strings.ToLower(o.Plural), "field", f.Label))
				} else if err != nil {
					return "", err
				}
			case "formula":
				if f.Type != "formula" {
					return "", Refusing(400, i18n.T("field.not_formula", "{field} is not a formula field.", "field", f.Label))
				}
				self := *f
				self.Formula = text
				if _, err := Parse(text, formulas{c, o, &self}, Place{Object: o.Name, Gives: gives[f.FormulaType], User: true}); err != nil {
					return "", &Error{Status: 400, Text: err.Error()}
				}
				if _, err := tx.ExecContext(ctx, `UPDATE _field SET formula = ? WHERE id = ?`, text, f.ID); err != nil {
					return "", err
				}
			case "values":
				raw, _ := json.Marshal(value)
				var values []Value
				if json.Unmarshal(raw, &values) != nil || f.Type != "picklist" && f.Type != "multi_picklist" || f.valuesOf != 0 {
					return "", Refusing(400, i18n.T("field.own_picklist", "Give a picklist of its own its values, in order."))
				}
				if values, err = stepped(values); err != nil {
					return "", err
				}
				if _, err := tx.ExecContext(ctx, `UPDATE _picklist_value SET is_active = 0, is_default = 0 WHERE field_id = ?`, f.ID); err != nil {
					return "", err
				}
				for n, pv := range values {
					if _, err := tx.ExecContext(ctx, `INSERT INTO _picklist_value (field_id, value, label, position, color, meaning, is_default, is_active) VALUES (?, ?, ?, ?, ?, nullif(?, ''), ?, ?)
						ON CONFLICT (field_id, value) DO UPDATE SET label = excluded.label, position = excluded.position, color = excluded.color, meaning = coalesce(excluded.meaning, meaning),
						is_default = excluded.is_default, is_active = excluded.is_active`, f.ID, pv.Value, cmp.Or(pv.Label, pv.Value), n+1, pv.Color, pv.Meaning, pv.Default, pv.Active); err != nil {
						return "", Refusing(400, i18n.T("field.picklist", "A picklist's values are each there once, with no ; in them, and one default at most."))
					}
				}
				if err := nest(ctx, tx, f.ID, values); err != nil {
					return "", err
				}
				controlling := f.Controlling
				if name, ok := patch["controlling_field"]; ok {
					controlling, _ = name.(string)
				}
				if err := depend(ctx, tx, o, f, controlling, values); err != nil {
					return "", err
				}
			case "controlling_field":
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
					return "", Refusing(400, i18n.T("field.rename_custom", "Only a custom field is renamed. A standard field's label can change."))
				}
				for _, x := range c.Objects {
					if x.byName[f.Name] == f && x.byName[renamed] != nil && renamed != f.Name {
						return "", Refusing(400, i18n.T("field.taken", "{plural} already have a field called {name}.", "plural", x.Plural, "name", renamed))
					}
				}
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
				for _, tell := range e.renaming {
					if err := tell(ctx, tx, f, renamed); err != nil {
						return "", err
					}
				}
				if _, err := tx.ExecContext(ctx, `UPDATE _field SET name = ? WHERE id = ?`, renamed, f.ID); err != nil {
					return "", err
				}
			default:
				return "", Refusing(400, i18n.T("field.cant_change", "{key} can't be changed on a field. Its label, help, default_value, name, formula, values, controlling_field, is_required, is_unique, is_tracked, is_searchable and is_indexed can.", "key", key))
			}
		}
		return o.Name + "." + name, nil
	}
}

func (c *Catalog) checkDefault(o *Object, f *Field, def string) error {
	switch {
	case def == "":
		return nil
	case f.Type == "formula" || f.Type == "rollup" || f.Type == "auto_number":
		return Refusing(400, i18n.T("field.no_default", "{field} is worked out, so it has no default.", "field", f.Label))
	case strings.HasPrefix(def, "="):
		if _, err := c.Formula(def[1:], Place{Object: o.Name, Gives: gives[f.As()], User: true}); err != nil {
			return Refusing(400, i18n.T("field.bad_default", "The default of {field}: {problem}", "field", f.Label, "problem", err.Error()))
		}
		return nil
	}
	_, err := c.Value(f, def, false)
	return err
}

func depend(ctx context.Context, tx *sql.Tx, o *Object, f *Field, controlling string, values []Value) error {
	var ctl any
	if controlling != "" {
		c := o.byName[controlling]
		if c == nil || c.Type != "picklist" || c.ID == f.ID || f.Type != "picklist" && f.Type != "multi_picklist" {
			return Refusing(400, i18n.T("field.controlling", "A picklist's values depend on another picklist of {plural}: say which in controlling_field.", "plural", strings.ToLower(o.Plural)))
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
				return Refusing(400, i18n.T("field.bad_when", "{value}'s when names {when}, which is not a value of the field it depends on (controlling_field).", "value", v.Value, "when", when))
			}
		}
	}
	return nil
}

func (e *Engine) RemoveField(ctx context.Context, v *Viewer, object, name string) error {
	return e.change(ctx, v, "field", "removed", func(tx *sql.Tx, c *Catalog) (string, error) {
		o, err := c.Object(object)
		if err != nil {
			return "", err
		}
		f := o.byName[name]
		if f == nil || !f.Custom {
			return "", Refusing(400, i18n.T("field.remove_custom", "Only a custom field is removed, and {plural} have none called {name}.", "plural", o.Plural, "name", name))
		}
		err = c.naming(ctx, tx, f, func(h holder, _ [][2]int) error {
			if h.table == "_field" && h.id == f.ID {
				return nil
			}
			return Refusing(400, i18n.T("field.in_formula", "{field} is named in the formula of {what}. Change that first.", "field", f.Label, "what", h.what))
		})
		if err != nil {
			return "", err
		}
		for _, other := range c.FieldByID {
			if r := other.Rollup; other.RemovedAt == "" && (other.valuesOf == f.ID || other.controlling == f || r != nil && (r.lookup == f || r.field == f)) {
				return "", Refusing(400, i18n.T("field.used_by", "{other} uses {field}. Remove that first.", "other", other.Label, "field", f.Label))
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE _field SET removed_at = ? WHERE id = ?`, e.Stamp(), f.ID); err != nil {
			return "", err
		}
		return o.Name + "." + name, e.Queue(ctx, tx, "drop_field", fmt.Sprint(f.ID), e.Quiet(c, e.Now().AddDate(0, 0, 30)))
	})
}

func (e *Engine) RestoreField(ctx context.Context, v *Viewer, id int64) error {
	return e.change(ctx, v, "field", "restored", func(tx *sql.Tx, c *Catalog) (string, error) {
		f := c.FieldByID[id]
		if f == nil || f.RemovedAt == "" {
			return "", Refusing(404, i18n.T("field.not_binned", "That field isn't in Setup's bin."))
		}
		for _, x := range c.Objects {
			if x != f.Object && (x.base != f.Object || f.onlyFor != 0 && f.onlyFor != x.ID) {
				continue
			}
			if x.byName[f.Name] != nil {
				return "", Refusing(400, i18n.T("field.name_used", "{plural} have a field called {name} now. Rename that one, then restore this.", "plural", x.Plural, "name", f.Name))
			}
			if err := labelFree([]*Object{x}, f.Label, f); err != nil {
				return "", err
			}
		}
		return f.Object.Name + "." + f.Name, run(ctx, tx, fmt.Sprintf(`UPDATE _field SET removed_at = NULL WHERE id = %d`, id),
			fmt.Sprintf(`DELETE FROM job WHERE kind = 'drop_field' AND about = '%d'`, id))
	})
}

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
				return "", Refusing(400, i18n.T("object.can_change", "An object's label, plural_label, icon and default_access can be changed."))
			}
			if _, err := tx.ExecContext(ctx, `UPDATE _object SET `+key+` = ? WHERE id = ?`, value, o.ID); err != nil {
				return "", Refusing(400, i18n.T("object.access_parent", "An object's records are open to edit, to read, private, or follow a parent."))
			}
		}
		return name, nil
	})
}

func (e *Engine) RemoveObject(ctx context.Context, v *Viewer, name string) error {
	return e.change(ctx, v, "object", "removed", func(tx *sql.Tx, c *Catalog) (string, error) {
		o, err := c.Object(name)
		if err != nil {
			return "", err
		}
		if !o.Custom {
			return "", Refusing(400, i18n.T("object.remove_custom", "Only a custom object is removed."))
		}
		for _, f := range c.FieldByID {
			if r := f.Rollup; f.RemovedAt == "" && f.Object != o && f.Object.RemovedAt == "" && (f.Target == o || r != nil && r.Object == o.Name) {
				return "", Refusing(400, i18n.T("object.pointed_at", "{field} on {on} points at {plural}. Remove that field first.", "field", f.Label, "on", f.Object.Plural, "plural", o.Plural))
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
			return "", Refusing(404, i18n.T("object.not_binned", "That object isn't in Setup's bin."))
		}
		if err := c.objectLabelFree(o.Label, o.Plural, o); err != nil {
			return "", err
		}
		return name, run(ctx, tx, fmt.Sprintf(`UPDATE _object SET removed_at = NULL WHERE id = %d`, o.ID),
			fmt.Sprintf(`DELETE FROM job WHERE kind = 'drop_object' AND about = '%d'`, o.ID))
	})
}

func (e *Engine) SaveRule(ctx context.Context, v *Viewer, object string, r Rule) (id int64, err error) {
	err = e.change(ctx, v, "rule", map[bool]string{true: "changed", false: "made"}[r.ID != 0], func(tx *sql.Tx, c *Catalog) (string, error) {
		o, err := c.Object(object)
		if err != nil {
			return "", err
		}
		var field any
		switch f := o.byName[r.Field]; {
		case !o.Stored():
			return "", Refusing(400, i18n.T("rule.none_here", "{plural} take no rules.", "plural", o.Plural))
		case strings.TrimSpace(r.Name) == "" || strings.TrimSpace(r.Message) == "":
			return "", Refusing(400, i18n.T("rule.needs", "A rule has a name, and a message that tells people what to change."))
		case r.Field != "" && f == nil:
			return "", Refusing(400, i18n.T("rule.no_field", "{plural} have no field called {name} to show the message beside.", "plural", o.Plural, "name", r.Field))
		case f != nil:
			field = f.ID
		}
		criteria, err := c.Formula(r.Criteria, Place{Object: o.Name, Gives: Checkbox, Before: true, User: true})
		if err != nil {
			return "", &Error{Status: 400, Text: err.Error()}
		}
		for _, n := range criteria.Names() {
			before := strings.ToUpper(strings.TrimRight(r.Criteria[:n.Pos], " \t\n"))
			if f := o.byName[n.Field]; len(n.Path) == 0 && f != nil && f.Rollup != nil && f.manual == nil &&
				(strings.HasSuffix(before, "ISCHANGED(") || strings.HasSuffix(before, "PRIORVALUE(")) {
				return "", Refusing(400, i18n.T("rule.after", "{field} is worked out after the rules, so a rule can't ask what a save changes of it. Compare its value instead.", "field", f.Label))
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
			return "", Refusing(404, i18n.T("rule.none", "{plural} have no such rule.", "plural", o.Plural))
		case err != nil && strings.Contains(err.Error(), "UNIQUE"):
			return "", Refusing(400, i18n.T("rule.taken", "{plural} already have a rule called {name}.", "plural", o.Plural, "name", r.Name))
		}
		return o.Name + "." + r.Name, err
	})
	return id, err
}

func (e *Engine) RemoveRule(ctx context.Context, v *Viewer, id int64) error {
	return e.change(ctx, v, "rule", "removed", func(tx *sql.Tx, c *Catalog) (string, error) {
		var name string
		if err := tx.QueryRowContext(ctx, `DELETE FROM _validation_rule WHERE id = ? RETURNING name`, id).Scan(&name); err == sql.ErrNoRows {
			return "", Refusing(404, i18n.T("same.no_rule", "There's no such rule."))
		} else if err != nil {
			return "", err
		}
		return name, nil
	})
}

// Every list view is kept in memory for everybody, whoever's it is.
const (
	viewLongest = 10_000
	viewsMost   = 200
)

func (e *Engine) SaveView(ctx context.Context, v *Viewer, object string, view View) (int64, error) {
	c := e.Catalog()
	o, err := c.Object(object)
	if err != nil {
		return 0, err
	}
	if v == nil || v.ID == 0 && view.Mine {
		return 0, Refusing(403, i18n.T("view.signed_in", "Sign in to save a view."))
	}
	if _, err := e.ListSQL(c, v, Query{Object: object, Fields: view.Columns, Filters: view.Filters, Sort: view.Sort, Scope: view.Scope}); err != nil {
		return 0, err
	}
	row, err := c.viewRow(o, view)
	if err != nil {
		return 0, err
	}
	shares := view.Shared
	if shares == nil && !view.Mine && view.ID == 0 {
		shares = []Share{{With: Everyone}}
	}
	id := view.ID
	err = e.Write(ctx, v, func(w *Work) error {
		if id == 0 {
			// Those for everybody, which an Admin or a move makes, are no one person's.
			var held int
			if err := w.Tx.QueryRowContext(ctx, `SELECT count(*) FROM _list_view t WHERE user_id = ? AND NOT EXISTS (SELECT 1 FROM share WHERE kind = 'view' AND thing = t.id AND audience = ?)`, w.Me(), Everyone).Scan(&held); err != nil {
				return err
			} else if held >= viewsMost && !slices.ContainsFunc(shares, func(s Share) bool { return s.With == Everyone }) {
				return Refusing(400, i18n.T("view.most", "You have {n} views, and that is the most. Change one, or delete one.", "n", viewsMost))
			}
			if err := w.Tx.QueryRowContext(ctx, `INSERT INTO _list_view (name, scope, filters, columns, sort, layout, board_field_id, group_field_id, object_id, user_id, position, created_at, updated_at)
				SELECT ?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, coalesce(max(position), 0) + 1, ?11, ?11 FROM _list_view WHERE object_id = ?9 RETURNING id`,
				append(row, o.ID, w.Me(), w.Now)...).Scan(&id); err != nil {
				return mended(err, o)
			}
		} else {
			if _, err := e.changing(ctx, w.Tx, v, "view", id, func(s *Standing) bool { return s.Change }); err != nil {
				return err
			}
			if err := w.Exec(`UPDATE _list_view SET name = ?, scope = ?, filters = ?, columns = ?, sort = ?, layout = ?, board_field_id = ?, group_field_id = ?, updated_at = ?
				WHERE id = ? AND object_id = ?`, append(row, w.Now, id, o.ID)...); err != nil {
				return mended(err, o)
			}
			if err := w.Exec(`DELETE FROM view_columns WHERE user_id = ? AND list_view_id = ?`, v.ID, id); err != nil {
				return err
			}
		}
		if shares == nil {
			return nil
		}
		return w.Share("view", id, shares)
	})
	// Read again before pages are told: one that asks at once finds the view.
	return id, e.reshared(ctx, "view", err)
}

func (c *Catalog) viewRow(o *Object, view View) ([]any, error) {
	type sorted struct {
		Field any  `json:"field"`
		Desc  bool `json:"desc"`
	}
	columns, sorts := []any{}, []sorted{}
	filters, err := c.saved(o, view.Filters)
	if err != nil {
		return nil, err
	}
	for _, col := range view.Columns {
		ids, err := c.idsOf(o, col)
		if err != nil {
			return nil, err
		}
		columns = append(columns, ids)
	}
	for _, s := range view.Sort {
		path, desc := strings.CutPrefix(s, "-")
		ids, err := c.idsOf(o, path)
		if err != nil {
			return nil, err
		}
		sorts = append(sorts, sorted{ids, desc})
	}
	var board any
	switch layout := cmp.Or(view.Layout, "table"); {
	case !slices.Contains(layouts, layout):
		return nil, Refusing(400, i18n.T("view.layout", "A list is drawn as {layouts}.", "layouts", either(layouts)))
	case layout == "board":
		f := o.byName[view.Board]
		if f == nil || f.Type != "stage" && f.As() != "picklist" {
			return nil, Refusing(400, i18n.T("view.board", "A board's columns are a stage or a picklist: say which in board_field."))
		}
		board = f.ID
	}
	var group any
	if view.Group != "" {
		f := o.byName[view.Group]
		if f == nil || !f.groups() {
			return nil, ungrouped(view.Group)
		}
		group = f.ID
	}
	fj, _ := json.Marshal(filters)
	cj, _ := json.Marshal(columns)
	sj, _ := json.Marshal(sorts)
	if utf8.RuneCountInString(view.Name) > 255 {
		return nil, RefusingOn("name", i18n.T("view.name_long", "A view’s name is 255 characters at most."))
	} else if len(fj)+len(cj)+len(sj) > viewLongest {
		return nil, RefusingOn("filters", i18n.T("view.long", "A view’s filters, columns and sorting come to {n, number} characters at most.", "n", viewLongest))
	}
	return []any{view.Name, cmp.Or(view.Scope, "all"), string(fj), string(cj), string(sj), cmp.Or(view.Layout, "table"), board, group}, nil
}

func (e *Engine) DeleteView(ctx context.Context, v *Viewer, id int64) error {
	err := e.Write(ctx, v, func(w *Work) error {
		if s, err := e.thingIn(ctx, w.Tx, v, "view", id); err != nil || !s.Give {
			return cmp.Or[error](err, Refusing(404, i18n.T("view.none_to_remove", "There's no such view of yours to remove. All, Mine and Recently viewed stay.")))
		}
		return w.Exec(`DELETE FROM _list_view WHERE id = ?`, id)
	})
	return e.reshared(ctx, "view", err)
}

func (e *Engine) ViewColumns(ctx context.Context, v *Viewer) (map[int64][]string, error) {
	out, c := map[int64][]string{}, e.Catalog()
	return out, Each(ctx, e.db, `SELECT list_view_id, columns FROM view_columns WHERE user_id = ?`, []any{v.Self()}, func(rows *sql.Rows) error {
		var id int64
		var kept string
		var columns []json.RawMessage
		if err := cmp.Or(rows.Scan(&id, &kept), json.Unmarshal([]byte(kept), &columns)); err != nil {
			return err
		}
		out[id] = []string{}
		for _, one := range columns {
			if path := c.pathOf(one); path != "" {
				out[id] = append(out[id], path)
			}
		}
		return nil
	})
}

func (e *Engine) KeepColumns(ctx context.Context, v *Viewer, id int64, columns []string) error {
	if _, err := e.Thing(ctx, v, "view", id); err != nil {
		return err
	}
	if len(columns) == 0 {
		_, err := e.db.ExecContext(ctx, `DELETE FROM view_columns WHERE user_id = ? AND list_view_id = ?`, v.ID, id)
		return err
	}
	c := e.Catalog()
	kept := []any{}
	for _, o := range c.Objects {
		if !slices.ContainsFunc(o.Views, func(x *View) bool { return x.ID == id }) {
			continue
		}
		if _, err := e.ListSQL(c, v, Query{Object: o.Name, Fields: columns}); err != nil {
			return err
		}
		for _, one := range columns {
			ids, err := c.idsOf(o, one)
			if err != nil {
				return err
			}
			kept = append(kept, ids)
		}
	}
	raw, _ := json.Marshal(kept)
	_, err := e.db.ExecContext(ctx, `INSERT INTO view_columns (user_id, list_view_id, columns) VALUES (?, ?, ?) ON CONFLICT DO UPDATE SET columns = excluded.columns`, v.ID, id, string(raw))
	return err
}

func (f *Field) columnType() string {
	as := f.As()
	switch {
	case f.Rollup != nil && (f.Rollup.Fn == "count" || f.Rollup.Fn == "sum" && strings.HasPrefix(columnType[as], "INTEGER")):
		return "INTEGER"
	case f.Rollup != nil && strings.HasPrefix(as, "date"):
		return "TEXT"
	}
	return columnType[f.Type]
}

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
	ours := func(o *Object) bool {
		return o.Custom || slices.ContainsFunc(e.objects, func(d define.Object) bool { return d.Name == o.Name })
	}
	made := map[*Object][]string{}
	var tables, triggers, columns, indexed []string
	var index []int64
	for _, id := range slices.Sorted(maps.Keys(c.FieldByID)) {
		f, o := c.FieldByID[id], c.FieldByID[id].Object
		if f.Column == "" || f.RemovedAt != "" || o.RemovedAt != "" || !f.Custom && !ours(o) || !o.Stored() && o.Kind != "base" {
			continue
		}
		column := Ident(f.Column) + " " + f.columnType()
		if f.Of != nil && !have[o.Table+"__"+f.Column+"__made"] {
			indexed = append(indexed, linking(o.Table, f.Column, id)...)
		}
		if !have[o.Table] {
			made[o] = append(made[o], column)
			indexed = append(indexed, indexes(o.Table, f.Column, f.indexed() || f.IsName, f.Unique)...)
			continue
		}
		if !have[o.Table+"."+f.Column] {
			columns = append(columns, fmt.Sprintf(`ALTER TABLE %s ADD COLUMN %s`, Ident(o.Table), column))
			if f.Type == "rank" {
				columns = append(columns, ranking(o.Table, f.Column))
			}
		}
		if f.indexed() && !have[o.Table+"__"+f.Column] || (f.Unique && !have[o.Table+"__"+f.Column+"__u"]) {
			index = append(index, id)
		}
	}
	for _, o := range c.Objects {
		if !o.Stored() || o.base != nil || o.RemovedAt != "" {
			continue
		}
		if ours(o) && !have[o.Table] {
			tables = append(tables, fmt.Sprintf(`CREATE TABLE %s (%s) STRICT`, Ident(o.Table), strings.Join(append([]string{"id INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE"}, made[o]...), ", ")))
		}
		if !have[o.Table+"_gone"] {
			triggers = append(triggers, fmt.Sprintf(`CREATE TRIGGER %s AFTER DELETE ON %s BEGIN DELETE FROM record WHERE id = OLD.id; END`, Ident(o.Table+"_gone"), Ident(o.Table)))
		}
	}
	for _, o := range c.Objects {
		if o.RemovedAt != "" {
			continue
		}
		wanted := e.counted(o)
		if f := o.ranked(); f != nil {
			wanted = append(wanted, e.near(o, f.Column)...)
		}
		for _, index := range wanted {
			if !have[index.name] {
				indexed = append(indexed, index.ddl)
			}
		}
	}
	ddl := slices.Concat(tables, triggers, columns, indexed)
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
