package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/i18n"
)

// Each run of a company's own AI agent filling company data, as its page shows it: who asked,
// through which agent, what for, and each record it looked at, with what it filled and from
// which pages, what it skipped and why, and the companies it was unsure of, waiting for the
// person to choose. Undo takes back a value, a record's values or the whole run; each reader
// sees only the records they may read, and the values of the fields they may see.

// EnrichRun is a run as its page shows it.
type EnrichRun struct {
	ID       int64          `json:"id"`
	UserID   int64          `json:"user_id"`
	UserName *string        `json:"user_id.name"`
	Through  *string        `json:"through"`
	Asked    string         `json:"asked"`
	Planned  *int64         `json:"planned"`
	Started  string         `json:"started_at"`
	Worked   string         `json:"worked_at"`
	Working  bool           `json:"is_working"`
	Counts   map[string]int `json:"counts"`
	Lines    []EnrichLine   `json:"lines,omitempty"`
	hidden   int
}

// EnrichLine is one record a run looked at, and how it stands: filled, skipped or unsure.
type EnrichLine struct {
	ID        int64          `json:"id"`
	Object    string         `json:"object"`
	Record    int64          `json:"record_id"`
	Name      any            `json:"name"`
	Company   any            `json:"company,omitempty"`
	State     string         `json:"state"`
	Reason    string         `json:"reason,omitempty"`
	Kept      []string       `json:"kept"`
	Values    []EnrichValue  `json:"values"`
	Domains   []EnrichDomain `json:"domains"`
	Sources   []string       `json:"sources"`
	Matches   []CompanyMatch `json:"matches,omitempty"`
	Looked    string         `json:"looked_at"`
	DecidedBy *string        `json:"decided_by.name,omitempty"`
	DecidedAt *string        `json:"decided_at,omitempty"`
	MayChange bool           `json:"may_change"`
	Undoable  bool           `json:"can_undo"`
}

// EnrichValue is one value a run filled: what it is, what was there before when it replaced
// something, and whether it is still the record's (in), was taken back (undone), or was
// changed since (changed).
type EnrichValue struct {
	ID      int64  `json:"id"`
	Field   string `json:"field"`
	Value   any    `json:"value"`
	Name    any    `json:"value.name,omitempty"`
	Old     any    `json:"old_value"`
	OldName any    `json:"old_value.name,omitempty"`
	State   string `json:"state"`
	At      string `json:"at"`
}

// EnrichDomain is an email domain a run added to an account, and whether the account still has it.
type EnrichDomain struct {
	Domain string `json:"domain"`
	There  bool   `json:"is_there"`
}

// Undone is what an Undo took back, and how many values it left because they were changed
// since or are not the viewer's to change.
type Undone struct {
	Undone int   `json:"undone"`
	Left   int   `json:"left"`
	Run    int64 `json:"run"`
}

// AgentValue is a value on a record that an agent filled and that is still the record's: the
// field, the run, through which agent and for whom, when, the pages it came from, and who
// chose the company when the agent was unsure of it.
type AgentValue struct {
	Field     string   `json:"field"`
	Value     int64    `json:"value_id"`
	Line      int64    `json:"line_id"`
	Run       int64    `json:"run"`
	Through   *string  `json:"through"`
	UserName  *string  `json:"user_id.name"`
	At        string   `json:"at"`
	Sources   []string `json:"sources"`
	DecidedBy *string  `json:"decided_by.name,omitempty"`
}

// run is the run a fill is part of: the one it names, which must be the person's; else, unless
// it says what was asked, the person's last through this agent within the hour; else a new one.
func (w *work) run(found CompanyData) (int64, error) {
	var id int64
	err := sql.ErrNoRows
	switch {
	case found.Run != 0:
		err = w.Tx.QueryRowContext(w.Ctx, `SELECT id FROM enrichment_run WHERE id = ? AND user_id = ?`, found.Run, w.Me()).Scan(&id)
		if err == sql.ErrNoRows {
			return 0, base.RefusingOn("run", i18n.T("enrich.no_run", "There’s no run {run} of yours: leave run out to start one.", "run", found.Run))
		}
	case strings.TrimSpace(found.Asked) == "":
		err = w.Tx.QueryRowContext(w.Ctx, `SELECT id FROM enrichment_run WHERE user_id = ? AND through IS ? AND worked_at > ? ORDER BY worked_at DESC, id DESC LIMIT 1`,
			w.Me(), w.Through(), w.e.Now().Add(-time.Hour).UTC().Format(base.Stamp)).Scan(&id)
	}
	planned := sql.NullInt64{Int64: found.Planned, Valid: found.Planned > 0}
	switch err {
	case sql.ErrNoRows:
		err = w.Tx.QueryRowContext(w.Ctx, `INSERT INTO enrichment_run (user_id, through, asked, planned, started_at, worked_at) VALUES (?, ?, ?, ?, ?, ?) RETURNING id`,
			w.Me(), w.Through(), strings.TrimSpace(found.Asked), planned, w.Now, w.Now).Scan(&id)
	case nil:
		err = w.Exec(`UPDATE enrichment_run SET worked_at = ?, planned = coalesce(?, planned) WHERE id = ?`, w.Now, planned, id)
	}
	w.Events = append(w.Events, base.Event{Object: "enrichment", ID: id})
	return id, err
}

// line notes how a record stands in its run, with the values filled: a second fill of it in
// the same run adds to the first, and a record filled once stays filled.
func (w *work) line(out *Filled, record int64, reason string, sources []string, matches []CompanyMatch) error {
	var id int64
	var state, kept, domains, had string
	err := w.Tx.QueryRowContext(w.Ctx, `SELECT id, state, kept, domains, sources FROM enrichment_line WHERE run_id = ? AND record_id = ?`, out.Run, record).Scan(&id, &state, &kept, &domains, &had)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	now := out.State
	if state == "filled" {
		now = "filled"
	}
	var offered any
	if len(matches) > 0 {
		offered = asJSON(matches)
	}
	if len(out.Filled)+len(out.Domains) == 0 {
		sources = nil
	}
	k, d, s := asJSON(union(listOf(kept), out.Kept)), asJSON(union(listOf(domains), out.Domains)), asJSON(union(listOf(had), sources))
	if err == sql.ErrNoRows {
		err = w.Tx.QueryRowContext(w.Ctx, `INSERT INTO enrichment_line (run_id, record_id, state, reason, kept, domains, sources, matches, looked_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
			out.Run, record, now, reason, k, d, s, offered, w.Now).Scan(&id)
	} else {
		err = w.Exec(`UPDATE enrichment_line SET state = ?, reason = ?, kept = ?, domains = ?, sources = ?, matches = coalesce(?, matches), looked_at = ? WHERE id = ?`,
			now, reason, k, d, s, offered, w.Now, id)
	}
	if err != nil {
		return err
	}
	for _, change := range out.changes {
		if err := w.Exec(`INSERT INTO enrichment_value (line_id, change_id) VALUES (?, ?)`, id, change); err != nil {
			return err
		}
	}
	return nil
}

// agents are what a person's own AI does with leads: enrichment, prospecting and its playbook.
func (e *Engine) agents() {
	e.Undone(func(w *base.Work, change int64) error { return e.with(w).undone(change) })
	for _, name := range []string{"enrichment", "prospect", "playbook"} {
		e.Signal(name, false)
	}
}

// undone marks a line of history taken back: if it was a value an agent filled, its run's
// page says so.
func (w *work) undone(change int64) error {
	var run int64
	err := w.Tx.QueryRowContext(w.Ctx, `UPDATE enrichment_value SET undone_at = ?1 WHERE change_id = ?2 AND undone_at IS NULL
		RETURNING (SELECT run_id FROM enrichment_line WHERE id = line_id)`, w.Now, change).Scan(&run)
	if err == sql.ErrNoRows {
		return nil
	}
	w.Events = append(w.Events, base.Event{Object: "enrichment", ID: run})
	return err
}

// EnrichRuns are the runs the viewer may see, newest first: their own, and any that looked at
// a record they may read, each counting only those records.
func (e *Engine) EnrichRuns(ctx context.Context, v *base.Viewer) ([]*EnrichRun, error) {
	runs, err := e.runRows(ctx, "1")
	if err != nil || len(runs) == 0 {
		return []*EnrichRun{}, err
	}
	ids := make([]int64, len(runs))
	for i, r := range runs {
		ids[i] = r.ID
	}
	lines, err := e.lineRows(ctx, "l.run_id IN ("+base.Ints(ids)+")")
	if err != nil {
		return nil, err
	}
	read, err := e.readLines(ctx, v, lines, nil)
	if err != nil {
		return nil, err
	}
	byID := map[int64]*EnrichRun{}
	for _, r := range runs {
		byID[r.ID] = r
	}
	for _, l := range lines {
		if read[l.record] == nil {
			byID[l.run].hidden++
		} else {
			byID[l.run].Counts[l.state]++
		}
	}
	out := []*EnrichRun{}
	for _, r := range runs {
		if r.seen(v) {
			out = append(out, r)
		}
	}
	return out, nil
}

// seen says the viewer may see the run, and hides what it was asked when it names records
// they may not read.
func (r *EnrichRun) seen(v *base.Viewer) bool {
	mine := v != nil && v.ID == r.UserID
	if r.hidden > 0 && !mine {
		r.Asked = ""
	}
	return mine || r.Counts["filled"]+r.Counts["skipped"]+r.Counts["unsure"] > 0
}

// EnrichRun is one run, with each record of it the viewer may read, the newest first.
func (e *Engine) EnrichRun(ctx context.Context, v *base.Viewer, id int64) (*EnrichRun, error) {
	runs, err := e.runRows(ctx, "r.id = ?", id)
	if err != nil {
		return nil, err
	}
	nothing := base.Refusing(404, i18n.T("enrich.no_such_run", "There’s no such run, or none of what it looked at is yours to see."))
	if len(runs) == 0 {
		return nil, nothing
	}
	run, c := runs[0], e.Catalog()
	lines, err := e.lineRows(ctx, "l.run_id = ?", id)
	if err != nil {
		return nil, err
	}
	type kept struct {
		id, line, field int64
		old, now        any
		at              string
		undone          bool
	}
	var values []kept
	err = base.Each(ctx, e.DB(), `SELECT ev.id, ev.line_id, h.field_id, h.old_value, h.new_value, h.changed_at, ev.undone_at IS NOT NULL
		FROM enrichment_value ev JOIN enrichment_line l ON l.id = ev.line_id JOIN field_history h ON h.id = ev.change_id WHERE l.run_id = ? ORDER BY h.id`, []any{id}, func(rows *sql.Rows) error {
		var k kept
		err := rows.Scan(&k.id, &k.line, &k.field, &k.old, &k.now, &k.at, &k.undone)
		values = append(values, k)
		return err
	})
	if err != nil {
		return nil, err
	}
	asked := map[string][]string{}
	for _, k := range values {
		if f := c.FieldByID[k.field]; f != nil && e.Access.Field(v, f) != "hidden" {
			asked[f.Object.Name] = append(asked[f.Object.Name], f.Name)
		}
	}
	read, err := e.readLines(ctx, v, lines, asked)
	if err != nil {
		return nil, err
	}
	there := map[int64][]string{}
	var accounts []int64
	for _, l := range lines {
		if read[l.record] != nil && l.object == "account" && l.domains != "[]" {
			accounts = append(accounts, l.record)
		}
	}
	seesDomains := e.Access.Field(v, c.ByName["account"].Field("website")) != "hidden"
	if len(accounts) > 0 && seesDomains {
		err := base.Each(ctx, e.DB(), `SELECT account_id, domain FROM account_domain WHERE account_id IN (`+base.Ints(accounts)+`)`, nil, func(rows *sql.Rows) error {
			var a int64
			var d string
			err := rows.Scan(&a, &d)
			there[a] = append(there[a], d)
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	byLine := map[int64]*EnrichLine{}
	for _, l := range lines {
		r := read[l.record]
		if r == nil {
			run.hidden++
			continue
		}
		may, _ := r["_may"].(map[string]bool)
		one := EnrichLine{ID: l.id, Object: l.object, Record: l.record, Name: r["name"], Company: r["company"], State: l.state, Reason: l.reason, Kept: shownFields(e, v, c.ByName[l.object], listOf(l.kept)),
			Values: []EnrichValue{}, Domains: []EnrichDomain{}, Sources: listOf(l.sources), Looked: l.looked, MayChange: may["change"]}
		if l.decidedAt.Valid {
			one.DecidedBy, one.DecidedAt = maybe(l.decidedName), &l.decidedAt.String
		}
		if seesDomains {
			for _, d := range listOf(l.domains) {
				one.Domains = append(one.Domains, EnrichDomain{d, slices.Contains(there[l.record], d)})
			}
		}
		if l.matches.Valid {
			var offered []CompanyMatch
			json.Unmarshal([]byte(l.matches.String), &offered)
			for _, m := range offered {
				m.Values = e.visible(v, c, c.ByName[l.object], m.Values)
				if !seesDomains {
					m.Domains = nil
				}
				one.Matches = append(one.Matches, m)
			}
		}
		run.Counts[l.state]++
		run.Lines = append(run.Lines, one)
	}
	for i := range run.Lines {
		byLine[run.Lines[i].ID] = &run.Lines[i]
	}
	for _, k := range values {
		l, f := byLine[k.line], c.FieldByID[k.field]
		if l == nil || f == nil || e.Access.Field(v, f) == "hidden" {
			continue
		}
		now, _ := c.Value(f, k.now, true)
		old, _ := c.Value(f, k.old, true)
		value := EnrichValue{ID: k.id, Field: f.Name, Value: base.Shown(f, now), Old: base.Shown(f, old), At: k.at, State: "in"}
		current := read[l.Record][f.Name]
		switch {
		case k.undone:
			value.State = "undone"
		case !sameAs(current, value.Value):
			value.State = "changed"
		case f.Target != nil:
			value.Name = read[l.Record][f.Name+".name"]
		}
		if value.State == "in" && l.MayChange {
			l.Undoable = true
		}
		l.Values = append(l.Values, value)
	}
	for i := range run.Lines {
		l := &run.Lines[i]
		l.Undoable = l.Undoable || l.MayChange && slices.ContainsFunc(l.Domains, func(d EnrichDomain) bool { return d.There })
	}
	if !run.seen(v) {
		return nil, nothing
	}
	return run, nil
}

// working is how long after its last fill a run is said to be working: an agent takes a minute
// or so a record.
const working = 3 * time.Minute

// runRows are runs as they are kept, the last worked first.
func (e *Engine) runRows(ctx context.Context, where string, args ...any) ([]*EnrichRun, error) {
	var out []*EnrichRun
	err := base.Each(ctx, e.DB(), `SELECT r.id, r.user_id, u.name, r.through, r.asked, r.planned, r.started_at, r.worked_at FROM enrichment_run r LEFT JOIN _user u ON u.id = r.user_id
		WHERE `+where+` ORDER BY r.worked_at DESC, r.id DESC LIMIT 100`, args, func(rows *sql.Rows) error {
		r := &EnrichRun{Counts: map[string]int{"filled": 0, "skipped": 0, "unsure": 0}}
		var name sql.NullString
		err := rows.Scan(&r.ID, &r.UserID, &name, &r.Through, &r.Asked, &r.Planned, &r.Started, &r.Worked)
		r.UserName, r.Working = maybe(name), r.Worked > e.Now().Add(-working).UTC().Format(base.Stamp)
		out = append(out, r)
		return err
	})
	return out, err
}

// lineRow is a line of a run as it is kept, with its record's object.
type lineRow struct {
	id, run, record                               int64
	object, state, reason, kept, domains, sources string
	looked                                        string
	matches, decidedName, decidedAt               sql.NullString
}

func (e *Engine) lineRows(ctx context.Context, where string, args ...any) ([]lineRow, error) {
	var out []lineRow
	err := base.Each(ctx, e.DB(), `SELECT l.id, l.run_id, l.record_id, o.name, l.state, l.reason, l.kept, l.domains, l.sources, l.looked_at, l.matches, u.name, l.decided_at
		FROM enrichment_line l JOIN record rr ON rr.id = l.record_id JOIN _object o ON o.id = rr.object_id LEFT JOIN _user u ON u.id = l.decided_by
		WHERE `+where+` ORDER BY l.looked_at DESC, l.id DESC`, args, func(rows *sql.Rows) error {
		var l lineRow
		err := rows.Scan(&l.id, &l.run, &l.record, &l.object, &l.state, &l.reason, &l.kept, &l.domains, &l.sources, &l.looked, &l.matches, &l.decidedName, &l.decidedAt)
		out = append(out, l)
		return err
	})
	return out, err
}

// readLines reads the records the lines are about that the viewer may read, through the
// builder, with each one's name (a lead's company too) and the fields asked of each object.
func (e *Engine) readLines(ctx context.Context, v *base.Viewer, lines []lineRow, asked map[string][]string) (map[int64]map[string]any, error) {
	c := e.Catalog()
	ids := map[string][]int64{}
	for _, l := range lines {
		if !slices.Contains(ids[l.object], l.record) {
			ids[l.object] = append(ids[l.object], l.record)
		}
	}
	out := map[int64]map[string]any{}
	for object, all := range ids {
		o := c.ByName[object]
		fields := []string{"id"}
		for _, name := range append([]string{"name", "company"}, asked[object]...) {
			if f := o.Field(name); f != nil && e.Access.Field(v, f) != "hidden" && !slices.Contains(fields, name) {
				fields = append(fields, name)
			}
		}
		for len(all) > 0 {
			n := min(len(all), 200)
			in := make([]any, n)
			for i, id := range all[:n] {
				in[i] = id
			}
			page, err := e.ListIn(ctx, e.DB(), c, v, base.Query{Object: object, Fields: fields, Filters: []base.Filter{{Field: "id", Op: "in", Value: in}}, Limit: 200})
			if err != nil {
				return nil, err
			}
			for _, r := range page.Records {
				out[r["id"].(int64)] = r
			}
			all = all[n:]
		}
	}
	return out, nil
}

// lineOf is one line of a run, about a record the viewer may read.
func (e *Engine) lineOf(ctx context.Context, v *base.Viewer, id int64) (*lineRow, error) {
	lines, err := e.lineRows(ctx, "l.id = ?", id)
	if err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		return nil, base.Refusing(404, i18n.T("enrich.no_line", "There’s no such record in a run, or it isn’t yours to see."))
	}
	if _, err := e.Get(ctx, v, lines[0].object, lines[0].record, []string{"id"}); err != nil {
		return nil, base.Refusing(404, i18n.T("enrich.no_line", "There’s no such record in a run, or it isn’t yours to see."))
	}
	return &lines[0], nil
}

// UndoFilled takes back one value an agent filled, as Undo in the record's history does, and
// answers its run.
func (e *Engine) UndoFilled(ctx context.Context, v *base.Viewer, value int64) (int64, error) {
	var run, change, record int64
	var object string
	var undone bool
	err := e.DB().QueryRowContext(ctx, `SELECT l.run_id, ev.change_id, h.record_id, o.name, ev.undone_at IS NOT NULL FROM enrichment_value ev
		JOIN enrichment_line l ON l.id = ev.line_id JOIN field_history h ON h.id = ev.change_id JOIN record r ON r.id = h.record_id JOIN _object o ON o.id = r.object_id
		WHERE ev.id = ?`, value).Scan(&run, &change, &record, &object, &undone)
	if err == sql.ErrNoRows {
		return 0, base.Refusing(404, i18n.T("enrich.no_value", "There’s no such value to take back."))
	} else if err != nil {
		return 0, err
	}
	if _, err := e.Get(ctx, v, object, record, []string{"id"}); err != nil {
		return 0, base.Refusing(404, i18n.T("enrich.no_value", "There’s no such value to take back."))
	}
	if undone {
		return 0, base.Refusing(409, i18n.T("enrich.undone_already", "This value was taken back already."))
	}
	return run, e.Undo(ctx, v, object, record, change)
}

// UndoLine takes back what a run filled on one record: each value still the record's, and the
// email domains it added that the account still has.
func (e *Engine) UndoLine(ctx context.Context, v *base.Viewer, line int64) (*Undone, error) {
	l, err := e.lineOf(ctx, v, line)
	if err != nil {
		return nil, err
	}
	return e.undoLines(ctx, v, l.run, []lineRow{*l})
}

// UndoRun takes back what a run filled on every record of it the viewer may change; what was
// changed since, or is not theirs to change, is left and counted.
func (e *Engine) UndoRun(ctx context.Context, v *base.Viewer, run int64) (*Undone, error) {
	got, err := e.EnrichRun(ctx, v, run)
	if err != nil {
		return nil, err
	}
	lines, err := e.lineRows(ctx, "l.run_id = ?", run)
	if err != nil {
		return nil, err
	}
	lines = slices.DeleteFunc(lines, func(l lineRow) bool {
		return !slices.ContainsFunc(got.Lines, func(seen EnrichLine) bool { return seen.ID == l.id })
	})
	return e.undoLines(ctx, v, run, lines)
}

func (e *Engine) undoLines(ctx context.Context, v *base.Viewer, run int64, lines []lineRow) (*Undone, error) {
	out := &Undone{Run: run}
	for _, l := range lines {
		var changes []int64
		err := base.Each(ctx, e.DB(), `SELECT change_id FROM enrichment_value WHERE line_id = ? AND undone_at IS NULL ORDER BY change_id DESC`, []any{l.id}, func(rows *sql.Rows) error {
			var change int64
			err := rows.Scan(&change)
			changes = append(changes, change)
			return err
		})
		if err != nil {
			return nil, err
		}
		for _, change := range changes {
			if err := e.Undo(ctx, v, l.object, l.record, change); base.TurnedDown(err) {
				out.Left++
			} else if err != nil {
				return nil, err
			} else {
				out.Undone++
			}
		}
		if domains := listOf(l.domains); l.object == "account" && len(domains) > 0 {
			n, err := e.undoDomains(ctx, v, l, domains)
			if base.TurnedDown(err) {
				out.Left++
			} else if err != nil {
				return nil, err
			}
			out.Undone += n
		}
	}
	return out, nil
}

// undoDomains takes off an account the email domains a run added that it still has.
func (e *Engine) undoDomains(ctx context.Context, v *base.Viewer, l lineRow, domains []string) (n int, err error) {
	err = e.write(ctx, v, func(w *work) error {
		o, _, err := w.Mine("account", l.record)
		if err != nil {
			return err
		}
		if e.Access.Field(v, o.Field("website")) != "" {
			return base.Refusing(403, i18n.T("enrich.domains_theirs", "You can’t change this account’s domains."))
		}
		res, err := w.Tx.ExecContext(w.Ctx, `DELETE FROM account_domain WHERE account_id = ? AND domain IN (SELECT value FROM json_each(?))`, l.record, asJSON(domains))
		if err != nil {
			return err
		}
		gone, _ := res.RowsAffected()
		if n = int(gone); n > 0 {
			w.Events = append(w.Events, base.Event{Object: "account", ID: l.record}, base.Event{Object: "enrichment", ID: l.run})
		}
		return nil
	})
	return n, err
}

// TakeMatch fills a record, as the viewer, with what the agent found for the nth company it
// was unsure the record is: the person chose it.
func (e *Engine) TakeMatch(ctx context.Context, v *base.Viewer, line int64, n int) (*Filled, error) {
	l, err := e.lineOf(ctx, v, line)
	if err != nil {
		return nil, err
	}
	var offered []CompanyMatch
	json.Unmarshal([]byte(l.matches.String), &offered)
	switch {
	case l.state != "unsure":
		return nil, base.Refusing(409, i18n.T("enrich.decided", "This company was decided already."))
	case n < 0 || n >= len(offered):
		return nil, base.RefusingOn("match", i18n.T("enrich.no_match", "Choose one of the companies offered."))
	}
	m, c := offered[n], e.Catalog()
	o := c.ByName[l.object]
	if err := e.found(v, o, m.Values, m.Domains, m.Sources); err != nil {
		return nil, err
	}
	out := &Filled{Filled: []string{}, Kept: []string{}, Domains: []string{}, Run: l.run}
	err = e.write(ctx, v, func(w *work) error {
		_, old, err := w.Mine(o.Name, l.record)
		if err != nil {
			return err
		}
		if err := w.fill(o, l.record, old, m.Values, m.Domains, m.Sources, false, out); err != nil {
			return err
		}
		out.State = "skipped"
		if len(out.Filled)+len(out.Domains) > 0 {
			out.State = "filled"
		}
		if err := w.line(out, l.record, "", m.Sources, nil); err != nil {
			return err
		}
		w.Events = append(w.Events, base.Event{Object: "enrichment", ID: l.run})
		return w.Exec(`UPDATE enrichment_line SET decided_by = ?, decided_at = ? WHERE id = ?`, w.Me(), w.Now, l.id)
	})
	out.RunURL = e.Address(fmt.Sprint("/company-data/", l.run))
	return out, err
}

// RejectMatch says the record is none of the companies the agent was unsure of: it is
// skipped, and stays as it was. It answers the run.
func (e *Engine) RejectMatch(ctx context.Context, v *base.Viewer, line int64) (int64, error) {
	l, err := e.lineOf(ctx, v, line)
	if err != nil {
		return 0, err
	}
	if l.state != "unsure" {
		return 0, base.Refusing(409, i18n.T("enrich.decided", "This company was decided already."))
	}
	return l.run, e.write(ctx, v, func(w *work) error {
		if _, _, err := w.Mine(l.object, l.record); err != nil {
			return err
		}
		w.Events = append(w.Events, base.Event{Object: "enrichment", ID: l.run})
		return w.Exec(`UPDATE enrichment_line SET state = 'skipped', decided_by = ?, decided_at = ? WHERE id = ?`, w.Me(), w.Now, l.id)
	})
}

// FilledOn is what agents filled on a record that is still its value, newest first, of the
// fields the viewer may see: each with its run and the pages it came from.
func (e *Engine) FilledOn(ctx context.Context, v *base.Viewer, object string, id int64) ([]AgentValue, error) {
	if err := e.IsRecord(ctx, v, object, id); err != nil {
		return nil, err
	}
	rec, err := e.Get(ctx, v, object, id, nil)
	if err != nil {
		return nil, err
	}
	c, out, seen := e.Catalog(), []AgentValue{}, map[string]bool{}
	err = base.Each(ctx, e.DB(), `SELECT ev.id, l.id, l.run_id, r.through, u.name, h.field_id, h.new_value, h.changed_at, l.sources, du.name
		FROM enrichment_value ev JOIN enrichment_line l ON l.id = ev.line_id JOIN enrichment_run r ON r.id = l.run_id JOIN field_history h ON h.id = ev.change_id
		LEFT JOIN _user u ON u.id = r.user_id LEFT JOIN _user du ON du.id = l.decided_by
		WHERE l.record_id = ? AND ev.undone_at IS NULL ORDER BY h.id DESC`, []any{id}, func(rows *sql.Rows) error {
		var a AgentValue
		var field int64
		var now any
		var sources string
		var by, decided sql.NullString
		if err := rows.Scan(&a.Value, &a.Line, &a.Run, &a.Through, &by, &field, &now, &a.At, &sources, &decided); err != nil {
			return err
		}
		f := c.FieldByID[field]
		if f == nil || seen[f.Name] || e.Access.Field(v, f) == "hidden" {
			return nil
		}
		seen[f.Name] = true
		if stored, _ := c.Value(f, now, true); sameAs(rec[f.Name], base.Shown(f, stored)) {
			a.Field, a.UserName, a.Sources, a.DecidedBy = f.Name, maybe(by), listOf(sources), maybe(decided)
			out = append(out, a)
		}
		return nil
	})
	return out, err
}

// visible are the values of fields the viewer may see.
func (e *Engine) visible(v *base.Viewer, c *base.Catalog, o *base.Object, values map[string]any) map[string]any {
	out := map[string]any{}
	for name, value := range values {
		if f := o.Field(name); f != nil && e.Access.Field(v, f) != "hidden" {
			out[name] = value
		}
	}
	return out
}

// shownFields are the names of fields the viewer may see; domains, which stand for the website, with them.
func shownFields(e *Engine, v *base.Viewer, o *base.Object, names []string) []string {
	out := []string{}
	for _, name := range names {
		if f := o.Field(name); name == "domains" && e.Access.Field(v, o.Field("website")) != "hidden" || f != nil && e.Access.Field(v, f) != "hidden" {
			out = append(out, name)
		}
	}
	return out
}

// sameAs says a value read for a screen is one the history keeps: a number read whole or not.
func sameAs(a, b any) bool { return base.Same(a, b) || fmt.Sprint(a) == fmt.Sprint(b) }

func maybe(s sql.NullString) *string {
	if !s.Valid {
		return nil
	}
	return &s.String
}

func asJSON(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

func listOf(raw string) []string {
	out := []string{}
	json.Unmarshal([]byte(raw), &out)
	return out
}

// union is a list with another's items it lacks after it.
func union(a, b []string) []string {
	out := append([]string{}, a...)
	for _, x := range b {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}
