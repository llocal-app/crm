package app

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/app"
	base "github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

// waits is Home's day for the person's other apps: the task that is latest, then what is due or begins today and the cases that wait
// for them, by their time, and then what else is late.
func (a *api) waits() {
	a.WaitsFor(func(ctx context.Context, v *base.Viewer, lang string) ([]app.Due, error) {
		zone, err := a.e.ZoneOf(ctx, v.ID)
		if err != nil {
			return nil, err
		}
		now := a.e.Now().In(zone)
		today, stamp := now.Format(time.DateOnly), now.UTC().Format(base.Stamp)
		midnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, zone).UTC().Format(base.Stamp)
		type timed struct {
			app.Due
			at string
		}
		var all []timed
		for _, of := range []struct {
			object, at string
			only       []base.Filter
			line       func(at string) (string, error)
			tool       string
		}{
			{"task", "due_date", []base.Filter{{Field: "completed_at", Op: "blank"}, {Field: "due_date", Op: "<=", Value: today}}, func(at string) (string, error) { return a.DueWords(ctx, v, lang, at) }, "complete_task"},
			{"case", "sla_due_at", []base.Filter{{Field: "stage_id.category", Op: "in", Value: []any{"new", "open"}}}, func(at string) (string, error) {
				if at == "" {
					return i18n.T("day.case", "Waits for your answer").In(lang), nil
				}
				by, _ := time.Parse(base.Stamp, at)
				by = by.In(zone)
				when := i18n.Clock(lang, by)
				if day := by.Format(time.DateOnly); day != today {
					when = i18n.Day(lang, day)
				}
				return i18n.T("day.promise", "{late, select, yes {Past its promise} other {Promised by {when}}}", "late", map[bool]string{true: "yes", false: "no"}[at < stamp], "when", when).In(lang), nil
			}, ""},
			{"event", "start_at", []base.Filter{{Field: "start_at", Op: ">=", Value: stamp}, {Field: "start_at", Op: "<", Value: midnight}}, func(at string) (string, error) {
				start, _ := time.Parse(base.Stamp, at)
				return i18n.T("day.starts", "Starts at {when}", "when", i18n.Clock(lang, start.In(zone))).In(lang), nil
			}, ""},
		} {
			page, err := a.e.List(ctx, v, base.Query{Object: of.object, Scope: "mine", Fields: []string{"id", of.at}, Filters: of.only, Sort: []string{of.at}, Limit: 5})
			if base.TurnedDown(err) {
				continue
			} else if err != nil {
				return nil, err
			}
			for i, row := range page.Records {
				at := base.Str(row[of.at])
				line, err := of.line(at)
				if err != nil {
					return nil, err
				}
				if of.object == "task" && at < today && i > 0 {
					at = "9998"
				} else if at == "" {
					at = "9999"
				}
				all = append(all, timed{app.Due{Object: of.object, ID: base.Num(row["id"]), Line: line, Tool: of.tool}, at})
			}
		}
		slices.SortStableFunc(all, func(x, y timed) int { return strings.Compare(x.at, y.at) })
		out := make([]app.Due, len(all))
		for i, one := range all {
			out[i] = one.Due
		}
		return out, nil
	})
}
