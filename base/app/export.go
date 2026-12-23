package app

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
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

func (a *App) plain(f *engine.Field, row map[string]any, key string) any {
	value := row[key]
	switch name := row[key+".name"].(type) {
	case string:
		return name
	case json.RawMessage:
		var names []*string
		json.Unmarshal(name, &names)
		said := []string{}
		for _, one := range names {
			if one != nil {
				said = append(said, *one)
			}
		}
		return said
	}
	switch v := value.(type) {
	case nil, bool, []string:
		return v
	case int64, float64:
		return json.Number(a.figure(kindOf(f), v))
	case string:
		if f != nil {
			for _, pv := range f.Values {
				if pv.Value == v {
					return pv.Label
				}
			}
		}
		return v
	}
	return fmt.Sprint(value)
}

func (a *App) written(out *csv.Writer, f *engine.Field, row map[string]any, key string) string {
	switch v := a.plain(f, row, key).(type) {
	case nil:
		return ""
	case bool:
		return map[bool]string{true: "TRUE", false: "FALSE"}[v]
	case json.Number:
		return numeral(out, v.String())
	case []string:
		return cellText(strings.Join(v, "; "))
	default:
		return cellText(fmt.Sprint(v))
	}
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

// separator is what splits this reader's CSV files: as they chose, or a semicolon where a comma is their language's decimal mark.
func (a *App) separator(v *engine.Viewer, r *http.Request) (string, error) {
	if v.Self() == 0 {
		return ",", nil
	}
	mine, err := a.mine(r.Context(), v)
	if own, _ := mine["csv_separator"].(string); own != "" {
		return own, err
	}
	return map[bool]string{true: ";", false: ","}[strings.Contains(i18n.Number(a.Lang(r, v), 1.5), ",")], err
}

func (a *App) sheet(v *engine.Viewer, w http.ResponseWriter, r *http.Request, name string) (*csv.Writer, error) {
	split, err := a.separator(v, r)
	if err != nil {
		return nil, err
	}
	Download(w, name+".csv", "text/csv; charset=utf-8")
	if split == ";" {
		io.WriteString(w, "\ufeff") // or Excel reads its letters as another alphabet's
	}
	out := csv.NewWriter(w)
	out.Comma = rune(split[0])
	return out, nil
}

func numeral(out *csv.Writer, n string) string {
	if out.Comma == ';' {
		return strings.Replace(n, ".", ",", 1)
	}
	return n
}

// Download says that what is answered is a file of this name.
func Download(w http.ResponseWriter, name, kind string) {
	name = strings.Map(func(c rune) rune {
		if c == '"' || c == '/' || c == '\\' || c < ' ' {
			return '-'
		}
		return c
	}, name)
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, strings.Map(func(c rune) rune {
		if c > 126 {
			return '_'
		}
		return c
	}, name), url.PathEscape(name)))
}

// Sheet answers every record a query finds as CSV, or as JSON where ?as=json asks for it, a column a field, as the reader sees them.
func (a *App) Sheet(v *engine.Viewer, w http.ResponseWriter, r *http.Request, name string, q engine.Query) error {
	q.Limit, v = 200, v.InMarkdown()
	page, err := a.E.List(r.Context(), v, q)
	if err != nil {
		return err
	}
	fields, head := make([]*engine.Field, len(q.Fields)), make([]string, len(q.Fields))
	for i, path := range q.Fields {
		head[i], fields[i] = a.column(&engine.Report{Object: q.Object}, path)
	}
	var out *csv.Writer
	some := false
	if r.URL.Query().Get("as") == "json" {
		Download(w, name+".json", "application/json")
	} else {
		if out, err = a.sheet(v, w, r, name); err != nil {
			return err
		}
		out.Write(head)
	}
	for {
		for _, row := range page.Records {
			line, held := make([]string, len(fields)), map[string]any{}
			for i, path := range q.Fields {
				if out != nil {
					line[i] = a.written(out, fields[i], row, path)
				} else {
					held[path] = a.plain(fields[i], row, path)
				}
			}
			if out != nil {
				out.Write(line)
				continue
			}
			raw, err := json.Marshal(held)
			if err != nil {
				return err
			}
			fmt.Fprintf(w, "%s\n%s", map[bool]string{true: ",", false: "["}[some], raw)
			some = true
		}
		if out != nil {
			out.Flush()
		}
		w.(http.Flusher).Flush()
		if q.After = page.Next; q.After == "" {
			break
		}
		if page, err = a.E.List(r.Context(), v, q); err != nil {
			if out == nil {
				panic(http.ErrAbortHandler)
			}
			out.Write([]string{i18n.T("report.stopped", "The export stopped here: {why}", "why", err.Error()).String()})
			out.Flush()
			return nil
		}
	}
	if out == nil {
		fmt.Fprintf(w, "%s\n]\n", map[bool]string{false: "["}[some])
	}
	return nil
}

func (a *App) exportReport(v *engine.Viewer, w http.ResponseWriter, r *http.Request) error {
	def, from, err := a.asking(v, r)
	if err != nil {
		return err
	}
	name := a.E.Catalog().ByName[def.Object].Plural
	if k, ok := a.E.ReportKind(def.Kind); ok {
		name = k.Title.In(a.Lang(r, v))
	}
	if from != nil {
		name = from.Name
	}
	if r.URL.Query().Get("what") == "figures" {
		answer, err := a.E.Report(r.Context(), v, def)
		if err == nil && len(answer.Hidden) > 0 {
			err = engine.Refusing(http.StatusForbidden, i18n.T("report.hidden", "{fields} is hidden from you, and this report reads it.", "fields", strings.Join(answer.Hidden, ", ")))
		}
		if err != nil {
			return err
		}
		out, err := a.sheet(v, w, r, name)
		if err != nil {
			return err
		}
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
				said := a.figure(answer.Values[i].Kind, value)
				if _, words := value.(string); !words {
					said = numeral(out, said)
				}
				row = append(row, said)
			}
			out.Write(row)
		}
		called := func(k engine.Key) string {
			if k.Label == "" && k.Value != nil {
				return cellText(fmt.Sprint(k.Value))
			}
			return cellText(k.Label)
		}
		var walk func(rows []*engine.Bucket, keys []string)
		walk = func(rows []*engine.Bucket, keys []string) {
			for _, b := range rows {
				at := append(slices.Clone(keys), called(b.Key))
				switch {
				case len(b.Children) > 0:
					walk(b.Children, at)
				case answer.Across != nil:
					for i, cell := range b.Cells {
						if cell != nil {
							line(append(slices.Clone(at), called(answer.Columns[i])), cell)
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
	columns, v := def.Columns, v.InMarkdown()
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
	out, err := a.sheet(v, w, r, name)
	if err != nil {
		return err
	}
	fields, head := make([]*engine.Field, len(columns)), make([]string, len(columns))
	for i, name := range columns {
		head[i], fields[i] = a.column(&def, name)
	}
	out.Write(head)
	for {
		for _, row := range page.Records {
			line := make([]string, len(columns))
			for i, name := range columns {
				line[i] = a.written(out, fields[i], row, name)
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
