package engine

import (
	"bytes"
	"cmp"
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
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/llocal-app/crm/base/bundle"
	"github.com/llocal-app/crm/base/i18n"
)

type Credentials struct {
	Address  string `json:"address,omitempty"`
	ClientID string `json:"client_id,omitempty"`
	Secret   string `json:"secret,omitempty"`
	Email    string `json:"email,omitempty"`
	Token    string `json:"token,omitempty"`
}

type PullStep struct {
	Object string `json:"object"`
	Label  string `json:"label,omitempty"`
	To     string `json:"to,omitempty"`

	Fetched int64  `json:"fetched"`
	Total   *int64 `json:"total"`
	Done    bool   `json:"is_done"`
}

// A pull goes on with a file in slices, where the system gives it from any place, and takes the rest of it another time. One
// that is given whole alone has as long as a job may take.
const (
	fileSlice = 20 * time.Second
	fileWhole = 4 * time.Minute
)

var (
	errLarge = errors.New("over the most a file may be")
	// errSlice ends a slice of a pull with a file still on its way: nothing is wrong, and nobody is told.
	errSlice = &Wait{}
)

// FileMost is the most a file it brings may be: as much as the company lets one be.
func (p *Pulling) FileMost() int64 { return p.e.mostFile() }

// Has says whether a line's file came in an earlier slice of the page it is on.
func (p *Pulling) Has(l *bundle.Line) bool {
	_, err := p.e.Data.Stat(pulledFile(p.r.ID, l.ID))
	if err == nil {
		l.File = path.Base(pulledFile(p.r.ID, l.ID))
	}
	return err == nil
}

func (p *Pulling) download(ctx context.Context, address, name string) error {
	whole := pulledFile(p.r.ID, name)
	if err := p.e.Data.Mkdir(path.Dir(whole), 0o755); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	f, err := p.e.Data.OpenFile(whole+".part", os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	resp, err := p.askFile(ctx, address, info.Size())
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	here, again := info.Size(), resp.StatusCode == http.StatusPartialContent || resp.Header.Get("Accept-Ranges") == "bytes" && info.Size() == 0
	if resp.StatusCode != http.StatusPartialContent && here > 0 {
		if here, err = 0, f.Truncate(0); err != nil {
			return err
		}
	}
	if most := p.e.mostFile(); resp.ContentLength > most-here {
		return errLarge
	} else if err := p.e.roomFor(max(resp.ContentLength, 0)+256<<20, "pull"); err != nil {
		return err
	}
	from, to, some := here, sparing{p.e, f}, make([]byte, 256<<10)
	for {
		n, err := resp.Body.Read(some)
		if _, full := to.Write(some[:n]); full != nil {
			return full
		}
		switch here += int64(n); {
		case here > p.e.mostFile():
			return errLarge
		case err == io.EOF:
			return CmpErr(f.Sync(), os.Rename(filepath.Join(p.e.Data.Name(), whole+".part"), filepath.Join(p.e.Data.Name(), whole)))
		case err != nil && again && here > from:
			return &Wait{time.Minute, i18n.T("pull.file_cut", "{system}’s file was cut off. The pull goes on with it in a minute.", "system", p.Label).String()}
		case err != nil:
			return &Answered{http.StatusGatewayTimeout, fmt.Sprintf("%s’s file was cut off.", p.Label)}
		case again && here-from >= int64(len(some)) && time.Since(p.began) > p.slice:
			return CmpErr(f.Sync(), errSlice)
		}
	}
}

// askFile asks for a file from a place in it, at the system itself or where it sends the pull once.
func (p *Pulling) askFile(ctx context.Context, address string, from int64) (*http.Response, error) {
	client := *p.client
	client.Timeout = fileWhole
	anew := false
	for hop := 0; hop < 2; hop++ {
		if strings.HasPrefix(address, "/") {
			address = p.base + address
		}
		u, err := url.Parse(address)
		if err != nil || u.Scheme != "https" || u.User != nil || u.Host != p.Host && !p.e.PullHosts(p.name+"-files", u.Host) {
			return nil, Refusing(400, i18n.T("pull.file_elsewhere", "{system} named a file somewhere that isn’t its own, so it wasn’t fetched.", "system", p.Label))
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "llocal-"+p.e.App)
		// Squeezed on its way, a file has other places in it than its own.
		req.Header.Set("Accept-Encoding", "identity")
		if from > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", from))
		}
		if u.Host == p.Host {
			if err := p.v.Authorise(ctx, p, req); err != nil {
				return nil, err
			}
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, &Answered{http.StatusGatewayTimeout, fmt.Sprintf("%s didn’t send a file.", p.Label)}
		}
		if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusPartialContent && strings.HasPrefix(resp.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", from)) {
			return resp, nil
		}
		resp.Body.Close()
		switch code := resp.StatusCode; {
		case code >= 300 && code < 400:
			next, err := u.Parse(resp.Header.Get("Location"))
			if err != nil {
				return nil, Refusing(400, i18n.T("pull.file_address", "{system} sent a file’s address {app} can’t read.", "system", p.Label))
			}
			address = next.String()
		case code == 429 || code == 503:
			return nil, p.slowed(resp)
		case from > 0 && (code == http.StatusPartialContent || code == http.StatusRequestedRangeNotSatisfiable):
			// It isn't the file it was: begun again, it is asked for whole.
			from = 0
			hop--
		case code == 401 && u.Host == p.Host && p.Token != "" && !anew:
			p.Token, anew = "", true
			hop--
		default:
			return nil, &Answered{code, fmt.Sprintf("%s answered %d for a file.", p.Label, code)}
		}
	}
	return nil, Refusing(400, i18n.T("pull.file_redirects", "{system} redirected a file more than once.", "system", p.Label))
}

// Attach fetches a file, or says why it stays where it is. One that never comes, from a system that answers all else, is not
// waited for.
func (p *Pulling) Attach(ctx context.Context, l *bundle.Line, address string, size int64) error {
	if size > p.e.mostFile() {
		l.Fields["_missing"] = "large"
		return nil
	} else if p.Has(l) {
		return nil
	} else if p.begun.Swap(true) && time.Since(p.began) > p.slice {
		return errSlice
	}
	err := p.download(ctx, address, l.ID)
	var st *Answered
	switch {
	case err == nil:
		p.Has(l)
		return nil
	case err == errLarge:
		l.Fields["_missing"] = "large"
	case errors.As(err, &st) && (st.Code == 404 || st.Code == 410):
		l.Fields["_missing"] = "gone"
	case errors.As(err, &st) && st.Code < 500 && p.kept:
		// What it said of the file in an earlier slice may be too old to fetch it by.
		p.old.Store(true)
		return errSlice
	case errors.As(err, &st) && (st.Code == 401 || st.Code == 403):
		// This file's own, unless the system lets nothing be read any more.
		if !p.let.Load() {
			if _, _, ended := p.v.Who(ctx, p); ended != nil {
				return ended
			}
			p.let.Store(true)
		}
		l.Fields["_missing"] = "refused"
	case errors.As(err, &st) && st.Code < 500:
		l.Fields["_missing"] = "kept"
	case errors.As(err, &st) && p.failures >= 2:
		if _, _, elsewhere := p.v.Who(ctx, p); elsewhere != nil {
			return err
		}
		l.Fields["_missing"] = "kept"
	default:
		return err
	}
	if err := p.e.Data.Remove(pulledFile(p.r.ID, l.ID) + ".part"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

type Pulling struct {
	e           *Engine
	r           *ImportRun
	name        string
	Label       string
	v           Puller
	limits      func(http.Header) time.Duration
	busy        func(int, []byte) bool
	Credentials Credentials
	Host        string
	base        string
	Token       string
	Since       string
	client      *http.Client
	began       time.Time
	slice       time.Duration
	begun       atomic.Bool
	let         atomic.Bool // the system said in this slice that it still knows whose key this is
	Staged      *sql.DB
	Manifest    *bundle.Manifest
	steps       []pullStep
	Pause       time.Duration
	bare        bool
	Keys        map[string]string
	extra       []extraLine
	setup       []setupRow
	answers     map[string][]byte
	// kept says that answers are left of an earlier slice, and old that they have to be asked for again.
	kept     bool
	old      atomic.Bool
	failures int64
	calls    int64
	mu       sync.Mutex
	// Seen is how much of its total a step has gone through, where it brings nothing to count.
	Seen int64
	// Own is the puller's, kept as long as this slice of the pull.
	Own any
}

type extraLine struct {
	object string
	line   bundle.Line
}

type pullStep struct {
	object string
	total  *int64
	at     string
}

// hold is the step at which a pull waits for whoever began it.
const hold = "hold"

type Wait struct {
	For time.Duration
	why string
}

func (w *Wait) Error() string { return w.why }

type keyRefused struct{ said *Error }

func (k *keyRefused) Error() string { return k.said.Error() }
func (k *keyRefused) Unwrap() error { return k.said }

type Answered struct {
	Code int
	text string
}

func (s *Answered) Error() string { return s.text }

func (e *Engine) pullClient() *http.Client {
	dial := &net.Dialer{Timeout: 10 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil || !e.Outside(netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port())) && !e.standsIn(address) {
			return ErrPrivate
		}
		return nil
	}}
	return &http.Client{
		Timeout: 2 * time.Minute,
		Transport: standing{e, &http.Transport{Proxy: nil, DialContext: dial.DialContext, TLSClientConfig: e.PullTLS, TLSHandshakeTimeout: 10 * time.Second,
			ResponseHeaderTimeout: time.Minute, MaxResponseHeaderBytes: 64 << 10, MaxIdleConnsPerHost: atOnce, IdleConnTimeout: time.Minute}},
		// A system's own answers never send the app elsewhere.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func (e *Engine) newPull(name string, c Credentials) (*Pulling, error) {
	v := e.vendor(name)
	if v == nil || v.Pull == nil {
		var names []string
		for _, v := range e.vendors {
			names = append(names, v.Name)
		}
		return nil, Refusing(400, i18n.T("pull.from", "{app, upper} pulls from {systems}.", "systems", either(names)))
	}
	base, err := v.Pull.Base(c)
	if err != nil {
		return nil, err
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" || !e.PullHosts(name, u.Host) {
		return nil, RefusingOn("address", i18n.T("pull.address", "That isn’t {system}’s own address.", "system", v.Name))
	}
	return &Pulling{e: e, name: name, Label: v.Name, v: v.Pull, limits: v.Limits, busy: v.Busy, Credentials: c, Host: u.Host, base: base, client: e.pullClient(), began: time.Now(), slice: fileSlice, answers: map[string][]byte{}}, nil
}

// unmet says why a pull doesn't begin, by the field that is wrong.
func (p *Pulling) unmet(err error) error {
	var wait *Wait
	var st *Answered
	switch {
	case errors.As(err, &wait):
		return RefusingOn("address", i18n.T("pull.unreached", "{system} at {host} is busy or out of reach. See that the address is right, or try again in a minute.", "system", p.Label, "host", p.Host))
	case errors.As(err, &st) && st.Code < 500:
		return RefusingOn("address", i18n.T("pull.nothing_there", "There is no {system} at {host}.", "system", p.Label, "host", p.Host))
	case errors.As(err, &st):
		return RefusingOn("address", i18n.T("pull.troubled", "{host} has trouble of its own now. Try again in a few minutes.", "host", p.Host))
	case errors.As(err, new(*keyRefused)) && p.Credentials.Email != "":
		said := i18n.T("pull.not_together", "{system} doesn’t take this email with this token. The email is the one its owner signs in to {system} with.", "system", p.Label)
		return &Error{Status: 400, Text: said.String(), Msg: &said, Fields: []FieldError{Wrong("email", said), {Field: "token"}}}
	}
	return err
}

func (e *Engine) StartPull(ctx context.Context, v *Viewer, name string, c Credentials) (*ImportRun, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	if err := e.noSample(ctx); err != nil {
		return nil, err
	}
	for _, s := range []*string{&c.Address, &c.ClientID, &c.Secret, &c.Email, &c.Token} {
		if *s = strings.TrimSpace(*s); len(*s) > 4000 {
			return nil, Refusing(400, i18n.T("pull.key_long", "That is longer than any key is."))
		}
	}
	if _, err := e.Seal(nil, ""); err != nil {
		return nil, err
	}
	p, err := e.newPull(name, c)
	if err != nil {
		return nil, err
	}
	account, label, err := p.v.Who(ctx, p)
	if err != nil {
		return nil, p.unmet(err)
	}
	raw, _ := json.Marshal(c)
	sealed, err := e.Seal(raw, "pull")
	if err != nil {
		return nil, err
	}
	if err := e.roomFor(256<<20, "pull"); err != nil {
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
		ON CONFLICT (kind) DO UPDATE SET tenant = excluded.tenant, state = 'ready', updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now') RETURNING id`, name, p.Host, NullID(v.ID)).Scan(&integration); err != nil {
		return nil, err
	}
	err = tx.QueryRowContext(ctx, `UPDATE connection SET token = ?, user_id = ?, state = 'connected', error = '', connected_at = ? WHERE integration_id = ? AND account = ? AND state <> 'disconnected' RETURNING id`,
		sealed, NullID(v.ID), e.Stamp(), integration, account).Scan(&conn)
	if err == sql.ErrNoRows {
		err = tx.QueryRowContext(ctx, `INSERT INTO connection (integration_id, user_id, account, granted, token, connected_at) VALUES (?, ?, ?, 'read', ?, ?) RETURNING id`,
			integration, NullID(v.ID), account, sealed, e.Stamp()).Scan(&conn)
	}
	if err != nil {
		return nil, err
	}
	// A pull whose key stopped working goes on with the new one from where it was.
	if err := tx.QueryRowContext(ctx, `SELECT id FROM import_run WHERE connection_id = ? AND state = 'failed' AND summary->>'$.key_refused' AND id = (SELECT max(id) FROM import_run WHERE connection_id = ?1)`, conn).Scan(&id); err == nil {
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return e.carryOn(ctx, id)
	} else if err != sql.ErrNoRows {
		return nil, err
	}
	if err := e.movedNow(ctx, tx, name+":"+account, `started_by IS NOT ?2 OR state IN ('loading', 'checking') AND is_dry_run = 0`, v.ID); err != nil {
		return nil, err
	}
	if err := tx.QueryRowContext(ctx, `INSERT INTO import_run (kind, source, connection_id, file_name, started_at, started_by) VALUES (?, ?, ?, ?, ?, ?) RETURNING id`,
		name, name+":"+account, conn, label, e.Stamp(), NullID(v.ID)).Scan(&id); err != nil {
		return nil, err
	}
	if err := e.Queue(ctx, tx, "import_pull", fmt.Sprint(id), e.Now()); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	e.goesOn(id)
	return e.RunOf(ctx, id)
}

// movedNow refuses a move of a source while another of it is on, since each would make what neither has found here yet.
func (e *Engine) movedNow(ctx context.Context, q Queryer, source, where string, arg int64) error {
	var kind, account, who string
	err := q.QueryRowContext(ctx, `SELECT kind, file_name, coalesce((SELECT name FROM _user WHERE id = started_by), '') FROM import_run
		WHERE source = ?1 AND source <> '' AND state IN ('receiving', 'mapping', 'ready', 'loading', 'checking') AND (`+where+`) ORDER BY id DESC LIMIT 1`, source, arg).Scan(&kind, &account, &who)
	if err != nil {
		return Ignore(err, sql.ErrNoRows)
	}
	return Refusing(409, i18n.T("pull.by_another", "{who} is moving {place} from {system} already. Go on with that move under Import, or cancel it there.", "who", who, "place", account, "system", e.VendorName(kind)))
}

// carryOn has a pull that failed go on from the page it was at.
func (e *Engine) carryOn(ctx context.Context, id int64) (*ImportRun, error) {
	if _, err := e.db.ExecContext(ctx, `UPDATE import_run SET state = 'receiving', error = '', waiting = '', finished_at = NULL, summary = json_remove(summary, '$.failed_in', '$.key_refused') WHERE id = ?`, id); err != nil {
		return nil, err
	}
	if err := e.Queue(ctx, e.db, "import_pull", fmt.Sprint(id), e.Now()); err != nil {
		return nil, err
	}
	e.goesOn(id)
	return e.RunOf(ctx, id)
}

func (e *Engine) PullAgain(ctx context.Context, v *Viewer, id int64) (*ImportRun, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	if err := e.noSample(ctx); err != nil {
		return nil, err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return nil, err
	}
	if e.vendor(r.Kind) == nil || r.Conn == 0 {
		return nil, Refusing(400, i18n.T("pull.not_a_pull", "Only a pull from another system can be pulled again: send the file again instead."))
	}
	if !r.HasToken {
		return nil, Refusing(400, i18n.T("pull.finished", "This import was finished, and its key removed. Connect {system} again to pull more.", "system", e.VendorName(r.Kind)))
	}
	var busy int
	e.db.QueryRowContext(ctx, `SELECT count(*) FROM import_run WHERE source = ? AND state IN ('receiving', 'loading', 'checking')`, r.Source).Scan(&busy)
	if busy > 0 {
		return nil, Refusing(409, i18n.T("pull.under_way", "A pull of {system} is under way already.", "system", e.VendorName(r.Kind)))
	}
	if _, gone := os.Stat(e.importAbs(id, "db")); r.State == "failed" && r.FailedIn == "receiving" && gone == nil {
		return e.carryOn(ctx, id)
	}
	var since sql.NullString
	if err := e.db.QueryRowContext(ctx, `SELECT min(coalesce(since_at, started_at)) FROM import_run WHERE source = ? AND state = 'done' AND id >= (SELECT max(id) FROM import_run WHERE source = ? AND state = 'done' AND since_at IS NULL)`,
		r.Source, r.Source).Scan(&since); err != nil {
		return nil, err
	}
	switch {
	case since.Valid:
		e.db.QueryRowContext(ctx, `SELECT max(started_at) FROM import_run WHERE source = ? AND state = 'done'`, r.Source).Scan(&since)
	case r.State != "failed":
		return nil, Refusing(400, i18n.T("pull.load_first", "Load the first pull before pulling what changed."))
	}
	var next int64
	chosen, _ := json.Marshal(r.Summary.Chosen)
	if err := e.db.QueryRowContext(ctx, `INSERT INTO import_run (kind, source, connection_id, file_name, since_at, started_at, started_by, summary) VALUES (?, ?, ?, ?, ?, ?, ?, json_object('chosen', json(?))) RETURNING id`,
		r.Kind, r.Source, r.Conn, r.Name, since, e.Stamp(), NullID(v.ID), string(chosen)).Scan(&next); err != nil {
		return nil, err
	}
	if err := e.Queue(ctx, e.db, "import_pull", fmt.Sprint(next), e.Now()); err != nil {
		return nil, err
	}
	e.goesOn(next)
	return e.RunOf(ctx, next)
}

func (e *Engine) FinishImport(ctx context.Context, v *Viewer, id int64) (*ImportRun, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return nil, err
	}
	if r.Conn == 0 {
		return nil, Refusing(400, i18n.T("pull.no_key", "This import pulled nothing with a key: there is none to remove."))
	}
	if err := e.disconnect(ctx, r.Conn); err != nil {
		return nil, err
	}
	return e.RunOf(ctx, id)
}

func (e *Engine) disconnect(ctx context.Context, conn int64) error {
	if _, err := e.db.ExecContext(ctx, `UPDATE connection SET token = NULL, state = 'disconnected', disconnected_at = coalesce(disconnected_at, ?) WHERE id = ?`, e.Stamp(), conn); err != nil {
		return err
	}
	if _, err := e.db.ExecContext(ctx, `UPDATE import_run SET state = 'failed', error = 'It was finished before its pull ended.', finished_at = ?, summary = json_set(summary, '$.failed_in', state) WHERE connection_id = ? AND state = 'receiving'`, e.Stamp(), conn); err != nil {
		return err
	}
	_, err := e.db.ExecContext(ctx, `DELETE FROM job WHERE kind = 'import_pull' AND about IN (SELECT CAST(id AS TEXT) FROM import_run WHERE connection_id = ?)`, conn)
	return err
}

func (e *Engine) Puller(ctx context.Context, r *ImportRun) (*Pulling, error) {
	var sealed []byte
	var since sql.NullString
	if err := e.db.QueryRowContext(ctx, `SELECT c.token, r.since_at FROM import_run r JOIN connection c ON c.id = r.connection_id WHERE r.id = ?`, r.ID).Scan(&sealed, &since); err != nil {
		return nil, CmpErr(Ignore(err, sql.ErrNoRows), Refusing(400, i18n.T("pull.key_gone", "This import’s key was removed. Connect again to pull.")))
	}
	if sealed == nil {
		return nil, Refusing(400, i18n.T("pull.key_gone", "This import’s key was removed. Connect again to pull."))
	}
	raw, err := e.Unseal(sealed, "pull")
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
	p.r, p.Since, p.Manifest = r, since.String, &r.Manifest
	return p, nil
}

func (e *Engine) PullJob(ctx context.Context, j *Job) error {
	var id int64
	fmt.Sscan(j.About, &id)
	r, err := e.RunOf(ctx, id)
	var gone *Error
	if errors.As(err, &gone) && gone.Status == 404 || err == nil && r.State != "receiving" {
		j.Done = true
		return nil
	} else if err != nil {
		return err
	}
	p, err := e.Puller(ctx, r)
	if err != nil {
		j.Done = true
		return e.failImport(ctx, id, err)
	}
	p.failures = j.Progress["failures"]
	err = p.work(ctx, j)
	p.client.CloseIdleConnections()
	if p.Staged != nil {
		p.Staged.Close()
	}
	var st *Answered
	if errors.As(err, &st) && st.Code >= 500 {
		if j.Progress["failures"]++; j.Progress["failures"] >= 5 {
			err = Refusing(400, i18n.T("pull.later", "{said} Try again later.", "said", st.text))
		} else {
			err = &Wait{5 * time.Minute, st.text + " The pull tries again in five minutes."}
		}
	} else if errors.As(err, &st) {
		err = &Error{Status: 400, Text: st.text}
	} else if err == nil {
		j.Progress["failures"] = 0
	}
	var wait *Wait
	var said *Error
	switch {
	case errors.As(err, &wait):
		j.Next = e.Now().Add(wait.For)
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
	case err == nil && p.Pause > 0:
		j.Next = e.Now().Add(p.Pause)
	}
	if err == nil {
		_, err = e.db.ExecContext(ctx, `UPDATE import_run SET waiting = '' WHERE id = ? AND waiting <> ''`, id)
	}
	return err
}

func (p *Pulling) work(ctx context.Context, j *Job) error {
	e, id := p.e, p.r.ID
	var described bool
	if err := e.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM import_pull WHERE import_run_id = ?)`, id).Scan(&described); err != nil {
		return err
	}
	var err error
	if p.Staged, err = e.Staging(id, !described && j.Progress["begun"] == 0); err != nil {
		return err
	}
	j.Progress["begun"] = 1
	if err := p.answered(ctx); err != nil {
		return err
	}
	if !described {
		p.Manifest = &bundle.Manifest{Version: bundle.Version, Source: p.r.Source, Name: p.Label + " (" + p.r.Name + ")", At: e.Stamp()}
		if err := p.v.Describe(ctx, p); err != nil {
			return cmp.Or(p.keepAnswers(ctx), err)
		}
		raw, _ := json.Marshal(p.Manifest)
		if err := p.keepSetup(ctx); err != nil {
			return err
		}
		if err := p.forgetAnswers(ctx); err != nil {
			return err
		}
		tx, err := e.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err := tx.ExecContext(ctx, `UPDATE import_run SET manifest = ? WHERE id = ?`, string(raw), id); err != nil {
			return err
		}
		for i, s := range p.steps {
			if _, err := tx.ExecContext(ctx, `INSERT INTO import_pull (import_run_id, step, object, total, position) VALUES (?, ?, ?, ?, ?)`, id, i, s.object, s.total, s.at); err != nil {
				return err
			}
		}
		return tx.Commit()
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
		if object == hold {
			j.Done = true
			_, err := e.db.ExecContext(ctx, `UPDATE import_run SET summary = json_set(summary, '$.held', json('true')) WHERE id = ?`, id)
			return err
		}
		lines, next, done, err := p.v.Page(ctx, p, object, at)
		if err != nil {
			return cmp.Or(p.keepAnswers(ctx), err)
		}
		if err := p.keep(ctx, object, lines); err != nil {
			return err
		}
		if err := p.keepSetup(ctx); err != nil {
			return err
		}
		if err := p.forgetAnswers(ctx); err != nil {
			return err
		}
		fetched := p.Seen
		if p.Seen = 0; fetched == 0 {
			if err := p.Staged.QueryRowContext(ctx, `SELECT count(*) FROM import_row WHERE source_object = ?`, object).Scan(&fetched); err != nil {
				return err
			}
		}
		if _, err := e.db.ExecContext(ctx, `UPDATE import_pull SET position = ?, fetched = ?, is_done = ? WHERE import_run_id = ? AND step = ?`, next, fetched, done, id, step); err != nil {
			return err
		}
		if p.Pause > 0 {
			return nil
		}
	}
	return nil
}

// keep stages lines of an object, with all that came beside them.
func (p *Pulling) keep(ctx context.Context, object string, lines []bundle.Line) error {
	tx, err := p.Staged.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	all := make([]extraLine, 0, len(lines)+len(p.extra))
	for _, l := range lines {
		all = append(all, extraLine{object, l})
	}
	for _, x := range append(all, p.extra...) {
		object, l := x.object, x.line
		if strings.TrimSpace(l.ID) == "" || len(l.ID) > 255 {
			continue
		}
		raw, _ := json.Marshal(l)
		if _, err := tx.ExecContext(ctx, `INSERT INTO import_row (source_object, source_id, content) VALUES (?, ?, ?)
			ON CONFLICT (source_object, source_id) DO UPDATE SET content = excluded.content, state = 'staged', note = ''`, object, l.ID, string(raw)); err != nil {
			return err
		}
		for _, also := range l.Also {
			if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO import_also (source_object, also, source_id) VALUES (?, ?, ?)`, object, also, l.ID); err != nil {
				return err
			}
		}
	}
	p.extra = nil
	return tx.Commit()
}

func (p *Pulling) finish(ctx context.Context) error {
	counts := map[string]int64{}
	// A later pull is told of all there is, and brings what changed.
	Each(ctx, p.e.db, `SELECT object, iif(?, fetched, coalesce(total, fetched)) FROM import_pull WHERE import_run_id = ?`, []any{p.Since != "", p.r.ID}, func(rows *sql.Rows) error {
		var object string
		var n int64
		err := rows.Scan(&object, &n)
		counts[object] = n
		return err
	})
	for i := range p.Manifest.Objects {
		if n, ok := counts[p.Manifest.Objects[i].Name]; ok {
			p.Manifest.Objects[i].Count = n
		}
	}
	p.Manifest.Setup = nil
	if err := Each(ctx, p.Staged, `SELECT tbl, count(*) FROM import_setup GROUP BY tbl`, nil, func(rows *sql.Rows) error {
		var part bundle.SetupPart
		err := rows.Scan(&part.Table, &part.Count)
		p.Manifest.Setup = append(p.Manifest.Setup, part)
		return err
	}); err != nil {
		return err
	}
	raw, _ := json.Marshal(p.Manifest)
	_, err := p.e.db.ExecContext(ctx, `UPDATE import_run SET manifest = ?, state = 'mapping', waiting = '' WHERE id = ? AND state = 'receiving'`, string(raw), p.r.ID)
	return CmpErr(err, p.e.thenTries(ctx, p.r.ID))
}

// Remember keeps what a step learned of the source itself: its people, its objects' fields.
func (p *Pulling) Remember(ctx context.Context) error {
	raw, _ := json.Marshal(p.Manifest)
	_, err := p.e.db.ExecContext(ctx, `UPDATE import_run SET manifest = ? WHERE id = ?`, string(raw), p.r.ID)
	return err
}

// Calls are how many this slice of the pull has made.
func (p *Pulling) Calls() int64 { return p.calls }

// URL is the app's own address, or "" where it has none.
func (p *Pulling) URL() string { return strings.TrimSuffix(p.e.URL, "/") }

// Catalog is what the app has, for a source to name its own things beside.
func (p *Pulling) Catalog() *Catalog { return p.e.Catalog() }

// Total is how many a step will bring, once an earlier step has counted them.
func (p *Pulling) Total(ctx context.Context, step string, n int64) error {
	_, err := p.e.db.ExecContext(ctx, `UPDATE import_pull SET total = ? WHERE import_run_id = ? AND object = ?`, n, p.r.ID, step)
	return err
}

// Hold has the pull wait there, once the steps before it are done, until whoever began it has read what it Tells and goes on.
func (p *Pulling) Hold() { p.Step(hold, nil) }

func (p *Pulling) Tell(ctx context.Context, survey any) error {
	raw, err := json.Marshal(survey)
	if err == nil {
		p.r.Summary.Survey = raw
		_, err = p.e.db.ExecContext(ctx, `UPDATE import_run SET summary = json_set(summary, '$.survey', json(?)) WHERE id = ?`, string(raw), p.r.ID)
	}
	return err
}

// Told reads what the pull told last.
func (p *Pulling) Told(survey any) error { return json.Unmarshal(p.r.Summary.Survey, survey) }

// Chosen is what the person answered, as they went on, to a question of that name.
func (p *Pulling) Chosen(name string) string { return p.r.Summary.Chosen[name] }

// GoOn has a pull that waits carry on, with what the person chose.
// overtaken refuses what a page sends that was opened before somebody else answered.
var overtaken = i18n.T("import.answered", "Somebody has answered since this page was opened. It shows how that stands now.")

func (e *Engine) GoOn(ctx context.Context, v *Viewer, id int64, chosen map[string]string) (*ImportRun, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return nil, err
	}
	if !r.Held {
		return nil, Refusing(409, overtaken)
	}
	raw, _ := json.Marshal(chosen)
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if took, err := tx.ExecContext(ctx, `UPDATE import_run SET summary = json_set(summary, '$.held', json('false'), '$.chosen', json(?)) WHERE id = ? AND summary ->> '$.held'`, string(raw), id); err != nil {
		return nil, err
	} else if n, _ := took.RowsAffected(); n == 0 {
		return nil, Refusing(409, overtaken)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE import_pull SET is_done = 1 WHERE import_run_id = ? AND object = ?`, id, hold); err != nil {
		return nil, err
	}
	if err := e.Queue(ctx, tx, "import_pull", fmt.Sprint(id), e.Now()); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	e.goesOn(id)
	return e.RunOf(ctx, id)
}

// LookAgain has a pull that waits read what is there from the start, as after a project it left out was restored here.
func (e *Engine) LookAgain(ctx context.Context, v *Viewer, id int64) (*ImportRun, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	if _, err := e.RunOf(ctx, id); err != nil {
		return nil, err
	}
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if took, err := tx.ExecContext(ctx, `UPDATE import_run SET summary = json_remove(summary, '$.held', '$.survey') WHERE id = ? AND summary ->> '$.held'`, id); err != nil {
		return nil, err
	} else if n, _ := took.RowsAffected(); n == 0 {
		return nil, Refusing(409, overtaken)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM import_pull WHERE import_run_id = ?`, id); err != nil {
		return nil, err
	}
	if err := e.Queue(ctx, tx, "import_pull", fmt.Sprint(id), e.Now()); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	e.goesOn(id)
	return e.RunOf(ctx, id)
}

func (p *Pulling) Step(object string, total *int64) {
	p.StepAt(object, total, "")
}

func (p *Pulling) StepAt(object string, total *int64, at string) {
	p.steps = append(p.steps, pullStep{object, total, at})
}

func (p *Pulling) Beside(object string, l bundle.Line) {
	p.extra = append(p.extra, extraLine{object, l})
}

func (p *Pulling) Known(ctx context.Context, object, id string) (bool, error) {
	var n int
	err := p.e.db.QueryRowContext(ctx, `SELECT count(*) FROM external_ref WHERE ref = ?`, p.r.Source+":"+object+":"+id).Scan(&n)
	return n > 0, err
}

func (p *Pulling) Object(o bundle.Object) { p.Manifest.Objects = append(p.Manifest.Objects, o) }

func (p *Pulling) Automation(a bundle.Automation) {
	p.Manifest.Automations = append(p.Manifest.Automations, a)
}

func (p *Pulling) Get(ctx context.Context, address string, into any) error {
	return p.ask(ctx, http.MethodGet, address, nil, into)
}

// Ask is a read whose question is too long for an address.
func (p *Pulling) Ask(ctx context.Context, address string, question, into any) error {
	raw, err := json.Marshal(question)
	if err != nil {
		return err
	}
	return p.ask(ctx, http.MethodPost, address, raw, into)
}

func (p *Pulling) ask(ctx context.Context, method, address string, question []byte, into any) error {
	asked := address + " " + string(question)
	p.mu.Lock()
	body, had := p.answers[asked]
	p.mu.Unlock()
	if !had {
		kind := ""
		if question != nil {
			kind = "application/json"
		}
		var err error
		if _, body, err = p.Call(ctx, method, address, question, kind, 32<<20); err != nil {
			return err
		}
		p.mu.Lock()
		p.answers[asked] = body
		p.mu.Unlock()
	}
	return p.Decode(body, into)
}

// atOnce is as many calls as a system minds from one caller.
const atOnce = 5

// Several does some things of a page side by side, and gives the first error of them in their order.
func (p *Pulling) Several(n int, do func(i int) error) error {
	errs, gate := make([]error, n), make(chan struct{}, atOnce)
	var all sync.WaitGroup
	for i := range n {
		all.Go(func() {
			gate <- struct{}{}
			errs[i] = do(i)
			<-gate
		})
	}
	all.Wait()
	return cmp.Or(errs...)
}

func (p *Pulling) Decode(body []byte, into any) error {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(into); err != nil {
		return Refusing(400, i18n.T("pull.answer_unread", "{system} sent an answer {app} can’t read.", "system", p.Label))
	}
	return nil
}

func (p *Pulling) Call(ctx context.Context, method, address string, body []byte, contentType string, most int64) (http.Header, []byte, error) {
	if strings.HasPrefix(address, "/") {
		address = p.base + address
	}
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Host != p.Host || u.User != nil {
		return nil, nil, Refusing(400, i18n.T("pull.elsewhere", "{system} named an address that isn’t its own, so it wasn’t called.", "system", p.Label))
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
		req.Header.Set("User-Agent", "llocal-"+p.e.App)
		req.Header.Set("Accept", "application/json")
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		if !p.bare {
			if err := p.v.Authorise(ctx, p, req); err != nil {
				return nil, nil, err
			}
		}
		resp, err := p.client.Do(req)
		var said *Error
		switch {
		case errors.As(err, &said):
			return nil, nil, Refusing(400, i18n.T("pull.said", "{system}: {said}", "system", p.Label, "said", said.Text))
		case err != nil:
			return nil, nil, &Wait{time.Minute, fmt.Sprintf("%s didn’t answer. The pull carries on in a minute.", p.Label)}
		}
		raw, err := io.ReadAll(io.LimitReader(resp.Body, most+1))
		resp.Body.Close()
		switch {
		case err != nil:
			return nil, nil, &Wait{time.Minute, fmt.Sprintf("%s’s answer was cut off. The pull carries on in a minute.", p.Label)}
		case int64(len(raw)) > most:
			return nil, nil, Refusing(400, i18n.T("pull.answer_big", "{system} sent an answer over {most}, larger than any page is. Nothing more was read.", "system", p.Label, "most", Bytes(most)))
		}
		p.mu.Lock()
		p.Pause, p.calls = max(p.Pause, p.limits(resp.Header)), p.calls+1
		p.mu.Unlock()
		switch code := resp.StatusCode; {
		case code >= 200 && code < 300:
			return resp.Header, raw, nil
		case code >= 300 && code < 400:
			return nil, nil, Refusing(400, i18n.T("pull.redirect", "{system} answered with a redirect elsewhere, which isn’t followed.", "system", p.Label))
		case p.busy != nil && p.busy(code, raw):
			return nil, nil, p.slowed(resp)
		case code == 401 && again == 0 && p.Token != "":
			p.Token = ""
		case code == 401:
			return nil, nil, &keyRefused{Refusing(400, i18n.T("pull.key_refused", "{system} didn’t accept the key. Check it was copied whole and has the access the steps name, or make a new one, then connect again.", "system", p.Label))}
		case code == 429 || code == 503 || code == 403 && bytes.Contains(raw, []byte("REQUEST_LIMIT_EXCEEDED")):
			return nil, nil, p.slowed(resp)
		default:
			return nil, nil, &Answered{code, fmt.Sprintf("%s answered %d to %s.", p.Label, code, u.Path)}
		}
	}
}

// slowed is the wait a system asks for: an hour where it only says that a day's calls are used up.
func (p *Pulling) slowed(resp *http.Response) *Wait {
	wait := map[bool]time.Duration{true: time.Hour, false: 10 * time.Second}[resp.StatusCode == 403]
	if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
		wait = time.Duration(min(s, 86400)) * time.Second
	} else if asked := p.limits(resp.Header); asked > 0 {
		wait = asked
	}
	return &Wait{wait, i18n.T("pull.slow", "{system} asked {app} to slow down: the pull waits for its limit, then carries on.", "system", p.Label).String()}
}

func Optional(err error) error {
	var s *Answered
	if errors.As(err, &s) && (s.Code == 403 || s.Code == 404) {
		return nil
	}
	return err
}

func WholeNum(v any) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(TextOf(v)), 10, 64)
	return n
}

func Counted(n int64) *int64 { return &n }

func (p *Pulling) Grant(ctx context.Context, address string, values url.Values, into any) error {
	p.bare = true
	defer func() { p.bare = false }()
	_, body, err := p.Call(ctx, http.MethodPost, address, []byte(values.Encode()), "application/x-www-form-urlencoded", 1<<20)
	var s *Answered
	if errors.As(err, &s) && s.Code >= 400 && s.Code < 500 {
		return &keyRefused{Refusing(400, i18n.T("pull.client_refused", "{system} refused the key: check the client’s identifier and secret, and that it may use the client credentials flow.", "system", p.Label))}
	} else if err != nil {
		return err
	}
	return p.Decode(body, into)
}
