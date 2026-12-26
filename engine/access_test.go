package engine

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	base "github.com/llocal-app/crm/base/engine"
)

// fence is an access hook for the test: Ana reaches everything; anyone else what reach
// says, cannot do what no lists, and has the fields in fields hidden or read-only.
type fence struct {
	reach  func(v *base.Viewer, o *base.Object, change bool) base.Reach
	no     map[string]bool
	fields map[string]string
}

func (f fence) Reach(v *base.Viewer, o *base.Object, change bool) base.Reach {
	if v.Admin {
		return base.Reach{All: true}
	}
	return f.reach(v, o, change)
}
func (f fence) May(v *base.Viewer, o *base.Object, act string) bool {
	return v.Admin || !f.no[act+" "+o.Name]
}
func (f fence) Place(*base.Viewer, int64) bool { return true }
func (f fence) Field(v *base.Viewer, fl *base.Field) string {
	if v == nil || v.Admin {
		return ""
	}
	return f.fields[fl.Object.Name+"."+fl.Name]
}

// everyone lets every viewer do everything: what the sweep is measured against.
type everyone struct{}

func (everyone) Reach(*base.Viewer, *base.Object, bool) base.Reach { return base.Reach{All: true} }
func (everyone) May(*base.Viewer, *base.Object, string) bool       { return true }
func (everyone) Field(*base.Viewer, *base.Field) string            { return "" }
func (everyone) Place(*base.Viewer, int64) bool                    { return true }

// sweep asks for everything a viewer can ask for, in every shape the builder makes: lists
// in several orders and by words, counts, sums, groups, related lists, history, search,
// type-ahead and the bin. It answers every record id that came back and all of it as text.
func sweep(t *testing.T, e *Engine, v *base.Viewer) (map[int64]bool, string) {
	t.Helper()
	seen := map[int64]bool{}
	var all []any
	take := func(what string, records []map[string]any) {
		for _, r := range records {
			seen[r["id"].(int64)] = true
		}
		all = append(all, what, records)
	}
	c := e.Catalog()
	for _, o := range c.Objects {
		if !o.Stored() || o.RemovedAt != "" {
			continue
		}
		var fields, numbers, own, lookups []string
		group := ""
		for _, f := range o.Fields {
			if e.Access.Field(v, f) == "hidden" {
				continue
			}
			fields, own = append(fields, f.Name), append(own, f.Name)
			if f.Target != nil && f.Type != "stage" {
				lookups = append(lookups, f.Name)
			}
			if as := f.As(); as == "currency" || as == "number" {
				numbers = append(numbers, f.Name)
			} else if f.Target != nil && f.Target.Stored() && len(f.Target.Fields) > 0 && e.Access.Field(v, f.Target.Fields[len(f.Target.Fields)-1]) != "hidden" {
				fields = append(fields, f.Name+"."+f.Target.Fields[len(f.Target.Fields)-1].Name)
			}
			if f.Type == "stage" || f.Type == "picklist" && group == "" {
				group = f.Name
			}
		}
		listed := 0
		for _, sort := range [][]string{nil, {"-updated_at"}, {"id"}} {
			q := base.Query{Object: o.Name, Fields: fields, Sort: sort, Limit: 3}
			for listed = 0; ; {
				page := must(e.List(ctx, v, q))(t)
				take(o.Name, page.Records)
				listed += len(page.Records)
				if q.After = page.Next; q.After == "" {
					break
				}
			}
		}
		for _, scope := range []string{"mine", "my_teams", "recent"} {
			take(o.Name+" "+scope, must(e.List(ctx, v, base.Query{Object: o.Name, Fields: fields, Scope: scope}))(t).Records)
		}
		take(o.Name+" by words", must(e.List(ctx, v, base.Query{Object: o.Name, Fields: fields, Words: "zebra"}))(t).Records)
		take(o.Name+" filtered", must(e.List(ctx, v, base.Query{Object: o.Name, Fields: fields, Filters: []base.Filter{{Field: "created_at", Op: "not_blank", Value: nil}}, Change: true}))(t).Records)
		totals := must(e.Totals(ctx, v, base.Query{Object: o.Name}, numbers, ""))(t)
		if int(totals.Count) != listed {
			t.Errorf("%s: %s are counted as %d and listed as %d", v.Name, o.Plural, totals.Count, listed)
		}
		all = append(all, totals)
		// Once by the registry and once by the object's own table, which each answer who may see it.
		asked := [][]base.Filter{nil}
		if len(own) > 0 {
			asked = append(asked, []base.Filter{{Op: "or", Value: []base.Filter{{Field: own[0], Op: "blank"}, {Field: own[0], Op: "not_blank"}}}})
		}
		for _, filters := range asked {
			ids := must(e.IDs(ctx, v, base.Query{Object: o.Name, Filters: filters}))(t)
			if len(ids) != listed {
				t.Errorf("%s: of %s %d are given by number and %d listed", v.Name, o.Plural, len(ids), listed)
			}
			for _, id := range ids {
				seen[id] = true
			}
		}
		var there []string
		ok(t, base.Each(ctx, e.DB(), `SELECT id FROM record WHERE object_id = ?`, []any{o.ID}, func(rows *sql.Rows) error {
			var id int64
			err := rows.Scan(&id)
			there = append(there, fmt.Sprint("/o/", o.Name, "/", id))
			return err
		}))
		for some := range slices.Chunk(there, 20) {
			for _, card := range must(e.CardsAt(ctx, v, some, "en"))(t) {
				if card != nil {
					seen[card.ID] = true
					all = append(all, card)
				}
			}
		}
		files, _, err := e.FilesOn(ctx, v, base.Query{Object: o.Name}, base.FilesAsked{})
		ok(t, err)
		for _, f := range files {
			seen[f.Record] = true
		}
		all = append(all, files)
		if group != "" {
			board := must(e.Board(ctx, v, base.Query{Object: o.Name, Fields: fields}, numbers, group, 10))(t)
			for _, g := range board.Groups {
				take(o.Name+" board", g.Records)
			}
			var held []any
			for _, g := range board.Groups {
				held = append(held, g.Value)
			}
			columns := must(e.Columns(ctx, v, base.Query{Object: o.Name, Fields: fields}, numbers, group, []base.Column{{Values: held}}, 10))(t)
			take(o.Name+" board of columns", columns.Groups[0].Records)
			if n := columns.Groups[0].Count; int(n) != listed || len(columns.Rest) != 0 {
				t.Errorf("%s: a column of every %s counts %d, and %d are listed", v.Name, group, n, listed)
			}
			all = append(all, board, columns)
		}
		spans, turns := must(e.Spans(ctx, v, base.Query{Object: o.Name}, own...))(t), must(e.Turns(ctx, v, base.Query{Object: o.Name}, own...))(t)
		for _, s := range spans {
			seen[s.Record] = true
		}
		for _, turn := range turns {
			seen[turn.Record] = true
		}
		all = append(all, spans, turns)
		// As a report: grouped with its figures, by each record it points at, with each object
		// beside it, by its stays in each stage, and the rows behind each.
		report := base.Report{Object: o.Name, Columns: own[:min(len(own), 40)]}
		if group != "" {
			report.Rows = []base.By{{Field: group}}
		}
		for _, n := range numbers[:min(len(numbers), 3)] {
			report.Values = append(report.Values, base.Measure{Fn: "sum", Field: n}, base.Measure{Fn: "max", Field: n})
		}
		reports := []base.Report{report}
		for _, name := range lookups[:min(len(lookups), 2)] {
			groups := must(e.Groups(ctx, v, base.Query{Object: o.Name, Fields: own[:min(len(own), 40)]}, nil, name, 50))(t)
			for _, g := range groups.Groups {
				take(o.Name+" in groups", g.Records)
			}
			all = append(all, groups)
		}
		if o.Kind == "record" && len(o.Views) > 0 {
			for kind, told := range map[string]map[string]any{"list": {"view": o.Views[0].ID, "rows": 50}, "mine": {"object": o.Name}, "watched": {"object": o.Name}, "stream": {"view": o.Views[0].ID}} {
				shown, err := e.RunGadget(ctx, v, kind, told, "en")
				if _, is := err.(*base.Error); is {
					continue // an object he may not read
				}
				ok(t, err)
				all = append(all, shown)
			}
		}
		for _, name := range lookups {
			reports = append(reports, base.Report{Object: o.Name, With: name, Rows: []base.By{{Field: name}}, Columns: []string{name, name + ".id"}})
		}
		for _, r := range o.Related {
			reports = append(reports, base.Report{Object: o.Name, With: r.Object + "." + r.Field, Rows: []base.By{{Field: "id"}}, Columns: []string{"id"}})
		}
		if base.StageOf(o) != nil {
			reports = append(reports, base.Report{Object: o.Name, With: "history", Rows: []base.By{{Field: "history.stage"}}, Values: []base.Measure{{Fn: "avg", Field: "history.days"}}})
		}
		for i, r := range reports {
			answer, err := e.Report(ctx, v, r)
			if refusal, is := err.(*base.Error); is && refusal.Status == 403 {
				continue
			}
			ok(t, err)
			if i == 0 && int(answer.Count) != listed {
				t.Errorf("%s: a report counts %d %s, and %d are listed", v.Name, answer.Count, o.Plural, listed)
			}
			all = append(all, answer)
			take(o.Name+" report", must(e.ReportRows(ctx, v, r, nil, nil, "", 0))(t).Records)
		}
		for _, r := range must(e.List(ctx, v, base.Query{Object: o.Name, Fields: []string{"id"}, Limit: 30}))(t).Records {
			id := r["id"].(int64)
			for _, list := range must(e.Related(ctx, v, o.Name, id, 5))(t) {
				take("related "+list.Object, list.Records)
				all = append(all, list.Count)
			}
			all = append(all, must(e.FilledOn(ctx, v, o.Name, id))(t), must(e.PageOf(ctx, v, id))(t))
			all = append(all, must(e.History(ctx, v, o.Name, id))(t), must(e.Get(ctx, v, o.Name, id, nil))(t), must(e.Path(ctx, v, o.Name, id))(t), must(e.Pending(ctx, v, o.Name, id))(t),
				must(e.Earned(ctx, v, o.Name, id, []base.PointRule{{ID: 1, Name: "Named", Criteria: "NOT(ISBLANK(" + cmp.Or(o.NameField, "id") + "))", Points: 5}}))(t))
		}
		for _, hit := range must(e.Find(ctx, v, "zeb", o.Name, true, 20))(t) {
			seen[hit.ID] = true
			all = append(all, hit)
		}
	}
	for _, hit := range append(must(e.Find(ctx, v, "zebra", "", false, 50))(t), must(e.Find(ctx, v, "zed", "person", false, 50))(t)...) {
		seen[hit.ID] = true
		all = append(all, hit)
	}
	all = append(all, must(e.Found(ctx, v, "zebra", "", false, 50, "en"))(t), must(e.TagNames(ctx, v, ""))(t))
	for _, object := range []string{"account", "lead"} {
		gaps := must(e.Gaps(ctx, v, base.Query{Object: object}, nil, 0, 50))(t)
		take(object+" gaps", gaps.Records)
		all = append(all, gaps)
	}
	for _, r := range must(e.EnrichRuns(ctx, v))(t) {
		run := must(e.EnrichRun(ctx, v, r.ID))(t)
		for _, l := range run.Lines {
			seen[l.Record] = true
		}
		all = append(all, r, run)
	}
	if queue, err := e.WorkQueue(ctx, v, 0, 50); err == nil {
		take("the prospecting queue", queue.People)
		all = append(all, queue, must(e.Prospecting(ctx, v, 0, 0))(t))
	}
	numbered := []string{}
	for n := range 100 {
		numbered = append(numbered, fmt.Sprint("#", n+1))
	}
	mentioned, prose := []string{}, `{"type":"doc","content":[{"type":"paragraph","content":[`
	for n := range 100 {
		mentioned, prose = append(mentioned, fmt.Sprint("record-", n+1)), prose+fmt.Sprintf(`{"type":"mention","attrs":{"record":%d}},`, n+1)
	}
	for _, asked := range [][]string{numbered, mentioned} {
		named := must(e.Names(ctx, v, asked))(t)
		for _, n := range named {
			if id, err := strconv.ParseInt(path.Base(n.Link), 10, 64); err == nil {
				seen[id] = true
			}
		}
		all = append(all, named)
	}
	all = append(all, must(e.WordsFor(ctx, v, "", strings.TrimSuffix(prose, ",")+"]}]}"))(t))
	for _, id := range must(e.RecordsCalled(ctx, v, "zebra"))(t) {
		seen[id] = true
	}
	must(e.DB().ExecContext(ctx, `INSERT OR IGNORE INTO star (user_id, kind, thing) SELECT u.id, 'record', r.id FROM _user u, record r WHERE u.id = ?`, v.ID))(t)
	starred := must(e.StarredRecords(ctx, v))(t)
	for _, one := range starred {
		seen[one.ID] = true
	}
	all = append(all, starred)
	last := 0
	ok(t, e.DB().QueryRowContext(ctx, `SELECT max(id) FROM record`).Scan(&last))
	every := make([]int64, last)
	for i := range every {
		every[i] = int64(i + 1)
	}
	for id := range must(e.Talked(ctx, v, every))(t) {
		seen[id] = true
	}
	take("bin", must(e.List(ctx, v, base.Query{Object: "record", Bin: true, Fields: []string{"name"}}))(t).Records)
	take("the bin's page", must(e.Binned(ctx, v, 0))(t))
	all = append(all, must(e.BinnedActivities(ctx, v))(t))
	said := base.Report{Object: "activity", Rows: []base.By{{Field: "created_by"}}, Across: &base.By{Field: "kind"}, Columns: []string{"subject", "kind", "created_by"}}
	all = append(all, must(e.Report(ctx, v, said))(t), must(e.ReportRows(ctx, v, said, nil, nil, "", 0))(t))
	all = append(all, sweepActivity(t, e, v, seen)...)
	all = append(all, sweepService(t, e, v, seen)...)
	all = append(all, must(e.Approvals(ctx, v))(t), must(e.RunGadget(ctx, v, "stream", nil, "en"))(t), must(e.RunGadget(ctx, v, "starred", nil, "en"))(t))
	raw, _ := json.Marshal(all)
	return seen, string(raw)
}

// The builder never returns a row its hook refuses, in any shape it makes, and the write
// path never changes one.
func TestTheHookIsNeverBypassed(t *testing.T) {
	e := talking(t)
	e.Access = everyone{}
	e.Trait("opportunity", base.Trait{History: true, Spans: []string{"name", "amount", "stage_id"}})
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "opportunity", Label: "Place", Type: "rank"}))(t)
	must(e.MakeObject(ctx, ana, base.ObjectSpec{Label: "Plan"}))(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "plan__c", Label: "Deal", Type: "lookup", Lookup: "opportunity"}))(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Deals", Type: "rollup", Rollup: &base.Rollup{Fn: "count", Object: "opportunity", Lookup: "account_id"}}))(t)

	// Everything of Cy's is a zebra: none of it is Ben's to see.
	acme := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme"}))(t)
	must(e.Create(ctx, ben, "contact", map[string]any{"last_name": "Reyes", "account_id": acme}))(t)
	must(e.Create(ctx, ben, "contact", map[string]any{"last_name": "Nobody's"}))(t)
	mine := must(e.Create(ctx, ben, "opportunity", map[string]any{"name": "Seats", "account_id": acme, "close_date": "2027-01-31", "amount": 100}))(t)
	must(e.Create(ctx, ana, "opportunity", map[string]any{"name": "The team's", "account_id": acme, "close_date": "2027-01-31", "owner_team_id": 1}))(t)
	must(e.Create(ctx, ben, "opportunity_line_item", map[string]any{"name": "Seat", "opportunity_id": mine}))(t)
	secret := map[int64]string{}
	zebra := func(object string, values map[string]any) int64 {
		id := must(e.Create(ctx, cy, object, values))(t)
		secret[id] = object
		return id
	}
	holdings := zebra("account", map[string]any{"name": "Zebra Holdings"})
	zed := zebra("contact", map[string]any{"first_name": "Zed", "last_name": "Zebra", "account_id": holdings, "email": "zed@zebra.example"})
	zebra("contact", map[string]any{"last_name": "Zebra the loose"})
	deal := zebra("opportunity", map[string]any{"name": "Zebra deal", "account_id": acme, "close_date": "2027-01-31", "amount": 7777777, "next_step": "Zebra step"})
	zebra("opportunity_line_item", map[string]any{"name": "Zebra line", "opportunity_id": deal, "quantity": 1, "unit_price": 7777778})
	must(e.AddFile(ctx, cy, "opportunity", deal, "Zebra terms.pdf", strings.NewReader("%PDF-1.7 Zebra")))(t)
	quote := zebra("quote", map[string]any{"name": "Zebra quote", "opportunity_id": deal})
	zebra("quote_line_item", map[string]any{"name": "Zebra quote line", "opportunity_id": deal, "quote_id": quote})
	kase := zebra("case", map[string]any{"subject": "Zebra case", "contact_id": zed})
	// A skill Ben holds, which the zebra case needs: My skills never gives it him.
	kind := must(e.SaveSkillType(ctx, ana, SkillTypeSpec{Name: "Language"}))(t)
	spanish := must(e.SaveSkill(ctx, ana, SkillSpec{Type: kind, Name: "Spanish", People: &[]int64{2}}))(t)
	ok(t, e.SetCaseSkills(ctx, cy, kase, []int64{spanish}))
	must(e.Submit(ctx, cy, kase, Submission{Kind: "note", Body: "Zebra note"}))(t)
	must(e.Submit(ctx, cy, kase, Submission{Kind: "reply", Body: "Zebra reply"}))(t)
	ok(t, e.Tag(ctx, cy, "opportunity", deal, "Zebra tag"))
	binned := zebra("opportunity", map[string]any{"name": "Zebra binned", "close_date": "2027-01-31"})
	ok(t, e.Delete(ctx, cy, "opportunity", binned))
	// And these are everyone's, and point at zebras.
	task := must(e.Create(ctx, cy, "task", map[string]any{"subject": "Call", "who_id": zed, "what_id": deal}))(t)
	plan := must(e.Create(ctx, cy, "plan__c", map[string]any{"name": "Plan", "deal__c": deal}))(t)
	ok(t, e.Viewed(ctx, ben, "opportunity", deal))
	// Its amount is its line's total from here on; the stage is what is changed by hand.
	ok(t, e.Update(ctx, cy, "opportunity", deal, map[string]any{"stage_id": "Qualification"}, nil))

	// Before the fence, the sweep finds every one of them: it would see a leak.
	if seen, text := sweep(t, e, ben); len(seen) < len(secret)+7 || !strings.Contains(text, "Zebra quote line") || !strings.Contains(text, "Zebra terms.pdf") || !strings.Contains(text, "7777778") || !strings.Contains(text, "Zebra tag") {
		t.Fatalf("the sweep is no test: with no fence it found %d records", len(seen))
	}

	e.Access = fence{
		reach: func(v *base.Viewer, o *base.Object, change bool) base.Reach {
			switch {
			case o.Name == "case" || o.Name == "product" && change:
				return base.Reach{}
			case o.Name == "account" || o.Name == "contact":
				return base.Reach{Users: []int64{v.ID}}
			case o.Name == "opportunity":
				return base.Reach{Users: []int64{v.ID}, Teams: v.Teams}
			}
			return base.Reach{All: true}
		},
		no:     map[string]bool{"create campaign": true, "delete account": true},
		fields: map[string]string{"opportunity.amount": "hidden", "opportunity.next_step": "read_only"},
	}
	seen, text := sweep(t, e, ben)
	for id, object := range secret {
		if seen[id] {
			t.Errorf("Ben was given Cy's %s %d", object, id)
		}
		if _, err := e.Get(ctx, ben, object, id, nil); err == nil || err.(*base.Error).Status != 404 {
			t.Errorf("Ben read Cy's %s by its id: %v", object, err)
		}
		if _, err := e.History(ctx, ben, object, id); err == nil {
			t.Errorf("Ben read the history of Cy's %s", object)
		}
		if _, err := e.Path(ctx, ben, object, id); err == nil {
			t.Errorf("Ben read the path of Cy's %s", object)
		}
		if _, err := e.Owing(ctx, ben, object, id, "name"); err == nil {
			t.Errorf("Ben read the rules ahead of Cy's %s", object)
		}
		if _, err := e.Earned(ctx, ben, object, id, nil); err == nil {
			t.Errorf("Ben read what Cy's %s scores", object)
		}
		if e.Sees(ctx, ben, base.Event{Object: object, ID: id}) {
			t.Errorf("Ben would be told when Cy's %s changes", object)
		}
		if err := e.Update(ctx, ben, object, id, map[string]any{"name": "Mine now"}, nil); err == nil || err.(*base.Error).Status != 404 {
			t.Errorf("Ben changed Cy's %s: %v", object, err)
		}
		if err := e.Delete(ctx, ben, object, id); err == nil {
			t.Errorf("Ben deleted Cy's %s", object)
		}
		if _, err := e.Enrich(ctx, ben, object, id, CompanyData{Values: map[string]any{"description": "Mine now"}, Sources: []string{"https://x.example"}}); err == nil {
			t.Errorf("Ben's agent filled Cy's %s", object)
		}
		if _, err := e.StartProspect(ctx, ben, id, ""); err == nil {
			t.Errorf("Ben's agent researched Cy's %s", object)
		}
		if _, err := e.DraftOutreach(ctx, ben, Outreach{Person: id, Skip: "Mine now"}); err == nil {
			t.Errorf("Ben's agent drafted to Cy's %s", object)
		}
		if gaps := must(e.Gaps(ctx, ben, base.Query{Object: "account"}, nil, id, 50))(t); gaps.Count != 0 {
			t.Errorf("Ben was offered Cy's %s by its id: %v", object, gaps.Records)
		}
		if err := e.Bulk(ctx, ben, object, []int64{id}, nil, true); err == nil {
			t.Errorf("Ben deleted Cy's %s in a selection", object)
		}
		if err := e.Bulk(ctx, ben, object, []int64{id, id + 100000}, map[string]any{"name": "x"}, false); err == nil || strings.Contains(strings.ToLower(err.Error()), "zebra") {
			t.Errorf("a selection with Cy's %s in it: %v", object, err)
		}
	}
	for _, word := range []string{"zebra", "7777777", "7777778", `"amount"`} {
		if at := strings.Index(strings.ToLower(text), word); at >= 0 {
			t.Errorf("what Ben was given says %s: ...%s...", word, text[max(0, at-150):min(len(text), at+60)])
		}
	}
	if len(seen) != 9 {
		t.Errorf("Ben sees %d records: his own, his team's and everyone's are 9", len(seen))
	}
	// A record he may read that points at one he may not: the lookup's own value is the
	// record's, and nothing of what it points at comes with it.
	if got := must(e.Get(ctx, ben, "task", task, nil))(t); got["what_id"] != deal || got["what_id.name"] != nil || got["what_id.object"] != nil || got["who_id.name"] != nil {
		t.Errorf("a task about Cy's deal: %v", got)
	}
	if got := must(e.Get(ctx, ben, "plan__c", plan, []string{"deal__c", "deal__c.name", "deal__c.stage_id", "deal__c.account_id.name"}))(t); got["deal__c.name"] != nil || got["deal__c.stage_id"] != nil || got["deal__c.account_id.name"] != nil {
		t.Errorf("a plan for Cy's deal: %v", got)
	}
	// A roll-up is the same for everyone: it counts what is there, not what the reader may see.
	if got := must(e.Get(ctx, ben, "account", acme, []string{"deals__c"}))(t); got["deals__c"] != int64(3) {
		t.Errorf("the count of Acme's deals: %v", got)
	}

	// What he may not do, each refused with its sentence.
	cysQuote := must(e.Create(ctx, cy, "quote", map[string]any{"name": "Zebra quote", "opportunity_id": deal}))(t)
	for what, err := range map[string]error{
		"a hidden field as a filter":    second(e.List(ctx, ben, base.Query{Object: "opportunity", Filters: []base.Filter{{Field: "amount", Op: ">", Value: 1}}})),
		"a hidden field as a sort":      second(e.List(ctx, ben, base.Query{Object: "opportunity", Sort: []string{"-amount"}})),
		"a hidden field as a column":    second(e.List(ctx, ben, base.Query{Object: "opportunity", Fields: []string{"amount"}})),
		"a hidden field through a path": second(e.List(ctx, ben, base.Query{Object: "plan__c", Fields: []string{"deal__c.amount"}})),
		"a hidden field as a sum":       second(e.Totals(ctx, ben, base.Query{Object: "opportunity"}, []string{"amount"}, "")),
		"a hidden field as a group":     second(e.Totals(ctx, ben, base.Query{Object: "opportunity"}, nil, "amount")),
		"a hidden field's past, asked":  second(e.List(ctx, ben, base.Query{Object: "opportunity", Filters: []base.Filter{{Field: "amount", Op: "was", Value: 7777777}}})),
		"a hidden field's spans":        second(e.Spans(ctx, ben, base.Query{Object: "opportunity"}, "amount")),
		"a hidden field's changes":      second(e.Turns(ctx, ben, base.Query{Object: "opportunity"}, "amount")),
		"a hidden deal moved":           e.Rank(ctx, ben, "opportunity", []int64{deal}, base.Beside{After: mine}),
		"a move beside a hidden deal":   e.Rank(ctx, ben, "opportunity", []int64{mine}, base.Beside{After: deal}),
		"a hidden field set":            e.Update(ctx, ben, "opportunity", mine, map[string]any{"amount": 5}, nil),
		"a read-only field set":         e.Update(ctx, ben, "opportunity", mine, map[string]any{"next_step": "Mine"}, nil),
		"a lookup to a hidden record":   e.Update(ctx, ben, "opportunity", mine, map[string]any{"account_id": holdings}, nil),
		"a line on a hidden deal":       second(e.Create(ctx, ben, "opportunity_line_item", map[string]any{"name": "x", "opportunity_id": deal})),
		"an object he may not make":     second(e.Create(ctx, ben, "campaign", map[string]any{"name": "x"})),
		"an object he may not delete":   e.Delete(ctx, ben, "account", acme),
		"a record he may only read":     e.Update(ctx, ben, "product", must(e.Create(ctx, ana, "product", map[string]any{"name": "Seat"}))(t), map[string]any{"name": "x"}, nil),
		"a merge with a hidden record":  e.Merge(ctx, ben, "opportunity", mine, deal, nil),
		"a merge of what he may not delete": func() error {
			other := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme again"}))(t)
			err := e.Merge(ctx, ben, "account", acme, other, nil)
			refused(t, err, 403, "a merge deletes one of the two")
			return err
		}(),
		"a restore of a hidden record": func() error {
			err := e.Restore(ctx, ben, binned)
			refused(t, err, 404, "That isn't in the Recycle Bin.")
			return err
		}(),
		"a view of a hidden record": e.Viewed(ctx, ben, "opportunity", deal),
		"a hidden lead made a contact": func() error {
			err := e.Recast(ctx, ben, "contact", zed, "lead")
			refused(t, err, 404, "There's no such contact.")
			return err
		}(),
		"a hidden record's ties handed on": func() error {
			err := e.Repoint(ctx, ben, "contact", zed, "contact", must(e.Create(ctx, ben, "contact", map[string]any{"last_name": "Mine", "account_id": acme}))(t))
			refused(t, err, 404, "There's no such contact.")
			return err
		}(),
		"a reply on a hidden case":     second(e.Submit(ctx, ben, kase, Submission{Kind: "reply", Body: "Mine now"})),
		"a merge of a hidden case":     e.MergeCase(ctx, ben, kase, mine),
		"a split of a hidden case":     second(e.SplitCase(ctx, ben, kase, Split{Items: []int64{1}})),
		"a hidden case's split undone": second(e.UndoSplit(ctx, ben, kase)),
		"a hidden case's links":        second(e.CustomerLinks(ctx, ben, kase)),
		"a hidden case's ratings":      second(e.Ratings(ctx, ben, kase)),
		"a hidden case's reply resent": e.Resend(ctx, ben, kase, 1),
		"Setup":                        second(e.MakeObject(ctx, ben, base.ObjectSpec{Label: "Mine"})),
		"an approval not asked of him": e.Decide(ctx, ben, 1, true, ""),
		"a hidden quote shared":        second(e.ShareQuote(ctx, ben, cysQuote, func(*base.Viewer) (*Shared, error) { return &Shared{Sheet: []byte("{}")}, nil })),
		"a hidden quote withdrawn":     e.WithdrawQuote(ctx, ben, cysQuote),
		"a hidden quote's life":        second(e.QuoteLife(ctx, ben, cysQuote, func(*base.Viewer) (string, error) { return "", nil })),
		"a hidden case's skills":       second(e.CaseRouting(ctx, ben, kase)),
		"a hidden case's skills set":   e.SetCaseSkills(ctx, ben, kase, nil),
		"a hidden case taken":          e.Take(ctx, ben, "case", kase),
	} {
		if _, is := err.(*base.Error); !is {
			t.Errorf("%s was not refused: %v", what, err)
		}
	}
	// A flow Ben may run by hand starts nothing on a record hidden from him, and says only that it is gone.
	hand := e.switched(t, base.FlowSpec{Name: "By hand", Object: "opportunity", Trigger: "by_hand", RunBy: []string{"sales"}, Steps: []base.Step{{Do: "set", Values: map[string]any{"name": "Mine"}}}})
	if ran := must(e.RunFlow(ctx, ben, hand, []int64{deal}, nil))(t); ran.Started != 0 || fmt.Sprint(ran.Skipped) != fmt.Sprintf("[{%d gone}]", deal) {
		t.Errorf("a hidden record run by hand: %+v", ran)
	}
	e.drain(t)
	// What decides a report's records is read whole or not at all; a figure or a column of a
	// hidden field is left out, and nothing of it is given.
	for what, def := range map[string]base.Report{
		"a grouping": {Object: "opportunity", Rows: []base.By{{Field: "amount"}}},
		"a filter":   {Object: "opportunity", Filters: []base.Filter{{Field: "amount", Op: ">", Value: 1}}},
	} {
		if got := must(e.Report(ctx, ben, def))(t); len(got.Hidden) != 1 || got.Totals != nil || len(got.Rows) != 0 {
			t.Errorf("a report with a hidden field as %s answered %+v", what, got)
		}
		if _, err := e.ReportRows(ctx, ben, def, nil, nil, "", 0); err == nil {
			t.Errorf("the rows of a report with a hidden field as %s were given", what)
		}
	}
	for what, def := range map[string]base.Report{
		"a figure": {Object: "opportunity", Values: []base.Measure{{Fn: "sum", Field: "amount"}}},
		"a column": {Object: "account", With: "opportunity.account_id", Columns: []string{"opportunity.amount"}},
	} {
		if got := must(e.Report(ctx, ben, def))(t); len(got.Unseen) != 1 || len(got.Values) != 0 {
			t.Errorf("a report with a hidden field as %s answered %+v", what, got)
		}
		rows := must(e.ReportRows(ctx, ben, def, nil, nil, "", 0))(t)
		for _, r := range rows.Records {
			for k := range r {
				if strings.Contains(k, "amount") {
					t.Errorf("the rows of a report with a hidden field as %s gave %v", what, r)
				}
			}
		}
	}

	described, _ := json.Marshal(e.For(ben))
	for _, hidden := range []string{`"name":"case"`, `"name":"amount"`} {
		if strings.Contains(string(described), hidden) || !strings.Contains(string(must(json.Marshal(e.For(ana)))(t)), hidden) {
			t.Errorf("Ben's catalog has %s, or Ana's lacks it", hidden)
		}
	}
	// Nothing was changed by any of it.
	if got := must(e.Get(ctx, cy, "opportunity", deal, []string{"name", "account_id"}))(t); got["name"] != "Zebra deal" || got["account_id"] != acme {
		t.Errorf("Cy's deal after all that: %v", got)
	}
}

func second[T any](_ T, err error) error { return err }

func fourth[A, B, C any](_ A, _ B, _ C, err error) error { return err }

// A unique value held by a record in the bin is named only to someone who may read that record.
func TestAUniqueValueInTheBinIsNamedOnlyToItsReaders(t *testing.T) {
	e := start(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Tax Id", Type: "text", Unique: true}))(t)
	secret := must(e.Create(ctx, cy, "account", map[string]any{"name": "Zebra Holdings", "tax_id__c": "77"}))(t)
	ok(t, e.Delete(ctx, ana, "account", secret))
	e.Access = fence{reach: func(v *base.Viewer, o *base.Object, change bool) base.Reach { return base.Reach{Users: []int64{v.ID}} }}
	_, err := e.Create(ctx, ben, "account", map[string]any{"name": "Mine", "tax_id__c": "77"})
	refused(t, err, 400, "Another account already has this Tax Id.")
	_, err = e.Create(ctx, cy, "account", map[string]any{"name": "Again", "tax_id__c": "77"})
	refused(t, err, 400, "Zebra Holdings, which is in the Recycle Bin")
}

// Every way the engine gives out records is in the sweep above, every way it changes one is
// refused there, and the rest neither reads nor writes a record for a viewer. A method added
// later, on Engine or on anything else the package exports, fails here until it is put in a
// list, and so in the sweep or the refusals.
func TestEveryWayInIsSwept(t *testing.T) {
	swept := []string{"NamesFor", "WordsFor", "RecordsCalled", "For", "List", "IDs", "Get", "Sees", "Totals", "Board", "Groups", "Columns", "RunGadget", "Spans", "Turns", "Report", "ReportRows", "Stream", "Talked", "Related", "Find", "Found", "Binned", "BinnedActivities", "History", "Path", "Owing", "Earned", "Readers", "Audiences", "Names", "StarredRecords",
		"Timeline", "TimelineOf", "Tasks", "Calendar", "Attendees", "Bell", "Rang", "Unread", "Followers", "Files", "FilesOn", "File", "Small", "Tags", "TagNames", "Approvals", "Pending",
		"CaseConversation", "Clocks", "ClocksAt", "CaseViews", "CaseQueue", "NextCase", "Macros", "ApplyMacro", "ArticleVersions", "SearchArticles", "InsertArticle", "Suspended", "CustomerLinks", "Ratings",
		"ConnectionsOf", "ContactOffers", "Draft", "EmailTemplates", "Sequences", "SequencePeople", "Enrolments", "FreeTimes", "BookingPages", "BookingOf",
		"SameAs", "SameCheck", "SameQueue", "SamePair", "SamePlan", "SameMerges", "SameFigures", "CardsAt", "QuoteLife", "Gaps", "CaseRouting", "CaseTeams", "EnrichRuns", "EnrichRun", "FilledOn", "PageOf", "ItemPage", "IsRecord", "WorkQueue", "Prospecting", "Playbook", "MyRules", "Unfiled"}
	refused := []string{"Create", "Update", "Delete", "Restore", "Merge", "Bulk", "Rank", "Viewed", "Recast", "Repoint", "MakeObject", "MakeField", "ChangeField", "RemoveField",
		"RestoreField", "ChangeObject", "RemoveObject", "RestoreObject", "SaveView", "DeleteView", "SaveRule", "RemoveRule",
		"LogActivity", "WriteNote", "ChangeActivity", "DeleteActivity", "RestoreActivity", "CompleteTask", "Undo", "Invite", "Read", "AddFile", "DraftFile", "StartUpload", "Upload", "AddPiece", "DropUpload", "React", "Follow", "RemoveFile", "Tag", "Untag", "Decide",
		"Submit", "MergeCase", "SplitCase", "UndoSplit", "SaveMacro", "RemoveMacro", "Publish", "Unpublish", "Release", "Discard", "CameFromTheWeb", "Resend",
		"Connect", "Connected", "Disconnect", "RetrySlice", "AnswerOffer", "SendEmail", "CancelSend", "MarkPrivate", "StopLogging", "SaveToRecord", "SaveTemplate", "RemoveTemplate",
		"SaveSequence", "Enrol", "StopEnrolment", "SaveBookingPage", "RemoveBookingPage", "MoveBookingAs", "CancelBookingAs", "ZoomLink", "Notify", "AskForMail", "SameMerge", "SameUndo", "SameApart", "ShareQuote", "WithdrawQuote", "Enrich",
		"SetCaseSkills", "Take", "UndoFilled", "UndoLine", "UndoRun", "TakeMatch", "RejectMatch", "StartProspect", "DraftOutreach", "ChangeOutreach", "SendOutreach", "DiscardOutreach", "SavePlaybook", "RunFlow",
		"SetMyRules", "KeepStrangers", "ConnectByPassword", "WriteAs", "WriteAsNoMore", "WriteFirst", "MailFile", "SendAgain", "ForgetReminder", "DecideUnfiled", "NotSales", "AnswerZoom", "ConfirmGuest", "Upsert"}
	// Atomic only joins writes refused above into one; Tally and CheckRules are a job's own work, for nobody,
	// and Tallied only names a tally the writes keep up;
	// Submitted, Tick, WorkFor and WorkOn start and do the flows' and jobs' own work, which answers no viewer;
	// Addressed only makes the paths in a reply's words whole; AnswersByMail only says whether a real mailbox is connected;
	// Sends reads the company's working hours and VisitorZone names a zone, neither a record;
	// SampleIn says which run brought the sample data, if it is in; Skills names the kinds of
	// skill and their skills, no record, and who holds each only to an Admin (TestRouting);
	// FlowsToRun names flows the viewer may start by hand, and no record; Address only makes a path whole;
	// Disk is how large the disk is, and Fetch asks an address outside, for the app's own work;
	// NextDue says when a job falls due, and nothing of it;
	// ZoomHost says what Zoom does for the person asking, no record; whom a saved thing is shared with, which
	// is whose and who changes it, is no record either (TestWhoOpensChangesAndStarsWhatIsShared), nor is what
	// a report or a gadget asks for: a record it is told is read as the person. The devices somebody is told
	// on are their own, and what is told there is the app's to say (TestADevicesLife).
	neither := []string{"Devices", "SaveDevice", "RemoveDevice", "EndDevices", "PushKey", "Pushes", "Push", "TryPush", "TakeBack", "Disk", "Fetch",
		"Stop", "NextDue", "Offers", "Joins", "Rights", "Arrives", "ShutOut", "ThingPage", "Things", "ThingsCalled", "Thing", "Changing", "Giving", "Share", "Give", "Star", "Starred", "NameShares",
		"ViewColumns", "KeepColumns", "ReportKind", "ReportKinds", "GadgetKinds", "Gadget", "Asks", "Told", "ZoomHost", "Address", "Sends", "VisitorZone", "SampleIn", "SampleState", "AskAdmins",
		"Letters", "Skills", "Fills", "FlowsToRun", "UnreadApart", "NoticeChoices", "CanMail", "Mails", "Catalog", "Before", "Handle", "Queue", "Work", "Reconcile", "Atomic", "Tally", "Tallied",
		"CheckRules", "Today", "DB", "LearnNow", "Submitted", "Tick", "WorkFor", "Addressed", "AnswersByMail", "SetKey", "Sealing", "WorkOn", "Seller", "TaxRate", "Hides", "FindServers", "Passwords",
		"LinkedApps", "LinkedApp", "LinkedTo", "AskLinked", "Emoji", "EmojiFile", "AddEmoji", "RemoveEmoji", "MayAddEmoji", "Face", "PeopleAt", "LlocalIDs"}
	// What an app and its parts register before the engine takes a request, and what they registered.
	registers := []string{"Standing", "Falls", "Checks", "Writes", "WritersHear", "Moved", "Remarks", "UndoneWhole", "UndoesWhole", "TriesItself", "Sheet", "SetupTables", "KeepsPlaces", "Unowned", "After", "Alike",
		"Answers", "Approved", "Beginning", "ByMail", "BellLine", "Coming", "Condition", "ConnectAgain", "Deleting", "Demo", "Earning", "Fact", "HoursUse", "ReadyFlow", "Renaming", "Joined",
		"JobWords", "Landing", "Loading", "Making", "Noticed", "Notices", "Queries", "Repeat", "Many", "Roads", "Scope", "Scopes", "Sending", "SetupParts", "Signal", "Start", "Step", "Systems",
		"OwnDomain", "Talk", "Telling", "Trait", "Trigger", "Undone", "Unit", "Untold", "Vendor", "VendorHost", "VendorName", "Wording", "Words", "Register", "CompanyPart", "Define", "Saves",
		"SharedWith", "Reports", "Gadgets", "Keyed", "KeptTo", "Owns", "SharedMail", "Apart", "AtOnce", "Filed", "FlowsKeptTo", "FlowsList", "Gathers", "Guard", "NoticeSays", "Naming", "Payload",
		"Spelled", "Spoken", "Tells", "Watching", "KeptToList", "Bonds", "Introduces", "ReadyOn", "Unsaid", "StartsOn", "PeopleFound", "RightsBy", "ScopeForAll", "EmojiBy", "Pages", "OnCardNews",
		"ShowsCards", "NoticeTold"}
	// What is linked to a record in another app, held to what that app says the person may read there, and what a linked
	// app is answered and tells: driven for who sees what in the foundation (TestWhoSeesWhatIsLinked, TestAnAppThatShowsARecordHearsOfIt, TestANoticeRingsOnce), and here for a case (TestWhatACaseTellsOfItsIssues).
	linked := []string{"BoundTo", "Readable", "Introduce", "FindThere", "ReadThere", "Bind", "TakeBond", "Part", "Sight", "MayPass", "HearBond", "BindMade", "AskBound",
		"CardsThere", "ActThere", "Watch", "WatchThere", "HearCards", "PeopleOn", "PeopleThere", "KnownAs", "SayThere", "NoticeReadThere", "CarriedBy", "Carry",
		"Escalating", "Escalate", "LinkCase", "EscalatesTo", "IssuesLike"}
	// What the engine gives the parts built on it, never a request: each takes the viewer its caller has already read
	// the record for, answers within a write, or says what a statement is.
	parts := []string{"NextDueSQL", "Arriving", "AsRead", "SaidTo", "BeginFrom", "BellLines", "BellPageSQL", "BellSQL", "BoxFailed", "BoxOf", "Call", "Called", "ChangeAs", "Compile", "Conn", "Connections", "DoStep", "DropFiles", "DropStaging", "Exists", "FileRow", "FindSQL", "HasMailbox", "Hears", "HearsSQL", "HoldingsSQL", "In", "ItemsSQL", "JobBox", "JobKinds", "KeepArrived", "KeepFile", "KeyFor", "ListIn", "ListSQL", "Load", "LoadRun", "LoadSame", "MayChange", "Mentioned", "MergeParts", "Might", "NextSQL", "NoticeWords", "OnRecord", "OpenBox", "OpenFile", "OnRow", "OwnHost", "Params", "PastSQL", "Post", "Prepare", "Provider", "PullJob", "Puller", "Quiet", "ReadNew", "Ready", "ReadySystems", "ReportSQL", "RollupSQL", "RowSQL", "RunOf", "RunsOf", "SameBy", "Scoped", "Seal", "Select", "Sliced", "StageFile", "Staging", "Stamp", "StoredRow", "TallySQL", "Tonight", "TotalsSQL", "TrimBell", "TrimRuns", "Unseal", "Unstage", "ValueAt", "WaitOr", "Write", "ZoneOf", "ToDos", "Vendors", "FilesSQL", "KeyPattern", "Reader", "RichFor", "InWords"}
	// An Admin's alone: each is refused everyone else, in TestSetupIsAnAdmins.
	admins := []string{"Settings", "SetObjectAccess", "SetFieldAccess", "SetTeamObjects", "HandOn", "Holdings", "Audit", "AuditEach", "AuditParts", "SavePipeline", "Erase", "Erasing", "Storage",
		"Removed", "CheckFormula", "Sample", "TryRule", "SaveSections", "Company", "SetCompany", "LearnZone", "Conversion", "ChangeType",
		"Flows", "Flow", "FlowsWithout", "SaveFlow", "SwitchFlow", "RemoveFlow", "TryFlow", "Runs", "Run", "RunLines", "FlowLog", "FlowAddress", "RetryRun", "Webhooks", "SaveWebhook", "RemoveWebhook", "SetCallHeaders", "FlowIn", "FlowOut", "LabelFlow",
		"Deliveries", "ResendDelivery", "StartWebhook", "SendChanges", "Inbounds", "SaveInbound", "NewInboundAddress", "RemoveInbound", "InboundLog", "TryInbound", "Keys", "MakeKey", "RevokeKey", "WorkState", "RunNow", "GaveUp", "RetryJob", "Spread", "Templates",
		"SLAPolicies", "SaveSLAPolicy", "RemoveSLAPolicy", "Holidays", "SaveHoliday", "RemoveHoliday", "Mailboxes", "SaveMailbox",
		"Schedules", "SaveSchedule", "MakeDefault", "RemoveSchedule", "SetTeamHours",
		"StartImport", "AddImportPiece", "Imports", "ForgetImport", "ImportMapping", "SaveImportMapping", "KeepOn", "LoadImport", "ImportReport", "CheckImport", "ImportRefused", "PreviewImportMapping", "RetryImportRow", "ImportOwned", "ImportRows", "ImportEmptyLinks", "SetImportSource",
		"UndoImport", "UndoLeaves", "LookAgain", "Export", "ExportPortion", "ExportWhole", "KeptFrom", "TryImport", "StopImport", "ReadDays", "LoadSample", "RemoveSample", "TakeOutSample", "StartPull", "PullAgain", "GoOn", "PeopleListed", "FinishImport", "Matches", "DecideMatch", "HandWaiting", "KeepDrafts", "KeptMapping", "ReadThere", "KeepRebuilt", "UndoRebuild",
		"Apps", "SaveApp", "SetMailSettings", "Practice", "Arrive", "TestApp", "SlackChannels", "SlackReading", "TieSlack", "SlackAlerts", "TeamsChannels", "SaveTeamsChannel", "RemoveTeamsChannel", "TestTeamsChannel", "ZoomHosts", "LinkZoomHost", "AllowLetters", "StopLetters",
		"SameRules", "SaveSameRule", "RemoveSameRule", "SetLogo", "Routing", "SaveSkillType", "SaveSkill", "SetPersonRouting", "SaveRoutingRule", "RemoveRoutingRule", "DecidePlaybook", "Rules", "SetRules", "LeaveOut", "MailState", "RetryMail", "AllowPasswords", "TakeReady", "TestMail", "ToolsThere", "LinkSample"}
	// A stranger's, by a link they were sent or on the help center: each reads only what a
	// customer may, and each is driven the hostile way in the main package's tests
	// (TestAStrangerGetsOnlyTheirOwnRequest, TestTheHelpCenter, TestMailThatIsNotWhatItSeems,
	// TestNoMailIsPromisedThatWontCome for the receipt of the case a form just made,
	// TestAQuotesLinkShowsOnlyThatQuote for a quote's page). Heard is
	// Slack's, driven the hostile way in TestSlackIsHeardOnlyWhenSigned. Receive is an outside
	// sender's at an address that takes data in, and Holder a machine's key: both driven the
	// hostile way in TestOutsideSystemsGetOnlyWhatTheyAreGiven.
	strangers := []string{"RequestPage", "RequestReply", "RatingPage", "Rate", "HelpCenter", "HelpSearch", "HelpArticleBySlug", "Helpful", "Receipt",
		"BookingView", "Book", "BookingByToken", "MoveBooking", "CancelBooking", "Unsubscribe", "Unsubscriber", "Heard", "QuoteFor", "QuoteSeen", "AnswerQuote", "AskAboutQuote", "Receive", "Holder"}
	// What else the package gives out, none of which reads or writes a record.
	plain := []string{"Register", "Open", "Pinned", "Holding", "Bytes", "Error.In", "Value.UnmarshalJSON", "Prose.UnmarshalJSON",
		"formulas.Label", "formulas.CurrencyDigits", "formulas.Fields",
		"StandIn.Deliver", "StandIn.Sent", "standInBox.Fetch", "standInBox.Send", "Carried", "pulled.File", "pulled.SetupRows", "waiting.Error", "status.Error", "keyRefused.Error", "keyRefused.Unwrap",
		"StandIn.Arrived", "StandIn.Schedule", "StandIn.Events", "standInBox.Start", "standInBox.Window", "standInBox.Raw", "rateLimited.Error", "guarded.RoundTrip", "standing.RoundTrip", "outward.RoundTrip", "Outward", "standing.CloseIdleConnections",
		"gmail.Start", "gmail.Fetch", "gmail.Window", "gmail.Send", "gmail.Raw", "outlook.Start", "outlook.Fetch", "outlook.Window", "outlook.Send", "outlook.Raw", "imapBox.Start", "imapBox.Fetch", "imapBox.Window", "imapBox.Send", "imapBox.Raw", "imapBox.Files", "crowded.Error", "Box.Again", "ParseAddress", "ParseAddresses", "refusal.Error", "shut.Error", "reached.String", "partReader.Read", "limited.Read", "limited.Write", "secured.Start", "byLogin.Start", "byLogin.Next",
		"googleCalendar.Changes", "googleCalendar.Busy", "googleCalendar.Put", "googleCalendar.Cancel", "outlookCalendar.Changes", "outlookCalendar.Busy", "outlookCalendar.Put", "outlookCalendar.Cancel",
		"standInCalendar.Changes", "standInCalendar.Busy", "standInCalendar.Put", "standInCalendar.Cancel", "untilQuote.Read", "wrapped.Write", "sparing.Write", "SentenceCase", "Pipeline.Needs", "FreeMail",
		"Step.MarshalJSON", "Step.UnmarshalJSON", "Standing.ToAll", "Asking.Say", "Asking.Tell", "Asking.Like", "Answer.Row", "Answer.Of", "Behind", "Point", "UsualOf", "Detail.MarshalJSON", "Detail.UnmarshalJSON",
		"Error.Error", "FieldError.String", "Message.Header", "Message.Automatic", "RateLimited.Error", "Wait.Error", "Answered.Error", "FieldError.In", "Company.MarshalJSON", "CompanySettings.MarshalJSON", "CompanySettings.UnmarshalJSON", "term.String", "fact.String", "Reader.Moment"}
	for _, name := range strings.Fields(`Str Num Table Handle Refusing RefusingOn Wrong WrongAs Each Ident Ints ExportObject ActivityObject OnName Inline Sound FlowViewer NullID PlainWords CheckTold Listed ManagerOf
		Norm Singular PlainName SourceObject Ignore Count FirstProblem TextOf Moment Clip Unstage PublicAddress StageOf PathSQL Optional WholeNum Counted Bounded LocalDay Normal NormalPhone NormalDomain NormalName
		Cut HTMLText Written MailRef MessageID ProviderSaid OnlyAdmin HandOnSQL Unchanged Nullable RefKey Shown Same Roles TurnedDown CmpErr OpenHoursOf Untelling AllWrong FlowNews.Line Abroad ClipTo BrowserOf`) {
		plain = append(plain, name)
	}
	// Types a part holds only inside a write, a step, a pull or a statement already made for a viewer, and the
	// catalog's own; a system people move from has a Puller's five.
	given := []string{"questions", "Row", "Trying", "Work", "hosted", "stageValue", "changedField", "Checking", "Doing", "Pulling", "Select", "Catalog", "Object", "Field", "Change", "Viewer", "Reach", "Rules", "OpenHours", "facts", "thing", "group", "choice", "hubspot", "salesforce", "zendesk"}
	engine := reflect.TypeOf(&Engine{})
	for i := range engine.NumMethod() {
		if name := engine.Method(i).Name; !slices.Contains(swept, name) && !slices.Contains(refused, name) && !slices.Contains(neither, name) && !slices.Contains(registers, name) && !slices.Contains(parts, name) && !slices.Contains(admins, name) && !slices.Contains(strangers, name) && !slices.Contains(linked, name) {
			t.Errorf("Engine.%s is in no list here: if it reads records for a viewer, sweep it; if it writes, refuse it", name)
		}
	}
	// Every other function and method the package exports, on any type: a way in need not be
	// a method of Engine.
	files, _ := filepath.Glob("*.go")
	shared, _ := filepath.Glob("../base/engine/*.go")
	for _, file := range append(files, shared...) {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range parsed.Decls {
			fn, is := d.(*ast.FuncDecl)
			if !is || !fn.Name.IsExported() {
				continue
			}
			name := fn.Name.Name
			if fn.Recv != nil {
				recv := fn.Recv.List[0].Type
				if star, is := recv.(*ast.StarExpr); is {
					recv = star.X
				}
				if of := recv.(*ast.Ident).Name; of == "Engine" || slices.Contains(given, of) {
					continue
				}
				name = recv.(*ast.Ident).Name + "." + name
			}
			if !slices.Contains(plain, name) {
				t.Errorf("%s (%s) is in no list here: if it reads or writes records, it is a method of Engine's in the sweep or the refusals", name, file)
			}
		}
	}
}

// Nothing a request names reaches SQL but through the catalog: a name that is no field, a
// way to compare that is none, words, a page's start and a custom thing's name are each
// refused with a sentence or bound as a value, never run, and nothing names a table or a
// column the catalog does not give.
func TestNothingSentIsRunAsSQL(t *testing.T) {
	e := start(t)
	acme := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme"}))(t)
	hostile := []string{`name" OR 1=1 --`, `name; DROP TABLE record`, `"record"."id"`, `owner_id.llocal_id`, `sqlite_schema.sql`, `id) OR (1=1`,
		`created_by.email.name`, `account_id.name`, `name__c`, `*`, ``, `.`, `owner_id..name`}
	for _, bad := range hostile {
		for what, err := range map[string]error{
			"a field":  second(e.List(ctx, ben, base.Query{Object: "account", Fields: []string{bad}})),
			"a filter": second(e.List(ctx, ben, base.Query{Object: "account", Filters: []base.Filter{{Field: bad, Op: "=", Value: "x"}}})),
			"a sort":   second(e.List(ctx, ben, base.Query{Object: "account", Sort: []string{"-" + bad}})),
			"a sum":    second(e.Totals(ctx, ben, base.Query{Object: "account"}, []string{bad}, "")),
			"a group":  second(e.Totals(ctx, ben, base.Query{Object: "account"}, nil, bad)),
			"a value":  e.Update(ctx, ben, "account", acme, map[string]any{bad: "x"}, nil),
		} {
			if _, refused := err.(*base.Error); !refused && (bad != "" || what != "a group") {
				t.Errorf("%s of %q was not refused with a sentence: %v", what, bad, err)
			}
		}
	}
	for _, op := range []string{"= 1 OR 1=1 --", "IS", "LIKE", "MATCH", "glob"} {
		refused(t, second(e.List(ctx, ben, base.Query{Object: "account", Filters: []base.Filter{{Field: "name", Op: op, Value: "x"}}})), 400, "is not a way to filter")
	}
	for _, object := range []string{"sqlite_schema", "_user", "record\"", "job", "stage"} {
		if _, err := e.List(ctx, ben, base.Query{Object: object}); err == nil && object != "stage" {
			t.Errorf("the object %q was listed", object)
		}
	}
	// Values, words and a page's start are values: they match what they say, and run nothing.
	for _, words := range []string{`" OR name:*`, `acme" NOT "x`, `NEAR(a b)`, `*`, `'); DROP TABLE search; --`} {
		must(e.List(ctx, ben, base.Query{Object: "account", Words: words}))(t)
		must(e.Find(ctx, ben, words, "", false, 20))(t)
		must(e.Find(ctx, ben, words, "account", true, 20))(t)
	}
	if page := must(e.List(ctx, ben, base.Query{Object: "account", Filters: []base.Filter{{Field: "name", Op: "=", Value: "x' OR '1'='1"}, {Field: "name", Op: "contains", Value: "%"}}}))(t); len(page.Records) != 0 {
		t.Errorf("a value was read as SQL: %v", page.Records)
	}
	must(e.List(ctx, ben, base.Query{Object: "account", After: "WyIxJyBPUiAxPTEiLDFd"}))(t)
	refused(t, second(e.List(ctx, ben, base.Query{Object: "account", After: "WyIxJyBPUiAxPTEiXQ"})), 400, "no longer there")
	// A custom thing's name is letters, digits and single underscores, ending __c.
	for _, name := range []string{`x"; DROP TABLE record; --`, "record", "sqlite_master", "a__b", "_user"} {
		if o, err := e.MakeObject(ctx, ana, base.ObjectSpec{Name: name, Label: "Thing " + name}); err == nil && !base.CustomName.MatchString(o.Table) {
			t.Errorf("an object named %q has the table %q", name, o.Table)
		}
		if f, err := e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Name: name, Label: "Field " + name, Type: "text"}); err == nil && !base.CustomName.MatchString(f.Column) {
			t.Errorf("a field named %q has the column %q", name, f.Column)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM sqlite_schema WHERE name IN ('record', 'search', 'account')`); n != 3 {
		t.Error("a table is gone")
	}
}
