package app

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"

	"llocal.app/kit"
)

// Installs is for an app that people keep beside their others: it can be installed, tells them on their devices with its pages
// closed (e.Push), and opens with no connection.
type Installs struct {
	// Keeps are the starts of the addresses whose last answers stay on such a device, as /api/records/boat/.
	Keeps []string
}

// icons are what base/cmd/icons draws from the app's mark, among the files of its front end.
var icons = []map[string]string{
	{"src": "/icon-192.png", "sizes": "192x192", "type": "image/png"},
	{"src": "/icon-512.png", "sizes": "512x512", "type": "image/png"},
	{"src": "/icon-maskable.png", "sizes": "512x512", "type": "image/png", "purpose": "maskable"},
	{"src": "/icon-mark.png", "sizes": "192x192", "type": "image/png", "purpose": "monochrome"},
	{"src": "/icon-apple.png", "sizes": "180x180", "type": "image/png"},
}

// lasts is whether the app stays at its address. A new company's app is at inventory--acme.llocal.app until inventory.acme.llocal.app
// is ready for it, and what is installed, or told, at the first ends there.
func lasts(address string) bool {
	at, err := url.Parse(address)
	name, _, _ := strings.Cut(at.Hostname(), ".")
	return err == nil && (!strings.Contains(name, "--") || strings.HasPrefix(name, "xn--"))
}

// awhile is how long somebody has used the app before installing it is offered to them.
const awhile = 12 * time.Hour

func (a *App) installRoutes(on shared) {
	if a.Installs == nil {
		return
	}
	a.OnEnded(a.E.EndDevices)
	if a.installs = lasts(a.E.URL); !a.installs {
		return
	}
	a.settings = append(a.settings, pushSettings...)
	static := os.DirFS(a.static)
	version := sync.OnceValues(func() (string, error) { return versionOf(static) })
	files := sync.OnceValues(func() (packed, error) { return pack(static) })
	on.Get("/app.webmanifest", func(w http.ResponseWriter, r *http.Request) {
		ground := "#f6f7f9"
		if r.URL.Query().Has("dark") {
			ground = "#141720"
		}
		w.Header().Set("Content-Type", "application/manifest+json")
		json.NewEncoder(w).Encode(map[string]any{"id": "/", "start_url": "/", "scope": "/", "display": "standalone", "name": a.Title, "short_name": a.Title,
			"background_color": ground, "theme_color": ground, "icons": icons})
	})
	on.Get("/worker.js", a.Stream(func(_ *engine.Viewer, w http.ResponseWriter, r *http.Request) error {
		at, err := version()
		if err != nil {
			return err
		}
		known, _ := json.Marshal(map[string]any{"version": at, "keeps": append([]string{}, a.Installs.Keeps...)})
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, err = fmt.Fprintf(w, "const app = %s;\n%s", known, worker)
		return err
	}))
	on.Get("/worker.files", a.Stream(func(_ *engine.Viewer, w http.ResponseWriter, r *http.Request) error {
		all, err := files()
		if err != nil {
			return err
		}
		w.Header().Set("Content-Type", all.kind)
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Cache-Control", "no-store")
		_, err = w.Write(all.body)
		return err
	}))
	on.Get("/api/push", a.As(a.devices))
	on.Post("/api/push", a.As(a.saveDevice))
	on.Delete("/api/push/{id}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return nil, a.E.RemoveDevice(r.Context(), v, ID(r))
	}))
	on.Post("/api/push/{id}/try", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return nil, a.E.TryPush(r.Context(), v, ID(r)) }))
}

//go:embed worker.js
var worker string

// drawn refuses to start an app whose front end is built without its icons.
func (a *App) drawn() error {
	static := os.DirFS(a.static)
	if _, err := fs.Stat(static, "index.html"); err != nil || a.Installs == nil {
		return nil
	}
	for _, icon := range icons {
		if _, err := fs.Stat(static, icon["src"][1:]); err != nil {
			return fmt.Errorf("an app that installs has its icons beside its page, drawn by base/cmd/icons/make.mjs: %w", err)
		}
	}
	return nil
}

// used is whether the person has been here long enough to be offered the app on their device.
func (a *App) used(ctx context.Context, v *engine.Viewer) (is bool, err error) {
	err = a.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM user_seen WHERE user_id = ? AND first_at < ?)`, v.Self(), a.E.Now().Add(-awhile).UTC().Format(engine.Stamp)).Scan(&is)
	return is, err
}

func (a *App) devices(v *engine.Viewer, r *http.Request) (any, error) {
	key, err := a.E.PushKey(r.Context())
	if err != nil {
		return nil, err
	}
	all, err := a.E.Devices(r.Context(), v)
	return map[string]any{"key": key, "devices": all}, err
}

func (a *App) saveDevice(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		ID       int64             `json:"id"`
		Endpoint string            `json:"endpoint"`
		Keys     map[string]string `json:"keys"`
		IsApp    bool              `json:"is_app"`
		Touched  bool              `json:"touched"`
		Asked    bool              `json:"asked"`
	}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	s := engine.Subscribed{Address: in.Endpoint, Asked: in.Asked, Device: engine.Device{ID: in.ID, IsApp: in.IsApp}}
	if u := kit.CurrentUser(r); u != nil {
		s.Session = u.Session
	}
	s.Browser, s.System = engine.BrowserOf(r.UserAgent(), in.Touched)
	// What isn't base64 is no key, which is then refused as one.
	s.Key, _ = base64.RawURLEncoding.DecodeString(strings.TrimRight(in.Keys["p256dh"], "="))
	s.Secret, _ = base64.RawURLEncoding.DecodeString(strings.TrimRight(in.Keys["auth"], "="))
	return a.E.SaveDevice(r.Context(), v, s)
}

var pushSettings = []Setting{
	{Name: "push_words", Start: func(*engine.Viewer) any { return int64(1) }, Show: func(kept any) any { return kept == int64(1) },
		Keep: func(raw json.RawMessage) (any, *i18n.Msg) {
			shows, ok := Read[bool](raw)
			if !ok {
				return bad(i18n.T("me.push_words", "What was written shows in your notifications, true, or only that there is something, false."))
			}
			return map[bool]int64{true: 1}[shows], nil
		}},
	{Name: "install_offered", Start: func(*engine.Viewer) any { return "" }, Keep: func(raw json.RawMessage) (any, *i18n.Msg) {
		where, ok := Read[string](raw)
		if !ok || !slices.Contains([]string{"", "phone", "computer", "phone computer"}, where) {
			return bad(i18n.T("me.install_offered", "Installing {app} was offered on your phone, computer or phone computer."))
		}
		return where, nil
	}},
}

// ofFrontEnd goes through what a browser runs of the app, but the page that names it all.
func ofFrontEnd(static fs.FS, each func(name string, body []byte) error) error {
	return fs.WalkDir(static, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() || path.Ext(name) == ".map" || name == "index.html" {
			return err
		}
		body, err := fs.ReadFile(static, name)
		if err != nil {
			return err
		}
		return each(name, body)
	})
}

func versionOf(static fs.FS) (string, error) {
	sum := sha256.New()
	page, err := fs.ReadFile(static, "index.html")
	if err != nil {
		return "", err
	}
	fmt.Fprintf(sum, "%s\n%s\n", page, worker)
	err = ofFrontEnd(static, func(name string, body []byte) error {
		fmt.Fprintf(sum, "%s %d\n%s", name, len(body), body)
		return nil
	})
	return fmt.Sprintf("%x", sum.Sum(nil)[:8]), err
}

type packed struct {
	kind string
	body []byte
}

// pack has the whole of a version in one answer, which a browser reads as a form.
func pack(static fs.FS) (packed, error) {
	var out bytes.Buffer
	small := gzip.NewWriter(&out)
	form := multipart.NewWriter(small)
	if err := ofFrontEnd(static, func(name string, body []byte) error {
		head := textproto.MIMEHeader{"Content-Disposition": {multipart.FileContentDisposition("/"+name, path.Base(name))}, "Content-Type": {cmp.Or(mime.TypeByExtension(path.Ext(name)), "application/octet-stream")}}
		part, err := form.CreatePart(head)
		if err == nil {
			_, err = part.Write(body)
		}
		return err
	}); err != nil {
		return packed{}, err
	}
	err := cmp.Or(form.Close(), small.Close())
	return packed{form.FormDataContentType(), out.Bytes()}, err
}
