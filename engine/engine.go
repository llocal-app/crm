// Package engine is the CRM's data layer: the catalog held in memory, custom fields and
// objects made at run time, the one query builder, and every write to a record. It is the
// only code that names a record table in SQL. docs/SCHEMA.md is its specification.
package engine

import (
	"context"
	"crypto/tls"
	"database/sql"
	"fmt"
	"net/netip"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

type Engine struct {
	// db is the kit's database, whose one writer every write goes through, and whose
	// connections have the functions a formula's SQL reading calls (Register).
	db      *sql.DB
	catalog atomic.Pointer[Catalog]
	// setup is held by whatever changes the catalog, until the new one is in memory.
	SettingUp sync.Mutex
	// Access is the one hook that says what a viewer may see and do: the CRM's rules
	// (access.go) unless a test sets another.
	Access Access
	// Changed is told what a write changed, once it is committed.
	Changed func(...Event)
	// Now is the clock, and sleep waits on it: a test on a clock of its own moves it instead.
	Now   func() time.Time
	Sleep func(time.Duration)
	// People is a colleague as a viewer, by their number: whom a mention may name.
	People func(ctx context.Context, id int64) (*Viewer, error)
	// Files is the data folder's files, under which crm/ holds what people attach.
	Data *os.Root
	// URL is where the CRM is, for the links a customer is sent.
	URL string
	// Hosts stands a provider's host in for another, by name: "gmail.googleapis.com" to
	// "http://127.0.0.1:5512". Only the tests set it; every call still names the real host.
	Hosts map[string]string
	// key seals stored secrets and signs customers' links: SetKey.
	key []byte
	crm

	registry
	// flows are the live versions of the flows switched on: nil until read again.
	flows atomic.Pointer[flowSet]
	// outside is how a flow calls an address outside: public ones only.
	Outside func(netip.AddrPort) bool
	// hosts says a host is a system's own, the only hosts a pull from it calls; pullTLS is
	// what a pull trusts, nil for the system's roots (pull.go).
	PullHosts func(vendor, host string) bool
	PullTLS   *tls.Config
	// sameRows are the duplicate rules, as stored (same.go).
	sameRows atomic.Pointer[[]*sameRow]
}

// Viewer is who asks: the person signed in, or nobody (a job, a form, an import).
type Viewer struct {
	ID    int64 // their number in _user; 0 for someone the CRM has no row for yet
	Name  string
	Email string
	Roles []string
	Teams []int64
	// Mates are the people who share a team with a Manager: whose records they read under private.
	Mates []int64
	Admin bool
	// Through is what a write came through when not the person at a screen: their AI
	// connection's name, "import", "flow".
	Through string
	// AsRole is an Admin reading the CRM as one who holds a role sees it: that person's private
	// mail and meetings stay theirs alone.
	AsRole bool
}

// self is whose private mail and meetings the viewer reads: their own, and nobody's while an
// Admin reads the CRM as a role sees it.
func (v *Viewer) Self() int64 {
	if v == nil || v.AsRole {
		return 0
	}
	return v.ID
}

// Reach is which records of an object a viewer may read, or may change. The zero Reach is
// none of them.
type Reach struct {
	All   bool    // every record
	Users []int64 // or: the records these people have
	Teams []int64 // and the records that are with these teams
}

func (r Reach) None() bool { return !r.All && len(r.Users) == 0 && len(r.Teams) == 0 }

// Access is the hook. The builder and the write path ask it about an object with an owner
// (kind record); for a record that belongs to another, or follows another's access, they
// ask about that one and apply the answer to it themselves.
type Access interface {
	// Reach is the records of the object the viewer may read, or with change, may change.
	Reach(v *Viewer, o *Object, change bool) Reach
	// May says whether the viewer may "create" or "delete" records of the object at all.
	May(v *Viewer, o *Object, act string) bool
	// Field is "" for a field the viewer reads and writes, "read_only" or "hidden".
	Field(v *Viewer, f *Field) string
}

// Event is one thing a write changed: a record, or with ID 0 some records of an object.
// Object "catalog" is the catalog itself.
type Event struct {
	Object string
	ID     int64
}

// Error is a refusal a person can act on. Status is the HTTP status it answers with: 400
// what was sent is wrong, 403 the viewer may not, 404 it isn't there, 409 it changed
// meanwhile. Fields ties each sentence to the field it is about.
type Error struct {
	Status int
	Text   string
	Fields []FieldError
	// Msg is the sentence as its catalog key and values, to be said in the reader's language.
	Msg *i18n.Msg
}

type FieldError struct{ Field, Text string }

// Named is a thing of Setup by its id and name.
type Named struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func (e *Error) Error() string {
	if len(e.Fields) == 0 {
		return e.Text
	}
	lines := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		lines[i] = f.Text
	}
	return strings.Join(lines, "\n")
}

// In is the refusal in a language: its message's translation, or the English it was written in.
func (e *Error) In(lang string) string {
	if e.Msg == nil {
		return e.Error()
	}
	return e.Msg.In(lang)
}

func Refusing(status int, m i18n.Msg) *Error {
	return &Error{Status: status, Text: m.String(), Msg: &m}
}

// refusingOn is a 400 about one field, said as a message.
func RefusingOn(field string, m i18n.Msg) *Error {
	e := Refusing(400, m)
	e.Fields = []FieldError{{field, e.Text}}
	return e
}

func Refuse(status int, format string, args ...any) *Error {
	return &Error{Status: status, Text: fmt.Sprintf(format, args...)}
}

const Stamp = "2006-01-02T15:04:05Z"

// open makes the engine with its own parts and then the app's, each of which registers what it
// adds; reads the catalog, does what the parts start with, makes whatever the catalog names and
// the file lacks, and is then ready. It runs after the kit's migrations and before the first
// request. Its clock is the app's from the first job it queues.
func open(ctx context.Context, db *sql.DB, now func() time.Time, parts ...func(*Engine)) (*Engine, error) {
	e := &Engine{db: db, Access: Rules{}, Changed: func(...Event) {}, Now: now, Sleep: time.Sleep, Outside: PublicAddress, registry: newRegistry()}
	e.jobs = map[string]func(context.Context, *Job) error{
		"index": e.makeIndex, "drop_field": e.dropField, "drop_object": e.dropObject, "purge_bin": e.purgeBin, "reindex": e.reindex, "hand_on": e.handOn,
	}
	e.PullHosts = e.VendorHost
	for _, part := range append([]func(*Engine){(*Engine).bell, (*Engine).automation, (*Engine).imports, (*Engine).sames}, parts...) {
		part(e)
	}
	if err := e.Load(ctx); err != nil {
		return nil, err
	}
	for _, start := range e.starts {
		if err := start(ctx); err != nil {
			return nil, err
		}
	}
	made, err := e.Reconcile(ctx)
	if err != nil {
		return nil, err
	}
	if made > 0 {
		if err := e.Load(ctx); err != nil {
			return nil, err
		}
	}
	// Without statistics the planner guesses between the registry's partial indexes.
	_, err = db.ExecContext(ctx, `PRAGMA optimize = 0x10002`)
	return e, err
}

// Start adds what a part does once the catalog is read, before the engine is ready.
func (e *Engine) Start(do func(context.Context) error) { e.starts = append(e.starts, do) }

// Catalog is the catalog as it is now. What it returns is never changed: a change in Setup
// puts a new one in its place.
func (e *Engine) Catalog() *Catalog { return e.catalog.Load() }

func (e *Engine) Stamp() string { return e.Now().UTC().Format(Stamp) }

// queryer is the database or a transaction on it.
type Queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// each runs a query and hands every row to scan.
func Each(ctx context.Context, q Queryer, query string, args []any, row func(*sql.Rows) error) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("%w: %s", err, query)
	}
	defer rows.Close()
	for rows.Next() {
		if err := row(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// ident quotes a table's or column's name. Every name comes from the catalog, never from a
// request.
func Ident(name string) string { return `"` + strings.ReplaceAll(name, `"`, `""`) + `"` }

func Ints(ids []int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = fmt.Sprint(id)
	}
	return strings.Join(parts, ", ")
}

// Address is where a page of the CRM is, whole: /company-data/4 as https://crm.acme.llocal.app/company-data/4.
func (e *Engine) Address(path string) string { return strings.TrimSuffix(e.URL, "/") + path }
