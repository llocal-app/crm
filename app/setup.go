package app

import (
	"io"
	"net/http"

	base "github.com/llocal-app/crm/base/engine"
)

func (a *api) setup() {
	a.Get("/api/setup/templates", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.Templates(r.Context(), v) }))
	a.Put("/api/setup/company/logo", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		image, err := io.ReadAll(io.LimitReader(r.Body, 200<<10))
		if err != nil {
			return nil, err
		}
		return nil, a.e.SetLogo(r.Context(), v, image)
	}))
	a.Get("/api/setup/company/logo", func(w http.ResponseWriter, r *http.Request) {
		if v, err := a.Viewer(r); err != nil || v == nil {
			http.Error(w, "", http.StatusUnauthorized)
			return
		}
		seller, err := a.e.Seller(r.Context())
		if err != nil || len(seller.Logo) == 0 {
			http.Error(w, "", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", seller.LogoType)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Write(seller.Logo)
	})
	a.Delete("/api/setup/company/logo", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return nil, a.e.SetLogo(r.Context(), v, nil) }))
}
