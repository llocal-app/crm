package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/llocal-app/crm/engine"
)

// Requests cut off midway, as a page that navigates away or a client that hangs up cuts them
// off, leave no connection held to an old snapshot: after each round, a
// record written through the handlers is read back through every pooled connection and
// through the handlers, and no write answers that the database is locked.
func TestARequestCutOffLeavesNoConnectionBehind(t *testing.T) {
	c := start(t)
	c.roster(ana, rep)
	admin := &engine.Viewer{ID: 1, Roles: []string{"admin"}, Admin: true}
	var acme int64
	var some []int64
	for i := range 3000 {
		id, err := c.e.Create(context.Background(), admin, "account", map[string]any{"name": fmt.Sprintf("Account %04d", i), "industry": []string{"Retail", "Energy", "Banking"}[i%3]})
		if err != nil {
			t.Fatal(err)
		}
		acme = id
		if i < 300 {
			some = append(some, id)
		}
	}
	bulk, _ := json.Marshal(map[string]any{"ids": some, "values": map[string]any{"industry": "Energy"}})
	for range 30 {
		c.get(ana, "POST", fmt.Sprintf("/api/records/account/%d/activities", acme), map[string]any{"kind": "note", "body": "busy"})
	}
	reads := []string{
		"/api/records/account?sort=-name&limit=200", "/api/records/account?totals=&filter=industry+%3D+Retail", "/api/records/account?group=industry&totals=",
		"/api/search?q=0420", fmt.Sprintf("/api/records/account/%d/timeline", acme), "/api/bin", "/api/records/account?q=0420&sort=name",
	}
	small := []string{"/api/notifications/count", "/api/setup/audit", "/api/forecast?start=2027-01-01&months=3"}
	srv := httptest.NewServer(c)
	defer srv.Close()
	rng := rand.New(rand.NewSource(1))
	db := c.e.DB()
	for round := range 150 {
		after := time.Duration(rng.Intn(4000)) * time.Microsecond
		ctx, cancel := context.WithTimeout(context.Background(), after)
		path := reads[rng.Intn(len(reads))]
		method, body := "GET", ""
		switch round % 6 {
		case 4:
			method, body, path = "POST", `{"values": {"name": "Cut off"}}`, "/api/records/account"
		case 5:
			method, body, path = "POST", string(bulk), "/api/records/account/bulk"
		}
		if round%2 == 0 {
			// Cut off inside the server: the request's context ends, as when its page goes away.
			r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
			c.sign(r, ana)
			c.ServeHTTP(httptest.NewRecorder(), r)
		} else {
			// Cut off by the client, which closes its connection midway.
			r, _ := http.NewRequestWithContext(ctx, method, srv.URL+path, strings.NewReader(body))
			c.sign(r, ana)
			if res, err := srv.Client().Do(r); err == nil {
				res.Body.Close()
			}
		}
		cancel()
		// And small reads cut off within their first fraction of a millisecond, as most are:
		// each request's person is read from the kit's connections before anything else.
		for i := range 300 {
			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(rng.Intn(400))*time.Microsecond)
			r := httptest.NewRequest("GET", small[i%len(small)], nil).WithContext(ctx)
			c.sign(r, ana)
			c.ServeHTTP(httptest.NewRecorder(), r)
			cancel()
		}
		srv.Client().CloseIdleConnections()
		time.Sleep(2 * time.Millisecond) // the server's side of a hung-up request finishes

		status, said, _ := c.ask(rep, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": fmt.Sprint("Written ", round)}})
		if status != 200 {
			t.Fatalf("round %d, after %s %s cut off at %s: a write answered %d %s\n%v", round, method, path, after, status, said, engine.Pinned(context.Background(), db))
		}
		var made struct{ ID int64 }
		json.Unmarshal([]byte(said), &made)
		if missed := missing(t, db, made.ID); missed != "" {
			t.Fatalf("round %d, after %s %s cut off at %s: %s\n%v", round, method, path, after, missed, engine.Pinned(context.Background(), db))
		}
		for range 5 {
			if status, said, _ := c.ask(rep, "GET", fmt.Sprintf("/api/records/account/%d", made.ID), nil); status != 200 {
				t.Fatalf("round %d, after %s %s cut off at %s: the record just made answered %d %s", round, method, path, after, status, said)
			}
		}
	}
	if err := engine.Pinned(context.Background(), db); err != nil {
		t.Errorf("connections at the end:\n%v", err)
	}
}

// missing reads a record through every connection of a handle at once, and says which did not
// find it.
func missing(t *testing.T, db *sql.DB, id int64) string {
	t.Helper()
	var missed []string
	for i := range db.Stats().OpenConnections {
		conn, err := db.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		var n int
		if err := conn.QueryRowContext(context.Background(), `SELECT count(*) FROM record WHERE id = ?`, id).Scan(&n); err != nil || n != 1 {
			missed = append(missed, fmt.Sprintf("connection %d does not see record %d (%v)", i, id, err))
		}
	}
	return strings.Join(missed, "; ")
}
