package engine

import (
	"bytes"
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

	"github.com/llocal-app/crm/base/i18n"
)

// Addresses outside that a flow calls with JSON, each signed with a secret shown once to the
// Admin who made it and kept sealed. Only public addresses are called: every connection is
// checked as it is made, after the name is resolved, so a name that resolves to a private
// address, a redirect to one and every way of writing one are refused alike.

// Webhook is an address a flow may call. Its secret is never given out after it is made, nor
// its whole address: only where it goes.
type Webhook struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	URL       string `json:"url"` // its scheme and host
	Active    bool   `json:"is_active"`
	CreatedAt string `json:"created_at"`
	UsedBy    int    `json:"used_by"`              // the flows whose running or newest version calls it
	CalledAt  string `json:"called_at,omitempty"`  // when a run last called it
	CallError string `json:"call_error,omitempty"` // why that call failed; empty when it worked
	// Failing is since when its calls have failed with no success between; Paused, when a
	// day of that paused it; Waiting, how many calls wait to be tried again or are held.
	Failing string `json:"failing_since,omitempty"`
	Paused  string `json:"paused_at,omitempty"`
	Waiting int    `json:"waiting"`
	// Sends are the objects every change of whose records a flow switched on sends it.
	Sends []string `json:"sends"`
}

// closed are the ranges no call goes to, beyond what netip itself knows is not public.
var closed = func() []netip.Prefix {
	var out []netip.Prefix
	for _, p := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		"::/96", "::ffff:0:0:0/96", "100::/64", "64:ff9b::/96", "64:ff9b:1::/48", "2001::/32", "2001:db8::/32", "2002::/16", "fec0::/10"} {
		out = append(out, netip.MustParsePrefix(p))
	}
	return out
}()

// public says an address is one a flow may call.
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

var ErrPrivate = Refuse(400, "That address is not a public one, so it isn't called.")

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
		Transport: &http.Transport{Proxy: nil, DialContext: dial.DialContext, TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 10 * time.Second, MaxResponseHeaderBytes: 16 << 10, DisableKeepAlives: true},
		// A signed delivery never goes to another host: there it could be replayed to this one.
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return Refuse(400, "It redirected more than three times.")
			}
			if req.URL.Host != via[0].URL.Host {
				return Refuse(400, "It redirected to %s: give the address it ends at.", req.URL.Hostname())
			}
			return nil
		},
	}
}

// address checks an address an Admin gives: http or https, a name or an address that is
// public, and no password in it.
func (e *Engine) address(ctx context.Context, raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Hostname() == "" || u.User != nil || len(raw) > 2000 {
		return nil, Refuse(400, "An address to call is a web address like https://hooks.example.com/crm, with no password in it.")
	}
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[u.Scheme]
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", u.Hostname())
	if err != nil || len(addrs) == 0 {
		return nil, Refuse(400, "No address answers to %s.", u.Hostname())
	}
	for _, a := range addrs {
		ap, _ := netip.ParseAddrPort(net.JoinHostPort(a.Unmap().String(), port))
		if !e.Outside(ap) {
			return nil, ErrPrivate
		}
	}
	return u, nil
}

// called is what an address to call keeps sealed: the whole address, which may itself be a
// secret (many services' hook addresses are), and the key its requests are signed with.
type called struct {
	URL string `json:"url"`
	Key string `json:"key"`
}

// Webhooks are the addresses flows may call, without their secrets. For an Admin.
func (e *Engine) Webhooks(ctx context.Context, v *Viewer) ([]Webhook, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	out := []Webhook{}
	err := Each(ctx, e.db, `SELECT h.id, h.name, h.url, h.is_active, h.created_at, coalesce(h.failing_since, ''), coalesce(h.paused_at, ''),
		(SELECT count(*) FROM delivery WHERE webhook_id = h.id AND state IN ('waiting', 'held')),
		(SELECT json_group_array(o.name) FROM (SELECT DISTINCT o.name FROM flow f JOIN flow_version v ON v.id = f.version_id JOIN _object o ON o.id = f.object_id, json_each(v.steps) s
			WHERE f.is_active = 1 AND v.trigger_kind = 'any_change' AND s.value->>'do' = 'call' AND s.value->>'webhook' = h.id ORDER BY o.name) o)
		FROM webhook h WHERE h.kind = 'call' ORDER BY h.name COLLATE NOCASE`, nil, func(rows *sql.Rows) error {
		var h Webhook
		var sends string
		if err := rows.Scan(&h.ID, &h.Name, &h.URL, &h.Active, &h.CreatedAt, &h.Failing, &h.Paused, &h.Waiting, &sends); err != nil {
			return err
		}
		out = append(out, h)
		return json.Unmarshal([]byte(sends), &out[len(out)-1].Sends)
	})
	for i := range out {
		if err != nil {
			break
		}
		h := &out[i]
		err = e.db.QueryRowContext(ctx, `SELECT count(DISTINCT f.id) FROM flow f JOIN flow_version v ON v.flow_id = f.id
			AND (v.id = f.version_id OR v.number = (SELECT max(number) FROM flow_version WHERE flow_id = f.id)), json_each(v.steps) s
			WHERE s.value->>'do' = 'call' AND s.value->>'webhook' = ?`, h.ID).Scan(&h.UsedBy)
		if err != nil {
			break
		}
		err = Ignore(e.db.QueryRowContext(ctx, `SELECT d.value->>'at', coalesce(d.value->>'error', '') FROM flow_run r JOIN flow_version v ON v.id = r.flow_version_id,
			json_each(r.steps_done) d, json_each(v.steps) s WHERE s.key = d.value->>'step' AND s.value->>'do' = 'call' AND s.value->>'webhook' = ?
			ORDER BY d.value->>'at' DESC LIMIT 1`, h.ID).Scan(&h.CalledAt, &h.CallError), sql.ErrNoRows)
	}
	return out, err
}

// SaveWebhook keeps an address flows may call, and answers its secret: shown this once and
// never again. For an Admin.
func (e *Engine) SaveWebhook(ctx context.Context, v *Viewer, name, raw string) (id int64, secret string, err error) {
	if err := OnlyAdmin(v); err != nil {
		return 0, "", err
	}
	if name = strings.TrimSpace(name); name == "" || len(name) > 120 {
		return 0, "", &Error{Status: 400, Fields: []FieldError{{"name", "An address needs a name, of 120 characters at most."}}}
	}
	u, err := e.address(ctx, raw)
	if err != nil {
		return 0, "", &Error{Status: 400, Fields: []FieldError{{"url", err.Error()}}}
	}
	key := make([]byte, 32)
	rand.Read(key)
	secret = hex.EncodeToString(key)
	kept, _ := json.Marshal(called{u.String(), secret})
	sealed, err := e.Seal(kept, "webhook")
	if err != nil {
		return 0, "", err
	}
	err = e.Write(ctx, v, func(w *Work) error {
		res, err := w.Tx.ExecContext(w.Ctx, `INSERT INTO webhook (kind, name, url, secret, created_at, created_by) VALUES ('call', ?, ?, ?, ?, ?)`, name, u.Scheme+"://"+u.Host, sealed, w.Now, w.Me())
		if err != nil && strings.Contains(err.Error(), "UNIQUE") {
			return &Error{Status: 400, Fields: []FieldError{{"name", "Another address has this name."}}}
		} else if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		return w.Audit("webhook", "made", name, map[string]string{"host": u.Hostname()})
	})
	return id, secret, err
}

// RemoveWebhook stops an address being called; a flow's step that names it then fails with
// a sentence. For an Admin.
func (e *Engine) RemoveWebhook(ctx context.Context, v *Viewer, id int64) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	return e.Write(ctx, v, func(w *Work) error {
		var name string
		if err := w.Tx.QueryRowContext(w.Ctx, `UPDATE webhook SET is_active = 0, secret = x'' WHERE id = ? AND is_active = 1 RETURNING name`, id).Scan(&name); err != nil {
			return CmpErr(Ignore(err, sql.ErrNoRows), Refuse(404, "There's no such address."))
		}
		return w.Audit("webhook", "removed", name, map[string]any{})
	})
}

// attempt is one try of a call: what it did or why it failed, the answer's status (0 when none
// came), and whether trying again may work and how long the far end asked to be left first.
type attempt struct {
	name   string
	said   string
	status int
	ok     bool
	again  bool
	after  time.Duration
}

// try sends JSON to an address once, signed: X-CRM-Signature is sha256= and the hex of
// HMAC-SHA256, keyed with the secret, of X-CRM-Timestamp, a dot and the body. X-CRM-Delivery
// is the same on every try of one delivery, so the far end can tell a repeat. A timeout, a
// refusal to connect, a 5xx and a 429 may work later; any other answer, a redirect elsewhere
// and an address no longer public will not.
func (e *Engine) try(ctx context.Context, hook int64, body []byte, delivery string) (attempt, error) {
	var t attempt
	var sealed []byte
	var on bool
	if err := e.db.QueryRowContext(ctx, `SELECT name, secret, is_active FROM webhook WHERE id = ? AND kind = 'call'`, hook).Scan(&t.name, &sealed, &on); err == sql.ErrNoRows || err == nil && !on {
		t.said = i18n.T("call.removed", "The address it calls was removed from Setup.").String()
		return t, nil
	} else if err != nil {
		return t, err
	}
	plain, err := e.Unseal(sealed, "webhook")
	if err != nil {
		return t, err
	}
	var to called
	if err := json.Unmarshal(plain, &to); err != nil {
		return t, err
	}
	stamp := fmt.Sprint(e.Now().Unix())
	mac := hmac.New(sha256.New, []byte(to.Key))
	mac.Write([]byte(stamp + "." + string(body)))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, to.URL, bytes.NewReader(body))
	if err != nil {
		return t, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "llocal-crm")
	req.Header.Set("X-CRM-Delivery", delivery)
	req.Header.Set("X-CRM-Timestamp", stamp)
	req.Header.Set("X-CRM-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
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
	io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	resp.Body.Close()
	t.status = resp.StatusCode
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

// retryAfter is how long an answer's Retry-After asks to be left: seconds, or a date.
func retryAfter(said string, now time.Time) time.Duration {
	if n, err := strconv.Atoi(strings.TrimSpace(said)); err == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	if at, err := http.ParseTime(said); err == nil && at.After(now) {
		return at.Sub(now)
	}
	return 0
}

// SetKey takes the secret stored secrets are sealed with, CRM_SEAL_KEY, read once at start:
// llocal makes it when it installs the CRM, and someone running it themselves sets it. It is
// never in the data folder, so a copy of the data carries no key beside what it protects.
// Empty or shorter than 32 characters (a checker's placeholder, a guessable word), it is no
// key: the CRM runs and whatever must seal a secret refuses with a sentence saying so.
func (e *Engine) SetKey(secret string) {
	if e.key = nil; len(secret) >= 32 {
		sum := sha256.Sum256([]byte("crm seal\x00" + secret))
		e.key = sum[:]
	}
}

// errNoKey is what anything that must seal a secret answers while no key is set.
var errNoKey = Refuse(409, "Secrets can't be kept until CRM_SEAL_KEY is set. llocal sets it when it installs the CRM; running it yourself, set it to a random value of 32 characters or more, such as what `openssl rand -hex 32` prints, and start the CRM again.")

// Sealing says whether secrets can be kept: CRM_SEAL_KEY is set.
func (e *Engine) Sealing() bool { return len(e.key) > 0 }

// KeyFor is a key for one purpose, worked out from the one secrets are sealed with.
func (e *Engine) KeyFor(purpose string) ([]byte, error) {
	if len(e.key) == 0 {
		return nil, errNoKey
	}
	mac := hmac.New(sha256.New, e.key)
	mac.Write([]byte(purpose))
	return mac.Sum(nil), nil
}

func (e *Engine) gcm() (cipher.AEAD, error) {
	if len(e.key) == 0 {
		return nil, errNoKey
	}
	block, err := aes.NewCipher(e.key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// seal seals a secret for one place: bound names what it is and, where it is someone's, whose.
// It opens only for the same words, so a sealed value moved to another row or column of the
// file is refused there rather than used, or shown, as what that place holds.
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
