package app

import (
	"net/http"

	base "github.com/llocal-app/crm/base/engine"

	"llocal.app/kit"
)

// What the screens ask beyond the records themselves: for each object what the person may
// do, so that what they may not do is absent rather than refused; and Follow.

type may struct {
	Create bool `json:"create"`
	Change bool `json:"change"`
	Delete bool `json:"delete"`
}

type seen struct {
	*base.Object
	May      may      `json:"may"`
	ReadOnly []string `json:"read_only"` // fields they read and may not change
	Hidden   []string `json:"hidden"`    // fields they may not see, by name only
}

// catalog is everything a screen needs to draw any object: the objects the person may read
// with their fields, sections, views and related lists and what they may do with each, the
// tabs, the pipelines, the company's settings, the person, and whether they are the only one.
func (a *api) catalog(v *base.Viewer, r *http.Request) (any, error) {
	c := a.e.For(v)
	objects := make([]seen, len(c.Objects))
	for i, o := range c.Objects {
		reach := a.e.Access.Reach(v, o, true)
		one := seen{Object: o, ReadOnly: []string{}, Hidden: []string{}, May: may{
			Create: a.e.Access.May(v, o, "create"), Delete: a.e.Access.May(v, o, "delete"),
			Change: reach.All || len(reach.Users) > 0 || len(reach.Teams) > 0,
		}}
		whole, err := a.e.Catalog().Object(o.Name)
		if err != nil {
			return nil, err
		}
		for _, f := range whole.Fields {
			switch a.e.Access.Field(v, f) {
			case "read_only":
				one.ReadOnly = append(one.ReadOnly, f.Name)
			case "hidden":
				one.Hidden = append(one.Hidden, f.Name)
			}
		}
		objects[i] = one
	}
	alone, err := a.people.alone(r.Context())
	if err != nil {
		return nil, err
	}
	sample, err := a.e.SampleIn(r.Context())
	if err != nil {
		return nil, err
	}
	lang, chosen := a.language(r, v)
	mine, err := a.mySettings(v, r)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"objects": objects, "pipelines": c.Pipelines, "tabs": c.Tabs, "company": c.Company,
		"me": me{v.ID, v.Name, v.Roles, v.Teams, v.Admin, lang, chosen, mine.(settings).HomeApp, mine.(settings).QueueTeam}, "alone": alone,
		"sample": sample,
	}, nil
}

// follow says whether the person follows a record they may read, and with POST or DELETE
// makes it so.
func (a *api) follow(v *base.Viewer, r *http.Request) (any, error) {
	if _, err := a.e.Get(r.Context(), v, r.PathValue("object"), id(r), []string{"id"}); err != nil {
		return nil, err
	}
	var err error
	switch r.Method {
	case http.MethodPost:
		_, err = a.people.db.ExecContext(r.Context(), `INSERT INTO follower (record_id, user_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, id(r), v.ID)
	case http.MethodDelete:
		_, err = a.people.db.ExecContext(r.Context(), `DELETE FROM follower WHERE record_id = ? AND user_id = ?`, id(r), v.ID)
	}
	if err != nil {
		return nil, err
	}
	var following bool
	err = a.people.db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM follower WHERE record_id = ? AND user_id = ?)`, id(r), v.ID).Scan(&following)
	return map[string]bool{"following": following}, err
}

func screens(app *kit.App, a *api) {
	app.Get("/api/records/{object}/{id}/follow", a.as(a.follow))
	app.Post("/api/records/{object}/{id}/follow", a.as(a.follow))
	app.Delete("/api/records/{object}/{id}/follow", a.as(a.follow))
}
