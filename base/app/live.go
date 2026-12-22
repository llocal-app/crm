package app

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/llocal-app/crm/base/engine"
)

type Hub struct {
	mu    sync.Mutex
	pages map[chan string]*http.Request
	who   func(*http.Request) (*engine.Viewer, error)
	sees  func(context.Context, *engine.Viewer, engine.Event) bool
	stop  context.Context
	here  map[engine.Event]map[int64]*Present
}

type Present struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Typing string `json:"typing"`
	at     time.Time
}

func newHub(who func(*http.Request) (*engine.Viewer, error), sees func(context.Context, *engine.Viewer, engine.Event) bool) *Hub {
	stop, _ := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	return &Hub{pages: map[chan string]*http.Request{}, who: who, sees: sees, stop: stop, here: map[engine.Event]map[int64]*Present{}}
}

// A page too far behind has its stream ended: it opens it again and reads everything.
func (h *Hub) publish(events ...engine.Event) {
	if len(events) > 8 {
		for i := range events {
			if events[i].Object != "notification" {
				events[i].ID = 0
			}
		}
	}
	slices.SortFunc(events, func(a, b engine.Event) int { return strings.Compare(fmt.Sprint(a), fmt.Sprint(b)) })
	events = slices.Compact(events)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.send(events, "")
}

func (h *Hub) send(events []engine.Event, word string) {
pages:
	for page, r := range h.pages {
		viewer, err := h.who(r)
		if err != nil || viewer == nil {
			close(page)
			delete(h.pages, page)
			continue
		}
		for _, event := range events {
			if !h.sees(h.stop, viewer, event) {
				continue
			}
			what := event.Object
			if event.ID != 0 {
				what = fmt.Sprint(event.Object, " ", event.ID)
			}
			if word != "" {
				what = fmt.Sprint(word, " ", event.ID)
			}
			select {
			case page <- what:
			default:
				close(page)
				delete(h.pages, page)
				continue pages
			}
		}
	}
}

// A line after 25 quiet seconds keeps proxies from closing the stream.
func (h *Hub) serve(w http.ResponseWriter, r *http.Request) {
	if !strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
		http.Error(w, "This is a stream of events: open it with EventSource.", http.StatusNotAcceptable)
		return
	}
	viewer, err := h.who(r)
	if err != nil || viewer == nil {
		http.Error(w, "Sign in to hear what changes.", http.StatusUnauthorized)
		return
	}
	page := make(chan string, 16)
	h.mu.Lock()
	h.pages[page] = r
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.pages, page)
		if h.listening(viewer.ID) {
			return
		}
		for on := range h.here {
			h.gone(on, viewer.ID)
		}
	}()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	rc := http.NewResponseController(w)
	for msg := ":\n\n"; ; {
		if _, err := io.WriteString(w, msg); err != nil {
			return
		}
		if err := rc.Flush(); err != nil {
			return
		}
		select {
		case what, open := <-page:
			if !open {
				return
			}
			msg = "data: " + what + "\n\n"
		case <-time.After(25 * time.Second):
			msg = ":\n\n"
		case <-r.Context().Done():
			return
		case <-h.stop.Done():
			return
		}
	}
}

func (h *Hub) Arrive(on engine.Event, v *engine.Viewer, typing string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.here[on] == nil {
		h.here[on] = map[int64]*Present{}
	}
	was := h.here[on][v.ID]
	h.here[on][v.ID] = &Present{ID: v.ID, Name: v.Name, Typing: typing, at: time.Now()}
	if was == nil || was.Typing != typing {
		h.send([]engine.Event{on}, "presence")
	}
	// A tab shut as it said it was here has no stream left to take it off again.
	if !h.listening(v.ID) {
		time.AfterFunc(unheard, func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			if !h.listening(v.ID) {
				h.gone(on, v.ID)
			}
		})
	}
}

var unheard = 3 * time.Second

func (h *Hub) listening(user int64) bool {
	for _, other := range h.pages {
		if them, err := h.who(other); err == nil && them != nil && them.ID == user {
			return true
		}
	}
	return false
}

func (h *Hub) Leave(on engine.Event, user int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.gone(on, user)
}

func (h *Hub) gone(on engine.Event, user int64) {
	if h.here[on][user] == nil {
		return
	}
	delete(h.here[on], user)
	if len(h.here[on]) == 0 {
		delete(h.here, on)
	}
	h.send([]engine.Event{on}, "presence")
}

func (h *Hub) Present(on engine.Event, me int64) []Present {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := []Present{}
	for user, p := range h.here[on] {
		switch {
		case time.Since(p.at) > 45*time.Second:
			h.gone(on, user)
		case user != me:
			out = append(out, *p)
		}
	}
	slices.SortFunc(out, func(a, b Present) int { return strings.Compare(a.Name, b.Name) })
	return out
}
