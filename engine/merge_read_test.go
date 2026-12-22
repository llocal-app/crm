package engine

import (
	"strings"
	"testing"

	base "github.com/llocal-app/crm/base/engine"
)

// A merge field is read as its writer reads the record: a field hidden from them, and a record
// it looks up to that they may not read, its name included, are blank to them, in a draft, in a
// saved reply and in the address a draft goes to.
func TestAMergeFieldReadsAsItsWriter(t *testing.T) {
	e := start(t)
	e.Access = everyone{}
	zebra := must(e.Create(ctx, cy, "account", map[string]any{"name": "Zebra Holdings", "website": "https://zebra-secret.example"}))(t)
	zed := must(e.Create(ctx, cy, "contact", map[string]any{"last_name": "Zebra", "email": "zed@zebra.example", "phone": "+1 555 0199", "account_id": zebra}))(t)
	deal := must(e.Create(ctx, ben, "opportunity", map[string]any{"name": "Seats", "account_id": zebra, "close_date": "2027-01-31", "amount": 7777777}))(t)
	kase := must(e.Create(ctx, ben, "case", map[string]any{"subject": "Leaking", "contact_id": zed}))(t)
	mine := must(e.Create(ctx, ben, "contact", map[string]any{"last_name": "Reyes", "email": "dana@acme.example"}))(t)
	e.Access = fence{
		reach: func(v *base.Viewer, o *base.Object, change bool) base.Reach {
			if o.Name == "account" || o.Name == "contact" {
				return base.Reach{Users: []int64{v.ID}}
			}
			return base.Reach{All: true}
		},
		fields: map[string]string{"opportunity.amount": "hidden", "person.email": "hidden"},
	}
	leaked := func(what, text string) {
		t.Helper()
		for _, word := range []string{"Zebra", "zebra", "77,777", "7777777", "555 0199"} {
			if strings.Contains(text, word) {
				t.Errorf("%s gives %s: %q", what, word, text)
			}
		}
	}
	got := must(e.Draft(ctx, ben, Draft{Record: deal, Subject: "{{Account.Name}}", Body: "a={{amount}} n={{Account.Name}} w={{Account.Website}} l={{account_id}} f={{IF(amount > 0, \"big\", \"small\")}}"}))(t)
	leaked("a draft", got.Subject+got.Body+strings.Join(got.To, ","))
	if !strings.Contains(got.Body, "{{amount}}") || len(got.Unfilled) == 0 {
		t.Errorf("a hidden field is not left to write over: %q %v", got.Body, got.Unfilled)
	}
	if _, err := e.Draft(ctx, ben, Draft{Record: deal, Person: zed}); err == nil {
		t.Error("a draft to a contact Ben may not read was made")
	}
	if got := must(e.Draft(ctx, ben, Draft{Record: mine}))(t); len(got.To) != 0 {
		t.Errorf("a draft gives an address hidden from Ben: %v", got.To)
	}
	macro := must(e.SaveMacro(ctx, ben, Macro{Name: "Mine", Whose: "mine", Active: true, Actions: []MacroAction{{Do: "text", Text: "{{Contact.Email}} {{Contact.Phone}} {{contact_id}} {{Account.Name}}"}}}))(t)
	leaked("a saved reply", must(e.ApplyMacro(ctx, ben, kase, macro))(t).Text)
	// What he may read is filled as before.
	if got := must(e.Draft(ctx, ben, Draft{Record: deal, Body: "{{Name}} for {{Owner.Name}}"}))(t); got.Body != "Seats for Ben Hale" {
		t.Errorf("what Ben may read: %q", got.Body)
	}
}
