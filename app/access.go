package app

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"

	"llocal.app/kit"

	"github.com/llocal-app/crm/base/i18n"
)

// What Setup's Access screen reads and changes, the audit of Setup, and a person's own
// settings. Who holds a role and who is in a team are given at llocal and only read here.

func access(app *kit.App, a *api) {
	app.Get("/api/setup/access", a.as(a.accessSettings))
	app.Patch("/api/setup/access/objects/{object}", a.as(a.setObjectAccess))
	app.Patch("/api/setup/access/fields/{object}/{field}", a.as(a.setFieldAccess))
	app.Patch("/api/setup/access/teams/{id}", a.as(a.setTeamObjects))
	app.Post("/api/setup/people/{id}/hand-on", a.as(a.handOn))
	app.Get("/api/setup/audit", a.as(a.audit))
	app.Get("/api/me/settings", a.as(a.mySettings))
	app.Patch("/api/me/settings", a.as(a.changeMySettings))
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
func (a *api) accessSettings(v *base.Viewer, r *http.Request) (any, error) {
	settings, err := a.e.Settings(v)
	if err != nil {
		return nil, err
	}
	people, teams := []member{}, []team{}
	rows, err := a.people.db.QueryContext(r.Context(), `SELECT u.id, u.name, u.email, u.is_owner, u.gone_at,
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
		if err := cmpErr(json.Unmarshal([]byte(roles), &m.Roles), json.Unmarshal([]byte(groups), &m.Teams)); err != nil {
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
	held, err := a.e.Holdings(r.Context(), v, gone)
	if err != nil {
		return nil, err
	}
	for i := range people {
		if n, ok := held[people[i].ID]; ok || people[i].GoneAt != nil {
			people[i].Records = &n
		}
	}
	groups, err := a.people.db.QueryContext(r.Context(), `SELECT g.id, g.name, (SELECT json_group_array(user_id) FROM _user_group WHERE group_id = g.id)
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
	alone, err := a.people.alone(r.Context())
	return map[string]any{"alone": alone, "people_at": peopleAt(), "roles": a.people.roles, "people": people, "teams": teams, "objects": settings.Objects}, cmpErr(groups.Err(), err)
}

func cmpErr(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func (a *api) setObjectAccess(v *base.Viewer, r *http.Request) (any, error) {
	var in base.ObjectAccess
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	return nil, a.e.SetObjectAccess(r.Context(), v, r.PathValue("object"), in)
}

func (a *api) setFieldAccess(v *base.Viewer, r *http.Request) (any, error) {
	var in struct {
		Roles map[string]string `json:"roles"`
	}
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	return nil, a.e.SetFieldAccess(r.Context(), v, r.PathValue("object"), r.PathValue("field"), in.Roles)
}

func (a *api) setTeamObjects(v *base.Viewer, r *http.Request) (any, error) {
	var in struct {
		Objects []string `json:"objects"`
	}
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	return nil, a.e.SetTeamObjects(r.Context(), v, id(r), in.Objects)
}

func (a *api) handOn(v *base.Viewer, r *http.Request) (any, error) {
	var in struct {
		To int64 `json:"to"`
	}
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	return nil, a.e.HandOn(r.Context(), v, id(r), in.To)
}

func (a *api) audit(v *base.Viewer, r *http.Request) (any, error) {
	before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	return a.e.Audit(r.Context(), v, before, limit)
}

// settings are a person's own: theirs alone to read and set. Without a row, the defaults.
type settings struct {
	Away      bool              `json:"is_away"`
	TimeZone  *string           `json:"time_zone"` // nil: the company's
	Signature string            `json:"signature"`
	Notify    map[string]string `json:"notify"` // for each kind of notice: bell, mail, both or off
	HomeApp   string            `json:"home_app"`
	Language  *string           `json:"language"`      // nil: the browser's where offered, else the company's
	QueueTeam *int64            `json:"queue_team_id"` // the team the case queue shows; nil: every team
}

func (a *api) mySettings(v *base.Viewer, r *http.Request) (any, error) {
	s := settings{Notify: map[string]string{}, HomeApp: "sales"}
	// Until they choose, a person's home is the app their role works in: Service for support.
	if slices.Contains(v.Roles, "support") && !slices.Contains(v.Roles, "sales") {
		s.HomeApp = "service"
	}
	var notify, home string
	err := a.people.db.QueryRowContext(r.Context(), `SELECT is_away, time_zone, signature, notify, home_app, language, queue_team_id FROM user_setting WHERE user_id = ?`, v.ID).
		Scan(&s.Away, &s.TimeZone, &s.Signature, &notify, &home, &s.Language, &s.QueueTeam)
	s.HomeApp = cmp.Or(home, s.HomeApp)
	if err == nil {
		err = json.Unmarshal([]byte(notify), &s.Notify)
	}
	return s, ignoreNoRows(err)
}

// changeMySettings changes the settings given, of the person asking and nobody else.
func (a *api) changeMySettings(v *base.Viewer, r *http.Request) (any, error) {
	if v.ID == 0 {
		return nil, &base.Error{Status: http.StatusForbidden, Text: "Open the CRM once yourself before you set your own settings."}
	}
	now, err := a.mySettings(v, r)
	if err != nil {
		return nil, err
	}
	s := now.(settings)
	raw := map[string]json.RawMessage{}
	if err := sent(r, &raw); err != nil {
		return nil, err
	}
	var problems []base.FieldError
	for key, value := range raw {
		var bad string
		switch key {
		case "is_away":
			bad = unmarshal(value, &s.Away, "Away is true or false.")
		case "time_zone":
			if bad = unmarshal(value, &s.TimeZone, "A time zone is a name like America/Denver, or null for the company's."); bad == "" && s.TimeZone != nil {
				if _, err := time.LoadLocation(*s.TimeZone); err != nil || *s.TimeZone == "" || *s.TimeZone == "Local" {
					bad = "A time zone is a name like America/Denver, or null for the company's."
				}
			}
		case "signature":
			if bad = unmarshal(value, &s.Signature, "A signature is text."); bad == "" && len(s.Signature) > 4000 {
				bad = "A signature is 4,000 characters at most."
			}
		case "notify":
			if bad = unmarshal(value, &s.Notify, `What you are told about is each kind of notice with bell, mail, both or off: {"mention": "both"}.`); bad == "" {
				for kind, how := range s.Notify {
					if !slices.Contains([]string{"bell", "mail", "both", "off"}, how) || kind == "" {
						bad = `What you are told about is each kind of notice with bell, mail, both or off: {"mention": "both"}.`
					}
				}
			}
		case "home_app":
			if bad = unmarshal(value, &s.HomeApp, "Home is sales or service."); bad == "" && s.HomeApp != "sales" && s.HomeApp != "service" {
				bad = "Home is sales or service."
			}
		case "language":
			if bad = unmarshal(value, &s.Language, "A language is one the company offers, like en, or null for your browser's."); bad == "" && s.Language != nil {
				if co := a.e.Catalog().Company; !slices.Contains(co.Languages, *s.Language) && *s.Language != i18n.Pseudo && *s.Language != i18n.Mirror {
					bad = "A language is one the company offers, like en, or null for your browser's."
				}
			}
		case "queue_team_id":
			if bad = unmarshal(value, &s.QueueTeam, "The queue's team is a team that holds cases, or null for every team."); bad == "" && s.QueueTeam != nil {
				if o, _ := a.e.Catalog().Object("case"); o == nil || !slices.Contains(o.Teams, *s.QueueTeam) {
					bad = "The queue's team is a team that holds cases, or null for every team."
				}
			}
		default:
			bad = key + " is not a setting of yours. They are is_away, time_zone, signature, notify, home_app, language and queue_team_id."
		}
		if bad != "" {
			problems = append(problems, base.FieldError{Field: key, Text: bad})
		}
	}
	if len(problems) > 0 {
		slices.SortFunc(problems, func(x, y base.FieldError) int { return strings.Compare(x.Field, y.Field) })
		return nil, &base.Error{Status: http.StatusBadRequest, Fields: problems}
	}
	notify, _ := json.Marshal(s.Notify)
	_, err = a.people.db.ExecContext(r.Context(), `INSERT INTO user_setting (user_id, is_away, time_zone, signature, notify, home_app, language, queue_team_id, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id) DO UPDATE SET is_away = excluded.is_away, time_zone = excluded.time_zone, signature = excluded.signature,
		notify = excluded.notify, home_app = excluded.home_app, language = excluded.language, queue_team_id = excluded.queue_team_id, updated_at = excluded.updated_at`,
		v.ID, s.Away, s.TimeZone, s.Signature, string(notify), s.HomeApp, s.Language, s.QueueTeam, stamp(a.e.Now()))
	return s, err
}

func unmarshal(raw json.RawMessage, into any, bad string) string {
	if json.Unmarshal(raw, into) != nil {
		return bad
	}
	return ""
}

func ignoreNoRows(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}
