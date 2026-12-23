package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/llocal-app/crm/base/define"
)

func (e *Engine) Define(app define.App) {
	e.roles = append(e.roles, app.Roles...)
	e.tabs = append(e.tabs, app.Tabs...)
	e.objects = append(e.objects, app.Objects...)
	maps.Copy(e.stageKinds, app.Stages)
}

func (e *Engine) ask() {
	for _, o := range e.objects {
		t := e.traits[o.Name]
		t.History, t.Words = t.History || o.History, t.Words || o.Words
		t.Title, t.AnyTeam = cmp.Or(t.Title, o.Title), t.AnyTeam || o.AnyTeam
		t.Spans, t.Near = append(strings.Fields(o.Spans), t.Spans...), append(strings.Fields(o.Near), t.Near...)
		t.Counts, t.Always = append(strings.Fields(o.Counts), t.Counts...), append(strings.Fields(o.Always), t.Always...)
		t.Aside = append(strings.Fields(o.Aside), t.Aside...)
		e.traits[o.Name] = t
	}
}

type settled struct {
	define.Object
	Sections []Section
	Tabs     map[string]int
	Standard int
}

func (e *Engine) settle(o define.Object) settled {
	o.Plural = cmp.Or(o.Plural, o.Label+"s")
	switch {
	case o.Of != "":
		o.Access = ""
	case o.Under != "":
		o.Access = "parent"
	default:
		o.Access = cmp.Or(o.Access, "edit")
	}
	s := settled{Object: o, Tabs: map[string]int{}}
	named := slices.IndexFunc(o.Fields, func(f define.Field) bool { return f.Is.Name })
	if named < 0 {
		named = slices.IndexFunc(o.Fields, func(f define.Field) bool { return f.Name == "name" })
	}
	s.Fields = nil
	if named < 0 && o.Of == "" {
		o.Fields, named = append([]define.Field{define.Text("name", o.Label+" Name")}, o.Fields...), 0
	}
	var shown []string
	for i, f := range o.Fields {
		if f.Type == "section" {
			s.Sections = append(s.Sections, Section{Label: f.Label, Fields: []string{}})
			continue
		}
		if i == named {
			f.Is.Name, f.Is.Required = true, f.Type != "auto_number"
		}
		s.Fields = append(s.Fields, f)
		if f.Is.Unplaced {
			continue
		}
		if len(s.Sections) == 0 {
			s.Sections = []Section{{Label: "Details", Fields: []string{}}}
		}
		in := &s.Sections[len(s.Sections)-1]
		in.Fields = append(in.Fields, f.Name)
		if len(shown) < 6 && !strings.HasSuffix(f.Type, "_text") {
			shown = append(shown, f.Name)
		}
	}
	standard := []define.View{{Name: "All", Scope: "all"}, {Name: "Mine", Scope: "mine"}, {Name: "Recently viewed", Scope: "recent"}}
	if o.Of == "" {
		shown = append(shown, "owner_id")
		s.Sections[0].Fields = slices.Insert(s.Sections[0].Fields, min(1, len(s.Sections[0].Fields)), "owner_id")
	} else {
		standard = slices.Delete(standard, 1, 2)
	}
	s.Columns = cmp.Or(o.Columns, strings.Join(shown, " "))
	s.Views, s.Standard = slices.Concat(standard, o.Views), len(standard)
	for i := range s.Views {
		v := &s.Views[i]
		v.Scope, v.Columns = cmp.Or(v.Scope, "all"), cmp.Or(v.Columns, s.Columns)
		if v.Layout == "" && v.Board != "" {
			v.Layout = "board"
		}
		v.Layout = cmp.Or(v.Layout, "table")
	}
	s.May = map[string]string{}
	for _, role := range e.roles {
		if o.Of == "" {
			s.May[role.Name] = role.May
		}
	}
	maps.Copy(s.May, o.May)
	for _, tabs := range e.tabs {
		if at := slices.Index(strings.Fields(tabs.Objects), o.Name); at >= 0 {
			s.Tabs[tabs.Group] = at + 1
		}
	}
	return s
}

func (e *Engine) unclaimed(ctx context.Context, name string) error {
	var taken bool
	if err := e.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM sqlite_schema WHERE name = ?)`, name).Scan(&taken); err != nil || !taken {
		return err
	}
	return fmt.Errorf("%s is a table every app shares: give the object another name", name)
}

type redefined struct {
	was, now settled
	raw      string
}

func (e *Engine) carryIn(ctx context.Context) error {
	var due []redefined
	for _, o := range e.objects {
		r := redefined{now: e.settle(o)}
		raw, err := json.Marshal(r.now)
		if err != nil {
			return err
		}
		r.raw = string(raw)
		if here := e.Catalog().ByName[o.Name]; here != nil && here.defined != "" {
			if here.defined == r.raw {
				continue
			}
			if err := json.Unmarshal([]byte(here.defined), &r.was); err != nil {
				return err
			}
		} else if here == nil {
			if err := e.unclaimed(ctx, o.Name); err != nil {
				return err
			}
		}
		due = append(due, r)
	}
	if len(due) == 0 {
		return nil
	}
	if err := e.inTx(ctx, func(tx *sql.Tx) error { return e.carryRows(ctx, tx, due) }); err != nil {
		return err
	}
	if _, err := e.Reconcile(ctx); err != nil {
		return err
	}
	return e.inTx(ctx, func(tx *sql.Tx) error {
		c := e.Catalog()
		for _, r := range due {
			o := c.ByName[r.now.Name]
			for _, f := range o.Fields {
				if f.Broken != "" {
					return fmt.Errorf("%s.%s: %s", o.Name, f.Name, f.Broken)
				}
			}
			if err := e.carrySections(ctx, tx, o, r); err != nil {
				return fmt.Errorf("%s: %w", o.Name, err)
			}
			if err := e.carryViews(ctx, tx, c, o, r); err != nil {
				return fmt.Errorf("%s: %w", o.Name, err)
			}
			if _, err := tx.ExecContext(ctx, `UPDATE _object SET defined = ? WHERE id = ?`, r.raw, o.ID); err != nil {
				return err
			}
		}
		return nil
	})
}

func (e *Engine) inTx(ctx context.Context, do func(*sql.Tx) error) error {
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := do(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return e.Load(ctx)
}
