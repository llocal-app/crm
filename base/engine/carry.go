package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/llocal-app/crm/base/define"
)

var passes = []func(settled) []fact{objectFacts, fieldFacts, rollupFacts, choiceFacts, stepFacts, dependFacts, pipelineFacts, accessFacts}

func (e *Engine) carryRows(ctx context.Context, tx *sql.Tx, due []redefined) error {
	for _, r := range due {
		if err := retyped(r); err != nil {
			return err
		}
	}
	for _, facts := range passes {
		for _, r := range due {
			if err := carry(ctx, tx, facts(r.was), facts(r.now)); err != nil {
				return err
			}
		}
	}
	for _, r := range due {
		if err := carryDefaults(ctx, tx, r); err != nil {
			return err
		}
		if r.was.Name != "" && indexed(r.was) != indexed(r.now) {
			if err := e.Queue(ctx, tx, "reindex", fmt.Sprint(e.Catalog().ByName[r.now.Name].ID), e.Now()); err != nil {
				return err
			}
		}
	}
	return nil
}

func retyped(r redefined) error {
	for _, f := range r.now.Fields {
		for _, old := range r.was.Fields {
			if old.Name == f.Name && stored(old) != stored(f) {
				return fmt.Errorf("%s.%s is a %s and stays one: give the new field a name of its own", r.now.Name, f.Name, stored(old))
			}
		}
	}
	return nil
}

func stored(f define.Field) string {
	if f.Type == "decimal" {
		return fmt.Sprintf("decimal of %d places", (&Field{Scale: f.Is.Scale}).places())
	}
	return strings.TrimSpace(f.Type + " " + f.Is.Lookup)
}

func indexed(o settled) string {
	out := []string{fmt.Sprint(o.Words), o.Spans}
	for _, f := range o.Fields {
		if f.Is.Searchable {
			out = append(out, f.Name)
		}
	}
	return strings.Join(out, " ")
}

func objectFacts(o settled) []fact {
	if o.Name == "" {
		return nil
	}
	kind := "record"
	if o.Of != "" {
		kind = "detail"
	}
	return []fact{{table: "_object", key: columns{"name": is(o.Name)}, set: columns{"label": is(o.Label), "plural_label": is(o.Plural), "icon": plain(o.Icon), "default_access": is(o.Access)},
		first: columns{"table_name": is(o.Name), "kind": is(kind)}}}
}

func fieldFacts(o settled) (out []fact) {
	for _, f := range o.Fields {
		if f.Is.Rollup == nil {
			out = append(out, fieldFact(o, f))
		}
	}
	if parent := cmp.Or(o.Of, o.Under); parent != "" {
		out = append(out, fact{table: "_object", key: columns{"name": is(o.Name)}, set: columns{"parent_field_id": fieldID(o.Name, parent)}, amends: true})
	}
	return out
}

func rollupFacts(o settled) (out []fact) {
	for _, f := range o.Fields {
		if r := f.Is.Rollup; r != nil {
			one := fieldFact(o, f)
			one.set["rollup_filter"] = is(r.Filter)
			one.first["rollup_fn"], one.first["rollup_object_id"], one.first["rollup_lookup_id"] = is(r.Fn), objectID(r.Object), fieldID(r.Object, r.Lookup)
			if r.Field != "" {
				one.first["rollup_field_id"] = fieldID(r.Object, r.Field)
			}
			out = append(out, one)
		}
	}
	return out
}

func fieldFact(o settled, f define.Field) fact {
	set := columns{"label": is(f.Label), "help": plain(f.Is.Help), "alias": is(f.Is.Alias), "default_value": is(f.Is.Default), "is_required": is(f.Is.Required),
		"is_unique": is(f.Is.Unique), "is_indexed": is(f.Is.Indexed), "is_tracked": is(f.Is.Tracked), "is_searchable": is(f.Is.Searchable), "is_read_only": is(f.Is.ReadOnly)}
	first := columns{"type": is(f.Type), "is_name": is(f.Is.Name)}
	if f.Is.Length != 0 {
		set["length"] = is(f.Is.Length)
	}
	if f.Is.Scale != nil {
		set["scale"] = is(*f.Is.Scale)
	}
	if f.Is.Kind != "" {
		set["kind"] = is(f.Is.Kind)
	}
	if f.Type == "formula" {
		set["formula"], first["formula_type"] = is(f.Is.Formula), is(f.Is.Gives)
	} else {
		first["column_name"] = is(f.Name)
	}
	if f.Type == "lookup" {
		set["on_delete"], first["lookup_object_id"] = is(f.Is.OnDelete), objectID(f.Is.Lookup)
	}
	if f.Type == "multi_lookup" {
		first["lookup_object_id"] = objectID(f.Is.Lookup)
	}
	if f.Type == "auto_number" {
		set["format"], first["next_number"] = is(f.Is.Format), is(1)
	}
	return fact{table: "_field", key: columns{"object_id": objectID(o.Name), "name": is(f.Name)}, set: set, first: first}
}

func choiceFacts(o settled) (out []fact) {
	for _, f := range o.Fields {
		for i, v := range f.Values {
			out = append(out, fact{table: "_picklist_value", key: columns{"field_id": fieldID(o.Name, f.Name), "value": is(v.Value)},
				set: columns{"label": is(v.Label), "color": plain(v.Color), "meaning": is(v.Meaning), "position": is(i + 1)}})
		}
	}
	return out
}

func stepFacts(o settled) (out []fact) {
	for _, f := range o.Fields {
		for _, v := range f.Values {
			if v.Parent != "" {
				out = append(out, fact{table: "_picklist_value", key: columns{"field_id": fieldID(o.Name, f.Name), "value": is(v.Value)},
					set: columns{"parent_id": valueID(o.Name, f.Name, v.Parent)}, amends: true})
			}
		}
	}
	return out
}

func dependFacts(o settled) (out []fact) {
	for _, f := range o.Fields {
		if f.Is.Controlling == "" {
			continue
		}
		out = append(out, fact{table: "_field", key: columns{"object_id": objectID(o.Name), "name": is(f.Name)}, set: columns{"controlling_field_id": fieldID(o.Name, f.Is.Controlling)}, amends: true})
		for _, v := range f.Values {
			for _, when := range v.When {
				out = append(out, fact{table: "_picklist_dependency", key: columns{"value_id": valueID(o.Name, f.Name, v.Value), "controlling_value_id": valueID(o.Name, f.Is.Controlling, when)}})
			}
		}
	}
	return out
}

func pipelineFacts(o settled) (out []fact) {
	for i, p := range o.Pipelines {
		out = append(out, fact{table: "pipeline", key: columns{"object_id": objectID(o.Name), "name": is(p.Name)}, set: columns{"position": is(i + 1)}, first: columns{"is_default": is(i == 0)}})
		for j, st := range p.Steps {
			set := columns{"position": is(j + 1), "category": is(st.Category), "color": plain(st.Color), "guidance": plain(st.Guidance)}
			if st.Probability != 0 {
				set["probability"] = is(st.Probability)
			}
			if st.StallDays != 0 {
				set["stall_days"] = is(st.StallDays)
			}
			out = append(out, fact{table: "stage", key: columns{"pipeline_id": pipelineID(o.Name, p.Name), "name": is(st.Name)}, set: set})
			for _, need := range strings.Fields(st.Needs) {
				out = append(out, fact{table: "stage_field", key: columns{"stage_id": stageID(o.Name, p.Name, st.Name), "field_id": fieldID(o.Name, need)}})
			}
		}
	}
	return out
}

func accessFacts(o settled) (out []fact) {
	for role, may := range o.May {
		set, words := columns{}, strings.Fields(may)
		for _, act := range []string{"create", "read", "edit", "delete", "view_all", "modify_all"} {
			set["can_"+act] = is(slices.Contains(words, act))
		}
		out = append(out, fact{table: "object_access", key: columns{"role": is(role), "object_id": objectID(o.Name)}, set: set})
	}
	for group, at := range o.Tabs {
		out = append(out, fact{table: "_tab", key: columns{"app": is(group), "object_id": objectID(o.Name)}, set: columns{"position": is(at)}})
	}
	return out
}

func carryDefaults(ctx context.Context, tx *sql.Tx, r redefined) error {
	first := func(o settled, name string) string {
		for _, f := range o.Fields {
			for _, v := range f.Values {
				if f.Name == name && v.Default {
					return v.Value
				}
			}
		}
		return ""
	}
	for _, f := range r.now.Fields {
		was, now := first(r.was, f.Name), first(r.now, f.Name)
		if was == now {
			continue
		}
		id := fieldID(r.now.Name, f.Name)
		if _, err := tx.ExecContext(ctx, `UPDATE _picklist_value SET is_default = 0 WHERE field_id = `+id.sql+` AND value = ?`, append(id.args, was)...); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE _picklist_value SET is_default = 1 WHERE field_id = `+id.sql+` AND value = ?
			AND NOT EXISTS (SELECT 1 FROM _picklist_value d WHERE d.field_id = _picklist_value.field_id AND d.is_default = 1)`, append(id.args, now)...); err != nil {
			return err
		}
	}
	return nil
}

func same(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func (e *Engine) carrySections(ctx context.Context, tx *sql.Tx, o *Object, r redefined) error {
	here := make([]Section, len(o.Sections))
	placed, before := map[string]bool{}, map[string]bool{}
	for i, s := range o.Sections {
		here[i] = *s
		for _, name := range s.Fields {
			placed[name] = true
		}
	}
	if len(here) == 0 || same(here, r.was.Sections) {
		return placeSections(ctx, tx, o, r.now.Sections)
	}
	for _, f := range r.was.Fields {
		before[f.Name] = true
	}
	added := false
	for _, s := range r.now.Sections {
		at := max(0, slices.IndexFunc(here, func(x Section) bool { return x.Label == s.Label }))
		for _, name := range s.Fields {
			if !placed[name] && !before[name] {
				here[at].Fields, added = append(here[at].Fields, name), true
			}
		}
	}
	if !added {
		return nil
	}
	return placeSections(ctx, tx, o, here)
}

func (e *Engine) carryViews(ctx context.Context, tx *sql.Tx, c *Catalog, o *Object, r redefined) error {
	view := func(v define.View) View {
		out := View{Name: v.Name, Scope: v.Scope, Layout: v.Layout, Board: v.Board, Group: v.Group, Filters: []Filter{}, Columns: strings.Fields(v.Columns), Sort: strings.Fields(v.Sort)}
		for _, f := range v.Filters {
			out.Filters = append(out.Filters, Filter{Field: f.Field, Op: f.Op, Value: f.Value})
		}
		return out
	}
	named := func(views []define.View, name string) (define.View, bool) {
		at := slices.IndexFunc(views, func(v define.View) bool { return v.Name == name })
		if at < 0 {
			return define.View{}, false
		}
		return views[at], true
	}
	here := func(name string) (View, bool) {
		for _, v := range o.Views {
			if v.Name == name && v.kept.owner == 0 {
				bare := *v
				bare.ID, bare.Standard, bare.kept = 0, false, keptThing{}
				return bare, true
			}
		}
		return View{}, false
	}
	for i, now := range r.now.Views {
		was, had := named(r.was.Views, now.Name)
		kept, found := here(now.Name)
		if !had && found || had && (!found || !same(kept, view(was)) || same(was, now)) {
			continue
		}
		row, err := c.viewRow(o, view(now))
		if refused := (*Error)(nil); errors.As(err, &refused) {
			log.Printf("the view “%s” of %s is left out: %v", now.Name, strings.ToLower(o.Plural), refused)
			continue
		} else if err != nil {
			return err
		}
		switch {
		case !had:
			if _, err := tx.ExecContext(ctx, `INSERT INTO _list_view (object_id, name, scope, filters, columns, sort, layout, board_field_id, group_field_id, position, is_standard, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?12, ?12)`, append(append([]any{o.ID}, row...), i+1, i < r.now.Standard, e.Stamp())...); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO share (kind, thing, audience) SELECT 'view', id, 'everyone' FROM _list_view WHERE id = last_insert_rowid() AND is_standard = 0`); err != nil {
				return err
			}
		default:
			if _, err := tx.ExecContext(ctx, `UPDATE _list_view SET name = ?, scope = ?, filters = ?, columns = ?, sort = ?, layout = ?, board_field_id = ?, group_field_id = ?, updated_at = ?
				WHERE object_id = ? AND user_id IS NULL AND name = ?1`, append(row, e.Stamp(), o.ID)...); err != nil {
				return err
			}
		}
	}
	for _, was := range r.was.Views {
		kept, found := here(was.Name)
		if _, stays := named(r.now.Views, was.Name); !stays && found && same(kept, view(was)) {
			if _, err := tx.ExecContext(ctx, `DELETE FROM _list_view WHERE object_id = ? AND user_id IS NULL AND name = ?`, o.ID, was.Name); err != nil {
				return err
			}
		}
	}
	return nil
}
