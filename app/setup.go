package app

import (
	"io"
	"net/http"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"llocal.app/kit"

	"github.com/llocal-app/crm/engine"
)

// What Setup's screens ask beyond what api.go, access.go and sales.go answer: what waits in
// Setup's bin, a formula checked as it is typed, a rule tried on a record, a field's change
// of type and what it would do, the sections of a record's page, picklist values added to,
// and the company's settings.

func setupRoutes(app *kit.App, a *api) {
	app.Get("/api/setup/removed", a.as(func(v *engine.Viewer, r *http.Request) (any, error) { return a.e.Removed(r.Context(), v) }))
	app.Post("/api/setup/formula", a.as(a.checkFormula))
	app.Post("/api/setup/rules/{object}/try", a.as(a.tryRule))
	app.Get("/api/setup/fields/{object}/{field}/type", a.as(a.conversion))
	app.Put("/api/setup/fields/{object}/{field}/type", a.as(a.changeType))
	app.Post("/api/setup/fields/{object}/{field}/values", a.as(a.addValues))
	app.Put("/api/setup/sections/{object}", a.as(a.saveSections))
	app.Get("/api/setup/about", a.as(about))
	app.Get("/api/setup/company", a.as(func(v *engine.Viewer, r *http.Request) (any, error) { return a.e.Company(r.Context(), v) }))
	app.Put("/api/setup/company", a.as(a.setCompany))
	// A company never given a time zone takes its first Admin's browser's: {time_zone}.
	app.Post("/api/setup/zone", a.as(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Zone string `json:"time_zone"`
		}
		if err := sent(r, &in); err != nil {
			return nil, err
		}
		return nil, a.e.LearnZone(r.Context(), v, in.Zone)
	}))
	app.Put("/api/setup/company/logo", a.as(func(v *engine.Viewer, r *http.Request) (any, error) {
		image, err := io.ReadAll(io.LimitReader(r.Body, 200<<10))
		if err != nil {
			return nil, err
		}
		return nil, a.e.SetLogo(r.Context(), v, image)
	}))
	app.Get("/api/setup/company/logo", func(w http.ResponseWriter, r *http.Request) {
		if v, err := a.people.viewer(r); err != nil || v == nil {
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
	app.Delete("/api/setup/company/logo", a.as(func(v *engine.Viewer, r *http.Request) (any, error) { return nil, a.e.SetLogo(r.Context(), v, nil) }))
	setupTools(app)
}

// checkFormula reads a formula as it is typed (a read: nothing is saved). Formula is the
// text; gives what a formula field must come to, or rule for a validation rule's criteria.
func (a *api) checkFormula(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Object  string `json:"object"`
		Formula string `json:"formula"`
		Gives   string `json:"gives"`
		Rule    bool   `json:"rule"`
	}
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	checked, err := a.e.CheckFormula(v, in.Object, in.Formula, in.Gives, in.Rule)
	if err == nil && !in.Rule {
		err = a.e.Sample(r.Context(), v, in.Object, in.Formula, checked)
	}
	return checked, err
}

// tryRule says whether criteria would refuse a save of the record id as it is now.
func (a *api) tryRule(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Criteria string `json:"criteria"`
		ID       int64  `json:"id"`
	}
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	refuses, err := a.e.TryRule(r.Context(), v, r.PathValue("object"), in.Criteria, in.ID)
	return map[string]bool{"refuses": refuses}, err
}

// conversion is what changing a field's type to ?to= would do.
func (a *api) conversion(v *engine.Viewer, r *http.Request) (any, error) {
	return a.e.Conversion(r.Context(), v, r.PathValue("object"), r.PathValue("field"), engine.FieldSpec{Type: r.URL.Query().Get("to")})
}

func (a *api) changeType(v *engine.Viewer, r *http.Request) (any, error) {
	var in engine.FieldSpec
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	if err := a.e.ChangeType(r.Context(), v, r.PathValue("object"), r.PathValue("field"), in); err != nil {
		return nil, err
	}
	o, err := a.e.Catalog().Object(r.PathValue("object"))
	if err != nil {
		return nil, err
	}
	return o.Field(r.PathValue("field")), nil
}

// addValues adds values to the end of a picklist's own list; a value it has already, active
// or retired, is left as it is.
func (a *api) addValues(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Values []engine.Value `json:"values"`
	}
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	o, err := a.e.Catalog().Object(r.PathValue("object"))
	if err != nil {
		return nil, err
	}
	f := o.Field(r.PathValue("field"))
	if f == nil {
		return nil, &engine.Error{Status: http.StatusNotFound, Text: o.Plural + " have no field called " + r.PathValue("field") + "."}
	}
	all := append([]engine.Value{}, f.Values...)
	for _, value := range in.Values {
		value.Value = strings.TrimSpace(value.Value)
		known := false
		for _, had := range all {
			known = known || strings.EqualFold(had.Value, value.Value)
		}
		if !known {
			all = append(all, value)
		}
	}
	if err := a.e.ChangeField(r.Context(), v, o.Name, f.Name, map[string]any{"values": all}); err != nil {
		return nil, err
	}
	o, err = a.e.Catalog().Object(o.Name)
	if err != nil {
		return nil, err
	}
	return o.Field(f.Name), nil
}

func (a *api) saveSections(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Sections []engine.Section `json:"sections"`
	}
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	return nil, a.e.SaveSections(r.Context(), v, r.PathValue("object"), in.Sections)
}

func (a *api) setCompany(v *engine.Viewer, r *http.Request) (any, error) {
	var in engine.CompanySettings
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	if err := a.e.SetCompany(r.Context(), v, in); err != nil {
		return nil, err
	}
	return a.e.Company(r.Context(), v)
}

func setupTools(app *kit.App) {
	app.Tool("GET /api/setup/company", kit.Tool{Name: "read_company", Title: "Read the company's settings",
		Description: "The company's settings, for an Admin: its name, currency, time zone, the month its year starts in (fiscal_year_month, 1 to 12: every quarter " +
			"and year in the forecast, reports and dashboards counts from it), the terms every new quote starts with, and the hours it works.", Input: args()})
	app.Tool("PUT /api/setup/company", kit.Tool{Name: "change_company", Title: "Change the company's settings",
		Description: "Sets the company's settings, for an Admin: send them whole, as read_company gives them, changed. Changing fiscal_year_month moves every " +
			"quarter and year the CRM counts. Ask the person first.",
		Input: args("name string", "currency string: three letters, like USD", "time_zone string: like America/Denver", "fiscal_year_month integer: 1 to 12",
			"quote_terms? string: what every new quote's terms start as", `hours objects: each {"weekday": 1, "from_minute": 540, "to_minute": 1020}, 0 is Sunday`)})
	app.Tool("GET /api/records/{object}/{id}/erase", kit.Tool{Name: "read_erasure", Title: "Read what erasing a person would do",
		Description: "For an Admin answering a privacy request: the lead or contact, the sentence to confirm, and counted, what erasing them takes for good " +
			"(goes: their records, addresses, messages with nobody else from outside, files, history, campaign memberships, roles on deals, form sends) and what " +
			"stays (stays: messages others outside are on, without them; their cases; the deals they had a part in).",
		Input: args("object string: lead or contact", "id integer: the person's id")})
	app.Tool("POST /api/records/{object}/{id}/erase", kit.Tool{Name: "erase_person", Title: "Erase a person",
		Description: "Erases a lead or contact for good, past the Recycle Bin, for an Admin answering a privacy request. Read read_erasure first, tell the person " +
			"what goes and what stays, and erase only when they confirm it by the person's name. Answers whether it is done; what is left finishes by itself.",
		Input: args("object string: lead or contact", "id integer: the person's id")})
	app.Tool("POST /api/setup/fields/{object}/{field}/values", kit.Tool{Name: "add_picklist_values", Title: "Add values to a picklist",
		Description: "Adds values to the end of a picklist field's list, for an Admin, keeping every value it has. A value already there, even retired, is left as it is. " +
			"To rename, reorder, colour or retire values, use change_field with the whole list. Answers the field with its values. Ask the person first.",
		Input: args(object, "field string: the picklist's name, from describe_crm", `values objects: the values to add, each {"value": "Gold"}, or {"value": "Gold", "color": "v1"}`)})
	app.Tool("PUT /api/setup/pipelines", kit.Tool{Name: "add_pipeline", Title: "Add or change a pipeline",
		Description: "Makes a pipeline of stages for opportunities, cases or leads, for an Admin, or with id changes one: the whole of it, its stages in order. Each stage " +
			"has a category (open, won, lost, closed, or for a case on_hold or solved), a probability from 0 to 100, a forecast_category (pipeline, best_case, commit, " +
			"closed, omitted), a line of guidance, and needs: the fields a record must have filled in to be moved there, each blocking the move or only reminding. " +
			"fields are what a record on the pipeline shows. A stage left out is deleted unless records are in it: then switch it off with is_active false. Answers its id. Ask the person first.",
		Input: args("object string: opportunity, case or lead", "name string: the pipeline's name, like Equipment", "id? integer: an existing pipeline to change",
			"is_default? boolean: the one new records start on", "is_active? boolean: false to stop new records taking it",
			`stages objects: in order, each {"name": "Proposal", "category": "open", "probability": 60, "forecast_category": "pipeline", "guidance": "Send the quote", `+
				`"needs": [{"field": "amount", "is_blocking": true}]}, with "id" to keep an existing stage`,
			"fields? strings: the fields a record on it shows, by name")})
	app.Tool("PUT /api/setup/fields/{object}/{field}/type", kit.Tool{Name: "change_field_type", Title: "Change a field's type",
		Description: "Changes a custom field's type, for an Admin. A safe change (text to long text, a picklist to text, a number to a percent) is made in place. Any " +
			"other makes a new field of the same name, label, access and history and copies every value that converts; the old field and the values that did not " +
			"convert wait 30 days in Setup's bin. First read what it would do with GET on the same address and ?to=, and tell the person what will not convert. Ask the person first.",
		Input: args(object, "field string: the field's name, ending __c", "type string: text, long_text, email, phone, url, number, currency, percent, date, datetime, checkbox, picklist or multi_picklist",
			`values? objects: a picklist's values, each {"value": "Gold"}; left out, the field's values as they are`)})
}

// about is what this CRM is and was built from: its own version, and as the build stamped
// it, its commit and when that was made, and the kit's version. A build that carries no stamp says when its binary
// was made. For an Admin.
func about(v *engine.Viewer, _ *http.Request) (any, error) {
	if !v.Admin {
		return nil, &engine.Error{Status: http.StatusForbidden, Text: "Only an Admin reads Setup."}
	}
	out := map[string]string{"version": Version}
	info, _ := debug.ReadBuildInfo()
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			out["revision"] = s.Value
		case "vcs.time":
			out["built_at"] = s.Value
		}
	}
	for _, d := range info.Deps {
		if d.Path == "llocal.app/kit" {
			out["kit"] = d.Version
		}
	}
	if exe, err := os.Executable(); err == nil && out["built_at"] == "" {
		if made, err := os.Stat(exe); err == nil {
			out["built_at"] = made.ModTime().UTC().Format(time.RFC3339)
		}
	}
	return out, nil
}
