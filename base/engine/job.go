package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Job is one row of job being worked: a slice of it. What the slice leaves in Progress is
// where the next one starts.
type Job struct {
	ID       int64
	Kind     string
	About    string
	Progress map[string]int64
	// Done: the job is finished, and its row goes. Otherwise it is due again at Next, or at
	// once when Next is zero.
	Done bool
	Next time.Time
	// Stop: an error from this slice is final, and waits for a person.
	Stop bool
}

// slice is how long one slice writes before it lets others in.
const Slice = 150 * time.Millisecond

// JobKinds are the kinds of job there are, each in words.
func (e *Engine) JobKinds() map[string]string {
	kinds := map[string]string{}
	for kind := range e.jobs {
		kinds[kind] = e.jobWords[kind]
	}
	return kinds
}

// Handle makes a kind of job workable: run does one slice of it.
func (e *Engine) Handle(kind string, run func(context.Context, *Job) error) { e.jobs[kind] = run }

// Repeat is a job that puts itself off after each round: queued as the engine starts, unless it is already.
func (e *Engine) Repeat(kind string, run func(context.Context, *Job) error, first func() time.Time) {
	e.jobs[kind] = run
	e.Start(func(ctx context.Context) error {
		_, err := e.db.ExecContext(ctx, `INSERT INTO job (kind, about, run_at) VALUES (?, '', ?) ON CONFLICT (kind, about) DO NOTHING`, kind, first().UTC().Format(Stamp))
		return err
	})
}

func (e *Engine) Tonight() time.Time { return e.Quiet(e.Catalog(), e.Now()) }

func (e *Engine) In(d time.Duration) func() time.Time {
	return func() time.Time { return e.Now().Add(d) }
}

// Queue asks for a job. Asking again for the same kind and about is the same job, started
// again from the beginning, so what the job does is done as asked last: a slice being worked
// keeps none of its progress (Work). One that gave up is tried again at the time asked.
func (e *Engine) Queue(ctx context.Context, q Queryer, kind, about string, at time.Time) error {
	_, err := q.ExecContext(ctx, `INSERT INTO job (kind, about, run_at) VALUES (?, ?, ?) ON CONFLICT (kind, about)
		DO UPDATE SET progress = '{}', lease_ends_at = NULL, tries = 0, run_at = CASE WHEN failed_at IS NOT NULL THEN excluded.run_at ELSE run_at END, failed_at = NULL`,
		kind, about, at.UTC().Format(Stamp))
	return err
}

// quiet is the next quiet hour of the company's night: when work that holds the writer runs.
func (e *Engine) Quiet(c *Catalog, after time.Time) time.Time {
	y, m, d := after.In(c.zone).Date()
	at := time.Date(y, m, d, 3, 0, 0, 0, c.zone)
	if !at.After(after) {
		at = at.AddDate(0, 0, 1)
	}
	return at
}

// Work does one slice of the oldest due job, and says whether there was one. Asking is a
// read: the lease, which takes the writer, is taken only when something is due.
func (e *Engine) Work(ctx context.Context) (bool, error) { return e.work(ctx, 0) }

// WorkOn does one slice of a job now, when it is due and nobody holds it: what a request that
// queued it does after answering, so its person need not wait for the tick.
func (e *Engine) WorkOn(ctx context.Context, id int64) error {
	_, err := e.work(ctx, id)
	return err
}

func (e *Engine) work(ctx context.Context, only int64) (bool, error) {
	now := e.Stamp()
	var due int
	if err := e.db.QueryRowContext(ctx, `SELECT 1 FROM job WHERE failed_at IS NULL AND run_at <= ? AND (lease_ends_at IS NULL OR lease_ends_at < ?) AND ?3 IN (0, id) LIMIT 1`, now, now, only).Scan(&due); err != nil {
		return false, Ignore(err, sql.ErrNoRows)
	}
	j := &Job{Progress: map[string]int64{}}
	var progress string
	var tries int
	lease := e.Now().Add(5 * time.Minute).UTC().Format(Stamp)
	err := e.db.QueryRowContext(ctx, `UPDATE job SET lease_ends_at = ? WHERE id = (SELECT id FROM job WHERE failed_at IS NULL AND run_at <= ?2
		AND (lease_ends_at IS NULL OR lease_ends_at < ?2) AND ?3 IN (0, id) ORDER BY run_at, id LIMIT 1) RETURNING id, kind, about, progress, tries`,
		lease, now, only).Scan(&j.ID, &j.Kind, &j.About, &progress, &tries)
	if err != nil {
		return false, Ignore(err, sql.ErrNoRows)
	}
	json.Unmarshal([]byte(progress), &j.Progress)
	run := e.jobs[j.Kind]
	if run == nil {
		run = func(context.Context, *Job) error {
			j.Stop = true
			return fmt.Errorf("this version does not know the job %q", j.Kind)
		}
	}
	err = run(ctx, j)
	saved, _ := json.Marshal(j.Progress)
	// What follows holds only while the lease does: a job asked for again meanwhile starts over.
	switch {
	case err != nil && (j.Stop || tries >= 4):
		if _, err := e.db.ExecContext(ctx, `UPDATE job SET tries = tries + 1, error = ?, failed_at = ?, lease_ends_at = NULL WHERE id = ? AND lease_ends_at = ?`, err.Error(), now, j.ID, lease); err != nil {
			return true, err
		}
		// What gave up on a field is said on it.
		return true, e.Load(ctx)
	case err != nil:
		_, err = e.db.ExecContext(ctx, `UPDATE job SET tries = tries + 1, error = ?, run_at = ?, lease_ends_at = NULL, progress = ? WHERE id = ? AND lease_ends_at = ?`,
			err.Error(), e.Now().Add(time.Duration(tries+1)*time.Duration(tries+1)*time.Minute).UTC().Format(Stamp), string(saved), j.ID, lease)
		return true, err
	case j.Done:
		_, err = e.db.ExecContext(ctx, `DELETE FROM job WHERE id = ? AND lease_ends_at = ?`, j.ID, lease)
		return true, err
	}
	next := now
	if !j.Next.IsZero() {
		next = j.Next.UTC().Format(Stamp)
	}
	_, err = e.db.ExecContext(ctx, `UPDATE job SET progress = ?, run_at = ?, ran_at = ?, lease_ends_at = NULL, tries = 0, error = '' WHERE id = ? AND lease_ends_at = ?`, string(saved), next, now, j.ID, lease)
	return true, err
}

// soon is how far ahead WorkFor waits for work: a pull waiting seconds on another system's job.
const soon = 10 * time.Second

// WorkFor works due jobs, oldest first, until none is due or the time is up, and answers
// how many slices it did and whether more is due. Work due in a few seconds is waited for.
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

// Tick is llocal's scheduled call: due work for four minutes at most, and a note that it came,
// which is how the CRM knows its schedule runs by itself.
func (e *Engine) Tick(ctx context.Context) (int, bool, error) {
	if _, err := e.db.ExecContext(ctx, `UPDATE company SET ticked_at = ?`, e.Stamp()); err != nil {
		return 0, false, err
	}
	return e.WorkFor(ctx, 4*time.Minute)
}

// RunNow is the tick's work inside an Admin's request, for 20 seconds: before the app is
// live llocal runs no schedules, and nothing else would.
func (e *Engine) RunNow(ctx context.Context, v *Viewer) (int, bool, error) {
	if err := OnlyAdmin(v); err != nil {
		return 0, false, err
	}
	return e.WorkFor(ctx, 20*time.Second)
}

// WorkState is what Setup says of due work: whether the schedule runs it by itself (a tick
// came in the last twenty minutes, the schedule's fifteen and some to spare), when the last came, and what waits.
type WorkState struct {
	ByItself bool    `json:"runs_by_itself"`
	TickedAt *string `json:"ticked_at"` // never, before the app is live
	Due      int     `json:"due"`
	Later    int     `json:"later"`
	GaveUp   int     `json:"gave_up"`
	Kinds    []Kind  `json:"kinds"` // what waits, a line a kind of work
}

// Kind is one kind of work that waits: how many, how many of them are due by the clock Due
// counts with, when it next runs, and when it last did.
type Kind struct {
	What  string  `json:"what"`
	Count int     `json:"count"`
	Due   int     `json:"due"`
	Next  string  `json:"next_at"`
	Ran   *string `json:"ran_at"`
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
	return &s, Each(ctx, e.db, `SELECT kind, count(*), sum(run_at <= ?1), min(run_at), max(ran_at) FROM job WHERE failed_at IS NULL GROUP BY kind ORDER BY min(run_at), kind`, []any{now}, func(rows *sql.Rows) error {
		var k Kind
		var kind string
		err := rows.Scan(&kind, &k.Count, &k.Due, &k.Next, &k.Ran)
		k.What = cmp.Or(jobWords[kind], kind)
		s.Kinds = append(s.Kinds, k)
		return err
	})
}

// Stuck is a job that gave up, as Setup lists it with Retry.
type Stuck struct {
	ID       int64  `json:"id"`
	Kind     string `json:"kind"`
	What     string `json:"what"` // the kind, in words
	About    string `json:"about"`
	Error    string `json:"error"`
	Tries    int    `json:"tries"`
	FailedAt string `json:"failed_at"`
	Clash    *Clash `json:"clash,omitempty"` // a unique field's index: the records that share a value
}

// Clash is why a field can't be made unique: the value two or more records share, and them.
type Clash struct {
	Field   string `json:"field"`
	Plural  string `json:"plural"`
	Value   string `json:"value"`
	Records []Hit  `json:"records"`
}

var jobWords = map[string]string{"index": "Getting a field ready", "drop_field": "Removing a field for good", "drop_object": "Removing an object for good",
	"purge_bin": "Emptying the Recycle Bin", "reindex": "Writing records into search again", "hand_on": "Handing records on", "trim_bell": "Trimming old notifications",
	"sweep_files": "Sweeping away files no record names", "report_send": "Sending a report", "flow_run": "A flow’s run", "flow_clock": "A flow’s clock",
	"trim_runs": "Trimming old flow runs and calls outside", "delivery": "Calling an address outside again", "same_sweep": "Checking for duplicates", "same_merge": "Merging sure duplicates",
	"import_stage": "Reading an import", "import_load": "Loading an import", "import_undo": "Undoing an import", "import_owners": "Giving imported records to people who joined",
	"import_tidy": "Removing an import's upload", "import_pull": "Pulling from another system"}

// GaveUp are the jobs that gave up, newest first, each with its last error. For an Admin.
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

// clash is the first value a unique field's records share, and the records that share it.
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

// RetryJob sets a job that gave up going again, from where it got to. For an Admin.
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
			return Refuse(404, "There's no such job waiting for Retry.")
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

// sliced runs a statement that takes a bounded bite of something, over and over until it
// finds nothing or the slice's time is up. It answers whether nothing is left.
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

// rows counts a table's rows up to most and one more: through q, the transaction a caller
// holds, since a connection the kit opens while one is held waits for it.
func (e *Engine) rows(ctx context.Context, q Queryer, tableName string, most int) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, fmt.Sprintf(`SELECT count(*) FROM (SELECT 1 FROM %s LIMIT %d)`, Ident(tableName), most+1)).Scan(&n)
	return n, err
}

// makeIndex makes the indexes a custom field needs and the file lacks. On a large table
// that is hundreds of milliseconds with the writer held, which is why it is a job.
func (e *Engine) makeIndex(ctx context.Context, j *Job) error {
	id, _ := strconv.ParseInt(j.About, 10, 64)
	f := e.Catalog().FieldByID[id]
	j.Done = true
	if f == nil || f.RemovedAt != "" {
		return nil
	}
	for _, ddl := range indexes(f.Object.Table, f.Column, f.Type == "lookup" || f.Indexed, f.Unique) {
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

// dropField finishes the removal of a field that has been in Setup's bin for 30 days: its
// history, then its values, then its indexes and its column, a slice at a time.
func (e *Engine) dropField(ctx context.Context, j *Job) error {
	id, _ := strconv.ParseInt(j.About, 10, 64)
	f := e.Catalog().FieldByID[id]
	if f == nil || f.RemovedAt == "" {
		j.Done = true
		return nil
	}
	until := time.Now().Add(Slice)
	t, col := Ident(f.Object.Table), Ident(f.Column)
	if done, err := e.Sliced(ctx, until, `DELETE FROM field_history WHERE id IN (SELECT id FROM field_history WHERE field_id = ? LIMIT 500)`, id); err != nil || !done {
		return err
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
	steps := []string{fmt.Sprintf(`UPDATE _list_view SET board_field_id = NULL, layout = 'table' WHERE board_field_id = %d`, id)}
	if f.Column != "" {
		steps = append(steps, "DROP INDEX IF EXISTS "+Ident(f.Object.Table+"__"+f.Column), "DROP INDEX IF EXISTS "+Ident(f.Object.Table+"__"+f.Column+"__u"))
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

// dropObject finishes the removal of a custom object: its records in slices, then its
// table and its rows in the catalog.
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

// purgeBin deletes for good what the Recycle Bin has held for 30 days, a slice at a time:
// for each record first what hangs on it in number, then its registry row, whose foreign
// keys take the rest. What went to the bin with a record goes before it. With nothing left
// it sleeps until the next quiet hour, after the file's own upkeep.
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
			_, err = e.db.ExecContext(ctx, `PRAGMA analysis_limit = 400; PRAGMA optimize; PRAGMA incremental_vacuum(2000);
				INSERT INTO search (search, rank) VALUES ('merge', 500)`)
			return err
		} else if err != nil {
			return err
		}
		for _, bite := range []string{
			`DELETE FROM field_history WHERE id IN (SELECT id FROM field_history WHERE record_id = ?1 LIMIT 500)`,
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
		// A custom lookup is no foreign key: the engine empties it, as the key would have.
		for _, p := range c.Pointing(c.ByID[kind]) {
			if p.Field.Custom {
				if _, err := tx.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET %s = NULL WHERE %[2]s = ?`, Ident(p.Field.Object.Table), Ident(p.Field.Column)), id); err != nil {
					tx.Rollback()
					return err
				}
			}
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

// reindex writes an object's rows in search again, after what is searchable changed.
func (e *Engine) reindex(ctx context.Context, j *Job) error {
	id, _ := strconv.ParseInt(j.About, 10, 64)
	// The catalog as Setup last left it: not one a change has committed and not yet loaded.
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
			j.Progress["after"] = next
		}
		return nil
	})
}

// rateLimited is a system asking to be left alone: the slice stops, and starts again then.
type RateLimited struct{ After time.Duration }

func (r *RateLimited) Error() string { return fmt.Sprintf("asked to wait %s", r.After) }
