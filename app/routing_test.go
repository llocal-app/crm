package app

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
)

// Routing through its endpoints and its tools: only an Admin makes kinds of skill and skills,
// says who holds them, sets a person's most open cases and makes a routing rule; everyone reads
// the skills' names, and no one but an Admin who holds them; a form's team gives its cases out in
// turn to whoever holds the skills a rule gave; a case's skills are changed by whoever may change
// it; Take says who was sooner; the queue narrows to a team and remembers it; and every act is a tool.
func TestRoutingThroughTheAPI(t *testing.T) {
	c := start(t)
	lee := signed{ID: "1ee", Name: "Lee Moss", Email: "lee@northwind.example", Groups: []string{"Support"}, Roles: []string{"support"}}
	c.roster(ana, sue, bea, vic, lee)
	support := c.team("Support")
	c.ask(ana, "PATCH", fmt.Sprintf("/api/setup/access/teams/%d", support), map[string]any{"objects": []string{"case"}})
	for _, try := range [][2]string{{"GET", "/api/setup/routing"}, {"POST", "/api/setup/skills/types"}, {"PATCH", "/api/setup/skills/types/1"}, {"POST", "/api/setup/skills"},
		{"PATCH", "/api/setup/skills/1"}, {"PUT", fmt.Sprintf("/api/setup/people/%.0f/routing", c.number(sue))}, {"POST", "/api/setup/routing/rules"}, {"PATCH", "/api/setup/routing/rules/1"}, {"DELETE", "/api/setup/routing/rules/1"}} {
		if status, said, _ := c.ask(sue, try[0], try[1], map[string]any{"name": "Mine"}); status != 403 {
			t.Errorf("%s %s by Sue: %d %s", try[0], try[1], status, said)
		}
	}
	language := c.get(ana, "POST", "/api/setup/skills/types", map[string]any{"name": "Language"})["id"]
	spanish := c.get(ana, "POST", "/api/setup/skills", map[string]any{"skill_type_id": language, "name": "Spanish", "people": []float64{c.number(sue)}})["id"]
	if status, said, _ := c.ask(ana, "PUT", fmt.Sprintf("/api/setup/people/%.0f/routing", c.number(bea)), map[string]any{"skills": []any{}, "most_open": 3}); status != 204 {
		t.Fatalf("Bea's most open cases: %d %s", status, said)
	}
	c.get(ana, "POST", "/api/setup/routing/rules", map[string]any{"name": "Spanish speakers", "criteria": `CONTAINS(Subject, "Hola")`, "skills": []map[string]any{{"skill": spanish}}})
	if skills := c.get(sue, "GET", "/api/routing/skills", nil)["list"].([]any); len(skills) != 1 || strings.Contains(fmt.Sprint(skills), "people") {
		t.Errorf("the skills, to Sue: %v", skills)
	}
	routing := c.get(ana, "GET", "/api/setup/routing", nil)
	if fmt.Sprint(routing["rules"].([]any)[0].(map[string]any)["skills"]) != fmt.Sprintf("[map[skill:%v]]", spanish) || !strings.Contains(fmt.Sprint(routing["people"]), "most_open:3") {
		t.Errorf("Setup's routing: %v", routing)
	}

	// A form's cases go to Support, in turn among those who can take them: Spanish to Sue.
	c.get(ana, "POST", "/api/setup/forms", map[string]any{"name": "Contact us", "object": "case", "thanks_text": "Thanks, we have it.", "owner_team_id": support,
		"fields": []map[string]any{{"field": "supplied_name"}, {"field": "supplied_email", "required": true}, {"field": "subject"}}})
	c.visit("POST", "/forms/contact-us", url.Values{"supplied_name": {"Juan Ruiz"}, "supplied_email": {"juan@ruiz.example"}, "subject": {"Hola, el horno"}}, "198.51.100.30")
	hola := c.caseOf("Hola, el horno")
	if hola["owner_id.name"] != "Sue Kim" || hola["owner_team_id.name"] != "Support" {
		t.Errorf("the Spanish case from the form is %v's, with %v", hola["owner_id.name"], hola["owner_team_id.name"])
	}
	path := fmt.Sprintf("/api/cases/%.0f", hola["id"])
	if r := c.get(sue, "GET", path+"/routing", nil); fmt.Sprint(r["skills"]) == "[]" || r["waits"] != nil {
		t.Errorf("the case's routing: %v", r)
	}
	if status, _, _ := c.ask(vic, "PUT", path+"/skills", map[string]any{"skills": []any{}}); status != 403 && status != 404 {
		t.Errorf("Vic set a case's skills: %d", status)
	}
	if r := c.get(sue, "PUT", path+"/skills", map[string]any{"skills": []any{}}); fmt.Sprint(r["skills"]) != "[]" {
		t.Errorf("the case's skills taken off by hand: %v", r)
	}

	// Take: once, and the one later is told who was sooner.
	free := c.get(ana, "POST", "/api/records/case", map[string]any{"values": map[string]any{"subject": "Ice machine", "owner_team_id": support, "owner_id": nil}})
	take := fmt.Sprintf("/api/records/case/%.0f/take", free["id"])
	if got := c.get(lee, "POST", take, nil); got["owner_id.name"] != "Lee Moss" {
		t.Errorf("Lee took it, and it is %v's", got["owner_id.name"])
	}
	if status, said, _ := c.ask(sue, "POST", take, nil); status != 409 || said != "Lee Moss took it a moment ago." {
		t.Errorf("Sue, a moment later: %d %s", status, said)
	}

	// The queue's teams, each with its open cases, and the team a person's queue shows.
	teams := c.get(sue, "GET", "/api/cases/teams", nil)["list"].([]any)
	if len(teams) != 2 || teams[0].(map[string]any)["id"] != float64(0) || teams[1].(map[string]any)["name"] != "Support" || teams[1].(map[string]any)["open"] != float64(2) || teams[1].(map[string]any)["mine"] != true {
		t.Errorf("the teams: %v", teams)
	}
	if views := c.get(sue, "GET", fmt.Sprint("/api/cases/views?team=", support), nil)["list"].([]any); fmt.Sprint(views) == "" || !strings.Contains(fmt.Sprint(views), "name:skills") {
		t.Errorf("Sue holds a skill, and her views lack My skills: %v", views)
	}
	if status, _, _ := c.ask(sue, "PATCH", "/api/me/settings", map[string]any{"queue_team_id": 999}); status != 400 {
		t.Errorf("a team that holds no cases, for the queue: %d", status)
	}
	if got := c.get(sue, "PATCH", "/api/me/settings", map[string]any{"queue_team_id": support}); got["queue_team_id"] != float64(support) {
		t.Errorf("the queue's team: %v", got)
	}

	// Every act is a tool, and an agent reads what the screens do.
	for tool, arguments := range map[string]map[string]any{"list_routing_skills": nil, "case_teams": nil, "read_routing": nil, "case_routing": {"id": hola["id"]},
		"case_views": {"team": support}, "list_cases": {"view": "open", "team": support}} {
		if text, failed := c.call(ana, tool, arguments); failed {
			t.Errorf("%s: %s", tool, text)
		}
	}
	product, failed := c.call(ana, "add_skill_type", map[string]any{"name": "Product"})
	if failed {
		t.Fatal(product)
	}
	for _, step := range []struct {
		tool      string
		arguments map[string]any
	}{
		{"add_skill", map[string]any{"skill_type_id": 2, "name": "Ovens"}},
		{"change_skill", map[string]any{"id": spanish, "name": "Español", "people": []float64{c.number(sue), c.number(bea)}}},
		{"change_skill_type", map[string]any{"id": language, "name": "Languages"}},
		{"set_person_routing", map[string]any{"id": c.number(sue), "skills": []any{spanish}, "most_open": 5}},
		{"add_routing_rule", map[string]any{"name": "Urgent", "criteria": `Priority = "Urgent"`, "skills": []map[string]any{{"skill": spanish, "minutes": 30}}}},
		{"change_routing_rule", map[string]any{"id": 2, "name": "Urgent ones", "criteria": `Priority = "Urgent"`, "skills": []map[string]any{{"skill": spanish}}, "is_active": false}},
		{"remove_routing_rule", map[string]any{"id": 2}},
		{"set_case_skills", map[string]any{"id": hola["id"], "skills": []any{spanish}}},
		{"take_record", map[string]any{"object": "case", "id": c.get(ana, "POST", "/api/records/case", map[string]any{"values": map[string]any{"subject": "Fryer", "owner_team_id": support, "owner_id": nil}})["id"]}},
	} {
		if text, failed := c.call(ana, step.tool, step.arguments); failed {
			t.Errorf("%s: %s", step.tool, text)
		}
	}
	// An agent gives a support mailbox's cases out automatically, and reads how.
	made, failed := c.call(ana, "connect_mailbox", map[string]any{"address": "help@northwind.example", "team_id": support, "give_out": "turn"})
	var box struct{ ID int64 }
	if failed || json.Unmarshal([]byte(made), &box) != nil {
		t.Fatal(made)
	}
	if text, failed := c.call(ana, "change_mailbox", map[string]any{"id": box.ID, "team_id": support, "give_out": "fewest"}); failed {
		t.Error(text)
	}
	if text, _ := c.call(ana, "read_mailboxes", nil); !strings.Contains(text, `"give_out":"fewest"`) {
		t.Errorf("the mailbox gives its cases out: %s", text)
	}
	// The words an Admin or an agent from Zendesk or Salesforce types lead here.
	for _, try := range []struct {
		who         signed
		typed, want string
	}{{ana, "skills-based routing", "setup skills"}, {ana, "routing attributes", "setup skills"}, {ana, "omnichannel routing", "setup skills"}, {ana, "omni-channel", "setup skills"},
		{ana, "omnichannel routing for email", "setup mail"}, {ana, "auto-assign", "setup mail"},
		{ana, "capacity", "setup people"}, {sue, "omni-channel", "object case"}, {sue, "capacity", "object case"}, {sue, "accept", "object case"}, {sue, "take it", "object case"},
		{sue, "queue", "object case"}, {sue, "queues", "object case"}, {sue, "group", "people people"}, {sue, "my skills", "object case"}} {
		places := c.get(try.who, "GET", "/api/search?q="+url.QueryEscape(try.typed), nil)["go"].([]any)
		if len(places) == 0 || fmt.Sprint(places[0].(map[string]any)["kind"], " ", places[0].(map[string]any)["name"]) != try.want {
			t.Errorf("%s: %q goes to %v, want %s", try.who.Name, try.typed, places, try.want)
		}
	}
	if text, _ := c.call(sue, "read_routing", nil); !strings.Contains(text, "Only an Admin") {
		t.Errorf("Sue's agent read Setup's routing: %s", text)
	}
}
