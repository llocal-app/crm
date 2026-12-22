package app

import (
	"net/http"
	"os"
	"runtime/debug"
	"time"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"

	"llocal.app/kit"
)

// What Setup's screens ask beyond what api.go, access.go and sales.go answer: what waits in
// Setup's bin, a formula checked as it is typed, a rule tried on a record, a field's change
// of type and what it would do, the sections of a record's page, picklist values added to,
// and the company's settings.

func (a *App) setupRoutes(on shared) {
	on.Post("/api/setup/objects", a.As(a.makeObject))
	on.Patch("/api/setup/objects/{object}", a.As(a.changeObject))
	on.Delete("/api/setup/objects/{object}", a.As(a.removeObject))
	on.Post("/api/setup/objects/{object}/restore", a.As(a.restoreObject))
	on.Post("/api/setup/fields", a.As(a.makeField))
	on.Patch("/api/setup/fields/{object}/{field}", a.As(a.changeField))
	on.Delete("/api/setup/fields/{object}/{field}", a.As(a.removeField))
	on.Post("/api/setup/fields/{id}/restore", a.As(a.restoreField))
	on.Post("/api/setup/rules/{object}", a.As(a.saveRule))
	on.Delete("/api/setup/rules/{id}", a.As(a.removeRule))
	on.Get("/api/setup/removed", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.Removed(r.Context(), v) }))
	on.Post("/api/setup/formula", a.As(a.checkFormula))
	on.Post("/api/setup/rules/{object}/try", a.As(a.tryRule))
	on.Get("/api/setup/fields/{object}/{field}/type", a.As(a.conversion))
	on.Put("/api/setup/fields/{object}/{field}/type", a.As(a.changeType))
	on.Post("/api/setup/fields/{object}/{field}/values", a.As(a.addValues))
	on.Put("/api/setup/sections/{object}", a.As(a.saveSections))
	on.Get("/api/setup/about", a.As(a.about))
	on.Get("/api/setup/company", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.Company(r.Context(), v) }))
	on.Put("/api/setup/company", a.As(a.setCompany))
	// A company never given a time zone takes its first Admin's browser's: {time_zone}.
	on.Post("/api/setup/zone", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Zone string `json:"time_zone"`
		}
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		return nil, a.E.LearnZone(r.Context(), v, in.Zone)
	}))
	a.setupTools(on)
}

func (a *App) setCompany(v *engine.Viewer, r *http.Request) (any, error) {
	var in engine.CompanySettings
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	if err := a.E.SetCompany(r.Context(), v, in); err != nil {
		return nil, err
	}
	return a.E.Company(r.Context(), v)
}

func (a *App) setupTools(on shared) {
	on.Tool("POST /api/setup/fields", kit.Tool{Name: "add_field", Title: "Add a custom field",
		Description: "Adds a field to an object, for an Admin. Its name is made from the label and ends __c. Types: text, long_text, rich_text, number, currency, percent, " +
			"date, datetime, checkbox, picklist, multi_picklist, email, phone, url, lookup, auto_number, formula, rollup. Answers the field. Ask the person first.",
		Input: Args(Object, "label string: what people call it, like Due Date", "type string: one of the types",
			`values? objects: a picklist's values, in order, each {"value": "Gold"}, or with controlling_field {"value": "Gold", "when": ["Retail"]}: offered only while that field is Retail`,
			"controlling_field? string: another picklist of the object whose value says which of these values are offered: a value with a when only while it holds one of those",
			"lookup? string: the object a lookup points at", "on_delete? string: for a lookup: clear, cascade or restrict",
			"formula? string: a formula field's formula, in {app}'s formula language, like Amount * 2", "formula_type? string: what the formula gives: text, number, currency, percent, date, datetime or checkbox",
			"rollup? object: {fn: count, sum, min or max; object: the object whose records look up to this one; lookup: their lookup field; field: the field to sum}",
			"format? string: an auto_number's format, like INV-{0000}", "scale? integer: a number's decimal places", "help? string: a line of help",
			"default_value? string: what a new record starts with", "is_required? boolean", "is_unique? boolean", "is_indexed? boolean: it is filtered often", "is_tracked? boolean: its changes are kept in history",
			"is_searchable? boolean: its text is searched")})
	on.Tool("PATCH /api/setup/fields/{object}/{field}", kit.Tool{Name: "change_field", Title: "Change a field",
		Description: "Changes a field, for an Admin: its label, help, default_value, whether it is required, tracked, searchable or filtered often, a formula field's formula, " +
			"a picklist's values (the whole list in order: a value left out is retired, not deleted) and the picklist they depend on, or a custom field's name, which rewrites the formulas that name it.",
		Input: Args(Object, "field string: the field's name", "label? string", "help? string", "default_value? string", "name? string: a custom field's new name",
			"formula? string", `values? objects: the whole list, each {"value": "Gold"}, or with controlling_field {"value": "Gold", "when": ["Retail"]}: offered only while that field is Retail`,
			"controlling_field? string: the picklist these values depend on; empty for none", "is_required? boolean", "is_tracked? boolean", "is_searchable? boolean", "is_indexed? boolean")})
	on.Tool("DELETE /api/setup/fields/{object}/{field}", kit.Tool{Name: "remove_field", Title: "Remove a custom field",
		Description: "Removes a custom field, for an Admin: it is gone from every screen at once, and its values go for good 30 days on. Ask the person first.",
		Input:       Args(Object, "field string: the field's name, ending __c")})
	on.Tool("POST /api/setup/fields/{id}/restore", kit.Tool{Name: "restore_field", Title: "Restore a removed field",
		Description: "Puts back a custom field removed in the last 30 days, with its values.", Input: Args("id integer: the field's id")})
	on.Tool("POST /api/setup/rules/{object}", kit.Tool{Name: "save_rule", Title: "Save a validation rule",
		Description: "Makes a validation rule on an object, for an Admin, or with id changes one: when its criteria are true of a save, the save is refused with its " +
			"message, shown beside its field. Criteria are a formula in {app}'s formula language that gives true or false, and may use ISNEW(), ISCHANGED(field) " +
			"and PRIORVALUE(field): AND(ISCHANGED(Amount), Amount < PRIORVALUE(Amount)). describe_{name} lists an object's rules' ids. Answers the rule's id. Ask the person first.",
		Input: Args(Object, "name string: what the rule is called, like Amount only goes up", "criteria string: when this is true, the save is refused",
			"message string: the sentence people are shown, saying what to change", "field? string: the field to show the message beside; left out, at the top",
			"is_active? boolean: false to keep the rule without it refusing anything", "id? integer: an existing rule to change")})
	on.Tool("DELETE /api/setup/rules/{id}", kit.Tool{Name: "remove_rule", Title: "Remove a validation rule",
		Description: "Deletes a validation rule, for an Admin. To stop it refusing for a while, save it with is_active false instead.", Input: Args("id integer: the rule's id")})
	on.Tool("POST /api/setup/objects", kit.Tool{Name: "add_object", Title: "Add a custom object",
		Description: "Makes a custom object, for an Admin: its records have a name, an owner, list views, search and the Recycle Bin from the start. Its name is made from " +
			"the label and ends __c. Answers the object. Ask the person first.",
		Input: Args("label string: one record of it, like Project", "plural_label? string: several, like Projects", "tab? string: {homes}, to give it a tab there",
			"default_access? string: edit (everyone changes every record), read or private", "name_format? string: number its records instead of naming them, like P-{0000}",
			"fields? objects: fields to add to it, each as add_field takes them")})
	on.Tool("PATCH /api/setup/objects/{object}", kit.Tool{Name: "change_object", Title: "Change an object",
		Description: "Changes an object's label, plural label or default access, for an Admin.",
		Input:       Args(Object, "label? string", "plural_label? string", "icon? string", "default_access? string: edit, read or private")})
	on.Tool("DELETE /api/setup/objects/{object}", kit.Tool{Name: "remove_object", Title: "Remove a custom object",
		Description: "Removes a custom object, for an Admin: it is gone at once, and its records go for good 30 days on. Ask the person first.", Input: Args(Object)})
	on.Tool("POST /api/setup/objects/{object}/restore", kit.Tool{Name: "restore_object", Title: "Restore a removed object",
		Description: "Puts back a custom object removed in the last 30 days, with its records.", Input: Args(Object)})
	on.Tool("GET /api/setup/company", kit.Tool{Name: "read_company", Title: "Read the company's settings",
		Description: "The company's settings, for an Admin: its name, currency, time zone, the month its year starts in (fiscal_year_month, 1 to 12: every quarter " +
			"and year in reports and dashboards counts from it), and the hours it works.", Input: Args()})
	on.Tool("PUT /api/setup/company", kit.Tool{Name: "change_company", Title: "Change the company's settings",
		Description: "Sets the company's settings, for an Admin: send them whole, as read_company gives them, changed. Changing fiscal_year_month moves every " +
			"quarter and year reports count. Ask the person first.",
		Input: Args("name string", "currency string: three letters, like USD", "time_zone string: like America/Denver", "fiscal_year_month integer: 1 to 12",
			`hours objects: each {"weekday": 1, "from_minute": 540, "to_minute": 1020}, 0 is Sunday`)})
	on.Tool("POST /api/setup/fields/{object}/{field}/values", kit.Tool{Name: "add_picklist_values", Title: "Add values to a picklist",
		Description: "Adds values to the end of a picklist field's list, for an Admin, keeping every value it has. A value already there, even retired, is left as it is. " +
			"To rename, reorder, colour or retire values, use change_field with the whole list. Answers the field with its values. Ask the person first.",
		Input: Args(Object, "field string: the picklist's name, from describe_{name}", `values objects: the values to add, each {"value": "Gold"}, or {"value": "Gold", "color": "v1"}`)})
	on.Tool("PUT /api/setup/fields/{object}/{field}/type", kit.Tool{Name: "change_field_type", Title: "Change a field's type",
		Description: "Changes a custom field's type, for an Admin. A safe change (text to long text, a picklist to text, a number to a percent) is made in place. Any " +
			"other makes a new field of the same name, label, access and history and copies every value that converts; the old field and the values that did not " +
			"convert wait 30 days in Setup's bin. First read what it would do with GET on the same address and ?to=, and tell the person what will not convert. Ask the person first.",
		Input: Args(Object, "field string: the field's name, ending __c", "type string: text, long_text, email, phone, url, number, currency, percent, date, datetime, checkbox, picklist or multi_picklist",
			`values? objects: a picklist's values, each {"value": "Gold"}; left out, the field's values as they are`)})
}

// about is what this CRM is and was built from: its own version, and as the build stamped
// it, its commit and when that was made, and the kit's version. A build that carries no stamp says when its binary
// was made. For an Admin.
func (a *App) about(v *engine.Viewer, _ *http.Request) (any, error) {
	if !v.Admin {
		return nil, engine.Refusing(http.StatusForbidden, i18n.T("setup.read_admin", "Only an Admin reads Setup."))
	}
	out := map[string]string{"version": a.Version}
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
