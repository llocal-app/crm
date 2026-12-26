package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

// Service: what a case does that no other record does. A case owns one conversation from the
// moment it is made, which holds the customer's messages, our replies and our internal notes:
// a reply and a note are different kinds of item (a note is never public), and nothing a
// customer can fetch reads anything but public replies. Its status is its stage. Its promises
// are clocks (sla_timer), worked out in the hours they count whenever something happens to
// the case, and read again from the hours whenever they are read.

// casesNumbered finds the cases a text names by their numbers, as #1042.
func (e *Engine) casesNumbered(ctx context.Context, q base.Queryer, keys []string) (map[string]int64, error) {
	c, found := e.Catalog(), map[string]int64{}
	for _, key := range keys {
		for _, number := range c.Numbered(c.ByName["case"], key) {
			var id int64
			if err := q.QueryRowContext(ctx, `SELECT id FROM support_case WHERE number = ?`, number).Scan(&id); err == nil {
				found[key] = id
			} else if err != sql.ErrNoRows {
				return nil, err
			}
		}
	}
	return found, nil
}

// services makes ready what cases, articles and mail need: the steps they take on every
// write, and the jobs that fetch and send mail, warn of promises running out, close what was
// solved and keep the clocks right.
func (e *Engine) services() {
	e.Making("case", withTeam)
	e.Before("case", e.caseSteps)
	e.noticeMail()
	e.noticesTold()
	e.caseFlows()
	e.mailFlows()
	e.tellFlows()
	e.Before("article", e.articleSteps)
	e.Trait("article", base.Trait{Dress: func(ctx context.Context, page *base.Page, _ base.Query) error { return e.edited(ctx, page) }})
	e.Trait("case", base.Trait{Title: "subject", Dress: func(ctx context.Context, page *base.Page, q base.Query) error {
		if q.ID != 0 {
			return nil
		}
		return e.clocks(ctx, page, q.Fields)
	}})
	e.Keyed(base.Keys{Pattern: "#[1-9][0-9]{0,8}", Find: e.casesNumbered})
	e.Trait("business_hours", base.Trait{Pick: "r.is_booking = 0"})
	e.Landing("case", base.Landing{Landed: e.landed})
	e.SetupTables(base.SetupTable{Table: "email_template", After: "report_schedule"}, base.SetupTable{Table: "sla_policy", After: "team_hours"}, base.SetupTable{Table: "macro", After: "sla_policy"})
	e.ConnectAgain("Mail and calendar: each mailbox's connection to Google or Microsoft 365.")
	e.Handle("fetch_mail", e.fetchMail)
	e.HoursUse(base.HoursUse{Changed: e.clocksAgain, Leaving: hoursLeaving})
	e.Handle("sla_again", e.slaAgain)
	e.Handle("route", e.routeJob)
	e.Standing("fetch_mail", "route")
	e.Repeat("sla", e.slaTick, e.In(time.Minute))
	e.Falls("sla", `SELECT min(iif(t.warned_at IS NULL, strftime('%Y-%m-%dT%H:%M:%SZ', t.due_at, '-' || coalesce(p.warning_minutes, 30) || ' minutes'), t.due_at))
		FROM sla_timer t CROSS JOIN record r ON r.id = t.case_id LEFT JOIN sla_policy p ON p.id = t.sla_policy_id
		WHERE t.due_at IS NOT NULL AND t.met_at IS NULL AND t.breached_at IS NULL AND r.deleted_at IS NULL`)
	e.Repeat("service_upkeep", e.upkeep, e.Tonight)
	e.Unit("case.first_reply_minutes", "business_minutes")
	e.Unit("case.solve_minutes", "business_minutes")
	e.JobWords(map[string]string{"fetch_mail": "Reading a support mailbox", "sla": "Warning of response times running out",
		"sla_again": "Working out the response times' clocks again", "service_upkeep": "Closing solved cases", "route": "Giving out cases that wait for someone"})
	e.Start(func(ctx context.Context) error {
		_, err := e.DB().ExecContext(ctx, `INSERT INTO job (kind, about, run_at) SELECT 'fetch_mail', m.id, ? FROM mailbox m JOIN connection n ON n.id = m.connection_id
			WHERE m.kind = 'support' AND m.is_active = 1 AND n.state = 'connected' ON CONFLICT (kind, about) DO NOTHING`, e.Now().Add(time.Minute).UTC().Format(base.Stamp))
		return err
	})
}

// withTeam gives a case someone makes for themselves to their team too, so it stands in that
// team's queue, unless they named another team or none.
func withTeam(w *base.Work, ch *base.Change) error {
	if ch.Given("owner_team_id") || w.V.Does("import") || ch.Values["owner_id"] != w.Me() {
		return nil
	}
	for _, team := range w.V.Teams {
		if slices.Contains(ch.Object.Teams, team) {
			ch.Values["owner_team_id"] = team
			break
		}
	}
	return nil
}

// stageFor is a stage of the catalog by its id, with its pipeline.
func stageFor(c *base.Catalog, id any) *base.Stage {
	n, _ := id.(int64)
	for _, p := range c.Pipelines {
		for _, st := range p.Stages {
			if st.ID == n {
				return st
			}
		}
	}
	return nil
}

func category(st *base.Stage) string {
	if st == nil {
		return ""
	}
	return st.Category
}

// statusFor is the stage of a case's pipeline that a status names: a category (open, pending,
// on_hold, solved, closed: its first stage), a stage's name, or its id.
func statusFor(c *base.Catalog, current any, said string) (*base.Stage, error) {
	st := stageFor(c, current)
	if st == nil {
		return nil, refuse(400, "This case has no status to move from.")
	}
	said = strings.TrimSpace(said)
	for _, x := range st.Pipeline.Stages {
		if x.Active && (x.Category == strings.ReplaceAll(strings.ToLower(said), " ", "_") || strings.EqualFold(x.Name, said) || fmt.Sprint(x.ID) == said) {
			return x, nil
		}
	}
	return nil, &base.Error{Status: 400, Fields: []base.FieldError{{Field: "status", Text: fmt.Sprintf("%q is no status of this case: Open, Pending, On hold or Solved.", said)}}}
}

// caseSteps are a case's own: its conversation when it is made, its customer going with it
// while they belong to nobody, when it was solved and closed, the promise that fits it and
// its clocks, and a rating asked of the customer when it is solved.
func (e *Engine) caseSteps(ctx context.Context, tx *sql.Tx, ch *base.Change) error {
	// The case a split makes is for the same customer as the case it came from, and begins with what they wrote.
	if s, ok := ctx.Value(splitting{}).(*splitFrom); ok && ch.New && !s.made {
		s.made = true
		maps.Copy(ch.Values, s.same)
	}
	if ch.New {
		if _, err := tx.ExecContext(ctx, `PRAGMA defer_foreign_keys = ON`); err != nil {
			return err
		}
		subject, _ := ch.Values["subject"].(string)
		var conversation int64
		if err := tx.QueryRowContext(ctx, `INSERT INTO conversation (kind, subject, created_at) VALUES ('case', ?, ?) RETURNING id`, subject, e.Stamp()).Scan(&conversation); err != nil {
			return err
		}
		ch.Columns["conversation_id"] = conversation
		if _, err := tx.ExecContext(ctx, `INSERT INTO conversation_link (conversation_id, record_id, reason, created_at) VALUES (?, ?, 'case', ?)`, conversation, ch.ID, e.Stamp()); err != nil {
			return err
		}
	} else if ch.Changed("subject") {
		if _, err := tx.ExecContext(ctx, `UPDATE conversation SET subject = ? WHERE id = (SELECT conversation_id FROM support_case WHERE id = ?)`, base.Str(ch.Values["subject"]), ch.ID); err != nil {
			return err
		}
	}
	c := e.Catalog()
	// A customer who belongs to nobody yet (mail or a form made them, with no account) goes with
	// their case, so whoever has the case can read who wrote: to its owner, and to its team where
	// Setup lets that team hold contacts.
	if ch.Values["contact_id"] != nil && (ch.New || ch.Changed("owner_id") || ch.Changed("owner_team_id") || ch.Changed("contact_id")) {
		team := ch.Values["owner_team_id"]
		if id, _ := team.(int64); !slices.Contains(c.ByName["contact"].Teams, id) {
			team = nil
		}
		if ch.Values["owner_id"] != nil || team != nil {
			if _, err := tx.ExecContext(ctx, `UPDATE record SET owner_id = ?, owner_team_id = ? WHERE id = ? AND owner_id IS NULL AND owner_team_id IS NULL
				AND (SELECT account_id FROM person WHERE id = record.id) IS NULL`, ch.Values["owner_id"], team, ch.Values["contact_id"]); err != nil {
				return err
			}
		}
	}
	// A case is filed under its customer's account where nobody named another.
	if ch.Values["contact_id"] != nil && ch.Values["account_id"] == nil && (ch.New || ch.Changed("contact_id")) {
		var account any
		if err := tx.QueryRowContext(ctx, `SELECT account_id FROM person WHERE id = ?`, ch.Values["contact_id"]).Scan(&account); err != nil {
			return err
		}
		ch.Values["account_id"] = account
	}
	// A case is New only while nobody has it: taken or given, it is Open. What a move brings
	// across keeps the status its own system gave it, until someone here touches it.
	if st := stageFor(c, ch.Values["stage_id"]); category(st) == "new" && ch.Values["owner_id"] != nil && !ch.Viewer.Does("import") {
		for _, x := range st.Pipeline.Stages {
			if x.Active && x.Category == "open" {
				ch.Values["stage_id"] = x.ID
				break
			}
		}
	}
	now := e.Stamp()
	is, was := category(stageFor(c, ch.Values["stage_id"])), category(stageFor(c, ch.Old["stage_id"]))
	switch {
	case is == "solved" && (ch.New || was != "solved" && was != "closed"):
		ch.Values["solved_at"] = now
	case is == "closed" && (ch.New || was != "closed"):
		ch.Values["closed_at"] = now
		if ch.Values["solved_at"] == nil {
			ch.Values["solved_at"] = now
		}
	case is != "solved" && is != "closed":
		ch.Values["solved_at"], ch.Values["closed_at"] = nil, nil
	}
	if err := e.caseHours(ctx, tx, ch); err != nil {
		return err
	}
	policy, due, err := e.clockCase(ctx, tx, c, ch.ID, ch.Values, ch.Old, ch.New)
	if err != nil {
		return err
	}
	ch.Values["sla_due_at"] = due
	if ch.Values["solved_at"] == nil {
		ch.Values["solve_minutes"] = nil
	} else if ch.Values["solved_at"] == now {
		if ch.Values["solve_minutes"], err = e.workMinutes(ctx, tx, ch.ID, policy, ch.Values["business_hours_id"], now); err != nil {
			return err
		}
	}
	if ch.Values["breached_at"] == nil {
		var breached any
		if err := tx.QueryRowContext(ctx, `SELECT min(breached_at) FROM sla_timer WHERE case_id = ?`, ch.ID).Scan(&breached); err != nil {
			return err
		}
		ch.Values["breached_at"] = breached
	}
	var stored any
	if !ch.New {
		if err := tx.QueryRowContext(ctx, `SELECT sla_policy_id FROM support_case WHERE id = ?`, ch.ID).Scan(&stored); err != nil {
			return err
		}
	}
	if ch.New || !base.Same(stored, policy) {
		ch.Columns["sla_policy_id"] = policy
	}
	if err := e.ruleSkills(ctx, tx, c, ch); err != nil {
		return err
	}
	if is == "solved" && was != "solved" && was != "closed" {
		return e.askRating(ctx, tx, ch)
	}
	return nil
}

// caseHours are the hours a case counts in: its team's schedule, else the company's, when it is
// made or handed to another team, unless someone chose some; choosing none gives it its team's.
func (e *Engine) caseHours(ctx context.Context, tx *sql.Tx, ch *base.Change) error {
	given := ch.Given("business_hours_id")
	switch {
	case given && ch.Values["business_hours_id"] != nil:
		if ch.New || ch.Changed("business_hours_id") {
			ch.Columns["is_hours_chosen"] = 1
		}
		return nil
	case given || ch.New:
	case !ch.Changed("owner_team_id"):
		return nil
	default:
		var chosen bool
		if err := tx.QueryRowContext(ctx, `SELECT is_hours_chosen FROM support_case WHERE id = ?`, ch.ID).Scan(&chosen); err != nil || chosen {
			return err
		}
	}
	var hours any
	if err := tx.QueryRowContext(ctx, `SELECT coalesce((SELECT business_hours_id FROM team_hours WHERE team_id = ?), (SELECT business_hours_id FROM company))`,
		ch.Values["owner_team_id"]).Scan(&hours); err != nil {
		return err
	}
	ch.Values["business_hours_id"], ch.Columns["is_hours_chosen"] = hours, 0
	return nil
}

// policy is a promise: how soon a case is answered and solved, in which hours: every hour, the
// case's own, or a schedule it names.
type policy struct {
	id                      int64
	name                    string
	criteria                *base.Formula
	first, next, resolution sql.NullInt64
	warning                 int64
	allDay                  bool
	hours                   sql.NullInt64
}

// countsIn is the hours a clock counts, as SQL over its response time p and its case k: none
// for a promise that runs all day, those it names, else the case's own, else the company's.
const countsIn = `CASE WHEN p.is_all_day THEN NULL ELSE coalesce(p.business_hours_id, k.business_hours_id, (SELECT business_hours_id FROM company)) END`

// hoursOf is countsIn for a policy, and a case's own hours as a change holds them.
func hoursOf(ctx context.Context, q base.Queryer, p *policy, own any) (sql.NullInt64, error) {
	var h sql.NullInt64
	switch {
	case p != nil && p.allDay:
		return h, nil
	case p != nil && p.hours.Valid:
		return p.hours, nil
	}
	err := q.QueryRowContext(ctx, `SELECT coalesce(?, (SELECT business_hours_id FROM company))`, own).Scan(&h)
	return h, err
}

func (p *policy) target(metric string) (int64, bool) {
	if p == nil {
		return 0, false
	}
	n := map[string]sql.NullInt64{"first_reply": p.first, "next_reply": p.next, "resolution": p.resolution}[metric]
	return n.Int64, n.Valid
}

func (e *Engine) policies(ctx context.Context, q base.Queryer, c *base.Catalog) ([]*policy, error) {
	var out []*policy
	err := base.Each(ctx, q, `SELECT id, name, criteria, first_reply_minutes, next_reply_minutes, resolution_minutes, warning_minutes, is_all_day, business_hours_id FROM sla_policy WHERE is_active = 1 ORDER BY position, id`, nil,
		func(rows *sql.Rows) error {
			p := &policy{}
			var criteria string
			if err := rows.Scan(&p.id, &p.name, &criteria, &p.first, &p.next, &p.resolution, &p.warning, &p.allDay, &p.hours); err != nil {
				return err
			}
			if strings.TrimSpace(criteria) != "" {
				var err error
				if p.criteria, err = c.Formula(criteria, base.Place{Object: "case", Gives: base.Checkbox}); err != nil {
					return nil // a policy the catalog no longer fits is passed over until it is fixed
				}
			}
			out = append(out, p)
			return nil
		})
	return out, err
}

// fit is the first policy whose criteria the case meets, or nil.
func (e *Engine) fit(ctx context.Context, q base.Queryer, c *base.Catalog, values, old map[string]any) (*policy, error) {
	all, err := e.policies(ctx, q, c)
	if err != nil {
		return nil, err
	}
	for _, p := range all {
		if p.criteria == nil {
			return p, nil
		}
		yes, err := p.criteria.Eval(e.OnRow(ctx, q, c, nil, c.ByName["case"], values, old))
		if err != nil {
			return nil, err
		}
		if yes == true {
			return p, nil
		}
	}
	return nil, nil
}

func (e *Engine) policyByID(ctx context.Context, q base.Queryer, c *base.Catalog, id sql.NullInt64) (*policy, error) {
	all, err := e.policies(ctx, q, c)
	for _, p := range all {
		if id.Valid && p.id == id.Int64 {
			return p, err
		}
	}
	return nil, err
}

// workMinutes is the business time from when a case came in to a moment, in the hours its
// promise counts (all day for a promise that runs all day), or with no promise its own: own
// where a change gives them, else those it keeps. A case came in when it was made, or for one
// a split made, when the first message it took did, which its clocks count from.
func (e *Engine) workMinutes(ctx context.Context, q base.Queryer, id int64, policy, own any, at string) (int64, error) {
	var made string
	var hours sql.NullInt64
	err := q.QueryRowContext(ctx, `SELECT coalesce((SELECT min(r.created_at, coalesce((SELECT min(t.started_at) FROM sla_timer t WHERE t.case_id = r.id), r.created_at)) FROM record r WHERE r.id = ?1), ?2),
		CASE WHEN p.is_all_day THEN NULL ELSE coalesce(p.business_hours_id, ?4, (SELECT business_hours_id FROM support_case WHERE id = ?1), (SELECT business_hours_id FROM company)) END
		FROM (SELECT 1) LEFT JOIN sla_policy p ON p.id = ?3`, id, at, policy, own).Scan(&made, &hours)
	if err != nil {
		return 0, err
	}
	k, err := base.OpenHoursOf(ctx, q, hours)
	return minutes(k.Between(instant(made), instant(at))), err
}

// timer is a clock of a case that has not finished.
type timer struct {
	id, target, used int64
	metric           string
	running          sql.NullString
}

func instant(text string) time.Time {
	t, _ := time.Parse(base.Stamp, text)
	return t
}

func minutes(d time.Duration) int64 { return int64(d / time.Minute) }

// clockCase brings a case's clocks to what has just happened to it (made, moved, given
// another promise by a change to what its policy reads), and answers its policy and the
// soonest time one of its clocks runs out.
func (e *Engine) clockCase(ctx context.Context, q base.Queryer, c *base.Catalog, id int64, values, old map[string]any, isNew bool) (any, any, error) {
	now := e.Now().UTC()
	is := category(stageFor(c, values["stage_id"]))
	done, paused := is == "solved" || is == "closed", is == "pending" || is == "on_hold"
	p, err := e.fit(ctx, q, c, values, old)
	if err != nil {
		return nil, nil, err
	}
	hours, err := hoursOf(ctx, q, p, values["business_hours_id"])
	if err != nil {
		return nil, nil, err
	}
	k, err := base.OpenHoursOf(ctx, q, hours)
	if err != nil {
		return nil, nil, err
	}
	var timers []timer
	had := map[string]bool{}
	// A solved case opened again owes its solution again: the solve clock runs on from the time it had counted.
	was := category(stageFor(c, old["stage_id"]))
	reopened := !isNew && !done && (was == "solved" || was == "closed")
	if err := base.Each(ctx, q, `SELECT id, metric, target_minutes, used_minutes, running_since_at, met_at IS NULL FROM sla_timer WHERE case_id = ?`, []any{id}, func(rows *sql.Rows) error {
		var t timer
		var open bool
		err := rows.Scan(&t.id, &t.metric, &t.target, &t.used, &t.running, &open)
		if had[t.metric] = true; open || reopened && t.metric == "resolution" {
			timers = append(timers, t)
		}
		return err
	}); err != nil {
		return nil, nil, err
	}
	var policyID any
	if p != nil {
		policyID = p.id
	}
	for _, t := range timers {
		if target, ok := p.target(t.metric); !ok {
			if _, err := q.ExecContext(ctx, `DELETE FROM sla_timer WHERE id = ?`, t.id); err != nil {
				return nil, nil, err
			}
			continue
		} else {
			t.target = target
		}
		var running, due, met any
		switch {
		case t.running.Valid && (done || paused):
			t.used += minutes(k.Between(instant(t.running.String), now))
		case t.running.Valid:
			running, due = t.running.String, k.Add(instant(t.running.String), time.Duration(t.target-t.used)*time.Minute).Format(base.Stamp)
		case !done && !paused:
			running, due = now.Format(base.Stamp), k.Add(now, time.Duration(t.target-t.used)*time.Minute).Format(base.Stamp)
		}
		if done {
			met = now.Format(base.Stamp)
		}
		// A clock that stops keeps when it ran out, where it ran out before the tick said so.
		if _, err := q.ExecContext(ctx, `UPDATE sla_timer SET breached_at = coalesce(breached_at, CASE WHEN ? AND due_at <= ? THEN due_at END),
			sla_policy_id = ?, target_minutes = ?, used_minutes = ?, running_since_at = ?, due_at = ?, met_at = ? WHERE id = ?`,
			t.running.Valid && (done || paused), now.Format(base.Stamp), policyID, t.target, t.used, running, due, met, t.id); err != nil {
			return nil, nil, err
		}
	}
	if !done && p != nil {
		for _, metric := range []string{"first_reply", "resolution"} {
			target, ok := p.target(metric)
			if !ok || had[metric] || metric == "first_reply" && values["first_replied_at"] != nil {
				continue
			}
			if err := e.startTimer(ctx, q, k, id, p.id, metric, target, now, paused); err != nil {
				return nil, nil, err
			}
		}
	}
	var due any
	err = q.QueryRowContext(ctx, `SELECT min(due_at) FROM sla_timer WHERE case_id = ? AND met_at IS NULL`, id).Scan(&due)
	return policyID, due, err
}

func (e *Engine) startTimer(ctx context.Context, q base.Queryer, k *base.OpenHours, id, policy int64, metric string, target int64, now time.Time, paused bool) error {
	var running, due any
	if !paused {
		running, due = now.Format(base.Stamp), k.Add(now, time.Duration(target)*time.Minute).Format(base.Stamp)
	}
	_, err := q.ExecContext(ctx, `INSERT INTO sla_timer (case_id, metric, sla_policy_id, target_minutes, started_at, running_since_at, due_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, metric, policy, target, now.Format(base.Stamp), running, due)
	return err
}

// finish meets a case's unfinished clocks of the kinds named: a reply went.
func (e *Engine) finish(ctx context.Context, q base.Queryer, id int64, metrics ...string) error {
	now := e.Now().UTC()
	var timers []timer
	var hours []sql.NullInt64
	err := base.Each(ctx, q, fmt.Sprintf(`SELECT t.id, t.used_minutes, t.running_since_at, %s FROM sla_timer t LEFT JOIN sla_policy p ON p.id = t.sla_policy_id
		JOIN support_case k ON k.id = t.case_id WHERE t.case_id = ? AND t.met_at IS NULL AND t.metric IN ('%s')`, countsIn, strings.Join(metrics, "', '")), []any{id}, func(rows *sql.Rows) error {
		var t timer
		var h sql.NullInt64
		err := rows.Scan(&t.id, &t.used, &t.running, &h)
		timers, hours = append(timers, t), append(hours, h)
		return err
	})
	for i, t := range timers {
		if err != nil {
			break
		}
		if t.running.Valid {
			var k *base.OpenHours
			if k, err = base.OpenHoursOf(ctx, q, hours[i]); err != nil {
				break
			}
			t.used += minutes(k.Between(instant(t.running.String), now))
		}
		_, err = q.ExecContext(ctx, `UPDATE sla_timer SET breached_at = coalesce(breached_at, CASE WHEN due_at <= ?2 THEN due_at END), used_minutes = ?1, running_since_at = NULL, due_at = NULL, met_at = ?2
			WHERE id = ?3`, t.used, now.Format(base.Stamp), t.id)
	}
	if err != nil {
		return err
	}
	return e.soonest(ctx, q, id)
}

// soonest keeps a case's own copies of its clocks: when the first one runs out, which lists
// sort by, and when one first ran out, which reports count.
func (e *Engine) soonest(ctx context.Context, q base.Queryer, id int64) error {
	_, err := q.ExecContext(ctx, `UPDATE support_case SET sla_due_at = (SELECT min(due_at) FROM sla_timer WHERE case_id = ?1 AND met_at IS NULL),
		breached_at = coalesce(breached_at, (SELECT min(breached_at) FROM sla_timer WHERE case_id = ?1)) WHERE id = ?1`, id)
	return err
}

// Clock is one of a case's promises as a screen draws it: how long was promised, when it runs
// out (nil while it is stopped or done), how much is left while it is stopped, and when and
// whether it was met.
type Clock struct {
	Metric   string `json:"metric"` // first_reply, next_reply, resolution
	Target   int64  `json:"target_minutes"`
	Started  string `json:"started_at"`
	Due      any    `json:"due_at"`
	Stopped  bool   `json:"is_stopped"`
	Left     int64  `json:"left_minutes"` // of counted time, at this moment
	Used     int64  `json:"used_minutes"` // counted time it has run: once met, how long it took
	Met      any    `json:"met_at"`
	Breached bool   `json:"is_breached"`         // ran out before it was met
	Rule     string `json:"rule,omitempty"`      // the response time that set it, by its name
	InHours  bool   `json:"in_hours"`            // it counts only open hours: those named next
	Hours    string `json:"hours,omitempty"`     // the business hours it counts, by name
	Zone     string `json:"time_zone,omitempty"` // and their time zone
	Own      bool   `json:"is_case_hours"`       // they are the case's own, not hours its response time names
}

// counted says on a clock which hours it counts, and whether they are the case's own.
func (x *Clock) counted(k *base.OpenHours, own bool) {
	if x.InHours, x.Own = k != nil, k != nil && own; k != nil {
		x.Hours, x.Zone = k.Name, k.Zone.String()
	}
}

// Clocks are a case's promises, worked out from its business hours as they are now, so what
// is shown never waits for the tick.
func (e *Engine) Clocks(ctx context.Context, v *base.Viewer, id int64) ([]Clock, error) {
	if _, err := e.Get(ctx, v, "case", id, []string{"id"}); err != nil {
		return nil, err
	}
	type row struct {
		Clock
		used    int64
		running sql.NullString
		hours   sql.NullInt64
		own     bool
	}
	var rows []row
	if err := base.Each(ctx, e.DB(), `SELECT t.metric, t.target_minutes, t.started_at, t.used_minutes, t.running_since_at, t.met_at, t.breached_at IS NOT NULL, `+countsIn+`, coalesce(p.business_hours_id IS NULL, 1), coalesce(p.name, '')
		FROM sla_timer t LEFT JOIN sla_policy p ON p.id = t.sla_policy_id JOIN support_case k ON k.id = t.case_id WHERE t.case_id = ? ORDER BY t.id`, []any{id}, func(r *sql.Rows) error {
		var x row
		err := r.Scan(&x.Metric, &x.Target, &x.Started, &x.used, &x.running, &x.Met, &x.Breached, &x.hours, &x.own, &x.Rule)
		rows = append(rows, x)
		return err
	}); err != nil {
		return nil, err
	}
	now := e.Now().UTC()
	out := []Clock{}
	for _, x := range rows {
		k, err := base.OpenHoursOf(ctx, e.DB(), x.hours)
		if err != nil {
			return nil, err
		}
		x.counted(k, x.own)
		x.Left, x.Used = x.Target-x.used, x.used
		switch {
		case x.Met != nil:
			x.Left, x.Breached = 0, x.Breached || x.used > x.Target
		case x.running.Valid:
			due := k.Add(instant(x.running.String), time.Duration(x.Target-x.used)*time.Minute)
			x.Used += minutes(k.Between(instant(x.running.String), now))
			x.Due, x.Left = due.Format(base.Stamp), x.Target-x.Used
			x.Breached = x.Breached || due.Before(now)
		default:
			x.Stopped = true
		}
		out = append(out, x.Clock)
	}
	return out, nil
}

// ClocksAt are the promises a case would run under other values (another priority), worked out
// as the change would work them and written nowhere: what a change does to the promises, said
// before it is made. Only those that would still run are given.
func (e *Engine) ClocksAt(ctx context.Context, v *base.Viewer, id int64, values map[string]any) ([]Clock, error) {
	c := e.Catalog()
	o := c.ByName["case"]
	for name, value := range values {
		f := o.Field(name)
		if f == nil || f.Type == "picklist" && !slices.ContainsFunc(f.Values, func(x base.Value) bool { return x.Active && x.Value == value }) {
			return nil, refuse(400, "%v is not a value of the case's %s.", value, name)
		}
	}
	if _, err := e.Get(ctx, v, "case", id, []string{"id"}); err != nil {
		return nil, err
	}
	was, err := e.StoredRow(ctx, c, v, o, id)
	if err != nil {
		return nil, err
	}
	now := map[string]any{}
	for k, x := range was {
		now[k] = x
	}
	for k, x := range values {
		now[k] = x
	}
	is := category(stageFor(c, now["stage_id"]))
	paused, out := is == "pending" || is == "on_hold", []Clock{}
	if is == "solved" || is == "closed" {
		return out, nil
	}
	p, err := e.fit(ctx, e.DB(), c, now, was)
	if err != nil {
		return nil, err
	}
	hours, err := hoursOf(ctx, e.DB(), p, now["business_hours_id"])
	if err != nil {
		return nil, err
	}
	k, err := base.OpenHoursOf(ctx, e.DB(), hours)
	if err != nil {
		return nil, err
	}
	at, had := e.Now().UTC(), map[string]bool{}
	err = base.Each(ctx, e.DB(), `SELECT metric, started_at, used_minutes, running_since_at, met_at IS NOT NULL FROM sla_timer WHERE case_id = ? ORDER BY id`, []any{id}, func(r *sql.Rows) error {
		var x Clock
		var running sql.NullString
		var met bool
		if err := r.Scan(&x.Metric, &x.Started, &x.Used, &running, &met); err != nil {
			return err
		}
		had[x.Metric] = true
		target, ok := p.target(x.Metric)
		if met || !ok {
			return nil
		}
		x.Target, x.Rule = target, p.name
		x.counted(k, !p.hours.Valid)
		if running.Valid {
			due := k.Add(instant(running.String), time.Duration(target-x.Used)*time.Minute)
			x.Used += minutes(k.Between(instant(running.String), at))
			x.Due, x.Breached = due.Format(base.Stamp), due.Before(at)
		} else {
			x.Stopped = true
		}
		x.Left = target - x.Used
		out = append(out, x)
		return nil
	})
	for _, metric := range []string{"first_reply", "resolution"} {
		target, ok := p.target(metric)
		if !ok || had[metric] || metric == "first_reply" && now["first_replied_at"] != nil {
			continue
		}
		x := Clock{Metric: metric, Target: target, Started: at.Format(base.Stamp), Left: target, Stopped: paused, Rule: p.name}
		x.counted(k, !p.hours.Valid)
		if !paused {
			x.Due = k.Add(at, time.Duration(target)*time.Minute).Format(base.Stamp)
		}
		out = append(out, x)
	}
	return out, err
}

// Rated is a customer's answer to "How did we do?" on a case.
type Rated struct {
	Good   bool   `json:"is_good"`
	Remark string `json:"remark"`
	At     string `json:"answered_at"`
}

// Ratings are the answers a case's customer gave, and those on the cases merged into it, oldest first, for someone who may read the case.
func (e *Engine) Ratings(ctx context.Context, v *base.Viewer, id int64) ([]Rated, error) {
	if _, err := e.Get(ctx, v, "case", id, []string{"id"}); err != nil {
		return nil, err
	}
	out := []Rated{}
	err := base.Each(ctx, e.DB(), `SELECT score >= 4, remark, answered_at FROM csat WHERE case_id IN (SELECT ?1 UNION ALL SELECT id FROM support_case WHERE merged_into_id = ?1) AND answered_at IS NOT NULL ORDER BY id`, []any{id}, func(rows *sql.Rows) error {
		var a Rated
		err := rows.Scan(&a.Good, &a.Remark, &a.At)
		out = append(out, a)
		return err
	})
	return out, err
}

// said is one item to write into a conversation.
type said struct {
	kind, direction, at, body string
	public                    bool
	subject, ref, replyTo     string
	mailbox, delivery         any
	files                     bool
	attached                  string  // JSON: the names and sizes of the files it arrived with
	from                      int64   // the endpoint it is from
	to, cc                    []int64 // and to
}

// say writes an item into a conversation, keeping the thread's count and search, and answers
// its id, or 0 when an item with its ref is already there.
func (w *work) say(conversation int64, s said) (int64, error) {
	var ref, key any
	if s.ref != "" {
		ref, key = s.ref, base.RefKey(s.ref)
		var seen int64
		err := w.Tx.QueryRowContext(w.Ctx, `SELECT id FROM item WHERE ref_key = ? AND ref = ?`, key, ref).Scan(&seen)
		if err == nil {
			return 0, nil
		} else if err != sql.ErrNoRows {
			return 0, err
		}
	}
	public := 0
	if s.public && s.kind != "note" {
		public = 1
	}
	var direction any
	if s.direction != "" {
		direction = s.direction
	}
	if len(s.body) > 32<<10 {
		s.body = s.body[:32<<10]
	}
	// Mail that arrived is kept with when it arrived as well as when its sender says it was
	// written, since that is what a sender can't set.
	var by any
	if s.direction != "in" {
		by = w.Me()
	}
	var id int64
	err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO item (conversation_id, kind, direction, is_public, occurred_at, subject, ref, ref_key, reply_to_ref, mailbox_id, has_attachments,
		delivery, created_by, created_through, created_at, body, attached) VALUES (?, ?, ?, ?, ?, nullif(?, ''), ?, ?, nullif(?, ''), ?, ?, ?, ?, ?, ?, ?, coalesce(nullif(?, ''), '[]')) RETURNING id`,
		conversation, s.kind, direction, public, s.at, s.subject, ref, key, s.replyTo, s.mailbox, s.files, s.delivery, by, w.Through(), w.Now, s.body, s.attached).Scan(&id)
	if err != nil {
		return 0, err
	}
	if err := w.Exec(`UPDATE conversation SET item_count = item_count + 1, last_item_at = max(coalesce(last_item_at, ''), ?) WHERE id = ?`, s.at, conversation); err != nil {
		return 0, err
	}
	if err := w.Exec(`INSERT INTO item_search (rowid, body) SELECT ?, trim(coalesce(nullif(?, ''), c.subject) || ' ' || ?) FROM conversation c WHERE c.id = ?`, id, s.subject, s.body, conversation); err != nil {
		return 0, err
	}
	for role, ends := range map[string][]int64{"from": {s.from}, "to": s.to, "cc": s.cc} {
		for _, end := range ends {
			if end != 0 {
				if err := w.Exec(`INSERT INTO participant (item_id, endpoint_id, role) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, id, end, role); err != nil {
					return 0, err
				}
			}
		}
	}
	w.Events, w.Heard = append(w.Events, base.Event{Object: "activity", ID: id}), append(w.Heard, id)
	return id, nil
}

// address is the endpoint of an email address, made if it is new, with the name last seen.
func (w *work) address(address, name string) (id int64, person sql.NullInt64, blocked bool, err error) {
	err = w.Tx.QueryRowContext(w.Ctx, `INSERT INTO endpoint (kind, address, name, created_at) VALUES ('email', ?, ?, ?)
		ON CONFLICT (kind, address) DO UPDATE SET name = CASE WHEN excluded.name <> '' THEN excluded.name ELSE endpoint.name END RETURNING id, person_id, is_blocked`,
		strings.ToLower(strings.TrimSpace(address)), strings.TrimSpace(name), w.Now).Scan(&id, &person, &blocked)
	return
}

// kase is what the service reads of a case for itself.
type kase struct {
	id, conversation int64
	number, subject  string
	stage            any
	contact, mailbox sql.NullInt64
	merged           sql.NullInt64
	owner, team      sql.NullInt64
	email            string // the customer's: the contact's, else what they gave on a form
	closedAt         sql.NullString
	deleted          bool
}

func (e *Engine) kase(ctx context.Context, q base.Queryer, id int64) (*kase, error) {
	k := &kase{}
	err := q.QueryRowContext(ctx, `SELECT s.id, s.conversation_id, s.number, coalesce(s.subject, ''), s.stage_id, s.contact_id, s.mailbox_id, s.merged_into_id, r.owner_id, r.owner_team_id,
		coalesce(nullif(p.email, ''), s.supplied_email, ''), s.closed_at, r.deleted_at IS NOT NULL
		FROM support_case s JOIN record r ON r.id = s.id LEFT JOIN person p ON p.id = s.contact_id WHERE s.id = ?`, id).Scan(
		&k.id, &k.conversation, &k.number, &k.subject, &k.stage, &k.contact, &k.mailbox, &k.merged, &k.owner, &k.team, &k.email, &k.closedAt, &k.deleted)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return k, err
}

// survivor is the case a merged one was merged into, followed to the one that stays, but
// never into the bin.
func (e *Engine) survivor(ctx context.Context, q base.Queryer, k *kase) (*kase, error) {
	for n := 0; k != nil && k.merged.Valid && n < 10; n++ {
		next, err := e.kase(ctx, q, k.merged.Int64)
		if err != nil || next == nil || next.deleted {
			return k, err
		}
		k = next
	}
	return k, nil
}

// apart says a case was merged into another customer's: what its customer writes stays in its
// own conversation, which the one that stays shows its agents, and never reaches the page of
// the other customer.
func apart(k, survivor *kase) bool {
	return survivor.id != k.id && !(k.contact.Valid && survivor.contact == k.contact)
}

// Said is one item of a case's conversation as the agent's screen draws it.
type Said struct {
	ID       int64           `json:"id"`
	Kind     string          `json:"kind"` // reply (ours, to the customer), customer (theirs), note (internal), moved (where a split took one of theirs)
	Via      string          `json:"via"`  // email, web (the customer's page or a form), flow, or the item's own kind
	Body     string          `json:"body"`
	Doc      any             `json:"doc,omitempty"` // a note's document, where it says more than body
	Subject  any             `json:"subject"`
	At       string          `json:"occurred_at"`
	By       any             `json:"created_by"`
	ByName   any             `json:"created_by.name"`
	Through  any             `json:"through"`
	From     any             `json:"from"`      // an address
	FromName any             `json:"from_name"` // the name last seen with it
	To       []string        `json:"to"`
	Cc       []string        `json:"cc"`
	Mail     string          `json:"mail,omitempty"`   // a reply: sent, waiting, failed, bounced, or none (kept on the case and the customer's page, not mailed)
	System   string          `json:"system,omitempty"` // the mail system a reply went through: google, microsoft, imap, or standin, which mails nobody
	Files    []base.FileInfo `json:"files"`
	Case     int64           `json:"case_id"` // the case whose conversation it is in: another, for a case merged into this one
	Mentions json.RawMessage `json:"mentions"`
	Moved    *CaseRef        `json:"moved_to,omitempty"` // moved: the case it went to, its number only to someone who may read it
}

// Conversation is a page of a case's conversation, oldest first: before an item's id, the
// page before it, and Earlier when there is more.
type Conversation struct {
	Items   []Said `json:"items"`
	Earlier int64  `json:"earlier,omitempty"` // the id to ask before for the page before
}

// CaseConversation is a case's conversation and those of cases merged into it, for someone
// who may read the case: replies, the customer's messages and internal notes, each saying
// which it is.
func (e *Engine) CaseConversation(ctx context.Context, v *base.Viewer, id, before int64, limit int) (*Conversation, error) {
	if _, err := e.Get(ctx, v, "case", id, []string{"id"}); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if before <= 0 {
		before = 1 << 62
	}
	out := &Conversation{Items: []Said{}}
	byID, docs := map[int64]*Said{}, map[int64]string{}
	var order []int64
	err := base.Each(ctx, e.DB(), `SELECT i.id, i.kind, i.direction, i.is_public, i.body, i.doc, nullif(coalesce(i.subject, ''), ''), i.occurred_at, i.created_by, u.name, i.created_through, i.delivery,
		s.id, (SELECT json_group_array(json_object('id', m.user_id, 'name', mu.name)) FROM item_mention m JOIN _user mu ON mu.id = m.user_id WHERE m.item_id = i.id),
		(SELECT g.kind FROM mailbox b JOIN connection n ON n.id = b.connection_id JOIN integration g ON g.id = n.integration_id WHERE b.id = i.mailbox_id)
		FROM conversation_link l JOIN support_case s ON s.conversation_id = l.conversation_id JOIN item i ON i.conversation_id = l.conversation_id LEFT JOIN _user u ON u.id = i.created_by
		WHERE l.record_id = ? AND l.reason = 'case' AND i.id < ? ORDER BY i.id DESC LIMIT ?`, []any{id, before, limit + 1}, func(rows *sql.Rows) error {
		var s Said
		var kind string
		var direction, delivery, system, doc sql.NullString
		var public bool
		var mentions string
		if err := rows.Scan(&s.ID, &kind, &direction, &public, &s.Body, &doc, &s.Subject, &s.At, &s.By, &s.ByName, &s.Through, &delivery, &s.Case, &mentions, &system); err != nil {
			return err
		}
		s.Mentions, s.To, s.Cc, s.Files = json.RawMessage(mentions), []string{}, []string{}, []base.FileInfo{}
		switch {
		case kind == "note" || !public:
			s.Kind, s.Via = "note", "note"
		case direction.String == "in":
			s.Kind, s.Via = "customer", map[string]string{"email": "email", "form": "web"}[kind]
		default:
			s.Kind, s.Via, s.Mail = "reply", "email", cmp.Or(delivery.String, "none")
			if s.Mail != "none" {
				s.System = system.String
			}
			if s.Through != nil && strings.HasPrefix(base.Str(s.Through), "flow") {
				s.Via = "flow"
			}
		}
		if s.Via == "" {
			s.Via = kind
		}
		if len(order) < limit {
			order = append(order, s.ID)
		} else {
			out.Earlier = order[len(order)-1]
		}
		byID[s.ID] = &s
		if doc.Valid {
			docs[s.ID] = doc.String
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for item, doc := range docs {
		if byID[item].Doc, err = e.RichFor(ctx, v, doc); err != nil {
			return nil, err
		}
		if markdown, ok := byID[item].Doc.(string); ok {
			byID[item].Body, byID[item].Doc = markdown, nil
		}
	}
	lines, err := e.movedLines(ctx, v, id, out.Earlier, before, byID)
	if err != nil || len(order) == 0 {
		out.Items = lines
		return out, err
	}
	ids := base.Ints(order)
	if err := base.Each(ctx, e.DB(), fmt.Sprintf(`SELECT p.item_id, p.role, ep.address, ep.name FROM participant p JOIN endpoint ep ON ep.id = p.endpoint_id WHERE p.item_id IN (%s)`, ids), nil, func(rows *sql.Rows) error {
		var item int64
		var role, address, name string
		if err := rows.Scan(&item, &role, &address, &name); err != nil {
			return err
		}
		s := byID[item]
		switch role {
		case "from":
			s.From, s.FromName = address, name
		case "to":
			s.To = append(s.To, address)
		case "cc":
			s.Cc = append(s.Cc, address)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if err := base.Each(ctx, e.DB(), fmt.Sprintf(`SELECT f.item_id, f.id, f.record_id, f.name, f.size, f.media_type, f.created_at FROM file f WHERE f.item_id IN (%s) ORDER BY f.id`, ids), nil, func(rows *sql.Rows) error {
		var item int64
		var f base.FileInfo
		if err := rows.Scan(&item, &f.ID, &f.Record, &f.Name, &f.Size, &f.Type, &f.At); err != nil {
			return err
		}
		f.Inline = base.Inline(f.Type)
		byID[item].Files = append(byID[item].Files, f)
		return nil
	}); err != nil {
		return nil, err
	}
	for i := len(order) - 1; i >= 0; i-- {
		out.Items = append(out.Items, *byID[order[i]])
	}
	out.Items = append(out.Items, lines...)
	slices.SortFunc(out.Items, func(a, b Said) int { return cmp.Compare(a.ID, b.ID) })
	return out, nil
}

// Submission is what the reply box sends: a reply to the customer or an internal note (or
// neither, for only a status or fields), the status to submit as, fields to change, and the
// saved reply whose steps to apply, all in one act.
type Submission struct {
	Kind     string         `json:"kind"` // reply, note, or empty
	Body     base.Prose     `json:"body"`
	Cc       []string       `json:"cc"`
	Files    []int64        `json:"file_ids"` // files already on the case, sent with a reply
	Mentions []int64        `json:"mentions"` // colleagues named in a note
	Passes   bool           `json:"passes"`   // a note said on its issues too, for those who mend it
	Status   string         `json:"status"`   // open, pending, on_hold, solved, or a stage's name or id; empty: as it is
	Values   map[string]any `json:"values"`
	Was      map[string]any `json:"was"`
	Macro    int64          `json:"macro_id"`
}

// Submitted is what a submission did: the item it wrote and, for a reply, how it reaches the
// customer, in a sentence.
type Submitted struct {
	Item int64  `json:"item_id,omitempty"`
	Mail string `json:"mail,omitempty"` // waiting: it goes out by mail through the outbox; none: kept on the case and the customer's page only
	Says string `json:"mail_says,omitempty"`
}

// Submit answers a case: the reply or note, the status, the saved reply's fields, tags and
// assignment, and any other fields, in one transaction, or none of it.
func (e *Engine) Submit(ctx context.Context, v *base.Viewer, id int64, s Submission) (*Submitted, error) {
	s.Body, s.Kind = base.Prose(strings.TrimSpace(string(s.Body))), strings.TrimSpace(s.Kind)
	switch {
	case v == nil || v.ID == 0:
		return nil, refuse(403, "Only someone signed in answers a case.")
	case s.Kind != "" && s.Kind != "reply" && s.Kind != "note":
		return nil, &base.Error{Status: 400, Fields: []base.FieldError{{Field: "kind", Text: "Send a reply or a note."}}}
	case s.Kind != "" && s.Body == "":
		return nil, &base.Error{Status: 400, Fields: []base.FieldError{{Field: "body", Text: "Write the " + s.Kind + "."}}}
	case s.Kind == "reply" && strings.HasPrefix(string(s.Body), `{"`) && json.Valid([]byte(s.Body)):
		return nil, &base.Error{Status: 400, Fields: []base.FieldError{{Field: "body", Text: "A reply is plain text."}}}
	case s.Kind == "reply" && len(s.Body) > 32<<10:
		return nil, &base.Error{Status: 400, Fields: []base.FieldError{{Field: "body", Text: "Keep it under 32 KB."}}}
	case s.Kind == "" && s.Status == "" && len(s.Values) == 0 && s.Macro == 0:
		return nil, refuse(400, "Write a reply or a note, or pick a status.")
	case s.Kind != "reply" && (len(s.Cc) > 0 || len(s.Files) > 0):
		return nil, refuse(400, "Only a reply has copies and files.")
	case s.Kind != "note" && len(s.Mentions) > 0:
		return nil, refuse(400, "Only a note mentions colleagues.")
	case len(s.Cc) > 10 || len(s.Files) > 10 || len(s.Mentions) > 20:
		return nil, refuse(400, "Copy 10 people, send 10 files and mention 20 colleagues at most.")
	}
	for i, address := range s.Cc {
		if s.Cc[i] = strings.ToLower(strings.TrimSpace(address)); !base.EmailForm.MatchString(s.Cc[i]) {
			return nil, &base.Error{Status: 400, Fields: []base.FieldError{{Field: "cc", Text: address + " is not an email address."}}}
		}
	}
	if s.Passes {
		if s.Kind != "note" {
			return nil, refuse(400, "Only a note goes to those who mend it.")
		}
		if err := e.MayPass(ctx, v, tracker, id); err != nil {
			return nil, err
		}
	}
	got := &Submitted{}
	err := e.write(ctx, v, func(w *work) error {
		w.Join()
		_, row, err := w.Mine("case", id)
		if err != nil {
			return err
		}
		k, err := e.kase(w.Ctx, w.Tx, id)
		if err != nil {
			return err
		}
		if k.merged.Valid {
			return refuse(409, "This case was merged into another: answer it there.")
		}
		values := map[string]any{}
		var tags []string
		if s.Macro != 0 {
			m, err := e.macro(w.Ctx, w.Tx, v, s.Macro)
			if err != nil {
				return err
			}
			for _, a := range m.Actions {
				switch a.Do {
				case "set":
					for k, x := range a.Values {
						values[k] = x
					}
				case "tag":
					tags = append(tags, a.Tag)
				case "assign":
					if a.User != nil {
						values["owner_id"] = *a.User
					}
					if a.Team != nil {
						values["owner_team_id"] = *a.Team
						if a.User == nil {
							values["owner_id"] = nil
						}
					}
				}
			}
		}
		for k, x := range s.Values {
			values[k] = x
		}
		// A case is New only until someone answers it; one that is taken or given is Open by its own step.
		if s.Status == "" && category(stageFor(w.C, row["stage_id"])) == "new" && s.Kind == "reply" {
			s.Status = "open"
		}
		if s.Status != "" {
			st, err := statusFor(w.C, row["stage_id"], s.Status)
			if err != nil {
				return err
			}
			values["stage_id"] = st.ID
		}
		switch s.Kind {
		case "note":
			if got.Item, err = w.noted(k, s.Body, s.Mentions); err != nil {
				return err
			}
			if s.Passes {
				if err := w.PassOn(tracker, got.Item, s.Body, id); err != nil {
					return err
				}
			}
		case "reply":
			if got.Item, got.Mail, got.Says, err = w.reply(k, "", string(s.Body), s.Cc, s.Files, "case_reply"); err != nil {
				return err
			}
			if err := w.weReplied(id); err != nil {
				return err
			}
		}
		if s.Kind != "" {
			if err := w.Exec(`UPDATE record SET last_activity_at = ? WHERE id = ?`, w.Now, id); err != nil {
				return err
			}
		}
		if len(values) > 0 {
			if err := w.Update("case", id, values, s.Was); err != nil {
				return err
			}
		}
		for _, t := range tags {
			if err := e.Tag(w.Ctx, v, "case", id, t); err != nil {
				return err
			}
		}
		w.Events = append(w.Events, base.Event{Object: "case", ID: id})
		return nil
	})
	return got, err
}

// noted puts a colleague's note on a case, and tells those who follow it.
func (w *work) noted(k *kase, words base.Prose, mentions []int64) (int64, error) {
	item, err := w.note(k, words, mentions)
	if err != nil {
		return 0, err
	}
	return item, w.TellFollowers([]int64{k.id}, "followed", fmt.Sprint("item:", item))
}

func (w *work) note(k *kase, words base.Prose, mentions []int64) (int64, error) {
	body, err := w.Reads(words)
	if err != nil {
		return 0, err
	}
	if len(body.Text) > 32<<10 {
		return 0, &base.Error{Status: 400, Fields: []base.FieldError{{Field: "body", Text: "Keep it under 32 KB."}}}
	}
	item, err := w.say(k.conversation, said{kind: "note", at: w.Now, body: body.Text})
	if err != nil {
		return 0, err
	}
	return item, w.Takes(item, body, mentions, []int64{k.id})
}

// reply writes our reply into a case's conversation and, where a mailbox is connected and the
// customer has an address, puts it in the outbox to go from the address the case came in on,
// threaded under the customer's last message, with the link to their page.
func (w *work) reply(k *kase, subject, body string, cc []string, files []int64, purpose string) (int64, string, string, error) {
	box, address, err := w.e.mailboxFor(w.Ctx, w.Tx, k)
	if err != nil {
		return 0, "", "", err
	}
	for _, f := range files {
		var on int64
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT record_id FROM file WHERE id = ?`, f).Scan(&on); err != nil || on != k.id {
			return 0, "", "", base.CmpErr(base.Ignore(err, sql.ErrNoRows), &base.Error{Status: 400, Fields: []base.FieldError{{Field: "file_ids", Text: "Send files that are on this case."}}})
		}
	}
	var to, copies []int64
	if k.email != "" {
		end, _, _, err := w.address(k.email, "")
		if err != nil {
			return 0, "", "", err
		}
		to = []int64{end}
	}
	for _, a := range cc {
		end, _, _, err := w.address(a, "")
		if err != nil {
			return 0, "", "", err
		}
		copies = append(copies, end)
	}
	var lastIn string
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT coalesce((SELECT ref FROM item WHERE conversation_id = ? AND direction = 'in' AND ref IS NOT NULL ORDER BY id DESC LIMIT 1), '')`,
		k.conversation).Scan(&lastIn); err != nil {
		return 0, "", "", err
	}
	s := said{kind: "email", direction: "out", public: true, at: w.Now, body: body, replyTo: lastIn, to: to, cc: copies, files: len(files) > 0}
	mail, says := "none", "Not sent by mail: it is kept on the case and shown on the customer's page."
	stranger, allowed := false, true
	opted := false
	if purpose != "case_reply" && k.email != "" {
		if stranger, allowed, err = w.e.automatic(w.Ctx, w.Tx, k.email); err != nil {
			return 0, "", "", err
		}
		if opted, err = w.e.optedOut(w.Ctx, w.Tx, k.email); err != nil {
			return 0, "", "", err
		}
		allowed = allowed && !opted
	}
	switch {
	case box == 0:
		says = "Not sent by mail, since no mailbox is connected: it is kept on the case and shown on the customer's page."
	case k.email == "":
		says = "Not sent by mail, since the customer has no address: it is kept on the case and shown on their page."
	case opted:
		says = "Not sent by mail, since the customer asked for no automatic mail: it is kept on the case and shown on their page."
	case !allowed:
		says = "Not sent by mail, since the address was sent an automatic mail today and has not written back: it is kept on the case and shown on their page."
	default:
		s.mailbox, s.delivery, mail = box, "waiting", "waiting"
		s.ref = "rfc822:" + base.MessageID(address)
		from, _, _, err := w.address(address, "")
		if err != nil {
			return 0, "", "", err
		}
		s.from, says = from, "Goes out by mail from "+address+" within a minute."
	}
	item, err := w.say(k.conversation, s)
	if err != nil || box == 0 || k.email == "" || !allowed {
		return item, mail, says, err
	}
	link, err := w.e.link("request", k.id)
	if err != nil {
		return 0, "", "", err
	}
	if stranger {
		subject, body = "Your request", fmt.Sprintf("We have your request #%s and will answer it here.", k.number)
	}
	subject = cmp.Or(subject, "Re: "+cmp.Or(k.subject, "Your request"))
	if !strings.Contains(subject, "[#"+k.number+"]") {
		subject += " [#" + k.number + "]"
	}
	if err := w.Carries(files); err != nil {
		return 0, "", "", err
	}
	raw, _ := json.Marshal(files)
	ccs, _ := json.Marshal(cc)
	err = w.Exec(`INSERT INTO outbox (purpose, mailbox_id, user_id, to_addresses, cc_addresses, subject, body, file_ids, reply_to_ref, item_id, created_at, send_at)
		VALUES (?, ?, ?, json_array(?), ?, ?, ?, ?, nullif(?, ''), ?, ?, ?)`, purpose, box, w.Me(), k.email, string(ccs), subject,
		w.e.Addressed(body)+"\n\n--\nView this request online: "+link, string(raw), lastIn, item, w.Now, w.Now)
	return item, mail, says, err
}

// helpPath is a link to the help center as a reply keeps it: a path, never an address, since
// where the CRM is reached is known only when the reply is shown or sent.
var helpPath = regexp.MustCompile(`(^|[\s(])(/help/[^\s<>"]*[^\s<>".,;:!?)])`)

// Addressed is a reply's words with each help center path made a whole address at the CRM's
// public one: what a customer's mail and their page show.
func (e *Engine) Addressed(body string) string {
	return helpPath.ReplaceAllString(body, "${1}"+strings.TrimSuffix(e.URL, "/")+"${2}")
}

// mailboxFor is the mailbox a case's mail goes through and its address: the one it came in
// on, else a connected support mailbox of its team, else any connected support mailbox; 0
// when none is connected. A stand-in mails nobody, so it answers only the cases that came in
// through it: a customer is never told mail will come that no real mailbox would send.
func (e *Engine) mailboxFor(ctx context.Context, q base.Queryer, k *kase) (int64, string, error) {
	var id int64
	var address string
	err := q.QueryRowContext(ctx, `SELECT m.id, m.address FROM mailbox m JOIN connection n ON n.id = m.connection_id JOIN integration g ON g.id = n.integration_id
		WHERE m.kind = 'support' AND m.is_active = 1 AND n.state = 'connected' AND (g.kind != 'standin' OR ? OR m.id IS ?)
		ORDER BY m.id = ? DESC, m.team_id IS ? DESC, m.id LIMIT 1`, e.StandIn != nil && e.StandIn.Real, k.mailbox, k.mailbox.Int64, k.team).Scan(&id, &address)
	return id, address, base.Ignore(err, sql.ErrNoRows)
}

// weReplied keeps when we last and first answered a case, and meets the clocks a reply meets.
func (w *work) weReplied(id int64) error {
	var replied, policy, first any
	err := w.Tx.QueryRowContext(w.Ctx, `SELECT first_replied_at, sla_policy_id FROM support_case WHERE id = ?`, id).Scan(&replied, &policy)
	if err != nil {
		return err
	}
	if replied == nil {
		if first, err = w.e.workMinutes(w.Ctx, w.Tx, id, policy, nil, w.Now); err != nil {
			return err
		}
	}
	if err := w.Exec(`UPDATE support_case SET agent_replied_at = ?1, first_replied_at = coalesce(first_replied_at, ?1), first_reply_minutes = coalesce(first_reply_minutes, ?2) WHERE id = ?3`,
		w.Now, first, id); err != nil {
		return err
	}
	return w.e.finish(w.Ctx, w.Tx, id, "first_reply", "next_reply")
}

// answeredThere is what a reply written in the mailbox itself does to its case, as one written
// here does: its clocks are met, and a New case is Open.
func (w *work) answeredThere(k *kase) error {
	if err := w.weReplied(k.id); err != nil || category(stageFor(w.C, k.stage)) != "new" {
		return err
	}
	return w.open(k)
}

// open makes a case Open.
func (w *work) open(k *kase) error {
	st, err := statusFor(w.C, k.stage, "open")
	if err != nil {
		return err
	}
	return w.Update("case", k.id, map[string]any{"stage_id": st.ID}, nil)
}

// customerWrote is what a customer's message does to their case: when they last wrote, a
// clock for our next reply, and a case that waited on them, or was solved, is open again.
func (w *work) customerWrote(k *kase) error {
	if err := w.Exec(`UPDATE support_case SET customer_replied_at = ? WHERE id = ?`, w.Now, k.id); err != nil {
		return err
	}
	var policyID sql.NullInt64
	var own any
	var running int
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT sla_policy_id, business_hours_id, (SELECT count(*) FROM sla_timer WHERE case_id = ?1 AND metric = 'next_reply' AND met_at IS NULL) FROM support_case WHERE id = ?1`,
		k.id).Scan(&policyID, &own, &running); err != nil {
		return err
	}
	p, err := w.e.policyByID(w.Ctx, w.Tx, w.C, policyID)
	if err != nil {
		return err
	}
	if target, ok := p.target("next_reply"); ok && running == 0 {
		hours, err := hoursOf(w.Ctx, w.Tx, p, own)
		if err != nil {
			return err
		}
		cal, err := base.OpenHoursOf(w.Ctx, w.Tx, hours)
		if err != nil {
			return err
		}
		if err := w.e.startTimer(w.Ctx, w.Tx, cal, k.id, p.id, "next_reply", target, w.e.Now().UTC(), false); err != nil {
			return err
		}
	}
	switch category(stageFor(w.C, k.stage)) {
	case "pending", "on_hold", "solved":
		if err := w.open(k); err != nil {
			return err
		}
	}
	w.Events = append(w.Events, base.Event{Object: "case", ID: k.id})
	return w.e.soonest(w.Ctx, w.Tx, k.id)
}

// MergeCase folds one case into another the viewer may change: both conversations are kept,
// the one merged is closed and points at the one that stays, whose conversation now shows
// both, and each says so in a note.
func (e *Engine) MergeCase(ctx context.Context, v *base.Viewer, lose, keep int64) error {
	if lose == keep {
		return refuse(400, "A case can't be merged into itself.")
	}
	return e.write(ctx, v, func(w *work) error {
		w.Join()
		_, kept, err := w.Mine("case", keep)
		if err != nil {
			return err
		}
		_, row, err := w.Mine("case", lose)
		if err != nil {
			return err
		}
		a, err := e.kase(w.Ctx, w.Tx, lose)
		if err != nil {
			return err
		}
		b, err := e.kase(w.Ctx, w.Tx, keep)
		if err != nil {
			return err
		}
		if a.merged.Valid || b.merged.Valid {
			return refuse(409, "One of these was already merged into another case.")
		}
		closed, err := statusFor(w.C, row["stage_id"], "closed")
		if err != nil {
			return err
		}
		if err := w.Exec(`UPDATE support_case SET merged_into_id = ? WHERE id = ?`, keep, lose); err != nil {
			return err
		}
		if err := w.Update("case", lose, map[string]any{"stage_id": closed.ID}, nil); err != nil {
			return err
		}
		// The case that stays keeps the higher priority of the two: folding an urgent case into a high one never lowers it.
		if p := w.C.ByName["case"].Field("priority"); p.Rank(row["priority"]) > p.Rank(kept["priority"]) {
			if err := w.Update("case", keep, map[string]any{"priority": p.Values[p.Rank(row["priority"])].Value}, nil); err != nil {
				return err
			}
		}
		if err := w.Exec(`INSERT INTO conversation_link (conversation_id, record_id, reason, created_at, created_by) VALUES (?, ?, 'case', ?, ?)
			ON CONFLICT (conversation_id, record_id) DO UPDATE SET reason = 'case'`, a.conversation, keep, w.Now, w.Me()); err != nil {
			return err
		}
		for _, x := range []struct {
			on   *kase
			text string
		}{{a, "Merged into #" + strings.TrimLeft(b.number, "0") + "."}, {b, "#" + strings.TrimLeft(a.number, "0") + " was merged into this case."}} {
			if _, err := w.say(x.on.conversation, said{kind: "note", at: w.Now, body: x.text}); err != nil {
				return err
			}
		}
		if err := w.Rebind(lose, keep); err != nil {
			return err
		}
		if err := w.Exec(`INSERT INTO field_history (record_id, event, old_value, changed_at, changed_by, through) VALUES (?, 'merged', ?, ?, ?, ?)`,
			keep, fmt.Sprint(lose, " ", a.number), w.Now, w.Me(), w.Through()); err != nil {
			return err
		}
		w.Events = append(w.Events, base.Event{Object: "case", ID: lose}, base.Event{Object: "case", ID: keep})
		return nil
	})
}

// CaseView is one of the queue's views, with how many cases are in it for the viewer.
type CaseView struct {
	Name  string `json:"name"` // mine, unassigned, skills, open, breaching, fixed, solved
	Label string `json:"label"`
	Count int64  `json:"count"`
}

var caseViews = [][2]string{{"mine", "Mine"}, {"unassigned", "Unassigned"}, {"skills", "My skills"}, {"open", "All open"}, {"breaching", "At risk"}, {"solved", "Recently solved"}}

// atRisk is how soon a promise runs out for its case to be at risk.
const atRisk = 4 * time.Hour

// queue is a view's query, through the builder, so it holds only what the viewer may read; with
// a team, only that team's cases. Its cases come in two runs: those with a clock running, late
// first and then soonest to run out, then the rest, those waiting longest first. My skills are
// the cases nobody has yet that need skills, all of which the viewer holds.
func (e *Engine) queue(ctx context.Context, v *base.Viewer, view string, team int64) ([2]base.Query, error) {
	open := base.Filter{Field: "is_closed", Op: "=", Value: false}
	q := base.Query{Object: "case", Filters: []base.Filter{open}}
	switch view {
	case "mine":
		q.Scope = "mine"
	case "unassigned":
		if q.Filters = append(q.Filters, base.Filter{Field: "owner_id", Op: "blank", Value: nil}); team == 0 {
			q.Scope = "my_teams"
		}
	case "skills":
		ids, err := e.skilled(ctx, v)
		if err != nil {
			return [2]base.Query{}, err
		}
		q.Filters = append(q.Filters, base.Filter{Field: "owner_id", Op: "blank", Value: nil}, base.Filter{Field: "id", Op: "in", Value: ids})
	case "open":
	case "breaching":
	case "fixed":
		q.Filters = append(q.Filters, base.Filter{Field: "fix", Op: "=", Value: "out"})
	case "solved":
		q.Filters = []base.Filter{{Field: "solved_at", Op: "=", Value: "last_7_days"}, {Field: "merged_into_id", Op: "blank", Value: nil}}
	default:
		return [2]base.Query{}, refuse(400, "A view of cases is mine, unassigned, skills, open, breaching, fixed or solved.")
	}
	if team != 0 {
		q.Filters = append(q.Filters, base.Filter{Field: "owner_team_id", Op: "=", Value: team})
	}
	if view == "solved" {
		return [2]base.Query{{}, {Object: "case", Filters: q.Filters, Sort: []string{"-solved_at"}}}, nil
	}
	timed, untimed := q, q
	timed.Filters = append(slices.Clone(q.Filters), base.Filter{Field: "sla_due_at", Op: "not_blank", Value: nil})
	timed.Sort = []string{"sla_due_at"}
	untimed.Filters = append(slices.Clone(q.Filters), base.Filter{Field: "sla_due_at", Op: "blank", Value: nil})
	untimed.Sort = []string{"updated_at"}
	if view == "breaching" {
		timed.Filters = append(timed.Filters, base.Filter{Field: "sla_due_at", Op: "<", Value: e.Now().Add(atRisk).UTC().Format(base.Stamp)})
		return [2]base.Query{timed, {}}, nil
	}
	return [2]base.Query{timed, untimed}, nil
}

// CaseViews are the queue's views with their counts, of one team's cases when team is given.
// My skills is there for someone who holds a skill, and Fix is out while there is a case in it.
func (e *Engine) CaseViews(ctx context.Context, v *base.Viewer, team int64) ([]CaseView, error) {
	out, views := []CaseView{}, caseViews
	if e.Catalog().ByName["case"].Field("fix") != nil {
		views = slices.Insert(slices.Clone(views), len(views)-1, [2]string{"fixed", "Fix is out"})
	}
	for _, view := range views {
		if view[0] == "skills" && (v == nil || e.Exists(ctx, e.DB(), `SELECT 1 FROM user_skill WHERE user_id = ?`, v.ID) != nil) {
			continue
		}
		runs, err := e.queue(ctx, v, view[0], team)
		if err != nil {
			return nil, err
		}
		one := CaseView{Name: view[0], Label: view[1]}
		for _, q := range runs {
			if q.Object == "" {
				continue
			}
			t, err := e.Totals(ctx, v, q, nil, "")
			if err != nil {
				return nil, err
			}
			one.Count += t.Count
		}
		if view[0] == "fixed" && one.Count == 0 {
			continue
		}
		out = append(out, one)
	}
	return out, nil
}

// CaseFields are what the queue lists of each case.
var CaseFields = []string{"number", "subject", "priority", "stage_id", "contact_id", "account_id", "owner_id", "owner_team_id", "sla_due_at", "updated_at", "solved_at", "customer_replied_at"}

// CaseQueue is a page of a view's cases, of one team's when team is given, with the fields asked
// (CaseFields unless said), and with them what was last said, the skills each needs and what it
// waits for. Next carries which run it is in.
func (e *Engine) CaseQueue(ctx context.Context, v *base.Viewer, view string, team int64, fields []string, after string, limit int) (*base.Page, error) {
	runs, err := e.queue(ctx, v, view, team)
	if err != nil {
		return nil, err
	}
	last := len(fields) == 0 || slices.Contains(fields, "said")
	if len(fields) == 0 {
		fields = CaseFields
	}
	fields = slices.DeleteFunc(slices.Clone(fields), func(f string) bool { return f == "said" })
	run, rest, _ := strings.Cut(after, ":")
	start, _ := strconv.Atoi(run)
	if start < 0 || start > 1 || after != "" && run == "" {
		return nil, refuse(400, "That page is no longer there: start the list again.")
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	out := &base.Page{Records: []map[string]any{}}
	for i := start; i < 2 && len(out.Records) < limit; i, rest = i+1, "" {
		q := runs[i]
		if q.Object == "" {
			continue
		}
		q.Fields, q.After, q.Limit = fields, rest, limit-len(out.Records)
		page, err := e.List(ctx, v, q)
		if err != nil {
			return nil, err
		}
		out.Records = append(out.Records, page.Records...)
		if page.Next != "" {
			out.Next = fmt.Sprint(i, ":", page.Next)
			break
		}
		if i == 0 && runs[1].Object != "" && len(out.Records) >= limit {
			out.Next = "1:"
		}
	}
	if last {
		if err := e.routedRows(ctx, out); err != nil {
			return nil, err
		}
		return out, e.said(ctx, v, out)
	}
	return out, nil
}

// clocks gives each case of a page the clock the queue draws, the one the case itself draws:
// clock_left, the counted time its soonest promise has left, clock_in_hours, whether that time
// is open hours only, and, while that one runs, clock_minutes, the promise's
// length, so its ring empties against it. A case with only clock_left waits on the customer,
// and the queue draws it held.
func (e *Engine) clocks(ctx context.Context, page *base.Page, fields []string) error {
	if !slices.Contains(fields, "sla_due_at") {
		return nil
	}
	at := map[int64]map[string]any{}
	var ids []string
	for _, r := range page.Records {
		at[r["id"].(int64)] = r
		ids = append(ids, fmt.Sprint(r["id"]))
	}
	if len(ids) == 0 {
		return nil
	}
	type clock struct {
		id, left, target int64
		metric           string
		running          sql.NullString
		hours            sql.NullInt64
	}
	var all []clock
	if err := base.Each(ctx, e.DB(), `SELECT t.case_id, t.target_minutes - t.used_minutes, t.target_minutes, t.metric, t.running_since_at, `+countsIn+` FROM sla_timer t JOIN support_case k ON k.id = t.case_id
		LEFT JOIN sla_policy p ON p.id = t.sla_policy_id
		WHERE t.met_at IS NULL AND t.case_id IN (`+strings.Join(ids, ",")+`) AND (t.due_at = k.sla_due_at OR (k.sla_due_at IS NULL AND t.running_since_at IS NULL))
		ORDER BY t.case_id, t.target_minutes - t.used_minutes DESC`, nil,
		func(rows *sql.Rows) error {
			var c clock
			err := rows.Scan(&c.id, &c.left, &c.target, &c.metric, &c.running, &c.hours)
			all = append(all, c)
			return err
		}); err != nil {
		return err
	}
	now := e.Now().UTC()
	for _, c := range all {
		if c.running.Valid {
			k, err := base.OpenHoursOf(ctx, e.DB(), c.hours)
			if err != nil {
				return err
			}
			c.left -= minutes(k.Between(instant(c.running.String), now))
			at[c.id]["clock_minutes"] = c.target
		}
		at[c.id]["clock_left"], at[c.id]["clock_metric"], at[c.id]["clock_in_hours"] = c.left, c.metric, c.hours.Valid
	}
	return nil
}

// quoting is where a mail goes on to what it answers: the line that says who wrote, or the first quoted line.
var quoting = regexp.MustCompile(`^(>|On .+ wrote:$)`)

// articlePath is the path an article put into a reply carries after its title.
var articlePath = regexp.MustCompile(`:? ?/help/[^\s<>"]+`)

// firstWords are a message's own first words on one line, without what it quotes or the path of an article put in.
func firstWords(body string) string {
	var lines []string
	for _, line := range strings.Split(articlePath.ReplaceAllString(body, ""), "\n") {
		if line = strings.TrimSpace(line); quoting.MatchString(line) {
			break
		} else if line != "" {
			lines = append(lines, line)
		}
	}
	return wholeWords(strings.Join(lines, " "), 160)
}

// wholeWords is the start of words, at most so many letters and ending on a whole word: what is
// cut is said by an ellipsis, never by half a word.
func wholeWords(words string, most int) string {
	letters := []rune(words)
	if len(letters) <= most {
		return words
	}
	cut := string(letters[:most-1])
	if at := strings.LastIndex(cut, " "); at > len(cut)/2 {
		cut = cut[:at]
	}
	return strings.TrimRight(cut, " ,;:.") + "…"
}

// said gives each case of a queue's page the last thing its customer and we said to each
// other, so a case is weighed without opening it: said, its first words; said_by, the one of
// us who wrote it (nothing when the customer did); said_at, when. A note is the team's own and
// never part of it. A case nobody has answered says what its customer told us as it was made,
// unless that is hidden from the viewer.
func (e *Engine) said(ctx context.Context, v *base.Viewer, page *base.Page) error {
	at := map[int64]map[string]any{}
	var ids []string
	for _, r := range page.Records {
		at[r["id"].(int64)] = r
		ids = append(ids, fmt.Sprint(r["id"]))
	}
	if len(ids) == 0 {
		return nil
	}
	told := e.Access.Field(v, e.Catalog().ByName["case"].Field("description")) != "hidden"
	return base.Each(ctx, e.DB(), `SELECT k.id, i.id IS NOT NULL, coalesce(i.body, k.description, ''), u.name, coalesce(i.occurred_at, r.created_at)
		FROM support_case k JOIN record r ON r.id = k.id
		LEFT JOIN item i ON i.id = (SELECT x.id FROM item x WHERE x.conversation_id = k.conversation_id AND x.is_public = 1 ORDER BY x.occurred_at DESC, x.id DESC LIMIT 1)
		LEFT JOIN _user u ON u.id = i.created_by AND i.direction IS NOT 'in' WHERE k.id IN (`+strings.Join(ids, ",")+`)`, nil, func(rows *sql.Rows) error {
		var id int64
		var item bool
		var body, when string
		var by any
		if err := rows.Scan(&id, &item, &body, &by, &when); err != nil {
			return err
		}
		if words := firstWords(body); words != "" && (item || told) {
			at[id]["said"], at[id]["said_by"], at[id]["said_at"] = words, by, when
		}
		return nil
	})
}

// NextCase is the case after one in a view, its place there and how many there are: what
// "Next" opens. With after 0, the view's first. Here is the place of the case asked after (0
// when it has left the view) and Previous the case before it.
type NextCase struct {
	ID       int64  `json:"id"` // 0: none after it
	Position int    `json:"position"`
	Count    int    `json:"count"`
	Here     int    `json:"here"`
	Previous int64  `json:"previous_id"`
	Number   string `json:"number,omitempty"` // the next one's, for Send to say where it goes
}

// NextCase passes over the cases in seen: those already worked on in this run through the
// view, which a status that keeps them in it would otherwise bring round again.
func (e *Engine) NextCase(ctx context.Context, v *base.Viewer, view string, team, after int64, seen []int64) (*NextCase, error) {
	var ids []int64
	for page, cursor := 0, ""; page < 10; page++ {
		got, err := e.CaseQueue(ctx, v, view, team, []string{"id"}, cursor, 200)
		if err != nil {
			return nil, err
		}
		for _, r := range got.Records {
			ids = append(ids, r["id"].(int64))
		}
		if cursor = got.Next; cursor == "" {
			break
		}
	}
	at := slices.Index(ids, after)
	out := &NextCase{Count: len(ids), Here: at + 1}
	if at > 0 {
		out.Previous = ids[at-1]
	}
	for i := at + 1; i < len(ids); i++ {
		if !slices.Contains(seen, ids[i]) {
			out.ID, out.Position = ids[i], i+1
			break
		}
	}
	if out.ID != 0 {
		next, err := e.Get(ctx, v, "case", out.ID, []string{"number"})
		if err != nil {
			return nil, err
		}
		out.Number = base.Str(next["number"])
	}
	return out, nil
}

// slaTick sends each promise's warning and its breach, once each, to the case's owner, or
// with nobody yet, to its team, dated the moment it came true however late the tick ran: a
// breach when the promise ran out, a warning when it came that close, so the bell's time is
// the time the case itself says. It never works out a due time: that was written when the
// case last changed.
func (e *Engine) slaTick(ctx context.Context, j *base.Job) error {
	j.Next = e.Now().Add(time.Minute)
	now := e.Stamp()
	type due struct {
		timer, record int64
		breach        bool
		owner, team   sql.NullInt64
		at, metric    string
	}
	var all []due
	if err := base.Each(ctx, e.DB(), `SELECT t.id, t.case_id, t.due_at <= ?1, r.owner_id, r.owner_team_id, t.metric,
		  CASE WHEN t.due_at <= ?1 THEN t.due_at ELSE max(strftime('%Y-%m-%dT%H:%M:%SZ', t.due_at, '-' || coalesce(p.warning_minutes, 30) || ' minutes'), t.running_since_at) END
		FROM sla_timer t JOIN record r ON r.id = t.case_id
		LEFT JOIN sla_policy p ON p.id = t.sla_policy_id
		WHERE t.due_at IS NOT NULL AND t.met_at IS NULL AND r.deleted_at IS NULL
		  AND (t.due_at <= ?1 AND t.breached_at IS NULL OR t.warned_at IS NULL AND t.breached_at IS NULL AND strftime('%Y-%m-%dT%H:%M:%SZ', t.due_at, '-' || coalesce(p.warning_minutes, 30) || ' minutes') <= ?1)
		ORDER BY t.due_at LIMIT 200`, []any{now}, func(rows *sql.Rows) error {
		var d due
		err := rows.Scan(&d.timer, &d.record, &d.breach, &d.owner, &d.team, &d.metric, &d.at)
		all = append(all, d)
		return err
	}); err != nil {
		return err
	}
	return e.write(ctx, nil, func(w *work) error {
		for _, d := range all {
			at := "warning"
			if d.breach {
				at = "breach"
			}
			kind, once := "sla_"+at, fmt.Sprintf("sla_timer:%d:%s", d.timer, at)
			people := []int64{d.owner.Int64}
			if !d.owner.Valid {
				var err error
				if people, err = w.IDs(`SELECT u.id FROM _user_group g JOIN _user u ON u.id = g.user_id WHERE g.group_id = ? AND u.gone_at IS NULL`, d.team.Int64); err != nil {
					return err
				}
			}
			if err := w.StartFlows("response_time", w.C.ByName["case"], d.record, fmt.Sprintf("%d:%s", d.timer, at), map[string]any{"metric": d.metric, "warning": !d.breach}, nil, func(own any) bool {
				on := own.(*ResponseTime)
				return on.Warning != d.breach && (on.Metric == "" || on.Metric == d.metric)
			}); err != nil {
				return err
			}
			for _, p := range people {
				if err := w.Notify(p, kind, d.record, once); err != nil {
					return err
				}
				if err := w.Exec(`UPDATE notification SET created_at = ? WHERE user_id = ? AND once = ?`, d.at, p, once); err != nil {
					return err
				}
			}
			if !d.breach {
				if err := w.Exec(`UPDATE sla_timer SET warned_at = ? WHERE id = ?`, now, d.timer); err != nil {
					return err
				}
				continue
			}
			if err := w.Exec(`UPDATE sla_timer SET breached_at = due_at WHERE id = ?`, d.timer); err != nil {
				return err
			}
			if err := e.soonest(w.Ctx, w.Tx, d.record); err != nil {
				return err
			}
			w.Events = append(w.Events, base.Event{Object: "case", ID: d.record})
		}
		return nil
	})
}

// slaAgain works every unfinished clock out again, a slice at a time, after the promises or
// the hours changed: each case is fitted to its policy again and its clocks follow. A job
// about a schedule works out only the clocks that count in it.
func (e *Engine) slaAgain(ctx context.Context, j *base.Job) error {
	until := time.Now().Add(base.Slice)
	c := e.Catalog()
	o := c.ByName["case"]
	return e.write(ctx, nil, func(w *work) error {
		for time.Now().Before(until) {
			var next int64
			if err := w.Tx.QueryRowContext(ctx, `SELECT t.case_id FROM sla_timer t JOIN support_case k ON k.id = t.case_id LEFT JOIN sla_policy p ON p.id = t.sla_policy_id
				WHERE t.met_at IS NULL AND t.case_id > ?1 AND (?2 = '' OR `+countsIn+` = CAST(?2 AS INTEGER)) ORDER BY t.case_id LIMIT 1`, j.Progress["after"], j.About).Scan(&next); err != nil {
				j.Done = err == sql.ErrNoRows
				return base.Ignore(err, sql.ErrNoRows)
			}
			row, err := w.Row(o, next, "")
			if err != nil {
				return err
			}
			policy, due, err := e.clockCase(ctx, w.Tx, c, next, row, row, false)
			if err != nil {
				return err
			}
			if err := w.Exec(`UPDATE support_case SET sla_policy_id = ?, sla_due_at = ? WHERE id = ?`, policy, due, next); err != nil {
				return err
			}
			w.Events = append(w.Events, base.Event{Object: "case", ID: next})
			j.Progress["after"] = next
		}
		return nil
	})
}

// upkeep is the service's daily work at a quiet hour: a case solved some days ago is closed;
// held mail older than 14 days and sent mail older than 30 go.
func (e *Engine) upkeep(ctx context.Context, j *base.Job) error {
	c := e.Catalog()
	var days int
	if err := e.DB().QueryRowContext(ctx, `SELECT case_close_days FROM company`).Scan(&days); err != nil {
		return err
	}
	var solved []any
	for _, p := range c.Pipelines {
		for _, st := range p.Stages {
			if p.Object == "case" && st.Category == "solved" {
				solved = append(solved, st.ID)
			}
		}
	}
	system := &base.Viewer{Admin: true, Through: "upkeep"}
	if len(solved) > 0 {
		page, err := e.List(ctx, system, base.Query{Object: "case", Fields: []string{"id", "stage_id"}, Filters: []base.Filter{{Field: "stage_id", Op: "in", Value: solved},
			{Field: "solved_at", Op: "<", Value: e.Now().AddDate(0, 0, -days).UTC().Format(base.Stamp)}}, Sort: []string{"solved_at"}, Limit: 100})
		if err != nil {
			return err
		}
		for _, r := range page.Records {
			st, err := statusFor(c, r["stage_id"], "closed")
			if err != nil {
				return err
			}
			if err := e.Update(ctx, system, "case", r["id"].(int64), map[string]any{"stage_id": st.ID}, nil); err != nil {
				return err
			}
		}
		if len(page.Records) == 100 {
			return nil
		}
	}
	if _, err := e.DB().ExecContext(ctx, `DELETE FROM suspended_mail WHERE received_at < ?`, e.Now().AddDate(0, 0, -14).UTC().Format(base.Stamp)); err != nil {
		return err
	}
	j.Next = e.Quiet(c, e.Now().Add(time.Hour))
	return nil
}
