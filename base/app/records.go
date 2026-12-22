package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

// Every endpoint of the app is registered here, under /api/. None is written for one
// object: each works on whatever the catalog describes, so a custom object has every one of
// them the moment it is made. A refusal is 400, 403, 404 or 409 with a sentence a person can
// act on, one to a line, and X-Fields names the field each line is about (empty for one
// about the whole record). What a write changed reaches open pages through live.

func (a *App) recordRoutes(on shared) {
	on.Get("/api/describe", a.As(a.describe))
	on.Get("/api/search", a.As(a.search))
	on.Get("/api/records/{object}", a.As(a.list))
	on.Post("/api/records/{object}", a.As(a.create))
	on.Post("/api/records/{object}/bulk", a.As(a.bulk))
	on.Get("/api/records/{object}/{id}", a.As(a.get))
	on.Patch("/api/records/{object}/{id}", a.As(a.change))
	on.Delete("/api/records/{object}/{id}", a.As(a.remove))
	on.Get("/api/records/{object}/{id}/related", a.As(a.related))
	on.Get("/api/records/{object}/{id}/history", a.As(a.history))
	on.Post("/api/records/{object}/{id}/view", a.As(a.viewed))
	on.Post("/api/records/{object}/{id}/merge", a.As(a.merge))
	on.Get("/api/bin", a.As(a.bin))
	on.Post("/api/bin/{id}/restore", a.As(a.restore))
	on.Post("/api/views/{object}", a.As(a.saveView))
	on.Delete("/api/views/{id}", a.As(a.deleteView))
	a.recordTools(on)
}

// asked reads a list's query string: view (a saved view's id, whose filters, columns, sort
// and scope it starts from), fields, sort and scope, filter (a JSON list of {field, op,
// value}, or one "field op value" each), q (words), tag, after and limit.
func (a *App) Asked(v *engine.Viewer, r *http.Request) (engine.Query, error) {
	in := r.URL.Query()
	q := engine.Query{Object: r.PathValue("object"), Words: in.Get("q"), After: in.Get("after"), Tag: in.Get("tag")}
	o, err := a.E.Catalog().Object(q.Object)
	if err != nil {
		return q, err
	}
	if in.Has("view") {
		for _, view := range a.E.For(v).Objects {
			for _, saved := range view.Views {
				if view.Name == o.Name && strconv.FormatInt(saved.ID, 10) == in.Get("view") {
					q.Fields, q.Filters, q.Sort, q.Scope = saved.Columns, append(q.Filters, saved.Filters...), saved.Sort, saved.Scope
				}
			}
		}
	}
	for _, f := range in["filter"] {
		var filters []engine.Filter
		if strings.HasPrefix(strings.TrimSpace(f), "[") {
			dec := json.NewDecoder(strings.NewReader(f))
			dec.UseNumber()
			if dec.Decode(&filters) != nil {
				return q, engine.Refusing(400, i18n.T("filter.json", "A filter is JSON like {json}, or text like {text}.", "json", `[{"field": "amount", "op": ">", "value": 100000}]`, "text", `"amount > 100000"`))
			}
		} else if part := strings.SplitN(strings.TrimSpace(f), " ", 3); len(part) >= 2 {
			filter := engine.Filter{Field: part[0], Op: part[1]}
			if len(part) == 3 && filter.Op == "in" {
				var any []any
				for _, one := range strings.Split(part[2], ",") {
					any = append(any, strings.TrimSpace(one))
				}
				filter.Value = any
			} else if len(part) == 3 {
				filter.Value = part[2]
			}
			filters = []engine.Filter{filter}
		} else {
			return q, engine.Refusing(400, i18n.T("filter.text", "A filter is a field, a way to compare and a value, like \"amount > 100000\" or \"created_at = this_month\"."))
		}
		q.Filters = append(q.Filters, filters...)
	}
	if in.Has("fields") {
		q.Fields = List(in.Get("fields"))
	}
	if in.Has("sort") {
		q.Sort = List(in.Get("sort"))
	}
	if in.Has("scope") {
		q.Scope = in.Get("scope")
	}
	q.Limit, _ = strconv.Atoi(in.Get("limit"))
	return q, nil
}

// list answers a page of records; with totals (a list of fields to sum, or nothing) how
// many there are and their sums instead; with group, that for each value of a field with
// the first records of each: a board.
func (a *App) list(v *engine.Viewer, r *http.Request) (any, error) {
	q, err := a.Asked(v, r)
	if err != nil {
		return nil, err
	}
	in := r.URL.Query()
	switch {
	case in.Has("group"):
		each, _ := strconv.Atoi(in.Get("each"))
		return a.E.Board(r.Context(), v, q, List(in.Get("totals")), in.Get("group"), each)
	case in.Has("totals"):
		return a.E.Totals(r.Context(), v, q, List(in.Get("totals")), "")
	}
	return a.E.List(r.Context(), v, q)
}

func (a *App) get(v *engine.Viewer, r *http.Request) (any, error) {
	return a.E.Get(r.Context(), v, r.PathValue("object"), ID(r), List(r.URL.Query().Get("fields")))
}

type write struct {
	Values map[string]any `json:"values"`
	Was    map[string]any `json:"was"`
	IDs    []int64        `json:"ids"`
	Delete bool           `json:"delete"`
	From   int64          `json:"from"`
}

func (a *App) create(v *engine.Viewer, r *http.Request) (any, error) {
	var in write
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	made, err := a.E.Create(r.Context(), v, r.PathValue("object"), in.Values)
	if err != nil {
		return nil, err
	}
	return a.E.Get(r.Context(), v, r.PathValue("object"), made, nil)
}

func (a *App) change(v *engine.Viewer, r *http.Request) (any, error) {
	var in write
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	ctx, held := engine.Holding(r.Context())
	if err := a.E.Update(ctx, v, r.PathValue("object"), ID(r), in.Values, in.Was); err != nil {
		return nil, err
	}
	record, err := a.E.Get(r.Context(), v, r.PathValue("object"), ID(r), nil)
	var gone *engine.Error
	if errors.As(err, &gone) && gone.Status == http.StatusNotFound {
		// The change took it out of the person's sight (handed to someone they cannot read for): it was made all the same.
		return map[string]any{"id": ID(r), "out_of_sight": true}, nil
	}
	if err == nil && len(*held) > 0 {
		// An Ask holds the change: the record is as it was, and "held" says whom it waits for.
		record["held"] = (*held)[0]
	}
	return record, err
}

func (a *App) remove(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.E.Delete(r.Context(), v, r.PathValue("object"), ID(r))
}

func (a *App) bulk(v *engine.Viewer, r *http.Request) (any, error) {
	var in write
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	ctx, held := engine.Holding(r.Context())
	if err := a.E.Bulk(ctx, v, r.PathValue("object"), in.IDs, in.Values, in.Delete); err != nil || len(*held) == 0 {
		return nil, err
	}
	return map[string]any{"held": *held}, nil
}

func (a *App) related(v *engine.Viewer, r *http.Request) (any, error) {
	return a.E.Related(r.Context(), v, r.PathValue("object"), ID(r), 5)
}

func (a *App) history(v *engine.Viewer, r *http.Request) (any, error) {
	return a.E.History(r.Context(), v, r.PathValue("object"), ID(r))
}

func (a *App) viewed(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.E.Viewed(r.Context(), v, r.PathValue("object"), ID(r))
}

func (a *App) merge(v *engine.Viewer, r *http.Request) (any, error) {
	var in write
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	if err := a.E.Merge(r.Context(), v, r.PathValue("object"), ID(r), in.From, in.Values); err != nil {
		return nil, err
	}
	return a.E.Get(r.Context(), v, r.PathValue("object"), ID(r), nil)
}

func (a *App) bin(v *engine.Viewer, r *http.Request) (any, error) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	return a.E.Binned(r.Context(), v, limit)
}

func (a *App) restore(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.E.Restore(r.Context(), v, ID(r))
}

func (a *App) saveView(v *engine.Viewer, r *http.Request) (any, error) {
	var view engine.View
	if err := Sent(r, &view); err != nil {
		return nil, err
	}
	saved, err := a.E.SaveView(r.Context(), v, r.PathValue("object"), view)
	return map[string]int64{"id": saved}, err
}

func (a *App) deleteView(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.E.DeleteView(r.Context(), v, ID(r))
}
