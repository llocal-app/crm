package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

type HoursUse struct {
	Changed func(ctx context.Context, q Queryer, hours int64) error
	Leaving func(w *Work, hours int64) error
}

func (e *Engine) HoursUse(u HoursUse) { e.hoursUse = u }

func (e *Engine) hoursChanged(ctx context.Context, q Queryer, hours ...int64) error {
	for _, h := range hours {
		if e.hoursUse.Changed == nil {
			return nil
		} else if err := e.hoursUse.Changed(ctx, q, h); err != nil {
			return err
		}
	}
	return nil
}

type Schedule struct {
	ID       int64   `json:"id"`
	Name     string  `json:"name"`
	Zone     string  `json:"time_zone"`
	Week     []Hours `json:"week"`
	Default  bool    `json:"is_default"`
	Holidays []int64 `json:"holiday_ids"`
	Teams    []int64 `json:"team_ids"`
}

func (e *Engine) Schedules(ctx context.Context, v *Viewer) ([]Schedule, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	out := []Schedule{}
	at := map[int64]*Schedule{}
	err := Each(ctx, e.db, `SELECT b.id, b.name, b.time_zone, b.id IS c.business_hours_id FROM business_hours b, company c WHERE b.is_booking = 0 ORDER BY b.id IS NOT c.business_hours_id, b.name`, nil, func(rows *sql.Rows) error {
		s := Schedule{Week: []Hours{}, Holidays: []int64{}, Teams: []int64{}}
		err := rows.Scan(&s.ID, &s.Name, &s.Zone, &s.Default)
		out = append(out, s)
		return err
	})
	for i := range out {
		at[out[i].ID] = &out[i]
	}
	for _, part := range []struct {
		query string
		take  func(rows *sql.Rows) error
	}{
		{`SELECT business_hours_id, weekday, from_minute, to_minute FROM business_hours_interval ORDER BY weekday, from_minute`, func(rows *sql.Rows) error {
			var id int64
			var h Hours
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
	} {
		if err != nil {
			break
		}
		err = Each(ctx, e.db, part.query, nil, part.take)
	}
	return out, err
}

func (e *Engine) SaveSchedule(ctx context.Context, v *Viewer, s Schedule) (int64, error) {
	if err := OnlyAdmin(v); err != nil {
		return 0, err
	}
	if s.Name = strings.TrimSpace(s.Name); s.Name == "" || len(s.Name) > 80 {
		return 0, RefusingOn("name", i18n.T("hours.name", "Business hours have a name, of 80 characters at most."))
	}
	if _, err := time.LoadLocation(s.Zone); err != nil || s.Zone == "" || s.Zone == "Local" {
		return 0, RefusingOn("time_zone", i18n.T("hours.zone", "A time zone is a name like America/Denver."))
	}
	for _, h := range s.Week {
		if h.Weekday < 0 || h.Weekday > 6 || h.From < 0 || h.To > 1440 || h.To <= h.From {
			return 0, RefusingOn("week", i18n.T("hours.week", "Each day’s hours end after they start."))
		}
	}
	id := s.ID
	err := e.Write(ctx, v, func(w *Work) error {
		var err error
		if id == 0 {
			err = w.Tx.QueryRowContext(w.Ctx, `INSERT INTO business_hours (name, time_zone) VALUES (?, ?) RETURNING id`, s.Name, s.Zone).Scan(&id)
		} else {
			var res sql.Result
			if res, err = w.Tx.ExecContext(w.Ctx, `UPDATE business_hours SET name = ?, time_zone = ? WHERE id = ? AND is_booking = 0`, s.Name, s.Zone, id); err == nil {
				if n, _ := res.RowsAffected(); n == 0 {
					return Refusing(404, i18n.T("hours.none", "There are no such business hours."))
				}
			}
		}
		if err != nil && strings.Contains(err.Error(), "UNIQUE") {
			return RefusingOn("name", i18n.T("hours.taken", "Other business hours have this name."))
		} else if err != nil {
			return err
		}
		if err := w.Exec(`DELETE FROM business_hours_interval WHERE business_hours_id = ?`, id); err != nil {
			return err
		}
		for _, h := range s.Week {
			if err := w.Exec(`INSERT INTO business_hours_interval (business_hours_id, weekday, from_minute, to_minute) VALUES (?, ?, ?, ?)`, id, h.Weekday, h.From, h.To); err != nil {
				return RefusingOn("week", i18n.T("hours.twice", "Two of a day’s hours start at the same minute."))
			}
		}
		if err := w.Exec(`UPDATE company SET business_hours_id = coalesce(business_hours_id, ?)`, id); err != nil {
			return err
		}
		if err := w.Audit("hours", map[bool]string{true: "made", false: "changed"}[s.ID == 0], s.Name, map[string]any{"time_zone": s.Zone, "week": s.Week}); err != nil {
			return err
		}
		return e.hoursChanged(w.Ctx, w.Tx, id)
	})
	return id, err
}

func (e *Engine) MakeDefault(ctx context.Context, v *Viewer, id int64) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	return e.Write(ctx, v, func(w *Work) error {
		var name string
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT name FROM business_hours WHERE id = ? AND is_booking = 0`, id).Scan(&name); err != nil {
			return CmpErr(Ignore(err, sql.ErrNoRows), Refusing(404, i18n.T("hours.none", "There are no such business hours.")))
		}
		if err := w.Exec(`UPDATE company SET business_hours_id = ?`, id); err != nil {
			return err
		}
		if err := w.Audit("hours", "changed", name, map[string]any{"is_default": true}); err != nil {
			return err
		}
		return e.hoursChanged(w.Ctx, w.Tx, id)
	})
}

func (e *Engine) RemoveSchedule(ctx context.Context, v *Viewer, id int64) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	return e.Write(ctx, v, func(w *Work) error {
		var name string
		var isDefault bool
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT name, id IS (SELECT business_hours_id FROM company) FROM business_hours WHERE id = ? AND is_booking = 0`, id).Scan(&name, &isDefault); err != nil {
			return CmpErr(Ignore(err, sql.ErrNoRows), Refusing(404, i18n.T("hours.none", "There are no such business hours.")))
		}
		if isDefault {
			return Refusing(400, i18n.T("hours.default_stays", "These are the default hours. Make others the default first."))
		}
		if e.hoursUse.Leaving != nil {
			if err := e.hoursUse.Leaving(w, id); err != nil {
				return err
			}
		}
		if err := w.Exec(`DELETE FROM business_hours WHERE id = ?`, id); err != nil {
			return err
		}
		if err := w.Audit("hours", "removed", name, map[string]any{}); err != nil {
			return err
		}
		return e.hoursChanged(w.Ctx, w.Tx, 0)
	})
}

func (e *Engine) SetTeamHours(ctx context.Context, v *Viewer, team int64, hours *int64) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	return e.Write(ctx, v, func(w *Work) error {
		var name string
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT name FROM _group WHERE id = ? AND gone_at IS NULL`, team).Scan(&name); err != nil {
			return CmpErr(Ignore(err, sql.ErrNoRows), Refusing(404, i18n.T("hours.no_team", "There’s no such team.")))
		}
		if hours == nil {
			if err := w.Exec(`DELETE FROM team_hours WHERE team_id = ?`, team); err != nil {
				return err
			}
			return w.Audit("hours", "changed", name, map[string]any{"business_hours_id": nil})
		}
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT 1 FROM business_hours WHERE id = ? AND is_booking = 0`, *hours).Scan(new(int)); err != nil {
			return CmpErr(Ignore(err, sql.ErrNoRows), RefusingOn("business_hours_id", i18n.T("hours.none", "There are no such business hours.")))
		}
		if err := w.Exec(`INSERT INTO team_hours (team_id, business_hours_id) VALUES (?, ?) ON CONFLICT (team_id) DO UPDATE SET business_hours_id = excluded.business_hours_id`, team, *hours); err != nil {
			return err
		}
		return w.Audit("hours", "changed", name, map[string]any{"business_hours_id": *hours})
	})
}

type Holiday struct {
	ID    int64   `json:"id"`
	Name  string  `json:"name"`
	Start string  `json:"start_date"`
	End   string  `json:"end_date"`
	Hours []int64 `json:"business_hours_ids"`
}

func (e *Engine) Holidays(ctx context.Context, v *Viewer) ([]Holiday, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	out := []Holiday{}
	err := Each(ctx, e.db, `SELECT h.id, h.name, h.start_date, h.end_date, (SELECT json_group_array(business_hours_id) FROM holiday_hours WHERE holiday_id = h.id)
		FROM holiday h ORDER BY h.start_date, h.id`, nil, func(rows *sql.Rows) error {
		var h Holiday
		var hours string
		if err := rows.Scan(&h.ID, &h.Name, &h.Start, &h.End, &hours); err != nil {
			return err
		}
		out = append(out, h)
		return json.Unmarshal([]byte(hours), &out[len(out)-1].Hours)
	})
	return out, err
}

func (e *Engine) SaveHoliday(ctx context.Context, v *Viewer, h Holiday) (int64, error) {
	if err := OnlyAdmin(v); err != nil {
		return 0, err
	}
	start, err1 := time.Parse(time.DateOnly, h.Start)
	if h.End == "" {
		h.End = h.Start
	}
	end, err2 := time.Parse(time.DateOnly, h.End)
	switch {
	case strings.TrimSpace(h.Name) == "":
		return 0, RefusingOn("name", i18n.T("holiday.name", "A holiday has a name."))
	case err1 != nil || err2 != nil || end.Before(start):
		return 0, RefusingOn("start_date", i18n.T("holiday.days", "A holiday is a day like 2026-12-25, or a first and a last day."))
	}
	id := h.ID
	err := e.Write(ctx, v, func(w *Work) error {
		if h.Hours == nil && id == 0 {
			var err error
			if h.Hours, err = w.IDs(`SELECT id FROM business_hours WHERE is_booking = 0 ORDER BY id`); err != nil {
				return err
			}
			h.Hours = append([]int64{}, h.Hours...)
		}
		if h.Hours != nil && len(h.Hours) == 0 {
			return RefusingOn("business_hours_ids", i18n.T("holiday.kept_by", "A holiday is kept by business hours: set them first, in Business hours."))
		}
		for _, x := range h.Hours {
			if err := w.Tx.QueryRowContext(w.Ctx, `SELECT 1 FROM business_hours WHERE id = ? AND is_booking = 0`, x).Scan(new(int)); err != nil {
				return CmpErr(Ignore(err, sql.ErrNoRows), RefusingOn("business_hours_ids", i18n.T("hours.none", "There are no such business hours.")))
			}
		}
		was, err := w.IDs(`SELECT business_hours_id FROM holiday_hours WHERE holiday_id = ?`, id)
		if err != nil {
			return err
		}
		if id == 0 {
			if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO holiday (name, start_date, end_date) VALUES (?, ?, ?) RETURNING id`, strings.TrimSpace(h.Name), h.Start, h.End).Scan(&id); err != nil {
				return err
			}
		} else if res, err := w.Tx.ExecContext(w.Ctx, `UPDATE holiday SET name = ?, start_date = ?, end_date = ? WHERE id = ?`, strings.TrimSpace(h.Name), h.Start, h.End, id); err != nil {
			return err
		} else if n, _ := res.RowsAffected(); n == 0 {
			return Refusing(404, i18n.T("holiday.none", "There's no such holiday."))
		}
		if h.Hours != nil {
			if err := w.Exec(`DELETE FROM holiday_hours WHERE holiday_id = ?`, id); err != nil {
				return err
			}
			for _, x := range h.Hours {
				if err := w.Exec(`INSERT INTO holiday_hours (holiday_id, business_hours_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, id, x); err != nil {
					return err
				}
			}
		}
		if err := w.Audit("holiday", map[bool]string{true: "made", false: "changed"}[h.ID == 0], strings.TrimSpace(h.Name), h); err != nil {
			return err
		}
		return e.hoursChanged(w.Ctx, w.Tx, append(was, h.Hours...)...)
	})
	return id, err
}

func (e *Engine) RemoveHoliday(ctx context.Context, v *Viewer, id int64) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	return e.Write(ctx, v, func(w *Work) error {
		was, err := w.IDs(`SELECT business_hours_id FROM holiday_hours WHERE holiday_id = ?`, id)
		if err != nil {
			return err
		}
		var name string
		if err := w.Tx.QueryRowContext(w.Ctx, `DELETE FROM holiday WHERE id = ? RETURNING name`, id).Scan(&name); err != nil {
			return CmpErr(Ignore(err, sql.ErrNoRows), Refusing(404, i18n.T("holiday.none", "There's no such holiday.")))
		}
		if err := w.Audit("holiday", "removed", name, map[string]any{}); err != nil {
			return err
		}
		return e.hoursChanged(w.Ctx, w.Tx, was...)
	})
}
