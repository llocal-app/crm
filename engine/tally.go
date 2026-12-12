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
)

// PointRule is a number of points a record earns: while a formula over it holds, or for each
// row of a table that points at it by a foreign key ("campaign_member.person_id"); or once,
// for a person who replied by mail ("replied") or had a meeting that has ended ("met").
type PointRule struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Criteria string `json:"criteria,omitempty"`
	Each     string `json:"each,omitempty"`
	Points   int64  `json:"points"`
}

// tallySQL is a statement that reads, for each record of the object that where lets
// through, its id and what each rule earns it. It is the engine's own read, for nobody.
func (e *Engine) tallySQL(c *Catalog, o *Object, rules []PointRule, where string, args ...any) (string, []any, error) {
	s := e.sel(c, nil, o, true)
	s.restrict(&Query{free: true})
	cols := []string{"r.id"}
	for _, ru := range rules {
		switch {
		case ru.Criteria != "":
			f, err := Parse(ru.Criteria, formulas{c: c}, Place{Object: o.Name, Gives: Checkbox})
			if err != nil {
				return "", nil, refuse(400, "%s: %s", ru.Name, err)
			}
			x, err := f.SQL(func(ref Ref) string {
				n := s.root
				for _, p := range ref.Path {
					n = s.follow(n, n.o.byName[p])
				}
				if ref.Field == "id" {
					return n.rec + ".id"
				}
				return s.column(n, n.o.byName[ref.Field])
			})
			if err != nil {
				return "", nil, refuse(400, "%s: %s", ru.Name, err)
			}
			cols = append(cols, fmt.Sprintf("CASE WHEN coalesce(%s, 0) THEN %d ELSE 0 END", x, ru.Points))
		case ru.Each == "replied":
			// Once, for a person who has written back by mail.
			cols = append(cols, fmt.Sprintf(`CASE WHEN EXISTS (SELECT 1 FROM endpoint ep JOIN participant p ON p.endpoint_id = ep.id AND p.role = 'from' JOIN item i ON i.id = p.item_id
				WHERE ep.person_id = r.id AND i.kind = 'email' AND i.direction = 'in') THEN %d ELSE 0 END`, ru.Points))
		case ru.Each == "met":
			// Once, for a person with a meeting held: one that has ended and is not in the bin.
			cols = append(cols, fmt.Sprintf(`CASE WHEN EXISTS (SELECT 1 FROM event x JOIN record xr ON xr.id = x.id WHERE x.who_id = r.id AND xr.deleted_at IS NULL
				AND x.end_at <= :now AND (x.type = 'Meeting' OR x.booking_page_id IS NOT NULL)) THEN %d ELSE 0 END`, ru.Points))
		case ru.Each != "":
			table, column, _ := strings.Cut(ru.Each, ".")
			found := false
			for _, p := range c.pointers {
				found = found || p.table == table && p.column == column && (p.parent == o.Table || p.parent == "record")
			}
			if !found {
				return "", nil, refuse(400, "%s: nothing called %s points at %s.", ru.Name, ru.Each, strings.ToLower(o.Plural))
			}
			cols = append(cols, fmt.Sprintf("%d * (SELECT count(*) FROM %s x WHERE x.%s = r.id)", ru.Points, ident(table), ident(column)))
		default:
			cols = append(cols, "0")
		}
	}
	s.where = append(s.where, where)
	query, all := s.sql(strings.Join(cols, ", "), " ORDER BY r.id LIMIT 500")
	return query, append(args, all...), nil
}

// CheckRules says whether rules can be worked out over an object's records, with the
// sentence that says why not.
func (e *Engine) CheckRules(object string, rules []PointRule) error {
	c := e.Catalog()
	o, err := c.Object(object)
	if err != nil {
		return err
	}
	_, _, err = e.tallySQL(c, o, rules, "1")
	return err
}

// Tally keeps a number field the engine alone writes as the sum of what rules earn each
// record, for the records after an id, until a slice's time is up: a job's work. It answers
// the last record it reached, and whether that was the last there is.
func (e *Engine) Tally(ctx context.Context, object, field string, rules []PointRule, after int64, until time.Time) (int64, bool, error) {
	c := e.Catalog()
	o, err := c.Object(object)
	if err != nil {
		return after, false, err
	}
	f := o.byName[field]
	if f == nil || !f.ReadOnly || f.Column == "" || f.as() != "number" {
		return after, false, fmt.Errorf("%s is not a number only the engine writes", field)
	}
	for {
		query, args, err := e.tallySQL(c, o, rules, "r.id > :after", sql.Named("after", after))
		if err != nil {
			return after, false, err
		}
		scores, err := tallied(ctx, e.db, query, args, len(rules))
		if err != nil || len(scores) == 0 {
			return after, err == nil, err
		}
		err = e.write(ctx, nil, func(w *work) error {
			for _, sc := range scores {
				res, err := w.tx.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET %s = ? WHERE id = ? AND %[2]s IS NOT ?`, ident(f.object.Table), ident(f.Column)), sc.total, sc.id, sc.total)
				if err != nil {
					return err
				}
				if n, _ := res.RowsAffected(); n > 0 {
					w.events = append(w.events, Event{Object: o.Name})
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

// tallied reads what a tally's statement answers: each record and the sum its rules earn it.
func tallied(ctx context.Context, q queryer, query string, args []any, rules int) ([]score, error) {
	var scores []score
	err := each(ctx, q, query, args, func(rows *sql.Rows) error {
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

// A tally kept up in every write: the object and field (see Tally), and the rules it sums.
type tally struct {
	object, field string
	rules         func(context.Context, *sql.Tx) ([]PointRule, error)
}

// Tallied has the engine keep a tally up to date in the very write that makes or changes a
// record of the object, or a row that points at one through a rule's Each, whatever way it
// came in: a form, a tool, an import, a convert, a flow. The job that walks every record
// stays, for what a rule's new wording changes.
func (e *Engine) Tallied(object, field string, rules func(context.Context, *sql.Tx) ([]PointRule, error)) {
	e.tallies = append(e.tallies, tally{object, field, rules})
}

// retally works out again, before the write commits, the tallies of the records it touched.
func (w *work) retally() error {
	if len(w.touched) == 0 {
		return nil
	}
	for _, t := range w.e.tallies {
		o, err := w.c.Object(t.object)
		if err != nil {
			return err
		}
		f := o.byName[t.field]
		rules, err := t.rules(w.ctx, w.tx)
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
						if id := num(v); id != 0 {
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
			query, args, err := w.e.tallySQL(w.c, o, rules, "r.id IN (SELECT value FROM json_each(:ids))", sql.Named("ids", string(raw)))
			var broken *Error
			if errors.As(err, &broken) {
				break // a rule that can no longer be read stops the job, which Setup shows; never a save
			} else if err != nil {
				return err
			}
			scores, err := tallied(w.ctx, w.tx, query, args, len(rules))
			if err != nil {
				return err
			}
			for _, sc := range scores {
				if err := w.exec(fmt.Sprintf(`UPDATE %s SET %s = ? WHERE id = ? AND %[2]s IS NOT ?`, ident(o.Table), ident(f.Column)), sc.total, sc.id, sc.total); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// Earned is what each rule earns one record, by the rule's id, as the viewer may be told:
// a rule that reads a field hidden from them is left out. Nothing when they may not read it.
func (e *Engine) Earned(ctx context.Context, v *Viewer, object string, id int64, rules []PointRule) (map[int64]int64, error) {
	if _, err := e.get(ctx, v, object, id, []string{"id"}); err != nil {
		return nil, err
	}
	c := e.Catalog()
	o := c.objects[object]
	var told []PointRule
	for _, ru := range rules {
		if ru.Criteria != "" {
			f, err := Parse(ru.Criteria, formulas{c: c}, Place{Object: o.Name, Gives: Checkbox})
			if err != nil {
				continue
			}
			hidden := false
			for _, n := range f.Names() {
				if x := c.objects[n.Object]; x != nil && x.byName[n.Field] != nil {
					hidden = hidden || e.Access.Field(v, x.byName[n.Field]) == "hidden"
				}
			}
			if hidden {
				continue
			}
		}
		told = append(told, ru)
	}
	query, args, err := e.tallySQL(c, o, told, "r.id = :id", sql.Named("id", id))
	if err != nil {
		return nil, err
	}
	earned := map[int64]int64{}
	err = each(ctx, e.db, query, args, func(rows *sql.Rows) error {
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

// Spread is how an object's records would fall across scores under rules, none of it
// written: how many records come to each total, and how many each rule gives points to.
type Spread struct {
	Records int64      `json:"records"`
	Scores  [][2]int64 `json:"scores"`  // a total and how many records come to it, lowest first
	Touches []int64    `json:"touches"` // for each rule, in order, the records it gives points to
	Sampled bool       `json:"sampled"` // only the first 25,000 records were read
}

// Spread reads what rules would earn each of an object's records, for an Admin to see what
// a change to them would do before saving it. A rule about a field these records lack (a
// contact's, asked of leads) earns them nothing.
func (e *Engine) Spread(ctx context.Context, v *Viewer, object string, rules []PointRule) (*Spread, error) {
	if err := admin(v); err != nil {
		return nil, err
	}
	c := e.Catalog()
	o, err := c.Object(object)
	if err != nil {
		return nil, err
	}
	rules = slices.Clone(rules)
	for i, ru := range rules {
		if _, _, err := e.tallySQL(c, o, []PointRule{ru}, "1"); err != nil {
			if o.base == nil || e.CheckRules(o.base.Name, []PointRule{ru}) != nil {
				return nil, err
			}
			rules[i] = PointRule{}
		}
	}
	out := &Spread{Scores: [][2]int64{}, Touches: make([]int64, len(rules))}
	totals := map[int64]int64{}
	for after, page := int64(0), 0; ; page++ {
		query, args, err := e.tallySQL(c, o, rules, "r.id > :after", sql.Named("after", after))
		if err != nil {
			return nil, err
		}
		read := 0
		err = each(ctx, e.db, query, args, func(rows *sql.Rows) error {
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
