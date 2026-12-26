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
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/llocal-app/crm/base/bundle"
	"github.com/llocal-app/crm/base/i18n"
)

const (
	ImportMost      = 4 << 30
	ImportPieceMost = 8 << 20
	undoDays        = 14
	importSlice     = 400 * time.Millisecond
	stageSlice      = 3 * time.Second
)

const StagingSQL = `-- kit: other_database: each move's own staging file, never app.db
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
  lacks          TEXT NOT NULL DEFAULT '[]',
  stays          TEXT NOT NULL DEFAULT '',
  turn           INTEGER NOT NULL DEFAULT 0,
  seat           INTEGER,
  UNIQUE (source_object, source_id)
) STRICT;
CREATE INDEX import_row_state  ON import_row (state);
CREATE INDEX import_row_object ON import_row (source_object, turn, id);
CREATE INDEX import_row_wait   ON import_row (source_object, turn, id) WHERE is_waiting = 1;
CREATE TABLE import_also (
  source_object  TEXT NOT NULL,
  also           TEXT NOT NULL,
  source_id      TEXT NOT NULL,
  PRIMARY KEY (source_object, also)
) STRICT, WITHOUT ROWID;
CREATE TABLE import_setup (
  id       INTEGER PRIMARY KEY,
  tbl      TEXT NOT NULL,
  ref      TEXT NOT NULL,
  content  TEXT NOT NULL,
  UNIQUE (tbl, ref)
) STRICT;
CREATE TABLE import_answer (
  asked   TEXT PRIMARY KEY,
  answer  BLOB NOT NULL
) STRICT;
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
CREATE TABLE setup_left (
  id    INTEGER PRIMARY KEY,
  tbl   TEXT NOT NULL,
  name  TEXT NOT NULL,
  note  TEXT NOT NULL
) STRICT;
CREATE TABLE setup_count (
  tbl  TEXT PRIMARY KEY,
  n    INTEGER NOT NULL DEFAULT 0
) STRICT, WITHOUT ROWID;`

type ImportRun struct {
	ID         int64   `json:"id"`
	Kind       string  `json:"kind"`
	Source     string  `json:"source"`
	Name       string  `json:"file_name"`
	State      string  `json:"state"`
	DryRun     bool    `json:"is_dry_run"`
	FlowsOn    bool    `json:"has_flows_on"`
	Received   int64   `json:"received_bytes"`
	Total      int64   `json:"total_bytes"`
	Error      string  `json:"error,omitempty"`
	StartedAt  string  `json:"started_at"`
	StartedBy  *int64  `json:"started_by"`
	FinishedAt *string `json:"finished_at"`
	Reading    bool    `json:"is_reading,omitempty"`
	Undoing    bool    `json:"is_undoing,omitempty"`
	UndoBy     string  `json:"undo_until,omitempty"`
	Progress   *Tally  `json:"progress,omitempty"`
	Share      int64   `json:"share,omitempty"`
	Phase      string  `json:"phase,omitempty"`
	Tried      bool    `json:"is_tried,omitempty"`
	StuckJob   int64   `json:"stuck_job,omitempty"`
	FailedIn   string  `json:"failed_in,omitempty"`
	KeyRefused bool    `json:"is_key_refused,omitempty"`
	Line       string  `json:"line,omitempty"`
	// DayFirst is what 5/12/2026 is, once somebody has said.
	DayFirst *bool      `json:"is_day_first,omitempty"`
	Undone   *Undid     `json:"undo,omitempty"`
	Pulled   []PullStep `json:"pulled"`
	Waiting  string     `json:"waiting,omitempty"`
	Since    *string    `json:"since_at,omitempty"`
	HasToken bool       `json:"has_token,omitempty"`
	IsPull   bool       `json:"is_pull,omitempty"`
	From     string     `json:"from,omitempty"`
	// Held is a pull that waits for whoever began it to read its Survey and go on.
	Held   bool            `json:"is_held,omitempty"`
	Survey json.RawMessage `json:"survey,omitempty"`

	Conn     int64           `json:"-"`
	Manifest bundle.Manifest `json:"-"`
	Summary  Summary         `json:"-"`
}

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

type Made struct {
	Object string `json:"object"`
	Field  string `json:"field,omitempty"`
	Label  string `json:"label"`
	// Value is a choice the field was given, or one that took the name it had there: Was is how it stood.
	Value string `json:"value,omitempty"`
	Was   *Value `json:"was,omitempty"`
}

type Summary struct {
	Trial      *Check            `json:"trial,omitempty"`
	Check      *Check            `json:"check,omitempty"`
	Undo       *Undid            `json:"undo,omitempty"`
	Drafted    map[int]string    `json:"drafted,omitempty"`
	Made       []Made            `json:"made,omitempty"`
	File       string            `json:"file,omitempty"`
	DayFirst   *bool             `json:"day_first,omitempty"`
	Spread     []bundle.Object   `json:"spread,omitempty"`
	IsSpread   bool              `json:"is_spread,omitempty"`
	FailedIn   string            `json:"failed_in,omitempty"`
	KeyRefused bool              `json:"key_refused,omitempty"`
	KeepOn     []int64           `json:"keep_on,omitempty"`
	Held       bool              `json:"held,omitempty"`
	Survey     json.RawMessage   `json:"survey,omitempty"`
	Chosen     map[string]string `json:"chosen,omitempty"`
	// Unlisted is why the system couldn't be asked, once all was in, what it has.
	Unlisted string `json:"unlisted,omitempty"`
}

func importer() *Viewer {
	return &Viewer{Name: "Import", Roles: []string{"admin"}, Admin: true, Through: "import", Doing: "import"}
}

type quiet struct{}

func hushed(ctx context.Context) bool { return ctx.Value(quiet{}) != nil }

const importRun = "import_run"

func (e *Engine) imports() {
	e.Signal(importRun, false)
	e.Standing("import_owners")
	e.jobs["import_pull"], e.jobs["import_try"] = e.PullJob, e.tryJob
	e.jobs["import_stage"], e.jobs["import_load"], e.jobs["import_undo"], e.jobs["import_owners"] = e.stageJob, e.loadJob, e.undoJob, e.ownersJob
	e.jobs["import_tidy"] = func(_ context.Context, j *Job) error {
		var id int64
		fmt.Sscan(j.About, &id)
		e.DropStaging(id)
		j.Done = true
		return nil
	}
}

func (e *Engine) importFile(id int64, ext string) string {
	return path.Join("import", fmt.Sprintf("%d.%s", id, ext))
}

func (e *Engine) importAbs(id int64, ext string) string {
	return filepath.Join(e.Data.Name(), filepath.FromSlash(e.importFile(id, ext)))
}

func (e *Engine) free() (int64, error) {
	var disk syscall.Statfs_t
	if err := syscall.Statfs(e.Data.Name(), &disk); err != nil {
		return 0, err
	}
	return int64(disk.Bavail) * int64(disk.Bsize), nil
}

func (e *Engine) roomFor(need int64, what string) error {
	free, err := e.Free()
	if err != nil {
		return err
	}
	if need > free {
		return Refusing(400, i18n.T("import.room", "{what, select, take {Taking this file in} read {Reading this bundle} other {Pulling}} needs about {need}, and {free} is free. {plan, select, basic {Basic holds 1 GB: move {app} to Pro, which holds 10 GB, at llocal, then try again.} other {Make room (the Recycle Bin, old files), or move {app} to a larger plan at llocal, then try again.}}", "what", what, "need", Bytes(need), "free", Bytes(free), "plan", e.plan(need)))
	}
	return nil
}

// Disk is how large the disk is, in bytes: what the app's plan holds.
func (e *Engine) Disk() (int64, error) {
	var disk syscall.Statfs_t
	err := syscall.Statfs(e.Data.Name(), &disk)
	return int64(disk.Blocks) * int64(disk.Bsize), err
}

func (e *Engine) plan(need int64) string {
	disk, err := e.Disk()
	if err != nil {
		return "larger"
	}
	return planFor(disk, need)
}

// planFor is what to say of a disk too small: basic where it is Basic's and what is needed fits in Pro's 10 GB.
func planFor(disk, need int64) string {
	if disk <= 1200<<20 && need < 9<<30 {
		return "basic"
	}
	return "larger"
}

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

func (e *Engine) StartImport(ctx context.Context, v *Viewer, name string, size int64) (*ImportRun, error) {
	if err := OnlyAdmin(v); err != nil {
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
		i := slices.IndexFunc(e.vendors, func(v *Vendor) bool { return v.Ext != "" && strings.EqualFold(v.Ext, path.Ext(name)) })
		if i < 0 {
			return nil, Refusing(400, i18n.T("import.kinds", "{app, upper} takes a bundle (.zip), a CSV file or an Excel workbook (.xlsx). Save it as one of those."))
		}
		kind = e.vendors[i].Kind
	}
	switch {
	case size <= 0:
		return nil, Refusing(400, i18n.T("file.empty", "That file is empty."))
	case size > ImportMost:
		return nil, Refusing(400, i18n.T("import.too_big", "That file is over 4 GB, the most an upload may be. Leave the files out of the bundle, or split it by object."))
	}
	if err := e.roomFor(size+size*cmp.Or(map[string]int64{"bundle": 6}[kind], 2)+64<<20, "take"); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(e.Data.Name(), "import"), 0o755); err != nil {
		return nil, err
	}
	var id int64
	if err := e.db.QueryRowContext(ctx, `INSERT INTO import_run (kind, source, file_name, total_bytes, started_at, started_by) VALUES (?, '', ?, ?, ?, ?) RETURNING id`,
		kind, name, size, e.Stamp(), NullID(v.ID)).Scan(&id); err != nil {
		return nil, err
	}
	return e.RunOf(ctx, id)
}

var uploading sync.Mutex

func (e *Engine) AddImportPiece(ctx context.Context, v *Viewer, id, offset int64, body io.Reader) (*ImportRun, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	uploading.Lock()
	defer uploading.Unlock()
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return nil, err
	}
	switch {
	case r.State != "receiving" || r.Reading:
		return nil, Refusing(409, i18n.T("import.uploaded", "This upload is already in."))
	case offset != r.Received:
		return nil, Refusing(409, i18n.T("import.upload_at", "The upload is at {n} bytes: send from there.", "n", fmt.Sprint(r.Received)))
	}
	piece, err := io.ReadAll(io.LimitReader(body, ImportPieceMost+1))
	if err != nil {
		return nil, Refusing(400, i18n.T("import.piece_cut", "The piece was cut off. Send it again."))
	}
	switch {
	case len(piece) == 0:
		return nil, Refusing(400, i18n.T("import.piece_empty", "The piece is empty."))
	case len(piece) > ImportPieceMost:
		return nil, Refusing(400, i18n.T("import.piece_big", "A piece is 8 MB at most."))
	case offset+int64(len(piece)) > r.Total:
		return nil, Refusing(400, i18n.T("import.longer", "That is more than the file was said to be. Start again with its size."))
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
		return nil, Refusing(400, i18n.T("import.disk_full", "The disk is full: nothing more can be taken in. Make room, or move {app} to a larger plan at llocal."))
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
	return e.RunOf(ctx, id)
}

func (e *Engine) RunOf(ctx context.Context, id int64) (*ImportRun, error) {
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
		return nil, Refusing(404, i18n.T("import.none", "There's no such import."))
	} else if err != nil {
		return nil, err
	}
	r.DryRun, r.FlowsOn, r.Conn = dry == 1, flows == 1, conn.Int64
	if r.Conn != 0 && r.State == "receiving" {
		r.Pulled = []PullStep{}
		err := Each(ctx, e.db, `SELECT object, fetched, total, is_done FROM import_pull WHERE import_run_id = ? AND object <> ? ORDER BY step`, []any{id, hold}, func(rows *sql.Rows) error {
			var s PullStep
			err := rows.Scan(&s.Object, &s.Fetched, &s.Total, &s.Done)
			r.Pulled = append(r.Pulled, s)
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	if err := json.Unmarshal([]byte(manifest), &r.Manifest); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(summary), &r.Summary); err != nil {
		return nil, err
	}
	r.IsPull, r.From, r.DayFirst = r.Conn != 0, r.Manifest.Name, r.Summary.DayFirst
	r.Held, r.Survey = r.Summary.Held && r.State == "receiving", r.Summary.Survey
	for i, s := range r.Pulled {
		if so := SourceObject(&r.Manifest, s.Object); so != nil {
			r.Pulled[i].Label, r.Pulled[i].To = cmp.Or(so.Plural, so.Label), so.Becomes
		}
	}
	if r.Summary.Check != nil {
		r.Line = r.Summary.Check.Line
	} else if r.Summary.Trial != nil {
		r.Line = r.Summary.Trial.Line
	}
	r.Undone = r.Summary.Undo
	if r.State == "undone" && r.Undone != nil {
		r.Line = r.Undone.Line
	}
	if r.State == "done" && r.FinishedAt != nil && r.Kind != "sample" {
		at, _ := time.Parse(Stamp, *r.FinishedAt)
		r.UndoBy = at.AddDate(0, 0, undoDays).Format(time.DateOnly)
	}
	r.Tried = r.Summary.Trial != nil
	if r.State == "failed" {
		r.FailedIn, r.KeyRefused = r.Summary.FailedIn, r.Summary.KeyRefused
	}
	made := r.Kind == "sample" && r.Name == ""
	if !made && (r.State == "loading" || r.State == "checking" || r.Reading || r.Pulled != nil) {
		if r.Progress, err = e.tally(ctx, r); err != nil {
			return nil, err
		}
	}
	err = Each(ctx, e.db, `SELECT id, kind, progress, failed_at IS NOT NULL FROM job WHERE kind IN ('import_load', 'import_stage', 'import_pull', 'import_undo', 'sample') AND about = ?`,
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
			var at map[string]int64
			json.Unmarshal([]byte(progress), &at)
			if kind == "sample" {
				r.Share = at["share"]
			}
			if kind == "import_undo" {
				if err := e.db.QueryRowContext(ctx, `SELECT 100 * ?1 / (?1 + count(*) + 1) FROM external_ref WHERE import_run_id = ?2`, at["removed"], id).Scan(&r.Share); err != nil {
					return err
				}
			}
			if kind == "import_load" && r.State == "loading" {
				r.Phase = map[int64]string{0: "records", 1: "records", 2: "links", 3: "files", 4: "setup", linePhase: "records", textPhase: "files"}[at["phase"]]
				if (at["phase"] == spreadPhase || at["phase"] == linePhase) && r.Progress != nil {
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

func (e *Engine) Imports(ctx context.Context, v *Viewer) ([]*ImportRun, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	var ids []int64
	err := Each(ctx, e.db, `SELECT id FROM import_run ORDER BY id DESC LIMIT 100`, nil, func(rows *sql.Rows) error {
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
		r, err = e.RunOf(ctx, id)
		out = append(out, r)
	}
	return out, err
}

// StopImport stops a load after the slice it is in. It carries on from there when its job is retried, or is undone.
func (e *Engine) StopImport(ctx context.Context, v *Viewer, id int64) (*ImportRun, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	res, err := e.db.ExecContext(ctx, `UPDATE job SET failed_at = ? WHERE kind = 'import_load' AND about = ? AND failed_at IS NULL`, e.Stamp(), fmt.Sprint(id))
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, Refusing(409, i18n.T("import.not_loading", "This import isn't loading."))
	}
	e.Changed(Event{Object: importRun, ID: id})
	return e.RunOf(ctx, id)
}

// ReadDays reads a sheet again with the days that could be either read day first, or month first.
func (e *Engine) ReadDays(ctx context.Context, v *Viewer, id int64, dayFirst bool) (*ImportRun, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return nil, err
	}
	if r.State != "mapping" && r.State != "ready" {
		return nil, Refusing(409, i18n.T("import.cant_map", "This import can't be mapped now: it is {state}.", "state", r.State))
	}
	if _, err := e.db.ExecContext(ctx, `UPDATE import_run SET state = 'receiving', summary = json_remove(json_set(summary, '$.day_first', json(?)), '$.trial', '$.spread', '$.is_spread') WHERE id = ?`, fmt.Sprint(dayFirst), id); err != nil {
		return nil, err
	}
	if err := e.Queue(ctx, e.db, "import_stage", fmt.Sprint(id), e.Now()); err != nil {
		return nil, err
	}
	e.goesOn(id)
	return e.RunOf(ctx, id)
}

func (r *ImportRun) bundled() bool {
	return r.Kind == "bundle" || r.Kind == "sample" || r.Kind == asNew
}

func (e *Engine) ForgetImport(ctx context.Context, v *Viewer, id int64) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return err
	}
	var loaded int
	if err := e.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM external_ref WHERE import_run_id = ?) OR EXISTS (SELECT 1 FROM import_made WHERE import_run_id = ?1)`, id).Scan(&loaded); err != nil {
		return err
	}
	if loaded == 1 || (r.State == "loading" || r.State == "checking") && !(r.DryRun && r.StuckJob != 0) {
		return Refusing(400, i18n.T("import.has_records", "This import has loaded records: Undo it instead."))
	}
	if _, err := e.db.ExecContext(ctx, `DELETE FROM job WHERE kind LIKE 'import_%' AND about = ?`, fmt.Sprint(id)); err != nil {
		return err
	}
	if _, err := e.db.ExecContext(ctx, `DELETE FROM import_run WHERE id = ?`, id); err != nil {
		return err
	}
	if r.Conn != 0 {
		var others int
		if err := e.db.QueryRowContext(ctx, `SELECT count(*) FROM import_run WHERE connection_id = ?`, r.Conn).Scan(&others); err != nil {
			return err
		}
		if others == 0 {
			if err := e.disconnect(ctx, r.Conn); err != nil {
				return err
			}
		}
	}
	e.DropStaging(id)
	return nil
}

func (e *Engine) DropStaging(id int64) {
	for _, ext := range []string{"upload", "db", "db-wal", "db-shm"} {
		e.Data.Remove(e.importFile(id, ext))
	}
	e.dropPulled(id)
}

func (e *Engine) Staging(id int64, fresh bool) (*sql.DB, error) {
	abs := e.importAbs(id, "db")
	if fresh {
		// Made under another name first: a page may look at any moment, and finds it whole or not at all.
		for _, ext := range []string{"db", "db-wal", "db-shm", "new"} {
			e.Data.Remove(e.importFile(id, ext))
		}
		db, err := sql.Open("sqlite", e.importAbs(id, "new"))
		if err != nil {
			return nil, err
		}
		_, err = db.Exec(StagingSQL)
		if err = errors.Join(err, db.Close()); err == nil {
			err = e.Data.Rename(e.importFile(id, "new"), e.importFile(id, "db"))
		}
		if err != nil {
			return nil, err
		}
	} else if _, err := os.Stat(abs); err != nil {
		return nil, Refusing(400, i18n.T("import.staging_gone", "This import's staging is gone: it is removed a week after a run is left. Upload the file again."))
	}
	db, err := sql.Open("sqlite", abs+"?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

func (e *Engine) tally(ctx context.Context, r *ImportRun) (*Tally, error) {
	db, err := e.Staging(r.ID, false)
	if err != nil {
		return &Tally{}, nil
	}
	defer db.Close()
	t := &Tally{}
	to := map[string]string{}
	if r.Summary.IsSpread {
		for _, so := range r.Summary.Spread {
			to[so.Name] = so.Becomes
		}
	}
	if r.Source != "" && r.State != "receiving" {
		m, err := e.keptMapping(ctx, r.Source)
		if err != nil {
			return nil, err
		}
		if m != nil {
			for _, om := range m.Objects {
				if to[om.Source+spreadAt+om.To] == "" {
					to[om.Source] = om.To
				}
			}
		}
	}
	err = Each(ctx, db, `SELECT source_object, state, count(*) FROM import_row WHERE state <> 'refused' OR content <> '' GROUP BY 1, 2`, nil, func(rows *sql.Rows) error {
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

func (e *Engine) source(r *ImportRun) (bundle.Source, *bundle.Bundle, func(), error) {
	f, err := e.Data.Open(e.importFile(r.ID, "upload"))
	if err != nil {
		return nil, nil, nil, Refusing(400, i18n.T("import.upload_gone", "This import's upload is gone. Upload the file again."))
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, nil, err
	}
	closer := func() { f.Close() }
	if v := e.vendor(r.Kind); v != nil && v.Read != nil {
		x, err := v.Read(f, info.Size())
		if err != nil {
			closer()
			return nil, nil, nil, err
		}
		return x, nil, closer, nil
	}
	if r.bundled() {
		b, err := bundle.Read(f, info.Size())
		if err != nil {
			export := ""
			for _, v := range e.vendors {
				if v.Read == nil || v.Ext != "" {
					continue
				}
				if x, err := v.Read(f, info.Size()); err == nil {
					r.Kind = v.Kind
					return x, nil, closer, nil
				}
				export = v.Export
			}
			closer()
			if errors.Is(err, bundle.NoManifest) {
				err = Refusing(400, i18n.T("import.wrong_zip", "This zip is {export, select, none {not} other {neither {export} nor}} a bundle from Export: it has no CSV files at its top, and nothing that says what it holds. If the CSV files are inside a folder, zip the files themselves, not the folder, and send that.", "export", cmp.Or(export, "none")))
			}
			return nil, nil, nil, err
		}
		return b, b, closer, nil
	}
	s, err := e.how(r).Sheets(r.Name, "spreadsheet:"+r.Name, f, info.Size())
	if err != nil {
		closer()
		return nil, nil, nil, err
	}
	if e.sheet != nil {
		for _, so := range s.About().Objects {
			for i := range so.Fields {
				so.Fields[i].Label = e.sheet.Called(so.Fields[i].Name)
			}
		}
		if all := s.About().Objects; len(all) == 1 && slices.ContainsFunc(all[0].Fields, func(f bundle.Field) bool { return f.ID && e.sheet.Keyed(f.Name) }) {
			s.Call(e.sheet.Object, "spreadsheet:"+e.sheet.Object)
		}
	}
	return s, nil, closer, nil
}

func (e *Engine) failImport(ctx context.Context, id int64, why error) error {
	var refusal *bundle.Refusal
	var said *Error
	text := i18n.T("import.broke", "Something went wrong reading it. Try again. If it keeps happening, {app}’s log says why: on llocal, in the logs on the app’s page; run on its own, in the server’s output.").String()
	switch {
	case errors.As(why, &refusal):
		text = refusal.Text
	case errors.As(why, &said):
		text = said.Error()
	}
	_, err := e.db.ExecContext(ctx, `UPDATE import_run SET state = 'failed', error = ?, finished_at = ?, summary = json_set(summary, '$.failed_in', state) WHERE id = ?`, text, e.Stamp(), id)
	return err
}

func (e *Engine) stageJob(ctx context.Context, j *Job) error {
	var id int64
	fmt.Sscan(j.About, &id)
	r, err := e.RunOf(ctx, id)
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
	if r.Kind == asNew {
		m.Source = fmt.Sprintf("%s:%d", asNew, id)
	}
	fresh := len(j.Progress) == 0
	if fresh {
		unpacked := int64(0)
		if b != nil {
			unpacked = b.Unpacked()
		}
		if err := e.roomFor(unpacked+unpacked/2, "read"); err != nil {
			j.Done = true
			return e.failImport(ctx, id, err)
		}
		sum, err := e.fileSum(id)
		if err != nil {
			return err
		}
		if v := e.vendor(r.Kind); v != nil {
			org := ""
			if v.Org != nil {
				org = v.Org(r.Name)
			}
			if org != "" {
				m.Source = r.Kind + ":" + org
			} else if m.Source == r.Kind+":export" {
				m.Source = ownExport(r.Kind, sum)
			}
		}
		raw, _ := json.Marshal(m)
		if _, err := e.db.ExecContext(ctx, `UPDATE import_run SET manifest = ?, source = ?, kind = ?, summary = json_set(summary, '$.file', ?) WHERE id = ?`, string(raw), m.Source, r.Kind, sum, id); err != nil {
			return err
		}
	}
	db, err := e.Staging(id, fresh)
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
	alias, err := tx.PrepareContext(ctx, `INSERT INTO import_also (source_object, also, source_id) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`)
	if err != nil {
		return err
	}
	defer alias.Close()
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
			for _, also := range l.Also {
				if _, err := alias.ExecContext(ctx, name, also, l.ID); err != nil {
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
	return CmpErr(err, e.thenTries(ctx, id))
}

func (e *Engine) how(r *ImportRun) bundle.How {
	how := bundle.UsualHow
	if e.sheet != nil {
		how = bundle.How{Folds: true, Zone: e.Catalog().zone, IDs: e.sheet.IDs, Picks: true, Mostly: true}
	}
	how.DayFirst = r.Summary.DayFirst != nil && *r.Summary.DayFirst
	return how
}

func (l *loader) how() bundle.How { return l.e.how(l.r) }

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

func (e *Engine) KeepDrafts(ctx context.Context, v *Viewer, id int64, made map[int]string) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return err
	}
	if r.Summary.Drafted == nil {
		r.Summary.Drafted = map[int]string{}
	}
	for i, m := range made {
		r.Summary.Drafted[i] = m
	}
	raw, _ := json.Marshal(r.Summary)
	_, err = e.db.ExecContext(ctx, `UPDATE import_run SET summary = ? WHERE id = ?`, string(raw), id)
	return err
}

func (e *Engine) KeptMapping(ctx context.Context, v *Viewer, id int64) (*Mapping, []bundle.Automation, map[int]string, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, nil, nil, err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return nil, nil, nil, err
	}
	m, err := e.keptMapping(ctx, r.Source)
	if err == nil && m == nil {
		err = Refusing(400, i18n.T("import.map_first", "Map the import first: what is drafted follows its mapping."))
	}
	return m, r.Manifest.Automations, r.Summary.Drafted, err
}
