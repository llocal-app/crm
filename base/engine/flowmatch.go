package engine

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
)

// Condition is one of an app's own. One that Means a filter is asked by a list too, in place of Holds: Here says the
// filter is of the record at hand, so that no timetable starts from it.
type Condition struct {
	Check func(k *Checking, at string, f Filter)
	Holds func(d *Doing, f Filter) (bool, error)
	Means func(d *Doing, f Filter) (Filter, error)
	Here  bool
	Of    string // the table its value is an id of
}

func (e *Engine) Condition(name string, c Condition) { e.flowConditions[name] = c }

func (e *Engine) baseConditions() {
	e.Condition("@person", Condition{Check: checkPerson, Holds: isPerson})
	e.Condition("@files", Condition{Check: checkFiles, Holds: hasFiles})
}

func (k *Checking) matching(at string, all []Filter) {
	for n, f := range all {
		k.match(fmt.Sprintf("%s.%d", at, n), f)
	}
}

func (k *Checking) match(at string, f Filter) {
	if holds, related := nested(f.Op); holds && !related {
		in, err := f.within()
		if err != nil {
			k.bad(at, err)
		}
		k.matching(at+".value", in)
		return
	}
	if own, named := k.e.flowConditions[f.Field]; named {
		own.Check(k, at, f)
		return
	}
	if strings.Contains(f.Field, "{{") {
		k.phrase(at, f.Field)
		if k.phrase(at, Str(f.Value)); against[f.Op] == nil && f.Op != "matches" {
			k.bad(at, Refusing(400, i18n.T("flow.compare_ops", "Two values are compared with one of: {ops}.", "ops", "=, !=, <, <=, >, >=, contains, matches, blank, not_blank")))
		}
		if _, err := regexp.Compile(Str(f.Value)); f.Op == "matches" && err != nil {
			k.bad(at, Refusing(400, i18n.T("flow.pattern", "“{pattern}” is no pattern that can be read.", "pattern", Str(f.Value))))
		}
		return
	}
	if k.on == nil {
		k.bad(at, Refusing(400, i18n.T("flow.no_fields", "A flow about no record has no fields to read.")))
		return
	}
	k.filter(at, k.on, f)
}

func (k *Checking) filter(at string, o *Object, f Filter) {
	if own, named := k.e.flowConditions[f.Field]; named {
		if own.Means == nil {
			k.bad(at, Refusing(400, i18n.T("flow.not_of_many", "That is asked of the one record a flow is at, not of those it looks up.")))
		} else {
			own.Check(k, at, f)
		}
		return
	}
	s := k.e.Select(k.c, k.facts.who, o, k.facts.who == nil)
	if _, x, _, err := s.find(f.Field); err == nil && x.bond != nil {
		k.bad(at, Refusing(400, i18n.T("flow.for_each_reader", "{field} is counted for each reader, so a flow can’t ask it.", "field", x.Label)))
		return
	}
	text, _ := f.Value.(string)
	if holds, related := nested(f.Op); holds {
		in, err := f.within()
		if err != nil {
			k.bad(at, err)
			return
		}
		if !related {
			for n, one := range in {
				k.filter(fmt.Sprintf("%s.value.%d", at, n), o, one)
			}
			return
		}
	}
	switch {
	case strings.HasPrefix(text, "=") && k.on != nil:
		k.parse(at, text[1:], 0, false)
	case strings.Contains(text, "{{"):
		k.phrase(at, text)
	default:
		if err := s.filter(f); err != nil {
			k.bad(at, err)
		}
		return
	}
	if _, _, err := s.path(f.Field); err != nil {
		k.bad(at, err)
	}
}

func (d *Doing) meets(all []Filter) (bool, error) {
	for _, f := range all {
		if held, err := d.holds(f); err != nil || !held {
			return false, err
		}
	}
	return true, nil
}

func (d *Doing) holds(f Filter) (bool, error) {
	if holds, related := nested(f.Op); holds && !related {
		in, err := f.within()
		if err != nil {
			return false, err
		}
		if f.Op == "or" {
			for _, one := range in {
				if held, err := d.holds(one); err != nil || held {
					return held, err
				}
			}
			return false, nil
		}
		held, err := d.meets(in)
		return held != (f.Op == "not"), err
	}
	if own, named := d.e.flowConditions[f.Field]; named && own.Means == nil {
		return own.Holds(d, f)
	}
	if strings.Contains(f.Field, "{{") {
		held, err := d.worded(fmt.Sprint("holds ", f), func(d *Doing) (any, error) {
			left, err := d.written(f.Field)
			if err != nil {
				return false, err
			}
			right, err := d.written(Str(f.Value))
			if f.Op == "matches" {
				re, wrong := d.may.Pattern(right, left)
				return wrong == nil && !d.may.Spent && re.MatchString(left), err
			}
			return against[f.Op](left, right), err
		})
		return held == true, err
	}
	filled, err := d.filled([]Filter{f})
	if err != nil {
		return false, err
	}
	ids, _, err := d.e.idsOf(d.Ctx, d.Q, d.C, d.who(), Query{Object: d.on.Name, Filters: filled, ID: d.id, any: true}, 1)
	return len(ids) > 0, err
}

func (d *Doing) filled(all []Filter) ([]Filter, error) {
	out := slices.Clone(all)
	for i, f := range out {
		if own := d.e.flowConditions[f.Field]; own.Means != nil {
			var err error
			if out[i], err = own.Means(d, f); err != nil {
				return nil, err
			}
			continue
		}
		text, _ := f.Value.(string)
		switch holds, _ := nested(f.Op); {
		case holds:
			in, err := f.within()
			if err != nil {
				return nil, err
			}
			if out[i].Value, err = d.filled(in); err != nil {
				return nil, err
			}
		case text == "me":
			out[i].Value = d.r.starter
		case strings.HasPrefix(text, "=") && d.on != nil:
			parsed, err := d.C.Formula(text[1:], Place{Object: d.on.Name})
			if err != nil {
				return nil, err
			}
			if out[i].Value, err = d.Eval(parsed); err != nil {
				return nil, err
			}
		case strings.Contains(text, "{{"):
			value, err := d.worded("match "+text, func(d *Doing) (any, error) { return d.worth(d.parts(text), &Field{Type: "text"}) })
			if err != nil {
				return nil, err
			}
			if out[i].Value = value; value == nil {
				out[i].Value = ""
			}
		}
	}
	return out, nil
}

func (d *Doing) parts(text string) []MergePart {
	k := &Checking{Ctx: d.Ctx, e: d.e, Q: d.Q, c: d.C, f: d.r.f, on: d.on, facts: d.facts()}
	return k.phrase("", text)
}

func (d *Doing) written(text string) (string, error) {
	said, err := d.worded("written "+text, func(d *Doing) (any, error) { return d.Render(d.parts(text)) })
	is, _ := said.(string)
	return is, err
}

// Written is a text with its values filled in, as this step reads them.
func (d *Doing) Written(text string) (string, error) { return d.written(text) }

// Phrased checks the values in a text of an app's own.
func (k *Checking) Phrased(at, text string) { k.phrase(at, text) }

// Refuse says what is wrong with a condition, at the place its Check was given.
func (k *Checking) Refuse(at string, err error) { k.bad(at, err) }

var against = map[string]func(a, b string) bool{
	"=": func(a, b string) bool { return strings.EqualFold(a, b) }, "!=": func(a, b string) bool { return !strings.EqualFold(a, b) },
	"<": func(a, b string) bool { return less(a, b) }, ">": func(a, b string) bool { return less(b, a) },
	"<=": func(a, b string) bool { return !less(b, a) }, ">=": func(a, b string) bool { return !less(a, b) },
	"contains":  func(a, b string) bool { return strings.Contains(strings.ToLower(a), strings.ToLower(b)) },
	"blank":     func(a, _ string) bool { return strings.TrimSpace(a) == "" },
	"not_blank": func(a, _ string) bool { return strings.TrimSpace(a) != "" },
}

func less(a, b string) bool {
	x, err := strconv.ParseFloat(strings.TrimSpace(a), 64)
	y, also := strconv.ParseFloat(strings.TrimSpace(b), 64)
	if err == nil && also == nil {
		return x < y
	}
	return a < b
}

func checkPerson(k *Checking, at string, f Filter) {
	switch f.Op {
	case "in_team":
		if n, _ := strconv.ParseInt(fmt.Sprint(f.Value), 10, 64); !k.Exists(`SELECT 1 FROM _group WHERE id = ? AND gone_at IS NULL`, n) {
			k.bad(at, Refusing(400, i18n.T("flow.team_gone", "That team is not in {app}.")))
		}
	case "has_role":
		if role := Str(f.Value); role != "admin" && !slices.Contains(k.c.roles, role) {
			k.bad(at, Refusing(400, i18n.T("flow.no_role", "{role} is not one of {app}'s roles.", "role", role)))
		}
	case "is", "is_not":
		if k.on == nil {
			k.bad(at, Refusing(400, i18n.T("flow.no_fields", "A flow about no record has no fields to read.")))
		} else if _, _, err := k.e.Select(k.c, k.facts.who, k.on, k.facts.who == nil).path(Str(f.Value)); err != nil {
			k.bad(at, err)
		}
	default:
		k.bad(at, Refusing(400, i18n.T("flow.person_ops", "Whoever set it off is in a team, has a role, or is the person a field names.")))
	}
}

func isPerson(d *Doing, f Filter) (bool, error) {
	if d.r.starter == 0 {
		return false, nil
	}
	switch f.Op {
	case "in_team":
		return d.e.Exists(d.Ctx, d.Q, `SELECT 1 FROM _user_group WHERE user_id = ? AND group_id = ?`, d.r.starter, fmt.Sprint(f.Value)) == nil, nil
	case "has_role":
		v, err := d.e.People(d.Ctx, d.r.starter)
		return err == nil && v != nil && (v.Admin && f.Value == "admin" || slices.Contains(v.Roles, Str(f.Value))), err
	}
	named, err := d.e.ValueAt(d.Ctx, d.Q, d.C, d.who(), d.on, d.id, Str(f.Value))
	among := Num(named) == d.r.starter || slices.Contains(several(named), d.r.starter)
	return among == (f.Op == "is"), err
}

func checkFiles(k *Checking, at string, f Filter) {
	if k.on == nil || f.Op != "some" && f.Op != "none" {
		k.bad(at, Refusing(400, i18n.T("flow.files_ops", "A record has some files or none.")))
	}
}

func hasFiles(d *Doing, f Filter) (bool, error) {
	of := "1"
	if who := d.who(); who != nil {
		of = d.e.ofFile(who)
	}
	has := d.e.Exists(d.Ctx, d.Q, `SELECT 1 FROM file f WHERE f.record_id = ? AND f.is_draft = 0 AND `+of, d.id) == nil
	return has == (f.Op == "some"), nil
}

const (
	foundMost = 100
	countMost = 10_000
	eachMost  = 1000
)

func (e *Engine) idsOf(ctx context.Context, q Queryer, c *Catalog, v *Viewer, query Query, most int) (ids []int64, more bool, err error) {
	query.Fields, query.Free, query.acts = []string{"id"}, v == nil, true
	if query.Limit = min(most+1, 200); len(query.Sort) == 0 {
		query.Sort = []string{"id"}
	}
	for {
		page, err := e.ListIn(ctx, q, c, v, query)
		if err != nil {
			return nil, false, err
		}
		for _, one := range page.Records {
			if len(ids) == most {
				return ids, true, nil
			}
			ids = append(ids, Num(one["id"]))
		}
		if query.After = page.Next; query.After == "" {
			return ids, false, nil
		}
	}
}
