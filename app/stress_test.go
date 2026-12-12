package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// syncBuffer is the server's log, written by many requests at once.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// Reads and writes together, through the real handlers, as a busy team makes them: notes,
// calls with their tasks, tasks done, stages moved with followers told, tags, files, the bell
// read, due work done, beside timelines, lists, searches, bells and calendars being read; a
// third of them cut off midway, as a page that navigates away cuts them off. No answer that
// is not cut off may fail, a record just made is always read back, and the server's log may
// never say the database was locked. CRM_STRESS sets how long (3s unless set, like
// CRM_STRESS=1m).
func TestReadsAndWritesTogether(t *testing.T) {
	c := start(t)
	c.roster(ana, rep, cy, dee)
	logged := &syncBuffer{}
	log.SetOutput(logged)
	defer log.SetOutput(os.Stderr)
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme"}})
	dana := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Reyes", "email": "dana@acme.example", "account_id": acme["id"]}})
	var deals []float64
	for i := range 5 {
		deal := c.get(rep, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": fmt.Sprint("Deal ", i), "close_date": "2027-01-31", "account_id": acme["id"]}})
		deals = append(deals, deal["id"].(float64))
		c.get(ana, "POST", fmt.Sprintf("/api/records/opportunity/%.0f/follow", deal["id"]), nil)
		c.get(dee, "POST", fmt.Sprintf("/api/records/opportunity/%.0f/follow", deal["id"]), nil)
	}
	budget := 3 * time.Second
	if d, err := time.ParseDuration(os.Getenv("CRM_STRESS")); err == nil {
		budget = d
	}
	stages := []string{"Prospecting", "Qualification", "Needs Analysis", "Proposal/Price Quote"}
	type ask struct {
		who          signed
		method, path string
		body         any
		raw          []byte
	}
	writes := func(rng *rand.Rand) ask {
		deal := deals[rng.Intn(len(deals))]
		on := fmt.Sprintf("/api/records/opportunity/%.0f", deal)
		switch rng.Intn(9) {
		case 0:
			return ask{rep, "POST", on + "/activities", map[string]any{"kind": "note", "body": "busy", "mentions": []any{1}}, nil}
		case 1:
			return ask{rep, "POST", on + "/activities", map[string]any{"kind": "call", "who": []any{dana["id"]}, "body": "called", "task": map[string]any{"subject": "Again", "due_date": "2026-12-09"}}, nil}
		case 2:
			return ask{rep, "PATCH", on, map[string]any{"values": map[string]any{"stage_id": stages[rng.Intn(len(stages))]}}, nil}
		case 3:
			return ask{rep, "POST", "/api/tasks", map[string]any{"subject": "Call", "what_id": deal, "due_date": "2026-12-05", "recurrence": "daily"}, nil}
		case 4:
			return ask{rep, "POST", on + "/tags", map[string]any{"name": fmt.Sprint("tag ", rng.Intn(5))}, nil}
		case 5:
			return ask{rep, "POST", on + fmt.Sprintf("/files?name=f%d.txt", rng.Intn(1000)), nil, []byte(fmt.Sprint("bytes ", rng.Intn(50)))}
		case 6:
			return ask{ana, "POST", "/api/notifications/read", nil, nil}
		case 7:
			return ask{ana, "POST", "/api/work", nil, nil}
		}
		return ask{dee, "POST", fmt.Sprintf("/api/records/account/%.0f/view", acme["id"]), nil, nil}
	}
	reads := func(rng *rand.Rand) ask {
		deal := deals[rng.Intn(len(deals))]
		who := []signed{ana, rep, cy, dee}[rng.Intn(4)]
		return ask{who, "GET", []string{
			fmt.Sprintf("/api/records/opportunity/%.0f/timeline", deal), fmt.Sprintf("/api/records/account/%.0f/timeline", acme["id"]),
			"/api/records/opportunity", "/api/search?q=deal", "/api/notifications", "/api/notifications/count", "/api/tasks?view=today",
			"/api/tasks?view=overdue&whose=team", "/api/calendar?view=month", fmt.Sprintf("/api/records/opportunity/%.0f", deal), "/api/catalog",
			fmt.Sprintf("/api/records/opportunity/%.0f/files", deal), "/api/records/opportunity?tag=tag+1",
		}[rng.Intn(13)], nil, nil}
	}
	var asked, completed atomic.Int64
	var failures syncBuffer
	var wg sync.WaitGroup
	until := time.Now().Add(budget)
	for n := range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rng := rand.New(rand.NewSource(int64(n)))
			for time.Now().Before(until) {
				a := reads(rng)
				if n%2 == 0 {
					a = writes(rng)
				}
				var status int
				var said string
				if rng.Intn(3) == 0 {
					var body io.Reader = bytes.NewReader(a.raw)
					if a.raw == nil {
						raw, _ := json.Marshal(a.body)
						body = bytes.NewReader(raw)
					}
					ctx, cancel := context.WithTimeout(context.Background(), time.Duration(rng.Intn(5000))*time.Microsecond)
					r := httptest.NewRequest(a.method, a.path, body).WithContext(ctx)
					c.sign(r, a.who)
					c.ServeHTTP(httptest.NewRecorder(), r)
					cancel()
					asked.Add(1)
					continue
				}
				if n%3 == 1 && rng.Intn(4) == 0 {
					var made struct{ ID int64 }
					_, said, _ := c.ask(rep, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Made"}})
					json.Unmarshal([]byte(said), &made)
					if s, again, _ := c.ask(dee, "GET", fmt.Sprintf("/api/records/account/%d", made.ID), nil); s != 200 {
						fmt.Fprintf(&failures, "the account just made (%s): %d %s\n", said, s, again)
					}
				}
				if a.raw != nil {
					w := c.upload(a.who, a.method, a.path, a.raw)
					status, said = w.Code, w.Body.String()
				} else {
					status, said, _ = c.ask(a.who, a.method, a.path, a.body)
				}
				asked.Add(1)
				if status >= 500 || strings.Contains(strings.ToLower(said), "locked") {
					fmt.Fprintf(&failures, "%s %s: %d %s\n", a.method, a.path, status, said)
				}
				// Now and then a task is done, which makes the next of a daily one.
				if n%4 == 0 && rng.Intn(5) == 0 {
					if s, body, _ := c.ask(rep, "GET", "/api/tasks?view=today&limit=1", nil); s == 200 && strings.Contains(body, `"id":`) {
						var id int64
						fmt.Sscanf(body[strings.Index(body, `"id":`)+5:], "%d", &id)
						if s, said, _ := c.ask(rep, "POST", fmt.Sprintf("/api/tasks/%d/complete", id), nil); s >= 500 {
							fmt.Fprintf(&failures, "complete %d: %d %s\n", id, s, said)
						}
						completed.Add(1)
					}
				}
			}
		}()
	}
	wg.Wait()
	t.Logf("%d asked in %s, %d tasks completed", asked.Load(), budget, completed.Load())
	if f := failures.String(); f != "" {
		t.Errorf("answers that failed:\n%.3000s", f)
	}
	if l := logged.String(); strings.Contains(strings.ToLower(l), "locked") || strings.Contains(l, "(5") {
		t.Errorf("the server's log:\n%.3000s", l)
	}
}
