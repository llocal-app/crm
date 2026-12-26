package engine

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/llocal-app/crm/base/define"
	"github.com/llocal-app/crm/base/i18n"
)

var cardHarbor = define.App{
	Roles:  []define.Role{{Name: "captain", May: "create read edit delete"}, {Name: "hand", May: "create read edit"}},
	Stages: map[string]define.Kind{"afloat": define.Open, "ashore": define.Done, "sunk": define.Lost},
	Objects: []define.Object{
		{Name: "boat", Label: "Boat", Access: "private", Fields: []define.Field{define.Text("name", "Name"), define.Money("price", "Price").Tracked(), define.Date("sails", "Sails").Tracked(), define.Text("berth", "Berth"), define.Stage("stage_id", "Season").Tracked()},
			Pipelines: []define.Pipeline{{Name: "Season", Steps: []define.Step{{Name: "Afloat", Category: "afloat"}, {Name: "Laid up", Category: "ashore"}, {Name: "Wrecked", Category: "sunk"}}}},
			Views:     []define.View{{Name: "Season", Board: "stage_id"}}},
		{Name: "trip", Label: "Trip", Access: "private", Fields: []define.Field{define.Text("name", "Name"), define.Text("code", "Code"), define.Text("state", "State"), define.Lookup("boat_id", "Boat", "boat")}},
	},
}

type cardApp struct {
	*Engine
	t        *testing.T
	ada, cal *Viewer
}

func newCards(t *testing.T) *cardApp {
	t.Parallel()
	e := newApp(t)(cardHarbor, func(e *Engine) {
		e.Introduces("trip", Introduction{Reads: []string{"code", "name", "state"}, Facts: []string{"boat_id"}, Says: func(row map[string]any, _ string) LinkedRecord {
			return LinkedRecord{Key: Str(row["code"]), Title: Str(row["name"]), Status: Str(row["state"]), Address: "/trips/" + Str(row["code"]), Stand: Stand{Tone: "same"}}
		}})
		find := func(ctx context.Context, q Queryer, keys []string) (map[string]int64, error) {
			rows, err := Table(ctx, q, `SELECT id FROM trip WHERE code = ?`, keys[0])
			if err != nil || len(rows) == 0 {
				return nil, err
			}
			return map[string]int64{keys[0]: Num(rows[0]["id"])}, nil
		}
		e.Keyed(Keys{Pattern: `T-[0-9]+`, Find: find})
		e.Pages(func(ctx context.Context, at *url.URL) (string, int64, error) {
			code, is := strings.CutPrefix(at.Path, "/trips/")
			if !is {
				return "", 0, nil
			}
			found, err := find(ctx, e.Reader(ctx), []string{code})
			return "trip", found[code], err
		})
	})
	e.URL = "https://harbor.example"
	return &cardApp{Engine: e, t: t, ada: &Viewer{ID: 1, Name: "Ada", Admin: true}, cal: &Viewer{ID: 3, Name: "Cal", Roles: []string{"hand"}}}
}

func (a *cardApp) ok(err error) {
	if a.t.Helper(); err != nil {
		a.t.Fatal(err)
	}
}

func (a *cardApp) make(object string, values map[string]any) int64 {
	a.t.Helper()
	id, err := a.Create(a.t.Context(), a.ada, object, values)
	a.ok(err)
	return id
}

func (a *cardApp) said(v *Viewer, address string) string {
	a.t.Helper()
	cards, err := a.CardsAt(a.t.Context(), v, []string{address}, "en")
	a.ok(err)
	if cards[0] == nil {
		return "Hidden"
	}
	c := cards[0]
	return strings.Join(strings.Fields(fmt.Sprint(strings.TrimPrefix(c.Address, a.URL), " ", c.Kind, " ", c.Key, " ", c.Title, " ", c.Status, " ", c.Tone, " ", cmp.Or(c.Whose, &CardPerson{Name: "nobody"}).Name, " ", c.Facts)), " ")
}

// Cal may read what is Cal's own, and never a price.
func TestACardIsAsItsReaderSeesIt(t *testing.T) {
	a := newCards(t)
	ctx := t.Context()
	a.ok(a.SetFieldAccess(ctx, a.ada, "boat", "price", map[string]string{"hand": "hidden"}))
	_, err := a.MakeObject(ctx, a.ada, ObjectSpec{Label: "Crew", Plural: "Crews", DefaultAccess: "private"})
	a.ok(err)
	tern := a.make("boat", map[string]any{"name": "Tern", "price": 1200000, "sails": a.Now().Format("2006-01-02"), "berth": "A4", "owner_id": 3})
	gull := a.make("boat", map[string]any{"name": "Gull", "price": 90000, "owner_id": 1})
	trip := a.make("trip", map[string]any{"name": "Round the bay", "code": "T-1", "state": "Planned", "boat_id": gull, "owner_id": 3})
	crew := a.make("crew__c", map[string]any{"name": "Nights", "owner_id": 1})
	note := func(on int64, words string) int64 {
		id, err := a.WriteNote(ctx, a.ada, Note{Records: []int64{on}, Body: Prose(words)})
		a.ok(err)
		return id
	}
	ours, theirs := note(tern, "Hull **sound**"), note(gull, "For sale")
	var season int64
	a.ok(a.db.QueryRow(`SELECT id FROM _list_view WHERE name = 'Season'`).Scan(&season))
	saved, err := a.db.Exec(`INSERT INTO report (name, user_id, object_id) SELECT 'Boats by season', 1, id FROM _object WHERE name = 'boat'`)
	a.ok(err)
	report, _ := saved.LastInsertId()
	today := i18n.Day("en", a.Now().Format("2006-01-02"))
	for _, x := range []struct{ address, ada, cal string }{
		{fmt.Sprint("/o/boat/", tern), fmt.Sprint("/o/boat/", tern, " Boat Tern Afloat progress Cal [[Price $12,000] [Sails ", today, "]]"), fmt.Sprint("/o/boat/", tern, " Boat Tern Afloat progress Cal [[Sails ", today, "] [Berth A4]]")},
		{fmt.Sprint("https://harbor.example/o/boat/", gull), fmt.Sprint("/o/boat/", gull, " Boat Gull Afloat progress Ada [[Price $900]]"), "Hidden"},
		{"/trips/T-1", "/trips/T-1 Trip T-1 Round the bay Planned dropped Cal [[Boat Gull]]", "/trips/T-1 Trip T-1 Round the bay Planned dropped Cal []"},
		{fmt.Sprint("/o/trip/", trip), "/trips/T-1 Trip T-1 Round the bay Planned dropped Cal [[Boat Gull]]", "/trips/T-1 Trip T-1 Round the bay Planned dropped Cal []"},
		{" t-1 ", "/trips/T-1 Trip T-1 Round the bay Planned dropped Cal [[Boat Gull]]", "/trips/T-1 Trip T-1 Round the bay Planned dropped Cal []"},
		{fmt.Sprint("/o/crew__c/", crew), fmt.Sprint("/o/crew__c/", crew, " Crew Nights Ada []"), "Hidden"},
		{fmt.Sprint("/o/boat/", tern, "?comment=", ours), fmt.Sprint("/o/boat/", tern, "?comment=", ours, " Note Hull sound Ada [[Boat Tern]]"), fmt.Sprint("/o/boat/", tern, "?comment=", ours, " Note Hull sound Ada [[Boat Tern]]")},
		{fmt.Sprint("/o/boat/", gull, "?comment=", theirs), fmt.Sprint("/o/boat/", gull, "?comment=", theirs, " Note For sale Ada [[Boat Gull]]"), "Hidden"},
		{fmt.Sprint("/o/boat/", tern, "?comment=", theirs), "Hidden", "Hidden"},
		{fmt.Sprint("/o/boat?view=", season), fmt.Sprint("/o/boat?view=", season, " View of boats Season nobody []"), fmt.Sprint("/o/boat?view=", season, " View of boats Season nobody []")},
		{fmt.Sprint("/reports/", report), fmt.Sprint("/reports/", report, " Report Boats by season Ada []"), "Hidden"},
		{fmt.Sprint("/o/trip/", tern), "Hidden", "Hidden"},
		{fmt.Sprint("https://elsewhere.example/o/boat/", tern), "Hidden", "Hidden"},
		{"/setup/fields", "Hidden", "Hidden"},
		{"T-99", "Hidden", "Hidden"},
		{"UTF-8", "Hidden", "Hidden"},
	} {
		for v, want := range map[*Viewer]string{a.ada: x.ada, a.cal: x.cal} {
			if got := a.said(v, x.address); got != want {
				t.Errorf("%s sees of %s: %s; want %s", v.Name, x.address, got, want)
			}
		}
	}
	a.ok(a.Delete(ctx, a.ada, "boat", tern))
	if got := a.said(a.ada, fmt.Sprint("/o/boat/", tern)); got != "Hidden" {
		t.Errorf("a boat in the bin: %s", got)
	}
	if _, err := a.CardsAt(ctx, a.ada, make([]string, 21), "en"); !TurnedDown(err) {
		t.Errorf("21 cards at once: %v", err)
	}
}

func TestAnAppThatShowsARecordHearsOfIt(t *testing.T) {
	a := newCards(t)
	ctx := t.Context()
	var calls []string
	var sent []CardNews
	refuses := 0
	k := &kin{answer: func(app, tool string, args map[string]any) (any, error) {
		if tool != "hear" {
			return nil, fmt.Errorf("asked for %s", tool)
		}
		var in struct{ News []CardNews }
		raw, _ := json.Marshal(args)
		json.Unmarshal(raw, &in)
		if refuses > 0 {
			refuses--
			return nil, &Error{Status: 429, Text: "too many"}
		}
		calls, sent = append(calls, fmt.Sprint(app, " ", len(in.News))), append(sent, in.News...)
		return map[string]string{}, nil
	}}
	a.Siblings = k
	a.ok(a.AskLinked(ctx))
	heard := func() string {
		t.Helper()
		workOff(t, a.Engine)
		var said []string
		for _, n := range sent {
			line := map[bool]string{true: "", false: " +"}[n.Line == 0]
			said = append(said, fmt.Sprint(strings.TrimPrefix(n.Address, a.URL), " ", n.Did, line, " ", n.By))
		}
		sent = nil
		return strings.Join(said, ", ")
	}
	watch := func(v *Viewer, app, address string, on bool) Watched {
		t.Helper()
		is, err := a.Watch(ctx, v, app, address, on)
		a.ok(err)
		return is
	}
	tern, gull := a.make("boat", map[string]any{"name": "Tern", "owner_id": 3}), a.make("boat", map[string]any{"name": "Gull", "owner_id": 1})
	trip := a.make("trip", map[string]any{"name": "Round the bay", "code": "T-1", "owner_id": 3})
	at := fmt.Sprint(a.URL, "/o/boat/", tern)
	if is := watch(a.cal, "yard", fmt.Sprint("/o/boat/", tern, "?comment=4"), true); is.Address != at || !is.On {
		t.Errorf("Cal has the yard hear of Tern: %+v", is)
	}
	watch(a.cal, "loft", "/trips/T-1", true)
	for _, none := range []string{fmt.Sprint("/o/boat/", gull), "/o/boat/999", "/setup/company"} {
		if is := watch(a.cal, "yard", none, true); is.On || is.Address != none {
			t.Errorf("Cal has the yard hear of %s: %+v", none, is)
		}
	}
	change := func(v *Viewer, id int64, values map[string]any) {
		t.Helper()
		a.ok(a.Update(ctx, v, "boat", id, values, nil))
	}
	here := fmt.Sprint("/o/boat/", tern)
	a.ok(a.Write(ctx, a.ada, func(w *Work) error { return w.Exec(`INSERT INTO _group (id, llocal_id, name) VALUES (1, 'g', 'Crew')`) }))
	a.KeptTo(Teams)
	crewed := *a.ada
	crewed.Teams = []int64{1}
	a.ok(func() error { _, err := a.db.Exec(`INSERT INTO _user_group VALUES (1, 1)`); return err }())
	for _, x := range []struct {
		does string
		do   func()
		want string
	}{
		{"a price", func() { change(a.ada, tern, map[string]any{"price": 5}) }, here + " changed + a"},
		{"a name, which leaves no history", func() { change(a.cal, tern, map[string]any{"name": "Terns"}) }, here + " changed c"},
		{"a stage among others", func() { change(a.ada, tern, map[string]any{"price": 6, "stage_id": "Laid up"}) }, here + " done + a"},
		{"another stage", func() { change(a.ada, tern, map[string]any{"stage_id": "Afloat"}) }, here + " moved + a"},
		{"a note", func() {
			_, err := a.WriteNote(ctx, a.cal, Note{Records: []int64{tern}, Body: "Sails at noon"})
			a.ok(err)
		}, here + " said + c"},
		{"a note kept to some", func() {
			_, err := a.WriteNote(ctx, &crewed, Note{Records: []int64{tern}, Body: "Between us", Audience: "team:1"})
			a.ok(err)
		}, ""},
		{"a boat nobody shows", func() { change(a.ada, gull, map[string]any{"price": 5}) }, ""},
		{"one binned", func() { a.ok(a.Delete(ctx, a.ada, "boat", tern)) }, here + " gone a"},
		{"and brought back", func() { a.ok(a.Restore(ctx, a.ada, tern)) }, here + " changed a"},
	} {
		x.do()
		if got := heard(); got != x.want {
			t.Errorf("%s: the yard and the loft heard %q; want %q", x.does, got, x.want)
		}
	}

	fleet := []int64{tern}
	for i := range 499 {
		fleet = append(fleet, a.make("boat", map[string]any{"name": fmt.Sprint("Boat ", i), "owner_id": 3}))
		watch(a.ada, "yard", fmt.Sprint("/o/boat/", fleet[i+1]), true)
	}
	calls, refuses = nil, 1
	for ids := range slices.Chunk(fleet, 100) {
		a.ok(a.Bulk(ctx, a.ada, "boat", ids, map[string]any{"berth": "B2"}, false))
	}
	a.ok(a.Update(ctx, a.ada, "trip", trip, map[string]any{"name": "Out and back"}, nil))
	said := heard()
	if got := strings.Join(calls, ", "); !strings.Contains(got, "loft 1") || strings.Count(said, "/o/boat/") != 400 {
		t.Errorf("of 500 boats changed at once, one call of them refused, %d were told, in the calls %s", strings.Count(said, "/o/boat/"), got)
	}
	later := time.Now().Add(3 * time.Minute)
	a.Now = func() time.Time { return later }
	if said = heard(); strings.Count(said, "/o/boat/") != 100 || len(calls) != 6 {
		t.Errorf("and a while on %d more, %d calls in all", strings.Count(said, "/o/boat/"), len(calls))
	}

	// Whoever asks after a record there does so by the address it was first given, and nobody asks after one they may not see.
	const old = "https://harbor.example/tern-of-old"
	a.ok(func() error {
		_, err := a.db.Exec(`UPDATE card_watch SET address = ? WHERE record_id = ?`, old, tern)
		return err
	}())
	for id, want := range map[int64]string{tern: old, gull: a.Address(fmt.Sprint("/o/boat/", gull))} {
		if known, err := a.KnownAs(ctx, a.ada, "boat", id); known != want {
			t.Errorf("a boat is known as %s, want %s: %v", known, want, err)
		}
	}
	if known, err := a.KnownAs(ctx, a.cal, "boat", gull); !TurnedDown(err) {
		t.Errorf("Cal learns that a boat not theirs is known as %q", known)
	}

	watch(a.cal, "yard", at, false)
	change(a.ada, tern, map[string]any{"price": 7})
	if got := heard(); got != "" {
		t.Errorf("once it shows Tern no more, the yard heard %q", got)
	}
	a.ok(a.Write(ctx, a.ada, func(w *Work) error { return w.Exec(`DELETE FROM record WHERE id = ?`, fleet[1]) }))
	if got := heard(); got != fmt.Sprint("/o/boat/", fleet[1], " gone ") {
		t.Errorf("of one deleted outright the yard heard %q", got)
	}
}

func TestAnActIsOneTheCardOffers(t *testing.T) {
	a := newCards(t)
	ctx, did, answer := t.Context(), "", `{"moved": true}`
	offered := CardAct{Tool: "move", Args: map[string]any{"id": 7}, Asks: []CardAsk{{Name: "stage", Values: []string{"Won"}}}}
	a.Siblings = &kin{answer: func(app, tool string, args map[string]any) (any, error) {
		if tool == "cards" {
			return []*Card{{Address: "https://yard.example/o/deal/7", Acts: []CardAct{offered}}}, nil
		}
		did = fmt.Sprint(app, " ", tool, " ", args)
		return json.RawMessage(answer), nil
	}}
	a.ok(a.AskLinked(ctx))
	const deal = "https://yard.example/o/deal/7"
	for _, x := range []struct {
		does, address  string
		act            CardAct
		answer         string
		did, says, bad string
	}{
		{"as offered", deal, offered, `{"moved": true}`, "yard move map[id:7 stage:Won]", "", ""},
		{"another tool", deal, CardAct{Tool: "delete", Args: offered.Args}, "", "", "", "any more"},
		{"another record", deal, CardAct{Tool: "move", Args: map[string]any{"id": 8}}, "", "", "", "any more"},
		{"of no linked app", "https://yard.example.evil/o/deal/7", offered, "", "", "", "linked"},
		{"with something to fill in first", deal, offered, `{"moved": false, "needs": [{"text": "Amount is needed."}]}`, "yard move map[id:7 stage:Won]", "", "Amount is needed."},
		{"with somebody to approve it", deal, offered, `{"moved": false, "held": "Sent to Bo to approve."}`, "yard move map[id:7 stage:Won]", "Sent to Bo to approve.", ""},
	} {
		did, answer = "", x.answer
		says, err := a.ActThere(ctx, a.cal, x.address, x.act, map[string]any{"stage": "Won", "id": 9, "owner_id": 3})
		if did != x.did || says != x.says || (err != nil) != (x.bad != "") || err != nil && !strings.Contains(err.Error(), x.bad) {
			t.Errorf("an act %s did %q, said %q and %v", x.does, did, says, err)
		}
	}
}
