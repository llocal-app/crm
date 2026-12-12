package engine

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// sweep is the job that brings the records already here under the rules, in slices: a rule
// that is new or changed reads every record of its object; each night, every rule reads what
// changed since its last sweep, which is what any write that went round the write path left.
// A removed rule's values are taken out the same way. Where it has got to is its progress:
// the rule, the last record read, how many it has read, and when that sweep began.
func (e *Engine) sweep(ctx context.Context, j *Job) error {
	until := time.Now().Add(slice)
	for time.Now().Before(until) {
		var removed int64
		err := e.db.QueryRowContext(ctx, `SELECT id FROM _same_rule WHERE removed_at IS NOT NULL ORDER BY id LIMIT 1`).Scan(&removed)
		if err == nil {
			res, err := e.db.ExecContext(ctx, `DELETE FROM same_key WHERE (rule_id, hash, record_id) IN (SELECT rule_id, hash, record_id FROM same_key WHERE rule_id = ? LIMIT 5000)`, removed)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				if _, err := e.db.ExecContext(ctx, `DELETE FROM _same_rule WHERE id = ?`, removed); err != nil {
					return err
				}
				if err := e.loadSame(ctx); err != nil {
					return err
				}
			}
			continue
		} else if err != sql.ErrNoRows {
			return err
		}
		r, since, err := e.sweepDue(ctx, j)
		if err != nil {
			return err
		}
		if r == nil {
			j.Progress = map[string]int64{}
			j.Next = e.quiet(e.Catalog(), e.Now())
			return nil
		}
		if j.Progress["rule"] != r.ID {
			j.Progress = map[string]int64{"rule": r.ID, "started": e.Now().Unix()}
		}
		n, err := e.sweepSome(ctx, r, since, j, 100)
		if err != nil {
			return err
		}
		if n < 100 {
			at := time.Unix(j.Progress["started"], 0).UTC().Format(stamp)
			if _, err := e.db.ExecContext(ctx, `UPDATE _same_rule SET swept_at = ? WHERE id = ?`, at, r.ID); err != nil {
				return err
			}
			j.Progress = map[string]int64{}
			if err := e.loadSame(ctx); err != nil {
				return err
			}
		}
	}
	return nil
}

// sweepDue is the rule to sweep next, and the time from which its records changed: one never
// swept reads everything; one swept more than twenty hours ago, what changed since.
func (e *Engine) sweepDue(ctx context.Context, j *Job) (*SameRule, string, error) {
	c := e.Catalog()
	day := e.Now().Add(-20 * time.Hour).UTC().Format(stamp)
	var pick *SameRule
	since := ""
	for _, row := range *e.sameRows.Load() {
		if !row.active || row.removed || row.swept.Valid && row.swept.String > day {
			continue
		}
		r := row.rule(c)
		if r == nil || r.Broken != "" {
			continue
		}
		at := ""
		if row.swept.Valid {
			at = row.swept.String
		}
		// The one under way first, then whole sweeps, then the night's.
		if j.Progress["rule"] == r.ID {
			return r, at, nil
		}
		if pick == nil || at == "" && since != "" {
			pick, since = r, at
		}
	}
	return pick, since, nil
}

// sweepSome reads up to n records of a rule's object after the last one read, keeps their
// values and acts on what they meet, as the write path would for nobody, and answers how many
// it read.
func (e *Engine) sweepSome(ctx context.Context, r *SameRule, since string, j *Job, n int) (int, error) {
	o := r.o
	cols, names := []string{"r.id", "r.name"}, []string{"id", "_name"}
	add := func(f *Field) {
		for _, x := range names {
			if x == f.Name {
				return
			}
		}
		if f.object.Name == "record" {
			cols = append(cols, "r."+ident(f.Column))
		} else {
			cols = append(cols, "t."+ident(f.Column))
		}
		names = append(names, f.Name)
	}
	for _, fields := range r.fields {
		for _, f := range fields {
			if f.Column != "" {
				add(f)
			}
		}
	}
	if o.Name == "lead" {
		add(o.byName["converted_at"])
	}
	var batch []map[string]any
	// Walked by id, whatever indexes the object has: +r.object_id keeps the planner off them.
	err := each(ctx, e.db, fmt.Sprintf(`SELECT %s FROM record r JOIN %s t ON t.id = r.id WHERE +r.object_id = ? AND r.deleted_at IS NULL AND r.id > ? AND r.updated_at >= ?
		ORDER BY r.id LIMIT %d`, strings.Join(cols, ", "), ident(o.Table), n), []any{o.ID, j.Progress["after"], since}, func(rows *sql.Rows) error {
		values, into := make([]any, len(cols)), make([]any, len(cols))
		for i := range values {
			into[i] = &values[i]
		}
		if err := rows.Scan(into...); err != nil {
			return err
		}
		row := map[string]any{}
		for i, name := range names {
			row[name] = values[i]
		}
		batch = append(batch, row)
		return nil
	})
	if err != nil || len(batch) == 0 {
		return 0, err
	}
	err = e.write(ctx, nil, func(w *work) error {
		for _, row := range batch {
			if err := w.sameRecord(r, num(row["id"]), row, str(row["_name"]), true); err != nil {
				return err
			}
		}
		return nil
	})
	j.Progress["after"] = num(batch[len(batch)-1]["id"])
	j.Progress["done"] += int64(len(batch))
	return len(batch), err
}
