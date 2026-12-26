package engine

import (
	"context"
	"database/sql"
	"maps"
	"net/url"
	"slices"
	"sync/atomic"

	"github.com/llocal-app/crm/base/define"
)

type registry struct {
	starts   []func(context.Context) error
	loading  []func(context.Context, Queryer, *Catalog) error
	renaming []func(context.Context, Queryer, *Field, string) error
	hooks    map[string]*hooks
	jobs     map[string]func(context.Context, *Job) error
	jobWords map[string]string
	standing []string
	falls    map[string]string
	notices  notices
	flowRegistry
	vendors      []*Vendor
	words        Words
	demo         Demo
	traits       map[string]Trait
	alikes       map[string]Alike
	telling      []string
	ownDomain    func(context.Context, Queryer, string) bool
	landings     map[string]Landing
	sheet        *Sheet
	unowned      bool
	keepsPlaces  bool
	triesItself  bool
	undoneWhole  bool
	undoing      atomic.Pointer[resting]
	remarks      []func(*ImportRun, func(string) int64) []string
	checks       func(context.Context, *ImportRun, map[string]*ObjectMap, *sql.DB) (any, error)
	moved        []func(*Work, *ImportRun) error
	beginning    []func(context.Context, *Viewer, int64) error
	talk         Talk
	comings      []Coming
	audiences    []Audience
	keys         Keys
	undone       []func(*Work, int64) error
	signals      map[string]bool
	setupTables  []SetupTable
	connectAgain []string
	units        map[string]string
	tallies      []tally
	earned       map[string]string
	hoursUse     HoursUse
	systems      []*System
	boxJoined    []func(*Work, *Box) error
	roads        map[string][]Road
	takeAnswer   func(*Work, Reply) (int64, error)
	rights       []string
	people       func(s *Select, rec string) string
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
	queries      map[string]AsQuery
	scoped       map[string]Scope
	forAll       map[string]bool
	many         func(context.Context, *Viewer) error
	watching     func(w *Work, object string, record int64) error
	spoken       []func(*Work, Spoken) error
	filed        []func(w *Work, f *FileInfo, added bool) error
	guard        func(w *Work, record int64) error
	approved     map[string]func(*Work, Decision) error
	emojiBy      func(*Viewer) bool
	unsaid       map[string]func(Value) string

	bonds         []*Bond
	introductions map[string]Introduction
	pages         []func(ctx context.Context, at *url.URL) (string, int64, error)
	cardNews      []func(w *Work, from Sibling, news []CardNews) error
	showsCards    func(ctx context.Context, v *Viewer, address string) bool
}

// Unsaid is what a choice of a field means where nothing says: one that came in by a move, before an Admin does.
func (e *Engine) Unsaid(object, field string, means func(Value) string) {
	e.unsaid[object+"."+field] = means
}

func newRegistry() registry {
	return registry{
		hooks: map[string]*hooks{}, jobs: map[string]func(context.Context, *Job) error{}, falls: map[string]string{}, jobWords: maps.Clone(jobWords),
		notices:      notices{words: maps.Clone(noticeWords), untold: map[string]bool{}, own: map[string]bool{}, wording: map[string]func(*Work, *Letter) error{}, tells: map[string]func(Notice, Reader) Telling{}},
		flowRegistry: newFlowRegistry(), words: importWords(),
		talk: notes(), traits: map[string]Trait{}, alikes: map[string]Alike{}, ownDomain: func(context.Context, Queryer, string) bool { return false }, landings: map[string]Landing{},
		signals:     map[string]bool{"notification": true, "draft": true, "connection": false, "same": false, "bond": false, "emoji": false},
		setupTables: slices.Clone(setupTables), roads: map[string][]Road{"notice": {ByNoticeBox, BySharedBox}, "report": {ByNoticeBox, BySharedBox}}, units: map[string]string{}, earned: map[string]string{},
		stageKinds: map[string]define.Kind{"open": define.Open}, things: map[string]Thing{}, reports: map[string]ReportKind{}, approved: map[string]func(*Work, Decision) error{}, unsaid: map[string]func(Value) string{}, gadgets: map[string]Gadget{}, queries: map[string]AsQuery{}, scoped: map[string]Scope{}, forAll: map[string]bool{}, introductions: map[string]Introduction{}, showsCards: func(context.Context, *Viewer, string) bool { return false }, many: func(context.Context, *Viewer) error { return nil },
		watching: func(w *Work, object string, record int64) error { _, _, err := w.Mine(object, record); return err },
	}
}
