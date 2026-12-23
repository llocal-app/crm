package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

var docks = engine.Audience{
	Kind: "dock", Label: i18n.T("harbor.dock", "Dock"), Named: `SELECT 7 AS id, 'North dock' AS name UNION ALL SELECT 8, 'Hidden dock'`,
	Offered: func(*engine.Viewer) string { return `SELECT 7 AS id, 'North dock' AS name` },
	Among: func(v *engine.Viewer, _ string) string {
		return fmt.Sprintf(`SELECT 7 AS id WHERE %t`, v.Name == "Dee")
	},
}

func TestWhoOpensChangesAndStarsWhatIsShared(t *testing.T) {
	h := newHarbor(t, func(e *engine.Engine) {
		e.SharedWith(docks)
		e.Saves(engine.Thing{Kind: "plan", Table: "sail_plan", Page: "/plans/{id}", Called: i18n.T("harbor.plan", "Sail plan"), None: i18n.T("harbor.no_plan", "There’s no such plan."), Theirs: i18n.T("harbor.plan_theirs", "This plan is {person}’s."),
			Of: func(context.Context, int64) (string, func(*engine.Viewer) (bool, error), error) {
				return "South dock", func(v *engine.Viewer) (bool, error) { return v.Name != "Dee", nil }, nil
			}})
	}, func(*App) {})
	h.ask(ada, "POST", "/api/records/boat", map[string]any{"values": map[string]any{"name": "Tern", "length": 8}})
	definition := map[string]any{"object": "boat", "columns": []string{"name"}}
	id := func(v any) string { return fmt.Sprintf("%.0f", v) }
	make := map[string]func() string{
		"report": func() string {
			return id(h.ask(bo, "POST", "/api/reports", map[string]any{"name": "Boats", "definition": definition})["id"])
		},
		"dashboard": func() string {
			return id(h.ask(bo, "POST", "/api/dashboards", map[string]any{"name": "Harbor", "tiles": []any{map[string]any{"kind": "note", "settings": map[string]any{"text": "**Tides**"}}}})["id"])
		},
		"view": func() string {
			return id(h.ask(bo, "POST", "/api/views/boat", map[string]any{"name": "Long", "is_mine": true, "scope": "all", "columns": []string{"name"}})["id"])
		},
		"plan": func() string {
			res, err := h.DB.Exec(`INSERT INTO sail_plan (name, user_id) VALUES ('Storm', 2)`)
			if err != nil {
				t.Fatal(err)
			}
			n, _ := res.LastInsertId()
			return fmt.Sprint(n)
		},
	}
	got := func(path string) func(person, string) bool {
		return func(who person, id string) bool {
			status, _ := h.try(who, "", "GET", strings.ReplaceAll(path, "ID", id), nil, nil)
			return status == 200
		}
	}
	has := func(path, mark string) func(person, string) bool {
		return func(who person, id string) bool {
			_, said := h.try(who, "", "GET", path, nil, nil)
			return strings.Contains(said, strings.ReplaceAll(mark, "ID", id))
		}
	}
	roads := map[string]map[string]func(person, string) bool{
		"report": {
			"by its number": got("/api/reports/ID"), "run": got("/api/reports/run?id=ID"), "its rows": got("/api/reports/rows?id=ID"), "exported": got("/api/reports/export?id=ID"),
			"its schedule": got("/api/reports/ID/schedule"), "in the list": has("/api/reports", `"id":ID,"name":"Boats"`),
			"by a tool": func(who person, id string) bool {
				return strings.Contains(h.tool(who, "run_report", map[string]any{"id": json.Number(id)}), `\"count\":1`)
			},
		},
		"dashboard": {"by its number": got("/api/dashboards/ID"), "in the list": has("/api/dashboards", `"id":ID,"name":"Harbor"`), "by its name": has("/api/search?q=harb", `"name":"/dashboards/ID","label":"Harbor"`)},
		"view": {
			"in the catalog": has("/api/catalog", `"id":ID,"name":"Long"`),
			"in a gadget":    got(`/api/gadgets/list?settings=%7B%22view%22%3AID%7D`),
		},
		"plan": {"by its name": has("/api/search?q=sto", `"name":"/plans/ID","label":"Storm"`)},
	}
	change := map[string]func(person, string) int{
		"report": func(who person, id string) int {
			status, _ := h.try(who, "", "PUT", "/api/reports/"+id, nil, map[string]any{"name": "Boats", "definition": definition})
			return status
		},
		"dashboard": func(who person, id string) int {
			status, _ := h.try(who, "", "PUT", "/api/dashboards/"+id, nil, map[string]any{"name": "Harbor", "tiles": []any{}})
			return status
		},
		"view": func(who person, id string) int {
			status, _ := h.try(who, "", "POST", "/api/views/boat", nil, map[string]any{"id": json.Number(id), "name": "Long", "scope": "all", "columns": []string{"name"}})
			return status
		},
	}
	throw := map[string]string{"report": "/api/reports/", "dashboard": "/api/dashboards/", "view": "/api/views/"}
	with := func(kind, whom string, edit bool) []engine.Share {
		return []engine.Share{{With: kind, Whom: whom, Edit: edit}}
	}
	const opens, changes = "ok", "ok, changes"
	for _, x := range []struct {
		what               string
		by                 person
		shared             []engine.Share
		ada, bo, cal, dee_ string
	}{
		{"nobody", bo, []engine.Share{}, "", changes, "", ""},
		{"a person", bo, with("user", "4", false), changes, changes, "", opens},
		{"a person who may change it", bo, with("user", "4", true), changes, changes, "", changes},
		{"a team, whose reader stays one", bo, with("team", "5", true), changes, changes, opens, ""},
		{"the app's own audience", bo, with("dock", "7", true), changes, changes, "", changes},
		{"everyone", ada, with("everyone", "", false), changes, changes, opens, opens},
		{"everyone, to change", ada, with("everyone", "", true), changes, changes, opens, changes},
	} {
		for kind, made := range make {
			thing := made()
			if x.by == ada {
				h.ask(bo, "PUT", "/api/shared/"+kind+"/"+thing, map[string]any{"shared": with("user", "1", false)})
			}
			h.ask(x.by, "PUT", "/api/shared/"+kind+"/"+thing, map[string]any{"shared": x.shared})
			for who, want := range map[person]string{ada: x.ada, bo: x.bo, cal: x.cal, dee: x.dee_} {
				if path := throw[kind]; path != "" && (who == cal || who == dee) {
					if status, _ := h.try(who, "", "DELETE", path+thing, nil, nil); status < 400 {
						t.Errorf("a %s shared with %s was thrown away by %s", kind, x.what, who.name)
					}
				}
				// Dee can't open the dock the plan is part of, so nothing names it to them, however it is shared.
				named := want != "" && (kind != "plan" || who != dee)
				for road, open := range roads[kind] {
					if open(who, thing) != named {
						t.Errorf("a %s shared with %s, %s, for %s: open is %t", kind, x.what, road, who.name, !named)
					}
				}
				star, _ := h.try(who, "", "POST", "/api/shared/"+kind+"/"+thing+"/star", nil, nil)
				share, said := h.try(who, "", "GET", "/api/shared/"+kind+"/"+thing, nil, nil)
				if (star == 204) != (want != "") || (share == 200) != (want != "") || want != "" && !strings.Contains(said, `"is_starred":true`) {
					t.Errorf("a %s shared with %s, for %s: starred %d, read %d %s", kind, x.what, who.name, star, share, said)
				}
				if page := map[string]string{"dashboard": "/dashboards/", "plan": "/plans/"}[kind]; page != "" && has("/api/starred", `"name":"`+page+`ID"`)(who, thing) != named {
					t.Errorf("a %s shared with %s, for %s: among the starred is %t", kind, x.what, who.name, !named)
				}
				wants := map[string]int{"": http.StatusNotFound, opens: http.StatusForbidden, changes: http.StatusOK}[want]
				again, _ := h.try(who, "", "PUT", "/api/shared/"+kind+"/"+thing, nil, map[string]any{"shared": x.shared})
				if again != wants {
					t.Errorf("a %s shared with %s, shared again by %s: %d", kind, x.what, who.name, again)
				}
				if change[kind] != nil {
					if status := change[kind](who, thing); status != wants {
						t.Errorf("a %s shared with %s, changed by %s: %d", kind, x.what, who.name, status)
					}
				}
			}
		}
	}

	storm := "/api/shared/plan/" + make["plan"]()
	h.ask(bo, "PUT", storm, map[string]any{"shared": with("user", "1", true)})
	plan := h.ask(ada, "PUT", storm, map[string]any{"shared": slices.Concat(with("everyone", "", false), with("user", "4", false), with("user", "3", false), with("dock", "7", false))})
	out := map[string]any{"of": plan["of"]}
	for _, one := range plan["shared"].([]any) {
		out[one.(map[string]any)["with"].(string)+fmt.Sprint(one.(map[string]any)["whom"])] = one.(map[string]any)["shut"]
	}
	if said := fmt.Sprint(out); said != "map[dock7:1 everyone<nil>:1 of:South dock user3:<nil> user4:1]" {
		t.Errorf("those who can't open what a plan is part of: %s", said)
	}

	kept := h.ask(bo, "POST", "/api/reports", map[string]any{"name": "Fleet", "folder": "Harbor", "definition": definition})
	h.ask(bo, "PUT", "/api/reports/"+id(kept["id"]), map[string]any{"name": "The fleet", "definition": definition})
	if status, said := h.try(cal, "", "GET", "/api/reports/"+id(kept["id"]), nil, nil); status != 200 || !strings.Contains(said, `"folder":"Harbor"`) {
		t.Errorf("a report of another name left its folder: %d %s", status, said)
	}

	thing := make["report"]()
	for _, x := range []struct {
		what   string
		who    person
		path   string
		body   any
		status int
	}{
		{"an audience the reader can't see", bo, "/api/shared/report/" + thing, map[string]any{"shared": with("dock", "8", false)}, 400},
		{"a kind there is none of", bo, "/api/shared/letter/" + thing, map[string]any{"shared": with("everyone", "", false)}, 404},
		{"a view, with everyone, by no Admin", bo, "/api/shared/view/" + make["view"](), map[string]any{"shared": with("everyone", "", false)}, 403},
		{"to a person who may change it", bo, "/api/shared/report/" + thing, map[string]any{"shared": with("user", "4", true)}, 200},
		{"handed on by whoever may only change it", dee, "/api/shared/report/" + thing, map[string]any{"owner_id": 4}, 403},
		{"handed on by an Admin", ada, "/api/shared/report/" + thing, map[string]any{"owner_id": 3}, 200},
		{"and changed by who had it", bo, "/api/shared/report/" + thing, map[string]any{"shared": []any{}}, 404},
		{"kept by who has it now", cal, "/api/shared/report/" + thing, map[string]any{"shared": []any{}}, 200},
		{"out of an Admin's sight", ada, "/api/shared/report/" + thing, map[string]any{"owner_id": 1}, 404},
	} {
		if status, said := h.try(x.who, "", "PUT", x.path, nil, x.body); status != x.status {
			t.Errorf("%s: %d %s; want %d", x.what, status, said, x.status)
		}
	}
	h.DB.Exec(`UPDATE _user SET gone_at = '2026-12-01T00:00:00Z' WHERE id = 3`)
	h.ask(ada, "PUT", "/api/shared/report/"+thing, map[string]any{"owner_id": 1})
	h.ask(ada, "PUT", "/api/shared/report/"+thing, map[string]any{"shared": with("everyone", "", true)})
	h.ask(ada, "DELETE", "/api/reports/"+thing, nil)
	if next := make["report"](); next != thing || h.count(`SELECT count(*) FROM share WHERE kind = 'report' AND thing = `+next) != 0 {
		t.Errorf("report %s took the number of %s and kept whom it was shared with", next, thing)
	}
}

func (h *harbor) count(query string) (n int) {
	h.t.Helper()
	if err := h.DB.QueryRow(query).Scan(&n); err != nil {
		h.t.Fatal(err)
	}
	return n
}
