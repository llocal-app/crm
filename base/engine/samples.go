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

type Demo struct {
	Held  []string
	Write func(out *bytes.Buffer, c *Catalog, v *Viewer, now time.Time) error
}

const SampleTag = "Sample"

func (e *Engine) Demo(d Demo) { e.demo = d }

var sampling sync.Mutex

func (e *Engine) SampleIn(ctx context.Context) (int64, error) {
	id, _, err := e.SampleState(ctx)
	return id, err
}

func (e *Engine) SampleState(ctx context.Context) (id int64, state string, err error) {
	err = e.db.QueryRowContext(ctx, `SELECT id, state FROM import_run WHERE kind = 'sample' AND state <> 'undone' ORDER BY id DESC LIMIT 1`).Scan(&id, &state)
	return id, state, Ignore(err, sql.ErrNoRows)
}

func (e *Engine) noSample(ctx context.Context) error {
	in, err := e.SampleIn(ctx)
	if err == nil && in != 0 {
		err = Refusing(409, i18n.T("sample.first", "Sample data is in: remove it first, so what you move in is never mixed with it."))
	}
	return err
}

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
		return nil, Refusing(409, i18n.T("sample.only_empty", "Sample data goes in only while {app} has nothing in it yet, and it has records."))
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

func (e *Engine) RemoveSample(ctx context.Context, v *Viewer) (*ImportRun, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	sampling.Lock()
	defer sampling.Unlock()
	id, state, err := e.SampleState(ctx)
	switch {
	case err != nil:
		return nil, err
	case id == 0:
		return nil, Refusing(404, i18n.T("sample.none", "There is no sample data in."))
	case state == "loading":
		return nil, Refusing(409, i18n.T("sample.still_coming", "The sample data is still being added. Remove it once it is in."))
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
