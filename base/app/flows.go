package app

import (
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"strconv"

	"github.com/llocal-app/crm/base/engine"

	"llocal.app/kit"
)

func (a *App) flowRoutes(on shared) {
	on.Get("/api/setup/flows", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return a.E.Flows(r.Context(), v, asked(r, "within"))
	}))
	on.Post("/api/setup/flows", a.As(a.saveFlow))
	on.Post("/api/setup/flows/try", a.As(a.tryFlow))
	on.Post("/api/setup/flows/ready/{key}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in engine.FlowSpec
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		id, err := a.E.TakeReady(r.Context(), v, r.PathValue("key"), in)
		if err != nil {
			return nil, err
		}
		return a.E.Flow(r.Context(), v, id)
	}))
	on.Get("/api/setup/flows/{id}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.Flow(r.Context(), v, ID(r)) }))
	on.Get("/api/setup/flows/{id}/file", a.Stream(func(v *engine.Viewer, w http.ResponseWriter, r *http.Request) error {
		f, err := a.E.FlowOut(r.Context(), v, ID(r))
		if err != nil {
			return err
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Name + ".flow.json"}))
		out := json.NewEncoder(w)
		out.SetIndent("", "  ")
		return out.Encode(f)
	}))
	on.Post("/api/setup/flows/file", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in engine.FlowFile
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		var within []int64
		if place := asked(r, "within"); place != 0 {
			within = []int64{place}
		}
		id, err := a.E.FlowIn(r.Context(), v, in, within)
		if err != nil {
			return nil, err
		}
		return a.E.Flow(r.Context(), v, id)
	}))
	on.Put("/api/setup/flows/{id}/labels", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Labels []string `json:"labels"`
		}
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		return nil, a.E.LabelFlow(r.Context(), v, ID(r), in.Labels)
	}))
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
		flows, err := a.E.FlowsToRun(r.Context(), v, r.PathValue("object"), asked(r, "record"))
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
		limit, _ := strconv.Atoi(q.Get("limit"))
		return a.E.FlowLog(r.Context(), v, asked(r, "flow"), asked(r, "within"), q.Get("outcome"), q.Get("before"), limit)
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

func asked(r *http.Request, name string) int64 {
	n, _ := strconv.ParseInt(r.URL.Query().Get(name), 10, 64)
	return n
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
	if in.ID != 0 && len(in.Steps) == 0 {
		f, err := a.E.Flow(r.Context(), v, in.ID)
		if err != nil {
			return nil, err
		}
		within := in.Within
		if in.FlowSpec = f.Versions[0].FlowSpec; within != nil {
			in.Within = within
		}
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

const flowShape = `A flow is {name, object, trigger, trigger_detail, criteria, match, runs, stop_when, run_by, run_by_teams, as_person, roles, alone, steps}. object is the record it is about, from describe_{name} (left out only for a timetable or a called address). ` +
	`trigger is made, changed ({fields?: any of these}), made_or_changed, field_becomes ({field, value?, from?}, each one value or a list, [null] for nothing; of a field of several, one that came or went; with neither, any change of it), assigned ({field?: owner_id unless said}), date_near ({field: a date, days: 7 for a week before it or -2 for two days after, hour}), ` +
	`time_of_day ({hour, minute}, or {cron: "30 9 * * 1-5"}, in the company's time zone; about an object it runs for each record match finds, since: true for only those changed since the last time), activity ({kinds?: any of what a timeline holds, none for all; words?: it says any of these words or phrases, whole, in any case: a keyword alert; at_least? and days?: ` +
	`with at least that many in that many days}: when one is logged or arrives on a record), linked and unlinked ({value?: as what}), deleted, restored, any_change, called (a POST to the address a person makes for it on its page, about each record match finds), ` +
	`or by_hand (only when someone runs it, with run_flow; any flow switched on can be run so; {inputs: [{name, label, kind: text, number, date, yes or choice, choices?, needed?}]} are asked for first). criteria is a formula in {app}'s formula language that must be true for it to run, and may use ` +
	`ISNEW(), ISCHANGED(field) and PRIORVALUE(field) for the record triggers. match is a list of filters that must all hold too: {field, op, value} as find_records takes; {field: "repair:boat_id", op: some, all or none, value: [filters]} on the records whose lookup points at it; ` +
	`{field: "@person", op: in_team, has_role, is or is_not, value: a team, a role or a field that names someone} on whoever set it off; {field: "@files", op: some or none}; {field: "{{a value}}", op: =, !=, <, >, <=, >=, contains, matches (a pattern), blank or not_blank, value}. ` +
	`runs is each (the default), once (once per record ever), day or week (at most once a calendar day or week per record). ` +
	`stop_when is a formula and stop_match filters: a run under way whose record comes to meet them stops. run_by are roles, and run_by_teams teams, besides Admins who may run it by hand. It acts as an Admin, with only the roles given, or with as_person as whoever set it off. alone: true, and what it changes starts no other flow. ` +
	`steps run in order; each is {do, ...} with an optional if (a formula, on the record when its turn comes), match, off (true: passed over until it is taken out), ` +
	`and on (approved or rejected: only after that answer to the last ask): set {values}, create {object, values}, clone {values?: what differs}, delete, assign {user | team | person: true (whoever set it off) | field: one that names someone, or boat_id.owner_id | round: a team, users: a list, or here: true, the people of the place its flow is kept to, who take it, skipping who is away; how: turn, fewest or random}, ` +
	`link and unlink {which records, name?: as what}, comment {message}, watch and unwatch {whom}, tell {whom, message}, mail {whom or address, subject, message, list?: true to list what a find before it looked up}, where whom is user | users | owner: true | manager: true (a Manager sharing a team with the record's owner) | person: true | field | team | role; ` +
	`if {ways: [{if and match, steps}, more for else if, {steps} last for else]}, each {which records, steps}: its steps for each record, on that record, not one inside another; which records is over: "repair:boat_id" (those tied to this one), over: a lookup, over: found or made (looked up or made before), or object with where: [filters], sort and most; ` +
	`find {object, where, sort, most}: looks records up as {{found}}; keep {name, message}: a value for later steps as {{name}}; log {message}; ` +
	`wait {days | hours | until: a formula giving a date; open_hours?: true to count only business hours} or {holds: a formula, days | hours: at most}: until the record meets it, then on either way, ` +
	`ask {user | owner: true | manager: true (the owner's manager) | team, message}: the record can't be changed until they answer, call {webhook, method?, path?: what follows the address, message?: the body, answer: true to wait for {{answer.status}} and {{answer.body}}}. ` +
	`A value that starts with = is a formula. A message or a value may hold {{Name}} (a field), {{person.name}}, {{now}}, {{change.field}}, {{change.from}}, {{change.to}}, {{comment.body}}, {{sent.anything}}, {{input.name}}, {{record.url}}, {{trigger.record.Name}} inside each, ` +
	`{{#found}}{{Name}}: {{url}} {{/}} for a line each, with .size, .first, .join(", "), and on any value .toUpperCase(), .replace("a", "b"), .plusDays(3), .format("yyyy-MM-dd") and the like. What can't be read is refused by name.`

var whatAFlowIs = []string{"object? string: the object its records are", "trigger_detail? object: what the trigger needs",
	"criteria? string: a formula that must be true", "match? objects: filters that must hold too", "as_person? boolean: it acts as whoever set it off", "roles? strings: the roles it acts with, for less than an Admin's",
	"alone? boolean: what it changes starts no other flow", "run_by_teams? integers: teams whose people may run it by hand", "runs? string: each, once, day or week", "stop_when? string: a formula that stops a run under way", "stop_match? objects: filters that stop it",
	"run_by? strings: roles besides Admins who may run it by hand", "holds? integers: what a flow kept to a place holds there", "about? string: what it is for"}

func (a *App) flowTools(on shared) {
	on.Tool("PUT /api/setup/flows/{id}/labels", kit.Tool{Name: "label_flow", Title: "Label a flow",
		Description: "Gives a flow the labels it is found by in the list, in place of those it had. They change nothing of what it does.",
		Input:       Args("id integer: the flow's id, from list_flows", "labels strings: the whole list, 10 at most; empty for none")})
	on.Tool("GET /api/setup/flows", kit.Tool{Name: "list_flows", Title: "List the flows",
		Description: "For an Admin: every flow (an automation: when this happens, if that holds, do these steps), each with its id, name, object, trigger, whether it is switched on, " +
			"the version that runs and the newest version, when it last ran, how its last run ended and its error, and how many runs failed in the last day. " +
			"within gives those that reach one place flows are kept to, for whoever looks after it. It changes nothing.",
		Input: Args("within? integer: the id of a place flows are kept to")})
	on.Tool("GET /api/setup/flows/{id}", kit.Tool{Name: "get_flow", Title: "Read a flow",
		Description: "For an Admin: a flow whole, every version newest first, in the shape save_flow takes, with what is wrong with each in problems and why one that is on can't run any more in broken. Read it before changing one. It changes nothing.",
		Input:       Args("id integer: the flow's id, from list_flows")})
	on.Tool("POST /api/setup/flows/try", kit.Tool{Name: "try_flow", Title: "Try a flow on a record",
		Description: "For an Admin, or whoever looks after the places it is kept to: what each step of a flow would do to a record as it is now. Nothing is written, sent or asked. " +
			"With id, it is the newest version of a flow that is saved, and nothing else of it need be said; what save_flow answered may be passed as it is. Without, it is one that isn't saved yet, as save_flow takes it. A step of -1 says its conditions aren't met.",
		Input: whole(Args(whatAFlowIs...), Args("record_id integer: the record to try it on", "id? integer: a saved flow's id, from list_flows",
			"within? integers: the ids of the places to hold it to as it is tried; with id, its own unless said", "name? string: what the flow is called", "trigger? string: when it starts", "steps? objects: what it does, in order"))})
	on.Tool("GET /api/setup/flows/log", kit.Tool{Name: "flow_log", Title: "Read the flows' log",
		Description: "For an Admin: what flows did and each change someone made to one, newest first, kept 90 days: a run's outcome (done, unmet: what it asks first didn't hold, nothing: nothing to do, errors: some records refused, failed, loop: it would have set itself off, held: more than one run may do), " +
			"its record, what each step did, how long it worked. next is the before of the page after. It changes nothing.",
		Input: Args("flow? integer: one flow's id, from list_flows; every flow's without it", "within? integer: the id of a place flows are kept to, for theirs alone", "outcome? string: only those that ended so, or change for the changes", "before? string: next, from the page before", "limit? integer: how many, 100 at most")})
	on.Tool("GET /api/setup/flows/{id}/runs", kit.Tool{Name: "flow_runs", Title: "Read a flow's runs",
		Description: "For an Admin: a flow's runs, newest first, 50 at a time: each with its state (running, waiting, done, failed), the record it is about, when it started and ended, " +
			"and step by step what each step did, how long it took, and for a failed one the sentence that says why. Use it to explain why a flow did or did not do something. It changes nothing.",
		Input: Args("id integer: the flow's id, from list_flows", "before? integer: a run's id, for the runs before it", "limit? integer: how many, 100 at most")})
	on.Tool("POST /api/setup/flows", kit.Tool{Name: "save_flow", Title: "Save a flow",
		Description: "For an Admin: saves a flow as a new version, switched off: it runs nothing until the Admin switches it on in Setup. With id, it is a new version of that flow and the " +
			"version that runs goes on running. A refusal is a sentence for each part that is wrong, said against where it is (steps.2.values.status, criteria:14 for a formula's 14th character). " +
			flowShape + " Ask the person first.",
		Input: joined(Args(whatAFlowIs...), Args("id? integer: the flow to make a new version of", "within? integers: the ids of the places it is kept to; the whole company's without it",
			"name string: what the flow is called", "trigger string: when it starts", "steps objects: what it does, in order"))})
	on.Tool("POST /api/setup/flows/{id}/run", kit.Tool{Name: "run_flow", Title: "Run a flow on records",
		Description: "Starts a flow switched on, by hand, on up to 250 records of its object at once. For whoever may change the records and is an Admin " +
			"or holds a role the flow lets run it. Its criteria are still asked, and how often it runs for a record still kept. It answers how many runs started, each record it started none for " +
			"and why (gone: not there or not yours to change; waits: for an approval; unmet: its criteria; ran: as often as the flow runs for a record), and url, where to see them. " +
			"Use it to turn a judgement about records into the flow's action. Ask the person first.",
		Input: Args("id integer: the flow's id, from flows_to_run or list_flows", "record_ids integers: the records, from find_records", "inputs? object: what the flow asks for, by name, from flows_to_run")})
	on.Tool("GET /api/records/{object}/flows", kit.Tool{Name: "flows_to_run", Title: "Flows you may run",
		Description: "The flows switched on about an object's records that you may run by hand with run_flow, each with its id, its name and the inputs it asks for, and url, the object's list. It changes nothing.",
		Input:       Args("object string: the object, from describe_{name}")})
	on.Tool("DELETE /api/setup/flows/{id}", kit.Tool{Name: "remove_flow", Title: "Remove a flow",
		Description: "For an Admin: removes a flow the company made, with its versions and its runs, for good: runs that wait stop, and an approval it asked is withdrawn. " +
			"A ready-made flow can't be removed, only switched off. Ask the person first.",
		Input: Args("id integer: the flow's id, from list_flows")})
}
