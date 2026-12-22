package engine

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"slices"
	"strings"
)

type term struct {
	sql  string
	args []any
}

func (t term) String() string { return fmt.Sprint(t.sql, t.args) }

func is(v any) term {
	if v == "" {
		v = nil
	}
	return term{"?", []any{v}}
}

func plain(v string) term { return term{"?", []any{v}} }

func objectID(name string) term {
	return term{`(SELECT id FROM _object WHERE name = ?)`, []any{name}}
}

func fieldID(object, name string) term {
	return term{`(SELECT f.id FROM _field f JOIN _object o ON o.id = f.object_id WHERE o.name = ? AND f.name = ? AND f.removed_at IS NULL)`, []any{object, name}}
}

func valueID(object, field, value string) term {
	id := fieldID(object, field)
	return term{`(SELECT id FROM _picklist_value WHERE field_id = ` + id.sql + ` AND value = ?)`, append(id.args, value)}
}

func pipelineID(object, name string) term {
	return term{`(SELECT p.id FROM pipeline p JOIN _object o ON o.id = p.object_id WHERE o.name = ? AND p.name = ?)`, []any{object, name}}
}

func stageID(object, pipeline, name string) term {
	id := pipelineID(object, pipeline)
	return term{`(SELECT id FROM stage WHERE pipeline_id = ` + id.sql + ` AND name = ?)`, append(id.args, name)}
}

type columns map[string]term

func (c columns) list(each func(name string, t term) string, between string) (string, []any) {
	var parts []string
	var args []any
	for _, name := range slices.Sorted(maps.Keys(c)) {
		parts, args = append(parts, each(name, c[name])), append(args, c[name].args...)
	}
	return strings.Join(parts, between), args
}

type fact struct {
	table    string
	key, set columns
	amends   bool
	first    columns
}

func (f fact) String() string {
	key, args := f.key.list(func(name string, t term) string { return name + t.sql }, " ")
	return fmt.Sprint(f.table, f.amends, key, args)
}

func (f fact) where() (string, []any) {
	return f.key.list(func(name string, t term) string { return name + " IS " + t.sql }, " AND ")
}

func (f fact) insert() (string, []any) {
	all := maps.Clone(f.key)
	maps.Copy(all, f.set)
	maps.Copy(all, f.first)
	values, args := all.list(func(_ string, t term) string { return t.sql }, ", ")
	return fmt.Sprintf(`INSERT INTO %s (%s) VALUES (%s) ON CONFLICT DO NOTHING`, f.table, strings.Join(slices.Sorted(maps.Keys(all)), ", "), values), args
}

var leaves = map[string]string{
	"_tab": `DELETE FROM _tab`, "_picklist_dependency": `DELETE FROM _picklist_dependency`, "stage_field": `DELETE FROM stage_field`,
	"_picklist_value": `UPDATE _picklist_value SET is_active = 0, is_default = 0`,
}

func carry(ctx context.Context, tx *sql.Tx, was, now []fact) error {
	exec := func(f fact, query string, args []any) error {
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		return nil
	}
	before := map[string]fact{}
	for _, f := range was {
		before[f.String()] = f
	}
	for _, f := range now {
		old, had := before[f.String()]
		delete(before, f.String())
		if !had && !f.amends {
			query, args := f.insert()
			if err := exec(f, query, args); err != nil {
				return err
			}
			continue
		}
		where, keys := f.where()
		for _, name := range slices.Sorted(maps.Keys(f.set)) {
			to, from := f.set[name], is(nil)
			if t, ok := old.set[name]; ok {
				from = t
			}
			if to.String() != from.String() {
				if err := exec(f, fmt.Sprintf(`UPDATE %s SET %s = %s WHERE %s AND %[2]s IS %[5]s`, f.table, name, to.sql, where, from.sql), slices.Concat(to.args, keys, from.args)); err != nil {
					return err
				}
			}
		}
	}
	for _, f := range was {
		if _, gone := before[f.String()]; gone && !f.amends && leaves[f.table] != "" {
			where, keys := f.where()
			if err := exec(f, leaves[f.table]+" WHERE "+where, keys); err != nil {
				return err
			}
		}
	}
	return nil
}
