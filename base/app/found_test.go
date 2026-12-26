package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/llocal-app/crm/base/define"
	"github.com/llocal-app/crm/base/engine"
)

// Dee finds nobody else in this app, and is told of nobody by any road, but for who is named on what Dee reads.
func TestWhoFindsWhom(t *testing.T) {
	a := newHarbor(t, func(e *engine.Engine) {
		e.Define(define.App{Objects: []define.Object{{Name: "log", Label: "Log", Fields: []define.Field{define.RichText("words", "Words")}}}})
		e.PeopleFound(func(s *engine.Select, rec string) string {
			if s.Viewer().Name != "Dee" {
				return ""
			}
			return rec + ".id = " + s.Arg(s.Viewer().Self())
		})
	}, func(*App) {})
	log := a.ask(ada, "POST", "/api/records/log", map[string]any{"values": map[string]any{"name": "March", "words": "[@Bo](mention:2) was here"}})["id"]
	on := fmt.Sprint("/api/records/log/", log)
	for _, path := range []string{"/api/records/user?fields=name", "/api/records/user/3", "/api/records/user?fields=name&filter=name%20contains%20Cal", "/api/search?object=user&q=Cal",
		"/api/names?of=person-4,person-3", "/api/shared", on + "/readers"} {
		if _, said := a.try(bo, "", "GET", path, nil, nil); !strings.Contains(said, "Cal") {
			t.Errorf("Bo, by %s: %s", path, said)
		}
		if _, said := a.try(dee, "", "GET", path, nil, nil); strings.Contains(said, "Cal") {
			t.Errorf("Dee, by %s: %s", path, said)
		}
	}
	shared := fmt.Sprint("/api/shared/report/", a.ask(dee, "POST", "/api/reports", map[string]any{"name": "Mine", "definition": map[string]any{"object": "log"}})["id"])
	for whom, want := range map[int]int{4: 200, 3: 400} {
		says := fmt.Sprintf("[@them](mention:%d) is off", whom)
		for _, x := range []struct {
			method, path string
			body         any
		}{
			{"PUT", shared, map[string]any{"shared": []map[string]any{{"with": "user", "whom": fmt.Sprint(whom)}}}},
			{"POST", on + "/activities", map[string]any{"body": says}},
			{"PATCH", on, map[string]any{"values": map[string]any{"words": "[@Bo](mention:2) was here, " + says}}},
			{"POST", fmt.Sprint(on, "/followers/", whom), nil},
		} {
			if status, said := a.try(dee, "", x.method, x.path, nil, x.body); status != want || strings.Contains(said, "Cal") {
				t.Errorf("Dee, %s %s of %d: %d %s", x.method, x.path, whom, status, said)
			}
		}
	}
	if said := fmt.Sprint(a.ask(dee, "GET", "/api/names?of=person-2", nil), a.tool(dee, "get_record", map[string]any{"object": "log", "id": log})); !strings.Contains(said, "map[]") || !strings.Contains(said, "Bo") || !strings.Contains(said, "Ada") {
		t.Errorf("who is named on the log, to Dee: %s", said)
	}
}
