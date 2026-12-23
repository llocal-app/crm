package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/llocal-app/crm/base/i18n"
)

// seenBy is the catalog as though what somebody doesn't see weren't in it. A flow that names such a thing is answered as one
// that names nothing: else what is said of it would tell its label, its place and its choices.
func (e *Engine) seenBy(ctx context.Context, q Queryer, v *Viewer) (*Catalog, error) {
	if v == nil {
		return nil, OnlyAdmin(v)
	} else if v.Admin {
		return e.Catalog(), nil
	}
	c, err := e.read(ctx, q)
	if err != nil {
		return nil, err
	}
	hidden := func(f *Field) bool { return e.Access.Field(v, f) == "hidden" }
	for _, o := range c.Objects {
		o.Fields = slices.DeleteFunc(o.Fields, hidden)
		maps.DeleteFunc(o.byName, func(_ string, f *Field) bool { return hidden(f) })
	}
	maps.DeleteFunc(c.FieldByID, func(_ int64, f *Field) bool { return hidden(f) })
	strange := func(s *Stage) bool { return s.Place != nil && !e.Access.Place(v, s.Place.ID) }
	for _, p := range c.Pipelines {
		p.Stages = slices.DeleteFunc(p.Stages, strange)
	}
	maps.DeleteFunc(c.StageByID, func(_ int64, s *Stage) bool { return strange(s) })
	c.by = v
	return c, nil
}

// sees says whether what an id is of is there for somebody, by the catalog as they see it.
func (e *Engine) sees(ctx context.Context, c *Catalog, v *Viewer, table string, id int64) (bool, error) {
	object := map[string]string{"_user": "user", "_group": "team"}[table]
	switch {
	case table == "webhook":
		return v.Admin, nil
	case table == "_object":
		return c.ByID[id] != nil && e.readable(c, v, c.ByID[id]), nil
	case table == "_field":
		return c.FieldByID[id] != nil, nil
	case table == "stage":
		return c.StageByID[id] != nil, nil
	case object == "":
		var kind int64
		if err := e.Reader(ctx).QueryRowContext(ctx, `SELECT object_id FROM record WHERE id = ?`, id).Scan(&kind); err != nil || c.ByID[kind] == nil {
			return false, Ignore(err, sql.ErrNoRows)
		}
		object = c.ByID[kind].Name
	}
	_, err := e.Get(ctx, v, object, id, []string{"id"})
	return err == nil, turnedDown(err)
}

// amiss is what is wrong with a flow for somebody, by the catalog as they see it: what they don't see isn't there, whether the
// flow has it by its name or by its number.
func (e *Engine) amiss(ctx context.Context, q Queryer, c *Catalog, v *Viewer, spec FlowSpec) ([]FieldError, error) {
	_, problems := e.Compile(ctx, q, c, spec)
	if v.Admin {
		return problems, nil
	}
	var err error
	look := func(at string, part any, top map[string]string) {
		held, _ := json.Marshal(part)
		e.renamed(string(held), func(table string, id any) any {
			// A call is an Admin's whole step, which letOut holds.
			if table == "webhook" || slices.ContainsFunc(problems, func(p FieldError) bool { return p.Field == at }) {
				return id
			}
			there, failed := e.sees(ctx, c, v, table, WholeNum(id))
			if err = CmpErr(err, failed); !there {
				problems = append(problems, Wrong(at, i18n.T("flow.not_there_now", "Something chosen here isn’t there. Choose again.")))
			}
			return id
		}, top)
	}
	look("trigger_detail", spec.Detail, e.flowTriggers[spec.Trigger].Names)
	look("match", Terms{Match: spec.Match}, nil)
	look("stop_match", Terms{StopAt: spec.StopAt}, nil)
	look("holds", Terms{Holds: spec.Holds}, map[string]string{"holds": "record"})
	look("run_by_teams", Terms{RunTeams: spec.RunTeams}, nil)
	n := -1
	eachStep(spec.Steps, func(s *Step) error {
		n++
		one := *s
		one.Steps, one.Ways = nil, slices.Clone(s.Ways)
		for i := range one.Ways {
			one.Ways[i].Steps = nil
		}
		look(fmt.Sprint("steps.", n), one, nil)
		return nil
	})
	return problems, err
}

func (e *Engine) amissTo(ctx context.Context, v *Viewer, spec FlowSpec) ([]FieldError, error) {
	c, err := e.seenBy(ctx, e.Reader(ctx), v)
	if err != nil {
		return nil, err
	}
	problems, err := e.amiss(ctx, e.Reader(ctx), c, v, spec)
	return c.saysGone(problems), err
}
