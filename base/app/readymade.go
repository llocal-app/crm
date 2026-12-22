package app

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"

	"github.com/llocal-app/crm/base/engine"
)

type Ready struct {
	Reports    []ReadyReport
	Dashboards []ReadyDashboard
}

type ReadyReport struct {
	Template, Name, Folder string
	Report                 engine.Report
}

type ReadyDashboard struct {
	Template, Name, Folder string
	Period                 string
	Start                  bool
	Tiles                  []ReadyTile
}

type ReadyTile struct {
	Report, Title, Chart string
	Kind                 string
	Settings             map[string]any
	Width, Height        int
}

func (a *App) readyMade(ctx context.Context) error {
	at := a.E.Stamp()
	return a.E.Atomic(ctx, nil, func(ctx context.Context, tx *sql.Tx) error {
		for _, r := range a.Ready.Reports {
			folder, err := folderOf(ctx, tx, "report", r.Folder)
			if err != nil {
				return err
			}
			definition, _ := json.Marshal(r.Report)
			if _, err := tx.ExecContext(ctx, `INSERT INTO report (name, folder_id, object_id, definition, template, created_at, updated_at)
				SELECT ?1, ?2, (SELECT id FROM _object WHERE name = ?3), ?4, ?5, ?6, ?6
				ON CONFLICT (template) DO UPDATE SET name = excluded.name, definition = excluded.definition, updated_at = excluded.updated_at
				WHERE name IS NOT excluded.name OR definition IS NOT excluded.definition`, r.Name, folder, r.Report.Object, string(definition), r.Template, at); err != nil {
				return err
			}
		}
		for _, d := range a.Ready.Dashboards {
			folder, err := folderOf(ctx, tx, "dashboard", d.Folder)
			if err != nil {
				return err
			}
			res, err := tx.ExecContext(ctx, `INSERT INTO dashboard (name, folder_id, template, created_at, updated_at, period, is_start) SELECT ?1, ?2, ?3, ?4, ?4, ?5, ?6 AND NOT EXISTS (SELECT 1 FROM dashboard WHERE is_start = 1)
				WHERE NOT EXISTS (SELECT 1 FROM dashboard WHERE template = ?3)`, d.Name, folder, d.Template, at, d.Period, d.Start)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				continue
			}
			made, _ := res.LastInsertId()
			for i, t := range d.Tiles {
				if t.Settings == nil {
					t.Settings = map[string]any{}
				}
				settings, _ := json.Marshal(t.Settings)
				if _, err := tx.ExecContext(ctx, `INSERT INTO dashboard_tile (dashboard_id, kind, report_id, settings, title, chart, position, width, height)
					SELECT ?1, ?2, r.id, ?3, ?4, ?5, ?6, ?7, ?8 FROM (SELECT 1) LEFT JOIN report r ON r.template = ?9`, made, cmp.Or(t.Kind, "report"), string(settings), t.Title, cmp.Or(t.Chart, "{}"), i, t.Width, t.Height, t.Report); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
