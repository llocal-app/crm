package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/formula"
	"github.com/llocal-app/crm/base/i18n"
)

// Routing: what Zendesk calls skills-based and omnichannel routing, and Salesforce Omni-Channel
// with skills and capacity. A skill is a value of a kind (Language: Spanish); a person holds
// some; a case needs some, given by routing rules, by hand or by a flow. Wherever a case is given
// out in turn, only the team's people who are here, may work cases they own, hold every skill it
// needs and are under their most open cases at once are in the turn: in turn after whoever had
// the last, or to whoever has fewest open. With nobody, the case waits with its team, saying
// why, and the tick gives it out as soon as someone can take it, dropping its optional skills
// once their minutes are up.

// Skill is one value of a kind of skill. People are who hold it, for an Admin.
type Skill struct {
	ID     int64   `json:"id"`
	Type   int64   `json:"skill_type_id"`
	Name   string  `json:"name"`
	Active bool    `json:"is_active"`
	People []int64 `json:"people,omitempty"`
}

// SkillType is a kind of skill, with its skills in their order.
type SkillType struct {
	ID     int64   `json:"id"`
	Name   string  `json:"name"`
	Active bool    `json:"is_active"`
	Skills []Skill `json:"skills"`
}

// Skills are the kinds of skill and their skills, retired ones too: what a case's chips and a
// rule's picker name. Everyone signed in reads them; who holds each is given only to an Admin.
func (e *Engine) Skills(ctx context.Context, v *base.Viewer) ([]SkillType, error) {
	if v == nil {
		return nil, base.Refusing(403, i18n.T("routing.sign_in", "Sign in to read the skills."))
	}
	return e.skills(ctx, e.DB(), v.Admin)
}

func (e *Engine) skills(ctx context.Context, q base.Queryer, holders bool) ([]SkillType, error) {
	out := []SkillType{}
	at := map[int64]int{}
	if err := base.Each(ctx, q, `SELECT id, name, is_active FROM skill_type ORDER BY position, id`, nil, func(rows *sql.Rows) error {
		k := SkillType{Skills: []Skill{}}
		err := rows.Scan(&k.ID, &k.Name, &k.Active)
		at[k.ID] = len(out)
		out = append(out, k)
		return err
	}); err != nil {
		return nil, err
	}
	where := map[int64][2]int{}
	if err := base.Each(ctx, q, `SELECT id, skill_type_id, name, is_active FROM skill ORDER BY position, id`, nil, func(rows *sql.Rows) error {
		var s Skill
		if err := rows.Scan(&s.ID, &s.Type, &s.Name, &s.Active); err != nil {
			return err
		}
		k := at[s.Type]
		where[s.ID] = [2]int{k, len(out[k].Skills)}
		out[k].Skills = append(out[k].Skills, s)
		return nil
	}); err != nil || !holders {
		return out, err
	}
	return out, base.Each(ctx, q, `SELECT s.skill_id, s.user_id FROM user_skill s JOIN _user u ON u.id = s.user_id WHERE u.gone_at IS NULL ORDER BY u.name COLLATE NOCASE`, nil, func(rows *sql.Rows) error {
		var skill, user int64
		if err := rows.Scan(&skill, &user); err != nil {
			return err
		}
		x := where[skill]
		out[x[0]].Skills[x[1]].People = append(out[x[0]].Skills[x[1]].People, user)
		return nil
	})
}

// Load is a person as routing weighs them: their skills, their most open cases at once
// (nil: no limit), how many they have open, and whether they are away.
type Load struct {
	ID       int64   `json:"id"`
	Skills   []int64 `json:"skills"`
	MostOpen *int64  `json:"most_open"`
	Open     int64   `json:"open"`
	Away     bool    `json:"is_away"`
}

// Routing is all of Setup's Skills page and what People shows of each person: the skills with
// who holds them, the rules, and everyone's skills, limit and load. For an Admin.
type Routing struct {
	Skills []SkillType   `json:"skills"`
	Rules  []RoutingRule `json:"rules"`
	People []Load        `json:"people"`
}

func (e *Engine) Routing(ctx context.Context, v *base.Viewer) (*Routing, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return nil, err
	}
	out := &Routing{People: []Load{}}
	var err error
	if out.Skills, err = e.skills(ctx, e.DB(), true); err != nil {
		return nil, err
	}
	if out.Rules, err = e.rules(ctx, e.DB()); err != nil {
		return nil, err
	}
	open := e.openStages(e.Catalog())
	return out, base.Each(ctx, e.DB(), `SELECT u.id, coalesce(s.is_away, 0), s.most_open, (SELECT json_group_array(skill_id) FROM user_skill WHERE user_id = u.id),
		(SELECT count(*) FROM record r JOIN support_case k ON k.id = r.id WHERE r.owner_id = u.id AND r.deleted_at IS NULL AND k.stage_id IN (`+base.Ints(open)+`))
		FROM _user u LEFT JOIN user_setting s ON s.user_id = u.id WHERE u.gone_at IS NULL ORDER BY u.name COLLATE NOCASE`, nil, func(rows *sql.Rows) error {
		var h Load
		var held string
		var most sql.NullInt64
		if err := rows.Scan(&h.ID, &h.Away, &most, &held, &h.Open); err != nil {
			return err
		}
		if most.Valid {
			h.MostOpen = &most.Int64
		}
		if err := json.Unmarshal([]byte(held), &h.Skills); err != nil {
			return err
		}
		out.People = append(out.People, h)
		return nil
	})
}

// openStages are the case statuses that are open: neither Solved nor Closed.
func (e *Engine) openStages(c *base.Catalog) []int64 {
	out := []int64{0}
	for _, p := range c.Pipelines {
		for _, st := range p.Stages {
			if p.Object == "case" && st.Category != "solved" && st.Category != "closed" {
				out = append(out, st.ID)
			}
		}
	}
	return out
}

// SkillTypeSpec is a kind of skill as Setup saves it: a new one, or with ID a change to one.
type SkillTypeSpec struct {
	ID     int64  `json:"id,omitempty"`
	Name   string `json:"name"`
	Active *bool  `json:"is_active,omitempty"`
}

// SaveSkillType makes a kind of skill, renames one, or retires or brings back one. For an Admin.
func (e *Engine) SaveSkillType(ctx context.Context, v *base.Viewer, in SkillTypeSpec) (int64, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return 0, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 80 {
		return 0, base.RefusingOn("name", i18n.T("routing.type_name", "A kind of skill needs a name, of 80 characters at most."))
	}
	id := in.ID
	err := e.write(ctx, v, func(w *work) error {
		var err error
		if id == 0 {
			var res sql.Result
			if res, err = w.Tx.ExecContext(w.Ctx, `INSERT INTO skill_type (name, position, created_at) VALUES (?, (SELECT coalesce(max(position), 0) + 1 FROM skill_type), ?)`, name, w.Now); err == nil {
				id, _ = res.LastInsertId()
			}
		} else {
			err = w.one(w.Tx.ExecContext(w.Ctx, `UPDATE skill_type SET name = ?, is_active = coalesce(?, is_active) WHERE id = ?`, name, in.Active, id))
		}
		if err != nil && strings.Contains(err.Error(), "UNIQUE") {
			return base.RefusingOn("name", i18n.T("routing.type_taken", "Another kind of skill has this name."))
		} else if err != nil {
			return err
		}
		w.Events = append(w.Events, base.Event{Object: "routing", ID: 0})
		return w.Audit("skill", map[bool]string{true: "made", false: "changed"}[in.ID == 0], name, map[string]any{"is_active": in.Active})
	})
	return id, err
}

// one is a write that must have changed a row: a 404 when the row asked for is not there.
func (w *work) one(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return base.Refusing(404, i18n.T("routing.not_there", "That isn’t there any more. Read the page again."))
	}
	return nil
}

// SkillSpec is a skill as Setup saves it: its kind, its name, whether it is in use, and with
// People everyone who holds it, ticked from the skill.
type SkillSpec struct {
	ID     int64    `json:"id,omitempty"`
	Type   int64    `json:"skill_type_id"`
	Name   string   `json:"name"`
	Active *bool    `json:"is_active,omitempty"`
	People *[]int64 `json:"people,omitempty"`
}

// SaveSkill makes a skill of a kind, renames one, retires or brings back one, and with People
// says who holds it. For an Admin.
func (e *Engine) SaveSkill(ctx context.Context, v *base.Viewer, in SkillSpec) (int64, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return 0, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 80 {
		return 0, base.RefusingOn("name", i18n.T("routing.skill_name", "A skill needs a name, of 80 characters at most."))
	}
	id := in.ID
	err := e.write(ctx, v, func(w *work) error {
		var err error
		if id == 0 {
			if e.Exists(w.Ctx, w.Tx, `SELECT 1 FROM skill_type WHERE id = ? AND is_active = 1`, in.Type) != nil {
				return base.RefusingOn("skill_type_id", i18n.T("routing.pick_type", "Pick a kind of skill that is in use."))
			}
			var res sql.Result
			if res, err = w.Tx.ExecContext(w.Ctx, `INSERT INTO skill (skill_type_id, name, position, created_at) VALUES (?1, ?2, (SELECT coalesce(max(position), 0) + 1 FROM skill WHERE skill_type_id = ?1), ?3)`, in.Type, name, w.Now); err == nil {
				id, _ = res.LastInsertId()
			}
		} else {
			err = w.one(w.Tx.ExecContext(w.Ctx, `UPDATE skill SET name = ?, is_active = coalesce(?, is_active) WHERE id = ?`, name, in.Active, id))
		}
		if err != nil && strings.Contains(err.Error(), "UNIQUE") {
			return base.RefusingOn("name", i18n.T("routing.skill_taken", "This kind already has a skill of that name."))
		} else if err != nil {
			return err
		}
		if in.People != nil {
			for _, p := range *in.People {
				if e.Exists(w.Ctx, w.Tx, `SELECT 1 FROM _user WHERE id = ? AND gone_at IS NULL`, p) != nil {
					return base.RefusingOn("people", i18n.T("routing.no_person", "Someone ticked is no longer in the CRM. Read the page again."))
				}
			}
			if err := w.Exec(`DELETE FROM user_skill WHERE skill_id = ? AND user_id NOT IN (`+base.Ints(append([]int64{0}, *in.People...))+`)`, id); err != nil {
				return err
			}
			for _, p := range *in.People {
				if err := w.Exec(`INSERT INTO user_skill (user_id, skill_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, p, id); err != nil {
					return err
				}
			}
		}
		w.Events = append(w.Events, base.Event{Object: "routing", ID: 0})
		if err := e.Queue(w.Ctx, w.Tx, "route", "", w.e.Now()); err != nil {
			return err
		}
		return w.Audit("skill", map[bool]string{true: "made", false: "changed"}[in.ID == 0], name, map[string]any{"is_active": in.Active, "people": in.People})
	})
	return id, err
}

// PersonRouting is what routing knows of one person that an Admin sets: the skills they hold,
// and the most open cases they are given at once (nil: no limit).
type PersonRouting struct {
	Skills   []int64 `json:"skills"`
	MostOpen *int64  `json:"most_open"`
}

// SetPersonRouting sets a person's skills and their most open cases at once. For an Admin.
func (e *Engine) SetPersonRouting(ctx context.Context, v *base.Viewer, user int64, in PersonRouting) error {
	if err := base.OnlyAdmin(v); err != nil {
		return err
	}
	if in.MostOpen != nil && (*in.MostOpen < 1 || *in.MostOpen > 999) {
		return base.RefusingOn("most_open", i18n.T("routing.most_open", "Most open cases at once is a number from 1 to 999, or blank for no limit."))
	}
	return e.write(ctx, v, func(w *work) error {
		var name string
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT name FROM _user WHERE id = ? AND gone_at IS NULL`, user).Scan(&name); err != nil {
			return base.CmpErr(base.Ignore(err, sql.ErrNoRows), base.Refusing(404, i18n.T("routing.no_such_person", "That person isn’t in the CRM.")))
		}
		for _, s := range in.Skills {
			if e.Exists(w.Ctx, w.Tx, `SELECT 1 FROM skill WHERE id = ?`, s) != nil {
				return base.RefusingOn("skills", i18n.T("routing.no_skill", "One of those skills isn’t there any more. Read the page again."))
			}
		}
		if err := w.Exec(`DELETE FROM user_skill WHERE user_id = ? AND skill_id NOT IN (`+base.Ints(append([]int64{0}, in.Skills...))+`)`, user); err != nil {
			return err
		}
		for _, s := range in.Skills {
			if err := w.Exec(`INSERT INTO user_skill (user_id, skill_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, user, s); err != nil {
				return err
			}
		}
		if err := w.Exec(`INSERT INTO user_setting (user_id, most_open, updated_at) VALUES (?, ?, ?)
			ON CONFLICT (user_id) DO UPDATE SET most_open = excluded.most_open, updated_at = excluded.updated_at`, user, in.MostOpen, w.Now); err != nil {
			return err
		}
		w.Events = append(w.Events, base.Event{Object: "routing", ID: 0})
		if err := e.Queue(w.Ctx, w.Tx, "route", "", w.e.Now()); err != nil {
			return err
		}
		return w.Audit("routing", "changed", name, map[string]any{"skills": in.Skills, "most_open": in.MostOpen})
	})
}

// RuleSkill is a skill a routing rule gives: required, or with Minutes wanted only for so long.
type RuleSkill struct {
	Skill   int64 `json:"skill"`
	Minutes int64 `json:"minutes,omitempty"`
}

// RoutingRule is when a case needs which skills: a condition on the case, as a flow's If.
type RoutingRule struct {
	ID       int64       `json:"id,omitempty"`
	Name     string      `json:"name"`
	Criteria string      `json:"criteria"`
	Skills   []RuleSkill `json:"skills"`
	Active   bool        `json:"is_active"`
}

// routingRule is a routing rule read and parsed: nil criteria where the catalog no longer fits it,
// which leaves it passed over until it is fixed.
type routingRule struct {
	RoutingRule
	criteria *base.Formula
}

func (e *Engine) rules(ctx context.Context, q base.Queryer) ([]RoutingRule, error) {
	out := []RoutingRule{}
	err := base.Each(ctx, q, `SELECT id, name, criteria, skills, is_active FROM routing_rule ORDER BY position, id`, nil, func(rows *sql.Rows) error {
		var r RoutingRule
		var skills string
		if err := rows.Scan(&r.ID, &r.Name, &r.Criteria, &skills, &r.Active); err != nil {
			return err
		}
		out = append(out, r)
		return json.Unmarshal([]byte(skills), &out[len(out)-1].Skills)
	})
	return out, err
}

func (e *Engine) routingRules(ctx context.Context, q base.Queryer, c *base.Catalog) ([]routingRule, error) {
	all, err := e.rules(ctx, q)
	var out []routingRule
	for _, r := range all {
		if !r.Active {
			continue
		}
		parsed, err := c.Formula(r.Criteria, base.Place{Object: "case", Gives: base.Checkbox})
		if err == nil {
			out = append(out, routingRule{r, parsed})
		}
	}
	return out, err
}

// SaveRoutingRule makes a routing rule, or with an id changes one. For an Admin.
func (e *Engine) SaveRoutingRule(ctx context.Context, v *base.Viewer, in RoutingRule) (int64, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return 0, err
	}
	var bad []base.FieldError
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 120 {
		bad = append(bad, base.FieldError{Field: "name", Text: i18n.T("routing.rule_name", "A rule needs a name, of 120 characters at most.").String()})
	}
	if strings.TrimSpace(in.Criteria) == "" {
		bad = append(bad, base.FieldError{Field: "criteria", Text: i18n.T("routing.rule_when", "Say which cases it is for.").String()})
	} else if _, err := e.Catalog().Formula(in.Criteria, base.Place{Object: "case", Gives: base.Checkbox}); err != nil {
		bad = append(bad, base.FieldError{Field: "criteria", Text: err.Error()})
	}
	if len(in.Skills) == 0 || len(in.Skills) > 20 {
		bad = append(bad, base.FieldError{Field: "skills", Text: i18n.T("routing.rule_skills", "A rule gives from 1 to 20 skills.").String()})
	}
	seen := map[int64]bool{}
	for i, s := range in.Skills {
		if seen[s.Skill] || s.Minutes < 0 || s.Minutes > 10080 || e.Exists(ctx, e.DB(), `SELECT 1 FROM skill WHERE id = ? AND is_active = 1`, s.Skill) != nil {
			bad = append(bad, base.FieldError{Field: fmt.Sprint("skills.", i), Text: i18n.T("routing.rule_skill", "Each skill once, in use, required or wanted for up to a week of minutes.").String()})
		}
		seen[s.Skill] = true
	}
	if len(bad) > 0 {
		return 0, &base.Error{Status: 400, Fields: bad}
	}
	skills, _ := json.Marshal(in.Skills)
	id := in.ID
	err := e.write(ctx, v, func(w *work) error {
		var err error
		if id == 0 {
			var res sql.Result
			if res, err = w.Tx.ExecContext(w.Ctx, `INSERT INTO routing_rule (name, criteria, skills, is_active, position, created_at, created_by, updated_at)
				VALUES (?, ?, ?, ?, (SELECT coalesce(max(position), 0) + 1 FROM routing_rule), ?, ?, ?)`, name, in.Criteria, string(skills), in.Active, w.Now, w.Me(), w.Now); err == nil {
				id, _ = res.LastInsertId()
			}
		} else {
			err = w.one(w.Tx.ExecContext(w.Ctx, `UPDATE routing_rule SET name = ?, criteria = ?, skills = ?, is_active = ?, updated_at = ? WHERE id = ?`, name, in.Criteria, string(skills), in.Active, w.Now, id))
		}
		if err != nil && strings.Contains(err.Error(), "UNIQUE") {
			return &base.Error{Status: 400, Fields: []base.FieldError{{Field: "name", Text: i18n.T("routing.rule_taken", "Another rule has this name.").String()}}}
		} else if err != nil {
			return err
		}
		w.Events = append(w.Events, base.Event{Object: "routing", ID: 0})
		return w.Audit("routing", map[bool]string{true: "made", false: "changed"}[in.ID == 0], name, map[string]any{"criteria": in.Criteria, "skills": in.Skills, "is_active": in.Active})
	})
	return id, err
}

// RemoveRoutingRule takes a rule away. The skills it gave stay on their cases. For an Admin.
func (e *Engine) RemoveRoutingRule(ctx context.Context, v *base.Viewer, id int64) error {
	if err := base.OnlyAdmin(v); err != nil {
		return err
	}
	return e.write(ctx, v, func(w *work) error {
		var name string
		if err := w.Tx.QueryRowContext(w.Ctx, `DELETE FROM routing_rule WHERE id = ? RETURNING name`, id).Scan(&name); err != nil {
			return base.CmpErr(base.Ignore(err, sql.ErrNoRows), base.Refusing(404, i18n.T("routing.not_there", "That isn’t there any more. Read the page again.")))
		}
		w.Events = append(w.Events, base.Event{Object: "routing", ID: 0})
		return w.Audit("routing", "removed", name, map[string]any{})
	})
}

// routed writes a line of what routing did into a case's history.
func routed(ctx context.Context, tx *sql.Tx, id int64, v *base.Viewer, at string, what map[string]any) error {
	said, _ := json.Marshal(what)
	var by, through any
	if v != nil && v.ID != 0 {
		by = v.ID
	}
	if v != nil && v.Through != "" {
		through = v.Through
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO field_history (record_id, event, new_value, changed_at, changed_by, through) VALUES (?, 'routing', ?, ?, ?, ?)`, id, string(said), at, by, through)
	return err
}

// ruleSkills are a case's routing rules at work, as it is made or changed: a rule that reads a
// field that changed (or, through a lookup, the lookup) is read again; one that holds gives its
// skills, one that no longer does takes back those it gave. And a case given to someone, with
// another team, or solved, waits no more.
func (e *Engine) ruleSkills(ctx context.Context, tx *sql.Tx, c *base.Catalog, ch *base.Change) error {
	now := e.Stamp()
	if !ch.New && (ch.Values["owner_id"] != nil || ch.Changed("owner_team_id") || ch.Values["solved_at"] != nil) {
		if _, err := tx.ExecContext(ctx, `DELETE FROM case_wait WHERE case_id = ?`, ch.ID); err != nil {
			return err
		}
	}
	if ch.Viewer != nil && ch.Viewer.Through == "import" {
		return nil // a case a move brings across keeps what its own system said, and its history no line of ours
	}
	rules, err := e.routingRules(ctx, tx, c)
	if err != nil {
		return err
	}
	// A field of the case a name reads: its own, or the lookup it reads through.
	reads := func(n formula.Name) bool {
		if len(n.Path) > 0 {
			return ch.Changed(n.Path[0])
		}
		return ch.Changed(n.Field)
	}
	given := map[int64][]int64{}
	var taken []int64
	for _, r := range rules {
		if !ch.New && !slices.ContainsFunc(r.criteria.Names(), reads) {
			continue
		}
		yes, err := r.criteria.Eval(e.OnRow(ctx, tx, c, nil, c.ByName["case"], ch.Values, ch.Old))
		if err != nil {
			continue // a rule that can't be worked out on this case gives nothing, as a promise that can't is passed over
		}
		if yes != true {
			if ch.New {
				continue
			}
			if err := base.Each(ctx, tx, `DELETE FROM case_skill WHERE case_id = ? AND rule_id = ? RETURNING skill_id`, []any{ch.ID, r.ID}, func(rows *sql.Rows) error {
				var s int64
				err := rows.Scan(&s)
				taken = append(taken, s)
				return err
			}); err != nil {
				return err
			}
			continue
		}
		for _, s := range r.Skills {
			var drop any
			if s.Minutes > 0 {
				drop = e.Now().Add(time.Duration(s.Minutes) * time.Minute).UTC().Format(base.Stamp)
			}
			res, err := tx.ExecContext(ctx, `INSERT INTO case_skill (case_id, skill_id, rule_id, drop_at) SELECT ?, id, ?, ? FROM skill WHERE id = ? AND is_active = 1 ON CONFLICT DO NOTHING`, ch.ID, r.ID, drop, s.Skill)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 1 {
				given[r.ID] = append(given[r.ID], s.Skill)
			}
			if drop != nil {
				if err := e.Queue(ctx, tx, "route", "", e.Now().Add(time.Minute)); err != nil {
					return err
				}
			}
		}
	}
	for _, r := range rules {
		if len(given[r.ID]) > 0 {
			if err := routed(ctx, tx, ch.ID, ch.Viewer, now, map[string]any{"given": given[r.ID], "rule": r.ID, "named": r.Name}); err != nil {
				return err
			}
		}
	}
	if len(taken) > 0 {
		return routed(ctx, tx, ch.ID, ch.Viewer, now, map[string]any{"taken": taken})
	}
	return nil
}

// lack is why routing could give a case to nobody: nobody in the team works cases, all who
// do are away, nobody here holds every skill it needs (lacking: those nobody here holds), or all
// who do are full.
type lack struct {
	Reason  string  `json:"waits"`
	Lacking []int64 `json:"lacking"`
}

// pick is whom routing gives a case to in a team: of those who may own cases, are here, hold
// every skill it needs and are under their most open cases at once, the first in turn after
// last, or with fewest the one with fewest open (in turn among those level). Nobody: why.
func (e *Engine) pick(ctx context.Context, q base.Queryer, c *base.Catalog, kase, team int64, how string, last int64) (int64, *lack, error) {
	type member struct {
		id, open int64
		away     bool
		most     sql.NullInt64
		skills   []int64
	}
	var all []*member
	if err := base.Each(ctx, q, `SELECT u.id, coalesce(s.is_away, 0), s.most_open, (SELECT count(*) FROM record r JOIN support_case k ON k.id = r.id
			WHERE r.owner_id = u.id AND r.deleted_at IS NULL AND k.stage_id IN (`+base.Ints(e.openStages(c))+`)), (SELECT json_group_array(skill_id) FROM user_skill WHERE user_id = u.id)
		FROM _user_group g JOIN _user u ON u.id = g.user_id LEFT JOIN user_setting s ON s.user_id = u.id
		WHERE g.group_id = ? AND u.gone_at IS NULL ORDER BY u.id`, []any{team}, func(rows *sql.Rows) error {
		m := &member{}
		var held string
		if err := rows.Scan(&m.id, &m.away, &m.most, &m.open, &held); err != nil {
			return err
		}
		all = append(all, m)
		return json.Unmarshal([]byte(held), &m.skills)
	}); err != nil {
		return 0, nil, err
	}
	var needs []int64
	if err := base.Each(ctx, q, `SELECT skill_id FROM case_skill WHERE case_id = ? ORDER BY skill_id`, []any{kase}, func(rows *sql.Rows) error {
		var s int64
		err := rows.Scan(&s)
		needs = append(needs, s)
		return err
	}); err != nil {
		return 0, nil, err
	}
	o := c.ByName["case"]
	works := func(m *member) (bool, error) {
		them, err := e.People(ctx, m.id)
		if err != nil || them == nil {
			return false, base.Ignore(err, sql.ErrNoRows)
		}
		reach := e.Access.Reach(them, o, true)
		return reach.All || slices.Contains(reach.Users, m.id), nil
	}
	var here []*member
	anyone := false
	for _, m := range all {
		ok, err := works(m)
		if err != nil {
			return 0, nil, err
		}
		anyone = anyone || ok
		if ok && !m.away {
			here = append(here, m)
		}
	}
	switch {
	case !anyone:
		return 0, &lack{"nobody", []int64{}}, nil
	case len(here) == 0:
		return 0, &lack{"away", []int64{}}, nil
	}
	holds := func(m *member, s int64) bool { return slices.Contains(m.skills, s) }
	var skilled []*member
	for _, m := range here {
		if !slices.ContainsFunc(needs, func(s int64) bool { return !holds(m, s) }) {
			skilled = append(skilled, m)
		}
	}
	if len(skilled) == 0 {
		lacking := []int64{}
		for _, s := range needs {
			if !slices.ContainsFunc(here, func(m *member) bool { return holds(m, s) }) {
				lacking = append(lacking, s)
			}
		}
		if len(lacking) == 0 {
			lacking = needs
		}
		return 0, &lack{"skills", lacking}, nil
	}
	free := slices.DeleteFunc(skilled, func(m *member) bool { return m.most.Valid && m.open >= m.most.Int64 })
	if len(free) == 0 {
		return 0, &lack{"full", []int64{}}, nil
	}
	// In turn: the first after whoever had the last, round to the start.
	slices.SortStableFunc(free, func(a, b *member) int { return cmp.Compare(boolInt(a.id <= last), boolInt(b.id <= last)) })
	if how == "fewest" {
		slices.SortStableFunc(free, func(a, b *member) int { return cmp.Compare(a.open, b.open) })
	}
	return free[0].id, nil, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// turn names whose turns a give keeps: a flow's, per team, or a form's.
type turn struct{ flow, form, mailbox int64 }

func (t turn) last(ctx context.Context, q base.Queryer, team int64) (int64, error) {
	var last int64
	var err error
	switch {
	case t.flow != 0:
		err = q.QueryRowContext(ctx, `SELECT coalesce(json_extract(turns, '$."' || ? || '"'), 0) FROM flow WHERE id = ?`, team, t.flow).Scan(&last)
	case t.form != 0:
		err = q.QueryRowContext(ctx, `SELECT coalesce(turn_id, 0) FROM form WHERE id = ?`, t.form).Scan(&last)
	case t.mailbox != 0:
		err = q.QueryRowContext(ctx, `SELECT coalesce(turn_id, 0) FROM mailbox WHERE id = ?`, t.mailbox).Scan(&last)
	}
	return last, base.Ignore(err, sql.ErrNoRows)
}

func (t turn) took(w *work, team, who int64) error {
	switch {
	case t.flow != 0:
		return w.Exec(`UPDATE flow SET turns = json_set(turns, '$."' || ? || '"', ?) WHERE id = ?`, team, who, t.flow)
	case t.form != 0:
		return w.Exec(`UPDATE form SET turn_id = ? WHERE id = ?`, who, t.form)
	case t.mailbox != 0:
		return w.Exec(`UPDATE mailbox SET turn_id = ? WHERE id = ?`, who, t.mailbox)
	}
	return nil
}

// give hands a case to whoever in the team may take it now, with the team, or leaves it
// waiting there, saying why, for the tick to give out once someone can: what a flow's Assign in
// turn, a form's team and a mailbox that gives its cases out do. It answers whom, or 0 and why.
func (w *work) give(id, team int64, how string, t turn) (int64, *lack, error) {
	if !slices.Contains(w.C.ByName["case"].Teams, team) {
		return 0, nil, base.Refusing(400, i18n.T("routing.team_holds_none", "That team can’t hold cases: Setup’s Access says which teams may."))
	}
	last, err := t.last(w.Ctx, w.Tx, team)
	if err != nil {
		return 0, nil, err
	}
	who, why, err := w.e.pick(w.Ctx, w.Tx, w.C, id, team, how, last)
	if err != nil {
		return 0, nil, err
	}
	if who != 0 {
		if err := t.took(w, team, who); err != nil {
			return 0, nil, err
		}
		return who, nil, w.Update("case", id, map[string]any{"owner_id": who, "owner_team_id": team}, nil)
	}
	if err := w.Update("case", id, map[string]any{"owner_id": nil, "owner_team_id": team}, nil); err != nil {
		return 0, nil, err
	}
	return 0, why, w.wait(id, team, how, t, why, true)
}

// wait keeps a case waiting in its team's queue, saying why, and tells its history when that is
// news.
func (w *work) wait(id, team int64, how string, t turn, why *lack, told bool) error {
	lacking, _ := json.Marshal(why.Lacking)
	if err := w.Exec(`INSERT INTO case_wait (case_id, team_id, how, flow_id, form_id, mailbox_id, reason, lacking, since_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (case_id) DO UPDATE SET team_id = excluded.team_id, how = excluded.how, flow_id = excluded.flow_id, form_id = excluded.form_id,
		  mailbox_id = excluded.mailbox_id, reason = excluded.reason, lacking = excluded.lacking`,
		id, team, cmp.Or(how, "turn"), base.NullID(t.flow), base.NullID(t.form), base.NullID(t.mailbox), why.Reason, string(lacking), w.Now); err != nil {
		return err
	}
	w.Events = append(w.Events, base.Event{Object: "case", ID: id})
	if !told {
		return nil
	}
	if err := w.e.Queue(w.Ctx, w.Tx, "route", "", w.e.Now().Add(time.Minute)); err != nil {
		return err
	}
	return routed(w.Ctx, w.Tx, id, w.V, w.Now, map[string]any{"waits": why.Reason, "lacking": why.Lacking, "team": team})
}

// routeJob is routing's tick: optional skills whose minutes are up are dropped from cases nobody
// has, and each case waiting in a team's queue is given out as soon as someone can take it. It
// runs each minute while anything waits.
func (e *Engine) routeJob(ctx context.Context, j *base.Job) error {
	j.Next = e.Now().Add(time.Minute)
	return e.write(ctx, &base.Viewer{Admin: true, Through: "routing"}, func(w *work) error {
		dropped := map[int64][]int64{}
		var order []int64
		if err := base.Each(w.Ctx, w.Tx, `SELECT k.case_id, k.skill_id FROM case_skill k JOIN record r ON r.id = k.case_id
			WHERE k.drop_at <= ? AND r.owner_id IS NULL ORDER BY k.case_id, k.skill_id LIMIT 500`, []any{w.Now}, func(rows *sql.Rows) error {
			var id, skill int64
			if err := rows.Scan(&id, &skill); err != nil {
				return err
			}
			if dropped[id] == nil {
				order = append(order, id)
			}
			dropped[id] = append(dropped[id], skill)
			return nil
		}); err != nil {
			return err
		}
		for _, id := range order {
			if err := w.Exec(`DELETE FROM case_skill WHERE case_id = ? AND skill_id IN (`+base.Ints(dropped[id])+`)`, id); err != nil {
				return err
			}
			if err := routed(w.Ctx, w.Tx, id, w.V, w.Now, map[string]any{"dropped": dropped[id]}); err != nil {
				return err
			}
			w.Events = append(w.Events, base.Event{Object: "case", ID: id})
		}
		type waits struct {
			id, team    int64
			how, reason string
			t           turn
			lacking     string
		}
		var all []waits
		if err := base.Each(w.Ctx, w.Tx, `SELECT case_id, team_id, how, coalesce(flow_id, 0), coalesce(form_id, 0), coalesce(mailbox_id, 0), reason, lacking FROM case_wait ORDER BY since_at, case_id LIMIT 200`, nil, func(rows *sql.Rows) error {
			var x waits
			err := rows.Scan(&x.id, &x.team, &x.how, &x.t.flow, &x.t.form, &x.t.mailbox, &x.reason, &x.lacking)
			all = append(all, x)
			return err
		}); err != nil {
			return err
		}
		for _, x := range all {
			last, err := x.t.last(w.Ctx, w.Tx, x.team)
			if err != nil {
				return err
			}
			who, why, err := e.pick(w.Ctx, w.Tx, w.C, x.id, x.team, x.how, last)
			if err != nil {
				return err
			}
			if who == 0 {
				if lacking, _ := json.Marshal(why.Lacking); why.Reason != x.reason || string(lacking) != x.lacking {
					if err := w.wait(x.id, x.team, x.how, x.t, why, false); err != nil {
						return err
					}
				}
				continue
			}
			if err := x.t.took(w, x.team, who); err != nil {
				return err
			}
			if err := w.Update("case", x.id, map[string]any{"owner_id": who}, nil); err != nil {
				return err
			}
		}
		if len(all) == 0 && e.Exists(w.Ctx, w.Tx, `SELECT 1 FROM case_skill WHERE drop_at IS NOT NULL`) != nil {
			j.Done = true
		}
		return nil
	})
}

// CaseSkill is a skill a case needs: given by a rule, or by a person or a flow (rule 0); an
// optional one is dropped at DropAt while nobody has the case.
type CaseSkill struct {
	Skill  int64  `json:"skill"`
	Rule   int64  `json:"rule_id,omitempty"`
	DropAt string `json:"drop_at,omitempty"`
}

// CaseWait is what a case waits for in its team's queue.
type CaseWait struct {
	Team    int64   `json:"team_id"`
	Reason  string  `json:"waits"`
	Lacking []int64 `json:"lacking"`
	Since   string  `json:"since_at"`
}

// CaseRouted is a case's skills and what it waits for, if anything.
type CaseRouted struct {
	Skills []CaseSkill `json:"skills"`
	Waits  *CaseWait   `json:"waits"`
}

// CaseRouting is a case's skills and what it waits for, for someone who may read the case.
func (e *Engine) CaseRouting(ctx context.Context, v *base.Viewer, id int64) (*CaseRouted, error) {
	if _, err := e.Get(ctx, v, "case", id, []string{"id"}); err != nil {
		return nil, err
	}
	out := &CaseRouted{Skills: []CaseSkill{}}
	if err := base.Each(ctx, e.DB(), `SELECT skill_id, coalesce(rule_id, 0), coalesce(drop_at, '') FROM case_skill WHERE case_id = ? ORDER BY skill_id`, []any{id}, func(rows *sql.Rows) error {
		var s CaseSkill
		err := rows.Scan(&s.Skill, &s.Rule, &s.DropAt)
		out.Skills = append(out.Skills, s)
		return err
	}); err != nil {
		return nil, err
	}
	var w CaseWait
	var lacking string
	err := e.DB().QueryRowContext(ctx, `SELECT team_id, reason, lacking, since_at FROM case_wait WHERE case_id = ?`, id).Scan(&w.Team, &w.Reason, &lacking, &w.Since)
	if err == sql.ErrNoRows {
		return out, nil
	} else if err != nil {
		return nil, err
	}
	out.Waits = &w
	return out, json.Unmarshal([]byte(lacking), &w.Lacking)
}

// SetCaseSkills says, by hand, which skills a case needs: those given are required, those left
// out are taken off. For someone who may change the case.
func (e *Engine) SetCaseSkills(ctx context.Context, v *base.Viewer, id int64, skills []int64) error {
	return e.write(ctx, v, func(w *work) error {
		if _, _, err := w.Mine("case", id); err != nil {
			return err
		}
		return w.setSkills(id, skills, true)
	})
}

// setSkills gives a case these skills; with exactly, takes off those it has that are not among
// them. A retired skill stays where it was, and is given no more.
func (w *work) setSkills(id int64, skills []int64, exactly bool) error {
	var had []int64
	if err := base.Each(w.Ctx, w.Tx, `SELECT skill_id FROM case_skill WHERE case_id = ?`, []any{id}, func(rows *sql.Rows) error {
		var s int64
		err := rows.Scan(&s)
		had = append(had, s)
		return err
	}); err != nil {
		return err
	}
	var given, taken []int64
	for _, s := range skills {
		if slices.Contains(had, s) || slices.Contains(given, s) {
			continue
		}
		if w.e.Exists(w.Ctx, w.Tx, `SELECT 1 FROM skill WHERE id = ? AND is_active = 1`, s) != nil {
			return base.RefusingOn("skills", i18n.T("routing.skill_gone", "One of those skills isn’t in use any more. Pick again."))
		}
		given = append(given, s)
	}
	for _, s := range had {
		if exactly && !slices.Contains(skills, s) {
			taken = append(taken, s)
		}
	}
	if len(given)+len(taken) == 0 {
		return nil
	}
	if err := w.Exec(`DELETE FROM case_skill WHERE case_id = ? AND skill_id IN (`+base.Ints(append([]int64{0}, taken...))+`)`, id); err != nil {
		return err
	}
	for _, s := range given {
		if err := w.Exec(`INSERT INTO case_skill (case_id, skill_id) VALUES (?, ?)`, id, s); err != nil {
			return err
		}
	}
	for what, list := range map[string][]int64{"given": given, "taken": taken} {
		if len(list) > 0 {
			if err := routed(w.Ctx, w.Tx, id, w.V, w.Now, map[string]any{what: list}); err != nil {
				return err
			}
		}
	}
	w.Events = append(w.Events, base.Event{Object: "case", ID: id})
	return w.e.Queue(w.Ctx, w.Tx, "route", "", w.e.Now())
}

// Take makes a record nobody has the person's own: a case from a team's queue, a team's task.
// Someone who took it a moment sooner is named. It is for someone who may change the record now
// and may change one they own, so it never takes what they could not then work.
func (e *Engine) Take(ctx context.Context, v *base.Viewer, object string, id int64) error {
	if v == nil || v.ID == 0 {
		return base.Refusing(403, i18n.T("take.signed_in", "Only someone signed in takes work."))
	}
	return e.write(ctx, v, func(w *work) error {
		o, row, err := w.Mine(object, id)
		if err != nil {
			return err
		}
		reach := e.Access.Reach(v, o, true)
		if o.Kind != "record" || !reach.All && !slices.Contains(reach.Users, v.ID) {
			return base.Refusing(403, i18n.T("take.may_not", "Your role can’t own {plural, lower}, so it can’t take one.", "plural", o.Plural))
		}
		switch owner := base.Num(row["owner_id"]); {
		case owner == v.ID:
			return nil
		case owner != 0:
			var name string
			if err := w.Tx.QueryRowContext(w.Ctx, `SELECT name FROM _user WHERE id = ?`, owner).Scan(&name); err != nil {
				return err
			}
			return base.Refusing(409, i18n.T("take.lost", "{name} took it a moment ago.", "name", name))
		}
		return w.Update(object, id, map[string]any{"owner_id": v.ID}, nil)
	})
}

// CaseTeam is a team that can hold cases, as the queue's switcher shows it: how many open cases
// it has that the viewer may read, and whether the viewer is in it.
type CaseTeam struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Open int64  `json:"open"`
	Mine bool   `json:"mine"`
}

// CaseTeams are the teams that can hold cases, the viewer's own first, each with its open count,
// after every team's (id 0).
func (e *Engine) CaseTeams(ctx context.Context, v *base.Viewer) ([]CaseTeam, error) {
	c := e.Catalog()
	out := []CaseTeam{{}}
	if err := base.Each(ctx, e.DB(), `SELECT id, name FROM _group WHERE gone_at IS NULL AND id IN (`+base.Ints(append([]int64{0}, c.ByName["case"].Teams...))+`) ORDER BY name COLLATE NOCASE`, nil, func(rows *sql.Rows) error {
		var t CaseTeam
		err := rows.Scan(&t.ID, &t.Name)
		t.Mine = v != nil && slices.Contains(v.Teams, t.ID)
		out = append(out, t)
		return err
	}); err != nil {
		return nil, err
	}
	for i := range out {
		q := base.Query{Object: "case", Filters: []base.Filter{{Field: "is_closed", Op: "=", Value: false}}}
		if out[i].ID != 0 {
			q.Filters = append(q.Filters, base.Filter{Field: "owner_team_id", Op: "=", Value: out[i].ID})
		}
		t, err := e.Totals(ctx, v, q, nil, "")
		if err != nil {
			return nil, err
		}
		out[i].Open = t.Count
	}
	slices.SortStableFunc(out[1:], func(a, b CaseTeam) int { return cmp.Compare(boolInt(!a.Mine), boolInt(!b.Mine)) })
	return out, nil
}

// skilled are the open cases nobody has that need at least one skill, every one of which the
// viewer holds: the queue's My skills.
func (e *Engine) skilled(ctx context.Context, v *base.Viewer) ([]any, error) {
	out := []any{int64(0)}
	err := base.Each(ctx, e.DB(), `SELECT k.case_id FROM case_skill k JOIN record r ON r.id = k.case_id WHERE r.owner_id IS NULL AND r.deleted_at IS NULL
		GROUP BY k.case_id HAVING sum(k.skill_id NOT IN (SELECT skill_id FROM user_skill WHERE user_id = ?)) = 0 LIMIT 2000`, []any{v.ID}, func(rows *sql.Rows) error {
		var id int64
		err := rows.Scan(&id)
		out = append(out, id)
		return err
	})
	return out, err
}

// routedRows gives each case of a queue's page the skills it needs (skills) and, while it waits
// in its team's queue, what for (waits).
func (e *Engine) routedRows(ctx context.Context, page *base.Page) error {
	at := map[int64]map[string]any{}
	var ids []int64
	for _, r := range page.Records {
		at[r["id"].(int64)] = r
		ids = append(ids, r["id"].(int64))
		r["skills"] = []int64{}
	}
	if len(ids) == 0 {
		return nil
	}
	if err := base.Each(ctx, e.DB(), `SELECT case_id, skill_id FROM case_skill WHERE case_id IN (`+base.Ints(ids)+`) ORDER BY case_id, skill_id`, nil, func(rows *sql.Rows) error {
		var id, s int64
		err := rows.Scan(&id, &s)
		at[id]["skills"] = append(at[id]["skills"].([]int64), s)
		return err
	}); err != nil {
		return err
	}
	return base.Each(ctx, e.DB(), `SELECT case_id, reason, lacking FROM case_wait WHERE case_id IN (`+base.Ints(ids)+`)`, nil, func(rows *sql.Rows) error {
		var id int64
		var w lack
		var lacking string
		if err := rows.Scan(&id, &w.Reason, &lacking); err != nil {
			return err
		}
		at[id]["waits"] = &w
		return json.Unmarshal([]byte(lacking), &w.Lacking)
	})
}
