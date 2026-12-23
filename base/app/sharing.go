package app

import (
	"net/http"

	"github.com/llocal-app/crm/base/engine"

	"llocal.app/kit"
)

func (a *App) sharingRoutes(on shared) {
	on.Get("/api/shared", a.As(a.offers))
	on.Get("/api/starred", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.StarredRecords(r.Context(), v) }))
	on.Get("/api/shared/{kind}/{id}", a.As(a.sharing))
	on.Put("/api/shared/{kind}/{id}", a.As(a.share))
	on.Post("/api/shared/{kind}/{id}/star", a.As(a.star))
	on.Delete("/api/shared/{kind}/{id}/star", a.As(a.star))
	on.Tool("GET /api/shared", kit.Tool{Name: "list_who_to_share_with", Title: "Who something may be shared with",
		Description: "Who a saved report, dashboard or list view may be shared with: people, teams and what else {app} has, each kind (with) with the ids and names in it (who). Everyone signed in is with: everyone, where to_all says the person may.",
		Input:       Args(savedKind)})
	on.Tool("GET /api/shared/{kind}/{id}", kit.Tool{Name: "read_sharing", Title: "Who a saved thing is shared with",
		Description: "Whose a saved thing is, whom it is shared with, who of them may change it, and how many of them can't open what it is part of (shut, of).", Input: Args(savedKind, "id integer: its id")})
	on.Tool("PUT /api/shared/{kind}/{id}", kit.Tool{Name: "share", Title: "Share a saved thing",
		Description: "Sets whom a saved thing is shared with, in place of everyone it was shared with before; an empty list keeps it to its owner. What each reader sees in it stays what they " +
			"may see. owner_id hands it to someone else: its owner's to do, or an Admin's. Ask the person first.",
		Input: Args(savedKind, "id integer: its id", `shared? objects: each {"with": "everyone"}, or {"with": "user", "whom": "12"} as list_who_to_share_with names them, with "edit": true for who may change it`,
			"owner_id? integer: whose it is from now on")})
	on.Tool("POST /api/shared/{kind}/{id}/star", kit.Tool{Name: "star", Title: "Star a saved thing",
		Description: "Stars a saved thing or a record for the person, which keeps it first in their lists.", Input: Args(savedKind+", or a kind of record", "id integer: its id")})
}

const (
	savedKind  = "kind string: report, dashboard or view"
	sharedWith = `shared? objects: whom it is shared with, as share takes them; left out, everyone where it is in a shared folder`
)

func (a *App) offers(v *engine.Viewer, r *http.Request) (any, error) {
	type offer struct {
		engine.Offer
		Label string `json:"label"`
	}
	offers, err := a.E.Offers(r.Context(), v)
	out, lang := make([]offer, len(offers)), a.Lang(r, v)
	for i, o := range offers {
		out[i] = offer{o, o.Label.In(lang)}
	}
	return map[string]any{"audiences": out, "to_all": a.E.ToAll(v, r.URL.Query().Get("kind"))}, err
}

func (a *App) sharing(v *engine.Viewer, r *http.Request) (any, error) {
	s, err := a.E.Thing(r.Context(), v, r.PathValue("kind"), ID(r))
	if err != nil {
		return nil, err
	}
	if err := a.E.NameShares(r.Context(), v, s); err != nil {
		return nil, err
	}
	if err := a.E.ShutOut(r.Context(), r.PathValue("kind"), ID(r), s); err != nil {
		return nil, err
	}
	return with(s, map[string]any{"owner_id.name": a.nameOf(r.Context(), s.Owner)}), nil
}

func (a *App) share(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Shared *[]engine.Share `json:"shared"`
		Owner  int64           `json:"owner_id"`
	}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	kind := r.PathValue("kind")
	if in.Shared != nil {
		if err := a.E.Share(r.Context(), v, kind, ID(r), *in.Shared); err != nil {
			return nil, err
		}
	}
	if in.Owner != 0 {
		if err := a.E.Give(r.Context(), v, kind, ID(r), in.Owner); err != nil {
			return nil, err
		}
		if _, err := a.E.Thing(r.Context(), v, kind, ID(r)); err != nil {
			return map[string]bool{"out_of_sight": true}, nil
		}
	}
	return a.sharing(v, r)
}

func (a *App) star(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.E.Star(r.Context(), v, r.PathValue("kind"), ID(r), r.Method == http.MethodPost)
}
