package app

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/llocal-app/crm/base/app"
)

// machine sends a request with a key, as a machine outside does, and answers the status and body.
func (c *crm) machine(key, method, path string, body any) (int, string) {
	c.t.Helper()
	raw, _ := json.Marshal(body)
	r := httptest.NewRequest(method, path, strings.NewReader(string(raw)))
	if body == nil {
		r = httptest.NewRequest(method, path, nil)
	}
	if key != "" {
		r.Header.Set("Authorization", "Bearer "+key)
	}
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	return w.Code, strings.TrimSpace(w.Body.String())
}

// post sends what an outside system posts to an address that takes data in.
func (c *crm) post(path, kind, body string) (int, string) {
	r := httptest.NewRequest("POST", path, strings.NewReader(body))
	r.Header.Set("Content-Type", kind)
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	return w.Code, strings.TrimSpace(w.Body.String())
}

// A machine with a key calls the API at /api/v1 with its role's access and no one's session:
// the record routes, upsert, describe and the OpenAPI the catalog makes, and nothing else.
func TestTheAPIForMachines(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	made := c.get(ana, "POST", "/api/setup/keys", map[string]any{"name": "Zapier", "role": "sales"})
	key := made["key"].(string)
	if status, said := c.machine(key, "GET", "/api/v1/describe", nil); status != 200 || !strings.Contains(said, `"name":"lead"`) {
		t.Fatalf("describe with a key: %d %s", status, said)
	}
	status, said := c.machine(key, "POST", "/api/v1/records/lead", map[string]any{"values": map[string]any{"last_name": "Reyes", "company": "Acme", "email": "dana@acme.example"}})
	var lead map[string]any
	if json.Unmarshal([]byte(said), &lead); status != 200 || lead["company"] != "Acme" || lead["url"] != crmAt+fmt.Sprintf("/o/lead/%.0f", lead["id"]) {
		t.Fatalf("a record made with a key: %d %s", status, said)
	}
	if through := c.text(`SELECT created_through FROM record WHERE id = ?`, lead["id"]); through != "API: Zapier" {
		t.Errorf("made through %q", through)
	}
	status, said = c.machine(key, "POST", "/api/v1/records/lead/upsert", map[string]any{"key": "email", "values": map[string]any{"email": "DANA@acme.example", "title": "Buyer"}})
	if !strings.Contains(said, `"outcome":"changed"`) || !strings.Contains(said, fmt.Sprintf(`"id":%.0f`, lead["id"])) {
		t.Errorf("upsert with a key: %d %s", status, said)
	}
	c.get(ana, "POST", "/api/setup/fields", map[string]any{"object": "lead", "label": "Shop Id", "type": "text", "is_unique": true})
	status, said = c.machine(key, "GET", "/api/v1/openapi", nil)
	var doc struct {
		Servers    []struct{ URL string }
		Paths      map[string]map[string]struct{ OperationID, Summary string }
		Components struct {
			Schemas map[string]struct{ Properties map[string]any }
		}
	}
	if json.Unmarshal([]byte(said), &doc); status != 200 || doc.Servers[0].URL != crmAt+"/api/v1" || doc.Paths["/records/lead/upsert"] == nil || doc.Components.Schemas["lead"].Properties["shop_id__c"] == nil {
		t.Errorf("the OpenAPI description: %d %.300s", status, said)
	}
	for path, methods := range doc.Paths {
		for method, one := range methods {
			if one.OperationID == "" || one.Summary == "" {
				t.Errorf("%s %s isn't said to do anything", method, path)
			}
		}
	}
	for _, path := range []string{"/records/{object}/{id}/files", "/uploads/{id}", "/dashboards", "/setup/audit", "/records/{object}/{id}/followers/{person}"} {
		if doc.Paths[path] == nil {
			t.Errorf("%s answers a key and isn't in the description", path)
		}
	}
	for _, path := range []string{"/api/v1/setup/access", "/api/v1/me/settings", "/api/v1/events", "/api/v1/setup/keys", "/api/v1/records/lead/1/view"} {
		if status, _ := c.machine(key, "GET", path, nil); status != 404 {
			t.Errorf("a key reached %s: %d", path, status)
		}
	}
	if status, _ := c.machine("", "GET", "/api/v1/records/lead", nil); status != 401 {
		t.Errorf("no key: %d", status)
	}
	r := httptest.NewRequest("GET", "/api/v1/records/lead", nil)
	c.sign(r, ana)
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Errorf("a person's session with no key at /api/v1: %d", w.Code)
	}

	reader := c.get(ana, "POST", "/api/setup/keys", map[string]any{"name": "Reports", "role": "viewer"})["key"].(string)
	if status, _ := c.machine(reader, "GET", "/api/v1/records/lead", nil); status != 200 {
		t.Errorf("a viewer's key reads: %d", status)
	}
	if status, _ := c.machine(reader, "POST", "/api/v1/records/lead", map[string]any{"values": map[string]any{"last_name": "No"}}); status != 403 {
		t.Errorf("a viewer's key wrote: %d", status)
	}
	for range app.KeyWrites {
		c.machine(reader, "PATCH", "/api/v1/records/lead/1", map[string]any{"values": map[string]any{}})
	}
	if status, said := c.machine(reader, "PATCH", "/api/v1/records/lead/1", map[string]any{"values": map[string]any{}}); status != 429 || !strings.Contains(said, "in a minute") {
		t.Errorf("past a key's writes a minute: %d %s", status, said)
	}
	keys := c.get(ana, "GET", "/api/setup/keys", nil)["list"].([]any)
	c.ask(ana, "DELETE", fmt.Sprintf("/api/setup/keys/%.0f", keys[1].(map[string]any)["id"]), nil)
	if status, said := c.machine(key, "GET", "/api/v1/records/lead", nil); status != 401 || !strings.Contains(said, "revoked") {
		t.Errorf("a revoked key: %d %s", status, said)
	}
}

// What an outside system posts to an address is written by its mapping; too much, too often,
// or to no address is refused in plain words.
func TestAnAddressTakesPostsFromOutside(t *testing.T) {
	c := start(t)
	c.roster(ana)
	made := c.get(ana, "POST", "/api/setup/inbound", map[string]any{"name": "Typeform", "object": "lead", "mode": "upsert", "key_field": "email", "role": "sales",
		"mapping": []map[string]any{{"field": "email", "from": "answers.email"}, {"field": "last_name", "from": "answers.name"}, {"field": "company", "from": "answers.company"}}})
	address := made["address"].(string)
	path := strings.TrimPrefix(address, crmAt)
	if !strings.HasPrefix(path, "/in/") {
		t.Fatalf("the address: %s", address)
	}
	status, said := c.post(path, "application/json", `{"answers": {"email": "kim@example.com", "name": "Kim", "company": "Initech"}}`)
	if status != 200 || !strings.Contains(said, `"outcome":"made"`) {
		t.Fatalf("a post: %d %s", status, said)
	}
	if status, said := c.post(path, "application/x-www-form-urlencoded", "answers=1"); status != 400 || !strings.Contains(said, "nothing that finds the record") {
		t.Errorf("a form with nothing mapped: %d %s", status, said)
	}
	if status, said := c.post(path, "application/json", `[{"answers": {"email": "kim@example.com", "name": "Kim Lee"}}, {"answers": {}}]`); status != 200 || !strings.Contains(said, `"records":[{"outcome":"changed"`) {
		t.Errorf("a list: %d %s", status, said)
	}
	if status, _ := c.post(path, "application/json", `{"a": "`+strings.Repeat("x", app.Arriving)+`"}`); status != 413 {
		t.Errorf("too large: %d", status)
	}
	if status, said := c.post("/in/not-an-address", "application/json", `{}`); status != 404 || said != "There’s no address here." {
		t.Errorf("no address: %d %s", status, said)
	}
	for range app.Arrivals {
		c.post(path, "application/json", `{}`)
	}
	if status, _ := c.post(path, "application/json", `{}`); status != 429 {
		t.Errorf("past an address's posts a minute: %d", status)
	}
	log := c.get(ana, "GET", fmt.Sprintf("/api/setup/inbound/%.0f/log?limit=100", made["id"]), nil)["list"].([]any)
	if len(log) != 100 || log[len(log)-1].(map[string]any)["outcome"] == "" {
		t.Errorf("the log: %d lines", len(log))
	}
}

// An agent that makes a key, an address that takes data in or one flows call never reads its
// secret: its answer's url opens the page that shows it once, to a person at a screen.
func TestASecretNeverReachesAnAgent(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	for tool, arguments := range map[string]map[string]any{
		"make_key":          {"name": "n8n", "role": "sales"},
		"make_call_address": {"name": "Hook", "url": "https://93.184.215.14/crm"},
		"make_inbound": {"name": "Form", "object": "lead", "mode": "create", "role": "sales",
			"mapping": []map[string]any{{"field": "last_name", "from": "name"}, {"field": "company", "from": "company"}}},
	} {
		said, failed := c.call(ana, tool, arguments)
		var answer map[string]any
		json.Unmarshal([]byte(said), &answer)
		page, _ := answer["url"].(string)
		if failed || answer["key"] != nil || answer["secret"] != nil || answer["address"] != nil || strings.Contains(said, "crm_") || strings.Contains(said, "/in/") || !strings.Contains(page, "?shown=") {
			t.Errorf("%s answered an agent: %s", tool, said)
			continue
		}
		_, code, _ := strings.Cut(page, "?shown=")
		r := httptest.NewRequest("POST", "/api/setup/shown/"+code, nil)
		c.sign(r, signed{ID: ana.ID, Name: ana.Name, Email: ana.Email, Roles: ana.Roles, Owner: true, Agent: "Claude"})
		w := httptest.NewRecorder()
		c.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Errorf("%s: an agent read its secret: %d %s", tool, w.Code, w.Body)
		}
		if status, _, _ := c.ask(ben, "POST", "/api/setup/shown/"+code, nil); status != 403 {
			t.Errorf("%s: someone not an Admin read its secret: %d", tool, status)
		}
		shown := c.get(ana, "POST", "/api/setup/shown/"+code, nil)
		if secret, _ := shown["secret"].(string); len(secret) < 30 {
			t.Errorf("%s: the screen was not shown it: %v", tool, shown)
		}
		if status, _, _ := c.ask(ana, "POST", "/api/setup/shown/"+code, nil); status != 410 {
			t.Errorf("%s: shown twice: %d", tool, status)
		}
	}
}
