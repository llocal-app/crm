package app

import (
	"database/sql"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"llocal.app/kit"

	shared "github.com/llocal-app/crm/base/sql"
)

// The migrations and docs/SCHEMA.md cannot drift. Applied in order to an empty file, as the kit
// applies them, the migrations make exactly the tables, indexes and triggers the document's
// sql blocks make; they leave nothing for the kit's check of foreign keys to refuse; and the
// catalog they write has a field for every column of a record table, of the type the
// column's comment starts with, and no field without its column.
func TestMigrationsAreTheDocument(t *testing.T) {
	doc, err := os.ReadFile("docs/SCHEMA.md")
	if err != nil {
		t.Fatal(err)
	}
	said, made := open(t, "said.db"), open(t, "made.db")
	for _, db := range []*sql.DB{said, made} {
		// The people's table is the kit's, there before any migration.
		exec(t, db, `PRAGMA foreign_keys = OFF; CREATE TABLE _user (id INTEGER PRIMARY KEY, gone_at TEXT)`)
	}

	type col struct{ table, name, kind string }
	var columns []col
	line := regexp.MustCompile(`^  ([a-z_0-9]+)\s+(?:TEXT|INTEGER|REAL)\b.*?--\s*([a-z_]+)`)
	registered := regexp.MustCompile(`^  id\s+INTEGER PRIMARY KEY REFERENCES record\(id\) ON DELETE CASCADE`)
	var block []string
	var in, isRecord bool
	var table string
	for _, l := range strings.Split(string(doc), "\n") {
		switch {
		case l == "```sql":
			in, block = true, nil
		case in && l == "```":
			in = false
			exec(t, said, strings.Join(block, "\n"))
		case in:
			block = append(block, l)
			if strings.HasPrefix(l, "CREATE TABLE ") {
				table, isRecord = strings.Fields(l)[2], false
			}
			isRecord = isRecord || registered.MatchString(l)
			if m := line.FindStringSubmatch(l); m != nil && isRecord {
				columns = append(columns, col{table, m[1], m[2]})
			}
		}
	}

	files, err := filepath.Glob("db/migrations/*.sql")
	if err != nil || len(files) == 0 {
		t.Fatal("no migrations", err)
	}
	slices.Sort(files)
	for _, f := range files {
		body, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := made.Exec(string(body)); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
	}
	var broken sql.NullString
	if err := made.QueryRow(`SELECT "table" FROM pragma_foreign_key_check`).Scan(&broken); err != sql.ErrNoRows {
		t.Fatalf("the migrations leave rows in %s pointing at nothing (%v): the kit would refuse to start", broken.String, err)
	}

	schema := func(db *sql.DB) map[string]string {
		rows, err := db.Query(`SELECT type || ' ' || name, coalesce(sql, '') FROM sqlite_schema WHERE name NOT LIKE 'sqlite_%'`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		comment, space := regexp.MustCompile(`--[^\n]*`), regexp.MustCompile(`\s+`)
		out := map[string]string{}
		for rows.Next() {
			var name, ddl string
			rows.Scan(&name, &ddl)
			out[name] = space.ReplaceAllString(comment.ReplaceAllString(ddl, ""), " ")
		}
		return out
	}
	missing, err := shared.Missing(made)
	if err != nil {
		t.Fatal(err)
	}
	for _, what := range missing {
		t.Errorf("the shared tables: %s", what)
	}

	want, got := schema(said), schema(made)
	for name, ddl := range want {
		if got[name] != ddl {
			t.Errorf("%s: the document says\n  %s\nand the migrations make\n  %s", name, ddl, got[name])
		}
	}
	for name := range got {
		if _, ok := want[name]; !ok {
			t.Errorf("%s: made by a migration and not in the document", name)
		}
	}

	for _, c := range columns {
		types := column(t, made, `SELECT f.type FROM _field f JOIN _object o ON o.id = f.object_id
			WHERE o.table_name = ? AND o.base_id IS NULL AND f.column_name = ?`, c.table, c.name)
		switch {
		case c.kind == "internal" && len(types) != 0:
			t.Errorf("%s.%s is the engine's own and has a field", c.table, c.name)
		case c.kind != "internal" && (len(types) == 0 || types[0] != c.kind):
			t.Errorf("%s.%s: the document says %s and the catalog has %v", c.table, c.name, c.kind, types)
		}
	}
	if len(columns) < 200 {
		t.Errorf("only %d columns of record tables were read from the document", len(columns))
	}
	for _, missing := range column(t, made, `SELECT o.table_name || '.' || f.column_name FROM _field f JOIN _object o ON o.id = f.object_id
		WHERE f.column_name IS NOT NULL AND o.kind <> 'kit'
		  AND NOT EXISTS (SELECT 1 FROM pragma_table_info(o.table_name) p WHERE p.name = f.column_name)`) {
		t.Errorf("the catalog has a field for %s, which is no column", missing)
	}
	for _, o := range column(t, made, `SELECT name FROM _object o WHERE kind = 'record'
		AND (SELECT count(*) FROM _field f WHERE f.is_name = 1 AND f.object_id IN (o.id, o.base_id)) <> 1`) {
		t.Errorf("%s has no one name field", o)
	}
}

func counts(t *testing.T, db *sql.DB) map[string]int {
	out := map[string]int{}
	for _, table := range column(t, db, `SELECT name FROM sqlite_schema WHERE type = 'table' AND name NOT LIKE '%search%' AND name <> '_migrations'`) {
		out[table] = count(t, db, fmt.Sprintf(`SELECT count(*) FROM %q`, table))
	}
	return out
}

func TestTheSharedTablesOpenInPlace(t *testing.T) {
	root, _ := os.Getwd()
	before := t.TempDir()
	entries, _ := os.ReadDir(root)
	for _, entry := range entries {
		if entry.Name() != "db" {
			os.Symlink(filepath.Join(root, entry.Name()), filepath.Join(before, entry.Name()))
		}
	}
	os.MkdirAll(filepath.Join(before, "db/migrations"), 0o755)
	files, _ := filepath.Glob("db/migrations/*.sql")
	for _, file := range files {
		if filepath.Base(file) != "082_base.sql" {
			os.Symlink(filepath.Join(root, file), filepath.Join(before, file))
		}
	}
	newest := migrated
	migrated = nil
	t.Chdir(before)
	c := start(t)
	migrated = newest
	c.roster(ana, ben)
	c.get(ana, "POST", "/api/setup/sample", nil)
	c.drain()
	had := counts(t, c.DB)

	t.Chdir(root)
	app := kit.New()
	defer app.DB.Close()
	if had["record"] < 73 || !maps.Equal(had, counts(t, app.DB)) {
		t.Errorf("rows before %v\nand after %v", had, counts(t, app.DB))
	}
	if sound := column(t, app.DB, `PRAGMA integrity_check`); sound[0] != "ok" {
		t.Error(sound)
	}
	if broken := column(t, app.DB, `SELECT "table" FROM pragma_foreign_key_check`); len(broken) > 0 {
		t.Error(broken)
	}
	if missing, err := shared.Missing(app.DB); err != nil || len(missing) > 0 {
		t.Error(missing, err)
	}
}
