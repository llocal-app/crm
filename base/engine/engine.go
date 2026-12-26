package engine

import (
	"cmp"
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

type Engine struct {
	App       string
	Title     string
	db        *sql.DB
	catalog   atomic.Pointer[Catalog]
	loads     sync.Mutex
	SettingUp sync.Mutex
	Access    Access
	ToAll     func(v *Viewer, kind string) bool
	Changed   func(...Event)
	Due       func(at time.Time) // hears when the work that falls due next does, for whoever has Work called then
	Now       func() time.Time
	Sleep     func(time.Duration)
	People    func(ctx context.Context, id int64) (*Viewer, error)
	Data      *os.Root
	URL       string
	Hosts     map[string]string
	DNS       *net.Resolver
	owns      []func(context.Context, *Viewer, string) error
	boxes     pauses[int64]
	hosts     pauses[string]
	trying    sync.Mutex
	shared    bool
	heard     []string
	proven    sync.Map // the addresses whose letters are known to leave as written
	writes    []func(w *Work, mailbox int64, address string) error
	key       []byte

	registry
	flows     atomic.Pointer[flowSet]
	hurries   bool
	hurried   atomic.Int32
	looks     atomic.Bool
	runner    sync.Mutex
	hands     hands
	file      string
	texts     sync.Map // what is worked out for the next step of a run, by the run
	going     atomic.Int64
	Outside   func(netip.AddrPort) bool
	Free      func() (int64, error) // what is left of the disk, in bytes
	PullHosts func(vendor, host string) bool
	PullTLS   *tls.Config
	sameRows  atomic.Pointer[[]*sameRow]
	StandIn   *StandIn
	Siblings  Siblings
	LinkRoles func(app string) []string
	linked    atomic.Pointer[[]Sibling]
	linking   sync.Mutex
	linkedAt  time.Time
	// Badge is the number on the app's icon, which goes with each push: what is unread in the bell, unless the app counts it its own way.
	Badge   func(ctx context.Context, person int64) (int64, error)
	pushing *pushing
	// Host sends for the app where it has a road of the host's: to the app's own people, with nowhere to answer to.
	Host Sender
}

type Viewer struct {
	ID      int64
	Name    string
	Email   string
	Roles   []string
	Teams   []int64
	Mates   []int64
	Key     int64
	Machine string // the key or address it came by. It writes under its maker's id, and is not its maker
	Linked  int64  // the linked app that came by itself, by its number in linked_app
	Admin   bool
	Through string // what history shows it came by. An agent calls itself what it likes, so nothing is decided from this
	Doing   string // the work the app does by itself, an import, a flow. Only code says so
	AsRole  bool
	In      map[string][]string
	// Documents has rich text given as it is stored to a viewer who would read Markdown.
	Documents bool
	// Bound is what an app holds a viewer to beside all this, as a flow to one place. Its own Scope reads it.
	Bound any
	// Both are a flow and whoever set it off, where it does only what each of them may.
	Both []*Viewer
}

func (v *Viewer) Self() int64 {
	if v == nil || v.AsRole || v.Machine != "" {
		return 0
	}
	return v.ID
}

// Present is someone there themselves: not a flow of theirs, a key, or a linked app with nobody behind it.
func (v *Viewer) Present() bool { return v.Self() != 0 && v.Doing == "" }

func (v *Viewer) Does(work ...string) bool { return v != nil && slices.Contains(work, v.Doing) }

type Reach struct {
	All   bool
	Users []int64
	Teams []int64
}

func (r Reach) None() bool { return !r.All && len(r.Users) == 0 && len(r.Teams) == 0 }

type Access interface {
	Reach(v *Viewer, o *Object, change bool) Reach
	May(v *Viewer, o *Object, act string) bool
	Field(v *Viewer, f *Field) string
	// Place says whether what belongs to a record alone, a field or a stage, is there for them.
	Place(v *Viewer, record int64) bool
}

// Event tells open pages that something changed, which each then asks for. With Say it tells them what, and none asks.
type Event struct {
	Object string
	ID     int64
	Say    json.RawMessage
	To     func(person int64) bool // who hears it, from memory; without it the database is asked of each
	At     int64                   // the app's own count of what it said: what is numbered is told again to a page that was cut off
}

type Error struct {
	Status int
	Text   string
	Fields []FieldError
	Msg    *i18n.Msg
	// Ask is what an Admin alone allows, which anyone else may ask of them.
	Ask string
}

type FieldError struct {
	Field, Text string
	Msg         *i18n.Msg `json:"-"`
	Ask         string    `json:"-"` // as an Error's
}

func (f FieldError) In(lang string) string {
	if f.Msg == nil {
		return f.Text
	}
	return f.Msg.In(lang)
}

func (f FieldError) String() string { return "{" + f.Field + " " + f.Text + "}" }

type Named struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func (e *Error) Error() string {
	if len(e.Fields) == 0 {
		return e.Text
	}
	return e.In("en")
}

func (e *Error) In(lang string) string {
	if e.Msg != nil {
		return e.Msg.In(lang)
	}
	if len(e.Fields) == 0 {
		return e.Text
	}
	lines := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		lines[i] = f.In(lang)
	}
	return strings.Join(lines, "\n")
}

func Refusing(status int, m i18n.Msg) *Error {
	return &Error{Status: status, Text: m.String(), Msg: &m}
}

func RefusingOn(field string, m i18n.Msg) *Error {
	e := Refusing(400, m)
	e.Fields = []FieldError{Wrong(field, m)}
	return e
}

func Wrong(field string, m i18n.Msg) FieldError {
	return FieldError{Field: field, Text: m.String(), Msg: &m}
}

// AllWrong refuses what several things are wrong with. It asks an Admin for what the first of them that does asks.
func AllWrong(fields []FieldError) *Error {
	e := &Error{Status: 400, Fields: fields}
	for _, f := range fields {
		e.Ask = cmp.Or(e.Ask, f.Ask)
	}
	return e
}

func WrongAs(field string, err error) FieldError {
	var refused *Error
	if errors.As(err, &refused) {
		return FieldError{field, refused.Error(), refused.Msg, refused.Ask}
	}
	return FieldError{Field: field, Text: err.Error()}
}

const Stamp = "2006-01-02T15:04:05Z"

func Open(ctx context.Context, db *sql.DB, app string, now func() time.Time, parts ...func(*Engine)) (*Engine, error) {
	e := &Engine{App: app, LinkRoles: func(string) []string { return nil }, Title: strings.ToUpper(app[:1]) + app[1:], db: db, Access: Rules{}, Changed: func(...Event) {}, Due: func(time.Time) {}, Now: now, Sleep: time.Sleep, hands: hands{at: map[*inHand]bool{}, unsaid: map[int64]int{}}, Outside: PublicAddress, DNS: net.DefaultResolver, registry: newRegistry(),
		ToAll: func(v *Viewer, kind string) bool { return kind != "view" || v.Admin }}
	e.jobs = map[string]func(context.Context, *Job) error{
		"index": e.makeIndex, "drop_field": e.dropField, "drop_object": e.dropObject, "purge_bin": e.purgeBin, "reindex": e.reindex, hiding: e.reindex, "hand_on": e.handOn, "even_rank": e.evenRank,
	}
	e.Standing("purge_bin")
	e.PullHosts, e.Free, e.Badge = e.VendorHost, e.free, e.unreadOf
	for _, part := range append([]func(*Engine){(*Engine).bell, (*Engine).automation, (*Engine).imports, (*Engine).sames, (*Engine).mail, (*Engine).saved, (*Engine).showing, (*Engine).bonding, (*Engine).learning}, parts...) {
		part(e)
	}
	e.ask()
	if err := db.QueryRowContext(ctx, `SELECT file FROM pragma_database_list WHERE name = 'main'`).Scan(&e.file); err != nil {
		return nil, err
	}
	if err := e.Load(ctx); err != nil {
		return nil, err
	}
	if err := e.forgets(ctx); err != nil {
		return nil, err
	}
	if err := e.carryIn(ctx); err != nil {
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

func (e *Engine) Start(do func(context.Context) error) { e.starts = append(e.starts, do) }

func (e *Engine) Catalog() *Catalog { return e.catalog.Load() }

func (e *Engine) Stamp() string { return e.Now().UTC().Format(Stamp) }

type Queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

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

func Ident(name string) string { return `"` + strings.ReplaceAll(name, `"`, `""`) + `"` }

func Ints(ids []int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = fmt.Sprint(id)
	}
	return strings.Join(parts, ", ")
}

func (e *Engine) Address(path string) string { return strings.TrimSuffix(e.URL, "/") + path }
