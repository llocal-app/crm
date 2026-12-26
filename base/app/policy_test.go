package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/llocal-app/crm/base/engine"
)

// A page may load what is its own and what llocal adds to it, runs the one script its build put in it, and is framed by none but its own.
func TestWhatAPageMayLoad(t *testing.T) {
	built := t.TempDir()
	if err := os.WriteFile(built+"/index.html", []byte(`<script src="main.js" type="module"></script><script id="state" type="application/json">{}</script><script>alert(1)</script>`), 0o600); err != nil {
		t.Fatal(err)
	}
	asks := func(route http.HandlerFunc) map[string]string {
		w := httptest.NewRecorder()
		policy(built, false)(route).ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
		all := map[string]string{}
		for _, one := range strings.Split(w.Header().Get("Content-Security-Policy"), "; ") {
			name, from, _ := strings.Cut(one, " ")
			all[name] = from
		}
		return all
	}
	page := asks(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("page")) })
	for name, from := range map[string]string{"default-src": "'none'", "script-src": "'self' 'sha256-bhHHL3z2vDgxUt0W3dWQOrprscmda2Y5pLsLg4GF+pI='", "connect-src": "'self'", "frame-ancestors": "'self'"} {
		if page[name] != from {
			t.Errorf("%s is %q", name, page[name])
		}
	}
	// llocal's Sign out is a form, sent on to llocal's own address.
	if to, is := page["form-action"]; is {
		t.Errorf("forms go to %s alone", to)
	}
	w := httptest.NewRecorder()
	newHarbor(t, func(*engine.Engine) {}, func(*App) {}).ServeHTTP(w, httptest.NewRequest("GET", "/api/catalog", nil))
	if says := w.Header().Get("Content-Security-Policy"); !strings.Contains(says, "frame-ancestors 'self'") {
		t.Errorf("an app answers with %q", says)
	}
	if own := asks(func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("Content-Security-Policy", "sandbox") }); len(own) != 1 {
		t.Errorf("a page with a policy of its own has %v", own)
	}
}
