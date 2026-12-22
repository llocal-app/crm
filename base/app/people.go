package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"

	"llocal.app/kit"
	"llocal.app/kit/recipe"
)

// The people who may open the CRM, their roles and their teams are the kit's: it keeps them
// in _user, _user_role, _group and _user_group, filled by llocal, and hands over the person
// signed in with their number and roles. This file only reads them.

// viewer is the person signed in, as the engine knows them, or a machine by its key (the API
// at /api/v1): nil for nobody, and for someone
// llocal has since said is gone. Their roles are as llocal last said: what the kit recorded
// from their identity as the request came in, or from the roster since, for a stream opened
// earlier. An Admin may read the CRM as one role sees it, with ?as_role=sales, to check what
// Setup gives it: as one of the people who hold it.
func (a *App) Viewer(r *http.Request) (*engine.Viewer, error) {
	if v, ok := r.Context().Value(machineKey{}).(*engine.Viewer); ok {
		return v, nil
	}
	u := kit.CurrentUser(r)
	if u == nil {
		return nil, nil
	}
	roles, owner := u.Roles, u.Owner
	if u.Number != 0 {
		var gone bool
		var held string
		if err := a.DB.QueryRowContext(r.Context(), `SELECT is_owner, gone_at IS NOT NULL, (SELECT json_group_array(role) FROM _user_role WHERE user_id = _user.id)
			FROM _user WHERE id = ?`, u.Number).Scan(&owner, &gone, &held); err != nil || gone {
			return nil, err
		}
		if err := json.Unmarshal([]byte(held), &roles); err != nil {
			return nil, err
		}
	}
	if role := r.URL.Query().Get("as_role"); role != "" {
		switch {
		case !owner && !slices.Contains(roles, "admin"):
			return nil, engine.Refusing(http.StatusForbidden, i18n.T("as_role.admin", "Only an Admin sees {app} as a role sees it."))
		case u.Agent != "":
			return nil, engine.Refusing(http.StatusBadRequest, i18n.T("as_role.screen", "Seeing {app} as a role is for an Admin at a screen: leave as_role out."))
		case r.Method != http.MethodGet:
			return nil, engine.Refusing(http.StatusBadRequest, i18n.T("as_role.reads", "Seeing {app} as a role only reads: leave as_role out to change anything."))
		case !slices.ContainsFunc(a.roles, func(x recipe.Role) bool { return x.Name == role }):
			return nil, engine.Refusing(http.StatusBadRequest, i18n.T("as_role.none", "{role} is not one of {app}'s roles.", "role", role))
		}
		return a.holder(r.Context(), role)
	}
	return a.seenAs(r.Context(), u.Number, u.Name, u.Email, u.Agent, roles, owner)
}

// holder is someone who holds the role, with that role alone: "their own" records are then a
// holder's own, never the Admin's who asks. The first by name who holds nothing more (no
// other role, not Admin, not the owner); nobody holding it is a person with no records and
// no teams, as someone given the role tomorrow would start.
func (a *App) holder(ctx context.Context, role string) (*engine.Viewer, error) {
	var number int64
	var name, email string
	err := a.DB.QueryRowContext(ctx, `SELECT id, name, email FROM _user u WHERE gone_at IS NULL AND NOT is_owner
		AND NOT EXISTS (SELECT 1 FROM _user_role WHERE user_id = u.id AND role = 'admin')
		AND (EXISTS (SELECT 1 FROM _user_role WHERE user_id = u.id AND role = ?1) OR ?1 = ?2 AND NOT EXISTS (SELECT 1 FROM _user_role WHERE user_id = u.id))
		ORDER BY (SELECT count(*) FROM _user_role WHERE user_id = u.id), name COLLATE NOCASE LIMIT 1`, role, a.fallback).Scan(&number, &name, &email)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	v, err := a.seenAs(ctx, number, name, email, "", []string{role}, false)
	if v != nil {
		v.AsRole = true
	}
	return v, err
}

// as is a person with these roles, and their teams: for a Manager, with everyone who shares
// one, whose records they read under private.
func (a *App) seenAs(ctx context.Context, number int64, name, email, agent string, roles []string, owner bool) (*engine.Viewer, error) {
	if len(roles) == 0 {
		roles = []string{a.fallback}
	}
	v := &engine.Viewer{ID: number, Name: name, Email: email, Roles: roles, Admin: owner || slices.Contains(roles, "admin"), Through: agent}
	var teams, mates string
	if err := a.DB.QueryRowContext(ctx, `SELECT (SELECT json_group_array(group_id) FROM _user_group WHERE user_id = ?1),
		(SELECT json_group_array(DISTINCT b.user_id) FROM _user_group a JOIN _user_group b ON b.group_id = a.group_id AND b.user_id <> ?1 WHERE a.user_id = ?1)`,
		number).Scan(&teams, &mates); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(teams), &v.Teams); err != nil {
		return nil, err
	}
	if slices.Contains(roles, "manager") {
		if err := json.Unmarshal([]byte(mates), &v.Mates); err != nil {
			return nil, err
		}
	}
	return v, nil
}

// alone says the CRM has one person: run by itself, or with nobody let in but its owner.
// Then nothing about access is drawn anywhere.
func (a *App) alone(ctx context.Context) (bool, error) {
	n, err := a.People(ctx)
	return n < 2, err
}

// present is how many people may open the CRM now.
func (a *App) People(ctx context.Context) (n int, err error) {
	err = a.DB.QueryRowContext(ctx, `SELECT count(*) FROM _user WHERE gone_at IS NULL`).Scan(&n)
	return n, err
}

// seen notes that a person has the CRM open: the page asks for due work each minute it is
// open. An agent working as them is not them visiting.
func (a *App) visited(ctx context.Context, v *engine.Viewer, at time.Time) error {
	if v == nil || v.ID == 0 || v.Through != "" {
		return nil
	}
	_, err := a.DB.ExecContext(ctx, `INSERT INTO user_seen (user_id, first_at, last_at) VALUES (?1, ?2, ?2)
		ON CONFLICT (user_id) DO UPDATE SET last_at = excluded.last_at`, v.ID, at.UTC().Format(engine.Stamp))
	return err
}

// named are the colleagues a word of whose name starts with what was typed, for an Admin's
// "Search or go to": each opens their page in Setup's People.
func (a *App) colleagues(ctx context.Context, typed string) ([]Place, error) {
	typed = strings.ToLower(strings.TrimSpace(typed))
	if typed == "" {
		return nil, nil
	}
	rows, err := a.DB.QueryContext(ctx, `SELECT id, name FROM _user WHERE gone_at IS NULL AND name <> '' ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Place
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		for _, w := range append([]string{name}, strings.Fields(name)...) {
			if strings.HasPrefix(strings.ToLower(w), typed) {
				out = append(out, Place{Kind: "person", Name: strconv.FormatInt(id, 10), Label: name, Within: "People"})
				break
			}
		}
	}
	return out, rows.Err()
}

// number is a colleague as the engine knows them, by their number: their roles and teams as
// llocal last said. A mention asks whether they may read what it is on.
func (a *App) person(ctx context.Context, id int64) (*engine.Viewer, error) {
	var name, email, held string
	var owner bool
	if err := a.DB.QueryRowContext(ctx, `SELECT name, email, is_owner, (SELECT json_group_array(role) FROM _user_role WHERE user_id = _user.id) FROM _user WHERE id = ?`, id).
		Scan(&name, &email, &owner, &held); err != nil {
		return nil, err
	}
	var roles []string
	if err := json.Unmarshal([]byte(held), &roles); err != nil {
		return nil, err
	}
	return a.seenAs(ctx, id, name, email, "", roles, owner)
}
