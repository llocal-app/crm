package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/llocal-app/crm/base/bundle"
	"github.com/llocal-app/crm/base/i18n"
)

// SetupTable is a table of how an app is set up, which a bundle brings along, a row a line.
type SetupTable struct {
	Table string
	// After is the table it comes after, the last there is when it doesn't say: what a row points at comes before it.
	After string
	// Only is, in SQL, the rows a bundle takes, where every install begins with some of its own.
	Only string
	// Of is the column of the record a row is part of, if of any: it leaves with it, and comes with one the move made and no other.
	Of string
	// Lacks are the columns that stay behind.
	Lacks []string
	// Named is the column no two rows share: one that comes in beside another of its name takes a name of its own.
	Named string
	// Held are the records' fields that hold a row's id, as "berth.rules_id".
	Held []string
	// IDs puts a name for each id the row's own words hold, and an id for each name.
	IDs func(e *Engine, row map[string]any, name Naming)
	// Says tells what else a row names, that goes by its own name in a bundle, as a field does: an undo leaves what is still named.
	Says func(e *Engine, row map[string]any, said func(table string, id int64))
	// Fits refuses a row that would not hold together here, once its ids are those here.
	Fits func(ctx context.Context, e *Engine, row map[string]any) error
	// Outside are the addresses somebody outside is written to at because of a row, for the check to name.
	Outside func(row map[string]any) []string
	// Out and In are told of a row as it leaves and once it is in.
	Out func(ctx context.Context, e *Engine, row map[string]any) error
	In  func(ctx context.Context, e *Engine, id int64, row map[string]any) error
}

// Naming is what stands for an id of a table or an object in a bundle, or the id here of what stands there. Nil: nothing does.
type Naming func(table string, id any) any

func (e *Engine) SetupTables(tables ...SetupTable) {
	for _, t := range tables {
		at := len(e.setupTables)
		if i := slices.IndexFunc(e.setupTables, func(c SetupTable) bool { return c.Table == t.After }); i >= 0 {
			at = i + 1
		}
		e.setupTables = slices.Insert(e.setupTables, at, t)
	}
}

var setupTables = []SetupTable{
	{Table: "folder"},
	emojiMoves,
	{Table: "_list_view", Only: "is_standard = 0", IDs: fieldLists("columns", "filters", "sort")},
	{Table: "report", Only: "template IS NULL", IDs: func(e *Engine, row map[string]any, name Naming) {
		row["definition"], _ = e.eachInput(Str(row["definition"]), e.inputs(name))
	}},
	{Table: "dashboard", Only: "template IS NULL"},
	{Table: "dashboard_tile", Only: "dashboard_id IN (SELECT id FROM dashboard WHERE template IS NULL)", IDs: func(e *Engine, row map[string]any, name Naming) {
		row["settings"], _ = e.gadgetInputs(Str(row["kind"]), Str(row["settings"]), e.inputs(name))
	}},
	{Table: "report_schedule"},
	{Table: "share", Only: "audience <> 'key'", IDs: func(e *Engine, row map[string]any, name Naming) {
		ofThing(e, row, name)
		switch to := map[string]string{"user": "_user", "team": "_group"}[Str(row["audience"])]; {
		case to != "":
			if row["whom"] = name(to, row["whom"]); row["whom"] != nil {
				row["whom"] = textual(row["whom"])
			}
		case row["audience"] != "everyone":
			row["whom"] = recordsNamed(row["whom"], name)
		}
		// Shared with whom nobody here is, it is shared with nobody.
		if row["whom"] == nil {
			row["audience"] = nil
		}
	}},
	{Table: "star", IDs: ofThing},
	{Table: "view_columns", Only: "list_view_id IN (SELECT id FROM _list_view WHERE is_standard = 0)", IDs: fieldLists("columns")},
	{Table: "flow", Only: ownFlow, Lacks: []string{"token_hash", "day", "day_did"}, IDs: placesNamed, Fits: func(_ context.Context, _ *Engine, row map[string]any) error {
		if within, said := row["within"]; said && within == nil {
			return Refusing(400, i18n.T("flow.no_place", "What it was kept to isn’t here."))
		}
		return nil
	}},
	{Table: "flow_version", Lacks: []string{"by_admin"}, Only: "flow_id IN (SELECT id FROM flow WHERE " + ownFlow + ")", Outside: stepsWrite, IDs: func(e *Engine, row map[string]any, name Naming) {
		row["steps"], row["terms"] = e.renamed(Str(row["steps"]), name, nil), e.renamed(Str(row["terms"]), name, map[string]string{"holds": "record"})
		row["trigger_detail"] = e.renamed(Str(row["trigger_detail"]), name, e.flowTriggers[Str(row["trigger_kind"])].Names)
	}},
	{Table: "_validation_rule"},
	{Table: "business_hours", Out: func(ctx context.Context, e *Engine, row map[string]any) error {
		var usual int64
		err := e.db.QueryRowContext(ctx, `SELECT coalesce(business_hours_id, 0) FROM company`).Scan(&usual)
		if Num(row["id"]) == usual {
			row["is_default"] = true
		}
		return err
	}, In: func(ctx context.Context, e *Engine, id int64, row map[string]any) error {
		if row["is_default"] != true {
			return nil
		}
		_, err := e.db.ExecContext(ctx, `UPDATE company SET business_hours_id = coalesce(business_hours_id, ?)`, id)
		return err
	}},
	{Table: "business_hours_interval"}, {Table: "holiday"}, {Table: "holiday_hours"}, {Table: "team_hours"},
	{Table: "object_access"}, {Table: "field_access"}, {Table: "team_object"}, {Table: "setup_audit"},
}

// ownFlow is one the company made, or a ready-made one it has in a place of its own.
const ownFlow = `(template IS NULL OR within <> '[]')`

func placesNamed(_ *Engine, row map[string]any, name Naming) {
	held, in := row["within"].([]any)
	if !in && json.Unmarshal([]byte(Str(row["within"])), &held) != nil {
		return
	}
	named, ids := []any{}, []int64{}
	for _, one := range held {
		if to := name("record", one); to != nil {
			named, ids = append(named, to), append(ids, Num(to))
		}
	}
	switch {
	case len(named) == 0 && len(held) > 0:
		row["within"] = nil
	case in:
		row["within"] = placed(ids)
	default:
		row["within"] = named
	}
}

const historyPart = "field_history"

// setupTimes say when a row was made and last changed: now, where a bundle doesn't.
var setupTimes = []string{"created_at", "updated_at", "changed_at"}

func (c *Catalog) setupTable(table string) *SetupTable {
	for i := range c.setupTables {
		if c.setupTables[i].Table == table {
			return &c.setupTables[i]
		}
	}
	return nil
}

func (c *Catalog) held(o *Object, f *Field) string {
	for _, t := range c.setupTables {
		if slices.Contains(t.Held, o.Name+"."+f.Name) {
			return t.Table
		}
	}
	return ""
}

func ofThing(e *Engine, row map[string]any, name Naming) {
	row["thing"] = name(e.things[Str(row["kind"])].Table, row["thing"])
}

// recordsNamed is an app's own audience, records' numbers set off by colons ("12:3"), or in a bundle a list of their names.
func recordsNamed(whom any, name Naming) any {
	list, named := whom.([]any)
	if !named {
		for _, id := range strings.Split(Str(whom), ":") {
			list = append(list, id)
		}
	}
	var out []any
	var ids []string
	for _, one := range list {
		to := name("record", one)
		if to == nil {
			return nil
		}
		out, ids = append(out, to), append(ids, fmt.Sprint(to))
	}
	if named {
		return strings.Join(ids, ":")
	}
	return out
}

func textual(v any) any {
	if _, ref := v.(map[string]any); ref {
		return v
	}
	return fmt.Sprint(v)
}

func (e *Engine) inputs(name Naming) func(Question, any) (any, error) {
	return func(i Question, raw any) (any, error) {
		if _, ref := raw.(map[string]any); !ref && WholeNum(raw) == 0 {
			return raw, nil
		}
		if kind := i.saved(); kind != "" {
			return name(e.things[kind].Table, raw), nil
		}
		if i.Type == "stage" {
			return name("stage", raw), nil
		}
		return name(cmp.Or(map[string]string{"user": "_user", "team": "_group"}[i.Lookup], "record"), raw), nil
	}
}

func fieldLists(columns ...string) func(*Engine, map[string]any, Naming) {
	return func(_ *Engine, row map[string]any, name Naming) {
		for _, col := range columns {
			var list []any
			if json.Unmarshal([]byte(Str(row[col])), &list) == nil {
				row[col] = encoded(namedFields(list, name))
			}
		}
	}
}

func namedFields(list []any, name Naming) []any {
	kept := []any{}
	for _, x := range list {
		switch v := x.(type) {
		case float64:
			x = name("_field", v)
		case map[string]any:
			_, said := v["field"].(string)
			switch {
			case said && v["op"] == nil && len(v) == 1:
				x = name("_field", v)
			case !said && v["field"] != nil:
				if v["field"] = name("_field", v["field"]); v["field"] == nil {
					continue
				}
			}
			if in, ok := v["value"].([]any); ok {
				if holds, _ := nested(Str(v["op"])); holds {
					v["value"] = namedFields(in, name)
				}
			}
		}
		if x != nil {
			kept = append(kept, x)
		}
	}
	return kept
}

func (e *Engine) ConnectAgain(what ...string) { e.connectAgain = append(e.connectAgain, what...) }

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

func (x *exporter) setup(w *bundle.Writer) error {
	e, ctx, unnamed := x.e, x.ctx, x.part != nil && x.part.Blank && !x.part.Here
	lost, off := false, map[int64]bool{}
	name := func(table string, id any) any {
		if _, ref := id.(map[string]any); ref {
			return id
		}
		n := WholeNum(id)
		if table == "webhook" && n != 0 && x.part != nil && x.part.Here {
			return map[string]any{"webhook": n}
		}
		if n == 0 || table == "webhook" {
			return nil
		}
		if unnamed && table == "_user" {
			lost = true
			return nil
		}
		if table == "stage" {
			x.wants(table, n)
		}
		to, err := e.portable(ctx, x.c, table, n)
		if err != nil || to == nil {
			return nil
		}
		x.points(to)
		return to
	}
	for _, part := range slices.Backward(e.setupTables) {
		keys, err := foreignKeys(ctx, e.db, part.Table)
		if err != nil {
			return err
		}
		where := cmp.Or(part.Only, "1")
		if x.part != nil {
			some := x.portion(part)
			if some == "" {
				continue
			}
			where = fmt.Sprintf("(%s) AND %s", where, some)
		}
		rows, err := Table(ctx, e.db, fmt.Sprintf(`SELECT * FROM %s WHERE %s`, Ident(part.Table), where))
		if err != nil {
			return err
		}
		if err := w.Setup(part.Table); err != nil {
			return err
		}
		for _, row := range rows {
			if x.part != nil && x.part.Row != nil {
				if err := x.part.Row(part.Table, row); err != nil {
					return err
				}
			}
			// A flow that names someone begins switched off where nobody comes along.
			if part.Table == "flow" && off[Num(row["id"])] {
				row["is_active"] = 0
			}
			flow := Num(row["flow_id"])
			for _, k := range keys {
				if row[k.from] != nil {
					row[k.from] = name(k.table, row[k.from])
				}
			}
			lacks := part.Lacks
			if x.part != nil && x.part.Blank {
				lacks = slices.Concat(lacks, setupTimes, []string{"last_run_at", "turns"})
			}
			for _, col := range lacks {
				delete(row, col)
			}
			if lost = false; part.IDs != nil {
				part.IDs(e, row, name)
			}
			off[flow] = off[flow] || lost
			if part.Out != nil {
				if err := part.Out(ctx, e, row); err != nil {
					return err
				}
			}
			if err := w.Row(row); err != nil {
				return err
			}
		}
		x.m.Setup = append(x.m.Setup, bundle.SetupPart{Table: part.Table, Count: int64(len(rows))})
	}
	slices.Reverse(x.m.Setup)
	if x.part == nil {
		x.m.ConnectAgain = append(slices.Clone(e.connectAgain), connectAgain...)
	}
	return nil
}

func (x *exporter) portion(part SetupTable) string {
	switch {
	case x.part.Setup != nil && !slices.Contains(x.part.Setup, part.Table):
		return ""
	case part.Of != "":
		return fmt.Sprintf("%s IN (%s) AND (%s)", Ident(part.Of), Ints(x.chosen), cmp.Or(x.part.Only[part.Table], "1"))
	case part.Table == "flow":
		return fmt.Sprintf("within <> '[]' AND NOT EXISTS (SELECT 1 FROM json_each(within) WHERE value NOT IN (%s))", Ints(x.chosen))
	case part.Table == "flow_version":
		return "id IN (SELECT version_id FROM flow WHERE " + x.portion(*x.c.setupTable("flow")) + ")"
	case part.Table == "share":
		var arms []string
		for kind, t := range x.e.things {
			if of := x.c.setupTable(t.Table); of != nil && x.portion(*of) != "" {
				arms = append(arms, fmt.Sprintf("kind = %s AND thing IN (SELECT id FROM %s WHERE %s)", quoted(kind), Ident(t.Table), x.portion(*of)))
			}
		}
		if len(arms) == 0 {
			return ""
		}
		return "(" + strings.Join(arms, " OR ") + ")"
	case len(x.wanted[part.Table]) == 0:
		return ""
	}
	return fmt.Sprintf("id IN (%s)", Ints(slices.Sorted(maps.Keys(x.wanted[part.Table]))))
}

func (x *exporter) points(to any) {
	ref, _ := to.(map[string]any)
	if said := Str(ref["record"]); said != "" {
		object, id, _ := strings.Cut(said, ":")
		x.wants(object, WholeNum(id))
	} else if table := Str(ref["table"]); table != "" {
		x.wants(table, WholeNum(ref["row"]))
	}
}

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
					return map[string]any{"stage": p.Object + "/" + st.Key}, nil
				}
			}
		}
	case c.setupTable(table) != nil:
		return map[string]any{"row": id, "table": table}, nil
	default:
		var kind int64
		if err := e.db.QueryRowContext(ctx, `SELECT object_id FROM record WHERE id = ?`, id).Scan(&kind); err == nil && c.ByID[kind] != nil {
			return map[string]any{"record": fmt.Sprintf("%s:%d", c.ByID[kind].Name, id)}, nil
		}
	}
	return nil, nil
}

func (e *Engine) stepNames(kind string) map[string]string {
	names := map[string]string{"user": "_user", "users": "_user", "team": "_group", "round": "_group", "run_by_teams": "_group"}
	if k := e.stepKinds.of[kind]; k != nil {
		maps.Copy(names, k.Names)
	}
	return names
}

// pointsAt is the table a field's value is an id of, by the field's name alone: those of one name point one way.
func (e *Engine) pointsAt(path string) string {
	name := path[strings.LastIndex(path, ".")+1:]
	for _, o := range e.Catalog().Objects {
		f := o.byName[name]
		if f == nil {
			continue
		}
		switch to := cmp.Or(f.Target, f.Of); {
		case f.Type == "stage":
			return "stage"
		case to == nil:
		case to.Name == "user":
			return "_user"
		case to.Name == "team":
			return "_group"
		default:
			return "record"
		}
	}
	return ""
}

func (e *Engine) renamed(held string, name Naming, top map[string]string) string {
	var all any
	if json.Unmarshal([]byte(held), &all) != nil {
		return held
	}
	put := func(v map[string]any, key, table string) {
		ids, several := v[key].([]any)
		if !several && v[key] != nil {
			ids = []any{v[key]}
		}
		kept := []any{}
		for _, id := range ids {
			if _, ref := id.(map[string]any); !ref && WholeNum(id) == 0 {
				kept = append(kept, id)
			} else if to := name(table, id); to != nil {
				kept = append(kept, to)
			}
		}
		switch {
		case v[key] == nil:
		case len(kept) == 0:
			delete(v, key)
		case several:
			v[key] = kept
		default:
			v[key] = kept[0]
		}
	}
	var within func(v any, also map[string]string)
	within = func(v any, also map[string]string) {
		switch v := v.(type) {
		case []any:
			for _, one := range v {
				within(one, nil)
			}
		case map[string]any:
			names := e.stepNames(Str(v["do"]))
			maps.Copy(names, also)
			if of := e.flowConditions[Str(v["field"])].Of; of != "" {
				names["value"] = of
			}
			if v["field"] == "@person" && v["op"] == "in_team" {
				names["value"] = "_group"
			}
			if of := e.pointsAt(Str(v["field"])); of != "" {
				names["value"], names["from"] = of, of
			}
			for key, table := range names {
				put(v, key, table)
			}
			if values, sets := v["values"].(map[string]any); sets {
				for field := range values {
					if of := e.pointsAt(field); of != "" {
						put(values, field, of)
					}
				}
			}
			for key, one := range v {
				if names[key] == "" && key != "values" {
					within(one, nil)
				}
			}
		}
	}
	within(all, top)
	raw, _ := json.Marshal(all)
	return string(raw)
}

func (l *loader) setup(ctx context.Context, j *Job, b setups, until func() bool) (bool, error) {
	e := l.e
	l.unshared = !slices.ContainsFunc(l.r.Manifest.Setup, func(p bundle.SetupPart) bool { return p.Table == "share" })
	for p := j.Progress["part"]; p <= int64(len(e.setupTables)); p++ {
		part := &SetupTable{Table: historyPart}
		if p < int64(len(e.setupTables)) {
			part = &e.setupTables[p]
		}
		table := part.Table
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
			if err := l.putBack(ctx, part, keys, pk, row); err != nil {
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
	fixes, err := Table(ctx, l.stage, `SELECT tbl, new, col, ref FROM setup_fix`)
	if err != nil {
		return false, err
	}
	for _, f := range fixes {
		tbl, col := Str(f["tbl"]), Str(f["col"])
		keys, err := foreignKeys(ctx, e.db, tbl)
		if err != nil {
			return false, err
		}
		to, ok := int64(0), false
		for _, k := range keys {
			if k.from == col {
				to, ok = l.mapped(ctx, k.table, Num(f["ref"]))
			}
		}
		if !ok {
			continue
		}
		if _, err := e.db.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET %s = ? WHERE id = ?`, Ident(tbl), Ident(col)), to, f["new"]); err != nil {
			return false, err
		}
	}
	if _, err := l.stage.ExecContext(ctx, `DELETE FROM setup_fix`); err != nil {
		return false, err
	}
	if err := l.holds(ctx); err != nil {
		return false, err
	}
	e.flows.Store(nil)
	if err := e.Load(ctx); err != nil {
		return false, err
	}
	return true, l.wound(ctx)
}

// wound sets the clocks going of the flows that stay on.
func (l *loader) wound(ctx context.Context) error {
	on, err := Table(ctx, l.e.db, `SELECT f.id, v.number FROM flow f JOIN flow_version v ON v.id = f.version_id WHERE f.is_active = 1 AND f.id IN (SELECT made FROM import_set WHERE import_run_id = ? AND tbl = 'flow')`, l.r.ID)
	if err != nil {
		return err
	}
	for _, r := range on {
		if f, problems, err := l.e.version(ctx, l.e.db, l.e.Catalog(), Num(r["id"]), int(Num(r["number"]))); err != nil {
			return err
		} else if len(problems) > 0 {
			continue
		} else if err := l.e.wind(ctx, l.e.db, f); err != nil {
			return err
		}
	}
	return nil
}

func (l *loader) holds(ctx context.Context) error {
	for _, om := range l.order {
		o := l.c.ByName[om.To]
		if o == nil {
			continue
		}
		for _, f := range o.Fields {
			table := l.c.held(o, f)
			if table == "" {
				continue
			}
			rested := map[int64]int64{}
			err := Each(ctx, l.stage, `SELECT record_id, json_extract(nullif(content, ''), '$.refs.' || json_quote(?)) AS ref FROM import_row WHERE source_object = ? AND state = 'made' AND ref IS NOT NULL`, []any{f.Name, om.Source}, func(rows *sql.Rows) error {
				var record int64
				var ref string
				err := rows.Scan(&record, &ref)
				rested[record] = WholeNum(ref)
				return err
			})
			if err != nil {
				return err
			}
			for record, old := range rested {
				if row, ok := l.mapped(ctx, table, old); ok {
					if _, err := l.e.db.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET %s = ? WHERE id = ?`, Ident(f.Object.Table), Ident(f.Column)), row, record); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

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

func (l *loader) name(ctx context.Context) Naming {
	return func(table string, id any) any {
		ref, ok := id.(map[string]any)
		if !ok {
			return nil
		}
		if ref["row"] != nil {
			if row, ok := l.mapped(ctx, cmp.Or(Str(ref["table"]), table), WholeNum(ref["row"])); ok {
				return row
			}
			return nil
		}
		to, found := l.resolve(ctx, l.c, ref)
		if !found {
			l.missing = l.whoIsThere(ref)
			return nil
		}
		return to
	}
}

func (l *loader) putBack(ctx context.Context, part *SetupTable, keys []fkey, pk string, row map[string]any) error {
	e, table, name := l.e, part.Table, l.name(ctx)
	l.missing = ""
	old := WholeNum(row[pk])
	var cols []string
	var args []any
	var fix []laterRef
	known, err := e.columns(ctx, table)
	if err != nil {
		return err
	}
	if part.IDs != nil {
		part.IDs(e, row, name)
	}
	if table == "flow" && !slices.Contains(l.r.Summary.KeepOn, old) {
		row["is_active"] = int64(0)
	}
	if part.Of != "" && row[part.Of] != nil {
		of, here := name("record", row[part.Of]).(int64)
		if mine, err := l.made(ctx, e.db, of); err != nil || !here {
			return err
		} else if !mine {
			row[part.Of] = of
			id, err := l.leftBehind(ctx, part, pk, row)
			return CmpErr(err, l.kept(ctx, part, old, id, nil, row))
		}
	}
	if part.Of == "" || row[part.Of] == nil {
		if id, err := l.leftBehind(ctx, part, pk, row); err != nil || id != 0 {
			return CmpErr(err, l.kept(ctx, part, old, id, nil, row))
		}
	}
	for _, k := range keys {
		if _, said := row[k.from]; !said {
			row[k.from] = nil
		}
	}
	now := map[string]any{}
	for col, v := range row {
		if col == pk && pk != "" || !known[col] {
			continue
		}
		at := ""
		for _, k := range keys {
			if k.from == col {
				at = k.table
			}
		}
		if ref, ok := v.(map[string]any); ok {
			place := func(table string) int {
				return slices.IndexFunc(e.setupTables, func(c SetupTable) bool { return c.Table == table })
			}
			if v = name(at, ref); v == nil && ref["row"] != nil && place(at) > place(table) {
				fix = append(fix, laterRef{col, WholeNum(ref["row"])})
			}
		} else if at != "" {
			// A bare number would be whatever has it here.
			v = nil
		} else if n, ok := v.(json.Number); ok {
			if i, err := n.Int64(); err == nil {
				v = i
			} else {
				v, _ = n.Float64()
			}
		}
		if known := e.known(table + "." + col); known != nil && !slices.Contains(known, Str(v)) {
			return nil
		}
		cols, args, now[col] = append(cols, Ident(col)), append(args, v), v
	}
	if part.Fits != nil {
		var refusal *Error
		if err := part.Fits(ctx, e, now); errors.As(err, &refusal) {
			return l.left(ctx, table, cmp.Or(Str(row["name"]), Str(row[cmp.Or(part.Named, pk)])), refusal.Text)
		} else if err != nil {
			return err
		}
	}
	if pk != "" {
		id, err := l.alike(ctx, part, cols, args)
		if err != nil || id != 0 {
			return CmpErr(err, l.kept(ctx, part, old, id, nil, row))
		}
		if err := l.renamedApart(ctx, part, cols, args); err != nil {
			return err
		}
	}
	for _, col := range setupTimes {
		if known[col] && row[col] == nil {
			cols, args = append(cols, col), append(args, e.Stamp())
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
		switch {
		case err == sql.ErrNoRows:
			id, err = e.same(ctx, table, cols, args)
		case err == nil:
			_, err = e.db.ExecContext(ctx, `INSERT INTO import_set (import_run_id, tbl, made) VALUES (?, ?, ?)`, l.r.ID, table, id)
		}
	}
	if err != nil {
		if strings.Contains(err.Error(), "constraint") {
			if l.missing != "" {
				return l.left(ctx, table, l.missing, i18n.T("import.not_here", "{name} isn’t here.", "name", l.missing).String())
			}
			return nil
		}
		return err
	}
	if pk != "" && id == 0 {
		return nil
	}
	return l.kept(ctx, part, old, id, fix, row)
}

func (l *loader) left(ctx context.Context, table, name, note string) error {
	_, err := l.stage.ExecContext(ctx, `INSERT INTO setup_left (tbl, name, note) VALUES (?, ?, ?)`, table, name, note)
	return err
}

// whoIsThere names a person or a team a row of Setup points at.
func (l *loader) whoIsThere(ref map[string]any) string {
	if ref["user"] != nil {
		return l.person(Str(ref["user"]))
	}
	name, _ := l.teamThere(Str(ref["team"]))
	return cmp.Or(name, Str(ref["team"]))
}

// leftBehind is the row an undone move of the same source left here under this name, since something that stayed rests on it.
func (l *loader) leftBehind(ctx context.Context, part *SetupTable, pk string, row map[string]any) (int64, error) {
	known, err := l.e.columns(ctx, part.Table)
	if err != nil || pk == "" || !known["name"] || Str(row["name"]) == "" {
		return 0, err
	}
	where, args := `t.name = ?`, []any{l.r.Source, part.Table, Str(row["name"])}
	for _, col := range []string{"kind", part.Of} {
		if known[col] && row[col] != nil {
			where, args = where+" AND t."+Ident(col)+" = ?", append(args, row[col])
		}
	}
	left, err := idsIn(ctx, l.e.db, fmt.Sprintf(`SELECT DISTINCT t.id FROM %s t JOIN import_set s ON s.made = t.id JOIN import_run r ON r.id = s.import_run_id
		WHERE r.source = ? AND r.state = 'undone' AND s.tbl = ? AND %s`, Ident(part.Table), where), args...)
	if err != nil || len(left) != 1 {
		return 0, err
	}
	return left[0], nil
}

func (l *loader) alike(ctx context.Context, part *SetupTable, cols []string, args []any) (int64, error) {
	var where []string
	var same []any
	docs := map[string]any{}
	for i, col := range cols {
		switch plain := strings.Trim(col, `"`); {
		case slices.Contains(untold, plain):
		case part.Named != "" && isDocument(args[i]):
			docs[plain] = args[i]
		default:
			where, same = append(where, col+" IS ?"), append(same, args[i])
		}
	}
	if len(where) == 0 {
		return 0, nil
	}
	rows, err := Table(ctx, l.e.db, fmt.Sprintf(`SELECT * FROM %s WHERE %s ORDER BY id`, Ident(part.Table), strings.Join(where, " AND ")), same...)
	for _, row := range rows {
		if !slices.ContainsFunc(slices.Collect(maps.Keys(docs)), func(col string) bool { return !sameDocument(row[col], docs[col]) }) {
			return Num(row["id"]), err
		}
	}
	return 0, err
}

var untold = slices.Concat(setupTimes, []string{"changed_by", "revision"})

func isDocument(v any) bool {
	text := Str(v)
	return text != "" && (text[0] == '{' || text[0] == '[') && json.Valid([]byte(text))
}

func sameDocument(a, b any) bool {
	var one, other any
	return json.Unmarshal([]byte(Str(a)), &one) == nil && json.Unmarshal([]byte(Str(b)), &other) == nil && reflect.DeepEqual(one, other)
}

func (l *loader) renamedApart(ctx context.Context, part *SetupTable, cols []string, args []any) error {
	at := slices.Index(cols, Ident(cmp.Or(part.Named, "-")))
	if at < 0 {
		return nil
	}
	name := Str(args[at])
	for n := 2; ; n++ {
		var taken bool
		if err := l.e.db.QueryRowContext(ctx, fmt.Sprintf(`SELECT EXISTS (SELECT 1 FROM %s WHERE %s = ?)`, Ident(part.Table), cols[at]), args[at]).Scan(&taken); err != nil || !taken {
			return err
		}
		args[at] = fmt.Sprintf("%s (%d)", name, n)
	}
}

func (e *Engine) known(column string) []string {
	switch column {
	case "flow_version.trigger_kind":
		return e.triggers()
	case "_list_view.layout":
		return layouts
	case "_list_view.scope":
		return e.scopes()
	}
	return nil
}

type laterRef struct {
	col string
	ref int64
}

func (l *loader) kept(ctx context.Context, part *SetupTable, old, id int64, fix []laterRef, row map[string]any) error {
	table := part.Table
	if _, err := l.stage.ExecContext(ctx, `INSERT INTO setup_count (tbl, n) VALUES (?, 1) ON CONFLICT DO UPDATE SET n = n + 1`, table); err != nil {
		return err
	}
	if id == 0 {
		return nil
	}
	if part.In != nil {
		if err := part.In(ctx, l.e, id, row); err != nil {
			return err
		}
	}
	if _, err := l.stage.ExecContext(ctx, `INSERT OR REPLACE INTO setup_id (tbl, old, new) VALUES (?, ?, ?)`, table, old, id); err != nil {
		return err
	}
	if l.unshared && (row["folder_id"] != nil || table == "_list_view" && row["user_id"] == nil) {
		if err := l.openToAll(ctx, table, id); err != nil {
			return err
		}
	}
	for _, f := range fix {
		if _, err := l.stage.ExecContext(ctx, `INSERT OR REPLACE INTO setup_fix (tbl, new, col, ref) VALUES (?, ?, ?, ?)`, table, id, f.col, f.ref); err != nil {
			return err
		}
	}
	return nil
}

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

func (l *loader) resolve(ctx context.Context, c *Catalog, ref map[string]any) (any, bool) {
	switch {
	case ref["object"] != nil:
		if o := c.ByName[l.objectHere(Str(ref["object"]))]; o != nil {
			return o.ID, true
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
			return o.byName[field].ID, true
		}
	case ref["webhook"] != nil:
		return WholeNum(ref["webhook"]), l.r.Kind == asNew
	case ref["user"] != nil:
		id := l.users[Str(ref["user"])]
		if id != 0 {
			return id, true
		}
		if l.e.db.QueryRowContext(ctx, `SELECT id FROM _user WHERE lower(email) = ? AND gone_at IS NULL`, Str(ref["user"])).Scan(&id) == nil {
			return id, true
		}
		if l.e.keepsPlaces {
			id, err := l.placeFor(ctx, l.e.db, "_user", Str(ref["user"]))
			return id, err == nil
		}
	case ref["team"] != nil:
		var id int64
		name, known := l.teamThere(Str(ref["team"]))
		if !known {
			name = Str(ref["team"])
		}
		if l.e.db.QueryRowContext(ctx, `SELECT id FROM _group WHERE name = ? COLLATE NOCASE ORDER BY gone_at IS NOT NULL`, name).Scan(&id) == nil {
			return id, true
		}
		if known && l.e.keepsPlaces {
			id, err := l.placeFor(ctx, l.e.db, "_group", Str(ref["team"]))
			return id, err == nil
		}
	case ref["stage"] != nil:
		object, name, _ := strings.Cut(Str(ref["stage"]), "/")
		if st := c.stageNamed(l.objectHere(object), name); st != nil {
			return st.ID, true
		}
	case ref["record"] != nil:
		object, id, _ := strings.Cut(Str(ref["record"]), ":")
		var record int64
		if l.e.db.QueryRowContext(ctx, `SELECT record_id FROM external_ref WHERE ref = ?`, l.key(object, id)).Scan(&record) == nil {
			return record, true
		}
	}
	return nil, false
}

func (l *loader) objectHere(name string) string {
	if om := l.maps[name]; om != nil && om.To != "" {
		return om.To
	}
	return name
}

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
