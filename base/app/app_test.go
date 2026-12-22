package app

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/llocal-app/crm/base/engine"

	"llocal.app/kit"
	"llocal.app/kit/identity"
)

type person struct {
	id, name string
	owner    bool
}

func TestAnAppOfBoats(t *testing.T) {
	migrations, _ := filepath.Abs("../../db/migrations")
	t.Chdir(t.TempDir())
	os.Mkdir("db", 0o755)
	os.Symlink(migrations, "db/migrations")
	os.WriteFile("llocal.json", []byte(`{"shape": "standard", "base": "go", "build": "true", "start": "./server", "port": 8080,
		"roles": [{"name": "admin", "title": "Admin", "about": "Everything"}, {"name": "viewer", "title": "Viewer", "about": "Reads", "default": true}]}`), 0o600)
	pub, key, _ := ed25519.GenerateKey(nil)
	for name, value := range map[string]string{"PORT": "8080", "LLOCAL_URL": "https://harbor.example.llocal.app", "LLOCAL_DATA": t.TempDir(), "LLOCAL_JWKS": string(identity.Keys{"k": pub}.JWKS())} {
		t.Setenv(name, value)
	}
	engine.Register()
	k := kit.New()
	defer k.DB.Close()
	if _, err := k.DB.Exec(`INSERT INTO _user (id, llocal_id, name, email, is_owner) VALUES (1, 'a', 'Ada', 'a@harbor.example', 1), (2, 'b', 'Bo', 'b@harbor.example', 1)`); err != nil {
		t.Fatal(err)
	}
	a, err := Start(Spec{Name: "harbor", Title: "Harbor", Version: "1.0", Parts: []func(*App){func(a *App) {
		a.Places(Place{Kind: "app", Name: "harbor", Label: "Harbor"}, Place{Kind: "page", Name: "tides", Label: "Tides"})
		a.Alias("search", "find_boats")
		a.Get("/api/tides", a.As(func(v *engine.Viewer, _ *http.Request) (any, error) { return map[string]string{"for": v.Name}, nil }))
	}}}, k)
	if err != nil {
		t.Fatal(err)
	}
	ada, bo := person{"a", "Ada", true}, person{"b", "Bo", true}
	send := func(who person, agent, method, path string, header map[string]string, body any) string {
		t.Helper()
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest(method, path, strings.NewReader(string(raw)))
		r.Header.Set(identity.Header, identity.Sign("k", key, identity.Claims{Subject: who.id, Audience: "harbor.example.llocal.app", Agent: agent,
			Expires: time.Now().Add(time.Minute).Unix(), Name: who.name, Email: who.id + "@harbor.example", Owner: who.owner}))
		for name, value := range header {
			r.Header.Set(name, value)
		}
		w := httptest.NewRecorder()
		k.ServeHTTP(w, r)
		if w.Code >= 300 {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		return w.Body.String()
	}
	ask := func(who person, method, path string, body any) (out map[string]any) {
		t.Helper()
		json.Unmarshal([]byte(send(who, "", method, path, nil, body)), &out)
		return out
	}
	ask(ada, "POST", "/api/setup/objects", map[string]any{"label": "Boat", "fields": []map[string]any{{"label": "Length", "type": "number"}, {"label": "Berth", "type": "text"}}})
	flow := ask(ada, "POST", "/api/setup/flows", map[string]any{"name": "Berth new boats", "object": "boat__c", "trigger": "made", "steps": []map[string]any{{"do": "set", "values": map[string]any{"berth__c": "A1"}}}})
	ask(ada, "POST", fmt.Sprint("/api/setup/flows/", flow["id"], "/switch"), map[string]any{"on": true})
	tern := ask(ada, "POST", "/api/records/boat__c", map[string]any{"values": map[string]any{"name": "Tern", "length__c": 8}})["id"]
	for more := true; more; {
		if more, err = a.E.Work(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	ask(ada, "POST", fmt.Sprint("/api/records/boat__c/", tern, "/activities"), map[string]any{"body": "Bo, see her keel", "mentions": []int{2}})
	mcp := func(tool string, arguments map[string]any) string {
		const version = "2026-07-28"
		return send(ada, "Helper", "POST", "/_mcp", map[string]string{"Mcp-Protocol-Version": version, "Mcp-Method": "tools/call", "Mcp-Name": tool},
			map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": tool, "arguments": arguments, "_meta": map[string]string{"io.modelcontextprotocol/protocolVersion": version}}})
	}
	for _, c := range []struct{ what, got, want string }{
		{"the flow berthed her", fmt.Sprint(ask(ada, "GET", fmt.Sprint("/api/records/boat__c/", tern), nil)["berth__c"]), "A1"},
		{"a report counts her", fmt.Sprint(ask(ada, "GET", "/api/reports/run?definition="+url.QueryEscape(`{"object": "boat__c", "values": [{"fn": "sum", "field": "length__c"}]}`), nil)["totals"]), "values:[8]"},
		{"the note rang Bo's bell", fmt.Sprint(ask(bo, "GET", "/api/notifications", nil)["notifications"]), "name:Tern"},
		{"her page is found", fmt.Sprint(ask(ada, "GET", "/api/search?q=tern", nil)["records"]), "name:Tern"},
		{"the app's own page is found", fmt.Sprint(ask(ada, "GET", "/api/search?q=tid", nil)["go"]), "name:tides"},
		{"the app's own route answers", fmt.Sprint(ask(bo, "GET", "/api/tides", nil)), "for:Bo"},
		{"they open in the app", fmt.Sprint(ask(bo, "GET", "/api/catalog", nil)["me"]), "home_app:harbor"},
		{"an agent describes the app", mcp("describe_harbor", map[string]any{"object": "boat__c"}), "berth__c"},
		{"by an old name too", mcp("find_boats", map[string]any{"q": "tern"}), "Tern"},
		{"and is told where to look", mcp("find_records", map[string]any{"object": "boat__c"}), "https://harbor.example.llocal.app/o/boat__c"},
	} {
		if !strings.Contains(c.got, c.want) {
			t.Errorf("%s: %s; want %s", c.what, c.got, c.want)
		}
	}
}
