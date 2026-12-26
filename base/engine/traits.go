package engine

import "context"

type Trait struct {
	Over, Became string
	Title        string
	Private      string
	AnyTeam      bool
	Pick         string
	Dress        func(context.Context, *Page, Query) error
	History      bool
	Spans        []string
	Near         []string
	Counts       []string
	Always       []string
	Aside        []string
	Words        bool
	// Sign stands before its name where words mention one, as # does a channel's, and those are found by its name.
	Sign string
	// Absent says in SQL when a record has no such field; at is the column a path from it leads to.
	Absent func(f *Field, at func(path string) string) string
	// Whole has a formula of the company's own come to nothing where a number it works with is blank, in place of taking that for zero.
	Whole bool
}

func (e *Engine) Trait(object string, t Trait) { e.traits[object] = t }

func (e *Engine) Unit(field, unit string) { e.units[field] = unit }

func (e *Engine) Signal(name string, own bool) { e.signals[name] = own }
