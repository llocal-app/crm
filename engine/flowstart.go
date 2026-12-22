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

// How flows start beyond a write, and how a run under way stops: an activity written on a
// record, a case's promise warning or breaking, someone starting it by hand; and a version's
// Stop when, which ends a run whose record has come to meet it.

// once is the key a run for a record starts under when the flow starts once for it, or at
// most once a calendar day or week in the company's zone: nil when it starts each time.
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

// may says the viewer may start the flow by hand: an Admin, or someone holding a role it names.
func (f *flow) may(v *Viewer) bool {
	return v != nil && (v.Admin || slices.ContainsFunc(f.spec.RunBy, func(r string) bool { return slices.Contains(v.Roles, r) }))
}

// activityKind is what kind of activity an item is, as a flow names it: "" for none a flow starts on.
func activityKind(kind, direction string) string {
	switch kind {
	case "email":
		if direction == "in" {
			return "email_in"
		}
		return "email_out"
	case "call", "meeting", "note":
		return kind
	case "chat":
		if direction == "in" {
			return "chat_in"
		}
		return "chat_out"
	}
	return ""
}

// hears says an activity of a kind saying text is one the flow starts on, with the words it says.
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

// hear starts the flows each activity written in this transaction calls for, on each record it
// is on, once its links are made, and looks at the runs under way on those records. An item
// kept to one person, or written more than a day after it happened (a mailbox's past brought
// in), starts nothing.
func (w *work) hear() error {
	items := w.heard
	w.heard = nil
	if len(items) == 0 || hushed(w.ctx) {
		return nil
	}
	set, err := w.e.live(w.ctx)
	if err != nil {
		return err
	}
	in, _ := w.ctx.Value(running{}).(*inRun)
	for _, item := range items {
		var kind, text, occurred, created string
		var direction sql.NullString
		var private bool
		err := w.tx.QueryRowContext(w.ctx, `SELECT i.kind, i.direction, coalesce(i.subject, c.subject, '') || ' ' || i.body, i.occurred_at, i.created_at, c.private_user_id IS NOT NULL
			FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.id = ?`, item).Scan(&kind, &direction, &text, &occurred, &created, &private)
		if err == sql.ErrNoRows {
			continue
		} else if err != nil {
			return err
		}
		k := activityKind(kind, direction.String)
		at, _ := time.Parse(stamp, occurred)
		written, _ := time.Parse(stamp, created)
		if k == "" || private || at.Before(written.Add(-24*time.Hour)) {
			continue
		}
		depth, starter := 0, w.me()
		if in != nil {
			depth, starter = in.depth+1, nullID(in.starter)
		} else if direction.String == "in" {
			starter = nil
		}
		type on struct {
			id     int64
			object int64
		}
		var records []on
		if err := each(w.ctx, w.tx, `SELECT l.record_id, r.object_id FROM conversation_link l JOIN record r ON r.id = l.record_id
			WHERE l.conversation_id = (SELECT conversation_id FROM item WHERE id = ?) AND r.deleted_at IS NULL ORDER BY l.record_id`, []any{item}, func(rows *sql.Rows) error {
			var r on
			err := rows.Scan(&r.id, &r.object)
			records = append(records, r)
			return err
		}); err != nil {
			return err
		}
		for _, r := range records {
			o := w.c.byID[r.object]
			if o == nil {
				continue
			}
			if err := w.watch(o, r.id, nil); err != nil {
				return err
			}
			for _, f := range set.heard[o.Name] {
				said, ok := f.hears(k, text)
				if !ok || in != nil && in.flow == f.id {
					continue
				}
				row, err := w.row(o, r.id, "")
				if err != nil {
					return err
				}
				if f.criteria != nil {
					if yes, err := f.criteria.Eval(w.e.on(w.ctx, w.tx, w.c, nil, o, row, nil)); err != nil {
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
				if depth > 5 {
					in.stopped = append(in.stopped, f.name)
					continue
				}
				if _, err := w.start(f.version, r.id, depth, starter, f.once(r.id, w.e.Now(), w.c.zone), "{}", cause); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// tally counts the activities a flow starts on, in its last days, on a record's account: the
// record's own when it has none.
func (w *work) tally(f *flow, o *Object, id int64, row map[string]any) (int, error) {
	on := id
	if fl := o.byName["account_id"]; fl != nil && fl.lookup != nil && fl.lookup.Name == "account" && row["account_id"] != nil {
		on = num(row["account_id"])
	}
	n := 0
	err := each(w.ctx, w.tx, `SELECT i.kind, i.direction, coalesce(i.subject, c.subject, '') || ' ' || i.body FROM conversation_link l
		JOIN item i ON i.conversation_id = l.conversation_id JOIN conversation c ON c.id = i.conversation_id
		WHERE l.record_id = ? AND i.occurred_at > ? AND c.private_user_id IS NULL ORDER BY i.occurred_at DESC LIMIT 2000`,
		[]any{on, w.e.Now().AddDate(0, 0, -f.detail.Days).UTC().Format(stamp)}, func(rows *sql.Rows) error {
			var kind, text string
			var direction sql.NullString
			if err := rows.Scan(&kind, &direction, &text); err != nil {
				return err
			}
			if _, ok := f.hears(activityKind(kind, direction.String), text); ok {
				n++
			}
			return nil
		})
	return n, err
}

// late starts the flows a case's promise calls for as the tick tells it warned or broke: once
// for each promise.
func (w *work) late(kase, timer int64, metric string, warning bool) error {
	set, err := w.e.live(w.ctx)
	if err != nil || len(set.late) == 0 {
		return err
	}
	o := w.c.objects["case"]
	row, err := w.row(o, kase, "")
	if err != nil || row == nil {
		return err
	}
	for _, f := range set.late {
		if f.detail.Warning != warning || f.detail.Metric != "" && f.detail.Metric != metric {
			continue
		}
		if f.criteria != nil {
			if yes, err := f.criteria.Eval(w.e.on(w.ctx, w.tx, w.c, nil, o, row, nil)); err != nil {
				return err
			} else if yes != true {
				continue
			}
		}
		key := fmt.Sprintf("sla:%d:%d:%s", f.id, timer, map[bool]string{true: "warning", false: "breach"}[warning])
		if _, err := w.start(f.version, kase, 0, nil, cmp.Or(f.once(kase, w.e.Now(), w.c.zone), any(key)), "{}", map[string]any{"metric": metric, "warning": warning}); err != nil {
			return err
		}
	}
	return nil
}

// watch looks at the runs under way about a record just written: one whose version's Stop when
// now holds stops; one waiting until a condition holds that now does is brought forward.
// values are the record as it is stored, or nil to read it.
func (w *work) watch(o *Object, id int64, values map[string]any) error {
	if hushed(w.ctx) {
		return nil
	}
	in, _ := w.ctx.Value(running{}).(*inRun)
	type under struct {
		run, flow    int64
		number, step int
		state        string
	}
	var runs []under
	err := each(w.ctx, w.tx, `SELECT r.id, v.flow_id, v.number, r.step, r.state FROM flow_run r JOIN flow_version v ON v.id = r.flow_version_id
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
		f, problems, err := w.e.version(w.ctx, w.tx, w.c, r.flow, r.number)
		if err != nil {
			return err
		} else if len(problems) > 0 || f.object != o {
			continue
		}
		if values == nil {
			if values, err = w.row(o, id, ""); err != nil || values == nil {
				return err
			}
		}
		on := w.e.on(w.ctx, w.tx, w.c, nil, o, values, nil)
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
				if err := w.exec(`UPDATE job SET run_at = ?1 WHERE kind = 'flow_run' AND about = ?2 AND run_at > ?1`, w.now, fmt.Sprint(r.run)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// stopRun ends a run under way as stopped, with the Stop when that held on its line, and
// withdraws an approval it waits for, which frees the record.
func (w *work) stopRun(run int64, step int, f *flow, record int64) error {
	line, _ := json.Marshal(Done{Step: step, At: w.now, Did: "Stopped: its Stop when held", Held: f.spec.Stop})
	res, err := w.tx.ExecContext(w.ctx, `UPDATE flow_run SET state = 'stopped', step = ?, wake_at = NULL, ended_at = ?, steps_done = json_insert(steps_done, '$[#]', json(?))
		WHERE id = ? AND state IN ('running', 'waiting')`, step, w.now, string(line), run)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil
	}
	for _, do := range []string{`UPDATE approval SET state = 'withdrawn' WHERE flow_run_id = ? AND state = 'pending'`, `DELETE FROM job WHERE kind = 'flow_run' AND about = CAST(? AS TEXT)`} {
		if err := w.exec(do, run); err != nil {
			return err
		}
	}
	w.events = append(w.events, Event{f.object.Name, record})
	return w.exec(`UPDATE flow SET last_run_at = ? WHERE id = ?`, w.now, f.id)
}

// Ran is what starting a flow by hand did: the runs it started, and each record it started
// none for, with why: gone (not there, or not the viewer's to change), waits (for an
// approval), unmet (its If), ran (as often as the flow runs for a record).
type Ran struct {
	Started int     `json:"started"`
	Runs    []int64 `json:"run_ids"`
	Skipped []Unrun `json:"skipped"`
	URL     string  `json:"url"` // where to see them: the flow's runs for an Admin, else the record or the list
}

type Unrun struct {
	Record int64  `json:"record_id"`
	Why    string `json:"why"`
}

// RunFlow starts the version of a flow that runs on records, by hand, for whoever may change
// them and is an Admin or holds a role the flow names: its If is still asked, and how often it
// runs for a record still kept.
func (e *Engine) RunFlow(ctx context.Context, v *Viewer, id int64, records []int64) (*Ran, error) {
	if v == nil || v.ID == 0 && !v.Admin {
		return nil, refusing(403, i18n.T("flow.run_signed_in", "Only someone signed in runs a flow."))
	}
	if len(records) == 0 || len(records) > 250 {
		return nil, refusingOn("record_ids", i18n.T("flow.run_count", "Run it on 1 to 250 records at once."))
	}
	c := e.Catalog()
	var on bool
	var number sql.NullInt64
	if err := e.db.QueryRowContext(ctx, `SELECT f.is_active, v.number FROM flow f LEFT JOIN flow_version v ON v.id = f.version_id WHERE f.id = ?`, id).Scan(&on, &number); err != nil {
		return nil, cmpErr(ignore(err, sql.ErrNoRows), refusing(404, i18n.T("flow.none_to_run", "There’s no such flow to run.")))
	}
	if !on || !number.Valid {
		if v.Admin {
			return nil, refusing(400, i18n.T("flow.run_off", "Switch the flow on first: by hand, it runs the version that runs."))
		}
		return nil, refusing(404, i18n.T("flow.none_to_run", "There’s no such flow to run."))
	}
	f, problems, err := e.version(ctx, e.db, c, id, int(number.Int64))
	switch {
	case err != nil:
		return nil, err
	case !f.may(v) || f.object == nil:
		return nil, refusing(404, i18n.T("flow.none_to_run", "There’s no such flow to run."))
	case len(problems) > 0:
		return nil, &Error{Status: 400, Text: problems[0].Text}
	}
	ran := &Ran{Runs: []int64{}, Skipped: []Unrun{}}
	err = e.write(ctx, v, func(w *work) error {
		seen := map[int64]bool{}
		for _, record := range records {
			if seen[record] {
				continue
			}
			seen[record] = true
			row, err := w.row(f.object, record, "change")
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
				if yes, err := f.criteria.Eval(w.e.on(w.ctx, w.tx, w.c, v, f.object, row, row)); err != nil {
					return err
				} else if yes != true {
					why = "unmet"
				}
			}
			if why == "" {
				run, err := w.start(f.version, record, 0, nullID(v.ID), f.once(record, w.e.Now(), c.zone), "{}", map[string]any{"hand": true})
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

// FlowsToRun are the flows switched on about a kind of record that the viewer may start by
// hand, by name.
func (e *Engine) FlowsToRun(ctx context.Context, v *Viewer, object string) ([]Named, error) {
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
	if err := each(ctx, e.db, `SELECT f.id, v.number FROM flow f JOIN flow_version v ON v.id = f.version_id WHERE f.is_active = 1 AND f.object_id = ? ORDER BY f.name COLLATE NOCASE`,
		[]any{o.ID}, func(rows *sql.Rows) error {
			var l live
			err := rows.Scan(&l.id, &l.number)
			found = append(found, l)
			return err
		}); err != nil {
		return nil, err
	}
	out := []Named{}
	for _, l := range found {
		f, problems, err := e.version(ctx, e.db, c, l.id, l.number)
		if err != nil {
			return nil, err
		}
		if len(problems) == 0 && f.may(v) {
			out = append(out, Named{f.id, f.name})
		}
	}
	return out, nil
}
