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
	"maps"
	"math/big"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/llocal-app/crm/base/bundle"
)

// LoadImport starts a run's load as jobs, or with dry its trial, which does everything but
// keep what it wrote. A mapping with anything red is not loaded; a load that would not fit
// on the disk is refused before it starts, with what it needs.
func (e *Engine) LoadImport(ctx context.Context, v *Viewer, id int64, dry, flowsOn bool) (*ImportRun, error) {
	if err := admin(v); err != nil {
		return nil, err
	}
	plan, err := e.ImportMapping(ctx, v, id)
	if err != nil {
		return nil, err
	}
	r := plan.Run
	switch {
	case r.State == "loading" || r.State == "checking":
		return nil, refuse(409, "This import is loading already.")
	case r.State != "mapping" && r.State != "ready":
		return nil, refuse(409, "This import can't be loaded now: it is %s.", r.State)
	case plan.Problems > 0:
		return nil, refuse(400, "%s in the mapping %s you first: %s", count(plan.Problems, "thing"), map[bool]string{true: "needs", false: "need"}[plan.Problems == 1], firstProblem(&plan.Mapping))
	}
	// What is loaded is the mapping the screen shows: the kept one with what this file adds.
	if plan, err = e.SaveImportMapping(ctx, v, id, plan.Mapping); err != nil {
		return nil, err
	}
	if !dry && plan.Need > plan.Free {
		return nil, refuse(400, "This move needs about %s on disk, and %s is free. %s", Bytes(plan.Need), Bytes(plan.Free), e.larger(plan.Need))
	}
	if r.IsPull {
		if err := e.takeMatches(ctx, v, id); err != nil {
			return nil, err
		}
	}
	if _, err := e.db.ExecContext(ctx, `UPDATE import_run SET state = 'loading', is_dry_run = ?, has_flows_on = ?, error = '' WHERE id = ?`, dry, flowsOn, id); err != nil {
		return nil, err
	}
	if err := e.Queue(ctx, e.db, "import_load", fmt.Sprint(id), e.Now()); err != nil {
		return nil, err
	}
	return e.run(ctx, id)
}

func count(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

// firstProblem is the first thing a mapping needs fixed, said of the object or the field by
// what people call it.
func firstProblem(m *Mapping) string {
	for _, om := range m.Objects {
		object := labelOf(om.Label, om.Source)
		if om.Problem != "" {
			return object + ": " + om.Problem
		}
		for _, fm := range om.Fields {
			if fm.Problem != "" {
				return labelOf(fm.Label, fm.Source) + " (" + object + "): " + fm.Problem
			}
		}
	}
	return ""
}

// loader is one slice of a load: the run, its mapping resolved onto the catalog, and the
// people and keys it has looked up so far.
type loader struct {
	e     *Engine
	r     *ImportRun
	c     *Catalog
	stage *sql.DB
	dry   bool
	order []*ObjectMap
	maps  map[string]*ObjectMap
	users map[string]int64
	// waiting are the people there not here yet, by their id there: their source_owner row.
	waiting map[string]int64
	owner   *Field
	creator *Field
}

// staged is a row of staging, and what became of it.
type staged struct {
	id      int64
	object  string
	source  string
	content string
	line    bundle.Line
	state   string
	note    string
	record  int64
	waiting bool
	empty   int
	done    bool
	// changed is what it changed in a record that was here before it: each field as it was and
	// as it is now, as JSON.
	changed string
	// mine: it landed on a record another row of this run made.
	mine bool
	// wants are, of a refused row, the fields its refusal names and what the row has for each.
	wants map[string]any
	// waitingFor are the lookups the first pass left for the second.
	waitingFor []string
}

func (e *Engine) loader(ctx context.Context, r *ImportRun) (*loader, error) {
	m, err := e.keptMapping(ctx, r.Source)
	if err != nil || m == nil {
		return nil, cmpErr(err, fmt.Errorf("import %d has no mapping kept", r.ID))
	}
	db, err := e.staging(r.ID, false)
	if err != nil {
		return nil, err
	}
	c := e.Catalog()
	l := &loader{e: e, r: r, c: c, stage: db, dry: r.DryRun, maps: map[string]*ObjectMap{}, users: map[string]int64{}, waiting: map[string]int64{},
		owner: c.objects["record"].byName["owner_id"], creator: c.objects["record"].byName["created_by"]}
	for i := range m.Objects {
		om := &m.Objects[i]
		l.maps[om.Source] = om
		if om.To != "" {
			l.order = append(l.order, om)
		}
	}
	for _, u := range m.Users {
		l.users[u.Source] = u.To
	}
	// What is pointed at goes first; then people before the leads that may be them, and items and files last.
	rank := func(om *ObjectMap) int {
		switch om.To {
		case "activity":
			return 3
		case "file":
			return 4
		case "contact":
			return 0
		case "lead":
			return 1
		}
		return 2
	}
	depends := func(a, b *ObjectMap) bool { // a points at b, or must follow it
		if a.To == "lead" && b.To == "contact" || rank(a) >= 3 && rank(b) < rank(a) {
			return true
		}
		so := sourceObject(&r.manifest, a.Source)
		for _, f := range so.Fields {
			if f.Type == "lookup" && f.Lookup == b.Source && a != b {
				for _, fm := range a.Fields {
					if fm.Source == f.Name && fm.To != "" {
						return true
					}
				}
			}
		}
		return false
	}
	var sorted []*ObjectMap
	placed := map[*ObjectMap]bool{}
	for len(sorted) < len(l.order) {
		var next *ObjectMap
		for _, om := range l.order {
			if placed[om] {
				continue
			}
			ready := true
			for _, other := range l.order {
				if !placed[other] && other != om && depends(om, other) && !depends(other, om) {
					ready = false
				}
			}
			if ready && (next == nil || rank(om) < rank(next)) {
				next = om
			}
		}
		if next == nil { // a ring of lookups: the second pass fills what the first could not
			for _, om := range l.order {
				if !placed[om] && (next == nil || rank(om) < rank(next)) {
					next = om
				}
			}
		}
		placed[next], sorted = true, append(sorted, next)
	}
	l.order = sorted
	return l, nil
}

var errDry = errors.New("a trial keeps nothing")

// mergedBefore ends the note of a row that is one with a record it joined in an earlier run:
// nothing is written for it this time.
const mergedBefore = ", as before."

// twice begins the note of a row that updated a record this same run made: the file holds it
// more than once, and nothing that was here before was touched.
const twice = "In the file more than once"

// loadJob does a slice of a load. Phase 1 makes or updates each row's record by its key, in
// the order of what points at what; phase 2 fills the lookups the first could not; phase 3
// takes the files; phase 4 puts back how the CRM was set up, from a bundle that carries it;
// phase 5 checks it all against the source. A trial does each phase's
// writes and then undoes them.
func (e *Engine) loadJob(ctx context.Context, j *Job) error {
	var id int64
	fmt.Sscan(j.About, &id)
	r, err := e.run(ctx, id)
	if err != nil || r.State != "loading" && r.State != "checking" {
		j.Done = true
		return nil
	}
	l, err := e.loader(ctx, r)
	if err != nil {
		j.Done, j.Stop = true, true
		return cmpErr(e.failImport(ctx, id, err), err)
	}
	defer l.stage.Close()
	if !r.FlowsOn {
		ctx = context.WithValue(ctx, quiet{}, true)
	}
	until := time.Now().Add(importSlice)
	// The planner's statistics are of the file before the load: every 20 slices they are taken
	// again, or a join to record that was cheap on a small file is a scan of a large one.
	if j.Progress["slices"]++; j.Progress["slices"]%20 == 1 {
		if _, err := e.db.ExecContext(ctx, `PRAGMA analysis_limit = 400; PRAGMA optimize = 0x10002`); err != nil {
			return err
		}
	}
	switch j.Progress["phase"] {
	case 0:
		if _, err := l.stage.ExecContext(ctx, `UPDATE import_row SET state = 'staged', note = '', record_id = NULL, is_waiting = 0, empty_lookups = 0, changed = '', wants = '' WHERE content <> ''`); err != nil {
			return err
		}
		j.Progress["phase"], j.Progress["object"], j.Progress["after"] = 1, 0, 0
		return nil
	case 1, 2:
		phase := j.Progress["phase"]
		for o := j.Progress["object"]; o < int64(len(l.order)); o++ {
			om := l.order[o]
			if om.To == "file" || phase == 2 && (om.To == "activity" || l.dry) {
				continue
			}
			for time.Now().Before(until) {
				rows, err := l.rows(ctx, om.Source, j.Progress["after"], phase == 2 && !l.dry, 100)
				if err != nil {
					return err
				}
				if len(rows) == 0 {
					break
				}
				if phase == 1 {
					err = l.first(ctx, om, rows, until)
				} else {
					err = l.second(ctx, om, rows, until)
				}
				if err != nil {
					return err
				}
				for _, s := range rows {
					if s.done {
						j.Progress["after"] = s.id
					}
				}
			}
			if time.Now().After(until) {
				j.Progress["object"] = o
				return nil
			}
			j.Progress["after"] = 0
		}
		if phase == 1 && l.dry {
			if err := l.dryLookups(ctx); err != nil {
				return err
			}
		}
		j.Progress["phase"], j.Progress["object"], j.Progress["after"] = phase+1, 0, 0
		return nil
	case 3:
		for o := j.Progress["object"]; o < int64(len(l.order)); o++ {
			om := l.order[o]
			if om.To != "file" {
				continue
			}
			b, done, err := e.files(r)
			if err != nil {
				return err
			}
			for time.Now().Before(until) {
				rows, err := l.rows(ctx, om.Source, j.Progress["after"], false, 1)
				if err != nil || len(rows) == 0 {
					done()
					if err != nil {
						return err
					}
					break
				}
				if err := l.file(ctx, om, b, &rows[0]); err != nil {
					done()
					return err
				}
				if err := l.keep(ctx, rows); err != nil {
					done()
					return err
				}
				j.Progress["after"] = rows[0].id
			}
			if time.Now().After(until) {
				done()
				j.Progress["object"] = o
				return nil
			}
			done()
			j.Progress["after"] = 0
		}
		j.Progress["phase"] = 4
		return nil
	case 4:
		if !l.dry && len(r.manifest.Setup) > 0 && r.Kind == "bundle" {
			_, b, done, err := e.source(r)
			if err != nil {
				return err
			}
			finished, err := l.setup(ctx, j, b, func() bool { return time.Now().After(until) })
			done()
			if err != nil || !finished {
				return err
			}
		}
		j.Progress["phase"] = 5
		_, err := e.db.ExecContext(ctx, `UPDATE import_run SET state = 'checking' WHERE id = ?`, id)
		return err
	}
	check, err := e.check(ctx, r, l)
	if err != nil {
		return err
	}
	j.Done = true
	summary := r.summary
	state, finished := "done", any(e.now())
	if l.dry {
		summary.Trial, state, finished = check, "ready", nil
	} else {
		summary.Check = check
	}
	raw, _ := json.Marshal(summary)
	if _, err := e.db.ExecContext(ctx, `UPDATE import_run SET state = ?, is_dry_run = 0, summary = ?, finished_at = coalesce(?, finished_at) WHERE id = ?`, state, string(raw), finished, id); err != nil {
		return err
	}
	if !l.dry {
		if err := e.Queue(ctx, e.db, "import_tidy", fmt.Sprint(id), e.Now().AddDate(0, 0, 7)); err != nil {
			return err
		}
		var waiting int
		if err := e.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM source_owner WHERE user_id IS NULL AND team_id IS NULL)`).Scan(&waiting); err != nil || waiting == 0 {
			return err
		}
		return e.Queue(ctx, e.db, "import_owners", "", e.Now())
	}
	return nil
}

// rows reads the next rows of an object from staging, those still to load, or with waiting
// those whose lookups wait for the second pass.
func (l *loader) rows(ctx context.Context, object string, after int64, waiting bool, most int) ([]staged, error) {
	query := `SELECT id, source_id, content, record_id, state, note, is_waiting, empty_lookups, changed FROM import_row WHERE source_object = ? AND id > ? AND state = 'staged' ORDER BY id LIMIT ?`
	if waiting {
		query = `SELECT id, source_id, content, record_id, state, note, is_waiting, empty_lookups, changed FROM import_row WHERE source_object = ? AND id > ? AND is_waiting = 1 ORDER BY id LIMIT ?`
	}
	var out []staged
	err := each(ctx, l.stage, query, []any{object, after, most}, func(rows *sql.Rows) error {
		s := staged{object: object}
		var record sql.NullInt64
		if err := rows.Scan(&s.id, &s.source, &s.content, &record, &s.state, &s.note, &s.waiting, &s.empty, &s.changed); err != nil {
			return err
		}
		s.record = record.Int64
		if err := unstage(s.content, &s.line); err != nil {
			return err
		}
		out = append(out, s)
		return nil
	})
	return out, err
}

// keep writes what became of rows into staging.
func (l *loader) keep(ctx context.Context, rows []staged) error {
	tx, err := l.stage.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, s := range rows {
		if !s.done {
			continue
		}
		// A trial keeps the record a row would land on only where it was here before the trial:
		// what the trial made is gone.
		record := nullID(s.record)
		if l.dry && (s.state == "made" || s.mine) {
			record = nil
		}
		wants := ""
		if s.state == "refused" && len(s.wants) > 0 {
			raw, _ := json.Marshal(s.wants)
			wants = string(raw)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE import_row SET state = ?, note = ?, record_id = ?, is_waiting = ?, empty_lookups = ?, changed = ?, wants = ? WHERE id = ?`,
			s.state, s.note, record, s.waiting, s.empty, s.changed, wants, s.id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// first loads rows as one transaction on the one writer, each behind a savepoint so a row
// refused undoes only itself, until the slice's time is up. A trial undoes the transaction.
func (l *loader) first(ctx context.Context, om *ObjectMap, rows []staged, until time.Time) error {
	err := l.e.write(ctx, importer(), func(w *work) error {
		for i := range rows {
			if i > 0 && time.Now().After(until) {
				break
			}
			s := &rows[i]
			if err := l.row(w, om, s); err != nil {
				return err
			}
			s.done = true
		}
		if l.dry {
			return errDry
		}
		return nil
	})
	if err != nil && err != errDry {
		return err
	}
	if l.dry {
		// What the trial wrote, the people kept by name among it, is gone.
		l.waiting = map[string]int64{}
	}
	return l.keep(ctx, rows)
}

// made is whether this run made a record: a row like it is then the same thing in the file
// again, not something that was here before.
func (l *loader) made(w *work, record int64) (mine bool, err error) {
	err = w.tx.QueryRowContext(w.ctx, `SELECT EXISTS (SELECT 1 FROM external_ref WHERE record_id = ? AND import_run_id = ?)`, record, l.r.ID).Scan(&mine)
	return mine, err
}

// key is a row's one key: what external_ref and item.ref hold for it.
// A sheet with no id column names its rows by their place, which is no identity: their key is
// of this file alone, by its content, so another file of the same name never finds them, and
// its rows find a record by what identifies them.
func (l *loader) key(object, id string) string {
	if l.r.Kind == "spreadsheet" && strings.HasPrefix(id, "row ") {
		id += "@" + l.r.summary.File
	}
	return l.r.Source + ":" + object + ":" + id
}

// hash is what a row was when it was loaded, under the mapping it was loaded with: a second
// run passes over a row whose hash is the same.
func hash(content string, om *ObjectMap) string {
	h := sha256.New()
	h.Write([]byte(content))
	mapped, _ := json.Marshal(om.Fields)
	h.Write(mapped)
	h.Write([]byte(om.To))
	return hex.EncodeToString(h.Sum(nil))[:32]
}

// row loads one row: by its key it is made, updated or found unchanged; a person is merged
// by email; a spreadsheet's row like a record already here does what the mapping says.
func (l *loader) row(w *work, om *ObjectMap, s *staged) error {
	key, sum := l.key(om.Source, s.source), hash(s.content, om)
	if om.To == "activity" {
		return l.item(w, om, s, key)
	}
	o := l.c.objects[om.To]
	var ref struct {
		record  int64
		hash    sql.NullString
		deleted sql.NullString
		run     sql.NullInt64
		name    string
		loaded  sql.NullString
	}
	err := w.tx.QueryRowContext(w.ctx, `SELECT x.record_id, x.content_hash, (SELECT deleted_at FROM record WHERE id = x.record_id), x.import_run_id,
		(SELECT name FROM record WHERE id = x.record_id), x.loaded FROM external_ref x WHERE x.ref = ?`, key).
		Scan(&ref.record, &ref.hash, &ref.deleted, &ref.run, &ref.name, &ref.loaded)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	found, hadHash := err == nil, ref.hash
	// One of two systems' accounts a person said is the same as a record here: it only fills
	// what that record lacks, run after run.
	same := found && !ref.run.Valid && strings.HasPrefix(ref.hash.String, "same:")
	if same && ref.hash.String == "same:"+sum {
		ref.hash.String = sum
	}
	switch {
	case found && ref.deleted.Valid:
		s.state, s.note = "refused", "It was deleted here. Restore it from the Recycle Bin, then run the import again to bring it back."
		return nil
	case found && ref.hash.String == sum && !ref.run.Valid:
		// Matched to a record already here, as it was the last time.
		s.state, s.record, s.note = "merged", ref.record, fmt.Sprintf("One with %s"+mergedBefore, cmp.Or(ref.name, "a record here"))
		return nil
	case found && ref.hash.String == sum && (ref.loaded.Valid || l.r.Since != nil):
		s.state, s.record = "unchanged", ref.record
		return nil
	}
	values, problems, err := l.values(w.ctx, w.tx, om, s, false)
	if err != nil {
		return err
	}
	if team := l.team(w, s.line); team != 0 && o.Kind == "record" {
		values["owner_team_id"] = team
	}
	owner, pending := l.who(w, cmp.Or(s.line.Owner, ownerValue(om, s)))
	created, createdPending := l.who(w, s.line.CreatedBy)
	if owner != 0 && o.Kind == "record" {
		values["owner_id"] = owner
	}
	delete(values, "_owner")
	if len(problems) > 0 {
		s.state, s.note = "refused", strings.Join(problems, " ")
		return nil
	}
	record, state, note, matched := ref.record, "", "", false
	if same {
		state, matched, note = "merged", true, fmt.Sprintf("One with %s, as you said.", cmp.Or(ref.name, "a record here"))
		sum = "same:" + sum
	}
	// here: the record was here before this row, and is not one this source made and nobody
	// has changed since. What it has stays, unless the person chose to replace it.
	here := found && (same || !ref.run.Valid)
	if found && !here {
		var by sql.NullInt64
		if err := w.tx.QueryRowContext(w.ctx, `SELECT updated_by FROM record WHERE id = ?`, ref.record).Scan(&by); err != nil {
			return err
		}
		here = by.Valid
	}
	mine := false
	if object, sid, ok := strings.Cut(s.line.SameAs, ":"); ok && !found && l.dry {
		// What a trial made is gone by the next slice: a lead converted there into a contact the
		// trial made is one person with it all the same.
		var state, content string
		if l.stage.QueryRowContext(w.ctx, `SELECT state, content FROM import_row WHERE source_object = ? AND source_id = ?`, object, sid).Scan(&state, &content) == nil && state == "made" {
			name, err := l.e.rowName(w.ctx, l, object, sql.NullInt64{}, content)
			s.state, s.mine, s.note = "merged", true, fmt.Sprintf("Converted there: one person with %s.", name)
			return err
		}
	}
	if !found {
		twin, twinObject, twinName, same, err := l.twin(w, o, om, s, values)
		if err != nil {
			return err
		}
		if twin != 0 {
			if mine, err = l.made(w, twin); err != nil {
				return err
			}
		}
		switch {
		case twin != 0 && om.Duplicates == "skip":
			s.state, s.note, s.record = "skipped", fmt.Sprintf("Like %s, already here.", cmp.Or(twinName, "a record")), twin
			return nil
		case same:
			record, state, matched = twin, "merged", true
			note = fmt.Sprintf("Converted there: one person with %s.", twinName)
			o = l.c.objects[twinObject]
			for name := range values {
				if o.byName[name] == nil {
					delete(values, name)
				}
			}
		case twin != 0 && twinObject == om.To && om.Duplicates == "update":
			record, state, matched = twin, "updated", true
			note = fmt.Sprintf("Updated %s, already here.", cmp.Or(twinName, "the record"))
			if mine {
				note = fmt.Sprintf(twice+": one record with %s, which kept its own values, took what it lacked from this row, and both notes.", cmp.Or(twinName, "the row before"))
			}
		case twin != 0 && twinObject == om.To && o.Table == "person":
			record, state, matched = twin, "merged", true
			note = fmt.Sprintf("Same email as %s: one person here.", twinName)
			if mine {
				note = twice + ", with one email: one person here, who kept their own values, took what they lacked from this row, and both notes."
			}
		case twin != 0 && o.Table == "person" && twinObject != om.To:
			note = fmt.Sprintf("Also the %s %s.", strings.ToLower(l.c.objects[twinObject].Label), twinName)
			if om.To == "lead" {
				values["_contact"] = twin
			} else {
				values["_lead"] = twin
			}
		}
		here, s.mine = record != 0 && !mine, mine
	}
	// The source's own record: what each load leaves it is kept, so a later one knows what
	// was changed here since. One matched to a record that was here keeps nothing.
	own := found && ref.run.Valid && !same || !found && !matched
	base := sums(ref.loaded)
	var changed map[string][2]any
	var loaded any
	given := slices.Collect(maps.Keys(values))
	err = w.within(w.ctx, w.v, func(w *work) error {
		lead, contact := values["_lead"], values["_contact"]
		delete(values, "_lead")
		delete(values, "_contact")
		switch {
		case record == 0:
			// A record with no owner there is the person's who moved it, never no one's.
			if _, has := values["owner_id"]; !has && pending == 0 && o.Kind == "record" && l.r.StartedBy != nil {
				values["owner_id"] = *l.r.StartedBy
			}
			id, err := w.create(o.Name, values)
			if err != nil {
				return err
			}
			record, state = id, "made"
		case mine:
			// A record this run made of an earlier row: the row again is joined to it.
			if _, err := l.change(w, o, record, values, "join", nil); err != nil {
				return err
			}
		case found && (!here || own && base != nil && om.Fill != "replace"):
			// The source's own record: each field nobody here has changed since the last load
			// (base says which) is kept in step with it, or all of them while nobody here has
			// changed the record.
			how := map[bool]string{true: "since", false: "all"}[base != nil]
			if changed, err = l.change(w, o, record, values, how, base); err != nil {
				return err
			}
			if state == "" {
				state = map[bool]string{true: "updated", false: "unchanged"}[len(changed) > 0]
			}
		default:
			if changed, err = l.change(w, o, record, values, cmp.Or(om.Fill, "fill"), nil); err != nil {
				return err
			}
			if state == "" || state == "updated" && len(changed) == 0 {
				state = map[bool]string{true: "updated", false: "unchanged"}[len(changed) > 0]
			}
			if state == "unchanged" {
				note = ""
			}
		}
		if contact != nil {
			if err := w.exec(`UPDATE person SET contact_id = ? WHERE id = ?`, contact, record); err != nil {
				return err
			}
		}
		if lead != nil {
			if err := w.exec(`UPDATE person SET contact_id = ? WHERE id = ? AND contact_id IS NULL`, record, lead); err != nil {
				return err
			}
		}
		if state == "made" {
			if err := w.exec(`UPDATE record SET created_at = coalesce(?, created_at), updated_at = coalesce(?, ?, updated_at), created_by = ? WHERE id = ?`,
				moment(cmp.Or(s.line.CreatedAt, createdOf(om, s))), moment(s.line.UpdatedAt), moment(cmp.Or(s.line.CreatedAt, createdOf(om, s))), nullID(created), record); err != nil {
				return err
			}
			if o.Table == "support_case" {
				if err := l.settled(w, record, s.line.UpdatedAt); err != nil {
					return err
				}
			}
			if createdPending != 0 && l.creator != nil {
				if err := w.exec(`INSERT OR REPLACE INTO pending_user (record_id, field_id, source_owner_id) VALUES (?, ?, ?)`, record, l.creator.ID, createdPending); err != nil {
					return err
				}
			}
		} else if len(changed) > 0 && s.line.UpdatedAt != "" {
			if err := w.exec(`UPDATE record SET updated_at = coalesce(?, updated_at) WHERE id = ?`, moment(s.line.UpdatedAt), record); err != nil {
				return err
			}
		}
		if _, given := values["owner_id"]; pending != 0 && o.Kind == "record" && (state == "made" || given) {
			if err := w.exec(`INSERT OR REPLACE INTO pending_user (record_id, field_id, source_owner_id) VALUES (?, ?, ?)`, record, l.owner.ID, pending); err != nil {
				return err
			}
		} else if _, given := values["owner_id"]; owner != 0 && given {
			if err := w.exec(`DELETE FROM pending_user WHERE record_id = ? AND field_id = ?`, record, l.owner.ID); err != nil {
				return err
			}
		}
		if err := l.extras(w, o, record, s.line); err != nil {
			return err
		}
		if err := l.keepChange(w, record, key, found, hadHash, changed); err != nil {
			return err
		}
		if own {
			if loaded, err = l.loaded(w, o, record, base, values, given); err != nil {
				return err
			}
		}
		run := any(l.r.ID)
		if matched {
			run = nil
		}
		return w.exec(`INSERT INTO external_ref (ref, record_id, import_run_id, content_hash, seen_at, loaded) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (ref) DO UPDATE SET record_id = excluded.record_id, content_hash = excluded.content_hash, seen_at = excluded.seen_at,
			loaded = coalesce(excluded.loaded, loaded)`, key, record, run, sum, w.now, loaded)
	})
	var refusal *Error
	if errors.As(err, &refusal) {
		for _, f := range refusal.Fields {
			if !l.dry || !slices.Contains(s.waitingFor, f.Field) {
				s.want(f.Field, rawOf(om, s, f.Field))
			}
		}
		if l.dry {
			if kept := l.dryProblems(om, s, refusal); kept == "" {
				s.state, s.note, s.record, s.wants = cmp.Or(state, "made"), note, record, nil
				return nil
			} else {
				s.state, s.note = "refused", kept
				return nil
			}
		}
		s.state, s.note = "refused", strings.ReplaceAll(refusal.Error(), "\n", " ")
		return nil
	} else if err != nil {
		return err
	}
	s.state, s.note, s.record, s.changed = state, note, record, changedJSON(changed)
	return nil
}

// change writes a row's values to a record that is here, and answers what it changed: each
// field as it was and as it now is. How: "all" writes every value (the source's own record,
// kept in step with it); "replace" writes every value the row has over what the record has;
// "fill" writes only what the record lacks; "join", of a row a file holds again, fills what the
// record lacks, takes a value written better (Elena where it had elena) and adds a note's
// words to its own; "since" writes what the record lacks and each field
// that still holds what the last load left it (base, its sums), and keeps one changed here
// since. What it keeps is taken out of values.
func (l *loader) change(w *work, o *Object, record int64, values map[string]any, how string, base map[string]string) (map[string][2]any, error) {
	before, err := w.row(o, record, "")
	if err != nil {
		return nil, err
	}
	// An owner who waits to join is the record's owner already.
	if _, owned := values["owner_id"]; owned && before["owner_id"] == nil && l.owner != nil {
		var waits int64
		if err := w.tx.QueryRowContext(w.ctx, `SELECT count(*) FROM pending_user WHERE record_id = ? AND field_id = ?`, record, l.owner.ID).Scan(&waits); err != nil {
			return nil, err
		}
		if waits > 0 {
			before["owner_id"] = "waiting"
		}
	}
	for name, v := range values {
		switch {
		case how == "since":
			if !blankValue(before[name]) && base[name] != sumOf(before[name]) {
				delete(values, name)
			}
		case how == "join" && !blankValue(before[name]):
			had, was := before[name].(string)
			now, is := v.(string)
			switch {
			case !was || !is || blankValue(v):
				delete(values, name)
			case strings.EqualFold(had, now):
				if cased(now) <= cased(had) {
					delete(values, name)
				}
			case o.byName[name] != nil && o.byName[name].Type == "long_text" && !strings.Contains(had, now):
				values[name] = had + "\n\n" + now
			default:
				delete(values, name)
			}
		case how != "all" && !blankValue(before[name]) && (how == "fill" || blankValue(v)):
			delete(values, name)
		}
	}
	if before["owner_id"] == "waiting" {
		before["owner_id"] = nil
	}
	if len(values) == 0 {
		return nil, nil
	}
	if err := w.update(o.Name, record, values, nil); err != nil {
		return nil, err
	}
	after, err := w.row(o, record, "")
	if err != nil {
		return nil, err
	}
	out := map[string][2]any{}
	for name := range values {
		if was, now := before[name], after[name]; !same(was, now) && fmt.Sprint(was) != fmt.Sprint(now) {
			out[name] = [2]any{was, now}
		}
	}
	return out, nil
}

func blankValue(v any) bool { return v == nil || v == "" }

// cased is how well a value is written: in mixed case (Blue Sage Bistro) better than all in
// small letters or all in capitals.
func cased(s string) int {
	if s != strings.ToLower(s) && s != strings.ToUpper(s) {
		return 1
	}
	return 0
}

// sumOf is a field's value as external_ref.loaded keeps it: a short sum, never the value.
func sumOf(v any) string {
	h := sha256.Sum256([]byte(fmt.Sprint(v)))
	return hex.EncodeToString(h[:6])
}

// sums are a record's field sums as the last load from there left them, or nil where none were kept.
func sums(loaded sql.NullString) map[string]string {
	if !loaded.Valid {
		return nil
	}
	out := map[string]string{}
	json.Unmarshal([]byte(loaded.String), &out)
	return out
}

// loaded is what external_ref.loaded becomes once a load wrote values to a record: the sum
// of each it wrote, over what it held before. A whole load also starts from what the record
// holds each field the row gave that nothing was kept for (a record moved before sums were
// kept): from then on, a change there to it comes. Until a whole load, such a record keeps none.
func (l *loader) loaded(w *work, o *Object, record int64, base map[string]string, written map[string]any, given []string) (any, error) {
	if base == nil && l.r.Since != nil {
		return nil, nil
	}
	out := maps.Clone(base)
	if out == nil {
		out = map[string]string{}
	}
	var fresh []string
	for _, name := range given {
		if _, ok := out[name]; !ok && l.r.Since == nil && !strings.HasPrefix(name, "_") {
			fresh = append(fresh, name)
		}
	}
	if len(written) > 0 || len(fresh) > 0 {
		row, err := w.row(o, record, "")
		if err != nil {
			return nil, err
		}
		for name := range written {
			out[name] = sumOf(row[name])
		}
		for _, name := range fresh {
			out[name] = sumOf(row[name])
		}
	}
	raw, _ := json.Marshal(out)
	return string(raw), nil
}

// changedJSON is what a row changed, as staging keeps it.
func changedJSON(changed map[string][2]any) string {
	if len(changed) == 0 {
		return ""
	}
	raw, _ := json.Marshal(changed)
	return string(raw)
}

// keepChange keeps what a row changed in a record that was here before it, and how it found
// the row's key there, so Undo can put both back.
func (l *loader) keepChange(w *work, record int64, key string, had bool, hash sql.NullString, changed map[string][2]any) error {
	if len(changed) == 0 || l.dry {
		return nil
	}
	was, now := map[string]any{}, map[string]any{}
	var oldWas, oldNow string
	if err := w.tx.QueryRowContext(w.ctx, `SELECT was, now FROM import_changed WHERE import_run_id = ? AND ref = ?`, l.r.ID, key).Scan(&oldWas, &oldNow); err == nil {
		json.Unmarshal([]byte(oldWas), &was)
		json.Unmarshal([]byte(oldNow), &now)
	} else if err != sql.ErrNoRows {
		return err
	}
	for name, c := range changed {
		if _, seen := was[name]; !seen {
			was[name] = c[0]
		}
		now[name] = c[1]
	}
	rawWas, _ := json.Marshal(was)
	rawNow, _ := json.Marshal(now)
	return w.exec(`INSERT INTO import_changed (import_run_id, record_id, ref, had_ref, ref_hash, was, now) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (import_run_id, ref) DO UPDATE SET was = excluded.was, now = excluded.now`, l.r.ID, record, key, had, hash, string(rawWas), string(rawNow))
}

// createdOf is when a row says its record was made there, from a column that holds it and
// fills no field.
func createdOf(om *ObjectMap, s *staged) string {
	for _, fm := range om.Fields {
		if fm.To == "" && createdWords[norm(fm.Source)] {
			return textOf(s.line.Fields[fm.Source])
		}
	}
	return ""
}

// dryProblems are a trial's refusal without what only a trial says: a lookup that waits for
// a record the trial would have made. In a load those are there by then.
func (l *loader) dryProblems(om *ObjectMap, s *staged, refusal *Error) string {
	var kept []string
	for _, f := range refusal.Fields {
		if slices.Contains(s.waitingFor, f.Field) {
			continue
		}
		kept = append(kept, f.Text)
	}
	if len(refusal.Fields) == 0 {
		kept = append(kept, refusal.Text)
	}
	return strings.Join(kept, " ")
}

func ownerValue(om *ObjectMap, s *staged) string {
	for _, fm := range om.Fields {
		if fm.To == "owner_id" {
			return cmp.Or(s.line.Refs[fm.Source], textOf(s.line.Fields[fm.Source]))
		}
	}
	return ""
}

// values are a row's mapped fields as the object takes them, its lookups found by their keys,
// and what can't be read said in a sentence each.
// strict is the trial's second pass: a lookup counts as filled only by what came across.
func (l *loader) values(ctx context.Context, q queryer, om *ObjectMap, s *staged, strict bool) (map[string]any, []string, error) {
	values := map[string]any{}
	var problems []string
	so := sourceObject(&l.r.manifest, om.Source)
	s.waitingFor, s.waiting, s.empty, s.wants = nil, false, 0, nil
	set, _ := s.line.Fields[putRight].(map[string]any)
	for _, fm := range om.Fields {
		f := target(l.c, om.To, fm.To)
		if _, given := set[fm.To]; fm.To == "" || f == nil || f.Name == "owner_id" || given {
			continue
		}
		var sf bundle.Field
		for _, x := range so.Fields {
			if x.Name == fm.Source {
				sf = x
			}
		}
		raw, ok := s.line.Fields[fm.Source]
		ref, isRef := s.line.Refs[fm.Source]
		if f.Type == "lookup" && f.Lookup != "*" {
			text := cmp.Or(ref, textOf(raw))
			if !ok && !isRef && l.r.Kind != "spreadsheet" {
				// The source didn't say: a link here is never cleared for it. A sheet's empty
				// cell does say: empty.
				continue
			}
			if text == "" {
				values[f.Name] = nil
				continue
			}
			id, coming, err := l.point(ctx, q, sf, f, text, strict)
			switch {
			case err != nil:
				return nil, nil, err
			case id != 0:
				values[f.Name] = id
			case coming:
				s.waiting, s.waitingFor = true, append(s.waitingFor, f.Name)
			default:
				s.empty++
			}
			continue
		}
		if f.Type == "lookup" {
			continue
		}
		v, err := l.c.shape(f, &fm, raw)
		if err != nil {
			problems = append(problems, err.Error())
			s.want(f.Name, textOf(raw))
			continue
		}
		values[f.Name] = v
	}
	if whole, ok := values["_name"].(string); ok {
		first, last := split(whole)
		if _, given := values["first_name"]; !given && first != "" {
			values["first_name"] = first
		}
		if _, given := values["last_name"]; !given {
			values["last_name"] = last
		}
	}
	delete(values, "_name")
	// What a person gave on the map for those that lack it, and what they gave this row itself.
	o := l.c.objects[om.To]
	for name, given := range om.Defaults {
		if f := o.byName[name]; f != nil && blankValue(values[name]) && (f.Required || l.askedAt(o, values, name)) {
			if v, err := l.c.shape(f, &FieldMap{}, given); err == nil {
				values[name] = v
			}
		}
	}
	if set != nil {
		for name, given := range set {
			if f := target(l.c, om.To, name); f != nil && f.Type != "lookup" {
				v, err := l.c.shape(f, &FieldMap{}, given)
				if err != nil {
					problems = append(problems, err.Error())
					s.want(name, textOf(given))
					continue
				}
				values[name] = v
			}
		}
	}
	return values, problems, nil
}

func (s *staged) want(field, value string) {
	if s.wants == nil {
		s.wants = map[string]any{}
	}
	s.wants[field] = value
}

// rawOf is what a row's line has for a field of ours, as text: what a person puts right.
func rawOf(om *ObjectMap, s *staged, field string) string {
	if set, ok := s.line.Fields[putRight].(map[string]any); ok && set[field] != nil {
		return textOf(set[field])
	}
	for _, fm := range om.Fields {
		if fm.To == field {
			return textOf(s.line.Fields[fm.Source])
		}
	}
	return ""
}

// putRight is where a row keeps what a person gave it after it was refused.
const putRight = "_put_right"

// askedAt says the stage a row's values put it at asks for a field.
func (l *loader) askedAt(o *Object, values map[string]any, field string) bool {
	for _, f := range o.Fields {
		name, ok := values[f.Name].(string)
		if f.Type != "stage" || !ok {
			continue
		}
		for _, p := range l.c.Pipelines {
			for _, st := range p.Stages {
				if p.Object == o.Name && strings.EqualFold(st.Name, name) && slices.ContainsFunc(p.Needs(st), func(n Need) bool { return n.Field == field }) {
					return true
				}
			}
		}
	}
	return false
}

// point finds the record a lookup's value names: by its key from this source, or for a sheet
// by its name. coming says it is not here yet and will be, once its object loads.
func (l *loader) point(ctx context.Context, q queryer, sf bundle.Field, f *Field, text string, strict bool) (int64, bool, error) {
	object, id := sf.Lookup, text
	if before, after, ok := strings.Cut(text, ":"); ok && l.maps[before] != nil {
		object, id = before, after
	}
	if object != "" && object != "*" {
		var record int64
		err := q.QueryRowContext(ctx, `SELECT x.record_id FROM external_ref x WHERE x.ref = ? AND (SELECT deleted_at FROM record WHERE id = x.record_id) IS NULL`, l.key(object, id)).Scan(&record)
		if err == nil {
			return record, false, nil
		} else if err != sql.ErrNoRows {
			return 0, false, err
		}
		om := l.maps[object]
		if om == nil || om.To == "" && !om.Make {
			return 0, false, nil
		}
		var state string
		err = l.stage.QueryRowContext(ctx, `SELECT state FROM import_row WHERE source_object = ? AND source_id = ?`, object, id).Scan(&state)
		if err == sql.ErrNoRows {
			return 0, false, nil
		}
		came := slices.Contains([]string{"made", "updated", "unchanged", "merged"}, state)
		return 0, err == nil && (came || !strict && state == "staged"), ignore(err, sql.ErrNoRows)
	}
	// A sheet names what it points at.
	if f.lookup == nil {
		return 0, false, nil
	}
	var kinds []int64
	for _, x := range l.c.family(f.lookup) {
		kinds = append(kinds, x.ID)
	}
	var record int64
	err := q.QueryRowContext(ctx, fmt.Sprintf(`SELECT id FROM record WHERE object_id IN (%s) AND name = ? AND deleted_at IS NULL ORDER BY id LIMIT 1`, ints(kinds)), text).Scan(&record)
	return record, false, ignore(err, sql.ErrNoRows)
}

// who is the person here a person there is: someone here, or nobody yet and the row that
// keeps their name, so their records follow them the day they join.
func (l *loader) who(w *work, ref string) (user int64, pending int64) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return 0, 0
	}
	if to, ok := l.users[ref]; ok && to != 0 {
		return to, 0
	}
	if id, ok := l.waiting[ref]; ok {
		return 0, id
	}
	name, email := ref, ""
	for _, u := range l.r.manifest.Users {
		if u.ID == ref {
			name, email = u.Name, u.Email
		}
	}
	if _, known := l.users[ref]; !known {
		// A sheet's owner column: an email or a name of someone here.
		if strings.Contains(ref, "@") {
			email = strings.ToLower(ref)
		}
		var id int64
		if w.tx.QueryRowContext(w.ctx, `SELECT id FROM _user WHERE gone_at IS NULL AND (lower(email) = lower(?) OR name = ? COLLATE NOCASE) ORDER BY id LIMIT 1`, ref, ref).Scan(&id) == nil {
			l.users[ref] = id
			return id, 0
		}
	}
	var id int64
	if err := w.tx.QueryRowContext(w.ctx, `INSERT INTO source_owner (source, source_id, name, email) VALUES (?, ?, ?, ?)
		ON CONFLICT (source, source_id) DO UPDATE SET name = excluded.name, email = excluded.email RETURNING id`, l.r.Source, ref, name, email).Scan(&id); err != nil {
		return 0, 0
	}
	l.waiting[ref] = id
	return 0, id
}

// twin is a record already here that a row is: for a person, one with their email; for a
// sheet's row, one of the same name. Its object, and its name, come with it.
func (l *loader) twin(w *work, o *Object, om *ObjectMap, s *staged, values map[string]any) (id int64, object, name string, same bool, err error) {
	sheet := l.r.Kind == "spreadsheet"
	if om.Duplicates == "add" {
		return 0, "", "", false, nil
	}
	var kind int64
	if s.line.SameAs != "" {
		if object, sid, ok := strings.Cut(s.line.SameAs, ":"); ok {
			if w.tx.QueryRowContext(w.ctx, `SELECT r.id, r.object_id, r.name FROM record r WHERE r.id = (SELECT record_id FROM external_ref WHERE ref = ?) AND r.deleted_at IS NULL`,
				l.key(object, sid)).Scan(&id, &kind, &name) == nil && l.c.byID[kind].Table == o.Table {
				return id, l.c.byID[kind].Name, name, true, nil
			}
		}
	}
	switch {
	case o.Table == "person":
		email, _ := values["email"].(string)
		if email = strings.ToLower(strings.TrimSpace(email)); email == "" && !sheet {
			return 0, "", "", false, nil
		}
		err = sql.ErrNoRows
		if email != "" {
			err = w.tx.QueryRowContext(w.ctx, `SELECT p.id, (SELECT object_id FROM record WHERE id = p.id) AS k, (SELECT name FROM record WHERE id = p.id) FROM person p
			WHERE p.email = ? AND (SELECT deleted_at FROM record WHERE id = p.id) IS NULL ORDER BY k = ? DESC, k = ? DESC, p.id LIMIT 1`, email, l.c.objects[om.To].ID, l.c.objects["contact"].ID).Scan(&id, &kind, &name)
		}
		if err == sql.ErrNoRows && sheet {
			// A sheet's row with no email, or one the person here lacks, is them by their name and company.
			first, _ := values["first_name"].(string)
			last, _ := values["last_name"].(string)
			company, _ := values["company"].(string)
			account, _ := values["account_id"].(int64)
			if strings.TrimSpace(last) == "" || strings.TrimSpace(company) == "" && account == 0 {
				return 0, "", "", false, nil
			}
			err = w.tx.QueryRowContext(w.ctx, `SELECT p.id, r.object_id AS k, r.name FROM record r JOIN person p ON p.id = r.id
				WHERE r.object_id IN (?, ?) AND r.name = ? AND r.deleted_at IS NULL
				AND (p.account_id = ? OR ? <> '' AND lower(coalesce(p.company, (SELECT name FROM record WHERE id = p.account_id), '')) = lower(?))
				AND coalesce(p.email, '') IN ('', ?) ORDER BY k = ? DESC, p.id LIMIT 1`, l.c.objects["lead"].ID, l.c.objects["contact"].ID, strings.TrimSpace(strings.TrimSpace(first)+" "+strings.TrimSpace(last)),
				account, strings.TrimSpace(company), strings.TrimSpace(company), email, l.c.objects[om.To].ID).Scan(&id, &kind, &name)
		}
		if err == nil && l.c.byID[kind].Name == "lead" && om.To == "lead" {
			// An open lead only: one converted already is history.
			var converted sql.NullString
			w.tx.QueryRowContext(w.ctx, `SELECT converted_at FROM person WHERE id = ?`, id).Scan(&converted)
			if converted.Valid {
				return 0, "", "", false, nil
			}
		}
	case sheet && o.name != nil && o.name.Column != "":
		text, _ := values[o.name.Name].(string)
		if text == "" {
			return 0, "", "", false, nil
		}
		err = w.tx.QueryRowContext(w.ctx, `SELECT id, object_id, name FROM record WHERE object_id = ? AND name = ? AND deleted_at IS NULL ORDER BY id LIMIT 1`, o.ID, text).Scan(&id, &kind, &name)
	default:
		return 0, "", "", false, nil
	}
	if err == sql.ErrNoRows {
		return 0, "", "", false, nil
	}
	if err != nil {
		return 0, "", "", false, err
	}
	return id, l.c.byID[kind].Name, name, false, nil
}

// second fills the lookups the first pass left for it, now that what they point at is here.
func (l *loader) second(ctx context.Context, om *ObjectMap, rows []staged, until time.Time) error {
	err := l.e.write(ctx, importer(), func(w *work) error {
		for i := range rows {
			s := &rows[i]
			if i > 0 && time.Now().After(until) {
				break
			}
			waited := map[string]bool{}
			values, _, err := l.values(w.ctx, w.tx, om, s, true)
			if err != nil {
				return err
			}
			for _, f := range s.waitingFor {
				waited[f] = true
			}
			fill := map[string]any{}
			for name, v := range values {
				if f := target(l.c, om.To, name); f != nil && f.Type == "lookup" && v != nil {
					fill[name] = v
				}
			}
			s.waiting, s.waitingFor, s.done = false, nil, true
			if len(fill) == 0 || s.record == 0 {
				continue
			}
			err = w.within(w.ctx, w.v, func(w *work) error {
				how, key := "all", l.key(om.Source, s.source)
				var own, untouched bool
				var loaded sql.NullString
				if err := w.tx.QueryRowContext(w.ctx, `SELECT x.import_run_id IS NOT NULL, r.updated_by IS NULL, x.loaded FROM external_ref x JOIN record r ON r.id = x.record_id WHERE x.ref = ?`,
					key).Scan(&own, &untouched, &loaded); err != nil {
					return err
				}
				base := sums(loaded)
				switch {
				case s.state == "made":
				case own && base != nil && (untouched || om.Fill != "replace"):
					how = "since"
				case !own || !untouched:
					how = cmp.Or(om.Fill, "fill")
				}
				o := l.c.objects[om.To]
				given := slices.Collect(maps.Keys(fill))
				changed, err := l.change(w, o, s.record, fill, how, base)
				if err != nil {
					return err
				}
				if own {
					sums, err := l.loaded(w, o, s.record, base, fill, given)
					if err != nil {
						return err
					}
					if err := w.exec(`UPDATE external_ref SET loaded = coalesce(?, loaded) WHERE ref = ?`, sums, key); err != nil {
						return err
					}
				}
				if how == "all" || len(changed) == 0 {
					return nil
				}
				var was map[string][2]any
				json.Unmarshal([]byte(cmp.Or(s.changed, "{}")), &was)
				for name, c := range changed {
					was[name] = c
				}
				s.changed = changedJSON(was)
				if s.state == "unchanged" {
					s.state = "updated"
				}
				var hash sql.NullString
				var had bool
				if err := w.tx.QueryRowContext(w.ctx, `SELECT EXISTS (SELECT 1 FROM import_changed WHERE import_run_id = ? AND ref = ? AND had_ref = 1), (SELECT ref_hash FROM import_changed WHERE import_run_id = ? AND ref = ?)`,
					l.r.ID, key, l.r.ID, key).Scan(&had, &hash); err != nil {
					return err
				}
				return l.keepChange(w, s.record, key, had, hash, changed)
			})
			var refusal *Error
			if errors.As(err, &refusal) {
				s.note = strings.TrimSpace(s.note + " " + strings.ReplaceAll(refusal.Error(), "\n", " "))
				s.empty += len(fill)
			} else if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return l.keep(ctx, rows)
}

// dryLookups is a trial's second pass: a lookup that waited counts as filled when what it
// points at came across in the trial, and as left empty when not. It only reads.
func (l *loader) dryLookups(ctx context.Context) error {
	for _, om := range l.order {
		for after := int64(0); ; {
			rows, err := l.rows(ctx, om.Source, after, true, 500)
			if err != nil || len(rows) == 0 {
				return ignore(err, nil)
			}
			for i := range rows {
				s := &rows[i]
				empty := s.empty
				if _, _, err := l.values(ctx, l.e.db, om, s, true); err != nil {
					return err
				}
				s.empty += empty
				s.waiting, s.done = false, true
				after = s.id
			}
			if err := l.keep(ctx, rows); err != nil {
				return err
			}
		}
	}
	return nil
}

// item makes an item of an activity row: its words, kind and time, on the records it was on,
// with the people it was with; once, by its key.
func (l *loader) item(w *work, om *ObjectMap, s *staged, key string) error {
	var seen int64
	if err := w.tx.QueryRowContext(w.ctx, `SELECT id FROM item WHERE ref_key = ? AND ref = ?`, refKey(key), key).Scan(&seen); err == nil {
		s.state, s.record = "unchanged", seen
		return nil
	} else if err != sql.ErrNoRows {
		return err
	}
	so := sourceObject(&l.r.manifest, om.Source)
	values := map[string]any{}
	var on []int64
	var problems []string
	for _, fm := range om.Fields {
		f := target(l.c, "activity", fm.To)
		if f == nil {
			continue
		}
		raw, ref := s.line.Fields[fm.Source], s.line.Refs[fm.Source]
		if f.Name == "on" {
			var sf bundle.Field
			for _, x := range so.Fields {
				if x.Name == fm.Source {
					sf = x
				}
			}
			if text := cmp.Or(ref, textOf(raw)); text != "" {
				id, coming, err := l.point(w.ctx, w.tx, sf, &Field{Type: "lookup"}, text, true)
				if err != nil {
					return err
				}
				if id != 0 || l.dry && coming {
					on = append(on, id)
				} else {
					s.empty++
				}
			}
			continue
		}
		text := textOf(raw)
		switch f.Name {
		case "kind":
			text = kindOf(cmp.Or(fm.Values[text], text))
		case "direction":
			text = map[string]string{"in": "in", "inbound": "in", "incoming": "in", "received": "in", "out": "out", "outbound": "out", "outgoing": "out", "sent": "out"}[strings.ToLower(text)]
		case "occurred_at", "ends_at":
			if t := moment(text); t != nil {
				text = t.(string)
			} else if text != "" {
				problems = append(problems, fmt.Sprintf("%s: “%s” isn't a time.", fm.Source, text))
			}
		case "is_public":
			if text != "" {
				values[f.Name] = strings.EqualFold(text, "true") || text == "1" || strings.EqualFold(text, "yes")
			}
			continue
		case "duration_seconds":
			if text != "" {
				if n, err := strconv.ParseFloat(text, 64); err == nil && n >= 0 {
					values[f.Name] = int64(n)
				}
				continue
			}
		default:
			if f.Custom {
				v, err := l.c.shape(f, &fm, raw)
				if err != nil {
					problems = append(problems, err.Error())
				}
				values[f.Name] = v
				continue
			}
		}
		if text != "" {
			values[f.Name] = text
		}
	}
	on = slices.Compact(on)
	switch {
	case len(problems) > 0:
		s.state, s.note = "refused", strings.Join(problems, " ")
		return nil
	case len(on) == 0:
		s.state, s.note = "refused", "It was on nothing that came across."
		return nil
	}
	if l.dry {
		s.state = "made"
		return nil
	}
	kind := cmp.Or(str(values["kind"]), "note")
	at := cmp.Or(str(values["occurred_at"]), str(moment(s.line.CreatedAt)), w.now)
	// An end says how long it lasted, where nothing else does.
	if end, err := time.Parse(stamp, str(values["ends_at"])); err == nil && values["duration_seconds"] == nil {
		if start, err := time.Parse(stamp, at); err == nil && end.After(start) {
			values["duration_seconds"] = int64(end.Sub(start).Seconds())
		}
	}
	body := str(values["body"])
	if len(body) > 32<<10 {
		cut := 32 << 10
		for !utf8.RuneStart(body[cut]) {
			cut--
		}
		body, s.note = body[:cut], "Its words were cut to 32 KB."
	}
	direction := values["direction"]
	if kind != "call" && kind != "email" {
		direction = nil
	}
	author, _ := l.who(w, cmp.Or(s.line.CreatedBy, s.line.Owner))
	err := w.within(w.ctx, w.v, func(w *work) error {
		// On a case, it joins the case's own conversation: mail both ways as replies, the rest
		// as notes for colleagues. Anywhere else it is a conversation of its own on timelines.
		var conversation, onCase int64
		public := 0
		for _, id := range on {
			if o, err := w.kind(id); err != nil {
				return err
			} else if o.Table == "support_case" {
				if err := w.tx.QueryRowContext(w.ctx, `SELECT conversation_id FROM support_case WHERE id = ?`, id).Scan(&conversation); err != nil {
					return err
				}
				if (kind == "email" || kind == "chat" || kind == "sms") && values["is_public"] != false {
					public, onCase = 1, id
				}
				break
			}
		}
		if conversation != 0 {
			if err := w.exec(`UPDATE conversation SET item_count = item_count + 1, last_item_at = max(coalesce(last_item_at, ''), ?) WHERE id = ?`, at, conversation); err != nil {
				return err
			}
			if err := l.replied(w, onCase, direction, at); err != nil {
				return err
			}
		} else {
			res, err := w.tx.ExecContext(w.ctx, `INSERT INTO conversation (kind, subject, item_count, last_item_at, created_at) VALUES (?, ?, 1, ?, ?)`, kind, str(values["subject"]), at, w.now)
			if err != nil {
				return err
			}
			conversation, _ = res.LastInsertId()
		}
		columns, marks, args := []string{"conversation_id", "kind", "direction", "is_public", "occurred_at", "duration_seconds", "outcome", "ref", "ref_key", "created_by", "created_through", "created_at", "body"},
			"?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'import', ?, ?", []any{conversation, kind, direction, public, at, values["duration_seconds"], nullable(str(values["outcome"])), key, refKey(key), nullID(author), w.now, body}
		for _, f := range l.c.objects["activity"].Fields {
			if v, ok := values[f.Name]; ok && f.Custom {
				columns, marks, args = append(columns, ident(f.Column)), marks+", ?", append(args, v)
			}
		}
		res, err := w.tx.ExecContext(w.ctx, fmt.Sprintf(`INSERT INTO item (%s) VALUES (%s)`, strings.Join(columns, ", "), marks), args...)
		if err != nil {
			return err
		}
		item, _ := res.LastInsertId()
		s.record = item
		if err := w.exec(`INSERT INTO item_search (rowid, body) VALUES (?, ?)`, item, strings.TrimSpace(str(values["subject"])+" "+body)); err != nil {
			return err
		}
		// Who a mail was from and to, by their addresses there.
		for _, role := range []string{"from", "to", "cc"} {
			for _, a := range strings.FieldsFunc(str(values[role]), func(r rune) bool { return r == ';' || r == ',' || unicode.IsSpace(r) }) {
				if !strings.Contains(a, "@") {
					continue
				}
				endpoint, _, _, err := w.address(strings.Trim(a, "<>\""), "")
				if err != nil {
					return err
				}
				if err := w.exec(`INSERT INTO participant (item_id, endpoint_id, role) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, item, endpoint, role); err != nil {
					return err
				}
			}
		}
		link := func(record int64, reason string, via any) error {
			return w.exec(`INSERT INTO conversation_link (conversation_id, record_id, reason, via_record_id, created_at) VALUES (?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
				conversation, record, reason, via, w.now)
		}
		for _, id := range on {
			o, err := w.kind(id)
			if err != nil {
				return err
			}
			row, err := w.row(o, id, "")
			if err != nil {
				return err
			}
			reason := "source"
			if o.Table == "person" {
				if endpoint, err := w.endpoint(id, row); err != nil {
					return err
				} else if endpoint != 0 {
					role := map[string]string{"call": "to", "meeting": "attendee", "email": "to"}[kind]
					if direction == "in" {
						role = "from"
					}
					if role != "" {
						if err := w.exec(`INSERT INTO participant (item_id, endpoint_id, role) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, item, endpoint, role); err != nil {
							return err
						}
					}
				}
			}
			if err := link(id, reason, nil); err != nil {
				return err
			}
			if f := o.byName["account_id"]; f != nil && f.lookup != nil && f.lookup.Name == "account" {
				if account, ok := row["account_id"].(int64); ok {
					if err := link(account, "account", id); err != nil {
						return err
					}
				}
			}
		}
		if err := w.exec(`UPDATE record SET last_activity_at = ? WHERE id IN (SELECT record_id FROM conversation_link WHERE conversation_id = ?) AND (last_activity_at IS NULL OR last_activity_at < ?)`,
			at, conversation, at); err != nil {
			return err
		}
		return w.exec(`INSERT INTO import_made (import_run_id, item_id) VALUES (?, ?)`, l.r.ID, item)
	})
	if err != nil {
		return err
	}
	s.state = "made"
	return nil
}

// replied keeps a case's replies as its desk would have: the customer's last, the desk's
// last, and the desk's first with how long it took from when the case came in.
func (l *loader) replied(w *work, id int64, direction any, at string) error {
	switch {
	case id == 0:
		return nil
	case direction == "in":
		return w.exec(`UPDATE support_case SET customer_replied_at = max(coalesce(customer_replied_at, ''), ?) WHERE id = ?`, at, id)
	case direction != "out":
		return nil
	}
	var first, policy any
	if err := w.tx.QueryRowContext(w.ctx, `SELECT first_replied_at, sla_policy_id FROM support_case WHERE id = ?`, id).Scan(&first, &policy); err != nil {
		return err
	}
	if err := w.exec(`UPDATE support_case SET agent_replied_at = max(coalesce(agent_replied_at, ''), ?) WHERE id = ?`, at, id); err != nil || first != nil && str(first) <= at {
		return err
	}
	took, err := l.e.workMinutes(w.ctx, w.tx, id, policy, nil, at)
	if err != nil {
		return err
	}
	return w.exec(`UPDATE support_case SET first_replied_at = ?, first_reply_minutes = ? WHERE id = ?`, at, took, id)
}

// settled says a case that came across solved was solved when it last changed where it came
// from, and works out from that how long it took.
func (l *loader) settled(w *work, id int64, changed string) error {
	at := moment(changed)
	var solved, policy any
	if err := w.tx.QueryRowContext(w.ctx, `SELECT solved_at, sla_policy_id FROM support_case WHERE id = ?`, id).Scan(&solved, &policy); err != nil || solved == nil || at == nil {
		return err
	}
	took, err := l.e.workMinutes(w.ctx, w.tx, id, policy, nil, at.(string))
	if err != nil {
		return err
	}
	return w.exec(`UPDATE support_case SET solved_at = ?1, closed_at = CASE WHEN closed_at IS NULL THEN NULL ELSE ?1 END, solve_minutes = ?2 WHERE id = ?3`, at, took, id)
}

func kindOf(text string) string {
	l := strings.ToLower(strings.TrimSpace(text))
	switch {
	case slices.Contains([]string{"email", "note", "call", "meeting", "chat", "sms", "form"}, l):
		return l
	case strings.Contains(l, "call") || strings.Contains(l, "phone"):
		return "call"
	case strings.Contains(l, "mail"):
		return "email"
	case strings.Contains(l, "meet") || strings.Contains(l, "event"):
		return "meeting"
	}
	return "note"
}

// file takes a file the bundle carries onto the record its line names, once.
func (l *loader) file(ctx context.Context, om *ObjectMap, b filer, s *staged) error {
	so := sourceObject(&l.r.manifest, om.Source)
	var on int64
	name := path.Base(s.line.File)
	s.done = true
	for _, fm := range om.Fields {
		raw, ref := s.line.Fields[fm.Source], s.line.Refs[fm.Source]
		switch fm.To {
		case "name":
			name = cmp.Or(textOf(raw), name)
		case "on":
			var sf bundle.Field
			for _, x := range so.Fields {
				if x.Name == fm.Source {
					sf = x
				}
			}
			if text := cmp.Or(ref, textOf(raw)); text != "" && on == 0 {
				id, coming, err := l.point(ctx, l.e.db, sf, &Field{Type: "lookup"}, text, true)
				if err != nil {
					return err
				}
				if on = id; l.dry && coming {
					on = -1
				}
			}
		}
	}
	if b == nil || s.line.File == "" {
		there := cmp.Or(vendorNames[l.r.Kind], "the system it came from")
		switch textOf(s.line.Fields["_missing"]) {
		case "large":
			s.note = fmt.Sprintf("It is over 25 MB, the most this CRM keeps, so it %s. It is still in %s.", map[bool]string{true: "won’t come", false: "didn’t come"}[l.dry], there)
		case "gone":
			s.note = fmt.Sprintf("%s no longer has it: it was removed there.", there)
		default:
			s.note = map[bool]string{true: "Its file won’t come: nothing was sent for it.", false: "Its file didn’t come: nothing was sent for it."}[l.dry]
		}
		s.state = "refused"
		return nil
	}
	if on == 0 {
		s.state, s.note = "refused", "It was on nothing that came across."
		return nil
	}
	body, size, err := b.File(s.line.File)
	if err != nil {
		s.state, s.note = "refused", fmt.Sprintf("The bundle has no %s.", s.line.File)
		return nil
	}
	defer body.Close()
	if size > FileMost {
		s.state, s.note = "refused", fmt.Sprintf("%s is over 25 MB, the most the CRM keeps.", name)
		return nil
	}
	var seen int64
	if l.dry {
		s.state = "made"
		return nil
	}
	if err := l.e.db.QueryRowContext(ctx, `SELECT id FROM file WHERE record_id = ? AND name = ? AND size = ?`, on, name, size).Scan(&seen); err == nil {
		s.state, s.record = "unchanged", seen
		return nil
	}
	got, part, err := l.e.stage(name, body)
	if part != "" {
		defer l.e.Data.Remove(part)
	}
	var refusal *Error
	if errors.As(err, &refusal) {
		s.state, s.note = "refused", refusal.Text
		return nil
	} else if err != nil {
		return err
	}
	got.Record = on
	filing.Lock()
	defer filing.Unlock()
	if err := l.e.keep(got, part); err != nil {
		return err
	}
	err = l.e.write(ctx, importer(), func(w *work) error {
		if err := w.file(got, 0); err != nil {
			return err
		}
		o, err := w.kind(on)
		if err != nil {
			return err
		}
		w.events = append(w.events, Event{o.Name, on})
		return w.exec(`INSERT INTO import_made (import_run_id, file_id) VALUES (?, ?)`, l.r.ID, got.ID)
	})
	if err != nil {
		return err
	}
	s.state, s.record = "made", got.ID
	return nil
}

// filer is what a run's files are taken from: its bundle or export, or what a pull kept.
type filer interface {
	File(name string) (io.ReadCloser, int64, error)
}

func (e *Engine) files(r *ImportRun) (filer, func(), error) {
	if r.conn != 0 {
		return pulled{e, r.ID}, func() {}, nil
	}
	src, _, done, err := e.source(r)
	if err != nil {
		return nil, nil, err
	}
	if f, ok := src.(filer); ok {
		return f, done, nil
	}
	done()
	return nil, func() {}, nil
}

// team is the team here a line's team there is: one of the same name, or none.
func (l *loader) team(w *work, line bundle.Line) int64 {
	ref := textOf(line.Fields["_team"])
	if ref == "" {
		return 0
	}
	for _, u := range l.r.manifest.Users {
		if u.ID == ref && u.Team {
			var id int64
			w.tx.QueryRowContext(w.ctx, `SELECT id FROM _group WHERE name = ? COLLATE NOCASE`, u.Name).Scan(&id)
			return id
		}
	}
	return 0
}

// extras are what a line carries besides fields: its tags (_tags, "a;b" or a list), and on a
// case the customer's rating (_rating: good or bad, with their comment), as the desk keeps one.
func (l *loader) extras(w *work, o *Object, record int64, line bundle.Line) error {
	for _, name := range splitAll([]string{strings.ReplaceAll(textOf(line.Fields["_tags"]), ",", ";")}) {
		if name = strings.Join(strings.Fields(name), " "); name == "" || utf8.RuneCountInString(name) > 40 {
			continue
		}
		if err := w.exec(`INSERT INTO tag (name) VALUES (?) ON CONFLICT (name) DO NOTHING`, name); err != nil {
			return err
		}
		if err := w.exec(`INSERT INTO record_tag (record_id, tag_id) SELECT ?, id FROM tag WHERE name = ? ON CONFLICT DO NOTHING`, record, name); err != nil {
			return err
		}
	}
	rating, _ := line.Fields["_rating"].(map[string]any)
	score := strings.ToLower(textOf(rating["score"]))
	if o.Table != "support_case" || score != "good" && score != "bad" {
		return nil
	}
	at := cmp.Or(str(moment(textOf(rating["at"]))), str(moment(line.UpdatedAt)), w.now)
	if err := w.exec(`UPDATE support_case SET satisfaction = ? WHERE id = ?`, map[string]string{"good": "Good", "bad": "Bad"}[score], record); err != nil {
		return err
	}
	return w.exec(`INSERT INTO csat (case_id, asked_at, score, remark, answered_at) SELECT ?, ?, ?, ?, ? WHERE NOT EXISTS (SELECT 1 FROM csat WHERE case_id = ? AND answered_at = ?)`,
		record, at, map[string]int{"good": 5, "bad": 1}[score], textOf(rating["comment"]), at, record, at)
}

// textOf is a source value as text: a number with every digit it was sent with.
func textOf(raw any) string {
	switch v := raw.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(v)
	case json.Number:
		return v.String()
	case bool:
		return strconv.FormatBool(v)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case []any:
		parts := make([]string, len(v))
		for i, x := range v {
			parts[i] = textOf(x)
		}
		return strings.Join(parts, ";")
	}
	raw2, _ := json.Marshal(raw)
	return string(raw2)
}

// moment is a time as the CRM writes one, or nil for nothing a time can be read from.
func moment(text string) any {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	for _, f := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02T15:04:05.000-0700", "2006-01-02T15:04:05-0700"} {
		if t, err := time.Parse(f, text); err == nil {
			return t.UTC().Format(stamp)
		}
	}
	if t, err := time.Parse(time.DateOnly, text); err == nil {
		return t.Format(stamp)
	}
	return nil
}

// shape turns a source value into what one of our fields takes, or says why it can't in a
// sentence. What the field then refuses (a picklist's value, an address) the write says.
func (c *Catalog) shape(f *Field, fm *FieldMap, raw any) (any, error) {
	text := textOf(raw)
	if text == "" {
		return nil, nil
	}
	bad := func(what string) error { return fmt.Errorf("%s: “%s” isn't %s.", f.Label, clip(text), what) }
	switch f.as() {
	case "currency":
		n, ok := minor(text, c.Company.Digits)
		if !ok {
			return nil, bad("money")
		}
		return n, nil
	case "number", "percent":
		x, err := strconv.ParseFloat(strings.NewReplacer(",", "", "%", "", " ", "").Replace(text), 64)
		if err != nil {
			return nil, bad("a number")
		}
		return x, nil
	case "checkbox":
		switch strings.ToLower(text) {
		case "true", "yes", "y", "1", "x", "on", "checked":
			return true, nil
		case "false", "no", "n", "0", "off", "":
			return false, nil
		}
		return nil, bad("yes or no")
	case "date":
		if t := moment(text); t != nil {
			return t.(string)[:10], nil
		}
		return nil, bad("a day")
	case "datetime":
		if t := moment(text); t != nil {
			return t, nil
		}
		return nil, bad("a time")
	case "picklist", "stage":
		return cmp.Or(fm.Values[text], text), nil
	case "multi_picklist":
		var out []string
		for _, one := range strings.Split(text, ";") {
			if one = strings.TrimSpace(one); one != "" {
				out = append(out, cmp.Or(fm.Values[one], one))
			}
		}
		return strings.Join(out, ";"), nil
	}
	return text, nil
}

func clip(s string) string {
	if utf8.RuneCountInString(s) > 40 {
		return string([]rune(s)[:40]) + "…"
	}
	return s
}

// minor is an amount in whole units, as other systems write it (12,500.50, $3, -0.5), in the
// currency's smallest unit, rounded half away from zero.
func minor(text string, digits int) (int64, bool) {
	text = strings.NewReplacer("$", "", "€", "", "£", "", ",", "", " ", "").Replace(text)
	r, ok := new(big.Rat).SetString(text)
	if !ok {
		return 0, false
	}
	r.Mul(r, new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil)))
	n, rest := new(big.Int).QuoRem(r.Num(), r.Denom(), new(big.Int))
	if new(big.Int).Abs(new(big.Int).Mul(rest, big.NewInt(2))).Cmp(r.Denom()) >= 0 {
		n.Add(n, big.NewInt(int64(r.Sign())))
	}
	return n.Int64(), n.IsInt64()
}

// unstage reads a staged line, keeping every digit of its numbers.
func unstage(content string, into *bundle.Line) error {
	dec := json.NewDecoder(strings.NewReader(content))
	dec.UseNumber()
	return dec.Decode(into)
}
