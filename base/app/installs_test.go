package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/llocal-app/crm/base/engine"

	"llocal.app/kit/identity"
)

// An app installs, and tells people's devices, where it says it does and at the address it keeps; and a device goes with the sign-in it came by.
func TestWhereAnAppInstalls(t *testing.T) {
	const keeps, first = "https://harbor.example.llocal.app", "https://harbor--example.llocal.app"
	t.Setenv("HARBOR_SEAL_KEY", strings.Repeat("k", 32))
	var h *harbor
	for _, x := range []struct {
		address  string
		installs *Installs
		does     bool
	}{{keeps, nil, false}, {first, &Installs{}, false}, {keeps, &Installs{}, true}} {
		h = harborAt(t, x.address, x.installs, func(*engine.Engine) {}, func(*App) {})
		if x.address == first {
			w := httptest.NewRecorder()
			if h.ServeHTTP(w, httptest.NewRequest("GET", "/app.webmanifest", nil)); w.Code != http.StatusNotFound {
				t.Errorf("at %s its manifest answers %d", x.address, w.Code)
			}
			continue
		}
		for _, path := range []string{"/app.webmanifest", "/api/push"} {
			if status, said := h.try(bo, "", "GET", path, nil, nil); (status == http.StatusOK) != x.does {
				t.Errorf("%s answers %d %s, and it installs is %v", path, status, said, x.does)
			}
		}
		if h.ask(bo, "GET", "/api/catalog", nil)["installs"] != nil != x.does {
			t.Errorf("a page is told otherwise than that it installs is %v", x.does)
		}
	}

	offered := func() any { return h.ask(bo, "GET", "/api/catalog", nil)["installs"].(map[string]any)["offer"] }
	was := offered()
	if _, err := h.DB.Exec(`INSERT INTO user_seen (user_id, first_at, last_at) VALUES (2, '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if was != false || offered() != true {
		t.Errorf("it is offered to Bo at first: %v, and once they have used it: %v", was, offered())
	}

	save := func(who person, session, address string) {
		body, _ := json.Marshal(map[string]any{"endpoint": address, "keys": map[string]string{"p256dh": "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4", "auth": "BTBZMqHH6r4Tts7J_aSIgg"}})
		r, w := httptest.NewRequest("POST", "/api/push", strings.NewReader(string(body))), httptest.NewRecorder()
		r.Header.Set(identity.Header, identity.Sign("k", h.key, identity.Claims{Subject: who.id, Audience: "harbor.example.llocal.app", Session: session, Expires: time.Now().Add(time.Minute).Unix(), Name: who.name, Roles: []string{who.role}}))
		if h.ServeHTTP(w, r); w.Code != http.StatusOK {
			t.Fatalf("%s saves a device: %d %s", who.name, w.Code, w.Body)
		}
	}
	devices := func(who person) int { return len(h.ask(who, "GET", "/api/push", nil)["devices"].([]any)) }
	save(bo, "s1", "https://fcm.googleapis.com/a")
	save(bo, "s2", "https://fcm.googleapis.com/b")
	save(cal, "s3", "https://fcm.googleapis.com/c")
	r, w := httptest.NewRequest("POST", identity.EndedPath, strings.NewReader(`{"sessions": ["s1", "s3"]}`)), httptest.NewRecorder()
	r.Header.Set(identity.ScheduleHeader, identity.SignSchedule("k", h.key, identity.Schedule{Audience: "harbor.example.llocal.app", Path: identity.EndedPath, IssuedAt: time.Now().Unix(), Expires: time.Now().Add(time.Minute).Unix()}))
	if h.ServeHTTP(w, r); w.Code != http.StatusNoContent || devices(bo) != 1 || devices(cal) != 0 {
		t.Errorf("sign-ins ended: %d %s, and Bo has %d devices, Cal %d", w.Code, w.Body, devices(bo), devices(cal))
	}
}
