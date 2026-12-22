package app

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/llocal-app/crm/base/engine"

	"github.com/go-chi/chi/v5"
)

// Every answer to a person's AI agent says, as url, the whole address of the page where the
// person sees what it asked: the record a tool changed, the page of a move, a pull or a
// connection it started or tested, the list it read. It is worked out here, once, from the
// route the tool is: an agent can always end by giving its person a link, and opening it.

// seenAt are where a person sees each route's work: the first whose method (any when empty) and
// route fit, the route being the same or under it, and whose values are all there. In a page, {name} is a value of the route's
// path, {in.name} one the call sent, {out.name} one its answer gives; {record:…} is the page of
// the record whose id that is, and {item:…} of the record a note, a call or a message is on.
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
	{Method: "POST", Route: "/api/views/{object}", Page: "/o/{object}?view={out.id}"},
	{Route: "/api/views", Page: "/"},
	{Method: "POST", Route: "/api/reports", Page: "/reports/{out.id}"},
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
	{Route: "/api/work", Page: "/"},
}

func (p Seen) fits(method, route string) bool {
	return (p.Method == "" || p.Method == method) && (route == p.Route || strings.HasPrefix(route, p.Route+"/"))
}

func (a *App) Shows(method, route string) bool {
	return slices.ContainsFunc(a.seen, func(p Seen) bool { return p.fits(method, route) })
}

var hole = regexp.MustCompile(`\{([a-z_.:]+)\}`)

// pageFor is where the person sees what a request to route did, worked out from what it was
// sent and what it answered: "" when nowhere fits with every value it needs.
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
				if kind == "item" {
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
	}
	return ""
}

// told is an answer to an agent with the address of where the person sees it: added as url to
// an answer that is an object and has none, or the whole answer when there was none.
func (a *App) told(r *http.Request, v *engine.Viewer, sent []byte, out any) (any, error) {
	raw, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	var answer map[string]any
	if out != nil && json.Unmarshal(raw, &answer) != nil {
		return out, nil
	}
	if _, has := answer["url"]; has {
		return out, nil
	}
	page, err := a.pageFor(r, v, chi.RouteContext(r.Context()).RoutePattern(), sent, answer)
	if err != nil || page == "" {
		return out, err
	}
	return with(json.RawMessage(raw), map[string]any{"url": page}), nil
}

// kept reads a request's body so it can be read again: what an agent sent names the record a
// page is about.
func kept(r *http.Request) []byte {
	raw, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(raw))
	return raw
}
