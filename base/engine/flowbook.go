package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

type Flow struct {
	ID        int64         `json:"id"`
	Name      string        `json:"name"`
	Object    string        `json:"object,omitempty"`
	Template  *string       `json:"template"`
	On        bool          `json:"is_active"`
	Live      *int          `json:"live_version"`
	Latest    int           `json:"latest_version"`
	Trigger   string        `json:"trigger"`
	LastRunAt *string       `json:"last_run_at"`
	LastState *string       `json:"last_run_state"`
	LastError *string       `json:"last_run_error"`
	FailedDay int           `json:"failed_last_day"`
	Running   int           `json:"waiting_runs"`
	Versions  []FlowVersion `json:"versions,omitempty"`
}

type FlowVersion struct {
	ID     int64 `json:"id"`
	Number int   `json:"number"`
	FlowSpec
	CreatedAt string   `json:"created_at"`
	CreatedBy *int64   `json:"created_by"`
	ByName    *string  `json:"created_by.name"`
	Problems  []string `json:"problems,omitempty"`
}

const flowsSQL = `SELECT f.id, f.name, o.name, f.template, f.is_active, (SELECT number FROM flow_version WHERE id = f.version_id),
	(SELECT max(number) FROM flow_version WHERE flow_id = f.id), (SELECT trigger_kind FROM flow_version WHERE flow_id = f.id ORDER BY number DESC LIMIT 1), f.last_run_at,
	(SELECT r.state FROM flow_run r JOIN flow_version v ON v.id = r.flow_version_id WHERE v.flow_id = f.id ORDER BY r.id DESC LIMIT 1),
	(SELECT coalesce(nullif(json_extract(r.steps_done, '$[#-1].fix'), ''), nullif(r.error, '')) FROM flow_run r JOIN flow_version v ON v.id = r.flow_version_id WHERE v.flow_id = f.id ORDER BY r.id DESC LIMIT 1),
	(SELECT count(*) FROM flow_run r JOIN flow_version v ON v.id = r.flow_version_id WHERE v.flow_id = f.id AND r.state = 'failed' AND r.ended_at > ?),
	(SELECT count(*) FROM flow_run r JOIN flow_version v ON v.id = r.flow_version_id WHERE v.flow_id = f.id AND r.state IN ('running', 'waiting'))
	FROM flow f LEFT JOIN _object o ON o.id = f.object_id`

func scanFlow(rows *sql.Rows) (Flow, error) {
	var f Flow
	var object sql.NullString
	err := rows.Scan(&f.ID, &f.Name, &object, &f.Template, &f.On, &f.Live, &f.Latest, &f.Trigger, &f.LastRunAt, &f.LastState, &f.LastError, &f.FailedDay, &f.Running)
	f.Object = object.String
	return f, err
}

func (e *Engine) Flows(ctx context.Context, v *Viewer) ([]Flow, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	out := []Flow{}
	err := Each(ctx, e.db, flowsSQL+` ORDER BY f.name COLLATE NOCASE`, []any{e.Now().Add(-24 * time.Hour).UTC().Format(Stamp)}, func(rows *sql.Rows) error {
		f, err := scanFlow(rows)
		out = append(out, f)
		return err
	})
	return out, err
}

func (e *Engine) Flow(ctx context.Context, v *Viewer, id int64) (*Flow, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	var f *Flow
	err := Each(ctx, e.db, flowsSQL+` WHERE f.id = ?`, []any{e.Now().Add(-24 * time.Hour).UTC().Format(Stamp), id}, func(rows *sql.Rows) error {
		one, err := scanFlow(rows)
		f = &one
		return err
	})
	if err != nil || f == nil {
		return nil, CmpErr(err, Refusing(404, i18n.T("flow.not_there", "There's no such flow.")))
	}
	c := e.Catalog()
	err = Each(ctx, e.db, `SELECT v.id, v.number, v.created_at, v.created_by, u.name, v.trigger_kind, v.trigger_detail, v.criteria, v.steps, v.runs, v.stop_when, v.run_by, v.terms
		FROM flow_version v LEFT JOIN _user u ON u.id = v.created_by WHERE v.flow_id = ? ORDER BY v.number DESC`, []any{id}, func(rows *sql.Rows) error {
		var fv FlowVersion
		var detail, steps, by, terms string
		if err := rows.Scan(&fv.ID, &fv.Number, &fv.CreatedAt, &fv.CreatedBy, &fv.ByName, &fv.Trigger, &detail, &fv.Criteria, &steps, &fv.Runs, &fv.Stop, &by, &terms); err != nil {
			return err
		}
		if err := fv.read(detail, steps, by, terms); err != nil {
			return err
		}
		fv.ID, fv.Name, fv.Object = id, f.Name, f.Object
		if err := e.owned(&fv.FlowSpec); err != nil {
			return err
		}
		_, problems := e.Compile(ctx, e.db, c, fv.FlowSpec)
		for _, p := range problems {
			fv.Problems = append(fv.Problems, p.Text)
		}
		f.Versions = append(f.Versions, fv)
		return nil
	})
	return f, err
}

func decode(text string, into any) error {
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	return dec.Decode(into)
}

func (s *FlowSpec) read(detail, steps, by, terms string) error {
	return errors.Join(decode(detail, &s.Detail), decode(steps, &s.Steps), decode(by, &s.RunBy), decode(terms, &s.Terms))
}

func (s FlowSpec) row() []any {
	detail, _ := json.Marshal(s.Detail)
	steps, _ := json.Marshal(s.Steps)
	by, _ := json.Marshal(append([]string{}, s.RunBy...))
	terms, _ := json.Marshal(s.Terms)
	return []any{s.Trigger, string(detail), s.Criteria, string(steps), cmp.Or(s.Runs, "each"), s.Stop, string(by), string(terms)}
}

// ReadyFlow is a flow an app brings, known by its key for good. It is made switched off, and follows
// what the app says of it until someone saves or switches it.
func (e *Engine) ReadyFlow(key string, spec FlowSpec) {
	e.flowsReady = append(e.flowsReady, readyFlow{key, spec})
}

type readyFlow struct {
	key  string
	spec FlowSpec
}

func (e *Engine) layFlows(ctx context.Context) error {
	return e.Write(ctx, nil, func(w *Work) error {
		for _, r := range e.flowsReady {
			var object any
			if r.spec.Object != "" {
				o, err := w.C.Object(r.spec.Object)
				if err != nil {
					continue
				}
				object = o.ID
			}
			if err := w.Exec(`INSERT INTO flow (name, object_id, template) SELECT CASE WHEN EXISTS (SELECT 1 FROM flow WHERE name = ?1) THEN ?1 || ' (ready-made)' ELSE ?1 END, ?2, ?3
				WHERE NOT EXISTS (SELECT 1 FROM flow WHERE template = ?3)`, r.spec.Name, object, r.key); err != nil {
				return err
			}
			if err := w.Exec(`INSERT INTO flow_version (flow_id, number, trigger_kind, trigger_detail, criteria, steps, runs, stop_when, run_by, terms)
				SELECT id, 1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9 FROM flow WHERE template = ?1 AND version_id IS NULL
				ON CONFLICT (flow_id, number) DO UPDATE SET trigger_kind = ?2, trigger_detail = ?3, criteria = ?4, steps = ?5, runs = ?6, stop_when = ?7, run_by = ?8, terms = ?9
				WHERE created_by IS NULL`, append([]any{r.key}, r.spec.row()...)...); err != nil {
				return err
			}
		}
		return nil
	})
}

func (e *Engine) SaveFlow(ctx context.Context, v *Viewer, spec FlowSpec) (id int64, err error) {
	if v == nil || !v.Admin {
		return 0, Refusing(403, i18n.T("flow.admin_saves", "Only an Admin saves flows."))
	}
	c := e.Catalog()
	err = e.Write(ctx, v, func(w *Work) error {
		if spec.ID != 0 {
			var object sql.NullString
			if err := w.Tx.QueryRowContext(w.Ctx, `SELECT o.name FROM flow f LEFT JOIN _object o ON o.id = f.object_id WHERE f.id = ?`, spec.ID).Scan(&object); err != nil {
				return CmpErr(Ignore(err, sql.ErrNoRows), Refusing(404, i18n.T("flow.not_there", "There's no such flow.")))
			}
			if object.String != spec.Object {
				return RefusingOn("object", i18n.T("flow.object_fixed", "A flow's object can't change: make a new flow for {object}.", "object", cmpStr(spec.Object, "no record")))
			}
		}
		if err := e.vouch(w.Ctx, w.Tx, &spec); err != nil {
			return err
		}
		if _, problems := w.e.Compile(w.Ctx, w.Tx, c, spec); len(problems) > 0 {
			return &Error{Status: 400, Fields: problems}
		}
		id = spec.ID
		var object any
		if spec.Object != "" {
			object = c.ByName[spec.Object].ID
		}
		if id == 0 {
			res, err := w.Tx.ExecContext(w.Ctx, `INSERT INTO flow (name, object_id, created_at, created_by) VALUES (?, ?, ?, ?)`, strings.TrimSpace(spec.Name), object, w.Now, w.Me())
			if err != nil {
				return flowName(err)
			}
			id, _ = res.LastInsertId()
		} else if err := w.Exec(`UPDATE flow SET name = ? WHERE id = ?`, strings.TrimSpace(spec.Name), id); err != nil {
			return flowName(err)
		}
		if err := w.Exec(`INSERT INTO flow_version (flow_id, number, trigger_kind, trigger_detail, criteria, steps, runs, stop_when, run_by, terms, created_at, created_by)
			VALUES (?1, (SELECT coalesce(max(number), 0) + 1 FROM flow_version WHERE flow_id = ?1), ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			append(append([]any{id}, spec.row()...), w.Now, w.Me())...); err != nil {
			return err
		}
		was := spec.ID
		spec.ID = id
		return w.Audit("flow", map[bool]string{true: "made", false: "changed"}[was == 0], strings.TrimSpace(spec.Name), spec)
	})
	return id, err
}

func cmpStr(s, or string) string {
	if s == "" {
		return or
	}
	return s
}

func flowName(err error) error {
	if strings.Contains(err.Error(), "UNIQUE") {
		return RefusingOn("name", i18n.T("flow.name_taken", "Another flow has this name."))
	}
	return err
}

func (w *Work) Audit(area, operation, target string, detail any) error {
	said, _ := json.Marshal(detail)
	if Unchanged(operation, said) {
		return nil
	}
	return w.Exec(`INSERT INTO setup_audit (changed_at, user_id, through, area, operation, target, detail) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		w.Now, w.Me(), w.Through(), area, operation, target, string(said))
}

func (e *Engine) SwitchFlow(ctx context.Context, v *Viewer, id int64, on bool, number int) error {
	if v == nil || !v.Admin {
		return Refusing(403, i18n.T("flow.admin_switches", "Only an Admin switches flows on and off."))
	}
	c := e.Catalog()
	err := e.Write(ctx, v, func(w *Work) error {
		var name string
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT name FROM flow WHERE id = ?`, id).Scan(&name); err != nil {
			return CmpErr(Ignore(err, sql.ErrNoRows), Refusing(404, i18n.T("flow.not_there", "There's no such flow.")))
		}
		if !on {
			return CmpErr(w.Exec(`UPDATE flow SET is_active = 0 WHERE id = ?`, id), w.Audit("flow", "changed", name, map[string]any{"id": id, "is_active": false}))
		}
		f, problems, err := w.e.version(w.Ctx, w.Tx, c, id, number)
		if err != nil {
			return err
		}
		if len(problems) > 0 {
			return &Error{Status: 400, Fields: problems}
		}
		if err := w.Exec(`UPDATE flow SET is_active = 1, version_id = ? WHERE id = ?`, f.version, id); err != nil {
			return err
		}
		if clocked(f.trigger) {
			if err := w.Exec(`INSERT INTO job (kind, about, run_at, progress) VALUES ('flow_clock', ?1, ?2, ?3) ON CONFLICT (kind, about) DO UPDATE SET run_at = ?2, failed_at = NULL, tries = 0, progress = ?3`,
				fmt.Sprint(id), w.Now, fmt.Sprintf(`{"at": %d}`, f.times.Last(w.e.Now(), c.zone).Unix())); err != nil {
				return err
			}
		}
		return w.Audit("flow", "changed", name, map[string]any{"id": id, "is_active": true, "version": f.number})
	})
	e.flows.Store(nil)
	return err
}

func (e *Engine) RemoveFlow(ctx context.Context, v *Viewer, id int64) error {
	if v == nil || !v.Admin {
		return Refusing(403, i18n.T("flow.admin_removes", "Only an Admin removes flows."))
	}
	err := e.Write(ctx, v, func(w *Work) error {
		var name string
		var template sql.NullString
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT name, template FROM flow WHERE id = ?`, id).Scan(&name, &template); err != nil {
			return CmpErr(Ignore(err, sql.ErrNoRows), Refusing(404, i18n.T("flow.not_there", "There's no such flow.")))
		}
		if template.Valid {
			return Refusing(400, i18n.T("flow.ready_made", "A ready-made flow can't be removed. Switch it off instead."))
		}
		runs := `SELECT r.id FROM flow_run r JOIN flow_version v ON v.id = r.flow_version_id WHERE v.flow_id = ?`
		for _, do := range []struct {
			sql string
			arg any
		}{
			{`UPDATE approval SET state = 'withdrawn' WHERE state = 'pending' AND flow_run_id IN (` + runs + `)`, id},
			{`DELETE FROM job WHERE kind = 'flow_run' AND about IN (SELECT CAST(id AS TEXT) FROM (` + runs + `))`, id},
			{`DELETE FROM job WHERE kind = 'flow_clock' AND about = ?`, fmt.Sprint(id)},
			{`UPDATE flow SET version_id = NULL WHERE id = ?`, id},
			{`DELETE FROM flow WHERE id = ?`, id},
		} {
			if err := w.Exec(do.sql, do.arg); err != nil {
				return err
			}
		}
		return w.Audit("flow", "removed", name, map[string]any{"id": id})
	})
	e.flows.Store(nil)
	return err
}

func (e *Engine) version(ctx context.Context, q Queryer, c *Catalog, id int64, number int) (*flow, []FieldError, error) {
	var spec FlowSpec
	var detail, steps, by, terms string
	var object sql.NullString
	var vid int64
	err := q.QueryRowContext(ctx, `SELECT v.id, v.number, f.name, o.name, v.trigger_kind, v.trigger_detail, v.criteria, v.steps, v.runs, v.stop_when, v.run_by, v.terms FROM flow f JOIN flow_version v ON v.flow_id = f.id
		LEFT JOIN _object o ON o.id = f.object_id WHERE f.id = ? AND (v.number = ? OR ? = 0) ORDER BY v.number DESC LIMIT 1`, id, number, number).
		Scan(&vid, &number, &spec.Name, &object, &spec.Trigger, &detail, &spec.Criteria, &steps, &spec.Runs, &spec.Stop, &by, &terms)
	if err == sql.ErrNoRows {
		return nil, nil, Refusing(404, i18n.T("flow.no_version", "That flow has no such version."))
	} else if err != nil {
		return nil, nil, err
	}
	spec.Object = object.String
	if err := spec.read(detail, steps, by, terms); err != nil {
		return nil, nil, err
	}
	f, problems := e.Compile(ctx, q, c, spec)
	f.id, f.version, f.number = id, vid, number
	return f, problems, nil
}

type flowSet struct {
	c      *Catalog
	on     map[string][]*flow
	heard  map[string][]*flow
	called map[string][]*flow
}

func (e *Engine) live(ctx context.Context) (*flowSet, error) {
	c := e.Catalog()
	if set := e.flows.Load(); set != nil && set.c == c {
		return set, nil
	}
	set := &flowSet{c: c, on: map[string][]*flow{}, heard: map[string][]*flow{}, called: map[string][]*flow{}}
	var ids []int64
	err := Each(ctx, e.db, `SELECT f.id FROM flow f JOIN flow_version v ON v.id = f.version_id WHERE f.is_active = 1
		AND v.trigger_kind NOT IN ('date_near', 'time_of_day', 'by_hand', 'called') ORDER BY f.id`, nil, func(rows *sql.Rows) error {
		var id int64
		err := rows.Scan(&id)
		ids = append(ids, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		var number int
		if err := e.db.QueryRowContext(ctx, `SELECT v.number FROM flow f JOIN flow_version v ON v.id = f.version_id WHERE f.id = ?`, id).Scan(&number); err != nil {
			return nil, err
		}
		f, problems, err := e.version(ctx, e.db, c, id, number)
		if err != nil {
			return nil, err
		}
		_, own := e.flowTriggers[f.trigger]
		switch {
		case len(problems) > 0:
		case f.trigger == "activity":
			set.heard[f.object.Name] = append(set.heard[f.object.Name], f)
		case own || f.trigger == "linked" || f.trigger == "unlinked":
			set.called[f.trigger] = append(set.called[f.trigger], f)
		default:
			set.on[f.object.Name] = append(set.on[f.object.Name], f)
		}
	}
	e.flows.Store(set)
	return set, nil
}
