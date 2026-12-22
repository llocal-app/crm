package engine

import (
	"cmp"
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	base "github.com/llocal-app/crm/base/engine"
)

// The Support team for routing: Cy and three more who work cases.
var (
	eva  = &base.Viewer{ID: 6, Name: "Eva Ruiz", Roles: []string{"support"}, Teams: []int64{2}}
	finn = &base.Viewer{ID: 7, Name: "Finn Ode", Roles: []string{"support"}, Teams: []int64{2}}
	gus  = &base.Viewer{ID: 8, Name: "Gus Park", Roles: []string{"support"}, Teams: []int64{2}}
	// Vic reads Support's cases and may not change one.
	vicHere = &base.Viewer{ID: 5, Name: "Vic Lund", Roles: []string{"viewer"}, Teams: []int64{2}}
)

// desk is an engine whose Support team is Cy, Eva, Finn and Gus, with Language (Spanish,
// French) and Product (Ovens) for skills: Eva speaks Spanish, Finn and Gus know ovens.
func desk(t *testing.T) (e *Engine, spanish, french, ovens int64) {
	t.Helper()
	e = start(t)
	e.at("2026-12-07T15:00:00Z")
	if _, err := e.DB().Exec(`INSERT INTO _user (id, llocal_id, name, email) VALUES (5, 'v', 'Vic Lund', 'vic@northwind.example'), (6, 'e', 'Eva Ruiz', 'eva@northwind.example'), (7, 'f', 'Finn Ode', 'finn@northwind.example'), (8, 'g', 'Gus Park', 'gus@northwind.example');
		INSERT INTO _user_group (user_id, group_id) VALUES (6, 2), (7, 2), (8, 2), (5, 2)`); err != nil {
		t.Fatal(err)
	}
	people := map[int64]*base.Viewer{1: ana, 2: ben, 3: cy, 5: vicHere, 6: eva, 7: finn, 8: gus}
	e.People = func(_ context.Context, id int64) (*base.Viewer, error) {
		return cmp.Or(people[id], &base.Viewer{ID: id}), nil
	}
	language := must(e.SaveSkillType(ctx, ana, SkillTypeSpec{Name: "Language"}))(t)
	product := must(e.SaveSkillType(ctx, ana, SkillTypeSpec{Name: "Product"}))(t)
	spanish = must(e.SaveSkill(ctx, ana, SkillSpec{Type: language, Name: "Spanish", People: &[]int64{6}}))(t)
	french = must(e.SaveSkill(ctx, ana, SkillSpec{Type: language, Name: "French"}))(t)
	ovens = must(e.SaveSkill(ctx, ana, SkillSpec{Type: product, Name: "Ovens", People: &[]int64{7, 8}}))(t)
	return e, spanish, french, ovens
}

func (e *Engine) owner(t *testing.T, id int64) any {
	t.Helper()
	return must(e.Get(ctx, ana, "case", id, []string{"owner_id"}))(t)["owner_id"]
}

func (e *Engine) waits(t *testing.T, id int64) string {
	t.Helper()
	r := must(e.CaseRouting(ctx, ana, id))(t)
	if r.Waits == nil {
		return ""
	}
	said, _ := json.Marshal(r.Waits.Lacking)
	return r.Waits.Reason + string(said)
}

// The turn: only people of the team who are here, may work cases, hold every skill a case
// needs and are under their most open cases at once; a case nobody can take waits in its team's
// queue saying what for, and the tick gives it out as soon as someone can take it.
func TestTheTurnRespectsSkillsAwayAndLimits(t *testing.T) {
	e, spanish, _, ovens := desk(t)
	must(e.SaveRoutingRule(ctx, ana, RoutingRule{Name: "Spanish speakers", Criteria: `CONTAINS(Subject, "Hola")`, Skills: []RuleSkill{{Skill: spanish}}, Active: true}))(t)
	e.switched(t, base.FlowSpec{Name: "Give out cases", Object: "case", Trigger: "made", Steps: []base.Step{{Do: "assign", Round: 2}}})
	ok(t, e.SetPersonRouting(ctx, ana, 6, PersonRouting{Skills: []int64{spanish}, MostOpen: ptr(int64(2))}))
	if _, err := e.DB().Exec(`INSERT INTO user_setting (user_id, is_away) VALUES (3, 1)`); err != nil {
		t.Fatal(err)
	}
	made := func(subject string) int64 {
		id := must(e.Create(ctx, form, "case", map[string]any{"subject": subject}))(t)
		e.drain(t)
		return id
	}
	// Cy is away and Vic may not work cases: Eva's turn first, then Spanish only she speaks.
	oven := made("Oven down")
	hola := made("Hola, el horno no calienta")
	if e.owner(t, oven) != int64(6) || e.owner(t, hola) != int64(6) {
		t.Fatalf("the oven went to %v and the Spanish one to %v: both are Eva's", e.owner(t, oven), e.owner(t, hola))
	}
	if r := must(e.CaseRouting(ctx, cy, hola))(t); len(r.Skills) != 1 || r.Skills[0].Skill != spanish || r.Skills[0].Rule == 0 {
		t.Errorf("the Spanish case's skills: %+v", r.Skills)
	}
	// The turn goes on after Eva, to Finn.
	if next := made("Fryer smells"); e.owner(t, next) != int64(7) {
		t.Errorf("the next went to %v, not Finn", e.owner(t, next))
	}
	// Eva has two open, her most: a third in Spanish waits, with Support, and says so.
	again := made("Hola otra vez")
	if e.owner(t, again) != nil || e.waits(t, again) != "full[]" {
		t.Fatalf("the third Spanish case: %v, waits %q", e.owner(t, again), e.waits(t, again))
	}
	if got := must(e.Get(ctx, cy, "case", again, []string{"owner_team_id"}))(t); got["owner_team_id"] != int64(2) {
		t.Errorf("it waits with %v, not Support", got["owner_team_id"])
	}
	// Spanish and ovens at once: nobody here holds both, so it waits for both.
	both := must(e.Create(ctx, form, "case", map[string]any{"subject": "Combi oven"}))(t)
	ok(t, e.SetCaseSkills(ctx, ana, both, []int64{spanish, ovens}))
	e.drain(t)
	if e.owner(t, both) != nil || e.waits(t, both) != "skills["+itoa(spanish)+","+itoa(ovens)+"]" {
		t.Fatalf("Spanish and ovens: %v, waits %q", e.owner(t, both), e.waits(t, both))
	}
	// Eva learns ovens and may have three: at the next tick she takes the longest waiting, and the
	// other is full again.
	ok(t, e.SetPersonRouting(ctx, ana, 6, PersonRouting{Skills: []int64{spanish, ovens}, MostOpen: ptr(int64(3))}))
	e.at("2026-12-07T15:01:00Z")
	e.drain(t)
	if e.owner(t, again) != int64(6) || e.owner(t, both) != nil || e.waits(t, both) != "full[]" {
		t.Fatalf("after a tick: the third is %v, the oven one %v and waits %q", e.owner(t, again), e.owner(t, both), e.waits(t, both))
	}
	// No limit: the next tick gives it her.
	ok(t, e.SetPersonRouting(ctx, ana, 6, PersonRouting{Skills: []int64{spanish, ovens}}))
	e.at("2026-12-07T15:02:00Z")
	e.drain(t)
	if e.owner(t, both) != int64(6) || e.waits(t, both) != "" {
		t.Fatalf("with no limit: %v, waits %q", e.owner(t, both), e.waits(t, both))
	}
	// Its history says each: the skills given by hand, that it waited and for what, and that the
	// tick gave it out.
	said := ""
	for _, p := range must(e.History(ctx, ana, "case", both))(t) {
		said += p.Event + ":" + base.Str(p.New) + ":" + base.Str(p.Via) + "\n"
	}
	for _, want := range []string{`routing:{"given":[` + itoa(spanish) + `,` + itoa(ovens) + `]}:`, `routing:{"lacking":[` + itoa(spanish) + `,` + itoa(ovens) + `],"team":2,"waits":"skills"}:flow: Give out cases`, "changed:6:routing"} {
		if !strings.Contains(said, want) {
			t.Errorf("the history lacks %s:\n%s", want, said)
		}
	}
	// Away is skipped like a full person: everyone away, and it waits for that.
	if _, err := e.DB().Exec(`INSERT INTO user_setting (user_id, is_away) VALUES (6, 1), (7, 1), (8, 1) ON CONFLICT (user_id) DO UPDATE SET is_away = 1`); err != nil {
		t.Fatal(err)
	}
	if late := made("Nobody here"); e.owner(t, late) != nil || e.waits(t, late) != "away[]" {
		t.Errorf("with everyone away: %v, waits %q", e.owner(t, late), e.waits(t, late))
	}
	// A rule reads again when a field it reads changes: the Spanish taken back, a skill by hand kept.
	ok(t, e.SetCaseSkills(ctx, cy, hola, []int64{spanish, ovens}))
	ok(t, e.Update(ctx, cy, "case", hola, map[string]any{"priority": "High"}, nil))
	if r := must(e.CaseRouting(ctx, cy, hola))(t); len(r.Skills) != 2 {
		t.Errorf("a change to a field no rule reads changed its skills: %+v", r.Skills)
	}
	ok(t, e.Update(ctx, cy, "case", hola, map[string]any{"subject": "The oven is cold"}, nil))
	if r := must(e.CaseRouting(ctx, cy, hola))(t); len(r.Skills) != 1 || r.Skills[0].Skill != ovens {
		t.Errorf("once the rule no longer holds: %+v", r.Skills)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// Fewest open gives a case to whoever of those who can take it has the fewest open, in turn
// among those level; an optional skill nobody holds is dropped once its minutes are up, and the
// case is then given out.
func TestFewestOpenAndOptionalSkills(t *testing.T) {
	e, _, french, _ := desk(t)
	must(e.SaveRoutingRule(ctx, ana, RoutingRule{Name: "French speakers", Criteria: `CONTAINS(Subject, "Bonjour")`, Skills: []RuleSkill{{Skill: french, Minutes: 30}}, Active: true}))(t)
	if _, err := e.DB().Exec(`INSERT INTO user_setting (user_id, is_away) VALUES (3, 1)`); err != nil {
		t.Fatal(err)
	}
	for owner, n := range map[int64]int{6: 2, 7: 1} {
		for range n {
			must(e.Create(ctx, cy, "case", map[string]any{"subject": "Already theirs", "owner_id": owner, "owner_team_id": 2}))(t)
		}
	}
	least := base.FlowSpec{Name: "Least busy", Object: "case", Trigger: "made", Steps: []base.Step{{Do: "assign", Round: 2, Own: &AssignStep{How: "fewest"}}}}
	e.switched(t, least)
	first := must(e.Create(ctx, form, "case", map[string]any{"subject": "First"}))(t)
	e.drain(t)
	second := must(e.Create(ctx, form, "case", map[string]any{"subject": "Second"}))(t)
	e.drain(t)
	if e.owner(t, first) != int64(8) || e.owner(t, second) != int64(7) {
		t.Fatalf("fewest open gave the first to %v and the second to %v: Gus had none, then Finn and Gus one each, Finn first in turn after Gus", e.owner(t, first), e.owner(t, second))
	}
	// The dry run says the same, writing nothing.
	tried := must(e.TryFlow(ctx, ana, least, first))(t)
	if !strings.Contains(tried[0].Did, "Would give it to") || !strings.Contains(tried[0].Did, "who had fewest open") {
		t.Errorf("the dry run says %q", tried[0].Did)
	}
	// Nobody speaks French: it waits for French for thirty minutes, then without it.
	bonjour := must(e.Create(ctx, form, "case", map[string]any{"subject": "Bonjour, le four"}))(t)
	e.drain(t)
	if e.owner(t, bonjour) != nil || e.waits(t, bonjour) != "skills["+itoa(french)+"]" {
		t.Fatalf("the French case: %v, waits %q", e.owner(t, bonjour), e.waits(t, bonjour))
	}
	e.at("2026-12-07T15:20:00Z")
	e.drain(t)
	if e.owner(t, bonjour) != nil {
		t.Fatal("it was given out before its French was dropped")
	}
	e.at("2026-12-07T15:31:00Z")
	e.drain(t)
	if r := must(e.CaseRouting(ctx, ana, bonjour))(t); len(r.Skills) != 0 || r.Waits != nil || e.owner(t, bonjour) == nil {
		t.Fatalf("after thirty minutes: %+v, owner %v", r, e.owner(t, bonjour))
	}
	if e.count(t, `SELECT count(*) FROM field_history WHERE record_id = ? AND event = 'routing' AND new_value = ?`, bonjour, `{"dropped":[`+itoa(french)+`]}`) != 1 {
		t.Error("the history does not say French was dropped")
	}
}

// Take makes a case nobody has the person's, once: someone who took it a moment sooner is
// named. It is only for a case the person may change and own; only an Admin learns who holds a
// skill.
func TestTakeAndWhoMaySetSkills(t *testing.T) {
	e, spanish, _, _ := desk(t)
	kase := must(e.Create(ctx, cy, "case", map[string]any{"subject": "Ice machine", "owner_team_id": 2, "owner_id": nil}))(t)
	if e.owner(t, kase) != nil {
		t.Fatal("the case went to someone")
	}
	refused(t, e.Take(ctx, vicHere, "case", kase), 403, "")
	refused(t, e.Take(ctx, ben, "case", kase), 404, "")
	ok(t, e.Take(ctx, eva, "case", kase))
	refused(t, e.Take(ctx, finn, "case", kase), 409, "Eva Ruiz took it a moment ago.")
	ok(t, e.Take(ctx, eva, "case", kase))
	if e.owner(t, kase) != int64(6) {
		t.Errorf("the case is %v's", e.owner(t, kase))
	}
	// A task Support holds with nobody on it stands in My team's, and is Eva's once she takes it.
	ok(t, e.SetTeamObjects(ctx, ana, 2, []string{"case", "task"}))
	task := must(e.Create(ctx, ana, "task", map[string]any{"subject": "Call the Copper Kettle", "due_date": "2026-12-07", "owner_id": nil, "owner_team_id": 2}))(t)
	if got := must(e.Tasks(ctx, eva, "today", "team", "", 0))(t).Records; len(got) != 1 || got[0]["id"] != task || got[0]["owner_id"] != nil {
		t.Errorf("Eva's team's tasks: %v", got)
	}
	ok(t, e.Take(ctx, eva, "task", task))
	refused(t, e.Take(ctx, finn, "task", task), 409, "Eva Ruiz took it a moment ago.")
	refused(t, e.SetCaseSkills(ctx, vicHere, kase, []int64{spanish}), 403, "")
	ok(t, e.SetCaseSkills(ctx, eva, kase, []int64{spanish}))
	for _, v := range []*base.Viewer{cy, vicHere} {
		if got := must(e.Skills(ctx, v))(t); got[0].Skills[0].People != nil {
			t.Errorf("%s learns who holds Spanish", v.Name)
		}
	}
	if got := must(e.Skills(ctx, ana))(t); len(got) != 2 || len(got[0].Skills) != 2 || len(got[0].Skills[0].People) != 1 {
		t.Errorf("an Admin's skills: %+v", got)
	}
	refused(t, second(e.SaveRoutingRule(ctx, ana, RoutingRule{Name: "Bad", Criteria: "Nonsense = 1", Skills: []RuleSkill{{Skill: spanish}}})), 400, "")
	refused(t, second(e.SaveSkill(ctx, ana, SkillSpec{Type: 1, Name: "Spanish"})), 400, "This kind already has a skill of that name.")
	refused(t, e.SetPersonRouting(ctx, ana, 6, PersonRouting{MostOpen: ptr(int64(0))}), 400, "Most open cases at once")
}

// A support mailbox that gives its cases out hands each case its mail makes to someone in its
// team, as a form's team does, in its own turn; one nobody can take waits in the team's queue,
// and the tick gives it out. Switched off, or with no team, its cases stay with the team.
func TestAMailboxGivesItsCasesOut(t *testing.T) {
	e, _, french, _ := desk(t)
	must(e.SaveRoutingRule(ctx, ana, RoutingRule{Name: "French speakers", Criteria: `CONTAINS(Subject, "Bonjour")`, Skills: []RuleSkill{{Skill: french}}, Active: true}))(t)
	if _, err := e.DB().Exec(`INSERT INTO user_setting (user_id, is_away) VALUES (3, 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.SaveMailbox(ctx, ana, MailboxSpec{Address: "help@northwind.example", GiveOut: ptr("turn")}); err == nil {
		t.Error("a mailbox with no team gives its cases out")
	}
	box := must(e.SaveMailbox(ctx, ana, MailboxSpec{Address: "help@northwind.example", Team: ptr(int64(2)), GiveOut: ptr("turn")}))(t)
	mailed := func(n int, subject string) int64 {
		t.Helper()
		b := must(e.supportBox(ctx, box))(t)
		ok(t, e.take(ctx, b, Message{ID: "<" + strconv.Itoa(n) + "@customer.example>", From: "pat@customer.example", Subject: subject, Text: "Please help.", Date: e.Now()}, false))
		e.drain(t)
		var id int64
		ok(t, e.DB().QueryRow(`SELECT max(id) FROM support_case WHERE mailbox_id = ?`, box).Scan(&id))
		return id
	}
	// Cy is away and Vic may not work cases: Eva first, then Finn after her.
	if first, next := mailed(1, "Oven down"), mailed(2, "Fryer smells"); e.owner(t, first) != int64(6) || e.owner(t, next) != int64(7) {
		t.Fatalf("the mail went to %v and %v, not Eva and then Finn", e.owner(t, first), e.owner(t, next))
	}
	// Nobody here speaks French: it waits with Support, saying so, until Gus learns it.
	bonjour := mailed(3, "Bonjour, le four est en panne")
	if e.owner(t, bonjour) != nil || e.waits(t, bonjour) != "skills["+itoa(french)+"]" {
		t.Fatalf("the French mail: %v, waits %q", e.owner(t, bonjour), e.waits(t, bonjour))
	}
	ok(t, e.SetPersonRouting(ctx, ana, 8, PersonRouting{Skills: []int64{french}}))
	e.at("2026-12-07T15:01:00Z")
	e.drain(t)
	if e.owner(t, bonjour) != int64(8) || e.waits(t, bonjour) != "" {
		t.Fatalf("after a tick the French mail is %v, waits %q", e.owner(t, bonjour), e.waits(t, bonjour))
	}
	// Switched off, a case stays with the team for someone to take; with no team, it is off.
	must(e.SaveMailbox(ctx, ana, MailboxSpec{ID: box, Team: ptr(int64(2)), GiveOut: ptr("")}))(t)
	if kept := mailed(4, "Ice machine"); e.owner(t, kept) != nil || e.waits(t, kept) != "" {
		t.Errorf("switched off, the mail went to %v, waits %q", e.owner(t, kept), e.waits(t, kept))
	}
	must(e.SaveMailbox(ctx, ana, MailboxSpec{ID: box, Team: ptr(int64(2)), GiveOut: ptr("fewest")}))(t)
	must(e.SaveMailbox(ctx, ana, MailboxSpec{ID: box}))(t)
	if got := must(e.Mailboxes(ctx, ana))(t); len(got) != 1 || got[0].GiveOut != nil {
		t.Errorf("a mailbox with no team: %+v", got)
	}
}
