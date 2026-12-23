package app

import (
	"net/http"
	"strconv"

	"github.com/llocal-app/crm/base/app"
	base "github.com/llocal-app/crm/base/engine"

	"llocal.app/kit"

	"github.com/llocal-app/crm/engine"
)

// Routing: skills, who holds them, the rules that give a case its skills, a case's skills and
// what it waits for, the teams whose queues the desk switches between, and Take. Each is the
// engine's, as the person asking.
//
//	GET    /api/routing/skills                      the kinds of skill and their skills, for everyone; who holds each, for an Admin
//	GET    /api/cases/teams                         every team's open cases (id 0), then the teams that can hold cases, the person's own first, each with its open count
//	GET    /api/cases/{id}/routing                  a case's skills and what it waits for in its team's queue
//	PUT    /api/cases/{id}/skills                   {skills}: what the case needs, by hand
//	POST   /api/records/{object}/{id}/take          a record nobody has made the person's; 409 with who took it a moment sooner
//	GET    /api/setup/routing                       the skills with who holds them, the rules, and each person's skills, limit and load: for an Admin
//	POST   /api/setup/skills/types, PATCH /{id}     a kind of skill: name, is_active
//	POST   /api/setup/skills, PATCH /{id}           a skill: skill_type_id, name, is_active, people
//	PUT    /api/setup/people/{id}/routing           {skills, most_open}: a person's skills and most open cases at once
//	POST   /api/setup/routing/rules, PATCH /{id}    a routing rule: name, criteria, skills, is_active
//	DELETE /api/setup/routing/rules/{id}            a routing rule taken away
func (a *api) routingRoutes() {
	a.Get("/api/routing/skills", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.Skills(r.Context(), v) }))
	a.Get("/api/cases/teams", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.CaseTeams(r.Context(), v) }))
	a.Get("/api/cases/{id}/routing", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.CaseRouting(r.Context(), v, app.ID(r)) }))
	a.Put("/api/cases/{id}/skills", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in struct {
			Skills []int64 `json:"skills"`
		}
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		if err := a.e.SetCaseSkills(r.Context(), v, app.ID(r), in.Skills); err != nil {
			return nil, err
		}
		return a.e.CaseRouting(r.Context(), v, app.ID(r))
	}))
	a.Post("/api/records/{object}/{id}/take", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		if err := a.e.Take(r.Context(), v, r.PathValue("object"), app.ID(r)); err != nil {
			return nil, err
		}
		return a.e.Get(r.Context(), v, r.PathValue("object"), app.ID(r), nil)
	}))
	a.Get("/api/setup/routing", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.Routing(r.Context(), v) }))
	saveType := a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in engine.SkillTypeSpec
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		in.ID = app.ID(r)
		saved, err := a.e.SaveSkillType(r.Context(), v, in)
		return map[string]int64{"id": saved}, err
	})
	a.Post("/api/setup/skills/types", saveType)
	a.Patch("/api/setup/skills/types/{id}", saveType)
	saveSkill := a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in engine.SkillSpec
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		in.ID = app.ID(r)
		saved, err := a.e.SaveSkill(r.Context(), v, in)
		return map[string]int64{"id": saved}, err
	})
	a.Post("/api/setup/skills", saveSkill)
	a.Patch("/api/setup/skills/{id}", saveSkill)
	a.Put("/api/setup/people/{id}/routing", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in engine.PersonRouting
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		return nil, a.e.SetPersonRouting(r.Context(), v, app.ID(r), in)
	}))
	saveRule := a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		in := engine.RoutingRule{Active: true}
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		in.ID = app.ID(r)
		saved, err := a.e.SaveRoutingRule(r.Context(), v, in)
		return map[string]int64{"id": saved}, err
	})
	a.Post("/api/setup/routing/rules", saveRule)
	a.Patch("/api/setup/routing/rules/{id}", saveRule)
	a.Delete("/api/setup/routing/rules/{id}", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		return nil, a.e.RemoveRoutingRule(r.Context(), v, app.ID(r))
	}))
	a.routingTools()
}

// team is the queue's team a request names: 0 for every team.
func queueTeam(r *http.Request) int64 {
	n, _ := strconv.ParseInt(r.URL.Query().Get("team"), 10, 64)
	return n
}

const (
	skillIDs = "skills integers: skills' ids, from list_routing_skills"
	ruleArgs = `skills objects: what a case it holds for needs, each {"skill": id} for required, or {"skill": id, "minutes": 30} for wanted only so long while nobody has the case`
)

func (a *api) routingTools() {
	a.Tool("GET /api/routing/skills", kit.Tool{Name: "list_routing_skills", Title: "Read the skills cases need",
		Description: "The kinds of skill (Language, Product) and the skills of each (English, Spanish), with their ids, retired ones too (is_active false): what routing gives a case and a person holds. " +
			"What Zendesk calls skills and routing attributes, and Salesforce Omni-Channel's skills. For an Admin, each skill also says who holds it (people)."})
	a.Tool("GET /api/cases/teams", kit.Tool{Name: "case_teams", Title: "List the teams' queues",
		Description: "How many open cases the person may read in all (id 0), then the teams that can hold cases (what Zendesk calls groups and Salesforce queues), the person's own first, each with how many open cases it has that they may read. " +
			"Give one's id as team to case_views, list_cases and next_case for that team's queue."})
	a.Tool("GET /api/cases/{id}/routing", kit.Tool{Name: "case_routing", Title: "Read a case's skills",
		Description: "The skills a case needs of whoever takes it (each skill's id, the routing rule that gave it, and drop_at for one wanted only until then), and, while it waits in its team's queue " +
			"because nobody can take it yet, what for: waits is skills (lacking names the skills nobody there now holds), full, away or nobody.",
		Input: app.Args(kase)})
	a.Tool("PUT /api/cases/{id}/skills", kit.Tool{Name: "set_case_skills", Title: "Set a case's skills",
		Description: "Says which skills a case needs, by hand: those given are required of whoever takes it, any it has that are left out are taken off. Routing then gives it to someone who holds them all. " +
			"For someone who may change the case. Ask the person first.",
		Input: app.Args(kase, skillIDs)})
	a.Tool("POST /api/records/{object}/{id}/take", kit.Tool{Name: "take_record", Title: "Take it",
		Description: "Makes a record nobody has the person's own: a case waiting in a team's queue, a team's task. What Salesforce calls Accept and Zendesk Take it. When someone else took it a moment sooner, " +
			"it fails and says who. Only for what the person may change, and own. Answers the record. Ask the person first.",
		Input: app.Args(app.Object, app.Record)})
	a.Tool("GET /api/setup/routing", kit.Tool{Name: "read_routing", Title: "Read skills-based routing",
		Description: "For an Admin: everything skills-based routing (Zendesk's omnichannel routing, Salesforce Omni-Channel) works from: the kinds of skill with their skills and who holds each, " +
			"the routing rules (when a case needs which skills, each required or wanted for some minutes), and each person's skills, most open cases at once (capacity; null: no limit), how many they have open and whether they are away."})
	a.Tool("POST /api/setup/skills/types", kit.Tool{Name: "add_skill_type", Title: "Add a kind of skill",
		Description: "For an Admin: makes a kind of skill, like Language or Product. Answers its id. Ask the person first.", Input: app.Args("name string")})
	a.Tool("PATCH /api/setup/skills/types/{id}", kit.Tool{Name: "change_skill_type", Title: "Rename or retire a kind of skill",
		Description: "For an Admin: renames a kind of skill, or with is_active false retires it (its skills are given no more) or with true brings it back. Ask the person first.",
		Input:       app.Args("id integer: the kind's id, from list_routing_skills", "name string", "is_active? boolean")})
	a.Tool("POST /api/setup/skills", kit.Tool{Name: "add_skill", Title: "Add a skill",
		Description: "For an Admin: makes a skill of a kind, like Spanish under Language, and with people says who holds it. Answers its id. Ask the person first.",
		Input:       app.Args("skill_type_id integer: its kind, from list_routing_skills", "name string", "people? integers: everyone who holds it, by their ids in read_access")})
	a.Tool("PATCH /api/setup/skills/{id}", kit.Tool{Name: "change_skill", Title: "Rename, retire or give a skill",
		Description: "For an Admin: renames a skill, retires it (is_active false: kept where it stands, given no more) or brings it back, and with people says exactly who holds it. Ask the person first.",
		Input:       app.Args("id integer: the skill's id, from list_routing_skills", "name string", "is_active? boolean", "people? integers: everyone who holds it; those left out no longer do")})
	a.Tool("PUT /api/setup/people/{id}/routing", kit.Tool{Name: "set_person_routing", Title: "Set a person's skills and capacity",
		Description: "For an Admin: the skills a person holds and the most open cases they are given at once (capacity); past it, routing passes them over. Send both, as read_routing has them: most_open left out or null is no limit. Ask the person first.",
		Input:       app.Args("id integer: the person, from read_access", skillIDs, "most_open? integer: 1 to 999, or null for no limit")})
	a.Tool("POST /api/setup/routing/rules", kit.Tool{Name: "add_routing_rule", Title: "Add a routing rule",
		Description: "For an Admin: when a case meets criteria, it needs these skills. Read as a case is made and whenever a field it reads changes; one that no longer holds takes back the skills it gave. " +
			"What Zendesk calls routing attribute rules. Answers its id. Ask the person first.",
		Input: app.Args("name string", `criteria string: a formula over the case, like Priority = "Urgent" or Contact.MailingCountry = "Mexico"`, ruleArgs, "is_active? boolean: true unless set")})
	a.Tool("PATCH /api/setup/routing/rules/{id}", kit.Tool{Name: "change_routing_rule", Title: "Change a routing rule",
		Description: "For an Admin: changes a routing rule, every part of it as given, or switches it off with is_active false. Ask the person first.",
		Input:       app.Args("id integer: the rule's id, from read_routing", "name string", "criteria string: a formula over the case", ruleArgs, "is_active boolean")})
	a.Tool("DELETE /api/setup/routing/rules/{id}", kit.Tool{Name: "remove_routing_rule", Title: "Remove a routing rule",
		Description: "For an Admin: takes a routing rule away. The skills it gave stay on their cases. Ask the person first.",
		Input:       app.Args("id integer: the rule's id, from read_routing")})
}
