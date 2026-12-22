package engine

import (
	"context"
	"database/sql"
	"strconv"
	"strings"

	base "github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

type (
	Schedule = base.Schedule
	Holiday  = base.Holiday
)

type ScheduleInUse struct {
	Schedule
	Rules []base.Named `json:"rules"`
	Open  int64        `json:"open_cases"`
}

func (e *Engine) Schedules(ctx context.Context, v *base.Viewer) ([]ScheduleInUse, error) {
	schedules, err := e.Engine.Schedules(ctx, v)
	if err != nil {
		return nil, err
	}
	out := make([]ScheduleInUse, len(schedules))
	at := map[int64]*ScheduleInUse{}
	for i, s := range schedules {
		out[i] = ScheduleInUse{Schedule: s, Rules: []base.Named{}}
		at[s.ID] = &out[i]
	}
	if err := base.Each(ctx, e.DB(), `SELECT business_hours_id, id, name FROM sla_policy WHERE business_hours_id IS NOT NULL AND is_all_day = 0 ORDER BY position, id`, nil, func(rows *sql.Rows) error {
		var id int64
		var r base.Named
		err := rows.Scan(&id, &r.ID, &r.Name)
		if s := at[id]; s != nil {
			s.Rules = append(s.Rules, r)
		}
		return err
	}); err != nil {
		return nil, err
	}
	return out, base.Each(ctx, e.DB(), `SELECT b.id, (SELECT count(DISTINCT t.case_id) FROM sla_timer t JOIN support_case k ON k.id = t.case_id LEFT JOIN sla_policy p ON p.id = t.sla_policy_id
		WHERE t.met_at IS NULL AND `+countsIn+` = b.id) FROM business_hours b WHERE b.is_booking = 0`, nil, func(rows *sql.Rows) error {
		var id, open int64
		err := rows.Scan(&id, &open)
		if s := at[id]; s != nil {
			s.Open = open
		}
		return err
	})
}

func (e *Engine) SaveSchedule(ctx context.Context, v *base.Viewer, s Schedule) (int64, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return 0, err
	}
	// A booking page keeps its own hours under a name of this shape.
	if strings.HasPrefix(strings.TrimSpace(s.Name), "Booking page ") {
		return 0, base.RefusingOn("name", i18n.T("hours.taken", "Other business hours have this name."))
	}
	return e.Engine.SaveSchedule(ctx, v, s)
}

func (e *Engine) clocksAgain(ctx context.Context, q base.Queryer, hours int64) error {
	about := ""
	if hours != 0 {
		about = strconv.FormatInt(hours, 10)
	}
	return e.Queue(ctx, q, "sla_again", about, e.Now())
}

func hoursLeaving(w *base.Work, hours int64) error {
	return w.Exec(`UPDATE support_case SET business_hours_id = (SELECT business_hours_id FROM company), is_hours_chosen = 0 WHERE business_hours_id = ?`, hours)
}
