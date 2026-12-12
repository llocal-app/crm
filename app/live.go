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

	"github.com/llocal-app/crm/engine"
)

// hub tells every open page what changed, over GET /api/events, so a change one person
// makes shows on everyone's screen without a reload. A message is a record ("opportunity
// 1003"), an object some of whose records changed ("opportunity"), or "catalog". A page is
// told only of what its person may read: sees is the engine's answer to that.
type hub struct {
	mu sync.Mutex
	// pages are the open streams, each with its request: who it is for is asked again at each
	// change, so a stream opened before their access changed follows it.
	pages map[chan string]*http.Request
	who   func(*http.Request) (*engine.Viewer, error)
	sees  func(context.Context, *engine.Viewer, engine.Event) bool
	// stop ends every stream when the app is told to stop, which otherwise waits for them.
	stop context.Context
	// here is who has each case open, kept only in memory: a person is gone from it when they
	// say so, when their last stream closes (or none opens), or when they stop saying they are there.
	here map[int64]map[int64]*present
}

// present is someone with a case open, and what they are writing on it, if anything.
type present struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Typing string `json:"typing"` // "", reply or note
	at     time.Time
}

func newHub(who func(*http.Request) (*engine.Viewer, error), sees func(context.Context, *engine.Viewer, engine.Event) bool) *hub {
	stop, _ := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	return &hub{pages: map[chan string]*http.Request{}, who: who, sees: sees, stop: stop, here: map[int64]map[int64]*present{}}
}

// publish tells each open page what changed, of what its person may read. A write that
// changed many records says so once for each object; a notice still goes only to whose it is,
// so one person's bell does not wake everyone's. A page too far behind to take it has its
// stream ended: it opens it again and reads everything. So has the page of someone gone.
func (h *hub) publish(events ...engine.Event) {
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

// send puts each event on the streams of those who may read it, as what changed, or with a
// word as that word and the record's id: "presence 1042".
func (h *hub) send(events []engine.Event, word string) {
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

// serve is the stream of server-sent events a page opens with EventSource. A comment line
// after 25 quiet seconds keeps proxies from closing the stream; on llocal it is too small
// to keep the app awake, and it is no timer of the app's: it waits only on an open stream.
func (h *hub) serve(w http.ResponseWriter, r *http.Request) {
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
		for kase := range h.here {
			h.gone(kase, viewer.ID)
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

// arrive says someone has a case open, and what they are writing; those who may read the
// case are told "presence <case>", and ask who is there.
func (h *hub) arrive(kase int64, v *engine.Viewer, typing string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.here[kase] == nil {
		h.here[kase] = map[int64]*present{}
	}
	was := h.here[kase][v.ID]
	h.here[kase][v.ID] = &present{ID: v.ID, Name: v.Name, Typing: typing, at: time.Now()}
	if was == nil || was.Typing != typing {
		h.send([]engine.Event{{Object: "case", ID: kase}}, "presence")
	}
	// A tab shut as it said it was here would be believed for 45 seconds: its stream is closed, so
	// nothing takes it off the case again. Whoever says so with no stream open is looked for once more.
	if !h.listening(v.ID) {
		time.AfterFunc(unheard, func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			if !h.listening(v.ID) {
				h.gone(kase, v.ID)
			}
		})
	}
}

// unheard is how long someone is believed to be on a case with no stream open to hear what
// happens there: time for a page's stream to open, and no longer.
var unheard = 3 * time.Second

// listening says a stream of theirs is open. The caller holds the lock.
func (h *hub) listening(user int64) bool {
	for _, other := range h.pages {
		if them, err := h.who(other); err == nil && them != nil && them.ID == user {
			return true
		}
	}
	return false
}

// leave says someone has left a case.
func (h *hub) leave(kase, user int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.gone(kase, user)
}

func (h *hub) gone(kase, user int64) {
	if h.here[kase][user] == nil {
		return
	}
	delete(h.here[kase], user)
	if len(h.here[kase]) == 0 {
		delete(h.here, kase)
	}
	h.send([]engine.Event{{Object: "case", ID: kase}}, "presence")
}

// present is who else has a case open: anyone who has not said so for 45 seconds is gone.
func (h *hub) present(kase, me int64) []present {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := []present{}
	for user, p := range h.here[kase] {
		switch {
		case time.Since(p.at) > 45*time.Second:
			h.gone(kase, user)
		case user != me:
			out = append(out, *p)
		}
	}
	slices.SortFunc(out, func(a, b present) int { return strings.Compare(a.Name, b.Name) })
	return out
}
