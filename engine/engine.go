// Package engine is the CRM on the foundation's engine: what its own objects do beyond their
// catalog, mail, calendars and chat, and the systems people move from.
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

// Engine is the foundation's with what the CRM keeps beside it.
type Engine struct {
	*base.Engine
	// StandIn is the mailbox system the tests and the demo connect support mailboxes to.
	StandIn *StandIn
	// read is each published version of an article as the help center reads it, by its id: a
	// version never changes, so its sanitized body and plain words are worked out once.
	read sync.Map
}

// Open opens the engine with the CRM's parts, each registered in its own file.
func Open(ctx context.Context, db *sql.DB, now func() time.Time) (*Engine, error) {
	e := &Engine{}
	_, err := base.Open(ctx, db, "crm", now, func(b *base.Engine) {
		e.Engine = b
		for _, part := range []func(){e.activities, e.talks, e.people, e.services, e.mails, e.chats, e.quotes, e.agents, e.systems, e.alderwood} {
			part()
		}
	})
	return e, err
}

// work is a write, with the CRM's engine.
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
