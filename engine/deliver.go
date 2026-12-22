package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

// A flow's call outside is a delivery, kept with what it sends until the address answers. The
// first try is made as the step runs; one that may work later (a timeout, a refusal to
// connect, a 5xx, a 429) is tried again by itself, with growing waits and any Retry-After
// honoured, for about a day, under the same X-CRM-Delivery so the far end can drop a repeat.
// Any other answer is final. An address that has failed for a day without a success between is
// paused: what is due for it is held, and its Admins are told, until one starts it again.

// waits are how long a delivery waits before each try after the first; the last repeats.
var waits = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, 30 * time.Minute, time.Hour, 2 * time.Hour, 4 * time.Hour, 8 * time.Hour}

// patience is how long a delivery is tried, and how long an address may fail before it is paused.
const patience = 24 * time.Hour

// Delivery is one call outside as an address's log shows it.
type Delivery struct {
	ID      int64   `json:"id"`
	Ref     string  `json:"ref"`   // its X-CRM-Delivery
	About   string  `json:"about"` // the flow that sent it
	Run     *int64  `json:"flow_run_id"`
	Flow    *int64  `json:"flow_id"`
	Record  *int64  `json:"record_id"`
	Object  string  `json:"object,omitempty"`
	Name    string  `json:"name,omitempty"`
	State   string  `json:"state"` // sent, waiting, held, failed
	Tries   int     `json:"tries"`
	Status  *int    `json:"status"`
	Error   string  `json:"error,omitempty"`
	At      string  `json:"created_at"`
	TriedAt *string `json:"tried_at"`
	NextAt  *string `json:"next_at"`
}

// Called is where a run's call stands now, as its line shows it.
type Called struct {
	State  string  `json:"state"`
	Tries  int     `json:"tries"`
	Status *int    `json:"status"`
	NextAt *string `json:"next_at"`
}

// deliver sends a delivery's first try, unless its address is paused, and keeps it, by its
// ref: tried again for a run whose step is done again, it is the same delivery. It answers the
// delivery, what the run's line says, and a refusal when it failed for good.
func (e *Engine) deliver(ctx context.Context, hook, run, record int64, about string, body []byte, ref string) (int64, string, error) {
	var name string
	var paused bool
	if err := e.db.QueryRowContext(ctx, `SELECT name, paused_at IS NOT NULL FROM webhook WHERE id = ? AND kind = 'call' AND is_active = 1`, hook).Scan(&name, &paused); err != nil && err != sql.ErrNoRows {
		return 0, "", err
	}
	var t attempt
	if !paused {
		var err error
		if t, err = e.try(ctx, hook, body, ref); err != nil {
			return 0, "", err
		}
	}
	var id int64
	err := e.write(ctx, nil, func(w *work) error {
		state, next := "sent", any(nil)
		switch {
		case paused:
			state = "held"
		case !t.ok && t.again:
			state, next = "waiting", w.e.Now().Add(max(waits[0], t.after)).UTC().Format(Stamp)
		case !t.ok:
			state = "failed"
		}
		err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO delivery (webhook_id, ref, flow_run_id, record_id, about, body, state, tries, status, error, created_at, tried_at, next_at)
			VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11, ?12, ?13)
			ON CONFLICT (ref) DO UPDATE SET body = excluded.body, state = excluded.state, tries = tries + excluded.tries, status = excluded.status, error = excluded.error,
				tried_at = excluded.tried_at, next_at = excluded.next_at RETURNING id`,
			hook, ref, NullID(run), NullID(record), about, string(body), state, map[bool]int{true: 0, false: 1}[paused], nullInt(t.status), errorOf(t), w.Now,
			map[bool]any{true: nil, false: w.Now}[paused], next).Scan(&id)
		if err != nil || paused {
			return err
		}
		if state == "waiting" {
			if err := w.e.Queue(w.Ctx, w.Tx, "delivery", fmt.Sprint(id), w.e.Now().Add(max(waits[0], t.after))); err != nil {
				return err
			}
		}
		return w.answered(hook, t.ok)
	})
	switch {
	case err != nil:
		return 0, "", err
	case paused:
		return id, fmt.Sprintf("%s is paused: the call waits until an Admin starts it again, and the run went on", name), nil
	case t.ok:
		return id, t.said, nil
	case t.again:
		return id, fmt.Sprintf("%s: it is tried again by itself for up to a day, and the run went on", strings.TrimSuffix(t.said, ".")), nil
	}
	return id, "", &Error{Status: 400, Text: t.said}
}

func nullInt(n int) any {
	if n == 0 {
		return nil
	}
	return n
}

func errorOf(t attempt) string {
	if t.ok {
		return ""
	}
	return t.said
}

// answered notes how a try at an address went: a success ends its failing; a failure starts
// it, and once it has failed for a day the address is paused, what waits for it is held, and
// its Admins are told how to start it again.
func (w *work) answered(hook int64, ok bool) error {
	if ok {
		return w.Exec(`UPDATE webhook SET failing_since = NULL WHERE id = ?`, hook)
	}
	var since, name string
	var paused bool
	if err := w.Tx.QueryRowContext(w.Ctx, `UPDATE webhook SET failing_since = coalesce(failing_since, ?) WHERE id = ? RETURNING failing_since, name, paused_at IS NOT NULL`,
		w.Now, hook).Scan(&since, &name, &paused); err != nil {
		return err
	}
	if at, _ := time.Parse(Stamp, since); paused || w.e.Now().Sub(at) < patience {
		return nil
	}
	if err := w.Exec(`UPDATE webhook SET paused_at = ? WHERE id = ?`, w.Now, hook); err != nil {
		return err
	}
	if err := w.Exec(`UPDATE delivery SET state = 'held', next_at = NULL WHERE webhook_id = ? AND state = 'waiting'`, hook); err != nil {
		return err
	}
	admins, err := w.IDs(`SELECT id FROM _user u WHERE gone_at IS NULL AND (is_owner = 1 OR EXISTS (SELECT 1 FROM _user_role WHERE user_id = u.id AND role = 'admin'))`)
	said, _ := json.Marshal(map[string]any{"hook": name, "id": hook})
	for _, a := range admins {
		if err == nil {
			err = w.NotifyWith(a, "failed_job", nil, fmt.Sprintf("webhook:%d:%s", hook, w.Now), string(said))
		}
	}
	return err
}

// redeliver is a delivery's next try, as its job: done once it is answered, failed for good, or
// given up after a day; held while its address is paused.
func (e *Engine) redeliver(ctx context.Context, j *Job) error {
	id, _ := strconv.ParseInt(j.About, 10, 64)
	var hook int64
	var ref, body, state, created string
	var paused bool
	err := e.db.QueryRowContext(ctx, `SELECT d.webhook_id, d.ref, d.body, d.state, d.created_at, h.paused_at IS NOT NULL FROM delivery d JOIN webhook h ON h.id = d.webhook_id WHERE d.id = ?`, id).
		Scan(&hook, &ref, &body, &state, &created, &paused)
	if err == sql.ErrNoRows || err == nil && state != "waiting" {
		j.Done = true
		return nil
	} else if err != nil {
		return err
	}
	if paused {
		j.Done = true
		return e.write(ctx, nil, func(w *work) error {
			return w.Exec(`UPDATE delivery SET state = 'held', next_at = NULL WHERE id = ? AND state = 'waiting'`, id)
		})
	}
	t, err := e.try(ctx, hook, []byte(body), ref)
	if err != nil {
		return err
	}
	return e.write(ctx, nil, func(w *work) error {
		var tries int
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT tries FROM delivery WHERE id = ?`, id).Scan(&tries); err != nil {
			return err
		}
		began, _ := time.Parse(Stamp, created)
		next := w.e.Now().Add(max(waits[min(tries, len(waits)-1)], t.after))
		state, at := "sent", any(nil)
		switch {
		case t.ok:
		case t.again && w.e.Now().Before(began.Add(patience)):
			state, at = "waiting", sooner(next, began.Add(patience)).UTC().Format(Stamp)
		case t.again:
			state, t.said = "failed", i18n.T("call.gave_up", "{said} Given up after a day of tries.", "said", t.said).String()
		default:
			state = "failed"
		}
		if err := w.Exec(`UPDATE delivery SET state = ?, tries = tries + 1, status = ?, error = ?, tried_at = ?, next_at = ? WHERE id = ?`, state, nullInt(t.status), errorOf(t), w.Now, at, id); err != nil {
			return err
		}
		if state == "waiting" {
			j.Next = sooner(next, began.Add(patience))
		} else {
			j.Done = true
		}
		return w.answered(hook, t.ok)
	})
}

// Deliveries are an address's calls, newest first, before the one with the id given: what was
// sent and for which flow, how it stands, its tries and the last answer. For an Admin.
func (e *Engine) Deliveries(ctx context.Context, v *Viewer, hook, before int64, limit int) ([]Delivery, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if before <= 0 {
		before = 1 << 62
	}
	if e.Exists(ctx, e.db, `SELECT 1 FROM webhook WHERE id = ? AND kind = 'call'`, hook) != nil {
		return nil, Refusing(404, i18n.T("call.no_address", "There’s no such address."))
	}
	out := []Delivery{}
	err := Each(ctx, e.db, fmt.Sprintf(`SELECT d.id, d.ref, d.about, d.flow_run_id, (SELECT v.flow_id FROM flow_run r JOIN flow_version v ON v.id = r.flow_version_id WHERE r.id = d.flow_run_id),
		d.record_id, d.state, d.tries, d.status, d.error, d.created_at, d.tried_at, d.next_at FROM delivery d WHERE d.webhook_id = ? AND d.id < ? ORDER BY d.id DESC LIMIT %d`, limit),
		[]any{hook, before}, func(rows *sql.Rows) error {
			var d Delivery
			err := rows.Scan(&d.ID, &d.Ref, &d.About, &d.Run, &d.Flow, &d.Record, &d.State, &d.Tries, &d.Status, &d.Error, &d.At, &d.TriedAt, &d.NextAt)
			out = append(out, d)
			return err
		})
	if err != nil {
		return nil, err
	}
	c := e.Catalog()
	for i := range out {
		d := &out[i]
		if d.Record == nil {
			continue
		}
		var kind int64
		var name string
		if e.db.QueryRowContext(ctx, `SELECT object_id, name FROM record WHERE id = ?`, *d.Record).Scan(&kind, &name) == nil && c.ByID[kind] != nil {
			if o := c.ByID[kind]; e.Sees(ctx, v, Event{o.Name, *d.Record}) {
				d.Object, d.Name = o.Name, e.Called(v, o, name)
			}
		}
	}
	return out, nil
}

// ResendDelivery tries a delivery again now, whatever it came to, with the same
// X-CRM-Delivery. For an Admin; not while its address is paused.
func (e *Engine) ResendDelivery(ctx context.Context, v *Viewer, id int64) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	return e.write(ctx, v, func(w *work) error {
		var paused bool
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT h.paused_at IS NOT NULL FROM delivery d JOIN webhook h ON h.id = d.webhook_id WHERE d.id = ? AND h.is_active = 1`, id).Scan(&paused); err == sql.ErrNoRows {
			return Refusing(404, i18n.T("call.no_delivery", "There’s no such call, or its address was removed."))
		} else if err != nil {
			return err
		} else if paused {
			return Refusing(409, i18n.T("call.paused_first", "Its address is paused: start it again first, and what was held is sent."))
		}
		if err := w.Exec(`UPDATE delivery SET state = 'waiting', next_at = ? WHERE id = ?`, w.Now, id); err != nil {
			return err
		}
		return w.e.Queue(w.Ctx, w.Tx, "delivery", fmt.Sprint(id), w.e.Now())
	})
}

// StartWebhook starts a paused address again: what was held for it is sent now, and a day's
// failing is counted from its next failure. For an Admin.
func (e *Engine) StartWebhook(ctx context.Context, v *Viewer, id int64) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	return e.write(ctx, v, func(w *work) error {
		var name string
		if err := w.Tx.QueryRowContext(w.Ctx, `UPDATE webhook SET paused_at = NULL, failing_since = NULL WHERE id = ? AND kind = 'call' AND is_active = 1 RETURNING name`, id).Scan(&name); err != nil {
			return CmpErr(Ignore(err, sql.ErrNoRows), Refusing(404, i18n.T("call.no_address", "There’s no such address.")))
		}
		held, err := w.IDs(`UPDATE delivery SET state = 'waiting', next_at = ? WHERE webhook_id = ? AND state = 'held' RETURNING id`, w.Now, id)
		for _, d := range held {
			if err == nil {
				err = w.e.Queue(w.Ctx, w.Tx, "delivery", fmt.Sprint(d), w.e.Now())
			}
		}
		if err != nil {
			return err
		}
		return w.Audit("webhook", "changed", name, map[string]any{"paused": false})
	})
}

// SendChanges makes, for each object, a flow switched on that sends every change of its
// records (made, changed, deleted or restored) to an address: the CRM's webhook
// subscription, as flows. An object that already has one for the address keeps it. For an
// Admin; answers the flows' ids.
func (e *Engine) SendChanges(ctx context.Context, v *Viewer, hook int64, objects []string) ([]int64, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	var name string
	if err := e.db.QueryRowContext(ctx, `SELECT name FROM webhook WHERE id = ? AND kind = 'call' AND is_active = 1`, hook).Scan(&name); err != nil {
		return nil, CmpErr(Ignore(err, sql.ErrNoRows), Refusing(404, i18n.T("call.no_address", "There’s no such address.")))
	}
	if len(objects) == 0 {
		return nil, RefusingOn("objects", i18n.T("call.which_objects", "Pick the objects whose changes it is sent."))
	}
	c := e.Catalog()
	out := []int64{}
	for _, object := range objects {
		o, err := c.Object(object)
		if err != nil {
			return nil, err
		}
		var flow int64
		err = e.db.QueryRowContext(ctx, `SELECT f.id FROM flow f JOIN flow_version v ON v.id = f.version_id, json_each(v.steps) s
			WHERE f.object_id = ? AND v.trigger_kind = 'any_change' AND s.value->>'do' = 'call' AND s.value->>'webhook' = ?`, o.ID, hook).Scan(&flow)
		if err == sql.ErrNoRows {
			flow, err = e.SaveFlow(ctx, v, FlowSpec{Name: e.freeName(ctx, i18n.T("call.changes_flow", "Send {plural} to {name}", "plural", o.Plural, "name", name).String()),
				Object: o.Name, Trigger: "any_change", Steps: []Step{{Do: "call", Webhook: hook}}})
		}
		if err != nil {
			return nil, err
		}
		if err := e.SwitchFlow(ctx, v, flow, true, 0); err != nil {
			return nil, err
		}
		out = append(out, flow)
	}
	return out, nil
}

// freeName is a flow's name no other flow has: the name, or it with a number after it.
func (e *Engine) freeName(ctx context.Context, name string) string {
	for n := 2; e.Exists(ctx, e.db, `SELECT 1 FROM flow WHERE name = ?`, name) == nil; n++ {
		name = fmt.Sprintf("%s %d", strings.TrimSuffix(name, fmt.Sprintf(" %d", n-1)), n)
	}
	return name
}

// trimDeliveries removes deliveries finished more than 30 days ago, with what they sent.
func (e *Engine) trimDeliveries(ctx context.Context, until time.Time) (bool, error) {
	return e.Sliced(ctx, until, `DELETE FROM delivery WHERE id IN (SELECT id FROM delivery WHERE state IN ('sent', 'failed') AND created_at < ? ORDER BY id LIMIT 200)`,
		e.Now().AddDate(0, 0, -30).UTC().Format(Stamp))
}
