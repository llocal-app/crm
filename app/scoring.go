package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/llocal-app/crm/base/app"
	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/engine"
)

// Lead scoring: points for what a person's fields hold and for what they did, set in Setup,
// summed as each person's score by a job in slices, and what earned it told when asked.

// activities are what each kind of activity rule counts: the rows that point at the person.
// A reply is mail from the person kept in the CRM; a meeting one with them that has ended.
var activities = map[string]string{"joined_campaign": "campaign_member.person_id", "submitted_form": "form_submission.record_id", "had_activity": "conversation_link.record_id", "replied": "replied", "booked": "met"}

type scoreRule struct {
	ID       int64   `json:"id"`
	Name     string  `json:"name"`
	Criteria *string `json:"criteria"`
	Activity *string `json:"activity"`
	Points   int64   `json:"points"`
	Active   bool    `json:"is_active"`
}

func (s scoreRule) points() base.PointRule {
	p := base.PointRule{ID: s.ID, Name: s.Name, Points: s.Points}
	if s.Criteria != nil {
		p.Criteria = *s.Criteria
	} else if s.Activity != nil {
		p.Each = activities[*s.Activity]
	}
	return p
}

func scoreRules(ctx context.Context, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) ([]scoreRule, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, name, criteria, activity, points, is_active FROM score_rule ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rules := []scoreRule{}
	for rows.Next() {
		var s scoreRule
		if err := rows.Scan(&s.ID, &s.Name, &s.Criteria, &s.Activity, &s.Points, &s.Active); err != nil {
			return nil, err
		}
		rules = append(rules, s)
	}
	return rules, rows.Err()
}

func active(rules []scoreRule) []base.PointRule {
	var out []base.PointRule
	for _, s := range rules {
		if s.Active {
			out = append(out, s.points())
		}
	}
	return out
}

// scoreJob is one slice of keeping every person's score; once it has reached the last, it
// starts again in an hour.
func scoreJob(e *engine.Engine, db *sql.DB) func(context.Context, *base.Job) error {
	return func(ctx context.Context, j *base.Job) error {
		rules, err := scoreRules(ctx, db)
		if err != nil {
			return err
		}
		last, done, err := e.Tally(ctx, "person", "score", active(rules), j.Progress["after"], time.Now().Add(150*time.Millisecond))
		j.Progress["after"] = last
		if done {
			j.Progress["after"], j.Next = 0, e.Now().Add(time.Hour)
		}
		return err
	}
}

// score is a person's score, its word (Hot, Warm or Cold, from where the company set them to
// begin), and what earned it, as far as the reader may be told.
func (a *api) score(v *base.Viewer, r *http.Request) (any, error) {
	object := r.PathValue("object")
	o, err := a.e.Catalog().Object(object)
	if err != nil {
		return nil, err
	}
	if !a.Sees(v, o, "score") {
		return nil, &base.Error{Status: http.StatusNotFound, Text: o.Plural + " have no score you may see."}
	}
	got, err := a.e.Get(r.Context(), v, object, app.ID(r), []string{"score"})
	if err != nil {
		return nil, err
	}
	rules, err := scoreRules(r.Context(), a.DB)
	if err != nil {
		return nil, err
	}
	earned, err := a.e.Earned(r.Context(), v, object, app.ID(r), active(rules))
	if err != nil {
		return nil, err
	}
	type reason struct {
		Name   string `json:"name"`
		Points int64  `json:"points"`
	}
	reasons := []reason{}
	for _, s := range rules {
		if n := earned[s.ID]; n != 0 {
			reasons = append(reasons, reason{s.Name, n})
		}
	}
	slices.SortStableFunc(reasons, func(x, y reason) int { return int(y.Points - x.Points) })
	score := int64(number(got["score"]))
	warm, hot, err := a.bands(r.Context())
	word := map[bool]string{true: "Hot", false: map[bool]string{true: "Warm", false: "Cold"}[score >= warm]}[score >= hot]
	return map[string]any{"score": score, "rating": word, "reasons": reasons}, err
}

// bands are where a score turns Warm and Hot.
func (a *api) bands(ctx context.Context) (warm, hot int64, err error) {
	err = a.DB.QueryRowContext(ctx, `SELECT score_warm, score_hot FROM company`).Scan(&warm, &hot)
	return
}

func (a *api) scoring(v *base.Viewer, r *http.Request) (any, error) {
	if !v.Admin {
		return nil, &base.Error{Status: http.StatusForbidden, Text: "Only an Admin changes Setup."}
	}
	rules, err := scoreRules(r.Context(), a.DB)
	if err != nil {
		return nil, err
	}
	warm, hot, err := a.bands(r.Context())
	return map[string]any{"rules": rules, "activities": []string{"joined_campaign", "submitted_form", "had_activity", "replied", "booked"}, "warm": warm, "hot": hot}, err
}

type sentRule struct {
	scoreRule
	Active *bool `json:"is_active"`
}

// checked are rules as sent, ready to be worked out; a rule that is neither a formula nor
// an activity the CRM counts is refused.
func checked(rules []sentRule) ([]base.PointRule, error) {
	var out []base.PointRule
	for _, s := range rules {
		_, known := activities[deref(s.Activity)]
		if s.Name == "" || (s.Criteria == nil) == (s.Activity == nil) || s.Activity != nil && !known {
			return nil, &base.Error{Status: http.StatusBadRequest, Text: "A rule has a name and either criteria or an activity: joined_campaign, submitted_form, had_activity, replied or booked."}
		}
		out = append(out, s.points())
	}
	return out, nil
}

// spread is how the leads would fall across scores under the rules sent, saved or not: what
// a change would do, before it is made. A rule switched off earns nothing.
func (a *api) spread(v *base.Viewer, r *http.Request) (any, error) {
	var in struct {
		Rules []sentRule `json:"rules"`
	}
	if err := app.Sent(r, &in); err != nil {
		return nil, err
	}
	rules, err := checked(in.Rules)
	if err != nil {
		return nil, err
	}
	for i, s := range in.Rules {
		if s.Active != nil && !*s.Active {
			rules[i] = base.PointRule{}
		}
	}
	return a.e.Spread(r.Context(), v, "lead", rules)
}

// saveScoring sets the scoring rules, the whole list, and where Warm and Hot begin when
// given, and has every score worked out again.
func (a *api) saveScoring(v *base.Viewer, r *http.Request) (any, error) {
	var in struct {
		Rules []sentRule `json:"rules"`
		Warm  *int64     `json:"warm"`
		Hot   *int64     `json:"hot"`
	}
	if err := app.Sent(r, &in); err != nil {
		return nil, err
	}
	if !v.Admin {
		return nil, &base.Error{Status: http.StatusForbidden, Text: "Only an Admin changes Setup."}
	}
	check, err := checked(in.Rules)
	if err != nil {
		return nil, err
	}
	if err := a.e.CheckRules("person", check); err != nil {
		return nil, err
	}
	if (in.Warm == nil) != (in.Hot == nil) || in.Warm != nil && (*in.Warm < 1 || *in.Hot <= *in.Warm || *in.Hot > 100000) {
		return nil, &base.Error{Status: http.StatusBadRequest, Text: "Warm begins above nothing, and Hot above Warm."}
	}
	err = a.e.Atomic(r.Context(), v, func(ctx context.Context, tx *sql.Tx) error {
		was, err := scoringNow(ctx, tx)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM score_rule`); err != nil {
			return err
		}
		for _, s := range in.Rules {
			if _, err := tx.ExecContext(ctx, `INSERT INTO score_rule (name, criteria, activity, points, is_active) VALUES (?, ?, ?, ?, ?)`, s.Name, s.Criteria, s.Activity, s.Points, s.Active == nil || *s.Active); err != nil {
				return err
			}
		}
		if in.Warm != nil {
			if _, err := tx.ExecContext(ctx, `UPDATE company SET score_warm = ?, score_hot = ?`, *in.Warm, *in.Hot); err != nil {
				return err
			}
		}
		now, err := scoringNow(ctx, tx)
		if err != nil {
			return err
		}
		if fmt.Sprint(was) != fmt.Sprint(now) {
			detail, _ := json.Marshal(map[string]any{"was": was, "now": now})
			if _, err := tx.ExecContext(ctx, `INSERT INTO setup_audit (changed_at, user_id, through, area, operation, target, detail) VALUES (?, nullif(?, 0), nullif(?, ''), 'scoring', 'changed', 'score_rule', ?)`,
				a.e.Now().UTC().Format(time.RFC3339), v.ID, v.Through, string(detail)); err != nil {
				return err
			}
		}
		return a.e.Queue(ctx, tx, "score", "", a.e.Now())
	})
	return nil, err
}

// scoringNow is what lead scoring is set to, as the audit keeps it: where Warm and Hot
// begin, and each rule in a line.
func scoringNow(ctx context.Context, tx *sql.Tx) (map[string]any, error) {
	var warm, hot int64
	if err := tx.QueryRowContext(ctx, `SELECT score_warm, score_hot FROM company`).Scan(&warm, &hot); err != nil {
		return nil, err
	}
	rules := []string{}
	rows, err := tx.QueryContext(ctx, `SELECT name || ' · ' || points FROM score_rule ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r string
		if err := rows.Scan(&r); err != nil {
			return nil, err
		}
		rules = append(rules, r)
	}
	return map[string]any{"warm": warm, "hot": hot, "rules": rules}, rows.Err()
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
