package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

type ObjectAccess struct {
	Object        string                         `json:"object"`
	Label         string                         `json:"label"`
	DefaultAccess string                         `json:"default_access"`
	Parent        string                         `json:"parent_field,omitempty"`
	Rights        map[string]Rights              `json:"rights"`
	Teams         []int64                        `json:"teams"`
	Fields        map[string]map[string]string   `json:"fields"`
	HiddenWith    map[string]map[string]FieldRef `json:"hidden_with"`
	WorkedFrom    map[string][]FieldRef          `json:"worked_from"`
	Others        map[string]Others              `json:"others"`
}

type Others struct {
	Read   bool `json:"read"`
	Edit   bool `json:"edit"`
	Delete bool `json:"delete"`
}

func (e *Engine) others(o *Object, role string) Others {
	v := &Viewer{Roles: []string{role}}
	var every func(o *Object, change bool) bool
	every = func(o *Object, change bool) bool {
		r := e.Access.Reach(v, o, change)
		return r.All || !r.None() && o.parent != nil && every(o.parent.Target, change)
	}
	change := every(o, true)
	return Others{Read: every(o, false), Edit: change, Delete: change && o.rights(v.Roles).Delete}
}

type FieldRef struct {
	Object string   `json:"object"`
	Field  string   `json:"field"`
	Label  string   `json:"label"`
	Of     string   `json:"of"`
	Type   string   `json:"type"`
	SeenBy []string `json:"seen_by,omitempty"`
}

func refTo(f *Field) FieldRef {
	return FieldRef{Object: f.Object.Name, Field: f.Name, Label: f.Label, Of: f.Object.Plural, Type: f.Type}
}

func hiddenBy(f *Field, role string, seen map[*Field]bool) *Field {
	for _, x := range f.reads {
		if seen[x] {
			continue
		}
		seen[x] = true
		if x.roles[role] == "hidden" {
			return x
		}
		if by := hiddenBy(x, role, seen); by != nil {
			return by
		}
	}
	return nil
}

func workedFrom(f *Field, roles []string) []FieldRef {
	out, seen := []FieldRef{}, map[*Field]bool{f: true}
	var walk func(*Field)
	walk = func(g *Field) {
		for _, x := range g.reads {
			if seen[x] {
				continue
			}
			seen[x] = true
			if x.Type != "lookup" {
				ref := refTo(x)
				for _, role := range roles {
					if (x.readers == nil || x.readers[role]) && x.held([]string{role}) != "hidden" {
						ref.SeenBy = append(ref.SeenBy, role)
					}
				}
				out = append(out, ref)
			}
			walk(x)
		}
	}
	walk(f)
	return out
}

type AccessSettings struct {
	Roles   []string       `json:"roles"`
	Objects []ObjectAccess `json:"objects"`
}

func OnlyAdmin(v *Viewer) error {
	if v == nil || !v.Admin {
		return Refusing(403, i18n.T("setup.admin", "Only an Admin changes Setup."))
	}
	return nil
}

func (e *Engine) Settings(v *Viewer) (*AccessSettings, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	c := e.Catalog()
	out := &AccessSettings{Roles: c.roles, Objects: []ObjectAccess{}}
	for _, o := range c.Objects {
		if o.Kind != "record" || o.RemovedAt != "" || e.scoped[o.Name] != nil {
			continue
		}
		one := ObjectAccess{Object: o.Name, Label: o.Plural, DefaultAccess: o.DefaultAccess, Parent: o.Parent, Rights: map[string]Rights{},
			Teams: append([]int64{}, o.Teams...), Fields: map[string]map[string]string{}, HiddenWith: map[string]map[string]FieldRef{}, WorkedFrom: map[string][]FieldRef{}, Others: map[string]Others{}}
		for _, role := range c.roles {
			one.Rights[role], one.Others[role] = o.access[role], e.others(o, role)
		}
		for _, f := range o.Fields {
			if len(f.roles) > 0 {
				one.Fields[f.Name] = maps.Clone(f.roles)
			}
			if len(f.reads) > 0 {
				one.WorkedFrom[f.Name] = workedFrom(f, c.roles)
			}
			for _, role := range c.roles {
				if f.roles[role] == "hidden" || f.held([]string{role}) != "hidden" {
					continue
				}
				if by := hiddenBy(f, role, map[*Field]bool{}); by != nil {
					if one.HiddenWith[f.Name] == nil {
						one.HiddenWith[f.Name] = map[string]FieldRef{}
					}
					one.HiddenWith[f.Name][role] = refTo(by)
				}
			}
		}
		out.Objects = append(out.Objects, one)
	}
	return out, nil
}

func (e *Engine) SetObjectAccess(ctx context.Context, v *Viewer, object string, in ObjectAccess) error {
	return e.ChangeAs(ctx, v, "access", "changed", func(tx *sql.Tx, c *Catalog) (string, any, error) {
		o, err := c.Object(object)
		if err != nil {
			return "", nil, err
		}
		if o.Kind != "record" {
			return "", nil, Refusing(400, i18n.T("access.follow", "{plural} follow the record they belong to: set what may be done with that.", "plural", o.Plural))
		}
		if e.scoped[o.Name] != nil {
			return "", nil, Refusing(400, i18n.T("access.elsewhere", "{app, upper} decides who sees {plural, lower} itself, not by role here.", "plural", o.Plural))
		}
		before := map[string]any{"default_access": o.DefaultAccess, "rights": o.access}
		if in.DefaultAccess != "" {
			parent := "none"
			if o.parent != nil {
				parent = o.parent.Target.Label
			}
			if _, err := tx.ExecContext(ctx, `UPDATE _object SET default_access = ? WHERE id = ?`, in.DefaultAccess, o.ID); err != nil {
				return "", nil, Refusing(400, i18n.T("access.default", "{plural} are open to edit, to read, or private{parent, select, none {} other {; {plural, lower} follow their {parent, lower}}}.", "plural", o.Plural, "parent", parent))
			}
		}
		for _, role := range slices.Sorted(maps.Keys(in.Rights)) {
			r := in.Rights[role]
			if !slices.Contains(c.roles, role) {
				return "", nil, Refusing(400, i18n.T("access.no_role", "{role} is not a role Setup gives rights to. An Admin may do everything.", "role", role))
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO object_access (role, object_id, can_create, can_read, can_edit, can_delete, can_view_all, can_modify_all)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (role, object_id) DO UPDATE SET can_create = excluded.can_create, can_read = excluded.can_read,
				can_edit = excluded.can_edit, can_delete = excluded.can_delete, can_view_all = excluded.can_view_all, can_modify_all = excluded.can_modify_all`,
				role, o.ID, r.Create, r.Read, r.Edit, r.Delete, r.ViewAll, r.ModifyAll); err != nil {
				return "", nil, Refusing(400, i18n.T("access.together", "A role that creates, changes, deletes or sees every record also reads them; one that deletes also changes them; one that changes every record also deletes and sees every one."))
			}
		}
		return o.Name, map[string]any{"was": before, "now": in}, nil
	})
}

func (e *Engine) SetFieldAccess(ctx context.Context, v *Viewer, object, field string, roles map[string]string) error {
	return e.ChangeAs(ctx, v, "access", "changed", func(tx *sql.Tx, c *Catalog) (string, any, error) {
		o, err := c.Object(object)
		if err != nil {
			return "", nil, err
		}
		f := o.byName[field]
		if f == nil {
			return "", nil, Refusing(404, i18n.T("field.none", "{plural} have no field called {name}.", "plural", o.Plural, "name", field))
		}
		for _, role := range slices.Sorted(maps.Keys(roles)) {
			if !slices.Contains(c.roles, role) {
				return "", nil, Refusing(400, i18n.T("access.no_field_role", "{role} is not a role Setup gives rights to. An Admin sees and changes every field.", "role", role))
			}
			query, args := `DELETE FROM field_access WHERE role = ? AND field_id = ?`, []any{role, f.ID}
			if roles[role] != "" {
				query, args = `INSERT INTO field_access (role, field_id, access) VALUES (?, ?, ?) ON CONFLICT (role, field_id) DO UPDATE SET access = excluded.access`, []any{role, f.ID, roles[role]}
			}
			if _, err := tx.ExecContext(ctx, query, args...); err != nil {
				return "", nil, Refusing(400, i18n.T("access.field", "A field is hidden, read_only, or neither (empty) for a role."))
			}
		}
		again := "reindex"
		if slices.Contains(slices.Collect(maps.Values(roles)), "hidden") {
			again = hiding
		}
		for _, x := range c.Objects {
			if x.Stored() && x.byName[f.Name] == f {
				if err := e.Queue(ctx, tx, again, fmt.Sprint(x.ID), e.Now()); err != nil {
					return "", nil, err
				}
			}
		}
		return o.Name + "." + f.Name, map[string]any{"was": f.roles, "now": roles}, nil
	})
}

func (e *Engine) SetTeamObjects(ctx context.Context, v *Viewer, team int64, objects []string) error {
	return e.ChangeAs(ctx, v, "access", "changed", func(tx *sql.Tx, c *Catalog) (string, any, error) {
		var name string
		if err := tx.QueryRowContext(ctx, `SELECT name FROM _group WHERE id = ? AND gone_at IS NULL`, team).Scan(&name); err == sql.ErrNoRows {
			return "", nil, Refusing(404, i18n.T("access.no_team", "There's no such team at llocal."))
		} else if err != nil {
			return "", nil, err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM team_object WHERE team_id = ?`, team); err != nil {
			return "", nil, err
		}
		for _, object := range objects {
			o, err := c.Object(object)
			if err != nil {
				return "", nil, err
			}
			if o.Kind != "record" {
				return "", nil, Refusing(400, i18n.T("access.not_held", "{plural} belong to another record, so no team holds them.", "plural", o.Plural))
			}
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO team_object (team_id, object_id) VALUES (?, ?)`, team, o.ID); err != nil {
				return "", nil, err
			}
		}
		return "team " + name, map[string]any{"now": objects}, nil
	})
}

func (e *Engine) HandOn(ctx context.Context, v *Viewer, from, to int64) error {
	return e.ChangeAs(ctx, v, "people", "changed", func(tx *sql.Tx, c *Catalog) (string, any, error) {
		var was, now string
		if err := tx.QueryRowContext(ctx, `SELECT name FROM _user WHERE id = ?`, from).Scan(&was); err == sql.ErrNoRows {
			return "", nil, Refusing(404, i18n.T("access.no_person", "There's no such person."))
		} else if err != nil {
			return "", nil, err
		}
		if err := tx.QueryRowContext(ctx, `SELECT name FROM _user WHERE id = ? AND gone_at IS NULL`, to).Scan(&now); err == sql.ErrNoRows || from == to {
			return "", nil, Refusing(400, i18n.T("access.hand_on", "Hand them on to someone else who may open {app}."))
		} else if err != nil {
			return "", nil, err
		}
		return fmt.Sprintf("the records of %s to %s", was, now), map[string]any{"from": from, "to": to},
			e.Queue(ctx, tx, "hand_on", strings.TrimSpace(fmt.Sprintf("%d %d %d %s", from, to, v.ID, v.Through)), e.Now())
	})
}

func (e *Engine) handOn(ctx context.Context, j *Job) error {
	var from, to, by int64
	fmt.Sscan(j.About, &from, &to, &by)
	about := strings.SplitN(j.About, " ", 4)
	through := ""
	if len(about) == 4 {
		through = about[3]
	}
	c := e.Catalog()
	kinds := c.owned()
	defer func() {
		var events []Event
		for _, id := range kinds {
			events = append(events, Event{Object: c.ByID[id].Name})
		}
		e.Changed(events...)
	}()
	owner := c.ByName["record"].byName["owner_id"].ID
	for until := time.Now().Add(Slice); time.Now().Before(until); {
		var bite []int64
		for _, pick := range HandOnSQL(c) {
			if err := Each(ctx, e.db, pick, []any{from}, func(rows *sql.Rows) error {
				var id int64
				err := rows.Scan(&id)
				bite = append(bite, id)
				return err
			}); err != nil {
				return err
			}
			if len(bite) > 0 {
				break
			}
		}
		if len(bite) == 0 {
			j.Done = true
			return nil
		}
		err := e.Write(ctx, &Viewer{ID: by, Through: through}, func(w *Work) error {
			if err := w.Exec(fmt.Sprintf(`INSERT INTO field_history (record_id, field_id, old_value, new_value, changed_at, changed_by, through)
				SELECT id, ?, owner_id, ?, ?, ?, ? FROM record WHERE id IN (%s)`, Ints(bite)), owner, fmt.Sprint(to), w.Now, by, w.Through()); err != nil {
				return err
			}
			if err := w.handed(bite, from, to); err != nil {
				return err
			}
			return w.Exec(fmt.Sprintf(`UPDATE record SET owner_id = ?, updated_at = ?, updated_by = ? WHERE id IN (%s)`, Ints(bite)), to, w.Now, by)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) Holdings(ctx context.Context, v *Viewer, people []int64) (map[int64]int64, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	held := map[int64]int64{}
	if len(people) == 0 {
		return held, nil
	}
	query := e.HoldingsSQL(e.Catalog(), people)
	return held, Each(ctx, e.db, query, nil, func(rows *sql.Rows) error {
		var who, n int64
		err := rows.Scan(&who, &n)
		held[who] = n
		return err
	})
}

func (c *Catalog) owned() []int64 {
	var kinds []int64
	for _, o := range c.Objects {
		if o.Kind == "record" {
			kinds = append(kinds, o.ID)
		}
	}
	return kinds
}

func HandOnSQL(c *Catalog) []string {
	return []string{
		fmt.Sprintf(`SELECT id FROM record WHERE object_id IN (%s) AND owner_id = ? AND deleted_at IS NULL AND owner_id IS NOT NULL LIMIT 500`, Ints(c.owned())),
		`SELECT id FROM record WHERE deleted_at IS NOT NULL AND owner_id = ? LIMIT 500`,
	}
}

func (e *Engine) HoldingsSQL(c *Catalog, people []int64) string {
	kinds := c.owned()
	return fmt.Sprintf(`SELECT owner_id, count(*) FROM record WHERE object_id IN (%s) AND owner_id IN (%s) AND deleted_at IS NULL AND owner_id IS NOT NULL GROUP BY owner_id`,
		Ints(kinds), Ints(people))
}

type AuditLine struct {
	ID        int64           `json:"id"`
	At        string          `json:"changed_at"`
	By        any             `json:"user_id"`
	ByName    any             `json:"user_id.name"`
	Through   any             `json:"through,omitempty"`
	Area      string          `json:"area"`
	Operation string          `json:"operation"`
	Target    string          `json:"target"`
	Detail    json.RawMessage `json:"detail"`
}

// AuditAsked narrows the audit trail: to a person, a part of Setup, days of the company's from and to, and lines before one.
type AuditAsked struct {
	By, Before int64
	Area       string
	From, To   string
	Limit      int
}

func (e *Engine) Audit(ctx context.Context, v *Viewer, asked AuditAsked) ([]AuditLine, error) {
	lines := []AuditLine{}
	if asked.Limit <= 0 || asked.Limit > 100 {
		asked.Limit = 100
	}
	return lines, e.AuditEach(ctx, v, asked, func(l AuditLine) error {
		lines = append(lines, l)
		return nil
	})
}

// AuditEach hands over the lines newest first, all of them without a limit.
func (e *Engine) AuditEach(ctx context.Context, v *Viewer, asked AuditAsked, take func(AuditLine) error) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	from, err := e.dayBegins(asked.From, 0)
	if err != nil {
		return err
	}
	to, err := e.dayBegins(asked.To, 1)
	if err != nil {
		return err
	}
	return Each(ctx, e.db, `SELECT a.id, a.changed_at, a.user_id, u.name, a.through, a.area, a.operation, a.target, a.detail FROM setup_audit a LEFT JOIN _user u ON u.id = a.user_id
		WHERE (?1 = 0 OR a.id < ?1) AND (?2 = 0 OR a.user_id = ?2) AND (?3 = '' OR a.area = ?3) AND (?4 = '' OR a.changed_at >= ?4) AND (?5 = '' OR a.changed_at < ?5) ORDER BY a.id DESC LIMIT iif(?6 = 0, -1, ?6)`,
		[]any{asked.Before, asked.By, asked.Area, from, to, asked.Limit}, func(rows *sql.Rows) error {
			var l AuditLine
			var detail string
			if err := rows.Scan(&l.ID, &l.At, &l.By, &l.ByName, &l.Through, &l.Area, &l.Operation, &l.Target, &detail); err != nil {
				return err
			}
			l.Detail = json.RawMessage(detail)
			return take(l)
		})
}

func (e *Engine) dayBegins(day string, after int) (string, error) {
	if day == "" {
		return "", nil
	}
	at, err := time.ParseInLocation(time.DateOnly, day, e.Catalog().Zone())
	if err != nil {
		return "", Refusing(400, i18n.T("audit.day", "A day is written like 2026-12-05."))
	}
	return at.AddDate(0, 0, after).UTC().Format(Stamp), nil
}

// AuditParts are what the audit trail can be narrowed to: who is in it, and which parts of Setup.
type AuditParts struct {
	People []Named  `json:"people"`
	Areas  []string `json:"areas"`
}

func (e *Engine) AuditParts(ctx context.Context, v *Viewer) (*AuditParts, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	out := &AuditParts{People: []Named{}, Areas: []string{}}
	if err := Each(ctx, e.db, `SELECT id, name FROM _user WHERE id IN (SELECT user_id FROM setup_audit) ORDER BY name`, nil, func(rows *sql.Rows) error {
		var n Named
		err := rows.Scan(&n.ID, &n.Name)
		out.People = append(out.People, n)
		return err
	}); err != nil {
		return nil, err
	}
	return out, Each(ctx, e.db, `SELECT DISTINCT area FROM setup_audit ORDER BY area`, nil, func(rows *sql.Rows) error {
		var area string
		err := rows.Scan(&area)
		out.Areas = append(out.Areas, area)
		return err
	})
}
