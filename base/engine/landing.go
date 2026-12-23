package engine

import (
	"context"
	"database/sql"

	"github.com/llocal-app/crm/base/bundle"
)

// Landing is how a move's rows of one object come in.
type Landing struct {
	Early               int
	Twin                func(w *Work, o *Object, values map[string]any, sheet bool) (id, kind int64, name string, err error)
	Same, Again, Became string
	Beside              func(w *Work, record, twin int64) error
	Landed              func(w *Work, record int64, line bundle.Line, made bool) error
	// Within is the lookup its name is its own in: a row named as one already there is that one.
	Within string
	// Above is the lookup to its own kind whose record is made before it.
	Above string
	// Apart gives one that comes in beside another of its name a name of its own, where the two are not the same thing.
	Apart bool
	// Must are the lookups a row doesn't come without: what they point at says who may see it.
	Must []string
	// Loose leaves out a value that can't be read and says so, where the whole row would be refused.
	Loose bool
	// Leaves are the fields that stay as they are here.
	Leaves []string
	// Sets are the fields nobody may give and a move brings, which Set hands to the write.
	Sets []string
	Set  func(ctx context.Context, values map[string]any) context.Context
	// Stage is the category here of a stage a move brings. Without it a stage not here waits for the person's choice.
	Stage func(name, category string) string
	// Lost is told of a file that could not be fetched from its address, and gives the record that stands in for it, or 0.
	Lost func(w *Work, record int64, name, address string) (int64, error)
	// Tried says what a trial can't see for itself, as what a row is held to is not there yet: why it would be refused, or "".
	Tried func(t *Trying) string
	// Known finds one here by how people write it, for a link to what the move doesn't have.
	Known func(ctx context.Context, q Queryer, text string) (int64, error)
	// Sends is what the app keeps of records elsewhere, "_…" to its value, which their lines carry and Landed puts back.
	Sends func(ctx context.Context, q Queryer, ids []int64) (map[int64]map[string]any, error)
	// Common says of a record begun from a bundle that it is everybody's, where others of its kind belong to what was begun.
	Common func(w *Work, record int64) (bool, error)
	// Leaving takes with a record undone what the app keeps of it elsewhere.
	Leaving func(w *Work, record int64) error
}

func (e *Engine) Landing(object string, l Landing) { e.landings[object] = l }

// Unowned says that a record nobody has there is nobody's here. Without it, it is whoever moves it who has it.
func (e *Engine) Unowned() { e.unowned = true }

// UndoneWhole says that an undo takes away what a move made in Setup too, where nothing left uses it.
func (e *Engine) UndoneWhole() { e.undoneWhole = true }

// TriesItself says that a move is tried as soon as it is read, where nothing in it waits for a person to say.
func (e *Engine) TriesItself() { e.triesItself = true }

func (e *Engine) UndoesWhole() bool { return e.undoneWhole }

// Moved is told when everything a move brought is in.
func (e *Engine) Moved(do func(w *Work, run *ImportRun) error) { e.moved = append(e.moved, do) }

// Remarks says in the check what the person should know of a file like this one, by how many of each object come.
func (e *Engine) Remarks(say func(r *ImportRun, come func(object string) int64) []string) {
	e.remarks = append(e.remarks, say)
}

// Checks is what an app counts of a move for itself, by how each object was mapped and what was read of the source: Own in
// the check. The run says whether it is a trial.
func (e *Engine) Checks(count func(ctx context.Context, r *ImportRun, as map[string]*ObjectMap, staged *sql.DB) (any, error)) {
	e.checks = count
}

func (e *Engine) Beginning(do func(ctx context.Context, v *Viewer, run int64) error) {
	e.beginning = append(e.beginning, do)
}
