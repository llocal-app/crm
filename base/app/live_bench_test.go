package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/llocal-app/crm/base/engine"
)

// From a post, through its write, to the last of 200 people's open pages, each a connection of its own:
// go test ./app -run '^$' -bench 200 -benchtime 300x
func BenchmarkSaidTo200Pages(b *testing.B) {
	const people = 200
	h := newHarbor(b, func(*engine.Engine) {}, func(a *App) {
		a.Post("/api/say", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
			var in struct{ Body string }
			if err := Sent(r, &in); err != nil {
				return nil, err
			}
			return nil, a.E.Write(r.Context(), v, func(w *engine.Work) error {
				var n int64
				if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO said (user_id, body) VALUES (?, ?) RETURNING id`, v.ID, in.Body).Scan(&n); err != nil {
					return err
				}
				say, _ := json.Marshal(map[string]any{"id": n, "by": v.ID, "body": in.Body})
				w.Events = append(w.Events, engine.Event{Object: "talk", ID: 7, Say: say, To: func(p int64) bool { return p > 100 }, At: n})
				return nil
			})
		}))
	})
	if _, err := h.DB.Exec(`CREATE TABLE said (id INTEGER PRIMARY KEY, user_id INTEGER NOT NULL, body TEXT NOT NULL) STRICT;
		WITH RECURSIVE n(i) AS (SELECT 101 UNION ALL SELECT i + 1 FROM n WHERE i < 300)
		INSERT INTO _user (id, llocal_id, name, email, is_owner) SELECT i, 'p' || i, 'Person ' || i, 'p' || i || '@harbor.example', 0 FROM n`); err != nil {
		b.Fatal(err)
	}
	at := httptest.NewServer(h)
	b.Cleanup(at.Close)
	client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: people}}
	ask := func(ctx context.Context, n int, method, path string, body string) *http.Response {
		r, _ := http.NewRequestWithContext(ctx, method, at.URL+path, strings.NewReader(body))
		who := fmt.Sprint("p", n)
		h.sign(r, person{who, "Person " + who, false, "viewer"}, "")
		r.Header.Set("Accept", "text/event-stream")
		resp, err := client.Do(r)
		if err != nil {
			b.Fatal(err)
		}
		return resp
	}
	ctx, shut := context.WithCancel(b.Context())
	b.Cleanup(shut)
	var all sync.WaitGroup
	for n := range people {
		l := listens(ask(ctx, 101+n, "GET", "/api/events", ""), "")
		go func() {
			for {
				switch event, _ := l.next(); event {
				case "said":
					all.Done()
				case "":
					return
				}
			}
		}()
	}
	body, _ := json.Marshal(map[string]string{"Body": strings.Repeat("Tern is ashore, and her keel is dry. ", 5)})
	took := make([]time.Duration, 0, b.N)
	for b.Loop() {
		all.Add(people)
		began := time.Now()
		if resp := ask(b.Context(), 150, "POST", "/api/say", string(body)); resp.StatusCode >= 300 {
			b.Fatal(resp.Status)
		} else {
			resp.Body.Close()
		}
		all.Wait()
		took = append(took, time.Since(began))
	}
	slices.Sort(took)
	b.ReportMetric(float64(took[len(took)/2].Microseconds())/1000, "ms-median")
	b.ReportMetric(float64(took[len(took)*99/100].Microseconds())/1000, "ms-p99")
	b.ReportMetric(float64(took[len(took)-1].Microseconds())/1000, "ms-worst")
}
