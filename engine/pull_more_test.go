package engine

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

// ---- HubSpot ----

type hsAccount struct {
	cdn     string
	wide    bool // pages of a hundred, as HubSpot's own
	records map[string][]map[string]any
	revoked bool
	limited int
}

func hsFake() *hsAccount {
	a := &hsAccount{records: map[string][]map[string]any{}}
	at := "2025-03-01T10:00:00Z"
	rec := func(object, id string, props map[string]any, links map[string][]string) {
		props["hs_lastmodifieddate"], props["lastmodifieddate"] = at, at
		if links == nil {
			links = map[string][]string{}
		}
		a.records[object] = append(a.records[object], map[string]any{"id": id, "properties": props, "createdAt": at, "updatedAt": at, "links": links})
	}
	rec("companies", "11", map[string]any{"name": "Bighorn Outfitters", "domain": "bighorn.example", "website": "bighorn.example", "annualrevenue": "300000", "tier": "gold",
		"industry": "RANCHING", "hubspot_owner_id": "501"}, nil)
	rec("companies", "12", map[string]any{"name": "Snowy Range Lodge", "domain": "snowyrange.example", "website": "snowyrange.example", "annualrevenue": "75000.5", "tier": "silver"}, nil)
	rec("contacts", "21", map[string]any{"firstname": "Gil", "lastname": "Park", "email": "gil@bighorn.example", "company": "Bighorn Outfitters", "lifecyclestage": "customer",
		"hubspot_owner_id": "502"}, map[string][]string{"companies": {"11"}})
	rec("contacts", "22", map[string]any{"firstname": "Hana", "lastname": "Cole", "email": "hana@snowyrange.example", "lifecyclestage": "lead", "hs_lead_status": "OPEN"}, map[string][]string{"companies": {"12"}})
	// HubSpot makes a company of a new contact's address, with no name: it shows it by its domain.
	rec("companies", "13", map[string]any{"domain": "example.org", "website": "example.org"}, nil)
	rec("contacts", "23", map[string]any{"firstname": "Ivo", "lastname": "Dunn", "email": "ivo@example.org", "lifecyclestage": "subscriber"}, map[string][]string{"companies": {"13"}})
	rec("deals", "31", map[string]any{"dealname": "Guided hunts", "amount": "12000.25", "dealstage": "appointmentscheduled", "closedate": "2026-11-30T00:00:00Z"}, map[string][]string{"companies": {"11"}, "contacts": {"21"}})
	rec("deals", "32", map[string]any{"dealname": "Lodge booking", "amount": "800", "dealstage": "closedwon", "closedate": "2026-01-15T00:00:00Z"}, map[string][]string{"companies": {"12"}})
	rec("tickets", "41", map[string]any{"subject": "Refund", "content": "Asked for a refund.", "hs_pipeline_stage": "1", "hs_ticket_priority": "HIGH"}, map[string][]string{"companies": {"11"}, "contacts": {"21"}})
	rec("tasks", "45", map[string]any{"hs_task_subject": "Send the refund form", "hs_task_body": "<p>By <b>Friday</b>.</p>", "hs_task_status": "NOT_STARTED", "hs_timestamp": "2026-12-12T17:00:00Z"},
		map[string][]string{"contacts": {"21"}})
	rec("notes", "51", map[string]any{"hs_note_body": "<p>Prefers mornings.</p>", "hs_timestamp": at, "hs_attachment_ids": "901;902"}, map[string][]string{"contacts": {"21"}})
	// HubSpot puts a mail on its ticket's deal too.
	rec("emails", "52", map[string]any{"hs_email_subject": "Refund", "hs_email_text": "Please refund me.", "hs_email_direction": "INCOMING_EMAIL", "hs_timestamp": at},
		map[string][]string{"tickets": {"41"}, "contacts": {"21"}, "deals": {"31"}})
	rec("emails", "54", map[string]any{"hs_email_subject": "Hello there", "hs_email_html": "<span>Hey Hana,</span><br><br>Dates for spring?", "hs_email_direction": "EMAIL", "hs_timestamp": at},
		map[string][]string{"contacts": {"22"}})
	rec("calls", "53", map[string]any{"hs_call_title": "Call with Gil", "hs_call_body": "Talked dates.", "hs_call_direction": "OUTBOUND", "hs_call_duration": "60000", "hs_timestamp": at}, map[string][]string{"deals": {"31"}})
	rec("2-111", "61", map[string]any{"plate": "WY 123", "make": "Ford"}, map[string][]string{})
	return a
}

// hsProps are the account's properties, each with HubSpot's own label: a choice holds its
// value on records and shows its label, and the stock ones a real account has fill one field
// twice here (a company's domain and website, a contact's company and its association).
var hsProps = map[string][]map[string]any{
	"companies": {{"name": "name", "label": "Company name", "type": "string", "fieldType": "text", "hubspotDefined": true}, {"name": "domain", "label": "Company Domain Name", "type": "string", "hubspotDefined": true},
		{"name": "website", "label": "Website URL", "type": "string", "hubspotDefined": true},
		{"name": "annualrevenue", "label": "Annual Revenue", "type": "number", "hubspotDefined": true}, {"name": "tier", "label": "Tier", "type": "enumeration", "fieldType": "select",
			"options": []map[string]string{{"label": "Gold", "value": "gold"}, {"label": "Silver", "value": "silver"}}},
		{"name": "industry", "label": "Industry", "type": "enumeration", "fieldType": "select", "hubspotDefined": true,
			"options": []map[string]string{{"label": "Computer Software", "value": "COMPUTER_SOFTWARE"}, {"label": "Ranching", "value": "RANCHING"}}},
		{"name": "hubspot_owner_id", "type": "enumeration", "hubspotDefined": true}},
	"contacts": {{"name": "firstname", "label": "First Name", "type": "string", "hubspotDefined": true}, {"name": "lastname", "label": "Last Name", "type": "string", "hubspotDefined": true},
		{"name": "email", "label": "Email", "type": "string", "hubspotDefined": true}, {"name": "company", "label": "Company Name", "type": "string", "hubspotDefined": true},
		{"name": "hs_lead_status", "label": "Lead Status", "type": "enumeration", "fieldType": "radio", "hubspotDefined": true,
			"options": []map[string]string{{"label": "New", "value": "NEW"}, {"label": "Open", "value": "OPEN"}}},
		{"name": "hs_content_membership_status", "label": "Status", "type": "enumeration", "fieldType": "select", "hubspotDefined": true,
			"options": []map[string]string{{"label": "Active", "value": "active"}, {"label": "Inactive", "value": "inactive"}}},
		{"name": "lifecyclestage", "label": "Lifecycle Stage", "type": "enumeration", "hubspotDefined": true,
			"options": []map[string]string{{"label": "Subscriber", "value": "subscriber"}, {"label": "Lead", "value": "lead"}, {"label": "Opportunity", "value": "opportunity"}, {"label": "Customer", "value": "customer"}, {"label": "Other", "value": "other"}}}},
	"deals": {{"name": "dealname", "label": "Deal Name", "type": "string", "hubspotDefined": true}, {"name": "amount", "label": "Amount", "type": "number", "hubspotDefined": true},
		{"name": "dealstage", "label": "Deal Stage", "type": "enumeration", "hubspotDefined": true}, {"name": "closedate", "label": "Close Date", "type": "datetime", "hubspotDefined": true}},
	"tickets": {{"name": "subject", "label": "Ticket name", "type": "string", "hubspotDefined": true}, {"name": "content", "label": "Ticket description", "type": "string", "fieldType": "textarea", "hubspotDefined": true},
		{"name": "hs_pipeline_stage", "label": "Ticket status", "type": "enumeration", "hubspotDefined": true},
		{"name": "hs_ticket_priority", "label": "Priority", "type": "enumeration", "fieldType": "select", "hubspotDefined": true,
			"options": []map[string]string{{"label": "Low", "value": "LOW"}, {"label": "Medium", "value": "MEDIUM"}, {"label": "High", "value": "HIGH"}}}},
	"tasks": {{"name": "hs_task_subject", "label": "Task Title", "type": "string", "hubspotDefined": true}, {"name": "hs_task_body", "label": "Task Notes", "type": "string", "fieldType": "html", "hubspotDefined": true},
		{"name": "hs_task_status", "label": "Task Status", "type": "enumeration", "fieldType": "select", "hubspotDefined": true,
			"options": []map[string]string{{"label": "Not started", "value": "NOT_STARTED"}, {"label": "Completed", "value": "COMPLETED"}}},
		{"name": "hs_timestamp", "label": "Due date", "type": "datetime", "hubspotDefined": true}},
	"notes": {{"name": "hs_note_body", "label": "Note body", "type": "string", "fieldType": "html", "hubspotDefined": true}, {"name": "hs_timestamp", "label": "Activity date", "type": "datetime", "hubspotDefined": true}},
	"emails": {{"name": "hs_email_subject", "label": "Email subject", "type": "string", "hubspotDefined": true}, {"name": "hs_email_text", "label": "Text", "type": "string", "fieldType": "textarea", "hubspotDefined": true},
		{"name": "hs_email_html", "label": "Email body", "type": "string", "fieldType": "html", "hubspotDefined": true}, {"name": "hs_timestamp", "label": "Activity date", "type": "datetime", "hubspotDefined": true}},
	"calls": {{"name": "hs_call_title", "label": "Call Title", "type": "string", "hubspotDefined": true}, {"name": "hs_call_body", "label": "Call notes", "type": "string", "fieldType": "html", "hubspotDefined": true},
		{"name": "hs_call_duration", "label": "Call duration", "type": "number", "hubspotDefined": true}, {"name": "hs_timestamp", "label": "Activity date", "type": "datetime", "hubspotDefined": true}},
	"2-111": {{"name": "plate", "label": "Plate", "type": "string"}, {"name": "make", "label": "Make", "type": "string"}},
}

// A free account's contacts have 410 properties, and a large account's many more: here last
// name and lifecycle stage come after 1,400, more than a list's address can name.
func init() {
	c := hsProps["contacts"]
	var more []map[string]any
	for i := range 1400 {
		more = append(more, map[string]any{"name": fmt.Sprintf("hs_analytics_%04d", i), "label": fmt.Sprintf("Analytics %d", i), "type": "string", "hubspotDefined": true})
	}
	hsProps["contacts"] = slices.Concat(c[:1], more, c[1:])
}

// hsOnly is a record's properties as HubSpot answers them: those asked for, and the few it always gives.
func hsOnly(props map[string]any, asked []string) map[string]any {
	out := map[string]any{}
	for _, k := range append(asked, "hs_object_id", "createdate", "lastmodifieddate", "hs_lastmodifieddate") {
		if v, ok := props[k]; ok {
			out[k] = v
		}
	}
	return out
}

func (a *hsAccount) serve(f *fake, w http.ResponseWriter, r *http.Request) {
	if a.revoked || r.Header.Get("Authorization") != "Bearer pat-na1-secret" {
		w.WriteHeader(401)
		writeJSON(w, map[string]string{"status": "error", "message": "Authentication credentials not found.", "category": "INVALID_AUTHENTICATION"})
		return
	}
	// What the real API refuses: an empty cursor (a first page names none), and a long address
	// (it took 12.5 KB, and refused 25 KB with 414).
	if after, ok := r.URL.Query()["after"]; ok && after[0] == "" {
		w.WriteHeader(400)
		writeJSON(w, map[string]string{"status": "error", "category": "VALIDATION_ERROR"})
		return
	}
	if len(r.URL.RequestURI()) > 16<<10 {
		w.WriteHeader(414)
		return
	}
	w.Header().Set("X-HubSpot-RateLimit-Max", "100")
	w.Header().Set("X-HubSpot-RateLimit-Remaining", "5")
	w.Header().Set("X-HubSpot-RateLimit-Interval-Milliseconds", "10000")
	p := strings.TrimPrefix(r.URL.Path, "/")
	parts := strings.Split(p, "/")
	switch {
	case p == "account-info/2026-09/details":
		writeJSON(w, map[string]any{"portalId": 4242, "companyCurrency": "USD", "uiDomain": "app.hubspot.com"})
	case p == "crm/owners/2026-09":
		if r.URL.Query().Get("after") == "" {
			writeJSON(w, map[string]any{"results": []map[string]any{{"id": "501", "email": "ana@northwind.example", "firstName": "Ana", "lastName": "Ortiz"}}, "paging": map[string]any{"next": map[string]string{"after": "2"}}})
		} else {
			writeJSON(w, map[string]any{"results": []map[string]any{{"id": "502", "email": "jo@bighorn.example", "firstName": "Jo", "lastName": "Hart"}}})
		}
	case p == "crm-object-schemas/2026-09/schemas":
		writeJSON(w, map[string]any{"results": []map[string]any{{"objectTypeId": "2-111", "name": "vehicles", "primaryDisplayProperty": "plate", "labels": map[string]string{"singular": "Vehicle", "plural": "Vehicles"}}}})
	case len(parts) == 4 && parts[0] == "crm" && parts[1] == "properties":
		if props, ok := hsProps[parts[3]]; ok {
			writeJSON(w, map[string]any{"results": props})
			return
		}
		w.WriteHeader(403)
		writeJSON(w, map[string]string{"status": "error", "message": "This app hasn't been granted all required scopes", "category": "MISSING_SCOPES"})
	case len(parts) == 4 && parts[0] == "crm" && parts[1] == "pipelines":
		if parts[3] == "deals" {
			writeJSON(w, map[string]any{"results": []map[string]any{{"label": "Sales Pipeline", "stages": []map[string]any{
				{"id": "appointmentscheduled", "label": "Prospecting", "metadata": map[string]string{"probability": "0.2", "isClosed": "false"}},
				{"id": "closedwon", "label": "Closed Won", "metadata": map[string]string{"probability": "1.0", "isClosed": "true"}}}}}})
		} else {
			writeJSON(w, map[string]any{"results": []map[string]any{{"label": "Support Pipeline", "stages": []map[string]any{
				{"id": "1", "label": "New", "metadata": map[string]string{"ticketState": "OPEN"}}, {"id": "4", "label": "Closed", "metadata": map[string]string{"ticketState": "CLOSED"}}}}}})
		}
	case len(parts) == 7 && parts[0] == "crm" && parts[1] == "associations" && parts[6] == "read":
		var in struct {
			Inputs []struct{ ID string } `json:"inputs"`
		}
		json.NewDecoder(r.Body).Decode(&in)
		var results []map[string]any
		for _, x := range in.Inputs {
			for _, row := range a.records[parts[3]] {
				if row["id"] == x.ID {
					var to []map[string]any
					for _, id := range row["links"].(map[string][]string)[parts[4]] {
						n, _ := strconv.Atoi(id)
						to = append(to, map[string]any{"toObjectId": n, "associationTypes": []map[string]any{{"category": "HUBSPOT_DEFINED", "typeId": 1}}})
					}
					if to != nil {
						results = append(results, map[string]any{"from": map[string]string{"id": x.ID}, "to": to})
					}
				}
			}
		}
		writeJSON(w, map[string]any{"status": "COMPLETE", "results": results})
	case p == "files/v3/files/901" || p == "files/v3/files/902":
		size := map[string]int{"901": 12, "902": 999999999}[parts[3]]
		writeJSON(w, map[string]any{"id": parts[3], "name": map[string]string{"901": "brochure", "902": "drone footage"}[parts[3]], "extension": map[string]string{"901": "pdf", "902": "mov"}[parts[3]], "size": size})
	case strings.HasSuffix(p, "/signed-url"):
		writeJSON(w, map[string]any{"url": a.cdn + "/" + parts[3], "expiresAt": "2030-01-01T00:00:00Z"})
	case p == "crm/lists/2026-09/search":
		writeJSON(w, map[string]any{"lists": []map[string]any{{"listId": "1", "name": "Gold customers", "processingType": "DYNAMIC"}}})
	case len(parts) == 6 && parts[0] == "crm" && parts[1] == "objects" && parts[5] == "read":
		var in struct {
			Inputs     []struct{ ID string } `json:"inputs"`
			Properties []string              `json:"properties"`
		}
		json.NewDecoder(r.Body).Decode(&in)
		var results []map[string]any
		for _, x := range in.Inputs {
			for _, row := range a.records[parts[3]] {
				if row["id"] == x.ID {
					results = append(results, map[string]any{"id": x.ID, "properties": hsOnly(row["properties"].(map[string]any), in.Properties), "createdAt": row["createdAt"], "updatedAt": row["updatedAt"], "archived": false})
				}
			}
		}
		writeJSON(w, map[string]any{"status": "COMPLETE", "results": results})
	case len(parts) >= 4 && parts[0] == "crm" && parts[1] == "objects":
		if a.limited > 0 && len(parts) == 4 {
			a.limited--
			w.WriteHeader(429)
			writeJSON(w, map[string]any{"status": "error", "message": "You have reached your ten_secondly_rolling limit.", "errorType": "RATE_LIMIT", "policyName": "TEN_SECONDLY_ROLLING"})
			return
		}
		rows := a.records[parts[3]]
		after, limit := r.URL.Query().Get("after"), 2
		if a.wide {
			limit = 100
		}
		asked := strings.Split(r.URL.Query().Get("properties"), ",")
		search := len(parts) == 5
		if search {
			var q struct {
				Limit        int      `json:"limit"`
				After        string   `json:"after"`
				Properties   []string `json:"properties"`
				FilterGroups []struct {
					Filters []struct {
						Property string `json:"propertyName"`
						Value    int64  `json:"value"`
					} `json:"filters"`
				} `json:"filterGroups"`
			}
			json.NewDecoder(r.Body).Decode(&q)
			after, limit, asked = q.After, min(q.Limit, max(limit, 2)), q.Properties
			// Search reaches so many results at most, as HubSpot's documents say.
			if from, _ := strconv.Atoi(q.After); from+limit > hsSearchMost {
				w.WriteHeader(400)
				writeJSON(w, map[string]string{"status": "error", "message": "Paging beyond 10,000 results is not supported."})
				return
			}
			if len(q.FilterGroups) > 0 {
				since := time.UnixMilli(q.FilterGroups[0].Filters[0].Value)
				var kept []map[string]any
				for _, row := range rows {
					at, _ := time.Parse(time.RFC3339, row["properties"].(map[string]any)[q.FilterGroups[0].Filters[0].Property].(string))
					if !at.Before(since) {
						kept = append(kept, row)
					}
				}
				rows = kept
				sort.SliceStable(rows, func(i, j int) bool {
					p := q.FilterGroups[0].Filters[0].Property
					return rows[i]["properties"].(map[string]any)[p].(string) < rows[j]["properties"].(map[string]any)[p].(string)
				})
			}
		}
		from, _ := strconv.Atoi(after)
		end := min(from+limit, len(rows))
		var results []map[string]any
		for _, row := range rows[from:end] {
			out := map[string]any{"id": row["id"], "properties": hsOnly(row["properties"].(map[string]any), asked), "createdAt": row["createdAt"], "updatedAt": row["updatedAt"], "archived": false}
			if !search {
				assoc := map[string]any{}
				for to, ids := range row["links"].(map[string][]string) {
					var list []map[string]string
					for _, id := range ids {
						list = append(list, map[string]string{"id": id, "type": "x"})
					}
					assoc[to] = map[string]any{"results": list}
				}
				out["associations"] = assoc
			}
			results = append(results, out)
		}
		body := map[string]any{"results": results, "total": len(rows)}
		if end < len(rows) {
			body["paging"] = map[string]any{"next": map[string]any{"after": strconv.Itoa(end), "link": "https://api.hubapi.com/x"}}
		}
		writeJSON(w, body)
	default:
		w.WriteHeader(404)
		writeJSON(w, map[string]string{"status": "error", "message": "not found"})
	}
}

func TestHubSpotComesAcrossByItsKey(t *testing.T) {
	e, now := pulling(t)
	acct := hsFake()
	f := newFake(t, e, acct.serve)
	acct.cdn = cdn(t, e).URL
	was := hubspotAPI
	hubspotAPI = f.URL
	t.Cleanup(func() { hubspotAPI = was })
	acct.limited = 1
	r := must(e.StartPull(ctx, ana, "hubspot", base.Credentials{Token: "pat-na1-secret"}))(t)
	if r.Source != "hubspot:4242" {
		t.Fatalf("the run: %+v", r)
	}
	// Mid-object, where it got to is kept: a page in, the rest to come.
	partway := false
	for range 20 {
		e.Work(ctx)
		*now = now.Add(time.Minute)
		if e.countOf(t, `SELECT count(*) FROM import_pull WHERE import_run_id = ? AND position <> '' AND is_done = 0`, r.ID) > 0 {
			partway = true
			break
		}
	}
	if !partway {
		t.Error("no object was ever part-way: each page should be kept as it comes")
	}
	r = pullAll(t, e, now, r.ID)
	if r.State != "mapping" {
		t.Fatalf("the pull ended %s: %s", r.State, r.Error)
	}
	ch := moveAll(t, e, now, r.ID, nil)
	if ch.Look != 1 || len(ch.Refused) != 1 || ch.Refused[0].ID != "902" {
		t.Fatalf("HubSpot: the file over the limit should be the one listed: %s %+v", ch.Line, ch.Refused)
	}
	ch.Look, ch.Refused = 0, nil
	even(t, ch, "HubSpot")
	customCame(t, e, r.ID, "2-111", "make", "", 1, true)
	if n := e.countOf(t, `SELECT count(*) FROM file WHERE name = 'brochure.pdf'`); n != 1 {
		t.Errorf("the note's attachment came %d times", n)
	}
	if n := e.countOf(t, `SELECT count(*) FROM person p JOIN record r ON r.id = p.id JOIN _object o ON o.id = r.object_id WHERE o.name = 'lead'`); n != 2 {
		t.Errorf("%d leads: the lifecycle stage before Opportunity makes a lead", n)
	}
	if n := e.countOf(t, `SELECT count(*) FROM item i JOIN support_case c ON c.conversation_id = i.conversation_id WHERE i.kind = 'email' AND i.is_public = 1`); n != 1 {
		t.Errorf("the ticket's mail is %d replies in its conversation", n)
	}
	if n := e.countOf(t, `SELECT count(*) FROM opportunity o JOIN external_ref x ON x.record_id = o.id WHERE o.account_id IS NOT NULL`); n != 2 {
		t.Errorf("%d deals are on their companies", n)
	}
	// What people see there is what they see here: a choice by its label, formatted words as
	// plain, and the stock properties each in the field it is meant for.
	for query, want := range map[string]string{
		`SELECT tier__c || ' ' || industry || ' ' || website FROM account WHERE name = 'Bighorn Outfitters'`:                                                  "Gold Ranching https://bighorn.example",
		`SELECT status FROM person WHERE first_name = 'Hana'`:                                                                                                 "Open",
		`SELECT p.account_id = a.id FROM person p, account a WHERE p.first_name = 'Gil' AND a.name = 'Bighorn Outfitters'`:                                    "1",
		`SELECT c.description || ' ' || c.priority || ' ' || s.name FROM support_case c JOIN stage s ON s.id = c.stage_id`:                                    "Asked for a refund. High New",
		`SELECT p.first_name || ' ' || o.name FROM task t JOIN person p ON p.id = t.who_id JOIN record r ON r.id = p.id JOIN _object o ON o.id = r.object_id`: "Gil contact",
		`SELECT p.first_name || ' ' || o.name FROM item i JOIN conversation_link k ON k.conversation_id = i.conversation_id JOIN person p ON p.id = k.record_id
			JOIN record r ON r.id = p.id JOIN _object o ON o.id = r.object_id WHERE i.kind = 'email' AND i.direction = 'out'`: "Hana lead",
		`SELECT name FROM account WHERE website = 'https://example.org'`:                                                                                          "example.org",
		`SELECT o.name || ' ' || p.first_name FROM opportunity_contact_role r JOIN opportunity o ON o.id = r.opportunity_id JOIN person p ON p.id = r.contact_id`: "Guided hunts Gil",
		`SELECT subject || ': ' || description FROM task`:                                                                                                         "Send the refund form: By Friday.",
		`SELECT body FROM item WHERE kind = 'note'`:                                                                                                               "Prefers mornings.",
		`SELECT c.subject || ': ' || i.body FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.kind = 'email' AND i.direction = 'out'`:           "Hello there: Hey Hana,\n\nDates for spring?",
		`SELECT c.subject || ' ' || i.duration_seconds FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.kind = 'call'`:                         "Call with Gil 60",
	} {
		var got string
		if err := e.DB().QueryRow(query).Scan(&got); err != nil || got != want {
			t.Errorf("%s: %q, want %q (%v)", query, got, want, err)
		}
	}

	acct.records["deals"][1]["properties"].(map[string]any)["amount"] = "900"
	acct.records["deals"][1]["properties"].(map[string]any)["hs_lastmodifieddate"] = now.Add(time.Hour).Format(time.RFC3339)
	*now = now.Add(2 * time.Hour)
	again := pullAll(t, e, now, must(e.PullAgain(ctx, ana, r.ID))(t).ID)
	ch = moveAll(t, e, now, again.ID, nil)
	even(t, ch, "what changed in HubSpot")
	if ch.Total != 1 {
		t.Errorf("the second pull moved %d: %s", ch.Total, ch.Line)
	}
	// Search answers no links: the changed deal keeps its company all the same.
	if n := e.countOf(t, `SELECT count(*) FROM opportunity o JOIN external_ref x ON x.record_id = o.id AND x.ref = 'hubspot:4242:deals:32' JOIN external_ref a ON a.record_id = o.account_id AND a.ref = 'hubspot:4242:companies:12'`); n != 1 {
		t.Error("a deal changed in HubSpot lost its company on the second pull")
	}

	acct.revoked = true
	third := must(e.PullAgain(ctx, ana, again.ID))(t)
	third = pullAll(t, e, now, third.ID)
	if third.State != "failed" || !strings.Contains(third.Error, "didn’t accept the key") || strings.Contains(third.Error, "pat-na1") {
		t.Errorf("a revoked key: %s %q", third.State, third.Error)
	}
	must(e.FinishImport(ctx, ana, r.ID))(t)
	noKeyLeft(t, e, "pat-na1-secret")
}

// A pull that stopped as it began says so on its page, with HubSpot's answer, and is pulled again
// whole with the key it kept: it never goes on reading, and the key needn't be found again.
func TestAPullThatStoppedSaysSo(t *testing.T) {
	e, now := pulling(t)
	acct := hsFake()
	f := newFake(t, e, acct.serve)
	acct.cdn = cdn(t, e).URL
	was := hubspotAPI
	hubspotAPI = f.URL
	t.Cleanup(func() { hubspotAPI = was })
	r := must(e.StartPull(ctx, ana, "hubspot", base.Credentials{Token: "pat-na1-secret"}))(t)
	acct.revoked = true
	pullAll(t, e, now, r.ID)
	plan := must(e.ImportMapping(ctx, ana, r.ID))(t)
	if plan.Run.State != "failed" || plan.Run.FailedIn != "receiving" || !strings.Contains(plan.Run.Error, "didn’t accept the key") || !plan.Run.HasToken || !plan.Run.KeyRefused {
		t.Fatalf("a pull that stopped as it began: %+v", plan.Run)
	}
	acct.revoked = false
	again := must(e.PullAgain(ctx, ana, r.ID))(t)
	if again.Since != nil {
		t.Errorf("a pull that never loaded is pulled again for what changed since %s", *again.Since)
	}
	if again = pullAll(t, e, now, again.ID); again.State != "mapping" {
		t.Fatalf("pulled again it ended %s: %s", again.State, again.Error)
	}
	if _, err := e.PullAgain(ctx, ana, again.ID); err == nil || !strings.Contains(err.Error(), "Load the first pull") {
		t.Errorf("a pull waiting to be mapped was pulled again: %v", err)
	}
}

// ---- Zendesk ----

type zdAccount struct {
	cdn                  string
	orgs, users, tickets []map[string]any
	comments             map[string][]map[string]any
	limited              int
	size                 int // the most an incremental page holds: 2 unless set, so paging is proved
	token                int
	refused              bool // the OAuth client was deleted there
	broken               bool // it answers 400 to whatever is asked
}

func zdFake() *zdAccount {
	at := "2025-03-01T10:00:00Z"
	z := &zdAccount{comments: map[string][]map[string]any{}}
	z.orgs = []map[string]any{
		{"id": 9001, "name": "Granite Works", "domain_names": []string{"granite.example"}, "updated_at": at, "created_at": at, "organization_fields": map[string]any{"region": "north"}},
		{"id": 9002, "name": "Prairie Seed", "domain_names": []string{}, "updated_at": at, "created_at": at},
		{"id": 9003, "name": "LP Holdings", "domain_names": []string{}, "updated_at": at, "created_at": at},
		{"id": 9004, "name": "Medicine Bow Clinic", "domain_names": []string{"medbow.example"}, "updated_at": at, "created_at": at},
	}
	z.users = []map[string]any{
		{"id": 7001, "name": "Kit Lane", "email": "kit@granite.example", "role": "end-user", "organization_id": 9001, "updated_at": at, "created_at": at},
		{"id": 7002, "name": "Lou Mar", "email": "lou@medbow.example", "role": "end-user", "organization_id": 9004, "updated_at": at, "created_at": at},
		{"id": 7100, "name": "Ana Ortiz", "email": "ana@northwind.example", "role": "admin", "updated_at": at, "created_at": at},
	}
	z.tickets = []map[string]any{
		{"id": 501, "subject": "Belt slipping", "description": "The belt slips.", "status": "open", "priority": "high", "requester_id": 7001, "organization_id": 9001, "assignee_id": 7100,
			"tags": []string{"belt", "urgent"}, "group_id": 1, "custom_fields": []map[string]any{{"id": 360001, "value": "model_x"}}, "satisfaction_rating": map[string]any{"score": "good", "id": 1}, "updated_at": at, "created_at": at},
		{"id": 502, "subject": "Invoice copy", "description": "Send it again.", "status": "hold", "priority": "low", "requester_id": 7002, "organization_id": 9004, "updated_at": at, "created_at": at},
		{"id": 503, "subject": "Seed order", "description": "Late.", "status": "solved", "organization_id": 9002, "updated_at": at, "created_at": at},
	}
	z.comments["501"] = []map[string]any{{"id": 1, "public": true, "author_id": 7001, "plain_body": "The belt slips.", "created_at": at,
		"attachments": []map[string]any{{"id": 801, "file_name": "belt.jpg", "content_url": "/attachments/token/abc/?name=belt.jpg", "size": 9}, {"id": 802, "file_name": "video.mp4", "content_url": "/attachments/token/big/?name=video.mp4", "size": 300 << 20}}},
		{"id": 2, "public": false, "author_id": 7100, "plain_body": "Known issue with model X.", "created_at": at}, {"id": 3, "public": true, "author_id": 7100, "plain_body": "A new belt is on its way.", "created_at": at}}
	return z
}

func (z *zdAccount) serve(f *fake, w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	switch {
	case strings.HasPrefix(p, "/attachments/token/"):
		http.Redirect(w, r, z.cdn+"/"+strings.Split(p, "/")[3], http.StatusFound)
		return
	}
	if p == "/oauth/tokens" {
		r.ParseForm()
		if z.refused || r.PostForm.Get("client_secret") != "zd-secret" || r.PostForm.Get("scope") != "read" {
			w.WriteHeader(401)
			writeJSON(w, map[string]string{"error": "invalid_client"})
			return
		}
		z.token++
		writeJSON(w, map[string]any{"access_token": fmt.Sprintf("zd-access-%d", z.token), "token_type": "bearer", "expires_in": 1800})
		return
	}
	if r.Header.Get("Authorization") != fmt.Sprintf("Bearer zd-access-%d", z.token) {
		w.WriteHeader(401)
		writeJSON(w, map[string]string{"error": "Couldn't authenticate you"})
		return
	}
	if z.broken {
		w.WriteHeader(400)
		writeJSON(w, map[string]string{"error": "InvalidEndpoint"})
		return
	}
	w.Header().Set("X-Rate-Limit", "200")
	w.Header().Set("X-Rate-Limit-Remaining", "150")
	start := func() int64 { n, _ := strconv.ParseInt(r.URL.Query().Get("start_time"), 10, 64); return n }
	since := func(rows []map[string]any) []map[string]any {
		var out []map[string]any
		for _, row := range rows {
			at, _ := time.Parse(time.RFC3339, row["updated_at"].(string))
			if at.Unix() >= start() {
				out = append(out, row)
			}
		}
		return out
	}
	page := func(key string, rows []map[string]any) {
		from, _ := strconv.Atoi(r.URL.Query().Get("cursor"))
		if r.URL.Query().Get("cursor") == "" {
			rows = since(rows)
		}
		end := min(from+cmp.Or(z.size, 2), len(rows))
		body := map[string]any{key: rows[from:end], "end_of_stream": end >= len(rows), "after_cursor": strconv.Itoa(end)}
		if end < len(rows) {
			body["after_url"] = f.URL + r.URL.Path + "?cursor=" + strconv.Itoa(end)
		}
		writeJSON(w, body)
	}
	switch {
	case p == "/api/v2/users/me.json":
		writeJSON(w, map[string]any{"user": map[string]any{"id": 7100, "role": "admin"}})
	case p == "/api/v2/users" && r.URL.Query().Get("role[]") != "":
		writeJSON(w, map[string]any{"users": []map[string]any{z.users[2]}, "meta": map[string]any{"has_more": false}})
	case p == "/api/v2/groups":
		writeJSON(w, map[string]any{"groups": []map[string]any{{"id": 1, "name": "Support"}}, "meta": map[string]any{"has_more": false}})
	case p == "/api/v2/organization_fields":
		writeJSON(w, map[string]any{"organization_fields": []map[string]any{{"key": "region", "title": "Region", "type": "text", "active": true}}, "meta": map[string]any{"has_more": false}})
	case p == "/api/v2/user_fields":
		writeJSON(w, map[string]any{"user_fields": []any{}, "meta": map[string]any{"has_more": false}})
	case p == "/api/v2/ticket_fields":
		writeJSON(w, map[string]any{"ticket_fields": []map[string]any{{"id": 360001, "title": "Model", "type": "tagger", "active": true, "removable": true,
			"custom_field_options": []map[string]string{{"name": "Model X", "value": "model_x"}}}, {"id": 1, "title": "Subject", "type": "subject", "removable": false}}, "meta": map[string]any{"has_more": false}})
	case strings.HasSuffix(p, "/count"):
		n := map[string]int{"/api/v2/organizations/count": len(z.orgs), "/api/v2/users/count": 2, "/api/v2/tickets/count": len(z.tickets)}[p]
		writeJSON(w, map[string]any{"count": map[string]any{"value": n, "refreshed_at": "2025-03-01T10:00:00Z"}})
	case strings.HasPrefix(p, "/api/v2/incremental/"):
		if z.limited > 0 {
			z.limited--
			w.Header().Set("Retry-After", "45")
			w.WriteHeader(429)
			return
		}
		switch p {
		case "/api/v2/incremental/organizations":
			rows := since(z.orgs)
			if r.URL.Query().Get("page") == "2" {
				writeJSON(w, map[string]any{"organizations": rows[min(2, len(rows)):], "count": len(rows) - 2, "end_of_stream": true, "end_time": 1740823200})
				return
			}
			body := map[string]any{"organizations": rows[:min(2, len(rows))], "count": min(2, len(rows)), "end_of_stream": len(rows) <= 2, "end_time": 1740823200}
			if len(rows) > 2 {
				body["next_page"] = f.URL + p + "?start_time=1&page=2"
			}
			writeJSON(w, body)
		case "/api/v2/incremental/users/cursor":
			page("users", z.users)
		case "/api/v2/incremental/tickets/cursor":
			page("tickets", z.tickets)
		}
	case strings.HasPrefix(p, "/api/v2/tickets/") && strings.HasSuffix(p, "/comments"):
		id := strings.Split(p, "/")[4]
		raw, _ := json.Marshal(z.comments[id])
		writeJSON(w, map[string]any{"comments": json.RawMessage(strings.ReplaceAll(string(raw), `"/attachments/`, `"`+f.URL+`/attachments/`)), "meta": map[string]any{"has_more": false}})
	case p == "/api/v2/group_memberships":
		writeJSON(w, map[string]any{"group_memberships": []map[string]any{{"user_id": 7100, "group_id": 1}}, "meta": map[string]any{"has_more": false}})
	case p == "/api/v2/satisfaction_ratings":
		writeJSON(w, map[string]any{"satisfaction_ratings": []map[string]any{{"ticket_id": 501, "score": "good", "comment": "Fast and kind.", "updated_at": "2025-03-02T10:00:00Z"},
			{"ticket_id": 503, "score": "offered"}}, "meta": map[string]any{"has_more": false}})
	case p == "/api/v2/macros":
		writeJSON(w, map[string]any{"macros": []map[string]any{{"title": "Belt shipped", "active": true, "actions": []map[string]any{{"field": "comment_value", "value": "A new belt is on its way."}}}}, "meta": map[string]any{"has_more": false}})
	case p == "/api/v2/slas/policies":
		writeJSON(w, map[string]any{"sla_policies": []map[string]any{{"title": "Standard", "policy_metrics": []map[string]any{{"priority": "normal", "metric": "first_reply_time", "target": 240}}}}, "next_page": nil})
	case p == "/api/v2/views":
		writeJSON(w, map[string]any{"views": []map[string]any{{"title": "Open urgent", "active": true, "conditions": map[string]any{"all": []map[string]any{{"field": "priority", "operator": "is", "value": "urgent"}}}}}, "meta": map[string]any{"has_more": false}})
	case p == "/api/v2/triggers":
		writeJSON(w, map[string]any{"triggers": []map[string]any{{"title": "Notify requester", "active": true, "conditions": map[string]any{"all": []map[string]any{{"field": "update_type", "operator": "is", "value": "Create"}}},
			"actions": []map[string]any{{"field": "notification_user", "value": []string{"requester_id", "Received", "We got it."}}}}}, "meta": map[string]any{"has_more": false}})
	case p == "/api/v2/automations":
		writeJSON(w, map[string]any{"automations": []map[string]any{{"title": "Close solved", "active": true, "conditions": map[string]any{"all": []map[string]any{{"field": "status", "operator": "is", "value": "solved"}}},
			"actions": []map[string]any{{"field": "status", "value": "closed"}}}}, "meta": map[string]any{"has_more": false}})
	case p == "/api/v2/ticket_forms":
		writeJSON(w, map[string]any{"ticket_forms": []map[string]any{{"name": "Default", "active": true}}})
	case strings.HasPrefix(p, "/api/v2/help_center/"):
		writeJSON(w, map[string]any{strings.TrimPrefix(p, "/api/v2/help_center/"): []any{}, "meta": map[string]any{"has_more": false}})
	default:
		w.WriteHeader(404)
		writeJSON(w, map[string]string{"error": "InvalidEndpoint"})
	}
}

// Salesforce's accounts and Zendesk's organizations, two systems into one: by domain, by name and
// by Zendesk's id held on the Salesforce account, each shown for a yes; then the tickets land as
// cases on the Salesforce accounts, their public comments replies and internal ones notes.
func TestSalesforceAndZendeskBecomeOne(t *testing.T) {
	e, now := pulling(t)
	org := sfFake()
	sf := newFake(t, e, org.serve)
	r := pullAll(t, e, now, must(e.StartPull(ctx, ana, "salesforce", base.Credentials{Address: sf.URL, ClientID: "cid", Secret: "csecret"}))(t).ID)
	moveAll(t, e, now, r.ID, nil)
	accounts := e.countOf(t, `SELECT count(*) FROM account`)

	zd := zdFake()
	zd.limited = 1
	zf := newFake(t, e, zd.serve)
	zd.cdn = cdn(t, e).URL
	zr := must(e.StartPull(ctx, ana, "zendesk", base.Credentials{Address: zf.URL, ClientID: "crm", Secret: "zd-secret"}))(t)
	zr = pullAll(t, e, now, zr.ID)
	if zr.State != "mapping" {
		t.Fatalf("the Zendesk pull ended %s: %s", zr.State, zr.Error)
	}
	kinds := map[string]bool{}
	for _, a := range zr.Manifest.Automations {
		kinds[a.Kind+":"+a.Name] = true
	}
	for _, want := range []string{"macro:Belt shipped", "sla:Standard", "view:Open urgent", "flow:Notify requester", "flow:Close solved", "form:Default", "team:Support"} {
		if !kinds[want] {
			t.Errorf("To rebuild doesn't name %s", want)
		}
	}
	matches := must(e.Matches(ctx, ana, zr.ID))(t)
	why := map[string]string{}
	for _, m := range matches {
		why[m.Name] = m.Why + " " + m.Here
		ok(t, e.DecideMatch(ctx, ana, zr.ID, m.Object, m.ID, m.Record, true))
	}
	if why["Granite Works"] != "domain Granite Works Inc" || why["Prairie Seed"] != "name Prairie Seed Co" || why["LP Holdings"] != "id Laramie Plains Ltd" || len(matches) != 3 {
		t.Fatalf("the matches: %v", why)
	}
	ch := moveAll(t, e, now, zr.ID, map[string]map[string]string{"tickets.status": {"hold": "On hold"}})
	if ch.Look != 1 || len(ch.Refused) != 1 || ch.Refused[0].ID != "802" {
		t.Fatalf("Zendesk: the attachment over the limit should be the one listed: %s %+v", ch.Line, ch.Refused)
	}
	// It is listed by its own name, with why it didn't come and where it still is.
	if big := ch.Refused[0]; big.Name != "video.mp4" || !strings.Contains(big.Note, "over 250 MB") || !strings.Contains(big.Note, "still in Zendesk") {
		t.Errorf("the attachment over the limit is listed as %q: %s", big.Name, big.Note)
	}
	ch.Look, ch.Refused = 0, nil
	even(t, ch, "Zendesk")
	if n := e.countOf(t, `SELECT count(*) FROM file f JOIN external_ref x ON x.record_id = f.record_id AND x.ref LIKE 'zendesk:%:tickets:501' WHERE f.name = 'belt.jpg'`); n != 1 {
		t.Errorf("the comment's attachment is on its case %d times", n)
	}
	if n := e.countOf(t, `SELECT count(*) FROM account`); n != accounts+1 {
		t.Errorf("%d accounts after Zendesk, %d before: only Medicine Bow is new", n, accounts)
	}
	if n := e.countOf(t, `SELECT count(*) FROM support_case c JOIN external_ref x ON x.record_id = c.account_id AND x.ref LIKE 'salesforce:%' JOIN external_ref z ON z.record_id = c.id AND z.ref LIKE 'zendesk:%'`); n != 2 {
		t.Errorf("%d of Zendesk's tickets landed on Salesforce's accounts", n)
	}
	if n := e.countOf(t, `SELECT count(*) FROM record WHERE name = 'Granite Works Inc'`); n != 1 {
		t.Error("the matched account's name was changed by the other system")
	}
	// A person keeps their name, which Zendesk holds whole, and stands on their organization's account.
	if n := e.countOf(t, `SELECT count(*) FROM person p JOIN record a ON a.id = p.account_id WHERE p.first_name = 'Kit' AND p.last_name = 'Lane' AND a.name = 'Granite Works Inc'`); n != 1 {
		t.Error("Kit Lane of Granite Works came without a name, or on no account")
	}
	replies := e.countOf(t, `SELECT count(*) FROM item i JOIN support_case c ON c.conversation_id = i.conversation_id JOIN external_ref x ON x.record_id = c.id AND x.ref LIKE 'zendesk:%:tickets:501' WHERE i.is_public = 1`)
	notes := e.countOf(t, `SELECT count(*) FROM item i JOIN support_case c ON c.conversation_id = i.conversation_id JOIN external_ref x ON x.record_id = c.id AND x.ref LIKE 'zendesk:%:tickets:501' WHERE i.is_public = 0 AND i.kind = 'note'`)
	if replies != 2 || notes != 1 {
		t.Errorf("ticket 501's conversation: %d replies and %d notes, want 2 and 1", replies, notes)
	}
	customCame(t, e, zr.ID, "tickets", "field_360001", "", 4, false) // with Salesforce's one case
	// The rating, with its comment, as the desk keeps one; the ticket's tags as tags.
	if n := e.countOf(t, `SELECT count(*) FROM support_case c JOIN external_ref x ON x.record_id = c.id AND x.ref LIKE 'zendesk:%:tickets:501'
		JOIN csat r ON r.case_id = c.id AND r.score = 5 AND r.remark = 'Fast and kind.' WHERE c.satisfaction = 'Good'`); n != 1 {
		t.Error("ticket 501's good rating and its comment didn't land on its case")
	}
	if n := e.countOf(t, `SELECT count(*) FROM record_tag rt JOIN tag g ON g.id = rt.tag_id JOIN external_ref x ON x.record_id = rt.record_id AND x.ref LIKE 'zendesk:%:tickets:501' WHERE g.name IN ('belt', 'urgent')`); n != 2 {
		t.Errorf("ticket 501 carries %d of its two tags", n)
	}
	for _, u := range zr.Manifest.Users {
		if u.ID == "u7100" && !slices.Contains(u.Teams, "g1") {
			t.Error("Ana's group there wasn't read")
		}
	}
	must(e.FinishImport(ctx, ana, zr.ID))(t)
	must(e.FinishImport(ctx, ana, r.ID))(t)
	noKeyLeft(t, e, "zd-secret", "csecret", "zd-access-")
}

// Salesforce's own Data Export, for an edition without the API: a zip of CSV files named by
// object, headers the fields' API names, custom ones ending __c, attachments' bodies in a folder.
func TestASalesforceDataExportComesAcrossByFile(t *testing.T) {
	e, now := pulling(t)
	raw := zipped{
		"User.csv": "\"Id\",\"FirstName\",\"LastName\",\"Email\"\n\"005000000000001\",\"Ana\",\"Ortiz\",\"ana@northwind.example\"\n\"005000000000002\",\"Erin\",\"Voss\",\"erin@granite.example\"\n",
		"Account.csv": "\"Id\",\"Name\",\"Industry\",\"AnnualRevenue\",\"Tier__c\",\"OwnerId\",\"CreatedById\",\"CreatedDate\",\"LastModifiedDate\"\n" +
			"\"001000000000001\",\"Granite Works\",\"Mining\",\"2500000.5\",\"Gold\",\"005000000000001\",\"005000000000001\",\"2025-03-01T10:00:00.000Z\",\"2025-03-02T10:00:00.000Z\"\n" +
			"\"001000000000002\",\"Prairie Seed\",\"Agriculture\",\"125000\",\"Silver\",\"005000000000002\",\"005000000000001\",\"2025-03-01T10:00:00.000Z\",\"2025-03-01T10:00:00.000Z\"\n",
		"Contact.csv": "\"Id\",\"FirstName\",\"LastName\",\"Email\",\"AccountId\",\"OwnerId\"\n\"003000000000001\",\"Dana\",\"Reyes\",\"dana@granite.example\",\"001000000000001\",\"005000000000001\"\n",
		"Lead.csv": "\"Id\",\"FirstName\",\"LastName\",\"Company\",\"Email\",\"IsConverted\",\"ConvertedContactId\"\n\"00Q000000000001\",\"Fay\",\"North\",\"North Ranch\",\"fay@northranch.example\",\"false\",\"\"\n" +
			"\"00Q000000000002\",\"Dana\",\"Reyes\",\"Granite Works\",\"dana@granite.example\",\"true\",\"003000000000001\"\n",
		"Opportunity.csv": "\"Id\",\"Name\",\"StageName\",\"Amount\",\"CloseDate\",\"AccountId\",\"IsClosed\",\"IsWon\"\n\"006000000000001\",\"Granite crusher\",\"Prospecting\",\"48000.75\",\"2026-12-31\",\"001000000000001\",\"false\",\"false\"\n" +
			"\"006000000000002\",\"Seed drills\",\"Closed Won\",\"9000\",\"2026-06-30\",\"001000000000002\",\"true\",\"true\"\n",
		"Project__c.csv":              "\"Id\",\"Name\",\"Account__c\",\"Budget__c\"\n\"a01000000000001\",\"Quarry survey\",\"001000000000001\",\"1500\"\n",
		"Attachment.csv":              "\"Id\",\"Name\",\"ParentId\",\"BodyLength\"\n\"00P000000000001\",\"survey.txt\",\"001000000000001\",\"11\"\n",
		"Attachments/00P000000000001": "survey body",
	}.bytes(t)
	r := upload(t, e, "WE_00D000000000001_1.zip", raw, 4096)
	if r.State != "mapping" || r.Kind != "salesforce" || r.Source != "salesforce:00D000000000001" {
		t.Fatalf("the export was read as %s %s %s: %s", r.Kind, r.State, r.Source, r.Error)
	}
	plan := must(e.ImportMapping(ctx, ana, r.ID))(t)
	to := map[string]string{}
	for _, om := range plan.Mapping.Objects {
		to[om.Source] = om.To + map[bool]string{true: "+"}[om.Make]
		for _, fm := range om.Fields {
			to[om.Source+"."+fm.Source] = fm.To
		}
	}
	for k, want := range map[string]string{"Account": "account", "Project__c": "+", "Attachment": "file", "Account.Tier__c": "tier__c", "Contact.AccountId": "account_id", "Attachment.ParentId": "on"} {
		if to[k] != want {
			t.Errorf("%s maps to %q, want %q", k, to[k], want)
		}
	}
	// A name with no label of its own is said as people would say it, there and on what is made here.
	label := map[string]string{}
	for _, om := range plan.Mapping.Objects {
		label[om.Source] = om.Label
		for _, fm := range om.Fields {
			label[om.Source+"."+fm.Source] = fm.Label
		}
	}
	if label["Project__c"] != "Project" || label["Account.Tier__c"] != "Tier" || label["Account.AnnualRevenue"] != "Annual revenue" {
		t.Errorf("labels: %v", label)
	}
	ch := moveAll(t, e, now, r.ID, nil)
	even(t, ch, "the Data Export")
	if o := e.Catalog().ByName["project__c"]; o == nil || o.Label != "Project" || o.Plural != "Projects" {
		t.Errorf("the object made: %+v", o)
	}
	customCame(t, e, r.ID, "Project__c", "Account__c", "Budget__c", 1, true)
	if n := e.countOf(t, `SELECT count(*) FROM person WHERE email = 'dana@granite.example'`); n != 1 {
		t.Errorf("Dana is %d people", n)
	}
	if n := e.countOf(t, `SELECT count(*) FROM file`); n != 1 {
		t.Errorf("%d files came", n)
	}
}

// The hostile way: an address that isn't the system's, an answer that sends the CRM elsewhere,
// one too large, one malformed, a next page on another host, and a key that never shows.
func TestAPullIsNeverLedAstray(t *testing.T) {
	e, now := pulling(t)
	for _, address := range []string{"https://evil.example.com", "https://acme.my.salesforce.com.evil.example", "https://127.0.0.1:1", "http://acme.my.salesforce.com", "https://user@acme.my.salesforce.com"} {
		_, err := e.StartPull(ctx, ana, "salesforce", base.Credentials{Address: address, ClientID: "cid", Secret: "csecret"})
		if err == nil || !strings.Contains(err.Error(), "isn’t Salesforce’s own address") && !strings.Contains(err.Error(), "Salesforce") {
			t.Errorf("%s was called: %v", address, err)
		}
	}
	_, err := e.StartPull(ctx, ana, "zendesk", base.Credentials{Address: "acme.zendesk.com.evil.example", ClientID: "x", Secret: "y"})
	refused(t, err, 400, "That isn’t Zendesk’s own address.")

	mode := ""
	zd := zdFake()
	f := newFake(t, e, func(f *fake, w http.ResponseWriter, r *http.Request) {
		switch {
		case mode == "redirect" && r.URL.Path != "/oauth/tokens":
			http.Redirect(w, r, "https://evil.example.com/steal", http.StatusFound)
		case mode == "huge" && strings.HasPrefix(r.URL.Path, "/api/v2/incremental/"):
			w.Write([]byte(`{"organizations": [`))
			for range 40 << 20 / 64 {
				w.Write([]byte(`{"id": 1, "name": "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"},`))
			}
		case mode == "malformed" && strings.HasPrefix(r.URL.Path, "/api/v2/incremental/"):
			w.Write([]byte(`{"organizations": [{"id": 1,`))
		case mode == "elsewhere" && r.URL.Path == "/api/v2/incremental/organizations":
			writeJSON(w, map[string]any{"organizations": []any{}, "next_page": "https://evil.example.com/api/v2/incremental/organizations?page=2", "end_of_stream": false})
		case mode == "error" && strings.HasPrefix(r.URL.Path, "/api/v2/incremental/"):
			w.WriteHeader(500)
			w.Write([]byte(r.Header.Get("Authorization")))
		default:
			zd.serve(f, w, r)
		}
	})
	for _, m := range []struct{ mode, says string }{{"redirect", "redirect"}, {"huge", "larger than any page"}, {"malformed", "can’t read"}, {"elsewhere", "isn’t its own"}, {"error", "answered 500"}} {
		mode = ""
		r := must(e.StartPull(ctx, ana, "zendesk", base.Credentials{Address: f.URL, ClientID: "crm", Secret: "zd-secret"}))(t)
		mode = m.mode
		r = pullAll(t, e, now, r.ID)
		if r.State != "failed" || !strings.Contains(r.Error, m.says) {
			t.Errorf("%s: %s %q", m.mode, r.State, r.Error)
		}
		if strings.Contains(r.Error, "zd-access") || strings.Contains(r.Error, "zd-secret") {
			t.Errorf("%s: the key is in what it says: %q", m.mode, r.Error)
		}
		ok(t, e.ForgetImport(ctx, ana, r.ID))
	}
	var said string
	e.DB().QueryRow(`SELECT group_concat(error, ' ') FROM job`).Scan(&said)
	if strings.Contains(said, "zd-") {
		t.Errorf("a job's error holds the key: %q", said)
	}

	// A pull forgotten mid-way stops, and takes its key with it.
	mode = ""
	r := must(e.StartPull(ctx, ana, "zendesk", base.Credentials{Address: f.URL, ClientID: "crm", Secret: "zd-secret"}))(t)
	drain(t, e)
	ok(t, e.ForgetImport(ctx, ana, r.ID))
	if n := e.countOf(t, `SELECT count(*) FROM job WHERE kind = 'import_pull'`); n != 0 {
		t.Errorf("%d pulls still run after their import was forgotten", n)
	}
	calls := len(f.seen)
	*now = now.Add(time.Hour)
	drain(t, e)
	if len(f.seen) != calls {
		t.Error("a forgotten pull went on calling Zendesk")
	}
	noKeyLeft(t, e, "zd-secret", "zd-access-")

	// Nobody but an Admin starts one, and no answer gives the key back.
	_, err = e.StartPull(ctx, ben, "zendesk", base.Credentials{Address: f.URL, ClientID: "crm", Secret: "zd-secret"})
	refused(t, err, 403, "Only an Admin")
	r = must(e.StartPull(ctx, ana, "zendesk", base.Credentials{Address: f.URL, ClientID: "crm", Secret: "zd-secret"}))(t)
	r = pullAll(t, e, now, r.ID)
	for _, answer := range []any{r, must(e.Imports(ctx, ana))(t), must(e.ImportMapping(ctx, ana, r.ID))(t)} {
		raw, _ := json.Marshal(answer)
		if strings.Contains(string(raw), "zd-secret") || strings.Contains(string(raw), "zd-access") {
			t.Errorf("an answer gives the key back: %.200s", raw)
		}
	}
}

// A change of more results than a search reaches is split by date: every record that changed
// comes, and no search asks past it.
func TestALargeHubSpotChangeIsSplitByDate(t *testing.T) {
	most, changed := hsSearchMost, 350
	hsSearchMost = 300
	t.Cleanup(func() { hsSearchMost = most })
	e, now := pulling(t)
	acct := &hsAccount{wide: true, records: map[string][]map[string]any{}}
	began := now.Add(-48 * time.Hour)
	for i := range changed {
		at := began.Add(time.Duration(i) * time.Second).Format(time.RFC3339)
		acct.records["companies"] = append(acct.records["companies"], map[string]any{"id": strconv.Itoa(100000 + i), "createdAt": at, "updatedAt": at, "links": map[string][]string{},
			"properties": map[string]any{"name": fmt.Sprint("Company ", i), "hs_lastmodifieddate": at, "lastmodifieddate": at}})
	}
	f := newFake(t, e, acct.serve)
	was := hubspotAPI
	hubspotAPI = f.URL
	t.Cleanup(func() { hubspotAPI = was })
	r := pullAll(t, e, now, must(e.StartPull(ctx, ana, "hubspot", base.Credentials{Token: "pat-na1-secret"}))(t).ID)
	if r.State != "mapping" {
		t.Fatalf("the first pull ended %s: %s", r.State, r.Error)
	}
	e.DB().Exec(`UPDATE import_run SET state = 'done', started_at = ? WHERE id = ?`, began.Add(-time.Hour).UTC().Format(base.Stamp), r.ID)
	again := pullAll(t, e, now, must(e.PullAgain(ctx, ana, r.ID))(t).ID)
	if again.State != "mapping" {
		t.Fatalf("the pull of what changed ended %s: %s", again.State, again.Error)
	}
	db := must(e.Staging(again.ID, false))(t)
	defer db.Close()
	var n int
	db.QueryRow(`SELECT count(*) FROM import_row WHERE source_object = 'companies'`).Scan(&n)
	if n != changed {
		t.Errorf("%d of %d changed companies came", n, changed)
	}
}

// "Pull what changed", from each system: a field changed there comes, one changed here stays,
// and one changed on both sides keeps what it has here, the check listing it.
func TestAFieldChangedThereComesAndOneChangedHereStays(t *testing.T) {
	for _, from := range []struct {
		vendor, object, ref string
		change              func(later time.Time) // there: the amount or priority, and the name
		values              map[string]map[string]string
		there, here, both   string // the fields changed there, here and on both sides
		thereWant           any
	}{
		{vendor: "hubspot", object: "opportunity", ref: "hubspot:4242:deals:31", there: "amount", here: "close_date", both: "name", thereWant: int64(1250075)},
		{vendor: "salesforce", object: "opportunity", ref: "salesforce:00Dfake000000001:Opportunity:006000000000001", there: "amount", here: "close_date", both: "name", thereWant: int64(5000000)},
		{vendor: "zendesk", object: "case", ref: "zendesk:127:tickets:501", there: "priority", here: "description", both: "subject", thereWant: "Low",
			values: map[string]map[string]string{"tickets.status": {"hold": "On hold"}}},
	} {
		t.Run(from.vendor, func(t *testing.T) {
			e, now := pulling(t)
			var id int64
			switch from.vendor {
			case "hubspot":
				acct := hsFake()
				f := newFake(t, e, acct.serve)
				acct.cdn = cdn(t, e).URL
				was := hubspotAPI
				hubspotAPI = f.URL
				t.Cleanup(func() { hubspotAPI = was })
				id = must(e.StartPull(ctx, ana, "hubspot", base.Credentials{Token: "pat-na1-secret"}))(t).ID
				from.change = func(later time.Time) {
					p := acct.records["deals"][0]["properties"].(map[string]any)
					p["amount"], p["dealname"], p["hs_lastmodifieddate"] = "12500.75", "Guided hunts II", later.Format(time.RFC3339)
				}
			case "salesforce":
				org := sfFake()
				f := newFake(t, e, org.serve)
				id = must(e.StartPull(ctx, ana, "salesforce", base.Credentials{Address: f.URL, ClientID: "cid", Secret: "csecret"}))(t).ID
				from.change = func(later time.Time) {
					o := org.records["Opportunity"][0]
					o["Amount"], o["Name"], o["SystemModstamp"] = "50000", "Granite crusher II", later.Format("2006-01-02T15:04:05.000Z")
				}
			case "zendesk":
				zd := zdFake()
				zf := newFake(t, e, zd.serve)
				zd.cdn = cdn(t, e).URL
				id = must(e.StartPull(ctx, ana, "zendesk", base.Credentials{Address: zf.URL, ClientID: "crm", Secret: "zd-secret"}))(t).ID
				from.change = func(later time.Time) {
					zd.tickets[0]["priority"], zd.tickets[0]["subject"], zd.tickets[0]["updated_at"] = "low", "Belt slipping again", later.Format(time.RFC3339)
				}
			}
			r := pullAll(t, e, now, id)
			moveAll(t, e, now, r.ID, from.values)
			var record int64
			if err := e.DB().QueryRow(`SELECT record_id FROM external_ref WHERE ref = ?`, from.ref).Scan(&record); err != nil {
				t.Fatal(err)
			}
			mine := map[string]any{from.here: "Changed here", from.both: "Named here"}
			if from.here == "close_date" {
				mine[from.here] = "2027-03-15"
			}
			ok(t, e.Update(ctx, ana, from.object, record, mine, nil))
			from.change(now.Add(time.Hour))
			*now = now.Add(2 * time.Hour)
			again := pullAll(t, e, now, must(e.PullAgain(ctx, ana, r.ID))(t).ID)
			ch := moveAll(t, e, now, again.ID, from.values)
			row := must(e.Get(ctx, ana, from.object, record, nil))(t)
			if fmt.Sprint(row[from.there]) != fmt.Sprint(from.thereWant) || row[from.here] != mine[from.here] || row[from.both] != mine[from.both] {
				t.Errorf("after the pull: %s %v (want %v), %s %v, %s %v", from.there, row[from.there], from.thereWant, from.here, row[from.here], from.both, row[from.both])
			}
			listed := false
			for _, s := range ch.Samples {
				for _, p := range s.Fields {
					listed = listed || s.Record == record && p.Field == from.both && p.Kept && !p.Same
				}
			}
			if !listed {
				t.Errorf("the check doesn't list %s, changed on both sides, as kept here", from.both)
			}
			// Undo puts the field that came back as it was, and what is kept knows it: pulled
			// again, it comes again.
			must(e.UndoImport(ctx, ana, again.ID))(t)
			drain(t, e)
			*now = now.Add(time.Hour)
			third := pullAll(t, e, now, must(e.PullAgain(ctx, ana, r.ID))(t).ID)
			moveAll(t, e, now, third.ID, from.values)
			if row := must(e.Get(ctx, ana, from.object, record, nil))(t); fmt.Sprint(row[from.there]) != fmt.Sprint(from.thereWant) || row[from.here] != mine[from.here] || row[from.both] != mine[from.both] {
				t.Errorf("pulled again after Undo: %s %v, %s %v, %s %v", from.there, row[from.there], from.here, row[from.here], from.both, row[from.both])
			}
		})
	}
}

// A record moved before its loaded values were kept, and changed here, only has what it lacks
// filled by a pull of what changed, as before; a whole pull starts it from what it holds, and
// from then on a change there comes.
func TestARecordMovedBeforeSumsWereKept(t *testing.T) {
	e, now := pulling(t)
	acct := hsFake()
	f := newFake(t, e, acct.serve)
	acct.cdn = cdn(t, e).URL
	was := hubspotAPI
	hubspotAPI = f.URL
	t.Cleanup(func() { hubspotAPI = was })
	r := pullAll(t, e, now, must(e.StartPull(ctx, ana, "hubspot", base.Credentials{Token: "pat-na1-secret"}))(t).ID)
	moveAll(t, e, now, r.ID, nil)
	var deal int64
	if err := e.DB().QueryRow(`SELECT record_id FROM external_ref WHERE ref = 'hubspot:4242:deals:31'`).Scan(&deal); err != nil {
		t.Fatal(err)
	}
	if _, err := e.DB().Exec(`UPDATE external_ref SET loaded = NULL`); err != nil {
		t.Fatal(err)
	}
	ok(t, e.Update(ctx, ana, "opportunity", deal, map[string]any{"description": "Changed here"}, nil))
	deals := acct.records["deals"][0]["properties"].(map[string]any)
	change := func(amount string) {
		deals["amount"], deals["hs_lastmodifieddate"] = amount, now.Add(time.Hour).Format(time.RFC3339)
		*now = now.Add(2 * time.Hour)
	}
	amount := func() any { return must(e.Get(ctx, ana, "opportunity", deal, nil))(t)["amount"] }
	change("12500.75")
	moveAll(t, e, now, pullAll(t, e, now, must(e.PullAgain(ctx, ana, r.ID))(t).ID).ID, nil)
	if a := amount(); a != int64(1200025) {
		t.Errorf("a record moved before sums were kept, changed here, took %v from a pull of what changed", a)
	}
	whole := pullAll(t, e, now, must(e.StartPull(ctx, ana, "hubspot", base.Credentials{Token: "pat-na1-secret"}))(t).ID)
	moveAll(t, e, now, whole.ID, nil)
	change("13000")
	moveAll(t, e, now, pullAll(t, e, now, must(e.PullAgain(ctx, ana, whole.ID))(t).ID).ID, nil)
	if row := must(e.Get(ctx, ana, "opportunity", deal, nil))(t); row["amount"] != int64(1300000) || row["description"] != "Changed here" {
		t.Errorf("after a whole pull, a change there: amount %v, description %v", row["amount"], row["description"])
	}
}

// Undo keeps a deal changed here since; the ticket's thread, which lay on it too, goes with the
// ticket and its mail, leaving no empty thread on the deal.
func TestUndoLeavesNoEmptyThread(t *testing.T) {
	e, now := pulling(t)
	acct := hsFake()
	f := newFake(t, e, acct.serve)
	acct.cdn = cdn(t, e).URL
	was := hubspotAPI
	hubspotAPI = f.URL
	t.Cleanup(func() { hubspotAPI = was })
	r := pullAll(t, e, now, must(e.StartPull(ctx, ana, "hubspot", base.Credentials{Token: "pat-na1-secret"}))(t).ID)
	moveAll(t, e, now, r.ID, nil)
	var deal int64
	if err := e.DB().QueryRow(`SELECT record_id FROM external_ref WHERE ref = 'hubspot:4242:deals:31'`).Scan(&deal); err != nil {
		t.Fatal(err)
	}
	ok(t, e.Update(ctx, ana, "opportunity", deal, map[string]any{"description": "Changed here"}, nil))
	must(e.UndoImport(ctx, ana, r.ID))(t)
	drain(t, e)
	if n := e.countOf(t, `SELECT count(*) FROM opportunity WHERE id = ?`, deal); n != 1 {
		t.Fatal("the deal changed here was taken")
	}
	if n := e.countOf(t, `SELECT count(*) FROM conversation c WHERE NOT EXISTS (SELECT 1 FROM item i WHERE i.conversation_id = c.id)`); n != 0 {
		t.Errorf("%d empty threads were left", n)
	}
}
