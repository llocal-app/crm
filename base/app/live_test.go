package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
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

func opened(h *Hub, r *http.Request, v *engine.Viewer) chan string {
	p := &page{r: r, out: make(chan string, 16), person: v.ID, whose: fmt.Sprint(v.ID)}
	h.opens(p)
	return p.out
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
	for i := range 20 {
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
	heard := func(page chan string) (all []string) {
		for len(page) > 0 {
			all = append(all, <-page)
		}
		return
	}
	if got := heard(bens); len(got) != 2 || got[0] != "account 1002" || got[1] != "task" {
		t.Errorf("Ben, who may not read opportunities, heard %q", got)
	}
	if got := heard(cys); len(got) != 5 || got[0] != "account 1002" || got[1] != "opportunity 1003" || got[2] != "notification 3" || got[3] != "opportunity" || got[4] != "task" {
		t.Errorf("Cy heard %q", got)
	}
}

var theCase = engine.Event{Object: "case", ID: 1042}

func TestPresenceEndsWithTheStream(t *testing.T) {
	ana, sue := &engine.Viewer{ID: 1, Name: "Ana"}, &engine.Viewer{ID: 2, Name: "Sue"}
	ctx, leave := context.WithCancel(context.Background())
	h := newHub(func(r *http.Request) (*engine.Viewer, error) {
		return map[string]*engine.Viewer{"sue": sue, "ana": ana}[r.Header.Get("By")], nil
	}, func(context.Context, *engine.Viewer, engine.Event) bool { return true })
	anas := opened(h, by("ana"), ana)
	done := make(chan struct{})
	go func() {
		h.serve(httptest.NewRecorder(), by("sue").WithContext(ctx))
		close(done)
	}()
	for open := 1; open < 2; {
		time.Sleep(time.Millisecond)
		h.mu.Lock()
		open = len(h.pages)
		h.mu.Unlock()
	}
	h.Arrive(theCase, sue, "note")
	if got := h.Present(theCase, ana.ID); len(got) != 1 || got[0].Typing != "note" || <-anas != "presence 1042" {
		t.Fatalf("Ana sees %v", got)
	}
	leave()
	<-done
	if got := h.Present(theCase, ana.ID); len(got) != 0 || <-anas != "presence 1042" {
		t.Errorf("Sue closed her page and is still on the case: %v", got)
	}
}

func TestPresenceWithNoStreamDoesNotLinger(t *testing.T) {
	was := unheard
	unheard = 20 * time.Millisecond
	defer func() { unheard = was }()
	ana, sue := &engine.Viewer{ID: 1, Name: "Ana"}, &engine.Viewer{ID: 2, Name: "Sue"}
	h := newHub(func(r *http.Request) (*engine.Viewer, error) {
		return map[string]*engine.Viewer{"ana": ana}[r.Header.Get("By")], nil
	}, func(context.Context, *engine.Viewer, engine.Event) bool { return true })
	anas := opened(h, by("ana"), ana)
	h.Arrive(theCase, sue, "")
	if got := h.Present(theCase, ana.ID); len(got) != 1 || <-anas != "presence 1042" {
		t.Fatalf("Sue said she is on the case, and Ana sees %v", got)
	}
	select {
	case <-anas:
	case <-time.After(5 * time.Second):
		t.Fatal("Sue, with no page open, is still on the case")
	}
	if got := h.Present(theCase, ana.ID); len(got) != 0 {
		t.Errorf("Ana still sees %v", got)
	}
	h.Arrive(theCase, ana, "")
	time.Sleep(3 * unheard)
	if got := h.Present(theCase, sue.ID); len(got) != 1 {
		t.Errorf("Ana, whose page is open, is gone from the case: %v", got)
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
