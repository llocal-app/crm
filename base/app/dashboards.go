package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"

	"llocal.app/kit"
)

func (a *App) dashboardRoutes(on shared) {
	on.Get("/api/dashboards", a.As(a.dashboards))
	on.Post("/api/dashboards", a.As(a.saveDashboard))
	on.Get("/api/dashboards/{id}", a.As(a.dashboard))
	on.Put("/api/dashboards/{id}", a.As(a.saveDashboard))
	on.Delete("/api/dashboards/{id}", a.As(a.deleteDashboard))
	on.Post("/api/dashboards/{id}/tiles", a.As(a.addTile))
	on.Tool("GET /api/dashboards", kit.Tool{Name: "list_dashboards", Title: "List dashboards",
		Description: "The dashboards the person may open, their own and the shared ones: each one's id, name and folder."})
	on.Tool("GET /api/dashboards/{id}", kit.Tool{Name: "read_dashboard", Title: "Read a dashboard",
		Description: "A dashboard's tiles in order, each with the report it draws: run each with run_report, with the period and whose the person wants.",
		Input:       Args("id integer: the dashboard's id, from list_dashboards")})
	on.Tool("POST /api/dashboards", kit.Tool{Name: "make_dashboard", Title: "Make a dashboard",
		Description: "Makes a dashboard of saved reports, a tile each in order. It is the person's alone unless folder names a shared folder, which is made if there is none; " +
			"a shared dashboard's reports must be in shared folders. Answers it with its id and tiles. Ask the person first.",
		Input: Args("name string: what it is called", "folder? string: a shared folder's name; left out, the person's alone",
			`tiles? objects: in order, each {"report_id": from list_reports or save_report, "title"?: in place of the report's name, "width"? and "height"?: 1 to 4}`)})
	on.Tool("POST /api/dashboards/{id}/tiles", kit.Tool{Name: "add_dashboard_tile", Title: "Add a report to a dashboard",
		Description: "Puts a saved report on a dashboard as its last tile: the dashboard is its maker's to change, or an Admin's. Ask the person first.",
		Input:       Args("id integer: the dashboard's id", "report_id integer: the report's id, from list_reports")})
}

type tile struct {
	ID       int64           `json:"id"`
	ReportID int64           `json:"report_id"`
	Title    string          `json:"title"`
	Chart    json.RawMessage `json:"chart"`
	Width    int             `json:"width"`
	Height   int             `json:"height"`
	Report   *saved          `json:"report,omitempty"`
}

type board struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	Folder    string  `json:"folder"`
	Mine      bool    `json:"is_mine"`
	Template  string  `json:"template,omitempty"`
	MayChange bool    `json:"may_change"`
	Tiles     []*tile `json:"tiles"`
	// LeftOut is how many of its tiles are left out for this person: of what they may not read.
	LeftOut int `json:"left_out,omitempty"`
	user    int64
}

const boardColumns = `d.id, d.name, coalesce(f.name, ''), coalesce(d.user_id, 0), coalesce(d.template, '') FROM dashboard d LEFT JOIN folder f ON f.id = d.folder_id`

func scanBoard(v *engine.Viewer, row interface{ Scan(...any) error }) (*board, error) {
	var b board
	if err := row.Scan(&b.ID, &b.Name, &b.Folder, &b.user, &b.Template); err != nil {
		return nil, err
	}
	b.Mine, b.MayChange = b.user == v.ID, b.user == v.ID || v.Admin
	return &b, nil
}

// dashboards are the dashboards the person may open: their own and the shared ones.
func (a *App) dashboards(v *engine.Viewer, r *http.Request) (any, error) {
	rows, err := a.DB.QueryContext(r.Context(), `SELECT `+boardColumns+` WHERE d.folder_id IS NOT NULL OR d.user_id = ? ORDER BY d.template IS NULL, d.id`, v.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []*board{}
	for rows.Next() {
		b, err := scanBoard(v, rows)
		if err != nil {
			return nil, err
		}
		list = append(list, b)
	}
	return list, rows.Err()
}

// dashboard is one dashboard with its tiles in order, each with the report it draws. A tile
// whose report the person may not open, or is of an object they may not read, is left out:
// its figures are asked for a tile at a time, as that person.
func (a *App) dashboard(v *engine.Viewer, r *http.Request) (any, error) {
	ctx := r.Context()
	b, err := scanBoard(v, a.DB.QueryRowContext(ctx, `SELECT `+boardColumns+` WHERE d.id = ? AND (d.folder_id IS NOT NULL OR d.user_id = ?)`, ID(r), v.ID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, engine.Refusing(http.StatusNotFound, i18n.T("dashboard.none", "There's no such dashboard, or it is someone's own."))
	}
	if err != nil {
		return nil, err
	}
	rows, err := a.DB.QueryContext(ctx, `SELECT id, report_id, title, chart, width, height FROM dashboard_tile WHERE dashboard_id = ? ORDER BY position, id`, b.ID)
	if err != nil {
		return nil, err
	}
	var tiles []*tile
	for rows.Next() {
		t := &tile{}
		var chart string
		if err := rows.Scan(&t.ID, &t.ReportID, &t.Title, &chart, &t.Width, &t.Height); err != nil {
			rows.Close()
			return nil, err
		}
		t.Chart = json.RawMessage(chart)
		tiles = append(tiles, t)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	b.Tiles = []*tile{}
	reads := a.reads(v)
	for _, t := range tiles {
		if t.Report, err = a.kept(ctx, v, t.ReportID); err == nil && reads(t.Report.Object) {
			b.Tiles = append(b.Tiles, t)
		} else if refusal := (*engine.Error)(nil); err != nil && !errors.As(err, &refusal) {
			return nil, err
		} else {
			b.LeftOut++
		}
	}
	return b, nil
}

// saveDashboard makes a dashboard, or with an id changes one that is the person's to change:
// its name, its folder, and its tiles, the whole list in order.
func (a *App) saveDashboard(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Name   string  `json:"name"`
		Folder string  `json:"folder"`
		Tiles  []*tile `json:"tiles"`
	}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	if in.Name = strings.TrimSpace(in.Name); in.Name == "" || len(in.Name) > 120 {
		return nil, engine.Refusing(400, i18n.T("dashboard.named", "Give the dashboard a name, of 120 letters at most."))
	}
	if len(in.Tiles) > 24 {
		return nil, engine.Refusing(400, i18n.T("dashboard.tiles", "A dashboard has 24 tiles at most."))
	}
	ctx := r.Context()
	for _, t := range in.Tiles {
		if _, err := a.kept(ctx, v, t.ReportID); err != nil {
			return nil, err
		}
		t.Width, t.Height = min(max(t.Width, 1), 4), min(max(t.Height, 1), 4)
		if !json.Valid(t.Chart) || len(t.Chart) == 0 || t.Chart[0] != '{' {
			t.Chart = json.RawMessage("{}")
		}
	}
	made := ID(r)
	err := a.E.Atomic(ctx, v, func(ctx context.Context, tx *sql.Tx) error {
		folder, err := folderOf(ctx, tx, "dashboard", in.Folder)
		if err != nil {
			return err
		}
		if made == 0 {
			res, err := tx.ExecContext(ctx, `INSERT INTO dashboard (name, folder_id, user_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`, in.Name, folder, v.ID, a.E.Stamp(), a.E.Stamp())
			if err != nil {
				return err
			}
			made, _ = res.LastInsertId()
		} else {
			if err := a.mayChangeBoard(ctx, tx, v, made); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE dashboard SET name = ?, folder_id = ?, updated_at = ? WHERE id = ?`, in.Name, folder, a.E.Stamp(), made); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM dashboard_tile WHERE dashboard_id = ?`, made); err != nil {
				return err
			}
		}
		for i, t := range in.Tiles {
			if _, err := tx.ExecContext(ctx, `INSERT INTO dashboard_tile (dashboard_id, report_id, title, chart, position, width, height) VALUES (?, ?, ?, ?, ?, ?, ?)`,
				made, t.ReportID, strings.TrimSpace(t.Title), string(t.Chart), i, t.Width, t.Height); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	r.SetPathValue("id", strconv.FormatInt(made, 10))
	return a.dashboard(v, r)
}

func (a *App) mayChangeBoard(ctx context.Context, tx *sql.Tx, v *engine.Viewer, board int64) error {
	var user sql.NullInt64
	var shared bool
	err := tx.QueryRowContext(ctx, `SELECT user_id, folder_id IS NOT NULL FROM dashboard WHERE id = ?`, board).Scan(&user, &shared)
	switch {
	case errors.Is(err, sql.ErrNoRows) || err == nil && !shared && user.Int64 != v.ID:
		return engine.Refusing(http.StatusNotFound, i18n.T("dashboard.none", "There's no such dashboard, or it is someone's own."))
	case err != nil:
		return err
	case user.Int64 != v.ID && !v.Admin:
		return engine.Refusing(http.StatusForbidden, i18n.T("dashboard.whose", "This dashboard is its maker's or an Admin's to change: make your own from its reports."))
	}
	return nil
}

func (a *App) deleteDashboard(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.E.Atomic(r.Context(), v, func(ctx context.Context, tx *sql.Tx) error {
		if err := a.mayChangeBoard(ctx, tx, v, ID(r)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM dashboard WHERE id = ?`, ID(r))
		return err
	})
}

// addTile puts a report on a dashboard, after the tiles it has.
func (a *App) addTile(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Report int64 `json:"report_id"`
	}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	rep, err := a.kept(r.Context(), v, in.Report)
	if err != nil {
		return nil, err
	}
	var shared bool
	if err := a.DB.QueryRowContext(r.Context(), `SELECT folder_id IS NOT NULL FROM dashboard WHERE id = ?`, ID(r)).Scan(&shared); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if shared && rep.Folder == "" {
		return nil, engine.Refusing(400, i18n.T("dashboard.own_report", "This report is yours alone, and the dashboard is shared: save the report to a shared folder first."))
	}
	return nil, a.E.Atomic(r.Context(), v, func(ctx context.Context, tx *sql.Tx) error {
		if err := a.mayChangeBoard(ctx, tx, v, ID(r)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO dashboard_tile (dashboard_id, report_id, position) SELECT ?, ?, coalesce(max(position), -1) + 1 FROM dashboard_tile WHERE dashboard_id = ?`, ID(r), rep.ID, ID(r))
		return err
	})
}
