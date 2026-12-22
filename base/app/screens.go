package app

import (
	"net/http"

	"github.com/llocal-app/crm/base/engine"
)

// What the screens ask beyond the records themselves: for each object what the person may
// do, so that what they may not do is absent rather than refused; and Follow.

type may struct {
	Create bool `json:"create"`
	Change bool `json:"change"`
	Delete bool `json:"delete"`
}

type drawn struct {
	*engine.Object
	May      may      `json:"may"`
	ReadOnly []string `json:"read_only"` // fields they read and may not change
	Hidden   []string `json:"hidden"`    // fields they may not see, by name only
}

// catalog is everything a screen needs to draw any object: the objects the person may read
// with their fields, sections, views and related lists and what they may do with each, the
// tabs, the pipelines, the company's settings, the person, and whether they are the only one.
func (a *App) catalog(v *engine.Viewer, r *http.Request) (any, error) {
	c := a.E.For(v)
	objects := make([]drawn, len(c.Objects))
	for i, o := range c.Objects {
		reach := a.E.Access.Reach(v, o, true)
		one := drawn{Object: o, ReadOnly: []string{}, Hidden: []string{}, May: may{
			Create: a.E.Access.May(v, o, "create"), Delete: a.E.Access.May(v, o, "delete"),
			Change: reach.All || len(reach.Users) > 0 || len(reach.Teams) > 0,
		}}
		whole, err := a.E.Catalog().Object(o.Name)
		if err != nil {
			return nil, err
		}
		for _, f := range whole.Fields {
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
	sample, err := a.E.SampleIn(r.Context())
	if err != nil {
		return nil, err
	}
	lang, chosen := a.language(r, v)
	mine, err := a.mine(r.Context(), v)
	if err != nil {
		return nil, err
	}
	me := map[string]any{"id": v.ID, "name": v.Name, "roles": v.Roles, "teams": v.Teams, "is_admin": v.Admin, "language": lang, "language_chosen": chosen}
	for _, name := range append(names(a.settings), "home_app") {
		me[name] = mine[name]
	}
	return map[string]any{
		"objects": objects, "pipelines": c.Pipelines, "tabs": c.Tabs, "company": c.Company,
		"me": me, "alone": alone, "sample": sample,
	}, nil
}

// follow says whether the person follows a record they may read, and with POST or DELETE
// makes it so.
func (a *App) follow(v *engine.Viewer, r *http.Request) (any, error) {
	if _, err := a.E.Get(r.Context(), v, r.PathValue("object"), ID(r), []string{"id"}); err != nil {
		return nil, err
	}
	var err error
	switch r.Method {
	case http.MethodPost:
		_, err = a.DB.ExecContext(r.Context(), `INSERT INTO follower (record_id, user_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, ID(r), v.ID)
	case http.MethodDelete:
		_, err = a.DB.ExecContext(r.Context(), `DELETE FROM follower WHERE record_id = ? AND user_id = ?`, ID(r), v.ID)
	}
	if err != nil {
		return nil, err
	}
	var following bool
	err = a.DB.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM follower WHERE record_id = ? AND user_id = ?)`, ID(r), v.ID).Scan(&following)
	return map[string]bool{"following": following}, err
}

func (a *App) screenRoutes(on shared) {
	on.Get("/api/events", a.Live.serve)
	on.Get("/api/catalog", a.As(a.catalog))
	on.Get("/api/records/{object}/{id}/follow", a.As(a.follow))
	on.Post("/api/records/{object}/{id}/follow", a.As(a.follow))
	on.Delete("/api/records/{object}/{id}/follow", a.As(a.follow))
}
