package app

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"

	"llocal.app/kit"
)

func (a *App) gadgetRoutes(on shared) {
	on.Get("/api/gadgets", a.As(a.gadgets))
	on.Get("/api/gadgets/{kind}", a.As(a.gadget))
	on.Tool("GET /api/gadgets", kit.Tool{Name: "list_gadgets", Title: "List gadgets",
		Description: "What a dashboard can hold beside a report: each kind with what it shows and the inputs it asks for."})
	on.Tool("GET /api/gadgets/{kind}", kit.Tool{Name: "run_gadget", Title: "Run a gadget",
		Description: "What a gadget shows, as the person may see it.",
		Input:       Args("kind string: from list_gadgets, or a tile of read_dashboard", `settings? string: JSON, a value for each input it asks for, like {"view": 3, "rows": 8}`)})
}

func (a *App) gadgets(v *engine.Viewer, r *http.Request) (any, error) {
	lang := a.Lang(r, v)
	out := []drawnKind{}
	for _, g := range a.E.GadgetKinds() {
		inputs, err := a.E.Asks(r.Context(), v, g.Inputs, lang)
		if err != nil {
			return nil, err
		}
		out = append(out, drawnKind{Name: g.Kind, Title: g.Title.In(lang), About: g.About.In(lang), Inputs: inputs})
	}
	reports, err := a.reportKinds(r.Context(), v, lang)
	return map[string]any{"gadgets": out, "reports": reports}, err
}

func (a *App) gadget(v *engine.Viewer, r *http.Request) (any, error) {
	settings := map[string]any{}
	if raw := r.URL.Query().Get("settings"); raw != "" {
		d := json.NewDecoder(strings.NewReader(raw))
		if d.UseNumber(); d.Decode(&settings) != nil {
			return nil, engine.Refusing(400, i18n.T("gadget.settings", "settings is JSON: a value for each input, like {example}.", "example", `{"rows": 8}`))
		}
	}
	return a.E.RunGadget(r.Context(), v, r.PathValue("kind"), settings, a.Lang(r, v))
}
