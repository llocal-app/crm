package app

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/llocal-app/crm/base/engine"
)

// Whoever asks for much at once waits for themselves, and nobody else does.
func TestAPersonsReadsTakeTurns(t *testing.T) {
	a := &App{turns: turns{of: map[string]*line{}}}
	cal, dee := &engine.Viewer{ID: 3}, &engine.Viewer{ID: 4}
	var going, most atomic.Int64
	var all sync.WaitGroup
	hold := make(chan struct{})
	read := func(ctx context.Context, v *engine.Viewer) error {
		over, err := a.Turn(ctx, v)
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
		return a.turns.of["3 "] != nil && a.turns.of["3 "].n == n
	}
	for !waits(waitingMost) || going.Load() < readsMost {
	}
	var refused *engine.Error
	if err := read(t.Context(), cal); !errors.As(err, &refused) || refused.Status != 429 {
		t.Errorf("one more than may wait: %v", err)
	}
	over, err := a.Turn(t.Context(), dee)
	if err != nil {
		t.Fatal(err)
	}
	over()
	close(hold)
	all.Wait()
	if most.Load() != readsMost || len(a.turns.of) != 0 {
		t.Errorf("%d of one person's reads went on at once, and %d people are still remembered", most.Load(), len(a.turns.of))
	}
	for range readsMost {
		if _, err := a.Turn(t.Context(), cal); err != nil {
			t.Fatal(err)
		}
	}
	gone, leave := context.WithCancel(t.Context())
	leave()
	if err := read(gone, cal); !errors.Is(err, context.Canceled) || !waits(readsMost) {
		t.Errorf("one whose asker left still waits: %v", err)
	}
}
