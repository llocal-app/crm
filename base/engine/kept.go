package engine

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
)

// Kept is one audience a note may be kept to: a team, a role, whatever an app has.
type Kept struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

func (e *Engine) KeptTo(kinds ...Audience) { e.audiences = append(e.audiences, kinds...) }

func Roles(titles map[string]string) Audience {
	var named []string
	for role, title := range titles {
		named = append(named, fmt.Sprintf("SELECT %s AS id, %s AS name", quoted(role), quoted(title)))
	}
	return Audience{Kind: "role", Label: i18n.T("share.role", "Role"), Named: strings.Join(named, " UNION ALL "), Among: func(v *Viewer, _ string) string {
		held := []string{"NULL"}
		for _, role := range v.Roles {
			held = append(held, quoted(role))
		}
		return "SELECT value AS id FROM json_each(json_array(" + strings.Join(held, ", ") + "))"
	}}
}

func quoted(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func (s *Select) audience(c string) string {
	if s.free {
		return "1"
	}
	me := s.v.Self()
	if me == 0 {
		return c + ".audience IS NULL"
	}
	return fmt.Sprintf(`(%[1]s.audience IS NULL OR EXISTS (SELECT 1 FROM item ai WHERE ai.conversation_id = %[1]s.id AND ai.created_by = %[2]d)
		OR EXISTS (SELECT 1 FROM conversation_link al WHERE al.conversation_id = %[1]s.id AND al.reason IN ('put', 'source') AND %[3]s))`, c, me, s.keptFor(c+".audience", "al.record_id"))
}

// keptFor is whether the viewer is one of those an audience names, on that record.
func (s *Select) keptFor(audience, record string) string {
	may := []string{audience + " IS NULL"}
	if s.v.Self() != 0 {
		for _, a := range s.e.audiences {
			may = append(may, fmt.Sprintf("%s IN (SELECT '%s:' || id FROM (%s))", audience, a.Kind, a.Among(s.v, record)))
		}
	}
	return "(" + strings.Join(may, " OR ") + ")"
}

func (e *Engine) audienceName(c string) string {
	named := "NULL"
	for _, a := range e.audiences {
		named = fmt.Sprintf(`coalesce((SELECT name FROM (%s) WHERE '%s:' || id = %s.audience), %s)`, a.Named, a.Kind, c, named)
	}
	return named
}

func (e *Engine) Audiences(ctx context.Context, v *Viewer, object string, id int64) ([]Kept, error) {
	if _, err := e.Get(ctx, v, object, id, []string{"id"}); err != nil {
		return nil, err
	}
	return e.keeps(ctx, e.db, v, id)
}

// keeps is whom someone may keep a note to: those they are one of themselves, of those the app offers them.
func (e *Engine) keeps(ctx context.Context, q Queryer, v *Viewer, record int64) ([]Kept, error) {
	offered := slices.Clone(e.audiences)
	for i, a := range offered {
		offered[i].Named = a.offered(v)
	}
	return among(ctx, q, v, record, offered)
}

func among(ctx context.Context, q Queryer, v *Viewer, record int64, audiences []Audience) ([]Kept, error) {
	out := []Kept{}
	for _, a := range audiences {
		if err := Each(ctx, q, fmt.Sprintf(`SELECT '%s:' || n.id, n.name FROM (%s) n WHERE n.id IN (SELECT id FROM (%s)) ORDER BY n.name`, a.Kind, a.Named, a.Among(v, fmt.Sprint(record))), nil, func(rows *sql.Rows) error {
			var k Kept
			err := rows.Scan(&k.Key, &k.Name)
			out = append(out, k)
			return err
		}); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (w *Work) mayKeep(key string, record int64) error {
	if key == "" {
		return nil
	}
	all, err := w.e.keeps(w.Ctx, w.Tx, w.V, record)
	for _, k := range all {
		if k.Key == key {
			return err
		}
	}
	return CmpErr(err, RefusingOn("audience", i18n.T("talk.audience", "Keep it to people you are one of yourself.")))
}

func (w *Work) hears(v *Viewer, item int64) (bool, error) {
	var one int
	err := w.Tx.QueryRowContext(w.Ctx, w.e.HearsSQL(w.C, v), item).Scan(&one)
	return err == nil, Ignore(err, sql.ErrNoRows)
}
