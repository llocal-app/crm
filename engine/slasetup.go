package engine

import (
	"context"
	"database/sql"
	"strings"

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
				return refuse(404, "There's no such promise.")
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
			return base.CmpErr(base.Ignore(err, sql.ErrNoRows), refuse(404, "There's no such promise."))
		}
		if err := w.Audit("sla", "removed", name, map[string]any{}); err != nil {
			return err
		}
		return e.Queue(w.Ctx, w.Tx, "sla_again", "", e.Now())
	})
}
