package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/llocal-app/crm/base/engine"
)

// slowPage is a page whose connection stalls after the stream's first line.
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

// WriteString stalls as Write does: io.WriteString would otherwise take the recorder's own,
// and the page would never fall behind.
func (p *slowPage) WriteString(s string) (int, error) { return p.Write([]byte(s)) }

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

// A page hears of a change only if its person may read what changed, and a write that
// changed many records is one message for each object.
func TestAPageHearsOnlyWhatItsPersonMayRead(t *testing.T) {
	ben, cy := &engine.Viewer{ID: 2}, &engine.Viewer{ID: 3}
	bensRequest, cysRequest := httptest.NewRequest("GET", "/api/events", nil), httptest.NewRequest("GET", "/api/events", nil)
	h := newHub(func(r *http.Request) (*engine.Viewer, error) {
		return map[*http.Request]*engine.Viewer{bensRequest: ben, cysRequest: cy}[r], nil
	}, func(_ context.Context, v *engine.Viewer, e engine.Event) bool {
		if e.Object == "notification" {
			return e.ID == 0 || e.ID == v.ID
		}
		return v == cy || e.Object != "opportunity"
	})
	bens, cys := make(chan string, 16), make(chan string, 16)
	h.pages[bens], h.pages[cys] = bensRequest, cysRequest
	h.publish(engine.Event{Object: "opportunity", ID: 1003}, engine.Event{Object: "account", ID: 1002}, engine.Event{Object: "opportunity", ID: 1003})
	var many []engine.Event
	for i := range 40 {
		many = append(many, engine.Event{Object: "opportunity", ID: int64(i)}, engine.Event{Object: "task", ID: int64(i)})
	}
	h.publish(append(many, engine.Event{Object: "notification", ID: cy.ID})...)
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

// Who has a case open is told to those who may read it, and someone is gone from it the
// moment their last page's stream closes.
func TestPresenceEndsWithTheStream(t *testing.T) {
	ana, sue := &engine.Viewer{ID: 1, Name: "Ana"}, &engine.Viewer{ID: 2, Name: "Sue"}
	ctx, leave := context.WithCancel(context.Background())
	suesStream, anasPage := httptest.NewRequest("GET", "/api/events", nil).WithContext(ctx), httptest.NewRequest("GET", "/api/events", nil)
	suesStream.Header.Set("Accept", "text/event-stream")
	h := newHub(func(r *http.Request) (*engine.Viewer, error) {
		return map[*http.Request]*engine.Viewer{suesStream: sue, anasPage: ana}[r], nil
	}, func(context.Context, *engine.Viewer, engine.Event) bool { return true })
	anas := make(chan string, 16)
	h.pages[anas] = anasPage
	done := make(chan struct{})
	go func() {
		h.serve(httptest.NewRecorder(), suesStream)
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

// A page's last word that it is on a case can arrive after its stream has closed: a tab shut as
// it said so. Nobody is listening for that person any more, so they do not stay on the case.
func TestPresenceWithNoStreamDoesNotLinger(t *testing.T) {
	was := unheard
	unheard = 20 * time.Millisecond
	defer func() { unheard = was }()
	ana, sue := &engine.Viewer{ID: 1, Name: "Ana"}, &engine.Viewer{ID: 2, Name: "Sue"}
	anasPage := httptest.NewRequest("GET", "/api/events", nil)
	h := newHub(func(r *http.Request) (*engine.Viewer, error) {
		return map[*http.Request]*engine.Viewer{anasPage: ana}[r], nil
	}, func(context.Context, *engine.Viewer, engine.Event) bool { return true })
	anas := make(chan string, 16)
	h.pages[anas] = anasPage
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
	// Ana's own page is open: she stays.
	h.Arrive(theCase, ana, "")
	time.Sleep(3 * unheard)
	if got := h.Present(theCase, sue.ID); len(got) != 1 {
		t.Errorf("Ana, whose page is open, is gone from the case: %v", got)
	}
}
