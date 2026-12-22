package engine

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/llocal-app/crm/base/bundle"
)

// Pulling from another system: the CRM fetches a company's data from Salesforce, HubSpot or
// Zendesk itself, with credentials an Admin pastes, and writes the same staging rows a bundle
// does, so the mapping, trial, load, check and Undo are the import's own. Each object is pulled
// a page at a time by the job import_pull, keeping where it got to in import_pull, so a pull
// that is cut off carries on at the page it was on. docs/MOVING.md says what each system allows.

// Credentials are what an Admin pastes: sealed as one, used only to call the system they are
// for, never given out, and removed when the import is marked finished.
type Credentials struct {
	Address  string `json:"address,omitempty"`   // Salesforce: the org's My Domain address; Zendesk: its subdomain
	ClientID string `json:"client_id,omitempty"` // Salesforce's consumer key; a Zendesk OAuth client's identifier
	Secret   string `json:"secret,omitempty"`    // and its secret
	Email    string `json:"email,omitempty"`     // Zendesk: the admin an API token made before they were retired belongs to
	Token    string `json:"token,omitempty"`     // HubSpot: a service key or a legacy app's token; Zendesk: an API token
}

// PullStep is how far one object's pull has come: fetched of what the system said it had.
type PullStep struct {
	Object string `json:"object"`
	Label  string `json:"label,omitempty"` // what the system calls them, in words ("Organizations")
	To     string `json:"to,omitempty"`    // what they become here

	Fetched int64  `json:"fetched"`
	Total   *int64 `json:"total"`
	Done    bool   `json:"is_done"`
}

// vendor is a system the CRM pulls from.
type vendor interface {
	// base is the address calls go to, from what was pasted.
	base(c Credentials) (string, error)
	// authorise sets what a call carries to be let in, asking the system for a token when it must.
	authorise(ctx context.Context, p *pull, req *http.Request) error
	// who checks the credentials and answers which account of the system they open, and its name.
	who(ctx context.Context, p *pull) (account, name string, err error)
	// describe fills the manifest and says the steps: each object to pull and how many it has.
	describe(ctx context.Context, p *pull) error
	// page pulls one page of a step from where it got to.
	page(ctx context.Context, p *pull, step string, at string) (lines []bundle.Line, next string, done bool, err error)
}

var vendors = map[string]vendor{"salesforce": salesforce{}, "hubspot": hubspot{}, "zendesk": zendesk{}}

// vendorNames are the systems as people name them.
var vendorNames = map[string]string{"salesforce": "Salesforce", "hubspot": "HubSpot", "zendesk": "Zendesk"}

var zendeskHost = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}\.zendesk\.com$`)

// vendorHost says a host is the system's own: the only hosts a pull calls.
func vendorHost(name, host string) bool {
	switch name {
	case "salesforce":
		return strings.HasSuffix(host, ".my.salesforce.com") && !strings.ContainsAny(host, ":/@")
	case "hubspot":
		return host == "api.hubapi.com"
	case "zendesk":
		return zendeskHost.MatchString(host)
	case "hubspot-files":
		return slices.ContainsFunc([]string{".hubspotusercontent-na1.net", ".hubspotusercontent-eu1.net", ".hubspotusercontent.com", ".hubspotusercontent00.net"}, func(s string) bool { return strings.HasSuffix(host, s) })
	case "zendesk-files":
		return zendeskHost.MatchString(host) || strings.HasSuffix(host, ".zdusercontent.com") && !strings.ContainsAny(host, ":/@")
	}
	return false
}

// fileMost is the largest file a pull fetches: a larger one is listed on the check, not moved.
const fileMost = 25 << 20

// errLarge is a file over what the CRM keeps.
var errLarge = errors.New("over the most a file may be")

// download fetches a file's body from the system's own host, or the one it keeps files on,
// following one redirect from the first to the second and no further. The key goes only to
// the system's own host.
func (p *pull) download(ctx context.Context, address string) ([]byte, error) {
	for hop := 0; hop < 2; hop++ {
		if strings.HasPrefix(address, "/") {
			address = p.base + address
		}
		u, err := url.Parse(address)
		if err != nil || u.Scheme != "https" || u.User != nil || u.Host != p.host && !p.e.hosts(p.name+"-files", u.Host) {
			return nil, refuse(400, "%s named a file somewhere that isn’t its own, so it wasn’t fetched.", p.label)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "llocal-crm")
		if u.Host == p.host {
			if err := p.v.authorise(ctx, p, req); err != nil {
				return nil, err
			}
		}
		resp, err := p.client.Do(req)
		if err != nil {
			return nil, &waiting{time.Minute, fmt.Sprintf("%s didn’t send a file. The pull carries on in a minute.", p.label)}
		}
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			next, err := u.Parse(resp.Header.Get("Location"))
			resp.Body.Close()
			if err != nil {
				return nil, refuse(400, "%s sent a file’s address the CRM can’t read.", p.label)
			}
			address = next.String()
			continue
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return nil, &status{resp.StatusCode, fmt.Sprintf("%s answered %d for a file.", p.label, resp.StatusCode)}
		}
		if resp.ContentLength > fileMost {
			return nil, errLarge
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, fileMost+1))
		if err != nil {
			return nil, &waiting{time.Minute, fmt.Sprintf("%s’s file was cut off. The pull carries on in a minute.", p.label)}
		}
		if len(body) > fileMost {
			return nil, errLarge
		}
		return body, nil
	}
	return nil, refuse(400, "%s redirected a file more than once.", p.label)
}

// attach fetches a file and keeps it for a line, which is left without one, to be listed
// with why (_missing: large or gone), when the file is over the most, or the system no longer has it.
func (p *pull) attach(ctx context.Context, l *bundle.Line, address string, size int64) error {
	if size > fileMost {
		l.Fields["_missing"] = "large"
		return nil
	}
	body, err := p.download(ctx, address)
	var st *status
	switch {
	case err == errLarge:
		l.Fields["_missing"] = "large"
		return nil
	case errors.As(err, &st) && (st.code == 404 || st.code == 410):
		l.Fields["_missing"] = "gone"
		return nil
	case err != nil:
		return err
	}
	l.File, err = p.keepFile(l.ID, body)
	return err
}

// pull is one slice of a pull: the run, its system and credentials, and what it has learnt.
type pull struct {
	e      *Engine
	r      *ImportRun
	name   string
	label  string
	v      vendor
	c      Credentials
	host   string
	base   string
	token  string // an access token asked for this slice
	since  string // a run for what changed: the time it changed since
	client *http.Client
	stage  *sql.DB
	m      *bundle.Manifest
	steps  []pullStep
	pause  time.Duration // asked for by the system's rate: the next slice waits this long
	bare   bool          // a call that asks for a token, and so carries none
	keys   map[string]string
	extra  []extraLine // lines a page found that belong to another object: HubSpot's leads among its contacts
}

type extraLine struct {
	object string
	line   bundle.Line
}

type pullStep struct {
	object string
	total  *int64
	at     string // where it starts: Salesforce's query
}

// waiting is a pull told to wait: by a rate limit, or a system that didn't answer.
type waiting struct {
	d   time.Duration
	why string
}

func (w *waiting) Error() string { return w.why }

// keyRefused is a key the system no longer takes: pulling again with it can't help.
type keyRefused struct{ said *Error }

func (k *keyRefused) Error() string { return k.said.Error() }
func (k *keyRefused) Unwrap() error { return k.said }

// status is an answer that was no success, for a vendor to say what it means.
type status struct {
	code int
	text string
}

func (s *status) Error() string { return s.text }

func (e *Engine) pulls() {
	e.jobs["import_pull"] = e.pullJob
	jobWords["import_pull"] = "Pulling from another system"
}

func (e *Engine) pullClient() *http.Client {
	dial := &net.Dialer{Timeout: 10 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil || !e.outside(netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port())) {
			return errPrivate
		}
		return nil
	}}
	return &http.Client{
		Timeout: 2 * time.Minute,
		Transport: &http.Transport{Proxy: nil, DialContext: dial.DialContext, TLSClientConfig: e.pullTLS, TLSHandshakeTimeout: 10 * time.Second,
			ResponseHeaderTimeout: time.Minute, MaxResponseHeaderBytes: 64 << 10, DisableKeepAlives: true},
		// A system's own answers never send the CRM elsewhere: a redirect is not followed.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// newPull makes a pull's caller for a system and what was pasted, its address checked.
func (e *Engine) newPull(name string, c Credentials) (*pull, error) {
	v := vendors[name]
	if v == nil {
		return nil, refuse(400, "The CRM pulls from Salesforce, HubSpot or Zendesk.")
	}
	base, err := v.base(c)
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" || !e.hosts(name, u.Host) {
		return nil, &Error{Status: 400, Fields: []FieldError{{"address", fmt.Sprintf("That isn’t %s’s own address.", vendorNames[name])}}}
	}
	return &pull{e: e, name: name, label: vendorNames[name], v: v, c: c, host: u.Host, base: base, client: e.pullClient()}, nil
}

// StartPull checks pasted credentials against the system they are for, seals them, and begins
// a pull of everything there. For an Admin.
func (e *Engine) StartPull(ctx context.Context, v *Viewer, name string, c Credentials) (*ImportRun, error) {
	if err := admin(v); err != nil {
		return nil, err
	}
	if err := e.noSample(ctx); err != nil {
		return nil, err
	}
	for _, s := range []*string{&c.Address, &c.ClientID, &c.Secret, &c.Email, &c.Token} {
		if *s = strings.TrimSpace(*s); len(*s) > 4000 {
			return nil, refuse(400, "That is longer than any key is.")
		}
	}
	// Nothing is sent anywhere while the key couldn't be kept.
	if _, err := e.seal(nil, ""); err != nil {
		return nil, err
	}
	p, err := e.newPull(name, c)
	if err != nil {
		return nil, err
	}
	account, label, err := p.v.who(ctx, p)
	var wait *waiting
	if errors.As(err, &wait) {
		return nil, refuse(400, "%s", wait.why)
	} else if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(c)
	sealed, err := e.seal(raw, "pull")
	if err != nil {
		return nil, err
	}
	if err := e.roomFor(256<<20, "Pulling"); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(e.Data.Name(), "import"), 0o755); err != nil {
		return nil, err
	}
	var integration, conn, id int64
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := tx.QueryRowContext(ctx, `INSERT INTO integration (kind, tenant, state, created_by) VALUES (?, ?, 'ready', ?)
		ON CONFLICT (kind) DO UPDATE SET tenant = excluded.tenant, state = 'ready', updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') RETURNING id`, name, p.host, nullID(v.ID)).Scan(&integration); err != nil {
		return nil, err
	}
	err = tx.QueryRowContext(ctx, `UPDATE connection SET token = ?, user_id = ?, state = 'connected', error = '', connected_at = ? WHERE integration_id = ? AND account = ? AND state <> 'disconnected' RETURNING id`,
		sealed, nullID(v.ID), e.now(), integration, account).Scan(&conn)
	if err == sql.ErrNoRows {
		err = tx.QueryRowContext(ctx, `INSERT INTO connection (integration_id, user_id, account, granted, token, connected_at) VALUES (?, ?, ?, 'read', ?, ?) RETURNING id`,
			integration, nullID(v.ID), account, sealed, e.now()).Scan(&conn)
	}
	if err != nil {
		return nil, err
	}
	if err := tx.QueryRowContext(ctx, `INSERT INTO import_run (kind, source, connection_id, file_name, started_at, started_by) VALUES (?, ?, ?, ?, ?, ?) RETURNING id`,
		name, name+":"+account, conn, label, e.now(), nullID(v.ID)).Scan(&id); err != nil {
		return nil, err
	}
	if err := e.Queue(ctx, tx, "import_pull", fmt.Sprint(id), e.Now()); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return e.run(ctx, id)
}

// PullAgain begins a pull of only what changed there since a pull of the same system began:
// the bulk first, then again on the day of the switch. A pull that stopped before any of the
// system's loaded is pulled again whole, with the key it kept. For an Admin.
func (e *Engine) PullAgain(ctx context.Context, v *Viewer, id int64) (*ImportRun, error) {
	if err := admin(v); err != nil {
		return nil, err
	}
	if err := e.noSample(ctx); err != nil {
		return nil, err
	}
	r, err := e.run(ctx, id)
	if err != nil {
		return nil, err
	}
	if vendors[r.Kind] == nil || r.conn == 0 {
		return nil, refuse(400, "Only a pull from another system can be pulled again: send the file again instead.")
	}
	if !r.HasToken {
		return nil, refuse(400, "This import was finished, and its key removed. Connect %s again to pull more.", vendorNames[r.Kind])
	}
	var busy int
	e.db.QueryRowContext(ctx, `SELECT count(*) FROM import_run WHERE source = ? AND state IN ('receiving', 'loading', 'checking')`, r.Source).Scan(&busy)
	if busy > 0 {
		return nil, refuse(409, "A pull of %s is under way already.", vendorNames[r.Kind])
	}
	var since sql.NullString
	if err := e.db.QueryRowContext(ctx, `SELECT min(coalesce(since_at, started_at)) FROM import_run WHERE source = ? AND state = 'done' AND id >= (SELECT max(id) FROM import_run WHERE source = ? AND state = 'done' AND since_at IS NULL)`,
		r.Source, r.Source).Scan(&since); err != nil {
		return nil, err
	}
	switch {
	case since.Valid:
		// What changed since the newest pull loaded began: each began before what it fetched.
		e.db.QueryRowContext(ctx, `SELECT max(started_at) FROM import_run WHERE source = ? AND state = 'done'`, r.Source).Scan(&since)
	case r.State != "failed":
		return nil, refuse(400, "Load the first pull before pulling what changed.")
	}
	var next int64
	if err := e.db.QueryRowContext(ctx, `INSERT INTO import_run (kind, source, connection_id, file_name, since_at, started_at, started_by) VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		r.Kind, r.Source, r.conn, r.Name, since, e.now(), nullID(v.ID)).Scan(&next); err != nil {
		return nil, err
	}
	if err := e.Queue(ctx, e.db, "import_pull", fmt.Sprint(next), e.Now()); err != nil {
		return nil, err
	}
	return e.run(ctx, next)
}

// FinishImport marks a move from another system finished: the key it pulled with is removed,
// for good, and no pull of it runs again. For an Admin.
func (e *Engine) FinishImport(ctx context.Context, v *Viewer, id int64) (*ImportRun, error) {
	if err := admin(v); err != nil {
		return nil, err
	}
	r, err := e.run(ctx, id)
	if err != nil {
		return nil, err
	}
	if r.conn == 0 {
		return nil, refuse(400, "This import pulled nothing with a key: there is none to remove.")
	}
	if err := e.disconnect(ctx, r.conn); err != nil {
		return nil, err
	}
	return e.run(ctx, id)
}

// disconnect removes a connection's key and stops every pull that would use it.
func (e *Engine) disconnect(ctx context.Context, conn int64) error {
	if _, err := e.db.ExecContext(ctx, `UPDATE connection SET token = NULL, state = 'disconnected', disconnected_at = coalesce(disconnected_at, ?) WHERE id = ?`, e.now(), conn); err != nil {
		return err
	}
	if _, err := e.db.ExecContext(ctx, `UPDATE import_run SET state = 'failed', error = 'It was finished before its pull ended.', finished_at = ?, summary = json_set(summary, '$.failed_in', state) WHERE connection_id = ? AND state = 'receiving'`, e.now(), conn); err != nil {
		return err
	}
	_, err := e.db.ExecContext(ctx, `DELETE FROM job WHERE kind = 'import_pull' AND about IN (SELECT CAST(id AS TEXT) FROM import_run WHERE connection_id = ?)`, conn)
	return err
}

// puller opens a run's pull: its credentials unsealed, its staging, its manifest so far.
func (e *Engine) puller(ctx context.Context, r *ImportRun) (*pull, error) {
	var sealed []byte
	var since sql.NullString
	if err := e.db.QueryRowContext(ctx, `SELECT c.token, r.since_at FROM import_run r JOIN connection c ON c.id = r.connection_id WHERE r.id = ?`, r.ID).Scan(&sealed, &since); err != nil {
		return nil, cmpErr(ignore(err, sql.ErrNoRows), refuse(400, "This import’s key was removed. Connect again to pull."))
	}
	if sealed == nil {
		return nil, refuse(400, "This import’s key was removed. Connect again to pull.")
	}
	raw, err := e.unseal(sealed, "pull")
	if err != nil {
		return nil, err
	}
	var c Credentials
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	p, err := e.newPull(r.Kind, c)
	if err != nil {
		return nil, err
	}
	p.r, p.since, p.m = r, since.String, &r.manifest
	return p, nil
}

func (e *Engine) pullJob(ctx context.Context, j *Job) error {
	var id int64
	fmt.Sscan(j.About, &id)
	r, err := e.run(ctx, id)
	var gone *Error
	if errors.As(err, &gone) && gone.Status == 404 || err == nil && r.State != "receiving" {
		j.Done = true
		return nil
	} else if err != nil {
		return err
	}
	p, err := e.puller(ctx, r)
	if err != nil {
		j.Done = true
		return e.failImport(ctx, id, err)
	}
	err = p.work(ctx, j)
	if p.stage != nil {
		p.stage.Close()
	}
	// A system failing on its side is waited out, five times in a row at most.
	var st *status
	if errors.As(err, &st) && st.code >= 500 {
		if j.Progress["failures"]++; j.Progress["failures"] >= 5 {
			err = refuse(400, "%s Try again later.", st.text)
		} else {
			err = &waiting{5 * time.Minute, st.text + " The pull tries again in five minutes."}
		}
	} else if errors.As(err, &st) {
		err = refuse(400, "%s", st.text)
	} else if err == nil {
		j.Progress["failures"] = 0
	}
	var wait *waiting
	var said *Error
	switch {
	case errors.As(err, &wait):
		j.Next = e.Now().Add(wait.d)
		_, err = e.db.ExecContext(ctx, `UPDATE import_run SET waiting = ? WHERE id = ?`, wait.why, id)
		return err
	case errors.As(err, &said):
		j.Done = true
		if errors.As(err, new(*keyRefused)) {
			if _, err := e.db.ExecContext(ctx, `UPDATE import_run SET summary = json_set(summary, '$.key_refused', json('true')) WHERE id = ?`, id); err != nil {
				return err
			}
		}
		return e.failImport(ctx, id, err)
	case err == nil && p.pause > 0:
		j.Next = e.Now().Add(p.pause)
	}
	if err == nil {
		_, err = e.db.ExecContext(ctx, `UPDATE import_run SET waiting = '' WHERE id = ? AND waiting <> ''`, id)
	}
	return err
}

// work does a slice of a pull: first the description of everything there, then pages of each
// object in turn, each page staged before where it got to is kept.
func (p *pull) work(ctx context.Context, j *Job) error {
	e, id := p.e, p.r.ID
	if j.Progress["described"] == 0 {
		p.m = &bundle.Manifest{Version: bundle.Version, Source: p.r.Source, Name: p.label + " (" + p.r.Name + ")", At: e.now()}
		if err := p.v.describe(ctx, p); err != nil {
			return err
		}
		raw, _ := json.Marshal(p.m)
		db, err := e.staging(id, true)
		if err != nil {
			return err
		}
		db.Close()
		tx, err := e.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(ctx, `UPDATE import_run SET manifest = ? WHERE id = ?`, string(raw), id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM import_pull WHERE import_run_id = ?`, id); err != nil {
			return err
		}
		for i, s := range p.steps {
			if _, err := tx.ExecContext(ctx, `INSERT INTO import_pull (import_run_id, step, object, total, position) VALUES (?, ?, ?, ?, ?)`, id, i, s.object, s.total, s.at); err != nil {
				return err
			}
		}
		j.Progress["described"] = 1
		return tx.Commit()
	}
	var err error
	if p.stage, err = e.staging(id, false); err != nil {
		return err
	}
	for until := time.Now().Add(stageSlice); time.Now().Before(until); {
		var step int64
		var object, at string
		err := e.db.QueryRowContext(ctx, `SELECT step, object, position FROM import_pull WHERE import_run_id = ? AND is_done = 0 ORDER BY step LIMIT 1`, id).Scan(&step, &object, &at)
		if err == sql.ErrNoRows {
			return p.finish(ctx)
		} else if err != nil {
			return err
		}
		lines, next, done, err := p.v.page(ctx, p, object, at)
		if err != nil {
			return err
		}
		if err := p.keep(ctx, object, lines); err != nil {
			return err
		}
		for _, x := range p.extra {
			if err := p.keep(ctx, x.object, []bundle.Line{x.line}); err != nil {
				return err
			}
		}
		p.extra = nil
		var fetched int64
		if err := p.stage.QueryRowContext(ctx, `SELECT count(*) FROM import_row WHERE source_object = ?`, object).Scan(&fetched); err != nil {
			return err
		}
		if _, err := e.db.ExecContext(ctx, `UPDATE import_pull SET position = ?, fetched = ?, is_done = ? WHERE import_run_id = ? AND step = ?`, next, fetched, done, id, step); err != nil {
			return err
		}
		if p.pause > 0 {
			return nil
		}
	}
	return nil
}

// keep stages a page's lines: a record staged already takes its newer content.
func (p *pull) keep(ctx context.Context, object string, lines []bundle.Line) error {
	tx, err := p.stage.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, l := range lines {
		if strings.TrimSpace(l.ID) == "" || len(l.ID) > 255 {
			continue
		}
		raw, _ := json.Marshal(l)
		if _, err := tx.ExecContext(ctx, `INSERT INTO import_row (source_object, source_id, content) VALUES (?, ?, ?)
			ON CONFLICT (source_object, source_id) DO UPDATE SET content = excluded.content, state = 'staged', note = ''`, object, l.ID, string(raw)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// finish ends a pull: each object's count is what the system said it had, or what came where
// it said nothing, and the run is ready to map.
func (p *pull) finish(ctx context.Context) error {
	counts := map[string]int64{}
	each(ctx, p.e.db, `SELECT object, coalesce(total, fetched) FROM import_pull WHERE import_run_id = ?`, []any{p.r.ID}, func(rows *sql.Rows) error {
		var object string
		var n int64
		err := rows.Scan(&object, &n)
		counts[object] = n
		return err
	})
	for i := range p.m.Objects {
		if n, ok := counts[p.m.Objects[i].Name]; ok {
			p.m.Objects[i].Count = n
		}
	}
	raw, _ := json.Marshal(p.m)
	_, err := p.e.db.ExecContext(ctx, `UPDATE import_run SET manifest = ?, state = 'mapping', waiting = '' WHERE id = ? AND state = 'receiving'`, string(raw), p.r.ID)
	return err
}

// step names an object to pull, with how many the system says it has (nil: it doesn't say).
func (p *pull) step(object string, total *int64) {
	p.steps = append(p.steps, pullStep{object, total, ""})
}

// object adds an object to the manifest.
func (p *pull) object(o bundle.Object) { p.m.Objects = append(p.m.Objects, o) }

// automation adds something that does not move, to rebuild.
func (p *pull) automation(a bundle.Automation) { p.m.Automations = append(p.m.Automations, a) }

// get calls the system and decodes its JSON answer into into, up to most bytes.
func (p *pull) get(ctx context.Context, address string, into any) error {
	_, body, err := p.call(ctx, http.MethodGet, address, nil, "", 32<<20)
	if err != nil {
		return err
	}
	return p.decode(body, into)
}

func (p *pull) decode(body []byte, into any) error {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(into); err != nil {
		return refuse(400, "%s sent an answer the CRM can’t read.", p.label)
	}
	return nil
}

// call makes one call to the system: only to its own host, over https, the answer read up to
// most bytes. A rate limit or a system that didn't answer is a wait; a key it refuses, or an
// answer no system sends, is said in a sentence that never carries the key.
func (p *pull) call(ctx context.Context, method, address string, body []byte, contentType string, most int64) (http.Header, []byte, error) {
	if strings.HasPrefix(address, "/") {
		address = p.base + address
	}
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Host != p.host || u.User != nil {
		return nil, nil, refuse(400, "%s named an address that isn’t its own, so it wasn’t called.", p.label)
	}
	for again := 0; ; again++ {
		var in io.Reader
		if body != nil {
			in = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, u.String(), in)
		if err != nil {
			return nil, nil, err
		}
		req.Header.Set("User-Agent", "llocal-crm")
		req.Header.Set("Accept", "application/json")
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		if !p.bare {
			if err := p.v.authorise(ctx, p, req); err != nil {
				return nil, nil, err
			}
		}
		resp, err := p.client.Do(req)
		var said *Error
		switch {
		case errors.As(err, &said):
			return nil, nil, refuse(400, "%s: %s", p.label, said.Text)
		case err != nil:
			return nil, nil, &waiting{time.Minute, fmt.Sprintf("%s didn’t answer. The pull carries on in a minute.", p.label)}
		}
		raw, err := io.ReadAll(io.LimitReader(resp.Body, most+1))
		resp.Body.Close()
		switch {
		case err != nil:
			return nil, nil, &waiting{time.Minute, fmt.Sprintf("%s’s answer was cut off. The pull carries on in a minute.", p.label)}
		case int64(len(raw)) > most:
			return nil, nil, refuse(400, "%s sent an answer over %s, larger than any page is. Nothing more was read.", p.label, Bytes(most))
		}
		p.limits(resp.Header)
		switch code := resp.StatusCode; {
		case code >= 200 && code < 300:
			return resp.Header, raw, nil
		case code >= 300 && code < 400:
			return nil, nil, refuse(400, "%s answered with a redirect elsewhere, which isn’t followed.", p.label)
		case code == 401 && again == 0 && p.token != "":
			p.token = ""
		case code == 401:
			return nil, nil, &keyRefused{refuse(400, "%s didn’t accept the key. Check it was copied whole and has the access the steps name, or make a new one, then connect again.", p.label)}
		case code == 429 || code == 503 || code == 403 && bytes.Contains(raw, []byte("REQUEST_LIMIT_EXCEEDED")):
			d := time.Duration(0)
			if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
				d = time.Duration(min(s, 86400)) * time.Second
			}
			if d == 0 {
				d = map[bool]time.Duration{true: time.Hour, false: 10 * time.Second}[code == 403]
			}
			return nil, nil, &waiting{d, fmt.Sprintf("%s asked the CRM to slow down: the pull waits for its limit, then carries on.", p.label)}
		default:
			return nil, nil, &status{code, fmt.Sprintf("%s answered %d to %s.", p.label, code, u.Path)}
		}
	}
}

// limits reads what a system's answer says of its rate, and waits before it runs out.
func (p *pull) limits(h http.Header) {
	switch p.name {
	case "salesforce":
		var used, of float64
		if _, err := fmt.Sscanf(h.Get("Sforce-Limit-Info"), "api-usage=%g/%g", &used, &of); err == nil && of > 0 && used/of >= 0.9 {
			p.pause = time.Hour
		}
	case "hubspot":
		if left, err := strconv.Atoi(h.Get("X-HubSpot-RateLimit-Remaining")); err == nil && left < 10 {
			ms, _ := strconv.Atoi(h.Get("X-HubSpot-RateLimit-Interval-Milliseconds"))
			p.pause = time.Duration(max(ms, 1000)) * time.Millisecond
		}
	case "zendesk":
		if left, err := strconv.Atoi(h.Get("X-Rate-Limit-Remaining")); err == nil && left < 5 {
			p.pause = time.Minute
		}
	}
}

// optional is an answer a plan may not have: what isn't there is nothing to pull.
func optional(err error) error {
	var s *status
	if errors.As(err, &s) && (s.code == 403 || s.code == 404) {
		return nil
	}
	return err
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9_.-]`)

// pulledFile is where a file pulled for a run is kept until the load takes it.
func pulledFile(run int64, name string) string {
	return path.Join("import", fmt.Sprintf("%d.files", run), unsafeName.ReplaceAllString(name, "_"))
}

// keepFile saves a file a pull fetched, under the run's own folder, and answers its name there.
func (p *pull) keepFile(name string, body []byte) (string, error) {
	dir := path.Dir(pulledFile(p.r.ID, name))
	if err := p.e.Data.Mkdir(dir, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
		return "", err
	}
	f, err := p.e.Data.OpenFile(pulledFile(p.r.ID, name), os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return "", err
	}
	_, err = f.Write(body)
	return path.Base(pulledFile(p.r.ID, name)), cmpErr(err, f.Close())
}

// pulled are the files a pull kept, for the load to take.
type pulled struct {
	e   *Engine
	run int64
}

func (f pulled) File(name string) (io.ReadCloser, int64, error) {
	r, err := f.e.Data.Open(pulledFile(f.run, name))
	if err != nil {
		return nil, 0, err
	}
	info, err := r.Stat()
	if err != nil || !info.Mode().IsRegular() {
		r.Close()
		return nil, 0, cmpErr(err, errors.New("not a file"))
	}
	return r, info.Size(), nil
}

// dropPulled removes the files a pull kept.
func (e *Engine) dropPulled(id int64) {
	dir := path.Dir(pulledFile(id, "x"))
	d, err := e.Data.Open(dir)
	if err != nil {
		return
	}
	names, _ := d.Readdirnames(-1)
	d.Close()
	for _, n := range names {
		e.Data.Remove(path.Join(dir, n))
	}
	e.Data.Remove(dir)
}

// wholeNum reads a JSON number, or a number in text, as an int64.
func wholeNum(v any) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(textOf(v)), 10, 64)
	return n
}

// count is a total a system said.
func counted(n int64) *int64 { return &n }

// grant asks a system's token address for an access token with a client's credentials, and
// answers the token's JSON.
func (p *pull) grant(ctx context.Context, address string, values url.Values, into any) error {
	p.bare = true
	defer func() { p.bare = false }()
	_, body, err := p.call(ctx, http.MethodPost, address, []byte(values.Encode()), "application/x-www-form-urlencoded", 1<<20)
	var s *status
	if errors.As(err, &s) && s.code >= 400 && s.code < 500 {
		return &keyRefused{refuse(400, "%s refused the key: check the client’s identifier and secret, and that it may use the client credentials flow.", p.label)}
	} else if err != nil {
		return err
	}
	return p.decode(body, into)
}
