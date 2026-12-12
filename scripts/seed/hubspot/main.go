// Command hubspot fills a HubSpot account with Alderwood Kitchen Co.'s history
// (scripts/seed/alderwood) as HubSpot holds it, says what the account holds, and changes one
// deal to prove a pull of what changed. It reads one value from the environment:
//
//	HUBSPOT_TOKEN  a service key (or a legacy private app's token) that may write companies,
//	               contacts, deals, tickets, notes, calls, emails, meetings, tasks and properties,
//	               and read owners
//
// or, with -crm and a CRM's data folder, borrows the key that CRM pulls with (unsealed in
// memory with the CRM_SEAL_KEY it runs with, never shown), which is enough for -look; a key
// that may only read can't seed. HUBSPOT_ADDRESS points it at a stand-in of HubSpot's API
// instead of api.hubapi.com.
//
// It makes two custom company properties (Tier, Kitchen size), then 28 companies (20 of
// Alderwood's customers and prospects and the companies of 8 leads), 68 contacts at their
// lifecycle stages, 35 deals across the default pipeline's stages, 15 tickets, and the notes,
// calls, emails, meetings and open tasks on their timelines, each with its associations and
// the account's first user as its owner, a hundred to a call and within the free account's
// ten-second limit. A run makes only what
// the account lacks, found by domain, mail, deal name or ticket subject, so it can be run
// again, and brings up to date a company a run before example.com left at <company>.example;
// what is on a record's timeline is made with it. -clear archives all of it, a record made twice
// both times, and the properties.
//
//	go run ./scripts/seed/hubspot [-crm folder] [-look | -change | -clear]
package main

import (
	"cmp"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/scripts/seed/alderwood"
)

const v = "/2026-09/"

var hs *alderwood.Client

// owner is the account's user every record the seed makes belongs to, as a meeting must.
var owner string

// earlier is what the first version of this seed made, which -clear takes too: its companies'
// domains and its contacts' mail (one at a domain HubSpot made a company of).
var earlier = struct{ domains, emails []string }{[]string{"bighorn.example.com", "snowyrange.example.com", "example.org"},
	[]string{"gil@bighorn.example.com", "hana@snowyrange.example.com", "ivo@example.org"}}

// The association types HubSpot defines, from each kind of record to another.
var kinds = map[string]map[string]int{
	"contacts": {"companies": 1}, "deals": {"companies": 5, "contacts": 3}, "tickets": {"companies": 26, "contacts": 16},
	"notes": {"contacts": 202, "companies": 190, "deals": 214, "tickets": 228}, "calls": {"contacts": 194, "companies": 182, "deals": 206, "tickets": 220},
	"emails": {"contacts": 198, "companies": 186, "deals": 210, "tickets": 224}, "meetings": {"contacts": 200, "companies": 188, "deals": 212, "tickets": 226},
	"tasks": {"contacts": 204, "companies": 192, "deals": 216, "tickets": 230},
}

var stages = map[int]string{0: "appointmentscheduled", 1: "qualifiedtobuy", 2: "qualifiedtobuy", 3: "presentationscheduled", 4: "presentationscheduled",
	5: "decisionmakerboughtin", 6: "decisionmakerboughtin", 7: "contractsent", alderwood.Won: "closedwon", alderwood.Lost: "closedlost"}

func main() {
	crm := flag.String("crm", "", "a CRM's data folder, whose HubSpot key is borrowed")
	look := flag.Bool("look", false, "say what the account holds: each object's count, the pipeline by stage")
	change := flag.Bool("change", false, "change one deal's amount, to prove a pull of what changed")
	clear := flag.Bool("clear", false, "archive what the seed made, so it can be run again")
	flag.Parse()
	token := os.Getenv("HUBSPOT_TOKEN")
	if *crm != "" {
		token = alderwood.Borrow(*crm, "hubspot").Token
	}
	if token == "" {
		log.Fatal("set HUBSPOT_TOKEN, or name a CRM's data folder with -crm")
	}
	// A hundred calls in ten seconds, and five searches a second, are a free account's most.
	hs = &alderwood.Client{Base: cmp.Or(os.Getenv("HUBSPOT_ADDRESS"), "https://api.hubapi.com"), Token: token, Every: 220 * time.Millisecond}
	w := alderwood.Make(time.Now())
	switch {
	case *look:
		holds()
	case *clear:
		remove(w)
	case *change:
		deal := find("deals", "dealname", []string{"Combi oven and install"})
		if len(deal) == 0 {
			log.Fatal("the seed's deal Combi oven and install isn't there")
		}
		amount := fmt.Sprint(18650 + time.Now().Second()*10)
		for _, id := range slices.Concat(slices.Collect(maps.Values(deal))...) {
			hs.Send("PATCH", "/crm/objects"+v+"deals/"+id, map[string]any{"properties": map[string]string{"amount": amount}})
		}
		fmt.Printf("Combi oven and install's amount is now %s.\n", amount)
	default:
		seed(w)
	}
}

// slice is the part of Alderwood's history HubSpot holds: twenty of its accounts, their
// people, deals and tickets, and eight leads with their companies.
func slice(w *alderwood.World) (accounts []*alderwood.Account, leads []*alderwood.Lead, deals []*alderwood.Deal, tickets []*alderwood.Case) {
	accounts = w.Accounts[:20]
	for _, l := range w.Leads {
		if l.Became == nil && len(leads) < 8 {
			leads = append(leads, l)
		}
	}
	for _, d := range w.Deals {
		if slices.Contains(accounts, d.Account) {
			deals = append(deals, d)
		}
	}
	for _, c := range w.Cases {
		if slices.Contains(accounts, c.Account) && len(tickets) < 15 {
			tickets = append(tickets, c)
		}
	}
	return
}

func seed(w *alderwood.World) {
	var have struct {
		Results []struct {
			Name string `json:"name"`
		} `json:"results"`
	}
	_, raw := hs.Send("GET", "/crm/properties"+v+"companies", nil)
	json.Unmarshal(raw, &have)
	there := map[string]bool{}
	for _, h := range have.Results {
		there[h.Name] = true
	}
	for _, p := range []struct {
		name, label string
		values      []string
	}{{"tier", "Tier", []string{"Gold", "Silver"}}, {"kitchen_size", "Kitchen size", []string{"Small", "Medium", "Large", "Institutional"}}} {
		if there[p.name] {
			continue
		}
		var options []map[string]any
		for i, o := range p.values {
			options = append(options, map[string]any{"label": o, "value": strings.ToLower(o), "displayOrder": i + 1})
		}
		hs.Send("POST", "/crm/properties"+v+"companies", map[string]any{"name": p.name, "label": p.label, "type": "enumeration", "fieldType": "select",
			"groupName": "companyinformation", "options": options})
	}
	var owners struct {
		Results []struct {
			ID string `json:"id"`
		} `json:"results"`
	}
	_, raw = hs.Send("GET", "/crm/owners/2026-09?limit=100", nil)
	if json.Unmarshal(raw, &owners); len(owners.Results) == 0 {
		log.Fatal("the account has no owner to give its records, and HubSpot asks one of every meeting")
	}
	owner = owners.Results[0].ID
	industries, categories := offered("companies", "industry"), offered("tickets", "hs_ticket_category")
	accounts, leads, deals, tickets := slice(w)
	open := map[*alderwood.Account]bool{}
	for _, d := range deals {
		open[d.Account] = open[d.Account] || d.Open()
	}

	var rows []record
	for _, a := range accounts {
		stage := map[bool]string{true: "opportunity", false: "salesqualifiedlead"}[open[a]]
		if a.Customer {
			stage = "customer"
		}
		rows = append(rows, record{key: a.Domain, props: map[string]any{"name": a.Name, "domain": a.Domain, "phone": a.Phone, "city": a.City, "state": a.State,
			"industry": industries[a.HubSpotIndustry()], "lifecyclestage": stage, "tier": strings.ToLower(a.Tier), "kitchen_size": strings.ToLower(a.Kitchen)}})
	}
	for _, l := range leads {
		rows = append(rows, record{key: domain(l.Email), props: map[string]any{"name": l.Company, "domain": domain(l.Email), "city": l.City, "state": l.State, "lifecyclestage": "lead"}})
	}
	adopted := adopt(rows)
	companies := ensure("companies", "domain", rows, adopted)
	company := map[string]made{}
	for i, r := range rows {
		company[r.key] = made{companies[i].id, companies[i].new || adopted[r.key] != ""}
	}

	rows = nil
	for _, a := range accounts {
		for _, p := range a.People {
			stage := map[bool]string{true: "opportunity", false: "salesqualifiedlead"}[open[a]]
			if a.Customer {
				stage = "customer"
			}
			rows = append(rows, record{key: p.Email, props: map[string]any{"firstname": p.First, "lastname": p.Last, "email": p.Email, "jobtitle": p.Title, "phone": p.Phone,
				"company": a.Name, "lifecyclestage": stage}, links: links("contacts", "companies", company[a.Domain].id)})
		}
	}
	for _, l := range leads {
		stage := "lead"
		switch {
		case l.Working && l.Rating == "Hot":
			stage = "marketingqualifiedlead"
		case !l.Working && l.Rating == "Cold":
			stage = "subscriber"
		}
		rows = append(rows, record{key: l.Email, props: map[string]any{"firstname": l.First, "lastname": l.Last, "email": l.Email, "jobtitle": l.Title, "phone": l.Phone,
			"company": l.Company, "lifecyclestage": stage, "hs_lead_status": map[bool]string{true: "CONNECTED", false: "NEW"}[l.Working]},
			links: links("contacts", "companies", company[domain(l.Email)].id)})
	}
	contacts := ensure("contacts", "email", rows, nil)
	contact := map[string]made{}
	for i, r := range rows {
		contact[r.key] = made{contacts[i].id, contacts[i].new}
	}

	rows = nil
	for _, d := range deals {
		props := map[string]any{"dealname": d.Name, "amount": d.Amount, "dealstage": stages[d.Stage], "pipeline": "default", "closedate": w.Day(d.Close),
			"dealtype": map[bool]string{true: "existingbusiness", false: "newbusiness"}[d.Account.Customer], "hs_next_step": d.Next,
			"createdate": stamp(w.At(min(d.Close, 0)-50, 9, 0))}
		switch d.Stage {
		case alderwood.Won:
			props["closed_won_reason"] = d.Why
		case alderwood.Lost:
			props["closed_lost_reason"] = d.Why
		default:
			props["createdate"] = stamp(w.At(-(14 + 10*d.Stage), 9, 0))
		}
		var with []map[string]any
		for _, p := range d.People() {
			with = append(with, links("deals", "contacts", contact[p.Email].id)...)
		}
		rows = append(rows, record{key: d.Name, props: props, links: append(links("deals", "companies", company[d.Account.Domain].id), with...)})
	}
	dealIDs := ensure("deals", "dealname", rows, nil)
	deal := map[*alderwood.Deal]made{}
	for i, d := range deals {
		deal[d] = made{dealIDs[i].id, dealIDs[i].new}
	}

	rows = nil
	for _, c := range tickets {
		category := "PRODUCT_ISSUE"
		switch {
		case c.Equipment == "billing":
			category = "BILLING_ISSUE"
		case c.Kind == "question" || c.Kind == "task":
			category = "GENERAL_INQUIRY"
		}
		rows = append(rows, record{key: c.Subject, props: map[string]any{"subject": c.Subject, "content": c.Said, "hs_pipeline": "0", "createdate": stamp(c.Opened),
			"hs_pipeline_stage":  map[string]string{"new": "1", "pending": "2", "hold": "2", "open": "3", "solved": "4", "closed": "4"}[c.Status],
			"hs_ticket_priority": map[string]string{"low": "LOW", "normal": "MEDIUM", "high": "HIGH", "urgent": "HIGH"}[c.Priority], "hs_ticket_category": categories[category]},
			links: append(links("tickets", "companies", company[c.Account.Domain].id), links("tickets", "contacts", contact[c.Person.Email].id)...)})
	}
	ticketIDs := ensure("tickets", "subject", rows, nil)

	// The timelines: what was said on each deal, ticket, company and lead made now.
	timeline := map[string][]record{}
	on := func(kind string, props map[string]any, to map[string]string) {
		var with []map[string]any
		for object, id := range to {
			with = append(with, links(kind, object, id)...)
		}
		timeline[kind] = append(timeline[kind], record{props: props, links: with})
	}
	for _, a := range w.Activities {
		to := map[string]string{}
		switch {
		case a.Deal != nil && deal[a.Deal].new:
			to = map[string]string{"deals": deal[a.Deal].id, "companies": company[a.Account.Domain].id, "contacts": contact[a.Person.Email].id}
		case a.Lead != nil && contact[a.Lead.Email].new:
			to = map[string]string{"contacts": contact[a.Lead.Email].id, "companies": company[domain(a.Lead.Email)].id}
		case a.Deal == nil && a.Account != nil && company[a.Account.Domain].new:
			to = map[string]string{"companies": company[a.Account.Domain].id, "contacts": contact[a.Person.Email].id}
		default:
			continue
		}
		at := stamp(a.At)
		switch a.Kind {
		case "call":
			on("calls", map[string]any{"hs_call_title": a.Subject, "hs_call_body": a.Body, "hs_call_direction": map[bool]string{true: "INBOUND", false: "OUTBOUND"}[a.In],
				"hs_call_duration": a.Minutes * 60000, "hs_call_status": "COMPLETED", "hs_timestamp": at}, to)
		case "email":
			on("emails", map[string]any{"hs_email_subject": a.Subject, "hs_email_text": a.Body, "hs_email_direction": map[bool]string{true: "INCOMING_EMAIL", false: "EMAIL"}[a.In],
				"hs_email_status": "SENT", "hs_timestamp": at}, to)
		case "meeting":
			on("meetings", map[string]any{"hs_meeting_title": a.Subject, "hs_meeting_body": a.Body, "hs_meeting_start_time": at, "hs_timestamp": at,
				"hs_meeting_end_time": stamp(a.At.Add(time.Duration(a.Minutes) * time.Minute)), "hs_meeting_outcome": map[bool]string{true: "COMPLETED", false: "SCHEDULED"}[a.Done]}, to)
		case "note":
			on("notes", map[string]any{"hs_note_body": a.Subject + ". " + a.Body, "hs_timestamp": at}, to)
		case "task":
			on("tasks", map[string]any{"hs_task_subject": a.Subject, "hs_task_status": "NOT_STARTED", "hs_task_priority": map[bool]string{true: "HIGH", false: "MEDIUM"}[a.At.Before(w.Now)],
				"hs_task_type": "TODO", "hs_timestamp": at}, to)
		}
	}
	for i, c := range tickets {
		if !ticketIDs[i].new {
			continue
		}
		to := map[string]string{"tickets": ticketIDs[i].id, "contacts": contact[c.Person.Email].id}
		_, answer, closing := c.Times(w.Now)
		on("emails", map[string]any{"hs_email_subject": c.Subject, "hs_email_text": c.Said, "hs_email_direction": "INCOMING_EMAIL", "hs_email_status": "SENT", "hs_timestamp": stamp(c.Opened)}, to)
		if c.Status == "new" {
			continue
		}
		on("notes", map[string]any{"hs_note_body": c.Note, "hs_timestamp": stamp(c.Opened.Add(35 * time.Minute))}, to)
		on("emails", map[string]any{"hs_email_subject": "Re: " + c.Subject, "hs_email_text": c.Answer, "hs_email_direction": "EMAIL", "hs_email_status": "SENT", "hs_timestamp": stamp(answer)}, to)
		if c.Closed() {
			on("emails", map[string]any{"hs_email_subject": "Re: " + c.Subject, "hs_email_text": c.Closing, "hs_email_direction": "EMAIL", "hs_email_status": "SENT", "hs_timestamp": stamp(closing)}, to)
		}
	}
	for _, kind := range []string{"notes", "calls", "emails", "meetings", "tasks"} {
		create(kind, timeline[kind])
	}
	fmt.Println("Seeded.")
}

type record struct {
	key   string
	props map[string]any
	links []map[string]any
}

type made struct {
	id  string
	new bool
}

// ensure makes those of an object's records the account lacks, found by the property each
// is known by or among those known already, and answers each one's id and whether it was made
// now. Search sees a change seconds after it is made, so what a run itself changed is known,
// never searched for.
func ensure(object, by string, rows []record, known map[string]string) []made {
	var keys []string
	for _, r := range rows {
		keys = append(keys, r.key)
	}
	there := find(object, by, keys)
	out := make([]made, len(rows))
	var missing []record
	var at []int
	for i, r := range rows {
		if out[i].id = cmp.Or(known[r.key], first(there[r.key])); out[i].id == "" {
			missing, at = append(missing, r), append(at, i)
		}
	}
	for j, id := range create(object, missing) {
		out[at[j]] = made{id, id != ""}
	}
	if n := len(rows) - len(missing); n > 0 {
		fmt.Printf("%-10s %d already there\n", object, n)
	}
	return out
}

// adopt brings up to date the companies a run made before addresses moved to example.com,
// each at <company>.example, and answers their ids by their domains now: their timelines were
// never made.
func adopt(rows []record) map[string]string {
	var old []string
	for _, r := range rows {
		old = append(old, strings.TrimSuffix(r.key, ".com"))
	}
	there := find("companies", "domain", old)
	var inputs []map[string]any
	out := map[string]string{}
	for _, r := range rows {
		if id := first(there[strings.TrimSuffix(r.key, ".com")]); id != "" {
			r.props["hubspot_owner_id"] = owner
			inputs, out[r.key] = append(inputs, map[string]any{"id": id, "properties": r.props}), id
		}
	}
	for done := 0; done < len(inputs); done += 100 {
		hs.Send("POST", "/crm/objects"+v+"companies/batch/update", map[string]any{"inputs": inputs[done:min(done+100, len(inputs))]})
	}
	if len(inputs) > 0 {
		fmt.Printf("companies  %d brought up to example.com\n", len(inputs))
	}
	return out
}

// create makes records a hundred to a call, with their associations, and answers their ids
// in order: "" for one refused. HubSpot answers a batch in an order of its own, so each comes
// back to its row by the property its key is.
func create(object string, rows []record) []string {
	by := map[string]string{"companies": "domain", "contacts": "email", "deals": "dealname", "tickets": "subject"}[object]
	ids := make([]string, len(rows))
	for done := 0; done < len(rows); done += 100 {
		batch := rows[done:min(done+100, len(rows))]
		var inputs []map[string]any
		for _, r := range batch {
			r.props["hubspot_owner_id"] = owner
			for k, val := range r.props {
				if val == "" || val == nil {
					delete(r.props, k)
				}
			}
			inputs = append(inputs, map[string]any{"properties": r.props, "associations": append([]map[string]any{}, r.links...)})
		}
		status, raw := hs.Send("POST", "/crm/objects"+v+object+"/batch/create", map[string]any{"inputs": inputs})
		var out struct {
			Results []struct {
				ID         string            `json:"id"`
				Properties map[string]string `json:"properties"`
			} `json:"results"`
		}
		if json.Unmarshal(raw, &out); status >= 300 && len(out.Results) == 0 {
			log.Fatalf("HubSpot made none of these %s", object)
		}
		for i, res := range out.Results {
			if by == "" {
				ids[done+i] = res.ID
				continue
			}
			for j, r := range batch {
				if fmt.Sprint(r.props[by]) == res.Properties[by] && ids[done+j] == "" {
					ids[done+j] = res.ID
					break
				}
			}
		}
	}
	if len(rows) > 0 {
		fmt.Printf("%-10s %d made\n", object, len(slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return id == "" })))
	}
	return ids
}

// find answers the ids of an object's records whose property is one of values, by value:
// more than one where a run made a record twice.
func find(object, property string, values []string) map[string][]string {
	out := map[string][]string{}
	for done := 0; done < len(values); done += 100 {
		for after := ""; ; {
			q := map[string]any{"limit": 100, "properties": []string{property},
				"filterGroups": []any{map[string]any{"filters": []any{map[string]any{"propertyName": property, "operator": "IN", "values": values[done:min(done+100, len(values))]}}}}}
			if after != "" {
				q["after"] = after
			}
			var page struct {
				Results []struct {
					ID         string            `json:"id"`
					Properties map[string]string `json:"properties"`
				} `json:"results"`
				Paging struct {
					Next struct {
						After string `json:"after"`
					} `json:"next"`
				} `json:"paging"`
			}
			_, raw := hs.Send("POST", "/crm/objects"+v+object+"/search", q)
			json.Unmarshal(raw, &page)
			for _, r := range page.Results {
				out[r.Properties[property]] = append(out[r.Properties[property]], r.ID)
			}
			if after = page.Paging.Next.After; after == "" {
				break
			}
		}
	}
	return out
}

// linked are the ids of what records of one kind are associated with, of another kind.
func linked(from string, ids []string, to string) []string {
	var out []string
	for done := 0; done < len(ids); done += 1000 {
		var inputs []map[string]string
		for _, id := range ids[done:min(done+1000, len(ids))] {
			inputs = append(inputs, map[string]string{"id": id})
		}
		var a struct {
			Results []struct {
				To []struct {
					ID json.Number `json:"toObjectId"`
				} `json:"to"`
			} `json:"results"`
		}
		_, raw := hs.Send("POST", "/crm/associations"+v+from+"/"+to+"/batch/read", map[string]any{"inputs": inputs})
		json.Unmarshal(raw, &a)
		for _, r := range a.Results {
			for _, t := range r.To {
				if !slices.Contains(out, t.ID.String()) {
					out = append(out, t.ID.String())
				}
			}
		}
	}
	return out
}

// remove archives what the seed made: its companies and contacts, found by domain and mail,
// and the deals, tickets and timeline associated with them; then its properties.
func remove(w *alderwood.World) {
	accounts, leads, _, _ := slice(w)
	domains, emails := slices.Clone(earlier.domains), slices.Clone(earlier.emails)
	// Each company at its domain, or at <company>.example where a run before example.com left it.
	for _, a := range accounts {
		domains = append(domains, a.Domain, strings.TrimSuffix(a.Domain, ".com"))
		for _, p := range a.People {
			emails = append(emails, p.Email)
		}
	}
	for _, l := range leads {
		domains, emails = append(domains, domain(l.Email), strings.TrimSuffix(domain(l.Email), ".com")), append(emails, l.Email)
	}
	gone := map[string][]string{"companies": values(find("companies", "domain", domains)), "contacts": values(find("contacts", "email", emails))}
	for _, to := range []string{"deals", "tickets"} {
		gone[to] = append(linked("companies", gone["companies"], to), linked("contacts", gone["contacts"], to)...)
	}
	for _, kind := range []string{"notes", "calls", "emails", "meetings", "tasks"} {
		for _, from := range []string{"companies", "contacts", "deals", "tickets"} {
			gone[kind] = append(gone[kind], linked(from, gone[from], kind)...)
		}
	}
	for _, object := range []string{"notes", "calls", "emails", "meetings", "tasks", "tickets", "deals", "contacts", "companies"} {
		ids := slices.Compact(slices.Sorted(slices.Values(gone[object])))
		for done := 0; done < len(ids); done += 100 {
			var inputs []map[string]string
			for _, id := range ids[done:min(done+100, len(ids))] {
				inputs = append(inputs, map[string]string{"id": id})
			}
			hs.Send("POST", "/crm/objects"+v+object+"/batch/archive", map[string]any{"inputs": inputs})
		}
		fmt.Printf("%-10s %d archived\n", object, len(ids))
	}
	for _, p := range []string{"tier", "kitchen_size"} {
		hs.Send("DELETE", "/crm/properties"+v+"companies/"+p, nil)
	}
	fmt.Println("Archived the properties.")
}

// holds says what the account holds: the yardstick a move is checked against.
func holds() {
	for _, object := range []string{"companies", "contacts", "deals", "tickets", "notes", "calls", "emails", "meetings", "tasks"} {
		var r struct {
			Total int `json:"total"`
		}
		_, raw := hs.Send("POST", "/crm/objects"+v+object+"/search", map[string]any{"limit": 1})
		json.Unmarshal(raw, &r)
		fmt.Printf("%-10s %d\n", object, r.Total)
	}
	var pipes struct {
		Results []struct {
			Stages []struct {
				ID       string            `json:"id"`
				Label    string            `json:"label"`
				Metadata map[string]string `json:"metadata"`
			} `json:"stages"`
		} `json:"results"`
	}
	_, raw := hs.Send("GET", "/crm/pipelines"+v+"deals", nil)
	json.Unmarshal(raw, &pipes)
	type sum struct {
		n      int
		amount float64
	}
	by := map[string]*sum{}
	for after := ""; ; {
		path := "/crm/objects" + v + "deals?limit=100&properties=amount,dealstage"
		if after != "" {
			path += "&after=" + after
		}
		var page struct {
			Results []struct {
				Properties map[string]string `json:"properties"`
			} `json:"results"`
			Paging struct {
				Next struct {
					After string `json:"after"`
				} `json:"next"`
			} `json:"paging"`
		}
		_, raw := hs.Send("GET", path, nil)
		json.Unmarshal(raw, &page)
		for _, d := range page.Results {
			s := by[d.Properties["dealstage"]]
			if s == nil {
				s = &sum{}
				by[d.Properties["dealstage"]] = s
			}
			var amount float64
			fmt.Sscan(d.Properties["amount"], &amount)
			s.n, s.amount = s.n+1, s.amount+amount
		}
		if after = page.Paging.Next.After; after == "" {
			break
		}
	}
	var open sum
	fmt.Println()
	for _, p := range pipes.Results {
		for _, st := range p.Stages {
			if s := by[st.ID]; s != nil {
				fmt.Printf("%-24s %3d  %12.2f\n", st.Label, s.n, s.amount)
				if st.Metadata["isClosed"] != "true" {
					open.n, open.amount = open.n+s.n, open.amount+s.amount
				}
			}
		}
	}
	fmt.Printf("\nOpen pipeline %.2f in %d\n", open.amount, open.n)
}

// offered are the values a choice property offers, each by itself: a value it doesn't offer
// is left out rather than refused.
func offered(object, property string) map[string]string {
	var p struct {
		Options []struct {
			Value string `json:"value"`
		} `json:"options"`
	}
	_, raw := hs.Send("GET", "/crm/properties"+v+object+"/"+property, nil)
	json.Unmarshal(raw, &p)
	out := map[string]string{}
	for _, o := range p.Options {
		out[o.Value] = o.Value
	}
	return out
}

func links(from, to, id string) []map[string]any {
	if id == "" {
		return nil
	}
	return []map[string]any{{"to": map[string]string{"id": id}, "types": []map[string]any{{"associationCategory": "HUBSPOT_DEFINED", "associationTypeId": kinds[from][to]}}}}
}

func values(m map[string][]string) []string { return slices.Concat(slices.Collect(maps.Values(m))...) }

func first(ids []string) string {
	if len(ids) == 0 {
		return ""
	}
	return ids[0]
}

func domain(email string) string { _, d, _ := strings.Cut(email, "@"); return d }

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }
