package engine

import (
	"cmp"
	"context"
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
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

// Connections: a company's own app at Google or Microsoft, set up once by an Admin, and each
// authorisation under it: a person's mailbox and calendar, or a shared support mailbox. The
// sign-in is OAuth's code flow; its state is good once, for ten minutes, for the person who
// started it. Every call goes to the provider's own hosts and nowhere else, through the same
// guard on outside addresses a flow's calls take. docs/integrations/GOOGLE.md and docs/integrations/MICROSOFT.md say what the
// vendors' documents say each call is.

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
}

func (e *Engine) Apps(ctx context.Context, v *Viewer) ([]App, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	out := []App{}
	for _, s := range e.systems {
		if s.Notes == nil {
			continue
		}
		a := App{Kind: s.Kind, State: "draft", Name: e.appName(), Scopes: s.Scopes}
		if s.SignIn {
			a.Return = e.returnAddress()
		}
		for _, note := range s.Notes(s) {
			a.Notes = append(a.Notes, note.String())
		}
		var secret []byte
		var cert sql.NullString
		if err := e.db.QueryRowContext(ctx, `SELECT state, client_id, tenant, secret, public_key, tested_at, tested_as FROM integration WHERE kind = ?`, s.Kind).Scan(
			&a.State, &a.ClientID, &a.Tenant, &secret, &cert, &a.TestedAt, &a.TestedAs); err != nil && err != sql.ErrNoRows {
			return nil, err
		}
		a.HasSecret, a.Certificate = len(secret) > 0, cert.String
		out = append(out, a)
	}
	return out, nil
}

func (e *Engine) appName() string { return cmp.Or(e.Catalog().Company.Name, "Our") + " " + e.Title }

func (e *Engine) returnAddress() string {
	return strings.TrimSuffix(e.URL, "/") + "/api/connect/return"
}

// AppSpec is what an Admin gives back: Google's downloaded client file, or Microsoft's tenant
// and application ids.
type AppSpec struct {
	ClientFile string `json:"client_file"`
	Tenant     string `json:"tenant"`
	ClientID   string `json:"client_id"`
}

// SaveApp keeps the company's app at a provider. For Microsoft the first save makes the key
// pair whose certificate is uploaded there. For an Admin.
func (e *Engine) SaveApp(ctx context.Context, v *Viewer, kind string, a AppSpec) error {
	if err := OnlyAdmin(v); err != nil {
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
		bad := RefusingOn("client_file", i18n.T("connect.not_client_file", "That isn't a client file of a Web application from Google Cloud's console: download it again from the client's page and give that."))
		if len(a.ClientFile) > 64<<10 || json.Unmarshal([]byte(a.ClientFile), &file) != nil || file.Web == nil || file.Web.ClientID == "" || file.Web.ClientSecret == "" ||
			!strings.HasSuffix(file.Web.ClientID, ".apps.googleusercontent.com") || len(file.Web.ClientSecret) > 200 || len(file.Web.ClientID) > 200 {
			return bad
		}
		if !slices.Contains(file.Web.RedirectURIs, e.returnAddress()) {
			return RefusingOn("client_file", i18n.T("connect.no_return", "The client doesn't have this {name}'s return address: add {address} to its Authorized redirect URIs, save, and download the file again.", "name", e.Title, "address", e.returnAddress()))
		}
		sealed, err := e.Seal([]byte(file.Web.ClientSecret), "integration "+kind)
		if err != nil {
			return err
		}
		client, secret = file.Web.ClientID, sealed
		// The project it is in, kept only to link straight to the client's pages at Google.
		if googleProject.MatchString(file.Web.ProjectID) {
			tenant = file.Web.ProjectID
		}
	case "microsoft":
		id := regexpGUID.MatchString
		if a.Tenant = strings.TrimSpace(a.Tenant); !id(a.Tenant) {
			return RefusingOn("tenant", i18n.T("connect.tenant", "The directory (tenant) id is on the app registration's Overview, like 72f988bf-86f1-41af-91ab-2d7cd011db47."))
		}
		if a.ClientID = strings.TrimSpace(a.ClientID); !id(a.ClientID) {
			return RefusingOn("client_id", i18n.T("connect.client", "The application (client) id is on the app registration's Overview, like 72f988bf-86f1-41af-91ab-2d7cd011db47."))
		}
		client, tenant = a.ClientID, a.Tenant
		var had []byte
		if err := Ignore(e.db.QueryRowContext(ctx, `SELECT secret FROM integration WHERE kind = 'microsoft'`).Scan(&had), sql.ErrNoRows); err != nil {
			return err
		}
		if len(had) == 0 {
			key, pemCert, err := keyPair(cmp.Or(e.Catalog().Company.Name, e.Title)+" "+e.Title, e.Now())
			if err != nil {
				return err
			}
			if secret, err = e.Seal(key, "integration "+kind); err != nil {
				return err
			}
			cert = pemCert
		}
	default:
		return Refusing(404, i18n.T("connect.no_system", "There's no such system to connect."))
	}
	return e.Write(ctx, v, func(w *Work) error {
		if err := w.Exec(`INSERT INTO integration (kind, client_id, tenant, secret, public_key, state, created_by, created_at, updated_at) VALUES (?1, ?2, ?3, ?4, ?5, 'draft', ?6, ?7, ?7)
			ON CONFLICT (kind) DO UPDATE SET client_id = excluded.client_id, tenant = excluded.tenant, secret = coalesce(excluded.secret, secret),
			public_key = coalesce(excluded.public_key, public_key), state = 'draft', tested_at = NULL, tested_as = NULL, updated_at = excluded.updated_at`,
			kind, client, tenant, nullBytes(secret), cert, w.Me(), w.Now); err != nil {
			return err
		}
		w.Events = append(w.Events, Event{Object: "connection", ID: 0})
		return w.Audit("connection", "changed", kind+" app", map[string]string{"client_id": client, "tenant": tenant})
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
func keyPair(name string, now time.Time) ([]byte, string, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, "", err
	}
	serial, _ := rand.Int(rand.Reader, big.NewInt(1<<62))
	der, err := x509.CreateCertificate(rand.Reader, &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: name},
		NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(2, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature}, &x509.Certificate{SerialNumber: serial,
		Subject: pkix.Name{CommonName: name}}, &key.PublicKey, key)
	if err != nil {
		return nil, "", err
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	return private, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), err
}

// googleProject is a project id as Google Cloud makes them.
var googleProject = regexp.MustCompile(`^[a-z][a-z0-9-]{4,28}[a-z0-9]$`)

var regexpGUID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// The sign-in -------------------------------------------------------------------------------

// Connect starts a connection: the address to send the person's browser to. What it connects
// is the person's own mailbox and calendar, a support mailbox for a team (an Admin's), or the
// Admin's Test of the company's app.
func (e *Engine) Connect(ctx context.Context, v *Viewer, kind, mailbox string, team *int64) (string, error) {
	if v == nil || v.ID == 0 {
		return "", Refusing(403, i18n.T("connect.signed_in", "Only someone signed in connects a mailbox."))
	}
	if mailbox != "personal" {
		if err := OnlyAdmin(v); err != nil {
			return "", Refusing(403, i18n.T("connect.admins", "Only an Admin connects a support mailbox or tests the company's app."))
		}
	}
	if mailbox != "personal" && mailbox != "support" && mailbox != "test" {
		return "", Refusing(400, i18n.T("connect.which", "Connect a personal mailbox, a support mailbox or a test."))
	}
	if s := e.system(kind); s == nil || !s.SignIn {
		return "", Refusing(404, i18n.T("connect.no_system", "There's no such system to connect."))
	}
	a, err := e.app(ctx, kind)
	if err != nil {
		return "", err
	}
	if mailbox == "support" && team != nil {
		if err := e.Exists(ctx, e.db, `SELECT 1 FROM _group WHERE id = ? AND gone_at IS NULL`, *team); err != nil {
			return "", RefusingOn("team_id", i18n.T("connect.no_team", "There's no such team."))
		}
	}
	state := rand.Text() + rand.Text()
	sum := sha256.Sum256([]byte(state))
	verifier := ""
	q := url.Values{"client_id": {a.client}, "response_type": {"code"}, "redirect_uri": {e.returnAddress()}, "scope": {strings.Join(a.scopes, " ")}, "state": {state}}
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
		hex.EncodeToString(sum[:]), v.ID, kind, mailbox, team, verifier, e.Stamp()); err != nil {
		return "", err
	}
	return address + q.Encode(), nil
}

// ungranted are the permissions Google was asked for and not given, as its console names them:
// its token's scope lists what the person ticked.
func (a *app) ungranted(granted string) []string {
	if a.kind != "google" {
		return nil
	}
	var out []string
	for _, s := range a.scopes {
		if strings.HasPrefix(s, "https://") && !slices.Contains(strings.Fields(granted), s) {
			out = append(out, strings.TrimPrefix(s, "https://www.googleapis.com/auth/"))
		}
	}
	return out
}

// Connected finishes a connection the person started, with what the provider sent back: the
// state, good once, for ten minutes, for them alone; and the code, or the provider's refusal.
// It answers the connection made, 0 for a Test.
func (e *Engine) Connected(ctx context.Context, v *Viewer, state, code, refused string) (int64, error) {
	if v == nil || v.ID == 0 {
		return 0, Refusing(403, i18n.T("connect.sign_in", "Sign in to connect a mailbox."))
	}
	sum := sha256.Sum256([]byte(state))
	var id, user int64
	var kind, mailbox, verifier, created string
	var team sql.NullInt64
	hash := hex.EncodeToString(sum[:])
	err := e.db.QueryRowContext(ctx, `UPDATE connect_state SET used_at = ? WHERE state_hash = ? AND used_at IS NULL AND user_id = ? RETURNING id, user_id, kind, mailbox, team_id, verifier, created_at`,
		e.Stamp(), hash, v.ID).Scan(&id, &user, &kind, &mailbox, &team, &verifier, &created)
	if err == sql.ErrNoRows && e.Exists(ctx, e.db, `SELECT 1 FROM connect_state WHERE state_hash = ? AND user_id <> ?`, hash, v.ID) == nil {
		return 0, Refusing(403, i18n.T("connect.not_yours", "Someone else started this sign-in: only they can finish it."))
	}
	started, _ := time.Parse(Stamp, created)
	switch {
	case err == sql.ErrNoRows || len(state) > 200:
		return 0, Refusing(400, i18n.T("connect.not_started", "This sign-in isn't one {app} started, or it was finished already: start again from Connections."))
	case err != nil:
		return 0, err
	case e.Now().Sub(started) > 10*time.Minute:
		return 0, Refusing(400, i18n.T("connect.too_long", "This sign-in took more than ten minutes: start again from Connections."))
	case refused != "" || code == "":
		return 0, Refusing(400, i18n.T("connect.not_allowed", "The connection wasn't allowed at {system}: nothing was connected.", "system", e.system(kind).Name))
	}
	a, err := e.app(ctx, kind)
	if err != nil {
		return 0, err
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {Cut(code, 2000)}, "redirect_uri": {e.returnAddress()}}
	if verifier != "" {
		form.Set("code_verifier", verifier)
	}
	tok, err := e.exchange(ctx, a, form)
	if err != nil {
		return 0, err
	}
	c := &Conn{kind: kind, tok: tok, app: a}
	// Google asks for each permission with a box of its own: one left unticked is said, and nothing is kept.
	if missing := a.ungranted(tok.Scope); len(missing) > 0 {
		e.revoke(ctx, c)
		return 0, Refusing(400, i18n.T("connect.unticked", "Google wasn't given every permission {app} asks for ({missing}): on Google's screen tick Select all, then try again.", "missing", strings.Join(missing, ", ")))
	}
	account, err := e.whoIs(ctx, c)
	if err != nil {
		return 0, err
	}
	if mailbox == "test" {
		e.revoke(ctx, c)
		return 0, e.Write(ctx, v, func(w *Work) error {
			w.Events = append(w.Events, Event{Object: "connection", ID: 0})
			return w.Exec(`UPDATE integration SET state = 'ready', tested_at = ?, tested_as = ?, updated_at = ?1 WHERE kind = ?`, w.Now, account, kind)
		})
	}
	raw, _ := json.Marshal(tok)
	sealed, err := e.Seal(raw, (&Conn{kind: kind, account: account, user: sql.NullInt64{Int64: v.ID, Valid: true}}).bound())
	if err != nil {
		return 0, err
	}
	var expires any
	_, domain, _ := strings.Cut(account, "@")
	if kind == "google" && slices.Contains([]string{"gmail.com", "googlemail.com"}, domain) {
		expires = e.Now().AddDate(0, 0, 7).UTC().Format(Stamp)
	}
	var connection, box int64
	err = e.Write(ctx, v, func(w *Work) error {
		var owner sql.NullInt64
		var kindHad string
		err := w.Tx.QueryRowContext(w.Ctx, `SELECT m.user_id, m.kind FROM mailbox m JOIN connection n ON n.id = m.connection_id WHERE m.address = ? AND n.state <> 'disconnected'`, account).Scan(&owner, &kindHad)
		switch {
		case err == nil && (kindHad != mailbox || mailbox == "personal" && owner.Int64 != v.ID):
			return taken(account)
		case err != nil && err != sql.ErrNoRows:
			return err
		}
		if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO connection (integration_id, user_id, account, granted, token, expires_at, state, connected_at)
			VALUES ((SELECT id FROM integration WHERE kind = ?1), ?2, ?3, ?4, ?5, ?6, 'connected', ?7)
			ON CONFLICT (integration_id, account) WHERE state <> 'disconnected' DO UPDATE SET user_id = excluded.user_id, granted = excluded.granted, token = excluded.token,
			expires_at = excluded.expires_at, state = 'connected', error = '', connected_at = excluded.connected_at RETURNING id`,
			kind, v.ID, account, Cut(tok.Scope, 2000), sealed, expires, w.Now).Scan(&connection); err != nil {
			return err
		}
		var user any = v.ID
		var teamID any
		if mailbox == "support" {
			user, teamID = nil, team
		}
		if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO mailbox (connection_id, address, kind, user_id, team_id) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (address) DO UPDATE SET connection_id = excluded.connection_id, is_active = 1, failures = 0, error = '' RETURNING id`,
			connection, account, mailbox, user, teamID).Scan(&box); err != nil {
			return err
		}
		b := &Box{ID: box, Connection: connection, Address: account, System: kind, Kind: mailbox, User: sql.NullInt64{Int64: v.ID, Valid: mailbox != "support"}, Team: team}
		if err := w.boxJoined(b); err != nil {
			return err
		}
		w.Events = append(w.Events, Event{Object: "connection", ID: 0})
		return w.Audit("connection", "made", account, map[string]any{"system": kind, "mailbox": mailbox, "team_id": team})
	})
	if err != nil {
		return 0, err
	}
	return connection, e.Load(ctx)
}

// whoIs is the address a connection's token belongs to.
func (e *Engine) whoIs(ctx context.Context, c *Conn) (string, error) {
	var got struct {
		Email, Mail, UserPrincipalName string
	}
	address := "https://openidconnect.googleapis.com/v1/userinfo"
	if c.kind == "microsoft" {
		address = "https://graph.microsoft.com/v1.0/me?$select=mail,userPrincipalName"
	}
	if err := e.Call(ctx, c, "GET", address, nil, &got); err != nil {
		return "", err
	}
	account := strings.ToLower(strings.TrimSpace(cmp.Or(got.Email, got.Mail, got.UserPrincipalName)))
	if !EmailForm.MatchString(account) || len(account) > 320 {
		return "", Refusing(400, i18n.T("connect.no_address", "{system} didn't say which address connected.", "system", c.kind))
	}
	return account, nil
}

// revoke tells Google to forget a token. Microsoft has no call that forgets one token: its
// refresh token is dropped here, and removing the app's consent there forgets the rest.
func (e *Engine) revoke(ctx context.Context, c *Conn) {
	if c.kind != "google" {
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://oauth2.googleapis.com/revoke", strings.NewReader(url.Values{"token": {cmp.Or(c.tok.Refresh, c.tok.Access)}}.Encode()))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if resp, err := e.Provider("google").Do(req); err == nil {
		resp.Body.Close()
	}
}

// Disconnect forgets a connection's token, at the provider too where it can, and keeps what
// it brought in. For the person who connected it, or an Admin.
func (e *Engine) Disconnect(ctx context.Context, v *Viewer, id int64) error {
	if v == nil || v.ID == 0 {
		return Refusing(403, i18n.T("connect.sign_in_out", "Sign in to disconnect a mailbox."))
	}
	var user sql.NullInt64
	if err := e.db.QueryRowContext(ctx, `SELECT user_id FROM connection WHERE id = ? AND state <> 'disconnected'`, id).Scan(&user); err != nil {
		return CmpErr(Ignore(err, sql.ErrNoRows), Refusing(404, i18n.T("connect.none", "There's no such connection.")))
	}
	if user.Int64 != v.ID && !v.Admin {
		return Refusing(404, i18n.T("connect.none", "There's no such connection."))
	}
	if c, err := e.Conn(ctx, id); err == nil {
		e.revoke(ctx, c)
	}
	return e.Write(ctx, v, func(w *Work) error {
		var account string
		if err := w.Tx.QueryRowContext(w.Ctx, `UPDATE connection SET state = 'disconnected', token = NULL, disconnected_at = ?, error = '' WHERE id = ? RETURNING account`, w.Now, id).Scan(&account); err != nil {
			return err
		}
		if err := w.Exec(`UPDATE mailbox SET is_active = 0 WHERE connection_id = ?`, id); err != nil {
			return err
		}
		// Where no one signs in, the secret is the company's app's: disconnecting forgets it.
		if err := w.Exec(`UPDATE integration SET secret = NULL, state = 'draft', tested_at = NULL, tested_as = NULL, updated_at = ? WHERE kind IN (`+e.kindsOf(func(s *System) bool { return s.Notes != nil && !s.SignIn })+`)
			AND id = (SELECT integration_id FROM connection WHERE id = ?)`, w.Now, id); err != nil {
			return err
		}
		w.Events = append(w.Events, Event{Object: "connection", ID: 0})
		return w.Audit("connection", "removed", account, map[string]any{})
	})
}

func taken(address string) error {
	return Refusing(409, i18n.T("connect.taken", "{address} is connected already, by someone else or as another kind of mailbox.", "address", address))
}

// Connection is one authorisation, with its mailboxes and its failed slices.
type Connection struct {
	ID           int64           `json:"id"`
	System       string          `json:"system"`
	Account      string          `json:"account"`
	User         *int64          `json:"user_id"`
	UserName     *string         `json:"user_id.name"`
	Granted      []string        `json:"granted"`
	State        string          `json:"state"` // connected, failing, reconnect, disconnected
	Error        string          `json:"error"`
	ConnectedAt  string          `json:"connected_at"`
	ExpiresAt    *string         `json:"expires_at"` // Google's Testing mode: connect again by then
	Disconnected *string         `json:"disconnected_at"`
	Mailboxes    []MailboxStatus `json:"mailboxes"`
	Failures     []SliceFailure  `json:"failures"`
}

// MailboxStatus is where a mailbox's sync got to.
type MailboxStatus struct {
	ID         int64   `json:"id"`
	Address    string  `json:"address"`
	Kind       string  `json:"kind"` // personal, support
	Team       *int64  `json:"team_id"`
	Active     bool    `json:"is_active"`
	SyncedAt   *string `json:"synced_at"`
	FilledBack *string `json:"filled_back_to_at"` // the first sync has read back to here
	FillBackTo *string `json:"fill_back_to_at"`   // and stops here
	Error      string  `json:"error"`
}

// SliceFailure is a slice of a sync that failed, and when it is tried again (never: it waits
// for Retry).
type SliceFailure struct {
	ID       int64   `json:"id"`
	Mailbox  *int64  `json:"mailbox_id"`
	Stream   string  `json:"stream"`
	From     string  `json:"slice_from"`
	To       string  `json:"slice_to"`
	Error    string  `json:"error"`
	Tries    int     `json:"tries"`
	FailedAt string  `json:"failed_at"`
	RetryAt  *string `json:"retry_at"`
}

func (e *Engine) Connections(ctx context.Context, v *Viewer) ([]Connection, error) {
	if v == nil || v.ID == 0 {
		return nil, Refusing(403, i18n.T("connect.sign_in_see", "Sign in to see your connections."))
	}
	out := []Connection{}
	if err := Each(ctx, e.db, `SELECT n.id, g.kind, n.account, n.user_id, u.name, n.granted, n.state, n.error, n.connected_at, n.expires_at, n.disconnected_at FROM connection n
		JOIN integration g ON g.id = n.integration_id LEFT JOIN _user u ON u.id = n.user_id WHERE g.kind IN (`+e.kindsOf(func(*System) bool { return true })+`) AND (n.user_id = ? OR ?)
		ORDER BY n.state = 'disconnected', n.connected_at DESC, n.id DESC LIMIT 500`, []any{v.ID, v.Admin}, func(rows *sql.Rows) error {
		c := Connection{Mailboxes: []MailboxStatus{}, Failures: []SliceFailure{}}
		var granted string
		err := rows.Scan(&c.ID, &c.System, &c.Account, &c.User, &c.UserName, &granted, &c.State, &c.Error, &c.ConnectedAt, &c.ExpiresAt, &c.Disconnected)
		c.Granted = append([]string{}, strings.Fields(granted)...)
		out = append(out, c)
		return err
	}); err != nil {
		return nil, err
	}
	for i := range out {
		c := &out[i]
		if err := Each(ctx, e.db, `SELECT id, address, kind, team_id, is_active, synced_at, filled_back_to_at, fill_back_to_at, error FROM mailbox WHERE connection_id = ? ORDER BY address`,
			[]any{c.ID}, func(rows *sql.Rows) error {
				var m MailboxStatus
				err := rows.Scan(&m.ID, &m.Address, &m.Kind, &m.Team, &m.Active, &m.SyncedAt, &m.FilledBack, &m.FillBackTo, &m.Error)
				c.Mailboxes = append(c.Mailboxes, m)
				return err
			}); err != nil {
			return nil, err
		}
		if err := Each(ctx, e.db, `SELECT id, mailbox_id, stream, slice_from, slice_to, error, tries, failed_at, retry_at FROM sync_failure WHERE connection_id = ? ORDER BY failed_at DESC LIMIT 50`,
			[]any{c.ID}, func(rows *sql.Rows) error {
				var f SliceFailure
				err := rows.Scan(&f.ID, &f.Mailbox, &f.Stream, &f.From, &f.To, &f.Error, &f.Tries, &f.FailedAt, &f.RetryAt)
				c.Failures = append(c.Failures, f)
				return err
			}); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (e *Engine) ReadySystems(ctx context.Context) ([]string, error) {
	out := []string{}
	err := Each(ctx, e.db, `SELECT kind FROM integration WHERE kind IN (`+e.kindsOf(func(s *System) bool { return s.SignIn })+`) AND state = 'ready' ORDER BY kind`, nil, func(rows *sql.Rows) error {
		var kind string
		err := rows.Scan(&kind)
		out = append(out, kind)
		return err
	})
	return out, err
}

func (e *Engine) HasMailbox(ctx context.Context) (has bool, err error) {
	err = e.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM mailbox)`).Scan(&has)
	return has, err
}
