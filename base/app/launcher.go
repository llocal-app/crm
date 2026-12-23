package app

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"

	"llocal.app/kit"
)

type Place struct {
	Kind   string   `json:"kind"`
	Name   string   `json:"name"`
	Label  string   `json:"label"`
	Also   []string `json:"also,omitempty"`
	Within string   `json:"within,omitempty"`
	Glyph  string   `json:"glyph,omitempty"`
	About  string   `json:"about,omitempty"`
	Says   string   `json:"says,omitempty"`
	Thing  string   `json:"thing,omitempty"`
	ID     int64    `json:"id,omitempty"`

	Line     i18n.Msg `json:"-"`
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

// PlacesOf are places that hang on who looks, as the settings of what they look after.
func (a *App) PlacesOf(theirs func(context.Context, *engine.Viewer) ([]Place, error)) {
	a.theirs = append(a.theirs, theirs)
}

func (a *App) Elsewhere(words map[string]i18n.Msg) { maps.Copy(a.elsewhere, words) }

var places = []Place{
	{Kind: "home", Name: "home", Label: "Home", Glyph: "home", Line: i18n.T("launcher.about.home", "Your day")},
	{Kind: "app", Name: "setup", Label: "Setup", Glyph: "setup", Line: i18n.T("launcher.about.setup", "Make {app} yours")},
	{Kind: "page", Name: "reports", Label: "Reports", Also: []string{"Analytics"}},
	{Kind: "page", Name: "dashboards", Label: "Dashboards", Also: []string{"Charts"}},
	{Kind: "page", Name: "duplicates", Label: "Duplicates", Also: []string{"Merge records"}},
	{Kind: "bin", Name: "bin", Label: "Recycle Bin", Glyph: "bin", Line: i18n.T("launcher.about.bin", "What was deleted, to restore")},
	{Kind: "setup", Name: "people", Label: "People", Within: "Setup", Glyph: "people", Line: i18n.T("launcher.about.people_setup", "Who may open {app}, and what each may do"), Also: []string{"Users"}},
	{Kind: "people", Name: "people", Label: "People at llocal", Glyph: "people", Line: i18n.T("launcher.about.people", "Add people and give them roles"), Also: []string{"Users", "Invite", "Roles", "Groups"}},
	{Kind: "setup", Name: "objects", Label: "Object Manager", Within: "Setup", Glyph: "objects", Line: i18n.T("launcher.about.objects", "Every object and its fields"), Also: []string{"Custom Objects", "Objects"}},
	{Kind: "setup", Name: "fields", Label: "Fields", Within: "Object Manager", Glyph: "objects", Line: i18n.T("launcher.about.fields", "Object Manager · what a record holds"), Also: []string{"Custom Fields"}},
	{Kind: "setup", Name: "sections", Label: "Sections", Within: "Object Manager", Glyph: "objects", Line: i18n.T("launcher.about.sections", "Object Manager · how a record is laid out"), Also: []string{"Page Layouts"}},
	{Kind: "setup", Name: "columns", Label: "Columns", Within: "Object Manager", Glyph: "columns", Line: i18n.T("launcher.about.columns", "Object Manager · what a list shows")},
	{Kind: "setup", Name: "rules", Label: "Rules", Within: "Object Manager", Glyph: "rules", Line: i18n.T("launcher.about.rules", "Object Manager · stop a save that breaks a rule"), Also: []string{"Validation Rules"}},
	{Kind: "setup", Name: "access", Label: "Access", Within: "Setup", Glyph: "access", Line: i18n.T("launcher.about.access", "What each role may do"), Also: []string{"Permissions", "Security"}},
	{Kind: "setup", Name: "flows", Label: "Flows", Within: "Setup", Glyph: "flow", Line: i18n.T("launcher.about.flows", "What {app} does by itself"), Also: []string{"Automation", "Automation rules", "Triggers", "Workflows"}},
	{Kind: "setup", Name: "approvals", Label: "Approvals", Within: "Flows"},
	{Kind: "setup", Name: "work", Label: "Work", Within: "Flows", Also: []string{"Background Jobs"}},
	{Kind: "setup", Name: "api", Label: "Addresses to call", Within: "API and webhooks", Also: []string{"Webhooks"}},
	{Kind: "setup", Name: "api/in", Label: "Addresses that take data in", Within: "API and webhooks", Also: []string{"Inbound webhooks", "Zapier", "Make", "n8n"}},
	{Kind: "setup", Name: "api/keys", Label: "Keys for machines", Within: "API and webhooks", Also: []string{"API keys", "Access tokens", "REST API", "OpenAPI"}},
	{Kind: "setup", Name: "pipelines", Label: "Pipelines", Within: "Setup", Glyph: "adjust", Line: i18n.T("launcher.about.pipelines", "What each stage needs"), Also: []string{"Stages"}},
	{Kind: "setup", Name: "agent", Label: "Bring your agent", Within: "Setup", Also: []string{"AI agent", "Skills", "Getting started"}},
	{Kind: "setup", Name: "company", Label: "Company", Within: "Setup", Glyph: "company", Line: i18n.T("launcher.about.company", "Name, currency, time zone and hours"), Also: []string{"Currency", "Time Zone", "Fiscal Year"}},
	{Kind: "setup", Name: "storage", Label: "Storage", Within: "Setup", Glyph: "doc", Line: i18n.T("launcher.about.storage", "How much room is used")},
	{Kind: "setup", Name: "audit", Label: "Audit trail", Within: "Setup", Glyph: "history", Line: i18n.T("launcher.about.audit", "Who changed which setting, and when"), Also: []string{"Audit log"}},
	{Kind: "setup", Name: "duplicates", Label: "Duplicate rules", Within: "Setup"},
	{Kind: "setup", Name: "import", Label: "Import", Within: "Setup", Glyph: "records", Line: i18n.T("launcher.about.import", "Bring records in from another system or a sheet"), Also: []string{"Migrate"}},
	{Kind: "setup", Name: "export", Label: "Export", Within: "Setup", Glyph: "export", Line: i18n.T("launcher.about.export", "Everything, as a bundle or CSV files"), Also: []string{"Backup"}},
	{Kind: "setup", Name: "bin", Label: "Recycle Bin", Within: "Setup", Glyph: "bin", Line: i18n.T("launcher.about.bin", "What was deleted, to restore"), Also: []string{"Deleted Fields", "Deleted Objects"}},
	{Kind: "setup", Name: "about", Label: "About", Within: "Setup", Glyph: "info", Line: i18n.T("launcher.about.about", "{app, upper} and its version"), Also: []string{"Version"}},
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
		if p.Glyph == "" {
			p.Glyph, p.Line = all[i].Glyph, all[i].Line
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

// begins is whether a word of a name begins with what was typed.
func begins(name, typed string) bool {
	name, typed = strings.ToLower(name), strings.ToLower(strings.TrimSpace(typed))
	for at := 0; typed != "" && at < len(name); {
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

func (a *App) find(c *engine.Catalog, typed string, admin bool, lang string, theirs ...Place) []Place {
	found := []Place{}
	starts := func(name string) bool { return begins(name, typed) }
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
	for _, p := range slices.Concat(all, a.places, theirs) {
		setup := p.Kind == "setup" || p.Kind == "app" && p.Name == "setup"
		if setup && !admin || p.NotAdmin && admin || p.Reads != "" && !reads[p.Reads] {
			continue
		}
		names := p.Also
		if !admin {
			names = append(slices.Clone(names), p.Others...)
		}
		p.Also = nil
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

// foundRoutes is the search that llocal, linked apps and agents ask: records alone, best first, each with its page.
func (a *App) foundRoutes(on shared) {
	on.Get("/api/found", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		q, limit := r.URL.Query(), int(Query(r, "limit"))
		if limit < 1 || limit > 50 {
			limit = 20
		}
		return a.E.Found(r.Context(), v, q.Get("q"), q.Get("object"), q.Get("names") == "true", limit, a.Lang(r, v))
	}))
	on.Tool("GET /api/found", kit.Tool{Name: "search", Title: "Search {app}",
		Description: "Records of any object whose name or searchable fields have all the words given, best first: each one's id, object, title, address (its page here) and a line that says which it is. A numbered record's number, as 529 or #529, finds it. " +
			"Use it when you know what something is called and not what kind of record it is. With object, only that object's records; with names, only names that start with the words.",
		Input: Args("q string: the words; each may be the start of a word", "limit? integer: how many, 50 at most", "object? string: only records of this object", "names? boolean: match names only, as a lookup's type-ahead does")})
}

func (a *App) search(v *engine.Viewer, r *http.Request) (any, error) {
	in := r.URL.Query()
	names := in.Get("names") != "" && in.Get("names") != "false"
	records, err := a.E.Find(r.Context(), v, in.Get("q"), in.Get("object"), names, 20)
	if err != nil || names || in.Get("object") != "" {
		return map[string]any{"records": records}, err
	}
	lang := a.Lang(r, v)
	var theirs []Place
	for _, of := range a.theirs {
		more, err := of(r.Context(), v)
		if err != nil {
			return nil, err
		}
		theirs = append(theirs, more...)
	}
	to := a.find(a.E.For(v), in.Get("q"), v.Admin, lang, theirs...)
	if v.Admin {
		who, err := a.colleagues(r.Context(), in.Get("q"))
		if err != nil {
			return nil, err
		}
		to = append(to, who...)
	}
	things, err := a.things(v, r, func(name string, _ bool) bool { return begins(name, in.Get("q")) })
	if err != nil {
		return nil, err
	}
	to = append(to, things...)
	for i := range to {
		to[i].About = to[i].Line.In(lang)
	}
	return map[string]any{"go": to, "records": records}, nil
}

func (a *App) things(v *engine.Viewer, r *http.Request, keep func(name string, starred bool) bool) ([]Place, error) {
	things, err := a.E.ThingsCalled(r.Context(), v, keep)
	out := make([]Place, len(things))
	for i, x := range things {
		out[i] = Place{Kind: "thing", Name: x.At, Label: x.Name, Glyph: x.Glyph, Says: x.Called.In(a.Lang(r, v)), Thing: x.Kind, ID: x.ID}
	}
	return out, err
}

func (a *App) starred(v *engine.Viewer, r *http.Request) (any, error) {
	things, err := a.things(v, r, func(_ string, starred bool) bool { return starred })
	if err != nil {
		return nil, err
	}
	records, err := a.E.StarredRecords(r.Context(), v)
	return map[string]any{"go": things, "records": records}, err
}
