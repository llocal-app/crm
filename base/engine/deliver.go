package engine

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

var waits = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, 30 * time.Minute, time.Hour, 2 * time.Hour, 4 * time.Hour, 8 * time.Hour}

const patience = 24 * time.Hour

type Delivery struct {
	ID      int64   `json:"id"`
	Ref     string  `json:"ref"`
	About   string  `json:"about"`
	Run     *int64  `json:"flow_run_id"`
	Flow    *int64  `json:"flow_id"`
	Record  *int64  `json:"record_id"`
	Object  string  `json:"object,omitempty"`
	Name    string  `json:"name,omitempty"`
	State   string  `json:"state"`
	Tries   int     `json:"tries"`
	Status  *int    `json:"status"`
	Error   string  `json:"error,omitempty"`
	At      string  `json:"created_at"`
	TriedAt *string `json:"tried_at"`
	NextAt  *string `json:"next_at"`
}

type Called struct {
	State  string  `json:"state"`
	Tries  int     `json:"tries"`
	Status *int    `json:"status"`
	NextAt *string `json:"next_at"`
}

type asking struct {
	Method string `json:"method,omitempty"`
	Path   string `json:"path,omitempty"`
	Answer bool   `json:"-"`
	// Hushed is one that says what an address with headers of its own answered: it isn't kept once it has gone.
	Hushed bool `json:"hushed,omitempty"`
	body   []byte
}

func (e *Engine) deliver(ctx context.Context, hook, run, record int64, about string, ask asking, ref string) (int64, *answered, string, error) {
	var name string
	var paused bool
	if err := e.db.QueryRowContext(ctx, `SELECT name, paused_at IS NOT NULL FROM webhook WHERE id = ? AND kind = 'call' AND is_active = 1`, hook).Scan(&name, &paused); err != nil && err != sql.ErrNoRows {
		return 0, nil, "", err
	}
	var t attempt
	if !paused {
		var err error
		if t, err = e.try(ctx, hook, ask, ref); err != nil {
			return 0, nil, "", err
		}
	}
	t.again = t.again && !ask.Answer
	how, _ := json.Marshal(ask)
	var id int64
	err := e.Write(ctx, nil, func(w *Work) error {
		state, next := "sent", any(nil)
		switch {
		case paused:
			state = "held"
		case !t.ok && t.again:
			state, next = "waiting", w.e.Now().Add(max(waits[0], t.after)).UTC().Format(Stamp)
		case !t.ok:
			state = "failed"
		}
		body := string(ask.body)
		if ask.Hushed && (state == "sent" || state == "failed") {
			body = ""
		}
		err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO delivery (webhook_id, ref, flow_run_id, record_id, about, body, state, tries, status, error, created_at, tried_at, next_at, how)
			VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11, ?12, ?13, ?14)
			ON CONFLICT (ref) DO UPDATE SET body = excluded.body, state = excluded.state, tries = tries + excluded.tries, status = excluded.status, error = excluded.error,
				tried_at = excluded.tried_at, next_at = excluded.next_at RETURNING id`,
			hook, ref, NullID(run), NullID(record), about, body, state, map[bool]int{true: 0, false: 1}[paused], nullInt(t.status), errorOf(t), w.Now,
			map[bool]any{true: nil, false: w.Now}[paused], next, string(how)).Scan(&id)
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
		return 0, nil, "", err
	case paused && ask.Answer:
		return id, nil, "", Refusing(400, i18n.T("call.paused", "{name} is paused, so nothing answers: an Admin starts it again.", "name", name))
	case paused:
		return id, nil, fmt.Sprintf("%s is paused: the call waits until an Admin starts it again, and the run went on", name), nil
	case t.ok:
		return id, t.answer, t.said, nil
	case t.again:
		return id, nil, fmt.Sprintf("%s: it is tried again by itself for up to a day, and the run went on", strings.TrimSuffix(t.said, ".")), nil
	}
	return id, nil, "", &Error{Status: 400, Text: t.said}
}

// Call sends a body to an outside address once the write is done, and again by itself while the address is down.
func (w *Work) Call(hook, record int64, about string, body []byte) error {
	var id int64
	if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO delivery (webhook_id, ref, record_id, about, body, state, created_at, next_at) VALUES (?1, ?2, ?3, ?4, ?5, 'waiting', ?6, ?6) RETURNING id`,
		hook, rand.Text(), NullID(record), about, string(body), w.Now).Scan(&id); err != nil {
		return err
	}
	return w.e.Queue(w.Ctx, w.Tx, "delivery", fmt.Sprint(id), w.e.Now())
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

func (w *Work) answered(hook int64, ok bool) error {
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

func (e *Engine) redeliver(ctx context.Context, j *Job) error {
	id, _ := strconv.ParseInt(j.About, 10, 64)
	var hook int64
	var ref, body, state, created, how string
	var paused bool
	err := e.db.QueryRowContext(ctx, `SELECT d.webhook_id, d.ref, d.body, d.state, d.created_at, d.how, h.paused_at IS NOT NULL FROM delivery d JOIN webhook h ON h.id = d.webhook_id WHERE d.id = ?`, id).
		Scan(&hook, &ref, &body, &state, &created, &how, &paused)
	if err == sql.ErrNoRows || err == nil && state != "waiting" {
		j.Done = true
		return nil
	} else if err != nil {
		return err
	}
	if paused {
		j.Done = true
		return e.Write(ctx, nil, func(w *Work) error {
			return w.Exec(`UPDATE delivery SET state = 'held', next_at = NULL WHERE id = ? AND state = 'waiting'`, id)
		})
	}
	ask := asking{body: []byte(body)}
	if err := json.Unmarshal([]byte(how), &ask); err != nil {
		return err
	}
	t, err := e.try(ctx, hook, ask, ref)
	if err != nil {
		return err
	}
	return e.Write(ctx, nil, func(w *Work) error {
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
		if err := w.Exec(`UPDATE delivery SET state = ?, tries = tries + 1, status = ?, error = ?, tried_at = ?, next_at = ?, body = iif(?, '', body) WHERE id = ?`,
			state, nullInt(t.status), errorOf(t), w.Now, at, ask.Hushed && state != "waiting", id); err != nil {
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
			if o := c.ByID[kind]; e.Sees(ctx, v, Event{Object: o.Name, ID: *d.Record}) {
				d.Object, d.Name = o.Name, e.Called(v, o, name)
			}
		}
	}
	return out, nil
}

func (e *Engine) ResendDelivery(ctx context.Context, v *Viewer, id int64) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	return e.Write(ctx, v, func(w *Work) error {
		var paused, gone bool
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT h.paused_at IS NOT NULL, d.body = '' AND json_extract(d.how, '$.hushed') IS NOT NULL FROM delivery d JOIN webhook h ON h.id = d.webhook_id WHERE d.id = ? AND h.is_active = 1`, id).Scan(&paused, &gone); err == sql.ErrNoRows {
			return Refusing(404, i18n.T("call.no_delivery", "There’s no such call, or its address was removed."))
		} else if err != nil {
			return err
		} else if paused {
			return Refusing(409, i18n.T("call.paused_first", "Its address is paused: start it again first, and what was held is sent."))
		} else if gone {
			return Refusing(409, i18n.T("call.unkept", "What it sent isn’t kept, as it came of an address that is sent headers of its own. Run its flow again."))
		}
		if err := w.Exec(`UPDATE delivery SET state = 'waiting', next_at = ? WHERE id = ?`, w.Now, id); err != nil {
			return err
		}
		return w.e.Queue(w.Ctx, w.Tx, "delivery", fmt.Sprint(id), w.e.Now())
	})
}

func (e *Engine) StartWebhook(ctx context.Context, v *Viewer, id int64) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	return e.Write(ctx, v, func(w *Work) error {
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
		err = e.db.QueryRowContext(ctx, `SELECT f.id FROM flow f JOIN flow_version v ON v.id = f.version_id, json_tree(v.steps) s
			WHERE f.object_id = ? AND v.trigger_kind = 'any_change' AND s.key = 'webhook' AND s.atom = ?`, o.ID, hook).Scan(&flow)
		if err == sql.ErrNoRows {
			flow, err = e.SaveFlow(ctx, v, FlowSpec{Name: e.freeName(ctx, i18n.T("call.changes_flow", "Send {plural} to {name}", "plural", o.Plural, "name", name).String(), nil),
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

func (e *Engine) freeName(ctx context.Context, name string, within []int64) string {
	for n := 2; e.Exists(ctx, e.db, `SELECT 1 FROM flow WHERE name = ? AND within = ?`, name, placed(within)) == nil; n++ {
		name = fmt.Sprintf("%s %d", strings.TrimSuffix(name, fmt.Sprintf(" %d", n-1)), n)
	}
	return name
}

func (e *Engine) trimDeliveries(ctx context.Context, until time.Time) (bool, error) {
	return e.Sliced(ctx, until, `DELETE FROM delivery WHERE id IN (SELECT id FROM delivery WHERE state IN ('sent', 'failed') AND created_at < ? ORDER BY id LIMIT 200)`,
		e.Now().AddDate(0, 0, -30).UTC().Format(Stamp))
}
