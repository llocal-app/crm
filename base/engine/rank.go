package engine

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
	order "github.com/llocal-app/crm/base/rank"
)

const longRank = 16

var evenAtOnce = 500

func (o *Object) ranked() *Field {
	for _, f := range o.Fields {
		if f.Type == "rank" {
			return f
		}
	}
	return nil
}

func (f *Field) indexed() bool { return f.Type == "lookup" || f.Type == "rank" || f.Indexed }

type index struct{ name, ddl string }

func (e *Engine) near(o *Object, column string) []index {
	var out []index
	for _, field := range e.traits[o.Name].Near {
		if by := o.byName[field]; by != nil {
			out = append(out, indexOn(o, o.Table+"__"+by.Column+"__"+column, by.Column, column))
		}
	}
	return out
}

// counted is the index of all that a count of an object's records asks, which answers it by itself.
func (e *Engine) counted(o *Object) []index {
	var columns []string
	for _, field := range e.traits[o.Name].Counts {
		columns = append(columns, o.byName[field].Column)
	}
	if columns == nil {
		return nil
	}
	return []index{indexOn(o, o.Table+"__counted", columns...)}
}

func indexOn(o *Object, name string, columns ...string) index {
	for i, column := range columns {
		columns[i] = Ident(column)
	}
	return index{name, fmt.Sprintf(`CREATE INDEX %s ON %s (%s)`, Ident(name), Ident(o.Table), strings.Join(columns, ", "))}
}

func ranking(table, column string) string {
	return fmt.Sprintf(`UPDATE %s SET %s = rtrim(printf('h%%07d', n), '0') FROM (SELECT id AS at, row_number() OVER (ORDER BY id) AS n FROM %[1]s) WHERE id = at`, Ident(table), Ident(column))
}

func (w *Work) lastRank(f *Field) (string, error) {
	var last sql.NullString
	err := w.Tx.QueryRowContext(w.Ctx, fmt.Sprintf(`SELECT max(%s) FROM %s`, Ident(f.Column), Ident(f.Object.Table))).Scan(&last)
	return order.Between(last.String, ""), err
}

type Beside struct {
	After  int64 `json:"after,omitempty"`
	Before int64 `json:"before,omitempty"`
}

func (e *Engine) Rank(ctx context.Context, v *Viewer, object string, ids []int64, beside Beside) error {
	return e.Write(ctx, v, func(w *Work) error { return w.Rank(object, ids, beside) })
}

func (w *Work) Rank(object string, ids []int64, beside Beside) error {
	o, err := w.C.Object(object)
	if err != nil {
		return err
	}
	f, by := o.ranked(), cmp.Or(beside.After, beside.Before)
	switch {
	case f == nil:
		return Refusing(400, i18n.T("rank.none", "{plural} have no order of their own.", "plural", o.Plural))
	case len(ids) == 0 || len(ids) > 1000 || by == 0 || beside.After != 0 && beside.Before != 0:
		return Refusing(400, i18n.T("rank.say", "Say what moves, 1,000 at most, and the one it goes just after or just before."))
	}
	there, err := w.Row(o, by, "read")
	if err != nil || there == nil || there["_deleted_at"] != nil {
		return CmpErr(err, Refusing(404, i18n.T("record.none", "There's no such {object}, or it isn't yours to see.", "object", strings.ToLower(o.Label))))
	}
	type moving struct {
		id  int64
		key string
	}
	var move []moving
	for _, id := range ids {
		if id == by {
			continue
		}
		_, row, err := w.mine(object, id, ToOrder)
		if err != nil {
			return err
		}
		move = append(move, moving{id, Str(row[f.Name])})
	}
	if len(move) == 0 {
		return nil
	}
	slices.SortStableFunc(move, func(a, b moving) int { return strings.Compare(a.key, b.key) })
	from := Str(there[f.Name])
	is, way := ">", ""
	if beside.Before != 0 {
		is, way = "<", " DESC"
	}
	var next sql.NullString
	table, column := Ident(o.Table), Ident(f.Column)
	if err := w.Tx.QueryRowContext(w.Ctx, fmt.Sprintf(`SELECT %[1]s FROM %[2]s WHERE %[1]s %[3]s ? AND id NOT IN (%[4]s) ORDER BY %[1]s%[5]s LIMIT 1`,
		column, table, is, Ints(ids), way), from).Scan(&next); err != nil && err != sql.ErrNoRows {
		return err
	}
	low, high := from, next.String
	if beside.Before != 0 {
		low, high = high, low
	}
	long := false
	for i, key := range order.Run(low, high, len(move)) {
		long = long || len(key) > longRank
		if err := w.Exec(fmt.Sprintf(`UPDATE %s SET %s = ? WHERE id = ?`, table, column), key, move[i].id); err != nil {
			return err
		}
		w.Events = append(w.Events, Event{Object: o.Name, ID: move[i].id})
	}
	if !long {
		return nil
	}
	return w.Exec(`INSERT INTO job (kind, about, run_at) SELECT 'even_rank', ?1, ?2 WHERE NOT EXISTS (SELECT 1 FROM job WHERE kind = 'even_rank' AND (about = ?1 OR about LIKE ?1 || ' %'))`,
		fmt.Sprint(f.ID), w.Now)
}

// Each slice queues the next in its own transaction: the order and where the pass got to never part.
func (e *Engine) evenRank(ctx context.Context, j *Job) error {
	var id int64
	var pass order.Pass
	read, _ := fmt.Sscan(j.About, &id, &pass.Edge, &pass.Down)
	f := e.Catalog().FieldByID[id]
	j.Done = true
	if f == nil {
		return nil
	}
	table, column := Ident(f.Object.Table), Ident(f.Column)
	return e.Write(ctx, nil, func(w *Work) error {
		if read == 1 {
			var first, last sql.NullString
			var n int
			if err := w.Tx.QueryRowContext(ctx, fmt.Sprintf(`SELECT min(%s), max(%[1]s), count(*) FROM %s`, column, table)).Scan(&first, &last, &n); err != nil || n == 0 {
				return err
			}
			pass = order.Even(first.String, last.String, n)
		}
		is, way := ">", ""
		if pass.Down {
			is, way = "<", " DESC"
		}
		rows, err := Table(ctx, w.Tx, fmt.Sprintf(`SELECT id, %[1]s AS key FROM %[2]s WHERE %[1]s %[3]s ? ORDER BY %[1]s%[4]s, id%[4]s LIMIT %[5]d`, column, table, is, way, evenAtOnce+1), pass.Edge)
		if err != nil || len(rows) == 0 {
			return err
		}
		next := ""
		if len(rows) > evenAtOnce {
			next, rows = Str(rows[evenAtOnce]["key"]), rows[:evenAtOnce]
		}
		for i, key := range pass.Slice(next, len(rows)) {
			if err := w.Exec(fmt.Sprintf(`UPDATE %s SET %s = ? WHERE id = ?`, table, column), key, rows[i]["id"]); err != nil {
				return err
			}
		}
		return e.Queue(ctx, w.Tx, "even_rank", fmt.Sprint(id, " ", pass.Edge, " ", pass.Down), e.Now())
	})
}
