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

	"github.com/llocal-app/crm/base/bundle"
)

// How the CRM is set up moves with its records: each table of setup is a part of the bundle,
// setup/<table>.ndjson, a row a line, its columns by name. A column that points at something
// says what by name, never by a number that means nothing in another CRM: {"object": "account"},
// {"field": "account.tier__c"}, {"user": "ana@acme.example"}, {"team": "Support"},
// {"record": "account:1204"}, {"stage": "opportunity/Prospecting"}, {"row": 7} (a row of a part
// carried before or after it). A load puts each row back with what it points at found here.
// Nothing secret is ever carried: what holds a key (connections, mailboxes, addresses flows
// call) is named in connect_again instead, to connect again.

// setupParts are the tables of setup a bundle carries, in the order a load puts them back.
var setupParts = []string{"folder", "report", "dashboard", "dashboard_tile", "report_schedule", "flow", "flow_version",
	"_validation_rule", "_list_view", "business_hours", "business_hours_interval", "holiday", "holiday_hours", "team_hours",
	"object_access", "field_access", "team_object", "setup_audit", "field_history"}

// setupStandard are the rows every CRM starts with, left out of an export: a CRM has its own.
var setupStandard = map[string]string{"report": "template IS NULL", "dashboard": "template IS NULL", "flow": "template IS NULL", "_list_view": "is_standard = 0",
	"flow_version": "flow_id IN (SELECT id FROM flow WHERE template IS NULL)", "dashboard_tile": "dashboard_id IN (SELECT id FROM dashboard WHERE template IS NULL)"}

// fieldLists are the columns that hold fields by their ids in JSON: a list view's columns,
// conditions and order.
var fieldLists = map[string][]string{"_list_view": {"columns", "filters", "sort"}}

// SetupParts adds tables of the app's setup to what a bundle carries, put back after the one named.
func (e *Engine) SetupParts(after string, tables ...string) {
	e.setupParts = slices.Insert(e.setupParts, slices.Index(e.setupParts, after)+1, tables...)
}

// ConnectAgain adds what else of the app's a move leaves behind, being secret.
func (e *Engine) ConnectAgain(what ...string) { e.connectAgain = append(e.connectAgain, what...) }

// connectAgain are what a move leaves behind, being secret.
var connectAgain = []string{
	"Addresses flows call: each is made again with a new secret, and the flows' Call steps pointed at it.",
	"Connections to other systems, and keys pasted to move in.",
	"People and teams, and which roles each holds: those are set at llocal.",
}

type fkey struct{ from, table string }

func foreignKeys(ctx context.Context, q Queryer, table string) ([]fkey, error) {
	var out []fkey
	err := Each(ctx, q, `SELECT "from", "table" FROM pragma_foreign_key_list(?)`, []any{table}, func(rows *sql.Rows) error {
		var k fkey
		err := rows.Scan(&k.from, &k.table)
		out = append(out, k)
		return err
	})
	return out, err
}

// exportSetup writes each part of setup into the bundle, and says them in the manifest.
func (e *Engine) exportSetup(ctx context.Context, w *bundle.Writer, m *bundle.Manifest) error {
	c := e.Catalog()
	var defaultHours int64
	if err := e.db.QueryRowContext(ctx, `SELECT coalesce(business_hours_id, 0) FROM company`).Scan(&defaultHours); err != nil {
		return err
	}
	for _, part := range e.setupParts {
		keys, err := foreignKeys(ctx, e.db, part)
		if err != nil {
			return err
		}
		if err := w.Setup(part); err != nil {
			return err
		}
		var n int64
		rows, err := Table(ctx, e.db, fmt.Sprintf(`SELECT * FROM %s WHERE %s`, Ident(part), cmp.Or(setupStandard[part], "1")))
		if err != nil {
			return err
		}
		for _, row := range rows {
			// Which business hours are the default goes with them, for a CRM that has none yet.
			if part == "business_hours" && Num(row["id"]) == defaultHours {
				row["is_default"] = true
			}
			for _, k := range keys {
				if row[k.from] == nil {
					continue
				}
				if row[k.from], err = e.portable(ctx, c, k.table, row[k.from]); err != nil {
					return err
				}
			}
			if part == "flow_version" {
				row["steps"] = e.portableSteps(ctx, Str(row["steps"]))
			}
			for _, col := range fieldLists[part] {
				row[col] = e.portableFields(ctx, c, Str(row[col]))
			}
			if err := w.Row(row); err != nil {
				return err
			}
			n++
		}
		m.Setup = append(m.Setup, bundle.SetupPart{Table: part, Count: n})
	}
	m.ConnectAgain = append(slices.Clone(e.connectAgain), connectAgain...)
	return nil
}

// portable is what an id a column holds points at, by name.
func (e *Engine) portable(ctx context.Context, c *Catalog, table string, v any) (any, error) {
	id, _ := v.(int64)
	var name string
	switch {
	case table == "_object":
		if o := c.ByID[id]; o != nil {
			return map[string]any{"object": o.Name}, nil
		}
	case table == "_field":
		for _, o := range c.Objects {
			for _, f := range o.Fields {
				if f.ID == id {
					return map[string]any{"field": o.Name + "." + f.Name}, nil
				}
			}
		}
	case table == "_user":
		if err := e.db.QueryRowContext(ctx, `SELECT email FROM _user WHERE id = ?`, id).Scan(&name); err == nil && name != "" {
			return map[string]any{"user": strings.ToLower(name)}, nil
		}
	case table == "_group":
		if err := e.db.QueryRowContext(ctx, `SELECT name FROM _group WHERE id = ?`, id).Scan(&name); err == nil {
			return map[string]any{"team": name}, nil
		}
	case table == "stage":
		if st := c.StageByID[id]; st != nil {
			for _, p := range c.Pipelines {
				if slices.Contains(p.Stages, st) {
					return map[string]any{"stage": p.Object + "/" + st.Name}, nil
				}
			}
		}
	case slices.Contains(e.setupParts, table):
		return map[string]any{"row": id}, nil
	default:
		var kind int64
		if err := e.db.QueryRowContext(ctx, `SELECT object_id FROM record WHERE id = ?`, id).Scan(&kind); err == nil && c.ByID[kind] != nil {
			return map[string]any{"record": fmt.Sprintf("%s:%d", c.ByID[kind].Name, id)}, nil
		}
	}
	return nil, nil
}

// stepNames are the columns of a step's that point at a table's row: a person, a team and its kind's own.
func (e *Engine) stepNames(kind string) map[string]string {
	names := map[string]string{"user": "_user", "team": "_group"}
	if k := e.stepKinds.of[kind]; k != nil {
		maps.Copy(names, k.Names)
	}
	return names
}

// portableSteps are a flow's steps with the people, teams and templates they name by name.
func (e *Engine) portableSteps(ctx context.Context, steps string) string {
	var list []map[string]any
	if json.Unmarshal([]byte(steps), &list) != nil {
		return steps
	}
	c := e.Catalog()
	for _, s := range list {
		for key, table := range e.stepNames(Str(s["kind"])) {
			if n, ok := s[key].(float64); ok && n != 0 {
				s[key], _ = e.portable(ctx, c, table, int64(n))
			}
		}
		delete(s, "webhook")
	}
	raw, _ := json.Marshal(list)
	return string(raw)
}

// setupJob puts back, a slice at a time, the parts of setup a bundle carries: each row with
// what it points at found here, a row like one here already (a standard one, an access rule)
// taking its place. Where it got to is the part and the row.
func (l *loader) setup(ctx context.Context, j *Job, b *bundle.Bundle, until func() bool) (bool, error) {
	e := l.e
	for p := j.Progress["part"]; p < int64(len(e.setupParts)); p++ {
		table := e.setupParts[p]
		keys, err := foreignKeys(ctx, e.db, table)
		if err != nil {
			return false, err
		}
		pk, err := e.primary(ctx, table)
		if err != nil {
			return false, err
		}
		full := fmt.Errorf("slice")
		err = b.SetupRows(table, j.Progress["row"]+1, func(n int64, row map[string]any) error {
			if err := l.putBack(ctx, table, keys, pk, row); err != nil {
				return err
			}
			j.Progress["row"] = n
			if until() {
				return full
			}
			return nil
		})
		if err == full {
			return false, nil
		} else if err != nil {
			return false, err
		}
		j.Progress["part"], j.Progress["row"] = p+1, 0
	}
	// Then what pointed at a part not put back yet: a flow's running version.
	err := Each(ctx, l.stage, `SELECT tbl, new, col, ref FROM setup_fix`, nil, func(rows *sql.Rows) error {
		var tbl, col string
		var row, ref int64
		if err := rows.Scan(&tbl, &row, &col, &ref); err != nil {
			return err
		}
		keys, kerr := foreignKeys(ctx, e.db, tbl)
		if kerr != nil {
			return kerr
		}
		to, ok := int64(0), false
		for _, k := range keys {
			if k.from == col {
				to, ok = l.mapped(ctx, k.table, ref)
			}
		}
		if !ok {
			return nil
		}
		_, err := e.db.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET %s = ? WHERE id = ?`, Ident(tbl), Ident(col)), to, row)
		return err
	})
	if err != nil {
		return false, err
	}
	if _, err := l.stage.ExecContext(ctx, `DELETE FROM setup_fix`); err != nil {
		return false, err
	}
	e.flows.Store(nil)
	return true, e.Load(ctx)
}

// primary is a table's own id column, or "" for one keyed by what it joins.
func (e *Engine) primary(ctx context.Context, table string) (string, error) {
	var pk []string
	err := Each(ctx, e.db, `SELECT name FROM pragma_table_info(?) WHERE pk > 0`, []any{table}, func(rows *sql.Rows) error {
		var n string
		err := rows.Scan(&n)
		pk = append(pk, n)
		return err
	})
	if len(pk) == 1 && pk[0] == "id" {
		return "id", err
	}
	return "", err
}

func (l *loader) mapped(ctx context.Context, table string, old int64) (int64, bool) {
	var id int64
	err := l.stage.QueryRowContext(ctx, `SELECT new FROM setup_id WHERE tbl = ? AND old = ?`, table, old).Scan(&id)
	return id, err == nil
}

// putBack puts one row of a part back. What it points at that isn't here leaves its column
// empty, or the row out where the column can't be empty; a row like one here already takes
// that one's place.
func (l *loader) putBack(ctx context.Context, table string, keys []fkey, pk string, row map[string]any) error {
	e, c := l.e, l.c
	old := WholeNum(row[pk])
	var cols []string
	var args []any
	var fix []laterRef
	known, err := e.columns(ctx, table)
	if err != nil {
		return err
	}
	for col, v := range row {
		if col == pk && pk != "" || !known[col] {
			continue
		}
		if ref, ok := v.(map[string]any); ok {
			to, found, later := l.resolve(ctx, c, ref)
			if ref["row"] != nil {
				for _, k := range keys {
					if k.from == col {
						to, found = l.mapped(ctx, k.table, WholeNum(ref["row"]))
						later = !found && slices.Index(e.setupParts, k.table) > slices.Index(e.setupParts, table)
					}
				}
			}
			if later {
				fix = append(fix, laterRef{col, WholeNum(ref["row"])})
			}
			if !found {
				v = nil
			} else {
				v = to
			}
		} else if n, ok := v.(json.Number); ok {
			if i, err := n.Int64(); err == nil {
				v = i
			} else {
				v, _ = n.Float64()
			}
		}
		if table == "flow_version" && col == "steps" {
			v = l.restoreSteps(ctx, Str(v))
		}
		if slices.Contains(fieldLists[table], col) {
			v = l.restoreFields(ctx, Str(v))
		}
		cols, args = append(cols, Ident(col)), append(args, v)
	}
	if pk != "" {
		// A row just like one here (one every CRM starts with) is that one.
		var where []string
		var same []any
		for i, col := range cols {
			if col != `"created_at"` && col != `"updated_at"` {
				where, same = append(where, col+" IS ?"), append(same, args[i])
			}
		}
		var id int64
		if len(where) > 0 && e.db.QueryRowContext(ctx, fmt.Sprintf(`SELECT id FROM %s WHERE %s LIMIT 1`, Ident(table), strings.Join(where, " AND ")), same...).Scan(&id) == nil {
			return l.kept(ctx, table, old, id, nil, row)
		}
	}
	marks := strings.TrimSuffix(strings.Repeat("?, ", len(cols)), ", ")
	verb := "INSERT INTO"
	if pk == "" {
		verb = "INSERT OR REPLACE INTO"
	}
	query := fmt.Sprintf(`%s %s (%s) VALUES (%s)`, verb, Ident(table), strings.Join(cols, ", "), marks)
	if pk != "" {
		query += ` ON CONFLICT DO NOTHING RETURNING id`
	}
	var id int64
	if pk == "" {
		_, err = e.db.ExecContext(ctx, query, args...)
	} else {
		err = e.db.QueryRowContext(ctx, query, args...).Scan(&id)
		if err == sql.ErrNoRows {
			id, err = e.same(ctx, table, cols, args)
		}
	}
	if err != nil {
		// A row whose column can't be empty, pointing at what isn't here, is left out.
		if strings.Contains(err.Error(), "constraint") {
			return nil
		}
		return err
	}
	if pk != "" && id == 0 {
		return nil
	}
	return l.kept(ctx, table, old, id, fix, row)
}

// laterRef is a column of a row put back that points at a row of a part not put back yet.
type laterRef struct {
	col string
	ref int64
}

// kept notes a row put back, as the row it became here (none for a table keyed by what it
// joins), for the check and for what points at it. The default business hours there are the
// default here, where there is none yet.
func (l *loader) kept(ctx context.Context, table string, old, id int64, fix []laterRef, row map[string]any) error {
	if _, err := l.stage.ExecContext(ctx, `INSERT INTO setup_count (tbl, n) VALUES (?, 1) ON CONFLICT DO UPDATE SET n = n + 1`, table); err != nil {
		return err
	}
	if table == "business_hours" && row["is_default"] == true {
		if _, err := l.e.db.ExecContext(ctx, `UPDATE company SET business_hours_id = coalesce(business_hours_id, ?)`, id); err != nil {
			return err
		}
	}
	if id == 0 {
		return nil
	}
	if _, err := l.stage.ExecContext(ctx, `INSERT OR REPLACE INTO setup_id (tbl, old, new) VALUES (?, ?, ?)`, table, old, id); err != nil {
		return err
	}
	for _, f := range fix {
		if _, err := l.stage.ExecContext(ctx, `INSERT OR REPLACE INTO setup_fix (tbl, new, col, ref) VALUES (?, ?, ?, ?)`, table, id, f.col, f.ref); err != nil {
			return err
		}
	}
	return nil
}

// same is the row here a row put back is like, by the table's unique columns.
func (e *Engine) same(ctx context.Context, table string, cols []string, args []any) (int64, error) {
	var indexes []string
	err := Each(ctx, e.db, `SELECT name FROM pragma_index_list(?) WHERE "unique" = 1`, []any{table}, func(rows *sql.Rows) error {
		var n string
		err := rows.Scan(&n)
		indexes = append(indexes, n)
		return err
	})
	if err != nil {
		return 0, err
	}
	for _, ix := range indexes {
		var on []string
		Each(ctx, e.db, `SELECT name FROM pragma_index_info(?)`, []any{ix}, func(rows *sql.Rows) error {
			var n sql.NullString
			err := rows.Scan(&n)
			on = append(on, n.String)
			return err
		})
		var where []string
		var vals []any
		for _, col := range on {
			i := slices.Index(cols, Ident(col))
			if i < 0 {
				where = nil
				break
			}
			where, vals = append(where, Ident(col)+" IS ?"), append(vals, args[i])
		}
		if len(where) == 0 {
			continue
		}
		var id int64
		if e.db.QueryRowContext(ctx, fmt.Sprintf(`SELECT id FROM %s WHERE %s`, Ident(table), strings.Join(where, " AND ")), vals...).Scan(&id) == nil {
			return id, nil
		}
	}
	return 0, nil
}

// resolve finds here what a portable reference names. later says it names a row of a part
// not put back yet.
func (l *loader) resolve(ctx context.Context, c *Catalog, ref map[string]any) (any, bool, bool) {
	switch {
	case ref["object"] != nil:
		if o := c.ByName[l.objectHere(Str(ref["object"]))]; o != nil {
			return o.ID, true, false
		}
	case ref["field"] != nil:
		object, field, _ := strings.Cut(Str(ref["field"]), ".")
		to := l.objectHere(object)
		if om := l.maps[object]; om != nil {
			for _, fm := range om.Fields {
				if fm.Source == field && fm.To != "" {
					field = fm.To
				}
			}
		}
		if o := c.ByName[to]; o != nil && o.byName[field] != nil {
			return o.byName[field].ID, true, false
		}
	case ref["user"] != nil:
		var id int64
		if l.e.db.QueryRowContext(ctx, `SELECT id FROM _user WHERE lower(email) = ? AND gone_at IS NULL`, Str(ref["user"])).Scan(&id) == nil {
			return id, true, false
		}
	case ref["team"] != nil:
		var id int64
		if l.e.db.QueryRowContext(ctx, `SELECT id FROM _group WHERE name = ? COLLATE NOCASE`, Str(ref["team"])).Scan(&id) == nil {
			return id, true, false
		}
	case ref["stage"] != nil:
		object, name, _ := strings.Cut(Str(ref["stage"]), "/")
		if st := c.stageNamed(l.objectHere(object), name); st != nil {
			return st.ID, true, false
		}
	case ref["record"] != nil:
		object, id, _ := strings.Cut(Str(ref["record"]), ":")
		var record int64
		if l.e.db.QueryRowContext(ctx, `SELECT record_id FROM external_ref WHERE ref = ?`, l.key(object, id)).Scan(&record) == nil {
			return record, true, false
		}
	}
	return nil, false, false
}

// objectHere is what an object of the bundle became here.
func (l *loader) objectHere(name string) string {
	if om := l.maps[name]; om != nil && om.To != "" {
		return om.To
	}
	return name
}

// restoreSteps are a flow's steps with the people, teams and templates they name found here.
func (l *loader) restoreSteps(ctx context.Context, steps string) string {
	var list []map[string]any
	if json.Unmarshal([]byte(steps), &list) != nil {
		return steps
	}
	for _, s := range list {
		for key, table := range l.e.stepNames(Str(s["kind"])) {
			ref, ok := s[key].(map[string]any)
			if !ok {
				continue
			}
			delete(s, key)
			if slices.Contains(l.e.setupParts, table) {
				if id, ok := l.mapped(ctx, table, WholeNum(ref["row"])); ok {
					s[key] = id
				}
				continue
			}
			if to, found, _ := l.resolve(ctx, l.c, ref); found {
				s[key] = to
			}
		}
	}
	raw, _ := json.Marshal(list)
	return string(raw)
}

// columns are a table's columns, by name: a row put back sets only those.
func (e *Engine) columns(ctx context.Context, table string) (map[string]bool, error) {
	out := map[string]bool{}
	err := Each(ctx, e.db, `SELECT name FROM pragma_table_info(?)`, []any{table}, func(rows *sql.Rows) error {
		var n string
		err := rows.Scan(&n)
		out[n] = true
		return err
	})
	return out, err
}

// portableFields is a JSON list of field ids, or of conditions or orders naming a field by
// its id, with each field named instead.
func (e *Engine) portableFields(ctx context.Context, c *Catalog, raw string) string {
	var list []any
	if json.Unmarshal([]byte(raw), &list) != nil {
		return raw
	}
	for i, x := range list {
		switch v := x.(type) {
		case float64:
			list[i], _ = e.portable(ctx, c, "_field", int64(v))
		case map[string]any:
			if n, ok := v["field"].(float64); ok {
				v["field"], _ = e.portable(ctx, c, "_field", int64(n))
			}
		}
	}
	out, _ := json.Marshal(list)
	return string(out)
}

// restoreFields is portableFields undone: each field named found here by its id.
func (l *loader) restoreFields(ctx context.Context, raw string) string {
	var list []any
	if json.Unmarshal([]byte(raw), &list) != nil {
		return raw
	}
	var kept []any
	for _, x := range list {
		switch v := x.(type) {
		case map[string]any:
			if ref, ok := v["field"].(map[string]any); ok { // a condition or an order
				id, found, _ := l.resolve(ctx, l.c, ref)
				if !found {
					continue
				}
				v["field"] = id
			} else if _, ok := v["field"].(string); ok { // a column
				id, found, _ := l.resolve(ctx, l.c, v)
				if !found {
					continue
				}
				x = id
			}
		}
		kept = append(kept, x)
	}
	if kept == nil {
		kept = []any{}
	}
	out, _ := json.Marshal(kept)
	return string(out)
}
