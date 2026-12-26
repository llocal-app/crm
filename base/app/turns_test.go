package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"

	"github.com/llocal-app/crm/base/engine"
)

// Whoever asks for much at once waits for themselves, and nobody else does.
func TestAPersonsRequestsTakeTurns(t *testing.T) {
	a := &App{turns: turns{of: map[string]*line{}}}
	cal, dee := &engine.Viewer{ID: 3}, &engine.Viewer{ID: 4}
	var going, most atomic.Int64
	var all sync.WaitGroup
	hold := make(chan struct{})
	read := func(ctx context.Context, v *engine.Viewer) error {
		_, over, err := a.Turn(ctx, v)
		if err != nil {
			return err
		}
		defer over()
		for n := going.Add(1); ; {
			if was := most.Load(); n <= was || most.CompareAndSwap(was, n) {
				break
			}
		}
		<-hold
		going.Add(-1)
		return nil
	}
	for range waitingMost {
		all.Go(func() {
			if err := read(t.Context(), cal); err != nil {
				t.Error(err)
			}
		})
	}
	waits := func(n int) bool {
		a.turns.mu.Lock()
		defer a.turns.mu.Unlock()
		return a.turns.of["3  false"] != nil && a.turns.of["3  false"].n == n
	}
	for !waits(waitingMost) || going.Load() < turnsMost {
	}
	var refused *engine.Error
	if err := read(t.Context(), cal); !errors.As(err, &refused) || refused.Status != 429 {
		t.Errorf("one more than may wait: %v", err)
	}
	_, over, err := a.Turn(t.Context(), dee)
	if err != nil {
		t.Fatal(err)
	}
	over()
	close(hold)
	all.Wait()
	if most.Load() != turnsMost || len(a.turns.of) != 0 {
		t.Errorf("%d of one person's requests went on at once, and %d people are still remembered", most.Load(), len(a.turns.of))
	}
	for range turnsMost {
		if _, _, err := a.Turn(t.Context(), cal); err != nil {
			t.Fatal(err)
		}
	}
	gone, leave := context.WithCancel(t.Context())
	leave()
	if err := read(gone, cal); !errors.Is(err, context.Canceled) || !waits(turnsMost) {
		t.Errorf("one whose asker left still waits: %v", err)
	}
}

type slow struct {
	engine.Siblings
	asked, answers chan struct{}
}

func (s slow) Linked(context.Context) ([]engine.Sibling, error) {
	return []engine.Sibling{{Slug: "yard", Name: "Yard", Address: "https://yard.example"}}, nil
}

func (s slow) AsThem(context.Context, *engine.Viewer, string, string, any) (string, error) {
	s.asked <- struct{}{}
	<-s.answers
	return "[]", nil
}

// Every way in takes a turn, a file sent in and taken out as well. Who waits for another app is in nobody's way meanwhile, and
// an agent isn't in its person's.
func TestEveryRequestTakesATurn(t *testing.T) {
	var going, most atomic.Int64
	hold, yard := make(chan struct{}), slow{asked: make(chan struct{}), answers: make(chan struct{})}
	let := sync.OnceFunc(func() { close(hold) })
	defer let()
	works := func() {
		n := going.Add(1)
		for was := most.Load(); n > was && !most.CompareAndSwap(was, n); was = most.Load() {
		}
		<-hold
		going.Add(-1)
	}
	h := newHarbor(t, func(*engine.Engine) {}, func(a *App) {
		yard.Siblings = a.E.Siblings
		a.E.Siblings = yard
		as := a.As(func(*engine.Viewer, *http.Request) (any, error) { works(); return "done", nil })
		a.Post("/api/works", as)
		a.Patch("/api/works", as)
		a.Get("/api/works", a.Stream(func(*engine.Viewer, http.ResponseWriter, *http.Request) error { works(); return nil }))
	})
	var all sync.WaitGroup
	for n := range 60 {
		all.Go(func() { h.try(cal, "", []string{"POST", "PATCH", "GET"}[n%3], "/api/works", nil, nil) })
	}
	waits := func(who string, n int) bool {
		h.App.turns.mu.Lock()
		defer h.App.turns.mu.Unlock()
		return h.App.turns.of[who] != nil && h.App.turns.of[who].n == n
	}
	for !waits("3  false", 60) || going.Load() < turnsMost {
	}
	answered := func(who person, agent string) {
		t.Helper()
		if code, said := h.try(who, agent, "GET", "/api/records/boat", nil, nil); code != 200 {
			t.Errorf("%s's own list: %d %s", who.name, code, said)
		}
	}
	answered(cal, "Helper")
	answered(dee, "")
	let()
	all.Wait()
	if most.Load() != turnsMost {
		t.Errorf("%d of one person's requests went on at once", most.Load())
	}

	for range 2 * turnsMost {
		all.Go(func() { h.try(dee, "", "GET", "/api/linked/find?app=yard&kind=chore&q=a", nil, nil) })
	}
	for range 2 * turnsMost {
		<-yard.asked
	}
	answered(dee, "")
	close(yard.answers)
	all.Wait()
	if n := len(h.App.turns.of); n != 0 {
		t.Errorf("%d people are still remembered", n)
	}
}

// What is counted for a minute is forgotten after it, what isn't there is never counted nor read, and nobody fills the memory.
func TestWhatIsCountedIsForgotten(t *testing.T) {
	o := newLimits()
	for n := range countsMost {
		if ok, _ := o.allow(fmt.Sprint("in:", n), 1); !ok {
			t.Fatal("refused:", n)
		}
	}
	if ok, wait := o.allow("in:one more", 1); ok || wait > time.Minute || len(o.count) != countsMost {
		t.Errorf("one more than are counted at once: %v, to wait %s, with %d counted", ok, wait, len(o.count))
	}
	o.swept = o.swept.Add(-time.Minute)
	for _, w := range o.count {
		w.from = w.from.Add(-time.Minute)
	}
	if ok, _ := o.allow("in:one more", 1); !ok || len(o.count) != 1 {
		t.Errorf("a minute later: %v, with %d still counted", ok, len(o.count))
	}

	h := newHarbor(t, func(*engine.Engine) {}, func(*App) {})
	for n := range 3 {
		r := httptest.NewRequest("POST", fmt.Sprint("/in/made-up-", n), iotest.ErrReader(errors.New("it was read")))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "There’s no address here.") {
			t.Errorf("an address that never was: %d %s", w.Code, w.Body)
		}
	}
	if n := len(h.App.limits.count); n != 0 {
		t.Errorf("%d addresses that never were are remembered", n)
	}
}

// What tells pages goes on after it broke off once.
func TestTellingGoesOnAfterACrash(t *testing.T) {
	broken := true
	h := newHub(everyone, func(context.Context, *engine.Viewer, engine.Event) bool {
		if broken {
			broken = false
			panic("no such thing")
		}
		return true
	})
	hears := opened(h, by("ana"), &engine.Viewer{ID: 1})
	for range 2 {
		h.publish(engine.Event{Object: "account", ID: 7})
		told(h)
	}
	if got := hears.heard(); len(got) != 1 || got[0] != "account 7" {
		t.Error("the page hears nothing after it")
	}
}
