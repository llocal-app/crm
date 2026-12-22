package engine

import (
	"context"
	"maps"
	"slices"
)

// registry is what the engine's parts and the app's add to it before it starts, each through the
// function in its own part's file.
type registry struct {
	starts   []func(context.Context) error
	hooks    map[string]*hooks
	jobs     map[string]func(context.Context, *Job) error
	jobWords map[string]string
	notices  notices
	// stepKinds and flowTriggers are what a flow's step may do, and what of the app's starts one.
	stepKinds    stepKinds
	flowTriggers map[string]Trigger
	triggerNames []string
	vendors      []*Vendor
	words        Words
	demo         Demo
	traits       map[string]Trait
	alikes       map[string]Alike
	landings     map[string]Landing
	beginning    []func(context.Context, *Viewer, int64) error
	talk         Talk
	comings      []Coming
	undone       []func(*work, int64) error
	signals      map[string]bool
	setupParts   []string
	connectAgain []string
	// units are what a field's number counts, by its object and name.
	units map[string]string
	// tallies are the numbers kept up in every write.
	tallies []tally
	// earned are the conditions a tally may count once, by name.
	earned map[string]string
}

func newRegistry() registry {
	return registry{
		hooks: map[string]*hooks{}, jobs: map[string]func(context.Context, *Job) error{}, jobWords: maps.Clone(jobWords),
		notices:   notices{words: maps.Clone(noticeWords), untold: map[string]bool{}},
		stepKinds: stepKinds{of: map[string]*StepKind{}}, flowTriggers: map[string]Trigger{}, words: importWords(),
		talk: notes(), traits: map[string]Trait{}, alikes: map[string]Alike{}, landings: map[string]Landing{},
		signals:    map[string]bool{"notification": true, "connection": false, "same": false},
		setupParts: slices.Clone(setupParts), units: map[string]string{}, earned: map[string]string{},
	}
}
