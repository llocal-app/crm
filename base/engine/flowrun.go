package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"llocal.app/kit"

	"github.com/llocal-app/crm/base/formula"
	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/base/values"
)

type inRun struct {
	flow    int64
	run     int64
	depth   int
	starter int64
	came    came
	alone   bool
	kept    bool
	itself  bool
	stopped []string
}

type running struct{}

type Done struct {
	Step     int       `json:"step"`
	At       string    `json:"at"`
	Did      string    `json:"did,omitempty"`
	Said     *i18n.Msg `json:"said,omitempty"`
	Way      int       `json:"way,omitempty"`
	Unread   []string  `json:"unread,omitempty"`
	Looped   bool      `json:"looped,omitempty"`
	Wrong    bool      `json:"wrong,omitempty"` // it couldn't do what it was asked, and the run went on
	Error    string    `json:"error,omitempty"`
	Ms       int64     `json:"ms"`
	Record   int64     `json:"record_id,omitempty"`
	Waiting  string    `json:"waiting,omitempty"`
	Answer   string    `json:"answer,omitempty"`
	Held     string    `json:"held,omitempty"`
	Object   string    `json:"object,omitempty"`
	Name     string    `json:"name,omitempty"`
	Fix      string    `json:"fix,omitempty"`
	Delivery int64     `json:"delivery_id,omitempty"`
	Sent     *Called   `json:"sent,omitempty"`
}

// A run's log is for reading: a line has saidMost characters, and once all of them come to logMost, or many are read at once,
// each says briefly what it did.
const (
	saidMost = 10_000
	logMost  = 1_000_000
	briefly  = 200
)

func (d Done) short(most int) Done {
	for _, text := range []*string{&d.Did, &d.Error, &d.Fix, &d.Answer} {
		*text = ClipTo(*text, most)
	}
	d.Unread = slices.Clone(d.Unread[:min(len(d.Unread), 20)])
	for i, written := range d.Unread {
		d.Unread[i] = ClipTo(written, briefly)
	}
	if d.Said != nil {
		said := *d.Said
		said.Args = maps.Clone(said.Args)
		for name, value := range said.Args {
			if text, is := value.(string); is {
				said.Args[name] = ClipTo(text, most)
			}
		}
		d.Said = &said
	}
	return d
}

func (r *flowRun) blame(c *Catalog, refusal *Error) string {
	st := r.f.steps[r.step]
	o := st.about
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
	e.baseConditions()
	e.jobs["flow_run"], e.jobs["flow_clock"], e.jobs["delivery"] = e.runJob, e.clock, e.redeliver
	e.Standing("flow_clock")
	e.baseSteps()
	e.Start(e.layFlows)
	e.Repeat("trim_runs", e.TrimRuns, e.Tonight)
	e.Handle(setUp, e.setsUp)
	e.StartsOn("company")
	e.Repeat("flow_check", e.checkFlows, e.Tonight)
}

// reading is a flow that does nothing yet: it reads as itself where it is kept to a place, and as the app elsewhere.
func (e *Engine) reading(ctx context.Context, q Queryer, c *Catalog, r *flowRun) (x *exec, err error) {
	x = &exec{e: e, C: c, r: r, V: FlowViewer(r.f.name), may: &values.Allowance{Work: values.WorkMost}}
	if r.f.kept() {
		x.V, err = e.actor(ctx, q, r.f.spec, nil)
	}
	x.reads = x.V
	return x, err
}

// acting is a flow at work. One kept to a place reads as itself still, whoever it acts as. Its log is its keepers' to read, so where a
// scope holds for everyone it reads no more than both may.
func (e *Engine) acting(ctx context.Context, r *flowRun) (*exec, error) {
	x, err := e.reading(ctx, e.db, e.Catalog(), r)
	if err != nil {
		return nil, err
	}
	own, starter := x.V, (*Viewer)(nil)
	if r.f.spec.AsPerson {
		if starter, err = e.whoever(ctx, e.db, r.starter, r.came.By); err != nil && err != sql.ErrNoRows {
			return nil, err
		} else if starter == nil || err != nil || r.starter == 0 && r.came.By == "" {
			return nil, Refusing(400, i18n.T("flow.nobody", "It acts as whoever set it off, and nobody here did."))
		}
	}
	if x.V, err = e.actor(ctx, e.db, r.f.spec, starter); !r.f.kept() {
		x.reads = x.V
		if starter != nil && len(e.forAll) > 0 {
			x.reads = together(own, x.V)
		}
	}
	return x, err
}

func FlowViewer(name string) *Viewer {
	return &Viewer{Name: name, Roles: []string{"admin"}, Admin: true, Through: "flow: " + name, Doing: "flow"}
}

func (w *Work) started(ch *Change) error {
	if hushed(w.Ctx) {
		return nil
	}
	set, err := w.e.live(w.Ctx)
	if err != nil || len(set.on[ch.Object.Name]) == 0 {
		return err
	}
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
		if f.id == held || !f.starts(ch, event) {
			continue
		}
		run, err := w.setOff(f, ch.ID, begun{by: NullID(w.V.Self()), who: w.V, values: ch.Values, old: ch.Old, changed: changed, cause: map[string]any{"event": event}})
		if err != nil {
			return err
		}
		if run != 0 && slices.Contains(w.self, f.id) {
			if err := w.ownAnswer(run, ch.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

func (f *flow) starts(ch *Change, event string) bool {
	switch f.trigger {
	case "any_change":
		return true
	case "deleted", "restored":
		return f.trigger == event
	}
	if ch.Event != "" {
		return false
	}
	switch f.trigger {
	case "made":
		return ch.New
	case "changed":
		return !ch.New && (len(f.detail.Fields) == 0 || slices.ContainsFunc(f.detail.Fields, ch.Changed))
	case "field_becomes":
		return f.became(ch)
	case "assigned":
		field := ownerOr(f.detail.Field)
		return ch.Changed(field) && ch.Values[field] != nil
	}
	return true
}

// became is a value named that came, and one named that went. With none to come to, it is of a record there already.
func (f *flow) became(ch *Change) bool {
	fl := f.object.byName[f.detail.Field]
	was, is := ch.Old[fl.Name], ch.Values[fl.Name]
	came := func(all []any, now, before any) bool {
		return len(all) == 0 || slices.ContainsFunc(all, func(one any) bool { return fl.among(now, one) && !fl.among(before, one) })
	}
	return ch.Changed(fl.Name) && came(f.to, is, was) && came(f.from, was, is) && (len(f.to) > 0 || !ch.New)
}

func (f *Field) among(value, one any) bool {
	return Same(value, one) || f.several() && slices.ContainsFunc(f.parts(value), func(text string) bool { return Same(f.part(text), one) })
}

type begun struct {
	by      any
	who     *Viewer
	values  map[string]any
	old     map[string]any
	once    any
	changed string
	cause   map[string]any
}

func (w *Work) setOff(f *flow, record int64, b begun) (int64, error) {
	in, _ := w.Ctx.Value(running{}).(*inRun)
	if in != nil && in.alone {
		return 0, nil
	}
	if b.changed == "" {
		b.changed = "{}"
	}
	depth := 0
	if in != nil {
		if depth, b.by = in.depth+1, NullID(in.starter); in.kept {
			b.who = nil
		}
	}
	if held, err := w.wants(f, record, b); err != nil || !held {
		return 0, err
	}
	switch {
	case in != nil && in.flow == f.id:
		in.itself = true
		return 0, nil
	case depth > 5:
		in.stopped = append(in.stopped, f.name)
		return 0, nil
	}
	if b.once == nil && f.object != nil {
		b.once = f.once(record, w.e.Now(), w.C.zone)
	}
	return w.start(f.version, NullID(record), depth, b.by, b.once, b.changed, b.cause)
}

// wants is whether a flow starts for a record: only for one its own viewer reads, and one kept to a place for what is there.
func (w *Work) wants(f *flow, record int64, b begun) (bool, error) {
	reads := f.object != nil && (f.kept() || w.e.forAll[f.object.Name])
	if !f.kept() && !reads && f.criteria == nil && len(f.spec.Match) == 0 {
		return true, nil
	}
	if f.kept() && f.object != nil && !slices.Contains(f.spec.Within, w.e.flowPlaces.Of(f.object, b.values)) {
		return false, nil
	}
	d, err := w.before(f, record, b)
	if err != nil {
		return false, err
	}
	if reads {
		if row, err := d.row(w.Ctx, w.Tx, f.object, record); row == nil {
			return false, turnedDown(err)
		}
	}
	held := true
	if f.criteria != nil {
		yes, err := f.criteria.Eval(d.when(b))
		if held = yes == true; err != nil {
			return false, err
		}
	}
	if held {
		held, err = d.meets(f.spec.Match)
	}
	switch {
	case err == errIf:
		return false, w.unmet(f, record, b, errIf.Text)
	case err != nil || held || f.object == nil || clocked(f.trigger):
		return held, err
	}
	return false, w.unmet(f, record, b, "")
}

const unmet = "unmet"

// unmet leaves a line in the log for the last time a flow's If turned a record away, and why where that isn't what it asks: a
// change of many leaves the first ones'.
func (w *Work) unmet(f *flow, record int64, b begun, why string) error {
	if w.unmets++; w.unmets > 200 {
		return nil
	}
	return w.Exec(`INSERT INTO flow_run (flow_version_id, record_id, state, outcome, started_by, once, started_at, ended_at, cause, changed, error) VALUES (?1, ?2, 'done', '`+unmet+`', ?3, ?4, ?5, ?5, ?6, ?7, ?8)
		ON CONFLICT (once) WHERE once IS NOT NULL DO UPDATE SET started_by = excluded.started_by, started_at = excluded.started_at, ended_at = excluded.ended_at, cause = excluded.cause, changed = excluded.changed, error = excluded.error`,
		f.version, NullID(record), b.by, fmt.Sprintf("unmet:%d:%d", f.version, record), w.Now, w.cause(b.cause), b.changed, why)
}

// before is a flow about to start.
func (w *Work) before(f *flow, record int64, b begun) (*Doing, error) {
	cause, err := json.Marshal(b.cause)
	if err != nil {
		return nil, err
	}
	r := newRun(f, record)
	r.cause, r.changed = cause, json.RawMessage(cmp.Or(b.changed, "{}"))
	r.starter, _ = b.by.(int64)
	x, err := w.e.reading(w.Ctx, w.Tx, w.C, r)
	w.allowIf(x)
	return &Doing{exec: x, Ctx: context.WithValue(w.Ctx, joined{}, w), W: w, Q: w.Tx, on: f.object, id: record, Row: x.shown(f.object, b.values)}, err
}

// when is the record as its write has it, for a formula that may ask what it was.
func (d *Doing) when(b begun) formula.Record {
	return d.e.onRow(d.Ctx, d.Q, d.C, b.who, d.who(), d.on, d.shown(d.on, b.values), d.shown(d.on, b.old))
}

// shown is a row without what is hidden from whoever the flow reads as.
func (x *exec) shown(o *Object, row map[string]any) map[string]any {
	who := x.who()
	if who == nil || row == nil {
		return row
	}
	row = maps.Clone(row)
	for _, f := range o.Fields {
		if x.e.Access.Field(who, f) == "hidden" {
			delete(row, f.Name)
		}
	}
	return row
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

// cause is why a flow starts, with whom it came through.
func (w *Work) cause(why map[string]any) string {
	by := w.V.came()
	if in, _ := w.Ctx.Value(running{}).(*inRun); in != nil {
		by = in.came
	}
	by.Cause = cmp.Or(by.Cause, kit.Cause(w.Ctx))
	said, _ := json.Marshal(by.in(why))
	return string(said)
}

func (w *Work) start(version int64, record any, depth int, starter, once any, changed string, cause map[string]any) (int64, error) {
	res, err := w.Tx.ExecContext(w.Ctx, `INSERT INTO flow_run (flow_version_id, record_id, depth, started_by, once, started_at, changed, cause) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (once) WHERE once IS NOT NULL DO NOTHING`, version, record, depth, starter, once, w.Now, changed, w.cause(cause))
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
	came                came
	state               string
	step, depth         int
	told                bool // the step at hand read what an address with headers of its own said
	worn                bool // its texts took all the work they may
	shifts              bool // what its texts read changed each time
	took                time.Duration
	wake                sql.NullString
	turn                int
	worked              time.Duration
	done                []Done
	kept                memory
	f                   *flow
	problems            []FieldError
	cause, changed      json.RawMessage
}

func (e *Engine) LoadRun(ctx context.Context, q Queryer, id int64) (*flowRun, error) {
	r := &flowRun{id: id}
	var flowID int64
	var number int
	var done, cause, changed, kept string
	var worked int64
	err := q.QueryRowContext(ctx, `SELECT r.state, r.step, r.wake_at, r.depth, coalesce(r.started_by, 0), coalesce(r.record_id, 0), r.steps_done, v.flow_id, v.number, r.cause, r.changed, r.turn, r.worked_ms, r.kept
		FROM flow_run r JOIN flow_version v ON v.id = r.flow_version_id WHERE r.id = ?`, id).
		Scan(&r.state, &r.step, &r.wake, &r.depth, &r.starter, &r.record, &done, &flowID, &number, &cause, &changed, &r.turn, &worked, &kept)
	if err != nil {
		return nil, err
	}
	if err := errors.Join(json.Unmarshal([]byte(done), &r.done), json.Unmarshal([]byte(kept), &r.kept), json.Unmarshal([]byte(cause), &r.came)); err != nil {
		return nil, err
	}
	r.worked = time.Duration(worked) * time.Millisecond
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
		e.texts.Delete(id)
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
	if len(r.f.spec.Within) > 1 {
		if on, err := e.vouched(ctx, e.db, r.f); err != nil {
			return err
		} else if !on {
			j.Done = true
			return e.letGo(ctx, r)
		}
	}
	for until := time.Now().Add(Slice); ; {
		if r.step >= len(r.f.steps) {
			j.Done = true
			return e.finish(ctx, r)
		}
		if r.turn >= turnsMost || r.worked >= workMost {
			j.Done = true
			return e.halt(ctx, r, "held", i18n.T("flow.did.held", "Held back: a run takes {steps, number} steps or {minutes} minutes of work at most", "steps", turnsMost, "minutes", int(workMost/time.Minute)), false)
		}
		if time.Now().After(until) {
			return nil
		}
		out, err := e.DoStep(ctx, r)
		var refusal *Error
		var wait *RateLimited
		switch {
		case err == errTaken || err == errLater:
			return nil
		case r.worn:
			j.Done = true
			return e.halt(ctx, r, "held", i18n.T("flow.did.worn", "Held back: its texts take more work than one run of a flow may do"), false)
		case r.shifts:
			j.Done = true
			return e.halt(ctx, r, "held", i18n.T("flow.did.shifts", "Held back: what its texts read changed each time they were worked out"), false)
		case errors.As(err, &wait):
			j.Next = e.Now().Add(wait.After)
			return nil
		case errors.Is(err, errSpent):
			j.Done = true
			return e.halt(ctx, r, "held", i18n.T("flow.did.spent", "Held back: it has made and sent {n, number} today, which is all a flow may. It goes on tomorrow", "n", dayMost), true)
		case errors.As(err, &refusal) && r.f.steps[r.step].each >= 0:
			if r, err = e.passOver(ctx, r, refusal); err != nil {
				return err
			}
			continue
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
	}
}

const (
	turnsMost = 10_000
	workMost  = 10 * time.Minute
)

// unsaid leaves out of an ended run what an address with headers of its own said in it, and the values that came of that.
const unsaid = `kept = CASE WHEN json_extract(kept, '$.hushed') IS NULL THEN kept ELSE json_set(json_remove(kept, '$.answer.body'), '$.unsaid', json('true'),
	'$.values', json((SELECT json_group_object(v.key, json(kept -> ('$.values.' || v.key))) FROM json_each(kept, '$.values') v WHERE v.key NOT IN (SELECT value FROM json_each(kept, '$.aside'))))) END`

func (e *Engine) finish(ctx context.Context, r *flowRun) error {
	outcome := "done"
	switch k := r.kept; {
	case k.Looped:
		outcome = "loop"
	case k.Held:
		outcome = "held"
	case k.Wrong > 0:
		outcome = "errors"
	case k.Did == 0:
		outcome = "nothing"
	}
	return e.Write(ctx, nil, func(w *Work) error {
		return CmpErr(w.Exec(`UPDATE flow_run SET state = 'done', outcome = ?, ended_at = ?, wake_at = NULL, `+unsaid+` WHERE id = ? AND state IN ('running', 'waiting')`, outcome, w.Now, r.id),
			w.Exec(`UPDATE flow SET last_run_at = ? WHERE id = ?`, w.Now, r.f.id))
	})
}

func (e *Engine) halt(ctx context.Context, r *flowRun, outcome string, said i18n.Msg, tell bool) error {
	return e.Write(ctx, nil, func(w *Work) error { return w.halt(r, outcome, said, tell) })
}

// halt ends a run, saying why in its log, and where it is to tell to whoever looks after the flow.
func (w *Work) halt(r *flowRun, outcome string, said i18n.Msg, tell bool) error {
	line, _ := json.Marshal(Done{Step: r.step, At: w.Now, Did: said.String(), Said: &said})
	err := CmpErr(w.Exec(`UPDATE flow_run SET state = 'stopped', outcome = ?, ended_at = ?, wake_at = NULL, `+unsaid+`, steps_done = json_insert(steps_done, '$[#]', json(?)) WHERE id = ? AND state IN ('running', 'waiting')`, outcome, w.Now, string(line), r.id),
		w.Exec(`UPDATE flow SET last_run_at = ? WHERE id = ?`, w.Now, r.f.id))
	if err != nil || !tell {
		return err
	}
	return w.news(r.f, FlowNews{Did: outcome, Why: said.String(), Said: &said})
}

func (e *Engine) passOver(ctx context.Context, was *flowRun, refusal *Error) (*flowRun, error) {
	r, err := e.LoadRun(ctx, e.db, was.id)
	if err != nil {
		return nil, err
	}
	r.kept.Words = was.kept.Words
	_, record := r.hand()
	line := Done{Step: r.step, At: e.Stamp(), Error: refusal.Error(), Fix: r.blame(e.Catalog(), refusal)}
	each := r.f.steps[r.step].each
	r.kept.Wrong++
	r.kept.Each.Wrong++
	if r.step = each; r.kept.Each.At+1 < len(r.kept.Each.IDs) {
		r.kept.Each.At++
		r.step++
	}
	return r, e.Write(ctx, nil, func(w *Work) error { return w.moved(r, line, record, "running", nil, was.took) })
}

func (w *Work) moved(r *flowRun, line Done, record int64, state string, wake any, took time.Duration) error {
	most := saidMost
	if r.kept.Logged > logMost {
		most = briefly
	}
	line = line.short(most)
	said, _ := json.Marshal(line)
	r.kept.Logged += len(said)
	keep, err := json.Marshal(r.kept)
	if err != nil {
		return err
	}
	if line.At == "" {
		said = []byte("null")
	}
	many := line.At != "" && r.f.steps[line.Step].each >= 0
	if many {
		if err := w.Exec(`INSERT INTO flow_line (flow_run_id, step, record_id, line) VALUES (?, ?, ?, ?)`, r.id, line.Step, NullID(record), string(said)); err != nil {
			return err
		}
		said = []byte("null")
	}
	res, err := w.Tx.ExecContext(w.Ctx, `UPDATE flow_run SET state = ?1, wake_at = ?2, step = ?3, kept = ?4, turn = turn + 1, worked_ms = worked_ms + ?5,
		steps_done = CASE WHEN ?6 = 'null' THEN steps_done ELSE json_insert(steps_done, '$[#]', json(?6)) END WHERE id = ?7 AND turn = ?8 AND state IN ('running', 'waiting')`,
		state, wake, r.step, string(keep), took.Milliseconds(), string(said), r.id, r.turn)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errTaken
	}
	if r.turn++; !many && line.At != "" {
		r.done = append(r.done, line)
	}
	r.state = state
	return nil
}

type outcome struct {
	d           Done
	next        int
	idle        bool
	wake        *time.Time
	asked       bool
	stay, quiet bool
	stopped     bool
}

type exec struct {
	e     *Engine
	C     *Catalog
	r     *flowRun
	V     *Viewer // who it does things as
	reads *Viewer
	Dry   bool
	ahead *ahead
	Plain bool
	blank []string

	may    *values.Allowance
	over   func(longWork) error
	long   *longWork
	worded map[string]worded
	again  int
}

// who is whom a flow reads as: nobody is asked where an Admin reads everything there is.
func (x *exec) who() *Viewer {
	if x.reads == nil || x.reads.Admin && len(x.e.forAll) == 0 {
		return nil
	}
	return x.reads
}

type ahead struct {
	row          map[string]any
	skipped, did string
	delivery     int64
	answer       *answered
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
	ctx = kit.WithCause(ctx, r.came.Cause)
	x, err := e.acting(ctx, r)
	if err != nil {
		return outcome{}, err
	}
	i := r.step
	r.told = false
	x.had()
	x.allowRun()
	defer func() { r.took = time.Since(began) }()
	of := x.may.Work
	if out := e.stepKinds.of[r.f.steps[i].Do].Outside; out != nil {
		if do := out(r.f.steps[i].Step); do != nil {
			err := x.reach(ctx, do)
			if x.took(of); err != nil {
				return outcome{}, err
			}
		}
	}
	for {
		out, err := x.step(ctx, i, began)
		if x.long != nil {
			// What an outside address answered isn't asked for twice.
			if err = x.workOut(ctx); err == nil && x.ahead == nil && time.Since(began) > apiece {
				err = x.later()
			}
			if err == nil {
				continue
			}
		}
		return out, err
	}
}

// step does one step in one write, with what it leaves of its run.
func (x *exec) step(ctx context.Context, i int, began time.Time) (out outcome, err error) {
	e, r := x.e, x.r
	of, blank := x.may.Work, slices.Clone(x.blank)
	in := &inRun{flow: r.f.id, run: r.id, depth: r.depth, starter: r.starter, came: r.came, alone: r.f.spec.Alone}
	if r.f.kept() { // what it sets off has nobody to act as
		in.kept, in.starter, in.came = true, 0, came{Cause: r.came.Cause}
	}
	was := *r
	if was.kept.Each != nil {
		each := *was.kept.Each
		was.kept.Each = &each
	}
	err = e.joined(context.WithValue(ctx, running{}, in), x.V, func(w *Work) error {
		x.allowMoment()
		of = x.may.Work
		if e.Exists(w.Ctx, w.Tx, `SELECT 1 FROM flow_run WHERE id = ? AND turn = ? AND state IN ('running', 'waiting')`, r.id, r.turn) != nil {
			return errTaken
		}
		if out.stopped, err = x.stops(w); err != nil || out.stopped {
			return err
		}
		_, record := r.hand()
		if out, err = x.act(w.Ctx, w, i); err != nil {
			return err
		} else if x.long != nil {
			return errLong
		}
		if do := r.f.steps[i].Do; r.told && do != "if" && do != "branch" {
			said := i18n.T("flow.did.hushed", "Done with what {name} answered, which isn’t shown: that address is sent headers of its own", "name", r.kept.Hushed)
			out.d.Did, out.d.Said = said.String(), &said
		}
		if len(in.stopped) > 0 {
			out.d.Did += fmt.Sprintf(". Did not start %s: flows start flows five deep at most", strings.Join(in.stopped, ", "))
		}
		if len(in.stopped) > 0 || in.itself {
			r.kept.Looped = true
		}
		if out.d.Wrong {
			r.kept.Wrong++
		}
		if out.d.Looped = in.itself; !out.idle {
			r.kept.Did++
		}
		took := time.Since(began)
		out.d.Ms, out.d.Unread = took.Milliseconds(), x.blank
		state, wake := "running", any(nil)
		if out.wake != nil {
			state, wake = "waiting", out.wake.UTC().Format(Stamp)
		} else if out.asked {
			state = "waiting"
		}
		switch {
		case out.stay:
		case out.next > 0:
			r.step = out.next
		default:
			r.step = r.follow(i)
		}
		line := out.d
		if out.quiet {
			line = Done{}
		}
		x.took(of)
		return w.moved(r, line, record, state, wake, took)
	})
	if err != nil {
		if refusal := (*Error)(nil); r.told && !r.kept.Unsaid && errors.As(err, &refusal) {
			err = Refusing(400, i18n.T("flow.did.hushed_not", "It can’t be done with what {name} answered, which isn’t shown: that address is sent headers of its own.", "name", r.kept.Hushed))
		}
		was.shifts = r.shifts
		*r, x.blank = was, blank
		x.took(of)
	}
	return out, err
}

func (x *exec) doing(ctx context.Context, q Queryer, i int) (*Doing, error) {
	d := &Doing{exec: x, Ctx: ctx, Q: q, st: x.r.f.steps[i], i: i}
	d.on, d.id = x.r.hand()
	var err error
	d.Row, err = x.row(ctx, q, d.on, d.id)
	return d, err
}

func (x *exec) reach(ctx context.Context, do func(*Doing) (string, error)) error {
	d, err := x.doing(ctx, x.e.db, x.r.step)
	if err != nil {
		return err
	}
	x.ahead = &ahead{row: d.Row}
	if x.ahead.skipped, err = d.skip(); err != nil || x.ahead.skipped != "" {
		return err
	}
	x.r.told = false
	x.ahead.did, x.ahead.err = do(d)
	var refusal *Error
	if !errors.As(x.ahead.err, &refusal) {
		return x.ahead.err
	}
	return nil
}

func (x *exec) act(ctx context.Context, w *Work, i int) (outcome, error) {
	q := Queryer(x.e.db)
	if w != nil {
		q = w.Tx
	}
	d, err := x.doing(ctx, q, i)
	if err != nil && x.ahead == nil {
		return outcome{d: Done{Step: i, At: x.e.Stamp()}}, err
	}
	d.W, d.out = w, outcome{d: Done{Step: i, At: x.e.Stamp()}}
	if x.ahead != nil {
		d.Row, d.out.d.Did, err = x.ahead.row, x.ahead.skipped, nil
	} else {
		// Whether a step's condition held is all that is said of it.
		if d.out.d.Did, err = d.skip(); err == nil {
			x.r.told = false
		}
	}
	if err == nil && d.out.d.Did == "" {
		err = x.e.stepKinds.of[d.st.Do].Do(d)
	} else {
		d.out.idle = true
	}
	return d.out, err
}

func (e *Engine) joined(ctx context.Context, v *Viewer, do func(*Work) error) error {
	return e.Write(ctx, v, func(w *Work) error {
		w.Join()
		return do(w)
	})
}

// lostRun fails a run the app stopped at each time.
func (e *Engine) lostRun(ctx context.Context, j *Job, why string) error {
	id, _ := strconv.ParseInt(j.About, 10, 64)
	r, err := e.LoadRun(ctx, e.db, id)
	if err != nil {
		return Ignore(err, sql.ErrNoRows)
	}
	return e.fail(ctx, r, why, "")
}

func (e *Engine) fail(ctx context.Context, r *flowRun, why, fix string) error {
	return e.Write(ctx, nil, func(w *Work) error {
		why, fix = ClipTo(why, saidMost), ClipTo(fix, saidMost)
		line, _ := json.Marshal(Done{Step: r.step, At: w.Now, Error: why, Fix: fix})
		res, err := w.Tx.ExecContext(w.Ctx, `UPDATE flow_run SET state = 'failed', outcome = 'failed', error = ?, ended_at = ?, wake_at = NULL, `+unsaid+`, steps_done = json_insert(steps_done, '$[#]', json(?))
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
		return w.news(r.f, FlowNews{Did: "failed", Step: r.step + 1, Why: cmp.Or(fix, why)})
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
		w.Events = append(w.Events, Event{Object: "notification", ID: user})
	}
	return nil
}

func (x *exec) row(ctx context.Context, q Queryer, o *Object, id int64) (map[string]any, error) {
	if o == nil || id == 0 {
		return nil, nil
	}
	how := ""
	if x.who() != nil {
		how = "read"
	}
	query, args, keys := x.e.RowSQL(x.C, x.who(), o, id, how)
	values, into := make([]any, len(keys)), make([]any, len(keys))
	for i := range values {
		into[i] = &values[i]
	}
	if err := q.QueryRowContext(ctx, query, args...).Scan(into...); err == sql.ErrNoRows && x.who() != nil {
		return nil, Refusing(400, i18n.T("flow.unseen", "Its roles don’t let the flow see this {object, lower}.", "object", o.Label))
	} else if err == sql.ErrNoRows {
		return nil, Refusing(400, i18n.T("flow.record_gone", "The {object} is no longer there.", "object", strings.ToLower(o.Label)))
	} else if err != nil {
		return nil, err
	}
	row := make(map[string]any, len(keys))
	for i, k := range keys {
		row[k] = values[i]
	}
	binned := x.r.f.trigger == "deleted" || x.r.f.trigger == "any_change" || x.r.kept.Gone
	if row["_deleted_at"] != nil && !(binned && id == x.r.record) {
		return nil, Refusing(400, i18n.T("flow.record_binned", "The {object} is in the Recycle Bin.", "object", strings.ToLower(o.Label)))
	}
	return x.shown(o, row), nil
}

func (x *exec) eval(s *facts, f *Formula) (any, error) {
	on := x.e.OnRow(s.ctx, s.q, x.C, nil, s.on, s.row, nil)
	if who := x.who(); who != nil {
		on.Value = func(ref Ref) (any, error) {
			return x.e.ValueAt(s.ctx, s.q, x.C, who, s.on, s.id, strings.Join(append(slices.Clone(ref.Path), ref.Field), "."))
		}
	}
	return f.Eval(on)
}

func (d *Doing) skip() (string, error) {
	st := d.st
	if st.Off {
		return "Skipped: it is switched off.", nil
	}
	if st.On != "" {
		ways := []string{"approved", "rejected"}
		if st.On == "yes" || st.On == "no" {
			ways = []string{"yes", "no"}
		}
		answer := ""
		for _, d := range d.r.done {
			if slices.Contains(ways, d.Answer) {
				answer = d.Answer
			}
		}
		switch {
		case answer == "" && d.Dry:
			return "", nil
		case answer != st.On:
			return "Skipped: only if " + map[string]string{"approved": "approved", "rejected": "declined", "yes": "its If held", "no": "its If didn’t hold"}[st.On] + ".", nil
		}
	}
	const unmet = "Skipped: its condition wasn’t met."
	if st.cond != nil && st.Do != "branch" {
		if yes, err := d.Eval(st.cond); err != nil || yes != true {
			return unmet, err
		}
	}
	if held, err := d.meets(st.Match); err != nil || !held {
		return unmet, err
	}
	return "", nil
}

func (x *exec) evalOn(ctx context.Context, q Queryer, f *Formula, all []Filter) (met, there bool, err error) {
	d := &Doing{exec: x, Ctx: ctx, Q: q, on: x.r.f.object, id: x.r.record}
	var refusal *Error
	if d.Row, err = x.row(ctx, q, d.on, d.id); errors.As(err, &refusal) {
		return false, false, nil
	} else if err != nil {
		return false, false, err
	}
	met, err = d.asked(f, all)
	return met, true, err
}

// asked is whether a formula and conditions hold of a record. Where there is neither, nothing was asked.
func (d *Doing) asked(f *Formula, all []Filter) (bool, error) {
	if f != nil {
		if yes, err := d.Eval(f); err != nil || yes != true {
			return false, err
		}
	}
	return d.meets(all)
}

func (f *flow) stops() bool { return f.stop != nil || len(f.spec.StopAt) > 0 }

func (e *Engine) heldNow(ctx context.Context, r *flowRun) (bool, error) {
	if r.step >= len(r.f.steps) || r.f.steps[r.step].holds == nil || !slices.ContainsFunc(r.done, func(d Done) bool { return d.Step == r.step && d.Waiting != "" }) {
		return false, nil
	}
	x, err := e.reading(ctx, e.db, e.Catalog(), r)
	if err != nil {
		return false, err
	}
	held, there, err := x.evalOn(ctx, e.db, r.f.steps[r.step].holds, nil)
	return held || !there, err
}

func (x *exec) stops(w *Work) (bool, error) {
	if !x.r.f.stops() {
		return false, nil
	}
	if held, _, err := x.evalOn(w.Ctx, w.Tx, x.r.f.stop, x.r.f.spec.StopAt); err != nil || !held {
		return false, err
	}
	return true, w.stopRun(x.r.id, x.r.step, x.r.f, x.r.record)
}

func newRun(f *flow, record int64) *flowRun {
	return &flowRun{f: f, record: record, cause: json.RawMessage("{}"), changed: json.RawMessage("{}")}
}

func (e *Engine) TryFlow(ctx context.Context, v *Viewer, spec FlowSpec, record int64) ([]Done, error) {
	if len(spec.Within) == 0 && (v == nil || !v.Admin) {
		return nil, Refusing(403, i18n.T("flow.admin_tries", "Only an Admin tries flows."))
	} else if err := e.keepsFlows(ctx, e.db, v, spec.Within, false); err != nil {
		return nil, err
	}
	c := e.Catalog()
	if err := e.vouch(ctx, e.db, &spec); err != nil {
		return nil, err
	} else if err := e.letOut(ctx, e.db, v, spec.ID, &spec); err != nil {
		return nil, err
	}
	if problems, err := e.amissTo(ctx, v, spec); err != nil {
		return nil, err
	} else if len(problems) > 0 {
		return nil, AllWrong(problems)
	}
	f, _ := e.Compile(ctx, e.db, c, spec)
	r := newRun(f, record)
	r.starter = v.ID
	x, err := e.acting(ctx, r)
	if err != nil {
		return nil, err
	}
	x.Dry = true
	x.allowRun()
	x.may.Work = values.WorkMost
	row, err := x.row(ctx, e.db, f.object, record)
	var refusal *Error
	if errors.As(err, &refusal) {
		return nil, Refusing(404, i18n.T("flow.none_to_try", "There's no such {object} to try it on.", "object", strings.ToLower(f.object.Label)))
	} else if err != nil {
		return nil, err
	}
	d, met := &Doing{exec: x, Ctx: ctx, Q: e.db, on: f.object, id: record, Row: row}, true
	if f.criteria != nil {
		yes, err := f.criteria.Eval(d.when(begun{who: v, values: row, old: row}))
		if err != nil {
			return nil, err
		}
		met = yes == true
	}
	if met {
		if met, err = d.meets(f.spec.Match); err != nil {
			return nil, err
		}
	}
	if !met {
		return []Done{{Step: -1, Did: "Its criteria are not met by this " + strings.ToLower(f.object.Label) + ": nothing would run."}}, nil
	}
	out := []Done{}
	for x.r.step < len(f.steps) {
		i := x.r.step
		one, err := x.act(ctx, nil, i)
		if errors.As(err, &refusal) {
			one.d.Error = refusal.Error()
		} else if err != nil {
			return nil, err
		}
		if x.r.step = one.next; one.next == 0 {
			x.r.step = x.r.follow(i)
		}
		if one.d.Unread, x.blank = x.blank, nil; !one.quiet {
			out = append(out, one.d)
			x.r.done = out
		}
	}
	return out, nil
}
