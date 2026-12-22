package app

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/llocal-app/crm/base/engine"

	"llocal.app/kit"
)

func (a *App) flowRoutes(on shared) {
	on.Get("/api/setup/flows", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.Flows(r.Context(), v) }))
	on.Post("/api/setup/flows", a.As(a.saveFlow))
	on.Post("/api/setup/flows/try", a.As(a.tryFlow))
	on.Get("/api/setup/flows/{id}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.Flow(r.Context(), v, ID(r)) }))
	on.Post("/api/setup/flows/{id}/switch", a.As(a.switchFlow))
	on.Post("/api/setup/flows/{id}/run", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Records []int64        `json:"record_ids"`
			Inputs  map[string]any `json:"inputs"`
		}
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		return a.E.RunFlow(r.Context(), v, ID(r), in.Records, in.Inputs)
	}))
	on.Get("/api/records/{object}/flows", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		flows, err := a.E.FlowsToRun(r.Context(), v, r.PathValue("object"))
		return map[string]any{"flows": flows, "url": a.E.Address("/o/" + r.PathValue("object"))}, err
	}))
	on.Delete("/api/setup/flows/{id}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return nil, a.E.RemoveFlow(r.Context(), v, ID(r))
	}))
	on.Get("/api/setup/flows/{id}/runs", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		return a.E.Runs(r.Context(), v, ID(r), before, limit)
	}))
	on.Get("/api/setup/flows/log", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		q := r.URL.Query()
		flow, _ := strconv.ParseInt(q.Get("flow"), 10, 64)
		limit, _ := strconv.Atoi(q.Get("limit"))
		return a.E.FlowLog(r.Context(), v, flow, q.Get("outcome"), q.Get("before"), limit)
	}))
	on.Post("/api/setup/flows/{id}/address", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		address, err := a.E.FlowAddress(r.Context(), v, ID(r))
		if err != nil {
			return nil, err
		}
		return a.secret(r, ID(r), "address", address, fmt.Sprintf("/setup/flows/%d", ID(r))), nil
	}))
	on.Get("/api/setup/runs/{id}/lines", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
		return a.E.RunLines(r.Context(), v, ID(r), after, r.URL.Query().Get("wrong") != "")
	}))
	on.Get("/api/setup/runs/{id}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.Run(r.Context(), v, ID(r)) }))
	on.Post("/api/setup/runs/{id}/retry", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		if err := a.E.RetryRun(r.Context(), v, ID(r)); err != nil {
			return nil, err
		}
		return a.E.Run(r.Context(), v, ID(r))
	}))
	on.Get("/api/setup/work", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.WorkState(r.Context(), v) }))
	on.Post("/api/setup/work/run", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		worked, more, err := a.E.RunNow(r.Context(), v)
		return map[string]any{"worked": worked, "more": more}, err
	}))
	on.Get("/api/setup/jobs", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.GaveUp(r.Context(), v) }))
	on.Post("/api/setup/jobs/{id}/retry", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return nil, a.E.RetryJob(r.Context(), v, ID(r)) }))
	on.Get("/api/setup/webhooks", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.Webhooks(r.Context(), v) }))
	on.Post("/api/setup/webhooks", a.As(a.saveWebhook))
	on.Delete("/api/setup/webhooks/{id}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return nil, a.E.RemoveWebhook(r.Context(), v, ID(r))
	}))
	on.Get("/api/approvals", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.Approvals(r.Context(), v) }))
	on.Get("/api/records/{object}/{id}/approval", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		waiting, err := a.E.Pending(r.Context(), v, r.PathValue("object"), ID(r))
		return map[string]any{"approval": waiting}, err
	}))
	on.Post("/api/approvals/{id}/approve", a.As(a.decide(true)))
	on.Post("/api/approvals/{id}/reject", a.As(a.decide(false)))
	a.flowTools(on)
}

func (a *App) saveFlow(v *engine.Viewer, r *http.Request) (any, error) {
	var in engine.FlowSpec
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	saved, err := a.E.SaveFlow(r.Context(), v, in)
	if err != nil {
		return nil, err
	}
	return a.E.Flow(r.Context(), v, saved)
}

func (a *App) tryFlow(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		engine.FlowSpec
		Record int64 `json:"record_id"`
	}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	return a.E.TryFlow(r.Context(), v, in.FlowSpec, in.Record)
}

func (a *App) switchFlow(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		On      bool `json:"on"`
		Version int  `json:"version"`
	}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	if err := a.E.SwitchFlow(r.Context(), v, ID(r), in.On, in.Version); err != nil {
		return nil, err
	}
	return a.E.Flow(r.Context(), v, ID(r))
}

func (a *App) saveWebhook(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	saved, secret, err := a.E.SaveWebhook(r.Context(), v, in.Name, in.URL)
	if err != nil {
		return nil, err
	}
	return a.secret(r, saved, "secret", secret, "/setup/api"), nil
}

func (a *App) decide(approve bool) func(*engine.Viewer, *http.Request) (any, error) {
	return func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Comment string `json:"comment"`
		}
		if r.ContentLength != 0 {
			if err := Sent(r, &in); err != nil {
				return nil, err
			}
		}
		return nil, a.E.Decide(r.Context(), v, ID(r), approve, in.Comment)
	}
}

const flowShape = `A flow is {name, object, trigger, trigger_detail, criteria, runs, stop_when, run_by, steps}. object is the record it is about, from describe_{name} (left out only for a time of day). ` +
	`trigger is made, changed, made_or_changed, field_becomes ({field, value}), date_near ({field: a date, days: 7 for a week before it or -2 for two days after, hour}), ` +
	`time_of_day ({hour, minute}, in the company's time zone), activity ({kinds?: any of what a timeline holds, none for all; words?: it says any of these words or phrases, whole, in any case: a keyword alert; at_least? and days?: ` +
	`with at least that many in that many days}: when one is logged or arrives on a record), deleted, restored, any_change, ` +
	`or by_hand (only when someone runs it, with run_flow; any flow switched on can be run so). criteria is a formula in {app}'s formula language that must be true for it to run, and may use ` +
	`ISNEW(), ISCHANGED(field) and PRIORVALUE(field) for the record triggers. runs is each (the default), once (once per record ever), day or week (at most once a calendar day or week per record). ` +
	`stop_when is a formula: a run under way whose record comes to meet it stops. run_by are roles besides Admins who may run it by hand. steps run in order; each is {do, ...} with an optional if (a formula, on the record when its turn comes) ` +
	`and on (approved or rejected: only after that answer to the last ask; yes or no: only on that side of the last branch): set {values}, create {object, values}, ` +
	`tell {user | owner: true | manager: true (a Manager sharing a team with the record's owner) | team | role, message}, assign {user | team | round: a team whose members take turns, skipping who is away}, ` +
	`wait {days | hours | until: a formula giving a date; open_hours?: true to count only business hours} or {holds: a formula, days | hours: at most}: until the record meets it, then on either way, ` +
	`ask {user | owner: true | manager: true (the owner's manager) | team, message}: the record can't be changed until they answer, call {webhook}, ` +
	`branch {if}: an If whose steps are those with on yes, and Otherwise those with on no, one level. A value that starts with = is a formula; a message may hold merge fields like {{Name}}.`

func (a *App) flowTools(on shared) {
	on.Tool("GET /api/setup/flows", kit.Tool{Name: "list_flows", Title: "List the flows",
		Description: "For an Admin: every flow (an automation: when this happens, if that holds, do these steps), each with its id, name, object, trigger, whether it is switched on, " +
			"the version that runs and the newest version, when it last ran, how its last run ended and its error, and how many runs failed in the last day. It changes nothing."})
	on.Tool("GET /api/setup/flows/{id}/runs", kit.Tool{Name: "flow_runs", Title: "Read a flow's runs",
		Description: "For an Admin: a flow's runs, newest first, 50 at a time: each with its state (running, waiting, done, failed), the record it is about, when it started and ended, " +
			"and step by step what each step did, how long it took, and for a failed one the sentence that says why. Use it to explain why a flow did or did not do something. It changes nothing.",
		Input: Args("id integer: the flow's id, from list_flows", "before? integer: a run's id, for the runs before it", "limit? integer: how many, 100 at most")})
	on.Tool("POST /api/setup/flows", kit.Tool{Name: "save_flow", Title: "Save a flow",
		Description: "For an Admin: saves a flow as a new version, switched off: it runs nothing until the Admin switches it on in Setup. With id, it is a new version of that flow and the " +
			"version that runs goes on running. A refusal is a sentence for each part that is wrong, said against where it is (steps.2.values.status, criteria:14 for a formula's 14th character). " +
			flowShape + " Ask the person first.",
		Input: Args("id? integer: the flow to make a new version of", "name string: what the flow is called", "object? string: the object its records are",
			"trigger string: when it starts", "trigger_detail? object: what the trigger needs",
			"criteria? string: a formula that must be true", "runs? string: each, once, day or week", "stop_when? string: a formula that stops a run under way",
			"run_by? strings: roles besides Admins who may run it by hand", "steps objects: what it does, in order")})
	on.Tool("POST /api/setup/flows/{id}/run", kit.Tool{Name: "run_flow", Title: "Run a flow on records",
		Description: "Starts a flow switched on, by hand, on up to 250 records of its object at once. For whoever may change the records and is an Admin " +
			"or holds a role the flow lets run it. Its criteria are still asked, and how often it runs for a record still kept. It answers how many runs started, each record it started none for " +
			"and why (gone: not there or not yours to change; waits: for an approval; unmet: its criteria; ran: as often as the flow runs for a record), and url, where to see them. " +
			"Use it to turn a judgement about records into the flow's action. Ask the person first.",
		Input: Args("id integer: the flow's id, from flows_to_run or list_flows", "record_ids integers: the records, from find_records")})
	on.Tool("GET /api/records/{object}/flows", kit.Tool{Name: "flows_to_run", Title: "Flows you may run",
		Description: "The flows switched on about an object's records that you may run by hand with run_flow, each with its id and name, and url, the object's list. It changes nothing.",
		Input:       Args("object string: the object, from describe_{name}")})
	on.Tool("DELETE /api/setup/flows/{id}", kit.Tool{Name: "remove_flow", Title: "Remove a flow",
		Description: "For an Admin: removes a flow the company made, with its versions and its runs, for good: runs that wait stop, and an approval it asked is withdrawn. " +
			"A ready-made flow can't be removed, only switched off. Ask the person first.",
		Input: Args("id integer: the flow's id, from list_flows")})
}
