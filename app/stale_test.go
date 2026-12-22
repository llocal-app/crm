package app

import (
	"context"
	"database/sql"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	base "github.com/llocal-app/crm/base/engine"
)

type cutting struct {
	context.Context
	end   context.CancelFunc
	steps atomic.Int64
}

// Done ends the context the nth time it is asked for, which is once or more for each statement.
func (c *cutting) Done() <-chan struct{} {
	if c.steps.Add(-1) == 0 {
		c.end()
	}
	return c.Context.Done()
}

func TestARequestCutOffLeavesNoConnectionBehind(t *testing.T) {
	c := start(t)
	c.roster(ana, rep)
	write := func(name string) int64 {
		return int64(c.get(rep, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": name}})["id"].(float64))
	}
	acme, db := write("Acme"), c.e.DB()
	c.get(ana, "POST", fmt.Sprintf("/api/records/account/%d/activities", acme), map[string]any{"kind": "note", "body": "busy"})
	requests := [][3]string{
		{"GET", "/api/records/account?group=industry&totals=&sort=-name"}, {"GET", "/api/search?q=Acme"}, {"GET", "/api/bin"},
		{"GET", fmt.Sprintf("/api/records/account/%d/timeline", acme)}, {"GET", "/api/notifications/count"}, {"GET", "/api/setup/audit"},
		{"POST", "/api/records/account", `{"values": {"name": "Cut off"}}`},
	}
	for _, request := range append(requests, requests...) {
		method, path, body := request[0], request[1], request[2]
		for step, whole := int64(1), false; !whole; step++ {
			ctx, end := context.WithCancel(context.Background())
			cut := &cutting{Context: ctx, end: end}
			cut.steps.Store(step)
			r := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(cut)
			c.sign(r, ana)
			c.ServeHTTP(httptest.NewRecorder(), r)
			whole = ctx.Err() == nil
			end()
			if err := base.Pinned(context.Background(), db); err != nil {
				t.Fatalf("%s %s cut off at step %d:\n%v", method, path, step, err)
			}
		}
		made := write("Written after " + path)
		if missed := missing(t, db, made); missed != "" {
			t.Fatalf("after %s %s cut off: %s", method, path, missed)
		}
		c.get(rep, "GET", fmt.Sprintf("/api/records/account/%d", made), nil)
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
