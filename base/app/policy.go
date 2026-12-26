package app

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
)

var inline = regexp.MustCompile(`(?s)<script>(.*?)</script>`)

// policy is what a page of the app may load, and that only its own pages may frame it. A page with a policy of its own sets it over
// this one. Where a form goes is left open: llocal's Sign out, which its account button posts, is sent on to llocal's own address, and
// Chromium holds that against the page it was pressed on.
func policy(static string, installs bool) func(http.Handler) http.Handler {
	scripts := "'self'"
	page, _ := os.ReadFile(filepath.Join(static, "index.html"))
	for _, script := range inline.FindAllSubmatch(page, -1) {
		sum := sha256.Sum256(script[1])
		scripts += " 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	}
	says := "default-src 'none'; script-src " + scripts + "; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; media-src 'self' blob:; " +
		"font-src 'self'; connect-src 'self'; frame-src 'self'; base-uri 'self'; frame-ancestors 'self'"
	if installs {
		says += "; manifest-src 'self'"
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Security-Policy", says)
			// A browser guesses how long a page is good for, and would open an older version of the app than there is.
			if installs && path.Ext(r.URL.Path) == "" {
				w.Header().Set("Cache-Control", "no-cache")
			}
			next.ServeHTTP(w, r)
		})
	}
}
