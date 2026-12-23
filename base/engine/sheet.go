package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/bundle"
	"github.com/llocal-app/crm/base/i18n"
)

// Sheet is how an app reads a spreadsheet whose rows are one of its objects. A row is written out as the records it
// tells of, itself and what stands beside it, and those come in as a bundle's do.
type Sheet struct {
	// Object is what the rows of a sheet are when its name doesn't say.
	Object string
	// IDs are the headers of a row's own id, in small letters, the best first.
	IDs []string
	// Keyed says a header of ids holds the app's own, as they are everywhere: whatever file such a row comes in, it is that one.
	Keyed func(header string) bool
	// Called is a header's own name, where a system writes more around it.
	Called func(header string) string
	// Needs are the fields somebody must fill, by what the columns fill: Spread sees to every other.
	Needs func(fills map[string]string) []string
	// Beside is what a column may fill that is no field of the object, each named "@…". A name that ends in ":" takes
	// what follows it, "@out:" being "@out:Blocks" and "@out:Clones", and Each says what there is to follow it.
	Beside []*Field
	Each   func(ctx context.Context, q Queryer) (map[string][]string, error)
	// Reads is what a column of this header fills: "" when its name must say, "-" for one to leave out.
	Reads  func(header string) string
	Spread func(ctx context.Context, r *Row) error
	// Places are the records here a sheet's rows are in that may have fields and stages of their own, 0 being none: every row's,
	// or those of the rows whose column says one value.
	Places func(ctx context.Context, q Queryer, staged *sql.DB, source string, fills map[string]string, column, value string) ([]int64, error)
}

const leftOut = "-"

func (e *Engine) Sheet(s Sheet) { e.sheet = &s }

func (c *Catalog) spreads(to string) bool { return c.sheet != nil && c.sheet.Object == to }

func (c *Catalog) beside(name string) *Field {
	for _, f := range c.sheet.Beside {
		if f.Name == name {
			return f
		}
		if after, ok := strings.CutPrefix(name, f.Name); ok && after != "" && strings.HasSuffix(f.Name, ":") {
			like := *f
			like.Name, like.Label = name, f.Label+" "+after
			return &like
		}
	}
	return nil
}

func (e *Engine) besides(ctx context.Context) ([]*Field, error) {
	if e.sheet == nil {
		return nil, nil
	}
	each, err := e.sheet.Each(ctx, e.db)
	var out []*Field
	for _, f := range e.sheet.Beside {
		if !strings.HasSuffix(f.Name, ":") {
			out = append(out, f)
		}
		for _, after := range each[f.Name] {
			out = append(out, e.Catalog().beside(f.Name+after))
		}
	}
	return out, err
}

// Row is one row of a sheet, its cells under what each fills here.
type Row struct {
	bundle.How
	Line   bundle.Line
	Number int64
	cells  map[string][]string
	order  []string
	fills  map[string]string
	made   []spread
	unread []string
	people map[string]bundle.User
}

// Unread says of a cell that it couldn't be read, so what it fills stays empty.
func (r *Row) Unread(why i18n.Msg) { r.unread = append(r.unread, why.String()) }

type spread struct {
	object string
	line   bundle.Line
}

// All is every value given for what a column fills, in the columns' order.
func (r *Row) All(to string) []string { return r.cells[to] }

func (r *Row) One(to string) string {
	if all := r.cells[to]; len(all) > 0 {
		return all[0]
	}
	return ""
}

// Fills are what the row's columns fill, in their order.
func (r *Row) Fills() []string { return r.order }

// By is the header of the column that fills this, "@id" being the row's own id.
func (r *Row) By(to string) string { return r.fills[to] }

// Is writes the row out as a record of an object, its fields and refs under their names here. One whose id was written
// before is that one.
func (r *Row) Is(object string, l bundle.Line) { r.made = append(r.made, spread{object, l}) }

// Person says who an id is, and gives it back.
func (r *Row) Person(u bundle.User) string {
	if u.ID == "" {
		return ""
	}
	if was := r.people[u.ID]; was.Name == "" || was.Name == was.ID && u.Name != "" {
		r.people[u.ID] = u
	}
	return u.ID
}

func (om *ObjectMap) fills(so *bundle.Object) map[string]string {
	out := map[string]string{}
	for _, fm := range om.Fields {
		if fm.To != "" && out[fm.To] == "" {
			out[fm.To] = fm.Source
		}
	}
	if i := slices.IndexFunc(so.Fields, func(f bundle.Field) bool { return f.ID }); i >= 0 {
		out["@id"] = so.Fields[i].Name
	}
	return out
}

// ownFields has the columns at these places fill a field that is a place's own, where rows are in it and it goes by their name.
func (e *Engine) ownFields(ctx context.Context, c *Catalog, r *ImportRun, om *ObjectMap, at []int) error {
	if r.Kind != "spreadsheet" || !c.spreads(om.To) || c.sheet.Places == nil {
		return nil
	}
	var in []int64
	for _, i := range at {
		fm := &om.Fields[i]
		for _, f := range c.targets(om.To) {
			if !fm.Make || f.Place == nil || !strings.EqualFold(f.Short, fm.Label) {
				continue
			}
			if in == nil {
				db, err := e.Staging(r.ID, false)
				if err != nil {
					return err
				}
				in, err = c.sheet.Places(ctx, e.db, db, om.Source, om.fills(SourceObject(&r.Manifest, om.Source)), "", "")
				if db.Close(); err != nil {
					return err
				}
			}
			if slices.Contains(in, f.Place.ID) {
				fm.To, fm.Make = f.Name, false
			}
		}
	}
	return nil
}

// ownStages leaves out the stages that every row at one has of its place's own: nothing is chosen or made for those.
func (e *Engine) ownStages(ctx context.Context, c *Catalog, staged *sql.DB, om *ObjectMap, fm *FieldMap, so *bundle.Object, seen []string) (out []string, err error) {
	for _, v := range seen {
		own, in := map[int64]bool{}, []int64{0}
		for _, p := range c.Pipelines {
			for _, st := range p.Stages {
				if p.Object == om.To && st.Place != nil && strings.EqualFold(st.Name, v) {
					own[st.Place.ID] = true
				}
			}
		}
		if len(own) > 0 && fm.Values[v] == "" && c.spreads(om.To) && c.sheet.Places != nil {
			if in, err = c.sheet.Places(ctx, e.db, staged, om.Source, om.fills(so), fm.Source, v); err != nil {
				return nil, err
			}
		}
		if slices.ContainsFunc(in, func(id int64) bool { return !own[id] }) {
			out = append(out, v)
		}
	}
	return out, nil
}

const spreadAt = "/"

func (l *loader) spreading() *ObjectMap {
	if l.r.Kind != "spreadsheet" {
		return nil
	}
	i := slices.IndexFunc(l.order, func(om *ObjectMap) bool { return l.c.spreads(om.To) && !strings.Contains(om.Source, spreadAt) })
	if i < 0 {
		return nil
	}
	return l.order[i]
}

func (l *loader) spread(ctx context.Context, om *ObjectMap, after int64, until time.Time) (int64, bool, error) {
	if after == 0 {
		if _, err := l.stage.ExecContext(ctx, `DELETE FROM import_row WHERE source_object LIKE ? || '/%'`, om.Source); err != nil {
			return 0, false, err
		}
		if _, err := l.stage.ExecContext(ctx, `INSERT INTO import_row (source_object, source_id, content, state, note) SELECT ?, source_id, '', state, note FROM import_row WHERE source_object = ? AND content = ''`,
			om.Source+spreadAt+om.To, om.Source); err != nil {
			return 0, false, err
		}
		l.r.Summary.Spread, l.r.Summary.IsSpread = []bundle.Object{}, false
		l.derived(om, om.To)
	}
	people := map[string]bundle.User{}
	for _, u := range l.r.Manifest.Users {
		people[u.ID] = u
	}
	known := len(people)
	tx, err := l.stage.BeginTx(ctx, nil)
	if err != nil {
		return after, false, err
	}
	defer tx.Rollback()
	done := false
	for !done && time.Now().Before(until) {
		rows := []*Row{}
		err := Each(ctx, tx, `SELECT id, content FROM import_row WHERE source_object = ? AND id > ? AND content <> '' ORDER BY id LIMIT 100`, []any{om.Source, after}, func(q *sql.Rows) error {
			r := &Row{How: l.how(), people: people, cells: map[string][]string{}}
			var content string
			if err := q.Scan(&r.Number, &content); err != nil {
				return err
			}
			rows = append(rows, r)
			return Unstage(content, &r.Line)
		})
		if err != nil {
			return after, false, err
		}
		done = len(rows) == 0
		for _, r := range rows {
			if err := l.told(ctx, tx, om, r); err != nil {
				return after, false, err
			}
			after = r.Number
		}
	}
	if len(people) > known {
		had := map[string]bool{}
		for _, u := range l.r.Manifest.Users {
			had[u.ID] = true
		}
		for id, u := range people {
			if !had[id] {
				l.r.Manifest.Users = append(l.r.Manifest.Users, u)
			}
		}
		slices.SortFunc(l.r.Manifest.Users, func(a, b bundle.User) int { return strings.Compare(a.Name+a.ID, b.Name+b.ID) })
	}
	if err := tx.Commit(); err != nil {
		return after, false, err
	}
	l.r.Summary.IsSpread = done
	manifest, _ := json.Marshal(l.r.Manifest)
	summary, _ := json.Marshal(l.r.Summary)
	_, err = l.e.db.ExecContext(ctx, `UPDATE import_run SET manifest = ?, summary = ? WHERE id = ?`, string(manifest), string(summary), l.r.ID)
	return after, done, err
}

func (l *loader) told(ctx context.Context, tx *sql.Tx, om *ObjectMap, r *Row) error {
	for _, fm := range om.Fields {
		if fm.To == "" || fm.Make {
			continue
		}
		for _, cell := range texts(r.Line.Fields[fm.Source]) {
			if r.cells[fm.To] == nil {
				r.order = append(r.order, fm.To)
			}
			if to := fm.Values[cell]; to != "" && to != newStage {
				cell = to
			}
			r.cells[fm.To] = append(r.cells[fm.To], cell)
		}
	}
	r.fills = om.fills(SourceObject(&l.r.Manifest, om.Source))
	for to, given := range om.Defaults {
		if r.cells[to] == nil {
			r.cells[to], r.order = []string{given}, append(r.order, to)
		}
	}
	err := l.c.sheet.Spread(ctx, r)
	var refusal *Error
	if errors.As(err, &refusal) {
		_, err = tx.ExecContext(ctx, `INSERT INTO import_row (source_object, source_id, content, state, note) VALUES (?, ?, '', 'refused', ?) ON CONFLICT DO NOTHING`, om.Source+spreadAt+om.To, r.Line.ID, refusal.Error())
		return err
	} else if err != nil {
		return err
	}
	for _, s := range r.made {
		if s.object == om.To && len(r.unread) > 0 {
			s.line.Fields[Unread] = r.unread
		}
		so := l.derived(om, s.object)
		for _, name := range slices.Sorted(maps.Keys(s.line.Fields)) {
			l.carries(so, om, s.object, name)
		}
		for _, name := range slices.Sorted(maps.Keys(s.line.Refs)) {
			to := s.line.Refs[name]
			l.carries(so, om, s.object, name)
			if object, id, ok := strings.Cut(to, ":"); ok && name == "on" {
				s.line.Refs[name] = om.Source + spreadAt + object + ":" + id
			}
		}
		raw, _ := json.Marshal(s.line)
		res, err := tx.ExecContext(ctx, `INSERT INTO import_row (source_object, source_id, content) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, so.Name, s.line.ID, string(raw))
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		so.Count += n
		for _, also := range s.line.Also {
			if _, err := tx.ExecContext(ctx, `INSERT INTO import_also (source_object, also, source_id) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, so.Name, also, s.line.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

func (l *loader) derived(om *ObjectMap, object string) *bundle.Object {
	name := om.Source + spreadAt + object
	for i := range l.r.Summary.Spread {
		if l.r.Summary.Spread[i].Name == name {
			return &l.r.Summary.Spread[i]
		}
	}
	so := bundle.Object{Name: name, Becomes: object}
	if o := l.c.ByName[object]; o != nil {
		so.Label, so.Plural = o.Label, o.Plural
	}
	l.r.Summary.Spread = append(l.r.Summary.Spread, so)
	return &l.r.Summary.Spread[len(l.r.Summary.Spread)-1]
}

func (l *loader) carries(so *bundle.Object, om *ObjectMap, object, name string) {
	if strings.HasPrefix(name, "_") || slices.ContainsFunc(so.Fields, func(f bundle.Field) bool { return f.Name == name }) {
		return
	}
	f := target(l.c, object, name)
	bf := bundle.Field{Name: name, Label: f.Label, Type: f.As()}
	if object == "activity" && name == "body" {
		bf.Type = "rich_text"
	}
	switch to := cmp.Or(f.Target, f.Of); {
	case f.Lookup == "*":
		bf.Lookup = "*"
	case to != nil && to.Kind != "kit":
		bf.Lookup = om.Source + spreadAt + to.Name
	case to != nil:
		bf.Lookup = to.Name
	}
	so.Fields = append(so.Fields, bf)
}

func (l *loader) spreadMaps(om *ObjectMap) []*ObjectMap {
	var out []*ObjectMap
	for _, so := range l.r.Summary.Spread {
		if !strings.HasPrefix(so.Name, om.Source+spreadAt) {
			continue
		}
		as := &ObjectMap{Source: so.Name, To: so.Becomes, Label: so.Label, Spread: true}
		if so.Becomes == om.To {
			as.Duplicates, as.Fill = om.Duplicates, om.Fill
		}
		for _, f := range so.Fields {
			as.Fields = append(as.Fields, FieldMap{Source: f.Name, To: f.Name})
		}
		out = append(out, as)
	}
	return out
}

func texts(raw any) []string {
	if list, ok := raw.([]any); ok {
		var out []string
		for _, one := range list {
			out = append(out, texts(one)...)
		}
		return out
	}
	if text := TextOf(raw); text != "" {
		return []string{text}
	}
	return nil
}
