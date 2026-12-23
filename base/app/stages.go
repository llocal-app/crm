package app

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"net/http"
	"slices"
	"time"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"

	"llocal.app/kit"
)

func (a *App) stageRoutes(on shared) {
	on.Get("/api/records/{object}/{id}/path", a.As(a.path))
	on.Post("/api/records/{object}/{id}/move", a.As(a.move))
	on.Get("/api/records/{object}/{id}/next", a.As(a.next))
	on.Get("/api/setup/pipelines/{object}", a.As(a.pipelines))
	on.Put("/api/setup/pipelines", a.As(a.savePipeline))
	on.Tool("POST /api/records/{object}/{id}/move", kit.Tool{Name: "move_stage", Title: "Move a record to a stage",
		Description: "Moves a record to a stage of its pipeline, by the stage's name or id, setting any other fields given on the way. Answers " +
			"{moved: true, record} or, when the stage asks for something first or a rule refuses, {moved: false, needs}: each need a field, its label, a sentence and " +
			"whether the person can fill it in now. Fill those in through values and move again.",
		Input: Args(Object, Record, "stage string: the stage's name, or its id", "values? object: other fields to set in the same move, by name",
			"was? object: the values you last read for the fields you are changing")})
	on.Tool("PUT /api/setup/pipelines", kit.Tool{Name: "add_pipeline", Title: "Add or change a pipeline",
		Description: "Makes a pipeline of stages for an object that has stages, for an Admin, or with id changes one: the whole of it, its stages in order. Each stage " +
			"has a category, a line of guidance, and needs: the fields a record must have filled in to be moved there, each blocking the move or only reminding. " +
			"fields are what a record on the pipeline shows. A stage left out is deleted unless records are in it: then switch it off with is_active false. Answers its id. Ask the person first.",
		Input: Args(Object, "name string: the pipeline's name", "id? integer: an existing pipeline to change",
			"is_default? boolean: the one new records start on", "is_active? boolean: false to stop new records taking it",
			`stages objects: in order, each {"name": "Review", "category": "open", "guidance": "Ask for a second pair of eyes", `+
				`"needs": [{"field": "owner_id", "is_blocking": true}]}, with "id" to keep an existing stage; send one whole, as describe_{name} has it: its probability, forecast_category, color, stall_days and is_active go if left out`,
			"fields? strings: the fields a record on it shows, by name")})
}

func StageField(o *engine.Object) *engine.Field {
	for _, f := range o.Fields {
		if f.Type == "stage" {
			return f
		}
	}
	return nil
}

func StageOf(c *engine.Catalog, id any) (*engine.Stage, *engine.Pipeline) {
	n, _ := id.(int64)
	for _, p := range c.Pipelines {
		for _, st := range p.Stages {
			if st.ID == n {
				return st, p
			}
		}
	}
	return nil, nil
}

func closing(st *engine.Stage) bool { return st.Category == "won" || st.Category == "lost" }

func blank(f *engine.Field, v any) bool {
	return v == nil || f.Type == "checkbox" && (v == int64(0) || v == false)
}

func (a *App) unmet(v *engine.Viewer, o *engine.Object, p *engine.Pipeline, st *engine.Stage, values map[string]any) []engine.FieldError {
	var out []engine.FieldError
	for _, n := range p.Needs(st) {
		f := o.Field(n.Field)
		if f == nil || !n.Blocking || a.E.Access.Field(v, f) == "hidden" || !blank(f, values[f.Name]) {
			continue
		}
		out = append(out, engine.Wrong(f.Name, i18n.T("stage.fill_in", "Fill in {field} to move it to {stage}.", "field", engine.SentenceCase(f.Label), "stage", st.Name)))
	}
	return out
}

func (a *App) Staged(objects ...string) {
	for _, object := range objects {
		a.E.Before(object, a.staged)
	}
}

func (a *App) staged(_ context.Context, _ *sql.Tx, ch *engine.Change) error {
	f := StageField(ch.Object)
	if f == nil || !ch.New && !ch.Changed(f.Name) {
		return nil
	}
	c := a.E.Catalog()
	st, p := StageOf(c, ch.Values[f.Name])
	if st == nil {
		return nil
	}
	follows := func(name string) bool {
		return ch.Object.Field(name) != nil && (ch.New && ch.Values[name] == nil || !ch.New && !ch.Changed(name))
	}
	if follows("probability") && st.Probability != nil {
		ch.Values["probability"] = *st.Probability
	}
	if follows("forecast_category") && st.Forecast != "" {
		ch.Values["forecast_category"] = st.Forecast
	}
	if ch.Object.Field("closed_at") != nil {
		was, _ := StageOf(c, ch.Old[f.Name])
		switch {
		case !closing(st):
			ch.Values["closed_at"] = nil
		case ch.New || was == nil || !closing(was) || was.Category != st.Category:
			ch.Values["closed_at"] = a.E.Now().UTC().Format(time.RFC3339)
		}
	}
	if missing := a.unmet(ch.Viewer, ch.Object, p, st, ch.Values); len(missing) > 0 {
		return &engine.Error{Status: http.StatusBadRequest, Fields: missing}
	}
	return nil
}

type need struct {
	Field    string `json:"field,omitempty"`
	Label    string `json:"label,omitempty"`
	Text     string `json:"text"`
	Blocking bool   `json:"is_blocking"`
	Met      bool   `json:"is_met"`
	Now      bool   `json:"can_do_now"`
}

func (a *App) doable(v *engine.Viewer, f *engine.Field) bool {
	return f != nil && f.Column != "" && (!f.ReadOnly || f.Type == "rollup") && a.E.Access.Field(v, f) == ""
}

func (a *App) asNeeds(lang string, v *engine.Viewer, o *engine.Object, refusal *engine.Error) []need {
	var out []need
	lines := refusal.Fields
	if len(lines) == 0 {
		lines = []engine.FieldError{{Text: refusal.In(lang)}}
	}
	for _, l := range lines {
		n := need{Field: l.Field, Text: l.In(lang), Blocking: true}
		if f := o.Field(l.Field); f != nil {
			n.Label, n.Now = f.Label, a.doable(v, f)
		}
		out = append(out, n)
	}
	return out
}

func (a *App) ahead(lang string, v *engine.Viewer, o *engine.Object, p *engine.Pipeline, st *engine.Stage, record map[string]any, owed []engine.Owed) (out []need, held bool) {
	out, at := []need{}, map[string]int{}
	for _, n := range p.Needs(st) {
		f := o.Field(n.Field)
		if f == nil || a.E.Access.Field(v, f) == "hidden" {
			continue
		}
		text := i18n.T("stage.need", "Fill in {field}", "field", f.Label)
		if !n.Blocking {
			text = i18n.T("stage.worth", "Worth filling in: {field}", "field", f.Label)
		}
		at[f.Name] = len(out)
		out = append(out, need{f.Name, f.Label, text.In(lang), n.Blocking, !blank(f, record[f.Name]), a.doable(v, f)})
	}
	for _, r := range owed {
		n, f := need{Text: r.Message, Blocking: true, Met: r.Met}, o.Field(r.Field)
		if a.E.Hides(v, o, r.Rule) {
			held = held || !r.Met
			continue
		}
		if f != nil {
			n.Field, n.Label, n.Now = f.Name, f.Label, a.doable(v, f)
		}
		if i, ok := at[n.Field]; ok {
			n.Met = n.Met && out[i].Met
			out[i] = n
			continue
		}
		if f != nil {
			at[f.Name] = len(out)
		}
		out = append(out, n)
	}
	return out, held
}

func (a *App) move(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Stage  any            `json:"stage"`
		Values map[string]any `json:"values"`
		Was    map[string]any `json:"was"`
	}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	o, err := a.E.Catalog().Object(r.PathValue("object"))
	if err != nil {
		return nil, err
	}
	f := StageField(o)
	if f == nil {
		return nil, engine.Refusing(http.StatusBadRequest, i18n.T("stage.none", "{plural} have no stages.", "plural", o.Plural))
	}
	values := map[string]any{}
	for k, x := range in.Values {
		values[k] = x
	}
	values[f.Name] = in.Stage
	ctx, held := engine.Holding(r.Context())
	return a.Moved(r, v, o, ID(r), a.E.Update(ctx, v, o.Name, ID(r), values, in.Was), held)
}

func (a *App) Moved(r *http.Request, v *engine.Viewer, o *engine.Object, id int64, err error, held *[]string) (any, error) {
	var refusal *engine.Error
	if errors.As(err, &refusal) && refusal.Status == http.StatusBadRequest {
		return map[string]any{"moved": false, "needs": a.asNeeds(a.Lang(r, v), v, o, refusal)}, nil
	} else if err != nil {
		return nil, err
	}
	record, err := a.E.Get(r.Context(), v, o.Name, id, nil)
	if len(*held) > 0 {
		return map[string]any{"moved": false, "held": (*held)[0], "record": record}, err
	}
	return map[string]any{"moved": true, "record": record}, err
}

func (a *App) path(v *engine.Viewer, r *http.Request) (any, error) {
	object := r.PathValue("object")
	o, err := a.E.Catalog().Object(object)
	if err != nil {
		return nil, err
	}
	record, err := a.E.Get(r.Context(), v, object, ID(r), nil)
	if err != nil {
		return nil, err
	}
	spans, err := a.E.Path(r.Context(), v, object, ID(r))
	if err != nil {
		return nil, err
	}
	f := StageField(o)
	if f == nil || a.E.Access.Field(v, f) == "hidden" {
		return map[string]any{"spans": spans}, nil
	}
	st, p := StageOf(a.E.Catalog(), record[f.Name])
	owing, err := a.E.Owing(r.Context(), v, object, ID(r), f.Name)
	if err != nil {
		return nil, err
	}
	days := map[int64]float64{}
	for _, s := range spans {
		days[s.Stage] += s.Days
	}
	type step struct {
		*engine.Stage
		Days    float64 `json:"days"`
		Current bool    `json:"is_current"`
		Needs   []need  `json:"needs"`
	}
	steps := []step{}
	for _, one := range p.Stages {
		if !one.Active && one != st {
			continue
		}
		owed, err := owing(one.ID)
		if err != nil {
			return nil, err
		}
		s := step{Stage: one, Days: math.Round(days[one.ID]*10) / 10, Current: one == st}
		s.Needs, _ = a.ahead(a.Lang(r, v), v, o, p, one, record, owed)
		steps = append(steps, s)
	}
	return map[string]any{"pipeline": map[string]any{"id": p.ID, "name": p.Name, "fields": p.Fields}, "stage_id": st.ID, "stages": steps, "spans": spans}, nil
}

type Act func(v *engine.Viewer, record map[string]any, mayChange bool) map[string]any

func (a *App) Act(object string, act Act) { a.acts[object] = act }

func (a *App) next(v *engine.Viewer, r *http.Request) (any, error) {
	object := r.PathValue("object")
	c := a.E.Catalog()
	o, err := c.Object(object)
	if err != nil {
		return nil, err
	}
	record, err := a.E.Get(r.Context(), v, object, ID(r), nil)
	if err != nil {
		return nil, err
	}
	may, _ := record["_may"].(map[string]bool)
	out := map[string]any{"filled": nil, "overdue": nil, "act": nil, "next_task": nil, "next_step": record["next_step"]}
	if due := a.E.ToDos(); len(due) > 0 {
		line, err := a.E.Timeline(r.Context(), v, object, ID(r), due, "", 1)
		if err != nil {
			return nil, err
		}
		for _, t := range line.Next {
			if t["overdue"] == true && out["overdue"] == nil {
				out["overdue"] = t
			} else if out["next_task"] == nil {
				out["next_task"] = t
			}
		}
	}
	act, blocked := map[string]any{}, -1
	switch f := StageField(o); {
	case a.acts[object] != nil:
		act = a.acts[object](v, record, may["change"])
	case f != nil && a.E.Access.Field(v, f) != "hidden":
		st, p := StageOf(c, record[f.Name])
		if st == nil || closing(st) {
			break
		}
		var to *engine.Stage
		for i, one := range p.Stages {
			if one == st {
				for _, later := range p.Stages[i+1:] {
					if later.Active && to == nil {
						to = later
					}
				}
			}
		}
		if to == nil {
			break
		}
		act["kind"], act["label"], act["stage_id"], act["stage"] = "move", "Mark stage complete", to.ID, to.Name
		if closing(to) {
			act["kind"], act["label"] = "close", "Close"
		}
		owing, err := a.E.Owing(r.Context(), v, object, ID(r), f.Name)
		if err != nil {
			return nil, err
		}
		owed, err := owing(to.ID)
		if err != nil {
			return nil, err
		}
		ahead, held := a.ahead(a.Lang(r, v), v, o, p, to, record, owed)
		blocked = slices.IndexFunc(ahead, func(n need) bool { return n.Blocking && !n.Met })
		act["needs"], act["can_run"] = ahead, may["change"] && blocked < 0 && !held
	}
	if len(act) > 0 {
		out["act"] = act
	}
	switch {
	case out["overdue"] != nil:
		out["filled"] = map[string]any{"kind": "task", "task": out["overdue"]}
	case act["can_run"] == true:
		out["filled"] = act
	case blocked >= 0 && act["needs"].([]need)[blocked].Now:
		out["filled"] = map[string]any{"kind": "need", "need": act["needs"].([]need)[blocked]}
	case out["next_task"] != nil:
		out["filled"] = map[string]any{"kind": "task", "task": out["next_task"]}
	case record["next_step"] != nil:
		out["filled"] = map[string]any{"kind": "next_step", "text": record["next_step"]}
	}
	return out, nil
}

func (a *App) Sees(v *engine.Viewer, o *engine.Object, name string) bool {
	f := o.Field(name)
	return f != nil && a.E.Access.Field(v, f) != "hidden"
}

func (a *App) Shown(v *engine.Viewer, o *engine.Object, names ...string) []string {
	return slices.DeleteFunc(names, func(n string) bool { return !a.Sees(v, o, n) })
}

func (a *App) pipelines(v *engine.Viewer, r *http.Request) (any, error) {
	if !v.Admin {
		return nil, engine.Refusing(http.StatusForbidden, i18n.T("setup.admin", "Only an Admin changes Setup."))
	}
	o, err := a.E.Catalog().Object(r.PathValue("object"))
	if err != nil {
		return nil, err
	}
	f := StageField(o)
	if f == nil {
		return nil, engine.Refusing(http.StatusBadRequest, i18n.T("stage.none", "{plural} have no stages.", "plural", o.Plural))
	}
	counted, err := a.E.Totals(r.Context(), v, engine.Query{Object: o.Name}, nil, f.Name)
	if err != nil {
		return nil, err
	}
	open := map[any]int64{}
	for _, g := range counted.Groups {
		open[g.Value] = g.Count
	}
	type stage struct {
		*engine.Stage
		Open int64 `json:"open"`
	}
	type pipeline struct {
		*engine.Pipeline
		Stages []stage `json:"stages"`
	}
	out := []pipeline{}
	for _, p := range a.E.Catalog().Pipelines {
		if p.Object != o.Name {
			continue
		}
		one := pipeline{Pipeline: p, Stages: []stage{}}
		for _, st := range p.Stages {
			one.Stages = append(one.Stages, stage{st, open[st.ID]})
		}
		out = append(out, one)
	}
	return out, nil
}

func (a *App) savePipeline(v *engine.Viewer, r *http.Request) (any, error) {
	var in engine.PipelineSpec
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	saved, err := a.E.SavePipeline(r.Context(), v, in)
	return map[string]int64{"id": saved}, err
}
