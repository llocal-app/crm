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
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

// ErrGone is a position the provider no longer knows: start again from now.
var ErrGone = errors.New("the position is too old")

// ErrReconnect is a token the provider no longer honours: the person connects again.
var ErrReconnect = Refusing(409, i18n.T("connect.again", "Google or Microsoft no longer accepts this connection: connect it again."))

// app is a provider's app as the engine calls it, its secret unsealed.
type app struct {
	kind, client, tenant string
	scopes               []string
	secret               []byte // Google: the client secret; Microsoft: the PKCS #8 private key
	cert                 string
}

func (e *Engine) app(ctx context.Context, kind string) (*app, error) {
	a := &app{kind: kind, scopes: e.system(kind).Scopes}
	var sealed []byte
	var cert sql.NullString
	err := e.db.QueryRowContext(ctx, `SELECT client_id, tenant, secret, public_key FROM integration WHERE kind = ? AND client_id <> ''`, kind).Scan(&a.client, &a.tenant, &sealed, &cert)
	if err == sql.ErrNoRows || err == nil && len(sealed) == 0 {
		return nil, Refusing(409, i18n.T("connect.no_app", "An Admin sets up the company's {system} app in Setup's Connections first.", "system", e.system(kind).Name))
	} else if err != nil {
		return nil, err
	}
	a.cert = cert.String
	a.secret, err = e.Unseal(sealed, "integration "+kind)
	return a, err
}

// The provider's client --------------------------------------------------------------------

// guarded is a transport that sends a provider's calls only to its own hosts, and only to
// public addresses. Hosts the tests replace (Engine.Hosts) are reached at their stand-ins.
type guarded struct {
	e     *Engine
	kind  string
	inner http.RoundTripper
}

func (g guarded) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "https" || !g.e.OwnHost(g.kind, r.URL.Hostname()) || r.URL.Port() != "" && r.URL.Port() != "443" {
		return nil, fmt.Errorf("%s is not one of %s's own addresses", r.URL.Host, g.kind)
	}
	if fake, ok := g.e.Hosts[r.URL.Hostname()]; ok {
		to, _ := url.Parse(fake)
		r = r.Clone(r.Context())
		r.URL.Scheme, r.URL.Host, r.Host = to.Scheme, to.Host, to.Host
	}
	return g.inner.RoundTrip(r)
}

func (e *Engine) Provider(kind string) *http.Client {
	stand := map[string]bool{}
	for _, fake := range e.Hosts {
		if u, err := url.Parse(fake); err == nil {
			stand[u.Host] = true
		}
	}
	dial := &net.Dialer{Timeout: 5 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil || !PublicAddress(netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port())) && !stand[address] {
			return ErrPrivate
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

// AnswerMost is the most of a provider's JSON answer read: a page of messages with their text.
const AnswerMost = 8 << 20

// Grant is what a connection holds, sealed.
type Grant struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Expiry  int64  `json:"expiry"`
	Scope   string `json:"scope"`
	IDToken string `json:"id_token,omitempty"`
}

// conn is a connection as the engine calls through it.
type Conn struct {
	id      int64
	kind    string
	account string
	user    sql.NullInt64
	tok     Grant
	app     *app
}

// bound is what a connection's token is sealed for: its system, its account and its person, so
// that one person's token moved to another's connection is refused there.
func (c *Conn) bound() string {
	return fmt.Sprintf("connection %s %s %d", c.kind, c.account, c.user.Int64)
}

func (e *Engine) Conn(ctx context.Context, id int64) (*Conn, error) {
	c := &Conn{id: id}
	var sealed []byte
	var state string
	if err := e.db.QueryRowContext(ctx, `SELECT g.kind, n.account, n.user_id, n.token, n.state FROM connection n JOIN integration g ON g.id = n.integration_id WHERE n.id = ?`, id).Scan(
		&c.kind, &c.account, &c.user, &sealed, &state); err != nil {
		return nil, err
	}
	if state == "disconnected" || state == "reconnect" || len(sealed) == 0 {
		return nil, ErrReconnect
	}
	plain, err := e.Unseal(sealed, c.bound())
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
	form.Set("scope", strings.Join(a.scopes, " "))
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
func (e *Engine) exchange(ctx context.Context, a *app, form url.Values) (Grant, error) {
	var t Grant
	if err := a.credentials(form, e.Now()); err != nil {
		return t, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.tokenURL(), strings.NewReader(form.Encode()))
	if err != nil {
		return t, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := e.Provider(a.kind).Do(req)
	if err != nil {
		return t, unreached(e.system(a.kind).Name)
	}
	defer resp.Body.Close()
	var got struct {
		Grant
		ExpiresIn int64  `json:"expires_in"`
		Error     string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&got); err != nil {
		return t, said(i18n.T("connect.no_token", "{system} answered without a token.", "system", e.system(a.kind).Name))
	}
	if got.Error == "invalid_grant" {
		return t, ErrReconnect
	}
	if resp.StatusCode != 200 || got.Access == "" {
		return t, said(i18n.T("connect.refused", "{system} refused the connection: {why}.", "system", e.system(a.kind).Name, "why", oauthWords(cmp.Or(got.Error, resp.Status))))
	}
	got.Grant.Expiry = e.Now().Add(time.Duration(got.ExpiresIn) * time.Second).Unix()
	return got.Grant, nil
}

// fresh is an access token good for a minute more, refreshed and kept when it isn't.
func (e *Engine) fresh(ctx context.Context, c *Conn) (string, error) {
	if c.tok.Access != "" && e.Now().Add(time.Minute).Unix() < c.tok.Expiry {
		return c.tok.Access, nil
	}
	got, err := e.exchange(ctx, c.app, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {c.tok.Refresh}})
	if err == ErrReconnect {
		_, uerr := e.db.ExecContext(ctx, `UPDATE connection SET state = 'reconnect', error = ? WHERE id = ?`, ErrReconnect.Text, c.id)
		e.Changed(Event{Object: "connection", ID: 0})
		return "", CmpErr(uerr, err)
	} else if err != nil {
		return "", err
	}
	got.Refresh = cmp.Or(got.Refresh, c.tok.Refresh)
	c.tok = got
	raw, _ := json.Marshal(got)
	sealed, err := e.Seal(raw, c.bound())
	if err != nil {
		return "", err
	}
	_, err = e.db.ExecContext(ctx, `UPDATE connection SET token = ? WHERE id = ?`, sealed, c.id)
	return got.Access, err
}

// api is one call to a provider's API as a connection: JSON in, JSON out. A 401 refreshes
// the token once; a provider asking to wait is a rateLimited; a position it no longer knows
// is ErrGone; anything else that is not a success is an error in a sentence.
func (e *Engine) Call(ctx context.Context, c *Conn, method, address string, in, out any, header ...string) error {
	resp, err := e.send(ctx, c, method, address, in, header...)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if out == nil || resp.StatusCode == 204 || resp.StatusCode == 202 {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, AnswerMost)).Decode(out); err != nil {
		return said(i18n.T("connect.unread", "{system}'s answer couldn't be read.", "system", e.system(c.kind).Name))
	}
	return nil
}

// send makes a call and answers its response when it is a success, the body for its caller
// to read and close.
func (e *Engine) send(ctx context.Context, c *Conn, method, address string, in any, header ...string) (*http.Response, error) {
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
		resp, err := e.Provider(c.kind).Do(req)
		if err != nil {
			return nil, unreached(e.system(c.kind).Name)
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
			return nil, ErrReconnect
		case resp.StatusCode == 429 || resp.StatusCode == 403 && strings.Contains(reason, "ateLimitExceeded"):
			wait, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
			return nil, &RateLimited{After: time.Duration(max(wait, 30)) * time.Second}
		case resp.StatusCode == 404, resp.StatusCode == 410:
			return nil, ErrGone
		}
		var said struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		json.Unmarshal(raw, &said)
		return nil, ProviderSaid(e.system(c.kind).Name, resp.StatusCode, cmp.Or(said.Error.Message, http.StatusText(resp.StatusCode)))
	}
}

func said(m i18n.Msg) error { return errors.New(m.String()) }

func unreached(name string) error {
	return said(i18n.T("connect.unreached", "{system} couldn't be reached.", "system", name))
}

// ProviderSaid is a provider's refusal as a person reads it: whose side it failed on, in the
// provider's own words, so a person knows whether trying again can help.
func ProviderSaid(name string, status int, words string) error {
	words = strings.TrimSuffix(Cut(PlainWords(words), 200), ".")
	if status >= 500 {
		return said(i18n.T("connect.its_side", "{system} had a problem on its side: {why}.", "system", name, "why", words))
	}
	return said(i18n.T("connect.it_refused", "{system} refused it: {why}.", "system", name, "why", words))
}

var oauthRefusals = map[string]i18n.Msg{
	"invalid_client":      i18n.T("connect.client_gone", "the company's app there was deleted, or its secret changed: an Admin sets it up again in Connections"),
	"unauthorized_client": i18n.T("connect.client_barred", "the company's app there may not do this: an Admin checks it in Connections"),
	"invalid_scope":       i18n.T("connect.scope_missing", "a permission {app} asks for isn't one the app has"),
}

func oauthWords(code string) string {
	if m, ok := oauthRefusals[code]; ok {
		return m.String()
	}
	return Cut(PlainWords(code), 100)
}
