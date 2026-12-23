package engine

import (
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/llocal-app/crm/base/bundle"
	"github.com/llocal-app/crm/base/i18n"
)

type Demo struct {
	Held   []string
	Write  func(out *bytes.Buffer, c *Catalog, v *Viewer, now time.Time) error
	Linked []Pairing
}

type Pairing struct{ Object, Title, App, Kind, Words string }

const SampleTag = "Sample"

func (e *Engine) Demo(d Demo) { e.demo = d }

var sampling sync.Mutex

func (e *Engine) SampleIn(ctx context.Context) (int64, error) {
	id, _, err := e.SampleState(ctx)
	return id, err
}

func (e *Engine) SampleState(ctx context.Context) (id int64, state string, err error) {
	err = e.db.QueryRowContext(ctx, `SELECT id, coalesce((SELECT iif(failed_at IS NULL, 'undoing', 'stuck') FROM job WHERE kind = 'import_undo' AND about = CAST(r.id AS TEXT)), state)
		FROM import_run r WHERE kind = 'sample' AND state <> 'undone' ORDER BY id DESC LIMIT 1`).Scan(&id, &state)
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
	id, err := e.atOnce(ctx, v, "sample", raw.Bytes(), func(m *Mapping) error {
		for i := range m.Users {
			m.Users[i].To = v.ID
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	e.Changed(Event{Object: "catalog"})
	return e.RunOf(ctx, id)
}

func (e *Engine) LinkSample(ctx context.Context, v *Viewer) (linked int, err error) {
	if err := OnlyAdmin(v); err != nil {
		return 0, err
	}
	if _, state, err := e.SampleState(ctx); err != nil || state != "done" {
		return 0, err
	}
	for _, p := range e.demo.Linked {
		if e.sibling(p.App) == nil {
			continue
		}
		here, err := e.List(ctx, v, Query{Object: p.Object, Fields: []string{"id"}, Filters: []Filter{{e.Catalog().ByName[p.Object].title.Name, "=", p.Title}}, Tag: SampleTag, Limit: 1})
		if err != nil {
			return linked, err
		}
		there, err := e.FindThere(ctx, v, p.App, p.Words, p.Kind)
		if err != nil {
			return linked, err
		}
		if i := slices.IndexFunc(there, func(x LinkedRecord) bool { return x.Sample && x.Tone != "done" }); i >= 0 && len(here.Records) > 0 {
			if _, err := e.Bind(ctx, v, p.Object, Num(here.Records[0]["id"]), p.App, p.Kind, there[i].ID); err != nil {
				return linked, err
			}
			linked++
		}
	}
	return linked, nil
}

// asNew is the kind of a move that begins something of the app's own, which nothing here remembers as a move once it is in.
const asNew = "template"

// Anew is what the records of a bundle begun from lack, by object and field, and what of Setup it brings is v's own to
// make: fields by their labels, stages by their names.
type Anew struct {
	Given  map[string]map[string]string
	Theirs []string
}

// BeginFrom makes what a bundle holds as though v had made it now, and nothing v couldn't make: what the company would have
// more of (a field, a choice, a record of a kind v doesn't make) is an Admin's to begin. It says what came of each object. One row refused is all of it refused. Its flows land switched off, and on
// are those that were on where they come from, for whoever began it to switch on once it is theirs.
func (e *Engine) BeginFrom(ctx context.Context, v *Viewer, raw []byte, in Anew) (came map[string][]int64, on []int64, err error) {
	admin := &Viewer{ID: v.ID, Name: v.Name, Admin: true, Through: v.Through}
	id, err := e.atOnce(ctx, admin, asNew, raw, func(m *Mapping) error {
		if more := slices.DeleteFunc(m.brings(), func(one string) bool { return slices.Contains(in.Theirs, one) }); len(more) > 0 && !v.Admin {
			return onlyAnAdminBegins(more)
		}
		for i := range m.Objects {
			m.Objects[i].Defaults = in.Given[m.Objects[i].To]
		}
		return nil
	})
	if id == 0 {
		return nil, nil, err
	}
	r, failed := e.RunOf(ctx, id)
	if failed != nil {
		return nil, nil, failed
	}
	came = map[string][]int64{}
	if failed := Each(ctx, e.db, `SELECT o.name, r.id FROM external_ref x JOIN record r ON r.id = x.record_id JOIN _object o ON o.id = r.object_id WHERE x.import_run_id = ?`, []any{id}, func(rows *sql.Rows) error {
		var object string
		var record int64
		err := rows.Scan(&object, &record)
		came[object] = append(came[object], record)
		return err
	}); failed != nil {
		return nil, nil, errors.Join(err, failed)
	}
	if err == nil && len(r.Summary.Check.Refused) > 0 {
		first := r.Summary.Check.Refused[0]
		err = Refusing(409, i18n.T("begin.refused", "{name}: {why}", "name", cmp.Or(first.Name, first.ID), "why", first.Note))
	}
	for _, object := range slices.Sorted(maps.Keys(came)) {
		o := e.Catalog().ByName[object]
		if err != nil || o.Kind != "record" || e.Access.May(v, o, "create") {
			continue
		}
		// One with a scope is asked of the record it hangs on, which v has just begun, but for what hangs on none.
		theirs := e.scoped[object] != nil
		if common := e.landings[object].Common; common != nil {
			err = e.Write(ctx, importer(), func(w *Work) (err error) {
				for _, id := range came[object] {
					if all, failed := common(w, id); all || failed != nil {
						theirs, err = false, CmpErr(err, failed)
					}
				}
				return err
			})
		}
		if err == nil && !theirs {
			err = onlyAnAdminBegins([]string{o.Label})
		}
	}
	if err == nil {
		on, err = e.wereOn(ctx, id, raw)
	}
	if err != nil {
		if _, failed := e.UndoImport(ctx, admin, id); failed != nil {
			return nil, nil, errors.Join(err, failed)
		} else if failed := e.through(ctx, "import_undo", id); failed != nil {
			return nil, nil, errors.Join(err, failed)
		}
	}
	if failed := e.Write(ctx, importer(), func(w *Work) error {
		if err := w.Exec(`UPDATE record SET created_by = ? WHERE id IN (SELECT record_id FROM external_ref WHERE import_run_id = ?)`, NullID(v.ID), id); err != nil {
			return err
		}
		if err := w.Exec(`DELETE FROM import_mapping WHERE source = ?`, r.Source); err != nil {
			return err
		}
		return w.Exec(`DELETE FROM external_ref WHERE ref LIKE ? || ':%'`, r.Source)
	}); failed != nil {
		return nil, nil, errors.Join(err, failed)
	}
	e.Changed(Event{Object: "catalog"})
	return came, on, CmpErr(err, e.ForgetImport(ctx, admin, id))
}

func (e *Engine) wereOn(ctx context.Context, run int64, raw []byte) (on []int64, err error) {
	b, err := bundle.Read(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, err
	}
	stage, err := e.Staging(run, false)
	if err != nil {
		return nil, err
	}
	defer stage.Close()
	err = b.SetupRows("flow", 1, func(_ int64, row map[string]any) error {
		if WholeNum(row["is_active"]) == 0 {
			return nil
		}
		here, err := idsIn(ctx, stage, `SELECT new FROM setup_id WHERE tbl = 'flow' AND old = ?`, WholeNum(row["id"]))
		on = append(on, here...)
		return err
	})
	return on, err
}

func onlyAnAdminBegins(what []string) error {
	return Refusing(403, i18n.T("begin.brings", "It needs what the company doesn’t have yet: {what}. An Admin has to begin the first one from it.", "what", strings.Join(what, ", ")))
}

// brings is what a load would make in Setup, by its label.
func (m *Mapping) brings() (more []string) {
	for _, om := range m.Objects {
		if om.Make {
			more = append(more, labelOf(om.Label, om.Source))
		}
		more = append(more, om.Formulas...)
		for _, fm := range om.Fields {
			if fm.To == "" {
				continue
			}
			if fm.Make {
				more = append(more, fm.Label)
			}
			more = append(more, fm.Adds...)
			for there, to := range fm.Values {
				if to == newStage {
					more = append(more, there)
				}
			}
		}
	}
	slices.Sort(more)
	return slices.Compact(more)
}

func (e *Engine) atOnce(ctx context.Context, v *Viewer, kind string, raw []byte, settle func(*Mapping) error) (id int64, err error) {
	if err := os.MkdirAll(filepath.Join(e.Data.Name(), "import"), 0o755); err != nil {
		return 0, err
	}
	if err := e.db.QueryRowContext(ctx, `INSERT INTO import_run (kind, source, file_name, total_bytes, received_bytes, started_at, started_by) VALUES (?1, '', ?1 || '.zip', ?2, ?2, ?3, ?4) RETURNING id`,
		kind, len(raw), e.Stamp(), NullID(v.ID)).Scan(&id); err != nil {
		return 0, err
	}
	err = func() error {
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
		if err := settle(&plan.Mapping); err != nil {
			return err
		}
		if _, err := e.SaveImportMapping(ctx, v, id, plan.Mapping); err != nil {
			return err
		}
		if _, err := e.LoadImport(ctx, v, id, false, false); err != nil {
			return err
		}
		return e.through(ctx, "import_load", id)
	}()
	if err != nil {
		e.db.ExecContext(ctx, `DELETE FROM job WHERE kind LIKE 'import_%' AND about = ?`, fmt.Sprint(id))
		return id, CmpErr(err, e.failImport(ctx, id, err))
	}
	return id, nil
}

func (e *Engine) RemoveSample(ctx context.Context, v *Viewer) (*ImportRun, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	sampling.Lock()
	defer sampling.Unlock()
	r, err := e.TakeOutSample(ctx, v)
	if err != nil {
		return nil, err
	}
	if err := e.through(ctx, "import_undo", r.ID); err != nil {
		return nil, err
	}
	return e.RunOf(ctx, r.ID)
}

// TakeOutSample answers at once, and the sample goes as a job.
func (e *Engine) TakeOutSample(ctx context.Context, v *Viewer) (*ImportRun, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	id, state, err := e.SampleState(ctx)
	switch {
	case err != nil:
		return nil, err
	case id == 0:
		return nil, Refusing(404, i18n.T("sample.none", "There is no sample data in."))
	case state == "loading":
		return nil, Refusing(409, i18n.T("sample.still_coming", "The sample data is still being added. Remove it once it is in."))
	}
	r, err := e.UndoImport(ctx, v, id)
	if err == nil {
		e.Changed(Event{Object: "catalog"})
	}
	return r, err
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
