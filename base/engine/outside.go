package engine

import (
	"bytes"
	"cmp"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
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
	"unicode/utf8"

	"github.com/llocal-app/crm/base/i18n"
)

type Webhook struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	URL       string   `json:"url"`
	Active    bool     `json:"is_active"`
	CreatedAt string   `json:"created_at"`
	UsedBy    int      `json:"used_by"`
	CalledAt  string   `json:"called_at,omitempty"`
	CallError string   `json:"call_error,omitempty"`
	Failing   string   `json:"failing_since,omitempty"`
	Paused    string   `json:"paused_at,omitempty"`
	Waiting   int      `json:"waiting"`
	Sends     []string `json:"sends"`
	Headers   []string `json:"headers"` // their names alone
}

var closed = func() []netip.Prefix {
	var out []netip.Prefix
	for _, p := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		"::/96", "::ffff:0:0:0/96", "100::/64", "64:ff9b::/96", "64:ff9b:1::/48", "2001::/32", "2001:db8::/32", "2002::/16", "fec0::/10"} {
		out = append(out, netip.MustParsePrefix(p))
	}
	return out
}()

func PublicAddress(ap netip.AddrPort) bool {
	a := ap.Addr().Unmap()
	if !a.IsGlobalUnicast() || a.IsPrivate() {
		return false
	}
	for _, p := range closed {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

var ErrPrivate = Refusing(400, i18n.T("call.not_public", "That address is not a public one, so it isn't called."))

type outward struct{ http.RoundTripper }

func (o outward) RoundTrip(r *http.Request) (*http.Response, error) {
	Outward(r.Context())
	return o.RoundTripper.RoundTrip(r)
}

// dialer reaches public addresses, and the servers that stand in for outside ones.
func (e *Engine) dialer(within time.Duration) *net.Dialer {
	return &net.Dialer{Timeout: within, Control: func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil || !e.Outside(netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port())) && !e.standsIn(address) {
			return ErrPrivate
		}
		return nil
	}}
}

func (e *Engine) client() *http.Client {
	dial := &net.Dialer{Timeout: 5 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil || !e.Outside(netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port())) {
			return ErrPrivate
		}
		return nil
	}}
	return &http.Client{
		Timeout:   10 * time.Second,
		Transport: outward{&http.Transport{Proxy: nil, DialContext: dial.DialContext, TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 10 * time.Second, MaxResponseHeaderBytes: 16 << 10, DisableKeepAlives: true}},
		// A signed delivery sent on to another host could be replayed to this one.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return Refusing(400, i18n.T("call.redirects", "It redirected more than three times."))
			}
			if req.URL.Host != via[0].URL.Host || via[0].URL.Scheme == "https" && req.URL.Scheme != "https" {
				return Refusing(400, i18n.T("call.redirected", "It redirected to {host}: give the address it ends at.", "host", req.URL.Hostname()))
			}
			return nil
		},
	}
}

func (e *Engine) address(ctx context.Context, raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Hostname() == "" || u.User != nil || len(raw) > 2000 {
		return nil, Refusing(400, i18n.T("call.address_form", "An address to call is a web address like https://hooks.example.com/crm, with no password in it."))
	}
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[u.Scheme]
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", u.Hostname())
	if err != nil || len(addrs) == 0 {
		return nil, Refusing(400, i18n.T("call.no_host", "No address answers to {host}.", "host", u.Hostname()))
	}
	for _, a := range addrs {
		ap, _ := netip.ParseAddrPort(net.JoinHostPort(a.Unmap().String(), port))
		if !e.Outside(ap) {
			return nil, ErrPrivate
		}
	}
	return u, nil
}

type called struct {
	URL     string       `json:"url"`
	Key     string       `json:"key"`
	Headers []CallHeader `json:"headers,omitempty"`
}

func (e *Engine) Webhooks(ctx context.Context, v *Viewer) ([]Webhook, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	out := []Webhook{}
	err := Each(ctx, e.db, `SELECT h.id, h.name, h.url, h.is_active, h.created_at, coalesce(h.failing_since, ''), coalesce(h.paused_at, ''),
		(SELECT count(*) FROM delivery WHERE webhook_id = h.id AND state IN ('waiting', 'held')),
		(SELECT json_group_array(o.name) FROM (SELECT DISTINCT o.name FROM flow f JOIN flow_version v ON v.id = f.version_id JOIN _object o ON o.id = f.object_id, json_tree(v.steps) s
			WHERE f.is_active = 1 AND v.trigger_kind = 'any_change' AND s.key = 'webhook' AND s.atom = h.id ORDER BY o.name) o), h.headers
		FROM webhook h WHERE h.kind = 'call' ORDER BY h.name COLLATE NOCASE`, nil, func(rows *sql.Rows) error {
		var h Webhook
		var sends, headers string
		if err := rows.Scan(&h.ID, &h.Name, &h.URL, &h.Active, &h.CreatedAt, &h.Failing, &h.Paused, &h.Waiting, &sends, &headers); err != nil {
			return err
		}
		err := CmpErr(json.Unmarshal([]byte(sends), &h.Sends), json.Unmarshal([]byte(headers), &h.Headers))
		out = append(out, h)
		return err
	})
	for i := range out {
		if err != nil {
			break
		}
		h := &out[i]
		err = e.db.QueryRowContext(ctx, `SELECT count(DISTINCT f.id) FROM flow f JOIN flow_version v ON v.flow_id = f.id
			AND (v.id = f.version_id OR v.number = (SELECT max(number) FROM flow_version WHERE flow_id = f.id)), json_tree(v.steps) s
			WHERE s.key = 'webhook' AND s.atom = ?`, h.ID).Scan(&h.UsedBy)
		if err != nil {
			break
		}
		err = Ignore(e.db.QueryRowContext(ctx, `SELECT coalesce(tried_at, created_at), error FROM delivery WHERE webhook_id = ? ORDER BY 1 DESC, id DESC LIMIT 1`, h.ID).
			Scan(&h.CalledAt, &h.CallError), sql.ErrNoRows)
	}
	return out, err
}

func (e *Engine) SaveWebhook(ctx context.Context, v *Viewer, name, raw string) (id int64, secret string, err error) {
	if err := OnlyAdmin(v); err != nil {
		return 0, "", err
	}
	if name = strings.TrimSpace(name); name == "" || len(name) > 120 {
		return 0, "", RefusingOn("name", i18n.T("call.name", "An address needs a name, of 120 characters at most."))
	}
	u, err := e.address(ctx, raw)
	if err != nil {
		return 0, "", &Error{Status: 400, Fields: []FieldError{WrongAs("url", err)}}
	}
	key := make([]byte, 32)
	rand.Read(key)
	secret = hex.EncodeToString(key)
	kept, _ := json.Marshal(called{URL: u.String(), Key: secret})
	sealed, err := e.Seal(kept, "webhook")
	if err != nil {
		return 0, "", err
	}
	err = e.Write(ctx, v, func(w *Work) error {
		res, err := w.Tx.ExecContext(w.Ctx, `INSERT INTO webhook (kind, name, url, secret, created_at, created_by) VALUES ('call', ?, ?, ?, ?, ?)`, name, u.Scheme+"://"+u.Host, sealed, w.Now, w.Me())
		if err != nil && strings.Contains(err.Error(), "UNIQUE") {
			return RefusingOn("name", i18n.T("call.name_taken", "Another address has this name."))
		} else if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		return w.Audit("webhook", "made", name, map[string]string{"host": u.Hostname()})
	})
	return id, secret, err
}

func (e *Engine) RemoveWebhook(ctx context.Context, v *Viewer, id int64) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	return e.Write(ctx, v, func(w *Work) error {
		var name string
		if err := w.Tx.QueryRowContext(w.Ctx, `UPDATE webhook SET is_active = 0, secret = x'', headers = '[]' WHERE id = ? AND is_active = 1 RETURNING name`, id).Scan(&name); err != nil {
			return CmpErr(Ignore(err, sql.ErrNoRows), Refusing(404, i18n.T("call.no_address", "There’s no such address.")))
		}
		return w.Audit("webhook", "removed", name, map[string]any{})
	})
}

type attempt struct {
	answer *answered
	name   string
	said   string
	status int
	ok     bool
	again  bool
	after  time.Duration
}

func (e *Engine) try(ctx context.Context, hook int64, ask asking, delivery string) (attempt, error) {
	var t attempt
	var sealed []byte
	var on bool
	if err := e.db.QueryRowContext(ctx, `SELECT name, secret, is_active FROM webhook WHERE id = ? AND kind = 'call'`, hook).Scan(&t.name, &sealed, &on); err == sql.ErrNoRows || err == nil && !on {
		t.said = i18n.T("call.removed", "The address it calls was removed from Setup.").String()
		return t, nil
	} else if err != nil {
		return t, err
	}
	to, err := e.opened(sealed)
	if err != nil {
		return t, err
	}
	stamp := fmt.Sprint(e.Now().Unix())
	mac := hmac.New(sha256.New, []byte(to.Key))
	mac.Write([]byte(stamp + "." + string(ask.body)))
	at, within := reaching(to.URL, ask.Path)
	if !within {
		t.said = i18n.T("call.beyond", "{path} leaves {name}’s own address.", "path", ask.Path, "name", t.name).String()
		return t, nil
	}
	req, err := http.NewRequestWithContext(ctx, cmp.Or(ask.Method, http.MethodPost), at, bytes.NewReader(ask.body))
	if err != nil {
		return t, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "llocal-"+e.App)
	for _, h := range to.Headers {
		req.Header.Set(h.Name, h.Value)
	}
	req.Header.Set(e.signedAs("Delivery"), delivery)
	req.Header.Set(e.signedAs("Timestamp"), stamp)
	req.Header.Set(e.signedAs("Signature"), "sha256="+hex.EncodeToString(mac.Sum(nil)))
	resp, err := e.client().Do(req)
	var refusal *Error
	switch {
	case errors.As(err, &refusal):
		t.said = t.name + ": " + refusal.Text
		return t, nil
	case err != nil:
		t.said, t.again = i18n.T("call.unreached", "{name} could not be reached, or did not answer within 10 seconds.", "name", t.name).String(), true
		return t, nil
	}
	answer, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	resp.Body.Close()
	answer = to.hushed(answer)
	t.status = resp.StatusCode
	t.answer = &answered{Status: t.status, Body: string(answer), size: len(answer), kind: map[bool]string{true: "text", false: "data"}[utf8.Valid(answer)]}
	if len(to.Headers) > 0 {
		t.answer.hushed = t.name
	}
	var read any
	if json.Unmarshal(answer, &read) == nil {
		t.answer.Body, t.answer.kind = read, "json"
	}
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode <= 299:
		t.ok, t.said = true, fmt.Sprintf("Called %s: it answered %d", t.name, resp.StatusCode)
	default:
		t.said = i18n.T("call.answered", "{name} answered {status}, not a success.", "name", t.name, "status", resp.StatusCode).String()
		t.again = resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests
		t.after = retryAfter(resp.Header.Get("Retry-After"), e.Now())
	}
	return t, nil
}

func reaching(address, path string) (string, bool) {
	if path == "" {
		return address, true
	}
	base, err := url.Parse(address)
	if err != nil || !strings.Contains("/?&", path[:1]) {
		return "", false
	}
	at, err := url.Parse(address + path)
	if err != nil {
		return "", false
	}
	clean := func(u *url.URL) string { return strings.TrimSuffix(u.JoinPath().Path, "/") }
	return at.String(), at.Scheme == base.Scheme && at.Host == base.Host && at.User.String() == base.User.String() && strings.HasPrefix(clean(at), clean(base))
}

func retryAfter(said string, now time.Time) time.Duration {
	if n, err := strconv.Atoi(strings.TrimSpace(said)); err == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	if at, err := http.ParseTime(said); err == nil && at.After(now) {
		return at.Sub(now)
	}
	return 0
}

func (e *Engine) SetKey(secret string) {
	if e.key = nil; len(secret) >= 32 {
		sum := sha256.Sum256([]byte(e.App + " seal\x00" + secret))
		e.key = sum[:]
	}
}

func (e *Engine) noKey() error {
	return Refusing(409, i18n.T("seal.no_key", "Secrets can't be kept until {key} is set. llocal sets it when it installs {app}; running it yourself, set it to a random value of 32 characters or more, such as what `openssl rand -hex 32` prints, and start {app} again.", "key", strings.ToUpper(e.App)+"_SEAL_KEY"))
}

func (e *Engine) Sealing() bool { return len(e.key) > 0 }

func (e *Engine) KeyFor(purpose string) ([]byte, error) {
	if len(e.key) == 0 {
		return nil, e.noKey()
	}
	mac := hmac.New(sha256.New, e.key)
	mac.Write([]byte(purpose))
	return mac.Sum(nil), nil
}

func (e *Engine) gcm() (cipher.AEAD, error) {
	if len(e.key) == 0 {
		return nil, e.noKey()
	}
	block, err := aes.NewCipher(e.key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func (e *Engine) Seal(plain []byte, bound string) ([]byte, error) {
	g, err := e.gcm()
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, g.NonceSize())
	rand.Read(nonce)
	return g.Seal(nonce, nonce, plain, []byte(bound)), nil
}

func (e *Engine) Unseal(sealed []byte, bound string) ([]byte, error) {
	g, err := e.gcm()
	if err != nil {
		return nil, err
	}
	if len(sealed) < g.NonceSize() {
		return nil, errors.New("a sealed secret is too short")
	}
	return g.Open(nil, sealed[:g.NonceSize()], sealed[g.NonceSize():], []byte(bound))
}
