package engine

import (
	"slices"
	"strings"
	"testing"

	base "github.com/llocal-app/crm/base/engine"
)

// A field's type changes in place when every value it can hold stays as it is; any other
// change is a new field the values that convert are copied into, after a preview that counts
// those that will not, and the old one waits in Setup's bin with the day it goes.
func TestAFieldChangesType(t *testing.T) {
	e := start(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Size", Type: "text", Tracked: true}))(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Notes", Type: "text"}))(t)
	ok(t, e.SetFieldAccess(ctx, ana, "account", "size__c", map[string]string{"viewer": "hidden"}))
	for i, size := range []string{"12", "40", "40", "about ten", "", "7.5"} {
		values := map[string]any{"name": "Acme " + string(rune('A'+i))}
		if size != "" {
			values["size__c"] = size
		}
		must(e.Create(ctx, ana, "account", values))(t)
	}

	preview := must(e.Conversion(ctx, ana, "account", "size__c", base.FieldSpec{Type: "number"}))(t)
	if preview.InPlace || preview.Values != 5 || preview.Lost != 1 || len(preview.Examples) != 1 || preview.Examples[0].Value != "about ten" {
		t.Errorf("the preview: %+v", preview)
	}
	if p := must(e.Conversion(ctx, ana, "account", "notes__c", base.FieldSpec{Type: "long_text"}))(t); !p.InPlace {
		t.Errorf("text to long text is made in place: %+v", p)
	}
	if p := must(e.Conversion(ctx, ana, "account", "size__c", base.FieldSpec{Type: "picklist"}))(t); !slices.Equal(p.Picks, []string{"12", "40", "7.5", "about ten"}) {
		t.Errorf("a picklist starts with the values there are: %v", p.Picks)
	}
	refused(t, second(e.Conversion(ctx, ana, "account", "name", base.FieldSpec{Type: "number"})), 400, "Only a custom field")

	ok(t, e.ChangeType(ctx, ana, "account", "notes__c", base.FieldSpec{Type: "long_text"}))
	ok(t, e.ChangeType(ctx, ana, "account", "size__c", base.FieldSpec{Type: "number"}))
	o := must(e.Catalog().Object("account"))(t)
	size := o.Field("size__c")
	if size.Type != "number" || !size.Tracked || o.Field("notes__c").Type != "long_text" {
		t.Fatalf("the fields after: %+v", size)
	}
	if e.Access.Field(viewerVic, size) != "hidden" {
		t.Error("the new field lost its access")
	}
	page := must(e.List(ctx, ana, base.Query{Object: "account", Fields: []string{"name", "size__c"}, Sort: []string{"name"}}))(t)
	var sizes []any
	for _, r := range page.Records {
		sizes = append(sizes, r["size__c"])
	}
	if want := []any{12.0, 40.0, 40.0, nil, nil, 7.5}; !slices.Equal(sizes, want) {
		t.Errorf("the values copied: %v", sizes)
	}
	bin := must(e.Removed(ctx, ana))(t)
	if len(bin) != 1 || bin[0].Name != "size__c" || bin[0].Type != "text" || bin[0].GoesAt == "" {
		t.Errorf("Setup's bin: %+v", bin)
	}
	refused(t, e.RestoreField(ctx, ana, bin[0].ID), 400, "Rename that one")
}

// A formula is read as it is typed, with the sentence on the character it is about; a rule
// is tried on a real record before it is saved.
func TestAFormulaIsCheckedAndARuleTried(t *testing.T) {
	e := start(t)
	if c := must(e.CheckFormula(ana, "opportunity", "Amount * 2", "currency", false))(t); c.Gives != "number" || c.Error != "" {
		t.Errorf("a good formula: %+v", c)
	}
	if c := must(e.CheckFormula(ana, "opportunity", "Amount * Nope", "number", false))(t); c.Pos != 10 || c.Error == "" {
		t.Errorf("a name that is no field: %+v", c)
	}
	if c := must(e.CheckFormula(ana, "opportunity", "Amount", "text", false))(t); c.Error == "" {
		t.Errorf("a formula that gives the wrong type: %+v", c)
	}
	acme := must(e.Create(ctx, ana, "account", map[string]any{"name": "Acme", "phone": "555-0100", "annual_revenue": 400000}))(t)
	// The preview beside a formula is what it comes to on the record changed last.
	sampled := must(e.CheckFormula(ana, "account", "AnnualRevenue / 10", "currency", false))(t)
	if ok(t, e.Sample(ctx, ana, "account", "AnnualRevenue / 10", sampled)); sampled.Sample != float64(400) || sampled.SampleOf != "Acme" {
		t.Errorf("the preview: %+v", sampled)
	}
	if must(e.TryRule(ctx, ana, "account", `ISBLANK(Phone)`, acme))(t) {
		t.Error("the rule refuses a record that has a phone")
	}
	if !must(e.TryRule(ctx, ana, "account", `NOT(ISBLANK(Phone))`, acme))(t) {
		t.Error("the rule lets a record through that it should refuse")
	}
	refused(t, second(e.TryRule(ctx, ana, "account", `true`, 999999)), 404, "no account")
}

// The sections of a record's page are set whole, and the company's settings with its hours.
func TestSectionsAndTheCompany(t *testing.T) {
	e := start(t)
	ok(t, e.SaveSections(ctx, ana, "account", []base.Section{{Label: "First", Fields: []string{"phone", "name"}}, {Label: "Second", Fields: []string{}}}))
	if s := must(e.Catalog().Object("account"))(t).Sections; len(s) != 2 || !slices.Equal(s[0].Fields, []string{"phone", "name"}) {
		t.Errorf("the sections: %+v", s)
	}
	refused(t, e.SaveSections(ctx, ana, "account", []base.Section{{Label: "A", Fields: []string{"name"}}, {Label: "B", Fields: []string{"name"}}}), 400, "placed twice")
	ok(t, e.SetCompany(ctx, ana, base.CompanySettings{Name: "Northwind", Currency: "eur", Zone: "Europe/Berlin", Hours: []base.Hours{{Weekday: 1, From: 540, To: 1020}, {Weekday: 2, From: 540, To: 1020}}}))
	co := must(e.Company(ctx, ana))(t)
	if co.Name != "Northwind" || co.Currency != "EUR" || co.Zone != "Europe/Berlin" || len(co.Hours) != 2 || e.Catalog().Company.Zone != "Europe/Berlin" {
		t.Errorf("the company: %+v", co)
	}
	refused(t, e.SetCompany(ctx, ana, base.CompanySettings{Name: "x", Currency: "USD", Zone: "Mars/Base"}), 400, "time zone")
}

// Each label an admin sees is its object's alone: none is shared as the migrations leave the
// catalog, and a new or changed field or object whose label is taken there is refused.
func TestEachLabelIsItsObjectsAlone(t *testing.T) {
	e := start(t)
	c := e.Catalog()
	objects := map[string]string{}
	for _, o := range c.Objects {
		if was, twice := objects[strings.ToLower(o.Label)]; twice {
			t.Errorf("%s and %s are both labelled %s", was, o.Name, o.Label)
		}
		objects[strings.ToLower(o.Label)] = o.Name
		fields := map[string]string{}
		for _, f := range o.Fields {
			if was, twice := fields[strings.ToLower(f.Label)]; twice {
				t.Errorf("%s: %s and %s are both labelled %s", o.Name, was, f.Name, f.Label)
			}
			fields[strings.ToLower(f.Label)] = f.Name
		}
	}
	refused(t, second(e.MakeField(ctx, ana, base.FieldSpec{Object: "opportunity", Label: "closed", Type: "checkbox"})), 400, "Opportunities already have a field labelled Closed.")
	refused(t, second(e.MakeField(ctx, ana, base.FieldSpec{Object: "person", Label: "Lead Source", Type: "text"})), 400, "already have a field labelled Lead Source")
	refused(t, second(e.MakeObject(ctx, ana, base.ObjectSpec{Label: "Product"})), 400, "There is already an object called Product.")
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "opportunity", Label: "Margin", Type: "percent"}))(t)
	refused(t, e.ChangeField(ctx, ana, "opportunity", "margin__c", map[string]any{"label": "Amount"}), 400, "already have a field labelled Amount")
	ok(t, e.ChangeField(ctx, ana, "opportunity", "margin__c", map[string]any{"label": "margin"}))
	refused(t, e.ChangeObject(ctx, ana, "product", map[string]string{"plural_label": "Accounts"}), 400, "There is already an object called Account.")
}

// A page told the catalog changed reads it at once: the view just saved or removed is already
// in it, or out of it, by then.
func TestAViewIsInTheCatalogBeforePagesAreTold(t *testing.T) {
	e := start(t)
	has := func() bool {
		o := must(e.Catalog().Object("opportunity"))(t)
		return slices.ContainsFunc(o.Views, func(v *base.View) bool { return v.Name == "Closing soon" })
	}
	told := []bool{}
	e.Changed = func(ev ...base.Event) {
		if ev[0].Object == "catalog" {
			told = append(told, has())
		}
	}
	id := must(e.SaveView(ctx, ana, "opportunity", base.View{Name: "Closing soon", Mine: true}))(t)
	ok(t, e.DeleteView(ctx, ana, id))
	if !slices.Equal(told, []bool{true, false}) {
		t.Errorf("when pages were told, the view was in the catalog: %v", told)
	}
}

// Every kind of work the engine does has words for Setup's Work page: an Admin never reads a
// kind's code name.
func TestEveryKindOfWorkIsNamed(t *testing.T) {
	e := start(t)
	for kind, words := range e.JobKinds() {
		if words == "" {
			t.Errorf("the work %s has no words", kind)
		}
	}
}
