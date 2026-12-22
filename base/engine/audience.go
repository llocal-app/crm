package engine

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/llocal-app/crm/base/i18n"
)

// Audience is a kind of people a note may be kept to: a team, a role, whatever an app has.
type Audience struct {
	Kind string
	// Named is a query of the id and the name of each there is.
	Named string
	// Among is a query of the ids of those the viewer is in, for what is said on a record.
	Among func(v *Viewer, record string) string
}

type Kept struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

func (e *Engine) KeptTo(kinds ...Audience) { e.audiences = append(e.audiences, kinds...) }

var Teams = Audience{
	Kind: "team", Named: `SELECT id, name FROM _group WHERE gone_at IS NULL`,
	Among: func(v *Viewer, _ string) string {
		return "SELECT value AS id FROM json_each('[" + Ints(v.Teams) + "]')"
	},
}

func Roles(titles map[string]string) Audience {
	var named []string
	for role, title := range titles {
		named = append(named, fmt.Sprintf("SELECT %s AS id, %s AS name", quoted(role), quoted(title)))
	}
	return Audience{Kind: "role", Named: strings.Join(named, " UNION ALL "), Among: func(v *Viewer, _ string) string {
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
	may := []string{c + ".audience IS NULL"}
	if me := s.v.Self(); me != 0 {
		may = append(may, fmt.Sprintf("EXISTS (SELECT 1 FROM item ai WHERE ai.conversation_id = %s.id AND ai.created_by = %d)", c, me))
		for _, a := range s.e.audiences {
			may = append(may, fmt.Sprintf(`EXISTS (SELECT 1 FROM conversation_link al WHERE al.conversation_id = %[1]s.id AND al.reason IN ('put', 'source') AND %[1]s.audience IN (SELECT '%[2]s:' || id FROM (%[3]s)))`,
				c, a.Kind, a.Among(s.v, "al.record_id")))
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
	return e.among(ctx, e.db, v, id)
}

func (e *Engine) among(ctx context.Context, q Queryer, v *Viewer, record int64) ([]Kept, error) {
	out := []Kept{}
	for _, a := range e.audiences {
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
	all, err := w.e.among(w.Ctx, w.Tx, w.V, record)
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
