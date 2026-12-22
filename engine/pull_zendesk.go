package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/bundle"
)

// zendesk pulls an account by its incremental exports, as an OAuth client's admin by the
// client credentials grant, or with an API token made before they were retired (docs/MOVING.md).
// Organizations become accounts, end users contacts, tickets cases with their comments in the
// case's own conversation, public ones as replies and internal ones as notes.
type zendesk struct{}

// zdSpacing is how far apart incremental calls are kept: Zendesk allows ten a minute.
const zdSpacing = 6 * time.Second

func (zendesk) Base(c base.Credentials) (string, error) {
	sub := strings.ToLower(strings.TrimSpace(c.Address))
	sub = strings.TrimPrefix(strings.TrimPrefix(sub, "https://"), "http://")
	sub, _, _ = strings.Cut(sub, "/")
	if sub != "" && !strings.Contains(sub, ".") {
		sub += ".zendesk.com"
	}
	switch {
	case sub == "":
		return "", &base.Error{Status: 400, Fields: []base.FieldError{{Field: "address", Text: "Paste the Zendesk address, like acme.zendesk.com."}}}
	case c.Token != "" && c.Email == "", c.Token == "" && (c.ClientID == "" || c.Secret == ""):
		return "", base.Refuse(400, "Paste the OAuth client’s identifier and secret, or an API token with its admin’s email.")
	}
	return "https://" + sub, nil
}

func (zendesk) Authorise(ctx context.Context, p *base.Pulling, req *http.Request) error {
	if p.Credentials.Token != "" {
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(p.Credentials.Email+"/token:"+p.Credentials.Token)))
		return nil
	}
	if p.Token == "" {
		var t struct {
			Token string `json:"access_token"`
		}
		if err := p.Grant(ctx, "/oauth/tokens", url.Values{"grant_type": {"client_credentials"}, "client_id": {p.Credentials.ClientID}, "client_secret": {p.Credentials.Secret}, "scope": {"read"}}, &t); err != nil {
			return err
		}
		if t.Token == "" {
			return base.Refuse(400, "Zendesk gave no token. Check the OAuth client may use the client credentials grant.")
		}
		p.Token = t.Token
	}
	req.Header.Set("Authorization", "Bearer "+p.Token)
	return nil
}

func (zendesk) Who(ctx context.Context, p *base.Pulling) (string, string, error) {
	var me struct {
		User struct {
			ID   json.Number `json:"id"`
			Role string      `json:"role"`
		} `json:"user"`
	}
	if err := p.Get(ctx, "/api/v2/users/me.json", &me); err != nil {
		return "", "", err
	}
	if me.User.ID == "" || me.User.ID == "0" {
		return "", "", base.Refuse(400, "Zendesk didn’t say who the key is. Check the address and the key.")
	}
	if me.User.Role != "admin" {
		return "", "", base.Refuse(400, "The key is an agent’s: an admin’s reads everything to move. Make it as an admin.")
	}
	sub, _, _ := strings.Cut(p.Host, ".")
	return sub, sub + ".zendesk.com", nil
}

// list reads every page of a Zendesk list by its cursor, following links.next on its own host.
func (zendesk) list(ctx context.Context, p *base.Pulling, address, key string, each func(row map[string]any) error) error {
	for pages := 0; address != "" && pages < 500; pages++ {
		var raw map[string]json.RawMessage
		if err := p.Get(ctx, address, &raw); err != nil {
			return err
		}
		var rows []map[string]any
		if r, ok := raw[key]; ok {
			if err := p.Decode(r, &rows); err != nil {
				return err
			}
		}
		for _, row := range rows {
			if err := each(row); err != nil {
				return err
			}
		}
		var meta struct {
			More bool `json:"has_more"`
		}
		var links struct {
			Next string `json:"next"`
		}
		var next string
		if m, ok := raw["meta"]; ok && p.Decode(m, &meta) == nil && meta.More && p.Decode(raw["links"], &links) == nil {
			next = links.Next
		} else if n, ok := raw["next_page"]; ok {
			json.Unmarshal(n, &next)
		}
		address = next
	}
	return nil
}

func (z zendesk) count(ctx context.Context, p *base.Pulling, address string) (*int64, error) {
	var c struct {
		Count struct {
			Value int64 `json:"value"`
		} `json:"count"`
	}
	if err := p.Get(ctx, address, &c); base.Optional(err) != nil {
		return nil, err
	} else if err != nil {
		return nil, nil
	}
	return base.Counted(c.Count.Value), nil
}

func (z zendesk) Describe(ctx context.Context, p *base.Pulling) error {
	for _, q := range []string{"/api/v2/users?role[]=agent&role[]=admin&page[size]=100", "/api/v2/groups?page[size]=100"} {
		key := map[bool]string{true: "groups", false: "users"}[strings.Contains(q, "groups")]
		if err := z.list(ctx, p, q, key, func(row map[string]any) error {
			p.Manifest.Users = append(p.Manifest.Users, bundle.User{ID: key[:1] + base.TextOf(row["id"]), Name: base.TextOf(row["name"]), Email: base.TextOf(row["email"]), Team: key == "groups"})
			return nil
		}); err != nil {
			return err
		}
	}
	// Who is in which group there: people and teams are set at llocal, so each group is listed
	// with its people, and a ticket's group becomes its team here where one has its name.
	members := map[string][]string{}
	if err := base.Optional(z.list(ctx, p, "/api/v2/group_memberships?page[size]=100", "group_memberships", func(row map[string]any) error {
		members["g"+base.TextOf(row["group_id"])] = append(members["g"+base.TextOf(row["group_id"])], "u"+base.TextOf(row["user_id"]))
		return nil
	})); err != nil {
		return err
	}
	names := map[string]string{}
	for _, u := range p.Manifest.Users {
		names[u.ID] = u.Name
	}
	for i, u := range p.Manifest.Users {
		if u.Team {
			var who []string
			for _, m := range members[u.ID] {
				who = append(who, cmp.Or(names[m], m))
			}
			p.Automation(bundle.Automation{Name: u.Name, Kind: "team", Active: true, Does: "A group there with " + cmp.Or(strings.Join(who, ", "), "nobody") + ". Put them in a team of this name at llocal: tickets of the group go to it."})
			continue
		}
		for g, ms := range members {
			if slices.Contains(ms, u.ID) {
				p.Manifest.Users[i].Teams = append(p.Manifest.Users[i].Teams, g)
			}
		}
	}
	custom := func(address, key string) ([]bundle.Field, error) {
		var out []bundle.Field
		err := base.Optional(z.list(ctx, p, address, key, func(row map[string]any) error {
			if row["active"] == false || row["removable"] == false {
				return nil
			}
			name := base.TextOf(row["key"])
			if name == "" {
				name = "field_" + base.TextOf(row["id"])
			}
			f := bundle.Field{Name: name, Label: base.TextOf(row["title"]), Type: zdType(base.TextOf(row["type"])), Custom: true}
			for _, o := range zdOptions(row) {
				f.Values = append(f.Values, o)
			}
			out = append(out, f)
			return nil
		}))
		return out, err
	}
	orgFields, err := custom("/api/v2/organization_fields?page[size]=100", "organization_fields")
	if err != nil {
		return err
	}
	userFields, err := custom("/api/v2/user_fields?page[size]=100", "user_fields")
	if err != nil {
		return err
	}
	ticketFields, err := custom("/api/v2/ticket_fields?page[size]=100", "ticket_fields")
	if err != nil {
		return err
	}
	orgs, err := z.count(ctx, p, "/api/v2/organizations/count")
	if err != nil {
		return err
	}
	people, err := z.count(ctx, p, "/api/v2/users/count?role=end-user")
	if err != nil {
		return err
	}
	tickets, err := z.count(ctx, p, "/api/v2/tickets/count")
	if err != nil {
		return err
	}
	if p.Since != "" {
		orgs, people, tickets = nil, nil, nil
	}
	p.Object(bundle.Object{Name: "organizations", Label: "Organization", Plural: "Organizations", Becomes: "account", Fields: append([]bundle.Field{
		{Name: "name", Label: "Name", Type: "text", Required: true}, {Name: "domain_names", Label: "Domain", Type: "text"}, {Name: "details", Label: "Details", Type: "long_text"},
		{Name: "notes", Label: "Notes", Type: "long_text"}, {Name: "external_id", Label: "External Id", Type: "text"}}, orgFields...)})
	p.Step("organizations", orgs)
	p.Object(bundle.Object{Name: "users", Label: "End user", Plural: "End users", Becomes: "contact", Fields: append([]bundle.Field{
		{Name: "first_name", Label: "First name", Type: "text"}, {Name: "last_name", Label: "Last name", Type: "text"}, {Name: "email", Label: "Email", Type: "email"}, {Name: "phone", Label: "Phone", Type: "phone"},
		{Name: "organization_id", Label: "Organization", Type: "lookup", Lookup: "organizations"}, {Name: "notes", Label: "Notes", Type: "long_text"},
		{Name: "details", Label: "Details", Type: "long_text"}, {Name: "external_id", Label: "External Id", Type: "text"}}, userFields...)})
	p.Step("users", people)
	p.Object(bundle.Object{Name: "tickets", Label: "Ticket", Plural: "Tickets", Becomes: "case", Fields: append([]bundle.Field{
		{Name: "subject", Label: "Subject", Type: "text"}, {Name: "description", Label: "Description", Type: "long_text"},
		{Name: "status", Label: "Status", Type: "stage"}, {Name: "priority", Label: "Priority", Type: "picklist", Values: []string{"low", "normal", "high", "urgent"}},
		{Name: "type", Label: "Type", Type: "picklist", Values: []string{"question", "incident", "problem", "task"}},
		{Name: "requester_id", Label: "Contact", Type: "lookup", Lookup: "users"}, {Name: "organization_id", Label: "Account", Type: "lookup", Lookup: "organizations"},
		{Name: "form", Label: "Form", Type: "text"}}, ticketFields...)})
	p.Step("tickets", tickets)
	p.Object(bundle.Object{Name: "comments", Label: "Comment", Plural: "Comments", Becomes: "activity", Fields: []bundle.Field{
		{Name: "ticket_id", Label: "Ticket", Type: "lookup", Lookup: "tickets"}, {Name: "author_id", Label: "Author", Type: "lookup", Lookup: "users"},
		{Name: "body", Label: "Body", Type: "long_text"}, {Name: "Kind", Type: "picklist"}, {Name: "Public", Label: "Public", Type: "checkbox"},
		{Name: "Direction", Type: "picklist"}, {Name: "created_at", Label: "Date", Type: "datetime"}}})
	p.Step("comments", nil)
	p.Object(bundle.Object{Name: "attachments", Label: "Attachment", Plural: "Attachments", Becomes: "file", Fields: []bundle.Field{
		{Name: "file_name", Label: "File name", Type: "text"}, {Name: "ticket_id", Label: "Ticket", Type: "lookup", Lookup: "tickets"}}})
	p.Step("attachments", nil)
	for _, hc := range []struct{ name, label, plural string }{{"categories", "Help center category", "Help center categories"}, {"sections", "Help center section", "Help center sections"}, {"articles", "Article", "Articles"}} {
		fields := []bundle.Field{{Name: "name", Label: "Name", Type: "text"}, {Name: "description", Label: "Description", Type: "long_text"}}
		if hc.name == "articles" {
			fields = []bundle.Field{{Name: "title", Label: "Title", Type: "text"}, {Name: "body", Label: "Body", Type: "long_text"}, {Name: "section_id", Label: "Section", Type: "lookup", Lookup: "sections"},
				{Name: "draft", Label: "Draft", Type: "checkbox"}, {Name: "slug", Label: "Slug", Type: "text"}}
		}
		if hc.name == "sections" {
			fields = append(fields, bundle.Field{Name: "category_id", Label: "Category", Type: "lookup", Lookup: "categories"})
		}
		p.Object(bundle.Object{Name: hc.name, Label: hc.label, Plural: hc.plural, Fields: fields})
		p.Step(hc.name, nil)
	}
	var stages []bundle.Stage
	for _, s := range []string{"new", "open", "pending", "hold", "solved", "closed"} {
		stages = append(stages, bundle.Stage{Name: s, Category: map[bool]string{true: "won", false: "open"}[s == "solved" || s == "closed"]})
	}
	p.Manifest.Pipelines = append(p.Manifest.Pipelines, bundle.Pipeline{Object: "tickets", Field: "status", Name: "Support", Stages: stages})
	return z.automations(ctx, p)
}

func zdType(t string) string {
	return cmp.Or(map[string]string{"text": "text", "textarea": "long_text", "integer": "number", "decimal": "number", "date": "date", "checkbox": "checkbox",
		"tagger": "picklist", "dropdown": "picklist", "multiselect": "multi_picklist", "regexp": "text", "lookup": "text"}[t], "text")
}

func zdOptions(row map[string]any) []string {
	var out []string
	for _, key := range []string{"custom_field_options", "system_field_options"} {
		list, _ := row[key].([]any)
		for _, o := range list {
			if m, ok := o.(map[string]any); ok {
				out = append(out, base.TextOf(m["value"]))
			}
		}
	}
	return out
}

// automations are what does not move, said in words: macros (saved replies here), SLA
// policies (response-time policies here), views, triggers, automations and forms.
func (z zendesk) automations(ctx context.Context, p *base.Pulling) error {
	add := func(a bundle.Automation) { p.Automation(a) }
	return base.Optional(z.each(ctx, p, []zdRule{
		{"/api/v2/macros?page[size]=100", "macros", func(row map[string]any) bundle.Automation {
			a := bundle.Automation{Name: base.TextOf(row["title"]), Kind: "macro", Object: "tickets", Active: row["active"] == true, Does: base.TextOf(row["description"])}
			for _, act := range zdList(row["actions"]) {
				if f := base.TextOf(act["field"]); f == "comment_value" || f == "comment_value_html" {
					a.Draft = &bundle.Draft{Kind: "macro", Object: "tickets", Body: zdValue(act["value"])}
					a.Does = strings.TrimSpace("Replies “" + base.Clip(strings.TrimRight(a.Draft.Body, ". ")) + "”. " + a.Does)
				}
			}
			return a
		}},
		{"/api/v2/slas/policies", "sla_policies", func(row map[string]any) bundle.Automation {
			a := bundle.Automation{Name: base.TextOf(row["title"]), Kind: "sla", Object: "tickets", Active: true, Draft: &bundle.Draft{Kind: "sla", Object: "tickets", Minutes: map[string]int64{}}}
			var words []string
			for _, m := range zdList(row["policy_metrics"]) {
				if base.TextOf(m["metric"]) == "first_reply_time" {
					a.Draft.Minutes[base.TextOf(m["priority"])] = base.WholeNum(m["target"])
					words = append(words, fmt.Sprintf("%s within %d minutes", base.TextOf(m["priority"]), base.WholeNum(m["target"])))
				}
			}
			a.Does = strings.TrimSpace("First replies: " + strings.Join(words, ", ") + ". " + base.TextOf(row["description"]))
			return a
		}},
		{"/api/v2/views?page[size]=100", "views", func(row map[string]any) bundle.Automation {
			return bundle.Automation{Name: base.TextOf(row["title"]), Kind: "view", Object: "tickets", Active: row["active"] == true, Does: "A view of tickets: " + zdConditions(row["conditions"]) + "."}
		}},
		{"/api/v2/triggers?page[size]=100", "triggers", func(row map[string]any) bundle.Automation {
			return bundle.Automation{Name: base.TextOf(row["title"]), Kind: "flow", Object: "tickets", Active: row["active"] == true,
				Does:  "When a ticket is made or changed and " + zdConditions(row["conditions"]) + ": " + zdActions(row["actions"]) + ".",
				Draft: &bundle.Draft{Kind: "flow", Object: "tickets", Trigger: "made_or_changed"}}
		}},
		{"/api/v2/automations?page[size]=100", "automations", func(row map[string]any) bundle.Automation {
			return bundle.Automation{Name: base.TextOf(row["title"]), Kind: "flow", Object: "tickets", Active: row["active"] == true,
				Does: "Every hour, for tickets where " + zdConditions(row["conditions"]) + ": " + zdActions(row["actions"]) + "."}
		}},
		{"/api/v2/ticket_forms", "ticket_forms", func(row map[string]any) bundle.Automation {
			a := bundle.Automation{Name: base.TextOf(row["name"]), Kind: "form", Object: "tickets", Active: row["active"] == true, Does: "A ticket form."}
			if fields, _ := row["ticket_field_ids"].([]any); len(fields) > 0 {
				a.Does = fmt.Sprintf("A ticket form that asks for %s.", base.Count(len(fields), "field"))
			}
			return a
		}},
	}, add))
}

type zdRule struct {
	address, key string
	each         func(row map[string]any) bundle.Automation
}

func (z zendesk) each(ctx context.Context, p *base.Pulling, rules []zdRule, add func(bundle.Automation)) error {
	for _, r := range rules {
		if err := base.Optional(z.list(ctx, p, r.address, r.key, func(row map[string]any) error { add(r.each(row)); return nil })); err != nil {
			return err
		}
	}
	return nil
}

func zdList(v any) []map[string]any {
	var out []map[string]any
	switch x := v.(type) {
	case []any:
		for _, o := range x {
			if m, ok := o.(map[string]any); ok {
				out = append(out, m)
			}
		}
	case map[string]any:
		for _, key := range []string{"all", "any"} {
			out = append(out, zdList(x[key])...)
		}
	}
	return out
}

func zdValue(v any) string {
	if list, ok := v.([]any); ok {
		parts := make([]string, len(list))
		for i, x := range list {
			parts[i] = base.TextOf(x)
		}
		return strings.Join(parts, " ")
	}
	return base.TextOf(v)
}

func zdConditions(v any) string {
	var out []string
	for _, c := range zdList(v) {
		out = append(out, strings.TrimSpace(strings.ReplaceAll(base.TextOf(c["field"]), "_", " ")+" "+strings.ReplaceAll(base.TextOf(c["operator"]), "_", " ")+" "+zdValue(c["value"])))
	}
	if len(out) == 0 {
		return "always"
	}
	return strings.Join(out, ", ")
}

func zdActions(v any) string {
	var out []string
	for _, a := range zdList(v) {
		// A notification is whom it mails and what it says: its value is who, a subject, the words.
		if said, ok := a["value"].([]any); ok && strings.HasPrefix(base.TextOf(a["field"]), "notification_") && len(said) > 0 {
			whom := cmp.Or(map[string]string{"requester_id": "the requester", "assignee_id": "the assignee", "all_agents": "every agent", "current_user": "whoever changed it",
				"requester_and_ccs": "the requester and everyone copied"}[base.TextOf(said[0])], "someone there")
			out = append(out, "mail "+whom+" “"+base.Clip(strings.TrimRight(base.TextOf(said[len(said)-1]), ". "))+"”")
			continue
		}
		out = append(out, "set "+strings.ReplaceAll(base.TextOf(a["field"]), "_", " ")+" to "+base.Clip(zdValue(a["value"])))
	}
	if len(out) == 0 {
		return "nothing"
	}
	return strings.Join(out, ", ")
}

func (z zendesk) Page(ctx context.Context, p *base.Pulling, object, at string) ([]bundle.Line, string, bool, error) {
	start := int64(1)
	if p.Since != "" {
		t, _ := time.Parse(base.Stamp, p.Since)
		start = t.Unix()
	}
	switch object {
	case "organizations", "users", "tickets":
		address := at
		if address == "" {
			address = fmt.Sprintf("/api/v2/incremental/%s?start_time=%d", map[string]string{"organizations": "organizations", "users": "users/cursor", "tickets": "tickets/cursor"}[object], start)
		}
		var raw map[string]json.RawMessage
		if err := p.Get(ctx, address, &raw); err != nil {
			return nil, at, false, err
		}
		var rows []map[string]any
		var end bool
		var next string
		if err := p.Decode(orRaw(raw[object], "[]"), &rows); err != nil {
			return nil, at, false, err
		}
		json.Unmarshal(raw["end_of_stream"], &end)
		if u := raw["after_url"]; u != nil {
			json.Unmarshal(u, &next)
		} else if u := raw["next_page"]; u != nil {
			json.Unmarshal(u, &next)
		}
		p.Pause = zdSpacing
		var out []bundle.Line
		for _, row := range rows {
			if l, ok := z.line(object, row); ok {
				out = append(out, l)
			}
		}
		if end || next == "" || next == address {
			if object == "tickets" {
				if err := z.ratings(ctx, p, start, out); err != nil {
					return nil, at, false, err
				}
			}
			return out, "", true, nil
		}
		return out, next, false, nil
	case "comments":
		var after int64
		fmt.Sscan(at, &after)
		type ticket struct {
			row       int64
			id, owner string
		}
		var tickets []ticket
		err := base.Each(ctx, p.Staged, `SELECT id, source_id FROM import_row WHERE source_object = 'tickets' AND id > ? ORDER BY id LIMIT 10`, []any{after}, func(rows *sql.Rows) error {
			var t ticket
			err := rows.Scan(&t.row, &t.id)
			tickets = append(tickets, t)
			return err
		})
		if err != nil {
			return nil, at, false, err
		}
		if len(tickets) == 0 {
			return nil, "", true, nil
		}
		var out []bundle.Line
		for _, t := range tickets {
			if strings.ContainsAny(t.id, "/?#") {
				continue
			}
			err := z.list(ctx, p, "/api/v2/tickets/"+t.id+"/comments?page[size]=100", "comments", func(row map[string]any) error {
				author := base.TextOf(row["author_id"])
				var customer int
				p.Staged.QueryRowContext(ctx, `SELECT count(*) FROM import_row WHERE source_object = 'users' AND source_id = ?`, author).Scan(&customer)
				public := row["public"] == true
				l := bundle.Line{ID: base.TextOf(row["id"]), CreatedAt: base.TextOf(row["created_at"]), Fields: map[string]any{
					"body": cmp.Or(base.TextOf(row["plain_body"]), base.TextOf(row["body"])), "Public": fmt.Sprint(public), "created_at": base.TextOf(row["created_at"]),
					"Kind": map[bool]string{true: "email", false: "note"}[public], "Direction": map[bool]string{true: "in", false: "out"}[customer > 0]},
					Refs: map[string]string{"ticket_id": t.id}}
				if customer > 0 {
					l.Refs["author_id"] = author
				} else {
					l.CreatedBy = "u" + author
				}
				for _, a := range zdList(row["attachments"]) {
					fl := bundle.Line{ID: base.TextOf(a["id"]), Fields: map[string]any{"file_name": base.TextOf(a["file_name"])}, Refs: map[string]string{"ticket_id": t.id}}
					if err := p.Attach(ctx, &fl, base.TextOf(a["content_url"]), base.WholeNum(a["size"])); err != nil {
						return err
					}
					p.Beside("attachments", fl)
				}
				out = append(out, l)
				return nil
			})
			if err != nil {
				return nil, at, false, err
			}
		}
		return out, fmt.Sprint(tickets[len(tickets)-1].row), false, nil
	case "attachments":
		return nil, "", true, nil
	default:
		address := cmp.Or(at, "/api/v2/help_center/"+object+"?page[size]=100")
		var raw map[string]json.RawMessage
		if err := p.Get(ctx, address, &raw); base.Optional(err) != nil {
			return nil, at, false, err
		} else if err != nil {
			return nil, "", true, nil
		}
		var rows []map[string]any
		p.Decode(orRaw(raw[object], "[]"), &rows)
		var out []bundle.Line
		for _, row := range rows {
			l, _ := z.line(object, row)
			if object == "articles" {
				l.Fields["slug"] = strings.Trim(slugWords.ReplaceAllString(strings.ToLower(base.TextOf(row["title"])), "-"), "-") + "-" + l.ID
			}
			out = append(out, l)
		}
		var meta struct {
			More bool `json:"has_more"`
		}
		var links struct {
			Next string `json:"next"`
		}
		if p.Decode(orRaw(raw["meta"], "{}"), &meta) == nil && meta.More && p.Decode(raw["links"], &links) == nil && links.Next != "" {
			return out, links.Next, false, nil
		}
		return out, "", true, nil
	}
}

// line is a Zendesk record as a line: an agent among the users is a person there, not a contact.
func (zendesk) line(object string, row map[string]any) (bundle.Line, bool) {
	l := bundle.Line{ID: base.TextOf(row["id"]), Fields: map[string]any{}, CreatedAt: base.TextOf(row["created_at"]), UpdatedAt: base.TextOf(row["updated_at"])}
	if object == "users" && base.TextOf(row["role"]) != "end-user" {
		return l, false
	}
	if row["deleted_at"] != nil && base.TextOf(row["deleted_at"]) != "" || base.TextOf(row["status"]) == "deleted" {
		return l, false
	}
	for k, v := range row {
		switch k {
		case "id", "url", "created_at", "updated_at", "html_url":
		case "organization_id", "requester_id", "section_id", "category_id":
			if base.TextOf(v) != "" {
				l.Refs = refs(l.Refs, k, base.TextOf(v))
			}
		case "assignee_id":
			if base.TextOf(v) != "" {
				l.Owner = "u" + base.TextOf(v)
			}
		case "domain_names":
			l.Fields[k] = zdValue(v)
		case "tags":
			if tags := zdValue(v); tags != "" {
				l.Fields["_tags"] = strings.ReplaceAll(tags, " ", ";")
			}
		case "group_id":
			if base.TextOf(v) != "" {
				l.Fields["_team"] = "g" + base.TextOf(v)
			}
		case "organization_fields", "user_fields":
			if m, ok := v.(map[string]any); ok {
				for fk, fv := range m {
					if fv != nil {
						l.Fields[fk] = fv
					}
				}
			}
		case "custom_fields":
			for _, f := range zdList(v) {
				if f["value"] != nil {
					l.Fields["field_"+base.TextOf(f["id"])] = zdValue(f["value"])
				}
			}
		case "satisfaction_rating":
			if m, ok := v.(map[string]any); ok && (m["score"] == "good" || m["score"] == "bad") {
				l.Fields["_rating"] = map[string]any{"score": m["score"], "comment": base.TextOf(m["comment"])}
			}
		case "ticket_form_id":
			l.Fields["form"] = base.TextOf(v)
		default:
			if _, nested := v.(map[string]any); !nested && v != nil {
				l.Fields[k] = v
			}
		}
	}
	// Zendesk keeps a person's name whole: here it is a first name and a last, parted at the
	// first space, a single word being the last name.
	if object == "users" {
		first, last, _ := strings.Cut(strings.TrimSpace(base.TextOf(l.Fields["name"])), " ")
		if last == "" {
			first, last = "", first
		}
		delete(l.Fields, "name")
		if first != "" {
			l.Fields["first_name"] = first
		}
		if last != "" {
			l.Fields["last_name"] = strings.TrimSpace(last)
		}
	}
	return l, true
}

func orRaw(r json.RawMessage, or string) json.RawMessage {
	if len(r) == 0 {
		return json.RawMessage(or)
	}
	return r
}

// ratings are what customers said when asked how the desk did: each good or bad rating, with
// its comment, onto its ticket, staged already or in the page about to be.
func (z zendesk) ratings(ctx context.Context, p *base.Pulling, start int64, page []bundle.Line) error {
	return base.Optional(z.list(ctx, p, fmt.Sprintf("/api/v2/satisfaction_ratings?page[size]=100&start_time=%d", start), "satisfaction_ratings", func(row map[string]any) error {
		score, ticket := base.TextOf(row["score"]), base.TextOf(row["ticket_id"])
		if score != "good" && score != "bad" {
			return nil
		}
		rating := map[string]any{"score": score, "comment": base.TextOf(row["comment"]), "at": base.TextOf(row["updated_at"])}
		for i := range page {
			if page[i].ID == ticket {
				page[i].Fields["_rating"] = rating
				return nil
			}
		}
		var content string
		if err := p.Staged.QueryRowContext(ctx, `SELECT content FROM import_row WHERE source_object = 'tickets' AND source_id = ?`, ticket).Scan(&content); err != nil {
			return base.Ignore(err, sql.ErrNoRows)
		}
		var l bundle.Line
		if err := base.Unstage(content, &l); err != nil {
			return err
		}
		l.Fields["_rating"] = rating
		raw, _ := json.Marshal(l)
		_, err := p.Staged.ExecContext(ctx, `UPDATE import_row SET content = ? WHERE source_object = 'tickets' AND source_id = ?`, string(raw), ticket)
		return err
	}))
}
