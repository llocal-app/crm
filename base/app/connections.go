package app

import (
	"net/http"
	"strconv"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

type connections struct {
	Sealing     bool                `json:"sealing"`
	Passwords   bool                `json:"passwords"`
	Systems     []string            `json:"systems"`
	Apps        []engine.App        `json:"apps,omitempty"`
	Connections []engine.Connection `json:"connections"`
}

func (a *App) connections(v *engine.Viewer, r *http.Request) (any, error) {
	out := connections{Sealing: a.E.Sealing()}
	var err error
	if out.Connections, err = a.E.Connections(r.Context(), v); err != nil {
		return nil, err
	}
	if v.Admin {
		if out.Apps, err = a.E.Apps(r.Context(), v); err != nil {
			return nil, err
		}
	}
	if out.Passwords, err = a.E.Passwords(r.Context()); err != nil {
		return nil, err
	}
	out.Systems, err = a.E.ReadySystems(r.Context())
	return out, err
}

func (a *App) connectionRoutes(on shared) {
	on.Get("/api/connections", a.As(a.connections))
	on.Get("/api/setup/connections", a.As(a.connections))
	on.Put("/api/setup/connections/{kind}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in engine.AppSpec
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		if err := a.E.SaveApp(r.Context(), v, r.PathValue("kind"), in); err != nil {
			return nil, err
		}
		return a.connections(v, r)
	}))
	on.Post("/api/connections/servers", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct{ Address string }
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		return a.E.FindServers(r.Context(), v, in.Address)
	}))
	on.Post("/api/connections/password", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in engine.ByPassword
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		id, err := a.E.ConnectByPassword(r.Context(), v, in)
		return map[string]int64{"id": id}, err
	}))
	on.Put("/api/setup/connections/passwords", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct{ On bool }
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		return nil, a.E.AllowPasswords(r.Context(), v, in.On)
	}))
	on.Post("/api/mailboxes/{id}/addresses", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in engine.AnAddress
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		return nil, a.E.WriteAs(r.Context(), v, ID(r), in)
	}))
	on.Put("/api/mailboxes/{id}/addresses/{address}/first", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return nil, a.E.WriteFirst(r.Context(), v, ID(r), r.PathValue("address"))
	}))
	on.Delete("/api/mailboxes/{id}/addresses/{address}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return nil, a.E.WriteAsNoMore(r.Context(), v, ID(r), r.PathValue("address"))
	}))
	on.Post("/api/connections/{kind}/start", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Mailbox string `json:"mailbox"`
			Team    *int64 `json:"team_id"`
		}
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		address, err := a.E.Connect(r.Context(), v, r.PathValue("kind"), in.Mailbox, in.Team)
		return map[string]string{"url": address}, err
	}))
	on.Get("/api/connect/return", a.connected)
	on.Get("/api/refused/{code}", a.As(a.refused))
	on.Get("/api/setup/mail", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.MailState(r.Context(), v) }))
	on.Post("/api/setup/mail/practice", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		if _, err := a.E.Practice(r.Context(), v, "support", "practice@example.com"); err != nil {
			return nil, err
		}
		return a.E.MailState(r.Context(), v)
	}))
	on.Post("/api/setup/mail/test", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return map[string]string{"to": v.Email}, a.E.TestMail(r.Context(), v)
	}))
	on.Post("/api/setup/mail/retry", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return nil, a.E.RetryMail(r.Context(), v, asked(r, "id"))
	}))
	on.Post("/api/setup/mail/outside", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct{ Address string }
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		return nil, a.E.AllowLetters(r.Context(), v, in.Address)
	}))
	on.Delete("/api/setup/mail/outside/{id}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return nil, a.E.StopLetters(r.Context(), v, ID(r))
	}))
	on.Get("/api/mails/{purpose}", a.As(func(_ *engine.Viewer, r *http.Request) (any, error) {
		return a.E.Mails(r.Context(), r.PathValue("purpose"))
	}))
	on.Post("/api/asks", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Ask  string
			Flow int64
		}
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		return nil, a.E.AskAdmins(r.Context(), v, in.Ask, in.Flow)
	}))
	on.Delete("/api/connections/{id}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return nil, a.E.Disconnect(r.Context(), v, ID(r))
	}))
}

func (a *App) connected(w http.ResponseWriter, r *http.Request) {
	v, err := a.Viewer(r)
	if err == nil && v == nil {
		err = engine.Refusing(http.StatusUnauthorized, i18n.T("connect.sign_in", "Sign in to connect a mailbox."))
	}
	var id int64
	if err == nil {
		q := r.URL.Query()
		id, err = a.E.Connected(r.Context(), v, q.Get("state"), q.Get("code"), q.Get("error"))
	}
	// Back only to the app's own page, whatever the request names.
	to := "/connections?connected=" + strconv.FormatInt(id, 10)
	if refusal, ok := err.(*engine.Error); ok {
		to = "/connections?refused=" + a.Refused(v, refusal)
	} else if err != nil {
		Failed(w, r, err, v != nil && v.Admin)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	http.Redirect(w, r, to, http.StatusSeeOther)
}
