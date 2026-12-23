package engine

import (
	"cmp"
	"context"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

var serverName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*\.[a-z][a-z0-9-]*[a-z0-9]$`)

// Servers is how an address's mail is reached: by a password at its servers, by a road of its own, or as whoever has it says.
type Servers struct {
	By   string `json:"by"` // password, google, microsoft, forwarded (Cloudflare passes it on to a mailbox elsewhere), or ask
	Name string `json:"name,omitempty"`
	IMAP string `json:"imap"`
	SMTP string `json:"smtp"`           // with :587 where it isn't 465
	Page string `json:"page,omitempty"` // where its provider makes a password for an app
}

var providers = []struct {
	domains, mx []string // an address's own domain, and where the mail of others with it goes
	Servers
}{
	{[]string{"gmail.com", "googlemail.com"}, nil, Servers{"password", "Gmail", "imap.gmail.com", "smtp.gmail.com", "https://myaccount.google.com/apppasswords"}},
	{[]string{"icloud.com", "me.com", "mac.com"}, []string{"mail.icloud.com"}, Servers{"password", "iCloud", "imap.mail.me.com", "smtp.mail.me.com:587", "https://account.apple.com/account/manage"}},
	{[]string{"yahoo.com", "ymail.com", "rocketmail.com", "yahoo.co.uk", "yahoo.de", "yahoo.fr", "yahoo.es", "yahoo.it", "yahoo.ca", "yahoo.com.br", "yahoo.co.in"}, nil, Servers{"password", "Yahoo", "imap.mail.yahoo.com", "smtp.mail.yahoo.com", "https://login.yahoo.com/account/security"}},
	{[]string{"aol.com"}, nil, Servers{"password", "AOL", "imap.aol.com", "smtp.aol.com", "https://login.aol.com/account/security"}},
	{[]string{"fastmail.com", "fastmail.fm"}, []string{"messagingengine.com"}, Servers{"password", "Fastmail", "imap.fastmail.com", "smtp.fastmail.com", "https://app.fastmail.com/settings/security"}},
	{[]string{"zohomail.com"}, []string{"zoho.com"}, Servers{"password", "Zoho", "imappro.zoho.com", "smtppro.zoho.com", "https://accounts.zoho.com/home#security/app_password"}},
	{nil, []string{"google.com", "googlemail.com"}, Servers{By: "google", Name: "Google Workspace"}},
	{[]string{"outlook.com", "hotmail.com", "live.com", "msn.com"}, []string{"outlook.com"}, Servers{By: "microsoft", Name: "Microsoft"}},
	{nil, []string{"mx.cloudflare.net"}, Servers{By: "forwarded", Name: "Cloudflare"}},
}

// FindServers looks for an address's mail servers: among the known ones, by where its domain's mail goes, then as its
// domain says them itself. What is found is shown before a password is asked.
func (e *Engine) FindServers(ctx context.Context, v *Viewer, address string) (*Servers, error) {
	if v == nil || v.ID == 0 {
		return nil, Refusing(403, i18n.T("connect.signed_in", "Only someone signed in connects a mailbox."))
	}
	if address = strings.ToLower(strings.TrimSpace(address)); !EmailForm.MatchString(address) {
		return nil, RefusingOn("address", i18n.T("mailbox.address", "A mailbox's address is an email address, like support@example.com."))
	}
	_, domain, _ := strings.Cut(address, "@")
	for _, p := range providers {
		if slices.Contains(p.domains, domain) {
			return &p.Servers, nil
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	mx, _ := e.DNS.LookupMX(ctx, domain)
	for _, one := range mx {
		host := "." + strings.ToLower(strings.TrimSuffix(one.Host, "."))
		for _, p := range providers {
			if slices.ContainsFunc(p.mx, func(end string) bool { return strings.HasSuffix(host, "."+end) }) {
				return &p.Servers, nil
			}
		}
	}
	found := &Servers{By: "ask", IMAP: e.service(ctx, "imaps", domain), SMTP: cmp.Or(e.service(ctx, "submissions", domain), e.service(ctx, "submission", domain))}
	if found.IMAP != "" && found.SMTP != "" {
		found.By = "password"
	}
	return found, nil
}

func (e *Engine) service(ctx context.Context, name, domain string) string {
	_, all, _ := e.DNS.LookupSRV(ctx, name, "tcp", domain)
	want := map[string]uint16{"imaps": 993, "submissions": 465, "submission": 587}[name]
	for _, one := range all {
		if host := strings.ToLower(strings.TrimSuffix(one.Target, ".")); one.Port == want && serverName.MatchString(host) {
			if want == 587 {
				return net.JoinHostPort(host, strconv.Itoa(587))
			}
			return host
		}
	}
	return ""
}
