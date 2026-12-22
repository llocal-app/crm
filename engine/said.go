package engine

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

var symbols = map[string]string{"USD": "$", "EUR": "€", "GBP": "£", "JPY": "¥", "CAD": "CA$", "AUD": "A$", "NZD": "NZ$", "INR": "₹", "CHF": "CHF "}

// said is a stored value as a person reads it, the way a record shows it: money as money, a
// stage and a lookup by name, a picklist by its label, a day as Dec 5, 2026. A message a
// flow sends and a sentence a run keeps say values this way, never as they are stored.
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
			label := chosen
			for _, pv := range f.Values {
				if pv.Value == chosen {
					label = pv.Label
				}
			}
			out = append(out, label)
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
	case "lookup":
		table := "record"
		if o := c.ByName[f.Lookup]; o != nil && o.Kind == "kit" {
			table = Ident(o.Table)
		}
		var name string
		if q.QueryRowContext(ctx, `SELECT name FROM `+table+` WHERE id = ?`, v).Scan(&name) == nil {
			return name
		}
	}
	return fmt.Sprint(v)
}

// Amount is an amount in the company's currency's smallest unit, as a person reads it: $92,800.
func (c *Catalog) Amount(units int64) string { return c.amount(units, false) }

// Exact is an amount to the currency's smallest unit always, as a document a customer pays
// against writes it: $8,800.00, $775.28.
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

// grouped puts a comma between each three digits of a number's whole part: 92800 is 92,800.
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
