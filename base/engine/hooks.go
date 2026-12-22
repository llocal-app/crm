package engine

import (
	"context"
	"database/sql"
	"maps"
)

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

func (e *Engine) Making(object string, step func(*Work, *Change) error) {
	h := e.hook(object)
	h.making = append(h.making, step)
}

func (e *Engine) Before(object string, step func(context.Context, *sql.Tx, *Change) error) {
	h := e.hook(object)
	h.before = append(h.before, step)
}

func (e *Engine) After(object string, step func(*Work, *Change) error) {
	h := e.hook(object)
	h.after = append(h.after, step)
}

func (e *Engine) Deleting(object string, step func(*Work, int64) error) {
	h := e.hook(object)
	h.deleting = append(h.deleting, step)
}

// Loading reads what an app keeps in memory beside the catalog, each time the catalog is read.
func (e *Engine) Loading(do func(context.Context, Queryer, *Catalog) error) {
	e.loading = append(e.loading, do)
}

// Renaming is told of a field's new name before it has it, by what keeps fields by their names.
func (e *Engine) Renaming(do func(context.Context, Queryer, *Field, string) error) {
	e.renaming = append(e.renaming, do)
}

func (e *Engine) JobWords(words map[string]string) { maps.Copy(e.jobWords, words) }
