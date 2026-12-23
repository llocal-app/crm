package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

type Undid struct {
	Removed  int64    `json:"removed"`
	Items    int64    `json:"items"`
	Files    int64    `json:"files"`
	Kept     int64    `json:"kept"`
	Line     string   `json:"line"`
	KeptLine string   `json:"kept_line,omitempty"`
	Stayed   []Stayed `json:"stayed,omitempty"`
	At       string   `json:"undone_at,omitempty"`
	Restored int64    `json:"restored,omitempty"`
	Touched  int64    `json:"touched,omitempty"`
	Made     []Made   `json:"made,omitempty"`
	Setup    int64    `json:"setup,omitempty"`
}

// undoneWith are a run and those of its source that were undone before it: what they left, since this one rested on it, goes now.
const undoneWith = `SELECT id FROM import_run WHERE id = ?1 OR state = 'undone' AND source = (SELECT source FROM import_run WHERE id = ?1)`

type Stayed struct {
	Object string `json:"object"`
	ID     int64  `json:"record_id"`
	Name   string `json:"name"`
	Why    string `json:"why"`
}

func (e *Engine) UndoImport(ctx context.Context, v *Viewer, id int64) (*ImportRun, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return nil, err
	}
	switch {
	case r.Undoing:
		return nil, Refusing(409, i18n.T("undo.under_way", "This import is being undone already."))
	case r.State != "done" && r.State != "failed" && (r.StuckJob == 0 || r.DryRun):
		return nil, Refusing(409, i18n.T("undo.not_loaded", "Only a move that has loaded can be undone."))
	case r.UndoBy != "" && e.Now().Format(time.DateOnly) > r.UndoBy:
		return nil, Refusing(400, i18n.T("undo.too_late", "This import can no longer be undone: Undo was there until {day}. Delete what it made from the lists instead.", "day", r.UndoBy))
	}
	if _, err := e.db.ExecContext(ctx, `DELETE FROM job WHERE kind = 'import_load' AND about = ?`, fmt.Sprint(id)); err != nil {
		return nil, err
	}
	if err := e.Queue(ctx, e.db, "import_undo", fmt.Sprint(id), e.Now()); err != nil {
		return nil, err
	}
	return e.RunOf(ctx, id)
}

func (e *Engine) undoJob(ctx context.Context, j *Job) error {
	var id int64
	fmt.Sscan(j.About, &id)
	r, err := e.RunOf(ctx, id)
	if err != nil {
		j.Done = true
		return nil
	}
	until := time.Now().Add(importSlice)
	ctx = context.WithValue(ctx, quiet{}, true)
	if done, err := e.putBack(ctx, j, id, until); err != nil || !done {
		return err
	}
	for time.Now().Before(until) {
		var conversations []int64
		err := Each(ctx, e.db, `SELECT DISTINCT i.conversation_id FROM import_made m JOIN item i ON i.id = m.item_id WHERE m.import_run_id = ? LIMIT 200`, []any{id}, func(rows *sql.Rows) error {
			var c int64
			err := rows.Scan(&c)
			conversations = append(conversations, c)
			return err
		})
		if err != nil || len(conversations) == 0 {
			if err != nil {
				return err
			}
			break
		}
		res, err := e.db.ExecContext(ctx, fmt.Sprintf(`DELETE FROM item WHERE conversation_id IN (%s) AND id IN (SELECT item_id FROM import_made WHERE import_run_id = ?)`, Ints(conversations)), id)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		j.Progress["items"] += n
		if _, err := e.db.ExecContext(ctx, fmt.Sprintf(`DELETE FROM conversation WHERE id IN (%s) AND %s AND NOT EXISTS (SELECT 1 FROM item WHERE conversation_id = conversation.id)`, Ints(conversations), e.talk.loose())); err != nil {
			return err
		}
	}
	if time.Now().After(until) {
		return nil
	}
	res, err := e.db.ExecContext(ctx, `DELETE FROM file WHERE id IN (SELECT file_id FROM import_made WHERE import_run_id = ? AND file_id IS NOT NULL)`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	j.Progress["files"] += n
	c := e.Catalog()
	for time.Now().Before(until) {
		var ids []int64
		err := Each(ctx, e.db, `SELECT x.record_id FROM external_ref x WHERE x.import_run_id IN (`+undoneWith+`) AND x.record_id < ? ORDER BY x.record_id DESC LIMIT 100`,
			[]any{id, cmp.Or(j.Progress["below"], 1<<62)}, func(rows *sql.Rows) error {
				var r int64
				err := rows.Scan(&r)
				ids = append(ids, r)
				return err
			})
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			break
		}
		ids = slices.Compact(ids)
		err = e.Write(ctx, importer(), func(w *Work) error {
			for _, rec := range ids {
				j.Progress["below"] = rec
				keep, err := w.stays(c, id, rec)
				if err != nil {
					return err
				}
				if keep && r.Kind != "sample" {
					j.Progress["kept"]++
					continue
				}
				o, err := w.Kind(rec)
				if err != nil {
					return err
				}
				row, err := w.Row(o, rec, "")
				if err != nil {
					return err
				}
				w.touch(o, row)
				if leaving := e.landings[o.Name].Leaving; leaving != nil {
					if err := leaving(w, rec); err != nil {
						return err
					}
				}
				if err := c.Forget(w.Ctx, w.Tx, o, rec); err != nil {
					return err
				}
				var talk []int64
				if err := Each(w.Ctx, w.Tx, `SELECT conversation_id FROM conversation_link WHERE record_id = ?`, []any{rec}, func(rows *sql.Rows) error {
					var c int64
					err := rows.Scan(&c)
					talk = append(talk, c)
					return err
				}); err != nil {
					return err
				}
				if err := w.Exec(`DELETE FROM record WHERE id = ?`, rec); err != nil {
					return err
				}
				if err := w.Exec(fmt.Sprintf(`DELETE FROM conversation WHERE id IN (%s) AND %s
					AND (NOT EXISTS (SELECT 1 FROM conversation_link WHERE conversation_id = conversation.id) OR NOT EXISTS (SELECT 1 FROM item WHERE conversation_id = conversation.id))`, Ints(talk), e.talk.loose())); err != nil {
					return err
				}
				w.Events = append(w.Events, Event{Object: o.Name})
				j.Progress["removed"]++
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	if time.Now().After(until) {
		return nil
	}
	undid := &Undid{Removed: j.Progress["removed"], Items: j.Progress["items"], Files: j.Progress["files"], Kept: j.Progress["kept"], Restored: j.Progress["restored"], Touched: j.Progress["touched"], At: e.Stamp()}
	err = Each(ctx, e.db, `SELECT r.id, r.object_id, coalesce(r.name, ''), r.updated_by IS NOT NULL OR EXISTS (SELECT 1 FROM conversation_link WHERE record_id = r.id AND created_by IS NOT NULL)
		OR EXISTS (SELECT 1 FROM file WHERE record_id = r.id AND created_by IS NOT NULL) FROM record r WHERE r.id IN (SELECT record_id FROM external_ref WHERE import_run_id = ?) ORDER BY r.id LIMIT 20`,
		[]any{id}, func(rows *sql.Rows) error {
			var s Stayed
			var object int64
			var changed bool
			err := rows.Scan(&s.ID, &object, &s.Name, &changed)
			s.Object, s.Why = c.ByID[object].Name, map[bool]string{true: "changed", false: "pointed at"}[changed]
			undid.Stayed = append(undid.Stayed, s)
			return err
		})
	if err != nil {
		return err
	}
	if e.undoneWhole {
		runs, err := idsIn(ctx, e.db, undoneWith, id)
		if err != nil {
			return err
		}
		for _, run := range runs {
			of, err := e.RunOf(ctx, run)
			if err != nil {
				return err
			}
			stay, err := e.unset(ctx, run)
			if err != nil {
				return err
			}
			if run == id {
				undid.Setup = stay
			}
			if err := e.unmake(ctx, of); err != nil {
				return err
			}
		}
		var stays bool
		if err := e.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM external_ref WHERE import_run_id IN (SELECT id FROM import_run WHERE source = ?))`, r.Source).Scan(&stays); err != nil {
			return err
		}
		if !stays {
			if err := e.emptyPlaces(ctx, r.Source); err != nil {
				return err
			}
		}
		c = e.Catalog()
	} else if ch := r.Summary.Check; ch != nil {
		for _, o := range ch.Objects {
			if o.Object == "setup" {
				undid.Setup += o.Came
			}
		}
	}
	for _, m := range r.Summary.Made {
		if o := c.ByName[m.Object]; m.Value == "" && o != nil && o.RemovedAt == "" && (m.Field == "" || o.byName[m.Field] != nil && o.byName[m.Field].RemovedAt == "") {
			undid.Made = append(undid.Made, m)
		}
	}
	undid.Line = undoLine(undid)
	undid.KeptLine = keptLine(undid)
	r.Summary.Undo = undid
	if r.Kind == "sample" {
		if _, err := e.db.ExecContext(ctx, `DELETE FROM tag WHERE name = ? AND NOT EXISTS (SELECT 1 FROM record_tag WHERE tag_id = tag.id)`, SampleTag); err != nil {
			return err
		}
	}
	raw, _ := json.Marshal(r.Summary)
	if _, err := e.db.ExecContext(ctx, `UPDATE import_run SET state = 'undone', summary = ? WHERE id = ?`, string(raw), id); err != nil {
		return err
	}
	var left, pulls bool
	if err := e.db.QueryRowContext(ctx, `SELECT count(*) > 0, coalesce(sum(connection_id = ?), 0) > 0 FROM import_run WHERE source = ? AND state NOT IN ('undone', 'failed')`, r.Conn, r.Source).Scan(&left, &pulls); err != nil {
		return err
	}
	if e.undoneWhole && (!left || r.Since == nil) {
		// Its columns went to fields that are gone. Who is who holds for the next time.
		if _, err := e.db.ExecContext(ctx, `UPDATE import_mapping SET mapping = json_set(mapping, '$.objects', json('[]')) WHERE source = ?`, r.Source); err != nil {
			return err
		}
	}
	if !pulls && r.Conn != 0 {
		if err := e.disconnect(ctx, r.Conn); err != nil {
			return err
		}
	}
	j.Done = true
	e.Changed(Event{Object: "catalog"})
	return e.Queue(ctx, e.db, "sweep_files", "", e.Now())
}

func (e *Engine) eachSet(ctx context.Context, run int64, told func(id int64, table string, row map[string]any, was string) error) error {
	set, err := Table(ctx, e.db, `SELECT id, tbl, made, was FROM import_set WHERE import_run_id = ? ORDER BY id DESC`, run)
	if err != nil {
		return err
	}
	for _, s := range set {
		rows, err := Table(ctx, e.db, fmt.Sprintf(`SELECT * FROM %s WHERE id = ?`, Ident(Str(s["tbl"]))), s["made"])
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			continue
		}
		if err := told(Num(s["id"]), Str(s["tbl"]), rows[0], Str(s["was"])); err != nil {
			return err
		}
	}
	return nil
}

// unset takes away what a move made in Setup, a pass at a time: what one row was held by may go in the one before.
func (e *Engine) unset(ctx context.Context, run int64) (stay int64, err error) {
	for gone := int64(1); gone > 0 && err == nil; {
		stay, gone, err = e.unsetOnce(ctx, run)
	}
	if err != nil {
		return 0, err
	}
	e.flows.Store(nil)
	return stay, e.Load(ctx)
}

type usedBy struct {
	table, column string
	also          string
}

func (e *Engine) unsetOnce(ctx context.Context, run int64) (stay, gone int64, err error) {
	said, err := e.saidInSetup(ctx)
	if err != nil {
		return 0, 0, err
	}
	uses := map[string][]usedBy{}
	return stay, gone, e.eachSet(ctx, run, func(_ int64, table string, row map[string]any, was string) error {
		now, err := json.Marshal(row)
		if err != nil {
			return err
		}
		if uses[table] == nil {
			if uses[table], err = e.usesOf(ctx, run, table); err != nil {
				return err
			}
		}
		rested := was != "" && string(now) != was || said[table][Num(row["id"])]
		for _, by := range uses[table] {
			if rested {
				break
			}
			if err := e.db.QueryRowContext(ctx, fmt.Sprintf(`SELECT EXISTS (SELECT 1 FROM %s t WHERE t.%s = ?%s)`, Ident(by.table), Ident(by.column), by.also), row["id"]).Scan(&rested); err != nil {
				return err
			}
		}
		if rested {
			stay++
			return nil
		}
		gone++
		_, err = e.db.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE id = ?`, Ident(table)), row["id"])
		return err
	})
}

// usesOf are the columns that hold a row of a table of Setup. What goes with it, and came in the same move, is no use of it.
func (e *Engine) usesOf(ctx context.Context, run int64, table string) ([]usedBy, error) {
	out := []usedBy{}
	err := Each(ctx, e.db, `SELECT t.name, k."from", k.on_delete = 'CASCADE' FROM sqlite_schema t, pragma_foreign_key_list(t.name) k WHERE t.type = 'table' AND k."table" = ?
		AND (k.on_delete <> 'CASCADE' OR NOT EXISTS (SELECT 1 FROM import_run WHERE id = ? AND kind = 'sample'))`, []any{table, run}, func(rows *sql.Rows) error {
		var by usedBy
		var follows bool
		if err := rows.Scan(&by.table, &by.column, &follows); err != nil {
			return err
		}
		pk, err := e.primary(ctx, by.table)
		if follows && pk != "" {
			by.also = fmt.Sprintf(` AND NOT EXISTS (SELECT 1 FROM import_set s WHERE s.import_run_id = %d AND s.tbl = '%s' AND s.made = t.id)`, run, by.table)
		}
		out = append(out, by)
		return err
	})
	for _, held := range e.Catalog().setupTable(table).Held {
		object, field, _ := strings.Cut(held, ".")
		out = append(out, usedBy{table: e.Catalog().ByName[object].Table, column: field})
	}
	return out, err
}

func (e *Engine) unmake(ctx context.Context, r *ImportRun) error {
	by := importer()
	for _, m := range slices.Backward(r.Summary.Made) {
		c := e.Catalog()
		o := c.ByName[m.Object]
		if o == nil || o.RemovedAt != "" {
			continue
		}
		var err error
		stage, staged := strings.CutPrefix(m.Field, stageMade)
		switch f := o.byName[m.Field]; {
		case m.Value != "":
			err = e.unchoose(ctx, o, f, m)
		case staged:
			err = e.unstage(ctx, o, c.stageNamed(o.Name, stage))
		case m.Field == "" && e.Exists(ctx, e.db, `SELECT 1 FROM record WHERE object_id = ?`, o.ID) == sql.ErrNoRows:
			err = e.RemoveObject(ctx, by, o.Name)
		case f != nil && f.RemovedAt == "" && e.Exists(ctx, e.db, fmt.Sprintf(`SELECT 1 FROM %s WHERE %s NOT IN ('', 0)`, Ident(f.Object.Table), Ident(f.Column))) == sql.ErrNoRows:
			if err = e.RemoveField(ctx, by, o.Name, f.Name); err == nil && r.Kind == "sample" {
				_, err = e.db.ExecContext(ctx, `UPDATE job SET run_at = ? WHERE kind = 'drop_field' AND about = ?`, e.Stamp(), fmt.Sprint(f.ID))
			}
		}
		var refusal *Error
		if err != nil && !errors.As(err, &refusal) {
			return err
		}
	}
	return nil
}

// saidInSetup are the rows that Setup's own words point at, by their table.
func (e *Engine) saidInSetup(ctx context.Context) (map[string]map[int64]bool, error) {
	said := map[string]map[int64]bool{}
	for _, part := range e.setupTables {
		// Who a thing is shared with, or has starred it, is no use of it, and goes with it.
		if part.IDs == nil || part.Table == "share" || part.Table == "star" {
			continue
		}
		rows, err := Table(ctx, e.db, fmt.Sprintf(`SELECT * FROM %s`, Ident(part.Table)))
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			part.IDs(e, row, func(in string, one any) any {
				if said[in] == nil {
					said[in] = map[int64]bool{}
				}
				said[in][WholeNum(one)] = true
				return nil
			})
		}
	}
	return said, nil
}

func (e *Engine) unstage(ctx context.Context, o *Object, st *Stage) error {
	if st == nil {
		return nil
	}
	if said, err := e.saidInSetup(ctx); err != nil || said["stage"][st.ID] {
		return err
	}
	for _, f := range o.Fields {
		if f.Type == "stage" && e.Exists(ctx, e.db, fmt.Sprintf(`SELECT 1 FROM %s WHERE %s = ?`, Ident(f.Object.Table), Ident(f.Column)), st.ID) == nil {
			return nil
		}
	}
	return e.ChangeAs(ctx, importer(), "pipeline", "changed", func(tx *sql.Tx, _ *Catalog) (string, any, error) {
		_, err := tx.ExecContext(ctx, `DELETE FROM stage WHERE id = ?`, st.ID)
		return st.Pipeline.Name, map[string]any{"was": st.Name}, err
	})
}

// unchoose takes a choice away that a move brought, where nothing here says it, or gives one its own name back.
func (e *Engine) unchoose(ctx context.Context, o *Object, f *Field, m Made) error {
	if f == nil {
		return nil
	}
	at := slices.IndexFunc(f.Values, func(x Value) bool { return x.Value == m.Value })
	if at < 0 || f.Values[at].Label != m.Label {
		return nil
	}
	now, query, args := slices.Clone(f.Values), `DELETE FROM _picklist_value WHERE field_id = ? AND value = ?`, []any{f.ID, m.Value}
	if m.Was != nil {
		now[at] = *m.Was
		query, args = `UPDATE _picklist_value SET label = ?, color = ?, meaning = nullif(?, '') WHERE field_id = ? AND value = ?`, append([]any{m.Was.Label, m.Was.Color, m.Was.Meaning}, args...)
	} else if said, err := e.choiceSaid(ctx, f, f.Values[at]); err != nil || said {
		return err
	} else {
		now = slices.Delete(now, at, at+1)
	}
	return e.ChangeAs(ctx, importer(), "field", "changed", func(tx *sql.Tx, _ *Catalog) (string, any, error) {
		_, err := tx.ExecContext(ctx, query, args...)
		return o.Name + "." + f.Name, map[string]any{"was": f.Values, "now": now}, err
	})
}

// choiceSaid is whether a record holds a choice, or Setup says it somewhere.
func (e *Engine) choiceSaid(ctx context.Context, f *Field, one Value) (bool, error) {
	err := e.Exists(ctx, e.db, fmt.Sprintf(`SELECT 1 FROM %s WHERE instr(';' || %s || ';', ';' || ? || ';')`, Ident(f.Object.Table), Ident(f.Column)), one.Value)
	if err != sql.ErrNoRows || one.Default {
		return true, Ignore(err, sql.ErrNoRows)
	}
	for _, part := range e.setupTables {
		// What was done here once is no use of it.
		if part.Table == "setup_audit" {
			continue
		}
		rows, err := Table(ctx, e.db, `SELECT * FROM `+Ident(part.Table))
		if err != nil {
			return false, err
		}
		for _, row := range rows {
			for _, said := range row {
				if text, is := said.(string); is && strings.Contains(text, one.Value) {
					return true, nil
				}
			}
		}
	}
	return false, nil
}

func (w *Work) put(o *Object, record int64, values map[string]any) error {
	landing, set, given := w.e.landings[o.Name], map[string]any{}, map[string]any{}
	for name, v := range values {
		if slices.Contains(landing.Sets, name) {
			set[name] = v
		} else {
			given[name] = v
		}
	}
	_, err := setting(w, landing, set, func() (any, error) { return nil, w.Update(o.Name, record, given, nil) })
	return err
}

// Settle changes a record as part of a move that is coming in, so that the move's undo puts it back.
func (w *Work) Settle(run *ImportRun, object string, record int64, values map[string]any) error {
	o := w.C.ByName[object]
	row, err := w.Row(o, record, "")
	if err != nil {
		return err
	}
	if err := w.put(o, record, values); err != nil {
		return err
	}
	var made bool
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT EXISTS (SELECT 1 FROM external_ref WHERE record_id = ? AND import_run_id = ?)`, record, run.ID).Scan(&made); err != nil || made {
		return err
	}
	was := map[string]any{}
	for name := range values {
		was[name] = row[name]
	}
	before, _ := json.Marshal(was)
	after, _ := json.Marshal(values)
	return w.Exec(`INSERT INTO import_changed (import_run_id, record_id, ref, had_ref, was, now) VALUES (?, ?, ?, 0, ?, ?)`, run.ID, record, fmt.Sprintf("settled:%d", record), string(before), string(after))
}

// Settled says that a row of Setup was made for a move, whose undo takes it away while nobody has changed it.
func (w *Work) Settled(run *ImportRun, table string, id int64) error {
	return w.Exec(`INSERT INTO import_set (import_run_id, tbl, made) VALUES (?, ?, ?)`, run.ID, table, id)
}

func (e *Engine) putBack(ctx context.Context, j *Job, run int64, until time.Time) (bool, error) {
	type change struct {
		id, record int64
		ref        string
		had        bool
		hash       sql.NullString
		was, now   map[string]any
	}
	for time.Now().Before(until) {
		var list []change
		err := Each(ctx, e.db, `SELECT id, record_id, ref, had_ref, ref_hash, was, now FROM import_changed WHERE import_run_id = ? ORDER BY id DESC LIMIT 100`, []any{run}, func(rows *sql.Rows) error {
			var c change
			var was, now string
			if err := rows.Scan(&c.id, &c.record, &c.ref, &c.had, &c.hash, &was, &now); err != nil {
				return err
			}
			list = append(list, c)
			return CmpErr(json.Unmarshal([]byte(was), &list[len(list)-1].was), json.Unmarshal([]byte(now), &list[len(list)-1].now))
		})
		if err != nil || len(list) == 0 {
			return err == nil, err
		}
		err = e.Write(ctx, importer(), func(w *Work) error {
			for _, c := range list {
				if item := Num(asStored(c.was["_item"])); item != 0 {
					res, err := w.Tx.ExecContext(w.Ctx, `UPDATE item SET body = ?, doc = ?, updated_at = ? WHERE id = ? AND updated_at IS ?`, c.was["body"], c.was["doc"], c.was["updated_at"], item, c.now["updated_at"])
					if err != nil {
						return err
					}
					n, _ := res.RowsAffected()
					j.Progress[map[bool]string{true: "touched", false: "restored"}[n == 0]]++
					if err := CmpErr(w.found(item), w.Exec(`DELETE FROM import_changed WHERE id = ?`, c.id)); err != nil {
						return err
					}
					continue
				}
				o, err := w.Kind(c.record)
				if err != nil {
					return err
				}
				row, err := w.Row(o, c.record, "")
				if err != nil {
					return err
				}
				put, since := map[string]any{}, false
				for name, now := range c.now {
					if !Same(asStored(row[name]), asStored(now)) && fmt.Sprint(row[name]) != fmt.Sprint(asStored(now)) {
						since = true
						continue
					}
					put[name] = asStored(c.was[name])
				}
				var refusal *Error
				if err := w.within(w.Ctx, w.V, func(w *Work) error { return w.put(o, c.record, put) }); errors.As(err, &refusal) {
					since, put = true, nil
				} else if err != nil {
					return err
				}
				j.Progress[map[bool]string{true: "touched", false: "restored"}[since]]++
				if c.had {
					var loaded sql.NullString
					if err := w.Tx.QueryRowContext(w.Ctx, `SELECT loaded FROM external_ref WHERE ref = ?`, c.ref).Scan(&loaded); err != nil {
						return err
					}
					if base := sums(loaded); base != nil {
						for name, v := range put {
							base[name] = sumOf(v)
						}
						raw, _ := json.Marshal(base)
						loaded.String = string(raw)
					}
					err = w.Exec(`UPDATE external_ref SET content_hash = ?, loaded = ? WHERE ref = ?`, c.hash, loaded, c.ref)
				} else {
					err = w.Exec(`DELETE FROM external_ref WHERE ref = ? AND import_run_id IS NULL`, c.ref)
				}
				if err != nil {
					return err
				}
				if err := w.Exec(`DELETE FROM import_changed WHERE id = ?`, c.id); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return false, err
		}
	}
	return false, nil
}

func asStored(v any) any {
	if n, ok := v.(float64); ok && n == float64(int64(n)) {
		return int64(n)
	}
	return v
}

func undoLine(u *Undid) string {
	with := []string{}
	if u.Items > 0 {
		with = append(with, map[bool]string{true: "the 1 activity", false: fmt.Sprintf("the %s activities", thousands(u.Items))}[u.Items == 1])
	}
	if u.Files > 0 {
		with = append(with, map[bool]string{true: "the 1 file", false: fmt.Sprintf("the %s files", thousands(u.Files))}[u.Files == 1])
	}
	line := fmt.Sprintf("Removed %s", Count(int(u.Removed), "record"))
	if len(with) > 0 {
		line += ", and " + strings.Join(with, " and ") + " that came with them"
	}
	return line + "."
}

func keptLine(u *Undid) string {
	changed, pointed := 0, 0
	for _, s := range u.Stayed {
		if s.Why == "changed" {
			changed++
		} else {
			pointed++
		}
	}
	switch {
	case u.Kept == 0:
		return ""
	case pointed == 0:
		return fmt.Sprintf("Kept %s changed here since.", Count(int(u.Kept), "record"))
	case changed == 0:
		return fmt.Sprintf("Kept %s that something here points at.", Count(int(u.Kept), "record"))
	}
	return fmt.Sprintf("Kept %s changed here since, or that something here points at.", Count(int(u.Kept), "record"))
}

func (w *Work) stays(c *Catalog, run, rec int64) (bool, error) {
	var by sql.NullInt64
	var written int
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT updated_by, EXISTS (SELECT 1 FROM conversation_link WHERE record_id = ?1 AND created_by IS NOT NULL)
		OR EXISTS (SELECT 1 FROM file WHERE record_id = ?1 AND created_by IS NOT NULL) FROM record WHERE id = ?1`, rec).Scan(&by, &written); err != nil {
		return false, Ignore(err, sql.ErrNoRows)
	}
	if by.Valid || written == 1 {
		return true, nil
	}
	o, err := w.Kind(rec)
	if err != nil {
		return false, err
	}
	for _, p := range c.Pointing(o) {
		var n int
		err := w.Tx.QueryRowContext(w.Ctx, fmt.Sprintf(`SELECT EXISTS (SELECT 1 FROM %s t WHERE t.%s = ?2 AND t.id <> ?2
			AND NOT EXISTS (SELECT 1 FROM external_ref x WHERE x.record_id = t.id AND x.import_run_id IN (`+undoneWith+`) AND (SELECT updated_by FROM record WHERE id = t.id) IS NULL))`,
			Ident(p.Field.Object.Table), Ident(p.Field.Column)), run, rec).Scan(&n)
		if err != nil {
			return false, err
		}
		if n == 1 {
			return true, nil
		}
	}
	return false, nil
}
