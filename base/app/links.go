package app

import (
	"bytes"
	"cmp"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/llocal-app/crm/base/engine"
)

type Seen struct{ Method, Route, Page string }

func (a *App) Seen(at ...Seen) { a.seen = append(a.seen, at...) }

var seen = []Seen{
	{Method: "DELETE", Route: "/api/records/{object}/{id}", Page: "/bin"},
	{Route: "/api/records/{object}/bulk", Page: "/o/{object}"},
	{Route: "/api/records/{object}/{id}", Page: "/o/{object}/{id}"},
	{Method: "POST", Route: "/api/records/{object}", Page: "/o/{object}/{out.id}"},
	{Route: "/api/records/{object}", Page: "/o/{object}"},
	{Route: "/api/bin/{id}/restore", Page: "{record:id}"},
	{Route: "/api/bin", Page: "/bin"},
	{Method: "DELETE", Route: "/api/activities/{id}", Page: "/bin"},
	{Route: "/api/activities/bin", Page: "/bin"},
	{Route: "/api/activities/{id}", Page: "{item:id}"},
	{Route: "/api/shared/{kind}/{id}", Page: "{thing:id}"},
	{Method: "POST", Route: "/api/views/{object}", Page: "/o/{object}?view={out.id}"},
	{Route: "/api/views", Page: "/"},
	{Route: "/api/notifications/{id}/read", Page: "/"},
	{Route: "/api/activities/{id}/reactions", Page: "{item:id}"},
	{Method: "POST", Route: "/api/reports", Page: "/reports/{out.id}"},
	{Method: "DELETE", Route: "/api/reports/{id}", Page: "/reports"},
	{Route: "/api/reports/{id}", Page: "/reports/{id}"},
	{Route: "/api/reports", Page: "/reports"},
	{Method: "POST", Route: "/api/dashboards", Page: "/dashboards/{out.id}"},
	{Route: "/api/dashboards/{id}", Page: "/dashboards/{id}"},
	{Route: "/api/dashboards", Page: "/dashboards"},
	{Route: "/api/same/rules", Page: "/setup/duplicates"},
	{Route: "/api/same", Page: "/duplicates"},
	{Method: "POST", Route: "/api/setup/imports", Page: "/setup/import/{out.id}"},
	{Route: "/api/setup/imports/{id}/drafts", Page: "/setup/import/{id}/rebuild"},
	{Method: "DELETE", Route: "/api/setup/imports/{id}", Page: "/setup/import"},
	{Route: "/api/setup/imports/{id}", Page: "/setup/import/{id}"},
	{Route: "/api/setup/imports", Page: "/setup/import"},
	{Method: "POST", Route: "/api/setup/pulls", Page: "/setup/import/{out.id}"},
	{Route: "/api/setup/pulls", Page: "/setup/import"},
	{Route: "/api/setup/sample", Page: "/setup/import"},
	{Route: "/api/linked/{object}/{id}", Page: "/o/{object}/{id}"},
	{Route: "/api/bound/{object}/{id}", Page: "/o/{object}/{id}"},
	{Route: "/api/bound", Page: "/o/{in.object}/{in.id}"},
	{Route: "/api/cards", Page: "/"},
	{Route: "/api/bell", Page: "/"},
	{Route: "/api/setup/fields/{object}", Page: "/setup/objects/{object}"},
	{Method: "POST", Route: "/api/setup/fields", Page: "/setup/objects/{in.object}"},
	{Route: "/api/setup/fields", Page: "/setup/objects"},
	{Method: "DELETE", Route: "/api/setup/objects/{object}", Page: "/setup/bin"},
	{Route: "/api/setup/objects/{object}", Page: "/setup/objects/{object}"},
	{Method: "POST", Route: "/api/setup/objects", Page: "/setup/objects/{out.name}"},
	{Route: "/api/setup/rules/{object}", Page: "/setup/objects/{object}"},
	{Route: "/api/setup/rules", Page: "/setup/objects"},
	{Route: "/api/setup/access", Page: "/setup/access"},
	{Route: "/api/setup/people", Page: "/setup/people"},
	{Route: "/api/setup/company", Page: "/setup/company"},
	{Route: "/api/setup/pipelines", Page: "/setup/pipelines"},
	{Method: "POST", Route: "/api/setup/flows", Page: "/setup/flows/{out.id}"},
	{Method: "DELETE", Route: "/api/setup/flows/{id}", Page: "/setup/flows"},
	{Route: "/api/setup/flows/log", Page: "/setup/flows/log"},
	{Route: "/api/setup/flows/{id}", Page: "/setup/flows/{id}"},
	{Route: "/api/setup/flows", Page: "/setup/flows"},
	{Route: "/api/setup/agent", Page: "/setup/agent"},
	{Route: "/api/setup/audit", Page: "/setup/audit"},
	{Method: "DELETE", Route: "/api/setup/webhooks/{id}", Page: "/setup/api"},
	{Route: "/api/setup/webhooks/{id}", Page: "/setup/api?hook={id}"},
	{Route: "/api/setup/webhooks", Page: "/setup/api"},
	{Route: "/api/setup/deliveries", Page: "/setup/api"},
	{Route: "/api/setup/inbound/try", Page: "/setup/api/in"},
	{Method: "DELETE", Route: "/api/setup/inbound/{id}", Page: "/setup/api/in"},
	{Route: "/api/setup/inbound/{id}", Page: "/setup/api/in?id={id}"},
	{Route: "/api/setup/inbound", Page: "/setup/api/in"},
	{Route: "/api/setup/keys", Page: "/setup/api/keys"},
	{Route: "/api/setup/work", Page: "/setup/work"},
	{Route: "/api/setup/jobs", Page: "/setup/work"},
	{Route: "/api/setup/export", Page: "/setup/export"},
	{Route: "/api/me/settings", Page: "/"},
	{Route: "/api/emoji", Page: "/"},
	{Route: "/api/work", Page: "/"},
}

// settle puts the most of a route first, and of two alike the one for a method.
func settle(all []Seen) {
	slices.SortStableFunc(all, func(a, b Seen) int {
		return cmp.Or(len(b.Route)-len(a.Route), strings.Compare(b.Method, a.Method))
	})
}

func (p Seen) fits(method, route string) bool {
	return (p.Method == "" || p.Method == method) && (route == p.Route || strings.HasPrefix(route, p.Route+"/"))
}

// Shows is the page where a person sees what a route did, its parts still to be filled in, or "" where none is said.
func (a *App) Shows(method, route string) string {
	i := slices.IndexFunc(a.seen, func(p Seen) bool { return p.fits(method, route) })
	if i < 0 {
		return ""
	}
	return a.seen[i].Page
}

var hole = regexp.MustCompile(`\{([a-z_.:]+)\}`)

func (a *App) pageFor(r *http.Request, v *engine.Viewer, route string, sent []byte, answer map[string]any) (string, error) {
	var in map[string]any
	json.Unmarshal(sent, &in)
	for _, p := range a.seen {
		if !p.fits(r.Method, route) {
			continue
		}
		var failed error
		missing := false
		page := hole.ReplaceAllStringFunc(p.Page, func(h string) string {
			kind, name, linked := strings.Cut(h[1:len(h)-1], ":")
			if !linked {
				name = kind
			}
			var value string
			switch from, key, _ := strings.Cut(name, "."); from {
			case "in":
				value = plain(in[key])
			case "out":
				value = plain(answer[key])
			default:
				value = chi.URLParam(r, name)
			}
			if linked && value != "" {
				n, _ := strconv.ParseInt(value, 10, 64)
				if kind == "thing" {
					value = a.E.ThingPage(chi.URLParam(r, "kind"), value)
				} else if kind == "item" {
					value, failed = a.E.ItemPage(r.Context(), v, n)
				} else {
					value, failed = a.E.PageOf(r.Context(), v, n)
				}
			}
			missing = missing || value == ""
			return value
		})
		if failed != nil {
			return "", failed
		}
		if missing {
			continue
		}
		return a.E.Address(page), nil
	}
	return "", nil
}

func plain(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case []any:
		if len(v) > 0 {
			return plain(v[0])
		}
	}
	return ""
}

func (a *App) told(r *http.Request, v *engine.Viewer, sent []byte, out any) (any, error) {
	route := chi.RouteContext(r.Context()).RoutePattern()
	if a.long[r.Method+" "+route] && v.Machine == "" {
		short, err := shortened(out, r.URL.Query().Get("rest"))
		if err != nil {
			return nil, err
		}
		out = short
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	var answer map[string]any
	isList := out != nil && json.Unmarshal(raw, &answer) != nil
	if isList && (r.Method == http.MethodGet || v.Machine != "") {
		return out, nil
	}
	if _, has := answer["url"]; has {
		return out, nil
	}
	page, err := a.pageFor(r, v, route, sent, answer)
	if err != nil || page == "" {
		return out, err
	}
	if isList {
		return map[string]any{"answer": out, "url": page}, nil
	}
	return with(json.RawMessage(raw), map[string]any{"url": page}), nil
}

// kept is what was sent, as far as a request in JSON goes: a file goes by without being held.
func kept(r *http.Request) []byte {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	r.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(raw), r.Body), r.Body}
	return raw
}
