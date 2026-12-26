package app

import (
	"context"
	"log"
	"net/http"
	"slices"
	"strconv"

	"github.com/llocal-app/crm/base/engine"
)

type may struct {
	Create bool `json:"create"`
	Change bool `json:"change"`
	Delete bool `json:"delete"`
}

type drawn struct {
	*engine.Object
	May      may      `json:"may"`
	ReadOnly []string `json:"read_only"`
	Hidden   []string `json:"hidden"`
}

func (a *App) catalog(v *engine.Viewer, r *http.Request) (any, error) {
	if err := a.E.AskLinked(context.WithoutCancel(r.Context())); err != nil {
		log.Printf("asking which apps are linked: %v", err)
	}
	c := a.E.For(v)
	objects := make([]drawn, len(c.Objects))
	for i, o := range c.Objects {
		reach := a.E.Access.Reach(v, o, true)
		one := drawn{Object: o, ReadOnly: []string{}, Hidden: []string{}, May: may{
			Create: a.E.Access.May(v, o, "create"), Delete: a.E.Access.May(v, o, "delete"),
			Change: reach.All || len(reach.Users) > 0 || len(reach.Teams) > 0,
		}}
		if a.E.Scoped(o.Name) {
			one.May = may{Create: a.E.Might(v, o, engine.ToMake), Change: a.E.Might(v, o, engine.ToChange), Delete: a.E.Might(v, o, engine.ToDelete)}
		}
		whole, err := a.E.Catalog().Object(o.Name)
		if err != nil {
			return nil, err
		}
		for _, f := range whole.Fields {
			if f.Place != nil && !a.E.Access.Place(v, f.Place.ID) {
				continue
			}
			switch a.E.Access.Field(v, f) {
			case "read_only":
				one.ReadOnly = append(one.ReadOnly, f.Name)
			case "hidden":
				one.Hidden = append(one.Hidden, f.Name)
			}
		}
		objects[i] = one
	}
	alone, err := a.alone(r.Context())
	if err != nil {
		return nil, err
	}
	sample, came, err := a.E.SampleState(r.Context())
	if err != nil {
		return nil, err
	}
	lang, chosen := a.language(r, v)
	mine, err := a.mine(r.Context(), v)
	if err != nil {
		return nil, err
	}
	me := map[string]any{"id": v.ID, "name": v.Name, "roles": v.Roles, "teams": v.Teams, "is_admin": v.Admin, "language": lang, "language_chosen": chosen}
	for _, name := range append(names(a.settings), "home_app", "emoji", "look", "time_zone") {
		me[name] = mine[name]
	}
	if me["csv_separator"], err = a.separator(v, r); err != nil {
		return nil, err
	}
	if me["starred_views"], err = a.E.Starred(r.Context(), v, "view"); err != nil {
		return nil, err
	}
	if me["view_columns"], err = a.E.ViewColumns(r.Context(), v); err != nil {
		return nil, err
	}
	out := map[string]any{
		"objects": objects, "pipelines": c.Pipelines, "tabs": c.Tabs, "company": c.Company,
		"me": me, "alone": alone, "sample": sample, "sample_state": came, "keys": a.E.KeyPattern(), "linked": a.E.LinkedApps(),
	}
	if a.installs {
		used, err := a.used(r.Context(), v)
		if err != nil {
			return nil, err
		}
		out["installs"] = map[string]bool{"offer": used}
	}
	return out, nil
}

func (a *App) follow(v *engine.Viewer, r *http.Request) (any, error) {
	person := v.ID
	if r.PathValue("person") != "" {
		person, _ = strconv.ParseInt(r.PathValue("person"), 10, 64)
	}
	if r.Method != http.MethodGet {
		if err := a.E.Follow(r.Context(), v, r.PathValue("object"), ID(r), person, r.Method == http.MethodPost); err != nil {
			return nil, err
		}
	}
	all, err := a.E.Followers(r.Context(), v, r.PathValue("object"), ID(r))
	return map[string]bool{"following": slices.ContainsFunc(all, func(f engine.Follower) bool { return f.ID == person })}, err
}

func (a *App) screenRoutes(on shared) {
	on.Get("/api/events", a.Live.serve)
	on.Get("/api/catalog", a.As(a.catalog))
	on.Get("/api/records/{object}/{id}/follow", a.As(a.follow))
	on.Post("/api/records/{object}/{id}/follow", a.As(a.follow))
	on.Delete("/api/records/{object}/{id}/follow", a.As(a.follow))
	on.Post("/api/records/{object}/{id}/followers/{person}", a.As(a.follow))
	on.Delete("/api/records/{object}/{id}/followers/{person}", a.As(a.follow))
}
