package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/llocal-app/crm/base/i18n"
)

type Flow struct {
	ID        int64         `json:"id"`
	Name      string        `json:"name"`
	Object    string        `json:"object,omitempty"`
	Within    []int64       `json:"within,omitempty"`
	Change    bool          `json:"may_change"`
	Stop      bool          `json:"may_stop"` // whoever looks after any place it is kept to switches it off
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
	Labels    []string      `json:"labels,omitempty"`
	Broken    []Problem     `json:"broken,omitempty"` // why one that is on can't run any more
	Versions  []FlowVersion `json:"versions,omitempty"`
}

type FlowVersion struct {
	ID     int64 `json:"id"`
	Number int   `json:"number"`
	FlowSpec
	CreatedAt string    `json:"created_at"`
	CreatedBy *int64    `json:"created_by"`
	ByName    *string   `json:"created_by.name"`
	Problems  []Problem `json:"problems,omitempty"`
}

const flowsSQL = `SELECT f.id, f.name, f.within, o.name, f.template, f.is_active, (SELECT number FROM flow_version WHERE id = f.version_id),
	(SELECT max(number) FROM flow_version WHERE flow_id = f.id), (SELECT trigger_kind FROM flow_version WHERE flow_id = f.id ORDER BY number DESC LIMIT 1), f.last_run_at,
	(SELECT coalesce(nullif(r.outcome, ''), r.state) FROM flow_run r JOIN flow_version v ON v.id = r.flow_version_id WHERE v.flow_id = f.id AND r.outcome <> 'unmet' ORDER BY r.id DESC LIMIT 1),
	(SELECT coalesce(nullif(json_extract(r.steps_done, '$[#-1].fix'), ''), nullif(r.error, '')) FROM flow_run r JOIN flow_version v ON v.id = r.flow_version_id WHERE v.flow_id = f.id AND r.outcome <> 'unmet' ORDER BY r.id DESC LIMIT 1),
	(SELECT count(*) FROM flow_run r JOIN flow_version v ON v.id = r.flow_version_id WHERE v.flow_id = f.id AND r.state = 'failed' AND r.ended_at > ?),
	(SELECT count(*) FROM flow_run r JOIN flow_version v ON v.id = r.flow_version_id WHERE v.flow_id = f.id AND r.state IN ('running', 'waiting')), f.labels
	FROM flow f LEFT JOIN _object o ON o.id = f.object_id`

func scanFlow(rows *sql.Rows) (Flow, error) {
	var f Flow
	var object sql.NullString
	var within, labels string
	err := rows.Scan(&f.ID, &f.Name, &within, &object, &f.Template, &f.On, &f.Live, &f.Latest, &f.Trigger, &f.LastRunAt, &f.LastState, &f.LastError, &f.FailedDay, &f.Running, &labels)
	f.Object, f.Change, f.Stop = object.String, true, true
	return f, errors.Join(err, json.Unmarshal([]byte(cmp.Or(within, "[]")), &f.Within), json.Unmarshal([]byte(cmp.Or(labels, "[]")), &f.Labels))
}

// Flows are every flow, or those that reach one place: its own, and the company's by name alone.
func (e *Engine) Flows(ctx context.Context, v *Viewer, place int64) ([]Flow, error) {
	of, where, args := []int64{}, "", []any{e.Now().Add(-24 * time.Hour).UTC().Format(Stamp)}
	if place != 0 {
		of, where, args = append(of, place), ` WHERE f.within = '[]' OR EXISTS (SELECT 1 FROM json_each(f.within) WHERE value = ?)`, append(args, place)
	}
	if err := e.keepsFlows(ctx, e.db, v, of, false); err != nil {
		return nil, err
	}
	out := []Flow{}
	err := Each(ctx, e.db, flowsSQL+where+` ORDER BY f.name COLLATE NOCASE`, args, func(rows *sql.Rows) error {
		f, err := scanFlow(rows)
		// One that starts on what an app tells is nothing to offer while no such app is linked.
		if app := e.flowTriggers[f.Trigger].App; err == nil && f.Template != nil && f.Live == nil && app != "" && e.sibling(app) == nil {
			return nil
		}
		if !v.Admin && len(f.Within) == 0 {
			f = Flow{ID: f.ID, Name: f.Name, Object: f.Object, On: f.On, Trigger: f.Trigger, Template: f.Template, Live: f.Live}
		}
		out = append(out, f)
		return err
	})
	if err != nil {
		return nil, err
	}
	set, err := e.live(ctx)
	if err != nil {
		return nil, err
	}
	for i := range out {
		f := &out[i]
		if err == nil && len(f.Within) > 1 {
			f.Change, err = e.keepsAll(ctx, v, f.Within)
		}
		if b, broken := set.broken[f.ID]; err == nil && broken && f.Stop {
			problems := b.problems
			if !v.Admin {
				problems, err = e.amissTo(ctx, v, b.f.spec)
			}
			f.Broken = problemsOf(problems)
		}
	}
	if err != nil || e.flowPlaces == nil {
		return out, err
	}
	ready, err := e.readyIn(ctx, out, of)
	return append(out, ready...), err
}

// readyIn are the ready-made flows a place doesn't have yet, each as it would start there.
func (e *Engine) readyIn(ctx context.Context, has []Flow, within []int64) (out []Flow, err error) {
	for _, r := range e.flowsReady {
		if slices.ContainsFunc(has, func(f Flow) bool { return f.Template != nil && *f.Template == r.key && slices.Equal(f.Within, within) }) {
			continue
		}
		spec, suits := r.spec, true
		for _, place := range within {
			if suits && e.flowPlaces.Suits != nil {
				if suits, err = e.flowPlaces.Suits(ctx, e.db, place, spec); err != nil {
					return nil, err
				}
			}
		}
		if !suits {
			continue
		}
		spec.Within = within
		out = append(out, Flow{Name: spec.Name, Object: spec.Object, Within: within, Change: true, Stop: true, Template: &r.key, Trigger: spec.Trigger, Latest: 1, Versions: []FlowVersion{{Number: 1, FlowSpec: spec}}})
	}
	return out, nil
}

// TakeReady makes a ready-made flow a place's own, with what whoever takes it filled in, and switches it on.
func (e *Engine) TakeReady(ctx context.Context, v *Viewer, key string, spec FlowSpec) (id int64, err error) {
	if err := e.keepsFlows(ctx, e.db, v, spec.Within, false); err != nil {
		return 0, err
	}
	i := slices.IndexFunc(e.flowsReady, func(r readyFlow) bool { return r.key == key })
	if i < 0 || e.flowPlaces == nil {
		return 0, notThere()
	}
	if ready := e.flowsReady[i].spec; spec.Name == "" {
		ready.Within = spec.Within
		spec = ready
	}
	if err := e.follows(ctx, v, spec); err != nil {
		return 0, err
	}
	return id, e.Write(context.WithValue(ctx, opened{}, true), v, func(w *Work) error {
		w.Join()
		spec.Ready = key
		if id, err = e.SaveFlow(w.Ctx, v, spec); err != nil {
			return err
		}
		return e.SwitchFlow(w.Ctx, v, id, true, 0)
	})
}

func (e *Engine) Flow(ctx context.Context, v *Viewer, id int64) (*Flow, error) {
	within, err := e.flowOf(ctx, e.db, v, id, true)
	if err != nil {
		return nil, err
	}
	change, err := e.keepsAll(ctx, v, within)
	if err != nil {
		return nil, err
	}
	var f *Flow
	err = Each(ctx, e.db, flowsSQL+` WHERE f.id = ?`, []any{e.Now().Add(-24 * time.Hour).UTC().Format(Stamp), id}, func(rows *sql.Rows) error {
		one, err := scanFlow(rows)
		one.Change, f = change, &one
		return err
	})
	if err != nil || f == nil {
		return nil, CmpErr(err, notThere())
	}
	c, err := e.seenBy(ctx, e.db, v)
	if err != nil {
		return nil, err
	}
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
		fv.ID, fv.Name, fv.Object, fv.Within = id, f.Name, f.Object, f.Within
		if err := e.owned(&fv.FlowSpec); err != nil {
			return err
		}
		problems, err := e.amiss(ctx, e.db, c, v, fv.FlowSpec)
		if err != nil {
			return err
		}
		if fv.Problems = problemsOf(c.saysGone(problems)); f.On && f.Live != nil && *f.Live == fv.Number {
			if _, whole := e.Compile(ctx, e.db, e.Catalog(), fv.FlowSpec); len(whole) > 0 {
				f.Broken = fv.Problems
			}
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

func (e *Engine) ReadyFlow(key string, spec FlowSpec) {
	e.flowsReady = append(e.flowsReady, readyFlow{key: key, spec: spec})
}

// ReadyOn is a ready-made flow that is on from the first, until an Admin switches it off.
func (e *Engine) ReadyOn(key string, spec FlowSpec) {
	e.flowsReady = append(e.flowsReady, readyFlow{key, spec, true})
}

type readyFlow struct {
	key  string
	spec FlowSpec
	on   bool
}

func (e *Engine) layFlows(ctx context.Context) error {
	if e.flowPlaces != nil {
		return nil
	}
	return e.Write(ctx, nil, func(w *Work) error {
		for _, r := range e.flowsReady {
			if app := e.flowTriggers[r.spec.Trigger].App; app != "" && e.sibling(app) == nil {
				continue
			}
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
			if r.on {
				if err := w.Exec(`UPDATE flow SET is_active = 1, version_id = (SELECT id FROM flow_version WHERE flow_id = flow.id AND number = 1) WHERE template = ? AND version_id IS NULL`, r.key); err != nil {
					return err
				}
			}
		}
		w.e.flows.Store(nil)
		return nil
	})
}

// Every flow that is on is kept in memory. Whoever is no Admin makes no more of them, and none longer.
const (
	flowLongest = 100_000
	flowsMost   = 200
)

func (e *Engine) SaveFlow(ctx context.Context, v *Viewer, spec FlowSpec) (id int64, err error) {
	if v == nil || !v.Admin && len(spec.Within) == 0 && spec.ID == 0 || !v.Admin && e.flowPlaces == nil {
		return 0, Refusing(403, i18n.T("flow.admin_saves", "Only an Admin saves flows."))
	}
	if err := e.follows(ctx, v, spec); err != nil {
		return 0, err
	}
	c := e.Catalog()
	if raw, _ := json.Marshal(spec); !v.Admin && len(raw) > flowLongest {
		return 0, RefusingOn("steps", i18n.T("flow.long", "A flow comes to {n, number} characters at most.", "n", flowLongest))
	}
	err = e.Write(ctx, v, func(w *Work) error {
		if err := w.placing(&spec); err != nil {
			return err
		}
		if held := 0; !v.Admin && spec.ID == 0 {
			if err := w.Tx.QueryRowContext(w.Ctx, `SELECT count(*) FROM flow WHERE created_by = ?`, w.Me()).Scan(&held); err != nil {
				return err
			} else if held >= flowsMost {
				return Refusing(400, i18n.T("flow.most_made", "You made {n} flows, and that is the most. Change one, or delete one.", "n", flowsMost))
			}
		}
		if spec.ID != 0 {
			var object sql.NullString
			if err := w.Tx.QueryRowContext(w.Ctx, `SELECT o.name FROM flow f LEFT JOIN _object o ON o.id = f.object_id WHERE f.id = ?`, spec.ID).Scan(&object); err != nil {
				return err
			}
			if object.String != spec.Object {
				return RefusingOn("object", i18n.T("flow.object_fixed", "A flow's object can't change: make a new flow for {object}.", "object", cmpStr(spec.Object, "no record")))
			}
		}
		if err := e.vouch(w.Ctx, w.Tx, &spec); err != nil {
			return err
		}
		if err := e.letOut(w.Ctx, w.Tx, v, spec.ID, &spec); err != nil && !(spec.brought && TurnedDown(err)) {
			return err
		}
		seen, err := e.seenBy(w.Ctx, w.Tx, v)
		if err != nil {
			return err
		}
		if problems, err := e.amiss(w.Ctx, w.Tx, seen, v, spec); err != nil {
			return err
		} else if len(problems) > 0 && !(spec.brought && brings(problems)) {
			return AllWrong(problems)
		}
		id = spec.ID
		var object any
		if spec.Object != "" {
			object = c.ByName[spec.Object].ID
		}
		if id == 0 {
			res, err := w.Tx.ExecContext(w.Ctx, `INSERT INTO flow (name, within, object_id, created_at, created_by) VALUES (?, ?, ?, ?, ?)`, strings.TrimSpace(spec.Name), placed(spec.Within), object, w.Now, w.Me())
			if err != nil {
				return flowName(err)
			}
			id, _ = res.LastInsertId()
			if e.flowPlaces != nil && slices.ContainsFunc(e.flowsReady, func(r readyFlow) bool { return r.key == spec.Ready }) {
				if err := w.Exec(`UPDATE flow SET template = ? WHERE id = ?`, spec.Ready, id); err != nil {
					return flowName(err)
				}
			}
		} else if err := w.Exec(`UPDATE flow SET name = ?, within = ? WHERE id = ?`, strings.TrimSpace(spec.Name), placed(spec.Within), id); err != nil {
			return flowName(err)
		}
		if err := w.Exec(`INSERT INTO flow_version (flow_id, number, trigger_kind, trigger_detail, criteria, steps, runs, stop_when, run_by, terms, created_at, created_by, by_admin)
			VALUES (?1, (SELECT coalesce(max(number), 0) + 1 FROM flow_version WHERE flow_id = ?1), ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			append(append([]any{id}, spec.row()...), w.Now, w.Me(), v.Admin && !spec.brought)...); err != nil {
			return err
		}
		was := spec.ID
		spec.ID = id
		if err := w.Audit("flow", map[bool]string{true: "made", false: "changed"}[was == 0], strings.TrimSpace(spec.Name), spec); err != nil || !v.Admin {
			return err
		}
		return w.allowed(func(a *Wish) bool {
			return a.Flow == id && (a.What == AskCall && hasCall(spec.Steps) || a.What == AskPlaces && len(spec.Within) != 1)
		})
	})
	return id, err
}

func hasCall(steps []Step) (has bool) {
	eachStep(steps, func(s *Step) error { has = has || s.Do == "call" && !s.Off; return nil })
	return has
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
	return CmpErr(w.Exec(`INSERT INTO setup_audit (changed_at, user_id, through, area, operation, target, detail) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		w.Now, w.Me(), w.Through(), area, operation, target, string(said)), w.e.audited(w.Ctx, w.Tx, w.V, area, operation, target, said))
}

func (e *Engine) SwitchFlow(ctx context.Context, v *Viewer, id int64, on bool, number int) error {
	if v == nil || !v.Admin && e.flowPlaces == nil {
		return Refusing(403, i18n.T("flow.admin_switches", "Only an Admin switches flows on and off."))
	}
	c := e.Catalog()
	if f, _, err := e.version(ctx, e.Reader(ctx), c, id, number); on && err == nil {
		if err := e.follows(ctx, v, f.spec); err != nil {
			return err
		}
	}
	err := e.Write(ctx, v, func(w *Work) error {
		if _, err := e.flowOf(w.Ctx, w.Tx, v, id, !on); err != nil {
			return err
		}
		var name string
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT name FROM flow WHERE id = ?`, id).Scan(&name); err != nil {
			return err
		}
		if !on {
			return CmpErr(w.Exec(`UPDATE flow SET is_active = 0 WHERE id = ?`, id), w.Audit("flow", "changed", name, map[string]any{"id": id, "is_active": false}))
		}
		f, problems, err := w.e.version(w.Ctx, w.Tx, c, id, number)
		if err == nil && !v.Admin && (len(problems) > 0 || e.Exists(w.Ctx, w.Tx, `SELECT 1 FROM flow_version WHERE id = ? AND by_admin = 1`, f.version) != nil) {
			problems, err = e.amissTo(w.Ctx, v, f.spec)
		}
		if err != nil {
			return err
		}
		if len(problems) > 0 {
			return AllWrong(problems)
		}
		if err := e.letOut(w.Ctx, w.Tx, v, id, &f.spec); err != nil {
			return err
		}
		if err := w.Exec(`UPDATE flow SET is_active = 1, version_id = ? WHERE id = ?`, f.version, id); err != nil {
			return err
		}
		if err := e.wind(w.Ctx, w.Tx, f); err != nil {
			return err
		}
		return w.Audit("flow", "changed", name, map[string]any{"id": id, "is_active": true, "version": f.number})
	})
	e.flows.Store(nil)
	return err
}

// wind sets the clock going of a flow that starts by the time.
func (e *Engine) wind(ctx context.Context, q Queryer, f *flow) error {
	if !clocked(f.trigger) {
		return nil
	}
	_, err := q.ExecContext(ctx, `INSERT INTO job (kind, about, run_at, progress) VALUES ('flow_clock', ?1, ?2, ?3) ON CONFLICT (kind, about) DO UPDATE SET run_at = ?2, lease_ends_at = NULL, failed_at = NULL, tries = 0, progress = ?3`,
		fmt.Sprint(f.id), e.Stamp(), fmt.Sprintf(`{"at": %d}`, f.times.Last(e.Now(), e.Catalog().zone).Unix()))
	return err
}

func (e *Engine) RemoveFlow(ctx context.Context, v *Viewer, id int64) error {
	if v == nil || !v.Admin && e.flowPlaces == nil {
		return Refusing(403, i18n.T("flow.admin_removes", "Only an Admin removes flows."))
	}
	err := e.Write(ctx, v, func(w *Work) error {
		if _, err := e.flowKept(w.Ctx, w.Tx, v, id); err != nil {
			return err
		}
		var name string
		var template sql.NullString
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT name, template FROM flow WHERE id = ?`, id).Scan(&name, &template); err != nil {
			return err
		}
		if template.Valid && e.flowPlaces == nil {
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
	var detail, steps, by, terms, within string
	var object sql.NullString
	var vid int64
	var maker int64
	err := q.QueryRowContext(ctx, `SELECT v.id, v.number, coalesce(v.created_by, 0), f.name, f.within, o.name, v.trigger_kind, v.trigger_detail, v.criteria, v.steps, v.runs, v.stop_when, v.run_by, v.terms FROM flow f JOIN flow_version v ON v.flow_id = f.id
		LEFT JOIN _object o ON o.id = f.object_id WHERE f.id = ? AND (v.number = ? OR ? = 0) ORDER BY v.number DESC LIMIT 1`, id, number, number).
		Scan(&vid, &number, &maker, &spec.Name, &within, &object, &spec.Trigger, &detail, &spec.Criteria, &steps, &spec.Runs, &spec.Stop, &by, &terms)
	if err == sql.ErrNoRows {
		return nil, nil, Refusing(404, i18n.T("flow.no_version", "That flow has no such version."))
	} else if err != nil {
		return nil, nil, err
	}
	spec.Object = object.String
	if err := errors.Join(spec.read(detail, steps, by, terms), json.Unmarshal([]byte(within), &spec.Within)); err != nil {
		return nil, nil, err
	}
	f, problems := e.Compile(ctx, q, c, spec)
	f.id, f.version, f.number, f.maker = id, vid, number, maker
	return f, c.saysGone(problems), nil
}

// saysGone says a field that was deleted by its label, which is how whoever made the flow knows it.
func (c *Catalog) saysGone(problems []FieldError) []FieldError {
	for i, p := range problems {
		words := strings.FieldsFunc(p.Text, func(r rune) bool { return r != '_' && !unicode.IsLetter(r) && !unicode.IsNumber(r) })
		for _, f := range c.FieldByID {
			if f.RemovedAt != "" && slices.Contains(words, f.Name) {
				problems[i] = Wrong(p.Field, i18n.T("field.gone", "The field “{name}” was deleted.", "name", f.Label))
			}
		}
	}
	return problems
}

type flowSet struct {
	c      *Catalog
	on     map[string][]*flow
	heard  map[string][]*flow
	called map[string][]*flow
	broken map[int64]brokenFlow
}

func (e *Engine) live(ctx context.Context) (*flowSet, error) {
	c := e.Catalog()
	if set := e.flows.Load(); set != nil && set.c == c {
		return set, nil
	}
	set := &flowSet{c: c, on: map[string][]*flow{}, heard: map[string][]*flow{}, called: map[string][]*flow{}, broken: map[int64]brokenFlow{}}
	numbers := [][2]int64{}
	err := Each(ctx, e.db, `SELECT f.id, v.number FROM flow f JOIN flow_version v ON v.id = f.version_id WHERE f.is_active = 1 ORDER BY f.id`, nil, func(rows *sql.Rows) error {
		var of [2]int64
		err := rows.Scan(&of[0], &of[1])
		numbers = append(numbers, of)
		return err
	})
	if err != nil {
		return nil, err
	}
	for _, of := range numbers {
		f, problems, err := e.version(ctx, e.db, c, of[0], int(of[1]))
		if err != nil {
			return nil, err
		}
		_, own := e.flowTriggers[f.trigger]
		switch {
		case len(problems) > 0:
			set.broken[f.id] = brokenFlow{f, problems}
		case clocked(f.trigger) || f.trigger == "by_hand" || f.trigger == "called":
		case f.trigger == "activity":
			set.heard[f.object.Name] = append(set.heard[f.object.Name], f)
		case own || f.trigger == "linked" || f.trigger == "unlinked" || f.trigger == setUp:
			set.called[f.trigger] = append(set.called[f.trigger], f)
		default:
			set.on[f.object.Name] = append(set.on[f.object.Name], f)
		}
	}
	e.flows.Store(set)
	return set, nil
}
