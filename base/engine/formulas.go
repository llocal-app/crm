package engine

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"slices"
	"strings"
	"sync"
	"time"

	"modernc.org/sqlite"

	"github.com/llocal-app/crm/base/formula"
)

// This file is the engine's whole dealing with the formula language (base/formula/FORMULAS.md): what it
// tells it of the catalog, and how it hands it a record's values.

type (
	Formula = formula.Formula
	Place   = formula.Place
	Ref     = formula.Ref
)

const Checkbox = formula.Checkbox

var Parse = formula.Parse

var gives = map[string]formula.Type{"text": formula.Text, "number": formula.Number, "currency": formula.Number, "percent": formula.Number,
	"date": formula.Date, "datetime": formula.DateTime, "checkbox": formula.Checkbox}

var register sync.Once

// Register gives SQLite the functions a formula's SQL reading calls. It is called before
// the database is opened: a connection has the functions registered when it was made.
func Register() {
	register.Do(func() {
		for _, f := range formula.SQLFuncs() {
			sqlite.MustRegisterDeterministicScalarFunction(f.Name, int32(f.Args), func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
				values := make([]any, len(args))
				for i, a := range args {
					values[i] = a
				}
				return f.Call(values)
			})
		}
	})
}

// formulas is the catalog as the formula language asks for it. with is a field being
// saved, put in the catalog's place on its object, so a formula that reads itself is caught.
type formulas struct {
	c    *Catalog
	on   *Object
	with *Field
}

func (a formulas) Label(object string) string { return a.c.ByName[object].Label }
func (a formulas) CurrencyDigits() int        { return a.c.Company.Digits }

func (a formulas) Fields(object string) []formula.Field {
	o := a.c.ByName[object]
	if o == nil {
		return nil
	}
	fields := []formula.Field{{Name: "id", Type: formula.ID}}
	all := o.Fields
	if a.with != nil && (o == a.on || o.base == a.on) {
		all = append(slices.DeleteFunc(slices.Clone(all), func(f *Field) bool { return f.Name == a.with.Name }), a.with)
	}
	for _, f := range all {
		ff := formula.Field{Name: f.Name, Alias: f.Alias, Label: f.Label, Custom: f.Custom, Formula: f.Formula}
		switch as := f.As(); as {
		case "number":
			ff.Type = formula.Number
		case "currency":
			ff.Type, ff.Kind = formula.Number, formula.Currency
		case "percent":
			ff.Type, ff.Kind = formula.Number, formula.Percent
		case "date":
			ff.Type = formula.Date
		case "datetime":
			ff.Type = formula.DateTime
		case "checkbox":
			ff.Type = formula.Checkbox
		case "lookup":
			ff.Type, ff.Target = formula.ID, f.Target.Name
		case "stage":
			ff.Type, ff.Kind, ff.Target = formula.Text, formula.Stage, "stage"
		case "picklist":
			ff.Type, ff.Kind = formula.Text, formula.Picklist
		case "multi_picklist":
			ff.Type, ff.Kind = formula.Text, formula.MultiPicklist
		default:
			ff.Type = formula.Text
		}
		if f.Type == "formula" {
			// A formula field's own result: a currency one gives main units, a percent one a fraction.
			ff.Kind = formula.Plain
		}
		fields = append(fields, ff)
	}
	return fields
}

// as is the type a field's values read as: its own, a formula's result, or what a roll-up
// counts or sums.
func (f *Field) As() string {
	switch {
	case f.Type == "formula":
		return f.FormulaType
	case f.Rollup != nil && (f.Rollup.Fn == "count" || f.Rollup.field == nil):
		return "number"
	case f.Rollup != nil:
		return f.Rollup.field.As()
	}
	return f.Type
}

// Formula reads a formula written for a place.
func (c *Catalog) Formula(source string, at Place) (*Formula, error) {
	return Parse(source, formulas{c: c}, at)
}

// named are the parameters every statement that holds a formula is given.
func (e *Engine) Params(c *Catalog, v *Viewer) []any {
	now := e.Now()
	args := []any{sql.Named("today", now.In(c.zone).Format(time.DateOnly)), sql.Named("now", now.UTC().Format(Stamp)), sql.Named("zone", c.Company.Zone)}
	if v == nil || v.ID == 0 {
		return append(args, sql.Named("user_id", nil), sql.Named("user_name", nil), sql.Named("user_email", nil), sql.Named("user_roles", nil))
	}
	return append(args, sql.Named("user_id", v.ID), sql.Named("user_name", v.Name), sql.Named("user_email", v.Email), sql.Named("user_roles", strings.Join(v.Roles, ";")))
}

// on is a record as a formula works on it: values are its stored ones by field name, and a
// field of a record it looks up to is one read through the builder.
func (e *Engine) OnRow(ctx context.Context, q Queryer, c *Catalog, v *Viewer, o *Object, values, before map[string]any) formula.Record {
	read := func(values map[string]any) func(Ref) (any, error) {
		return func(ref Ref) (any, error) {
			if len(ref.Path) == 0 {
				if ref.Field == "id" {
					return values["id"], nil
				}
				return values[ref.Field], nil
			}
			id, ok := values[ref.Path[0]].(int64)
			if !ok {
				return nil, nil
			}
			return e.ValueAt(ctx, q, c, nil, o.byName[ref.Path[0]].Target, id, strings.Join(append(ref.Path[1:], ref.Field), "."))
		}
	}
	on := formula.Record{Value: read(values), Before: read(before), New: before == nil, Now: e.Now(), Zone: c.zone}
	if v != nil && v.ID != 0 {
		on.User = &formula.User{ID: v.ID, Name: v.Name, Email: v.Email, Roles: v.Roles}
	}
	return on
}

// seen is a record as a merge field a person writes reads it: as they read it, so a field
// hidden from them, and all of a record they may not read, is blank. Unlike a formula field's,
// what it says is theirs alone.
func (e *Engine) OnRecord(ctx context.Context, c *Catalog, v *Viewer, o *Object, id int64) formula.Record {
	on := e.OnRow(ctx, e.db, c, v, o, nil, nil)
	on.Value = func(ref Ref) (any, error) {
		return e.ValueAt(ctx, e.db, c, v, o, id, strings.Join(append(slices.Clone(ref.Path), ref.Field), "."))
	}
	return on
}
