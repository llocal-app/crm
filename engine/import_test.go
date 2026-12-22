package engine

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	base "github.com/llocal-app/crm/base/engine"
)

// moving is an engine with a data folder, which imports keep their uploads and staging in.
func moving(t *testing.T) *Engine {
	t.Helper()
	e := start(t)
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	e.Data = root
	return e
}

type zipped map[string]string

func (z zipped) bytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, body := range z {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		f.Write([]byte(body))
	}
	w.Close()
	return buf.Bytes()
}

func lines(rows ...map[string]any) string {
	var out []string
	for _, r := range rows {
		raw, _ := json.Marshal(r)
		out = append(out, string(raw))
	}
	return strings.Join(out, "\n") + "\n"
}

const sfManifest = `{"version": 1, "source": "salesforce:00Dtest", "name": "Salesforce",
 "users": [{"id": "u1", "name": "Ana Ortiz", "email": "ANA@northwind.example"}, {"id": "u2", "name": "Erin Voss", "email": "erin@northwind.example"}],
 "objects": [
  {"name": "Account", "count": %d, "fields": [{"name": "Name", "type": "text"}, {"name": "Industry", "type": "picklist", "values": ["Agriculture", "Mining", "Quarrying"]},
    {"name": "AnnualRevenue", "type": "currency"}, {"name": "Tier__c", "label": "Tier", "type": "picklist", "values": ["Gold", "Silver"], "is_custom": true},
    {"name": "ParentId", "type": "lookup", "lookup": "Account"}]},
  {"name": "Contact", "count": 3, "fields": [{"name": "FirstName", "type": "text"}, {"name": "LastName", "type": "text"}, {"name": "Email", "type": "email"},
    {"name": "AccountId", "type": "lookup", "lookup": "Account"}, {"name": "ReportsToId", "type": "lookup", "lookup": "Contact"}]},
  {"name": "Lead", "count": 3, "fields": [{"name": "FirstName", "type": "text"}, {"name": "LastName", "type": "text"}, {"name": "Email", "type": "email"}, {"name": "Company", "type": "text"}]},
  {"name": "Opportunity", "count": 3, "fields": [{"name": "Name", "type": "text"}, {"name": "Amount", "type": "currency"}, {"name": "CloseDate", "type": "date"},
    {"name": "StageName", "type": "stage"}, {"name": "AccountId", "type": "lookup", "lookup": "Account"}]},
  {"name": "Project__c", "label": "Project", "count": 2, "is_custom": true, "fields": [{"name": "Name", "type": "text"}, {"name": "Budget__c", "label": "Budget", "type": "currency", "is_custom": true},
    {"name": "Account__c", "label": "Account", "type": "lookup", "lookup": "Account", "is_custom": true}]},
  {"name": "Task", "count": 2, "becomes": "activity", "fields": [{"name": "Subject", "type": "text"}, {"name": "Type", "type": "picklist"}, {"name": "Description", "type": "long_text"},
    {"name": "ActivityDate", "type": "datetime"}, {"name": "WhatId", "type": "lookup", "lookup": "*"}, {"name": "WhoId", "type": "lookup", "lookup": "*"}]},
  {"name": "Attachment", "count": 1, "fields": [{"name": "Name", "type": "text"}, {"name": "ParentId", "type": "lookup", "lookup": "*"}]}
 ],
 "pipelines": [{"object": "Opportunity", "field": "StageName", "name": "Sales", "stages": [{"name": "Prospecting", "category": "open"}, {"name": "Closed Won", "category": "won"},
   {"name": "Old Stage", "category": "open"}]}],
 "automations": [{"name": "Big deal alert", "kind": "flow", "object": "Opportunity", "does": "Emails the VP when an opportunity over $100,000 is made"}]}`

func sfBundle(t *testing.T, accounts int, revenue string, drop bool) []byte {
	accts := []map[string]any{
		{"id": "001A", "fields": map[string]any{"Name": "Granite Works", "Industry": "Mining", "AnnualRevenue": json.Number(revenue), "Tier__c": "Gold"}, "owner": "u1",
			"created_at": "2024-03-11T09:00:00Z", "updated_at": "2025-01-02T10:00:00Z", "created_by": "u2"},
		{"id": "001B", "fields": map[string]any{"Name": "Lou's Quarry", "Industry": "Quarrying", "Tier__c": "Silver"}, "refs": map[string]string{"ParentId": "001A"}, "owner": "u2"},
		{"id": "001C", "fields": map[string]any{"Name": "Brightwater Farms", "Industry": "Agriculture", "AnnualRevenue": json.Number("1200.5")}, "owner": "u1"},
	}
	if drop {
		accts = accts[:2]
	}
	return zipped{
		"manifest.json":          fmt.Sprintf(sfManifest, accounts),
		"objects/Account.ndjson": lines(accts...),
		"objects/Contact.ndjson": lines(
			map[string]any{"id": "003A", "fields": map[string]any{"FirstName": "Lou", "LastName": "Park", "Email": "lou@granite.example"}, "refs": map[string]string{"AccountId": "001A", "ReportsToId": "003B"}, "owner": "u1"},
			map[string]any{"id": "003B", "fields": map[string]any{"FirstName": "Dana", "LastName": "Reyes", "Email": "dana@granite.example"}, "refs": map[string]string{"AccountId": "001A"}, "owner": "u2"},
			map[string]any{"id": "003C", "fields": map[string]any{"FirstName": "Lou", "LastName": "Park", "Email": "LOU@granite.example"}, "refs": map[string]string{"AccountId": "001A"}}),
		"objects/Lead.ndjson": lines(
			map[string]any{"id": "00QA", "fields": map[string]any{"FirstName": "Dana", "LastName": "Reyes", "Email": "dana@granite.example", "Company": "Granite Works"}},
			map[string]any{"id": "00QB", "fields": map[string]any{"FirstName": "Sam", "LastName": "Okafor", "Email": "sam@new.example", "Company": "Okafor & Co"}},
			map[string]any{"id": "00QC", "fields": map[string]any{"FirstName": "Lou", "LastName": "Park", "Email": "lou@old.example", "Company": "Granite"}, "same_as": "Contact:003A"}),
		"objects/Opportunity.ndjson": lines(
			map[string]any{"id": "006A", "fields": map[string]any{"Name": "Granite crushers", "Amount": json.Number("125000.00"), "CloseDate": "2027-01-31", "StageName": "Prospecting"}, "refs": map[string]string{"AccountId": "001A"}, "owner": "u1"},
			map[string]any{"id": "006B", "fields": map[string]any{"Name": "Quarry belts", "Amount": json.Number("4500.5"), "CloseDate": "2027-02-28", "StageName": "Old Stage"}, "refs": map[string]string{"AccountId": "001B"}, "owner": "u2"},
			map[string]any{"id": "006C", "fields": map[string]any{"Name": "Seed drills", "Amount": json.Number("9000"), "CloseDate": "2026-06-30", "StageName": "Closed Won"}, "refs": map[string]string{"AccountId": "001C"}, "owner": "u1"}),
		"objects/Project__c.ndjson": lines(
			map[string]any{"id": "a01A", "fields": map[string]any{"Name": "North pit", "Budget__c": json.Number("50000")}, "refs": map[string]string{"Account__c": "001A"}, "owner": "u1"},
			map[string]any{"id": "a01B", "fields": map[string]any{"Name": "South pit"}, "refs": map[string]string{"Account__c": "001Z"}, "owner": "u1"}),
		"objects/Task.ndjson": lines(
			map[string]any{"id": "00TA", "fields": map[string]any{"Subject": "Called about crushers", "Type": "Call", "Description": "Wants a quote", "ActivityDate": "2025-11-03T15:00:00Z"},
				"refs": map[string]string{"WhatId": "Opportunity:006A", "WhoId": "Contact:003A"}, "created_by": "u1"},
			map[string]any{"id": "00TB", "fields": map[string]any{"Subject": "Note to nobody"}, "refs": map[string]string{"WhatId": "Account:001Q"}}),
		"objects/Attachment.ndjson": lines(map[string]any{"id": "00PA", "fields": map[string]any{"Name": "contract.txt"}, "refs": map[string]string{"ParentId": "Account:001A"}, "file": "files/00PA/contract.txt"}),
		"files/00PA/contract.txt":   "Signed.",
	}.bytes(t)
}

// upload sends a file in pieces, as a page does, and works the jobs it starts.
func upload(t *testing.T, e *Engine, name string, raw []byte, piece int) *base.ImportRun {
	t.Helper()
	r := must(e.StartImport(ctx, ana, name, int64(len(raw))))(t)
	for at := 0; at < len(raw); at += piece {
		end := min(at+piece, len(raw))
		r = must(e.AddImportPiece(ctx, ana, r.ID, int64(at), bytes.NewReader(raw[at:end])))(t)
	}
	drain(t, e)
	return must(e.RunOf(ctx, r.ID))(t)
}

func drain(t *testing.T, e *Engine) {
	t.Helper()
	for range 100000 {
		if more, err := e.Work(ctx); err != nil {
			t.Fatal(err)
		} else if !more {
			return
		}
	}
	t.Fatal("the jobs never ran out")
}

func (e *Engine) countOf(t *testing.T, query string, args ...any) int64 {
	t.Helper()
	var n int64
	if err := e.DB().QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func TestAMoveComesAcrossExactly(t *testing.T) {
	e := moving(t)
	raw := sfBundle(t, 3, "2500000", false)
	r := upload(t, e, "salesforce.zip", raw, 1000)
	if r.State != "mapping" || r.Source != "salesforce:00Dtest" {
		t.Fatalf("after the upload: %+v", r)
	}

	// The mapping, mostly decided already.
	plan := must(e.ImportMapping(ctx, ana, r.ID))(t)
	to := map[string]string{}
	notes := map[string]string{}
	for _, om := range plan.Mapping.Objects {
		to[om.Source] = om.To
		if om.Make {
			to[om.Source] = "make"
		}
		for _, fm := range om.Fields {
			to[om.Source+"."+fm.Source] = fm.To
			notes[om.Source+"."+fm.Source] = fm.Problem + fm.Note
		}
	}
	for k, want := range map[string]string{"Account": "account", "Contact": "contact", "Lead": "lead", "Opportunity": "opportunity", "Project__c": "make", "Task": "activity",
		"Attachment": "file", "Account.Name": "name", "Account.AnnualRevenue": "annual_revenue", "Account.Tier__c": "tier__c", "Account.ParentId": "parent_id",
		"Contact.AccountId": "account_id", "Contact.ReportsToId": "reports_to_id", "Opportunity.StageName": "stage_id", "Opportunity.CloseDate": "close_date",
		"Task.Description": "body", "Task.WhatId": "on", "Task.WhoId": "on", "Task.ActivityDate": "occurred_at", "Attachment.ParentId": "on"} {
		if to[k] != want {
			t.Errorf("%s maps to %q, want %q", k, to[k], want)
		}
	}
	if plan.Problems != 1 || !strings.Contains(notes["Opportunity.StageName"], "Old Stage: no stage here") || notes["Account.Industry"] != "adds 2 values" {
		t.Errorf("%d problems; the stage says %q and the industry %q", plan.Problems, notes["Opportunity.StageName"], notes["Account.Industry"])
	}
	if u := plan.Mapping.Users; len(u) != 2 || u[0].To != 1 || !u[0].Matched || u[1].To != 0 || u[0].Records != 7 {
		t.Errorf("the people there: %+v", u)
	}
	_, err := e.LoadImport(ctx, ana, r.ID, true, false)
	refused(t, err, 400, "1 thing in the mapping needs you first: Stage name (Opportunity): Old Stage: no stage here")

	for i := range plan.Mapping.Objects {
		for j := range plan.Mapping.Objects[i].Fields {
			if fm := &plan.Mapping.Objects[i].Fields[j]; fm.Source == "StageName" {
				fm.Values = map[string]string{"Old Stage": "Qualification"}
			}
		}
	}
	plan = must(e.SaveImportMapping(ctx, ana, r.ID, plan.Mapping))(t)
	if plan.Problems != 0 || !plan.Kept || e.Catalog().ByName["project__c"] == nil || e.Catalog().ByName["account"].Field("tier__c") == nil {
		t.Fatalf("after saving the mapping: %d problems (%s), kept %v", plan.Problems, base.FirstProblem(&plan.Mapping), plan.Kept)
	}
	if _, ok := e.Catalog().ByName["account"].Field("industry").PickValue("Quarrying", false); !ok {
		t.Error("Quarrying was not added to Industry")
	}

	// The trial: everything but the writes.
	records := e.countOf(t, `SELECT count(*) FROM record`)
	must(e.LoadImport(ctx, ana, r.ID, true, false))(t)
	drain(t, e)
	r = must(e.RunOf(ctx, r.ID))(t)
	if r.State != "ready" || r.Summary.Trial == nil || e.countOf(t, `SELECT count(*) FROM record`) != records || e.countOf(t, `SELECT count(*) FROM item`) != 0 {
		t.Fatalf("after the trial: %s, %+v; %d records", r.State, r.Summary.Trial, e.countOf(t, `SELECT count(*) FROM record`))
	}
	trial := r.Summary.Trial
	// Records are counted as records: the task refused, the call and the file are counted apart;
	// and Lou, in the file twice and a lead converted there, is one record of the fourteen rows.
	if trial.Line != "All 14 rows would come across, as 12 records. 1 needs a look." || trial.Total != 14 || trial.Records != 12 || trial.Empty != 2 {
		t.Errorf("the trial says %q, with %d lookups left empty; refused %+v", trial.Line, trial.Empty, trial.Refused)
	}
	// Which links those are, each by its row, its field here and what it pointed at there.
	if links := must(e.ImportEmptyLinks(ctx, ana, r.ID))(t); len(links) != int(trial.Empty) || slices.ContainsFunc(links, func(x base.EmptyLink) bool { return x.Name == "" || x.Field == "" || x.To == "" }) {
		t.Errorf("the links left empty, named: %+v", links)
	}

	// The move.
	must(e.LoadImport(ctx, ana, r.ID, false, false))(t)
	drain(t, e)
	r = must(e.RunOf(ctx, r.ID))(t)
	ch := r.Summary.Check
	if r.State != "done" || ch == nil || ch.Line != "All 14 rows came across, as 12 records. 1 needs a look." || ch.Differ != 0 {
		t.Fatalf("after the move: %s %+v", r.State, ch)
	}
	if len(ch.Refused) != 1 || ch.Refused[0].ID != "00TB" || ch.Refused[0].Name != "Note to nobody" || ch.Refused[0].Note != "It was on nothing that came across." {
		t.Errorf("refused: %+v", ch.Refused)
	}
	// A row folded into another is named by the record it joined.
	for _, m := range ch.Merged {
		if m.Name == "" || m.Name == m.ID {
			t.Errorf("merged, unnamed: %+v", m)
		}
	}
	if ch.Owners.Matched != 1 || ch.Owners.Of != 2 || len(ch.Sums) != 3 || len(ch.Pipeline) != 2 {
		t.Errorf("owners %+v, sums %+v, pipeline %+v", ch.Owners, ch.Sums, ch.Pipeline)
	}
	if len(ch.Samples) == 0 {
		t.Error("no samples")
	}

	id := func(ref string) int64 {
		return e.countOf(t, `SELECT record_id FROM external_ref WHERE ref = ?`, "salesforce:00Dtest:"+ref)
	}
	granite := must(e.Get(ctx, ana, "account", id("Account:001A"), []string{"name", "annual_revenue", "tier__c", "owner_id", "created_at", "updated_at", "created_by"}))(t)
	if granite["annual_revenue"] != int64(250000000) || granite["tier__c"] != "Gold" || granite["owner_id"] != int64(1) || granite["created_at"] != "2024-03-11T09:00:00Z" ||
		granite["updated_at"] != "2025-01-02T10:00:00Z" || granite["created_by"] != nil {
		t.Errorf("Granite Works: %v", granite)
	}
	if n := e.countOf(t, `SELECT count(*) FROM pending_user p JOIN source_owner so ON so.id = p.source_owner_id WHERE so.email = 'erin@northwind.example'`); n != 4 {
		t.Errorf("Erin waits for %d records, want 4 (two owned, one made)", n)
	}
	lou := must(e.Get(ctx, ana, "account", id("Account:001B"), []string{"parent_id"}))(t)
	if lou["parent_id"] != id("Account:001A") {
		t.Errorf("Lou's Quarry's parent: %v", lou)
	}
	// One person each: the second Lou is the first, and the lead converted there joins him.
	if id("Contact:003A") != id("Contact:003C") || id("Lead:00QC") != id("Contact:003A") || e.countOf(t, `SELECT count(*) FROM person WHERE email LIKE '%granite.example'`) != 3 {
		t.Errorf("people: %d %d %d", id("Contact:003A"), id("Contact:003C"), id("Lead:00QC"))
	}
	if c := must(e.Get(ctx, ana, "contact", id("Contact:003A"), []string{"reports_to_id"}))(t); c["reports_to_id"] != id("Contact:003B") {
		t.Errorf("Lou reports to %v", c)
	}
	// An open lead who is also a contact stays a lead, pointing at them.
	if e.countOf(t, `SELECT contact_id FROM person WHERE id = ?`, id("Lead:00QA")) != id("Contact:003B") {
		t.Error("Dana's lead does not point at Dana")
	}
	deal := must(e.Get(ctx, ana, "opportunity", id("Opportunity:006B"), []string{"amount", "stage_id"}))(t)
	if deal["amount"] != int64(450050) || e.Catalog().StageByID[base.Num(deal["stage_id"])].Name != "Qualification" {
		t.Errorf("Quarry belts: %v", deal)
	}
	if p := must(e.Get(ctx, ana, "project__c", id("Project__c:a01A"), []string{"name", "budget__c", "account__c"}))(t); p["budget__c"] != int64(5000000) || p["account__c"] != id("Account:001A") {
		t.Errorf("North pit: %v", p)
	}
	if n := e.countOf(t, `SELECT count(*) FROM item WHERE kind = 'call' AND created_through = 'import' AND created_by = 1 AND occurred_at = '2025-11-03T15:00:00Z'`); n != 1 {
		t.Errorf("%d calls came across", n)
	}
	if n := e.countOf(t, `SELECT count(*) FROM file WHERE name = 'contract.txt' AND record_id = ?`, id("Account:001A")); n != 1 {
		t.Errorf("%d files came across", n)
	}
	if e.countOf(t, `SELECT count(*) FROM notification`) != 0 || e.countOf(t, `SELECT count(*) FROM record WHERE created_through = 'import' AND created_by IS NOT NULL`) != 0 {
		t.Error("a load told someone, or named a person as who made a record")
	}

	// A second run of the same source changes nothing, and says so: each row matched what is here, as it was.
	history := e.countOf(t, `SELECT count(*) FROM field_history`)
	var updated, now string
	e.DB().QueryRow(`SELECT max(updated_at) || count(*) FROM record`).Scan(&updated)
	again := upload(t, e, "salesforce.zip", raw, 1<<20)
	must(e.LoadImport(ctx, ana, again.ID, false, false))(t)
	drain(t, e)
	again = must(e.RunOf(ctx, again.ID))(t)
	if again.Line != "All 14 rows came across, as 12 records already here: nothing changed. 1 needs a look." || again.Summary.Check.Objects[0].Unchanged != 3 || e.countOf(t, `SELECT count(*) FROM field_history`) != history ||
		e.DB().QueryRow(`SELECT max(updated_at) || count(*) FROM record`).Scan(&now) != nil || now != updated || e.countOf(t, `SELECT count(*) FROM external_ref WHERE import_run_id = ?`, again.ID) != 0 {
		t.Errorf("a second run: %q, %+v", again.Line, again.Summary.Check.Objects[0])
		for _, o := range again.Summary.Check.Objects {
			t.Logf("%+v", o)
		}
		for _, sm := range again.Summary.Check.Samples {
			for _, p := range sm.Fields {
				if !p.Same {
					t.Logf("%s %s: %v %v", sm.ID, p.Field, p.There, p.Here)
				}
			}
		}
		t.Logf("%+v %+v", again.Summary.Check.Sums, again.Summary.Check.Pipeline)
	}

	// A record changed there is updated here, and only it.
	changed := upload(t, e, "salesforce.zip", sfBundle(t, 3, "2600000", false), 1<<20)
	must(e.LoadImport(ctx, ana, changed.ID, false, false))(t)
	drain(t, e)
	changed = must(e.RunOf(ctx, changed.ID))(t)
	if co := changed.Summary.Check.Objects[0]; co.Updated != 1 || co.Unchanged != 2 {
		t.Errorf("a changed record: %+v", co)
	}
	if g := must(e.Get(ctx, ana, "account", id("Account:001A"), []string{"annual_revenue"}))(t); g["annual_revenue"] != int64(260000000) {
		t.Errorf("Granite Works after the change: %v", g)
	}

	// The check catches a row dropped and an amount changed.
	dropped := upload(t, e, "salesforce.zip", sfBundle(t, 3, "2600000", true), 1<<20)
	must(e.LoadImport(ctx, ana, dropped.ID, false, false))(t)
	drain(t, e)
	dropped = must(e.RunOf(ctx, dropped.ID))(t)
	if dropped.Line != "13 of 14 rows came across, as 11 records. 2 need a look." {
		t.Errorf("with an account dropped: %q", dropped.Line)
	}
	if _, err := e.DB().Exec(`UPDATE opportunity SET amount = amount + 1 WHERE id = ?`, id("Opportunity:006A")); err != nil {
		t.Fatal(err)
	}
	if again := must(e.CheckImport(ctx, ana, r.ID))(t); !strings.HasSuffix(again.Line, "values differ.") && !strings.HasSuffix(again.Line, "1 value differs.") {
		t.Errorf("with an amount changed: %q", again.Line)
	}

	// Undo removes what the run made, and leaves what was changed here since.
	ok(t, e.Update(ctx, ana, "account", id("Account:001C"), map[string]any{"phone": "555-0100"}, nil))
	mine := must(e.Create(ctx, ana, "opportunity", map[string]any{"name": "Made here", "close_date": "2027-03-01", "account_id": id("Account:001B")}))(t)
	must(e.UndoImport(ctx, ana, r.ID))(t)
	drain(t, e)
	r = must(e.RunOf(ctx, r.ID))(t)
	// It says what went and what stayed, naming each kept record and why it stayed.
	u := r.Summary.Undo
	if r.State != "undone" || u == nil || u.Kept != 2 || u.KeptLine != "Kept 2 records changed here since, or that something here points at." || !strings.HasPrefix(u.Line, "Removed ") || strings.Contains(u.Line, "Kept") {
		t.Fatalf("after Undo: %s %+v", r.State, u)
	}
	if r.Line != u.Line {
		t.Errorf("undone, the run still says %q", r.Line)
	}
	stayed := map[int64]string{}
	for _, s := range u.Stayed {
		stayed[s.ID] = s.Why
		if s.Object != "account" || s.Name == "" {
			t.Errorf("kept: %+v", s)
		}
	}
	if len(stayed) != 2 || stayed[id("Account:001C")] != "changed" || stayed[id("Account:001B")] != "pointed at" {
		t.Errorf("kept: %+v", u.Stayed)
	}
	for ref, there := range map[string]bool{"Account:001A": false, "Account:001B": true, "Account:001C": true, "Opportunity:006A": false, "Project__c:a01A": false} {
		if n := e.countOf(t, `SELECT count(*) FROM external_ref WHERE ref = ?`, "salesforce:00Dtest:"+ref); (n == 1) != there {
			t.Errorf("after Undo %s is there: %v", ref, n == 1)
		}
	}
	if e.countOf(t, `SELECT count(*) FROM record WHERE id = ?`, mine) != 1 || e.countOf(t, `SELECT count(*) FROM item WHERE created_through = 'import'`) != 0 ||
		e.countOf(t, `SELECT count(*) FROM file WHERE name = 'contract.txt'`) != 0 {
		t.Error("Undo took what was made here, or left an item or a file")
	}
	_, err = e.UndoImport(ctx, ana, r.ID)
	refused(t, err, 409, "Only a move that has loaded can be undone.")
}

// Whatever a bundle holds, it is refused with a sentence and nothing is loaded.
func TestAHostileUploadIsRefused(t *testing.T) {
	e := moving(t)
	evil := zipped{"manifest.json": fmt.Sprintf(sfManifest, 1), "../../evil.ndjson": "x"}.bytes(t)
	r := upload(t, e, "evil.zip", evil, 100)
	if r.State != "failed" || !strings.Contains(r.Error, "points outside it") {
		t.Errorf("a zip that climbs out: %s %q", r.State, r.Error)
	}
	if _, err := e.Data.Stat("evil.ndjson"); err == nil {
		t.Error("an entry was written where it pointed")
	}
	_, err := e.StartImport(ctx, ana, "notes.pdf", 10)
	refused(t, err, 400, "Save it as one of those")
	_, err = e.StartImport(ctx, ana, "big.zip", base.ImportMost+1)
	refused(t, err, 400, "over 4 GB")
	r = must(e.StartImport(ctx, ana, "x.csv", 10))(t)
	_, err = e.AddImportPiece(ctx, ana, r.ID, 4, strings.NewReader("abc"))
	refused(t, err, 409, "The upload is at 0 bytes: send from there.")
	_, err = e.AddImportPiece(ctx, ana, r.ID, 0, strings.NewReader("more than ten bytes"))
	refused(t, err, 400, "more than the file was said to be")
	r = must(e.AddImportPiece(ctx, ana, r.ID, 0, strings.NewReader("a,b\n")))(t)
	// A page that was cut off asks where the upload is, and carries on from there.
	r = must(e.AddImportPiece(ctx, ana, r.ID, r.Received, strings.NewReader("1,2\n3,")))(t)
	if r.Received != 10 {
		t.Fatalf("received %d", r.Received)
	}
	drain(t, e)
	if r = must(e.RunOf(ctx, r.ID))(t); r.State != "mapping" {
		t.Errorf("a CSV sent in pieces: %s %q", r.State, r.Error)
	}
}

// A run's staging file is made as docs/SCHEMA.md's sql import block says.
func TestStagingIsTheDocument(t *testing.T) {
	doc, _ := os.ReadFile("../docs/SCHEMA.md")
	_, block, _ := strings.Cut(string(doc), "```sql import\n")
	block, _, _ = strings.Cut(block, "```")
	plain := func(s string) string {
		var out []string
		for _, line := range strings.Split(s, "\n") {
			line, _, _ = strings.Cut(line, "--")
			if line = strings.Join(strings.Fields(line), " "); line != "" {
				out = append(out, line)
			}
		}
		return strings.Join(out, " ")
	}
	if plain(block) != plain(base.StagingSQL) {
		t.Errorf("staging is made as\n%s\nand docs/SCHEMA.md says\n%s", plain(base.StagingSQL), plain(block))
	}
}

// A manifest that lies about counts or types misleads nothing: the check counts what came, and
// a value that is not what its field says is that row's refusal, with why.
func TestAManifestThatLies(t *testing.T) {
	e := moving(t)
	raw := zipped{
		"manifest.json": `{"version": 1, "source": "liar:1", "users": [], "objects": [{"name": "Account", "count": 5, "fields": [{"name": "Name", "type": "text"}, {"name": "AnnualRevenue", "type": "currency"}]}]}`,
		"objects/Account.ndjson": lines(map[string]any{"id": "1", "fields": map[string]any{"Name": "Honest", "AnnualRevenue": json.Number("10")}},
			map[string]any{"id": "2", "fields": map[string]any{"Name": "Liar", "AnnualRevenue": "lots"}}) + "{\"id\": \"1\", \"fields\": {\"Name\": \"Twice\"}}\n",
	}.bytes(t)
	r := upload(t, e, "liar.zip", raw, 64)
	must(e.LoadImport(ctx, ana, r.ID, false, false))(t)
	drain(t, e)
	r = must(e.RunOf(ctx, r.ID))(t)
	ch := r.Summary.Check
	if ch.Line != "1 of 5 records came across. 4 need a look." || len(ch.Refused) != 2 || ch.Refused[0].Name != "Liar" || !strings.Contains(ch.Refused[0].Note, "isn't money") || !strings.Contains(ch.Refused[1].Note, "same id") {
		t.Errorf("a manifest that lies: %q %+v", ch.Line, ch.Refused)
	}
}
