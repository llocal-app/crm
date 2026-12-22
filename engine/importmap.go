package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/llocal-app/crm/base/bundle"
)

// Mapping is how a source's objects, fields, values, stages and people become the CRM's,
// kept for the source's next run. Most of it is decided before anyone looks: by name and by
// type, by what was kept from the last run, and people by their email.
type Mapping struct {
	Objects []ObjectMap `json:"objects"`
	Users   []UserMap   `json:"users"`
}

// ObjectMap is a source object and what its records become: an object's records, items on
// timelines ("activity"), files on records ("file"), or nothing ("").
type ObjectMap struct {
	Source     string `json:"source"`
	To         string `json:"to"`
	Make       bool   `json:"make,omitempty"`       // a custom object is made for it, called Label
	Label      string `json:"label,omitempty"`      // the source's label, and the made object's
	Plural     string `json:"plural,omitempty"`     // the source's word for many of them, when it gives one: never kept
	Duplicates string `json:"duplicates,omitempty"` // a spreadsheet's rows like a record already here: update (the default), skip or add
	// Fill is what a row does to a record that was here before it: fill only what it lacks
	// (""), or replace its values with the file's ("replace"). Defaults are a value for each
	// field a record must have and its row lacks, by the field's name here.
	Fill     string            `json:"fill,omitempty"`
	Defaults map[string]string `json:"defaults,omitempty"`
	Fields   []FieldMap        `json:"fields"`
	// Suggest asks, of a mapping looked at and not kept, for its fields to be matched afresh:
	// its object was changed on the page.
	Suggest bool `json:"suggest,omitempty"`
	// What follows is worked out each time, and never kept. Count is the rows the file or the
	// pull holds; Said what the source says it has, where that is more; Unread the lines that
	// could not be read as a record.
	Count   int64  `json:"count"`
	Said    int64  `json:"said,omitempty"`
	Unread  int64  `json:"unread,omitempty"`
	Problem string `json:"problem,omitempty"`
	Note    string `json:"note,omitempty"`
	NotRead string `json:"not_read,omitempty"` // why the pull could not read it
	// Here is how many records of what it becomes are here already, which a move may touch;
	// Needs, what this CRM asks every record or a stage for and nothing in the mapping gives.
	Here  int64    `json:"here,omitempty"`
	Needs []Needed `json:"needs,omitempty"`
	// Matched is how a sheet's row finds a record it made before, or one here: by the sheet's
	// own id column ("id"), or by what identifies it, as the duplicate rules do ("identity").
	Matched string `json:"matched,omitempty"`
}

// Needed is a field this CRM asks for that the other system does not fill: of every record,
// or of those at a stage. Rows is how many rows lack it.
type Needed struct {
	Field string `json:"field"`
	Label string `json:"label"`
	Stage string `json:"stage,omitempty"`
	Rows  int64  `json:"rows"`
}

// FieldMap is a source field and the field it fills: one of ours, one made for it, or none.
type FieldMap struct {
	Source string `json:"source"`
	To     string `json:"to"`
	Make   bool   `json:"make,omitempty"`
	// Values maps a picklist's or a stage's values there to ours. A value that maps to
	// nothing is added to our list as it is; a stage must map to one of ours.
	Values  map[string]string `json:"values,omitempty"`
	Type    string            `json:"type,omitempty"`
	Label   string            `json:"label,omitempty"`
	Seen    []string          `json:"seen,omitempty"` // the values it has there, for a picklist or a stage
	Problem string            `json:"problem,omitempty"`
	Note    string            `json:"note,omitempty"`
	// Adds are the values it has there that our picklist lacks, and will be given. NoMatch: it
	// is left out because nothing here is like it, not because someone chose so.
	Adds    []string `json:"adds,omitempty"`
	NoMatch bool     `json:"no_match,omitempty"`
	// Missing are the stages it has there with none here yet, each a line to fix; Nearest, for
	// each, the stage here nearest it by probability, else by its place. By: of a field left
	// out, the field there that fills what it would ("second").
	Missing []string          `json:"missing,omitempty"`
	Nearest map[string]string `json:"nearest,omitempty"`
	By      string            `json:"by,omitempty"`
}

// UserMap is a person there and who has their records here: someone here (matched by email
// or picked), or nobody yet, their name kept so the records follow them the day they join.
type UserMap struct {
	Source  string `json:"source"`
	Name    string `json:"name"`
	Email   string `json:"email,omitempty"`
	To      int64  `json:"to,omitempty"`
	Matched bool   `json:"is_matched,omitempty"`
	By      string `json:"matched_by,omitempty"` // email, or name
	Records int64  `json:"records"`
	// Team: a team there, not a person. Its records go to the team of its name here, when
	// llocal has one (Matched).
	Team bool `json:"is_team,omitempty"`
}

// ImportPlan is a run's mapping as the screen shows it: each line with what is wrong (red)
// and what is worth knowing, the room it will take, and what does not move.
type ImportPlan struct {
	Run      *ImportRun `json:"run"`
	Mapping  Mapping    `json:"mapping"`
	Kept     bool       `json:"is_kept"`
	Problems int        `json:"problems"`
	Rows     int64      `json:"rows"`
	// Of is what the mapping moves, by kind: the records, counted as the check counts them,
	// and the activities and files that come with them.
	Of   Kinds `json:"of"`
	Need int64 `json:"need_bytes"`
	Free int64 `json:"free_bytes"`
	// ByItself: llocal's schedule runs the CRM's work, so a pull or a load carries on with no
	// page open. Made: what the mapping has made in Setup.
	ByItself  bool                `json:"runs_by_itself"`
	Made      []Made              `json:"made,omitempty"`
	Pipelines []bundle.Pipeline   `json:"pipelines,omitempty"`
	NotMoved  []bundle.Automation `json:"not_moved"`
	// Earlier are the moves from Salesforce this export may be from, when its file does not say
	// which org it is: the person says whether it is, and until then it is of its own.
	Earlier []Earlier      `json:"earlier,omitempty"`
	Drafted map[int]string `json:"drafted,omitempty"`
}

// activityFields are what an item takes from a source object mapped to activity: its own
// columns, its words, and "on", the records it was on.
var activityFields = []*Field{{Name: "kind", Label: "Type", Type: "picklist", Values: []Value{{Value: "note", Active: true}, {Value: "call", Active: true},
	{Value: "email", Active: true}, {Value: "meeting", Active: true}}}, {Name: "direction", Label: "Direction", Type: "picklist", Values: []Value{{Value: "in", Active: true}, {Value: "out", Active: true}}},
	{Name: "occurred_at", Label: "Date", Type: "datetime"}, {Name: "subject", Label: "Subject", Type: "text"}, {Name: "body", Label: "Body", Type: "long_text"},
	{Name: "duration_seconds", Label: "Duration", Type: "number"}, {Name: "outcome", Label: "Outcome", Type: "text"}, {Name: "is_public", Label: "Public", Type: "checkbox"},
	{Name: "on", Label: "On", Type: "lookup", Lookup: "*"}, {Name: "ends_at", Label: "End", Type: "datetime"},
	{Name: "from", Label: "From", Type: "text"}, {Name: "to", Label: "To", Type: "text"}, {Name: "cc", Label: "Cc", Type: "text"}}

var fileFields = []*Field{{Name: "name", Label: "File Name", Type: "text"}, {Name: "on", Label: "On", Type: "lookup", Lookup: "*"}}

// targets are the fields a source field may fill: those a person may set, and the owner.
func (c *Catalog) targets(to string) []*Field {
	switch to {
	case "activity":
		out := slices.Clone(activityFields)
		for _, f := range c.objects["activity"].Fields {
			if f.Custom && f.Column != "" && f.Type != "formula" && f.Rollup == nil {
				out = append(out, f)
			}
		}
		return out
	case "file":
		return fileFields
	}
	o := c.objects[to]
	if o == nil {
		return nil
	}
	var out []*Field
	if o.Table == "person" {
		out = append(out, wholeName)
	}
	for _, f := range o.Fields {
		typedOver := slices.ContainsFunc(o.Fields, func(x *Field) bool { return x.manual == f })
		if f.Name == "owner_id" && o.Kind == "record" || f.Column != "" && (!f.ReadOnly || f.manual != nil) && !typedOver && f.Type != "auto_number" && f.object.Name != "record" {
			out = append(out, f)
		}
	}
	return out
}

// wholeName is a column holding a person's whole name, which fills their first and last.
var wholeName = &Field{Name: "_name", Label: "Full name", Type: "text"}

// split is a whole name as its first and last: the last word is the last name.
func split(whole string) (first, last string) {
	words := strings.Fields(whole)
	if len(words) < 2 {
		return "", whole
	}
	return strings.Join(words[:len(words)-1], " "), words[len(words)-1]
}

func target(c *Catalog, to, name string) *Field {
	for _, f := range c.targets(to) {
		if f.Name == name {
			return f
		}
	}
	return nil
}

// norm is a name as two systems might both write it: no case, no spaces or underscores, no
// custom suffix. "Close_Date__c", "closedate" and "Close Date" are one.
func norm(s string) string {
	s = strings.TrimSuffix(strings.ToLower(s), "__c")
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 127 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func singular(s string) string {
	switch {
	case strings.HasSuffix(s, "ies"):
		return s[:len(s)-3] + "y"
	case strings.HasSuffix(s, "sses"), strings.HasSuffix(s, "ses") && !strings.HasSuffix(s, "cases"):
		return s[:len(s)-2]
	case strings.HasSuffix(s, "s") && !strings.HasSuffix(s, "ss"):
		return s[:len(s)-1]
	}
	return s
}

// objectWords are what other systems call our objects.
var objectWords = map[string]string{"organization": "account", "organisation": "account", "company": "account", "customer": "account",
	"deal": "opportunity", "ticket": "case", "incident": "case", "person": "contact", "people": "contact", "enduser": "contact",
	"note": "activity", "call": "activity", "email": "activity", "meeting": "activity", "engagement": "activity", "activity": "activity", "activityhistory": "activity",
	"interaction": "activity", "comment": "activity", "ticketcomment": "activity", "casecomment": "activity", "emailmessage": "activity",
	"attachment": "file", "file": "file", "contentdocument": "file", "contentversion": "file", "document": "file",
	"opportunitylineitem": "opportunity_line_item", "lineitem": "opportunity_line_item", "dealproduct": "opportunity_line_item",
	"campaignmember": "campaign_member", "accountcontactrelation": "account_person", "pricebook": "price_book", "pricebook2": "price_book",
	"pricebookentry": "price_book_entry", "opportunitycontactrole": "opportunity_contact_role", "quotelineitem": "quote_line_item"}

// fieldWords are what other systems call our fields, where a name alone does not say.
var fieldWords = map[string]string{"dealname": "name", "accountname": "name", "companyname": "name", "organizationname": "name",
	"dealstage": "stage_id", "stage": "stage_id", "stagename": "stage_id", "pipelinestage": "stage_id", "emailaddress": "email", "phonenumber": "phone",
	"mobilephone": "mobile", "cellphone": "mobile", "owner": "owner_id", "ownerid": "owner_id", "owneremail": "owner_id", "hubspotownerid": "owner_id",
	"assignee": "owner_id", "assigneeid": "owner_id", "assignedto": "owner_id", "recordowner": "owner_id", "leadsource": "source",
	"organization": "account_id", "organizationid": "account_id",
	"numberofemployees": "employees", "annualrevenue": "annual_revenue", "domain": "website", "url": "website", "zip": "postal_code", "zipcode": "postal_code",
	"postcode": "postal_code", "postalcode": "postal_code", "body": "body", "description": "description", "content": "body", "text": "body", "comment": "body",
	"type": "kind", "activitytype": "kind", "engagementtype": "kind", "date": "occurred_at", "activitydate": "occurred_at", "timestamp": "occurred_at",
	"createddate": "occurred_at", "calldurationinseconds": "duration_seconds", "duration": "duration_seconds", "calldisposition": "outcome",
	"whatid": "on", "whoid": "on", "parentid": "on", "relatedto": "on", "associatedrecord": "on", "linkedentityid": "on", "filename": "name", "title": "name",
	"fullname": "_name", "contactname": "_name", "contact": "_name", "personname": "_name", "cell": "mobile", "cellnumber": "mobile", "mobilenumber": "mobile", "mobile": "mobile",
	"jobtitle": "title", "position": "title", "company": "account_id", "employer": "account_id", "notes": "description", "note": "description", "comments": "description",
	"tel": "phone", "telephone": "phone", "mail": "email", "emailaddr": "email", "web": "website", "webaddress": "website", "homepage": "website",
	"hspipelinestage": "stage_id", "hstasksubject": "subject", "hstaskbody": "description", "hstaskstatus": "status", "hstasktype": "type",
	"messagedate": "occurred_at", "startdatetime": "occurred_at", "activitydatetime": "occurred_at", "enddatetime": "ends_at", "fromaddress": "from", "toaddress": "to",
	"ccaddress": "cc", "incoming": "direction", "htmlbody": "body"}

// ownWords are what a word means of one object where it means another thing elsewhere.
var ownWords = map[string]map[string]string{"account": {"company": "name", "organization": "name", "employer": "name"}, "case": {"content": "description"}}

// stockSecond are stock fields every account of a system has beside another that fills the same
// field here: the other is suggested, and these are left for a person to choose instead. HubSpot's
// activities have their date and words made once by the pull (Date, Body), and a contact's
// company is its association.
var stockSecond = map[string]map[string]bool{
	"salesforce": {"Opportunity.ForecastCategory": true, "Case.Comments": true, "Case.SuppliedCompany": true, "EmailMessage.Incoming": true, "EmailMessage.HtmlBody": true},
	"hubspot": {"companies.domain": true, "contacts.company": true, "leads.hs_content_membership_status": true, "quotes.hs_deal_name": true,
		"notes.hs_timestamp": true, "calls.hs_timestamp": true, "emails.hs_timestamp": true, "meetings.hs_timestamp": true, "emails.hs_email_text": true},
}

// createdWords are a column's names for when a record was made there: it is kept as the
// record's own created date, field or no field.
var createdWords = map[string]bool{"createddate": true, "createdat": true, "createdon": true, "datecreated": true, "createdate": true, "created": true, "createtime": true}

// activityWords are what other systems call an item's words.
var activityWords = map[string]string{"description": "body", "notes": "body", "content": "body", "comments": "body", "message": "body", "text": "body", "textbody": "body"}

// says is how well a source field says what it fills, where two would fill one: when a record
// was made there yields to anything else, and a mail's date or an event's start says it best.
func says(source string) int {
	switch norm(source) {
	case "messagedate", "startdatetime":
		return 2
	}
	if createdWords[norm(source)] {
		return 0
	}
	return 1
}

// suggest is a mapping for a manifest: the kept one's choices where it has them, the rest
// by name and type.
func (e *Engine) suggest(ctx context.Context, c *Catalog, r *ImportRun, kept *Mapping) (Mapping, error) {
	m := &r.manifest
	sheet := r.Kind == "spreadsheet"
	out := Mapping{Objects: []ObjectMap{}, Users: []UserMap{}}
	keptObject := func(name string) *ObjectMap {
		if kept == nil {
			return nil
		}
		for i := range kept.Objects {
			if kept.Objects[i].Source == name {
				return &kept.Objects[i]
			}
		}
		return nil
	}
	for _, so := range m.Objects {
		om := ObjectMap{Source: so.Name, Label: labelOf(so.Label, so.Name), Fields: []FieldMap{}}
		if k := keptObject(so.Name); k != nil {
			om.To, om.Make, om.Duplicates, om.Fill, om.Defaults = k.To, k.Make, k.Duplicates, k.Fill, k.Defaults
		} else {
			om.To = c.objectFor(so)
			if om.To == "" && (so.Custom || strings.HasSuffix(so.Name, "__c")) {
				om.Make = true
			}
		}
		if sheet && om.Duplicates == "" {
			om.Duplicates = "update"
		}
		// What each suggested target is filled by: two fields that would fill one leave it to the
		// one that says it better, the other left out.
		first := map[string]int{}
		for _, sf := range so.Fields {
			fm := FieldMap{Source: sf.Name, Type: sf.Type, Label: labelOf(sf.Label, sf.Name)}
			var keptField *FieldMap
			if k := keptObject(so.Name); k != nil {
				for i := range k.Fields {
					if k.Fields[i].Source == sf.Name {
						keptField = &k.Fields[i]
					}
				}
			}
			if keptField != nil {
				fm.To, fm.Make, fm.Values = keptField.To, keptField.Make, keptField.Values
			} else if !stockSecond[r.Kind][so.Name+"."+sf.Name] && !strings.HasPrefix(sf.Name, "standard::") {
				// A field Zendesk makes itself (standard::…) is left for a person to bring.
				fm.To, fm.Make = c.suggestField(&om, sf, m, sheet)
				if i, twice := first[fm.To]; twice && !fm.Make && fm.To != "on" {
					if says(sf.Name) <= says(om.Fields[i].Source) {
						fm.To = ""
					} else {
						om.Fields[i].To = ""
					}
				}
			}
			if fm.To != "" && !fm.Make && keptField == nil {
				first[fm.To] = len(om.Fields)
			}
			om.Fields = append(om.Fields, fm)
		}
		out.Objects = append(out.Objects, om)
	}
	// People here by their email, then by their whole name where only one has it.
	byEmail, byName := map[string]int64{}, map[string]int64{}
	err := each(ctx, e.db, `SELECT id, name, lower(email) FROM _user WHERE gone_at IS NULL`, nil, func(rows *sql.Rows) error {
		var id int64
		var name, email string
		err := rows.Scan(&id, &name, &email)
		if email != "" {
			byEmail[email] = id
		}
		if n := strings.ToLower(strings.Join(strings.Fields(name), " ")); n != "" {
			if _, two := byName[n]; two {
				id = 0
			}
			byName[n] = id
		}
		return err
	})
	if err != nil {
		return out, err
	}
	teams := map[string]bool{}
	err = each(ctx, e.db, `SELECT lower(name) FROM _group`, nil, func(rows *sql.Rows) error {
		var name string
		err := rows.Scan(&name)
		teams[name] = true
		return err
	})
	for _, u := range m.Users {
		if u.System {
			continue
		}
		um := UserMap{Source: u.ID, Name: u.Name, Email: u.Email, Team: u.Team}
		if u.Team {
			um.Matched = teams[strings.ToLower(u.Name)]
			out.Users = append(out.Users, um)
			continue
		}
		if id := byEmail[strings.ToLower(u.Email)]; id != 0 && u.Email != "" {
			um.To, um.Matched, um.By = id, true, "email"
		} else if id := byName[strings.ToLower(strings.Join(strings.Fields(u.Name), " "))]; id != 0 {
			um.To, um.Matched, um.By = id, true, "name"
		}
		if kept != nil {
			for _, k := range kept.Users {
				if k.Source == u.ID && !um.Matched {
					um.To = k.To
				}
			}
		}
		out.Users = append(out.Users, um)
	}
	return out, err
}

// suggestField is what a source field fills, judged by its name and type: one of ours, or one
// made for it where the object is made, or it is the other system's own or a sheet's column.
func (c *Catalog) suggestField(om *ObjectMap, sf bundle.Field, m *bundle.Manifest, sheet bool) (string, bool) {
	if om.Make {
		return fieldName(sf), true
	}
	if to := c.fieldFor(om.To, sf, m); to != "" {
		return to, false
	}
	if om.To != "" && om.To != "activity" && om.To != "file" && (sf.Custom || strings.HasSuffix(sf.Name, "__c") || sheet) && sf.Type != "lookup" && !createdWords[norm(sf.Name)] {
		return fieldName(sf), true
	}
	return "", false
}

// fieldName is the name a field made for a source field will have: from its label, as Setup names one.
func fieldName(sf bundle.Field) string {
	name, err := named("", cmp.Or(sf.Label, sf.Name))
	if err != nil {
		name, _ = named("", "Field "+norm(sf.Name))
	}
	return name
}

// objectFor is the object a source object's records most likely are.
func (c *Catalog) objectFor(so bundle.Object) string {
	if so.Becomes != "" && (so.Becomes == "activity" || so.Becomes == "file" || c.objects[so.Becomes] != nil && c.objects[so.Becomes].stored()) {
		return so.Becomes
	}
	words := strings.Fields(strings.NewReplacer("_", " ", "-", " ").Replace(so.Name))
	first, last := "", ""
	if len(words) > 0 {
		first, last = words[0], words[len(words)-1]
	}
	for _, key := range []string{norm(so.Name), singular(norm(so.Name)), norm(so.Label), singular(norm(so.Plural)), singular(norm(first)), singular(norm(last))} {
		if key == "" {
			continue
		}
		if to := objectWords[key]; to != "" {
			return to
		}
		for _, o := range c.Objects {
			if o.stored() && o.RemovedAt == "" && (norm(o.Name) == key || norm(o.Label) == key || singular(norm(o.Plural)) == key) {
				return o.Name
			}
		}
	}
	return ""
}

// fieldFor is the field of ours a source field most likely fills, of a type it can fill.
func (c *Catalog) fieldFor(to string, sf bundle.Field, m *bundle.Manifest) string {
	if to == "" {
		return ""
	}
	if (to == "activity" || to == "file") && sf.Type == "lookup" {
		return "on"
	}
	key := norm(sf.Name)
	if to == "activity" && activityWords[key] != "" {
		return activityWords[key]
	}
	keys := []string{key, norm(sf.Label), ownWords[to][key], fieldWords[key], fieldWords[norm(sf.Label)]}
	for _, k := range keys {
		if k == "" {
			continue
		}
		for _, f := range c.targets(to) {
			if (norm(f.Name) == k || norm(f.Label) == k || f.Alias != "" && norm(f.Alias) == k || f.Name == k ||
				strings.HasSuffix(f.Name, "_id") && norm(strings.TrimSuffix(f.Name, "_id")) == k) && fits(sf, f, c, m) == "" {
				return f.Name
			}
		}
	}
	return ""
}

// fits says why a source field can't fill one of ours, or "".
func fits(sf bundle.Field, f *Field, c *Catalog, m *bundle.Manifest) string {
	is := func(types ...string) bool { return slices.Contains(types, sf.Type) }
	words := map[string]string{"text": "text", "long_text": "text", "number": "a number", "currency": "money", "percent": "a percent", "date": "a day",
		"datetime": "a time", "checkbox": "yes or no", "picklist": "a choice", "multi_picklist": "choices", "email": "an email", "phone": "a phone", "url": "a web address",
		"lookup": "a link to another record", "stage": "a stage"}
	no := fmt.Sprintf("%s can't fill %s, which is %s.", capital(cmp.Or(words[sf.Type], "This")), f.Label, cmp.Or(words[f.as()], "text"))
	switch f.as() {
	case "lookup":
		switch {
		case f.Name == "owner_id":
			if !is("lookup", "text", "email") {
				return no
			}
		case is("text"):
			// a sheet names what it points at: found by name, or by its id there
		case !is("lookup"):
			return no
		case f.Lookup == "*" || sf.Lookup == "*":
		default:
			if so := sourceObject(m, sf.Lookup); so != nil && c.objectFor(*so) != "" && c.objectFor(*so) != f.Lookup && !slices.Contains(c.family(c.objects[f.Lookup]), c.objects[c.objectFor(*so)]) {
				return fmt.Sprintf("%s points at %s there, and %s points at %s here.", labelOf(sf.Label, sf.Name), strings.ToLower(cmp.Or(so.Plural, labelOf(so.Label, so.Name))), f.Label, strings.ToLower(c.objects[f.Lookup].Plural))
			}
		}
	case "number", "percent", "currency":
		if is("date", "datetime", "checkbox", "lookup", "email", "url", "multi_picklist") {
			return no
		}
	case "date", "datetime":
		if !is("date", "datetime", "text") {
			return no
		}
	case "checkbox":
		if !is("checkbox", "text", "number", "picklist") {
			return no
		}
	case "stage":
		if !is("stage", "picklist", "text") {
			return no
		}
	default:
		if is("lookup") {
			return no
		}
	}
	return ""
}

// labelOf is a thing's label, or, where the other system gives none but its name, its name as
// people would say it.
func labelOf(label, name string) string {
	if label == "" || label == name {
		return plainName(name)
	}
	return label
}

// plainName is what people would call a name another system gives a thing with no label of
// its own: "Region__c" is "Region", "AnnualRevenue" "Annual revenue", "organizations" "Organizations".
func plainName(name string) string {
	var b strings.Builder
	for i, r := range strings.ReplaceAll(strings.TrimSuffix(name, "__c"), "_", " ") {
		if i > 0 && unicode.IsUpper(r) && b.Len() > 0 && !unicode.IsUpper(rune(name[i-1])) && name[i-1] != '_' {
			b.WriteByte(' ')
		}
		b.WriteRune(unicode.ToLower(r))
	}
	s := strings.TrimSpace(b.String())
	if s == "" {
		return name
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func sourceObject(m *bundle.Manifest, name string) *bundle.Object {
	for i := range m.Objects {
		if m.Objects[i].Name == name {
			return &m.Objects[i]
		}
	}
	return nil
}

// ImportMapping is a run's mapping: the one saved for it, else one suggested from the kept
// one and the names and types, with what is wrong and worth knowing on each line.
func (e *Engine) ImportMapping(ctx context.Context, v *Viewer, id int64) (*ImportPlan, error) {
	if err := admin(v); err != nil {
		return nil, err
	}
	r, err := e.run(ctx, id)
	if err != nil {
		return nil, err
	}
	p := &ImportPlan{Run: r, Pipelines: r.manifest.Pipelines, NotMoved: append([]bundle.Automation{}, r.manifest.Automations...), Drafted: r.summary.Drafted, Made: r.summary.Made}
	var ticked sql.NullString
	if err := e.db.QueryRowContext(ctx, `SELECT ticked_at FROM company`).Scan(&ticked); err != nil {
		return nil, err
	}
	if at, err := time.Parse(stamp, ticked.String); err == nil {
		p.ByItself = e.Now().Sub(at) < 20*time.Minute
	}
	// A run that stopped before it was read, a pull among them, has nothing staged to map.
	if r.State == "receiving" || r.State == "failed" && (r.Source == "" || r.FailedIn == "receiving") {
		return p, nil
	}
	c := e.Catalog()
	kept, err := e.keptMapping(ctx, r.Source)
	if err != nil {
		return nil, err
	}
	p.Kept = kept != nil
	if p.Earlier, err = e.earlier(ctx, r); err != nil {
		return nil, err
	}
	if p.Mapping, err = e.suggest(ctx, c, r, kept); err != nil {
		return nil, err
	}
	return p, e.review(ctx, c, r, p)
}

// PreviewImportMapping works out a mapping as the page holds it, as a kept one is, and keeps it
// nowhere and makes nothing: what it would move, what is red, what it needs. An object marked
// Suggest has its fields matched afresh, its target having changed. For an Admin.
func (e *Engine) PreviewImportMapping(ctx context.Context, v *Viewer, id int64, m Mapping) (*ImportPlan, error) {
	p, err := e.ImportMapping(ctx, v, id)
	if err != nil || len(p.Mapping.Objects) == 0 {
		return p, err
	}
	c := e.Catalog()
	for i := range m.Objects {
		om := &m.Objects[i]
		so := sourceObject(&p.Run.manifest, om.Source)
		if so == nil {
			return nil, refuse(400, "The bundle has no object %s.", om.Source)
		}
		if !om.Suggest {
			continue
		}
		om.Fields = nil
		for _, sf := range so.Fields {
			fm := FieldMap{Source: sf.Name, Type: sf.Type, Label: labelOf(sf.Label, sf.Name)}
			fm.To, fm.Make = c.suggestField(om, sf, &p.Run.manifest, p.Run.Kind == "spreadsheet")
			om.Fields = append(om.Fields, fm)
		}
	}
	p.Mapping, p.Rows, p.Of, p.Problems = m, 0, Kinds{}, 0
	return p, e.review(ctx, c, p.Run, p)
}

func (e *Engine) keptMapping(ctx context.Context, source string) (*Mapping, error) {
	var raw string
	err := e.db.QueryRowContext(ctx, `SELECT mapping FROM import_mapping WHERE source = ?`, source).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var m Mapping
	return &m, json.Unmarshal([]byte(raw), &m)
}

// review fills in what is worked out: each object's count, each line's problem and note, the
// values a picklist has there, how many records each person there had, the room it takes.
func (e *Engine) review(ctx context.Context, c *Catalog, r *ImportRun, p *ImportPlan) error {
	db, err := e.staging(r.ID, false)
	if err != nil {
		return err
	}
	defer db.Close()
	counts, unread := map[string]int64{}, map[string]int64{}
	var content int64
	err = each(ctx, db, `SELECT source_object, sum(state <> 'refused' OR content <> ''), sum(length(content)), sum(state = 'refused' AND content = '') FROM import_row GROUP BY source_object`, nil, func(rows *sql.Rows) error {
		var name string
		var n, size, bad int64
		err := rows.Scan(&name, &n, &size, &bad)
		counts[name], unread[name] = n, bad
		if moved(&p.Mapping, name) {
			content += size
		}
		return err
	})
	if err != nil {
		return err
	}
	m := &p.Mapping
	said := func(source string) string {
		if so := sourceObject(&r.manifest, source); so != nil {
			return labelOf(so.Label, so.Name)
		}
		return plainName(source)
	}
	for i := range m.Objects {
		om := &m.Objects[i]
		om.Count, om.Unread = counts[om.Source], unread[om.Source]
		om.Said, om.Problem, om.Note, om.Here, om.Needs, om.Suggest, om.Matched = 0, "", "", 0, nil, false, ""
		for j := range om.Fields {
			fm := &om.Fields[j]
			fm.Problem, fm.Note, fm.Adds, fm.Missing, fm.NoMatch, fm.Seen, fm.Nearest, fm.By = "", "", nil, nil, false, nil, nil, ""
		}
		so := sourceObject(&r.manifest, om.Source)
		if r.Kind == "spreadsheet" && so != nil {
			om.Matched = "identity"
			if slices.ContainsFunc(so.Fields, func(f bundle.Field) bool { return f.ID }) {
				om.Matched = "id"
			}
		}
		if so != nil && so.Count > om.Count+om.Unread {
			om.Said = so.Count
		}
		if so != nil {
			om.Plural, om.NotRead = so.Plural, so.NotRead
		}
		switch {
		case om.To == "" && !om.Make:
			om.Note = "left out"
			continue
		case om.Make:
			om.Note = "yours"
		case om.To != "activity" && om.To != "file" && (c.objects[om.To] == nil || !c.objects[om.To].stored() || c.objects[om.To].RemovedAt != ""):
			om.Problem = fmt.Sprintf("There's no object %s here.", om.To)
		case om.To != "activity" && om.To != "file":
			if err := e.db.QueryRowContext(ctx, `SELECT count(*) FROM record WHERE object_id = ? AND deleted_at IS NULL`, c.objects[om.To].ID).Scan(&om.Here); err != nil {
				return err
			}
		}
		p.Rows += om.Count
		// An object still to be made is counted as the records it will hold.
		p.Of.add(cmp.Or(om.To, "new"), om.Count)
		filled, fills := map[string]string{}, map[string]string{}
		for _, fm := range om.Fields {
			if fm.To != "" && fills[fm.To] == "" {
				fills[fm.To] = fm.Label
			}
		}
		for j := range om.Fields {
			fm := &om.Fields[j]
			sf := bundle.Field{Name: fm.Source, Type: fm.Type}
			if so != nil {
				for _, f := range so.Fields {
					if f.Name == fm.Source {
						sf = f
					}
				}
			}
			if fm.To == "" && sf.ID {
				// Not left out: each record keeps it as its id there, field or no field.
				fm.Note = "id"
				continue
			}
			if fm.To == "" && createdWords[norm(sf.Name)] && om.To != "activity" && om.To != "file" {
				// Not left out: it is when each record was made there, kept as when it was made here.
				fm.Note = "created"
				continue
			}
			if fm.To == "" {
				if to := c.fieldFor(om.To, sf, &r.manifest); to != "" && fills[to] != "" {
					// Not lost: another field there fills what it would.
					fm.Note, fm.By = "second", fills[to]
				} else {
					fm.NoMatch = !om.Make && to == ""
				}
				continue
			}
			if was, twice := filled[fm.To]; twice && fm.To != "on" {
				fm.Problem = fmt.Sprintf("%s fills it too: pick one.", was)
				continue
			}
			filled[fm.To] = labelOf(sf.Label, sf.Name)
			if fm.Make {
				fm.Note = "yours"
				switch {
				case sf.Type == "lookup" && sf.Lookup == "*":
					fm.Problem = "A link to any kind of record can't be made into a field: leave it out."
				case sf.Type == "lookup" && !moved(&p.Mapping, sf.Lookup):
					fm.Problem = fmt.Sprintf("It points at %s, which is left out: bring %s too, or leave this out.", said(sf.Lookup), said(sf.Lookup))
				}
				continue
			}
			f := target(c, cmp.Or(om.To, "-"), fm.To)
			if f == nil && !om.Make {
				fm.Problem = fmt.Sprintf("%s have no field %s that can be filled.", cmp.Or(label(c, om.To), om.To), fm.To)
				continue
			}
			if f == nil {
				continue
			}
			if why := fits(sf, f, c, &r.manifest); why != "" {
				fm.Problem = why
				continue
			}
			if norm(f.Name) == norm(fm.Source) && f.Name == "id" {
				fm.Note = "kept"
			}
			switch {
			case f.Name == "owner_id":
				fm.Note = "people"
			case f.Type == "picklist" || f.Type == "multi_picklist" || f.Type == "stage":
				seen, err := held(ctx, db, om.Source, sf)
				if err != nil {
					return err
				}
				for _, pl := range r.manifest.Pipelines {
					if pl.Object == om.Source && pl.Field == fm.Source && len(sf.Values) == 0 {
						seen = nil
						for _, st := range pl.Stages {
							seen = append(seen, st.Name)
						}
					}
				}
				fm.Seen = seen
				var stages []bundle.Stage
				for _, pl := range r.manifest.Pipelines {
					if pl.Object == om.Source && pl.Field == fm.Source {
						stages = append(stages, pl.Stages...)
					}
				}
				if f.Type == "stage" {
					// A stage there that one here plainly is ("hold", On hold) is matched to it.
					for _, v := range splitAll(seen) {
						if like := c.stageLike(om.To, v); like != nil && fm.Values[v] == "" && c.stageNamed(om.To, v) == nil {
							if fm.Values == nil {
								fm.Values = map[string]string{}
							}
							fm.Values[v] = like.Name
						}
					}
				}
				fm.Problem, fm.Note, fm.Adds, fm.Missing = c.values(om.To, f, fm, seen)
				for _, v := range fm.Missing {
					if near := c.nearest(om.To, v, stages); near != "" {
						if fm.Nearest == nil {
							fm.Nearest = map[string]string{}
						}
						fm.Nearest[v] = near
					}
				}
			}
		}
		if om.Problem == "" && !om.Make && om.To != "activity" && om.To != "file" && om.Count > 0 {
			if om.Needs, err = e.needs(ctx, c, db, om, filled); err != nil {
				return err
			}
			if len(om.Needs) > 0 {
				n := om.Needs[0]
				om.Problem = fmt.Sprintf("Nothing fills %s, which every %s needs: give one for those that lack it.", n.Label, strings.ToLower(c.objects[om.To].Label))
				if n.Stage != "" {
					om.Problem = fmt.Sprintf("Nothing fills %s, which a record needs at %s: give one for those that lack it.", n.Label, n.Stage)
				}
			}
		}
	}
	if len(m.Users) > 0 {
		owned := map[string]int64{}
		err := each(ctx, db, `SELECT json_extract(content, '$.owner') AS o, count(*) FROM import_row WHERE o IS NOT NULL GROUP BY o`, nil, func(rows *sql.Rows) error {
			var who string
			var n int64
			err := rows.Scan(&who, &n)
			owned[who] = n
			return err
		})
		if err != nil {
			return err
		}
		for i := range m.Users {
			m.Users[i].Records = owned[m.Users[i].Source]
		}
	}
	// Each line drawn red is one: a stage there with none here is a line of its own, and so
	// is each field a stage or every record needs.
	for _, om := range m.Objects {
		for _, fm := range om.Fields {
			if fm.Problem != "" {
				p.Problems += max(1, len(fm.Missing))
			}
		}
		if om.Problem != "" {
			p.Problems += max(1, len(om.Needs))
		}
	}
	p.Need = estimate(p.Rows, content)
	p.Made = r.summary.Made
	if r.Kind == "bundle" {
		if _, b, done, err := e.source(r); err == nil {
			p.Need += b.Files()
			done()
		}
	}
	p.Free, err = e.free()
	return err
}

// estimate is the disk a load of rows will take: measured on a generated bundle (docs/IMPORT.md
// has the figures), the records, their registry rows, search and history of ids, as a share
// of what their staged lines take plus some for each; and the write-ahead log's room, which
// is as much again up to 64 MB. So a large move's figure is what was measured, and a move of
// three records reads as small as it is.
func estimate(rows, content int64) int64 {
	kept := content*3/2 + rows*100
	return kept + min(kept, 64<<20)
}

func moved(m *Mapping, source string) bool {
	for _, om := range m.Objects {
		if om.Source == source {
			return om.To != "" || om.Make
		}
	}
	return false
}

func label(c *Catalog, name string) string {
	if o := c.objects[name]; o != nil {
		return o.Plural
	}
	return map[string]string{"activity": "Activities", "file": "Files"}[name]
}

// distinct are the values a source field has in the rows staged, the commonest first: a
// sheet's picklist or stage, which no manifest lists.
// held are a picklist's values there: those it lists, then those its records hold that it
// doesn't, as a picklist there that isn't restricted lets them.
func held(ctx context.Context, db *sql.DB, object string, sf bundle.Field) ([]string, error) {
	seen, err := distinct(ctx, db, object, sf.Name)
	out := slices.Clone(sf.Values)
	for _, v := range splitAll(seen) {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out, err
}

func distinct(ctx context.Context, db *sql.DB, object, field string) ([]string, error) {
	var out []string
	err := each(ctx, db, `SELECT v FROM (SELECT trim(CAST(json_extract(content, '$.fields.' || json_quote(?)) AS TEXT)) AS v FROM import_row WHERE source_object = ?)
		WHERE v <> '' GROUP BY v ORDER BY count(*) DESC, v LIMIT 60`, []any{field, object}, func(rows *sql.Rows) error {
		var v string
		err := rows.Scan(&v)
		out = append(out, v)
		return err
	})
	return out, err
}

// values says what is wrong with how a source field's values map onto a picklist or a stage
// of ours, and what is worth knowing: values that will be added, or matched by meaning.
func (c *Catalog) values(object string, f *Field, fm *FieldMap, seen []string) (problem, note string, adds, missing []string) {
	var added []string
	for _, v := range seen {
		for _, one := range strings.Split(v, ";") {
			one = strings.TrimSpace(one)
			if one == "" {
				continue
			}
			to := fm.Values[one]
			if to == "" {
				to = one
			}
			if f.Type == "stage" && to == newStage {
				continue
			}
			if f.Type == "stage" {
				if c.stageNamed(object, to) == nil && !slices.Contains(missing, one) {
					missing = append(missing, one)
				}
				continue
			}
			if _, ok := f.pick(to, false); !ok && len(f.Values) > 0 && !slices.Contains(added, one) {
				added = append(added, one)
			}
		}
	}
	switch {
	case len(missing) > 0:
		return fmt.Sprintf("%s: no stage here. Pick one for each.", strings.Join(missing, ", ")), "", nil, missing
	case len(added) == 1:
		return "", "adds " + added[0], added, nil
	case len(added) > 1:
		return "", fmt.Sprintf("adds %d values", len(added)), added, nil
	}
	return "", "", nil, nil
}

// stageLike is the one stage of the object's pipelines whose name holds every word of a name
// there: Zendesk's "hold" is On hold. None where two would.
func (c *Catalog) stageLike(object, name string) *Stage {
	want := strings.Fields(strings.ToLower(name))
	var like *Stage
	for _, p := range c.Pipelines {
		if p.Object != object || len(want) == 0 {
			continue
		}
		for _, st := range p.Stages {
			words := strings.Fields(strings.ToLower(st.Name))
			if st.Active && !slices.ContainsFunc(want, func(w string) bool { return !slices.Contains(words, w) }) {
				if like != nil && !strings.EqualFold(like.Name, st.Name) {
					return nil
				}
				like = st
			}
		}
	}
	return like
}

// nearest is the stage here nearest a stage there that has none of its name: of the same
// kind (open, won or done, lost), by probability where both have one, else by its place
// among those of its kind; the earlier of two as near.
func (c *Catalog) nearest(object, name string, there []bundle.Stage) string {
	kind := func(category string) string {
		switch category {
		case "won", "solved", "closed":
			return "done"
		case "lost":
			return "lost"
		}
		return "open"
	}
	at := slices.IndexFunc(there, func(s bundle.Stage) bool { return strings.EqualFold(s.Name, name) })
	if at < 0 {
		return ""
	}
	src := there[at]
	var same []bundle.Stage
	for _, s := range there {
		if kind(s.Category) == kind(src.Category) {
			same = append(same, s)
		}
	}
	place := func(i, n int) float64 {
		if n < 2 {
			return 0
		}
		return float64(i) / float64(n-1)
	}
	from := place(slices.IndexFunc(same, func(s bundle.Stage) bool { return s.Name == src.Name }), len(same))
	var pl *Pipeline
	for _, p := range c.Pipelines {
		if p.Object == object && (pl == nil || p.Default) {
			pl = p
		}
	}
	if pl == nil {
		return ""
	}
	var here []*Stage
	for _, st := range pl.Stages {
		if st.Active && kind(st.Category) == kind(src.Category) {
			here = append(here, st)
		}
	}
	best, gap := "", 2.0
	for i, st := range here {
		d := place(i, len(here)) - from
		if src.Probability != nil && st.Probability != nil {
			d = float64(*st.Probability-*src.Probability) / 100
		}
		if d < 0 {
			d = -d
		}
		if d < gap-1e-9 {
			best, gap = st.Name, d
		}
	}
	return best
}

// stageNamed is a stage of the object's pipelines by its name.
func (c *Catalog) stageNamed(object, name string) *Stage {
	for _, p := range c.Pipelines {
		if p.Object != object {
			continue
		}
		for _, st := range p.Stages {
			if strings.EqualFold(st.Name, strings.TrimSpace(name)) {
				return st
			}
		}
	}
	return nil
}

// needs are the fields of ours a mapping leaves empty that a record must have: every record
// of the object (a required field), or those at a stage that asks for it before a record may
// stand there. A value given for those that lack it, or a column that fills it, answers one.
func (e *Engine) needs(ctx context.Context, c *Catalog, db *sql.DB, om *ObjectMap, filled map[string]string) ([]Needed, error) {
	o := c.objects[om.To]
	if o == nil {
		return nil, nil
	}
	var out []Needed
	answered := func(f *Field) bool { return filled[f.Name] != "" || om.Defaults[f.Name] != "" }
	for _, f := range o.Fields {
		if !f.Required || f.Column == "" || f.Default != "" || f.Type == "auto_number" || f.Type == "checkbox" || answered(f) {
			continue
		}
		if f.Type == "picklist" && slices.ContainsFunc(f.Values, func(v Value) bool { return v.Default }) || f.Type == "stage" {
			continue
		}
		out = append(out, Needed{Field: f.Name, Label: f.Label, Rows: om.Count})
	}
	var stage *FieldMap
	for i := range om.Fields {
		if f := target(c, om.To, om.Fields[i].To); f != nil && f.Type == "stage" {
			stage = &om.Fields[i]
		}
	}
	if stage == nil {
		return out, nil
	}
	at := map[*Stage]int64{}
	err := each(ctx, db, `SELECT trim(CAST(json_extract(content, '$.fields.' || json_quote(?)) AS TEXT)) AS v, count(*) FROM import_row WHERE source_object = ? AND content <> '' GROUP BY v ORDER BY min(id)`,
		[]any{stage.Source, om.Source}, func(rows *sql.Rows) error {
			var v sql.NullString
			var n int64
			if err := rows.Scan(&v, &n); err != nil {
				return err
			}
			if st := c.stageNamed(om.To, cmp.Or(stage.Values[v.String], v.String)); st != nil {
				at[st] += n
			}
			return nil
		})
	if err != nil {
		return nil, err
	}
	for _, p := range c.Pipelines {
		for _, st := range p.Stages {
			if at[st] == 0 {
				continue
			}
			for _, n := range p.Needs(st) {
				f := o.byName[n.Field]
				if !n.Blocking || f == nil || answered(f) || slices.ContainsFunc(out, func(x Needed) bool { return x.Field == f.Name }) {
					continue
				}
				out = append(out, Needed{Field: f.Name, Label: f.Label, Stage: st.Name, Rows: at[st]})
			}
		}
	}
	return out, nil
}

// SaveImportMapping keeps a run's mapping for its source and makes what it says to make, in
// Setup, as the person: the objects and fields, and the picklist values it adds. It answers
// the mapping as it now stands.
func (e *Engine) SaveImportMapping(ctx context.Context, v *Viewer, id int64, m Mapping) (*ImportPlan, error) {
	if err := admin(v); err != nil {
		return nil, err
	}
	r, err := e.run(ctx, id)
	if err != nil {
		return nil, err
	}
	if r.State != "mapping" && r.State != "ready" {
		return nil, refuse(409, "This import can't be mapped now: it is %s.", r.State)
	}
	for _, om := range m.Objects {
		if sourceObject(&r.manifest, om.Source) == nil {
			return nil, refuse(400, "The bundle has no object %s.", om.Source)
		}
		if om.Duplicates != "" && !slices.Contains([]string{"update", "skip", "add"}, om.Duplicates) {
			return nil, refuse(400, "What a duplicate does is update, skip or add.")
		}
	}
	// A stage there given a new stage here is made in the object's default pipeline, among its
	// open stages by its probability there.
	for i := range m.Objects {
		om := &m.Objects[i]
		for j := range om.Fields {
			fm := &om.Fields[j]
			for there, to := range fm.Values {
				if to != newStage {
					continue
				}
				var prob *int64
				for _, pl := range r.manifest.Pipelines {
					for _, st := range pl.Stages {
						if pl.Object == om.Source && pl.Field == fm.Source && strings.EqualFold(st.Name, there) {
							prob = st.Probability
						}
					}
				}
				if err := e.addStage(ctx, v, om.To, there, prob); err != nil {
					return nil, err
				}
				fm.Values[there] = there
				r.summary.Made = append(r.summary.Made, Made{Object: om.To, Field: "stage:" + there, Label: there})
			}
		}
	}
	// What is made is made first, objects before fields, so a lookup made can point at an
	// object made, and the mapping kept names them.
	to := map[string]string{}
	for i := range m.Objects {
		om := &m.Objects[i]
		so := sourceObject(&r.manifest, om.Source)
		if om.Make {
			label := labelOf(om.Label, so.Name)
			// Made already, by the last save of this mapping: the same object.
			if name, err := named("", label); err == nil && e.Catalog().objects[name] != nil && e.Catalog().objects[name].Custom && e.Catalog().objects[name].RemovedAt == "" {
				om.To, om.Make = name, false
			} else {
				plural := so.Plural
				if plural == "" || plural == so.Name+"s" {
					plural = label + "s"
				}
				o, err := e.MakeObject(ctx, v, ObjectSpec{Label: label, Plural: plural})
				if err != nil {
					return nil, err
				}
				om.To, om.Make = o.Name, false
				r.summary.Made = append(r.summary.Made, Made{Object: o.Name, Label: o.Plural})
			}
		}
		to[om.Source] = om.To
	}
	// A field that can't be made as asked (it would point at what is left out) is not made as
	// something else: it stays to be made, with what is wrong said on its line.
	if err := e.review(ctx, e.Catalog(), r, &ImportPlan{Run: r, Mapping: m}); err != nil {
		return nil, err
	}
	for i := range m.Objects {
		om := &m.Objects[i]
		so := sourceObject(&r.manifest, om.Source)
		for j := range om.Fields {
			fm := &om.Fields[j]
			if fm.Make && fm.Problem != "" {
				continue
			}
			if !fm.Make || om.To == "" || om.To == "activity" || om.To == "file" {
				fm.Make = false
				continue
			}
			var sf bundle.Field
			for _, f := range so.Fields {
				if f.Name == fm.Source {
					sf = f
				}
			}
			spec := FieldSpec{Object: om.To, Label: labelOf(sf.Label, sf.Name), Type: madeType(sf.Type)}
			if sf.Type == "lookup" && to[sf.Lookup] != "" && to[sf.Lookup] != "activity" && to[sf.Lookup] != "file" {
				spec.Type, spec.Lookup, spec.OnDelete = "lookup", to[sf.Lookup], "clear"
			}
			if spec.Type == "picklist" || spec.Type == "multi_picklist" {
				db, err := e.staging(id, false)
				if err != nil {
					return nil, err
				}
				seen, err := held(ctx, db, om.Source, sf)
				db.Close()
				if err != nil {
					return nil, err
				}
				for _, s := range splitAll(seen) {
					spec.Values = append(spec.Values, Value{Value: s, Label: s, Active: true})
				}
			}
			if own := e.Catalog().fieldFor(om.To, sf, &r.manifest); own != "" && !e.Catalog().objects[om.To].byName[own].Custom {
				fm.To, fm.Make = own, false
				continue
			}
			if existing := e.Catalog().objects[om.To].byName[fm.To]; existing != nil && existing.Custom {
				fm.Make = false
				continue
			}
			f, err := e.MakeField(ctx, v, spec)
			if err != nil {
				var refusal *Error
				if errors.As(err, &refusal) && strings.Contains(refusal.Text, "already have a field") {
					fm.Make = false
					continue
				}
				return nil, err
			}
			fm.To, fm.Make = f.Name, false
			r.summary.Made = append(r.summary.Made, Made{Object: om.To, Field: f.Name, Label: f.Label})
		}
	}
	// Picklist values the source has and ours lacks are added to ours, at the end.
	plan := &ImportPlan{Run: r, Mapping: m}
	if err := e.review(ctx, e.Catalog(), r, plan); err != nil {
		return nil, err
	}
	for _, om := range plan.Mapping.Objects {
		for _, fm := range om.Fields {
			f := target(e.Catalog(), cmp.Or(om.To, "-"), fm.To)
			if f == nil || fm.Problem != "" || f.Type != "picklist" && f.Type != "multi_picklist" || f.valuesOf != 0 || om.To == "activity" {
				continue
			}
			values := slices.Clone(f.Values)
			for _, s := range splitAll(fm.Seen) {
				to := cmp.Or(fm.Values[s], s)
				if _, ok := f.pick(to, false); !ok && !slices.ContainsFunc(values, func(x Value) bool { return x.Value == to }) {
					values = append(values, Value{Value: to, Label: to, Active: true})
				}
			}
			if len(values) > len(f.Values) && len(f.Values) > 0 {
				list := make([]any, len(values))
				for k, x := range values {
					list[k] = map[string]any{"value": x.Value, "label": x.Label, "color": x.Color, "is_default": x.Default, "is_active": x.Active, "when": x.When}
				}
				if err := e.ChangeField(ctx, v, om.To, f.Name, map[string]any{"values": list}); err != nil {
					return nil, err
				}
			}
		}
	}
	keep := Mapping{Users: slices.Clone(m.Users)}
	for _, om := range m.Objects {
		om.Count, om.Said, om.Unread, om.Problem, om.Note, om.Plural, om.Here, om.Needs, om.Suggest, om.Matched, om.NotRead = 0, 0, 0, "", "", "", 0, nil, false, "", ""
		if om.Fill != "replace" {
			om.Fill = ""
		}
		for k, v := range om.Defaults {
			if strings.TrimSpace(v) == "" {
				delete(om.Defaults, k)
			}
		}
		if len(om.Defaults) == 0 {
			om.Defaults = nil
		}
		om.Fields = slices.Clone(om.Fields)
		for j := range om.Fields {
			om.Fields[j] = FieldMap{Source: om.Fields[j].Source, To: om.Fields[j].To, Make: om.Fields[j].Make, Values: om.Fields[j].Values}
			if len(om.Fields[j].Values) == 0 {
				om.Fields[j].Values = nil
			}
		}
		keep.Objects = append(keep.Objects, om)
	}
	for i := range keep.Users {
		keep.Users[i].Records, keep.Users[i].Matched, keep.Users[i].Team, keep.Users[i].By = 0, false, false, ""
	}
	raw, _ := json.Marshal(keep)
	// A trial is of the mapping it ran with: once the mapping is another, the trial says nothing
	// of what a move would do, and the run is to be tried again.
	var was string
	if err := ignore(e.db.QueryRowContext(ctx, `SELECT mapping FROM import_mapping WHERE source = ?`, r.Source).Scan(&was), sql.ErrNoRows); err != nil {
		return nil, err
	}
	state := r.State
	if state == "ready" && was != string(raw) {
		state, r.summary.Trial = "mapping", nil
	}
	summary, _ := json.Marshal(r.summary)
	if _, err := e.db.ExecContext(ctx, `UPDATE import_run SET state = ?, summary = ? WHERE id = ?`, state, string(summary), id); err != nil {
		return nil, err
	}
	if _, err := e.db.ExecContext(ctx, `INSERT INTO import_mapping (source, mapping, updated_at, updated_by) VALUES (?, ?, ?, ?)
		ON CONFLICT (source) DO UPDATE SET mapping = excluded.mapping, updated_at = excluded.updated_at, updated_by = excluded.updated_by`, r.Source, string(raw), e.now(), nullID(v.ID)); err != nil {
		return nil, err
	}
	return e.ImportMapping(ctx, v, id)
}

// newStage is what a stage there maps to when a stage of its name is to be made here.
const newStage = "+"

// addStage makes a stage in an object's default pipeline, open, after the open stages of a
// lower probability, or after every open one.
func (e *Engine) addStage(ctx context.Context, v *Viewer, object, name string, prob *int64) error {
	if e.Catalog().stageNamed(object, name) != nil {
		return nil
	}
	var pl *Pipeline
	for _, p := range e.Catalog().Pipelines {
		if p.Object == object && (pl == nil || p.Default) {
			pl = p
		}
	}
	if pl == nil {
		return refuse(400, "%s have no pipeline to add the stage %s to.", label(e.Catalog(), object), name)
	}
	done := func(st *Stage) bool { return slices.Contains([]string{"won", "lost", "solved", "closed"}, st.Category) }
	at := len(pl.Stages)
	for i, st := range pl.Stages {
		if done(st) || prob != nil && st.Probability != nil && *st.Probability > *prob {
			at = i
			break
		}
	}
	spec := PipelineSpec{ID: pl.ID, Object: object, Name: pl.Name, Default: pl.Default, Active: &pl.Active, Fields: pl.Fields}
	for _, st := range pl.Stages {
		active := st.Active
		ss := StageSpec{ID: st.ID, Name: st.Name, Category: st.Category, Probability: st.Probability, Forecast: st.Forecast, Guidance: st.Guidance, Color: st.Color, Active: &active, Needs: st.Needs}
		if st.StallDays != 0 {
			ss.StallDays = &st.StallDays
		}
		spec.Stages = append(spec.Stages, ss)
	}
	spec.Stages = slices.Insert(spec.Stages, at, StageSpec{Name: name, Category: "open", Probability: prob})
	_, err := e.SavePipeline(ctx, v, spec)
	return err
}

func splitAll(values []string) []string {
	var out []string
	for _, v := range values {
		for _, one := range strings.Split(v, ";") {
			if one = strings.TrimSpace(one); one != "" && !slices.Contains(out, one) {
				out = append(out, one)
			}
		}
	}
	return out
}

// madeType is the type of the field made for a source field of a type.
func madeType(t string) string {
	switch t {
	case "stage":
		return "picklist"
	case "lookup", "":
		return "text"
	}
	return t
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// Earlier is a source an earlier move came from, and when its first move began.
type Earlier struct {
	Source string `json:"source"`
	At     string `json:"started_at"`
}

// earlier are the sources an export that does not say its org may be of: every other source a
// move from Salesforce came from, oldest first. None for an export that says whose it is.
func (e *Engine) earlier(ctx context.Context, r *ImportRun) ([]Earlier, error) {
	own := ownExport(r.summary.File)
	if r.Kind != "salesforce" || r.IsPull || r.summary.File == "" || r.Source != own && !strings.HasPrefix(r.manifest.Source, "salesforce:file:") {
		return nil, nil
	}
	var out []Earlier
	err := each(ctx, e.db, `SELECT source, min(started_at) FROM import_run WHERE source LIKE 'salesforce:%' AND source <> ? AND id <> ? AND state IN ('done', 'undone') GROUP BY source ORDER BY 2`,
		[]any{own, r.ID}, func(rows *sql.Rows) error {
			var x Earlier
			err := rows.Scan(&x.Source, &x.At)
			out = append(out, x)
			return err
		})
	return out, err
}

// SetImportSource says whose an export that does not say its org is: of the same Salesforce
// as an earlier move (its source), whose records it then finds by their ids, or of its own
// (its own source), which never finds another's. A trial is of the source it ran with. For an
// Admin.
func (e *Engine) SetImportSource(ctx context.Context, v *Viewer, id int64, source string) (*ImportPlan, error) {
	if err := admin(v); err != nil {
		return nil, err
	}
	r, err := e.run(ctx, id)
	if err != nil {
		return nil, err
	}
	if r.State != "mapping" && r.State != "ready" {
		return nil, refuse(409, "Whose this file is can't be changed now: it is %s.", r.State)
	}
	earlier, err := e.earlier(ctx, r)
	if err != nil {
		return nil, err
	}
	source = cmp.Or(source, ownExport(r.summary.File))
	if source != ownExport(r.summary.File) && !slices.ContainsFunc(earlier, func(x Earlier) bool { return x.Source == source }) {
		return nil, refuse(400, "That is no earlier move this file can be from.")
	}
	if source != r.Source {
		r.summary.Trial = nil
		raw, _ := json.Marshal(r.summary)
		if _, err := e.db.ExecContext(ctx, `UPDATE import_run SET source = ?, state = 'mapping', summary = ? WHERE id = ?`, source, string(raw), id); err != nil {
			return nil, err
		}
	}
	return e.ImportMapping(ctx, v, id)
}
