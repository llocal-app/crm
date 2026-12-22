package engine

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/llocal-app/crm/base/bundle"
	"github.com/llocal-app/crm/dataexport"
)

// The move. Every way in (a bundle, a spreadsheet, and later a pull from another system) is
// one road: rows are staged as they were, in a file of the run's own; mapped onto the
// catalog; loaded as jobs through the same writes a person's save makes, so access, rules,
// approvals, roll-ups, scores and search end as they would; and checked against what the
// source said it had. docs/SCHEMA.md's Import section is its specification, docs/IMPORT.md the bundle's.

const (
	// ImportMost is the largest upload the CRM takes, and ImportPieceMost the largest piece.
	ImportMost      = 4 << 30
	ImportPieceMost = 8 << 20
	undoDays        = 14
	importSlice     = 400 * time.Millisecond
	stageSlice      = 3 * time.Second
)

// stagingSQL makes a run's staging file: docs/SCHEMA.md's sql import block, held to it by a test.
const stagingSQL = `-- kit: other_database: each move's own staging file, never app.db
CREATE TABLE import_row (
  id             INTEGER PRIMARY KEY,
  source_object  TEXT NOT NULL,
  source_id      TEXT NOT NULL,
  content        TEXT NOT NULL,
  state          TEXT NOT NULL DEFAULT 'staged' CHECK (state IN ('staged', 'made', 'updated', 'unchanged', 'merged', 'skipped', 'refused')),
  note           TEXT NOT NULL DEFAULT '',
  record_id      INTEGER,
  is_waiting     INTEGER NOT NULL DEFAULT 0 CHECK (is_waiting IN (0, 1)),
  empty_lookups  INTEGER NOT NULL DEFAULT 0,
  changed        TEXT NOT NULL DEFAULT '',
  wants          TEXT NOT NULL DEFAULT '',
  UNIQUE (source_object, source_id)
) STRICT;
CREATE INDEX import_row_state  ON import_row (state);
CREATE INDEX import_row_object ON import_row (source_object, id);
CREATE INDEX import_row_wait   ON import_row (source_object, id) WHERE is_waiting = 1;
CREATE TABLE setup_id (
  tbl  TEXT NOT NULL,
  old  INTEGER NOT NULL,
  new  INTEGER NOT NULL,
  PRIMARY KEY (tbl, old)
) STRICT, WITHOUT ROWID;
CREATE TABLE setup_fix (
  tbl  TEXT NOT NULL,
  new  INTEGER NOT NULL,
  col  TEXT NOT NULL,
  ref  INTEGER NOT NULL,
  PRIMARY KEY (tbl, new, col)
) STRICT, WITHOUT ROWID;
CREATE TABLE setup_count (
  tbl  TEXT PRIMARY KEY,
  n    INTEGER NOT NULL DEFAULT 0
) STRICT, WITHOUT ROWID;`

// ImportRun is one move: its upload, its staging, its loads and its check.
type ImportRun struct {
	ID         int64   `json:"id"`
	Kind       string  `json:"kind"`
	Source     string  `json:"source"`
	Name       string  `json:"file_name"`
	State      string  `json:"state"` // receiving, mapping, ready (a trial ran), loading, checking, done, failed, undone
	DryRun     bool    `json:"is_dry_run"`
	FlowsOn    bool    `json:"has_flows_on"`
	Received   int64   `json:"received_bytes"`
	Total      int64   `json:"total_bytes"`
	Error      string  `json:"error,omitempty"`
	StartedAt  string  `json:"started_at"`
	StartedBy  *int64  `json:"started_by"`
	FinishedAt *string `json:"finished_at"`
	// Reading: the whole upload is here and being staged. Undoing: Undo is under way.
	Reading  bool   `json:"is_reading,omitempty"`
	Undoing  bool   `json:"is_undoing,omitempty"`
	UndoBy   string `json:"undo_until,omitempty"` // the last day Undo can be asked for
	Progress *Tally `json:"progress,omitempty"`   // while it stages or loads: rows by what became of them
	// Phase is what a load is doing now: records, links (the lookups the first pass left),
	// files, or setup. Once it checks, its state says so.
	Phase string `json:"phase,omitempty"`
	// Tried: a trial of this run's mapping, as it stands, has run. StuckJob: its work gave up
	// part-way, and is the job that waits to be tried again.
	Tried    bool   `json:"is_tried,omitempty"`
	StuckJob int64  `json:"stuck_job,omitempty"`
	FailedIn string `json:"failed_in,omitempty"` // of a run that failed: receiving, loading or checking
	// KeyRefused: a pull that failed because the system no longer takes its key, so only a new one goes on.
	KeyRefused bool   `json:"is_key_refused,omitempty"`
	Line       string `json:"line,omitempty"` // the check's line, or the trial's
	Undone     *Undid `json:"undo,omitempty"` // what Undo did
	// A pull from another system: how far each object has come (empty while it reads what is
	// there, null for a file or a pull that ended), why it waits, what it pulls changes since,
	// and whether its key is still kept (removed when the move is finished).
	Pulled   []PullStep `json:"pulled"`
	Waiting  string     `json:"waiting,omitempty"`
	Since    *string    `json:"since_at,omitempty"`
	HasToken bool       `json:"has_token,omitempty"`
	// IsPull says it came from a connection rather than a file; From is what people call the
	// system it came from, when it says ("Salesforce").
	IsPull bool   `json:"is_pull,omitempty"`
	From   string `json:"from,omitempty"`

	conn     int64
	manifest bundle.Manifest
	summary  Summary
}

// Tally is how many rows of a run are which. Of and Done count them by what the mapping makes
// of them, once there is one: records are counted apart from activities and files, as the
// check counts them, so a figure while it loads is the figure at its end.
type Tally struct {
	Rows      int64 `json:"rows"`
	Staged    int64 `json:"staged"`
	Made      int64 `json:"made"`
	Updated   int64 `json:"updated"`
	Unchanged int64 `json:"unchanged"`
	Merged    int64 `json:"merged"`
	Skipped   int64 `json:"skipped"`
	Refused   int64 `json:"refused"`
	Files     int64 `json:"files,omitempty"`
	Of        Kinds `json:"of"`
	Done      Kinds `json:"done"`
}

// Kinds are counts of what a move brings, by kind: records of objects, activities on
// timelines, and files.
type Kinds struct {
	Records    int64 `json:"records"`
	Activities int64 `json:"activities"`
	Files      int64 `json:"files"`
}

func (k *Kinds) add(to string, n int64) {
	switch to {
	case "":
	case "activity":
		k.Activities += n
	case "file":
		k.Files += n
	default:
		k.Records += n
	}
}

// Made is something a mapping made in Setup so the move had where to land: a custom object,
// or a custom field of an object. It is made when the mapping is saved, before a trial too,
// and stays whatever becomes of the move.
type Made struct {
	Object string `json:"object"`
	Field  string `json:"field,omitempty"`
	Label  string `json:"label"`
}

// Summary is what a run keeps of itself: the trial's check, the move's, and Undo's.
type Summary struct {
	Trial *Check `json:"trial,omitempty"`
	Check *Check `json:"check,omitempty"`
	Undo  *Undid `json:"undo,omitempty"`
	// Drafted are the automations there drafted here, switched off, by their place in the
	// manifest: what was made ("flow:12", "view:4", "report:9").
	Drafted map[int]string `json:"drafted,omitempty"`
	// Made are the objects and fields its mapping made in Setup.
	Made []Made `json:"made,omitempty"`
	// File is what the upload's content hashes to: a sheet's rows named by their place are
	// of this file alone.
	File string `json:"file,omitempty"`
	// FailedIn is the state a run that failed was in: receiving (it could not be read or
	// pulled), or loading or checking (the trial or the move stopped).
	FailedIn   string `json:"failed_in,omitempty"`
	KeyRefused bool   `json:"key_refused,omitempty"`
}

// importer is who a load writes as: nobody here, with the right to everything, named in
// every record's history as the import.
func importer() *Viewer {
	return &Viewer{Name: "Import", Roles: []string{"admin"}, Admin: true, Through: "import"}
}

// quiet rides on the context of a load's writes: flows and notices are not started by them.
type quiet struct{}

func hushed(ctx context.Context) bool { return ctx.Value(quiet{}) != nil }

func (e *Engine) imports(ctx context.Context) {
	e.jobs["import_stage"], e.jobs["import_load"], e.jobs["import_undo"], e.jobs["import_owners"] = e.stageJob, e.loadJob, e.undoJob, e.ownersJob
	// A week after a move, its upload and staging go: what it made stays, with its keys.
	e.jobs["import_tidy"] = func(_ context.Context, j *Job) error {
		var id int64
		fmt.Sscan(j.About, &id)
		e.dropStaging(id)
		j.Done = true
		return nil
	}
	jobWords["import_tidy"] = "Removing an import's upload"
	jobWords["import_stage"], jobWords["import_load"], jobWords["import_undo"], jobWords["import_owners"] =
		"Reading an import", "Loading an import", "Undoing an import", "Giving imported records to people who joined"
}

func (e *Engine) importFile(id int64, ext string) string {
	return path.Join("import", fmt.Sprintf("%d.%s", id, ext))
}

func (e *Engine) importAbs(id int64, ext string) string {
	return filepath.Join(e.Data.Name(), filepath.FromSlash(e.importFile(id, ext)))
}

// free is the room left on the data folder's filesystem: what llocal's quota for this app leaves.
func (e *Engine) free() (int64, error) {
	var disk syscall.Statfs_t
	if err := syscall.Statfs(e.Data.Name(), &disk); err != nil {
		return 0, err
	}
	return int64(disk.Bavail) * int64(disk.Bsize), nil
}

// roomFor refuses, before anything is written, what would fill the disk part-way.
func (e *Engine) roomFor(need int64, what string) error {
	free, err := e.free()
	if err != nil {
		return err
	}
	if need > free {
		return refuse(400, "%s needs about %s, and %s is free. %s", what, Bytes(need), Bytes(free), e.larger(need))
	}
	return nil
}

// larger says what makes room for need more bytes: a larger plan by name where Basic is the
// plan and Pro holds it, else room made here.
func (e *Engine) larger(need int64) string {
	var disk syscall.Statfs_t
	if syscall.Statfs(e.Data.Name(), &disk) == nil && int64(disk.Blocks)*int64(disk.Bsize) <= 1200<<20 && need < 19<<30 {
		return "Basic holds 1 GB: move the CRM to Pro, which holds 20 GB, at llocal, then try again."
	}
	return "Make room (the Recycle Bin, old files), or move the CRM to a larger plan at llocal, then try again."
}

// Bytes is a size as people read it, and as the screens write one: in thousands, with a place
// past the point under ten ("1.5 GB", "67 MB"), so a sentence here and a figure there agree.
func Bytes(n int64) string {
	v, unit := float64(n), 0
	for ; v >= 1000 && unit < 4; unit++ {
		v /= 1000
	}
	switch {
	case unit == 0:
		return fmt.Sprintf("%d bytes", n)
	case v < 10:
		return fmt.Sprintf("%.1f %s", v, []string{"", "KB", "MB", "GB", "TB"}[unit])
	}
	return fmt.Sprintf("%.0f %s", v, []string{"", "KB", "MB", "GB", "TB"}[unit])
}

// StartImport begins an upload: what the file is called and how large it is. Nothing is read
// yet; the pieces follow.
func (e *Engine) StartImport(ctx context.Context, v *Viewer, name string, size int64) (*ImportRun, error) {
	if err := admin(v); err != nil {
		return nil, err
	}
	if err := e.noSample(ctx); err != nil {
		return nil, err
	}
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '/' || r == '\\' {
			return -1
		}
		return r
	}, name))
	if len(name) > 200 {
		name = name[:200]
	}
	kind := ""
	switch strings.ToLower(path.Ext(name)) {
	case ".zip":
		kind = "bundle"
	case ".csv", ".tsv", ".txt", ".xlsx", ".xlsm":
		kind = "spreadsheet"
	default:
		return nil, refuse(400, "The CRM takes a bundle (.zip), a CSV file or an Excel workbook (.xlsx). Save it as one of those.")
	}
	switch {
	case size <= 0:
		return nil, refuse(400, "That file is empty.")
	case size > ImportMost:
		return nil, refuse(400, "That file is over 4 GB, the most an upload may be. Leave the files out of the bundle, or split it by object.")
	}
	// The upload, and staging it: what a bundle unpacks to is some times what it is packed.
	if err := e.roomFor(size+size*map[string]int64{"bundle": 6, "spreadsheet": 2}[kind]+64<<20, "Taking this file in"); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(e.Data.Name(), "import"), 0o755); err != nil {
		return nil, err
	}
	var id int64
	if err := e.db.QueryRowContext(ctx, `INSERT INTO import_run (kind, source, file_name, total_bytes, started_at, started_by) VALUES (?, '', ?, ?, ?, ?) RETURNING id`,
		kind, name, size, e.now(), nullID(v.ID)).Scan(&id); err != nil {
		return nil, err
	}
	return e.run(ctx, id)
}

var uploading sync.Mutex

// AddImportPiece adds a piece of an upload where the last one ended, and starts reading the
// whole once the last is in. A piece sent from elsewhere than the end is refused with where
// the upload is, so a page that was refreshed or cut off carries on from there.
func (e *Engine) AddImportPiece(ctx context.Context, v *Viewer, id, offset int64, body io.Reader) (*ImportRun, error) {
	if err := admin(v); err != nil {
		return nil, err
	}
	uploading.Lock()
	defer uploading.Unlock()
	r, err := e.run(ctx, id)
	if err != nil {
		return nil, err
	}
	switch {
	case r.State != "receiving" || r.Reading:
		return nil, refuse(409, "This upload is already in.")
	case offset != r.Received:
		return nil, &Error{Status: 409, Text: fmt.Sprintf("The upload is at %d bytes: send from there.", r.Received)}
	}
	piece, err := io.ReadAll(io.LimitReader(body, ImportPieceMost+1))
	if err != nil {
		return nil, refuse(400, "The piece was cut off. Send it again.")
	}
	switch {
	case len(piece) == 0:
		return nil, refuse(400, "The piece is empty.")
	case len(piece) > ImportPieceMost:
		return nil, refuse(400, "A piece is 8 MB at most.")
	case offset+int64(len(piece)) > r.Total:
		return nil, refuse(400, "That is more than the file was said to be. Start again with its size.")
	}
	f, err := e.Data.OpenFile(e.importFile(id, "upload"), os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	err = f.Truncate(offset)
	if err == nil {
		_, err = f.WriteAt(piece, offset)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT) {
		return nil, refuse(400, "The disk is full: nothing more can be taken in. Make room, or move the CRM to a larger plan at llocal.")
	} else if err != nil {
		return nil, err
	}
	received := offset + int64(len(piece))
	if _, err := e.db.ExecContext(ctx, `UPDATE import_run SET received_bytes = ? WHERE id = ?`, received, id); err != nil {
		return nil, err
	}
	if received == r.Total {
		if err := e.Queue(ctx, e.db, "import_stage", fmt.Sprint(id), e.Now()); err != nil {
			return nil, err
		}
	}
	return e.run(ctx, id)
}

// run reads a run, with what its staging says of its rows while it stages or loads.
func (e *Engine) run(ctx context.Context, id int64) (*ImportRun, error) {
	r := &ImportRun{}
	var manifest, summary string
	var dry, flows int
	var conn sql.NullInt64
	err := e.db.QueryRowContext(ctx, `SELECT id, kind, source, file_name, state, is_dry_run, has_flows_on, received_bytes, total_bytes, error, started_at, started_by, finished_at,
		manifest, summary, EXISTS (SELECT 1 FROM job WHERE kind = 'import_stage' AND about = ?1), EXISTS (SELECT 1 FROM job WHERE kind = 'import_undo' AND about = ?1),
		connection_id, coalesce((SELECT token IS NOT NULL FROM connection WHERE id = connection_id), 0), since_at, waiting
		FROM import_run WHERE id = ?2`, fmt.Sprint(id), id).Scan(&r.ID, &r.Kind, &r.Source, &r.Name, &r.State, &dry, &flows, &r.Received, &r.Total, &r.Error, &r.StartedAt, &r.StartedBy,
		&r.FinishedAt, &manifest, &summary, &r.Reading, &r.Undoing, &conn, &r.HasToken, &r.Since, &r.Waiting)
	if err == sql.ErrNoRows {
		return nil, refuse(404, "There's no such import.")
	} else if err != nil {
		return nil, err
	}
	r.DryRun, r.FlowsOn, r.conn = dry == 1, flows == 1, conn.Int64
	if r.conn != 0 && r.State == "receiving" {
		r.Pulled = []PullStep{}
		err := each(ctx, e.db, `SELECT object, fetched, total, is_done FROM import_pull WHERE import_run_id = ? ORDER BY step`, []any{id}, func(rows *sql.Rows) error {
			var s PullStep
			err := rows.Scan(&s.Object, &s.Fetched, &s.Total, &s.Done)
			r.Pulled = append(r.Pulled, s)
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	if err := json.Unmarshal([]byte(manifest), &r.manifest); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(summary), &r.summary); err != nil {
		return nil, err
	}
	r.IsPull, r.From = r.conn != 0, r.manifest.Name
	for i, s := range r.Pulled {
		if so := sourceObject(&r.manifest, s.Object); so != nil {
			r.Pulled[i].Label, r.Pulled[i].To = cmp.Or(so.Plural, so.Label), so.Becomes
		}
	}
	if r.summary.Check != nil {
		r.Line = r.summary.Check.Line
	} else if r.summary.Trial != nil {
		r.Line = r.summary.Trial.Line
	}
	r.Undone = r.summary.Undo
	if r.State == "undone" && r.Undone != nil {
		r.Line = r.Undone.Line
	}
	if r.State == "done" && r.FinishedAt != nil && r.Kind != "sample" {
		at, _ := time.Parse(stamp, *r.FinishedAt)
		r.UndoBy = at.AddDate(0, 0, undoDays).Format(time.DateOnly)
	}
	r.Tried = r.summary.Trial != nil
	if r.State == "failed" {
		r.FailedIn, r.KeyRefused = r.summary.FailedIn, r.summary.KeyRefused
	}
	if r.State == "loading" || r.State == "checking" || r.Reading || r.Pulled != nil {
		if r.Progress, err = e.tally(ctx, r); err != nil {
			return nil, err
		}
	}
	// What its work is doing now, or that it gave up: a run whose job stopped never looks busy.
	err = each(ctx, e.db, `SELECT id, kind, progress, failed_at IS NOT NULL FROM job WHERE kind IN ('import_load', 'import_stage', 'import_pull', 'import_undo') AND about = ?`,
		[]any{fmt.Sprint(id)}, func(rows *sql.Rows) error {
			var job int64
			var kind, progress string
			var failed bool
			if err := rows.Scan(&job, &kind, &progress, &failed); err != nil {
				return err
			}
			if failed {
				r.StuckJob = job
			}
			if kind == "import_load" && r.State == "loading" {
				var at map[string]int64
				json.Unmarshal([]byte(progress), &at)
				r.Phase = map[int64]string{0: "records", 1: "records", 2: "links", 3: "files", 4: "setup"}[at["phase"]]
				// Not begun: staging still holds what the trial before made of each row, which
				// this load has yet to clear. Nothing of it is done.
				if at["phase"] == 0 && r.Progress != nil {
					r.Progress = &Tally{Rows: r.Progress.Rows, Staged: r.Progress.Rows, Of: r.Progress.Of}
				}
			}
			return nil
		})
	if err != nil {
		return nil, err
	}
	return r, nil
}

// Imports are the runs, newest first. For an Admin.
func (e *Engine) Imports(ctx context.Context, v *Viewer) ([]*ImportRun, error) {
	if err := admin(v); err != nil {
		return nil, err
	}
	var ids []int64
	err := each(ctx, e.db, `SELECT id FROM import_run ORDER BY id DESC LIMIT 100`, nil, func(rows *sql.Rows) error {
		var id int64
		err := rows.Scan(&id)
		ids = append(ids, id)
		return err
	})
	out := []*ImportRun{}
	for _, id := range ids {
		if err != nil {
			break
		}
		var r *ImportRun
		r, err = e.run(ctx, id)
		out = append(out, r)
	}
	return out, err
}

// ForgetImport removes a run that has loaded nothing, with its upload and staging.
func (e *Engine) ForgetImport(ctx context.Context, v *Viewer, id int64) error {
	if err := admin(v); err != nil {
		return err
	}
	r, err := e.run(ctx, id)
	if err != nil {
		return err
	}
	var loaded int
	if err := e.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM external_ref WHERE import_run_id = ?) OR EXISTS (SELECT 1 FROM import_made WHERE import_run_id = ?1)`, id).Scan(&loaded); err != nil {
		return err
	}
	// A trial whose work gave up is let go of: it kept nothing.
	if loaded == 1 || (r.State == "loading" || r.State == "checking") && !(r.DryRun && r.StuckJob != 0) {
		return refuse(400, "This import has loaded records: Undo it instead.")
	}
	if _, err := e.db.ExecContext(ctx, `DELETE FROM job WHERE kind LIKE 'import_%' AND about = ?`, fmt.Sprint(id)); err != nil {
		return err
	}
	if _, err := e.db.ExecContext(ctx, `DELETE FROM import_run WHERE id = ?`, id); err != nil {
		return err
	}
	// A pull forgotten takes its key with it, unless another of its runs still needs it.
	if r.conn != 0 {
		var others int
		if err := e.db.QueryRowContext(ctx, `SELECT count(*) FROM import_run WHERE connection_id = ?`, r.conn).Scan(&others); err != nil {
			return err
		}
		if others == 0 {
			if err := e.disconnect(ctx, r.conn); err != nil {
				return err
			}
		}
	}
	e.dropStaging(id)
	return nil
}

func (e *Engine) dropStaging(id int64) {
	for _, ext := range []string{"upload", "db", "db-wal", "db-shm"} {
		e.Data.Remove(e.importFile(id, ext))
	}
	e.dropPulled(id)
}

// staging opens a run's staging file: made again from nothing when fresh.
func (e *Engine) staging(id int64, fresh bool) (*sql.DB, error) {
	abs := e.importAbs(id, "db")
	if fresh {
		for _, ext := range []string{"db", "db-wal", "db-shm"} {
			e.Data.Remove(e.importFile(id, ext))
		}
	} else if _, err := os.Stat(abs); err != nil {
		return nil, refuse(400, "This import's staging is gone: it is removed a week after a run is left. Upload the file again.")
	}
	db, err := sql.Open("sqlite", abs+"?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if fresh {
		if _, err := db.Exec(stagingSQL); err != nil {
			db.Close()
			return nil, err
		}
	}
	return db, nil
}

func (e *Engine) tally(ctx context.Context, r *ImportRun) (*Tally, error) {
	db, err := e.staging(r.ID, false)
	if err != nil {
		return &Tally{}, nil
	}
	defer db.Close()
	t := &Tally{}
	to := map[string]string{}
	if r.Source != "" && r.State != "receiving" {
		m, err := e.keptMapping(ctx, r.Source)
		if err != nil {
			return nil, err
		}
		if m != nil {
			for _, om := range m.Objects {
				to[om.Source] = om.To
			}
		}
	}
	err = each(ctx, db, `SELECT source_object, state, count(*) FROM import_row WHERE state <> 'refused' OR content <> '' GROUP BY 1, 2`, nil, func(rows *sql.Rows) error {
		var object, state string
		var n int64
		if err := rows.Scan(&object, &state, &n); err != nil {
			return err
		}
		t.Rows += n
		*map[string]*int64{"staged": &t.Staged, "made": &t.Made, "updated": &t.Updated, "unchanged": &t.Unchanged, "merged": &t.Merged, "skipped": &t.Skipped, "refused": &t.Refused}[state] += n
		t.Of.add(to[object], n)
		if state != "staged" {
			t.Done.add(to[object], n)
		}
		return nil
	})
	return t, err
}

// source opens what a run was uploaded as: its bundle, or its spreadsheet as one.
func (e *Engine) source(r *ImportRun) (bundle.Source, *bundle.Bundle, func(), error) {
	f, err := e.Data.Open(e.importFile(r.ID, "upload"))
	if err != nil {
		return nil, nil, nil, refuse(400, "This import's upload is gone. Upload the file again.")
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, nil, err
	}
	closer := func() { f.Close() }
	if r.Kind == "salesforce" {
		x, err := dataexport.Read(f, info.Size())
		if err != nil {
			closer()
			return nil, nil, nil, err
		}
		return x, nil, closer, nil
	}
	if r.Kind == "bundle" || r.Kind == "sample" {
		b, err := bundle.Read(f, info.Size())
		if err != nil {
			// A zip of CSV files with no manifest is Salesforce's own Data Export.
			if x, xerr := dataexport.Read(f, info.Size()); xerr == nil {
				return x, nil, closer, nil
			}
			closer()
			// A zip that is neither is most often the right files in a folder, or the wrong zip.
			if errors.Is(err, bundle.NoManifest) {
				err = refuse(400, "This zip is neither Salesforce’s Data Export nor a bundle from a CRM’s Export: it has no CSV files at its top, and nothing that says what it holds. If the CSV files are inside a folder, zip the files themselves, not the folder, and send that.")
			}
			return nil, nil, nil, err
		}
		return b, b, closer, nil
	}
	s, err := bundle.Sheets(r.Name, "spreadsheet:"+r.Name, f, info.Size())
	if err != nil {
		closer()
		return nil, nil, nil, err
	}
	return s, nil, closer, nil
}

// failImport ends a run with a sentence the person can act on, and lets go of its staging.
func (e *Engine) failImport(ctx context.Context, id int64, why error) error {
	var refusal *bundle.Refusal
	var said *Error
	text := "Something went wrong reading it. Try again. If it keeps happening, the CRM’s log says why: on llocal, in the logs on the app’s page; run on its own, in the server’s output."
	switch {
	case errors.As(why, &refusal):
		text = refusal.Text
	case errors.As(why, &said):
		text = said.Error()
	}
	_, err := e.db.ExecContext(ctx, `UPDATE import_run SET state = 'failed', error = ?, finished_at = ?, summary = json_set(summary, '$.failed_in', state) WHERE id = ?`, text, e.now(), id)
	return err
}

// stageJob stages an upload, a few seconds at a time: each object's lines, in the manifest's
// order, as rows of the run's staging file, a line that is no record kept as a row refused
// with why. Where it got to is the object and the line.
func (e *Engine) stageJob(ctx context.Context, j *Job) error {
	var id int64
	fmt.Sscan(j.About, &id)
	r, err := e.run(ctx, id)
	if err != nil {
		j.Done = true
		return nil
	}
	src, b, done, err := e.source(r)
	if err != nil {
		j.Done = true
		return e.failImport(ctx, id, err)
	}
	defer done()
	m := src.About()
	fresh := len(j.Progress) == 0
	if fresh {
		unpacked := int64(0)
		if b != nil {
			unpacked = b.Unpacked()
		}
		if err := e.roomFor(unpacked+unpacked/2, "Reading this bundle"); err != nil {
			j.Done = true
			return e.failImport(ctx, id, err)
		}
		sum, err := e.fileSum(id)
		if err != nil {
			return err
		}
		kind := r.Kind
		if _, export := src.(*dataexport.Export); export {
			kind = "salesforce"
			// Salesforce names a Data Export by its org (WE_00D…_1.zip), and its Organization.csv
			// says it too: two orgs' exports are two sources, whose ids may read the same. One
			// that says neither is a source of its own, unless the person says whose it is.
			if org := exportOrg.FindStringSubmatch(r.Name); org != nil {
				m.Source = "salesforce:" + org[1]
			} else if m.Source == "salesforce:export" {
				m.Source = ownExport(sum)
			}
		}
		raw, _ := json.Marshal(m)
		if _, err := e.db.ExecContext(ctx, `UPDATE import_run SET manifest = ?, source = ?, kind = ?, summary = json_set(summary, '$.file', ?) WHERE id = ?`, string(raw), m.Source, kind, sum, id); err != nil {
			return err
		}
	}
	db, err := e.staging(id, fresh)
	if err != nil {
		return err
	}
	defer db.Close()
	until := time.Now().Add(stageSlice)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	add, err := tx.PrepareContext(ctx, `INSERT INTO import_row (source_object, source_id, content, state, note) VALUES (?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`)
	if err != nil {
		return err
	}
	defer add.Close()
	full := errors.New("slice")
	for o := j.Progress["object"]; o < int64(len(m.Objects)); o++ {
		name := m.Objects[o].Name
		err := src.Lines(name, j.Progress["line"]+1, func(n int64, l bundle.Line, problem error) error {
			id, content, state, note := l.ID, "", "staged", ""
			if problem != nil {
				id, state, note = fmt.Sprint("line ", n), "refused", sentence(problem.Error())
			} else {
				raw, _ := json.Marshal(l)
				content = string(raw)
			}
			res, err := add.ExecContext(ctx, name, id, content, state, note)
			if err != nil {
				return err
			}
			if again, _ := res.RowsAffected(); again == 0 {
				if _, err := add.ExecContext(ctx, name, fmt.Sprintf("%s (line %d)", id, n), "", "refused", fmt.Sprintf("Line %d has the same id as a line before it.", n)); err != nil {
					return err
				}
			}
			j.Progress["object"], j.Progress["line"] = o, n
			if time.Now().After(until) {
				return full
			}
			return nil
		})
		if err == full {
			return tx.Commit()
		}
		if err != nil {
			var refusal *bundle.Refusal
			if errors.As(err, &refusal) {
				j.Done = true
				return e.failImport(ctx, id, err)
			}
			return err
		}
		j.Progress["object"], j.Progress["line"] = o+1, 0
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	j.Done = true
	_, err = e.db.ExecContext(ctx, `UPDATE import_run SET state = 'mapping' WHERE id = ? AND state = 'receiving'`, id)
	return err
}

// ownExport is the source of an export that does not say which org it is of: its file alone.
func ownExport(sum string) string { return "salesforce:file:" + sum }

var exportOrg = regexp.MustCompile(`^WE_(00D[A-Za-z0-9]+)_\d+`)

// fileSum is what an upload's content hashes to, short.
func (e *Engine) fileSum(id int64) (string, error) {
	f, err := e.Data.Open(e.importFile(id, "upload"))
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}

// sentence is an error's words with a capital and a stop.
func sentence(s string) string {
	if s == "" {
		return s
	}
	s = strings.ToUpper(s[:1]) + s[1:]
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return s
}

// KeepDrafts notes what was drafted here from a run's automations, by their place in its
// manifest. For an Admin.
func (e *Engine) KeepDrafts(ctx context.Context, v *Viewer, id int64, made map[int]string) error {
	if err := admin(v); err != nil {
		return err
	}
	r, err := e.run(ctx, id)
	if err != nil {
		return err
	}
	if r.summary.Drafted == nil {
		r.summary.Drafted = map[int]string{}
	}
	for i, m := range made {
		r.summary.Drafted[i] = m
	}
	raw, _ := json.Marshal(r.summary)
	_, err = e.db.ExecContext(ctx, `UPDATE import_run SET summary = ? WHERE id = ?`, string(raw), id)
	return err
}

// KeptMapping is the mapping kept for a run's source, with its manifest's automations: what
// drafting them here reads. For an Admin.
func (e *Engine) KeptMapping(ctx context.Context, v *Viewer, id int64) (*Mapping, []bundle.Automation, map[int]string, error) {
	if err := admin(v); err != nil {
		return nil, nil, nil, err
	}
	r, err := e.run(ctx, id)
	if err != nil {
		return nil, nil, nil, err
	}
	m, err := e.keptMapping(ctx, r.Source)
	if err == nil && m == nil {
		err = refuse(400, "Map the import first: what is drafted follows its mapping.")
	}
	return m, r.manifest.Automations, r.summary.Drafted, err
}
