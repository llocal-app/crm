package engine

import (
	"context"

	"github.com/llocal-app/crm/base/bundle"
)

type Landing struct {
	Early               int
	Twin                func(w *Work, o *Object, values map[string]any, sheet bool) (id, kind int64, name string, err error)
	Same, Again, Became string
	Beside              func(w *Work, record, twin int64) error
	Landed              func(w *Work, record int64, line bundle.Line, made bool) error
}

func (e *Engine) Landing(object string, l Landing) { e.landings[object] = l }

func (e *Engine) Beginning(do func(ctx context.Context, v *Viewer, run int64) error) {
	e.beginning = append(e.beginning, do)
}
