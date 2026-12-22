package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A run is a row worked a step at a time by the job runner. Each step is one transaction:
// what it does, and the run moved past it, commit together, so a step is done once whatever
// stops the app between two of them. A write starts runs in its own transaction, so a save
// that commits has its runs to come, and one undone has none.

// inRun rides on the context of a run's steps: its writes are the flow's.
type inRun struct {
	flow    int64
	run     int64
	depth   int
	starter int64
	stopped []string // flows its writes did not start: they would have been six deep
}

type running struct{}

// Done is one line of a run, step by step: what a step did, to which record, how long it
// took; why it failed; what it waits for.
type Done struct {
	Step    int    `json:"step"` // from 0
	At      string `json:"at"`
	Did     string `json:"did,omitempty"`
	Error   string `json:"error,omitempty"`
	Ms      int64  `json:"ms"`
	Record  int64  `json:"record_id,omitempty"` // the record it made or changed, where not the run's own
	Waiting string `json:"waiting,omitempty"`   // a time, or "approval"
	Answer  string `json:"answer,omitempty"`    // approved or rejected: an Ask's answer; yes or no: which way an If went
	Held    string `json:"held,omitempty"`      // a stopped run's: the Stop when that held, as written
	Object  string `json:"object,omitempty"`    // filled as it is read: Record's object and its name, to whoever may read it
	Name    string `json:"name,omitempty"`
	// Fix is what is wrong with the step itself, in an Admin's words, when the flow is what
	// must change: Error is then what the save was told.
	Fix string `json:"fix,omitempty"`
	// Delivery is a call step's call outside; Sent, filled as it is read, where it stands now.
	Delivery int64   `json:"delivery_id,omitempty"`
	Sent     *Called `json:"sent,omitempty"`
}

// blame says what a step that sets or makes a record lacks, when a rule refused the save for
// a field the step leaves as it is: the flow is what is wrong, not the record.
func (r *flowRun) blame(c *Catalog, refusal *Error) string {
	st := r.f.steps[r.step]
	o := r.f.object
	if st.Do == "create" {
		o = c.objects[st.Object]
	} else if st.Do != "set" {
		return ""
	}
	var lack []string
	for _, fe := range refusal.Fields {
		if _, set := st.Values[fe.Field]; !set && o.Field(fe.Field) != nil && !slices.Contains(lack, SentenceCase(o.Field(fe.Field).Label)) {
			lack = append(lack, SentenceCase(o.Field(fe.Field).Label))
		}
	}
	if len(lack) == 0 {
		return ""
	}
	return fmt.Sprintf("Step %d needs %s too.", r.step+1, strings.Join(lack, " and "))
}

func (e *Engine) automation() {
	e.jobs["flow_run"], e.jobs["flow_clock"], e.jobs["delivery"] = e.runJob, e.clock, e.redeliver
	e.steps()
	e.Repeat("trim_runs", e.trimRuns, e.tonight)
}

// flowViewer is who a flow acts as: itself, with the right to everything, named in history.
func flowViewer(name string) *Viewer {
	return &Viewer{Name: name, Roles: []string{"admin"}, Admin: true, Through: "flow: " + name}
}

// started starts the runs a record's write calls for: every flow switched on whose trigger
// and criteria it meets, except the flow whose step made the write, and none six deep.
func (w *work) started(ch *Change) error {
	if hushed(w.ctx) {
		return nil
	}
	set, err := w.e.live(w.ctx)
	if err != nil || len(set.on[ch.Object.Name]) == 0 {
		return err
	}
	in, _ := w.ctx.Value(running{}).(*inRun)
	depth, starter := 0, w.me()
	if in != nil {
		depth, starter = in.depth+1, nullID(in.starter)
	}
	on := w.e.on(w.ctx, w.tx, w.c, w.v, ch.Object, ch.Values, ch.Old)
	changed, err := w.changed(ch)
	if err != nil {
		return err
	}
	held, _ := w.ctx.Value(applying{}).(int64)
	event := ch.Event
	if event == "" {
		event = map[bool]string{true: "made", false: "changed"}[ch.New]
	}
	for _, f := range set.on[ch.Object.Name] {
		switch {
		case in != nil && in.flow == f.id, f.id == held:
			continue
		case f.trigger == "any_change":
		case f.trigger == "deleted" || f.trigger == "restored" || ch.Event != "":
			if f.trigger != event {
				continue
			}
		case f.trigger == "made" && !ch.New, f.trigger == "changed" && ch.New:
			continue
		case f.trigger == "field_becomes" && !(ch.Changed(f.detail.Field) && same(ch.Values[f.detail.Field], f.becomes)):
			continue
		}
		if f.criteria != nil {
			if yes, err := f.criteria.Eval(on); err != nil {
				return err
			} else if yes != true {
				continue
			}
		}
		if depth > 5 {
			in.stopped = append(in.stopped, f.name)
			continue
		}
		run, err := w.start(f.version, ch.ID, depth, starter, f.once(ch.ID, w.e.Now(), w.c.zone), changed, map[string]any{"event": event})
		if err != nil {
			return err
		}
		if slices.Contains(w.self, f.id) {
			if err := w.ownAnswer(run, ch.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

func nullID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

// changed is what a change to a record changed, as a person reads it: each field's value
// before and after, a lookup by the name of what it points at. Nothing for a new record.
func (w *work) changed(ch *Change) (string, error) {
	out := map[string][2]any{}
	for _, f := range ch.Object.Fields {
		if ch.New || f.Type == "formula" || f.Type == "long_text" || !ch.Changed(f.Name) {
			continue
		}
		was, is := ch.Old[f.Name], ch.Values[f.Name]
		if f.Lookup != "" {
			var err error
			if was, err = w.named(f.Lookup, was); err != nil {
				return "", err
			}
			if is, err = w.named(f.Lookup, is); err != nil {
				return "", err
			}
		}
		out[f.Name] = [2]any{was, is}
	}
	said, err := json.Marshal(out)
	return string(said), err
}

// named is the name of the record an id points at, or nil.
func (w *work) named(object string, id any) (any, error) {
	if id == nil {
		return nil, nil
	}
	table := "record"
	if o := w.c.objects[object]; o != nil && o.Kind == "kit" {
		table = ident(o.Table)
	}
	var name sql.NullString
	err := w.tx.QueryRowContext(w.ctx, `SELECT name FROM `+table+` WHERE id = ?`, id).Scan(&name)
	if err == sql.ErrNoRows || !name.Valid {
		return nil, nil
	}
	return name.String, err
}

// start makes a run and the job that works it. once, where given, makes it the only run
// ever started for what it names; changed is the change that started it, cause anything else
// that did. It says the run's number, 0 when once had started one.
func (w *work) start(version int64, record any, depth int, starter, once any, changed string, cause map[string]any) (int64, error) {
	if cause == nil {
		cause = map[string]any{}
	}
	why, _ := json.Marshal(cause)
	res, err := w.tx.ExecContext(w.ctx, `INSERT INTO flow_run (flow_version_id, record_id, depth, started_by, once, started_at, changed, cause) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (once) WHERE once IS NOT NULL DO NOTHING`, version, record, depth, starter, once, w.now, changed, string(why))
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, nil
	}
	id, _ := res.LastInsertId()
	return id, w.e.Queue(w.ctx, w.tx, "flow_run", fmt.Sprint(id), w.e.Now())
}

// flowRun is a run as its job reads it.
type flowRun struct {
	id, record, starter int64
	state               string
	step, depth         int
	wake                sql.NullString
	done                []Done
	f                   *flow
	problems            []FieldError
	// cause and changed are what started it, as a call outside sends them.
	cause, changed json.RawMessage
}

func (e *Engine) loadRun(ctx context.Context, q queryer, id int64) (*flowRun, error) {
	r := &flowRun{id: id}
	var flowID int64
	var number int
	var done, cause, changed string
	err := q.QueryRowContext(ctx, `SELECT r.state, r.step, r.wake_at, r.depth, coalesce(r.started_by, 0), coalesce(r.record_id, 0), r.steps_done, v.flow_id, v.number, r.cause, r.changed
		FROM flow_run r JOIN flow_version v ON v.id = r.flow_version_id WHERE r.id = ?`, id).Scan(&r.state, &r.step, &r.wake, &r.depth, &r.starter, &r.record, &done, &flowID, &number, &cause, &changed)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(done), &r.done); err != nil {
		return nil, err
	}
	r.cause, r.changed = json.RawMessage(cause), json.RawMessage(changed)
	r.f, r.problems, err = e.version(ctx, q, e.Catalog(), flowID, number)
	return r, err
}

var errTaken = errors.New("another worker did this step")

// runJob works a run's steps, as many as fit in a slice: up to a wait, an ask, the end, or
// a failure, which ends the run with its sentence.
func (e *Engine) runJob(ctx context.Context, j *Job) error {
	id, _ := strconv.ParseInt(j.About, 10, 64)
	r, err := e.loadRun(ctx, e.db, id)
	if err == sql.ErrNoRows {
		j.Done = true
		return nil
	} else if err != nil {
		return err
	}
	switch {
	case r.state == "waiting" && !r.wake.Valid, r.state != "waiting" && r.state != "running":
		// An ask's answer queues it again.
		j.Done = true
		return nil
	case r.state == "waiting":
		if wake, _ := time.Parse(stamp, r.wake.String); wake.After(e.Now()) {
			// A run waiting until a condition holds is looked at each hour, and goes on once it does.
			if held, err := e.heldNow(ctx, r); err != nil || !held {
				j.Next = sooner(wake, e.Now().Add(time.Hour))
				return err
			}
		}
	}
	// Runs about one record go in the order they started.
	if r.record != 0 && e.exists(ctx, e.db, `SELECT 1 FROM flow_run WHERE record_id = ? AND id < ? AND state = 'running'`, r.record, r.id) == nil {
		j.Next = e.Now().Add(15 * time.Second)
		return nil
	}
	if len(r.problems) > 0 {
		j.Done = true
		return e.fail(ctx, r, r.problems[0].Text, "")
	}
	for until := time.Now().Add(slice); ; {
		if r.step >= len(r.f.steps) {
			j.Done = true
			return e.write(ctx, nil, func(w *work) error {
				return cmpErr(w.exec(`UPDATE flow_run SET state = 'done', ended_at = ? WHERE id = ? AND state = 'running'`, w.now, r.id),
					w.exec(`UPDATE flow SET last_run_at = ? WHERE id = ?`, w.now, r.f.id))
			})
		}
		if time.Now().After(until) {
			return nil
		}
		out, err := e.doStep(ctx, r)
		var refusal *Error
		var wait *rateLimited
		switch {
		case err == errTaken:
			return nil
		case errors.As(err, &wait):
			j.Next = e.Now().Add(wait.after)
			return nil
		case errors.As(err, &refusal):
			j.Done = true
			return e.fail(ctx, r, refusal.Error(), r.blame(e.Catalog(), refusal))
		case err != nil:
			return err
		case out.stopped:
			j.Done = true
			return nil
		case out.wake != nil && out.stay:
			j.Next = sooner(*out.wake, e.Now().Add(time.Hour))
			return nil
		case out.wake != nil:
			j.Next = *out.wake
			return nil
		case out.asked:
			j.Done = true
			return nil
		}
		r.step++
		r.done = append(r.done, out.d)
	}
}

type outcome struct {
	d     Done
	wake  *time.Time
	asked bool
	// stay keeps the run on its step, waiting until a condition holds; quiet adds no line,
	// since the step's first already says what it waits for.
	stay, quiet bool
	stopped     bool
}

// exec does a run's steps, or with dry says what each would do and does nothing.
type exec struct {
	e   *Engine
	c   *Catalog
	r   *flowRun
	v   *Viewer
	dry bool
	// ahead is what the step did outside the app before its transaction.
	ahead *ahead
	// plain renders each merged value as plain words: a mail to a stranger, on a record a
	// public form made, carries nothing they typed that could be a link, an address or a number.
	plain bool
}

type ahead struct {
	row          map[string]any
	skipped, did string
	delivery     int64
	err          error
}

var unplain = regexp.MustCompile(`(?i)@|://|^www\.|\w\.[a-z]{2,}|\d.*\d.*\d`)

// plainWords is what a stranger typed with every word that could be a link, an address or a
// phone number left out, at most 80 characters.
func plainWords(typed string) string {
	words := strings.Fields(typed)
	words = slices.DeleteFunc(words, unplain.MatchString)
	if out := []rune(strings.Join(words, " ")); len(out) > 80 {
		return strings.TrimSpace(string(out[:80]))
	}
	return strings.Join(words, " ")
}

// doStep does the run's next step in one transaction with the run moved past it. A call
// outside is made before it: nothing holds the writer while waiting on another's server.
func (e *Engine) doStep(ctx context.Context, r *flowRun) (outcome, error) {
	began := time.Now()
	x := &exec{e: e, c: e.Catalog(), r: r, v: flowViewer(r.f.name)}
	if out := e.stepKinds.of[r.f.steps[r.step].Do].Outside; out != nil {
		if do := out(r.f.steps[r.step].Step); do != nil {
			if err := x.reach(ctx, do); err != nil {
				return outcome{}, err
			}
		}
	}
	in := &inRun{flow: r.f.id, run: r.id, depth: r.depth, starter: r.starter}
	var out outcome
	err := e.joined(context.WithValue(ctx, running{}, in), x.v, func(w *work) error {
		res, err := w.tx.ExecContext(w.ctx, `UPDATE flow_run SET step = step + 1, state = 'running', wake_at = NULL WHERE id = ? AND step = ? AND state IN ('running', 'waiting')`, r.id, r.step)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return errTaken
		}
		if out.stopped, err = x.stops(w); err != nil || out.stopped {
			return err
		}
		if out, err = x.act(w.ctx, w, r.step); err != nil {
			return err
		}
		if len(in.stopped) > 0 {
			out.d.Did += fmt.Sprintf(". Did not start %s: flows start flows five deep at most", strings.Join(in.stopped, ", "))
		}
		out.d.Ms = time.Since(began).Milliseconds()
		state, wake, step := "running", any(nil), r.step+1
		if out.wake != nil {
			state, wake = "waiting", out.wake.UTC().Format(stamp)
		} else if out.asked {
			state = "waiting"
		}
		if out.stay {
			step = r.step
		}
		if out.quiet {
			return w.exec(`UPDATE flow_run SET state = ?, wake_at = ?, step = ? WHERE id = ?`, state, wake, step, r.id)
		}
		line, _ := json.Marshal(out.d)
		return w.exec(`UPDATE flow_run SET state = ?, wake_at = ?, step = ?, steps_done = json_insert(steps_done, '$[#]', json(?)) WHERE id = ?`, state, wake, step, string(line), r.id)
	})
	return out, err
}

func (x *exec) reach(ctx context.Context, do func(*Doing) (string, error)) (err error) {
	d := &Doing{exec: x, ctx: ctx, q: x.e.db, st: x.r.f.steps[x.r.step], i: x.r.step}
	x.ahead = &ahead{}
	if x.ahead.row, err = x.row(ctx, d.q); err != nil {
		return err
	}
	if x.ahead.skipped, err = x.skip(ctx, d.q, d.st, x.ahead.row); err != nil || x.ahead.skipped != "" {
		return err
	}
	d.row = x.ahead.row
	x.ahead.did, x.ahead.err = do(d)
	var refusal *Error
	if !errors.As(x.ahead.err, &refusal) {
		return x.ahead.err
	}
	return nil
}

func (x *exec) act(ctx context.Context, w *work, i int) (outcome, error) {
	d := &Doing{exec: x, ctx: ctx, w: w, q: x.e.db, st: x.r.f.steps[i], i: i, out: outcome{d: Done{Step: i, At: x.e.now()}}}
	if w != nil {
		d.q = w.tx
	}
	var err error
	if x.ahead != nil {
		d.row, d.out.d.Did = x.ahead.row, x.ahead.skipped
	} else if d.row, err = x.row(ctx, d.q); err == nil {
		d.out.d.Did, err = x.skip(ctx, d.q, d.st, d.row)
	}
	if err == nil && d.out.d.Did == "" {
		err = x.e.stepKinds.of[d.st.Do].Do(d)
	}
	return d.out, err
}

// joined is Atomic with the work in hand: writes given its context join its transaction.
func (e *Engine) joined(ctx context.Context, v *Viewer, do func(*work) error) error {
	return e.write(ctx, v, func(w *work) error {
		w.ctx = context.WithValue(w.ctx, joined{}, w)
		return do(w)
	})
}

// fail ends a run with the sentence that says why, on the step it stopped at, and tells
// whoever looks after flows: the Admins.
func (e *Engine) fail(ctx context.Context, r *flowRun, why, fix string) error {
	return e.write(ctx, nil, func(w *work) error {
		line, _ := json.Marshal(Done{Step: r.step, At: w.now, Error: why, Fix: fix})
		res, err := w.tx.ExecContext(w.ctx, `UPDATE flow_run SET state = 'failed', error = ?, ended_at = ?, wake_at = NULL, steps_done = json_insert(steps_done, '$[#]', json(?))
			WHERE id = ? AND state IN ('running', 'waiting')`, why, w.now, string(line), r.id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		if err := w.exec(`UPDATE flow SET last_run_at = ? WHERE id = ?`, w.now, r.f.id); err != nil {
			return err
		}
		admins, err := w.ids(`SELECT id FROM _user u WHERE gone_at IS NULL AND (is_owner = 1 OR EXISTS (SELECT 1 FROM _user_role WHERE user_id = u.id AND role = 'admin'))`)
		for _, a := range admins {
			if err == nil {
				err = w.tell(a, "flow", nullID(r.record), fmt.Sprintf("%s failed at step %d: %s", r.f.name, r.step+1, cmp.Or(fix, why)), fmt.Sprintf("flow_run:%d:%d", r.id, r.step))
			}
		}
		return err
	})
}

func (w *work) ids(query string, args ...any) ([]int64, error) {
	return idsIn(w.ctx, w.tx, query, args...)
}

func idsIn(ctx context.Context, q queryer, query string, args ...any) ([]int64, error) {
	var out []int64
	err := each(ctx, q, query, args, func(rows *sql.Rows) error {
		var id int64
		err := rows.Scan(&id)
		out = append(out, id)
		return err
	})
	return out, err
}

// tell puts a line with words of its own on someone's bell, once for what once names.
func (w *work) tell(user int64, kind string, record any, body, once string) error {
	res, err := w.tx.ExecContext(w.ctx, `INSERT INTO notification (user_id, kind, record_id, actor_id, body, once, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id, once) WHERE once IS NOT NULL DO NOTHING`, user, kind, record, w.me(), body, once, w.now)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 1 {
		w.events = append(w.events, Event{"notification", user})
	}
	return nil
}

// row is the run's record as it is stored now: nil for a run about none.
func (x *exec) row(ctx context.Context, q queryer) (map[string]any, error) {
	o := x.r.f.object
	if o == nil || x.r.record == 0 {
		return nil, nil
	}
	query, args, keys := x.e.rowSQL(x.c, nil, o, x.r.record, "")
	values, into := make([]any, len(keys)), make([]any, len(keys))
	for i := range values {
		into[i] = &values[i]
	}
	if err := q.QueryRowContext(ctx, query, args...).Scan(into...); err == sql.ErrNoRows {
		return nil, refuse(400, "The %s is no longer there.", strings.ToLower(o.Label))
	} else if err != nil {
		return nil, err
	}
	row := make(map[string]any, len(keys))
	for i, k := range keys {
		row[k] = values[i]
	}
	// A flow that starts when a record is deleted reads it in the bin, as it was.
	if row["_deleted_at"] != nil && x.r.f.trigger != "deleted" && x.r.f.trigger != "any_change" {
		return nil, refuse(400, "The %s is in the Recycle Bin.", strings.ToLower(o.Label))
	}
	return row, nil
}

func (x *exec) eval(ctx context.Context, q queryer, f *Formula, row map[string]any) (any, error) {
	return f.Eval(x.e.on(ctx, q, x.c, nil, x.r.f.object, row, nil))
}

// skip says why a step is passed over: its If is not met, or it is for the other answer.
func (x *exec) skip(ctx context.Context, q queryer, st step, row map[string]any) (string, error) {
	if st.On != "" {
		// An Ask's answer for a step on approved or rejected; an If's way for one on yes or no.
		ways := []string{"approved", "rejected"}
		if st.On == "yes" || st.On == "no" {
			ways = []string{"yes", "no"}
		}
		answer := ""
		for _, d := range x.r.done {
			if slices.Contains(ways, d.Answer) {
				answer = d.Answer
			}
		}
		switch {
		case answer == "" && x.dry:
			return "", nil
		case answer != st.On:
			return "Skipped: only if " + map[string]string{"approved": "approved", "rejected": "declined", "yes": "its If held", "no": "its If didn’t hold"}[st.On] + ".", nil
		}
	}
	if st.cond != nil && st.Do != "branch" {
		yes, err := x.eval(ctx, q, st.cond, row)
		if err != nil || yes != true {
			return "Skipped: its condition wasn’t met.", err
		}
	}
	return "", nil
}

// render fills a message's merge fields from the record.
func (x *exec) render(ctx context.Context, q queryer, parts []part, row map[string]any) (string, error) {
	var b strings.Builder
	for _, p := range parts {
		if p.f == nil {
			b.WriteString(p.text)
			continue
		}
		var said string
		if p.field != nil {
			said = x.c.said(ctx, q, p.field, row[p.field.Name])
		} else if v, err := x.eval(ctx, q, p.f, row); err != nil {
			return "", err
		} else if v != nil {
			said = fmt.Sprint(v)
		}
		if x.plain {
			said = plainWords(said)
		}
		b.WriteString(said)
	}
	return b.String(), nil
}

// heldNow says a waiting run waits at its step until a condition holds, and that it holds of
// the record now, or the record can no longer be read: then its step is what says so.
func (e *Engine) heldNow(ctx context.Context, r *flowRun) (bool, error) {
	if r.step >= len(r.f.steps) || r.f.steps[r.step].holds == nil || !slices.ContainsFunc(r.done, func(d Done) bool { return d.Step == r.step && d.Waiting != "" }) {
		return false, nil
	}
	x := &exec{e: e, c: e.Catalog(), r: r}
	row, err := x.row(ctx, e.db)
	var refusal *Error
	if errors.As(err, &refusal) {
		return true, nil
	} else if err != nil {
		return false, err
	}
	held, err := x.eval(ctx, e.db, r.f.steps[r.step].holds, row)
	return held == true, err
}

// stops ends the run in its step's transaction when its Stop when holds of the record.
func (x *exec) stops(w *work) (bool, error) {
	if x.r.f.stop == nil {
		return false, nil
	}
	row, err := x.row(w.ctx, w.tx)
	var refusal *Error
	if errors.As(err, &refusal) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	if held, err := x.eval(w.ctx, w.tx, x.r.f.stop, row); err != nil || held != true {
		return false, err
	}
	return true, w.stopRun(x.r.id, x.r.step, x.r.f, x.r.record)
}

// TryFlow says what a flow would do to a record as it is now, and does nothing: whether its
// criteria are met, then each step in turn. For an Admin, before saving it.
func (e *Engine) TryFlow(ctx context.Context, v *Viewer, spec FlowSpec, record int64) ([]Done, error) {
	if v == nil || !v.Admin {
		return nil, refuse(403, "Only an Admin tries flows.")
	}
	c := e.Catalog()
	if err := e.vouch(ctx, e.db, &spec); err != nil {
		return nil, err
	}
	f, problems := e.compile(ctx, e.db, c, spec)
	if len(problems) > 0 {
		return nil, &Error{Status: 400, Fields: problems}
	}
	x := &exec{e: e, c: c, r: &flowRun{record: record, f: f}, v: flowViewer(f.name), dry: true}
	row, err := x.row(ctx, e.db)
	var refusal *Error
	if errors.As(err, &refusal) {
		return nil, refuse(404, "There's no such %s to try it on.", strings.ToLower(f.object.Label))
	} else if err != nil {
		return nil, err
	}
	if f.criteria != nil {
		yes, err := f.criteria.Eval(e.on(ctx, e.db, c, v, f.object, row, row))
		if err != nil {
			return nil, err
		}
		if yes != true {
			return []Done{{Step: -1, Did: "Its criteria are not met by this " + strings.ToLower(f.object.Label) + ": nothing would run."}}, nil
		}
	}
	out := []Done{}
	for i := range f.steps {
		x.r.step = i
		one, err := x.act(ctx, nil, i)
		if errors.As(err, &refusal) {
			one.d.Error = refusal.Error()
		} else if err != nil {
			return nil, err
		}
		out = append(out, one.d)
		x.r.done = out
	}
	return out, nil
}
