package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"time"

	"llocal.app/kit"

	"github.com/llocal-app/crm/engine"
)

// Sales: what opportunities, leads, products, quotes, campaigns and forms do that no other
// object does. Every read here is one of the engine's, as the person asking, so it gives
// them only what they may see; what is worked out (a total, a count, a match) is worked out
// from those reads alone.

func sales(app *kit.App, a *api) {
	app.Get("/api/board/{object}", a.as(a.board))
	app.Get("/api/records/{object}/{id}/path", a.as(a.path))
	app.Post("/api/records/{object}/{id}/move", a.as(a.move))
	app.Get("/api/records/{object}/{id}/next", a.as(a.next))
	app.Get("/api/records/{object}/{id}/score", a.as(a.score))
	app.Get("/api/duplicates/{object}", a.as(a.duplicates))
	app.Get("/api/leads/{id}/convert", a.as(a.matches))
	app.Post("/api/leads/{id}/convert", a.as(a.convert))
	app.Get("/api/accounts/{id}/summary", a.as(a.account))
	app.Put("/api/accounts/{id}/domains", a.as(a.domains))
	app.Post("/api/opportunities/{id}/products", a.as(a.addProducts))
	app.Post("/api/quotes/{id}/products", a.as(a.addProducts))
	app.Post("/api/opportunities/{id}/quote", a.as(a.makeQuote))
	app.Get("/api/quotes/{id}/print", a.as(a.printQuote))
	app.Get("/api/forecast", a.as(a.forecast))
	app.Put("/api/forecast/quotas", a.as(a.setQuota))
	app.Put("/api/forecast/calls", a.as(a.setCall))
	app.Get("/api/campaigns/{id}/summary", a.as(a.campaign))
	app.Post("/api/campaigns/{id}/members", a.as(a.addMembers))
	app.Put("/api/campaigns/{id}/statuses", a.as(a.setStatuses))
	app.Get("/api/setup/pipelines/{object}", a.as(a.pipelines))
	app.Put("/api/setup/pipelines", a.as(a.savePipeline))
	app.Get("/api/setup/scoring", a.as(a.scoring))
	app.Put("/api/setup/scoring", a.as(a.saveScoring))
	app.Post("/api/setup/scoring/spread", a.as(a.spread))
	app.Get("/api/setup/forms", a.as(a.forms))
	app.Post("/api/setup/forms", a.as(a.saveForm))
	app.Patch("/api/setup/forms/{id}", a.as(a.saveForm))
	app.Delete("/api/setup/forms/{id}", a.as(a.removeForm))
	app.Get("/forms/{slug}", a.formPage)
	app.Post("/forms/{slug}", a.submit)
}

// steps are what the sales objects do on every save, however it is made: a screen, a tool,
// an import, a form.
func steps(e *engine.Engine, db *sql.DB) {
	for _, object := range []string{"opportunity", "case"} {
		e.Before(object, staged(e))
	}
	for _, object := range []string{"opportunity_line_item", "quote_line_item"} {
		e.Before(object, preset)
		e.Before(object, lineTotals)
	}
	for _, object := range []string{"lead", "contact"} {
		e.Before(object, preset)
	}
	e.Before("campaign_member", memberStatus(e))
	e.Handle("score", scoreJob(e, db))
	e.JobWords(map[string]string{"score": "Scoring leads"})
	e.SetupParts("_validation_rule", "score_rule")
	e.Tallied("person", "score", func(ctx context.Context, tx *sql.Tx) ([]engine.PointRule, error) {
		rules, err := scoreRules(ctx, tx)
		return active(rules), err
	})
}

// setsKey carries what one write puts in fields only the CRM itself sets: when a lead was
// converted, the list price a line was added at.
type setsKey struct{}

func setting(ctx context.Context, values map[string]any) context.Context {
	return context.WithValue(ctx, setsKey{}, values)
}

func preset(ctx context.Context, _ *sql.Tx, ch *engine.Change) error {
	values, _ := ctx.Value(setsKey{}).(map[string]any)
	for name, v := range values {
		if ch.Object.Field(name) != nil {
			ch.Values[name] = v
		}
	}
	return nil
}

func number(v any) float64 {
	switch n := v.(type) {
	case int64:
		return float64(n)
	case float64:
		return n
	}
	return 0
}

// lineTotals works out a line's subtotal (quantity times the sales price) and total (less its
// discount), each rounded to a whole minor unit.
func lineTotals(_ context.Context, _ *sql.Tx, ch *engine.Change) error {
	quantity := 1.0
	if ch.Values["quantity"] != nil {
		quantity = number(ch.Values["quantity"])
	}
	subtotal := int64(math.Round(quantity * number(ch.Values["unit_price"])))
	ch.Values["subtotal"], ch.Values["total"] = subtotal, int64(math.Round(float64(subtotal)*(100-number(ch.Values["discount_percent"]))/100))
	return nil
}

// stageField is an object's stage field, or nil.
func stageField(o *engine.Object) *engine.Field {
	for _, f := range o.Fields {
		if f.Type == "stage" {
			return f
		}
	}
	return nil
}

// stageOf finds a stage, and its pipeline, by its id.
func stageOf(c *engine.Catalog, id any) (*engine.Stage, *engine.Pipeline) {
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

// needs are what a move to a stage asks for: its own, and the blocking ones of the stages
// before it in its pipeline, unless it is lost, which asks only its own.
func needs(p *engine.Pipeline, st *engine.Stage) []engine.Need { return p.Needs(st) }

func blank(f *engine.Field, v any) bool {
	return v == nil || f.Type == "checkbox" && (v == int64(0) || v == false)
}

// unmet are the blocking needs of a move a record's values leave blank, each with its
// sentence. A field hidden from the viewer is not asked for: the answer would say it is blank.
func unmet(e *engine.Engine, v *engine.Viewer, o *engine.Object, p *engine.Pipeline, st *engine.Stage, values map[string]any) []engine.FieldError {
	var out []engine.FieldError
	for _, n := range needs(p, st) {
		f := o.Field(n.Field)
		if f == nil || !n.Blocking || e.Access.Field(v, f) == "hidden" || !blank(f, values[f.Name]) {
			continue
		}
		out = append(out, engine.FieldError{Field: f.Name, Text: fmt.Sprintf("Fill in %s to move it to %s.", engine.SentenceCase(f.Label), st.Name)})
	}
	return out
}

// staged keeps what follows a record's stage: its probability and forecast category unless
// set by hand in the same save, when it closed, and what the stage asks for.
func staged(e *engine.Engine) func(context.Context, *sql.Tx, *engine.Change) error {
	return func(_ context.Context, _ *sql.Tx, ch *engine.Change) error {
		f := stageField(ch.Object)
		if f == nil || !ch.New && !ch.Changed(f.Name) {
			return nil
		}
		c := e.Catalog()
		st, p := stageOf(c, ch.Values[f.Name])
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
			was, _ := stageOf(c, ch.Old[f.Name])
			switch {
			case !closing(st):
				ch.Values["closed_at"] = nil
			case ch.New || was == nil || !closing(was) || was.Category != st.Category:
				ch.Values["closed_at"] = e.Now().UTC().Format(time.RFC3339)
			}
		}
		if missing := unmet(e, ch.Viewer, ch.Object, p, st, ch.Values); len(missing) > 0 {
			return &engine.Error{Status: http.StatusBadRequest, Fields: missing}
		}
		return nil
	}
}

// need is one thing that stands between a record and a move, as a screen draws it.
type need struct {
	Field    string `json:"field,omitempty"`
	Label    string `json:"label,omitempty"`
	Text     string `json:"text"`
	Blocking bool   `json:"is_blocking"`
	Met      bool   `json:"is_met"`
	Now      bool   `json:"can_do_now"`
}

// doable says the viewer can fill a field in now.
func (a *api) doable(v *engine.Viewer, f *engine.Field) bool {
	return f != nil && f.Column != "" && (!f.ReadOnly || f.Type == "rollup") && a.e.Access.Field(v, f) == ""
}

// asNeeds turns a refused save into what a screen draws: each line, the field it is about,
// and whether the viewer can see to it now.
func (a *api) asNeeds(v *engine.Viewer, o *engine.Object, refusal *engine.Error) []need {
	var out []need
	lines := refusal.Fields
	if len(lines) == 0 {
		lines = []engine.FieldError{{Text: refusal.Text}}
	}
	for _, l := range lines {
		n := need{Field: l.Field, Text: l.Text, Blocking: true}
		if f := o.Field(l.Field); f != nil {
			n.Label, n.Now = f.Label, a.doable(v, f)
		}
		out = append(out, n)
	}
	return out
}

// ahead are what a move to a stage asks: the stage's own needs and those of each rule the move
// answers to, one line a field, a rule's blocking sentence over the stage's. A field hidden from
// the viewer is not drawn; held says a rule about one blocks the move all the same.
func (a *api) ahead(v *engine.Viewer, o *engine.Object, p *engine.Pipeline, st *engine.Stage, record map[string]any, owed []engine.Owed) (out []need, held bool) {
	out, at := []need{}, map[string]int{}
	for _, n := range needs(p, st) {
		f := o.Field(n.Field)
		if f == nil || a.e.Access.Field(v, f) == "hidden" {
			continue
		}
		text := "Fill in " + f.Label
		if !n.Blocking {
			text = "Worth filling in: " + f.Label
		}
		at[f.Name] = len(out)
		out = append(out, need{f.Name, f.Label, text, n.Blocking, !blank(f, record[f.Name]), a.doable(v, f)})
	}
	for _, r := range owed {
		n, f := need{Text: r.Message, Blocking: true, Met: r.Met}, o.Field(r.Field)
		if a.e.Hides(v, o, r.Rule) {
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

// move moves a record to a stage, with whatever else is filled in on the way: moved, with the
// record, or not, with the needs that block it.
func (a *api) move(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Stage  any            `json:"stage"`
		Values map[string]any `json:"values"`
		Was    map[string]any `json:"was"`
	}
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	o, err := a.e.Catalog().Object(r.PathValue("object"))
	if err != nil {
		return nil, err
	}
	f := stageField(o)
	if f == nil {
		return nil, &engine.Error{Status: http.StatusBadRequest, Text: o.Plural + " have no stages."}
	}
	values := map[string]any{}
	for k, x := range in.Values {
		values[k] = x
	}
	values[f.Name] = in.Stage
	ctx, held := engine.Holding(r.Context())
	return a.moved(r.Context(), v, o, id(r), a.e.Update(ctx, v, o.Name, id(r), values, in.Was), held)
}

// moved answers a move: made, with the record as it now is; held for an approval; or not,
// with what it needs.
func (a *api) moved(ctx context.Context, v *engine.Viewer, o *engine.Object, id int64, err error, held *[]string) (any, error) {
	var refusal *engine.Error
	if errors.As(err, &refusal) && refusal.Status == http.StatusBadRequest {
		return map[string]any{"moved": false, "needs": a.asNeeds(v, o, refusal)}, nil
	} else if err != nil {
		return nil, err
	}
	record, err := a.e.Get(ctx, v, o.Name, id, nil)
	if len(*held) > 0 {
		return map[string]any{"moved": false, "held": (*held)[0], "record": record}, err
	}
	return map[string]any{"moved": true, "record": record}, err
}

// path is a record's place on its pipeline: each stage with the days spent there, what it
// asks for and whether that is met, and the stretches of time it went through.
func (a *api) path(v *engine.Viewer, r *http.Request) (any, error) {
	object := r.PathValue("object")
	o, err := a.e.Catalog().Object(object)
	if err != nil {
		return nil, err
	}
	record, err := a.e.Get(r.Context(), v, object, id(r), nil)
	if err != nil {
		return nil, err
	}
	spans, err := a.e.Path(r.Context(), v, object, id(r))
	if err != nil {
		return nil, err
	}
	f := stageField(o)
	if f == nil || a.e.Access.Field(v, f) == "hidden" {
		return map[string]any{"spans": spans}, nil
	}
	st, p := stageOf(a.e.Catalog(), record[f.Name])
	owing, err := a.e.Owing(r.Context(), v, object, id(r), f.Name)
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
		s.Needs, _ = a.ahead(v, o, p, one, record, owed)
		steps = append(steps, s)
	}
	return map[string]any{"pipeline": map[string]any{"id": p.ID, "name": p.Name, "fields": p.Fields}, "stage_id": st.ID, "stages": steps, "spans": spans}, nil
}

// next is what a screen needs to pick its one filled button, in the design's order: an
// overdue next step, then a stage act that can run now, then the next step; and why an act
// cannot run yet.
func (a *api) next(v *engine.Viewer, r *http.Request) (any, error) {
	object := r.PathValue("object")
	c := a.e.Catalog()
	o, err := c.Object(object)
	if err != nil {
		return nil, err
	}
	record, err := a.e.Get(r.Context(), v, object, id(r), nil)
	if err != nil {
		return nil, err
	}
	may, _ := record["_may"].(map[string]bool)
	out := map[string]any{"filled": nil, "overdue": nil, "act": nil, "next_task": nil, "next_step": record["next_step"]}
	// The record's open tasks as its timeline has them: about it, with it, or of its account;
	// by day, those with none last; overdue by the day it is where the viewer is.
	line, err := a.e.Timeline(r.Context(), v, object, id(r), []string{"task"}, "", 1)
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
	act, blocked := map[string]any{}, -1
	switch f := stageField(o); {
	case object == "lead":
		act["kind"], act["label"] = "convert", "Convert"
		act["can_run"] = may["change"] && record["converted_at"] == nil && a.e.Access.May(v, mustObject(c, "contact"), "create")
	case f != nil && a.e.Access.Field(v, f) != "hidden":
		st, p := stageOf(c, record[f.Name])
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
		owing, err := a.e.Owing(r.Context(), v, object, id(r), f.Name)
		if err != nil {
			return nil, err
		}
		owed, err := owing(to.ID)
		if err != nil {
			return nil, err
		}
		ahead, held := a.ahead(v, o, p, to, record, owed)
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

func mustObject(c *engine.Catalog, name string) *engine.Object {
	o, err := c.Object(name)
	if err != nil {
		panic(err)
	}
	return o
}

// sees says a field is one of the object's that the viewer may see.
func (a *api) sees(v *engine.Viewer, o *engine.Object, name string) bool {
	f := o.Field(name)
	return f != nil && a.e.Access.Field(v, f) != "hidden"
}

// shown are the names given that are fields of the object the viewer may see.
func (a *api) shown(v *engine.Viewer, o *engine.Object, names ...string) []string {
	return slices.DeleteFunc(names, func(n string) bool { return !a.sees(v, o, n) })
}

// board is a pipeline's columns: each stage with its count and the total of what the viewer
// may read in it, and its first cards; won as a column; lost folded to its count.
func (a *api) board(v *engine.Viewer, r *http.Request) (any, error) {
	q, err := a.asked(v, r)
	if err != nil {
		return nil, err
	}
	c := a.e.Catalog()
	o, _ := c.Object(q.Object)
	f := stageField(o)
	if f == nil || a.e.Access.Field(v, f) == "hidden" {
		return nil, &engine.Error{Status: http.StatusBadRequest, Text: o.Plural + " have no stages to draw as a board."}
	}
	var p *engine.Pipeline
	asked, _ := strconv.ParseInt(r.URL.Query().Get("pipeline"), 10, 64)
	for _, x := range c.Pipelines {
		if x.Object == o.Name && (x.ID == asked || asked == 0 && x.Default) {
			p = x
		}
	}
	if p == nil {
		return nil, &engine.Error{Status: http.StatusNotFound, Text: fmt.Sprintf("%s have no pipeline %d.", o.Plural, asked)}
	}
	ids := []any{}
	for _, st := range p.Stages {
		ids = append(ids, st.ID)
	}
	q.Filters = append(q.Filters, engine.Filter{Field: f.Name, Op: "in", Value: ids})
	q.Fields = a.shown(v, o, "name", "account_id", "next_step", "amount", "close_date", "probability", "owner_id", "last_activity_at", "updated_at", "forecast_category", f.Name)
	sums := a.shown(v, o, "amount")
	each, _ := strconv.Atoi(r.URL.Query().Get("each"))
	totals, err := a.e.Board(r.Context(), v, q, sums, f.Name, cmpInt(each, 20))
	if err != nil {
		return nil, err
	}
	type column struct {
		*engine.Group
		Stage    int64  `json:"stage_id"`
		Category string `json:"category"`
	}
	columns, open := []column{}, &engine.Group{Sums: map[string]any{}}
	var won, lost []column
	for _, g := range totals.Groups {
		st, in := stageOf(c, g.Value)
		if in != p || !st.Active && g.Count == 0 {
			continue
		}
		col := column{g, st.ID, st.Category}
		switch st.Category {
		case "won":
			won = append(won, col)
		case "lost":
			col.Records, col.Next = nil, ""
			lost = append(lost, col)
		default:
			columns = append(columns, col)
			open.Count += g.Count
			for k, s := range g.Sums {
				n, _ := s.(int64)
				was, _ := open.Sums[k].(int64)
				open.Sums[k] = was + n
			}
		}
	}
	hidden := []string{}
	if len(sums) == 0 && o.Field("amount") != nil {
		hidden = append(hidden, "amount")
	}
	return map[string]any{"pipeline": map[string]any{"id": p.ID, "name": p.Name}, "open": open, "columns": columns, "won": won, "lost": lost, "hidden": hidden}, nil
}

func cmpInt(n, or int) int {
	if n <= 0 || n > 200 {
		return or
	}
	return n
}

// pipelines are an object's pipelines as Setup shows them, each stage with how many records
// are open in it.
func (a *api) pipelines(v *engine.Viewer, r *http.Request) (any, error) {
	if !v.Admin {
		return nil, &engine.Error{Status: http.StatusForbidden, Text: "Only an Admin changes Setup."}
	}
	o, err := a.e.Catalog().Object(r.PathValue("object"))
	if err != nil {
		return nil, err
	}
	f := stageField(o)
	if f == nil {
		return nil, &engine.Error{Status: http.StatusBadRequest, Text: o.Plural + " have no stages."}
	}
	counted, err := a.e.Totals(r.Context(), v, engine.Query{Object: o.Name}, nil, f.Name)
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
	for _, p := range a.e.Catalog().Pipelines {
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

func (a *api) savePipeline(v *engine.Viewer, r *http.Request) (any, error) {
	var in engine.PipelineSpec
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	saved, err := a.e.SavePipeline(r.Context(), v, in)
	return map[string]int64{"id": saved}, err
}
