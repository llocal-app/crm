package app

import (
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/i18n"
)

type Place struct {
	Kind   string   `json:"kind"`
	Name   string   `json:"name"`
	Label  string   `json:"label"`
	Also   []string `json:"also,omitempty"`
	Within string   `json:"within,omitempty"`
	Says   string   `json:"says,omitempty"`

	Reads    string   `json:"-"`
	Others   []string `json:"-"`
	NotAdmin bool     `json:"-"`
	Last     bool     `json:"-"`
}

func (a *App) Places(given ...Place) {
	for _, p := range given {
		if p.Kind == "object" {
			a.called[p.Name] = p
		} else {
			a.places = append(a.places, p)
		}
	}
}

func (a *App) Elsewhere(words map[string]i18n.Msg) { maps.Copy(a.elsewhere, words) }

var places = []Place{
	{Kind: "home", Name: "home", Label: "Home"},
	{Kind: "app", Name: "setup", Label: "Setup"},
	{Kind: "page", Name: "reports", Label: "Reports", Also: []string{"Analytics"}},
	{Kind: "page", Name: "dashboards", Label: "Dashboards", Also: []string{"Charts"}},
	{Kind: "page", Name: "duplicates", Label: "Duplicates", Also: []string{"Merge records"}},
	{Kind: "bin", Name: "bin", Label: "Recycle Bin"},
	{Kind: "setup", Name: "people", Label: "People", Within: "Setup", Also: []string{"Users"}},
	{Kind: "people", Name: "people", Label: "People at llocal", Also: []string{"Users", "Invite", "Roles", "Groups"}},
	{Kind: "setup", Name: "objects", Label: "Object Manager", Within: "Setup", Also: []string{"Custom Objects", "Objects"}},
	{Kind: "setup", Name: "fields", Label: "Fields", Within: "Object Manager", Also: []string{"Custom Fields"}},
	{Kind: "setup", Name: "sections", Label: "Sections", Within: "Object Manager", Also: []string{"Page Layouts"}},
	{Kind: "setup", Name: "columns", Label: "Columns", Within: "Object Manager"},
	{Kind: "setup", Name: "rules", Label: "Rules", Within: "Object Manager", Also: []string{"Validation Rules"}},
	{Kind: "setup", Name: "access", Label: "Access", Within: "Setup", Also: []string{"Permissions", "Security"}},
	{Kind: "setup", Name: "flows", Label: "Flows", Within: "Setup", Also: []string{"Automation", "Triggers", "Workflows"}},
	{Kind: "setup", Name: "approvals", Label: "Approvals", Within: "Flows"},
	{Kind: "setup", Name: "work", Label: "Work", Within: "Flows", Also: []string{"Background Jobs"}},
	{Kind: "setup", Name: "api", Label: "Addresses to call", Within: "API and webhooks", Also: []string{"Webhooks"}},
	{Kind: "setup", Name: "api/in", Label: "Addresses that take data in", Within: "API and webhooks", Also: []string{"Inbound webhooks", "Zapier", "Make", "n8n"}},
	{Kind: "setup", Name: "api/keys", Label: "Keys for machines", Within: "API and webhooks", Also: []string{"API keys", "Access tokens", "REST API", "OpenAPI"}},
	{Kind: "setup", Name: "pipelines", Label: "Pipelines", Within: "Setup", Also: []string{"Stages"}},
	{Kind: "setup", Name: "agent", Label: "Bring your agent", Within: "Setup", Also: []string{"AI agent", "Skills", "Getting started"}},
	{Kind: "setup", Name: "company", Label: "Company", Within: "Setup", Also: []string{"Currency", "Time Zone", "Fiscal Year"}},
	{Kind: "setup", Name: "storage", Label: "Storage", Within: "Setup"},
	{Kind: "setup", Name: "audit", Label: "Audit trail", Within: "Setup"},
	{Kind: "setup", Name: "duplicates", Label: "Duplicate rules", Within: "Setup"},
	{Kind: "setup", Name: "import", Label: "Import", Within: "Setup", Also: []string{"Migrate"}},
	{Kind: "setup", Name: "export", Label: "Export", Within: "Setup", Also: []string{"Backup"}},
	{Kind: "setup", Name: "bin", Label: "Recycle Bin", Within: "Setup", Also: []string{"Deleted Fields", "Deleted Objects"}},
	{Kind: "setup", Name: "about", Label: "About", Within: "Setup", Also: []string{"Version"}},
}

// placed puts an app's places among the shared ones: one that is there already takes the app's words, and each other stands after the one given before it.
func placed(given []Place) []Place {
	all, at := slices.Clone(places), len(places)-1
	for _, p := range given {
		i := slices.IndexFunc(all, func(q Place) bool { return q.Kind == p.Kind && q.Name == p.Name })
		if i < 0 {
			at++
			all = slices.Insert(all, at, p)
			continue
		}
		if at = i; p.Label == "" {
			p.Label = all[i].Label
		}
		if p.Within == "" {
			p.Within = all[i].Within
		}
		if p.Also == nil {
			p.Also = all[i].Also
		}
		all[i] = p
	}
	return all
}

func (a *App) home(*engine.Viewer) string { return a.homes()[0] }

func (a *App) homes() []string {
	var out []string
	for _, p := range a.places {
		if p.Kind == "app" && p.Name != "setup" {
			out = append(out, p.Name)
		}
	}
	if len(out) == 0 {
		return []string{a.Name}
	}
	return out
}

func (a *App) find(c *engine.Catalog, typed string, admin bool, lang string) []Place {
	typed = strings.ToLower(strings.TrimSpace(typed))
	found := []Place{}
	if typed == "" {
		return found
	}
	starts := func(name string) bool {
		name = strings.ToLower(name)
		for at := 0; at >= 0 && at < len(name); {
			if strings.HasPrefix(name[at:], typed) {
				return true
			}
			next := strings.IndexAny(name[at:], " -&")
			if next < 0 {
				break
			}
			at += next + 1
		}
		return false
	}
	reads, all := map[string]bool{}, []Place{}
	for _, o := range c.Objects {
		if reads[o.Name] = true; o.Kind != "record" {
			continue
		}
		p := Place{Kind: "object", Name: o.Name, Label: o.Plural, Also: []string{o.Label}}
		known := a.called[o.Name]
		if known.Label != "" {
			p.Label, p.Also = known.Label, []string{o.Plural, o.Label}
		}
		p.Also, p.Others = append(p.Also, known.Also...), known.Others
		all = append(all, p)
	}
	var later []Place
	for _, p := range append(all, a.places...) {
		setup := p.Kind == "setup" || p.Kind == "app" && p.Name == "setup"
		if setup && !admin || p.NotAdmin && admin || p.Reads != "" && !reads[p.Reads] {
			continue
		}
		names := p.Also
		if !admin {
			names = append(slices.Clone(names), p.Others...)
		}
		p.Also, p.Says = nil, ""
		for _, other := range names {
			if !starts(other) {
				continue
			}
			p.Also = append(p.Also, other)
			if m, ok := a.elsewhere[other]; ok && p.Says == "" {
				p.Says = m.In(lang)
			}
		}
		named := starts(p.Label)
		switch {
		case !named && len(p.Also) == 0:
			continue
		case !named && p.Last:
			later = append(later, p)
			continue
		case p.Kind == "object":
			p.Also = nil
		}
		found = append(found, p)
	}
	return append(found, later...)
}

// search is "Search or go to": the places whose names or other names start with what was
// typed, and the records it is found in. With names, a lookup's type-ahead in one object.
func (a *App) search(v *engine.Viewer, r *http.Request) (any, error) {
	in := r.URL.Query()
	names := in.Get("names") != "" && in.Get("names") != "false"
	records, err := a.E.Find(r.Context(), v, in.Get("q"), in.Get("object"), names, 20)
	if err != nil || names || in.Get("object") != "" {
		return map[string]any{"records": records}, err
	}
	to := a.find(a.E.For(v), in.Get("q"), v.Admin, a.Lang(r, v))
	if v.Admin {
		who, err := a.colleagues(r.Context(), in.Get("q"))
		if err != nil {
			return nil, err
		}
		to = append(to, who...)
	}
	return map[string]any{"go": to, "records": records}, nil
}
