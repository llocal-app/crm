package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/llocal-app/crm/base/formula"
)

// StepKind is one thing a step of a flow does.
type StepKind struct {
	// Own is a new value of the struct a step keeps this kind's own fields in; nil for none.
	Own func() any
	// Names are the own fields that name a row of setup, each with its table.
	Names map[string]string
	// Check says what is wrong with a step, and readies it.
	Check func(*Checking)
	// Vouch takes note of what an Admin saving the flow takes on.
	Vouch func(ctx context.Context, q Queryer, own any) error
	// Outside gives what a step does outside the app, ahead of its transaction, or nil for nothing.
	Outside func(Step) func(*Doing) (string, error)
	// Do does the step, or in a dry run only says it.
	Do func(*Doing) error
}

type stepKinds struct {
	names []string
	of    map[string]*StepKind
}

// Step registers a kind of step. One registered again takes the place of the one before, which is
// returned, so a kind can add to another.
func (e *Engine) Step(name string, kind StepKind) *StepKind {
	was := e.stepKinds.of[name]
	if was == nil {
		e.stepKinds.names = append(e.stepKinds.names, name)
	}
	e.stepKinds.of[name] = &kind
	return was
}

// Trigger is something of an app's that starts a flow about a record: StartFlows starts them.
type Trigger struct {
	Own   func() any
	Check func(*Checking)
}

func (e *Engine) Trigger(name string, t Trigger) {
	e.flowTriggers[name] = t
	e.triggerNames = append(e.triggerNames, name)
}

var triggers = []string{"made", "changed", "made_or_changed", "field_becomes", "date_near", "time_of_day", "form", "activity", "by_hand", "deleted", "restored", "any_change"}

func (e *Engine) triggers() []string { return append(slices.Clone(triggers), e.triggerNames...) }

// owned reads each step's own fields, and the trigger's, as their kinds hold them.
func (e *Engine) owned(spec *FlowSpec) (err error) {
	if spec.Detail.Own, err = ownOf(spec.Detail.Own, e.flowTriggers[spec.Trigger].Own); err != nil {
		return Refuse(400, "This start can't be read: %s.", err)
	}
	for i, s := range spec.Steps {
		if kind := e.stepKinds.of[s.Do]; kind != nil {
			if spec.Steps[i].Own, err = ownOf(s.Own, kind.Own); err != nil {
				return Refuse(400, "Step %d can't be read: %s.", i+1, err)
			}
		}
	}
	return nil
}

// Checking is a flow being checked, a step at a time.
type Checking struct {
	Ctx      context.Context
	e        *Engine
	Q        Queryer
	c        *Catalog
	f        *flow
	st       *step
	i        int
	asItIs   bool
	problems []FieldError
}

// Step is the step being checked, or with a trigger's own check nil.
func (k *Checking) Step() *Step { return &k.st.Step }

// Object is what the flow is about, or nil.
func (k *Checking) Object() *Object { return k.f.object }

// Start is what the trigger holds of its own.
func (k *Checking) Start() any { return k.f.detail.Own }

func (k *Checking) bad(at string, err error) {
	var wrong *formula.Error
	if errors.As(err, &wrong) && wrong.Pos > 0 {
		at += fmt.Sprint(":", wrong.Pos)
	}
	k.problems = append(k.problems, FieldError{at, err.Error()})
}

func (k *Checking) parse(where, source string, gives formula.Type, before bool) *Formula {
	if source == "" {
		return nil
	}
	if k.f.object == nil {
		k.bad(where, Refuse(400, "A flow about no record has no fields to read."))
		return nil
	}
	parsed, err := k.c.Formula(source, Place{Object: k.f.object.Name, Gives: gives, Before: before, User: before})
	if err != nil {
		k.bad(where, err)
	}
	return parsed
}

// Bad says what is wrong with the step, at one of its fields or, with "", as a whole; or with a
// trigger, at one of the flow's.
func (k *Checking) Bad(field string, err error) {
	if k.st != nil {
		field = strings.TrimSuffix(fmt.Sprintf("steps.%d.%s", k.i, field), ".")
	}
	k.bad(field, err)
}

// Parse reads a formula a step holds.
func (k *Checking) Parse(field, source string, gives formula.Type) *Formula {
	return k.parse(fmt.Sprintf("steps.%d.%s", k.i, field), source, gives, false)
}

// Message reads a message's merge fields.
func (k *Checking) Message(field, text string) []MergePart {
	parts, err := k.e.MergeParts(k.c, k.f.object, text)
	if err != nil {
		k.Bad(field, err)
	}
	return parts
}

// Worded reads the step's own message.
func (k *Checking) Worded() { k.st.message = k.Message("message", k.st.Message) }

// About says the flow is about a record, which this step acts on.
func (k *Checking) About() bool {
	if k.f.object == nil {
		k.Bad("do", Refuse(400, "This step acts on a record, and the flow is about none."))
	}
	return k.f.object != nil
}

// Exists says a row the step names is there.
func (k *Checking) Exists(query string, args ...any) bool {
	return k.e.Exists(k.Ctx, k.Q, query, args...) == nil
}

// Whom checks the one the step is for: exactly one of a person, the record's owner, their
// manager, a team, a role or a team's members in turn.
func (k *Checking) Whom() {
	s := k.st
	n := 0
	for _, set := range []bool{s.User != 0, s.Owner, s.Manager, s.Team != 0, s.Role != "", s.Round != 0} {
		if set {
			n++
		}
	}
	if n != 1 {
		k.Bad("", Refuse(400, "Say whom: one person, the record's owner, or a team."))
		return
	}
	k.People()
}

// People checks that whoever the step names is here.
func (k *Checking) People() {
	s := k.st
	if s.Manager && k.f.object == nil {
		k.Bad("", Refuse(400, "This step acts on a record, and the flow is about none."))
	}
	if s.User != 0 && !k.Exists(`SELECT 1 FROM _user WHERE id = ? AND gone_at IS NULL`, s.User) {
		k.Bad("user", Refuse(400, "That person is not in the CRM."))
	}
	for _, team := range []int64{s.Team, s.Round} {
		if team != 0 && !k.Exists(`SELECT 1 FROM _group WHERE id = ? AND gone_at IS NULL`, team) {
			k.Bad("team", Refuse(400, "That team is not in the CRM."))
		}
	}
}

// Doing is a step being done for a record, or in a dry run only said.
type Doing struct {
	*exec
	Ctx context.Context
	W   *work // nil in a dry run, which reads the file as it is
	Q   Queryer
	st  step
	i   int
	Row map[string]any
	out outcome
}

func (d *Doing) Say(would, did string) {
	if d.out.d.Did = did; d.Dry {
		d.out.d.Did = would
	}
}

func (d *Doing) Make(object string, values map[string]any) (err error) {
	if !d.Dry {
		d.out.d.Record, err = d.e.Create(d.Ctx, d.V, object, values)
		d.out.d.Object = object
	}
	return err
}

func (d *Doing) Render(parts []MergePart) (string, error) { return d.render(d.Ctx, d.Q, parts, d.Row) }

func (d *Doing) Eval(f *Formula) (any, error) { return d.eval(d.Ctx, d.Q, f, d.Row) }

func (d *Doing) Name(query string, id int64) string {
	var name string
	d.Q.QueryRowContext(d.Ctx, query, id).Scan(&name)
	return name
}

func (d *Doing) User(id int64) string { return d.Name(`SELECT name FROM _user WHERE id = ?`, id) }

func (d *Doing) Team(id int64) string { return d.Name(`SELECT name FROM _group WHERE id = ?`, id) }

func (d *Doing) Step() *Step { return &d.st.Step }

// Message is the step's own, with its merge fields filled in.
func (d *Doing) Message() (string, error) { return d.Render(d.st.message) }

func (d *Doing) Object() *Object { return d.r.f.object }

func (d *Doing) Label() string { return strings.ToLower(d.r.f.object.Label) }

func (d *Doing) Record() int64 { return d.r.record }

func (d *Doing) Flow() int64 { return d.r.f.id }

// Ahead is what the step's Outside did, or nothing in a dry run.
func (d *Doing) Ahead() (string, error) {
	if d.ahead == nil {
		return "", nil
	}
	return d.ahead.did, d.ahead.err
}
