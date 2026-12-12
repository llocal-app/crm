package app

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/llocal-app/crm/engine"
)

// The reports and dashboards every CRM starts with, by the names people know them by. Each
// is a question like any a person builds, kept in the same table under its own name
// (template), and is put back as written here at each start: to change one, save a copy.

type readyReport struct {
	template, name, folder string
	def                    engine.Report
}

func by(field string, cut ...string) engine.By {
	return engine.By{Field: field, By: append(cut, "")[0]}
}

func is(field, op string, value any) engine.Filter {
	return engine.Filter{Field: field, Op: op, Value: value}
}

var (
	counted    = engine.Measure{Fn: "count"}
	sumAmount  = engine.Measure{Fn: "sum", Field: "amount"}
	firstReply = engine.Measure{Fn: "avg", Field: "first_reply_minutes", Label: "First reply"}
	solvedIn   = engine.Measure{Fn: "avg", Field: "solve_minutes", Label: "Solve"}
	deal       = []string{"name", "account_id", "stage_id", "owner_id", "close_date", "amount"}
	ticket     = []string{"number", "subject", "account_id", "stage_id", "priority", "owner_id", "created_at"}
)

var readyReports = []readyReport{
	{"pipeline_by_stage", "Pipeline by stage", "Sales", engine.Report{Object: "opportunity", Date: "close_date", Filters: []engine.Filter{is("is_closed", "=", false)},
		Rows: []engine.By{by("stage_id")}, Values: []engine.Measure{sumAmount, {Fn: "sum", Field: "expected_revenue", Label: "Weighted"}}, Columns: deal, Chart: "bars"}},
	{"forecast_by_month", "Forecast by month", "Sales", engine.Report{Object: "opportunity", Date: "close_date",
		Filters: []engine.Filter{is("close_date", ">=", "this_quarter"), is("close_date", "<=", "next_quarter"), is("forecast_category", "!=", "omitted")},
		Rows:    []engine.By{by("close_date", "month")}, Across: &engine.By{Field: "forecast_category"}, Values: []engine.Measure{sumAmount}, Columns: deal, Chart: "stacked"}},
	{"won_by_week", "Won by week", "Sales", engine.Report{Object: "opportunity", Date: "close_date", Filters: []engine.Filter{is("is_won", "=", true), is("close_date", "=", "this_quarter")},
		Rows: []engine.By{by("close_date", "week")}, Values: []engine.Measure{{Fn: "sum", Field: "amount", Label: "Won"}}, Columns: deal, Chart: "line", Running: true}},
	{"won_by_person", "Won by person", "Sales", engine.Report{Object: "opportunity", Date: "close_date", Filters: []engine.Filter{is("is_won", "=", true), is("close_date", "=", "this_quarter")},
		Rows: []engine.By{by("owner_id")}, Values: []engine.Measure{{Fn: "sum", Field: "amount", Label: "Won"}}, Columns: deal, Sort: "-value", Chart: "bars"}},
	{"won_lost_by_reason", "Won and lost by reason", "Sales", engine.Report{Object: "opportunity", Date: "close_date", Filters: []engine.Filter{is("is_closed", "=", true), is("close_date", "=", "last_90_days")},
		Rows: []engine.By{by("closed_reason")}, Across: &engine.By{Field: "stage_id"}, Values: []engine.Measure{counted, sumAmount}, Columns: append([]string{"closed_reason"}, deal...), Sort: "-value", Chart: "stacked"}},
	{"leads_by_source", "Leads by source", "Sales", engine.Report{Object: "lead", Filters: []engine.Filter{is("created_at", "=", "last_90_days")},
		Rows: []engine.By{by("source")}, Values: []engine.Measure{{Fn: "count", Label: "Leads"}, {Fn: "share", Field: "is_converted", Label: "Converted"}},
		Columns: []string{"name", "company", "source", "status", "owner_id", "created_at"}, Sort: "-value", Chart: "bars"}},
	{"activities_by_person", "Activities by person", "Sales", engine.Report{Object: "activity", Date: "occurred_at", Filters: []engine.Filter{is("occurred_at", "=", "last_30_days")},
		Rows: []engine.By{by("created_by")}, Across: &engine.By{Field: "kind"}, Values: []engine.Measure{counted}, Columns: []string{"subject", "kind", "created_by", "occurred_at"}, Sort: "-value", Chart: "stacked"}},
	{"time_in_stage", "Time in each stage", "Sales", engine.Report{Object: "opportunity", With: "history", Date: "close_date", Filters: []engine.Filter{is("created_at", "=", "last_90_days")},
		Rows: []engine.By{by("history.stage")}, Values: []engine.Measure{{Fn: "avg", Field: "history.days", Label: "Average time"}}, Columns: deal, Chart: "bars"}},

	{"cases_by_status", "Cases by status and priority", "Service", engine.Report{Object: "case", Filters: []engine.Filter{is("created_at", "=", "last_90_days")},
		Rows: []engine.By{by("stage_id")}, Across: &engine.By{Field: "priority"}, Values: []engine.Measure{counted}, Columns: ticket, Chart: "stacked"}},
	{"open_cases", "Open cases", "Service", engine.Report{Object: "case", Date: "-", Filters: []engine.Filter{is("is_closed", "=", false)},
		Rows: []engine.By{by("stage_id")}, Values: []engine.Measure{counted}, Columns: ticket, Chart: "bars"}},
	{"time_to_reply", "Time to first reply and to solve", "Service", engine.Report{Object: "case", Filters: []engine.Filter{is("created_at", "=", "last_90_days")},
		Rows: []engine.By{by("created_at", "week")}, Values: []engine.Measure{firstReply, solvedIn}, Columns: append(ticket, "first_reply_minutes", "solve_minutes"), Chart: "line"}},
	{"breaches", "Breaches", "Service", engine.Report{Object: "case", Date: "breached_at", Filters: []engine.Filter{is("breached_at", "=", "last_90_days")},
		Rows: []engine.By{by("priority")}, Values: []engine.Measure{{Fn: "count", Label: "Breached"}}, Columns: append(ticket, "breached_at"), Chart: "bars"}},
	{"ratings", "Ratings", "Service", engine.Report{Object: "case", Date: "solved_at", Filters: []engine.Filter{is("satisfaction", "not_blank", nil), is("solved_at", "=", "last_90_days")},
		Rows: []engine.By{by("satisfaction")}, Values: []engine.Measure{{Fn: "count", Label: "Ratings"}}, Columns: append(ticket, "satisfaction"), Chart: "ring"}},
	{"backlog_age", "Age of the backlog", "Service", engine.Report{Object: "case", Date: "-", Filters: []engine.Filter{is("is_closed", "=", false)},
		Rows: []engine.By{by("created_at", "age")}, Across: &engine.By{Field: "priority"}, Values: []engine.Measure{counted}, Columns: ticket, Chart: "stacked"}},
	{"cases_by_week", "New cases by week", "Service", engine.Report{Object: "case", Filters: []engine.Filter{is("created_at", "=", "last_90_days")},
		Rows: []engine.By{by("created_at", "week")}, Values: []engine.Measure{{Fn: "count", Label: "New cases"}}, Columns: ticket, Chart: "line"}},
}

type readyTile struct {
	report, title, chart string
	width, height        int
}

// The two dashboards: a quarter of sales and a quarter of support, each legible at a glance.
var readyDashboards = []struct {
	template, name string
	tiles          []readyTile
}{
	{"sales", "Sales", []readyTile{
		{"won_by_week", "Won", `{"target": "quota"}`, 4, 1},
		{"pipeline_by_stage", "Pipeline closing", `{}`, 1, 1}, {"forecast_by_month", "", `{}`, 1, 1}, {"won_by_person", "", `{}`, 1, 1},
		{"leads_by_source", "", `{}`, 1, 1}, {"won_lost_by_reason", "", `{}`, 1, 1}, {"time_in_stage", "", `{}`, 1, 1},
	}},
	{"support", "Support", []readyTile{
		{"open_cases", "", `{}`, 1, 1}, {"breaches", "", `{"chart": "number", "tone": "late"}`, 1, 1}, {"ratings", "", `{}`, 1, 1},
		{"time_to_reply", "", `{}`, 4, 1},
		{"cases_by_week", "", `{}`, 1, 1}, {"cases_by_status", "", `{}`, 1, 1}, {"backlog_age", "", `{}`, 1, 1},
	}},
}

// readyMade puts the ready-made reports in place as they are written here, and the two
// dashboards where there is none yet: a dashboard, once made, is its company's to arrange.
func readyMade(ctx context.Context, e *engine.Engine) error {
	at := stamp(e.Now())
	return e.Atomic(ctx, nil, func(ctx context.Context, tx *sql.Tx) error {
		for _, kind := range []string{"report", "dashboard"} {
			if _, err := tx.ExecContext(ctx, `INSERT INTO folder (kind, name) VALUES (?, 'Sales'), (?, 'Service') ON CONFLICT DO NOTHING`, kind, kind); err != nil {
				return err
			}
		}
		for _, r := range readyReports {
			definition, _ := json.Marshal(r.def)
			if _, err := tx.ExecContext(ctx, `INSERT INTO report (name, folder_id, object_id, definition, template, created_at, updated_at)
				SELECT ?1, (SELECT id FROM folder WHERE kind = 'report' AND name = ?2), (SELECT id FROM _object WHERE name = ?3), ?4, ?5, ?6, ?6
				ON CONFLICT (template) DO UPDATE SET name = excluded.name, definition = excluded.definition, updated_at = excluded.updated_at
				WHERE name IS NOT excluded.name OR definition IS NOT excluded.definition`, r.name, r.folder, r.def.Object, string(definition), r.template, at); err != nil {
				return err
			}
		}
		for _, d := range readyDashboards {
			res, err := tx.ExecContext(ctx, `INSERT INTO dashboard (name, folder_id, template, created_at, updated_at) SELECT ?1, (SELECT id FROM folder WHERE kind = 'dashboard' AND name = ?2), ?3, ?4, ?4
				WHERE NOT EXISTS (SELECT 1 FROM dashboard WHERE template = ?3)`, d.name, map[string]string{"sales": "Sales", "support": "Service"}[d.template], d.template, at)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				continue
			}
			made, _ := res.LastInsertId()
			for i, t := range d.tiles {
				if _, err := tx.ExecContext(ctx, `INSERT INTO dashboard_tile (dashboard_id, report_id, title, chart, position, width, height)
					SELECT ?, id, ?, ?, ?, ?, ? FROM report WHERE template = ?`, made, t.title, t.chart, i, t.width, t.height, t.report); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
