package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/llocal-app/crm/base/formula"
	"github.com/llocal-app/crm/base/i18n"
)

type StepKind struct {
	Own     func() any
	Names   map[string]string
	Check   func(*Checking)
	Vouch   func(ctx context.Context, q Queryer, own any) error
	Outside func(Step) func(*Doing) (string, error)
	Do      func(*Doing) error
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

type Trigger struct {
	Own   func() any
	Check func(*Checking)
}

func (e *Engine) Trigger(name string, t Trigger) {
	e.flowTriggers[name] = t
	e.triggerNames = append(e.triggerNames, name)
}

var triggers = []string{"made", "changed", "made_or_changed", "field_becomes", "date_near", "time_of_day", "activity", "by_hand", "deleted", "restored", "any_change"}

func (e *Engine) triggers() []string { return append(slices.Clone(triggers), e.triggerNames...) }

func (e *Engine) owned(spec *FlowSpec) (err error) {
	if spec.Detail.Own, err = ownOf(spec.Detail.Own, e.flowTriggers[spec.Trigger].Own); err != nil {
		return Refusing(400, i18n.T("flow.start_unread", "This start can't be read: {problem}.", "problem", err.Error()))
	}
	for i, s := range spec.Steps {
		if kind := e.stepKinds.of[s.Do]; kind != nil {
			if spec.Steps[i].Own, err = ownOf(s.Own, kind.Own); err != nil {
				return Refusing(400, i18n.T("flow.step_unread", "Step {n} can't be read: {problem}.", "n", i+1, "problem", err.Error()))
			}
		}
	}
	return nil
}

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

func (k *Checking) Step() *Step { return &k.st.Step }

func (k *Checking) Object() *Object { return k.f.object }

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
	if k.f.object == nil {
		k.bad(where, Refusing(400, i18n.T("flow.no_fields", "A flow about no record has no fields to read.")))
		return nil
	}
	parsed, err := k.c.Formula(source, Place{Object: k.f.object.Name, Gives: gives, Before: before, User: before})
	if err != nil {
		k.bad(where, err)
	}
	return parsed
}

func (k *Checking) Bad(field string, err error) {
	if k.st != nil {
		field = strings.TrimSuffix(fmt.Sprintf("steps.%d.%s", k.i, field), ".")
	}
	k.bad(field, err)
}

func (k *Checking) Parse(field, source string, gives formula.Type) *Formula {
	return k.parse(fmt.Sprintf("steps.%d.%s", k.i, field), source, gives, false)
}

func (k *Checking) Message(field, text string) []MergePart {
	parts, err := k.e.MergeParts(k.c, k.f.object, text)
	if err != nil {
		k.Bad(field, err)
	}
	return parts
}

func (k *Checking) Worded() { k.st.message = k.Message("message", k.st.Message) }

func (k *Checking) About() bool {
	if k.f.object == nil {
		k.Bad("do", Refusing(400, i18n.T("flow.step_on_record", "This step acts on a record, and the flow is about none.")))
	}
	return k.f.object != nil
}

func (k *Checking) Exists(query string, args ...any) bool {
	return k.e.Exists(k.Ctx, k.Q, query, args...) == nil
}

func (k *Checking) Whom() {
	s := k.st
	n := 0
	for _, set := range []bool{s.User != 0, s.Owner, s.Manager, s.Team != 0, s.Role != "", s.Round != 0} {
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
	if s.Manager && k.f.object == nil {
		k.Bad("", Refusing(400, i18n.T("flow.step_on_record", "This step acts on a record, and the flow is about none.")))
	}
	if s.User != 0 && !k.Exists(`SELECT 1 FROM _user WHERE id = ? AND gone_at IS NULL`, s.User) {
		k.Bad("user", Refusing(400, i18n.T("flow.person_gone", "That person is not in {app}.")))
	}
	for _, team := range []int64{s.Team, s.Round} {
		if team != 0 && !k.Exists(`SELECT 1 FROM _group WHERE id = ? AND gone_at IS NULL`, team) {
			k.Bad("team", Refusing(400, i18n.T("flow.team_gone", "That team is not in {app}.")))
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

func (d *Doing) Message() (string, error) { return d.Render(d.st.message) }

func (d *Doing) Object() *Object { return d.r.f.object }

func (d *Doing) Label() string { return strings.ToLower(d.r.f.object.Label) }

func (d *Doing) Record() int64 { return d.r.record }

func (d *Doing) Flow() int64 { return d.r.f.id }

func (d *Doing) Ahead() (string, error) {
	if d.ahead == nil {
		return "", nil
	}
	return d.ahead.did, d.ahead.err
}
