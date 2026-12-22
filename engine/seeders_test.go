package engine

import (
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	osexec "os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/scripts/seed/alderwood"
)

// The seeds in scripts/seed, each run as the manager runs it against the stand-in of its
// system the pulls are proved on, then that system moved into a CRM: every record comes
// across, and the open pipeline is the same on both sides. Run again, a seed makes nothing
// twice; -clear leaves the system holding what it held before.

// seeder builds a seed's command, as go run would.
func seeder(t *testing.T, name string) string {
	t.Helper()
	if testing.Short() {
		t.Skip("scripts/seed is run by hand; scripts/timed.sh tries it")
	}
	bin := filepath.Join(t.TempDir(), name)
	if out, err := osexec.Command("go", "build", "-o", bin, "../scripts/seed/"+name).CombinedOutput(); err != nil {
		t.Fatalf("building the %s seed: %v\n%s", name, err, out)
	}
	return bin
}

// seeding runs a seed's command and answers what it said; one that fails fails the test.
func seeding(t *testing.T, bin string, env []string, args ...string) string {
	t.Helper()
	cmd := osexec.Command(bin, args...)
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", filepath.Base(bin), args, err, out)
	}
	return string(out)
}

// onPlain is a stand-in's own handler on plain HTTP, where a seed calls it: the CRM calls the
// same stand-in over TLS.
func onPlain(t *testing.T, f *fake) string {
	s := httptest.NewServer(f.Config.Handler)
	t.Cleanup(s.Close)
	return s.URL
}

// sfSeeded is the Salesforce stand-in as a seed writes to it: records made and deleted by
// the REST API's collections, fields and rules by the Tooling API, read back by SOQL, a deal
// changed, and leads converted by anonymous Apex.
type sfSeeded struct {
	*sfOrg
	made int
}

const sfV = "/services/data/v66.0"

func sfSeedable() *sfSeeded {
	o := &sfSeeded{sfOrg: sfFake()}
	o.records, o.page = map[string][]map[string]string{}, 1000
	for k, v := range map[string]string{"Product2": "01t", "Pricebook2": "01s", "PricebookEntry": "01u", "OpportunityLineItem": "00k", "OpportunityContactRole": "00K",
		"Event": "00U", "Note": "002", "FieldPermissions": "01k", "CustomField": "00N", "ValidationRule": "03d", "PermissionSet": "0PS", "ContentDocument": "069"} {
		o.prefix[k] = v
	}
	// What every Developer Edition holds before a seed: its administrators' permissions, its
	// standard price book, the user who made it, and Salesforce's own sample customer.
	o.add("PermissionSet", map[string]any{"IsOwnedByProfile": true, "Profile.Name": "System Administrator"})
	o.add("Pricebook2", map[string]any{"Name": "Standard Price Book", "IsStandard": true, "IsActive": true})
	o.records["User"] = []map[string]string{{"Id": "005000000000002", "Name": "OrgFarm EPIC", "IsActive": "true", "UserType": "Standard"}}
	// Every new org's sales process and case statuses, as Salesforce makes them.
	for _, st := range []struct {
		name        string
		closed, won bool
		probability int
	}{{"Prospecting", false, false, 10}, {"Qualification", false, false, 10}, {"Needs Analysis", false, false, 20}, {"Value Proposition", false, false, 50},
		{"Id. Decision Makers", false, false, 60}, {"Perception Analysis", false, false, 70}, {"Proposal/Price Quote", false, false, 75}, {"Negotiation/Review", false, false, 90},
		{"Closed Won", true, true, 100}, {"Closed Lost", true, false, 0}} {
		o.stages = append(o.stages, map[string]any{"MasterLabel": st.name, "IsClosed": st.closed, "IsWon": st.won, "DefaultProbability": st.probability})
	}
	for _, st := range []string{"New", "Working", "Escalated", "Closed"} {
		o.statuses = append(o.statuses, map[string]any{"MasterLabel": st, "IsClosed": st == "Closed"})
	}
	edge := o.add("Account", map[string]any{"Name": "Edge Communications", "Industry": "Electronics", "Type": "Customer - Direct"})
	o.add("Contact", map[string]any{"FirstName": "Rose", "LastName": "Gonzalez", "Email": "rose@edge.example", "AccountId": edge})
	o.add("Opportunity", map[string]any{"Name": "Edge Emergency Generator", "StageName": "Id. Decision Makers", "Amount": 35000, "CloseDate": "2027-01-15", "AccountId": edge})
	return o
}

func (o *sfSeeded) add(object string, fields map[string]any) string {
	o.made++
	id := fmt.Sprintf("%s%012d", cmp.Or(o.prefix[object], "0Zz"), o.made)
	at := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	row := map[string]string{"Id": id, "OwnerId": "005000000000001", "CreatedById": "005000000000001", "CreatedDate": at, "LastModifiedDate": at, "SystemModstamp": at}
	for k, v := range fields {
		row[k] = fmt.Sprint(v)
	}
	switch object {
	case "Opportunity":
		row["IsClosed"], row["IsWon"] = fmt.Sprint(strings.HasPrefix(row["StageName"], "Closed")), fmt.Sprint(row["StageName"] == "Closed Won")
	case "Case":
		row["IsClosed"] = fmt.Sprint(row["Status"] == "Closed")
	case "OpportunityLineItem":
		// Salesforce names a line by its deal and product, and keeps its product and total.
		entry, deal := o.find(row["PricebookEntryId"]), o.find(row["OpportunityId"])
		q, _ := strconv.ParseFloat(row["Quantity"], 64)
		price, _ := strconv.ParseFloat(row["UnitPrice"], 64)
		row["Name"], row["Product2Id"], row["TotalPrice"] = deal["Name"]+" "+o.find(entry["Product2Id"])["Name"], entry["Product2Id"], fmt.Sprint(q*price)
	}
	o.records[object] = append(o.records[object], row)
	return id
}

func (o *sfSeeded) find(id string) map[string]string {
	for _, rows := range o.records {
		for _, r := range rows {
			if r["Id"] == id {
				return r
			}
		}
	}
	return nil
}

// remove deletes records, and what hangs on them, as Salesforce does.
func (o *sfSeeded) remove(ids ...string) {
	gone := map[string]bool{}
	for _, id := range ids {
		gone[id] = true
	}
	for more := true; more; {
		more = false
		for object, rows := range o.records {
			o.records[object] = slices.DeleteFunc(rows, func(r map[string]string) bool {
				for k, v := range r {
					if gone[v] && k != "OwnerId" && k != "CreatedById" {
						if !gone[r["Id"]] {
							gone[r["Id"]], more = true, true
						}
						return true
					}
				}
				return false
			})
		}
	}
}

var sfSelect = regexp.MustCompile(`^SELECT (.+?) FROM (\w+)(?: WHERE (.+?))?(?: ORDER BY [\w, ]+)?(?: LIMIT \d+)?$`)
var sfQuoted = regexp.MustCompile(`'((?:[^'\\]|\\.)*)'`)

// pick answers a SOQL query over the records the stand-in holds: conditions of = and IN,
// joined by AND.
func (o *sfSeeded) pick(q string) map[string]any {
	m := sfSelect.FindStringSubmatch(q)
	var out []map[string]any
	for _, r := range o.records[m[2]] {
		keep := true
		for _, c := range strings.Split(m[3], " AND ") {
			if c == "" {
				continue
			}
			field, op, _ := strings.Cut(c, " ")
			var values []string
			for _, v := range sfQuoted.FindAllStringSubmatch(op, -1) {
				values = append(values, strings.NewReplacer(`\'`, `'`, `\\`, `\`).Replace(v[1]))
			}
			if len(values) == 0 {
				values = []string{strings.TrimPrefix(op, "= ")}
			}
			keep = keep && slices.Contains(values, r[field])
		}
		if !keep {
			continue
		}
		row := map[string]any{}
		for _, f := range strings.Split(m[1], ", ") {
			if _, err := strconv.ParseFloat(r[f], 64); err == nil && !strings.HasSuffix(f, "Id") {
				row[f] = json.Number(r[f])
			} else if r[f] == "true" || r[f] == "false" {
				row[f] = r[f] == "true"
			} else if v, ok := r[f]; ok {
				row[f] = v
			}
		}
		out = append(out, row)
	}
	if strings.HasPrefix(m[1], "COUNT()") {
		return map[string]any{"totalSize": len(out), "done": true, "records": []any{}}
	}
	return map[string]any{"totalSize": len(out), "done": true, "records": out}
}

func (o *sfSeeded) serve(f *fake, w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	if r.Header.Get("Authorization") != fmt.Sprintf("Bearer 00Dfake!token%d", o.token) {
		o.sfOrg.serve(f, w, r)
		return
	}
	switch {
	case p == sfV+"/composite/sobjects" && r.Method == http.MethodPost:
		var in struct {
			Records []map[string]any `json:"records"`
		}
		json.NewDecoder(r.Body).Decode(&in)
		var out []map[string]any
		for _, rec := range in.Records {
			object := rec["attributes"].(map[string]any)["type"].(string)
			delete(rec, "attributes")
			out = append(out, map[string]any{"id": o.add(object, rec), "success": true, "errors": []any{}})
		}
		writeJSON(w, out)
	case p == sfV+"/composite/sobjects" && r.Method == http.MethodDelete:
		ids := strings.Split(r.URL.Query().Get("ids"), ",")
		o.remove(ids...)
		writeJSON(w, ids)
	case strings.HasPrefix(p, sfV+"/tooling/sobjects/") && r.Method == http.MethodPost:
		var in struct {
			FullName string
		}
		json.NewDecoder(r.Body).Decode(&in)
		object, name, _ := strings.Cut(in.FullName, ".")
		writeJSON(w, map[string]any{"id": o.add(path.Base(p), map[string]any{"TableEnumOrId": object, "DeveloperName": strings.TrimSuffix(name, "__c"), "ValidationName": name}), "success": true})
	case r.Method == http.MethodDelete:
		// A field takes who may see it with it.
		for _, c := range o.records["CustomField"] {
			if c["Id"] == path.Base(p) {
				for _, fp := range o.records["FieldPermissions"] {
					if fp["Field"] == c["TableEnumOrId"]+"."+c["DeveloperName"]+"__c" {
						o.remove(fp["Id"])
					}
				}
			}
		}
		o.remove(path.Base(p))
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPatch && strings.HasPrefix(p, sfV+"/sobjects/"):
		var in map[string]any
		json.NewDecoder(r.Body).Decode(&in)
		for _, row := range o.records[strings.Split(p, "/")[5]] {
			if row["Id"] == path.Base(p) {
				for k, v := range in {
					row[k] = fmt.Sprint(v)
				}
				row["SystemModstamp"] = time.Now().UTC().Add(time.Hour).Format("2006-01-02T15:04:05.000Z")
			}
		}
		w.WriteHeader(http.StatusNoContent)
	case strings.HasPrefix(p, sfV+"/tooling/executeAnonymous"):
		for _, m := range regexp.MustCompile(`setLeadId\('(\w+)'\); c\.setContactId\('(\w+)'\)`).FindAllStringSubmatch(r.URL.Query().Get("anonymousBody"), -1) {
			for _, row := range o.records["Lead"] {
				if row["Id"] == m[1] {
					row["IsConverted"], row["ConvertedContactId"], row["Status"] = "true", m[2], "Closed - Converted"
				}
			}
		}
		writeJSON(w, map[string]any{"compiled": true, "success": true})
	case (p == sfV+"/query" || p == sfV+"/tooling/query") && o.holds(r.URL.Query().Get("q")):
		writeJSON(w, o.pick(r.URL.Query().Get("q")))
	default:
		o.sfOrg.serve(f, w, r)
	}
}

// holds says whether a query is of what a seed writes, rather than what the org always has.
func (o *sfSeeded) holds(q string) bool {
	m := sfSelect.FindStringSubmatch(q)
	return m != nil && !strings.Contains(q, "SystemModstamp") && (m[2] != "User" || strings.Contains(q, "IsActive")) &&
		slices.Contains([]string{"Account", "Contact", "Lead", "Opportunity", "OpportunityLineItem", "OpportunityContactRole", "Case", "CaseComment", "EmailMessage", "Task",
			"Event", "Note", "Product2", "Pricebook2", "PricebookEntry", "PermissionSet", "CustomField", "ValidationRule", "FieldPermissions", "ContentDocument", "User"}, m[2])
}

// learn describes each object by what its records hold, as the org's describe would.
func (o *sfSeeded) learn() {
	refs := map[string]string{"AccountId": "Account", "ContactId": "Contact", "OpportunityId": "Opportunity", "PricebookEntryId": "PricebookEntry", "Pricebook2Id": "Pricebook2",
		"Product2Id": "Product2", "ConvertedContactId": "Contact", "WhatId": "Account,Opportunity,Case", "WhoId": "Contact,Lead"}
	picks := []string{"StageName", "Status", "Industry", "Type", "Rating", "LeadSource", "Priority", "Origin", "Reason", "Role", "TaskSubtype", "CallType", "Tier__c",
		"Kitchen_Size__c", "Service_Plan__c", "Closed_Reason__c"}
	date := regexp.MustCompile(`^\d{4}-\d\d-\d\d$`)
	o.schema = map[string][]sfField{}
	for _, object := range sfObjects {
		values := map[string][]string{}
		for _, r := range o.records[object] {
			for k, v := range r {
				if !slices.Contains(values[k], v) {
					values[k] = append(values[k], v)
				}
			}
		}
		if len(values) == 0 {
			continue
		}
		fields := []sfField{{"OwnerId", "reference", "User", nil}, {"CreatedById", "reference", "User", nil}, {"CreatedDate", "datetime", "", nil}, {"LastModifiedDate", "datetime", "", nil}}
		for _, name := range slices.Sorted(maps.Keys(values)) {
			v := values[name][0]
			f := sfField{name: name, typ: "string"}
			switch {
			case slices.Contains([]string{"Id", "OwnerId", "CreatedById", "CreatedDate", "LastModifiedDate", "SystemModstamp"}, name):
				continue
			case name == "ParentId":
				f.typ, f.ref = "reference", map[string]string{"Note": "Account,Opportunity"}[object]
				f.ref = cmp.Or(f.ref, "Case")
			case refs[name] != "":
				f.typ, f.ref = "reference", refs[name]
			case slices.Contains(picks, name):
				f.typ, f.values = "picklist", values[name]
			case v == "true" || v == "false":
				f.typ = "boolean"
			case date.MatchString(v):
				f.typ = "date"
			case strings.HasSuffix(name, "DateTime") || name == "MessageDate":
				f.typ = "datetime"
			case slices.Contains([]string{"Amount", "UnitPrice", "TotalPrice"}, name):
				f.typ = "currency"
			case slices.Contains([]string{"Quantity", "CallDurationInSeconds"}, name):
				f.typ = "double"
			case slices.Contains([]string{"Description", "TextBody", "CommentBody", "Body"}, name):
				f.typ = "textarea"
			case strings.Contains(name, "Email") || strings.HasSuffix(name, "Address"):
				f.typ = "email"
			case name == "Phone":
				f.typ = "phone"
			case name == "Website":
				f.typ = "url"
			}
			fields = append(fields, f)
		}
		o.schema[object] = fields
	}
}

func (o *sfSeeded) count(object string) int { return len(o.records[object]) }

func TestTheSalesforceSeedMovesAcross(t *testing.T) {
	e, now := pulling(t)
	// What a line comes to is worked out by a step of the sales objects' own, not here: one of the test's stands in.
	e.Before("opportunity_line_item", func(_ context.Context, _ *sql.Tx, ch *base.Change) error {
		quantity, _ := ch.Values["quantity"].(float64)
		price, _ := ch.Values["unit_price"].(int64)
		ch.Values["total"] = int64(max(quantity, 1)) * price
		return nil
	})
	org := sfSeedable()
	f := newFake(t, e, org.serve)
	bin := seeder(t, "salesforce")
	env := []string{"SF_ADDRESS=" + onPlain(t, f), "SF_CLIENT_ID=cid", "SF_SECRET=csecret"}
	before := map[string]int{}
	for object, rows := range org.records {
		before[object] = len(rows)
	}

	said := seeding(t, bin, env)
	w := alderwood.Make(time.Now())
	lines, open := 0, 0
	for _, d := range w.Deals {
		lines += len(d.Lines)
		if d.Open() {
			open += d.Amount
		}
	}
	for object, n := range map[string]int{"Account": len(w.Accounts), "Contact": len(w.People), "Lead": len(w.Leads), "Opportunity": len(w.Deals), "Case": len(w.Cases),
		"Product2": len(w.Products), "PricebookEntry": 2 * len(w.Products), "OpportunityLineItem": lines, "CustomField": 4, "ValidationRule": 1, "FieldPermissions": 4} {
		if got := org.count(object) - before[object]; got != n {
			t.Errorf("the seed made %d %s, not %d\n%s", got, object, n, said)
		}
	}
	for _, object := range []string{"OpportunityContactRole", "CaseComment", "EmailMessage", "Task", "Event", "Note"} {
		if org.count(object) == 0 {
			t.Errorf("the seed made no %s", object)
		}
	}
	converted := 0
	for _, l := range org.records["Lead"] {
		if l["IsConverted"] == "true" {
			converted++
		}
	}
	wy := 0
	for _, a := range org.records["Account"] {
		if a["OwnerId"] == "005000000000002" {
			wy++
		}
	}
	if converted != 3 || wy != 7 {
		t.Errorf("%d leads converted, %d accounts the other user's", converted, wy)
	}

	// Again: nothing is made twice.
	counts := map[string]int{}
	for object, rows := range org.records {
		counts[object] = len(rows)
	}
	again := seeding(t, bin, env)
	for object, rows := range org.records {
		if len(rows) != counts[object] {
			t.Errorf("run again, the seed made %d more %s\n%s", len(rows)-counts[object], object, again)
		}
	}
	if look := seeding(t, bin, env, "-look"); !strings.Contains(look, fmt.Sprintf("Open pipeline %d.00 in 33", open+35000)) {
		t.Errorf("-look says:\n%s", look)
	}
	if out := seeding(t, bin, env, "-change"); !strings.Contains(out, "next step is now") {
		t.Errorf("-change says: %s", out)
	}

	org.learn()
	r := pullAll(t, e, now, must(e.StartPull(ctx, ana, "salesforce", base.Credentials{Address: f.URL, ClientID: "cid", Secret: "csecret"}))(t).ID)
	if r.State != "mapping" {
		t.Fatalf("the pull ended %s: %s", r.State, r.Error)
	}
	ch := moveAll(t, e, now, r.ID, map[string]map[string]string{
		"Opportunity.StageName": {"Value Proposition": "Needs Analysis", "Id. Decision Makers": "Needs Analysis", "Perception Analysis": "Proposal/Price Quote"},
		"Case.Status":           {"Working": "Open", "Escalated": "On hold"}})
	even(t, ch, "the seeded org")
	cameAcross(t, e, map[string]int{"account": org.count("Account"), "opportunity": org.count("Opportunity"), "support_case": org.count("Case"),
		"line_item": org.count("OpportunityLineItem"), "person": org.count("Contact") + org.count("Lead") - converted}, open+35000)

	seeding(t, bin, env, "-clear")
	for object, rows := range org.records {
		if object != "User" && len(rows) != before[object] {
			t.Errorf("-clear left %d %s of the seed's", len(rows)-before[object], object)
		}
	}
}

// mapGives is what the map gives the records of a source object that lack a field a stage needs.
func mapGives(t *testing.T, e *Engine, id int64, source, field, value string) {
	t.Helper()
	plan := must(e.ImportMapping(ctx, ana, id))(t)
	for i := range plan.Mapping.Objects {
		if om := &plan.Mapping.Objects[i]; om.Source == source {
			om.Defaults = map[string]string{field: value}
		}
	}
	must(e.SaveImportMapping(ctx, ana, id, plan.Mapping))(t)
}

// cameAcross checks the CRM holds what came, each table its count, and the open pipeline in dollars.
func cameAcross(t *testing.T, e *Engine, tables map[string]int, open int) {
	t.Helper()
	for table, n := range tables {
		if got := e.countOf(t, `SELECT count(*) FROM `+table+` x JOIN record r ON r.id = x.id WHERE r.deleted_at IS NULL`); got != int64(n) {
			t.Errorf("%d in %s, not %d", got, table, n)
		}
	}
	if got := e.countOf(t, `SELECT coalesce(sum(o.amount), 0) FROM opportunity o JOIN stage s ON s.id = o.stage_id WHERE s.category = 'open'`); got != int64(open)*100 {
		t.Errorf("the open pipeline is %d cents here, %d dollars there", got, open)
	}
}

// hsSeeded is the HubSpot stand-in as a seed writes to it: records made a hundred at a time
// with their associations, found by search, changed, archived, read across their associations
// either way, and properties made and archived.
type hsSeeded struct {
	*hsAccount
	made  int
	props map[string][]map[string]any
}

func hsSeedable() *hsSeeded {
	a := &hsSeeded{hsAccount: &hsAccount{records: map[string][]map[string]any{}, wide: true}, props: map[string][]map[string]any{}}
	for object, props := range hsProps {
		a.props[object] = slices.Clone(props)
	}
	// A real account offers every industry and ticket category; the fake's own lists name few.
	var industries []map[string]string
	for _, v := range []string{"RESTAURANTS", "HOSPITALITY", "HOSPITAL_HEALTH_CARE", "PRIMARY_SECONDARY_EDUCATION", "HIGHER_EDUCATION", "WINE_AND_SPIRITS",
		"EVENTS_SERVICES", "FOOD_PRODUCTION", "FOOD_BEVERAGES", "RANCHING"} {
		industries = append(industries, map[string]string{"label": strings.ReplaceAll(v, "_", " "), "value": v})
	}
	a.props["companies"] = slices.DeleteFunc(a.props["companies"], func(p map[string]any) bool { return p["name"] == "industry" })
	a.props["companies"] = append(a.props["companies"], map[string]any{"name": "industry", "label": "Industry", "type": "enumeration", "fieldType": "select", "hubspotDefined": true, "options": industries})
	a.props["tickets"] = append(a.props["tickets"], map[string]any{"name": "hs_ticket_category", "label": "Category", "type": "enumeration", "fieldType": "select", "hubspotDefined": true,
		"options": []map[string]string{{"label": "Product issue", "value": "PRODUCT_ISSUE"}, {"label": "Billing issue", "value": "BILLING_ISSUE"}, {"label": "General inquiry", "value": "GENERAL_INQUIRY"}}})
	// What every new account holds: HubSpot's sample company and its contact.
	hubspot := a.add("companies", map[string]any{"name": "HubSpot", "domain": "hubspot.com"}, nil)
	a.add("contacts", map[string]any{"firstname": "Maria", "lastname": "Johnson (Sample Contact)", "email": "emailmaria@hubspot.com", "lifecyclestage": "lead"},
		map[string][]string{"companies": {hubspot}})
	return a
}

func (a *hsSeeded) add(object string, props map[string]any, links map[string][]string) string {
	a.made++
	id := strconv.Itoa(1000 + a.made)
	at := time.Now().UTC().Format(time.RFC3339)
	kept := map[string]any{"hs_object_id": id, "hs_lastmodifieddate": at, "lastmodifieddate": at, "createdate": at}
	for k, v := range props {
		kept[k] = fmt.Sprint(v)
	}
	if links == nil {
		links = map[string][]string{}
	}
	a.records[object] = append(a.records[object], map[string]any{"id": id, "properties": kept, "indexed": maps.Clone(kept), "createdAt": at, "updatedAt": at, "links": links})
	return id
}

// settle is search catching up: it finds each record as it is now. Until then it finds one
// changed since as it was, as HubSpot's search does for some seconds after a change.
func (a *hsSeeded) settle() {
	for _, rows := range a.records {
		for _, r := range rows {
			r["indexed"] = maps.Clone(r["properties"].(map[string]any))
		}
	}
}

// object is the kind of record an id is.
func (a *hsSeeded) object(id string) string {
	for object, rows := range a.records {
		for _, r := range rows {
			if r["id"] == id {
				return object
			}
		}
	}
	return ""
}

// properties are an object's: HubSpot's own, those a seed made, and any its records hold.
func (a *hsSeeded) properties(object string) []map[string]any {
	out := slices.Clone(a.props[object])
	known := map[string]bool{}
	for _, p := range out {
		known[p["name"].(string)] = true
	}
	for _, r := range a.records[object] {
		for name, v := range r["properties"].(map[string]any) {
			if known[name] {
				continue
			}
			known[name] = true
			typ := "string"
			if _, err := time.Parse(time.RFC3339, v.(string)); err == nil {
				typ = "datetime"
			} else if _, err := strconv.ParseFloat(v.(string), 64); err == nil {
				typ = "number"
			}
			out = append(out, map[string]any{"name": name, "label": name, "type": typ, "hubspotDefined": true})
		}
	}
	return out
}

type hsInput struct {
	ID         string         `json:"id"`
	Properties map[string]any `json:"properties"`
	Links      []struct {
		To struct{ ID string }
	} `json:"associations"`
}

// hsReserved is an address at a top-level name reserved for examples and tests.
var hsReserved = regexp.MustCompile(`@[^@]*\.(example|test|invalid|localhost)$`)

type hsAsk struct {
	Inputs       []hsInput `json:"inputs"`
	Properties   []string  `json:"properties"`
	Limit        int       `json:"limit"`
	FilterGroups []struct {
		Filters []struct {
			Property string   `json:"propertyName"`
			Operator string   `json:"operator"`
			Value    any      `json:"value"`
			Values   []string `json:"values"`
		} `json:"filters"`
	} `json:"filterGroups"`
}

// plain says whether a search asks only for values (EQ and IN), as a seed's do.
func (q hsAsk) plain() bool {
	for _, g := range q.FilterGroups {
		for _, f := range g.Filters {
			if f.Operator != "IN" && f.Operator != "EQ" {
				return false
			}
		}
	}
	return true
}

func (a *hsSeeded) serve(f *fake, w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/"), "/")
	if r.Header.Get("Authorization") != "Bearer pat-na1-secret" || len(parts) < 4 {
		a.hsAccount.serve(f, w, r)
		return
	}
	raw, _ := io.ReadAll(r.Body)
	r.Body = readCloser{bytes.NewReader(raw)}
	var in hsAsk
	json.Unmarshal(raw, &in)
	object := parts[3]
	switch {
	case parts[1] == "objects" && len(parts) == 6 && parts[5] == "create" && slices.ContainsFunc(in.Inputs, func(x hsInput) bool {
		return hsReserved.MatchString(fmt.Sprint(x.Properties["email"]))
	}):
		// HubSpot refuses an address at a name reserved for examples, and makes none of the batch.
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]string{"status": "error", "category": "VALIDATION_ERROR", "message": "Property values were not valid: INVALID_EMAIL"})
	case parts[1] == "objects" && len(parts) == 6 && parts[5] == "create" && (object == "meetings" || object == "tasks") && slices.ContainsFunc(in.Inputs, func(x hsInput) bool {
		return x.Properties["hubspot_owner_id"] == nil
	}):
		// The account asks an owner of every meeting.
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]string{"status": "error", "category": "VALIDATION_ERROR", "message": "One or more validation errors: required properties were missing: [hubspot_owner_id]"})
	case parts[1] == "objects" && len(parts) == 6 && parts[5] == "create":
		var results []map[string]any
		for _, x := range in.Inputs {
			links := map[string][]string{}
			for _, l := range x.Links {
				to := a.object(l.To.ID)
				links[to] = append(links[to], l.To.ID)
			}
			id := a.add(object, x.Properties, links)
			results = append(results, map[string]any{"id": id, "properties": a.records[object][len(a.records[object])-1]["properties"]})
		}
		slices.Reverse(results) // an order of HubSpot's own
		writeJSON(w, map[string]any{"status": "COMPLETE", "results": results})
	case parts[1] == "objects" && len(parts) == 6 && parts[5] == "update":
		for _, x := range in.Inputs {
			for _, row := range a.records[object] {
				if row["id"] == x.ID {
					for k, v := range x.Properties {
						row["properties"].(map[string]any)[k] = fmt.Sprint(v)
					}
				}
			}
		}
		writeJSON(w, map[string]any{"status": "COMPLETE"})
	case parts[1] == "objects" && len(parts) == 6 && parts[5] == "archive":
		gone := map[string]bool{}
		for _, x := range in.Inputs {
			gone[x.ID] = true
		}
		for object, rows := range a.records {
			a.records[object] = slices.DeleteFunc(rows, func(row map[string]any) bool { return gone[row["id"].(string)] })
			for _, row := range a.records[object] {
				for to, ids := range row["links"].(map[string][]string) {
					row["links"].(map[string][]string)[to] = slices.DeleteFunc(ids, func(id string) bool { return gone[id] })
				}
			}
		}
		w.WriteHeader(http.StatusNoContent)
	case parts[1] == "objects" && len(parts) == 5 && parts[4] == "search" && in.plain():
		var results []map[string]any
		for _, row := range a.records[object] {
			props := row["indexed"].(map[string]any)
			keep := len(in.FilterGroups) == 0
			for _, g := range in.FilterGroups {
				all := true
				for _, f := range g.Filters {
					all = all && (slices.Contains(f.Values, fmt.Sprint(props[f.Property])) || f.Operator == "EQ" && fmt.Sprint(f.Value) == fmt.Sprint(props[f.Property]))
				}
				keep = keep || all
			}
			if keep {
				results = append(results, map[string]any{"id": row["id"], "properties": hsOnly(props, in.Properties)})
			}
		}
		writeJSON(w, map[string]any{"total": len(results), "results": results[:min(max(in.Limit, 1), len(results))]})
	case parts[1] == "objects" && len(parts) == 5 && r.Method == http.MethodPatch:
		var change struct {
			Properties map[string]any `json:"properties"`
		}
		json.Unmarshal(raw, &change)
		for _, row := range a.records[object] {
			if row["id"] == parts[4] {
				for k, v := range change.Properties {
					row["properties"].(map[string]any)[k] = fmt.Sprint(v)
				}
				row["properties"].(map[string]any)["hs_lastmodifieddate"] = time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
			}
		}
		writeJSON(w, map[string]any{"id": parts[4]})
	case parts[1] == "properties" && len(parts) == 4 && r.Method == http.MethodPost:
		var p map[string]any
		json.Unmarshal(raw, &p)
		a.props[object] = append(a.props[object], p)
		writeJSON(w, p)
	case parts[1] == "properties" && len(parts) == 5:
		i := slices.IndexFunc(a.props[object], func(p map[string]any) bool { return p["name"] == parts[4] })
		switch {
		case i < 0:
			w.WriteHeader(http.StatusNotFound)
			writeJSON(w, map[string]string{"status": "error", "category": "OBJECT_NOT_FOUND"})
		case r.Method == http.MethodDelete:
			a.props[object] = slices.Delete(a.props[object], i, i+1)
			w.WriteHeader(http.StatusNoContent)
		default:
			writeJSON(w, a.props[object][i])
		}
	case parts[1] == "properties" && len(parts) == 4 && (a.props[object] != nil || a.records[object] != nil):
		writeJSON(w, map[string]any{"results": a.properties(object)})
	case parts[1] == "associations" && len(parts) == 7:
		var results []map[string]any
		for _, x := range in.Inputs {
			var to []map[string]any
			for _, row := range a.records[object] {
				if row["id"] == x.ID {
					for _, id := range row["links"].(map[string][]string)[parts[4]] {
						to = append(to, map[string]any{"toObjectId": json.Number(id)})
					}
				}
			}
			for _, row := range a.records[parts[4]] {
				if slices.Contains(row["links"].(map[string][]string)[object], x.ID) {
					to = append(to, map[string]any{"toObjectId": json.Number(row["id"].(string))})
				}
			}
			if to != nil {
				results = append(results, map[string]any{"from": map[string]string{"id": x.ID}, "to": to})
			}
		}
		writeJSON(w, map[string]any{"status": "COMPLETE", "results": results})
	case parts[1] == "pipelines" && object == "deals":
		var st []map[string]any
		for i, s := range []string{"appointmentscheduled:Appointment Scheduled:0.2", "qualifiedtobuy:Qualified To Buy:0.4", "presentationscheduled:Presentation Scheduled:0.6",
			"decisionmakerboughtin:Decision Maker Bought-In:0.8", "contractsent:Contract Sent:0.9", "closedwon:Closed Won:1.0", "closedlost:Closed Lost:0.0"} {
			p := strings.Split(s, ":")
			st = append(st, map[string]any{"id": p[0], "label": p[1], "displayOrder": i, "metadata": map[string]string{"probability": p[2], "isClosed": fmt.Sprint(i >= 5)}})
		}
		writeJSON(w, map[string]any{"results": []map[string]any{{"id": "default", "label": "Sales Pipeline", "stages": st}}})
	case parts[1] == "pipelines" && object == "tickets":
		writeJSON(w, map[string]any{"results": []map[string]any{{"id": "0", "label": "Support Pipeline", "stages": []map[string]any{
			{"id": "1", "label": "New", "metadata": map[string]string{"ticketState": "OPEN"}}, {"id": "2", "label": "Waiting on contact", "metadata": map[string]string{"ticketState": "OPEN"}},
			{"id": "3", "label": "Waiting on us", "metadata": map[string]string{"ticketState": "OPEN"}}, {"id": "4", "label": "Closed", "metadata": map[string]string{"ticketState": "CLOSED"}}}}}})
	default:
		a.hsAccount.serve(f, w, r)
	}
}

func TestTheHubSpotSeedMovesAcross(t *testing.T) {
	e, now := pulling(t)
	acct := hsSeedable()
	f := newFake(t, e, acct.serve)
	was := hubspotAPI
	hubspotAPI = f.URL
	t.Cleanup(func() { hubspotAPI = was })
	bin := seeder(t, "hubspot")
	env := []string{"HUBSPOT_ADDRESS=" + onPlain(t, f), "HUBSPOT_TOKEN=pat-na1-secret"}
	count := func() map[string]int {
		out := map[string]int{}
		for object, rows := range acct.records {
			if len(rows) > 0 {
				out[object] = len(rows)
			}
		}
		return out
	}
	before := count()
	// What the run before example.com left: its 28 companies at <company>.example, and no contact.
	w := alderwood.Make(time.Now())
	leads := 0
	for _, a := range w.Accounts[:20] {
		acct.add("companies", map[string]any{"name": a.Name, "domain": strings.TrimSuffix(a.Domain, ".com")}, nil)
	}
	for _, l := range w.Leads {
		if _, at, _ := strings.Cut(l.Email, "@"); l.Became == nil && leads < 8 {
			acct.add("companies", map[string]any{"name": l.Company, "domain": strings.TrimSuffix(at, ".com")}, nil)
			leads++
		}
	}

	acct.settle()
	said := seeding(t, bin, env)
	acct.settle()
	made := count()
	for _, c := range acct.records["companies"][1:] {
		if domain := c["properties"].(map[string]any)["domain"].(string); !strings.HasSuffix(domain, ".example.com") {
			t.Errorf("%s is still at %s", c["properties"].(map[string]any)["name"], domain)
		}
	}
	if hsReserved.MatchString("dana.reyes@brightwaterhotelgroup.example.com") || !hsReserved.MatchString("dana.reyes@brightwaterhotelgroup.example") {
		t.Error("the stand-in tells a reserved name from example.com wrongly")
	}
	for object, n := range map[string]int{"companies": 28, "contacts": 68, "deals": 35, "tickets": 15} {
		if got := made[object] - before[object]; got != n {
			t.Errorf("the seed made %d %s, not %d\n%s", got, object, n, said)
		}
	}
	for _, object := range []string{"notes", "calls", "emails", "meetings", "tasks"} {
		if made[object] == 0 {
			t.Errorf("the seed made no %s", object)
		}
	}
	open := 0
	for _, d := range acct.records["deals"] {
		props := d["properties"].(map[string]any)
		if links := d["links"].(map[string][]string); len(links["companies"]) != 1 || len(links["contacts"]) == 0 {
			t.Errorf("%s is on %v", props["dealname"], links)
		}
		if n, _ := strconv.Atoi(props["amount"].(string)); props["dealstage"] != "closedwon" && props["dealstage"] != "closedlost" {
			open += n
		}
	}
	for _, c := range acct.records["contacts"][1:] {
		if len(c["links"].(map[string][]string)["companies"]) != 1 {
			t.Errorf("%s is on no company", c["properties"].(map[string]any)["email"])
		}
	}
	for _, object := range []string{"companies", "contacts", "deals", "tickets", "meetings", "tasks"} {
		for _, r := range acct.records[object][before[object]:] {
			if r["properties"].(map[string]any)["hubspot_owner_id"] != "501" {
				t.Errorf("%s %s has no owner", object, r["id"])
			}
		}
	}
	if again := seeding(t, bin, env); !maps.Equal(count(), made) {
		t.Errorf("run again, the seed made more: %v, then %v\n%s", made, count(), again)
	}
	if look := seeding(t, bin, env, "-look"); !strings.Contains(look, fmt.Sprintf("Open pipeline %d.00 in 17", open)) {
		t.Errorf("-look says:\n%s", look)
	}
	if out := seeding(t, bin, env, "-change"); !strings.Contains(out, "amount is now") {
		t.Errorf("-change says: %s", out)
	}
	open = 0
	for _, d := range acct.records["deals"] {
		if props := d["properties"].(map[string]any); props["dealstage"] != "closedwon" && props["dealstage"] != "closedlost" {
			n, _ := strconv.Atoi(props["amount"].(string))
			open += n
		}
	}

	r := pullAll(t, e, now, must(e.StartPull(ctx, ana, "hubspot", base.Credentials{Token: "pat-na1-secret"}))(t).ID)
	if r.State != "mapping" {
		t.Fatalf("the pull ended %s: %s", r.State, r.Error)
	}
	mapGives(t, e, r.ID, "deals", "closed_reason", "Other")
	ch := moveAll(t, e, now, r.ID, map[string]map[string]string{
		"deals.dealstage": {"Appointment Scheduled": "Prospecting", "Qualified To Buy": "Qualification", "Presentation Scheduled": "Needs Analysis",
			"Decision Maker Bought-In": "Proposal/Price Quote", "Contract Sent": "Negotiation/Review"},
		"tickets.hs_pipeline_stage": {"Waiting on contact": "Pending", "Waiting on us": "Open"}})
	even(t, ch, "the seeded account")
	cameAcross(t, e, map[string]int{"account": len(acct.records["companies"]), "person": len(acct.records["contacts"]), "opportunity": len(acct.records["deals"]),
		"support_case": len(acct.records["tickets"])}, open)

	// A run that made a company twice, as one did before what it changed was known: -clear takes both.
	for _, a := range w.Accounts[:3] {
		acct.add("companies", map[string]any{"name": a.Name, "domain": a.Domain}, nil)
	}
	acct.settle()
	seeding(t, bin, env, "-clear")
	if left := count(); !maps.Equal(left, before) {
		t.Errorf("-clear left %v of %v", left, before)
	}
	if slices.ContainsFunc(acct.props["companies"], func(p map[string]any) bool { return p["name"] == "tier" || p["name"] == "kitchen_size" }) {
		t.Error("-clear left the properties")
	}
}

// zdSeeded is the Zendesk stand-in as a seed writes to it: organizations made in bulk, people
// made or brought up to date one by one, tickets imported with their comments, a ticket's
// comment added, all of them deleted, and the desk's rules and help center made and deleted,
// each bulk call answered by a job.
type zdSeeded struct {
	*zdAccount
	made  int
	kinds map[string][]map[string]any
}

func zdSeedable() *zdSeeded {
	at := "2026-06-01T10:00:00Z"
	z := &zdSeeded{zdAccount: &zdAccount{comments: map[string][]map[string]any{}, size: 1000}, made: 8000, kinds: map[string][]map[string]any{
		// What a new trial holds of its own: a macro and the help center's permission group.
		"macros":            {{"id": 1, "title": "Customer not responding", "active": true, "actions": []map[string]any{{"field": "status", "value": "pending"}}}},
		"permission_groups": {{"id": 7, "name": "Admins"}},
		// And what the first version of the seed left there.
		"triggers":            {{"id": 2, "title": "Tag urgent", "active": true}},
		"organization_fields": {{"id": 3, "key": "region", "title": "Region", "type": "text", "active": true}},
	}}
	z.orgs = []map[string]any{{"id": 9001, "name": "Granite Works", "domain_names": []string{"granite.example"}, "updated_at": at, "created_at": at}}
	z.users = []map[string]any{{"id": 7100, "name": "Ana Ortiz", "email": "ana@northwind.example", "role": "admin", "updated_at": at, "created_at": at},
		{"id": 7001, "name": "Kit Lane", "email": "kit@granite.example", "role": "end-user", "organization_id": 9001, "updated_at": at, "created_at": at}}
	z.tickets = []map[string]any{{"id": 501, "subject": "Belt slipping", "description": "The belt slips.", "status": "open", "priority": "high", "requester_id": 7001,
		"organization_id": 9001, "updated_at": at, "created_at": at}}
	z.comments["501"] = []map[string]any{{"id": 1, "public": true, "author_id": 7001, "plain_body": "The belt slips.", "created_at": at}}
	return z
}

func (z *zdSeeded) next() int { z.made++; return z.made }

func zdNum(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return 0
}

var zdKinds = regexp.MustCompile(`^/api/v2/(macros|triggers|automations|views|organization_fields|slas/policies|guide/permission_groups|help_center/categories|help_center/sections|help_center/articles|help_center/categories/(\d+)/sections|help_center/sections/(\d+)/articles)(?:/(\d+))?$`)

func (z *zdSeeded) serve(f *fake, w http.ResponseWriter, r *http.Request) {
	p := strings.TrimSuffix(r.URL.Path, ".json")
	if p == "/oauth/tokens" {
		if r.ParseForm(); r.PostForm.Get("scope") == "read write" && r.PostForm.Get("client_secret") == "zd-secret" {
			z.token++
			writeJSON(w, map[string]any{"access_token": fmt.Sprintf("zd-access-%d", z.token), "token_type": "bearer"})
			return
		}
	}
	if r.Header.Get("Authorization") != fmt.Sprintf("Bearer zd-access-%d", z.token) {
		z.zdAccount.serve(f, w, r)
		return
	}
	var in map[string]any
	json.NewDecoder(r.Body).Decode(&in)
	now := time.Now().UTC().Format(time.RFC3339)
	done := func() { writeJSON(w, map[string]any{"job_status": map[string]any{"id": "j1", "status": "completed"}}) }
	ids := map[int]bool{}
	for _, id := range strings.Split(r.URL.Query().Get("ids"), ",") {
		n, _ := strconv.Atoi(id)
		ids[n] = true
	}
	gone := func(rows []map[string]any) []map[string]any {
		return slices.DeleteFunc(rows, func(row map[string]any) bool { return ids[zdNum(row["id"])] })
	}
	m := zdKinds.FindStringSubmatch(p)
	switch {
	case p == "/api/v2/organizations" && r.Method == http.MethodGet:
		writeJSON(w, map[string]any{"organizations": z.orgs, "meta": map[string]any{"has_more": false}})
	case p == "/api/v2/organizations/create_many":
		for _, o := range in["organizations"].([]any) {
			org := o.(map[string]any)
			org["id"], org["created_at"], org["updated_at"] = z.next(), now, now
			z.orgs = append(z.orgs, org)
		}
		done()
	case p == "/api/v2/users" && r.URL.Query().Get("role") == "end-user":
		writeJSON(w, map[string]any{"users": slices.DeleteFunc(slices.Clone(z.users), func(u map[string]any) bool { return u["role"] != "end-user" }), "meta": map[string]any{"has_more": false}})
	case p == "/api/v2/users/create_or_update":
		user := in["user"].(map[string]any)
		user["organization_id"], user["updated_at"] = zdNum(user["organization_id"]), now
		if i := slices.IndexFunc(z.users, func(x map[string]any) bool { return x["email"] == user["email"] }); i >= 0 {
			maps.Copy(z.users[i], user)
			user = z.users[i]
		} else {
			user["id"], user["created_at"] = z.next(), now
			z.users = append(z.users, user)
		}
		writeJSON(w, map[string]any{"user": user})
	case p == "/api/v2/imports/tickets/create_many":
		for _, x := range in["tickets"].([]any) {
			t := x.(map[string]any)
			id := z.next()
			var said []map[string]any
			for i, c := range t["comments"].([]any) {
				c := c.(map[string]any)
				said = append(said, map[string]any{"id": id*10 + i, "public": c["public"], "author_id": zdNum(c["author_id"]), "plain_body": c["body"], "created_at": c["created_at"]})
			}
			z.comments[fmt.Sprint(id)] = said
			delete(t, "comments")
			t["id"], t["description"], t["requester_id"], t["organization_id"], t["assignee_id"] = id, said[0]["plain_body"], zdNum(t["requester_id"]), zdNum(t["organization_id"]), zdNum(t["assignee_id"])
			z.tickets = append(z.tickets, t)
		}
		done()
	case strings.HasPrefix(p, "/api/v2/tickets/") && r.Method == http.MethodPut:
		c := in["ticket"].(map[string]any)["comment"].(map[string]any)
		id := strings.Split(p, "/")[4]
		z.comments[id] = append(z.comments[id], map[string]any{"id": z.next(), "public": c["public"], "author_id": 7100, "plain_body": c["body"], "created_at": now})
		for _, t := range z.tickets {
			if fmt.Sprint(t["id"]) == id {
				t["updated_at"] = now
			}
		}
		writeJSON(w, map[string]any{"ticket": map[string]any{"id": id}})
	case p == "/api/v2/tickets/destroy_many":
		for _, t := range z.tickets {
			if ids[zdNum(t["id"])] {
				t["status"] = "deleted"
			}
		}
		done()
	case p == "/api/v2/deleted_tickets/destroy_many":
		z.tickets = gone(z.tickets)
		done()
	case p == "/api/v2/users/destroy_many":
		z.users = gone(z.users)
		done()
	case strings.HasPrefix(p, "/api/v2/deleted_users/"):
		w.WriteHeader(http.StatusOK)
	case p == "/api/v2/organizations/destroy_many":
		z.orgs = gone(z.orgs)
		done()
	case strings.HasSuffix(p, "/count"):
		n := map[string]int{"/api/v2/organizations/count": len(z.orgs), "/api/v2/tickets/count": len(slices.DeleteFunc(slices.Clone(z.tickets), func(t map[string]any) bool { return t["status"] == "deleted" })),
			"/api/v2/users/count": len(slices.DeleteFunc(slices.Clone(z.users), func(u map[string]any) bool { return u["role"] != "end-user" }))}[p]
		writeJSON(w, map[string]any{"count": map[string]any{"value": n, "refreshed_at": now}})
	case p == "/api/v2/satisfaction_ratings":
		writeJSON(w, map[string]any{"satisfaction_ratings": []any{}, "meta": map[string]any{"has_more": false}})
	case m != nil:
		kind := path.Base(m[1])
		if kind == "policies" {
			kind = "sla_policies"
		}
		switch {
		case r.Method == http.MethodDelete:
			id, _ := strconv.Atoi(m[4])
			ids[id] = true
			z.kinds[kind] = gone(z.kinds[kind])
			if kind == "categories" {
				z.kinds["sections"] = slices.DeleteFunc(z.kinds["sections"], func(s map[string]any) bool {
					if gone := zdNum(s["category_id"]) == id; gone {
						ids[zdNum(s["id"])] = true
						return true
					}
					return false
				})
				z.kinds["articles"] = slices.DeleteFunc(z.kinds["articles"], func(a map[string]any) bool { return ids[zdNum(a["section_id"])] })
			}
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost:
			for key, v := range in {
				row := v.(map[string]any)
				row["id"] = z.next()
				if m[2] != "" {
					row["category_id"], _ = strconv.Atoi(m[2])
				}
				if m[3] != "" {
					row["section_id"], _ = strconv.Atoi(m[3])
				}
				z.kinds[kind] = append(z.kinds[kind], row)
				writeJSON(w, map[string]any{key: row})
			}
		default:
			rows := z.kinds[kind]
			if m[2]+m[3] != "" {
				rows = slices.DeleteFunc(slices.Clone(rows), func(row map[string]any) bool {
					return fmt.Sprint(row["category_id"]) != m[2] && fmt.Sprint(row["section_id"]) != m[3]
				})
			}
			writeJSON(w, map[string]any{kind: append([]map[string]any{}, rows...), "meta": map[string]any{"has_more": false}})
		}
	default:
		z.zdAccount.serve(f, w, r)
	}
}

func TestTheZendeskSeedMovesAcross(t *testing.T) {
	e, now := pulling(t)
	desk := zdSeedable()
	f := newFake(t, e, desk.serve)
	desk.cdn = cdn(t, e).URL
	bin := seeder(t, "zendesk")
	env := []string{"ZENDESK_ADDRESS=" + onPlain(t, f), "ZENDESK_CLIENT_ID=crm", "ZENDESK_SECRET=zd-secret"}
	w := alderwood.Make(time.Now())
	orgs, people := map[string]bool{}, map[string]bool{}
	for _, t := range w.Tickets {
		orgs[t.Account.Name], people[t.Person.Email] = true, true
	}

	said := seeding(t, bin, env)
	sizes := func() []int {
		return []int{len(desk.orgs), len(desk.users), len(desk.tickets), len(desk.kinds["macros"]), len(desk.kinds["categories"]), len(desk.kinds["sections"]),
			len(desk.kinds["articles"])}
	}
	made := sizes()
	if want := []int{1 + len(orgs), 2 + len(people), 41, 4, 1, 2, 5}; !slices.Equal(made, want) || len(desk.comments) != 41 {
		t.Errorf("the desk holds %v, not %v\n%s", made, want, said)
	}
	for _, ticket := range desk.tickets[1:] {
		if zdNum(ticket["requester_id"]) == 0 || zdNum(ticket["organization_id"]) == 0 {
			t.Errorf("%s has no requester or organization", ticket["subject"])
		}
	}
	if again := seeding(t, bin, env); !slices.Equal(sizes(), made) {
		t.Errorf("run again, the seed made more: %v, then %v\n%s", made, sizes(), again)
	}
	if look := seeding(t, bin, env, "-look"); !strings.Contains(look, "tickets/count                            41") {
		t.Errorf("-look says:\n%s", look)
	}
	if out := seeding(t, bin, env, "-change"); !strings.Contains(out, "has a new note") {
		t.Errorf("-change says: %s", out)
	}

	r := pullAll(t, e, now, must(e.StartPull(ctx, ana, "zendesk", base.Credentials{Address: f.URL, ClientID: "crm", Secret: "zd-secret"}))(t).ID)
	if r.State != "mapping" {
		t.Fatalf("the pull ended %s: %s", r.State, r.Error)
	}
	ch := moveAll(t, e, now, r.ID, map[string]map[string]string{"tickets.status": {"hold": "On hold"}})
	even(t, ch, "the seeded desk")
	cameAcross(t, e, map[string]int{"account": len(desk.orgs), "person": len(desk.users) - 1, "support_case": len(desk.tickets)}, 0)
	if n := e.countOf(t, `SELECT count(*) FROM item i JOIN support_case c ON c.conversation_id = i.conversation_id WHERE i.kind = 'note' AND i.is_public = 0`); n < 30 {
		t.Errorf("only %d internal notes came on the cases", n)
	}

	seeding(t, bin, env, "-clear")
	if left := sizes(); !slices.Equal(left, []int{0, 1, 0, 1, 0, 0, 0}) || len(desk.kinds["triggers"]) != 0 || len(desk.kinds["organization_fields"]) != 0 {
		t.Errorf("-clear left %v, %d triggers and %d organization fields", left, len(desk.kinds["triggers"]), len(desk.kinds["organization_fields"]))
	}
}
