package engine

import (
	"bytes"
	"cmp"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Connections: a company's own app at Google or Microsoft, set up once by an Admin, and each
// authorisation under it: a person's mailbox and calendar, or a shared support mailbox. The
// sign-in is OAuth's code flow; its state is good once, for ten minutes, for the person who
// started it. Every call goes to the provider's own hosts and nowhere else, through the same
// guard on outside addresses a flow's calls take. docs/integrations/GOOGLE.md and docs/integrations/MICROSOFT.md say what the
// vendors' documents say each call is.

// providerHosts are the only hosts each provider's calls may reach.
var providerHosts = map[string][]string{
	"google":    {"accounts.google.com", "oauth2.googleapis.com", "openidconnect.googleapis.com", "gmail.googleapis.com", "www.googleapis.com"},
	"microsoft": {"login.microsoftonline.com", "graph.microsoft.com", "outlook.office.com"},
	"slack":     {"slack.com", "hooks.slack.com"},
}

// ownHost says a host is one of a system's own. A Teams channel's address is at Microsoft's
// workflow hosts, whose names vary by region and environment; Zoom's are its subdomains.
func ownHost(kind, host string) bool {
	switch kind {
	case "teams":
		return slices.ContainsFunc(teamsHosts, func(suffix string) bool { return strings.HasSuffix(host, suffix) && len(host) > len(suffix) })
	case "zoom":
		// Recordings and transcripts are downloaded from the account's own web host.
		return host == "zoom.us" || strings.HasSuffix(host, ".zoom.us")
	}
	return slices.Contains(providerHosts[kind], host)
}

// scopes are what each provider is asked for: mail read and sent, the calendar both ways,
// and the address that connected.
var scopes = map[string][]string{
	"google": {"openid", "email", "https://www.googleapis.com/auth/gmail.readonly", "https://www.googleapis.com/auth/gmail.send",
		"https://www.googleapis.com/auth/calendar.events", "https://www.googleapis.com/auth/calendar.freebusy"},
	"microsoft": {"openid", "email", "offline_access", "User.Read", "Mail.ReadWrite", "Mail.Send", "Calendars.ReadWrite"},
}

// rateLimited is a provider asking the CRM to wait: the slice stops, and starts again then.
type rateLimited struct{ after time.Duration }

func (r *rateLimited) Error() string { return fmt.Sprintf("asked to wait %s", r.after) }

// errGone is a position the provider no longer knows: start again from now.
var errGone = errors.New("the position is too old")

// errReconnect is a token the provider no longer honours: the person connects again.
var errReconnect = refuse(409, "Google or Microsoft no longer accepts this connection: connect it again.")

// App is the company's own app at a provider, as Setup shows it, with what to enter there.
type App struct {
	Kind        string   `json:"kind"`
	State       string   `json:"state"` // draft, ready, failing
	ClientID    string   `json:"client_id"`
	Tenant      string   `json:"tenant,omitempty"`
	HasSecret   bool     `json:"has_secret"`
	Certificate string   `json:"certificate,omitempty"` // Microsoft: the PEM to upload, so no secret crosses
	TestedAt    *string  `json:"tested_at"`
	TestedAs    *string  `json:"tested_as"`
	Name        string   `json:"app_name"`       // what to call the app there
	Return      string   `json:"return_address"` // the redirect URI to enter there
	Scopes      []string `json:"scopes"`         // the permissions to add there
	Notes       []string `json:"notes"`          // what to know before starting, one a line
	// Slack: the manifest to make the app from, the address Slack sends to, and whether an
	// answer from an app just woken can miss Slack's three seconds.
	Manifest  string     `json:"manifest,omitempty"`
	Address   string     `json:"request_address,omitempty"`
	ColdStart *ColdStart `json:"cold_start,omitempty"`
	// Slack: the permissions an app made from an older manifest lacks, and the events to add with
	// them: what to update at Slack, by pasting the manifest again.
	Lacks  []string `json:"lacks,omitempty"`
	Events []string `json:"events,omitempty"`
}

// Apps are the company's apps at Google and Microsoft, made or not, for an Admin.
func (e *Engine) Apps(ctx context.Context, v *Viewer) ([]App, error) {
	if err := admin(v); err != nil {
		return nil, err
	}
	out := []App{}
	for _, kind := range []string{"google", "microsoft", "slack", "zoom"} {
		a := App{Kind: kind, State: "draft", Name: cmp.Or(e.Catalog().Company.Name, "Our") + " CRM", Return: e.returnAddress(), Scopes: scopes[kind]}
		switch kind {
		case "slack":
			a.Return, a.Scopes, a.Manifest, a.Address, a.ColdStart = "", slackScopes, e.slackManifest(), strings.TrimSuffix(e.URL, "/")+"/slack", &coldStart
		case "zoom":
			a.Return, a.Scopes = "", zoomScopes
		}
		var secret []byte
		var cert sql.NullString
		err := e.db.QueryRowContext(ctx, `SELECT state, client_id, tenant, secret, public_key, tested_at, tested_as FROM integration WHERE kind = ?`, kind).Scan(
			&a.State, &a.ClientID, &a.Tenant, &secret, &cert, &a.TestedAt, &a.TestedAs)
		if err != nil && err != sql.ErrNoRows {
			return nil, err
		}
		a.HasSecret, a.Certificate = len(secret) > 0, cert.String
		if kind == "slack" {
			a.Tenant, a.Events = "", slackEvents
			if ws, err := e.slackReady(ctx); err != nil {
				return nil, err
			} else if ws != nil {
				a.Lacks = ws.lacks()
			}
		}
		a.Notes = map[string][]string{
			"google": {"In Google Cloud's console: a project (a new one, or one the company keeps for the CRM), the Gmail and Calendar APIs switched on, the sign-in screen (Google Auth Platform), and a client of type Web application with this return address. Download its client file and give it here.",
				"Audience Internal needs no review by Google and works for everyone in the Google Workspace the project is in.",
				"A gmail.com mailbox, or one outside the project's Workspace, needs Audience External in Testing, with each address listed as a test user, connected again every 7 days. Never Make internal then: Google would refuse it (org_internal)."},
			"microsoft": {"In Microsoft Entra's admin center: an app registration for accounts in this organisational directory only, with this return address of type Web and these delegated permissions.",
				"Upload the certificate below under Certificates & secrets: the CRM keeps its private key, and no secret is copied anywhere.",
				"Personal Microsoft accounts (outlook.com) can't connect to an app in your own tenant.",
				"Microsoft has no call that forgets one token: disconnecting drops the CRM's, and removing the app's consent at Microsoft forgets the rest."},
			"slack": {"At api.slack.com/apps: Create new app, Paste a manifest, Continue; paste the manifest below, pick the workspace, Next; then Create and Install, which installs it at once (where the workspace asks an admin to approve apps, it waits for them).",
				"Paste back the App ID (on Basic Information, or the address of any of the app's pages), the Bot User OAuth Token (on Install App, at api.slack.com/apps/<App ID>/install-on-team; it starts xoxb-) and the Signing Secret (on Basic Information, at api.slack.com/apps/<App ID>/general).",
				"Slack checks the request address when the app is made, before the CRM has its signing secret, so that check fails: after Test here, press Verify beside the address in the app's Event Subscriptions.",
				"Whoever acts in Slack acts as the person in the CRM with the same email address, with exactly their access. Someone the CRM doesn't know is told so, and nothing is done."},
			"zoom": {"In Zoom's App Marketplace: Develop, Build App, Server-to-Server OAuth app. Add these scopes, then Activate it.",
				"Paste back its Account ID, Client ID and Client Secret, from the app's App Credentials page.",
				"Making the app needs a Zoom admin's role. Who came, recordings and transcripts need a Pro plan or higher; meeting links work on every plan.",
				"Every 15 minutes the CRM reads the finished meetings of the people here who are Zoom users in the account, by their email."},
		}[kind]
		out = append(out, a)
	}
	return out, nil
}

func (e *Engine) returnAddress() string {
	return strings.TrimSuffix(e.URL, "/") + "/api/connect/return"
}

// AppSpec is what an Admin gives back: Google's downloaded client file; Microsoft's tenant
// and application ids; Slack's bot token and signing secret; Zoom's account id, client id and
// secret.
type AppSpec struct {
	ClientFile    string `json:"client_file"`
	Tenant        string `json:"tenant"`
	ClientID      string `json:"client_id"`
	BotToken      string `json:"bot_token"`
	SigningSecret string `json:"signing_secret"`
	Account       string `json:"account_id"`
	Secret        string `json:"client_secret"`
}

// SaveApp keeps the company's app at a provider. For Microsoft the first save makes the key
// pair whose certificate is uploaded there. For an Admin.
func (e *Engine) SaveApp(ctx context.Context, v *Viewer, kind string, a AppSpec) error {
	if err := admin(v); err != nil {
		return err
	}
	var client, tenant string
	var secret []byte
	var cert any
	switch kind {
	case "google":
		var file struct {
			Web *struct {
				ClientID     string   `json:"client_id"`
				ClientSecret string   `json:"client_secret"`
				RedirectURIs []string `json:"redirect_uris"`
				ProjectID    string   `json:"project_id"`
			} `json:"web"`
		}
		bad := &Error{Status: 400, Fields: []FieldError{{"client_file", "That isn't a client file of a Web application from Google Cloud's console: download it again from the client's page and give that."}}}
		if len(a.ClientFile) > 64<<10 || json.Unmarshal([]byte(a.ClientFile), &file) != nil || file.Web == nil || file.Web.ClientID == "" || file.Web.ClientSecret == "" ||
			!strings.HasSuffix(file.Web.ClientID, ".apps.googleusercontent.com") || len(file.Web.ClientSecret) > 200 || len(file.Web.ClientID) > 200 {
			return bad
		}
		if !slices.Contains(file.Web.RedirectURIs, e.returnAddress()) {
			return &Error{Status: 400, Fields: []FieldError{{"client_file", "The client doesn't have this CRM's return address: add " + e.returnAddress() + " to its Authorized redirect URIs, save, and download the file again."}}}
		}
		sealed, err := e.seal([]byte(file.Web.ClientSecret), "integration "+kind)
		if err != nil {
			return err
		}
		client, secret = file.Web.ClientID, sealed
		// The project it is in, kept only to link straight to the client's pages at Google.
		if googleProject.MatchString(file.Web.ProjectID) {
			tenant = file.Web.ProjectID
		}
	case "slack":
		return e.saveSlack(ctx, v, a)
	case "zoom":
		return e.saveZoom(ctx, v, a)
	case "microsoft":
		id := regexpGUID.MatchString
		if a.Tenant = strings.TrimSpace(a.Tenant); !id(a.Tenant) {
			return &Error{Status: 400, Fields: []FieldError{{"tenant", "The directory (tenant) id is on the app registration's Overview, like 72f988bf-86f1-41af-91ab-2d7cd011db47."}}}
		}
		if a.ClientID = strings.TrimSpace(a.ClientID); !id(a.ClientID) {
			return &Error{Status: 400, Fields: []FieldError{{"client_id", "The application (client) id is on the app registration's Overview, like 72f988bf-86f1-41af-91ab-2d7cd011db47."}}}
		}
		client, tenant = a.ClientID, a.Tenant
		var had []byte
		if err := ignore(e.db.QueryRowContext(ctx, `SELECT secret FROM integration WHERE kind = 'microsoft'`).Scan(&had), sql.ErrNoRows); err != nil {
			return err
		}
		if len(had) == 0 {
			key, pemCert, err := keyPair(e.Catalog().Company.Name, e.Now())
			if err != nil {
				return err
			}
			if secret, err = e.seal(key, "integration "+kind); err != nil {
				return err
			}
			cert = pemCert
		}
	default:
		return refuse(404, "There's no such system to connect.")
	}
	return e.write(ctx, v, func(w *work) error {
		if err := w.exec(`INSERT INTO integration (kind, client_id, tenant, secret, public_key, state, created_by, created_at, updated_at) VALUES (?1, ?2, ?3, ?4, ?5, 'draft', ?6, ?7, ?7)
			ON CONFLICT (kind) DO UPDATE SET client_id = excluded.client_id, tenant = excluded.tenant, secret = coalesce(excluded.secret, secret),
			public_key = coalesce(excluded.public_key, public_key), state = 'draft', tested_at = NULL, tested_as = NULL, updated_at = excluded.updated_at`,
			kind, client, tenant, nullBytes(secret), cert, w.me(), w.now); err != nil {
			return err
		}
		w.events = append(w.events, Event{"connection", 0})
		return w.audit("connection", "changed", kind+" app", map[string]string{"client_id": client, "tenant": tenant})
	})
}

func nullBytes(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return b
}

// keyPair makes the RSA key the CRM signs Microsoft's client assertions with, and a
// self-signed certificate of it to upload there, valid two years.
func keyPair(company string, now time.Time) ([]byte, string, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, "", err
	}
	serial, _ := rand.Int(rand.Reader, big.NewInt(1<<62))
	der, err := x509.CreateCertificate(rand.Reader, &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: cmp.Or(company, "CRM") + " CRM"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(2, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature}, &x509.Certificate{SerialNumber: serial,
		Subject: pkix.Name{CommonName: cmp.Or(company, "CRM") + " CRM"}}, &key.PublicKey, key)
	if err != nil {
		return nil, "", err
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	return private, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), err
}

// app is a provider's app as the engine calls it, its secret unsealed.
type app struct {
	kind, client, tenant string
	secret               []byte // Google: the client secret; Microsoft: the PKCS #8 private key
	cert                 string
}

func (e *Engine) app(ctx context.Context, kind string) (*app, error) {
	a := &app{kind: kind}
	var sealed []byte
	var cert sql.NullString
	err := e.db.QueryRowContext(ctx, `SELECT client_id, tenant, secret, public_key FROM integration WHERE kind = ? AND client_id <> ''`, kind).Scan(&a.client, &a.tenant, &sealed, &cert)
	if err == sql.ErrNoRows || err == nil && len(sealed) == 0 {
		return nil, refuse(409, "An Admin sets up the company's %s app in Setup's Connections first.", map[string]string{"google": "Google", "microsoft": "Microsoft"}[kind])
	} else if err != nil {
		return nil, err
	}
	a.cert = cert.String
	a.secret, err = e.unseal(sealed, "integration "+kind)
	return a, err
}

// googleProject is a project id as Google Cloud makes them.
var googleProject = regexp.MustCompile(`^[a-z][a-z0-9-]{4,28}[a-z0-9]$`)

var regexpGUID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// The provider's client --------------------------------------------------------------------

// guarded is a transport that sends a provider's calls only to its own hosts, and only to
// public addresses. Hosts the tests replace (Engine.Hosts) are reached at their stand-ins.
type guarded struct {
	e     *Engine
	kind  string
	inner http.RoundTripper
}

func (g guarded) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "https" || !ownHost(g.kind, r.URL.Hostname()) || r.URL.Port() != "" && r.URL.Port() != "443" {
		return nil, fmt.Errorf("%s is not one of %s's own addresses", r.URL.Host, g.kind)
	}
	if fake, ok := g.e.Hosts[r.URL.Hostname()]; ok {
		to, _ := url.Parse(fake)
		r = r.Clone(r.Context())
		r.URL.Scheme, r.URL.Host, r.Host = to.Scheme, to.Host, to.Host
	}
	return g.inner.RoundTrip(r)
}

func (e *Engine) provider(kind string) *http.Client {
	stand := map[string]bool{}
	for _, fake := range e.Hosts {
		if u, err := url.Parse(fake); err == nil {
			stand[u.Host] = true
		}
	}
	dial := &net.Dialer{Timeout: 5 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil || !public(netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port())) && !stand[address] {
			return errPrivate
		}
		return nil
	}}
	return &http.Client{
		Timeout: 30 * time.Second,
		Transport: guarded{e, kind, &http.Transport{Proxy: nil, DialContext: dial.DialContext, TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 20 * time.Second,
			MaxResponseHeaderBytes: 64 << 10}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// answerMost is the most of a provider's JSON answer read: a page of messages with their text.
const answerMost = 8 << 20

// grant is what a connection holds, sealed.
type grant struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Expiry  int64  `json:"expiry"`
	Scope   string `json:"scope"`
	IDToken string `json:"id_token,omitempty"`
}

// conn is a connection as the engine calls through it.
type conn struct {
	id      int64
	kind    string
	account string
	user    sql.NullInt64
	tok     grant
	app     *app
}

// bound is what a connection's token is sealed for: its system, its account and its person, so
// that one person's token moved to another's connection is refused there.
func (c *conn) bound() string {
	return fmt.Sprintf("connection %s %s %d", c.kind, c.account, c.user.Int64)
}

func (e *Engine) conn(ctx context.Context, id int64) (*conn, error) {
	c := &conn{id: id}
	var sealed []byte
	var state string
	if err := e.db.QueryRowContext(ctx, `SELECT g.kind, n.account, n.user_id, n.token, n.state FROM connection n JOIN integration g ON g.id = n.integration_id WHERE n.id = ?`, id).Scan(
		&c.kind, &c.account, &c.user, &sealed, &state); err != nil {
		return nil, err
	}
	if state == "disconnected" || state == "reconnect" || len(sealed) == 0 {
		return nil, errReconnect
	}
	plain, err := e.unseal(sealed, c.bound())
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(plain, &c.tok); err != nil {
		return nil, err
	}
	c.app, err = e.app(ctx, c.kind)
	return c, err
}

// tokenURL is where a provider's tokens are got.
func (a *app) tokenURL() string {
	if a.kind == "google" {
		return "https://oauth2.googleapis.com/token"
	}
	return "https://login.microsoftonline.com/" + a.tenant + "/oauth2/v2.0/token"
}

// credentials are what proves the app to the token endpoint: Google's secret, or for
// Microsoft a client assertion signed with the app's key.
func (a *app) credentials(form url.Values, now time.Time) error {
	form.Set("client_id", a.client)
	if a.kind == "google" {
		form.Set("client_secret", string(a.secret))
		return nil
	}
	assertion, err := a.assertion(now)
	form.Set("client_assertion_type", "urn:ietf:params:oauth:client-assertion-type:jwt-bearer")
	form.Set("client_assertion", assertion)
	form.Set("scope", strings.Join(scopes["microsoft"], " "))
	return err
}

// assertion is the JWT Microsoft takes in place of a secret: PS256, with the certificate's
// SHA-256 thumbprint, for its token endpoint, good for five minutes.
func (a *app) assertion(now time.Time) (string, error) {
	block, _ := pem.Decode([]byte(a.cert))
	if block == nil {
		return "", errors.New("the Microsoft app has no certificate")
	}
	thumb := sha256.Sum256(block.Bytes)
	key, err := x509.ParsePKCS8PrivateKey(a.secret)
	if err != nil {
		return "", err
	}
	part := func(v any) string {
		raw, _ := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(raw)
	}
	jti := make([]byte, 16)
	rand.Read(jti)
	unsigned := part(map[string]string{"alg": "PS256", "typ": "JWT", "x5t#S256": base64.RawURLEncoding.EncodeToString(thumb[:])}) + "." +
		part(map[string]any{"aud": a.tokenURL(), "iss": a.client, "sub": a.client, "jti": hex.EncodeToString(jti), "nbf": now.Unix(), "iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix()})
	digest := sha256.Sum256([]byte(unsigned))
	sig, err := rsa.SignPSS(rand.Reader, key.(*rsa.PrivateKey), crypto.SHA256, digest[:], &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash})
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(sig), err
}

// exchange asks the token endpoint for tokens: by a code, or by a refresh token.
func (e *Engine) exchange(ctx context.Context, a *app, form url.Values) (grant, error) {
	var t grant
	if err := a.credentials(form, e.Now()); err != nil {
		return t, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.tokenURL(), strings.NewReader(form.Encode()))
	if err != nil {
		return t, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := e.provider(a.kind).Do(req)
	if err != nil {
		return t, fmt.Errorf("%s couldn't be reached.", providerName(a.kind))
	}
	defer resp.Body.Close()
	var got struct {
		grant
		ExpiresIn int64  `json:"expires_in"`
		Error     string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&got); err != nil {
		return t, fmt.Errorf("%s answered without a token.", providerName(a.kind))
	}
	if got.Error == "invalid_grant" {
		return t, errReconnect
	}
	if resp.StatusCode != 200 || got.Access == "" {
		return t, fmt.Errorf("%s refused the connection: %s.", providerName(a.kind), oauthWords(cmp.Or(got.Error, resp.Status)))
	}
	got.grant.Expiry = e.Now().Add(time.Duration(got.ExpiresIn) * time.Second).Unix()
	return got.grant, nil
}

// fresh is an access token good for a minute more, refreshed and kept when it isn't.
func (e *Engine) fresh(ctx context.Context, c *conn) (string, error) {
	if c.tok.Access != "" && e.Now().Add(time.Minute).Unix() < c.tok.Expiry {
		return c.tok.Access, nil
	}
	got, err := e.exchange(ctx, c.app, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {c.tok.Refresh}})
	if err == errReconnect {
		_, uerr := e.db.ExecContext(ctx, `UPDATE connection SET state = 'reconnect', error = ? WHERE id = ?`, errReconnect.Text, c.id)
		e.Changed(Event{"connection", 0})
		return "", cmpErr(uerr, err)
	} else if err != nil {
		return "", err
	}
	got.Refresh = cmp.Or(got.Refresh, c.tok.Refresh)
	c.tok = got
	raw, _ := json.Marshal(got)
	sealed, err := e.seal(raw, c.bound())
	if err != nil {
		return "", err
	}
	_, err = e.db.ExecContext(ctx, `UPDATE connection SET token = ? WHERE id = ?`, sealed, c.id)
	return got.Access, err
}

// api is one call to a provider's API as a connection: JSON in, JSON out. A 401 refreshes
// the token once; a provider asking to wait is a rateLimited; a position it no longer knows
// is errGone; anything else that is not a success is an error in a sentence.
func (e *Engine) api(ctx context.Context, c *conn, method, address string, in, out any, header ...string) error {
	resp, err := e.send(ctx, c, method, address, in, header...)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if out == nil || resp.StatusCode == 204 || resp.StatusCode == 202 {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, answerMost)).Decode(out); err != nil {
		return fmt.Errorf("%s's answer couldn't be read.", providerName(c.kind))
	}
	return nil
}

// send makes a call and answers its response when it is a success, the body for its caller
// to read and close.
func (e *Engine) send(ctx context.Context, c *conn, method, address string, in any, header ...string) (*http.Response, error) {
	for try := 0; ; try++ {
		access, err := e.fresh(ctx, c)
		if err != nil {
			return nil, err
		}
		var body io.Reader
		var kind string
		_, streamed := in.(io.Reader)
		switch in := in.(type) {
		case nil:
		case io.Reader:
			body = in
		default:
			raw, _ := json.Marshal(in)
			body, kind = bytes.NewReader(raw), "application/json"
		}
		req, err := http.NewRequestWithContext(ctx, method, address, body)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+access)
		if kind != "" {
			req.Header.Set("Content-Type", kind)
		}
		for i := 0; i+1 < len(header); i += 2 {
			req.Header.Add(header[i], header[i+1])
		}
		resp, err := e.provider(c.kind).Do(req)
		if err != nil {
			return nil, fmt.Errorf("%s couldn't be reached.", providerName(c.kind))
		}
		if resp.StatusCode < 300 {
			return resp, nil
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
		resp.Body.Close()
		reason := string(raw)
		switch {
		case resp.StatusCode == 401 && try == 0 && !streamed:
			c.tok.Access = ""
			continue
		case resp.StatusCode == 401:
			return nil, errReconnect
		case resp.StatusCode == 429 || resp.StatusCode == 403 && strings.Contains(reason, "ateLimitExceeded"):
			wait, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
			return nil, &rateLimited{time.Duration(max(wait, 30)) * time.Second}
		case resp.StatusCode == 404, resp.StatusCode == 410:
			return nil, errGone
		}
		var said struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		json.Unmarshal(raw, &said)
		return nil, providerSaid(providerName(c.kind), resp.StatusCode, cmp.Or(said.Error.Message, http.StatusText(resp.StatusCode)))
	}
}

// providerName is a system as people name it.
func providerName(kind string) string {
	return map[string]string{"google": "Google", "microsoft": "Microsoft", "standin": "The practice mailbox", "zoom": "Zoom", "slack": "Slack"}[kind]
}

// providerSaid is a provider's refusal as a person reads it: whose side it failed on, in the
// provider's own words, so a person knows whether trying again can help.
func providerSaid(name string, status int, words string) error {
	words = strings.TrimSuffix(cut(plainWords(words), 200), ".")
	if status >= 500 {
		return fmt.Errorf("%s had a problem on its side: %s.", name, words)
	}
	return fmt.Errorf("%s refused it: %s.", name, words)
}

// oauthWords says a token endpoint's refusal in plain words.
func oauthWords(code string) string {
	if said, ok := map[string]string{"invalid_client": "the company's app there was deleted, or its secret changed: an Admin sets it up again in Connections",
		"unauthorized_client": "the company's app there may not do this: an Admin checks it in Connections", "invalid_scope": "a permission the CRM asks for isn't one the app has"}[code]; ok {
		return said
	}
	return cut(plainWords(code), 100)
}

// The sign-in -------------------------------------------------------------------------------

// Connect starts a connection: the address to send the person's browser to. What it connects
// is the person's own mailbox and calendar, a support mailbox for a team (an Admin's), or the
// Admin's Test of the company's app.
func (e *Engine) Connect(ctx context.Context, v *Viewer, kind, mailbox string, team *int64) (string, error) {
	if v == nil || v.ID == 0 {
		return "", refuse(403, "Only someone signed in connects a mailbox.")
	}
	if mailbox != "personal" {
		if err := admin(v); err != nil {
			return "", refuse(403, "Only an Admin connects a support mailbox or tests the company's app.")
		}
	}
	if mailbox != "personal" && mailbox != "support" && mailbox != "test" {
		return "", refuse(400, "Connect a personal mailbox, a support mailbox or a test.")
	}
	if !providerHostsKnown(kind) {
		return "", refuse(404, "There's no such system to connect.")
	}
	a, err := e.app(ctx, kind)
	if err != nil {
		return "", err
	}
	if mailbox == "support" && team != nil {
		if err := e.exists(ctx, e.db, `SELECT 1 FROM _group WHERE id = ? AND gone_at IS NULL`, *team); err != nil {
			return "", &Error{Status: 400, Fields: []FieldError{{"team_id", "There's no such team."}}}
		}
	}
	state := rand.Text() + rand.Text()
	sum := sha256.Sum256([]byte(state))
	verifier := ""
	q := url.Values{"client_id": {a.client}, "response_type": {"code"}, "redirect_uri": {e.returnAddress()}, "scope": {strings.Join(scopes[kind], " ")}, "state": {state}}
	address := "https://accounts.google.com/o/oauth2/v2/auth?"
	if kind == "google" {
		q.Set("access_type", "offline")
		q.Set("prompt", "consent select_account")
		q.Set("include_granted_scopes", "true")
	} else {
		if v.Email != "" && mailbox == "personal" {
			q.Set("login_hint", v.Email)
		}
		verifier = rand.Text() + rand.Text()
		challenge := sha256.Sum256([]byte(verifier))
		q.Set("code_challenge", base64.RawURLEncoding.EncodeToString(challenge[:]))
		q.Set("code_challenge_method", "S256")
		q.Set("prompt", "select_account")
		address = "https://login.microsoftonline.com/" + a.tenant + "/oauth2/v2.0/authorize?"
	}
	if _, err := e.db.ExecContext(ctx, `INSERT INTO connect_state (state_hash, user_id, kind, mailbox, team_id, verifier, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		hex.EncodeToString(sum[:]), v.ID, kind, mailbox, team, verifier, e.now()); err != nil {
		return "", err
	}
	return address + q.Encode(), nil
}

// ungranted are the permissions Google was asked for and not given, as its console names them:
// its token's scope lists what the person ticked.
func ungranted(kind, granted string) []string {
	if kind != "google" {
		return nil
	}
	var out []string
	for _, s := range scopes["google"] {
		if strings.HasPrefix(s, "https://") && !slices.Contains(strings.Fields(granted), s) {
			out = append(out, strings.TrimPrefix(s, "https://www.googleapis.com/auth/"))
		}
	}
	return out
}

func providerHostsKnown(kind string) bool { return kind == "google" || kind == "microsoft" }

// Connected finishes a connection the person started, with what the provider sent back: the
// state, good once, for ten minutes, for them alone; and the code, or the provider's refusal.
// It answers the connection made, 0 for a Test.
func (e *Engine) Connected(ctx context.Context, v *Viewer, state, code, refused string) (int64, error) {
	if v == nil || v.ID == 0 {
		return 0, refuse(403, "Sign in to connect a mailbox.")
	}
	sum := sha256.Sum256([]byte(state))
	var id, user int64
	var kind, mailbox, verifier, created string
	var team sql.NullInt64
	hash := hex.EncodeToString(sum[:])
	err := e.db.QueryRowContext(ctx, `UPDATE connect_state SET used_at = ? WHERE state_hash = ? AND used_at IS NULL AND user_id = ? RETURNING id, user_id, kind, mailbox, team_id, verifier, created_at`,
		e.now(), hash, v.ID).Scan(&id, &user, &kind, &mailbox, &team, &verifier, &created)
	if err == sql.ErrNoRows && e.exists(ctx, e.db, `SELECT 1 FROM connect_state WHERE state_hash = ? AND user_id <> ?`, hash, v.ID) == nil {
		return 0, refuse(403, "Someone else started this sign-in: only they can finish it.")
	}
	switch {
	case err == sql.ErrNoRows || len(state) > 200:
		return 0, refuse(400, "This sign-in isn't one the CRM started, or it was finished already: start again from Connections.")
	case err != nil:
		return 0, err
	case e.Now().Sub(instant(created)) > 10*time.Minute:
		return 0, refuse(400, "This sign-in took more than ten minutes: start again from Connections.")
	case refused != "" || code == "":
		return 0, refuse(400, "The connection wasn't allowed at %s: nothing was connected.", map[string]string{"google": "Google", "microsoft": "Microsoft"}[kind])
	}
	a, err := e.app(ctx, kind)
	if err != nil {
		return 0, err
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {cut(code, 2000)}, "redirect_uri": {e.returnAddress()}}
	if verifier != "" {
		form.Set("code_verifier", verifier)
	}
	tok, err := e.exchange(ctx, a, form)
	if err != nil {
		return 0, err
	}
	c := &conn{kind: kind, tok: tok, app: a}
	// Google asks for each permission with a box of its own: one left unticked is said, and nothing is kept.
	if missing := ungranted(kind, tok.Scope); len(missing) > 0 {
		e.revoke(ctx, c)
		return 0, refuse(400, "Google wasn't given every permission the CRM asks for (%s): on Google's screen tick Select all, then try again.", strings.Join(missing, ", "))
	}
	account, err := e.whoIs(ctx, c)
	if err != nil {
		return 0, err
	}
	if mailbox == "test" {
		e.revoke(ctx, c)
		return 0, e.write(ctx, v, func(w *work) error {
			w.events = append(w.events, Event{"connection", 0})
			return w.exec(`UPDATE integration SET state = 'ready', tested_at = ?, tested_as = ?, updated_at = ?1 WHERE kind = ?`, w.now, account, kind)
		})
	}
	raw, _ := json.Marshal(tok)
	sealed, err := e.seal(raw, (&conn{kind: kind, account: account, user: sql.NullInt64{Int64: v.ID, Valid: true}}).bound())
	if err != nil {
		return 0, err
	}
	var expires any
	_, domain, _ := strings.Cut(account, "@")
	if kind == "google" && slices.Contains([]string{"gmail.com", "googlemail.com"}, domain) {
		expires = e.Now().AddDate(0, 0, 7).UTC().Format(stamp)
	}
	var connection, box int64
	err = e.write(ctx, v, func(w *work) error {
		var user any = v.ID
		var teamID any
		if mailbox == "support" {
			user, teamID = nil, team
		}
		var owner sql.NullInt64
		var kindHad, stateHad string
		err := w.tx.QueryRowContext(w.ctx, `SELECT m.user_id, m.kind, n.state FROM mailbox m JOIN connection n ON n.id = m.connection_id WHERE m.address = ?`, account).Scan(&owner, &kindHad, &stateHad)
		switch other := kindHad != mailbox || mailbox == "personal" && owner.Int64 != v.ID; {
		case err == sql.ErrNoRows:
		case err != nil:
			return err
		case other && stateHad != "disconnected":
			return refuse(409, "%s is connected already, by someone else or as another kind of mailbox.", account)
		case other:
			if mailbox == "support" {
				if err := w.stopFrom(account); err != nil {
					return err
				}
			}
			// It starts as a new address does, so mail that came to who had it is never read as this
			// one's, and mail to it is no longer mail to them.
			if err := w.exec(`UPDATE mailbox SET kind = ?, user_id = ?, team_id = NULL, give_out = NULL, turn_id = NULL, mail_position = '', calendar_position = '',
				synced_at = NULL, filled_back_to_at = NULL, fill_back_to_at = NULL WHERE address = ?`, mailbox, user, account); err != nil {
				return err
			}
			if err := w.exec(`UPDATE endpoint SET user_id = NULL WHERE kind = 'email' AND address = ?`, account); err != nil {
				return err
			}
		}
		if err := w.tx.QueryRowContext(w.ctx, `INSERT INTO connection (integration_id, user_id, account, granted, token, expires_at, state, connected_at)
			VALUES ((SELECT id FROM integration WHERE kind = ?1), ?2, ?3, ?4, ?5, ?6, 'connected', ?7)
			ON CONFLICT (integration_id, account) WHERE state <> 'disconnected' DO UPDATE SET user_id = excluded.user_id, granted = excluded.granted, token = excluded.token,
			expires_at = excluded.expires_at, state = 'connected', error = '', connected_at = excluded.connected_at RETURNING id`,
			kind, v.ID, account, cut(tok.Scope, 2000), sealed, expires, w.now).Scan(&connection); err != nil {
			return err
		}
		if err := w.tx.QueryRowContext(w.ctx, `INSERT INTO mailbox (connection_id, address, kind, user_id, team_id) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (address) DO UPDATE SET connection_id = excluded.connection_id, team_id = coalesce(excluded.team_id, team_id), is_active = 1, failures = 0, error = '' RETURNING id`,
			connection, account, mailbox, user, teamID).Scan(&box); err != nil {
			return err
		}
		if !slices.Contains(freeMail, domain) {
			if err := w.exec(`INSERT INTO company_domain (domain) VALUES (?) ON CONFLICT DO NOTHING`, domain); err != nil {
				return err
			}
		}
		if mailbox == "support" {
			if team.Valid {
				if err := w.exec(`INSERT OR IGNORE INTO team_object (team_id, object_id) VALUES (?1, ?2), (?1, ?3)`, team.Int64, w.c.objects["case"].ID, w.c.objects["contact"].ID); err != nil {
					return err
				}
			}
			if err := e.Queue(w.ctx, w.tx, "fetch_mail", fmt.Sprint(box), e.Now()); err != nil {
				return err
			}
		} else {
			if err := e.Queue(w.ctx, w.tx, "sync_mail", fmt.Sprint(box), e.Now()); err != nil {
				return err
			}
			if err := e.Queue(w.ctx, w.tx, "sync_calendar", fmt.Sprint(box), e.Now()); err != nil {
				return err
			}
		}
		w.events = append(w.events, Event{"connection", 0})
		return w.audit("connection", "made", account, map[string]any{"system": kind, "mailbox": mailbox, "team_id": team})
	})
	if err != nil {
		return 0, err
	}
	return connection, e.load(ctx)
}

// whoIs is the address a connection's token belongs to.
func (e *Engine) whoIs(ctx context.Context, c *conn) (string, error) {
	var got struct {
		Email, Mail, UserPrincipalName string
	}
	address := "https://openidconnect.googleapis.com/v1/userinfo"
	if c.kind == "microsoft" {
		address = "https://graph.microsoft.com/v1.0/me?$select=mail,userPrincipalName"
	}
	if err := e.api(ctx, c, "GET", address, nil, &got); err != nil {
		return "", err
	}
	account := strings.ToLower(strings.TrimSpace(cmp.Or(got.Email, got.Mail, got.UserPrincipalName)))
	if !emailForm.MatchString(account) || len(account) > 320 {
		return "", refuse(400, "%s didn't say which address connected.", c.kind)
	}
	return account, nil
}

// revoke tells Google to forget a token. Microsoft has no call that forgets one token: its
// refresh token is dropped here, and removing the app's consent there forgets the rest.
func (e *Engine) revoke(ctx context.Context, c *conn) {
	if c.kind != "google" {
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://oauth2.googleapis.com/revoke", strings.NewReader(url.Values{"token": {cmp.Or(c.tok.Refresh, c.tok.Access)}}.Encode()))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if resp, err := e.provider("google").Do(req); err == nil {
		resp.Body.Close()
	}
}

// Disconnect forgets a connection's token, at the provider too where it can, and keeps what
// it brought in. For the person who connected it, or an Admin.
func (e *Engine) Disconnect(ctx context.Context, v *Viewer, id int64) error {
	if v == nil || v.ID == 0 {
		return refuse(403, "Sign in to disconnect a mailbox.")
	}
	var user sql.NullInt64
	if err := e.db.QueryRowContext(ctx, `SELECT user_id FROM connection WHERE id = ? AND state <> 'disconnected'`, id).Scan(&user); err != nil {
		return cmpErr(ignore(err, sql.ErrNoRows), refuse(404, "There's no such connection."))
	}
	if user.Int64 != v.ID && !v.Admin {
		return refuse(404, "There's no such connection.")
	}
	if c, err := e.conn(ctx, id); err == nil {
		e.revoke(ctx, c)
	}
	return e.write(ctx, v, func(w *work) error {
		var account string
		if err := w.tx.QueryRowContext(w.ctx, `UPDATE connection SET state = 'disconnected', token = NULL, disconnected_at = ?, error = '' WHERE id = ? RETURNING account`, w.now, id).Scan(&account); err != nil {
			return err
		}
		if err := w.exec(`UPDATE mailbox SET is_active = 0 WHERE connection_id = ?`, id); err != nil {
			return err
		}
		// Slack's and Zoom's secrets are the company's app's: disconnecting forgets them.
		if err := w.exec(`UPDATE integration SET secret = NULL, state = 'draft', tested_at = NULL, tested_as = NULL, updated_at = ? WHERE kind IN ('slack', 'zoom')
			AND id = (SELECT integration_id FROM connection WHERE id = ?)`, w.now, id); err != nil {
			return err
		}
		w.events = append(w.events, Event{"connection", 0})
		return w.audit("connection", "removed", account, map[string]any{})
	})
}
