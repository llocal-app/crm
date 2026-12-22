package app

import (
	"cmp"
	"context"
	"math"
	"slices"
	"time"

	base "github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

func (a *api) drawn() {
	a.e.Reports(
		base.ReportKind{Name: "pipeline_over_time", Title: i18n.T("drawn.pipeline", "Pipeline over time"), About: i18n.T("drawn.pipeline_about", "How many deals stood in each open stage, week by week"),
			Object: "opportunity", Chart: "bands", During: "last_90_days", Reads: "stage_id", Run: pipelineOverTime},
		base.ReportKind{Name: "left_to_close", Title: i18n.T("drawn.left_to_close", "Left to close"), About: i18n.T("drawn.left_to_close_about", "Deals due in the period and still open, day by day, against a straight line to none"),
			Object: "opportunity", Chart: "burn", During: "this_quarter", Reads: "stage_id close_date", Run: leftToClose},
		base.ReportKind{Name: "time_to_solve", Title: i18n.T("drawn.time_to_solve", "Time to solve"), About: i18n.T("drawn.time_to_solve_about", "Days from asked to solved, a dot for each case, with the usual and what took far longer"),
			Object: "case", Chart: "dots", During: "last_30_days", Reads: "stage_id solved_at", Run: timeToSolve},
	)
}

type stood struct {
	record int64
	from   string
	stages []base.Turn
	now    int64
}

func (s stood) at(moment string) int64 {
	stage := s.now
	for _, turn := range slices.Backward(s.stages) {
		if turn.At > moment {
			stage, _ = turn.Old.(int64)
		}
	}
	return stage
}

func stages(ctx context.Context, a *base.Asking, filters ...base.Filter) ([]*stood, error) {
	a.Query.Filters = append(append(a.Query.Filters, base.Filter{Field: "created_at", Op: "<", Value: a.To.UTC().Format(base.Stamp)}), filters...)
	rows, err := all(ctx, a, "created_at", "stage_id")
	if err != nil {
		return nil, err
	}
	turns, err := a.E.Turns(ctx, a.V, a.Query, "stage_id")
	of := map[int64]*stood{}
	out := make([]*stood, len(rows))
	for i, r := range rows {
		out[i] = &stood{record: base.Num(r["id"]), from: base.Str(r["created_at"]), now: base.Num(r["stage_id"])}
		of[out[i].record] = out[i]
	}
	for _, t := range turns {
		if s := of[t.Record]; s != nil {
			s.stages = append(s.stages, t)
		}
	}
	return out, err
}

func all(ctx context.Context, a *base.Asking, fields ...string) (rows []map[string]any, err error) {
	q := a.Query
	q.Fields, q.Sort, q.Limit = fields, []string{"id"}, 200
	for {
		page, err := a.E.List(ctx, a.V, q)
		if err != nil {
			return nil, err
		}
		rows = append(rows, page.Records...)
		if q.After = page.Next; q.After == "" {
			return rows, nil
		}
	}
}

func pipelineOverTime(ctx context.Context, a *base.Asking) error {
	deals, err := stages(ctx, a, base.Filter{Op: "or", Value: []base.Filter{{Field: "closed_at", Op: "blank"}, {Field: "closed_at", Op: ">=", Value: a.From.UTC().Format(base.Stamp)}}})
	if err != nil {
		return err
	}
	a.Levels = []base.Level{{Label: a.Say(i18n.T("drawn.day", "Day")), Kind: "date", By: "day"}}
	a.Across = &base.Level{Label: a.Say(i18n.T("drawn.stage", "Stage")), Kind: "stage"}
	place := map[int64]int{}
	for _, p := range a.E.Catalog().Pipelines {
		for _, st := range p.Stages {
			if p.Object == "opportunity" && st.Category == "open" {
				place[st.ID] = len(a.Columns)
				a.Columns = append(a.Columns, base.Key{Value: st.ID, Label: st.Name})
			}
		}
	}
	step := 7
	if a.To.Sub(a.From) < 45*24*time.Hour {
		step = 1
	}
	for day := a.From; day.Before(a.To) && !day.After(a.E.Now()); day = day.AddDate(0, 0, step) {
		moment := day.AddDate(0, 0, 1).UTC().Format(base.Stamp)
		in, whole := make([][]int64, len(a.Columns)), []int64{}
		for _, d := range deals {
			if at, open := place[d.at(moment)]; open && d.from < moment {
				in[at], whole = append(in[at], d.record), append(whole, d.record)
			}
		}
		cells := make([]*base.Cell, len(in))
		for i := range in {
			cells[i] = base.Behind(in[i])
		}
		a.Row(base.Key{Value: day.Format(time.DateOnly)}, base.Behind(whole), cells...)
	}
	return nil
}

func leftToClose(ctx context.Context, a *base.Asking) error {
	deals, err := stages(ctx, a, base.Filter{Field: "close_date", Op: ">=", Value: a.From.Format(time.DateOnly)}, base.Filter{Field: "close_date", Op: "<", Value: a.To.Format(time.DateOnly)})
	if err != nil {
		return err
	}
	a.Levels = []base.Level{{Label: a.Say(i18n.T("drawn.day", "Day")), Kind: "date", By: "day"}}
	a.Values = []base.Figure{{Label: a.Say(i18n.T("drawn.left", "Left")), Kind: "number"}, {Label: a.Say(i18n.T("drawn.guideline", "Guideline")), Kind: "number"}, {Label: a.Say(i18n.T("drawn.new", "New")), Kind: "number"}}
	stage := a.E.Catalog().StageByID
	open := func(at time.Time) (still []int64) {
		moment := at.UTC().Format(base.Stamp)
		for _, d := range deals {
			if d.from < moment && !stage[d.at(moment)].Over {
				still = append(still, d.record)
			}
		}
		return still
	}
	still, now := open(a.From), a.E.Now()
	days, start, left, behind := int(a.To.Sub(a.From).Hours()/24+0.5), len(still), len(still), 0
	a.Row(base.Key{Value: "start", Label: a.Say(i18n.T("drawn.start", "Start")), On: a.From.UTC().Format(base.Stamp)}, base.Behind(still, start, start, 0))
	for n := range days {
		day, ends := a.From.AddDate(0, 0, n), a.From.AddDate(0, 0, n+1)
		key, line := base.Key{Value: day.Format(time.DateOnly), On: ends.UTC().Format(base.Stamp)}, float64(start)*(1-float64(n+1)/float64(days))
		if day.After(now) {
			a.Row(key, base.Behind(nil, nil, line, nil))
			continue
		}
		if now.Before(ends) {
			ends, key.On = now, a.E.Stamp()
		}
		still, came := open(ends), 0
		for _, d := range deals {
			if d.from >= day.UTC().Format(base.Stamp) && slices.Contains(still, d.record) {
				came++
			}
		}
		left, behind = len(still), len(still)-int(math.Round(float64(start)*(1-float64(n)/float64(days))))
		a.Row(key, base.Behind(still, left, line, came))
	}
	a.Tell(i18n.T("drawn.n_left", "{n, number} left", "n", left), "")
	if behind > 0 {
		a.Tell(i18n.T("drawn.behind", "{n, number} behind", "n", behind), "late")
	}
	return nil
}

func timeToSolve(ctx context.Context, a *base.Asking) error {
	a.Query.Filters = append(a.Query.Filters, base.Filter{Field: "solved_at", Op: ">=", Value: a.From.UTC().Format(base.Stamp)}, base.Filter{Field: "solved_at", Op: "<", Value: a.To.UTC().Format(base.Stamp)},
		base.Filter{Field: "is_closed", Op: "=", Value: true})
	rows, err := all(ctx, a, "number", "created_at", "solved_at")
	if err != nil {
		return err
	}
	slices.SortStableFunc(rows, func(x, y map[string]any) int { return cmp.Compare(base.Str(x["solved_at"]), base.Str(y["solved_at"])) })
	took := make([]float64, len(rows))
	for i, r := range rows {
		asked, _ := time.Parse(base.Stamp, base.Str(r["created_at"]))
		solved, _ := time.Parse(base.Stamp, base.Str(r["solved_at"]))
		took[i] = solved.Sub(asked).Minutes()
	}
	a.Levels = []base.Level{{Label: a.E.Catalog().ByName["case"].Label, Kind: "lookup"}}
	a.Values = []base.Figure{{Label: a.Say(i18n.T("drawn.took", "Took")), Kind: "duration"}, {Label: a.Say(i18n.T("drawn.usually", "Usually")), Kind: "duration"},
		{Label: a.Say(i18n.T("drawn.from", "From")), Kind: "duration"}, {Label: a.Say(i18n.T("drawn.to", "To")), Kind: "duration"}}
	for i, u := range base.UsualOf(took) {
		key := base.Key{Value: rows[i]["id"], Label: base.Str(rows[i]["number"]), On: base.Str(rows[i]["solved_at"])}
		if u.Far {
			key.Tone = "late"
		}
		a.Row(key, base.Behind([]int64{base.Num(rows[i]["id"])}, took[i], u.Average, u.Low, u.High))
	}
	return nil
}
