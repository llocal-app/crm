package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/llocal-app/crm/base/bundle"
	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"

	"llocal.app/kit"
)

func (a *App) pullRoutes(on shared) {
	on.Get("/api/setup/pulls", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		if !v.Admin {
			return nil, engine.Refusing(http.StatusForbidden, i18n.T("setup.admin", "Only an Admin changes Setup."))
		}
		return map[string]bool{"can_keep_keys": a.E.Sealing()}, nil
	}))
	on.Post("/api/setup/pulls", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			From string `json:"from"`
			engine.Credentials
		}
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		return a.E.StartPull(r.Context(), v, in.From, in.Credentials)
	}))
	on.Post("/api/setup/imports/{id}/again", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.PullAgain(r.Context(), v, ID(r)) }))
	on.Post("/api/setup/imports/{id}/finish", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.FinishImport(r.Context(), v, ID(r)) }))
	on.Post("/api/setup/imports/{id}/drafts", a.As(a.drafts))
	run := "id integer: the import's id, from list_imports"
	on.Tool("GET /api/setup/pulls", kit.Tool{Name: "can_pull", Title: "Can {app} keep a key",
		Description: "For an Admin: whether {app} can keep a pasted key sealed (it can't until its seal key is set where it runs). Read it before asking the person for a key."})
	on.Tool("POST /api/setup/pulls", kit.Tool{Name: "pull_from", Title: "Pull from another system",
		Description: "For an Admin: begins a move from another system, fetched by {app} itself. The person pastes the key into Setup's Import, never into a chat: " +
			"a tool call carrying a key puts it in the conversation. Use this only when the person has given the values to the tool themselves. The pull runs as work done a " +
			"slice at a time; follow it with import_status.",
		Input: Args("from string: "+strings.Join(a.E.Vendors(), ", "), "address? string", "client_id? string", "secret? string", "email? string", "token? string")})
	on.Tool("POST /api/setup/imports/{id}/again", kit.Tool{Name: "pull_again", Title: "Pull what changed",
		Description: "For an Admin: a new pull of the same system, of only what changed there since the newest pull loaded began. Do it once more on the day of the switch, then the old " +
			"system can be made read-only. Of a pull that stopped before any of that system's loaded, a whole pull again with the key it kept. Ask the person first.", Input: Args(run)})
	on.Tool("POST /api/setup/imports/{id}/finish", kit.Tool{Name: "finish_import", Title: "Finish a move",
		Description: "For an Admin: marks a move from another system finished, removing for good the key it pulled with; no pull of it runs again. Ask the person first.", Input: Args(run)})
	on.Tool("POST /api/setup/imports/{id}/drafts", kit.Tool{Name: "draft_rebuild", Title: "Draft what is to rebuild",
		Description: "For an Admin: makes here, switched off, what the old system had that maps: list views as views, reports as reports in Drafts from the move, triggers as flows " +
			"whose one step says what to rebuild. Each is made once; one that can't be made is marked none with why " +
			"(none:object, none:fields, none:empty, none:refused). Ask the person first.", Input: Args(run)})
}

type Draft func(ctx context.Context, v *engine.Viewer, name string, d *bundle.Draft) (int64, error)

func (a *App) Draft(kind string, make Draft) { a.makes[kind] = make }

func (a *App) drafts(v *engine.Viewer, r *http.Request) (any, error) {
	ctx := r.Context()
	m, autos, done, err := a.E.KeptMapping(ctx, v, ID(r))
	if err != nil {
		return nil, err
	}
	made := map[int]string{}
	for i, au := range autos {
		if au.Draft == nil || done[i] != "" {
			continue
		}
		id, why, err := a.draft(ctx, v, m, au)
		var refusal *engine.Error
		switch {
		case errors.As(err, &refusal):
			made[i] = "none:refused"
		case err != nil:
			return nil, err
		case why != "":
			made[i] = "none:" + why
		default:
			made[i] = fmt.Sprintf("%s:%d", au.Draft.Kind, id)
		}
	}
	if err := a.E.KeepDrafts(ctx, v, ID(r), made); err != nil {
		return nil, err
	}
	return a.E.ImportMapping(ctx, v, ID(r))
}

func (a *App) draft(ctx context.Context, v *engine.Viewer, m *engine.Mapping, au bundle.Automation) (id int64, why string, err error) {
	d := au.Draft
	j := slices.IndexFunc(m.Objects, func(om engine.ObjectMap) bool { return om.Source == d.Object })
	if j < 0 || slices.Contains([]string{"", "activity", "file"}, m.Objects[j].To) {
		return 0, "object", nil
	}
	om := m.Objects[j]
	field := func(s string) string {
		for _, fm := range om.Fields {
			if strings.EqualFold(fm.Source, s) {
				return fm.To
			}
		}
		return ""
	}
	var cols []string
	for _, c := range d.Columns {
		if f := field(c); f != "" && !slices.Contains(cols, f) {
			cols = append(cols, f)
		}
	}
	switch d.Kind {
	case "view":
		if len(cols) == 0 {
			return 0, "fields", nil
		}
		var filters []engine.Filter
		for _, f := range d.Filters {
			if to := field(f.Field); to != "" && len(f.Values) > 0 {
				filters = append(filters, engine.Filter{Field: to, Op: f.Op, Value: f.Values[0]})
			}
		}
		id, err = a.E.SaveView(ctx, v, om.To, engine.View{Name: au.Name, Scope: "all", Columns: cols, Filters: filters, Layout: "table"})
	case "report":
		def := engine.Report{Object: om.To, Columns: cols}
		if g := field(d.Group); g != "" {
			def.Rows = []engine.By{{Field: g}}
		}
		folder := "Drafts from the move"
		kept, err := a.keepReport(ctx, v, 0, au.Name, &folder, def, nil)
		if err != nil {
			return 0, "", err
		}
		id = kept.ID
	case "flow":
		id, err = a.E.SaveFlow(ctx, v, engine.FlowSpec{Name: au.Name, Object: om.To, Trigger: cmp.Or(d.Trigger, "made_or_changed"),
			Steps: []engine.Step{{Do: "tell", Owner: true, Message: "To rebuild: " + au.Does}}})
	default:
		if a.makes[d.Kind] != nil {
			id, err = a.makes[d.Kind](ctx, v, au.Name, d)
		}
	}
	if err == nil && id == 0 {
		why = "empty"
	}
	return id, why, err
}
