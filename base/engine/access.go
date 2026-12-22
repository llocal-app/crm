package engine

import (
	"context"
	"slices"
)

// Rights are what a role may do with an object's records: object_access, one row.
type Rights struct {
	Create    bool `json:"create"`
	Read      bool `json:"read"`
	Edit      bool `json:"edit"`
	Delete    bool `json:"delete"`
	ViewAll   bool `json:"view_all"`
	ModifyAll bool `json:"modify_all"`
}

// rights are what a person holding these roles may do with the object's records: what any of
// them may.
func (o *Object) rights(roles []string) Rights {
	var r Rights
	for _, role := range roles {
		x := o.access[role]
		r = Rights{r.Create || x.Create, r.Read || x.Read, r.Edit || x.Edit, r.Delete || x.Delete, r.ViewAll || x.ViewAll, r.ModifyAll || x.ModifyAll}
	}
	return r
}

var rank = map[string]int{"": 0, "read_only": 1, "hidden": 2}

// held is a field to someone holding these roles, counting only those of them that may read
// its object: hidden only if hidden for each, read-only unless one of them may change it and
// has it neither hidden nor read-only; and hidden as well where it
// is worked out from a field hidden from them. Where none of them may read its object (a
// formula's way through a lookup) every role they hold counts.
func (f *Field) held(roles []string) string {
	if reading := slices.DeleteFunc(slices.Clone(roles), func(role string) bool { return f.readers != nil && !f.readers[role] }); len(reading) > 0 {
		roles = reading
	}
	least := "hidden"
	for _, role := range roles {
		held := f.roles[role]
		if held == "" && f.editors != nil && !f.editors[role] {
			held = "read_only" // the role may not change the object's records at all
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

// root is the record object whose records a detail object's belong to.
func root(o *Object) *Object {
	for o.Kind == "detail" && o.parent != nil {
		o = o.parent.Target
	}
	return o
}

// rules are the CRM's access: object_access, each object's default_access, who has a record
// and the teams, and field_access, all read with the catalog. An Admin may do everything;
// nobody (a nil viewer) may do nothing.
type Rules struct{}

func (Rules) Reach(v *Viewer, o *Object, change bool) Reach {
	o = root(o)
	if v == nil {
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
	// Private, and what a parent's blank lookup leaves to it: the person's own records, those
	// of the teams they are in, and for a Manager those of everyone who shares one.
	return Reach{Users: append([]int64{v.ID}, v.Mates...), Teams: v.Teams}
}

func (r Rules) May(v *Viewer, o *Object, act string) bool {
	switch {
	case v == nil:
		return false
	case v.Admin:
		return true
	case o.Kind == "detail":
		// What belongs to a record is made and removed by whoever may change that record.
		return !r.Reach(v, o, true).None()
	}
	may := o.rights(v.Roles)
	return act == "create" && may.Create || act == "delete" && may.Delete
}

func (Rules) Field(v *Viewer, f *Field) string {
	switch {
	case v == nil:
		return "hidden"
	case v.Admin:
		return ""
	}
	return f.held(v.Roles)
}

// loadAccess reads object_access, field_access and team_object into the catalog, and works
// out what each formula and roll-up reads, so that hiding a field hides what is worked out
// from it, and keeps both out of search.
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
	// Who may read each field's object: the objects of a shared table, or what a detail
	// belongs to. A field of the registry's is on every object, so every role counts for it.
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

// called is what a record is called, to a viewer: nothing where its object's name field is
// hidden from them.
func (e *Engine) Called(v *Viewer, o *Object, name string) string {
	if o.name != nil && e.Access.Field(v, o.name) == "hidden" {
		return ""
	}
	return name
}
