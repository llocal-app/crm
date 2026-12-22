package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/i18n"
)

// Promises (SLA policies) and the holidays, for an Admin. A change to either works the
// unfinished clocks it touches out again, a slice at a time.

// SLAPolicy is a promise: the cases it fits (a formula over the case, empty for all), how
// many minutes it gives a first reply, each later reply and a solution, how long before a
// breach to warn, and whether its clocks count only business hours: the case's own, or those
// it names.
type SLAPolicy struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Position   int64  `json:"position"`
	Criteria   string `json:"criteria"`
	First      *int64 `json:"first_reply_minutes"`
	Next       *int64 `json:"next_reply_minutes"`
	Resolution *int64 `json:"resolution_minutes"`
	Warning    int64  `json:"warning_minutes"`
	Hours      bool   `json:"business_hours"`
	HoursID    *int64 `json:"business_hours_id"`
	Active     *bool  `json:"is_active"`
}

func (e *Engine) SLAPolicies(ctx context.Context, v *base.Viewer) ([]SLAPolicy, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return nil, err
	}
	out := []SLAPolicy{}
	err := base.Each(ctx, e.DB(), `SELECT id, name, position, criteria, first_reply_minutes, next_reply_minutes, resolution_minutes, warning_minutes, NOT is_all_day, business_hours_id, is_active
		FROM sla_policy ORDER BY position, id`, nil, func(rows *sql.Rows) error {
		var p SLAPolicy
		var on bool
		err := rows.Scan(&p.ID, &p.Name, &p.Position, &p.Criteria, &p.First, &p.Next, &p.Resolution, &p.Warning, &p.Hours, &p.HoursID, &on)
		p.Active = &on
		out = append(out, p)
		return err
	})
	return out, err
}

// SaveSLAPolicy makes a promise, or with an id changes one.
func (e *Engine) SaveSLAPolicy(ctx context.Context, v *base.Viewer, p SLAPolicy) (int64, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return 0, err
	}
	var problems []base.FieldError
	if p.Name = strings.TrimSpace(p.Name); p.Name == "" || len(p.Name) > 120 {
		problems = append(problems, base.FieldError{Field: "name", Text: "A promise has a name, of 120 characters at most."})
	}
	if p.Criteria = strings.TrimSpace(p.Criteria); p.Criteria != "" {
		if _, err := e.Catalog().Formula(p.Criteria, base.Place{Object: "case", Gives: base.Checkbox}); err != nil {
			problems = append(problems, base.FieldError{Field: "criteria", Text: "Which cases it fits: " + err.Error()})
		}
	}
	for field, n := range map[string]*int64{"first_reply_minutes": p.First, "next_reply_minutes": p.Next, "resolution_minutes": p.Resolution} {
		if n != nil && (*n <= 0 || *n > 525600) {
			problems = append(problems, base.FieldError{Field: field, Text: "A time is 1 minute to a year, in minutes."})
		}
	}
	if p.First == nil && p.Next == nil && p.Resolution == nil {
		problems = append(problems, base.FieldError{Field: "first_reply_minutes", Text: "Promise a first reply, a next reply or a solution."})
	}
	if p.Warning == 0 {
		p.Warning = 30
	}
	if p.Warning < 0 || p.Warning > 10080 {
		problems = append(problems, base.FieldError{Field: "warning_minutes", Text: "Warn 1 minute to a week before."})
	}
	if len(problems) > 0 {
		return 0, &base.Error{Status: 400, Fields: problems}
	}
	id := p.ID
	err := e.write(ctx, v, func(w *work) error {
		if p.Hours = p.Hours || p.HoursID != nil; p.Hours {
			if err := w.Tx.QueryRowContext(w.Ctx, `SELECT 1 FROM business_hours WHERE is_booking = 0 AND id = coalesce(?, (SELECT business_hours_id FROM company))`, p.HoursID).Scan(new(int)); err == sql.ErrNoRows {
				return base.RefusingOn("business_hours", i18n.T("sla.hours_first", "Set the business hours first, in Business hours."))
			} else if err != nil {
				return err
			}
		}
		on := p.Active == nil || *p.Active
		var err error
		if id == 0 {
			err = w.Tx.QueryRowContext(w.Ctx, `INSERT INTO sla_policy (name, position, criteria, first_reply_minutes, next_reply_minutes, resolution_minutes, warning_minutes, is_all_day, business_hours_id, is_active)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`, p.Name, p.Position, p.Criteria, p.First, p.Next, p.Resolution, p.Warning, !p.Hours, p.HoursID, on).Scan(&id)
		} else {
			var res sql.Result
			res, err = w.Tx.ExecContext(w.Ctx, `UPDATE sla_policy SET name = ?, position = ?, criteria = ?, first_reply_minutes = ?, next_reply_minutes = ?, resolution_minutes = ?,
				warning_minutes = ?, is_all_day = ?, business_hours_id = ?, is_active = ? WHERE id = ?`, p.Name, p.Position, p.Criteria, p.First, p.Next, p.Resolution, p.Warning, !p.Hours, p.HoursID, on, id)
			if n, _ := res.RowsAffected(); err == nil && n == 0 {
				return base.Refuse(404, "There's no such promise.")
			}
		}
		if err != nil && strings.Contains(err.Error(), "UNIQUE") {
			return &base.Error{Status: 400, Fields: []base.FieldError{{Field: "name", Text: "Another promise has this name."}}}
		} else if err != nil {
			return err
		}
		if err := w.Audit("sla", map[bool]string{true: "made", false: "changed"}[p.ID == 0], p.Name, p); err != nil {
			return err
		}
		return e.Queue(w.Ctx, w.Tx, "sla_again", "", e.Now())
	})
	return id, err
}

// RemoveSLAPolicy deletes a promise: its cases are fitted to the others.
func (e *Engine) RemoveSLAPolicy(ctx context.Context, v *base.Viewer, id int64) error {
	if err := base.OnlyAdmin(v); err != nil {
		return err
	}
	return e.write(ctx, v, func(w *work) error {
		var name string
		if err := w.Tx.QueryRowContext(w.Ctx, `DELETE FROM sla_policy WHERE id = ? RETURNING name`, id).Scan(&name); err != nil {
			return base.CmpErr(base.Ignore(err, sql.ErrNoRows), base.Refuse(404, "There's no such promise."))
		}
		if err := w.Audit("sla", "removed", name, map[string]any{}); err != nil {
			return err
		}
		return e.Queue(w.Ctx, w.Tx, "sla_again", "", e.Now())
	})
}

// Holiday is a day or days business hours do not count: those of each schedule that keeps it.
type Holiday struct {
	ID    int64   `json:"id"`
	Name  string  `json:"name"`
	Start string  `json:"start_date"`
	End   string  `json:"end_date"`
	Hours []int64 `json:"business_hours_ids"`
}

func (e *Engine) Holidays(ctx context.Context, v *base.Viewer) ([]Holiday, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return nil, err
	}
	out := []Holiday{}
	err := base.Each(ctx, e.DB(), `SELECT h.id, h.name, h.start_date, h.end_date, (SELECT json_group_array(business_hours_id) FROM holiday_hours WHERE holiday_id = h.id)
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

// SaveHoliday adds a holiday to the business hours it names, every schedule where it names
// none; or with an id changes one, and where it names hours, which keep it.
func (e *Engine) SaveHoliday(ctx context.Context, v *base.Viewer, h Holiday) (int64, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return 0, err
	}
	start, err1 := time.Parse(time.DateOnly, h.Start)
	if h.End == "" {
		h.End = h.Start
	}
	end, err2 := time.Parse(time.DateOnly, h.End)
	switch {
	case strings.TrimSpace(h.Name) == "":
		return 0, &base.Error{Status: 400, Fields: []base.FieldError{{Field: "name", Text: "A holiday has a name."}}}
	case err1 != nil || err2 != nil || end.Before(start):
		return 0, &base.Error{Status: 400, Fields: []base.FieldError{{Field: "start_date", Text: "A holiday is a day like 2026-12-25, or a first and a last day."}}}
	}
	id := h.ID
	err := e.write(ctx, v, func(w *work) error {
		if h.Hours == nil && id == 0 {
			var err error
			if h.Hours, err = w.IDs(`SELECT id FROM business_hours WHERE is_booking = 0 ORDER BY id`); err != nil {
				return err
			}
			h.Hours = append([]int64{}, h.Hours...)
		}
		if h.Hours != nil && len(h.Hours) == 0 {
			return base.RefusingOn("business_hours_ids", i18n.T("holiday.kept_by", "A holiday is kept by business hours: set them first, in Business hours."))
		}
		for _, x := range h.Hours {
			if err := w.Tx.QueryRowContext(w.Ctx, `SELECT 1 FROM business_hours WHERE id = ? AND is_booking = 0`, x).Scan(new(int)); err != nil {
				return base.CmpErr(base.Ignore(err, sql.ErrNoRows), base.RefusingOn("business_hours_ids", i18n.T("hours.none", "There are no such business hours.")))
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
			return base.Refuse(404, "There's no such holiday.")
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
		return e.again(w, append(was, h.Hours...))
	})
	return id, err
}

// again works out again, a slice at a time, the clocks that count in each of these hours.
func (e *Engine) again(w *work, hours []int64) error {
	for _, x := range hours {
		if err := e.Queue(w.Ctx, w.Tx, "sla_again", strconv.FormatInt(x, 10), e.Now()); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) RemoveHoliday(ctx context.Context, v *base.Viewer, id int64) error {
	if err := base.OnlyAdmin(v); err != nil {
		return err
	}
	return e.write(ctx, v, func(w *work) error {
		was, err := w.IDs(`SELECT business_hours_id FROM holiday_hours WHERE holiday_id = ?`, id)
		if err != nil {
			return err
		}
		var name string
		if err := w.Tx.QueryRowContext(w.Ctx, `DELETE FROM holiday WHERE id = ? RETURNING name`, id).Scan(&name); err != nil {
			return base.CmpErr(base.Ignore(err, sql.ErrNoRows), base.Refuse(404, "There's no such holiday."))
		}
		if err := w.Audit("holiday", "removed", name, map[string]any{}); err != nil {
			return err
		}
		return e.again(w, was)
	})
}
