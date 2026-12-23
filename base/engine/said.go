package engine

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

var symbols = map[string]string{"USD": "$", "EUR": "€", "GBP": "£", "JPY": "¥", "CAD": "CA$", "AUD": "A$", "NZD": "NZ$", "INR": "₹", "CHF": "CHF "}

// SaidTo are a value's words as someone may read it: a field hidden from them says nothing, nor does a record they can't see.
func (e *Engine) SaidTo(ctx context.Context, q Queryer, c *Catalog, v *Viewer, f *Field, value any) (string, error) {
	switch {
	case v != nil && e.Access.Field(v, f) == "hidden":
		return "", nil
	case v == nil || value == nil || e.scoped[f.Lookup] == nil:
		return c.Said(ctx, q, f, value), nil
	}
	of := []int64{Num(value)}
	if f.Of != nil {
		of = several(value)
	}
	names := []string{}
	for _, id := range of {
		name, err := e.ValueAt(ctx, q, c, v, cmp.Or(f.Target, f.Of), id, "name")
		if err != nil {
			return "", err
		} else if name != nil {
			names = append(names, Str(name))
		}
	}
	return strings.Join(names, ", "), nil
}

// AsRead is a change kept in words, as somebody may read it: a name of what they can't see is left out.
func (e *Engine) AsRead(ctx context.Context, q Queryer, c *Catalog, v *Viewer, f *Field, was [2]any) ([2]any, error) {
	if e.scoped[f.Lookup] == nil {
		return was, nil
	}
	for i, called := range was {
		if called == nil {
			continue
		}
		seen, _, err := e.idsOf(ctx, q, c, v, Query{Object: f.Lookup, Filters: []Filter{{"name", "=", called}}}, 1)
		if err != nil {
			return was, err
		} else if len(seen) == 0 {
			was[i] = nil
		}
	}
	return was, nil
}

func (c *Catalog) Said(ctx context.Context, q Queryer, f *Field, v any) string {
	if v == nil || v == "" {
		return ""
	}
	switch f.As() {
	case "currency":
		return c.amount(Num(v), false)
	case "number":
		return grouped(fmt.Sprint(v))
	case "percent":
		return fmt.Sprint(v) + "%"
	case "rich_text":
		return plainly(Str(v))
	case "checkbox":
		if v == int64(0) || v == false {
			return "No"
		}
		return "Yes"
	case "stage":
		if st := c.StageByID[Num(v)]; st != nil {
			return st.Name
		}
	case "picklist", "multi_picklist":
		var out []string
		for _, chosen := range strings.Split(Str(v), ";") {
			label, first := chosen, ""
			for _, pv := range f.Values {
				if pv.Value == chosen {
					label = pv.Label
				}
				if pv.Value == f.above(chosen) {
					first = pv.Label + " / "
				}
			}
			out = append(out, first+label)
		}
		return strings.Join(out, ", ")
	case "date":
		if d, err := time.Parse(time.DateOnly, Str(v)); err == nil {
			return d.Format("Jan 2, 2006")
		}
	case "datetime":
		if t, err := time.Parse(Stamp, Str(v)); err == nil {
			return t.In(c.zone).Format("Jan 2, 2006, 3:04 PM")
		}
	case "lookup", "multi_lookup":
		table := "record"
		if o := c.ByName[f.Lookup]; o != nil && o.Kind == "kit" {
			table = Ident(o.Table)
		}
		var names []string
		for _, id := range strings.Split(fmt.Sprint(v), ";") {
			name := id
			q.QueryRowContext(ctx, `SELECT name FROM `+table+` WHERE id = ?`, id).Scan(&name)
			names = append(names, name)
		}
		return strings.Join(names, ", ")
	case "duration":
		return c.Duration(Num(v))
	case "decimal":
		return grouped(string(f.decimal(v)))
	}
	return fmt.Sprint(v)
}

func (c *Catalog) Amount(units int64) string { return c.amount(units, false) }

func (c *Catalog) Exact(units int64) string { return c.amount(units, true) }

func (c *Catalog) amount(units int64, exact bool) string {
	whole := float64(units) / math.Pow10(c.Company.Digits)
	sign := ""
	if whole < 0 {
		sign, whole = "-", -whole
	}
	text := strconv.FormatFloat(whole, 'f', c.Company.Digits, 64)
	if !exact && c.Company.Digits > 0 && strings.HasSuffix(text, "."+strings.Repeat("0", c.Company.Digits)) {
		text = text[:len(text)-c.Company.Digits-1]
	}
	symbol, ok := symbols[c.Company.Currency]
	if !ok {
		symbol = c.Company.Currency + " "
	}
	return sign + symbol + grouped(text)
}

func grouped(text string) string {
	whole, rest, _ := strings.Cut(text, ".")
	sign := ""
	if strings.HasPrefix(whole, "-") {
		sign, whole = "-", whole[1:]
	}
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	if rest != "" {
		return sign + whole + "." + rest
	}
	return sign + whole
}
