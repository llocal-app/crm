package app

import (
	"net/http"

	"github.com/llocal-app/crm/base/engine"
)

func (a *App) hoursRoutes(on shared) {
	on.Get("/api/setup/holidays", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.Holidays(r.Context(), v) }))
	saveHoliday := a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in engine.Holiday
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		in.ID = ID(r)
		saved, err := a.E.SaveHoliday(r.Context(), v, in)
		return map[string]int64{"id": saved}, err
	})
	on.Post("/api/setup/holidays", saveHoliday)
	on.Patch("/api/setup/holidays/{id}", saveHoliday)
	on.Delete("/api/setup/holidays/{id}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return nil, a.E.RemoveHoliday(r.Context(), v, ID(r))
	}))
	on.Get("/api/setup/hours", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.Schedules(r.Context(), v) }))
	saveHours := a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in engine.Schedule
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		in.ID = ID(r)
		saved, err := a.E.SaveSchedule(r.Context(), v, in)
		return map[string]int64{"id": saved}, err
	})
	on.Post("/api/setup/hours", saveHours)
	on.Patch("/api/setup/hours/{id}", saveHours)
	on.Delete("/api/setup/hours/{id}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return nil, a.E.RemoveSchedule(r.Context(), v, ID(r))
	}))
	on.Post("/api/setup/hours/{id}/default", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return nil, a.E.MakeDefault(r.Context(), v, ID(r))
	}))
	on.Put("/api/setup/teams/{id}/hours", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Hours *int64 `json:"business_hours_id"`
		}
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		return nil, a.E.SetTeamHours(r.Context(), v, ID(r), in.Hours)
	}))
}
