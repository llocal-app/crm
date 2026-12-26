package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

type Job struct {
	ID       int64
	Kind     string
	About    string
	Progress map[string]int64
	Done     bool
	Next     time.Time
	Stop     bool
}

const Slice = 150 * time.Millisecond

// apiece is how long a run's texts go on before other work has its turn.
var apiece = Slice

func (e *Engine) JobKinds() map[string]string {
	kinds := map[string]string{}
	for kind := range e.jobs {
		kinds[kind] = e.jobWords[kind]
	}
	return kinds
}

func (e *Engine) Handle(kind string, run func(context.Context, *Job) error) { e.jobs[kind] = run }

// Standing is work that comes round by itself: where it fails it is put off, longer each time, and never given up.
func (e *Engine) Standing(kinds ...string) { e.standing = append(e.standing, kinds...) }

// Falls says in SQL when work that comes round to look next has something to find, NULL being nothing yet: it is asked for
// then, and not each time it could look. The tick still has it look.
func (e *Engine) Falls(kind, when string) { e.falls[kind] = when }

func (e *Engine) Repeat(kind string, run func(context.Context, *Job) error, first func() time.Time) {
	e.jobs[kind] = run
	e.Standing(kind)
	e.Start(func(ctx context.Context) error {
		_, err := e.db.ExecContext(ctx, `INSERT INTO job (kind, about, run_at) VALUES (?, '', ?) ON CONFLICT (kind, about) DO NOTHING`, kind, first().UTC().Format(Stamp))
		return err
	})
}

func (e *Engine) Tonight() time.Time { return e.Quiet(e.Catalog(), e.Now()) }

func (e *Engine) In(d time.Duration) func() time.Time {
	return func() time.Time { return e.Now().Add(d) }
}

func (e *Engine) Queue(ctx context.Context, q Queryer, kind, about string, at time.Time) error {
	defer e.lookNext()
	_, err := q.ExecContext(ctx, `INSERT INTO job (kind, about, run_at) VALUES (?, ?, ?) ON CONFLICT (kind, about)
		DO UPDATE SET progress = '{}', lease_ends_at = NULL, tries = 0, run_at = CASE WHEN failed_at IS NOT NULL THEN excluded.run_at ELSE run_at END, failed_at = NULL`,
		kind, about, at.UTC().Format(Stamp))
	return err
}

func (e *Engine) Quiet(c *Catalog, after time.Time) time.Time {
	y, m, d := after.In(c.zone).Date()
	at := time.Date(y, m, d, 3, 0, 0, 0, c.zone)
	if !at.After(after) {
		at = at.AddDate(0, 0, 1)
	}
	return at
}

// Work does one slice of what is due, and says whether there may be more. That there is none it says only once the runner
// that goes with each write has done too.
func (e *Engine) Work(ctx context.Context) (bool, error) {
	defer e.lookNext()
	if more, err := e.work(ctx, 0); more || err != nil || e.hurried.Load() == 0 {
		return more, err
	}
	e.runner.Lock()
	defer e.runner.Unlock()
	return e.work(ctx, 0)
}

func (e *Engine) WorkOn(ctx context.Context, id int64) error {
	_, err := e.work(ctx, id)
	return err
}

const triesMost = 5

// jobFor is the longest a job goes on: less than its lease, after which another runner may take it up.
var jobFor = 4 * time.Minute

func (e *Engine) work(ctx context.Context, only int64) (bool, error) {
	at := e.hands.open()
	if at == nil {
		return false, nil
	}
	defer e.hands.shut(at)
	now := e.Stamp()
	var due int
	if err := e.db.QueryRowContext(ctx, `SELECT 1 FROM job WHERE failed_at IS NULL AND run_at <= ? AND (lease_ends_at IS NULL OR lease_ends_at < ?) AND ?3 IN (0, id) LIMIT 1`, now, now, only).Scan(&due); err != nil {
		return false, Ignore(err, sql.ErrNoRows)
	}
	j := &Job{Progress: map[string]int64{}}
	var progress, lease string
	var ran sql.NullString
	var tries int
	// A try counts as it is taken: work the app doesn't live through never comes back to say so, and standing work is then taken
	// up again later each time.
	err := e.db.QueryRowContext(ctx, `UPDATE job SET tries = tries + 1, lease_ends_at = strftime('%Y-%m-%dT%H:%M:%SZ', ?1, '+' || iif(kind IN (`+inList(e.standing)+`), max(5, min((tries + 1) * (tries + 1), 60)), 5) || ' minutes')
		WHERE id = (SELECT id FROM job WHERE failed_at IS NULL AND run_at <= ?1 AND (lease_ends_at IS NULL OR lease_ends_at < ?1) AND ?2 IN (0, id) ORDER BY run_at, id LIMIT 1)
		RETURNING id, kind, about, progress, tries, lease_ends_at, ran_at`, now, only).Scan(&j.ID, &j.Kind, &j.About, &progress, &tries, &lease, &ran)
	if err != nil {
		return false, Ignore(err, sql.ErrNoRows)
	}
	tries -= e.hands.take(at, j.ID, lease)
	standing := slices.Contains(e.standing, j.Kind)
	json.Unmarshal([]byte(progress), &j.Progress)
	run := e.jobs[j.Kind]
	if run == nil {
		run = func(context.Context, *Job) error {
			j.Stop = true
			return fmt.Errorf("this version does not know the job %q", j.Kind)
		}
	}
	lost := i18n.T("job.lost", "The app stopped each of the {n} times this was tried.", "n", triesMost)
	if tries > triesMost && !standing {
		j.Stop = true
		err = Refusing(500, lost)
		if j.Kind == "flow_run" {
			if failed := e.lostRun(ctx, j, err.Error()); failed != nil {
				e.hands.said(j.ID, failed)
				return true, failed
			}
		}
	} else {
		if tries > triesMost {
			e.keepsFailing(ctx, j, ran.String, lost.String())
		}
		during, over := context.WithTimeout(context.WithValue(ctx, atHand{}, at), jobFor)
		err = trying(func() error { return run(during, j) })
		over()
	}
	ctx = context.WithoutCancel(ctx)
	saved, _ := json.Marshal(j.Progress)
	ends := func(query string, args ...any) error {
		_, err := e.db.ExecContext(ctx, query+` WHERE id = ? AND lease_ends_at = ?`, append(args, j.ID, e.hands.leased(at))...)
		e.hands.said(j.ID, err)
		return err
	}
	switch {
	case err != nil && (j.Stop || tries >= triesMost && !standing):
		if err := ends(`UPDATE job SET error = ?, failed_at = ?, tries = ?, lease_ends_at = NULL`, err.Error(), now, tries); err != nil {
			return true, err
		}
		return true, e.Load(ctx)
	case err != nil:
		if tries >= triesMost {
			e.keepsFailing(ctx, j, ran.String, err.Error())
		}
		return true, ends(`UPDATE job SET error = ?, run_at = ?, tries = ?, lease_ends_at = NULL, progress = ?`,
			err.Error(), e.Now().Add(time.Duration(min(tries*tries, 60))*time.Minute).UTC().Format(Stamp), tries, string(saved))
	case j.Done:
		return true, ends(`DELETE FROM job`)
	}
	next := now
	if !j.Next.IsZero() {
		next = j.Next.UTC().Format(Stamp)
	}
	return true, ends(`UPDATE job SET progress = ?, run_at = ?, ran_at = ?, lease_ends_at = NULL, tries = 0, error = ''`, string(saved), next, now)
}

// keepsFailing tells the Admins, once until it works again, of standing work that fails each time.
func (e *Engine) keepsFailing(ctx context.Context, j *Job, since, why string) {
	said := i18n.T("job.put_off", "{why} It is tried again, an hour later at the most.", "why", why)
	body, _ := json.Marshal(map[string]any{"flow": FlowNews{Did: "work", Name: cmp.Or(e.jobWords[j.Kind], j.Kind), Page: "/setup/flows/work", Why: said.String(), Said: &said}})
	if err := e.Write(ctx, nil, func(w *Work) error {
		people, err := w.admins()
		for _, p := range people {
			if err == nil {
				err = w.ring(p, "failed_job", nil, nil, fmt.Sprint("job:", j.ID, ":", since), string(body), true)
			}
		}
		return err
	}); err != nil {
		log.Printf("telling that work keeps failing: %v", err)
	}
}

// hands are the jobs this app is at work on, and the tries of each that ended here and couldn't be written down.
type hands struct {
	stopping atomic.Bool
	mu       sync.Mutex
	at       map[*inHand]bool
	unsaid   map[int64]int
}

type inHand struct {
	id     int64
	lease  string
	called atomic.Bool // it called somebody outside, who may have done what was asked
}

type atHand struct{}

// open has a job's place kept before it is taken up, so that none is as the app stops: nil once it does.
func (h *hands) open() *inHand {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stopping.Load() {
		return nil
	}
	at := &inHand{}
	h.at[at] = true
	return at
}

func (h *hands) shut(at *inHand) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.at, at)
}

func (h *hands) take(at *inHand, id int64, lease string) (unsaid int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	at.id, at.lease = id, lease
	return h.unsaid[id]
}

func (h *hands) leased(at *inHand) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return at.lease
}

func (h *hands) said(id int64, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err != nil {
		h.unsaid[id]++
	} else {
		delete(h.unsaid, id)
	}
}

func (h *hands) busy() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.at) > 0
}

// Outward is said before anybody outside is called: work that did so isn't as good as never begun where the app stops during it.
func Outward(ctx context.Context) {
	if at, is := ctx.Value(atHand{}).(*inHand); is {
		at.called.Store(true)
	}
}

// Stop is for an app that was asked to stop: it takes up no more work, and waits so long for what it is at. What isn't done by
// then counts as no try and is due again at once, unless it called somebody outside: that try stands, or it would never end.
func (e *Engine) Stop(within time.Duration) error {
	h := &e.hands
	h.mu.Lock()
	h.stopping.Store(true)
	h.mu.Unlock()
	for until := time.Now().Add(within); h.busy() && time.Now().Before(until); {
		time.Sleep(10 * time.Millisecond)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.at) == 0 {
		return nil
	}
	// Its own way into the database: what is at work may hold the other.
	db, err := sql.Open("sqlite", e.file+"?_pragma=busy_timeout(1000)")
	if err != nil {
		return err
	}
	defer db.Close()
	again := e.Now().Add(soon).UTC().Format(Stamp)
	for at := range h.at {
		if at.id == 0 || at.called.Load() {
			continue
		}
		if _, err := db.Exec(`UPDATE job SET tries = max(tries - 1, 0), lease_ends_at = ? WHERE id = ? AND lease_ends_at = ?`, again, at.id, at.lease); err != nil {
			return err
		}
		at.lease = again
	}
	return nil
}

// trying has a crash be the job's own failure, told and tried again as any other, or it would take the app with it.
func trying(do func() error) (err error) {
	defer func() {
		if crash := recover(); crash != nil {
			log.Printf("due work: %v\n%s", crash, debug.Stack())
			err = fmt.Errorf("it broke off: %v", crash)
		}
	}()
	return do()
}

const soon = 10 * time.Second

func (e *Engine) WorkFor(ctx context.Context, d time.Duration) (worked int, more bool, err error) {
	until := time.Now().Add(d)
	for waited := false; time.Now().Before(until); {
		if more, err = e.Work(ctx); err != nil {
			return worked, false, err
		} else if more {
			worked, waited = worked+1, false
			continue
		}
		var next sql.NullString
		if err := e.db.QueryRowContext(ctx, `SELECT min(max(run_at, coalesce(lease_ends_at, ''))) FROM job WHERE failed_at IS NULL`).Scan(&next); err != nil {
			return worked, false, err
		}
		at, _ := time.Parse(Stamp, next.String)
		wait := max(at.Sub(e.Now()), 0) + 10*time.Millisecond
		if waited || !next.Valid || wait > soon || time.Now().Add(wait).After(until) {
			return worked, false, nil
		}
		e.Sleep(wait)
		waited = true
	}
	return worked, true, nil
}

const hurryFor = 2 * time.Second

// aMoment is how long what is told at once is gathered, before it leaves as one letter.
const aMoment = time.Second

// AtOnce has what a write leaves due done right after it. What takes longer, or is due later, is the tick's, or that of
// whoever hears of it by Due.
func (e *Engine) AtOnce() {
	e.hurries = true
	e.lookNext()
}

// lookNext tells when work falls due next, once a second at most however much is written.
func (e *Engine) lookNext() {
	if !e.hurries || !e.looks.CompareAndSwap(false, true) {
		return
	}
	go func() {
		e.Sleep(aMoment)
		e.looks.Store(false)
		at, err := e.NextDue(context.Background())
		if err != nil {
			if !e.hands.stopping.Load() {
				log.Printf("looking when work falls due: %v", err)
			}
			return
		}
		e.Due(at)
	}()
}

func (e *Engine) NextDueSQL() string {
	when := "run_at"
	for kind, falls := range e.falls {
		when = fmt.Sprintf("iif(kind = '%s', (%s), %s)", kind, falls, when)
	}
	return `SELECT min(at) FROM (SELECT max(run_at, coalesce(lease_ends_at, ''), ` + when + `) AS at FROM job WHERE failed_at IS NULL ORDER BY run_at LIMIT 50)`
}

// NextDue is when the work that falls due next does. What another is at has until its lease ends.
func (e *Engine) NextDue(ctx context.Context) (time.Time, error) {
	var at sql.NullString
	if err := e.db.QueryRowContext(ctx, e.NextDueSQL()).Scan(&at); err != nil {
		return time.Time{}, err
	} else if !at.Valid {
		return e.Now().Add(24 * time.Hour), nil
	}
	return time.Parse(Stamp, at.String)
}

// hurry does what is due, one runner at a time: a write made meanwhile has it look again.
func (e *Engine) hurry() {
	if !e.hurries || e.hurried.Add(1) > 1 {
		return
	}
	go func() {
		e.runner.Lock()
		defer e.runner.Unlock()
		defer func() {
			if crash := recover(); crash != nil {
				e.hurried.Store(0)
				log.Printf("due work: %v\n%s", crash, debug.Stack())
			}
		}()
		for {
			seen, until := e.hurried.Load(), time.Now().Add(hurryFor)
			for more := true; more && time.Now().Before(until); {
				var err error
				if more, err = e.work(context.Background(), 0); err != nil {
					log.Printf("due work: %v", err)
				}
			}
			if e.hurried.Add(-seen) == 0 {
				e.lookNext()
				return
			}
		}
	}()
}

// goesOn tells the pages that show a move what was done to it elsewhere, and has it go on with no page open until it waits for
// somebody, ends or fails. Where the app stops first, the tick goes on with it.
func (e *Engine) goesOn(run int64) {
	e.Changed(Event{Object: importRun, ID: run})
	if !e.hurries || e.going.Add(1) > 1 {
		return
	}
	go func() {
		for {
			seen := e.going.Load()
			for e.Exists(context.Background(), e.db, `SELECT 1 FROM job WHERE kind IN ('import_pull', 'import_stage', 'import_try', 'import_load', 'import_undo') AND failed_at IS NULL AND run_at <= ?`, e.Now().Add(soon).UTC().Format(Stamp)) == nil {
				// Another at work on it, as an open page is, has its slice for a moment.
				if worked, _, err := e.WorkFor(context.Background(), time.Minute); err != nil {
					log.Printf("a move under way: %v", err)
					break
				} else if worked == 0 {
					e.Sleep(time.Second)
				}
			}
			if e.going.Add(-seen) == 0 {
				return
			}
		}
	}()
}

// later looks again once a moment has passed.
func (e *Engine) later() {
	if e.hurries {
		go func() {
			e.Sleep(aMoment + 10*time.Millisecond)
			e.hurry()
		}()
	}
}

func (e *Engine) Tick(ctx context.Context) (int, bool, error) {
	if _, err := e.db.ExecContext(ctx, `UPDATE company SET ticked_at = ?`, e.Stamp()); err != nil {
		return 0, false, err
	}
	return e.WorkFor(ctx, 4*time.Minute)
}

func (e *Engine) RunNow(ctx context.Context, v *Viewer) (int, bool, error) {
	if err := OnlyAdmin(v); err != nil {
		return 0, false, err
	}
	return e.WorkFor(ctx, 20*time.Second)
}

type WorkState struct {
	ByItself bool    `json:"runs_by_itself"`
	TickedAt *string `json:"ticked_at"`
	Due      int     `json:"due"`
	Later    int     `json:"later"`
	GaveUp   int     `json:"gave_up"`
	Kinds    []Kind  `json:"kinds"`
}

type Kind struct {
	What  string  `json:"what"`
	Count int     `json:"count"`
	Due   int     `json:"due"`
	Next  string  `json:"next_at"`
	Ran   *string `json:"ran_at"`
	Error string  `json:"error,omitempty"` // of work that keeps failing, and is put off
}

func (e *Engine) WorkState(ctx context.Context, v *Viewer) (*WorkState, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	var s WorkState
	now := e.Stamp()
	err := e.db.QueryRowContext(ctx, `SELECT (SELECT ticked_at FROM company), (SELECT count(*) FROM job WHERE failed_at IS NULL AND run_at <= ?1),
		(SELECT count(*) FROM job WHERE failed_at IS NULL AND run_at > ?1), (SELECT count(*) FROM job WHERE failed_at IS NOT NULL)`, now).Scan(&s.TickedAt, &s.Due, &s.Later, &s.GaveUp)
	if err != nil {
		return nil, err
	}
	if s.TickedAt != nil {
		at, _ := time.Parse(Stamp, *s.TickedAt)
		s.ByItself = e.Now().Sub(at) < 20*time.Minute
	}
	s.Kinds = []Kind{}
	return &s, Each(ctx, e.db, `SELECT kind, count(*), sum(run_at <= ?1), min(run_at), max(ran_at), max(iif(tries >= ?2, error, '')) FROM job WHERE failed_at IS NULL GROUP BY kind ORDER BY min(run_at), kind`, []any{now, triesMost}, func(rows *sql.Rows) error {
		var k Kind
		var kind string
		err := rows.Scan(&kind, &k.Count, &k.Due, &k.Next, &k.Ran, &k.Error)
		k.What = cmp.Or(e.jobWords[kind], kind)
		s.Kinds = append(s.Kinds, k)
		return err
	})
}

type Stuck struct {
	ID       int64  `json:"id"`
	Kind     string `json:"kind"`
	What     string `json:"what"`
	About    string `json:"about"`
	Error    string `json:"error"`
	Tries    int    `json:"tries"`
	FailedAt string `json:"failed_at"`
	Clash    *Clash `json:"clash,omitempty"`
}

type Clash struct {
	Field   string `json:"field"`
	Plural  string `json:"plural"`
	Value   string `json:"value"`
	Records []Hit  `json:"records"`
}

var jobWords = map[string]string{"index": "Getting a field ready", "drop_field": "Removing a field for good", "drop_object": "Removing an object for good",
	"purge_bin": "Emptying the Recycle Bin", "learn": "Counting what the indexes hold", "reindex": "Writing records into search again", hiding: "Writing records into search again", "hand_on": "Handing records on", "even_rank": "Evening out the order of records", "trim_bell": "Trimming old notifications",
	"sweep_files": "Sweeping away files no record names", "report_send": "Sending a report", "flow_run": "A flow’s run", setUp: "Starting flows on a change to the settings", "flow_clock": "A flow’s clock", "flow_check": "Checking that flows can still run",
	"trim_runs": "Trimming old flow runs and calls outside", "delivery": "Calling an address outside again", "same_sweep": "Checking for duplicates", "same_merge": "Merging sure duplicates",
	"import_stage": "Reading an import", "import_try": "Checking an import", "import_load": "Loading an import", "import_undo": "Undoing an import", "import_owners": "Giving imported records to people who joined",
	"import_tidy": "Removing an import's upload", "import_pull": "Pulling from another system", "send_mail": "Sending mail", "bond_news": "Telling a linked app", "card_news": "Telling an app that shows our records", "bond_trim": "Clearing away what is linked no more", "send_push": "Telling people’s devices"}

func (e *Engine) GaveUp(ctx context.Context, v *Viewer) ([]Stuck, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	out := []Stuck{}
	err := Each(ctx, e.db, `SELECT id, kind, about, error, tries, failed_at FROM job WHERE failed_at IS NOT NULL ORDER BY failed_at DESC, id DESC LIMIT 200`, nil, func(rows *sql.Rows) error {
		var s Stuck
		err := rows.Scan(&s.ID, &s.Kind, &s.About, &s.Error, &s.Tries, &s.FailedAt)
		s.What = e.jobWords[s.Kind]
		if s.What == "" {
			s.What = s.Kind
		}
		out = append(out, s)
		return err
	})
	for i := range out {
		if err == nil && out[i].Kind == "index" {
			out[i].Clash, err = e.clash(ctx, out[i].About)
		}
	}
	return out, err
}

func (e *Engine) clash(ctx context.Context, about string) (*Clash, error) {
	id, _ := strconv.ParseInt(about, 10, 64)
	f := e.Catalog().FieldByID[id]
	if f == nil || !f.Unique || f.RemovedAt != "" {
		return nil, nil
	}
	t, col := Ident(f.Object.Table), Ident(f.Column)
	c := &Clash{Field: f.Label, Plural: strings.ToLower(f.Object.Plural)}
	err := e.db.QueryRowContext(ctx, fmt.Sprintf(`SELECT CAST(%s AS TEXT) FROM %s WHERE %s IS NOT NULL GROUP BY %s HAVING count(*) > 1 LIMIT 1`, col, t, col, col)).Scan(&c.Value)
	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	err = Each(ctx, e.db, fmt.Sprintf(`SELECT r.id, r.name FROM %s x JOIN record r ON r.id = x.id WHERE CAST(x.%s AS TEXT) = ? ORDER BY r.id LIMIT 5`, t, col), []any{c.Value}, func(rows *sql.Rows) error {
		h := Hit{Object: f.Object.Name}
		c.Records = append(c.Records, h)
		return rows.Scan(&c.Records[len(c.Records)-1].ID, &c.Records[len(c.Records)-1].Name)
	})
	return c, err
}

func (e *Engine) RetryJob(ctx context.Context, v *Viewer, id int64) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	return e.Write(ctx, v, func(w *Work) error {
		res, err := w.Tx.ExecContext(w.Ctx, `UPDATE job SET failed_at = NULL, tries = 0, error = '', run_at = ?, lease_ends_at = NULL WHERE id = ? AND failed_at IS NOT NULL`, w.Now, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return Refusing(404, i18n.T("job.none", "There's no such job waiting for Retry."))
		}
		return nil
	})
}

func Ignore(err, what error) error {
	if err == what {
		return nil
	}
	return err
}

func (e *Engine) Sliced(ctx context.Context, until time.Time, query string, args ...any) (bool, error) {
	for {
		res, err := e.db.ExecContext(ctx, query, args...)
		if err != nil {
			return false, fmt.Errorf("%w: %s", err, query)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return true, nil
		}
		if time.Now().After(until) {
			return false, nil
		}
	}
}

func (e *Engine) rows(ctx context.Context, q Queryer, tableName string, most int) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, fmt.Sprintf(`SELECT count(*) FROM (SELECT 1 FROM %s LIMIT %d)`, Ident(tableName), most+1)).Scan(&n)
	return n, err
}

func (e *Engine) makeIndex(ctx context.Context, j *Job) error {
	id, _ := strconv.ParseInt(j.About, 10, 64)
	f := e.Catalog().FieldByID[id]
	j.Done = true
	if f == nil || f.RemovedAt != "" {
		return nil
	}
	for _, ddl := range indexes(f.Object.Table, f.Column, f.indexed(), f.Unique) {
		if _, err := e.db.ExecContext(ctx, ddl); err != nil && strings.Contains(err.Error(), "UNIQUE") {
			j.Done, j.Stop = false, true
			return fmt.Errorf("Two %s have the same %s, so it can't be made unique yet. Change one of them, then try again.", strings.ToLower(f.Object.Plural), f.Label)
		} else if err != nil {
			j.Done = false
			return err
		}
	}
	return e.Load(ctx)
}

func (e *Engine) dropField(ctx context.Context, j *Job) error {
	id, _ := strconv.ParseInt(j.About, 10, 64)
	f := e.Catalog().FieldByID[id]
	if f == nil || f.RemovedAt == "" {
		j.Done = true
		return nil
	}
	until := time.Now().Add(Slice)
	t, col := Ident(f.Object.Table), Ident(f.Column)
	for _, past := range []string{"field_history", "field_span"} {
		if done, err := e.Sliced(ctx, until, `DELETE FROM `+past+` WHERE id IN (SELECT id FROM `+past+` WHERE field_id = ? LIMIT 500)`, id); err != nil || !done {
			return err
		}
	}
	if f.Worded() {
		for _, table := range []string{"text_stem", "text_start"} {
			if done, err := e.Sliced(ctx, until, fmt.Sprintf(`DELETE FROM %s WHERE rowid IN (SELECT s.rowid FROM %s t JOIN %[1]s s ON s.rowid = t.id * %[3]d + %[4]d LIMIT 500)`, table, t, places, id)); err != nil || !done {
				return err
			}
		}
	}
	if f.Column != "" {
		empty := fmt.Sprintf(`UPDATE %s SET %s = NULL WHERE id IN (SELECT id FROM %[1]s WHERE %[2]s IS NOT NULL LIMIT 500)`, t, col)
		if f.Type == "checkbox" {
			empty = fmt.Sprintf(`UPDATE %s SET %s = 0 WHERE id IN (SELECT id FROM %[1]s WHERE %[2]s <> 0 LIMIT 500)`, t, col)
		}
		if done, err := e.Sliced(ctx, until, empty); err != nil || !done {
			return err
		}
	}
	// Dropping a column rewrites every row, so on a large table it is renamed and left, empty.
	n, err := e.rows(ctx, e.db, f.Object.Table, DropRows)
	if err != nil {
		return err
	}
	e.SettingUp.Lock()
	defer e.SettingUp.Unlock()
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	steps := []string{fmt.Sprintf(`UPDATE _list_view SET board_field_id = NULL, layout = 'table' WHERE board_field_id = %d`, id), fmt.Sprintf(`UPDATE _list_view SET group_field_id = NULL WHERE group_field_id = %d`, id)}
	if f.Column != "" {
		steps = append(steps, unlinking(f.Object.Table, f.Column)...)
		if err := Each(ctx, tx, `SELECT m.name FROM sqlite_schema m JOIN pragma_index_info(m.name) i WHERE m.type = 'index' AND m.tbl_name = ? AND i.name = ? AND m.sql IS NOT NULL`,
			[]any{f.Object.Table, f.Column}, func(rows *sql.Rows) error {
				var name string
				err := rows.Scan(&name)
				steps = append(steps, "DROP INDEX "+Ident(name))
				return err
			}); err != nil {
			return err
		}
		if n < DropRows {
			steps = append(steps, fmt.Sprintf(`ALTER TABLE %s DROP COLUMN %s`, t, col))
		} else {
			steps = append(steps, fmt.Sprintf(`ALTER TABLE %s RENAME COLUMN %s TO %s`, t, col, Ident(fmt.Sprintf("gone_%d__c", id))))
		}
	}
	for _, step := range append(steps, fmt.Sprintf(`DELETE FROM _field WHERE id = %d`, id)) {
		if _, err := tx.ExecContext(ctx, step); err != nil {
			return fmt.Errorf("%w: %s", err, step)
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	j.Done = true
	return e.Load(ctx)
}

func (e *Engine) dropObject(ctx context.Context, j *Job) error {
	id, _ := strconv.ParseInt(j.About, 10, 64)
	o := e.Catalog().ByID[id]
	if o == nil || o.RemovedAt == "" {
		j.Done = true
		return nil
	}
	if done, err := e.Sliced(ctx, time.Now().Add(Slice), `DELETE FROM record WHERE id IN (SELECT id FROM record WHERE object_id = ? LIMIT 100)`, id); err != nil || !done {
		return err
	}
	e.SettingUp.Lock()
	defer e.SettingUp.Unlock()
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, step := range []string{"DROP TABLE IF EXISTS " + Ident(o.Table), fmt.Sprintf(`DELETE FROM pipeline WHERE object_id = %d`, id),
		fmt.Sprintf(`UPDATE _object SET parent_field_id = NULL WHERE id = %d`, id), fmt.Sprintf(`DELETE FROM _object WHERE id = %d`, id)} {
		if _, err := tx.ExecContext(ctx, step); err != nil {
			return fmt.Errorf("%w: %s", err, step)
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	j.Done = true
	return e.Load(ctx)
}

func (e *Engine) purgeBin(ctx context.Context, j *Job) error {
	c := e.Catalog()
	until := time.Now().Add(Slice)
	cutoff := e.Now().AddDate(0, 0, -30).UTC().Format(Stamp)
	if _, err := e.db.ExecContext(ctx, `DELETE FROM item_bin WHERE deleted_at <= ?`, cutoff); err != nil {
		return err
	}
	for time.Now().Before(until) {
		var id, kind int64
		err := e.db.QueryRowContext(ctx, `SELECT id, object_id FROM record WHERE deleted_at IS NOT NULL AND deleted_at <= ? ORDER BY deleted_with_id IS NULL, id LIMIT 1`, cutoff).Scan(&id, &kind)
		if err == sql.ErrNoRows {
			j.Next = e.Quiet(c, e.Now())
			_, err = e.db.ExecContext(ctx, `PRAGMA incremental_vacuum(2000);
				INSERT INTO search (search, rank) VALUES ('merge', 500);
				INSERT INTO text_stem (text_stem, rank) VALUES ('merge', 500); INSERT INTO text_start (text_start, rank) VALUES ('merge', 500)`)
			return err
		} else if err != nil {
			return err
		}
		for _, bite := range []string{
			`DELETE FROM field_history WHERE id IN (SELECT id FROM field_history WHERE record_id = ?1 LIMIT 500)`,
			`DELETE FROM field_span WHERE id IN (SELECT id FROM field_span WHERE record_id = ?1 LIMIT 500)`,
			`DELETE FROM conversation_link WHERE (conversation_id, record_id) IN (SELECT conversation_id, record_id FROM conversation_link WHERE record_id = ?1 LIMIT 500)`,
			`DELETE FROM record_link WHERE (record_id, related_id) IN (SELECT record_id, related_id FROM record_link WHERE record_id = ?1 OR related_id = ?1 LIMIT 500)`,
		} {
			if done, err := e.Sliced(ctx, until, bite, id); err != nil || !done {
				return err
			}
		}
		tx, err := e.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if err := c.Forget(ctx, tx, c.ByID[kind], id); err != nil {
			tx.Rollback()
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM record WHERE id = ?`, id); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// hiding writes an object's records into search again without a field that was hidden from somebody.
const hiding = "hide"

func (e *Engine) reindex(ctx context.Context, j *Job) error {
	id, _ := strconv.ParseInt(j.About, 10, 64)
	// Not a catalog a change has committed and not yet loaded.
	e.SettingUp.Lock()
	o := e.Catalog().ByID[id]
	e.SettingUp.Unlock()
	if o == nil || !o.Stored() {
		j.Done = true
		return nil
	}
	until := time.Now().Add(Slice)
	return e.Write(ctx, nil, func(w *Work) error {
		for time.Now().Before(until) {
			var next int64
			if err := w.Tx.QueryRowContext(ctx, `SELECT id FROM record WHERE object_id = ? AND id > ? ORDER BY id LIMIT 1`, id, j.Progress["after"]).Scan(&next); err != nil {
				j.Done = err == sql.ErrNoRows
				return Ignore(err, sql.ErrNoRows)
			}
			row, err := w.Row(o, next, "")
			if err != nil {
				return err
			}
			if err := w.index(o, next, Str(row["_name"]), row); err != nil {
				return err
			}
			if err := w.words(o, next, o.Fields, row); err != nil {
				return err
			}
			if err := w.Replay(o.Name, next); err != nil {
				return err
			}
			j.Progress["after"] = next
		}
		return nil
	})
}

// RateLimited is a system that asks to be left a while, and why where it is worth saying.
type RateLimited struct {
	After  time.Duration
	Why    string
	NoName bool // nothing answers to the server's name, which may be mistyped
}

func (r *RateLimited) Error() string { return cmp.Or(r.Why, fmt.Sprintf("asked to wait %s", r.After)) }
