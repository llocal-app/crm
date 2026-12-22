package app

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math/rand"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	base "github.com/llocal-app/crm/base/engine"

	"llocal.app/kit"
	"llocal.app/kit/identity"

	"github.com/llocal-app/crm/engine"
)

// TestSeed fills an empty data folder with a made-up company for development and for
// pictures of the screens: a kitchen equipment dealer, eight people, a few thousand records,
// with Maya owning a day's worth of work. It runs only when asked, and only ever from a test,
// and ends by printing how to run the app as each of its people (web/e2e/people.json, which
// names them with their roles):
//
//	CRM_SEED=/path/to/an/empty/folder go test -v -run TestSeed ./app
func TestSeed(t *testing.T) {
	data := os.Getenv("CRM_SEED")
	if data == "" {
		t.Skip("set CRM_SEED to an empty folder to fill it with the demo company")
	}
	t.Setenv("CRM_SEAL_KEY", testKey)
	if _, err := os.Stat(filepath.Join(data, "app.db")); err == nil {
		t.Fatalf("%s already holds a CRM: seed an empty folder", data)
	}
	if err := os.MkdirAll(data, 0o755); err != nil {
		t.Fatal(err)
	}
	pub, key, _ := ed25519.GenerateKey(nil)
	t.Setenv("PORT", "8080")
	t.Setenv("LLOCAL_URL", "https://crm.example.llocal.app")
	t.Setenv("LLOCAL_JWKS", string(identity.Keys{"k": pub}.JWKS()))
	t.Setenv("LLOCAL_DATA", data)
	// The seed's clock is the CRM's from its first write, so nothing it queues waits on a moment a
	// held clock never reaches, and two seeds at one CRM_CLOCK write the same times.
	now := time.Now()
	if at := os.Getenv("CRM_CLOCK"); at != "" {
		now, _ = time.Parse(time.RFC3339, at)
	}
	// Its days are the company's, as the CRM counts them, wherever the seed runs: an evening in Denver is not tomorrow.
	zone, err := time.LoadLocation("America/Denver")
	if err != nil {
		t.Fatal(err)
	}
	now = now.In(zone)
	base.Register()
	began := stamp(time.Now().Add(-time.Second))
	app := kit.New()
	defer app.DB.Close()
	roles := []string{"admin", "manager", "sales", "support", "viewer"}
	must := func(_ sql.Result, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// What the migrations wrote at the machine's moment, they wrote at that one too.
	stamped, err := app.DB.Query(`SELECT m.name, c.name FROM sqlite_schema m, pragma_table_info(m.name) c WHERE m.type = 'table' AND c.name LIKE '%\_at' ESCAPE '\'`)
	if err != nil {
		t.Fatal(err)
	}
	var dated [][2]string
	for stamped.Next() {
		var c [2]string
		if err := stamped.Scan(&c[0], &c[1]); err != nil {
			t.Fatal(err)
		}
		dated = append(dated, c)
	}
	stamped.Close()
	for _, c := range dated {
		must(app.DB.Exec(fmt.Sprintf(`UPDATE %q SET %q = ? WHERE %[2]q >= ?`, c[0], c[1]), stamp(now), began))
	}
	// The company, its people and teams, and a pipeline of four stages: what Setup will hold.
	must(app.DB.Exec(`INSERT INTO company (id, name, time_zone) VALUES (1, 'Alderwood Kitchen Co.', 'America/Denver')
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, time_zone = excluded.time_zone`))
	// llocal-dev names a test person u_dev_ and their email: the seed's people are the ones it
	// signs in as with -people web/e2e/people.json.
	var team []struct {
		Name, Email string
		Owner       bool
		Roles       []string
		Groups      []string
	}
	listed, err := os.ReadFile("web/e2e/people.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(listed, &team); err != nil {
		t.Fatal(err)
	}
	var people []string
	for i, p := range team {
		people = append(people, p.Name)
		must(app.DB.Exec(`INSERT INTO _user (id, llocal_id, name, email, is_owner) VALUES (?, ?, ?, ?, ?)`, i+1, "u_dev_"+p.Email, p.Name, p.Email, p.Owner))
		for _, role := range roles {
			must(app.DB.Exec(`INSERT INTO _user_role (user_id, role) VALUES (?, ?)`, i+1, role))
		}
	}
	for i, team := range []struct {
		name    string
		members []int
	}{{"Sales", []int{1, 2, 3}}, {"Tier 1", []int{4, 5, 6}}, {"Tier 2", []int{5, 4, 6, 7}}, {"Field service", []int{6, 4}}} {
		// llocal-dev names a team g_ and its name, as it names a person.
		must(app.DB.Exec(`INSERT INTO _group (id, llocal_id, name) VALUES (?, ?, ?)`, i+1, "g_"+team.name, team.name))
		for _, m := range team.members {
			must(app.DB.Exec(`INSERT INTO _user_group (user_id, group_id) VALUES (?, ?)`, m, i+1))
		}
	}
	must(app.DB.Exec(`UPDATE stage SET is_active = 0 WHERE name = 'Needs Analysis'`))
	must(app.DB.Exec(`UPDATE stage SET name = 'Proposal', probability = 60 WHERE name = 'Proposal/Price Quote'`))
	must(app.DB.Exec(`UPDATE stage SET name = 'Negotiation', probability = 80 WHERE name = 'Negotiation/Review'`))
	must(app.DB.Exec(`UPDATE stage SET probability = 25 WHERE name = 'Qualification'`))
	ctx := context.Background()
	e, err := engine.Open(ctx, app.DB, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	e.Data = app.Files
	e.SetKey(testKey)
	// Two rules of its own: Negotiation cannot start without a next step, and a lost deal says why.
	for _, rule := range []base.Rule{
		{Name: "Negotiation needs a next step", Criteria: `AND(ISPICKVAL(stage_id, "Negotiation"), ISBLANK(next_step))`, Message: "Negotiation can’t start without a next step.", Field: "next_step", Active: true},
		{Name: "A lost deal says why", Criteria: `AND(ISPICKVAL(stage_id, "Closed Lost"), ISBLANK(closed_reason))`, Message: "Say why it was lost.", Field: "closed_reason", Active: true},
	} {
		if _, err := e.SaveRule(ctx, &base.Viewer{ID: 1, Name: people[0], Roles: roles, Admin: true}, "opportunity", rule); err != nil {
			t.Fatal(err)
		}
	}
	// The company works Monday to Friday, nine to five.
	var week []base.Hours
	for day := 1; day <= 5; day++ {
		week = append(week, base.Hours{Weekday: day, From: 9 * 60, To: 17 * 60})
	}
	if err := e.SetCompany(ctx, &base.Viewer{ID: 1, Name: people[0], Roles: roles, Admin: true}, base.CompanySettings{Name: "Alderwood Kitchen Co.", Currency: "USD", Zone: "America/Denver", Hours: week}); err != nil {
		t.Fatal(err)
	}
	// An account's phone is hidden from Support: what a hidden field looks like to a role.
	if err := e.SetFieldAccess(ctx, &base.Viewer{ID: 1, Name: people[0], Roles: roles, Admin: true}, "account", "phone", map[string]string{"support": "hidden"}); err != nil {
		t.Fatal(err)
	}
	// Three promises: urgent cases are answered within half an hour and fixed within four, round
	// the clock; what can wait is answered within half a day and done within a working week; the
	// rest within two hours and a working day, in business hours. The office shuts for Christmas
	// and New Year's Day.
	for _, p := range []engine.SLAPolicy{
		{Name: "Urgent", Position: 1, Criteria: `ISPICKVAL(priority, "Urgent")`, First: ptr(int64(30)), Next: ptr(int64(60)), Resolution: ptr(int64(240)), Warning: 15},
		{Name: "No rush", Position: 2, Criteria: `ISPICKVAL(priority, "Low")`, First: ptr(int64(240)), Next: ptr(int64(480)), Resolution: ptr(int64(2400)), Hours: true},
		{Name: "Standard", Position: 3, First: ptr(int64(120)), Next: ptr(int64(240)), Resolution: ptr(int64(480)), Hours: true},
	} {
		if _, err := e.SaveSLAPolicy(ctx, &base.Viewer{ID: 1, Name: people[0], Roles: roles, Admin: true}, p); err != nil {
			t.Fatal(err)
		}
	}
	stages := map[string]int64{}
	for _, p := range e.Catalog().Pipelines {
		for _, s := range p.Stages {
			stages[s.Name] = s.ID
		}
	}

	// The holidays are the year's the CRM's clock is in, not the machine's.
	for _, h := range []engine.Holiday{{Name: "Christmas Day", Start: fmt.Sprintf("%d-12-25", now.Year())}, {Name: "New Year's Day", Start: fmt.Sprintf("%d-01-01", now.Year()+1)}} {
		if _, err := e.SaveHoliday(ctx, &base.Viewer{ID: 1, Name: people[0], Roles: roles, Admin: true}, h); err != nil {
			t.Fatal(err)
		}
	}
	rng := rand.New(rand.NewSource(47))
	day := func(n int) string { return now.AddDate(0, 0, n).Format(time.DateOnly) }
	at := func(n, hour, minute int) string {
		d := now.AddDate(0, 0, n)
		return time.Date(d.Year(), d.Month(), d.Day(), hour, minute, 0, 0, now.Location()).UTC().Format("2006-01-02T15:04:05Z")
	}
	as := func(user int) *base.Viewer {
		return &base.Viewer{ID: int64(user), Name: people[user-1], Roles: roles, Admin: true}
	}
	// made makes a record as one of the people, some days ago.
	made := func(user, daysAgo int, object string, values map[string]any) int64 {
		t.Helper()
		e.Now = func() time.Time { return now.AddDate(0, 0, -daysAgo).Add(-time.Duration(rng.Intn(240)) * time.Minute) }
		if o, _ := e.Catalog().Object(object); o.Field("owner_id") != nil && values["owner_id"] == nil {
			values["owner_id"] = user
		}
		id, err := e.Create(ctx, as(user), object, values)
		if err != nil {
			t.Fatalf("%s %v: %v", object, values, err)
		}
		return id
	}
	// quiet says nobody has touched a record for some days, never more than it has been here. It
	// is settled once the rest is made: a record with calls, mail, meetings or notes on its
	// timeline was last touched at the newest of them; one with none had a call logged then.
	quieted, order := map[int64]int{}, []int64{}
	quiet := func(id int64, days int) {
		if _, ok := quieted[id]; !ok {
			order = append(order, id)
		}
		quieted[id] = days
	}
	settle := func() {
		t.Helper()
		for _, id := range order {
			var created string
			var owner int
			var newest sql.NullString
			if err := app.DB.QueryRow(`SELECT r.created_at, r.owner_id, (SELECT max(i.occurred_at) FROM conversation_link l JOIN item i ON i.conversation_id = l.conversation_id WHERE l.record_id = r.id AND l.reason = 'put')
				FROM record r WHERE r.id = ?`, id).Scan(&created, &owner, &newest); err != nil {
				t.Fatal(err)
			}
			at := now.AddDate(0, 0, -quieted[id]).UTC()
			if made, _ := time.Parse(time.RFC3339, created); at.Before(made) {
				at = made
			}
			if said, err := time.Parse(time.RFC3339, newest.String); err == nil {
				at = said
			} else {
				e.Now = func() time.Time { return at }
				logged, err := e.LogActivity(ctx, as(owner), engine.Activity{Kind: "call", Records: []int64{id}, OccurredAt: at.Format(time.RFC3339),
					Subject: []string{"Checked in on timing", "Called about the budget", "Follow-up call", "Talked through the quote"}[id%4], Outcome: "Reached"})
				if err != nil {
					t.Fatal(err)
				}
				must(app.DB.Exec(`DELETE FROM notification WHERE once = ?`, fmt.Sprint("item:", logged.Item)))
			}
			must(app.DB.Exec(`UPDATE record SET last_activity_at = ? WHERE id = ?`, at.Format("2006-01-02T15:04:05Z"), id))
		}
		e.Now = func() time.Time { return now }
	}

	// ---- What the person signed in works on: fourteen open deals, their accounts and people.
	accounts, contacts := map[string]int64{}, map[string]int64{}
	// aged is how many days ago each account was made: its people came to know us after it did.
	aged := map[int64]int{}
	account := func(name, industry, city, state string) int64 {
		if accounts[name] == 0 {
			days := 60 + rng.Intn(580)
			accounts[name] = made(1+rng.Intn(3), days, "account", map[string]any{"name": name, "type": "Customer", "industry": industry, "billing_city": city, "billing_state": state, "phone": phone(rng)})
			aged[accounts[name]] = days
		}
		return accounts[name]
	}
	contact := func(first, last, title, at string) int64 {
		values := map[string]any{"first_name": first, "last_name": last, "title": title, "phone": phone(rng), "email": fmt.Sprintf("%s.%s@%s.example", lower(first), lower(last), slug(at))}
		if at != "" {
			values["account_id"] = accounts[at]
		} else {
			values["email"] = fmt.Sprintf("%s@%s.example", lower(first), lower(last))
		}
		days := 30 + rng.Intn(300)
		if at != "" {
			days = min(days, aged[accounts[at]]-1)
		}
		contacts[first+" "+last] = made(1, days, "contact", values)
		return contacts[first+" "+last]
	}
	for _, a := range [][4]string{
		{"Brightwater Hotel Group", "Hospitality", "Denver", "CO"}, {"Wren Café", "Hospitality", "Boulder", "CO"}, {"Pioneer Valley Co-op", "Retail", "Fort Collins", "CO"},
		{"Fox Hollow Golf Club", "Hospitality", "Lakewood", "CO"}, {"Copper Kettle Brewing", "Manufacturing", "Golden", "CO"}, {"Summit Senior Living", "Healthcare", "Aurora", "CO"},
		{"Maple & Rye", "Hospitality", "Denver", "CO"}, {"Riverside School District", "Education", "Greeley", "CO"}, {"Blue Door Bakery", "Retail", "Denver", "CO"},
		{"Elm Street Bistro", "Hospitality", "Boulder", "CO"}, {"Harvest Table Catering", "Hospitality", "Longmont", "CO"}, {"Tidewater Seafood", "Retail", "Denver", "CO"},
		{"St. Anne’s Hospital", "Healthcare", "Denver", "CO"}, {"Lakeshore Country Club", "Hospitality", "Loveland", "CO"}, {"Northgate Food Court", "Retail", "Thornton", "CO"},
		{"Golden Wok", "Hospitality", "Arvada", "CO"}, {"Bridger Bowl Lodge", "Hospitality", "Bozeman", "MT"},
	} {
		account(a[0], a[1], a[2], a[3])
	}
	for _, c := range [][4]string{
		{"Dana", "Reyes", "Executive Chef", "Brightwater Hotel Group"}, {"Priya", "Nair", "Purchasing Manager", "Brightwater Hotel Group"}, {"Marcus", "Lee", "Facilities Manager", "Brightwater Hotel Group"},
		{"Owen", "Brandt", "Owner", "Elm Street Bistro"}, {"Marco", "Bianchi", "Kitchen Manager", "Elm Street Bistro"}, {"Carla", "Mendes", "Food Services Director", "St. Anne’s Hospital"},
		{"Jules", "Park", "Taproom Manager", "Copper Kettle Brewing"}, {"Hank", "Sorensen", "Facilities Lead", "Riverside School District"}, {"Mei", "Tanaka", "Co-owner", "Maple & Rye"},
		{"Abel", "Ortiz", "Operations", "Harvest Table Catering"}, {"Nell", "Ostrow", "Pastry consultant", ""},
	} {
		contact(c[0], c[1], c[2], c[3])
	}
	deals := map[string]int64{}
	for _, d := range []struct {
		name, account, stage string
		amount, close        int
		next                 string
		quiet                int
	}{
		{"Espresso bar build-out", "Wren Café", "Prospecting", 14800, 50, "Send the catalog", 0},
		{"Deli line refresh", "Pioneer Valley Co-op", "Prospecting", 21500, 57, "", 18},
		{"Clubhouse kitchen refit", "Fox Hollow Golf Club", "Prospecting", 38000, 71, "Intro call", 5},
		{"Taproom kitchen hood", "Copper Kettle Brewing", "Qualification", 18900, 19, "Measure the site", 3},
		{"Service plan 2027", "Summit Senior Living", "Qualification", 14400, 27, "Send the plan options", 4},
		{"Second location package", "Maple & Rye", "Qualification", 31200, 36, "Budget call", 11},
		{"Dish room, 3 schools", "Riverside School District", "Qualification", 62000, 43, "Board presentation", 2},
		{"Deck oven upgrade", "Blue Door Bakery", "Proposal", 12600, -3, "", 21},
		{"Combi oven and install", "Elm Street Bistro", "Proposal", 31900, 8, "Send the revised quote", 8},
		{"Walk-in cooler replacement", "Brightwater Hotel Group", "Proposal", 48500, 8, "Call Dana Reyes", 1},
		{"Mobile kitchen trailer", "Harvest Table Catering", "Proposal", 36200, 16, "Follow up on the proposal", 9},
		{"Blast chiller", "Tidewater Seafood", "Negotiation", 11500, 4, "Countersign the order", 1},
		{"Tray line conveyor", "St. Anne’s Hospital", "Negotiation", 44000, 6, "Site walk-through", 0},
		{"Banquet kitchen ranges", "Lakeshore Country Club", "Negotiation", 26800, 12, "Email the contract redlines", 2},
	} {
		values := map[string]any{"name": d.name, "account_id": accounts[d.account], "stage_id": stages[d.stage], "amount": d.amount * 100, "close_date": day(d.close), "type": "Existing Business", "source": "Partner Referral",
			"probability": map[string]int{"Prospecting": 10, "Qualification": 25, "Proposal": 60, "Negotiation": 80}[d.stage], "forecast_category": map[string]string{"Prospecting": "pipeline", "Qualification": "pipeline", "Proposal": "best_case", "Negotiation": "commit"}[d.stage]}
		if d.next != "" {
			values["next_step"] = d.next
		}
		deals[d.name] = made(1, 21+d.quiet, "opportunity", values)
		quiet(deals[d.name], d.quiet)
	}
	// The cooler deal's own story: it came in at Prospecting, has been at Proposal four days, and its close moved this morning.
	walk := deals["Walk-in cooler replacement"]
	for _, step := range []struct {
		ago    time.Duration
		values map[string]any
	}{
		{21 * 24 * time.Hour, map[string]any{"stage_id": stages["Prospecting"], "probability": 10}},
		{15 * 24 * time.Hour, map[string]any{"stage_id": stages["Qualification"], "probability": 25}},
		{4 * 24 * time.Hour, map[string]any{"stage_id": stages["Proposal"], "probability": 60}},
		{2 * time.Hour, map[string]any{"close_date": day(15)}},
	} {
		e.Now = func() time.Time { return now.Add(-step.ago) }
		if err := e.Update(ctx, as(1), "opportunity", walk, step.values, nil); err != nil {
			t.Fatal(err)
		}
	}
	must(app.DB.Exec(`DELETE FROM field_history WHERE record_id = ? AND changed_at < ?`, walk, now.Add(-20*24*time.Hour).UTC().Format("2006-01-02T15:04:05Z")))
	must(app.DB.Exec(`UPDATE opportunity SET description = ? WHERE id = ?`, "Replace the 2009 walk-in at the Harbor Street kitchen. 10 × 14 ft, remote condenser, installed during the January closure.", walk))
	for i, who := range []string{"Dana Reyes", "Marcus Lee", "Priya Nair"} {
		made(1, 20, "opportunity_contact_role", map[string]any{"opportunity_id": walk, "contact_id": contacts[who], "role": []string{"Decision Maker", "Evaluator", "Economic Buyer"}[i], "is_primary": i == 0})
	}
	for _, won := range []struct {
		name, account string
		amount, days  int
	}{{"Hood and fire suppression", "Northgate Food Court", 58200, 15}, {"Wok range line", "Golden Wok", 23700, 23}, {"Service plan 2026", "Brightwater Hotel Group", 16800, 36},
		{"Prep line reach-ins", "Tidewater Seafood", 27400, 44}, {"Bar refrigeration", "Copper Kettle Brewing", 19800, 51}, {"Bakery proofer", "Blue Door Bakery", 22100, 58}, {"Steam table line", "Riverside School District", 18400, 62}} {
		made(1, won.days+30, "opportunity", map[string]any{"name": won.name, "account_id": accounts[won.account], "stage_id": stages["Closed Won"], "amount": won.amount * 100, "close_date": day(-won.days)})
	}
	for _, lost := range [][2]string{{"Pizza oven pair", "Wren Café"}, {"Pantry shelving", "Pioneer Valley Co-op"}} {
		made(1, 70, "opportunity", map[string]any{"name": lost[0], "account_id": accounts[lost[1]], "stage_id": stages["Closed Lost"], "amount": (80 + rng.Intn(90)) * 10000, "close_date": day(-40), "closed_reason": "Price"})
	}

	// ---- Their day: one call overdue, today's tasks (two done), a visit, and four cases.
	// A task done was ticked today, a part of the day so far ago: Done says the day Today does.
	midnight, ticked := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()), 0
	task := func(daysOut int, subject, kind, what, who, status string) {
		values := map[string]any{"subject": subject, "type": kind, "due_date": day(daysOut), "status": "Not Started"}
		if id := deals[what]; id != 0 {
			values["what_id"] = id
		} else if id := accounts[what]; id != 0 {
			values["what_id"] = id
		}
		if who != "" {
			values["who_id"] = contacts[who]
		}
		id := made(1, 2, "task", values)
		if status == "Completed" {
			ticked++
			e.Now = func() time.Time { return midnight.Add(now.Sub(midnight) * time.Duration(ticked) / 3) }
			if err := e.Update(ctx, as(1), "task", id, map[string]any{"status": status}, nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	task(-1, "Call Dana Reyes about the delivery date", "Call", "Walk-in cooler replacement", "Dana Reyes", "Not Started")
	task(0, "Send the revised quote", "Email", "Combi oven and install", "Owen Brandt", "Not Started")
	task(0, "Email the contract redlines", "Email", "Banquet kitchen ranges", "", "Not Started")
	task(0, "Follow up on the proposal", "Call", "Mobile kitchen trailer", "Abel Ortiz", "Not Started")
	task(0, "Confirm the delivery window", "Call", "Blast chiller", "", "Completed")
	task(0, "Send the site photos", "Email", "Taproom kitchen hood", "Jules Park", "Completed")
	task(1, "Send the catalog", "Email", "Espresso bar build-out", "", "Not Started")
	made(1, 3, "event", map[string]any{"subject": "Site walk-through", "start_at": at(0, 14, 0), "end_at": at(0, 14, 45), "what_id": deals["Tray line conveyor"], "who_id": contacts["Carla Mendes"], "location": "St. Anne’s Hospital"})
	made(1, 3, "event", map[string]any{"subject": "Install planning call", "start_at": at(3, 10, 0), "end_at": at(3, 10, 30), "what_id": walk, "who_id": contacts["Dana Reyes"]})
	cases := map[string]int64{}
	for _, c := range []struct {
		subject, account, who, priority, stage string
		opened, _                              int // minutes ago
	}{
		{"Dishwasher not draining", "Elm Street Bistro", "Marco Bianchi", "Urgent", "Open", 98, 22},
		{"Combi oven shows E-34 after cleaning", "Brightwater Hotel Group", "Dana Reyes", "High", "Open", 160, 200},
		{"Door gasket missing from delivery", "Blue Door Bakery", "", "Normal", "Pending", 900, 310},
		{"Extended warranty question", "Maple & Rye", "Mei Tanaka", "Low", "On hold", 2600, 1560},
		{"Ice machine filter order", "Brightwater Hotel Group", "Priya Nair", "Normal", "Solved", 30000, 0},
		{"Walk-in door seal", "Brightwater Hotel Group", "Marcus Lee", "Normal", "Closed", 170000, 0},
	} {
		values := map[string]any{"subject": c.subject, "account_id": accounts[c.account], "priority": c.priority, "stage_id": stages[c.stage], "origin": "Email", "type": "Problem"}
		if c.who != "" {
			values["contact_id"] = contacts[c.who]
		}
		e.Now = func() time.Time { return now.Add(-time.Duration(c.opened) * time.Minute) }
		done := c.stage == "Solved" || c.stage == "Closed"
		if done {
			values["stage_id"] = stages["Open"]
		}
		id, err := e.Create(ctx, as(1), "case", values)
		if err != nil {
			t.Fatal(err)
		}
		cases[c.subject] = id
		// What is finished was answered, solved and, if long ago, closed as the desk does.
		if done {
			e.Now = func() time.Time { return now.Add(-time.Duration(c.opened*2/3) * time.Minute) }
			if _, err := e.Submit(ctx, as(1), id, engine.Submission{Kind: "reply", Body: "The filters ship today; they should be with you on Thursday.", Status: "solved"}); err != nil {
				t.Fatal(err)
			}
			if c.stage == "Closed" {
				e.Now = func() time.Time { return now.Add(-time.Duration(c.opened/3) * time.Minute) }
				if _, err := e.Submit(ctx, as(1), id, engine.Submission{Status: "closed"}); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	leads := map[string]int64{}
	for _, l := range [][4]string{{"Renee", "Castillo", "Castillo Catering", "Working"}, {"Theo", "Marsh", "Marsh & Sons Deli", "New"}, {"Ingrid", "Holm", "Northside Commissary", "Nurturing"}} {
		leads[l[0]+" "+l[1]] = made(1, 4+rng.Intn(20), "lead", map[string]any{"first_name": l[0], "last_name": l[1], "company": l[2], "status": l[3], "rating": "Warm", "source": "Web", "email": fmt.Sprintf("%s@%s.example", lower(l[0]), slug(l[2])), "phone": phone(rng)})
	}

	// ---- Everyone else's work: enough that lists page and the board is honest.
	var all []int64
	named := map[int64]string{}
	// Nobody in the demo shares a whole name with anyone else: a person is one person.
	// The names the desk's and the mail's strangers write under are theirs alone too.
	taken := map[string]bool{"Wade Vance": true, "Pia Price": true, "Rosa Silva": true, "Theo Abbott": true, "Grace Holloway": true, "Owen Pratt": true, "Lena Fischer": true, "Nora Keane": true}
	for name := range contacts {
		taken[name] = true
	}
	someone := func() (string, string) {
		for {
			first, last := pick(rng, firsts...), pick(rng, lasts...)
			if !taken[first+" "+last] {
				taken[first+" "+last] = true
				return first, last
			}
		}
	}
	for len(all) < 357 {
		name := company(rng)
		if accounts[name] != 0 {
			continue
		}
		pick(rng, "Hospitality") // kept, so the rest of the company is what it always was
		id := account(name, industry(name), pick(rng, cities...), pick(rng, "CO", "CO", "CO", "WY", "UT", "NM", "MT"))
		all = append(all, id)
		named[id] = name
		for n := rng.Intn(3); n > 0; n-- {
			first, last := someone()
			made(1+rng.Intn(3), min(rng.Intn(500), aged[id]-1), "contact", map[string]any{"first_name": first, "last_name": last, "title": pick(rng, titles...), "account_id": id, "email": fmt.Sprintf("%s.%s@%s.example", lower(first), lower(last), slug(name)), "phone": phone(rng)})
		}
	}
	open := []string{"Prospecting", "Qualification", "Proposal", "Negotiation"}
	dealt := map[string]bool{}
	// Every salesperson and the manager has deals, leads and tasks of their own: Hannah and Ana
	// take a share of what Tom and Sam would have had. The draw is still made, so the rest of
	// the company is what it always was.
	sellers := func(drawn, i int) int { return []int{drawn, drawn, 7, 8}[i%4] }
	// walked gives a deal the way it came to its stage: in at Prospecting, on a stage at a time
	// (one in five passed over), and a lost deal lost from wherever it had got to. Its own
	// numbers, not rng's, so the rest of the company is what it always was.
	walked := func(id int64, stage string) {
		at := map[string]int{"Prospecting": 0, "Qualification": 1, "Proposal": 2, "Negotiation": 3, "Closed Won": 4}[stage]
		own := rand.New(rand.NewSource(id))
		if stage == "Closed Lost" {
			at = own.Intn(4)
		}
		way := []string{"Prospecting"}
		for i := 1; i <= at && i < len(open); i++ {
			if i == at || own.Intn(5) > 0 {
				way = append(way, open[i])
			}
		}
		if stage == "Closed Won" || stage == "Closed Lost" {
			way = append(way, stage)
		}
		var made string
		if err := app.DB.QueryRow(`SELECT created_at FROM record WHERE id = ?`, id).Scan(&made); err != nil {
			t.Fatal(err)
		}
		from, _ := time.Parse(time.RFC3339, made)
		step := now.Sub(from) / time.Duration(len(way)+1)
		for i := 1; i < len(way); i++ {
			must(app.DB.Exec(`INSERT INTO field_history (record_id, field_id, old_value, new_value, changed_at, changed_by) SELECT ?, f.id, ?, ?, ?, r.created_by FROM _field f, record r
				WHERE r.id = ? AND f.name = 'stage_id' AND f.object_id = r.object_id`, id, stages[way[i-1]], stages[way[i]], from.Add(step*time.Duration(i)).UTC().Format(time.RFC3339), id))
		}
	}
	for i := 0; i < 1400; i++ {
		stage, close := pick(rng, open...), 3+rng.Intn(90)
		if roll := rng.Intn(10); roll < 4 {
			stage, close = "Closed Won", -rng.Intn(300)
		} else if roll < 6 {
			stage, close = "Closed Lost", -rng.Intn(300)
		}
		job, at := pick(rng, jobs...), all[rng.Intn(len(all))]
		for dealt[job+", "+named[at]] {
			job, at = pick(rng, jobs...), all[rng.Intn(len(all))]
		}
		dealt[job+", "+named[at]] = true
		values := map[string]any{"name": job + ", " + named[at], "account_id": at, "stage_id": stages[stage], "amount": (4+rng.Intn(90))*100_000 + rng.Intn(10)*10_000, "close_date": day(close), "source": pick(rng, "Web", "Phone Inquiry", "Partner Referral")}
		if stage == "Closed Lost" {
			values["closed_reason"] = pick(rng, "Price", "Timing", "Competitor", "No Decision")
		} else if next := stage == "Negotiation" || rng.Intn(4) > 0; next && stage != "Closed Won" {
			values["next_step"] = pick(rng, "Send the quote", "Budget call", "Site visit", "Follow up", "Intro call", "Review the drawings")
		}
		id := made(sellers(2+rng.Intn(2), i), min(10+rng.Intn(200), aged[at]-1), "opportunity", values)
		quiet(id, rng.Intn(30))
		walked(id, stage)
	}
	for i := 0; i < 700; i++ {
		first, last := someone()
		at := company(rng)
		values := map[string]any{"first_name": first, "last_name": last, "company": at, "title": pick(rng, titles...), "status": pick(rng, "New", "New", "Working", "Working", "Nurturing", "Unqualified"), "rating": pick(rng, "Hot", "Warm", "Warm", "Cold"), "source": pick(rng, "Web", "Phone Inquiry", "Partner Referral", "Purchased List"), "email": fmt.Sprintf("%s.%s@%s.example", lower(first), lower(last), slug(at))}
		if values["status"] == "Unqualified" {
			// Not from rng, so the rest of the company is what it always was.
			values["unqualified_reason"] = []string{"Junk", "No budget", "Wrong person", "Went elsewhere"}[i%4]
		}
		who := 1 + rng.Intn(3)
		made([]int{who, who, who, 7, 8}[i%5], rng.Intn(120), "lead", values)
	}
	// Everyone else's cases are the desk's history, each lived through as it would have been: in
	// at a working hour, answered (a little faster each week), solved, and rated by some. What is
	// older than three weeks is closed. What is open today is told by hand, in desk.
	denver, _ := time.LoadLocation("America/Denver")
	lately := 0
	for i := 0; i < 500; i++ {
		ago := rng.Intn(200)
		agent := 4 + rng.Intn(3)
		problem := problems[i%len(problems)]
		values := map[string]any{"subject": pick(rng, problem[0]), "description": problem[1], "account_id": all[rng.Intn(len(all))], "priority": pick(rng, "Low", "Normal", "Normal", "Normal", "High", "Urgent")}
		stage := pick(rng, "New", "Open", "Open", "Pending", "On hold", "Solved", "Solved", "Closed", "Closed", "Closed")
		values["origin"], values["type"] = pick(rng, "Email", "Web", "Phone"), pick(rng, "Question", "Problem", "Incident")
		var who int64
		if app.DB.QueryRow(`SELECT id FROM person WHERE account_id = ? ORDER BY id LIMIT 1`, values["account_id"]).Scan(&who) == nil {
			values["contact_id"] = who
		}
		if ago > 21 && stage != "Solved" {
			stage = "Closed"
		} else if stage != "Closed" {
			stage = "Solved"
		}
		d := now.In(denver).AddDate(0, 0, -ago)
		for d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
			d = d.AddDate(0, 0, -1)
		}
		in := time.Date(d.Year(), d.Month(), d.Day(), 9, 0, 0, 0, denver).Add(time.Duration((i*37)%420) * time.Minute)
		if in.After(now) {
			in = now.Add(-time.Duration(30+i%90) * time.Minute)
		}
		// Answered and solved an hour ago at the latest: nothing in this history ends the moment it is made.
		answered, fixed := time.Duration(16+(i*7919)%38+ago*3/7)*time.Minute, time.Duration(60+(i*104729)%1500)*time.Minute
		for in.Add(answered + fixed).After(now.Add(-time.Hour)) {
			for in = in.AddDate(0, 0, -1); in.Weekday() == time.Saturday || in.Weekday() == time.Sunday; {
				in = in.AddDate(0, 0, -1)
			}
		}
		e.Now = func() time.Time { return in }
		id, err := e.Create(ctx, as(agent), "case", values)
		if err != nil {
			t.Fatal(err)
		}
		submit := func(at time.Time, s engine.Submission) {
			if at.After(now) {
				at = now
			}
			e.Now = func() time.Time { return at }
			if _, err := e.Submit(ctx, as(agent), id, s); err != nil {
				t.Fatal(err)
			}
		}
		replied := in.Add(answered)
		pick(rng, answers...) // kept, so the rest of the company is what it always was
		submit(replied, engine.Submission{Kind: "reply", Body: base.Prose(problem[2])})
		solved := replied.Add(fixed)
		// The last days' cases stand together in Recently solved: no two of them end on the same words.
		closing := closings[(i*7)%len(closings)]
		if now.Sub(solved) < 8*24*time.Hour {
			closing = closings[lately%len(closings)]
			lately++
		}
		submit(solved, engine.Submission{Kind: "reply", Body: base.Prose(closing), Status: "solved"})
		if rated := (i * 31) % 10; who != 0 && (rated < 4 || rated > 6) {
			links, err := e.CustomerLinks(ctx, as(agent), id)
			if err != nil {
				t.Fatal(err)
			}
			e.Now = func() time.Time { return minTime(solved.Add(3*time.Hour), now) }
			if err := e.Rate(ctx, links["rating"][strings.Index(links["rating"], "/help/rate/")+len("/help/rate/"):], rated > 1, ""); err != nil {
				t.Fatal(err)
			}
		}
		// Closed four days after it was solved, as the desk closes them: what was solved since then is still Solved.
		if stage == "Closed" && solved.AddDate(0, 0, 4).Before(now) {
			submit(solved.AddDate(0, 0, 4), engine.Submission{Status: "closed"})
		}
	}
	// What each company is to us follows from what it has bought: a customer once a deal is won, a
	// prospect until then, and the odd partner who sends work our way.
	must(app.DB.Exec(`UPDATE account SET type = CASE
		WHEN EXISTS (SELECT 1 FROM opportunity o JOIN stage s ON s.id = o.stage_id WHERE o.account_id = account.id AND s.category = 'won') THEN 'Customer'
		WHEN id % 13 = 0 THEN 'Partner' ELSE 'Prospect' END
		WHERE id IN (SELECT value FROM json_each(?))`, func() string { b, _ := json.Marshal(all); return string(b) }()))
	for i := 0; i < 400; i++ {
		who := sellers(2+rng.Intn(2), i)
		made(who, rng.Intn(30), "task", map[string]any{"subject": pick(rng, "Call back", "Send the quote", "Follow up", "Book the site visit", "Check on the install", "Send the contract"), "type": pick(rng, "Call", "Email", "Meeting"), "due_date": day(rng.Intn(30) - 8), "status": pick(rng, "Not Started", "Not Started", "In Progress", "Completed"), "what_id": all[rng.Intn(len(all))]})
	}

	// ---- More of Maya's days, made after everyone else's so the made-up names stay as they were.
	task(4, "Send Mei the warranty terms", "Email", "Second location package", "Mei Tanaka", "Not Started")
	task(5, "Review the drawings", "Other", "Dish room, 3 schools", "Hank Sorensen", "Not Started")
	task(9, "Book the install crew", "Call", "Walk-in cooler replacement", "", "Not Started")
	made(1, 2, "task", map[string]any{"subject": "Pipeline review", "type": "Meeting", "due_date": day(2), "status": "Not Started", "recurrence": "weekly"})
	// The month around today: visits, calls and a trade show, some with people asked; and the team's.
	for _, ev := range []struct {
		user, day, hour, minute, minutes int
		subject, where, what, who        string
		asked                            []int
	}{
		{1, -6, 9, 0, 60, "Kitchen walk with the chef", "Brightwater Hotel Group", "Walk-in cooler replacement", "Dana Reyes", []int{2}},
		{1, -2, 13, 30, 30, "Quote review", "", "Combi oven and install", "Owen Brandt", nil},
		{1, 0, 9, 30, 30, "Team stand-up", "", "", "", []int{2, 3}},
		{1, 1, 11, 0, 60, "Measure the site", "Copper Kettle Brewing", "Taproom kitchen hood", "Jules Park", nil},
		{1, 1, 15, 0, 45, "Budget call", "", "Second location package", "Mei Tanaka", nil},
		{1, 3, 14, 0, 60, "Board presentation", "Riverside School District", "Dish room, 3 schools", "Hank Sorensen", []int{2}},
		{1, 6, 10, 0, 90, "Contract signing", "St. Anne’s Hospital", "Tray line conveyor", "Carla Mendes", []int{2, 3}},
		{1, 9, 12, 0, 60, "Lunch with Owen", "Elm Street Bistro", "Combi oven and install", "Owen Brandt", nil},
		{1, 13, 8, 0, 30, "Delivery check", "", "Blast chiller", "", nil},
		{1, 16, 16, 0, 60, "Quarter close review", "", "", "", []int{2}},
		{2, 0, 11, 0, 60, "Forecast call", "", "", "", []int{1, 3}},
		{2, 2, 9, 0, 45, "Ride-along", "Golden", "", "", []int{3}},
		{3, 1, 10, 0, 30, "Intro call", "", "", "", nil},
		{3, 4, 14, 0, 60, "Site visit", "Aurora", "", "", nil},
	} {
		// A customer is met on a working day: one that would fall on a weekend moves to the Friday before or the Monday after.
		if ev.day < -1 || ev.day > 1 {
			switch now.AddDate(0, 0, ev.day).Weekday() {
			case time.Saturday:
				ev.day--
			case time.Sunday:
				ev.day++
			}
		}
		values := map[string]any{"subject": ev.subject, "start_at": at(ev.day, ev.hour, ev.minute), "end_at": at(ev.day, ev.hour, ev.minute+ev.minutes), "type": "Meeting", "owner_id": ev.user}
		if ev.where != "" {
			values["location"] = ev.where
		}
		if ev.what != "" {
			values["what_id"] = deals[ev.what]
		}
		var people []int64
		if ev.who != "" {
			values["who_id"] = contacts[ev.who]
			people = append(people, contacts[ev.who])
		}
		id := made(ev.user, 5, "event", values)
		users := []int64{}
		for _, u := range ev.asked {
			users = append(users, int64(u))
		}
		if err := e.Invite(ctx, as(ev.user), id, users, people); err != nil {
			t.Fatal(err)
		}
		// A meeting that has happened was answered by everyone asked: they came.
		if ev.day < 0 {
			must(app.DB.Exec(`UPDATE event_attendee SET response = 'accepted' WHERE event_id = ?`, id))
		}
	}
	month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	made(1, 5, "event", map[string]any{"subject": "Restaurant trade show", "is_all_day": true, "start_at": month.AddDate(0, 0, 21).Format("2006-01-02T15:04:05Z"), "end_at": month.AddDate(0, 0, 22).Format("2006-01-02T15:04:05Z"), "location": "Colorado Convention Center"})

	// ---- The forecast: each deal in its stage's category, a quarter's quotas a little over what
	// each who sells has won and committed (Ana, the newest, has none yet), and Tom's own, lower
	// call on Sam.
	must(app.DB.Exec(`UPDATE opportunity SET forecast_category = (SELECT forecast_category FROM stage WHERE stage.id = opportunity.stage_id) WHERE forecast_category IS NULL`))
	// A deal's chance is its stage's until someone types another.
	must(app.DB.Exec(`UPDATE opportunity SET probability = (SELECT probability FROM stage WHERE stage.id = opportunity.stage_id) WHERE probability IS NULL`))
	quarter := time.Date(now.Year(), (now.Month()-1)/3*3+1, 1, 0, 0, 0, 0, time.UTC)
	for user, over := range map[int]float64{1: 1.12, 2: 0.97, 3: 1.06, 7: 1.03} {
		var closing int64
		if err := app.DB.QueryRow(`SELECT coalesce(sum(o.amount), 0) FROM opportunity o JOIN record r ON r.id = o.id WHERE r.owner_id = ? AND r.deleted_at IS NULL
			AND o.forecast_category IN ('closed', 'commit') AND o.close_date >= ? AND o.close_date < ?`, user, quarter.Format(time.DateOnly), quarter.AddDate(0, 3, 0).Format(time.DateOnly)).Scan(&closing); err != nil {
			t.Fatal(err)
		}
		each := int64(float64(closing)*over/3/500_000) * 500_000
		for m := 0; m < 3; m++ {
			must(app.DB.Exec(`INSERT INTO quota (user_id, month_date, amount) VALUES (?, ?, ?)`, user, quarter.AddDate(0, m, 0).Format(time.DateOnly), each))
		}
		if user == 3 {
			must(app.DB.Exec(`INSERT INTO forecast_call (user_id, start_date, months, amount, called_by, called_at) VALUES (3, ?, 3, ?, 2, ?)`,
				quarter.Format(time.DateOnly), int64(float64(closing)*0.92/100_000)*100_000, now.Add(-26*time.Hour).UTC().Format("2006-01-02T15:04:05Z")))
		}
	}

	// ---- The bell: what colleagues told Maya of lately, oldest first, the older ones read. Her
	// overdue call's notice came as its day began, as the engine's own does.
	var dana int64
	var due string
	if err := app.DB.QueryRow(`SELECT id, due_date FROM task WHERE subject = 'Call Dana Reyes about the delivery date'`).Scan(&dana, &due); err != nil {
		t.Fatal(err)
	}
	minutes := func(n int) time.Time { return now.Add(-time.Duration(n) * time.Minute) }
	notices := []struct {
		kind   string
		record int64
		actor  any
		at     time.Time
		read   bool
	}{
		{"mentioned", deals["Combi oven and install"], 3, minutes(4400), true},
		{"followed", deals["Tray line conveyor"], 2, minutes(1500), true},
		{"task_due", dana, nil, midnight.AddDate(0, 0, -1).Add(5 * time.Minute), false},
		{"assigned", deals["Deli line refresh"], 3, minutes(95), false},
		{"mentioned", deals["Walk-in cooler replacement"], 2, minutes(18), false},
	}
	sort.SliceStable(notices, func(i, j int) bool { return notices[i].at.Before(notices[j].at) })
	for _, n := range notices {
		when := n.at.UTC().Format("2006-01-02T15:04:05Z")
		var read, once any
		if n.read {
			read = when
		}
		// The task's notice carries the key the engine's own would, so the engine never tells of it twice.
		if n.kind == "task_due" {
			once = fmt.Sprintf("task:%d:%s", n.record, due)
		}
		must(app.DB.Exec(`INSERT INTO notification (user_id, kind, record_id, actor_id, once, created_at, read_at) VALUES (1, ?, ?, ?, ?, ?, ?)`, n.kind, n.record, n.actor, once, when, read))
	}

	// ---- Saved views, as a team that has used it for a while would have.
	e.Now = func() time.Time { return now }
	columns := []string{"name", "account_id", "stage_id", "amount", "close_date", "next_step", "last_activity_at"}
	open2 := base.Filter{Field: "is_closed", Op: "=", Value: false}
	for _, v := range []base.View{
		{Name: "Closing this month", Scope: "all", Filters: []base.Filter{open2, {Field: "close_date", Op: "=", Value: "this_month"}}, Sort: []string{"close_date"}},
		{Name: "My pipeline", Scope: "mine", Filters: []base.Filter{open2}, Sort: []string{"close_date"}},
		{Name: "Big deals", Scope: "all", Filters: []base.Filter{open2, {Field: "amount", Op: ">=", Value: 5_000_000}}, Sort: []string{"-amount"}},
		{Name: "No next step", Scope: "all", Filters: []base.Filter{open2, {Field: "next_step", Op: "blank"}}},
		{Name: "Won this quarter", Scope: "all", Filters: []base.Filter{{Field: "is_won", Op: "=", Value: true}, {Field: "close_date", Op: "=", Value: "this_quarter"}}, Sort: []string{"-close_date"}},
		{Name: "Lost this year", Scope: "all", Filters: []base.Filter{{Field: "stage_id", Op: "=", Value: stages["Closed Lost"]}, {Field: "close_date", Op: "=", Value: "this_year"}}},
		{Name: "New this week", Scope: "all", Filters: []base.Filter{{Field: "created_at", Op: "=", Value: "this_week"}}},
	} {
		v.Columns, v.Layout = columns, "table"
		if _, err := e.SaveView(ctx, as(1), "opportunity", v); err != nil {
			t.Fatal(err)
		}
	}
	// ---- What the pictures of a record show beyond its bare fields, told once through the
	// same API the screens use, each line by the person who would have written it: the cooler
	// deal's story (a visit, a note, a call, its products, a quote and its files, a change her
	// agent made), its account with a colleague's note, a lead worth converting whose company
	// is already an account, and a case that starts with the customer's words.
	// What each open stage asks of a seller, as the path shows it: a line, and more behind it.
	for stage, guidance := range map[string]string{
		"Prospecting":   "Find who decides, and book a site visit.",
		"Qualification": "Confirm the budget, the timing and who signs.\nAsk for the floor plan before anything is priced.",
		"Proposal":      "Send the quote, then call within two days.\nA discount over 10% needs a manager's yes before the quote goes out.",
		"Negotiation":   "Agree the install date before the price.\nRedlines go back within a day; the contract template lives in Files.",
	} {
		must(app.DB.Exec(`UPDATE stage SET guidance = ? WHERE id = ?`, guidance, stages[stage]))
	}
	a, err := setup(app)
	if err != nil {
		t.Fatal(err)
	}
	svc := a.e
	ago := func(days, hour int) string { return at(-days, hour, 12) }
	ask := func(person int, method, path string, body any) map[string]any {
		t.Helper()
		p := team[person-1]
		raw, ok := body.([]byte)
		if !ok {
			raw, _ = json.Marshal(body)
		}
		r := httptest.NewRequest(method, path, bytes.NewReader(raw))
		r.Header.Set(identity.Header, identity.Sign("k", key, identity.Claims{Subject: "u_dev_" + p.Email, Audience: "crm.example.llocal.app",
			Expires: time.Now().Add(time.Minute).Unix(), Name: p.Name, Email: p.Email, Owner: p.Owner, Roles: p.Roles, Groups: p.Groups}))
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		if w.Code >= 300 {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		var out map[string]any
		json.Unmarshal(w.Body.Bytes(), &out)
		return out
	}
	const maya, tom = 1, 2
	said := fmt.Sprint("/api/records/opportunity/", walk, "/activities")
	ask(maya, "POST", said, map[string]any{"kind": "meeting", "subject": "Site survey", "who": []int64{contacts["Marcus Lee"]}, "occurred_at": ago(11, 10), "duration_seconds": 3600,
		"body": "Measured the walk-in bay and the condenser run. The floor drain is two feet off the drawing."})
	// The two deals gone quiet were last written about the day they went quiet: the timeline holds what the count is from.
	for _, d := range []struct {
		name, body string
		days       int
	}{{"Deli line refresh", "Left a message for the deli manager about the case sizes. Nothing back yet.", 18}, {"Deck oven upgrade", "Sent the deck oven spec sheet. The bakery is pricing the electrical work before it answers.", 21}} {
		ask(maya, "POST", fmt.Sprint("/api/records/opportunity/", deals[d.name], "/activities"), map[string]any{"kind": "note", "body": d.body, "occurred_at": ago(d.days, 15)})
		quiet(deals[d.name], d.days)
	}
	ask(maya, "POST", said, map[string]any{"kind": "note", "body": "The board meets on the 14th. Dana needs the quote to say delivery lands in the week of January 11.", "occurred_at": ago(2, 16)})
	// The account is Tom's, and anyone reads an account: his note there names Maya.
	ask(tom, "POST", fmt.Sprint("/api/records/account/", accounts["Brightwater Hotel Group"], "/activities"), map[string]any{"kind": "note",
		"body": "@Maya Okafor Harbor Street is on the Gold service plan. Worth bundling the 2027 renewal.", "mentions": []int{maya}, "occurred_at": ago(8, 15)})
	ask(maya, "POST", said, map[string]any{"kind": "call", "subject": "Dana Reyes", "who": []int64{contacts["Dana Reyes"]}, "outcome": "Reached", "duration_seconds": 720, "occurred_at": ago(3, 11),
		"body": "Walked through both condenser options. She prefers the remote one. The install has to fit the January closure."})
	// What the company sells, at its list prices, and the terms every quote carries.
	var standard int64
	if err := app.DB.QueryRow(`SELECT id FROM price_book WHERE is_standard = 1`).Scan(&standard); err != nil {
		t.Fatal(err)
	}
	sold := map[string]any{}
	for _, p := range []struct {
		name  string
		price int
	}{{"Walk-in cooler, 10 × 14 ft", 3_980_000}, {"Remote condenser and install", 870_000}, {"Combi oven, 10-pan", 1_890_000}, {"Hood, 12 ft, with fire suppression", 1_460_000},
		{"Ice machine, 500 lb", 640_000}, {"Reach-in freezer, two-door", 520_000}, {"Service plan, Gold (a year)", 240_000}} {
		product := ask(maya, "POST", "/api/records/product", map[string]any{"values": map[string]any{"name": p.name}})
		sold[p.name] = ask(maya, "POST", "/api/records/price_book_entry", map[string]any{"values": map[string]any{"price_book_id": standard, "product_id": product["id"], "unit_price": p.price}})["id"]
	}
	company := ask(maya, "GET", "/api/setup/company", nil)
	company["quote_terms"] = "Prices hold until the date above. Half is due with the order and the rest when the install is done. Installs are booked within six weeks of the order.\n\nEquipment carries its maker's warranty; our labor is guaranteed for a year."
	company["document_address"] = "1840 Wazee Street, Suite 200\nDenver, CO 80202"
	company["document_phone"] = "(303) 555-0186"
	company["document_email"] = "sales@alderwoodkitchen.example"
	// No employer number begins 00: an example that can be no real company's.
	company["document_tax_number"] = "EIN 00-1234567"
	// Denver's sales tax on every quote; a school district pays none.
	company["tax_rate"] = 8.81
	ask(maya, "PUT", "/api/setup/company", company)
	ask(maya, "PATCH", fmt.Sprint("/api/records/account/", accounts["Riverside School District"]), map[string]any{"values": map[string]any{"is_tax_exempt": true}, "was": map[string]any{}})
	ask(maya, "POST", fmt.Sprint("/api/opportunities/", walk, "/products"), map[string]any{"lines": []map[string]any{{"entry_id": sold["Walk-in cooler, 10 × 14 ft"], "quantity": 1},
		{"entry_id": sold["Remote condenser and install"], "quantity": 1}}})
	ask(maya, "POST", fmt.Sprint("/api/opportunities/", walk, "/quote"), map[string]any{})
	// A deal at Proposal has been priced: its products, and the quote the stage's guidance says to send.
	for _, d := range []struct {
		deal, product string
		price         int
	}{{"Deck oven upgrade", "Deck oven, three-deck", 1_260_000}, {"Mobile kitchen trailer", "Mobile kitchen trailer, 16 ft", 3_620_000}} {
		product := ask(maya, "POST", "/api/records/product", map[string]any{"values": map[string]any{"name": d.product}})
		entry := ask(maya, "POST", "/api/records/price_book_entry", map[string]any{"values": map[string]any{"price_book_id": standard, "product_id": product["id"], "unit_price": d.price}})["id"]
		ask(maya, "POST", fmt.Sprint("/api/opportunities/", deals[d.deal], "/products"), map[string]any{"lines": []map[string]any{{"entry_id": entry, "quantity": 1}}})
		ask(maya, "POST", fmt.Sprint("/api/opportunities/", deals[d.deal], "/quote"), map[string]any{})
	}
	// Owen's first quote, sent five weeks ago, ran out before he decided: the revised one is still to send.
	was := svc.Now
	svc.Now = func() time.Time { return now.AddDate(0, 0, -34) }
	combi := deals["Combi oven and install"]
	first := ask(maya, "POST", fmt.Sprint("/api/opportunities/", combi, "/quote"), map[string]any{"values": map[string]any{"expiration_date": now.AddDate(0, 0, -4).Format(time.DateOnly),
		"contact_id": contacts["Owen Brandt"], "email": "owen.brandt@" + slug("Elm Street Bistro") + ".example"}})["quote"].(map[string]any)["id"]
	for _, l := range []map[string]any{{"name": "Combi oven, 10-pan", "unit_price": 1_890_000}, {"name": "Hood, 12 ft, with fire suppression", "unit_price": 1_460_000}} {
		l["quote_id"], l["opportunity_id"], l["quantity"] = first, combi, 1
		ask(maya, "POST", "/api/records/quote_line_item", map[string]any{"values": l})
	}
	ask(maya, "POST", fmt.Sprint("/api/quotes/", first, "/link"), map[string]any{})
	svc.Now = was
	// Brightwater runs two hotels of its own, each an account under the group; Dana decides for
	// Harbor Street too; the group's mail comes from its own domain. The hotels came on the books after the group and before anyone wrote about them.
	svc.Now = func() time.Time { return now.AddDate(0, 0, -12) }
	for _, h := range [][2]string{{"Brightwater Harbor Street", "Denver"}, {"Brightwater Airport Inn", "Aurora"}} {
		accounts[h[0]] = int64(ask(tom, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": h[0], "type": "Customer", "industry": "Hospitality",
			"billing_city": h[1], "billing_state": "CO", "parent_id": accounts["Brightwater Hotel Group"]}})["id"].(float64))
	}
	ask(tom, "POST", "/api/records/account_person", map[string]any{"values": map[string]any{"account_id": accounts["Brightwater Harbor Street"], "person_id": contacts["Dana Reyes"], "roles": []string{"Decision Maker"}}})
	ask(tom, "PUT", fmt.Sprint("/api/accounts/", accounts["Brightwater Hotel Group"], "/domains"), map[string]any{"domains": []string{"brightwaterhotelgroup.example"}})
	svc.Now = was
	for name, bytes := range map[string]string{"Site survey.pdf": "%PDF-1.4\n" + strings.Repeat("survey ", 4000), "Floor plan.png": "\x89PNG\r\n\x1a\n" + strings.Repeat("plan ", 9000)} {
		ask(maya, "POST", fmt.Sprint("/api/records/opportunity/", walk, "/files?name=", url.QueryEscape(name)), []byte(bytes))
	}
	ask(maya, "POST", fmt.Sprint("/api/records/opportunity/", walk, "/tags"), map[string]any{"name": "Harbor Street"})
	ask(maya, "POST", fmt.Sprint("/api/records/opportunity/", walk, "/follow"), map[string]any{})
	// Her agent moved the close date from Dana's mail: the one change here that offers Undo.
	if err := e.Update(ctx, &base.Viewer{ID: maya, Name: people[0], Roles: roles, Admin: true, Through: "Claude"}, "opportunity", walk, map[string]any{"close_date": day(17)}, nil); err != nil {
		t.Fatal(err)
	}

	// A lead worth converting: scored by four rules, and its company already an account by its domain.
	ask(maya, "PUT", "/api/setup/scoring", map[string]any{"rules": []map[string]any{
		{"name": "Asked through the web form", "criteria": `ISPICKVAL(source, "Web")`, "points": 25}, {"name": "Owns the business", "criteria": `title = "Owner"`, "points": 30},
		{"name": "Gave a phone number", "criteria": "NOT(ISBLANK(phone))", "points": 15}, {"name": "Gave a website", "criteria": "NOT(ISBLANK(website))", "points": 12}}})
	// Maya's booking page, and the template her intro sequence sends.
	// Its Google Meet link waits for her calendar, so it is given once her practice mailbox is connected, below.
	consultation := map[string]any{"slug": "maya", "name": "Kitchen consultation", "minutes": []int{30, 60}, "notice_minutes": 240, "days_ahead": 21, "gap_minutes": 15,
		"about":     "We look at your kitchen’s plans with you: what it must cook, for how many, and in what room. Bring a sketch if you have one.",
		"questions": []map[string]any{{"label": "What are you planning?", "required": true}, {"label": "Your company"}}, "meeting": "none"}
	ask(maya, "POST", "/api/booking-pages", consultation)
	intro := ask(maya, "POST", "/api/templates", map[string]any{"name": "First hello", "folder": "Sales", "object": "lead", "subject": "Your kitchen plans, {{Lead.FirstName}}",
		"body": "Hi {{Lead.FirstName}},\n\nThanks for looking at us for {{Lead.Company}}. Would a short call this week help?"})
	ask(maya, "POST", "/api/sequences", map[string]any{"name": "New lead follow-up", "steps": []map[string]any{{"kind": "mail", "email_template_id": intro["id"]},
		{"kind": "task", "wait_days": 2, "task_subject": "Call about their kitchen plans"}, {"kind": "mail", "wait_days": 3, "email_template_id": intro["id"], "is_reply": true}}})
	renee := leads["Renee Castillo"]
	ask(maya, "PATCH", fmt.Sprint("/api/records/lead/", renee), map[string]any{"values": map[string]any{"title": "Owner", "city": "Fort Collins", "state": "CO", "website": "castillocatering.example"}})
	twin := ask(maya, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Castillo Catering Group", "industry": "Hospitality", "billing_city": "Fort Collins", "billing_state": "CO"}})
	ask(maya, "PUT", fmt.Sprintf("/api/accounts/%.0f/domains", twin["id"]), map[string]any{"domains": []string{"castillocatering.example"}})
	ask(maya, "POST", fmt.Sprint("/api/records/lead/", renee, "/activities"), map[string]any{"kind": "call", "subject": "Renee Castillo", "who": []int64{renee}, "outcome": "No answer", "occurred_at": stamp(been(now, 9, 12))})
	ask(maya, "POST", "/api/tasks", map[string]any{"subject": "Call Renee back", "type": "Call", "due_date": day(1), "who_id": renee})

	// A case that starts with what the customer wrote, and a note only the team sees.
	kase := cases["Combi oven shows E-34 after cleaning"]
	ask(maya, "PATCH", fmt.Sprint("/api/records/case/", kase), map[string]any{"values": map[string]any{"description": "The screen is clear and we ran the reset twice. It still shows E-34 after every cleaning cycle. Can someone look at it before Friday’s banquet?"}})
	ask(maya, "POST", fmt.Sprint("/api/cases/", kase, "/note"), map[string]any{"body": "This unit had the same fault in March: the sensor harness was replaced. It is on the Gold plan, so book field service if the reset fails."})
	desk(t, app, svc, ask, now)
	// ---- The same record twice, as a team keying in from shows, calls and the web makes it: a
	// hospital's food director added again from a trade show, a café and a taproom typed in as new accounts, a
	// lead who rang from another line, and one cook three times over. They wait for a person.
	// A lead who wrote in twice was merged by its rule this morning; Tom merged one himself.
	numberOf := func(id int64) (n string) {
		must(nil, app.DB.QueryRow(`SELECT phone FROM person WHERE id = ?`, id).Scan(&n))
		return n
	}
	made(3, 6, "contact", map[string]any{"first_name": "Carla", "last_name": "Mendes", "title": "Dietary manager", "email": "cmendes@fastmail.example", "mobile": numberOf(contacts["Carla Mendes"]), "source": "Other"})
	made(7, 9, "account", map[string]any{"name": "Wren Café, LLC", "type": "Prospect", "industry": "Hospitality", "billing_city": "Boulder", "billing_state": "CO", "website": "wrencafe.example"})
	if err := e.Update(ctx, as(1), "account", accounts["Copper Kettle Brewing"], map[string]any{"website": "https://copperkettlebrewing.example"}, nil); err != nil {
		t.Fatal(err)
	}
	made(2, 12, "account", map[string]any{"name": "Copper Kettle Taproom", "type": "Prospect", "industry": "Hospitality", "billing_city": "Golden", "billing_state": "CO", "website": "www.copperkettlebrewing.example", "phone": "(303) 555-0418"})
	made(3, 3, "lead", map[string]any{"first_name": "Ingrid", "last_name": "Holm", "company": "Northside Commissary Kitchen", "status": "New", "source": "Phone Inquiry", "email": "ingrid.holm@fastmail.example", "phone": numberOf(leads["Ingrid Holm"])})
	made(8, 14, "contact", map[string]any{"first_name": "Marco", "last_name": "Bianchi", "title": "Kitchen Manager", "account_id": accounts["Elm Street Bistro"], "email": "marco@elmstreetbistro.example", "phone": "(720) 555-0263"})
	made(3, 5, "contact", map[string]any{"first_name": "Marc", "last_name": "Bianchi", "title": "Chef", "phone": "720.555.0263", "source": "Web"})
	made(1, 0, "lead", map[string]any{"first_name": "Theo", "last_name": "Marsh", "company": "Marsh & Sons Deli", "status": "New", "source": "Web", "email": "Theo@MarshSonsDeli.example"})
	wok := made(2, 10, "account", map[string]any{"name": "Golden Wok Restaurant", "industry": "Hospitality", "billing_city": "Arvada", "billing_state": "CO", "phone": "(303) 555-0229"})
	e.Now = func() time.Time { return now.AddDate(0, 0, -2) }
	if _, err := e.SameMerge(ctx, as(2), "account", accounts["Golden Wok"], wok, map[string]any{"name": "Golden Wok", "phone": "(303) 555-0229"}, true); err != nil {
		t.Fatal(err)
	}
	e.Now = func() time.Time { return now }
	for ask(maya, "POST", "/api/work", map[string]any{})["more"] == true {
	}
	// Every account has someone to call and every open deal someone it is with: after the accounts the scripts above make.
	reachable := func() {
		// Every account has someone to call and every open deal someone it is with, so "To"
		// suggests a person and Call has a number. Their own numbers, not rng's, so the rest of the
		// company is what it always was.
		rowsOf := func(query string, scan func(*sql.Rows) error, args ...any) {
			rows, err := app.DB.Query(query, args...)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			for rows.Next() {
				if err := scan(rows); err != nil {
					t.Fatal(err)
				}
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
		}
		var bare []int64
		rowsOf(`SELECT a.id FROM account a JOIN record r ON r.id = a.id WHERE r.deleted_at IS NULL AND NOT EXISTS (SELECT 1 FROM person p WHERE p.account_id = a.id) AND NOT EXISTS (SELECT 1 FROM account_person x WHERE x.account_id = a.id) AND a.name <> 'Lakeshore Country Club' ORDER BY a.id`, func(rows *sql.Rows) error {
			var id int64
			err := rows.Scan(&id)
			bare = append(bare, id)
			return err
		})
		for _, id := range bare {
			own := rand.New(rand.NewSource(id))
			var name string
			var owner int64
			var at string
			if err := app.DB.QueryRow(`SELECT a.name, r.owner_id, r.created_at FROM account a JOIN record r ON r.id = a.id WHERE a.id = ?`, id).Scan(&name, &owner, &at); err != nil {
				t.Fatal(err)
			}
			first, last := firsts[own.Intn(len(firsts))], lasts[own.Intn(len(lasts))]
			for taken[first+" "+last] {
				first, last = firsts[own.Intn(len(firsts))], lasts[own.Intn(len(lasts))]
			}
			taken[first+" "+last] = true
			from, _ := time.Parse(time.RFC3339, at)
			e.Now = func() time.Time { return minTime(from.Add(time.Duration(1+own.Intn(72))*time.Hour), now) }
			if _, err := e.Create(ctx, as(int(owner)), "contact", map[string]any{"first_name": first, "last_name": last, "title": titles[own.Intn(len(titles))], "account_id": id, "owner_id": owner,
				"email": fmt.Sprintf("%s.%s@%s.example", lower(first), lower(last), slug(name)), "phone": phone(own)}); err != nil {
				t.Fatal(err)
			}
		}
		type alone struct {
			deal, who, owner int64
			at               string
		}
		var lone []alone
		rowsOf(`SELECT o.id, (SELECT min(p.id) FROM person p JOIN record pr ON pr.id = p.id WHERE p.account_id = o.account_id AND pr.deleted_at IS NULL), r.owner_id, r.created_at
			FROM opportunity o JOIN record r ON r.id = o.id JOIN stage s ON s.id = o.stage_id WHERE r.deleted_at IS NULL AND s.category = 'open' AND o.account_id IS NOT NULL AND o.id <> ?
			AND NOT EXISTS (SELECT 1 FROM opportunity_contact_role c WHERE c.opportunity_id = o.id) ORDER BY o.id`, func(rows *sql.Rows) error {
			var a alone
			err := rows.Scan(&a.deal, &a.who, &a.owner, &a.at)
			lone = append(lone, a)
			return err
		}, deals["Banquet kitchen ranges"]) // its people are offered from its mail, which comes after
		for _, a := range lone {
			from, _ := time.Parse(time.RFC3339, a.at)
			e.Now = func() time.Time { return minTime(from.Add(time.Hour), now) }
			if _, err := e.Create(ctx, as(int(a.owner)), "opportunity_contact_role", map[string]any{"opportunity_id": a.deal, "contact_id": a.who, "role": "Decision Maker", "is_primary": true}); err != nil {
				t.Fatal(err)
			}
		}
	}
	reachable()
	letters(t, app, svc, ask, now, deals["Banquet kitchen ranges"], accounts["Lakeshore Country Club"])
	quiet(deals["Banquet kitchen ranges"], 2)
	settle()
	// A deal's days without activity are one figure on its row, its page and in reports: never more
	// than it has been here, and counted from something its timeline holds.
	for what, query := range map[string]string{
		"deals quiet for longer than they have been here": `SELECT count(*) FROM opportunity o JOIN record r ON r.id = o.id WHERE r.last_activity_at < r.created_at`,
		"deals whose last activity is not on their timeline": `SELECT count(*) FROM opportunity o JOIN record r ON r.id = o.id WHERE r.last_activity_at IS NOT NULL
			AND NOT EXISTS (SELECT 1 FROM conversation_link l JOIN item i ON i.conversation_id = l.conversation_id WHERE l.record_id = r.id AND i.occurred_at >= r.last_activity_at)
			AND NOT EXISTS (SELECT 1 FROM task k JOIN record kr ON kr.id = k.id WHERE k.what_id = r.id AND kr.updated_at >= r.last_activity_at)
			AND NOT EXISTS (SELECT 1 FROM event v WHERE v.what_id = r.id AND v.end_at >= r.last_activity_at)`,
	} {
		var n int
		if err := app.DB.QueryRow(query).Scan(&n); err != nil || n != 0 {
			t.Fatalf("the demo has %d %s (%v)", n, what, err)
		}
	}
	// Nothing a customer reads keeps an address of the CRM's own: links are paths, made whole when shown or sent.
	var kept int
	if err := app.DB.QueryRow(`SELECT (SELECT count(*) FROM item WHERE body LIKE '%://%' AND direction = 'out') + (SELECT count(*) FROM article_version WHERE body LIKE '%localhost%' OR title LIKE '%localhost%')`).Scan(&kept); err != nil || kept != 0 {
		t.Fatalf("%d messages or articles keep an address of the CRM's own (%v)", kept, err)
	}

	// The forms on the company's site: a quote asked for, and a case reported.
	ask(maya, "POST", "/api/setup/forms", map[string]any{"name": "Request a quote", "object": "lead", "consent_text": "You may write to me about my enquiry.", "thanks_text": "Thank you. We'll be in touch within a day.",
		"fields": []map[string]any{{"field": "email", "required": true}, {"field": "first_name"}, {"field": "last_name", "required": true}, {"field": "company", "required": true}, {"field": "phone"}}})
	ask(maya, "POST", "/api/setup/forms", map[string]any{"name": "Report a fault", "object": "case", "thanks_text": "Thank you. We're on it.",
		"fields": []map[string]any{{"field": "subject", "required": true}, {"field": "description"}}})

	// ---- What the dashboards draw. Nothing here is from rng, so the rest of the company is what
	// it always was. Leads that became customers, most of them referred; calls and meetings the
	// Sales team logged on deals already won.
	sources := []string{"Partner Referral", "Web", "Partner Referral", "Phone Inquiry", "Web", "Partner Referral", "Purchased List", "Web", "Phone Inquiry", "Partner Referral"}
	firms := map[string]any{}
	for i := 0; i < 44; i++ {
		first, last, firm := firsts[(i*7+3)%len(firsts)], lasts[(i*11+5)%len(lasts)], streets[(i*5+2)%len(streets)]+" "+kinds[(i*3+1+i/20)%len(kinds)]+" Group"
		for k := 1; taken[first+" "+last]; k++ {
			last = lasts[(i*11+5+k)%len(lasts)]
		}
		taken[first+" "+last] = true
		e.Now = func() time.Time { return now.AddDate(0, 0, -(4 + (i*13)%80)) }
		lead, err := e.Create(ctx, as(2+i%2), "lead", map[string]any{"first_name": first, "last_name": last, "company": firm, "title": titles[i%len(titles)], "status": "Working",
			"rating": "Hot", "source": sources[i%len(sources)], "email": fmt.Sprintf("%s.%s@%s.example", lower(first), lower(last), slug(firm)), "owner_id": 2 + i%2})
		if err != nil {
			t.Fatal(err)
		}
		e.Now = func() time.Time { return now.AddDate(0, 0, -(1 + (i*13)%80/2)) }
		svc.Now = e.Now // the account the lead becomes is made the day it was converted
		// A firm met a second time joins its account, which is a customer with its industry and phone.
		into := map[string]any{"account": map[string]any{"type": "Customer",
			"industry": []string{"Hospitality", "Education", "Healthcare", "Retail", "Manufacturing"}[i%5], "phone": fmt.Sprintf("(303) 555-04%02d", i)}}
		if id, ok := firms[firm]; ok {
			into = map[string]any{"account_id": id}
		}
		firms[firm] = ask(2+i%2, "POST", fmt.Sprint("/api/leads/", lead, "/convert"), into)["account"].(map[string]any)["id"]
	}
	e.Now, svc.Now = func() time.Time { return now }, func() time.Time { return now }
	var won [][2]int64
	rows, err := app.DB.Query(`SELECT o.id, r.owner_id FROM opportunity o JOIN record r ON r.id = o.id JOIN stage s ON s.id = o.stage_id WHERE s.category = 'won' AND r.owner_id IN (2, 3) AND r.deleted_at IS NULL
		ORDER BY (o.id * 7919) % 1000 LIMIT 40`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var deal [2]int64
		rows.Scan(&deal[0], &deal[1])
		won = append(won, deal)
	}
	rows.Close()
	for i, deal := range won {
		kind := []string{"call", "call", "meeting", "call"}[i%4]
		ask(int(deal[1]), "POST", fmt.Sprint("/api/records/opportunity/", deal[0], "/activities"), map[string]any{"kind": kind, "subject": []string{"Install walk-through", "Checked on the delivery", "Training day", "Warranty call"}[i%4],
			"body": "Went well.", "duration_seconds": 600 + 300*(i%5), "occurred_at": now.AddDate(0, 0, -(i*5)%28).Add(-time.Duration(i%7) * time.Hour).UTC().Format(time.RFC3339)})
	}
	// ---- Each salesperson's day, and the manager's, as someone trying the demo as them finds it:
	// on their deal closing soonest, a call owed today and a step gone overdue. Ana, who has no
	// mailbox yet, had a voicemail from that deal's customer, who waits on her call back.
	for _, d := range []struct {
		user        int
		today, late string
	}{{2, "Call about the deposit", "Send the revised terms"}, {3, "Confirm the install date", "Chase the signed order"},
		{7, "Walk the site with the chef", "Send the gas line spec"}, {8, "Call back about the lead time", "Send the warranty terms"}} {
		var deal int64
		var who sql.NullInt64
		var person sql.NullString
		if err := app.DB.QueryRow(`SELECT o.id, c.contact_id, p.first_name FROM opportunity o JOIN record r ON r.id = o.id JOIN stage s ON s.id = o.stage_id
			LEFT JOIN opportunity_contact_role c ON c.opportunity_id = o.id AND c.is_primary = 1 LEFT JOIN person p ON p.id = c.contact_id
			WHERE r.owner_id = ? AND r.deleted_at IS NULL AND s.category = 'open' AND o.close_date >= ? ORDER BY o.close_date, o.id LIMIT 1`, d.user, day(1)).Scan(&deal, &who, &person); err != nil {
			t.Fatal(err)
		}
		e.Now = func() time.Time { return now.AddDate(0, 0, -4) }
		for _, task := range []map[string]any{{"subject": d.today, "type": "Call", "due_date": day(0)}, {"subject": d.late, "type": "Email", "due_date": day(-2)}} {
			task["what_id"], task["owner_id"], task["status"] = deal, d.user, "Not Started"
			if who.Valid {
				task["who_id"] = who.Int64
			}
			if _, err := e.Create(ctx, as(d.user), "task", task); err != nil {
				t.Fatal(err)
			}
		}
		if d.user == 8 && person.Valid {
			ask(8, "POST", fmt.Sprint("/api/records/opportunity/", deal, "/activities"), map[string]any{"kind": "note", "occurred_at": ago(1, 16),
				"body": "Voicemail from " + person.String + ": they want the lead time before they sign, and asked for a call back."})
		}
	}
	// The redlines Maya sends today are the banquet deal's next step: once ticked, it moves on to
	// the countersigning, so a deal in Negotiation never stands without one.
	e.Now = func() time.Time { return now.AddDate(0, 0, -2) }
	if _, err := e.Create(ctx, as(1), "task", map[string]any{"subject": "Countersign the contract", "type": "Other", "due_date": day(6), "status": "Not Started",
		"what_id": deals["Banquet kitchen ranges"]}); err != nil {
		t.Fatal(err)
	}
	e.Now = func() time.Time { return now }
	// What a stage gives a deal made here before the app's own steps were in place, and why the won were won.
	must(app.DB.Exec(`UPDATE opportunity SET probability = (SELECT probability FROM stage WHERE stage.id = opportunity.stage_id) WHERE probability IS NULL`))
	must(app.DB.Exec(`UPDATE opportunity SET closed_reason = CASE (id * 31) % 10 WHEN 0 THEN 'Other' WHEN 1 THEN 'Timing' WHEN 2 THEN 'Timing' WHEN 3 THEN 'Price' WHEN 4 THEN 'Price' WHEN 5 THEN 'Price' ELSE 'Product Fit' END
		WHERE closed_reason IS NULL AND stage_id IN (SELECT id FROM stage WHERE category = 'won')`))
	// What was queued meanwhile (search read again for the field hidden from Support, the
	// lead's score) is done before anyone looks.
	// The tick sees which of the backlog's promises have run out.
	must(app.DB.Exec(`UPDATE job SET run_at = ? WHERE kind = 'sla'`, now.UTC().Format(time.RFC3339)))
	for ask(maya, "POST", "/api/work", map[string]any{})["more"] == true {
	}
	var n int
	if err := app.DB.QueryRow(`SELECT count(*) FROM record`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	// The demo is what a customer is shown: no name a test would make, a word and digits, in a
	// record, a field, a flow, a form or a pipeline.
	var testy string
	if err := app.DB.QueryRow(`SELECT name FROM (SELECT name FROM record UNION ALL SELECT label FROM _field UNION ALL SELECT name FROM flow UNION ALL SELECT name FROM form UNION ALL SELECT name FROM pipeline)
		WHERE name GLOB '*[A-Za-z][0-9][0-9][0-9]' OR name GLOB '*[A-Za-z][0-9][0-9][0-9][^0-9]*' LIMIT 1`).Scan(&testy); err != sql.ErrNoRows {
		t.Fatalf("the demo holds %q, a name a test makes (%v)", testy, err)
	}
	// A deal that has products has one amount: their total.
	var off string
	if err := app.DB.QueryRow(`SELECT o.name FROM opportunity o JOIN line_item l ON l.opportunity_id = o.id AND l.quote_id IS NULL JOIN record r ON r.id = l.id AND r.deleted_at IS NULL
		GROUP BY o.id HAVING max(o.amount) IS NOT sum(l.total) LIMIT 1`).Scan(&off); err != sql.ErrNoRows {
		t.Fatalf("%s's amount is not its products' total (%v)", off, err)
	}
	// A visit is one fact on one day: a meeting about a deal is its event, never also a task of its own on another day.
	var twice string
	if err := app.DB.QueryRow(`SELECT t.subject FROM task t JOIN record r ON r.id = t.id JOIN event v ON v.what_id = t.what_id JOIN record vr ON vr.id = v.id
		WHERE r.owner_id = 1 AND t.type = 'Meeting' AND t.completed_at IS NULL AND r.deleted_at IS NULL AND vr.deleted_at IS NULL AND v.start_at >= ? LIMIT 1`, now.UTC().Format(time.RFC3339)).Scan(&twice); err != sql.ErrNoRows {
		t.Fatalf("%q is a task and an event on the same deal (%v)", twice, err)
	}
	// The stage's guidance says to send the quote: every deal of Maya's at Proposal has one to send.
	var unquoted string
	if err := app.DB.QueryRow(`SELECT r.name FROM opportunity o JOIN record r ON r.id = o.id JOIN stage s ON s.id = o.stage_id
		WHERE r.owner_id = 1 AND s.name = 'Proposal' AND r.deleted_at IS NULL AND NOT EXISTS (SELECT 1 FROM quote q WHERE q.opportunity_id = o.id) LIMIT 1`).Scan(&unquoted); err != sql.ErrNoRows {
		t.Fatalf("%s is at Proposal, whose guidance says to send the quote, and has none (%v)", unquoted, err)
	}
	// A deal in Proposal with no next step is told before any move that Negotiation needs one.
	var oven int64
	if err := app.DB.QueryRow(`SELECT id FROM record WHERE name = 'Deck oven upgrade'`).Scan(&oven); err != nil {
		t.Fatal(err)
	}
	if act := ask(maya, "GET", fmt.Sprint("/api/records/opportunity/", oven, "/next"), nil)["act"].(map[string]any); act["can_run"] != false {
		t.Fatalf("the Deck oven upgrade can be moved on without a next step: %v", act)
	}
	// A merge exists to choose between two values: one pair of accounts waiting for a person has
	// two phone numbers and two industries to choose from.
	var differ int
	must(nil, app.DB.QueryRow(`SELECT count(*) FROM same_pair p JOIN account a ON a.id = p.record_id JOIN account b ON b.id = p.other_id
		WHERE a.phone <> '' AND b.phone <> '' AND a.phone <> b.phone AND a.industry <> b.industry`).Scan(&differ))
	if differ == 0 {
		t.Fatal("no pair of accounts in Duplicates has two phone numbers to choose between")
	}
	fmt.Printf("\n%d records in %s. Run the CRM with its people, signed in as %s:\n\n  CRM_SEAL_KEY='%s' go run llocal.app/kit/cmd/llocal-dev -data %s -people web/e2e/people.json\n\nThen be any of them by opening their link:\n\n", n, data, people[0], testKey, data)
	for i, p := range team {
		role := strings.Join(p.Roles, ", ")
		if p.Owner {
			role = "owner, every role"
		}
		fmt.Printf("  %-14s %-18s http://localhost:8000/_llocal/switch?to=%d\n", p.Name, role, i)
	}
	fmt.Println()
}

var (
	firsts = []string{"Alex", "Bea", "Cole", "Dev", "Elena", "Finn", "Gia", "Hugo", "Iris", "Jon", "Kira", "Leo", "Mara", "Nico", "Opal", "Pia", "Quinn", "Rosa", "Seth", "Tess", "Uma", "Vic", "Wade", "Yara", "Zane",
		"Amara", "Ben", "Carmen", "Diego", "Esther", "Farid", "Greta", "Hiro", "Imani", "Jakob", "Lucia", "Malik", "Noor", "Oscar", "Paula", "Ravi", "Sofia", "Tariq", "Wendy", "Ximena",
		"Adaeze", "Bjorn", "Chloe", "Dmitri", "Eamon", "Fatima", "Gabriel", "Hana", "Ines", "Joaquin", "Keanu", "Layla", "Mateo", "Nadia", "Olu", "Priyanka", "Rhea", "Santiago", "Thea", "Yusuf",
		// Enough first names that a list sorted by name reads as a real one, not five of one name in a row.
		"Aaron", "Abigail", "Aditya", "Agnes", "Aiko", "Alana", "Alberto", "Alice", "Amir", "Andrea", "Angus", "Anika", "Anton", "Arjun", "Astrid", "Aurora", "Beatriz", "Bianca", "Blake", "Bruno",
		"Caleb", "Camila", "Cassius", "Celeste", "Chidi", "Clara", "Colm", "Connor", "Dalia", "Damian", "Daniela", "Dara", "Declan", "Delia", "Dina", "Dominic", "Edgar", "Eilidh", "Elif", "Emeka",
		"Emil", "Erin", "Ezra", "Felix", "Fiona", "Florence", "Gemma", "Gideon", "Gloria", "Gwen", "Hamza", "Harriet", "Hector", "Helga", "Ida", "Ifeoma", "Ilya", "Ivan", "Jada", "Jamal",
		"Janelle", "Jasper", "Javier", "Jia", "Joanna", "Jude", "Julian", "Kai", "Kamala", "Karim", "Katya", "Kenji", "Kofi", "Lars", "Laszlo", "Leila", "Lena", "Liam", "Lorenzo", "Lucas",
		"Lydia", "Mae", "Magnus", "Maren", "Marisol", "Matilda", "Maxine", "Mei", "Miguel", "Milan", "Mira", "Moses", "Naomi", "Nathan", "Neha", "Niall", "Nina", "Odette", "Omar", "Orla",
		"Owen", "Pablo", "Petra", "Philippa", "Rafael", "Ramona", "Reza", "Rohan", "Ruth", "Saanvi", "Sakura", "Samir", "Selma", "Simone", "Soren", "Stella", "Sunil", "Talia", "Teodor", "Tobias",
		"Tomas", "Valeria", "Vera", "Viktor", "Willa", "Xavier", "Yasmin", "Yuki", "Zainab", "Zofia"}
	lasts = []string{"Abbott", "Barros", "Chen", "Dalton", "Eze", "Flores", "Grant", "Haddad", "Ivers", "Jensen", "Kaur", "Lund", "Moreno", "Novak", "Okoro", "Price", "Quist", "Rao", "Silva", "Tran", "Ueda", "Vance", "Weiss", "Young", "Zeller",
		"Ahmed", "Becker", "Castro", "Doyle", "Engel", "Fujita", "Gomez", "Holt", "Iqbal", "Kowalski", "Lindgren", "Mbeki", "Nguyen", "Obi", "Petrov", "Lopez", "Sandoval", "Thorne", "Whitaker", "Yilmaz"}
	titles  = []string{"Owner", "General Manager", "Executive Chef", "Kitchen Manager", "Purchasing Manager", "Facilities Manager", "Operations", "Food Services Director"}
	cities  = []string{"Denver", "Boulder", "Fort Collins", "Aurora", "Lakewood", "Golden", "Greeley", "Longmont", "Pueblo", "Cheyenne", "Laramie", "Salt Lake City", "Santa Fe", "Bozeman"}
	streets = []string{"Bluebird", "Lone Pine", "Wildflower", "Granite Peak", "Cottonwood", "Larkspur", "North Fork", "Elkhorn", "Willow Creek", "Ponderosa", "Saddleback", "Fourmile", "Cedar Ridge", "Blue Spruce", "Red Rock", "Clear Creek", "High Plains", "Aspen Grove", "Iron Horse", "Silver Lake", "Juniper", "Prairie Wind", "Stone Bridge", "Two Rivers", "Sage Hill", "Canyon", "Old Mill", "Sunrise", "Timberline", "Meadowlark", "Copper Leaf"}
	kinds   = []string{"Grill", "Diner", "Bakery", "Café", "Tavern", "Kitchen", "Bistro", "Catering", "Deli", "Brewing", "Lodge", "Market", "Smokehouse", "Cantina", "Taphouse", "Pizzeria", "Senior Living", "Academy", "Country Club", "Hotel",
		"Noodle House", "Creamery", "Roasters", "Supper Club", "Food Hall", "Inn", "Steakhouse", "Bagels", "Taqueria", "Ramen"}
	jobs    = []string{"Walk-in cooler", "Dish room refit", "Hood and ventilation", "Combi oven", "Prep line refresh", "Bar refrigeration", "Fryer bank", "Range line", "Service plan", "Ice machines", "Pizza oven", "Reach-in freezers", "Kitchen build-out", "Blast chiller", "Steam table line", "Espresso bar", "Deck oven", "Second location package"}
	answers = []string{"Thanks for the photo. Could you send the model and serial number?", "Sorry about that. A technician can come tomorrow morning.", "That part ships today and should arrive in two days.",
		"Try switching it off for ten minutes, then on again, and tell us what the display shows.", "We have updated the invoice; the new copy is attached."}
	// How a case is closed out, in the words an agent would end on: each fits whatever the case was about.
	closings = []string{"That should sort it. Write back if anything is still off.", "All done on our side. It is noted on your account.", "Glad that is settled. Thank you for your patience.",
		"That is taken care of. Reply here if it comes up again.", "Sorted. Nothing more for you to do.", "Done, and confirmed with the team this morning.", "Closing this one now. Write any time.",
		"All set. Thanks for bearing with us.", "That is resolved. I have added a note for next time.", "Finished on our side. Thanks for the details, they saved time.",
		"Settled. You will not need to do anything further.", "That is everything. Do write if it is not as it should be."}
	// Each with what the customer said when it came in, and our first answer.
	problems = [][3]string{
		{"Oven not heating evenly", "The back of the oven runs much hotter than the front. Trays come out burnt at the back and pale at the door.", "Sounds like the convection fan. Is it spinning when the door is shut?"},
		{"Dishwasher leaves a film on plates", "Plates come out with a cloudy film since Monday. We changed nothing on our side.", "That is usually the detergent dose. Could you check the pump line isn't kinked?"},
		{"Cooler running warm", "The reach-in cooler on the line reads 45°F this morning. It was fine yesterday.", "Please check the condenser coil isn't furred with dust; a technician can come tomorrow if it is clean."},
		{"Ice machine leaking", "There is a puddle under the ice machine every morning. It looks like it comes from the back.", "The drain line is the likely cause. A technician can come tomorrow morning."},
		{"Fryer pilot keeps going out", "The pilot on fryer two goes out every few hours. We relight it and it holds for a while.", "Let the thermocouple dry for an hour after cleaning, then relight it."},
		{"Missing part in delivery", "The order arrived without the drain valve. The packing list says it should be there.", "Sorry about that. The drain valve ships today and should arrive in two days."},
		{"Warranty question", "Is the compressor on our walk-in still under warranty? It was installed in spring last year.", "It is: compressors are covered for five years from installation."},
		{"Hood fan is loud", "The hood fan started rattling at high speed. It is fine on low.", "A loose belt rattles at high speed. A technician can tighten it this week."},
		{"Door gasket torn", "The gasket on the freezer door has a tear along the bottom. The door frosts up now.", "A new gasket ships today. It pushes into the channel; no tools needed."},
		{"Display shows an error after cleaning", "After the cleaning cycle the display shows an error and the oven will not start.", "Could you send the code it shows? It tells us which sensor tripped."},
		{"Install date change", "Can we move the install of the new range to the week after? The floor won't be ready.", "Done: the install is moved to the following week, same time."},
		{"Invoice question", "Our last invoice charges for two service visits, but the technician came once.", "You're right, we charged twice. The corrected invoice is attached."},
		{"Steamer won't build pressure", "The steamer runs but never gets up to pressure. Food takes twice as long.", "The door seal may be leaking steam. Could you send a photo of it?"},
		{"Mixer bowl won't lock", "The bowl on the 20-quart mixer won't lock into place since it was dropped.", "The bowl arm may be bent. A technician can check it on Thursday."},
		{"Griddle has a cold spot", "There is a cold patch on the left side of the griddle, about a hand wide.", "One burner may be clogged. A technician can clean it tomorrow."},
		{"Water filter light stays on", "We changed the filter on the coffee brewer but the light still says to change it.", "Hold the reset button for five seconds after a filter change; the light goes off."},
		{"Salamander heats slowly", "The salamander takes twenty minutes to get hot; it used to take five.", "One element has likely failed. We'll send a new one."},
		{"Proofer door won't latch", "The proofer door springs open unless we wedge it shut.", "A new latch ships today; it fits with two screws."},
		{"Range knob broken", "A burner knob on the six-burner range snapped off. Can you send a new one?", "A new knob is on its way."},
		{"Freezer alarm at night", "The freezer alarm goes off every night around 2 AM and stops by morning.", "That is the defrost cycle. We can shorten it on our next visit."},
		{"Slicer blade guard cracked", "The guard on the slicer has a crack. We stopped using it to be safe.", "Good call to stop. A new guard ships today."},
		{"Coffee brewer drips slowly", "The brewer takes ten minutes for a pot now and the coffee is weak.", "It needs descaling. Run the cleaning cycle twice and tell us if it helps."},
		{"Wrong model delivered", "We ordered the two-door reach-in and a one-door model arrived.", "Sorry. The two-door model is on its way and we'll collect the other."},
		{"Booking a service visit", "Can someone come for the yearly service on our ovens next month?", "Happy to. Our dispatcher will call to book a day."},
	}
)

// been is the last time the clock read hour:minute by now: this morning's, or before it comes, yesterday's.
func been(now time.Time, hour, minute int) time.Time {
	at := time.Date(now.Year(), now.Month(), now.Day(), hour, minute, 0, 0, now.Location())
	if at.After(now) {
		return at.AddDate(0, 0, -1)
	}
	return at
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func pick(rng *rand.Rand, of ...string) string { return of[rng.Intn(len(of))] }

// industry is what a firm's name says it does: a school teaches, a brewery makes, a shop sells.
func industry(name string) string {
	for _, k := range []struct{ suffix, industry string }{{"Academy", "Education"}, {"Senior Living", "Healthcare"}, {"Brewing", "Manufacturing"}, {"Roasters", "Manufacturing"},
		{"Creamery", "Manufacturing"}, {"Market", "Retail"}, {"Bakery", "Retail"}, {"Deli", "Retail"}, {"Bagels", "Retail"}, {"Food Hall", "Retail"}} {
		if strings.HasSuffix(name, k.suffix) {
			return k.industry
		}
	}
	return "Hospitality"
}

// company is a made-up firm's name, in the few ways real ones are named: after a place, a family or a town.
func company(rng *rand.Rand) string {
	switch rng.Intn(10) {
	case 0, 1:
		return pick(rng, lasts...) + "’s " + pick(rng, kinds...)
	case 2:
		return pick(rng, cities...) + " " + pick(rng, kinds...)
	default:
		return pick(rng, streets...) + " " + pick(rng, kinds...)
	}
}

// phone is a number no other record of the demo has, so no rule pairs two strangers; it draws
// from rng as it always did, so the rest of the company is what it always was.
func phone(rng *rand.Rand) string {
	pick3(rng)
	rng.Intn(100)
	phones++
	return fmt.Sprintf("(%d) 555-01%02d", areas[phones/100%len(areas)], phones%100)
}

var (
	phones int
	areas  = []int{303, 720, 970, 719, 307, 801, 385, 435, 505, 575, 406, 208, 602, 480, 520, 702, 775, 916, 509, 541}
)

func pick3(rng *rand.Rand) int { return []int{303, 720, 970, 307, 801, 505}[rng.Intn(6)] }

func lower(s string) string {
	out := []rune{}
	for _, r := range s {
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		out = append(out, r)
	}
	return string(out)
}

// slug is a name as a made-up mail domain: letters only, an accented one as its plain letter.
func slug(s string) string {
	out := []rune{}
	for _, r := range strings.NewReplacer("é", "e", "è", "e", "á", "a", "ñ", "n", "ü", "u", "ö", "o", "ç", "c").Replace(lower(s)) {
		if r >= 'a' && r <= 'z' {
			out = append(out, r)
		}
	}
	return string(out)
}

// display is the photo a customer sends of a cooler's controller: a dark panel reading HI in red.
func display() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 480, 320))
	fill := func(x, y, w, h int, c color.RGBA) {
		draw.Draw(img, image.Rect(x, y, x+w, y+h), &image.Uniform{c}, image.Point{}, draw.Src)
	}
	fill(0, 0, 480, 320, color.RGBA{0xc9, 0xcd, 0xd2, 0xff})
	fill(60, 50, 360, 220, color.RGBA{0x2a, 0x2d, 0x33, 0xff})
	fill(84, 74, 312, 132, color.RGBA{0x14, 0x15, 0x18, 0xff})
	red := color.RGBA{0xf0, 0x3a, 0x2e, 0xff}
	for _, bar := range [][4]int{{150, 100, 16, 80}, {206, 100, 16, 80}, {150, 132, 72, 16}, {262, 100, 68, 14}, {288, 100, 16, 80}, {262, 166, 68, 14}} {
		fill(bar[0], bar[1], bar[2], bar[3], red)
	}
	for i := range 3 {
		fill(110+i*110, 226, 40, 24, color.RGBA{0x4a, 0x4f, 0x58, 0xff})
	}
	var out bytes.Buffer
	png.Encode(&out, img)
	return out.Bytes()
}

// letters is the demo's mail from a record, through Maya's practice mailbox, each at the
// moment it would have happened: a deal's thread with its customer and the contract going back
// and forth, a thread only she reads with a reply waiting to go, and a sender nobody knows yet.
func letters(t *testing.T, app *kit.App, svc *engine.Engine, ask func(int, string, string, any) map[string]any, now time.Time, deal, account int64) {
	const maya, box = 1, "maya@alderwoodkitchen.example"
	defer func() { svc.Now = func() time.Time { return now } }()
	moment := func(days, hour, minute int) time.Time {
		d := now.AddDate(0, 0, -days)
		return time.Date(d.Year(), d.Month(), d.Day(), hour, minute, 0, 0, now.Location())
	}
	pump := func(at time.Time) {
		svc.Now = func() time.Time { return at }
		if _, err := app.DB.Exec(`UPDATE job SET run_at = ? WHERE kind IN ('sync_mail', 'send_mail') AND failed_at IS NULL`, at.UTC().Format(time.RFC3339)); err != nil {
			t.Fatal(err)
		}
		for ask(maya, "POST", "/api/work", map[string]any{})["more"] == true {
		}
	}
	// What is set up is set up today, as Setup's audit trail tells it; only the mail is told at the moments it happened.
	svc.Now = func() time.Time { return now }
	ask(maya, "PATCH", "/api/me/settings", map[string]any{"signature": "Maya Okafor\nAlderwood Kitchen Co. · (303) 555-0298"})
	ask(maya, "POST", "/api/connections/practice", map[string]any{})
	// With her calendar connected, her booking page's bookings get a Meet link.
	pages, err := svc.BookingPages(context.Background(), &base.Viewer{ID: maya})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pages {
		if p.Slug == "maya" {
			p.Meeting, p.Week = "meet", nil
			if _, err := svc.SaveBookingPage(context.Background(), &base.Viewer{ID: maya}, p); err != nil {
				t.Fatal(err)
			}
		}
	}
	// The salespeople have practice mailboxes of their own: whoever tries the demo as one can write, and schedule, mail.
	// Ana, the newest, has none yet, so the demo still shows what a person without one sees.
	// Made as an Admin makes one, at each person's own address and for them alone.
	for _, p := range []struct {
		id   int64
		name string
	}{{2, "tom"}, {3, "sam"}, {7, "hannah"}} {
		if _, err := svc.Practice(context.Background(), &base.Viewer{ID: p.id, Email: p.name + "@alderwoodkitchen.example", Admin: true}); err != nil {
			t.Fatal(err)
		}
	}
	// Maya set them up: Setup's audit trail says so.
	if _, err := app.DB.Exec(`UPDATE setup_audit SET user_id = 1 WHERE area = 'connection' AND user_id IN (2, 3, 7)`); err != nil {
		t.Fatal(err)
	}
	pump(moment(9, 8, 1))
	svc.Now = func() time.Time { return now }
	person := func(first, last, title string) (float64, string) {
		address := fmt.Sprintf("%s.%s@%s.example", lower(first), lower(last), slug("Lakeshore Country Club"))
		made := ask(maya, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"first_name": first, "last_name": last, "title": title, "email": address, "account_id": account}})
		return made["id"].(float64), address
	}
	ask(maya, "PUT", fmt.Sprint("/api/accounts/", account, "/domains"), map[string]any{"domains": []string{slug("Lakeshore Country Club") + ".example"}})
	grace, graceAt := person("Grace", "Holloway", "General Manager")
	owen, owenAt := person("Owen", "Pratt", "Executive Chef")
	contract := ask(maya, "POST", fmt.Sprint("/api/records/opportunity/", deal, "/files?name=", url.QueryEscape("Contract draft.pdf")), []byte("%PDF-1.4\n"+strings.Repeat("contract ", 6000)))
	write := func(at time.Time, body map[string]any) {
		svc.Now = func() time.Time { return at }
		body["record_id"] = deal
		ask(maya, "POST", "/api/mail/send", body)
		pump(at.Add(time.Minute))
	}
	last := func() string {
		out := svc.StandIn.Sent(box)
		return out[len(out)-1].ID
	}
	arrive := func(at time.Time, m engine.Message) {
		m.ID, m.To, m.Date = fmt.Sprintf("<%d@%s>", at.Unix(), strings.SplitN(m.From, "@", 2)[1]), []string{box}, at
		svc.StandIn.Deliver(box, m)
		pump(at.Add(time.Minute))
	}
	write(moment(5, 9, 20), map[string]any{"person_id": grace, "subject": "Banquet kitchen ranges: contract and drawings", "file_ids": []any{contract["id"]},
		"body": "Hi Grace,\n\nThe contract for the six ranges and the hood is attached, with the line drawing Owen asked for. The price holds through January 15."})
	arrive(moment(5, 15, 5), engine.Message{From: graceAt, Name: "Grace Holloway", Subject: "Re: Banquet kitchen ranges: contract and drawings", InReplyTo: last(),
		Text: "Thanks, Maya. Two things from our side: can delivery wait until the week of February 9, and is the hood’s fire system in the price?\n\nGrace\n\nOn Tuesday Maya Okafor wrote:\n> Hi Grace,\n> The contract for the six ranges and the hood is attached."})
	var asked float64
	if err := app.DB.QueryRow(`SELECT max(id) FROM item WHERE kind = 'email' AND direction = 'in'`).Scan(&asked); err != nil {
		t.Fatal(err)
	}
	write(moment(4, 10, 10), map[string]any{"person_id": grace, "reply_to": asked, "subject": "Re: Banquet kitchen ranges: contract and drawings",
		"body": "Yes to both. The week of February 9 works, and the fire suppression is included: it is line 4 of the contract."})
	arrive(moment(2, 16, 40), engine.Message{From: graceAt, Name: "Grace Holloway", Subject: "Re: Banquet kitchen ranges: contract and drawings", InReplyTo: last(),
		Text:  "Our counsel marked up sections 6 and 9. The redlines are attached. If those work for you, we can sign next week.\n\nGrace",
		Files: []engine.Attachment{engine.Carried("Contract redlines.pdf", []byte("%PDF-1.4\n"+strings.Repeat("redline ", 3000)))}})
	// Owen writes to her alone: a thread from her own mailbox is hers to read until she shares it.
	arrive(moment(3, 11, 30), engine.Message{From: owenAt, Name: "Owen Pratt", Subject: "Between us: the old ranges",
		Text: "Maya, off the record: two of the old ranges may have some resale value. Could you ask around before I raise it with Grace?\n\nOwen"})
	var theirs float64
	if err := app.DB.QueryRow(`SELECT i.id FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE c.subject = 'Between us: the old ranges'`).Scan(&theirs); err != nil {
		t.Fatal(err)
	}
	tomorrow := now.AddDate(0, 0, 1)
	svc.Now = func() time.Time { return been(now, 9, 40) }
	ask(maya, "POST", "/api/mail/send", map[string]any{"record_id": deal, "person_id": owen, "subject": "Re: Between us: the old ranges", "reply_to": theirs,
		"send_at": time.Date(tomorrow.Year(), tomorrow.Month(), tomorrow.Day(), 8, 0, 0, 0, now.Location()).UTC().Format(time.RFC3339),
		"body":    "Owen, I asked two dealers. One will take both ranges for a fair credit. I’ll bring the numbers on Thursday."})
	// Someone at the club nobody knows yet: kept on the account by its domain, and offered as a contact there.
	arrive(moment(1, 9, 5), engine.Message{From: "lena.fischer@" + slug("Lakeshore Country Club") + ".example", Name: "Lena Fischer", Subject: "Invoice address for the ranges",
		Text: "Hello, I handle accounts payable at the club. Where should the deposit invoice be sent?\n\nLena Fischer"})
	// Someone the CRM doesn't know yet writes first: held on her From outside list, to file, make a lead of, or let go.
	arrive(moment(1, 13, 15), engine.Message{From: "jordan@pikebuilders.example", Name: "Jordan Pike", Subject: "Quote for a restaurant fit-out",
		Text: "Hello Maya, a friend at Lakeshore gave me your name. We are fitting out a 60-seat restaurant in the spring and need ranges, a hood and a walk-in cooler. Could you quote it?\n\nJordan Pike\nPike Builders"})
	// And someone she met at a trade show and wrote to herself: kept, hers alone, until she files it.
	met := moment(2, 17, 30)
	svc.StandIn.Deliver(box, engine.Message{ID: fmt.Sprintf("<%d@alderwoodkitchen.example>", met.Unix()), From: box, Name: "Maya Okafor", To: []string{"ivy@chenhospitality.example"}, Date: met,
		Subject: "Following up from the trade show", Text: "Hi Ivy,\n\nGood to meet you at the show. Here is the brochure for the induction line we talked about. Happy to bring a demo unit by.\n\nMaya"})
	pump(met.Add(time.Minute))
	// A walkthrough of the ranges on Zoom: Grace came by her address, Owen by phone with only his name, so who he was is a guess to confirm.
	walked := moment(3, 15, 0).UTC().Format(time.RFC3339)
	ref := "zoom:Kq3vR8wTQ2mYbN5pXc7dLg=="
	sum := sha256.Sum256([]byte(ref))
	walk, err := app.DB.Exec(`INSERT INTO conversation (kind, subject, item_count, last_item_at, created_at) VALUES ('meeting', 'Range walkthrough', 1, ?1, ?1)`, walked)
	if err != nil {
		t.Fatal(err)
	}
	walkID, _ := walk.LastInsertId()
	said := "Who came\nMaya Okafor · 46 min\nGrace Holloway · 45 min\nOwen Pratt · 38 min"
	item, err := app.DB.Exec(`INSERT INTO item (conversation_id, kind, is_public, occurred_at, ref, ref_key, url, duration_seconds, created_through, created_at, body) VALUES (?, 'meeting', 1, ?, ?, ?, 'https://us06web.zoom.us/rec/share/walkthrough', 2760, 'zoom', ?2, ?)`,
		walkID, walked, ref, int64(binary.BigEndian.Uint64(sum[:8])), said)
	if err != nil {
		t.Fatal(err)
	}
	itemID, _ := item.LastInsertId()
	for _, q := range []string{
		`INSERT INTO item_search (rowid, body) VALUES (?1, 'Range walkthrough ' || ?2)`,
		`INSERT INTO endpoint (kind, address, name, user_id, created_at) VALUES ('email', 'maya@alderwoodkitchen.example', 'Maya Okafor', 1, ?4) ON CONFLICT (kind, address) DO NOTHING`,
		`INSERT INTO endpoint (kind, address, name, created_at) VALUES ('other', 'zoom:guest:Kq3vR8wTQ2mYbN5pXc7dLg==:2', 'Owen Pratt', ?4)`,
		`INSERT INTO participant (item_id, endpoint_id, role, seconds) SELECT ?1, id, 'attendee', 2760 FROM endpoint WHERE kind = 'email' AND address = 'maya@alderwoodkitchen.example'`,
		`INSERT INTO participant (item_id, endpoint_id, role, seconds) SELECT ?1, id, 'attendee', 2700 FROM endpoint WHERE kind = 'email' AND address = ?5`,
		`INSERT INTO participant (item_id, endpoint_id, role, seconds, guess_person_id) SELECT ?1, id, 'attendee', 2280, ?6 FROM endpoint WHERE kind = 'other' AND address = 'zoom:guest:Kq3vR8wTQ2mYbN5pXc7dLg==:2'`,
		`INSERT INTO conversation_link (conversation_id, record_id, reason, via_record_id, created_at) VALUES (?3, ?7, 'participant', NULL, ?4), (?3, ?8, 'account', ?7, ?4), (?3, ?9, 'opportunity', ?8, ?4)`,
	} {
		if _, err := app.DB.Exec(q, itemID, said, walkID, walked, graceAt, owen, grace, account, deal); err != nil {
			t.Fatal(q, err)
		}
	}
	// A customer of each salesperson with a mailbox writes about their largest open deal, and waits on their answer: Sam's, the manager's and Hannah's.
	for _, w := range []struct {
		user         int
		name         string
		days, h, m   int
		subject, ask string
	}{
		{3, "sam", 1, 14, 20, "Lead time on the order", "Hi Sam, before we sign: what is the lead time if we order this month, and can install fall on a Monday?"},
		{2, "tom", 1, 9, 10, "Can we split the deposit?", "Hi Tom, our finance lead asks whether the deposit can be paid in two parts, half now and half on delivery."},
		{7, "hannah", 2, 10, 5, "Gas or electric?", "Hi Hannah, the landlord has asked whether the new line runs on gas or electric. Which would you recommend for our space?"},
	} {
		var who, at string
		if err := app.DB.QueryRow(`SELECT p.first_name || ' ' || p.last_name, p.email FROM opportunity o JOIN record r ON r.id = o.id JOIN stage s ON s.id = o.stage_id
			JOIN opportunity_contact_role c ON c.opportunity_id = o.id JOIN person p ON p.id = c.contact_id
			WHERE r.owner_id = ? AND r.deleted_at IS NULL AND s.category = 'open' AND p.email IS NOT NULL ORDER BY o.amount DESC LIMIT 1`, w.user).Scan(&who, &at); err != nil {
			t.Fatal(err)
		}
		asked := moment(w.days, w.h, w.m)
		svc.StandIn.Deliver(w.name+"@alderwoodkitchen.example", engine.Message{ID: fmt.Sprintf("<%d@%s>", asked.Unix(), strings.SplitN(at, "@", 2)[1]), From: at, Name: who, To: []string{w.name + "@alderwoodkitchen.example"}, Date: asked,
			Subject: w.subject, Text: w.ask + "\n\n" + strings.Fields(who)[0]})
		pump(asked.Add(time.Minute))
	}
	var offered, threads, waiting int
	if err := app.DB.QueryRow(`SELECT (SELECT count(*) FROM contact_offer WHERE account_id = ?), (SELECT count(*) FROM conversation WHERE kind = 'email'), (SELECT count(*) FROM outbox WHERE state = 'waiting' AND purpose = 'message')`,
		account).Scan(&offered, &threads, &waiting); err != nil || offered != 1 || threads != 8 || waiting != 1 {
		t.Fatalf("the demo's mail: %d offered, %d threads, %d waiting (%v)", offered, threads, waiting, err)
	}
}

// desk is the support desk of the demo, one world told through the stand-in mailbox and the
// same API the screens use, each step at the moment it would have happened: a mailbox for
// Tier 1, a help center of a dozen articles, saved replies, a contact form, and the cases of a
// dozen customers. Each customer is one contact at their account, with the cases they have had
// before; a case that came by mail is answered through the practice mailbox, one from the form
// or the phone on the customer's page, never both. What is open today is placed by how much of
// each promise has run, counted in the hours the promise counts, so the desk has something
// late, something close and something waiting whatever the hour it is seeded at.
func desk(t *testing.T, app *kit.App, svc *engine.Engine, ask func(int, string, string, any) map[string]any, now time.Time) {
	const maya, luis, kai = 1, 4, 6
	denver, _ := time.LoadLocation("America/Denver")
	shut := func(d time.Time) bool {
		return d.Weekday() == time.Saturday || d.Weekday() == time.Sunday || d.Month() == time.December && d.Day() == 25 && d.Year() == now.Year() ||
			d.Month() == time.January && d.Day() == 1 && d.Year() == now.Year()+1
	}
	// worked is the moment so many minutes of the office's hours ago: what a clock that counts
	// them has run since. Nine to five, Monday to Friday, shut on the holidays the seed names.
	worked := func(minutes int) time.Time {
		at := now.In(denver)
		for {
			open := time.Date(at.Year(), at.Month(), at.Day(), 9, 0, 0, 0, denver)
			if shut(at) || !at.After(open) {
				at = open.AddDate(0, 0, -1).Add(8 * time.Hour)
				continue
			}
			if at.After(open.Add(8 * time.Hour)) {
				at = open.Add(8 * time.Hour)
			}
			if run := int(at.Sub(open) / time.Minute); minutes <= run {
				return at.Add(-time.Duration(minutes) * time.Minute)
			} else {
				minutes -= run
			}
			at = open.AddDate(0, 0, -1).Add(8 * time.Hour)
		}
	}
	// days is an hour of the working day so many working days before today.
	days := func(back, hour, minute int) time.Time {
		d := now.In(denver)
		for back > 0 {
			if d = d.AddDate(0, 0, -1); !shut(d) {
				back--
			}
		}
		return time.Date(d.Year(), d.Month(), d.Day(), hour, minute, 0, 0, denver)
	}
	ago := func(minutes int) time.Time { return now.Add(-time.Duration(minutes) * time.Minute) }
	pump := func(at time.Time) {
		svc.Now = func() time.Time { return at }
		if _, err := app.DB.Exec(`UPDATE job SET run_at = ? WHERE kind IN ('fetch_mail', 'send_mail', 'flow_run') AND failed_at IS NULL`, at.UTC().Format(time.RFC3339)); err != nil {
			t.Fatal(err)
		}
		for ask(maya, "POST", "/api/work", map[string]any{})["more"] == true {
		}
	}
	const support = "support@alderwoodkitchen.example"
	// mail arrives at the support address from a customer; answering has it thread under our last mail.
	mail := func(at time.Time, from, name, subject, text string, more ...func(*engine.Message)) {
		svc.Now = func() time.Time { return at }
		m := engine.Message{ID: fmt.Sprintf("<%d@%s>", at.UnixNano(), from[strings.Index(from, "@")+1:]), From: from, Name: name, To: []string{support}, Subject: subject, Text: text, Date: at}
		for _, change := range more {
			change(&m)
		}
		svc.StandIn.Deliver(support, m)
		pump(at)
	}
	answering := func(m *engine.Message) {
		sent := svc.StandIn.Sent(support)
		m.InReplyTo, m.Subject = sent[len(sent)-1].ID, "Re: "+sent[len(sent)-1].Subject
	}
	as := func(at time.Time, person int, method, path string, body any) map[string]any {
		svc.Now = func() time.Time { return at }
		out := ask(person, method, path, body)
		pump(at)
		return out
	}
	// Each customer writes from their own place.
	visits := 0
	visit := func(at time.Time, path string, form url.Values) {
		svc.Now = func() time.Time { return at }
		r := httptest.NewRequest("POST", path, strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		visits++
		r.Header.Set("X-Real-IP", fmt.Sprint("198.51.100.", 40+visits))
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		if w.Code >= 400 {
			t.Fatalf("POST %s: %d %s", path, w.Code, w.Body)
		}
		pump(at)
	}
	kase := func(subject string) float64 {
		var id float64
		if err := app.DB.QueryRow(`SELECT id FROM support_case WHERE subject = ? ORDER BY id DESC LIMIT 1`, subject).Scan(&id); err != nil {
			t.Fatalf("the case %q: %v", subject, err)
		}
		return id
	}
	on := func(id float64, rest string) string { return fmt.Sprintf("/api/cases/%.0f%s", id, rest) }
	link := func(person int, id float64, which string) string {
		return strings.TrimPrefix(ask(person, "GET", on(id, "/customer-links"), nil)[which].(string), "https://crm.example.llocal.app")
	}
	var tier1 float64
	app.DB.QueryRow(`SELECT id FROM _group WHERE name = 'Tier 1'`).Scan(&tier1)
	ask(maya, "POST", "/api/setup/mailboxes", map[string]any{"address": support, "team_id": tier1})
	// Tier 2 takes what Tier 1 hands on: it holds cases and their customers too.
	var tier2 float64
	app.DB.QueryRow(`SELECT id FROM _group WHERE name = 'Tier 2'`).Scan(&tier2)
	ask(maya, "PATCH", fmt.Sprintf("/api/setup/access/teams/%.0f", tier2), map[string]any{"objects": []string{"case", "contact"}})
	// Everyone in support reads every case, as at most desks: a case handed on is still there to follow.
	ask(maya, "PATCH", "/api/setup/access/objects/case", map[string]any{"default_access": "read"})

	// The help center: five sections, a dozen articles, one internal and one still a draft.
	categories := []string{"Ovens & ranges", "Refrigeration", "Dishwashing", "Orders & delivery", "Warranty & billing"}
	var values []map[string]any
	for _, c := range categories {
		values = append(values, map[string]any{"value": c})
	}
	ask(maya, "PATCH", "/api/setup/fields/article/category", map[string]any{"values": values})
	for i, a := range []struct{ title, category, visibility, body string }{
		{"Clear an E-34 error on a combi oven", "Ovens & ranges", "public", "<p>E-34 means the steam generator's level sensor reads dry after a cleaning cycle.</p><ol><li>Switch the oven off and let it cool for 20 minutes.</li><li>Open the drain cover and remove any scale from the sensor tip with a soft brush.</li><li>Run a short rinse cycle, then switch on again.</li></ol><p>If the code comes back after a second rinse, the sensor harness needs a technician.</p>"},
		{"Calibrate an oven's thermostat", "Ovens & ranges", "public", "<p>Put an oven thermometer on the middle rack, heat to 350°F and wait 20 minutes. If the reading is more than 15° off, turn the calibration screw behind the dial a quarter turn for every 10°.</p>"},
		{"Light a fryer's pilot", "Ovens & ranges", "public", "<p>Turn the gas valve to <strong>Pilot</strong>, hold it in and press the igniter until the flame catches. Keep holding for 30 seconds so the thermocouple warms, then let go.</p><p>A pilot that goes out after cleaning usually has a wet thermocouple: let it dry for an hour.</p>"},
		{"A walk-in cooler running warm", "Refrigeration", "public", "<p>Check three things first: the door closes on its own and the gasket seals all round; the condenser coil is not furred with dust; nothing blocks the evaporator fan.</p><p>A cooler above 41°F for over four hours: move what is in it and call us.</p>"},
		{"Clean an ice machine", "Refrigeration", "public", "<p>Every six months: empty the bin, run the cleaning cycle with nickel-safe cleaner, then the sanitising cycle. Throw away the first two batches of ice.</p>"},
		{"Glasses come out of the dish machine with spots", "Dishwashing", "public", "<p>Spots are almost always rinse aid or water hardness. Check the rinse aid drum is not empty and the dose is at least 2 ml a rack; if your water is hard, a softener cartridge fixes it for good.</p>"},
		{"A dish machine that will not drain", "Dishwashing", "public", "<p>Switch off, then lift out the scrap screen and the drain ball. Rinse both, check the drain hose has no kink, and run a short cycle empty.</p>"},
		{"Track a delivery", "Orders & delivery", "public", "<p>Every order mail has a tracking link. Freight deliveries are booked by phone the day before: someone must be there to sign.</p>"},
		{"Report a part missing from a delivery", "Orders & delivery", "public", "<p>Write to us within 7 days of delivery with your order number and a photo of the packing list. We send the part at no charge.</p>"},
		{"What the warranty covers", "Warranty & billing", "public", "<p>Parts and labour for two years from installation, and compressors for five. Wear parts (gaskets, filters, bulbs) are covered for 90 days.</p>"},
		{"Escalating to Tier 2", "Warranty & billing", "internal", "<p>Hand a case to Tier 2 when a unit is down for service or the same fault comes back within 30 days. Note what was tried.</p>"},
		{"Change the card we bill", "Warranty & billing", "public", "<p>Write to billing with the last four digits of the old card and we'll send a secure link to add the new one.</p>"},
	} {
		// Written over the weeks before, as a help center grows.
		d := now.AddDate(0, 0, i*5-60)
		at := time.Date(d.Year(), d.Month(), d.Day(), 10+i%6, 15, 0, 0, now.Location())
		made := as(at, maya, "POST", "/api/records/article", map[string]any{"values": map[string]any{"title": a.title, "category": a.category, "visibility": a.visibility, "body": a.body}})
		if a.title != "Change the card we bill" {
			as(at.Add(40*time.Minute), maya, "POST", fmt.Sprintf("/api/articles/%.0f/publish", made["id"]), map[string]any{})
		}
	}

	// How readers answered "Was this helpful?" so far.
	for slug, votes := range map[string][2]int{"clear-an-e-34-error-on-a-combi-oven": {31, 4}, "a-walk-in-cooler-running-warm": {18, 2}, "glasses-come-out-of-the-dish-machine-with-spots": {12, 9},
		"track-a-delivery": {7, 1}, "what-the-warranty-covers": {22, 6}, "light-a-fryer-s-pilot": {9, 0}} {
		if _, err := app.DB.Exec(`UPDATE article SET helpful = ?, unhelpful = ? WHERE slug = ?`, votes[0], votes[1], slug); err != nil {
			t.Fatal(err)
		}
	}

	// Saved replies: one for everyone, one for Tier 1, one of Luis's own.
	ask(maya, "POST", "/api/macros", map[string]any{"name": "Ask for the model and serial", "whose": "everyone", "actions": []map[string]any{
		{"do": "text", "text": "Hi {{Contact.FirstName}}, could you send the model and serial number? They are on the plate inside the door."}, {"do": "set", "values": map[string]any{"type": "Problem"}}}})
	ask(maya, "POST", "/api/macros", map[string]any{"name": "Book field service", "whose": "team", "team_id": tier1, "actions": []map[string]any{
		{"do": "text", "text": "Hi {{Contact.FirstName}}, we'll send a technician. Our dispatcher will call to book a time."}, {"do": "set", "values": map[string]any{"priority": "High", "type": "Incident"}},
		{"do": "tag", "tag": "Field service"}}})
	ask(luis, "POST", "/api/macros", map[string]any{"name": "Glad it works", "whose": "mine", "actions": []map[string]any{{"do": "text", "text": "Glad that sorted it. Write any time."}}})

	// The contact form behind Contact us.
	ask(maya, "POST", "/api/setup/forms", map[string]any{"name": "Contact support", "object": "case", "thanks_text": "Thanks, we have it.", "owner_team_id": tier1, "fields": []map[string]any{
		{"field": "supplied_name", "label": "Your name", "required": true}, {"field": "supplied_email", "label": "Your email", "required": true}, {"field": "type", "label": "What is it about?"},
		{"field": "subject", "label": "In a few words", "required": true}, {"field": "description", "label": "What happened?"}}})

	// ---- The customers. Those Sales already knows are the contacts they are; the rest are new
	// people at accounts the company has sold to, each one contact with their own address.
	who := map[string][2]any{}
	// Their numbers are the next the company's phone book has, drawn from no one else's dice.
	numbers := rand.New(rand.NewSource(1))
	for _, c := range []struct{ first, last, title, account string }{
		{"Rosa", "Silva", "Kitchen manager", "Tidewater Seafood"}, {"Theo", "Abbott", "Head baker", "Blue Door Bakery"}, {"Pia", "Price", "Kitchen lead", "Northgate Food Court"},
		{"Wade", "Vance", "Business manager", "Summit Senior Living"}, {"Ines", "Halvorsen", "Lodge kitchen lead", "Bridger Bowl Lodge"},
	} {
		var account any
		if err := app.DB.QueryRow(`SELECT id FROM account WHERE name = ?`, c.account).Scan(&account); err != nil {
			t.Fatalf("the account %s: %v", c.account, err)
		}
		as(days(30, 10, 0), maya, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"first_name": c.first, "last_name": c.last, "title": c.title, "account_id": account, "phone": phone(numbers),
			"email": fmt.Sprintf("%s.%s@%s.example", lower(c.first), lower(c.last), slug(c.account))}})
	}
	rows, err := app.DB.Query(`SELECT first_name || ' ' || last_name, id, account_id, email FROM person WHERE account_id IN (SELECT id FROM account WHERE name IN ('Tidewater Seafood', 'Blue Door Bakery',
		'Northgate Food Court', 'Summit Senior Living', 'Bridger Bowl Lodge', 'Maple & Rye', 'Riverside School District', 'Copper Kettle Brewing', 'Brightwater Hotel Group', 'Harvest Table Catering',
		'St. Anne’s Hospital', 'Elm Street Bistro')) ORDER BY id DESC`)
	if err != nil {
		t.Fatal(err)
	}
	address := map[string]string{}
	for rows.Next() {
		var name, email string
		var id, account any
		if err := rows.Scan(&name, &id, &account, &email); err != nil {
			t.Fatal(err)
		}
		who[name], address[name] = [2]any{id, account}, email
	}
	rows.Close()
	// phoned is a case an agent takes by phone: what the customer said, written down as it was
	// made. It is the agent's, and Tier 1's to read, as the cases its mailbox brings in are.
	phoned := func(at time.Time, agent int, name, subject, said string, more map[string]any) float64 {
		if who[name][0] == nil {
			t.Fatalf("the desk's customer %s is not among the contacts", name)
		}
		values := map[string]any{"subject": subject, "description": said, "contact_id": who[name][0], "account_id": who[name][1], "origin": "Phone", "owner_id": agent, "owner_team_id": tier1}
		for k, v := range more {
			values[k] = v
		}
		return as(at, agent, "POST", "/api/records/case", map[string]any{"values": values})["id"].(float64)
	}

	// ---- What each of them has had before: taken by phone, answered, solved, and rated by most.
	for i, h := range []struct {
		name, subject, said, answer string
		agent, back                 int
		rated                       string
		remark                      string
	}{
		{"Hank Sorensen", "Milk cooler lid hinge", "The lid on the cafeteria milk cooler drops shut on the kids' hands. The hinge has no hold left.", "Hi Hank, a new hinge pair ships today. Two screws each side; the old holes line up.", luis, 25, "good", ""},
		{"Ines Halvorsen", "Hood filter sizes", "Which filters fit the hood over the lodge grill? Ours are bent and I can't read the plate.", "Hi Ines, yours takes four 20 × 20 baffle filters. I've sent the part number to your address.", luis, 22, "", ""},
		{"Marcus Lee", "Freezer door heater strip", "The banquet freezer door ices shut overnight. We chip it open every morning.", "Hi Marcus, the door heater strip has failed. A technician fits a new one on Thursday morning.", kai, 20, "good", ""},
		{"Carla Mendes", "Tray line belt squeals", "The tray line belt squeals on every start. It runs, but the ward staff are complaining.", "Hi Carla, that is the tension roller. A technician is with you tomorrow before breakfast service.", kai, 18, "good", "Fixed on the first visit."},
		{"Priya Nair", "Steamer gasket order", "We need two door gaskets for the steamers on the banquet line.", "Hi Priya, both gaskets ship today and should be with you on Wednesday.", luis, 16, "good", "Arrived a day early."},
		{"Wade Vance", "Service visit moved", "Can the quarterly service visit move to a Tuesday? The inspector is in on the day you booked.", "Hi Wade, done: the visit is moved to the Tuesday, same time.", luis, 15, "good", ""},
		{"Abel Ortiz", "Prep cooler drawer sticks", "The bottom drawer on the prep cooler jams halfway. We are pulling it out with two hands.", "Hi Abel, the slide has lost a bearing. A new pair ships today and clips in.", luis, 14, "good", ""},
		{"Dana Reyes", "Salamander igniter", "The salamander on the pass clicks but won't light. We are lighting it by hand.", "Hi Dana, the igniter electrode is worn. A new one ships today; it is one screw.", kai, 13, "good", ""},
		{"Rosa Silva", "Reach-in door will not seal", "The door on the fish reach-in pops open unless we lean on it.", "Hi Rosa, the hinge cam is worn. A new one ships today; it clips in without tools.", luis, 12, "good", "Luis had it sorted the same morning."},
		{"Owen Brandt", "Range knob snapped off", "A burner knob on the six-burner range snapped off. Can you send a new one?", "Hi Owen, a new knob is on its way.", luis, 11, "bad", "The first knob was for the wrong range."},
		{"Jules Park", "Glass washer leaves a film", "Pint glasses come out of the glass washer with a film since the new detergent arrived.", "Hi Jules, that detergent needs half the dose. Turn the pump down to 2 and run a rack.", kai, 9, "good", ""},
	} {
		in := days(h.back, 9+i%6, 10+(i*17)%45)
		id := phoned(in, h.agent, h.name, h.subject, h.said, nil)
		as(in.Add(time.Duration(22+i*9)*time.Minute), h.agent, "POST", on(id, "/solve"), map[string]any{"body": h.answer})
		if h.rated != "" {
			visit(in.Add(26*time.Hour), link(h.agent, id, "rating"), url.Values{"score": {h.rated}, "remark": {h.remark}})
		}
		as(days(h.back-4, 3, 0), maya, "POST", on(id, "/submit"), map[string]any{"status": "closed"})
	}

	// ---- Solved this week. Spots on glasses: answered with an article, the customer confirms from their page, rated Good.
	mail(days(4, 14, 3), address["Theo Abbott"], "Theo Abbott", "Glasses come out spotty", "Since the new delivery of rinse aid our glasses come out with white spots.")
	spots := kase("Glasses come out spotty")
	as(days(4, 14, 40), kai, "POST", on(spots, "/reply"), map[string]any{"body": "Hi Theo, the new rinse aid needs a higher dose: set it to 3 ml a rack. This explains it:\n\nGlasses come out of the dish machine with spots: /help/articles/glasses-come-out-of-the-dish-machine-with-spots", "status": "pending", "values": map[string]any{"owner_id": kai}})
	visit(days(3, 9, 15), link(kai, spots, "request"), url.Values{"body": {"That did it, thank you. Clear as anything this morning."}})
	as(days(3, 9, 30), kai, "POST", on(spots, "/solve"), map[string]any{"body": "Glad that sorted it. Write any time."})
	visit(days(3, 11, 2), link(kai, spots, "rating"), url.Values{"score": {"good"}, "remark": {"Quick and clear."}})
	// A part missing from a delivery: answered late, solved, rated Bad with a reason.
	mail(days(5, 10, 20), address["Mei Tanaka"], "Mei Tanaka", "Gasket not in the box", "The replacement door kit came without its gasket. Order 40117.")
	gasket := kase("Gasket not in the box")
	as(days(4, 15, 0), luis, "POST", on(gasket, "/solve"), map[string]any{"body": "Hi Mei, sorry: the gasket was left out when the kit was packed. It ships today by ground and should arrive in four days.", "values": map[string]any{"owner_id": luis}})
	visit(days(3, 8, 30), link(luis, gasket, "rating"), url.Values{"score": {"bad"}, "remark": {"A day and a half for a reply, and four days more for a part we paid for."}})

	// ---- Open today, oldest first.
	// The yearly service, which can wait: asked for most of a week ago, answered twice, a day still to find.
	service := phoned(worked(1860), luis, "Carla Mendes", "Yearly service for the combi ovens", "Can someone come for the yearly service on our four combi ovens before the January inspection?", map[string]any{"priority": "Low", "type": "Question"})
	as(worked(1838), luis, "POST", on(service, "/reply"), map[string]any{"body": "Hi Carla, yes. Our dispatcher will call you to book a day; I've asked for the first week they have."})
	visit(worked(1700), link(luis, service, "request"), url.Values{"body": {"Thank you. Mornings are best for us, before 10."}})
	as(worked(1650), luis, "POST", on(service, "/reply"), map[string]any{"body": "Noted: a morning visit, before 10. I'll confirm the day as soon as dispatch has it."})
	// Shelf clips on back order: on hold until the maker ships.
	clips := phoned(worked(700), luis, "Owen Brandt", "Shelf clips for the reach-in", "We're four shelf clips short on the two-door reach-in since the deep clean.", map[string]any{"type": "Question"})
	as(worked(672), luis, "POST", on(clips, "/reply"), map[string]any{"body": "Hi Owen, the clips are on back order with the maker until next week. I'll ship them the day they land.", "status": "on_hold"})
	// A warranty question, waiting on a serial number.
	mail(worked(520), address["Jules Park"], "Jules Park", "Is the walk-in compressor still under warranty?", "Our walk-in's compressor is short-cycling. It was installed in spring last year: is it still covered?")
	warranty := kase("Is the walk-in compressor still under warranty?")
	as(worked(480), luis, "POST", on(warranty, "/reply"), map[string]any{"body": "Hi Jules, it is: compressors are covered for five years. Could you send the serial number from the plate on the condensing unit?", "status": "pending", "values": map[string]any{"owner_id": luis, "type": "Question"}})
	// A walk-in cooler alarm, with a photo: answered, the customer's reading, a note, a second answer, still open.
	mail(worked(430), address["Rosa Silva"], "Rosa Silva", "Walk-in cooler alarm keeps sounding", "Our walk-in has been beeping since last night and the display flashes HI. Photo attached. We have a full delivery coming at noon.",
		func(m *engine.Message) {
			m.Files = []engine.Attachment{engine.Carried("cooler display.png", display())}
		})
	cooler := kase("Walk-in cooler alarm keeps sounding")
	as(worked(402), luis, "POST", on(cooler, "/reply"), map[string]any{"body": "Hi Rosa, sorry about the alarm. What temperature does the thermometer inside read, and does the door close by itself?", "status": "pending", "values": map[string]any{"owner_id": luis, "priority": "High", "type": "Problem"}})
	mail(worked(327), address["Rosa Silva"], "Rosa Silva", "", "It reads 44°F. The door swings shut but there's a gap at the bottom corner.\n\nOn the morning Luis wrote:\n> What temperature does the thermometer inside read", answering)
	as(worked(317), luis, "POST", on(cooler, "/note"), map[string]any{"body": "Sounds like the door gasket. Kai, can Tier 2 confirm before we send someone?"})
	as(worked(292), kai, "POST", on(cooler, "/reply"), map[string]any{"body": "Thanks Rosa. That gap is the gasket. Move the delivery to your reach-ins for today; a technician can fit a new gasket tomorrow morning.", "status": "open"})
	// One ice machine, written about twice: the second is merged into the first, and Kai asks for a try.
	mail(worked(270), address["Hank Sorensen"], "Hank Sorensen", "Ice machine not dropping ice", "The ice machine in the cafeteria makes ice but never drops it into the bin.")
	mail(worked(180), address["Hank Sorensen"], "Hank Sorensen", "Ice machine still broken", "Following up: still no ice, and the lunch line opens soon.")
	ice := kase("Ice machine not dropping ice")
	as(worked(170), kai, "POST", on(kase("Ice machine still broken"), "/merge"), map[string]any{"into": ice})
	as(worked(165), kai, "POST", on(ice, "/reply"), map[string]any{"body": "Hi Hank, the harvest sensor is likely stuck. Switch the machine off for ten minutes and back on; if it still doesn't drop, we'll come today.", "status": "pending", "values": map[string]any{"owner_id": kai, "type": "Problem"}})
	// A combi door that won't pull tight: asked, answered, and the customer waits on us again.
	mail(worked(230), address["Ines Halvorsen"], "Ines Halvorsen", "Combi oven door will not seal", "The door on the combi in the lodge kitchen won't pull tight. Steam pours out of the top corner.")
	door := kase("Combi oven door will not seal")
	as(worked(212), luis, "POST", on(door, "/reply"), map[string]any{"body": "Hi Ines, sorry about that. Is the gasket seated in its channel all the way round, or has a corner come out?", "status": "pending", "values": map[string]any{"owner_id": luis, "type": "Problem"}})
	mail(worked(190), address["Ines Halvorsen"], "Ines Halvorsen", "", "It's seated all the way round. The latch hook looks bent: the door closes but doesn't pull in.", answering)
	// A dough sheeter, taken by phone by Kai for Tier 1: a belt is on its way.
	sheeter := phoned(worked(200), kai, "Theo Abbott", "Dough sheeter belt keeps slipping", "The belt on the dough sheeter slips as soon as the dough is on it. We are rolling croissants by hand.", map[string]any{"type": "Problem"})
	as(worked(185), kai, "POST", on(sheeter, "/reply"), map[string]any{"body": "Hi Theo, a new belt ships today and should be with you tomorrow. Fitting takes ten minutes; the steps are in the box."})
	// An urgent one, round the clock: a freezer warming, a technician sent, most of its four hours gone.
	mail(ago(185), address["Marcus Lee"], "Marcus Lee", "Walk-in freezer reads 20°F", "The banquet freezer is at 20°F and climbing. We have product for 300 in there.")
	freezer := kase("Walk-in freezer reads 20°F")
	as(ago(179), luis, "POST", on(freezer, "/reply"), map[string]any{"body": "Hi Marcus, move what you can to the reach-ins and keep the door shut. A technician is on the way and will call from the road.", "values": map[string]any{"owner_id": luis, "priority": "Urgent", "type": "Incident"}})
	mail(ago(140), address["Marcus Lee"], "Marcus Lee", "", "He's here. Says the defrost timer is stuck on.", answering)
	as(ago(128), luis, "POST", on(freezer, "/reply"), map[string]any{"body": "Good. He has a timer on the van. I'll stay on this until it is back to 0°F."})
	// By the form, which gives its cases to Tier 1 in turn: Luis has it, and its first answer is late.
	visit(worked(150), "/forms/contact-support", url.Values{"supplied_name": {"Wade Vance"}, "supplied_email": {address["Wade Vance"]}, "type": {"Question"}, "subject": {"Invoice shows the wrong tax rate"},
		"description": {"Invoice 2291 charges 8.9% sales tax; we're tax exempt and the certificate is on file."}})
	// Two nobody has taken yet.
	mail(worked(40), address["Abel Ortiz"], "Abel Ortiz", "Prep table arrived without its legs", "The stainless prep table from order 40188 came without its legs or the undershelf. The crate was sealed.")
	mail(worked(12), address["Pia Price"], "Pia Price", "Fryer won't light after cleaning", "We cleaned the fryers last night and now the left one won't light at all. Pilot clicks but no flame.")
	// Maya, who watches the queue, marks the fryer High without taking it: it is still New, and nobody's.
	as(worked(9), maya, "PATCH", fmt.Sprint("/api/records/case/", kase("Fryer won't light after cleaning")), map[string]any{"values": map[string]any{"priority": "High"}})
	// And an out-of-office answer, held back.
	mail(worked(330), "frontdesk@maplerye.example", "Maple & Rye", "Out of office: Re: Gasket not in the box", "Thanks for your mail. The front desk is closed until Monday.",
		func(m *engine.Message) { m.Headers = map[string]string{"Auto-Submitted": "auto-replied"} })
	// Skills, as a desk that routes by them keeps them: the languages it answers in and the
	// equipment it services, who holds each, how many open cases Kai takes at once, and a rule
	// that asks for Spanish when a customer writes in it. Made after the cases, which keep none.
	svc.Now = func() time.Time { return now }
	language := ask(maya, "POST", "/api/setup/skills/types", map[string]any{"name": "Language"})["id"]
	equipment := ask(maya, "POST", "/api/setup/skills/types", map[string]any{"name": "Equipment"})["id"]
	skill := map[string]any{}
	for _, k := range []struct {
		kind   any
		name   string
		people []int
	}{{language, "English", []int{luis, kai}}, {language, "Spanish", []int{luis}}, {equipment, "Refrigeration", []int{luis}}, {equipment, "Ovens & ranges", []int{kai}}, {equipment, "Ice machines", []int{luis, kai}}} {
		skill[k.name] = ask(maya, "POST", "/api/setup/skills", map[string]any{"skill_type_id": k.kind, "name": k.name, "people": k.people})["id"]
	}
	ask(maya, "PUT", fmt.Sprintf("/api/setup/people/%d/routing", kai), map[string]any{"skills": []any{skill["English"], skill["Ovens & ranges"], skill["Ice machines"]}, "most_open": 8})
	ask(maya, "POST", "/api/setup/routing/rules", map[string]any{"name": "Written in Spanish", "criteria": `CONTAINS(Subject, "Hola")`,
		"skills": []map[string]any{{"skill": skill["Spanish"]}}})

	// ---- The desk is one world, whatever the hour it was made at. Each of its customers is one
	// contact at their account, and their case is filed there too; no case someone has is New; a
	// case is answered one way, by mail or on its page.
	for what, query := range map[string]string{
		"cases whose customer is nobody's contact, or has no account, or is filed elsewhere": `SELECT count(*) FROM support_case s LEFT JOIN person p ON p.id = s.contact_id
			WHERE s.id >= (SELECT id FROM support_case WHERE subject = 'Milk cooler lid hinge') AND (p.id IS NULL OR p.account_id IS NULL OR s.account_id IS NOT p.account_id)`,
		"customers who are two contacts": `SELECT count(*) FROM (SELECT 1 FROM person WHERE id IN (SELECT contact_id FROM support_case WHERE id >= (SELECT id FROM support_case WHERE subject = 'Milk cooler lid hinge'))
			GROUP BY first_name, last_name HAVING count(*) > 1)`,
		"cases someone has that are New":                `SELECT count(*) FROM support_case s JOIN record r ON r.id = s.id JOIN stage st ON st.id = s.stage_id WHERE st.category = 'new' AND r.owner_id IS NOT NULL`,
		"cases answered both by mail and on their page": `SELECT count(*) FROM (SELECT 1 FROM item WHERE direction = 'out' AND kind = 'email' AND is_public = 1 GROUP BY conversation_id HAVING count(DISTINCT delivery IS NULL) > 1)`,
	} {
		var n int
		if err := app.DB.QueryRow(query).Scan(&n); err != nil || n != 0 {
			t.Fatalf("the desk has %d %s (%v)", n, what, err)
		}
	}
	// Luis's own queue has, at any hour: a case late on its promise, one waiting on its customer,
	// and one whose ring is under a quarter by the hours its promise counts while the clock on the
	// wall says there is far more: the difference a ring must draw.
	svc.Now = func() time.Time { return now }
	var late, held, counted bool
	for _, r := range ask(luis, "GET", "/api/cases?view=mine", nil)["records"].([]any) {
		c := r.(map[string]any)
		due, _ := time.Parse(time.RFC3339, fmt.Sprint(c["sla_due_at"]))
		left, whole := c["clock_left"], c["clock_minutes"]
		switch {
		case c["sla_due_at"] == nil:
			held = held || left != nil
		case due.Before(now):
			late = true
		case whole != nil && left.(float64)/whole.(float64) < 0.24 && due.Sub(now).Minutes()/whole.(float64) > 0.5:
			counted = true
		}
	}
	if !late || !held || !counted {
		t.Fatalf("Luis's queue lacks a case that is late (%v), one that waits on its customer (%v) or one short by counted time alone (%v)", late, held, counted)
	}
}
