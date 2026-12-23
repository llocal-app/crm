package engine

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
)

type Filter struct {
	Field string `json:"field,omitempty"`
	Op    string `json:"op"`
	Value any    `json:"value"`
}

const conditionsMost = 500

func nested(op string) (holds, related bool) {
	switch word, _, _ := strings.Cut(op, " "); word {
	case "and", "or", "not":
		return true, false
	case "some", "all", "none", "count":
		return true, true
	}
	return false, false
}

func (f Filter) within() ([]Filter, error) {
	switch list := f.Value.(type) {
	case []Filter:
		return list, nil
	case []any:
		out := make([]Filter, len(list))
		for i, one := range list {
			m, ok := one.(map[string]any)
			if !ok {
				return nil, Refusing(400, i18n.T("query.group", `"{op}" takes a list of filters.`, "op", f.Op))
			}
			out[i] = Filter{Str(m["field"]), Str(m["op"]), m["value"]}
		}
		return out, nil
	}
	return nil, Refusing(400, i18n.T("query.group", `"{op}" takes a list of filters.`, "op", f.Op))
}

func eachLeaf(filters []Filter, do func(Filter) (Filter, error)) ([]Filter, error) {
	out := make([]Filter, len(filters))
	for i, f := range filters {
		if holds, related := nested(f.Op); holds && !related {
			in, err := f.within()
			if err != nil {
				return nil, err
			}
			if f.Value, err = eachLeaf(in, do); err != nil {
				return nil, err
			}
		} else {
			var err error
			if f, err = do(f); err != nil {
				return nil, err
			}
		}
		out[i] = f
	}
	return out, nil
}

func (s *Select) filter(f Filter) error {
	cond, err := s.cond(f)
	if err == nil {
		s.Where = append(s.Where, cond)
	}
	return err
}

func (s *Select) joined(filters []Filter, by, none string) (string, error) {
	conds := make([]string, len(filters))
	for i, f := range filters {
		var err error
		if conds[i], err = s.cond(f); err != nil {
			return "", err
		}
	}
	if len(conds) == 0 {
		return none, nil
	}
	return "(" + strings.Join(conds, by) + ")", nil
}

func (s *Select) cond(f Filter) (string, error) {
	if s.conds++; s.conds > conditionsMost {
		return "", Refusing(400, i18n.T("query.conditions_most", "That is over {n} conditions. Ask for less at once.", "n", conditionsMost))
	}
	if holds, related := nested(f.Op); related {
		return s.related(f)
	} else if holds {
		in, err := f.within()
		if err != nil {
			return "", err
		}
		if f.Op == "or" {
			return s.joined(in, " OR ", "0")
		} else if f.Op == "not" && len(in) == 1 && in[0].Op == "=" && strings.HasSuffix(in[0].Field, ".category") {
			return s.cond(Filter{in[0].Field, "!=", in[0].Value})
		}
		all, err := s.joined(in, " AND ", "1")
		if f.Op == "not" {
			all += " IS NOT TRUE"
		}
		return all, err
	}
	switch f.Op {
	case "matches":
		return s.matches(f)
	case "touched":
		return s.touched(f)
	}
	if in, ok, err := s.stages(f); ok || err != nil {
		return in, err
	}
	n, field, x, err := s.find(f.Field)
	if err != nil {
		return "", err
	}
	if n == s.root && strings.HasPrefix(x, "r.") {
		s.narrow = true
	}
	to := cmp.Or(field.Target, field.Of, &Object{})
	switch {
	case f.Op == "was" || f.Op == "was_not" || f.Op == "changed":
		return s.past(n, field, f.Op, f.Value)
	case f.Op == "under":
		return s.under(field, x, f.Value)
	case f.Op == "member_of" && to.Name == "user":
		teams, err := s.ids(field, "team", f.Value)
		in := "SELECT user_id FROM _user_group WHERE group_id IN (" + teams + ")"
		if field.Of != nil {
			return s.linked(n, field, in), err
		}
		return x + " IN (" + in + ")", err
	case field.Of != nil && (f.Op == "includes" || f.Op == "in"), f.Value == "mine" && f.Op == "=" && to.Name == "team":
		ids, err := s.ids(field, to.Name, f.Value)
		if field.Of != nil {
			return s.linked(n, field, ids), err
		}
		return x + " IN (" + ids + ")", err
	}
	if s.lacks(n, field) && f.Value != nil && f.Value != "" && strings.Contains(" = < <= > >= in contains starts ", " "+f.Op+" ") {
		// A value it hasn't is never one of these, so the column stands bare, for its index to answer.
		had, err := s.held(n, n.tbl+"."+Ident(field.Column), field, f)
		return "(" + had + " AND (" + s.absent(n, field) + ") IS NOT TRUE)", err
	}
	return s.held(n, x, field, f)
}

// stages asks for a stage's category as the stages that have it, which the catalog knows and the column's index answers.
func (s *Select) stages(f Filter) (cond string, asked bool, err error) {
	path, of := strings.CutSuffix(f.Field, ".category")
	if !of || f.Value == nil || f.Value == "" || f.Op != "=" && f.Op != "!=" && f.Op != "in" {
		return "", false, nil
	}
	n, field, _, err := s.find(path)
	if err != nil || field.Type != "stage" {
		return "", false, err
	}
	want, several := f.Value.([]any)
	if !several {
		want = []any{f.Value}
	}
	in := []any{}
	for id, st := range s.c.StageByID {
		if slices.Contains(want, any(st.Category)) == (f.Op != "!=") {
			in = append(in, id)
		}
	}
	slices.SortFunc(in, func(a, b any) int { return cmp.Compare(a.(int64), b.(int64)) })
	any := []Filter{}
	for some := range slices.Chunk(in, 1000) {
		any = append(any, Filter{path, "in", some})
	}
	if f.Op == "!=" && (n != s.root || !slices.Contains(s.e.traits[n.o.Name].Always, field.Name)) {
		any = append(any, Filter{Field: path, Op: "blank"})
	}
	cond, err = s.joined(any, " OR ", "0")
	return cond, true, err
}

func (s *Select) held(n *node, x string, field *Field, f Filter) (string, error) {
	if !s.guarded(field) {
		return s.compare(x, field, f)
	}
	seen, err := s.compare(s.follow(n, field).rec+".id", field, f)
	if f.Op != "=" && f.Op != "in" || err != nil {
		return seen, err
	}
	// Both: the field's own index answers the first.
	kept, err := s.compare(x, field, f)
	return "(" + kept + " AND " + seen + ")", err
}

func (s *Select) compare(x string, field *Field, f Filter) (string, error) {
	as := field.As()
	blank := false
	bind := func(raw any) (string, error) {
		if raw == "me" && field.Target != nil && field.Target.Name == "user" && s.v != nil {
			raw = s.v.ID
		}
		v, err := s.c.Value(field, raw, true)
		if err != nil {
			return "", err
		}
		blank = v == nil
		// The number of a record is written out: SQLite then knows how many it finds, and the driver looks for each name among them all.
		if n, whole := v.(int64); whole && field.Target != nil {
			return strconv.FormatInt(n, 10), nil
		}
		return s.Arg(v), nil
	}
	if token, ok := f.Value.(string); ok && (as == "date" || as == "datetime") {
		if strings.Contains("< <= > >=", f.Op) && f.Op != "" && token == "now" && as == "datetime" {
			return x + " " + f.Op + " :now", nil
		}
		if from, to, ok := s.c.days(token, s.e.Now()); ok {
			if as == "datetime" {
				from, to = from.UTC(), to.UTC()
			}
			layout := map[string]string{"date": "2006-01-02", "datetime": Stamp}[as]
			a, b := s.Arg(from.Format(layout)), s.Arg(to.Format(layout))
			cond, ok := map[string]string{"=": x + " >= " + a + " AND " + x + " < " + b, "!=": "(" + x + " IS NULL OR " + x + " < " + a + " OR " + x + " >= " + b + ")",
				"<": x + " < " + a, "<=": x + " < " + b, ">": x + " >= " + b, ">=": x + " >= " + a}[f.Op]
			if !ok {
				return "", Refusing(400, i18n.T("query.cant_filter", `{field} can't be filtered with "{op}" and {value}.`, "field", field.Label, "op", f.Op, "value", token))
			}
			return cond, nil
		}
	}
	var cond string
	switch f.Op {
	case "blank":
		cond = x + " IS NULL"
	case "not_blank":
		cond = x + " IS NOT NULL"
	case "=", "!=", "<", "<=", ">", ">=":
		p, err := bind(f.Value)
		if err != nil {
			return "", err
		}
		// = and not IS, which lets a partial index on the column answer it.
		if cond = x + " " + map[string]string{"!=": "IS NOT"}[f.Op] + strings.Trim(f.Op, "!") + " " + p; f.Op == "!=" {
			cond = x + " IS NOT " + p
		} else if blank {
			cond = x + " IS NULL"
		}
	case "contains", "starts":
		text, _ := f.Value.(string)
		pattern := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(text) + "%"
		if f.Op == "contains" {
			pattern = "%" + pattern
		}
		x = field.plain(x)
		cond = x + " LIKE " + s.Arg(pattern) + ` ESCAPE '\'`
	case "includes":
		cond = "instr(';' || " + x + " || ';', ';' || " + s.Arg(fmt.Sprint(f.Value)) + " || ';') > 0"
	case "in":
		list, _ := f.Value.([]any)
		if len(list) == 0 || len(list) > 1000 {
			return "", Refusing(400, i18n.T("query.one_of", "Give {field} a list of 1 to 1,000 values to be one of.", "field", field.Label))
		}
		params := make([]string, len(list))
		for i, raw := range list {
			var err error
			if params[i], err = bind(raw); err != nil {
				return "", err
			}
		}
		cond = x + " IN (" + strings.Join(params, ", ") + ")"
	default:
		return "", Refusing(400, i18n.T("query.ops", `"{op}" is not a way to filter: use =, !=, <, <=, >, >=, contains, starts, in, includes, blank or not_blank.`, "op", f.Op))
	}
	return cond, nil
}

func (s *Select) ids(f *Field, of string, value any) (string, error) {
	list, many := value.([]any)
	if !many {
		list = []any{value}
	}
	var ids []int64
	for _, raw := range list {
		switch {
		case raw == "me" && of == "user":
			ids = append(ids, s.me())
			continue
		case raw == "mine" && of == "team":
			if s.v != nil {
				ids = append(ids, s.v.Teams...)
			}
			continue
		}
		id, err := s.c.parse(&Field{Label: f.Label, Type: "lookup"}, raw, true)
		if err != nil {
			return "", err
		}
		ids = append(ids, Num(id))
	}
	return Ints(ids), nil
}

func (f *Field) tree() *Field {
	if f.Target == nil || !f.Target.Stored() {
		return nil
	}
	if f.Object == f.Target {
		return f
	}
	for _, up := range f.Target.Fields {
		if up.Target == f.Target {
			return up
		}
	}
	return nil
}

func (s *Select) seen(o *Object, rec string) string {
	if t := s.Test(o, rec, false); t != "" {
		return " AND " + t
	}
	return ""
}

func (s *Select) under(f *Field, x string, value any) (string, error) {
	if f.As() == "picklist" {
		steps := f.steps(Str(value))
		for i, step := range steps {
			steps[i] = s.Arg(step)
		}
		return x + " IN (" + strings.Join(steps, ", ") + ")", nil
	}
	up := f.tree()
	if up == nil {
		return "", Refusing(400, i18n.T("query.no_tree", "Nothing sits under anything in {field}.", "field", f.Label))
	}
	ids, err := s.ids(f, "", value)
	return fmt.Sprintf(`%s IN (WITH RECURSIVE down(id) AS (SELECT r.id FROM record r WHERE r.id IN (%s) AND r.deleted_at IS NULL%s
		UNION SELECT r.id FROM down JOIN %s t ON t.%s = down.id JOIN record r ON r.id = t.id AND r.deleted_at IS NULL%[3]s) SELECT id FROM down)`,
		x, ids, s.seen(f.Target, "r"), Ident(up.Object.Table), Ident(up.Column)), err
}

func (s *Select) related(f Filter) (string, error) {
	want, err := f.within()
	if err != nil {
		return "", err
	}
	word, count, _ := strings.Cut(f.Op, " ")
	in, having := "IN", ""
	switch word {
	case "all":
		in, want = "NOT IN", []Filter{{Op: "not", Value: want}}
	case "none":
		in = "NOT IN"
	case "count":
		is, most, _ := strings.Cut(count, " ")
		n, err := strconv.Atoi(most)
		against := map[string]string{"=": "<>", "!=": "=", "<": ">=", "<=": ">", ">": "<=", ">=": "<"}[is]
		if err != nil || n < 0 || against == "" {
			return "", Refusing(400, i18n.T("query.count", `Say how many as "count >= 2".`))
		}
		if none := map[string]bool{"=": n == 0, "!=": n != 0, "<": n > 0, "<=": true, ">=": n == 0}[is]; none {
			in, is = "NOT IN", against
		}
		having = fmt.Sprintf(" GROUP BY 1 HAVING count(*) %s %d", strings.Replace(is, "!=", "<>", 1), n)
	}
	path, lookup, _ := strings.Cut(f.Field, ":")
	lookup, deep := strings.CutSuffix(lookup, "*")
	dot := strings.LastIndex(path, ".") + 1
	here, _, _, err := s.find(path[:dot] + "id")
	if err != nil {
		return "", err
	}
	if lookup == "" {
		_, f, _, err := s.find(path)
		if err != nil {
			return "", err
		} else if f.Of == nil {
			return "", Refusing(400, i18n.T("query.no_relation", "{name} joins no records to {plural}.", "name", path, "plural", here.o.Plural))
		}
		there, err := s.inside(f.Of, want)
		if err != nil {
			return "", err
		}
		query, _ := there.SQL("r.id", "")
		s.args = append(s.args, there.args...)
		return s.found(here, f, in, fmt.Sprintf("SELECT record_id FROM field_link WHERE field_id = %d AND target IN (%s)%s", f.ID, query, having)), nil
	}
	none := Refusing(400, i18n.T("query.no_relation", "{name} joins no records to {plural}.", "name", f.Field, "plural", here.o.Plural))
	o := s.c.ByName[path[dot:]]
	if o == nil || o.RemovedAt != "" || !o.Stored() {
		return "", none
	}
	by := o.byName[lookup]
	if by == nil || by.Type != "lookup" || !slices.Contains(s.c.family(by.Target), here.o) || !s.free && s.e.Access.Field(s.v, by) == "hidden" || deep && by.tree() != by {
		return "", none
	}
	there, err := s.inside(o, want)
	if err != nil {
		return "", err
	}
	top := there.column(there.root, by)
	there.Where = append(there.Where, top+" IS NOT NULL")
	query, _ := there.SQL(top+" AS top, r.id AS id", "")
	if deep {
		query = fmt.Sprintf(`WITH RECURSIVE up(top, id) AS (%s UNION SELECT t.%s, up.id FROM up JOIN %s t ON t.id = up.top JOIN record r ON r.id = t.id AND r.deleted_at IS NULL%s
			WHERE t.%[2]s IS NOT NULL) SELECT top FROM up`, query, Ident(by.Column), Ident(o.Table), there.seen(o, "r"))
	} else {
		query = "SELECT top FROM (" + query + ")"
	}
	s.args = append(s.args, there.args...)
	return fmt.Sprintf("%s.id %s (%s%s)", here.rec, in, query, having), nil
}

func (s *Select) inside(o *Object, want []Filter) (*Select, error) {
	in := s.e.Select(s.c, s.v, o, s.free)
	in.prefix, in.conds = fmt.Sprintf("%s%d_", cmp.Or(s.prefix, "a"), len(s.args)+1), s.conds
	in.restrict(&Query{})
	for _, f := range want {
		if err := in.filter(f); err != nil {
			return nil, err
		}
	}
	s.conds = in.conds
	return in, nil
}

func (s *Select) position(n *node, f *Field) string {
	var at strings.Builder
	for i, v := range f.Values {
		fmt.Fprintf(&at, " WHEN %s THEN %d", s.Arg(v.Value), i)
	}
	if at.Len() == 0 {
		return "NULL"
	}
	return "(CASE " + s.value(n, f) + at.String() + " END)"
}

func (s *Select) sees(f Filter) bool {
	if holds, related := nested(f.Op); related || f.Op == "matches" || f.Op == "touched" {
		_, err := s.cond(f)
		return err == nil
	} else if holds {
		in, err := f.within()
		return err == nil && !slices.ContainsFunc(in, func(f Filter) bool { return !s.sees(f) })
	}
	_, _, err := s.path(f.Field)
	return err == nil
}

type savedFilter struct {
	Field any    `json:"field,omitempty"`
	Op    string `json:"op"`
	Value any    `json:"value"`
}

func (c *Catalog) saved(o *Object, filters []Filter) ([]savedFilter, error) {
	out := make([]savedFilter, len(filters))
	for i, f := range filters {
		out[i] = savedFilter{Op: f.Op, Value: f.Value}
		of, err := o, error(nil)
		if path, _, relation := strings.Cut(f.Field, ":"); relation {
			out[i].Field, of = f.Field, c.ByName[path[strings.LastIndex(path, ".")+1:]]
		} else if f.Field != "" {
			if out[i].Field, err = c.idsOf(o, f.Field); err != nil {
				return nil, err
			}
			if at := o.at(f.Field); at.Of != nil {
				of = at.Of
			}
		}
		if holds, _ := nested(f.Op); holds {
			in, err := f.within()
			if err != nil {
				return nil, err
			}
			if out[i].Value, err = c.saved(of, in); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

func (o *Object) at(path string) *Field {
	first, rest, on := strings.Cut(path, ".")
	if on {
		return o.byName[first].Target.at(rest)
	}
	return o.byName[first]
}

func (c *Catalog) loaded(raw json.RawMessage) ([]Filter, error) {
	var saved []struct {
		Field json.RawMessage `json:"field"`
		Op    string          `json:"op"`
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(raw, &saved); err != nil {
		return nil, err
	}
	out := []Filter{}
	for _, s := range saved {
		f := Filter{Op: s.Op}
		if s.Field != nil {
			if f.Field = c.pathOf(s.Field); f.Field == "" {
				continue
			}
		}
		var err error
		if holds, _ := nested(f.Op); holds {
			f.Value, err = c.loaded(s.Value)
		} else if s.Value != nil {
			err = json.Unmarshal(s.Value, &f.Value)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}
