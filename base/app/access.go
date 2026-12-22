package app

import (
	"cmp"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/llocal-app/crm/base/engine"

	"llocal.app/kit"
)

// What Setup's Access screen reads and changes, the audit of Setup, and a person's own
// settings. Who holds a role and who is in a team are given at llocal and only read here.

func (a *App) accessRoutes(on shared) {
	on.Get("/api/setup/access", a.As(a.accessSettings))
	on.Patch("/api/setup/access/objects/{object}", a.As(a.setObjectAccess))
	on.Patch("/api/setup/access/fields/{object}/{field}", a.As(a.setFieldAccess))
	on.Patch("/api/setup/access/teams/{id}", a.As(a.setTeamObjects))
	on.Post("/api/setup/people/{id}/hand-on", a.As(a.handOn))
	on.Get("/api/setup/audit", a.As(a.audit))
	on.Tool("GET /api/setup/access", kit.Tool{Name: "read_access", Title: "Read who may do what",
		Description: "For an Admin: {app}'s roles, who holds each and who is in each team (given at llocal, where people are added and given roles), what each role " +
			"may do with each object (create, read, edit, delete, view_all, modify_all), each object's default_access (edit: everyone changes every record; read: " +
			"everyone reads every record; private: its owner, its team, a Manager in a team with its owner, and those with view_all; parent: as the record it " +
			"belongs to), which fields are hidden or read_only for a role, which objects each team may hold, and for someone gone how many records they still have."})
	on.Tool("PATCH /api/setup/access/objects/{object}", kit.Tool{Name: "set_object_access", Title: "Change what roles may do with an object",
		Description: "For an Admin: an object's default_access, and for each role named the whole of what it may do with the object's records. Admin may always do " +
			"everything. A role that creates, edits, deletes or views all also reads; one that deletes also edits; one with modify_all also edits, deletes and " +
			"views all. Ask the person first: it changes what everyone holding the role sees.",
		Input: Args(Object, "default_access? string: edit, read or private", `rights? object: by role ({roles}), each `+
			`{"create": true, "read": true, "edit": true, "delete": false, "view_all": false, "modify_all": false}`)})
	on.Tool("PATCH /api/setup/access/fields/{object}/{field}", kit.Tool{Name: "set_field_access", Title: "Hide a field from a role, or make it read-only",
		Description: "For an Admin: for each role named, whether a field is hidden, read_only, or neither (an empty string). A hidden field is gone everywhere for " +
			"someone whose every role hides it, with whatever is worked out from it. Ask the person first.",
		Input: Args(Object, "field string: the field's name", `roles object: by role, "hidden", "read_only" or "" for neither, like {"viewer": "hidden"}`)})
	on.Tool("PATCH /api/setup/access/teams/{id}", kit.Tool{Name: "set_team_objects", Title: "Say which records a team may hold",
		Description: "For an Admin: the objects whose records a team may hold until someone takes them, the whole list. Teams themselves are made at llocal.",
		Input:       Args("id integer: the team's id, from read_access", "objects strings: the objects' names")})
	on.Tool("POST /api/setup/people/{id}/hand-on", kit.Tool{Name: "hand_on_records", Title: "Hand someone's records on",
		Description: "For an Admin: gives every record a person has, usually someone gone from llocal, to someone else who may open {app}, a slice at a time. " +
			"Ask the person first.",
		Input: Args("id integer: the person whose records they are, from read_access", "to integer: who takes them")})
	on.Tool("GET /api/setup/audit", kit.Tool{Name: "read_setup_audit", Title: "Read who changed Setup",
		Description: "For an Admin: who changed what in Setup and when, newest first, and through which AI connection if one: objects, fields, rules, access, people's records handed on.",
		Input:       Args("before? integer: the id of a line, for the lines before it", "limit? integer: how many, 100 at most")})
}

// peopleAt is where people are given their roles: on llocal, its People page for the app;
// anywhere else (llocal-dev's people file, or llocal-serve's one person) where the CRM runs.
func peopleAt() string {
	if u, err := url.Parse(os.Getenv("LLOCAL_URL")); err == nil && (u.Hostname() == "llocal.app" || strings.HasSuffix(u.Hostname(), ".llocal.app")) {
		return "llocal"
	}
	return "here"
}

type member struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	Email   string   `json:"email"`
	Owner   bool     `json:"is_owner"`
	GoneAt  *string  `json:"gone_at"`
	Roles   []string `json:"roles"`
	Teams   []int64  `json:"teams"`
	Records *int64   `json:"records,omitempty"` // for someone gone: what they still have, to hand on
	Seen    *string  `json:"seen_at"`           // when they last opened the CRM; null, never
}

type team struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	Members []int64  `json:"members"`
	Objects []string `json:"objects"` // whose records it may hold
}

// accessSettings is the Access screen: the roles, who holds each and who is in each team, as
// llocal gives them; what each role may do with each object and field; and the teams'
// objects. For an Admin.
func (a *App) accessSettings(v *engine.Viewer, r *http.Request) (any, error) {
	settings, err := a.E.Settings(v)
	if err != nil {
		return nil, err
	}
	people, teams := []member{}, []team{}
	rows, err := a.DB.QueryContext(r.Context(), `SELECT u.id, u.name, u.email, u.is_owner, u.gone_at,
		(SELECT json_group_array(role) FROM (SELECT role FROM _user_role WHERE user_id = u.id ORDER BY role)),
		(SELECT json_group_array(group_id) FROM _user_group WHERE user_id = u.id), s.last_at
		FROM _user u LEFT JOIN user_seen s ON s.user_id = u.id ORDER BY u.gone_at IS NOT NULL, u.name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var gone []int64
	for rows.Next() {
		var m member
		var roles, groups string
		if err := rows.Scan(&m.ID, &m.Name, &m.Email, &m.Owner, &m.GoneAt, &roles, &groups, &m.Seen); err != nil {
			return nil, err
		}
		if err := cmp.Or(json.Unmarshal([]byte(roles), &m.Roles), json.Unmarshal([]byte(groups), &m.Teams)); err != nil {
			return nil, err
		}
		if m.GoneAt != nil {
			gone = append(gone, m.ID)
		}
		people = append(people, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	held, err := a.E.Holdings(r.Context(), v, gone)
	if err != nil {
		return nil, err
	}
	for i := range people {
		if n, ok := held[people[i].ID]; ok || people[i].GoneAt != nil {
			people[i].Records = &n
		}
	}
	groups, err := a.DB.QueryContext(r.Context(), `SELECT g.id, g.name, (SELECT json_group_array(user_id) FROM _user_group WHERE group_id = g.id)
		FROM _group g WHERE g.gone_at IS NULL ORDER BY g.name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer groups.Close()
	for groups.Next() {
		var t team
		var members string
		if err := groups.Scan(&t.ID, &t.Name, &members); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(members), &t.Members); err != nil {
			return nil, err
		}
		t.Objects = []string{}
		for _, o := range settings.Objects {
			if slices.Contains(o.Teams, t.ID) {
				t.Objects = append(t.Objects, o.Object)
			}
		}
		teams = append(teams, t)
	}
	alone, err := a.alone(r.Context())
	return map[string]any{"alone": alone, "people_at": peopleAt(), "roles": a.roles, "people": people, "teams": teams, "objects": settings.Objects}, cmp.Or(groups.Err(), err)
}

func (a *App) setObjectAccess(v *engine.Viewer, r *http.Request) (any, error) {
	var in engine.ObjectAccess
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	return nil, a.E.SetObjectAccess(r.Context(), v, r.PathValue("object"), in)
}

func (a *App) setFieldAccess(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Roles map[string]string `json:"roles"`
	}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	return nil, a.E.SetFieldAccess(r.Context(), v, r.PathValue("object"), r.PathValue("field"), in.Roles)
}

func (a *App) setTeamObjects(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Objects []string `json:"objects"`
	}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	return nil, a.E.SetTeamObjects(r.Context(), v, ID(r), in.Objects)
}

func (a *App) handOn(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		To int64 `json:"to"`
	}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	return nil, a.E.HandOn(r.Context(), v, ID(r), in.To)
}

func (a *App) audit(v *engine.Viewer, r *http.Request) (any, error) {
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	return a.E.Audit(r.Context(), v, before, limit)
}
