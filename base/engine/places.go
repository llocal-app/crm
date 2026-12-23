package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// KeepsPlaces has a place kept for each person and team of a move who isn't here, as for somebody who left, under the name
// they had there. All that was theirs names them, opens nothing to anybody, and is theirs once they come.
func (e *Engine) KeepsPlaces() { e.keepsPlaces = true }

const placeOf = "import:"

func (l *loader) placeFor(ctx context.Context, q Queryer, table, ref string) (id int64, err error) {
	if id = l.places[table+ref]; id != 0 {
		return id, nil
	}
	name, email := ref, ""
	for _, u := range l.r.Manifest.Users {
		if u.ID == ref && u.Team == (table == "_group") {
			name, email = cmp.Or(u.Name, u.Email, ref), u.Email
		}
	}
	columns, marks, args := "llocal_id, name, gone_at", "?, ?, ?", []any{placeOf + l.r.Source + ":" + ref, name, l.e.Stamp()}
	if table == "_user" {
		columns, marks, args = columns+", email, is_owner", marks+", ?, 0", append(args, email)
	}
	err = q.QueryRowContext(ctx, fmt.Sprintf(`INSERT INTO %s (%s) VALUES (%s) ON CONFLICT (llocal_id) DO UPDATE SET name = excluded.name RETURNING id`, table, columns, marks), args...).Scan(&id)
	l.places[table+ref] = id
	return id, err
}

// placeNamed is the place of a team by the name it has there.
func (l *loader) placeNamed(ctx context.Context, q Queryer, name string) (int64, error) {
	for _, u := range l.r.Manifest.Users {
		if u.Team && strings.EqualFold(u.Name, name) {
			return l.placeFor(ctx, q, "_group", u.ID)
		}
	}
	return 0, nil
}

// cameSince pairs the places kept with who has come since: people by their email, teams by their name.
const cameSince = `SELECT '_user' AS tbl, p.id AS place, min(u.id) AS came FROM _user p JOIN _user u ON lower(u.email) = lower(p.email) AND u.gone_at IS NULL WHERE p.email <> '' AND p.llocal_id LIKE '` + placeOf + `%' GROUP BY p.id
	UNION ALL SELECT '_group', p.id, min(g.id) FROM _group p JOIN _group g ON g.name = p.name COLLATE NOCASE AND g.gone_at IS NULL WHERE p.llocal_id LIKE '` + placeOf + `%' GROUP BY p.id`

const placesKept = `SELECT EXISTS (SELECT 1 FROM _user WHERE llocal_id LIKE '` + placeOf + `%') OR EXISTS (SELECT 1 FROM _group WHERE llocal_id LIKE '` + placeOf + `%')`

var kindIn = map[string]string{"_user": "user", "_group": "team"}

type naming struct{ table, column, only string }

// namedIn is where a field names a person, or a team, and no foreign key says so.
func (e *Engine) namedIn(table string) (in []naming) {
	var fields []int64
	for _, f := range e.Catalog().FieldByID {
		if f.Lookup == kindIn[table] && f.Column != "" {
			in, fields = append(in, naming{f.Object.Table, f.Column, ""}), append(fields, f.ID)
		}
	}
	for _, held := range [][2]string{{"field_history", "old_value"}, {"field_history", "new_value"}, {"field_span", "value"}, {"field_span", "was"}} {
		in = append(in, naming{held[0], held[1], " AND field_id IN (" + Ints(fields) + ")"})
	}
	return in
}

// takesPlace gives all that names a place to whoever it was kept for.
func (e *Engine) takesPlace(ctx context.Context, table string, place, to int64) error {
	records := map[string]bool{}
	for _, o := range e.Catalog().Objects {
		records[o.Table] = true
	}
	err := e.Write(ctx, importer(), func(w *Work) error {
		pointing, err := Table(w.Ctx, w.Tx, `SELECT t.name AS tbl, k."from" AS col FROM sqlite_schema t, pragma_foreign_key_list(t.name) k WHERE t.type = 'table' AND k."table" = ?`, table)
		if err != nil {
			return err
		}
		for _, p := range pointing {
			in, col := Ident(Str(p["tbl"])), Ident(Str(p["col"]))
			if err := w.Exec(fmt.Sprintf(`UPDATE OR IGNORE %s SET %s = ? WHERE %[2]s = ?`, in, col), to, place); err != nil {
				return err
			}
			// What they had here already they have once.
			if !records[Str(p["tbl"])] {
				if err := w.Exec(fmt.Sprintf(`DELETE FROM %s WHERE %s = ?`, in, col), place); err != nil {
					return err
				}
			}
		}
		for _, in := range e.namedIn(table) {
			has := func(id int64) string { return fmt.Sprintf(`instr(';' || %s || ';', ';%d;')`, Ident(in.column), id) }
			change := func(by, only string) error {
				return w.Exec(fmt.Sprintf(`UPDATE %s SET %s = trim(replace(';' || %[2]s || ';', ';%d;', '%s'), ';') WHERE %s%s%s`, Ident(in.table), Ident(in.column), place, by, has(place), in.only, only))
			}
			if err := change(";", " AND "+has(to)); err != nil {
				return err
			}
			if err := change(fmt.Sprintf(";%d;", to), ""); err != nil {
				return err
			}
		}
		if err := w.Exec(`UPDATE conversation SET audience = ? WHERE audience = ?`, fmt.Sprint(kindIn[table], ":", to), fmt.Sprint(kindIn[table], ":", place)); err != nil {
			return err
		}
		return e.renamesPlace(w, table, place, to)
	})
	if err != nil {
		return err
	}
	if _, err := e.db.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE id = ?`, table), place); err != nil && !strings.Contains(err.Error(), "constraint") {
		return err
	}
	e.flows.Store(nil)
	return e.Load(ctx)
}

// renamesPlace changes the place where Setup's own words name it.
func (e *Engine) renamesPlace(w *Work, table string, place, to int64) error {
	for _, part := range e.setupTables {
		if part.IDs == nil {
			continue
		}
		rows, err := Table(w.Ctx, w.Tx, fmt.Sprintf(`SELECT * FROM %s`, Ident(part.Table)))
		if err != nil {
			return err
		}
		keys, err := Table(w.Ctx, w.Tx, `SELECT name FROM pragma_table_info(?) WHERE pk > 0`, part.Table)
		if err != nil {
			return err
		}
		for _, row := range rows {
			named, holds := maps.Clone(row), false
			part.IDs(e, named, func(in string, one any) any {
				if in != table || WholeNum(one) != place {
					return one
				}
				holds = true
				return to
			})
			if !holds {
				continue
			}
			var sets, is []string
			var args, at []any
			for col, v := range named {
				if fmt.Sprint(v) == fmt.Sprint(row[col]) {
					continue
				}
				switch v.(type) {
				case []any, map[string]any:
					text, _ := json.Marshal(v)
					v = string(text)
				}
				sets, args = append(sets, Ident(col)+" = ?"), append(args, v)
			}
			for _, k := range keys {
				is, at = append(is, Ident(Str(k["name"]))+" = ?"), append(at, row[Str(k["name"])])
			}
			that := Ident(part.Table) + ` %s WHERE ` + strings.Join(is, " AND ")
			if err := w.Exec(`UPDATE OR IGNORE `+fmt.Sprintf(that, `SET `+strings.Join(sets, ", ")), append(args, at...)...); err != nil {
				return err
			}
			// Where they hold it already, once is enough.
			if slices.ContainsFunc(keys, func(k map[string]any) bool {
				return fmt.Sprint(named[Str(k["name"])]) != fmt.Sprint(row[Str(k["name"])])
			}) {
				if err := w.Exec(`DELETE FROM `+fmt.Sprintf(that, ""), at...); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// emptyPlaces takes the places away once nothing a move brought is left.
func (e *Engine) emptyPlaces(ctx context.Context, source string) error {
	for _, table := range []string{"_user", "_group"} {
		places, err := idsIn(ctx, e.db, fmt.Sprintf(`SELECT id FROM %s WHERE substr(llocal_id, 1, length(?1)) = ?1`, table), placeOf+source+":")
		if err != nil {
			return err
		}
		if len(places) == 0 {
			continue
		}
		named := map[string]bool{}
		for _, in := range e.namedIn(table) {
			if err := Each(ctx, e.db, fmt.Sprintf(`SELECT DISTINCT %s FROM %s WHERE %[1]s IS NOT NULL%[3]s`, Ident(in.column), Ident(in.table), in.only), nil, func(rows *sql.Rows) error {
				var ids string
				err := rows.Scan(&ids)
				for _, id := range strings.Split(ids, ";") {
					named[id] = true
				}
				return err
			}); err != nil {
				return err
			}
		}
		for _, place := range places {
			if named[fmt.Sprint(place)] {
				continue
			}
			if _, err := e.db.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE id = ?`, table), place); err != nil && !strings.Contains(err.Error(), "constraint") {
				return err
			}
		}
	}
	return nil
}
