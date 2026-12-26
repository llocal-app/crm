package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"llocal.app/kit"
)

// A person, a team and business hours are numbered apart from the records. What hangs on a record is that record's alone, by every
// route and tool that takes an object and a number, and by every list that looks for what hangs on one.
func TestWhatHangsOnARecordIsNobodyElses(t *testing.T) {
	c := start(t)
	vic := signed{ID: "v1c", Name: "Vic Lund", Email: "vic@northwind.example", Roles: []string{"viewer"}}
	c.roster(ana, vic)
	id := int64(c.get(ana, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Zebra One", "amount": 100, "close_date": "2027-01-31", "description": "zebra"}})["id"].(float64))
	on := fmt.Sprint("/api/records/opportunity/", id)
	for _, x := range []struct {
		method, path string
		body         any
	}{
		{"PATCH", "", map[string]any{"values": map[string]any{"name": "Zebra Two", "amount": 200, "next_step": "zebra"}}},
		{"POST", "/activities", map[string]any{"kind": "note", "body": "zebra"}},
		{"POST", "/tags", map[string]any{"name": "zebra"}},
		{"POST", "/files?name=zebra.txt", "zebra"},
		{"POST", "/follow", nil},
	} {
		if status, said, _ := c.ask(ana, x.method, on+x.path, x.body); status >= 300 {
			t.Fatalf("%s %s: %d %s", x.method, x.path, status, said)
		}
	}
	if _, err := c.DB.Exec(`INSERT OR IGNORE INTO _user (id, llocal_id, name) VALUES (?1, 'x', 'Xan Ode'); INSERT OR IGNORE INTO _group (id, llocal_id, name) VALUES (?1, 'x', 'North');
		INSERT OR IGNORE INTO business_hours (id, name, time_zone) VALUES (?1, 'Nights', 'UTC')`, id); err != nil {
		t.Fatal(err)
	}
	hung := func() (all string) {
		if err := c.DB.QueryRow(`SELECT json_array((SELECT count(*) FROM field_history), (SELECT count(*) FROM conversation_link), (SELECT count(*) FROM record_tag), (SELECT count(*) FROM file), (SELECT count(*) FROM upload),
			(SELECT count(*) FROM follower), (SELECT count(*) FROM recent_view), (SELECT count(*) FROM bond), (SELECT count(*) FROM record))`).Scan(&all); err != nil {
			t.Fatal(err)
		}
		return all
	}
	was := hung()

	others := []string{"user", "team", "business_hours"}
	at := func(route, object string) string {
		return strings.NewReplacer("{object}", object, "{id}", fmt.Sprint(id), "{person}", "1", "{name}", "zebra", "{change}", "1").Replace(route)
	}
	routes := 0
	if err := chi.Walk(c.App, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if !strings.Contains(route, "/{object}/{id}") || strings.HasPrefix(route, "/api/v1/") {
			return nil
		}
		for _, object := range others {
			for _, who := range []signed{vic, ana} {
				status, said, _ := c.ask(who, method, at(route, object), map[string]any{"name": "x", "body": "x", "kind": "note", "total_bytes": 5, "from": 1, "stage": 1, "values": map[string]any{"name": "x"},
					"app": "projects", "there": 1, "skipped": "x"})
				// Somebody is read by their number, and whoever looks at nothing any more may say so.
				if own := method == "GET" && route == "/api/records/{object}/{id}" || method == "DELETE" && strings.HasSuffix(route, "/presence"); !own && status < 300 || strings.Contains(strings.ToLower(said), "zebra") {
					t.Errorf("%s: %s %s: %d %s", who.Name, method, at(route, object), status, said)
				}
			}
		}
		routes++
		return nil
	}); err != nil || routes < 30 {
		t.Errorf("%d routes: %v", routes, err)
	}
	for _, object := range others {
		for _, by := range []string{"q=zebra", "tag=zebra", "scope=watched", "scope=recent", "scope=worked", "scope=starred", "scope=waiting", "totals=&q=zebra"} {
			if status, said, _ := c.ask(vic, "GET", "/api/records/"+object+"?fields=name&"+by, nil); status != 400 {
				t.Errorf("%s by %s: %d %s", object, by, status, said)
			}
		}
	}

	const version = "2026-07-28"
	r := httptest.NewRequest("POST", "/_mcp", strings.NewReader(`{"jsonrpc": "2.0", "id": 1, "method": "tools/list", "params": {"_meta": {"io.modelcontextprotocol/protocolVersion": "`+version+`"}}}`))
	as := vic
	as.Agent = "Claude"
	c.sign(r, as)
	r.Header.Set("Mcp-Protocol-Version", version)
	r.Header.Set("Mcp-Method", "tools/list")
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	var listed struct {
		Result struct {
			Tools []struct {
				Name string
				Meta map[string]string `json:"_meta"`
			}
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	tools := 0
	for _, tool := range listed.Result.Tools {
		if route := tool.Meta[kit.RouteMeta]; !strings.Contains(route, "/{object}/{id}") || route == "GET /api/records/{object}/{id}" {
			continue
		}
		tools++
		for _, object := range others {
			if said, failed := c.call(vic, tool.Name, map[string]any{"object": object, "id": id, "name": "zebra", "body": "x"}); !failed || strings.Contains(strings.ToLower(said), "zebra") {
				t.Errorf("%s of %s: %s", tool.Name, object, said)
			}
		}
	}
	if tools < 10 {
		t.Errorf("%d tools", tools)
	}
	if now := hung(); now != was {
		t.Errorf("what hangs on records changed: %s, was %s", now, was)
	}
}
