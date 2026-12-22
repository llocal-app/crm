package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/llocal-app/crm/base/bundle"
)

func (e *Engine) Export(ctx context.Context, v *Viewer, w io.Writer, sheets bool) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	c := e.Catalog()
	host := "local"
	if u, err := url.Parse(e.URL); err == nil && u.Host != "" {
		host = u.Host
	}
	m := bundle.Manifest{Source: e.App + ":" + host, Name: cmp.Or(c.Company.Name, strings.ToUpper(e.App)), At: e.Stamp(), Currency: c.Company.Currency}
	err := Each(ctx, e.db, `SELECT id, name, email FROM _user ORDER BY id`, nil, func(rows *sql.Rows) error {
		var u bundle.User
		var id int64
		err := rows.Scan(&id, &u.Name, &u.Email)
		u.ID = fmt.Sprint(id)
		m.Users = append(m.Users, u)
		return err
	})
	if err != nil {
		return err
	}
	for _, p := range c.Pipelines {
		pl := bundle.Pipeline{Object: p.Object, Name: p.Name}
		for _, f := range c.ByName[p.Object].Fields {
			if f.Type == "stage" {
				pl.Field = f.Name
			}
		}
		for _, st := range p.Stages {
			pl.Stages = append(pl.Stages, bundle.Stage{Name: st.Name, Category: st.Category, Probability: st.Probability})
		}
		m.Pipelines = append(m.Pipelines, pl)
	}
	var out writer
	if sheets {
		out = &sheetWriter{s: bundle.NewCSVs(w, e.Now())}
	} else {
		out = &bundleWriter{b: bundle.NewWriter(w, e.Now())}
	}
	for _, o := range c.Objects {
		if !o.Stored() || o.RemovedAt != "" {
			continue
		}
		so, fields := ExportObject(c, o)
		n, err := e.exportRecords(ctx, v, c, o, fields, &so, out)
		if err != nil {
			return err
		}
		so.Count = n
		m.Objects = append(m.Objects, so)
	}
	acts, err := e.exportItems(ctx, v, c, out)
	if err != nil {
		return err
	}
	files, err := e.exportFiles(ctx, v, out, sheets)
	if err != nil {
		return err
	}
	m.Objects = append(m.Objects, acts, files)
	if b, ok := out.(*bundleWriter); ok {
		if err := e.exportSetup(ctx, b.b, &m); err != nil {
			return err
		}
	}
	return out.close(m)
}

func ExportObject(c *Catalog, o *Object) (bundle.Object, []*Field) {
	so := bundle.Object{Name: o.Name, Label: o.Label, Plural: o.Plural, Becomes: o.Name, Custom: o.Custom}
	var fields []*Field
	for _, f := range o.Fields {
		if f.Column == "" || f.Object.Name == "record" || f.Type == "formula" || f.Type == "rank" || f.Rollup != nil && f.manual == nil || f.Target != nil && f.Target.Kind == "kit" && f.Type != "stage" ||
			slices.ContainsFunc(o.Fields, func(x *Field) bool { return x.manual == f }) {
			continue
		}
		bf := bundle.Field{Name: f.Name, Label: f.Label, Type: f.As(), Required: f.Required, Custom: f.Custom}
		switch f.Type {
		case "auto_number":
			bf.Type = "text"
		case "lookup", "multi_lookup":
			bf.Lookup = f.Lookup
			if cmp.Or(f.Target, f.Of).Kind == "base" {
				bf.Lookup = "*"
			}
		}
		for _, v := range f.Values {
			if bf.Values = append(bf.Values, v.Value); v.Parent != "" {
				if bf.Under == nil {
					bf.Under = map[string]string{}
				}
				bf.Under[v.Value] = v.Parent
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

func (e *Engine) exportRecords(ctx context.Context, v *Viewer, c *Catalog, o *Object, fields []*Field, so *bundle.Object, out writer) (int64, error) {
	if err := out.object(*so); err != nil {
		return 0, err
	}
	names := []string{"id"}
	for _, f := range fields {
		names = append(names, f.Name)
	}
	if o.Kind == "record" {
		names = append(names, "owner_id", "created_by", "created_at", "updated_at")
	} else {
		names = append(names, "created_at", "updated_at")
	}
	// In its own order, which a load keeps: a record made goes last.
	by := "id"
	if f := o.ranked(); f != nil {
		by = f.Name
	}
	var n int64
	for after := ""; ; {
		page, err := e.List(ctx, written(v), Query{Object: o.Name, Fields: names, Sort: []string{by}, Limit: 200, After: after})
		if err != nil {
			return n, err
		}
		kinds, err := e.kinds(ctx, page.Records, fields)
		if err != nil {
			return n, err
		}
		for _, r := range page.Records {
			l := bundle.Line{ID: fmt.Sprint(r["id"]), Fields: map[string]any{}, Refs: map[string]string{}, Owner: idText(r["owner_id"]), CreatedBy: idText(r["created_by"]),
				CreatedAt: Str(r["created_at"]), UpdatedAt: Str(r["updated_at"])}
			for _, f := range fields {
				val := r[f.Name]
				switch {
				case val == nil:
				case f.Type == "lookup" && f.Target.Kind == "base":
					l.Refs[f.Name] = kinds[Num(val)] + ":" + fmt.Sprint(val)
				case f.Type == "lookup":
					l.Refs[f.Name] = fmt.Sprint(val)
				case f.Of != nil && f.Of.Name == "team":
					var names []string
					json.Unmarshal(r[f.Name+".name"].(json.RawMessage), &names)
					l.Refs[f.Name] = strings.Join(names, ";")
				case f.Of != nil:
					var refs []string
					for _, id := range val.([]int64) {
						refs = append(refs, map[bool]string{true: kinds[id] + ":"}[f.Of.Kind == "base"]+fmt.Sprint(id))
					}
					l.Refs[f.Name] = strings.Join(refs, ";")
				case f.As() == "currency":
					l.Fields[f.Name] = json.Number(money(val, c.Company.Digits).(string))
				case f.Type == "stage":
					if st := c.StageByID[Num(val)]; st != nil {
						l.Fields[f.Name] = st.Name
					}
				case f.Type == "checkbox":
					l.Fields[f.Name] = Num(val) == 1
				default:
					l.Fields[f.Name] = val
				}
			}
			if err := out.line(*so, l); err != nil {
				return n, err
			}
			n++
		}
		if page.Next == "" {
			return n, nil
		}
		after = page.Next
	}
}

// What is exported is written out as an agent reads it: rich text as Markdown.
func written(v *Viewer) *Viewer {
	as := *v
	as.Through = "export"
	return &as
}

func idText(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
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

func (e *Engine) exportItems(ctx context.Context, v *Viewer, c *Catalog, out writer) (bundle.Object, error) {
	so := ActivityObject()
	if err := out.object(so); err != nil {
		return so, err
	}
	for after := int64(0); ; {
		type it struct {
			l    bundle.Line
			conv int64
		}
		var page []it
		docs := []map[string]any{}
		err := Each(ctx, e.db, `SELECT i.id, i.conversation_id, i.kind, i.direction, i.occurred_at, coalesce(i.subject, c.subject), i.body, i.duration_seconds, i.outcome, i.created_by, i.created_at, i.doc
			FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.id > ? AND `+e.Select(c, v, c.ByName["record"], false).audience("c")+` ORDER BY i.id LIMIT 500`, []any{after}, func(rows *sql.Rows) error {
			var x it
			var id int64
			var kind, at, body string
			var direction, subject, outcome sql.NullString
			var duration, by sql.NullInt64
			var created, doc sql.NullString
			if err := rows.Scan(&id, &x.conv, &kind, &direction, &at, &subject, &body, &duration, &outcome, &by, &created, &doc); err != nil {
				return err
			}
			x.l = bundle.Line{ID: fmt.Sprint(id), Fields: map[string]any{"kind": kind, "occurred_at": at}, Refs: map[string]string{}, CreatedAt: created.String}
			for k, v := range map[string]sql.NullString{"direction": direction, "subject": subject, "outcome": outcome} {
				if v.Valid && v.String != "" {
					x.l.Fields[k] = v.String
				}
			}
			if body != "" {
				x.l.Fields["body"] = body
			}
			if doc.Valid {
				x.l.Fields["body"], docs = doc.String, append(docs, x.l.Fields)
			}
			if duration.Valid {
				x.l.Fields["duration_seconds"] = duration.Int64
			}
			if by.Valid {
				x.l.CreatedBy = fmt.Sprint(by.Int64)
			}
			after = id
			page = append(page, x)
			return nil
		})
		if err == nil {
			err = e.shownRich(ctx, e.db, written(v), docs, "body")
		}
		if err != nil || len(page) == 0 {
			return so, err
		}
		on := map[int64][]string{}
		convs := make([]int64, len(page))
		for i, x := range page {
			convs[i] = x.conv
		}
		err = Each(ctx, e.db, fmt.Sprintf(`SELECT l.conversation_id, l.record_id, r.object_id FROM conversation_link l JOIN record r ON r.id = l.record_id
			WHERE l.conversation_id IN (%s) AND l.reason IN (%s) AND r.deleted_at IS NULL ORDER BY l.conversation_id, l.record_id`, Ints(slices.Compact(slices.Sorted(slices.Values(convs)))), e.talk.placed(e.talk.Moved...)),
			nil, func(rows *sql.Rows) error {
				var conv, record, kind int64
				if err := rows.Scan(&conv, &record, &kind); err != nil {
					return err
				}
				if len(on[conv]) < mostOn {
					on[conv] = append(on[conv], c.ByID[kind].Name+":"+strconv.FormatInt(record, 10))
				}
				return nil
			})
		if err != nil {
			return so, err
		}
		for _, x := range page {
			for i, ref := range on[x.conv] {
				x.l.Refs[OnName(i+1)] = ref
			}
			if err := out.line(so, x.l); err != nil {
				return so, err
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

func (e *Engine) exportFiles(ctx context.Context, v *Viewer, out writer, sheets bool) (bundle.Object, error) {
	so := bundle.Object{Name: "file", Label: "File", Plural: "Files", Becomes: "file", Fields: []bundle.Field{{Name: "name", Type: "text"}, {Name: "on", Type: "lookup", Lookup: "*"}}}
	c := e.Catalog()
	pass := func(each func(l bundle.Line, sha string) error) error {
		for after := int64(0); ; {
			type f struct {
				l   bundle.Line
				sha string
			}
			var page []f
			err := eachRow(ctx, e, v, after, func(id int64, name, sha string, record, kind int64, by sql.NullInt64, at string) {
				after = id
				x := f{sha: sha, l: bundle.Line{ID: fmt.Sprint(id), Fields: map[string]any{"name": name}, Refs: map[string]string{"on": c.ByID[kind].Name + ":" + fmt.Sprint(record)},
					File: path.Join("files", fmt.Sprint(id), name), CreatedAt: at}}
				if by.Valid {
					x.l.CreatedBy = fmt.Sprint(by.Int64)
				}
				page = append(page, x)
			})
			if err != nil || len(page) == 0 {
				return err
			}
			for _, x := range page {
				if err := each(x.l, x.sha); err != nil {
					return err
				}
			}
		}
	}
	if !sheets {
		err := pass(func(l bundle.Line, sha string) error {
			body, err := e.Data.Open(e.stored(sha))
			if err != nil {
				return err
			}
			defer body.Close()
			return out.file(l.File[len("files/"):], body)
		})
		if err != nil {
			return so, err
		}
	}
	if err := out.object(so); err != nil {
		return so, err
	}
	err := pass(func(l bundle.Line, _ string) error {
		so.Count++
		return out.line(so, l)
	})
	return so, err
}

func eachRow(ctx context.Context, e *Engine, v *Viewer, after int64, row func(id int64, name, sha string, record, kind int64, by sql.NullInt64, at string)) error {
	return Each(ctx, e.db, `SELECT f.id, f.name, f.sha256, f.record_id, r.object_id, f.created_by, f.created_at FROM file f JOIN record r ON r.id = f.record_id AND r.deleted_at IS NULL
		WHERE f.id > ? AND f.is_draft = 0 AND `+e.ofFile(v)+` ORDER BY f.id LIMIT 200`, []any{after}, func(rows *sql.Rows) error {
		var id, record, kind int64
		var name, sha, at string
		var by sql.NullInt64
		if err := rows.Scan(&id, &name, &sha, &record, &kind, &by, &at); err != nil {
			return err
		}
		row(id, name, sha, record, kind, by, at)
		return nil
	})
}
