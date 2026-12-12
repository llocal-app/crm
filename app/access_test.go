package app

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

var (
	cy  = signed{ID: "c41d", Name: "Cy Marsh", Email: "cy@northwind.example", Groups: []string{"Support"}, Roles: []string{"support"}}
	dee = signed{ID: "d3e0", Name: "Dee Park", Email: "dee@northwind.example", Groups: []string{"Sales"}, Roles: []string{"manager"}}
	rep = signed{ID: "b7a2", Name: "Bo Rhee", Email: "bo@northwind.example", Groups: []string{"Sales"}, Roles: []string{"sales"}}
)

// objectOf is one object of a catalog the screens are given.
func objectOf(catalog map[string]any, name string) map[string]any {
	for _, o := range catalog["objects"].([]any) {
		if o.(map[string]any)["name"] == name {
			return o.(map[string]any)
		}
	}
	return nil
}

// Access as the screens and an agent meet it: one person, then several; what each may do and
// see; Setup's Access screen and its audit; seeing the CRM as a role; a person's own settings.
func TestAccessThroughTheAPI(t *testing.T) {
	c := start(t)
	c.roster(ana)
	// By itself the CRM has one person, who holds every role: nothing about access is drawn
	// and nothing is refused.
	alone := c.get(ana, "GET", "/api/catalog", nil)
	if alone["alone"] != true || len(objectOf(alone, "opportunity")["hidden"].([]any)) != 0 {
		t.Errorf("one person: alone is %v", alone["alone"])
	}
	c.roster(ana, rep, cy, dee)
	if c.get(ana, "GET", "/api/catalog", nil)["alone"] != false {
		t.Error("four people, and the CRM is alone")
	}
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme"}})
	var cyID int64
	c.DB.QueryRow(`SELECT id FROM _user WHERE llocal_id = ?`, cy.ID).Scan(&cyID)
	cyDeal := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Cy's", "owner_id": cyID}})
	deal := c.get(rep, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Seats", "close_date": "2027-01-31", "amount": 468000, "account_id": acme["id"]}})
	anas := c.get(ana, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Ana's own", "close_date": "2027-01-31", "amount": 999999}})

	// What each may do, as the screens draw it: absent, not refused.
	catalog := c.get(rep, "GET", "/api/catalog", nil)
	if objectOf(catalog, "case") != nil || fmt.Sprint(objectOf(catalog, "account")["may"]) != "map[change:true create:true delete:false]" {
		t.Errorf("Sales may: cases %v, accounts %v", objectOf(catalog, "case"), objectOf(catalog, "account")["may"])
	}
	if got := c.get(rep, "GET", fmt.Sprintf("/api/records/opportunity/%.0f", deal["id"]), nil)["_may"]; fmt.Sprint(got) != "map[change:true delete:true]" {
		t.Errorf("Bo's own deal, to him: %v", got)
	}
	if status, _, _ := c.ask(rep, "GET", fmt.Sprintf("/api/records/opportunity/%.0f", anas["id"]), nil); status != 404 {
		t.Errorf("Ana's private deal, to Bo: %d", status)
	}
	if got := c.get(dee, "GET", fmt.Sprintf("/api/records/opportunity/%.0f", anas["id"]), nil); got["name"] != "Ana's own" {
		t.Errorf("Ana's deal, to Dee, who manages her team: %v", got)
	}
	if status, _, _ := c.ask(cy, "GET", fmt.Sprintf("/api/records/account/%.0f/follow", acme["id"]), nil); status != 200 {
		t.Errorf("following an account Cy reads: %d", status)
	}
	if status, _, _ := c.ask(rep, "POST", fmt.Sprintf("/api/records/opportunity/%.0f/follow", anas["id"]), nil); status != 404 {
		t.Errorf("following a deal Bo may not read: %d", status)
	}

	// A role with no read on opportunities gets none, by any way in, and isn't offered them.
	for tool, arguments := range map[string]map[string]any{"find_records": {"object": "opportunity"}, "search_crm": {"q": "seats"}, "describe_crm": nil} {
		if text, _ := c.call(cy, tool, arguments); strings.Contains(text, "Seats") || strings.Contains(text, `"name":"opportunity"`) {
			t.Errorf("%s gives Support opportunities: %s", tool, text)
		}
	}
	if places := c.get(cy, "GET", "/api/search?q=opp", nil)["go"].([]any); len(places) != 0 {
		t.Errorf("Search or go to offers Support %v", places)
	}
	// An owner at llocal is an Admin, whatever roles the identity carries.
	owner := signed{ID: ana.ID, Name: ana.Name, Email: ana.Email, Owner: true}
	if me := c.get(owner, "GET", "/api/catalog", nil)["me"].(map[string]any); me["is_admin"] != true {
		t.Errorf("an owner with no role named: %v", me)
	}

	// Setup's Access screen is an Admin's, and every change is in its audit.
	if status, _, _ := c.ask(rep, "GET", "/api/setup/access", nil); status != 403 {
		t.Errorf("the Access screen, to Sales: %d", status)
	}
	if status, said, _ := c.ask(ana, "PATCH", "/api/setup/access/fields/opportunity/amount", map[string]any{"roles": map[string]string{"sales": "hidden"}}); status != 204 {
		t.Errorf("hiding the amount: %d %s", status, said)
	}
	if text, failed := c.call(ana, "set_field_access", map[string]any{"object": "opportunity", "field": "next_step", "roles": map[string]string{"sales": "read_only"}}); failed {
		t.Errorf("a tool hiding a field: %s", text)
	}
	if status, said, _ := c.ask(ana, "PATCH", "/api/setup/access/objects/account", map[string]any{"rights": map[string]any{"viewer": map[string]bool{"read": true, "edit": true}}}); status != 204 {
		t.Errorf("rights given: %d %s", status, said)
	}
	screen := c.get(ana, "GET", "/api/setup/access", nil)
	if len(screen["people"].([]any)) != 4 || len(screen["teams"].([]any)) != 2 || len(screen["roles"].([]any)) != 5 {
		t.Errorf("the Access screen: %v", screen)
	}
	// What hides with the amount, and what the amount is worked out from, which still shows
	// Sales its figures unless hidden too.
	for _, o := range screen["objects"].([]any) {
		if o := o.(map[string]any); o["object"] == "opportunity" {
			with := o["hidden_with"].(map[string]any)["expected_revenue"].(map[string]any)["sales"].(map[string]any)
			if with["field"] != "amount" || with["label"] != "Amount" || o["hidden_with"].(map[string]any)["amount"] != nil {
				t.Errorf("expected revenue hides with %v; hidden with: %v", with, o["hidden_with"])
			}
			var from []string
			for _, f := range o["worked_from"].(map[string]any)["amount"].([]any) {
				from = append(from, fmt.Sprint(f.(map[string]any)["object"], ".", f.(map[string]any)["field"]))
			}
			if len(from) == 0 || slices.Contains(from, "opportunity.amount") {
				t.Errorf("the amount is worked out from %v", from)
			}
		}
	}
	audit := c.get(ana, "GET", "/api/setup/audit", nil)["list"].([]any)
	if len(audit) != 3 || audit[1].(map[string]any)["through"] != "Claude" || audit[1].(map[string]any)["target"] != "opportunity.next_step" {
		t.Errorf("the audit: %v", audit)
	}
	catalog = c.get(rep, "GET", "/api/catalog", nil)
	opportunity := objectOf(catalog, "opportunity")
	if fmt.Sprint(opportunity["hidden"]) != "[amount expected_revenue]" || !slices.Contains(opportunity["read_only"].([]any), any("next_step")) {
		t.Errorf("hidden %v, read-only %v", opportunity["hidden"], opportunity["read_only"])
	}
	for _, path := range []string{"/api/records/opportunity", fmt.Sprintf("/api/records/opportunity/%.0f", deal["id"]), "/api/search?q=seats",
		fmt.Sprintf("/api/records/account/%.0f/related", acme["id"]), "/api/records/opportunity?group=stage_id"} {
		if _, said, _ := c.ask(rep, "GET", path, nil); strings.Contains(said, "468000") || strings.Contains(said, `"amount"`) {
			t.Errorf("%s gives Bo the amount: %s", path, said)
		}
	}
	if status, _, _ := c.ask(rep, "GET", "/api/records/opportunity?sort=-amount", nil); status != 400 {
		t.Errorf("a sort on a hidden field: %d", status)
	}
	if text, _ := c.call(rep, "find_records", map[string]any{"object": "opportunity", "fields": "name,amount"}); strings.Contains(text, "468000") {
		t.Errorf("a tool gives Bo the amount: %s", text)
	}

	// An Admin sees the CRM as a role does; only an Admin, and only to read.
	as := c.get(ana, "GET", "/api/catalog?as_role=sales", nil)
	if objectOf(as, "case") != nil || fmt.Sprint(objectOf(as, "opportunity")["hidden"]) != "[amount expected_revenue]" || as["me"].(map[string]any)["is_admin"] != false {
		t.Errorf("the catalog as Sales sees it: %v", as["me"])
	}
	// As one who holds that role, never as herself: Bo's deal, not her own, and only the acts
	// Bo has on it. Nobody holds Viewer here: as a Viewer given the role tomorrow, no deal.
	if as["me"].(map[string]any)["name"] != "Bo Rhee" {
		t.Errorf("Sales is read as %v", as["me"])
	}
	got := c.get(ana, "GET", "/api/records/opportunity?as_role=sales&fields=name", nil)["records"].([]any)
	if len(got) != 1 || got[0].(map[string]any)["name"] != "Seats" || fmt.Sprint(got[0].(map[string]any)["_may"]) != "map[change:true delete:true]" {
		t.Errorf("as Sales, Ana reads %v", got)
	}
	if got := c.get(ana, "GET", "/api/records/opportunity?as_role=viewer&totals=", nil); got["count"] != float64(0) {
		t.Errorf("as a Viewer nobody is, Ana counts %v deals", got["count"])
	}
	if status, _, _ := c.ask(rep, "GET", "/api/catalog?as_role=admin", nil); status != 403 {
		t.Errorf("Sales seeing it as an Admin: %d", status)
	}
	if status, _, _ := c.ask(ana, "POST", "/api/records/account?as_role=sales", map[string]any{"values": map[string]any{"name": "x"}}); status != 400 {
		t.Errorf("a write as a role: %d", status)
	}

	// Someone gone keeps their records, and an Admin hands them on.
	c.roster(ana, rep, dee)
	var cyNumber, boNumber float64
	for _, p := range c.get(ana, "GET", "/api/setup/access", nil)["people"].([]any) {
		switch p := p.(map[string]any); p["name"] {
		case "Cy Marsh":
			if cyNumber = p["id"].(float64); p["gone_at"] == nil || p["records"] != float64(1) {
				t.Errorf("Cy, gone: %v", p)
			}
		case "Bo Rhee":
			boNumber = p["id"].(float64)
		}
	}
	if got := c.get(ana, "GET", fmt.Sprintf("/api/records/account/%.0f", cyDeal["id"]), nil); got["owner_id.name"] != "Cy Marsh" {
		t.Errorf("Cy's account once Cy is gone: %v", got)
	}
	if status, said, _ := c.ask(ana, "POST", fmt.Sprintf("/api/setup/people/%.0f/hand-on", cyNumber), map[string]any{"to": boNumber}); status != 204 {
		t.Errorf("handing Cy's records on: %d %s", status, said)
	}
	for c.get(ana, "POST", "/api/work", nil)["more"] == true {
	}
	if got := c.get(ana, "GET", fmt.Sprintf("/api/records/account/%.0f", cyDeal["id"]), nil); got["owner_id.name"] != "Bo Rhee" {
		t.Errorf("Cy's account, handed on: %v", got)
	}

	// A person's own settings are theirs alone.
	if got := c.get(rep, "GET", "/api/me/settings", nil); got["is_away"] != false || got["home_app"] != "sales" {
		t.Errorf("settings never set: %v", got)
	}
	if got := c.get(rep, "PATCH", "/api/me/settings", map[string]any{"is_away": true, "time_zone": "America/Denver", "signature": "Bo", "notify": map[string]string{"mention": "both"}}); got["is_away"] != true {
		t.Errorf("settings set: %v", got)
	}
	if status, said, fields := c.ask(rep, "PATCH", "/api/me/settings", map[string]any{"time_zone": "Mars/Base", "notify": map[string]string{"x": "loud"}, "user_id": 1}); status != 400 || fields != "notify,time_zone,user_id" {
		t.Errorf("settings refused: %d %s %s", status, fields, said)
	}
	if got := c.get(dee, "GET", "/api/me/settings", nil); got["is_away"] != false || got["signature"] != "" {
		t.Errorf("Dee's settings are Bo's: %v", got)
	}
}

// Seeing the CRM as a role is an Admin's at a screen: an agent's tool, which takes any
// argument into its query, cannot use it.
func TestAToolCannotSeeAsARole(t *testing.T) {
	c := start(t)
	c.roster(ana, rep)
	if text, failed := c.call(ana, "find_records", map[string]any{"object": "opportunity", "totals": "", "as_role": "sales"}); !failed {
		t.Errorf("an agent read as a role: %s", text)
	}
}

// Setup's People page says who has opened the CRM: the page's own request for due work notes
// them, and an agent working as them does not.
func TestWhoHasVisited(t *testing.T) {
	c := start(t)
	c.roster(ana, rep, vic)
	seen := func() map[string]any {
		out := map[string]any{}
		for _, p := range c.get(ana, "GET", "/api/setup/access", nil)["people"].([]any) {
			p := p.(map[string]any)
			out[p["name"].(string)] = p["seen_at"]
		}
		return out
	}
	if got := seen(); got["Bo Rhee"] != nil || got["Vic Lund"] != nil {
		t.Errorf("nobody has opened it yet: %v", got)
	}
	c.get(rep, "POST", "/api/work", nil)
	if got := seen(); got["Bo Rhee"] == nil || got["Vic Lund"] != nil {
		t.Errorf("Bo opened it: %v", got)
	}
}

// A cell of Access says what a role may do with its own records and with a colleague's, and
// what it says is what the engine does: a seller asked about a colleague's deal gets the answer
// the Admin read.
func TestAccessSaysWhatARoleMayDoWithAColleaguesRecords(t *testing.T) {
	c := start(t)
	mo := signed{ID: "e5c1", Name: "Mo Ellis", Email: "mo@northwind.example", Roles: []string{"sales"}}
	c.roster(ana, rep, mo)
	theirs := c.get(mo, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Mo's deal", "close_date": "2027-01-31"}})
	deal := fmt.Sprintf("/api/records/opportunity/%.0f", theirs["id"])
	others := func() string {
		screen := c.get(ana, "GET", "/api/setup/access", nil)
		if screen["people_at"] != "llocal" {
			t.Errorf("on llocal, people are given at %v", screen["people_at"])
		}
		for _, o := range screen["objects"].([]any) {
			if o := o.(map[string]any); o["object"] == "opportunity" {
				return fmt.Sprint(o["others"].(map[string]any)["sales"])
			}
		}
		return ""
	}
	try := func(want string, see, change, remove int) {
		t.Helper()
		if got := others(); got != want {
			t.Errorf("Access says Sales may do %s with a colleague's deal, want %s", got, want)
		}
		if status, _, _ := c.ask(rep, "GET", deal, nil); status != see {
			t.Errorf("Bo reading Mo's deal: %d, want %d", status, see)
		}
		if status, _, _ := c.ask(rep, "PATCH", deal, map[string]any{"values": map[string]any{"next_step": "Call"}}); status != change {
			t.Errorf("Bo changing Mo's deal: %d, want %d", status, change)
		}
		if remove != 0 {
			if status, said, _ := c.ask(rep, "DELETE", deal, nil); status != remove {
				t.Errorf("Bo deleting Mo's deal: %d %s, want %d", status, said, remove)
			}
		}
	}
	try("map[delete:false edit:false read:false]", 404, 404, 404)
	set := func(rights map[string]bool) {
		if status, said, _ := c.ask(ana, "PATCH", "/api/setup/access/objects/opportunity", map[string]any{"rights": map[string]any{"sales": rights}}); status != 204 {
			t.Fatalf("rights: %d %s", status, said)
		}
	}
	set(map[string]bool{"read": true, "create": true, "edit": true, "delete": true, "view_all": true})
	try("map[delete:false edit:false read:true]", 200, 403, 403)
	set(map[string]bool{"read": true, "create": true, "edit": true, "delete": true, "view_all": true, "modify_all": true})
	try("map[delete:true edit:true read:true]", 200, 200, 204)
}

// The words an Admin from Salesforce types about access and setup each land on what does the
// job here, or a line saying it is not here.
func TestSalesforceWordsForAccessLandSomewhere(t *testing.T) {
	c := start(t)
	c.roster(ana, rep)
	for typed, want := range map[string]string{"login as": "access", "view as user": "access", "login history": "people", "sharing rules": "access",
		"field-level security": "access", "custom fiscal year": "company", "profiles": "access"} {
		places := c.get(ana, "GET", "/api/search?q="+strings.ReplaceAll(typed, " ", "+"), nil)["go"].([]any)
		found := false
		for _, p := range places {
			if p := p.(map[string]any); p["name"] == want && p["says"] != nil && p["says"] != "" {
				found = true
			}
		}
		if !found {
			t.Errorf("%q lands on %v, want %s with a line", typed, places, want)
		}
	}
}
