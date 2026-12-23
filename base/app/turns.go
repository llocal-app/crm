package app

import (
	"context"
	"fmt"
	"net/http"
	"sync"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

// One person's reads go on readsMost at once, half of the connections the database has, and the rest wait their turn, so that
// everybody else's are answered meanwhile. More than waitingMost are not kept waiting.
const (
	readsMost   = 3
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

// Turn waits for a viewer's turn to read. Its answer ends it.
func (a *App) Turn(ctx context.Context, v *engine.Viewer) (over func(), err error) {
	t, who := &a.turns, fmt.Sprint(v.ID, " ", v.Machine)
	t.mu.Lock()
	l := t.of[who]
	if l == nil {
		l = &line{going: make(chan struct{}, readsMost)}
		t.of[who] = l
	}
	if l.n >= waitingMost {
		t.mu.Unlock()
		return nil, engine.Refusing(http.StatusTooManyRequests, i18n.T("turn.most", "You asked for {n} things at once. Wait until some are answered.", "n", waitingMost))
	}
	l.n++
	t.mu.Unlock()
	leave := func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		if l.n--; l.n == 0 {
			delete(t.of, who)
		}
	}
	select {
	case l.going <- struct{}{}:
		return func() { <-l.going; leave() }, nil
	case <-ctx.Done():
		leave()
		return nil, ctx.Err()
	}
}
