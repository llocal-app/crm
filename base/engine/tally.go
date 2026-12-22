package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

type PointRule struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Criteria string `json:"criteria,omitempty"`
	Each     string `json:"each,omitempty"`
	Points   int64  `json:"points"`
}

func (e *Engine) Earning(name, cond string) { e.earned[name] = cond }

func (e *Engine) TallySQL(c *Catalog, o *Object, rules []PointRule, where string, args ...any) (string, []any, error) {
	s := e.Select(c, nil, o, true)
	s.restrict(&Query{Free: true})
	cols := []string{"r.id"}
	for _, ru := range rules {
		switch {
		case ru.Criteria != "":
			f, err := c.Formula(ru.Criteria, Place{Object: o.Name, Gives: Checkbox})
			if err != nil {
				return "", nil, Refusing(400, i18n.T("tally.rule", "{rule}: {problem}", "rule", ru.Name, "problem", err.Error()))
			}
			x, err := f.SQL(func(ref Ref) string {
				n := s.root
				for _, p := range ref.Path {
					n = s.follow(n, n.o.byName[p])
				}
				if ref.Field == "id" {
					return n.rec + ".id"
				}
				return n.o.byName[ref.Field].plain(s.column(n, n.o.byName[ref.Field]))
			})
			if err != nil {
				return "", nil, Refusing(400, i18n.T("tally.rule", "{rule}: {problem}", "rule", ru.Name, "problem", err.Error()))
			}
			cols = append(cols, fmt.Sprintf("CASE WHEN coalesce(%s, 0) THEN %d ELSE 0 END", x, ru.Points))
		case e.earned[ru.Each] != "":
			cols = append(cols, fmt.Sprintf("CASE WHEN %s THEN %d ELSE 0 END", e.earned[ru.Each], ru.Points))
		case ru.Each != "":
			table, column, _ := strings.Cut(ru.Each, ".")
			found := false
			for _, p := range c.pointers {
				found = found || p.table == table && p.column == column && (p.parent == o.Table || p.parent == "record")
			}
			if !found {
				return "", nil, Refusing(400, i18n.T("tally.nothing", "{rule}: nothing called {name} points at {plural}.", "rule", ru.Name, "name", ru.Each, "plural", strings.ToLower(o.Plural)))
			}
			cols = append(cols, fmt.Sprintf("%d * (SELECT count(*) FROM %s x WHERE x.%s = r.id)", ru.Points, Ident(table), Ident(column)))
		default:
			cols = append(cols, "0")
		}
	}
	s.Where = append(s.Where, where)
	query, all := s.SQL(strings.Join(cols, ", "), " ORDER BY r.id LIMIT 500")
	return query, append(args, all...), nil
}

func (e *Engine) CheckRules(object string, rules []PointRule) error {
	c := e.Catalog()
	o, err := c.Object(object)
	if err != nil {
		return err
	}
	_, _, err = e.TallySQL(c, o, rules, "1")
	return err
}

func (e *Engine) Tally(ctx context.Context, object, field string, rules []PointRule, after int64, until time.Time) (int64, bool, error) {
	c := e.Catalog()
	o, err := c.Object(object)
	if err != nil {
		return after, false, err
	}
	f := o.byName[field]
	if f == nil || !f.ReadOnly || f.Column == "" || f.As() != "number" {
		return after, false, fmt.Errorf("%s is not a number only the engine writes", field)
	}
	for {
		query, args, err := e.TallySQL(c, o, rules, "r.id > :after", sql.Named("after", after))
		if err != nil {
			return after, false, err
		}
		scores, err := tallied(ctx, e.db, query, args, len(rules))
		if err != nil || len(scores) == 0 {
			return after, err == nil, err
		}
		err = e.Write(ctx, nil, func(w *Work) error {
			for _, sc := range scores {
				res, err := w.Tx.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET %s = ? WHERE id = ? AND %[2]s IS NOT ?`, Ident(f.Object.Table), Ident(f.Column)), sc.total, sc.id, sc.total)
				if err != nil {
					return err
				}
				if n, _ := res.RowsAffected(); n > 0 {
					w.Events = append(w.Events, Event{Object: o.Name})
				}
			}
			return nil
		})
		if err != nil {
			return after, false, err
		}
		after = scores[len(scores)-1].id
		if len(scores) < 500 {
			return after, true, nil
		}
		if time.Now().After(until) {
			return after, false, nil
		}
	}
}

type score struct{ id, total int64 }

func tallied(ctx context.Context, q Queryer, query string, args []any, rules int) ([]score, error) {
	var scores []score
	err := Each(ctx, q, query, args, func(rows *sql.Rows) error {
		values, into := make([]int64, rules+1), make([]any, rules+1)
		for i := range values {
			into[i] = &values[i]
		}
		if err := rows.Scan(into...); err != nil {
			return err
		}
		sc := score{id: values[0]}
		for _, n := range values[1:] {
			sc.total += n
		}
		scores = append(scores, sc)
		return nil
	})
	return scores, err
}

type tally struct {
	object, field string
	rules         func(context.Context, *sql.Tx) ([]PointRule, error)
}

func (e *Engine) Tallied(object, field string, rules func(context.Context, *sql.Tx) ([]PointRule, error)) {
	e.tallies = append(e.tallies, tally{object, field, rules})
}

func (w *Work) retally() error {
	if len(w.touched) == 0 {
		return nil
	}
	for _, t := range w.e.tallies {
		o, err := w.C.Object(t.object)
		if err != nil {
			return err
		}
		f := o.byName[t.field]
		rules, err := t.rules(w.Ctx, w.Tx)
		if err != nil {
			return err
		}
		ids := map[int64]bool{}
		for _, ch := range w.touched {
			if ch.Object.Table == o.Table {
				ids[ch.ID] = true
			}
			for _, ru := range rules {
				if table, column, ok := strings.Cut(ru.Each, "."); ok && table == ch.Object.Table {
					for _, v := range []any{ch.Values[column], ch.Old[column]} {
						if id := Num(v); id != 0 {
							ids[id] = true
						}
					}
				}
			}
		}
		list := slices.Sorted(maps.Keys(ids))
		for len(list) > 0 {
			n := min(len(list), 500)
			raw, _ := json.Marshal(list[:n])
			list = list[n:]
			query, args, err := w.e.TallySQL(w.C, o, rules, "r.id IN (SELECT value FROM json_each(:ids))", sql.Named("ids", string(raw)))
			var broken *Error
			if errors.As(err, &broken) {
				break
			} else if err != nil {
				return err
			}
			scores, err := tallied(w.Ctx, w.Tx, query, args, len(rules))
			if err != nil {
				return err
			}
			for _, sc := range scores {
				if err := w.Exec(fmt.Sprintf(`UPDATE %s SET %s = ? WHERE id = ? AND %[2]s IS NOT ?`, Ident(o.Table), Ident(f.Column)), sc.total, sc.id, sc.total); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (e *Engine) Earned(ctx context.Context, v *Viewer, object string, id int64, rules []PointRule) (map[int64]int64, error) {
	if _, err := e.Get(ctx, v, object, id, []string{"id"}); err != nil {
		return nil, err
	}
	c := e.Catalog()
	o := c.ByName[object]
	var told []PointRule
	for _, ru := range rules {
		if ru.Criteria != "" {
			f, err := c.Formula(ru.Criteria, Place{Object: o.Name, Gives: Checkbox})
			if err != nil {
				continue
			}
			hidden := false
			for _, n := range f.Names() {
				if x := c.ByName[n.Object]; x != nil && x.byName[n.Field] != nil {
					hidden = hidden || e.Access.Field(v, x.byName[n.Field]) == "hidden"
				}
			}
			if hidden {
				continue
			}
		}
		told = append(told, ru)
	}
	query, args, err := e.TallySQL(c, o, told, "r.id = :id", sql.Named("id", id))
	if err != nil {
		return nil, err
	}
	earned := map[int64]int64{}
	err = Each(ctx, e.db, query, args, func(rows *sql.Rows) error {
		values, into := make([]int64, len(told)+1), make([]any, len(told)+1)
		for i := range values {
			into[i] = &values[i]
		}
		if err := rows.Scan(into...); err != nil {
			return err
		}
		for i, ru := range told {
			earned[ru.ID] = values[i+1]
		}
		return nil
	})
	return earned, err
}

type Spread struct {
	Records int64      `json:"records"`
	Scores  [][2]int64 `json:"scores"`
	Touches []int64    `json:"touches"`
	Sampled bool       `json:"sampled"`
}

func (e *Engine) Spread(ctx context.Context, v *Viewer, object string, rules []PointRule) (*Spread, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	c := e.Catalog()
	o, err := c.Object(object)
	if err != nil {
		return nil, err
	}
	rules = slices.Clone(rules)
	for i, ru := range rules {
		if _, _, err := e.TallySQL(c, o, []PointRule{ru}, "1"); err != nil {
			if o.base == nil || e.CheckRules(o.base.Name, []PointRule{ru}) != nil {
				return nil, err
			}
			rules[i] = PointRule{}
		}
	}
	out := &Spread{Scores: [][2]int64{}, Touches: make([]int64, len(rules))}
	totals := map[int64]int64{}
	for after, page := int64(0), 0; ; page++ {
		query, args, err := e.TallySQL(c, o, rules, "r.id > :after", sql.Named("after", after))
		if err != nil {
			return nil, err
		}
		read := 0
		err = Each(ctx, e.db, query, args, func(rows *sql.Rows) error {
			values, into := make([]int64, len(rules)+1), make([]any, len(rules)+1)
			for i := range values {
				into[i] = &values[i]
			}
			if err := rows.Scan(into...); err != nil {
				return err
			}
			var total int64
			for i, n := range values[1:] {
				if total += n; n != 0 {
					out.Touches[i]++
				}
			}
			totals[total]++
			after = values[0]
			read++
			return nil
		})
		if err != nil {
			return nil, err
		}
		out.Records += int64(read)
		if read < 500 {
			break
		}
		if page == 49 {
			out.Sampled = true
			break
		}
	}
	for _, total := range slices.Sorted(maps.Keys(totals)) {
		out.Scores = append(out.Scores, [2]int64{total, totals[total]})
	}
	return out, nil
}
