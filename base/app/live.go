package app

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"os/signal"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

// Hub tells open pages what changed. It does so beside the write that changed it, which waits for nobody's page, and what
// comes meanwhile is told together. A page's stream is what says its person is there.
type Hub struct {
	mu      sync.Mutex
	pages   map[*page]bool
	waiting []note
	full    int // as many as wait before the same told twice is looked for again
	telling bool
	kept    []note                    // what was told last, from something numbered on, for a page that was cut off
	known   map[string]*engine.Viewer // whose the pages are, by what they may do at `at`
	at      string
	due     time.Time // when work falls due next
	who     func(*http.Request) (*engine.Viewer, error)
	sees    func(context.Context, *engine.Viewer, engine.Event) bool
	rights  func(context.Context) (string, error) // it changes with what anybody may do; without it, whose a page is is asked each time
	visits  func(v *engine.Viewer, comes bool)    // hears of a person's first page as it opens, and of each as it ends
	stop    context.Context
}

type page struct {
	r      *http.Request
	out    chan string
	person int64
	called string
	whose  string
	name   string          // its own, by which it says what it has open
	on     map[spot]string // that, and what is being written there
	quiet  int             // how much was numbered since it was last given a number
}

type spot struct {
	object string
	id     int64
}

type note struct {
	on   engine.Event
	word string
	said string // what every page that hears it is sent, where the event has its own words
}

const (
	// pagesMost is how many open pages one person hears by at once.
	pagesMost = 50
	// behindMost is how far a page may be behind, a busy minute's worth, and keptMost how much one that was cut off is told.
	behindMost = 256
	keptMost   = 1000
	// apart is how long the next page waits for the one before it to see to work that is due.
	apart = 2 * time.Second
)

type Present struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Typing string `json:"typing"`
}

func newHub(who func(*http.Request) (*engine.Viewer, error), sees func(context.Context, *engine.Viewer, engine.Event) bool) *Hub {
	stop, _ := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	return &Hub{pages: map[*page]bool{}, who: who, sees: sees, visits: func(*engine.Viewer, bool) {}, stop: stop}
}

func (h *Hub) publish(events ...engine.Event) {
	notes := make([]note, len(events))
	for i, on := range events {
		notes[i] = note{on: on, said: said(on)}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.say(notes...)
}

func said(on engine.Event) string {
	if on.Say == nil {
		return ""
	}
	data, err := json.Marshal(struct {
		Object string          `json:"object"`
		ID     int64           `json:"id"`
		Say    json.RawMessage `json:"say"`
	}{on.Object, on.ID, on.Say})
	if err != nil {
		panic(err)
	}
	return frame("said", on.At, string(data))
}

func frame(event string, at int64, data string) string {
	out := "data: " + data + "\n\n"
	if event != "" {
		out = "event: " + event + "\n" + out
	}
	if at != 0 {
		out = "id: " + strconv.FormatInt(at, 10) + "\n" + out
	}
	return out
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

// fewer is the same told once each, and of much at once only what kind of thing changed; then what has its own words, all of
// it and as it came: a page that has heard one of those has heard all before it.
func fewer(notes []note) []note {
	var words, plain []note
	changed := 0
	for _, n := range notes {
		if n.said != "" {
			words = append(words, n)
			continue
		}
		if plain = append(plain, n); n.word == "" {
			changed++
		}
	}
	for i, n := range plain {
		if changed > 8 && n.word == "" && n.on.Object != "notification" && n.on.Object != "draft" {
			plain[i].on.ID = 0
		}
	}
	order := func(a, b note) int {
		return cmp.Or(strings.Compare(a.word, b.word), strings.Compare(a.on.Object, b.on.Object), cmp.Compare(a.on.ID, b.on.ID), cmp.Compare(named(a), named(b)))
	}
	slices.SortFunc(plain, order)
	once := plain[:0]
	for _, n := range plain {
		if last := len(once) - 1; last >= 0 && order(once[last], n) == 0 {
			if one, other := once[last].on.To, n.on.To; one != nil {
				once[last].on.To = func(person int64) bool { return one(person) || other(person) }
			}
			continue
		}
		once = append(once, n)
	}
	return append(once, words...)
}

// named is 1 where a note says itself who hears it.
func named(n note) int {
	if n.on.To == nil {
		return 0
	}
	return 1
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
		h.keep(notes)
		numbered := 0
		for _, n := range notes {
			if n.on.At != 0 {
				numbered++
			}
		}
		last := h.last()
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
			h.hand(theirs, viewer != nil, h.heard(viewer, notes), numbered, last)
		}
	}
}

func (h *Hub) keep(notes []note) {
	for _, n := range notes {
		if n.on.At != 0 || len(h.kept) > 0 {
			h.kept = append(h.kept, n)
		}
	}
	h.kept = h.kept[max(0, len(h.kept)-keptMost):]
}

func (h *Hub) standing() (string, error) {
	if h.rights == nil {
		return "", nil
	}
	return h.rights(h.stop)
}

func (h *Hub) heard(viewer *engine.Viewer, notes []note) (lines []string) {
	for _, n := range notes {
		switch {
		case viewer == nil || !h.hears(viewer, n.on):
		case n.said != "":
			lines = append(lines, n.said)
		case n.word != "":
			lines = append(lines, frame("", 0, fmt.Sprint(n.word, " ", n.on.ID)))
		case n.on.ID != 0:
			lines = append(lines, frame("", 0, fmt.Sprint(n.on.Object, " ", n.on.ID)))
		default:
			lines = append(lines, frame("", 0, n.on.Object))
		}
	}
	return lines
}

func (h *Hub) hears(v *engine.Viewer, on engine.Event) bool {
	if on.To != nil {
		return v.Self() != 0 && on.To(v.Self())
	}
	return h.sees(h.stop, v, on)
}

// hand gives pages what they hear of. One that is nobody's any more, or too far behind, has its stream ended: it opens it
// again and reads everything. One that hears little of what is numbered is told now and then how far it has come, or what it
// heard last would be kept no more when it is cut off.
func (h *Hub) hand(pages []*page, still bool, lines []string, numbered int, last string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	given := slices.ContainsFunc(lines, func(line string) bool { return strings.HasPrefix(line, "id: ") })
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
		if p.quiet += numbered; given {
			p.quiet = 0
		} else if p.quiet > keptMost/2 && len(p.out) < cap(p.out) {
			p.out <- last
			p.quiet = 0
		}
	}
}

// Due has the pages ask for the work that falls due then, one after another: once the first has seen to it, they hear when
// the next does.
func (h *Hub) Due(in time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	due := time.Now().Add(in)
	if due.Sub(h.due).Abs() < time.Second {
		return
	}
	h.due = due
	turn := 0
	for p := range h.pages {
		if len(p.out) < cap(p.out) {
			p.out <- h.asks(turn)
		}
		turn++
	}
}

func (h *Hub) asks(turn int) string {
	wait := max(0, time.Until(h.due)) + min(time.Duration(turn)*apart, time.Minute)
	return frame("due", 0, strconv.FormatInt(wait.Milliseconds(), 10))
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
	asked := r.URL.Query()
	mine := &page{r: r.WithContext(context.WithoutCancel(r.Context())), out: make(chan string, behindMost), person: viewer.ID, called: viewer.Name, name: asked.Get("page"), on: map[spot]string{},
		whose: fmt.Sprint(viewer.ID, " ", viewer.Through, " ", viewer.Machine, " ", asked.Get("as_role"))}
	if viewer.ID == 0 {
		mine.whose = fmt.Sprintf("%p", mine)
	}
	comes := !h.listening(viewer.ID)
	missed, first, open := h.opens(mine, cmp.Or(r.Header.Get("Last-Event-ID"), asked.Get("since")))
	if !open {
		http.Error(w, i18n.T("live.most", "You have {n} pages open, the most that hear of changes by themselves. Close some.", "n", pagesMost).String(), http.StatusTooManyRequests)
		return
	}
	defer h.ends(mine)
	if comes {
		h.visits(viewer, true)
	}
	defer h.visits(viewer, false)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	rc := http.NewResponseController(w)
	for msg := ":\n\n" + strings.Join(h.heard(viewer, fewer(missed)), "") + first; ; {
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
			msg = what
		case <-time.After(25 * time.Second):
			msg = ":\n\n"
		case <-r.Context().Done():
			return
		case <-h.stop.Done():
			return
		}
	}
}

// opens has a page hear from here on: what it missed since the last it heard, where that is still kept, and where it stands.
func (h *Hub) opens(p *page, since string) (missed []note, first string, open bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	held := 0
	for other := range h.pages {
		if other.person == p.person {
			held++
		}
	}
	if p.person != 0 && held >= pagesMost {
		return nil, "", false
	}
	h.pages[p] = true
	if since != "" {
		if at := lastOf(h.kept, func(n note) bool { return n.on.At != 0 && strconv.FormatInt(n.on.At, 10) == since }); at < 0 {
			first = frame("missed", 0, since)
		} else {
			missed = slices.Clone(h.kept[at+1:])
		}
	}
	first += h.last()
	if !h.due.IsZero() {
		first += h.asks(len(h.pages))
	}
	return missed, first, true
}

// last says the number of what was told last.
func (h *Hub) last() string {
	at := lastOf(h.kept, func(n note) bool { return n.on.At != 0 })
	if at < 0 {
		return ""
	}
	return frame("at", h.kept[at].on.At, strconv.FormatInt(h.kept[at].on.At, 10))
}

func lastOf(notes []note, is func(note) bool) int {
	for i, n := range slices.Backward(notes) {
		if is(n) {
			return i
		}
	}
	return -1
}

func (h *Hub) ends(p *page) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.pages, p)
	for on := range p.on {
		h.say(presence(on))
	}
}

func presence(on spot) note {
	return note{on: engine.Event{Object: on.object, ID: on.id}, word: "presence"}
}

// Arrive says what a page of theirs has open, by the name it opened its stream with. It is so until the page leaves it or its
// stream ends.
func (h *Hub) Arrive(on engine.Event, person int64, page, typing string) {
	at := spot{on.Object, on.ID}
	h.mu.Lock()
	defer h.mu.Unlock()
	for p := range h.pages {
		if was, there := p.on[at]; p.person == person && p.name == page && (!there || was != typing) {
			p.on[at] = typing
			h.say(presence(at))
		}
	}
}

func (h *Hub) Leave(on engine.Event, person int64, page string) {
	at := spot{on.Object, on.ID}
	h.mu.Lock()
	defer h.mu.Unlock()
	for p := range h.pages {
		if _, there := p.on[at]; there && p.person == person && p.name == page {
			delete(p.on, at)
			h.say(presence(at))
		}
	}
}

func (h *Hub) Present(on engine.Event, me int64) []Present {
	h.mu.Lock()
	defer h.mu.Unlock()
	found := map[int64]Present{}
	for p := range h.pages {
		typing, there := p.on[spot{on.Object, on.ID}]
		if there && p.person != me && (typing != "" || found[p.person].ID == 0) {
			found[p.person] = Present{ID: p.person, Name: p.called, Typing: typing}
		}
	}
	all := slices.AppendSeq([]Present{}, maps.Values(found))
	slices.SortFunc(all, func(a, b Present) int { return strings.Compare(a.Name, b.Name) })
	return all
}

func (h *Hub) listening(person int64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	for p := range h.pages {
		if p.person == person {
			return true
		}
	}
	return false
}
