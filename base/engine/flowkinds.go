package engine

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/llocal-app/crm/base/formula"
	"github.com/llocal-app/crm/base/i18n"
)

type flowRegistry struct {
	stepKinds      stepKinds
	flowTriggers   map[string]Trigger
	triggerNames   []string
	flowConditions map[string]Condition
	flowFacts      map[string]Fact
	flowsReady     []readyFlow
	flowPlaces     *FlowPlaces
	spelled        map[string]map[string]string
	payloads       []func(*Doing, map[string]any) error
	settles        []string
	valuesNamed    func(d *Doing, o *Object, values map[string]any) (map[string]any, error)
	flowLists      func(d *Doing, l *Letter) error
}

func newFlowRegistry() flowRegistry {
	return flowRegistry{stepKinds: stepKinds{of: map[string]*StepKind{}}, flowTriggers: map[string]Trigger{}, flowConditions: map[string]Condition{}, flowFacts: map[string]Fact{}, spelled: map[string]map[string]string{}}
}

type StepKind struct {
	Own    func() any
	Names  map[string]string
	Check  func(*Checking)
	Inside func(*Checking)
	Leaves func(*facts, Step)
	// Makes is the object of what the step makes, for the steps after it to read.
	Makes   string
	Vouch   func(ctx context.Context, q Queryer, own any) error
	Outside func(Step) func(*Doing) (string, error)
	// Across is the linked app a step acts in, which whoever saves it must be able to open, and Fits asks there, as them, whether
	// it can do what it says: what is wrong, by the step's own names.
	Across func(own any) string
	Fits   func(ctx context.Context, v *Viewer, own any) ([]FieldError, error)
	Do     func(*Doing) error
}

type stepKinds struct {
	names []string
	of    map[string]*StepKind
}

func (e *Engine) Step(name string, kind StepKind) *StepKind {
	was := e.stepKinds.of[name]
	if was == nil {
		e.stepKinds.names = append(e.stepKinds.names, name)
	}
	e.stepKinds.of[name] = &kind
	return was
}

// Trigger is a start of an app's own. One that Changes a record comes with what changed, as {{change.field}} reads it.
type Trigger struct {
	Own     func() any
	Names   map[string]string // as a step's: which of Own's fields are ids, and of which table
	Check   func(*Checking)
	Changes bool
	App     string // the linked app that tells of it
}

func (e *Engine) Trigger(name string, t Trigger) {
	e.flowTriggers[name] = t
	e.triggerNames = append(e.triggerNames, name)
}

var triggers = []string{"made", "changed", "made_or_changed", "field_becomes", "date_near", "time_of_day", "activity", "by_hand", "deleted", "restored", "any_change",
	"assigned", "linked", "unlinked", "called", setUp}

func (e *Engine) triggers() []string { return append(slices.Clone(triggers), e.triggerNames...) }

func eachStep(steps []Step, do func(*Step) error) error {
	for i := range steps {
		if err := do(&steps[i]); err != nil {
			return err
		}
		for w := range steps[i].Ways {
			if err := eachStep(steps[i].Ways[w].Steps, do); err != nil {
				return err
			}
		}
		if err := eachStep(steps[i].Steps, do); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) owned(spec *FlowSpec) (err error) {
	if spec.Detail.Own, err = ownOf(e.flowTriggers[spec.Trigger].Own, spec.Detail.Own); err != nil {
		return Refusing(400, i18n.T("flow.start_unread", "This start can't be read: {problem}.", "problem", err.Error()))
	}
	n := 0
	return eachStep(spec.Steps, func(s *Step) error {
		n++
		if kind := e.stepKinds.of[s.Do]; kind != nil {
			if s.Own, err = ownOf(kind.Own, s.Own); err != nil {
				return Refusing(400, i18n.T("flow.step_unread", "Step {n} can't be read: {problem}.", "n", n, "problem", err.Error()))
			}
		}
		return nil
	})
}

func (e *Engine) vouch(ctx context.Context, q Queryer, spec *FlowSpec) error {
	if err := e.owned(spec); err != nil {
		return err
	}
	return eachStep(spec.Steps, func(s *Step) error {
		if kind := e.stepKinds.of[s.Do]; kind != nil && kind.Vouch != nil {
			return kind.Vouch(ctx, q, s.Own)
		}
		return nil
	})
}

type Checking struct {
	Ctx      context.Context
	e        *Engine
	Q        Queryer
	c        *Catalog
	f        *flow
	st       *step
	i, each  int
	on       *Object
	facts    *facts
	asItIs   bool
	problems []FieldError
}

func (k *Checking) Step() *Step { return &k.st.Step }

func (k *Checking) Object() *Object { return k.on }

// Catalog is what the flow may name, which is less than there is where whoever writes it sees less.
func (k *Checking) Catalog() *Catalog { return k.c }

// Asker is whom what the flow asks is checked as: whoever writes it, where they see less than there is.
func (k *Checking) Asker() *Viewer { return cmp.Or(k.c.by, k.facts.who) }

// Viewer is who the flow reads as, nil where nothing is kept from it.
func (k *Checking) Viewer() *Viewer { return k.facts.who }

// Within are the places its flow is kept to.
func (k *Checking) Within() []int64 { return k.f.spec.Within }

func (k *Checking) In() bool { return k.each >= 0 }

func (k *Checking) Start() any { return k.f.detail.Own }

func (k *Checking) bad(at string, err error) {
	var wrong *formula.Error
	if errors.As(err, &wrong) && wrong.Pos > 0 {
		at += fmt.Sprint(":", wrong.Pos)
	}
	k.problems = append(k.problems, WrongAs(at, err))
}

func (k *Checking) parse(where, source string, gives formula.Type, before bool) *Formula {
	if source == "" {
		return nil
	}
	if k.on == nil {
		k.bad(where, Refusing(400, i18n.T("flow.no_fields", "A flow about no record has no fields to read.")))
		return nil
	}
	parsed, err := k.c.Formula(source, Place{Object: k.on.Name, Gives: gives, Before: before, User: before})
	if err != nil {
		k.bad(where, err)
	}
	return parsed
}

func (k *Checking) at(field string) string {
	return strings.TrimSuffix(fmt.Sprintf("steps.%d.%s", k.i, field), ".")
}

func (k *Checking) Bad(field string, err error) {
	if k.st != nil {
		field = k.at(field)
	}
	k.bad(field, err)
}

func (k *Checking) Parse(field, source string, gives formula.Type) *Formula {
	return k.parse(k.at(field), source, gives, false)
}

func (k *Checking) Message(field, text string) []MergePart { return k.phrase(k.at(field), text) }

func (k *Checking) Worded() { k.st.message = k.Message("message", k.st.Message) }

func (k *Checking) About() bool {
	if k.on == nil {
		k.Bad("do", Refusing(400, i18n.T("flow.step_on_record", "This step acts on a record, and the flow is about none.")))
	}
	return k.on != nil
}

func (e *Engine) Exists(ctx context.Context, q Queryer, query string, args ...any) error {
	var one int
	return q.QueryRowContext(ctx, query, args...).Scan(&one)
}

func (k *Checking) Exists(query string, args ...any) bool {
	return k.e.Exists(k.Ctx, k.Q, query, args...) == nil
}

func (k *Checking) Whom() {
	s := k.st
	n := 0
	for _, set := range []bool{s.User != 0, len(s.Users) > 0, s.Owner, s.Manager, s.Person, s.Field != "", s.Team != 0, s.Role != "", s.Round != 0, s.Here} {
		if set {
			n++
		}
	}
	if n != 1 {
		k.Bad("", Refusing(400, i18n.T("flow.whom", "Say whom: one person, the record's owner, or a team.")))
		return
	}
	k.People()
}

func (k *Checking) People() {
	s := k.st
	if (s.Manager || s.Field != "") && k.on == nil {
		k.Bad("", Refusing(400, i18n.T("flow.step_on_record", "This step acts on a record, and the flow is about none.")))
		return
	}
	for _, user := range append([]int64{s.User}, s.Users...) {
		if user != 0 && !k.Exists(`SELECT 1 FROM _user WHERE id = ? AND gone_at IS NULL`, user) {
			k.Bad("user", Refusing(400, i18n.T("flow.person_gone", "That person is not in {app}.")))
			break
		}
	}
	for _, team := range []int64{s.Team, s.Round} {
		if team != 0 && !k.Exists(`SELECT 1 FROM _group WHERE id = ? AND gone_at IS NULL`, team) {
			k.Bad("team", Refusing(400, i18n.T("flow.team_gone", "That team is not in {app}.")))
		}
	}
	if s.Field != "" {
		if _, f, err := k.e.Select(k.c, k.facts.who, k.on, k.facts.who == nil).path(s.Field); err != nil {
			k.Bad("field", err)
		} else if !f.holdsPeople() {
			k.Bad("field", Refusing(400, i18n.T("flow.not_person", "{field} holds nobody it could be given to.", "field", f.Label)))
		}
	}
}

type Doing struct {
	*exec
	Ctx context.Context
	W   *Work
	Q   Queryer
	st  step
	i   int
	on  *Object
	id  int64
	Row map[string]any
	out outcome
}

func (d *Doing) Say(would, did string) {
	if d.out.d.Did = did; d.Dry {
		d.out.d.Did = would
	}
}

func (d *Doing) Tells(m i18n.Msg) {
	said := m
	said.Args = map[string]any{"dry": map[bool]string{true: "yes", false: "no"}[d.Dry]}
	maps.Copy(said.Args, m.Args)
	d.out.d.Did, d.out.d.Said = said.String(), &said
}

var errTried = errors.New("a trial is taken back")

// Make makes a record. A trial takes it back, and says what refused it.
func (d *Doing) Make(object string, values map[string]any) (err error) {
	if d.Dry {
		err = d.e.Write(d.Ctx, d.V, func(w *Work) error {
			_, err := w.Create(object, values)
			return CmpErr(err, errTried)
		})
		if err == errTried {
			return nil
		}
		return err
	}
	d.out.d.Record, err = d.e.Create(d.Ctx, d.V, object, values)
	d.out.d.Object = object
	d.r.makes(object, d.out.d.Record)
	return err
}

func (d *Doing) Change(values map[string]any) error {
	if d.Dry {
		return nil
	}
	return d.e.Update(d.Ctx, d.V, d.on.Name, d.id, values, nil)
}

func (d *Doing) Render(parts []MergePart) (string, error) {
	var key strings.Builder
	for _, p := range parts {
		key.WriteString(p.Text + p.Raw + "\x00")
	}
	said, err := d.worded("text "+key.String(), func(d *Doing) (any, error) { return d.fill(d.facts(), parts) })
	text, _ := said.(string)
	return text, err
}

func (d *Doing) Eval(f *Formula) (any, error) { return d.eval(d.facts(), f) }

func (d *Doing) Name(query string, id int64) string {
	var name string
	d.Q.QueryRowContext(d.Ctx, query, id).Scan(&name)
	return name
}

func (d *Doing) User(id int64) string { return d.Name(`SELECT name FROM _user WHERE id = ?`, id) }

func (d *Doing) Team(id int64) string { return d.Name(`SELECT name FROM _group WHERE id = ?`, id) }

func (d *Doing) Step() *Step { return &d.st.Step }

func (d *Doing) Message() (string, error) { return d.Render(d.st.message) }

func (d *Doing) Object() *Object { return d.on }

func (d *Doing) Label() string { return strings.ToLower(d.on.Label) }

func (d *Doing) Record() int64 { return d.id }

func (d *Doing) Flow() int64 { return d.r.f.id }

func (d *Doing) Person() int64 { return d.r.starter }

// Reads is who the flow reads as, nil where nothing is kept from it.
func (d *Doing) Reads() *Viewer { return d.who() }

// Cause is what set the flow off, by the names StartFlows was given.
func (d *Doing) Cause(name string) any { return d.facts().cause(name) }

// Idle says the step did nothing that counts.
func (d *Doing) Idle() { d.out.idle = true }

// Within are the places its flow is kept to.
func (d *Doing) Within() []int64 { return d.r.f.spec.Within }

// Naming lets the values a step gives name records instead of numbering them: name gives them back with their ids.
func (e *Engine) Naming(name func(d *Doing, o *Object, values map[string]any) (map[string]any, error)) {
	e.valuesNamed = name
}

// FlowsList lays what a flow looked up into a letter of its Mail step, as whoever it goes to may read it.
func (e *Engine) FlowsList(lay func(d *Doing, l *Letter) error) { e.flowLists = lay }

// Found is what a step before looked up, and how many there are in all.
func (d *Doing) Found() (ids []int64, all int) { return d.r.found(), d.r.foundAll() }

// Sets checks the values a step of an app's own gives a record, which may be none.
func (k *Checking) Sets(o *Object) {
	if len(k.st.Values) > 0 {
		checkValues(k, o)
	}
}

// Sets are those values, as this step reads them.
func (d *Doing) Sets(o *Object) (map[string]any, error) {
	values, _, err := d.values(o)
	return values, err
}

// Source is what the records a step says are, once they are checked.
func (k *Checking) Source() *Object { return k.source() }

func (d *Doing) Gather() (o *Object, ids []int64, err error) {
	o, ids, _, err = d.gather(foundMost)
	return o, ids, err
}

// Made keeps a record a step made some other way than Make, for the steps after it.
func (d *Doing) Made(object string, id int64) {
	d.out.d.Object, d.out.d.Record = object, id
	d.r.makes(object, id)
}

func (d *Doing) once() string {
	if l := d.r.kept.Each; l != nil && d.st.each >= 0 {
		return fmt.Sprintf("%d:%d:%d", d.r.id, d.i, d.id)
	}
	return fmt.Sprintf("%d:%d", d.r.id, d.i)
}

func (d *Doing) Ahead() (string, error) {
	if d.ahead == nil {
		return "", nil
	}
	return d.ahead.did, d.ahead.err
}
