package engine

import (
	"context"
	"database/sql"
	"sync"
	"time"
)

// crm is what the CRM keeps on the engine beside the engine's own.
type crm struct {
	// StandIn is the mailbox system the tests and the demo connect support mailboxes to.
	StandIn *StandIn
	// read is each published version of an article as the help center reads it, by its id: a
	// version never changes, so its sanitized body and plain words are worked out once.
	read sync.Map
}

// Open opens the engine with the CRM's parts, each registered in its own file.
func Open(ctx context.Context, db *sql.DB, now func() time.Time) (*Engine, error) {
	return open(ctx, db, now, (*Engine).activities, (*Engine).talks, (*Engine).people, (*Engine).services, (*Engine).mails, (*Engine).chats, (*Engine).quotes, (*Engine).agents, (*Engine).systems, (*Engine).alderwood)
}
