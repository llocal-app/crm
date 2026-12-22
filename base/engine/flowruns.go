package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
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
	Trigger   string         `json:"trigger"`
	Cause     map[string]any `json:"cause"`
	Changed   []string       `json:"changed"`
	By        *string        `json:"started_by.name"`
}

const RunsSQL = `SELECT r.id, v.flow_id, f.name, v.number, r.record_id, o.name, r.state, r.step, json_array_length(v.steps), r.wake_at,
	(SELECT id FROM approval WHERE flow_run_id = r.id AND state = 'pending'), r.depth, r.error, r.started_at, r.ended_at, r.steps_done,
	v.trigger_kind, r.cause, (SELECT json_group_array(key) FROM json_each(r.changed)), u.name
	FROM flow_run r JOIN flow_version v ON v.id = r.flow_version_id JOIN flow f ON f.id = v.flow_id LEFT JOIN record rec ON rec.id = r.record_id LEFT JOIN _object o ON o.id = rec.object_id
	LEFT JOIN _user u ON u.id = r.started_by`

func (e *Engine) Runs(ctx context.Context, v *Viewer, flow, before int64, limit int) ([]Run, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if before <= 0 {
		before = 1 << 62
	}
	if e.Exists(ctx, e.db, `SELECT 1 FROM flow WHERE id = ?`, flow) != nil {
		return nil, Refusing(404, i18n.T("flow.not_there", "There's no such flow."))
	}
	return e.RunsOf(ctx, v, RunsSQL+fmt.Sprintf(` WHERE v.flow_id = ? AND r.id < ? ORDER BY r.id DESC LIMIT %d`, limit), flow, before)
}

func (e *Engine) Run(ctx context.Context, v *Viewer, id int64) (*Run, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	runs, err := e.RunsOf(ctx, v, RunsSQL+` WHERE r.id = ?`, id)
	if err != nil || len(runs) == 0 {
		return nil, CmpErr(err, Refusing(404, i18n.T("flow.no_run", "There's no such run.")))
	}
	return &runs[0], nil
}

func (e *Engine) RunsOf(ctx context.Context, v *Viewer, query string, args ...any) ([]Run, error) {
	out := []Run{}
	err := Each(ctx, e.db, query, args, func(rows *sql.Rows) error {
		var r Run
		var object sql.NullString
		var done, cause, changed string
		if err := rows.Scan(&r.ID, &r.Flow, &r.FlowName, &r.Version, &r.Record, &object, &r.State, &r.Next, &r.Count, &r.WakeAt, &r.Approval, &r.Depth, &r.Error,
			&r.StartedAt, &r.EndedAt, &done, &r.Trigger, &cause, &changed, &r.By); err != nil {
			return err
		}
		r.Object = object.String
		out = append(out, r)
		last := &out[len(out)-1]
		return errors.Join(json.Unmarshal([]byte(done), &last.Steps), json.Unmarshal([]byte(cause), &last.Cause), json.Unmarshal([]byte(changed), &last.Changed))
	})
	if err != nil {
		return nil, err
	}
	c := e.Catalog()
	names := map[int64]string{}
	named := func(id int64) (string, string) {
		var kind int64
		var name string
		if e.db.QueryRowContext(ctx, `SELECT object_id, name FROM record WHERE id = ?`, id).Scan(&kind, &name) != nil || c.ByID[kind] == nil {
			return "", ""
		}
		o := c.ByID[kind]
		if _, seen := names[id]; !seen {
			names[id] = ""
			if e.Sees(ctx, v, Event{o.Name, id}) {
				names[id] = e.Called(v, o, name)
			}
		}
		return o.Name, names[id]
	}
	for i := range out {
		r := &out[i]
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
		if err := w.Exec(`UPDATE flow_run SET state = 'running', error = '', ended_at = NULL WHERE id = ? AND state = 'failed'`, id); err != nil {
			return err
		}
		return w.e.Queue(w.Ctx, w.Tx, "flow_run", fmt.Sprint(id), w.e.Now())
	})
}
