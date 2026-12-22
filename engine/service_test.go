package engine

import (
	"database/sql"
	"fmt"
	"strconv"
	"testing"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

var denver, _ = time.LoadLocation("America/Denver")

func local(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, denver)
	if err != nil {
		panic(err)
	}
	return t
}

// Business time across nights, weekends, a holiday and a change of clocks: nine to five,
// Monday to Friday, in Denver, with Thanksgiving off.
func TestBusinessTime(t *testing.T) {
	k := &base.OpenHours{Zone: denver, Off: [][2]string{{"2026-11-26", "2026-11-27"}}}
	for d := 1; d <= 5; d++ {
		k.Week[d] = [][2]int{{540, 1020}}
	}
	for _, c := range []struct {
		name, from, want string
		minutes          int
	}{
		{"within the day", "2026-12-02 10:00", "2026-12-02 11:00", 60},
		{"over the evening", "2026-12-02 16:30", "2026-12-03 09:30", 60},
		{"over the weekend", "2026-12-04 16:30", "2026-12-07 09:30", 60},
		{"a whole day over the weekend", "2026-12-04 16:30", "2026-12-07 16:30", 480},
		{"made on a Saturday", "2026-12-05 10:00", "2026-12-07 10:00", 60},
		{"made before opening", "2026-12-07 07:00", "2026-12-07 09:30", 30},
		{"made after closing", "2026-12-07 18:00", "2026-12-08 10:00", 60},
		{"over a holiday and its weekend", "2026-11-25 16:00", "2026-11-30 10:00", 120},
		{"over the change of clocks", "2026-10-30 16:30", "2026-11-02 09:30", 60},
		{"two weeks of hours", "2026-12-07 09:00", "2026-12-18 17:00", 80 * 60},
	} {
		got := k.Add(local(c.from).UTC(), time.Duration(c.minutes)*time.Minute)
		if !got.Equal(local(c.want)) {
			t.Errorf("%s: %d minutes from %s run out at %s, want %s", c.name, c.minutes, c.from, got.In(denver).Format("2006-01-02 15:04 Mon"), c.want)
		}
		if back := k.Between(local(c.from), got); back != time.Duration(c.minutes)*time.Minute {
			t.Errorf("%s: %s to %s counts %s, want %d minutes", c.name, c.from, c.want, back, c.minutes)
		}
	}
	var always *base.OpenHours
	if got := always.Add(local("2026-12-05 10:00"), time.Hour); !got.Equal(local("2026-12-05 11:00")) {
		t.Errorf("a clock that counts every minute: %s", got)
	}
}

// A case's promises, through everything that happens to a case: made at the end of a
// Friday, answered, waiting on the customer, written to again, moved to a promise that fits
// it better, across a holiday the company adds, and solved. Each step is at a moment of the
// company's clock; due times are said in Denver's.
func TestCaseClocks(t *testing.T) {
	type step struct {
		at, do string
		values map[string]any
	}
	for _, c := range []struct {
		name  string
		steps []step
		want  map[string]string // metric: when it runs out, or "met", or "stopped"
	}{
		{"made late on a Friday", []step{{"2026-12-04 16:30", "make", nil}},
			map[string]string{"first_reply": "2026-12-07 09:30", "resolution": "2026-12-07 16:30"}},
		{"made on a Sunday", []step{{"2026-12-06 11:00", "make", nil}},
			map[string]string{"first_reply": "2026-12-07 10:00", "resolution": "2026-12-07 17:00"}},
		{"answered and waiting on the customer", []step{{"2026-12-04 16:30", "make", nil}, {"2026-12-07 09:10", "reply", nil}, {"2026-12-07 09:10", "pending", nil}},
			map[string]string{"first_reply": "met", "resolution": "stopped"}},
		{"the customer writes again", []step{{"2026-12-04 16:30", "make", nil}, {"2026-12-07 09:10", "reply", nil}, {"2026-12-07 09:10", "pending", nil}, {"2026-12-07 13:00", "customer", nil}},
			map[string]string{"first_reply": "met", "resolution": "2026-12-08 12:20", "next_reply": "2026-12-07 15:00"}},
		{"on hold over the weekend", []step{{"2026-12-04 10:00", "make", nil}, {"2026-12-04 12:00", "on_hold", nil}, {"2026-12-08 09:00", "open", nil}},
			map[string]string{"first_reply": "2026-12-08 09:00", "resolution": "2026-12-08 15:00"}},
		{"made urgent: a stricter promise", []step{{"2026-12-07 09:00", "make", nil}, {"2026-12-07 10:00", "set", map[string]any{"priority": "Urgent"}}},
			map[string]string{"first_reply": "2026-12-07 09:15", "resolution": "2026-12-07 11:00"}},
		{"a holiday added after it was made", []step{{"2026-12-24 16:00", "make", nil}, {"2026-12-24 16:30", "holiday", nil}},
			map[string]string{"first_reply": "2026-12-24 17:00", "resolution": "2026-12-28 16:00"}},
		{"solved", []step{{"2026-12-07 09:00", "make", nil}, {"2026-12-07 09:30", "reply", nil}, {"2026-12-07 11:00", "solved", nil}},
			map[string]string{"first_reply": "met", "resolution": "met"}},
		// Two of the promised eight hours were counted before it was solved; the other six run from the reopening.
		{"solved, then reopened", []step{{"2026-12-07 09:00", "make", nil}, {"2026-12-07 09:30", "reply", nil}, {"2026-12-07 11:00", "solved", nil}, {"2026-12-07 13:00", "open", nil}},
			map[string]string{"first_reply": "met", "resolution": "2026-12-08 11:00"}},
		{"solved, then the customer writes", []step{{"2026-12-07 09:00", "make", nil}, {"2026-12-07 09:30", "reply", nil}, {"2026-12-07 11:00", "solved", nil}, {"2026-12-07 13:00", "customer", nil}},
			map[string]string{"first_reply": "met", "resolution": "2026-12-08 11:00", "next_reply": "2026-12-07 15:00"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := start(t)
			now := local("2026-12-01 09:00")
			e.Now = func() time.Time { return now }
			var week []base.Hours
			for d := 1; d <= 5; d++ {
				week = append(week, base.Hours{Weekday: d, From: 540, To: 1020})
			}
			ok(t, e.SetCompany(ctx, ana, base.CompanySettings{Name: "Northwind", Currency: "USD", Zone: "America/Denver", Hours: week}))
			for _, p := range []SLAPolicy{
				{Name: "Urgent", Position: 1, Criteria: `ISPICKVAL(priority, "Urgent")`, First: mins(15), Resolution: mins(120), Hours: true},
				{Name: "Standard", Position: 2, First: mins(60), Next: mins(120), Resolution: mins(480), Hours: true},
			} {
				must(e.SaveSLAPolicy(ctx, ana, p))(t)
			}
			for more := true; more; {
				more = must(e.Work(ctx))(t)
			}
			var id int64
			for _, s := range c.steps {
				now = local(s.at)
				switch s.do {
				case "make":
					id = must(e.Create(ctx, cy, "case", map[string]any{"subject": "Cannot export invoices"}))(t)
				case "reply":
					must(e.Submit(ctx, cy, id, Submission{Kind: "reply", Body: "Which browser are you using?"}))(t)
				case "customer":
					ok(t, e.write(ctx, &base.Viewer{Admin: true, Through: "mail"}, func(w *work) error {
						k := must(e.kase(w.Ctx, w.Tx, id))(t)
						return w.customerWrote(k)
					}))
				case "set":
					// What the change does to the promises is said before it is made, and saying it writes nothing.
					before := must(e.Clocks(ctx, cy, id))(t)
					would := must(e.ClocksAt(ctx, cy, id, s.values))(t)
					if after := must(e.Clocks(ctx, cy, id))(t); fmt.Sprint(after) != fmt.Sprint(before) {
						t.Errorf("saying what a change would do changed the clocks: %v, then %v", before, after)
					}
					ok(t, e.Update(ctx, cy, "case", id, s.values, nil))
					var made []Clock
					for _, k := range must(e.Clocks(ctx, cy, id))(t) {
						if k.Met == nil {
							made = append(made, k)
						}
					}
					if fmt.Sprint(would) != fmt.Sprint(made) {
						t.Errorf("the change was said to make %v; it made %v", would, made)
					}
				case "holiday":
					must(e.SaveHoliday(ctx, ana, Holiday{Name: "Christmas", Start: "2026-12-25"}))(t)
					for more := true; more; {
						more = must(e.Work(ctx))(t)
					}
				default:
					must(e.Submit(ctx, cy, id, Submission{Status: s.do}))(t)
				}
			}
			clocks := must(e.Clocks(ctx, cy, id))(t)
			got := map[string]string{}
			for _, k := range clocks {
				// Each says which response time set it, so a case shows the rule behind its countdown.
				if (k.Rule != "Urgent" && k.Rule != "Standard") || !k.InHours {
					t.Errorf("a %s clock names its rule %q, in hours %v", k.Metric, k.Rule, k.InHours)
				}
				switch {
				case k.Met != nil:
					got[k.Metric] = "met"
				case k.Stopped:
					got[k.Metric] = "stopped"
				default:
					got[k.Metric] = instant(k.Due.(string)).In(denver).Format("2006-01-02 15:04")
				}
			}
			if fmt.Sprint(got) != fmt.Sprint(c.want) {
				t.Errorf("the clocks are %v, want %v", got, c.want)
			}
			// What the case keeps for lists to sort by is its soonest running clock, as read now.
			var due sql.NullString
			ok(t, e.DB().QueryRow(`SELECT sla_due_at FROM support_case WHERE id = ?`, id).Scan(&due))
			soonest := ""
			for _, k := range clocks {
				if d, _ := k.Due.(string); d != "" && (soonest == "" || d < soonest) {
					soonest = d
				}
			}
			if due.String != soonest {
				t.Errorf("the case says its first clock runs out at %q; its clocks say %q", due.String, soonest)
			}
			// A list draws the same clock as the case: its counted time left, against the promise's length.
			row := must(e.List(ctx, cy, base.Query{Object: "case", Fields: []string{"sla_due_at"}, Filters: []base.Filter{{Field: "id", Op: "=", Value: id}}}))(t).Records[0]
			for _, k := range clocks {
				if d, _ := k.Due.(string); d != "" && d == soonest && (row["clock_left"] != k.Left || row["clock_minutes"] != k.Target) {
					t.Errorf("a list draws %v of %v left; the case %d of %d", row["clock_left"], row["clock_minutes"], k.Left, k.Target)
				}
			}
		})
	}
}

func mins(n int64) *int64 { return &n }

// The tick tells of a promise once: a warning before it runs out, then its breach, however
// often it runs and however late; and never works out a due time itself.
func TestABreachIsToldOnce(t *testing.T) {
	e := start(t)
	now := local("2026-12-07 09:00")
	e.Now = func() time.Time { return now }
	must(e.SaveSLAPolicy(ctx, ana, SLAPolicy{Name: "Fast", First: mins(60), Warning: 15}))(t)
	for more := true; more; {
		more = must(e.Work(ctx))(t)
	}
	id := must(e.Create(ctx, cy, "case", map[string]any{"subject": "Oven not heating"}))(t)
	tick := func(at string) {
		now = local(at)
		ok(t, e.slaTick(ctx, &base.Job{Progress: map[string]int64{}}))
	}
	told := func() map[string]int {
		out := map[string]int{}
		rows := must(e.DB().Query(`SELECT kind, count(*) FROM notification WHERE record_id = ? GROUP BY kind`, id))(t)
		defer rows.Close()
		for rows.Next() {
			var kind string
			var n int
			rows.Scan(&kind, &n)
			out[kind] = n
		}
		return out
	}
	tick("2026-12-07 09:30")
	if n := told(); len(n) != 0 {
		t.Errorf("half an hour in, Cy was told %v", n)
	}
	tick("2026-12-07 09:50")
	tick("2026-12-07 09:52")
	tick("2026-12-07 13:00") // a tick hours late
	tick("2026-12-07 13:15")
	if n := told(); n["sla_warning"] != 1 || n["sla_breach"] != 1 {
		t.Errorf("Cy was told %v: one warning and one breach", n)
	}
	// Each is dated when it came true, not when the tick noticed: the bell says the time the case says.
	when := map[string]string{}
	rows := must(e.DB().Query(`SELECT kind, created_at FROM notification WHERE record_id = ?`, id))(t)
	for rows.Next() {
		var kind, at string
		ok(t, rows.Scan(&kind, &at))
		when[kind] = at
	}
	rows.Close()
	if when["sla_warning"] != "2026-12-07T16:45:00Z" || when["sla_breach"] != "2026-12-07T17:00:00Z" {
		t.Errorf("the warning is dated %s and the breach %s: a quarter of an hour before ten in Denver, and ten", when["sla_warning"], when["sla_breach"])
	}
	clocks := must(e.Clocks(ctx, cy, id))(t)
	if len(clocks) != 1 || clocks[0].Due != "2026-12-07T17:00:00Z" || !clocks[0].Breached {
		t.Errorf("the clock after a late tick: %+v", clocks)
	}
}

// sweepService is everything the reply box, the queue and knowledge give a viewer, for the
// sweep: every case and article it has seen, every view of the queue.
func sweepService(t *testing.T, e *Engine, v *base.Viewer, seen map[int64]bool) []any {
	t.Helper()
	var all []any
	c := e.Catalog()
	for _, id := range keysOf(seen) {
		var kind int64
		if err := e.DB().QueryRow(`SELECT object_id FROM record WHERE id = ? AND deleted_at IS NULL`, id).Scan(&kind); err != nil {
			continue
		}
		switch c.ByID[kind].Name {
		case "case":
			all = append(all, must(e.CaseConversation(ctx, v, id, 0, 2))(t), must(e.Clocks(ctx, v, id))(t), must(e.ClocksAt(ctx, v, id, map[string]any{"priority": "Urgent"}))(t), must(e.Ratings(ctx, v, id))(t),
				must(e.CaseRouting(ctx, v, id))(t))
		case "article":
			all = append(all, must(e.ArticleVersions(ctx, v, id))(t))
			if put, err := e.InsertArticle(ctx, v, id); err == nil {
				all = append(all, put)
			}
		}
	}
	all = append(all, must(e.CaseViews(ctx, v, 0))(t), must(e.CaseViews(ctx, v, 2))(t), must(e.CaseTeams(ctx, v))(t), must(e.SearchArticles(ctx, v, "zebra", 50))(t))
	for _, view := range caseViews {
		for _, team := range []int64{0, 1, 2} {
			page := must(e.CaseQueue(ctx, v, view[0], team, nil, "", 200))(t)
			for _, r := range page.Records {
				seen[r["id"].(int64)] = true
			}
			all = append(all, page, must(e.NextCase(ctx, v, view[0], team, 0, nil))(t))
		}
	}
	if macros, err := e.Macros(ctx, v); err == nil {
		all = append(all, macros)
	}
	if held, err := e.Suspended(ctx, v); err == nil {
		all = append(all, held)
	}
	return all
}

// Search puts open work before what is over: a case still open comes before twenty-five solved
// ones that name the word more often, and a case's number still finds it.
func TestSearchFindsOpenWorkFirst(t *testing.T) {
	e := start(t)
	for i := 0; i < 25; i++ {
		id := must(e.Create(ctx, cy, "case", map[string]any{"subject": "Freezer alarm at night, freezer beeping"}))(t)
		must(e.Submit(ctx, cy, id, Submission{Status: "solved"}))(t)
	}
	open := must(e.Create(ctx, cy, "case", map[string]any{"subject": "Walk-in reads 20°F, the freezer"}))(t)
	hits := must(e.Find(ctx, cy, "freezer", "", false, 20))(t)
	if len(hits) == 0 || hits[0].ID != open {
		t.Fatalf("searching freezer found %v first, want the open case %d", hits, open)
	}
	var number string
	ok(t, e.DB().QueryRow(`SELECT name FROM record WHERE id = ?`, open).Scan(&number))
	n, _ := strconv.Atoi(number)
	if hits := must(e.Find(ctx, cy, fmt.Sprint(n), "", false, 20))(t); len(hits) == 0 || hits[0].ID != open {
		t.Errorf("its number %d found %v", n, hits)
	}
}

// A case an agent makes for themselves is with their team, so it stands in that team's queue;
// one made for no team is given none.
func TestACaseMadeByHandIsWithItsMakersTeam(t *testing.T) {
	e := start(t)
	team := func(id int64) any {
		var x any
		ok(t, e.DB().QueryRow(`SELECT owner_team_id FROM record WHERE id = ?`, id).Scan(&x))
		return x
	}
	if got := team(must(e.Create(ctx, cy, "case", map[string]any{"subject": "Dishwasher leaking"}))(t)); got != int64(2) {
		t.Errorf("a case Cy made is with team %v, want Cy's team 2", got)
	}
	if got := team(must(e.Create(ctx, cy, "case", map[string]any{"subject": "Dishwasher leaking", "owner_team_id": nil}))(t)); got != nil {
		t.Errorf("a case made for no team is with team %v", got)
	}
}
