package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"

	"llocal.app/kit"
)

type host struct{ *kit.App }

func (h host) Linked(ctx context.Context) ([]engine.Sibling, error) {
	all, err := h.Links(ctx)
	out := make([]engine.Sibling, len(all))
	for i, one := range all {
		out[i] = engine.Sibling{Slug: one.Slug, Name: one.Name, Address: one.Address}
	}
	return out, err
}

func (h host) AsThem(ctx context.Context, v *engine.Viewer, app, tool string, args any) (string, error) {
	// The kit knows a person by their request's own context, and without one would call as the app.
	r := new(http.Request).WithContext(ctx)
	if u := kit.CurrentUser(r); u == nil || v.Self() == 0 || u.Number != v.Self() {
		return "", engine.Refusing(http.StatusForbidden, i18n.T("bond.not_theirs", "Only a person’s own request asks a linked app for them."))
	}
	return h.call(ctx, r, app, tool, args)
}

func (h host) AsUs(ctx context.Context, app, tool string, args any) (string, error) {
	return h.call(ctx, nil, app, tool, args)
}

func (h host) call(ctx context.Context, r *http.Request, app, tool string, args any) (string, error) {
	said, err := h.Link(app).Call(ctx, r, tool, args)
	var no *kit.Refused
	switch {
	case errors.As(err, &no):
		return "", &engine.Error{Status: no.Status, Text: no.Say}
	case err == nil && said.Failed:
		return "", &engine.Error{Status: engine.AnsweredNo, Text: said.Text}
	}
	return said.Text, err
}

// patient waits for another app in nobody's way: not the person's other requests', nor its own should that app ask this one.
type patient struct{ engine.Siblings }

func (p patient) AsThem(ctx context.Context, v *engine.Viewer, app, tool string, args any) (string, error) {
	defer aside(ctx)()
	return p.Siblings.AsThem(ctx, v, app, tool, args)
}

func (p patient) AsUs(ctx context.Context, app, tool string, args any) (string, error) {
	engine.Outward(ctx)
	return p.Siblings.AsUs(ctx, app, tool, args)
}

type bound struct {
	App   string `json:"app"`
	Kind  string `json:"kind"`
	There int64  `json:"there"`
}

func (a *App) linkedRoutes(on shared) {
	on.Get("/api/linked/{object}/{id}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return a.E.BoundTo(r.Context(), v, r.PathValue("object"), ID(r))
	}))
	on.Post("/api/linked/{object}/{id}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in bound
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		return a.E.Bind(r.Context(), v, r.PathValue("object"), ID(r), in.App, in.Kind, in.There)
	}))
	on.Post("/api/linked/{object}/{id}/part", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in bound
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		return nil, a.E.Part(r.Context(), v, r.PathValue("object"), ID(r), in.App, in.Kind, in.There)
	}))
	on.Post("/api/linked/sight", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		changed, err := a.E.Sight(r.Context(), v)
		return map[string]bool{"changed": changed}, err
	}))
	on.Get("/api/linked/find", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		q := r.URL.Query()
		return a.E.FindThere(r.Context(), v, q.Get("app"), q.Get("q"), q.Get("kind"))
	}))
	on.Get("/api/linked/tools", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return a.E.ToolsThere(r.Context(), v, r.URL.Query().Get("app"), r.URL.Query().Get("tool"))
	}))

	on.Get("/api/bound", a.As(a.readBound))
	on.Post("/api/bound/{object}/{id}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Kind  string       `json:"kind"`
			From  int64        `json:"from"`
			Stand engine.Stand `json:"stand"`
		}
		from, err := via(r)
		if m := kit.CurrentMachine(r); m != nil {
			from, err = m.App, nil
		}
		if err == nil {
			err = Sent(r, &in)
		}
		if err != nil {
			return nil, err
		}
		return a.E.TakeBond(r.Context(), v, from, r.PathValue("object"), ID(r), in.Kind, in.From, in.Stand, a.Lang(r, v))
	}))
	on.Post("/api/bound", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		m := kit.CurrentMachine(r)
		if m == nil {
			return nil, forLinked()
		}
		var in engine.News
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		known, err := a.E.HearBond(r.Context(), v, m.App, in)
		return map[string]bool{"is_bound": known}, err
	}))
	on.Get("/api/bound/tools", a.As(a.toolsForLinked))

	on.Tool("GET /api/linked/{object}/{id}", kit.Tool{Name: "read_linked", Title: "Read what is linked in other apps",
		Description: "What a record is linked to in the apps linked to {app}, as each of them says it stands for the person: its id, key, title, status, address, whose it is, since when and a note. " +
			"is_hidden: something is linked that the person may not read there; say no more of it than that. is_silent: that app didn't answer.", Input: Args(Object, Record)})
	on.Tool("POST /api/linked/{object}/{id}/part", kit.Tool{Name: "unlink_record", Title: "Unlink a record from another app's",
		Description: "Takes a link to a linked app's record away, on both sides. Ask the person first.", Input: Args(Object, Record, "app string: the linked app's slug, from read_linked", "kind string: the kind, from read_linked", "there integer: the id there, from read_linked")})
	on.Tool("GET /api/bound", kit.Tool{Name: "read_bound", Title: "Read what is linked",
		Description: "For a linked app, never an agent: some of an object's records, by their ids, as it shows them beside its own, those the person may read. With only_ids, no more than which of them those are.",
		Input:       Args("object? string", "ids? integers", "only_ids? boolean")})
	on.Tool("POST /api/bound/{object}/{id}", kit.Tool{Name: "bind_record", Title: "Link a record of a linked app's",
		Description: "For a linked app, never an agent: links one of its records to one here, as the person or as that app.",
		Input:       Args("object string", "id integer", "kind string", "from integer", "stand object")})
	on.Tool("POST /api/bound", kit.Tool{Name: "hear_bound", Title: "Hear of a linked record",
		Description: "For a linked app, never an agent: how one of its records stands now, or what was said on it.",
		Input:       Args("object string", "id integer", "kind string", "from integer", "did string", "stand object", "now? integer", "words? string", "by? string")})
	on.Tool("GET /api/bound/tools", kit.Tool{Name: "list_link_tools", Title: "List what a linked app may do",
		Description: "For a linked app, never an agent: the tools its flows may use here with nobody there; with tool, that one's arguments.", Input: Args("tool? string")})
}

func forLinked() error {
	return engine.Refusing(http.StatusForbidden, i18n.T("bond.for_linked", "Only a linked app asks for this."))
}

func via(r *http.Request) (string, error) {
	if u := kit.CurrentUser(r); u != nil && u.Via != "" {
		return u.Via, nil
	}
	return "", forLinked()
}

func (a *App) readBound(v *engine.Viewer, r *http.Request) (any, error) {
	if _, err := via(r); err != nil {
		return nil, err
	}
	object, asked := r.URL.Query().Get("object"), Several(r, "ids")
	ids := make([]int64, len(asked))
	for i, one := range asked {
		ids[i], _ = strconv.ParseInt(one, 10, 64)
	}
	if r.URL.Query().Get("only_ids") == "true" {
		reads, err := a.E.Readable(r.Context(), v, object, ids)
		return map[string]any{"ids": reads}, err
	}
	records, err := a.E.Introduce(r.Context(), v, object, ids, a.Lang(r, v))
	return map[string]any{"records": records}, err
}

// toolsForLinked are what a linked app's flows may do here with nobody there: what a machine's key may change.
func (a *App) toolsForLinked(v *engine.Viewer, r *http.Request) (any, error) {
	if kit.CurrentMachine(r) == nil {
		if _, err := via(r); err != nil {
			return nil, err
		}
	}
	named, out := r.URL.Query().Get("tool"), []engine.ToolThere{}
	for _, route := range append(slices.Clone(machineAt), a.machines...) {
		t, is := a.toolOf[route]
		if !is || strings.HasPrefix(route, http.MethodGet) || named != "" && t.Name != named {
			continue
		}
		if told, less := a.across[route]; less {
			t.Title, t.Input = told.Title, told.Input
		}
		one := engine.ToolThere{Name: t.Name, Title: t.Title}
		if raw, some := t.Input.(json.RawMessage); some && named != "" {
			one.About = t.Description
			var s schema
			if err := json.Unmarshal(raw, &s); err != nil {
				return nil, err
			}
			for name, says := range s.Properties {
				p := says.(map[string]any)
				kind, _ := p["type"].(string)
				about, _ := p["description"].(string)
				one.Args = append(one.Args, engine.ArgThere{Name: name, Type: kind, About: about, Needed: slices.Contains(s.Required, name)})
			}
			// What is needed comes first, as it was given.
			at := func(x engine.ArgThere) int {
				if x.Needed {
					return slices.Index(s.Required, x.Name)
				}
				return len(s.Required)
			}
			slices.SortFunc(one.Args, func(a, b engine.ArgThere) int { return cmp.Or(cmp.Compare(at(a), at(b)), cmp.Compare(a.Name, b.Name)) })
		}
		out = append(out, one)
	}
	slices.SortFunc(out, func(a, b engine.ToolThere) int { return cmp.Compare(a.Title, b.Title) })
	return out, nil
}
