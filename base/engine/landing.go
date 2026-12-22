package engine

import (
	"context"

	"github.com/llocal-app/crm/base/bundle"
)

// Landing is what the app says of an object whose rows a move brings, beside its fields.
type Landing struct {
	// Early is its place among the objects put here before the rest, each after the one before it:
	// 0 is none.
	Early int
	// Twin finds the record a row is one with, of this object or another of its table, or says
	// sql.ErrNoRows. sheet says the rows are a sheet's, which carries no ids of its own.
	Twin func(w *Work, o *Object, values map[string]any, sheet bool) (id, kind int64, name string, err error)
	// Same, Again and Became say in the row's note that it is one with a record here, with an
	// earlier row of its own, and with what it had become where it came from.
	Same, Again, Became string
	// Beside ties a record to the one of another object that is the same.
	Beside func(w *Work, record, twin int64) error
	// Landed does what else a row says of the record it made, changed or matched.
	Landed func(w *Work, record int64, line bundle.Line, made bool) error
}

func (e *Engine) Landing(object string, l Landing) { e.landings[object] = l }

// Beginning adds what is done as an Admin starts loading a pull.
func (e *Engine) Beginning(do func(ctx context.Context, v *Viewer, run int64) error) {
	e.beginning = append(e.beginning, do)
}
