package engine

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
)

// A note, call or meeting deleted from a timeline waits in the Recycle Bin for 30 days, as a
// record does: item_bin keeps its rows whole (the item, whom it mentions and was with, and its
// thread and links when they went with it), and RestoreActivity puts them back under the
// same ids. Talk is no record, so it waits beside the records, not among them.

// keep is the rows of a table that a query names, each by its columns, for putting back.
func (w *work) keep(table, where string, args ...any) ([]map[string]any, error) {
	out := []map[string]any{}
	rows, err := w.tx.QueryContext(w.ctx, fmt.Sprintf(`SELECT * FROM %s WHERE %s`, ident(table), where), args...)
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

// putBack writes kept rows into their table again, as they were.
func (w *work) putBack(table string, rows []map[string]any) error {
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
			cols, marks, vals = append(cols, ident(c)), append(marks, "?"), append(vals, v)
		}
		if err := w.exec(fmt.Sprintf(`INSERT INTO %s (%s) VALUES (%s)`, ident(table), strings.Join(cols, ", "), strings.Join(marks, ", ")), vals...); err != nil {
			return err
		}
	}
	return nil
}

type binned struct {
	Item         []map[string]any `json:"item"`
	Mentions     []map[string]any `json:"item_mention"`
	Participants []map[string]any `json:"participant"`
	Conversation []map[string]any `json:"conversation"`
	Links        []map[string]any `json:"conversation_link"`
}

// binItem keeps an item and what goes with it, before it is deleted; whole is whether its
// thread goes too, being nothing else's.
func (w *work) binItem(id, conversation int64, whole bool) error {
	var b binned
	var err error
	if b.Item, err = w.keep("item", "id = ?", id); err != nil {
		return err
	}
	if b.Mentions, err = w.keep("item_mention", "item_id = ?", id); err != nil {
		return err
	}
	if b.Participants, err = w.keep("participant", "item_id = ?", id); err != nil {
		return err
	}
	if whole {
		if b.Conversation, err = w.keep("conversation", "id = ?", conversation); err != nil {
			return err
		}
		if b.Links, err = w.keep("conversation_link", "conversation_id = ?", conversation); err != nil {
			return err
		}
	}
	kept, err := json.Marshal(b)
	if err != nil {
		return err
	}
	return w.exec(`INSERT INTO item_bin (id, kind, record_id, said, created_by, deleted_by, deleted_at, endpoints, kept)
		SELECT i.id, i.kind, (SELECT l.record_id FROM conversation_link l WHERE l.conversation_id = i.conversation_id ORDER BY l.reason <> 'put', l.created_at LIMIT 1),
			substr(trim(coalesce(nullif(c.subject, ''), i.body)), 1, 120), i.created_by, ?, ?,
			(SELECT json_group_array(endpoint_id) FROM participant WHERE item_id = i.id), ?
		FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.id = ?`, w.me(), w.now, string(kept), id)
}

// BinnedActivities are the notes, calls and meetings in the Recycle Bin that are the viewer's
// to restore: those they wrote or deleted, and for an Admin every one. Each says what it was on.
func (e *Engine) BinnedActivities(ctx context.Context, v *Viewer) ([]map[string]any, error) {
	out := []map[string]any{}
	if v == nil || v.ID == 0 {
		return out, nil
	}
	c := e.Catalog()
	s := e.sel(c, v, c.objects["record"], false)
	err := each(ctx, e.db, fmt.Sprintf(`SELECT b.id, b.kind, b.said, b.deleted_at, b.deleted_by, u.name, r.id, r.object_id, r.name, (%s) IS 1
		FROM item_bin b LEFT JOIN "_user" u ON u.id = b.deleted_by LEFT JOIN record r ON r.id = b.record_id
		WHERE b.created_by = ?1 OR b.deleted_by = ?1 OR ?2 ORDER BY b.deleted_at DESC, b.id DESC LIMIT 200`, s.whichever("r")), []any{v.ID, v.Admin}, func(rows *sql.Rows) error {
		var id int64
		var kind, said, at string
		var by, record, object sql.NullInt64
		var who, name sql.NullString
		var sees bool
		if err := rows.Scan(&id, &kind, &said, &at, &by, &who, &record, &object, &name, &sees); err != nil {
			return err
		}
		row := map[string]any{"id": id, "kind": kind, "said": said, "deleted_at": at, "deleted_by": nil, "deleted_by.name": nil}
		if by.Valid {
			row["deleted_by"], row["deleted_by.name"] = by.Int64, who.String
		}
		// What it was on is named only to whoever may read that.
		if record.Valid && sees && c.byID[object.Int64] != nil {
			o := c.byID[object.Int64]
			row["on"] = map[string]any{"id": record.Int64, "object": o.Name, "name": e.called(v, o, name.String)}
		}
		out = append(out, row)
		return nil
	})
	return out, err
}

// RestoreActivity puts a binned note, call or meeting back where it was, for whoever wrote or
// deleted it, or an Admin.
func (e *Engine) RestoreActivity(ctx context.Context, v *Viewer, id int64) error {
	return e.write(ctx, v, func(w *work) error {
		var kept string
		var by, deleter sql.NullInt64
		err := w.tx.QueryRowContext(w.ctx, `SELECT kept, created_by, deleted_by FROM item_bin WHERE id = ?`, id).Scan(&kept, &by, &deleter)
		mine := w.v != nil && w.v.ID != 0 && (by.Int64 == w.v.ID || deleter.Int64 == w.v.ID || w.v.Admin)
		switch {
		case err == sql.ErrNoRows || err == nil && !mine:
			return refusing(404, i18n.T("bin.not_there", "That isn't in the Recycle Bin."))
		case err != nil:
			return err
		}
		var b binned
		d := json.NewDecoder(bytes.NewReader([]byte(kept)))
		d.UseNumber()
		if err := d.Decode(&b); err != nil {
			return err
		}
		conversation := b.Item[0]["conversation_id"]
		var here int
		if err := w.tx.QueryRowContext(w.ctx, `SELECT count(*) FROM conversation WHERE id = ?`, conversation).Scan(&here); err != nil {
			return err
		}
		if here == 0 {
			if len(b.Conversation) == 0 {
				return refusing(400, i18n.T("bin.thread_gone", "The thread it was in is gone, so it can't come back."))
			}
			// Links to records deleted for good meanwhile are left out: what it was on is what is still here.
			links := []map[string]any{}
			for _, l := range b.Links {
				var there int
				if err := w.tx.QueryRowContext(w.ctx, `SELECT count(*) FROM record WHERE id = ? AND (? IS NULL OR EXISTS (SELECT 1 FROM record WHERE id = ?))`, l["record_id"], l["via_record_id"], l["via_record_id"]).Scan(&there); err != nil {
					return err
				}
				if there == 1 {
					links = append(links, l)
				}
			}
			if len(links) == 0 {
				return refusing(400, i18n.T("bin.record_gone", "What it was on is gone, so it can't come back."))
			}
			if err := w.putBack("conversation", b.Conversation); err != nil {
				return err
			}
			if err := w.putBack("conversation_link", links); err != nil {
				return err
			}
		}
		// Whom it was with and mentioned are put back only while they are still here.
		people := []map[string]any{}
		for _, p := range b.Participants {
			var there int
			if err := w.tx.QueryRowContext(w.ctx, `SELECT count(*) FROM endpoint WHERE id = ?`, p["endpoint_id"]).Scan(&there); err != nil {
				return err
			}
			if there == 1 {
				people = append(people, p)
			}
		}
		for _, step := range []func() error{
			func() error { return w.putBack("item", b.Item) },
			func() error { return w.putBack("item_mention", b.Mentions) },
			func() error { return w.putBack("participant", people) },
			func() error {
				return w.exec(`INSERT OR REPLACE INTO item_search (rowid, body) SELECT i.id, trim(c.subject || ' ' || i.body) FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.id = ?`, id)
			},
			func() error {
				return w.exec(`UPDATE conversation SET item_count = (SELECT count(*) FROM item WHERE conversation_id = ?1) WHERE id = ?1`, conversation)
			},
			func() error { return w.exec(`DELETE FROM item_bin WHERE id = ?`, id) },
		} {
			if err := step(); err != nil {
				return err
			}
		}
		w.events = append(w.events, Event{"activity", id})
		return nil
	})
}
