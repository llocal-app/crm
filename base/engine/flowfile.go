package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"unicode"

	"github.com/llocal-app/crm/base/i18n"
)

// FlowFile is one flow on its own, to be brought in elsewhere: whom and what it names is there by name, never by number.
type FlowFile struct {
	App     string          `json:"app"`
	Name    string          `json:"name"`
	Object  string          `json:"object,omitempty"`
	Labels  []string        `json:"labels,omitempty"`
	Trigger string          `json:"trigger"`
	Detail  json.RawMessage `json:"trigger_detail,omitempty"`
	If      string          `json:"criteria,omitempty"`
	Runs    string          `json:"runs,omitempty"`
	Stop    string          `json:"stop_when,omitempty"`
	RunBy   json.RawMessage `json:"run_by,omitempty"`
	Terms   json.RawMessage `json:"terms,omitempty"`
	Steps   json.RawMessage `json:"steps"`
}

func (f *FlowFile) named(e *Engine, name Naming) {
	row := map[string]any{"trigger_kind": f.Trigger, "trigger_detail": string(f.Detail), "steps": string(f.Steps), "terms": string(f.Terms)}
	e.Catalog().setupTable("flow_version").IDs(e, row, name)
	for col, into := range map[string]*json.RawMessage{"trigger_detail": &f.Detail, "steps": &f.Steps, "terms": &f.Terms} {
		*into = json.RawMessage(Str(row[col]))
	}
}

// FlowOut gives a flow's newest version as a file. What whoever asks can't see is left out of it.
func (e *Engine) FlowOut(ctx context.Context, v *Viewer, id int64) (*FlowFile, error) {
	if _, err := e.flowKept(ctx, e.db, v, id); err != nil {
		return nil, err
	}
	of, err := e.Flow(ctx, v, id)
	if err != nil {
		return nil, err
	}
	c, err := e.seenBy(ctx, e.db, v)
	if err != nil {
		return nil, err
	}
	newest := of.Versions[0]
	row := newest.row()
	f := &FlowFile{App: e.App, Name: of.Name, Object: of.Object, Labels: of.Labels, Trigger: newest.Trigger, If: newest.Criteria, Runs: newest.Runs, Stop: newest.Stop,
		Detail: json.RawMessage(Str(row[1])), Steps: json.RawMessage(Str(row[3])), RunBy: json.RawMessage(Str(row[6])), Terms: json.RawMessage(Str(row[7]))}
	var failed error
	f.named(e, func(table string, id any) any {
		n := WholeNum(id)
		if there, err := e.sees(ctx, c, v, table, n); !there {
			failed = CmpErr(failed, err)
			return nil
		}
		if table == "webhook" {
			var name string
			if e.db.QueryRowContext(ctx, `SELECT name FROM webhook WHERE id = ? AND is_active = 1`, n).Scan(&name) != nil {
				return nil
			}
			return map[string]any{"address": name}
		}
		to, err := e.portable(ctx, c, table, n)
		ref, _ := to.(map[string]any)
		if object, _, is := strings.Cut(Str(ref["record"]), ":"); is {
			one, refused := e.Get(ctx, v, object, n, []string{"name"})
			if err, to = turnedDown(refused), nil; one != nil {
				to = map[string]any{"record": object, "name": one["name"]}
			}
		} else if ref["row"] != nil {
			to = nil
		}
		failed = CmpErr(failed, err)
		return to
	})
	return f, failed
}

// FlowIn makes a flow of a file, switched off. What it names that isn't here is left out, and what is then wrong with it is
// said on its page: it goes on once that is put right, by whoever may switch on a flow that does what it does.
func (e *Engine) FlowIn(ctx context.Context, v *Viewer, f FlowFile, within []int64) (int64, error) {
	if f.App != e.App {
		return 0, Refusing(400, i18n.T("flow.file_other", "This file is no flow’s. Pick one that was exported from a flow’s page."))
	}
	c, failed := e.seenBy(ctx, e.db, v)
	f.named(e, func(table string, id any) any {
		ref, is := id.(map[string]any)
		if !is || failed != nil {
			return nil
		}
		to, err := e.flowNames(ctx, c, v, ref)
		if err == nil && to != nil {
			var there bool
			if there, err = e.sees(ctx, c, v, table, Num(to)); !there {
				to = nil
			}
		}
		failed = err
		return to
	})
	if failed != nil {
		return 0, failed
	}
	spec := FlowSpec{Name: e.freeName(ctx, strings.TrimSpace(f.Name), within), Object: f.Object, Trigger: f.Trigger, Criteria: f.If, Runs: f.Runs, Stop: f.Stop, Within: within, brought: true}
	or := func(raw json.RawMessage, blank string) string {
		if len(raw) == 0 {
			return blank
		}
		return string(raw)
	}
	if err := spec.read(or(f.Detail, "{}"), or(f.Steps, "[]"), or(f.RunBy, "[]"), or(f.Terms, "{}")); err != nil {
		return 0, Refusing(400, i18n.T("flow.file_read", "This file can’t be read as a flow."))
	}
	var id int64
	return id, e.Write(ctx, v, func(w *Work) (err error) {
		w.Join()
		if id, err = e.SaveFlow(w.Ctx, v, spec); err != nil || len(f.Labels) == 0 {
			return err
		}
		return e.LabelFlow(w.Ctx, v, id, f.Labels)
	})
}

// flowNames is the id here of what a file names, if whoever brings it in sees one thing of that name and no more.
func (e *Engine) flowNames(ctx context.Context, c *Catalog, v *Viewer, ref map[string]any) (any, error) {
	first := func(query, name string) (any, error) {
		var id int64
		err := e.db.QueryRowContext(ctx, query, name).Scan(&id)
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return id, err
	}
	switch {
	case ref["user"] != nil:
		return first(`SELECT id FROM _user WHERE lower(email) = lower(?) AND gone_at IS NULL`, Str(ref["user"]))
	case ref["team"] != nil:
		return first(`SELECT id FROM _group WHERE name = ? COLLATE NOCASE AND gone_at IS NULL`, Str(ref["team"]))
	case ref["address"] != nil && v.Admin:
		return first(`SELECT id FROM webhook WHERE name = ? COLLATE NOCASE AND kind = 'call' AND is_active = 1`, Str(ref["address"]))
	case ref["stage"] != nil:
		object, name, _ := strings.Cut(Str(ref["stage"]), "/")
		if st := c.stageNamed(object, name); st != nil {
			return st.ID, nil
		}
	case ref["object"] != nil:
		if o := c.ByName[Str(ref["object"])]; o != nil {
			return o.ID, nil
		}
	case ref["field"] != nil:
		object, field, _ := strings.Cut(Str(ref["field"]), ".")
		if o := c.ByName[object]; o != nil && o.byName[field] != nil {
			return o.byName[field].ID, nil
		}
	case ref["record"] != nil:
		if o := c.ByName[Str(ref["record"])]; o == nil || !o.Stored() {
			return nil, nil
		}
		page, err := e.List(ctx, v, Query{Object: Str(ref["record"]), Fields: []string{"id"}, Filters: []Filter{{Field: "name", Op: "=", Value: Str(ref["name"])}}, Limit: 2})
		if err != nil {
			return nil, turnedDown(err)
		}
		if len(page.Records) == 1 {
			return Num(page.Records[0]["id"]), nil
		}
	}
	return nil, nil
}

const (
	labelsMost  = 10
	labelLetter = 40
)

// LabelFlow gives a flow the labels it is found by. They are no part of what it does, so no version of it is made.
func (e *Engine) LabelFlow(ctx context.Context, v *Viewer, id int64, labels []string) error {
	kept := []string{}
	for _, l := range labels {
		l = strings.Join(strings.Fields(l), " ")
		if l == "" || len([]rune(l)) > labelLetter || strings.ContainsFunc(l, unicode.IsControl) {
			return RefusingOn("labels", i18n.T("flow.label", "A label is up to {n} characters.", "n", labelLetter))
		}
		if !slices.ContainsFunc(kept, func(x string) bool { return strings.EqualFold(x, l) }) {
			kept = append(kept, l)
		}
	}
	if len(kept) > labelsMost {
		return RefusingOn("labels", i18n.T("flow.labels_most", "A flow has {n} labels at most.", "n", labelsMost))
	}
	said, _ := json.Marshal(kept)
	return e.Write(ctx, v, func(w *Work) error {
		if _, err := e.flowKept(w.Ctx, w.Tx, v, id); err != nil {
			return err
		}
		var name string
		if err := w.Tx.QueryRowContext(w.Ctx, `UPDATE flow SET labels = ? WHERE id = ? RETURNING name`, string(said), id).Scan(&name); err != nil {
			return err
		}
		return w.Audit("flow", "changed", name, map[string]any{"id": id, "labels": strings.Join(kept, ", ")})
	})
}

// brings says whether what is wrong with a flow brought in is for its page to say: any other is no flow at all.
func brings(problems []FieldError) bool {
	return !slices.ContainsFunc(problems, func(p FieldError) bool {
		return slices.Contains([]string{"name", "trigger", "object", "steps", "roles"}, p.Field)
	})
}
