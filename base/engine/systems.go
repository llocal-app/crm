package engine

import (
	"slices"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
)

type System struct {
	Kind, Name string
	Hosts      []string
	Scopes     []string
	SignIn     bool
	Notes      func(*System) []i18n.Msg
}

func (s *System) owns(host string) bool {
	return slices.ContainsFunc(s.Hosts, func(own string) bool {
		return host == own || strings.HasPrefix(own, ".") && strings.HasSuffix(host, own) && len(host) > len(own)
	})
}

func (e *Engine) Systems(list ...*System) { e.systems = append(e.systems, list...) }

func (e *Engine) Scopes(kind string, more ...string) {
	s := e.system(kind)
	s.Scopes = append(s.Scopes, more...)
}

func (e *Engine) system(kind string) *System {
	for _, s := range e.systems {
		if s.Kind == kind {
			return s
		}
	}
	return nil
}

func (e *Engine) OwnHost(kind, host string) bool { return e.system(kind).owns(host) }

func (e *Engine) kindsOf(which func(*System) bool) string {
	var kinds []string
	for _, s := range e.systems {
		if which(s) {
			kinds = append(kinds, s.Kind)
		}
	}
	return inList(kinds)
}

func (e *Engine) mailSystems() {
	e.StandIn = newStandIn()
	e.Systems(&System{Kind: "google", Name: "Google", SignIn: true, Notes: googleNotes,
		Hosts:  []string{"accounts.google.com", "oauth2.googleapis.com", "openidconnect.googleapis.com", "gmail.googleapis.com", "www.googleapis.com"},
		Scopes: []string{"openid", "email", "https://www.googleapis.com/auth/gmail.readonly", "https://www.googleapis.com/auth/gmail.send"},
	}, &System{Kind: "microsoft", Name: "Microsoft", SignIn: true, Notes: microsoftNotes,
		Hosts:  []string{"login.microsoftonline.com", "graph.microsoft.com", "outlook.office.com"},
		Scopes: []string{"openid", "email", "offline_access", "User.Read", "Mail.ReadWrite", "Mail.Send"},
	}, &System{Kind: "imap", Name: "The mail server", Scopes: []string{"mail"}},
		&System{Kind: "standin", Name: "The practice mailbox", Scopes: []string{"mail"}})
}

func googleNotes(s *System) []i18n.Msg {
	calendar := "no"
	if slices.ContainsFunc(s.Scopes, func(scope string) bool { return strings.Contains(scope, "/auth/calendar") }) {
		calendar = "yes"
	}
	return []i18n.Msg{
		i18n.T("connect.google_project", "In Google Cloud's console: a project (a new one, or one the company keeps for {app}), {calendar, select, yes {the Gmail and Calendar APIs} other {the Gmail API}} switched on, the sign-in screen (Google Auth Platform), and a client of type Web application with this return address. Download its client file and give it here.", "calendar", calendar),
		i18n.T("connect.google_internal", "Audience Internal needs no review by Google and works for everyone in the Google Workspace the project is in."),
		i18n.T("connect.google_testing", "One person with a gmail.com address makes an app of type Personal, on one page of Google's: no review, and it stays connected. Several, or a mailbox outside the project's Workspace, need Audience External, published: while it is in Testing each connects again every 7 days. Never Make internal then: Google would refuse it (org_internal)."),
	}
}

func microsoftNotes(*System) []i18n.Msg {
	return []i18n.Msg{
		i18n.T("connect.microsoft_app", "In Microsoft Entra's admin center: an app registration for accounts in this organisational directory only, with this return address of type Web and these delegated permissions."),
		i18n.T("connect.microsoft_certificate", "Upload the certificate below under Certificates & secrets: {app} keeps its private key, and no secret is copied anywhere."),
		i18n.T("connect.microsoft_personal", "Personal Microsoft accounts (outlook.com) can't connect to an app in your own tenant."),
		i18n.T("connect.microsoft_forget", "Microsoft has no call that forgets one token: disconnecting drops {app}'s, and removing the app's consent at Microsoft forgets the rest."),
	}
}
