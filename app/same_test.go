package app

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

// Every endpoint the screens of duplicates use, as a person and as their agent: the rules, the
// check as a person types, the queue, a pair, not the same, the plan, the merge, its undo and
// the figures; and a rule over a custom object's custom field, refusing an edit.
func TestTheDuplicatesContract(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	if status, _, _ := c.ask(ben, "GET", "/api/same/rules", nil); status != 403 {
		t.Errorf("the rules, to someone who is no Admin: %d", status)
	}
	rules := c.get(ana, "GET", "/api/same/rules", nil)["rules"].([]any)
	if len(rules) != 8 {
		t.Errorf("%d rules come with the CRM", len(rules))
	}
	admin := &base.Viewer{ID: 1, Admin: true, Roles: []string{"admin"}}
	if _, err := c.e.MakeObject(context.Background(), admin, base.ObjectSpec{Label: "Supplier"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.e.MakeField(context.Background(), admin, base.FieldSpec{Object: "supplier__c", Label: "Tax Id", Type: "text"}); err != nil {
		t.Fatal(err)
	}
	made := c.get(ana, "POST", "/api/same/rules", map[string]any{"object": "supplier__c", "name": "Same tax id", "action": "block",
		"parts": []map[string]any{{"fields": []string{"tax_id__c"}, "how": "exact"}}})
	if !strings.Contains(made["sentence"].(string), "Tax Id") {
		t.Errorf("the rule reads %v", made["sentence"])
	}
	first := c.get(ben, "POST", "/api/records/supplier__c", map[string]any{"values": map[string]any{"name": "Basalt", "tax_id__c": "AB-12"}})
	second := c.get(ben, "POST", "/api/records/supplier__c", map[string]any{"values": map[string]any{"name": "Basalt Two", "tax_id__c": "CD-34"}})
	status, said, fields := c.ask(ben, "PATCH", fmt.Sprint("/api/records/supplier__c/", second["id"]), map[string]any{"values": map[string]any{"tax_id__c": " ab-12"}})
	if status != 400 || !strings.Contains(said, "This looks like Basalt, already here") || fields != "tax_id__c" {
		t.Errorf("an edit into a blocked duplicate: %d %s %s", status, said, fields)
	}

	// As a person types: a few milliseconds, by the normalised address.
	acme := c.get(ben, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme", "website": "https://acme.example"}})
	dana := c.get(ben, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"first_name": "Dana", "last_name": "Reyes", "email": "dana@acme.example", "account_id": acme["id"]}})
	began := time.Now()
	found := c.get(ben, "GET", "/api/same/check/contact?email=Dana%2Bcrm%40ACME.example&last_name=Reyes", nil)
	took := time.Since(began)
	matches := found["matches"].([]any)
	if len(matches) != 1 || matches[0].(map[string]any)["id"] != dana["id"] || found["account"].(map[string]any)["id"] != acme["id"] {
		t.Errorf("the check as Ben types: %v", found)
	}
	t.Logf("the check took %s", took)
	if took > 50*time.Millisecond {
		t.Errorf("the check took %s", took)
	}
	if text, failed := c.call(ben, "check_duplicates", map[string]any{"object": "contact", "email": "dana@acme.example"}); failed || !strings.Contains(text, "Dana Reyes") {
		t.Errorf("the agent's check: %s", text)
	}

	// The queue, a pair, not the same.
	lee := c.get(ben, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"first_name": "Dana", "last_name": "Reyes", "account_id": acme["id"], "phone": "307 555 0100"}})
	c.drain()
	groups := c.get(ben, "GET", "/api/same/pairs", nil)["groups"].([]any)
	if len(groups) != 1 {
		t.Fatalf("the queue: %v", groups)
	}
	pair := groups[0].(map[string]any)["pairs"].([]any)[0].(map[string]any)
	detail := c.get(ben, "GET", fmt.Sprintf("/api/same/pairs/%.0f", pair["id"]), nil)
	if len(detail["records"].([]any)) != 2 || detail["plan"].(map[string]any)["keep_id"] != dana["id"] {
		t.Errorf("the pair: %v", detail)
	}
	if f := c.get(ben, "GET", "/api/same/figures", nil); f["waiting"] != float64(1) {
		t.Errorf("the figures: %v", f)
	}
	c.get(ben, "POST", fmt.Sprintf("/api/same/pairs/%.0f/apart", pair["id"]), nil)
	// The pair kept apart is counted this month: it leaves waiting and is not lost from the tally.
	if f := c.get(ben, "GET", "/api/same/figures", nil); f["waiting"] != float64(0) || f["kept_apart"] != float64(1) {
		t.Errorf("the figures after a pair was kept apart: %v", f)
	}
	c.get(ben, "PATCH", fmt.Sprint("/api/records/contact/", lee["id"]), map[string]any{"values": map[string]any{"title": "Buyer", "last_name": "Reyes "}})
	c.drain()
	if groups := c.get(ben, "GET", "/api/same/pairs", nil)["groups"].([]any); len(groups) != 0 {
		t.Errorf("a pair said to be two came back: %v", groups)
	}

	// The plan, the merge, the merges, the undo.
	plan := c.get(ben, "GET", fmt.Sprintf("/api/same/plan/contact?ids=%.0f,%.0f", lee["id"], dana["id"]), nil)
	if hangs := plan["hangs"].([]any); plan["keep_id"] != dana["id"] || len(hangs) != 2 {
		t.Errorf("the plan keeps %v, with %v hanging on each", plan["keep_id"], plan["hangs"])
	}
	merged := c.get(ben, "POST", "/api/same/merge", map[string]any{"object": "contact", "keep_id": dana["id"], "lose_id": lee["id"], "values": map[string]any{"title": "Owner"}})
	got := c.get(ben, "GET", fmt.Sprint("/api/records/contact/", dana["id"]), nil)
	if got["phone"] != "307 555 0100" || got["title"] != "Owner" {
		t.Errorf("the contact that stayed: %v", got)
	}
	lines := c.get(ben, "GET", fmt.Sprint("/api/same/merges?record=", dana["id"]), nil)["merges"].([]any)
	if len(lines) != 1 || lines[0].(map[string]any)["can_undo"] != true {
		t.Errorf("the merges: %v", lines)
	}
	c.get(ben, "POST", fmt.Sprintf("/api/same/merges/%.0f/undo", merged["merge_id"]), nil)
	if got := c.get(ben, "GET", fmt.Sprint("/api/records/contact/", lee["id"]), nil); got["phone"] != "307 555 0100" {
		t.Errorf("the contact back: %v", got)
	}
	if text, failed := c.call(ben, "list_merges", map[string]any{"record": dana["id"]}); failed || !strings.Contains(text, "undone_at") {
		t.Errorf("the agent's merges: %s", text)
	}
	_ = first
}

// A flood of near-duplicates through a public form, from many addresses at once: one lead,
// nothing left waiting, and nothing a stranger reads tells them of a record.
func TestAFloodOfNearDuplicatesThroughAForm(t *testing.T) {
	c := start(t)
	c.roster(ana)
	c.get(ana, "POST", "/api/setup/forms", map[string]any{"name": "Talk to sales", "object": "lead",
		"fields": []map[string]any{{"field": "first_name"}, {"field": "last_name"}, {"field": "email"}, {"field": "company"}}})
	// A rule that blocks, which a stranger must never hear of.
	c.get(ana, "POST", "/api/same/rules", map[string]any{"object": "lead", "name": "Same company and name", "action": "block",
		"parts": []map[string]any{{"fields": []string{"name"}, "how": "name"}, {"fields": []string{"company"}, "how": "company"}}})
	began := time.Now()
	for i := range 150 {
		email := []string{"dana+%d@acme.example", "DANA+%d@Acme.Example", " dana+%d@acme.example "}[i%3]
		status, page, _ := c.visit("POST", "/forms/talk-to-sales", url.Values{"first_name": {"Dana"}, "last_name": {"Reyes"}, "email": {fmt.Sprintf(email, i)}, "company": {"Acme Inc."}},
			fmt.Sprintf("198.51.%d.%d", 100+i/250, i%250))
		if status >= 400 || strings.Contains(page, "looks like") || strings.Contains(page, "already") {
			t.Fatalf("submission %d: %d %s", i, status, page)
		}
	}
	c.drain()
	t.Logf("150 submissions and their merges took %s", time.Since(began))
	if n := c.count(`SELECT count(*) FROM person p JOIN record r ON r.id = p.id WHERE r.deleted_at IS NULL AND p.email LIKE 'dana%@acme.example'`); n != 1 {
		t.Errorf("%d leads are left of the flood", n)
	}
	if n := c.count(`SELECT count(*) FROM same_pair`); n != 0 {
		t.Errorf("%d pairs are left waiting", n)
	}
}

// Convert into a new contact whose address is a contact's already: one person.
func TestConvertMeetsTheRules(t *testing.T) {
	c := start(t)
	c.roster(ana)
	dana := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"first_name": "Dana", "last_name": "Reyes", "email": "dana@acme.example"}})
	lead := c.get(ana, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"first_name": "Dana", "last_name": "Reyes", "email": "dana@acme.example", "company": "Acme"}})
	if got := c.get(ana, "GET", fmt.Sprint("/api/records/lead/", lead["id"]), nil); got["contact_id"] != dana["id"] {
		t.Errorf("the lead does not say who it is: %v", got["contact_id"])
	}
	c.get(ana, "POST", fmt.Sprintf("/api/leads/%.0f/convert", lead["id"]), map[string]any{"account": map[string]any{"name": "Acme"}})
	c.drain()
	if n := c.count(`SELECT count(*) FROM person p JOIN record r ON r.id = p.id WHERE r.deleted_at IS NULL AND r.object_id = (SELECT id FROM _object WHERE name = 'contact')`); n != 1 {
		t.Errorf("%d contacts after converting into a second Dana", n)
	}
}
