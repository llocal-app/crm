package app

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"os/signal"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

// Hub tells open pages what changed. It does so beside the write that changed it, which waits for nobody's page, and what
// comes meanwhile is told together.
type Hub struct {
	mu      sync.Mutex
	pages   map[*page]bool
	waiting []note
	full    int // as many as wait before the same told twice is looked for again
	telling bool
	known   map[string]*engine.Viewer // whose the pages are, by what they may do at `at`
	at      string
	who     func(*http.Request) (*engine.Viewer, error)
	sees    func(context.Context, *engine.Viewer, engine.Event) bool
	rights  func(context.Context) (string, error) // it changes with what anybody may do; without it, whose a page is is asked each time
	stop    context.Context
	here    map[engine.Event]map[int64]*Present
}

type page struct {
	r      *http.Request
	out    chan string
	person int64
	whose  string
}

type note struct {
	on   engine.Event
	word string
}

// pagesMost is how many open pages one person hears by at once.
const pagesMost = 50

type Present struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Typing string `json:"typing"`
	at     time.Time
}

func newHub(who func(*http.Request) (*engine.Viewer, error), sees func(context.Context, *engine.Viewer, engine.Event) bool) *Hub {
	stop, _ := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	return &Hub{pages: map[*page]bool{}, who: who, sees: sees, stop: stop, here: map[engine.Event]map[int64]*Present{}}
}

func (h *Hub) publish(events ...engine.Event) {
	notes := make([]note, len(events))
	for i, on := range events {
		notes[i] = note{on: on}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.say(notes...)
}

func (h *Hub) say(notes ...note) {
	if h.waiting = append(h.waiting, notes...); len(h.waiting) > h.full {
		h.waiting = fewer(h.waiting)
		h.full = max(100, 2*len(h.waiting))
	}
	if !h.telling {
		h.telling = true
		go h.tell()
	}
}

// fewer is the same told once each, and of much at once only what kind of thing changed.
func fewer(notes []note) []note {
	if changed := slices.DeleteFunc(slices.Clone(notes), func(n note) bool { return n.word != "" }); len(changed) > 8 {
		for i, n := range notes {
			if n.word == "" && n.on.Object != "notification" && n.on.Object != "draft" {
				notes[i].on.ID = 0
			}
		}
	}
	slices.SortFunc(notes, func(a, b note) int {
		return cmp.Or(strings.Compare(a.word, b.word), strings.Compare(a.on.Object, b.on.Object), cmp.Compare(a.on.ID, b.on.ID))
	})
	return slices.Compact(notes)
}

func (h *Hub) tell() {
	defer func() {
		if crash := recover(); crash != nil {
			log.Printf("telling pages: %v\n%s", crash, debug.Stack())
			h.mu.Lock()
			h.telling = false
			h.mu.Unlock()
		}
	}()
	for {
		h.mu.Lock()
		notes, open := fewer(h.waiting), map[string][]*page{}
		if h.waiting = nil; len(notes) == 0 {
			h.telling = false
			h.mu.Unlock()
			return
		}
		for p := range h.pages {
			open[p.whose] = append(open[p.whose], p)
		}
		h.mu.Unlock()
		if at, err := h.standing(); err != nil || at == "" || at != h.at {
			h.at, h.known = at, map[string]*engine.Viewer{}
		}
		maps.DeleteFunc(h.known, func(whose string, _ *engine.Viewer) bool { return open[whose] == nil })
		for whose, theirs := range open {
			viewer := h.known[whose]
			if viewer == nil {
				viewer, _ = h.who(theirs[0].r)
				h.known[whose] = viewer
			}
			h.hand(theirs, viewer != nil, h.heard(viewer, notes))
		}
	}
}

func (h *Hub) standing() (string, error) {
	if h.rights == nil {
		return "", nil
	}
	return h.rights(h.stop)
}

func (h *Hub) heard(viewer *engine.Viewer, notes []note) (lines []string) {
	for _, n := range notes {
		if viewer == nil || !h.sees(h.stop, viewer, n.on) {
			continue
		}
		line := n.on.Object
		if n.on.ID != 0 {
			line = fmt.Sprint(n.on.Object, " ", n.on.ID)
		}
		if n.word != "" {
			line = fmt.Sprint(n.word, " ", n.on.ID)
		}
		lines = append(lines, line)
	}
	return lines
}

// hand gives pages what they hear of. One that is nobody's any more, or too far behind, has its stream ended: it opens it
// again and reads everything.
func (h *Hub) hand(pages []*page, still bool, lines []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, p := range pages {
		if !h.pages[p] {
			continue
		}
		if !still || len(p.out)+len(lines) > cap(p.out) {
			close(p.out)
			delete(h.pages, p)
			continue
		}
		for _, line := range lines {
			p.out <- line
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
	mine := &page{r: r.WithContext(context.WithoutCancel(r.Context())), out: make(chan string, 16), person: viewer.ID,
		whose: fmt.Sprint(viewer.ID, " ", viewer.Through, " ", viewer.Machine, " ", r.URL.Query().Get("as_role"))}
	if viewer.ID == 0 {
		mine.whose = fmt.Sprintf("%p", mine)
	}
	if !h.opens(mine) {
		http.Error(w, i18n.T("live.most", "You have {n} pages open, the most that hear of changes by themselves. Close some.", "n", pagesMost).String(), http.StatusTooManyRequests)
		return
	}
	defer func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.pages, mine)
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
		case what, open := <-mine.out:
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

func (h *Hub) opens(p *page) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	held := 0
	for other := range h.pages {
		if other.person == p.person {
			held++
		}
	}
	if p.person != 0 && held >= pagesMost {
		return false
	}
	h.pages[p] = true
	return true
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
		h.say(note{on, "presence"})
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
	for p := range h.pages {
		if p.person == user {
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
	h.say(note{on, "presence"})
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
