package engine

import (
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	base "github.com/llocal-app/crm/base/engine"

	"modernc.org/libc"
	sqlite3 "modernc.org/sqlite/lib"
)

// seed fills a file as docs/PROOF.md's was: 200 custom fields on accounts (20 of them
// filled), 5 custom objects, 100,000 accounts, 20,000 contacts, 20,000 opportunities and
// 10,000 custom records, owned by 50 people in 4 teams, every one in search.
func seed(t testing.TB, e *Engine) {
	t.Helper()
	kinds := []string{"text", "text", "text", "text", "text", "number", "date", "picklist", "checkbox", "currency"}
	fields := 198
	if testing.Short() {
		fields = 20
	}
	for i := 1; i <= fields; i++ {
		spec := base.FieldSpec{Object: "account", Name: fmt.Sprintf("f%03d", i), Label: fmt.Sprintf("Field %d", i), Type: kinds[i%len(kinds)]}
		if spec.Type == "picklist" {
			spec.Values = []base.Value{{Value: "a"}, {Value: "b"}, {Value: "c"}}
		}
		must(e.MakeField(ctx, ana, spec))(t)
	}
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Region", Type: "picklist", Indexed: true}))(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Tier", Type: "picklist"}))(t)
	var custom []string
	for i := 1; i <= 5; i++ {
		o := must(e.MakeObject(ctx, ana, base.ObjectSpec{Label: fmt.Sprintf("Thing %d", i)}))(t)
		must(e.MakeField(ctx, ana, base.FieldSpec{Object: o.Name, Label: "Account", Type: "lookup", Lookup: "account"}))(t)
		must(e.MakeField(ctx, ana, base.FieldSpec{Object: o.Name, Label: "Size", Type: "number"}))(t)
		custom = append(custom, fmt.Sprintf(`INSERT INTO record (id, object_id, name, owner_id, created_at, updated_at) SELECT %[1]d + i, %[2]d, 'Thing ' || i, 1 + i %% 50, at, at FROM n WHERE i <= {2000};
			INSERT INTO %[3]s (id, name, account__c, size__c) SELECT %[1]d + i, 'Thing ' || i, 1000 + (i * 37) %% {100000}, i FROM n WHERE i <= {2000}`, 200000+i*10000, o.ID, base.Ident(o.Table)))
	}
	filled := ""
	for i := 1; i <= 20; i++ {
		filled += fmt.Sprintf(", f%03d__c", i)
	}
	stamped := `strftime('%Y-%m-%dT%H:%M:%SZ', 1750000000 + ((i * 7919) % 100000) * 60, 'unixepoch')`
	fill(t, e, append([]string{
		`WITH RECURSIVE s(i) AS (SELECT 4 UNION ALL SELECT i + 1 FROM s WHERE i < 50) INSERT INTO _user (id, llocal_id, name) SELECT i, 'u' || i, 'Person ' || i FROM s`,
		`INSERT INTO _group (id, llocal_id, name) VALUES (3, 'west', 'West'), (4, 'east', 'East')`,
		`CREATE TABLE n AS WITH RECURSIVE s(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM s WHERE i < {100000}) SELECT i, ` + stamped + ` AS at FROM s`,
		`INSERT INTO record (id, object_id, name, owner_id, owner_team_id, created_at, updated_at)
			SELECT 1000 + i, 4, printf('Account %06d', (i * 7919) % 100000), CASE WHEN i % 20 > 0 THEN 1 + i % 50 END, CASE WHEN i % 10 = 0 THEN 1 + i % 4 END, at, at FROM n`,
		`INSERT INTO account (id, name, industry, phone, billing_city, annual_revenue, employees, region__c, tier__c` + filled + `)
			SELECT 1000 + i, printf('Account %06d', (i * 7919) % 100000), CASE i % 3 WHEN 0 THEN 'Retail' WHEN 1 THEN 'Banking' END, '307-555-' || (i % 10000), 'City ' || (i % 500),
			i * 100, i % 900, 'r' || (i % 100), 't' || (i % 100), 'value ' || i, 'value ' || i, 'value ' || i, 'value ' || i, i, '2026-01-01', 'a', 0, i, 'value ' || i,
			'value ' || i, 'value ' || i, 'value ' || i, 'value ' || i, i, '2026-01-01', 'b', 1, i, 'value ' || i FROM n`,
		`INSERT INTO record (id, object_id, name, owner_id, created_at, updated_at) SELECT 110000 + i, 7, 'Dana ' || i, 1 + i % 50, at, at FROM n WHERE i <= {20000}`,
		`INSERT INTO person (id, first_name, last_name, email, account_id) SELECT 110000 + i, 'Dana', 'Reyes ' || i, 'dana' || i || '@acme.example', 1000 + i * 5 FROM n WHERE i <= {20000}`,
		`INSERT INTO record (id, object_id, name, owner_id, owner_team_id, created_at, updated_at)
			SELECT 140000 + i, 8, 'Deal ' || i, CASE WHEN i % 20 > 0 THEN 1 + i % 50 END, CASE WHEN i % 10 = 0 THEN 1 + i % 4 END, at, at FROM n WHERE i <= {20000}`,
		`INSERT INTO opportunity (id, name, account_id, stage_id, amount, has_manual_amount, close_date)
			SELECT 140000 + i, 'Deal ' || i, 1000 + i * 5, 1 + i % 7, i * 1000, 0, date('2026-01-01', (i % 700) || ' days') FROM n WHERE i <= {20000}`,
	}, append(custom,
		`INSERT INTO record (id, object_id, name, created_at, updated_at) SELECT 300000 + i, 15, 'Seat', at, at FROM n WHERE i <= {40000}`,
		`INSERT INTO line_item (id, opportunity_id, name, unit_price, total) SELECT 300000 + i, 140001 + i / 2, 'Seat', 1000, 1000 FROM n WHERE i <= {39990}`,
		`DELETE FROM record WHERE id > 300000 + {39990}`,
		`INSERT INTO record (id, object_id, name) SELECT 350000 + i, 21, 'Webinar ' || i FROM n WHERE i <= 50`,
		`INSERT INTO campaign (id, name) SELECT 350000 + i, 'Webinar ' || i FROM n WHERE i <= 50`,
		`INSERT INTO campaign_member_status (campaign_id, value, is_default) SELECT 350000 + i, 'Sent', 1 FROM n WHERE i <= 50`,
		`INSERT INTO record (id, object_id, created_at, updated_at) SELECT 360000 + i, 22, at, at FROM n WHERE i <= {20000}`,
		`INSERT INTO campaign_member (id, campaign_id, person_id, status) SELECT 360000 + i, 350001 + i % 50, 110000 + i, 'Sent' FROM n WHERE i <= {20000}`,
		`INSERT INTO record (id, object_id, name, owner_id, created_at, updated_at) SELECT 400000 + i, 18, 'Call ' || i, 1 + i % 50, at, at FROM n WHERE i <= {20000}`,
		`INSERT INTO task (id, subject, what_id, due_date) SELECT 400000 + i, 'Call ' || i, 140001 + i % {20000}, date('2026-01-01', (i % 700) || ' days') FROM n WHERE i <= {20000}`,
		`INSERT INTO search (rowid, name, body) SELECT r.id, r.name, coalesce(a.billing_city, '') FROM record r LEFT JOIN account a ON a.id = r.id WHERE r.id >= 1000`,
		`DROP TABLE n`)...))
}

var many = regexp.MustCompile(`\{(\d+)\d\}`)

// fill runs statements whose {numbers} are how many rows there are: a tenth of them in a short run.
func fill(t testing.TB, e *Engine, statements []string) {
	t.Helper()
	rows := `${1}0`
	if testing.Short() {
		rows = `$1`
	}
	for _, statement := range statements {
		statement = many.ReplaceAllString(statement, rows)
		if _, err := e.DB().Exec(statement); err != nil {
			t.Fatalf("%v: %.200s", err, statement)
		}
	}
}

func remembered(t testing.TB, e *Engine) {
	t.Helper()
	for _, f := range []base.FieldSpec{{Label: "Under", Type: "lookup", Lookup: "thing_1__c"}, {Label: "State", Type: "picklist", Values: []base.Value{{Value: "Open"}, {Value: "Shut"}}},
		{Label: "Crew", Type: "multi_lookup", Lookup: "user"}, {Label: "Place", Type: "rank"}, {Label: "Notes", Type: "long_text", Searchable: true}} {
		f.Object = "thing_1__c"
		must(e.MakeField(ctx, ana, f))(t)
	}
	o := e.Catalog().ByName["thing_1__c"]
	state, notes := o.Field("state__c").ID, o.Field("notes__c").ID
	for _, statement := range []string{
		`UPDATE thing_1__c SET under__c = iif(id % 10 > 0, id - id % 10, NULL), state__c = iif(id % 5 > 0, 'Shut', 'Open'), crew__c = (1 + id % 25) || ';' || (26 + id % 25)`,
		fmt.Sprintf(`INSERT INTO field_history (record_id, field_id, old_value, new_value, changed_at) SELECT id, %d, 'Open', 'Shut', printf('2026-01-%%02dT09:00:00Z', 1 + id %% 28) FROM thing_1__c`, state),
		fmt.Sprintf(`INSERT INTO field_span (record_id, field_id, value, was, from_at) SELECT id, %d, 'Shut', 'Open', printf('2026-01-%%02dT09:00:00Z', 1 + id %% 28) FROM thing_1__c`, state),
		fmt.Sprintf(`INSERT INTO text_stem (rowid, text) SELECT id * 1048576 + %d, iif(id %% 50, 'left', 'mending') FROM thing_1__c`, notes),
	} {
		if _, err := e.DB().Exec(statement); err != nil {
			t.Fatalf("%v: %.200s", err, statement)
		}
	}
}

func (e *Engine) plan(t testing.TB, query string, args []any) string {
	t.Helper()
	var steps []string
	err := base.Each(ctx, e.DB(), "EXPLAIN QUERY PLAN "+query, args, func(rows *sql.Rows) error {
		var id, parent, unused int
		var detail string
		err := rows.Scan(&id, &parent, &unused, &detail)
		steps = append(steps, detail)
		return err
	})
	if err != nil {
		t.Fatalf("%v: %s", err, query)
	}
	return strings.Join(steps, "\n")
}

// within runs again what took too long, since a busy machine slows some runs and a lost index all.
func within(most time.Duration, run func()) (took time.Duration) {
	for range 15 {
		began := time.Now()
		run()
		if took = time.Since(began); took <= most {
			break
		}
	}
	return took
}

// Every statement the builder makes is asked of SQLite on a file the size the proof used:
// which index answers it is pinned here, so a change that loses one fails this test and not
// a customer. On the whole file (scripts/timed.sh) the proof's figures are held too: a start, a
// page of a list, a report, a write.
func TestPlansOnALargeFile(t *testing.T) {
	e := start(t)
	remembering := base.Trait{History: true, Spans: []string{"state__c"}, Near: []string{"account__c"}, Words: true}
	e.Trait("thing_1__c", remembering)
	seed(t, e)
	remembered(t, e)
	var path string
	e.DB().QueryRow(`SELECT file FROM pragma_database_list WHERE name = 'main'`).Scan(&path)
	e.DB().Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	e = reopen(t, path)
	e.Trait("thing_1__c", remembering)
	if !testing.Short() {
		const most = 2 * time.Second
		size, _ := os.Stat(path)
		again := within(most, func() { reopen(t, path) })
		t.Logf("a start on %d MB: %s", size.Size()>>20, again.Round(100*time.Microsecond))
		if again > most {
			t.Errorf("a start took %s", again)
		}
	}

	c := e.Catalog()
	// Under the CRM's own rules: a Manager reads what they and the five people they share a
	// team with have of the private objects, and what their two teams have; a rep what they
	// and their one team have. Everything else is read as an Admin reads it.
	manager := base.Viewer{ID: 2, Roles: []string{"manager"}, Teams: []int64{1, 3}, Mates: []int64{7, 12, 17, 22, 27}}
	rep := base.Viewer{ID: 3, Roles: []string{"sales"}, Teams: []int64{2}}
	list := func(v *base.Viewer, q base.Query) func() (string, []any) {
		return func() (string, []any) {
			l, err := e.ListSQL(c, v, q)
			ok(t, err)
			return l.SQL, l.Args
		}
	}
	after := func(v *base.Viewer, q base.Query) func() (string, []any) {
		q.After = must(e.List(ctx, v, q))(t).Next
		return list(v, q)
	}
	totals := func(v *base.Viewer, q base.Query, sums []string, group string) func() (string, []any) {
		return func() (string, []any) {
			query, args, _, err := e.TotalsSQL(c, v, q, sums, group)
			ok(t, err)
			return query, args
		}
	}
	gaps := func(v *base.Viewer, count bool) func() (string, []any) {
		return func() (string, []any) {
			fields := must(e.companyFields(v, c.ByName["account"], nil))(t)
			page, many, args, err := e.gapsSQL(c, v, base.Query{Object: "account"}, fields, 0, 20)
			ok(t, err)
			if count {
				return many, args
			}
			return page, args
		}
	}
	queue := func(v *base.Viewer, count bool) func() (string, []any) {
		return func() (string, []any) {
			page, many, args, err := e.queueSQL(c, v, c.ByName["contact"], v.ID, 20)
			ok(t, err)
			if count {
				return many, args
			}
			return page, args
		}
	}
	find := func(v *base.Viewer, object, words string, names bool) func() (string, []any) {
		return func() (string, []any) { return e.FindSQL(c, v, c.ByName[object], words, names, 20) }
	}
	report := func(v *base.Viewer, def base.Report) func() (string, []any) {
		return func() (string, []any) {
			p, err := e.Ready(c, v, &def)
			ok(t, err)
			query, args, _, err := e.ReportSQL(c, v, p, &base.Answer{})
			ok(t, err)
			return query, args
		}
	}
	// A matrix of every account: 300 groups of two fields by the three months they were made in.
	matrix := base.Report{Object: "account", Rows: []base.By{{Field: "industry"}, {Field: "region__c"}}, Across: &base.By{Field: "created_at"},
		Values: []base.Measure{{Fn: "sum", Field: "annual_revenue"}, {Fn: "avg", Field: "employees"}, {Fn: "max", Field: "annual_revenue"}}}
	account, opportunity := c.ByName["account"], c.ByName["opportunity"]
	var every []string
	for _, f := range account.Fields {
		every = append(every, f.Name)
	}
	const page, read, scan = 100_000, 1_000_000, 10_000_000
	for _, shape := range []struct {
		name  string
		build func() (string, []any)
		index string // the index that must answer it; "a, b": both
		whole bool   // it may read every record of the object: no index can answer it
		most  int    // steps of SQLite
	}{
		{"a page by name", list(ana, base.Query{Object: "account"}), "record_name", false, page},
		{"the next page by name", after(ana, base.Query{Object: "account"}), "record_name (object_id=? AND name>?)", false, page},
		{"a page far in, by name", list(ana, base.Query{Object: "account", After: "WyJBY2NvdW50IDA1MDAwMCIsNTAwMDBd"}), "record_name (object_id=? AND name>?)", false, page},
		{"newest first", list(ana, base.Query{Object: "account", Sort: []string{"-updated_at"}}), "record_updated", false, page},
		{"the next page, newest first", after(ana, base.Query{Object: "account", Sort: []string{"-updated_at"}}), "record_updated (object_id=? AND updated_at<?)", false, page},
		{"by the day made", list(ana, base.Query{Object: "account", Sort: []string{"created_at"}}), "record_created", false, page},
		{"every column of 200", list(ana, base.Query{Object: "account", Fields: every}), "record_name", false, page},
		{"one record by id", list(ana, base.Query{Object: "account", Fields: every, ID: 51000}), "", false, page},
		{"mine, newest first", list(ana, base.Query{Object: "account", Scope: "mine", Sort: []string{"-updated_at"}}), "record_owner", false, page},
		{"my teams'", list(ana, base.Query{Object: "account", Scope: "my_teams"}), "record_team", false, 2 * page},
		{"recently viewed", list(ana, base.Query{Object: "account", Scope: "recent"}), "recent_view_user", false, page},
		{"waiting for reply", list(ana, base.Query{Object: "contact", Scope: "waiting"}), "conversation_link_record", false, page},
		{"in a standard column's order", list(ana, base.Query{Object: "opportunity", Sort: []string{"close_date"}}), "opportunity_close_date", false, page},
		{"its next page", after(ana, base.Query{Object: "opportunity", Sort: []string{"-close_date"}}), "opportunity_close_date", false, page},
		{"in the order of a field filtered often", list(ana, base.Query{Object: "account", Sort: []string{"region__c"}}), "account__region__c", false, page},
		{"a filter on a standard indexed column", list(ana, base.Query{Object: "opportunity", Filters: []base.Filter{{Field: "stage_id", Op: "=", Value: 3}}}), "opportunity_stage", false, page},
		{"a filter on a field filtered often", list(ana, base.Query{Object: "account", Filters: []base.Filter{{Field: "region__c", Op: "=", Value: "r7"}}}), "account__region__c", false, page},
		{"a filter and another column's order", list(ana, base.Query{Object: "opportunity", Filters: []base.Filter{{Field: "stage_id", Op: "=", Value: 3}}, Sort: []string{"-close_date"}}), "opportunity_", false, page},
		{"a filter on a looked-up field", list(ana, base.Query{Object: "opportunity", Filters: []base.Filter{{Field: "account_id.industry", Op: "=", Value: "Retail"}}}), "record_name", false, page},
		{"a name that starts with", list(ana, base.Query{Object: "account", Filters: []base.Filter{{Field: "name", Op: "starts", Value: "Account 0420"}}}), "record_name (object_id=? AND name>? AND name<?)", false, page},
		{"a related list by a standard lookup", list(ana, base.Query{Object: "contact", Filters: []base.Filter{{Field: "account_id", Op: "=", Value: 1500}}}), "person_account", false, page},
		{"a related list by a custom lookup", list(ana, base.Query{Object: "thing_1__c", Filters: []base.Filter{{Field: "account__c", Op: "=", Value: 1500}}}), "thing_1__c__account__c", false, page},
		{"a board's column of cards", list(ana, base.Query{Object: "opportunity", Filters: []base.Filter{{Field: "stage_id", Op: "=", Value: 3}}, Limit: 10}), "opportunity_stage", false, page},
		{"the bin", list(ana, base.Query{Object: "record", Bin: true}), "record_deleted", false, page},
		{"a board's column in its own order", list(ana, base.Query{Object: "thing_1__c", Filters: []base.Filter{{Field: "account__c", Op: "=", Value: 1037}, {Field: "state__c", Op: "in", Value: []any{"Open"}}}}), "thing_1__c__account__c__place__c", false, page},
		{"all that is under one", list(ana, base.Query{Object: "thing_1__c", Filters: []base.Filter{{Field: "under__c", Op: "under", Value: 210010}}}), "thing_1__c__under__c", false, page},
		{"one of several people", list(ana, base.Query{Object: "thing_1__c", Filters: []base.Filter{{Field: "crew__c", Op: "includes", Value: "me"}}}), "field_link USING PRIMARY KEY (field_id=? AND target=?)", false, page},
		{"what a field was", list(ana, base.Query{Object: "thing_1__c", Filters: []base.Filter{{Field: "state__c", Op: "was", Value: map[string]any{"is": "Shut", "before": "2026-01-02"}}}}), "field_span_held (field_id=? AND value=? AND from_at<?)", false, page},
		{"what changed on a day", list(ana, base.Query{Object: "thing_1__c", Filters: []base.Filter{{Field: "state__c", Op: "changed", Value: map[string]any{"on": "2026-01-03"}}}}), "field_history_field (field_id=? AND changed_at>? AND changed_at<?)", false, page},
		{"a word in a field or said", list(ana, base.Query{Object: "thing_1__c", Filters: []base.Filter{{Op: "matches", Value: "mended"}}}), "text_stem VIRTUAL TABLE, SEARCH i USING INTEGER PRIMARY KEY, SEARCH c USING INTEGER PRIMARY KEY", false, page},
		{"a count of all", totals(ana, base.Query{Object: "account"}, nil, ""), "record_created", false, read},
		{"a count of mine", totals(ana, base.Query{Object: "account", Scope: "mine"}, nil, ""), "record_owner", false, page},

		// What no index answers: each reads every record of the object, as docs/PROOF.md measured.
		// How long that takes follows the machine, so its bound is the server's own limit on a
		// read, and the read is shown to stop there (below).
		{"a filter on a field with no index", list(ana, base.Query{Object: "account", Filters: []base.Filter{{Field: "tier__c", Op: "=", Value: "t7"}}}), "", true, scan},
		{"a filter nothing matches, no index", list(ana, base.Query{Object: "account", Filters: []base.Filter{{Field: "f001__c", Op: "=", Value: "nothing"}}}), "", true, scan},
		{"an order no index gives", list(ana, base.Query{Object: "account", Sort: []string{"-tier__c"}}), "USE TEMP B-TREE FOR ORDER BY", true, scan},
		{"the order of a looked-up name", list(ana, base.Query{Object: "opportunity", Sort: []string{"account_id"}}), "", true, scan},
		{"a name that contains", list(ana, base.Query{Object: "account", Filters: []base.Filter{{Field: "name", Op: "contains", Value: "04200"}}}), "record_name", false, read},
		{"a list's sum", totals(ana, base.Query{Object: "opportunity"}, []string{"amount"}, ""), "", true, scan},
		{"a board's columns", totals(ana, base.Query{Object: "opportunity"}, []string{"amount"}, "stage_id"), "", true, scan},
		{"a report by a picklist", totals(ana, base.Query{Object: "account"}, []string{"annual_revenue"}, "industry"), "", true, scan},
		{"a report: 100,000 accounts, two by one", report(ana, matrix), "", true, scan},
		{"a report: deals by their account's industry", report(ana, base.Report{Object: "opportunity", With: "account_id", Rows: []base.By{{Field: "account_id.industry"}, {Field: "stage_id"}},
			Across: &base.By{Field: "close_date", By: "quarter"}, Values: []base.Measure{{Fn: "sum", Field: "amount"}}}), "", true, scan},
		{"a report: accounts with their deals", report(ana, base.Report{Object: "account", With: "opportunity.account_id", Rows: []base.By{{Field: "industry"}},
			Values: []base.Measure{{Fn: "sum", Field: "opportunity.amount"}}}), "", true, scan},
		{"a report: the time in each stage", report(ana, base.Report{Object: "opportunity", With: "history", Rows: []base.By{{Field: "history.stage"}}, Values: []base.Measure{{Fn: "avg", Field: "history.days"}}}), "", true, scan},
		{"a report: a filter on a field filtered often", report(ana, base.Report{Object: "account", Filters: []base.Filter{{Field: "region__c", Op: "=", Value: "r7"}}, Rows: []base.By{{Field: "industry"}},
			Values: []base.Measure{{Fn: "sum", Field: "annual_revenue"}}}), "account__region__c", false, 4 * page},
		{"a report: the newest only", report(ana, base.Report{Object: "account", Rows: []base.By{{Field: "industry"}}, Values: []base.Measure{{Fn: "sum", Field: "annual_revenue"}}, Sample: true}), "record_created", false, 6 * page},

		// The private filter: both of the registry's owner indexes, or the order's index with
		// each row tested, as SQLite judges; never every record of the object for a count.
		{"private: a count", totals(&manager, base.Query{Object: "opportunity"}, nil, ""), "MULTI-INDEX OR, record_owner, record_team", false, page},
		{"private: a rep's count", totals(&rep, base.Query{Object: "opportunity"}, nil, ""), "MULTI-INDEX OR, record_owner, record_team", false, page},
		{"private: a page by name", list(&manager, base.Query{Object: "opportunity"}), "record_", false, page},
		{"private: a rep's page by name", list(&rep, base.Query{Object: "opportunity"}), "record_", false, page},
		{"private: newest first", list(&manager, base.Query{Object: "opportunity", Sort: []string{"-updated_at"}}), "record_", false, page},
		{"private: mine", list(&manager, base.Query{Object: "opportunity", Scope: "mine"}), "record_owner", false, page},
		{"private: a filter", list(&manager, base.Query{Object: "opportunity", Filters: []base.Filter{{Field: "stage_id", Op: "=", Value: 3}}}), "", false, 2 * page},
		{"private: a board's columns", totals(&manager, base.Query{Object: "opportunity"}, []string{"amount"}, "stage_id"), "MULTI-INDEX OR", false, read},
		{"private: a report by stage and month", report(&manager, base.Report{Object: "opportunity", Rows: []base.By{{Field: "stage_id"}}, Across: &base.By{Field: "close_date"}, Values: []base.Measure{{Fn: "sum", Field: "amount"}}}),
			"MULTI-INDEX OR", false, read},
		{"private: a rep's report, of their own", report(&rep, base.Report{Object: "opportunity", Rows: []base.By{{Field: "stage_id"}}, Values: []base.Measure{{Fn: "sum", Field: "amount"}}, Whose: &base.Whose{Users: []int64{3}}}),
			"record_owner", false, page},
		{"private: by its parent", list(&manager, base.Query{Object: "contact"}), "record_name", false, page},
		{"private: a looked-up name", list(&manager, base.Query{Object: "contact", Fields: []string{"name", "account_id", "account_id.industry"}}), "record_name", false, page},
		{"private: the bin", list(&manager, base.Query{Object: "record", Bin: true}), "record_deleted", false, page},
		{"private: search", find(&manager, "record", "deal 77", false), "search VIRTUAL TABLE", false, 2 * page},
		{"private: a record's row, to change it", func() (string, []any) {
			query, args, _ := e.RowSQL(c, &manager, opportunity, 140002, "change")
			return query, args
		}, "", false, page},
		{"private: a record's row, for its rules ahead of a move", func() (string, []any) {
			query, args, _ := e.RowSQL(c, &rep, opportunity, 140002, "read")
			return query, args
		}, "", false, page},

		// Search. The seeded names all share a word, so these are its worst case.
		{"search", find(ana, "record", "account 0420", false), "search VIRTUAL TABLE", false, read},
		{"search for a rare word", find(ana, "record", "04200", false), "search VIRTUAL TABLE", false, page},
		{"words in a list", list(ana, base.Query{Object: "account", Words: "04200"}), "search VIRTUAL TABLE", false, page},
		{"type-ahead", find(ana, "account", "account 04", true), "search VIRTUAL TABLE", false, 4 * page},
		// Handing on a person's records, and how many each has, for Setup.
		{"a person's records to hand on", func() (string, []any) { return base.HandOnSQL(c)[0], []any{7} }, "record_owner", false, page},
		{"a person's records in the bin", func() (string, []any) { return base.HandOnSQL(c)[1], []any{7} }, "record_deleted", false, page},
		{"what people have", func() (string, []any) { return e.HoldingsSQL(c, []int64{7, 8, 9}), nil }, "record_owner", false, 4 * page},
		// Sales: the forecast's period, a pipeline's board, the duplicate check, a path, a
		// slice of the score, a campaign's members by status, an account's and a deal's lists.
		{"the forecast's period", totals(&manager, base.Query{Object: "opportunity", Filters: []base.Filter{{Field: "close_date", Op: ">=", Value: "2026-04-01"}, {Field: "close_date", Op: "<", Value: "2026-07-01"},
			{Field: "owner_id", Op: "in", Value: []any{2, 7, 12}}}}, []string{"amount"}, "forecast_category"), "MULTI-INDEX OR", false, page},
		{"a team's forecast, as an Admin", totals(ana, base.Query{Object: "opportunity", Filters: []base.Filter{{Field: "close_date", Op: ">=", Value: "2026-04-01"}, {Field: "close_date", Op: "<", Value: "2026-07-01"},
			{Field: "owner_id", Op: "in", Value: []any{2, 7, 12}}}}, []string{"amount"}, "forecast_category"), "record_owner", false, page},
		{"a pipeline's board", totals(ana, base.Query{Object: "opportunity", Filters: []base.Filter{{Field: "stage_id", Op: "in", Value: []any{1, 2, 3, 4, 5, 6, 7}}}}, []string{"amount"}, "stage_id"), "", true, scan},
		{"a duplicate by email", list(ana, base.Query{Object: "contact", Filters: []base.Filter{{Field: "email", Op: "=", Value: "dana7@acme.example"}}, Limit: 5}), "person_email", false, page},
		{"a duplicate by name at an account", list(ana, base.Query{Object: "contact", Filters: []base.Filter{{Field: "name", Op: "=", Value: "Dana 7"}, {Field: "account_id", Op: "=", Value: 1035}}, Limit: 5}), "person_account", false, page},
		{"a duplicate rule's lookup", func() (string, []any) { return base.AlikeSQL, []any{1, 42, 1035, 3, 5} }, "k USING PRIMARY KEY (rule_id=? AND hash=?)", false, page},
		{"what a rule keeps of a record", func() (string, []any) { return base.KeptSQL, []any{1035, 1} }, "same_key_record", false, page},
		{"a stage's path", func() (string, []any) { return base.PathSQL(opportunity, opportunity.Field("stage_id"), 140002) }, "field_history_record", false, page},
		{"a slice of the score", func() (string, []any) {
			query, args, err := e.TallySQL(c, c.ByName["person"], []base.PointRule{{Criteria: `NOT(ISBLANK(email))`, Points: 5}, {Each: "campaign_member.person_id", Points: 1}},
				"r.id > :after", sql.Named("after", 120000))
			ok(t, err)
			return query, args
		}, "INTEGER PRIMARY KEY (rowid>?)", false, 10 * page},
		{"a campaign's members by status", totals(ana, base.Query{Object: "campaign_member", Filters: []base.Filter{{Field: "campaign_id", Op: "=", Value: 350001}}}, nil, "status"), "campaign_member_by_status", false, page},
		{"an account's open deals", list(ana, base.Query{Object: "opportunity", Filters: []base.Filter{{Field: "account_id", Op: "=", Value: 1500}, {Field: "is_closed", Op: "=", Value: false}}}), "opportunity_account", false, page},
		{"an account's children, a level of its family", list(ana, base.Query{Object: "account", Fields: []string{"name", "parent_id"}, Sort: []string{"name"},
			Filters: []base.Filter{{Field: "parent_id", Op: "in", Value: []any{1500, 1501, 1502}}}}), "account_parent", false, page},
		{"a family's open deals", totals(ana, base.Query{Object: "opportunity", Filters: []base.Filter{{Field: "account_id", Op: "in", Value: []any{1500, 1501, 1502}}, {Field: "is_closed", Op: "=", Value: false}}}, []string{"amount"}, ""), "opportunity_account", false, page},
		// An agent's company data: the accounts with a company field blank, by their open
		// pipeline and then the newest, and how many there are. Each reads every account.
		{"accounts with company data blank", gaps(&manager, false), "", true, scan},
		{"how many accounts have company data blank", gaps(&manager, true), "", true, scan},
		// A rep's prospecting queue: their 400 contacts, each with its cues worked out.
		{"a rep's contacts to prospect", queue(&rep, false), "record_owner", false, scan},
		{"how many contacts a rep has to prospect", queue(&rep, true), "record_owner", false, scan},
		{"a deal's open tasks", list(ana, base.Query{Object: "task", Filters: []base.Filter{{Field: "what_id", Op: "=", Value: 140002}, {Field: "completed_at", Op: "blank", Value: nil}}, Sort: []string{"due_date"}}), "task_what", false, page},
		{"a team's open tasks, with what its teams hold", list(&manager, base.Query{Object: "task", Scope: "team", Crew: []int64{2, 7, 12}, Filters: []base.Filter{{Field: "completed_at", Op: "blank", Value: nil}}, Sort: []string{"due_date"}}),
			"MULTI-INDEX OR, record_owner, record_team", false, page},
		{"a roll-up", func() (string, []any) {
			query, args, err := e.RollupSQL(c, opportunity.Field("amount"), 140002)
			ok(t, err)
			return query, args
		}, "line_item_opportunity", false, page},
		{"when work falls due next", func() (string, []any) { return e.NextDueSQL(), nil }, "job_due, outbox_waiting, task_reminder, enrolment_due, sla_timer_due", false, page},
	} {
		query, args := shape.build()
		plan := e.plan(t, query, args)
		for _, index := range strings.Split(shape.index, ", ") {
			if !strings.Contains(plan, index) {
				t.Errorf("%s is no longer answered by %s:\n%s", shape.name, index, plan)
			}
		}
		for _, line := range strings.Split(plan, "\n") {
			if (line == "SCAN r" || line == "SCAN t" || strings.HasPrefix(line, "SCAN t USING INDEX") || strings.HasPrefix(line, "SCAN record")) && !shape.whole {
				t.Errorf("%s reads a whole table:\n%s", shape.name, plan)
			}
		}
		e.within(t, shape.name, query, args, shape.most)
	}

	if !testing.Short() {
		speed(t, e, matrix)
	}
	talkPlans(t, e)
}

func speed(t *testing.T, e *Engine, matrix base.Report) {
	const toReport, toWrite = 2 * time.Second, 20 * time.Millisecond
	// A report over the 100,000 accounts, from the question to its figures and totals: the
	// statement, and the adding up of its 900 cells here. It is to answer in 2 seconds on the
	// smallest plan; here it is held to that, and what it took is said. Measured inside an
	// app's limits (a Linux container of 512 MB with no swap, one CPU, GOMEMLIMIT=400MiB, on
	// 2026-12-06): 1.34 s, and the whole test's peak memory, page cache of the file included,
	// was 212 MB.
	var answer *base.Answer
	asked := within(toReport, func() { answer = must(e.Report(ctx, ana, matrix))(t) })
	if answer.Count != 100000 || len(answer.Rows) != 3 || len(answer.Rows[0].Children) < 30 || len(answer.Columns) != 3 {
		t.Errorf("the matrix of every account: %d accounts in %d groups by %d columns", answer.Count, len(answer.Rows), len(answer.Columns))
	}
	t.Logf("a report over 100,000 rows, two by one, with three figures: %s", asked.Round(time.Millisecond))
	if asked > toReport {
		t.Errorf("a report over 100,000 rows took %s", asked)
	}

	// A write: a change to a tracked field and to the name, so with its line of history and
	// its row in search written again; then a new record.
	n := 0
	change := within(toWrite, func() {
		n++
		ok(t, e.Update(ctx, ana, "opportunity", int64(140001+n), map[string]any{"name": fmt.Sprint("Renewal ", n), "stage_id": 2 + n%3}, nil))
	})
	create := within(toWrite, func() {
		n++
		must(e.Create(ctx, ana, "account", map[string]any{"name": fmt.Sprint("New account ", n), "industry": "Retail", "f001__c": "x"}))(t)
	})
	t.Logf("a change with history and search: %s; a new record: %s", change.Round(10*time.Microsecond), create.Round(10*time.Microsecond))
	if change > toWrite || create > toWrite {
		t.Errorf("a write took %s and %s", change, create)
	}
}

// within holds a statement to a number of SQLite's steps, on the whole file.
func (e *Engine) within(t testing.TB, name, query string, args []any, most int) {
	t.Helper()
	if testing.Short() {
		return
	}
	if steps := e.steps(t, query, args); steps > most {
		t.Errorf("%s takes %d steps of SQLite; it is to stay under %d:\n%s", name, steps, most, e.plan(t, query, args))
	}
}

func (e *Engine) steps(t testing.TB, query string, args []any) (steps int) {
	t.Helper()
	named := make([]driver.NamedValue, len(args))
	for i, a := range args {
		if n, ok := a.(sql.NamedArg); ok {
			named[i].Name, a = n.Name, n.Value
		}
		named[i].Ordinal, named[i].Value = i+1, must(driver.DefaultParameterConverter.ConvertValue(a))(t)
	}
	conn := must(e.DB().Conn(ctx))(t)
	defer conn.Close()
	ok(t, conn.Raw(func(dc any) error {
		rows, err := dc.(driver.QueryerContext).QueryContext(ctx, query, named)
		if err != nil {
			return err
		}
		defer rows.Close()
		for row := make([]driver.Value, len(rows.Columns())); err == nil; {
			err = rows.Next(row)
		}
		if err != io.EOF {
			return err
		}
		tls := libc.NewTLS()
		defer tls.Close()
		steps = int(sqlite3.Xsqlite3_stmt_status(tls, sqlite3.Xsqlite3_next_stmt(tls, base.Handle(dc), 0), sqlite3.SQLITE_STMTSTATUS_VM_STEP, 0))
		return nil
	}))
	return steps
}
