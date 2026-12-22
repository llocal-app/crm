package engine

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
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
	Was   string `json:"was,omitempty"`
	Now   string `json:"now,omitempty"`
}

const (
	streamed = 30
	lately   = 40
)

func (e *Engine) stream(ctx context.Context, a *Asking) (_ []Happening, err error) {
	ctx, done := Bounded(ctx, &err)
	defer done()
	c, of := e.Catalog(), Query{}
	names := []string{}
	if o, view := e.viewOf(a.V, Num(a.Inputs["view"])); view != nil {
		names, of.Scope, of.Filters = []string{o.Name}, view.Scope, view.Filters
	} else {
		for _, o := range e.offerings(a.V, Input{Type: "object"}) {
			names = append(names, o.Value)
		}
		names = names[:min(len(names), 8)]
	}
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
			if title := c.ByName[object].title; title != nil && e.Access.Field(a.V, title) != "hidden" {
				named = title.Name
				q.Fields = append(q.Fields, named)
			}
			page, err := e.List(ctx, a.V, q)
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
	by := Num(a.Inputs["by"])
	changed, err := e.changedLately(ctx, a.V, on, by)
	if err != nil {
		return nil, err
	}
	talked, err := e.saidLately(ctx, a.V, on, by)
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
	people := []string{}
	err := Each(ctx, e.db, fmt.Sprintf(`SELECT h.record_id, h.event, h.field_id, h.old_value, h.new_value, h.changed_at, coalesce(h.changed_by, 0), coalesce(u.name, ''), coalesce(h.through, '')
		FROM field_history h LEFT JOIN _user u ON u.id = h.changed_by WHERE h.record_id IN (%s)%s ORDER BY h.changed_at DESC, h.id DESC LIMIT %d`, recordsOf(on), onlyBy("h.changed_by", by), 4*streamed), nil, func(rows *sql.Rows) error {
		var h Happening
		var field sql.NullInt64
		var t Turned
		if err := rows.Scan(&h.Record, &h.Did, &field, &t.Old, &t.New, &h.At, &h.By, &h.ByName, &h.Through); err != nil {
			return err
		}
		if f := c.FieldByID[field.Int64]; f != nil {
			if e.Access.Field(v, f) == "hidden" {
				return nil
			}
			t.Field = f.Name
			if f.Target != nil && f.Target.Kind != "kit" || f.Of != nil {
				t.Old, t.New = nil, nil
			} else {
				t.Old, t.New = Shown(f, f.whole(t.Old)), Shown(f, f.whole(t.New))
			}
			if f.Target != nil && f.Target.Name == "user" {
				people = append(people, fmt.Sprint(Num(t.Old)), fmt.Sprint(Num(t.New)))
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
	if err != nil || len(people) == 0 {
		return out, err
	}
	called := map[int64]string{}
	err = Each(ctx, e.db, `SELECT id, name FROM _user WHERE id IN (`+strings.Join(people, ", ")+`)`, nil, func(rows *sql.Rows) error {
		var id int64
		var name string
		err := rows.Scan(&id, &name)
		called[id] = name
		return err
	})
	for _, h := range out {
		for i, t := range h.Turned {
			if f := c.ByName[on[h.Record].Object].byName[t.Field]; f.Target != nil && f.Target.Name == "user" {
				h.Turned[i].Was, h.Turned[i].Now = called[Num(t.Old)], called[Num(t.New)]
			}
		}
	}
	return out, err
}

func (e *Engine) saidLately(ctx context.Context, v *Viewer, on map[int64]Hit, by int64) ([]Happening, error) {
	c := e.Catalog()
	s := e.Select(c, v, c.ByName["record"], false)
	var out []Happening
	query := fmt.Sprintf(`SELECT min(l.record_id), i.kind, i.occurred_at, coalesce(i.created_by, 0), coalesce(u.name, ''), i.body FROM conversation_link l JOIN conversation c ON c.id = l.conversation_id
		JOIN item i ON i.conversation_id = c.id LEFT JOIN _user u ON u.id = i.created_by
		WHERE l.record_id IN (%s) AND (%s) IS 1%s GROUP BY i.id ORDER BY i.occurred_at DESC, i.id DESC LIMIT %d`, recordsOf(on), s.heard("c", "i"), onlyBy("i.created_by", by), streamed)
	return out, Each(ctx, e.db, query, append(s.args, e.Params(c, v)...), func(rows *sql.Rows) error {
		h := Happening{Did: "said"}
		var kind, body string
		if err := rows.Scan(&h.Record, &kind, &h.At, &h.By, &h.ByName, &body); err != nil {
			return err
		}
		h.Said = excerpt(AnyTag.ReplaceAllString(body, " "), nil)
		out = append(out, h)
		return nil
	})
}
