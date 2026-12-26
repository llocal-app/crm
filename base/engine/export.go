package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/llocal-app/crm/base/bundle"
	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/base/rich"
)

// Portion is the part of an app's records a bundle holds, where it isn't every one: what the filters find, with what was
// said on it, and of everything else only what those point at.
type Portion struct {
	Source, Name string
	Of           map[string][]Filter
	// Blank leaves out what the records went through, what was said, and whoever had them or is named in them, to begin again from.
	Blank bool
	// Here says a blank one stays in this company, whose people what it holds of Setup may go on naming.
	Here bool
	// Lacks are the fields left out, by object. Setup are the only tables of Setup taken, where it names any, and Row settles
	// each of their rows, as it is here, before it leaves.
	Lacks map[string][]string
	Setup []string
	Row   func(table string, row map[string]any) error
	// Only are, by table and in SQL, the rows taken of what is part of a record, where not all of them are.
	Only map[string]string
	// Whole takes what is kept from whoever takes it too, as ExportWhole does.
	Whole bool
}

type exporter struct {
	e      *Engine
	ctx    context.Context
	v      *Viewer
	c      *Catalog
	out    writer
	part   *Portion
	whole  bool
	m      bundle.Manifest
	chosen []int64
	wanted map[string]map[int64]bool
	people map[int64]bool
	teams  map[int64]bool
}

// Export writes every record the viewer reads, as a bundle or as a sheet an object.
func (e *Engine) Export(ctx context.Context, v *Viewer, w io.Writer, sheets bool) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	return e.export(ctx, v, w, sheets, nil, false)
}

// ExportWhole is a bundle with what is kept from the Admin who takes it too. The audit trail says they did.
func (e *Engine) ExportWhole(ctx context.Context, v *Viewer, w io.Writer) error {
	if err := e.takes(ctx, v, e.Catalog().Company.Name); err != nil {
		return err
	}
	return e.export(ctx, v, w, false, nil, true)
}

func (e *Engine) takes(ctx context.Context, v *Viewer, what string) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	return e.Write(ctx, v, func(w *Work) error {
		return w.Audit("export", "made", what, map[string]any{"with": "what is kept from them"})
	})
}

// KeptFrom is how many notes and records an export leaves out, being kept from the Admin who asks.
func (e *Engine) KeptFrom(ctx context.Context, v *Viewer) (int64, error) {
	if err := OnlyAdmin(v); err != nil {
		return 0, err
	}
	x := &exporter{e: e, ctx: ctx, v: v, c: e.Catalog()}
	return x.keptBack()
}

func (e *Engine) ExportPortion(ctx context.Context, v *Viewer, w io.Writer, p Portion) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	if p.Whole {
		if err := e.takes(ctx, v, p.Name); err != nil {
			return err
		}
	}
	return e.export(ctx, v, w, false, &p, p.Whole)
}

func (e *Engine) export(ctx context.Context, v *Viewer, w io.Writer, sheets bool, part *Portion, whole bool) error {
	c := e.Catalog()
	host := "local"
	if u, err := url.Parse(e.URL); err == nil && u.Host != "" {
		host = u.Host
	}
	x := &exporter{e: e, ctx: ctx, v: v, c: c, part: part, whole: whole, wanted: map[string]map[int64]bool{}, people: map[int64]bool{}, teams: map[int64]bool{},
		m: bundle.Manifest{Source: e.App + ":" + host, Name: cmp.Or(c.Company.Name, strings.ToUpper(e.App)), At: e.Stamp(), Currency: c.Company.Currency}}
	if part != nil {
		x.m.Source, x.m.Name = part.Source, part.Name
	}
	if sheets {
		x.out = &sheetWriter{s: bundle.NewCSVs(w, e.Now())}
	} else {
		x.out = &bundleWriter{b: bundle.NewWriter(w, e.Now())}
	}
	var after []*Object
	for _, o := range c.Objects {
		if !o.Stored() || o.RemovedAt != "" {
			continue
		}
		if part != nil && part.Of[o.Name] == nil {
			after = append(after, o)
		} else if err := x.records(o); err != nil {
			return err
		}
	}
	if part == nil || !part.Blank {
		if err := x.items(); err != nil {
			return err
		}
		if err := x.files(sheets); err != nil {
			return err
		}
	}
	if b, ok := x.out.(*bundleWriter); ok {
		if err := x.setup(b.b); err != nil {
			return err
		}
	}
	// What others point at comes once all of them have said what they do.
	for len(after) > 0 {
		at := max(0, slices.IndexFunc(after, func(o *Object) bool {
			return !slices.ContainsFunc(c.Pointing(o), func(p PointingField) bool { return p.Field.Object != o && slices.Contains(after, p.Field.Object) })
		}))
		o := after[at]
		if after = slices.Delete(after, at, at+1); len(x.wanted[o.Name]) == 0 {
			continue
		}
		if err := x.records(o); err != nil {
			return err
		}
	}
	for _, p := range c.Pipelines {
		if part != nil && part.Of[p.Object] == nil {
			continue
		}
		pl := bundle.Pipeline{Object: p.Object, Name: p.Name}
		for _, f := range c.ByName[p.Object].Fields {
			if f.Type == "stage" {
				pl.Field = f.Name
			}
		}
		for _, st := range p.Stages {
			if part == nil || x.wanted["stage"][st.ID] {
				pl.Stages = append(pl.Stages, bundle.Stage{Name: st.Key, Category: st.Category, Probability: st.Probability})
			}
		}
		x.m.Pipelines = append(x.m.Pipelines, pl)
	}
	if err := x.known(); err != nil {
		return err
	}
	if !whole && (part == nil || !part.Blank) {
		left, err := x.keptBack()
		if err != nil {
			return err
		}
		x.m.KeptBack = left
	}
	return x.out.close(x.m)
}

func (x *exporter) known() error {
	if x.part != nil && x.part.Blank {
		return nil
	}
	err := Each(x.ctx, x.e.db, `SELECT id, name, email FROM _user ORDER BY id`, nil, func(rows *sql.Rows) error {
		var u bundle.User
		var id int64
		err := rows.Scan(&id, &u.Name, &u.Email)
		if u.ID = fmt.Sprint(id); x.part == nil || x.people[id] {
			x.m.Users = append(x.m.Users, u)
		}
		return err
	})
	if err != nil {
		return err
	}
	return Each(x.ctx, x.e.db, `SELECT id, name FROM _group WHERE gone_at IS NULL ORDER BY id`, nil, func(rows *sql.Rows) error {
		u := bundle.User{Team: true}
		var id int64
		err := rows.Scan(&id, &u.Name)
		if u.ID = teamID(id); x.teams[id] {
			x.m.Users = append(x.m.Users, u)
		}
		return err
	})
}

func teamID(id int64) string { return fmt.Sprint("team-", id) }

func (x *exporter) person(v any) string {
	if v == nil {
		return ""
	}
	x.people[Num(v)] = true
	return fmt.Sprint(v)
}

func (x *exporter) team(v any) string {
	if v == nil {
		return ""
	}
	x.teams[Num(v)] = true
	return teamID(Num(v))
}

func (x *exporter) wants(table string, id int64) {
	if x.wanted[table] == nil {
		x.wanted[table] = map[int64]bool{}
	}
	x.wanted[table][id] = true
}

func ExportObject(c *Catalog, o *Object) (bundle.Object, []*Field) {
	so := bundle.Object{Name: o.Name, Label: o.Label, Plural: o.Plural, Becomes: o.Name, Custom: o.Custom}
	var fields []*Field
	for _, f := range o.Fields {
		if f.Type == "formula" && f.Custom {
			so.Formulas = append(so.Formulas, bundle.Formula{Name: f.Name, Label: f.Label, Help: f.Help, Gives: f.FormulaType, Formula: f.Formula})
		}
		if f.Column == "" || f.Object.Name == "record" || f.Type == "formula" || f.Type == "rank" || f.Rollup != nil && f.manual == nil ||
			slices.ContainsFunc(o.Fields, func(x *Field) bool { return x.manual == f }) {
			continue
		}
		bf := bundle.Field{Name: f.Name, Label: f.Label, Type: f.As(), Required: f.Required, Custom: f.Custom}
		if f.Custom {
			bf.Kind, bf.Help = f.Kind, f.Help
		}
		switch f.Type {
		case "auto_number":
			bf.Type = "text"
		case "lookup", "multi_lookup":
			bf.Lookup = f.Lookup
			if cmp.Or(f.Target, f.Of).Kind == "base" {
				bf.Lookup = "*"
			}
		}
		if held := c.held(o, f); held != "" {
			bf.Type, bf.Lookup = "lookup", setupAt+held
		}
		for _, v := range f.Values {
			if bf.Values = append(bf.Values, v.Value); v.Parent != "" {
				if bf.Under == nil {
					bf.Under = map[string]string{}
				}
				bf.Under[v.Value] = v.Parent
			}
			if look := (bundle.Look{Label: v.Label, Color: v.Color, Meaning: v.Meaning, Default: v.Default}); look != (bundle.Look{Label: v.unnamed()}) {
				if bf.Looks == nil {
					bf.Looks = map[string]bundle.Look{}
				}
				bf.Looks[v.Value] = look
			}
		}
		so.Fields, fields = append(so.Fields, bf), append(fields, f)
	}
	return so, fields
}

type writer interface {
	object(o bundle.Object) error
	line(o bundle.Object, l bundle.Line) error
	file(name string, body io.Reader) error
	close(m bundle.Manifest) error
}

type bundleWriter struct{ b *bundle.Writer }

func (w *bundleWriter) object(o bundle.Object) error              { return w.b.Object(o.Name) }
func (w *bundleWriter) line(_ bundle.Object, l bundle.Line) error { return w.b.Line(l) }
func (w *bundleWriter) file(name string, body io.Reader) error    { return w.b.File(name, body) }
func (w *bundleWriter) close(m bundle.Manifest) error             { return w.b.Close(m) }

type sheetWriter struct{ s *bundle.CSVs }

func (w *sheetWriter) object(o bundle.Object) error {
	headers := []string{"id"}
	for _, f := range o.Fields {
		headers = append(headers, f.Name)
	}
	return w.s.Sheet(o.Name, append(headers, "owner", "created_by", "created_at", "updated_at"))
}

func (w *sheetWriter) line(o bundle.Object, l bundle.Line) error {
	row := []any{l.ID}
	for _, f := range o.Fields {
		v := l.Fields[f.Name]
		if ref, ok := l.Refs[f.Name]; ok {
			v = ref
		}
		row = append(row, v)
	}
	return w.s.Row(append(row, l.Owner, l.CreatedBy, l.CreatedAt, l.UpdatedAt))
}

func (w *sheetWriter) file(string, io.Reader) error { return nil }
func (w *sheetWriter) close(bundle.Manifest) error  { return w.s.Close() }

const setupAt = "setup/"

func (x *exporter) records(o *Object) error {
	so, fields := ExportObject(x.c, o)
	if p := x.part; p != nil {
		left := func(f *Field) bool { return slices.Contains(p.Lacks[o.Name], f.Name) }
		went := func(f *Field) bool {
			to := cmp.Or(f.Target, f.Of)
			return p.Blank && (f.Type == "stage" || to != nil && to.Kind == "kit")
		}
		// The stages and the company's own fields come along all the same, for what is set up with them.
		so.Fields = slices.DeleteFunc(so.Fields, func(bf bundle.Field) bool {
			f := o.byName[bf.Name]
			return left(f) || went(f) && f.Type != "stage" && !f.Custom
		})
		fields = slices.DeleteFunc(fields, func(f *Field) bool { return left(f) || went(f) })
	}
	if err := x.out.object(so); err != nil {
		return err
	}
	names := []string{"id", "created_at", "updated_at"}
	for _, f := range fields {
		names = append(names, f.Name)
	}
	if o.Kind == "record" {
		names = append(names, "owner_id", "owner_team_id")
	}
	// In its own order, which a load keeps: a record made goes last.
	by := "id"
	if f := o.ranked(); f != nil {
		by = f.Name
	}
	q := Query{Object: o.Name, Fields: names, Sort: []string{by}, Limit: 200, Every: true, whole: x.whole}
	var wanted []any
	next := func() (more bool) {
		some := wanted[:min(len(wanted), 1000)]
		wanted, q.After = wanted[len(some):], ""
		q.Filters = []Filter{{Field: "id", Op: "in", Value: some}}
		return len(some) > 0
	}
	if x.part != nil {
		if q.Filters = x.part.Of[o.Name]; q.Filters == nil {
			for _, id := range slices.Sorted(maps.Keys(x.wanted[o.Name])) {
				wanted = append(wanted, id)
			}
			next()
		}
	}
	for {
		page, err := x.e.List(x.ctx, x.v.InMarkdown(), q)
		if err != nil {
			return err
		}
		kinds, err := x.e.kinds(x.ctx, page.Records, fields)
		if err != nil {
			return err
		}
		lines, at := make([]bundle.Line, len(page.Records)), map[int64]*bundle.Line{}
		for i, r := range page.Records {
			l := &lines[i]
			*l = bundle.Line{ID: fmt.Sprint(r["id"]), Fields: map[string]any{}, Refs: map[string]string{}}
			at[Num(r["id"])] = l
			if x.part == nil || !x.part.Blank {
				l.Owner, l.CreatedAt, l.UpdatedAt = x.person(r["owner_id"]), Str(r["created_at"]), Str(r["updated_at"])
				if r["owner_team_id"] != nil {
					l.Fields["_team"] = x.team(r["owner_team_id"])
				}
			}
			if x.part != nil && x.part.Of[o.Name] != nil {
				x.chosen = append(x.chosen, Num(r["id"]))
			}
			for _, f := range fields {
				if text, isRef := x.ref(o, f, r[f.Name], kinds); isRef {
					// One left out is let be where it is brought in again: an emptied one says so.
					if emptied := r[f.Name] == nil && f.Of == nil && (x.part == nil || !x.part.Blank); text != "" || emptied {
						l.Refs[f.Name] = text
					}
				} else if v := x.value(f, r[f.Name]); v != nil {
					l.Fields[f.Name] = v
				}
			}
			if x.part != nil && x.part.Blank {
				nameless(l.Fields)
			} else {
				x.mentions(l.Fields)
			}
		}
		if err := x.beside(o, at); err != nil {
			return err
		}
		for _, l := range lines {
			if err := x.out.line(so, l); err != nil {
				return err
			}
			so.Count++
		}
		if q.After = page.Next; q.After == "" && !next() {
			x.m.Objects = append(x.m.Objects, so)
			return nil
		}
	}
}

func (x *exporter) ref(o *Object, f *Field, val any, kinds map[int64]string) (string, bool) {
	to := cmp.Or(f.Target, f.Of)
	if held := x.c.held(o, f); held != "" {
		if val == nil {
			return "", true
		}
		x.wants(held, WholeNum(val))
		return TextOf(val), true
	}
	if to == nil || f.Type == "stage" {
		return "", false
	}
	ids, _ := val.([]int64)
	if f.Of == nil && val != nil {
		ids = []int64{Num(val)}
	}
	var refs []string
	for _, id := range ids {
		switch to.Name {
		case "user":
			refs = append(refs, x.person(id))
		case "team":
			refs = append(refs, x.team(id))
		default:
			object := to.Name
			if to.Kind == "base" {
				object = kinds[id]
				refs = append(refs, object+":"+fmt.Sprint(id))
			} else {
				refs = append(refs, fmt.Sprint(id))
			}
			x.wants(object, id)
		}
	}
	return strings.Join(refs, ";"), true
}

func (x *exporter) value(f *Field, val any) any {
	switch {
	case val == nil:
		return nil
	case f.As() == "currency":
		return json.Number(money(val, x.c.Company.Digits).(string))
	case f.Type == "stage":
		if st := x.c.StageByID[Num(val)]; st != nil {
			x.wants("stage", st.ID)
			return st.Key
		}
		return nil
	}
	return val
}

var mentioned = regexp.MustCompile(`\]\(mention:(team-)?(\d+)\)`)

func nameless(fields map[string]any) {
	for name, v := range fields {
		if text, ok := v.(string); ok {
			fields[name] = foreign.ReplaceAllStringFunc(text, func(m string) string {
				if strings.HasPrefix(m, "[@") {
					return i18n.T("mention.someone", "someone").String()
				}
				return m
			})
		}
	}
}

func (x *exporter) mentions(fields map[string]any) {
	for _, v := range fields {
		text, _ := v.(string)
		for _, m := range mentioned.FindAllStringSubmatch(text, -1) {
			if id := WholeNum(m[2]); m[1] == "" {
				x.people[id] = true
			} else {
				x.teams[id] = true
			}
		}
	}
}

func (x *exporter) beside(o *Object, at map[int64]*bundle.Line) error {
	if len(at) == 0 || x.part != nil && x.part.Blank {
		return nil
	}
	ids := Ints(slices.Sorted(maps.Keys(at)))
	err := Each(x.ctx, x.e.db, fmt.Sprintf(`SELECT id, created_by FROM record WHERE id IN (%s)`, ids), nil, func(rows *sql.Rows) error {
		var record int64
		var by any
		err := rows.Scan(&record, &by)
		at[record].CreatedBy = x.person(by)
		return err
	})
	if err != nil {
		return err
	}
	err = Each(x.ctx, x.e.db, fmt.Sprintf(`SELECT record_id, user_id FROM follower WHERE record_id IN (%s) ORDER BY record_id, user_id`, ids), nil, func(rows *sql.Rows) error {
		var record, user int64
		err := rows.Scan(&record, &user)
		at[record].Followers = append(at[record].Followers, x.person(user))
		return err
	})
	if err != nil {
		return err
	}
	if sends := x.e.landings[o.Name].Sends; sends != nil {
		kept, err := sends(x.ctx, x.e.db, slices.Sorted(maps.Keys(at)))
		if err != nil {
			return err
		}
		for id, more := range kept {
			maps.Copy(at[id].Fields, more)
		}
	}
	return Each(x.ctx, x.e.db, fmt.Sprintf(`SELECT record_id, field_id, event, old_value, new_value, changed_at, changed_by, through FROM field_history WHERE record_id IN (%s) AND event <> 'bond' ORDER BY record_id, changed_at, id`, ids), nil, func(rows *sql.Rows) error {
		var record int64
		var field sql.NullInt64
		var event string
		var was, now, through sql.NullString
		var by any
		t := bundle.Turn{}
		if err := rows.Scan(&record, &field, &event, &was, &now, &t.At, &by, &through); err != nil {
			return err
		}
		t.By, t.Through = x.person(by), through.String
		if f := x.c.FieldByID[field.Int64]; f != nil {
			t.Field, t.From, t.To = f.Name, x.then(o, f, was.String), x.then(o, f, now.String)
		} else if field.Valid {
			return nil
		} else {
			t.Event, t.From, t.To = event, was.String, now.String
		}
		at[record].History = append(at[record].History, t)
		return nil
	})
}

func (x *exporter) then(o *Object, f *Field, held string) string {
	switch {
	case held == "":
		return ""
	case f.Type == "rich_text":
		doc := rich.Stored(held)
		called, err := x.e.NamesFor(x.ctx, x.v, doc)
		if err != nil {
			return ""
		}
		text := doc.Markdown(called)
		x.mentions(map[string]any{"": text})
		return text
	case f.Of != nil:
		var ids []int64
		for _, one := range strings.Split(held, ";") {
			ids = append(ids, WholeNum(one))
		}
		text, _ := x.ref(o, f, ids, nil)
		return text
	case f.Type == "lookup" && f.Lookup != "*":
		text, _ := x.ref(o, f, WholeNum(held), nil)
		return text
	case f.Type == "stage" || f.As() == "currency":
		return TextOf(x.value(f, WholeNum(held)))
	}
	return held
}

func (e *Engine) kinds(ctx context.Context, records []map[string]any, fields []*Field) (map[int64]string, error) {
	var ids []int64
	for _, r := range records {
		for _, f := range fields {
			if f.Type == "lookup" && f.Target.Kind == "base" && r[f.Name] != nil {
				ids = append(ids, Num(r[f.Name]))
			}
			if list, ok := r[f.Name].([]int64); ok && f.Of.Kind == "base" {
				ids = append(ids, list...)
			}
		}
	}
	out := map[int64]string{}
	if len(ids) == 0 {
		return out, nil
	}
	c := e.Catalog()
	err := Each(ctx, e.db, fmt.Sprintf(`SELECT id, object_id FROM record WHERE id IN (%s)`, Ints(ids)), nil, func(rows *sql.Rows) error {
		var id, kind int64
		err := rows.Scan(&id, &kind)
		out[id] = c.ByID[kind].Name
		return err
	})
	return out, err
}

func (x *exporter) heard(c string) string {
	return x.e.Select(x.c, x.v, x.c.ByName["record"], x.whole).audience(c)
}

func (x *exporter) keptBack() (left int64, err error) {
	on, args, err := x.on("SELECT l.record_id FROM conversation_link l WHERE l.conversation_id = c.id")
	if err != nil {
		return 0, err
	}
	if err := x.e.db.QueryRowContext(x.ctx, `SELECT count(*) FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE (`+x.heard("c")+`) IS NOT 1`+on, args...).Scan(&left); err != nil {
		return 0, err
	}
	for name := range x.e.scoped {
		o := x.c.ByName[name]
		if o == nil || !o.Stored() || x.part != nil && x.part.Of[name] == nil || x.e.Select(x.c, x.v, o, false).Allows(o, "r", ToRead) == "" {
			continue
		}
		q := Query{Object: name, Every: true}
		if x.part != nil {
			q.Filters = x.part.Of[name]
		}
		seen, err := x.e.Totals(x.ctx, x.v, q, nil, "")
		if err != nil {
			return 0, err
		}
		q.whole = true
		all, err := x.e.Totals(x.ctx, x.v, q, nil, "")
		if err != nil {
			return 0, err
		}
		left += all.Count - seen.Count
	}
	return left, nil
}

func (x *exporter) on(list string) (string, []any, error) {
	if x.part != nil {
		ids, _ := json.Marshal(x.chosen)
		return fmt.Sprintf(" AND EXISTS (SELECT 1 FROM record vr WHERE vr.id IN (%s) AND vr.id IN (SELECT value FROM json_each(:chosen)))", list), []any{sql.Named("chosen", string(ids))}, nil
	}
	s := x.e.Select(x.c, x.v, x.c.ByName["record"], false)
	may := s.Whichever("vr")
	if may == "1" {
		return "", nil, nil
	}
	return fmt.Sprintf(" AND EXISTS (SELECT 1 FROM record vr WHERE vr.id IN (%s) AND (%s) IS 1)", list, may), append(s.args, x.e.Params(x.c, x.v)...), nil
}

func (x *exporter) items() error {
	e, c := x.e, x.c
	so := ActivityObject()
	if err := x.out.object(so); err != nil {
		return err
	}
	reasons := e.talk.placed(e.talk.Moved...)
	on, args, err := x.on("SELECT l.record_id FROM conversation_link l WHERE l.conversation_id = c.id AND l.reason IN (" + reasons + ")")
	if err != nil {
		return err
	}
	s := e.Select(c, x.v, c.ByName["record"], x.whole)
	put := s.Whichever("r")
	query := `SELECT i.id, i.conversation_id, i.kind, i.direction, i.occurred_at, coalesce(i.subject, c.subject), i.body, i.duration_seconds, i.outcome, i.created_by, i.created_at, i.updated_at, i.doc, c.audience, i.answers_id
		FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.id > :after AND ` + x.heard("c") + on + ` ORDER BY i.id LIMIT 500`
	for after := int64(0); ; {
		var page []bundle.Line
		var convs []int64
		docs := []map[string]any{}
		err := Each(x.ctx, e.db, query, append([]any{sql.Named("after", after)}, args...), func(rows *sql.Rows) error {
			var id, conv int64
			var kind, at, body string
			var direction, subject, outcome, created, updated, doc, audience, answers sql.NullString
			var duration sql.NullInt64
			var by any
			if err := rows.Scan(&id, &conv, &kind, &direction, &at, &subject, &body, &duration, &outcome, &by, &created, &updated, &doc, &audience, &answers); err != nil {
				return err
			}
			l := bundle.Line{ID: fmt.Sprint(id), Fields: map[string]any{"kind": kind, "occurred_at": at}, Refs: map[string]string{}, CreatedBy: x.person(by), CreatedAt: created.String, UpdatedAt: updated.String}
			for name, v := range map[string]string{"direction": direction.String, "subject": subject.String, "outcome": outcome.String, "body": body, "_audience": audience.String, "_answers": answers.String} {
				if v != "" {
					l.Fields[name] = v
				}
			}
			if doc.Valid {
				l.Fields["body"], docs = doc.String, append(docs, l.Fields)
			}
			if duration.Valid {
				l.Fields["duration_seconds"] = duration.Int64
			}
			after, page, convs = id, append(page, l), append(convs, conv)
			return nil
		})
		if err == nil {
			err = e.shownRich(x.ctx, x.v.InMarkdown(), docs, "body")
		}
		if err != nil {
			return err
		}
		if len(page) == 0 {
			x.m.Objects = append(x.m.Objects, so)
			return nil
		}
		held := map[int64][]string{}
		err = Each(x.ctx, e.db, fmt.Sprintf(`SELECT l.conversation_id, l.record_id, r.object_id FROM conversation_link l JOIN record r ON r.id = l.record_id
			WHERE l.conversation_id IN (%s) AND l.reason IN (%s) AND r.deleted_at IS NULL AND (%s) IS 1 ORDER BY l.conversation_id, l.record_id`, Ints(slices.Compact(slices.Sorted(slices.Values(convs)))), reasons, put),
			append(s.args, e.Params(c, x.v)...), func(rows *sql.Rows) error {
				var conv, record, kind int64
				if err := rows.Scan(&conv, &record, &kind); err != nil {
					return err
				}
				if len(held[conv]) < mostOn {
					held[conv] = append(held[conv], c.ByID[kind].Name+":"+strconv.FormatInt(record, 10))
				}
				return nil
			})
		if err != nil {
			return err
		}
		for n, l := range page {
			for i, ref := range held[convs[n]] {
				l.Refs[OnName(i+1)] = ref
			}
			if said := TextOf(l.Fields["_audience"]); said != "" {
				if l.Fields["_audience"], err = e.saidTo(x.ctx, said); err != nil {
					return err
				}
			}
			x.mentions(l.Fields)
			if err := x.out.line(so, l); err != nil {
				return err
			}
			so.Count++
		}
	}
}

const mostOn = 5

func ActivityObject() bundle.Object {
	so := bundle.Object{Name: "activity", Label: "Activity", Plural: "Activities", Becomes: "activity", Fields: []bundle.Field{
		{Name: "kind", Type: "picklist", Values: []string{"email", "note", "call", "meeting", "chat", "sms", "form"}}, {Name: "direction", Type: "picklist", Values: []string{"in", "out"}},
		{Name: "occurred_at", Type: "datetime"}, {Name: "subject", Type: "text"}, {Name: "body", Type: "rich_text"}, {Name: "duration_seconds", Type: "number"}, {Name: "outcome", Type: "text"}}}
	for i := 1; i <= mostOn; i++ {
		so.Fields = append(so.Fields, bundle.Field{Name: OnName(i), Type: "lookup", Lookup: "*"})
	}
	return so
}

func OnName(i int) string {
	if i == 1 {
		return "on"
	}
	return fmt.Sprint("on_", i)
}

func (x *exporter) files(sheets bool) error {
	so := bundle.Object{Name: "file", Label: "File", Plural: "Files", Becomes: "file", Fields: []bundle.Field{{Name: "name", Type: "text"}, {Name: "on", Type: "lookup", Lookup: "*"}}}
	on, args, err := x.on("SELECT f.record_id")
	if err != nil {
		return err
	}
	query := `SELECT f.id, f.name, f.sha256, f.record_id, r.object_id, f.item_id, f.created_by, f.created_at, p.file_id IS NOT NULL FROM file f LEFT JOIN picture p ON p.file_id = f.id JOIN record r ON r.id = f.record_id AND r.deleted_at IS NULL
		WHERE f.id > :after AND f.is_draft = 0 AND (f.item_id IS NULL OR (SELECT ` + x.heard("fc") + ` FROM item fi JOIN conversation fc ON fc.id = fi.conversation_id WHERE fi.id = f.item_id))` + on + ` ORDER BY f.id LIMIT 200`
	pass := func(do func(l bundle.Line, sha string) error) error {
		for after := int64(0); ; {
			var page []bundle.Line
			var sums []string
			err := Each(x.ctx, x.e.db, query, append([]any{sql.Named("after", after)}, args...), func(rows *sql.Rows) error {
				var record, kind int64
				var item sql.NullInt64
				var name, sha, at string
				var by any
				var seen bool
				if err := rows.Scan(&after, &name, &sha, &record, &kind, &item, &by, &at, &seen); err != nil {
					return err
				}
				ref := x.c.ByID[kind].Name + ":" + fmt.Sprint(record)
				if item.Valid {
					ref = "activity:" + fmt.Sprint(item.Int64)
				}
				fields := map[string]any{"name": name}
				if seen && !sheets {
					fields["_picture"] = after
				}
				page, sums = append(page, bundle.Line{ID: fmt.Sprint(after), Fields: fields, Refs: map[string]string{"on": ref}, File: path.Join("files", fmt.Sprint(after), name), CreatedBy: x.person(by), CreatedAt: at}), append(sums, sha)
				return nil
			})
			if err != nil || len(page) == 0 {
				return err
			}
			for i, l := range page {
				if err := do(l, sums[i]); err != nil {
					return err
				}
			}
		}
	}
	if !sheets {
		err := pass(func(l bundle.Line, sha string) error {
			body, err := x.e.Data.Open(x.e.stored(sha))
			if err != nil {
				return err
			}
			defer body.Close()
			return x.out.file(l.File[len("files/"):], body)
		})
		if err != nil {
			return err
		}
	}
	if err := x.out.object(so); err != nil {
		return err
	}
	err = pass(func(l bundle.Line, _ string) error {
		so.Count++
		if id, seen := l.Fields["_picture"].(int64); seen {
			if l.Fields["_picture"], err = x.e.pictureOf(x.ctx, id); err != nil {
				return err
			}
		}
		return x.out.line(so, l)
	})
	x.m.Objects = append(x.m.Objects, so)
	return err
}
