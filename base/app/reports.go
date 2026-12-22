package app

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"

	"llocal.app/kit"
)

// Reports and dashboards. A report is a question kept as data (engine.Report); this file
// keeps it, and asks the engine to answer it for whoever is looking, so two people opening
// one report each see their own rows. A dashboard is reports as tiles, with one period and
// one "whose" put on all of them as they are read. Nothing a report shows is kept.

func (a *App) reportRoutes(on shared) {
	on.Get("/api/reports", a.As(a.reports))
	on.Post("/api/reports", a.As(a.saveReport))
	on.Get("/api/reports/objects", a.As(a.reportObjects))
	on.Get("/api/reports/run", a.As(a.runReport))
	on.Get("/api/reports/rows", a.As(a.reportRows))
	on.Get("/api/reports/export", a.Stream(a.exportReport))
	on.Get("/api/reports/{id}", a.As(a.report))
	on.Put("/api/reports/{id}", a.As(a.saveReport))
	on.Delete("/api/reports/{id}", a.As(a.deleteReport))
	on.Get("/api/reports/{id}/schedule", a.As(a.schedule))
	on.Put("/api/reports/{id}/schedule", a.As(a.setSchedule))
	a.E.Handle("report_send", a.sendReport)
	on.Tool("GET /api/reports", kit.Tool{Name: "list_reports", Title: "List reports",
		Description: "The reports the person may open, their own and the shared ones, the ready-made among them: " +
			"each one's id, name, folder, the object it is of and its definition. Run one with run_report."})
	on.Tool("GET /api/reports/run", kit.Tool{Name: "run_report", Title: "Run a report",
		Description: "A report's figures as the person may see them: how many records, a row for each group with its count and figures (and its figure in each column " +
			"across, and the groups inside it), and the totals. Give the id of a saved report from list_reports, or a definition to ask something new: an object, up to two " +
			"fields to group rows by and one across, figures (count, sum, avg, min, max of a field, or share: the percent where it is ticked), and filters as find_records " +
			"takes them. hidden names fields the report reads that the person may not see: it then has no figures. Money is in the currency's smallest unit.",
		Input: Args("id? integer: a saved report's id, from list_reports",
			`definition? string: instead of id, JSON like {"object": "…", "rows": [{"field": "owner_id"}], "across": {"field": "created_at", "by": "month"}, `+
				`"values": [{"fn": "count"}], "filters": [{"field": "created_at", "op": "=", "value": "this_quarter"}]}. A day is grouped by day, week, month, quarter, year or age. `+
				`with names one related object: a lookup ("owner_id", its fields then "owner_id.name"), another object's lookup here ("<object>.<lookup>", its `+
				`fields "<object>.<field>"), or "history" for the time in each stage ("history.stage", "history.days")`,
			"period? string: put on the report's date in place of its own: this_quarter, last_quarter, this_month, last_month, this_year, last_30_days, last_90_days; a quarter and a year are the fiscal ones, this_calendar_quarter and this_calendar_year the calendar's",
			"whose? string: mine, my_teams, team:<id> or user:<id>; left out, everything the person may read")})
	on.Tool("GET /api/reports/rows", kit.Tool{Name: "report_records", Title: "Read the records behind a report",
		Description: "A page of the records a report counts, as the person may see them, with the report's columns: every one, or with at those of one group. Each has its id " +
			"and _object, the object it is a record of. For the next page pass after, the next of the answer before.",
		Input: Args("id? integer: a saved report's id", "definition? string: instead of id, a definition as run_report takes it",
			`at? string: JSON, a value for each grouping in turn (the rows' and then the one across), null for any: [{"value": "Web"}, null]`,
			"sort? string: columns to sort by, separated by commas; a leading - is downwards", "after? string: the next value of the answer before", "limit? integer: how many, 50 unless set and 200 at most",
			"period? string: as run_report takes it", "whose? string: as run_report takes it")})
	on.Tool("POST /api/reports", kit.Tool{Name: "save_report", Title: "Save a report",
		Description: "Keeps a report the person can open again, answers it with its id. It is theirs alone unless folder names a shared folder, which is made if there is none. " +
			"A definition that cannot be answered is refused with the reason. Ask the person before saving one they did not ask for.",
		Input: Args("name string: what the report is called", "definition object: the question, as run_report's definition describes it", "folder? string: a shared folder's name; left out, the person's alone")})
	on.Tool("PUT /api/reports/{id}", kit.Tool{Name: "change_report", Title: "Change a saved report",
		Description: "Replaces a saved report's name, folder and definition: its maker's to change, or an Admin's. A ready-made report stays as it is: save a copy with save_report.",
		Input:       Args("id integer: the report's id", "name string", "definition object", "folder? string: a shared folder's name, or empty for the person's alone")})
	on.Tool("DELETE /api/reports/{id}", kit.Tool{Name: "delete_report", Title: "Delete a saved report",
		Description: "Deletes a saved report for good, with its place on any dashboard and its schedules: its maker's to delete, or an Admin's. Ask the person first.",
		Input:       Args("id integer: the report's id")})
	on.Tool("PUT /api/reports/{id}/schedule", kit.Tool{Name: "schedule_report", Title: "Send a report on a schedule",
		Description: "Sets when the person has a report sent and to whom: it lands in each person's bell with a link, and by mail once a mailbox is connected. " +
			"Leave every out to stop it. A report that is the person's alone goes only to them. Ask the person first.",
		Input: Args("id integer: the report's id", "every? string: day, week or month", "hour? integer: the hour of the company's day, 0 to 23",
			"weekday? integer: for a week, 0 (Sunday) to 6", "recipients? integers: the people's ids, from find_records on user")})
}

// saved is a report as it is kept.
type saved struct {
	ID         int64         `json:"id"`
	Name       string        `json:"name"`
	Folder     string        `json:"folder"` // "": its maker's alone
	Mine       bool          `json:"is_mine"`
	Template   string        `json:"template,omitempty"`
	Object     string        `json:"object"`
	Definition engine.Report `json:"definition"`
	MayChange  bool          `json:"may_change"`
	UpdatedAt  string        `json:"updated_at"`
	user       int64
}

const reportColumns = `r.id, r.name, coalesce(f.name, ''), coalesce(r.user_id, 0), coalesce(r.template, ''), o.name, r.definition, r.updated_at
	FROM report r JOIN _object o ON o.id = r.object_id LEFT JOIN folder f ON f.id = r.folder_id`

func scanReport(v *engine.Viewer, row interface{ Scan(...any) error }) (*saved, error) {
	var s saved
	var definition string
	if err := row.Scan(&s.ID, &s.Name, &s.Folder, &s.user, &s.Template, &s.Object, &definition, &s.UpdatedAt); err != nil {
		return nil, err
	}
	s.Mine, s.MayChange = s.user == v.ID, s.Template == "" && (s.user == v.ID || v.Admin)
	return &s, json.Unmarshal([]byte(definition), &s.Definition)
}

// reads answers whether the viewer may read some record of an object a report is of: a
// report of one they may not is not offered to them.
func (a *App) reads(v *engine.Viewer) func(object string) bool {
	may := map[string]bool{"activity": true}
	for _, o := range a.E.For(v).Objects {
		may[o.Name] = true
	}
	return func(object string) bool { return may[object] }
}

// reports are the reports the person may open: their own and those in a shared folder, of
// objects they may read; and the folders there are.
func (a *App) reports(v *engine.Viewer, r *http.Request) (any, error) {
	rows, err := a.DB.QueryContext(r.Context(), `SELECT `+reportColumns+` WHERE r.folder_id IS NOT NULL OR r.user_id = ? ORDER BY f.name IS NULL, f.name, r.name`, v.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list, reads := []*saved{}, a.reads(v)
	for rows.Next() {
		s, err := scanReport(v, rows)
		if err != nil {
			return nil, err
		}
		if reads(s.Object) {
			list = append(list, s)
		}
	}
	folders, err := a.folders(r.Context(), "report")
	return map[string]any{"reports": list, "folders": folders}, cmp.Or(err, rows.Err())
}

func (a *App) folders(ctx context.Context, kind string) ([]string, error) {
	rows, err := a.DB.QueryContext(ctx, `SELECT name FROM folder WHERE kind = ? ORDER BY name`, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, rows.Err()
}

// reportObjects are what a report can be of beside the catalog's objects: what was said, the
// activities, which have no list of their own and are read by the rule for talk.
func (a *App) reportObjects(v *engine.Viewer, r *http.Request) (any, error) {
	o, err := a.E.Catalog().Object("activity")
	if err != nil {
		return []drawn{}, nil
	}
	return []drawn{{Object: o, ReadOnly: []string{}, Hidden: []string{}}}, nil
}

// kept is one saved report, for someone who may open it.
func (a *App) kept(ctx context.Context, v *engine.Viewer, id int64) (*saved, error) {
	s, err := scanReport(v, a.DB.QueryRowContext(ctx, `SELECT `+reportColumns+` WHERE r.id = ? AND (r.folder_id IS NOT NULL OR r.user_id = ?)`, id, v.ID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, engine.Refusing(http.StatusNotFound, i18n.T("report.none", "There's no such report, or it is someone's own."))
	}
	return s, err
}

func (a *App) report(v *engine.Viewer, r *http.Request) (any, error) {
	return a.kept(r.Context(), v, ID(r))
}

// asking is the report a request names: a saved one by id, or a definition sent whole; with
// the period and whose a dashboard puts on it.
func (a *App) asking(v *engine.Viewer, r *http.Request) (engine.Report, *saved, error) {
	in := r.URL.Query()
	var def engine.Report
	var from *saved
	if in.Has("id") {
		n, _ := strconv.ParseInt(in.Get("id"), 10, 64)
		s, err := a.kept(r.Context(), v, n)
		if err != nil {
			return def, nil, err
		}
		def, from = s.Definition, s
	} else if json.Unmarshal([]byte(in.Get("definition")), &def) != nil {
		return def, nil, engine.Refusing(400, i18n.T("report.ask", "Name a saved report with id, or send a definition like {example}.", "example", `{"object": "…", "rows": [{"field": "owner_id"}], "values": [{"fn": "count"}]}`))
	}
	if period := in.Get("period"); period != "" {
		if _, _, ok := a.E.Catalog().Span(period, a.E.Now()); !ok {
			return def, nil, engine.Refusing(400, i18n.T("report.period", "{period} is not a period: use this_quarter, last_quarter, this_month, last_month, this_year, last_30_days or the like.", "period", period))
		}
		if on := a.dated(&def); on != "" {
			def.Filters = append(slices.DeleteFunc(slices.Clone(def.Filters), func(f engine.Filter) bool { return f.Field == on }), engine.Filter{Field: on, Op: "=", Value: period})
		}
	}
	var err error
	def.Whose, err = a.whoseRecords(r.Context(), v, cmp.Or(in.Get("whose"), def.Scope))
	def.Sample = in.Get("sample") != "" && in.Get("sample") != "false"
	return def, from, err
}

// dated is the field a period is put on: the report's own choice, else the first day it is
// already filtered by, else when its records were made; none where it says "-".
func (a *App) dated(def *engine.Report) string {
	o, err := a.E.Catalog().Object(def.Object)
	switch {
	case def.Date == "-" || err != nil:
		return ""
	case def.Date != "":
		return def.Date
	}
	for _, f := range def.Filters {
		if field := o.Field(f.Field); field != nil && (field.Type == "date" || field.Type == "datetime") {
			return f.Field
		}
	}
	if o.Field("created_at") != nil {
		return "created_at"
	}
	return ""
}

// whoseRecords turns all, mine, my_teams, team:<id> and user:<id> into the people and teams
// meant. It narrows what the viewer may read and never widens it, so anyone may ask for anyone.
func (a *App) whoseRecords(ctx context.Context, v *engine.Viewer, scope string) (*engine.Whose, error) {
	kind, of, _ := strings.Cut(scope, ":")
	n, _ := strconv.ParseInt(of, 10, 64)
	var teams []int64
	switch kind {
	case "", "all":
		return nil, nil
	case "mine":
		return &engine.Whose{Users: []int64{v.ID}}, nil
	case "user":
		return &engine.Whose{Users: []int64{n}}, nil
	case "my_teams":
		teams = v.Teams
	case "team":
		teams = []int64{n}
	default:
		return nil, engine.Refusing(400, i18n.T("report.whose", "Whose is all, mine, my_teams, team:<id> or user:<id>."))
	}
	w := &engine.Whose{Teams: teams}
	for _, team := range teams {
		rows, err := a.DB.QueryContext(ctx, `SELECT user_id FROM _user_group WHERE group_id = ?`, team)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var u int64
			if err := rows.Scan(&u); err != nil {
				rows.Close()
				return nil, err
			}
			w.Users = append(w.Users, u)
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
	}
	return w, nil
}

type Ran struct {
	Report   engine.Report
	Answer   *engine.Answer
	Asked    url.Values
	From, To time.Time
}

func (a *App) runReport(v *engine.Viewer, r *http.Request) (any, error) {
	def, from, err := a.asking(v, r)
	if err != nil {
		return nil, err
	}
	answer, err := a.E.Report(r.Context(), v, def)
	if err != nil {
		return nil, err
	}
	ran := Ran{Report: def, Answer: answer, Asked: r.URL.Query()}
	more := map[string]any{}
	if start, end, ok := a.E.Catalog().Span(ran.Asked.Get("period"), a.E.Now()); ok {
		ran.From, ran.To = start, end
		more["from"], more["to"] = start.Format(time.DateOnly), end.Format(time.DateOnly)
	}
	if from != nil {
		more["report"] = from
	}
	if a.Beside != nil {
		beside, err := a.Beside(r.Context(), v, ran)
		if err != nil {
			return nil, err
		}
		maps.Copy(more, beside)
	}
	return with(answer, more), nil
}

// reportRows is a page of the records behind a report, or with at behind one of its groups.
func (a *App) reportRows(v *engine.Viewer, r *http.Request) (any, error) {
	def, _, err := a.asking(v, r)
	if err != nil {
		return nil, err
	}
	in := r.URL.Query()
	var at []*engine.At
	if in.Has("at") && json.Unmarshal([]byte(in.Get("at")), &at) != nil {
		return nil, engine.Refusing(400, i18n.T("report.at", "at is a value for each grouping in turn, like {example}.", "example", `[{"value": "Web"}, null]`))
	}
	limit, _ := strconv.Atoi(in.Get("limit"))
	return a.E.ReportRows(r.Context(), v, def, at, List(in.Get("sort")), in.Get("after"), limit)
}

// saveReport keeps a report: a new one, or with an id the maker's (or an Admin's) changes to
// one. Its folder is a shared one by name, made if there is none, or empty for the maker alone.
func (a *App) saveReport(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Name       string        `json:"name"`
		Folder     string        `json:"folder"`
		Definition engine.Report `json:"definition"`
	}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	return a.keepReport(r.Context(), v, ID(r), in.Name, in.Folder, in.Definition)
}

func (a *App) keepReport(ctx context.Context, v *engine.Viewer, id int64, name, folder string, def engine.Report) (*saved, error) {
	if name = strings.TrimSpace(name); name == "" || len(name) > 120 {
		return nil, engine.RefusingOn("name", i18n.T("report.named", "Give the report a name, of 120 letters at most."))
	}
	check := def
	check.Sample = true
	if _, err := a.E.Report(ctx, v, check); err != nil {
		return nil, err
	}
	c := a.E.Catalog()
	o, _ := c.Object(def.Object)
	var related any
	if child, lookup, down := strings.Cut(def.With, "."); down {
		x, _ := c.Object(child)
		related = x.Field(lookup).ID
	} else if f := o.Field(def.With); f != nil {
		related = f.ID
	}
	definition, _ := json.Marshal(def)
	if id != 0 {
		was, err := a.kept(ctx, v, id)
		if err != nil {
			return nil, err
		}
		if err := a.mayChange(ctx, was); err != nil {
			return nil, err
		}
	}
	err := a.E.Atomic(ctx, v, func(ctx context.Context, tx *sql.Tx) error {
		folder, err := folderOf(ctx, tx, "report", folder)
		if err != nil {
			return err
		}
		at := a.E.Stamp()
		if id == 0 {
			res, err := tx.ExecContext(ctx, `INSERT INTO report (name, folder_id, user_id, object_id, related_field_id, definition, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?7, ?7)`,
				name, folder, v.ID, o.ID, related, string(definition), at)
			if err != nil {
				return err
			}
			id, err = res.LastInsertId()
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE report SET name = ?, folder_id = ?, object_id = ?, related_field_id = ?, definition = ?, updated_at = ? WHERE id = ?`,
			name, folder, o.ID, related, string(definition), at, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	return a.kept(ctx, v, id)
}

func (a *App) mayChange(ctx context.Context, s *saved) error {
	switch {
	case s.MayChange:
		return nil
	case s.Template != "":
		return engine.Refusing(http.StatusForbidden, i18n.T("report.ready", "A ready-made report stays as it is: save a copy of it."))
	}
	return engine.Refusing(http.StatusForbidden, i18n.T("report.theirs", "This report is {person}’s to change: save a copy of it.", "person", a.nameOf(ctx, s.user)))
}

func folderOf(ctx context.Context, tx *sql.Tx, kind, name string) (id any, err error) {
	if name = strings.TrimSpace(name); name == "" {
		return nil, nil
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO folder (kind, name) VALUES (?, ?) ON CONFLICT DO NOTHING`, kind, name); err != nil {
		return nil, err
	}
	return id, tx.QueryRowContext(ctx, `SELECT id FROM folder WHERE kind = ? AND name = ?`, kind, name).Scan(&id)
}

func (a *App) nameOf(ctx context.Context, user int64) string {
	name := "someone else"
	a.DB.QueryRowContext(ctx, `SELECT name FROM _user WHERE id = ?`, user).Scan(&name)
	return name
}

func (a *App) deleteReport(v *engine.Viewer, r *http.Request) (any, error) {
	was, err := a.kept(r.Context(), v, ID(r))
	if err != nil {
		return nil, err
	}
	if err := a.mayChange(r.Context(), was); err != nil {
		return nil, err
	}
	return nil, a.E.Atomic(r.Context(), v, func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM job WHERE kind = 'report_send' AND about IN (SELECT CAST(id AS TEXT) FROM report_schedule WHERE report_id = ?)`, was.ID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM report WHERE id = ?`, was.ID)
		return err
	})
}
