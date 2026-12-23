package engine

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"time"
)

// Learn has SQLite look, in a moment, at what the indexes hold of tables that have grown much since, for a load to go on by.
const Learn = `PRAGMA analysis_limit = 10000; PRAGMA optimize = 0x10002`

func (e *Engine) learning() { e.Repeat("learn", e.learn, e.Tonight) }

// learnSoon is for what has just made many records.
func (e *Engine) learnSoon(ctx context.Context) error {
	_, err := e.db.ExecContext(ctx, `UPDATE job SET run_at = ?, progress = '{}' WHERE kind = 'learn'`, e.Stamp())
	return err
}

// LearnNow is the night's learning done at once.
func (e *Engine) LearnNow(ctx context.Context) error {
	for j := (&Job{Progress: map[string]int64{}}); ; {
		if err := e.learn(ctx, j); err != nil || !j.Next.IsZero() {
			return err
		}
	}
}

// learn counts the records' indexes whole, each a write of its own. Only so does the planner tell a project of 50,000 from one of 50.
func (e *Engine) learn(ctx context.Context, j *Job) error {
	tables := []string{"record"}
	for _, o := range e.Catalog().Objects {
		if o.Stored() {
			tables = append(tables, o.Table)
		}
	}
	var indexes []string
	if err := Each(ctx, e.db, `SELECT name, tbl_name FROM sqlite_schema WHERE type = 'index' AND sql IS NOT NULL ORDER BY name`, nil, func(rows *sql.Rows) error {
		var name, table string
		err := rows.Scan(&name, &table)
		if slices.Contains(tables, table) {
			indexes = append(indexes, name)
		}
		return err
	}); err != nil {
		return err
	}
	if j.Progress["at"] == 0 {
		if _, err := e.db.ExecContext(ctx, Learn); err != nil {
			return err
		}
	}
	for until := time.Now().Add(Slice); time.Now().Before(until); j.Progress["at"]++ {
		if j.Progress["at"] >= int64(len(indexes)) {
			j.Next, j.Progress["at"] = e.Tonight(), 0
			return e.passOn(ctx)
		}
		if _, err := e.db.ExecContext(ctx, fmt.Sprintf(`PRAGMA analysis_limit = 0; ANALYZE %s`, Ident(indexes[j.Progress["at"]]))); err != nil {
			return err
		}
	}
	return nil
}

// passOn has every connection read what one has learned: they do as they read a schema that has changed.
func (e *Engine) passOn(ctx context.Context) error {
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `CREATE TABLE learned (at INTEGER); DROP TABLE learned`); err != nil {
		return err
	}
	return tx.Commit()
}
