package app

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"llocal.app/kit"

	"github.com/llocal-app/crm/engine"
)

// Reports and dashboards. A report is a question kept as data (engine.Report); this file
// keeps it, and asks the engine to answer it for whoever is looking, so two people opening
// one report each see their own rows. A dashboard is reports as tiles, with one period and
// one "whose" put on all of them as they are read. Nothing a report shows is kept.

func reportRoutes(app *kit.App, a *api) {
	app.Get("/api/reports", a.as(a.reports))
	app.Post("/api/reports", a.as(a.saveReport))
	app.Get("/api/reports/objects", a.as(a.reportObjects))
	app.Get("/api/reports/run", a.as(a.runReport))
	app.Get("/api/reports/rows", a.as(a.reportRows))
	app.Get("/api/reports/export", a.exportReport)
	app.Get("/api/reports/{id}", a.as(a.report))
	app.Put("/api/reports/{id}", a.as(a.saveReport))
	app.Delete("/api/reports/{id}", a.as(a.deleteReport))
	app.Get("/api/reports/{id}/schedule", a.as(a.schedule))
	app.Put("/api/reports/{id}/schedule", a.as(a.setSchedule))
	app.Get("/api/dashboards", a.as(a.dashboards))
	app.Post("/api/dashboards", a.as(a.saveDashboard))
	app.Get("/api/dashboards/{id}", a.as(a.dashboard))
	app.Put("/api/dashboards/{id}", a.as(a.saveDashboard))
	app.Delete("/api/dashboards/{id}", a.as(a.deleteDashboard))
	app.Post("/api/dashboards/{id}/tiles", a.as(a.addTile))
	a.e.Handle("report_send", a.sendReport)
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
func (a *api) reads(v *engine.Viewer) func(object string) bool {
	may := map[string]bool{"activity": true}
	for _, o := range a.e.For(v).Objects {
		may[o.Name] = true
	}
	return func(object string) bool { return may[object] }
}

// reports are the reports the person may open: their own and those in a shared folder, of
// objects they may read; and the folders there are.
func (a *api) reports(v *engine.Viewer, r *http.Request) (any, error) {
	rows, err := a.people.db.QueryContext(r.Context(), `SELECT `+reportColumns+` WHERE r.folder_id IS NOT NULL OR r.user_id = ? ORDER BY f.name IS NULL, f.name, r.name`, v.ID)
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

func (a *api) folders(ctx context.Context, kind string) ([]string, error) {
	rows, err := a.people.db.QueryContext(ctx, `SELECT name FROM folder WHERE kind = ? ORDER BY name`, kind)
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
func (a *api) reportObjects(v *engine.Viewer, r *http.Request) (any, error) {
	o, err := a.e.Catalog().Object("activity")
	if err != nil {
		return []seen{}, nil
	}
	return []seen{{Object: o, ReadOnly: []string{}, Hidden: []string{}}}, nil
}

// kept is one saved report, for someone who may open it.
func (a *api) kept(ctx context.Context, v *engine.Viewer, id int64) (*saved, error) {
	s, err := scanReport(v, a.people.db.QueryRowContext(ctx, `SELECT `+reportColumns+` WHERE r.id = ? AND (r.folder_id IS NOT NULL OR r.user_id = ?)`, id, v.ID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, &engine.Error{Status: http.StatusNotFound, Text: "There's no such report, or it is someone's own."}
	}
	return s, err
}

func (a *api) report(v *engine.Viewer, r *http.Request) (any, error) {
	return a.kept(r.Context(), v, id(r))
}

// asking is the report a request names: a saved one by id, or a definition sent whole; with
// the period and whose a dashboard puts on it.
func (a *api) asking(v *engine.Viewer, r *http.Request) (engine.Report, *saved, error) {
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
		return def, nil, &engine.Error{Status: 400, Text: `Name a saved report with id, or send a definition like {"object": "opportunity", "rows": [{"field": "stage_id"}], "values": [{"fn": "sum", "field": "amount"}]}.`}
	}
	if period := in.Get("period"); period != "" {
		if _, _, ok := a.e.Catalog().Span(period, a.e.Now()); !ok {
			return def, nil, &engine.Error{Status: 400, Text: period + " is not a period: use this_quarter, last_quarter, this_month, last_month, this_year, last_30_days or the like."}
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
func (a *api) dated(def *engine.Report) string {
	o, err := a.e.Catalog().Object(def.Object)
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
func (a *api) whoseRecords(ctx context.Context, v *engine.Viewer, scope string) (*engine.Whose, error) {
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
		return nil, &engine.Error{Status: 400, Text: "Whose is all, mine, my_teams, team:<id> or user:<id>."}
	}
	w := &engine.Whose{Teams: teams}
	for _, team := range teams {
		rows, err := a.people.db.QueryContext(ctx, `SELECT user_id FROM _user_group WHERE group_id = ?`, team)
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

// run is a report's answer, with the report it is of when that is a saved one, the days the
// period covers, and the target a tile is drawn against.
type run struct {
	*engine.Answer
	Report *saved `json:"report,omitempty"`
	From   string `json:"from,omitempty"`
	To     string `json:"to,omitempty"`
	Target *int64 `json:"target,omitempty"`
	// Quotas are whose quotas the target adds up, each with its amount over the period, largest first.
	Quotas []quotaOf `json:"quotas,omitempty"`
	// Pace is how much of the target the period's days so far stand for, at this moment: what the
	// figure is ahead or behind of, the same for every screen that asks.
	Pace *int64 `json:"pace,omitempty"`
}

type quotaOf struct {
	Name   string `json:"name"`
	Amount int64  `json:"amount"`
}

// runReport answers a report for the person asking: its figures by group, as they may see
// them. With period and whose, as a dashboard's tile; with target=quota, against what the
// people it is of are to close in the period; with sample, of the newest records only.
func (a *api) runReport(v *engine.Viewer, r *http.Request) (any, error) {
	def, from, err := a.asking(v, r)
	if err != nil {
		return nil, err
	}
	answer, err := a.e.Report(r.Context(), v, def)
	if err != nil {
		return nil, err
	}
	out := &run{Answer: answer, Report: from}
	in := r.URL.Query()
	if start, end, ok := a.e.Catalog().Span(in.Get("period"), a.e.Now()); ok {
		out.From, out.To = start.Format(time.DateOnly), end.Format(time.DateOnly)
		// A quota is money: it is laid against the money the report adds up and nothing else, so a
		// reader who may not see that money is shown no quota.
		if in.Get("target") == "quota" && len(answer.Hidden) == 0 && len(answer.Values) > 0 && answer.Values[0].Kind == "currency" {
			// Whose quotas: those of the people the tile is of, as far as the viewer sees a quota at
			// all, which is as the forecast has it: their own, a Manager's teams', an Admin's anyone's.
			query, args := `SELECT u.name, sum(q.amount) FROM quota q JOIN "_user" u ON u.id = q.user_id WHERE q.month_date >= ? AND q.month_date < ?`, []any{out.From, out.To}
			if def.Whose != nil || !v.Admin {
				users := append([]int64{v.ID}, v.Mates...)
				if def.Whose != nil {
					users = slices.DeleteFunc(slices.Clone(def.Whose.Users), func(u int64) bool { return !v.Admin && !slices.Contains(users, u) })
				}
				query += ` AND q.user_id IN (` + strings.TrimSuffix(strings.Repeat("?, ", len(users)+1), ", ") + `)`
				args = append(args, 0)
				for _, u := range users {
					args = append(args, u)
				}
			}
			rows, err := a.people.db.QueryContext(r.Context(), query+` GROUP BY q.user_id ORDER BY 2 DESC, u.name`, args...)
			if err != nil {
				return nil, err
			}
			var total int64
			for rows.Next() {
				var q quotaOf
				if err := rows.Scan(&q.Name, &q.Amount); err != nil {
					rows.Close()
					return nil, err
				}
				out.Quotas, total = append(out.Quotas, q), total+q.Amount
			}
			if err := cmp.Or(rows.Err(), rows.Close()); err != nil {
				return nil, err
			}
			if len(out.Quotas) > 0 {
				out.Target = &total
			}
			if out.Target != nil {
				through := min(1, max(0, a.e.Now().Sub(start).Seconds()/end.Sub(start).Seconds()))
				pace := int64(math.Round(float64(*out.Target) * through))
				out.Pace = &pace
			}
		}
	}
	return out, nil
}

// reportRows is a page of the records behind a report, or with at behind one of its groups.
func (a *api) reportRows(v *engine.Viewer, r *http.Request) (any, error) {
	def, _, err := a.asking(v, r)
	if err != nil {
		return nil, err
	}
	in := r.URL.Query()
	var at []*engine.At
	if in.Has("at") && json.Unmarshal([]byte(in.Get("at")), &at) != nil {
		return nil, &engine.Error{Status: 400, Text: `at is a value for each grouping in turn, like [{"value": "Web"}, null].`}
	}
	limit, _ := strconv.Atoi(in.Get("limit"))
	return a.e.ReportRows(r.Context(), v, def, at, list(in.Get("sort")), in.Get("after"), limit)
}

// saveReport keeps a report: a new one, or with an id the maker's (or an Admin's) changes to
// one. Its folder is a shared one by name, made if there is none, or empty for the maker alone.
func (a *api) saveReport(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Name       string        `json:"name"`
		Folder     string        `json:"folder"`
		Definition engine.Report `json:"definition"`
	}
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	if in.Name = strings.TrimSpace(in.Name); in.Name == "" || len(in.Name) > 120 {
		return nil, &engine.Error{Status: 400, Text: "Give the report a name, of 120 letters at most.", Fields: []engine.FieldError{{Field: "name", Text: "Give the report a name, of 120 letters at most."}}}
	}
	ctx := r.Context()
	// A report that cannot be answered is not kept: asked of the newest records, it says why.
	check := in.Definition
	check.Sample = true
	if _, err := a.e.Report(ctx, v, check); err != nil {
		return nil, err
	}
	c := a.e.Catalog()
	o, _ := c.Object(in.Definition.Object)
	var related any
	if child, lookup, down := strings.Cut(in.Definition.With, "."); down {
		x, _ := c.Object(child)
		related = x.Field(lookup).ID
	} else if f := o.Field(in.Definition.With); f != nil {
		related = f.ID
	}
	definition, _ := json.Marshal(in.Definition)
	made := id(r)
	if made != 0 {
		was, err := a.kept(ctx, v, made)
		if err != nil {
			return nil, err
		}
		if !was.MayChange {
			return nil, &engine.Error{Status: http.StatusForbidden, Text: map[bool]string{true: "A ready-made report stays as it is: save a copy of it.", false: "This report is " + a.name(ctx, was.user) + "’s to change: save a copy of it."}[was.Template != ""]}
		}
	}
	err := a.e.Atomic(ctx, v, func(ctx context.Context, tx *sql.Tx) error {
		var folder any
		if name := strings.TrimSpace(in.Folder); name != "" {
			if _, err := tx.ExecContext(ctx, `INSERT INTO folder (kind, name) VALUES ('report', ?) ON CONFLICT DO NOTHING`, name); err != nil {
				return err
			}
			if err := tx.QueryRowContext(ctx, `SELECT id FROM folder WHERE kind = 'report' AND name = ?`, name).Scan(&folder); err != nil {
				return err
			}
		}
		if made == 0 {
			res, err := tx.ExecContext(ctx, `INSERT INTO report (name, folder_id, user_id, object_id, related_field_id, definition, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				in.Name, folder, v.ID, o.ID, related, string(definition), stamp(a.e.Now()), stamp(a.e.Now()))
			if err != nil {
				return err
			}
			made, err = res.LastInsertId()
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE report SET name = ?, folder_id = ?, object_id = ?, related_field_id = ?, definition = ?, updated_at = ? WHERE id = ?`,
			in.Name, folder, o.ID, related, string(definition), stamp(a.e.Now()), made)
		return err
	})
	if err != nil {
		return nil, err
	}
	return a.kept(ctx, v, made)
}

func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05Z") }

func (a *api) name(ctx context.Context, user int64) string {
	name := "someone else"
	a.people.db.QueryRowContext(ctx, `SELECT name FROM _user WHERE id = ?`, user).Scan(&name)
	return name
}

func (a *api) deleteReport(v *engine.Viewer, r *http.Request) (any, error) {
	was, err := a.kept(r.Context(), v, id(r))
	if err != nil {
		return nil, err
	}
	if !was.MayChange {
		return nil, &engine.Error{Status: http.StatusForbidden, Text: map[bool]string{true: "A ready-made report can't be deleted.", false: "This report is " + a.name(r.Context(), was.user) + "’s to delete."}[was.Template != ""]}
	}
	return nil, a.e.Atomic(r.Context(), v, func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM job WHERE kind = 'report_send' AND about IN (SELECT CAST(id AS TEXT) FROM report_schedule WHERE report_id = ?)`, was.ID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM report WHERE id = ?`, was.ID)
		return err
	})
}

// ---- Export.

// formula guards a cell a spreadsheet would run: one that starts with =, +, -, @, a tab or a
// return is written after an apostrophe, and is then text.
func formula(cell string) string {
	if cell != "" && strings.ContainsRune("=+-@\t\r", rune(cell[0])) {
		return "'" + cell
	}
	return cell
}

// column is a column of a report as a person reads it: its label and its field.
func (a *api) column(def *engine.Report, name string) (string, *engine.Field) {
	c := a.e.Catalog()
	o, err := c.Object(def.Object)
	if err != nil {
		return name, nil
	}
	head, rest, dotted := strings.Cut(name, ".")
	switch child, _, down := strings.Cut(def.With, "."); {
	case !dotted:
	case down && head == child:
		if x, err := c.Object(child); err == nil {
			o, name = x, rest
		}
	case o.Field(head) != nil && o.Field(head).Lookup != "":
		if x, err := c.Object(o.Field(head).Lookup); err == nil {
			f := x.Field(rest)
			if f == nil {
				return name, nil
			}
			return o.Field(head).Label + ": " + f.Label, f
		}
	}
	f := o.Field(name)
	if f == nil {
		return name, nil
	}
	return f.Label, f
}

// written is a value as a spreadsheet takes it: money in the currency's own units, a
// picklist by its label, a record by its name, yes or no as TRUE or FALSE.
func (a *api) written(f *engine.Field, row map[string]any, key string) string {
	value := row[key]
	if name, ok := row[key+".name"].(string); ok {
		return formula(name)
	}
	switch v := value.(type) {
	case nil:
		return ""
	case bool:
		return map[bool]string{true: "TRUE", false: "FALSE"}[v]
	case int64:
		return a.figure(kindOf(f), v)
	case float64:
		return a.figure(kindOf(f), v)
	case []string:
		return formula(strings.Join(v, "; "))
	case string:
		if f != nil {
			for _, pv := range f.Values {
				if pv.Value == v {
					return formula(pv.Label)
				}
			}
		}
		return formula(v)
	}
	return formula(fmt.Sprint(value))
}

func kindOf(f *engine.Field) string {
	switch {
	case f == nil:
		return "number"
	case f.Type == "formula":
		return f.FormulaType
	case f.Type == "rollup" && f.Rollup != nil && f.Rollup.Fn != "count":
		return "currency"
	}
	return f.Type
}

// figure is a number as a spreadsheet takes it: money in the currency's own units.
func (a *api) figure(kind string, value any) string {
	switch n := value.(type) {
	case int64:
		if digits := a.e.Catalog().Company.Digits; kind == "currency" {
			return strconv.FormatFloat(float64(n)/math.Pow10(digits), 'f', digits, 64)
		}
		return strconv.FormatInt(n, 10)
	case float64:
		return strconv.FormatFloat(n, 'f', -1, 64)
	case string:
		return formula(n)
	}
	return ""
}

// exportReport streams a report as CSV: its records a page at a time, or with what=figures
// its groups and their figures. The same rows the person sees on the screen, and no others.
func (a *api) exportReport(w http.ResponseWriter, r *http.Request) {
	var v *engine.Viewer
	refused := func(err error) {
		var refusal *engine.Error
		if errors.As(err, &refusal) {
			http.Error(w, refusal.Error(), refusal.Status)
		} else {
			failed(w, r, err, v != nil && v.Admin)
		}
	}
	v, err := a.people.viewer(r)
	if err == nil && v == nil {
		err = &engine.Error{Status: http.StatusUnauthorized, Text: "Sign in to use the CRM."}
	}
	if err != nil {
		refused(err)
		return
	}
	def, from, err := a.asking(v, r)
	if err != nil {
		refused(err)
		return
	}
	name := "report"
	if from != nil {
		name = strings.Map(func(c rune) rune {
			if c == '"' || c == '/' || c == '\\' || c < ' ' {
				return '-'
			}
			return c
		}, from.Name)
	}
	begin := func() *csv.Writer {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.csv"`, name))
		return csv.NewWriter(w)
	}
	if r.URL.Query().Get("what") == "figures" {
		answer, err := a.e.Report(r.Context(), v, def)
		if err == nil && len(answer.Hidden) > 0 {
			err = &engine.Error{Status: http.StatusForbidden, Text: strings.Join(answer.Hidden, ", ") + " is hidden from you, and this report reads it."}
		}
		if err != nil {
			refused(err)
			return
		}
		out := begin()
		var head []string
		for _, l := range answer.Levels {
			head = append(head, l.Label)
		}
		if answer.Across != nil {
			head = append(head, answer.Across.Label)
		}
		head = append(head, "Count")
		for _, m := range answer.Values {
			head = append(head, m.Label)
		}
		out.Write(head)
		line := func(keys []string, cell *engine.Cell) {
			row := append(slices.Clone(keys), strconv.FormatInt(cell.Count, 10))
			for i, value := range cell.Values {
				row = append(row, a.figure(answer.Values[i].Kind, value))
			}
			out.Write(row)
		}
		var walk func(rows []*engine.Bucket, keys []string)
		walk = func(rows []*engine.Bucket, keys []string) {
			for _, b := range rows {
				at := append(slices.Clone(keys), formula(b.Label))
				switch {
				case len(b.Children) > 0:
					walk(b.Children, at)
				case answer.Across != nil:
					for i, cell := range b.Cells {
						if cell != nil {
							line(append(slices.Clone(at), formula(answer.Columns[i].Label)), cell)
						}
					}
				default:
					line(at, &b.Cell)
				}
			}
		}
		if walk(answer.Rows, nil); len(answer.Levels) == 0 {
			line(nil, answer.Totals)
		}
		out.Flush()
		return
	}
	// The records: the first page is read before anything is sent, so a refusal is still a
	// refusal; then a page at a time, each sent as it is read.
	columns := def.Columns
	page, err := a.e.ReportRows(r.Context(), v, def, nil, nil, "", 200)
	if err != nil {
		refused(err)
		return
	}
	if len(page.Records) > 0 {
		// A column of a field hidden from the reader is not one of theirs.
		columns = slices.DeleteFunc(slices.Clone(columns), func(c string) bool { _, ok := page.Records[0][c]; return !ok })
	}
	if len(columns) == 0 && len(page.Records) > 0 {
		for key := range page.Records[0] {
			if key != "id" && key != "_object" && !strings.HasSuffix(key, ".name") && !strings.HasSuffix(key, ".object") {
				columns = append(columns, key)
			}
		}
		slices.Sort(columns)
	}
	out := begin()
	fields, head := make([]*engine.Field, len(columns)), make([]string, len(columns))
	for i, name := range columns {
		head[i], fields[i] = a.column(&def, name)
	}
	out.Write(head)
	for {
		for _, row := range page.Records {
			line := make([]string, len(columns))
			for i, name := range columns {
				line[i] = a.written(fields[i], row, name)
			}
			out.Write(line)
		}
		out.Flush()
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		if page.Next == "" {
			return
		}
		if page, err = a.e.ReportRows(r.Context(), v, def, nil, nil, page.Next, 200); err != nil {
			// Cut short: the file ends here, and says so on its last line.
			out.Write([]string{"The export stopped here: " + err.Error()})
			out.Flush()
			return
		}
	}
}

// ---- Sending on a schedule.

// sending is when a report is sent and to whom: every day, every week on a weekday, or every
// month on its first day, at an hour of the company's day.
type sending struct {
	Every      string  `json:"every"`   // day, week or month
	Hour       int     `json:"hour"`    // 0 to 23
	Weekday    int     `json:"weekday"` // 0 is Sunday; a week's
	Recipients []int64 `json:"recipients"`
	Next       string  `json:"next_at,omitempty"`
	// Mail says a mailbox is connected, so it goes by mail as well as to the bell.
	Mail bool `json:"mail"`
}

func (s sending) cron() string {
	switch s.Every {
	case "week":
		return fmt.Sprintf("0 %d * * %d", s.Hour, s.Weekday)
	case "month":
		return fmt.Sprintf("0 %d 1 * *", s.Hour)
	}
	return fmt.Sprintf("0 %d * * *", s.Hour)
}

// due is the next time a schedule of these three shapes falls after a moment, in a zone.
func due(cron string, after time.Time, zone *time.Location) time.Time {
	part := strings.Fields(cron)
	hour, _ := strconv.Atoi(part[1])
	y, m, d := after.In(zone).Date()
	for i := 0; ; i++ {
		at := time.Date(y, m, d+i, hour, 0, 0, 0, zone)
		if at.After(after) && (part[2] == "*" || strconv.Itoa(at.Day()) == part[2]) && (part[4] == "*" || strconv.Itoa(int(at.Weekday())) == part[4]) {
			return at
		}
	}
}

func (a *api) zone() *time.Location {
	zone, err := time.LoadLocation(a.e.Catalog().Company.Zone)
	if err != nil {
		return time.UTC
	}
	return zone
}

// opens answers whether a person may open a report: it is theirs or in a shared folder, and of
// an object they may read. A report is sent to nobody else.
func (a *api) opens(ctx context.Context, user, report int64) (bool, error) {
	who, err := a.e.People(ctx, user)
	if errors.Is(err, sql.ErrNoRows) || err == nil && who == nil {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	rep, err := a.kept(ctx, who, report)
	if refusal := (*engine.Error)(nil); errors.As(err, &refusal) {
		return false, nil
	}
	return err == nil && a.reads(who)(rep.Object), err
}

// schedule is the person's own schedule for a report, or nothing; and who it may go to.
func (a *api) schedule(v *engine.Viewer, r *http.Request) (any, error) {
	if _, err := a.kept(r.Context(), v, id(r)); err != nil {
		return nil, err
	}
	may := []int64{}
	rows, err := a.people.db.QueryContext(r.Context(), `SELECT id FROM _user WHERE gone_at IS NULL ORDER BY id`)
	if err != nil {
		return nil, err
	}
	var everyone []int64
	for rows.Next() {
		var u int64
		if err := rows.Scan(&u); err != nil {
			rows.Close()
			return nil, err
		}
		everyone = append(everyone, u)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for _, u := range everyone {
		ok, err := a.opens(r.Context(), u, id(r))
		if err != nil {
			return nil, err
		}
		if ok {
			may = append(may, u)
		}
	}
	out := map[string]any{"schedule": nil, "may": may}
	var cron, recipients string
	var sid int64
	err = a.people.db.QueryRowContext(r.Context(), `SELECT id, cron, recipients FROM report_schedule WHERE report_id = ? AND user_id = ?`, id(r), v.ID).Scan(&sid, &cron, &recipients)
	if errors.Is(err, sql.ErrNoRows) {
		return out, a.people.db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM mailbox)`).Scan(new(bool))
	}
	if err != nil {
		return nil, err
	}
	part := strings.Fields(cron)
	s := sending{Every: "day"}
	s.Hour, _ = strconv.Atoi(part[1])
	if part[4] != "*" {
		s.Every = "week"
		s.Weekday, _ = strconv.Atoi(part[4])
	} else if part[2] != "*" {
		s.Every = "month"
	}
	if err := json.Unmarshal([]byte(recipients), &s.Recipients); err != nil {
		return nil, err
	}
	a.people.db.QueryRowContext(r.Context(), `SELECT run_at FROM job WHERE kind = 'report_send' AND about = ?`, strconv.FormatInt(sid, 10)).Scan(&s.Next)
	if err := a.people.db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM mailbox)`).Scan(&s.Mail); err != nil {
		return nil, err
	}
	out["schedule"] = s
	return out, nil
}

// setSchedule sets when the person has a report sent and to whom, or with no body's "every"
// stops it. A report that is its maker's alone goes only to its maker.
func (a *api) setSchedule(v *engine.Viewer, r *http.Request) (any, error) {
	var in sending
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	ctx := r.Context()
	rep, err := a.kept(ctx, v, id(r))
	if err != nil {
		return nil, err
	}
	if in.Every == "" {
		return nil, a.e.Atomic(ctx, v, func(ctx context.Context, tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, `DELETE FROM job WHERE kind = 'report_send' AND about IN (SELECT CAST(id AS TEXT) FROM report_schedule WHERE report_id = ? AND user_id = ?)`, rep.ID, v.ID); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `DELETE FROM report_schedule WHERE report_id = ? AND user_id = ?`, rep.ID, v.ID)
			return err
		})
	}
	switch {
	case !slices.Contains([]string{"day", "week", "month"}, in.Every) || in.Hour < 0 || in.Hour > 23 || in.Weekday < 0 || in.Weekday > 6:
		return nil, &engine.Error{Status: 400, Text: "A report is sent every day, week or month, at an hour from 0 to 23, a week's on a weekday from 0 (Sunday) to 6."}
	case len(in.Recipients) == 0 || len(in.Recipients) > 50:
		return nil, &engine.Error{Status: 400, Text: "Send it to between 1 and 50 people."}
	case rep.Folder == "" && !slices.Equal(in.Recipients, []int64{v.ID}):
		return nil, &engine.Error{Status: 400, Text: "This report is yours alone, so only you could open it. Save it to a shared folder to send it to others."}
	}
	for _, u := range in.Recipients {
		ok, err := a.opens(ctx, u, rep.ID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, &engine.Error{Status: 400, Text: a.name(ctx, u) + " can't open this report, so it isn't sent to them."}
		}
	}
	recipients, _ := json.Marshal(in.Recipients)
	err = a.e.Atomic(ctx, v, func(ctx context.Context, tx *sql.Tx) error {
		for _, u := range in.Recipients {
			var here bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM _user WHERE id = ? AND gone_at IS NULL)`, u).Scan(&here); err != nil || !here {
				return cmp.Or[error](err, &engine.Error{Status: 400, Text: "One of those people is not here any more."})
			}
		}
		var sid int64
		err := tx.QueryRowContext(ctx, `SELECT id FROM report_schedule WHERE report_id = ? AND user_id = ?`, rep.ID, v.ID).Scan(&sid)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			res, err := tx.ExecContext(ctx, `INSERT INTO report_schedule (report_id, user_id, cron, recipients, created_at) VALUES (?, ?, ?, ?, ?)`, rep.ID, v.ID, in.cron(), string(recipients), stamp(a.e.Now()))
			if err != nil {
				return err
			}
			sid, _ = res.LastInsertId()
		case err != nil:
			return err
		default:
			if _, err := tx.ExecContext(ctx, `UPDATE report_schedule SET cron = ?, recipients = ? WHERE id = ?`, in.cron(), string(recipients), sid); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM job WHERE kind = 'report_send' AND about = ?`, strconv.FormatInt(sid, 10)); err != nil {
			return err
		}
		return a.e.Queue(ctx, tx, "report_send", strconv.FormatInt(sid, 10), due(in.cron(), a.e.Now(), a.zone()))
	})
	if err != nil {
		return nil, err
	}
	return a.schedule(v, r)
}

// sendReport is a schedule come due: each person it goes to is told in their bell, with the
// report to open, and a mail to them waits in the outbox for a mailbox to send it. What the
// mail says of the figures is what that person may see; each is told of one sending once.
func (a *api) sendReport(ctx context.Context, j *engine.Job) error {
	sid, _ := strconv.ParseInt(j.About, 10, 64)
	var report, asker int64
	var cron, recipients, name, definition string
	err := a.people.db.QueryRowContext(ctx, `SELECT s.report_id, s.user_id, s.cron, s.recipients, r.name, r.definition FROM report_schedule s JOIN report r ON r.id = s.report_id WHERE s.id = ?`, sid).
		Scan(&report, &asker, &cron, &recipients, &name, &definition)
	if errors.Is(err, sql.ErrNoRows) {
		j.Done = true
		return nil
	}
	if err != nil {
		return err
	}
	var to []int64
	var def engine.Report
	if err := cmp.Or(json.Unmarshal([]byte(recipients), &to), json.Unmarshal([]byte(definition), &def)); err != nil {
		j.Stop = true
		return err
	}
	now := a.e.Now()
	once := fmt.Sprintf("report:%d:%s", sid, now.In(a.zone()).Format("2006-01-02T15"))
	for _, user := range to {
		// Someone who can no longer open it (moved out of the role that reads it, or the report
		// made private since) is sent nothing of it.
		if ok, err := a.opens(ctx, user, report); err != nil || !ok {
			if err != nil {
				return err
			}
			continue
		}
		who, err := a.e.People(ctx, user)
		if err != nil {
			return err
		}
		body := name + "\n"
		if answer, err := a.e.Report(ctx, who, def); err == nil && len(answer.Hidden) == 0 {
			body += fmt.Sprintf("\n%d %s", answer.Count, answer.Noun[map[bool]int{true: 0, false: 1}[answer.Count == 1]])
			for i, m := range answer.Values {
				if len(answer.Apart) == 0 {
					body += fmt.Sprintf("\n%s: %s", m.Label, a.figure(m.Kind, answer.Totals.Values[i]))
				}
				// Open, won and lost each alone: one figure over all three would be none of them.
				for _, part := range answer.Apart {
					body += fmt.Sprintf("\n%s, %s: %s", m.Label, map[string]string{"open": "open", "won": "won", "lost": "lost"}[part.Tone], a.figure(m.Kind, part.Values[i]))
				}
			}
			body += "\n"
		}
		body += fmt.Sprintf("\nOpen it: /reports/%d\n", report)
		err = a.e.Atomic(ctx, nil, func(ctx context.Context, tx *sql.Tx) error {
			res, err := tx.ExecContext(ctx, `INSERT INTO notification (user_id, kind, report_id, actor_id, body, once, created_at) VALUES (?, 'report', ?, ?, '', ?, ?)
				ON CONFLICT (user_id, once) WHERE once IS NOT NULL DO NOTHING`, user, report, map[bool]any{true: nil, false: asker}[asker == user], once, stamp(now))
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return nil
			}
			notice, _ := res.LastInsertId()
			_, err = tx.ExecContext(ctx, `INSERT INTO outbox (purpose, user_id, to_addresses, subject, body, notification_id, created_at, send_at) VALUES ('report', ?, json_array(?), ?, ?, ?, ?, ?)`,
				asker, who.Email, name, body, notice, stamp(now), stamp(now))
			return err
		})
		if err != nil {
			return err
		}
		a.e.Changed(engine.Event{Object: "notification", ID: user})
	}
	j.Next = due(cron, now, a.zone())
	return nil
}

// ---- Dashboards.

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
func (a *api) dashboards(v *engine.Viewer, r *http.Request) (any, error) {
	rows, err := a.people.db.QueryContext(r.Context(), `SELECT `+boardColumns+` WHERE d.folder_id IS NOT NULL OR d.user_id = ? ORDER BY d.template IS NULL, d.id`, v.ID)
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
func (a *api) dashboard(v *engine.Viewer, r *http.Request) (any, error) {
	ctx := r.Context()
	b, err := scanBoard(v, a.people.db.QueryRowContext(ctx, `SELECT `+boardColumns+` WHERE d.id = ? AND (d.folder_id IS NOT NULL OR d.user_id = ?)`, id(r), v.ID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, &engine.Error{Status: http.StatusNotFound, Text: "There's no such dashboard, or it is someone's own."}
	}
	if err != nil {
		return nil, err
	}
	rows, err := a.people.db.QueryContext(ctx, `SELECT id, report_id, title, chart, width, height FROM dashboard_tile WHERE dashboard_id = ? ORDER BY position, id`, b.ID)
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
func (a *api) saveDashboard(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Name   string  `json:"name"`
		Folder string  `json:"folder"`
		Tiles  []*tile `json:"tiles"`
	}
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	if in.Name = strings.TrimSpace(in.Name); in.Name == "" || len(in.Name) > 120 {
		return nil, &engine.Error{Status: 400, Text: "Give the dashboard a name, of 120 letters at most."}
	}
	if len(in.Tiles) > 24 {
		return nil, &engine.Error{Status: 400, Text: "A dashboard has 24 tiles at most."}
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
	made := id(r)
	err := a.e.Atomic(ctx, v, func(ctx context.Context, tx *sql.Tx) error {
		var folder any
		if name := strings.TrimSpace(in.Folder); name != "" {
			if _, err := tx.ExecContext(ctx, `INSERT INTO folder (kind, name) VALUES ('dashboard', ?) ON CONFLICT DO NOTHING`, name); err != nil {
				return err
			}
			if err := tx.QueryRowContext(ctx, `SELECT id FROM folder WHERE kind = 'dashboard' AND name = ?`, name).Scan(&folder); err != nil {
				return err
			}
		}
		if made == 0 {
			res, err := tx.ExecContext(ctx, `INSERT INTO dashboard (name, folder_id, user_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`, in.Name, folder, v.ID, stamp(a.e.Now()), stamp(a.e.Now()))
			if err != nil {
				return err
			}
			made, _ = res.LastInsertId()
		} else {
			if err := a.mayChangeBoard(ctx, tx, v, made); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `UPDATE dashboard SET name = ?, folder_id = ?, updated_at = ? WHERE id = ?`, in.Name, folder, stamp(a.e.Now()), made); err != nil {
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

func (a *api) mayChangeBoard(ctx context.Context, tx *sql.Tx, v *engine.Viewer, board int64) error {
	var user sql.NullInt64
	var shared bool
	err := tx.QueryRowContext(ctx, `SELECT user_id, folder_id IS NOT NULL FROM dashboard WHERE id = ?`, board).Scan(&user, &shared)
	switch {
	case errors.Is(err, sql.ErrNoRows) || err == nil && !shared && user.Int64 != v.ID:
		return &engine.Error{Status: http.StatusNotFound, Text: "There's no such dashboard, or it is someone's own."}
	case err != nil:
		return err
	case user.Int64 != v.ID && !v.Admin:
		return &engine.Error{Status: http.StatusForbidden, Text: "This dashboard is its maker's or an Admin's to change: make your own from its reports."}
	}
	return nil
}

func (a *api) deleteDashboard(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.e.Atomic(r.Context(), v, func(ctx context.Context, tx *sql.Tx) error {
		if err := a.mayChangeBoard(ctx, tx, v, id(r)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM dashboard WHERE id = ?`, id(r))
		return err
	})
}

// addTile puts a report on a dashboard, after the tiles it has.
func (a *api) addTile(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Report int64 `json:"report_id"`
	}
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	rep, err := a.kept(r.Context(), v, in.Report)
	if err != nil {
		return nil, err
	}
	var shared bool
	if err := a.people.db.QueryRowContext(r.Context(), `SELECT folder_id IS NOT NULL FROM dashboard WHERE id = ?`, id(r)).Scan(&shared); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if shared && rep.Folder == "" {
		return nil, &engine.Error{Status: 400, Text: "This report is yours alone, and the dashboard is shared: save the report to a shared folder first."}
	}
	return nil, a.e.Atomic(r.Context(), v, func(ctx context.Context, tx *sql.Tx) error {
		if err := a.mayChangeBoard(ctx, tx, v, id(r)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO dashboard_tile (dashboard_id, report_id, position) SELECT ?, ?, coalesce(max(position), -1) + 1 FROM dashboard_tile WHERE dashboard_id = ?`, id(r), rep.ID, id(r))
		return err
	})
}
