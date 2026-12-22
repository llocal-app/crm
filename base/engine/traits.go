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
	Aside        []string
	Words        bool
}

func (e *Engine) Trait(object string, t Trait) { e.traits[object] = t }

func (e *Engine) Unit(field, unit string) { e.units[field] = unit }

func (e *Engine) Signal(name string, own bool) { e.signals[name] = own }
