package app

import (
	"cmp"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"

	"llocal.app/kit"
)

// shared registers what an app has not registered itself: an app's own route, or its own tool on a route, stands in for the one here.
type shared struct{ *App }

func (on shared) add(method, pattern string, h http.HandlerFunc) {
	if on.leftOut(pattern) {
		h = http.NotFound
	}
	if on.Find(chi.NewRouteContext(), method, pattern) != pattern {
		on.handlers[method+" "+pattern] = h
		on.MethodFunc(method, pattern, h)
	}
}

func (on shared) Get(pattern string, h http.HandlerFunc)    { on.add(http.MethodGet, pattern, h) }
func (on shared) Post(pattern string, h http.HandlerFunc)   { on.add(http.MethodPost, pattern, h) }
func (on shared) Put(pattern string, h http.HandlerFunc)    { on.add(http.MethodPut, pattern, h) }
func (on shared) Patch(pattern string, h http.HandlerFunc)  { on.add(http.MethodPatch, pattern, h) }
func (on shared) Delete(pattern string, h http.HandlerFunc) { on.add(http.MethodDelete, pattern, h) }

func (on shared) Tool(route string, t kit.Tool) {
	if _, pattern, _ := strings.Cut(route, " "); on.tooled[route] || on.leftOut(pattern) {
		return
	}
	said := on.worded(t)
	on.toolOf[route] = said
	on.App.App.Tool(route, said)
	if old := on.aliases[t.Name]; old != "" {
		method, pattern, _ := strings.Cut(route, " ")
		said.Name = old
		on.MethodFunc(method, pattern+"/"+old, on.handlers[route])
		on.App.App.Tool(route+"/"+old, said)
	}
}

func (a *App) Tool(route string, t kit.Tool) {
	a.tooled[route], a.toolOf[route] = true, a.worded(t)
	a.App.Tool(route, a.toolOf[route])
}

// Without takes out shared routes that an app has no use for, and the tools on them: one, or all that start with a path.
func (a *App) Without(routes ...string) {
	for _, route := range routes {
		method, pattern, one := strings.Cut(route, " ")
		if !one {
			a.without = append(a.without, route)
			continue
		}
		a.tooled[route] = true
		a.MethodFunc(method, pattern, http.NotFound)
	}
}

func (a *App) leftOut(pattern string) bool {
	return slices.ContainsFunc(a.without, func(path string) bool { return strings.HasPrefix(pattern, path) })
}

func (a *App) Alias(tool, old string) { a.aliases[tool] = old }

func (a *App) worded(t kit.Tool) kit.Tool {
	say := strings.NewReplacer("{app}", i18n.App.String(), "{name}", a.Name, "{roles}", a.roleNames(), "{objects}", a.objectNames(), "{homes}", strings.Join(a.homes(), " or ")).Replace
	if add, ok := a.adds[t.Name]; ok {
		t.Description += " " + add.says
		if schema, some := t.Input.(json.RawMessage); some || len(add.args) > 0 {
			t.Input = joined(schema, Args(add.args...))
		}
	}
	t.Name, t.Title, t.Description = say(t.Name), say(t.Title), say(t.Description)
	if schema, some := t.Input.(json.RawMessage); some {
		t.Input = json.RawMessage(say(string(schema)))
	}
	return t
}

// readTools gives the words of a few tools, for an agent whose way in lists them all or none.
func (a *App) readTools(v *engine.Viewer, r *http.Request) (any, error) {
	named, tools := map[string]kit.Tool{}, []map[string]any{}
	for _, t := range a.toolOf {
		named[t.Name] = t
	}
	unknown := []string{}
	for _, name := range Several(r, "names") {
		if t, is := named[name]; is {
			tools = append(tools, map[string]any{"name": t.Name, "description": t.Description, "arguments": cmp.Or(t.Input, any("none"))})
		} else {
			unknown = append(unknown, name)
		}
	}
	return map[string]any{"tools": tools, "unknown": unknown}, nil
}

func (a *App) Adds(tool, says string, args ...string) { a.adds[tool] = more{says, args} }

type more struct {
	says string
	args []string
}

func (a *App) roleNames() string {
	names := make([]string, len(a.roles))
	for i, r := range a.roles {
		names[i] = r.Name
	}
	return strings.Join(names, ", ")
}

func (a *App) objectNames() string {
	var names []string
	add := func(name string) {
		if len(names) < 6 && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	c := a.E.Catalog()
	for _, t := range c.Tabs {
		add(t.Object)
	}
	for _, o := range c.Objects {
		if o.Kind == "record" {
			add(o.Name)
		}
	}
	return strings.Join(names, ", ")
}
