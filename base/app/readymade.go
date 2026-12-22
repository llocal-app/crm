package app

import (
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
	Tiles                  []ReadyTile
}

type ReadyTile struct {
	Report, Title, Chart string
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
			res, err := tx.ExecContext(ctx, `INSERT INTO dashboard (name, folder_id, template, created_at, updated_at) SELECT ?1, ?2, ?3, ?4, ?4
				WHERE NOT EXISTS (SELECT 1 FROM dashboard WHERE template = ?3)`, d.Name, folder, d.Template, at)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				continue
			}
			made, _ := res.LastInsertId()
			for i, t := range d.Tiles {
				if _, err := tx.ExecContext(ctx, `INSERT INTO dashboard_tile (dashboard_id, report_id, title, chart, position, width, height)
					SELECT ?, id, ?, ?, ?, ?, ? FROM report WHERE template = ?`, made, t.Title, t.Chart, i, t.Width, t.Height, t.Report); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
