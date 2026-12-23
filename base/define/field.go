package define

import "slices"

type Field struct {
	Name, Label, Type string
	Is                Traits
	Values            []Value
}

type Traits struct {
	Section, Help, Alias, Default, Format string
	Kind                                  string `json:",omitempty"`
	Lookup, OnDelete                      string
	Formula, Gives                        string
	Rollup                                *Rollup
	Controlling                           string
	Length                                int64
	Scale                                 *int64

	Name, Required, Unique, Indexed, Tracked, Searchable, ReadOnly, Unplaced bool
}

type Value struct {
	Value, Label, Color, Meaning string
	Parent                       string
	Default                      bool
	When                         []string
}

type Rollup struct {
	Fn, Object, Lookup, Field, Filter string
}

func Section(label string) Field { return Field{Type: "section", Label: label} }

func Text(name, label string) Field     { return Field{Name: name, Label: label, Type: "text"} }
func LongText(name, label string) Field { return Field{Name: name, Label: label, Type: "long_text"} }
func RichText(name, label string) Field { return Field{Name: name, Label: label, Type: "rich_text"} }
func Number(name, label string) Field   { return Field{Name: name, Label: label, Type: "number"} }
func Money(name, label string) Field    { return Field{Name: name, Label: label, Type: "currency"} }
func Percent(name, label string) Field  { return Field{Name: name, Label: label, Type: "percent"} }
func Date(name, label string) Field     { return Field{Name: name, Label: label, Type: "date"} }
func Time(name, label string) Field     { return Field{Name: name, Label: label, Type: "datetime"} }
func Checkbox(name, label string) Field { return Field{Name: name, Label: label, Type: "checkbox"} }
func Email(name, label string) Field    { return Field{Name: name, Label: label, Type: "email"} }
func Phone(name, label string) Field    { return Field{Name: name, Label: label, Type: "phone"} }
func URL(name, label string) Field      { return Field{Name: name, Label: label, Type: "url"} }
func Stage(name, label string) Field    { return Field{Name: name, Label: label, Type: "stage"} }

func Pick(name, label string, values ...string) Field {
	f := Field{Name: name, Label: label, Type: "picklist"}
	for _, v := range values {
		f.Values = append(f.Values, Value{Value: v, Label: v})
	}
	return f
}

func Picks(name, label string, values ...string) Field {
	f := Pick(name, label, values...)
	f.Type = "multi_picklist"
	return f
}

func Lookup(name, label, object string) Field {
	return Field{Name: name, Label: label, Type: "lookup", Is: Traits{Lookup: object, OnDelete: "clear"}}
}

func Lookups(name, label, object string) Field {
	return Field{Name: name, Label: label, Type: "multi_lookup", Is: Traits{Lookup: object}}
}

func Person(name, label string) Field   { return Lookup(name, label, "user") }
func People(name, label string) Field   { return Lookups(name, label, "user") }
func Group(name, label string) Field    { return Lookup(name, label, "team") }
func Groups(name, label string) Field   { return Lookups(name, label, "team") }
func Duration(name, label string) Field { return Field{Name: name, Label: label, Type: "duration"} }
func Decimal(name, label string) Field  { return Field{Name: name, Label: label, Type: "decimal"} }

// A rating is a whole number from 1 to 5, a slider one from 0 to 100.
func Rating(name, label string) Field { return scaled(name, label, "rating") }
func Slider(name, label string) Field { return scaled(name, label, "slider") }

func scaled(name, label, kind string) Field {
	return Field{Name: name, Label: label, Type: "number", Is: Traits{Kind: kind}}
}

func Rank(name, label string) Field {
	return Field{Name: name, Label: label, Type: "rank", Is: Traits{ReadOnly: true, Unplaced: true}}
}

func Numbered(name, label, format string) Field {
	return Field{Name: name, Label: label, Type: "auto_number", Is: Traits{Format: format, Unique: true, ReadOnly: true}}
}

func Formula(name, label, gives, formula string) Field {
	return Field{Name: name, Label: label, Type: "formula", Is: Traits{Formula: formula, Gives: gives, ReadOnly: true}}
}

// Bound counts the records of a linked app bound to a record, for each reader those they may read there. The engine's Bond names it.
func Bound(name, label string) Field { return Formula(name, label, "number", "0").Unplaced() }

// Stands is how what is bound to a record stands in a linked app, for each reader, in these words for what is still open, done,
// done and out, and over without being done. The engine's Bond names it.
func Stands(name, label, open, done, out, dropped string) Field {
	f := Pick(name, label).ReadOnly().Unplaced()
	f.Values = []Value{{Value: "open", Label: open}, {Value: "done", Label: done}, {Value: "out", Label: out}, {Value: "dropped", Label: dropped}}
	return f
}

func Count(name, label, object, lookup string) Field {
	return rollup(name, label, "count", object, lookup, "")
}
func Sum(name, label, object, lookup, field string) Field {
	return rollup(name, label, "sum", object, lookup, field)
}
func Min(name, label, object, lookup, field string) Field {
	return rollup(name, label, "min", object, lookup, field)
}
func Max(name, label, object, lookup, field string) Field {
	return rollup(name, label, "max", object, lookup, field)
}

func rollup(name, label, fn, object, lookup, field string) Field {
	return Field{Name: name, Label: label, Type: "rollup", Is: Traits{Rollup: &Rollup{Fn: fn, Object: object, Lookup: lookup, Field: field}, ReadOnly: true}}
}

func (f Field) Named() Field            { f.Is.Name = true; return f }
func (f Field) Required() Field         { f.Is.Required = true; return f }
func (f Field) Unique() Field           { f.Is.Unique = true; return f }
func (f Field) Indexed() Field          { f.Is.Indexed = true; return f }
func (f Field) Tracked() Field          { f.Is.Tracked = true; return f }
func (f Field) Searched() Field         { f.Is.Searchable = true; return f }
func (f Field) ReadOnly() Field         { f.Is.ReadOnly = true; return f }
func (f Field) Unplaced() Field         { f.Is.Unplaced = true; return f }
func (f Field) Help(words string) Field { f.Is.Help = words; return f }
func (f Field) Alias(name string) Field { f.Is.Alias = name; return f }
func (f Field) Most(length int64) Field { f.Is.Length = length; return f }
func (f Field) Places(n int64) Field    { f.Is.Scale = &n; return f }
func (f Field) Cascades() Field         { f.Is.OnDelete = "cascade"; return f }
func (f Field) Holds() Field            { f.Is.OnDelete = "restrict"; return f }
func (f Field) Only(filter string) Field {
	only := *f.Is.Rollup
	only.Filter = filter
	f.Is.Rollup = &only
	return f
}

func (f Field) Under(first string, seconds ...string) Field {
	f = f.value(first, func(*Value) {})
	for _, v := range seconds {
		f.Values = append(f.Values, Value{Value: first + "/" + v, Label: v, Parent: first})
	}
	return f
}

func (f Field) Default(value string) Field {
	if len(f.Values) > 0 {
		return f.value(value, func(v *Value) { v.Default = true })
	}
	f.Is.Default = value
	return f
}

func (f Field) Color(value, color string) Field {
	return f.value(value, func(v *Value) { v.Color = color })
}

func (f Field) Say(value, label string) Field {
	return f.value(value, func(v *Value) { v.Label = label })
}

func (f Field) Means(value, meaning string) Field {
	return f.value(value, func(v *Value) { v.Meaning = meaning })
}

func (f Field) When(controlling, value string, offered ...string) Field {
	f.Is.Controlling = controlling
	for _, o := range offered {
		f = f.value(o, func(v *Value) { v.When = append(slices.Clone(v.When), value) })
	}
	return f
}

func (f Field) value(value string, change func(*Value)) Field {
	f.Values = slices.Clone(f.Values)
	at := slices.IndexFunc(f.Values, func(v Value) bool { return v.Value == value })
	if at < 0 {
		panic(f.Name + " has no value " + value)
	}
	change(&f.Values[at])
	return f
}
