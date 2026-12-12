package app

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	_ "llocal.app/kit" // registers the kit's SQLite driver
)

// docs/SCHEMA.md is the database's specification, and its SQL runs. Every ```sql block makes its
// tables on an empty database (```sql kit: the tables the kit keeps; ```sql import: an
// import's staging file, a database of its own), the names, types, indexes, triggers and
// time checks keep the conventions the document sets out, and every example block then fits
// the tables, with no foreign key left pointing at nothing and no registry row left behind.
func TestSchemaDocument(t *testing.T) {
	doc, err := os.ReadFile("docs/SCHEMA.md")
	if err != nil {
		t.Fatal(err)
	}
	db, staging := open(t, "schema.db"), open(t, "import.db")
	// As the kit applies a migration: foreign keys off while the tables are made, in any order.
	exec(t, db, `PRAGMA foreign_keys = OFF`)

	var kind string
	var block, examples []string
	for n, line := range strings.Split(string(doc), "\n") {
		switch {
		case kind == "" && strings.HasPrefix(line, "```sql"):
			kind, block = strings.TrimSpace(strings.TrimPrefix(line, "```")), nil
		case kind != "" && line == "```":
			body := strings.Join(block, "\n")
			var err error
			switch kind {
			case "sql", "sql kit":
				_, err = db.Exec(body)
			case "sql import", "sql import example":
				_, err = staging.Exec(body)
			case "sql example":
				examples = append(examples, body)
			default:
				err = fmt.Errorf("a kind of block the test does not know")
			}
			if err != nil {
				t.Fatalf("the %s block ending at line %d: %v", kind, n+1, err)
			}
			kind = ""
		case kind != "":
			block = append(block, line)
		}
	}
	exec(t, db, `PRAGMA foreign_keys = ON`)

	conventions(t, staging, false)
	tables := conventions(t, db, true)

	for i, ex := range examples {
		if _, err := db.Exec(ex); err != nil {
			t.Fatalf("example %d (%s...): %v", i+1, strings.SplitN(ex, "\n", 2)[0], err)
		}
		sound(t, db, fmt.Sprintf("example %d", i+1))
	}

	// A trigger fires inside a foreign key's cascade: the opportunity's lines and quote go by
	// their keys, and their registry rows by <table>_gone.
	exec(t, db, `DELETE FROM opportunity WHERE id = 1003`)
	if n := count(t, db, `SELECT count(*) FROM record WHERE id IN (1003, 1023, 1024, 1025, 1026, 1027)`); n != 0 {
		t.Errorf("deleting an opportunity left %d registry rows of it, its lines and its quote", n)
	}
	sound(t, db, "deleting an opportunity")

	// The time format: only what SQLite itself writes for a moment is taken.
	for _, at := range []string{"2026-12-05 15:04:05", "2026-12-05T15:04:05", "2026-12-05T15:04:05.000Z", "2026-12-05T15:04:05+00:00",
		"2026-12-05 15:04:05.999999999 +0000 UTC", "2026-13-05T15:04:05Z", "2026-02-30T15:04:05Z", "2026-12-05", "soon", ""} {
		if _, err := db.Exec(`INSERT INTO setup_audit (changed_at, area, operation, target) VALUES (?, 'company', 'changed', 'name')`, at); err == nil {
			t.Errorf("a time written %q was taken", at)
		}
	}
	exec(t, db, `INSERT INTO setup_audit (changed_at, area, operation, target) VALUES ('2026-12-05T15:04:05Z', 'company', 'changed', 'name')`)
	for _, day := range []string{"2026-12-05T00:00:00Z", "2026-02-30", "12/05/2026", "2026-1-5"} {
		if _, err := db.Exec(`UPDATE task SET due_date = ? WHERE id = 1041`, day); err == nil {
			t.Errorf("a day written %q was taken", day)
		}
	}

	// STRICT: text is never taken for a number.
	if _, err := db.Exec(`UPDATE price_book_entry SET unit_price = '12.50' WHERE id = 1022`); err == nil {
		t.Error("'12.50' was taken as cents")
	}

	// The lists that triggers hold, on insert and on update.
	for _, bad := range []string{
		`INSERT INTO conversation (kind) VALUES ('telepathy')`,
		`UPDATE conversation SET kind = 'telepathy'`,
		`INSERT INTO item (conversation_id, kind, occurred_at) VALUES (3, 'telepathy', '2026-12-05T15:04:05Z')`,
		`UPDATE item SET kind = 'telepathy'`,
		`UPDATE item SET direction = 'sideways'`,
		`UPDATE item SET delivery = 'lost'`,
		`INSERT INTO participant (item_id, endpoint_id, role) VALUES (6, 4, 'lurker')`,
		`UPDATE participant SET role = 'lurker'`,
		`INSERT INTO conversation_link (conversation_id, record_id, reason) VALUES (3, 1040, 'whim')`,
		`UPDATE conversation_link SET reason = 'whim'`,
		`INSERT INTO field_history (record_id, event) VALUES (1040, 'rumoured')`,
		`UPDATE field_history SET event = 'rumoured'`,
	} {
		if _, err := db.Exec(bad); err == nil || !strings.Contains(err.Error(), "not allowed") {
			t.Errorf("%s: %v", bad, err)
		}
	}
	t.Logf("%d tables, %d examples", len(tables), len(examples))
}

// conventions holds a database's tables to the document's rules and returns their names.
func conventions(t *testing.T, db *sql.DB, whole bool) []string {
	tables := column(t, db, `SELECT name FROM sqlite_schema WHERE type = 'table' AND name NOT LIKE 'sqlite_%' AND sql NOT LIKE 'CREATE VIRTUAL%'
		AND name NOT IN (SELECT m.name || s.column1 FROM sqlite_schema m, (VALUES ('_data'), ('_idx'), ('_content'), ('_docsize'), ('_config')) s WHERE m.sql LIKE 'CREATE VIRTUAL%')`)
	name := regexp.MustCompile(`^_?[a-z][a-z0-9]*(_[a-z0-9]+)*$`)
	for _, table := range tables {
		if !name.MatchString(table) || keywords[table] {
			t.Errorf("table %s: a name is snake_case and never an SQL keyword", table)
		}
		if count(t, db, `SELECT strict FROM pragma_table_list(?)`, table) != 1 {
			t.Errorf("table %s is not STRICT", table)
		}
		ddl := column(t, db, `SELECT sql FROM sqlite_schema WHERE name = ?`, table)[0]
		rows, err := db.Query(`SELECT name, type, "notnull", pk FROM pragma_table_info(?)`, table)
		if err != nil {
			t.Fatal(err)
		}
		keyed := false
		for rows.Next() {
			var col, typ string
			var notNull bool
			var pk int
			rows.Scan(&col, &typ, &notNull, &pk)
			keyed = keyed || pk > 0
			at := table + "." + col
			if !name.MatchString(col) || keywords[col] {
				t.Errorf("%s: a name is snake_case and never an SQL keyword", at)
			}
			flag := strings.HasPrefix(col, "is_") || strings.HasPrefix(col, "has_") || strings.HasPrefix(col, "can_")
			switch {
			case strings.HasSuffix(col, "_at") && (typ != "TEXT" || !strings.Contains(ddl, "CHECK ("+col+" IS strftime('%Y-%m-%dT%H:%M:%SZ', "+col+"))")):
				t.Errorf("%s: a time is TEXT with the check of its form", at)
			case strings.HasSuffix(col, "_date") && (typ != "TEXT" || !strings.Contains(ddl, "CHECK ("+col+" IS date("+col)):
				t.Errorf("%s: a day is TEXT with the check of its form", at)
			case flag && (typ != "INTEGER" || !notNull || !strings.Contains(ddl, "CHECK ("+col+" IN (0, 1))")):
				t.Errorf("%s: yes or no is INTEGER NOT NULL, 0 or 1", at)
			}
		}
		rows.Close()
		if !keyed {
			t.Errorf("table %s has no primary key", table)
		}
		if !whole {
			continue
		}

		// A delete of a parent row looks for its children: without an index on the child's
		// column that is a read of the whole child table.
		fks, err := db.Query(`SELECT id, "table", group_concat("from", ',') FROM (SELECT * FROM pragma_foreign_key_list(?) ORDER BY id, seq) GROUP BY id`, table)
		if err != nil {
			t.Fatal(err)
		}
		type fk struct{ parent, cols string }
		var keys []fk
		pointed := map[string]bool{}
		for fks.Next() {
			var id int
			var k fk
			fks.Scan(&id, &k.parent, &k.cols)
			keys = append(keys, k)
			for _, c := range strings.Split(k.cols, ",") {
				pointed[c] = true
			}
		}
		fks.Close()
		// An index serves that lookup if it is whole, or leaves out only the rows where its
		// first column is empty.
		leads := []string{strings.Join(column(t, db, `SELECT name FROM pragma_table_info(?) WHERE pk > 0 ORDER BY pk`, table), ",") + ","}
		for _, ix := range column(t, db, `SELECT name FROM pragma_index_list(?)`, table) {
			cols := column(t, db, `SELECT coalesce(name, '') FROM pragma_index_info(?) ORDER BY seqno`, ix)
			where := column(t, db, `SELECT coalesce(substr(sql, nullif(instr(sql, ' WHERE '), 0)), '') FROM sqlite_schema WHERE name = ? UNION ALL SELECT '' LIMIT 1`, ix)[0]
			if where == "" || where == " WHERE "+cols[0]+" IS NOT NULL" {
				leads = append(leads, strings.Join(cols, ",")+",")
			}
		}
		for _, k := range keys {
			if neverDeleted[k.parent] || small[table] || deletedByJob[table+"."+k.cols] {
				continue
			}
			if !slices.ContainsFunc(leads, func(l string) bool { return strings.HasPrefix(l, k.cols+",") }) {
				t.Errorf("%s (%s) points at %s with no index that starts with it", table, k.cols, k.parent)
			}
		}
		for _, col := range column(t, db, `SELECT name FROM pragma_table_info(?) WHERE name LIKE '%\_id' ESCAPE '\'`, table) {
			if !pointed[col] && !plainIDs[table+"."+col] {
				t.Errorf("%s.%s ends _id and is not a foreign key", table, col)
			}
		}
		// A record table's row and its registry row go together, whichever is deleted.
		if count(t, db, `SELECT count(*) FROM pragma_foreign_key_list(?) WHERE "table" = 'record' AND "from" = 'id' AND on_delete = 'CASCADE'`, table) == 1 &&
			count(t, db, `SELECT count(*) FROM sqlite_schema WHERE type = 'trigger' AND name = ? AND tbl_name = ? AND sql LIKE '%AFTER DELETE ON%DELETE FROM record WHERE id = OLD.id%'`, table+"_gone", table) != 1 {
			t.Errorf("record table %s has no trigger %s_gone", table, table)
		}
	}
	return tables
}

// sound: no foreign key points at nothing, and every registry row has its own table's row.
func sound(t *testing.T, db *sql.DB, after string) {
	t.Helper()
	var table, parent sql.NullString
	var rowid sql.NullInt64
	if err := db.QueryRow(`SELECT "table", rowid, parent FROM pragma_foreign_key_check`).Scan(&table, &rowid, &parent); err != sql.ErrNoRows {
		t.Fatalf("%s leaves %s row %d pointing at no %s (%v)", after, table.String, rowid.Int64, parent.String, err)
	}
	for _, own := range column(t, db, `SELECT DISTINCT table_name FROM _object WHERE kind IN ('record', 'detail')`) {
		if n := count(t, db, `SELECT count(*) FROM record r JOIN _object o ON o.id = r.object_id WHERE o.table_name = ? AND NOT EXISTS (SELECT 1 FROM "`+own+`" WHERE id = r.id)`, own); n != 0 {
			t.Fatalf("%s leaves %d registry rows with no row in %s", after, n, own)
		}
	}
}

func open(t *testing.T, name string) *sql.DB {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	return db
}

func exec(t *testing.T, db *sql.DB, query string) {
	t.Helper()
	if _, err := db.Exec(query); err != nil {
		t.Fatal(fmt.Errorf("%s: %w", query, err))
	}
}

func count(t *testing.T, db *sql.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatal(fmt.Errorf("%s: %w", query, err))
	}
	return n
}

func column(t *testing.T, db *sql.DB, query string, args ...any) []string {
	t.Helper()
	rows, err := db.Query(query, args...)
	if err != nil {
		t.Fatal(fmt.Errorf("%s: %w", query, err))
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

// neverDeleted are the tables whose rows are never deleted, so nothing ever looks for their
// children: the people and teams the kit keeps, and the CRM's own rows that are switched off
// instead of removed.
var neverDeleted = map[string]bool{"_user": true, "_group": true, "company": true, "integration": true, "connection": true, "mailbox": true, "import_run": true}

// deletedByJob are the keys whose parent is removed only by a job that has already removed
// the children, a slice at a time.
var deletedByJob = map[string]bool{"record.object_id": true}

// small are the tables that only Setup writes, a few hundred rows at most, where reading the
// whole table to find a parent's children costs nothing.
var small = map[string]bool{
	"_object": true, "_field": true, "_picklist_value": true, "_picklist_dependency": true, "_section": true, "_section_field": true,
	"_list_view": true, "_tab": true, "_validation_rule": true, "object_access": true, "field_access": true, "team_object": true,
	"pipeline": true, "stage": true, "stage_field": true, "pipeline_field": true, "business_hours": true, "business_hours_interval": true, "holiday": true,
	"sla_policy": true, "macro": true, "flow": true, "flow_version": true, "folder": true, "report": true, "report_schedule": true,
	"dashboard": true, "dashboard_tile": true, "email_template": true, "form": true, "sequence": true, "sequence_step": true,
	"booking_page": true, "score_rule": true, "webhook": true, "inbound": true, "machine_key": true, "company": true, "user_setting": true, "quota": true,
	"import_mapping": true, "source_owner": true,
}

// plainIDs are the columns that end _id and hold an id from somewhere else.
var plainIDs = map[string]bool{"_user.llocal_id": true, "_group.llocal_id": true, "integration.client_id": true, "source_owner.source_id": true}

// keywords are the words no table or column is named: SQLite's keywords, and the reserved
// words of PostgreSQL and MySQL, so that no name ever needs quoting in whatever reads the file.
var keywords = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`
		abort action add after all alter always analyze and as asc attach autoincrement before begin between by cascade case cast check
		collate column commit conflict constraint create cross current current_date current_time current_timestamp database default
		deferrable deferred delete desc detach distinct do drop each else end escape except exclude exclusive exists explain fail filter
		first following for foreign from full generated glob group groups having if ignore immediate in index indexed initially inner
		insert instead intersect into is isnull join key last left like limit match materialized natural no not nothing notnull null
		nulls of offset on or order others outer over partition plan pragma preceding primary query raise range recursive references
		regexp reindex release rename replace restrict returning right rollback row rows savepoint select set table temp temporary then
		ties to transaction trigger unbounded union unique update using vacuum values view virtual when where window with without

		analyse any array asymmetric both current_catalog current_role current_user false fetch grant lateral leading localtime
		localtimestamp only placing session_user some symmetric system_user trailing true user variadic authorization binary
		concurrently current_schema freeze ilike overlaps similar tablesample verbose

		accessible asensitive bigint blob call change char character condition continue convert cube cume_dist cursor databases dec
		decimal declare delayed dense_rank describe deterministic distinctrow div double dual elseif empty enclosed escaped exit
		first_value float force fulltext function get grouping high_priority infile inout insensitive int integer interval iterate keys
		kill lag last_value lead leave linear lines load lock long loop low_priority maxvalue mediumint mod modifies nth_value ntile
		numeric optimize option optionally out outfile percent_rank precision procedure purge rank read reads real repeat require
		resignal return revoke rlike row_number schema schemas sensitive separator show signal smallint spatial specific sql
		sqlexception sqlstate sqlwarning ssl starting stored straight_join system terminated tinyint undo unlock unsigned usage use
		varchar varying while write xor zerofill`) {
		m[w] = true
	}
	return m
}()
