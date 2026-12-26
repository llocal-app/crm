package engine

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"
)

type Happening struct {
	At      string   `json:"at"`
	By      int64    `json:"by,omitempty"`
	ByName  string   `json:"by.name,omitempty"`
	Through string   `json:"through,omitempty"`
	Object  string   `json:"object"`
	Record  int64    `json:"record"`
	Name    string   `json:"name"`
	Did     string   `json:"did"`
	Said    string   `json:"said,omitempty"`
	Turned  []Turned `json:"turned,omitempty"`
}

type Turned struct {
	Field string `json:"field"`
	Old   any    `json:"old"`
	New   any    `json:"new"`
	Was   any    `json:"was,omitempty"`
	Now   any    `json:"now,omitempty"`

	points *Field
}

const (
	streamed = 30
	lately   = 40
)

func (e *Engine) stream(ctx context.Context, a *Asking) ([]Happening, error) {
	by := Num(a.Inputs["by"])
	if o, view := e.viewOf(a.V, Num(a.Inputs["view"])); view != nil {
		return e.Stream(ctx, a.V, Query{Scope: view.Scope, Filters: view.Filters}, by, o.Name)
	}
	all, err := e.offerings(ctx, a.V, Question{Type: "object"})
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, o := range all[:min(len(all), 8)] {
		names = append(names, o.Value)
	}
	return e.Stream(ctx, a.V, Query{}, by, names...)
}

// Stream is what was made, changed and said lately on the records a query finds, by one person or anyone.
func (e *Engine) Stream(ctx context.Context, v *Viewer, of Query, by int64, names ...string) (_ []Happening, err error) {
	ctx, done := Bounded(ctx, &err)
	defer done()
	c := e.Catalog()
	said, err := e.lastSaidOn(ctx)
	if err != nil {
		return nil, err
	}
	on, seen := map[int64]Hit{}, []Happening{}
	for _, object := range names {
		for _, more := range []Query{{Sort: []string{"-updated_at"}}, {Filters: []Filter{{"id", "in", said}}}} {
			if len(more.Filters) > 0 && len(said) == 0 {
				continue
			}
			q := of
			named := ""
			q.Object, q.Fields, q.Sort, q.Limit, q.Filters = object, []string{"name", "created_at", "created_by"}, more.Sort, lately, append(slices.Clone(of.Filters), more.Filters...)
			if title := c.ByName[object].title; title != nil && e.Access.Field(v, title) != "hidden" {
				named = title.Name
				q.Fields = append(q.Fields, named)
			}
			page, err := e.List(ctx, v, q)
			if err != nil {
				return nil, err
			}
			for _, r := range page.Records {
				id := Num(r["id"])
				if on[id].ID == 0 {
					on[id] = Hit{ID: id, Object: object, Name: cmp.Or(Str(r[named]), Str(r["name"]))}
					seen = append(seen, Happening{At: Str(r["created_at"]), By: Num(r["created_by"]), ByName: Str(r["created_by.name"]), Record: id, Did: "made"})
				}
			}
		}
	}
	if len(on) == 0 {
		return seen, nil
	}
	changed, err := e.changedLately(ctx, v, on, by)
	if err != nil {
		return nil, err
	}
	talked, err := e.saidLately(ctx, v, on, by)
	if err != nil {
		return nil, err
	}
	seen = append(append(slices.DeleteFunc(seen, func(h Happening) bool { return by != 0 && h.By != by }), changed...), talked...)
	slices.SortStableFunc(seen, func(x, y Happening) int { return cmp.Compare(y.At, x.At) })
	seen = seen[:min(len(seen), streamed)]
	for i := range seen {
		seen[i].Object, seen[i].Name = on[seen[i].Record].Object, on[seen[i].Record].Name
	}
	return seen, nil
}

func (e *Engine) lastSaidOn(ctx context.Context) (ids []any, err error) {
	return ids, Each(ctx, e.db, `SELECT DISTINCT l.record_id FROM (SELECT conversation_id FROM item ORDER BY id DESC LIMIT 200) i JOIN conversation_link l ON l.conversation_id = i.conversation_id`, nil, func(rows *sql.Rows) error {
		var id int64
		err := rows.Scan(&id)
		ids = append(ids, id)
		return err
	})
}

func recordsOf(on map[int64]Hit) string {
	ids := make([]int64, 0, len(on))
	for id := range on {
		ids = append(ids, id)
	}
	return Ints(ids)
}

func onlyBy(column string, by int64) string {
	if by == 0 {
		return ""
	}
	return fmt.Sprintf(" AND %s = %d", column, by)
}

func (e *Engine) changedLately(ctx context.Context, v *Viewer, on map[int64]Hit, by int64) ([]Happening, error) {
	c := e.Catalog()
	var out []Happening
	to := newPointed()
	err := Each(ctx, e.db, fmt.Sprintf(`SELECT h.record_id, h.event, h.field_id, h.old_value, h.new_value, h.changed_at, coalesce(h.changed_by, 0), coalesce(`+wrote("h")+`, ''), coalesce(h.through, '')
		FROM field_history h LEFT JOIN _user u ON u.id = h.changed_by WHERE h.event <> 'deleted' AND h.record_id IN (%s)%s ORDER BY h.changed_at DESC, h.id DESC LIMIT %d`, recordsOf(on), onlyBy("h.changed_by", by), 4*streamed), nil, func(rows *sql.Rows) error {
		var h Happening
		var field sql.NullInt64
		var t Turned
		if err := rows.Scan(&h.Record, &h.Did, &field, &t.Old, &t.New, &h.At, &h.By, &h.ByName, &h.Through); err != nil {
			return err
		}
		if f := c.FieldByID[field.Int64]; f != nil {
			// What is worked out follows from something somebody did, which is told.
			if f.ReadOnly || f.Type == "rank" || e.Access.Field(v, f) == "hidden" {
				return nil
			}
			t.Field = f.Name
			if cmp.Or(f.Target, f.Of) != nil {
				t.points = f
				to.ask(f, t.Old, t.New)
			} else {
				t.Old, t.New = Shown(f, f.whole(f.asWords(t.Old))), Shown(f, f.whole(f.asWords(t.New)))
			}
			h.Turned = []Turned{t}
		}
		if n := len(out); n > 0 && out[n-1].Record == h.Record && out[n-1].At == h.At && out[n-1].By == h.By && out[n-1].Did == h.Did {
			out[n-1].Turned = append(out[n-1].Turned, h.Turned...)
			return nil
		}
		out = append(out, h)
		return nil
	})
	if err == nil {
		err = to.find(ctx, e, v)
	}
	for _, h := range out {
		for i, t := range h.Turned {
			if t.points != nil {
				h.Turned[i].Old, h.Turned[i].Was = to.shown(t.points, t.Old)
				h.Turned[i].New, h.Turned[i].Now = to.shown(t.points, t.New)
			}
		}
	}
	return out, err
}

func (e *Engine) saidLately(ctx context.Context, v *Viewer, on map[int64]Hit, by int64) ([]Happening, error) {
	c := e.Catalog()
	s := e.Select(c, v, c.ByName["record"], false)
	var out []Happening
	query := fmt.Sprintf(`SELECT min(l.record_id), i.kind, i.occurred_at, coalesce(i.created_by, 0), coalesce(`+wrote("i")+`, ''), i.body, coalesce(i.doc, '') FROM conversation_link l JOIN conversation c ON c.id = l.conversation_id
		JOIN item i ON i.conversation_id = c.id LEFT JOIN _user u ON u.id = i.created_by
		WHERE l.record_id IN (%s) AND (%s) IS 1%s GROUP BY i.id ORDER BY i.occurred_at DESC, i.id DESC LIMIT %d`, recordsOf(on), s.heard("c", "i"), onlyBy("i.created_by", by), streamed)
	return out, Each(ctx, e.db, query, append(s.args, e.Params(c, v)...), func(rows *sql.Rows) error {
		h := Happening{Did: "said"}
		var kind, body, doc string
		err := rows.Scan(&h.Record, &kind, &h.At, &h.By, &h.ByName, &body, &doc)
		if err == nil {
			body, err = e.WordsFor(ctx, v, body, doc)
		}
		if err != nil {
			return err
		}
		h.Said = excerpt(body, nil)
		out = append(out, h)
		return nil
	})
}

// Chatter is how much was said on a record, by how many.
type Chatter struct{ Said, By int64 }

// Talked counts the notes on some records that the reader may hear.
func (e *Engine) Talked(ctx context.Context, v *Viewer, records []int64) (map[int64]Chatter, error) {
	c, out := e.Catalog(), map[int64]Chatter{}
	s := e.Select(c, v, c.ByName["record"], false)
	query := fmt.Sprintf(`SELECT l.record_id, count(DISTINCT i.id), count(DISTINCT i.created_by) FROM conversation_link l JOIN conversation c ON c.id = l.conversation_id JOIN item i ON i.conversation_id = c.id JOIN record lr ON lr.id = l.record_id
		WHERE l.record_id IN (%s) AND i.kind = 'note' AND (%s) IS 1 AND (%s) IS 1 GROUP BY 1`, Ints(records), s.heard("c", "i"), s.Whichever("lr"))
	return out, Each(ctx, e.db, query, append(s.args, e.Params(c, v)...), func(rows *sql.Rows) error {
		var id int64
		var t Chatter
		err := rows.Scan(&id, &t.Said, &t.By)
		out[id] = t
		return err
	})
}
