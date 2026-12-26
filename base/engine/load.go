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
	order "github.com/llocal-app/crm/base/rank"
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
	if !dry {
		if err := daysSaid(&plan.Mapping); err != nil {
			return nil, err
		}
		if err := e.movedNow(ctx, e.db, r.Source, `id <> ?2 AND state IN ('loading', 'checking') AND is_dry_run = 0`, id); err != nil {
			return nil, err
		}
		if err := e.makeMapped(ctx, v, r, &plan.Mapping); err != nil {
			return nil, err
		}
	}
	kept, err := e.keptMapping(ctx, r.Source)
	if err != nil {
		return nil, err
	}
	if kept != nil {
		plan.Mapping.Sent = kept.Sent
	}
	if plan, err = e.keepMapping(ctx, v, r, plan.Mapping, !dry); err != nil {
		return nil, err
	}
	if !dry && plan.Need > plan.Free {
		return nil, Refusing(400, i18n.T("import.move_room", "This move needs about {need} on disk, and {free} is free. {plan, select, basic {Basic holds 1 GB: move {app} to Pro, which holds 10 GB, at llocal, then try again.} other {Make room (the Recycle Bin, old files), or move {app} to a larger plan at llocal, then try again.}}", "need", Bytes(plan.Need), "free", Bytes(plan.Free), "plan", e.plan(plan.Need)))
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
	e.goesOn(id)
	return e.RunOf(ctx, id)
}

// takesOver makes what an undone move left, and this one found, this one's, with all that came on it: from now on it is brought up
// to date with the rest, and leaves with it.
func (l *loader) takesOver(ctx context.Context) error {
	const undone = `import_run_id IN (SELECT id FROM import_run WHERE source = ?2 AND state = 'undone')`
	found, err := idsIn(ctx, l.stage, `SELECT DISTINCT record_id FROM import_row WHERE state IN ('unchanged', 'updated', 'merged') AND record_id IS NOT NULL`)
	if err != nil {
		return err
	}
	for some := range slices.Chunk(found, 500) {
		for _, take := range []string{`UPDATE external_ref SET import_run_id = ?1 WHERE record_id IN (%[1]s) AND ` + undone,
			`UPDATE import_made SET import_run_id = ?1 WHERE ` + undone + ` AND (file_id IN (SELECT id FROM file WHERE record_id IN (%[1]s))
				OR item_id IN (SELECT i.id FROM item i JOIN conversation_link l ON l.conversation_id = i.conversation_id WHERE l.record_id IN (%[1]s)))`} {
			if _, err := l.e.db.ExecContext(ctx, fmt.Sprintf(take, Ints(some)), l.r.ID, l.r.Source); err != nil {
				return err
			}
		}
	}
	set, err := Table(ctx, l.stage, `SELECT DISTINCT tbl, new FROM setup_id`)
	for _, row := range set {
		if err == nil {
			_, err = l.e.db.ExecContext(ctx, `UPDATE import_set SET import_run_id = ?1 WHERE tbl = ?3 AND made = ?4 AND `+undone, l.r.ID, l.r.Source, row["tbl"], row["new"])
		}
	}
	return err
}

// daysSaid refuses a move whose days may be either way, or each would come with its day and its month changed about.
func daysSaid(m *Mapping) error {
	for _, om := range m.Objects {
		for _, fm := range om.Fields {
			if fm.Unsure && (fm.To != "" || fm.Make) && (om.To != "" || om.Make) {
				return Refusing(409, i18n.T("import.days_unsaid", "{field} can be read two ways: 5/12/2026 is the 5th of December or the 12th of May. Say which it is, and it can be imported.", "field", cmp.Or(fm.Label, fm.Source)))
			}
		}
	}
	return nil
}

// thenTries has a move whose every line has its place tried as soon as it is read, where the app does that by itself.
func (e *Engine) thenTries(ctx context.Context, id int64) error {
	if !e.triesItself || !e.hurries {
		return nil
	}
	// What the app brings in at once goes on by its own hand: a try beside it would take its place.
	if err := e.Exists(ctx, e.db, `SELECT 1 FROM import_run WHERE id = ? AND kind NOT IN ('sample', ?)`, id, asNew); err != nil {
		return Ignore(err, sql.ErrNoRows)
	}
	if err := e.Queue(ctx, e.db, "import_try", fmt.Sprint(id), e.Now()); err != nil {
		return err
	}
	e.goesOn(id)
	return nil
}

func (e *Engine) tryJob(ctx context.Context, j *Job) error {
	j.Done = true
	r, err := e.RunOf(ctx, WholeNum(j.About))
	if err != nil || r.State != "mapping" || r.StartedBy == nil {
		return nil
	}
	v, err := e.People(ctx, *r.StartedBy)
	if err != nil {
		return err
	}
	plan, err := e.ImportMapping(ctx, v, r.ID)
	if err == nil && plan.Problems == 0 {
		_, err = e.LoadImport(ctx, v, r.ID, true, false)
	}
	// What needs somebody waits for them, on its page.
	if TurnedDown(err) {
		return nil
	}
	return err
}

// TryImport tries a run with a mapping, which it keeps for the run and makes nothing for.
func (e *Engine) TryImport(ctx context.Context, v *Viewer, id int64, m Mapping) (*ImportRun, error) {
	r, err := e.mappable(ctx, v, id, &m)
	if err == nil {
		err = e.noneSince(ctx, r, &m)
	}
	if err != nil {
		return nil, err
	}
	if _, err := e.keepMapping(ctx, v, r, m, false); err != nil {
		return nil, err
	}
	return e.LoadImport(ctx, v, id, true, false)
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
	places  map[string]int64
	owner   *Field
	creator *Field
	last    map[string]int64

	unshared bool
	missing  string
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
	turn, seat int64
	waiting    bool
	empty      int
	done       bool
	changed    string
	mine       bool
	wants      map[string]any
	lacks      []string
	stays      map[string]any
	waitingFor []string
	people     map[*Field]int64
}

func (s *staged) place() int64 { return s.turn<<40 | s.id }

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
	l := &loader{e: e, r: r, c: c, stage: db, dry: r.DryRun, maps: map[string]*ObjectMap{}, last: map[string]int64{}, users: map[string]int64{}, waiting: map[string]int64{}, places: map[string]int64{},
		owner: c.ByName["record"].byName["owner_id"], creator: c.ByName["record"].byName["created_by"]}
	for i := range m.Objects {
		om := &m.Objects[i]
		l.maps[om.Source] = om
		if om.To != "" {
			l.order = append(l.order, om)
		}
	}
	if om := l.spreading(); om != nil && r.Summary.IsSpread {
		l.order = slices.DeleteFunc(l.order, func(x *ObjectMap) bool { return x == om })
		r.Manifest.Objects = append(slices.DeleteFunc(r.Manifest.Objects, func(so bundle.Object) bool { return so.Name == om.Source }), r.Summary.Spread...)
		for _, as := range l.spreadMaps(om) {
			l.maps[as.Source], l.order = as, append(l.order, as)
		}
	}
	for _, u := range r.Manifest.Users {
		l.users[u.ID] = 0
	}
	people, err := e.peopleThere(ctx, r, m)
	if err != nil {
		db.Close()
		return nil, err
	}
	for _, u := range people {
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
			if (f.Type == "lookup" || f.Type == "multi_lookup") && f.Lookup == b.Source && a != b {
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

// The load's phases, beside 1 the records, 2 the links between them, 3 files, 4 setup and then the check.
const (
	spreadPhase = 0
	linePhase   = 6
	textPhase   = 7
	listPhase   = 8
)

func (l *loader) line(ctx context.Context, j *Job) error {
	for _, om := range l.order {
		o := l.c.ByName[om.To]
		if o == nil {
			continue
		}
		if f := o.ranked(); f != nil {
			var last sql.NullString
			if err := l.e.db.QueryRowContext(ctx, fmt.Sprintf(`SELECT max(%s) FROM %s`, Ident(f.Column), Ident(f.Object.Table))).Scan(&last); err != nil {
				return err
			}
			j.Progress["last "+om.Source] = order.Place(last.String)
			if _, err := l.stage.ExecContext(ctx, `UPDATE import_row SET seat = n FROM (SELECT id AS at, row_number() OVER (ORDER BY json_extract(nullif(content, ''), '$.fields._rank') IS NULL, json_extract(nullif(content, ''), '$.fields._rank'), id) AS n
				FROM import_row WHERE source_object = ?1 AND content <> '') WHERE id = at AND EXISTS (SELECT 1 FROM import_row WHERE source_object = ?1 AND content LIKE '%"_rank"%')`, om.Source); err != nil {
				return err
			}
		}
		above := l.e.landings[om.To].Above
		if above == "" {
			continue
		}
		ids, over := map[string]int64{}, map[int64]string{}
		var held []string
		for _, fm := range om.Fields {
			if fm.To == above {
				held = append(held, fm.Source)
			}
		}
		if len(held) == 0 {
			continue
		}
		err := Each(ctx, l.stage, `SELECT id, source_id, coalesce(json_extract(nullif(content, ''), '$.refs.' || json_quote(?1)), json_extract(nullif(content, ''), '$.fields.' || json_quote(?1)), '') FROM import_row WHERE source_object = ?2 AND content <> ''
			UNION ALL SELECT r.id, a.also, '' FROM import_also a JOIN import_row r ON r.source_object = a.source_object AND r.source_id = a.source_id WHERE a.source_object = ?2`,
			[]any{held[0], om.Source}, func(rows *sql.Rows) error {
				var id int64
				var source, under string
				err := rows.Scan(&id, &source, &under)
				if ids[source] = id; under != "" {
					over[id] = under
				}
				return err
			})
		if err != nil {
			return err
		}
		tx, err := l.stage.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		for id := range over {
			turn := 0
			for at := id; over[at] != "" && turn < deepest; turn++ {
				at = ids[over[at]]
			}
			if _, err := tx.ExecContext(ctx, `UPDATE import_row SET turn = ? WHERE id = ?`, turn, id); err != nil {
				return err
			}
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

const deepest = 50

func (e *Engine) loadJob(ctx context.Context, j *Job) error {
	var id int64
	fmt.Sscan(j.About, &id)
	r, err := e.RunOf(ctx, id)
	if err != nil || r.State != "loading" && r.State != "checking" {
		j.Done = true
		return nil
	}
	if j.Progress["phase"] == spreadPhase {
		r.Summary.IsSpread = false
	}
	l, err := e.loader(ctx, r)
	if err != nil {
		j.Done, j.Stop = true, true
		return CmpErr(e.failImport(ctx, id, err), err)
	}
	defer l.stage.Close()
	for at, n := range j.Progress {
		if source, ok := strings.CutPrefix(at, "last "); ok {
			l.last[source] = n
		}
	}
	if !r.FlowsOn {
		ctx = context.WithValue(ctx, quiet{}, true)
	}
	until := time.Now().Add(importSlice)
	// Statistics taken before a load make a join that was cheap on a small file a scan of a large one.
	if j.Progress["slices"]++; j.Progress["slices"]%20 == 1 {
		if _, err := e.db.ExecContext(ctx, Learn); err != nil {
			return err
		}
	}
	switch j.Progress["phase"] {
	case spreadPhase:
		if j.Progress["after"] == 0 {
			if _, err := l.stage.ExecContext(ctx, `UPDATE import_row SET state = 'staged', note = '', record_id = NULL, is_waiting = 0, empty_lookups = 0, changed = '', wants = '', lacks = '[]', turn = 0 WHERE content <> ''`); err != nil {
				return err
			}
		}
		if om := l.spreading(); om != nil {
			after, done, err := l.spread(ctx, om, j.Progress["after"], until)
			if j.Progress["after"] = after; err != nil || !done {
				return err
			}
		}
		j.Progress["phase"] = linePhase
		return nil
	case linePhase:
		if err := l.line(ctx, j); err != nil {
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
						j.Progress["after"] = s.place()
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
				j.Progress["after"] = rows[0].place()
			}
			if time.Now().After(until) {
				done()
				j.Progress["object"] = o
				return nil
			}
			done()
			j.Progress["after"] = 0
		}
		j.Progress["phase"], j.Progress["object"] = textPhase, 0
		return nil
	case textPhase:
		for o := j.Progress["object"]; o < int64(len(l.order)); o++ {
			om := l.order[o]
			for !l.dry && l.files() != "" && om.To != "file" && time.Now().Before(until) {
				rows, err := l.rowsWhere(ctx, om.Source, j.Progress["after"], `state IN ('made', 'updated') AND (content LIKE '%](file:%' OR content LIKE '%](mention:record-%')`, 100)
				if err != nil {
					return err
				}
				if len(rows) == 0 {
					break
				}
				if err := l.filled(ctx, om, rows); err != nil {
					return err
				}
				j.Progress["after"] = rows[len(rows)-1].place()
			}
			if time.Now().After(until) {
				j.Progress["object"] = o
				return nil
			}
			j.Progress["after"] = 0
		}
		j.Progress["phase"] = 4
		return nil
	case 4:
		if !l.dry && len(r.Manifest.Setup) > 0 && r.Kind != "sample" {
			b, done, err := e.setups(r)
			if err != nil {
				return err
			}
			finished, err := l.setup(ctx, j, b, func() bool { return time.Now().After(until) })
			done()
			if err != nil || !finished {
				return err
			}
		}
		if !l.dry && e.undoneWhole {
			if err := l.takesOver(ctx); err != nil {
				return err
			}
		}
		if !l.dry {
			err := e.Write(ctx, importer(), func(w *Work) error {
				for _, do := range e.moved {
					if err := do(w, r); err != nil {
						return err
					}
				}
				return nil
			})
			if err = CmpErr(err, e.Load(ctx)); err != nil {
				return err
			}
			if err := e.eachSet(ctx, id, func(set int64, _ string, row map[string]any, _ string) error {
				was, err := json.Marshal(row)
				if err != nil {
					return err
				}
				_, err = e.db.ExecContext(ctx, `UPDATE import_set SET was = ? WHERE id = ?`, string(was), set)
				return err
			}); err != nil {
				return err
			}
		}
		j.Progress["phase"] = map[bool]int64{true: 5, false: listPhase}[l.dry]
		_, err := e.db.ExecContext(ctx, `UPDATE import_run SET state = 'checking' WHERE id = ?`, id)
		return err
	case listPhase:
		done, err := e.listAgain(ctx, j, r)
		if done && err == nil {
			j.Progress["phase"] = 5
		}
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
		if err := CmpErr(e.learnSoon(ctx), e.Queue(ctx, e.db, "import_tidy", fmt.Sprint(id), e.Now().AddDate(0, 0, 7))); err != nil {
			return err
		}
		var waiting int
		if err := e.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM source_owner WHERE user_id IS NULL AND team_id IS NULL) OR (`+placesKept+`)`).Scan(&waiting); err != nil || waiting == 0 {
			return err
		}
		return e.Queue(ctx, e.db, "import_owners", "", e.Now())
	}
	return nil
}

func (l *loader) rows(ctx context.Context, object string, after int64, waiting bool, most int) ([]staged, error) {
	return l.rowsWhere(ctx, object, after, map[bool]string{true: "is_waiting = 1", false: "state = 'staged'"}[waiting], most)
}

func (l *loader) rowsWhere(ctx context.Context, object string, after int64, where string, most int) ([]staged, error) {
	query := `SELECT id, source_id, content, record_id, state, note, turn, coalesce(seat, id), is_waiting, empty_lookups, changed, lacks, stays FROM import_row WHERE source_object = ? AND (turn, id) > (?, ?) AND ` + where + ` ORDER BY turn, id LIMIT ?`
	var out []staged
	err := Each(ctx, l.stage, query, []any{object, after >> 40, after & (1<<40 - 1), most}, func(rows *sql.Rows) error {
		s := staged{object: object}
		var record sql.NullInt64
		var lacks, stays string
		if err := rows.Scan(&s.id, &s.source, &s.content, &record, &s.state, &s.note, &s.turn, &s.seat, &s.waiting, &s.empty, &s.changed, &lacks, &stays); err != nil {
			return err
		}
		json.Unmarshal([]byte(lacks), &s.lacks)
		json.Unmarshal([]byte(stays), &s.stays)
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
		lacks, _ := json.Marshal(append([]string{}, s.lacks...))
		wants, stays := "", ""
		if s.state == "refused" && len(s.wants) > 0 {
			raw, _ := json.Marshal(s.wants)
			wants = string(raw)
		}
		if len(s.stays) > 0 {
			raw, _ := json.Marshal(s.stays)
			stays = string(raw)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE import_row SET state = ?, note = ?, record_id = ?, is_waiting = ?, empty_lookups = ?, changed = ?, wants = ?, lacks = ?, stays = ? WHERE id = ?`,
			s.state, s.note, record, s.waiting, s.empty, s.changed, wants, string(lacks), stays, s.id); err != nil {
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
			if l.dry && s.state == "refused" {
				// What hangs on it, in this very slice, must not find it still to come.
				if _, err := l.stage.ExecContext(ctx, `UPDATE import_row SET state = 'refused' WHERE id = ?`, s.id); err != nil {
					return err
				}
			}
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
		l.waiting, l.places = map[string]int64{}, map[string]int64{}
	}
	return l.keep(ctx, rows)
}

func (l *loader) made(ctx context.Context, q Queryer, record int64) (mine bool, err error) {
	err = q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM external_ref WHERE record_id = ? AND import_run_id = ?)`, record, l.r.ID).Scan(&mine)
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
		s.state, s.note = "refused", i18n.T("import.in_bin", "It was deleted here, and waits in the Recycle Bin. Restore it there to have it back.").String()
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
	if team, said, err := l.team(w, s.line); err != nil {
		return err
	} else if o.Kind == "record" && (team != 0 || found && said) {
		values["owner_team_id"] = NullID(team)
	}
	owner, pending, err := l.who(w.Ctx, w.Tx, cmp.Or(s.line.Owner, ownerValue(om, s)))
	if err != nil {
		return err
	}
	created, createdPending, err := l.who(w.Ctx, w.Tx, s.line.CreatedBy)
	if err != nil {
		return err
	}
	if owner != 0 && o.Kind == "record" || found && s.line.Unowned {
		values["owner_id"] = NullID(owner)
	}
	delete(values, "_owner")
	set, wrong := l.sets(om, values)
	problems = append(problems, wrong...)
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
		twin, twinObject, twinName, same, err := l.twin(w, o, om, s, both(values, set))
		if err != nil {
			return err
		}
		if twin != 0 {
			if mine, err = l.made(w.Ctx, w.Tx, twin); err != nil {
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
		case twin != 0 && twinObject == om.To && (landing.Twin != nil || o.name.Unique || landing.Within != ""):
			record, state, matched = twin, "merged", true
			note = fmt.Sprintf(cmp.Or(landing.Same, "One with %s, already here."), twinName)
			if mine {
				note = twice + cmp.Or(landing.Again, ".")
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
	write := func(w *Work) error {
		switch {
		case record == 0:
			if _, has := values["owner_id"]; !has && o.Kind == "record" {
				if l.e.unowned {
					values["owner_id"] = nil
				} else if pending == 0 && l.r.StartedBy != nil {
					values["owner_id"] = *l.r.StartedBy
				}
			}
			if f := o.ranked(); f != nil && landing.Set != nil {
				set[f.Name] = order.At(l.last[om.Source], s.seat)
			}
			if landing.Apart {
				if err := w.apart(o, values); err != nil {
					return err
				}
			}
			id, err := setting(w, landing, set, func() (int64, error) { return w.Create(o.Name, values) })
			if err != nil {
				return err
			}
			record, state = id, "made"
		case mine:
			if _, err := l.change(w, o, s, record, values, "join", nil); err != nil {
				return err
			}
		case found && (!here || own && base != nil && om.Fill != "replace"):
			how := map[bool]string{true: "since", false: "all"}[base != nil]
			if changed, err = setting(w, landing, set, func() (map[string][2]any, error) { return l.change(w, o, s, record, values, how, base) }); err != nil {
				return err
			}
			if state == "" {
				state = map[bool]string{true: "updated", false: "unchanged"}[len(changed) > 0]
			}
		default:
			if changed, err = l.change(w, o, s, record, values, cmp.Or(om.Fill, "fill"), nil); err != nil {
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
			if err := l.followed(w, record, s.line); err != nil {
				return err
			}
			if err := l.waits(w, record, s.people); err != nil {
				return err
			}
			s.waiting = s.waiting || !l.dry && len(s.line.History) > 0
			if createdPending != 0 && l.creator != nil {
				if err := w.Exec(`INSERT OR REPLACE INTO pending_user (record_id, field_id, source_owner_id) VALUES (?, ?, ?)`, record, l.creator.ID, createdPending); err != nil {
					return err
				}
			}
		} else if s.waiting = s.waiting || !l.dry && state == "updated" && len(s.line.History) > 0; len(changed) > 0 && s.line.UpdatedAt != "" {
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
	}
	at, was := record, state
	err = w.within(w.Ctx, w.V, write)
	var refusal *Error
	if errors.As(err, &refusal) && landing.Loose && s.loosened(o, values, refusal) {
		record, state, changed = at, was, nil
		err = w.within(w.Ctx, w.V, write)
	}
	if refusal = nil; errors.As(err, &refusal) {
		for _, f := range refusal.Fields {
			if !l.dry || !slices.Contains(s.waitingFor, f.Field) {
				s.want(f.Field, rawOf(om, s, f.Field))
			}
		}
		if l.dry {
			if kept := l.dryProblems(om, s, refusal); kept == "" {
				s.state, s.note, s.record, s.wants = cmp.Or(state, "made"), note, record, nil
				l.tried(w.Ctx, om, s)
				return nil
			} else {
				s.state, s.note = "refused", strings.Join(append(s.lacks, kept), " ")
				return nil
			}
		}
		s.state, s.note = "refused", strings.Join(append(s.lacks, strings.ReplaceAll(refusal.Error(), "\n", " ")), " ")
		return nil
	} else if err != nil {
		return err
	}
	s.state, s.note, s.record, s.changed = state, note, record, changedJSON(changed)
	l.tried(w.Ctx, om, s)
	return nil
}

func (w *Work) apart(o *Object, values map[string]any) error {
	name := Str(values[o.name.Name])
	for n := 2; ; n++ {
		err := w.Tx.QueryRowContext(w.Ctx, `SELECT 1 FROM record WHERE object_id = ? AND name = ? COLLATE NOCASE`, o.ID, values[o.name.Name]).Scan(new(int))
		if err != nil {
			return Ignore(err, sql.ErrNoRows)
		}
		values[o.name.Name] = fmt.Sprintf("%s (%d)", name, n)
	}
}

func apartFrom(name, like string) bool {
	var n int
	_, err := fmt.Sscanf(strings.TrimPrefix(name, like), " (%d)", &n)
	return err == nil && strings.HasPrefix(name, like)
}

func (l *loader) sets(om *ObjectMap, values map[string]any) (map[string]any, []string) {
	set, o := map[string]any{}, l.c.ByName[om.To]
	var problems []string
	for _, name := range l.e.landings[om.To].Sets {
		raw, given := values[name]
		if !given {
			continue
		}
		v, err := l.c.Value(o.byName[name], raw, true)
		if err != nil {
			problems = append(problems, err.Error())
		}
		set[name] = v
		delete(values, name)
	}
	return set, problems
}

func both(a, b map[string]any) map[string]any {
	out := maps.Clone(a)
	maps.Copy(out, b)
	return out
}

func setting[T any](w *Work, landing Landing, set map[string]any, do func() (T, error)) (T, error) {
	if len(set) > 0 {
		was := w.Ctx
		w.Ctx = landing.Set(was, set)
		defer func() { w.Ctx = was }()
	}
	return do()
}

func (l *loader) change(w *Work, o *Object, s *staged, record int64, values map[string]any, how string, base map[string]string) (map[string][2]any, error) {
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
		switch asGiven, known := base[textOf+name]; {
		case how == "since" && known && asGiven == sumOf(v):
			delete(values, name)
		case how == "since":
			// What was changed here since stays, blanked too. A field that never came is blank by itself.
			if came, known := base[name]; known && came != sumOf(before[name]) || !known && !blankValue(before[name]) {
				if !Same(v, before[name]) && fmt.Sprint(v) != fmt.Sprint(before[name]) {
					if s.stays == nil {
						s.stays = map[string]any{}
					}
					s.stays[name] = v
				}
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

// textOf is before a field's name for the text it was given, which isn't the one it holds: its pictures and people were found.
const textOf = "~"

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
		for name, v := range written {
			if out[name] = sumOf(row[name]); o.byName[name] != nil && o.byName[name].Type == "rich_text" {
				out[textOf+name] = sumOf(v)
			}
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
		if slices.Contains(s.waitingFor, f.Field) || len(s.waitingFor) > 0 && workedOut(l.c.ByName[om.To], f.Field) {
			continue
		}
		kept = append(kept, f.Text)
	}
	if len(refusal.Fields) == 0 {
		kept = append(kept, refusal.Text)
	}
	return strings.Join(kept, " ")
}

func workedOut(o *Object, field string) bool {
	return o.byName[field] != nil && o.byName[field].ReadOnly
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
	s.waitingFor, s.waiting, s.empty, s.wants, s.people = nil, false, 0, nil, map[*Field]int64{}
	loose := l.e.landings[om.To].Loose
	if !strict {
		s.lacks = nil
		for _, said := range texts(s.line.Fields[Unread]) {
			s.lacks = append(s.lacks, said)
		}
	}
	set, _ := s.line.Fields[putRight].(map[string]any)
	for _, fm := range om.Fields {
		f := target(l.c, om.To, fm.To)
		if _, given := set[fm.To]; fm.To == "" || fm.Make || f == nil || f.Name == "owner_id" || given {
			continue
		}
		var sf bundle.Field
		for _, x := range so.Fields {
			if x.Name == fm.Source {
				sf = x
			}
		}
		if strings.HasPrefix(sf.Lookup, setupAt) {
			continue
		}
		raw, ok := s.line.Fields[fm.Source]
		ref, isRef := s.line.Refs[fm.Source]
		if f.Type == "lookup" && f.Lookup != "*" {
			text := cmp.Or(ref, TextOf(raw))
			if !ok && !isRef && (l.r.Kind != "spreadsheet" || om.Spread) {
				continue
			}
			if text == "" {
				values[f.Name] = nil
				continue
			}
			if f.Target != nil && f.Target.Name == "user" {
				if strict {
					continue
				}
				user, waits, err := l.who(ctx, q, text)
				if err != nil {
					return nil, nil, err
				}
				if values[f.Name] = NullID(user); waits != 0 && f.Required {
					problems = append(problems, i18n.T("import.lack", "{field}: {name} isn't here.", "field", f.Label, "name", l.person(text)).String())
				} else if waits != 0 {
					s.people[f] = waits
				}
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
			case slices.Contains(l.e.landings[om.To].Must, f.Name):
				problems = append(problems, fmt.Sprint(i18n.T("import.must", "{field}: {name} isn't here, and without it more people would see it.", "field", f.Label, "name", text)))
			default:
				if s.empty++; loose {
					s.lack(f.Label, l.called(ctx, sf.Lookup, text))
				}
			}
			continue
		}
		if f.Type == "lookup" {
			continue
		}
		if !ok && !isRef && om.Spread {
			continue
		}
		if f.Of != nil {
			ids, gone, coming, err := l.pointMany(ctx, q, sf, f, cmp.Or(ref, TextOf(raw)), strict)
			if err != nil {
				return nil, nil, err
			}
			if values[f.Name] = ids; coming {
				s.waiting, s.waitingFor = true, append(s.waitingFor, f.Name)
			}
			for _, name := range gone {
				if s.empty++; loose {
					s.lack(f.Label, name)
				}
			}
			continue
		}
		if text := TextOf(raw); l.dry && !l.here(f, &fm, text) {
			continue
		} else if f.Type == "rich_text" {
			raw = l.prose(ctx, q, text, false)
		}
		v, err := l.c.shape(f, &fm, raw)
		if err != nil && loose && !f.Required && f.Type != "stage" {
			s.lacks = append(s.lacks, err.Error())
			continue
		}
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

func (l *loader) here(f *Field, fm *FieldMap, text string) bool {
	switch {
	case text == "":
	case f.Type == "stage":
		return l.c.stageNamed(f.Object.Name, cmp.Or(fm.Values[text], text)) != nil
	case (f.Type == "picklist" || f.Type == "multi_picklist") && len(f.Values) > 0:
		for _, one := range splitAll([]string{text}) {
			if _, ok := f.PickValue(cmp.Or(fm.Values[one], one), false); !ok {
				return false
			}
		}
	}
	return true
}

// loosened takes out of a row's values those the write refused, where the record can be without them.
func (s *staged) loosened(o *Object, values map[string]any, refusal *Error) bool {
	for _, r := range refusal.Fields {
		f := o.byName[r.Field]
		if _, given := values[r.Field]; !given || f == nil || f.Required || f.ReadOnly || f.Type == "stage" || f.Target != nil || f.Of != nil {
			return false
		}
	}
	for _, r := range refusal.Fields {
		delete(values, r.Field)
		s.lacks = append(s.lacks, r.Text)
	}
	return len(refusal.Fields) > 0
}

// Unread is the field in which a line says what of it couldn’t be read or kept, a sentence each.
const Unread = "_unread"

func (s *staged) lack(field, value string) {
	if said := i18n.T("import.lack", "{field}: {name} isn't here.", "field", field, "name", value).String(); !slices.Contains(s.lacks, said) {
		s.lacks = append(s.lacks, said)
	}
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
				if p.Object == o.Name && strings.EqualFold(st.Key, name) && slices.ContainsFunc(p.Needs(st), func(n Need) bool { return n.Field == field }) {
					return true
				}
			}
		}
	}
	return false
}

// called is what a row goes by, where its file has several ids for it.
func (l *loader) called(ctx context.Context, object, id string) string {
	if name, ok := l.teamThere(id); ok && object == "team" {
		return name
	}
	l.stage.QueryRowContext(ctx, `SELECT source_id FROM import_also WHERE source_object = ? AND also = ?`, object, id).Scan(&id)
	return id
}

func (l *loader) point(ctx context.Context, q Queryer, sf bundle.Field, f *Field, text string, strict bool) (int64, bool, error) {
	object, id := sf.Lookup, text
	if before, after, ok := strings.Cut(text, ":"); ok && l.maps[before] != nil {
		object, id = before, after
	}
	if object != "" && object != "*" && object != "team" {
		var record int64
		err := q.QueryRowContext(ctx, `SELECT x.record_id FROM external_ref x WHERE x.ref = ? AND (SELECT deleted_at FROM record WHERE id = x.record_id) IS NULL`, l.key(object, id)).Scan(&record)
		if err == nil {
			return record, false, nil
		} else if err != sql.ErrNoRows {
			return 0, false, err
		}
		om := l.maps[object]
		if om == nil || om.To == "" && !om.Make {
			record, err = l.written(ctx, q, f, om, id)
			return record, false, err
		}
		if known := l.called(ctx, object, id); known != id {
			return l.point(ctx, q, bundle.Field{Lookup: object}, f, known, strict)
		}
		var state string
		err = l.stage.QueryRowContext(ctx, `SELECT state, coalesce(record_id, 0) FROM import_row WHERE source_object = ? AND source_id = ?`, object, id).Scan(&state, &record)
		if err == sql.ErrNoRows {
			record, err = l.written(ctx, q, f, om, id)
			return record, false, err
		}
		came := slices.Contains([]string{"made", "updated", "unchanged", "merged"}, state)
		if l.dry && came && record != 0 {
			return record, false, nil
		}
		return 0, err == nil && (came || om.Make || !strict && state == "staged"), Ignore(err, sql.ErrNoRows)
	}
	if f.Target == nil {
		return 0, false, nil
	}
	if f.Target.Name == "team" {
		name, ok := l.teamThere(text)
		if !ok {
			name = text
		}
		var team int64
		err := q.QueryRowContext(ctx, `SELECT id FROM _group WHERE gone_at IS NULL AND name = ? COLLATE NOCASE ORDER BY id LIMIT 1`, name).Scan(&team)
		if err == sql.ErrNoRows && ok && l.e.keepsPlaces {
			team, err = l.placeFor(ctx, q, "_group", text)
		}
		return team, false, Ignore(err, sql.ErrNoRows)
	}
	var kinds []int64
	for _, x := range l.c.family(f.Target) {
		kinds = append(kinds, x.ID)
	}
	var record int64
	err := q.QueryRowContext(ctx, fmt.Sprintf(`SELECT id FROM record WHERE object_id IN (%s) AND name = ? AND deleted_at IS NULL ORDER BY id LIMIT 1`, Ints(kinds)), text).Scan(&record)
	return record, false, Ignore(err, sql.ErrNoRows)
}

// written is one here that the move doesn't have, by how people write it: a bundle's ids are its own and never that.
func (l *loader) written(ctx context.Context, q Queryer, f *Field, om *ObjectMap, text string) (id int64, err error) {
	object := ""
	if om != nil {
		object = om.To
	} else if to := cmp.Or(f.Target, f.Of); to != nil {
		object = to.Name
	}
	if known := l.e.landings[object].Known; known != nil && !l.r.bundled() {
		id, err = known(ctx, q, text)
	}
	return id, Ignore(err, sql.ErrNoRows)
}

// pointMany finds what several ids stand for here, and names those that stand for nobody and nothing.
func (l *loader) pointMany(ctx context.Context, q Queryer, sf bundle.Field, f *Field, text string, strict bool) (many any, gone []string, waits bool, err error) {
	var ids []int64
	for _, one := range splitAll([]string{text}) {
		var id int64
		var coming bool
		name := one
		switch f.Of.Name {
		case "user":
			if id = l.users[one]; id != 0 {
				break
			}
			if name = l.person(one); name != one {
				if l.e.keepsPlaces {
					id, err = l.placeFor(ctx, q, "_user", one)
				}
				break
			}
			err = Ignore(q.QueryRowContext(ctx, `SELECT id FROM _user WHERE gone_at IS NULL AND (lower(email) = lower(?1) OR name = ?1 COLLATE NOCASE) ORDER BY id LIMIT 1`, one).Scan(&id), sql.ErrNoRows)
		case "team":
			there, ok := l.teamThere(one)
			if ok {
				name = there
			}
			err = q.QueryRowContext(ctx, `SELECT id FROM _group WHERE gone_at IS NULL AND name = ? COLLATE NOCASE ORDER BY id LIMIT 1`, name).Scan(&id)
			if err == sql.ErrNoRows && ok && l.e.keepsPlaces {
				id, err = l.placeFor(ctx, q, "_group", one)
			}
			err = Ignore(err, sql.ErrNoRows)
		default:
			id, coming, err = l.point(ctx, q, sf, &Field{Target: f.Of}, one, strict)
		}
		if err != nil {
			return nil, nil, false, err
		}
		if waits = waits || coming; id != 0 {
			ids = append(ids, id)
		} else if !coming {
			gone = append(gone, name)
		}
	}
	many, err = l.c.parseMany(f, ids, true)
	return many, gone, waits, err
}

func (l *loader) who(ctx context.Context, q Queryer, ref string) (user, waits int64, err error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return 0, 0, nil
	}
	if to, ok := l.users[ref]; ok && to != 0 {
		return to, 0, nil
	}
	if id, ok := l.waiting[ref]; ok {
		return 0, id, nil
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
		if q.QueryRowContext(ctx, `SELECT id FROM _user WHERE gone_at IS NULL AND (lower(email) = lower(?) OR name = ? COLLATE NOCASE) ORDER BY id LIMIT 1`, ref, ref).Scan(&id) == nil {
			l.users[ref] = id
			return id, 0, nil
		}
	}
	var id int64
	if l.e.keepsPlaces {
		id, err = l.placeFor(ctx, q, "_user", ref)
		return id, 0, err
	}
	if err = q.QueryRowContext(ctx, `INSERT INTO source_owner (source, source_id, name, email) VALUES (?, ?, ?, ?)
		ON CONFLICT (source, source_id) DO UPDATE SET name = excluded.name, email = excluded.email RETURNING id`, l.r.Source, ref, name, email).Scan(&id); err != nil {
		return 0, 0, err
	}
	l.waiting[ref] = id
	return 0, id, nil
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
	switch landing := l.e.landings[om.To]; {
	case landing.Twin != nil:
		id, kind, name, err = landing.Twin(w, o, values, sheet)
	case o.name != nil && o.name.Column != "" && (o.name.Unique || landing.Within != ""):
		where, args := "", []any{o.ID, values[o.name.Name]}
		if in := landing.Within; in != "" {
			if where = fmt.Sprintf(" AND id IN (SELECT id FROM %s WHERE %s = ?)", Ident(o.Table), Ident(o.byName[in].Column)); values[in] == nil {
				return 0, "", "", false, nil
			}
			args = append(args, values[in])
		}
		err = w.Tx.QueryRowContext(w.Ctx, `SELECT id, object_id, name FROM record WHERE object_id = ? AND name = ? AND deleted_at IS NULL`+where+` ORDER BY id LIMIT 1`, args...).Scan(&id, &kind, &name)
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
			values, _, err := l.values(w.Ctx, w.Tx, om, s, true)
			if err != nil {
				return err
			}
			fill := map[string]any{}
			for name, v := range values {
				if f := target(l.c, om.To, name); f != nil && (f.Type == "lookup" || f.Of != nil) && v != nil && !slices.Contains(l.e.landings[om.To].Sets, name) {
					fill[name] = v
				}
			}
			s.waiting, s.waitingFor, s.done = false, nil, true
			if len(fill) == 0 || s.record == 0 {
				if err := l.lived(w, om, s, 0); err != nil {
					return err
				}
				continue
			}
			var written int64
			if err := w.Tx.QueryRowContext(w.Ctx, `SELECT coalesce(max(id), 0) FROM field_history`).Scan(&written); err != nil {
				return err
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
				changed, err := l.change(w, o, s, s.record, fill, how, base)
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
					return l.lived(w, om, s, written)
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
				if err := l.keepChange(w, s.record, key, had, hash, changed); err != nil {
					return err
				}
				return l.lived(w, om, s, written)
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
			if err := l.e.Write(ctx, importer(), func(w *Work) error {
				for i := range rows {
					s := &rows[i]
					empty := s.empty
					if _, _, err := l.values(w.Ctx, w.Tx, om, s, true); err != nil {
						return err
					}
					s.empty += empty
					s.waiting, s.done = false, true
					after = s.place()
				}
				return errDry
			}); err != errDry {
				return err
			}
			l.waiting, l.places = map[string]int64{}, map[string]int64{}
			if err := l.keep(ctx, rows); err != nil {
				return err
			}
		}
	}
	return nil
}

func (l *loader) item(w *Work, om *ObjectMap, s *staged, key string) error {
	var seen int64
	var edited sql.NullString
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT id, updated_at FROM item WHERE ref_key = ? AND ref = ?`, RefKey(key), key).Scan(&seen, &edited); err == nil {
		// Words edited on both sides are those edited last.
		if s.state, s.record = "unchanged", seen; l.r.Since == nil || Str(Moment(s.line.UpdatedAt)) <= edited.String {
			return nil
		}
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
	if at, _ := Moment(s.line.CreatedAt).(string); seen == 0 && l.r.Since != nil && at != "" && at < *l.r.Since {
		if mine, err := l.made(w.Ctx, w.Tx, on[0]); err != nil {
			return err
		} else if !mine {
			s.state, s.note = "skipped", i18n.T("import.unsaid", "It was deleted here.").String()
			return nil
		}
	}
	audience, refused, err := l.keptTo(w, TextOf(s.line.Fields["_audience"]))
	if err != nil {
		return err
	} else if refused != "" {
		s.state, s.note = "refused", refused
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
		if whole, err = w.Reads(Prose(l.prose(w.Ctx, w.Tx, body, false))); err != nil {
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
	if seen != 0 {
		return l.reworded(w, s, key, on[0], body, whole.Doc)
	}
	thread, answers, err := l.thread(w, om.Source, TextOf(s.line.Fields["_answers"]), on[0], audience)
	if err != nil {
		return err
	}
	author, waits, err := l.who(w.Ctx, w.Tx, cmp.Or(s.line.CreatedBy, s.line.Owner))
	if err != nil {
		return err
	}
	err = w.within(w.Ctx, w.V, func(w *Work) error {
		a := &Brought{Kind: Str(values["kind"]), At: at, Values: values, On: on, Conversation: thread}
		if t := w.e.talk; t.Joining != nil && thread == 0 {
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
			res, err := w.Tx.ExecContext(w.Ctx, `INSERT INTO conversation (kind, subject, audience, item_count, last_item_at, created_at) VALUES (?, ?, ?, 1, ?, ?)`, a.Kind, Str(values["subject"]), audience, at, w.Now)
			if err != nil {
				return err
			}
			a.Conversation, _ = res.LastInsertId()
		}
		columns, marks, args := []string{"conversation_id", "answers_id", "kind", "direction", "is_public", "occurred_at", "duration_seconds", "outcome", "ref", "ref_key", "created_by", "source_owner_id", "created_through", "created_at", "updated_at", "body", "doc"},
			"?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'import', ?, ?, ?, ?", []any{a.Conversation, NullID(answers), a.Kind, a.Direction, a.Public, at, values["duration_seconds"], Nullable(Str(values["outcome"])), key, RefKey(key), NullID(author), NullID(waits),
				cmp.Or(Str(Moment(s.line.CreatedAt)), w.Now), Moment(s.line.UpdatedAt), body, whole.Doc}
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
		if err := w.Exec(`INSERT INTO item_search (rowid, body) VALUES (?, ?)`, a.Item, strings.TrimSpace(Str(values["subject"])+" "+sought(body, whole.Node))); err != nil {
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

// thread is the conversation of the note a line answers, where that came first, on the same record. One that says it is kept to
// others than that is stays by itself, and so does one that answers what isn't here.
func (l *loader) thread(w *Work, object, answers string, on int64, audience any) (thread, first int64, err error) {
	if answers == "" {
		return 0, 0, nil
	}
	key := l.key(object, answers)
	err = w.Tx.QueryRowContext(w.Ctx, `SELECT c.id, coalesce(i.answers_id, i.id) FROM item i JOIN conversation c ON c.id = i.conversation_id JOIN conversation_link l ON l.conversation_id = c.id AND l.record_id = ?
		WHERE i.ref_key = ? AND i.ref = ? AND c.kind = 'note' AND (?4 IS NULL OR c.audience IS ?4)`, on, RefKey(key), key, audience).Scan(&thread, &first)
	return thread, first, Ignore(err, sql.ErrNoRows)
}

// reworded gives a note that came before the words it has there now, and keeps those it had for an undo.
func (l *loader) reworded(w *Work, s *staged, key string, on int64, body string, doc any) error {
	was, err := Table(w.Ctx, w.Tx, `SELECT id AS _item, body, doc, updated_at FROM item WHERE id = ?`, s.record)
	if err != nil {
		return err
	}
	at := Moment(s.line.UpdatedAt)
	before, _ := json.Marshal(was[0])
	after, _ := json.Marshal(map[string]any{"updated_at": at})
	if err := w.Exec(`INSERT INTO import_changed (import_run_id, record_id, ref, had_ref, was, now) VALUES (?, ?, ?, 1, ?, ?) ON CONFLICT (import_run_id, ref) DO UPDATE SET now = excluded.now`,
		l.r.ID, on, key, string(before), string(after)); err != nil {
		return err
	}
	if err := w.Exec(`UPDATE item SET body = ?, doc = ?, updated_at = ? WHERE id = ?`, body, doc, at, s.record); err != nil {
		return err
	}
	s.state = "updated"
	return w.found(s.record)
}

// onlyLinked marks a file that stays where it is, by its address.
const onlyLinked = "_link"

func (l *loader) file(ctx context.Context, om *ObjectMap, b filer, s *staged) error {
	so := SourceObject(&l.r.Manifest, om.Source)
	var on, item int64
	name := path.Base(cmp.Or(s.line.File, s.line.Address))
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
				if object, id, ok := strings.Cut(text, ":"); ok && l.maps[object] != nil && l.maps[object].To == "activity" {
					var err error
					if on, item, err = l.saidOn(ctx, object, id); err != nil {
						return err
					}
					continue
				}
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
	there := cmp.Or(l.e.VendorName(l.r.Kind), "the system it came from")
	if s.line.Fields[onlyLinked] == true && on != 0 {
		if s.state = "skipped"; l.dry {
			return nil
		}
		return l.lost(ctx, on, name, s, Refusing(400, i18n.T("import.file_link", "It stays in {system}, and here is a link to it.", "system", there)))
	}
	why := TextOf(s.line.Fields["_missing"])
	if why != "" && on != 0 && l.e.landings["file"].Lost != nil {
		said := i18n.T("import.file_kept", "{name}: {system} didn’t give it. It is a link to {system} here.", "name", name, "system", there)
		switch why {
		case "large":
			said = i18n.T("import.file_linked", "{name} is over {n, number} MB, the most a move brings. It is a link to {system} here.", "name", name, "n", l.e.mostFile()>>20, "system", there)
		case "gone":
			said = i18n.T("import.file_gone", "{name}: {system} no longer has it, as it was removed there.", "name", name, "system", there)
		case "refused":
			said = i18n.T("import.file_barred", "{name}: {system} doesn’t let the key this came by read it. It is a link to {system} here.", "name", name, "system", there)
		}
		s.state, s.note, s.lacks = "skipped", said.String(), []string{said.String()}
		if l.dry || why == "gone" {
			return nil
		}
		return l.lost(ctx, on, name, s, Refusing(400, said))
	}
	if s.line.File == "" && s.line.Address != "" {
		b = nil
	} else if b == nil || s.line.File == "" {
		switch why {
		case "large":
			s.note = i18n.T("import.file_large", "It is over {n, number} MB, the most a move brings, so it {dry, select, true {won’t come} other {didn’t come}}. It is still in {system}.", "n", l.e.mostFile()>>20, "dry", fmt.Sprint(l.dry), "system", there).String()
		case "gone":
			s.note = fmt.Sprintf("%s no longer has it: it was removed there.", there)
		case "kept":
			s.note = i18n.T("import.file_ungiven", "{system} didn’t give it.", "system", there).String()
		case "refused":
			s.note = i18n.T("import.file_unread", "{system} doesn’t let the key this came by read it.", "system", there).String()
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
	if b == nil && l.dry {
		s.state = "made"
		return nil
	}
	var body io.ReadCloser
	var size int64
	var err error
	if b == nil {
		if body, err = l.e.fetched(ctx, s.line.Address); err != nil {
			return l.lost(ctx, on, name, s, err)
		}
	} else if body, size, err = b.File(s.line.File); err != nil {
		s.state, s.note = "refused", fmt.Sprintf("The bundle has no %s.", s.line.File)
		return nil
	}
	defer body.Close()
	if most := l.e.mostFile(); size > most {
		s.state, s.note = "refused", i18n.T("import.file_over", "{name} is over {n} MB, the most {app} keeps.", "name", name, "n", most>>20).String()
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
	got, part, err := l.e.StageFile(ctx, name, body)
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
	author, waits, err := l.who(ctx, l.e.db, s.line.CreatedBy)
	if err != nil {
		return err
	}
	got.Record, got.At = on, cmp.Or(Str(Moment(s.line.CreatedAt)), got.At)
	Filing.Lock()
	defer Filing.Unlock()
	if err := l.e.KeepFile(got, part); err != nil {
		return err
	}
	var picture *Picture
	if raw, _ := json.Marshal(s.line.Fields["_picture"]); json.Unmarshal(raw, &picture) != nil {
		picture = nil
	}
	err = l.e.Write(ctx, importer(), func(w *Work) error {
		if err := w.File(got, item); err != nil {
			return err
		}
		if err := w.pictured(got, picture); err != nil && !TurnedDown(err) {
			return err
		}
		o, err := w.Kind(on)
		if err != nil {
			return err
		}
		w.Events = append(w.Events, Event{Object: o.Name, ID: on})
		if err := w.Exec(`UPDATE file SET created_by = ?, source_owner_id = ?, created_at = ? WHERE id = ?`, NullID(author), NullID(waits), got.At, got.ID); err != nil {
			return err
		}
		return w.Exec(`INSERT INTO import_made (import_run_id, file_id) VALUES (?, ?)`, l.r.ID, got.ID)
	})
	if err != nil {
		return err
	}
	s.state, s.record = "made", got.ID
	return nil
}

func (l *loader) saidOn(ctx context.Context, object, id string) (record, item int64, err error) {
	if l.dry {
		err = l.stage.QueryRowContext(ctx, `SELECT -1 FROM import_row WHERE source_object = ? AND source_id = ? AND state = 'made'`, object, id).Scan(&record)
		return record, 0, Ignore(err, sql.ErrNoRows)
	}
	err = l.stage.QueryRowContext(ctx, `SELECT record_id FROM import_row WHERE source_object = ? AND source_id = ? AND record_id IS NOT NULL`, object, id).Scan(&item)
	if err == nil {
		err = l.e.db.QueryRowContext(ctx, `SELECT l.record_id FROM item i JOIN conversation_link l ON l.conversation_id = i.conversation_id WHERE i.id = ? AND l.reason = 'source' LIMIT 1`, item).Scan(&record)
	}
	return record, item, Ignore(err, sql.ErrNoRows)
}

func (l *loader) lost(ctx context.Context, record int64, name string, s *staged, why error) error {
	var refusal *Error
	if !errors.As(why, &refusal) {
		return why
	}
	s.state, s.note = "refused", refusal.Text
	lost := l.e.landings["file"].Lost
	if lost == nil {
		return nil
	}
	return l.e.Write(ctx, importer(), func(w *Work) error {
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT 1 FROM external_ref WHERE ref = ?`, l.key(s.object, s.source)).Scan(new(int)); err != sql.ErrNoRows {
			s.state = "skipped"
			return err
		}
		stood, err := lost(w, record, name, s.line.Address)
		if err != nil || stood == 0 {
			return err
		}
		s.state = "skipped"
		return w.Exec(`INSERT INTO external_ref (ref, record_id, import_run_id, seen_at) VALUES (?, ?, ?, ?) ON CONFLICT (ref) DO NOTHING`, l.key(s.object, s.source), stood, l.r.ID, w.Now)
	})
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

// team is the team here that a line names, and whether it says anything of one.
func (l *loader) team(w *Work, line bundle.Line) (id int64, said bool, err error) {
	raw, said := line.Fields["_team"]
	name, ok := l.teamThere(TextOf(raw))
	if !ok {
		return 0, said, nil
	}
	err = w.Tx.QueryRowContext(w.Ctx, `SELECT id FROM _group WHERE name = ? COLLATE NOCASE ORDER BY gone_at IS NOT NULL`, name).Scan(&id)
	if err == sql.ErrNoRows && l.e.keepsPlaces {
		id, err = l.placeFor(w.Ctx, w.Tx, "_group", TextOf(raw))
	}
	return id, said, Ignore(err, sql.ErrNoRows)
}

// person is what someone there is called.
func (l *loader) person(ref string) string {
	for _, u := range l.r.Manifest.Users {
		if u.ID == ref && !u.Team {
			return cmp.Or(u.Name, u.Email, ref)
		}
	}
	return ref
}

func (l *loader) teamThere(ref string) (string, bool) {
	if ref != "" {
		for _, u := range l.r.Manifest.Users {
			if u.ID == ref && u.Team {
				return u.Name, true
			}
		}
	}
	return "", false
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
		x, err := strconv.ParseFloat(strings.TrimSuffix(plainNumber(text), "%"), 64)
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
		n := plainNumber(text)
		if _, err := strconv.ParseFloat(n, 64); err != nil {
			return nil, bad("a number")
		}
		return n, nil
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
	}
	return text, nil
}

var commaPoint = regexp.MustCompile(`^([-+]?\d+),(\d{1,2})(%?)$`)

// plainNumber is a number without what sets off its thousands. A comma with one or two digits after it is a decimal point.
func plainNumber(text string) string {
	text = strings.ReplaceAll(strings.TrimSpace(text), " ", "")
	if commaPoint.MatchString(text) {
		return commaPoint.ReplaceAllString(text, "$1.$2$3")
	}
	return strings.ReplaceAll(text, ",", "")
}

func Cut(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

func Clip(s string) string { return ClipTo(s, 40) }

func ClipTo(s string, most int) string {
	if utf8.RuneCountInString(s) > most {
		return string([]rune(s)[:most]) + "…"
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
