package engine

import (
	"bytes"
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/bundle"
)

// The pulls, each from a fake of its system written from the system's own documents: the
// request and answer shapes, paging, Salesforce's Bulk job lifecycle, Zendesk's incremental
// cursors, rate limits with their retry headers, and a key that expires or is revoked. Each
// fake holds a company with standard and custom data.

// fake is a vendor's stand-in: a TLS server the engine is told to trust and call, as if it
// were the vendor's own host.
type fake struct {
	*httptest.Server
	mu    sync.Mutex
	calls map[string]int
	seen  []string // every request's Authorization and body, to prove what was sent
}

func newFake(t *testing.T, e *Engine, h func(f *fake, w http.ResponseWriter, r *http.Request)) *fake {
	t.Helper()
	f := &fake{calls: map[string]int{}}
	f.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.calls[r.URL.Path]++
		body := new(bytes.Buffer)
		body.ReadFrom(r.Body)
		r.Body = readCloser{bytes.NewReader(body.Bytes())}
		f.seen = append(f.seen, r.Header.Get("Authorization")+" "+body.String())
		f.mu.Unlock()
		h(f, w, r)
	}))
	t.Cleanup(f.Close)
	pool := x509.NewCertPool()
	pool.AddCert(f.Certificate())
	u, _ := url.Parse(f.URL)
	port, _ := strconv.Atoi(u.Port())
	e.PullTLS = &tls.Config{RootCAs: pool}
	host := u.Host
	was := e.PullHosts
	e.PullHosts = func(vendor, h string) bool { return h == host || was(vendor, h) }
	wasOut := e.Outside
	e.Outside = func(ap netip.AddrPort) bool { return int(ap.Port()) == port || wasOut(ap) }
	return f
}

type readCloser struct{ *bytes.Reader }

func (readCloser) Close() error { return nil }

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// onClock runs an engine on a clock the test moves, so a pull told to wait can be waited out.
func onClock(e *Engine) *time.Time {
	now := time.Now().UTC().Truncate(time.Second)
	e.Now = func() time.Time { return now }
	e.Sleep = func(d time.Duration) { now = now.Add(d) }
	return &now
}

// pullAll works a pull until it ends, moving the clock past each wait it is asked for.
func pullAll(t *testing.T, e *Engine, now *time.Time, id int64) *base.ImportRun {
	t.Helper()
	for range 500 {
		drain(t, e)
		r := must(e.RunOf(ctx, id))(t)
		if r.State != "receiving" {
			return r
		}
		*now = now.Add(6 * time.Minute)
	}
	t.Fatal("the pull never ended")
	return nil
}

// moveAll maps a run as suggested (with the stage values given), loads it and answers its check.
func moveAll(t *testing.T, e *Engine, now *time.Time, id int64, values map[string]map[string]string) *base.Check {
	t.Helper()
	plan := must(e.ImportMapping(ctx, ana, id))(t)
	for i := range plan.Mapping.Objects {
		om := &plan.Mapping.Objects[i]
		for j := range om.Fields {
			if v := values[om.Source+"."+om.Fields[j].Source]; v != nil {
				om.Fields[j].Values = v
			}
		}
	}
	plan = must(e.SaveImportMapping(ctx, ana, id, plan.Mapping))(t)
	if plan.Problems > 0 {
		t.Fatalf("the mapping has %d problems: %s", plan.Problems, base.FirstProblem(&plan.Mapping))
	}
	must(e.LoadImport(ctx, ana, id, false, false))(t)
	for range 100 {
		drain(t, e)
		if r := must(e.RunOf(ctx, id))(t); r.State == "done" {
			return must(e.ImportReport(ctx, ana, id))(t)
		}
		*now = now.Add(time.Minute)
	}
	t.Fatal("the load never ended")
	return nil
}

func even(t *testing.T, ch *base.Check, what string) {
	t.Helper()
	if ch.Look != 0 || ch.Differ != 0 {
		var off []string
		for _, o := range ch.Objects {
			if o.Look != 0 {
				off = append(off, fmt.Sprintf("%s %d of %d", o.Source, o.Came, max(o.Said, o.Rows)))
			}
		}
		for _, n := range ch.Refused {
			off = append(off, n.Object+" "+n.ID+": "+n.Note)
		}
		t.Fatalf("%s: %s %v", what, ch.Line, off)
	}
}

// ---- Salesforce ----

type sfField struct {
	name, typ, ref string
	values         []string
}

// sfOrg is the company the Salesforce fake holds.
type sfOrg struct {
	// stages and statuses are its opportunity stages and case statuses, where not the two of each it answers by default.
	stages, statuses []map[string]any
	schema           map[string][]sfField
	records          map[string][]map[string]string
	prefix           map[string]string
	token            int
	expire           bool // the next call with a token answers INVALID_SESSION_ID
	revoked          bool
	limited          int // results calls still to answer 429
	page             int // the most a results page holds: 2 unless set, so paging is proved
	jobs             map[string]string
	polls            map[string]int
}

func sfFake() *sfOrg {
	o := &sfOrg{jobs: map[string]string{}, polls: map[string]int{}, prefix: map[string]string{"Account": "001", "Contact": "003", "Lead": "00Q", "Opportunity": "006",
		"Case": "500", "CaseComment": "00a", "EmailMessage": "02s", "Task": "00T", "Project__c": "a01", "ContentVersion": "068", "User": "005"}}
	common := []sfField{{"OwnerId", "reference", "User", nil}, {"CreatedById", "reference", "User", nil}, {"CreatedDate", "datetime", "", nil}, {"LastModifiedDate", "datetime", "", nil}}
	o.schema = map[string][]sfField{
		// Industry isn't restricted: an account holds Mining, which the picklist doesn't list.
		"Account": append([]sfField{{"Name", "string", "", nil}, {"Industry", "picklist", "", []string{"Agriculture"}}, {"AnnualRevenue", "currency", "", nil},
			{"Website", "url", "", nil}, {"BillingAddress", "address", "", nil}, {"Tier__c", "picklist", "", []string{"Gold", "Silver"}}, {"Zendesk_Id__c", "string", "", nil}}, common...),
		"Contact": append([]sfField{{"FirstName", "string", "", nil}, {"LastName", "string", "", nil}, {"Email", "email", "", nil}, {"AccountId", "reference", "Account", nil}}, common...),
		"Lead": append([]sfField{{"FirstName", "string", "", nil}, {"LastName", "string", "", nil}, {"Company", "string", "", nil}, {"Email", "email", "", nil},
			{"IsConverted", "boolean", "", nil}, {"ConvertedContactId", "reference", "Contact", nil}}, common...),
		"Opportunity": append([]sfField{{"Name", "string", "", nil}, {"StageName", "picklist", "", []string{"Prospecting", "Closed Won"}}, {"Amount", "currency", "", nil},
			{"CloseDate", "date", "", nil}, {"AccountId", "reference", "Account", nil}, {"ForecastCategory", "picklist", "", []string{"Pipeline", "BestCase", "Closed"}},
			{"ForecastCategoryName", "picklist", "", []string{"Pipeline", "Best Case", "Closed"}}}, common...),
		// Every org's cases have two long texts and a company typed on the web beside their account.
		"Case": append([]sfField{{"Subject", "string", "", nil}, {"Status", "picklist", "", []string{"New", "Closed"}}, {"AccountId", "reference", "Account", nil},
			{"ContactId", "reference", "Contact", nil}, {"Description", "textarea", "", nil}, {"Comments", "textarea", "", nil}, {"SuppliedCompany", "string", "", nil}}, common...),
		"CaseComment":    {{"ParentId", "reference", "Case", nil}, {"CommentBody", "textarea", "", nil}, {"IsPublished", "boolean", "", nil}, {"CreatedById", "reference", "User", nil}, {"CreatedDate", "datetime", "", nil}},
		"EmailMessage":   {{"ParentId", "reference", "Case", nil}, {"Subject", "string", "", nil}, {"TextBody", "textarea", "", nil}, {"Incoming", "boolean", "", nil}, {"MessageDate", "datetime", "", nil}, {"CreatedDate", "datetime", "", nil}},
		"Task":           append([]sfField{{"Subject", "string", "", nil}, {"Description", "textarea", "", nil}, {"WhatId", "reference", "Account,Opportunity", nil}, {"ActivityDate", "date", "", nil}}, common...),
		"Project__c":     append([]sfField{{"Name", "string", "", nil}, {"Account__c", "reference", "Account", nil}, {"Budget__c", "currency", "", nil}}, common...),
		"ContentVersion": {{"Title", "string", "", nil}, {"PathOnClient", "string", "", nil}, {"ContentSize", "int", "", nil}, {"FirstPublishLocationId", "reference", "Account,Opportunity", nil}, {"IsLatest", "boolean", "", nil}},
	}
	at := "2025-03-01T10:00:00.000Z"
	rec := func(object, id string, fields map[string]string) {
		row := map[string]string{"Id": id, "OwnerId": "005000000000001", "CreatedById": "005000000000001", "CreatedDate": at, "LastModifiedDate": at, "SystemModstamp": at}
		for k, v := range fields {
			row[k] = v
		}
		if o.records == nil {
			o.records = map[string][]map[string]string{}
		}
		o.records[object] = append(o.records[object], row)
	}
	rec("Account", "001000000000001", map[string]string{"Name": "Granite Works Inc", "Industry": "Mining", "AnnualRevenue": "2500000.5", "Website": "https://granite.example", "Tier__c": "Gold"})
	rec("Account", "001000000000002", map[string]string{"Name": "Prairie Seed Co", "Industry": "Agriculture", "AnnualRevenue": "125000", "Website": "prairieseed.example", "Tier__c": "Silver"})
	rec("Account", "001000000000003", map[string]string{"Name": "Laramie Plains Ltd", "AnnualRevenue": "0.25", "Zendesk_Id__c": "9003"})
	rec("Contact", "003000000000001", map[string]string{"FirstName": "Dana", "LastName": "Reyes", "Email": "dana@granite.example", "AccountId": "001000000000001", "OwnerId": "005000000000002"})
	rec("Contact", "003000000000002", map[string]string{"FirstName": "Eli", "LastName": "Moss", "Email": "eli@prairieseed.example", "AccountId": "001000000000002"})
	rec("Lead", "00Q000000000001", map[string]string{"FirstName": "Fay", "LastName": "North", "Company": "North Ranch", "Email": "fay@northranch.example", "IsConverted": "false"})
	rec("Lead", "00Q000000000002", map[string]string{"FirstName": "Dana", "LastName": "Reyes", "Company": "Granite Works", "Email": "dana@granite.example", "IsConverted": "true", "ConvertedContactId": "003000000000001"})
	rec("Opportunity", "006000000000001", map[string]string{"Name": "Granite crusher", "StageName": "Prospecting", "Amount": "48000.75", "CloseDate": "2026-12-31", "AccountId": "001000000000001"})
	rec("Opportunity", "006000000000002", map[string]string{"Name": "Seed drills", "StageName": "Closed Won", "Amount": "9000", "CloseDate": "2026-06-30", "AccountId": "001000000000002"})
	rec("Case", "500000000000001", map[string]string{"Subject": "Crusher noise", "Status": "New", "AccountId": "001000000000001", "ContactId": "003000000000001"})
	rec("CaseComment", "00a000000000001", map[string]string{"ParentId": "500000000000001", "CommentBody": "Checked the bearings.", "IsPublished": "false"})
	rec("EmailMessage", "02s000000000001", map[string]string{"ParentId": "500000000000001", "Subject": "Noise", "TextBody": "It rattles.", "Incoming": "true", "MessageDate": at})
	rec("Task", "00T000000000001", map[string]string{"Subject": "Call Dana", "Description": "Talked price.", "WhatId": "006000000000001", "ActivityDate": "2025-03-02", "TaskSubtype": "Call"})
	rec("Project__c", "a01000000000001", map[string]string{"Name": "Quarry survey", "Account__c": "001000000000001", "Budget__c": "1500"})
	rec("ContentVersion", "068000000000001", map[string]string{"Title": "survey.txt", "PathOnClient": "survey.txt", "ContentSize": "11", "FirstPublishLocationId": "001000000000001", "IsLatest": "true"})
	rec("ContentVersion", "068000000000002", map[string]string{"Title": "huge.mov", "PathOnClient": "huge.mov", "ContentSize": "999999999", "FirstPublishLocationId": "001000000000001", "IsLatest": "true"})
	return o
}

// sfLabels are the labels an org gives the fields whose label is not their name.
var sfLabels = map[string]string{"ForecastCategory": "Forecast Category", "ForecastCategoryName": "Forecast Category", "Comments": "Internal Comments",
	"SuppliedCompany": "Company", "AccountId": "Account ID", "Product2Id": "Product ID", "Pricebook2Id": "Price Book ID", "PricebookEntryId": "Price Book Entry ID"}

var soql = regexp.MustCompile(`^SELECT (.+?) FROM (\w+)(?: WHERE (.+?))?(?: ORDER BY .*)?$`)

// rows are an object's records a query's WHERE lets through.
func (o *sfOrg) rows(object, where string) []map[string]string {
	var out []map[string]string
	for _, r := range o.records[object] {
		keep := true
		for _, c := range strings.Split(where, " AND ") {
			if after, ok := strings.CutPrefix(c, "SystemModstamp > "); ok {
				t, _ := time.Parse(base.Stamp, after)
				at, _ := time.Parse("2006-01-02T15:04:05.000Z", r["SystemModstamp"])
				keep = keep && at.After(t)
			}
		}
		if keep {
			out = append(out, r)
		}
	}
	return out
}

func (o *sfOrg) serve(f *fake, w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	if p == "/services/oauth2/token" {
		r.ParseForm()
		if o.revoked || r.PostForm.Get("client_id") != "cid" || r.PostForm.Get("client_secret") != "csecret" || r.PostForm.Get("grant_type") != "client_credentials" {
			w.WriteHeader(400)
			writeJSON(w, map[string]string{"error": "invalid_client", "error_description": "invalid client credentials"})
			return
		}
		o.token++
		writeJSON(w, map[string]string{"access_token": fmt.Sprintf("00Dfake!token%d", o.token), "instance_url": f.URL, "token_type": "Bearer"})
		return
	}
	if r.Header.Get("Authorization") != fmt.Sprintf("Bearer 00Dfake!token%d", o.token) || o.expire {
		o.expire = false
		w.WriteHeader(401)
		writeJSON(w, []map[string]string{{"message": "Session expired or invalid", "errorCode": "INVALID_SESSION_ID"}})
		return
	}
	w.Header().Set("Sforce-Limit-Info", "api-usage=25/15000")
	api := "/services/data/v66.0"
	switch {
	case p == api+"/query" || p == api+"/tooling/query" || strings.HasPrefix(p, api+"/query/"):
		q := r.URL.Query().Get("q")
		if strings.HasPrefix(p, api+"/query/") {
			q = "SELECT Id, Name, Email FROM User PAGE2"
		}
		writeJSON(w, o.query(q))
	case p == api+"/sobjects":
		var list []map[string]any
		for name := range o.schema {
			list = append(list, map[string]any{"name": name, "custom": strings.HasSuffix(name, "__c"), "queryable": true, "keyPrefix": o.prefix[name]})
		}
		list = append(list, map[string]any{"name": "User", "queryable": true, "keyPrefix": "005"})
		writeJSON(w, map[string]any{"sobjects": list})
	case strings.HasSuffix(p, "/describe") && strings.HasPrefix(p, api+"/sobjects/") && strings.Count(p, "/") == 6:
		name := strings.Split(p, "/")[5]
		var fields []map[string]any
		for _, fd := range o.schema[name] {
			pick := []map[string]any{}
			for _, v := range fd.values {
				pick = append(pick, map[string]any{"value": v, "active": true})
			}
			refs := []string{}
			if fd.ref != "" {
				refs = strings.Split(fd.ref, ",")
			}
			fields = append(fields, map[string]any{"name": fd.name, "label": cmp.Or(sfLabels[fd.name], fd.name), "type": fd.typ, "custom": strings.HasSuffix(fd.name, "__c"), "nillable": true,
				"createable": true, "referenceTo": refs, "picklistValues": pick})
		}
		label := cmp.Or(map[string]string{"Product2": "Product", "Pricebook2": "Price Book"}[name], name)
		writeJSON(w, map[string]any{"name": name, "label": label, "labelPlural": label + "s", "custom": strings.HasSuffix(name, "__c"), "fields": fields,
			"recordTypeInfos": []map[string]any{{"name": "Master", "active": true, "master": true}}})
	case p == api+"/sobjects/Account/listviews":
		writeJSON(w, map[string]any{"listviews": []map[string]string{{"id": "00B1", "label": "Gold accounts"}}})
	case p == api+"/sobjects/Account/listviews/00B1/describe":
		writeJSON(w, map[string]any{"columns": []map[string]any{{"fieldNameOrPath": "Name"}, {"fieldNameOrPath": "Tier__c"}},
			"whereCondition": map[string]any{"field": "Tier__c", "operator": "equals", "values": []string{"Gold"}}})
	case strings.HasSuffix(p, "/listviews"):
		writeJSON(w, map[string]any{"listviews": []any{}})
	case strings.HasPrefix(p, api+"/analytics/reports/"):
		writeJSON(w, map[string]any{"reportMetadata": map[string]any{"reportType": map[string]string{"type": "Opportunity"}, "groupingsDown": []map[string]string{{"name": "STAGE_NAME"}},
			"detailColumns": []string{"OPPORTUNITY_NAME", "AMOUNT"}}})
	case p == api+"/jobs/query" && r.Method == http.MethodPost:
		var in struct{ Query string }
		json.NewDecoder(r.Body).Decode(&in)
		id := fmt.Sprintf("750%012d", len(o.jobs)+1)
		o.jobs[id] = in.Query
		writeJSON(w, map[string]string{"id": id, "state": "UploadComplete"})
	case strings.HasPrefix(p, api+"/jobs/query/") && !strings.HasSuffix(p, "/results"):
		id := strings.TrimPrefix(p, api+"/jobs/query/")
		if o.polls[id]++; o.polls[id] < 2 {
			writeJSON(w, map[string]string{"id": id, "state": "InProgress"})
			return
		}
		writeJSON(w, map[string]string{"id": id, "state": "JobComplete"})
	case strings.HasSuffix(p, "/results"):
		if o.limited > 0 {
			o.limited--
			w.Header().Set("Retry-After", "30")
			w.WriteHeader(429)
			return
		}
		id := strings.TrimSuffix(strings.TrimPrefix(p, api+"/jobs/query/"), "/results")
		m := soql.FindStringSubmatch(o.jobs[id])
		cols := strings.Split(m[1], ", ")
		rows := o.rows(m[2], m[3])
		from, _ := strconv.Atoi(r.URL.Query().Get("locator"))
		most, _ := strconv.Atoi(r.URL.Query().Get("maxRecords"))
		most = min(most, cmp.Or(o.page, 2))
		end := min(from+most, len(rows))
		var buf bytes.Buffer
		cw := csv.NewWriter(&buf)
		cw.Write(cols)
		for _, row := range rows[from:end] {
			var cells []string
			for _, c := range cols {
				cells = append(cells, row[c])
			}
			cw.Write(cells)
		}
		cw.Flush()
		next := "null"
		if end < len(rows) {
			next = strconv.Itoa(end)
		}
		w.Header().Set("Sforce-Locator", next)
		w.Header().Set("Sforce-NumberOfRecords", strconv.Itoa(end-from))
		w.Header().Set("Content-Type", "text/csv")
		w.Write(buf.Bytes())
	case strings.HasPrefix(p, api+"/sobjects/ContentVersion/") && strings.HasSuffix(p, "/VersionData"):
		w.Write([]byte("survey body"))
	default:
		w.WriteHeader(404)
		writeJSON(w, []map[string]string{{"errorCode": "NOT_FOUND", "message": "The requested resource does not exist"}})
	}
}

func (o *sfOrg) query(q string) map[string]any {
	recs := func(rows ...map[string]any) map[string]any {
		return map[string]any{"totalSize": len(rows), "done": true, "records": rows}
	}
	switch {
	case strings.Contains(q, "FROM Organization"):
		return recs(map[string]any{"Id": "00Dfake000000001", "Name": "Granite Group"})
	case strings.HasSuffix(q, "PAGE2"):
		return recs(map[string]any{"Id": "005000000000002", "Name": "Erin Voss", "Email": "erin@granite.example", "UserType": "Standard", "Profile": map[string]any{"UserLicense": map[string]any{"LicenseDefinitionKey": "SFDC"}}})
	case strings.Contains(q, "FROM User"):
		// Beside its people, an org has users of its own for automations and integrations.
		licence := func(key string) map[string]any {
			return map[string]any{"UserLicense": map[string]any{"LicenseDefinitionKey": key}}
		}
		out := recs(map[string]any{"Id": "005000000000001", "Name": "Ana Ortiz", "Email": "ana@northwind.example", "UserType": "Standard", "Profile": licence("SFDC")},
			map[string]any{"Id": "005000000000008", "Name": "Automated Process", "Email": "autoproc@00dfake.example", "UserType": "AutomatedProcess", "Profile": nil},
			map[string]any{"Id": "005000000000009", "Name": "Integration User", "Email": "integration@example.com", "UserType": "Standard", "Profile": licence("INSIGHTS_INTEGRATION_USER")})
		out["done"], out["nextRecordsUrl"], out["totalSize"] = false, "/services/data/v66.0/query/01gNEXT-2000", 4
		return out
	case strings.HasPrefix(q, "SELECT COUNT() FROM "):
		m := soql.FindStringSubmatch(strings.Replace(q, "COUNT()", "Id", 1))
		return map[string]any{"totalSize": len(o.rows(m[2], m[3])), "done": true, "records": []any{}}
	case strings.Contains(q, "FROM OpportunityStage") && o.stages != nil:
		return recs(o.stages...)
	case strings.Contains(q, "FROM OpportunityStage"):
		return recs(map[string]any{"MasterLabel": "Prospecting", "IsClosed": false, "IsWon": false, "DefaultProbability": 10},
			map[string]any{"MasterLabel": "Closed Won", "IsClosed": true, "IsWon": true, "DefaultProbability": 100})
	case strings.Contains(q, "FROM CaseStatus") && o.statuses != nil:
		return recs(o.statuses...)
	case strings.Contains(q, "FROM CaseStatus"):
		return recs(map[string]any{"MasterLabel": "New", "IsClosed": false}, map[string]any{"MasterLabel": "Closed", "IsClosed": true})
	case strings.Contains(q, "FROM ValidationRule"):
		return recs(map[string]any{"ValidationName": "Amount_required", "Active": true, "ErrorMessage": "An opportunity needs an amount.", "EntityDefinition": map[string]any{"QualifiedApiName": "Opportunity"}})
	case strings.Contains(q, "FROM FlowDefinitionView"):
		// An org lists the flows its packages brought, Salesforce's own among them, and templates, unless the query leaves them out.
		flows := []map[string]any{{"Label": "Big deal alert", "TriggerType": "RecordAfterSave", "TriggerObjectOrEventLabel": "Opportunity", "IsActive": true, "Description": "Mails the VP."}}
		if !strings.Contains(q, "ManageableState = 'unmanaged'") {
			flows = append(flows, map[string]any{"Label": "Route Conversations to Agentforce Service Agents", "IsActive": true})
		}
		if !strings.Contains(q, "IsTemplate = false") {
			flows = append(flows, map[string]any{"Label": "Reset Password", "ProcessType": "AutoLaunchedFlow", "IsActive": true})
		}
		return recs(flows...)
	case strings.Contains(q, "FROM ProcessDefinition"):
		return recs(map[string]any{"Name": "Discount approval", "TableEnumOrId": "Opportunity", "State": "Active"})
	case strings.Contains(q, "FROM Report"):
		return recs(map[string]any{"Id": "00O1", "Name": "Pipeline by stage", "FolderName": "Sales"})
	case strings.Contains(q, "FROM Dashboard"):
		return recs(map[string]any{"Id": "01Z1", "Title": "Sales overview", "FolderName": "Sales"})
	}
	return recs()
}

// pulling is an engine wired to a fake on a clock the test moves.
func pulling(t *testing.T) (*Engine, *time.Time) {
	e := moving(t)
	return e, onClock(e)
}

func TestSalesforceComesAcrossByItsAPI(t *testing.T) {
	e, now := pulling(t)
	org := sfFake()
	f := newFake(t, e, org.serve)
	org.limited = 1
	r := must(e.StartPull(ctx, ana, "salesforce", base.Credentials{Address: f.URL, ClientID: "cid", Secret: "csecret"}))(t)
	if r.Source != "salesforce:00Dfake000000001" || r.Name != "Granite Group" || !r.HasToken {
		t.Fatalf("the run: %+v", r)
	}
	// Cut off mid-object: the next slice carries on at the page it was on.
	drain(t, e)
	org.expire = true
	r = pullAll(t, e, now, r.ID)
	if r.State != "mapping" {
		t.Fatalf("the pull ended %s: %s", r.State, r.Error)
	}
	kinds := map[string]bool{}
	for _, a := range r.Manifest.Automations {
		kinds[a.Kind+":"+a.Name] = true
	}
	for _, want := range []string{"rule:Amount_required", "flow:Big deal alert", "approval:Discount approval", "report:Pipeline by stage", "dashboard:Sales overview", "view:Gold accounts"} {
		if !kinds[want] {
			t.Errorf("To rebuild doesn't name %s: %v", want, kinds)
		}
	}
	if kinds["flow:Route Conversations to Agentforce Service Agents"] || kinds["flow:Reset Password"] {
		t.Errorf("To rebuild names a flow a package brought, or a template: %v", kinds)
	}
	// Salesforce's own users are no one to match; each stock pair of fields fills its field once,
	// the other left to choose instead, so nothing every org has asks a question.
	plan := must(e.ImportMapping(ctx, ana, r.ID))(t)
	var people []string
	for _, u := range plan.Mapping.Users {
		people = append(people, u.Name)
	}
	if !slices.Equal(people, []string{"Ana Ortiz", "Erin Voss"}) {
		t.Errorf("the people to match: %v", people)
	}
	to := map[string]string{}
	for _, om := range plan.Mapping.Objects {
		for _, fm := range om.Fields {
			to[om.Source+"."+fm.Source] = fm.To
		}
	}
	for f, want := range map[string]string{"Opportunity.ForecastCategoryName": "forecast_category", "Opportunity.ForecastCategory": "", "Case.Description": "description",
		"Case.Comments": "", "Case.AccountId": "account_id", "Case.SuppliedCompany": ""} {
		if to[f] != want {
			t.Errorf("%s fills %q, not %q", f, to[f], want)
		}
	}
	ch := moveAll(t, e, now, r.ID, nil)
	if ch.Owners.Of != 2 {
		t.Errorf("the owners to match: %+v", ch.Owners)
	}
	// The file over the limit is listed, not moved: the one thing to look at.
	if ch.Look != 1 || len(ch.Refused) != 1 || ch.Refused[0].ID != "068000000000002" {
		t.Fatalf("the first pull: %s %+v", ch.Line, ch.Refused)
	}
	ch.Look, ch.Refused = 0, nil
	even(t, ch, "the first pull")
	customCame(t, e, r.ID, "Project__c", "Account__c", "Budget__c", 1, true)
	if n := e.countOf(t, `SELECT count(*) FROM external_ref WHERE ref LIKE 'salesforce:00Dfake000000001:Account:%'`); n != 3 {
		t.Errorf("%d accounts came", n)
	}
	// The converted lead is one person with its contact; the comment and the mail are in the case's own conversation, apart.
	if n := e.countOf(t, `SELECT count(*) FROM person WHERE email = 'dana@granite.example'`); n != 1 {
		t.Errorf("Dana is %d people", n)
	}
	if n := e.countOf(t, `SELECT count(*) FROM item i JOIN support_case c ON c.conversation_id = i.conversation_id WHERE (i.kind = 'note' AND i.is_public = 0) OR (i.kind = 'email' AND i.is_public = 1 AND i.direction = 'in')`); n != 2 {
		t.Errorf("the case's conversation holds %d of its comment and its mail, kept apart", n)
	}
	if n := e.countOf(t, `SELECT count(*) FROM file`); n != 1 {
		t.Errorf("%d files came; the small one should, the huge one is listed", n)
	}

	// A second run moves only what changed.
	org.records["Account"][0]["Name"], org.records["Account"][0]["SystemModstamp"] = "Granite Works Group", now.Add(time.Hour).Format("2006-01-02T15:04:05.000Z")
	*now = now.Add(2 * time.Hour)
	again := must(e.PullAgain(ctx, ana, r.ID))(t)
	again = pullAll(t, e, now, again.ID)
	ch = moveAll(t, e, now, again.ID, nil)
	even(t, ch, "what changed")
	if ch.Total != 1 || e.countOf(t, `SELECT count(*) FROM record WHERE name = 'Granite Works Group'`) != 1 {
		t.Errorf("the second pull moved %d: %s", ch.Total, ch.Line)
	}

	// Drafted here, switched off: the list view and the flow.
	m, autos, _, err := e.KeptMapping(ctx, ana, r.ID)
	ok(t, err)
	if m == nil || !slices.ContainsFunc(autos, func(a bundle.Automation) bool {
		return a.Draft != nil && a.Draft.Kind == "view" && len(a.Draft.Filters) == 1
	}) {
		t.Error("the list view's columns and condition didn't ride with it")
	}

	// Finish: the key goes, from the database and the data folder alike.
	must(e.FinishImport(ctx, ana, again.ID))(t)
	noKeyLeft(t, e, "csecret", "00Dfake!token")
	if _, err := e.PullAgain(ctx, ana, again.ID); err == nil {
		t.Error("a finished import pulled again")
	}
}

// The schedule comes every fifteen minutes: one tick carries a pull through each Bulk job's
// few seconds of waiting, never leaving the next step to the next tick.
func TestATickCarriesAPullThrough(t *testing.T) {
	e, _ := pulling(t)
	f := newFake(t, e, sfFake().serve)
	r := must(e.StartPull(ctx, ana, "salesforce", base.Credentials{Address: f.URL, ClientID: "cid", Secret: "csecret"}))(t)
	if _, _, err := e.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if r = must(e.RunOf(ctx, r.ID))(t); r.State != "mapping" {
		t.Fatalf("after a tick the pull is %s at %+v", r.State, r.Pulled)
	}
}

// A slice that can't read its run is tried again, and gives up where it is seen: the job never
// ends while the run waits on it.
func TestAPullNeverStopsSilently(t *testing.T) {
	e, _ := pulling(t)
	f := newFake(t, e, sfFake().serve)
	r := must(e.StartPull(ctx, ana, "salesforce", base.Credentials{Address: f.URL, ClientID: "cid", Secret: "csecret"}))(t)
	gone, cancel := context.WithCancel(ctx)
	cancel()
	j := &base.Job{Kind: "import_pull", About: fmt.Sprint(r.ID), Progress: map[string]int64{}}
	if err := e.PullJob(gone, j); err == nil || j.Done {
		t.Fatalf("a slice that couldn't read its run ended its job: %v", err)
	}
}

// noKeyLeft searches the database's files and every file of the data folder for what was
// pasted, and for any key kept there.
func noKeyLeft(t *testing.T, e *Engine, keys ...string) {
	t.Helper()
	if n := e.countOf(t, `SELECT count(*) FROM connection WHERE token IS NOT NULL`); n != 0 {
		t.Errorf("%d connections still hold a sealed key", n)
	}
	e.DB().Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	var seq int
	var name, file string
	e.DB().QueryRow(`PRAGMA database_list`).Scan(&seq, &name, &file)
	look := func(path string) {
		raw, _ := os.ReadFile(path)
		for _, k := range keys {
			if bytes.Contains(raw, []byte(k)) {
				t.Errorf("%s holds %q", path, k)
			}
		}
	}
	look(file)
	look(file + "-wal")
	filepath.WalkDir(e.Data.Name(), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if strings.HasSuffix(path, ".key") {
			t.Errorf("a key is in the data folder: %s", path)
		}
		look(path)
		return nil
	})
}

// cdn is a host of its own that a system keeps files' bodies on: it refuses any request that
// carries a key, which goes only to the system's own host.
func cdn(t *testing.T, e *Engine) *fake {
	return newFake(t, e, func(f *fake, w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			w.WriteHeader(400)
			return
		}
		w.Write([]byte("a file's body"))
	})
}

// The hosts a pull may call, and a file's body may come from: each system's own, never one
// that only ends like it.
func TestOnlyTheSystemsOwnHosts(t *testing.T) {
	e := start(t)
	for _, c := range []struct {
		vendor, host string
		ok           bool
	}{{"salesforce", "acme.my.salesforce.com", true}, {"salesforce", "acme.my.salesforce.com.evil.example", false}, {"salesforce", "evilmy.salesforce.com", false},
		{"hubspot", "api.hubapi.com", true}, {"hubspot", "api.hubapi.com.evil.example", false}, {"zendesk", "acme.zendesk.com", true}, {"zendesk", "a.b.zendesk.com", false},
		{"zendesk-files", "acme.zdusercontent.com", true}, {"zendesk-files", "evil.example.com", false}, {"zendesk-files", "zdusercontent.com.evil.example", false},
		{"hubspot-files", "f.hubspotusercontent-na1.net", true}, {"hubspot-files", "hubspotusercontent-na1.net.evil.example", false}} {
		if e.VendorHost(c.vendor, c.host) != c.ok {
			t.Errorf("%s %s: %v", c.vendor, c.host, !c.ok)
		}
	}
}

// customCame proves a custom object and a custom field a pull brought are whole here: a
// report groups the object's records by the field and sums what they hold, and a flow that
// asks of the field is accepted.
func customCame(t *testing.T, e *Engine, run int64, object, field, sum string, records int64, customObject bool) {
	t.Helper()
	m, _, _, err := e.KeptMapping(ctx, ana, run)
	ok(t, err)
	var to, by, money string
	for _, om := range m.Objects {
		if om.Source == object {
			to = om.To
			for _, fm := range om.Fields {
				switch fm.Source {
				case field:
					by = fm.To
				case sum:
					money = fm.To
				}
			}
		}
	}
	o := e.Catalog().ByName[to]
	if o == nil || o.Custom != customObject || o.Field(by) == nil || !o.Field(by).Custom {
		t.Fatalf("%s.%s didn't become a custom object and field here: %q.%q", object, field, to, by)
	}
	def := base.Report{Object: to, Rows: []base.By{{Field: by}}, Values: []base.Measure{{Fn: "count"}}}
	if money != "" {
		def.Values = append(def.Values, base.Measure{Fn: "sum", Field: money})
	}
	a, err := e.Report(ctx, ana, def)
	if err != nil || a.Count != records {
		t.Errorf("a report of %s by %s: %v, %d of %d records", to, by, err, a.Count, records)
	}
	_, err = e.SaveFlow(ctx, ana, base.FlowSpec{Name: "When " + object + " changes", Object: to, Trigger: "changed", Criteria: fmt.Sprintf("NOT(ISBLANK(%s))", o.Field(by).Name),
		Steps: []base.Step{{Do: "tell", Owner: true, Message: "It changed."}}})
	if err != nil {
		t.Errorf("a flow on %s.%s: %v", to, by, err)
	}
}
