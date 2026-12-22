package app

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"net/http"
	"strconv"

	"github.com/llocal-app/crm/base/app"
	base "github.com/llocal-app/crm/base/engine"
)

// Sales: what opportunities, leads, products, quotes, campaigns and forms do that no other
// object does. Every read here is one of the engine's, as the person asking, so it gives
// them only what they may see; what is worked out (a total, a count, a match) is worked out
// from those reads alone.

func (a *api) sales() {
	a.e.Before("campaign", campaignStatuses)
	a.Staged("opportunity", "case")
	a.steps()
	a.Beside = a.quotas
	a.Act("lead", func(v *base.Viewer, record map[string]any, mayChange bool) map[string]any {
		return map[string]any{"kind": "convert", "label": "Convert",
			"can_run": mayChange && record["converted_at"] == nil && a.e.Access.May(v, a.e.Catalog().ByName["contact"], "create")}
	})
	a.salesTools()
	a.Get("/api/board/{object}", a.As(a.board))
	a.Get("/api/records/{object}/{id}/score", a.As(a.score))
	a.Get("/api/duplicates/{object}", a.As(a.duplicates))
	a.Get("/api/leads/{id}/convert", a.As(a.matches))
	a.Post("/api/leads/{id}/convert", a.As(a.convert))
	a.Get("/api/accounts/{id}/summary", a.As(a.account))
	a.Put("/api/accounts/{id}/domains", a.As(a.domains))
	a.Post("/api/opportunities/{id}/products", a.As(a.addProducts))
	a.Post("/api/quotes/{id}/products", a.As(a.addProducts))
	a.Post("/api/opportunities/{id}/quote", a.As(a.makeQuote))
	a.Get("/api/quotes/{id}/print", a.As(a.printQuote))
	a.Get("/api/forecast", a.As(a.forecast))
	a.Put("/api/forecast/quotas", a.As(a.setQuota))
	a.Put("/api/forecast/calls", a.As(a.setCall))
	a.Get("/api/campaigns/{id}/summary", a.As(a.campaign))
	a.Post("/api/campaigns/{id}/members", a.As(a.addMembers))
	a.Put("/api/campaigns/{id}/statuses", a.As(a.setStatuses))
	a.Get("/api/setup/scoring", a.As(a.scoring))
	a.Put("/api/setup/scoring", a.As(a.saveScoring))
	a.Post("/api/setup/scoring/spread", a.As(a.spread))
	a.Get("/api/setup/forms", a.As(a.forms))
	a.Post("/api/setup/forms", a.As(a.saveForm))
	a.Patch("/api/setup/forms/{id}", a.As(a.saveForm))
	a.Delete("/api/setup/forms/{id}", a.As(a.removeForm))
	a.Get("/forms/{slug}", a.formPage)
	a.Post("/forms/{slug}", a.submit)
}

// steps are what the sales objects do on every save, however it is made: a screen, a tool,
// an import, a form.
func (a *api) steps() {
	e := a.e
	for _, object := range []string{"opportunity_line_item", "quote_line_item"} {
		e.Before(object, preset)
		e.Before(object, lineTotals)
	}
	for _, object := range []string{"lead", "contact"} {
		e.Before(object, preset)
	}
	e.Before("campaign_member", memberStatus(e))
	e.Handle("score", scoreJob(e, a.DB))
	e.JobWords(map[string]string{"score": "Scoring leads"})
	e.SetupParts("_validation_rule", "score_rule")
	e.Tallied("person", "score", func(ctx context.Context, tx *sql.Tx) ([]base.PointRule, error) {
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

func preset(ctx context.Context, _ *sql.Tx, ch *base.Change) error {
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
func lineTotals(_ context.Context, _ *sql.Tx, ch *base.Change) error {
	quantity := 1.0
	if ch.Values["quantity"] != nil {
		quantity = number(ch.Values["quantity"])
	}
	subtotal := int64(math.Round(quantity * number(ch.Values["unit_price"])))
	ch.Values["subtotal"], ch.Values["total"] = subtotal, int64(math.Round(float64(subtotal)*(100-number(ch.Values["discount_percent"]))/100))
	return nil
}

// board is a pipeline's columns: each stage with its count and the total of what the viewer
// may read in it, and its first cards; won as a column; lost folded to its count.
func (a *api) board(v *base.Viewer, r *http.Request) (any, error) {
	q, err := a.Asked(v, r)
	if err != nil {
		return nil, err
	}
	c := a.e.Catalog()
	o, _ := c.Object(q.Object)
	f := app.StageField(o)
	if f == nil || a.e.Access.Field(v, f) == "hidden" {
		return nil, &base.Error{Status: http.StatusBadRequest, Text: o.Plural + " have no stages to draw as a board."}
	}
	var p *base.Pipeline
	asked, _ := strconv.ParseInt(r.URL.Query().Get("pipeline"), 10, 64)
	for _, x := range c.Pipelines {
		if x.Object == o.Name && (x.ID == asked || asked == 0 && x.Default) {
			p = x
		}
	}
	if p == nil {
		return nil, &base.Error{Status: http.StatusNotFound, Text: fmt.Sprintf("%s have no pipeline %d.", o.Plural, asked)}
	}
	ids := []any{}
	for _, st := range p.Stages {
		ids = append(ids, st.ID)
	}
	q.Filters = append(q.Filters, base.Filter{Field: f.Name, Op: "in", Value: ids})
	q.Fields = a.Shown(v, o, "name", "account_id", "next_step", "amount", "close_date", "probability", "owner_id", "last_activity_at", "updated_at", "forecast_category", f.Name)
	sums := a.Shown(v, o, "amount")
	each, _ := strconv.Atoi(r.URL.Query().Get("each"))
	totals, err := a.e.Board(r.Context(), v, q, sums, f.Name, cmpInt(each, 20))
	if err != nil {
		return nil, err
	}
	type column struct {
		*base.Group
		Stage    int64  `json:"stage_id"`
		Category string `json:"category"`
	}
	columns, open := []column{}, &base.Group{Sums: map[string]any{}}
	var won, lost []column
	for _, g := range totals.Groups {
		st, in := app.StageOf(c, g.Value)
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

// A new campaign is given the statuses its members start from: Sent, the default, and
// Responded, which counts as a response. Its row is written after this step, so the key to it
// is checked when the write commits.
func campaignStatuses(ctx context.Context, tx *sql.Tx, ch *base.Change) error {
	if !ch.New {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `PRAGMA defer_foreign_keys = ON`); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO campaign_member_status (campaign_id, value, position, is_responded, is_default) VALUES (?, 'Sent', 1, 0, 1), (?, 'Responded', 2, 1, 0)`, ch.ID, ch.ID)
	return err
}
