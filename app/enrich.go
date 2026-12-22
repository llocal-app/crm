package app

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/llocal-app/crm/base/app"
	base "github.com/llocal-app/crm/base/engine"

	"llocal.app/kit"

	"github.com/llocal-app/crm/engine"
)

// Company data, filled in by the company's own AI agent from public pages (the skill
// crm-enrich-companies). The CRM has no data vendor and no AI of its own: the two first are the
// agent's way in, as the person it works for, and they hold the rules whatever the agent does.
// Every fill is part of a run, which has its page: what the agent filled, from which pages,
// what it skipped and why, and the companies it was unsure of, for the person to choose; with
// Undo for a value, a record or the whole run.
//
//	GET  /api/enrich/{object}               ?id= view= filter= q= fields= limit= run=: records with company fields blank
//	POST /api/records/{object}/{id}/enrich  fill the blank ones, with the pages they came from
//	GET  /api/enrich/runs                   the runs the person may see
//	GET  /api/enrich/runs/{id}              one run, with each record of it they may read
//	POST /api/enrich/runs/{id}/undo         take back what a run filled
//	POST /api/enrich/lines/{id}/undo        take back what a run filled on one record
//	POST /api/enrich/values/{id}/undo       take back one value
//	POST /api/enrich/lines/{id}/take        {match}: fill a record from one of the companies the agent was unsure of
//	POST /api/enrich/lines/{id}/reject      none of them
//	GET  /api/records/{object}/{id}/filled  the values agents filled that a record still has

func (a *api) enrichRoutes() {
	a.Get("/api/enrich/{object}", a.As(a.gaps))
	a.Post("/api/records/{object}/{id}/enrich", a.As(a.enrich))
	a.Get("/api/enrich/runs", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.EnrichRuns(r.Context(), v) }))
	a.Get("/api/enrich/runs/{id}", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.EnrichRun(r.Context(), v, app.ID(r)) }))
	a.Post("/api/enrich/runs/{id}/undo", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.UndoRun(r.Context(), v, app.ID(r)) }))
	a.Post("/api/enrich/lines/{id}/undo", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.UndoLine(r.Context(), v, app.ID(r)) }))
	a.Post("/api/enrich/values/{id}/undo", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		run, err := a.e.UndoFilled(r.Context(), v, app.ID(r))
		return map[string]int64{"run": run}, err
	}))
	a.Post("/api/enrich/lines/{id}/take", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in struct {
			Match int `json:"match"`
		}
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		return a.e.TakeMatch(r.Context(), v, app.ID(r), in.Match)
	}))
	a.Post("/api/enrich/lines/{id}/reject", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		run, err := a.e.RejectMatch(r.Context(), v, app.ID(r))
		return map[string]int64{"run": run}, err
	}))
	a.Get("/api/records/{object}/{id}/filled", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		return a.e.FilledOn(r.Context(), v, r.PathValue("object"), app.ID(r))
	}))
	a.Tool("GET /api/enrich/{object}", kit.Tool{Name: "find_company_gaps", Title: "Find records with company data missing",
		Description: "Accounts, or open leads, whose company fields are blank, for you to fill from public pages with fill_company_data: an account's website, industry, " +
			"employees, phone, billing address, description, parent account and annual revenue; a lead's company, website, industry, employees and annual revenue; and custom " +
			"fields the person names. Only records the person may change, and none looked for in the last 30 days. Accounts come by their open pipeline, the largest first, " +
			"then the newest; leads the newest first. Answers count (how many in all), currency and currency_digits (money is in the smallest unit), fields (those you may fill, " +
			"a picklist's with its values), records: each with its id, url (its page), what it has (an account's name, website, domains and address; a lead's company, website and " +
			"email_domain, never the person) and blank, its empty fields; url, the page of every run; and with run, run_url, that run's page. Each record filled, or marked as " +
			"looked for, leaves the list: call again for the next. With id, that one record, however it stands.",
		Input: app.Args("object string: account or lead", "id? integer: one record, from find_records or search_crm", "view? integer: only the records of this list view: its id, from the view's address (?view=12)",
			`filter? strings: conditions as find_records takes them, like "billing_country = Canada"`, "fields? string: custom fields the person named, separated by commas, like tier__c",
			"limit? integer: how many records, 20 unless set and 50 at most; 0 for only how many", "run? integer: the run you are working in, from fill_company_data, for its run_url")})
	a.Tool("POST /api/records/{object}/{id}/enrich", kit.Tool{Name: "fill_company_data", Title: "Fill a record's company data",
		Description: "Fills an account's or an open lead's blank company fields with what you found on public pages, as the person: only fields find_company_gaps offers, " +
			"and only blank ones; one already filled is left and answered in kept, unless the person asked for this one record and said to replace what is there (replace). " +
			"Each value becomes a line of the record's history through you, which the person can undo there, and one note on the record names each value and the pages it " +
			"came from (sources, needed with any value). Money is a whole number of the currency's smallest unit, a picklist is one of its values, the parent account is the id of one " +
			"already in the CRM. Not sure which company it is: no values, and in matches the ones it could be (3 at most), each with its name, the values it would fill and its " +
			"sources: they wait on the run's page for the person to choose. Found nothing: no values, and skipped saying why in a few words. Either way the record is not offered " +
			"again for 30 days. Every fill is part of a run, which has a page the person watches as you work: the first fill of a new ask gives asked (what the person asked " +
			"for, in a sentence) and planned (how many records they agreed to); then pass run, from its answer, on every fill after. It changes nothing else: no owner, stage, " +
			"person or mail. Answers state (filled, skipped or unsure), filled, kept, domains (those added), note_id, run, run_url (the run's page) and url (the record's).",
		Input: app.Args("object string: account or lead", "id integer: the record's id",
			"values? object: the fields to fill, by name, as find_company_gaps lists them; leave out what was not found",
			"domains? strings: an account's email domains, like acme.example; added only where it has none", "sources? strings: the address of each page the values came from",
			"replace? boolean: true only when the person asked for this one record and said to replace what is filled",
			"matches? objects: when you are not sure which company it is, those it could be: each {name, values, domains, sources}",
			"skipped? string: when you fill nothing, why, in a few words: Nothing published, Two companies by that name",
			"run? integer: the run this fill is part of, from the answer to the first", "asked? string: on the first fill of a new ask, what the person asked for, in a sentence",
			"planned? integer: on the first fill, how many records the person agreed to")})
	a.Tool("GET /api/enrich/runs", kit.Tool{Name: "company_data_runs", Title: "List the company data runs",
		Description: "Each run of filling company data the person may see, the last worked first: who asked, through which agent, what they asked for, how many records were " +
			"planned, when it started and last worked, and counts of the records filled, skipped and unsure (waiting for the person to choose), counting only records the " +
			"person may read. Answers each with its id; url is the page that lists them."})
	a.Tool("GET /api/enrich/runs/{id}", kit.Tool{Name: "read_company_data_run", Title: "Read a company data run",
		Description: "One run as its page shows it: each record of it the person may read (its line id, object, record_id, name, state), each value filled with its id, field, " +
			"value, old_value when it replaced one, and state (in, undone, or changed since), the domains added, the pages they came from, why a record was skipped, and for " +
			"one the agent was unsure of, the matches it could be. Answers url, the run's page.",
		Input: app.Args("id integer: the run, from company_data_runs or fill_company_data")})
	a.Tool("POST /api/enrich/runs/{id}/undo", kit.Tool{Name: "undo_company_data_run", Title: "Undo a company data run",
		Description: "Takes back everything a run filled that is still as it filled it, on every record of it the person may change: each value, and each email domain added. " +
			"Answers how many were undone, and how many were left because they were changed since or are not the person's to change. Ask the person first.",
		Input: app.Args("id integer: the run")})
	a.Tool("POST /api/enrich/lines/{id}/undo", kit.Tool{Name: "undo_company_data_record", Title: "Undo a run's company data on one record",
		Description: "Takes back what a run filled on one record: its values still as filled, and the email domains it added. Answers undone and left. Ask the person first.",
		Input:       app.Args("id integer: the record's line in the run, lines[].id from read_company_data_run")})
	a.Tool("POST /api/enrich/values/{id}/undo", kit.Tool{Name: "undo_company_value", Title: "Undo one value of company data",
		Description: "Takes back one value a run filled, as Undo in the record's history does: refused when it was changed since. Ask the person first.",
		Input:       app.Args("id integer: the value, values[].id from read_company_data_run")})
	a.Tool("POST /api/enrich/lines/{id}/take", kit.Tool{Name: "choose_company_match", Title: "Choose the company a record is",
		Description: "For a record the agent was unsure of: fills it, as the person, with what was found for the company they chose, blank fields only, with its note. Only on " +
			"the person's word: it is their choice which company it is.",
		Input: app.Args("id integer: the record's line in the run", "match integer: which of its matches, counting from 0")})
	a.Tool("POST /api/enrich/lines/{id}/reject", kit.Tool{Name: "reject_company_matches", Title: "Say a record is none of the companies offered",
		Description: "For a record the agent was unsure of: none of its matches is it. Nothing is filled, and the record is skipped in the run. Only on the person's word.",
		Input:       app.Args("id integer: the record's line in the run")})
}

func (a *api) gaps(v *base.Viewer, r *http.Request) (any, error) {
	q, err := a.Asked(v, r)
	if err != nil {
		return nil, err
	}
	in := r.URL.Query()
	one, _ := strconv.ParseInt(in.Get("id"), 10, 64)
	limit := 20
	if in.Has("limit") {
		limit, _ = strconv.Atoi(in.Get("limit"))
	}
	out, err := a.e.Gaps(r.Context(), v, q, app.List(in.Get("fields")), one, limit)
	if run, _ := strconv.ParseInt(in.Get("run"), 10, 64); err == nil && run > 0 {
		out.RunURL = a.e.Address(fmt.Sprint("/company-data/", run))
	}
	return out, err
}

func (a *api) enrich(v *base.Viewer, r *http.Request) (any, error) {
	var in engine.CompanyData
	if err := app.Sent(r, &in); err != nil {
		return nil, err
	}
	return a.e.Enrich(r.Context(), v, r.PathValue("object"), app.ID(r), in)
}
