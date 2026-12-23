package engine

import (
	"context"
	"slices"
	"strings"
)

type Rights struct {
	Create    bool `json:"create"`
	Read      bool `json:"read"`
	Edit      bool `json:"edit"`
	Delete    bool `json:"delete"`
	ViewAll   bool `json:"view_all"`
	ModifyAll bool `json:"modify_all"`
}

func (o *Object) rights(roles []string) Rights {
	var r Rights
	for _, role := range roles {
		x := o.access[role]
		r = Rights{r.Create || x.Create, r.Read || x.Read, r.Edit || x.Edit, r.Delete || x.Delete, r.ViewAll || x.ViewAll, r.ModifyAll || x.ModifyAll}
	}
	return r
}

// RightsBy names what else decides what somebody may do, in SQL that answers one value which changes with it.
func (e *Engine) RightsBy(sql string) { e.rights = append(e.rights, sql) }

// Rights is one line that changes with what anybody here may do.
func (e *Engine) Rights(ctx context.Context) (at string, err error) {
	parts := append([]string{`SELECT json_group_array(id || iif(is_owner, ' owner', '')) FROM _user WHERE gone_at IS NULL`, `SELECT json_group_array(user_id || ' ' || role) FROM _user_role`,
		`SELECT json_group_array(user_id || ' ' || group_id) FROM _user_group`}, e.rights...)
	return at, e.db.QueryRowContext(ctx, `SELECT json_array((`+strings.Join(parts, `), (`)+`))`).Scan(&at)
}

var rank = map[string]int{"": 0, "read_only": 1, "hidden": 2}

func (f *Field) held(roles []string) string {
	if reading := slices.DeleteFunc(slices.Clone(roles), func(role string) bool { return f.readers != nil && !f.readers[role] }); len(reading) > 0 {
		roles = reading
	}
	least := "hidden"
	for _, role := range roles {
		held := f.roles[role]
		if held == "" && f.editors != nil && !f.editors[role] {
			held = "read_only"
		}
		if rank[held] < rank[least] {
			least = held
		}
	}
	if least != "hidden" {
		for _, x := range f.reads {
			if x.held(roles) == "hidden" {
				return "hidden"
			}
		}
	}
	return least
}

func root(o *Object) *Object {
	for o.Kind == "detail" && o.parent != nil {
		o = o.parent.Target
	}
	return o
}

type Rules struct{}

func (r Rules) Reach(v *Viewer, o *Object, change bool) Reach {
	o = root(o)
	if v == nil {
		return Reach{}
	}
	if v.Both != nil {
		one, other := r.Reach(v.Both[0], o, change), r.Reach(v.Both[1], o, change)
		if one.All {
			return other
		} else if other.All {
			return one
		}
		return Reach{}
	}
	if v.Admin {
		return Reach{All: true}
	}
	may := o.rights(v.Roles)
	switch {
	case !may.Read || change && !may.Edit:
		return Reach{}
	case change && may.ModifyAll, !change && may.ViewAll, o.DefaultAccess == "edit", o.DefaultAccess == "read" && !change:
		return Reach{All: true}
	}
	return Reach{Users: append([]int64{v.ID}, v.Mates...), Teams: v.Teams}
}

func (r Rules) May(v *Viewer, o *Object, act string) bool {
	switch {
	case v == nil:
		return false
	case v.Both != nil:
		return r.May(v.Both[0], o, act) && r.May(v.Both[1], o, act)
	case v.Admin:
		return true
	case o.Kind == "detail":
		return !r.Reach(v, o, true).None()
	}
	may := o.rights(v.Roles)
	return act == "create" && may.Create || act == "delete" && may.Delete
}

func (r Rules) Place(*Viewer, int64) bool { return true }

func (r Rules) Field(v *Viewer, f *Field) string {
	switch {
	case v == nil:
		return "hidden"
	case v.Both != nil:
		return slices.MaxFunc([]string{r.Field(v.Both[0], f), r.Field(v.Both[1], f)}, func(a, b string) int { return rank[a] - rank[b] })
	case v.Admin:
		return ""
	}
	return f.held(v.Roles)
}

func (c *Catalog) loadAccess(ctx context.Context, db Queryer) error {
	rows, err := Table(ctx, db, `SELECT * FROM object_access ORDER BY role`)
	if err != nil {
		return err
	}
	for _, r := range rows {
		o, role := c.ByID[Num(r["object_id"])], Str(r["role"])
		if o.access == nil {
			o.access = map[string]Rights{}
		}
		o.access[role] = Rights{Num(r["can_create"]) == 1, Num(r["can_read"]) == 1, Num(r["can_edit"]) == 1, Num(r["can_delete"]) == 1,
			Num(r["can_view_all"]) == 1, Num(r["can_modify_all"]) == 1}
		if !slices.Contains(c.roles, role) {
			c.roles = append(c.roles, role)
		}
	}
	if rows, err = Table(ctx, db, `SELECT * FROM field_access`); err != nil {
		return err
	}
	for _, r := range rows {
		f := c.FieldByID[Num(r["field_id"])]
		if f.roles == nil {
			f.roles = map[string]string{}
		}
		f.roles[Str(r["role"])] = Str(r["access"])
	}
	if rows, err = Table(ctx, db, `SELECT * FROM team_object ORDER BY team_id`); err != nil {
		return err
	}
	for _, r := range rows {
		o := c.ByID[Num(r["object_id"])]
		o.Teams = append(o.Teams, Num(r["team_id"]))
	}
	for _, f := range c.FieldByID {
		if f.Object.Name == "record" {
			continue
		}
		f.readers, f.editors = map[string]bool{}, map[string]bool{}
		for _, o := range c.family(f.Object) {
			for role, r := range root(o).access {
				f.readers[role], f.editors[role] = f.readers[role] || r.Read, f.editors[role] || r.Edit
			}
		}
	}
	reads := func(f *Field, formula *Formula) {
		for _, n := range formula.Names() {
			if o := c.ByName[n.Object]; o != nil && o.byName[n.Field] != nil {
				f.reads = append(f.reads, o.byName[n.Field])
			}
		}
	}
	for _, f := range c.FieldByID {
		if f.parsed != nil {
			reads(f, f.parsed)
		}
		if f.Rollup != nil && f.Rollup.lookup != nil {
			f.reads = append(f.reads, f.Rollup.lookup)
			if f.Rollup.field != nil {
				f.reads = append(f.reads, f.Rollup.field)
			}
			if f.filter != nil {
				reads(f, f.filter)
			}
		}
	}
	for _, f := range c.FieldByID {
		f.unsearched = slices.ContainsFunc(c.roles, func(role string) bool { return f.held([]string{role}) == "hidden" })
	}
	return nil
}

func (e *Engine) Called(v *Viewer, o *Object, name string) string {
	if o.name != nil && e.Access.Field(v, o.name) == "hidden" {
		return ""
	}
	return name
}
