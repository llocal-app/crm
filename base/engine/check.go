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
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/bundle"
	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/base/rich"
)

type Check struct {
	Line     string        `json:"line"`
	Trial    bool          `json:"is_trial,omitempty"`
	Total    int64         `json:"total"`
	Came     int64         `json:"came"`
	Records  int64         `json:"records"`
	Look     int64         `json:"look"`
	KeptBack int64         `json:"kept_back,omitempty"`
	LeftOut  int64         `json:"left_out,omitempty"`
	Differ   int64         `json:"differ"`
	Objects  []CheckObject `json:"objects"`
	Pipeline []StageSum    `json:"pipeline,omitempty"`
	Sums     []SumCheck    `json:"sums,omitempty"`
	Samples  []Sampled     `json:"samples,omitempty"`
	Owners   struct {
		Matched int64 `json:"matched"`
		Of      int64 `json:"of"`
	} `json:"owners"`
	Empty   int64        `json:"empty_lookups"`
	Touched int64        `json:"touched,omitempty"`
	Merged  []Noted      `json:"merged,omitempty"`
	Refused []Noted      `json:"refused,omitempty"`
	Left    []Noted      `json:"left,omitempty"`
	Remarks []string     `json:"remarks,omitempty"`
	Flows   []FlowComing `json:"flows,omitempty"`
	Outside []Outsider   `json:"outside,omitempty"`
	// Own is what the app counts for itself (Checks).
	Own     any       `json:"own,omitempty"`
	Changes []Changed `json:"changes,omitempty"`
	Changed int64     `json:"changed,omitempty"`
	// Here are records changed on both sides since they came: the fields named stay as they are here.
	Here      []Noted `json:"here,omitempty"`
	HereCount int64   `json:"here_count,omitempty"`
	At        string  `json:"checked_at"`
}

type Changed struct {
	Object string `json:"object"`
	Source string `json:"source"`
	ID     string `json:"source_id"`
	Record int64  `json:"record_id,omitempty"`
	Name   string `json:"name"`
	Fields []Pair `json:"fields"`
}

type CheckObject struct {
	Source      string `json:"source"`
	Object      string `json:"object"`
	Said        int64  `json:"said"`
	Rows        int64  `json:"rows"`
	Made        int64  `json:"made"`
	Updated     int64  `json:"updated"`
	Twice       int64  `json:"twice,omitempty"`
	TwiceJoined int64  `json:"twice_joined,omitempty"`
	Unchanged   int64  `json:"unchanged"`
	Merged      int64  `json:"merged"`
	Skipped     int64  `json:"skipped"`
	Refused     int64  `json:"refused"`
	Came        int64  `json:"came"`
	Look        int64  `json:"look"`
	Records     int64  `json:"records"`
}

type StageSum struct {
	Object string `json:"object"`
	Stage  string `json:"stage"`
	There  int64  `json:"there"`
	Here   int64  `json:"here"`
	Count  int64  `json:"count"`
}

type SumCheck struct {
	Object string `json:"object"`
	Field  string `json:"field"`
	Label  string `json:"label"`
	There  int64  `json:"there"`
	Here   int64  `json:"here"`
}

type Sampled struct {
	Object string `json:"object"`
	Source string `json:"source"`
	ID     string `json:"source_id"`
	Record int64  `json:"record_id"`
	Name   string `json:"name"`
	Fields []Pair `json:"fields"`
}

type Pair struct {
	Field   string `json:"field"`
	Label   string `json:"label"`
	Source  string `json:"source_field"`
	There   any    `json:"there"`
	Here    any    `json:"here"`
	Same    bool   `json:"is_same"`
	ThereID string `json:"there_id,omitempty"`
	Kept    bool   `json:"is_kept,omitempty"`
	Filled  bool   `json:"is_filled,omitempty"`
}

type Noted struct {
	Object string         `json:"object"`
	ID     string         `json:"source_id"`
	Record int64          `json:"record_id,omitempty"`
	Name   string         `json:"name,omitempty"`
	Link   string         `json:"link,omitempty"`
	Note   string         `json:"note"`
	To     string         `json:"to,omitempty"`
	Fields []string       `json:"fields,omitempty"`
	Values map[string]any `json:"values,omitempty"`
}

const samplesPer = 25

const newObject = "+"

const joinedMost = 500

func thousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0 && s[i-1] != '-'; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func (e *Engine) check(ctx context.Context, r *ImportRun, l *loader) (*Check, error) {
	ch := &Check{Trial: l.dry, KeptBack: r.Manifest.KeptBack, At: e.Stamp()}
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
		if l.dry && om != nil && om.Make {
			co.Object, co.Made = newObject, st["staged"]
		}
		if co.Object == "" {
			ch.Objects = append(ch.Objects, co)
			continue
		}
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
	if err := e.acts(ctx, r, l, ch); err != nil {
		return nil, err
	}
	if e.checks != nil {
		if ch.Own, err = e.checks(ctx, r, l.maps, l.stage); err != nil {
			return nil, err
		}
	}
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
	// What others rest on comes before them, so the first row refused is why.
	var order []string
	for _, om := range l.order {
		order = append(order, om.Source)
	}
	first, _ := json.Marshal(order)
	var sources []string
	for _, so := range r.Manifest.Objects {
		sources = append(sources, so.Name)
	}
	counted, _ := json.Marshal(sources)
	for _, list := range []struct {
		where string
		into  *[]Noted
		most  int
	}{{"state = 'refused'", &ch.Refused, 20}, {"state <> 'refused' AND lacks <> '[]'", &ch.Left, 20}, {"stays <> ''", &ch.Here, 50}, {"(state = 'merged' OR state = 'updated' AND note LIKE '" + twice + "%')", &ch.Merged, joinedMost}} {
		var records []sql.NullInt64
		var lines []string
		err := Each(ctx, l.stage, `SELECT source_object, source_id, note, record_id, content, wants, lacks, stays FROM import_row WHERE source_object IN (SELECT value FROM json_each(?)) AND `+list.where+` ORDER BY coalesce((SELECT key FROM json_each(?) WHERE value = source_object), 1e9), id LIMIT ?`, []any{string(counted), string(first), list.most}, func(rows *sql.Rows) error {
			var n Noted
			var rec sql.NullInt64
			var content, wants, lacks, stays string
			if err := rows.Scan(&n.Object, &n.ID, &n.Note, &rec, &content, &wants, &lacks, &stays); err != nil {
				return err
			}
			n.Record = rec.Int64
			if of := l.maps[n.Object]; list.into == &ch.Here && of != nil {
				n.Note = ""
				var named map[string]any
				json.Unmarshal([]byte(stays), &named)
				for _, name := range slices.Sorted(maps.Keys(named)) {
					n.Fields = append(n.Fields, l.c.ByName[of.To].byName[name].Label)
				}
			}
			if said := []string{}; list.into == &ch.Left && json.Unmarshal([]byte(lacks), &said) == nil {
				n.Note = strings.Join(said, " ")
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
			n := &(*list.into)[i]
			if n.Name, err = e.rowName(ctx, l, n.Object, records[i], lines[i]); err != nil {
				return nil, err
			}
			if name, link := l.calledThere(ctx, n.Object, lines[i]); link != "" {
				n.Name, n.Link = name, link
			}
		}
	}
	if err := l.stage.QueryRowContext(ctx, `SELECT coalesce(sum(json_array_length(lacks)), 0) FROM import_row WHERE state <> 'refused'`).Scan(&ch.LeftOut); err != nil {
		return nil, err
	}
	for _, remark := range e.remarks {
		ch.Remarks = append(ch.Remarks, remark(r, func(object string) (n int64) {
			for _, o := range ch.Objects {
				if o.Object == object {
					n += o.Made
				}
			}
			return n
		})...)
	}
	if err := Each(ctx, l.stage, `SELECT DISTINCT tbl, name, note FROM setup_left ORDER BY id LIMIT 20`, nil, func(rows *sql.Rows) error {
		n := Noted{}
		err := rows.Scan(&n.Object, &n.Name, &n.Note)
		n.Object, n.ID = "setup/"+n.Object, n.Name
		ch.Refused = append(ch.Refused, n)
		return err
	}); err != nil {
		return nil, err
	}
	if ch.Changes, err = e.changedRecords(ctx, l); err != nil {
		return nil, err
	}
	if err := l.stage.QueryRowContext(ctx, `SELECT coalesce(sum(changed <> ''), 0), coalesce(sum(stays <> ''), 0) FROM import_row`).Scan(&ch.Changed, &ch.HereCount); err != nil {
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
	if e.sheet != nil && (ch.Came < ch.Total || touched > 0) {
		ch.Line = cmp.Or(ch.first(e.Catalog().ByName[e.sheet.Object], verb), ch.Line)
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

// first says how much came of what a company moves for, and of all the rest apart.
func (ch *Check) first(o *Object, verb string) string {
	var total, came int64
	for _, co := range ch.Objects {
		if co.Object == o.Name {
			total, came = total+max(co.Said, co.Rows), came+co.Came
		}
	}
	if total == 0 {
		return ""
	}
	of := func(came, total int64, what string) string {
		if came == total {
			return fmt.Sprintf("%s%s", map[bool]string{true: "all "}[total > 1], Count(int(total), what))
		}
		return fmt.Sprintf("%s of %s", thousands(came), Count(int(total), what))
	}
	line := of(came, total, strings.ToLower(o.Label)) + " " + verb + " across"
	if rest := ch.Total - total; rest > 0 {
		line += ", and " + of(ch.Came-came, rest, "other record")
	}
	return strings.ToUpper(line[:1]) + line[1:] + "."
}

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
		return l.c.StageByID[int64(n)].Key
	case f.As() == "currency" && isID:
		return money(int64(n), l.c.Company.Digits)
	case f.As() == "decimal" && isID:
		return f.decimal(int64(n))
	case isID && n == float64(int64(n)):
		return int64(n)
	}
	return v
}

// touched is how many records that were here before the move changed.
func (e *Engine) touched(ctx context.Context, l *loader) (n int64, err error) {
	return n, e.db.QueryRowContext(ctx, `SELECT count(DISTINCT record_id) FROM import_changed WHERE import_run_id = ?1 AND now NOT IN ('{}', 'null') AND record_id NOT IN (SELECT record_id FROM external_ref WHERE import_run_id = ?1)`, l.r.ID).Scan(&n)
}

// calledThere is a line as somebody there knows it, where the system it is from says so.
func (l *loader) calledThere(ctx context.Context, object, content string) (name, link string) {
	v := l.e.vendor(l.r.Kind)
	var line bundle.Line
	if v == nil || v.Named == nil || Unstage(content, &line) != nil {
		return "", ""
	}
	return v.Named(l.r.Name, object, line, func(object, id string) (of bundle.Line) {
		var content string
		if l.stage.QueryRowContext(ctx, `SELECT content FROM import_row WHERE source_object = ? AND source_id = ?`, object, id).Scan(&content) == nil {
			Unstage(content, &of)
		}
		return of
	})
}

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
			there, here, counts := map[*Stage]int64{}, map[*Stage]int64{}, map[*Stage]int64{}
			for _, x := range rows {
				name, _ := c.shape(f, stage, given(x.line, *stage))
				if st := c.stageNamed(om.To, Str(name)); st != nil && !st.Over {
					n, _ := minor(TextOf(given(x.line, money[0])), c.Company.Digits)
					there[st] += n
					counts[st]++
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
					if s := c.StageByID[st.Int64]; s != nil && !s.Over {
						here[s] += n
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
					if st.Over || there[st] == 0 && here[st] == 0 {
						continue
					}
					ch.Pipeline = append(ch.Pipeline, StageSum{Object: om.To, Stage: st.Name, There: there[st], Here: here[st], Count: counts[st]})
					if there[st] != here[st] {
						ch.Differ++
					}
				}
			}
		}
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
		if c.held(o, f) != "" {
			continue
		}
		raw, ref := given(line, fm), line.Refs[fm.Source]
		p := Pair{Field: f.Name, Label: f.Label, Source: fm.Source, There: raw, Here: got[f.Name]}
		var want any
		if f.Target != nil && f.Target.Name == "user" {
			if err := l.personPair(ctx, &p, f, record, cmp.Or(ref, TextOf(raw)), got); err != nil {
				return nil, err
			}
			p.Kept = !p.Same && here && got[f.Name] != nil
			s.Fields = append(s.Fields, p)
			continue
		}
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
		} else if f.Of != nil {
			var sf bundle.Field
			for _, x := range so.Fields {
				if x.Name == fm.Source {
					sf = x
				}
			}
			p.There, p.Here = cmp.Or(ref, TextOf(raw)), got[f.Name+".name"]
			if want, _, _, err = l.pointMany(ctx, e.db, sf, f, p.There.(string), true); err != nil {
				return nil, err
			}
			got[f.Name], _ = c.parse(f, got[f.Name], true)
		} else if f.Name == "_name" {
			want, p.Here = TextOf(raw), got[o.name.Name]
		} else if f.Type == "rich_text" {
			if text := l.prose(ctx, e.db, TextOf(raw), true); strings.TrimSpace(text) != "" {
				doc, err := rich.From(strings.TrimSpace(text))
				if err != nil {
					return nil, err
				}
				called, err := names(ctx, e.db, doc)
				if err != nil {
					return nil, err
				}
				want = doc.Markdown(called)
			}
		} else if v, err := c.shape(f, &maps[i], raw); err == nil && v != nil {
			if want, _ = c.Value(f, v, false); f.As() == "decimal" {
				want = Shown(f, want)
			}
		}
		have := got[f.Name]
		if f.Name == "_name" {
			have = p.Here
		}
		if f.As() == "checkbox" {
			want, have = truth(want), truth(have)
		} else if list, ok := have.([]string); ok {
			have = strings.Join(list, ";")
		}
		p.Same = Same(want, have) || fmt.Sprint(want) == fmt.Sprint(have) || f == o.name && e.landings[om.To].Apart && apartFrom(Str(have), Str(want))
		if f.As() == "currency" {
			p.Here = money(have, c.Company.Digits)
		}
		if f.Type == "stage" {
			p.Here = got[f.Name+".name"]
		}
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
	if who := cmp.Or(line.Owner, ownerValue(om, &staged{line: line})); who != "" && o.Kind == "record" {
		p := Pair{Field: "owner_id", Label: c.ByName["record"].byName["owner_id"].Label, Source: "owner"}
		if err := l.personPair(ctx, &p, l.owner, record, who, got); err != nil {
			return nil, err
		}
		p.Kept = !p.Same && here && got["owner_id"] != nil
		s.Fields = append(s.Fields, p)
	}
	return s, nil
}

func (l *loader) personPair(ctx context.Context, p *Pair, f *Field, record int64, who string, got map[string]any) error {
	here, _ := got[f.Name].(int64)
	if p.Here = got[f.Name+".name"]; who == "" {
		p.There, p.Same = nil, here == 0
		return nil
	}
	p.There = who
	for _, u := range l.r.Manifest.Users {
		if u.ID == who {
			p.There = cmp.Or(u.Name, u.Email, who)
		}
	}
	if want := l.users[who]; want != 0 {
		p.Same = here == want
		return nil
	}
	var waits, name, email, place sql.NullString
	err := l.e.db.QueryRowContext(ctx, `SELECT (SELECT so.name FROM pending_user p JOIN source_owner so ON so.id = p.source_owner_id WHERE p.record_id = ? AND p.field_id = ?),
		(SELECT name FROM _user WHERE id = ?3), (SELECT email FROM _user WHERE id = ?3), (SELECT llocal_id FROM _user WHERE id = ?3)`, record, f.ID, here).Scan(&waits, &name, &email, &place)
	if waits.Valid {
		p.Here, p.Same = waits.String, true
	} else {
		p.Same = here != 0 && (strings.EqualFold(email.String, who) || strings.EqualFold(name.String, who) || place.String == placeOf+l.r.Source+":"+who)
	}
	return err
}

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
	return nil, Refusing(404, i18n.T("check.none", "This import has no check yet: it comes once a trial or the move has run."))
}

func (e *Engine) CheckImport(ctx context.Context, v *Viewer, id int64) (*Check, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return nil, err
	}
	if r.State != "done" {
		return nil, Refusing(409, i18n.T("check.not_loaded", "Only a move that has loaded is checked again."))
	}
	if _, err := os.Stat(e.importAbs(id, "db")); err != nil {
		return nil, Refusing(400, i18n.T("check.too_late", "This move can no longer be counted again: what it was read into is removed a week after it ends. The check stands as it was counted then."))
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

func (e *Engine) ImportRefused(ctx context.Context, v *Viewer, id int64, w io.Writer) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return err
	}
	db, err := e.Staging(id, false)
	if err != nil {
		return err
	}
	defer db.Close()
	l, names := &loader{e: e, r: r, stage: db}, e.vendor(r.Kind) != nil && e.vendor(r.Kind).Named != nil
	out := csv.NewWriter(w)
	out.Write(map[bool][]string{true: {"object", "name", "link", "why"}, false: {"object", "id", "why"}}[names])
	rows, err := Table(ctx, db, `SELECT source_object, source_id, note, content, lacks FROM import_row WHERE state = 'refused' OR ? AND lacks <> '[]' ORDER BY id`, names)
	for _, row := range rows {
		cells := []string{Str(row["source_object"]), Str(row["source_id"]), Str(row["note"])}
		if said := []string{}; names {
			json.Unmarshal([]byte(Str(row["lacks"])), &said)
			name, link := l.calledThere(ctx, cells[0], Str(row["content"]))
			cells = []string{cells[0], cmp.Or(name, cells[1]), link, cmp.Or(strings.Join(said, " "), cells[2])}
		}
		for i, cell := range cells {
			if cell != "" && strings.ContainsRune("=+-@\t\r", rune(cell[0])) {
				cells[i] = "'" + cell
			}
		}
		out.Write(cells)
	}
	out.Flush()
	return CmpErr(err, out.Error())
}

func truth(v any) bool { return v == true || v == int64(1) }

func (e *Engine) RetryImportRow(ctx context.Context, v *Viewer, id int64, object, sourceID string, set map[string]any) (*Check, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	r, err := e.RunOf(ctx, id)
	if err != nil {
		return nil, err
	}
	if r.State != "ready" && r.State != "done" || r.Undoing {
		return nil, Refusing(409, i18n.T("import.row_later", "A row is tried again after a trial or the move, not now."))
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
		return nil, Refusing(404, i18n.T("import.no_row", "There's no such row in this import."))
	} else if err != nil {
		return nil, err
	}
	if state != "refused" || content == "" {
		return nil, Refusing(409, i18n.T("import.row_fine", "That row isn't refused: there is nothing to put right."))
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
	err = Each(ctx, l.stage, `SELECT source_object, source_id, content FROM import_row WHERE json_extract(nullif(content, ''), '$.owner') = ? ORDER BY id LIMIT 100`, []any{person}, func(rows *sql.Rows) error {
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

type Landed struct {
	ID     string `json:"source_id"`
	Name   string `json:"name"`
	State  string `json:"state"`
	Record int64  `json:"record_id,omitempty"`
	Note   string `json:"note,omitempty"`
	Row    int64  `json:"row"`
}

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

type EmptyLink struct {
	Object string `json:"source_object"`
	ID     string `json:"source_id"`
	Name   string `json:"name"`
	Record int64  `json:"record_id,omitempty"`
	Field  string `json:"field"`
	To     string `json:"to"`
}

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
			pointed := text
			if before, after, ok := strings.Cut(text, ":"); ok && l.maps[before] != nil {
				pointed = after
			}
			out = append(out, EmptyLink{Object: x.object, ID: x.source, Name: name, Record: x.record.Int64, Field: f.Label, To: pointed})
		}
	}
	return out, nil
}
