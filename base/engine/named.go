package engine

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Keys are how an app's records are written among words, as PAY-12 is, and what finds them.
type Keys struct {
	// Pattern is read by the screens too, so it keeps to what Go and JavaScript both know.
	Pattern string
	Find    func(ctx context.Context, q Queryer, keys []string) (map[string]int64, error)
	// Link is a record's address by its key, where that isn't its page's.
	Link func(key string) string
}

type Known struct {
	Name string `json:"name"`
	Link string `json:"link,omitempty"`
	Over bool   `json:"over,omitempty"`
}

func (e *Engine) Keyed(k Keys) { e.keys = k }

func (e *Engine) KeyPattern() string { return e.keys.Pattern }

// Names says what each of "person-12", "team-3" and a record's key is called now. What isn't the viewer's to see has no name.
func (e *Engine) Names(ctx context.Context, v *Viewer, of []string) (map[string]Known, error) {
	out := map[string]Known{}
	var keys []string
	ids := map[string][]int64{}
	for _, what := range of[:min(len(of), 100)] {
		kind, number, _ := strings.Cut(what, "-")
		if id, err := strconv.ParseInt(number, 10, 64); err == nil && (kind == "person" || kind == "team") {
			ids[kind] = append(ids[kind], id)
		} else {
			keys = append(keys, what)
		}
	}
	for kind, table := range map[string]string{"person": "_user", "team": "_group"} {
		if err := Each(ctx, e.db, fmt.Sprintf(`SELECT id, name FROM %s WHERE id IN (%s)`, table, Ints(ids[kind])), nil, func(rows *sql.Rows) error {
			var id int64
			var name string
			err := rows.Scan(&id, &name)
			out[fmt.Sprint(kind, "-", id)] = Known{Name: name}
			return err
		}); err != nil {
			return nil, err
		}
	}
	if len(keys) == 0 || e.keys.Find == nil {
		return out, nil
	}
	found, err := e.keys.Find(ctx, e.db, keys)
	if err != nil {
		return nil, err
	}
	return out, e.keyed(ctx, v, found, out)
}

func (e *Engine) keyed(ctx context.Context, v *Viewer, found map[string]int64, out map[string]Known) error {
	c, of := e.Catalog(), map[*Object][]any{}
	var ids []int64
	for _, id := range found {
		ids = append(ids, id)
	}
	if err := Each(ctx, e.db, fmt.Sprintf(`SELECT id, object_id FROM record WHERE id IN (%s)`, Ints(ids)), nil, func(rows *sql.Rows) error {
		var id, kind int64
		err := rows.Scan(&id, &kind)
		of[c.ByID[kind]] = append(of[c.ByID[kind]], id)
		return err
	}); err != nil {
		return err
	}
	for o, ids := range of {
		stage := slices.IndexFunc(o.Fields, func(f *Field) bool { return f.Type == "stage" })
		fields, called := []string{"id"}, o.title()
		if called == nil {
			called = o.name
		}
		if called != nil && e.Access.Field(v, called) != "hidden" {
			fields = append(fields, called.Name)
		}
		if stage >= 0 && e.Access.Field(v, o.Fields[stage]) != "hidden" {
			fields = append(fields, o.Fields[stage].Name)
		}
		page, err := e.List(ctx, v, Query{Object: o.Name, Fields: fields, Filters: []Filter{{Field: "id", Op: "in", Value: ids}}, Limit: 200})
		if err != nil && !TurnedDown(err) {
			return err
		} else if err != nil {
			continue
		}
		for _, r := range page.Records {
			for key, id := range found {
				if id != r["id"] {
					continue
				}
				n := Known{Link: fmt.Sprint("/o/", o.Name, "/", id)}
				if e.keys.Link != nil {
					n.Link = e.keys.Link(key)
				}
				if called != nil {
					n.Name = Str(r[called.Name])
				}
				if stage >= 0 {
					if st := c.StageByID[Num(r[o.Fields[stage].Name])]; st != nil {
						n.Over = e.stageKinds[st.Category].Over
					}
				}
				out[key] = n
			}
		}
	}
	return nil
}
