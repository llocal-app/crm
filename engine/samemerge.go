package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
)

// Merging two records of an object into one, and taking a merge apart again. Everything
// that pointed at the record that goes points at the one that stays, row by row, and each row
// moved is noted, so an undo within 30 days puts it back. The record that goes is kept in the
// registry, out of every list (deleted_with_id is itself), until the bin's purge takes it
// with the note.

// MergePlan is what a merge of two records would do: which stays, and for each field whose
// values differ, whose value it takes and why.
type MergePlan struct {
	Keep   int64        `json:"keep_id"`
	Lose   int64        `json:"lose_id"`
	Fields []MergeField `json:"fields"`
	// Hangs is what hangs on each, the one that stays first: what the merge moves across.
	Hangs [2][]Hanging `json:"hangs"`
}

type MergeField struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Keep  any    `json:"keep_value"`
	Lose  any    `json:"lose_value"`
	From  string `json:"from"` // keep or lose
	Why   string `json:"why"`  // empty: the other is blank; recent: changed later; source: from the system the rule names; work: at the account's own domain
	// Both says a person's address or number that loses is kept too, as another of theirs.
	Both bool `json:"keeps_both,omitempty"`
}

// mergeable are the fields a merge chooses a value of: what a person can type, of the record's own.
func mergeable(o *Object) []*Field {
	var out []*Field
	for _, f := range o.Fields {
		if f.Column != "" && !f.ReadOnly && f.object.Name != "record" && f.Type != "auto_number" && f.Type != "rollup" {
			out = append(out, f)
		}
	}
	return out
}

// winners are the fields whose value the merge takes from lose, with why, and those it keeps.
func (e *Engine) winners(ctx context.Context, q queryer, o *Object, keep, lose map[string]any, source string) ([]MergeField, error) {
	ref := func(id any) (bool, error) {
		if source == "" {
			return false, nil
		}
		var one int
		err := q.QueryRowContext(ctx, `SELECT 1 FROM external_ref WHERE record_id = ? AND ref >= ? AND ref < ? LIMIT 1`, id, source+":", source+";").Scan(&one)
		return err == nil, ignore(err, sql.ErrNoRows)
	}
	keepRef, err := ref(keep["id"])
	if err != nil {
		return nil, err
	}
	loseRef, err := ref(lose["id"])
	if err != nil {
		return nil, err
	}
	when := func(row map[string]any, f *Field) (string, error) {
		at := str(row["updated_at"])
		if f.Tracked {
			var last sql.NullString
			if err := q.QueryRowContext(ctx, `SELECT max(changed_at) FROM field_history WHERE record_id = ? AND field_id = ?`, row["id"], f.ID).Scan(&last); err != nil {
				return "", err
			}
			at = cmpString(last.String, str(row["created_at"]))
		}
		return at, nil
	}
	// An address at the account's own domain comes first, then any company's, then a free-mail one.
	rank := func(address any) (int, error) {
		d := normalDomain(str(address))
		if d == "" {
			return 2, nil
		}
		var one int
		err := q.QueryRowContext(ctx, `SELECT 1 FROM account_domain WHERE domain = ?1 AND account_id IN (?2, ?3)
			UNION ALL SELECT 1 FROM person p JOIN record r ON r.id = p.id WHERE p.account_id IN (?2, ?3) AND p.email LIKE '%@' || ?1 AND r.deleted_at IS NULL LIMIT 1`,
			d, keep["account_id"], lose["account_id"]).Scan(&one)
		if err == sql.ErrNoRows {
			return 1, nil
		}
		return 0, err
	}
	var out []MergeField
	for _, f := range mergeable(o) {
		k, l := keep[f.Name], lose[f.Name]
		if same(k, l) || f.Type == "lookup" && (same(l, keep["id"]) || same(l, lose["id"])) {
			continue // a lookup to either of the two would point the survivor at itself
		}
		m := MergeField{Name: f.Name, Label: f.Label, Keep: k, Lose: l, From: "keep", Both: o.Table == "person" && k != nil && l != nil && (f.Type == "email" || f.Type == "phone")}
		if l == nil {
			// The other is blank: the value stays, and a person can still choose the blank.
			m.Why = "empty"
			out = append(out, m)
			continue
		}
		rk, rl := 0, 0
		if f.Type == "email" && k != nil {
			var err error
			if rk, err = rank(k); err != nil {
				return nil, err
			}
			if rl, err = rank(l); err != nil {
				return nil, err
			}
		}
		switch {
		case k == nil:
			m.From, m.Why = "lose", "empty"
		case rk != rl:
			m.Why = "work"
			if rl < rk {
				m.From = "lose"
			}
		case keepRef != loseRef:
			m.Why = "source"
			if loseRef {
				m.From = "lose"
			}
		default:
			m.Why = "recent"
			tk, err := when(keep, f)
			if err != nil {
				return nil, err
			}
			tl, err := when(lose, f)
			if err != nil {
				return nil, err
			}
			if tl > tk {
				m.From = "lose"
			}
		}
		out = append(out, m)
	}
	return out, nil
}

// survivor is the record of two that a rule keeps: the older, or the newer.
func survivor(ctx context.Context, q queryer, newer bool, a, b int64) (keep, lose int64, err error) {
	err = q.QueryRowContext(ctx, `SELECT id FROM record WHERE id IN (?, ?) ORDER BY created_at, id LIMIT 1`, a, b).Scan(&keep)
	if keep == a {
		lose = b
	} else {
		lose = a
	}
	if newer {
		keep, lose = lose, keep
	}
	return keep, lose, err
}

// SamePlan is what merging two records would do, for someone who may read both: by the rule
// named (0: the older stays, the latest value wins), without the fields hidden from them.
func (e *Engine) SamePlan(ctx context.Context, v *Viewer, object string, a, b, rule int64) (*MergePlan, error) {
	c := e.Catalog()
	o, err := c.Object(object)
	if err != nil {
		return nil, err
	}
	if a == b {
		return nil, refuse(400, "Pick two different records to merge.")
	}
	for _, id := range []int64{a, b} {
		if _, err := e.get(ctx, v, object, id, []string{"id"}); err != nil {
			return nil, err
		}
	}
	newer, source := false, ""
	for _, r := range *e.sameRows.Load() {
		if r.id == rule {
			newer, source = r.survivor == "newer", r.source
		}
	}
	p := &MergePlan{}
	if p.Keep, p.Lose, err = survivor(ctx, e.db, newer, a, b); err != nil {
		return nil, err
	}
	rows := [2]map[string]any{}
	for i, id := range []int64{p.Keep, p.Lose} {
		query, args, keys := e.rowSQL(c, nil, o, id, "")
		values, into := make([]any, len(keys)), make([]any, len(keys))
		for j := range values {
			into[j] = &values[j]
		}
		if err := e.db.QueryRowContext(ctx, query, args...).Scan(into...); err != nil {
			return nil, err
		}
		rows[i] = map[string]any{}
		for j, k := range keys {
			rows[i][k] = values[j]
		}
	}
	all, err := e.winners(ctx, e.db, o, rows[0], rows[1], source)
	if err != nil {
		return nil, err
	}
	for i, id := range []int64{p.Keep, p.Lose} {
		if p.Hangs[i], err = e.hangs(ctx, v, object, id); err != nil {
			return nil, err
		}
	}
	p.Fields = []MergeField{}
	for _, m := range all {
		if e.Access.Field(v, o.byName[m.Name]) != "hidden" {
			p.Fields = append(p.Fields, m)
		}
	}
	return p, nil
}

// Merge folds lose into keep: values are what keep is to hold, the rest stays keep's own.
func (e *Engine) Merge(ctx context.Context, v *Viewer, object string, keep, lose int64, values map[string]any) error {
	_, err := e.SameMerge(ctx, v, object, keep, lose, values, false)
	return err
}

// SameMerge folds lose into keep and answers the merge's id. With plan, each field the person
// did not choose takes the rule's default (MergePlan); values chosen win over it. It needs the
// right to change both and to delete records of the object.
func (e *Engine) SameMerge(ctx context.Context, v *Viewer, object string, keep, lose int64, values map[string]any, plan bool) (id int64, err error) {
	err = e.write(ctx, v, func(w *work) error {
		o, err := w.c.Object(object)
		if err != nil {
			return err
		}
		id, err = w.merge(o, keep, lose, values, plan, nil)
		return err
	})
	return id, err
}

// raw is a record's registry row and its table's row, every column, as they are stored.
func (w *work) raw(o *Object, id int64) (map[string]map[string]any, error) {
	out := map[string]map[string]any{}
	for name, query := range map[string]string{"record": `SELECT * FROM record WHERE id = ?`, "row": fmt.Sprintf(`SELECT * FROM %s WHERE id = ?`, ident(o.Table))} {
		rows, err := table(w.ctx, w.tx, query, id)
		if err != nil {
			return nil, err
		}
		if len(rows) != 1 {
			return nil, sql.ErrNoRows
		}
		out[name] = rows[0]
	}
	return out, nil
}

func (w *work) merge(o *Object, keep, lose int64, values map[string]any, plan bool, rule *SameRule) (int64, error) {
	if keep == lose {
		return 0, refuse(400, "Pick two different records to merge.")
	}
	if w.v != nil {
		if _, _, err := w.mine(o.Name, keep); err != nil {
			return 0, err
		}
		if _, _, err := w.mine(o.Name, lose); err != nil {
			return 0, err
		}
		if o.Kind == "record" && !w.e.Access.May(w.v, o, "delete") {
			return 0, refuse(403, "You can't merge %s: a merge deletes one of the two, and you may not delete them.", strings.ToLower(o.Plural))
		}
	}
	kept, err := w.row(o, keep, "")
	if err != nil {
		return 0, err
	}
	gone, err := w.row(o, lose, "")
	if err != nil {
		return 0, err
	}
	if kept == nil || gone == nil || kept["_deleted_at"] != nil || gone["_deleted_at"] != nil || kept["_object"] != gone["_object"] {
		return 0, refuse(404, "There's no such %s.", strings.ToLower(o.Label))
	}
	final, hidden := map[string]any{}, map[string]any{}
	if plan {
		source := ""
		if rule != nil {
			source = rule.Source
		}
		wins, err := w.e.winners(w.ctx, w.tx, o, kept, gone, source)
		if err != nil {
			return 0, err
		}
		for _, m := range wins {
			switch {
			case m.From != "lose":
			case w.v == nil || w.e.Access.Field(w.v, o.byName[m.Name]) == "":
				final[m.Name] = m.Lose
			default:
				hidden[m.Name] = m.Lose // the rule's default, which the person can neither see nor choose
			}
		}
	}
	maps.Copy(final, values)
	before, err := w.raw(o, keep)
	if err != nil {
		return 0, err
	}
	was, err := w.raw(o, lose)
	if err != nil {
		return 0, err
	}
	var from int64
	if err := w.tx.QueryRowContext(w.ctx, `SELECT coalesce(max(id), 0) + 1 FROM field_history`).Scan(&from); err != nil {
		return 0, err
	}
	snap := func(x any) string { b, _ := json.Marshal(x); return string(b) }
	var id, ruleID any
	if rule != nil {
		ruleID = rule.ID
	}
	if err := w.tx.QueryRowContext(w.ctx, `INSERT INTO same_merge (object_id, keep_id, lose_id, rule_id, merged_by, through, merged_at, keep_before, keep_after, lose_before)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, '{}', ?) RETURNING id`, o.ID, keep, lose, ruleID, w.me(), w.through(), w.now, snap(before), snap(was)).Scan(&id); err != nil {
		return 0, err
	}
	merge := id.(int64)
	if o.Table == "person" {
		for x, row := range map[int64]map[string]any{keep: kept, lose: gone} {
			if err := w.addresses(x, row); err != nil {
				return 0, err
			}
		}
	}
	moved, err := w.move(merge, o, keep, lose)
	if err != nil {
		return 0, err
	}
	for _, f := range o.Fields {
		if f.Unique && f.Column != "" && f.object.Name != "record" {
			if err := w.exec(fmt.Sprintf(`UPDATE %s SET %s = NULL WHERE id = ?`, ident(o.Table), ident(f.Column)), lose); err != nil {
				return 0, err
			}
		}
	}
	if err := w.exec(`UPDATE record SET deleted_at = ?, deleted_by = ?, deleted_with_id = id WHERE id = ?`, w.now, w.me(), lose); err != nil {
		return 0, err
	}
	if err := w.exec(`DELETE FROM same_pair WHERE record_id = ?1 OR other_id = ?1`, lose); err != nil {
		return 0, err
	}
	if err := w.exec(`INSERT INTO field_history (record_id, event, old_value, changed_at, changed_by, through) VALUES (?, 'merged', ?, ?, ?, ?)`,
		keep, fmt.Sprintf("%d %s", lose, str(gone["_name"])), w.now, w.me(), cmpAny(w.through(), ruleThrough(rule))); err != nil {
		return 0, err
	}
	for _, f := range o.Fields {
		if f.Rollup != nil {
			w.stale[stale{f, keep}] = true
		}
	}
	w.touch(o, gone)
	if err := w.update(o.Name, keep, final, nil); err != nil {
		return 0, err
	}
	for name, x := range hidden {
		if err := w.exec(fmt.Sprintf(`UPDATE %s SET %s = ? WHERE id = ?`, ident(o.Table), ident(o.byName[name].Column)), x, keep); err != nil {
			return 0, err
		}
	}
	if err := w.rekey(o, keep); err != nil {
		return 0, err
	}
	if err := w.rekeyMoved(moved); err != nil {
		return 0, err
	}
	after, err := w.raw(o, keep)
	if err != nil {
		return 0, err
	}
	if err := w.exec(`UPDATE same_merge SET keep_after = ?, history_from = ?, history_to = (SELECT max(id) FROM field_history) WHERE id = ?`, snap(after), from, merge); err != nil {
		return 0, err
	}
	if rule != nil {
		owners := []int64{num(before["record"]["owner_id"])}
		if other := num(was["record"]["owner_id"]); other != owners[0] {
			owners = append(owners, other)
		}
		for _, u := range owners {
			if err := w.notify(u, "merged", keep, fmt.Sprint("merge:", merge)); err != nil {
				return 0, err
			}
		}
	}
	w.events = append(w.events, Event{o.Name, keep}, Event{o.Name, lose}, Event{Object: o.Name}, Event{Object: "same"})
	return merge, nil
}

// addresses makes each address and number a person holds an endpoint of theirs, so the
// person a merge leaves keeps both where the two held different ones.
func (w *work) addresses(id int64, row map[string]any) error {
	for _, col := range []string{"email", "phone", "mobile"} {
		kind, address := "phone", dialable(str(row[col]))
		if col == "email" {
			kind, address = "email", strings.ToLower(str(row[col]))
		}
		if strings.Trim(address, "+") == "" {
			continue
		}
		if err := w.exec(`INSERT INTO endpoint (kind, address, name, person_id, created_at) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (kind, address) DO UPDATE SET person_id = CASE WHEN endpoint.user_id IS NULL THEN coalesce(endpoint.person_id, excluded.person_id) END`,
			kind, address, str(row["_name"]), id, w.now); err != nil {
			return err
		}
	}
	return nil
}

// ruler is who a rule's merge is made as: nobody here, with the right to everything, named in
// the history as the rule.
func ruler(r *SameRule) *Viewer {
	v := &Viewer{Name: "Duplicate rule", Roles: []string{"admin"}, Admin: true, Through: "duplicate rule"}
	if r != nil {
		v.Through = "duplicate rule: " + r.Name
	}
	return v
}

func ruleThrough(r *SameRule) any {
	if r == nil {
		return nil
	}
	return "duplicate rule: " + r.Name
}

// rekey keeps a record's values again for every rule of its object, as it now stands.
func (w *work) rekey(o *Object, id int64) error {
	row, err := w.row(o, id, "")
	if err != nil || row == nil {
		return err
	}
	for _, r := range w.e.rulesOf(w.c, o.Name) {
		if err := w.sameRecord(r, id, row, str(row["_name"]), true); err != nil {
			return err
		}
	}
	return nil
}

// rekeyMoved keeps again the values of records a merge or an undo changed a lookup of.
func (w *work) rekeyMoved(records []int64) error {
	for _, id := range records {
		o, err := w.kind(id)
		if err != nil {
			return ignore(err, sql.ErrNoRows)
		}
		if err := w.rekey(o, id); err != nil {
			return err
		}
	}
	return nil
}

var keyColumns sync.Map // table: its primary key's columns, or rowid

func (w *work) keyOf(tbl string) ([]string, error) {
	if cols, ok := keyColumns.Load(tbl); ok {
		return cols.([]string), nil
	}
	var cols []string
	err := each(w.ctx, w.tx, `SELECT name FROM pragma_table_info(?) WHERE pk > 0 ORDER BY pk`, []any{tbl}, func(rows *sql.Rows) error {
		var c string
		err := rows.Scan(&c)
		cols = append(cols, c)
		return err
	})
	if len(cols) == 0 {
		cols = []string{"rowid"}
	}
	keyColumns.Store(tbl, cols)
	return cols, err
}

// moves are the columns a merge points at the survivor: the refs to other systems first, then
// every key and custom lookup to a record of the object, its history among them, but the
// duplicate tables' own rows.
func (w *work) moves(o *Object) []pointer {
	moves := []pointer{{"external_ref", "record_id", "record"}}
	for _, p := range w.c.pointers {
		if p.table != "external_ref" && !strings.HasPrefix(p.table, "same_") && (p.parent == "record" || p.parent == o.Table) {
			moves = append(moves, p)
		}
	}
	for _, p := range w.c.pointing(o) {
		if p.f.Custom {
			moves = append(moves, pointer{p.f.object.Table, p.f.Column, ""})
		}
	}
	return moves
}

// move points what pointed at lose at keep, a column at a time, noting each row it moved.
// What cannot move (a tag both have, a link between the two) stays on lose. It answers the
// records whose own lookups it changed.
func (w *work) move(merge int64, o *Object, keep, lose int64) ([]int64, error) {
	var records []int64
	stored := map[string]bool{}
	for _, x := range w.c.Objects {
		stored[x.Table] = x.stored()
	}
	for _, p := range w.moves(o) {
		pk, err := w.keyOf(p.table)
		if err != nil {
			return nil, err
		}
		where := fmt.Sprintf("%s = ?1", ident(p.column))
		if p.table == "record_link" {
			where += " AND record_id <> ?2 AND related_id <> ?2"
		}
		cols := make([]string, len(pk))
		for i, c := range pk {
			cols[i] = ident(c)
			if c == "rowid" {
				cols[i] = "rowid"
			}
		}
		var keys [][]any
		err = each(w.ctx, w.tx, fmt.Sprintf(`SELECT %s FROM %s WHERE %s`, strings.Join(cols, ", "), ident(p.table), where), []any{lose, keep}, func(rows *sql.Rows) error {
			key, into := make([]any, len(pk)), make([]any, len(pk))
			for i := range key {
				into[i] = &key[i]
			}
			keys = append(keys, key)
			return rows.Scan(into...)
		})
		if err != nil || len(keys) == 0 {
			if err != nil {
				return nil, err
			}
			continue
		}
		if err := w.exec(fmt.Sprintf(`UPDATE OR IGNORE %s SET %s = ?2 WHERE %s`, ident(p.table), ident(p.column), where), lose, keep); err != nil {
			return nil, err
		}
		at := slices.Index(pk, p.column)
		test := make([]string, len(pk))
		for i := range pk {
			test[i] = cols[i] + " = ?"
		}
		for _, key := range keys {
			// Moved, unless the row is still lose's: it would have clashed with one keep has.
			var still int
			if err := w.tx.QueryRowContext(w.ctx, fmt.Sprintf(`SELECT count(*) FROM %s WHERE %s AND %s = ?`, ident(p.table), strings.Join(test, " AND "), ident(p.column)),
				append(slices.Clone(key), lose)...).Scan(&still); err != nil {
				return nil, err
			}
			if still == 1 {
				continue
			}
			if at >= 0 {
				key[at] = keep
			}
			said, _ := json.Marshal(key)
			if err := w.exec(`INSERT OR IGNORE INTO same_moved (merge_id, table_name, column_name, row_key) VALUES (?, ?, ?, ?)`, merge, p.table, p.column, string(said)); err != nil {
				return nil, err
			}
			if stored[p.table] && len(pk) == 1 && pk[0] == "id" {
				records = append(records, num(key[0]))
			}
		}
		if p.table == o.Table {
			if err := w.exec(fmt.Sprintf(`UPDATE %s SET %[2]s = NULL WHERE id = ? AND %[2]s = ?`, ident(p.table), ident(p.column)), keep, keep); err != nil {
				return nil, err
			}
		}
	}
	return records, nil
}

// decoded is a value as JSON kept it, as the column holds it again.
func decoded(raw json.RawMessage) any {
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.UseNumber()
	var x any
	d.Decode(&x)
	if n, ok := x.(json.Number); ok {
		if i, err := n.Int64(); err == nil {
			return i
		}
		f, _ := n.Float64()
		return f
	}
	return x
}

// Unmerged is what an undo did: rows put back on the record that went, rows that could not
// be (removed or moved again since), and threads put back on it because they are with one of
// its addresses. What was added to the survivor since by hand (a task, a note, a change)
// cannot be told apart, and stays with the survivor.
type Unmerged struct {
	Back      int64 `json:"moved_back"`
	Missing   int64 `json:"not_moved_back"`
	Rejoined  int64 `json:"threads_moved_back"`
	Unchanged bool  `json:"survivor_unchanged_since"`
}

// SameUndo takes a merge apart again, within 30 days: both records with their own values
// and what was theirs, and the pair remembered as not the same, so no rule merges it again.
// It needs the right to change both and to delete records of the object.
func (e *Engine) SameUndo(ctx context.Context, v *Viewer, id int64) (*Unmerged, error) {
	out := &Unmerged{}
	err := e.write(ctx, v, func(w *work) error {
		var object, keep, lose, from, to sql.NullInt64
		var at string
		var undone sql.NullString
		var keepBefore, keepAfter, loseBefore string
		err := w.tx.QueryRowContext(w.ctx, `SELECT object_id, keep_id, lose_id, merged_at, undone_at, keep_before, keep_after, lose_before, history_from, history_to FROM same_merge WHERE id = ?`, id).
			Scan(&object, &keep, &lose, &at, &undone, &keepBefore, &keepAfter, &loseBefore, &from, &to)
		if err == sql.ErrNoRows {
			return refuse(404, "There's no such merge, or it can't be undone any more.")
		} else if err != nil {
			return err
		}
		o := w.c.byID[object.Int64]
		if o == nil {
			return refuse(404, "There's no such merge, or it can't be undone any more.")
		}
		if w.v != nil {
			if seen, err := w.row(o, keep.Int64, "read"); err != nil || seen == nil {
				return cmpErr(err, refuse(404, "There's no such merge, or it can't be undone any more."))
			}
			if mine, err := w.row(o, lose.Int64, "change"); err != nil || mine == nil {
				return cmpErr(err, refuse(403, "You can't undo this merge."))
			}
			if _, _, err := w.mine(o.Name, keep.Int64); err != nil {
				return err
			}
			if !w.e.Access.May(w.v, o, "delete") {
				return refuse(403, "You can't undo this merge.")
			}
		}
		if undone.Valid {
			return refuse(409, "This merge was undone already.")
		}
		if at < w.e.Now().AddDate(0, 0, -30).UTC().Format(stamp) {
			return refuse(409, "A merge can be undone for 30 days, and this one is older.")
		}
		var keepDeleted sql.NullString
		var loseWith sql.NullInt64
		if err := w.tx.QueryRowContext(w.ctx, `SELECT (SELECT deleted_at FROM record WHERE id = ?), (SELECT deleted_with_id FROM record WHERE id = ?)`, keep, lose).Scan(&keepDeleted, &loseWith); err != nil {
			return err
		}
		if keepDeleted.Valid {
			return refuse(409, "The record that stayed is in the Recycle Bin, or was merged again: bring it back first.")
		}
		if loseWith.Int64 != lose.Int64 {
			return refuse(409, "The record that went is no longer merged away.")
		}
		// What was moved goes back.
		var moved []int64
		err = each(w.ctx, w.tx, `SELECT table_name, column_name, row_key FROM same_moved WHERE merge_id = ?`, []any{id}, func(rows *sql.Rows) error {
			var tbl, col, key string
			if err := rows.Scan(&tbl, &col, &key); err != nil {
				return err
			}
			pk, err := w.keyOf(tbl)
			if err != nil {
				return err
			}
			var values []json.RawMessage
			if err := json.Unmarshal([]byte(key), &values); err != nil {
				return err
			}
			test, args := make([]string, len(pk)), []any{lose.Int64}
			for i, c := range pk {
				test[i] = map[bool]string{true: "rowid", false: ident(c)}[c == "rowid"] + " = ?"
				args = append(args, decoded(values[i]))
			}
			res, err := w.tx.ExecContext(w.ctx, fmt.Sprintf(`UPDATE OR IGNORE %s SET %s = ? WHERE %s AND %[2]s = ?`, ident(tbl), ident(col), strings.Join(test, " AND ")), append(args, keep.Int64)...)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 1 {
				out.Back++
				if pk[0] == "id" && len(pk) == 1 && tbl != "notification" {
					moved = append(moved, args[1].(int64))
				}
			} else {
				out.Missing++
			}
			return nil
		})
		if err != nil {
			return err
		}
		if o.Table == "person" {
			// A thread matched to the survivor since by an address that is the other's again goes with it.
			res, err := w.tx.ExecContext(w.ctx, `UPDATE OR IGNORE conversation_link SET record_id = :lose WHERE record_id = :keep AND reason = 'participant' AND created_at >= :at
				AND conversation_id IN (SELECT i.conversation_id FROM endpoint x JOIN participant p ON p.endpoint_id = x.id JOIN item i ON i.id = p.item_id WHERE x.person_id = :lose)
				AND conversation_id NOT IN (SELECT i.conversation_id FROM endpoint x JOIN participant p ON p.endpoint_id = x.id JOIN item i ON i.id = p.item_id WHERE x.person_id = :keep)`,
				sql.Named("lose", lose.Int64), sql.Named("keep", keep.Int64), sql.Named("at", at))
			if err != nil {
				return err
			}
			out.Rejoined, _ = res.RowsAffected()
		}
		// The record that went, as it was.
		var gone map[string]map[string]json.RawMessage
		if err := json.Unmarshal([]byte(loseBefore), &gone); err != nil {
			return err
		}
		for _, part := range []struct{ tbl, name string }{{o.Table, "row"}, {"record", "record"}} {
			var set []string
			var args []any
			for _, col := range slices.Sorted(maps.Keys(gone[part.name])) {
				if col != "id" {
					set, args = append(set, ident(col)+" = ?"), append(args, decoded(gone[part.name][col]))
				}
			}
			if err := w.exec(fmt.Sprintf(`UPDATE %s SET %s WHERE id = ?`, ident(part.tbl), strings.Join(set, ", ")), append(args, lose.Int64)...); err != nil {
				return mended(err, o)
			}
		}
		// The survivor: each value the merge set, and nobody changed since, as it was before.
		var was, then map[string]map[string]json.RawMessage
		if err := json.Unmarshal([]byte(keepBefore), &was); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(keepAfter), &then); err != nil {
			return err
		}
		now, err := w.raw(o, keep.Int64)
		if err != nil {
			return err
		}
		out.Unchanged = true
		for _, part := range []struct{ tbl, name string }{{o.Table, "row"}, {"record", "record"}} {
			var set []string
			var args []any
			for _, col := range slices.Sorted(maps.Keys(was[part.name])) {
				current, _ := json.Marshal(now[part.name][col])
				switch {
				case col == "id" || string(then[part.name][col]) == string(was[part.name][col]):
				case string(current) != string(then[part.name][col]):
					out.Unchanged = false // changed since: it stays as it is now
				default:
					set, args = append(set, ident(col)+" = ?"), append(args, decoded(was[part.name][col]))
				}
			}
			if len(set) > 0 {
				if err := w.exec(fmt.Sprintf(`UPDATE %s SET %s WHERE id = ?`, ident(part.tbl), strings.Join(set, ", ")), append(args, keep.Int64)...); err != nil {
					return mended(err, o)
				}
			}
		}
		if from.Valid {
			if err := w.exec(`DELETE FROM field_history WHERE record_id = ? AND id BETWEEN ? AND ? AND event = 'changed'`, keep, from, to); err != nil {
				return err
			}
		}
		if err := w.exec(`INSERT INTO field_history (record_id, event, old_value, changed_at, changed_by, through) VALUES (?, 'unmerged', ?, ?, ?, ?)`,
			keep, fmt.Sprintf("%d %s", lose.Int64, string(decodedName(gone))), w.now, w.me(), w.through()); err != nil {
			return err
		}
		for _, x := range []int64{keep.Int64, lose.Int64} {
			row, err := w.row(o, x, "")
			if err != nil {
				return err
			}
			if err := w.index(o, x, str(row["_name"]), row); err != nil {
				return err
			}
			for _, f := range o.Fields {
				if f.Rollup != nil {
					w.stale[stale{f, x}] = true
				}
			}
			w.touch(o, row)
			if err := w.rekey(o, x); err != nil {
				return err
			}
		}
		if err := w.rekeyMoved(moved); err != nil {
			return err
		}
		if err := w.exec(`INSERT OR IGNORE INTO same_apart (record_id, other_id, decided_by, decided_at) VALUES (?, ?, ?, ?)`,
			min(keep.Int64, lose.Int64), max(keep.Int64, lose.Int64), w.me(), w.now); err != nil {
			return err
		}
		if err := w.exec(`DELETE FROM notification WHERE once = ?`, fmt.Sprint("merge:", id)); err != nil {
			return err
		}
		w.events = append(w.events, Event{o.Name, keep.Int64}, Event{o.Name, lose.Int64}, Event{Object: o.Name}, Event{Object: "same"}, Event{Object: "notification"})
		return w.exec(`UPDATE same_merge SET undone_at = ?, undone_by = ? WHERE id = ?`, w.now, w.me(), id)
	})
	return out, err
}

func decodedName(gone map[string]map[string]json.RawMessage) string {
	return str(decoded(gone["record"]["name"]))
}

// SameMergeLine is one merge, as a record's page and the bell offer its undo.
type SameMergeLine struct {
	ID       int64  `json:"id"`
	Object   string `json:"object"`
	Keep     int64  `json:"keep_id"`
	KeepName string `json:"keep_name"`
	Lose     int64  `json:"lose_id"`
	LoseName string `json:"lose_name"`
	// When the record that went was added, and by whom: what tells it from the survivor when the two have one name.
	LoseAdded any    `json:"lose_added_at"`
	LoseBy    any    `json:"lose_added_by.name"`
	Rule      string `json:"rule,omitempty"` // the rule that merged it by itself
	By        any    `json:"merged_by"`
	ByName    any    `json:"merged_by.name"`
	Through   any    `json:"through,omitempty"`
	At        string `json:"merged_at"`
	Undone    any    `json:"undone_at"`
	CanUndo   bool   `json:"can_undo"`
}

// SameMerges are the merges of records the viewer may read, newest first: of one record, kept
// or gone, or all of them.
func (e *Engine) SameMerges(ctx context.Context, v *Viewer, record int64, limit int) ([]SameMergeLine, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	c := e.Catalog()
	s := e.sel(c, v, c.objects["record"], false)
	where := "1"
	if record != 0 {
		where = fmt.Sprintf("(m.keep_id = %d OR m.lose_id = %d)", record, record)
	}
	cutoff := e.Now().AddDate(0, 0, -30).UTC().Format(stamp)
	out := []SameMergeLine{}
	rules := map[int64]string{}
	for _, r := range *e.sameRows.Load() {
		rules[r.id] = r.name
	}
	err := each(ctx, e.db, fmt.Sprintf(`SELECT m.id, m.object_id, m.keep_id, r.name, m.lose_id, m.lose_before->>'$.record.name', m.lose_before->>'$.record.created_at', a.name, m.rule_id, m.merged_by, u.name, m.through, m.merged_at, m.undone_at
		FROM same_merge m JOIN record r ON r.id = m.keep_id LEFT JOIN _user u ON u.id = m.merged_by LEFT JOIN _user a ON a.id = m.lose_before->>'$.record.created_by' WHERE %s AND (%s) IS 1 ORDER BY m.id DESC LIMIT %d`, where, s.whichever("r"), limit),
		e.named(c, v), func(rows *sql.Rows) error {
			var l SameMergeLine
			var object int64
			var rule sql.NullInt64
			if err := rows.Scan(&l.ID, &object, &l.Keep, &l.KeepName, &l.Lose, &l.LoseName, &l.LoseAdded, &l.LoseBy, &rule, &l.By, &l.ByName, &l.Through, &l.At, &l.Undone); err != nil {
				return err
			}
			o := c.byID[object]
			if o == nil {
				return nil
			}
			l.Object, l.KeepName, l.LoseName, l.Rule = o.Name, e.called(v, o, l.KeepName), e.called(v, o, l.LoseName), rules[rule.Int64]
			l.CanUndo = l.Undone == nil && l.At >= cutoff
			out = append(out, l)
			return nil
		})
	return out, err
}

// sureMerges is the job that does what rules sure of a pair found: each merge in a write of
// its own, the survivor as the rule says. A pair a merge is refused for (a record waiting
// for an approval, a rule since switched off) waits for a person instead.
func (e *Engine) sureMerges(ctx context.Context, j *Job) error {
	until := time.Now().Add(slice)
	for time.Now().Before(until) {
		var pair, ruleID, a, b int64
		err := e.db.QueryRowContext(ctx, `SELECT id, rule_id, record_id, other_id FROM same_pair WHERE is_sure = 1 ORDER BY id LIMIT 1`).Scan(&pair, &ruleID, &a, &b)
		if err == sql.ErrNoRows {
			j.Done = true
			return nil
		} else if err != nil {
			return err
		}
		var rule *SameRule
		for _, row := range *e.sameRows.Load() {
			if row.id == ruleID && row.active && !row.removed {
				rule = row.rule(e.Catalog())
			}
		}
		err = e.write(ctx, ruler(rule), func(w *work) error {
			if rule == nil || rule.Broken != "" || rule.Action != "merge" {
				return refuse(409, "The rule is no longer one that merges.")
			}
			if sure, err := w.sure(rule, a, b); err != nil || !sure {
				return cmpErr(err, refuse(409, "Not sure any more."))
			}
			keep, lose, err := survivor(w.ctx, w.tx, rule.Survivor == "newer", a, b)
			if err != nil {
				return err
			}
			_, err = w.merge(rule.o, keep, lose, nil, true, rule)
			return err
		})
		var refused *Error
		if errors.As(err, &refused) {
			_, err = e.db.ExecContext(ctx, `UPDATE same_pair SET is_sure = 0 WHERE id = ?`, pair)
			e.Changed(Event{Object: "same"})
		}
		if err != nil {
			return err
		}
	}
	return nil
}
