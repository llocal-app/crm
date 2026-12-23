package app

import (
	"context"
	"log"
	"net/http"

	"github.com/llocal-app/crm/base/engine"

	"llocal.app/kit"
)

func (a *App) workRoutes(on shared) {
	on.Post("/api/work", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		if err := a.visited(r.Context(), v, a.E.Now()); err != nil {
			return nil, err
		}
		// A page that closes part-way would leave the job leased, and nobody could go on with it for minutes.
		more, err := a.E.Work(context.WithoutCancel(r.Context()))
		return map[string]bool{"more": more}, err
	}))
	on.With(on.Scheduled).Post("/_tick", func(w http.ResponseWriter, r *http.Request) {
		if err := a.E.AskLinked(r.Context()); err != nil {
			log.Printf("asking which apps are linked: %v", err)
		}
		if _, _, err := a.E.Tick(r.Context()); err != nil {
			Failed(w, r, err, false)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	on.Tool("POST /api/work", kit.Tool{Name: "do_due_work", Title: "Do due work",
		Description: "Does one slice of {app}'s waiting work (an index being made, the Recycle Bin being emptied) and answers whether more is due. It is done without this; " +
			"call it only to hurry something the person is waiting on."})
}
