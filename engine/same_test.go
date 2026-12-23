package engine

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

// What a rule compares, as each value is reduced to what it means: the hard cases.
func TestTheMatcher(t *testing.T) {
	for _, c := range []struct {
		how, a, b string
		same      bool
	}{
		{"email", "Dana.Reyes+crm@Acme.com", "dana.reyes@acme.com", true},
		{"email", "  DANA@ACME.COM ", "dana@acme.com", true},
		{"email", "dana.reyes@gmail.com", "DanaReyes+news@googlemail.com", true},
		{"email", "dana.reyes@acme.com", "danareyes@acme.com", false}, // dots are the address's own outside Gmail
		{"email", "info@acme.com", "info@acme.com", false},            // a shared address is nobody's
		{"email", "sales@acme.com", "sales@acme.com", false},
		{"email", "no-reply@acme.com", "no-reply@acme.com", false},
		{"email", "noreply-billing@acme.com", "noreply-billing@acme.com", false},
		{"email", "dana@", "dana@", false},
		{"phone", "+1 (307) 555-0100", "307.555.0100", true},
		{"phone", "+1 (307) 555-0100", "307-555-0100", true},
		{"phone", "+1 (307) 555-0100", "+13075550100", true},
		{"phone", "+1 (307) 555-0100", "001 307 555 0100", true},
		{"phone", "+1 (307) 555-0100", "1-307-555-0100", true},
		{"phone", "+1 (307) 555-0100", "(307) 555 0100 ext. 12", true},
		{"phone", "+44 20 7946 0958", "020 7946 0958", true},
		{"phone", "+44 20 7946 0958", "0044 (0)20 7946 0958", true},
		{"phone", "+49 30 1234567", "030 1234567", true},
		{"phone", "+1 307 555 0100", "+1 307 555 0101", false},
		{"phone", "555-0100", "555-0100", false}, // too short to say whose
		{"phone", "+１ ３０７ ５５５ ０１００", "3075550100", true},
		{"company", "Acme Inc.", "ACME, Incorporated", true},
		{"company", "Acme, L.L.C.", "acme", true},
		{"company", "The Acme Company", "Acme Co", true},
		{"company", "Müller & Söhne GmbH", "Muller and Sohne", true},
		{"company", "Acme Holdings Inc.", "Acme Europe Ltd", false}, // a parent and its subsidiary
		{"company", "Acme", "Acme Supply", false},
		{"company", "Inc.", "Inc", true},
		{"domain", "https://www.acme.com/about?x=1", "sales@acme.com", true},
		{"domain", "acme.com", "ACME.com:443", true},
		{"domain", "acme.com", "eu.acme.com", false}, // a subsidiary's own domain
		{"domain", "gmail.com", "dana@gmail.com", false},
		{"domain", "localhost", "localhost", false},
		{"name", "St. Anne's", "Saint Annes", true},
		{"name", "Dr. Dana  Reyes", "dana reyes", true},
		{"name", "Dana Reyes Jr.", "Dana Reyes", true},
		{"name", "José Núñez", "Jose Nunez", true},
		{"name", "Dana Reyes", "Dana Ruiz", false},
		{"name", "山田 太郎", "山田太郎", true},
		{"name", "山田太郎", "田中花子", false},
		{"name", "Иван Петров", "иван  петров", true},
		{"name", "Иван Петров", "Пётр Иванов", false},
		{"name", "محمد علي", "محمد  علي", true},
		{"name", "محمد علي", "علي حسن", false},
		{"name", "Dr.", "Dr.", true},
		{"exact", " AB-12 ", "ab-12", true},
	} {
		x, y := base.Normal(c.how, c.a), base.Normal(c.how, c.b)
		if got := x != "" && x == y; got != c.same {
			t.Errorf("%s: %q (%q) and %q (%q) are the same: %v", c.how, c.a, x, c.b, y, got)
		}
	}
	for _, scripts := range []string{"山田太郎", "Иван", "محمد", "김민준", "Ελένη"} {
		if base.Normal("name", scripts) == "" {
			t.Errorf("%q has no name left to compare", scripts)
		}
	}
}

func theQueue(t *testing.T, e *Engine, v *base.Viewer) []base.SameGroup {
	t.Helper()
	groups, _, err := e.SameQueue(ctx, v, "", 0, 50)
	ok(t, err)
	return groups
}

func rule(t *testing.T, e *Engine, object, name string) *base.SameRule {
	t.Helper()
	for _, r := range must(e.SameRules(ctx, ana))(t) {
		if r.Object == object && r.Name == name {
			return r
		}
	}
	t.Fatalf("no rule %s of %s", name, object)
	return nil
}

// The CRM arrives protected: an address is one person, merged by itself, and the owners are
// told with Undo; a phone or a name at the same account waits for a person; two people at one
// address with two first names, the same name at two accounts, and a shared address are no one.
func TestTheStandardRules(t *testing.T) {
	e := start(t)
	for _, r := range must(e.SameRules(ctx, ana))(t) {
		if r.Broken != "" || r.Sentence == "" {
			t.Errorf("the rule %s of %s: %q %q", r.Name, r.Object, r.Broken, r.Sentence)
		}
	}
	acme := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme"}))(t)
	globex := must(e.Create(ctx, ben, "account", map[string]any{"name": "Globex"}))(t)
	dana := must(e.Create(ctx, ben, "contact", map[string]any{"first_name": "Dana", "last_name": "Reyes", "email": "dana@acme.example", "account_id": acme}))(t)
	again := must(e.Create(ctx, cy, "contact", map[string]any{"last_name": "Reyes", "email": "Dana+news@ACME.example", "phone": "307 555 0100"}))(t)
	if n := e.count(t, `SELECT count(*) FROM same_pair WHERE is_sure = 1`); n != 1 {
		t.Fatalf("%d pairs wait to be merged", n)
	}
	e.drain(t)
	if n := e.count(t, `SELECT count(*) FROM record WHERE id = ? AND deleted_with_id = id`, again); n != 1 {
		t.Fatal("the second Dana was not merged away")
	}
	got := must(e.Get(ctx, ben, "contact", dana, []string{"email", "phone", "account_id"}))(t)
	if got["email"] != "dana@acme.example" || got["phone"] != "307 555 0100" || got["account_id"] != acme {
		t.Errorf("the Dana that stayed: %v", got)
	}
	for _, who := range []int64{ben.ID, cy.ID} {
		if n := e.count(t, `SELECT count(*) FROM notification WHERE user_id = ? AND kind = 'merged' AND record_id = ? AND once LIKE 'merge:%'`, who, dana); n != 1 {
			t.Errorf("owner %d was told %d times", who, n)
		}
	}
	bell, _ := must2(e.Bell(ctx, ben, 0, 10))(t)
	if len(bell) == 0 || bell[0].Merge == nil {
		t.Errorf("the bell offers no undo: %+v", bell)
	}

	if f := must(e.SameFigures(ctx, ben))(t); f.ByRules != 1 || f.ByPeople != 0 {
		t.Errorf("the figures: %+v", f)
	}
	if !e.Sees(ctx, ben, base.Event{Object: "same"}) || e.Sees(ctx, nil, base.Event{Object: "same"}) {
		t.Error("the stream's word that the queue changed reaches the wrong people")
	}
	// Two people at one family address: asked, never merged.
	lee := must(e.Create(ctx, ben, "contact", map[string]any{"first_name": "Lee", "last_name": "Reyes", "email": "reyes.family@gmail.com"}))(t)
	sam := must(e.Create(ctx, ben, "contact", map[string]any{"first_name": "Sam", "last_name": "Reyes", "email": "reyesfamily@gmail.com"}))(t)
	// The same name at two accounts, and two people at a shared address.
	must(e.Create(ctx, ben, "contact", map[string]any{"first_name": "Dana", "last_name": "Reyes", "account_id": globex}))(t)
	must(e.Create(ctx, ben, "contact", map[string]any{"first_name": "Ann", "email": "info@globex.example"}))(t)
	must(e.Create(ctx, ben, "contact", map[string]any{"first_name": "Bo", "email": "info@globex.example"}))(t)
	// The same name at the same account: asked.
	twin := must(e.Create(ctx, ben, "contact", map[string]any{"first_name": "DANA", "last_name": "Reyes.", "account_id": acme}))(t)
	e.drain(t)
	pairs := map[[2]int64]int{}
	for _, p := range theQueue(t, e, ana) {
		for _, x := range p.Pairs {
			pairs[x.Records]++
		}
	}
	if len(pairs) != 2 || pairs[[2]int64{lee, sam}] != 1 || pairs[[2]int64{dana, twin}] != 1 {
		t.Errorf("the queue: %v", pairs)
	}
	// A lead whose address is a contact's says who it is.
	lead := must(e.Create(ctx, ben, "lead", map[string]any{"last_name": "Reyes", "email": "dana+news@acme.example", "company": "Acme"}))(t)
	if got := must(e.Get(ctx, ben, "lead", lead, []string{"contact_id"}))(t); got["contact_id"] != dana {
		t.Errorf("the lead's contact: %v", got)
	}
}

// What each action does, at a write: block names the match to someone who may read it and
// every field compared, and to anyone else is no refusal at all; the check as a person types
// finds what they may read and nothing else.
func TestWhatARuleDoes(t *testing.T) {
	e := start(t)
	e.Access = fence{reach: func(v *base.Viewer, o *base.Object, change bool) base.Reach { return base.Reach{Users: []int64{v.ID}} },
		fields: map[string]string{"account.billing_city": "hidden"}}
	site := rule(t, e, "account", "Same website")
	must(e.SaveSameRule(ctx, ana, site.ID, base.SameRuleSpec{Name: site.Name, Parts: site.Parts, Action: "block"}))(t)
	must(e.SaveSameRule(ctx, ana, 0, base.SameRuleSpec{Object: "account", Name: "Same name in a town", Action: "block",
		Parts: []base.SamePart{{Fields: []string{"name"}, How: "company"}, {Fields: []string{"billing_city"}, How: "exact"}}}))(t)
	e.drain(t)
	acme := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme", "website": "https://acme.example"}))(t)
	if _, err := e.DB().Exec(`UPDATE account SET billing_city = 'Laramie' WHERE id = ?`, acme); err != nil {
		t.Fatal(err)
	}
	_, err := e.Create(ctx, ben, "account", map[string]any{"name": "Acme West", "website": "www.acme.example/contact"})
	refused(t, err, 400, "This looks like Acme, already here")
	// Cy may not read Ben's: the save goes through, and the pair waits for someone who may see both.
	mine := must(e.Create(ctx, cy, "account", map[string]any{"name": "Acme (mine)", "website": "acme.example"}))(t)
	if found := must(e.SameCheck(ctx, cy, "account", map[string]any{"website": "acme.example"}, mine))(t); len(found.Matches) != 0 || found.Blocked {
		t.Errorf("the check told Cy of Ben's account: %+v", found)
	}
	if q := theQueue(t, e, cy); len(q) != 0 {
		t.Errorf("Cy's queue shows a pair across what Cy may read: %+v", q)
	}
	if q := theQueue(t, e, ana); len(q) != 1 || len(q[0].Records) != 2 {
		t.Errorf("Ana's queue: %+v", q)
	}
	if f := must(e.SameFigures(ctx, cy))(t); f.Waiting != 0 {
		t.Errorf("Cy's figures count a pair Cy can't see: %+v", f)
	}
	// A rule over a field hidden from Ben neither names nor refuses: that would tell the town.
	must(e.Create(ctx, ben, "account", map[string]any{"name": "ACME Inc.", "website": "acme2.example"}))(t)
	found := must(e.SameCheck(ctx, ben, "account", map[string]any{"name": "Acme Inc", "website": "https://www.acme.example"}, 0))(t)
	if len(found.Matches) != 2 || found.Matches[0].ID != acme || found.Matches[0].Action != "block" || !found.Blocked {
		t.Errorf("Ben's check: %+v", found)
	}
	// Ask and warn never refuse; warn only shows.
	// Saved while a sweep is under way, it is swept now, not when that one says it is done.
	must(e.DB().Exec(`INSERT OR REPLACE INTO job (kind, about, run_at, lease_ends_at) VALUES ('same_sweep', '', ?1, ?2)`, e.Stamp(), e.Now().Add(time.Minute).UTC().Format(base.Stamp)))(t)
	must(e.SaveSameRule(ctx, ana, rule(t, e, "account", "Same website").ID, base.SameRuleSpec{Name: "Same website", Parts: site.Parts, Action: "warn"}))(t)
	var held bool
	if err := e.DB().QueryRow(`SELECT lease_ends_at IS NOT NULL FROM job WHERE kind = 'same_sweep'`).Scan(&held); err != nil || held {
		t.Errorf("a rule saved while a sweep is under way waits for the night: %v %v", held, err)
	}
	// A sweep can begin before the rule it is for is in memory.
	e.drain(t)
	must(e.DB().Exec(`UPDATE _same_rule SET swept_at = NULL WHERE is_active = 1; UPDATE job SET run_at = '2000-01-01T00:00:00Z' WHERE kind = 'same_sweep'`))(t)
	e.drain(t)
	var unswept int
	if err := e.DB().QueryRow(`SELECT count(*) FROM _same_rule WHERE is_active = 1 AND swept_at IS NULL`).Scan(&unswept); err != nil || unswept != 0 {
		t.Errorf("rules not in memory yet are left until the night: %d %v", unswept, err)
	}
	must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme East", "website": "acme.example"}))(t)
	refused(t, second(e.SaveSameRule(ctx, ana, 0, base.SameRuleSpec{Object: "account", Name: "x", Action: "merge", Parts: []base.SamePart{{Fields: []string{"name"}, How: "company"}}})), 400, "sure enough")
	refused(t, second(e.SaveSameRule(ctx, ana, 0, base.SameRuleSpec{Object: "account", Name: "y", Action: "ask", Parts: []base.SamePart{{Fields: []string{"annual_revenue"}, How: "phone"}}})), 400, "can't be compared")
	refused(t, e.RemoveSameRule(ctx, ana, site.ID+100), 404, "no such rule")
}

// rows are every table's rows, as text, sorted: what "the database as it was" is. The
// duplicate tables' own notes, the work queue, search's private parts and the two lines of
// history that say a merge happened and was undone are left out.
func rows(t *testing.T, e *Engine) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	var tables []string
	err := base.Each(ctx, e.DB(), `SELECT name, sql LIKE 'CREATE VIRTUAL%' FROM sqlite_schema WHERE type = 'table' AND name NOT LIKE 'sqlite_%' AND name NOT LIKE 'same\_%' ESCAPE '\'
		AND name NOT IN ('_same_rule', 'job') AND name NOT LIKE 'search\_%' ESCAPE '\' AND name NOT LIKE 'item\_search\_%' ESCAPE '\'`, nil, func(r *sql.Rows) error {
		var name string
		var virtual bool
		if err := r.Scan(&name, &virtual); err != nil {
			return err
		}
		q := "SELECT * FROM " + base.Ident(name)
		if virtual {
			q = "SELECT rowid, * FROM " + base.Ident(name)
		}
		if name == "field_history" {
			q += " WHERE event NOT IN ('merged', 'unmerged')"
		}
		tables = append(tables, q)
		return nil
	})
	ok(t, err)
	for _, q := range tables {
		for _, row := range must(base.Table(ctx, e.DB(), q))(t) {
			out[q] = append(out[q], fmt.Sprint(row))
		}
		slices.Sort(out[q])
	}
	return out
}

// A merge of an account with everything on it, then its undo, leaves every table as it was.
func TestAMergeThenAnUndoLeavesTheFileAsItWas(t *testing.T) {
	e := start(t)
	must(e.MakeObject(ctx, ana, base.ObjectSpec{Label: "Project"}))(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "project__c", Label: "Account", Type: "lookup", Lookup: "account"}))(t)
	keep := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme", "phone": "1"}))(t)
	lose := must(e.Create(ctx, cy, "account", map[string]any{"name": "ACME Inc", "website": "acme.example", "industry": "Energy", "parent_id": keep}))(t)
	child := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme Mining", "parent_id": lose}))(t)
	dana := must(e.Create(ctx, cy, "contact", map[string]any{"first_name": "Dana", "last_name": "Reyes", "email": "dana@acme.example", "account_id": lose}))(t)
	must(e.Create(ctx, ben, "contact", map[string]any{"first_name": "Lee", "last_name": "Ito", "account_id": keep}))(t)
	opp := must(e.Create(ctx, cy, "opportunity", map[string]any{"name": "Acme: 40 seats", "account_id": lose, "close_date": "2027-01-31", "amount": 400000}))(t)
	must(e.Create(ctx, cy, "opportunity_contact_role", map[string]any{"opportunity_id": opp, "contact_id": dana, "is_primary": true}))(t)
	must(e.Create(ctx, cy, "project__c", map[string]any{"name": "Rollout", "account__c": lose}))(t)
	must(e.Create(ctx, cy, "task", map[string]any{"subject": "Call", "what_id": lose}))(t)
	must(e.Create(ctx, cy, "case", map[string]any{"subject": "Broken", "account_id": lose, "contact_id": dana}))(t)
	if _, err := e.DB().Exec(fmt.Sprintf(`INSERT INTO tag (id, name) VALUES (1, 'vip'), (2, 'mining'); INSERT INTO record_tag (record_id, tag_id) VALUES (%[1]d, 1), (%[2]d, 1), (%[2]d, 2);
		INSERT INTO external_ref (ref, record_id) VALUES ('salesforce:00D:Account:001', %[2]d); INSERT INTO account_domain (domain, account_id) VALUES ('acme.example', %[2]d);
		INSERT INTO follower (record_id, user_id) VALUES (%[2]d, 3), (%[1]d, 3);
		INSERT INTO file (record_id, name, sha256, size, media_type) VALUES (%[2]d, 'plan.pdf', 'ab', 2, 'application/pdf');
		INSERT INTO conversation (id, kind, subject) VALUES (900, 'note', 'n'); INSERT INTO conversation_link (conversation_id, record_id, reason) VALUES (900, %[2]d, 'put'), (900, %[1]d, 'put');
		INSERT INTO record_link (record_id, related_id, label) VALUES (%[1]d, %[2]d, 'Sister'), (%[2]d, %[3]d, 'Owns');
		UPDATE record SET created_at = '2000-01-01T00:00:00Z', updated_at = '2000-01-01T00:00:00Z' WHERE id = %[2]d; UPDATE field_history SET changed_at = '2000-01-01T00:00:00Z' WHERE record_id = %[2]d`, keep, lose, child)); err != nil {
		t.Fatal(err)
	}
	e.drain(t)
	before := rows(t, e)
	merge := must(e.SameMerge(ctx, ana, "account", keep, lose, map[string]any{"phone": "2"}, true))(t)
	got := must(e.Get(ctx, ana, "account", keep, []string{"name", "phone", "website", "industry", "parent_id"}))(t)
	if got["name"] != "Acme" || got["phone"] != "2" || got["website"] != "https://acme.example" || got["industry"] != "Energy" || got["parent_id"] != nil {
		t.Errorf("the account that stayed: %v", got)
	}
	for what, n := range map[string]int{
		"what still points at the one that went": e.count(t, `SELECT (SELECT count(*) FROM person WHERE account_id = ?1) + (SELECT count(*) FROM opportunity WHERE account_id = ?1) +
			(SELECT count(*) FROM task WHERE what_id = ?1) + (SELECT count(*) FROM support_case WHERE account_id = ?1) + (SELECT count(*) FROM file WHERE record_id = ?1) +
			(SELECT count(*) FROM external_ref WHERE record_id = ?1) + (SELECT count(*) FROM account WHERE parent_id = ?1) + (SELECT count(*) FROM project__c WHERE account__c = ?1)`, lose),
		"the tag both had, and the follow": e.count(t, `SELECT count(*) FROM record_tag WHERE record_id = ?`, lose) + e.count(t, `SELECT count(*) FROM follower WHERE record_id = ?`, lose) - 2,
		"its link to the one that stayed":  e.count(t, `SELECT count(*) FROM record_link WHERE record_id = related_id`),
	} {
		if n != 0 {
			t.Errorf("%s: off by %d", what, n)
		}
	}
	if total := e.count(t, `SELECT count(*) FROM account WHERE id = ? AND parent_id IS NULL`, keep); total != 1 {
		t.Error("the account that stayed is its own parent")
	}
	if hits := must(e.Find(ctx, ana, "Mining", "", false, 10))(t); len(hits) != 1 {
		t.Errorf("search: %v", hits)
	}
	lines := must(e.SameMerges(ctx, ana, keep, 10))(t)
	if len(lines) != 1 || !lines[0].CanUndo || lines[0].LoseName != "ACME Inc" {
		t.Fatalf("the merges: %+v", lines)
	}
	refused(t, second(e.SameUndo(ctx, cy, merge)), 403, "can't undo")
	undone := must(e.SameUndo(ctx, ana, merge))(t)
	if !undone.Unchanged || undone.Missing != 0 || undone.Back == 0 {
		t.Errorf("the undo: %+v", undone)
	}
	after := rows(t, e)
	for q, was := range before {
		if !slices.Equal(was, after[q]) {
			t.Errorf("%s differs after the undo:\nwas %v\nnow %v", q, was, after[q])
		}
	}
	refused(t, second(e.SameUndo(ctx, ana, merge)), 409, "undone already")
	if n := e.count(t, `SELECT count(*) FROM same_apart WHERE record_id = ? AND other_id = ?`, keep, lose); n != 1 {
		t.Error("the pair undone is not remembered as two")
	}
	if n := e.count(t, `SELECT count(*) FROM field_history WHERE record_id = ? AND event IN ('merged', 'unmerged')`, keep); n != 2 {
		t.Errorf("the history says %d of the merge and its undo", n)
	}
}

// What was added to the survivor since a merge stays with it, and says so.
func TestAnUndoAfterChanges(t *testing.T) {
	e := start(t)
	keep := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme"}))(t)
	lose := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme Ltd", "phone": "9"}))(t)
	merge := must(e.SameMerge(ctx, ben, "account", keep, lose, nil, true))(t)
	ok(t, e.Update(ctx, ben, "account", keep, map[string]any{"phone": "5"}, nil))
	task := must(e.Create(ctx, ben, "task", map[string]any{"subject": "Since", "what_id": keep}))(t)
	undone := must(e.SameUndo(ctx, ben, merge))(t)
	if undone.Unchanged {
		t.Error("the undo didn't say the survivor changed since")
	}
	if got := must(e.Get(ctx, ben, "account", keep, []string{"name", "phone"}))(t); got["name"] != "Acme" || got["phone"] != "5" {
		t.Errorf("the survivor: %v", got)
	}
	if got := must(e.Get(ctx, ben, "account", lose, []string{"name", "phone"}))(t); got["name"] != "Acme Ltd" || got["phone"] != "9" {
		t.Errorf("the one back: %v", got)
	}
	if got := must(e.Get(ctx, ben, "task", task, []string{"what_id"}))(t); got["what_id"] != keep {
		t.Errorf("the task made since: %v", got)
	}
}

// A merge never gives what the person may not see: a record they may not read is not there,
// a field hidden from them is neither shown in the plan nor chosen, and the rule's default
// for it is still applied.
func TestAMergeGivesNothingHidden(t *testing.T) {
	e := start(t)
	e.Access = fence{reach: func(v *base.Viewer, o *base.Object, change bool) base.Reach { return base.Reach{Users: []int64{v.ID}} },
		fields: map[string]string{"account.annual_revenue": "hidden"}}
	mine := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme"}))(t)
	other := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme Inc"}))(t)
	if _, err := e.DB().Exec(`UPDATE account SET annual_revenue = 500 WHERE id = ?`, other); err != nil {
		t.Fatal(err)
	}
	theirs := must(e.Create(ctx, cy, "account", map[string]any{"name": "Acme Corp"}))(t)
	refused(t, second(e.SameMerge(ctx, ben, "account", mine, theirs, nil, true)), 404, "no such account")
	refused(t, second(e.SameMerge(ctx, ben, "account", theirs, mine, nil, true)), 404, "no such account")
	refused(t, second(e.SamePlan(ctx, ben, "account", mine, theirs, 0)), 404, "")
	plan := must(e.SamePlan(ctx, ben, "account", mine, other, 0))(t)
	for _, f := range plan.Fields {
		if f.Name == "annual_revenue" {
			t.Errorf("the plan shows a hidden field: %+v", f)
		}
	}
	refused(t, second(e.SameMerge(ctx, ben, "account", mine, other, map[string]any{"annual_revenue": 1}, true)), 400, "no field called annual_revenue")
	must(e.SameMerge(ctx, ben, "account", mine, other, nil, true))(t)
	if n := e.count(t, `SELECT annual_revenue FROM account WHERE id = ?`, mine); n != 500 {
		t.Errorf("the hidden field's value: %d", n)
	}
}

// The records already here are swept when a rule is made, in slices that save where they
// got to, and the sweep fills the queue as a write would.
func TestTheSweep(t *testing.T) {
	n := 2000
	if big := os.Getenv("CRM_SAME_BIG"); big != "" {
		n, _ = strconv.Atoi(big)
	}
	e := start(t)
	acme := must(e.Create(ctx, ana, "account", map[string]any{"name": "Acme"}))(t)
	e.drain(t)
	// n contacts, one in twenty of them again with the same phone written another way.
	start := time.Now()
	_, err := e.DB().Exec(fmt.Sprintf(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < %d)
		INSERT INTO record (id, object_id, name, owner_id, created_at, updated_at) SELECT 5000000 + i, %d, 'Person ' || i, 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z' FROM n;
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < %[1]d)
		INSERT INTO person (id, first_name, last_name, phone, account_id) SELECT 5000000 + i, 'Person', i,
			CASE WHEN i %% 20 = 0 THEN '(307) ' || substr('000000' || (i - 1), -6) ELSE '+1 307 ' || substr('000000' || i, -6) END, %[3]d FROM n`,
		n, e.Catalog().ByName["contact"].ID, acme))
	ok(t, err)
	t.Logf("%d contacts made in %s", n, time.Since(start))
	// As when a rule is made: every rule of the object reads every record again.
	if _, err := e.DB().Exec(`UPDATE _same_rule SET swept_at = NULL WHERE is_active = 1; UPDATE job SET run_at = '2000-01-01T00:00:00Z' WHERE kind = 'same_sweep'`); err != nil {
		t.Fatal(err)
	}
	ok(t, e.LoadSame(ctx))
	var mem runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&mem)
	heap := mem.HeapAlloc
	start, worked, longest, peak := time.Now(), 0, time.Duration(0), uint64(0)
	var progress []string
	for {
		at := time.Now()
		did := must(e.Work(ctx))(t)
		if took := time.Since(at); took > longest {
			longest = took
		}
		runtime.ReadMemStats(&mem)
		peak = max(peak, mem.HeapAlloc)
		if !did {
			break
		}
		worked++
		if worked%200 == 1 {
			for _, r := range must(e.SameRules(ctx, ana))(t) {
				if r.Sweep != nil && r.Sweep.Done > 0 {
					progress = append(progress, fmt.Sprintf("%s %d/%d", r.Name, r.Sweep.Done, r.Sweep.Total))
				}
			}
		}
	}
	took := time.Since(start)
	pairs := e.count(t, `SELECT count(*) FROM same_pair WHERE rule_id = ?`, rule(t, e, "contact", "Same phone").ID)
	t.Logf("swept %d contacts in %s over %d slices; the longest slice %s; heap %d MB at its height (%d MB before); %d pairs; progress said %v",
		n, took, worked, longest, (peak-heap)>>20, heap>>20, pairs, progress[:min(len(progress), 3)])
	if pairs != n/20 {
		t.Errorf("%d pairs found, not %d", pairs, n/20)
	}
	if !testing.Short() && longest > 2*time.Second {
		t.Errorf("a slice took %s", longest)
	}
	for _, r := range must(e.SameRules(ctx, ana))(t) {
		if r.Active && r.SweptAt == nil {
			t.Errorf("%s of %s is not swept", r.Name, r.Object)
		}
	}
	if strings.Contains(fmt.Sprint(progress), "0/0") {
		t.Errorf("the progress: %v", progress)
	}
}

// A pull run again after a merge updates the record that stayed, when the person chose to
// replace what records here have, and makes no duplicate.
func TestAPullAfterAMergeUpdatesTheSurvivor(t *testing.T) {
	e, now := pulling(t)
	org := sfFake()
	f := newFake(t, e, org.serve)
	r := must(e.StartPull(ctx, ana, "salesforce", base.Credentials{Address: f.URL, ClientID: "cid", Secret: "csecret"}))(t)
	r = pullAll(t, e, now, r.ID)
	ch := moveAll(t, e, now, r.ID, nil)
	ch.Look, ch.Refused = 0, nil
	even(t, ch, "the first pull")
	ref := "salesforce:00Dfake000000001:Account:" + fmt.Sprint(org.records["Account"][0]["Id"])
	lose := int64(e.count(t, `SELECT record_id FROM external_ref WHERE ref = ?`, ref))
	keep := must(e.Create(ctx, ana, "account", map[string]any{"name": "Granite, here"}))(t)
	must(e.SameMerge(ctx, ana, "account", keep, lose, nil, false))(t)
	accounts := e.count(t, `SELECT count(*) FROM record WHERE object_id = ? AND deleted_at IS NULL`, e.Catalog().ByName["account"].ID)

	org.records["Account"][0]["Name"], org.records["Account"][0]["SystemModstamp"] = "Granite Works Group", now.Add(time.Hour).Format("2006-01-02T15:04:05.000Z")
	*now = now.Add(2 * time.Hour)
	again := pullAll(t, e, now, must(e.PullAgain(ctx, ana, r.ID))(t).ID)
	plan := must(e.ImportMapping(ctx, ana, again.ID))(t)
	for i := range plan.Mapping.Objects {
		if plan.Mapping.Objects[i].Source == "Account" {
			plan.Mapping.Objects[i].Fill = "replace"
		}
	}
	must(e.SaveImportMapping(ctx, ana, again.ID, plan.Mapping))(t)
	ch = moveAll(t, e, now, again.ID, nil)
	even(t, ch, "the pull after the merge")
	if got := must(e.Get(ctx, ana, "account", keep, []string{"name"}))(t); got["name"] != "Granite Works Group" {
		t.Errorf("the survivor after the pull: %v", got)
	}
	if n := e.count(t, `SELECT count(*) FROM record WHERE object_id = ? AND deleted_at IS NULL`, e.Catalog().ByName["account"].ID); n != accounts {
		t.Errorf("the pull made %d accounts again", n-accounts)
	}
	if n := e.count(t, `SELECT record_id FROM external_ref WHERE ref = ?`, ref); int64(n) != keep {
		t.Errorf("the ref points at %d", n)
	}
}

// An import meets the rules like any other way in: a row a block rule matches is refused with
// the match named, and one an asking rule matches waits in the queue.
func TestAnImportMeetsTheRules(t *testing.T) {
	e := moving(t)
	must(e.Create(ctx, ana, "account", map[string]any{"name": "Brightwater Farms LLC"}))(t)
	name := rule(t, e, "account", "Same name")
	must(e.SaveSameRule(ctx, ana, 0, base.SameRuleSpec{Object: "account", Name: "Granite's name", Action: "block",
		Parts: []base.SamePart{{Fields: []string{"name"}, How: "company"}, {Fields: []string{"name"}, How: "exact"}}}))(t)
	r := upload(t, e, "salesforce.zip", sfBundle(t, 3, "2500000", false), 1000)
	plan := must(e.ImportMapping(ctx, ana, r.ID))(t)
	for i := range plan.Mapping.Objects {
		for j := range plan.Mapping.Objects[i].Fields {
			if fm := &plan.Mapping.Objects[i].Fields[j]; fm.Source == "StageName" {
				fm.Values = map[string]string{"Old Stage": "Qualification"}
			}
		}
	}
	must(e.SaveImportMapping(ctx, ana, r.ID, plan.Mapping))(t)
	must(e.Create(ctx, ana, "account", map[string]any{"name": "Granite Works"}))(t)
	must(e.LoadImport(ctx, ana, r.ID, false, false))(t)
	drain(t, e)
	ch := must(e.RunOf(ctx, r.ID))(t).Summary.Check
	if ch == nil || !slices.ContainsFunc(ch.Refused, func(n base.Noted) bool {
		return n.ID == "001A" && strings.Contains(n.Note, "This looks like Granite Works")
	}) {
		t.Errorf("the import's refusals: %+v", ch)
	}
	if n := e.count(t, `SELECT count(*) FROM same_pair WHERE rule_id = ?`, name.ID); n != 1 {
		t.Errorf("%d pairs of Brightwater wait", n)
	}
}

// One place in the write path: a record is made by one statement, in create, which settles
// it; settle asks the rules of every record it writes; and the statements that change a
// record's own columns round settle change none a rule compares. A new one fails here until
// it is looked at.
func TestEveryWayInMeetsTheRules(t *testing.T) {
	sources := map[string]string{}
	files, _ := filepath.Glob("*.go")
	shared, _ := filepath.Glob("../base/engine/*.go")
	for _, f := range append(files, shared...) {
		if !strings.HasSuffix(f, "_test.go") {
			raw, _ := os.ReadFile(f)
			sources[f] = string(raw)
		}
	}
	const write = "../base/engine/write.go"
	body := func(fn string) string {
		s := sources[write]
		at := strings.Index(s, "\nfunc (w *Work) "+fn+"(")
		if at < 0 {
			t.Fatalf("no %s in %s", fn, write)
		}
		end := strings.Index(s[at+1:], "\nfunc ")
		return s[at : at+1+end]
	}
	for file, s := range sources {
		if n := strings.Count(s, "INSERT INTO record ("); n > 0 && (file != write || n != 1 || !strings.Contains(body("Create"), "INSERT INTO record (")) {
			t.Errorf("%s makes a record outside Create", file)
		}
	}
	if !strings.Contains(body("Create"), "w.settle(ch)") || !strings.Contains(body("Update"), "w.settle(ch)") || !strings.Contains(body("settle"), "w.sameAfter(ch, name)") {
		t.Error("Create and Update do not settle through the rules")
	}
	// Statements that write a record table's own columns round settle, and what each writes.
	// Each is kept by the engine, and read only: a rule compares only what a person types. The
	// nightly sweep reads again whatever changed in any other way.
	// A moved case's first reply and solve are the times of its desk there, kept as the case's
	// own figures are. Business hours removed leave their cases in the default's, which no rule
	// has reason to compare. A Zoom meeting deleted with its event takes its link off the event,
	// which is in the bin, where no rule looks.
	known := map[string]bool{"email_bounced_at": true, "contact_id": true, "booking_page_id": true, "agent_replied_at": true, "customer_replied_at": true,
		"mailbox_id": true, "merged_into_id": true, "satisfaction": true, "sla_due_at": true, "sla_policy_id": true, "first_replied_at": true, "solved_at": true, "business_hours_id": true,
		"meeting_url": true}
	tables := []string{"person", "account", "opportunity", "support_case", "task", "event"}
	for file, s := range sources {
		for _, tbl := range tables {
			for _, part := range strings.Split(s, "UPDATE "+tbl+" SET ")[1:] {
				col, _, _ := strings.Cut(part, " ")
				if !known[col] && !strings.HasPrefix(filepath.Base(file), "same") {
					t.Errorf("%s writes %s.%s round the write path: say here why no rule compares it", file, tbl, col)
				}
			}
		}
	}
}

// What waits is one number wherever it is said: the queue's groups, each a decision, for an
// Admin and for someone who may read only some of the records.
func TestWhatWaitsIsCountedOnce(t *testing.T) {
	e := start(t)
	e.Access = fence{reach: func(v *base.Viewer, o *base.Object, change bool) base.Reach {
		if v.Admin {
			return base.Reach{All: true}
		}
		return base.Reach{Users: []int64{v.ID}}
	}}
	for _, p := range []struct {
		who   *base.Viewer
		phone string
	}{{ben, "307 555 0101"}, {ben, "307 555 0101"}, {ben, "307 555 0101"}, {cy, "307 555 0102"}, {cy, "307 555 0102"}, {ben, "307 555 0103"}, {cy, "307 555 0103"}} {
		must(e.Create(ctx, p.who, "contact", map[string]any{"last_name": "Reyes", "phone": p.phone}))(t)
	}
	e.drain(t)
	for _, c := range []struct {
		v    *base.Viewer
		want int
	}{{ana, 3}, {ben, 1}, {cy, 1}} {
		groups := theQueue(t, e, c.v)
		if f := must(e.SameFigures(ctx, c.v))(t); len(groups) != c.want || f.Waiting != int64(len(groups)) {
			t.Errorf("%s: %d groups in the queue, %d waiting in the figures, want %d", c.v.Name, len(groups), f.Waiting, c.want)
		}
	}
}

// A merge keeps a person's every address and number: where the two differ, the one at the
// account's own domain is the address, and the free-mail one stays as another of theirs.
func TestAMergeKeepsBothAddresses(t *testing.T) {
	e := start(t)
	at := time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)
	e.Now = func() time.Time { return at }
	acme := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme"}))(t)
	if _, err := e.DB().Exec(`INSERT INTO account_domain (domain, account_id) VALUES ('acme.example', ?)`, acme); err != nil {
		t.Fatal(err)
	}
	for _, workFirst := range []bool{true, false} {
		work := map[string]any{"first_name": "Dana", "last_name": "Reyes", "email": "dana@acme.example", "phone": "307 555 0100", "account_id": acme}
		own := map[string]any{"first_name": "Dana", "last_name": "Reyes", "email": "dana.reyes@gmail.com", "phone": "307 555 0199"}
		first, second := work, own
		if !workFirst {
			first, second = own, work
		}
		keep := must(e.Create(ctx, ben, "contact", first))(t)
		at = at.Add(time.Minute)
		lose := must(e.Create(ctx, ben, "contact", second))(t)
		plan := must(e.SamePlan(ctx, ben, "contact", keep, lose, 0))(t)
		i := slices.IndexFunc(plan.Fields, func(f base.MergeField) bool { return f.Name == "email" })
		if i < 0 || plan.Fields[i].Why != "work" || !plan.Fields[i].Both || (plan.Fields[i].From == "keep") != workFirst {
			t.Errorf("work first %v: the plan's email: %+v", workFirst, plan.Fields)
		}
		merge := must(e.SameMerge(ctx, ben, "contact", keep, lose, nil, true))(t)
		if got := must(e.Get(ctx, ben, "contact", keep, []string{"email"}))(t); got["email"] != "dana@acme.example" {
			t.Errorf("work first %v: the survivor's address is %v", workFirst, got["email"])
		}
		for _, a := range []string{"dana@acme.example", "dana.reyes@gmail.com", "3075550100", "3075550199"} {
			if n := e.count(t, `SELECT count(*) FROM endpoint WHERE address = ? AND person_id = ?`, a, keep); n != 1 {
				t.Errorf("work first %v: %s is not the survivor's", workFirst, a)
			}
		}
		must(e.SameUndo(ctx, ben, merge))(t)
		if n := e.count(t, `SELECT count(*) FROM endpoint WHERE address = ? AND person_id = ?`, second["email"], lose); n != 1 {
			t.Errorf("work first %v: the undo left the other's address with the survivor", workFirst)
		}
		if _, err := e.DB().Exec(`DELETE FROM endpoint`); err != nil {
			t.Fatal(err)
		}
		for _, id := range []int64{keep, lose} {
			ok(t, e.Delete(ctx, ben, "contact", id))
		}
	}
}
