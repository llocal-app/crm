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
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/llocal-app/crm/base/bundle"
	"github.com/llocal-app/crm/base/i18n"
)

func (e *Engine) LoadImport(ctx context.Context, v *Viewer, id int64, dry, flowsOn bool) (*ImportRun, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	plan, err := e.ImportMapping(ctx, v, id)
	if err != nil {
		return nil, err
	}
	r := plan.Run
	switch {
	case r.State == "loading" || r.State == "checking":
		return nil, Refusing(409, i18n.T("import.loading", "This import is loading already."))
	case r.State != "mapping" && r.State != "ready":
		return nil, Refusing(409, i18n.T("import.cant_load", "This import can't be loaded now: it is {state}.", "state", r.State))
	case plan.Problems > 0:
		return nil, Refusing(400, i18n.T("import.needs_you", "{n, plural, one {# thing in the mapping needs} other {# things in the mapping need}} you first: {what}", "n", plan.Problems, "what", FirstProblem(&plan.Mapping)))
	}
	if plan, err = e.SaveImportMapping(ctx, v, id, plan.Mapping); err != nil {
		return nil, err
	}
	if !dry && plan.Need > plan.Free {
		return nil, Refusing(400, i18n.T("import.move_room", "This move needs about {need} on disk, and {free} is free. {plan, select, basic {Basic holds 1 GB: move {app} to Pro, which holds 20 GB, at llocal, then try again.} other {Make room (the Recycle Bin, old files), or move {app} to a larger plan at llocal, then try again.}}", "need", Bytes(plan.Need), "free", Bytes(plan.Free), "plan", e.plan(plan.Need)))
	}
	if r.IsPull {
		for _, begin := range e.beginning {
			if err := begin(ctx, v, id); err != nil {
				return nil, err
			}
		}
	}
	if _, err := e.db.ExecContext(ctx, `UPDATE import_run SET state = 'loading', is_dry_run = ?, has_flows_on = ?, error = '' WHERE id = ?`, dry, flowsOn, id); err != nil {
		return nil, err
	}
	if err := e.Queue(ctx, e.db, "import_load", fmt.Sprint(id), e.Now()); err != nil {
		return nil, err
	}
	return e.RunOf(ctx, id)
}

func Count(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

func FirstProblem(m *Mapping) string {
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

type loader struct {
	e       *Engine
	r       *ImportRun
	c       *Catalog
	stage   *sql.DB
	dry     bool
	order   []*ObjectMap
	maps    map[string]*ObjectMap
	users   map[string]int64
	waiting map[string]int64
	owner   *Field
	creator *Field

	unshared bool
}

type staged struct {
	id         int64
	object     string
	source     string
	content    string
	line       bundle.Line
	state      string
	note       string
	record     int64
	waiting    bool
	empty      int
	done       bool
	changed    string
	mine       bool
	wants      map[string]any
	waitingFor []string
}

func (e *Engine) loader(ctx context.Context, r *ImportRun) (*loader, error) {
	m, err := e.keptMapping(ctx, r.Source)
	if err != nil || m == nil {
		return nil, CmpErr(err, fmt.Errorf("import %d has no mapping kept", r.ID))
	}
	db, err := e.Staging(r.ID, false)
	if err != nil {
		return nil, err
	}
	c := e.Catalog()
	l := &loader{e: e, r: r, c: c, stage: db, dry: r.DryRun, maps: map[string]*ObjectMap{}, users: map[string]int64{}, waiting: map[string]int64{},
		owner: c.ByName["record"].byName["owner_id"], creator: c.ByName["record"].byName["created_by"]}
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
	rank := func(om *ObjectMap) int {
		switch om.To {
		case "activity":
			return 3
		case "file":
			return 4
		}
		return 2
	}
	early := func(om *ObjectMap) int { return e.landings[om.To].Early }
	depends := func(a, b *ObjectMap) bool {
		if early(b) > 0 && early(b) < early(a) || rank(a) >= 3 && rank(b) < rank(a) {
			return true
		}
		so := SourceObject(&r.Manifest, a.Source)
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
		if next == nil {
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

const mergedBefore = ", as before."

const twice = "In the file more than once"

func (e *Engine) loadJob(ctx context.Context, j *Job) error {
	var id int64
	fmt.Sscan(j.About, &id)
	r, err := e.RunOf(ctx, id)
	if err != nil || r.State != "loading" && r.State != "checking" {
		j.Done = true
		return nil
	}
	l, err := e.loader(ctx, r)
	if err != nil {
		j.Done, j.Stop = true, true
		return CmpErr(e.failImport(ctx, id, err), err)
	}
	defer l.stage.Close()
	if !r.FlowsOn {
		ctx = context.WithValue(ctx, quiet{}, true)
	}
	until := time.Now().Add(importSlice)
	// Statistics taken before a load make a join that was cheap on a small file a scan of a large one.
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
		if !l.dry && len(r.Manifest.Setup) > 0 && r.Kind == "bundle" {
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
	summary := r.Summary
	state, finished := "done", any(e.Stamp())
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

func (l *loader) rows(ctx context.Context, object string, after int64, waiting bool, most int) ([]staged, error) {
	query := `SELECT id, source_id, content, record_id, state, note, is_waiting, empty_lookups, changed FROM import_row WHERE source_object = ? AND id > ? AND state = 'staged' ORDER BY id LIMIT ?`
	if waiting {
		query = `SELECT id, source_id, content, record_id, state, note, is_waiting, empty_lookups, changed FROM import_row WHERE source_object = ? AND id > ? AND is_waiting = 1 ORDER BY id LIMIT ?`
	}
	var out []staged
	err := Each(ctx, l.stage, query, []any{object, after, most}, func(rows *sql.Rows) error {
		s := staged{object: object}
		var record sql.NullInt64
		if err := rows.Scan(&s.id, &s.source, &s.content, &record, &s.state, &s.note, &s.waiting, &s.empty, &s.changed); err != nil {
			return err
		}
		s.record = record.Int64
		if err := Unstage(s.content, &s.line); err != nil {
			return err
		}
		out = append(out, s)
		return nil
	})
	return out, err
}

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
		record := NullID(s.record)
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

func (l *loader) first(ctx context.Context, om *ObjectMap, rows []staged, until time.Time) error {
	err := l.e.Write(ctx, importer(), func(w *Work) error {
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
		l.waiting = map[string]int64{}
	}
	return l.keep(ctx, rows)
}

func (l *loader) made(w *Work, record int64) (mine bool, err error) {
	err = w.Tx.QueryRowContext(w.Ctx, `SELECT EXISTS (SELECT 1 FROM external_ref WHERE record_id = ? AND import_run_id = ?)`, record, l.r.ID).Scan(&mine)
	return mine, err
}

func (l *loader) key(object, id string) string {
	if l.r.Kind == "spreadsheet" && strings.HasPrefix(id, "row ") {
		id += "@" + l.r.Summary.File
	}
	return l.r.Source + ":" + object + ":" + id
}

func hash(content string, om *ObjectMap) string {
	h := sha256.New()
	h.Write([]byte(content))
	mapped, _ := json.Marshal(om.Fields)
	h.Write(mapped)
	h.Write([]byte(om.To))
	return hex.EncodeToString(h.Sum(nil))[:32]
}

func (l *loader) row(w *Work, om *ObjectMap, s *staged) error {
	key, sum := l.key(om.Source, s.source), hash(s.content, om)
	if om.To == "activity" {
		return l.item(w, om, s, key)
	}
	o := l.c.ByName[om.To]
	var ref struct {
		record  int64
		hash    sql.NullString
		deleted sql.NullString
		run     sql.NullInt64
		name    string
		loaded  sql.NullString
	}
	err := w.Tx.QueryRowContext(w.Ctx, `SELECT x.record_id, x.content_hash, (SELECT deleted_at FROM record WHERE id = x.record_id), x.import_run_id,
		(SELECT name FROM record WHERE id = x.record_id), x.loaded FROM external_ref x WHERE x.ref = ?`, key).
		Scan(&ref.record, &ref.hash, &ref.deleted, &ref.run, &ref.name, &ref.loaded)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	found, hadHash := err == nil, ref.hash
	same := found && !ref.run.Valid && strings.HasPrefix(ref.hash.String, "same:")
	if same && ref.hash.String == "same:"+sum {
		ref.hash.String = sum
	}
	switch {
	case found && ref.deleted.Valid:
		s.state, s.note = "refused", "It was deleted here. Restore it from the Recycle Bin, then run the import again to bring it back."
		return nil
	case found && ref.hash.String == sum && !ref.run.Valid:
		s.state, s.record, s.note = "merged", ref.record, fmt.Sprintf("One with %s"+mergedBefore, cmp.Or(ref.name, "a record here"))
		return nil
	case found && ref.hash.String == sum && (ref.loaded.Valid || l.r.Since != nil):
		s.state, s.record = "unchanged", ref.record
		return nil
	}
	values, problems, err := l.values(w.Ctx, w.Tx, om, s, false)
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
	here := found && (same || !ref.run.Valid)
	if found && !here {
		var by sql.NullInt64
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT updated_by FROM record WHERE id = ?`, ref.record).Scan(&by); err != nil {
			return err
		}
		here = by.Valid
	}
	mine, landing := false, l.e.landings[om.To]
	var beside int64
	if object, sid, ok := strings.Cut(s.line.SameAs, ":"); ok && !found && l.dry {
		var state, content string
		if l.stage.QueryRowContext(w.Ctx, `SELECT state, content FROM import_row WHERE source_object = ? AND source_id = ?`, object, sid).Scan(&state, &content) == nil && state == "made" {
			name, err := l.e.rowName(w.Ctx, l, object, sql.NullInt64{}, content)
			s.state, s.mine, s.note = "merged", true, fmt.Sprintf(landing.Became, name)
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
			note = fmt.Sprintf(landing.Became, twinName)
			o = l.c.ByName[twinObject]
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
		case twin != 0 && twinObject == om.To && landing.Twin != nil:
			record, state, matched = twin, "merged", true
			note = fmt.Sprintf(landing.Same, twinName)
			if mine {
				note = twice + landing.Again
			}
		case twin != 0 && twinObject != om.To:
			note, beside = fmt.Sprintf("Also the %s %s.", strings.ToLower(l.c.ByName[twinObject].Label), twinName), twin
		}
		here, s.mine = record != 0 && !mine, mine
	}
	own := found && ref.run.Valid && !same || !found && !matched
	base := sums(ref.loaded)
	var changed map[string][2]any
	var loaded any
	given := slices.Collect(maps.Keys(values))
	err = w.within(w.Ctx, w.V, func(w *Work) error {
		switch {
		case record == 0:
			if _, has := values["owner_id"]; !has && pending == 0 && o.Kind == "record" && l.r.StartedBy != nil {
				values["owner_id"] = *l.r.StartedBy
			}
			id, err := w.Create(o.Name, values)
			if err != nil {
				return err
			}
			record, state = id, "made"
		case mine:
			if _, err := l.change(w, o, record, values, "join", nil); err != nil {
				return err
			}
		case found && (!here || own && base != nil && om.Fill != "replace"):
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
		if beside != 0 {
			if err := landing.Beside(w, record, beside); err != nil {
				return err
			}
		}
		if state == "made" {
			if err := w.Exec(`UPDATE record SET created_at = coalesce(?, created_at), updated_at = coalesce(?, ?, updated_at), created_by = ? WHERE id = ?`,
				Moment(cmp.Or(s.line.CreatedAt, createdOf(om, s))), Moment(s.line.UpdatedAt), Moment(cmp.Or(s.line.CreatedAt, createdOf(om, s))), NullID(created), record); err != nil {
				return err
			}
			if err := w.began(o, record); err != nil {
				return err
			}
			if createdPending != 0 && l.creator != nil {
				if err := w.Exec(`INSERT OR REPLACE INTO pending_user (record_id, field_id, source_owner_id) VALUES (?, ?, ?)`, record, l.creator.ID, createdPending); err != nil {
					return err
				}
			}
		} else if len(changed) > 0 && s.line.UpdatedAt != "" {
			if err := w.Exec(`UPDATE record SET updated_at = coalesce(?, updated_at) WHERE id = ?`, Moment(s.line.UpdatedAt), record); err != nil {
				return err
			}
		}
		if _, given := values["owner_id"]; pending != 0 && o.Kind == "record" && (state == "made" || given) {
			if err := w.Exec(`INSERT OR REPLACE INTO pending_user (record_id, field_id, source_owner_id) VALUES (?, ?, ?)`, record, l.owner.ID, pending); err != nil {
				return err
			}
		} else if _, given := values["owner_id"]; owner != 0 && given {
			if err := w.Exec(`DELETE FROM pending_user WHERE record_id = ? AND field_id = ?`, record, l.owner.ID); err != nil {
				return err
			}
		}
		if err := l.tags(w, record, s.line); err != nil {
			return err
		}
		if landing.Landed != nil {
			if err := landing.Landed(w, record, s.line, state == "made"); err != nil {
				return err
			}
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
		return w.Exec(`INSERT INTO external_ref (ref, record_id, import_run_id, content_hash, seen_at, loaded) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (ref) DO UPDATE SET record_id = excluded.record_id, content_hash = excluded.content_hash, seen_at = excluded.seen_at,
			loaded = coalesce(excluded.loaded, loaded)`, key, record, run, sum, w.Now, loaded)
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

func (l *loader) change(w *Work, o *Object, record int64, values map[string]any, how string, base map[string]string) (map[string][2]any, error) {
	before, err := w.Row(o, record, "")
	if err != nil {
		return nil, err
	}
	if _, owned := values["owner_id"]; owned && before["owner_id"] == nil && l.owner != nil {
		var waits int64
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT count(*) FROM pending_user WHERE record_id = ? AND field_id = ?`, record, l.owner.ID).Scan(&waits); err != nil {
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
	if err := w.Update(o.Name, record, values, nil); err != nil {
		return nil, err
	}
	after, err := w.Row(o, record, "")
	if err != nil {
		return nil, err
	}
	out := map[string][2]any{}
	for name := range values {
		if was, now := before[name], after[name]; !Same(was, now) && fmt.Sprint(was) != fmt.Sprint(now) {
			out[name] = [2]any{was, now}
		}
	}
	return out, nil
}

func blankValue(v any) bool { return v == nil || v == "" }

func cased(s string) int {
	if s != strings.ToLower(s) && s != strings.ToUpper(s) {
		return 1
	}
	return 0
}

func sumOf(v any) string {
	h := sha256.Sum256([]byte(fmt.Sprint(v)))
	return hex.EncodeToString(h[:6])
}

func sums(loaded sql.NullString) map[string]string {
	if !loaded.Valid {
		return nil
	}
	out := map[string]string{}
	json.Unmarshal([]byte(loaded.String), &out)
	return out
}

func (l *loader) loaded(w *Work, o *Object, record int64, base map[string]string, written map[string]any, given []string) (any, error) {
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
		row, err := w.Row(o, record, "")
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

func changedJSON(changed map[string][2]any) string {
	if len(changed) == 0 {
		return ""
	}
	raw, _ := json.Marshal(changed)
	return string(raw)
}

func (l *loader) keepChange(w *Work, record int64, key string, had bool, hash sql.NullString, changed map[string][2]any) error {
	if len(changed) == 0 || l.dry {
		return nil
	}
	was, now := map[string]any{}, map[string]any{}
	var oldWas, oldNow string
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT was, now FROM import_changed WHERE import_run_id = ? AND ref = ?`, l.r.ID, key).Scan(&oldWas, &oldNow); err == nil {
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
	return w.Exec(`INSERT INTO import_changed (import_run_id, record_id, ref, had_ref, ref_hash, was, now) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (import_run_id, ref) DO UPDATE SET was = excluded.was, now = excluded.now`, l.r.ID, record, key, had, hash, string(rawWas), string(rawNow))
}

func createdOf(om *ObjectMap, s *staged) string {
	for _, fm := range om.Fields {
		if fm.To == "" && createdWords[Norm(fm.Source)] {
			return TextOf(s.line.Fields[fm.Source])
		}
	}
	return ""
}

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
			return cmp.Or(s.line.Refs[fm.Source], TextOf(s.line.Fields[fm.Source]))
		}
	}
	return ""
}

func (l *loader) values(ctx context.Context, q Queryer, om *ObjectMap, s *staged, strict bool) (map[string]any, []string, error) {
	values := map[string]any{}
	var problems []string
	so := SourceObject(&l.r.Manifest, om.Source)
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
			text := cmp.Or(ref, TextOf(raw))
			if !ok && !isRef && l.r.Kind != "spreadsheet" {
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
		if f.Of != nil {
			ids, coming, err := l.pointMany(ctx, q, sf, f, cmp.Or(ref, TextOf(raw)), strict)
			if err != nil {
				return nil, nil, err
			}
			if values[f.Name] = ids; coming {
				s.waiting, s.waitingFor = true, append(s.waitingFor, f.Name)
			}
			continue
		}
		v, err := l.c.shape(f, &fm, raw)
		if err != nil {
			problems = append(problems, err.Error())
			s.want(f.Name, TextOf(raw))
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
	o := l.c.ByName[om.To]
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
					s.want(name, TextOf(given))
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

func rawOf(om *ObjectMap, s *staged, field string) string {
	if set, ok := s.line.Fields[putRight].(map[string]any); ok && set[field] != nil {
		return TextOf(set[field])
	}
	for _, fm := range om.Fields {
		if fm.To == field {
			return TextOf(s.line.Fields[fm.Source])
		}
	}
	return ""
}

const putRight = "_put_right"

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

func (l *loader) point(ctx context.Context, q Queryer, sf bundle.Field, f *Field, text string, strict bool) (int64, bool, error) {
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
		return 0, err == nil && (came || !strict && state == "staged"), Ignore(err, sql.ErrNoRows)
	}
	if f.Target == nil {
		return 0, false, nil
	}
	var kinds []int64
	for _, x := range l.c.family(f.Target) {
		kinds = append(kinds, x.ID)
	}
	var record int64
	err := q.QueryRowContext(ctx, fmt.Sprintf(`SELECT id FROM record WHERE object_id IN (%s) AND name = ? AND deleted_at IS NULL ORDER BY id LIMIT 1`, Ints(kinds)), text).Scan(&record)
	return record, false, Ignore(err, sql.ErrNoRows)
}

func (l *loader) pointMany(ctx context.Context, q Queryer, sf bundle.Field, f *Field, text string, strict bool) (any, bool, error) {
	var ids []int64
	waits := false
	for _, one := range splitAll([]string{text}) {
		var id int64
		var coming bool
		var err error
		switch f.Of.Name {
		case "user":
			if id = l.users[one]; id != 0 {
				break
			}
			err = Ignore(q.QueryRowContext(ctx, `SELECT id FROM _user WHERE gone_at IS NULL AND (lower(email) = lower(?1) OR name = ?1 COLLATE NOCASE) ORDER BY id LIMIT 1`, one).Scan(&id), sql.ErrNoRows)
		case "team":
			err = Ignore(q.QueryRowContext(ctx, `SELECT id FROM _group WHERE gone_at IS NULL AND name = ? COLLATE NOCASE ORDER BY id LIMIT 1`, one).Scan(&id), sql.ErrNoRows)
		default:
			id, coming, err = l.point(ctx, q, sf, &Field{Target: f.Of}, one, strict)
		}
		if err != nil {
			return nil, false, err
		}
		if waits = waits || coming; id != 0 {
			ids = append(ids, id)
		}
	}
	many, err := l.c.parseMany(f, ids, true)
	return many, waits, err
}

func (l *loader) who(w *Work, ref string) (user int64, pending int64) {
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
	for _, u := range l.r.Manifest.Users {
		if u.ID == ref {
			name, email = u.Name, u.Email
		}
	}
	if _, known := l.users[ref]; !known {
		if strings.Contains(ref, "@") {
			email = strings.ToLower(ref)
		}
		var id int64
		if w.Tx.QueryRowContext(w.Ctx, `SELECT id FROM _user WHERE gone_at IS NULL AND (lower(email) = lower(?) OR name = ? COLLATE NOCASE) ORDER BY id LIMIT 1`, ref, ref).Scan(&id) == nil {
			l.users[ref] = id
			return id, 0
		}
	}
	var id int64
	if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO source_owner (source, source_id, name, email) VALUES (?, ?, ?, ?)
		ON CONFLICT (source, source_id) DO UPDATE SET name = excluded.name, email = excluded.email RETURNING id`, l.r.Source, ref, name, email).Scan(&id); err != nil {
		return 0, 0
	}
	l.waiting[ref] = id
	return 0, id
}

func (l *loader) twin(w *Work, o *Object, om *ObjectMap, s *staged, values map[string]any) (id int64, object, name string, same bool, err error) {
	sheet := l.r.Kind == "spreadsheet"
	if om.Duplicates == "add" {
		return 0, "", "", false, nil
	}
	var kind int64
	if s.line.SameAs != "" {
		if object, sid, ok := strings.Cut(s.line.SameAs, ":"); ok {
			if w.Tx.QueryRowContext(w.Ctx, `SELECT r.id, r.object_id, r.name FROM record r WHERE r.id = (SELECT record_id FROM external_ref WHERE ref = ?) AND r.deleted_at IS NULL`,
				l.key(object, sid)).Scan(&id, &kind, &name) == nil && l.c.ByID[kind].Table == o.Table {
				return id, l.c.ByID[kind].Name, name, true, nil
			}
		}
	}
	switch {
	case l.e.landings[om.To].Twin != nil:
		id, kind, name, err = l.e.landings[om.To].Twin(w, o, values, sheet)
	case sheet && o.name != nil && o.name.Column != "":
		text, _ := values[o.name.Name].(string)
		if text == "" {
			return 0, "", "", false, nil
		}
		err = w.Tx.QueryRowContext(w.Ctx, `SELECT id, object_id, name FROM record WHERE object_id = ? AND name = ? AND deleted_at IS NULL ORDER BY id LIMIT 1`, o.ID, text).Scan(&id, &kind, &name)
	default:
		return 0, "", "", false, nil
	}
	if err == sql.ErrNoRows {
		return 0, "", "", false, nil
	}
	if err != nil {
		return 0, "", "", false, err
	}
	return id, l.c.ByID[kind].Name, name, false, nil
}

func (l *loader) second(ctx context.Context, om *ObjectMap, rows []staged, until time.Time) error {
	err := l.e.Write(ctx, importer(), func(w *Work) error {
		for i := range rows {
			s := &rows[i]
			if i > 0 && time.Now().After(until) {
				break
			}
			waited := map[string]bool{}
			values, _, err := l.values(w.Ctx, w.Tx, om, s, true)
			if err != nil {
				return err
			}
			for _, f := range s.waitingFor {
				waited[f] = true
			}
			fill := map[string]any{}
			for name, v := range values {
				if f := target(l.c, om.To, name); f != nil && (f.Type == "lookup" || f.Of != nil) && v != nil {
					fill[name] = v
				}
			}
			s.waiting, s.waitingFor, s.done = false, nil, true
			if len(fill) == 0 || s.record == 0 {
				continue
			}
			err = w.within(w.Ctx, w.V, func(w *Work) error {
				how, key := "all", l.key(om.Source, s.source)
				var own, untouched bool
				var loaded sql.NullString
				if err := w.Tx.QueryRowContext(w.Ctx, `SELECT x.import_run_id IS NOT NULL, r.updated_by IS NULL, x.loaded FROM external_ref x JOIN record r ON r.id = x.record_id WHERE x.ref = ?`,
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
				o := l.c.ByName[om.To]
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
					if err := w.Exec(`UPDATE external_ref SET loaded = coalesce(?, loaded) WHERE ref = ?`, sums, key); err != nil {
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
				if err := w.Tx.QueryRowContext(w.Ctx, `SELECT EXISTS (SELECT 1 FROM import_changed WHERE import_run_id = ? AND ref = ? AND had_ref = 1), (SELECT ref_hash FROM import_changed WHERE import_run_id = ? AND ref = ?)`,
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

func (l *loader) dryLookups(ctx context.Context) error {
	for _, om := range l.order {
		for after := int64(0); ; {
			rows, err := l.rows(ctx, om.Source, after, true, 500)
			if err != nil || len(rows) == 0 {
				return Ignore(err, nil)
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

func (l *loader) item(w *Work, om *ObjectMap, s *staged, key string) error {
	var seen int64
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT id FROM item WHERE ref_key = ? AND ref = ?`, RefKey(key), key).Scan(&seen); err == nil {
		s.state, s.record = "unchanged", seen
		return nil
	} else if err != sql.ErrNoRows {
		return err
	}
	so := SourceObject(&l.r.Manifest, om.Source)
	values := map[string]any{}
	var on []int64
	var problems []string
	formatted := false
	for _, fm := range om.Fields {
		f := target(l.c, "activity", fm.To)
		if f == nil {
			continue
		}
		formatted = formatted || f.Name == "body" && slices.ContainsFunc(so.Fields, func(x bundle.Field) bool { return x.Name == fm.Source && x.Type == "rich_text" })
		raw, ref := s.line.Fields[fm.Source], s.line.Refs[fm.Source]
		if f.Name == "on" {
			var sf bundle.Field
			for _, x := range so.Fields {
				if x.Name == fm.Source {
					sf = x
				}
			}
			if text := cmp.Or(ref, TextOf(raw)); text != "" {
				id, coming, err := l.point(w.Ctx, w.Tx, sf, &Field{Type: "lookup"}, text, true)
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
		text := TextOf(raw)
		switch f.Name {
		case "kind":
			text = cmp.Or(fm.Values[text], text)
		case "direction":
			text = map[string]string{"in": "in", "inbound": "in", "incoming": "in", "received": "in", "out": "out", "outbound": "out", "outgoing": "out", "sent": "out"}[strings.ToLower(text)]
		case "occurred_at", "ends_at":
			if t := Moment(text); t != nil {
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
	at := cmp.Or(Str(values["occurred_at"]), Str(Moment(s.line.CreatedAt)), w.Now)
	if end, err := time.Parse(Stamp, Str(values["ends_at"])); err == nil && values["duration_seconds"] == nil {
		if start, err := time.Parse(Stamp, at); err == nil && end.After(start) {
			values["duration_seconds"] = int64(end.Sub(start).Seconds())
		}
	}
	body := Str(values["body"])
	whole := Reading{Text: body}
	if formatted {
		var err error
		if whole, err = w.Reads(Prose(foreigners(body))); err != nil {
			return err
		}
	}
	body = whole.Text
	if len(body) > noteMost {
		cut := noteMost
		for !utf8.RuneStart(body[cut]) {
			cut--
		}
		body, whole.Doc, s.note = body[:cut], nil, "Its words were cut to 32 KB."
	}
	author, _ := l.who(w, cmp.Or(s.line.CreatedBy, s.line.Owner))
	err := w.within(w.Ctx, w.V, func(w *Work) error {
		a := &Brought{Kind: Str(values["kind"]), At: at, Values: values, On: on}
		if t := w.e.talk; t.Joining != nil {
			if err := t.Joining(w, a); err != nil {
				return err
			}
		}
		if !slices.Contains(w.e.talk.Kinds, a.Kind) {
			a.Kind = "note"
		}
		if a.Conversation != 0 {
			if err := w.Exec(`UPDATE conversation SET item_count = item_count + 1, last_item_at = max(coalesce(last_item_at, ''), ?) WHERE id = ?`, at, a.Conversation); err != nil {
				return err
			}
		} else {
			res, err := w.Tx.ExecContext(w.Ctx, `INSERT INTO conversation (kind, subject, item_count, last_item_at, created_at) VALUES (?, ?, 1, ?, ?)`, a.Kind, Str(values["subject"]), at, w.Now)
			if err != nil {
				return err
			}
			a.Conversation, _ = res.LastInsertId()
		}
		columns, marks, args := []string{"conversation_id", "kind", "direction", "is_public", "occurred_at", "duration_seconds", "outcome", "ref", "ref_key", "created_by", "created_through", "created_at", "body", "doc"},
			"?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'import', ?, ?, ?", []any{a.Conversation, a.Kind, a.Direction, a.Public, at, values["duration_seconds"], Nullable(Str(values["outcome"])), key, RefKey(key), NullID(author), w.Now, body, whole.Doc}
		for _, f := range l.c.ByName["activity"].Fields {
			if v, ok := values[f.Name]; ok && f.Custom {
				columns, marks, args = append(columns, Ident(f.Column)), marks+", ?", append(args, v)
			}
		}
		res, err := w.Tx.ExecContext(w.Ctx, fmt.Sprintf(`INSERT INTO item (%s) VALUES (%s)`, strings.Join(columns, ", "), marks), args...)
		if err != nil {
			return err
		}
		a.Item, _ = res.LastInsertId()
		s.record = a.Item
		if err := w.Exec(`INSERT INTO item_search (rowid, body) VALUES (?, ?)`, a.Item, strings.TrimSpace(Str(values["subject"])+" "+body)); err != nil {
			return err
		}
		if err := w.spoke(a.Item, body); err != nil {
			return err
		}
		link := func(record int64, reason string, via any) error {
			return w.Exec(`INSERT INTO conversation_link (conversation_id, record_id, reason, via_record_id, created_at) VALUES (?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
				a.Conversation, record, reason, via, w.Now)
		}
		for _, id := range on {
			o, err := w.Kind(id)
			if err != nil {
				return err
			}
			row, err := w.Row(o, id, "")
			if err != nil {
				return err
			}
			if err := link(id, "source", nil); err != nil {
				return err
			}
			if err := w.Above(o, id, row, link); err != nil {
				return err
			}
		}
		if t := w.e.talk; t.Joined != nil {
			if err := t.Joined(w, a); err != nil {
				return err
			}
		}
		if err := w.Exec(`UPDATE record SET last_activity_at = ? WHERE id IN (SELECT record_id FROM conversation_link WHERE conversation_id = ?) AND (last_activity_at IS NULL OR last_activity_at < ?)`,
			at, a.Conversation, at); err != nil {
			return err
		}
		return w.Exec(`INSERT INTO import_made (import_run_id, item_id) VALUES (?, ?)`, l.r.ID, a.Item)
	})
	if err != nil {
		return err
	}
	s.state = "made"
	return nil
}

func (l *loader) file(ctx context.Context, om *ObjectMap, b filer, s *staged) error {
	so := SourceObject(&l.r.Manifest, om.Source)
	var on int64
	name := path.Base(s.line.File)
	s.done = true
	for _, fm := range om.Fields {
		raw, ref := s.line.Fields[fm.Source], s.line.Refs[fm.Source]
		switch fm.To {
		case "name":
			name = cmp.Or(TextOf(raw), name)
		case "on":
			var sf bundle.Field
			for _, x := range so.Fields {
				if x.Name == fm.Source {
					sf = x
				}
			}
			if text := cmp.Or(ref, TextOf(raw)); text != "" && on == 0 {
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
		there := cmp.Or(l.e.VendorName(l.r.Kind), "the system it came from")
		switch TextOf(s.line.Fields["_missing"]) {
		case "large":
			s.note = i18n.T("import.file_large", "It is over 25 MB, the most {app} keeps, so it {dry, select, true {won’t come} other {didn’t come}}. It is still in {system}.", "dry", fmt.Sprint(l.dry), "system", there).String()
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
		s.state, s.note = "refused", i18n.T("import.file_over", "{name} is over 25 MB, the most {app} keeps.", "name", name).String()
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
	got, part, err := l.e.StageFile(name, body)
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
	Filing.Lock()
	defer Filing.Unlock()
	if err := l.e.KeepFile(got, part); err != nil {
		return err
	}
	err = l.e.Write(ctx, importer(), func(w *Work) error {
		if err := w.File(got, 0); err != nil {
			return err
		}
		o, err := w.Kind(on)
		if err != nil {
			return err
		}
		w.Events = append(w.Events, Event{o.Name, on})
		return w.Exec(`INSERT INTO import_made (import_run_id, file_id) VALUES (?, ?)`, l.r.ID, got.ID)
	})
	if err != nil {
		return err
	}
	s.state, s.record = "made", got.ID
	return nil
}

type filer interface {
	File(name string) (io.ReadCloser, int64, error)
}

func (e *Engine) files(r *ImportRun) (filer, func(), error) {
	if r.Conn != 0 {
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

func (l *loader) team(w *Work, line bundle.Line) int64 {
	ref := TextOf(line.Fields["_team"])
	if ref == "" {
		return 0
	}
	for _, u := range l.r.Manifest.Users {
		if u.ID == ref && u.Team {
			var id int64
			w.Tx.QueryRowContext(w.Ctx, `SELECT id FROM _group WHERE name = ? COLLATE NOCASE`, u.Name).Scan(&id)
			return id
		}
	}
	return 0
}

func (l *loader) tags(w *Work, record int64, line bundle.Line) error {
	for _, name := range splitAll([]string{strings.ReplaceAll(TextOf(line.Fields["_tags"]), ",", ";")}) {
		if name = strings.Join(strings.Fields(name), " "); name == "" || utf8.RuneCountInString(name) > 40 {
			continue
		}
		if err := w.Exec(`INSERT INTO tag (name) VALUES (?) ON CONFLICT (name) DO NOTHING`, name); err != nil {
			return err
		}
		if err := w.Exec(`INSERT INTO record_tag (record_id, tag_id) SELECT ?, id FROM tag WHERE name = ? ON CONFLICT DO NOTHING`, record, name); err != nil {
			return err
		}
	}
	return nil
}

func TextOf(raw any) string {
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
			parts[i] = TextOf(x)
		}
		return strings.Join(parts, ";")
	}
	raw2, _ := json.Marshal(raw)
	return string(raw2)
}

func Moment(text string) any {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	for _, f := range []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02T15:04:05.000-0700", "2006-01-02T15:04:05-0700"} {
		if t, err := time.Parse(f, text); err == nil {
			return t.UTC().Format(Stamp)
		}
	}
	if t, err := time.Parse(time.DateOnly, text); err == nil {
		return t.Format(Stamp)
	}
	return nil
}

// A person's or a file's number is another's in the system a document comes from.
var foreign = regexp.MustCompile(`\]\(mention:[^)\s]+\)|!?\[((?:[^\]\\]|\\.)*)\]\(file:[^)]*\)`)

func foreigners(text string) string {
	return foreign.ReplaceAllStringFunc(text, func(m string) string {
		if strings.HasPrefix(m, "](") {
			return "](mention:)"
		}
		return foreign.FindStringSubmatch(m)[1]
	})
}

func (c *Catalog) shape(f *Field, fm *FieldMap, raw any) (any, error) {
	text := TextOf(raw)
	if text == "" {
		return nil, nil
	}
	bad := func(what string) error { return fmt.Errorf("%s: “%s” isn't %s.", f.Label, Clip(text), what) }
	switch f.As() {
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
	case "duration":
		n, err := c.parse(f, text, false)
		if err != nil {
			return nil, bad("a length of time")
		}
		return n, nil
	case "decimal":
		return strings.NewReplacer(",", "", " ", "").Replace(text), nil
	case "date":
		if t := Moment(text); t != nil {
			return t.(string)[:10], nil
		}
		return nil, bad("a day")
	case "datetime":
		if t := Moment(text); t != nil {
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
	case "rich_text":
		return foreigners(text), nil
	}
	return text, nil
}

func Cut(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func Clip(s string) string {
	if utf8.RuneCountInString(s) > 40 {
		return string([]rune(s)[:40]) + "…"
	}
	return s
}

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

func Unstage(content string, into *bundle.Line) error {
	dec := json.NewDecoder(strings.NewReader(content))
	dec.UseNumber()
	return dec.Decode(into)
}
