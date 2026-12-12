// Package formula is the CRM's formula language, as docs/FORMULAS.md specifies it.
package formula

import (
	"slices"
	"strings"
	"time"
)

type Type int

const (
	Number Type = iota + 1
	Text
	Date
	DateTime
	Checkbox
	ID
)

// Kind is how a field's stored value is read.
type Kind int

const (
	Plain         Kind = iota // as it is stored
	Currency                  // an integer of the currency's smallest unit
	Percent                   // 12.5 for 12.5%
	Picklist                  // one value
	MultiPicklist             // values joined with ;
	Stage                     // the id of a stage: reads as that stage's name
)

// Field is one field a formula can name.
type Field struct {
	Name    string // close_date, renewal_date__c
	Alias   string // StageName; "" where there is none
	Label   string // what people see it called: Budget left. "" where it has none
	Custom  bool   // its underscores count
	Type    Type   // what it reads as. A lookup is ID; a Stage is Text
	Kind    Kind
	Target  string // the object a lookup or a Stage points at: "account", "stage". "" otherwise
	Formula string // a formula field's formula. "" for a stored field
}

// Catalog is what the engine knows. Objects are named as _object.name has them; "user",
// "team" and "stage" are objects too.
type Catalog interface {
	// Fields are the fields a formula on the object can name: its own, those of the table it
	// shares that apply to it, the registry's, and id. Nil when there is no such object.
	Fields(object string) []Field
	// Label is the object's name in a sentence: "Opportunity".
	Label(object string) string
	// CurrencyDigits is how many decimal places the company's currency has.
	CurrencyDigits() int
}

// Place is where a formula is used.
type Place struct {
	Object string // the object whose fields it names
	Gives  Type   // what it must give; 0 when any type will do
	Before bool   // ISNEW, ISCHANGED and PRIORVALUE may be used
	User   bool   // $User may be used
}

// Formula is a parsed and checked formula. Its fields are the package's own.
type Formula struct {
	root   *node
	gives  Type
	reads  []Ref
	names  []Name
	before string // the first of ISNEW, ISCHANGED and PRIORVALUE it uses
}

// Error is a refusal.
type Error struct {
	Pos  int    // the character it is about, counted from 1; 0 when it is about the whole formula
	Text string // the sentence
	keep bool   // said as it is by a formula that reads this one's field
}

func (e *Error) Error() string { return e.Text }

// Ref is one stored value: a field of the record, or of a record one or two lookups away.
type Ref struct {
	Path   []string // the lookup fields followed, by name: nil, {"account_id"}, {"opportunity_id", "account_id"}
	Object string   // the object the field is on: "account"
	Field  string   // its name: "industry"
}

func (r Ref) String() string { return strings.Join(append(slices.Clone(r.Path), r.Field), ".") }

// Name is one name as it is written in the source.
type Name struct {
	Ref          // the field it stands for; a formula field is named as itself
	Pos, End int // source[Pos:End], in bytes
}

// Gives is the type the formula comes to.
func (f *Formula) Gives() Type { return f.gives }

// Reads lists every stored value the formula needs, each once: what Value (and, for
// PRIORVALUE, Before) will be asked for. Formula fields it names have been replaced by what
// they read.
func (f *Formula) Reads() []Ref { return slices.Clone(f.reads) }

// Names lists every field name written in the source, in order. Each part of a dotted name
// is one entry.
func (f *Formula) Names() []Name { return slices.Clone(f.names) }

// Record is what a formula is worked out on.
type Record struct {
	Value  func(Ref) (any, error) // the stored value: int64, float64, string, or nil for none
	Before func(Ref) (any, error) // the same, as it was before this save. Asked only where Place.Before
	New    bool                   // the record is being made
	Now    time.Time
	Zone   *time.Location // the company's time zone
	User   *User          // who is signed in; nil for nobody
}

type User struct {
	ID    int64
	Name  string
	Email string
	Roles []string
}

// Eval works the formula out. The result is float64 (Number), string (Text; a Date as
// 2026-12-05; a Date/Time as 2026-12-05T15:04:05Z), bool (Checkbox), int64 (ID), or nil for
// blank. The only errors are Value's and Before's own, and a stored value of the wrong kind.
func (f *Formula) Eval(on Record) (any, error) {
	v, err := f.root.eval(&on)
	if err != nil {
		return nil, err
	}
	switch {
	case f.gives == Checkbox:
		return v.b, nil
	case v.null:
		return nil, nil
	}
	switch f.gives {
	case Number:
		return v.n, nil
	case Date:
		return formatDate(v.i), nil
	case DateTime:
		return formatDateTime(v.i), nil
	case ID:
		return v.i, nil
	}
	if v.s == "" {
		return nil, nil
	}
	return v.s, nil
}
