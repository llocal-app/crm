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
)

// ObjectAccess is what Setup's Access screen shows and changes of one object: its default,
// what each role may do with its records, the teams they may be with, and for each field set
// for a role whether it is hidden or read-only.
type ObjectAccess struct {
	Object        string                       `json:"object"`
	Label         string                       `json:"label"`
	DefaultAccess string                       `json:"default_access"`
	Parent        string                       `json:"parent_field,omitempty"`
	Rights        map[string]Rights            `json:"rights"`
	Teams         []int64                      `json:"teams"`
	Fields        map[string]map[string]string `json:"fields"`
	// HiddenWith is, for a field kept from a role because what it is worked out from is hidden
	// from that role, the field that hides it, by role: "expected_revenue": {"support": Amount}.
	HiddenWith map[string]map[string]FieldRef `json:"hidden_with"`
	// WorkedFrom is, for each formula and roll-up, every field it is worked out from, through
	// other formulas and roll-ups too: what still shows a role its figures unless hidden as well.
	WorkedFrom map[string][]FieldRef `json:"worked_from"`
	// Others is, by role, what the role may do with a record it does not reach as its own: a
	// colleague's, or for a Manager, one outside their teams.
	Others map[string]Others `json:"others"`
}

// Others is what a role may do with someone else's records.
type Others struct {
	Read   bool `json:"read"`
	Edit   bool `json:"edit"`
	Delete bool `json:"delete"`
}

// others asks the access hook, as the builder and the write path do, whether someone holding
// only the role reaches every record of the object, to read and to change: through the record
// it follows, where it follows one.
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

// FieldRef is a field by its object and name, with the words a screen says it in.
type FieldRef struct {
	Object string `json:"object"`
	Field  string `json:"field"`
	Label  string `json:"label"`
	Of     string `json:"of"` // its object's plural label
	Type   string `json:"type"`
	// SeenBy are the roles that may read it now (worked_from only).
	SeenBy []string `json:"seen_by,omitempty"`
}

func refTo(f *Field) FieldRef {
	return FieldRef{Object: f.Object.Name, Field: f.Name, Label: f.Label, Of: f.Object.Plural, Type: f.Type}
}

// hiddenBy is the field, set hidden from the role, that a field is worked out from, through
// other formulas and roll-ups if need be; nil when nothing it reads is hidden from the role.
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

// workedFrom is every field a field reads, through those it reads in turn, never a lookup's
// own field (the way to the records a roll-up counts) nor the field itself.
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

// AccessSettings are every object's access, and the roles Setup gives rights to: every role
// but Admin, who may do everything and has no rows.
type AccessSettings struct {
	Roles   []string       `json:"roles"`
	Objects []ObjectAccess `json:"objects"`
}

func OnlyAdmin(v *Viewer) error {
	if v == nil || !v.Admin {
		return Refuse(403, "Only an Admin changes Setup.")
	}
	return nil
}

// Settings are the access settings, for an Admin.
func (e *Engine) Settings(v *Viewer) (*AccessSettings, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	c := e.Catalog()
	out := &AccessSettings{Roles: c.roles, Objects: []ObjectAccess{}}
	for _, o := range c.Objects {
		if o.Kind != "record" || o.RemovedAt != "" {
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

// SetObjectAccess changes an object's default, when given, and what each role given may do.
func (e *Engine) SetObjectAccess(ctx context.Context, v *Viewer, object string, in ObjectAccess) error {
	return e.ChangeAs(ctx, v, "access", "changed", func(tx *sql.Tx, c *Catalog) (string, any, error) {
		o, err := c.Object(object)
		if err != nil {
			return "", nil, err
		}
		if o.Kind != "record" {
			return "", nil, Refuse(400, "%s follow the record they belong to: set what may be done with that.", o.Plural)
		}
		before := map[string]any{"default_access": o.DefaultAccess, "rights": o.access}
		if in.DefaultAccess != "" {
			if _, err := tx.ExecContext(ctx, `UPDATE _object SET default_access = ? WHERE id = ?`, in.DefaultAccess, o.ID); err != nil {
				return "", nil, Refuse(400, "%s are open to edit, to read, or private; contacts follow their account.", o.Plural)
			}
		}
		for _, role := range slices.Sorted(maps.Keys(in.Rights)) {
			r := in.Rights[role]
			if !slices.Contains(c.roles, role) {
				return "", nil, Refuse(400, "%s is not a role Setup gives rights to. An Admin may do everything.", role)
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO object_access (role, object_id, can_create, can_read, can_edit, can_delete, can_view_all, can_modify_all)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT (role, object_id) DO UPDATE SET can_create = excluded.can_create, can_read = excluded.can_read,
				can_edit = excluded.can_edit, can_delete = excluded.can_delete, can_view_all = excluded.can_view_all, can_modify_all = excluded.can_modify_all`,
				role, o.ID, r.Create, r.Read, r.Edit, r.Delete, r.ViewAll, r.ModifyAll); err != nil {
				return "", nil, Refuse(400, "A role that creates, changes, deletes or sees every record also reads them; one that deletes also changes them; one that changes every record also deletes and sees every one.")
			}
		}
		return o.Name, map[string]any{"was": before, "now": in}, nil
	})
}

// SetFieldAccess makes a field hidden, read-only or neither ("") for each role given.
func (e *Engine) SetFieldAccess(ctx context.Context, v *Viewer, object, field string, roles map[string]string) error {
	return e.ChangeAs(ctx, v, "access", "changed", func(tx *sql.Tx, c *Catalog) (string, any, error) {
		o, err := c.Object(object)
		if err != nil {
			return "", nil, err
		}
		f := o.byName[field]
		if f == nil {
			return "", nil, Refuse(404, "%s have no field called %s.", o.Plural, field)
		}
		for _, role := range slices.Sorted(maps.Keys(roles)) {
			if !slices.Contains(c.roles, role) {
				return "", nil, Refuse(400, "%s is not a role Setup gives rights to. An Admin sees and changes every field.", role)
			}
			query, args := `DELETE FROM field_access WHERE role = ? AND field_id = ?`, []any{role, f.ID}
			if roles[role] != "" {
				query, args = `INSERT INTO field_access (role, field_id, access) VALUES (?, ?, ?) ON CONFLICT (role, field_id) DO UPDATE SET access = excluded.access`, []any{role, f.ID, roles[role]}
			}
			if _, err := tx.ExecContext(ctx, query, args...); err != nil {
				return "", nil, Refuse(400, "A field is hidden, read_only, or neither (empty) for a role.")
			}
		}
		// What search holds of it follows: a field hidden from any role is never in search.
		for _, x := range c.Objects {
			if x.Stored() && x.byName[f.Name] == f {
				if err := e.Queue(ctx, tx, "reindex", fmt.Sprint(x.ID), e.Now()); err != nil {
					return "", nil, err
				}
			}
		}
		return o.Name + "." + f.Name, map[string]any{"was": f.roles, "now": roles}, nil
	})
}

// SetTeamObjects says which objects' records a team may hold until someone takes them.
func (e *Engine) SetTeamObjects(ctx context.Context, v *Viewer, team int64, objects []string) error {
	return e.ChangeAs(ctx, v, "access", "changed", func(tx *sql.Tx, c *Catalog) (string, any, error) {
		var name string
		if err := tx.QueryRowContext(ctx, `SELECT name FROM _group WHERE id = ? AND gone_at IS NULL`, team).Scan(&name); err == sql.ErrNoRows {
			return "", nil, Refuse(404, "There's no such team at llocal.")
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
				return "", nil, Refuse(400, "%s belong to another record, so no team holds them.", o.Plural)
			}
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO team_object (team_id, object_id) VALUES (?, ?)`, team, o.ID); err != nil {
				return "", nil, err
			}
		}
		return "team " + name, map[string]any{"now": objects}, nil
	})
}

// HandOn gives every record one person has to another, in slices by a job: for a person who
// is gone from llocal, whose records stay theirs until then.
func (e *Engine) HandOn(ctx context.Context, v *Viewer, from, to int64) error {
	return e.ChangeAs(ctx, v, "people", "changed", func(tx *sql.Tx, c *Catalog) (string, any, error) {
		var was, now string
		if err := tx.QueryRowContext(ctx, `SELECT name FROM _user WHERE id = ?`, from).Scan(&was); err == sql.ErrNoRows {
			return "", nil, Refuse(404, "There's no such person.")
		} else if err != nil {
			return "", nil, err
		}
		if err := tx.QueryRowContext(ctx, `SELECT name FROM _user WHERE id = ? AND gone_at IS NULL`, to).Scan(&now); err == sql.ErrNoRows || from == to {
			return "", nil, Refuse(400, "Hand them on to someone else who may open the CRM.")
		} else if err != nil {
			return "", nil, err
		}
		return fmt.Sprintf("the records of %s to %s", was, now), map[string]any{"from": from, "to": to},
			e.Queue(ctx, tx, "hand_on", strings.TrimSpace(fmt.Sprintf("%d %d %d %s", from, to, v.ID, v.Through)), e.Now())
	})
}

// handOn is a slice of HandOn: a bite of the records the person has, out of the bin and in
// it, each with its line of history, until none is left.
func (e *Engine) handOn(ctx context.Context, j *Job) error {
	// "<from> <to> <by> <through>": the last is the AI connection it was asked through, if one.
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
			return w.Exec(fmt.Sprintf(`UPDATE record SET owner_id = ?, updated_at = ?, updated_by = ? WHERE id IN (%s)`, Ints(bite)), to, w.Now, by)
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// Holdings are how many records, out of the bin, each of these people has: what Setup
// offers to hand on for someone who is gone. For an Admin.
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

// owned are the objects whose records someone has.
func (c *Catalog) owned() []int64 {
	var kinds []int64
	for _, o := range c.Objects {
		if o.Kind == "record" {
			kinds = append(kinds, o.ID)
		}
	}
	return kinds
}

// handOnSQL picks a bite of what one person has: by record_owner out of the bin, by
// record_deleted in it.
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

// AuditLine is one line of Setup's audit trail.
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

// Audit is who changed what in Setup and when, newest first: limit lines (100 unless set
// lower) before the line with the id before, or the newest. For an Admin.
func (e *Engine) Audit(ctx context.Context, v *Viewer, before int64, limit int) ([]AuditLine, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	if before <= 0 {
		before = 1 << 62
	}
	lines := []AuditLine{}
	return lines, Each(ctx, e.db, `SELECT a.id, a.changed_at, a.user_id, u.name, a.through, a.area, a.operation, a.target, a.detail
		FROM setup_audit a LEFT JOIN _user u ON u.id = a.user_id WHERE a.id < ? ORDER BY a.id DESC LIMIT ?`, []any{before, limit}, func(rows *sql.Rows) error {
		var l AuditLine
		var detail string
		err := rows.Scan(&l.ID, &l.At, &l.By, &l.ByName, &l.Through, &l.Area, &l.Operation, &l.Target, &detail)
		l.Detail = json.RawMessage(detail)
		lines = append(lines, l)
		return err
	})
}
