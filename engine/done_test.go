package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	base "github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/rich"
)

func whole() *int64 { return new(int64) }

// later moves the engine's clock on, then works every job that has come due.
func (e *Engine) later(t testing.TB, days int) {
	t.Helper()
	at := e.Now().AddDate(0, 0, days)
	e.Now = func() time.Time { return at }
	for range 1000 {
		did, err := e.Work(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !did {
			return
		}
	}
	t.Fatal("the jobs never finished")
}

func (e *Engine) has(t testing.TB, name string) bool {
	return e.count(t, `SELECT count(*) FROM sqlite_schema m LEFT JOIN pragma_table_info(m.name) p WHERE m.name = ?1 OR m.name || '.' || p.name = ?1`, name) > 0
}

func TestACustomFieldIsAddedRenamedAndRemoved(t *testing.T) {
	e := start(t)
	_, err := e.MakeField(ctx, ben, base.FieldSpec{Object: "account", Label: "Seats", Type: "number"})
	refused(t, err, 403, "Only an Admin")

	seats := must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Seats", Type: "number", Scale: whole(), Indexed: true, Tracked: true}))(t)
	if seats.Name != "seats__c" || seats.Column != "seats__c" || !e.has(t, "account.seats__c") || !e.has(t, "account__seats__c") {
		t.Fatalf("the field is %s in column %s", seats.Name, seats.Column)
	}
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Name: "double", Label: "Double", Type: "formula", Formula: "Seats__c * 2", FormulaType: "number"}))(t)
	_, err = e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Seats", Type: "text"})
	refused(t, err, 400, "Accounts already have a field called seats__c.")
	_, err = e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Loop", Type: "formula", Formula: "loop__c + 1", FormulaType: "number"})
	refused(t, err, 400, "")
	acme := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme", "seats__c": 20}))(t)
	ok(t, e.Update(ctx, ben, "account", acme, map[string]any{"seats__c": 21}, nil))
	if got := must(e.Get(ctx, ben, "account", acme, []string{"seats__c", "double__c"}))(t); got["seats__c"] != float64(21) || got["double__c"] != float64(42) {
		t.Errorf("a custom number and a formula over it: %v", got)
	}

	// Renamed: the column keeps its name, and the formula that named the field follows.
	ok(t, e.ChangeField(ctx, ana, "account", "seats__c", map[string]any{"name": "Licences", "label": "Licences"}))
	account := e.Catalog().ByName["account"]
	if f := account.Field("licences__c"); f == nil || f.Column != "seats__c" || account.Field("seats__c") != nil || account.Field("double__c").Formula != "licences__c * 2" {
		t.Fatalf("renamed: %+v, and the formula is %q", f, account.Field("double__c").Formula)
	}
	if got := must(e.Get(ctx, ben, "account", acme, []string{"licences__c", "double__c"}))(t); got["licences__c"] != float64(21) || got["double__c"] != float64(42) {
		t.Errorf("after the rename: %v", got)
	}
	// Its old name is free, and a field that takes it gets a column of its own.
	if again := must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Seats", Type: "text"}))(t); again.Column != "seats_2__c" {
		t.Errorf("the second seats__c is in column %s", again.Column)
	}

	// Removed: not while a formula names it; then gone at once, and back for 30 days.
	refused(t, e.RemoveField(ctx, ana, "account", "licences__c"), 400, "Licences is named in the formula of Double.")
	ok(t, e.RemoveField(ctx, ana, "account", "double__c"))
	ok(t, e.RemoveField(ctx, ana, "account", "licences__c"))
	_, err = e.Get(ctx, ben, "account", acme, []string{"licences__c"})
	refused(t, err, 400, "Accounts have no field called licences__c.")
	if !e.has(t, "account.seats__c") {
		t.Fatal("the column went with the field, and could not come back")
	}
	ok(t, e.RestoreField(ctx, ana, seats.ID))
	if got := must(e.Get(ctx, ben, "account", acme, []string{"licences__c"}))(t); got["licences__c"] != float64(21) {
		t.Errorf("restored: %v", got)
	}
	ok(t, e.RemoveField(ctx, ana, "account", "licences__c"))
	e.later(t, 29)
	if !e.has(t, "account.seats__c") {
		t.Fatal("the column was dropped before its 30 days")
	}
	e.later(t, 2)
	if e.has(t, "account.seats__c") || e.has(t, "account__seats__c") || e.count(t, `SELECT count(*) FROM _field WHERE id = ?`, seats.ID) != 0 ||
		e.count(t, `SELECT count(*) FROM field_history WHERE field_id = ?`, seats.ID) != 0 || e.Catalog().FieldByID[seats.ID] != nil {
		t.Error("30 days on, the field's column, index, history or row is still there")
	}
	if got := must(e.Get(ctx, ben, "account", acme, nil))(t); got["name"] != "Acme" {
		t.Errorf("the record after its field went: %v", got)
	}
	if n := e.count(t, `SELECT count(*) FROM setup_audit WHERE area = 'field'`); n != 8 {
		t.Errorf("%d lines in the Setup audit for 8 changes to fields", n)
	}
}

func TestACustomObject(t *testing.T) {
	e := start(t)
	project := must(e.MakeObject(ctx, ana, base.ObjectSpec{Label: "Project", Tab: "sales"}))(t)
	if project.Name != "project__c" || !e.has(t, "project__c") || !e.has(t, "project__c_gone") || len(project.Views) != 3 || len(project.Sections) != 1 {
		t.Fatalf("the object: %+v", project)
	}
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "project__c", Label: "Account", Type: "lookup", Lookup: "account"}))(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "project__c", Label: "Budget", Type: "currency"}))(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "project__c", Label: "Phase", Type: "picklist", Values: []base.Value{{Value: "Plan", Default: true}, {Value: "Build"}}}))(t)
	if !e.has(t, "project__c__account__c") {
		t.Error("a custom lookup has no index")
	}
	acme := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme"}))(t)
	dana := must(e.Create(ctx, ben, "contact", map[string]any{"last_name": "Reyes"}))(t)
	rollout := must(e.Create(ctx, ben, "project__c", map[string]any{"name": "Rollout", "account__c": acme, "budget__c": 5000000}))(t)
	if got := must(e.Get(ctx, ben, "project__c", rollout, nil))(t); got["account__c.name"] != "Acme" || got["phase__c"] != "Plan" || got["owner_id"] != int64(2) {
		t.Errorf("a project: %v", got)
	}
	var projects base.RelatedList
	for _, list := range must(e.Related(ctx, ben, "account", acme, 5))(t) {
		if list.Object == "project__c" {
			projects = list
		}
	}
	if projects.Field != "account__c" || projects.Count != 1 || projects.Records[0]["name"] != "Rollout" {
		t.Errorf("the account's projects: %+v", projects)
	}

	// A custom lookup is no foreign key: the engine checks it when it is written, and reads
	// it as blank once what it points at is gone.
	_, err := e.Create(ctx, ben, "project__c", map[string]any{"name": "Nowhere", "account__c": 424242})
	refused(t, err, 400, "Account: there's no such account")
	refused(t, e.Update(ctx, ben, "project__c", rollout, map[string]any{"account__c": dana}, nil), 400, "Account: there's no such account")
	ok(t, e.Delete(ctx, ben, "account", acme))
	if got := must(e.Get(ctx, ben, "project__c", rollout, []string{"account__c"}))(t); got["account__c"] != acme || got["account__c.name"] != nil {
		t.Errorf("a lookup to a record in the bin: %v", got)
	}
	e.later(t, 31)
	if got := must(e.Get(ctx, ben, "project__c", rollout, []string{"account__c"}))(t); got["account__c"] != nil {
		t.Errorf("a custom lookup to a purged record was not emptied: %v", got)
	}

	// Numbered records, each number given once however many are made at once.
	must(e.MakeObject(ctx, ana, base.ObjectSpec{Label: "Ticket", NameFormat: "T-{000}"}))(t)
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := e.Create(ctx, ben, "ticket__c", nil); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if n := e.count(t, `SELECT count(DISTINCT name) FROM ticket__c WHERE name GLOB 'T-0[0-9][0-9]'`); n != 20 {
		t.Errorf("%d different numbers for 20 tickets", n)
	}

	// Removed: gone from the catalog at once; 30 days on its records, table and rows go.
	ok(t, e.RemoveObject(ctx, ana, "project__c"))
	if _, err := e.List(ctx, ben, base.Query{Object: "project__c"}); err == nil {
		t.Error("a removed object is still listed")
	}
	ok(t, e.RestoreObject(ctx, ana, "project__c"))
	if page := must(e.List(ctx, ben, base.Query{Object: "project__c"}))(t); len(page.Records) != 1 {
		t.Error("a restored object lost its records")
	}
	ok(t, e.RemoveObject(ctx, ana, "project__c"))
	e.later(t, 31)
	if e.has(t, "project__c") || e.count(t, `SELECT count(*) FROM _object WHERE name = 'project__c'`)+e.count(t, `SELECT count(*) FROM record WHERE id = ?`, rollout) != 0 {
		t.Error("30 days on, the object's table, row or records are still there")
	}
}

// A master-detail is a lookup that is always filled in and goes to the bin with its parent:
// deleted with it, and back with it.
func TestAMasterDetailGoesWithItsParent(t *testing.T) {
	e := start(t)
	must(e.MakeObject(ctx, ana, base.ObjectSpec{Label: "Site visit", NameFormat: "SV-{0000}"}))(t)
	field := must(e.MakeField(ctx, ana, base.FieldSpec{Object: "site_visit__c", Label: "Account", Type: "lookup", Lookup: "account", OnDelete: "cascade", Required: true}))(t)
	if field.OnDelete != "cascade" || !field.Required {
		t.Fatalf("the field: %+v", field)
	}
	_, err := e.Create(ctx, ben, "site_visit__c", nil)
	refused(t, err, 400, "Account")
	acme := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme"}))(t)
	visit := must(e.Create(ctx, ben, "site_visit__c", map[string]any{"account__c": acme}))(t)
	ok(t, e.Delete(ctx, ben, "account", acme))
	if _, err := e.Get(ctx, ben, "site_visit__c", visit, nil); err == nil {
		t.Error("the visit stayed when its account was deleted")
	}
	ok(t, e.Restore(ctx, ben, acme))
	if got := must(e.Get(ctx, ben, "site_visit__c", visit, []string{"account__c"}))(t); got["account__c"] != acme {
		t.Errorf("the visit came back without its account: %v", got)
	}
}

func TestHistory(t *testing.T) {
	e := start(t)
	opp := must(e.Create(ctx, ben, "opportunity", map[string]any{"name": "Acme", "close_date": "2027-01-31", "amount": 100000}))(t)
	ok(t, e.ChangeField(ctx, ana, "opportunity", "description", map[string]any{"is_tracked": true}))
	claude := *ben
	claude.Through = "Claude"
	ok(t, e.Update(ctx, &claude, "opportunity", opp, map[string]any{"stage_id": "2", "amount": 250000, "next_step": "Call", "description": "Long", "owner_id": 1}, nil))
	ok(t, e.Update(ctx, ben, "opportunity", opp, map[string]any{"next_step": "Call"}, nil)) // changes nothing: writes nothing
	var lines []string
	for _, p := range must(e.History(ctx, ben, "opportunity", opp))(t) {
		lines = append(lines, fmt.Sprintf("%s %s %v>%v by %v through %v", p.Event, p.Field, p.Old, p.New, p.ByName, p.Via))
	}
	want := []string{"changed description <nil>><nil> by Ben Hale through Claude", "changed amount 100000>250000 by Ben Hale through Claude",
		"changed stage_id 1>2 by Ben Hale through Claude", "changed owner_id 2>1 by Ben Hale through Claude"}
	if fmt.Sprint(lines) != fmt.Sprint(want) {
		t.Errorf("history:\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
}

func TestTheBinRestoreAndPurge(t *testing.T) {
	e := start(t)
	// What a line comes to is worked out by a step of the sales objects' own, not yet here: one of the test's stands in.
	e.Before("opportunity_line_item", func(_ context.Context, _ *sql.Tx, ch *base.Change) error {
		quantity, _ := ch.Values["quantity"].(float64)
		price, _ := ch.Values["unit_price"].(int64)
		ch.Values["total"] = int64(max(quantity, 1)) * price
		return nil
	})
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Tax Id", Type: "text", Unique: true}))(t)
	acme := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme", "tax_id__c": "84-123"}))(t)
	globex := must(e.Create(ctx, ben, "account", map[string]any{"name": "Globex"}))(t)
	dana := must(e.Create(ctx, ben, "contact", map[string]any{"last_name": "Reyes", "account_id": acme}))(t)
	opp := must(e.Create(ctx, ben, "opportunity", map[string]any{"name": "Seats", "account_id": acme, "close_date": "2027-01-31"}))(t)
	line := must(e.Create(ctx, ben, "opportunity_line_item", map[string]any{"name": "Seat", "opportunity_id": opp, "quantity": 40, "unit_price": 11000}))(t)
	extra := must(e.Create(ctx, ben, "opportunity_line_item", map[string]any{"name": "Onboarding", "opportunity_id": opp, "unit_price": 50000}))(t)
	task := must(e.Create(ctx, ben, "task", map[string]any{"subject": "Call Dana", "who_id": dana, "what_id": opp}))(t)
	amount := func() any { return must(e.Get(ctx, ben, "opportunity", opp, []string{"amount"}))(t)["amount"] }
	if amount() != int64(490000) {
		t.Fatalf("the amount is %v: the sum of its lines is 490000", amount())
	}

	// A line deleted by itself is gone for good, and the amount follows.
	ok(t, e.Delete(ctx, ben, "opportunity_line_item", extra))
	if amount() != int64(440000) || e.count(t, `SELECT count(*) FROM record WHERE id = ?`, extra) != 0 {
		t.Errorf("after a line was removed the amount is %v", amount())
	}

	// The key that says restrict: an account with cases stays.
	if _, err := e.DB().Exec(fmt.Sprintf(`INSERT INTO conversation (id, kind) VALUES (1, 'case'); INSERT INTO record (id, object_id, name) VALUES (900, 17, '00000001');
		INSERT INTO support_case (id, number, stage_id, account_id, conversation_id) VALUES (900, '00000001', 8, %d, 1)`, globex)); err != nil {
		t.Fatal(err)
	}
	refused(t, e.Delete(ctx, ben, "account", globex), 400, "Globex can't be deleted while other records point at it.")

	// An account takes its contacts and opportunities with it, and they their lines.
	ok(t, e.Delete(ctx, ben, "account", acme))
	if n := e.count(t, `SELECT count(*) FROM record WHERE deleted_at IS NOT NULL AND (id = ?1 OR deleted_with_id = ?1)`, acme); n != 4 {
		t.Errorf("%d records went to the bin with the account, of 4 (itself, a contact, an opportunity, a line)", n)
	}
	for object, id := range map[string]int64{"account": acme, "contact": dana, "opportunity": opp, "opportunity_line_item": line} {
		if _, err := e.Get(ctx, ben, object, id, nil); err == nil {
			t.Errorf("a deleted %s is still read", object)
		}
	}
	if got := must(e.Get(ctx, ben, "task", task, []string{"who_id", "what_id"}))(t); got["who_id.name"] != nil || got["what_id.name"] != nil {
		t.Errorf("a task still names what is in the bin: %v", got)
	}
	bin := must(e.List(ctx, ben, base.Query{Object: "record", Bin: true, Fields: []string{"name"}}))(t)
	if len(bin.Records) != 1 || bin.Records[0]["name"] != "Acme" {
		t.Errorf("the bin lists what was deleted, without what went with it: %v", bin.Records)
	}
	if hits := must(e.Find(ctx, ben, "acme reyes seats", "", false, 10))(t); len(hits) != 0 {
		t.Errorf("search finds what is in the bin: %v", hits)
	}
	// Its unique value stays its own.
	_, err := e.Create(ctx, ben, "account", map[string]any{"name": "Acme again", "tax_id__c": "84-123"})
	refused(t, err, 400, "Tax Id: Acme, which is in the Recycle Bin, has this value.")
	refused(t, e.Update(ctx, ben, "account", acme, map[string]any{"name": "x"}, nil), 404, "There's no such account.")
	refused(t, e.Restore(ctx, ben, dana), 404, "That isn't in the Recycle Bin.")

	ok(t, e.Restore(ctx, ben, acme))
	if n := e.count(t, `SELECT count(*) FROM record WHERE deleted_at IS NOT NULL OR deleted_with_id IS NOT NULL`); n != 0 || amount() != int64(440000) {
		t.Errorf("after the restore %d records are still deleted, and the amount is %v", n, amount())
	}
	past := must(e.History(ctx, ben, "account", acme))(t)
	if len(past) != 2 || past[0].Event != "restored" || past[1].Event != "deleted" {
		t.Errorf("the account's history: %+v", past)
	}

	// 30 days in the bin, then gone for good, with everything that hung on it.
	ok(t, e.Delete(ctx, ben, "account", acme))
	e.later(t, 29)
	if e.count(t, `SELECT count(*) FROM record WHERE id = ?`, acme) != 1 {
		t.Fatal("purged before its 30 days")
	}
	e.later(t, 2)
	if n := e.count(t, `SELECT (SELECT count(*) FROM record WHERE id IN (?1, ?2, ?3, ?4)) + (SELECT count(*) FROM person WHERE id = ?2) +
		(SELECT count(*) FROM field_history WHERE record_id = ?1) + (SELECT count(*) FROM search WHERE search MATCH 'acme OR reyes OR seats')`, acme, dana, opp, line); n != 0 {
		t.Errorf("%d rows of a purged account, its contact, its opportunity, their history or their search rows are left", n)
	}
	if got := must(e.Get(ctx, ben, "task", task, []string{"who_id", "what_id"}))(t); got["who_id"] != nil || got["what_id"] != nil {
		t.Errorf("the task's lookups after the purge: %v", got)
	}
	if n := e.count(t, `SELECT count(*) FROM pragma_foreign_key_check`); n != 0 {
		t.Errorf("%d rows point at nothing", n)
	}
}

func TestSearch(t *testing.T) {
	e := start(t)
	acme := must(e.Create(ctx, ben, "account", map[string]any{"name": "Açme Supply", "phone": "307-555-0100", "billing_city": "Laramie"}))(t)
	dana := must(e.Create(ctx, ben, "lead", map[string]any{"first_name": "Dana", "last_name": "Reyes", "email": "dana@acme.example", "company": "Acme Supply"}))(t)
	must(e.Create(ctx, ben, "account", map[string]any{"name": "Globex"}))(t)
	found := func(words, object string, names bool) string {
		var got []string
		for _, h := range must(e.Find(ctx, ben, words, object, names, 10))(t) {
			got = append(got, fmt.Sprintf("%s %d", h.Object, h.ID))
		}
		return strings.Join(got, ", ")
	}
	for _, tc := range []struct {
		words, object string
		names         bool
		want          string
	}{
		{"acme", "", false, fmt.Sprintf("account %d, lead %d", acme, dana)}, // a name outranks a field; accents fold
		{"ACME sup", "account", false, fmt.Sprintf("account %d", acme)},
		{"laramie", "", false, fmt.Sprintf("account %d", acme)},
		{"dana@acme.example", "", false, fmt.Sprintf("lead %d", dana)},
		{"rey", "person", true, fmt.Sprintf("lead %d", dana)},
		{"acm", "account", true, fmt.Sprintf("account %d", acme)},
		{"laramie", "account", true, ""}, // type-ahead is on names
		{"acme", "contact", false, ""},
		{`"*) OR x:`, "", false, ""},
		{"ana", "user", true, "user 1"},
	} {
		if got := found(tc.words, tc.object, tc.names); got != tc.want {
			t.Errorf("%q in %q: found %q, want %q", tc.words, tc.object, got, tc.want)
		}
	}
	ok(t, e.Update(ctx, ben, "account", acme, map[string]any{"name": "Initech", "billing_city": "Cheyenne"}, nil))
	if found("acme laramie", "account", false) != "" || found("initech cheyenne", "", false) != fmt.Sprintf("account %d", acme) {
		t.Error("search did not follow a change")
	}
	page := must(e.List(ctx, ben, base.Query{Object: "lead", Words: "reyes", Fields: []string{"name", "company"}}))(t)
	if len(page.Records) != 1 || page.Records[0]["company"] != "Acme Supply" {
		t.Errorf("a list narrowed by words: %v", page.Records)
	}
	// What becomes searchable is indexed by a job.
	ok(t, e.ChangeField(ctx, ana, "lead", "title", map[string]any{"is_searchable": false}))
	ok(t, e.ChangeField(ctx, ana, "account", "description", map[string]any{"is_searchable": true}))
	ok(t, e.Update(ctx, ben, "account", acme, map[string]any{"description": "Makers of anvils"}, nil))
	e.later(t, 0)
	if found("anvils", "", false) != fmt.Sprintf("account %d", acme) {
		t.Error("a field made searchable is not searched")
	}
}

func TestMerge(t *testing.T) {
	e := start(t)
	must(e.MakeObject(ctx, ana, base.ObjectSpec{Label: "Project"}))(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "project__c", Label: "Account", Type: "lookup", Lookup: "account"}))(t)
	keep := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme", "phone": "1"}))(t)
	lose := must(e.Create(ctx, ben, "account", map[string]any{"name": "ACME Supply Inc", "website": "acme.example", "parent_id": keep}))(t)
	dana := must(e.Create(ctx, ben, "contact", map[string]any{"last_name": "Reyes", "account_id": lose}))(t)
	project := must(e.Create(ctx, ben, "project__c", map[string]any{"name": "Rollout", "account__c": lose}))(t)
	task := must(e.Create(ctx, ben, "task", map[string]any{"subject": "Call", "what_id": lose}))(t)
	if _, err := e.DB().Exec(fmt.Sprintf(`INSERT INTO tag (id, name) VALUES (1, 'vip'); INSERT INTO record_tag (record_id, tag_id) VALUES (%[1]d, 1), (%[2]d, 1);
		INSERT INTO external_ref (ref, record_id) VALUES ('salesforce:00D:Account:001', %[2]d); INSERT INTO account_domain (domain, account_id) VALUES ('acme.example', %[2]d);
		INSERT INTO follower (record_id, user_id) VALUES (%[2]d, 3)`, keep, lose)); err != nil {
		t.Fatal(err)
	}
	refused(t, e.Merge(ctx, ben, "account", keep, keep, nil), 400, "two different")
	refused(t, e.Merge(ctx, ben, "account", keep, dana, nil), 404, "There's no such account.")
	ok(t, e.Merge(ctx, ben, "account", keep, lose, map[string]any{"website": "acme.example"}))

	for what, n := range map[string]int{
		"the record that went, kept only to undo": e.count(t, `SELECT count(*) FROM record WHERE id = ? AND deleted_with_id IS NOT id`, lose),
		"what still points at it":                 e.count(t, `SELECT (SELECT count(*) FROM person WHERE account_id = ?1) + (SELECT count(*) FROM project__c WHERE account__c = ?1) + (SELECT count(*) FROM task WHERE what_id = ?1)`, lose),
		"a tag both had, twice":                   e.count(t, `SELECT count(*) FROM record_tag WHERE record_id = ?`, keep) - 1,
		"its ref to the other system":             e.count(t, `SELECT count(*) FROM external_ref WHERE record_id = ?`, keep) - 1,
		"its domain and its follower":             e.count(t, `SELECT (SELECT count(*) FROM account_domain WHERE account_id = ?1) + (SELECT count(*) FROM follower WHERE record_id = ?1)`, keep) - 2,
		"a parent that is itself":                 e.count(t, `SELECT count(*) FROM account WHERE id = parent_id`),
		"rows pointing at nothing":                e.count(t, `SELECT count(*) FROM pragma_foreign_key_check`),
		"a line of history that says so":          e.count(t, `SELECT count(*) FROM field_history WHERE record_id = ? AND event = 'merged' AND old_value = ?`, keep, fmt.Sprintf("%d ACME Supply Inc", lose)) - 1,
	} {
		if n != 0 {
			t.Errorf("%s: off by %d", what, n)
		}
	}
	for object, id := range map[string]int64{"contact": dana, "project__c": project, "task": task} {
		got := must(e.Get(ctx, ben, object, id, nil))(t)
		if got["account_id.name"] != "Acme" && got["account__c.name"] != "Acme" && got["what_id.name"] != "Acme" {
			t.Errorf("the %s does not point at the account that stayed: %v", object, got)
		}
	}
	if got := must(e.Get(ctx, ben, "account", keep, []string{"website", "phone"}))(t); got["website"] != "https://acme.example" || got["phone"] != "1" {
		t.Errorf("the account that stayed: %v", got)
	}
	if hits := must(e.Find(ctx, ben, "supply", "", false, 10))(t); len(hits) != 0 {
		t.Errorf("search still finds the record that went: %v", hits)
	}
}

func TestTwoPeopleEditingOneRecord(t *testing.T) {
	e := start(t)
	opp := must(e.Create(ctx, ben, "opportunity", map[string]any{"name": "Acme", "close_date": "2027-01-31", "amount": 100000}))(t)
	// Both open it. Ana saves an amount; Ben, who still sees the old one, then saves his.
	ok(t, e.Update(ctx, ana, "opportunity", opp, map[string]any{"amount": 200000}, map[string]any{"amount": 100000}))
	err := e.Update(ctx, ben, "opportunity", opp, map[string]any{"amount": 300000, "next_step": "Call"}, map[string]any{"amount": 100000, "next_step": nil})
	refused(t, err, 409, "Amount was changed while you were editing: it is now 200000.")
	if f := err.(*base.Error).Fields; len(f) != 1 || f[0].Field != "amount" {
		t.Errorf("the clash is tied to %v", f)
	}
	got := must(e.Get(ctx, ben, "opportunity", opp, []string{"amount", "next_step"}))(t)
	if got["amount"] != int64(200000) || got["next_step"] != nil {
		t.Errorf("a refused save changed something: %v", got)
	}
	// Another field of the same record is no clash, nor is saving what is already there.
	ok(t, e.Update(ctx, ben, "opportunity", opp, map[string]any{"next_step": "Call"}, map[string]any{"next_step": nil}))
	ok(t, e.Update(ctx, ben, "opportunity", opp, map[string]any{"amount": 200000}, map[string]any{"amount": 100000}))
	// A stage is seen by its name as well as its id, and a was that is no value is refused, not passed over.
	ok(t, e.Update(ctx, ana, "opportunity", opp, map[string]any{"stage_id": "Qualification"}, map[string]any{"stage_id": "Prospecting"}))
	refused(t, e.Update(ctx, ben, "opportunity", opp, map[string]any{"stage_id": "Closed Won"}, map[string]any{"stage_id": "Prospecting"}), 409, "Stage was changed")
	refused(t, e.Update(ctx, ben, "opportunity", opp, map[string]any{"stage_id": "Closed Won"}, map[string]any{"stage_id": "Nowhere"}), 400, "Read the record again")
	if page := must(e.List(ctx, ben, base.Query{Object: "opportunity", Filters: []base.Filter{{Field: "stage_id", Op: "=", Value: "qualification"}}}))(t); len(page.Records) != 1 {
		t.Errorf("a filter on a stage by its name found %d", len(page.Records))
	}

	// Many at once: every save lands, and none is lost.
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "opportunity", Label: "Touches", Type: "number", Scale: whole()}))(t)
	var wg sync.WaitGroup
	made := make([]int64, 30)
	for i := range made {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id, err := e.Create(ctx, ben, "opportunity", map[string]any{"name": fmt.Sprint("Deal ", i), "close_date": "2027-01-31"})
			if err == nil {
				err = e.Update(ctx, ana, "opportunity", id, map[string]any{"touches__c": i}, nil)
			}
			if err != nil {
				t.Error(err)
			}
			made[i] = id
		}()
	}
	wg.Wait()
	if n := e.count(t, `SELECT count(*) FROM opportunity o JOIN record r ON r.id = o.id JOIN search s ON s.rowid = o.id WHERE o.touches__c IS NOT NULL AND r.updated_by = 1`); n != 30 {
		t.Errorf("%d of 30 opportunities made and changed at once are whole", n)
	}
}

func TestReconcileRunsTwice(t *testing.T) {
	e := start(t)
	must(e.MakeObject(ctx, ana, base.ObjectSpec{Label: "Project"}))(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "project__c", Label: "Account", Type: "lookup", Lookup: "account"}))(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "project__c", Label: "Done", Type: "checkbox"}))(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "lead", Label: "Region", Type: "picklist", Indexed: true}))(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "contact", Label: "Region", Type: "text", Unique: true}))(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Gone", Type: "text"}))(t)
	ok(t, e.RemoveField(ctx, ana, "account", "gone__c"))
	if n := must(e.Reconcile(ctx))(t); n != 0 {
		t.Fatalf("with everything in place reconcile made %d things", n)
	}
	// Tables, columns, indexes and a trigger go missing behind the catalog's back, as when
	// only the rows of one install are copied into another.
	if _, err := e.DB().Exec(`DROP TABLE project__c; DROP INDEX person__region__c; DROP INDEX person__region_2__c__u; ALTER TABLE person DROP COLUMN region__c;
		DROP TRIGGER account_gone; ALTER TABLE account DROP COLUMN gone__c`); err != nil {
		t.Fatal(err)
	}
	var path string
	e.DB().QueryRow(`SELECT file FROM pragma_database_list WHERE name = 'main'`).Scan(&path)
	e = reopen(t, path)
	for _, made := range []string{"project__c", "project__c.name", "project__c.account__c", "project__c.done__c", "project__c_gone", "person.region__c", "account_gone"} {
		if !e.has(t, made) {
			t.Errorf("reconcile did not make %s", made)
		}
	}
	if e.has(t, "account.gone__c") {
		t.Error("reconcile made the column of a field that is in Setup's bin")
	}
	id := must(e.Create(ctx, ben, "project__c", map[string]any{"name": "Rollout"}))(t)
	if got := must(e.Get(ctx, ben, "project__c", id, nil))(t); got["done__c"] != false {
		t.Errorf("a rebuilt table's record: %v", got)
	}
	// The missing indexes are a job each, and until a unique one is back the engine checks.
	must(e.Create(ctx, ben, "contact", map[string]any{"last_name": "Reyes", "region__c": "West"}))(t)
	_, err := e.Create(ctx, ben, "contact", map[string]any{"last_name": "Li", "region__c": "West"})
	refused(t, err, 400, "Another contact already has this Region.")
	e.later(t, 0)
	for _, index := range []string{"project__c__account__c", "person__region__c", "person__region_2__c__u"} {
		if !e.has(t, index) {
			t.Errorf("the job did not make the index %s", index)
		}
	}
	if n := must(e.Reconcile(ctx))(t); n != 0 {
		t.Errorf("run again, reconcile made %d things", n)
	}
}

func TestFieldTypes(t *testing.T) {
	e := start(t)
	for _, f := range []base.FieldSpec{
		{Label: "Note", Type: "text", Length: 10}, {Label: "Story", Type: "long_text"}, {Label: "Pitch", Type: "rich_text"}, {Label: "Score", Type: "number", Scale: whole()},
		{Label: "Ratio", Type: "number"}, {Label: "Fee", Type: "currency"}, {Label: "Share", Type: "percent"}, {Label: "Renewal", Type: "date"}, {Label: "Seen", Type: "datetime"},
		{Label: "Vip", Type: "checkbox"}, {Label: "Tier", Type: "picklist", Values: []base.Value{{Value: "gold", Label: "Gold"}, {Value: "silver", Label: "Silver"}}},
		{Label: "Likes", Type: "multi_picklist", Values: []base.Value{{Value: "Tea"}, {Value: "Coffee"}, {Value: "Water"}}}, {Label: "Billing Email", Type: "email"},
		{Label: "Fax", Type: "phone"}, {Label: "Blog", Type: "url"}, {Label: "Partner", Type: "lookup", Lookup: "account"}, {Label: "Csm", Type: "lookup", Lookup: "user"},
		{Label: "Ref", Type: "auto_number", Format: "A-{0000}"},
		{Label: "Deals", Type: "rollup", Rollup: &base.Rollup{Fn: "count", Object: "opportunity", Lookup: "account_id"}},
		{Label: "Biggest", Type: "rollup", Rollup: &base.Rollup{Fn: "max", Object: "opportunity", Lookup: "account_id", Field: "amount"}},
		{Label: "Open Value", Type: "rollup", Rollup: &base.Rollup{Fn: "sum", Object: "opportunity", Lookup: "account_id", Field: "amount", Filter: `NOT(IsClosed)`}},
		{Label: "Named Won", Type: "rollup", Rollup: &base.Rollup{Fn: "count", Object: "opportunity", Lookup: "account_id", Filter: `CONTAINS(LOWER(Name), "won")`}},
		{Label: "Per Head", Type: "formula", FormulaType: "currency", Formula: "AnnualRevenue / NumberOfEmployees"},
		{Label: "Renews Soon", Type: "formula", FormulaType: "checkbox", Formula: "Renewal__c - TODAY() < 30"},
	} {
		f.Object = "account"
		must(e.MakeField(ctx, ana, f))(t)
	}
	partner := must(e.Create(ctx, ben, "account", map[string]any{"name": "Partner"}))(t)
	sent := map[string]any{"name": "Acme", "note__c": " hello ", "story__c": "Once\nupon", "score__c": 7.4, "ratio__c": "1.25", "fee__c": 1250, "share__c": 12.5,
		"pitch__c":   `<p onclick="x()">Hi <b>there</b><script>alert(1)</script> <a href="javascript:alert(1)">bad</a> <a href="https://acme.example/?a=1&amp;b=2">good</a> 1 < 2<img src=x onerror=y>`,
		"renewal__c": e.Now().AddDate(0, 0, 10).Format(time.DateOnly), "seen__c": "2026-12-05T08:04:05-07:00", "vip__c": true, "tier__c": "Gold",
		"likes__c": []any{"Water", "Tea"}, "billing_email__c": "AP@Acme.example", "fax__c": "+1 (307) 555-0100", "blog__c": "acme.example/blog",
		"partner__c": partner, "csm__c": 3, "annual_revenue": 100000000, "employees": 40}
	acme := must(e.Create(ctx, ben, "account", sent))(t)
	for _, amount := range []any{500000, 200000, nil} {
		must(e.Create(ctx, ben, "opportunity", map[string]any{"name": "Deal", "account_id": acme, "close_date": "2027-01-31", "amount": amount}))(t)
	}
	won := must(e.Create(ctx, ben, "opportunity", map[string]any{"name": "Won", "account_id": acme, "close_date": "2027-01-31", "amount": 900000}))(t)
	ok(t, e.Update(ctx, ben, "opportunity", won, map[string]any{"stage_id": "Closed Won"}, nil))
	got := must(e.Get(ctx, ben, "account", acme, nil))(t)
	raw, _ := json.Marshal(got)
	for field, want := range map[string]any{"note__c": "hello", "story__c": "Once\nupon", "score__c": float64(7), "ratio__c": 1.25, "fee__c": int64(1250), "share__c": 12.5,
		"seen__c": "2026-12-05T15:04:05Z", "vip__c": true, "tier__c": "gold", "billing_email__c": "ap@acme.example", "fax__c": "+1 (307) 555-0100",
		"blog__c": "https://acme.example/blog", "partner__c.name": "Partner", "csm__c.name": "Cy Marsh", "ref__c": "A-0002", "deals__c": int64(4),
		"biggest__c": float64(900000), "open_value__c": int64(700000), "named_won__c": int64(1), "per_head__c": int64(2500000), "renews_soon__c": true} {
		if got[field] != want {
			t.Errorf("%s is %#v, want %#v", field, got[field], want)
		}
	}
	if pitch := rich.Stored(string(got["pitch__c"].(json.RawMessage))).HTML(rich.View{}); pitch != `<p>Hi <strong>there</strong> bad <a href="https://acme.example/?a=1&amp;b=2" rel="noopener noreferrer" target="_blank">good</a> 1 &lt; 2</p>` {
		t.Errorf("a rich text is %s", pitch)
	}
	if !strings.Contains(string(raw), `"likes__c":["Tea","Water"]`) {
		t.Errorf("a multi-select is its values in the list's order: %s", raw)
	}
	for field, bad := range map[string]any{"note__c": "eleven chars", "score__c": "many", "fee__c": 12.5, "renewal__c": "2026-02-30", "seen__c": "yesterday", "vip__c": "maybe",
		"tier__c": "bronze", "likes__c": []any{"Tea", "Gin"}, "billing_email__c": "nobody", "fax__c": "call me", "blog__c": "not a site", "partner__c": "Partner",
		"csm__c": 99, "ref__c": "A-9", "deals__c": 3, "per_head__c": 1} {
		err := e.Update(ctx, ben, "account", acme, map[string]any{field: bad}, nil)
		if refusal, is := err.(*base.Error); !is || refusal.Status != 400 || len(refusal.Fields) != 1 || refusal.Fields[0].Field != field {
			t.Errorf("%s set to %v: %v", field, bad, err)
		}
	}
	// Each can be a filter, a sort and a column.
	page := must(e.List(ctx, ben, base.Query{Object: "account", Fields: []string{"name", "per_head__c", "deals__c"}, Sort: []string{"-open_value__c", "renewal__c"},
		Filters: []base.Filter{{Field: "likes__c", Op: "includes", Value: "Tea"}, {Field: "vip__c", Op: "=", Value: true}, {Field: "renews_soon__c", Op: "=", Value: true}, {Field: "share__c", Op: ">", Value: 12}, {Field: "tier__c", Op: "in", Value: []any{"gold"}},
			{Field: "seen__c", Op: "=", Value: "2026-12-05T15:04:05Z"}, {Field: "note__c", Op: "starts", Value: "he"}, {Field: "story__c", Op: "contains", Value: "UPON"}, {Field: "csm__c", Op: "=", Value: 3}, {Field: "fax__c", Op: "not_blank", Value: nil}}}))(t)
	if len(page.Records) != 1 || page.Records[0]["id"] != acme {
		t.Errorf("filters on every type found %v", page.Records)
	}
}

func TestPagesByKey(t *testing.T) {
	e := start(t)
	want := map[int64]bool{}
	for i := range 120 {
		values := map[string]any{"name": fmt.Sprintf("Account %03d", i%40), "employees": i % 7}
		if i%5 == 0 {
			values["employees"] = nil
		}
		want[must(e.Create(ctx, ben, "account", values))(t)] = true
	}
	for _, sort := range [][]string{nil, {"-name"}, {"employees"}, {"-employees"}, {"-employees", "name"}, {"-updated_at"}, {"owner_id", "-employees"}} {
		seen, order := map[int64]bool{}, []string{}
		q := base.Query{Object: "account", Fields: []string{"name", "employees"}, Sort: sort, Limit: 17}
		for pages := 0; ; pages++ {
			page := must(e.List(ctx, ben, q))(t)
			for _, r := range page.Records {
				if seen[r["id"].(int64)] {
					t.Fatalf("sorted by %v, record %v is on two pages", sort, r["id"])
				}
				seen[r["id"].(int64)] = true
				order = append(order, fmt.Sprintf("%v/%v", r["employees"], r["name"]))
			}
			if q.After = page.Next; q.After == "" || pages > 20 {
				break
			}
		}
		whole := must(e.List(ctx, ben, base.Query{Object: "account", Fields: []string{"name", "employees"}, Sort: sort, Limit: 200}))(t)
		var all []string
		for _, r := range whole.Records {
			all = append(all, fmt.Sprintf("%v/%v", r["employees"], r["name"]))
		}
		if len(seen) != len(want) || fmt.Sprint(order) != fmt.Sprint(all) {
			t.Errorf("sorted by %v, the pages hold %d of %d records, or in another order than one page of all", sort, len(seen), len(want))
		}
		q.Skip = 40
		if page := must(e.List(ctx, ben, q))(t); len(page.Records) != q.Limit || page.Records[0]["id"] != whole.Records[40]["id"] {
			t.Errorf("sorted by %v, a page after 40 others begins elsewhere", sort)
		}
	}
}

// A validation rule is a formula that refuses a save with its own sentence, beside its
// field; a default fills what a new record was not given, as a value or as a formula.
func TestRulesAndDefaults(t *testing.T) {
	e := start(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "opportunity", Label: "Terms", Type: "text", Default: "Net 30"}))(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "opportunity", Label: "Review On", Type: "date", Default: "=TODAY() + 30"}))(t)
	if _, err := e.DB().Exec(`INSERT INTO _validation_rule (object_id, name, criteria, message, field_id) SELECT o.id, 'Up only',
		'AND(NOT(ISNEW()), ISCHANGED(Amount), Amount < PRIORVALUE(Amount))', 'An amount only goes up.', f.id
		FROM _object o JOIN _field f ON f.object_id = o.id AND f.name = 'amount' WHERE o.name = 'opportunity'`); err != nil {
		t.Fatal(err)
	}
	ok(t, e.Load(ctx))
	// A default is read when it is saved, as a new record will read it.
	refused(t, second(e.MakeField(ctx, ana, base.FieldSpec{Object: "opportunity", Label: "Seats", Type: "number", Default: "lots"})), 400, "Seats must be a number.")
	refused(t, second(e.MakeField(ctx, ana, base.FieldSpec{Object: "opportunity", Label: "Due", Type: "date", Default: "=Nope__c + 1"})), 400, "The default of Due")
	refused(t, second(e.MakeField(ctx, ana, base.FieldSpec{Object: "opportunity", Label: "Tier", Type: "picklist", Values: []base.Value{{Value: "Gold", Active: true}}, Default: "Lead"})), 400, "Tier must be one of: Gold.")
	refused(t, e.ChangeField(ctx, ana, "opportunity", "review_on__c", map[string]any{"default_value": "soon"}), 400, "Review On must be a day")
	opp := must(e.Create(ctx, ben, "opportunity", map[string]any{"name": "Seats", "close_date": "2027-01-31", "amount": 100000}))(t)
	got := must(e.Get(ctx, ben, "opportunity", opp, []string{"terms__c", "review_on__c"}))(t)
	if got["terms__c"] != "Net 30" || got["review_on__c"] != e.Now().UTC().AddDate(0, 0, 30).Format(time.DateOnly) {
		t.Errorf("a new record's defaults: %v", got)
	}
	err := e.Update(ctx, ben, "opportunity", opp, map[string]any{"amount": 90000, "next_step": "Call"}, nil)
	refused(t, err, 400, "An amount only goes up.")
	if f := err.(*base.Error).Fields; len(f) != 1 || f[0].Field != "amount" {
		t.Errorf("the rule's sentence is beside %v", f)
	}
	ok(t, e.Update(ctx, ben, "opportunity", opp, map[string]any{"amount": 110000, "next_step": "Call"}, nil))

	// Saved through Setup: by an Admin, read before it is kept, and in the catalog for Admins only.
	rule := base.Rule{Name: "A reason to lose", Criteria: `AND(ISPICKVAL(StageName, "Closed Lost"), ISBLANK(Next_Step))`, Message: "Say why it was lost.", Field: "next_step", Active: true}
	refused(t, second(e.SaveRule(ctx, ben, "opportunity", rule)), 403, "Only an Admin")
	for bad, says := range map[string]string{"Amount +": "", "Amount": "", "Nope__c > 1": "Nope__c"} {
		refused(t, second(e.SaveRule(ctx, ana, "opportunity", base.Rule{Name: "Bad", Criteria: bad, Message: "x"})), 400, says)
	}
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Deals", Type: "rollup", Rollup: &base.Rollup{Fn: "count", Object: "opportunity", Lookup: "account_id"}}))(t)
	refused(t, second(e.SaveRule(ctx, ana, "account", base.Rule{Name: "Bad", Criteria: "PRIORVALUE( Deals__c ) > 3", Message: "x"})), 400, "Deals is worked out after the rules")
	refused(t, second(e.SaveRule(ctx, ana, "opportunity", base.Rule{Name: "Bad", Criteria: "true", Message: "x", Field: "nope"})), 400, "no field called nope")
	id := must(e.SaveRule(ctx, ana, "opportunity", rule))(t)
	refused(t, second(e.SaveRule(ctx, ana, "opportunity", rule)), 400, "already have a rule called A reason to lose")
	err = e.Update(ctx, ben, "opportunity", opp, map[string]any{"stage_id": "Closed Lost", "next_step": nil}, nil)
	refused(t, err, 400, "Say why it was lost.")
	if f := err.(*base.Error).Fields; f[0].Field != "next_step" {
		t.Errorf("the saved rule's sentence is beside %v", f)
	}
	for _, o := range e.For(ben).Objects {
		if len(o.Rules) > 0 {
			t.Error("someone who is no Admin is given the rules")
		}
	}
	if !strings.Contains(string(must(json.Marshal(e.For(ana)))(t)), "Say why it was lost.") {
		t.Error("an Admin is not given the rules")
	}
	rule.ID, rule.Active = id, false
	must(e.SaveRule(ctx, ana, "opportunity", rule))(t)
	if rules := e.Catalog().ByName["opportunity"].Rules; len(rules) != 2 || rules[1].Active {
		t.Errorf("the rules after one is turned off: %+v", rules[1])
	}
	ok(t, e.Update(ctx, ben, "opportunity", opp, map[string]any{"stage_id": "Closed Lost"}, nil))
	ok(t, e.RemoveRule(ctx, ana, id))
	refused(t, e.RemoveRule(ctx, ana, id), 404, "no such rule")
	if n := e.count(t, `SELECT count(*) FROM setup_audit WHERE area = 'rule'`); n != 3 {
		t.Errorf("%d lines of Setup's audit for a rule made, changed and removed", n)
	}
}

// On a large table an index is a job at a quiet hour, a unique one that values repeat in
// gives up with a sentence on the field and is tried again when asked, and a removed field's
// column is renamed and left. The thresholds are lowered so a few rows are a large table.
func TestOnALargeTable(t *testing.T) {
	e := start(t)
	e.Now = func() time.Time { return time.Date(2026, 12, 5, 15, 0, 0, 0, time.UTC) }
	base.IndexRows, base.DropRows = 3, 3
	t.Cleanup(func() { base.IndexRows, base.DropRows = 200000, 50000 })
	for i := range 5 {
		must(e.Create(ctx, ben, "account", map[string]any{"name": fmt.Sprint("Account ", i)}))(t)
	}

	region := must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Region", Type: "text", Indexed: true, Tracked: true}))(t)
	code := must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Code", Type: "text", Unique: true}))(t)
	if !e.has(t, "account.region__c") || e.has(t, "account__region__c") || e.has(t, "account__code__c__u") {
		t.Fatal("on a large table the columns are made at once and the indexes are not")
	}
	// Until its index is there, the engine refuses a repeated value itself.
	first := must(e.Create(ctx, ben, "account", map[string]any{"name": "First", "code__c": "A1", "region__c": "West"}))(t)
	_, err := e.Create(ctx, ben, "account", map[string]any{"name": "Second", "code__c": "A1"})
	refused(t, err, 400, "Another account already has this Code.")
	// A value repeated behind the engine's back, as an old copy of the file may have.
	if _, err := e.DB().Exec(`UPDATE account SET code__c = 'A1' WHERE id = (SELECT max(id) FROM account WHERE id <> ?)`, first); err != nil {
		t.Fatal(err)
	}

	e.later(t, 0)
	if e.has(t, "account__region__c") {
		t.Fatal("the index was made before the quiet hour")
	}
	e.Now = func() time.Time { return time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC) }
	for {
		did, err := e.Work(ctx)
		if !did {
			break
		}
		if err != nil && !strings.Contains(err.Error(), "can't be made unique yet") {
			t.Fatal(err)
		}
	}
	if !e.has(t, "account__region__c") || e.has(t, "account__code__c__u") {
		t.Fatal("at the quiet hour the plain index is made and the unique one is not")
	}
	if got := e.Catalog().FieldByID[code.ID].Problem; !strings.Contains(got, "Two accounts have the same Code") {
		t.Fatalf("the field does not say why it is not unique: %q", got)
	}
	// Setup's Work names the value and the records that share it.
	stuck := must(e.GaveUp(ctx, ana))(t)
	if len(stuck) != 1 || stuck[0].Clash == nil || stuck[0].Clash.Value != "A1" || stuck[0].Clash.Field != "Code" || len(stuck[0].Clash.Records) != 2 || stuck[0].Clash.Records[1].ID != first {
		t.Fatalf("the clash is not named: %+v", stuck[0].Clash)
	}
	if !e.Catalog().Ordered["account.region__c"] {
		t.Error("the catalog does not know of the index the job made")
	}
	// Mended, and asked again (a start asks), it is made.
	if _, err := e.DB().Exec(`UPDATE account SET code__c = NULL WHERE code__c = 'A1' AND id <> ?`, first); err != nil {
		t.Fatal(err)
	}
	must(e.Reconcile(ctx))(t)
	e.later(t, 0)
	if !e.has(t, "account__code__c__u") || e.Catalog().FieldByID[code.ID].Problem != "" {
		t.Fatal("asked again, the unique index was not made")
	}

	// Removed on a large table, a field's column is emptied and renamed, never dropped.
	ok(t, e.Update(ctx, ben, "account", first, map[string]any{"region__c": "East"}, nil))
	ok(t, e.RemoveField(ctx, ana, "account", "region__c"))
	e.later(t, 31)
	gone := fmt.Sprintf("account.gone_%d__c", region.ID)
	if e.has(t, "account.region__c") || !e.has(t, gone) || e.has(t, "account__region__c") {
		t.Fatalf("the removed column was not renamed %s", gone)
	}
	if n := e.count(t, fmt.Sprintf(`SELECT count(*) FROM account WHERE gone_%d__c IS NOT NULL`, region.ID)) + e.count(t, `SELECT count(*) FROM field_history WHERE field_id = ?`, region.ID) +
		e.count(t, `SELECT count(*) FROM _field WHERE id = ?`, region.ID); n != 0 {
		t.Errorf("%d values, lines of history or catalog rows of the removed field are left", n)
	}
	again := must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Region", Type: "picklist"}))(t)
	if again.Column != "region__c" {
		t.Errorf("a new field of the old name is in column %s", again.Column)
	}
	if n := must(e.Reconcile(ctx))(t); n != 0 {
		t.Errorf("after all of it reconcile made %d things", n)
	}
}

// A picklist's values may depend on another picklist's: each is offered, and kept, only
// while that one holds a value in its when; one with no when always.
func TestDependentPicklists(t *testing.T) {
	e := start(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Sector", Type: "picklist", Values: []base.Value{{Value: "Food", Active: true}, {Value: "Metal", Active: true}}}))(t)
	refused(t, second(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Niche", Type: "picklist", Controlling: "sector__c",
		Values: []base.Value{{Value: "Bakery", When: []string{"Wood"}}}})), 400, "Bakery's when names Wood")
	refused(t, second(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Niche", Type: "picklist", Controlling: "name"})), 400, "depend on another picklist")
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Niche", Type: "multi_picklist", Controlling: "sector__c",
		Values: []base.Value{{Value: "Bakery", Active: true, When: []string{"Food"}}, {Value: "Forge", Active: true, When: []string{"Metal"}}, {Value: "Other", Active: true}}}))(t)
	niche := e.Catalog().ByName["account"].Field("niche__c")
	if niche.Controlling != "sector__c" || fmt.Sprint(niche.Values[0].When) != "[Food]" || niche.Values[2].When != nil {
		t.Fatalf("the catalog's dependent picklist: %s %+v", niche.Controlling, niche.Values)
	}

	acme := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme", "sector__c": "Food", "niche__c": []any{"Bakery", "Other"}}))(t)
	_, err := e.Create(ctx, ben, "account", map[string]any{"name": "Bolt", "sector__c": "Food", "niche__c": "Forge"})
	refused(t, err, 400, "Niche can't be Forge when Sector is Food.")
	if err.(*base.Error).Fields[0].Field != "niche__c" {
		t.Errorf("the refusal is beside %v", err.(*base.Error).Fields)
	}
	refused(t, second(e.Create(ctx, ben, "account", map[string]any{"name": "Bolt", "niche__c": "Forge"})), 400, "when Sector is blank")
	must(e.Create(ctx, ben, "account", map[string]any{"name": "Bolt", "niche__c": "Other"}))(t)
	// Changing what it depends on away from what it holds is refused too, until both change.
	refused(t, e.Update(ctx, ben, "account", acme, map[string]any{"sector__c": "Metal"}, nil), 400, "Niche can't be Bakery when Sector is Metal.")
	ok(t, e.Update(ctx, ben, "account", acme, map[string]any{"sector__c": "Metal", "niche__c": "Forge"}, nil))

	// Changed in Setup: the whole list with its whens, then no controlling field at all.
	ok(t, e.ChangeField(ctx, ana, "account", "niche__c", map[string]any{"values": []any{map[string]any{"value": "Forge", "when": []any{"Food", "Metal"}}, "Other"}}))
	ok(t, e.Update(ctx, ben, "account", acme, map[string]any{"sector__c": "Food"}, nil))
	refused(t, e.RemoveField(ctx, ana, "account", "sector__c"), 400, "Niche uses Sector")
	ok(t, e.ChangeField(ctx, ana, "account", "niche__c", map[string]any{"controlling_field": ""}))
	if f := e.Catalog().ByName["account"].Field("niche__c"); f.Controlling != "" || f.Values[0].When != nil {
		t.Errorf("a picklist that depends on nothing: %s %+v", f.Controlling, f.Values)
	}
	ok(t, e.RemoveField(ctx, ana, "account", "sector__c"))
}

// A record that goes to the bin with another, and comes back with it, leaves no roll-up over
// it stale: not its parent's, nor any other record's it looks up to.
func TestRollUpsFollowWhatGoesWithARecord(t *testing.T) {
	e := start(t)
	must(e.MakeObject(ctx, ana, base.ObjectSpec{Label: "Region"}))(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "opportunity", Label: "Region", Type: "lookup", Lookup: "region__c"}))(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "region__c", Label: "Deals", Type: "rollup", Rollup: &base.Rollup{Fn: "count", Object: "opportunity", Lookup: "region__c"}}))(t)
	west := must(e.Create(ctx, ana, "region__c", map[string]any{"name": "West"}))(t)
	acme := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme"}))(t)
	for i := range 2 {
		must(e.Create(ctx, ben, "opportunity", map[string]any{"name": fmt.Sprint("Deal ", i), "account_id": acme, "region__c": west, "close_date": "2027-01-31"}))(t)
	}
	deals := func() any { return must(e.Get(ctx, ana, "region__c", west, []string{"deals__c"}))(t)["deals__c"] }
	if deals() != int64(2) {
		t.Fatalf("West's deals: %v", deals())
	}
	ok(t, e.Delete(ctx, ben, "account", acme))
	if deals() != int64(0) {
		t.Errorf("with their account in the bin, West's deals are %v", deals())
	}
	ok(t, e.Restore(ctx, ben, acme))
	if deals() != int64(2) {
		t.Errorf("with their account back, West's deals are %v", deals())
	}
}

// A roll-up over a roll-up follows the records under the one it sums.
func TestARollUpOfRollUps(t *testing.T) {
	e := start(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "opportunity_line_item", Label: "Value", Type: "currency"}))(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "opportunity", Label: "Lines", Type: "rollup", Rollup: &base.Rollup{Fn: "sum", Object: "opportunity_line_item", Lookup: "opportunity_id", Field: "value__c"}}))(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Pipeline", Type: "rollup", Rollup: &base.Rollup{Fn: "sum", Object: "opportunity", Lookup: "account_id", Field: "lines__c"}}))(t)
	acme := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme"}))(t)
	deal := must(e.Create(ctx, ben, "opportunity", map[string]any{"name": "Seats", "account_id": acme, "close_date": "2027-01-31"}))(t)
	line := must(e.Create(ctx, ben, "opportunity_line_item", map[string]any{"name": "Seat", "opportunity_id": deal, "value__c": 5000}))(t)
	pipeline := func() any { return must(e.Get(ctx, ben, "account", acme, []string{"pipeline__c"}))(t)["pipeline__c"] }
	if pipeline() != int64(5000) {
		t.Fatalf("a line of 5000; its account's pipeline %v", pipeline())
	}
	ok(t, e.Delete(ctx, ben, "opportunity_line_item", line))
	if pipeline() != int64(0) {
		t.Errorf("with the line gone the pipeline is %v", pipeline())
	}
}

// A formula may name a field by its label, as people see it; a label changed later rewrites it.
func TestAFormulaNamesAFieldByItsLabel(t *testing.T) {
	e := start(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Head count", Type: "number", Scale: whole()}))(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Desks", Type: "formula", Formula: "HeadCount * 2", FormulaType: "number"}))(t)
	_, err := e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Spare", Type: "formula", Formula: "HeadCount * 2 +", FormulaType: "number"})
	refused(t, err, 400, "Nothing follows +: put a value or a field after it, or take it away.")
	acme := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme", "head_count__c": 20}))(t)
	ok(t, e.ChangeField(ctx, ana, "account", "head_count__c", map[string]any{"label": "Staff"}))
	if f := e.Catalog().ByName["account"].Field("desks__c"); f.Formula != "Staff * 2" {
		t.Fatalf("relabelled, the formula is %q", f.Formula)
	}
	if got := must(e.Get(ctx, ben, "account", acme, []string{"desks__c"}))(t); got["desks__c"] != float64(40) {
		t.Errorf("after the relabel: %v", got)
	}
}
