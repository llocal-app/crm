package schema

import (
	"database/sql"
	"regexp"
	"slices"
	"strings"

	_ "modernc.org/sqlite"
)

// Missing says what of the shared tables, their indexes and triggers a database made by an app's
// migrations lacks or has otherwise. Columns of the app's own beside them are its own affair.
func Missing(app *sql.DB) ([]string, error) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	// The people's table is the kit's, there before any of these.
	if _, err := db.Exec(`CREATE TABLE _user (id INTEGER PRIMARY KEY, gone_at TEXT);` + All()); err != nil {
		return nil, err
	}
	want, err := made(db)
	if err != nil {
		return nil, err
	}
	delete(want, "table _user")
	have, err := made(app)
	var out []string
	for name, parts := range want {
		for _, part := range parts {
			if !slices.Contains(have[name], part) {
				out = append(out, name+": "+part)
			}
		}
	}
	slices.Sort(out)
	return out, err
}

var (
	comment = regexp.MustCompile(`--[^\n]*`)
	space   = regexp.MustCompile(`\s+`)
)

func made(db *sql.DB) (map[string][]string, error) {
	rows, err := db.Query(`SELECT type, name, sql FROM sqlite_schema WHERE sql IS NOT NULL AND name NOT LIKE 'sqlite_%'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var kind, name, ddl string
		if err := rows.Scan(&kind, &name, &ddl); err != nil {
			return nil, err
		}
		ddl = strings.TrimSpace(space.ReplaceAllString(comment.ReplaceAllString(ddl, ""), " "))
		if kind = kind + " " + name; strings.HasPrefix(ddl, "CREATE TABLE") {
			out[kind] = parts(ddl)
		} else {
			out[kind] = []string{ddl}
		}
	}
	return out, rows.Err()
}

func parts(ddl string) []string {
	out, depth, from := []string{}, 0, 0
	cut := func(at int) {
		out, from = append(out, strings.TrimSpace(ddl[from:at])), at+1
	}
	for at, c := range ddl {
		switch {
		case c == '(':
			if depth++; depth == 1 {
				cut(at)
			}
		case c == ')':
			if depth--; depth == 0 {
				cut(at)
			}
		case c == ',' && depth == 1:
			cut(at)
		}
	}
	return append(out, strings.TrimSpace(ddl[from:]))
}
