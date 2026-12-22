package app

import (
	"encoding/csv"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

// formula guards a cell a spreadsheet would run: one that starts with =, +, -, @, a tab or a
// return is written after an apostrophe, and is then text.
func cellText(cell string) string {
	if cell != "" && strings.ContainsRune("=+-@\t\r", rune(cell[0])) {
		return "'" + cell
	}
	return cell
}

// column is a column of a report as a person reads it: its label and its field.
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

// written is a value as a spreadsheet takes it: money in the currency's own units, a
// picklist by its label, a record by its name, yes or no as TRUE or FALSE.
func (a *App) written(f *engine.Field, row map[string]any, key string) string {
	value := row[key]
	if name, ok := row[key+".name"].(string); ok {
		return cellText(name)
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

// figure is a number as a spreadsheet takes it: money in the currency's own units.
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

// exportReport streams a report as CSV: its records a page at a time, or with what=figures
// its groups and their figures. The same rows the person sees on the screen, and no others.
func (a *App) exportReport(v *engine.Viewer, w http.ResponseWriter, r *http.Request) error {
	def, from, err := a.asking(v, r)
	if err != nil {
		return err
	}
	name := "report"
	if from != nil {
		name = strings.Map(func(c rune) rune {
			if c == '"' || c == '/' || c == '\\' || c < ' ' {
				return '-'
			}
			return c
		}, from.Name)
	}
	begin := func() *csv.Writer {
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.csv"`, name))
		return csv.NewWriter(w)
	}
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
	// The records: the first page is read before anything is sent, so a refusal is still a
	// refusal; then a page at a time, each sent as it is read.
	columns := def.Columns
	page, err := a.E.ReportRows(r.Context(), v, def, nil, nil, "", 200)
	if err != nil {
		return err
	}
	if len(page.Records) > 0 {
		// A column of a field hidden from the reader is not one of theirs.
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
			// Cut short: the file ends here, and says so on its last line.
			out.Write([]string{i18n.T("report.stopped", "The export stopped here: {why}", "why", err.Error()).String()})
			out.Flush()
			return nil
		}
	}
}
