package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
)

var (
	namesField = &Field{Name: "name", Label: "Names", Type: "names"}
	spell      = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*([wdhms])`)
)

func (c *Catalog) parseKind(f *Field, raw any, loose bool) (any, error) {
	switch f.As() {
	case "multi_lookup":
		return c.parseMany(f, raw, loose)
	case "duration":
		if text, ok := raw.(string); ok {
			if n, err := strconv.ParseFloat(text, 64); err == nil {
				raw = n
			} else if raw, ok = c.seconds(text); !ok {
				return nil, Refusing(400, i18n.T("value.duration", "{field} is a length of time, like 1d 4h 30m, or whole seconds.", "field", f.Label))
			}
		}
		n, whole := raw.(int64)
		if x, ok := raw.(float64); ok {
			n, whole = int64(math.Round(x)), loose || x == math.Round(x)
		}
		if !whole || n < 0 {
			return nil, Refusing(400, i18n.T("value.duration", "{field} is a length of time, like 1d 4h 30m, or whole seconds.", "field", f.Label))
		}
		return n, nil
	}
	text := fmt.Sprint(raw)
	if x, ok := raw.(float64); ok {
		text = strconv.FormatFloat(x, 'f', -1, 64)
	}
	given, ok := new(big.Rat).SetString(text)
	n, fits := minor(text, f.places())
	if !ok || !fits {
		return nil, Refusing(400, i18n.T("value.number", "{field} must be a number.", "field", f.Label))
	}
	if !loose && given.Cmp(new(big.Rat).SetFrac(big.NewInt(n), power(f.places()))) != 0 {
		return nil, Refusing(400, i18n.T("value.places", "{field} keeps {n, plural, one {# decimal place} other {# decimal places}}.", "field", f.Label, "n", f.places()))
	}
	return n, nil
}

func (c *Catalog) parseMany(f *Field, raw any, loose bool) (any, error) {
	var list []any
	switch v := raw.(type) {
	case []any:
		list = v
	case []int64:
		for _, id := range v {
			list = append(list, id)
		}
	case string:
		for _, one := range strings.Split(v, ";") {
			list = append(list, one)
		}
	default:
		list = []any{raw}
	}
	var ids []int64
	for _, one := range list {
		id, err := c.parse(&Field{Label: f.Label, Type: "lookup"}, one, loose)
		if err != nil {
			return nil, err
		}
		if id != nil {
			ids = append(ids, id.(int64))
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	slices.Sort(ids)
	return listed(slices.Compact(ids)), nil
}

func listed(ids []int64) string { return strings.ReplaceAll(Ints(ids), ", ", ";") }

func several(v any) []int64 {
	var ids []int64
	for _, one := range strings.FieldsFunc(Str(v), func(r rune) bool { return r == ';' }) {
		id, _ := strconv.ParseInt(one, 10, 64)
		ids = append(ids, id)
	}
	return ids
}

func (f *Field) newly(was, now any) []int64 {
	if f.Of == nil {
		return []int64{Num(now)}
	}
	old := several(was)
	return slices.DeleteFunc(several(now), func(id int64) bool { return slices.Contains(old, id) })
}

func power(n int) *big.Int { return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil) }

func (f *Field) places() int {
	if f.Rollup != nil && f.Rollup.field != nil {
		f = f.Rollup.field
	}
	if f.Scale == nil {
		return 6
	}
	return int(*f.Scale)
}

func (f *Field) decimal(v any) json.Number {
	switch x := v.(type) {
	case json.Number:
		return x
	case float64:
		v = int64(math.Round(x))
	}
	text := new(big.Rat).SetFrac(big.NewInt(Num(v)), power(f.places())).FloatString(f.places())
	if strings.Contains(text, ".") {
		text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	}
	return json.Number(text)
}

func (f *Field) plain(x string) string {
	switch f.As() {
	case "decimal":
		return fmt.Sprintf("(%s / %d.0)", x, power(f.places()))
	case "rich_text":
		return "rich_words(" + x + ")"
	}
	return x
}

func (f *Field) number(v any) any {
	if v == nil || f.As() != "decimal" {
		return f.asWords(v)
	}
	x, _ := f.decimal(v).Float64()
	return x
}

func (f *Field) countable() bool {
	return slices.Contains([]string{"number", "currency", "percent", "duration", "decimal"}, f.As())
}

func (f *Field) kept(v any) any {
	if v != nil && f.As() == "decimal" {
		return string(f.decimal(v))
	}
	return kept(v)
}

func (c *Catalog) lengths() []int64 {
	return []int64{c.Company.Workday * c.Company.Workdays, c.Company.Workday, 3600, 60, 1}
}

func (c *Catalog) seconds(text string) (int64, bool) {
	total := 0.0
	for _, part := range spell.FindAllStringSubmatch(text, -1) {
		n, _ := strconv.ParseFloat(part[1], 64)
		total += n * float64(c.lengths()[strings.Index("wdhms", strings.ToLower(part[2]))])
	}
	return int64(math.Round(total)), text != "" && strings.TrimSpace(spell.ReplaceAllString(text, "")) == ""
}

// Duration is a length of time in the units a company writes one in, the last of which says what is left as a part of itself.
func (c *Catalog) Duration(seconds int64) string {
	units, said := "", []string{}
	if own, ok := c.Company.Own.(interface{ TimeUnits() string }); ok {
		units = own.TimeUnits()
	}
	units = cmp.Or(units, "wdhms")
	for i, unit := range units {
		length := c.lengths()[strings.IndexRune("wdhms", unit)]
		n := float64(seconds / length)
		if i == len(units)-1 {
			n = math.Round(100*float64(seconds)/float64(length)) / 100
		}
		if n > 0 {
			said, seconds = append(said, fmt.Sprint(n, string(unit))), seconds%length
		}
	}
	return strings.Join(said, " ")
}

func (s *Select) names(x string, f *Field) string {
	table, seen := "record", "x.deleted_at IS NULL"+s.seen(f.Of, "x")
	if f.Of.Kind == "kit" {
		table, seen = f.Of.Table, "1"
	} else if f.Of.name != nil && !s.free && s.e.Access.Field(s.v, f.Of.name) == "hidden" {
		seen = "0"
	}
	return fmt.Sprintf(`(SELECT json_group_array(name) FROM (SELECT x.name FROM json_each('[' || replace(%s, ';', ',') || ']') m LEFT JOIN %s x ON x.id = m.value AND %s ORDER BY m.key))`,
		x, Ident(table), seen)
}

func linking(table, column string, field int64) []string {
	insert := fmt.Sprintf(`INSERT INTO field_link (field_id, target, record_id) SELECT %d, value, NEW.id FROM json_each('[' || replace(NEW.%s, ';', ',') || ']') WHERE NEW.%[2]s IS NOT NULL;`, field, Ident(column))
	return []string{
		fmt.Sprintf(`CREATE TRIGGER %s AFTER INSERT ON %s BEGIN %s END`, Ident(table+"__"+column+"__made"), Ident(table), insert),
		fmt.Sprintf(`CREATE TRIGGER %s AFTER UPDATE OF %s ON %s WHEN NEW.%[2]s IS NOT OLD.%[2]s BEGIN DELETE FROM field_link WHERE field_id = %[4]d AND record_id = NEW.id; %[5]s END`,
			Ident(table+"__"+column+"__changed"), Ident(column), Ident(table), field, insert),
	}
}

func unlinking(table, column string) []string {
	return []string{"DROP TRIGGER IF EXISTS " + Ident(table+"__"+column+"__made"), "DROP TRIGGER IF EXISTS " + Ident(table+"__"+column+"__changed")}
}

func (c *Catalog) holding(o *Object) []*Field {
	var out []*Field
	for _, f := range c.FieldByID {
		if f.Of != nil && f.RemovedAt == "" && slices.Contains(c.family(f.Of), o) {
			out = append(out, f)
		}
	}
	return out
}

func (c *Catalog) listAt(table, column string) *Field {
	for _, f := range c.FieldByID {
		if f.Of != nil && f.Object.Table == table && f.Column == column {
			return f
		}
	}
	return nil
}

func swap(ctx context.Context, q Queryer, f *Field, from int64, to any, only string) error {
	_, err := q.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET %s = (SELECT group_concat(value, ';') FROM (SELECT DISTINCT iif(value = ?1, ?2, value) AS value
		FROM json_each('[' || replace(%[2]s, ';', ',') || ']') ORDER BY 1)) WHERE id IN (SELECT record_id FROM field_link WHERE field_id = %[3]d AND target = ?1)%[4]s`,
		Ident(f.Object.Table), Ident(f.Column), f.ID, only), from, to)
	return err
}

func (s *Select) linked(n *node, f *Field, targets string) string {
	if f.Name == "followers" && f.Object == nil {
		return fmt.Sprintf("%s.id IN (SELECT f.record_id FROM follower f WHERE f.user_id IN (%s)%s)", n.rec, targets, s.following())
	}
	return s.found(n, f, "IN", fmt.Sprintf("SELECT record_id FROM field_link WHERE field_id = %d AND target IN (%s)", f.ID, targets))
}

func (f *Field) above(value string) string {
	for _, v := range f.Values {
		if v.Value == value {
			return v.Parent
		}
	}
	return ""
}

func (f *Field) steps(value string) []string {
	out := []string{value}
	for _, v := range f.Values {
		if v.Parent == value {
			out = append(out, v.Value)
		}
	}
	return out
}

// A second choice is stored with its first, "Hull/Paint", so two firsts may each have an Other.
func stepped(values []Value) ([]Value, error) {
	out := slices.Clone(values)
	for i, v := range out {
		if v.Parent == "" {
			continue
		}
		at := slices.IndexFunc(values, func(x Value) bool { return x.Value == v.Parent && x.Parent == "" })
		if at < 0 {
			return nil, Refusing(400, i18n.T("field.two_steps", "{value} sits under {parent}, which is not one of the first choices.", "value", v.Value, "parent", v.Parent))
		}
		if !strings.HasPrefix(v.Value, v.Parent+"/") {
			if out[i].Value = v.Parent + "/" + v.Value; v.Label == "" {
				out[i].Label = v.Value
			}
		}
	}
	return out, nil
}

func nest(ctx context.Context, tx *sql.Tx, field int64, values []Value) error {
	for _, v := range values {
		if _, err := tx.ExecContext(ctx, `UPDATE _picklist_value SET parent_id = (SELECT p.id FROM _picklist_value p WHERE p.field_id = ?1 AND p.value = ?3) WHERE field_id = ?1 AND value = ?2`,
			field, v.Value, v.Parent); err != nil {
			return err
		}
	}
	return nil
}
