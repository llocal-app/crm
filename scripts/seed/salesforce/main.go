// Command salesforce fills a Salesforce Developer Edition with Alderwood Kitchen Co.'s history
// (scripts/seed/alderwood), says what the org holds, and changes one deal to prove a pull of
// what changed. It calls the org as an External Client App with the client credentials flow
// on, whose key it takes from the environment:
//
//	SF_ADDRESS    the org's My Domain address, https://name-dev-ed.develop.my.salesforce.com
//	SF_CLIENT_ID  the app's consumer key
//	SF_SECRET     the app's consumer secret
//
// or, with -crm and a CRM's data folder, borrows the connection that CRM pulls with: unsealed
// in memory with the CRM_SEAL_KEY the CRM runs with, never printed, logged or written.
//
// It makes custom fields (an account's Tier, Kitchen size and Service plan, a deal's Closed
// Reason) and a validation rule through the Tooling API, then 40 accounts, 120 contacts, 18 leads (three converted into
// their contacts), a price book of 12 products, 60 opportunities in every stage of the default
// sales process with contact roles and line items, 30 cases with their comments and mail, and
// six months of calls, mail, meetings, open tasks and notes. The accounts in Wyoming, and all
// on them, belong to the org's other user (OrgFarm EPIC) where there is one. Dates are
// around the day it runs. A run makes only what the org lacks, each record found by its name,
// mail or subject, so it can be run again; what hangs on a record (its line items, roles,
// comments, mail and activity) is made with it. -clear removes all of it, fields and rule too.
//
//	go run ./scripts/seed/salesforce [-crm folder] [-look | -change | -clear]
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/scripts/seed/alderwood"
)

const api = "/services/data/v66.0"

var sf *alderwood.Client

// fields are the custom fields the seed makes, with their values.
var fields = []struct {
	object, name, label string
	values              []string
}{{"Account", "Tier", "Tier", []string{"Gold", "Silver"}}, {"Account", "Kitchen_Size", "Kitchen size", []string{"Small", "Medium", "Large", "Institutional"}},
	{"Account", "Service_Plan", "Service plan", []string{"Basic", "Priority"}},
	{"Opportunity", "Closed_Reason", "Closed Reason", []string{"Price", "Product Fit", "Timing", "Competitor", "No Decision", "Other"}}}

// earlier is what the first version of this seed made, which -clear takes too.
var earlier = struct {
	accounts, leads, fields []string
	file                    string
}{[]string{"Granite Works Inc", "Prairie Seed Co", "Laramie Plains Ltd"}, []string{"fay@northranch.example", "dana@granite.example"}, []string{"Zendesk_Id"}, "survey.txt"}

const book = "Alderwood list prices"

// A state is named in full, with its country, as an org with state and country picklists
// takes it, and one without keeps it.
var states = map[string]string{"CO": "Colorado", "WY": "Wyoming"}

const usa = "United States"

func main() {
	crm := flag.String("crm", "", "a CRM's data folder, whose Salesforce connection is borrowed")
	look := flag.Bool("look", false, "say what the org holds: each object's count, the pipeline by stage, the users")
	change := flag.Bool("change", false, "change one deal's next step, to prove a pull of what changed")
	clear := flag.Bool("clear", false, "remove what the seed made, so it can be run again")
	flag.Parse()
	c := alderwood.Credentials{Address: os.Getenv("SF_ADDRESS"), ClientID: os.Getenv("SF_CLIENT_ID"), Secret: os.Getenv("SF_SECRET")}
	if *crm != "" {
		c = alderwood.Borrow(*crm, "salesforce")
	}
	if c.Address == "" || c.ClientID == "" || c.Secret == "" {
		log.Fatal("set SF_ADDRESS, SF_CLIENT_ID and SF_SECRET, or name a CRM's data folder with -crm")
	}
	base := alderwood.Base(c.Address, "")
	sf = &alderwood.Client{Base: base, Header: map[string]string{"Sforce-Duplicate-Rule-Header": "allowSave=true"},
		Token: alderwood.Grant(base+"/services/oauth2/token", url.Values{"grant_type": {"client_credentials"}, "client_id": {c.ClientID}, "client_secret": {c.Secret}})}
	w := alderwood.Make(time.Now())
	switch {
	case *look:
		holds()
	case *clear:
		remove(w)
	case *change:
		deal := query("SELECT Id FROM Opportunity WHERE Name = 'Combi oven and install'")
		if len(deal) == 0 {
			log.Fatal("the seed's deal Combi oven and install isn't there")
		}
		next := "Send the revised quote by " + time.Now().Format("15:04:05")
		sf.Send("PATCH", api+"/sobjects/Opportunity/"+deal[0]["Id"].(string), map[string]any{"NextStep": next})
		fmt.Printf("Combi oven and install's next step is now “%s”.\n", next)
	default:
		seed(w)
	}
}

func seed(w *alderwood.World) {
	// What the records stand on, found before anything is made.
	admins := query("SELECT Id FROM PermissionSet WHERE IsOwnedByProfile = true AND Profile.Name = 'System Administrator'")
	standard := query("SELECT Id FROM Pricebook2 WHERE IsStandard = true")
	if len(admins) != 1 || len(standard) != 1 {
		log.Fatal("this org's System Administrator or its standard price book isn't there")
	}
	var other string
	if u := query("SELECT Id FROM User WHERE IsActive = true AND UserType = 'Standard' AND Name = 'OrgFarm EPIC'"); len(u) == 1 {
		other = u[0]["Id"].(string)
	}

	made := map[string]bool{}
	for _, r := range tooling("SELECT TableEnumOrId, DeveloperName FROM CustomField WHERE TableEnumOrId IN ('Account', 'Opportunity')") {
		made[r["TableEnumOrId"].(string)+"."+r["DeveloperName"].(string)] = true
	}
	var seen []map[string]any
	for _, f := range fields {
		field := f.object + "." + f.name + "__c"
		if made[f.object+"."+f.name] {
			continue
		}
		var values []map[string]any
		for _, v := range f.values {
			values = append(values, map[string]any{"fullName": v, "label": v})
		}
		sf.Send("POST", api+"/tooling/sobjects/CustomField", map[string]any{"FullName": field, "Metadata": map[string]any{"label": f.label, "type": "Picklist",
			"valueSet": map[string]any{"valueSetDefinition": map[string]any{"value": values}}}})
		seen = append(seen, map[string]any{"ParentId": admins[0]["Id"], "SobjectType": f.object, "Field": field, "PermissionsRead": true, "PermissionsEdit": true})
	}
	// A field made by metadata is seen by no profile until it is given: System Administrators see and edit them.
	create("FieldPermissions", seen)
	if len(tooling("SELECT Id FROM ValidationRule WHERE ValidationName = 'Amount_required'")) == 0 {
		sf.Send("POST", api+"/tooling/sobjects/ValidationRule", map[string]any{"FullName": "Opportunity.Amount_required", "Metadata": map[string]any{"active": true,
			"errorConditionFormula": "ISBLANK(Amount)", "errorMessage": "An opportunity needs an amount."}})
	}

	owner := func(a *alderwood.Account, r map[string]any) map[string]any {
		if a.State == "WY" && other != "" {
			r["OwnerId"] = other
		}
		return r
	}
	var rows []map[string]any
	for _, a := range w.Accounts {
		rows = append(rows, owner(a, map[string]any{"Name": a.Name, "Type": map[bool]string{true: "Customer - Direct", false: "Prospect"}[a.Customer], "Industry": a.Industry(),
			"Phone": a.Phone, "Website": a.Website(), "BillingCity": a.City, "BillingState": states[a.State], "BillingCountry": usa, "Tier__c": orNil(a.Tier), "Kitchen_Size__c": orNil(a.Kitchen),
			"Service_Plan__c": orNil(a.Plan)}))
	}
	accountIDs, newAccount := ensure("Account", "Name", rows)
	account := map[*alderwood.Account]string{}
	for i, a := range w.Accounts {
		account[a] = accountIDs[i]
	}

	rows = nil
	for _, p := range w.People {
		rows = append(rows, owner(p.Account, map[string]any{"FirstName": p.First, "LastName": p.Last, "Title": p.Title, "Email": p.Email, "Phone": orNil(p.Phone),
			"AccountId": account[p.Account], "MailingCity": p.Account.City, "MailingState": states[p.Account.State], "MailingCountry": usa}))
	}
	contactIDs, _ := ensure("Contact", "Email", rows)
	contact := map[*alderwood.Person]string{}
	for i, p := range w.People {
		contact[p] = contactIDs[i]
	}

	rows = nil
	for _, l := range w.Leads {
		rows = append(rows, map[string]any{"FirstName": l.First, "LastName": l.Last, "Title": l.Title, "Company": l.Company, "City": l.City, "State": states[l.State], "Country": usa, "Email": l.Email,
			"Phone": l.Phone, "LeadSource": l.Source, "Rating": l.Rating, "Description": l.Note,
			"Status": map[bool]string{true: "Working - Contacted", false: "Open - Not Contacted"}[l.Working]})
	}
	leadIDs, newLead := ensure("Lead", "Email", rows)
	lead := map[*alderwood.Lead]string{}
	var convert strings.Builder
	for i, l := range w.Leads {
		lead[l] = leadIDs[i]
		if l.Became != nil && newLead[i] {
			fmt.Fprintf(&convert, "c = new Database.LeadConvert(); c.setLeadId('%s'); c.setContactId('%s'); c.setAccountId('%s'); c.setDoNotCreateOpportunity(true); c.setConvertedStatus(s); all.add(c);\n",
				leadIDs[i], contact[l.Became], account[l.Became.Account])
		}
	}
	if convert.Len() > 0 {
		apex("String s = [SELECT MasterLabel FROM LeadStatus WHERE IsConverted = true LIMIT 1].MasterLabel; List<Database.LeadConvert> all = new List<Database.LeadConvert>(); Database.LeadConvert c;\n" +
			convert.String() + "for (Database.LeadConvertResult r : Database.convertLead(all)) System.assert(r.isSuccess());")
	}

	// The price book: each product's standard price first, as Salesforce asks, then Alderwood's own.
	rows = nil
	for _, p := range w.Products {
		rows = append(rows, map[string]any{"Name": p.Name, "ProductCode": p.Code, "IsActive": true})
	}
	productIDs, _ := ensure("Product2", "ProductCode", rows)
	books, _ := ensure("Pricebook2", "Name", []map[string]any{{"Name": book, "IsActive": true, "Description": "What Alderwood quotes from."}})
	entry := map[*alderwood.Product]string{}
	for _, b := range []string{standard[0]["Id"].(string), books[0]} {
		rows = nil
		for i, p := range w.Products {
			rows = append(rows, map[string]any{"Pricebook2Id": b, "Product2Id": productIDs[i], "UnitPrice": p.Price, "IsActive": true})
		}
		ids, _ := ensure("PricebookEntry", "Product2Id", rows, "Pricebook2Id")
		for i, p := range w.Products {
			entry[p] = ids[i]
		}
	}

	rows = nil
	for _, d := range w.Deals {
		r := owner(d.Account, map[string]any{"Name": d.Name, "AccountId": account[d.Account], "StageName": alderwood.Stages[d.Stage], "CloseDate": w.Day(d.Close),
			"Amount": d.Amount, "Type": map[bool]string{true: "Existing Business", false: "New Business"}[d.Account.Customer], "LeadSource": orNil(d.Source),
			"NextStep": orNil(d.Next), "Description": orNil(d.Why), "Closed_Reason__c": orNil(d.Reason)})
		if len(d.Lines) > 0 {
			r["Pricebook2Id"] = books[0]
		}
		rows = append(rows, r)
	}
	dealIDs, newDeal := ensure("Opportunity", "AccountId", rows, "Name")
	deal := map[*alderwood.Deal]string{}
	var lines, roles []map[string]any
	for i, d := range w.Deals {
		deal[d] = dealIDs[i]
		if !newDeal[i] {
			continue
		}
		for _, l := range d.Lines {
			lines = append(lines, map[string]any{"OpportunityId": dealIDs[i], "PricebookEntryId": entry[l.Product], "Quantity": l.Quantity, "UnitPrice": l.Product.Price})
		}
		for j, p := range d.People() {
			roles = append(roles, map[string]any{"OpportunityId": dealIDs[i], "ContactId": contact[p], "Role": []string{"Decision Maker", "Influencer"}[j], "IsPrimary": j == 0})
		}
	}
	create("OpportunityLineItem", lines)
	create("OpportunityContactRole", roles)

	rows = nil
	for _, c := range w.Cases {
		rows = append(rows, owner(c.Account, map[string]any{"Subject": c.Subject, "Description": c.Said, "AccountId": account[c.Account], "ContactId": contact[c.Person],
			"Status":   map[string]string{"new": "New", "open": "Working", "pending": "Working", "hold": "Escalated", "solved": "Closed", "closed": "Closed"}[c.Status],
			"Priority": map[string]string{"low": "Low", "normal": "Medium", "high": "High", "urgent": "High"}[c.Priority], "Origin": c.Origin, "Type": c.Type, "Reason": c.Reason}))
	}
	caseIDs, newCase := ensure("Case", "AccountId", rows, "Subject")
	var comments, mail []map[string]any
	const desk = "service@alderwoodkitchen.example.com"
	message := func(id string, c *alderwood.Case, subject, body string, in bool, at time.Time) {
		from, to := c.Person.Email, desk
		if !in {
			from, to = desk, c.Person.Email
		}
		mail = append(mail, map[string]any{"ParentId": id, "Subject": subject, "TextBody": body, "Incoming": in, "Status": map[bool]string{true: "1", false: "3"}[in],
			"FromAddress": from, "ToAddress": to, "MessageDate": stamp(at)})
	}
	for i, c := range w.Cases {
		if !newCase[i] {
			continue
		}
		_, answer, closing := c.Times(w.Now)
		if c.Origin != "Phone" {
			message(caseIDs[i], c, c.Subject, c.Said, true, c.Opened)
		}
		if c.Status == "new" {
			continue
		}
		comments = append(comments, map[string]any{"ParentId": caseIDs[i], "CommentBody": c.Note, "IsPublished": false})
		message(caseIDs[i], c, "Re: "+c.Subject, c.Answer, false, answer)
		if c.Closed() {
			message(caseIDs[i], c, "Re: "+c.Subject, c.Closing, false, closing)
		}
	}
	create("CaseComment", comments)
	create("EmailMessage", mail)

	var tasks, events, notes []map[string]any
	for _, a := range w.Activities {
		var what, who string
		switch {
		case a.Deal != nil && newDeal[slices.Index(w.Deals, a.Deal)]:
			what, who = deal[a.Deal], contact[a.Person]
		case a.Lead != nil && newLead[slices.Index(w.Leads, a.Lead)]:
			who = lead[a.Lead]
		case a.Deal == nil && a.Account != nil && newAccount[slices.Index(w.Accounts, a.Account)]:
			what, who = account[a.Account], contact[a.Person]
		default:
			continue
		}
		r := map[string]any{"Subject": a.Subject, "Description": orNil(a.Body), "WhatId": orNil(what), "WhoId": orNil(who)}
		if a.Account != nil {
			owner(a.Account, r)
		}
		switch a.Kind {
		case "meeting":
			r["StartDateTime"], r["EndDateTime"] = stamp(a.At), stamp(a.At.Add(time.Duration(a.Minutes)*time.Minute))
			if strings.HasPrefix(a.Subject, "Site visit") || strings.HasPrefix(a.Subject, "Install") {
				r["Location"] = a.Account.Name
			}
			events = append(events, r)
		case "note":
			notes = append(notes, map[string]any{"ParentId": what, "Title": a.Subject, "Body": a.Body})
		default:
			r["ActivityDate"], r["Priority"] = a.At.Format(time.DateOnly), "Normal"
			r["Status"] = map[bool]string{true: "Completed", false: "Not Started"}[a.Done]
			r["TaskSubtype"] = map[string]string{"call": "Call", "email": "Email", "task": "Task"}[a.Kind]
			if a.Kind == "email" {
				r["Subject"] = "Email: " + a.Subject
			}
			if a.Kind == "call" {
				r["CallType"], r["CallDurationInSeconds"] = map[bool]string{true: "Inbound", false: "Outbound"}[a.In], a.Minutes*60
			}
			if !a.Done && a.At.Before(w.Now) {
				r["Priority"] = "High"
			}
			tasks = append(tasks, r)
		}
	}
	create("Task", tasks)
	create("Event", events)
	create("Note", notes)
	fmt.Println("Seeded.")
}

// remove takes what the seed made: cases and deals first, since Salesforce keeps an account
// that has either, then the accounts with their contacts and activity, the leads, the price
// book and its products, and the fields and the rule.
func remove(w *alderwood.World) {
	var names, emails, codes []string
	for _, a := range w.Accounts {
		names = append(names, a.Name)
	}
	for _, l := range w.Leads {
		emails = append(emails, l.Email)
	}
	for _, p := range w.Products {
		codes = append(codes, p.Code)
	}
	accounts := in(ids(query("SELECT Id FROM Account WHERE Name IN " + in(append(names, earlier.accounts...)))))
	for _, q := range []string{"Case WHERE AccountId IN " + accounts, "Opportunity WHERE AccountId IN " + accounts, "Account WHERE Id IN " + accounts,
		"Lead WHERE Email IN " + in(append(emails, earlier.leads...)), "Pricebook2 WHERE Name = '" + book + "'", "Product2 WHERE ProductCode IN " + in(codes),
		"ContentDocument WHERE Title = '" + earlier.file + "'"} {
		gone := ids(query("SELECT Id FROM " + q))
		for done := 0; done < len(gone); done += 200 {
			sf.Send("DELETE", api+"/composite/sobjects?allOrNone=false&ids="+strings.Join(gone[done:min(done+200, len(gone))], ","), nil)
		}
		fmt.Printf("%-24s %d removed, with what hangs on them\n", strings.Fields(q)[0], len(gone))
	}
	var fieldNames []string
	for _, f := range fields {
		fieldNames = append(fieldNames, f.name)
	}
	for _, r := range tooling("SELECT Id FROM CustomField WHERE TableEnumOrId IN ('Account', 'Opportunity') AND DeveloperName IN " + in(append(fieldNames, earlier.fields...))) {
		sf.Send("DELETE", api+"/tooling/sobjects/CustomField/"+r["Id"].(string), nil)
	}
	for _, r := range tooling("SELECT Id FROM ValidationRule WHERE ValidationName = 'Amount_required'") {
		sf.Send("DELETE", api+"/tooling/sobjects/ValidationRule/"+r["Id"].(string), nil)
	}
	fmt.Println("Removed the fields and the rule.")
}

// holds says what the org holds: the yardstick a move is checked against.
func holds() {
	for _, o := range []string{"Account", "Contact", "Lead", "Product2", "Pricebook2", "PricebookEntry", "Opportunity", "OpportunityContactRole", "OpportunityLineItem",
		"Case", "CaseComment", "EmailMessage", "Task", "Event", "Note"} {
		_, total := page("/query?q=" + url.QueryEscape("SELECT COUNT() FROM "+o))
		fmt.Printf("%-24s %d\n", o, total)
	}
	type sum struct {
		n      int
		amount float64
	}
	stages := map[string]*sum{}
	var open, won, lost sum
	for _, r := range query("SELECT StageName, Amount, IsClosed, IsWon FROM Opportunity") {
		s := stages[r["StageName"].(string)]
		if s == nil {
			s = &sum{}
			stages[r["StageName"].(string)] = s
		}
		n, _ := r["Amount"].(json.Number)
		amount, _ := n.Float64()
		into := map[bool]*sum{true: &won, false: &lost}[r["IsWon"] == true]
		if r["IsClosed"] != true {
			into = &open
		}
		for _, x := range []*sum{s, into} {
			x.n++
			x.amount += amount
		}
	}
	fmt.Println()
	for _, name := range alderwood.Stages {
		if s := stages[name]; s != nil {
			fmt.Printf("%-24s %3d  %12.2f\n", name, s.n, s.amount)
			delete(stages, name)
		}
	}
	for name, s := range stages {
		fmt.Printf("%-24s %3d  %12.2f\n", name, s.n, s.amount)
	}
	fmt.Printf("\nOpen pipeline %.2f in %d, won %.2f in %d, lost %.2f in %d\n\nUsers:", open.amount, open.n, won.amount, won.n, lost.amount, lost.n)
	for _, u := range query("SELECT Name FROM User WHERE IsActive = true AND UserType = 'Standard' ORDER BY Name") {
		fmt.Print(" ", u["Name"])
	}
	fmt.Println()
}

// ensure makes those of an object's records the org lacks, found by the field where names
// (and the fields more name, together), and answers each record's id and whether it was made now.
func ensure(object, where string, records []map[string]any, more ...string) ([]string, []bool) {
	key := func(r map[string]any) string {
		k := fmt.Sprint(r[where])
		for _, f := range more {
			k += "\x00" + fmt.Sprint(r[f])
		}
		return k
	}
	var values []string
	for _, r := range records {
		values = append(values, fmt.Sprint(r[where]))
	}
	there := map[string]string{}
	for _, r := range query("SELECT Id, " + strings.Join(append([]string{where}, more...), ", ") + " FROM " + object + " WHERE " + where + " IN " + in(slices.Compact(slices.Sorted(slices.Values(values))))) {
		there[key(r)] = r["Id"].(string)
	}
	ids, made := make([]string, len(records)), make([]bool, len(records))
	var missing []map[string]any
	var at []int
	for i, r := range records {
		if ids[i] = there[key(r)]; ids[i] == "" {
			missing, at = append(missing, r), append(at, i)
		}
	}
	for j, id := range create(object, missing) {
		ids[at[j]], made[at[j]] = id, id != ""
	}
	if n := len(records) - len(missing); n > 0 {
		fmt.Printf("%-24s %d already there\n", object, n)
	}
	return ids, made
}

// create makes records two hundred to a call, and answers their ids in order: "" for one refused.
func create(object string, records []map[string]any) []string {
	var ids []string
	for done := 0; done < len(records); done += 200 {
		batch := records[done:min(done+200, len(records))]
		for _, r := range batch {
			r["attributes"] = map[string]string{"type": object}
			for k, v := range r {
				if v == nil {
					delete(r, k)
				}
			}
		}
		_, raw := sf.Send("POST", api+"/composite/sobjects", map[string]any{"allOrNone": false, "records": batch})
		var out []struct {
			ID      string `json:"id"`
			Success bool   `json:"success"`
			Errors  []struct {
				Message string `json:"message"`
			} `json:"errors"`
		}
		if json.Unmarshal(raw, &out); len(out) != len(batch) {
			log.Fatalf("%s: Salesforce answered %d of %d", object, len(out), len(batch))
		}
		for _, r := range out {
			if !r.Success {
				log.Printf("%s refused: %+v", object, r.Errors)
			}
			ids = append(ids, r.ID)
		}
	}
	if len(records) > 0 {
		fmt.Printf("%-24s %d made\n", object, len(slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return id == "" })))
	}
	return ids
}

// query answers every record a SOQL query finds, page by page.
func query(soql string) []map[string]any {
	var all []map[string]any
	for next := "/query?q=" + url.QueryEscape(soql); next != ""; {
		var rows []map[string]any
		rows, _, next = pageNext(next)
		all = append(all, rows...)
	}
	return all
}

func tooling(soql string) []map[string]any {
	rows, _ := page("/tooling/query?q=" + url.QueryEscape(soql))
	return rows
}

func page(path string) ([]map[string]any, int64) {
	rows, total, _ := pageNext(path)
	return rows, total
}

func pageNext(path string) ([]map[string]any, int64, string) {
	var out struct {
		Total   int64            `json:"totalSize"`
		Records []map[string]any `json:"records"`
		Next    string           `json:"nextRecordsUrl"`
	}
	if !strings.HasPrefix(path, api) {
		path = api + path
	}
	_, raw := sf.Send("GET", path, nil)
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	dec.Decode(&out)
	return out.Records, out.Total, out.Next
}

// apex runs anonymous Apex, and stops when it didn't succeed.
func apex(code string) {
	var out struct {
		Success bool   `json:"success"`
		Problem string `json:"compileProblem"`
		Message string `json:"exceptionMessage"`
	}
	_, raw := sf.Send("GET", api+"/tooling/executeAnonymous/?anonymousBody="+url.QueryEscape(code), nil)
	if json.Unmarshal(raw, &out); !out.Success {
		log.Fatalf("Apex didn't run: %s%s", out.Problem, out.Message)
	}
}

func ids(rows []map[string]any) []string {
	var out []string
	for _, r := range rows {
		out = append(out, r["Id"].(string))
	}
	return out
}

// in is a SOQL list of values.
func in(values []string) string {
	var quoted []string
	for _, v := range values {
		quoted = append(quoted, "'"+strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(v)+"'")
	}
	if len(quoted) == 0 {
		return "('')"
	}
	return "(" + strings.Join(quoted, ", ") + ")"
}

func orNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }
