package engine

import (
	"context"
	"maps"
	"slices"

	"github.com/llocal-app/crm/base/define"
)

type registry struct {
	starts       []func(context.Context) error
	hooks        map[string]*hooks
	jobs         map[string]func(context.Context, *Job) error
	jobWords     map[string]string
	notices      notices
	stepKinds    stepKinds
	flowTriggers map[string]Trigger
	triggerNames []string
	vendors      []*Vendor
	words        Words
	demo         Demo
	traits       map[string]Trait
	alikes       map[string]Alike
	telling      []string
	ownDomain    func(context.Context, Queryer, string) bool
	landings     map[string]Landing
	beginning    []func(context.Context, *Viewer, int64) error
	talk         Talk
	comings      []Coming
	undone       []func(*Work, int64) error
	signals      map[string]bool
	setupParts   []string
	connectAgain []string
	units        map[string]string
	tallies      []tally
	earned       map[string]string
	hoursUse     HoursUse
	systems      []*System
	boxJoined    []func(*Work, *Box) error
	roads        map[string][]Road
	takeAnswer   func(*Work, Reply) (int64, error)
	sending      []func(context.Context, *Outgoing) (string, error)
	roles        []define.Role
	tabs         []define.Tabs
	objects      []define.Object
	stageKinds   map[string]define.Kind
	company      CompanyPart
	things       map[string]Thing
	sharedWith   []Audience
	reports      map[string]ReportKind
	reportNames  []string
	gadgets      map[string]Gadget
	gadgetNames  []string
}

func newRegistry() registry {
	return registry{
		hooks: map[string]*hooks{}, jobs: map[string]func(context.Context, *Job) error{}, jobWords: maps.Clone(jobWords),
		notices:   notices{words: maps.Clone(noticeWords), untold: map[string]bool{}, wording: map[string]func(*Work, *Letter) error{}},
		stepKinds: stepKinds{of: map[string]*StepKind{}}, flowTriggers: map[string]Trigger{}, words: importWords(),
		talk: notes(), traits: map[string]Trait{}, alikes: map[string]Alike{}, ownDomain: func(context.Context, Queryer, string) bool { return false }, landings: map[string]Landing{},
		signals:    map[string]bool{"notification": true, "connection": false, "same": false},
		setupParts: slices.Clone(setupParts), roads: map[string][]Road{"notice": {ByNoticeBox, BySharedBox}, "report": {ByNoticeBox, BySharedBox}}, units: map[string]string{}, earned: map[string]string{},
		stageKinds: map[string]define.Kind{"open": define.Open}, things: map[string]Thing{}, reports: map[string]ReportKind{}, gadgets: map[string]Gadget{},
	}
}
