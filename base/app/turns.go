package app

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sync"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

// One person's requests go on turnsMost at once, half of the connections the database has, and the rest wait their turn, so
// that everybody else's are answered meanwhile. More than waitingMost are not kept waiting. An agent has a line of its own.
const (
	turnsMost   = 3
	waitingMost = 200
)

type turns struct {
	mu sync.Mutex
	of map[string]*line
}

type line struct {
	going chan struct{}
	n     int
}

// turn is one request's place among those that go on. It is given back while the request waits for something outside, once
// for however many of its parts do.
type turn struct {
	of   *line
	mu   sync.Mutex
	away int
	lost bool
}

type taking struct{}

// Turn waits for a viewer's turn, which the request has until it is over. One within another has the other's.
func (a *App) Turn(ctx context.Context, v *engine.Viewer) (in context.Context, over func(), err error) {
	if ctx.Value(taking{}) != nil {
		return ctx, func() {}, nil
	}
	t, who := &a.turns, fmt.Sprint(v.ID, " ", v.Machine, " ", v.Through != "")
	t.mu.Lock()
	l := t.of[who]
	if l == nil {
		l = &line{going: make(chan struct{}, turnsMost)}
		t.of[who] = l
	}
	if l.n >= waitingMost {
		t.mu.Unlock()
		return nil, nil, engine.Refusing(http.StatusTooManyRequests, i18n.T("turn.most", "You asked for {n} things at once. Wait until some are answered.", "n", waitingMost))
	}
	l.n++
	t.mu.Unlock()
	mine := &turn{of: l, away: 1}
	mine.back(ctx)
	over = func() {
		mine.leave()
		t.mu.Lock()
		defer t.mu.Unlock()
		if l.n--; l.n == 0 {
			delete(t.of, who)
		}
	}
	if mine.lost {
		over()
		return nil, nil, ctx.Err()
	}
	return context.WithValue(ctx, taking{}, mine), over, nil
}

func (t *turn) leave() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.away++; t.away == 1 && !t.lost {
		<-t.of.going
	}
}

func (t *turn) back(ctx context.Context) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.away--; t.away > 0 {
		return
	}
	select {
	case t.of.going <- struct{}{}:
		t.lost = false
	case <-ctx.Done():
		t.lost = true
	}
}

// aside gives a request's turn back while it waits for another app, or for whoever sends or takes slowly.
func aside(ctx context.Context) (back func()) {
	t, _ := ctx.Value(taking{}).(*turn)
	if t == nil {
		return func() {}
	}
	t.leave()
	return func() { t.back(ctx) }
}

type arriving struct {
	io.ReadCloser
	ctx context.Context
}

func (a arriving) Read(p []byte) (int, error) {
	defer aside(a.ctx)()
	return a.ReadCloser.Read(p)
}
