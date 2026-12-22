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

	"github.com/llocal-app/crm/base/i18n"
)

type inRun struct {
	flow    int64
	run     int64
	depth   int
	starter int64
	stopped []string
}

type running struct{}

type Done struct {
	Step     int     `json:"step"`
	At       string  `json:"at"`
	Did      string  `json:"did,omitempty"`
	Error    string  `json:"error,omitempty"`
	Ms       int64   `json:"ms"`
	Record   int64   `json:"record_id,omitempty"`
	Waiting  string  `json:"waiting,omitempty"`
	Answer   string  `json:"answer,omitempty"`
	Held     string  `json:"held,omitempty"`
	Object   string  `json:"object,omitempty"`
	Name     string  `json:"name,omitempty"`
	Fix      string  `json:"fix,omitempty"`
	Delivery int64   `json:"delivery_id,omitempty"`
	Sent     *Called `json:"sent,omitempty"`
}

func (r *flowRun) blame(c *Catalog, refusal *Error) string {
	st := r.f.steps[r.step]
	o := r.f.object
	if st.Do == "create" {
		o = c.ByName[st.Object]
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
	e.baseSteps()
	e.Repeat("trim_runs", e.TrimRuns, e.Tonight)
}

func FlowViewer(name string) *Viewer {
	return &Viewer{Name: name, Roles: []string{"admin"}, Admin: true, Through: "flow: " + name}
}

func (w *Work) started(ch *Change) error {
	if hushed(w.Ctx) {
		return nil
	}
	set, err := w.e.live(w.Ctx)
	if err != nil || len(set.on[ch.Object.Name]) == 0 {
		return err
	}
	in, _ := w.Ctx.Value(running{}).(*inRun)
	depth, starter := 0, w.Me()
	if in != nil {
		depth, starter = in.depth+1, NullID(in.starter)
	}
	on := w.e.OnRow(w.Ctx, w.Tx, w.C, w.V, ch.Object, ch.Values, ch.Old)
	changed, err := w.changed(ch)
	if err != nil {
		return err
	}
	held, _ := w.Ctx.Value(applying{}).(int64)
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
		case f.trigger == "field_becomes" && !(ch.Changed(f.detail.Field) && Same(ch.Values[f.detail.Field], f.becomes)):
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
		run, err := w.start(f.version, ch.ID, depth, starter, f.once(ch.ID, w.e.Now(), w.C.zone), changed, map[string]any{"event": event})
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

func NullID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

func (w *Work) changed(ch *Change) (string, error) {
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

func (w *Work) named(object string, id any) (any, error) {
	if id == nil {
		return nil, nil
	}
	table := "record"
	if o := w.C.ByName[object]; o != nil && o.Kind == "kit" {
		table = Ident(o.Table)
	}
	var name sql.NullString
	err := w.Tx.QueryRowContext(w.Ctx, `SELECT name FROM `+table+` WHERE id = ?`, id).Scan(&name)
	if err == sql.ErrNoRows || !name.Valid {
		return nil, nil
	}
	return name.String, err
}

func (w *Work) start(version int64, record any, depth int, starter, once any, changed string, cause map[string]any) (int64, error) {
	if cause == nil {
		cause = map[string]any{}
	}
	why, _ := json.Marshal(cause)
	res, err := w.Tx.ExecContext(w.Ctx, `INSERT INTO flow_run (flow_version_id, record_id, depth, started_by, once, started_at, changed, cause) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (once) WHERE once IS NOT NULL DO NOTHING`, version, record, depth, starter, once, w.Now, changed, string(why))
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, nil
	}
	id, _ := res.LastInsertId()
	return id, w.e.Queue(w.Ctx, w.Tx, "flow_run", fmt.Sprint(id), w.e.Now())
}

type flowRun struct {
	id, record, starter int64
	state               string
	step, depth         int
	wake                sql.NullString
	done                []Done
	f                   *flow
	problems            []FieldError
	cause, changed      json.RawMessage
}

func (e *Engine) LoadRun(ctx context.Context, q Queryer, id int64) (*flowRun, error) {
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

func (e *Engine) runJob(ctx context.Context, j *Job) error {
	id, _ := strconv.ParseInt(j.About, 10, 64)
	r, err := e.LoadRun(ctx, e.db, id)
	if err == sql.ErrNoRows {
		j.Done = true
		return nil
	} else if err != nil {
		return err
	}
	switch {
	case r.state == "waiting" && !r.wake.Valid, r.state != "waiting" && r.state != "running":
		j.Done = true
		return nil
	case r.state == "waiting":
		if wake, _ := time.Parse(Stamp, r.wake.String); wake.After(e.Now()) {
			if held, err := e.heldNow(ctx, r); err != nil || !held {
				j.Next = sooner(wake, e.Now().Add(time.Hour))
				return err
			}
		}
	}
	if r.record != 0 && e.Exists(ctx, e.db, `SELECT 1 FROM flow_run WHERE record_id = ? AND id < ? AND state = 'running'`, r.record, r.id) == nil {
		j.Next = e.Now().Add(15 * time.Second)
		return nil
	}
	if len(r.problems) > 0 {
		j.Done = true
		return e.fail(ctx, r, r.problems[0].Text, "")
	}
	for until := time.Now().Add(Slice); ; {
		if r.step >= len(r.f.steps) {
			j.Done = true
			return e.Write(ctx, nil, func(w *Work) error {
				return CmpErr(w.Exec(`UPDATE flow_run SET state = 'done', ended_at = ? WHERE id = ? AND state = 'running'`, w.Now, r.id),
					w.Exec(`UPDATE flow SET last_run_at = ? WHERE id = ?`, w.Now, r.f.id))
			})
		}
		if time.Now().After(until) {
			return nil
		}
		out, err := e.DoStep(ctx, r)
		var refusal *Error
		var wait *RateLimited
		switch {
		case err == errTaken:
			return nil
		case errors.As(err, &wait):
			j.Next = e.Now().Add(wait.After)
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
	d           Done
	wake        *time.Time
	asked       bool
	stay, quiet bool
	stopped     bool
}

type exec struct {
	e     *Engine
	C     *Catalog
	r     *flowRun
	V     *Viewer
	Dry   bool
	ahead *ahead
	Plain bool
}

type ahead struct {
	row          map[string]any
	skipped, did string
	delivery     int64
	err          error
}

var unplain = regexp.MustCompile(`(?i)@|://|^www\.|\w\.[a-z]{2,}|\d.*\d.*\d`)

func PlainWords(typed string) string {
	words := strings.Fields(typed)
	words = slices.DeleteFunc(words, unplain.MatchString)
	if out := []rune(strings.Join(words, " ")); len(out) > 80 {
		return strings.TrimSpace(string(out[:80]))
	}
	return strings.Join(words, " ")
}

func (e *Engine) DoStep(ctx context.Context, r *flowRun) (outcome, error) {
	began := time.Now()
	x := &exec{e: e, C: e.Catalog(), r: r, V: FlowViewer(r.f.name)}
	if out := e.stepKinds.of[r.f.steps[r.step].Do].Outside; out != nil {
		if do := out(r.f.steps[r.step].Step); do != nil {
			if err := x.reach(ctx, do); err != nil {
				return outcome{}, err
			}
		}
	}
	in := &inRun{flow: r.f.id, run: r.id, depth: r.depth, starter: r.starter}
	var out outcome
	err := e.joined(context.WithValue(ctx, running{}, in), x.V, func(w *Work) error {
		res, err := w.Tx.ExecContext(w.Ctx, `UPDATE flow_run SET step = step + 1, state = 'running', wake_at = NULL WHERE id = ? AND step = ? AND state IN ('running', 'waiting')`, r.id, r.step)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return errTaken
		}
		if out.stopped, err = x.stops(w); err != nil || out.stopped {
			return err
		}
		if out, err = x.act(w.Ctx, w, r.step); err != nil {
			return err
		}
		if len(in.stopped) > 0 {
			out.d.Did += fmt.Sprintf(". Did not start %s: flows start flows five deep at most", strings.Join(in.stopped, ", "))
		}
		out.d.Ms = time.Since(began).Milliseconds()
		state, wake, step := "running", any(nil), r.step+1
		if out.wake != nil {
			state, wake = "waiting", out.wake.UTC().Format(Stamp)
		} else if out.asked {
			state = "waiting"
		}
		if out.stay {
			step = r.step
		}
		if out.quiet {
			return w.Exec(`UPDATE flow_run SET state = ?, wake_at = ?, step = ? WHERE id = ?`, state, wake, step, r.id)
		}
		line, _ := json.Marshal(out.d)
		return w.Exec(`UPDATE flow_run SET state = ?, wake_at = ?, step = ?, steps_done = json_insert(steps_done, '$[#]', json(?)) WHERE id = ?`, state, wake, step, string(line), r.id)
	})
	return out, err
}

func (x *exec) reach(ctx context.Context, do func(*Doing) (string, error)) (err error) {
	d := &Doing{exec: x, Ctx: ctx, Q: x.e.db, st: x.r.f.steps[x.r.step], i: x.r.step}
	x.ahead = &ahead{}
	if x.ahead.row, err = x.row(ctx, d.Q); err != nil {
		return err
	}
	if x.ahead.skipped, err = x.skip(ctx, d.Q, d.st, x.ahead.row); err != nil || x.ahead.skipped != "" {
		return err
	}
	d.Row = x.ahead.row
	x.ahead.did, x.ahead.err = do(d)
	var refusal *Error
	if !errors.As(x.ahead.err, &refusal) {
		return x.ahead.err
	}
	return nil
}

func (x *exec) act(ctx context.Context, w *Work, i int) (outcome, error) {
	d := &Doing{exec: x, Ctx: ctx, W: w, Q: x.e.db, st: x.r.f.steps[i], i: i, out: outcome{d: Done{Step: i, At: x.e.Stamp()}}}
	if w != nil {
		d.Q = w.Tx
	}
	var err error
	if x.ahead != nil {
		d.Row, d.out.d.Did = x.ahead.row, x.ahead.skipped
	} else if d.Row, err = x.row(ctx, d.Q); err == nil {
		d.out.d.Did, err = x.skip(ctx, d.Q, d.st, d.Row)
	}
	if err == nil && d.out.d.Did == "" {
		err = x.e.stepKinds.of[d.st.Do].Do(d)
	}
	return d.out, err
}

func (e *Engine) joined(ctx context.Context, v *Viewer, do func(*Work) error) error {
	return e.Write(ctx, v, func(w *Work) error {
		w.Join()
		return do(w)
	})
}

func (e *Engine) fail(ctx context.Context, r *flowRun, why, fix string) error {
	return e.Write(ctx, nil, func(w *Work) error {
		line, _ := json.Marshal(Done{Step: r.step, At: w.Now, Error: why, Fix: fix})
		res, err := w.Tx.ExecContext(w.Ctx, `UPDATE flow_run SET state = 'failed', error = ?, ended_at = ?, wake_at = NULL, steps_done = json_insert(steps_done, '$[#]', json(?))
			WHERE id = ? AND state IN ('running', 'waiting')`, why, w.Now, string(line), r.id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		if err := w.Exec(`UPDATE flow SET last_run_at = ? WHERE id = ?`, w.Now, r.f.id); err != nil {
			return err
		}
		admins, err := w.IDs(`SELECT id FROM _user u WHERE gone_at IS NULL AND (is_owner = 1 OR EXISTS (SELECT 1 FROM _user_role WHERE user_id = u.id AND role = 'admin'))`)
		for _, a := range admins {
			if err == nil {
				err = w.Tell(a, "flow", NullID(r.record), fmt.Sprintf("%s failed at step %d: %s", r.f.name, r.step+1, cmp.Or(fix, why)), fmt.Sprintf("flow_run:%d:%d", r.id, r.step))
			}
		}
		return err
	})
}

func (w *Work) IDs(query string, args ...any) ([]int64, error) {
	return idsIn(w.Ctx, w.Tx, query, args...)
}

func idsIn(ctx context.Context, q Queryer, query string, args ...any) ([]int64, error) {
	var out []int64
	err := Each(ctx, q, query, args, func(rows *sql.Rows) error {
		var id int64
		err := rows.Scan(&id)
		out = append(out, id)
		return err
	})
	return out, err
}

func (w *Work) Tell(user int64, kind string, record any, body, once string) error {
	res, err := w.Tx.ExecContext(w.Ctx, `INSERT INTO notification (user_id, kind, record_id, actor_id, body, once, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id, once) WHERE once IS NOT NULL DO NOTHING`, user, kind, record, w.Me(), body, once, w.Now)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 1 {
		w.Events = append(w.Events, Event{"notification", user})
	}
	return nil
}

func (x *exec) row(ctx context.Context, q Queryer) (map[string]any, error) {
	o := x.r.f.object
	if o == nil || x.r.record == 0 {
		return nil, nil
	}
	query, args, keys := x.e.RowSQL(x.C, nil, o, x.r.record, "")
	values, into := make([]any, len(keys)), make([]any, len(keys))
	for i := range values {
		into[i] = &values[i]
	}
	if err := q.QueryRowContext(ctx, query, args...).Scan(into...); err == sql.ErrNoRows {
		return nil, Refusing(400, i18n.T("flow.record_gone", "The {object} is no longer there.", "object", strings.ToLower(o.Label)))
	} else if err != nil {
		return nil, err
	}
	row := make(map[string]any, len(keys))
	for i, k := range keys {
		row[k] = values[i]
	}
	if row["_deleted_at"] != nil && x.r.f.trigger != "deleted" && x.r.f.trigger != "any_change" {
		return nil, Refusing(400, i18n.T("flow.record_binned", "The {object} is in the Recycle Bin.", "object", strings.ToLower(o.Label)))
	}
	return row, nil
}

func (x *exec) eval(ctx context.Context, q Queryer, f *Formula, row map[string]any) (any, error) {
	return f.Eval(x.e.OnRow(ctx, q, x.C, nil, x.r.f.object, row, nil))
}

func (x *exec) skip(ctx context.Context, q Queryer, st step, row map[string]any) (string, error) {
	if st.On != "" {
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
		case answer == "" && x.Dry:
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

func (x *exec) render(ctx context.Context, q Queryer, parts []MergePart, row map[string]any) (string, error) {
	var b strings.Builder
	for _, p := range parts {
		if p.Formula == nil {
			b.WriteString(p.Text)
			continue
		}
		var said string
		if p.Field != nil {
			said = x.C.Said(ctx, q, p.Field, row[p.Field.Name])
		} else if v, err := x.eval(ctx, q, p.Formula, row); err != nil {
			return "", err
		} else if v != nil {
			said = fmt.Sprint(v)
		}
		if x.Plain {
			said = PlainWords(said)
		}
		b.WriteString(said)
	}
	return b.String(), nil
}

func (e *Engine) heldNow(ctx context.Context, r *flowRun) (bool, error) {
	if r.step >= len(r.f.steps) || r.f.steps[r.step].holds == nil || !slices.ContainsFunc(r.done, func(d Done) bool { return d.Step == r.step && d.Waiting != "" }) {
		return false, nil
	}
	x := &exec{e: e, C: e.Catalog(), r: r}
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

func (x *exec) stops(w *Work) (bool, error) {
	if x.r.f.stop == nil {
		return false, nil
	}
	row, err := x.row(w.Ctx, w.Tx)
	var refusal *Error
	if errors.As(err, &refusal) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	if held, err := x.eval(w.Ctx, w.Tx, x.r.f.stop, row); err != nil || held != true {
		return false, err
	}
	return true, w.stopRun(x.r.id, x.r.step, x.r.f, x.r.record)
}

func (e *Engine) TryFlow(ctx context.Context, v *Viewer, spec FlowSpec, record int64) ([]Done, error) {
	if v == nil || !v.Admin {
		return nil, Refusing(403, i18n.T("flow.admin_tries", "Only an Admin tries flows."))
	}
	c := e.Catalog()
	if err := e.vouch(ctx, e.db, &spec); err != nil {
		return nil, err
	}
	f, problems := e.Compile(ctx, e.db, c, spec)
	if len(problems) > 0 {
		return nil, &Error{Status: 400, Fields: problems}
	}
	x := &exec{e: e, C: c, r: &flowRun{record: record, f: f}, V: FlowViewer(f.name), Dry: true}
	row, err := x.row(ctx, e.db)
	var refusal *Error
	if errors.As(err, &refusal) {
		return nil, Refusing(404, i18n.T("flow.none_to_try", "There's no such {object} to try it on.", "object", strings.ToLower(f.object.Label)))
	} else if err != nil {
		return nil, err
	}
	if f.criteria != nil {
		yes, err := f.criteria.Eval(e.OnRow(ctx, e.db, c, v, f.object, row, row))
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
