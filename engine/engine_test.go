package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

var (
	ctx      = context.Background()
	template = sync.OnceValues(func() (string, error) {
		// A file as a new install has it: the kit's people tables, then the migrations, run as
		// the kit runs them, and three people in two teams.
		dir, err := os.MkdirTemp("", "crm")
		if err != nil {
			return "", err
		}
		db, err := sql.Open("sqlite", filepath.Join(dir, "app.db")+"?_pragma=journal_mode(WAL)")
		if err != nil {
			return "", err
		}
		defer db.Close()
		db.SetMaxOpenConns(1)
		doc, _ := os.ReadFile("../docs/SCHEMA.md")
		_, kit, _ := strings.Cut(string(doc), "```sql kit\n")
		kit, _, _ = strings.Cut(kit, "```")
		files, _ := filepath.Glob("../db/migrations/*.sql")
		slices.Sort(files)
		setup := []string{`PRAGMA auto_vacuum = INCREMENTAL`, kit}
		for _, f := range files {
			body, _ := os.ReadFile(f)
			setup = append(setup, string(body))
		}
		setup = append(setup, `INSERT INTO _user (id, llocal_id, name, email, is_owner) VALUES (1, 'a', 'Ana Ortiz', 'ana@northwind.example', 1),
			(2, 'b', 'Ben Hale', 'ben@northwind.example', 0), (3, 'c', 'Cy Marsh', 'cy@northwind.example', 0);
			INSERT INTO _group (id, llocal_id, name) VALUES (1, 'sales', 'Sales'), (2, 'support', 'Support');
			INSERT INTO _user_group (user_id, group_id) VALUES (1, 1), (2, 1), (3, 2);
			INSERT INTO team_object (team_id, object_id) VALUES (1, 6), (1, 8), (2, 17);
			PRAGMA wal_checkpoint(TRUNCATE)`)
		for _, s := range setup {
			if _, err := db.Exec(s); err != nil {
				return "", fmt.Errorf("%w: %.80s", err, s)
			}
		}
		return filepath.Join(dir, "app.db"), nil
	})
	ana = &base.Viewer{ID: 1, Name: "Ana Ortiz", Email: "ana@northwind.example", Roles: []string{"admin"}, Teams: []int64{1}, Admin: true}
	ben = &base.Viewer{ID: 2, Name: "Ben Hale", Email: "ben@northwind.example", Roles: []string{"sales", "manager"}, Teams: []int64{1}, Mates: []int64{1}}
	cy  = &base.Viewer{ID: 3, Name: "Cy Marsh", Email: "cy@northwind.example", Roles: []string{"support", "sales"}, Teams: []int64{2}}
)

// A busy machine is no reason for a read to be stopped.
func init() { base.ReadFor = time.Minute }

// start is an engine on a copy of a new install's file.
func start(t testing.TB) *Engine {
	t.Helper()
	base.Register()
	from, err := template()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "app.db")
	in, _ := os.Open(from)
	out, _ := os.Create(path)
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
	in.Close()
	out.Close()
	return reopen(t, path)
}

// reopen opens the file as the app does, with the formula language's functions on its
// connections, as the kit's have.
func reopen(t testing.TB, path string) *Engine {
	t.Helper()
	db := must(sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=synchronous(OFF)&_txlock=immediate"))(t)
	t.Cleanup(func() { db.Close() })
	e, err := Open(ctx, db, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	e.SetKey("demo-only-seal-key-never-for-real-data-5f3a9c")
	t.Cleanup(func() {
		if err := base.Pinned(ctx, db); err != nil {
			t.Errorf("a connection was left held to an old snapshot:\n%v", err)
		}
	})
	// A colleague as llocal says: the four the tests name, and anyone else with no role.
	people := map[int64]*base.Viewer{1: ana, 2: ben, 3: cy, 5: vic}
	e.People = func(_ context.Context, id int64) (*base.Viewer, error) {
		return cmp.Or(people[id], &base.Viewer{ID: id}), nil
	}
	return e
}

func must[T any](v T, err error) func(testing.TB) T {
	return func(t testing.TB) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func ok(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// refused is that err is a refusal with this status that says this.
func refused(t testing.TB, err error, status int, says string) {
	t.Helper()
	e, is := err.(*base.Error)
	if !is || e.Status != status || !strings.Contains(e.Error(), says) {
		t.Fatalf("got %v; want a %d that says %q", err, status, says)
	}
}

func (e *Engine) count(t testing.TB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := e.DB().QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
		t.Fatal(err, query)
	}
	return n
}

func ids(page *base.Page) []int64 {
	out := []int64{}
	for _, r := range page.Records {
		out = append(out, r["id"].(int64))
	}
	return out
}

func TestARecordIsMadeReadChangedAndListed(t *testing.T) {
	e := start(t)
	e.Now = func() time.Time { return time.Date(2026, 12, 5, 15, 4, 5, 0, time.UTC) }
	acme := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme Supply", "industry": "retail", "employees": 40, "annual_revenue": 125000000,
		"website": "acme.example", "phone": "+1 307 555 0100"}))(t)
	got := must(e.Get(ctx, ben, "account", acme, nil))(t)
	for field, want := range map[string]any{"name": "Acme Supply", "industry": "Retail", "employees": int64(40), "annual_revenue": int64(125000000),
		"website": "https://acme.example", "owner_id": int64(2), "owner_id.name": "Ben Hale", "created_at": "2026-12-05T15:04:05Z", "created_by.name": "Ben Hale"} {
		if got[field] != want {
			t.Errorf("%s is %#v, want %#v", field, got[field], want)
		}
	}
	dana := must(e.Create(ctx, ben, "contact", map[string]any{"first_name": "Dana", "last_name": "Reyes", "email": "Dana@Acme.example", "account_id": acme}))(t)
	got = must(e.Get(ctx, ben, "contact", dana, []string{"name", "email", "account_id", "account_id.industry", "is_converted"}))(t)
	for field, want := range map[string]any{"name": "Dana Reyes", "email": "dana@acme.example", "account_id.name": "Acme Supply", "account_id.industry": "Retail", "is_converted": false} {
		if got[field] != want {
			t.Errorf("%s is %#v, want %#v", field, got[field], want)
		}
	}
	ok(t, e.Update(ctx, ben, "contact", dana, map[string]any{"last_name": "Reyes-Ortiz"}, nil))
	if n := e.count(t, `SELECT count(*) FROM record WHERE id = ? AND name = 'Dana Reyes-Ortiz' AND updated_by = 2`, dana); n != 1 {
		t.Error("the registry's copy of a name that is a formula did not follow the change")
	}

	// What a write refuses, each with the field it is about.
	_, err := e.Create(ctx, ben, "opportunity", map[string]any{"name": "Acme: 40 seats", "amount": "lots", "account_id": 99999, "probability": 20, "nope": 1})
	refused(t, err, 400, "Opportunities have no field called nope.")
	_, err = e.Create(ctx, ben, "opportunity", map[string]any{"name": "Acme: 40 seats", "type": "Whim", "account_id": 99999, "source": "Web"})
	refused(t, err, 400, "Type must be one of: New Business, Existing Business.")
	refused(t, err, 400, "Close Date is needed.")
	refused(t, err, 400, "Account: there's no such account")
	if fields := err.(*base.Error).Fields; len(fields) != 3 || fields[0].Field != "account_id" || fields[1].Field != "close_date" {
		t.Errorf("the refusal is tied to %v", fields)
	}

	opp := must(e.Create(ctx, ben, "opportunity", map[string]any{"name": "Acme: 40 seats", "account_id": acme, "close_date": "2027-01-31", "probability": 50}))(t)
	got = must(e.Get(ctx, ben, "opportunity", opp, []string{"stage_id", "is_closed", "is_won", "expected_revenue", "amount"}))(t)
	if got["stage_id.name"] != "Prospecting" || got["is_closed"] != false || got["amount"] != nil {
		t.Errorf("a new opportunity: %v", got)
	}
	// An amount typed is kept as typed, and what is expected of it is worked out on read.
	ok(t, e.Update(ctx, ben, "opportunity", opp, map[string]any{"amount": 468000}, nil))
	got = must(e.Get(ctx, ben, "opportunity", opp, []string{"expected_revenue", "has_manual_amount"}))(t)
	if got["expected_revenue"] != int64(234000) || got["has_manual_amount"] != true {
		t.Errorf("expected revenue of 4,680.00 at 50%%: %v", got)
	}

	page := must(e.List(ctx, ben, base.Query{Object: "opportunity", Fields: []string{"name", "account_id", "stage_id", "amount"},
		Filters: []base.Filter{{Field: "account_id.industry", Op: "=", Value: "Retail"}, {Field: "close_date", Op: ">", Value: "today"}, {Field: "is_closed", Op: "=", Value: false}}, Sort: []string{"-amount"}}))(t)
	if len(page.Records) != 1 || page.Records[0]["account_id.name"] != "Acme Supply" || page.Records[0]["stage_id.name"] != "Prospecting" {
		t.Errorf("the list: %v", page.Records)
	}
	totals := must(e.Board(ctx, ben, base.Query{Object: "opportunity"}, []string{"amount"}, "stage_id", 10))(t)
	if len(totals.Groups) != 7 || totals.Groups[0].Label != "Prospecting" || totals.Groups[0].Count != 1 || totals.Groups[0].Sums["amount"] != int64(468000) ||
		len(totals.Groups[0].Records) != 1 || totals.Groups[1].Count != 0 || totals.Sums["amount"] != int64(468000) {
		t.Errorf("the board: %+v", totals.Groups[0])
	}

	related := must(e.Related(ctx, ben, "account", acme, 5))(t)
	var lists []string
	for _, l := range related {
		if l.Count > 0 {
			lists = append(lists, fmt.Sprintf("%s.%s %d", l.Object, l.Field, l.Count))
		}
	}
	if fmt.Sprint(lists) != "[contact.account_id 1 opportunity.account_id 1]" {
		t.Errorf("an account's related lists with records: %v", lists)
	}
}

// A number is a finite one, and money and an id a whole one that fits.
func TestNumbersThatAreNoNumber(t *testing.T) {
	e := start(t)
	for field, value := range map[string]any{"employees": "Inf", "annual_revenue": json.Number("1e19"), "parent_id": 9.3e18} {
		_, err := e.Create(ctx, ben, "account", map[string]any{"name": "Acme", field: value})
		if refusal, is := err.(*base.Error); !is || refusal.Status != 400 || refusal.Fields[0].Field != field {
			t.Errorf("%s %v: %v", field, value, err)
		}
	}
	_, err := e.Create(ctx, ben, "account", map[string]any{"name": "Acme", "employees": "nan"})
	refused(t, err, 400, "Employees must be a number.")
}

// A read that runs out of time is a sentence that says what to do, not a failure.
func TestAReadHasItsTime(t *testing.T) {
	e := start(t)
	must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme"}))(t)
	was := base.ReadFor
	base.ReadFor = time.Nanosecond
	t.Cleanup(func() { base.ReadFor = was })
	refused(t, second(e.List(ctx, ben, base.Query{Object: "account"})), 400, "Too many matches")
	refused(t, second(e.Totals(ctx, ben, base.Query{Object: "account"}, nil, "")), 400, "Too many matches")
	refused(t, second(e.Find(ctx, ben, "acme", "", false, 20)), 400, "Too many matches")
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := e.List(gone, ben, base.Query{Object: "account"}); !errors.Is(err, context.Canceled) {
		t.Errorf("a request that went away is no refusal: %v", err)
	}
}

// A board's columns are each a list read, so they are a stage's or a picklist's few.
func TestABoardIsByAStageOrAPicklist(t *testing.T) {
	e := start(t)
	refused(t, second(e.Board(ctx, ben, base.Query{Object: "opportunity"}, nil, "account_id", 5)), 400, "A board's columns are a stage or a picklist of opportunities.")
	must(e.Board(ctx, ben, base.Query{Object: "opportunity"}, nil, "type", 5))(t)
}

// A list's conditions are bounded, so none can be more than SQLite takes.
func TestAListsConditionsAreBounded(t *testing.T) {
	e := start(t)
	many := make([]any, 40000)
	for i := range many {
		many[i] = i
	}
	refused(t, second(e.List(ctx, ben, base.Query{Object: "account", Filters: []base.Filter{{Field: "employees", Op: "in", Value: many}}})), 400, "1 to 1,000 values")
	refused(t, second(e.List(ctx, ben, base.Query{Object: "account", Filters: slices.Repeat([]base.Filter{{Field: "name", Op: "not_blank", Value: nil}}, 51)})), 400, "50 filters at most")
}

// A time is filtered by days as a person says them: a day typed as a day, more than so many
// days ago, in the last so many, before and after, and never.
func TestATimeIsFilteredByDays(t *testing.T) {
	e := start(t)
	e.Now = func() time.Time { return time.Date(2026, 12, 8, 18, 0, 0, 0, time.UTC) }
	quiet := map[string]string{"Old": "2026-10-01T15:00:00Z", "Month": "2026-11-08T20:00:00Z", "Week": "2026-12-03T15:00:00Z"}
	for name, at := range quiet {
		id := must(e.Create(ctx, ana, "opportunity", map[string]any{"name": name, "stage_id": 1, "close_date": "2027-01-31"}))(t)
		ok(t, second(e.DB().ExecContext(ctx, `UPDATE record SET last_activity_at = ? WHERE id = ?`, at, id)))
	}
	must(e.Create(ctx, ana, "opportunity", map[string]any{"name": "Never", "stage_id": 1, "close_date": "2027-01-31"}))(t)
	names := func(f ...base.Filter) string {
		page := must(e.List(ctx, ana, base.Query{Object: "opportunity", Fields: []string{"name"}, Filters: f, Sort: []string{"name"}}))(t)
		var out []string
		for _, r := range page.Records {
			out = append(out, r["name"].(string))
		}
		return strings.Join(out, ",")
	}
	for want, f := range map[string][]base.Filter{
		"Old":            {{Field: "last_activity_at", Op: "<", Value: "last_30_days"}},
		"Month,Week":     {{Field: "last_activity_at", Op: ">=", Value: "last_30_days"}},
		"Month,Old":      {{Field: "last_activity_at", Op: "<=", Value: "2026-11-08"}},
		"Month":          {{Field: "last_activity_at", Op: "=", Value: "2026-11-08"}},
		"Never":          {{Field: "last_activity_at", Op: "blank", Value: nil}},
		"Week":           {{Field: "last_activity_at", Op: ">", Value: "2026-11-08"}},
		"Month,Old,Week": {{Field: "last_activity_at", Op: ">=", Value: "2026-10-01"}, {Field: "last_activity_at", Op: "<", Value: "2026-12-08"}},
	} {
		if got := names(f...); got != want {
			t.Errorf("%v: %s, want %s", f, got, want)
		}
	}
}
