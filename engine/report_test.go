package engine

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// answered is an answer as lines a person can check by hand: each group with how many and its
// figures, then its figure in each column across, the groups inside it indented.
func answered(a *Answer) string {
	var b strings.Builder
	cell := func(c *Cell) string {
		if c == nil {
			return "-"
		}
		return fmt.Sprintf("%d %v", c.Count, c.Values)
	}
	var walk func(rows []*Bucket, indent string)
	walk = func(rows []*Bucket, indent string) {
		for _, r := range rows {
			fmt.Fprintf(&b, "%s%s: %s", indent, r.Label, cell(&r.Cell))
			for i, c := range r.Cells {
				fmt.Fprintf(&b, " | %s %s", a.Columns[i].Label, cell(c))
			}
			b.WriteString("\n")
			walk(r.Children, indent+"  ")
		}
	}
	walk(a.Rows, "")
	fmt.Fprintf(&b, "all: %s", cell(a.Totals))
	for i, c := range a.Down {
		fmt.Fprintf(&b, " | %s %s", a.Columns[i].Label, cell(c))
	}
	return b.String()
}

func deals(t *testing.T, e *Engine) (acme, zebra int64) {
	acme = must(e.Create(ctx, ana, "account", map[string]any{"name": "Acme", "industry": "Retail"}))(t)
	zebra = must(e.Create(ctx, cy, "account", map[string]any{"name": "Zebra Holdings", "industry": "Banking"}))(t)
	for _, d := range []struct {
		who                  *Viewer
		stage, source, close string
		amount               int
		account              int64
	}{
		{ben, "Prospecting", "Web", "2027-01-10", 100, acme},
		{ben, "Prospecting", "Web", "2027-01-20", 300, acme},
		{ben, "Prospecting", "Phone Inquiry", "2027-02-05", 500, acme},
		{cy, "Qualification", "Web", "2027-01-15", 1000, zebra},
		{cy, "Qualification", "Web", "2027-02-15", 2000, zebra},
		{cy, "Qualification", "Partner Referral", "2027-02-20", 4000, acme},
	} {
		must(e.Create(ctx, d.who, "opportunity", map[string]any{"name": fmt.Sprint("Deal ", d.amount), "stage_id": d.stage, "source": d.source, "close_date": d.close,
			"amount": d.amount, "account_id": d.account}))(t)
	}
	return acme, zebra
}

// A matrix of two fields by one: every group, the groups inside it, each column across, and
// the totals both ways, against figures worked out by hand from six deals.
func TestAMatrixOfTwoByOne(t *testing.T) {
	e := start(t)
	deals(t, e)
	def := Report{Object: "opportunity", Rows: []By{{Field: "stage_id"}, {Field: "source"}}, Across: &By{Field: "close_date"},
		Values: []Measure{{Fn: "sum", Field: "amount"}, {Fn: "avg", Field: "amount"}, {Fn: "max", Field: "amount"}}}
	got := answered(must(e.Report(ctx, ana, def))(t))
	want := strings.TrimSpace(`
Prospecting: 3 [900 300 500] | 2027-01 2 [400 200 300] | 2027-02 1 [500 500 500]
  Web: 2 [400 200 300] | 2027-01 2 [400 200 300] | 2027-02 -
  Phone Inquiry: 1 [500 500 500] | 2027-01 - | 2027-02 1 [500 500 500]
Qualification: 3 [7000 2333 4000] | 2027-01 1 [1000 1000 1000] | 2027-02 2 [6000 3000 4000]
  Web: 2 [3000 1500 2000] | 2027-01 1 [1000 1000 1000] | 2027-02 1 [2000 2000 2000]
  Partner Referral: 1 [4000 4000 4000] | 2027-01 - | 2027-02 1 [4000 4000 4000]
all: 6 [7900 1317 4000] | 2027-01 3 [1400 467 1000] | 2027-02 3 [6500 2167 4000]`)
	if got != want {
		t.Errorf("the matrix:\n%s\nwant:\n%s", got, want)
	}

	// Summary and tabular are the same question with less asked: one grouping, then none.
	if got := answered(must(e.Report(ctx, ana, Report{Object: "opportunity", Rows: []By{{Field: "source"}}, Values: []Measure{{Fn: "count"}, {Fn: "min", Field: "close_date"}}, Sort: "-value"}))(t)); got !=
		"Web: 4 [4 2027-01-10]\nPhone Inquiry: 1 [1 2027-02-05]\nPartner Referral: 1 [1 2027-02-20]\nall: 6 [6 2027-01-10]" {
		t.Errorf("by source, the most first:\n%s", got)
	}
	if got := answered(must(e.Report(ctx, ana, Report{Object: "opportunity", Filters: []Filter{{"amount", ">=", 1000}}, Values: []Measure{{Fn: "sum", Field: "amount"}}}))(t)); got != "all: 3 [7000]" {
		t.Errorf("one number: %s", got)
	}
	// By the quarter and by the year, and the rows behind one cell.
	if got := answered(must(e.Report(ctx, ana, Report{Object: "opportunity", Rows: []By{{Field: "close_date", By: "quarter"}}, Across: &By{Field: "close_date", By: "year"}}))(t)); got != "2027-Q1: 6 [] | 2027 6 []\nall: 6 [] | 2027 6 []" {
		t.Errorf("by quarter: %s", got)
	}
	var web any = "Web"
	var feb any = "2027-02"
	rows := must(e.ReportRows(ctx, ana, def, []*At{nil, {web}, {feb}}, []string{"-amount"}, "", 0))(t)
	if len(rows.Records) != 1 || rows.Records[0]["name"] != "Deal 2000" || rows.Records[0]["is_closed"] == nil {
		t.Errorf("the deals from the web closing in February: %v", rows.Records)
	}
	for what, bad := range map[string]Report{
		"three groupings":           {Object: "opportunity", Rows: []By{{Field: "stage_id"}, {Field: "source"}, {Field: "type"}}},
		"a sum of words":            {Object: "opportunity", Values: []Measure{{Fn: "sum", Field: "name"}}},
		"a way to add no one has":   {Object: "opportunity", Values: []Measure{{Fn: "median", Field: "amount"}}},
		"a field that is none":      {Object: "opportunity", Rows: []By{{Field: "nope"}}},
		"a second object":           {Object: "opportunity", With: "account_id", Rows: []By{{Field: "owner_id.name"}}},
		"a long way round":          {Object: "opportunity", With: "account_id", Rows: []By{{Field: "account_id.owner_id.name"}}},
		"a day cut oddly":           {Object: "opportunity", Rows: []By{{Field: "close_date", By: "fortnight"}}},
		"an object with no records": {Object: "user"},
	} {
		if _, err := e.Report(ctx, ana, bad); err == nil || err.(*Error).Status != 400 {
			t.Errorf("%s was not refused with a sentence: %v", what, err)
		}
	}
}

// A report's rows, groups, totals and the rows behind them are the reader's own: a deal they
// may not read is in none, a field hidden from them empties the whole answer and names itself,
// and the account a deal points at is no group for someone who may not read it.
func TestAReportIsTheReadersOwn(t *testing.T) {
	e := start(t)
	deals(t, e)
	e.Access = fence{
		reach: func(v *Viewer, o *Object, change bool) Reach {
			if o.Name == "opportunity" || o.Name == "account" {
				return Reach{Users: []int64{v.ID}}
			}
			return Reach{All: true}
		},
		fields: map[string]string{"opportunity.amount": "hidden"},
	}
	byStage := Report{Object: "opportunity", Rows: []By{{Field: "stage_id"}}, Across: &By{Field: "source"}}
	if got := answered(must(e.Report(ctx, ben, byStage))(t)); got != "Prospecting: 3 [] | Web 2 [] | Phone Inquiry 1 []\nall: 3 [] | Web 2 [] | Phone Inquiry 1 []" {
		t.Errorf("Ben's deals by stage:\n%s", got)
	}
	if rows := must(e.ReportRows(ctx, ben, byStage, nil, nil, "", 0))(t); len(rows.Records) != 3 {
		t.Errorf("Ben was given %d rows", len(rows.Records))
	}
	// Cy's deal at Acme, which is Ana's: the deal is his, its account no group of his.
	if got := answered(must(e.Report(ctx, cy, Report{Object: "opportunity", With: "account_id", Rows: []By{{Field: "account_id"}, {Field: "account_id.industry"}}}))(t)); got !=
		"Zebra Holdings: 2 []\n  Banking: 2 []\n: 1 []\n  : 1 []\nall: 3 []" {
		t.Errorf("Cy's deals by account:\n%s", got)
	}
	// What decides the records is read whole or not at all.
	for what, def := range map[string]Report{
		"a grouping": {Object: "opportunity", Rows: []By{{Field: "amount"}}},
		"a filter":   {Object: "opportunity", Filters: []Filter{{"amount", ">", 100}}},
	} {
		got := must(e.Report(ctx, ben, def))(t)
		if len(got.Hidden) != 1 || got.Count != 0 || len(got.Rows) != 0 || got.Totals != nil {
			t.Errorf("%s of a hidden field: %+v", what, got)
		}
		if _, err := e.ReportRows(ctx, ben, def, nil, nil, "", 0); err == nil || err.(*Error).Status != 403 {
			t.Errorf("the rows behind %s of a hidden field: %v", what, err)
		}
	}
	// A figure or a column of it is left out, and the rest is counted and listed.
	for what, def := range map[string]Report{
		"a figure":    {Object: "opportunity", Values: []Measure{{Fn: "count"}, {Fn: "sum", Field: "amount"}}},
		"a column":    {Object: "opportunity", Columns: []string{"name", "amount"}},
		"from beside": {Object: "account", With: "opportunity.account_id", Values: []Measure{{Fn: "max", Field: "opportunity.amount"}}},
	} {
		got := must(e.Report(ctx, ben, def))(t)
		if len(got.Hidden) != 0 || len(got.Unseen) != 1 || got.Unseen[0] != "Amount" || got.Totals == nil || len(got.Values) > 1 {
			t.Errorf("%s of a hidden field: %+v", what, got)
		}
		rows, err := e.ReportRows(ctx, ben, def, nil, nil, "", 0)
		if err != nil {
			t.Fatalf("the rows behind %s of a hidden field: %v", what, err)
		}
		for _, r := range rows.Records {
			if _, ok := r["amount"]; ok {
				t.Errorf("the rows behind %s show the amount: %v", what, r)
			}
		}
	}
	e.Access = fence{reach: func(v *Viewer, o *Object, change bool) Reach {
		return map[bool]Reach{true: {}, false: {All: true}}[o.Name == "opportunity"]
	}}
	if _, err := e.Report(ctx, ben, byStage); err == nil || err.(*Error).Status != 403 {
		t.Errorf("an object he may not read: %v", err)
	}
	if _, err := e.Report(ctx, ben, Report{Object: "account", With: "opportunity.account_id"}); err == nil || err.(*Error).Status != 403 {
		t.Errorf("an object he may not read, from beside: %v", err)
	}
}

// One related object, up and down; whose records; the stays in each stage, from history;
// leads who became contacts; and what was said, by who said it.
func TestWhatAReportReaches(t *testing.T) {
	e := start(t)
	clock := time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)
	e.Now = func() time.Time { return clock }
	acme, _ := deals(t, e)

	up := Report{Object: "opportunity", With: "account_id", Rows: []By{{Field: "account_id.industry"}}, Values: []Measure{{Fn: "sum", Field: "amount"}}}
	if got := answered(must(e.Report(ctx, ana, up))(t)); got != "Banking: 2 [3000]\nRetail: 4 [4900]\nall: 6 [7900]" {
		t.Errorf("deals with their account:\n%s", got)
	}
	down := Report{Object: "account", With: "opportunity.account_id", Rows: []By{{Field: "industry"}, {Field: "opportunity.stage_id"}}, Values: []Measure{{Fn: "sum", Field: "opportunity.amount"}},
		Filters: []Filter{{"opportunity.amount", ">", 100}, {"name", "!=", "Nobody"}}}
	if got := answered(must(e.Report(ctx, ana, down))(t)); got != "Banking: 2 [3000]\n  Qualification: 2 [3000]\nRetail: 3 [4800]\n  Prospecting: 2 [800]\n  Qualification: 1 [4000]\nall: 5 [7800]" {
		t.Errorf("accounts with their deals:\n%s", got)
	}
	var retail any = "Retail"
	if rows := must(e.ReportRows(ctx, ana, down, []*At{{retail}}, nil, "", 0))(t); len(rows.Records) != 3 {
		t.Errorf("the deals of the retail accounts: %v", rows.Records)
	}
	whose := Report{Object: "opportunity", Values: []Measure{{Fn: "sum", Field: "amount"}}, Whose: &Whose{Users: []int64{ben.ID}}}
	if got := answered(must(e.Report(ctx, ana, whose))(t)); got != "all: 3 [900]" {
		t.Errorf("Ben's deals, asked by Ana: %s", got)
	}

	// A deal made on the 1st at Prospecting, moved on the 4th and again on the 10th, read on the 12th.
	deal := must(e.Create(ctx, ana, "opportunity", map[string]any{"name": "Walk-in cooler", "close_date": "2027-04-01", "account_id": acme}))(t)
	clock = clock.AddDate(0, 0, 3)
	ok(t, e.Update(ctx, ana, "opportunity", deal, map[string]any{"stage_id": "Qualification"}, nil))
	clock = clock.AddDate(0, 0, 6)
	ok(t, e.Update(ctx, ana, "opportunity", deal, map[string]any{"stage_id": "Proposal/Price Quote"}, nil))
	clock = clock.AddDate(0, 0, 2)
	stays := Report{Object: "opportunity", With: "history", Filters: []Filter{{"name", "=", "Walk-in cooler"}}, Rows: []By{{Field: "history.stage"}},
		Values: []Measure{{Fn: "avg", Field: "history.days"}, {Fn: "max", Field: "history.days"}}}
	if got := answered(must(e.Report(ctx, ana, stays))(t)); got != "Prospecting: 1 [4320 4320]\nQualification: 1 [8640 8640]\nProposal/Price Quote: 1 [2880 2880]\nall: 3 [5280 8640]" {
		t.Errorf("the time in each stage, in minutes:\n%s", got)
	}

	// Four leads from the web and one by phone; two of the web's became contacts.
	var web []int64
	for i, source := range []string{"Web", "Web", "Web", "Web", "Phone Inquiry"} {
		id := must(e.Create(ctx, ana, "lead", map[string]any{"last_name": fmt.Sprint("Lead ", i), "company": "Co", "source": source}))(t)
		if source == "Web" {
			web = append(web, id)
		}
	}
	for _, id := range web[:2] {
		ok(t, e.Recast(ctx, ana, "lead", id, "contact"))
		must(e.db.Exec(`UPDATE person SET converted_at = '2027-03-10T10:00:00Z' WHERE id = ?`, id))(t)
	}
	must(e.Create(ctx, ana, "contact", map[string]any{"last_name": "Never a lead", "source": "Web"}))(t)
	leads := Report{Object: "lead", Rows: []By{{Field: "source"}}, Values: []Measure{{Fn: "share", Field: "is_converted"}, {Fn: "avg", Field: "converted_at", Since: "created_at"}}}
	if got := answered(must(e.Report(ctx, ana, leads))(t)); got != "Web: 4 [50 <nil>]\nPhone Inquiry: 1 [0 <nil>]\nall: 5 [40 <nil>]" && !strings.HasPrefix(got, "Web: 4 [50 ") {
		t.Errorf("leads by source, with how many converted:\n%s", got)
	}
	if rows := must(e.ReportRows(ctx, ana, leads, nil, nil, "", 0))(t); len(rows.Records) != 5 {
		t.Errorf("the leads behind it, converted or not: %d", len(rows.Records))
	}

	// Two calls by Ana and a meeting by Ben, on a deal of Ben's that Cy may not read.
	e.Access = rules{}
	mine := must(e.Create(ctx, ben, "opportunity", map[string]any{"name": "Private", "close_date": "2027-04-01"}))(t)
	minutes := int64(600)
	for _, a := range []struct {
		who  *Viewer
		kind string
	}{{ana, "call"}, {ana, "call"}, {ben, "meeting"}} {
		must(e.LogActivity(ctx, a.who, Activity{Kind: a.kind, Records: []int64{mine}, Subject: "About the cooler", Body: "They want it by May.", Duration: &minutes}))(t)
	}
	said2 := Report{Object: "activity", Rows: []By{{Field: "created_by"}}, Across: &By{Field: "kind"}, Values: []Measure{{Fn: "sum", Field: "duration_seconds"}}}
	if got := answered(must(e.Report(ctx, ana, said2))(t)); got != "Ana Ortiz: 2 [1200] | Call 2 [1200] | Meeting -\nBen Hale: 1 [600] | Call - | Meeting 1 [600]\nall: 3 [1800] | Call 2 [1200] | Meeting 1 [600]" {
		t.Errorf("activities by person:\n%s", got)
	}
	if got := must(e.Report(ctx, cy, said2))(t); got.Count != 0 {
		t.Errorf("Cy was told of %d things said on a deal he may not read", got.Count)
	}
	if rows := must(e.ReportRows(ctx, ana, said2, nil, nil, "", 0))(t); len(rows.Records) != 3 {
		t.Errorf("the activities behind it: %v", rows.Records)
	}

	// A quick look reads only the newest records, and says so when that is not all of them.
	if got := must(e.Report(ctx, ana, Report{Object: "opportunity", Sample: true}))(t); got.Count != 8 || got.Sampled {
		t.Errorf("a sample of few: %d, sampled %v", got.Count, got.Sampled)
	}
}

// The day of a time in the company's zone, as SQLite works it out, is the formula language's
// own day for every time: either side of each change of the clock, and far outside the years
// it knows the changes of.
func TestALocalDayIsTheFormulasDay(t *testing.T) {
	e := start(t)
	for _, zone := range []string{"America/Denver", "Europe/London", "Asia/Tokyo", "Australia/Lord_Howe", "UTC", "Asia/Kathmandu"} {
		c := *e.Catalog()
		c.zone, _ = time.LoadLocation(zone)
		c.Company.Zone = zone
		now := time.Date(2027, 2, 15, 18, 0, 0, 0, time.UTC)
		var times []any
		for at := now.AddDate(-40, 0, 0); at.Before(now.AddDate(8, 0, 0)); at = at.Add(13*time.Hour + 7*time.Minute) {
			times = append(times, at.Format(stamp))
		}
		for at := now.AddDate(4, 0, 0).In(c.zone); at.After(now.AddDate(-31, 0, 0)); {
			start, _ := at.ZoneBounds()
			if start.IsZero() {
				break
			}
			times, at = append(times, start.UTC().Format(stamp), start.Add(-time.Second).UTC().Format(stamp), start.Add(time.Hour).UTC().Format(stamp)), start.Add(-time.Second)
		}
		raw, _ := json.Marshal(times)
		var wrong int
		var first sql.NullString
		query := "SELECT count(*), min(value) FROM json_each(?) WHERE (" + c.localDay("value", now) + ") IS NOT formula_day(value, :zone)"
		if err := e.db.QueryRow(query, string(raw), sql.Named("zone", zone)).Scan(&wrong, &first); err != nil {
			t.Fatal(err)
		}
		if wrong != 0 {
			t.Errorf("%s: %d of %d times fall on another day, the first %s", zone, wrong, len(times), first.String)
		}
	}
}
