package app

import (
	"cmp"
	"context"
	"crypto/rand"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"

	"llocal.app/kit"
	"llocal.app/kit/recipe"
)

type Spec struct {
	Name    string
	Title   string
	Version string
	Words   fs.FS
	Skills  fs.FS
	Guide   []byte
	Engine  []func(*engine.Engine)
	Parts   []func(*App)
	// Installs is for an app that can be installed and tells people with its pages closed; without it nothing of either is there.
	Installs *Installs
}

type App struct {
	*kit.App
	Spec
	E    *engine.Engine
	Live *Hub

	Home      func(*engine.Viewer) string
	Checklist func(context.Context, *engine.Viewer) ([]Step, error)
	Beside    func(context.Context, *engine.Viewer, Ran) (map[string]any, error)
	Ready     Ready

	roles    []recipe.Role
	fallback string
	static   string
	installs bool // it does, at this address
	limits   *limits
	stays    chan struct{} // closed once the request that keeps the database open is under way
	turns    turns
	refusals refusals
	bells    bells
	registry
}

type registry struct {
	acts      map[string]Act
	settings  []Setting
	places    []Place
	theirs    []func(context.Context, *engine.Viewer) ([]Place, error)
	called    map[string]Place
	elsewhere map[string]i18n.Msg
	says      map[string]i18n.Msg
	seen      []Seen
	aliases   map[string]string
	handlers  map[string]http.HandlerFunc
	tooled    map[string]bool
	toolOf    map[string]kit.Tool
	long      map[string]bool
	without   []string
	adds      map[string]more
	makes     map[string]Draft
	machines  []string
	across    map[string]kit.Tool
	onCards   map[string]Offering
	waitsFor  func(ctx context.Context, v *engine.Viewer, lang string) ([]Due, error)
}

func Run(s Spec) {
	keepWithin()
	i18n.Lay(s.Words)
	engine.Register()
	k := kit.New()
	a, err := Start(s, k)
	if err != nil {
		log.Fatal(err)
	}
	a.E.AtOnce()
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		<-a.Live.stop.Done()
		if err := a.E.Stop(stopsIn); err != nil {
			log.Printf("work under way as the app stops: %v", err)
		}
	}()
	a.staysFor(stopped)
	k.Run()
	<-stopped
}

// stopsIn is how long the app goes on with what it is at once it is asked to stop. llocal ends one after ten seconds.
const stopsIn = 8 * time.Second

// staysFor keeps the database open until then: kit closes it as soon as no request is under way, so one of the app's own is.
func (a *App) staysFor(stopped <-chan struct{}) {
	path, here := "/_stays/"+rand.Text(), sync.OnceFunc(func() { close(a.stays) })
	a.Get(path, func(http.ResponseWriter, *http.Request) { here(); <-stopped })
	go func() {
		address := "http://" + net.JoinHostPort(cmp.Or(os.Getenv("HOST"), "127.0.0.1"), os.Getenv("PORT")) + path
		own := &http.Client{Transport: &http.Transport{Proxy: nil}}
		for a.Live.stop.Err() == nil {
			if resp, err := own.Get(address); err == nil {
				resp.Body.Close()
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
}

func Start(s Spec, k *kit.App) (*App, error) {
	rec, err := recipe.Load("llocal.json")
	if err != nil {
		return nil, err
	}
	now, err := s.clock()
	if err != nil {
		return nil, err
	}
	key, err := s.sealKey()
	if err != nil {
		return nil, err
	}
	ctx, parts := context.Background(), s.Engine
	if s.Installs != nil {
		parts = append(slices.Clone(parts), (*engine.Engine).Pushes)
	}
	e, err := engine.Open(ctx, k.DB, s.Name, now, parts...)
	if err != nil {
		return nil, err
	}
	a := &App{App: k, Spec: s, E: e, roles: rec.Roles, static: rec.Static, stays: make(chan struct{}), limits: newLimits(), turns: turns{of: map[string]*line{}},
		registry: registry{acts: map[string]Act{}, called: map[string]Place{}, elsewhere: map[string]i18n.Msg{}, says: map[string]i18n.Msg{}, aliases: map[string]string{}, handlers: map[string]http.HandlerFunc{}, tooled: map[string]bool{}, long: map[string]bool{}, toolOf: map[string]kit.Tool{}, adds: map[string]more{}, makes: map[string]Draft{}, onCards: map[string]Offering{}}}
	_, a.fallback = rec.RoleNames()
	a.Home, a.Checklist = a.home, a.steps
	a.Live = newHub(a.Viewer, e.Sees)
	a.Live.rights = e.Rights
	a.Live.visits = a.visited
	e.Due = func(at time.Time) { a.Live.Due(at.Sub(e.Now())) }
	e.People, e.Data, e.URL = a.person, k.Files, os.Getenv("LLOCAL_URL")
	e.Changed = a.Live.publish
	if os.Getenv("LLOCAL_LINK") != "" {
		e.Changed = func(events ...engine.Event) {
			a.Live.publish(events...)
			a.bells.changed(a, events)
		}
	}
	e.Title, e.Hosts = s.Title, s.hosts()
	e.Siblings, e.LinkRoles = host{k}, rec.LinkedRoles.For
	e.SetKey(key)
	if err := a.drawn(); err != nil {
		return nil, err
	}
	a.Use(policy(rec.Static, s.Installs != nil))
	a.refusals.by = map[string]refused{}
	for _, part := range s.Parts {
		part(a)
	}
	e.Siblings = patient{e.Siblings}
	a.places = placed(a.places)
	a.seen = append(a.seen, seen...)
	settle(a.seen)
	on := shared{a}
	for _, routes := range []func(shared){a.recordRoutes, a.screenRoutes, a.stageRoutes, a.timelineRoutes, a.presenceRoutes, a.sameRoutes, a.flowRoutes, a.reportRoutes, a.dashboardRoutes, a.gadgetRoutes, a.sharingRoutes,
		a.accessRoutes, a.myRoutes, a.draftRoutes, a.emojiRoutes, a.setupRoutes, a.importRoutes, a.integrationRoutes, a.connectionRoutes, a.hoursRoutes, a.skillRoutes, a.workRoutes, a.linkedRoutes, a.cardRoutes, a.bellRoutes, a.foundRoutes, a.installRoutes} {
		routes(on)
	}
	if err := e.AskLinked(ctx); err != nil {
		log.Printf("asking which apps are linked: %v", err)
	}
	return a, a.readyMade(ctx)
}

// hosts are other servers in place of outside ones, as <NAME>_HOSTS names them for development and tests:
// github.com=http://127.0.0.1:8200,imap.gmail.com:993=tls://127.0.0.1:8201?ca=/tmp/ca.pem
func (s Spec) hosts() map[string]string {
	out := map[string]string{}
	for _, one := range strings.Split(os.Getenv(s.env("HOSTS")), ",") {
		if host, stand, is := strings.Cut(strings.TrimSpace(one), "="); is {
			out[host] = stand
		}
	}
	return out
}

// clock stands still at the moment <NAME>_CLOCK names, so every screen photographed says the same.
func (s Spec) clock() (func() time.Time, error) {
	at := os.Getenv(s.env("CLOCK"))
	if at == "" {
		return time.Now, nil
	}
	stopped, err := time.Parse(time.RFC3339, at)
	return func() time.Time { return stopped }, err
}

func (s Spec) env(name string) string { return strings.ToUpper(s.Name) + "_" + name }
