package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"llocal.app/kit"

	"github.com/llocal-app/crm/engine"
)

// Every endpoint of the app is registered here, under /api/. None is written for one
// object: each works on whatever the catalog describes, so a custom object has every one of
// them the moment it is made. A refusal is 400, 403, 404 or 409 with a sentence a person can
// act on, one to a line, and X-Fields names the field each line is about (empty for one
// about the whole record). What a write changed reaches open pages through live.

type api struct {
	e      *engine.Engine
	people *people
	// outside keeps what the routes to outside systems share: see integrations.go.
	outside *outside
}

func routes(app *kit.App, e *engine.Engine, who *people, live *hub) {
	a := &api{e: e, people: who}
	app.Get("/api/events", live.serve)
	app.Get("/api/catalog", a.as(a.catalog))
	app.Get("/api/describe", a.as(a.describe))
	app.Get("/api/search", a.as(a.search))
	app.Get("/api/records/{object}", a.as(a.list))
	app.Post("/api/records/{object}", a.as(a.create))
	app.Post("/api/records/{object}/bulk", a.as(a.bulk))
	app.Get("/api/records/{object}/{id}", a.as(a.get))
	app.Patch("/api/records/{object}/{id}", a.as(a.change))
	app.Delete("/api/records/{object}/{id}", a.as(a.remove))
	app.Get("/api/records/{object}/{id}/related", a.as(a.related))
	app.Get("/api/records/{object}/{id}/history", a.as(a.history))
	app.Post("/api/records/{object}/{id}/view", a.as(a.viewed))
	app.Post("/api/records/{object}/{id}/merge", a.as(a.merge))
	app.Get("/api/bin", a.as(a.bin))
	app.Post("/api/bin/{id}/restore", a.as(a.restore))
	app.Post("/api/views/{object}", a.as(a.saveView))
	app.Delete("/api/views/{id}", a.as(a.deleteView))
	app.Post("/api/setup/objects", a.as(a.makeObject))
	app.Patch("/api/setup/objects/{object}", a.as(a.changeObject))
	app.Delete("/api/setup/objects/{object}", a.as(a.removeObject))
	app.Post("/api/setup/objects/{object}/restore", a.as(a.restoreObject))
	app.Post("/api/setup/fields", a.as(a.makeField))
	app.Patch("/api/setup/fields/{object}/{field}", a.as(a.changeField))
	app.Delete("/api/setup/fields/{object}/{field}", a.as(a.removeField))
	app.Post("/api/setup/fields/{id}/restore", a.as(a.restoreField))
	app.Post("/api/setup/rules/{object}", a.as(a.saveRule))
	app.Delete("/api/setup/rules/{id}", a.as(a.removeRule))
	// Due work, a slice at a time: asked by an open page each minute, and by llocal's
	// schedule, which works for up to four minutes.
	app.Post("/api/work", a.as(func(v *engine.Viewer, r *http.Request) (any, error) {
		if err := a.people.seen(r.Context(), v, e.Now()); err != nil {
			return nil, err
		}
		more, err := e.Work(r.Context())
		return map[string]bool{"more": more}, err
	}))
	app.With(app.Scheduled).Post("/_tick", func(w http.ResponseWriter, r *http.Request) {
		if _, _, err := e.Tick(r.Context()); err != nil {
			failed(w, r, err, false)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	screens(app, a)
	access(app, a)
	activityRoutes(app, a)
	sales(app, a)
	same(app, a)
	quotes(app, a)
	setupRoutes(app, a)
	flowRoutes(app, a)
	service(app, a, live)
	reportRoutes(app, a)
	importRoutes(app, a)
	pullRoutes(app, a)
	mailRoutes(app, a)
	chatRoutes(app, a)
	skillRoutes(app, a)
	enrichRoutes(app, a)
	routingRoutes(app, a)
	prospectingRoutes(app, a)
	integrationRoutes(app, a)
	tools(app)
}

// as makes a route of a function that answers for the person signed in.
func (a *api) as(do func(*engine.Viewer, *http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v, err := a.people.viewer(r)
		var out any
		switch {
		case err == nil && v == nil:
			err = &engine.Error{Status: http.StatusUnauthorized, Text: "Sign in to use the CRM."}
		case err == nil && v.Through != "":
			sent := kept(r)
			if out, err = do(v, r); err == nil {
				out, err = a.told(r, v, sent, out)
			}
		case err == nil:
			out, err = do(v, r)
		}
		var refusal *engine.Error
		switch {
		case errors.As(err, &refusal):
			fields := make([]string, len(refusal.Fields))
			for i, f := range refusal.Fields {
				fields[i] = f.Field
			}
			w.Header().Set("X-Fields", strings.Join(fields, ","))
			http.Error(w, a.say(w, r, v, refusal), refusal.Status)
		case err != nil:
			failed(w, r, err, v != nil && v.Admin)
		case out == nil:
			w.WriteHeader(http.StatusNoContent)
		default:
			kit.JSON(w, http.StatusOK, out)
		}
	}
}

// failed answers what went wrong inside the CRM: a sentence to the person, and its detail,
// which may hold a statement or a table's name, only in the server's log. An Admin is never
// sent to tell an Admin: their next step is the CRM's page at llocal, which holds that log.
// Neither is told to try again: that is the screen's own button, which the sentence does not
// say twice.
func failed(w http.ResponseWriter, r *http.Request, err error, admin bool) {
	log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
	if admin {
		http.Error(w, "Something went wrong in the CRM. If it keeps failing, its page at llocal shows why.", http.StatusInternalServerError)
		return
	}
	http.Error(w, "Something went wrong in the CRM. If it keeps happening, tell its Admin.", http.StatusInternalServerError)
}

// sent reads a request's JSON body. Numbers keep every digit.
func sent(r *http.Request, into any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.UseNumber()
	if err := dec.Decode(into); err != nil {
		return &engine.Error{Status: http.StatusBadRequest, Text: "Send JSON, up to 1 MB."}
	}
	return nil
}

func id(r *http.Request) int64 {
	n, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return n
}

func list(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(text, ",")
}

// asked reads a list's query string: view (a saved view's id, whose filters, columns, sort
// and scope it starts from), fields, sort and scope, filter (a JSON list of {field, op,
// value}, or one "field op value" each), q (words), tag, after and limit.
func (a *api) asked(v *engine.Viewer, r *http.Request) (engine.Query, error) {
	in := r.URL.Query()
	q := engine.Query{Object: r.PathValue("object"), Words: in.Get("q"), After: in.Get("after"), Tag: in.Get("tag")}
	o, err := a.e.Catalog().Object(q.Object)
	if err != nil {
		return q, err
	}
	if in.Has("view") {
		for _, view := range a.e.For(v).Objects {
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
				return q, &engine.Error{Status: 400, Text: `A filter is JSON like [{"field": "amount", "op": ">", "value": 100000}], or text like "amount > 100000".`}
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
			return q, &engine.Error{Status: 400, Text: `A filter is a field, a way to compare and a value, like "amount > 100000" or "close_date = this_month".`}
		}
		q.Filters = append(q.Filters, filters...)
	}
	if in.Has("fields") {
		q.Fields = list(in.Get("fields"))
	}
	if in.Has("sort") {
		q.Sort = list(in.Get("sort"))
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
func (a *api) list(v *engine.Viewer, r *http.Request) (any, error) {
	q, err := a.asked(v, r)
	if err != nil {
		return nil, err
	}
	in := r.URL.Query()
	switch {
	case in.Has("group"):
		each, _ := strconv.Atoi(in.Get("each"))
		return a.e.Board(r.Context(), v, q, list(in.Get("totals")), in.Get("group"), each)
	case in.Has("totals"):
		return a.e.Totals(r.Context(), v, q, list(in.Get("totals")), "")
	}
	return a.e.List(r.Context(), v, q)
}

func (a *api) get(v *engine.Viewer, r *http.Request) (any, error) {
	return a.e.Get(r.Context(), v, r.PathValue("object"), id(r), list(r.URL.Query().Get("fields")))
}

type write struct {
	Values map[string]any `json:"values"`
	Was    map[string]any `json:"was"`
	IDs    []int64        `json:"ids"`
	Delete bool           `json:"delete"`
	From   int64          `json:"from"`
}

func (a *api) create(v *engine.Viewer, r *http.Request) (any, error) {
	var in write
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	made, err := a.e.Create(r.Context(), v, r.PathValue("object"), in.Values)
	if err != nil {
		return nil, err
	}
	return a.e.Get(r.Context(), v, r.PathValue("object"), made, nil)
}

func (a *api) change(v *engine.Viewer, r *http.Request) (any, error) {
	var in write
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	ctx, held := engine.Holding(r.Context())
	if err := a.e.Update(ctx, v, r.PathValue("object"), id(r), in.Values, in.Was); err != nil {
		return nil, err
	}
	record, err := a.e.Get(r.Context(), v, r.PathValue("object"), id(r), nil)
	var gone *engine.Error
	if errors.As(err, &gone) && gone.Status == http.StatusNotFound {
		// The change took it out of the person's sight (handed to someone they cannot read for): it was made all the same.
		return map[string]any{"id": id(r), "out_of_sight": true}, nil
	}
	if err == nil && len(*held) > 0 {
		// An Ask holds the change: the record is as it was, and "held" says whom it waits for.
		record["held"] = (*held)[0]
	}
	return record, err
}

func (a *api) remove(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.e.Delete(r.Context(), v, r.PathValue("object"), id(r))
}

func (a *api) bulk(v *engine.Viewer, r *http.Request) (any, error) {
	var in write
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	ctx, held := engine.Holding(r.Context())
	if err := a.e.Bulk(ctx, v, r.PathValue("object"), in.IDs, in.Values, in.Delete); err != nil || len(*held) == 0 {
		return nil, err
	}
	return map[string]any{"held": *held}, nil
}

func (a *api) related(v *engine.Viewer, r *http.Request) (any, error) {
	return a.e.Related(r.Context(), v, r.PathValue("object"), id(r), 5)
}

func (a *api) history(v *engine.Viewer, r *http.Request) (any, error) {
	return a.e.History(r.Context(), v, r.PathValue("object"), id(r))
}

func (a *api) viewed(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.e.Viewed(r.Context(), v, r.PathValue("object"), id(r))
}

func (a *api) merge(v *engine.Viewer, r *http.Request) (any, error) {
	var in write
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	if err := a.e.Merge(r.Context(), v, r.PathValue("object"), id(r), in.From, in.Values); err != nil {
		return nil, err
	}
	return a.e.Get(r.Context(), v, r.PathValue("object"), id(r), nil)
}

func (a *api) bin(v *engine.Viewer, r *http.Request) (any, error) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	return a.e.Binned(r.Context(), v, limit)
}

func (a *api) restore(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.e.Restore(r.Context(), v, id(r))
}

func (a *api) saveView(v *engine.Viewer, r *http.Request) (any, error) {
	var view engine.View
	if err := sent(r, &view); err != nil {
		return nil, err
	}
	saved, err := a.e.SaveView(r.Context(), v, r.PathValue("object"), view)
	return map[string]int64{"id": saved}, err
}

func (a *api) deleteView(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.e.DeleteView(r.Context(), v, id(r))
}

// me is who is asking, as the screens need to know them.
type me struct {
	ID    int64    `json:"id"`
	Name  string   `json:"name"`
	Roles []string `json:"roles"`
	Teams []int64  `json:"teams"`
	Admin bool     `json:"is_admin"`
	// Language is the one the person reads the CRM in, and Chosen whether they chose it.
	Language string `json:"language"`
	Chosen   bool   `json:"language_chosen"`
	// Home is the app they open in until they use another: their setting, else the one their role works in.
	Home string `json:"home_app"`
	// QueueTeam is the team whose cases their queue shows; nil: every team.
	QueueTeam *int64 `json:"queue_team_id"`
}

// describe is the catalog as an agent takes it in: the objects by name, or with object one
// of them with its fields.
func (a *api) describe(v *engine.Viewer, r *http.Request) (any, error) {
	type field struct {
		Name   string   `json:"name"`
		Label  string   `json:"label"`
		Type   string   `json:"type"`
		Lookup string   `json:"lookup,omitempty"`
		Values []string `json:"values,omitempty"`
		// DependsOn is the picklist that says which values are offered: each in When only while it holds one of those.
		DependsOn string              `json:"depends_on,omitempty"`
		When      map[string][]string `json:"when,omitempty"`
		Required  bool                `json:"required,omitempty"`
		ReadOnly  bool                `json:"read_only,omitempty"`
		Help      string              `json:"help,omitempty"`
	}
	type object struct {
		Name    string           `json:"name"`
		Label   string           `json:"label"`
		Plural  string           `json:"plural_label"`
		Belongs string           `json:"belongs_to,omitempty"`
		Fields  []field          `json:"fields,omitempty"`
		Stages  []string         `json:"stages,omitempty"`
		Related []engine.Related `json:"related,omitempty"`
		Rules   []*engine.Rule   `json:"rules,omitempty"`
	}
	c := a.e.For(v)
	objects := []object{}
	for _, o := range c.Objects {
		one := object{Name: o.Name, Label: o.Label, Plural: o.Plural, Belongs: o.Parent}
		if o.Name == r.URL.Query().Get("object") {
			for _, f := range o.Fields {
				d := field{Name: f.Name, Label: f.Label, Type: f.Type, Lookup: f.Lookup, DependsOn: f.Controlling, Required: f.Required, ReadOnly: f.ReadOnly || f.Type == "formula", Help: f.Help}
				for _, value := range f.Values {
					if !value.Active {
						continue
					}
					d.Values = append(d.Values, value.Value)
					if len(value.When) > 0 && f.Controlling != "" {
						if d.When == nil {
							d.When = map[string][]string{}
						}
						d.When[value.Value] = value.When
					}
				}
				one.Fields = append(one.Fields, d)
			}
			for _, p := range c.Pipelines {
				for _, s := range p.Stages {
					if p.Object == o.Name && s.Active {
						one.Stages = append(one.Stages, s.Name)
					}
				}
			}
			one.Related, one.Rules = o.Related, o.Rules
			return one, nil
		}
		objects = append(objects, one)
	}
	if r.URL.Query().Get("object") != "" {
		return nil, &engine.Error{Status: 404, Text: "There's no object called " + r.URL.Query().Get("object") + ". Leave object out to list them."}
	}
	return objects, nil
}

// search is "Search or go to": the places whose names or other names start with what was
// typed, and the records it is found in. With names, a lookup's type-ahead in one object.
func (a *api) search(v *engine.Viewer, r *http.Request) (any, error) {
	in := r.URL.Query()
	names := in.Get("names") != "" && in.Get("names") != "false"
	records, err := a.e.Find(r.Context(), v, in.Get("q"), in.Get("object"), names, 20)
	if err != nil || names || in.Get("object") != "" {
		return map[string]any{"records": records}, err
	}
	to := places(a.e.For(v), in.Get("q"), v.Admin, a.lang(r, v))
	if v.Admin {
		who, err := a.people.named(r.Context(), in.Get("q"))
		if err != nil {
			return nil, err
		}
		to = append(to, who...)
	}
	for i := range to {
		to[i].describe(a.lang(r, v))
	}
	return map[string]any{"go": to, "records": records}, nil
}

func (a *api) makeObject(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		engine.ObjectSpec
		Fields []engine.FieldSpec `json:"fields"`
	}
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	o, err := a.e.MakeObject(r.Context(), v, in.ObjectSpec)
	if err != nil {
		return nil, err
	}
	for _, f := range in.Fields {
		f.Object = o.Name
		if _, err := a.e.MakeField(r.Context(), v, f); err != nil {
			var refusal *engine.Error
			if errors.As(err, &refusal) {
				return nil, &engine.Error{Status: refusal.Status, Text: o.Label + " was made, as " + o.Name + ", without the field " + f.Label + ": " + refusal.Error()}
			}
			return nil, err
		}
	}
	return a.e.Catalog().Object(o.Name)
}

func (a *api) changeObject(v *engine.Viewer, r *http.Request) (any, error) {
	var in map[string]string
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	return nil, a.e.ChangeObject(r.Context(), v, r.PathValue("object"), in)
}

func (a *api) removeObject(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.e.RemoveObject(r.Context(), v, r.PathValue("object"))
}

func (a *api) restoreObject(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.e.RestoreObject(r.Context(), v, r.PathValue("object"))
}

func (a *api) makeField(v *engine.Viewer, r *http.Request) (any, error) {
	var in engine.FieldSpec
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	return a.e.MakeField(r.Context(), v, in)
}

func (a *api) changeField(v *engine.Viewer, r *http.Request) (any, error) {
	var in map[string]any
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	return nil, a.e.ChangeField(r.Context(), v, r.PathValue("object"), r.PathValue("field"), in)
}

func (a *api) removeField(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.e.RemoveField(r.Context(), v, r.PathValue("object"), r.PathValue("field"))
}

func (a *api) restoreField(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.e.RestoreField(r.Context(), v, id(r))
}

// saveRule makes a validation rule, or with id changes it. A rule is active unless is_active
// says false.
func (a *api) saveRule(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		engine.Rule
		Active *bool `json:"is_active"`
	}
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	in.Rule.Active = in.Active == nil || *in.Active
	saved, err := a.e.SaveRule(r.Context(), v, r.PathValue("object"), in.Rule)
	return map[string]int64{"id": saved}, err
}

func (a *api) removeRule(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.e.RemoveRule(r.Context(), v, id(r))
}

// A new campaign is given the statuses its members start from: Sent, the default, and
// Responded, which counts as a response. Its row is written after this step, so the key to it
// is checked when the write commits.
func campaignStatuses(ctx context.Context, tx *sql.Tx, ch *engine.Change) error {
	if !ch.New {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `PRAGMA defer_foreign_keys = ON`); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO campaign_member_status (campaign_id, value, position, is_responded, is_default) VALUES (?, 'Sent', 1, 0, 1), (?, 'Responded', 2, 1, 0)`, ch.ID, ch.ID)
	return err
}
