package engine

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

// Demo is an app's sample data, for someone who wants to see it working before they move in: a
// bundle in the app's own shape, written for the day it is loaded, which comes in as any move
// does and whose Undo is its removal. While it is in, no move begins.
type Demo struct {
	Held  []string // the objects a file with none of whose records takes it
	Write func(out *bytes.Buffer, c *Catalog, v *Viewer, now time.Time) error
}

// SampleTag is on every record the sample brings: the mark that says so on its page.
const SampleTag = "Sample"

func (e *Engine) Demo(d Demo) { e.demo = d }

var sampling sync.Mutex

// SampleIn is the sample's run while sample data is in, and 0 when it is not.
func (e *Engine) SampleIn(ctx context.Context) (int64, error) {
	var id int64
	err := e.db.QueryRowContext(ctx, `SELECT id FROM import_run WHERE kind = 'sample' AND state <> 'undone' ORDER BY id DESC LIMIT 1`).Scan(&id)
	return id, Ignore(err, sql.ErrNoRows)
}

// noSample refuses a move while sample data is in.
func (e *Engine) noSample(ctx context.Context) error {
	in, err := e.SampleIn(ctx)
	if err == nil && in != 0 {
		err = Refusing(409, i18n.T("sample.first", "Sample data is in: remove it first, so what you move in is never mixed with it."))
	}
	return err
}

// LoadSample puts the sample data into an app with nothing in it yet, for an Admin, and
// works it through in the request: it is small, and the person is waiting to see it.
func (e *Engine) LoadSample(ctx context.Context, v *Viewer) (*ImportRun, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	sampling.Lock()
	defer sampling.Unlock()
	if err := e.noSample(ctx); err != nil {
		return nil, err
	}
	names, _ := json.Marshal(e.demo.Held)
	var held bool
	if err := e.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM record r JOIN _object o ON o.id = r.object_id
		WHERE o.name IN (SELECT value FROM json_each(?)) AND r.deleted_at IS NULL)`, string(names)).Scan(&held); err != nil {
		return nil, err
	}
	if held {
		return nil, Refusing(409, i18n.T("sample.only_empty", "Sample data goes only into a CRM with nothing in it yet, and this one has records."))
	}
	var raw bytes.Buffer
	if err := e.demo.Write(&raw, e.Catalog(), v, e.Now()); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(e.Data.Name(), "import"), 0o755); err != nil {
		return nil, err
	}
	var id int64
	if err := e.db.QueryRowContext(ctx, `INSERT INTO import_run (kind, source, file_name, total_bytes, received_bytes, started_at, started_by) VALUES ('sample', '', 'sample.zip', ?1, ?1, ?, ?) RETURNING id`,
		raw.Len(), e.Stamp(), NullID(v.ID)).Scan(&id); err != nil {
		return nil, err
	}
	err := e.fillSample(ctx, v, id, raw.Bytes())
	if err != nil {
		// What came in before it stopped is removed as the rest would be: the run stays, failed, with its Remove.
		e.db.ExecContext(ctx, `DELETE FROM job WHERE kind LIKE 'import_%' AND about = ?`, fmt.Sprint(id))
		return nil, CmpErr(err, e.failImport(ctx, id, err))
	}
	e.Changed(Event{Object: "catalog"})
	return e.RunOf(ctx, id)
}

func (e *Engine) fillSample(ctx context.Context, v *Viewer, id int64, raw []byte) error {
	if err := os.WriteFile(e.importAbs(id, "upload"), raw, 0o644); err != nil {
		return err
	}
	if err := e.Queue(ctx, e.db, "import_stage", fmt.Sprint(id), e.Now()); err != nil {
		return err
	}
	if err := e.through(ctx, "import_stage", id); err != nil {
		return err
	}
	plan, err := e.ImportMapping(ctx, v, id)
	if err != nil {
		return err
	}
	for i := range plan.Mapping.Users {
		plan.Mapping.Users[i].To = v.ID
	}
	if _, err := e.SaveImportMapping(ctx, v, id, plan.Mapping); err != nil {
		return err
	}
	if _, err := e.LoadImport(ctx, v, id, false, false); err != nil {
		return err
	}
	return e.through(ctx, "import_load", id)
}

// RemoveSample takes the sample data out, for an Admin: every record it brought, with their
// activity, changed since or not. What people made themselves stays.
func (e *Engine) RemoveSample(ctx context.Context, v *Viewer) (*ImportRun, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	sampling.Lock()
	defer sampling.Unlock()
	id, err := e.SampleIn(ctx)
	if err != nil {
		return nil, err
	}
	if id == 0 {
		return nil, Refusing(404, i18n.T("sample.none", "There is no sample data in."))
	}
	if _, err := e.UndoImport(ctx, v, id); err != nil {
		return nil, err
	}
	if err := e.through(ctx, "import_undo", id); err != nil {
		return nil, err
	}
	e.Changed(Event{Object: "catalog"})
	return e.RunOf(ctx, id)
}

// through works a run's job to its end within the request that asked for it, a slice at a
// time, waiting a moment whenever another worker holds it.
func (e *Engine) through(ctx context.Context, kind string, run int64) error {
	for {
		var job int64
		var said string
		err := e.db.QueryRowContext(ctx, `SELECT id, error FROM job WHERE kind = ? AND about = ?`, kind, fmt.Sprint(run)).Scan(&job, &said)
		switch {
		case err == sql.ErrNoRows:
			return nil
		case err != nil:
			return err
		case said != "":
			return errors.New(said)
		}
		worked, err := e.work(ctx, job)
		if err != nil {
			return err
		}
		if !worked {
			e.Sleep(20 * time.Millisecond)
		}
	}
}
