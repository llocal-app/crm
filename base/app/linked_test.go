package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/llocal-app/crm/base/engine"

	"llocal.app/kit/identity"
)

// Each door for a linked app is open to one kind of call: for a person through it, or with nobody there. Nobody else's is.
func TestWhoComesInAtALinkedAppsDoor(t *testing.T) {
	h := newHarbor(t, func(e *engine.Engine) {
		e.LinkRoles = []string{"viewer"}
		e.Introduces("boat", engine.Introduction{Reads: []string{"name"}, Says: func(row map[string]any, _ string) engine.LinkedRecord {
			return engine.LinkedRecord{Title: engine.Str(row["name"])}
		}})
	}, func(*App) {})
	h.ask(ada, "POST", "/api/records/boat", map[string]any{"values": map[string]any{"name": "Tern"}})
	const host = "harbor.example.llocal.app"
	soon := time.Now().Add(time.Minute).Unix()
	through := func(who person, via, agent string) map[string]string {
		return map[string]string{identity.Header: identity.Sign("k", h.key, identity.Claims{Subject: who.id, Audience: host, Name: who.name, Email: who.id + "@harbor.example", Via: via, Agent: agent, Expires: soon})}
	}
	callers := []map[string]string{through(bo, "", ""), through(bo, "", "Helper"), through(bo, "yard", ""),
		{identity.Header: "", identity.MachineHeader: identity.SignMachine("k", h.key, identity.Machine{Audience: host, App: "yard", Roles: []string{"viewer"}, Expires: soon})}}
	for _, x := range []struct {
		method, path string
		body         any
		want         string
	}{
		{"GET", "/api/bound?object=boat&ids=1", nil, "403 403 200 403"},
		{"POST", "/api/bound/boat/1", map[string]any{"kind": "chore", "from": 5}, "403 403 404 404"},
		{"GET", "/api/bound/boat/1", nil, "405 405 405 405"},
		{"POST", "/api/bound/boat/1/part", map[string]any{"kind": "chore", "from": 5}, "404 404 404 404"},
		{"GET", "/api/linked/boat/1", nil, "200 200 200 403"},
		{"POST", "/api/linked/boat/1", map[string]any{"app": "yard", "kind": "chore", "there": 5}, "404 404 404 403"},
		{"POST", "/api/linked/boat/1/part", map[string]any{"app": "yard", "kind": "chore", "there": 5}, "404 404 404 403"},
		{"POST", "/api/bound", map[string]any{"object": "boat", "id": 1, "kind": "chore", "from": 5, "did": "gone"}, "403 403 403 200"},
		{"GET", "/api/bound/tools", nil, "403 403 200 200"},
		{"GET", "/api/records/boat", nil, "200 200 200 200"},
		{"POST", "/api/records/boat", map[string]any{"values": map[string]any{"name": "Gull"}}, "403 403 403 403"},
		{"GET", "/api/catalog", nil, "200 200 200 403"},
		{"POST", "/api/linked/sight", map[string]any{}, "200 200 200 403"},
	} {
		var got []string
		for _, header := range callers {
			status, _ := h.try(bo, "", x.method, x.path, header, x.body)
			got = append(got, fmt.Sprint(status))
		}
		if said := strings.Join(got, " "); said != x.want {
			t.Errorf("%s %s answers a person, their agent, a linked app for them and one with nobody there %s; want %s", x.method, x.path, said, x.want)
		}
	}
	if said := h.tool(bo, "search", map[string]any{"q": "ter"}); !strings.Contains(said, `\"title\":\"Tern\"`) || !strings.Contains(said, `\"address\":\"/o/boat/1\"`) {
		t.Errorf("the search other apps ask: %s", said)
	}
	if _, said := h.try(bo, "", "GET", "/api/bound/tools", callers[3], nil); !strings.Contains(said, "create_record") || strings.Contains(said, "find_records") || strings.Contains(said, "bound") || strings.Contains(said, "flow") {
		t.Errorf("what a linked app's flows may do here: %s", said)
	}
}
