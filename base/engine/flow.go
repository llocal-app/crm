package engine

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/llocal-app/crm/base/days"
	"github.com/llocal-app/crm/base/formula"
	"github.com/llocal-app/crm/base/i18n"
)

type FlowSpec struct {
	ID       int64    `json:"id,omitempty"`
	Name     string   `json:"name"`
	Object   string   `json:"object,omitempty"`
	Trigger  string   `json:"trigger"`
	Detail   Detail   `json:"trigger_detail"`
	Criteria string   `json:"criteria"`
	Steps    []Step   `json:"steps"`
	Runs     string   `json:"runs,omitempty"`
	Stop     string   `json:"stop_when,omitempty"`
	RunBy    []string `json:"run_by,omitempty"`
	Within   []int64  `json:"within,omitempty"`
	Ready    string   `json:"ready,omitempty"` // the ready-made one it starts as, which its place then has
	Terms
	brought bool // from a file: kept with what is wrong with it, for whoever brought it to put right
}

type Terms struct {
	Match    []Filter `json:"match,omitempty"`
	StopAt   []Filter `json:"stop_match,omitempty"`
	AsPerson bool     `json:"as_person,omitempty"`
	Roles    []string `json:"roles,omitempty"`
	Holds    []int64  `json:"holds,omitempty"` // what a flow kept to a place is let hold there, by the app's own names for it
	Alone    bool     `json:"alone,omitempty"`
	About    string   `json:"about,omitempty"`
	RunTeams []int64  `json:"run_by_teams,omitempty"`
}

type Detail struct {
	Field   string   `json:"field,omitempty"`
	Fields  []string `json:"fields,omitempty"`
	From    any      `json:"from,omitempty"`
	Value   any      `json:"value,omitempty"`
	Days    int      `json:"days,omitempty"`
	Hour    int      `json:"hour,omitempty"`
	Minute  int      `json:"minute,omitempty"`
	Cron    string   `json:"cron,omitempty"`
	Since   bool     `json:"since,omitempty"`
	Inputs  []Input  `json:"inputs,omitempty"`
	Kinds   []string `json:"kinds,omitempty"`
	Words   []string `json:"words,omitempty"`
	AtLeast int      `json:"at_least,omitempty"`
	Own     any      `json:"-"`
}

type Input struct {
	Name    string   `json:"name"`
	Label   string   `json:"label"`
	Kind    string   `json:"kind"`
	Choices []string `json:"choices,omitempty"`
	Needed  bool     `json:"needed,omitempty"`
}

type Step struct {
	Do      string         `json:"do"`
	Off     bool           `json:"off,omitempty"` // passed over, as until an Admin allows it
	If      string         `json:"if,omitempty"`
	Match   []Filter       `json:"match,omitempty"`
	On      string         `json:"on,omitempty"`
	Ways    []Way          `json:"ways,omitempty"`
	Steps   []Step         `json:"steps,omitempty"`
	Over    string         `json:"over,omitempty"`
	Object  string         `json:"object,omitempty"`
	Where   []Filter       `json:"where,omitempty"`
	Sort    string         `json:"sort,omitempty"`
	Most    int            `json:"most,omitempty"`
	Values  map[string]any `json:"values,omitempty"`
	Name    string         `json:"name,omitempty"`
	User    int64          `json:"user,omitempty"`
	Users   []int64        `json:"users,omitempty"`
	Owner   bool           `json:"owner,omitempty"`
	Manager bool           `json:"manager,omitempty"`
	Person  bool           `json:"person,omitempty"`
	Field   string         `json:"field,omitempty"`
	Team    int64          `json:"team,omitempty"`
	Role    string         `json:"role,omitempty"`
	Round   int64          `json:"round,omitempty"`
	Here    bool           `json:"here,omitempty"` // the people of the place its record is of
	How     string         `json:"how,omitempty"`
	Address string         `json:"address,omitempty"`
	Subject string         `json:"subject,omitempty"`
	List    bool           `json:"list,omitempty"` // a mail lists what was looked up
	Message string         `json:"message,omitempty"`
	Days    float64        `json:"days,omitempty"`
	Hours   float64        `json:"hours,omitempty"`
	Until   string         `json:"until,omitempty"`
	Holds   string         `json:"holds,omitempty"`
	Open    bool           `json:"open_hours,omitempty"`
	Webhook int64          `json:"webhook,omitempty"`
	Method  string         `json:"method,omitempty"`
	Path    string         `json:"path,omitempty"`
	Answer  bool           `json:"answer,omitempty"`
	Own     any            `json:"-"`
}

type Way struct {
	If    string   `json:"if,omitempty"`
	Match []Filter `json:"match,omitempty"`
	Steps []Step   `json:"steps"`
}

type flow struct {
	id, version int64
	maker       int64
	number      int
	name        string
	object      *Object
	trigger     string
	detail      Detail
	from, to    []any
	times       days.Times
	criteria    *Formula
	stop        *Formula
	says        []*regexp.Regexp
	steps       []step
	spec        FlowSpec
}

type step struct {
	Step
	about     *Object
	up, after int
	each      int
	ways      []way
	cond      *Formula
	values    map[string]any
	until     *Formula
	holds     *Formula
	message   []MergePart
	subject   []MergePart
	address   []MergePart
	path      []MergePart
}

type way struct {
	cond  *Formula
	match []Filter
	first int
}

const (
	stepsMost  = 50
	clockLeast = 5
)

func changes(trigger string) bool {
	return trigger == "changed" || trigger == "made_or_changed" || trigger == "field_becomes"
}

func clocked(trigger string) bool { return trigger == "date_near" || trigger == "time_of_day" }

func aboutNone(trigger string) bool {
	return trigger == "time_of_day" || trigger == "called" || trigger == setUp
}

func (e *Engine) Compile(ctx context.Context, q Queryer, c *Catalog, spec FlowSpec) (*flow, []FieldError) {
	f := &flow{name: strings.TrimSpace(spec.Name), trigger: spec.Trigger, detail: spec.Detail, spec: spec}
	k := &Checking{Ctx: ctx, e: e, Q: q, c: c, f: f, each: -1}
	bad := k.bad
	if f.name == "" || len(f.name) > 120 {
		bad("name", Refusing(400, i18n.T("flow.name", "A flow needs a name, of 120 characters at most.")))
	}
	if !slices.Contains(e.triggers(), spec.Trigger) {
		bad("trigger", Refusing(400, i18n.T("flow.when", "When is one of: {kinds}.", "kinds", strings.Join(e.triggers(), ", "))))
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
			err = Refusing(400, i18n.T("flow.not_about", "{plural} are not records a flow can be about.", "plural", o.Plural))
		}
		if err != nil {
			bad("object", err)
			return f, k.problems
		}
		f.object = o
	} else if !aboutNone(spec.Trigger) {
		bad("object", Refusing(400, i18n.T("flow.about_what", "Say what kind of record the flow is about.")))
		return f, k.problems
	}
	k.on = f.object
	who, err := e.actor(ctx, q, spec, nil)
	if err != nil {
		bad("roles", err)
		return f, k.problems
	}
	k.facts = &facts{e: e, c: c, ctx: ctx, q: q, f: f, sample: true, on: f.object, who: (&exec{V: who}).who()}
	k.terms()
	k.trigger()
	_, own := e.flowTriggers[spec.Trigger]
	k.asItIs = own || !slices.Contains([]string{"made", "changed", "made_or_changed", "field_becomes", "assigned", "deleted", "restored", "any_change"}, spec.Trigger)
	f.criteria = k.parse("criteria", spec.Criteria, formula.Checkbox, !k.asItIs)
	k.matching("match", spec.Match)
	f.stop = k.parse("stop_when", spec.Stop, formula.Checkbox, false)
	k.matching("stop_match", spec.StopAt)
	if k.tree(spec.Steps, -1); len(f.steps) == 0 || len(f.steps) > stepsMost {
		bad("steps", Refusing(400, i18n.T("flow.steps_most", "A flow has from 1 to 50 steps.")))
	}
	return f, k.problems
}

func (k *Checking) terms() {
	spec, c, about := k.f.spec, k.c, k.f.object
	if !slices.Contains([]string{"", "each", "once", "day", "week"}, spec.Runs) {
		k.bad("runs", Refusing(400, i18n.T("flow.runs_are", "It runs each time, once, or at most once a day or a week for a record.")))
	} else if spec.Runs != "" && spec.Runs != "each" && about == nil {
		k.bad("runs", Refusing(400, i18n.T("flow.runs_no_record", "A flow about no record runs once a day already.")))
	}
	for _, role := range spec.RunBy {
		if about == nil || !slices.Contains(c.roles, role) {
			k.bad("run_by", Refusing(400, i18n.T("flow.run_by", "Only a flow about records is run by hand, by {app}’s roles.")))
			break
		}
	}
	for _, team := range spec.RunTeams {
		if about == nil || !k.Exists(`SELECT 1 FROM _group WHERE id = ? AND gone_at IS NULL`, team) {
			k.bad("run_by_teams", Refusing(400, i18n.T("flow.team_gone", "That team is not in {app}.")))
			break
		}
	}
	if len(spec.About) > 1000 {
		k.bad("about", Refusing(400, i18n.T("flow.about_long", "Say what it is for in 1,000 characters at most.")))
	}
	if f := k.f; f.kept() && len(spec.Roles) > 0 {
		k.bad("roles", Refusing(400, i18n.T("flow.kept_roles", "A flow kept to a place holds what it is given there, not {app}'s roles.")))
	}
	for _, role := range spec.Roles {
		if role != "admin" && !slices.Contains(c.roles, role) {
			k.bad("roles", Refusing(400, i18n.T("flow.no_role", "{role} is not one of {app}'s roles.", "role", role)))
		}
	}
	if spec.AsPerson && (clocked(spec.Trigger) || spec.Trigger == "called") {
		k.bad("as_person", Refusing(400, i18n.T("flow.no_person", "Nobody sets this off, so it can’t act as them: give it roles of its own.")))
	}
}

func (k *Checking) trigger() {
	e, f, d, bad := k.e, k.f, k.f.detail, k.bad
	switch f.trigger {
	case "changed":
		for _, name := range d.Fields {
			k.field("trigger_detail.fields", name)
		}
	case "field_becomes":
		if fl := k.field("trigger_detail.field", d.Field); fl != nil {
			f.from, f.to = k.oneOf("trigger_detail.from", fl, d.From), k.oneOf("trigger_detail.value", fl, d.Value)
		}
	case "assigned":
		if fl := k.field("trigger_detail.field", ownerOr(d.Field)); fl != nil && !fl.holdsPeople() {
			bad("trigger_detail.field", Refusing(400, i18n.T("flow.not_person", "{field} holds nobody it could be given to.", "field", fl.Label)))
		}
	case "date_near":
		if fl := k.field("trigger_detail.field", d.Field); fl != nil && fl.As() != "date" && fl.As() != "datetime" {
			bad("trigger_detail.field", Refusing(400, i18n.T("flow.no_date", "{plural} have no date called {name}.", "plural", f.object.Plural, "name", d.Field)))
		}
		if d.Days < -365 || d.Days > 365 {
			bad("trigger_detail.days", Refusing(400, i18n.T("flow.days", "Days are from -365 to 365: 7 is a week before the date, -2 two days after it.")))
		}
		k.hour()
	case "time_of_day":
		k.hour()
		if d.Since && f.object == nil {
			bad("trigger_detail.since", Refusing(400, i18n.T("flow.since_what", "Say which records: only those changed since are taken.")))
		}
	case setUp:
		k.settles()
	case "called":
		if f.object != nil && len(f.spec.Match) == 0 && f.spec.Criteria == "" {
			bad("match", Refusing(400, i18n.T("flow.called_which", "Say which {plural, lower} a call is about.", "plural", f.object.Plural)))
		}
	case "by_hand":
		k.inputs(d.Inputs)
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
		if own := e.flowTriggers[f.trigger]; own.Check != nil {
			own.Check(k)
		}
	}
}

func (f *Field) holdsPeople() bool {
	to := cmp.Or(f.Target, f.Of)
	return to != nil && to.Name == "user"
}

func ownerOr(field string) string {
	if field == "" {
		return "owner_id"
	}
	return field
}

func (k *Checking) field(at, name string) *Field {
	if name == "" {
		k.bad(at, Refusing(400, i18n.T("query.name_field", "Name a field.")))
		return nil
	}
	fl := k.f.object.byName[name]
	if fl == nil || fl.Column == "" {
		k.bad(at, Refusing(400, i18n.T("field.none", "{plural} have no field called {name}.", "plural", k.f.object.Plural, "name", name)))
		return nil
	}
	return fl
}

func (k *Checking) oneOf(at string, fl *Field, value any) (all []any) {
	list, many := value.([]any)
	if !many && value != nil && value != "" {
		list = []any{value}
	}
	if fl.Of != nil {
		fl = &Field{Type: "lookup", Label: fl.Label, Target: fl.Of}
	}
	for _, one := range list {
		v, err := k.c.Value(fl, one, false)
		if err != nil {
			k.bad(at, err)
		}
		all = append(all, v)
	}
	return all
}

func (k *Checking) hour() {
	d, line := k.f.detail, k.f.detail.Cron
	if d.Hour < 0 || d.Hour > 23 || d.Minute < 0 || d.Minute > 59 {
		k.bad("trigger_detail.hour", Refusing(400, i18n.T("flow.time_of_day", "A time of day is an hour from 0 to 23 and a minute from 0 to 59, in the company's time zone.")))
		return
	}
	if line == "" {
		line = fmt.Sprintf("%d %d * * *", d.Minute, d.Hour)
	}
	var read bool
	if k.f.times, read = days.ReadTimes(line); !read {
		k.bad("trigger_detail.cron", Refusing(400, i18n.T("flow.cron", "“{line}” names no time. A cron line is a minute, an hour, a day, a month and a weekday, like {example}.", "line", line, "example", "30 9 * * 1-5")))
	} else if k.e.flowPlaces != nil && k.f.times.Every() < clockLeast {
		k.bad("trigger_detail.cron", Refusing(400, i18n.T("flow.too_often", "A flow runs every {n} minutes at most.", "n", clockLeast)))
	}
}

var inputName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

func (k *Checking) inputs(all []Input) {
	seen := map[string]bool{}
	for i, in := range all {
		at := fmt.Sprintf("trigger_detail.inputs.%d", i)
		if !inputName.MatchString(in.Name) || seen[in.Name] {
			k.bad(at, Refusing(400, i18n.T("flow.input_name", "Each thing asked for has a name of its own, of small letters, figures and _.")))
		}
		if strings.TrimSpace(in.Label) == "" || !slices.Contains([]string{"text", "number", "date", "yes", "choice"}, in.Kind) || in.Kind == "choice" && len(in.Choices) == 0 {
			k.bad(at, Refusing(400, i18n.T("flow.input_kind", "Say what is asked, and whether it is text, a number, a date, a yes or a choice.")))
		}
		seen[in.Name] = true
	}
	if len(all) > 20 {
		k.bad("trigger_detail.inputs", Refusing(400, i18n.T("flow.inputs_most", "Ask for 20 things at most.")))
	}
}

func (k *Checking) tree(list []Step, up int) int {
	first, before := len(k.f.steps), -1
	for n, s := range list {
		i := len(k.f.steps)
		if before >= 0 {
			k.f.steps[before].after = i
		}
		before = i
		k.f.steps = append(k.f.steps, step{Step: s, about: k.on, up: up, after: -1, each: k.each, values: map[string]any{}})
		k.step(i, list[:n])
	}
	return first
}

func (k *Checking) step(i int, beside []Step) {
	k.i, k.st = i, &k.f.steps[i]
	s := k.st.Step
	k.st.cond = k.Parse("if", s.If, formula.Checkbox)
	k.matching(fmt.Sprintf("steps.%d.match", i), s.Match)
	switch s.On {
	case "", "approved", "rejected":
	case "yes", "no":
		if !slices.ContainsFunc(beside, func(x Step) bool { return x.Do == "branch" }) {
			k.Bad("on", Refusing(400, i18n.T("flow.on_branch", "A step runs on one side of an If that comes before it.")))
		}
	default:
		k.Bad("on", Refusing(400, i18n.T("flow.on_answer", "A step runs on approved or rejected, after an Ask.")))
	}
	kind := k.e.stepKinds.of[s.Do]
	if kind == nil {
		k.Bad("do", Refusing(400, i18n.T("flow.step_kinds", "A step does one of: {kinds}.", "kinds", strings.Join(k.e.stepKinds.names, ", "))))
		return
	}
	if kind.Inside == nil && s.Off {
		return
	}
	kind.Check(k)
	if kind.Inside != nil {
		kind.Inside(k)
	} else if len(s.Steps) > 0 || len(s.Ways) > 0 {
		k.Bad("do", Refusing(400, i18n.T("flow.holds_none", "Only an If and a For each hold steps.")))
	}
	if kind.Leaves != nil {
		kind.Leaves(k.facts, s)
	}
	if kind.Makes != "" {
		k.facts.made = k.c.ByName[kind.Makes]
	}
}

func (f *flow) next(i int) int {
	st := f.steps[i]
	switch {
	case st.after >= 0:
		return st.after
	case st.up < 0:
		return len(f.steps)
	case f.steps[st.up].Do == "each":
		return st.up
	}
	return f.next(st.up)
}

func saying(w string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{N}_])` + strings.Join(strings.Fields(regexp.QuoteMeta(w)), `\s+`) + `(?:$|[^\p{L}\p{N}_])`)
}
