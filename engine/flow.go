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
// it says any of, and how many such in how many days on the account; response_time the
// promise (none: any) and whether its warning, not its breach.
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
	Metric  string   `json:"metric,omitempty"`
	Warning bool     `json:"warning,omitempty"`
}

// Step is one thing a flow does. Do says which: set, create, task, mail, tell, assign, skills,
// wait, ask, call, enrol, branch. If is a condition on the record as it is when the step's turn
// comes, and a branch's own test; On (approved or rejected) runs it only after that answer to
// the run's last ask, and (yes or no) only on that side of the last branch. A value that starts with
// = is a formula on the record. A message may hold merge fields: {{Name}}, {{Account.Name}}.
type Step struct {
	Do           string         `json:"do"`
	If           string         `json:"if,omitempty"`
	On           string         `json:"on,omitempty"`
	Object       string         `json:"object,omitempty"`        // create: what to make
	Values       map[string]any `json:"values,omitempty"`        // set, create
	Template     int64          `json:"template,omitempty"`      // mail
	Merges       []string       `json:"merges,omitempty"`        // mail, set by the CRM: the template's merge fields when an Admin last saved the flow, which merges as its Admin; one a maker who isn't an Admin adds since is left out
	To           string         `json:"to,omitempty"`            // mail: a formula giving the address; the record's Email when left out
	User         int64          `json:"user,omitempty"`          // tell, assign, ask: a person
	Owner        bool           `json:"owner,omitempty"`         // tell, ask, task: the record's owner
	Manager      bool           `json:"manager,omitempty"`       // task, tell, ask: a Manager who shares a team with the record's owner
	Team         int64          `json:"team,omitempty"`          // tell, assign, ask: a team
	Role         string         `json:"role,omitempty"`          // tell: everyone who holds the role
	Round        int64          `json:"round,omitempty"`         // assign, task: a team's members in turn, skipping who is away
	How          string         `json:"how,omitempty"`           // assign in a team, a case: in turn ("" or turn) or to whoever has fewest open
	Skills       []int64        `json:"skills,omitempty"`        // skills: what the case needs of whoever takes it
	Message      string         `json:"message,omitempty"`       // tell; ask: what is asked; task: its subject
	Days         float64        `json:"days,omitempty"`          // wait (with holds: at most); task: due this many days after it is made
	Hours        float64        `json:"hours,omitempty"`         // wait (with holds: at most)
	Until        string         `json:"until,omitempty"`         // wait: a formula giving a date or a time
	Holds        string         `json:"holds,omitempty"`         // wait: until this condition holds of the record, Days or Hours at most
	Open         bool           `json:"open_hours,omitempty"`    // wait: Days and Hours count only business hours, the case's or the company's
	Webhook      int64          `json:"webhook,omitempty"`       // call
	Slack        string         `json:"slack,omitempty"`         // tell: a Slack channel's id, which gets the message as a card
	SlackName    string         `json:"slack_name,omitempty"`    // tell: the channel's name as it was picked, which the alert log says even once Slack hides the channel from the app
	SlackPrivate bool           `json:"slack_private,omitempty"` // tell: it was a private channel when picked: Slack not finding it means the app isn't in it
	Teams        int64          `json:"teams,omitempty"`         // tell: a Teams channel, by its row in Setup's Connections
	InSlack      bool           `json:"in_slack,omitempty"`      // tell: the people named are told in Slack too, found there by their email
	OncePer      string         `json:"once_per,omitempty"`      // tell: Slack is told of one record at most once an hour, a day or a week
	Sequence     int64          `json:"sequence,omitempty"`      // enrol: the lead or contact, from its owner's mailbox
}

var triggers = []string{"made", "changed", "made_or_changed", "field_becomes", "date_near", "time_of_day", "form", "mail_on_case", "activity", "response_time", "by_hand", "deleted", "restored", "any_change"}

// activities are the kinds of activity a flow may start on: mail in and out, a call, a meeting, a note.
var activities = []string{"email_in", "email_out", "call", "meeting", "note", "chat_in", "chat_out"}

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
	cond     *Formula
	values   map[string]any // literals as given, or *Formula
	to       *Formula
	until    *Formula
	holds    *Formula
	message  []part
	subject  []part // mail: the template's
	body     []part
	template string
}

// part is a piece of a message: text, or a merge field's formula; field when that is one of
// the record's own fields, said as a person reads it.
type part struct {
	text  string
	f     *Formula
	field *Field
	raw   string // a merge field as it was written: {{Lead.FirstName}}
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
func (e *Engine) compile(ctx context.Context, q queryer, c *Catalog, spec FlowSpec) (*flow, []FieldError) {
	var problems []FieldError
	bad := func(at string, err error) {
		var wrong *formula.Error
		if errors.As(err, &wrong) && wrong.Pos > 0 {
			at += fmt.Sprint(":", wrong.Pos)
		}
		problems = append(problems, FieldError{at, err.Error()})
	}
	f := &flow{name: strings.TrimSpace(spec.Name), trigger: spec.Trigger, detail: spec.Detail, spec: spec}
	if f.name == "" || len(f.name) > 120 {
		bad("name", refuse(400, "A flow needs a name, of 120 characters at most."))
	}
	if !slices.Contains(triggers, spec.Trigger) {
		bad("trigger", refuse(400, "When is one of: %s.", strings.Join(triggers, ", ")))
		return f, problems
	}
	if spec.Object != "" {
		o, err := c.Object(spec.Object)
		if err == nil && !o.stored() {
			err = refuse(400, "%s are not records a flow can be about.", o.Plural)
		}
		if err != nil {
			bad("object", err)
			return f, problems
		}
		f.object = o
	} else if spec.Trigger != "time_of_day" {
		bad("object", refuse(400, "Say what kind of record the flow is about."))
		return f, problems
	}
	if !slices.Contains([]string{"", "each", "once", "day", "week"}, spec.Runs) {
		bad("runs", refusing(400, i18n.T("flow.runs_are", "It runs each time, once, or at most once a day or a week for a record.")))
	} else if spec.Runs != "" && spec.Runs != "each" && f.object == nil {
		bad("runs", refusing(400, i18n.T("flow.runs_no_record", "A flow about no record runs once a day already.")))
	}
	for _, role := range spec.RunBy {
		if f.object == nil || !slices.Contains(c.roles, role) {
			bad("run_by", refusing(400, i18n.T("flow.run_by", "Only a flow about records is run by hand, by the CRM’s roles.")))
			break
		}
	}
	d := spec.Detail
	switch spec.Trigger {
	case "field_becomes":
		fl := f.object.byName[d.Field]
		if fl == nil || fl.Column == "" {
			bad("trigger_detail.field", refuse(400, "%s have no field called %s.", f.object.Plural, d.Field))
		} else if v, err := c.value(fl, d.Value, false); err != nil {
			bad("trigger_detail.value", err)
		} else {
			f.becomes = v
		}
	case "date_near":
		fl := f.object.byName[d.Field]
		if fl == nil || fl.Column == "" || fl.as() != "date" && fl.as() != "datetime" {
			bad("trigger_detail.field", refuse(400, "%s have no date called %s.", f.object.Plural, d.Field))
		}
		if d.Days < -365 || d.Days > 365 {
			bad("trigger_detail.days", refuse(400, "Days are from -365 to 365: 7 is a week before the date, -2 two days after it."))
		}
		fallthrough
	case "time_of_day":
		if d.Hour < 0 || d.Hour > 23 || d.Minute < 0 || d.Minute > 59 {
			bad("trigger_detail.hour", refuse(400, "A time of day is an hour from 0 to 23 and a minute from 0 to 59, in the company's time zone."))
		}
	case "form":
		var object int64
		if err := q.QueryRowContext(ctx, `SELECT object_id FROM form WHERE id = ?`, d.Form).Scan(&object); err != nil || object != f.object.ID {
			bad("trigger_detail.form", refuse(400, "Pick a form that makes %s.", strings.ToLower(f.object.Plural)))
		}
	case "mail_on_case":
		bad("trigger", refuse(400, "Mail arriving on a case starts flows once a support mailbox is connected."))
	case "activity":
		for _, k := range d.Kinds {
			if !slices.Contains(activities, k) {
				bad("trigger_detail.kinds", refusing(400, i18n.T("flow.kinds", "An activity is mail in or out, a call, a meeting, a note, or a message in Slack from outside or from here.")))
				break
			}
		}
		if len(d.Words) > 50 || slices.ContainsFunc(d.Words, func(w string) bool { w = strings.TrimSpace(w); return w == "" || len(w) > 100 }) {
			bad("trigger_detail.words", refusing(400, i18n.T("flow.words", "Up to 50 words or phrases, each of 1 to 100 characters.")))
		}
		for _, w := range d.Words {
			f.says = append(f.says, saying(w))
		}
		if d.AtLeast != 0 || d.Days != 0 {
			if d.AtLeast < 1 || d.AtLeast > 100 || d.Days < 1 || d.Days > 365 {
				bad("trigger_detail.at_least", refusing(400, i18n.T("flow.at_least_range", "At least is 1 to 100, in 1 to 365 days.")))
			}
		}
	case "response_time":
		if f.object.Name != "case" {
			bad("object", refusing(400, i18n.T("flow.promise_cases", "A promise is a case’s: start the flow on cases.")))
		}
		if d.Metric != "" && !slices.Contains([]string{"first_reply", "next_reply", "resolution"}, d.Metric) {
			bad("trigger_detail.metric", refusing(400, i18n.T("flow.metric", "A promise is the first reply, the next reply or the resolution.")))
		}
	}
	record := clocked(spec.Trigger) || slices.Contains([]string{"form", "activity", "response_time", "by_hand"}, spec.Trigger)
	parse := func(where, source string, gives formula.Type, before bool) *Formula {
		if source == "" {
			return nil
		}
		if f.object == nil {
			bad(where, refuse(400, "A flow about no record has no fields to read."))
			return nil
		}
		parsed, err := Parse(source, formulas{c: c}, Place{Object: f.object.Name, Gives: gives, Before: before, User: before})
		if err != nil {
			bad(where, err)
		}
		return parsed
	}
	f.criteria = parse("criteria", spec.Criteria, formula.Checkbox, !record)
	f.stop = parse("stop_when", spec.Stop, formula.Checkbox, false)
	if len(spec.Steps) == 0 || len(spec.Steps) > 50 {
		bad("steps", refuse(400, "A flow has from 1 to 50 steps."))
	}
	for i, s := range spec.Steps {
		where := fmt.Sprintf("steps.%d", i)
		st := step{Step: s, values: map[string]any{}}
		st.cond = parse(where+".if", s.If, formula.Checkbox, false)
		switch s.On {
		case "", "approved", "rejected":
		case "yes", "no":
			if !slices.ContainsFunc(spec.Steps[:i], func(x Step) bool { return x.Do == "branch" }) {
				bad(where+".on", refusing(400, i18n.T("flow.on_branch", "A step runs on one side of an If that comes before it.")))
			}
		default:
			bad(where+".on", refuse(400, "A step runs on approved or rejected, after an Ask."))
		}
		needs := func() bool {
			if f.object == nil {
				bad(where+".do", refuse(400, "This step acts on a record, and the flow is about none."))
			}
			return f.object != nil
		}
		message := func(field, text string) []part {
			parts, err := e.merge(c, f.object, text)
			if err != nil {
				bad(where+"."+field, err)
			}
			return parts
		}
		whom := func(teamToo bool) {
			n := 0
			channel := s.Do == "tell" && (s.Slack != "" || s.Teams != 0)
			for _, set := range []bool{s.User != 0, s.Owner, s.Manager, s.Team != 0 && teamToo, s.Role != "", s.Round != 0} {
				if set {
					n++
				}
			}
			if n != 1 && !(channel && n == 0) {
				if s.Do == "tell" && n == 0 {
					bad(where, refuse(400, "Say whom, or pick a Slack or Teams channel to post to."))
					return
				}
				bad(where, refuse(400, "Say whom: one person, the record's owner, or a team."))
				return
			}
			if s.Manager && f.object == nil {
				bad(where, refuse(400, "This step acts on a record, and the flow is about none."))
			}
			if s.User != 0 && e.exists(ctx, q, `SELECT 1 FROM _user WHERE id = ? AND gone_at IS NULL`, s.User) != nil {
				bad(where+".user", refuse(400, "That person is not in the CRM."))
			}
			for _, team := range []int64{s.Team, s.Round} {
				if team != 0 && e.exists(ctx, q, `SELECT 1 FROM _group WHERE id = ? AND gone_at IS NULL`, team) != nil {
					bad(where+".team", refuse(400, "That team is not in the CRM."))
				}
			}
		}
		switch s.Do {
		case "set", "create":
			o := f.object
			if s.Do == "create" {
				var err error
				if o, err = c.Object(s.Object); err == nil && !o.stored() {
					err = refuse(400, "%s are not made here.", o.Plural)
				}
				if err != nil {
					bad(where+".object", err)
					break
				}
			} else if !needs() {
				break
			}
			if len(s.Values) == 0 {
				bad(where+".values", refuse(400, "Say which fields to set."))
			}
			for name, v := range s.Values {
				fl := o.byName[name]
				if fl == nil || fl.Column == "" || fl.ReadOnly && fl.manual == nil {
					bad(where+".values."+name, refuse(400, "%s have no field called %s that can be set.", o.Plural, name))
					continue
				}
				if text, ok := v.(string); ok && strings.HasPrefix(text, "=") {
					if st.values[name] = parse(where+".values."+name, text[1:], gives[fl.as()], false); f.object == nil {
						delete(st.values, name)
					}
				} else if _, err := c.value(fl, v, false); err != nil {
					bad(where+".values."+name, err)
				} else {
					st.values[name] = v
				}
			}
		case "mail":
			if !needs() {
				break
			}
			var subject, body string
			var maker sql.NullInt64
			if err := q.QueryRowContext(ctx, `SELECT name, subject, body, user_id FROM email_template WHERE id = ?`, s.Template).Scan(&st.template, &subject, &body, &maker); err != nil {
				bad(where+".template", refuse(400, "Pick an email template."))
				break
			}
			st.subject, st.body = message("template", subject), message("template", body)
			if maker.Valid {
				if who, err := e.People(ctx, maker.Int64); err != nil || who == nil || !who.Admin {
					st.subject, st.body = vouched(st.subject, s.Merges), vouched(st.body, s.Merges)
				}
			}
			to := s.To
			if to == "" {
				to = "Email"
			}
			st.to = parse(where+".to", to, formula.Text, false)
		case "enrol":
			if !needs() {
				break
			}
			if f.object.Name != "lead" && f.object.Name != "contact" {
				bad(where, refuse(400, "A flow enrols the lead or contact it is about: start it on leads or contacts."))
			}
			if err := q.QueryRowContext(ctx, `SELECT name FROM sequence WHERE id = ? AND is_active = 1`, s.Sequence).Scan(&st.template); err != nil {
				bad(where+".sequence", refuse(400, "Pick a sequence that is switched on."))
			}
		case "tell":
			whom(true)
			if strings.TrimSpace(s.Message) == "" {
				bad(where+".message", refuse(400, "Say what to tell them."))
			}
			if s.Role != "" && !slices.Contains(append([]string{"admin"}, c.roles...), s.Role) {
				bad(where+".role", refuse(400, "%s is not one of the CRM's roles.", s.Role))
			}
			if s.Round != 0 {
				bad(where+".round", refuse(400, "A message goes to a person, the owner, a team or a role."))
			}
			if s.Slack != "" && (!slackChannel.MatchString(s.Slack) || len(s.SlackName) > 80 || e.exists(ctx, q, `SELECT 1 FROM integration WHERE kind = 'slack' AND secret IS NOT NULL`) != nil) {
				bad(where+".slack", refuse(400, "Pick a Slack channel, once Slack is connected in Connections."))
			}
			if s.InSlack && (s.User == 0 && !s.Owner && s.Team == 0 && s.Role == "" || e.exists(ctx, q, `SELECT 1 FROM integration WHERE kind = 'slack' AND secret IS NOT NULL`) != nil) {
				bad(where+".in_slack", refuse(400, "Telling people in Slack needs Slack connected in Connections, and someone named to tell."))
			}
			if _, ok := oncePer[s.OncePer]; s.OncePer != "" && (!ok || s.Slack == "" && !s.InSlack) {
				bad(where+".once_per", refusing(400, i18n.T("flow.once_per", "Slack is told at most once an hour, a day or a week for a record, when the step posts to Slack.")))
			}
			if s.Teams != 0 && e.exists(ctx, q, `SELECT 1 FROM webhook WHERE id = ? AND kind = 'teams' AND is_active = 1`, s.Teams) != nil {
				bad(where+".teams", refuse(400, "Pick a Teams channel from Connections."))
			}
			st.message = message("message", s.Message)
		case "task":
			if needs() {
				whom(true)
				if s.Role != "" || s.Team != 0 {
					bad(where, refuse(400, "A task is for one person, the record's owner, their manager or a team's members in turn."))
				}
				if strings.TrimSpace(s.Message) == "" {
					bad(where+".message", refuse(400, "Say what the task is."))
				}
				if s.Days < 0 || s.Days > 366 || s.Days != float64(int(s.Days)) {
					bad(where+".days", refuse(400, "A task is due from 0 to 366 days after it is made."))
				}
				st.message = message("message", s.Message)
			}
		case "assign":
			if needs() {
				whom(true)
				if s.Owner || s.Role != "" {
					bad(where, refuse(400, "Give it to a person, a team, or a team's members in turn."))
				}
				if s.How != "" && s.How != "turn" && (s.How != "fewest" || s.Round == 0 || f.object.Name != "case") {
					bad(where+".how", refusing(400, i18n.T("routing.fewest_cases", "Fewest open gives out cases among a team’s members: pick a team, in turn.")))
				}
			}
		case "skills":
			if needs() {
				if f.object.Name != "case" {
					bad(where, refusing(400, i18n.T("routing.skills_cases", "Skills are what a case needs: start the flow on cases.")))
				}
				if len(s.Skills) == 0 || len(s.Skills) > 20 {
					bad(where+".skills", refusing(400, i18n.T("routing.step_skills", "Pick from 1 to 20 skills.")))
				}
				for _, k := range s.Skills {
					if e.exists(ctx, q, `SELECT 1 FROM skill WHERE id = ? AND is_active = 1`, k) != nil {
						bad(where+".skills", refusing(400, i18n.T("routing.skill_gone", "One of those skills isn’t in use any more. Pick again.")))
						break
					}
				}
			}
		case "wait":
			long := s.Days != 0 || s.Hours != 0
			if s.Until != "" && (long || s.Holds != "" || s.Open) || s.Until == "" && !long || s.Days < 0 || s.Hours < 0 || s.Days*24+s.Hours > 366*24 {
				bad(where, refuse(400, "Wait some days or hours, up to a year, or until a date."))
			}
			st.until = parse(where+".until", s.Until, 0, false)
			if st.until != nil && st.until.Gives() != formula.Date && st.until.Gives() != formula.DateTime {
				bad(where+".until", refuse(400, "Until is a formula that gives a date or a time, like CloseDate - 7."))
			}
			st.holds = parse(where+".holds", s.Holds, formula.Checkbox, false)
		case "ask":
			if needs() {
				whom(true)
				if s.Role != "" || s.Round != 0 {
					bad(where, refuse(400, "Ask one person, the record's owner, or a team."))
				}
				st.message = message("message", s.Message)
				// An Ask in a flow a change starts holds that change until answered, so nothing may act before it.
				if changes(spec.Trigger) && i > 0 && !slices.ContainsFunc(spec.Steps[:i], func(x Step) bool { return x.Do == "ask" }) {
					bad(where, refuse(400, "An Ask holds the change that started the flow until it is answered, so nothing comes before it: move it to the top, or start the flow when a record is made."))
				}
			}
		case "call":
			if e.exists(ctx, q, `SELECT 1 FROM webhook WHERE id = ? AND kind = 'call' AND is_active = 1`, s.Webhook) != nil {
				bad(where+".webhook", refuse(400, "Pick an address to call, from Setup's outside addresses."))
			}
		case "branch":
			if needs() {
				if s.If == "" {
					bad(where+".if", refusing(400, i18n.T("flow.branch_if", "Say what the If asks of the record.")))
				}
				if s.On == "yes" || s.On == "no" {
					bad(where+".on", refusing(400, i18n.T("flow.branch_once", "An If inside an If isn’t offered: give the step its own Only if.")))
				}
			}
		default:
			bad(where+".do", refuse(400, "A step does one of: set, create, task, mail, tell, assign, skills, wait, ask, call, enrol, branch."))
		}
		f.steps = append(f.steps, st)
	}
	return f, problems
}

// vouched leaves out of a message each merge field not among those an Admin saw.
func vouched(parts []part, merges []string) []part {
	for i, p := range parts {
		if p.f != nil && !slices.Contains(merges, p.raw) {
			parts[i] = part{}
		}
	}
	return parts
}

// vouch sets each mail step's merge fields to its template's as they are now: what an Admin
// saving or trying the flow takes on.
func vouch(ctx context.Context, q queryer, spec *FlowSpec) error {
	for i, s := range spec.Steps {
		if s.Do != "mail" {
			continue
		}
		var subject, body string
		if err := ignore(q.QueryRowContext(ctx, `SELECT subject, body FROM email_template WHERE id = ?`, s.Template).Scan(&subject, &body), sql.ErrNoRows); err != nil {
			return err
		}
		spec.Steps[i].Merges = append(mergeField.FindAllString(subject, -1), mergeField.FindAllString(body, -1)...)
	}
	return nil
}

func (e *Engine) exists(ctx context.Context, q queryer, query string, args ...any) error {
	var one int
	return q.QueryRowContext(ctx, query, args...).Scan(&one)
}

var mergeField = regexp.MustCompile(`\{\{\s*([^{}]+?)\s*\}\}`)

// saying matches a word or a phrase whole, in any case, with any space between its words:
// "cancel" is not in "cancellation".
func saying(w string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{N}_])` + strings.Join(strings.Fields(regexp.QuoteMeta(w)), `\s+`) + `(?:$|[^\p{L}\p{N}_])`)
}

// merge reads a message's merge fields, each a field of the flow's record as a formula names
// it, with the object's name or label before it or not: {{Lead.FirstName}}, {{Account.Name}}.
func (e *Engine) merge(c *Catalog, o *Object, text string) ([]part, error) {
	var parts []part
	last := 0
	for _, m := range mergeField.FindAllStringSubmatchIndex(text, -1) {
		if o == nil {
			return nil, refuse(400, "A flow about no record has no fields to merge.")
		}
		parts = append(parts, part{text: text[last:m[0]]})
		name := text[m[2]:m[3]]
		for _, prefix := range []string{o.Name, strings.ReplaceAll(o.Label, " ", "")} {
			if head, rest, ok := strings.Cut(name, "."); ok && strings.EqualFold(head, prefix) {
				name = rest
			}
		}
		if strings.EqualFold(name, "Name") && o.byName["name"] == nil && o.name != nil {
			name = o.name.Name
		}
		parsed, err := Parse(name, formulas{c: c}, Place{Object: o.Name})
		if err == nil && parsed.Gives() != formula.Text && parsed.Gives() != formula.ID {
			parsed, err = Parse("TEXT("+name+")", formulas{c: c}, Place{Object: o.Name})
		}
		if err != nil {
			return nil, refuse(400, "The merge field {{%s}}: %s", text[m[2]:m[3]], err)
		}
		p := part{f: parsed, raw: text[m[0]:m[1]]}
		if reads := parsed.Reads(); len(reads) == 1 && len(reads[0].Path) == 0 && c.objects[reads[0].Object] != nil && !strings.ContainsAny(name, "()+-*/&<>=,\" ") {
			p.field = c.objects[reads[0].Object].byName[reads[0].Field]
		}
		parts = append(parts, p)
		last = m[1]
	}
	return append(parts, part{text: text[last:]}), nil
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
	if err := admin(v); err != nil {
		return nil, err
	}
	out := []Flow{}
	err := each(ctx, e.db, flowsSQL+` ORDER BY f.name COLLATE NOCASE`, []any{e.Now().Add(-24 * time.Hour).UTC().Format(stamp)}, func(rows *sql.Rows) error {
		f, err := scanFlow(rows)
		out = append(out, f)
		return err
	})
	return out, err
}

// Template is an email template a flow's mail step may send.
type Template struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Object string `json:"object,omitempty"` // whose fields it merges
}

// Templates are the email templates, for an Admin choosing what a flow sends.
func (e *Engine) Templates(ctx context.Context, v *Viewer) ([]Template, error) {
	if err := admin(v); err != nil {
		return nil, err
	}
	out := []Template{}
	err := each(ctx, e.db, `SELECT t.id, t.name, coalesce(o.name, '') FROM email_template t LEFT JOIN _object o ON o.id = t.object_id ORDER BY t.name COLLATE NOCASE`, nil, func(rows *sql.Rows) error {
		var t Template
		err := rows.Scan(&t.ID, &t.Name, &t.Object)
		out = append(out, t)
		return err
	})
	return out, err
}

// Flow is one flow with every version, newest first, and what stops each running now.
func (e *Engine) Flow(ctx context.Context, v *Viewer, id int64) (*Flow, error) {
	if err := admin(v); err != nil {
		return nil, err
	}
	var f *Flow
	err := each(ctx, e.db, flowsSQL+` WHERE f.id = ?`, []any{e.Now().Add(-24 * time.Hour).UTC().Format(stamp), id}, func(rows *sql.Rows) error {
		one, err := scanFlow(rows)
		f = &one
		return err
	})
	if err != nil || f == nil {
		return nil, cmpErr(err, refuse(404, "There's no such flow."))
	}
	c := e.Catalog()
	err = each(ctx, e.db, `SELECT v.id, v.number, v.created_at, v.created_by, u.name, v.trigger_kind, v.trigger_detail, v.criteria, v.steps, v.runs, v.stop_when, v.run_by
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
		_, problems := e.compile(ctx, e.db, c, fv.FlowSpec)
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
		return 0, refuse(403, "Only an Admin saves flows.")
	}
	c := e.Catalog()
	err = e.write(ctx, v, func(w *work) error {
		if spec.ID != 0 {
			var object sql.NullString
			if err := w.tx.QueryRowContext(w.ctx, `SELECT o.name FROM flow f LEFT JOIN _object o ON o.id = f.object_id WHERE f.id = ?`, spec.ID).Scan(&object); err != nil {
				return cmpErr(ignore(err, sql.ErrNoRows), refuse(404, "There's no such flow."))
			}
			if object.String != spec.Object {
				return &Error{Status: 400, Fields: []FieldError{{"object", "A flow's object can't change: make a new flow for " + cmpStr(spec.Object, "no record") + "."}}}
			}
		}
		if err := vouch(w.ctx, w.tx, &spec); err != nil {
			return err
		}
		if _, problems := w.e.compile(w.ctx, w.tx, c, spec); len(problems) > 0 {
			return &Error{Status: 400, Fields: problems}
		}
		detail, _ := json.Marshal(spec.Detail)
		steps, _ := json.Marshal(spec.Steps)
		by, _ := json.Marshal(append([]string{}, spec.RunBy...))
		id = spec.ID
		var object any
		if spec.Object != "" {
			object = c.objects[spec.Object].ID
		}
		if id == 0 {
			res, err := w.tx.ExecContext(w.ctx, `INSERT INTO flow (name, object_id, created_at, created_by) VALUES (?, ?, ?, ?)`, strings.TrimSpace(spec.Name), object, w.now, w.me())
			if err != nil {
				return flowName(err)
			}
			id, _ = res.LastInsertId()
		} else if err := w.exec(`UPDATE flow SET name = ? WHERE id = ?`, strings.TrimSpace(spec.Name), id); err != nil {
			return flowName(err)
		}
		if err := w.exec(`INSERT INTO flow_version (flow_id, number, trigger_kind, trigger_detail, criteria, steps, runs, stop_when, run_by, created_at, created_by)
			VALUES (?1, (SELECT coalesce(max(number), 0) + 1 FROM flow_version WHERE flow_id = ?1), ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, spec.Trigger, string(detail), spec.Criteria, string(steps), cmp.Or(spec.Runs, "each"), spec.Stop, string(by), w.now, w.me()); err != nil {
			return err
		}
		return w.audit("flow", map[bool]string{true: "made", false: "changed"}[spec.ID == 0], strings.TrimSpace(spec.Name), spec)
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
func (w *work) audit(area, operation, target string, detail any) error {
	said, _ := json.Marshal(detail)
	if unchanged(operation, said) {
		return nil
	}
	return w.exec(`INSERT INTO setup_audit (changed_at, user_id, through, area, operation, target, detail) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		w.now, w.me(), w.through(), area, operation, target, string(said))
}

// SwitchFlow turns a flow on, running the version numbered (its newest when 0), or off. A
// version that no longer fits the catalog, or names something gone, is refused with what
// to fix. Runs under way finish on the version they started on. For an Admin.
func (e *Engine) SwitchFlow(ctx context.Context, v *Viewer, id int64, on bool, number int) error {
	if v == nil || !v.Admin {
		return refuse(403, "Only an Admin switches flows on and off.")
	}
	c := e.Catalog()
	err := e.write(ctx, v, func(w *work) error {
		var name string
		if err := w.tx.QueryRowContext(w.ctx, `SELECT name FROM flow WHERE id = ?`, id).Scan(&name); err != nil {
			return cmpErr(ignore(err, sql.ErrNoRows), refuse(404, "There's no such flow."))
		}
		if !on {
			return cmpErr(w.exec(`UPDATE flow SET is_active = 0 WHERE id = ?`, id), w.audit("flow", "changed", name, map[string]bool{"is_active": false}))
		}
		f, problems, err := w.e.version(w.ctx, w.tx, c, id, number)
		if err != nil {
			return err
		}
		if len(problems) > 0 {
			return &Error{Status: 400, Fields: problems}
		}
		if err := w.exec(`UPDATE flow SET is_active = 1, version_id = ? WHERE id = ?`, f.version, id); err != nil {
			return err
		}
		if clocked(f.trigger) {
			// Its clock starts from now: what fell due while it was off is not done.
			due, _ := f.due(w.e.Now(), c.zone)
			if err := w.exec(`INSERT INTO job (kind, about, run_at, progress) VALUES ('flow_clock', ?1, ?2, ?3) ON CONFLICT (kind, about) DO UPDATE SET run_at = ?2, failed_at = NULL, tries = 0, progress = ?3`,
				fmt.Sprint(id), w.now, fmt.Sprintf(`{"day": %d}`, dayNumber(due))); err != nil {
				return err
			}
		}
		return w.audit("flow", "changed", name, map[string]any{"is_active": true, "version": f.number})
	})
	e.flows.Store(nil)
	return err
}

// RemoveFlow removes a flow the company made, its versions and its runs: what waits on it
// stops, and an approval it asked is withdrawn. A ready-made flow is switched off, never
// removed. For an Admin.
func (e *Engine) RemoveFlow(ctx context.Context, v *Viewer, id int64) error {
	if v == nil || !v.Admin {
		return refuse(403, "Only an Admin removes flows.")
	}
	err := e.write(ctx, v, func(w *work) error {
		var name string
		var template sql.NullString
		if err := w.tx.QueryRowContext(w.ctx, `SELECT name, template FROM flow WHERE id = ?`, id).Scan(&name, &template); err != nil {
			return cmpErr(ignore(err, sql.ErrNoRows), refuse(404, "There's no such flow."))
		}
		if template.Valid {
			return refuse(400, "A ready-made flow can't be removed. Switch it off instead.")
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
			if err := w.exec(do.sql, do.arg); err != nil {
				return err
			}
		}
		return w.audit("flow", "removed", name, nil)
	})
	e.flows.Store(nil)
	return err
}

// version reads one version of a flow (its newest when number is 0) and checks it.
func (e *Engine) version(ctx context.Context, q queryer, c *Catalog, id int64, number int) (*flow, []FieldError, error) {
	var spec FlowSpec
	var detail, steps, by string
	var object sql.NullString
	var vid int64
	err := q.QueryRowContext(ctx, `SELECT v.id, v.number, f.name, o.name, v.trigger_kind, v.trigger_detail, v.criteria, v.steps, v.runs, v.stop_when, v.run_by FROM flow f JOIN flow_version v ON v.flow_id = f.id
		LEFT JOIN _object o ON o.id = f.object_id WHERE f.id = ? AND (v.number = ? OR ? = 0) ORDER BY v.number DESC LIMIT 1`, id, number, number).
		Scan(&vid, &number, &spec.Name, &object, &spec.Trigger, &detail, &spec.Criteria, &steps, &spec.Runs, &spec.Stop, &by)
	if err == sql.ErrNoRows {
		return nil, nil, refuse(404, "That flow has no such version.")
	} else if err != nil {
		return nil, nil, err
	}
	spec.Object = object.String
	if err := errors.Join(decode(detail, &spec.Detail), decode(steps, &spec.Steps), decode(by, &spec.RunBy)); err != nil {
		return nil, nil, err
	}
	f, problems := e.compile(ctx, q, c, spec)
	f.id, f.version, f.number = id, vid, number
	return f, problems, nil
}

// flowSet is the live versions of the flows switched on, by the object whose writes (on), or
// whose activities (heard), start them, and those a promise starts (late), as the catalog
// they were read against has them.
type flowSet struct {
	c     *Catalog
	on    map[string][]*flow
	heard map[string][]*flow
	late  []*flow
}

// live is the flows switched on, read again once a flow is switched or the catalog changes.
func (e *Engine) live(ctx context.Context) (*flowSet, error) {
	c := e.Catalog()
	if set := e.flows.Load(); set != nil && set.c == c {
		return set, nil
	}
	set := &flowSet{c: c, on: map[string][]*flow{}, heard: map[string][]*flow{}}
	var ids []int64
	err := each(ctx, e.db, `SELECT f.id FROM flow f JOIN flow_version v ON v.id = f.version_id WHERE f.is_active = 1
		AND v.trigger_kind IN ('made', 'changed', 'made_or_changed', 'field_becomes', 'activity', 'response_time', 'deleted', 'restored', 'any_change') ORDER BY f.id`, nil, func(rows *sql.Rows) error {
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
		switch {
		case len(problems) > 0:
		case f.trigger == "activity":
			set.heard[f.object.Name] = append(set.heard[f.object.Name], f)
		case f.trigger == "response_time":
			set.late = append(set.late, f)
		default:
			set.on[f.object.Name] = append(set.on[f.object.Name], f)
		}
	}
	e.flows.Store(set)
	return set, nil
}
