package engine

import (
	"context"
	"database/sql"
	"slices"
	"strings"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/i18n"
)

type AssignStep struct {
	How string `json:"how,omitempty"` // in a team, a case: in turn ("" or turn) or to whoever has fewest open
}

type SkillsStep struct {
	Skills []int64 `json:"skills,omitempty"` // what the case needs of whoever takes it
}

// ResponseTime starts a flow on a case's promise (none: any), and on its warning, not its breach.
type FormStart struct {
	Form int64 `json:"form,omitempty"`
}

type ResponseTime struct {
	Metric  string `json:"metric,omitempty"`
	Warning bool   `json:"warning,omitempty"`
}

func (e *Engine) caseFlows() {
	e.Step("skills", base.StepKind{Own: func() any { return new(SkillsStep) }, Check: checkSkills, Do: e.doSkills})
	var was *base.StepKind
	was = e.Step("assign", base.StepKind{Own: func() any { return new(AssignStep) },
		Check: func(k *base.Checking) {
			was.Check(k)
			if how := k.Step().Own.(*AssignStep).How; how != "" && how != "turn" && k.Object() != nil && (how != "fewest" || k.Step().Round == 0 || k.Object().Name != "case") {
				k.Bad("how", base.Refusing(400, i18n.T("routing.fewest_cases", "Fewest open gives out cases among a team’s members: pick a team, in turn.")))
			}
		},
		Do: func(d *base.Doing) error {
			if d.Step().Round != 0 && d.Object().Name == "case" {
				return e.route(d, d.Step().Own.(*AssignStep).How)
			}
			return was.Do(d)
		}})
	e.Trigger("form", base.Trigger{Own: func() any { return new(FormStart) }, Check: func(k *base.Checking) {
		if !k.Exists(`SELECT 1 FROM form WHERE id = ? AND object_id = ?`, k.Start().(*FormStart).Form, k.Object().ID) {
			k.Bad("trigger_detail.form", base.Refusing(400, i18n.T("flow.pick_form", "Pick a form that makes {plural}.", "plural", strings.ToLower(k.Object().Plural))))
		}
	}})
	e.Trigger("mail_on_case", base.Trigger{Check: func(k *base.Checking) {
		k.Bad("trigger", refuse(400, "Mail arriving on a case starts flows once a support mailbox is connected."))
	}})
	e.Trigger("response_time", base.Trigger{Own: func() any { return new(ResponseTime) }, Check: func(k *base.Checking) {
		if k.Object().Name != "case" {
			k.Bad("object", base.Refusing(400, i18n.T("flow.promise_cases", "A promise is a case’s: start the flow on cases.")))
		}
		if d := k.Start().(*ResponseTime); d.Metric != "" && !slices.Contains([]string{"first_reply", "next_reply", "resolution"}, d.Metric) {
			k.Bad("trigger_detail.metric", base.Refusing(400, i18n.T("flow.metric", "A promise is the first reply, the next reply or the resolution.")))
		}
	}})
}

func checkSkills(k *base.Checking) {
	if !k.About() {
		return
	}
	if k.Object().Name != "case" {
		k.Bad("", base.Refusing(400, i18n.T("routing.skills_cases", "Skills are what a case needs: start the flow on cases.")))
	}
	skills := k.Step().Own.(*SkillsStep).Skills
	if len(skills) == 0 || len(skills) > 20 {
		k.Bad("skills", base.Refusing(400, i18n.T("routing.step_skills", "Pick from 1 to 20 skills.")))
	}
	for _, s := range skills {
		if !k.Exists(`SELECT 1 FROM skill WHERE id = ? AND is_active = 1`, s) {
			k.Bad("skills", base.Refusing(400, i18n.T("routing.skill_gone", "One of those skills isn’t in use any more. Pick again.")))
			break
		}
	}
}

func (e *Engine) doSkills(d *base.Doing) error {
	skills := d.Step().Own.(*SkillsStep).Skills
	names, err := skillNames(d, skills)
	if err != nil {
		return err
	}
	d.Say("Would add "+names, "Added "+names)
	if d.Dry {
		return nil
	}
	return e.with(d.W).setSkills(d.Record(), skills, false)
}

// route gives a case out among a team's members as routing does, in turn or to whoever has
// fewest open, of those who can take it now; or leaves it waiting with the team, saying for what.
func (e *Engine) route(d *base.Doing, how string) error {
	t := turn{flow: d.Flow()}
	var who int64
	var why *lack
	var err error
	if d.Dry {
		var last int64
		if last, err = t.last(d.Ctx, d.Q, d.Step().Round); err == nil {
			who, why, err = e.pick(d.Ctx, d.Q, d.C, d.Record(), d.Step().Round, how, last)
		}
	} else {
		who, why, err = e.with(d.W).give(d.Record(), d.Step().Round, how, t)
	}
	if err != nil {
		return err
	}
	if who != 0 {
		to := d.User(who) + map[bool]string{true: ", who had fewest open", false: ", whose turn it was"}[how == "fewest"]
		d.Say("Would give it to "+to, "Gave it to "+to)
		return nil
	}
	said := map[string]string{"nobody": ": nobody there works cases", "away": ": everyone is away", "full": ": everyone is full"}[why.Reason]
	if why.Reason == "skills" {
		names, err := skillNames(d, why.Lacking)
		if err != nil {
			return err
		}
		said = " for " + names
	}
	left := "it waiting in " + d.Team(d.Step().Round) + said
	d.Say("Would leave "+left, "Left "+left)
	return nil
}

// skillNames are skills by name, as a sentence lists them.
func skillNames(d *base.Doing, skills []int64) (string, error) {
	var names []string
	err := base.Each(d.Ctx, d.Q, `SELECT name FROM skill WHERE id IN (`+base.Ints(append([]int64{0}, skills...))+`) ORDER BY position, id`, nil, func(rows *sql.Rows) error {
		var n string
		err := rows.Scan(&n)
		names = append(names, n)
		return err
	})
	return base.Listed(names), err
}

// Submitted does what a form's submission calls for, in the transaction that keeps it: a case the
// form left with its team is given out there, as a flow's Assign in turn does, then its flows start.
func (e *Engine) Submitted(ctx context.Context, form, record int64) error {
	if err := e.write(ctx, &base.Viewer{Admin: true, Through: "form"}, func(w *work) error {
		var team int64
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT f.owner_team_id FROM form f JOIN record r ON r.id = ?1 WHERE f.id = ?2 AND f.object_id = ?3 AND r.owner_id IS NULL AND r.owner_team_id = f.owner_team_id`,
			record, form, w.C.ByName["case"].ID).Scan(&team); err != nil {
			return base.Ignore(err, sql.ErrNoRows)
		}
		_, _, err := w.give(record, team, "turn", turn{form: form})
		return err
	}); err != nil {
		return err
	}
	return e.write(ctx, nil, func(w *work) error {
		var object int64
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT object_id FROM record WHERE id = ?`, record).Scan(&object); err != nil {
			return err
		}
		return w.StartFlows("form", w.C.ByID[object], record, "", map[string]any{"form": form}, func(own any) bool { return own.(*FormStart).Form == form })
	})
}
