package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"llocal.app/kit/identity"
)

// streamPage is an open page's stream, each write a line it hears.
type streamPage struct {
	header http.Header
	heard  chan string
}

func (p *streamPage) Header() http.Header { return p.header }
func (p *streamPage) WriteHeader(int)     {}
func (p *streamPage) Flush()              {}
func (p *streamPage) Write(b []byte) (int, error) {
	p.heard <- string(b)
	return len(b), nil
}

// A stream opened before someone's access changed hears only what they may read now: once
// they leave the team a record is with, nothing of it, and once they are gone, nothing at all.
func TestAStreamFollowsAccessAsItChanges(t *testing.T) {
	c := start(t)
	c.roster(ana, rep, cy)
	var sales float64
	c.DB.QueryRow(`SELECT id FROM _group WHERE name = 'Sales'`).Scan(&sales)
	if status, said, _ := c.ask(ana, "PATCH", fmt.Sprintf("/api/setup/access/teams/%.0f", sales), map[string]any{"objects": []string{"opportunity"}}); status != 204 {
		t.Fatal(said)
	}
	deal := c.get(ana, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "The team's", "close_date": "2027-01-31", "owner_id": nil, "owner_team_id": sales}})
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme"}})

	r := httptest.NewRequest("GET", "/api/events", nil)
	r.Header.Set("Accept", "text/event-stream")
	r.Header.Set(identity.Header, identity.Sign("k", c.key, identity.Claims{Subject: rep.ID, Audience: "crm.example.llocal.app",
		Expires: time.Now().Add(time.Minute).Unix(), Name: rep.Name, Email: rep.Email, Groups: rep.Groups, Roles: rep.Roles}))
	ctx, stop := context.WithCancel(r.Context())
	defer stop()
	page := &streamPage{header: http.Header{}, heard: make(chan string, 64)}
	done := make(chan struct{})
	go func() {
		c.ServeHTTP(page, r.WithContext(ctx))
		close(done)
	}()
	<-page.heard
	hears := func(what string) bool {
		for {
			select {
			case line := <-page.heard:
				if strings.Contains(line, what) {
					return true
				}
			case <-time.After(300 * time.Millisecond):
				return false
			}
		}
	}
	change := func(object string, id any) {
		c.get(ana, "PATCH", fmt.Sprintf("/api/records/%s/%.0f", object, id), map[string]any{"values": map[string]any{"description": time.Now().String()}})
	}
	theDeal := fmt.Sprintf("opportunity %.0f", deal["id"])
	if change("opportunity", deal["id"]); !hears(theDeal) {
		t.Fatal("Bo, in the team the deal is with, is not told it changed")
	}
	c.roster(ana, signed{ID: rep.ID, Name: rep.Name, Email: rep.Email, Roles: rep.Roles}, cy)
	if change("opportunity", deal["id"]); hears(theDeal) {
		t.Error("Bo, out of the team, is still told the team's deal changed")
	}
	c.roster(ana, cy)
	change("account", acme["id"])
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Error("Bo, gone, still has a stream of what changes")
	}
}
