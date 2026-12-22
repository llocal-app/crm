package engine

import (
	"context"
	"database/sql"
	"maps"
)

// hooks are what one object does on a write that no other does, each run in the write's transaction.
type hooks struct {
	making   []func(*Work, *Change) error
	before   []func(context.Context, *sql.Tx, *Change) error
	after    []func(*Work, *Change) error
	deleting []func(*Work, int64) error
}

func (e *Engine) hook(object string) *hooks {
	if e.hooks[object] == nil {
		e.hooks[object] = &hooks{}
	}
	return e.hooks[object]
}

// Making adds a step to every create, before the record has an id: who it is with.
func (e *Engine) Making(object string, step func(*Work, *Change) error) {
	h := e.hook(object)
	h.making = append(h.making, step)
}

// Before adds a step to every create and change, once the record's id is known and before its row
// is written.
func (e *Engine) Before(object string, step func(context.Context, *sql.Tx, *Change) error) {
	h := e.hook(object)
	h.before = append(h.before, step)
}

// After adds a step to every create and change, once the row is written and people are told of it.
func (e *Engine) After(object string, step func(*Work, *Change) error) {
	h := e.hook(object)
	h.after = append(h.after, step)
}

// Deleting adds a step to every delete, before the record goes to the bin.
func (e *Engine) Deleting(object string, step func(*Work, int64) error) {
	h := e.hook(object)
	h.deleting = append(h.deleting, step)
}

// JobWords says what kinds of job are called in Setup.
func (e *Engine) JobWords(words map[string]string) { maps.Copy(e.jobWords, words) }
