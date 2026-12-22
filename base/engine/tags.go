package engine

import (
	"context"
	"database/sql"
	"strings"
	"unicode/utf8"
)

// Tag is a word put on records, for anyone to filter a list by.
type Tag struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

// Tag puts a tag on a record the viewer may change, making the tag if it is new.
func (e *Engine) Tag(ctx context.Context, v *Viewer, object string, id int64, name string) error {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" || utf8.RuneCountInString(name) > 40 {
		return &Error{Status: 400, Fields: []FieldError{{"name", "A tag is 1 to 40 characters."}}}
	}
	return e.Write(ctx, v, func(w *Work) error {
		if _, _, err := w.Mine(object, id); err != nil {
			return err
		}
		if err := w.Exec(`INSERT INTO tag (name) VALUES (?) ON CONFLICT (name) DO NOTHING`, name); err != nil {
			return err
		}
		w.Events = append(w.Events, Event{object, id})
		return w.Exec(`INSERT INTO record_tag (record_id, tag_id) SELECT ?, id FROM tag WHERE name = ? ON CONFLICT DO NOTHING`, id, name)
	})
}

// Untag takes a tag off a record the viewer may change.
func (e *Engine) Untag(ctx context.Context, v *Viewer, object string, id int64, name string) error {
	return e.Write(ctx, v, func(w *Work) error {
		if _, _, err := w.Mine(object, id); err != nil {
			return err
		}
		w.Events = append(w.Events, Event{object, id})
		return w.Exec(`DELETE FROM record_tag WHERE record_id = ? AND tag_id = (SELECT id FROM tag WHERE name = ?)`, id, name)
	})
}

// Tags are the tags on a record the viewer may read, by name.
func (e *Engine) Tags(ctx context.Context, v *Viewer, object string, id int64) ([]Tag, error) {
	if _, err := e.Get(ctx, v, object, id, []string{"id"}); err != nil {
		return nil, err
	}
	return e.tags(ctx, `SELECT g.name, g.color FROM record_tag rt JOIN tag g ON g.id = rt.tag_id WHERE rt.record_id = ? ORDER BY g.name`, id)
}

// TagNames are the tags there are, whose names start with what was typed: the words people
// tag with, like a picklist's values, without what they are on.
func (e *Engine) TagNames(ctx context.Context, v *Viewer, typed string) ([]Tag, error) {
	if v == nil {
		return nil, Refuse(403, "Only someone signed in sees the tags.")
	}
	typed = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.TrimSpace(typed))
	return e.tags(ctx, `SELECT name, color FROM tag WHERE name LIKE ? ESCAPE '\' ORDER BY name LIMIT 200`, typed+"%")
}

func (e *Engine) tags(ctx context.Context, query string, args ...any) ([]Tag, error) {
	out := []Tag{}
	err := Each(ctx, e.db, query, args, func(rows *sql.Rows) error {
		var t Tag
		err := rows.Scan(&t.Name, &t.Color)
		out = append(out, t)
		return err
	})
	return out, err
}
