package engine

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

// Ways a person might be given what is not theirs, each closed.

// A list's page ends in a cursor the client sends back: it must carry nothing the reader may
// not see, nor take a value of a field hidden from them.
func TestAPagesCursorCarriesNoHiddenName(t *testing.T) {
	e := start(t)
	cast(t, e)
	for _, name := range []string{"Zebra One", "Zebra Two", "Zebra Three"} {
		must(e.Create(ctx, ana, "account", map[string]any{"name": name}))(t)
	}
	ok(t, e.SetFieldAccess(ctx, ana, "account", "name", map[string]string{"viewer": "hidden"}))
	page := must(e.List(ctx, viewerVic, base.Query{Object: "account", Fields: []string{"id"}, Limit: 1}))(t)
	raw, _ := base64.RawURLEncoding.DecodeString(page.Next)
	if strings.Contains(string(raw), "Zebra") {
		t.Errorf("the cursor gives Vic a name hidden from him: %s", raw)
	}
}

// A lookup's name beside it is blank where the name of what it points at is hidden, and the
// list still answers.
func TestALookupsHiddenNameIsBlank(t *testing.T) {
	e := start(t)
	cast(t, e)
	acme := must(e.Create(ctx, ana, "account", map[string]any{"name": "Zebra Holdings"}))(t)
	must(e.Create(ctx, ana, "contact", map[string]any{"last_name": "Reyes", "account_id": acme}))(t)
	ok(t, e.SetFieldAccess(ctx, ana, "account", "name", map[string]string{"viewer": "hidden"}))
	page, err := e.List(ctx, viewerVic, base.Query{Object: "contact", Fields: []string{"last_name", "account_id"}})
	if err != nil {
		t.Fatalf("contacts, to someone who may not see an account's name: %v", err)
	}
	if r := page.Records[0]; r["account_id"] != acme || r["account_id.name"] != nil {
		t.Errorf("a contact's account, to Vic: %v", r)
	}
}

// A save refused for pointing at a record the person may not read says nothing more about
// that record: no rule is worked out over it.
func TestARuleIsNotWorkedOutOverARecordTheyMayNotRead(t *testing.T) {
	e := start(t)
	cast(t, e)
	must(e.MakeObject(ctx, ana, base.ObjectSpec{Label: "Plan"}))(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "plan__c", Label: "Deal", Type: "lookup", Lookup: "opportunity"}))(t)
	must(e.SaveRule(ctx, ana, "plan__c", base.Rule{Name: "Small deals", Criteria: "Deal__r.Amount > 1000000", Message: "Plans are for small deals.", Active: true}))(t)
	big := must(e.Create(ctx, ana, "opportunity", map[string]any{"name": "Big", "close_date": "2027-01-31", "amount": 500000000, "owner_id": 3}))(t)
	_, err := e.Create(ctx, salesBen, "plan__c", map[string]any{"name": "Probe", "deal__c": big})
	if err == nil || strings.Contains(err.Error(), "small deals") {
		t.Errorf("a plan pointed at Cy's deal tells Ben of its amount: %v", err)
	}
}

// A field hidden from a role is out of search from that moment, not once a job has run.
func TestAFieldNewlyHiddenIsOutOfSearchAtOnce(t *testing.T) {
	e := start(t)
	cast(t, e)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Notes", Type: "text", Searchable: true}))(t)
	must(e.Create(ctx, ana, "account", map[string]any{"name": "Acme", "notes__c": "quagmire"}))(t)
	if hits := must(e.Find(ctx, viewerVic, "quagmire", "", false, 20))(t); len(hits) != 1 {
		t.Fatalf("a searchable field is not found: %v", hits)
	}
	ok(t, e.SetFieldAccess(ctx, ana, "account", "notes__c", map[string]string{"viewer": "hidden"}))
	// Nothing else is gone meanwhile: he finds it by its name, and whoever sees the field by what is in it.
	for _, finds := range []struct {
		who   *base.Viewer
		words string
	}{{viewerVic, "acme"}, {ana, "acme"}, {ana, "quagmire"}} {
		hits, page := must(e.Find(ctx, finds.who, finds.words, "", false, 20))(t), must(e.List(ctx, finds.who, base.Query{Object: "account", Words: finds.words}))(t)
		if len(hits) != 1 || len(page.Records) != 1 {
			t.Errorf("%s finds the account by %q: %d, and in a list %d", finds.who.Name, finds.words, len(hits), len(page.Records))
		}
	}
	if hits := must(e.Find(ctx, viewerVic, "quagmire", "", false, 20))(t); len(hits) != 0 {
		t.Errorf("a field hidden from Vic is still searched for him: %v", hits)
	}
	if page := must(e.List(ctx, viewerVic, base.Query{Object: "account", Words: "quagmire"}))(t); len(page.Records) != 0 {
		t.Errorf("a list by words finds Vic a hidden field's value: %v", page.Records)
	}
	for more := true; more; {
		more = must(e.Work(ctx))(t)
	}
	if hits := must(e.Find(ctx, ana, "acme", "", false, 20))(t); len(hits) != 1 {
		t.Errorf("once written again, the account is not found by its name: %v", hits)
	}

	// A second field hidden while the first is still being written again: the records already
	// written lose it too.
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Memo", Type: "text", Searchable: true}))(t)
	ok(t, e.Update(ctx, ana, "account", must(e.Find(ctx, ana, "acme", "", false, 20))(t)[0].ID, map[string]any{"memo__c": "kerfuffle"}, nil))
	ok(t, e.SetFieldAccess(ctx, ana, "account", "phone", map[string]string{"viewer": "read_only"}))
	if _, err := e.DB().Exec(`UPDATE job SET progress = json_object('after', (SELECT max(id) FROM record)) WHERE kind IN ('reindex', 'hide')`); err != nil {
		t.Fatal(err)
	}
	ok(t, e.SetFieldAccess(ctx, ana, "account", "memo__c", map[string]string{"viewer": "hidden"}))
	for more := true; more; {
		more = must(e.Work(ctx))(t)
	}
	if hits := must(e.Find(ctx, viewerVic, "kerfuffle", "", false, 20))(t); len(hits) != 0 {
		t.Errorf("a field hidden while search was being written again is still searched: %v", hits)
	}
}

// Taken out of search and then hidden, a field is still in what search holds, and he doesn't find it by that.
func TestAFieldOutOfSearchIsHiddenAtOnce(t *testing.T) {
	e := start(t)
	cast(t, e)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Notes", Type: "text", Searchable: true}))(t)
	must(e.Create(ctx, ana, "account", map[string]any{"name": "Acme", "notes__c": "quagmire"}))(t)
	ok(t, e.ChangeField(ctx, ana, "account", "notes__c", map[string]any{"is_searchable": false}))
	ok(t, e.SetFieldAccess(ctx, ana, "account", "notes__c", map[string]string{"viewer": "hidden"}))
	if hits := must(e.Find(ctx, viewerVic, "quagmire", "", false, 20))(t); len(hits) != 0 {
		t.Errorf("a field hidden from Vic is still searched for him: %v", hits)
	}
}

// A record's history does not name, to someone who may not see names, the record merged into it.
func TestAMergesHistoryKeepsAHiddenName(t *testing.T) {
	e := start(t)
	cast(t, e)
	keep := must(e.Create(ctx, ana, "account", map[string]any{"name": "Acme"}))(t)
	lose := must(e.Create(ctx, ana, "account", map[string]any{"name": "Zebra Holdings"}))(t)
	ok(t, e.Merge(ctx, ana, "account", keep, lose, nil))
	ok(t, e.SetFieldAccess(ctx, ana, "account", "name", map[string]string{"viewer": "hidden"}))
	for _, p := range must(e.History(ctx, viewerVic, "account", keep))(t) {
		if strings.Contains(fmt.Sprint(p.Old), "Zebra") {
			t.Errorf("the merge, in history, names to Vic what he may not see: %v", p)
		}
	}
}

// Records handed on by an Admin's agent say so in their history, as every other change it makes.
func TestAnAgentsHandOnIsMarkedInHistory(t *testing.T) {
	e := start(t)
	cast(t, e)
	acme := must(e.Create(ctx, ana, "account", map[string]any{"name": "Acme", "owner_id": 3}))(t)
	ok(t, e.HandOn(ctx, &base.Viewer{ID: 1, Admin: true, Through: "Claude"}, 3, 2))
	for more := true; more; {
		more = must(e.Work(ctx))(t)
	}
	past := must(e.History(ctx, ana, "account", acme))(t)
	if len(past) != 1 || past[0].Field != "owner_id" || past[0].Via != "Claude" {
		t.Errorf("Acme's history, handed on by Ana's agent: %+v", past)
	}
}

// A cursor of someone's own making, with a list or an object where a value goes, is refused
// with a sentence, not failed with the statement it made.
func TestAMadeUpCursorIsRefused(t *testing.T) {
	e := start(t)
	must(e.Create(ctx, ana, "account", map[string]any{"name": "Acme"}))(t)
	for _, made := range []string{`[["Acme"],1]`, `[{"a":1},1]`} {
		refused(t, second(e.List(ctx, ben, base.Query{Object: "account", After: base64.RawURLEncoding.EncodeToString([]byte(made))})), 400, "no longer there")
	}
}

// A picklist that depends on another, where one of the two is hidden from the person
// saving: what they are refused never quotes the hidden one's value, nor turns on it.
func TestADependentPicklistGivesNothingHiddenAway(t *testing.T) {
	e := start(t)
	cast(t, e)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Sector", Type: "picklist", Values: []base.Value{{Value: "Food", Active: true}, {Value: "Metal", Active: true}}}))(t)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Niche", Type: "picklist", Controlling: "sector__c",
		Values: []base.Value{{Value: "Bakery", Active: true, When: []string{"Food"}}, {Value: "Forge", Active: true, When: []string{"Metal"}}}}))(t)
	acme := must(e.Create(ctx, ana, "account", map[string]any{"name": "Acme", "sector__c": "Food", "niche__c": "Bakery"}))(t)
	ok(t, e.SetFieldAccess(ctx, ana, "account", "niche__c", map[string]string{"sales": "hidden"}))
	if err := e.Update(ctx, salesBen, "account", acme, map[string]any{"sector__c": "Metal"}, nil); err != nil {
		t.Errorf("Ben, who can't see the niche, changing the sector: %v", err)
	}
	ok(t, e.Update(ctx, ana, "account", acme, map[string]any{"sector__c": "Food", "niche__c": "Bakery"}, nil))
	ok(t, e.SetFieldAccess(ctx, ana, "account", "niche__c", map[string]string{"sales": ""}))
	ok(t, e.SetFieldAccess(ctx, ana, "account", "sector__c", map[string]string{"sales": "hidden"}))
	if err := e.Update(ctx, salesBen, "account", acme, map[string]any{"niche__c": "Forge"}, nil); err != nil && strings.Contains(err.Error(), "Food") {
		t.Errorf("Ben, who can't see the sector, choosing a niche is told it: %v", err)
	}
}

// A required field hidden from someone is not theirs to fill: their save of a record where it
// is blank is not refused, which would tell them it is blank.
func TestARequiredHiddenFieldIsNoOracle(t *testing.T) {
	e := start(t)
	cast(t, e)
	must(e.MakeField(ctx, ana, base.FieldSpec{Object: "account", Label: "Tax Id", Type: "text"}))(t)
	blank := must(e.Create(ctx, ana, "account", map[string]any{"name": "Acme"}))(t)
	ok(t, e.ChangeField(ctx, ana, "account", "tax_id__c", map[string]any{"is_required": true}))
	ok(t, e.SetFieldAccess(ctx, ana, "account", "tax_id__c", map[string]string{"sales": "hidden"}))
	if err := e.Update(ctx, salesBen, "account", blank, map[string]any{"phone": "555"}, nil); err != nil {
		t.Errorf("Ben's change to an account whose hidden tax id is blank: %v", err)
	}
}

// Restoring a record takes the same right as deleting it.
func TestRestoreTakesTheRightToDelete(t *testing.T) {
	e := start(t)
	cast(t, e)
	acme := must(e.Create(ctx, ana, "account", map[string]any{"name": "Acme"}))(t)
	ok(t, e.Delete(ctx, ana, "account", acme))
	refused(t, e.Restore(ctx, salesBen, acme), 403, "You can't restore accounts.")
	ok(t, e.Restore(ctx, managerDee, acme))
}

// Every automatic way in, fed only what is internal, writes nothing: not an item, a thread, a
// participant or an address. Mail among colleagues, from a colleague's own other address, from
// the person's own free mail, inside a thread that is kept; a calendar's events with colleagues
// alone or nobody; Zoom meetings of colleagues, on an event made here or with a colleague who is
// also a contact.
func TestNothingInternalIsWritten(t *testing.T) {
	e := start(t)
	zoom := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/oauth/token":
			json.NewEncoder(w).Encode(map[string]any{"access_token": "zoom-token", "expires_in": 3599})
		case strings.HasSuffix(r.URL.Path, "/participants"):
			json.NewEncoder(w).Encode(map[string]any{"participants": []map[string]any{{"name": "Ana Ortiz", "user_email": ana.Email, "duration": 900},
				{"name": "Ben Hale", "user_email": ben.Email, "duration": 900}, {"name": "Cy", "user_email": "cy.marsh@gmail.com", "duration": 600}}})
		default:
			w.WriteHeader(404)
			json.NewEncoder(w).Encode(map[string]any{"code": 3301, "message": "No such thing."})
		}
	}))
	defer zoom.Close()
	e.Hosts = map[string]string{"zoom.us": zoom.URL, "api.zoom.us": zoom.URL}
	ok(t, e.saveZoom(ctx, ana, AppSpec{Account: "zoomAccount01", ClientID: "zoomClient01", Secret: "zoomSecret0123456789abcd"}))
	must(e.Practice(ctx, ana))(t)
	must(e.SetMyRules(ctx, cy, MyCapture{Addresses: []string{"cy.marsh@gmail.com"}}))(t)
	// Ben was a contact before he joined: still a colleague.
	must(e.Create(ctx, ana, "contact", map[string]any{"last_name": "Hale", "email": ben.Email}))(t)
	// One thread is kept, with a customer: a colleague's answer in it, to colleagues alone, is not.
	must(e.Create(ctx, ana, "contact", map[string]any{"last_name": "Diaz", "email": "dana@acme.example"}))(t)
	work := func() {
		t.Helper()
		e.DB().Exec(`UPDATE job SET run_at = ? WHERE kind IN ('sync_mail', 'sync_calendar')`, e.Stamp())
		for more := true; more; {
			more = must(e.Work(ctx))(t)
		}
	}
	at := time.Now().Add(-time.Hour)
	e.StandIn.Deliver(ana.Email, Message{ID: "<kept@acme.example>", From: "dana@acme.example", To: []string{ana.Email}, Subject: "Ovens", Text: "A customer", Date: at})
	work()
	counts := func() string {
		var n [4]int
		e.DB().QueryRow(`SELECT (SELECT count(*) FROM item), (SELECT count(*) FROM conversation), (SELECT count(*) FROM participant), (SELECT count(*) FROM endpoint)`).Scan(&n[0], &n[1], &n[2], &n[3])
		return fmt.Sprint(n)
	}
	before := counts()
	if before[1] == '0' {
		t.Fatal("the customer's mail was not kept: the stand-in is no test")
	}
	for i, m := range []Message{
		{From: ben.Email, To: []string{ana.Email}, Subject: "Lunch"},
		{From: "Cy Marsh <cy.marsh@gmail.com>", To: []string{ana.Email}, Subject: "From home"},
		{From: "Ana Ortiz <ana.ortiz@gmail.com>", To: []string{ana.Email}, Subject: "Note to self"},
		{From: ana.Email, To: []string{ben.Email, cy.Email}, Cc: []string{"cy.marsh@gmail.com"}, Subject: "Plan"},
		{From: ben.Email, To: []string{ana.Email}, Subject: "Re: Ovens", InReplyTo: "<kept@acme.example>"},
	} {
		m.ID, m.Text, m.Date = fmt.Sprintf("<internal%d@northwind.example>", i), "Internalmark", at.Add(time.Duration(i)*time.Minute)
		e.StandIn.Deliver(ana.Email, m)
	}
	e.StandIn.Schedule(ana.Email, CalEvent{Subject: "Stand-up", Start: at, End: at.Add(15 * time.Minute), Organizer: ana.Email, Attendees: []string{ben.Email, "cy.marsh@gmail.com"}, Busy: true})
	e.StandIn.Schedule(ana.Email, CalEvent{Subject: "Focus", Start: at, End: at.Add(time.Hour), Organizer: ana.Email, Busy: true})
	work()
	made := must(e.Create(ctx, ana, "event", map[string]any{"subject": "Review", "type": "Meeting", "start_at": at.UTC().Format(base.Stamp), "end_at": at.Add(time.Hour).UTC().Format(base.Stamp)}))(t)
	if _, err := e.DB().Exec(`INSERT INTO external_ref (ref, record_id, seen_at) VALUES ('zoom:meeting:85000000001', ?, ?)`, made, e.Stamp()); err != nil {
		t.Fatal(err)
	}
	for _, m := range []finished{{UUID: "made==", ID: 85000000001, Topic: "Review"}, {UUID: "colleagues==", ID: 77, Topic: "Catch-up"}} {
		m.Start = at.UTC().Format(time.RFC3339)
		ok(t, e.keepMeeting(ctx, zoomPerson{1, ana.Email}, m))
	}
	if after := counts(); after != before {
		t.Errorf("internal input wrote: items, threads, participants and addresses were %s, and are %s", before, after)
	}
	if n := must(e.Unfiled(ctx, ana))(t); len(n.Items)+len(n.Asks) != 0 {
		t.Errorf("Ana's From outside list holds internal input: %+v", n)
	}
}
