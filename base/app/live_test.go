package app

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/llocal-app/crm/base/engine"
)

type slowPage struct {
	*httptest.ResponseRecorder
	writes  int
	release chan struct{}
}

func (p *slowPage) Write(b []byte) (int, error) {
	if p.writes++; p.writes > 1 {
		<-p.release
	}
	return p.ResponseRecorder.Write(b)
}

func (p *slowPage) WriteString(s string) (int, error) { return p.Write([]byte(s)) }

// told waits until the hub has told all it has to.
func told(h *Hub) {
	for telling := true; telling; {
		time.Sleep(time.Millisecond)
		h.mu.Lock()
		telling = h.telling
		h.mu.Unlock()
	}
}

func opened(h *Hub, r *http.Request, v *engine.Viewer) *page {
	p := &page{r: r, out: make(chan string, behindMost), person: v.ID, called: v.Name, whose: fmt.Sprint(v.ID), on: map[spot]string{}}
	h.opens(p, "")
	return p
}

func (p *page) heard() (all []string) {
	for len(p.out) > 0 {
		all = append(all, strings.TrimSuffix(strings.TrimPrefix(<-p.out, "data: "), "\n\n"))
	}
	return
}

func by(name string) *http.Request {
	r := httptest.NewRequest("GET", "/api/events", nil)
	r.Header.Set("Accept", "text/event-stream")
	r.Header.Set("By", name)
	return r
}

func everyone(*http.Request) (*engine.Viewer, error) { return &engine.Viewer{}, nil }

func TestAPageThatFallsBehindStartsAgain(t *testing.T) {
	h := newHub(everyone, func(context.Context, *engine.Viewer, engine.Event) bool { return true })
	r := httptest.NewRequest(http.MethodGet, "/api/events", nil)
	r.Header.Set("Accept", "text/event-stream")
	page := &slowPage{ResponseRecorder: httptest.NewRecorder(), release: make(chan struct{})}
	done := make(chan struct{})
	go func() {
		h.serve(page, r)
		close(done)
	}()
	for open := 0; open == 0; {
		time.Sleep(time.Millisecond)
		h.mu.Lock()
		open = len(h.pages)
		h.mu.Unlock()
	}
	for i := range behindMost + 4 {
		h.publish(engine.Event{Object: "account", ID: int64(i)})
		told(h)
	}
	close(page.release)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a page that missed an event still has its stream: it would never read again")
	}
	if len(h.pages) != 0 {
		t.Error("the hub still sends to a page whose stream ended")
	}
}

func TestAPageHearsOnlyWhatItsPersonMayRead(t *testing.T) {
	ben, cy := &engine.Viewer{ID: 2}, &engine.Viewer{ID: 3}
	h := newHub(func(r *http.Request) (*engine.Viewer, error) {
		return map[string]*engine.Viewer{"ben": ben, "cy": cy}[r.Header.Get("By")], nil
	}, func(_ context.Context, v *engine.Viewer, e engine.Event) bool {
		if e.Object == "notification" {
			return e.ID == 0 || e.ID == v.ID
		}
		return v == cy || e.Object != "opportunity"
	})
	bens, cys := opened(h, by("ben"), ben), opened(h, by("cy"), cy)
	h.publish(engine.Event{Object: "opportunity", ID: 1003}, engine.Event{Object: "account", ID: 1002}, engine.Event{Object: "opportunity", ID: 1003})
	told(h)
	var many []engine.Event
	for i := range 40 {
		many = append(many, engine.Event{Object: "opportunity", ID: int64(i)}, engine.Event{Object: "task", ID: int64(i)})
	}
	h.publish(append(many, engine.Event{Object: "notification", ID: cy.ID})...)
	told(h)
	if got := bens.heard(); len(got) != 2 || got[0] != "account 1002" || got[1] != "task" {
		t.Errorf("Ben, who may not read opportunities, heard %q", got)
	}
	if got := cys.heard(); len(got) != 5 || got[0] != "account 1002" || got[1] != "opportunity 1003" || got[2] != "notification 3" || got[3] != "opportunity" || got[4] != "task" {
		t.Errorf("Cy heard %q", got)
	}
}

var theCase = engine.Event{Object: "case", ID: 1042}

func TestPresenceIsAPagesOpenStream(t *testing.T) {
	ana, sue := &engine.Viewer{ID: 1, Name: "Ana"}, &engine.Viewer{ID: 2, Name: "Sue"}
	h := newHub(func(r *http.Request) (*engine.Viewer, error) {
		return map[string]*engine.Viewer{"sue": sue, "ana": ana}[r.Header.Get("By")], nil
	}, func(context.Context, *engine.Viewer, engine.Event) bool { return true })
	anas, desk, phone := opened(h, by("ana"), ana), opened(h, by("sue"), sue), opened(h, by("sue"), sue)
	desk.name, phone.name = "desk", "phone"
	seen := func() string {
		told(h)
		return fmt.Sprint(h.Present(theCase, ana.ID), len(anas.heard()) > 0)
	}
	for _, step := range []struct {
		what string
		do   func()
		want string
	}{
		{"a page with no stream is not there", func() { h.Arrive(theCase, sue.ID, "shut", "note") }, "[] false"},
		{"Sue has the case open at her desk", func() { h.Arrive(theCase, sue.ID, "desk", "") }, "[{2 Sue }] true"},
		{"saying so again tells nobody", func() { h.Arrive(theCase, sue.ID, "desk", "") }, "[{2 Sue }] false"},
		{"on her phone too, where she writes", func() { h.Arrive(theCase, sue.ID, "phone", "note") }, "[{2 Sue note}] true"},
		{"her desk's stream ends", func() { h.ends(desk) }, "[{2 Sue note}] true"},
		{"another's page can't take her off", func() { h.Leave(theCase, ana.ID, "phone") }, "[{2 Sue note}] false"},
		{"her phone leaves it", func() { h.Leave(theCase, sue.ID, "phone") }, "[] true"},
		{"and its stream ends", func() { h.ends(phone) }, "[] false"},
	} {
		if step.do(); seen() != step.want {
			step.do()
			t.Errorf("%s: Ana sees %v, not %s", step.what, h.Present(theCase, ana.ID), step.want)
		}
	}
}

// However many pages are open, whose they are is asked once a person, and again only once somebody's rights change.
func TestManyPagesAreAskedOnce(t *testing.T) {
	asked, seen, rights := map[string]int{}, 0, "at first"
	gone := map[string]bool{}
	h := newHub(func(r *http.Request) (*engine.Viewer, error) {
		who := r.Header.Get("By")
		if asked[who]++; gone[who] {
			return nil, nil
		}
		return &engine.Viewer{ID: map[string]int64{"ana": 1, "sue": 2}[who]}, nil
	}, func(context.Context, *engine.Viewer, engine.Event) bool { seen++; return true })
	h.rights = func(context.Context) (string, error) { return rights, nil }
	stop := make(chan struct{})
	defer close(stop)
	open := func(who string) (code int) {
		w, was := httptest.NewRecorder(), pagesOf(h, who)
		done := make(chan struct{})
		ctx, leave := context.WithCancel(context.Background())
		go func() { h.serve(w, by(who).WithContext(ctx)); close(done) }()
		go func() { <-stop; leave() }()
		for ; pagesOf(h, who) == was; time.Sleep(time.Millisecond) {
			select {
			case <-done:
				return w.Code
			default:
			}
		}
		return http.StatusOK
	}
	for n := range pagesMost + 1 {
		if code := open("ana"); (code != http.StatusOK) != (n == pagesMost) {
			t.Fatalf("Ana's page %d is answered %d", n+1, code)
		}
	}
	open("sue")
	clear(asked)
	seen = 0
	for i := range 5 {
		h.publish(engine.Event{Object: "account", ID: int64(i)})
		told(h)
	}
	if asked["ana"] != 1 || asked["sue"] != 1 || seen != 10 {
		t.Errorf("five changes asked whose the pages are %v times, and what they may read %d times", asked, seen)
	}
	rights, gone["ana"] = "Ana is gone", true
	h.publish(engine.Event{Object: "account", ID: 9})
	told(h)
	if pagesOf(h, "ana") != 0 || pagesOf(h, "sue") != 1 {
		t.Errorf("once Ana is gone %d pages of Ana's hear, and %d of Sue's", pagesOf(h, "ana"), pagesOf(h, "sue"))
	}
}

func pagesOf(h *Hub, who string) (n int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for p := range h.pages {
		if p.r.Header.Get("By") == who {
			n++
		}
	}
	return n
}

type listener struct {
	in   *bufio.Scanner
	last string
	shut func()
}

func listens(resp *http.Response, since string) *listener {
	l := &listener{in: bufio.NewScanner(resp.Body), last: since}
	l.in.Buffer(nil, 1<<20)
	return l
}

func listen(t testing.TB, client *http.Client, address, who, since string) *listener {
	ctx, shut := context.WithCancel(context.Background())
	r, _ := http.NewRequestWithContext(ctx, "GET", address, nil)
	r.Header = by(who).Header
	if since != "" {
		r.Header.Set("Last-Event-ID", since)
	}
	resp, err := client.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	l := listens(resp, since)
	l.shut = func() { shut(); resp.Body.Close() }
	t.Cleanup(l.shut)
	return l
}

// next is the next event as a browser takes it: one without data sets the last id and is no event.
func (l *listener) next() (event, data string) {
	for l.in.Scan() {
		field, value, _ := strings.Cut(l.in.Text(), ": ")
		switch field {
		case "id":
			l.last = value
		case "event":
			event = value
		case "data":
			data = value
		case "":
			if data != "" {
				return event, data
			}
		}
	}
	return "", ""
}

// A page that is cut off again and again, while more is said, hears each thing said once.
func TestAPageCutOffMissesAndDoublesNothing(t *testing.T) {
	const all = 900
	h := newHub(everyone, func(context.Context, *engine.Viewer, engine.Event) bool { return true })
	h.who = func(*http.Request) (*engine.Viewer, error) { return &engine.Viewer{ID: 1}, nil }
	// As the question to the database does, it leaves room for a page to open between what is said and what is told.
	h.rights = func(context.Context) (string, error) { time.Sleep(time.Millisecond); return "as before", nil }
	at := httptest.NewServer(http.HandlerFunc(h.serve))
	t.Cleanup(at.Close)
	say := func(n int64) engine.Event {
		return engine.Event{Object: "talk", ID: 7, Say: fmt.Appendf(nil, "%d", n), To: func(p int64) bool { return p == 1 }, At: n}
	}
	h.publish(say(1))
	told(h)
	go func() {
		for n := int64(2); n <= all; n++ {
			h.publish(say(n), engine.Event{Object: "account", ID: n}, engine.Event{Object: "talk", Say: []byte(`"typing"`), To: func(int64) bool { return true }})
			if n%50 == 0 {
				told(h)
			}
		}
	}()
	for heard, last, cuts := int64(1), "1", 0; heard < all; cuts++ {
		l := listen(t, at.Client(), at.URL, "ana", last)
		for range 40 + cuts*7%50 {
			event, data := l.next()
			if event == "missed" {
				t.Fatalf("after %s the page is told to read everything", l.last)
			}
			if event != "said" || strings.Contains(data, "typing") {
				continue
			}
			if heard++; data != fmt.Sprintf(`{"object":"talk","id":7,"say":%d}`, heard) || l.last != fmt.Sprint(heard) {
				t.Fatalf("after %d cuts the page heard %s as %s, where %d comes next", cuts, data, l.last, heard)
			}
			if heard == all {
				break
			}
		}
		last = l.last
		l.shut()
	}
	for n := int64(all + 1); n < all+2*keptMost; n += 100 {
		var many []engine.Event
		for i := range int64(100) {
			many = append(many, say(n+i))
		}
		h.publish(many...)
		told(h)
	}
	l := listen(t, at.Client(), at.URL, "ana", fmt.Sprint(all))
	if event, data := l.next(); event != "missed" || data != fmt.Sprint(all) {
		t.Errorf("a page away longer than what is kept hears %s %s", event, data)
	}
	if event, data := l.next(); event != "at" || l.last != data {
		t.Errorf("and then where it stands: %s %s, %s", event, data, l.last)
	}
}

func TestWhatIsSaidIsHeardByWhomTheAppSays(t *testing.T) {
	people := map[string]*engine.Viewer{"ana": {ID: 1}, "sue": {ID: 2}, "a key of Ana's": {ID: 1, Machine: "key"}, "an admin seeing as Ana": {ID: 1, AsRole: true}}
	h := newHub(func(r *http.Request) (*engine.Viewer, error) { return people[r.Header.Get("By")], nil }, func(context.Context, *engine.Viewer, engine.Event) bool {
		t.Error("the database was asked")
		return true
	})
	pages := map[string]*page{}
	for who, v := range people {
		pages[who] = opened(h, by(who), v)
		pages[who].whose = who
	}
	h.publish(engine.Event{Object: "talk", ID: 7, Say: []byte("{\n \"text\": \"Hi\"}"), To: func(p int64) bool { return p == 1 }, At: 5})
	told(h)
	for who, p := range pages {
		if got, want := p.heard(), map[bool]string{true: "[id: 5\nevent: said\ndata: {\"object\":\"talk\",\"id\":7,\"say\":{\"text\":\"Hi\"}}]", false: "[]"}[who == "ana"]; fmt.Sprint(got) != want {
			t.Errorf("%s heard %q", who, got)
		}
	}
}

// Of much at once only the kind is told, to everyone whom any of it was for and to nobody else.
func TestMuchAtOnceIsToldToAllItWasFor(t *testing.T) {
	var all []note
	for i := range int64(20) {
		all = append(all, note{on: engine.Event{Object: "talk", ID: i + 1, To: func(p int64) bool { return p == i%2+1 }}})
	}
	all = append(all, note{on: engine.Event{Object: "talk", ID: 30}})
	h := newHub(nil, func(_ context.Context, v *engine.Viewer, _ engine.Event) bool { return v.ID == 4 })
	told := fewer(all)
	for person, want := range map[int64]string{1: "[data: talk\n\n]", 2: "[data: talk\n\n]", 3: "[]", 4: "[data: talk\n\n]"} {
		if got := h.heard(&engine.Viewer{ID: person}, told); fmt.Sprint(got) != want {
			t.Errorf("%d heard %q", person, got)
		}
	}
}

// Whoever hears little of much that is said is told now and then where the stream stands, and misses nothing by a cut.
func TestAQuietPageKeepsItsPlace(t *testing.T) {
	h := newHub(everyone, func(context.Context, *engine.Viewer, engine.Event) bool { return true })
	quiet := opened(h, by("ana"), &engine.Viewer{ID: 1})
	h.who = func(*http.Request) (*engine.Viewer, error) { return &engine.Viewer{ID: 1}, nil }
	since := ""
	for n := int64(1); n < 3*keptMost; n++ {
		h.publish(engine.Event{Object: "talk", Say: []byte("1"), To: func(p int64) bool { return p == 2 }, At: n})
		if n%100 == 0 {
			told(h)
			for _, line := range quiet.heard() {
				since = strings.TrimPrefix(strings.Split(line, "\n")[0], "id: ")
			}
		}
	}
	told(h)
	if missed, first, _ := h.opens(&page{person: 1}, since); strings.Contains(first, "missed") || len(missed) == 0 || since == "" {
		t.Errorf("cut off after %q it is told %q", since, first)
	}
}

func TestOnePageAfterAnotherAsksForWhatIsDue(t *testing.T) {
	h := newHub(everyone, func(context.Context, *engine.Viewer, engine.Event) bool { return true })
	waits := map[string]bool{}
	pages := []*page{opened(h, by("ana"), &engine.Viewer{ID: 1}), opened(h, by("sue"), &engine.Viewer{ID: 2})}
	h.Due(-time.Minute)
	for _, p := range pages {
		waits[strings.Join(p.heard(), "|")] = true
	}
	if _, first, _ := h.opens(&page{person: 3}, ""); !waits["event: due\ndata: 0"] || !waits["event: due\ndata: 2000"] || first != "event: due\ndata: 6000\n\n" {
		t.Errorf("work is overdue, and the pages wait %v, one that opens now %q", waits, first)
	}
}
