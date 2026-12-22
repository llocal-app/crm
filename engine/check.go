package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/bundle"
)

// Check is what a load is held to: how many of each object came across against what the
// source said it had, a sample of records compared field by field, the open pipeline stage by
// stage and every money field's total on both sides, the lookups left empty, and why each
// refused row was refused. Its line says it at a glance.
type Check struct {
	Line  string `json:"line"`
	Trial bool   `json:"is_trial,omitempty"`
	// Total and Came count records only: activities, files and setup rows are counted apart,
	// each on its own line of Objects. Look is everything that needs a look, of any kind.
	Total int64 `json:"total"`
	Came  int64 `json:"came"`
	// Records are the records here the rows that came landed on: fewer than Came by the rows
	// a file held twice, which landed on the record made of the first.
	Records  int64         `json:"records"`
	Look     int64         `json:"look"`
	Differ   int64         `json:"differ"` // values not the same on both sides: totals, stages and samples
	Objects  []CheckObject `json:"objects"`
	Pipeline []StageSum    `json:"pipeline,omitempty"`
	Sums     []SumCheck    `json:"sums,omitempty"`
	Samples  []Sampled     `json:"samples,omitempty"`
	Owners   struct {
		Matched int64 `json:"matched"`
		Of      int64 `json:"of"`
	} `json:"owners"`
	Empty int64 `json:"empty_lookups"`
	// Touched are the records that were here before the move and that it updated or joined a
	// row to: Undo leaves them as the move left them.
	Touched int64   `json:"touched,omitempty"`
	Merged  []Noted `json:"merged,omitempty"`
	Refused []Noted `json:"refused,omitempty"`
	// Changes are the records that were here before and that rows changed, each field with
	// what it had (There) and what it has now (Here): the first of them.
	Changes []Changed `json:"changes,omitempty"`
	Changed int64     `json:"changed,omitempty"` // rows that changed a record that was here before: Changes are the first of them
	At      string    `json:"checked_at"`
}

// Changed is a record that was here before a move, and what a row of it changed.
type Changed struct {
	Object string `json:"object"`
	Source string `json:"source"`
	ID     string `json:"source_id"`
	Record int64  `json:"record_id,omitempty"`
	Name   string `json:"name"`
	Fields []Pair `json:"fields"`
}

type CheckObject struct {
	Source  string `json:"source"`
	Object  string `json:"object"` // "" for an object left out
	Said    int64  `json:"said"`   // what the manifest says it had
	Rows    int64  `json:"rows"`   // what the bundle had
	Made    int64  `json:"made"`
	Updated int64  `json:"updated"`
	// Twice: rows the file holds more than once, each one with the record this run made of the
	// first. They are among Updated, or among Merged (TwiceJoined of them), by how they landed.
	Twice       int64 `json:"twice,omitempty"`
	TwiceJoined int64 `json:"twice_joined,omitempty"`
	Unchanged   int64 `json:"unchanged"`
	Merged      int64 `json:"merged"`
	Skipped     int64 `json:"skipped"`
	Refused     int64 `json:"refused"`
	Came        int64 `json:"came"`
	Look        int64 `json:"look"`
	// Records are the records here its rows landed on: Came less rows that landed on a record
	// another row of the run had.
	Records int64 `json:"records"`
}

// StageSum is one open stage's pipeline there and here.
type StageSum struct {
	Object string `json:"object"`
	Stage  string `json:"stage"`
	There  int64  `json:"there"`
	Here   int64  `json:"here"`
	Count  int64  `json:"count"`
}

// SumCheck is a money field's total over what came across, there and here.
type SumCheck struct {
	Object string `json:"object"`
	Field  string `json:"field"`
	Label  string `json:"label"`
	There  int64  `json:"there"`
	Here   int64  `json:"here"`
}

// Sampled is a record compared field by field with the line it came from.
type Sampled struct {
	Object string `json:"object"`
	Source string `json:"source"`
	ID     string `json:"source_id"` // its id there, kept on the record here
	Record int64  `json:"record_id"`
	Name   string `json:"name"`
	Fields []Pair `json:"fields"`
}

type Pair struct {
	Field  string `json:"field"`
	Label  string `json:"label"`
	Source string `json:"source_field"`
	There  any    `json:"there"`
	Here   any    `json:"here"`
	Same   bool   `json:"is_same"`
	// ThereID: for a link, the id there of what it points at; There is that record's name.
	ThereID string `json:"there_id,omitempty"`
	// Kept: they are not the same because the record was here before and kept what it had, as
	// the mapping said: no value differs that anyone should look for. Filled: the other system
	// had none, and the CRM filled it itself (a default, or what it works out, as a deal's
	// forecast category from its stage): nothing that came differs.
	Kept   bool `json:"is_kept,omitempty"`
	Filled bool `json:"is_filled,omitempty"`
}

// Noted is a row and what was said of it.
type Noted struct {
	Object string `json:"object"`
	ID     string `json:"source_id"`
	Name   string `json:"name,omitempty"` // the record's name here, or what its line names it
	Note   string `json:"note"`
	// Of a refused row: what it would be here, and the fields its refusal names, each with what
	// the row has for it, to be put right where it is.
	To     string         `json:"to,omitempty"`
	Fields []string       `json:"fields,omitempty"`
	Values map[string]any `json:"values,omitempty"`
}

const samplesPer = 25

// joinedMost is how many rows that joined another record the check names: every one, short of
// a very large move, whose list then says it is the first of them.
const joinedMost = 500

func thousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0 && s[i-1] != '-'; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// check works out a load's check from its staging and the records it made, reading only.
func (e *Engine) check(ctx context.Context, r *ImportRun, l *loader) (*Check, error) {
	ch := &Check{Trial: l.dry, At: e.Stamp()}
	states := map[string]map[string]int64{}
	err := Each(ctx, l.stage, `SELECT source_object, state, count(*), sum(empty_lookups) FROM import_row GROUP BY 1, 2`, nil, func(rows *sql.Rows) error {
		var object, state string
		var n, empty int64
		if err := rows.Scan(&object, &state, &n, &empty); err != nil {
			return err
		}
		if states[object] == nil {
			states[object] = map[string]int64{}
		}
		states[object][state] += n
		ch.Empty += empty
		return nil
	})
	if err != nil {
		return nil, err
	}
	again, joined := map[string]int64{}, map[string]int64{}
	err = Each(ctx, l.stage, `SELECT source_object, state, count(*) FROM import_row WHERE state IN ('updated', 'merged') AND note LIKE ? || '%' GROUP BY 1, 2`, []any{twice}, func(rows *sql.Rows) error {
		var object, state string
		var n int64
		err := rows.Scan(&object, &state, &n)
		again[object] += n
		if state == "merged" {
			joined[object] = n
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	// What the move made or changed, of anything: none, and every row matched what was here as it was.
	var touched int64
	for _, so := range r.Manifest.Objects {
		om := l.maps[so.Name]
		st := states[so.Name]
		co := CheckObject{Source: so.Name, Said: so.Count, Made: st["made"], Updated: st["updated"], Twice: again[so.Name], TwiceJoined: joined[so.Name], Unchanged: st["unchanged"], Merged: st["merged"], Skipped: st["skipped"], Refused: st["refused"]}
		for _, n := range st {
			co.Rows += n
		}
		if om != nil {
			co.Object = om.To
		}
		if co.Object == "" {
			ch.Objects = append(ch.Objects, co)
			continue
		}
		// What is here now, not what the load said it did: a record gone since is not across.
		live := co.Made + co.Updated + co.Unchanged
		if !l.dry && co.Object != "activity" && co.Object != "file" {
			if live, err = e.alive(ctx, l, so.Name); err != nil {
				return nil, err
			}
		}
		co.Came = live + co.Merged + co.Skipped
		touched += co.Made + co.Updated
		co.Look = max(co.Said, co.Rows) - co.Came
		ch.Look += co.Look
		if co.Object != "activity" && co.Object != "file" {
			ch.Total, ch.Came = ch.Total+max(co.Said, co.Rows), ch.Came+co.Came
		}
		ch.Objects = append(ch.Objects, co)
	}
	// How the CRM was set up: each part's rows there against those put back here.
	for _, part := range r.Manifest.Setup {
		co := CheckObject{Source: "setup/" + part.Table, Object: "setup", Said: part.Count, Rows: part.Count, Came: part.Count}
		if !l.dry {
			co.Came = 0
			Ignore(l.stage.QueryRowContext(ctx, `SELECT n FROM setup_count WHERE tbl = ?`, part.Table).Scan(&co.Came), sql.ErrNoRows)
		}
		co.Look = co.Said - co.Came
		ch.Look += co.Look
		ch.Objects = append(ch.Objects, co)
	}
	// People, not teams: a team there is no one to match.
	for _, u := range r.Manifest.Users {
		if u.Team || u.System {
			continue
		}
		ch.Owners.Of++
		if l.users[u.ID] != 0 {
			ch.Owners.Matched++
		}
	}
	if !l.dry {
		if ch.Touched, err = e.touched(ctx, l); err != nil {
			return nil, err
		}
	}
	// What joined another record is every row that did: one that updated the record this run
	// made of an earlier row is listed with them, so each count has its rows named.
	for _, list := range []struct {
		where string
		into  *[]Noted
		most  int
	}{{"state = 'refused'", &ch.Refused, 20}, {"(state = 'merged' OR state = 'updated' AND note LIKE '" + twice + "%')", &ch.Merged, joinedMost}} {
		var records []sql.NullInt64
		var lines []string
		err := Each(ctx, l.stage, `SELECT source_object, source_id, note, record_id, content, wants FROM import_row WHERE `+list.where+` ORDER BY id LIMIT ?`, []any{list.most}, func(rows *sql.Rows) error {
			var n Noted
			var rec sql.NullInt64
			var content, wants string
			if err := rows.Scan(&n.Object, &n.ID, &n.Note, &rec, &content, &wants); err != nil {
				return err
			}
			if om := l.maps[n.Object]; om != nil && wants != "" {
				n.To = om.To
				json.Unmarshal([]byte(wants), &n.Values)
				for f := range n.Values {
					n.Fields = append(n.Fields, f)
				}
				slices.Sort(n.Fields)
			}
			*list.into, records, lines = append(*list.into, n), append(records, rec), append(lines, content)
			return nil
		})
		if err != nil {
			return nil, err
		}
		for i := range *list.into {
			if (*list.into)[i].Name, err = e.rowName(ctx, l, (*list.into)[i].Object, records[i], lines[i]); err != nil {
				return nil, err
			}
		}
	}
	if ch.Changes, err = e.changedRecords(ctx, l); err != nil {
		return nil, err
	}
	if err := l.stage.QueryRowContext(ctx, `SELECT count(*) FROM import_row WHERE changed <> ''`).Scan(&ch.Changed); err != nil {
		return nil, err
	}
	if !l.dry {
		if err := e.compare(ctx, l, ch); err != nil {
			return nil, err
		}
	}
	if ch.Records, err = l.landed(ctx, ch); err != nil {
		return nil, err
	}
	verb, same := "came", "nothing changed"
	if l.dry {
		verb, same = "would come", "nothing would change"
	}
	switch {
	case ch.Total == 0:
		ch.Line = fmt.Sprintf("No records %s across.", verb)
	case ch.Came == ch.Total && touched == 0 && ch.Records != ch.Came:
		ch.Line = fmt.Sprintf("All %s rows %s across, as %s already here: %s.", thousands(ch.Total), verb, Count(int(ch.Records), "record"), same)
	case ch.Came == ch.Total && touched == 0 && ch.Total > 1:
		ch.Line = fmt.Sprintf("All %s records %s across, each matching one already here: %s.", thousands(ch.Total), verb, same)
	case ch.Records != ch.Came && ch.Came == ch.Total:
		ch.Line = fmt.Sprintf("All %s rows %s across, as %s.", thousands(ch.Total), verb, Count(int(ch.Records), "record"))
	case ch.Records != ch.Came:
		ch.Line = fmt.Sprintf("%s of %s rows %s across, as %s.", thousands(ch.Came), thousands(ch.Total), verb, Count(int(ch.Records), "record"))
	case ch.Came == ch.Total && ch.Total == 1:
		ch.Line = fmt.Sprintf("The one record %s across.", verb)
	case ch.Came == ch.Total:
		ch.Line = fmt.Sprintf("All %s records %s across.", thousands(ch.Total), verb)
	default:
		ch.Line = fmt.Sprintf("%s of %s records %s across.", thousands(ch.Came), thousands(ch.Total), verb)
	}
	if ch.Look > 0 {
		ch.Line += fmt.Sprintf(" %s need%s a look.", thousands(ch.Look), map[bool]string{true: "s"}[ch.Look == 1])
	}
	if ch.Differ == 1 {
		ch.Line += " 1 value differs."
	} else if ch.Differ > 1 {
		ch.Line += fmt.Sprintf(" %s values differ.", thousands(ch.Differ))
	}
	return ch, nil
}

// landed is how many records here the rows that came across are, of each object and in all:
// a row that landed on a record another row of the run landed on adds none. Each record a run
// made counts once, and each that was here before once, however many rows landed on it; a
// trial, which keeps none of what it made, counts its made rows, and no row that joined one.
func (l *loader) landed(ctx context.Context, ch *Check) (int64, error) {
	at := map[string]*CheckObject{}
	for i := range ch.Objects {
		if o := &ch.Objects[i]; o.Object != "" && o.Object != "activity" && o.Object != "file" && o.Object != "setup" {
			at[o.Source] = o
		}
	}
	seen := map[int64]bool{}
	err := Each(ctx, l.stage, `SELECT source_object, state, record_id FROM import_row WHERE state IN ('made', 'updated', 'unchanged', 'merged', 'skipped') ORDER BY id`, nil, func(rows *sql.Rows) error {
		var source, state string
		var record sql.NullInt64
		if err := rows.Scan(&source, &state, &record); err != nil {
			return err
		}
		o := at[source]
		switch {
		case o == nil:
		case record.Valid && !seen[record.Int64]:
			seen[record.Int64] = true
			o.Records++
		case !record.Valid && state == "made":
			o.Records++
		}
		return nil
	})
	var n int64
	for _, o := range at {
		o.Records = min(o.Records, o.Came)
		n += o.Records
	}
	return n, err
}

// changedRecords are the first records that were here before a run and that its rows changed, each
// field as it was and as it is, said as people read it.
func (e *Engine) changedRecords(ctx context.Context, l *loader) ([]Changed, error) {
	var out []Changed
	var lines []string
	err := Each(ctx, l.stage, `SELECT source_object, source_id, record_id, content, changed FROM import_row WHERE changed <> '' ORDER BY id LIMIT 50`, nil, func(rows *sql.Rows) error {
		var c Changed
		var rec sql.NullInt64
		var content, changed string
		if err := rows.Scan(&c.Source, &c.ID, &rec, &content, &changed); err != nil {
			return err
		}
		c.Record = rec.Int64
		om := l.maps[c.Source]
		if om == nil {
			return nil
		}
		c.Object = om.To
		var pairs map[string][2]any
		if err := json.Unmarshal([]byte(changed), &pairs); err != nil {
			return err
		}
		o := l.c.ByName[om.To]
		for name, p := range pairs {
			f := o.byName[name]
			if f == nil {
				continue
			}
			c.Fields = append(c.Fields, Pair{Field: name, Label: f.Label, There: l.shown(ctx, f, p[0]), Here: l.shown(ctx, f, p[1])})
		}
		slices.SortFunc(c.Fields, func(a, b Pair) int { return strings.Compare(a.Label, b.Label) })
		out, lines = append(out, c), append(lines, content)
		return nil
	})
	for i := range out {
		if err != nil {
			break
		}
		out[i].Name, err = e.rowName(ctx, l, out[i].Source, sql.NullInt64{Int64: out[i].Record, Valid: out[i].Record != 0}, lines[i])
	}
	return out, err
}

// shown is a stored value as people read it: a link by the name of what it points at, a stage
// by its name, money in whole units.
func (l *loader) shown(ctx context.Context, f *Field, v any) any {
	n, isID := v.(float64)
	switch {
	case v == nil:
		return nil
	case f.Type == "lookup" && isID:
		var name string
		l.e.db.QueryRowContext(ctx, `SELECT coalesce(name, '') FROM record WHERE id = ?`, int64(n)).Scan(&name)
		return name
	case f.Type == "stage" && isID && l.c.StageByID[int64(n)] != nil:
		return l.c.StageByID[int64(n)].Name
	case f.As() == "currency" && isID:
		return money(int64(n), l.c.Company.Digits)
	case isID && n == float64(int64(n)):
		return int64(n)
	}
	return v
}

// touched is how many records that were here before this run its rows updated or joined: the
// records of rows that did so, less those the run itself made.
func (e *Engine) touched(ctx context.Context, l *loader) (int64, error) {
	var ids []int64
	err := Each(ctx, l.stage, `SELECT DISTINCT record_id FROM import_row WHERE (state = 'updated' OR state = 'merged' AND note NOT LIKE '%' || ?) AND record_id IS NOT NULL ORDER BY record_id`, []any{mergedBefore}, func(rows *sql.Rows) error {
		var id int64
		err := rows.Scan(&id)
		ids = append(ids, id)
		return err
	})
	n := int64(len(ids))
	for chunk := range slices.Chunk(ids, 500) {
		if err != nil {
			break
		}
		var made int64
		err = e.db.QueryRowContext(ctx, fmt.Sprintf(`SELECT count(DISTINCT record_id) FROM external_ref WHERE import_run_id = ? AND record_id IN (%s)`, Ints(chunk)), l.r.ID).Scan(&made)
		n -= made
	}
	return n, err
}

// rowName is what a row is called: what its own line holds in the fields that fill the name (a
// file's name, an activity's subject), else the name of the record it became or joined here.
func (e *Engine) rowName(ctx context.Context, l *loader, source string, record sql.NullInt64, content string) (string, error) {
	om := l.maps[source]
	if om == nil {
		return "", nil
	}
	want := map[string][]string{"file": {"name"}, "activity": {"subject"}}[om.To]
	o := l.c.ByName[om.To]
	if want == nil && (o == nil || o.name == nil) {
		return "", nil
	}
	if want == nil {
		want = []string{o.name.Name, "_name", "first_name", "last_name"}
	}
	if content != "" {
		var line bundle.Line
		if err := Unstage(content, &line); err != nil {
			return "", err
		}
		var parts []string
		for i, field := range want {
			for _, fm := range om.Fields {
				if fm.To == field && TextOf(line.Fields[fm.Source]) != "" {
					parts = append(parts, TextOf(line.Fields[fm.Source]))
				}
			}
			if i <= 1 && len(parts) > 0 {
				break
			}
		}
		if len(parts) > 0 {
			return strings.Join(parts, " "), nil
		}
	}
	if record.Valid && o != nil && o.name != nil {
		got, err := e.Get(ctx, importer(), o.Name, record.Int64, []string{o.name.Name})
		var refusal *Error
		if err == nil {
			return Str(got[o.name.Name]), nil
		} else if !errors.As(err, &refusal) {
			return "", err
		}
	}
	return "", nil
}

// alive is how many of an object's rows that made, updated or found a record have it here now.
func (e *Engine) alive(ctx context.Context, l *loader, object string) (int64, error) {
	ids, err := l.records(ctx, object)
	if err != nil {
		return 0, err
	}
	here := map[int64]bool{}
	for chunk := range slices.Chunk(ids, 500) {
		err := Each(ctx, e.db, fmt.Sprintf(`SELECT id FROM record WHERE id IN (%s) AND deleted_at IS NULL`, Ints(chunk)), nil, func(rows *sql.Rows) error {
			var id int64
			err := rows.Scan(&id)
			here[id] = true
			return err
		})
		if err != nil {
			return 0, err
		}
	}
	var n int64
	for _, id := range ids {
		if here[id] {
			n++
		}
	}
	return n, nil
}

// records are the records an object's rows made, updated or found unchanged.
func (l *loader) records(ctx context.Context, object string) ([]int64, error) {
	var ids []int64
	err := Each(ctx, l.stage, `SELECT record_id FROM import_row WHERE source_object = ? AND state IN ('made', 'updated', 'unchanged') AND record_id IS NOT NULL ORDER BY id`,
		[]any{object}, func(rows *sql.Rows) error {
			var id int64
			err := rows.Scan(&id)
			ids = append(ids, id)
			return err
		})
	return ids, err
}

// compare holds what is here to the lines it came from: money totals, the open pipeline by
// stage, and a sample of records field by field, each read back through the query builder.
func (e *Engine) compare(ctx context.Context, l *loader, ch *Check) error {
	c := l.c
	for _, om := range l.order {
		o := c.ByName[om.To]
		if o == nil || !o.Stored() {
			continue
		}
		var money []FieldMap
		var stage *FieldMap
		for _, fm := range om.Fields {
			f := target(c, om.To, fm.To)
			switch {
			case f == nil:
			case f.As() == "currency":
				money = append(money, fm)
			case f.Type == "stage":
				stage = &fm
			}
		}
		type came struct {
			row    int64
			record int64
			id     string
			state  string
			line   bundle.Line
		}
		var rows []came
		err := Each(ctx, l.stage, `SELECT id, record_id, source_id, state, content FROM import_row WHERE source_object = ? AND state IN ('made', 'updated', 'unchanged') AND record_id IS NOT NULL ORDER BY id`,
			[]any{om.Source}, func(r *sql.Rows) error {
				var x came
				var content string
				if err := r.Scan(&x.row, &x.record, &x.id, &x.state, &content); err != nil {
					return err
				}
				rows = append(rows, x)
				return Unstage(content, &rows[len(rows)-1].line)
			})
		if err != nil || len(rows) == 0 {
			if err != nil {
				return err
			}
			continue
		}
		// Two rows of one record (a sheet's duplicates) are held to the last of them.
		last := map[int64]int64{}
		err = Each(ctx, l.stage, `SELECT record_id, max(id) FROM import_row WHERE source_object = ? AND state IN ('made', 'updated', 'unchanged', 'merged') AND record_id IS NOT NULL GROUP BY record_id`,
			[]any{om.Source}, func(r *sql.Rows) error {
				var record, row int64
				err := r.Scan(&record, &row)
				last[record] = row
				return err
			})
		if err != nil {
			return err
		}
		var kept []came
		for _, x := range rows {
			if last[x.record] == x.row {
				kept = append(kept, x)
			}
		}
		rows = kept
		ids := make([]int64, len(rows))
		for i := range rows {
			ids[i] = rows[i].record
		}
		// Money, and the open pipeline: what the lines say, against what is stored.
		for _, fm := range money {
			f := target(c, om.To, fm.To)
			sc := SumCheck{Object: om.To, Field: f.Name, Label: f.Label}
			for _, x := range rows {
				if n, ok := minor(TextOf(given(x.line, fm)), c.Company.Digits); ok {
					sc.There += n
				}
			}
			for chunk := range slices.Chunk(ids, 500) {
				var n int64
				if err := e.db.QueryRowContext(ctx, fmt.Sprintf(`SELECT coalesce(sum(t.%s), 0) FROM %s t WHERE t.id IN (%s) AND NOT EXISTS (SELECT 1 FROM record r WHERE r.id = t.id AND r.deleted_at IS NOT NULL)`,
					Ident(f.Column), Ident(f.Object.Table), Ints(chunk))).Scan(&n); err != nil {
					return err
				}
				sc.Here += n
			}
			if sc.There != sc.Here {
				ch.Differ++
			}
			ch.Sums = append(ch.Sums, sc)
		}
		if stage != nil && len(money) > 0 {
			f, amount := target(c, om.To, stage.To), target(c, om.To, money[0].To)
			there, here, counts := map[string]int64{}, map[string]int64{}, map[string]int64{}
			for _, x := range rows {
				name, _ := c.shape(f, stage, given(x.line, *stage))
				if st := c.stageNamed(om.To, Str(name)); st != nil && st.Category == "open" {
					n, _ := minor(TextOf(given(x.line, money[0])), c.Company.Digits)
					there[st.Name] += n
					counts[st.Name]++
				}
			}
			for chunk := range slices.Chunk(ids, 500) {
				err := Each(ctx, e.db, fmt.Sprintf(`SELECT t.%s, coalesce(t.%s, 0) FROM %s t WHERE t.id IN (%s) AND NOT EXISTS (SELECT 1 FROM record r WHERE r.id = t.id AND r.deleted_at IS NOT NULL)`,
					Ident(f.Column), Ident(amount.Column), Ident(f.Object.Table), Ints(chunk)), nil, func(r *sql.Rows) error {
					var st sql.NullInt64
					var n int64
					if err := r.Scan(&st, &n); err != nil {
						return err
					}
					if s := c.StageByID[st.Int64]; s != nil && s.Category == "open" {
						here[s.Name] += n
					}
					return nil
				})
				if err != nil {
					return err
				}
			}
			for _, p := range c.Pipelines {
				if p.Object != om.To {
					continue
				}
				for _, st := range p.Stages {
					if st.Category != "open" || there[st.Name] == 0 && here[st.Name] == 0 {
						continue
					}
					ch.Pipeline = append(ch.Pipeline, StageSum{Object: om.To, Stage: st.Name, There: there[st.Name], Here: here[st.Name], Count: counts[st.Name]})
					if there[st.Name] != here[st.Name] {
						ch.Differ++
					}
				}
			}
		}
		// A sample, spread across the object.
		step := max(1, len(rows)/samplesPer)
		for i := 0; i < len(rows) && i/step < samplesPer; i += step {
			sample, err := e.sample(ctx, l, om, o, rows[i].record, rows[i].id, rows[i].line, rows[i].state != "made" && om.Fill != "replace")
			if err != nil {
				return err
			}
			if sample == nil {
				continue
			}
			for _, p := range sample.Fields {
				if !p.Same && !p.Kept && !p.Filled {
					ch.Differ++
				}
			}
			ch.Samples = append(ch.Samples, *sample)
		}
	}
	return nil
}

// sample reads a record back as an Admin reads it and compares each mapped field with what
// its line says, once shaped as the field takes it.
func (e *Engine) sample(ctx context.Context, l *loader, om *ObjectMap, o *Object, record int64, id string, line bundle.Line, here bool) (*Sampled, error) {
	c := l.c
	var fields []string
	var maps []FieldMap
	for _, fm := range om.Fields {
		if f := target(c, om.To, fm.To); f != nil && f.Name != "owner_id" {
			if f.Name != "_name" {
				fields = append(fields, f.Name)
			}
			maps = append(maps, fm)
		}
	}
	ask := append([]string{"id"}, fields...)
	if o.Kind == "record" {
		ask = append(ask, "owner_id")
	}
	if o.name != nil && !slices.Contains(ask, o.name.Name) {
		ask = append(ask, o.name.Name)
	}
	got, err := e.Get(ctx, importer(), o.Name, record, ask)
	var refusal *Error
	if errors.As(err, &refusal) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	s := &Sampled{Object: o.Name, Source: om.Source, ID: id, Record: record}
	if o.name != nil {
		s.Name = Str(got[o.name.Name])
	}
	so := SourceObject(&l.r.Manifest, om.Source)
	for i, fm := range maps {
		f := target(c, om.To, fm.To)
		raw, ref := given(line, fm), line.Refs[fm.Source]
		p := Pair{Field: f.Name, Label: f.Label, Source: fm.Source, There: raw, Here: got[f.Name]}
		var want any
		if f.Type == "lookup" {
			p.There = cmp.Or(ref, TextOf(raw))
			if p.There != "" {
				var sf bundle.Field
				for _, x := range so.Fields {
					if x.Name == fm.Source {
						sf = x
					}
				}
				n, _, err := l.point(ctx, e.db, sf, f, p.There.(string), true)
				if err != nil {
					return nil, err
				}
				want = NullID(n)
				if name, err := e.thereName(ctx, l, sf, p.There.(string)); err != nil {
					return nil, err
				} else if name != "" {
					p.There, p.ThereID = name, p.There.(string)
				}
			} else {
				p.There = nil
			}
			if name, ok := got[f.Name+".name"]; ok && name != nil {
				p.Here = name
			}
		} else if f.Name == "_name" {
			want, p.Here = TextOf(raw), got[o.name.Name]
		} else if v, err := c.shape(f, &maps[i], raw); err == nil && v != nil {
			want, _ = c.Value(f, v, false)
		}
		have := got[f.Name]
		if f.Name == "_name" {
			have = p.Here
		}
		if f.As() == "checkbox" {
			want, have = truth(want), truth(have)
		}
		p.Same = Same(want, have) || fmt.Sprint(want) == fmt.Sprint(have)
		if f.As() == "currency" {
			p.Here = money(have, c.Company.Digits)
		}
		if f.Type == "stage" {
			p.Here = got[f.Name+".name"]
		}
		// A choice as people read it, on both sides.
		if f.Type == "picklist" {
			for _, v := range f.Values {
				if v.Value == Str(have) && v.Label != "" {
					p.Here = v.Label
				}
				if v.Value == TextOf(p.There) && v.Label != "" {
					p.There = v.Label
				}
			}
		}
		p.Kept = !p.Same && here && !blankValue(have)
		p.Filled = !p.Same && !p.Kept && blankValue(want) && strings.TrimSpace(TextOf(raw)) == "" && ref == "" && !blankValue(have)
		s.Fields = append(s.Fields, p)
	}
	// Whose it is: the person there against the person here, or the name it waits under.
	if who := cmp.Or(line.Owner, ownerValue(om, &staged{line: line})); who != "" && o.Kind == "record" {
		p := Pair{Field: "owner_id", Label: c.ByName["record"].byName["owner_id"].Label, Source: "owner", There: who}
		for _, u := range l.r.Manifest.Users {
			if u.ID == who {
				p.There = cmp.Or(u.Name, u.Email)
			}
		}
		owner, _ := got["owner_id"].(int64)
		p.Here = got["owner_id.name"]
		if want := l.users[who]; want != 0 {
			p.Same = owner == want
		} else {
			var waits string
			e.db.QueryRowContext(ctx, `SELECT so.name FROM pending_user p JOIN source_owner so ON so.id = p.source_owner_id WHERE p.record_id = ? AND p.field_id = ?`, record, l.owner.ID).Scan(&waits)
			var name, email string
			e.db.QueryRowContext(ctx, `SELECT name, email FROM _user WHERE id = ?`, owner).Scan(&name, &email)
			if waits != "" {
				p.Here, p.Same = waits, true
			} else {
				// A sheet's owner column names someone here by email or by name.
				p.Same = owner != 0 && (strings.EqualFold(email, who) || strings.EqualFold(name, who))
			}
		}
		p.Kept = !p.Same && here && owner != 0
		s.Fields = append(s.Fields, p)
	}
	return s, nil
}

// thereName is what the source calls the record a link points at: the name its own line
// gives it, found by its id there. Nothing when the line didn't come, or it has no name.
func (e *Engine) thereName(ctx context.Context, l *loader, sf bundle.Field, text string) (string, error) {
	object, id := sf.Lookup, text
	if before, after, ok := strings.Cut(text, ":"); ok && l.maps[before] != nil {
		object, id = before, after
	}
	var content string
	err := l.stage.QueryRowContext(ctx, `SELECT content FROM import_row WHERE source_object = ? AND source_id = ?`, object, id).Scan(&content)
	if err != nil {
		return "", Ignore(err, sql.ErrNoRows)
	}
	return e.rowName(ctx, l, object, sql.NullInt64{}, content)
}

// given is what a line holds for the field a source field fills: what a person put right on
// it, else its own value.
func given(line bundle.Line, fm FieldMap) any {
	if set, ok := line.Fields[putRight].(map[string]any); ok && set[fm.To] != nil {
		return set[fm.To]
	}
	return line.Fields[fm.Source]
}

func money(v any, digits int) any {
	n, ok := v.(int64)
	if !ok {
		return v
	}
	whole := strconv.FormatInt(n, 10)
	if digits == 0 {
		return whole
	}
	neg := strings.HasPrefix(whole, "-")
	whole = strings.TrimPrefix(whole, "-")
	for len(whole) <= digits {
		whole = "0" + whole
	}
	out := whole[:len(whole)-digits] + "." + whole[len(whole)-digits:]
	if neg {
		out = "-" + out
	}
	return out
}

// ImportReport is a run's check: the move's once it is loaded, else its trial's.
func (e *Engine) ImportReport(ctx context.Context, v *Viewer, id int64) (*Check, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return nil, err
	}
	switch {
	case r.Summary.Check != nil:
		return r.Summary.Check, nil
	case r.Summary.Trial != nil:
		return r.Summary.Trial, nil
	}
	return nil, Refuse(404, "This import has no check yet: it comes once a trial or the move has run.")
}

// CheckImport works a loaded run's check out again, from what is here now.
func (e *Engine) CheckImport(ctx context.Context, v *Viewer, id int64) (*Check, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return nil, err
	}
	if r.State != "done" {
		return nil, Refuse(409, "Only a move that has loaded is checked again.")
	}
	if _, err := os.Stat(e.importAbs(id, "db")); err != nil {
		return nil, Refuse(400, "This move can no longer be counted again: what it was read into is removed a week after it ends. The check stands as it was counted then.")
	}
	l, err := e.loader(ctx, r)
	if err != nil {
		return nil, err
	}
	defer l.stage.Close()
	ch, err := e.check(ctx, r, l)
	if err != nil {
		return nil, err
	}
	r.Summary.Check = ch
	raw, _ := json.Marshal(r.Summary)
	_, err = e.db.ExecContext(ctx, `UPDATE import_run SET summary = ? WHERE id = ?`, string(raw), id)
	return ch, err
}

// ImportRefused writes the rows that need a look as CSV: the object and id there, and why.
func (e *Engine) ImportRefused(ctx context.Context, v *Viewer, id int64, w io.Writer) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	if _, err := e.RunOf(ctx, id); err != nil {
		return err
	}
	db, err := e.Staging(id, false)
	if err != nil {
		return err
	}
	defer db.Close()
	out := csv.NewWriter(w)
	out.Write([]string{"object", "id", "why"})
	err = Each(ctx, db, `SELECT source_object, source_id, note FROM import_row WHERE state = 'refused' ORDER BY id`, nil, func(rows *sql.Rows) error {
		var object, sid, note string
		if err := rows.Scan(&object, &sid, &note); err != nil {
			return err
		}
		for i, cell := range []*string{&object, &sid, &note} {
			if *cell != "" && strings.ContainsRune("=+-@\t\r", rune((*cell)[0])) && i < 3 {
				*cell = "'" + *cell
			}
		}
		return out.Write([]string{object, sid, note})
	})
	out.Flush()
	return CmpErr(err, out.Error())
}

// Undid is what Undo did: the records, items and files it removed, and the records it left
// because they were changed here since, or something that stays points at them.
type Undid struct {
	Removed int64  `json:"removed"`
	Items   int64  `json:"items"`
	Files   int64  `json:"files"`
	Kept    int64  `json:"kept"`
	Line    string `json:"line"`
	// KeptLine says why the kept stayed; Stayed names the first of them.
	KeptLine string   `json:"kept_line,omitempty"`
	Stayed   []Stayed `json:"stayed,omitempty"`
	At       string   `json:"undone_at,omitempty"`
	// Restored are the records that were here before and are put back as they were. What Undo
	// does not take back, said so nobody thinks it did: Touched, the records that were here
	// before and keep a change the move made because it was changed here again since; Made,
	// the objects and fields the mapping made in Setup that are still there; Setup, the rows
	// of setup a bundle put back.
	Restored int64  `json:"restored,omitempty"`
	Touched  int64  `json:"touched,omitempty"`
	Made     []Made `json:"made,omitempty"`
	Setup    int64  `json:"setup,omitempty"`
}

// Stayed is a record Undo left, and why: a person changed it or wrote on it here since
// ("changed"), or a record that stays points at it ("pointed at").
type Stayed struct {
	Object string `json:"object"`
	ID     int64  `json:"record_id"`
	Name   string `json:"name"`
	Why    string `json:"why"`
}

// UndoImport removes what a run made, as a job: its items and files, then its records, the
// newest first, but never a record a person changed or wrote on since, nor one that a record
// that stays points at. What the run only matched or updated stays as it is.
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
		return nil, Refuse(409, "This import is being undone already.")
	case r.State != "done" && r.State != "failed":
		return nil, Refuse(409, "Only a move that has loaded can be undone.")
	case r.UndoBy != "" && e.Now().Format(time.DateOnly) > r.UndoBy:
		return nil, Refuse(400, "This import can no longer be undone: Undo was there until %s. Delete what it made from the lists instead.", r.UndoBy)
	}
	if err := e.Queue(ctx, e.db, "import_undo", fmt.Sprint(id), e.Now()); err != nil {
		return nil, err
	}
	return e.RunOf(ctx, id)
}

// undoJob does a slice of Undo.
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
		err := Each(ctx, e.db, `SELECT x.record_id FROM external_ref x WHERE x.import_run_id = ? AND x.record_id < ? ORDER BY x.record_id DESC LIMIT 100`,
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
		err = e.write(ctx, importer(), func(w *work) error {
			for _, rec := range ids {
				j.Progress["below"] = rec
				keep, err := w.stays(c, id, rec)
				if err != nil {
					return err
				}
				// The sample's records go whatever was done to them since: none of them is the company's.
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
				for _, p := range c.Pointing(o) {
					if p.Field.Custom {
						if err := w.Exec(fmt.Sprintf(`UPDATE %s SET %s = NULL WHERE %[2]s = ?`, Ident(p.Field.Object.Table), Ident(p.Field.Column)), rec); err != nil {
							return err
						}
					}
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
				// What was said on it alone goes with it, and so does a thread of its own left with
				// nothing said, though it lay on a record that stays.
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
	if ch := r.Summary.Check; ch != nil {
		for _, o := range ch.Objects {
			if o.Object == "setup" {
				undid.Setup += o.Came
			}
		}
	}
	for _, m := range r.Summary.Made {
		if o := c.ByName[m.Object]; o != nil && o.RemovedAt == "" && (m.Field == "" || o.byName[m.Field] != nil && o.byName[m.Field].RemovedAt == "") {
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
	j.Done = true
	return e.Queue(ctx, e.db, "sweep_files", "", e.Now())
}

// putBack puts the records a run changed back as they were, the newest change first, and the
// keys its rows gave them as it found them. A field changed here again since is left as it is
// now, and its record counted as touched. It says whether it is done.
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
		err = e.write(ctx, importer(), func(w *work) error {
			for _, c := range list {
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
				if err := w.within(w.Ctx, w.V, func(w *work) error { return w.Update(o.Name, c.record, put, nil) }); errors.As(err, &refusal) {
					since, put = true, nil
				} else if err != nil {
					return err
				}
				j.Progress[map[bool]string{true: "touched", false: "restored"}[since]]++
				if c.had {
					// What the record holds again is what an earlier load left it.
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

// asStored is a number read back from JSON as the integer it was stored as.
func asStored(v any) any {
	if n, ok := v.(float64); ok && n == float64(int64(n)) {
		return int64(n)
	}
	return v
}

// undoLine says what Undo removed: the records, and what came with them.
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

// keptLine says why Undo left what it left.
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

// stays says Undo leaves a record the run made: a person changed it or wrote on it since, or
// a record that is not going with the run points at it.
func (w *work) stays(c *Catalog, run, rec int64) (bool, error) {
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
		// What points at it from a record the run made and Undo will remove does not count.
		err := w.Tx.QueryRowContext(w.Ctx, fmt.Sprintf(`SELECT EXISTS (SELECT 1 FROM %s t WHERE t.%s = ? AND t.id <> ?
			AND NOT EXISTS (SELECT 1 FROM external_ref x WHERE x.record_id = t.id AND x.import_run_id = ? AND (SELECT updated_by FROM record WHERE id = t.id) IS NULL))`,
			Ident(p.Field.Object.Table), Ident(p.Field.Column)), rec, rec, run).Scan(&n)
		if err != nil {
			return false, err
		}
		if n == 1 {
			return true, nil
		}
	}
	return false, nil
}

// ownersJob gives the records of people there to them here once they join: each tick, a
// person whose email has appeared among llocal's people takes what waited for them.
func (e *Engine) ownersJob(ctx context.Context, j *Job) error {
	until := time.Now().Add(importSlice)
	j.Next = e.Now().Add(time.Hour)
	var pairs [][2]int64
	err := Each(ctx, e.db, `SELECT so.id, u.id FROM source_owner so JOIN _user u ON lower(u.email) = lower(so.email) AND u.gone_at IS NULL
		WHERE so.user_id IS NULL AND so.team_id IS NULL AND so.email <> '' LIMIT 50`, nil, func(rows *sql.Rows) error {
		var p [2]int64
		err := rows.Scan(&p[0], &p[1])
		pairs = append(pairs, p)
		return err
	})
	if err != nil {
		return err
	}
	for _, p := range pairs {
		if done, err := e.hand(ctx, p[0], p[1], until); err != nil || !done {
			j.Next = time.Time{}
			return err
		}
	}
	var left int
	if err := e.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM source_owner WHERE user_id IS NULL AND team_id IS NULL)`).Scan(&left); err != nil {
		return err
	}
	j.Done = left == 0
	return nil
}

// hand gives a person here what waited under the name of one there, a slice at a time until
// then: done once every record of theirs is.
func (e *Engine) hand(ctx context.Context, source, user int64, until time.Time) (bool, error) {
	c := e.Catalog()
	owner, creator := c.ByName["record"].byName["owner_id"], c.ByName["record"].byName["created_by"]
	for time.Now().Before(until) {
		var moved int64
		err := e.write(ctx, importer(), func(w *work) error {
			var ids []int64
			err := Each(w.Ctx, w.Tx, `SELECT record_id FROM pending_user WHERE source_owner_id = ? AND field_id = ? LIMIT 500`, []any{source, owner.ID}, func(rows *sql.Rows) error {
				var id int64
				err := rows.Scan(&id)
				ids = append(ids, id)
				return err
			})
			if err != nil || len(ids) == 0 {
				return err
			}
			moved = int64(len(ids))
			if err := w.Exec(fmt.Sprintf(`UPDATE record SET owner_id = ? WHERE id IN (%s) AND owner_id IS NULL`, Ints(ids)), user); err != nil {
				return err
			}
			return w.Exec(fmt.Sprintf(`DELETE FROM pending_user WHERE source_owner_id = ? AND field_id = ? AND record_id IN (%s)`, Ints(ids)), source, owner.ID)
		})
		if err != nil {
			return false, err
		}
		if moved == 0 {
			break
		}
	}
	if time.Now().After(until) {
		return false, nil
	}
	if creator != nil {
		if _, err := e.db.ExecContext(ctx, `UPDATE record SET created_by = ? WHERE id IN (SELECT record_id FROM pending_user WHERE source_owner_id = ? AND field_id = ?)`, user, source, creator.ID); err != nil {
			return false, err
		}
	}
	if _, err := e.db.ExecContext(ctx, `DELETE FROM pending_user WHERE source_owner_id = ?`, source); err != nil {
		return false, err
	}
	_, err := e.db.ExecContext(ctx, `UPDATE source_owner SET user_id = ?, matched_at = ? WHERE id = ?`, user, e.Stamp(), source)
	return true, err
}

// HandWaiting gives a person there who isn't here to someone who is: the kept mapping says so
// for the source's next pull, and once moved, what waited under their name is that person's
// now. For an Admin.
func (e *Engine) HandWaiting(ctx context.Context, v *Viewer, id int64, source string, to int64) (*ImportPlan, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return nil, err
	}
	m, err := e.keptMapping(ctx, r.Source)
	if err != nil {
		return nil, err
	}
	i := -1
	if m != nil {
		i = slices.IndexFunc(m.Users, func(u UserMap) bool { return u.Source == source })
	}
	if i < 0 {
		return nil, Refuse(404, "There's no such person in this import's mapping.")
	}
	var here int
	if err := e.db.QueryRowContext(ctx, `SELECT count(*) FROM _user WHERE id = ? AND gone_at IS NULL`, to).Scan(&here); err != nil {
		return nil, err
	}
	if here == 0 {
		return nil, Refuse(400, "That person isn't here.")
	}
	m.Users[i].To = to
	raw, _ := json.Marshal(m)
	if _, err := e.db.ExecContext(ctx, `UPDATE import_mapping SET mapping = ?, updated_at = ?, updated_by = ? WHERE source = ?`, string(raw), e.Stamp(), NullID(v.ID), r.Source); err != nil {
		return nil, err
	}
	var waiting int64
	if err := Ignore(e.db.QueryRowContext(ctx, `SELECT id FROM source_owner WHERE source = ? AND source_id = ? AND user_id IS NULL`, r.Source, source).Scan(&waiting), sql.ErrNoRows); err != nil {
		return nil, err
	}
	if waiting != 0 {
		if _, err := e.hand(ctx, waiting, to, time.Now().Add(time.Minute)); err != nil {
			return nil, err
		}
	}
	if ch := r.Summary.Check; ch != nil {
		ch.Owners.Matched = 0
		for _, u := range r.Manifest.Users {
			if !u.Team && !u.System && slices.ContainsFunc(m.Users, func(k UserMap) bool { return k.Source == u.ID && k.To != 0 }) {
				ch.Owners.Matched++
			}
		}
		raw, _ := json.Marshal(r.Summary)
		if _, err := e.db.ExecContext(ctx, `UPDATE import_run SET summary = ? WHERE id = ?`, string(raw), id); err != nil {
			return nil, err
		}
	}
	return e.ImportMapping(ctx, v, id)
}

func truth(v any) bool { return v == true || v == int64(1) }

// RetryImportRow tries one refused row again by itself, with what a person gave it for the
// fields its refusal named: in the trial as a trial, after the move for real. The values stay
// with the row, so a move after the trial takes them too. It answers the check worked out
// again. For an Admin.
func (e *Engine) RetryImportRow(ctx context.Context, v *Viewer, id int64, object, sourceID string, set map[string]any) (*Check, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return nil, err
	}
	if r.State != "ready" && r.State != "done" || r.Undoing {
		return nil, Refuse(409, "A row is tried again after a trial or the move, not now.")
	}
	r.DryRun = r.State == "ready"
	l, err := e.loader(ctx, r)
	if err != nil {
		return nil, err
	}
	defer l.stage.Close()
	om := l.maps[object]
	var content, state string
	if err := l.stage.QueryRowContext(ctx, `SELECT content, state FROM import_row WHERE source_object = ? AND source_id = ?`, object, sourceID).Scan(&content, &state); err == sql.ErrNoRows || om == nil || om.To == "" {
		return nil, Refuse(404, "There's no such row in this import.")
	} else if err != nil {
		return nil, err
	}
	if state != "refused" || content == "" {
		return nil, Refuse(409, "That row isn't refused: there is nothing to put right.")
	}
	var line map[string]any
	if err := json.Unmarshal([]byte(content), &line); err != nil {
		return nil, err
	}
	fields, _ := line["fields"].(map[string]any)
	if fields == nil {
		fields = map[string]any{}
	}
	given, _ := fields[putRight].(map[string]any)
	if given == nil {
		given = map[string]any{}
	}
	for name, value := range set {
		given[name] = value
	}
	fields[putRight], line["fields"] = given, fields
	raw, _ := json.Marshal(line)
	if _, err := l.stage.ExecContext(ctx, `UPDATE import_row SET content = ?, state = 'staged' WHERE source_object = ? AND source_id = ?`, string(raw), object, sourceID); err != nil {
		return nil, err
	}
	if !r.FlowsOn {
		ctx = context.WithValue(ctx, quiet{}, true)
	}
	rows, err := l.rows(ctx, object, 0, false, 1<<30)
	if err != nil {
		return nil, err
	}
	rows = slices.DeleteFunc(rows, func(s staged) bool { return s.source != sourceID })
	forever := time.Now().Add(time.Hour)
	if err := l.first(ctx, om, rows, forever); err != nil {
		return nil, err
	}
	if rows[0].waiting {
		if r.DryRun {
			rows[0].waiting = false
			err = l.keep(ctx, rows)
		} else {
			err = l.second(ctx, om, rows, forever)
		}
		if err != nil {
			return nil, err
		}
	}
	ch, err := e.check(ctx, r, l)
	if err != nil {
		return nil, err
	}
	if r.DryRun {
		r.Summary.Trial = ch
	} else {
		r.Summary.Check = ch
	}
	summary, _ := json.Marshal(r.Summary)
	_, err = e.db.ExecContext(ctx, `UPDATE import_run SET summary = ? WHERE id = ?`, string(summary), id)
	return ch, err
}

// ImportOwned are the rows a person there had, by name: what handing their records to someone
// here hands. The first hundred. For an Admin.
func (e *Engine) ImportOwned(ctx context.Context, v *Viewer, id int64, person string) ([]Noted, error) {
	plan, err := e.ImportMapping(ctx, v, id)
	if err != nil {
		return nil, err
	}
	l := &loader{e: e, r: plan.Run, c: e.Catalog(), maps: map[string]*ObjectMap{}}
	for i := range plan.Mapping.Objects {
		l.maps[plan.Mapping.Objects[i].Source] = &plan.Mapping.Objects[i]
	}
	if l.stage, err = e.Staging(id, false); err != nil {
		return nil, err
	}
	defer l.stage.Close()
	var out []Noted
	var lines []string
	err = Each(ctx, l.stage, `SELECT source_object, source_id, content FROM import_row WHERE json_extract(content, '$.owner') = ? ORDER BY id LIMIT 100`, []any{person}, func(rows *sql.Rows) error {
		var n Noted
		var content string
		err := rows.Scan(&n.Object, &n.ID, &content)
		out, lines = append(out, n), append(lines, content)
		return err
	})
	for i := range out {
		if err != nil {
			break
		}
		out[i].To = l.maps[out[i].Object].To
		out[i].Name, err = e.rowName(ctx, l, out[i].Object, sql.NullInt64{}, lines[i])
	}
	return out, err
}

// Landed is a row of a move and what became of it: the record it is here, how it landed, and
// why, where that is said.
type Landed struct {
	ID     string `json:"source_id"`
	Name   string `json:"name"`
	State  string `json:"state"`
	Record int64  `json:"record_id,omitempty"`
	Note   string `json:"note,omitempty"`
	Row    int64  `json:"row"`
}

// ImportRows are an object's rows of a move, in the file's order, after the row given, a
// hundred at a time: record by record, what came across. For an Admin.
func (e *Engine) ImportRows(ctx context.Context, v *Viewer, id int64, object string, after int64) ([]Landed, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return nil, err
	}
	l, err := e.loader(ctx, r)
	if err != nil {
		return nil, err
	}
	defer l.stage.Close()
	out := []Landed{}
	var lines []string
	var records []sql.NullInt64
	err = Each(ctx, l.stage, `SELECT id, source_id, state, record_id, note, content FROM import_row WHERE source_object = ? AND id > ? AND content <> '' ORDER BY id LIMIT 100`,
		[]any{object, after}, func(rows *sql.Rows) error {
			var x Landed
			var rec sql.NullInt64
			var content string
			err := rows.Scan(&x.Row, &x.ID, &x.State, &rec, &x.Note, &content)
			x.Record = rec.Int64
			out, lines, records = append(out, x), append(lines, content), append(records, rec)
			return err
		})
	for i := range out {
		if err != nil {
			break
		}
		out[i].Name, err = e.rowName(ctx, l, object, records[i], lines[i])
	}
	return out, err
}

// EmptyLink is a link a move left empty: the row it is on, the field here, and what it
// pointed at there, which didn't come.
type EmptyLink struct {
	Object string `json:"source_object"`
	ID     string `json:"source_id"`
	Name   string `json:"name"`
	Record int64  `json:"record_id,omitempty"`
	Field  string `json:"field"`
	To     string `json:"to"`
}

// ImportEmptyLinks are the links a move, or its trial, leaves empty, the first hundred: each
// row's link whose record didn't come, by its field and what it pointed at. It only reads. For
// an Admin.
func (e *Engine) ImportEmptyLinks(ctx context.Context, v *Viewer, id int64) ([]EmptyLink, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return nil, err
	}
	l, err := e.loader(ctx, r)
	if err != nil {
		return nil, err
	}
	defer l.stage.Close()
	type row struct {
		object, source, content string
		record                  sql.NullInt64
	}
	var rows []row
	if err := Each(ctx, l.stage, `SELECT source_object, source_id, content, record_id FROM import_row WHERE empty_lookups > 0 AND content <> '' ORDER BY id LIMIT 100`, nil, func(q *sql.Rows) error {
		var x row
		err := q.Scan(&x.object, &x.source, &x.content, &x.record)
		rows = append(rows, x)
		return err
	}); err != nil {
		return nil, err
	}
	out := []EmptyLink{}
	for _, x := range rows {
		om := l.maps[x.object]
		if om == nil {
			continue
		}
		var line bundle.Line
		if err := Unstage(x.content, &line); err != nil {
			return nil, err
		}
		so := SourceObject(&l.r.Manifest, om.Source)
		for _, fm := range om.Fields {
			f := target(l.c, om.To, fm.To)
			if f == nil || (om.To == "activity") != (f.Name == "on") || om.To != "activity" && (f.Type != "lookup" || f.Lookup == "*") {
				continue
			}
			text := cmp.Or(line.Refs[fm.Source], TextOf(line.Fields[fm.Source]))
			if text == "" {
				continue
			}
			var sf bundle.Field
			for _, y := range so.Fields {
				if y.Name == fm.Source {
					sf = y
				}
			}
			lookup := f
			if om.To == "activity" {
				lookup = &Field{Type: "lookup"}
			}
			to, coming, err := l.point(ctx, e.db, sf, lookup, text, true)
			if err != nil {
				return nil, err
			}
			if to != 0 || coming {
				continue
			}
			name, err := e.rowName(ctx, l, x.object, x.record, x.content)
			if err != nil {
				return nil, err
			}
			// A bundle's link names the object it points at, "Account:001X": what is said is its id there.
			pointed := text
			if before, after, ok := strings.Cut(text, ":"); ok && l.maps[before] != nil {
				pointed = after
			}
			out = append(out, EmptyLink{Object: x.object, ID: x.source, Name: name, Record: x.record.Int64, Field: f.Label, To: pointed})
		}
	}
	return out, nil
}
