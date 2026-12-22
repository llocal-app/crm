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
	"strings"
	"time"

	"github.com/llocal-app/crm/base/formula"
	"github.com/llocal-app/crm/base/i18n"
)

// Flows: "when this, if that, then do these". A flow is a name and a switch; what it does is
// a version, never edited. The live version starts runs from writes (made, changed, a field
// becoming a value, deleted, restored, or any of those), from the clock (a date some days away, a time of day), from forms, from
// activities written on a record, from a case's promise warning or breaking, and by hand;
// each run is a row worked by the job runner a step at a time (flowrun.go). A version says
// how often it may start for one record, and when a run under way stops.

// FlowSpec is a flow as Setup saves it: a new one, or with ID a new version of one.
type FlowSpec struct {
	ID       int64  `json:"id,omitempty"`
	Name     string `json:"name"`
	Object   string `json:"object,omitempty"`
	Trigger  string `json:"trigger"`
	Detail   Detail `json:"trigger_detail"`
	Criteria string `json:"criteria"`
	Steps    []Step `json:"steps"`
	// Runs is how often it may start for one record: each time ("" or each), once, or at most
	// once a calendar day or week.
	Runs string `json:"runs,omitempty"`
	// Stop is a condition on the record: a run under way stops once it holds.
	Stop string `json:"stop_when,omitempty"`
	// RunBy are the roles besides Admins who may start it by hand.
	RunBy []string `json:"run_by,omitempty"`
}

// Detail is what a trigger needs: field_becomes a field and a value; date_near a date field,
// how many days from today its date is (7: a week away, -2: two days past) and the hour; a
// time of day its hour and minute; form the form; activity the kinds (none: any), the words
// it says any of, and how many such in how many days on the account.
type Detail struct {
	Field   string   `json:"field,omitempty"`
	Value   any      `json:"value,omitempty"`
	Days    int      `json:"days,omitempty"`
	Hour    int      `json:"hour,omitempty"`
	Minute  int      `json:"minute,omitempty"`
	Form    int64    `json:"form,omitempty"`
	Kinds   []string `json:"kinds,omitempty"`
	Words   []string `json:"words,omitempty"`
	AtLeast int      `json:"at_least,omitempty"`
	Own     any      `json:"-"`
}

// Step is one thing a flow does. Do says which: set, create, tell, assign, wait, ask, call,
// branch, or a kind an app registered. If is a condition on the record as it is when the step's turn
// comes, and a branch's own test; On (approved or rejected) runs it only after that answer to
// the run's last ask, and (yes or no) only on that side of the last branch. A value that starts with
// = is a formula on the record. A message may hold merge fields: {{Name}}, {{Account.Name}}.
type Step struct {
	Do      string         `json:"do"`
	If      string         `json:"if,omitempty"`
	On      string         `json:"on,omitempty"`
	Object  string         `json:"object,omitempty"`     // create: what to make
	Values  map[string]any `json:"values,omitempty"`     // set, create
	User    int64          `json:"user,omitempty"`       // tell, assign, ask: a person
	Owner   bool           `json:"owner,omitempty"`      // tell, ask: the record's owner
	Manager bool           `json:"manager,omitempty"`    // tell, ask: a Manager who shares a team with the record's owner
	Team    int64          `json:"team,omitempty"`       // tell, assign, ask: a team
	Role    string         `json:"role,omitempty"`       // tell: everyone who holds the role
	Round   int64          `json:"round,omitempty"`      // assign: a team's members in turn, skipping who is away
	Message string         `json:"message,omitempty"`    // tell; ask: what is asked
	Days    float64        `json:"days,omitempty"`       // wait (with holds: at most)
	Hours   float64        `json:"hours,omitempty"`      // wait (with holds: at most)
	Until   string         `json:"until,omitempty"`      // wait: a formula giving a date or a time
	Holds   string         `json:"holds,omitempty"`      // wait: until this condition holds of the record, Days or Hours at most
	Open    bool           `json:"open_hours,omitempty"` // wait: Days and Hours count only business hours, the record's or the company's
	Webhook int64          `json:"webhook,omitempty"`    // call
	Own     any            `json:"-"`
}

// flow is a version read and checked against the catalog: ready to start runs and do steps.
type flow struct {
	id, version int64
	number      int
	name        string
	object      *Object
	trigger     string
	detail      Detail
	becomes     any // field_becomes: the value as stored
	criteria    *Formula
	stop        *Formula
	says        []*regexp.Regexp // activity: its words, each whole
	steps       []step
	spec        FlowSpec
}

type step struct {
	Step
	cond    *Formula
	values  map[string]any // literals as given, or *Formula
	until   *Formula
	holds   *Formula
	message []MergePart
}

// part is a piece of a message: text, or a merge field's formula; field when that is one of
// the record's own fields, said as a person reads it.
type MergePart struct {
	Text    string
	Formula *Formula
	Field   *Field
	Raw     string // a merge field as it was written: {{Lead.FirstName}}
}

// changes says a change to a record starts the flow: an Ask in it holds that change.
func changes(trigger string) bool {
	return trigger == "changed" || trigger == "made_or_changed" || trigger == "field_becomes"
}

// clocked says the trigger is the clock's: no write starts it.
func clocked(trigger string) bool { return trigger == "date_near" || trigger == "time_of_day" }

// compile checks a flow against the catalog and the rows it names, and makes it ready. Each
// problem is said against where it is: "criteria", "steps.2.values.status", with ":12" after
// it when a formula's sentence is about its twelfth character.
func (e *Engine) Compile(ctx context.Context, q Queryer, c *Catalog, spec FlowSpec) (*flow, []FieldError) {
	f := &flow{name: strings.TrimSpace(spec.Name), trigger: spec.Trigger, detail: spec.Detail, spec: spec}
	k := &Checking{Ctx: ctx, e: e, Q: q, c: c, f: f}
	bad := k.bad
	if f.name == "" || len(f.name) > 120 {
		bad("name", Refuse(400, "A flow needs a name, of 120 characters at most."))
	}
	if !slices.Contains(e.triggers(), spec.Trigger) {
		bad("trigger", Refuse(400, "When is one of: %s.", strings.Join(e.triggers(), ", ")))
		return f, k.problems
	}
	if err := e.owned(&f.spec); err != nil {
		bad("steps", err)
		return f, k.problems
	}
	spec, f.detail = f.spec, f.spec.Detail
	if spec.Object != "" {
		o, err := c.Object(spec.Object)
		if err == nil && !o.Stored() {
			err = Refuse(400, "%s are not records a flow can be about.", o.Plural)
		}
		if err != nil {
			bad("object", err)
			return f, k.problems
		}
		f.object = o
	} else if spec.Trigger != "time_of_day" {
		bad("object", Refuse(400, "Say what kind of record the flow is about."))
		return f, k.problems
	}
	if !slices.Contains([]string{"", "each", "once", "day", "week"}, spec.Runs) {
		bad("runs", Refusing(400, i18n.T("flow.runs_are", "It runs each time, once, or at most once a day or a week for a record.")))
	} else if spec.Runs != "" && spec.Runs != "each" && f.object == nil {
		bad("runs", Refusing(400, i18n.T("flow.runs_no_record", "A flow about no record runs once a day already.")))
	}
	for _, role := range spec.RunBy {
		if f.object == nil || !slices.Contains(c.roles, role) {
			bad("run_by", Refusing(400, i18n.T("flow.run_by", "Only a flow about records is run by hand, by the CRM’s roles.")))
			break
		}
	}
	d := spec.Detail
	switch spec.Trigger {
	case "field_becomes":
		fl := f.object.byName[d.Field]
		if fl == nil || fl.Column == "" {
			bad("trigger_detail.field", Refuse(400, "%s have no field called %s.", f.object.Plural, d.Field))
		} else if v, err := c.Value(fl, d.Value, false); err != nil {
			bad("trigger_detail.value", err)
		} else {
			f.becomes = v
		}
	case "date_near":
		fl := f.object.byName[d.Field]
		if fl == nil || fl.Column == "" || fl.As() != "date" && fl.As() != "datetime" {
			bad("trigger_detail.field", Refuse(400, "%s have no date called %s.", f.object.Plural, d.Field))
		}
		if d.Days < -365 || d.Days > 365 {
			bad("trigger_detail.days", Refuse(400, "Days are from -365 to 365: 7 is a week before the date, -2 two days after it."))
		}
		fallthrough
	case "time_of_day":
		if d.Hour < 0 || d.Hour > 23 || d.Minute < 0 || d.Minute > 59 {
			bad("trigger_detail.hour", Refuse(400, "A time of day is an hour from 0 to 23 and a minute from 0 to 59, in the company's time zone."))
		}
	case "form":
		var object int64
		if err := q.QueryRowContext(ctx, `SELECT object_id FROM form WHERE id = ?`, d.Form).Scan(&object); err != nil || object != f.object.ID {
			bad("trigger_detail.form", Refuse(400, "Pick a form that makes %s.", strings.ToLower(f.object.Plural)))
		}
	case "activity":
		for _, kind := range d.Kinds {
			if !slices.Contains(e.talk.Starts, kind) {
				bad("trigger_detail.kinds", Refusing(400, i18n.T("flow.kinds", "An activity is one of: {kinds}.", "kinds", strings.Join(e.talk.Starts, ", "))))
				break
			}
		}
		if len(d.Words) > 50 || slices.ContainsFunc(d.Words, func(w string) bool { w = strings.TrimSpace(w); return w == "" || len(w) > 100 }) {
			bad("trigger_detail.words", Refusing(400, i18n.T("flow.words", "Up to 50 words or phrases, each of 1 to 100 characters.")))
		}
		for _, w := range d.Words {
			f.says = append(f.says, saying(w))
		}
		if d.AtLeast != 0 || d.Days != 0 {
			if d.AtLeast < 1 || d.AtLeast > 100 || d.Days < 1 || d.Days > 365 {
				bad("trigger_detail.at_least", Refusing(400, i18n.T("flow.at_least_range", "At least is 1 to 100, in 1 to 365 days.")))
			}
		}
	default:
		if own := e.flowTriggers[spec.Trigger]; own.Check != nil {
			own.Check(k)
		}
	}
	_, own := e.flowTriggers[spec.Trigger]
	k.asItIs = own || clocked(spec.Trigger) || slices.Contains([]string{"form", "activity", "by_hand"}, spec.Trigger)
	f.criteria = k.parse("criteria", spec.Criteria, formula.Checkbox, !k.asItIs)
	f.stop = k.parse("stop_when", spec.Stop, formula.Checkbox, false)
	if len(spec.Steps) == 0 || len(spec.Steps) > 50 {
		bad("steps", Refuse(400, "A flow has from 1 to 50 steps."))
	}
	for i, s := range spec.Steps {
		k.i, k.st = i, &step{Step: s, values: map[string]any{}}
		k.st.cond = k.Parse("if", s.If, formula.Checkbox)
		switch s.On {
		case "", "approved", "rejected":
		case "yes", "no":
			if !slices.ContainsFunc(spec.Steps[:i], func(x Step) bool { return x.Do == "branch" }) {
				k.Bad("on", Refusing(400, i18n.T("flow.on_branch", "A step runs on one side of an If that comes before it.")))
			}
		default:
			k.Bad("on", Refuse(400, "A step runs on approved or rejected, after an Ask."))
		}
		if kind := e.stepKinds.of[s.Do]; kind == nil {
			k.Bad("do", Refuse(400, "A step does one of: %s.", strings.Join(e.stepKinds.names, ", ")))
		} else {
			kind.Check(k)
		}
		f.steps = append(f.steps, *k.st)
	}
	return f, k.problems
}

// vouch has each step take note of what an Admin saving or trying the flow takes on.
func (e *Engine) vouch(ctx context.Context, q Queryer, spec *FlowSpec) error {
	if err := e.owned(spec); err != nil {
		return err
	}
	for _, s := range spec.Steps {
		if kind := e.stepKinds.of[s.Do]; kind != nil && kind.Vouch != nil {
			if err := kind.Vouch(ctx, q, s.Own); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *Engine) Exists(ctx context.Context, q Queryer, query string, args ...any) error {
	var one int
	return q.QueryRowContext(ctx, query, args...).Scan(&one)
}

var MergeMark = regexp.MustCompile(`\{\{\s*([^{}]+?)\s*\}\}`)

// saying matches a word or a phrase whole, in any case, with any space between its words:
// "cancel" is not in "cancellation".
func saying(w string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{N}_])` + strings.Join(strings.Fields(regexp.QuoteMeta(w)), `\s+`) + `(?:$|[^\p{L}\p{N}_])`)
}

// merge reads a message's merge fields, each a field of the flow's record as a formula names
// it, with the object's name or label before it or not: {{Lead.FirstName}}, {{Account.Name}}.
func (e *Engine) MergeParts(c *Catalog, o *Object, text string) ([]MergePart, error) {
	var parts []MergePart
	last := 0
	for _, m := range MergeMark.FindAllStringSubmatchIndex(text, -1) {
		if o == nil {
			return nil, Refuse(400, "A flow about no record has no fields to merge.")
		}
		parts = append(parts, MergePart{Text: text[last:m[0]]})
		name := text[m[2]:m[3]]
		for _, prefix := range []string{o.Name, strings.ReplaceAll(o.Label, " ", "")} {
			if head, rest, ok := strings.Cut(name, "."); ok && strings.EqualFold(head, prefix) {
				name = rest
			}
		}
		if strings.EqualFold(name, "Name") && o.byName["name"] == nil && o.name != nil {
			name = o.name.Name
		}
		parsed, err := c.Formula(name, Place{Object: o.Name})
		if err == nil && parsed.Gives() != formula.Text && parsed.Gives() != formula.ID {
			parsed, err = c.Formula("TEXT("+name+")", Place{Object: o.Name})
		}
		if err != nil {
			return nil, Refuse(400, "The merge field {{%s}}: %s", text[m[2]:m[3]], err)
		}
		p := MergePart{Formula: parsed, Raw: text[m[0]:m[1]]}
		if reads := parsed.Reads(); len(reads) == 1 && len(reads[0].Path) == 0 && c.ByName[reads[0].Object] != nil && !strings.ContainsAny(name, "()+-*/&<>=,\" ") {
			p.Field = c.ByName[reads[0].Object].byName[reads[0].Field]
		}
		parts = append(parts, p)
		last = m[1]
	}
	return append(parts, MergePart{Text: text[last:]}), nil
}

// Flow is a flow as Setup lists it, and with Versions as one flow's page shows it.
type Flow struct {
	ID        int64         `json:"id"`
	Name      string        `json:"name"`
	Object    string        `json:"object,omitempty"`
	Template  *string       `json:"template"`
	On        bool          `json:"is_active"`
	Live      *int          `json:"live_version"`   // the number of the version that runs
	Latest    int           `json:"latest_version"` // the newest; above Live: an edit not switched on yet
	Trigger   string        `json:"trigger"`
	LastRunAt *string       `json:"last_run_at"`
	LastState *string       `json:"last_run_state"` // of its newest run: running, waiting, done, failed
	LastError *string       `json:"last_run_error"`
	FailedDay int           `json:"failed_last_day"` // runs that failed in the last 24 hours
	Running   int           `json:"waiting_runs"`    // runs not ended
	Versions  []FlowVersion `json:"versions,omitempty"`
}

type FlowVersion struct {
	ID        int64    `json:"id"`
	Number    int      `json:"number"`
	FlowSpec           // as saved
	CreatedAt string   `json:"created_at"`
	CreatedBy *int64   `json:"created_by"`
	ByName    *string  `json:"created_by.name"`
	Problems  []string `json:"problems,omitempty"` // what stops it running now: a field gone, a team gone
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

// Flows are every flow, on or off, with its last run and how it ended, for an Admin.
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

// Flow is one flow with every version, newest first, and what stops each running now.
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
		return nil, CmpErr(err, Refuse(404, "There's no such flow."))
	}
	c := e.Catalog()
	err = Each(ctx, e.db, `SELECT v.id, v.number, v.created_at, v.created_by, u.name, v.trigger_kind, v.trigger_detail, v.criteria, v.steps, v.runs, v.stop_when, v.run_by
		FROM flow_version v LEFT JOIN _user u ON u.id = v.created_by WHERE v.flow_id = ? ORDER BY v.number DESC`, []any{id}, func(rows *sql.Rows) error {
		var fv FlowVersion
		var detail, steps, by string
		if err := rows.Scan(&fv.ID, &fv.Number, &fv.CreatedAt, &fv.CreatedBy, &fv.ByName, &fv.Trigger, &detail, &fv.Criteria, &steps, &fv.Runs, &fv.Stop, &by); err != nil {
			return err
		}
		if err := errors.Join(decode(detail, &fv.Detail), decode(steps, &fv.Steps), decode(by, &fv.RunBy)); err != nil {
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

// SaveFlow saves a flow as a new version, switched off: a new flow, or with ID a new version
// of one, while the version that runs goes on running. For an Admin. It answers the flow's id.
func (e *Engine) SaveFlow(ctx context.Context, v *Viewer, spec FlowSpec) (id int64, err error) {
	if v == nil || !v.Admin {
		return 0, Refuse(403, "Only an Admin saves flows.")
	}
	c := e.Catalog()
	err = e.Write(ctx, v, func(w *Work) error {
		if spec.ID != 0 {
			var object sql.NullString
			if err := w.Tx.QueryRowContext(w.Ctx, `SELECT o.name FROM flow f LEFT JOIN _object o ON o.id = f.object_id WHERE f.id = ?`, spec.ID).Scan(&object); err != nil {
				return CmpErr(Ignore(err, sql.ErrNoRows), Refuse(404, "There's no such flow."))
			}
			if object.String != spec.Object {
				return &Error{Status: 400, Fields: []FieldError{{"object", "A flow's object can't change: make a new flow for " + cmpStr(spec.Object, "no record") + "."}}}
			}
		}
		if err := e.vouch(w.Ctx, w.Tx, &spec); err != nil {
			return err
		}
		if _, problems := w.e.Compile(w.Ctx, w.Tx, c, spec); len(problems) > 0 {
			return &Error{Status: 400, Fields: problems}
		}
		detail, _ := json.Marshal(spec.Detail)
		steps, _ := json.Marshal(spec.Steps)
		by, _ := json.Marshal(append([]string{}, spec.RunBy...))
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
		if err := w.Exec(`INSERT INTO flow_version (flow_id, number, trigger_kind, trigger_detail, criteria, steps, runs, stop_when, run_by, created_at, created_by)
			VALUES (?1, (SELECT coalesce(max(number), 0) + 1 FROM flow_version WHERE flow_id = ?1), ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, spec.Trigger, string(detail), spec.Criteria, string(steps), cmp.Or(spec.Runs, "each"), spec.Stop, string(by), w.Now, w.Me()); err != nil {
			return err
		}
		return w.Audit("flow", map[bool]string{true: "made", false: "changed"}[spec.ID == 0], strings.TrimSpace(spec.Name), spec)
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
		return &Error{Status: 400, Fields: []FieldError{{"name", "Another flow has this name."}}}
	}
	return err
}

// audit notes a change to Setup made inside a write.
func (w *Work) Audit(area, operation, target string, detail any) error {
	said, _ := json.Marshal(detail)
	if Unchanged(operation, said) {
		return nil
	}
	return w.Exec(`INSERT INTO setup_audit (changed_at, user_id, through, area, operation, target, detail) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		w.Now, w.Me(), w.Through(), area, operation, target, string(said))
}

// SwitchFlow turns a flow on, running the version numbered (its newest when 0), or off. A
// version that no longer fits the catalog, or names something gone, is refused with what
// to fix. Runs under way finish on the version they started on. For an Admin.
func (e *Engine) SwitchFlow(ctx context.Context, v *Viewer, id int64, on bool, number int) error {
	if v == nil || !v.Admin {
		return Refuse(403, "Only an Admin switches flows on and off.")
	}
	c := e.Catalog()
	err := e.Write(ctx, v, func(w *Work) error {
		var name string
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT name FROM flow WHERE id = ?`, id).Scan(&name); err != nil {
			return CmpErr(Ignore(err, sql.ErrNoRows), Refuse(404, "There's no such flow."))
		}
		if !on {
			return CmpErr(w.Exec(`UPDATE flow SET is_active = 0 WHERE id = ?`, id), w.Audit("flow", "changed", name, map[string]bool{"is_active": false}))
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
			// Its clock starts from now: what fell due while it was off is not done.
			due, _ := f.due(w.e.Now(), c.zone)
			if err := w.Exec(`INSERT INTO job (kind, about, run_at, progress) VALUES ('flow_clock', ?1, ?2, ?3) ON CONFLICT (kind, about) DO UPDATE SET run_at = ?2, failed_at = NULL, tries = 0, progress = ?3`,
				fmt.Sprint(id), w.Now, fmt.Sprintf(`{"day": %d}`, dayNumber(due))); err != nil {
				return err
			}
		}
		return w.Audit("flow", "changed", name, map[string]any{"is_active": true, "version": f.number})
	})
	e.flows.Store(nil)
	return err
}

// RemoveFlow removes a flow the company made, its versions and its runs: what waits on it
// stops, and an approval it asked is withdrawn. A ready-made flow is switched off, never
// removed. For an Admin.
func (e *Engine) RemoveFlow(ctx context.Context, v *Viewer, id int64) error {
	if v == nil || !v.Admin {
		return Refuse(403, "Only an Admin removes flows.")
	}
	err := e.Write(ctx, v, func(w *Work) error {
		var name string
		var template sql.NullString
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT name, template FROM flow WHERE id = ?`, id).Scan(&name, &template); err != nil {
			return CmpErr(Ignore(err, sql.ErrNoRows), Refuse(404, "There's no such flow."))
		}
		if template.Valid {
			return Refuse(400, "A ready-made flow can't be removed. Switch it off instead.")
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
		return w.Audit("flow", "removed", name, nil)
	})
	e.flows.Store(nil)
	return err
}

// version reads one version of a flow (its newest when number is 0) and checks it.
func (e *Engine) version(ctx context.Context, q Queryer, c *Catalog, id int64, number int) (*flow, []FieldError, error) {
	var spec FlowSpec
	var detail, steps, by string
	var object sql.NullString
	var vid int64
	err := q.QueryRowContext(ctx, `SELECT v.id, v.number, f.name, o.name, v.trigger_kind, v.trigger_detail, v.criteria, v.steps, v.runs, v.stop_when, v.run_by FROM flow f JOIN flow_version v ON v.flow_id = f.id
		LEFT JOIN _object o ON o.id = f.object_id WHERE f.id = ? AND (v.number = ? OR ? = 0) ORDER BY v.number DESC LIMIT 1`, id, number, number).
		Scan(&vid, &number, &spec.Name, &object, &spec.Trigger, &detail, &spec.Criteria, &steps, &spec.Runs, &spec.Stop, &by)
	if err == sql.ErrNoRows {
		return nil, nil, Refuse(404, "That flow has no such version.")
	} else if err != nil {
		return nil, nil, err
	}
	spec.Object = object.String
	if err := errors.Join(decode(detail, &spec.Detail), decode(steps, &spec.Steps), decode(by, &spec.RunBy)); err != nil {
		return nil, nil, err
	}
	f, problems := e.Compile(ctx, q, c, spec)
	f.id, f.version, f.number = id, vid, number
	return f, problems, nil
}

// flowSet is the live versions of the flows switched on, by the object whose writes (on), or
// whose activities (heard), start them, and those an app's own trigger starts (called), as the catalog
// they were read against has them.
type flowSet struct {
	c      *Catalog
	on     map[string][]*flow
	heard  map[string][]*flow
	called map[string][]*flow
}

// live is the flows switched on, read again once a flow is switched or the catalog changes.
func (e *Engine) live(ctx context.Context) (*flowSet, error) {
	c := e.Catalog()
	if set := e.flows.Load(); set != nil && set.c == c {
		return set, nil
	}
	set := &flowSet{c: c, on: map[string][]*flow{}, heard: map[string][]*flow{}, called: map[string][]*flow{}}
	var ids []int64
	err := Each(ctx, e.db, `SELECT f.id FROM flow f JOIN flow_version v ON v.id = f.version_id WHERE f.is_active = 1
		AND v.trigger_kind NOT IN ('date_near', 'time_of_day', 'form', 'by_hand') ORDER BY f.id`, nil, func(rows *sql.Rows) error {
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
		// A flow its catalog no longer fits starts nothing; its page says why.
		_, own := e.flowTriggers[f.trigger]
		switch {
		case len(problems) > 0:
		case f.trigger == "activity":
			set.heard[f.object.Name] = append(set.heard[f.object.Name], f)
		case own:
			set.called[f.trigger] = append(set.called[f.trigger], f)
		default:
			set.on[f.object.Name] = append(set.on[f.object.Name], f)
		}
	}
	e.flows.Store(set)
	return set, nil
}
