package engine

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/i18n"
)

// Business hours, for an Admin: the schedules the company keeps, each a name, a time zone, a
// week and the holidays it keeps; the default, which a case counts in when its team has none;
// and which schedule each team's cases take. A change to a schedule works out again, a slice
// at a time, only the clocks that count in it.

// Schedule is a set of business hours as Setup shows it: what it is, and what uses it.
type Schedule struct {
	ID       int64        `json:"id"`
	Name     string       `json:"name"`
	Zone     string       `json:"time_zone"`
	Week     []base.Hours `json:"week"`
	Default  bool         `json:"is_default"`
	Holidays []int64      `json:"holiday_ids"`
	Teams    []int64      `json:"team_ids"`   // the teams whose cases take it
	Rules    []base.Named `json:"rules"`      // the response times that name it
	Open     int64        `json:"open_cases"` // open cases with a clock that counts in it
}

// Schedules are the company's business hours, the default first.
func (e *Engine) Schedules(ctx context.Context, v *base.Viewer) ([]Schedule, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return nil, err
	}
	out := []Schedule{}
	at := map[int64]*Schedule{}
	err := base.Each(ctx, e.DB(), `SELECT b.id, b.name, b.time_zone, b.id IS c.business_hours_id,
		  (SELECT count(DISTINCT t.case_id) FROM sla_timer t JOIN support_case k ON k.id = t.case_id LEFT JOIN sla_policy p ON p.id = t.sla_policy_id WHERE t.met_at IS NULL AND `+countsIn+` = b.id)
		FROM business_hours b, company c WHERE b.is_booking = 0 ORDER BY b.id IS NOT c.business_hours_id, b.name`, nil, func(rows *sql.Rows) error {
		s := Schedule{Week: []base.Hours{}, Holidays: []int64{}, Teams: []int64{}, Rules: []base.Named{}}
		err := rows.Scan(&s.ID, &s.Name, &s.Zone, &s.Default, &s.Open)
		out = append(out, s)
		return err
	})
	for i := range out {
		at[out[i].ID] = &out[i]
	}
	// Each part a row at a time: the business hours it belongs to, then what it adds to them.
	for _, part := range []struct {
		query string
		take  func(rows *sql.Rows) error
	}{
		{`SELECT business_hours_id, weekday, from_minute, to_minute FROM business_hours_interval ORDER BY weekday, from_minute`, func(rows *sql.Rows) error {
			var id int64
			var h base.Hours
			err := rows.Scan(&id, &h.Weekday, &h.From, &h.To)
			if s := at[id]; s != nil {
				s.Week = append(s.Week, h)
			}
			return err
		}},
		{`SELECT x.business_hours_id, x.holiday_id FROM holiday_hours x JOIN holiday h ON h.id = x.holiday_id ORDER BY h.start_date`, func(rows *sql.Rows) error {
			var id, holiday int64
			err := rows.Scan(&id, &holiday)
			if s := at[id]; s != nil {
				s.Holidays = append(s.Holidays, holiday)
			}
			return err
		}},
		{`SELECT business_hours_id, team_id FROM team_hours ORDER BY team_id`, func(rows *sql.Rows) error {
			var id, team int64
			err := rows.Scan(&id, &team)
			if s := at[id]; s != nil {
				s.Teams = append(s.Teams, team)
			}
			return err
		}},
		{`SELECT business_hours_id, id, name FROM sla_policy WHERE business_hours_id IS NOT NULL AND is_all_day = 0 ORDER BY position, id`, func(rows *sql.Rows) error {
			var id int64
			var r base.Named
			err := rows.Scan(&id, &r.ID, &r.Name)
			if s := at[id]; s != nil {
				s.Rules = append(s.Rules, r)
			}
			return err
		}},
	} {
		if err != nil {
			break
		}
		err = base.Each(ctx, e.DB(), part.query, nil, part.take)
	}
	return out, err
}

// SaveSchedule makes business hours, or with an id changes one's name, time zone and week. The
// first a company makes is its default.
func (e *Engine) SaveSchedule(ctx context.Context, v *base.Viewer, s Schedule) (int64, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return 0, err
	}
	if s.Name = strings.TrimSpace(s.Name); s.Name == "" || len(s.Name) > 80 {
		return 0, base.RefusingOn("name", i18n.T("hours.name", "Business hours have a name, of 80 characters at most."))
	}
	// A booking page keeps its own hours under a name of this shape.
	if strings.HasPrefix(s.Name, "Booking page ") {
		return 0, base.RefusingOn("name", i18n.T("hours.taken", "Other business hours have this name."))
	}
	if _, err := time.LoadLocation(s.Zone); err != nil || s.Zone == "" || s.Zone == "Local" {
		return 0, base.RefusingOn("time_zone", i18n.T("hours.zone", "A time zone is a name like America/Denver."))
	}
	for _, h := range s.Week {
		if h.Weekday < 0 || h.Weekday > 6 || h.From < 0 || h.To > 1440 || h.To <= h.From {
			return 0, base.RefusingOn("week", i18n.T("hours.week", "Each day’s hours end after they start."))
		}
	}
	id := s.ID
	err := e.write(ctx, v, func(w *work) error {
		var err error
		if id == 0 {
			err = w.Tx.QueryRowContext(w.Ctx, `INSERT INTO business_hours (name, time_zone) VALUES (?, ?) RETURNING id`, s.Name, s.Zone).Scan(&id)
		} else {
			var res sql.Result
			if res, err = w.Tx.ExecContext(w.Ctx, `UPDATE business_hours SET name = ?, time_zone = ? WHERE id = ? AND is_booking = 0`, s.Name, s.Zone, id); err == nil {
				if n, _ := res.RowsAffected(); n == 0 {
					return base.Refusing(404, i18n.T("hours.none", "There are no such business hours."))
				}
			}
		}
		if err != nil && strings.Contains(err.Error(), "UNIQUE") {
			return base.RefusingOn("name", i18n.T("hours.taken", "Other business hours have this name."))
		} else if err != nil {
			return err
		}
		if err := w.Exec(`DELETE FROM business_hours_interval WHERE business_hours_id = ?`, id); err != nil {
			return err
		}
		for _, h := range s.Week {
			if err := w.Exec(`INSERT INTO business_hours_interval (business_hours_id, weekday, from_minute, to_minute) VALUES (?, ?, ?, ?)`, id, h.Weekday, h.From, h.To); err != nil {
				return base.RefusingOn("week", i18n.T("hours.twice", "Two of a day’s hours start at the same minute."))
			}
		}
		if err := w.Exec(`UPDATE company SET business_hours_id = coalesce(business_hours_id, ?)`, id); err != nil {
			return err
		}
		if err := w.Audit("hours", map[bool]string{true: "made", false: "changed"}[s.ID == 0], s.Name, map[string]any{"time_zone": s.Zone, "week": s.Week}); err != nil {
			return err
		}
		return e.Queue(w.Ctx, w.Tx, "sla_again", strconv.FormatInt(id, 10), e.Now())
	})
	return id, err
}

// MakeDefault makes business hours the company's: a case whose team has none counts in them.
func (e *Engine) MakeDefault(ctx context.Context, v *base.Viewer, id int64) error {
	if err := base.OnlyAdmin(v); err != nil {
		return err
	}
	return e.write(ctx, v, func(w *work) error {
		var name string
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT name FROM business_hours WHERE id = ? AND is_booking = 0`, id).Scan(&name); err != nil {
			return base.CmpErr(base.Ignore(err, sql.ErrNoRows), base.Refusing(404, i18n.T("hours.none", "There are no such business hours.")))
		}
		if err := w.Exec(`UPDATE company SET business_hours_id = ?`, id); err != nil {
			return err
		}
		if err := w.Audit("hours", "changed", name, map[string]any{"is_default": true}); err != nil {
			return err
		}
		return e.Queue(w.Ctx, w.Tx, "sla_again", strconv.FormatInt(id, 10), e.Now())
	})
}

// RemoveSchedule removes business hours that are not the default. The cases that count in them
// count in the default from then on, a team that used them takes the default, and a response
// time that named them counts each case's own; their clocks are worked out again.
func (e *Engine) RemoveSchedule(ctx context.Context, v *base.Viewer, id int64) error {
	if err := base.OnlyAdmin(v); err != nil {
		return err
	}
	return e.write(ctx, v, func(w *work) error {
		var name string
		var isDefault bool
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT name, id IS (SELECT business_hours_id FROM company) FROM business_hours WHERE id = ? AND is_booking = 0`, id).Scan(&name, &isDefault); err != nil {
			return base.CmpErr(base.Ignore(err, sql.ErrNoRows), base.Refusing(404, i18n.T("hours.none", "There are no such business hours.")))
		}
		if isDefault {
			return base.Refusing(400, i18n.T("hours.default_stays", "These are the default hours. Make others the default first."))
		}
		if err := w.Exec(`UPDATE support_case SET business_hours_id = (SELECT business_hours_id FROM company), is_hours_chosen = 0 WHERE business_hours_id = ?`, id); err != nil {
			return err
		}
		if err := w.Exec(`DELETE FROM business_hours WHERE id = ?`, id); err != nil {
			return err
		}
		if err := w.Audit("hours", "removed", name, map[string]any{}); err != nil {
			return err
		}
		return e.Queue(w.Ctx, w.Tx, "sla_again", "", e.Now())
	})
}

// SetTeamHours gives a team's cases business hours to count in from now on, or with none the
// default. A case already made keeps its own until it is handed to another team.
func (e *Engine) SetTeamHours(ctx context.Context, v *base.Viewer, team int64, hours *int64) error {
	if err := base.OnlyAdmin(v); err != nil {
		return err
	}
	return e.write(ctx, v, func(w *work) error {
		var name string
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT name FROM _group WHERE id = ? AND gone_at IS NULL`, team).Scan(&name); err != nil {
			return base.CmpErr(base.Ignore(err, sql.ErrNoRows), base.Refusing(404, i18n.T("hours.no_team", "There’s no such team.")))
		}
		if hours == nil {
			if err := w.Exec(`DELETE FROM team_hours WHERE team_id = ?`, team); err != nil {
				return err
			}
			return w.Audit("hours", "changed", name, map[string]any{"business_hours_id": nil})
		}
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT 1 FROM business_hours WHERE id = ? AND is_booking = 0`, *hours).Scan(new(int)); err != nil {
			return base.CmpErr(base.Ignore(err, sql.ErrNoRows), base.RefusingOn("business_hours_id", i18n.T("hours.none", "There are no such business hours.")))
		}
		if err := w.Exec(`INSERT INTO team_hours (team_id, business_hours_id) VALUES (?, ?) ON CONFLICT (team_id) DO UPDATE SET business_hours_id = excluded.business_hours_id`, team, *hours); err != nil {
			return err
		}
		return w.Audit("hours", "changed", name, map[string]any{"business_hours_id": *hours})
	})
}
