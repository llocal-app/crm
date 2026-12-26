package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
)

type Run struct {
	ID        int64          `json:"id"`
	Flow      int64          `json:"flow_id"`
	FlowName  string         `json:"flow"`
	Version   int            `json:"version"`
	Record    *int64         `json:"record_id"`
	Object    string         `json:"object,omitempty"`
	Name      string         `json:"name,omitempty"`
	State     string         `json:"state"`
	Outcome   string         `json:"outcome,omitempty"`
	Worked    int64          `json:"worked_ms"`
	Next      int            `json:"next_step"`
	Count     int            `json:"step_count"`
	WakeAt    *string        `json:"wake_at"`
	Approval  *int64         `json:"approval_id"`
	Depth     int            `json:"depth"`
	Error     string         `json:"error,omitempty"`
	Fix       string         `json:"fix,omitempty"`
	CanRetry  bool           `json:"can_retry"`
	Blocked   string         `json:"retry_blocked,omitempty"`
	StartedAt string         `json:"started_at"`
	EndedAt   *string        `json:"ended_at"`
	Steps     []Done         `json:"steps"`
	Inner     []int          `json:"inner_steps,omitempty"` // those it did for each of several records
	Trigger   string         `json:"trigger"`
	Cause     map[string]any `json:"cause"`
	Changed   []string       `json:"changed"`
	By        *string        `json:"started_by.name"`
}

const RunsSQL = `SELECT r.id, v.flow_id, f.name, v.number, r.record_id, o.name, r.state, r.outcome, r.worked_ms, r.step, v.steps, r.wake_at,
	(SELECT id FROM approval WHERE flow_run_id = r.id AND state = 'pending'), r.depth, r.error, r.started_at, r.ended_at, r.steps_done,
	(SELECT json_group_array(step) FROM (SELECT DISTINCT step FROM flow_line WHERE flow_run_id = r.id)), v.trigger_kind, r.cause, (SELECT json_group_array(key) FROM json_each(r.changed)), coalesce(u.name, r.cause->>'by_name')
	FROM flow_run r JOIN flow_version v ON v.id = r.flow_version_id JOIN flow f ON f.id = v.flow_id LEFT JOIN record rec ON rec.id = r.record_id LEFT JOIN _object o ON o.id = rec.object_id
	LEFT JOIN _user u ON u.id = r.started_by`

func (e *Engine) Runs(ctx context.Context, v *Viewer, flow, before int64, limit int) ([]Run, error) {
	if _, err := e.flowKept(ctx, e.db, v, flow); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if before <= 0 {
		before = 1 << 62
	}
	return e.RunsOf(ctx, v, RunsSQL+fmt.Sprintf(` WHERE v.flow_id = ? AND r.id < ? AND r.outcome <> '%s' ORDER BY r.id DESC LIMIT %d`, unmet, limit), flow, before)
}

func (e *Engine) Run(ctx context.Context, v *Viewer, id int64) (*Run, error) {
	if err := e.underWay(ctx, v, id); err != nil {
		return nil, err
	}
	runs, err := e.RunsOf(ctx, v, RunsSQL+` WHERE r.id = ?`, id)
	if err != nil || len(runs) == 0 {
		return nil, CmpErr(err, Refusing(404, i18n.T("flow.no_run", "There's no such run.")))
	}
	return &runs[0], nil
}

func (e *Engine) RunsOf(ctx context.Context, v *Viewer, query string, args ...any) ([]Run, error) {
	out, held := []Run{}, 0
	err := Each(ctx, e.db, query, args, func(rows *sql.Rows) error {
		var r Run
		var object sql.NullString
		var steps, done, inner, cause, changed string
		if err := rows.Scan(&r.ID, &r.Flow, &r.FlowName, &r.Version, &r.Record, &object, &r.State, &r.Outcome, &r.Worked, &r.Next, &steps, &r.WakeAt, &r.Approval, &r.Depth, &r.Error,
			&r.StartedAt, &r.EndedAt, &done, &inner, &r.Trigger, &cause, &changed, &r.By); err != nil {
			return err
		}
		r.Object = object.String
		out = append(out, r)
		last := &out[len(out)-1]
		err := errors.Join(counted(steps, &last.Count), json.Unmarshal([]byte(done), &last.Steps), json.Unmarshal([]byte(inner), &last.Inner), json.Unmarshal([]byte(cause), &last.Cause), json.Unmarshal([]byte(changed), &last.Changed))
		// Of many long ones the later say no more than how each step begins: one by itself is read whole.
		if held += len(done); held > 2*logMost {
			for i, line := range last.Steps {
				last.Steps[i] = line.short(briefly)
			}
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	c := e.Catalog()
	named := e.naming(ctx, v)
	for i := range out {
		r := &out[i]
		if o := c.ByName[r.Object]; o != nil {
			r.Changed = slices.DeleteFunc(r.Changed, func(name string) bool { f := o.byName[name]; return f != nil && e.Access.Field(v, f) == "hidden" })
		}
		if r.Record != nil {
			_, r.Name = named(*r.Record)
		}
		for j := range r.Steps {
			if s := &r.Steps[j]; s.Record != 0 {
				s.Object, s.Name = named(s.Record)
			}
			if s := &r.Steps[j]; s.Delivery != 0 {
				s.Sent = &Called{}
				if err := Ignore(e.db.QueryRowContext(ctx, `SELECT state, tries, status, next_at FROM delivery WHERE id = ?`, s.Delivery).Scan(&s.Sent.State, &s.Sent.Tries, &s.Sent.Status, &s.Sent.NextAt), sql.ErrNoRows); err != nil {
					return nil, err
				}
				if s.Sent.State == "" {
					s.Sent = nil
				}
			}
		}
		if r.State == "failed" {
			if n := len(r.Steps); n > 0 {
				r.Fix = r.Steps[n-1].Fix
			}
			f, problems, err := e.version(ctx, e.db, c, r.Flow, r.Version)
			if err != nil {
				return nil, err
			}
			r.CanRetry = len(problems) == 0
			if !r.CanRetry {
				r.Blocked = problems[0].Text
			} else if f.steps[min(r.Next, len(f.steps)-1)].Do == "ask" && e.Exists(ctx, e.db, `SELECT 1 FROM approval WHERE record_id = ? AND state = 'pending'`, *r.Record) == nil {
				r.CanRetry, r.Blocked = false, "The record waits for another approval."
			}
		}
	}
	return out, nil
}

func counted(steps string, n *int) error {
	var all []Step
	if err := json.Unmarshal([]byte(steps), &all); err != nil {
		return err
	}
	return eachStep(all, func(*Step) error { *n++; return nil })
}

func (e *Engine) naming(ctx context.Context, v *Viewer) func(id int64) (object, name string) {
	c, names := e.Catalog(), map[int64][2]string{}
	return func(id int64) (string, string) {
		if known, seen := names[id]; seen {
			return known[0], known[1]
		}
		var kind int64
		var name string
		if e.db.QueryRowContext(ctx, `SELECT object_id, name FROM record WHERE id = ?`, id).Scan(&kind, &name) != nil || c.ByID[kind] == nil {
			return "", ""
		}
		o := c.ByID[kind]
		if name = e.Called(v, o, name); !e.Sees(ctx, v, Event{Object: o.Name, ID: id}) {
			name = ""
		}
		names[id] = [2]string{o.Name, name}
		return o.Name, name
	}
}

func (e *Engine) RunLines(ctx context.Context, v *Viewer, run, after int64, only bool) ([]Line, error) {
	if err := e.underWay(ctx, v, run); err != nil {
		return nil, err
	}
	out := []Line{}
	err := Each(ctx, e.db, `SELECT id, coalesce(record_id, 0), line FROM flow_line WHERE flow_run_id = ? AND id > ? AND (NOT ? OR line->>'error' IS NOT NULL) ORDER BY id LIMIT 100`, []any{run, after, only}, func(rows *sql.Rows) error {
		var l Line
		var line string
		if err := rows.Scan(&l.ID, &l.About, &line); err != nil {
			return err
		}
		err := json.Unmarshal([]byte(line), &l.Done)
		out = append(out, l)
		return err
	})
	named := e.naming(ctx, v)
	for i := range out {
		out[i].AboutObject, out[i].AboutName = named(out[i].About)
		if out[i].Record != 0 {
			out[i].Object, out[i].Name = named(out[i].Record)
		}
	}
	return out, err
}

type Line struct {
	ID          int64  `json:"id"`
	About       int64  `json:"about_id"`
	AboutObject string `json:"about_object,omitempty"`
	AboutName   string `json:"about_name,omitempty"`
	Done
}

type Logged struct {
	At     string      `json:"at"`
	Run    *Run        `json:"run,omitempty"`
	Change *FlowChange `json:"change,omitempty"`
	key    string
}

type FlowChange struct {
	Flow    int64   `json:"flow_id,omitempty"`
	Name    string  `json:"flow"`
	Did     string  `json:"did"`
	By      *string `json:"by"`
	On      *bool   `json:"is_active,omitempty"`
	Version *int    `json:"version,omitempty"`
	Address *string `json:"address,omitempty"`
}

type LogPage struct {
	Entries []Logged `json:"entries"`
	Next    string   `json:"next,omitempty"`
}

// FlowLog is one flow's, every one's, or that of the flows kept to one place and to no other.
func (e *Engine) FlowLog(ctx context.Context, v *Viewer, flow, place int64, outcome, before string, limit int) (*LogPage, error) {
	if flow != 0 {
		if _, err := e.flowKept(ctx, e.db, v, flow); err != nil {
			return nil, err
		}
	} else if err := e.keepsFlows(ctx, e.db, v, slices.DeleteFunc([]int64{place}, func(id int64) bool { return id == 0 }), false); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if before == "" {
		before = "~"
	}
	since := e.Now().AddDate(0, 0, -runsKept).UTC().Format(Stamp)
	page, kept := &LogPage{Entries: []Logged{}}, ""
	if place != 0 {
		kept = placed([]int64{place})
	}
	var runs, changes []int64
	err := Each(ctx, e.db, `SELECT * FROM (
		SELECT r.started_at AS at, 'run' AS kind, r.id AS id FROM flow_run r JOIN flow_version v ON v.id = r.flow_version_id
			WHERE (?1 = 0 OR v.flow_id = ?1) AND (?6 = '' OR v.flow_id IN (SELECT id FROM flow WHERE within = ?6)) AND r.started_at > ?2 AND (?3 = '' OR r.outcome = ?3 OR r.state = ?3)
		UNION ALL SELECT a.changed_at, 'change', a.id FROM setup_audit a WHERE a.area = 'flow' AND ?3 IN ('', 'change') AND a.changed_at > ?2
			AND (?6 = '' OR a.detail->>'id' IN (SELECT id FROM flow WHERE within = ?6)) AND (?1 = 0 OR EXISTS (SELECT 1 FROM flow f WHERE f.id = ?1 AND a.changed_at >= f.created_at AND (a.detail->>'id' = f.id OR a.detail->>'id' IS NULL AND a.target = f.name))))
		WHERE at || '/' || kind || '/' || printf('%012d', id) < ?4 ORDER BY at DESC, kind DESC, id DESC LIMIT ?5`, []any{flow, since, outcome, before, limit + 1, kept}, func(rows *sql.Rows) error {
		var at, kind string
		var id int64
		if err := rows.Scan(&at, &kind, &id); err != nil {
			return err
		}
		key := fmt.Sprintf("%s/%s/%012d", at, kind, id)
		if len(page.Entries) == limit {
			page.Next = page.Entries[limit-1].key
			return nil
		}
		page.Entries = append(page.Entries, Logged{At: at, key: key})
		if kind == "run" {
			runs = append(runs, id)
		} else {
			changes = append(changes, id)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	of := map[string]*Logged{}
	for i := range page.Entries {
		of[page.Entries[i].key] = &page.Entries[i]
	}
	ran, err := e.RunsOf(ctx, v, RunsSQL+` WHERE r.id IN (`+Ints(append([]int64{0}, runs...))+`)`)
	if err != nil {
		return nil, err
	}
	for i := range ran {
		of[fmt.Sprintf("%s/run/%012d", ran[i].StartedAt, ran[i].ID)].Run = &ran[i]
	}
	return page, Each(ctx, e.db, `SELECT a.id, a.changed_at, a.target, a.operation, u.name, a.detail->>'is_active', a.detail->>'version', a.detail->>'address', coalesce(a.detail->>'id', (SELECT id FROM flow WHERE name = a.target), 0)
		FROM setup_audit a LEFT JOIN _user u ON u.id = a.user_id WHERE a.id IN (`+Ints(append([]int64{0}, changes...))+`)`, nil, func(rows *sql.Rows) error {
		var id int64
		var at string
		c := &FlowChange{}
		if err := rows.Scan(&id, &at, &c.Name, &c.Did, &c.By, &c.On, &c.Version, &c.Address, &c.Flow); err != nil {
			return err
		}
		of[fmt.Sprintf("%s/change/%012d", at, id)].Change = c
		return nil
	})
}

func (e *Engine) RetryRun(ctx context.Context, v *Viewer, id int64) error {
	r, err := e.Run(ctx, v, id)
	if err != nil {
		return err
	}
	switch {
	case r.State != "failed":
		return Refusing(400, i18n.T("flow.retry_failed", "Only a run that failed can be tried again."))
	case !r.CanRetry:
		return Refusing(400, i18n.T("flow.retry_not_yet", "It can't be tried again yet: {why}", "why", strings.TrimSuffix(r.Blocked, ".")))
	}
	return e.Write(ctx, v, func(w *Work) error {
		if err := w.Exec(`UPDATE flow_run SET state = 'running', outcome = '', error = '', ended_at = NULL WHERE id = ? AND state = 'failed'`, id); err != nil {
			return err
		}
		return w.e.Queue(w.Ctx, w.Tx, "flow_run", fmt.Sprint(id), w.e.Now())
	})
}
