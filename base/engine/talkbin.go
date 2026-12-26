package engine

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/base/rich"
)

func (w *Work) keep(table, where string, args ...any) ([]map[string]any, error) {
	out := []map[string]any{}
	rows, err := w.Tx.QueryContext(w.Ctx, fmt.Sprintf(`SELECT * FROM %s WHERE %s`, Ident(table), where), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := map[string]any{}
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				vals[i] = string(b)
			}
			row[c] = vals[i]
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (w *Work) putBack(table string, rows []map[string]any) error {
	for _, row := range rows {
		cols, marks, vals := []string{}, []string{}, []any{}
		for c, v := range row {
			if n, ok := v.(json.Number); ok {
				if i, err := n.Int64(); err == nil {
					v = i
				} else if f, err := n.Float64(); err == nil {
					v = f
				}
			}
			cols, marks, vals = append(cols, Ident(c)), append(marks, "?"), append(vals, v)
		}
		if err := w.Exec(fmt.Sprintf(`INSERT INTO %s (%s) VALUES (%s)`, Ident(table), strings.Join(cols, ", "), strings.Join(marks, ", ")), vals...); err != nil {
			return err
		}
	}
	return nil
}

func (w *Work) binItem(id, conversation int64, whole bool) error {
	b := map[string][]map[string]any{}
	var err error
	if b["item"], err = w.keep("item", "id = ?", id); err != nil {
		return err
	}
	for _, table := range append([]string{"item_mention", "item_reaction"}, w.e.talk.Kept...) {
		if b[table], err = w.keep(table, "item_id = ?", id); err != nil {
			return err
		}
	}
	if whole {
		if b["conversation"], err = w.keep("conversation", "id = ?", conversation); err != nil {
			return err
		}
		if b["conversation_link"], err = w.keep("conversation_link", "conversation_id = ?", conversation); err != nil {
			return err
		}
	}
	kept, err := json.Marshal(b)
	if err != nil {
		return err
	}
	if whole {
		// What went of this thread before comes back to it, and is read, as it was at its end.
		talk, _ := json.Marshal(b["conversation"])
		links, _ := json.Marshal(b["conversation_link"])
		if err := w.Exec(`UPDATE item_bin SET kept = json_set(kept, '$.conversation', json(?), '$.conversation_link', json(?))
			WHERE record_id IN (SELECT record_id FROM conversation_link WHERE conversation_id = ?3) AND kept->>'$.item[0].conversation_id' = ?3`, string(talk), string(links), conversation); err != nil {
			return err
		}
	}
	if err := w.Exec(`UPDATE file SET is_draft = 1 WHERE item_id = ? AND EXISTS (SELECT 1 FROM conversation WHERE id = ? AND audience IS NOT NULL)`, id, conversation); err != nil {
		return err
	}
	if err := w.Exec(`INSERT INTO item_bin (id, kind, record_id, said, created_by, deleted_by, deleted_at, kept)
		SELECT i.id, i.kind, (SELECT l.record_id FROM conversation_link l WHERE l.conversation_id = i.conversation_id ORDER BY l.reason <> 'put', l.created_at LIMIT 1),
			substr(trim(coalesce(nullif(c.subject, ''), i.body)), 1, 120), i.created_by, ?, ?, ?
		FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.id = ?`, w.Me(), w.Now, string(kept), id); err != nil || w.e.talk.Binned == nil {
		return err
	}
	return w.e.talk.Binned(w, id)
}

func (w *Work) standing(table string, rows []map[string]any) ([]map[string]any, error) {
	keys, err := foreignKeys(w.Ctx, w.Tx, table)
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for _, row := range rows {
		here := 1
		for _, k := range keys {
			if here == 1 && row[k.from] != nil {
				if err := w.Tx.QueryRowContext(w.Ctx, fmt.Sprintf(`SELECT count(*) FROM %s WHERE id = ?`, Ident(k.table)), row[k.from]).Scan(&here); err != nil {
					return nil, err
				}
			}
		}
		if here == 1 {
			out = append(out, row)
		}
	}
	return out, nil
}

func (e *Engine) BinnedActivities(ctx context.Context, v *Viewer) ([]map[string]any, error) {
	out := []map[string]any{}
	if v == nil || v.ID == 0 {
		return out, nil
	}
	c := e.Catalog()
	s := e.Select(c, v, c.ByName["record"], false)
	err := Each(ctx, e.db, fmt.Sprintf(`SELECT b.id, b.kind, b.said, b.deleted_at, b.deleted_by, u.name, r.id, r.object_id, r.name
		FROM item_bin b LEFT JOIN "_user" u ON u.id = b.deleted_by LEFT JOIN record r ON r.id = b.record_id
		WHERE %s ORDER BY b.deleted_at DESC, b.id DESC LIMIT 200`, s.theirBin()), nil, func(rows *sql.Rows) error {
		var id int64
		var kind, said, at string
		var by, record, object sql.NullInt64
		var who, name sql.NullString
		if err := rows.Scan(&id, &kind, &said, &at, &by, &who, &record, &object, &name); err != nil {
			return err
		}
		row := map[string]any{"id": id, "kind": kind, "said": said, "deleted_at": at, "deleted_by": nil, "deleted_by.name": nil}
		if by.Valid {
			row["deleted_by"], row["deleted_by.name"] = by.Int64, who.String
		}
		if record.Valid && c.ByID[object.Int64] != nil {
			o := c.ByID[object.Int64]
			row["on"] = map[string]any{"id": record.Int64, "object": o.Name, "name": e.Called(v, o, name.String)}
		}
		out = append(out, row)
		return nil
	})
	return out, err
}

// theirBin is what somebody wrote, or removed and may still read, on a record they still read.
func (s *Select) theirBin() string {
	me, removed := s.v.Self(), "1"
	if !s.v.Admin {
		removed = fmt.Sprintf("b.deleted_by = %d", me)
	}
	const thread = `FROM conversation WHERE id = b.kept->>'$.item[0].conversation_id'`
	kept := `iif(EXISTS (SELECT 1 ` + thread + `), (SELECT audience ` + thread + `), b.kept->>'$.conversation[0].audience')`
	return fmt.Sprintf("(b.created_by = %d OR %s AND %s) AND (r.id IS NULL OR (%s) IS 1)", me, removed, s.keptFor(kept, "b.record_id"), s.Whichever("r"))
}

func (e *Engine) RestoreActivity(ctx context.Context, v *Viewer, id int64) error {
	if v == nil || v.ID == 0 {
		return Refusing(404, i18n.T("bin.not_there", "That isn't in the Recycle Bin."))
	}
	return e.Write(ctx, v, func(w *Work) error {
		var kept string
		s := e.Select(w.C, v, w.C.ByName["record"], false)
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT b.kept FROM item_bin b LEFT JOIN record r ON r.id = b.record_id WHERE b.id = ? AND `+s.theirBin(), id).Scan(&kept); err != nil {
			return CmpErr(Ignore(err, sql.ErrNoRows), Refusing(404, i18n.T("bin.not_there", "That isn't in the Recycle Bin.")))
		}
		var b map[string][]map[string]any
		d := json.NewDecoder(bytes.NewReader([]byte(kept)))
		d.UseNumber()
		if err := d.Decode(&b); err != nil {
			return err
		}
		conversation := b["item"][0]["conversation_id"]
		var here int
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT count(*) FROM conversation WHERE id = ?`, conversation).Scan(&here); err != nil {
			return err
		}
		if here == 0 {
			if len(b["conversation"]) == 0 {
				return Refusing(400, i18n.T("bin.thread_gone", "The thread it was in is gone, so it can't come back."))
			}
			if err := w.putBack("conversation", b["conversation"]); err != nil {
				return err
			}
			links, err := w.standing("conversation_link", b["conversation_link"])
			if err != nil {
				return err
			}
			if len(links) == 0 {
				return Refusing(400, i18n.T("bin.record_gone", "What it was on is gone, so it can't come back."))
			}
			if err := w.putBack("conversation_link", links); err != nil {
				return err
			}
		}
		if err := w.putBack("item", b["item"]); err != nil {
			return err
		}
		for _, table := range append([]string{"item_mention", "item_reaction"}, w.e.talk.Kept...) {
			rows, err := w.standing(table, b[table])
			if err != nil {
				return err
			}
			if err := w.putBack(table, rows); err != nil {
				return err
			}
		}
		for _, step := range []func() error{
			func() error {
				var body string
				if err := w.Tx.QueryRowContext(w.Ctx, `SELECT body FROM item WHERE id = ?`, id).Scan(&body); err != nil {
					return err
				}
				return w.spoke(id, body)
			},
			func() error {
				return w.Exec(`INSERT OR REPLACE INTO item_search (rowid, body) SELECT i.id, trim(c.subject || ' ' || i.body) FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.id = ?`, id)
			},
			func() error {
				return w.Exec(`UPDATE conversation SET item_count = (SELECT count(*) FROM item WHERE conversation_id = ?1) WHERE id = ?1`, conversation)
			},
			func() error { return w.Exec(`DELETE FROM item_bin WHERE id = ?`, id) },
			func() error {
				doc, ok := b["item"][0]["doc"].(string)
				if !ok {
					return nil
				}
				records, err := w.IDs(`SELECT record_id FROM conversation_link WHERE conversation_id = ?`, conversation)
				if err != nil {
					return err
				}
				return w.keptFiles(rich.Stored(doc), records, id, b["item"][0]["created_by"])
			},
			func() error {
				return CmpErr(w.scoped("item", id, ToMake, i18n.T("talk.cant_write", "You can't comment here.")), w.spokenOn(id))
			},
		} {
			if err := step(); err != nil {
				return err
			}
		}
		w.Events = append(w.Events, Event{Object: "activity", ID: id})
		return nil
	})
}
