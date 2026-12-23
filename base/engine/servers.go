package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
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
	User string `json:"user,omitempty"` // of a mailbox connected before, where it isn't its address
}

var providers = []struct {
	domains, mx []string // an address's own domain, and where the mail of others with it goes
	Servers
}{
	{[]string{"gmail.com", "googlemail.com"}, nil, Servers{"password", "Gmail", "imap.gmail.com", "smtp.gmail.com", "https://myaccount.google.com/apppasswords", ""}},
	{[]string{"icloud.com", "me.com", "mac.com"}, []string{"mail.icloud.com"}, Servers{"password", "iCloud", "imap.mail.me.com", "smtp.mail.me.com:587", "https://account.apple.com/account/manage", ""}},
	{[]string{"yahoo.com", "ymail.com", "rocketmail.com", "yahoo.co.uk", "yahoo.de", "yahoo.fr", "yahoo.es", "yahoo.it", "yahoo.ca", "yahoo.com.br", "yahoo.co.in"}, nil, Servers{"password", "Yahoo", "imap.mail.yahoo.com", "smtp.mail.yahoo.com", "https://login.yahoo.com/account/security", ""}},
	{[]string{"aol.com"}, nil, Servers{"password", "AOL", "imap.aol.com", "smtp.aol.com", "https://login.aol.com/account/security", ""}},
	{[]string{"fastmail.com", "fastmail.fm"}, []string{"messagingengine.com"}, Servers{"password", "Fastmail", "imap.fastmail.com", "smtp.fastmail.com", "https://app.fastmail.com/settings/security", ""}},
	{[]string{"zohomail.com"}, []string{"zoho.com"}, Servers{"password", "Zoho", "imappro.zoho.com", "smtppro.zoho.com", "https://accounts.zoho.com/home#security/app_password", ""}},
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
	if had, err := e.serversHad(ctx, v, address); err != nil || had != nil {
		return had, err
	}
	_, domain, _ := strings.Cut(address, "@")
	for _, p := range providers {
		if slices.Contains(p.domains, domain) {
			return &p.Servers, nil
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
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
	if found.IMAP == "" {
		at := []string{domain}
		if len(mx) > 0 {
			host := strings.ToLower(strings.TrimSuffix(mx[0].Host, "."))
			_, beyond, _ := strings.Cut(host, ".")
			at = append(at, beyond, host)
		}
		found.IMAP, found.SMTP = e.guess(ctx, at)
	}
	if found.IMAP != "" && found.SMTP != "" {
		found.By = "password"
	}
	return found, nil
}

// serversHad are those of a mailbox of the person's own that only needs its password again.
func (e *Engine) serversHad(ctx context.Context, v *Viewer, address string) (*Servers, error) {
	c, sealed := &Conn{kind: "imap"}, []byte(nil)
	if err := e.db.QueryRowContext(ctx, `SELECT n.account, n.user_id, n.token FROM connection n JOIN mailbox m ON m.connection_id = n.id JOIN integration g ON g.id = n.integration_id
		WHERE m.address = ? AND g.kind = 'imap' AND n.token IS NOT NULL AND (m.user_id = ? OR m.kind <> 'personal' AND ?)`, address, v.ID, v.Admin).Scan(&c.account, &c.user, &sealed); err != nil {
		return nil, Ignore(err, sql.ErrNoRows)
	}
	plain, err := e.Unseal(sealed, c.bound())
	if err == nil {
		err = json.Unmarshal(plain, &c.tok)
	}
	if err != nil {
		return nil, err
	}
	had := c.tok.Login
	out := &Servers{By: "password", IMAP: had.IMAP, SMTP: strings.TrimSuffix(had.SMTP, ":465")}
	if had.User != address {
		out.User = had.User
	}
	for _, p := range providers {
		if p.IMAP != "" && p.IMAP == had.IMAP {
			out.Name, out.Page = p.Name, p.Page
		}
	}
	return out, nil
}

// guess tries the names mail companies give their servers, on an address's domain and on the host its mail goes to.
func (e *Engine) guess(ctx context.Context, at []string) (imap, smtp string) {
	ctx, over := context.WithTimeout(ctx, 5*time.Second)
	defer over()
	names := func(kind string) (out []string) {
		for _, d := range at {
			out = append(out, kind+"."+d, "mail."+d, d)
		}
		out = slices.DeleteFunc(out, func(n string) bool { return !serverName.MatchString(n) })
		return slices.Compact(out)
	}
	there := func(at string) bool {
		conn, _, err := e.dialMail(ctx, at)
		if err == nil {
			conn.Close()
		}
		return err == nil
	}
	var first sync.WaitGroup
	hosts := names("imap")
	found := make([]bool, len(hosts))
	for i, host := range hosts {
		first.Go(func() { found[i] = there(host + ":993") })
	}
	first.Wait()
	i := slices.Index(found, true)
	if i < 0 {
		return "", ""
	}
	// One after another, and few: a host may count how many of these an app opens in a day.
	for _, host := range slices.Compact([]string{strings.Replace(hosts[i], "imap.", "smtp.", 1), hosts[i]}) {
		for _, port := range []string{":465", ":587"} {
			if there(host + port) {
				return hosts[i], strings.TrimSuffix(host+port, ":465")
			}
		}
	}
	return hosts[i], ""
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
