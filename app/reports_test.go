package app

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

// figures is a report's answer as lines a person can check by hand: each group with how many
// records and its figures, then its figure in each column across; the groups inside it
// indented; and the totals.
func figures(answer map[string]any) string {
	var b strings.Builder
	columns, _ := answer["columns"].([]any)
	cell := func(c any) string {
		m, _ := c.(map[string]any)
		if m == nil {
			return "-"
		}
		values := []string{}
		for _, v := range m["values"].([]any) {
			if f, ok := v.(float64); ok {
				values = append(values, strconv.FormatFloat(f, 'f', -1, 64))
			} else {
				values = append(values, fmt.Sprint(v))
			}
		}
		return fmt.Sprintf("%v [%s]", m["count"], strings.Join(values, " "))
	}
	across := func(cells any) {
		list, _ := cells.([]any)
		for i, c := range list {
			fmt.Fprintf(&b, " | %s %s", columns[i].(map[string]any)["label"], cell(c))
		}
	}
	var walk func(rows []any, indent string)
	walk = func(rows []any, indent string) {
		for _, r := range rows {
			row := r.(map[string]any)
			fmt.Fprintf(&b, "%s%s: %s", indent, row["label"], cell(row))
			across(row["cells"])
			b.WriteString("\n")
			children, _ := row["children"].([]any)
			walk(children, indent+"  ")
		}
	}
	walk(answer["rows"].([]any), "")
	fmt.Fprintf(&b, "all: %s", cell(answer["totals"]))
	across(answer["down"])
	return b.String()
}

// Each ready-made report equals figures worked out by hand from a fixed set of records: the
// deals, leads and activities of four people, read on Monday 15 February 2027. The support
// reports are read from what the desk itself writes, in desk_reports_test.go.
func TestEachReadyMadeReportByHand(t *testing.T) {
	c := start(t)
	c.roster(ana, ben, rep, cy)
	now := time.Date(2027, 2, 15, 18, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) { c.e.Now = func() time.Time { return now.Add(-d) } }
	day := 24 * time.Hour
	make := func(who signed, object string, values map[string]any) float64 {
		t.Helper()
		return c.get(who, "POST", "/api/records/"+object, map[string]any{"values": values})["id"].(float64)
	}

	// Eleven deals, ten of them made ten days ago in the stage they are in.
	ago(10 * day)
	deals := map[string]float64{}
	for _, d := range []struct {
		name, stage, close string
		who                signed
		amount             int
		more               map[string]any
	}{
		{"O1", "Prospecting", "2027-02-20", ben, 1000, nil},
		{"O2", "Prospecting", "2027-03-10", ben, 2000, nil},
		{"O3", "Negotiation/Review", "2027-04-15", rep, 4000, nil},
		{"O4", "Proposal/Price Quote", "2027-06-30", rep, 8000, nil},
		{"W1", "Closed Won", "2027-01-12", ben, 10000, nil},
		{"W2", "Closed Won", "2027-02-03", ben, 20000, nil},
		{"W3", "Closed Won", "2027-02-04", rep, 40000, nil},
		{"L1", "Closed Lost", "2027-01-20", ben, 500, map[string]any{"closed_reason": "Price"}},
		{"L2", "Closed Lost", "2027-02-10", rep, 700, map[string]any{"closed_reason": "Price"}},
		{"L3", "Closed Lost", "2027-02-11", rep, 900, map[string]any{"closed_reason": "Timing"}},
	} {
		values := map[string]any{"name": d.name, "stage_id": d.stage, "close_date": d.close, "amount": d.amount}
		for k, v := range d.more {
			values[k] = v
		}
		deals[d.name] = make(d.who, "opportunity", values)
	}
	ago(200 * day)
	make(ben, "opportunity", map[string]any{"name": "X1", "stage_id": "Closed Won", "close_date": "2026-10-01", "amount": 99})
	// O2 moved on four days ago: six days at Prospecting, four at Qualification.
	ago(4 * day)
	c.get(ben, "PATCH", fmt.Sprint("/api/records/opportunity/", deals["O2"]), map[string]any{"values": map[string]any{"stage_id": "Qualification"}})

	// Seven leads: three from the web and one of them converted, two by phone, one referred
	// and converted, and one from the web too long ago to count.
	ago(3 * day)
	var leads []float64
	for _, source := range []string{"Web", "Web", "Web", "Phone Inquiry", "Phone Inquiry", "Partner Referral"} {
		leads = append(leads, make(ben, "lead", map[string]any{"last_name": fmt.Sprint("Lead ", len(leads)), "company": fmt.Sprint("Company ", len(leads)), "source": source}))
	}
	ago(120 * day)
	make(ben, "lead", map[string]any{"last_name": "Old", "company": "Old Co", "source": "Web"})
	ago(day)
	for _, lead := range []float64{leads[0], leads[5]} {
		c.get(ben, "POST", fmt.Sprint("/api/leads/", lead, "/convert"), map[string]any{})
	}

	// Activities: Ben's two calls and a meeting and Bo's call in the last month, and a call of Ben's before it.
	ago(0)
	for _, a := range []struct {
		who  signed
		kind string
		days int
	}{{ben, "call", 1}, {ben, "call", 2}, {ben, "meeting", 3}, {rep, "call", 4}, {ben, "call", 40}} {
		if status, said, _ := c.ask(a.who, "POST", fmt.Sprint("/api/records/opportunity/", deals[map[bool]string{true: "O3", false: "O1"}[a.who.ID == rep.ID]], "/activities"),
			map[string]any{"kind": a.kind, "subject": "About the order", "body": "Spoke.", "duration_seconds": 300, "occurred_at": now.AddDate(0, 0, -a.days).Format(time.RFC3339)}); status != 200 {
			t.Fatalf("an activity: %d %s", status, said)
		}
	}

	ago(0)

	ids := map[string]float64{}
	for _, r := range c.get(ana, "GET", "/api/reports", nil)["reports"].([]any) {
		ids[r.(map[string]any)["template"].(string)] = r.(map[string]any)["id"].(float64)
	}
	for template, want := range map[string]string{
		"pipeline_by_stage": "Prospecting: 1 [1000 100]\nQualification: 1 [2000 400]\nProposal/Price Quote: 1 [8000 6000]\nNegotiation/Review: 1 [4000 3600]\nall: 4 [15000 10100]",
		"forecast_by_month": "2027-01: 1 [10000] | Pipeline - | Best Case - | Commit - | Closed 1 [10000]\n" +
			"2027-02: 3 [61000] | Pipeline 1 [1000] | Best Case - | Commit - | Closed 2 [60000]\n" +
			"2027-03: 1 [2000] | Pipeline 1 [2000] | Best Case - | Commit - | Closed -\n" +
			"2027-04: 1 [4000] | Pipeline - | Best Case - | Commit 1 [4000] | Closed -\n" +
			"2027-06: 1 [8000] | Pipeline - | Best Case 1 [8000] | Commit - | Closed -\n" +
			"all: 7 [85000] | Pipeline 2 [3000] | Best Case 1 [8000] | Commit 1 [4000] | Closed 3 [70000]",
		"won_by_week":   "2027-01-10: 1 [10000]\n2027-01-31: 2 [60000]\nall: 3 [70000]",
		"won_by_person": "Bo Rhee: 1 [40000]\nBen Hale: 2 [30000]\nall: 3 [70000]",
		"won_lost_by_reason": ": 3 [3 70000] | Closed Won 3 [3 70000] | Closed Lost -\nPrice: 2 [2 1200] | Closed Won - | Closed Lost 2 [2 1200]\n" +
			"Timing: 1 [1 900] | Closed Won - | Closed Lost 1 [1 900]\nall: 6 [6 72100] | Closed Won 3 [3 70000] | Closed Lost 3 [3 2100]",
		"leads_by_source":      "Web: 3 [3 33.3]\nPhone Inquiry: 2 [2 0]\nPartner Referral: 1 [1 100]\nall: 6 [6 33.3]",
		"activities_by_person": "Ben Hale: 3 [3] | Call 2 [2] | Meeting 1 [1]\nBo Rhee: 1 [1] | Call 1 [1] | Meeting -\nall: 4 [4] | Call 3 [3] | Meeting 1 [1]",
		// Eight days, four and ten, in minutes: 40 days over 5 stays is 11,520 minutes each. A
		// won or lost deal stopped there: those are no stays.
		"time_in_stage": "Prospecting: 2 [11520]\nQualification: 1 [5760]\nProposal/Price Quote: 1 [14400]\nNegotiation/Review: 1 [14400]\nall: 5 [11520]",
	} {
		t.Run(template, func(t *testing.T) {
			if ids[template] == 0 {
				t.Fatal("there is no such ready-made report")
			}
			if got := figures(c.get(ana, "GET", fmt.Sprint("/api/reports/run?id=", ids[template]), nil)); got != want {
				t.Errorf("as Ana:\n%s\nby hand:\n%s", got, want)
			}
		})
	}
	if len(ids) != len(readyReports) {
		t.Errorf("%d ready-made reports are listed, of %d", len(ids), len(readyReports))
	}

	// A dashboard's period and whose are put on a tile as it is read: Ben's, last month.
	if got := figures(c.get(ana, "GET", fmt.Sprint("/api/reports/run?period=last_month&whose=user:", userID(c, ben), "&id=", ids["won_by_week"]), nil)); got != "2027-01-10: 1 [10000]\nall: 1 [10000]" {
		t.Errorf("what Ben won last month:\n%s", got)
	}
	// And each person their own rows: a deal is private, so Bo's pipeline is Bo's two.
	if got := figures(c.get(rep, "GET", fmt.Sprint("/api/reports/run?id=", ids["pipeline_by_stage"]), nil)); got != "Proposal/Price Quote: 1 [8000 6000]\nNegotiation/Review: 1 [4000 3600]\nall: 2 [12000 9600]" {
		t.Errorf("Bo's pipeline:\n%s", got)
	}
	// Against the quota: the people a tile is of, over its period.
	for month, amount := range map[string]int{"2027-01-01": 30000, "2027-02-01": 30000, "2027-03-01": 40000} {
		c.ask(ana, "PUT", "/api/forecast/quotas", map[string]any{"user_id": userID(c, ben), "month_date": month, "amount": amount})
	}
	// The target says whose quotas it adds up, so it can be added up by hand.
	if got := c.get(ana, "GET", fmt.Sprint("/api/reports/run?period=this_quarter&target=quota&id=", ids["won_by_week"]), nil); got["target"] != float64(100000) || got["from"] != "2027-01-01" || got["to"] != "2027-04-01" ||
		fmt.Sprint(got["quotas"]) != "[map[amount:100000 name:Ben Hale]]" {
		t.Errorf("won against the quota: target %v from %v to %v, of %v", got["target"], got["from"], got["to"], got["quotas"])
	}
	// Someone who is not Ben's manager is shown no quota of his: Bo's own tile has none to be against.
	if got := c.get(rep, "GET", fmt.Sprint("/api/reports/run?period=this_quarter&target=quota&id=", ids["won_by_week"]), nil); got["target"] != nil {
		t.Errorf("Bo was shown a quota that is Ben's: %v", got["target"])
	}
}

func userID(c *crm, who signed) int64 {
	var id int64
	c.DB.QueryRow(`SELECT id FROM _user WHERE llocal_id = ?`, who.ID).Scan(&id)
	return id
}

func ask(c *crm, who signed, def map[string]any, more string) (int, string) {
	raw, _ := json.Marshal(def)
	status, said, _ := c.ask(who, "GET", "/api/reports/run?definition="+url.QueryEscape(string(raw))+more, nil)
	return status, said
}

// A report is kept, opened, changed, exported and sent as its people may: a private one is
// its maker's, a shared one everyone's to open and its maker's to change, each sees their own
// rows in it, a hidden field empties it for whom it is hidden from, and its CSV is the same
// rows, with nothing a spreadsheet would run.
func TestReportsAreKeptRunExportedAndSent(t *testing.T) {
	c := start(t)
	c.roster(ana, ben, rep, vic)
	c.get(ana, "POST", "/api/setup/fields", map[string]any{"object": "opportunity", "label": "Margin", "type": "number"})
	if status, said, _ := c.ask(ana, "PATCH", "/api/setup/access/fields/opportunity/margin__c", map[string]any{"roles": map[string]string{"sales": "hidden"}}); status != 204 {
		t.Fatal(said)
	}
	for c.get(ana, "POST", "/api/work", nil)["more"] == true {
	}
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "=HYPERLINK(\"http://evil.example\")"}})
	for i, who := range []signed{ben, ben, rep, ana} {
		c.get(ana, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": fmt.Sprintf("+Deal %d", i), "amount": 100000 * (i + 1), "close_date": "2027-03-01",
			"account_id": acme["id"], "margin__c": 31337 + i, "next_step": "@call, \"soon\"", "owner_id": userID(c, who)}})
	}

	def := map[string]any{"object": "opportunity", "rows": []any{map[string]any{"field": "owner_id"}}, "values": []any{map[string]any{"fn": "sum", "field": "amount"}},
		"columns": []string{"name", "account_id", "amount", "next_step", "close_date"}}
	mine := c.get(ben, "POST", "/api/reports", map[string]any{"name": "My deals", "definition": def})
	if mine["folder"] != "" || mine["is_mine"] != true || mine["may_change"] != true {
		t.Errorf("a report kept as one's own: %v", mine)
	}
	path := fmt.Sprint("/api/reports/", mine["id"])
	if status, _, _ := c.ask(rep, "GET", path, nil); status != 404 {
		t.Errorf("Bo opened Ben's own report: %d", status)
	}
	if status, _, _ := c.ask(rep, "GET", fmt.Sprint("/api/reports/run?id=", mine["id"]), nil); status != 404 {
		t.Errorf("Bo ran Ben's own report: %d", status)
	}
	shared := c.get(ben, "PUT", path, map[string]any{"name": "Deals by owner", "folder": "Team reports", "definition": def})
	if shared["folder"] != "Team reports" {
		t.Errorf("a report put in a folder: %v", shared)
	}
	if status, said, _ := c.ask(rep, "PUT", path, map[string]any{"name": "Mine now", "definition": def}); status != 403 || !strings.Contains(said, "Ben Hale") {
		t.Errorf("Bo changed Ben's report: %d %s", status, said)
	}
	if status, _, _ := c.ask(rep, "DELETE", path, nil); status != 403 {
		t.Errorf("Bo deleted Ben's report: %d", status)
	}
	// Each their own rows: Ben, a Manager in Sales, reads his and Bo's and Ana's (they share a
	// team); Bo reads his own; Ana every one.
	ran := func(who signed) string {
		return figures(c.get(who, "GET", fmt.Sprint("/api/reports/run?id=", mine["id"]), nil))
	}
	if got := ran(rep); got != "Bo Rhee: 1 [300000]\nall: 1 [300000]" {
		t.Errorf("Bo's rows of a shared report:\n%s", got)
	}
	if got := ran(ana); got != "Ana Ortiz: 1 [400000]\nBen Hale: 2 [300000]\nBo Rhee: 1 [300000]\nall: 4 [1000000]" {
		t.Errorf("Ana's rows of it:\n%s", got)
	}
	if got := ran(vic); got != "all: 0 [0]" {
		t.Errorf("a Viewer's rows of it:\n%s", got)
	}

	// A field hidden from Sales: Ana's report on it answers Bo with its records counted and the
	// field's figure and column left out, whichever way it is read, and is not saved by him.
	secret := map[string]any{"object": "opportunity", "rows": []any{map[string]any{"field": "owner_id"}}, "values": []any{map[string]any{"fn": "sum", "field": "margin__c"}}, "columns": []string{"name", "margin__c"}}
	kept := c.get(ana, "POST", "/api/reports", map[string]any{"name": "Margins", "folder": "Team reports", "definition": secret})
	for _, how := range []string{"run", "rows", "export", "export?what=figures"} {
		sep := map[bool]string{true: "&", false: "?"}[strings.Contains(how, "?")]
		status, said, _ := c.ask(rep, "GET", fmt.Sprint("/api/reports/", how, sep, "id=", kept["id"]), nil)
		if strings.Contains(said, "3133") || strings.Contains(said, "125354") || strings.Contains(said, "Margin,") || status != 200 {
			t.Errorf("%s of a report on a field hidden from Bo: %d %s", how, status, said)
		}
		if how == "run" && (!strings.Contains(said, `"unseen":["Margin"]`) || !strings.Contains(said, `"rows":[{"value":3,"label":"Bo Rhee","count":1,"values":[]}]`)) {
			t.Errorf("what Bo is told of it: %s", said)
		}

	}
	if status, said, _ := c.ask(ana, "GET", fmt.Sprint("/api/reports/run?id=", kept["id"]), nil); status != 200 || !strings.Contains(said, "125354") {
		t.Errorf("Ana's margins: %d %s", status, said)
	}

	// Export: the same rows, streamed, with a cell a spreadsheet would run made text.
	read := func(who signed, path string) [][]string {
		t.Helper()
		status, said, _ := c.ask(who, "GET", path, nil)
		if status != 200 {
			t.Fatalf("%s: %d %s", path, status, said)
		}
		rows, err := csv.NewReader(strings.NewReader(said)).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	rows := read(rep, fmt.Sprint("/api/reports/export?id=", mine["id"]))
	if len(rows) != 2 || strings.Join(rows[0], "|") != "Opportunity Name|Account|Amount|Next Step|Close Date" ||
		strings.Join(rows[1], "|") != `'+Deal 2|'=HYPERLINK("http://evil.example")|3000.00|'@call, "soon"|2027-03-01` {
		t.Errorf("Bo's export: %q", rows)
	}
	if rows := read(ana, fmt.Sprint("/api/reports/export?id=", mine["id"])); len(rows) != 5 {
		t.Errorf("Ana's export has %d lines", len(rows))
	}
	if rows := read(ana, fmt.Sprint("/api/reports/export?what=figures&id=", mine["id"])); len(rows) != 4 || strings.Join(rows[2], "|") != "Ben Hale|2|3000.00" {
		t.Errorf("the figures, exported: %q", rows)
	}
	// Many rows are written a page at a time, every one once.
	for i := range 450 {
		c.get(ana, "POST", "/api/records/task", map[string]any{"values": map[string]any{"subject": fmt.Sprintf("Task %03d", i)}})
	}
	tasks, _ := json.Marshal(map[string]any{"object": "task", "columns": []string{"subject"}})
	if rows := read(ana, "/api/reports/export?definition="+url.QueryEscape(string(tasks))); len(rows) != 451 || rows[450][0] != "Task 449" {
		t.Errorf("450 tasks exported as %d lines", len(rows))
	}

	// What cannot be answered is refused with a sentence and never kept.
	for what, bad := range map[string]map[string]any{
		"an object that is none": {"object": "widget"},
		"a field that is none":   {"object": "opportunity", "rows": []any{map[string]any{"field": "nope"}}},
		"a sum of words":         {"object": "opportunity", "values": []any{map[string]any{"fn": "sum", "field": "name"}}},
	} {
		if status, said, _ := c.ask(ana, "POST", "/api/reports", map[string]any{"name": "Broken", "definition": bad}); status < 400 || status >= 500 || said == "" {
			t.Errorf("%s was kept or failed: %d %s", what, status, said)
		}
	}
	if status, _ := ask(c, rep, map[string]any{"object": "case"}, ""); status != 403 {
		t.Errorf("a report of an object Sales may not read: %d", status)
	}

	// Drilling: the rows behind one group, by the report's own names.
	at, _ := json.Marshal([]any{map[string]any{"value": userID(c, ben)}})
	behind := c.get(ana, "GET", fmt.Sprint("/api/reports/rows?id=", mine["id"], "&sort=-amount&at=", url.QueryEscape(string(at))), nil)["records"].([]any)
	if len(behind) != 2 || behind[0].(map[string]any)["name"] != "+Deal 1" || behind[0].(map[string]any)["_object"] != "opportunity" || behind[0].(map[string]any)["account_id.name"] == nil {
		t.Errorf("the deals behind Ben's bar: %v", behind)
	}
	// A group's value is one value: a list or an object in its place is refused, never run.
	for _, odd := range []any{[]any{"a", "b"}, map[string]any{"x": 1}} {
		at, _ := json.Marshal([]any{map[string]any{"value": odd}})
		if status, said, _ := c.ask(ana, "GET", fmt.Sprint("/api/reports/rows?id=", mine["id"], "&at=", url.QueryEscape(string(at))), nil); status != 400 {
			t.Errorf("the rows behind a group named by %v: %d %s", odd, status, said)
		}
	}

	// Sent on a schedule: to the bell of each person it goes to, once a sending, with a mail
	// waiting for a mailbox; a report that is one's own goes to oneself only.
	sched := fmt.Sprint(path, "/schedule")
	if got := c.get(ben, "GET", sched, nil); got["schedule"] != nil {
		t.Errorf("a report nobody sends: %v", got)
	}
	to := []int64{userID(c, ben), userID(c, rep)}
	set := c.get(ben, "PUT", sched, map[string]any{"every": "week", "hour": 8, "weekday": 1, "recipients": to})["schedule"].(map[string]any)
	if set["every"] != "week" || set["next_at"] == nil || set["mail"] != false {
		t.Errorf("a schedule set: %v", set)
	}
	next, _ := time.Parse(time.RFC3339, set["next_at"].(string))
	if next.Weekday() != time.Monday || next.Hour() != 8 || !next.After(time.Now()) || next.After(time.Now().AddDate(0, 0, 8)) {
		t.Errorf("the next Monday at eight: %v", next)
	}
	own := c.get(rep, "POST", "/api/reports", map[string]any{"name": "Just mine", "definition": def})
	if status, said, _ := c.ask(rep, "PUT", fmt.Sprint("/api/reports/", own["id"], "/schedule"), map[string]any{"every": "day", "hour": 7, "recipients": to}); status != 400 || !strings.Contains(said, "yours alone") {
		t.Errorf("one's own report sent to others: %d %s", status, said)
	}
	c.e.Now = func() time.Time { return next.Add(time.Minute) }
	for range 2 {
		for c.get(ana, "POST", "/api/work", nil)["more"] == true {
		}
	}
	for _, who := range []signed{ben, rep} {
		var told []any
		for _, n := range c.get(who, "GET", "/api/notifications", nil)["notifications"].([]any) {
			if n.(map[string]any)["kind"] == "report" {
				told = append(told, n)
			}
		}
		if len(told) != 1 || told[0].(map[string]any)["name"] != "Deals by owner" || told[0].(map[string]any)["report_id"] != mine["id"] {
			t.Errorf("%s's bell after the sending: %v", who.Name, told)
		}
	}
	var mails int
	var body string
	c.DB.QueryRow(`SELECT count(*), max(body) FROM outbox WHERE purpose = 'report' AND to_addresses = '["bo@northwind.example"]'`).Scan(&mails, &body)
	if mails != 1 || !strings.Contains(body, "1 opportunity") || !strings.Contains(body, "Amount: 3000.00") || strings.Contains(body, "10000") {
		t.Errorf("the mail that waits for Bo holds his own rows: %d, %q", mails, body)
	}
	var again string
	c.DB.QueryRow(`SELECT run_at FROM job WHERE kind = 'report_send'`).Scan(&again)
	if due, _ := time.Parse(time.RFC3339, again); !due.Equal(next.AddDate(0, 0, 7)) {
		t.Errorf("it is due again %s, a week on from %s", again, next)
	}
	if status, _, _ := c.ask(ben, "PUT", sched, map[string]any{}); status != 204 {
		t.Errorf("a schedule stopped: %d", status)
	}
	var jobs int
	if c.DB.QueryRow(`SELECT count(*) FROM job WHERE kind = 'report_send'`).Scan(&jobs); jobs != 0 {
		t.Errorf("%d sendings are still queued", jobs)
	}
	if status, _, _ := c.ask(ben, "DELETE", path, nil); status != 204 {
		t.Errorf("Ben deleted his report: %d", status)
	}

	// The tools: both read, and write nothing.
	if c.writes(func() {
		if text, failed := c.call(rep, "list_reports", nil); failed || !strings.Contains(text, `"template":"pipeline_by_stage"`) || strings.Contains(text, "Margins") == false {
			t.Errorf("list_reports: %.300s", text)
		}
		text, failed := c.call(rep, "run_report", map[string]any{"definition": `{"object": "opportunity", "rows": [{"field": "stage_id"}], "values": [{"fn": "sum", "field": "amount"}]}`})
		if failed || !strings.Contains(text, `"label":"Prospecting"`) || !strings.Contains(text, `"values":[300000]`) || strings.Contains(text, "1000000") {
			t.Errorf("run_report, as Bo: %.400s", text)
		}
		if text, failed := c.call(rep, "run_report", map[string]any{"id": kept["id"]}); failed || !strings.Contains(text, `"unseen":["Margin"]`) || strings.Contains(text, "3133") {
			t.Errorf("run_report of a hidden field, as Bo: %.300s", text)
		}
	}) {
		t.Error("a reading tool wrote to the file")
	}
}

func (c *crm) raw(who signed, path string) string {
	_, said, _ := c.ask(who, "GET", path, nil)
	return said
}

// The two ready-made dashboards are there from the start, a dashboard is made, arranged and
// deleted by its maker, a tile's report must be one its readers can open, and a tile of an
// object someone may not read is not theirs.
func TestDashboards(t *testing.T) {
	c := start(t)
	c.roster(ana, ben, rep, cy)
	list := c.get(ben, "GET", "/api/dashboards", nil)["list"].([]any)
	if len(list) != 2 || list[0].(map[string]any)["template"] != "sales" || list[1].(map[string]any)["name"] != "Support" || list[0].(map[string]any)["may_change"] != false {
		t.Fatalf("the dashboards a CRM starts with: %v", list)
	}
	sales := c.get(ben, "GET", fmt.Sprint("/api/dashboards/", list[0].(map[string]any)["id"]), nil)
	tiles := sales["tiles"].([]any)
	if len(tiles) != len(readyDashboards[0].Tiles) || tiles[0].(map[string]any)["width"] != float64(4) || tiles[0].(map[string]any)["report"].(map[string]any)["template"] != "won_by_week" {
		t.Errorf("the Sales dashboard's tiles: %v", tiles)
	}
	// Support, to someone in Support and to someone in Sales, who may read no case.
	support := fmt.Sprint("/api/dashboards/", list[1].(map[string]any)["id"])
	hers, his := c.get(cy, "GET", support, nil), c.get(rep, "GET", support, nil)
	if len(hers["tiles"].([]any)) != len(readyDashboards[1].Tiles) || hers["left_out"] != nil || len(his["tiles"].([]any)) != 0 || his["left_out"] != float64(len(readyDashboards[1].Tiles)) {
		t.Errorf("the Support dashboard for Cy: %v; for Bo: %v", hers, his)
	}

	reports := c.get(ben, "GET", "/api/reports", nil)["reports"].([]any)
	pick := func(template string) float64 {
		for _, r := range reports {
			if r.(map[string]any)["template"] == template {
				return r.(map[string]any)["id"].(float64)
			}
		}
		t.Fatal(template)
		return 0
	}
	mine := c.get(ben, "POST", "/api/dashboards", map[string]any{"name": "My week", "tiles": []any{
		map[string]any{"report_id": pick("pipeline_by_stage"), "width": 2}, map[string]any{"report_id": pick("won_by_person"), "title": "Leaders", "chart": map[string]any{"chart": "ring"}, "width": 9}}})
	path := fmt.Sprint("/api/dashboards/", mine["id"])
	if got := mine["tiles"].([]any); len(got) != 2 || got[1].(map[string]any)["title"] != "Leaders" || got[1].(map[string]any)["width"] != float64(4) || got[1].(map[string]any)["chart"].(map[string]any)["chart"] != "ring" {
		t.Errorf("a dashboard made: %v", mine)
	}
	if status, _, _ := c.ask(rep, "GET", path, nil); status != 404 {
		t.Errorf("Bo opened Ben's own dashboard: %d", status)
	}
	if status, _, _ := c.ask(ben, "POST", path+"/tiles", map[string]any{"report_id": pick("leads_by_source")}); status != 204 {
		t.Errorf("a tile added: %d", status)
	}
	// Arranged: the whole list, in its new order.
	now := c.get(ben, "GET", path, nil)["tiles"].([]any)
	order := []any{now[2], now[0]}
	if got := c.get(ben, "PUT", path, map[string]any{"name": "My week", "folder": "Team", "tiles": order})["tiles"].([]any); len(got) != 2 ||
		got[0].(map[string]any)["report"].(map[string]any)["template"] != "leads_by_source" {
		t.Errorf("a dashboard arranged: %v", got)
	}
	own := c.get(ben, "POST", "/api/reports", map[string]any{"name": "Only mine", "definition": map[string]any{"object": "opportunity"}})
	if status, said, _ := c.ask(ben, "POST", path+"/tiles", map[string]any{"report_id": own["id"]}); status != 400 || !strings.Contains(said, "yours alone") {
		t.Errorf("one's own report on a shared dashboard: %d %s", status, said)
	}
	for what, status := range map[string]int{"PUT": 403, "DELETE": 403} {
		if got, _, _ := c.ask(rep, what, path, map[string]any{"name": "Bo's now"}); got != status {
			t.Errorf("Bo's %s of Ben's shared dashboard: %d", what, got)
		}
	}
	if status, _, _ := c.ask(rep, "PUT", fmt.Sprint("/api/dashboards/", list[0].(map[string]any)["id"]), map[string]any{"name": "Mine"}); status != 403 {
		t.Errorf("Bo changed the ready-made dashboard: %d", status)
	}
	if status, _, _ := c.ask(ben, "DELETE", path, nil); status != 204 {
		t.Errorf("Ben deleted his dashboard: %d", status)
	}
	// Reports and Dashboards are places "Search or go to" knows.
	found := c.raw(rep, "/api/search?q=dash") + c.raw(rep, "/api/search?q=report+b")
	if !strings.Contains(found, `"name":"dashboards"`) || !strings.Contains(found, `"name":"reports"`) || !strings.Contains(found, "Report Builder") {
		t.Errorf("the places found: %s", found)
	}
}

// An average says how many records it was worked from where some had nothing to average (a deal
// with no amount is counted, not averaged), so a total of averages can be worked out from its
// rows; where every record had one, it says nothing more.
func TestAnAverageSaysWhatItIsOf(t *testing.T) {
	c := start(t)
	c.roster(ana)
	for _, amount := range []any{10000, 20000, nil, 40000} {
		stage := map[bool]int{true: 1, false: 2}[amount != 40000]
		c.get(ana, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Avgmark", "close_date": "2099-01-31", "amount": amount, "stage_id": stage}})
	}
	status, said := ask(c, ana, map[string]any{"object": "opportunity", "filters": []map[string]any{{"field": "name", "op": "=", "value": "Avgmark"}},
		"rows": []map[string]any{{"field": "stage_id"}}, "values": []map[string]any{{"fn": "avg", "field": "amount"}, {"fn": "sum", "field": "amount"}}}, "")
	var got struct {
		Rows []struct {
			Count      int
			Values, Of []any
		}
		Totals struct {
			Count      int
			Values, Of []any
		}
	}
	json.Unmarshal([]byte(said), &got)
	if status != 200 || len(got.Rows) != 2 || got.Totals.Count != 4 || fmt.Sprint(got.Totals.Values[0], got.Totals.Of) != "23333 [3 <nil>]" ||
		fmt.Sprint(got.Rows[0].Values[0], got.Rows[0].Of) != "15000 [2 <nil>]" || got.Rows[1].Of != nil {
		t.Errorf("an average of what has an amount: %d %s", status, said)
	}
}
