package engine

import (
	"context"
	"database/sql"
	"strings"
	"unicode/utf8"

	"github.com/llocal-app/crm/base/i18n"
)

type Tag struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

func (e *Engine) Tag(ctx context.Context, v *Viewer, object string, id int64, name string) error {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" || utf8.RuneCountInString(name) > 40 {
		return RefusingOn("name", i18n.T("tag.length", "A tag is 1 to 40 characters."))
	}
	return e.Write(ctx, v, func(w *Work) error {
		if _, _, err := w.Mine(object, id); err != nil {
			return err
		}
		if err := w.Exec(`INSERT INTO tag (name) VALUES (?) ON CONFLICT (name) DO NOTHING`, name); err != nil {
			return err
		}
		w.Events = append(w.Events, Event{Object: object, ID: id})
		return w.Exec(`INSERT INTO record_tag (record_id, tag_id) SELECT ?, id FROM tag WHERE name = ? ON CONFLICT DO NOTHING`, id, name)
	})
}

func (e *Engine) Untag(ctx context.Context, v *Viewer, object string, id int64, name string) error {
	return e.Write(ctx, v, func(w *Work) error {
		if _, _, err := w.Mine(object, id); err != nil {
			return err
		}
		w.Events = append(w.Events, Event{Object: object, ID: id})
		return w.Exec(`DELETE FROM record_tag WHERE record_id = ? AND tag_id = (SELECT id FROM tag WHERE name = ?)`, id, name)
	})
}

func (e *Engine) Tags(ctx context.Context, v *Viewer, object string, id int64) ([]Tag, error) {
	if err := e.IsRecord(ctx, v, object, id); err != nil {
		return nil, err
	}
	return e.tags(ctx, `SELECT g.name, g.color FROM record_tag rt JOIN tag g ON g.id = rt.tag_id WHERE rt.record_id = ? ORDER BY g.name`, id)
}

// TagNames are the tags on what somebody may read, by what they typed.
func (e *Engine) TagNames(ctx context.Context, v *Viewer, typed string) (_ []Tag, err error) {
	if v == nil {
		return nil, Refusing(403, i18n.T("tag.signed_in", "Only someone signed in sees the tags."))
	}
	ctx, done := Bounded(ctx, &err)
	defer done()
	c := e.Catalog()
	s := e.Select(c, v, c.ByName["record"], false)
	may, typed := s.Whichever("r"), strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(strings.TrimSpace(typed))
	return e.tags(ctx, `SELECT g.name, g.color FROM tag g WHERE g.name LIKE `+s.Arg(typed+"%")+` ESCAPE '\'
		AND EXISTS (SELECT 1 FROM record_tag rt JOIN record r ON r.id = rt.record_id WHERE rt.tag_id = g.id AND r.deleted_at IS NULL AND (`+may+`) IS 1)
		ORDER BY g.name LIMIT 200`, append(s.args, e.Params(c, v)...)...)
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
