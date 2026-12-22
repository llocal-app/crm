package app

import (
	"cmp"
	"context"
	"slices"
	"time"

	base "github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

func (a *api) drawn() {
	a.e.Reports(
		base.ReportKind{Name: "pipeline_over_time", Title: i18n.T("drawn.pipeline", "Pipeline over time"), About: i18n.T("drawn.pipeline_about", "How many deals stood in each open stage, week by week"),
			Object: "opportunity", Chart: "bands", During: "last_90_days", Reads: "stage_id", Run: pipelineOverTime},
		base.ReportKind{Name: "time_to_win", Title: i18n.T("drawn.time_to_win", "Time to win"), About: i18n.T("drawn.time_to_win_about", "Days from made to won, a dot for each deal, with the usual and what took far longer"),
			Object: "opportunity", Chart: "dots", During: "last_90_days", Reads: "stage_id closed_at", Run: tookToClose("closed_at", "won")},
		base.ReportKind{Name: "backlog_burndown", Title: i18n.T("drawn.backlog", "Backlog burndown"), About: i18n.T("drawn.backlog_about", "Cases left to solve, day by day, against a straight line to none"),
			Object: "case", Chart: "burn", During: "this_month", Reads: "stage_id", Run: backlogBurndown},
		base.ReportKind{Name: "time_to_solve", Title: i18n.T("drawn.time_to_solve", "Time to solve"), About: i18n.T("drawn.time_to_solve_about", "Days from asked to solved, a dot for each case, with the usual and what took far longer"),
			Object: "case", Chart: "dots", During: "last_30_days", Reads: "stage_id solved_at", Run: tookToClose("solved_at", "solved", "closed")},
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

func stages(ctx context.Context, a *base.Asking, closed string) ([]*stood, error) {
	a.Query.Filters = append(a.Query.Filters, base.Filter{Field: "created_at", Op: "<", Value: a.To.UTC().Format(base.Stamp)},
		base.Filter{Op: "or", Value: []base.Filter{{Field: closed, Op: "blank"}, {Field: closed, Op: ">=", Value: a.From.UTC().Format(base.Stamp)}}})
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
	deals, err := stages(ctx, a, "closed_at")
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

func backlogBurndown(ctx context.Context, a *base.Asking) error {
	cases, err := stages(ctx, a, "solved_at")
	if err != nil {
		return err
	}
	a.Levels = []base.Level{{Label: a.Say(i18n.T("drawn.day", "Day")), Kind: "date", By: "day"}}
	a.Values = []base.Figure{{Label: a.Say(i18n.T("drawn.left", "Left")), Kind: "number"}, {Label: a.Say(i18n.T("drawn.guideline", "Guideline")), Kind: "number"}, {Label: a.Say(i18n.T("drawn.new", "New")), Kind: "number"}}
	open := map[int64]bool{}
	for id, st := range a.E.Catalog().StageByID {
		open[id] = !st.Over
	}
	days, scope, left, guide := int(a.To.Sub(a.From).Hours()/24+0.5), 0, 0, 0.0
	for n := 0; n <= days; n++ {
		day := a.From.AddDate(0, 0, n)
		moment := min(day.UTC().Format(base.Stamp), a.E.Stamp())
		if day.After(a.E.Now().AddDate(0, 0, 1)) {
			a.Row(base.Key{Value: day.Format(time.DateOnly)}, base.Behind(nil, nil, float64(scope)*(1-float64(n)/float64(days)), nil))
			continue
		}
		var still []int64
		came := 0
		for _, c := range cases {
			if c.from < moment && open[c.at(moment)] {
				still = append(still, c.record)
			}
			if n > 0 && c.from >= a.From.AddDate(0, 0, n-1).UTC().Format(base.Stamp) && c.from < moment {
				came++
			}
		}
		if scope += came; n == 0 {
			scope = len(still)
		}
		left, guide = len(still), float64(scope)*(1-float64(n)/float64(days))
		a.Row(base.Key{Value: day.Format(time.DateOnly)}, base.Behind(still, left, guide, came))
	}
	a.Says = []base.Saying{{Text: a.Say(i18n.T("drawn.n_left", "{n, number} left", "n", left))}}
	if behind := left - int(guide+0.5); behind > 0 {
		a.Says = append(a.Says, base.Saying{Text: a.Say(i18n.T("drawn.behind", "{n, number} behind", "n", behind)), Tone: "late"})
	}
	return nil
}

func tookToClose(closed string, over ...string) func(context.Context, *base.Asking) error {
	return func(ctx context.Context, a *base.Asking) error {
		var ends []any
		for _, st := range a.E.Catalog().StageByID {
			if slices.Contains(over, st.Category) {
				ends = append(ends, st.ID)
			}
		}
		a.Query.Filters = append(a.Query.Filters, base.Filter{Field: closed, Op: ">=", Value: a.From.UTC().Format(base.Stamp)}, base.Filter{Field: closed, Op: "<", Value: a.To.UTC().Format(base.Stamp)},
			base.Filter{Field: "stage_id", Op: "in", Value: ends})
		name := a.E.Catalog().ByName[a.Object].NameField
		rows, err := all(ctx, a, name, "created_at", closed)
		if err != nil {
			return err
		}
		slices.SortStableFunc(rows, func(x, y map[string]any) int { return cmp.Compare(base.Str(x[closed]), base.Str(y[closed])) })
		took := make([]float64, len(rows))
		for i, r := range rows {
			from, _ := time.Parse(base.Stamp, base.Str(r["created_at"]))
			until, _ := time.Parse(base.Stamp, base.Str(r[closed]))
			took[i] = until.Sub(from).Minutes()
		}
		a.Levels = []base.Level{{Label: a.E.Catalog().ByName[a.Object].Label, Kind: "lookup"}}
		a.Values = []base.Figure{{Label: a.Say(i18n.T("drawn.took", "Took")), Kind: "duration"}, {Label: a.Say(i18n.T("drawn.usually", "Usually")), Kind: "duration"},
			{Label: a.Say(i18n.T("drawn.from", "From")), Kind: "duration"}, {Label: a.Say(i18n.T("drawn.to", "To")), Kind: "duration"}}
		for i, u := range base.UsualOf(took) {
			key := base.Key{Value: rows[i]["id"], Label: base.Str(rows[i][name]), On: base.Str(rows[i][closed])}
			if u.Far {
				key.Tone = "late"
			}
			a.Row(key, base.Behind([]int64{base.Num(rows[i]["id"])}, took[i], u.Average, u.Low, u.High))
		}
		return nil
	}
}
