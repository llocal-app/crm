package app

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/base/rich"
)

// A cell a spreadsheet would run as a formula is written as text.
func cellText(cell string) string {
	if cell != "" && strings.ContainsRune("=+-@\t\r", rune(cell[0])) {
		return "'" + cell
	}
	return cell
}

func (a *App) column(def *engine.Report, name string) (string, *engine.Field) {
	c := a.E.Catalog()
	o, err := c.Object(def.Object)
	if err != nil {
		return name, nil
	}
	head, rest, dotted := strings.Cut(name, ".")
	switch child, _, down := strings.Cut(def.With, "."); {
	case !dotted:
	case down && head == child:
		if x, err := c.Object(child); err == nil {
			o, name = x, rest
		}
	case o.Field(head) != nil && o.Field(head).Lookup != "":
		if x, err := c.Object(o.Field(head).Lookup); err == nil {
			f := x.Field(rest)
			if f == nil {
				return name, nil
			}
			return o.Field(head).Label + ": " + f.Label, f
		}
	}
	f := o.Field(name)
	if f == nil {
		return name, nil
	}
	return f.Label, f
}

func (a *App) written(f *engine.Field, row map[string]any, key string) string {
	value := row[key]
	switch name := row[key+".name"].(type) {
	case string:
		return cellText(name)
	case json.RawMessage:
		var names []*string
		json.Unmarshal(name, &names)
		var said []string
		for _, one := range names {
			if one != nil {
				said = append(said, *one)
			}
		}
		return cellText(strings.Join(said, "; "))
	}
	switch v := value.(type) {
	case nil:
		return ""
	case bool:
		return map[bool]string{true: "TRUE", false: "FALSE"}[v]
	case int64:
		return a.figure(kindOf(f), v)
	case float64:
		return a.figure(kindOf(f), v)
	case []string:
		return cellText(strings.Join(v, "; "))
	case string:
		if f != nil && f.Type == "rich_text" {
			if doc, err := rich.Read([]byte(v)); err == nil {
				v = doc.Plain(func(rich.Attrs) string { return "" })
			}
		}
		if f != nil {
			for _, pv := range f.Values {
				if pv.Value == v {
					return cellText(pv.Label)
				}
			}
		}
		return cellText(v)
	}
	return cellText(fmt.Sprint(value))
}

func kindOf(f *engine.Field) string {
	switch {
	case f == nil:
		return "number"
	case f.Type == "formula":
		return f.FormulaType
	case f.Type == "rollup" && f.Rollup != nil && f.Rollup.Fn != "count":
		return "currency"
	}
	return f.Type
}

func (a *App) figure(kind string, value any) string {
	switch n := value.(type) {
	case int64:
		if digits := a.E.Catalog().Company.Digits; kind == "currency" {
			return strconv.FormatFloat(float64(n)/math.Pow10(digits), 'f', digits, 64)
		}
		return strconv.FormatInt(n, 10)
	case float64:
		return strconv.FormatFloat(n, 'f', -1, 64)
	case string:
		return cellText(n)
	}
	return ""
}

func sheet(w http.ResponseWriter, name string) *csv.Writer {
	name = strings.Map(func(c rune) rune {
		if c == '"' || c == '/' || c == '\\' || c < ' ' {
			return '-'
		}
		return c
	}, name)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.csv"; filename*=UTF-8''%s.csv`, strings.Map(func(c rune) rune {
		if c > 126 {
			return '_'
		}
		return c
	}, name), url.PathEscape(name)))
	return csv.NewWriter(w)
}

// Sheet answers every record a query finds as CSV, a column a field, as the reader sees them.
func (a *App) Sheet(v *engine.Viewer, w http.ResponseWriter, r *http.Request, name string, q engine.Query) error {
	q.Limit = 200
	page, err := a.E.List(r.Context(), v, q)
	if err != nil {
		return err
	}
	out, fields, head := sheet(w, name), make([]*engine.Field, len(q.Fields)), make([]string, len(q.Fields))
	for i, path := range q.Fields {
		head[i], fields[i] = a.column(&engine.Report{Object: q.Object}, path)
	}
	out.Write(head)
	for {
		for _, row := range page.Records {
			line := make([]string, len(fields))
			for i, path := range q.Fields {
				line[i] = a.written(fields[i], row, path)
			}
			out.Write(line)
		}
		out.Flush()
		w.(http.Flusher).Flush()
		if q.After = page.Next; q.After == "" {
			return nil
		}
		if page, err = a.E.List(r.Context(), v, q); err != nil {
			out.Write([]string{i18n.T("report.stopped", "The export stopped here: {why}", "why", err.Error()).String()})
			out.Flush()
			return nil
		}
	}
}

func (a *App) exportReport(v *engine.Viewer, w http.ResponseWriter, r *http.Request) error {
	def, from, err := a.asking(v, r)
	if err != nil {
		return err
	}
	name := "report"
	if from != nil {
		name = from.Name
	}
	begin := func() *csv.Writer { return sheet(w, name) }
	if r.URL.Query().Get("what") == "figures" {
		answer, err := a.E.Report(r.Context(), v, def)
		if err == nil && len(answer.Hidden) > 0 {
			err = engine.Refusing(http.StatusForbidden, i18n.T("report.hidden", "{fields} is hidden from you, and this report reads it.", "fields", strings.Join(answer.Hidden, ", ")))
		}
		if err != nil {
			return err
		}
		out := begin()
		var head []string
		for _, l := range answer.Levels {
			head = append(head, l.Label)
		}
		if answer.Across != nil {
			head = append(head, answer.Across.Label)
		}
		head = append(head, "Count")
		for _, m := range answer.Values {
			head = append(head, m.Label)
		}
		out.Write(head)
		line := func(keys []string, cell *engine.Cell) {
			row := append(slices.Clone(keys), strconv.FormatInt(cell.Count, 10))
			for i, value := range cell.Values {
				row = append(row, a.figure(answer.Values[i].Kind, value))
			}
			out.Write(row)
		}
		var walk func(rows []*engine.Bucket, keys []string)
		walk = func(rows []*engine.Bucket, keys []string) {
			for _, b := range rows {
				at := append(slices.Clone(keys), cellText(b.Label))
				switch {
				case len(b.Children) > 0:
					walk(b.Children, at)
				case answer.Across != nil:
					for i, cell := range b.Cells {
						if cell != nil {
							line(append(slices.Clone(at), cellText(answer.Columns[i].Label)), cell)
						}
					}
				default:
					line(at, &b.Cell)
				}
			}
		}
		if walk(answer.Rows, nil); len(answer.Levels) == 0 {
			line(nil, answer.Totals)
		}
		out.Flush()
		return nil
	}
	columns := def.Columns
	page, err := a.E.ReportRows(r.Context(), v, def, nil, nil, "", 200)
	if err != nil {
		return err
	}
	if len(page.Records) > 0 {
		columns = slices.DeleteFunc(slices.Clone(columns), func(c string) bool { _, ok := page.Records[0][c]; return !ok })
	}
	if len(columns) == 0 && len(page.Records) > 0 {
		for key := range page.Records[0] {
			if key != "id" && key != "_object" && !strings.HasSuffix(key, ".name") && !strings.HasSuffix(key, ".object") {
				columns = append(columns, key)
			}
		}
		slices.Sort(columns)
	}
	out := begin()
	fields, head := make([]*engine.Field, len(columns)), make([]string, len(columns))
	for i, name := range columns {
		head[i], fields[i] = a.column(&def, name)
	}
	out.Write(head)
	for {
		for _, row := range page.Records {
			line := make([]string, len(columns))
			for i, name := range columns {
				line[i] = a.written(fields[i], row, name)
			}
			out.Write(line)
		}
		out.Flush()
		w.(http.Flusher).Flush()
		if page.Next == "" {
			return nil
		}
		if page, err = a.E.ReportRows(r.Context(), v, def, nil, nil, page.Next, 200); err != nil {
			out.Write([]string{i18n.T("report.stopped", "The export stopped here: {why}", "why", err.Error()).String()})
			out.Flush()
			return nil
		}
	}
}
