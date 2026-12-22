package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

func (f *flow) once(record int64, now time.Time, zone *time.Location) any {
	local := now.In(zone)
	switch f.spec.Runs {
	case "once":
		return fmt.Sprintf("one:%d:%d", f.id, record)
	case "day":
		return fmt.Sprintf("rec:%d:%d:%s", f.id, record, local.Format(time.DateOnly))
	case "week":
		y, w := local.ISOWeek()
		return fmt.Sprintf("rec:%d:%d:%d-W%02d", f.id, record, y, w)
	}
	return nil
}

func sooner(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

func (f *flow) may(v *Viewer) bool {
	return v != nil && (v.Admin || slices.ContainsFunc(f.spec.RunBy, func(r string) bool { return slices.Contains(v.Roles, r) }) ||
		slices.ContainsFunc(f.spec.RunTeams, func(team int64) bool { return slices.Contains(v.Teams, team) }))
}

func (f *flow) hears(kind, text string) ([]string, bool) {
	if kind == "" || len(f.detail.Kinds) > 0 && !slices.Contains(f.detail.Kinds, kind) {
		return nil, false
	}
	var said []string
	for i, re := range f.says {
		if re.MatchString(text) {
			said = append(said, f.detail.Words[i])
		}
	}
	return said, len(f.says) == 0 || len(said) > 0
}

func (w *Work) hear() error {
	items := w.Heard
	w.Heard = nil
	if len(items) == 0 || hushed(w.Ctx) {
		return nil
	}
	set, err := w.e.live(w.Ctx)
	if err != nil {
		return err
	}
	for _, item := range items {
		var kind, text, occurred, created string
		var direction sql.NullString
		var private bool
		err := w.Tx.QueryRowContext(w.Ctx, `SELECT i.kind, i.direction, coalesce(i.subject, c.subject, '') || ' ' || i.body, i.occurred_at, i.created_at, c.private_user_id IS NOT NULL
			FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.id = ?`, item).Scan(&kind, &direction, &text, &occurred, &created, &private)
		if err == sql.ErrNoRows {
			continue
		} else if err != nil {
			return err
		}
		k := w.e.talk.startsOn(kind, direction.String)
		at, _ := time.Parse(Stamp, occurred)
		written, _ := time.Parse(Stamp, created)
		if k == "" || private || at.Before(written.Add(-24*time.Hour)) {
			continue
		}
		starter := w.Me()
		if direction.String == "in" {
			starter = nil
		}
		type on struct {
			id     int64
			object int64
		}
		var records []on
		if err := Each(w.Ctx, w.Tx, `SELECT l.record_id, r.object_id FROM conversation_link l JOIN record r ON r.id = l.record_id
			WHERE l.conversation_id = (SELECT conversation_id FROM item WHERE id = ?) AND r.deleted_at IS NULL ORDER BY l.record_id`, []any{item}, func(rows *sql.Rows) error {
			var r on
			err := rows.Scan(&r.id, &r.object)
			records = append(records, r)
			return err
		}); err != nil {
			return err
		}
		for _, r := range records {
			o := w.C.ByID[r.object]
			if o == nil {
				continue
			}
			if err := w.watch(o, r.id, nil); err != nil {
				return err
			}
			for _, f := range set.heard[o.Name] {
				said, ok := f.hears(k, text)
				if !ok {
					continue
				}
				row, err := w.Row(o, r.id, "")
				if err != nil {
					return err
				}
				if f.criteria != nil {
					if yes, err := f.criteria.Eval(w.e.OnRow(w.Ctx, w.Tx, w.C, nil, o, row, nil)); err != nil {
						return err
					} else if yes != true {
						continue
					}
				}
				cause := map[string]any{"item": item, "kind": k}
				if len(said) > 0 {
					cause["words"] = said
				}
				if f.detail.AtLeast > 0 {
					n, err := w.tally(f, o, r.id, row)
					if err != nil {
						return err
					} else if n < f.detail.AtLeast {
						continue
					}
					cause["count"] = n
				}
				if _, err := w.setOff(f, r.id, begun{by: starter, values: row, cause: cause}); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (w *Work) tally(f *flow, o *Object, id int64, row map[string]any) (int, error) {
	on := id
	if above := w.e.talk.Above; above != nil {
		on = cmp.Or(above(o, row), id)
	}
	n := 0
	err := Each(w.Ctx, w.Tx, `SELECT i.kind, i.direction, coalesce(i.subject, c.subject, '') || ' ' || i.body FROM conversation_link l
		JOIN item i ON i.conversation_id = l.conversation_id JOIN conversation c ON c.id = i.conversation_id
		WHERE l.record_id = ? AND i.occurred_at > ? AND c.private_user_id IS NULL ORDER BY i.occurred_at DESC LIMIT 2000`,
		[]any{on, w.e.Now().AddDate(0, 0, -f.detail.Days).UTC().Format(Stamp)}, func(rows *sql.Rows) error {
			var kind, text string
			var direction sql.NullString
			if err := rows.Scan(&kind, &direction, &text); err != nil {
				return err
			}
			if _, ok := f.hears(w.e.talk.startsOn(kind, direction.String), text); ok {
				n++
			}
			return nil
		})
	return n, err
}

// StartFlows starts those that answer a trigger of an app's own, or one told of here, on one record.
func (w *Work) StartFlows(trigger string, o *Object, record int64, key string, cause map[string]any, fits func(own any) bool) error {
	set, err := w.e.live(w.Ctx)
	if err != nil || len(set.called[trigger]) == 0 {
		return err
	}
	row, err := w.Row(o, record, "")
	if err != nil || row == nil {
		return err
	}
	for _, f := range set.called[trigger] {
		if f.object != o || fits != nil && !fits(f.detail.Own) || f.detail.Value != nil && f.detail.Value != cause["as"] {
			continue
		}
		if f.criteria != nil {
			if yes, err := f.criteria.Eval(w.e.OnRow(w.Ctx, w.Tx, w.C, nil, o, row, nil)); err != nil {
				return err
			} else if yes != true {
				continue
			}
		}
		once := f.once(record, w.e.Now(), w.C.zone)
		if once == nil && key != "" {
			once = fmt.Sprintf("%s:%d:%s", trigger, f.id, key)
		}
		if _, err := w.setOff(f, record, begun{by: w.Me(), values: row, once: once, cause: cause}); err != nil {
			return err
		}
	}
	return nil
}

func (w *Work) watch(o *Object, id int64, values map[string]any) error {
	if hushed(w.Ctx) {
		return nil
	}
	in, _ := w.Ctx.Value(running{}).(*inRun)
	type under struct {
		run, flow    int64
		number, step int
		state        string
	}
	var runs []under
	err := Each(w.Ctx, w.Tx, `SELECT r.id, v.flow_id, v.number, r.step, r.state FROM flow_run r JOIN flow_version v ON v.id = r.flow_version_id
		WHERE r.record_id = ? AND r.state IN ('running', 'waiting') AND (v.stop_when <> '' OR v.steps LIKE '%"holds"%')`, []any{id}, func(rows *sql.Rows) error {
		var u under
		err := rows.Scan(&u.run, &u.flow, &u.number, &u.step, &u.state)
		runs = append(runs, u)
		return err
	})
	if err != nil {
		return err
	}
	for _, r := range runs {
		if in != nil && in.run == r.run {
			continue
		}
		f, problems, err := w.e.version(w.Ctx, w.Tx, w.C, r.flow, r.number)
		if err != nil {
			return err
		} else if len(problems) > 0 || f.object != o {
			continue
		}
		if values == nil {
			if values, err = w.Row(o, id, ""); err != nil || values == nil {
				return err
			}
		}
		on := w.e.OnRow(w.Ctx, w.Tx, w.C, nil, o, values, nil)
		if f.stop != nil {
			if held, err := f.stop.Eval(on); err != nil {
				return err
			} else if held == true {
				if err := w.stopRun(r.run, r.step, f, id); err != nil {
					return err
				}
				continue
			}
		}
		if r.state == "waiting" && r.step < len(f.steps) && f.steps[r.step].holds != nil {
			if held, err := f.steps[r.step].holds.Eval(on); err != nil {
				return err
			} else if held == true {
				if err := w.Exec(`UPDATE job SET run_at = ?1 WHERE kind = 'flow_run' AND about = ?2 AND run_at > ?1`, w.Now, fmt.Sprint(r.run)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (w *Work) stopRun(run int64, step int, f *flow, record int64) error {
	line, _ := json.Marshal(Done{Step: step, At: w.Now, Did: "Stopped: its Stop when held", Held: f.spec.Stop})
	res, err := w.Tx.ExecContext(w.Ctx, `UPDATE flow_run SET state = 'stopped', outcome = 'stopped', step = ?, wake_at = NULL, ended_at = ?, steps_done = json_insert(steps_done, '$[#]', json(?))
		WHERE id = ? AND state IN ('running', 'waiting')`, step, w.Now, string(line), run)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil
	}
	for _, do := range []string{`UPDATE approval SET state = 'withdrawn' WHERE flow_run_id = ? AND state = 'pending'`, `DELETE FROM job WHERE kind = 'flow_run' AND about = CAST(? AS TEXT)`} {
		if err := w.Exec(do, run); err != nil {
			return err
		}
	}
	w.Events = append(w.Events, Event{f.object.Name, record})
	return w.Exec(`UPDATE flow SET last_run_at = ? WHERE id = ?`, w.Now, f.id)
}

type Ran struct {
	Started int     `json:"started"`
	Runs    []int64 `json:"run_ids"`
	Skipped []Unrun `json:"skipped"`
	URL     string  `json:"url"`
}

type Unrun struct {
	Record int64  `json:"record_id"`
	Why    string `json:"why"`
}

func (e *Engine) RunFlow(ctx context.Context, v *Viewer, id int64, records []int64, inputs map[string]any) (*Ran, error) {
	if v == nil || v.ID == 0 && !v.Admin {
		return nil, Refusing(403, i18n.T("flow.run_signed_in", "Only someone signed in runs a flow."))
	}
	if len(records) == 0 || len(records) > 250 {
		return nil, RefusingOn("record_ids", i18n.T("flow.run_count", "Run it on 1 to 250 records at once."))
	}
	c := e.Catalog()
	var on bool
	var number sql.NullInt64
	if err := e.db.QueryRowContext(ctx, `SELECT f.is_active, v.number FROM flow f LEFT JOIN flow_version v ON v.id = f.version_id WHERE f.id = ?`, id).Scan(&on, &number); err != nil {
		return nil, CmpErr(Ignore(err, sql.ErrNoRows), Refusing(404, i18n.T("flow.none_to_run", "There’s no such flow to run.")))
	}
	if !on || !number.Valid {
		if v.Admin {
			return nil, Refusing(400, i18n.T("flow.run_off", "Switch the flow on first: by hand, it runs the version that runs."))
		}
		return nil, Refusing(404, i18n.T("flow.none_to_run", "There’s no such flow to run."))
	}
	f, problems, err := e.version(ctx, e.db, c, id, int(number.Int64))
	switch {
	case err != nil:
		return nil, err
	case !f.may(v) || f.object == nil:
		return nil, Refusing(404, i18n.T("flow.none_to_run", "There’s no such flow to run."))
	case len(problems) > 0:
		return nil, &Error{Status: 400, Text: problems[0].Text, Msg: problems[0].Msg}
	}
	given, err := f.asked(inputs)
	if err != nil {
		return nil, err
	}
	cause := map[string]any{"hand": true}
	if len(given) > 0 {
		cause["inputs"] = given
	}
	ran := &Ran{Runs: []int64{}, Skipped: []Unrun{}}
	err = e.Write(ctx, v, func(w *Work) error {
		seen := map[int64]bool{}
		for _, record := range records {
			if seen[record] {
				continue
			}
			seen[record] = true
			row, err := w.Row(f.object, record, "change")
			if err != nil {
				return err
			}
			why := ""
			switch {
			case row == nil || row["_deleted_at"] != nil:
				why = "gone"
			case w.pending(f.object, record) != nil:
				why = "waits"
			case f.criteria != nil:
				if yes, err := f.criteria.Eval(w.e.OnRow(w.Ctx, w.Tx, w.C, v, f.object, row, row)); err != nil {
					return err
				} else if yes != true {
					why = "unmet"
				}
			}
			if b := (begun{by: NullID(v.ID), values: row, changed: "{}", cause: cause}); why == "" && len(f.spec.Match) > 0 {
				if held, err := w.matches(f, record, b); err != nil {
					return err
				} else if !held {
					why = "unmet"
				}
			}
			if why == "" {
				run, err := w.start(f.version, record, 0, NullID(v.ID), f.once(record, w.e.Now(), c.zone), "{}", cause)
				if err != nil {
					return err
				}
				if run != 0 {
					ran.Runs = append(ran.Runs, run)
					continue
				}
				why = "ran"
			}
			ran.Skipped = append(ran.Skipped, Unrun{record, why})
		}
		return nil
	})
	ran.Started = len(ran.Runs)
	base := strings.TrimSuffix(e.URL, "/")
	switch {
	case v.Admin:
		ran.URL = fmt.Sprintf("%s/setup/flows/%d?tab=runs", base, id)
	case len(records) == 1:
		ran.URL = fmt.Sprintf("%s/o/%s/%d", base, f.object.Name, records[0])
	default:
		ran.URL = base + "/o/" + f.object.Name
	}
	return ran, err
}

// asked is what a person gave a flow that asks for it, each held to its kind.
func (f *flow) asked(given map[string]any) (map[string]any, error) {
	out := map[string]any{}
	var wrong []FieldError
	for _, in := range f.detail.Inputs {
		value := given[in.Name]
		if text, is := value.(string); is && strings.TrimSpace(text) == "" {
			value = nil
		}
		if value == nil {
			if in.Needed {
				wrong = append(wrong, Wrong("inputs."+in.Name, i18n.T("field.needed", "{field} is needed.", "field", in.Label)))
			}
			continue
		}
		fits := false
		switch v := value.(type) {
		case string:
			_, notDay := time.Parse(time.DateOnly, v)
			fits = len(v) <= 4000 && (in.Kind == "text" || in.Kind == "date" && notDay == nil || in.Kind == "choice" && slices.Contains(in.Choices, v))
		case float64, json.Number, int, int64:
			fits = in.Kind == "number"
		case bool:
			fits = in.Kind == "yes"
		}
		if !fits {
			wrong = append(wrong, Wrong("inputs."+in.Name, i18n.T("flow.input_wrong", "{field} is {kind, select, number {a number} date {a day, like 2026-12-05} yes {yes or no} choice {one of its choices} other {text, of 4,000 characters at most}}.", "field", in.Label, "kind", in.Kind)))
		}
		out[in.Name] = value
	}
	if len(wrong) > 0 {
		return nil, &Error{Status: 400, Fields: wrong}
	}
	return out, nil
}

// callFlow starts the flow whose address was called: once, or for each record it matches.
func (e *Engine) callFlow(ctx context.Context, token, kind string, body []byte) ([]Took, error) {
	nowhere := Refusing(404, i18n.T("inbound.nowhere", "There’s no address here."))
	var id int64
	var number int
	if err := e.db.QueryRowContext(ctx, `SELECT f.id, v.number FROM flow f JOIN flow_version v ON v.id = f.version_id WHERE f.token_hash = ? AND f.is_active = 1 AND v.trigger_kind = 'called'`, hashed(token)).
		Scan(&id, &number); err != nil {
		return nil, CmpErr(Ignore(err, sql.ErrNoRows), nowhere)
	}
	f, problems, err := e.version(ctx, e.db, e.Catalog(), id, number)
	if err != nil {
		return nil, err
	} else if len(problems) > 0 {
		return nil, Refusing(409, i18n.T("flow.cant_run", "{flow} can't run: {problem}", "flow", f.name, "problem", problems[0].Text))
	}
	items, err := posted(body, kind)
	if err != nil {
		return nil, err
	}
	var sent any = items
	if len(items) == 1 {
		sent = items[0]
	}
	cause := map[string]any{"sent": sent}
	took := []Took{}
	return took, e.Write(ctx, nil, func(w *Work) error {
		records := []int64{0}
		if f.object != nil {
			raw, _ := json.Marshal(cause)
			r := newRun(f, 0)
			r.cause = raw
			x := &exec{e: e, C: w.C, r: r, V: FlowViewer(f.name)}
			d := &Doing{exec: x, Ctx: w.Ctx, W: w, Q: w.Tx}
			where, err := d.queried()
			if err != nil {
				return err
			}
			if records, _, err = e.idsOf(w.Ctx, w.Tx, w.C, nil, Query{Object: f.object.Name, Filters: where}, eachMost); err != nil {
				return err
			}
		}
		for _, record := range records {
			b := begun{cause: cause}
			if record != 0 {
				var err error
				if b.values, err = w.Row(f.object, record, ""); err != nil {
					return err
				}
				if f.criteria != nil {
					if yes, err := f.criteria.Eval(w.e.OnRow(w.Ctx, w.Tx, w.C, nil, f.object, b.values, nil)); err != nil {
						return err
					} else if yes != true {
						continue
					}
				}
			}
			run, err := w.setOff(f, record, b)
			if err != nil {
				return err
			} else if run != 0 {
				took = append(took, Took{Outcome: "started", ID: run})
			}
		}
		if len(took) == 0 {
			took = append(took, Took{Outcome: "nothing"})
		}
		return nil
	})
}

// FlowAddress gives a flow the address that calls it, in place of any it had.
func (e *Engine) FlowAddress(ctx context.Context, v *Viewer, id int64) (string, error) {
	if err := OnlyAdmin(v); err != nil {
		return "", err
	}
	token := newToken()
	err := e.Write(ctx, v, func(w *Work) error {
		var name string
		if err := w.Tx.QueryRowContext(w.Ctx, `UPDATE flow SET token_hash = ? WHERE id = ? RETURNING name`, hashed(token), id).Scan(&name); err != nil {
			return CmpErr(Ignore(err, sql.ErrNoRows), Refusing(404, i18n.T("flow.not_there", "There's no such flow.")))
		}
		return w.Audit("flow", "changed", name, map[string]any{"id": id, "address": "new"})
	})
	return e.inboundAddress(token), err
}

type FlowToRun struct {
	Named
	Inputs []Input `json:"inputs,omitempty"`
}

func (e *Engine) FlowsToRun(ctx context.Context, v *Viewer, object string) ([]FlowToRun, error) {
	c := e.Catalog()
	o, err := c.Object(object)
	if err != nil {
		return nil, err
	}
	type live struct {
		id     int64
		number int
	}
	var found []live
	if err := Each(ctx, e.db, `SELECT f.id, v.number FROM flow f JOIN flow_version v ON v.id = f.version_id WHERE f.is_active = 1 AND f.object_id = ? ORDER BY f.name COLLATE NOCASE`,
		[]any{o.ID}, func(rows *sql.Rows) error {
			var l live
			err := rows.Scan(&l.id, &l.number)
			found = append(found, l)
			return err
		}); err != nil {
		return nil, err
	}
	out := []FlowToRun{}
	for _, l := range found {
		f, problems, err := e.version(ctx, e.db, c, l.id, l.number)
		if err != nil {
			return nil, err
		}
		if len(problems) == 0 && f.may(v) {
			out = append(out, FlowToRun{Named{f.id, f.name}, f.detail.Inputs})
		}
	}
	return out, nil
}
