package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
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

// itsDoors are the roads of linked apps' own that one takes with nobody there: it tells of its records, links what a flow of its made,
// asks what flows may do here, hears no more of a record it showed, and says for whom it rings.
var itsDoors = []string{"POST /api/bound", "POST /api/bound/{object}/{id}", "GET /api/bound/tools", "POST /api/cards/heard", "POST /api/cards/watch", "POST /api/bell/carried"}

func (a *App) Viewer(r *http.Request) (*engine.Viewer, error) {
	if v, ok := r.Context().Value(machineKey{}).(*engine.Viewer); ok {
		return v, nil
	}
	if m := kit.CurrentMachine(r); m != nil {
		if !a.forMachines(r.Method, r.URL.Path) && !isAmong(itsDoors, r.Method, r.URL.Path) {
			return nil, engine.Refusing(http.StatusForbidden, i18n.T("bond.nobody", "A linked app may not do this with nobody there."))
		}
		return a.E.LinkedApp(m.App), nil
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
	through := u.Agent
	if through == "" && u.Via != "" {
		through = a.E.LinkedApp(u.Via).Name
	}
	return a.seenAs(r.Context(), u.Number, u.Name, u.Email, through, roles, owner)
}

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

func (a *App) seenAs(ctx context.Context, number int64, name, email, agent string, roles []string, owner bool) (*engine.Viewer, error) {
	if len(roles) == 0 {
		roles = []string{a.fallback}
	}
	v := &engine.Viewer{ID: number, Name: name, Email: email, Roles: roles, Admin: owner || slices.Contains(roles, "admin"), Through: agent}
	var teams, mates string
	if err := a.E.Reader(ctx).QueryRowContext(ctx, `SELECT (SELECT json_group_array(group_id) FROM _user_group WHERE user_id = ?1),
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
	return v, a.E.Joins(ctx, v)
}

func (a *App) alone(ctx context.Context) (bool, error) {
	n, err := a.People(ctx)
	return n < 2, err
}

func (a *App) People(ctx context.Context) (n int, err error) {
	err = a.DB.QueryRowContext(ctx, `SELECT count(*) FROM _user WHERE gone_at IS NULL`).Scan(&n)
	return n, err
}

// away is how long someone is gone before what they open next is a visit of its own.
const away = 4 * time.Hour

// visited writes down that someone came, or was here until now: a page can stand open longer than away.
func (a *App) visited(v *engine.Viewer, comes bool) {
	if v.Self() == 0 || v.Through != "" {
		return
	}
	now := a.E.Now()
	query, args := `UPDATE user_seen SET last_at = ?2 WHERE user_id = ?1`, []any{v.ID, now.UTC().Format(engine.Stamp)}
	if comes {
		query, args = `INSERT INTO user_seen (user_id, first_at, last_at, came_at) VALUES (?1, ?2, ?2, ?2)
		ON CONFLICT (user_id) DO UPDATE SET last_at = excluded.last_at, came_at = iif(last_at < ?3, excluded.came_at, coalesce(came_at, first_at)),
		came_before_at = iif(last_at < ?3, coalesce(came_at, first_at), came_before_at)`, append(args, now.Add(-away).UTC().Format(engine.Stamp))
	}
	if _, err := a.DB.Exec(query, args...); err != nil {
		log.Printf("writing down a visit: %v", err)
	}
}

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
				out = append(out, Place{Kind: "person", Name: strconv.FormatInt(id, 10), Label: name, Within: "People", Glyph: "person", Line: i18n.T("launcher.about.person", "What they may do, and why")})
				break
			}
		}
	}
	return out, rows.Err()
}

func (a *App) person(ctx context.Context, id int64) (*engine.Viewer, error) {
	var name, email, held string
	var owner bool
	if err := a.E.Reader(ctx).QueryRowContext(ctx, `SELECT name, email, is_owner, (SELECT json_group_array(role) FROM _user_role WHERE user_id = _user.id) FROM _user WHERE id = ?`, id).
		Scan(&name, &email, &owner, &held); err != nil {
		return nil, err
	}
	var roles []string
	if err := json.Unmarshal([]byte(held), &roles); err != nil {
		return nil, err
	}
	return a.seenAs(ctx, id, name, email, "", roles, owner)
}
