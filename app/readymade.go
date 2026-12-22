package app

import (
	"github.com/llocal-app/crm/base/app"
	base "github.com/llocal-app/crm/base/engine"
)

// The reports and dashboards every CRM starts with, by the names people know them by. Each
// is a question like any a person builds, kept in the same table under its own name
// (template), and is put back as written here at each start: to change one, save a copy.

func by(field string, cut ...string) base.By {
	return base.By{Field: field, By: append(cut, "")[0]}
}

func is(field, op string, value any) base.Filter {
	return base.Filter{Field: field, Op: op, Value: value}
}

var (
	counted    = base.Measure{Fn: "count"}
	sumAmount  = base.Measure{Fn: "sum", Field: "amount"}
	firstReply = base.Measure{Fn: "avg", Field: "first_reply_minutes", Label: "First reply"}
	solvedIn   = base.Measure{Fn: "avg", Field: "solve_minutes", Label: "Solve"}
	deal       = []string{"name", "account_id", "stage_id", "owner_id", "close_date", "amount"}
	ticket     = []string{"number", "subject", "account_id", "stage_id", "priority", "owner_id", "created_at"}
)

var readyReports = []app.ReadyReport{
	{Template: "pipeline_by_stage", Name: "Pipeline by stage", Folder: "Sales", Report: base.Report{Object: "opportunity", Date: "close_date", Filters: []base.Filter{is("is_closed", "=", false)},
		Rows: []base.By{by("stage_id")}, Values: []base.Measure{sumAmount, {Fn: "sum", Field: "expected_revenue", Label: "Weighted"}}, Columns: deal, Chart: "bars"}},
	{Template: "forecast_by_month", Name: "Forecast by month", Folder: "Sales", Report: base.Report{Object: "opportunity", Date: "close_date",
		Filters: []base.Filter{is("close_date", ">=", "this_quarter"), is("close_date", "<=", "next_quarter"), is("forecast_category", "!=", "omitted")},
		Rows:    []base.By{by("close_date", "month")}, Across: &base.By{Field: "forecast_category"}, Values: []base.Measure{sumAmount}, Columns: deal, Chart: "stacked"}},
	{Template: "won_by_week", Name: "Won by week", Folder: "Sales", Report: base.Report{Object: "opportunity", Date: "close_date", Filters: []base.Filter{is("is_won", "=", true), is("close_date", "=", "this_quarter")},
		Rows: []base.By{by("close_date", "week")}, Values: []base.Measure{{Fn: "sum", Field: "amount", Label: "Won"}}, Columns: deal, Chart: "line", Running: true}},
	{Template: "won_by_person", Name: "Won by person", Folder: "Sales", Report: base.Report{Object: "opportunity", Date: "close_date", Filters: []base.Filter{is("is_won", "=", true), is("close_date", "=", "this_quarter")},
		Rows: []base.By{by("owner_id")}, Values: []base.Measure{{Fn: "sum", Field: "amount", Label: "Won"}}, Columns: deal, Sort: "-value", Chart: "bars"}},
	{Template: "won_lost_by_reason", Name: "Won and lost by reason", Folder: "Sales", Report: base.Report{Object: "opportunity", Date: "close_date", Filters: []base.Filter{is("is_closed", "=", true), is("close_date", "=", "last_90_days")},
		Rows: []base.By{by("closed_reason")}, Across: &base.By{Field: "stage_id"}, Values: []base.Measure{counted, sumAmount}, Columns: append([]string{"closed_reason"}, deal...), Sort: "-value", Chart: "stacked"}},
	{Template: "leads_by_source", Name: "Leads by source", Folder: "Sales", Report: base.Report{Object: "lead", Filters: []base.Filter{is("created_at", "=", "last_90_days")},
		Rows: []base.By{by("source")}, Values: []base.Measure{{Fn: "count", Label: "Leads"}, {Fn: "share", Field: "is_converted", Label: "Converted"}},
		Columns: []string{"name", "company", "source", "status", "owner_id", "created_at"}, Sort: "-value", Chart: "bars"}},
	{Template: "activities_by_person", Name: "Activities by person", Folder: "Sales", Report: base.Report{Object: "activity", Date: "occurred_at", Filters: []base.Filter{is("occurred_at", "=", "last_30_days")},
		Rows: []base.By{by("created_by")}, Across: &base.By{Field: "kind"}, Values: []base.Measure{counted}, Columns: []string{"subject", "kind", "created_by", "occurred_at"}, Sort: "-value", Chart: "stacked"}},
	{Template: "time_in_stage", Name: "Time in each stage", Folder: "Sales", Report: base.Report{Object: "opportunity", With: "history", Date: "close_date", Filters: []base.Filter{is("created_at", "=", "last_90_days")},
		Rows: []base.By{by("history.stage")}, Values: []base.Measure{{Fn: "avg", Field: "history.days", Label: "Average time"}}, Columns: deal, Chart: "bars"}},

	{Template: "cases_by_status", Name: "Cases by status and priority", Folder: "Service", Report: base.Report{Object: "case", Filters: []base.Filter{is("created_at", "=", "last_90_days")},
		Rows: []base.By{by("stage_id")}, Across: &base.By{Field: "priority"}, Values: []base.Measure{counted}, Columns: ticket, Chart: "stacked"}},
	{Template: "open_cases", Name: "Open cases", Folder: "Service", Report: base.Report{Object: "case", Date: "-", Filters: []base.Filter{is("is_closed", "=", false)},
		Rows: []base.By{by("stage_id")}, Values: []base.Measure{counted}, Columns: ticket, Chart: "bars"}},
	{Template: "time_to_reply", Name: "Time to first reply and to solve", Folder: "Service", Report: base.Report{Object: "case", Filters: []base.Filter{is("created_at", "=", "last_90_days")},
		Rows: []base.By{by("created_at", "week")}, Values: []base.Measure{firstReply, solvedIn}, Columns: append(ticket, "first_reply_minutes", "solve_minutes"), Chart: "line"}},
	{Template: "breaches", Name: "Breaches", Folder: "Service", Report: base.Report{Object: "case", Date: "breached_at", Filters: []base.Filter{is("breached_at", "=", "last_90_days")},
		Rows: []base.By{by("priority")}, Values: []base.Measure{{Fn: "count", Label: "Breached"}}, Columns: append(ticket, "breached_at"), Chart: "bars"}},
	{Template: "ratings", Name: "Ratings", Folder: "Service", Report: base.Report{Object: "case", Date: "solved_at", Filters: []base.Filter{is("satisfaction", "not_blank", nil), is("solved_at", "=", "last_90_days")},
		Rows: []base.By{by("satisfaction")}, Values: []base.Measure{{Fn: "count", Label: "Ratings"}}, Columns: append(ticket, "satisfaction"), Chart: "ring"}},
	{Template: "backlog_age", Name: "Age of the backlog", Folder: "Service", Report: base.Report{Object: "case", Date: "-", Filters: []base.Filter{is("is_closed", "=", false)},
		Rows: []base.By{by("created_at", "age")}, Across: &base.By{Field: "priority"}, Values: []base.Measure{counted}, Columns: ticket, Chart: "stacked"}},
	{Template: "cases_by_week", Name: "New cases by week", Folder: "Service", Report: base.Report{Object: "case", Filters: []base.Filter{is("created_at", "=", "last_90_days")},
		Rows: []base.By{by("created_at", "week")}, Values: []base.Measure{{Fn: "count", Label: "New cases"}}, Columns: ticket, Chart: "line"}},
}

// The two dashboards: a quarter of sales and a quarter of support, each legible at a glance.
var readyDashboards = []app.ReadyDashboard{
	{Template: "sales", Name: "Sales", Folder: "Sales", Tiles: []app.ReadyTile{
		{Report: "won_by_week", Title: "Won", Chart: `{"target": "quota"}`, Width: 4, Height: 1},
		{Report: "pipeline_by_stage", Title: "Pipeline closing", Chart: `{}`, Width: 1, Height: 1}, {Report: "forecast_by_month", Chart: `{}`, Width: 1, Height: 1}, {Report: "won_by_person", Chart: `{}`, Width: 1, Height: 1},
		{Report: "leads_by_source", Chart: `{}`, Width: 1, Height: 1}, {Report: "won_lost_by_reason", Chart: `{}`, Width: 1, Height: 1}, {Report: "time_in_stage", Chart: `{}`, Width: 1, Height: 1},
	}},
	{Template: "support", Name: "Support", Folder: "Service", Tiles: []app.ReadyTile{
		{Report: "open_cases", Chart: `{}`, Width: 1, Height: 1}, {Report: "breaches", Chart: `{"chart": "number", "tone": "late"}`, Width: 1, Height: 1}, {Report: "ratings", Chart: `{}`, Width: 1, Height: 1},
		{Report: "time_to_reply", Chart: `{}`, Width: 4, Height: 1},
		{Report: "cases_by_week", Chart: `{}`, Width: 1, Height: 1}, {Report: "cases_by_status", Chart: `{}`, Width: 1, Height: 1}, {Report: "backlog_age", Chart: `{}`, Width: 1, Height: 1},
	}},
}

func (a *api) ready() { a.Ready = app.Ready{Reports: readyReports, Dashboards: readyDashboards} }
