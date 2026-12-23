package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
)

// spot is a record, or a row of Setup by its table.
type spot struct {
	table string
	id    int64
}

const aRecord = "record"

// resting is what of a move an undo leaves: what somebody changed or wrote on since, and what something of their own rests on.
// Each stays whole, with all it points at and all that is part of it, or it would be left without its settings or its people.
type resting struct {
	e    *Engine
	ctx  context.Context
	run  int64
	of   string
	kind map[int64]*Object
	made map[spot]map[string]any
	with map[spot][]spot
	stay map[spot]bool
}

func (e *Engine) resting(ctx context.Context, run int64) (*resting, error) {
	r := &resting{e: e, ctx: context.WithoutCancel(ctx), run: run, of: fmt.Sprintf(`(SELECT id FROM import_run WHERE id = %d OR state = 'undone' AND source = (SELECT source FROM import_run WHERE id = %[1]d))`, run),
		kind: map[int64]*Object{}, made: map[spot]map[string]any{}, with: map[spot][]spot{}, stay: map[spot]bool{}}
	c, came := e.Catalog(), `(SELECT record_id FROM external_ref WHERE import_run_id IN `+r.of+`)`
	if err := Each(ctx, e.db, `SELECT id, object_id FROM record WHERE id IN `+came, nil, func(rows *sql.Rows) error {
		var id, kind int64
		err := rows.Scan(&id, &kind)
		r.kind[id] = c.ByID[kind]
		return err
	}); err != nil {
		return nil, err
	}
	roots, err := r.setup()
	if err != nil {
		return nil, err
	}
	worked, err := idsIn(ctx, e.db, `SELECT id FROM record r WHERE id IN `+came+` AND (updated_by IS NOT NULL OR EXISTS (SELECT 1 FROM conversation_link WHERE record_id = r.id AND created_by IS NOT NULL)
		OR EXISTS (SELECT 1 FROM file WHERE record_id = r.id AND created_by IS NOT NULL))`)
	if err != nil {
		return nil, err
	}
	for _, id := range worked {
		roots = append(roots, spot{aRecord, id})
	}
	for _, o := range c.Objects {
		if !o.Stored() {
			continue
		}
		others, err := Table(ctx, e.db, `SELECT t.* FROM `+Ident(o.Table)+` t JOIN record r ON r.id = t.id WHERE r.object_id = ? AND t.id NOT IN `+came, o.ID)
		if err != nil {
			return nil, err
		}
		for _, row := range others {
			roots = append(roots, r.points(o, row)...)
		}
	}
	for _, one := range roots {
		if err := r.keep(one); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// setup reads the rows the move made in Setup and what goes with what, and gives the things that hold from there.
func (r *resting) setup() (roots []spot, err error) {
	made, err := Table(r.ctx, r.e.db, `SELECT tbl, made, was FROM import_set WHERE import_run_id IN `+r.of)
	if err != nil {
		return nil, err
	}
	was := map[spot]string{}
	for _, m := range made {
		was[spot{Str(m["tbl"]), Num(m["made"])}] = Str(m["was"])
	}
	for _, part := range r.e.setupTables {
		rows, err := Table(r.ctx, r.e.db, `SELECT * FROM `+Ident(part.Table))
		if err != nil {
			return nil, err
		}
		// Whom a thing is shared with goes with the thing, and is no use of it.
		shares := part.Table == "share" || part.Table == "star"
		for n, row := range rows {
			at, of, says := spot{part.Table, Num(row["id"])}, spot{aRecord, Num(row[part.Of])}, r.says(&part, row)
			before, ours := was[at]
			if at.id == 0 {
				at.id, ours = int64(-1-n), r.kind[of.id] != nil
			}
			if !ours {
				// A record that leaves takes itself out of what the company's own Setup says.
				for _, one := range says {
					if !shares && one.table != aRecord {
						roots = append(roots, one)
					}
				}
				continue
			}
			if r.made[at], r.with[at] = row, append(r.with[at], says...); r.kind[of.id] != nil {
				r.with[of] = append(r.with[of], at)
			}
			for _, one := range says {
				if shares && one.table != aRecord {
					r.with[one] = append(r.with[one], at)
				}
			}
			if now, _ := json.Marshal(row); before != "" && string(now) != before {
				roots = append(roots, at)
			}
		}
	}
	keys, err := Table(r.ctx, r.e.db, `SELECT t.name AS tbl, k."from" AS col, k."table" AS held, k.on_delete = 'CASCADE' AS follows, EXISTS (SELECT 1 FROM pragma_table_info(t.name) WHERE name = 'id') AS has_id
		FROM sqlite_schema t, pragma_foreign_key_list(t.name) k WHERE t.type = 'table'`)
	if err != nil {
		return nil, err
	}
	for _, key := range keys {
		if r.e.Catalog().setupTable(Str(key["held"])) == nil || Num(key["has_id"]) == 0 {
			continue
		}
		rows, err := Table(r.ctx, r.e.db, fmt.Sprintf(`SELECT id, %[2]s AS held FROM %[1]s WHERE %[2]s IS NOT NULL`, Ident(Str(key["tbl"])), Ident(Str(key["col"]))))
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			from, to := spot{Str(key["tbl"]), Num(row["id"])}, spot{Str(key["held"]), Num(row["held"])}
			switch {
			case r.made[from] != nil:
				if r.with[from] = append(r.with[from], to); Num(key["follows"]) == 1 {
					r.with[to] = append(r.with[to], from)
				}
			case r.kind[from.id] != nil && r.kind[from.id].Table == from.table:
				r.with[spot{aRecord, from.id}] = append(r.with[spot{aRecord, from.id}], to)
			default:
				roots = append(roots, to)
			}
		}
	}
	return roots, nil
}

// says are the things a row of Setup names in its own words.
func (r *resting) says(part *SetupTable, row map[string]any) (all []spot) {
	name := func(table string, id any) any {
		all = append(all, spot{table, WholeNum(id)})
		return nil
	}
	if part.IDs != nil {
		part.IDs(r.e, maps.Clone(row), name)
	}
	if part.Says != nil {
		part.Says(r.e, row, func(table string, id int64) { name(table, id) })
	}
	return all
}

// points are the records and the rows of Setup that a record's own fields hold.
func (r *resting) points(o *Object, row map[string]any) (all []spot) {
	for _, f := range o.Fields {
		to := f.Target
		if to == nil {
			to = f.Of
		}
		if to == nil || f.Column == "" || row[f.Column] == nil || to.Kind == "kit" {
			continue
		}
		for _, id := range strings.Split(TextOf(row[f.Column]), ";") {
			all = append(all, spot{aRecord, WholeNum(id)})
		}
	}
	for _, part := range r.e.setupTables {
		for _, held := range part.Held {
			if object, field, _ := strings.Cut(held, "."); object == o.Name && row[field] != nil {
				all = append(all, spot{part.Table, Num(row[field])})
			}
		}
	}
	return all
}

// keep has one thing of the move stay, and with it all that it can't be without.
func (r *resting) keep(one spot) error {
	for next := []spot{one}; len(next) > 0; {
		one, next = next[0], next[1:]
		o := r.kind[one.id]
		if one.table != aRecord {
			o = nil
		}
		if r.stay[one] || o == nil && r.made[one] == nil {
			continue
		}
		r.stay[one] = true
		next = append(next, r.with[one]...)
		if o == nil {
			continue
		}
		rows, err := Table(r.ctx, r.e.db, `SELECT * FROM `+Ident(o.Table)+` WHERE id = ?`, one.id)
		if err != nil {
			return err
		}
		for _, row := range rows {
			next = append(next, r.points(o, row)...)
		}
	}
	return nil
}
