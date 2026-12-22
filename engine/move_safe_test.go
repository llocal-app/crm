package engine

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	base "github.com/llocal-app/crm/base/engine"
)

// What a move does to what was here before it, held to what it says: a value already on a
// record stays unless the person chose to replace it, a whole name is split into its parts,
// every count is the same count wherever it is said, and Undo puts back what it changed.

// summit is a Salesforce Data Export as a company sends one: accounts with a created date,
// contacts, leads, five deals (one lost), two tasks (one done) and three people, one gone.
func summit(t *testing.T) []byte {
	return zipped{
		"Account.csv": "Id,Name,Industry,Phone,Website,AnnualRevenue,Region__c,OwnerId,CreatedDate\n" +
			"0015g00000000A1,Copper Kettle Brewing,Food & Beverage,(307) 555-0141,copperkettle.example,2400000,Mountain,0055g00000000U1,2024-02-11T16:00:00.000Z\n" +
			"0015g00000000A2,Larkspur Hotel Group,Hospitality,(307) 555-0188,larkspurhotels.example,18500000,Mountain,0055g00000000U2,2023-09-03T16:00:00.000Z\n" +
			"0015g00000000A3,Tumbleweed Catering,Food & Beverage,(970) 555-0102,tumbleweedcatering.example,640000,Front Range,0055g00000000U3,2022-05-20T16:00:00.000Z\n",
		"Contact.csv": "Id,FirstName,LastName,Email,Phone,Title,AccountId,OwnerId\n" +
			"0035g00000000C1,Nora,Bell,nora@copperkettle.example,(307) 555-0142,Head Brewer,0015g00000000A1,0055g00000000U1\n" +
			"0035g00000000C2,Marcus,Dunn,marcus@copperkettle.example,,Owner,0015g00000000A1,0055g00000000U3\n",
		"Opportunity.csv": "Id,Name,StageName,Amount,CloseDate,AccountId,OwnerId,IsClosed,IsWon\n" +
			"0065g00000000P1,Copper Kettle: taproom kitchen,Negotiation/Review,48000,2027-01-29,0015g00000000A1,0055g00000000U1,false,false\n" +
			"0065g00000000P2,Larkspur: three banquet kitchens,Value Proposition,212500,2027-03-15,0015g00000000A2,0055g00000000U2,false,false\n" +
			"0065g00000000P3,Tumbleweed: mobile line refit,Id. Decision Makers,31750.50,2027-02-20,0015g00000000A3,0055g00000000U3,false,false\n" +
			"0065g00000000P5,Copper Kettle: walk-in cooler,Closed Lost,12900,2026-08-19,0015g00000000A1,0055g00000000U1,true,false\n",
		"Task.csv": "Id,Subject,Status,ActivityDate,WhatId,WhoId,OwnerId,Description\n" +
			"00T5g00000000T1,Call Nora about the hood spec,Completed,2026-11-20,0065g00000000P1,0035g00000000C1,0055g00000000U1,She wants the low-profile hood.\n" +
			"00T5g00000000T2,Send Larkspur the banquet layout,Not Started,2026-12-18,0065g00000000P2,0035g00000000C2,0055g00000000U3,\n",
		"User.csv": "Id,FirstName,LastName,Email,IsActive\n" +
			"0055g00000000U1,Ana,Ortiz,ana@northwind.example,true\n" +
			"0055g00000000U2,Erin,Voss,erin@northwind.example,true\n" +
			"0055g00000000U3,Dale,Rourke,dale.rourke@oldcompany.example,false\n",
	}.bytes(t)
}

const tradeShow = "Full Name,Company,E-mail,Cell,Job title,Met at,Notes\n" +
	"Nora Bell,Copper Kettle Brewing,nora@copperkettle.example,307-555-0199,Head Brewer,NAFEM 2026,Wants a second fermenter chiller quote\n" +
	"Felix Aro,Blue Spruce Bistro,felix@bluesprucebistro.example,720-555-0164,Chef-owner,NAFEM 2026,Opening a second site in spring\n" +
	"Tamsin Lowe,Larkspur Hotel Group,t.lowe@larkspurhotels.example,,Purchasing,NAFEM 2026,\n" +
	"June Abara,,june.abara@gmail.example,303-555-0120,Consultant,NAFEM 2026,No company yet\n" +
	"Felix Aro,Blue Spruce Bistro,felix@bluesprucebistro.example,720-555-0164,Chef-owner,NAFEM 2026,Same person twice\n"

// summitMoved moves the export in, its stages given ours and the lost deal a reason.
func summitMoved(t *testing.T, e *Engine) *base.ImportRun {
	t.Helper()
	r := upload(t, e, "WE_00D5g000000Summit_1.zip", summit(t), 1<<20)
	plan := must(e.ImportMapping(ctx, ana, r.ID))(t)
	summitStages(&plan.Mapping)
	must(e.SaveImportMapping(ctx, ana, r.ID, plan.Mapping))(t)
	must(e.LoadImport(ctx, ana, r.ID, false, false))(t)
	drain(t, e)
	return must(e.RunOf(ctx, r.ID))(t)
}

func summitStages(m *base.Mapping) {
	for i := range m.Objects {
		om := &m.Objects[i]
		if om.Source != "Opportunity" {
			continue
		}
		for j := range om.Fields {
			if om.Fields[j].Source == "StageName" {
				om.Fields[j].Values = map[string]string{"Value Proposition": "Qualification", "Id. Decision Makers": "Needs Analysis"}
			}
		}
		om.Defaults = map[string]string{"closed_reason": "Price"}
	}
}

func objectOf(m *base.Mapping, source string) *base.ObjectMap {
	for i := range m.Objects {
		if m.Objects[i].Source == source {
			return &m.Objects[i]
		}
	}
	return nil
}

func (e *Engine) person(t *testing.T, email string, more ...string) map[string]any {
	t.Helper()
	id := e.countOf(t, `SELECT id FROM person WHERE email = ?`, email)
	return must(e.Get(ctx, ana, "contact", id, append([]string{"first_name", "last_name", "title", "mobile"}, more...)))(t)
}

// The trade show's sheet names Nora Bell, who is here already: what she has stays hers, what
// she lacks is filled, the trial and the check say so with what she had and what she has, and
// Undo puts her back as she was.
func TestASheetLeavesWhatIsHereAsItWas(t *testing.T) {
	e := moving(t)
	summitMoved(t, e)
	r := upload(t, e, "trade show contacts.csv", []byte(tradeShow), 1<<20)
	plan := must(e.ImportMapping(ctx, ana, r.ID))(t)
	om := plan.Mapping.Objects[0]
	// The sheet is of contacts by its name, and its columns by the words people type.
	got := map[string]string{}
	for _, fm := range om.Fields {
		got[fm.Source] = fm.To
	}
	if om.To != "contact" || got["Full Name"] != "_name" || got["E-mail"] != "email" || got["Cell"] != "mobile" || got["Job title"] != "title" || got["Company"] != "account_id" {
		t.Fatalf("the sheet maps as %s: %v", om.To, got)
	}
	if om.Fill != "" || om.Here == 0 {
		t.Errorf("a sheet of contacts with contacts here: fill %q, %d here", om.Fill, om.Here)
	}
	if plan.Of.Records != 5 {
		t.Errorf("the sheet moves %+v", plan.Of)
	}
	must(e.SaveImportMapping(ctx, ana, r.ID, plan.Mapping))(t)
	must(e.LoadImport(ctx, ana, r.ID, true, false))(t)
	drain(t, e)
	trial := must(e.ImportReport(ctx, ana, r.ID))(t)
	if o := trial.Objects[0]; o.Made != 3 || o.Updated != 2 || o.Twice != 1 || trial.Records != 4 || trial.Came != 5 {
		t.Fatalf("the trial: %+v, %d records", o, trial.Records)
	}
	if trial.Line != "All 5 rows would come across, as 4 records." {
		t.Errorf("the trial says %q", trial.Line)
	}
	nora := func(ch *base.Check) *base.Changed {
		for i := range ch.Changes {
			if ch.Changes[i].Name == "Nora Bell" {
				return &ch.Changes[i]
			}
		}
		return nil
	}
	if c := nora(trial); c == nil || !slices.ContainsFunc(c.Fields, func(p base.Pair) bool { return p.Field == "mobile" && p.There == nil && p.Here == "307-555-0199" }) ||
		slices.ContainsFunc(c.Fields, func(p base.Pair) bool { return p.Field == "first_name" || p.Field == "title" }) {
		t.Errorf("the trial's change to Nora: %+v", c)
	}
	if n := e.person(t, "nora@copperkettle.example"); n["mobile"] != nil {
		t.Fatalf("a trial kept a change: %v", n)
	}

	must(e.LoadImport(ctx, ana, r.ID, false, false))(t)
	drain(t, e)
	ch := must(e.ImportReport(ctx, ana, r.ID))(t)
	if ch.Line != "All 5 rows came across, as 4 records." || ch.Touched != 1 || nora(ch) == nil {
		t.Errorf("the check says %q, touched %d", ch.Line, ch.Touched)
	}
	n := e.person(t, "nora@copperkettle.example", "met_at__c", "description")
	if n["first_name"] != "Nora" || n["last_name"] != "Bell" || n["title"] != "Head Brewer" || n["mobile"] != "307-555-0199" || n["met_at__c"] != "NAFEM 2026" {
		t.Errorf("Nora after the sheet: %v", n)
	}
	if f := e.person(t, "felix@bluesprucebistro.example"); f["first_name"] != "Felix" || f["last_name"] != "Aro" {
		t.Errorf("a whole name, split: %v", f)
	}

	must(e.UndoImport(ctx, ana, r.ID))(t)
	drain(t, e)
	u := must(e.RunOf(ctx, r.ID))(t).Undone
	if u == nil || u.Removed != 3 || u.Restored != 1 || u.Touched != 0 {
		t.Fatalf("Undo: %+v", u)
	}
	if n := e.person(t, "nora@copperkettle.example", "met_at__c", "description"); n["first_name"] != "Nora" || n["mobile"] != nil || n["met_at__c"] != nil || n["description"] != nil {
		t.Errorf("Nora after Undo: %v", n)
	}
	// Undone, the sheet's key on her is gone with it: run again, it fills her once more.
	again := upload(t, e, "trade show contacts.csv", []byte(tradeShow), 1<<20)
	must(e.LoadImport(ctx, ana, again.ID, false, false))(t)
	drain(t, e)
	if n := e.person(t, "nora@copperkettle.example"); n["mobile"] != "307-555-0199" {
		t.Errorf("the sheet again, after Undo: %v", n)
	}
}

// Replace is chosen, never assumed: then the file's values are written over what is here, and
// Undo still puts them back; and a value changed here since the move is left as it is now.
func TestReplacingIsChosen(t *testing.T) {
	e := moving(t)
	summitMoved(t, e)
	r := upload(t, e, "contacts.csv", []byte("First Name,Last Name,Email,Title\nNora,Bell,nora@copperkettle.example,Brewmaster\nMarcus,Dunn,marcus@copperkettle.example,Founder\n"), 1<<20)
	plan := must(e.ImportMapping(ctx, ana, r.ID))(t)
	plan.Mapping.Objects[0].Fill = "replace"
	must(e.SaveImportMapping(ctx, ana, r.ID, plan.Mapping))(t)
	if kept := must(e.ImportMapping(ctx, ana, r.ID))(t).Mapping.Objects[0].Fill; kept != "replace" {
		t.Fatalf("the choice was kept as %q", kept)
	}
	must(e.LoadImport(ctx, ana, r.ID, false, false))(t)
	drain(t, e)
	if n := e.person(t, "nora@copperkettle.example"); n["title"] != "Brewmaster" {
		t.Fatalf("replaced, Nora is %v", n)
	}
	marcus := e.countOf(t, `SELECT id FROM person WHERE email = 'marcus@copperkettle.example'`)
	ok(t, e.Update(ctx, ana, "contact", marcus, map[string]any{"title": "Owner and founder"}, nil))
	must(e.UndoImport(ctx, ana, r.ID))(t)
	drain(t, e)
	u := must(e.RunOf(ctx, r.ID))(t).Undone
	if n := e.person(t, "nora@copperkettle.example"); n["title"] != "Head Brewer" || u.Restored != 1 || u.Touched != 1 {
		t.Errorf("Undo of a replace: Nora %v, %+v", n, u)
	}
	if m := e.person(t, "marcus@copperkettle.example"); m["title"] != "Owner and founder" {
		t.Errorf("a change made here since was undone: %v", m)
	}
}

// Every line in red is counted, as each is drawn: three stages with none here are three.
func TestRedIsCountedAsItIsDrawn(t *testing.T) {
	e := moving(t)
	r := upload(t, e, "WE_00D5g000000Summit_1.zip", summit(t), 1<<20)
	plan := must(e.ImportMapping(ctx, ana, r.ID))(t)
	stage := func(p *base.ImportPlan) base.FieldMap {
		for _, fm := range objectOf(&p.Mapping, "Opportunity").Fields {
			if fm.Source == "StageName" {
				return fm
			}
		}
		return base.FieldMap{}
	}
	if fm := stage(plan); len(fm.Missing) != 2 || plan.Problems != 3 {
		t.Errorf("two stages with none here and a lost deal with no reason: %v, %d problems", fm.Missing, plan.Problems)
	}
	// The same mapping, looked at as the page holds it, says the same; given ours, nothing is red.
	summitStages(&plan.Mapping)
	looked := must(e.PreviewImportMapping(ctx, ana, r.ID, plan.Mapping))(t)
	if looked.Problems != 0 || len(stage(looked).Missing) != 0 {
		t.Errorf("mapped, still %d problems: %v", looked.Problems, stage(looked).Missing)
	}
	if e.countOf(t, `SELECT count(*) FROM _field WHERE name = 'region__c'`) != 0 {
		t.Error("looking at a mapping made a field")
	}
}

// A field this CRM asks for at a stage, which the other system lacks, is asked for on the
// map, with a value for every record that lacks one, before any trial finds it.
func TestAStagesNeedIsAskedOnTheMap(t *testing.T) {
	e := moving(t)
	r := upload(t, e, "WE_00D5g000000Summit_1.zip", summit(t), 1<<20)
	plan := must(e.ImportMapping(ctx, ana, r.ID))(t)
	om := objectOf(&plan.Mapping, "Opportunity")
	if len(om.Needs) != 1 || om.Needs[0].Field != "closed_reason" || om.Needs[0].Stage != "Closed Lost" || om.Needs[0].Rows != 1 || om.Problem == "" {
		t.Fatalf("the lost deal's reason: %+v, %q", om.Needs, om.Problem)
	}
	summitStages(&plan.Mapping)
	plan = must(e.SaveImportMapping(ctx, ana, r.ID, plan.Mapping))(t)
	if om := objectOf(&plan.Mapping, "Opportunity"); om.Problem != "" || om.Defaults["closed_reason"] != "Price" {
		t.Fatalf("given a reason: %q %v", om.Problem, om.Defaults)
	}
	must(e.LoadImport(ctx, ana, r.ID, false, false))(t)
	drain(t, e)
	lost := e.countOf(t, `SELECT record_id FROM external_ref WHERE ref LIKE '%:Opportunity:0065g00000000P5'`)
	open := e.countOf(t, `SELECT record_id FROM external_ref WHERE ref LIKE '%:Opportunity:0065g00000000P1'`)
	if g := must(e.Get(ctx, ana, "opportunity", lost, []string{"closed_reason"}))(t); g["closed_reason"] != "Price" {
		t.Errorf("the lost deal: %v", g)
	}
	if g := must(e.Get(ctx, ana, "opportunity", open, []string{"closed_reason"}))(t); g["closed_reason"] != nil {
		t.Errorf("an open deal was given a reason: %v", g)
	}
}

// A refused row opens to what it needs and is tried again by itself, in a trial or a move.
func TestARefusedRowIsTriedAgain(t *testing.T) {
	e := moving(t)
	r := upload(t, e, "accounts.csv", []byte("Account Name,Annual Revenue\nGranite Works,lots\nLakeside Diner,1200\n"), 1<<20)
	must(e.LoadImport(ctx, ana, r.ID, true, false))(t)
	drain(t, e)
	ch := must(e.ImportReport(ctx, ana, r.ID))(t)
	if len(ch.Refused) != 1 || !slices.Equal(ch.Refused[0].Fields, []string{"annual_revenue"}) || ch.Refused[0].Values["annual_revenue"] != "lots" {
		t.Fatalf("the refused row: %+v", ch.Refused)
	}
	ch = must(e.RetryImportRow(ctx, ana, r.ID, ch.Refused[0].Object, ch.Refused[0].ID, map[string]any{"annual_revenue": "9000"}))(t)
	if ch.Look != 0 || len(ch.Refused) != 0 || !ch.Trial {
		t.Fatalf("tried again in the trial: %+v", ch)
	}
	must(e.LoadImport(ctx, ana, r.ID, false, false))(t)
	drain(t, e)
	if ch := must(e.ImportReport(ctx, ana, r.ID))(t); ch.Came != 2 {
		t.Errorf("the move after the row was put right: %s", ch.Line)
	}
	if e.countOf(t, `SELECT annual_revenue FROM account a JOIN record r ON r.id = a.id WHERE r.name = 'Granite Works'`) != 900000 {
		t.Error("the value it was given didn't come")
	}

	// After a move, a row put right comes across by itself, and the check is counted again.
	moved := upload(t, e, "more accounts.csv", []byte("Account Name,Annual Revenue\nHarbor Grill,much\n"), 1<<20)
	must(e.LoadImport(ctx, ana, moved.ID, false, false))(t)
	drain(t, e)
	ch = must(e.ImportReport(ctx, ana, moved.ID))(t)
	ch = must(e.RetryImportRow(ctx, ana, moved.ID, ch.Refused[0].Object, ch.Refused[0].ID, map[string]any{"annual_revenue": "500"}))(t)
	if ch.Came != 1 || ch.Look != 0 || ch.Line != "The one record came across." {
		t.Errorf("put right after the move: %+v", ch)
	}
	must(e.UndoImport(ctx, ana, moved.ID))(t)
	drain(t, e)
	if e.countOf(t, `SELECT count(*) FROM record WHERE name = 'Harbor Grill'`) != 0 {
		t.Error("Undo left the row put right after the move")
	}
}

// Tasks keep whether they were done and whose they are; records keep when they were made,
// and the map says so of the column that holds it.
func TestTasksAndDatesComeAcross(t *testing.T) {
	e := moving(t)
	r := upload(t, e, "WE_00D5g000000Summit_1.zip", summit(t), 1<<20)
	plan := must(e.ImportMapping(ctx, ana, r.ID))(t)
	if to := objectOf(&plan.Mapping, "Task").To; to != "task" {
		t.Fatalf("tasks become %q", to)
	}
	for _, fm := range objectOf(&plan.Mapping, "Account").Fields {
		if fm.Source == "CreatedDate" && (fm.Note != "created" || fm.NoMatch) {
			t.Errorf("the account's created date: %+v", fm)
		}
	}
	summitStages(&plan.Mapping)
	must(e.SaveImportMapping(ctx, ana, r.ID, plan.Mapping))(t)
	must(e.LoadImport(ctx, ana, r.ID, false, false))(t)
	drain(t, e)
	owner := e.countOf(t, `SELECT id FROM _user WHERE lower(email) = 'ana@northwind.example'`)
	done := e.countOf(t, `SELECT record_id FROM external_ref WHERE ref LIKE '%:Task:00T5g00000000T1'`)
	g := must(e.Get(ctx, ana, "task", done, []string{"status", "owner_id", "completed_at", "what_id", "who_id", "due_date"}))(t)
	if g["status"] != "Completed" || g["owner_id"] != owner || g["completed_at"] == nil || g["what_id"] == nil || g["who_id"] == nil || g["due_date"] != "2026-11-20" {
		t.Errorf("the done task: %v", g)
	}
	open := e.countOf(t, `SELECT record_id FROM external_ref WHERE ref LIKE '%:Task:00T5g00000000T2'`)
	if g := must(e.Get(ctx, ana, "task", open, []string{"status", "completed_at"}))(t); g["status"] != "Not Started" || g["completed_at"] != nil {
		t.Errorf("the open task: %v", g)
	}
	if at := e.countOf(t, `SELECT count(*) FROM record r JOIN external_ref x ON x.record_id = r.id WHERE x.ref LIKE '%:Account:0015g00000000A1' AND r.created_at = '2024-02-11T16:00:00Z'`); at != 1 {
		t.Error("the account's created date didn't come")
	}
}

// One press lists whose records a person there had: Dale's two, by name.
func TestAPersonsRecordsAreListed(t *testing.T) {
	e := moving(t)
	r := upload(t, e, "WE_00D5g000000Summit_1.zip", summit(t), 1<<20)
	got := must(e.ImportOwned(ctx, ana, r.ID, "0055g00000000U3"))(t)
	var names []string
	for _, n := range got {
		names = append(names, n.Object+" "+n.Name)
	}
	slices.Sort(names)
	if strings.Join(names, ", ") != "Account Tumbleweed Catering, Contact Marcus Dunn, Opportunity Tumbleweed: mobile line refit, Task Send Larkspur the banquet layout" {
		t.Errorf("Dale's records: %v", names)
	}
}

// After the move, what came across is listed record by record, each with the record it is.
func TestWhatCameIsListed(t *testing.T) {
	e := moving(t)
	r := summitMoved(t, e)
	rows := must(e.ImportRows(ctx, ana, r.ID, "Account", 0))(t)
	if len(rows) != 3 || rows[0].Name != "Copper Kettle Brewing" || rows[0].Record == 0 || rows[0].State != "made" || rows[0].ID != "0015g00000000A1" {
		t.Errorf("the accounts that came: %+v", rows)
	}
}

// Two sheets of one name are not one sheet: a row finds the record it is by what identifies
// it (an email, a name, the sheet's own id column), never by its place in the file.
func TestASheetsRowIsNotItsPlace(t *testing.T) {
	e := moving(t)
	first := upload(t, e, "contacts.csv", []byte("First Name,Last Name,Email\nDana,Reyes,dana@granite.example\n"), 1<<20)
	must(e.LoadImport(ctx, ana, first.ID, false, false))(t)
	drain(t, e)
	other := upload(t, e, "contacts.csv", []byte("First Name,Last Name,Email\nRosa,Lind,rosa@tidewater.example\nDana,Reyes,dana@granite.example\n"), 1<<20)
	must(e.LoadImport(ctx, ana, other.ID, false, false))(t)
	drain(t, e)
	if d := e.person(t, "dana@granite.example"); d["first_name"] != "Dana" {
		t.Fatalf("the second sheet's first row took Dana's record: %v", d)
	}
	if e.countOf(t, `SELECT count(*) FROM person WHERE email = 'rosa@tidewater.example'`) != 1 {
		t.Fatal("Rosa, new in the second sheet, wasn't made")
	}
	if o := must(e.ImportReport(ctx, ana, other.ID))(t).Objects[0]; o.Made != 1 || o.Unchanged != 1 {
		t.Errorf("the second sheet: %+v", o)
	}
	// Undo of the first takes only what it made, never what the second made.
	must(e.UndoImport(ctx, ana, first.ID))(t)
	drain(t, e)
	if e.countOf(t, `SELECT count(*) FROM person WHERE email = 'rosa@tidewater.example'`) != 1 {
		t.Error("Undo of the first sheet removed what the second made")
	}
	if p := must(e.ImportMapping(ctx, ana, other.ID))(t); p.Mapping.Objects[0].Matched != "identity" {
		t.Errorf("the map says rows are matched by %q", p.Mapping.Objects[0].Matched)
	}
	keyed := upload(t, e, "accounts.csv", []byte("Record ID,Account Name\n17,Granite Works\n"), 1<<20)
	if p := must(e.ImportMapping(ctx, ana, keyed.ID))(t); p.Mapping.Objects[0].Matched != "id" {
		t.Errorf("a sheet with an id column is matched by %q", p.Mapping.Objects[0].Matched)
	}
}

// Two companies' Data Exports are two sources: ids that happen to read the same in each never
// make one company's row the other's record. Each export is known by the org its name carries.
func TestTwoOrgsExportsAreTwoSources(t *testing.T) {
	e := moving(t)
	first := summitMoved(t, e)
	other := upload(t, e, "WE_00D5g000000Northwind_1.zip", zipped{"Account.csv": "Id,Name\n0015g00000000A1,Prairie Seed\n"}.bytes(t), 1<<20)
	if first.Source == other.Source {
		t.Fatalf("both exports are %s", other.Source)
	}
	must(e.LoadImport(ctx, ana, other.ID, false, false))(t)
	drain(t, e)
	if e.countOf(t, `SELECT count(*) FROM record WHERE name = 'Copper Kettle Brewing' AND deleted_at IS NULL`) != 1 || e.countOf(t, `SELECT count(*) FROM record WHERE name = 'Prairie Seed'`) != 1 {
		t.Error("the second org's account took the first's record")
	}
	must(e.UndoImport(ctx, ana, other.ID))(t)
	drain(t, e)
	if u := must(e.RunOf(ctx, other.ID))(t).Undone; u.Removed != 1 {
		t.Errorf("Undo of the second export: %+v", u)
	}
}

// An export whose name carries no org is never another company's source: its org comes from
// its Organization.csv, or else it is a source of its own, unless the person says it is from
// the same Salesforce as an earlier move, which the map asks, and which is not the default.
func TestAnExportWithNoOrgInItsNameIsItsOwn(t *testing.T) {
	e := moving(t)
	first := summitMoved(t, e)
	renamed := zipped{"Account.csv": "Id,Name\n0015g00000000A1,Prairie Seed\n"}.bytes(t)
	other := upload(t, e, "export.zip", renamed, 1<<20)
	if other.Source == first.Source || other.Source == "salesforce:export" {
		t.Fatalf("a renamed export is %s", other.Source)
	}
	plan := must(e.ImportMapping(ctx, ana, other.ID))(t)
	if len(plan.Earlier) != 1 || plan.Earlier[0].Source != first.Source || plan.Run.Source == first.Source {
		t.Fatalf("the earlier move it may be from: %+v", plan.Earlier)
	}
	must(e.LoadImport(ctx, ana, other.ID, false, false))(t)
	drain(t, e)
	if e.countOf(t, `SELECT count(*) FROM record WHERE name = 'Copper Kettle Brewing' AND deleted_at IS NULL`) != 1 {
		t.Fatal("a renamed export took another's record")
	}
	// Said to be the same Salesforce, it finds the earlier move's records by their ids.
	same := upload(t, e, "export (2).zip", zipped{"Account.csv": "Id,Name,Phone\n0015g00000000A1,Copper Kettle Brewing,555-0100\n"}.bytes(t), 1<<20)
	if _, err := e.SetImportSource(ctx, ana, same.ID, "salesforce:nowhere"); err == nil {
		t.Error("a source that is no earlier move was taken")
	}
	plan = must(e.SetImportSource(ctx, ana, same.ID, first.Source))(t)
	if plan.Run.Source != first.Source {
		t.Fatalf("said to be the same: %s", plan.Run.Source)
	}
	must(e.LoadImport(ctx, ana, same.ID, false, false))(t)
	drain(t, e)
	if o := must(e.ImportReport(ctx, ana, same.ID))(t).Objects[0]; o.Made != 0 {
		t.Errorf("the same Salesforce's account was made again: %+v", o)
	}
	back := upload(t, e, "export (4).zip", renamed, 1<<20)
	must(e.SetImportSource(ctx, ana, back.ID, first.Source))(t)
	if p := must(e.SetImportSource(ctx, ana, back.ID, ""))(t); p.Run.Source == first.Source {
		t.Error("said to be its own again, it is still the earlier move's")
	}
	// An Organization.csv says whose it is.
	org := upload(t, e, "export (3).zip", zipped{"Organization.csv": "Id,Name\n00D5g00000OTHER,Other Co\n", "Account.csv": "Id,Name\n001X,Elsewhere\n"}.bytes(t), 1<<20)
	if org.Source != "salesforce:00D5g00000OTHER" {
		t.Errorf("an export with its Organization.csv is %s", org.Source)
	}
}

// The trade show's own sheet, as a rep exports it, brought twice. Elena Marquez stopped by on
// both days: one lead, written as she wrote it first, with both days' notes. Maria Santos gave
// no email; the second file, which has one, finds her by her name and company. Every lead is
// the person's who moved it, so none is no one's.
func TestTheTradeShowSheet(t *testing.T) {
	e := moving(t)
	asLeads := func(id int64) {
		plan := must(e.ImportMapping(ctx, ana, id))(t)
		plan.Mapping.Objects[0].To, plan.Mapping.Objects[0].Suggest = "lead", true
		plan = must(e.PreviewImportMapping(ctx, ana, id, plan.Mapping))(t)
		must(e.SaveImportMapping(ctx, ana, id, plan.Mapping))(t)
		must(e.LoadImport(ctx, ana, id, false, false))(t)
		drain(t, e)
	}
	raw, err := os.ReadFile("testdata/restaurant-show-leads.csv")
	ok(t, err)
	first := upload(t, e, "restaurant-show-leads.csv", raw, 1<<20)
	asLeads(first.ID)
	leads := `SELECT count(*) FROM person p JOIN record r ON r.id = p.id AND r.deleted_at IS NULL WHERE r.object_id = (SELECT id FROM _object WHERE name = 'lead')`
	if n := e.countOf(t, leads); n != 24 {
		t.Fatalf("25 rows made %d leads", n)
	}
	elena := must(e.Get(ctx, ana, "lead", e.countOf(t, `SELECT id FROM person WHERE email = 'elena@bluesagebistro.example.com'`), []string{"first_name", "company", "description"}))(t)
	if elena["first_name"] != "Elena" || elena["company"] != "Blue Sage Bistro" || !strings.Contains(fmt.Sprint(elena["description"]), "6-burner") || !strings.Contains(fmt.Sprint(elena["description"]), "day 2") {
		t.Errorf("Elena, in the sheet twice: %v", elena)
	}
	if n := e.countOf(t, leads+` AND (r.owner_id IS NULL OR r.owner_id <> ?)`, ana.ID); n != 0 {
		t.Errorf("%d leads aren't the mover's", n)
	}
	again := upload(t, e, "day two.csv", []byte("First Name,Last Name,Company,Email\nMaria,Santos,Tia Maria's Tamales,maria@tiamariastamales.example.com\n"), 1<<20)
	asLeads(again.ID)
	if n := e.countOf(t, leads); n != 24 {
		t.Errorf("the second file made Maria again: %d leads", n)
	}
	if e.countOf(t, `SELECT count(*) FROM person WHERE email = 'maria@tiamariastamales.example.com' AND last_name = 'Santos'`) != 1 {
		t.Error("Maria didn't take her email")
	}
}
