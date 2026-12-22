package app

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"

	"llocal.app/kit"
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

func (a *App) sameRoutes(on shared) {
	on.Get("/api/same/rules", a.As(a.sameRules))
	on.Post("/api/same/rules", a.As(a.saveSameRule))
	on.Put("/api/same/rules/{id}", a.As(a.saveSameRule))
	on.Delete("/api/same/rules/{id}", a.As(a.removeSameRule))
	on.Get("/api/same/check/{object}", a.As(a.sameCheck))
	on.Get("/api/same/pairs", a.As(a.sameQueue))
	on.Get("/api/same/pairs/{id}", a.As(a.samePair))
	on.Post("/api/same/pairs/{id}/apart", a.As(a.sameApart))
	on.Get("/api/same/plan/{object}", a.As(a.samePlan))
	on.Post("/api/same/merge", a.As(a.sameMerge))
	on.Get("/api/same/merges", a.As(a.sameMerges))
	on.Post("/api/same/merges/{id}/undo", a.As(a.sameUndo))
	on.Get("/api/same/figures", a.As(a.sameFigures))
	a.sameTools(on)
}

func (a *App) sameRules(v *engine.Viewer, r *http.Request) (any, error) {
	rules, err := a.E.SameRules(r.Context(), v)
	return map[string]any{"rules": rules}, err
}

func (a *App) saveSameRule(v *engine.Viewer, r *http.Request) (any, error) {
	var spec engine.SameRuleSpec
	if err := Sent(r, &spec); err != nil {
		return nil, err
	}
	return a.E.SaveSameRule(r.Context(), v, ID(r), spec)
}

func (a *App) removeSameRule(v *engine.Viewer, r *http.Request) (any, error) {
	return map[string]any{"removed": true}, a.E.RemoveSameRule(r.Context(), v, ID(r))
}

func Checked(r *http.Request) (values map[string]any, except int64) {
	values = map[string]any{}
	for k := range r.URL.Query() {
		if k != "except" {
			values[k] = r.URL.Query().Get(k)
		}
	}
	return values, Query(r, "except")
}

func (a *App) sameCheck(v *engine.Viewer, r *http.Request) (any, error) {
	values, except := Checked(r)
	return a.E.SameAs(r.Context(), v, r.PathValue("object"), values, except)
}

func (a *App) sameQueue(v *engine.Viewer, r *http.Request) (any, error) {
	in := r.URL.Query()
	after, _ := strconv.ParseInt(in.Get("after"), 10, 64)
	limit, _ := strconv.Atoi(in.Get("limit"))
	groups, next, err := a.E.SameQueue(r.Context(), v, in.Get("object"), after, limit)
	out := map[string]any{"groups": groups}
	if next != 0 {
		out["next"] = next
	}
	return out, err
}

func (a *App) samePair(v *engine.Viewer, r *http.Request) (any, error) {
	return a.E.SamePair(r.Context(), v, ID(r))
}

func (a *App) sameApart(v *engine.Viewer, r *http.Request) (any, error) {
	return map[string]any{"apart": true}, a.E.SameApart(r.Context(), v, ID(r))
}

func (a *App) samePlan(v *engine.Viewer, r *http.Request) (any, error) {
	ids := strings.Split(r.URL.Query().Get("ids"), ",")
	if len(ids) != 2 {
		return nil, engine.Refusing(http.StatusBadRequest, i18n.T("same.ids", "Name the two records: ids=<one>,<other>."))
	}
	x, _ := strconv.ParseInt(ids[0], 10, 64)
	y, _ := strconv.ParseInt(ids[1], 10, 64)
	rule, _ := strconv.ParseInt(r.URL.Query().Get("rule"), 10, 64)
	return a.E.SamePlan(r.Context(), v, r.PathValue("object"), x, y, rule)
}

func (a *App) sameMerge(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Object string         `json:"object"`
		Keep   json.Number    `json:"keep_id"`
		Lose   json.Number    `json:"lose_id"`
		Values map[string]any `json:"values"`
		Plan   *bool          `json:"use_plan"`
	}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	keep, _ := in.Keep.Int64()
	lose, _ := in.Lose.Int64()
	merge, err := a.E.SameMerge(r.Context(), v, in.Object, keep, lose, in.Values, in.Plan == nil || *in.Plan)
	return map[string]any{"merge_id": merge, "keep_id": keep}, err
}

func (a *App) sameMerges(v *engine.Viewer, r *http.Request) (any, error) {
	record, _ := strconv.ParseInt(r.URL.Query().Get("record"), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	merges, err := a.E.SameMerges(r.Context(), v, record, limit)
	return map[string]any{"merges": merges}, err
}

func (a *App) sameUndo(v *engine.Viewer, r *http.Request) (any, error) {
	return a.E.SameUndo(r.Context(), v, ID(r))
}

func (a *App) sameFigures(v *engine.Viewer, r *http.Request) (any, error) {
	return a.E.SameFigures(r.Context(), v)
}

// The tools a person's AI agent has here, each one of the routes above.
func (a *App) sameTools(on shared) {
	on.Tool("GET /api/same/rules", kit.Tool{Name: "list_duplicate_rules", Title: "List the duplicate rules",
		Description: "The rules that say when two records are the same, for an Admin: each its object, name, parts (the fields compared and how: email, phone, domain, " +
			"name, company or exact), action (merge by itself, ask a person, warn the person typing, or block the save), sureness out of 100, which record a merge keeps, " +
			"a system whose values win, whether it is on, a sentence, how many records it guards and how far its sweep has got."})
	ruleArgs := []string{"object string: any object with owners", "name string",
		`parts objects: one to three, each {"fields": ["phone", "mobile"], "how": "phone"}; how is email, phone, domain, name, company or exact`,
		"action string: merge (only an exact email), ask, warn or block", "sureness? integer: 1 to 100",
		"survivor? string: older or newer, the record a merge keeps", "source? string: a system whose values win a merge", "is_active? boolean"}
	on.Tool("POST /api/same/rules", kit.Tool{Name: "make_duplicate_rule", Title: "Make a duplicate rule",
		Description: "Makes a rule that says when two records of an object are the same, for an Admin. The records already here are swept for it in the background. Ask the person first.",
		Input:       Args(ruleArgs...)})
	on.Tool("PUT /api/same/rules/{id}", kit.Tool{Name: "change_duplicate_rule", Title: "Change a duplicate rule",
		Description: "Changes a rule, for an Admin: send it whole. A change to what it compares makes it a new rule with a new id, swept again. Ask the person first.",
		Input:       Args(append([]string{"id integer: the rule's id"}, ruleArgs...)...)})
	on.Tool("DELETE /api/same/rules/{id}", kit.Tool{Name: "remove_duplicate_rule", Title: "Remove a duplicate rule",
		Description: "Removes a rule and the pairs it found that wait, for an Admin; a rule {app} came with is switched off with change_duplicate_rule instead. Ask the person first.",
		Input:       Args("id integer: the rule's id")})
	on.Tool("GET /api/same/check/{object}", kit.Tool{Name: "check_duplicates", Title: "Check for duplicates",
		Description: "The records the person may read that the duplicate rules say are the same as a record about to be made or changed, strongest first: each its id, object, " +
			"name, the rule, its action and sureness, and the fields that matched. blocked says a save would be refused. " +
			"Use it before create_record and offer the match to the person.",
		Input: Args(Object, "name? string", "email? string", "phone? string", "except? integer: the record being changed, left out")})
	on.Tool("GET /api/same/pairs", kit.Tool{Name: "list_duplicate_pairs", Title: "List possible duplicates",
		Description: "The pairs of records a rule found that wait for a person to say merge or not the same, in groups (pairs that share a record are one group): each record's " +
			"key fields, and each pair's id, rule, sureness and the fields that matched. Only pairs whose two records the person may read.",
		Input: Args("object? string: one object's pairs only", "after? integer: the next of the page before", "limit? integer: 100 at most")})
	on.Tool("GET /api/same/pairs/{id}", kit.Tool{Name: "read_duplicate_pair", Title: "Read a possible duplicate",
		Description: "One pair: both records whole, what hangs on each (related records, files, tags) and what a merge would do: which stays, and for each field that differs, whose value it takes and why, and whether a person's other address or number is kept too.",
		Input:       Args("id integer: the pair's id")})
	on.Tool("POST /api/same/pairs/{id}/apart", kit.Tool{Name: "not_duplicates", Title: "Say two records are not the same",
		Description: "Says a pair is two different records: it leaves the queue, and no rule offers it again, to anyone. Ask the person first.",
		Input:       Args("id integer: the pair's id")})
	on.Tool("GET /api/same/plan/{object}", kit.Tool{Name: "plan_merge", Title: "Plan a merge",
		Description: "What merging two records would do: the one that stays (the older, or as the rule says), for each field whose values differ, both values, whose the merge takes and why, " +
			"and what hangs on each (the one that stays first), which the merge moves across.",
		Input: Args(Object, "ids string: the two records' ids, like 1204,1310", "rule? integer: the rule whose defaults to use")})
	on.Tool("POST /api/same/merge", kit.Tool{Name: "merge_duplicates", Title: "Merge two records",
		Description: "Merges lose into keep: everything that pointed at lose (what was said, files, tags, followers, refs to other systems) points at keep, and lose " +
			"goes. Each field takes the plan's value unless values says otherwise, or with use_plan false keeps keep's own. It can be undone for 30 days. Answers merge_id. Ask the person first.",
		Input: Args(Object, "keep_id integer: the record that stays", "lose_id integer: the record that goes", "values? object: fields keep is to hold, by name",
			"use_plan? boolean: take the plan's values for fields not given (the default)")})
	on.Tool("GET /api/same/merges", kit.Tool{Name: "list_merges", Title: "List merges",
		Description: "Merges of records the person may read, newest first: of one record (kept or gone) or all, each with who or which rule did it, when, and whether it can still be undone.",
		Input:       Args("record? integer: a record's id", "limit? integer: 100 at most")})
	on.Tool("POST /api/same/merges/{id}/undo", kit.Tool{Name: "undo_merge", Title: "Undo a merge",
		Description: "Takes a merge apart again, within 30 days: both records back with their own values and what was theirs; what was added to the survivor by hand since stays with it. " +
			"The two are then remembered as not the same. Ask the person first.",
		Input: Args("id integer: the merge's id")})
	on.Tool("GET /api/same/figures", kit.Tool{Name: "duplicate_figures", Title: "Duplicate figures",
		Description: "How many possible duplicates wait for the person to decide (pairs that share a record are one decision), and how many merges of records they may read were made this month by people and by rules."})
}
