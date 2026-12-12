package app

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"llocal.app/kit"

	"github.com/llocal-app/crm/engine"
)

// Records that are the same person or company: the rules, the check as a person types, the
// queue, the merge and its undo. Every read is the engine's, as the person asking.
//
// The screens' contract:
//
//	GET    /api/same/rules                rules, each with its sentence, parts, action, sureness,
//	                                      survivor, source, records guarded, sweep progress (Admin)
//	POST   /api/same/rules                make a rule: {object, name, parts: [{fields, how}], action,
//	                                      sureness?, survivor?, source?, is_active?} (Admin)
//	PUT    /api/same/rules/{id}           change one; a change to what it compares answers a new id (Admin)
//	DELETE /api/same/rules/{id}           remove one; one the CRM came with is switched off instead (Admin)
//	GET    /api/same/check/{object}       ?<field>=<value>&except=<id>: the records already here the
//	                                      values look like, as the person types {matches, blocked, account}
//	GET    /api/same/pairs                ?object=&after=&limit=: the queue, in groups {groups, next}
//	GET    /api/same/pairs/{id}           one pair: both records, what hangs on each, the merge plan
//	POST   /api/same/pairs/{id}/apart     not the same, for good
//	GET    /api/same/plan/{object}        ?ids=<a>,<b>&rule=<id>: which stays, whose value each field takes, what hangs on each
//	POST   /api/same/merge                {object, keep_id, lose_id, values?, use_plan?}: merge, answers {merge_id}
//	GET    /api/same/merges               ?record=<id>&limit=: merges, newest first, with can_undo
//	POST   /api/same/merges/{id}/undo     take a merge apart, within 30 days
//	GET    /api/same/figures              pairs waiting, merges this month by people and by rules
//
// Live: the stream's event "same" says the queue or the rules changed; record events say
// what a merge or an undo changed; "notification" brings the bell's line of a rule's merge,
// whose merge_id offers Undo.

func same(app *kit.App, a *api) {
	app.Get("/api/same/rules", a.as(a.sameRules))
	app.Post("/api/same/rules", a.as(a.saveSameRule))
	app.Put("/api/same/rules/{id}", a.as(a.saveSameRule))
	app.Delete("/api/same/rules/{id}", a.as(a.removeSameRule))
	app.Get("/api/same/check/{object}", a.as(a.sameCheck))
	app.Get("/api/same/pairs", a.as(a.sameQueue))
	app.Get("/api/same/pairs/{id}", a.as(a.samePair))
	app.Post("/api/same/pairs/{id}/apart", a.as(a.sameApart))
	app.Get("/api/same/plan/{object}", a.as(a.samePlan))
	app.Post("/api/same/merge", a.as(a.sameMerge))
	app.Get("/api/same/merges", a.as(a.sameMerges))
	app.Post("/api/same/merges/{id}/undo", a.as(a.sameUndo))
	app.Get("/api/same/figures", a.as(a.sameFigures))
}

func (a *api) sameRules(v *engine.Viewer, r *http.Request) (any, error) {
	rules, err := a.e.SameRules(r.Context(), v)
	return map[string]any{"rules": rules}, err
}

func (a *api) saveSameRule(v *engine.Viewer, r *http.Request) (any, error) {
	var spec engine.SameRuleSpec
	if err := sent(r, &spec); err != nil {
		return nil, err
	}
	return a.e.SaveSameRule(r.Context(), v, id(r), spec)
}

func (a *api) removeSameRule(v *engine.Viewer, r *http.Request) (any, error) {
	return map[string]any{"removed": true}, a.e.RemoveSameRule(r.Context(), v, id(r))
}

func (a *api) sameCheck(v *engine.Viewer, r *http.Request) (any, error) {
	values := map[string]any{}
	for k := range r.URL.Query() {
		if k != "except" {
			values[k] = r.URL.Query().Get(k)
		}
	}
	except, _ := strconv.ParseInt(r.URL.Query().Get("except"), 10, 64)
	return a.e.SameCheck(r.Context(), v, r.PathValue("object"), values, except)
}

func (a *api) sameQueue(v *engine.Viewer, r *http.Request) (any, error) {
	in := r.URL.Query()
	after, _ := strconv.ParseInt(in.Get("after"), 10, 64)
	limit, _ := strconv.Atoi(in.Get("limit"))
	groups, next, err := a.e.SameQueue(r.Context(), v, in.Get("object"), after, limit)
	out := map[string]any{"groups": groups}
	if next != 0 {
		out["next"] = next
	}
	return out, err
}

func (a *api) samePair(v *engine.Viewer, r *http.Request) (any, error) {
	return a.e.SamePair(r.Context(), v, id(r))
}

func (a *api) sameApart(v *engine.Viewer, r *http.Request) (any, error) {
	return map[string]any{"apart": true}, a.e.SameApart(r.Context(), v, id(r))
}

func (a *api) samePlan(v *engine.Viewer, r *http.Request) (any, error) {
	ids := strings.Split(r.URL.Query().Get("ids"), ",")
	if len(ids) != 2 {
		return nil, &engine.Error{Status: http.StatusBadRequest, Text: "Name the two records: ids=<one>,<other>."}
	}
	x, _ := strconv.ParseInt(ids[0], 10, 64)
	y, _ := strconv.ParseInt(ids[1], 10, 64)
	rule, _ := strconv.ParseInt(r.URL.Query().Get("rule"), 10, 64)
	return a.e.SamePlan(r.Context(), v, r.PathValue("object"), x, y, rule)
}

func (a *api) sameMerge(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Object string         `json:"object"`
		Keep   json.Number    `json:"keep_id"`
		Lose   json.Number    `json:"lose_id"`
		Values map[string]any `json:"values"`
		Plan   *bool          `json:"use_plan"`
	}
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	keep, _ := in.Keep.Int64()
	lose, _ := in.Lose.Int64()
	merge, err := a.e.SameMerge(r.Context(), v, in.Object, keep, lose, in.Values, in.Plan == nil || *in.Plan)
	return map[string]any{"merge_id": merge, "keep_id": keep}, err
}

func (a *api) sameMerges(v *engine.Viewer, r *http.Request) (any, error) {
	record, _ := strconv.ParseInt(r.URL.Query().Get("record"), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	merges, err := a.e.SameMerges(r.Context(), v, record, limit)
	return map[string]any{"merges": merges}, err
}

func (a *api) sameUndo(v *engine.Viewer, r *http.Request) (any, error) {
	return a.e.SameUndo(r.Context(), v, id(r))
}

func (a *api) sameFigures(v *engine.Viewer, r *http.Request) (any, error) {
	return a.e.SameFigures(r.Context(), v)
}

// The tools a person's AI agent has here, each one of the routes above.
func sameTools(app *kit.App) {
	app.Tool("GET /api/same/rules", kit.Tool{Name: "list_duplicate_rules", Title: "List the duplicate rules",
		Description: "The rules that say when two records are the same, for an Admin: each its object, name, parts (the fields compared and how: email, phone, domain, " +
			"name, company or exact), action (merge by itself, ask a person, warn the person typing, or block the save), sureness out of 100, which record a merge keeps, " +
			"a system whose values win, whether it is on, a sentence, how many records it guards and how far its sweep has got."})
	ruleArgs := []string{"object string: lead, contact, account or any object with owners", "name string",
		`parts objects: one to three, each {"fields": ["phone", "mobile"], "how": "phone"}; how is email, phone, domain, name, company or exact`,
		"action string: merge (only an exact email on a lead or contact), ask, warn or block", "sureness? integer: 1 to 100",
		"survivor? string: older or newer, the record a merge keeps", "source? string: a system, like salesforce, whose values win a merge", "is_active? boolean"}
	app.Tool("POST /api/same/rules", kit.Tool{Name: "make_duplicate_rule", Title: "Make a duplicate rule",
		Description: "Makes a rule that says when two records of an object are the same, for an Admin. The records already here are swept for it in the background. Ask the person first.",
		Input:       args(ruleArgs...)})
	app.Tool("PUT /api/same/rules/{id}", kit.Tool{Name: "change_duplicate_rule", Title: "Change a duplicate rule",
		Description: "Changes a rule, for an Admin: send it whole. A change to what it compares makes it a new rule with a new id, swept again. Ask the person first.",
		Input:       args(append([]string{"id integer: the rule's id"}, ruleArgs...)...)})
	app.Tool("DELETE /api/same/rules/{id}", kit.Tool{Name: "remove_duplicate_rule", Title: "Remove a duplicate rule",
		Description: "Removes a rule and the pairs it found that wait, for an Admin; a rule the CRM came with is switched off with change_duplicate_rule instead. Ask the person first.",
		Input:       args("id integer: the rule's id")})
	app.Tool("GET /api/same/check/{object}", kit.Tool{Name: "check_duplicates", Title: "Check for duplicates",
		Description: "The records the person may read that the duplicate rules say are the same as a record about to be made or changed, strongest first: each its id, object, " +
			"name, account, the rule, its action and sureness, and the fields that matched. blocked says a save would be refused; account is the account a contact's email domain is. " +
			"Use it before create_record and offer the match to the person.",
		Input: args(object, "email? string", "first_name? string", "last_name? string", "phone? string", "mobile? string", "company? string", "account_id? integer",
			"name? string", "website? string", "except? integer: the record being changed, left out")})
	app.Tool("GET /api/same/pairs", kit.Tool{Name: "list_duplicate_pairs", Title: "List possible duplicates",
		Description: "The pairs of records a rule found that wait for a person to say merge or not the same, in groups (pairs that share a record are one group): each record's " +
			"key fields, and each pair's id, rule, sureness and the fields that matched. Only pairs whose two records the person may read.",
		Input: args("object? string: one object's pairs only", "after? integer: the next of the page before", "limit? integer: 100 at most")})
	app.Tool("GET /api/same/pairs/{id}", kit.Tool{Name: "read_duplicate_pair", Title: "Read a possible duplicate",
		Description: "One pair: both records whole, what hangs on each (related records, files, tags) and what a merge would do: which stays, and for each field that differs, whose value it takes and why, and whether a person's other address or number is kept too.",
		Input:       args("id integer: the pair's id")})
	app.Tool("POST /api/same/pairs/{id}/apart", kit.Tool{Name: "not_duplicates", Title: "Say two records are not the same",
		Description: "Says a pair is two different records: it leaves the queue, and no rule offers it again, to anyone. Ask the person first.",
		Input:       args("id integer: the pair's id")})
	app.Tool("GET /api/same/plan/{object}", kit.Tool{Name: "plan_merge", Title: "Plan a merge",
		Description: "What merging two records would do: the one that stays (the older, or as the rule says), for each field whose values differ, both values, whose the merge takes and why, " +
			"and what hangs on each (the one that stays first), which the merge moves across.",
		Input: args(object, "ids string: the two records' ids, like 1204,1310", "rule? integer: the rule whose defaults to use")})
	app.Tool("POST /api/same/merge", kit.Tool{Name: "merge_duplicates", Title: "Merge two records",
		Description: "Merges lose into keep: everything that pointed at lose (activities, mail, cases, deals, files, tags, followers, refs to other systems) points at keep, and lose " +
			"goes. Each field takes the plan's value unless values says otherwise, or with use_plan false keeps keep's own. It can be undone for 30 days. Answers merge_id. Ask the person first.",
		Input: args(object, "keep_id integer: the record that stays", "lose_id integer: the record that goes", "values? object: fields keep is to hold, by name",
			"use_plan? boolean: take the plan's values for fields not given (the default)")})
	app.Tool("GET /api/same/merges", kit.Tool{Name: "list_merges", Title: "List merges",
		Description: "Merges of records the person may read, newest first: of one record (kept or gone) or all, each with who or which rule did it, when, and whether it can still be undone.",
		Input:       args("record? integer: a record's id", "limit? integer: 100 at most")})
	app.Tool("POST /api/same/merges/{id}/undo", kit.Tool{Name: "undo_merge", Title: "Undo a merge",
		Description: "Takes a merge apart again, within 30 days: both records back with their own values and what was theirs; what was added to the survivor by hand since stays with it. " +
			"The two are then remembered as not the same. Ask the person first.",
		Input: args("id integer: the merge's id")})
	app.Tool("GET /api/same/figures", kit.Tool{Name: "duplicate_figures", Title: "Duplicate figures",
		Description: "How many possible duplicates wait for the person to decide (pairs that share a record are one decision), and how many merges of records they may read were made this month by people and by rules."})
}
