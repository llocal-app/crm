package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Catalog is every object, field, picklist value, section, list view, pipeline and stage,
// read whole from the catalog's tables. Nothing in it changes once it is made.
type Catalog struct {
	Objects   []*Object   `json:"objects"`
	Pipelines []*Pipeline `json:"pipelines"`
	Tabs      []Tab       `json:"tabs"`
	Company   Company     `json:"company"`

	ByName    map[string]*Object `json:"-"`
	ByID      map[int64]*Object  `json:"-"`
	FieldByID map[int64]*Field   `json:"-"`
	StageByID map[int64]*Stage   `json:"-"`
	stage     *Object            // the stage table, as a path and a formula reach it
	zone      *time.Location
	// pointers are the columns of any table that point at a record by a foreign key.
	pointers []pointer
	// ordered are the columns ("table.column") that a whole index leads with: a list in
	// that column's order can be read off the index.
	Ordered map[string]bool `json:"-"`
	// gone are the fields in Setup's bin.
	gone []*Field
	// words are what other systems call its objects and fields.
	words *Words
	// roles are those object_access has rows for: every role but Admin, who needs none.
	roles []string
}

type pointer struct{ table, column, parent string }

type Company struct {
	Name     string `json:"name"`
	Currency string `json:"currency"`
	Digits   int    `json:"currency_digits"`
	Zone     string `json:"time_zone"`
	// FiscalMonth is the month (1 to 12) the company's year starts in: its quarters and its
	// year count from it.
	FiscalMonth int `json:"fiscal_year_month"`
	// Language is the company's own; Languages those it offers; WeekStart 1 Monday to 7
	// Sunday, 0 for as the reader's language has it.
	Language  string   `json:"language"`
	Languages []string `json:"languages"`
	WeekStart int      `json:"week_start,omitempty"`
	// TaxRate is the sales tax every quote carries, a percent to two places; 0 charges none.
	TaxRate float64 `json:"tax_rate,omitempty"`
	// DayFrom and DayTo are the company's working day, the earliest its hours start and the
	// latest they end, in minutes after midnight: what a calendar opens at. None without hours.
	DayFrom int `json:"day_from,omitempty"`
	DayTo   int `json:"day_to,omitempty"`
	// ZoneUnset: nobody has saved the company's settings, so its zone is UTC by default and the
	// first Admin's browser gives it one (LearnZone).
	ZoneUnset bool `json:"zone_unset,omitempty"`
}

type Object struct {
	ID            int64      `json:"id"`
	Name          string     `json:"name"`
	Kind          string     `json:"kind"`
	DefaultAccess string     `json:"default_access,omitempty"`
	Label         string     `json:"label"`
	Plural        string     `json:"plural_label"`
	Icon          string     `json:"icon,omitempty"`
	Custom        bool       `json:"is_custom,omitempty"`
	RemovedAt     string     `json:"removed_at,omitempty"`
	NameField     string     `json:"name_field,omitempty"`
	Parent        string     `json:"parent_field,omitempty"`
	Fields        []*Field   `json:"fields"`
	Sections      []*Section `json:"sections,omitempty"`
	Views         []*View    `json:"views,omitempty"`
	// Related are the lookups that point at this object: its related lists, in the tabs' order.
	Related []Related `json:"related,omitempty"`
	// Rules are its validation rules, for an Admin.
	Rules []*Rule `json:"rules,omitempty"`
	// Teams are the teams its records may be with until someone takes them: team_object.
	Teams []int64 `json:"teams,omitempty"`

	Table   string `json:"-"`
	base    *Object
	parent  *Field
	name    *Field
	byName  map[string]*Field
	rollups []*Field // the roll-ups, on other objects, over this one's records
	access  map[string]Rights
	over    *Field // its trait's: the time that says a record is history
}

type Related struct {
	Object string `json:"object"`
	Field  string `json:"field"`
}

type Field struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Label       string  `json:"label"`
	Help        string  `json:"help,omitempty"`
	Type        string  `json:"type"`
	Alias       string  `json:"alias,omitempty"`
	Length      int64   `json:"length,omitempty"`
	Scale       *int64  `json:"scale,omitempty"`
	Lookup      string  `json:"lookup,omitempty"`
	OnDelete    string  `json:"on_delete,omitempty"`
	Controlling string  `json:"controlling_field,omitempty"`
	Format      string  `json:"format,omitempty"`
	Formula     string  `json:"formula,omitempty"`
	FormulaType string  `json:"formula_type,omitempty"`
	Rollup      *Rollup `json:"rollup,omitempty"`
	Default     string  `json:"default_value,omitempty"`
	Required    bool    `json:"is_required,omitempty"`
	Unique      bool    `json:"is_unique,omitempty"`
	Indexed     bool    `json:"is_indexed,omitempty"`
	Tracked     bool    `json:"is_tracked,omitempty"`
	Searchable  bool    `json:"is_searchable,omitempty"`
	IsName      bool    `json:"is_name,omitempty"`
	ReadOnly    bool    `json:"is_read_only,omitempty"`
	Custom      bool    `json:"is_custom,omitempty"`
	RemovedAt   string  `json:"removed_at,omitempty"`
	Values      []Value `json:"values,omitempty"`
	// ConvertsTo is a lead's field's place on the record Convert makes: "account.industry".
	ConvertsTo string `json:"converts_to,omitempty"`
	// Unit is what a number counts where its type alone does not say: business_minutes, a
	// length of time counted in business hours.
	Unit string `json:"unit,omitempty"`
	// Broken is why its formula could not be read; it then reads as blank.
	Broken string `json:"broken,omitempty"`
	// Problem is why a job on it gave up: its index could not be made, or its removal finished.
	Problem string `json:"problem,omitempty"`

	Column  string  `json:"-"`
	Object  *Object `json:"-"` // where it is kept: the object, the base it shares a table with, or record
	onlyFor int64
	Target  *Object `json:"-"`
	parsed  *Formula
	filter  *Formula // a roll-up's
	manual  *Field   // the checkbox that says a roll-up's value was typed
	// controlling is the picklist whose value says which of this one's values are offered.
	controlling *Field
	// unsearched: hidden from some role, so never put into search.
	unsearched bool
	valuesOf   int64
	// roles is field_access: "hidden" or "read_only" for a role. reads are the fields a
	// formula or a roll-up works from, which hide it where they are hidden.
	roles map[string]string
	reads []*Field
	// readers and editors are the roles that may read its object's records, and change them;
	// nil for a field of every object.
	readers, editors map[string]bool
}

type Rollup struct {
	Fn     string `json:"fn"`
	Object string `json:"object"`
	Lookup string `json:"lookup"`
	Field  string `json:"field,omitempty"`
	Filter string `json:"filter,omitempty"`

	lookup, field *Field
}

type Value struct {
	Value   string   `json:"value"`
	Label   string   `json:"label"`
	Color   string   `json:"color,omitempty"`
	Meaning string   `json:"meaning,omitempty"`
	Default bool     `json:"is_default,omitempty"`
	Active  bool     `json:"is_active"`
	When    []string `json:"when,omitempty"` // the controlling field's values it is offered for
	id      int64
}

type Section struct {
	Label  string   `json:"label"`
	Fields []string `json:"fields"`
}

type View struct {
	ID       int64    `json:"id"`
	Name     string   `json:"name"`
	Mine     bool     `json:"is_mine,omitempty"`
	Scope    string   `json:"scope"`
	Filters  []Filter `json:"filters"`
	Columns  []string `json:"columns"`
	Sort     []string `json:"sort"`
	Layout   string   `json:"layout"`
	Board    string   `json:"board_field,omitempty"`
	Standard bool     `json:"is_standard,omitempty"`
	user     int64
}

type Pipeline struct {
	ID      int64    `json:"id"`
	Object  string   `json:"object"`
	Name    string   `json:"name"`
	Default bool     `json:"is_default,omitempty"`
	Active  bool     `json:"is_active"`
	Stages  []*Stage `json:"stages"`
	// Fields are what a record on it shows, in order; none: every field of its object.
	Fields []string `json:"fields,omitempty"`
}

type Stage struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Probability *int64 `json:"probability,omitempty"`
	Forecast    string `json:"forecast_category,omitempty"`
	Guidance    string `json:"guidance,omitempty"`
	Color       string `json:"color,omitempty"`
	Active      bool   `json:"is_active"`
	// StallDays is how long a record may sit here unchanged before it is stalled; 0 is 14.
	StallDays int64 `json:"stall_days,omitempty"`
	// Needs are the fields a record must have filled in to be moved here (stage_field).
	Needs    []Need    `json:"needs,omitempty"`
	Pipeline *Pipeline `json:"-"`
}

type Tab struct {
	App    string `json:"app"`
	Object string `json:"object"`
}

// Rule is a validation rule: when its criteria are true of a save, the save is refused with
// its message, beside its field.
type Rule struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Criteria string `json:"criteria"`
	Message  string `json:"message"`
	Field    string `json:"field,omitempty"`
	Active   bool   `json:"is_active"`
	// Broken is why its criteria can no longer be read (a field they name was removed behind
	// them); it then refuses nothing.
	Broken   string `json:"broken,omitempty"`
	criteria *Formula
}

// Zone is the company's time zone, which a day it names is in.
func (c *Catalog) Zone() *time.Location { return c.zone }

// Object finds an object people can ask for by name: one with records, or the kit's.
func (c *Catalog) Object(name string) (*Object, error) {
	o := c.ByName[name]
	if o == nil || o.RemovedAt != "" {
		return nil, Refuse(404, "There's no object called %s.", name)
	}
	return o, nil
}

// Field finds a field of the object by name.
func (o *Object) Field(name string) *Field { return o.byName[name] }

// stored says the object's records have a row in record.
func (o *Object) Stored() bool { return o.Kind == "record" || o.Kind == "detail" }

// family is the objects whose records a lookup to this one may point at: itself, or for a
// table shared by several, each of them; for record, every one.
func (c *Catalog) family(o *Object) []*Object {
	if o.Kind != "base" {
		return []*Object{o}
	}
	var all []*Object
	for _, x := range c.Objects {
		if x.Stored() && (x.base == o || o.Name == "record") {
			all = append(all, x)
		}
	}
	return all
}

func Str(v any) string {
	s, _ := v.(string)
	return s
}

func Num(v any) int64 {
	n, _ := v.(int64)
	return n
}

// table reads a whole query into rows by column name.
func Table(ctx context.Context, q Queryer, query string, args ...any) ([]map[string]any, error) {
	var out []map[string]any
	err := Each(ctx, q, query, args, func(rows *sql.Rows) error {
		names, _ := rows.Columns()
		values, into := make([]any, len(names)), make([]any, len(names))
		for i := range values {
			into[i] = &values[i]
		}
		if err := rows.Scan(into...); err != nil {
			return err
		}
		row := make(map[string]any, len(names))
		for i, n := range names {
			row[n] = values[i]
		}
		out = append(out, row)
		return nil
	})
	return out, err
}

// load reads the catalog and puts it in place.
func (e *Engine) Load(ctx context.Context) error {
	c := &Catalog{ByName: map[string]*Object{}, ByID: map[int64]*Object{}, FieldByID: map[int64]*Field{}, StageByID: map[int64]*Stage{}, words: &e.words}
	db := e.db

	rows, err := Table(ctx, db, `SELECT name, currency, currency_digits, time_zone, fiscal_year_month, language, languages, coalesce(week_start, 0) AS week_start, tax_rate,
		(SELECT min(from_minute) FROM business_hours_interval WHERE business_hours_id = company.business_hours_id) AS day_from,
		(SELECT max(to_minute) FROM business_hours_interval WHERE business_hours_id = company.business_hours_id) AS day_to,
		NOT EXISTS (SELECT 1 FROM setup_audit WHERE area = 'company') AS zone_unset FROM company`)
	if err != nil {
		return err
	}
	c.Company = Company{Name: Str(rows[0]["name"]), Currency: Str(rows[0]["currency"]), Digits: int(Num(rows[0]["currency_digits"])), Zone: Str(rows[0]["time_zone"]),
		FiscalMonth: int(Num(rows[0]["fiscal_year_month"])), Language: Str(rows[0]["language"]), WeekStart: int(Num(rows[0]["week_start"])), TaxRate: float64(Num(rows[0]["tax_rate"])) / 100,
		DayFrom: int(Num(rows[0]["day_from"])), DayTo: int(Num(rows[0]["day_to"])), ZoneUnset: Num(rows[0]["zone_unset"]) == 1}
	if err := json.Unmarshal([]byte(Str(rows[0]["languages"])), &c.Company.Languages); err != nil {
		return err
	}
	if c.zone, err = time.LoadLocation(c.Company.Zone); err != nil {
		return err
	}

	if rows, err = Table(ctx, db, `SELECT * FROM _object ORDER BY id`); err != nil {
		return err
	}
	parents := map[*Object]int64{}
	for _, r := range rows {
		o := &Object{ID: Num(r["id"]), Name: Str(r["name"]), Table: Str(r["table_name"]), Kind: Str(r["kind"]), DefaultAccess: Str(r["default_access"]),
			Label: Str(r["label"]), Plural: Str(r["plural_label"]), Icon: Str(r["icon"]), Custom: Num(r["is_custom"]) == 1, RemovedAt: Str(r["removed_at"]),
			byName: map[string]*Field{}, Fields: []*Field{}}
		o.base, parents[o] = c.ByID[Num(r["base_id"])], Num(r["parent_field_id"])
		c.Objects, c.ByName[o.Name], c.ByID[o.ID] = append(c.Objects, o), o, o
	}
	percent := int64(0)
	c.stage = &Object{Name: "stage", Table: "stage", Kind: "kit", Label: "Stage", Plural: "Stages", byName: map[string]*Field{}}
	for _, f := range []*Field{{Name: "name", Type: "text", IsName: true}, {Name: "category", Type: "text"}, {Name: "probability", Type: "percent", Scale: &percent},
		{Name: "position", Type: "number", Scale: &percent}} {
		f.Column, f.Object, f.Label = f.Name, c.stage, f.Name
		c.stage.Fields, c.stage.byName[f.Name] = append(c.stage.Fields, f), f
	}
	c.stage.name, c.ByName["stage"] = c.stage.Fields[0], c.stage

	if rows, err = Table(ctx, db, `SELECT * FROM _field ORDER BY id`); err != nil {
		return err
	}
	record := c.ByName["record"]
	var later []func() // what waits for every field to be read
	for _, r := range rows {
		f := &Field{ID: Num(r["id"]), Name: Str(r["name"]), Label: Str(r["label"]), Help: Str(r["help"]), Type: Str(r["type"]), Alias: Str(r["alias"]),
			Length: Num(r["length"]), OnDelete: Str(r["on_delete"]), Format: Str(r["format"]), Formula: Str(r["formula"]), FormulaType: Str(r["formula_type"]),
			Default: Str(r["default_value"]), Required: Num(r["is_required"]) == 1, Unique: Num(r["is_unique"]) == 1, Indexed: Num(r["is_indexed"]) == 1,
			Tracked: Num(r["is_tracked"]) == 1, Searchable: Num(r["is_searchable"]) == 1, IsName: Num(r["is_name"]) == 1, ReadOnly: Num(r["is_read_only"]) == 1,
			Custom: Num(r["is_custom"]) == 1, RemovedAt: Str(r["removed_at"]), Column: Str(r["column_name"]),
			Object: c.ByID[Num(r["object_id"])], onlyFor: Num(r["only_for_id"]), Target: c.ByID[Num(r["lookup_object_id"])],
			valuesOf: Num(r["values_field_id"])}
		if scale, ok := r["scale"].(int64); ok {
			f.Scale = &scale
		}
		if f.Target != nil {
			f.Lookup = f.Target.Name
		}
		f.Unit = e.units[f.Object.Name+"."+f.Name]
		if f.Type == "stage" {
			f.Target = c.stage
		}
		if fn := Str(r["rollup_fn"]); fn != "" {
			f.Rollup = &Rollup{Fn: fn, Object: c.ByID[Num(r["rollup_object_id"])].Name, Filter: Str(r["rollup_filter"])}
			later = append(later, func() {
				f.Rollup.lookup, f.Rollup.field = c.FieldByID[Num(r["rollup_lookup_id"])], c.FieldByID[Num(r["rollup_field_id"])]
				f.Rollup.Lookup = f.Rollup.lookup.Name
				if f.Rollup.field != nil {
					f.Rollup.Field = f.Rollup.field.Name
				}
			})
		}
		if to := Num(r["converts_to_id"]); to != 0 {
			later = append(later, func() { f.ConvertsTo = c.FieldByID[to].Object.Name + "." + c.FieldByID[to].Name })
		}
		if ctl := Num(r["controlling_field_id"]); ctl != 0 {
			later = append(later, func() { f.controlling = c.FieldByID[ctl]; f.Controlling = f.controlling.Name })
		}
		c.FieldByID[f.ID] = f
		if f.RemovedAt != "" {
			c.gone = append(c.gone, f)
		}
	}

	for _, resolve := range later {
		resolve()
	}
	failed, err := Table(ctx, db, `SELECT about, error FROM job WHERE kind IN ('index', 'drop_field') AND failed_at IS NOT NULL`)
	if err != nil {
		return err
	}
	for _, r := range failed {
		var id int64
		fmt.Sscan(Str(r["about"]), &id)
		if f := c.FieldByID[id]; f != nil {
			f.Problem = Str(r["error"])
		}
	}

	// Every object has its own fields, those of the table it shares that apply to it, and,
	// when its records are in the registry, the registry's. Only what has an owner has those two.
	for _, o := range c.Objects {
		for _, r := range rows {
			f := c.FieldByID[Num(r["id"])]
			own := f.Object == o || f.Object == o.base && (f.onlyFor == 0 || f.onlyFor == o.ID)
			shared := f.Object == record && o.Stored() && (o.Kind == "record" || !strings.HasPrefix(f.Name, "owner_"))
			if f.RemovedAt != "" || !own && !shared {
				continue
			}
			o.Fields, o.byName[f.Name] = append(o.Fields, f), f
			if f.IsName && own {
				o.name, o.NameField = f, f.Name
			}
		}
		if o.parent = c.FieldByID[parents[o]]; o.parent != nil {
			o.Parent = o.parent.Name
		}
	}

	if rows, err = Table(ctx, db, `SELECT v.*, (SELECT group_concat(c.value, ';') FROM _picklist_dependency d JOIN _picklist_value c ON c.id = d.controlling_value_id
		WHERE d.value_id = v.id) AS shown FROM _picklist_value v ORDER BY v.field_id, v.position, v.id`); err != nil {
		return err
	}
	for _, r := range rows {
		f := c.FieldByID[Num(r["field_id"])]
		v := Value{Value: Str(r["value"]), Label: Str(r["label"]), Color: Str(r["color"]), Meaning: Str(r["meaning"]),
			Default: Num(r["is_default"]) == 1, Active: Num(r["is_active"]) == 1, id: Num(r["id"])}
		if shown := Str(r["shown"]); shown != "" {
			v.When = strings.Split(shown, ";")
		}
		f.Values = append(f.Values, v)
	}
	for _, f := range c.FieldByID {
		if f.valuesOf != 0 {
			f.Values = c.FieldByID[f.valuesOf].Values
		}
	}

	if rows, err = Table(ctx, db, `SELECT s.object_id, s.label, f.field_id FROM _section s LEFT JOIN _section_field f ON f.section_id = s.id
		ORDER BY s.object_id, s.position, s.id, f.position`); err != nil {
		return err
	}
	for _, r := range rows {
		o := c.ByID[Num(r["object_id"])]
		if n := len(o.Sections); n == 0 || o.Sections[n-1].Label != Str(r["label"]) {
			o.Sections = append(o.Sections, &Section{Label: Str(r["label"]), Fields: []string{}})
		}
		if f := c.FieldByID[Num(r["field_id"])]; f != nil && o.byName[f.Name] == f {
			s := o.Sections[len(o.Sections)-1]
			s.Fields = append(s.Fields, f.Name)
		}
	}

	if rows, err = Table(ctx, db, `SELECT * FROM _list_view ORDER BY object_id, position, id`); err != nil {
		return err
	}
	for _, r := range rows {
		o := c.ByID[Num(r["object_id"])]
		v := &View{ID: Num(r["id"]), Name: Str(r["name"]), Scope: Str(r["scope"]), Layout: Str(r["layout"]), Standard: Num(r["is_standard"]) == 1,
			user: Num(r["user_id"]), Mine: r["user_id"] != nil, Filters: []Filter{}, Columns: []string{}, Sort: []string{}}
		var filters []struct {
			Field json.RawMessage `json:"field"`
			Op    string          `json:"op"`
			Value any             `json:"value"`
		}
		var columns []json.RawMessage
		var sorts []struct {
			Field json.RawMessage `json:"field"`
			Desc  bool            `json:"desc"`
		}
		if err := cmp.Or(json.Unmarshal([]byte(Str(r["filters"])), &filters), json.Unmarshal([]byte(Str(r["columns"])), &columns),
			json.Unmarshal([]byte(Str(r["sort"])), &sorts)); err != nil {
			return fmt.Errorf("list view %d: %w", v.ID, err)
		}
		// A field the view names that is gone is left out of it.
		for _, f := range filters {
			if p := c.pathOf(f.Field); p != "" {
				v.Filters = append(v.Filters, Filter{p, f.Op, f.Value})
			}
		}
		for _, col := range columns {
			if p := c.pathOf(col); p != "" {
				v.Columns = append(v.Columns, p)
			}
		}
		for _, s := range sorts {
			if p := c.pathOf(s.Field); p != "" {
				v.Sort = append(v.Sort, map[bool]string{true: "-"}[s.Desc]+p)
			}
		}
		if f := c.FieldByID[Num(r["board_field_id"])]; f != nil {
			v.Board = f.Name
		}
		o.Views = append(o.Views, v)
	}

	if rows, err = Table(ctx, db, `SELECT p.id, p.object_id, p.name, p.is_default, p.is_active, s.id AS stage_id, s.name AS stage, s.category, s.probability,
		s.forecast_category, s.guidance, s.color, s.is_active AS stage_active, s.stall_days
		FROM pipeline p LEFT JOIN stage s ON s.pipeline_id = p.id ORDER BY p.object_id, p.position, p.id, s.position, s.id`); err != nil {
		return err
	}
	for _, r := range rows {
		if n := len(c.Pipelines); n == 0 || c.Pipelines[n-1].ID != Num(r["id"]) {
			c.Pipelines = append(c.Pipelines, &Pipeline{ID: Num(r["id"]), Object: c.ByID[Num(r["object_id"])].Name, Name: Str(r["name"]),
				Default: Num(r["is_default"]) == 1, Active: Num(r["is_active"]) == 1, Stages: []*Stage{}})
		}
		if r["stage_id"] == nil {
			continue
		}
		p := c.Pipelines[len(c.Pipelines)-1]
		s := &Stage{ID: Num(r["stage_id"]), Name: Str(r["stage"]), Category: Str(r["category"]), Forecast: Str(r["forecast_category"]),
			Guidance: Str(r["guidance"]), Color: Str(r["color"]), Active: Num(r["stage_active"]) == 1, StallDays: Num(r["stall_days"]), Pipeline: p}
		if prob, ok := r["probability"].(int64); ok {
			s.Probability = &prob
		}
		p.Stages, c.StageByID[s.ID] = append(p.Stages, s), s
	}

	if err := c.loadNeeds(ctx, db); err != nil {
		return err
	}
	if rows, err = Table(ctx, db, `SELECT app, object_id FROM _tab ORDER BY app, position`); err != nil {
		return err
	}
	place := map[*Object]int{}
	for i, r := range rows {
		o := c.ByID[Num(r["object_id"])]
		if o.RemovedAt == "" {
			c.Tabs = append(c.Tabs, Tab{Str(r["app"]), o.Name})
		}
		if _, ok := place[o]; !ok {
			place[o] = i + 1
		}
	}

	// Related lists, roll-ups, the checkbox beside a roll-up that may be typed over, and
	// every formula made ready.
	formulas := formulas{c: c}
	for _, o := range c.Objects {
		if !o.Stored() || o.RemovedAt != "" {
			continue
		}
		for _, f := range o.Fields {
			if f.Type == "lookup" && f.Target.Kind != "kit" && !f.ReadOnly {
				for _, target := range c.family(f.Target) {
					target.Related = append(target.Related, Related{o.Name, f.Name})
				}
			}
			own := f.Object == o || f.Object == o.base
			if f.Rollup != nil && own {
				child := c.ByName[f.Rollup.Object]
				child.rollups = append(child.rollups, f)
				f.manual = o.byName["has_manual_"+f.Name]
				if f.Rollup.Filter != "" {
					if f.filter, err = Parse(f.Rollup.Filter, formulas, Place{Object: child.Name, Gives: Checkbox}); err != nil {
						f.Broken = err.Error()
					}
				}
			}
			if f.Type == "formula" && f.parsed == nil && f.Broken == "" {
				if f.parsed, err = Parse(f.Formula, formulas, Place{Object: o.Name, Gives: gives[f.FormulaType], User: true}); err != nil {
					f.Broken = err.Error()
				}
			}
		}
	}
	for _, o := range c.Objects {
		o.over = o.byName[e.traits[o.Name].Over]
		slices.SortStableFunc(o.Related, func(a, b Related) int {
			return cmp.Compare(cmp.Or(place[c.ByName[a.Object]], 1000), cmp.Or(place[c.ByName[b.Object]], 1000))
		})
	}

	if rows, err = Table(ctx, db, `SELECT * FROM _validation_rule ORDER BY id`); err != nil {
		return err
	}
	for _, r := range rows {
		o := c.ByID[Num(r["object_id"])]
		ru := &Rule{ID: Num(r["id"]), Name: Str(r["name"]), Criteria: Str(r["criteria"]), Message: Str(r["message"]), Active: Num(r["is_active"]) == 1}
		if ru.criteria, err = Parse(ru.Criteria, formulas, Place{Object: o.Name, Gives: Checkbox, Before: true, User: true}); err != nil {
			ru.Broken = err.Error()
		}
		if f := c.FieldByID[Num(r["field_id"])]; f != nil {
			ru.Field = f.Name
		}
		o.Rules = append(o.Rules, ru)
	}

	if err := c.loadAccess(ctx, db); err != nil {
		return err
	}
	tables := map[string]bool{"record": true}
	for _, o := range c.Objects {
		tables[o.Table] = o.Stored() || tables[o.Table]
	}
	err = Each(ctx, db, `SELECT m.name, f."from", f."table" FROM sqlite_schema m JOIN pragma_foreign_key_list(m.name) f WHERE m.type = 'table'`, nil, func(rows *sql.Rows) error {
		var p pointer
		if err := rows.Scan(&p.table, &p.column, &p.parent); err != nil {
			return err
		}
		if tables[p.parent] && p.column != "id" && p.column != "deleted_with_id" {
			c.pointers = append(c.pointers, p)
		}
		return nil
	})
	if err != nil {
		return err
	}
	c.Ordered = map[string]bool{}
	err = Each(ctx, db, `SELECT m.tbl_name || '.' || i.name FROM sqlite_schema m JOIN pragma_index_info(m.name) i
		WHERE m.type = 'index' AND i.seqno = 0 AND i.name IS NOT NULL AND m.sql NOT LIKE '% WHERE %'`, nil, func(rows *sql.Rows) error {
		var column string
		err := rows.Scan(&column)
		c.Ordered[column] = true
		return err
	})
	e.catalog.Store(c)
	return err
}

// pathOf turns a field's id, or the ids along a path to a field of a record this one looks
// up to, as a list view keeps them, into names: "amount", "account_id.industry".
func (c *Catalog) pathOf(raw json.RawMessage) string {
	var ids []int64
	var one int64
	if json.Unmarshal(raw, &one) == nil {
		ids = []int64{one}
	} else if json.Unmarshal(raw, &ids) != nil {
		return ""
	}
	names := make([]string, len(ids))
	for i, id := range ids {
		f := c.FieldByID[id]
		if f == nil || f.RemovedAt != "" {
			return ""
		}
		names[i] = f.Name
	}
	return strings.Join(names, ".")
}

// idsOf is the other way: what a list view keeps for a path.
func (c *Catalog) idsOf(o *Object, path string) (any, error) {
	var ids []int64
	for _, name := range strings.Split(path, ".") {
		f := o.byName[name]
		if f == nil {
			return nil, Refuse(400, "%s have no field called %s.", o.Plural, name)
		}
		ids = append(ids, f.ID)
		if f.Target != nil {
			o = f.Target
		}
	}
	if len(ids) == 1 {
		return ids[0], nil
	}
	return ids, nil
}

// For is the catalog as one viewer may see it: without the objects they cannot read, the
// fields hidden from them and other people's list views.
func (e *Engine) For(v *Viewer) *Catalog {
	c := e.Catalog()
	out := &Catalog{Pipelines: c.Pipelines, Company: c.Company}
	seen := map[string]bool{}
	for _, o := range c.Objects {
		if o.RemovedAt != "" || o.Kind == "base" || o.Kind == "talk" || !e.readable(c, v, o) {
			continue
		}
		mine := *o
		mine.Fields, mine.Views, mine.Related = []*Field{}, nil, nil
		if v == nil || !v.Admin {
			mine.Rules = nil
		}
		for _, f := range o.Fields {
			if e.Access.Field(v, f) != "hidden" {
				mine.Fields = append(mine.Fields, f)
			}
		}
		// A view that filters, sorts or groups by a field hidden from them is not theirs: its
		// answer would give the field away. A hidden column is left out of it.
		sees := func(path string) bool {
			_, _, err := e.Select(c, v, o, false).path(strings.TrimPrefix(path, "-"))
			return err == nil
		}
		for _, view := range o.Views {
			if view.user != 0 && (v == nil || view.user != v.ID) || slices.ContainsFunc(view.Filters, func(f Filter) bool { return !sees(f.Field) }) ||
				slices.ContainsFunc(view.Sort, func(p string) bool { return !sees(p) }) || view.Board != "" && !sees(view.Board) {
				continue
			}
			shown := *view
			shown.Columns = slices.DeleteFunc(slices.Clone(view.Columns), func(p string) bool { return !sees(p) })
			mine.Views = append(mine.Views, &shown)
		}
		for _, r := range o.Related {
			if e.readable(c, v, c.ByName[r.Object]) {
				mine.Related = append(mine.Related, r)
			}
		}
		out.Objects, seen[o.Name] = append(out.Objects, &mine), true
	}
	for _, t := range c.Tabs {
		if seen[t.Object] {
			out.Tabs = append(out.Tabs, t)
		}
	}
	return out
}

// readable says the viewer may read some record of the object.
func (e *Engine) readable(c *Catalog, v *Viewer, o *Object) bool {
	for o.Kind == "detail" && o.parent != nil {
		o = o.parent.Target
	}
	return o.Kind != "record" || !e.Access.Reach(v, o, false).None()
}

// SentenceCase writes a label as the screens do: "Close Date" is "Close date", an acronym stays.
func SentenceCase(label string) string {
	words := strings.Fields(label)
	for i, w := range words {
		if i > 0 && len(w) > 1 && w[0] >= 'A' && w[0] <= 'Z' && strings.ToLower(w[1:]) == w[1:] {
			words[i] = strings.ToLower(w)
		}
	}
	return strings.Join(words, " ")
}
