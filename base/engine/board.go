package engine

import (
	"context"
	"slices"

	"github.com/llocal-app/crm/base/i18n"
)

type Column struct {
	Name   string `json:"name,omitempty"`
	Values []any  `json:"values"`
}

func (c Column) of(field string) Filter {
	held := Filter{Field: field, Op: "in", Value: slices.DeleteFunc(slices.Clone(c.Values), func(v any) bool { return v == nil })}
	if !slices.Contains(c.Values, nil) {
		return held
	}
	blank := Filter{Field: field, Op: "blank"}
	if len(c.Values) == 1 {
		return blank
	}
	return Filter{Op: "or", Value: []Filter{held, blank}}
}

// Columns is a board whose columns each hold some of a field's values; Rest counts what no column holds.
func (e *Engine) Columns(ctx context.Context, v *Viewer, q Query, sums []string, field string, columns []Column, each int) (*Totals, error) {
	total, err := e.Totals(ctx, v, q, sums, field)
	if err != nil {
		return nil, err
	}
	c := e.Catalog()
	_, by, _ := e.Select(c, v, c.ByName[q.Object], false).path(field)
	if by.Column == "" || by.several() {
		return nil, Refusing(400, i18n.T("query.columns", "{field} can't be a board's columns.", "field", by.Label))
	}
	rest := total.Groups
	total.Groups = make([]*Group, len(columns))
	for i, column := range columns {
		of := q
		of.Limit, of.Filters = each, append(slices.Clone(q.Filters), column.of(field))
		held, err := e.Totals(ctx, v, of, sums, "")
		if err != nil {
			return nil, err
		}
		page, err := e.List(ctx, v, of)
		if err != nil {
			return nil, err
		}
		total.Groups[i] = &Group{Value: column.Values, Label: column.Name, Count: held.Count, Sums: held.Sums, Records: page.Records, Next: page.Next}
		for _, raw := range column.Values {
			value, err := c.Value(by, raw, true)
			if err != nil {
				return nil, err
			}
			rest = slices.DeleteFunc(rest, func(g *Group) bool { return Same(g.Value, value) })
		}
	}
	total.Rest = slices.DeleteFunc(rest, func(g *Group) bool { return g.Count == 0 })
	return total, nil
}
