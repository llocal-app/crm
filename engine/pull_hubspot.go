package engine

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/bundle"
)

// hubspot pulls an account by its CRM API, with a service key or a legacy private app's token
// (docs/MOVING.md). Each object is listed a hundred at a time by its cursor, with its associations,
// which become lookups; a pull of what changed searches by the time each was last changed.
type hubspot struct{}

const hsVersion = "2026-09"

// hubspotAPI is where HubSpot answers: a test points it at its own.
var hubspotAPI = "https://api.hubapi.com"

// hsObjects are what is moved, in order, with what each is here when it isn't a record.
var hsObjects = []struct{ name, becomes, kind string }{{"companies", "", ""}, {"contacts", "", ""}, {"deals", "", ""}, {"tickets", "", ""}, {"products", "", ""},
	{"line_items", "", ""}, {"quotes", "", ""}, {"tasks", "", ""}, {"notes", "activity", "note"}, {"calls", "activity", "call"}, {"emails", "activity", "email"},
	{"meetings", "activity", "meeting"}}

// hsLinks are the associations read with each object, and the lookup each becomes.
var hsLinks = map[string][]string{"contacts": {"companies"}, "deals": {"companies", "contacts"}, "tickets": {"companies", "contacts"},
	"line_items": {"deals", "products"}, "quotes": {"deals"}, "tasks": {"contacts", "companies", "deals", "tickets"},
	"notes": {"contacts", "companies", "deals", "tickets"}, "calls": {"contacts", "companies", "deals", "tickets"},
	"emails": {"contacts", "companies", "deals", "tickets"}, "meetings": {"contacts", "companies", "deals", "tickets"}}

// hsMade are the fields the pull makes of an activity's own: what it is, to whom, when, and its words.
var hsMade = []string{"Kind", "Public", "Direction", "Date", "Subject", "Body", "Duration", "Outcome"}

var hsLinkNames = map[string]string{"companies": "Account", "contacts": "Contact", "deals": "Opportunity", "tickets": "Case", "products": "Product"}

var hsTypes = map[string]string{"string": "text", "number": "number", "date": "date", "datetime": "datetime", "bool": "checkbox", "enumeration": "picklist", "phone_number": "phone"}

func (hubspot) Base(c base.Credentials) (string, error) {
	if c.Token == "" {
		return "", base.Refuse(400, "Paste the service key, or the legacy app’s access token.")
	}
	return hubspotAPI, nil
}

func (hubspot) Authorise(_ context.Context, p *base.Pulling, req *http.Request) error {
	req.Header.Set("Authorization", "Bearer "+p.Credentials.Token)
	return nil
}

func (hubspot) Who(ctx context.Context, p *base.Pulling) (string, string, error) {
	var a struct {
		Portal json.Number `json:"portalId"`
		Domain string      `json:"uiDomain"`
	}
	if err := p.Get(ctx, "/account-info/"+hsVersion+"/details", &a); err != nil {
		return "", "", err
	}
	if a.Portal == "" {
		return "", "", base.Refuse(400, "HubSpot didn’t say which account this is.")
	}
	return a.Portal.String(), "portal " + a.Portal.String(), nil
}

type hsProperty struct {
	Name    string `json:"name"`
	Label   string `json:"label"`
	Type    string `json:"type"`
	Field   string `json:"fieldType"`
	Defined bool   `json:"hubspotDefined"`
	Options []struct {
		Label string `json:"label"`
		Value string `json:"value"`
	} `json:"options"`
}

func (h hubspot) properties(ctx context.Context, p *base.Pulling, object string) ([]hsProperty, error) {
	var props struct {
		Results []hsProperty `json:"results"`
	}
	err := p.Get(ctx, "/crm/properties/"+hsVersion+"/"+object, &props)
	return props.Results, err
}

func (h hubspot) Describe(ctx context.Context, p *base.Pulling) error {
	for after := ""; ; {
		var owners struct {
			Results []struct {
				ID    string `json:"id"`
				Email string `json:"email"`
				First string `json:"firstName"`
				Last  string `json:"lastName"`
			} `json:"results"`
			Paging struct {
				Next struct {
					After string `json:"after"`
				} `json:"next"`
			} `json:"paging"`
		}
		address := "/crm/owners/" + hsVersion + "?limit=100"
		if after != "" {
			address += "&after=" + url.QueryEscape(after)
		}
		if err := p.Get(ctx, address, &owners); err != nil {
			return err
		}
		for _, o := range owners.Results {
			p.Manifest.Users = append(p.Manifest.Users, bundle.User{ID: o.ID, Name: strings.TrimSpace(o.First + " " + o.Last), Email: o.Email})
		}
		if after = owners.Paging.Next.After; after == "" {
			break
		}
	}
	var a struct {
		Currency string `json:"companyCurrency"`
	}
	if err := p.Get(ctx, "/account-info/"+hsVersion+"/details", &a); err != nil {
		return err
	}
	p.Manifest.Currency = a.Currency
	objects := slices.Clone(hsObjects)
	var schemas struct {
		Results []struct {
			ID      string `json:"objectTypeId"`
			Name    string `json:"name"`
			Primary string `json:"primaryDisplayProperty"`
			Labels  struct {
				Singular string `json:"singular"`
				Plural   string `json:"plural"`
			} `json:"labels"`
		} `json:"results"`
	}
	if err := base.Optional(p.Get(ctx, "/crm-object-schemas/"+hsVersion+"/schemas", &schemas)); err != nil {
		return err
	}
	labels, primary := map[string][2]string{}, map[string]string{}
	for _, s := range schemas.Results {
		if s.ID != "" && !strings.ContainsAny(s.ID, "/?#") {
			objects = append(objects, struct{ name, becomes, kind string }{s.ID, "", ""})
			labels[s.ID] = [2]string{s.Labels.Singular, s.Labels.Plural}
			primary[s.ID] = s.Primary
		}
	}
	for _, ob := range objects {
		props, err := h.properties(ctx, p, ob.name)
		o := bundle.Object{Name: ob.name, Label: cmp.Or(labels[ob.name][0], base.PlainName(base.Singular(ob.name))), Plural: cmp.Or(labels[ob.name][1], base.PlainName(ob.name)), Becomes: ob.becomes, Custom: labels[ob.name][0] != ""}
		if base.Optional(err) != nil {
			return err
		} else if err != nil {
			// Named all the same, so what didn't come is said, and why.
			if o.Custom {
				continue
			}
			o.NotRead = "The key may not read them: add their read scope to the key at HubSpot, then Pull what changed."
			p.Object(o)
			continue
		}
		if ob.name == "contacts" {
			o.Becomes = "contact"
		}
		for _, pr := range props {
			if pr.Name == "hubspot_owner_id" || pr.Name == "hs_object_id" || pr.Name == "createdate" || pr.Name == "hs_createdate" || pr.Name == "lastmodifieddate" || pr.Name == "hs_lastmodifieddate" {
				continue
			}
			f := bundle.Field{Name: pr.Name, Label: pr.Label, Type: cmp.Or(hsTypes[pr.Type], "text"), Custom: !pr.Defined}
			if pr.Field == "checkbox" && pr.Type == "enumeration" {
				f.Type = "multi_picklist"
			}
			if pr.Field == "textarea" || pr.Field == "html" {
				f.Type = "long_text"
			}
			if pr.Name == "dealstage" || pr.Name == "hs_pipeline_stage" {
				f.Type = "stage"
			}
			if pr.Name == "amount" || pr.Name == "price" || pr.Name == "hs_quote_amount" {
				f.Type = "currency"
			}
			for _, opt := range pr.Options {
				f.Values = append(f.Values, opt.Label)
			}
			if f.Type == "stage" {
				f.Values = nil
			}
			o.Fields = append(o.Fields, f)
		}
		if primary[ob.name] != "" {
			o.Fields = append(o.Fields, bundle.Field{Name: "Name", Label: "Name", Type: "text"})
		}
		for _, to := range hsLinks[ob.name] {
			if ob.name != "tasks" {
				o.Fields = append(o.Fields, bundle.Field{Name: hsLinkNames[to], Label: hsLinkNames[to], Type: "lookup", Lookup: to})
			}
		}
		if ob.name == "tasks" {
			// A task is to someone (Who) about something (What), as a task is here.
			o.Fields = append(o.Fields, bundle.Field{Name: "Who", Label: "Name", Type: "lookup", Lookup: "*"}, bundle.Field{Name: "What", Label: "Related To", Type: "lookup", Lookup: "*"})
		}
		if ob.becomes == "activity" {
			o.Fields = append(o.Fields, bundle.Field{Name: "Kind", Type: "picklist"}, bundle.Field{Name: "Public", Label: "Public", Type: "checkbox"},
				bundle.Field{Name: "Direction", Type: "picklist"}, bundle.Field{Name: "Date", Type: "datetime"}, bundle.Field{Name: "Subject", Type: "text"},
				bundle.Field{Name: "Body", Type: "long_text"}, bundle.Field{Name: "Duration", Type: "number"}, bundle.Field{Name: "Outcome", Type: "text"})
		}
		var total *int64
		if ob.name != "contacts" {
			n, err := h.total(ctx, p, ob.name)
			if err != nil {
				return err
			}
			total = base.Counted(n)
		}
		p.Object(o)
		p.Step(ob.name, total)
		if ob.name == "contacts" {
			lead := o
			lead.Name, lead.Label, lead.Plural, lead.Becomes = "leads", "Lead", "Contacts before Opportunity", "lead"
			p.Object(lead)
			p.Step("leads", nil)
		}
		if ob.name == "deals" {
			// A deal's contacts are its contact roles here.
			p.Object(bundle.Object{Name: "deal_contacts", Label: "Deal contact", Plural: "Deal contacts", Becomes: "opportunity_contact_role", Fields: []bundle.Field{
				{Name: "Opportunity", Label: "Opportunity", Type: "lookup", Lookup: "deals"}, {Name: "Contact", Label: "Contact", Type: "lookup", Lookup: "contacts"}}})
			p.Step("deal_contacts", nil)
		}
	}
	p.Object(bundle.Object{Name: "files", Label: "File", Plural: "Files", Becomes: "file", Fields: []bundle.Field{{Name: "name", Label: "Name", Type: "text"},
		{Name: "Account", Type: "lookup", Lookup: "companies"}, {Name: "Contact", Type: "lookup", Lookup: "contacts"}, {Name: "Opportunity", Type: "lookup", Lookup: "deals"}, {Name: "Case", Type: "lookup", Lookup: "tickets"}}})
	p.Step("files", nil)
	for _, kind := range []string{"deals", "tickets"} {
		var pipes struct {
			Results []struct {
				Label  string `json:"label"`
				Stages []struct {
					Label string `json:"label"`
					Meta  struct {
						Probability json.Number `json:"probability"`
						Closed      string      `json:"isClosed"`
						State       string      `json:"ticketState"`
					} `json:"metadata"`
				} `json:"stages"`
			} `json:"results"`
		}
		if err := base.Optional(p.Get(ctx, "/crm/pipelines/"+hsVersion+"/"+kind, &pipes)); err != nil {
			return err
		}
		for _, pl := range pipes.Results {
			bp := bundle.Pipeline{Object: kind, Field: map[string]string{"deals": "dealstage", "tickets": "hs_pipeline_stage"}[kind], Name: pl.Label}
			for _, st := range pl.Stages {
				s := bundle.Stage{Name: st.Label, Category: "open"}
				if kind == "deals" {
					pr, _ := st.Meta.Probability.Float64()
					switch {
					case st.Meta.Closed == "true" && pr >= 1:
						s.Category = "won"
					case st.Meta.Closed == "true":
						s.Category = "lost"
					}
					s.Probability = base.Counted(int64(pr*100 + 0.5))
				} else if st.Meta.State == "CLOSED" {
					s.Category = "won"
				}
				bp.Stages = append(bp.Stages, s)
			}
			p.Manifest.Pipelines = append(p.Manifest.Pipelines, bp)
		}
	}
	var lists struct {
		Lists []struct {
			Name string `json:"name"`
			Type string `json:"processingType"`
		} `json:"lists"`
	}
	if _, body, err := p.Call(ctx, http.MethodPost, "/crm/lists/"+hsVersion+"/search", []byte(`{"count":500}`), "application/json", 8<<20); base.Optional(err) != nil {
		return err
	} else if err == nil && p.Decode(body, &lists) == nil {
		for _, l := range lists.Lists {
			p.Automation(bundle.Automation{Name: l.Name, Kind: "view", Active: true, Does: map[string]string{"DYNAMIC": "A list that keeps itself up to date by its rules.", "MANUAL": "A list people add to by hand.", "SNAPSHOT": "A list made once by its rules."}[l.Type]})
		}
	}
	return nil
}

// total is how many of an object there are, or changed since, by a search of one.
func (h hubspot) total(ctx context.Context, p *base.Pulling, object string) (int64, error) {
	_, body, err := p.Call(ctx, http.MethodPost, "/crm/objects/"+hsVersion+"/"+object+"/search", h.search(p, object, sinceMilli(p), "", 1), "application/json", 1<<20)
	if base.Optional(err) != nil {
		return 0, err
	} else if err != nil {
		return 0, nil
	}
	var r struct {
		Total int64 `json:"total"`
	}
	return r.Total, p.Decode(body, &r)
}

// hsSearchMost is the most results one search reaches: past it, a new search begins from the
// last time reached, which is how a change larger than that is split by date.
const hsSearchMost = 10000

func hsChanged(object string) string {
	if object == "contacts" {
		return "lastmodifieddate"
	}
	return "hs_lastmodifieddate"
}

// search asks for an object's records changed from a time (milliseconds), oldest change first.
func (hubspot) search(p *base.Pulling, object string, from int64, after string, limit int) []byte {
	q := map[string]any{"limit": limit, "sorts": []map[string]string{{"propertyName": hsChanged(object), "direction": "ASCENDING"}}}
	if after != "" {
		q["after"] = after
	}
	if p.Since != "" {
		q["filterGroups"] = []any{map[string]any{"filters": []any{map[string]any{"propertyName": hsChanged(object), "operator": "GTE", "value": from}}}}
	}
	raw, _ := json.Marshal(q)
	return raw
}

func sinceMilli(p *base.Pulling) int64 {
	at, _ := time.Parse(base.Stamp, p.Since)
	return at.UnixMilli()
}

type hsResult struct {
	ID           string         `json:"id"`
	Properties   map[string]any `json:"properties"`
	CreatedAt    string         `json:"createdAt"`
	UpdatedAt    string         `json:"updatedAt"`
	Associations map[string]struct {
		Results []struct {
			ID string `json:"id"`
		} `json:"results"`
	} `json:"associations"`
}

type hsPage struct {
	Results []hsResult `json:"results"`
	Paging  struct {
		Next struct {
			After string `json:"after"`
		} `json:"next"`
	} `json:"paging"`
}

func (h hubspot) Page(ctx context.Context, p *base.Pulling, object, at string) ([]bundle.Line, string, bool, error) {
	if object == "leads" || object == "files" || object == "deal_contacts" {
		return nil, "", true, nil
	}
	so := base.SourceObject(p.Manifest, object)
	var props []string
	for _, f := range so.Fields {
		if f.Type != "lookup" && !slices.Contains(hsMade, f.Name) {
			props = append(props, f.Name)
		}
	}
	props = append(props, "hubspot_owner_id", "hs_timestamp", "hs_note_body", "hs_call_body", "hs_email_text", "hs_email_html", "hs_meeting_body", "hs_call_direction",
		"hs_email_direction", "hs_call_duration", "hs_attachment_ids", "hs_email_subject", "hs_call_title", "hs_meeting_title", "hs_call_disposition", "hs_meeting_outcome")
	types := map[string]string{}
	for _, f := range so.Fields {
		types[f.Name] = f.Type
	}
	var pg hsPage
	from, after := sinceMilli(p), ""
	if p.Since != "" {
		if f, a, ok := strings.Cut(at, "|"); ok {
			from, _ = strconv.ParseInt(f, 10, 64)
			after = a
		}
		q := map[string]any{}
		json.Unmarshal(h.search(p, object, from, after, 100), &q)
		q["properties"] = []string{hsChanged(object)}
		raw, _ := json.Marshal(q)
		_, body, err := p.Call(ctx, http.MethodPost, "/crm/objects/"+hsVersion+"/"+object+"/search", raw, "application/json", 32<<20)
		if err != nil {
			return nil, at, false, err
		}
		if err := p.Decode(body, &pg); err != nil {
			return nil, at, false, err
		}
		p.Pause = max(p.Pause, 250*time.Millisecond)
	} else {
		address := "/crm/objects/" + hsVersion + "/" + object + "?limit=100"
		if links := hsLinks[object]; len(links) > 0 {
			address += "&associations=" + strings.Join(links, ",")
		}
		if at != "" {
			address += "&after=" + url.QueryEscape(at)
		}
		if err := p.Get(ctx, address, &pg); err != nil {
			return nil, at, false, err
		}
	}
	var last string
	if n := len(pg.Results); n > 0 {
		last = base.TextOf(pg.Results[n-1].Properties[hsChanged(object)])
	}
	if err := h.read(ctx, p, object, props, &pg); err != nil {
		return nil, at, false, err
	}
	if err := h.lookups(ctx, p); err != nil {
		return nil, at, false, err
	}
	if err := h.labels(ctx, p, object); err != nil {
		return nil, at, false, err
	}
	// Search answers no associations: what changed has its links asked for in a batch.
	if p.Since != "" && len(pg.Results) > 0 {
		if err := h.links(ctx, p, object, &pg); err != nil {
			return nil, at, false, err
		}
	}
	var out []bundle.Line
	for _, r := range pg.Results {
		l := bundle.Line{ID: r.ID, Fields: map[string]any{}, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
		for k, v := range r.Properties {
			if v == nil || v == "" {
				continue
			}
			switch k {
			case "hubspot_owner_id":
				l.Owner = base.TextOf(v)
			case "hs_object_id", "createdate", "hs_createdate", "lastmodifieddate", "hs_lastmodifieddate":
			case "dealstage", "hs_pipeline_stage":
				l.Fields[k] = cmp.Or(p.Keys["stage:"+base.TextOf(v)], base.TextOf(v))
			default:
				l.Fields[k] = v
				if types[k] == "picklist" || types[k] == "multi_picklist" {
					l.Fields[k] = h.label(p, object, k, base.TextOf(v))
				} else if p.Keys["html:"+object+"."+k] != "" {
					l.Fields[k] = htmlText(base.TextOf(v))
				}
			}
		}
		if primary := p.Keys["primary:"+object]; primary != "" {
			l.Fields["Name"] = l.Fields[primary]
		}
		// A company with no name (HubSpot makes one of a new contact's address) is shown there by its domain.
		if object == "companies" && l.Fields["name"] == nil {
			l.Fields["name"] = l.Fields["domain"]
		}
		for to, a := range r.Associations {
			if name := hsLinkNames[to]; name != "" && len(a.Results) > 0 {
				id := a.Results[0].ID
				// An activity or a task on someone who became a lead is on the lead.
				if to == "contacts" && (hsKind(object) != "" || object == "tasks") {
					var err error
					if id, err = h.person(ctx, p, id); err != nil {
						return nil, at, false, err
					}
				}
				l.Refs = refs(l.Refs, name, id)
			}
		}
		if object == "tasks" {
			who, what := l.Refs["Contact"], cmp.Or(prefixed("deals", l.Refs["Opportunity"]), prefixed("tickets", l.Refs["Case"]), prefixed("companies", l.Refs["Account"]))
			l.Refs = nil
			if who != "" {
				l.Refs = refs(l.Refs, "Who", prefixed("contacts", who))
			}
			if what != "" {
				l.Refs = refs(l.Refs, "What", what)
			}
		}
		if ob := hsKind(object); ob != "" {
			raw := func(name string) string { return base.TextOf(r.Properties[name]) }
			l.Fields["Kind"], l.Fields["Public"] = ob, map[bool]string{true: "true", false: "false"}[ob == "email"]
			l.Fields["Date"] = l.Fields["hs_timestamp"]
			l.Fields["Subject"] = cmp.Or(raw("hs_email_subject"), raw("hs_call_title"), raw("hs_meeting_title"))
			// Notes, calls and meetings are written formatted there, and a mail may be only so.
			l.Fields["Body"] = htmlText(cmp.Or(raw("hs_note_body"), raw("hs_call_body"), raw("hs_email_text"), raw("hs_email_html"), raw("hs_meeting_body")))
			l.Fields["Outcome"] = cmp.Or(base.TextOf(l.Fields["hs_call_disposition"]), base.TextOf(l.Fields["hs_meeting_outcome"]))
			dir := strings.ToUpper(cmp.Or(raw("hs_call_direction"), raw("hs_email_direction")))
			if strings.Contains(dir, "INBOUND") || strings.HasPrefix(dir, "INCOMING") {
				l.Fields["Direction"] = "in"
			} else if dir != "" {
				l.Fields["Direction"] = "out"
			}
			if ms := base.WholeNum(r.Properties["hs_call_duration"]); ms > 0 {
				l.Fields["Duration"] = ms / 1000
			}
		}
		if ids := base.TextOf(l.Fields["hs_attachment_ids"]); ids != "" {
			delete(l.Fields, "hs_attachment_ids")
			if err := h.files(ctx, p, l, ids); err != nil {
				return nil, at, false, err
			}
		}
		if object == "contacts" && h.lead(p, base.TextOf(r.Properties["lifecyclestage"])) {
			p.Beside("leads", l)
			continue
		}
		if object == "deals" {
			for _, c := range r.Associations["contacts"].Results {
				who, err := h.person(ctx, p, c.ID)
				if err != nil {
					return nil, at, false, err
				}
				p.Beside("deal_contacts", bundle.Line{ID: r.ID + "-" + c.ID, Fields: map[string]any{}, Refs: map[string]string{"Opportunity": r.ID, "Contact": who}})
			}
		}
		out = append(out, l)
	}
	next := pg.Paging.Next.After
	if p.Since == "" || next == "" {
		return out, next, next == "", nil
	}
	if n, _ := strconv.Atoi(next); n+100 <= hsSearchMost {
		return out, fmt.Sprintf("%d|%s", from, next), false, nil
	}
	t, err := time.Parse(time.RFC3339, last)
	if err != nil || t.UnixMilli() <= from {
		return nil, at, false, base.Refuse(400, "HubSpot changed more than %d %s at one moment, more than its search can reach.", hsSearchMost, object)
	}
	return out, fmt.Sprintf("%d|", t.UnixMilli()), false, nil
}

func hsKind(object string) string {
	for _, o := range hsObjects {
		if o.name == object {
			return o.kind
		}
	}
	return ""
}

// lookups reads, once a slice, the names of the stages and the order of the lifecycle stages.
func (h hubspot) lookups(ctx context.Context, p *base.Pulling) error {
	if p.Keys != nil {
		return nil
	}
	p.Keys = map[string]string{}
	for _, kind := range []string{"deals", "tickets"} {
		var pipes struct {
			Results []struct {
				Stages []struct {
					ID    string `json:"id"`
					Label string `json:"label"`
				} `json:"stages"`
			} `json:"results"`
		}
		if err := base.Optional(p.Get(ctx, "/crm/pipelines/"+hsVersion+"/"+kind, &pipes)); err != nil {
			return err
		}
		for _, pl := range pipes.Results {
			for _, st := range pl.Stages {
				p.Keys["stage:"+st.ID] = st.Label
			}
		}
	}
	var schemas struct {
		Results []struct {
			ID      string `json:"objectTypeId"`
			Primary string `json:"primaryDisplayProperty"`
		} `json:"results"`
	}
	if err := base.Optional(p.Get(ctx, "/crm-object-schemas/"+hsVersion+"/schemas", &schemas)); err != nil {
		return err
	}
	for _, s := range schemas.Results {
		p.Keys["primary:"+s.ID] = s.Primary
	}
	props, err := h.properties(ctx, p, "contacts")
	if err != nil {
		return err
	}
	for _, pr := range props {
		if pr.Name != "lifecyclestage" {
			continue
		}
		// Before Opportunity is a lead; Opportunity and after, a contact. Other, as it says, isn't a lead.
		lead := true
		for _, o := range pr.Options {
			if strings.EqualFold(o.Label, "Opportunity") {
				lead = false
			}
			if lead && !strings.EqualFold(o.Label, "Other") {
				p.Keys["lead:"+o.Value] = "1"
			}
		}
	}
	return nil
}

func (hubspot) lead(p *base.Pulling, stage string) bool {
	return stage != "" && p.Keys["lead:"+stage] != ""
}

// person names a contact there by what it became here: "leads:<id>" for one that is a lead,
// staged so by this pull (contacts come before what points at them) or moved so before.
func (hubspot) person(ctx context.Context, p *base.Pulling, id string) (string, error) {
	var lead bool
	err := p.Staged.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM import_row WHERE source_object = 'leads' AND source_id = ?)`, id).Scan(&lead)
	if err == nil && !lead && p.Since != "" {
		lead, err = p.Known(ctx, "leads", id)
	}
	if lead {
		return "leads:" + id, err
	}
	return id, err
}

// prefixed names a record by its object there, for a link that may point at more than one kind.
func prefixed(object, id string) string {
	if id == "" || strings.Contains(id, ":") {
		return id
	}
	return object + ":" + id
}

// labels reads, once a slice, what each of an object's choices is called (a record there holds a
// choice's own value, "COMPUTER_SOFTWARE", and people see its label, "Computer Software"), and
// which of its properties are formatted text, which comes here as plain.
func (h hubspot) labels(ctx context.Context, p *base.Pulling, object string) error {
	if p.Keys["labels:"+object] != "" {
		return nil
	}
	props, err := h.properties(ctx, p, object)
	if err != nil {
		return err
	}
	for _, pr := range props {
		for _, o := range pr.Options {
			p.Keys["label:"+object+"."+pr.Name+"."+o.Value] = o.Label
		}
		if pr.Field == "html" {
			p.Keys["html:"+object+"."+pr.Name] = "1"
		}
	}
	p.Keys["labels:"+object] = "1"
	return nil
}

// label is a choice's label, or each of several choices', as people see them there.
func (hubspot) label(p *base.Pulling, object, property, value string) string {
	var out []string
	for _, v := range strings.Split(value, ";") {
		out = append(out, cmp.Or(p.Keys["label:"+object+"."+property+"."+v], v))
	}
	return strings.Join(out, ";")
}

// read fills a page's records with every property, asked for in a batch read's body: a list's
// address holds only so many names (HubSpot refused 25 KB of them with 414; a large account's
// contacts have more). A record the batch no longer finds was removed meanwhile, and is left out.
func (hubspot) read(ctx context.Context, p *base.Pulling, object string, props []string, pg *hsPage) error {
	if len(pg.Results) == 0 {
		return nil
	}
	var ids []map[string]string
	for _, r := range pg.Results {
		ids = append(ids, map[string]string{"id": r.ID})
	}
	body, _ := json.Marshal(map[string]any{"inputs": ids, "properties": props, "propertiesWithHistory": []string{}})
	_, raw, err := p.Call(ctx, http.MethodPost, "/crm/objects/"+hsVersion+"/"+object+"/batch/read", body, "application/json", 32<<20)
	if err != nil {
		return err
	}
	var got hsPage
	if err := p.Decode(raw, &got); err != nil {
		return err
	}
	found := map[string]map[string]any{}
	for _, r := range got.Results {
		found[r.ID] = r.Properties
	}
	pg.Results = slices.DeleteFunc(pg.Results, func(r hsResult) bool { return found[r.ID] == nil })
	for i := range pg.Results {
		pg.Results[i].Properties = found[pg.Results[i].ID]
	}
	return nil
}

// links fills a page's associations from the associations API, a batch for each kind linked.
func (hubspot) links(ctx context.Context, p *base.Pulling, object string, pg *hsPage) error {
	var ids []map[string]string
	at := map[string]int{}
	for i, r := range pg.Results {
		ids = append(ids, map[string]string{"id": r.ID})
		at[r.ID] = i
	}
	body, _ := json.Marshal(map[string]any{"inputs": ids})
	for _, to := range hsLinks[object] {
		_, raw, err := p.Call(ctx, http.MethodPost, "/crm/associations/"+hsVersion+"/"+object+"/"+to+"/batch/read", body, "application/json", 8<<20)
		if err := base.Optional(err); err != nil {
			return err
		} else if raw == nil {
			continue
		}
		var a struct {
			Results []struct {
				From struct {
					ID string `json:"id"`
				} `json:"from"`
				To []struct {
					ID json.Number `json:"toObjectId"`
				} `json:"to"`
			} `json:"results"`
		}
		if err := p.Decode(raw, &a); err != nil {
			return err
		}
		for _, r := range a.Results {
			i, ok := at[r.From.ID]
			if !ok || len(r.To) == 0 {
				continue
			}
			res := &pg.Results[i]
			if res.Associations == nil {
				res.Associations = map[string]struct {
					Results []struct {
						ID string `json:"id"`
					} `json:"results"`
				}{}
			}
			list := res.Associations[to]
			for _, x := range r.To {
				list.Results = append(list.Results, struct {
					ID string `json:"id"`
				}{x.ID.String()})
			}
			res.Associations[to] = list
		}
	}
	return nil
}

// files fetches what is attached to a note or a mail, each a file on the records it was on.
func (hubspot) files(ctx context.Context, p *base.Pulling, l bundle.Line, ids string) error {
	for _, id := range strings.Split(ids, ";") {
		if id = strings.TrimSpace(id); id == "" || strings.ContainsAny(id, "/?#.") {
			continue
		}
		var f struct {
			Name      string      `json:"name"`
			Extension string      `json:"extension"`
			Size      json.Number `json:"size"`
		}
		if err := p.Get(ctx, "/files/v3/files/"+id, &f); base.Optional(err) != nil {
			return err
		} else if err != nil {
			continue
		}
		var signed struct {
			URL string `json:"url"`
		}
		if err := p.Get(ctx, "/files/v3/files/"+id+"/signed-url", &signed); err != nil {
			return err
		}
		name := f.Name
		if f.Extension != "" && !strings.HasSuffix(name, "."+f.Extension) {
			name += "." + f.Extension
		}
		fl := bundle.Line{ID: id, Fields: map[string]any{"name": name}, Refs: map[string]string{}}
		for k, v := range l.Refs {
			fl.Refs[k] = v
		}
		size, _ := f.Size.Int64()
		if err := p.Attach(ctx, &fl, signed.URL, size); err != nil {
			return err
		}
		p.Beside("files", fl)
	}
	return nil
}
