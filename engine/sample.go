package engine

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/llocal-app/crm/base/bundle"
	"github.com/llocal-app/crm/base/i18n"
)

// The sample company, for someone who wants to see the CRM working before they move in: a
// small kitchen equipment dealer's customers, their people, its deals, cases, tasks, meetings
// and mail. It is a bundle in the CRM's own shape, written for the day it is loaded so its
// work reads as this week's, and it comes in as any move does: its check says what came in.
// Its Undo is its removal, and takes everything it brought, whatever was done to it since.
// While it is in, no move begins: what a company moves in is never mixed with it.

const (
	sampleSource = "sample:alderwood"
	// SampleTag is on every record the sample brings: the mark that says so on its page.
	SampleTag = "Sample"
)

var sampling sync.Mutex

// SampleIn is the sample's run while sample data is in, and 0 when it is not.
func (e *Engine) SampleIn(ctx context.Context) (int64, error) {
	var id int64
	err := e.db.QueryRowContext(ctx, `SELECT id FROM import_run WHERE kind = 'sample' AND state <> 'undone' ORDER BY id DESC LIMIT 1`).Scan(&id)
	return id, ignore(err, sql.ErrNoRows)
}

// noSample refuses a move while sample data is in.
func (e *Engine) noSample(ctx context.Context) error {
	in, err := e.SampleIn(ctx)
	if err == nil && in != 0 {
		err = refusing(409, i18n.T("sample.first", "Sample data is in: remove it first, so what you move in is never mixed with it."))
	}
	return err
}

// LoadSample puts the sample company into a CRM with nothing in it yet, for an Admin, and
// works it through in the request: it is small, and the person is waiting to see it.
func (e *Engine) LoadSample(ctx context.Context, v *Viewer) (*ImportRun, error) {
	if err := admin(v); err != nil {
		return nil, err
	}
	sampling.Lock()
	defer sampling.Unlock()
	if err := e.noSample(ctx); err != nil {
		return nil, err
	}
	var held bool
	if err := e.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM record r JOIN _object o ON o.id = r.object_id
		WHERE o.name IN ('account', 'contact', 'lead', 'opportunity', 'case') AND r.deleted_at IS NULL)`).Scan(&held); err != nil {
		return nil, err
	}
	if held {
		return nil, refusing(409, i18n.T("sample.only_empty", "Sample data goes only into a CRM with nothing in it yet, and this one has records."))
	}
	var raw bytes.Buffer
	if err := writeSample(&raw, e.Catalog(), v, e.Now()); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(e.Data.Name(), "import"), 0o755); err != nil {
		return nil, err
	}
	var id int64
	if err := e.db.QueryRowContext(ctx, `INSERT INTO import_run (kind, source, file_name, total_bytes, received_bytes, started_at, started_by) VALUES ('sample', '', 'sample.zip', ?1, ?1, ?, ?) RETURNING id`,
		raw.Len(), e.now(), nullID(v.ID)).Scan(&id); err != nil {
		return nil, err
	}
	err := e.fillSample(ctx, v, id, raw.Bytes())
	if err != nil {
		// What came in before it stopped is removed as the rest would be: the run stays, failed, with its Remove.
		e.db.ExecContext(ctx, `DELETE FROM job WHERE kind LIKE 'import_%' AND about = ?`, fmt.Sprint(id))
		return nil, cmpErr(err, e.failImport(ctx, id, err))
	}
	e.Changed(Event{Object: "catalog"})
	return e.run(ctx, id)
}

func (e *Engine) fillSample(ctx context.Context, v *Viewer, id int64, raw []byte) error {
	if err := os.WriteFile(e.importAbs(id, "upload"), raw, 0o644); err != nil {
		return err
	}
	if err := e.Queue(ctx, e.db, "import_stage", fmt.Sprint(id), e.Now()); err != nil {
		return err
	}
	if err := e.through(ctx, "import_stage", id); err != nil {
		return err
	}
	plan, err := e.ImportMapping(ctx, v, id)
	if err != nil {
		return err
	}
	for i := range plan.Mapping.Users {
		plan.Mapping.Users[i].To = v.ID
	}
	if _, err := e.SaveImportMapping(ctx, v, id, plan.Mapping); err != nil {
		return err
	}
	if _, err := e.LoadImport(ctx, v, id, false, false); err != nil {
		return err
	}
	return e.through(ctx, "import_load", id)
}

// RemoveSample takes the sample data out, for an Admin: every record it brought, with their
// activity, changed since or not. What people made themselves stays.
func (e *Engine) RemoveSample(ctx context.Context, v *Viewer) (*ImportRun, error) {
	if err := admin(v); err != nil {
		return nil, err
	}
	sampling.Lock()
	defer sampling.Unlock()
	id, err := e.SampleIn(ctx)
	if err != nil {
		return nil, err
	}
	if id == 0 {
		return nil, refusing(404, i18n.T("sample.none", "There is no sample data in."))
	}
	if _, err := e.UndoImport(ctx, v, id); err != nil {
		return nil, err
	}
	if err := e.through(ctx, "import_undo", id); err != nil {
		return nil, err
	}
	e.Changed(Event{Object: "catalog"})
	return e.run(ctx, id)
}

// through works a run's job to its end within the request that asked for it, a slice at a
// time, waiting a moment whenever another worker holds it.
func (e *Engine) through(ctx context.Context, kind string, run int64) error {
	for {
		var job int64
		var said string
		err := e.db.QueryRowContext(ctx, `SELECT id, error FROM job WHERE kind = ? AND about = ?`, kind, fmt.Sprint(run)).Scan(&job, &said)
		switch {
		case err == sql.ErrNoRows:
			return nil
		case err != nil:
			return err
		case said != "":
			return errors.New(said)
		}
		worked, err := e.work(ctx, job)
		if err != nil {
			return err
		}
		if !worked {
			e.sleep(20 * time.Millisecond)
		}
	}
}

// writeSample writes the sample company as a bundle, dated around now in the company's time.
// Every record is the person's who loads it, and carries the Sample tag.
func writeSample(out *bytes.Buffer, c *Catalog, v *Viewer, now time.Time) error {
	now = now.In(c.zone)
	day := func(n int) string { return now.AddDate(0, 0, n).Format(time.DateOnly) }
	at := func(n, hour, minute int) time.Time {
		d := now.AddDate(0, 0, n)
		return time.Date(d.Year(), d.Month(), d.Day(), hour, minute, 0, 0, c.zone)
	}
	utc := func(t time.Time) string { return t.UTC().Format(stamp) }
	ago := func(days int, hours float64) string {
		return utc(now.AddDate(0, 0, -days).Add(-time.Duration(hours * float64(time.Hour))))
	}
	// The quarter so far, by the company's year: what was won is spread over it, so this
	// quarter's figures are never empty, whatever day it is.
	back := (int(now.Month()) - max(c.Company.FiscalMonth, 1) + 12) % 3
	into := int(now.Sub(time.Date(now.Year(), now.Month()-time.Month(back), 1, 0, 0, 0, 0, c.zone)).Hours() / 24)

	// Stages are the company's, by what they mean: an open deal's step of five lands on the
	// open stage as far along, however many there are.
	pipeline := map[string]*Pipeline{}
	for _, p := range c.Pipelines {
		if pipeline[p.Object] == nil || p.Default {
			pipeline[p.Object] = p
		}
	}
	stage := func(object, category string, step int) (*Stage, error) {
		var of []*Stage
		for _, st := range pipeline[object].Stages {
			if st.Active && st.Category == category {
				of = append(of, st)
			}
		}
		if len(of) == 0 {
			return nil, fmt.Errorf("the %s pipeline has no %s stage", object, category)
		}
		return of[min(step*len(of)/5, len(of)-1)], nil
	}
	deal := func(category string, step int) (map[string]any, error) {
		st, err := stage("opportunity", category, step)
		if err != nil {
			return nil, err
		}
		values := map[string]any{"stage_id": st.Name, "forecast_category": st.Forecast}
		if st.Probability != nil {
			values["probability"] = *st.Probability
		}
		return values, nil
	}

	lines := map[string][]bundle.Line{}
	add := func(object, id, created string, fields map[string]any, refs map[string]string) {
		if object != "activity" {
			fields["_tags"] = SampleTag
		}
		l := bundle.Line{ID: id, Fields: fields, Refs: refs, Owner: "you", CreatedBy: "you", CreatedAt: created, UpdatedAt: created}
		if object == "activity" && fields["direction"] == "in" {
			l.Owner, l.CreatedBy = "", ""
		}
		lines[object] = append(lines[object], l)
	}
	slug := func(s string) string {
		return strings.Map(func(r rune) rune {
			switch {
			case r >= 'a' && r <= 'z':
				return r
			case r >= 'A' && r <= 'Z':
				return r + 'a' - 'A'
			}
			return -1
		}, s)
	}

	type account struct{ id, name, industry, kind, city, region string }
	accounts := []account{
		{"a1", "Brightwater Hotel Group", "Hospitality", "Customer", "Denver", "CO"},
		{"a2", "Elm Street Bistro", "Hospitality", "Customer", "Boulder", "CO"},
		{"a3", "St. Anne’s Hospital", "Healthcare", "Customer", "Denver", "CO"},
		{"a4", "Copper Kettle Brewing", "Manufacturing", "Customer", "Golden", "CO"},
		{"a5", "Riverside School District", "Education", "Prospect", "Greeley", "CO"},
		{"a6", "Blue Door Bakery", "Retail", "Customer", "Denver", "CO"},
		{"a7", "Harvest Table Catering", "Hospitality", "Prospect", "Longmont", "CO"},
		{"a8", "Tidewater Seafood", "Retail", "Customer", "Denver", "CO"},
		{"a9", "Maple & Rye", "Hospitality", "Customer", "Denver", "CO"},
		{"a10", "Wren Café", "Hospitality", "Prospect", "Boulder", "CO"},
	}
	domain := map[string]string{}
	for i, a := range accounts {
		domain[a.id] = slug(a.name) + ".example"
		add("account", a.id, ago(60+i*23, 2), map[string]any{"name": a.name, "industry": a.industry, "type": a.kind, "billing_city": a.city, "billing_state": a.region,
			"phone": fmt.Sprintf("+1 303 555 01%02d", 10+i), "website": "www." + domain[a.id]}, nil)
	}
	type person struct{ id, first, last, title, account string }
	people := []person{
		{"c1", "Dana", "Reyes", "Executive Chef", "a1"}, {"c2", "Marcus", "Lee", "Facilities Manager", "a1"}, {"c3", "Priya", "Nair", "Purchasing Manager", "a1"},
		{"c4", "Owen", "Brandt", "Owner", "a2"}, {"c5", "Marco", "Bianchi", "Kitchen Manager", "a2"}, {"c6", "Carla", "Mendes", "Food Services Director", "a3"},
		{"c7", "Jules", "Park", "Taproom Manager", "a4"}, {"c8", "Hank", "Sorensen", "Facilities Lead", "a5"}, {"c9", "Ines", "Okoro", "Head Baker", "a6"},
		{"c10", "Abel", "Ortiz", "Operations Manager", "a7"}, {"c11", "Ray", "Whitfield", "Buyer", "a8"}, {"c12", "Mei", "Tanaka", "Co-owner", "a9"},
		{"c13", "Sofia", "Lind", "Owner", "a10"},
	}
	for i, p := range people {
		add("contact", p.id, ago(40+i*5, 3), map[string]any{"first_name": p.first, "last_name": p.last, "title": p.title,
			"email": fmt.Sprintf("%s.%s@%s", slug(p.first), slug(p.last), domain[p.account]), "phone": fmt.Sprintf("+1 303 555 02%02d", 10+i)}, map[string]string{"account_id": p.account})
	}
	for _, l := range []struct {
		id, first, last, company, status, source, rating string
		days                                             int
	}{
		{"l1", "Renee", "Castillo", "Castillo Catering", "Working", "Web", "Warm", 3}, {"l2", "Theo", "Marsh", "Marsh & Sons Deli", "New", "Phone Inquiry", "Hot", 1},
		{"l3", "Ingrid", "Holm", "Northside Commissary", "Nurturing", "Partner Referral", "Cold", 26}, {"l4", "Felix", "Grant", "Grant Street Diner", "New", "Web", "Warm", 9},
		{"l5", "Amara", "Diallo", "Sunrise Daycare Kitchens", "Working", "Web", "Warm", 17}, {"l6", "Luca", "Romano", "Romano’s Trattoria", "Unqualified", "Purchased List", "Cold", 44},
	} {
		values := map[string]any{"first_name": l.first, "last_name": l.last, "company": l.company, "status": l.status, "source": l.source, "rating": l.rating,
			"email": fmt.Sprintf("%s@%s.example", slug(l.first), slug(l.company)), "phone": fmt.Sprintf("+1 720 555 01%02d", 30+l.days%60)}
		if l.status == "Unqualified" {
			values["unqualified_reason"] = "No budget"
		}
		add("lead", l.id, ago(l.days, 5), values, nil)
	}

	opportunity := func(id, name, account, kind string, amount int, close string, created string, values map[string]any) {
		values["name"], values["amount"], values["close_date"], values["type"] = name, json.Number(fmt.Sprint(amount)), close, kind
		add("opportunity", id, created, values, map[string]string{"account_id": account})
	}
	for _, d := range []struct {
		id, name, account   string
		step, amount, close int
		next                string
		made                int
	}{
		{"o1", "Walk-in cooler replacement", "a1", 3, 48500, 12, "Call Dana Reyes", 24}, {"o2", "Combi oven and install", "a2", 3, 31900, 8, "Send the revised quote", 30},
		{"o3", "Tray line conveyor", "a3", 4, 44000, 6, "Site walk-through", 41}, {"o4", "Taproom kitchen hood", "a4", 1, 18900, 19, "Measure the site", 15},
		{"o5", "Dish room, three schools", "a5", 2, 62000, 43, "Board presentation", 20}, {"o6", "Deck oven upgrade", "a6", 3, 12600, 5, "Follow up on the proposal", 35},
		{"o7", "Mobile kitchen trailer", "a7", 0, 36200, 38, "Intro call", 6}, {"o8", "Blast chiller", "a8", 4, 11500, 4, "Countersign the order", 28},
		{"o9", "Second location package", "a9", 1, 31200, 36, "Budget call", 12}, {"o10", "Espresso bar build-out", "a10", 0, 14800, 50, "Send the catalog", 2},
		{"o11", "Service plan, next year", "a1", 2, 16800, 27, "Send the plan options", 9},
		// Two that want looking at: one quiet since its options went out, one with nothing next.
		{"o12", "Iced seafood display case", "a8", 1, 18600, 30, "Check in with Ray", 34}, {"o13", "Cafeteria salad bar", "a3", 0, 13900, 45, "", 4},
	} {
		values, err := deal("open", d.step)
		if err != nil {
			return err
		}
		if d.next != "" {
			values["next_step"] = d.next
		}
		kind := map[bool]string{true: "Existing Business", false: "New Business"}[d.account != "a5" && d.account != "a7" && d.account != "a10"]
		opportunity(d.id, d.name, d.account, kind, d.amount, day(d.close), ago(d.made, 4), values)
	}
	won := []struct {
		id, name, account string
		amount            int
	}{
		{"w1", "Ice machine and filters", "a1", 9200}, {"w2", "Prep line reach-ins", "a8", 27400}, {"w3", "Bar refrigeration", "a4", 19800},
		{"w4", "Bakery proofer", "a6", 22100}, {"w5", "Steam table line", "a5", 18400}, {"w6", "Range and hood", "a9", 23700},
	}
	for i, w := range won {
		values, err := deal("won", 0)
		if err != nil {
			return err
		}
		closed := into * (len(won) - i) / (len(won) + 1)
		values["closed_reason"] = "Product Fit"
		opportunity(w.id, w.name, w.account, "Existing Business", w.amount, day(-closed), ago(closed+30, 6), values)
	}
	for _, x := range []struct {
		id, name, account, reason string
		amount, closed            int
		won                       bool
	}{
		{"w7", "Dish machine", "a2", "Product Fit", 15600, into + 12, true}, {"w8", "Patient tray carts", "a3", "Timing", 28800, into + 38, true},
		{"x1", "Pizza oven pair", "a10", "Price", 16500, 40, false}, {"x2", "Pantry shelving", "a7", "Timing", 8400, 22, false},
		{"x3", "Second walk-in", "a9", "Competitor", 21000, 61, false},
	} {
		values, err := deal(map[bool]string{true: "won", false: "lost"}[x.won], 0)
		if err != nil {
			return err
		}
		values["closed_reason"] = x.reason
		opportunity(x.id, x.name, x.account, "Existing Business", x.amount, day(-x.closed), ago(x.closed+25, 6), values)
	}

	type ticket struct {
		id, subject, account, contact, priority, category, origin, kind string
		hours                                                           float64
		rating                                                          string
		said, answer                                                    string
	}
	tickets := []ticket{
		{"k1", "Dishwasher not draining", "a2", "c5", "Urgent", "open", "Phone", "Problem", 2, "",
			"The dish machine stopped draining halfway through lunch. Water is sitting in the tank and we have dinner service at five.", ""},
		{"k2", "Combi oven shows E-34 after cleaning", "a1", "c1", "High", "open", "Email", "Problem", 5, "",
			"After the cleaning cycle last night the combi shows E-34 and won’t heat. We have a banquet on Friday.", ""},
		{"k3", "Door gasket missing from delivery", "a6", "c9", "Normal", "pending", "Email", "Problem", 26, "",
			"The new proofer arrived without the door gasket. Can you send one?", "Sorry about that. Which door is it for, the upper or the lower? A photo of the frame would help."},
		{"k4", "Extended warranty question", "a9", "c12", "Low", "on_hold", "Web", "Question", 75, "",
			"Does the extended warranty on our range cover the burners?", "It covers the burners and valves, not the grates. Checking whether yours can still be extended."},
		{"k5", "Ice machine filter order", "a1", "c3", "Normal", "solved", "Email", "Question", 9 * 24, "good",
			"We need four replacement filters for the ice machines.", "Four filters ship today and should be with you on Thursday."},
		{"k6", "Walk-in door seal", "a1", "c2", "Normal", "closed", "Phone", "Problem", 30 * 24, "good",
			"The walk-in door doesn’t seal at the bottom any more.", "The technician fitted a new sweep and adjusted the hinges. It seals all round now."},
		{"k7", "Fryer pilot light keeps going out", "a4", "c7", "High", "solved", "Phone", "Problem", 16 * 24, "good",
			"The pilot on fryer two keeps going out during service.", "The thermocouple was worn. It’s replaced, and the pilot has held all week."},
		{"k8", "Invoice shows the wrong install date", "a3", "c6", "Low", "closed", "Email", "Question", 44 * 24, "bad",
			"The invoice says the conveyor was installed in March. It was April.", "Corrected and sent again. Sorry for the mix-up."},
		{"k9", "Reach-in cooler running warm", "a8", "c11", "Urgent", "solved", "Phone", "Incident", 52 * 24, "good",
			"The reach-in on the prep line is at 46°F and climbing.", "A fan motor had failed. Replaced on site the same afternoon; it holds 36°F."},
		{"k10", "Training for the new combi oven", "a2", "c4", "Normal", "new", "Web", "Task", 0.7, "",
			"Could someone show the evening crew how to run the new combi?", ""},
	}
	item := func(id, kind, direction, subject, body string, when time.Time, on ...string) {
		fields := map[string]any{"kind": kind, "occurred_at": utc(when), "subject": subject, "body": body}
		if direction != "" {
			fields["direction"] = direction
		}
		refs := map[string]string{}
		for i, r := range on {
			refs[onName(i+1)] = r
		}
		add("activity", id, utc(when), fields, refs)
	}
	for i, k := range tickets {
		st, err := stage("case", k.category, 0)
		if err != nil {
			return err
		}
		opened := now.Add(-time.Duration(k.hours * float64(time.Hour)))
		values := map[string]any{"subject": k.subject, "priority": k.priority, "stage_id": st.Name, "origin": k.origin, "type": k.kind, "description": k.said}
		// Answered within a couple of hours, solved within a couple of days.
		answered, solved := opened.Add(time.Duration(24+i%4*36)*time.Minute), utc(opened.Add(time.Duration(6+i%3*14)*time.Hour))
		if k.rating != "" {
			values["_rating"] = map[string]any{"score": k.rating, "at": solved}
		}
		add("case", k.id, utc(opened), values, map[string]string{"account_id": k.account, "contact_id": k.contact})
		if k.category == "solved" || k.category == "closed" {
			lines["case"][len(lines["case"])-1].UpdatedAt = solved
		}
		item(k.id+"m1", "email", "in", k.subject, k.said, opened, "case:"+k.id, "contact:"+k.contact)
		if k.answer != "" {
			item(k.id+"m2", "email", "out", "Re: "+k.subject, k.answer, answered, "case:"+k.id, "contact:"+k.contact)
		}
	}

	for _, t := range []struct {
		id, subject, kind string
		due               int
		what, who         string
		done              bool
	}{
		{"t1", "Call Dana Reyes about the delivery date", "Call", -1, "o1", "c1", false}, {"t2", "Send the revised quote", "Email", 0, "o2", "c4", false},
		{"t3", "Confirm the walk-through time", "Call", 0, "o3", "c6", false}, {"t4", "Follow up on the proposal", "Call", 0, "o6", "c9", false},
		{"t5", "Confirm the delivery window", "Call", 0, "o8", "c11", true}, {"t6", "Send the catalog", "Email", 1, "o10", "c13", false},
		{"t7", "Book the site measure", "Call", 3, "o4", "c7", false},
	} {
		status := map[bool]string{true: "Completed", false: "Not Started"}[t.done]
		add("task", t.id, ago(2, 1), map[string]any{"subject": t.subject, "type": t.kind, "due_date": day(t.due), "status": status, "priority": "Normal"},
			map[string]string{"what_id": "opportunity:" + t.what, "who_id": "contact:" + t.who})
	}
	for _, ev := range []struct {
		id, subject             string
		on, hour, minutes, long int
		what, who, place        string
	}{
		{"e1", "Site walk-through", 0, 14, 0, 45, "o3", "c6", "St. Anne’s Hospital"},
		{"e2", "Install planning call", 2, 10, 0, 30, "o1", "c1", ""},
		{"e3", "Kitchen layout review", -6, 11, 0, 60, "o2", "c4", "Elm Street Bistro"},
	} {
		start := at(ev.on, ev.hour, ev.minutes)
		values := map[string]any{"subject": ev.subject, "type": "Meeting", "show_as": "busy", "start_at": utc(start), "end_at": utc(start.Add(time.Duration(ev.long) * time.Minute))}
		if ev.place != "" {
			values["location"] = ev.place
		}
		add("event", ev.id, ago(8, 2), values, map[string]string{"what_id": "opportunity:" + ev.what, "who_id": "contact:" + ev.who})
	}

	// The mail and calls of the last weeks, on the deals and leads they were about.
	for _, m := range []struct {
		id, kind, direction, subject, body string
		days                               int
		hour                               int
		on                                 []string
	}{
		{"m1", "email", "out", "Walk-in cooler quote", "Dana, here is the quote for the 10 × 14 walk-in with a remote condenser, installed during your January closure.", 6, 9, []string{"opportunity:o1", "contact:c1"}},
		{"m2", "email", "in", "Re: Walk-in cooler quote", "Thanks. Can the install start on a Monday? We close the kitchen that day.", 5, 15, []string{"opportunity:o1", "contact:c1"}},
		{"m3", "call", "out", "Talked through the install window", "Monday works for them. Waiting on the delivery date from the factory.", 1, 11, []string{"opportunity:o1", "contact:c1"}},
		{"m4", "email", "out", "Revised layout for the combi oven", "Owen, the revised layout moves the combi to the back wall, with the hood extended by two feet.", 3, 10, []string{"opportunity:o2", "contact:c4"}},
		{"m5", "email", "in", "Re: Revised layout for the combi oven", "Looks good. Send the updated quote and we’ll sign this week.", 2, 16, []string{"opportunity:o2", "contact:c4"}},
		{"m6", "email", "out", "Conveyor specs and lead time", "Carla, the tray line conveyor ships six weeks from order. Specs attached in the quote.", 8, 9, []string{"opportunity:o3", "contact:c6"}},
		{"m7", "call", "out", "Agreed the walk-through", "Carla wants facilities on the walk-through. Booked for today at two.", 2, 14, []string{"opportunity:o3", "contact:c6"}},
		{"m8", "call", "out", "Measured the hood run", "The hood run is 14 feet. Fire suppression needs a separate quote.", 4, 13, []string{"opportunity:o4", "contact:c7"}},
		{"m9", "note", "", "Board meets monthly", "The school board approves purchases over $50,000 at its monthly meeting. Hank presents ours next.", 7, 12, []string{"opportunity:o5", "contact:c8"}},
		{"m10", "email", "out", "Deck oven proposal", "Ines, the proposal for the two-deck oven is attached, with delivery in three weeks.", 12, 10, []string{"opportunity:o6", "contact:c9"}},
		{"m11", "email", "in", "Signed order", "Here’s the signed order for the blast chiller. When can you deliver?", 1, 9, []string{"opportunity:o8", "contact:c11"}},
		{"m12", "call", "out", "Budget call", "Mei has budget for the second location in the spring. Wants a package price.", 3, 15, []string{"opportunity:o9", "contact:c12"}},
		{"m13", "email", "in", "Espresso bar", "We’re adding an espresso bar this spring. Do you do the full build-out?", 0, 8, []string{"opportunity:o10", "contact:c13"}},
		{"m14", "call", "out", "First call", "Catering kitchen in a church hall. Needs a quote for two ranges and a dish machine.", 2, 11, []string{"lead:l1"}},
		{"m15", "email", "in", "Deli equipment", "Our slicer and deli case are both twenty years old. Can someone come and look?", 1, 17, []string{"lead:l2"}},
		{"m16", "note", "", "Prefers mail to calls", "Priya places the orders and prefers mail. Copy her on every quote.", 20, 12, []string{"account:a1", "contact:c3"}},
		{"m17", "email", "out", "Display case options", "Ray, here are the two iced display cases we talked about, each with a floor drain and a remote condenser.", 19, 10, []string{"opportunity:o12", "contact:c11"}},
		{"m18", "email", "in", "Salad bar", "We’re thinking about a salad bar for the staff cafeteria. Could you send a few options?", 4, 14, []string{"opportunity:o13", "contact:c6"}},
	} {
		item(m.id, m.kind, m.direction, m.subject, m.body, at(-m.days, m.hour, 0), m.on...)
	}

	m := bundle.Manifest{Source: sampleSource, Name: "Sample data", At: utc(now), Currency: c.Company.Currency, Users: []bundle.User{{ID: "you", Name: v.Name, Email: v.Email}}}
	for _, object := range []string{"opportunity", "case"} {
		p := pipeline[object]
		pl := bundle.Pipeline{Object: object, Field: "stage_id", Name: p.Name}
		for _, st := range p.Stages {
			pl.Stages = append(pl.Stages, bundle.Stage{Name: st.Name, Category: st.Category, Probability: st.Probability})
		}
		m.Pipelines = append(m.Pipelines, pl)
	}
	w := bundle.NewWriter(out, now)
	for _, name := range []string{"account", "contact", "lead", "opportunity", "case", "task", "event", "activity"} {
		var so bundle.Object
		if name == "activity" {
			so = activityObject()
		} else {
			so, _ = exported(c, c.objects[name])
		}
		so.Count = int64(len(lines[name]))
		m.Objects = append(m.Objects, so)
		if err := w.Object(name); err != nil {
			return err
		}
		for _, l := range lines[name] {
			if err := w.Line(l); err != nil {
				return err
			}
		}
	}
	return w.Close(m)
}
