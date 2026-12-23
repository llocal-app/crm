package app

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"net/http"
	"slices"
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
	on.Post("/api/dashboards/{id}/start", a.As(a.startWith))
	on.Delete("/api/dashboards/{id}/start", a.As(a.startWith))
	on.Tool("GET /api/dashboards", kit.Tool{Name: "list_dashboards", Title: "List dashboards",
		Description: "The dashboards the person may open, their own and the shared ones: each one's id, name and folder, whom it is shared with, whether they starred it, and is_start on the one everyone starts with."})
	on.Tool("GET /api/dashboards/{id}", kit.Tool{Name: "read_dashboard", Title: "Read a dashboard",
		Description: "A dashboard's tiles in order. A report's has the report it draws, or a definition in its settings: run each with run_report, with the period and whose the person wants. " +
			"Any other holds a gadget: run it with run_gadget, its kind and its settings.",
		Input: Args("id integer: the dashboard's id, from list_dashboards")})
	on.Tool("POST /api/dashboards", kit.Tool{Name: "make_dashboard", Title: "Make a dashboard",
		Description: "Makes a dashboard of saved reports and gadgets, a tile each in order. It is the person's alone unless folder names a shared folder, which is made if there is none; " +
			"a shared dashboard's reports must be shared too. Answers it with its id and tiles. Ask the person first.",
		Input: Args("name string: what it is called", "folder? string: a shared folder's name; left out, the person's alone", sharedWith,
			`tiles? objects: in order, each {"report_id": from list_reports or save_report} or {"kind": from list_gadgets, "settings": what it asks for}, with "title"?: in place of its name, "chart"?: {"about": a line under it}, "width"? and "height"?: 1 to 4`)})
	on.Tool("POST /api/dashboards/{id}/tiles", kit.Tool{Name: "add_dashboard_tile", Title: "Add a report or a gadget to a dashboard",
		Description: "Puts a saved report, or a gadget, on a dashboard as its last tile: the dashboard is its maker's to change, or an Admin's, or whoever's it is shared with to change. Ask the person first.",
		Input: Args("id integer: the dashboard's id", "report_id? integer: the report's id, from list_reports", "kind? string: instead of a report, a gadget's kind, from list_gadgets",
			"settings? object: what the gadget asks for", "title? string", "width? integer: 1 to 4", "height? integer: 1 to 4")})
}

type tile struct {
	ID       int64           `json:"id"`
	Kind     string          `json:"kind"`
	ReportID int64           `json:"report_id,omitempty"`
	Settings map[string]any  `json:"settings"`
	Title    string          `json:"title"`
	Chart    json.RawMessage `json:"chart"`
	Width    int             `json:"width"`
	Height   int             `json:"height"`
	Report   *saved          `json:"report,omitempty"`
	Called   string          `json:"called"`
	How      string          `json:"how,omitempty"`
}

type board struct {
	*engine.Standing
	ID       int64   `json:"id"`
	Name     string  `json:"name"`
	Folder   string  `json:"folder"`
	Template string  `json:"template,omitempty"`
	Start    bool    `json:"is_start,omitempty"`
	Period   string  `json:"period"`
	Tiles    []*tile `json:"tiles"`
	LeftOut  int     `json:"left_out,omitempty"`
}

const boardColumns = `d.id, d.name, coalesce(f.name, ''), coalesce(d.template, ''), d.is_start, d.period FROM dashboard d LEFT JOIN folder f ON f.id = d.folder_id`

func scanBoard(row interface{ Scan(...any) error }) (*board, error) {
	var b board
	return &b, row.Scan(&b.ID, &b.Name, &b.Folder, &b.Template, &b.Start, &b.Period)
}

func (a *App) dashboards(v *engine.Viewer, r *http.Request) (any, error) {
	open, err := a.E.Things(r.Context(), v, "dashboard")
	if err != nil {
		return nil, err
	}
	rows, err := a.DB.QueryContext(r.Context(), `SELECT `+boardColumns+` ORDER BY d.template IS NULL, d.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []*board{}
	for rows.Next() {
		b, err := scanBoard(rows)
		if err != nil {
			return nil, err
		}
		if b.Standing = open[b.ID]; b.Standing != nil {
			list = append(list, b)
		}
	}
	return list, rows.Err()
}

func (a *App) dashboard(v *engine.Viewer, r *http.Request) (any, error) {
	ctx := r.Context()
	standing, err := a.E.Thing(ctx, v, "dashboard", ID(r))
	if err != nil {
		return nil, err
	}
	b, err := scanBoard(a.DB.QueryRowContext(ctx, `SELECT `+boardColumns+` WHERE d.id = ?`, ID(r)))
	if err != nil {
		return nil, err
	}
	b.Standing = standing
	tiles, err := a.tilesOf(ctx, a.DB, b.ID)
	if err != nil {
		return nil, err
	}
	if b.Tiles, tiles, err = a.readTiles(ctx, v, tiles); err != nil {
		return nil, err
	}
	for _, t := range b.Tiles {
		called, how := a.calls(t)
		t.Called, t.How = called.In(a.Lang(r, v)), how.In(a.Lang(r, v))
	}
	b.LeftOut = len(tiles)
	return b, nil
}

func (a *App) calls(t *tile) (called, how i18n.Msg) {
	if t.Kind != "report" {
		g, _ := a.E.Gadget(t.Kind)
		return g.Title, how
	}
	name := engine.Str(definition(t)["kind"])
	if t.Report != nil {
		name = t.Report.Definition.Kind
	}
	kind, _ := a.E.ReportKind(name)
	return kind.Title, kind.How
}

func definition(t *tile) map[string]any {
	def, _ := t.Settings["definition"].(map[string]any)
	return def
}

func (a *App) readTiles(ctx context.Context, v *engine.Viewer, tiles []*tile) (shown, hidden []*tile, err error) {
	shown, reads := []*tile{}, a.reads(v)
	for _, t := range tiles {
		if t.ReportID != 0 {
			var refusal *engine.Error
			if t.Report, err = a.kept(ctx, v, t.ReportID); errors.As(err, &refusal) || err == nil && !reads(t.Report.Object) {
				hidden = append(hidden, t)
				continue
			} else if err != nil {
				return nil, nil, err
			}
		}
		shown = append(shown, t)
	}
	return shown, hidden, nil
}

func (a *App) tilesOf(ctx context.Context, q engine.Queryer, board int64) (tiles []*tile, err error) {
	return tiles, engine.Each(ctx, q, `SELECT id, kind, coalesce(report_id, 0), settings, title, chart, width, height FROM dashboard_tile WHERE dashboard_id = ? ORDER BY position, id`, []any{board}, func(rows *sql.Rows) error {
		t := &tile{}
		var settings, chart string
		err := rows.Scan(&t.ID, &t.Kind, &t.ReportID, &settings, &t.Title, &chart, &t.Width, &t.Height)
		t.Chart, tiles = json.RawMessage(chart), append(tiles, t)
		return cmp.Or(err, json.Unmarshal([]byte(settings), &t.Settings))
	})
}

func (a *App) holds(ctx context.Context, v *engine.Viewer, t *tile) (alone bool, err error) {
	t.Kind = cmp.Or(t.Kind, "report")
	t.Width, t.Height = min(max(t.Width, 1), 4), min(max(t.Height, 1), 4)
	if !json.Valid(t.Chart) || len(t.Chart) == 0 || t.Chart[0] != '{' {
		t.Chart = json.RawMessage("{}")
	}
	if t.Settings == nil {
		t.Settings = map[string]any{}
	}
	if t.ReportID != 0 {
		t.Kind, t.Settings = "report", map[string]any{}
		rep, err := a.kept(ctx, v, t.ReportID)
		return err == nil && rep.Alone, err
	}
	if t.Kind != "report" {
		g, err := a.E.Gadget(t.Kind)
		if err != nil {
			return false, err
		}
		_, err = a.E.Told(ctx, v, g.Inputs, t.Settings)
		return false, err
	}
	raw, _ := json.Marshal(t.Settings["definition"])
	var def engine.Report
	if json.Unmarshal(raw, &def) != nil || def.Kind == "" && def.Object == "" {
		return false, engine.Refusing(400, i18n.T("dashboard.no_report", "A tile holds a saved report, or a gadget with what it asks for."))
	}
	def.Sample = true
	_, err = a.E.Report(ctx, v, def)
	return false, err
}

func (a *App) saveDashboard(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Name   *string         `json:"name"`
		Folder *string         `json:"folder"`
		Tiles  []*tile         `json:"tiles"`
		Had    []int64         `json:"had"`
		Period *string         `json:"period"`
		Shared *[]engine.Share `json:"shared"`
	}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	if len(in.Tiles) > 24 {
		return nil, engine.Refusing(400, i18n.T("dashboard.tiles", "A dashboard has 24 tiles at most."))
	}
	if in.Period != nil && *in.Period != "" {
		if _, _, ok := a.E.Catalog().Span(*in.Period, a.E.Now()); !ok {
			return nil, noPeriod(*in.Period)
		}
	}
	ctx, made, was := r.Context(), ID(r), board{}
	var had []*tile
	if made != 0 {
		if _, err := a.E.Changing(ctx, v, "dashboard", made); err != nil {
			return nil, err
		}
		b, err := scanBoard(a.DB.QueryRowContext(ctx, `SELECT `+boardColumns+` WHERE d.id = ?`, made))
		if err != nil {
			return nil, err
		}
		if was = *b; in.Period == nil {
			in.Period = &b.Period
		}
		if had, err = a.tilesOf(ctx, a.DB, made); err != nil {
			return nil, err
		}
	}
	name, inFolder := strings.TrimSpace(*cmp.Or(in.Name, &was.Name)), *cmp.Or(in.Folder, &was.Folder)
	if name == "" || len(name) > 120 {
		return nil, engine.Refusing(400, i18n.T("dashboard.named", "Give the dashboard a name, of 120 letters at most."))
	}
	for _, t := range in.Tiles {
		if t.untouched() || slices.ContainsFunc(had, func(x *tile) bool { return x.ID == t.ID && t.ReportID != 0 && x.ReportID == t.ReportID }) {
			continue
		}
		if _, err := a.holds(ctx, v, t); err != nil {
			return nil, err
		}
	}
	err := a.E.Write(ctx, v, func(w *engine.Work) error {
		now, err := a.tilesOf(ctx, w.Tx, made)
		if err != nil {
			return err
		}
		_, unseen, err := a.readTiles(ctx, v, now)
		if err != nil {
			return err
		}
		tiles := merged(now, in.Tiles, unseen, in.Had)
		folder, err := folderOf(ctx, w.Tx, "dashboard", inFolder)
		if err != nil {
			return err
		}
		if made == 0 {
			if err := w.Tx.QueryRowContext(ctx, `INSERT INTO dashboard (name, folder_id, user_id, period, created_at, updated_at) VALUES (?, ?, ?, coalesce(?, 'this_quarter'), ?5, ?5) RETURNING id`,
				name, folder, v.ID, in.Period, w.Now).Scan(&made); err != nil {
				return err
			}
		} else {
			if err := w.Exec(`UPDATE dashboard SET name = ?, folder_id = ?, period = ?, updated_at = ? WHERE id = ?`, name, folder, in.Period, w.Now, made); err != nil {
				return err
			}
			if err := w.Exec(`DELETE FROM dashboard_tile WHERE dashboard_id = ?`, made); err != nil {
				return err
			}
		}
		for i, t := range tiles {
			if err := keepTile(w, made, i, t); err != nil {
				return err
			}
		}
		if to := foldered(was.Folder, inFolder, in.Shared); to != nil {
			return w.Share("dashboard", made, *to)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	r.SetPathValue("id", strconv.FormatInt(made, 10))
	return a.dashboard(v, r)
}

func (t *tile) untouched() bool {
	return t.ID != 0 && t.Kind == "" && t.ReportID == 0 && t.Settings == nil && t.Title == "" && t.Chart == nil && t.Width == 0 && t.Height == 0
}

// merged is a dashboard once someone is done with it: their tiles, each as it is now where they left it untouched, then what came
// since they began (had is what they began from) and what they can't see.
func merged(now, theirs, unseen []*tile, had []int64) (out []*tile) {
	at := func(all []*tile, id int64) *tile {
		if i := slices.IndexFunc(all, func(t *tile) bool { return t.ID == id }); i >= 0 {
			return all[i]
		}
		return nil
	}
	for _, t := range theirs {
		is := at(now, t.ID)
		switch {
		case is != nil && t.untouched():
			t = is
		case is == nil && (t.untouched() || slices.Contains(had, t.ID)):
			continue
		case is == nil:
			t.ID = 0
		}
		out = append(out, t)
	}
	for _, t := range now {
		if came := had != nil && !slices.Contains(had, t.ID); at(out, t.ID) == nil && (came || at(unseen, t.ID) != nil) {
			out = append(out, t)
		}
	}
	return out
}

// A new tile's number is one no tile had: someone may still be editing by the old one's.
func keepTile(w *engine.Work, board int64, at int, t *tile) error {
	if t.ID == 0 {
		t.ID = rand.Int64N(1<<50) + 1
	}
	settings, _ := json.Marshal(t.Settings)
	var report any
	if t.ReportID != 0 {
		report = t.ReportID
	}
	return w.Exec(`INSERT INTO dashboard_tile (id, dashboard_id, kind, report_id, settings, title, chart, position, width, height) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, board, t.Kind, report, string(settings), strings.TrimSpace(t.Title), string(t.Chart), at, t.Width, t.Height)
}

func (a *App) deleteDashboard(v *engine.Viewer, r *http.Request) (any, error) {
	if _, err := a.E.Giving(r.Context(), v, "dashboard", ID(r)); err != nil {
		return nil, err
	}
	_, err := a.DB.ExecContext(r.Context(), `DELETE FROM dashboard WHERE id = ?`, ID(r))
	return nil, err
}

func (a *App) addTile(v *engine.Viewer, r *http.Request) (any, error) {
	t := &tile{}
	if err := Sent(r, t); err != nil {
		return nil, err
	}
	t.ID = 0
	ctx := r.Context()
	b, err := a.E.Changing(ctx, v, "dashboard", ID(r))
	if err != nil {
		return nil, err
	}
	alone, err := a.holds(ctx, v, t)
	switch {
	case err != nil:
		return nil, err
	case alone && !b.Alone:
		return nil, engine.Refusing(400, i18n.T("dashboard.own_report", "This report is yours alone, and the dashboard is shared: share the report first."))
	}
	return nil, a.E.Write(ctx, v, func(w *engine.Work) error {
		var last int
		if err := w.Tx.QueryRowContext(ctx, `SELECT coalesce(max(position), -1) + 1 FROM dashboard_tile WHERE dashboard_id = ?`, ID(r)).Scan(&last); err != nil {
			return err
		}
		return keepTile(w, ID(r), last, t)
	})
}

func (a *App) startWith(v *engine.Viewer, r *http.Request) (any, error) {
	if err := engine.OnlyAdmin(v); err != nil {
		return nil, err
	}
	b, err := a.E.Thing(r.Context(), v, "dashboard", ID(r))
	if err != nil {
		return nil, err
	}
	return nil, a.E.ChangeAs(r.Context(), v, "dashboard", "changed", func(tx *sql.Tx, _ *engine.Catalog) (string, any, error) {
		ctx, on := r.Context(), r.Method == http.MethodPost
		if _, err := tx.ExecContext(ctx, `UPDATE dashboard SET is_start = 0 WHERE is_start = 1`); err != nil {
			return "", nil, err
		}
		if on && !b.ToAll() {
			if _, err := tx.ExecContext(ctx, `INSERT INTO share (kind, thing, audience) VALUES ('dashboard', ?, 'everyone') ON CONFLICT DO NOTHING`, ID(r)); err != nil {
				return "", nil, err
			}
		}
		var name string
		err := tx.QueryRowContext(ctx, `UPDATE dashboard SET is_start = ? WHERE id = ? RETURNING name`, on, ID(r)).Scan(&name)
		return "start", map[string]any{"was": !on, "now": on, "dashboard": name}, err
	})
}
