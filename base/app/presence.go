package app

import (
	"net/http"
	"regexp"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

func (a *App) presenceRoutes(on shared) {
	on.Get("/api/records/{object}/{id}/presence", a.As(a.presence))
	on.Post("/api/records/{object}/{id}/presence", a.As(a.presence))
	on.Delete("/api/records/{object}/{id}/presence", a.As(a.presence))
}

var typed = regexp.MustCompile(`^[a-z_]{0,20}$`)

// presence is who else has a record open, and what each is writing. A page says it is there every 20 seconds.
func (a *App) presence(v *engine.Viewer, r *http.Request) (any, error) {
	at := engine.Event{Object: r.PathValue("object"), ID: ID(r)}
	if r.Method == http.MethodDelete {
		a.Live.Leave(at, v.ID)
		return nil, nil
	}
	if _, err := a.E.Get(r.Context(), v, at.Object, at.ID, []string{"id"}); err != nil {
		return nil, err
	}
	if r.Method == http.MethodGet {
		return a.Live.Present(at, v.ID), nil
	}
	var in struct {
		Typing string `json:"typing"`
	}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	if !typed.MatchString(in.Typing) {
		return nil, engine.RefusingOn("typing", i18n.T("presence.typing", "What you are writing is one short word, like note, or nothing."))
	}
	a.Live.Arrive(at, v, in.Typing)
	return nil, nil
}
