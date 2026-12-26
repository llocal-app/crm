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
	"strings"
	"testing"
	"time"

	"github.com/llocal-app/crm/base/define"
	"github.com/llocal-app/crm/base/engine"
	tables "github.com/llocal-app/crm/base/sql"

	"llocal.app/kit"
	"llocal.app/kit/identity"
)

type person struct {
	id, name string
	owner    bool
	role     string
}

type harbor struct {
	*App
	t   testing.TB
	key ed25519.PrivateKey
}

func newHarbor(t testing.TB, more func(*engine.Engine), part func(*App)) *harbor {
	t.Helper()
	return harborAt(t, "https://harbor.example.llocal.app", nil, more, part)
}

func harborAt(t testing.TB, address string, installs *Installs, more func(*engine.Engine), part func(*App)) *harbor {
	t.Helper()
	t.Chdir(t.TempDir())
	os.MkdirAll("db/migrations", 0o755)
	if err := tables.Write("db/migrations"); err != nil {
		t.Fatal(err)
	}
	os.WriteFile("llocal.json", []byte(`{"shape": "standard", "base": "go", "build": "true", "start": "./server", "port": 8080,
		"roles": [{"name": "admin", "title": "Admin", "about": "Everything"}, {"name": "hand", "title": "Hand", "about": "Works"},
		{"name": "viewer", "title": "Viewer", "about": "Reads", "default": true}]}`), 0o600)
	pub, key, _ := ed25519.GenerateKey(nil)
	for name, value := range map[string]string{"PORT": "8080", "LLOCAL_URL": address, "LLOCAL_DATA": t.TempDir(), "LLOCAL_JWKS": string(identity.Keys{"k": pub}.JWKS())} {
		t.Setenv(name, value)
	}
	engine.Register()
	k := kit.New()
	t.Cleanup(func() { k.DB.Close() })
	if _, err := k.DB.Exec(`INSERT INTO _user (id, llocal_id, name, email, is_owner) VALUES (1, 'a', 'Ada', 'a@harbor.example', 1), (2, 'b', 'Bo', 'b@harbor.example', 0),
		(3, 'c', 'Cal', 'c@harbor.example', 0), (4, 'd', 'Dee', 'd@harbor.example', 0); INSERT INTO _group (id, llocal_id, name) VALUES (5, 'yard', 'Yard'); INSERT INTO _user_group VALUES (3, 5);
		CREATE TABLE sail_plan (id INTEGER PRIMARY KEY, name TEXT NOT NULL, user_id INTEGER REFERENCES _user(id)) STRICT`); err != nil {
		t.Fatal(err)
	}
	boats := func(e *engine.Engine) {
		e.Define(define.App{
			Roles:   []define.Role{{Name: "hand", May: "create read edit delete"}, {Name: "viewer", May: "read"}},
			Tabs:    []define.Tabs{{Group: "harbor", Objects: "boat"}},
			Objects: []define.Object{{Name: "boat", Label: "Boat", Fields: []define.Field{define.Number("length", "Length"), define.Text("berth", "Berth")}}},
		})
	}
	a, err := Start(Spec{Name: "harbor", Title: "Harbor", Version: "1.0", Engine: []func(*engine.Engine){boats, more}, Parts: []func(*App){part}, Installs: installs}, k)
	if err != nil {
		t.Fatal(err)
	}
	return &harbor{a, t, key}
}

var ada, bo, cal, dee = person{"a", "Ada", true, "admin"}, person{"b", "Bo", false, "viewer"}, person{"c", "Cal", false, "viewer"}, person{"d", "Dee", false, "hand"}

func (h *harbor) sign(r *http.Request, who person, agent string) {
	r.Header.Set(identity.Header, identity.Sign("k", h.key, identity.Claims{Subject: who.id, Audience: "harbor.example.llocal.app", Agent: agent,
		Expires: time.Now().Add(time.Minute).Unix(), Name: who.name, Email: who.id + "@harbor.example", Owner: who.owner, Roles: []string{who.role}}))
}

func (h *harbor) try(who person, agent, method, path string, header map[string]string, body any) (int, string) {
	raw, _ := json.Marshal(body)
	r := httptest.NewRequest(method, path, strings.NewReader(string(raw)))
	h.sign(r, who, agent)
	for name, value := range header {
		r.Header.Set(name, value)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

func (h *harbor) ask(who person, method, path string, body any) (out map[string]any) {
	h.t.Helper()
	status, said := h.try(who, "", method, path, nil, body)
	if status >= 300 {
		h.t.Fatalf("%s %s: %d %s", method, path, status, said)
	}
	json.Unmarshal([]byte(said), &out)
	return out
}

func (h *harbor) tool(who person, tool string, arguments map[string]any) string {
	const version = "2026-07-28"
	_, said := h.try(who, "Helper", "POST", "/_mcp", map[string]string{"Mcp-Protocol-Version": version, "Mcp-Method": "tools/call", "Mcp-Name": tool},
		map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": tool, "arguments": arguments, "_meta": map[string]string{"io.modelcontextprotocol/protocolVersion": version}}})
	return said
}

func TestAnAppOfBoats(t *testing.T) {
	a := newHarbor(t, func(*engine.Engine) {}, func(a *App) {
		a.Places(Place{Kind: "app", Name: "harbor", Label: "Harbor"}, Place{Kind: "page", Name: "tides", Label: "Tides"})
		a.PlacesOf(func(_ context.Context, v *engine.Viewer) ([]Place, error) {
			return []Place{{Kind: "page", Name: "berths/" + v.Name, Label: "Berths", Also: []string{"Moorings"}}}, nil
		})
		a.Alias("search", "find_boats")
		a.Get("/api/tides", a.As(func(v *engine.Viewer, _ *http.Request) (any, error) { return map[string]string{"for": v.Name}, nil }))
		a.Get("/api/moorings", a.As(func(*engine.Viewer, *http.Request) (any, error) {
			free, taken := make([]string, 900), []int{1, 2}
			for i := range free {
				free[i] = fmt.Sprintf("buoy %03d %s", i, strings.Repeat("~", 60))
			}
			return map[string]any{"free": free, "taken": taken, "of": "Harbor"}, nil
		}))
		a.Tool("GET /api/moorings", kit.Tool{Name: "list_moorings", Title: "List the moorings", Description: "Every mooring."})
	})
	ask, mcp := a.ask, func(tool string, arguments map[string]any) string { return a.tool(ada, tool, arguments) }
	flow := ask(ada, "POST", "/api/setup/flows", map[string]any{"name": "Berth new boats", "object": "boat", "trigger": "made", "steps": []map[string]any{{"do": "set", "values": map[string]any{"berth": "A1"}}}})
	ask(ada, "POST", fmt.Sprint("/api/setup/flows/", flow["id"], "/switch"), map[string]any{"on": true})
	tern := ask(ada, "POST", "/api/records/boat", map[string]any{"values": map[string]any{"name": "Tern", "length": 8.5}})["id"]
	for more, err := true, error(nil); more; {
		if more, err = a.E.Work(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	ask(ada, "POST", fmt.Sprint("/api/records/boat/", tern, "/activities"), map[string]any{"body": "Bo, see her keel", "mentions": []int{2}})
	company := ask(ada, "GET", "/api/setup/company", nil)
	company["languages"] = []string{"en", "pl"}
	ask(ada, "PUT", "/api/setup/company", company)
	taken := func(language, separator any) string {
		ask(bo, "PATCH", "/api/me/settings", map[string]any{"language": language, "csv_separator": separator})
		_, said := a.try(bo, "", "GET", "/api/reports/export?definition="+url.QueryEscape(`{"object": "boat", "columns": ["name", "length"]}`), nil, nil)
		return said
	}
	for _, c := range []struct{ what, got, want string }{
		{"a sheet is split as its reader's Excel expects", taken("en", nil), "Tern,8.5\n"},
		{"by semicolons where a comma is the decimal mark", taken("pl", nil), "\ufeffBoat Name;Length\nTern;8,5\n"},
		{"or as they chose", taken("pl", ",") + taken("en", ";"), "Tern,8.5\n\ufeffBoat Name;Length\nTern;8,5\n"},
		{"the flow berthed her", fmt.Sprint(ask(ada, "GET", fmt.Sprint("/api/records/boat/", tern), nil)["berth"]), "A1"},
		{"a report counts her", fmt.Sprint(ask(ada, "GET", "/api/reports/run?definition="+url.QueryEscape(`{"object": "boat", "values": [{"fn": "sum", "field": "length"}]}`), nil)["totals"]), "values:[8.5]"},
		{"the note rang Bo's bell", fmt.Sprint(ask(bo, "GET", "/api/notifications", nil)["notifications"]), "name:Tern"},
		{"her page is found", fmt.Sprint(ask(ada, "GET", "/api/search?q=tern", nil)["records"]), "name:Tern"},
		{"the app's own page is found", fmt.Sprint(ask(ada, "GET", "/api/search?q=tid", nil)["go"]), "name:tides"},
		{"and a page of whoever looks, by its other name", fmt.Sprint(ask(bo, "GET", "/api/search?q=moor", nil)["go"]), "name:berths/Bo"},
		{"the app's own route answers", fmt.Sprint(ask(bo, "GET", "/api/tides", nil)), "for:Bo"},
		{"they open in the app", fmt.Sprint(ask(bo, "GET", "/api/catalog", nil)["me"]), "home_app:harbor"},
		{"an agent describes the app", mcp("describe_harbor", map[string]any{"object": "boat"}), "berth"},
		{"by an old name too", mcp("find_boats", map[string]any{"q": "tern"}), "Tern"},
		{"a list too long for one answer is begun", mcp("list_moorings", nil), "buoy 000"},
		{"with what else there is", mcp("list_moorings", nil), "\"of\\\":\\\"Harbor\\\""},
		{"and where it goes on", mcp("list_moorings", nil), "free:42"},
		{"which is read from there to the end", mcp("list_moorings", map[string]any{"rest": "free:880"}), "buoy 899"},
		{"and nowhere else", mcp("list_moorings", map[string]any{"rest": "free:900"}), "as it gave it"},
		{"and is told where to look", mcp("find_records", map[string]any{"object": "boat"}), "https://harbor.example.llocal.app/o/boat"},
	} {
		if !strings.Contains(c.got, c.want) {
			t.Errorf("%s: %s; want %s", c.what, c.got, c.want)
		}
	}
}
