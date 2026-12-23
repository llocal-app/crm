// Package define is the words an app says its records in: its objects with their fields, lists and
// pipelines, and what each role may do. The engine makes the tables of them.
package define

type App struct {
	Roles   []Role
	Tabs    []Tabs
	Stages  map[string]Kind
	Objects []Object
}

type Role struct {
	Name, May string
}

type Tabs struct {
	Group, Objects string
}

type Kind struct {
	Over, Ended, Lost, Aside bool
}

var (
	Open = Kind{}
	Done = Kind{Over: true, Ended: true}
	Lost = Kind{Over: true, Ended: true, Lost: true, Aside: true}
)

type Object struct {
	Name, Label, Plural, Icon string
	Access, Under, Of         string
	Fields                    []Field
	Columns                   string
	Views                     []View
	Pipelines                 []Pipeline
	May                       map[string]string

	History, Words, AnyTeam   bool
	Title, Spans, Near, Aside string
	// Counts are the fields it is counted by and those a count always asks, first what splits it most: one index of them answers a count by itself.
	Counts string
	// Always are the fields no record is ever without: which are not of some stage are then those of the others, found by the field's index.
	Always string
}

type View struct {
	Name, Scope, Columns, Sort, Board string
	Layout, Group                     string
	Filters                           []Filter
}

type Filter struct {
	Field, Op string
	Value     any
}

func Where(field, op string, value any) Filter { return Filter{field, op, value} }

type Pipeline struct {
	Name  string
	Steps []Step
}

type Step struct {
	Name, Category, Color, Guidance string
	Needs                           string
	Probability, StallDays          int64
}
