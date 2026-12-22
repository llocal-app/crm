package engine

import (
	"bytes"
	"cmp"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/bundle"
)

// salesforce pulls an org by its REST and Bulk 2.0 APIs, as the run-as user of the org's own
// External Client App, authorised by the client credentials flow (docs/MOVING.md). Each object is
// one Bulk query job: made, waited on, and its results read a page at a time by their locator.
type salesforce struct{}

const sfAPI = "/services/data/v66.0"

// sfObjects are the standard objects moved, in the order they load best; the org's own
// objects follow.
var sfObjects = []string{"Account", "Contact", "Lead", "Campaign", "Product2", "Pricebook2", "PricebookEntry", "Opportunity", "OpportunityContactRole",
	"OpportunityLineItem", "Quote", "QuoteLineItem", "CampaignMember", "Case", "CaseComment", "EmailMessage", "Task", "Event", "Note", "ContentVersion"}

// sfMachines are the kinds of user an org keeps for Salesforce's own work: Automated Process
// and Data.com Clean, the Platform Integration User, and Chatter Free users such as Chatter
// Expert, who own no records. The Analytics integration and security users are told by their
// licence.
var sfMachines = map[string]bool{"AutomatedProcess": true, "CloudIntegrationUser": true, "CsnOnly": true}

var sfBecomes = map[string]string{"Task": "task", "Event": "activity", "EmailMessage": "activity", "CaseComment": "activity", "Note": "activity", "ContentVersion": "file"}

// sfKinds are what an object's records are as items: the Kind each line carries.
var sfKinds = map[string]string{"EmailMessage": "email", "CaseComment": "note", "Note": "note", "Event": "meeting"}

// sfTypes are Salesforce's field types as a bundle's. Those left out (addresses, locations,
// base64 bodies) can't be read by a Bulk query.
var sfTypes = map[string]string{"string": "text", "textarea": "long_text", "double": "number", "int": "number", "long": "number", "currency": "currency",
	"percent": "percent", "date": "date", "datetime": "datetime", "boolean": "checkbox", "picklist": "picklist", "multipicklist": "multi_picklist",
	"combobox": "picklist", "email": "email", "phone": "phone", "url": "url", "reference": "lookup", "encryptedstring": "text", "time": "text"}

func (salesforce) Base(c base.Credentials) (string, error) {
	host := strings.ToLower(strings.TrimSpace(c.Address))
	host = strings.TrimPrefix(strings.TrimPrefix(host, "https://"), "http://")
	host, _, _ = strings.Cut(host, "/")
	if host == "" || c.ClientID == "" || c.Secret == "" {
		return "", base.Refuse(400, "Paste the org’s My Domain address, and the External Client App’s consumer key and secret.")
	}
	return "https://" + host, nil
}

func (salesforce) Authorise(ctx context.Context, p *base.Pulling, req *http.Request) error {
	if p.Token == "" {
		var t struct {
			Token    string `json:"access_token"`
			Instance string `json:"instance_url"`
		}
		if err := p.Grant(ctx, "/services/oauth2/token", url.Values{"grant_type": {"client_credentials"}, "client_id": {p.Credentials.ClientID}, "client_secret": {p.Credentials.Secret}}, &t); err != nil {
			return err
		}
		if u, err := url.Parse(t.Instance); t.Instance != "" && (err != nil || u.Host != p.Host) {
			return base.Refuse(400, "Salesforce named an instance that isn’t the address pasted. Paste the org’s My Domain address as Salesforce shows it.")
		}
		if t.Token == "" {
			return base.Refuse(400, "Salesforce gave no token. Check the client credentials flow is on for the app, with a run-as user.")
		}
		p.Token = t.Token
	}
	req.Header.Set("Authorization", "Bearer "+p.Token)
	return nil
}

type sfQuery struct {
	Total   int64             `json:"totalSize"`
	Records []json.RawMessage `json:"records"`
	Next    string            `json:"nextRecordsUrl"`
}

// query reads every record a SOQL query answers, following its pages.
func (salesforce) query(ctx context.Context, p *base.Pulling, tooling bool, soql string, each func(row map[string]any) error) (int64, error) {
	address := sfAPI + "/query?q=" + url.QueryEscape(soql)
	if tooling {
		address = sfAPI + "/tooling/query?q=" + url.QueryEscape(soql)
	}
	var total int64
	for pages := 0; address != "" && pages < 200; pages++ {
		var q sfQuery
		if err := p.Get(ctx, address, &q); err != nil {
			return 0, err
		}
		total = q.Total
		for _, raw := range q.Records {
			row := map[string]any{}
			if err := p.Decode(raw, &row); err != nil {
				return 0, err
			}
			if err := each(row); err != nil {
				return 0, err
			}
		}
		address = q.Next
	}
	return total, nil
}

func (s salesforce) Who(ctx context.Context, p *base.Pulling) (string, string, error) {
	var id, name string
	_, err := s.query(ctx, p, false, "SELECT Id, Name FROM Organization", func(row map[string]any) error {
		id, name = base.TextOf(row["Id"]), base.TextOf(row["Name"])
		return nil
	})
	if err == nil && id == "" {
		err = base.Refuse(400, "Salesforce didn’t say which org this is.")
	}
	return id, name, err
}

type sfDescribe struct {
	Name   string `json:"name"`
	Label  string `json:"label"`
	Plural string `json:"labelPlural"`
	Custom bool   `json:"custom"`
	Fields []struct {
		Name       string   `json:"name"`
		Label      string   `json:"label"`
		Type       string   `json:"type"`
		Custom     bool     `json:"custom"`
		Nillable   bool     `json:"nillable"`
		Createable bool     `json:"createable"`
		References []string `json:"referenceTo"`
		Compound   string   `json:"compoundFieldName"`
		Picklist   []struct {
			Value  string `json:"value"`
			Active bool   `json:"active"`
		} `json:"picklistValues"`
	} `json:"fields"`
	RecordTypes []struct {
		Name   string `json:"name"`
		Active bool   `json:"active"`
		Master bool   `json:"master"`
	} `json:"recordTypeInfos"`
}

func (s salesforce) Describe(ctx context.Context, p *base.Pulling) error {
	var global struct {
		Objects []struct {
			Name      string `json:"name"`
			Custom    bool   `json:"custom"`
			Queryable bool   `json:"queryable"`
			Prefix    string `json:"keyPrefix"`
		} `json:"sobjects"`
	}
	if err := p.Get(ctx, sfAPI+"/sobjects", &global); err != nil {
		return err
	}
	there := map[string]bool{}
	var custom []string
	for _, o := range global.Objects {
		there[o.Name] = o.Queryable
		if o.Custom && o.Queryable && strings.HasSuffix(o.Name, "__c") {
			custom = append(custom, o.Name)
		}
	}
	names := slices.DeleteFunc(slices.Clone(sfObjects), func(n string) bool { return !there[n] })
	names = append(names, custom...)
	if _, err := s.query(ctx, p, false, "SELECT Id, Name, Email, UserType, Profile.UserLicense.LicenseDefinitionKey FROM User", func(row map[string]any) error {
		profile, _ := row["Profile"].(map[string]any)
		licence, _ := profile["UserLicense"].(map[string]any)
		p.Manifest.Users = append(p.Manifest.Users, bundle.User{ID: base.TextOf(row["Id"]), Name: base.TextOf(row["Name"]), Email: base.TextOf(row["Email"]),
			System: sfMachines[base.TextOf(row["UserType"])] || base.TextOf(licence["LicenseDefinitionKey"]) == "INSIGHTS_INTEGRATION_USER"})
		return nil
	}); err != nil {
		return err
	}
	moved := map[string]bool{}
	for _, n := range names {
		moved[n] = true
	}
	for _, name := range names {
		var d sfDescribe
		if err := p.Get(ctx, sfAPI+"/sobjects/"+name+"/describe", &d); err != nil {
			return err
		}
		o := bundle.Object{Name: name, Label: d.Label, Plural: d.Plural, Custom: d.Custom, Becomes: sfBecomes[name]}
		pick := []string{"Id"}
		for _, f := range d.Fields {
			switch f.Name {
			case "OwnerId", "CreatedById", "CreatedDate", "LastModifiedDate":
				pick = append(pick, f.Name)
				continue
			case "Id", "IsDeleted", "SystemModstamp", "LastModifiedById", "LastActivityDate", "LastViewedDate", "LastReferencedDate":
				continue
			}
			t := sfTypes[f.Type]
			if t == "" || f.Compound != "" && f.Type != "string" && f.Type != "double" {
				continue
			}
			bf := bundle.Field{Name: f.Name, Label: f.Label, Type: t, Custom: f.Custom, Required: !f.Nillable && f.Createable && f.Type != "boolean"}
			if t == "lookup" {
				switch {
				case len(f.References) > 1:
					bf.Lookup = "*"
				case len(f.References) == 1 && moved[f.References[0]]:
					bf.Lookup = f.References[0]
				default:
					continue
				}
			}
			for _, v := range f.Picklist {
				if v.Active {
					bf.Values = append(bf.Values, v.Value)
				}
			}
			if name == "Opportunity" && f.Name == "StageName" || name == "Case" && f.Name == "Status" || name == "Lead" && f.Name == "Status" {
				bf.Type = "stage"
			}
			o.Fields = append(o.Fields, bf)
			pick = append(pick, f.Name)
		}
		if k := sfKinds[name]; k != "" {
			o.Fields = append(o.Fields, bundle.Field{Name: "Kind", Label: "Kind", Type: "picklist"}, bundle.Field{Name: "Public", Label: "Public", Type: "checkbox"})
		}
		if name == "EmailMessage" {
			o.Fields = append(o.Fields, bundle.Field{Name: "Direction", Label: "Direction", Type: "picklist"})
		}
		where := ""
		if p.Since != "" {
			where = " WHERE SystemModstamp > " + p.Since
		}
		if name == "ContentVersion" {
			where = strings.Replace(cmp.Or(where, " WHERE"), "WHERE", "WHERE IsLatest = true AND", 1)
			where = strings.TrimSuffix(where, " AND")
		}
		total, err := s.query(ctx, p, false, "SELECT COUNT() FROM "+name+where, func(map[string]any) error { return nil })
		if err := base.Optional(err); err != nil {
			return err
		} else if err != nil {
			continue
		}
		for _, rt := range d.RecordTypes {
			if name == "Opportunity" && rt.Active && !rt.Master {
				p.Manifest.Pipelines = append(p.Manifest.Pipelines, bundle.Pipeline{Object: name, Field: "StageName", Name: rt.Name})
			}
		}
		p.Object(o)
		p.StepAt(name, base.Counted(total), "soql:SELECT "+strings.Join(pick, ", ")+" FROM "+name+where)
	}
	if err := s.stages(ctx, p); err != nil {
		return err
	}
	return s.automations(ctx, p, names)
}

// stages are the org's opportunity stages and case statuses, open, won or lost, for every
// pipeline (each record type is one).
func (s salesforce) stages(ctx context.Context, p *base.Pulling) error {
	var deal, cases []bundle.Stage
	if _, err := s.query(ctx, p, false, "SELECT MasterLabel, IsClosed, IsWon, DefaultProbability FROM OpportunityStage WHERE IsActive = true ORDER BY SortOrder", func(row map[string]any) error {
		st := bundle.Stage{Name: base.TextOf(row["MasterLabel"]), Category: "open"}
		if row["IsWon"] == true {
			st.Category = "won"
		} else if row["IsClosed"] == true {
			st.Category = "lost"
		}
		if row["DefaultProbability"] != nil {
			st.Probability = base.Counted(base.WholeNum(row["DefaultProbability"]))
		}
		deal = append(deal, st)
		return nil
	}); base.Optional(err) != nil {
		return err
	}
	if _, err := s.query(ctx, p, false, "SELECT MasterLabel, IsClosed FROM CaseStatus ORDER BY SortOrder", func(row map[string]any) error {
		cases = append(cases, bundle.Stage{Name: base.TextOf(row["MasterLabel"]), Category: map[bool]string{true: "won", false: "open"}[row["IsClosed"] == true]})
		return nil
	}); base.Optional(err) != nil {
		return err
	}
	if len(deal) > 0 && !slices.ContainsFunc(p.Manifest.Pipelines, func(pl bundle.Pipeline) bool { return pl.Object == "Opportunity" }) {
		p.Manifest.Pipelines = append(p.Manifest.Pipelines, bundle.Pipeline{Object: "Opportunity", Field: "StageName", Name: "Sales"})
	}
	for i := range p.Manifest.Pipelines {
		p.Manifest.Pipelines[i].Stages = deal
	}
	if len(cases) > 0 {
		p.Manifest.Pipelines = append(p.Manifest.Pipelines, bundle.Pipeline{Object: "Case", Field: "Status", Name: "Support", Stages: cases})
	}
	return nil
}

// automations are what does not move, each said in words: validation rules, flows, approval
// processes, list views, reports and dashboards. A list view's columns and conditions, and a
// report's grouping and columns, ride with it so it can be drafted here.
func (s salesforce) automations(ctx context.Context, p *base.Pulling, objects []string) error {
	add := func(a bundle.Automation) { p.Automation(a) }
	queries := []struct {
		tooling bool
		soql    string
		each    func(row map[string]any) bundle.Automation
	}{
		{true, "SELECT ValidationName, Active, Description, ErrorMessage, EntityDefinition.QualifiedApiName FROM ValidationRule", func(row map[string]any) bundle.Automation {
			entity, _ := row["EntityDefinition"].(map[string]any)
			return bundle.Automation{Name: base.TextOf(row["ValidationName"]), Kind: "rule", Object: base.TextOf(entity["QualifiedApiName"]), Active: row["Active"] == true,
				Does: strings.TrimSpace("Refuses a save, saying “" + base.TextOf(row["ErrorMessage"]) + "”. " + base.TextOf(row["Description"]))}
		}},
		// The org's own flows: an org also lists every flow its packages brought, Salesforce's among them, and templates.
		{false, "SELECT ApiName, Label, Description, ProcessType, TriggerType, TriggerObjectOrEventLabel, IsActive FROM FlowDefinitionView WHERE IsTemplate = false AND (ManageableState = 'unmanaged' OR ManageableState = null)", func(row map[string]any) bundle.Automation {
			does := map[string]string{"RecordAfterSave": "Runs after a record is saved.", "RecordBeforeSave": "Runs before a record is saved.", "RecordBeforeDelete": "Runs before a record is deleted.",
				"Scheduled": "Runs on a schedule.", "PlatformEvent": "Runs when an event arrives."}[base.TextOf(row["TriggerType"])]
			if does == "" {
				does = map[string]string{"Flow": "A screen people step through.", "Workflow": "A process.", "AutoLaunchedFlow": "Started by other automation."}[base.TextOf(row["ProcessType"])]
			}
			return bundle.Automation{Name: base.TextOf(row["Label"]), Kind: "flow", Object: base.TextOf(row["TriggerObjectOrEventLabel"]), Active: row["IsActive"] == true,
				Does: strings.TrimSpace(does + " " + base.TextOf(row["Description"]))}
		}},
		{false, "SELECT Name, TableEnumOrId, Description, State FROM ProcessDefinition", func(row map[string]any) bundle.Automation {
			return bundle.Automation{Name: base.TextOf(row["Name"]), Kind: "approval", Object: base.TextOf(row["TableEnumOrId"]), Active: base.TextOf(row["State"]) == "Active",
				Does: strings.TrimSpace("Asks for an approval. " + base.TextOf(row["Description"]))}
		}},
		{false, "SELECT Id, Title, Description, FolderName FROM Dashboard", func(row map[string]any) bundle.Automation {
			return bundle.Automation{Name: base.TextOf(row["Title"]), Kind: "dashboard", Active: true, Does: strings.TrimSpace("A dashboard in " + cmp.Or(base.TextOf(row["FolderName"]), "a folder") + ". " + base.TextOf(row["Description"]))}
		}},
	}
	for _, q := range queries {
		if _, err := s.query(ctx, p, q.tooling, q.soql, func(row map[string]any) error { add(q.each(row)); return nil }); base.Optional(err) != nil {
			return err
		}
	}
	type report struct{ id, name, folder, about string }
	var reports []report
	if _, err := s.query(ctx, p, false, "SELECT Id, Name, Description, FolderName FROM Report", func(row map[string]any) error {
		reports = append(reports, report{base.TextOf(row["Id"]), base.TextOf(row["Name"]), base.TextOf(row["FolderName"]), base.TextOf(row["Description"])})
		return nil
	}); base.Optional(err) != nil {
		return err
	}
	for i, r := range reports {
		a := bundle.Automation{Name: r.name, Kind: "report", Active: true, Does: strings.TrimSpace("A report in " + cmp.Or(r.folder, "a folder") + ". " + r.about)}
		if i < 50 {
			var d struct {
				Meta struct {
					Type struct {
						Type string `json:"type"`
					} `json:"reportType"`
					Groups []struct {
						Name string `json:"name"`
					} `json:"groupingsDown"`
					Columns []string `json:"detailColumns"`
				} `json:"reportMetadata"`
			}
			if err := p.Get(ctx, sfAPI+"/analytics/reports/"+r.id+"/describe", &d); base.Optional(err) != nil {
				return err
			} else if err == nil {
				a.Draft = &bundle.Draft{Kind: "report", Object: sfReportObject(d.Meta.Type.Type), Columns: sfColumns(d.Meta.Columns)}
				if len(d.Meta.Groups) > 0 {
					a.Draft.Group = sfColumns([]string{d.Meta.Groups[0].Name})[0]
				}
			}
		}
		add(a)
	}
	for _, object := range objects {
		if !slices.Contains([]string{"Account", "Contact", "Lead", "Opportunity", "Case"}, object) {
			continue
		}
		var views struct {
			Views []struct {
				ID    string `json:"id"`
				Label string `json:"label"`
			} `json:"listviews"`
		}
		if err := p.Get(ctx, sfAPI+"/sobjects/"+object+"/listviews", &views); base.Optional(err) != nil {
			return err
		}
		for i, v := range views.Views {
			a := bundle.Automation{Name: v.Label, Kind: "view", Object: object, Active: true, Does: "A list view of " + object + "s."}
			if i < 20 {
				var d struct {
					Columns []struct {
						Field  string `json:"fieldNameOrPath"`
						Hidden bool   `json:"hidden"`
					} `json:"columns"`
					Where sfCondition `json:"whereCondition"`
				}
				if err := p.Get(ctx, sfAPI+"/sobjects/"+object+"/listviews/"+v.ID+"/describe", &d); base.Optional(err) != nil {
					return err
				} else if err == nil {
					a.Draft = &bundle.Draft{Kind: "view", Object: object}
					for _, c := range d.Columns {
						if !c.Hidden && !strings.Contains(c.Field, ".") {
							a.Draft.Columns = append(a.Draft.Columns, c.Field)
						}
					}
					a.Draft.Filters = d.Where.filters()
					if words := a.Draft.Words(); words != "" {
						a.Does = "A list view of " + object + "s: " + words + "."
					}
				}
			}
			add(a)
		}
	}
	return nil
}

// sfCondition is a list view's where: one condition, or several joined by and.
type sfCondition struct {
	Field       string        `json:"field"`
	Operator    string        `json:"operator"`
	Values      []string      `json:"values"`
	Conditions  []sfCondition `json:"conditions"`
	Conjunction string        `json:"conjunction"`
}

func (c sfCondition) filters() []bundle.DraftFilter {
	if c.Field != "" {
		op := map[string]string{"equals": "=", "notEquals": "!=", "lessThan": "<", "greaterThan": ">", "lessOrEqual": "<=", "greaterOrEqual": ">=", "contains": "contains", "startsWith": "starts", "includes": "includes"}[c.Operator]
		if op == "" {
			return nil
		}
		return []bundle.DraftFilter{{Field: c.Field, Op: op, Values: c.Values}}
	}
	if c.Conjunction != "" && c.Conjunction != "and" {
		return nil
	}
	var out []bundle.DraftFilter
	for _, x := range c.Conditions {
		out = append(out, x.filters()...)
	}
	return out
}

// sfReportObject is the object a report type is mostly of.
func sfReportObject(t string) string {
	for _, o := range []string{"Opportunity", "Account", "Contact", "Lead", "Case", "Campaign"} {
		if strings.Contains(strings.ToLower(t), strings.ToLower(o)) {
			return o
		}
	}
	return ""
}

// sfColumns are a report's columns by their field's name: "ACCOUNT.NAME" and "Opportunity.Amount" are Name and Amount.
func sfColumns(cols []string) []string {
	var out []string
	for _, c := range cols {
		if i := strings.LastIndexAny(c, "."); i >= 0 {
			c = c[i+1:]
		}
		out = append(out, c)
	}
	return out
}

func (s salesforce) Page(ctx context.Context, p *base.Pulling, object, at string) ([]bundle.Line, string, bool, error) {
	kind, rest, _ := strings.Cut(at, ":")
	switch kind {
	case "soql":
		body, _ := json.Marshal(map[string]string{"operation": "query", "query": rest})
		_, raw, err := p.Call(ctx, http.MethodPost, sfAPI+"/jobs/query", body, "application/json", 1<<20)
		if err != nil {
			return nil, at, false, err
		}
		var job struct {
			ID string `json:"id"`
		}
		if err := p.Decode(raw, &job); err != nil || job.ID == "" || strings.ContainsAny(job.ID, "/?#:") {
			return nil, at, false, base.Refuse(400, "Salesforce didn’t start reading %s.", object)
		}
		p.Pause = 2 * time.Second
		return nil, "job:" + job.ID, false, nil
	case "job":
		var job struct {
			State string `json:"state"`
			Error string `json:"errorMessage"`
		}
		if err := p.Get(ctx, sfAPI+"/jobs/query/"+rest, &job); err != nil {
			return nil, at, false, err
		}
		switch job.State {
		case "JobComplete":
			return nil, "res:" + rest + ":", false, nil
		case "Failed", "Aborted":
			return nil, at, false, base.Refuse(400, "Salesforce couldn’t read %s: %s", object, cmp.Or(job.Error, strings.ToLower(job.State)+"."))
		}
		p.Pause = 5 * time.Second
		return nil, at, false, nil
	case "res":
		job, locator, _ := strings.Cut(rest, ":")
		most := "10000"
		if object == "ContentVersion" {
			most = "20"
		}
		address := sfAPI + "/jobs/query/" + job + "/results?maxRecords=" + most
		if locator != "" {
			address += "&locator=" + url.QueryEscape(locator)
		}
		h, raw, err := p.Call(ctx, http.MethodGet, address, nil, "", 512<<20)
		if err != nil {
			return nil, at, false, err
		}
		lines, err := s.lines(ctx, p, object, raw)
		if err != nil {
			return nil, at, false, err
		}
		next := h.Get("Sforce-Locator")
		if next == "" || next == "null" {
			return lines, "", true, nil
		}
		return lines, "res:" + job + ":" + next, false, nil
	}
	return nil, at, false, fmt.Errorf("a Salesforce pull at %q", at)
}

// lines read a page of a Bulk query's CSV as records.
func (s salesforce) lines(ctx context.Context, p *base.Pulling, object string, raw []byte) ([]bundle.Line, error) {
	r := csv.NewReader(bytes.NewReader(raw))
	r.FieldsPerRecord = -1
	head, err := r.Read()
	if err == io.EOF {
		return nil, nil
	} else if err != nil {
		return nil, base.Refuse(400, "Salesforce sent %s as something the CRM can’t read.", object)
	}
	so := base.SourceObject(p.Manifest, object)
	if so == nil {
		return nil, base.Refuse(400, "Salesforce sent %s, which it didn’t describe.", object)
	}
	lookups := map[string]string{}
	for _, f := range so.Fields {
		if f.Type == "lookup" {
			lookups[f.Name] = f.Lookup
		}
	}
	var out []bundle.Line
	for {
		row, err := r.Read()
		if err == io.EOF {
			return out, nil
		} else if err != nil {
			return nil, base.Refuse(400, "Salesforce sent %s as something the CRM can’t read.", object)
		}
		l := bundle.Line{Fields: map[string]any{}}
		for i, v := range row {
			if i >= len(head) || v == "" {
				continue
			}
			switch name := head[i]; {
			case name == "Id":
				l.ID = v
			case name == "OwnerId":
				l.Owner = v
			case name == "CreatedById":
				l.CreatedBy = v
			case name == "CreatedDate":
				l.CreatedAt = v
			case name == "LastModifiedDate":
				l.UpdatedAt = v
			case lookups[name] == "*":
				to, err := s.keyed(ctx, p, v)
				if err != nil {
					return nil, err
				}
				if to != "" {
					l.Refs = refs(l.Refs, name, to+":"+v)
				}
			case lookups[name] != "":
				l.Refs = refs(l.Refs, name, v)
			default:
				l.Fields[name] = v
			}
		}
		if object == "Lead" && l.Fields["IsConverted"] == "true" && l.Refs["ConvertedContactId"] != "" {
			l.SameAs = "Contact:" + l.Refs["ConvertedContactId"]
		}
		switch object {
		case "EmailMessage":
			l.Fields["Kind"], l.Fields["Public"], l.Fields["Direction"] = "email", "true", map[bool]string{true: "in", false: "out"}[l.Fields["Incoming"] == "true"]
			// A mail sent as HTML alone has its words as plain text.
			if base.TextOf(l.Fields["TextBody"]) == "" && base.TextOf(l.Fields["HtmlBody"]) != "" {
				l.Fields["TextBody"] = htmlText(base.TextOf(l.Fields["HtmlBody"]))
			}
		default:
			if k := sfKinds[object]; k != "" {
				l.Fields["Kind"], l.Fields["Public"] = k, "false"
			}
		}
		if object == "ContentVersion" {
			if err := s.file(ctx, p, &l); err != nil {
				return nil, err
			}
		}
		out = append(out, l)
	}
}

func refs(m map[string]string, k, v string) map[string]string {
	if m == nil {
		m = map[string]string{}
	}
	m[k] = v
	return m
}

// keyed is the object an id is of, by the three characters it starts with.
func (salesforce) keyed(ctx context.Context, p *base.Pulling, id string) (string, error) {
	if p.Keys == nil {
		p.Keys = map[string]string{}
		var global struct {
			Objects []struct {
				Name   string `json:"name"`
				Prefix string `json:"keyPrefix"`
			} `json:"sobjects"`
		}
		if err := p.Get(ctx, sfAPI+"/sobjects", &global); err != nil {
			return "", err
		}
		for _, o := range global.Objects {
			if o.Prefix != "" && base.SourceObject(p.Manifest, o.Name) != nil {
				p.Keys[o.Prefix] = o.Name
			}
		}
	}
	if len(id) < 3 {
		return "", nil
	}
	return p.Keys[id[:3]], nil
}

// file fetches a file's body, one a call, when it is within what the CRM keeps.
func (salesforce) file(ctx context.Context, p *base.Pulling, l *bundle.Line) error {
	if base.WholeNum(l.Fields["ContentSize"]) > base.PulledFileMost || l.ID == "" || strings.ContainsAny(l.ID, "/?#") {
		return nil
	}
	_, body, err := p.Call(ctx, http.MethodGet, sfAPI+"/sobjects/ContentVersion/"+l.ID+"/VersionData", nil, "", base.PulledFileMost)
	if err != nil {
		return err
	}
	l.File, err = p.KeepFile(l.ID, body)
	if name := base.TextOf(l.Fields["PathOnClient"]); name != "" && l.Fields["Title"] == nil {
		l.Fields["Title"] = name
	}
	return err
}
