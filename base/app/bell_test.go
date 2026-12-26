package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/llocal-app/crm/base/engine"

	"llocal.app/kit/identity"
)

// What is new in somebody's bell, or read there, is said to llocal for their other apps, and is in words for those. An app that
// rings for its people tells the others whom it rang for.
func TestTheBellAcrossApps(t *testing.T) {
	heard := make(chan string, 20)
	llocal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/links" {
			fmt.Fprint(w, `[{"slug": "yard", "name": "Yard", "address": "https://yard.example"}, {"slug": "loft", "name": "Loft", "address": "https://loft.example"}]`)
			return
		}
		var in struct {
			People []string
			Slug   string
			Tool   string
			Args   any
			For    string
		}
		json.NewDecoder(r.Body).Decode(&in)
		if said, _ := json.Marshal(in.Args); r.URL.Path == "/rang" {
			heard <- fmt.Sprint("rang ", in.People)
		} else {
			heard <- fmt.Sprint(in.Slug, " ", in.Tool, " ", string(said), map[bool]string{true: "", false: " as them"}[in.For == ""])
		}
		fmt.Fprint(w, `{"text": "{}"}`)
	}))
	defer llocal.Close()
	t.Setenv("LLOCAL_LINK", llocal.URL)
	h := newHarbor(t, func(*engine.Engine) {}, func(a *App) {
		a.Carries(func(_ context.Context, people []int64) ([]int64, error) { return people[:1], nil })
	})
	hears := func(what string, want ...string) {
		t.Helper()
		for _, one := range want {
			select {
			case got := <-heard:
				if got != one {
					t.Errorf("%s: llocal hears %s, want %s", what, got, one)
				}
			case <-time.After(10 * time.Second):
				t.Fatalf("%s: llocal never hears %s", what, one)
			}
		}
	}
	h.ask(ada, "POST", "/api/records/boat", map[string]any{"values": map[string]any{"name": "Tern", "owner_id": 2}})
	hears("Bo is given a boat", "rang [b]")
	bell := func() string {
		_, said := h.try(bo, "", "GET", "/api/bell", nil, nil)
		var is struct {
			Count   int
			Notices []struct {
				ID                   int64
				Address, Title, Line string
				Read                 bool
			}
		}
		if err := json.Unmarshal([]byte(said), &is); err != nil {
			t.Fatal(said)
		}
		return fmt.Sprint(is.Count, is.Notices)
	}
	if got := bell(); got != "1 [{1 https://harbor.example.llocal.app/o/boat/1 Ada gave you Tern  false}]" {
		t.Errorf("Bo's bell, in another app: %s", got)
	}
	h.ask(bo, "POST", "/api/notifications/1/read", nil)
	if hears("Bo reads it", "rang [b]"); !strings.HasPrefix(bell(), "0 ") {
		t.Errorf("once it is read: %s", bell())
	}
	h.ask(bo, "POST", "/api/linked/read", map[string]any{"app": "yard", "id": 7})
	hears("Bo reads one of the yard's", `yard mark_read {"id":7} as them`)
	h.ask(bo, "POST", "/api/linked/say", map[string]any{"address": "https://loft.example/c/3", "body": "All aboard"})
	hears("Bo writes in the loft", `loft post_message {"address":"https://loft.example/c/3","body":"All aboard"} as them`)

	soon := time.Now().Add(time.Minute).Unix()
	rung := map[string]string{identity.Header: "", identity.ScheduleHeader: identity.SignSchedule("k", h.key, identity.Schedule{Audience: "harbor.example.llocal.app", Path: identity.RangPath, Expires: soon})}
	if status, said := h.try(bo, "", "POST", identity.RangPath, rung, map[string]any{"people": []string{"b", "c", "nobody"}}); status != http.StatusNoContent {
		t.Fatalf("llocal rings here: %d %s", status, said)
	}
	hears("one of the two is rung for", `yard carry_notices {"on":true,"people":["b"]}`, `loft carry_notices {"on":true,"people":["b"]}`)
}
