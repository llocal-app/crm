package engine

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"llocal.app/kit"
	"llocal.app/kit/link"

	"github.com/llocal-app/crm/base/define"
	"github.com/llocal-app/crm/base/i18n"
)

// wire is the host between two apps: it hands a call to the other app as whoever makes it.
type wire struct {
	to         *Engine
	from       string
	down       error
	shut       []int64
	ownedThere int64
}

func (l *wire) Linked(context.Context) ([]Sibling, error) {
	return []Sibling{{Slug: l.to.App, Name: strings.ToUpper(l.to.App[:1]) + l.to.App[1:], Address: "https://" + l.to.App + ".example"}}, nil
}

func (l *wire) AsThem(ctx context.Context, v *Viewer, _, tool string, args any) (string, error) {
	if slices.Contains(l.shut, v.Self()) {
		return "", &Error{Status: http.StatusForbidden, Text: "not theirs to open"}
	}
	as := *v
	as.Through = l.from
	return l.call(ctx, &as, tool, args)
}

func (l *wire) AsUs(ctx context.Context, _, tool string, args any) (string, error) {
	cause, more := link.Next(kit.Cause(ctx))
	if !more {
		return "", &Error{Status: http.StatusLoopDetected, Text: "they set each other off"}
	}
	return l.call(kit.WithCause(ctx, cause), l.to.LinkedApp(l.from), tool, args)
}

func (l *wire) call(ctx context.Context, v *Viewer, tool string, args any) (string, error) {
	if l.down != nil {
		return "", l.down
	}
	raw, _ := json.Marshal(args)
	var in struct {
		News
		IDs     []int64
		OnlyIDs bool `json:"only_ids"`
		Name    string
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return "", err
	}
	var out any
	var err error
	switch {
	case tool == "bind_record":
		out, err = l.to.TakeBond(ctx, v, l.from, in.Object, in.ID, in.Kind, in.From, in.Stand, "en")
	case tool == "hear_bound":
		var known bool
		known, err = l.to.HearBond(ctx, v, l.from, in.News)
		out = map[string]bool{"is_bound": known}
	case tool == "list_link_tools":
		out = []ToolThere{{Name: "add", Title: "Add", Args: []ArgThere{{Name: "object", Needed: true}, {Name: "name", Needed: true}}}}
	case tool == "add":
		out, err = l.to.Create(ctx, v, in.Object, map[string]any{"name": in.Name, "owner_id": l.ownedThere})
	case !in.OnlyIDs:
		var records []LinkedRecord
		records, err = l.to.Introduce(ctx, v, in.Object, in.IDs, "en")
		out = map[string]any{"records": records}
	default:
		var ids []int64
		ids, err = l.to.Readable(ctx, v, in.Object, in.IDs)
		out = map[string]any{"ids": ids}
	}
	if err != nil {
		return "", &Error{Status: AnsweredNo, Text: err.Error()}
	}
	if said, _ := json.Marshal(out); len(said) <= 32<<10 {
		return string(said), nil
	}
	return "", &Error{Status: AnsweredNo, Text: "over 32 KB"}
}

type linkedPair struct {
	t          *testing.T
	quay, yard *Engine
	out, back  *wire
	heard      []string
	told       []Event
	at         time.Time
}

// newPair has boats in the one app and chores in the other, each its owner's alone. Ada runs both.
func newPair(t *testing.T) *linkedPair {
	t.Parallel()
	p := &linkedPair{t: t, at: time.Now().UTC().Truncate(time.Second)}
	open := func(name, object, kind, other string) *Engine {
		e := newApp(t)(define.App{Roles: []define.Role{{Name: "hand", May: "create read edit delete"}}, Objects: []define.Object{{
			Name: object, Label: strings.ToUpper(object[:1]) + object[1:], Access: "private",
			Fields: []define.Field{define.Text("name", "Name"), define.Pick("state", "State", "Afloat", "Ashore", "Sunk").Default("Afloat"), define.Bound(kind+"s_open", "Open "+kind+"s"), define.Stands(kind+"s_stand", "Its "+kind+"s", "Going on", "Done", "Out", "Dropped")},
		}}}, func(e *Engine) {
			e.Introduces(object, Introduction{Reads: []string{"name", "state"}, Says: func(row map[string]any, _ string) LinkedRecord {
				return LinkedRecord{Title: Str(row["name"]), Status: Str(row["state"]), Stand: map[any]Stand{"Afloat": {Tone: "progress"}, "Ashore": {Tone: "done", Over: true}, "Sunk": {Tone: "dropped", Over: true}}[row["state"]]}
			}})
			e.Bonds(Bond{Object: object, App: other, Kind: kind, Count: kind + "s_open", Stands: kind + "s_stand", Heard: func(_ *Work, h Heard) error {
				if h.Did == "changed" && h.Was == h.Now {
					return nil
				}
				p.heard = append(p.heard, fmt.Sprintf("%s %s: %s to %s", object, h.Did, h.Was.Tone, h.Now.Tone))
				return nil
			}})
		})
		e.App, e.LinkRoles, e.Now = name, []string{"hand"}, func() time.Time { return p.at }
		return e
	}
	p.quay, p.yard = open("quay", "boat", "chore", "yard"), open("yard", "chore", "boat", "quay")
	p.out, p.back = &wire{to: p.yard, from: "quay", ownedThere: 1}, &wire{to: p.quay, from: "yard", ownedThere: 1}
	p.quay.Siblings, p.yard.Siblings = p.out, p.back
	for _, e := range []*Engine{p.quay, p.yard} {
		p.ok(e.AskLinked(t.Context()))
	}
	p.quay.Changed = func(all ...Event) { p.told = append(p.told, all...) }
	return p
}

func (p *linkedPair) ok(err error) {
	if p.t.Helper(); err != nil {
		p.t.Fatal(err)
	}
}

func (p *linkedPair) make(e *Engine, object, name string, owner int64) int64 {
	p.t.Helper()
	id, err := e.Create(p.t.Context(), ofPair[1], object, map[string]any{"name": name, "owner_id": owner})
	p.ok(err)
	return id
}

func (p *linkedPair) work() {
	p.t.Helper()
	for range 200 {
		one, err := p.quay.Work(p.t.Context())
		p.ok(err)
		two, err := p.yard.Work(p.t.Context())
		if p.ok(err); !one && !two {
			return
		}
	}
	p.t.Fatal("the jobs never finished")
}

func (p *linkedPair) heardOf(does string, want ...string) {
	p.t.Helper()
	p.work()
	if fmt.Sprint(p.heard) != fmt.Sprint(want) {
		p.t.Errorf("%s: %q; want %q", does, p.heard, want)
	}
	p.heard = nil
}

var ofPair = map[int64]*Viewer{1: {ID: 1, Name: "Ada", Admin: true}, 2: {ID: 2, Name: "Bo", Roles: []string{"hand"}}, 3: {ID: 3, Name: "Cal", Roles: []string{"hand"}}}

// page is what someone's page of a record says is linked to it.
func (p *linkedPair) page(e *Engine, who int64, object string, id int64) string {
	p.t.Helper()
	all, err := e.BoundTo(p.t.Context(), ofPair[who], object, id)
	if err != nil {
		return err.Error()
	}
	var said []string
	for _, x := range all[0].Records {
		said = append(said, strings.TrimSpace(x.Title+" "+x.Status))
		if x.Parted != "" {
			said = append(said, "(parted)")
		}
	}
	for what, is := range map[string]bool{"+hidden": all[0].Hidden, "+silent": all[0].Silent, "+lost " + strings.Join(all[0].Lost, " and "): len(all[0].Lost) > 0} {
		if is {
			said = append(said, what)
		}
	}
	return strings.Join(said, ", ")
}

// past is what someone reads in a record's history of what was linked to it, the first last.
func (p *linkedPair) past(e *Engine, who int64, object string, id int64) string {
	p.t.Helper()
	lines, err := e.History(p.t.Context(), ofPair[who], object, id)
	p.ok(err)
	all, err := e.BoundTo(p.t.Context(), ofPair[who], object, id)
	p.ok(err)
	var said []string
	for _, x := range lines {
		if x.Event == "bond" {
			if x.Old != nil || x.App != "Quay" {
				p.t.Errorf("a line of history gives away %v of %s", x.Old, x.App)
			}
			said = append(said, strings.TrimSpace(fmt.Sprint(cmp.Or(Str(x.Via), Str(x.ByName)), " ", x.New, " ", cmp.Or(all[0].Named[x.ID].Title, "?"))))
		}
	}
	return strings.Join(said, ", ")
}

// counts is what every road but the page says of how many are linked: a list, an order, a filter, a total, an export, an agent's read.
func (p *linkedPair) counts(who int64) string {
	p.t.Helper()
	ctx, said := p.t.Context(), []string{}
	agent, role := *ofPair[who], *ofPair[who]
	agent.Through, role.AsRole = "Helper", true
	for _, x := range []struct {
		v *Viewer
		q Query
	}{
		{ofPair[who], Query{Fields: []string{"name", "chores_open"}, Sort: []string{"-chores_open", "name"}}},
		{ofPair[who], Query{Fields: []string{"name"}, Filters: []Filter{{"chores_open", ">=", 1}}, Sort: []string{"name"}}},
		{ofPair[who], Query{Fields: []string{"name", "chores_open"}, Sort: []string{"name"}, Every: true}},
		{&agent, Query{Fields: []string{"name", "chores_open"}, Sort: []string{"name"}}},
	} {
		x.q.Object = "boat"
		page, err := p.quay.List(ctx, x.v, x.q)
		p.ok(err)
		var row []string
		for _, r := range page.Records {
			row = append(row, strings.TrimSuffix(fmt.Sprint(r["name"], ":", r["chores_open"]), ":<nil>"))
		}
		said = append(said, strings.Join(row, " "))
	}
	total, err := p.quay.Totals(ctx, ofPair[who], Query{Object: "boat"}, []string{"chores_open"}, "")
	p.ok(err)
	return strings.Join(append(said, fmt.Sprint(total.Sums["chores_open"])), " | ")
}

// Bo has the boat Tern and the chore Paint, Cal the boat Gull and the chore Refit. Both chores are for Tern, and Refit for Gull.
func TestWhoSeesWhatIsLinked(t *testing.T) {
	p := newPair(t)
	ctx, ada, bo, cal := t.Context(), ofPair[1], ofPair[2], ofPair[3]
	tern, gull := p.make(p.quay, "boat", "Tern", 2), p.make(p.quay, "boat", "Gull", 3)
	paint, refit := p.make(p.yard, "chore", "Paint", 2), p.make(p.yard, "chore", "Refit", 3)
	for _, x := range []struct{ boat, chore int64 }{{tern, paint}, {tern, refit}, {gull, refit}} {
		_, err := p.quay.Bind(ctx, ada, "boat", x.boat, "yard", "chore", x.chore)
		p.ok(err)
	}
	p.heard = nil
	refused := func(does string, err error, want string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", does, err)
		}
	}
	seen := func(when string, who int64, ofTern, ofGull, counts string) {
		t.Helper()
		if got := p.page(p.quay, who, "boat", tern); got != ofTern {
			t.Errorf("%s, %s's page of Tern: %s; want %s", when, ofPair[who].Name, got, ofTern)
		}
		if got := p.page(p.quay, who, "boat", gull); got != ofGull {
			t.Errorf("%s, %s's page of Gull: %s; want %s", when, ofPair[who].Name, got, ofGull)
		}
		if got := p.counts(who); got != counts {
			t.Errorf("%s, %s counts %s; want %s", when, ofPair[who].Name, got, counts)
		}
	}
	missing := p.page(p.quay, 2, "boat", 999)
	seen("before anyone asked", 1, "Paint Afloat, Refit Afloat", "Refit Afloat", "Gull Tern |  | Gull Tern | Gull Tern | <nil>")
	for _, v := range []*Viewer{ada, bo, cal} {
		_, err := p.quay.Sight(ctx, v)
		p.ok(err)
	}
	seen("asked", 1, "Paint Afloat, Refit Afloat", "Refit Afloat", "Tern:2 Gull:1 | Gull Tern | Gull:1 Tern:2 | Gull:1 Tern:2 | 3")
	seen("asked", 2, "Paint Afloat, +hidden", missing, "Tern:1 | Tern | Tern:1 | Tern:1 | 1")
	seen("asked", 3, missing, "Refit Afloat", "Gull:1 | Gull | Gull:1 | Gull:1 | 1")
	if got := p.page(p.yard, 3, "chore", refit); got != "Gull Afloat, +hidden" {
		t.Errorf("the other way, Cal's page of Refit: %s", got)
	}
	p.told = nil
	for _, state := range []string{"Ashore", "Afloat"} {
		p.ok(p.yard.Update(ctx, ada, "chore", refit, map[string]any{"state": state}, nil))
		p.work()
	}
	for who, want := range map[int64][]int64{1: {tern, gull}, 2: nil, 3: {gull}} {
		var hears []int64
		for _, ev := range p.told {
			if p.quay.Sees(ctx, ofPair[who], ev) && !slices.Contains(hears, ev.ID) {
				hears = append(hears, ev.ID)
			}
		}
		if fmt.Sprint(hears) != fmt.Sprint(want) {
			t.Errorf("when Refit moves, %s's screens hear of boats %v; want %v", ofPair[who].Name, hears, want)
		}
	}

	p.ok(p.yard.Update(ctx, ada, "chore", refit, map[string]any{"state": "Sunk"}, nil))
	p.work()
	for who, want := range map[int64]string{1: "Gull:dropped Tern:open, dropped: Gull", 2: "Tern:open, dropped: ", 3: "Gull:dropped, dropped: Gull"} {
		var said, dropped []string
		for list, q := range map[*[]string]Query{&said: {Fields: []string{"name", "chores_stand"}}, &dropped: {Fields: []string{"name"}, Filters: []Filter{{"chores_stand", "=", "dropped"}}}} {
			q.Object, q.Sort = "boat", []string{"name"}
			page, err := p.quay.List(ctx, ofPair[who], q)
			p.ok(err)
			for _, r := range page.Records {
				*list = append(*list, strings.TrimSuffix(fmt.Sprint(r["name"], ":", r["chores_stand"]), ":<nil>"))
			}
		}
		if got := strings.Join(said, " ") + ", dropped: " + strings.Join(dropped, " "); got != want {
			t.Errorf("once Refit is dropped, %s's list says %s; want %s", ofPair[who].Name, got, want)
		}
	}
	if ends, err := p.quay.BoundTo(ctx, cal, "boat", gull); err != nil || len(ends[0].Records[0].Ends) != 2 || ends[0].Records[0].Ends[1].Tone != "dropped" {
		t.Errorf("how what is bound to Gull ended: %v, %v", ends, err)
	}
	p.ok(p.yard.Update(ctx, ada, "chore", refit, map[string]any{"state": "Afloat"}, nil))
	p.work()

	if _, err := p.quay.Bind(ctx, bo, "boat", tern, "yard", "chore", refit); err == nil {
		t.Error("Bo linked a chore Bo can't read")
	}
	if _, err := p.quay.AskBound(ctx, "boat", tern, "yard", "chore", refit); err == nil {
		t.Error("with nobody there an app linked a chore it may not change")
	}
	refused("Bo parting what Bo can't read", p.quay.Part(ctx, bo, "boat", tern, "yard", "chore", refit), "Nothing like that")
	refused("Bo parting what isn't there", p.quay.Part(ctx, bo, "boat", tern, "yard", "chore", 999), "Nothing like that")
	refused("Cal passing words on from a boat Cal can't read", p.quay.MayPass(ctx, cal, "yard", tern), missing)

	p.out.down = errors.New("connection refused")
	refused("parting while the yard is silent", p.quay.Part(ctx, bo, "boat", tern, "yard", "chore", paint), "connection refused")
	seen("while the yard is silent", 2, "+silent", missing, "Tern:1 | Tern | Tern:1 | Tern:1 | 1")
	p.at = p.at.Add(sightFor + time.Second)
	seen("its word gone stale", 2, "+silent", missing, "Tern |  | Tern | Tern | <nil>")
	p.out.down, p.out.shut = nil, []int64{2}
	_, err := p.quay.Sight(ctx, bo)
	p.ok(err)
	seen("once Bo may not open the yard", 2, "+hidden", missing, "Tern |  | Tern | Tern | <nil>")
	p.out.shut = nil
	p.ok(p.yard.SetFieldAccess(ctx, ada, "chore", "state", map[string]string{"hand": "hidden"}))
	if got := p.page(p.quay, 2, "boat", tern); got != "Paint, +hidden" {
		t.Errorf("with a field hidden there, Bo's page of Tern: %s", got)
	}
	p.out.shut = []int64{2}
	refused("Bo saving a flow that acts in the yard", errOf(p.quay.SaveFlow(ctx, &Viewer{ID: 2, Name: "Bo", Admin: true}, FlowSpec{Name: "Tell", Object: "boat", Trigger: "changed", Steps: []Step{{Do: "elsewhere", Own: &Beyond{App: "yard", Tool: "add", Title: "Add"}}}})), "may open")
	refused("a flow asking what each reader counts", errOf(p.quay.SaveFlow(ctx, ada, FlowSpec{Name: "Many", Object: "boat", Trigger: "changed", Terms: Terms{Match: []Filter{{"chores_open", ">", 1}}}, Steps: []Step{{Do: "log", Message: "many"}}})), "each reader")
	for range 30 {
		_, err := p.quay.Bind(ctx, ada, "boat", tern, "yard", "chore", p.make(p.yard, "chore", strings.Repeat("<", 255), 1))
		p.ok(err)
	}
	if got := strings.Count(p.page(p.quay, 1, "boat", tern), "< Afloat"); got != 30 {
		t.Errorf("of 30 chores that no one answer has room for, a page says %d", got)
	}

	unlinked := newApp(t)(define.App{})
	if unlinked.Siblings = nil; unlinked.AskLinked(ctx) != nil || len(unlinked.LinkedApps()) != 0 {
		t.Error("an app with no host has linked apps")
	}
}

func errOf[T any](_ T, err error) error { return err }

func TestWhatCrossesToALinkedApp(t *testing.T) {
	p := newPair(t)
	ctx, ada := t.Context(), ofPair[1]
	tern, gull := p.make(p.quay, "boat", "Tern", 1), p.make(p.quay, "boat", "Gull", 1)
	refit := p.make(p.yard, "chore", "Refit", 2)
	change := func(e *Engine, object string, id int64, values map[string]any) {
		t.Helper()
		p.ok(e.Update(ctx, ada, object, id, values, nil))
	}
	_, err := p.quay.Bind(ctx, ada, "boat", tern, "yard", "chore", refit)
	p.ok(err)
	p.heardOf("binding is known on both sides", "chore bound:  to progress", "boat bound:  to progress")
	p.back.down = &Error{Status: AnsweredNo, Text: "it answered 500"}
	change(p.yard, "chore", refit, map[string]any{"state": "Ashore"})
	p.heardOf("a change nobody could be told of")
	p.back.down, p.at = nil, p.at.Add(2*time.Hour)
	p.heardOf("a change, once the other answers", "boat changed: progress to done")
	for boat, words := range map[int64]string{gull: "Dry", tern: strings.Repeat("<", 12000)} {
		if _, err := p.quay.WriteNote(ctx, ada, Note{Records: []int64{boat}, Body: Prose(words), Passes: "yard"}); err == nil {
			t.Errorf("%.5s… was passed on from a boat with nothing linked, or as more than a call takes", words)
		}
	}
	_, err = p.quay.WriteNote(ctx, ada, Note{Records: []int64{tern}, Body: "**Sails** to [@Bo](mention:2)", Passes: "yard"})
	p.ok(err)
	p.heardOf("a note", "chore said: progress to progress")
	var said, by string
	var tells int
	p.ok(p.yard.db.QueryRow(`SELECT i.body, i.created_through, (SELECT count(*) FROM bond WHERE created_by = 3) FROM item i JOIN conversation_link l ON l.conversation_id = i.conversation_id WHERE l.record_id = ? AND i.created_by IS NULL`, refit).Scan(&said, &by, &tells))
	if said != "Sails to @Bo" || by != "Ada · Quay" {
		t.Errorf("the note there says %q, by %q", said, by)
	}
	for _, x := range []struct {
		e      *Engine
		object string
		id     int64
		who    int64
		want   string
	}{{p.quay, "boat", tern, 1, "sent 1, came from []"}, {p.yard, "chore", refit, 1, "sent 0, came from [Tern]"}, {p.yard, "chore", refit, 2, "sent 0, came from []"}} {
		all, err := x.e.BoundTo(ctx, ofPair[x.who], x.object, x.id)
		p.ok(err)
		from := []string{}
		for _, one := range all[0].Notes {
			from = append(from, one.Title)
		}
		if got := fmt.Sprintf("sent %d, came from %v", len(all[0].Sent), from); got != x.want {
			t.Errorf("%s's page of the %s says of its notes: %s; want %s", ofPair[x.who].Name, x.object, got, x.want)
		}
	}
	p.ok(p.quay.Write(ctx, ada, func(w *Work) error { return w.Rebind(tern, gull) }))
	p.heardOf("a merge", "chore became: progress to progress")
	if knew := p.yard.Exists(ctx, p.yard.db, `SELECT 1 FROM bond_reader`); knew == nil {
		t.Error("who read the boat that was merged is taken to read the one it became")
	}
	_, err = p.yard.Sight(ctx, ada)
	p.ok(err)
	p.ok(p.quay.Delete(ctx, ada, "boat", gull))
	p.heardOf("a boat binned", "chore gone: progress to progress")
	if got, others := p.page(p.yard, 1, "chore", refit), p.page(p.yard, 2, "chore", refit); got != "+lost Gull" || others != "" {
		t.Errorf("a chore whose boat is in the bin says %q, and to one who never read it %q", got, others)
	}
	p.ok(p.quay.Restore(ctx, ada, gull))
	p.heardOf("and brought back")
	if got := p.page(p.yard, 1, "chore", refit); got != "Gull Afloat" {
		t.Errorf("a chore whose boat came back says %q", got)
	}
	p.ok(p.quay.Part(ctx, ada, "boat", gull, "yard", "chore", refit))
	p.heardOf("parting", "chore parted: progress to progress")
	if got := p.page(p.yard, 1, "chore", refit); got != "Gull Afloat, (parted)" {
		t.Errorf("a chore parted from its boat says %q", got)
	}
	for who, want := range map[int64]string{1: "Ada · Quay parted Gull, Quay back Gull, Quay gone Gull, quay bound Tern", 2: "Ada · Quay parted ?, Quay back ?, Quay gone ?, quay bound ?"} {
		if got := p.past(p.yard, who, "chore", refit); got != want {
			t.Errorf("%s reads in the chore's history: %s; want %s", ofPair[who].Name, got, want)
		}
	}
	change(p.yard, "chore", refit, map[string]any{"name": "Refitting"})
	p.heardOf("what was parted there")
	if left := p.page(p.yard, 1, "chore", refit); left != "Gull Afloat, (parted)" {
		t.Errorf("after it was told that nothing is linked there: %q", left)
	}
	_, err = p.quay.Bind(ctx, ada, "boat", gull, "yard", "chore", refit)
	p.ok(err)
	p.heardOf("linking the two again", "chore bound:  to progress", "boat bound:  to done")
	p.ok(p.quay.Part(ctx, ada, "boat", gull, "yard", "chore", refit))
	_, err = p.quay.Bind(ctx, ada, "boat", gull, "yard", "chore", refit)
	p.ok(err)
	p.heardOf("parted and linked again before the other was told", "boat bound:  to done")
}

// Each app has a flow that makes a record in the other when one is made.
func TestAppsThatSetEachOtherOffStop(t *testing.T) {
	p := newPair(t)
	flow := func(e *Engine, object, app, there string) int64 {
		id, err := e.SaveFlow(t.Context(), ofPair[1], FlowSpec{Name: "Echo", Object: object, Trigger: "made", Steps: []Step{{Do: "elsewhere", Own: &Beyond{App: app, Tool: "add", Title: "Add", Args: []Given{{Name: "object", Value: there}, {Name: "name", Value: "{{Name}}!"}}}}}})
		p.ok(err)
		p.ok(e.SwitchFlow(t.Context(), ofPair[1], id, true, 0))
		return id
	}
	out, back := flow(p.quay, "boat", "yard", "chore"), flow(p.yard, "chore", "quay", "boat")
	p.make(p.quay, "boat", "Tern", 1)
	p.work()
	ends := func(e *Engine, flow int64) (n int, last string) {
		p.ok(e.db.QueryRow(`SELECT count(*) FROM record r JOIN _object o ON o.id = r.object_id WHERE o.name IN ('boat', 'chore')`).Scan(&n))
		runs, err := e.RunsOf(t.Context(), ofPair[1], RunsSQL+` WHERE v.flow_id = ? ORDER BY r.id DESC LIMIT 1`, flow)
		p.ok(err)
		return n, runs[0].Outcome + ": " + runs[0].Steps[0].Did + runs[0].Steps[0].Error
	}
	boats, here := ends(p.quay, out)
	chores, there := ends(p.yard, back)
	if boats+chores != 1+link.Deepest {
		t.Errorf("%d boats and %d chores were made", boats, chores)
	}
	if !strings.HasPrefix(here, "loop:") || !strings.HasPrefix(there, "loop:") {
		t.Errorf("the last runs: %s, and %s", here, there)
	}
}

// A chart is part of a berth: shared with everyone, its name is still for those alone who may open the berth.
func TestAThingIsNamedToWhoOpensWhatItIsPartOf(t *testing.T) {
	y := newQuay(t)
	if _, err := y.db.Exec(`CREATE TABLE chart (id INTEGER PRIMARY KEY, name TEXT, user_id INTEGER); INSERT INTO chart VALUES (1, 'Moorings', 1); INSERT INTO share (kind, thing, audience) VALUES ('chart', 1, 'everyone')`); err != nil {
		t.Fatal(err)
	}
	y.Saves(Thing{Kind: "chart", Table: "chart", Page: "/charts/{id}", Called: i18n.T("test.chart", "Chart"), Of: func(context.Context, int64) (string, func(*Viewer) (bool, error), error) {
		return "A4", func(v *Viewer) (bool, error) { return v.Admin, nil }, nil
	}})
	for who, want := range map[*Viewer]int{y.ada: 1, y.cal: 0} {
		found, err := y.ThingsCalled(t.Context(), who, func(string, bool) bool { return true })
		if err != nil || len(found) != want {
			t.Errorf("%s is told of %+v, %v", who.Name, found, err)
		}
	}
}
