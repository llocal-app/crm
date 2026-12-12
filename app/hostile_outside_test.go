package app

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

// Someone who isn't an Admin, an agent, a machine with a key and a stranger posting to an
// address, each at every way in this file opens: none sets up anything, a key is its role and
// never the person whose session rides along, and a post that isn't signed as its address asks
// writes nothing.
func TestOutsideSystemsGetOnlyWhatTheyAreGiven(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	for _, r := range []struct{ method, path string }{
		{"GET", "/api/setup/webhooks"}, {"POST", "/api/setup/webhooks"}, {"GET", "/api/setup/webhooks/1/deliveries"}, {"POST", "/api/setup/webhooks/1/start"},
		{"POST", "/api/setup/webhooks/1/changes"}, {"POST", "/api/setup/deliveries/1/resend"}, {"GET", "/api/setup/inbound"}, {"POST", "/api/setup/inbound"},
		{"PUT", "/api/setup/inbound/1"}, {"DELETE", "/api/setup/inbound/1"}, {"POST", "/api/setup/inbound/1/address"}, {"GET", "/api/setup/inbound/1/log"},
		{"POST", "/api/setup/inbound/try"}, {"GET", "/api/setup/keys"}, {"POST", "/api/setup/keys"}, {"DELETE", "/api/setup/keys/1"}, {"POST", "/api/setup/shown/abc"},
	} {
		body := map[string]any{"name": "x", "role": "admin", "url": "https://example.com", "object": "lead", "mode": "create", "objects": []string{"lead"}}
		if status, said, _ := c.ask(ben, r.method, r.path, body); status != 403 {
			t.Errorf("someone not an Admin at %s %s: %d %s", r.method, r.path, status, said)
		}
	}
	for tool, arguments := range map[string]map[string]any{"list_keys": nil, "make_key": {"name": "x", "role": "admin"}, "list_inbound": nil, "list_call_addresses": nil} {
		if said, failed := c.call(ben, tool, arguments); !failed {
			t.Errorf("an agent for someone not an Admin used %s: %s", tool, said)
		}
	}

	reader := c.get(ana, "POST", "/api/setup/keys", map[string]any{"name": "Reader", "role": "viewer"})["key"].(string)
	withSession := func(method, path string) int {
		r := httptest.NewRequest(method, path, strings.NewReader(`{"values": {"last_name": "Taken", "company": "Over"}}`))
		r.Header.Set("Authorization", "Bearer "+reader)
		c.sign(r, ana)
		w := httptest.NewRecorder()
		c.ServeHTTP(w, r)
		return w.Code
	}
	if status := withSession("POST", "/api/v1/records/lead"); status != 403 {
		t.Errorf("a viewer's key with an Admin's session wrote as the Admin: %d", status)
	}
	for _, path := range []string{"/api/v1/setup/keys", "/api/v1/records/../setup/keys", "/api/v1/_mcp", "/api/v1/work", "/api/v1/setup/shown/x"} {
		if status := withSession("POST", path); status != 404 {
			t.Errorf("a key reached %s: %d", path, status)
		}
	}
	if status, _ := c.machine("crm_"+strings.Repeat("a", 40), "GET", "/api/v1/records/lead", nil); status != 401 {
		t.Errorf("a made-up key: %d", status)
	}

	made := c.get(ana, "POST", "/api/setup/inbound", map[string]any{"name": "Signed", "object": "lead", "mode": "create", "role": "sales", "signature_header": "X-Signature", "secret": "a-shared-secret-of-some-length",
		"mapping": []map[string]any{{"field": "last_name", "from": "name"}, {"field": "company", "from": "company"}}})
	path := strings.TrimPrefix(made["address"].(string), crmAt)
	before := c.count(`SELECT count(*) FROM record`)
	for _, said := range []string{"", "sha256=deadbeef", "x"} {
		r := httptest.NewRequest("POST", path, strings.NewReader(`{"name": "Forged", "company": "Nope"}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Signature", said)
		w := httptest.NewRecorder()
		c.ServeHTTP(w, r)
		if w.Code != 401 {
			t.Errorf("a post signed %q: %d %s", said, w.Code, w.Body)
		}
	}
	if after := c.count(`SELECT count(*) FROM record`); after != before {
		t.Errorf("a wrongly signed post wrote %d records", after-before)
	}
	if listed := fmt.Sprint(c.get(ana, "GET", "/api/setup/inbound", nil)); strings.Contains(listed, "a-shared-secret") || strings.Contains(listed, path) {
		t.Errorf("an address's secret or token was given out: %s", listed)
	}
}
