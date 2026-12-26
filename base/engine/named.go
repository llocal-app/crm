package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
)

// Keys are how an app's records are written among words, as PAY-12 is, and what finds them.
type Keys struct {
	// Pattern is read by the screens too, so it keeps to what Go and JavaScript both know.
	Pattern string
	Find    func(ctx context.Context, q Queryer, keys []string) (map[string]int64, error)
	// Link is a record's address by its key, where that isn't its page's.
	Link func(key string) string
}

// Known is what something is called to its reader. Of a record that isn't theirs to see it has only the kind of thing it is.
type Known struct {
	Name string `json:"name"`
	Link string `json:"link,omitempty"`
	Over bool   `json:"over,omitempty"`
	Kind string `json:"kind,omitempty"`
}

func (k Known) word() string {
	if k.Kind != "" {
		return i18n.T("names.private", "a private {thing, lower}", "thing", k.Kind).String()
	}
	return cmp.Or(k.Name, i18n.T("names.gone", "something deleted").String())
}

func (e *Engine) Keyed(k Keys) { e.keys = k }

func (e *Engine) KeyPattern() string { return e.keys.Pattern }

// Names says what each of "person-12", "team-3", "record-17", "llocal-" and somebody's llocal id, and a record's key is called now. What isn't the viewer's to see has no name.
func (e *Engine) Names(ctx context.Context, v *Viewer, of []string) (map[string]Known, error) {
	out := map[string]Known{}
	var keys, who []string
	ids := map[string][]int64{}
	for _, what := range of[:min(len(of), 100)] {
		kind, number, _ := strings.Cut(what, "-")
		if kind == "llocal" {
			who = append(who, number)
		} else if id, err := strconv.ParseInt(number, 10, 64); err == nil && (kind == "person" || kind == "team" || kind == "record") {
			ids[kind] = append(ids[kind], id)
		} else {
			keys = append(keys, what)
		}
	}
	finds, err := e.finds(ctx, e.db, e.Catalog(), v)
	if err != nil {
		return nil, err
	}
	for kind, table := range map[string]string{"person": "_user", "team": "_group"} {
		if err := Each(ctx, e.db, fmt.Sprintf(`SELECT id, name FROM %s WHERE id IN (%s)`, table, Ints(ids[kind])), nil, func(rows *sql.Rows) error {
			var id int64
			var name string
			err := rows.Scan(&id, &name)
			if kind == "team" || finds(id) {
				out[fmt.Sprint(kind, "-", id)] = Known{Name: name}
			}
			return err
		}); err != nil {
			return nil, err
		}
	}
	some, _ := json.Marshal(who)
	if err := Each(ctx, e.db, `SELECT id, llocal_id, name FROM _user WHERE llocal_id IN (SELECT value FROM json_each(?))`, []any{string(some)}, func(rows *sql.Rows) error {
		var id int64
		var at, name string
		err := rows.Scan(&id, &at, &name)
		if finds(id) {
			out["llocal-"+at] = Known{Name: name}
		}
		return err
	}); err != nil {
		return nil, err
	}
	known, err := e.recordsTo(ctx, v, ids["record"])
	for id, k := range known {
		out[fmt.Sprint("record-", id)] = k
	}
	if err != nil || len(keys) == 0 || e.keys.Find == nil {
		return out, err
	}
	found, err := e.keys.Find(ctx, e.db, keys)
	if err != nil {
		return nil, err
	}
	known, err = e.recordsTo(ctx, v, slices.Collect(maps.Values(found)))
	for key, id := range found {
		if k := known[id]; k.Kind == "" {
			if e.keys.Link != nil {
				k.Link = e.keys.Link(key)
			}
			out[key] = k
		}
	}
	return out, err
}

const calledMost = 50

// RecordsCalled are those of the objects with a Sign whose name, as a reader sees it, has a word that begins so.
func (e *Engine) RecordsCalled(ctx context.Context, v *Viewer, word string) (ids []int64, err error) {
	c := e.Catalog()
	for object, t := range e.traits {
		if o := c.ByName[object]; t.Sign != "" && o != nil && matching(word, true) != "" {
			query, args := e.FindSQL(c, v, o, word, true, calledMost)
			err = CmpErr(err, Each(ctx, e.Reader(ctx), query, args, func(rows *sql.Rows) error {
				var id, kind int64
				var name string
				err := rows.Scan(&id, &kind, &name)
				ids = append(ids, id)
				return err
			}))
		}
	}
	return ids, err
}

func (e *Engine) byKey(ctx context.Context, c *Catalog, v *Viewer, o *Object, words string) ([]Hit, error) {
	key := strings.ToUpper(strings.TrimSpace(words))
	if e.keys.Find == nil || !regexp.MustCompile(`^(?:`+e.keys.Pattern+`)$`).MatchString(key) {
		return []Hit{}, nil
	}
	found, err := e.keys.Find(ctx, e.db, []string{key})
	if err != nil || found[key] == 0 {
		return []Hit{}, err
	}
	var kind int64
	if err := e.db.QueryRowContext(ctx, `SELECT object_id FROM record WHERE id = ?`, found[key]).Scan(&kind); err != nil || !slices.Contains(c.family(o), c.ByID[kind]) {
		return []Hit{}, Ignore(err, sql.ErrNoRows)
	}
	row, err := e.Get(ctx, v, c.ByID[kind].Name, found[key], []string{"name"})
	if TurnedDown(err) {
		return []Hit{}, nil
	} else if err != nil {
		return nil, err
	}
	return []Hit{{ID: found[key], Object: c.ByID[kind].Name, Name: Str(row["name"])}}, nil
}

func (e *Engine) recordsTo(ctx context.Context, v *Viewer, ids []int64) (map[int64]Known, error) {
	c, of, out := e.Catalog(), map[*Object][]any{}, map[int64]Known{}
	if len(ids) == 0 {
		return out, nil
	}
	if err := Each(ctx, e.Reader(ctx), fmt.Sprintf(`SELECT id, object_id FROM record WHERE id IN (%s)`, Ints(ids)), nil, func(rows *sql.Rows) error {
		var id, kind int64
		err := rows.Scan(&id, &kind)
		o := c.ByID[kind]
		of[o], out[id] = append(of[o], id), Known{Kind: o.Label}
		return err
	}); err != nil {
		return nil, err
	}
	for o, ids := range of {
		stage := slices.IndexFunc(o.Fields, func(f *Field) bool { return f.Type == "stage" })
		fields, called := []string{"id"}, o.title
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
			return nil, err
		} else if err != nil {
			continue
		}
		for _, r := range page.Records {
			id := Num(r["id"])
			n := Known{Link: fmt.Sprint("/o/", o.Name, "/", id)}
			if called != nil {
				n.Name = e.traits[o.Name].Sign + Str(r[called.Name])
			}
			if stage >= 0 {
				if st := c.StageByID[Num(r[o.Fields[stage].Name])]; st != nil {
					n.Over = e.stageKinds[st.Category].Over
				}
			}
			out[id] = n
		}
	}
	return out, nil
}
