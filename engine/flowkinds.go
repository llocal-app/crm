package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/llocal-app/crm/formula"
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
	Vouch func(ctx context.Context, q queryer, own any) error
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

var activities = []string{"email_in", "email_out", "call", "meeting", "note", "chat_in", "chat_out"}

func (e *Engine) triggers() []string { return append(slices.Clone(triggers), e.triggerNames...) }

// owned reads each step's own fields, and the trigger's, as their kinds hold them.
func (e *Engine) owned(spec *FlowSpec) (err error) {
	if spec.Detail.Own, err = ownOf(spec.Detail.Own, e.flowTriggers[spec.Trigger].Own); err != nil {
		return refuse(400, "This start can't be read: %s.", err)
	}
	for i, s := range spec.Steps {
		if kind := e.stepKinds.of[s.Do]; kind != nil {
			if spec.Steps[i].Own, err = ownOf(s.Own, kind.Own); err != nil {
				return refuse(400, "Step %d can't be read: %s.", i+1, err)
			}
		}
	}
	return nil
}

// Checking is a flow being checked, a step at a time.
type Checking struct {
	ctx      context.Context
	e        *Engine
	q        queryer
	c        *Catalog
	f        *flow
	st       *step
	i        int
	asItIs   bool
	problems []FieldError
}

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
		k.bad(where, refuse(400, "A flow about no record has no fields to read."))
		return nil
	}
	parsed, err := Parse(source, formulas{c: k.c}, Place{Object: k.f.object.Name, Gives: gives, Before: before, User: before})
	if err != nil {
		k.bad(where, err)
	}
	return parsed
}

// Bad says what is wrong with the step, at one of its fields or, with "", as a whole.
func (k *Checking) Bad(field string, err error) {
	at := fmt.Sprintf("steps.%d", k.i)
	if field != "" {
		at += "." + field
	}
	k.bad(at, err)
}

// Parse reads a formula a step holds.
func (k *Checking) Parse(field, source string, gives formula.Type) *Formula {
	return k.parse(fmt.Sprintf("steps.%d.%s", k.i, field), source, gives, false)
}

// Message reads a message's merge fields.
func (k *Checking) Message(field, text string) []part {
	parts, err := k.e.merge(k.c, k.f.object, text)
	if err != nil {
		k.Bad(field, err)
	}
	return parts
}

// About says the flow is about a record, which this step acts on.
func (k *Checking) About() bool {
	if k.f.object == nil {
		k.Bad("do", refuse(400, "This step acts on a record, and the flow is about none."))
	}
	return k.f.object != nil
}

// Exists says a row the step names is there.
func (k *Checking) Exists(query string, args ...any) bool {
	return k.e.exists(k.ctx, k.q, query, args...) == nil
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
		k.Bad("", refuse(400, "Say whom: one person, the record's owner, or a team."))
		return
	}
	k.People()
}

// People checks that whoever the step names is here.
func (k *Checking) People() {
	s := k.st
	if s.Manager && k.f.object == nil {
		k.Bad("", refuse(400, "This step acts on a record, and the flow is about none."))
	}
	if s.User != 0 && !k.Exists(`SELECT 1 FROM _user WHERE id = ? AND gone_at IS NULL`, s.User) {
		k.Bad("user", refuse(400, "That person is not in the CRM."))
	}
	for _, team := range []int64{s.Team, s.Round} {
		if team != 0 && !k.Exists(`SELECT 1 FROM _group WHERE id = ? AND gone_at IS NULL`, team) {
			k.Bad("team", refuse(400, "That team is not in the CRM."))
		}
	}
}

// Doing is a step being done for a record, or in a dry run only said.
type Doing struct {
	*exec
	ctx context.Context
	w   *work // nil in a dry run, which reads the file as it is
	q   queryer
	st  step
	i   int
	row map[string]any
	out outcome
}

func (d *Doing) Say(would, did string) {
	if d.out.d.Did = did; d.dry {
		d.out.d.Did = would
	}
}

func (d *Doing) Make(object string, values map[string]any) (err error) {
	if !d.dry {
		d.out.d.Record, err = d.e.Create(d.ctx, d.v, object, values)
		d.out.d.Object = object
	}
	return err
}

func (d *Doing) Render(parts []part) (string, error) { return d.render(d.ctx, d.q, parts, d.row) }

func (d *Doing) Eval(f *Formula) (any, error) { return d.eval(d.ctx, d.q, f, d.row) }

func (d *Doing) Name(query string, id int64) string {
	var name string
	d.q.QueryRowContext(d.ctx, query, id).Scan(&name)
	return name
}

func (d *Doing) User(id int64) string { return d.Name(`SELECT name FROM _user WHERE id = ?`, id) }

func (d *Doing) Team(id int64) string { return d.Name(`SELECT name FROM _group WHERE id = ?`, id) }

func (d *Doing) object() *Object { return d.r.f.object }

func (d *Doing) label() string { return strings.ToLower(d.r.f.object.Label) }
