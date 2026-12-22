package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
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

func (e *Engine) automation(ctx context.Context) error {
	e.jobs["flow_run"], e.jobs["flow_clock"], e.jobs["trim_runs"], e.jobs["delivery"] = e.runJob, e.clock, e.trimRuns, e.redeliver
	e.outside = public
	_, err := e.db.ExecContext(ctx, `INSERT INTO job (kind, about, run_at) VALUES ('trim_runs', '', ?) ON CONFLICT (kind, about) DO NOTHING`, e.quiet(e.Catalog(), e.Now()).UTC().Format(stamp))
	return err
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
	e    *Engine
	c    *Catalog
	r    *flowRun
	v    *Viewer
	dry  bool
	call func() (string, error) // a call's outcome, had before the step's transaction
	// delivery is the call outside a call step made, kept and tried again until it is answered.
	delivery int64
	// plain renders each merged value as plain words: a mail to a stranger, on a record a
	// public form made, carries nothing they typed that could be a link, an address or a number.
	plain bool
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
	if st := r.f.steps[r.step]; st.Do == "call" || st.outside() {
		row, err := x.row(ctx, e.db)
		if err != nil {
			return outcome{}, err
		}
		if skip, err := x.skip(ctx, e.db, st, row); err != nil || skip != "" {
			x.call = func() (string, error) { return skip, err }
		} else if st.Do == "call" {
			id, did, err := e.deliver(ctx, st.Webhook, r.id, r.record, r.f.name, x.payload(row), fmt.Sprintf("%d.%d", r.id, r.step))
			var refusal *Error
			if err != nil && !errors.As(err, &refusal) {
				return outcome{}, err
			}
			x.delivery = id
			x.call = func() (string, error) { return did, err }
		} else {
			did, err := x.tellOutside(ctx, st, row)
			var wait *rateLimited
			if errors.As(err, &wait) {
				return outcome{}, err
			}
			x.call = func() (string, error) { return did, err }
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
	var out []int64
	err := each(w.ctx, w.tx, query, args, func(rows *sql.Rows) error {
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

// values works out what a set or a create gives each field: as stored, to be sent as a
// person sends it. A formula's money is in main units and its percent a fraction.
func (x *exec) values(ctx context.Context, q queryer, st step, o *Object, row map[string]any) (map[string]any, []string, error) {
	out, labels := map[string]any{}, []string{}
	for name, v := range st.values {
		f := o.byName[name]
		labels = append(labels, SentenceCase(f.Label))
		formula, ok := v.(*Formula)
		if !ok {
			out[name] = v
			continue
		}
		got, err := x.eval(ctx, q, formula, row)
		if err != nil {
			return nil, nil, err
		}
		if n, ok := got.(float64); ok {
			switch f.as() {
			case "currency":
				got = int64(math.Round(n * math.Pow10(x.c.Company.Digits)))
			case "percent":
				got = n * 100
			}
		}
		out[name] = got
	}
	slices.Sort(labels)
	return out, labels, nil
}

func (x *exec) name(ctx context.Context, q queryer, query string, id int64) string {
	var name string
	q.QueryRowContext(ctx, query, id).Scan(&name)
	return name
}

// act does a step, or with dry says what it would do. w is the step's transaction; nil in a
// dry run, which reads from the file as it is.
func (x *exec) act(ctx context.Context, w *work, i int) (outcome, error) {
	st := x.r.f.steps[i]
	var q queryer = x.e.db
	if w != nil {
		q = w.tx
	}
	now := x.e.Now()
	out := outcome{d: Done{Step: i, At: now.UTC().Format(stamp)}}
	d := &out.d
	would := func(dry, did string) {
		if d.Did = did; x.dry {
			d.Did = dry
		}
	}
	if st.Do == "call" && !x.dry {
		did, err := x.call()
		d.Did, d.Delivery = did, x.delivery
		return out, err
	}
	row, err := x.row(ctx, q)
	if err != nil {
		return out, err
	}
	if d.Did, err = x.skip(ctx, q, st, row); err != nil || d.Did != "" {
		return out, err
	}
	o := x.r.f.object
	user := `SELECT name FROM _user WHERE id = ?`
	team := `SELECT name FROM _group WHERE id = ?`
	switch st.Do {
	case "set":
		values, labels, err := x.values(ctx, q, st, o, row)
		if err != nil {
			return out, err
		}
		would("Would set "+strings.Join(labels, ", "), "Set "+strings.Join(labels, ", "))
		if !x.dry {
			return out, x.e.Update(ctx, x.v, o.Name, x.r.record, values, nil)
		}
	case "create":
		into := x.c.objects[st.Object]
		values, _, err := x.values(ctx, q, st, into, row)
		if err != nil {
			return out, err
		}
		if _, given := values["owner_id"]; !given && values["owner_team_id"] == nil && into.Kind == "record" && row != nil {
			values["owner_id"] = row["owner_id"]
		}
		would("Would make a "+strings.ToLower(into.Label), "Made a "+strings.ToLower(into.Label))
		if !x.dry {
			d.Record, err = x.e.Create(ctx, x.v, into.Name, values)
			d.Object = into.Name
			return out, err
		}
	case "task":
		subject, err := x.render(ctx, q, st.message, row)
		if err != nil {
			return out, err
		}
		values := map[string]any{"subject": subject, "due_date": now.In(x.c.zone).AddDate(0, 0, int(st.Days)).Format(time.DateOnly), "owner_id": st.User}
		// Tied to the record that started the flow: a lead or contact as whom it is with.
		if about := "what_id"; true {
			if o.Table == "person" {
				about = "who_id"
			}
			values[about] = x.r.record
		}
		switch {
		case st.Round != 0:
			if values["owner_id"], err = x.taking(ctx, w, q, st.Round); err != nil {
				return out, err
			}
		case st.Owner || st.Manager:
			values["owner_id"], values["owner_team_id"] = row["owner_id"], nil
			if row["owner_id"] == nil {
				values["owner_team_id"] = row["owner_team_id"]
			}
			if st.Manager && row["owner_id"] != nil {
				boss, err := managerOf(ctx, q, row["owner_id"])
				if err != nil {
					return out, err
				}
				if boss != 0 {
					values["owner_id"] = boss
				}
			}
		}
		to := "the team " + x.name(ctx, q, team, num(values["owner_team_id"]))
		if values["owner_id"] != nil {
			to = x.name(ctx, q, user, num(values["owner_id"]))
		}
		would("Would make the task "+subject+" for "+to, "Made the task "+subject+" for "+to)
		if !x.dry {
			d.Record, err = x.e.Create(ctx, x.v, "task", values)
			d.Object = "task"
			return out, err
		}
	case "mail":
		to, err := x.eval(ctx, q, st.to, row)
		if err != nil {
			return out, err
		}
		address, _ := to.(string)
		if address = strings.ToLower(strings.TrimSpace(address)); !emailForm.MatchString(address) {
			return out, refuse(400, "The %s has no email address to send %s to.", strings.ToLower(o.Label), st.template)
		}
		if opted, err := x.e.optedOut(ctx, q, address); err != nil {
			return out, err
		} else if opted {
			would("Would not send "+st.template+": "+address+" asked for no automatic mail", "Did not send "+st.template+": "+address+" asked for no automatic mail")
			return out, nil
		}
		if !x.dry && o.Name != "case" {
			var through sql.NullString
			if err := w.tx.QueryRowContext(ctx, `SELECT created_through FROM record WHERE id = ?`, x.r.record).Scan(&through); err != nil {
				return out, err
			}
			if through.String == "form" {
				stranger, allowed, err := x.e.automatic(ctx, w.tx, address)
				if err != nil || !allowed {
					return out, err
				}
				x.plain = stranger
				defer func() { x.plain = false }()
			}
		}
		subject, err := x.render(ctx, q, st.subject, row)
		if err != nil {
			return out, err
		}
		body, err := x.render(ctx, q, st.body, row)
		if err != nil {
			return out, err
		}
		would("Would put "+st.template+" in the outbox", st.template+" waits in the outbox")
		if !x.dry && o.Name == "case" {
			// Mail about a case is a reply on it, to its customer, threaded and on their page.
			k, err := x.e.kase(ctx, w.tx, x.r.record)
			if err != nil {
				return out, err
			}
			_, _, _, err = w.reply(k, subject, body, nil, nil, "flow")
			return out, err
		}
		if !x.dry {
			return out, w.exec(`INSERT INTO outbox (purpose, user_id, to_addresses, subject, body, created_at, send_at) VALUES ('flow', ?, json_array(?), ?, ?, ?, ?)`,
				row["owner_id"], address, subject, body, w.now, w.now)
		}
	case "enrol":
		would("Would enrol them in "+st.template, "Enrolled them in "+st.template)
		if x.dry {
			break
		}
		var box, first sql.NullInt64
		var wait int
		var email sql.NullString
		var opted int
		if err := w.tx.QueryRowContext(ctx, `SELECT (SELECT m.id FROM mailbox m JOIN connection n ON n.id = m.connection_id WHERE m.kind = 'personal' AND m.user_id = ?1 AND m.is_active = 1 AND n.state = 'connected' LIMIT 1),
			(SELECT id FROM sequence_step WHERE sequence_id = ?2 ORDER BY position LIMIT 1), coalesce((SELECT wait_days FROM sequence_step WHERE sequence_id = ?2 ORDER BY position LIMIT 1), 0),
			p.email, p.has_opted_out_of_email + (p.email_bounced_at IS NOT NULL) FROM person p WHERE p.id = ?3`, row["owner_id"], st.Sequence, x.r.record).Scan(&box, &first, &wait, &email, &opted); err != nil {
			return out, err
		}
		switch {
		case !box.Valid:
			return out, refuse(400, "The %s's owner has no mailbox connected, so %s can't send from it.", strings.ToLower(o.Label), st.template)
		case !email.Valid || opted > 0 || !first.Valid:
			d.Did = "Did not enrol them in " + st.template + ": no address to send to, or they unsubscribed"
			return out, nil
		}
		return out, w.exec(`INSERT INTO enrolment (sequence_id, person_id, user_id, mailbox_id, next_step_id, next_at, enrolled_at) VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
			st.Sequence, x.r.record, row["owner_id"], box.Int64, first.Int64, now.AddDate(0, 0, wait).UTC().Format(stamp), w.now)
	case "tell":
		var outside string
		if x.call != nil && !x.dry {
			if outside, err = x.call(); err != nil {
				return out, err
			}
		}
		if st.User == 0 && !st.Owner && !st.Manager && st.Team == 0 && st.Role == "" {
			would("Would "+st.where(), outside)
			break
		}
		people, err := x.whom(ctx, q, st, row)
		if err != nil {
			return out, err
		}
		message, err := x.render(ctx, q, st.message, row)
		if err != nil {
			return out, err
		}
		named := make([]string, len(people))
		for n, p := range people {
			named[n] = x.name(ctx, q, user, p)
		}
		dry, did := "Would tell "+listed(named), "Told "+listed(named)
		if st.outside() {
			dry, did = dry+" and "+st.where(), did+", "+outside
		}
		would(dry, did)
		for _, p := range people {
			if !x.dry {
				if err := w.tell(p, "flow", nullID(x.r.record), message, fmt.Sprintf("flow_run:%d:%d:%d", x.r.id, i, p)); err != nil {
					return out, err
				}
			}
		}
	case "assign":
		values := map[string]any{"owner_id": st.User}
		to := x.name(ctx, q, user, st.User)
		switch {
		case st.Team != 0:
			values, to = map[string]any{"owner_team_id": st.Team, "owner_id": nil}, "the team "+x.name(ctx, q, team, st.Team)
		case st.Round != 0 && o.Name == "case":
			return x.route(ctx, w, q, st, out)
		case st.Round != 0:
			next, err := x.taking(ctx, w, q, st.Round)
			if err != nil {
				return out, err
			}
			values["owner_id"], to = next, x.name(ctx, q, user, next)+", whose turn it was"
		}
		would("Would give it to "+to, "Gave it to "+to)
		if !x.dry {
			return out, x.e.Update(ctx, x.v, o.Name, x.r.record, values, nil)
		}
	case "skills":
		names, err := x.skillNames(ctx, q, st.Skills)
		if err != nil {
			return out, err
		}
		would("Would add "+names, "Added "+names)
		if !x.dry {
			return out, w.setSkills(x.r.record, st.Skills, false)
		}
	case "wait":
		if st.holds != nil {
			return x.waitHolds(ctx, q, st, i, row, out)
		}
		k, err := x.hours(ctx, q, st, row)
		if err != nil {
			return out, err
		}
		wake := k.later(now, st.Days, st.Hours)
		if st.until != nil {
			until, err := x.eval(ctx, q, st.until, row)
			if err != nil {
				return out, err
			}
			text, _ := until.(string)
			var day time.Time
			if day, err = time.ParseInLocation(time.DateOnly, text, x.c.zone); err != nil {
				day, err = time.Parse(stamp, text)
			}
			if err != nil {
				return out, refuse(400, "Until came to no date, so there was nothing to wait for.")
			}
			wake = day
		}
		if !wake.After(now) {
			d.Did = "The time to wait for had passed"
			return out, nil
		}
		at := wake.UTC().Format(stamp)
		would("Would wait until "+at, "Waiting until "+at)
		if d.Waiting = at; !x.dry {
			out.wake = &wake
		}
	case "ask":
		approver, approverTeam := nullID(st.User), nullID(st.Team)
		if st.Owner || st.Manager {
			if approver = row["owner_id"]; approver == nil {
				return out, refuse(400, "The %s has no owner to ask.", strings.ToLower(o.Label))
			}
		}
		if st.Manager {
			boss, err := managerOf(ctx, q, approver)
			if err != nil {
				return out, err
			} else if boss == 0 {
				return out, refusing(400, i18n.T("flow.no_manager", "{owner} has no Manager in a team of theirs to ask.", "owner", x.name(ctx, q, user, num(approver))))
			}
			approver = boss
		}
		whom := x.name(ctx, q, user, num(approver))
		if st.Team != 0 {
			whom = "someone in " + x.name(ctx, q, team, st.Team)
		}
		request, err := x.render(ctx, q, st.message, row)
		if err != nil {
			return out, err
		}
		would("Would ask "+whom+" to approve, and wait", "Asked "+whom+" to approve")
		if d.Waiting = "approval"; x.dry {
			break
		}
		res, err := w.tx.ExecContext(w.ctx, `INSERT INTO approval (record_id, flow_run_id, requested_by, approver_id, approver_team_id, request, requested_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			x.r.record, x.r.id, nullID(x.r.starter), approver, approverTeam, request, w.now)
		if err != nil && strings.Contains(err.Error(), "UNIQUE") {
			return out, refuse(400, "The %s already waits for an approval, so another can't be asked.", strings.ToLower(o.Label))
		} else if err != nil {
			return out, err
		}
		asked, _ := res.LastInsertId()
		people := []int64{num(approver)}
		if st.Team != 0 {
			if people, err = w.ids(`SELECT g.user_id FROM _user_group g JOIN _user u ON u.id = g.user_id WHERE g.group_id = ? AND u.gone_at IS NULL`, st.Team); err != nil {
				return out, err
			}
		}
		for _, p := range people {
			if err := w.tell(p, "approval", x.r.record, request, fmt.Sprint("approval:", asked)); err != nil {
				return out, err
			}
		}
		w.events = append(w.events, Event{o.Name, x.r.record})
		out.asked = true
	case "call":
		var name string
		q.QueryRowContext(ctx, `SELECT name FROM webhook WHERE id = ?`, st.Webhook).Scan(&name)
		d.Did = "Would call " + name
	case "branch":
		yes, err := x.eval(ctx, q, st.cond, row)
		if err != nil {
			return out, err
		}
		if d.Answer = "no"; yes == true {
			d.Answer = "yes"
		}
		said := map[string][2]string{"yes": {"It holds: the If steps would run", "It held: the If steps ran"}, "no": {"It doesn’t hold: the Otherwise steps would run", "It didn’t hold: the Otherwise steps ran"}}[d.Answer]
		would(said[0], said[1])
	}
	return out, nil
}

// managerOf is a Manager who shares a team with someone, or 0.
func managerOf(ctx context.Context, q queryer, user any) (int64, error) {
	var boss int64
	err := q.QueryRowContext(ctx, `SELECT r.user_id FROM _user_role r JOIN _user u ON u.id = r.user_id JOIN _user_group a ON a.user_id = r.user_id
		JOIN _user_group b ON b.group_id = a.group_id WHERE r.role = 'manager' AND b.user_id = ?1 AND r.user_id <> ?1 AND u.gone_at IS NULL ORDER BY r.user_id LIMIT 1`, user).Scan(&boss)
	return boss, ignore(err, sql.ErrNoRows)
}

// hours is what an open-hours wait counts in: the case's business hours, or the company's;
// nil for every hour, as a wait that is not one counts.
func (x *exec) hours(ctx context.Context, q queryer, st step, row map[string]any) (*calendar, error) {
	if !st.Open {
		return nil, nil
	}
	var hours sql.NullInt64
	if id, ok := row["business_hours_id"].(int64); ok && x.r.f.object.Name == "case" {
		hours = sql.NullInt64{Int64: id, Valid: true}
	} else if err := q.QueryRowContext(ctx, `SELECT business_hours_id FROM company`).Scan(&hours); err != nil {
		return nil, err
	}
	return calendarOf(ctx, q, hours)
}

// waitHolds keeps the run on its step until its condition holds of the record, or its limit
// passes; either way it then goes on. The step's first line says until when at most.
func (x *exec) waitHolds(ctx context.Context, q queryer, st step, i int, row map[string]any, out outcome) (outcome, error) {
	now := x.e.Now()
	d := &out.d
	would := func(dry, did string) {
		if d.Did = did; x.dry {
			d.Did = dry
		}
	}
	held, err := x.eval(ctx, q, st.holds, row)
	if err != nil {
		return out, err
	}
	var deadline time.Time
	for _, line := range x.r.done {
		if line.Step == i && line.Waiting != "" {
			deadline, _ = time.Parse(stamp, line.Waiting)
		}
	}
	switch {
	case held == true:
		would("It holds now: it would go on", "It held, so it went on")
		return out, nil
	case !deadline.IsZero() && !deadline.After(now):
		d.Did = "It didn’t hold in time, so it went on"
		return out, nil
	case !deadline.IsZero():
		out.quiet = true
	default:
		k, err := x.hours(ctx, q, st, row)
		if err != nil {
			return out, err
		}
		deadline = k.later(now, st.Days, st.Hours)
	}
	at := deadline.UTC().Format(stamp)
	would("Would wait until it holds, until "+at+" at most", "Waiting until it holds, until "+at+" at most")
	if d.Waiting = at; !x.dry {
		out.wake, out.stay = &deadline, true
	}
	return out, nil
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

// route gives a case out among a team's members as routing does, in turn or to whoever has
// fewest open, of those who can take it now; or leaves it waiting with the team, saying for what.
func (x *exec) route(ctx context.Context, w *work, q queryer, st step, out outcome) (outcome, error) {
	t := turn{flow: x.r.f.id}
	var who int64
	var why *lack
	var err error
	if x.dry {
		var last int64
		if last, err = t.last(ctx, q, st.Round); err == nil {
			who, why, err = x.e.pick(ctx, q, x.c, x.r.record, st.Round, st.How, last)
		}
	} else {
		who, why, err = w.give(x.r.record, st.Round, st.How, t)
	}
	if err != nil {
		return out, err
	}
	team := x.name(ctx, q, `SELECT name FROM _group WHERE id = ?`, st.Round)
	if who != 0 {
		to := x.name(ctx, q, `SELECT name FROM _user WHERE id = ?`, who) + map[bool]string{true: ", who had fewest open", false: ", whose turn it was"}[st.How == "fewest"]
		if out.d.Did = "Gave it to " + to; x.dry {
			out.d.Did = "Would give it to " + to
		}
		return out, nil
	}
	said := map[string]string{"nobody": ": nobody there works cases", "away": ": everyone is away", "full": ": everyone is full"}[why.Reason]
	if why.Reason == "skills" {
		names, err := x.skillNames(ctx, q, why.Lacking)
		if err != nil {
			return out, err
		}
		said = " for " + names
	}
	if out.d.Did = "Left it waiting in " + team + said; x.dry {
		out.d.Did = "Would leave it waiting in " + team + said
	}
	return out, nil
}

// skillNames are skills by name, as a sentence lists them.
func (x *exec) skillNames(ctx context.Context, q queryer, skills []int64) (string, error) {
	var names []string
	err := each(ctx, q, `SELECT name FROM skill WHERE id IN (`+ints(append([]int64{0}, skills...))+`) ORDER BY position, id`, nil, func(rows *sql.Rows) error {
		var n string
		err := rows.Scan(&n)
		names = append(names, n)
		return err
	})
	return listed(names), err
}

// outside says a tell step sends something outside the CRM: to Slack or Teams.
func (st step) outside() bool {
	return st.Do == "tell" && (st.Slack != "" || st.Teams != 0 || st.InSlack)
}

// where says where a tell step posts outside, as a dry run says it: "tell in Slack and post
// to a Slack channel".
func (st step) where() string {
	var parts []string
	if st.InSlack {
		parts = append(parts, "tell in Slack")
	}
	if st.Slack != "" {
		parts = append(parts, "post to a Slack channel")
	}
	if st.Teams != 0 {
		parts = append(parts, "post to a Teams channel")
	}
	return strings.Join(parts, " and ")
}

// listed is names as a sentence lists them: "Tom", "Tom and Sam", "Tom, Sam and 3 more".
func listed(names []string) string {
	switch n := len(names); {
	case n == 0:
		return "nobody"
	case n == 1:
		return names[0]
	case n <= 3:
		return strings.Join(names[:n-1], ", ") + " and " + names[n-1]
	default:
		return fmt.Sprintf("%s, %s and %d more", names[0], names[1], n-2)
	}
}

// whom are the people a message goes to: active, and once each.
func (x *exec) whom(ctx context.Context, q queryer, st step, row map[string]any) ([]int64, error) {
	query, arg := `SELECT id FROM _user WHERE id = ? AND gone_at IS NULL`, any(st.User)
	switch {
	case st.Owner:
		arg = row["owner_id"]
	case st.Manager:
		// The owner's manager; the owner, if none shares a team with them.
		boss, err := managerOf(ctx, q, row["owner_id"])
		if arg = row["owner_id"]; boss != 0 || err != nil {
			arg = boss
		}
		if err != nil {
			return nil, err
		}
	case st.Team != 0:
		query, arg = `SELECT g.user_id FROM _user_group g JOIN _user u ON u.id = g.user_id WHERE g.group_id = ? AND u.gone_at IS NULL`, st.Team
	case st.Role == "admin":
		query, arg = `SELECT id FROM _user u WHERE gone_at IS NULL AND (is_owner = 1 OR EXISTS (SELECT 1 FROM _user_role WHERE user_id = u.id AND role = ?))`, st.Role
	case st.Role != "":
		query, arg = `SELECT r.user_id FROM _user_role r JOIN _user u ON u.id = r.user_id WHERE r.role = ? AND u.gone_at IS NULL`, st.Role
	}
	var out []int64
	err := each(ctx, q, query, []any{arg}, func(rows *sql.Rows) error {
		var id int64
		err := rows.Scan(&id)
		out = append(out, id)
		return err
	})
	return out, err
}

// taking is whose turn it is in a team, noted as given unless the run is a dry one.
func (x *exec) taking(ctx context.Context, w *work, q queryer, team int64) (int64, error) {
	next, err := x.turn(ctx, q, team)
	if err != nil || x.dry {
		return next, err
	}
	return next, w.exec(`UPDATE flow SET turns = json_set(turns, '$."' || ? || '"', ?) WHERE id = ?`, team, next, x.r.f.id)
}

// turn is whose turn it is in a team: the member after the one the flow gave the last to,
// counting only those here and not away.
func (x *exec) turn(ctx context.Context, q queryer, team int64) (int64, error) {
	var last int64
	if err := q.QueryRowContext(ctx, `SELECT coalesce(json_extract(turns, '$."' || ? || '"'), 0) FROM flow WHERE id = ?`, team, x.r.f.id).Scan(&last); err != nil && err != sql.ErrNoRows {
		return 0, err
	}
	var members []int64
	err := each(ctx, q, `SELECT u.id FROM _user_group g JOIN _user u ON u.id = g.user_id LEFT JOIN user_setting s ON s.user_id = u.id
		WHERE g.group_id = ? AND u.gone_at IS NULL AND coalesce(s.is_away, 0) = 0 ORDER BY u.id`, []any{team}, func(rows *sql.Rows) error {
		var id int64
		err := rows.Scan(&id)
		members = append(members, id)
		return err
	})
	if err != nil {
		return 0, err
	}
	if len(members) == 0 {
		return 0, refuse(400, "Nobody in %s can take it: everyone is away.", x.name(ctx, q, `SELECT name FROM _group WHERE id = ?`, team))
	}
	for _, m := range members {
		if m > last {
			return m, nil
		}
	}
	return members[0], nil
}

// payload is what a call sends: the flow, the run, the step, what happened to the record
// (made, changed, deleted or restored, for a flow a save starts), each field's value before
// and after a change, and the record as it is stored.
func (x *exec) payload(row map[string]any) []byte {
	record := map[string]any{}
	for k, v := range row {
		if !strings.HasPrefix(k, "_") {
			record[k] = v
		}
	}
	if o := x.r.f.object; o != nil {
		record["object"] = o.Name
	}
	sent := map[string]any{"flow": x.r.f.name, "run": x.r.id, "step": x.r.step + 1, "record": record, "sent_at": x.e.now()}
	var cause struct {
		Event string `json:"event"`
	}
	json.Unmarshal(x.r.cause, &cause)
	if cause.Event != "" {
		sent["event"] = cause.Event
	}
	if len(x.r.changed) > 2 {
		sent["changed"] = x.r.changed
	}
	body, _ := json.Marshal(sent)
	return body
}

// TryFlow says what a flow would do to a record as it is now, and does nothing: whether its
// criteria are met, then each step in turn. For an Admin, before saving it.
func (e *Engine) TryFlow(ctx context.Context, v *Viewer, spec FlowSpec, record int64) ([]Done, error) {
	if v == nil || !v.Admin {
		return nil, refuse(403, "Only an Admin tries flows.")
	}
	c := e.Catalog()
	if err := vouch(ctx, e.db, &spec); err != nil {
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
