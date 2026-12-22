package engine

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

// unseen reads a record through every connection of a handle at once, and says which did not
// find it.
func unseen(t testing.TB, db *sql.DB, id int64) string {
	t.Helper()
	var missed []string
	for i := range db.Stats().OpenConnections {
		conn := must(db.Conn(ctx))(t)
		defer conn.Close()
		var n int
		if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM record WHERE id = ?`, id).Scan(&n); err != nil || n != 1 {
			missed = append(missed, fmt.Sprintf("connection %d does not see record %d (%v)", i, id, err))
		}
	}
	return strings.Join(missed, "; ")
}

// unpinned fails a test that left a connection held to an old snapshot.
func unpinned(t testing.TB, handles ...*sql.DB) {
	for _, db := range handles {
		if err := base.Pinned(ctx, db); err != nil {
			t.Errorf("a connection was left held to an old snapshot:\n%v", err)
		}
	}
}

// A read the server stops at its limit, at any point of it, leaves no connection held to an
// old snapshot: what is written next is read back through every connection.
func TestAReadStoppedAtItsLimitLeavesNothingBehind(t *testing.T) {
	e := start(t)
	var acme int64
	for i := range 3000 {
		acme = must(e.Create(ctx, ana, "account", map[string]any{"name": fmt.Sprintf("Account %04d", i), "industry": []string{"Retail", "Energy", "Banking"}[i%3]}))(t)
	}
	reads := []func(context.Context) error{
		func(ctx context.Context) error {
			return second(e.List(ctx, ana, base.Query{Object: "account", Sort: []string{"-name"}, Limit: 200}))
		},
		func(ctx context.Context) error {
			return second(e.Totals(ctx, ana, base.Query{Object: "account"}, []string{"annual_revenue"}, "industry"))
		},
		func(ctx context.Context) error { return second(e.Find(ctx, ana, "0420", "", false, 20)) },
		func(ctx context.Context) error { return second(e.Timeline(ctx, ana, "account", acme, nil, "", 50)) },
	}
	rng := rand.New(rand.NewSource(1))
	t.Cleanup(func() { base.ReadFor = 2 * time.Second })
	for round := range 400 {
		base.ReadFor = time.Duration(rng.Intn(3000)) * time.Microsecond
		reads[rng.Intn(len(reads))](ctx)
		base.ReadFor = 2 * time.Second
		id := must(e.Create(ctx, ana, "account", map[string]any{"name": fmt.Sprint("Written ", round)}))(t)
		for _, db := range []*sql.DB{e.DB(), e.DB()} {
			if missed := unseen(t, db, id); missed != "" {
				t.Fatalf("round %d: %s\n%v", round, missed, base.Pinned(ctx, db))
			}
		}
	}
}
