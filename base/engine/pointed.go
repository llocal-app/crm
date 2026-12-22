package engine

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
)

type pointed struct {
	asked map[*Object][]int64
	named map[pointedAt]string
}

type pointedAt struct {
	object *Object
	id     int64
}

func newPointed() *pointed { return &pointed{map[*Object][]int64{}, map[pointedAt]string{}} }

func (p *pointed) ask(f *Field, values ...any) {
	to := cmp.Or(f.Target, f.Of)
	if to == nil {
		return
	}
	for _, v := range values {
		p.asked[to] = append(p.asked[to], several(v)...)
	}
}

func (p *pointed) called(f *Field, v any) any {
	names := []any{}
	for _, id := range several(v) {
		if name := p.named[pointedAt{cmp.Or(f.Target, f.Of), id}]; name != "" {
			names = append(names, name)
		} else {
			names = append(names, nil)
		}
	}
	if f.Of != nil {
		return names
	}
	return append(names, nil)[0]
}

// shown is what a field points at and what that is called, without what its reader may not see.
func (p *pointed) shown(f *Field, v any) (at, called any) {
	var ids, names []any
	for _, id := range several(v) {
		if name := p.named[pointedAt{cmp.Or(f.Target, f.Of), id}]; name != "" {
			ids, names = append(ids, id), append(names, name)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	if f.Of != nil {
		return ids, names
	}
	return ids[0], names[0]
}

func (p *pointed) find(ctx context.Context, e *Engine, v *Viewer) error {
	for o, ids := range p.asked {
		in := Ints(append(ids, 0))
		query, args := fmt.Sprintf(`SELECT id, name FROM %s WHERE id IN (%s)`, Ident(o.Table), in), []any(nil)
		if !o.unregistered() {
			s := e.Select(e.Catalog(), v, o, false)
			s.restrict(&Query{any: true})
			name, _, err := s.path("name")
			if err != nil {
				return err
			}
			s.Where = append(s.Where, "r.id IN ("+in+")", name+" IS NOT NULL")
			query, args = s.SQL("r.id, "+name, "")
		}
		if err := Each(ctx, e.db, query, args, func(rows *sql.Rows) error {
			var id int64
			var name string
			err := rows.Scan(&id, &name)
			p.named[pointedAt{o, id}] = name
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}
