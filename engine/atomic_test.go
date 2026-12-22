package engine

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

// Several writes are one: all of them, or none; a refusal inside undoes only itself.
func TestAtomicWrites(t *testing.T) {
	e := start(t)
	var acme, lone int64
	err := e.Atomic(ctx, ben, func(ctx context.Context, tx *sql.Tx) error {
		var err error
		if acme, err = e.Create(ctx, ben, "account", map[string]any{"name": "Acme"}); err != nil {
			return err
		}
		if _, err := e.Create(ctx, ben, "opportunity", map[string]any{"name": "No date", "account_id": acme}); err == nil {
			t.Error("an opportunity with no close date was made")
		}
		lone, err = e.Create(ctx, ben, "opportunity", map[string]any{"name": "Seats", "account_id": acme, "close_date": "2027-01-31"})
		return err
	})
	ok(t, err)
	if n := e.count(t, `SELECT count(*) FROM record WHERE object_id = 8`); n != 1 || lone == 0 {
		t.Errorf("%d opportunities after one refused and one made", n)
	}
	err = e.Atomic(ctx, ben, func(ctx context.Context, tx *sql.Tx) error {
		if _, err := e.Create(ctx, ben, "account", map[string]any{"name": "Never"}); err != nil {
			return err
		}
		return base.Refuse(400, "Changed my mind.")
	})
	refused(t, err, 400, "Changed my mind.")
	if n := e.count(t, `SELECT count(*) FROM record WHERE name = 'Never'`); n != 0 {
		t.Error("a write was kept from a transaction that failed")
	}
}

// A lead becomes a contact in its own row; a lead converted into a contact already here
// hands it what hung on it.
func TestRecastAndRepoint(t *testing.T) {
	e := start(t)
	acme := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme"}))(t)
	lead := must(e.Create(ctx, ben, "lead", map[string]any{"last_name": "Reyes", "company": "Acme"}))(t)
	task := must(e.Create(ctx, ben, "task", map[string]any{"subject": "Call", "who_id": lead}))(t)
	ok(t, e.Recast(ctx, ben, "lead", lead, "contact"))
	ok(t, e.Update(ctx, ben, "contact", lead, map[string]any{"account_id": acme}, nil))
	if got := must(e.Get(ctx, ben, "contact", lead, []string{"account_id", "last_name"}))(t); got["account_id"] != acme {
		t.Errorf("the contact: %v", got)
	}
	refused(t, e.Recast(ctx, ben, "contact", lead, "account"), 400, "can't become")
	refused(t, e.Recast(ctx, ben, "lead", lead, "contact"), 404, "There's no such lead.")

	again := must(e.Create(ctx, ben, "lead", map[string]any{"last_name": "Reyes", "company": "Acme"}))(t)
	ok(t, e.Update(ctx, ben, "task", task, map[string]any{"who_id": again}, nil))
	ok(t, e.Repoint(ctx, ben, "lead", again, "contact", lead))
	if got := must(e.Get(ctx, ben, "task", task, []string{"who_id"}))(t); got["who_id"] != lead {
		t.Errorf("the task stayed with the lead: %v", got)
	}
	if n := e.count(t, `SELECT count(*) FROM field_history WHERE event = 'converted' AND record_id IN (?, ?)`, lead, again); n != 2 {
		t.Errorf("%d lines of history say converted", n)
	}
}

// A second pipeline with its own stages, what each asks for, and the fields it shows; a
// stage records are in is switched off, not deleted.
func TestAPipelineIsSaved(t *testing.T) {
	e := start(t)
	ten := int64(10)
	id := must(e.SavePipeline(ctx, ana, base.PipelineSpec{Object: "opportunity", Name: "Renewals", Fields: []string{"name", "amount", "close_date"}, Stages: []base.StageSpec{
		{Name: "Due", Category: "open", Probability: &ten, Forecast: "pipeline", Needs: []base.Need{{Field: "next_step", Blocking: true}}},
		{Name: "Renewed", Category: "won"}, {Name: "Lapsed", Category: "lost", Needs: []base.Need{{Field: "closed_reason", Blocking: true}}}}}))(t)
	var p *base.Pipeline
	for _, x := range e.Catalog().Pipelines {
		if x.ID == id {
			p = x
		}
	}
	if p == nil || len(p.Stages) != 3 || len(p.Stages[0].Needs) != 1 || p.Stages[0].Needs[0].Field != "next_step" || len(p.Fields) != 3 {
		t.Fatalf("the pipeline: %+v", p)
	}
	deal := must(e.Create(ctx, ana, "opportunity", map[string]any{"name": "Renewal", "close_date": "2027-01-31", "stage_id": p.Stages[0].ID}))(t)
	_, err := e.SavePipeline(ctx, ana, base.PipelineSpec{ID: id, Object: "opportunity", Name: "Renewals", Stages: []base.StageSpec{{ID: p.Stages[1].ID, Name: "Renewed", Category: "won"}}})
	refused(t, err, 400, "switch that stage off instead")
	ok(t, e.Delete(ctx, ana, "opportunity", deal))
	_, err = e.SavePipeline(ctx, ana, base.PipelineSpec{Object: "opportunity", Name: "Renewals", Stages: []base.StageSpec{{Name: "x", Category: "open"}}})
	refused(t, err, 400, "already have a pipeline called Renewals")
}

// Days in each stage come from the stage's history alone.
func TestAPath(t *testing.T) {
	e := start(t)
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	e.Now = func() time.Time { return at }
	deal := must(e.Create(ctx, ben, "opportunity", map[string]any{"name": "Seats", "close_date": "2027-01-31"}))(t)
	at = at.AddDate(0, 0, 3)
	ok(t, e.Update(ctx, ben, "opportunity", deal, map[string]any{"stage_id": "Needs Analysis"}, nil))
	at = at.AddDate(0, 0, 2)
	ok(t, e.Update(ctx, ben, "opportunity", deal, map[string]any{"stage_id": "Negotiation/Review"}, nil))
	at = at.Add(36 * time.Hour)
	path := must(e.Path(ctx, ben, "opportunity", deal))(t)
	if len(path) != 3 || path[0].Days != 3 || path[1].Days != 2 || path[2].Days != 1.5 || path[2].To != "" || path[0].Stage == path[1].Stage {
		t.Errorf("the path: %+v", path)
	}
}

// A score is the points its rules earn, kept by slices, and what earned it is told as the
// reader may be told it.
func TestATally(t *testing.T) {
	e := start(t)
	hot := must(e.Create(ctx, ben, "lead", map[string]any{"last_name": "Hot", "rating": "Hot", "industry": "Retail"}))(t)
	cold := must(e.Create(ctx, ben, "lead", map[string]any{"last_name": "Cold"}))(t)
	campaign := must(e.Create(ctx, ana, "campaign", map[string]any{"name": "Webinar"}))(t)
	must(e.DB().Exec(`INSERT INTO campaign_member_status (campaign_id, value, is_default) VALUES (?, 'Sent', 1)`, campaign))(t)
	must(e.Create(ctx, ana, "campaign_member", map[string]any{"campaign_id": campaign, "person_id": hot, "status": "Sent"}))(t)
	rules := []base.PointRule{{ID: 1, Name: "Hot", Criteria: `ISPICKVAL(rating, "Hot")`, Points: 30}, {ID: 2, Name: "Retail", Criteria: `ISPICKVAL(industry, "Retail")`, Points: 10},
		{ID: 3, Name: "Joined", Each: "campaign_member.person_id", Points: 5}}
	last, done, err := e.Tally(ctx, "person", "score", rules, 0, time.Now().Add(time.Second))
	ok(t, err)
	if !done || last != cold {
		t.Errorf("the tally reached %d, done %v", last, done)
	}
	if got := must(e.Get(ctx, ben, "lead", hot, []string{"score"}))(t); got["score"] != int64(45) {
		t.Errorf("the hot lead scores %v", got)
	}
	e.Access = fence{reach: func(*base.Viewer, *base.Object, bool) base.Reach { return base.Reach{All: true} }, fields: map[string]string{"person.industry": "hidden"}}
	if earned := must(e.Earned(ctx, ben, "lead", hot, rules))(t); len(earned) != 2 || earned[1] != 30 || earned[3] != 5 {
		t.Errorf("what earned it, told to someone the industry is hidden from: %v", earned)
	}
	refused(t, e.CheckRules("person", []base.PointRule{{Name: "Odd", Criteria: "nothing__c > 1"}}), 400, "Odd")
	refused(t, e.CheckRules("person", []base.PointRule{{Name: "Odd", Each: "sqlite_schema.name"}}), 400, "nothing called")
}

// A pipeline's change is kept as it was and as it is: each stage's chance and what it needs,
// so the audit can say "Due's chance 10% → 20%" and "Next step required from Due".
func TestAPipelineChangeKeepsWhatItWas(t *testing.T) {
	e := start(t)
	ten, twenty := int64(10), int64(20)
	id := must(e.SavePipeline(ctx, ana, base.PipelineSpec{Object: "opportunity", Name: "Renewals", Stages: []base.StageSpec{{Name: "Due", Category: "open", Probability: &ten}, {Name: "Renewed", Category: "won"}}}))(t)
	ok(t, second(e.SavePipeline(ctx, ana, base.PipelineSpec{ID: id, Object: "opportunity", Name: "Renewals", Stages: []base.StageSpec{{Name: "Due", Category: "open", Probability: &twenty, Needs: []base.Need{{Field: "next_step", Blocking: true}}}, {Name: "Renewed", Category: "won"}}})))
	var detail string
	if err := e.DB().QueryRow(`SELECT detail FROM setup_audit WHERE area = 'pipeline' AND operation = 'changed' ORDER BY id DESC LIMIT 1`).Scan(&detail); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(detail, `"was":{"name":"Renewals","is_active":true,"stages":[{"name":"Due","probability":10`) || !strings.Contains(detail, `"probability":20,"category":"open","is_active":true,"needs":["next_step"]`) {
		t.Errorf("the audit keeps %s", detail)
	}
}

// A new object starts with Admin and Manager able to delete its records, Sales and Support
// able to see, make and change them, and Viewer able to see them.
func TestANewObjectStartsWithRightsByRole(t *testing.T) {
	e := start(t)
	o := must(e.MakeObject(ctx, ana, base.ObjectSpec{Label: "Site visit"}))(t)
	got := map[string]string{}
	rows, err := e.DB().Query(`SELECT role, can_read || can_create || can_edit || can_delete FROM object_access WHERE object_id = ?`, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var role, can string
		if err := rows.Scan(&role, &can); err != nil {
			t.Fatal(err)
		}
		got[role] = can
	}
	if want := map[string]string{"manager": "1111", "sales": "1110", "support": "1110", "viewer": "1000"}; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("a new object's rights: %v", got)
	}
}

// A custom object's own fields stand in its standard lists, in the order they were made.
func TestACustomObjectsFieldsAreInItsLists(t *testing.T) {
	e := start(t)
	o := must(e.MakeObject(ctx, ana, base.ObjectSpec{Label: "Site visit"}))(t)
	date := must(e.MakeField(ctx, ana, base.FieldSpec{Object: o.Name, Label: "Visited on", Type: "date"}))(t)
	notes := must(e.MakeField(ctx, ana, base.FieldSpec{Object: o.Name, Label: "Notes", Type: "long_text"}))(t)
	var columns string
	if err := e.DB().QueryRow(`SELECT group_concat(columns, ' ') FROM _list_view WHERE object_id = ? AND is_standard = 1`, o.ID).Scan(&columns); err != nil {
		t.Fatal(err)
	}
	name, owner := e.Catalog().ByName[o.Name].Field("name").ID, e.Catalog().ByName["record"].Field("owner_id").ID
	one := fmt.Sprintf("[%d,%d,%d,%d]", name, owner, date.ID, notes.ID)
	if strings.ReplaceAll(columns, " ", "") != one+one+one {
		t.Errorf("its lists' columns: %s", columns)
	}
}
