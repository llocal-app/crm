package app

import (
	"net/http"
	"os"
	"strconv"
	"strings"

	"llocal.app/kit"

	"github.com/llocal-app/crm/engine"
)

// Automation: flows, their runs, approvals, the addresses flows call, and due work. Setup's
// part is an Admin's; an approval is whoever it is asked of.

func flowRoutes(app *kit.App, a *api) {
	app.Get("/api/setup/flows", a.as(func(v *engine.Viewer, r *http.Request) (any, error) { return a.e.Flows(r.Context(), v) }))
	app.Post("/api/setup/flows", a.as(a.saveFlow))
	app.Post("/api/setup/flows/try", a.as(a.tryFlow))
	app.Get("/api/setup/flows/{id}", a.as(func(v *engine.Viewer, r *http.Request) (any, error) { return a.e.Flow(r.Context(), v, id(r)) }))
	app.Post("/api/setup/flows/{id}/switch", a.as(a.switchFlow))
	app.Post("/api/setup/flows/{id}/run", a.as(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Records []int64 `json:"record_ids"`
		}
		if err := sent(r, &in); err != nil {
			return nil, err
		}
		return a.e.RunFlow(r.Context(), v, id(r), in.Records)
	}))
	app.Get("/api/records/{object}/flows", a.as(func(v *engine.Viewer, r *http.Request) (any, error) {
		flows, err := a.e.FlowsToRun(r.Context(), v, r.PathValue("object"))
		return map[string]any{"flows": flows, "url": strings.TrimSuffix(os.Getenv("LLOCAL_URL"), "/") + "/o/" + r.PathValue("object")}, err
	}))
	app.Delete("/api/setup/flows/{id}", a.as(func(v *engine.Viewer, r *http.Request) (any, error) {
		return nil, a.e.RemoveFlow(r.Context(), v, id(r))
	}))
	app.Get("/api/setup/flows/{id}/runs", a.as(func(v *engine.Viewer, r *http.Request) (any, error) {
		before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		return a.e.Runs(r.Context(), v, id(r), before, limit)
	}))
	app.Get("/api/setup/runs/{id}", a.as(func(v *engine.Viewer, r *http.Request) (any, error) { return a.e.Run(r.Context(), v, id(r)) }))
	app.Post("/api/setup/runs/{id}/retry", a.as(func(v *engine.Viewer, r *http.Request) (any, error) {
		if err := a.e.RetryRun(r.Context(), v, id(r)); err != nil {
			return nil, err
		}
		return a.e.Run(r.Context(), v, id(r))
	}))
	app.Get("/api/setup/templates", a.as(func(v *engine.Viewer, r *http.Request) (any, error) { return a.e.Templates(r.Context(), v) }))
	app.Get("/api/setup/work", a.as(func(v *engine.Viewer, r *http.Request) (any, error) { return a.e.WorkState(r.Context(), v) }))
	app.Post("/api/setup/work/run", a.as(func(v *engine.Viewer, r *http.Request) (any, error) {
		worked, more, err := a.e.RunNow(r.Context(), v)
		return map[string]any{"worked": worked, "more": more}, err
	}))
	app.Get("/api/setup/jobs", a.as(func(v *engine.Viewer, r *http.Request) (any, error) { return a.e.GaveUp(r.Context(), v) }))
	app.Post("/api/setup/jobs/{id}/retry", a.as(func(v *engine.Viewer, r *http.Request) (any, error) { return nil, a.e.RetryJob(r.Context(), v, id(r)) }))
	app.Get("/api/setup/webhooks", a.as(func(v *engine.Viewer, r *http.Request) (any, error) { return a.e.Webhooks(r.Context(), v) }))
	app.Post("/api/setup/webhooks", a.as(a.saveWebhook))
	app.Delete("/api/setup/webhooks/{id}", a.as(func(v *engine.Viewer, r *http.Request) (any, error) {
		return nil, a.e.RemoveWebhook(r.Context(), v, id(r))
	}))
	app.Get("/api/approvals", a.as(func(v *engine.Viewer, r *http.Request) (any, error) { return a.e.Approvals(r.Context(), v) }))
	app.Get("/api/records/{object}/{id}/approval", a.as(func(v *engine.Viewer, r *http.Request) (any, error) {
		waiting, err := a.e.Pending(r.Context(), v, r.PathValue("object"), id(r))
		return map[string]any{"approval": waiting}, err
	}))
	app.Post("/api/approvals/{id}/approve", a.as(a.decide(true)))
	app.Post("/api/approvals/{id}/reject", a.as(a.decide(false)))
}

func (a *api) saveFlow(v *engine.Viewer, r *http.Request) (any, error) {
	var in engine.FlowSpec
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	saved, err := a.e.SaveFlow(r.Context(), v, in)
	if err != nil {
		return nil, err
	}
	return a.e.Flow(r.Context(), v, saved)
}

func (a *api) tryFlow(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		engine.FlowSpec
		Record int64 `json:"record_id"`
	}
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	return a.e.TryFlow(r.Context(), v, in.FlowSpec, in.Record)
}

func (a *api) switchFlow(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		On      bool `json:"on"`
		Version int  `json:"version"`
	}
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	if err := a.e.SwitchFlow(r.Context(), v, id(r), in.On, in.Version); err != nil {
		return nil, err
	}
	return a.e.Flow(r.Context(), v, id(r))
}

func (a *api) saveWebhook(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	}
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	saved, secret, err := a.e.SaveWebhook(r.Context(), v, in.Name, in.URL)
	if err != nil {
		return nil, err
	}
	return a.outside.secret(r, saved, "secret", secret, "/setup/api"), nil
}

func (a *api) decide(approve bool) func(*engine.Viewer, *http.Request) (any, error) {
	return func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Comment string `json:"comment"`
		}
		if r.ContentLength != 0 {
			if err := sent(r, &in); err != nil {
				return nil, err
			}
		}
		return nil, a.e.Decide(r.Context(), v, id(r), approve, in.Comment)
	}
}

const flowShape = `A flow is {name, object, trigger, trigger_detail, criteria, runs, stop_when, run_by, steps}. object is the record it is about, from describe_crm (left out only for a time of day). ` +
	`trigger is made, changed, made_or_changed, field_becomes ({field, value}), date_near ({field: a date, days: 7 for a week before it or -2 for two days after, hour}), ` +
	`time_of_day ({hour, minute}, in the company's time zone), form ({form}), activity ({kinds?: any of email_in, email_out, call, meeting, note, chat_in (a Slack message from outside), chat_out, none for all; words?: it says any of these words or phrases, whole, in any case: a keyword alert; at_least? and days?: ` +
	`with at least that many such activities in that many days on the record's account}: when one is logged or arrives on a record, as a reply or mail arrives), response_time ({metric?: first_reply, next_reply or resolution, none for any; warning?: true for its warning, ` +
	`else its breach}: a case's promise, once each; an escalation), or by_hand (only when someone runs it, with run_flow; any flow switched on can be run so). criteria is a formula in the CRM's formula language that must be true for it to run, and may use ` +
	`ISNEW(), ISCHANGED(field) and PRIORVALUE(field) for the record triggers. runs is each (the default: re-enrollment), once (once per record ever), day or week (at most once a calendar day or week per record). ` +
	`stop_when is a formula: a run under way whose record comes to meet it stops (unenrollment, a goal). run_by are roles besides Admins who may run it by hand (manual enrollment). steps run in order; each is {do, ...} with an optional if (a formula, on the record when its turn comes) ` +
	`and on (approved or rejected: only after that answer to the last ask; yes or no: only on that side of the last branch): set {values}, create {object, values}, task {owner: true | manager: true (a Manager sharing a team with the record's owner) | user | round, message: its subject, days?: due that many days on}: a task tied to the record, mail {template, to?: a formula giving the address}, ` +
	`tell {user | owner: true | manager: true | team | role, message, slack?: a Slack channel's id (from slack_channels; a private one once the app is invited to it), slack_name? and slack_private?: that channel's name and is_private as slack_channels gave them, so the alert log names it even once Slack hides it from the app, teams?: a Teams channel's id, in_slack?: true to tell the people named in Slack too, once_per?: hour, day or week: Slack is told of one record at most once in that time, and one held back is in the alert log}, assign {user | team | round: a team whose members take turns, skipping who is away; on a case, how: turn or fewest (to whoever has fewest open), and only those holding every skill it needs and under their most open cases at once, else it waits in the team's queue}, skills {skills: ids from list_routing_skills}: what a case needs of whoever takes it, ` +
	`wait {days | hours | until: a formula giving a date; open_hours?: true to count only business hours, the case's or the company's} or {holds: a formula, days | hours: at most}: until the record meets it, then on either way, ` +
	`ask {user | owner: true | manager: true (the owner's manager) | team, message}: the record can't be changed until they answer, call {webhook}, enrol {sequence}: the lead or contact, from its owner's mailbox, ` +
	`branch {if}: an If whose steps are those with on yes, and Otherwise those with on no, one level. A value that starts with = is a formula; a message may hold merge fields like {{Account.Name}}.`

func flowTools(app *kit.App) {
	app.Tool("GET /api/setup/flows", kit.Tool{Name: "list_flows", Title: "List the flows",
		Description: "For an Admin: every flow (an automation: when this happens, if that holds, do these steps), each with its id, name, object, trigger, whether it is switched on, " +
			"the version that runs and the newest version, when it last ran, how its last run ended and its error, and how many runs failed in the last day. It changes nothing."})
	app.Tool("GET /api/setup/flows/{id}/runs", kit.Tool{Name: "flow_runs", Title: "Read a flow's runs",
		Description: "For an Admin: a flow's runs, newest first, 50 at a time: each with its state (running, waiting, done, failed), the record it is about, when it started and ended, " +
			"and step by step what each step did, how long it took, and for a failed one the sentence that says why. Use it to explain why a flow did or did not do something. It changes nothing.",
		Input: args("id integer: the flow's id, from list_flows", "before? integer: a run's id, for the runs before it", "limit? integer: how many, 100 at most")})
	app.Tool("POST /api/setup/flows", kit.Tool{Name: "save_flow", Title: "Save a flow",
		Description: "For an Admin: saves a flow as a new version, switched off: it runs nothing until the Admin switches it on in Setup. With id, it is a new version of that flow and the " +
			"version that runs goes on running. A refusal is a sentence for each part that is wrong, said against where it is (steps.2.values.status, criteria:14 for a formula's 14th character). " +
			flowShape + " Ask the person first.",
		Input: args("id? integer: the flow to make a new version of", "name string: what the flow is called", "object? string: the object its records are",
			"trigger string: made, changed, made_or_changed, field_becomes, date_near, time_of_day, form, activity, response_time or by_hand", "trigger_detail? object: what the trigger needs",
			"criteria? string: a formula that must be true", "runs? string: each, once, day or week", "stop_when? string: a formula that stops a run under way",
			"run_by? strings: roles besides Admins who may run it by hand", "steps objects: what it does, in order")})
	app.Tool("POST /api/setup/flows/{id}/run", kit.Tool{Name: "run_flow", Title: "Run a flow on records",
		Description: "Starts a flow switched on, by hand, on up to 250 records of its object at once: manual enrollment, or enroll in a workflow. For whoever may change the records and is an Admin " +
			"or holds a role the flow lets run it. Its criteria are still asked, and how often it runs for a record still kept. It answers how many runs started, each record it started none for " +
			"and why (gone: not there or not yours to change; waits: for an approval; unmet: its criteria; ran: as often as the flow runs for a record), and url, where to see them. " +
			"Use it to turn a judgement about records into the flow's action. Ask the person first.",
		Input: args("id integer: the flow's id, from flows_to_run or list_flows", "record_ids integers: the records, from find_records")})
	app.Tool("GET /api/records/{object}/flows", kit.Tool{Name: "flows_to_run", Title: "Flows you may run",
		Description: "The flows switched on about an object's records that you may run by hand with run_flow, each with its id and name, and url, the object's list. It changes nothing.",
		Input:       args("object string: the object, from describe_crm")})
	app.Tool("DELETE /api/setup/flows/{id}", kit.Tool{Name: "remove_flow", Title: "Remove a flow",
		Description: "For an Admin: removes a flow the company made, with its versions and its runs, for good: runs that wait stop, and an approval it asked is withdrawn. " +
			"A ready-made flow can't be removed, only switched off. Ask the person first.",
		Input: args("id integer: the flow's id, from list_flows")})
}
