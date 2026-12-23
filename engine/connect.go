package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"

	base "github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

type App struct {
	base.App
	Manifest  string     `json:"manifest,omitempty"`
	Address   string     `json:"request_address,omitempty"`
	ColdStart *ColdStart `json:"cold_start,omitempty"`
	Lacks     []string   `json:"lacks,omitempty"`
	Events    []string   `json:"events,omitempty"`
}

type AppSpec struct {
	ClientFile    string `json:"client_file"`
	Tenant        string `json:"tenant"`
	ClientID      string `json:"client_id"`
	BotToken      string `json:"bot_token"`
	SigningSecret string `json:"signing_secret"`
	Account       string `json:"account_id"`
	Secret        string `json:"client_secret"`
}

func (e *Engine) connections() {
	e.Scopes("google", "https://www.googleapis.com/auth/calendar.events", "https://www.googleapis.com/auth/calendar.freebusy")
	e.Scopes("microsoft", "Calendars.ReadWrite")
	e.Scopes("standin", "calendar")
	e.Systems(&base.System{Kind: "slack", Name: "Slack", Hosts: []string{"slack.com", "hooks.slack.com"}, Scopes: slackScopes, Notes: slackNotes},
		&base.System{Kind: "zoom", Name: "Zoom", Hosts: []string{"zoom.us", ".zoom.us"}, Scopes: zoomScopes, Notes: zoomNotes},
		&base.System{Kind: "teams", Name: "Teams", Hosts: teamsHosts})
	e.Joined(func(w *base.Work, b *base.Box) error { return e.with(w).boxJoined(b) })
	e.Owns(func(ctx context.Context, v *base.Viewer, address string) error {
		return e.canBeOwn(ctx, v, address, "address")
	})
	e.Writes(func(w *base.Work, mailbox int64, address string) error { return e.with(w).writesAs(mailbox, address) })
	e.WritersHear("message", "case_reply")
}

func slackNotes(*base.System) []i18n.Msg {
	return []i18n.Msg{
		i18n.T("connect.slack_app", "At api.slack.com/apps: Create new app, Paste a manifest, Continue; paste the manifest below, pick the workspace, Next; then Create and Install, which installs it at once (where the workspace asks an admin to approve apps, it waits for them)."),
		i18n.T("connect.slack_paste", "Paste back the App ID (on Basic Information, or the address of any of the app's pages), the Bot User OAuth Token (on Install App, at api.slack.com/apps/<App ID>/install-on-team; it starts xoxb-) and the Signing Secret (on Basic Information, at api.slack.com/apps/<App ID>/general)."),
		i18n.T("connect.slack_verify", "Slack checks the request address when the app is made, before {app} has its signing secret, so that check fails: after Test here, press Verify beside the address in the app's Event Subscriptions."),
		i18n.T("connect.slack_people", "Whoever acts in Slack acts as the person in {app} with the same email address, with exactly their access. Someone {app} doesn't know is told so, and nothing is done."),
	}
}

func zoomNotes(*base.System) []i18n.Msg {
	return []i18n.Msg{
		i18n.T("connect.zoom_app", "In Zoom's App Marketplace: Develop, Build App, Server-to-Server OAuth app. Add these scopes, then Activate it."),
		i18n.T("connect.zoom_paste", "Paste back its Account ID, Client ID and Client Secret, from the app's App Credentials page."),
		i18n.T("connect.zoom_role", "Making the app needs a Zoom admin's role. Who came, recordings and transcripts need a Pro plan or higher; meeting links work on every plan."),
		i18n.T("connect.zoom_reads", "Every 15 minutes {app} reads the finished meetings of the people here who are Zoom users in the account, by their email."),
	}
}

func (e *Engine) Apps(ctx context.Context, v *base.Viewer) ([]App, error) {
	apps, err := e.Engine.Apps(ctx, v)
	if err != nil {
		return nil, err
	}
	out := make([]App, len(apps))
	for i, a := range apps {
		if out[i].App = a; a.Kind != "slack" {
			continue
		}
		s := &out[i]
		s.Tenant, s.Manifest, s.Address, s.ColdStart, s.Events = "", e.slackManifest(), strings.TrimSuffix(e.URL, "/")+"/slack", &coldStart, slackEvents
		if ws, err := e.slackReady(ctx); err != nil {
			return nil, err
		} else if ws != nil {
			s.Lacks = ws.lacks()
		}
	}
	return out, nil
}

func (e *Engine) SaveApp(ctx context.Context, v *base.Viewer, kind string, a AppSpec) error {
	if err := base.OnlyAdmin(v); err != nil {
		return err
	}
	switch kind {
	case "slack":
		return e.saveSlack(ctx, v, a)
	case "zoom":
		return e.saveZoom(ctx, v, a)
	}
	return e.Engine.SaveApp(ctx, v, kind, base.AppSpec{ClientFile: a.ClientFile, Tenant: a.Tenant, ClientID: a.ClientID})
}

func (w *work) boxJoined(b *base.Box) error {
	if b.Passed {
		if err := w.boxPassed(b); err != nil {
			return err
		}
	}
	_, domain, _ := strings.Cut(b.Address, "@")
	// Mail with the company's own domain is never kept, so nobody but an Admin says what that is.
	if w.V.Admin && !slices.Contains(base.FreeMailDomains, domain) {
		if err := w.Exec(`INSERT INTO company_domain (domain) VALUES (?) ON CONFLICT DO NOTHING`, domain); err != nil {
			return err
		}
	}
	reads := []string{"sync_mail", "sync_calendar"}
	if b.System == "imap" {
		reads = reads[:1]
	}
	if b.Kind == "support" {
		reads = []string{"fetch_mail"}
		if b.Team.Valid {
			if err := w.deskTeam(b.Team.Int64); err != nil {
				return err
			}
		}
	}
	for _, kind := range reads {
		if err := w.e.Queue(w.Ctx, w.Tx, kind, fmt.Sprint(b.ID), w.e.Now()); err != nil {
			return err
		}
	}
	return nil
}

// boxPassed is an address that was someone else's, or another kind of mailbox: mail to it is no
// longer mail to them, and no sequence sends from a support mailbox.
func (w *work) boxPassed(b *base.Box) error {
	if err := w.Exec(`UPDATE mailbox SET give_out = NULL, turn_id = NULL WHERE id = ?`, b.ID); err != nil {
		return err
	}
	if err := w.Exec(`UPDATE endpoint SET user_id = NULL WHERE kind = 'email' AND address = ?`, b.Address); err != nil || b.Kind != "support" {
		return err
	}
	return w.stopFrom(b.ID)
}

// deskTeam lets a mailbox's team hold the cases that go to it, and the customers who write.
func (w *work) deskTeam(team int64) error {
	return w.Exec(`INSERT OR IGNORE INTO team_object (team_id, object_id) VALUES (?1, ?2), (?1, ?3)`, team, w.C.ByName["case"].ID, w.C.ByName["contact"].ID)
}
