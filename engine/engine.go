package engine

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"time"

	base "github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

func init() { i18n.App = i18n.T("app.name", "the CRM") }

type Engine struct {
	*base.Engine
	StandIn *StandIn
	// A published version never changes, so its words are worked out once.
	read sync.Map
}

func (e *Engine) Register(b *base.Engine) {
	e.Engine = b
	e.Define(shape)
	for _, part := range []func(){e.activities, e.talks, e.people, e.services, e.mails, e.chats, e.quotes, e.papers, e.agents, e.systems, e.escalations, e.alderwood} {
		part()
	}
}

func Open(ctx context.Context, db *sql.DB, now func() time.Time) (*Engine, error) {
	e := &Engine{}
	_, err := base.Open(ctx, db, "crm", now, e.Register)
	return e, err
}

type work struct {
	*base.Work
	e *Engine
}

func (e *Engine) with(w *base.Work) *work { return &work{w, e} }

func (e *Engine) write(ctx context.Context, v *base.Viewer, do func(*work) error) error {
	return e.Write(ctx, v, func(w *base.Work) error { return do(e.with(w)) })
}

func refuse(status int, format string, args ...any) *base.Error {
	return &base.Error{Status: status, Text: fmt.Sprintf(format, args...)}
}
