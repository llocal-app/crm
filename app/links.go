package app

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	base "github.com/llocal-app/crm/base/engine"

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
var seenAt = []struct{ method, route, page string }{
	{"DELETE", "/api/records/{object}/{id}", "/bin"},
	{"", "/api/records/{object}/bulk", "/o/{object}"},
	{"", "/api/records/{object}/{id}", "/o/{object}/{id}"},
	{"POST", "/api/records/{object}", "/o/{object}/{out.id}"},
	{"", "/api/records/{object}", "/o/{object}"},
	{"", "/api/bin/{id}/restore", "{record:id}"},
	{"", "/api/bin", "/bin"},
	{"DELETE", "/api/activities/{id}", "/bin"},
	{"", "/api/activities/bin", "/bin"},
	{"", "/api/activities/{id}", "{item:id}"},
	{"DELETE", "/api/mail/{item}", "{record:out.record_id}"},
	{"", "/api/mail/{item}/not-sales", "{record:out.record_id}"},
	{"", "/api/mail/{item}/not-sales", "/unfiled"},
	{"", "/api/mail/ignore", "/connections"},
	{"", "/api/mail/{item}", "{item:item}"},
	{"", "/api/mail", "{record:in.record_id}"},
	{"", "/api/notify", "{record:in.record_id}"},
	{"", "/api/accounts/{id}", "/o/account/{id}"},
	{"", "/api/leads/{id}", "/o/lead/{id}"},
	{"", "/api/opportunities/{id}/quote", "/o/quote/{out.id}"},
	{"", "/api/opportunities/{id}", "/o/opportunity/{id}"},
	{"", "/api/quotes/{id}", "/o/quote/{id}"},
	{"", "/api/cases/{id}", "/o/case/{id}"},
	{"", "/api/cases", "/o/case"},
	{"", "/api/suspended", "/o/case"},
	{"", "/api/tasks/{id}", "/o/task/{id}"},
	{"POST", "/api/tasks", "/o/task/{out.id}"},
	{"", "/api/tasks", "/tasks"},
	{"", "/api/events/{id}", "/o/event/{id}"},
	{"", "/api/zoom", "/joined"},
	{"", "/api/meetings/{item}/guests/{endpoint}", "{record:out.record_id}"},
	{"", "/api/calendar", "/calendar"},
	{"", "/api/articles/{id}", "/o/article/{id}"},
	{"", "/api/articles", "/o/article"},
	{"", "/api/campaigns/{id}", "/o/campaign/{id}"},
	{"", "/api/forecast", "/forecast"},
	{"POST", "/api/sequences", "/sequences?id={out.id}"},
	{"", "/api/sequences/{id}", "/sequences?id={id}"},
	{"", "/api/sequences", "/sequences"},
	{"", "/api/macros", "/saved-replies"},
	{"", "/api/templates", "/templates"},
	{"", "/api/booking-pages", "/booking"},
	{"POST", "/api/views/{object}", "/o/{object}?view={out.id}"},
	{"", "/api/views", "/"},
	{"POST", "/api/reports", "/reports/{out.id}"},
	{"", "/api/reports/{id}", "/reports/{id}"},
	{"", "/api/reports", "/reports"},
	{"POST", "/api/dashboards", "/dashboards/{out.id}"},
	{"", "/api/dashboards/{id}", "/dashboards/{id}"},
	{"", "/api/dashboards", "/dashboards"},
	{"", "/api/same/rules", "/setup/duplicates"},
	{"", "/api/same", "/duplicates"},
	{"", "/api/duplicates", "/duplicates"},
	{"", "/api/enrich/runs/{id}", "/company-data/{id}"},
	{"", "/api/enrich/lines/{id}", "/company-data/{out.run}"},
	{"", "/api/enrich/values/{id}", "/company-data/{out.run}"},
	{"", "/api/enrich", "/company-data"},
	{"", "/api/prospecting/playbook", "/setup/prospecting"},
	{"POST", "/api/prospecting/start", "/prospecting?id={out.id}"},
	{"POST", "/api/prospecting/draft", "/prospecting?id={out.id}"},
	{"", "/api/prospecting/{id}", "/prospecting?id={id}"},
	{"", "/api/prospecting", "/prospecting"},
	{"", "/api/connections", "/connections"},
	{"", "/api/capture/mine", "/connections"},
	{"POST", "/api/unfiled/{kind}/{id}", "{record:out.record_id}"},
	{"", "/api/unfiled", "/unfiled"},
	{"", "/api/setup/connections", "/setup/connections"},
	{"", "/api/setup/capture", "/setup/capture"},
	{"", "/api/setup/teams", "/setup/connections"},
	{"", "/api/setup/slack/alerts", "/setup/alerts"},
	{"", "/api/setup/slack", "/setup/connections"},
	{"", "/api/setup/zoom", "/setup/connections"},
	{"POST", "/api/setup/imports", "/setup/import/{out.id}"},
	{"", "/api/setup/imports/{id}/drafts", "/setup/import/{id}/rebuild"},
	{"", "/api/setup/imports/{id}/read", "/setup/import/{id}/rebuild"},
	{"DELETE", "/api/setup/imports/{id}", "/setup/import"},
	{"", "/api/setup/imports/{id}", "/setup/import/{id}"},
	{"", "/api/setup/imports", "/setup/import"},
	{"POST", "/api/setup/pulls", "/setup/import/{out.id}"},
	{"", "/api/setup/pulls", "/setup/import"},
	{"", "/api/setup/sample", "/setup/import"},
	{"", "/api/setup/fields/{object}", "/setup/objects/{object}"},
	{"POST", "/api/setup/fields", "/setup/objects/{in.object}"},
	{"", "/api/setup/fields", "/setup/objects"},
	{"DELETE", "/api/setup/objects/{object}", "/setup/bin"},
	{"", "/api/setup/objects/{object}", "/setup/objects/{object}"},
	{"POST", "/api/setup/objects", "/setup/objects/{out.name}"},
	{"", "/api/setup/rules/{object}", "/setup/objects/{object}"},
	{"", "/api/setup/rules", "/setup/objects"},
	{"", "/api/setup/access", "/setup/access"},
	{"", "/api/setup/people", "/setup/people"},
	{"", "/api/setup/company", "/setup/company"},
	{"", "/api/setup/pipelines", "/setup/pipelines"},
	{"POST", "/api/setup/flows", "/setup/flows/{out.id}"},
	{"DELETE", "/api/setup/flows/{id}", "/setup/flows"},
	{"", "/api/setup/flows/{id}", "/setup/flows/{id}"},
	{"", "/api/setup/flows", "/setup/flows"},
	{"", "/api/setup/sla", "/setup/promises"},
	{"", "/api/setup/holidays", "/setup/hours"},
	{"", "/api/setup/hours", "/setup/hours"},
	{"", "/api/setup/skills", "/setup/skills"},
	{"", "/api/setup/routing", "/setup/skills"},
	{"", "/api/setup/mailboxes", "/setup/mail"},
	{"", "/api/setup/forms", "/setup/forms"},
	{"", "/api/setup/agent", "/setup/agent"},
	{"", "/api/setup/audit", "/setup/audit"},
	{"", "/api/setup/scoring", "/setup/scoring"},
	{"DELETE", "/api/setup/webhooks/{id}", "/setup/api"},
	{"", "/api/setup/webhooks/{id}", "/setup/api?hook={id}"},
	{"", "/api/setup/webhooks", "/setup/api"},
	{"", "/api/setup/deliveries", "/setup/api"},
	{"", "/api/setup/inbound/try", "/setup/api/in"},
	{"DELETE", "/api/setup/inbound/{id}", "/setup/api/in"},
	{"", "/api/setup/inbound/{id}", "/setup/api/in?id={id}"},
	{"", "/api/setup/inbound", "/setup/api/in"},
	{"", "/api/setup/keys", "/setup/api/keys"},
	{"", "/api/setup/work", "/setup/work"},
	{"", "/api/setup/jobs", "/setup/work"},
	{"", "/api/setup/export", "/setup/export"},
	{"", "/api/me/settings", "/"},
	{"", "/api/work", "/"},
}

var hole = regexp.MustCompile(`\{([a-z_.:]+)\}`)

// pageFor is where the person sees what a request to route did, worked out from what it was
// sent and what it answered: "" when nowhere fits with every value it needs.
func (a *api) pageFor(r *http.Request, v *base.Viewer, route string, sent []byte, answer map[string]any) (string, error) {
	var in map[string]any
	json.Unmarshal(sent, &in)
	for _, p := range seenAt {
		if p.method != "" && p.method != r.Method || route != p.route && !strings.HasPrefix(route, p.route+"/") {
			continue
		}
		var failed error
		missing := false
		page := hole.ReplaceAllStringFunc(p.page, func(h string) string {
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
					value, failed = a.e.ItemPage(r.Context(), v, n)
				} else {
					value, failed = a.e.PageOf(r.Context(), v, n)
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
		return a.e.Address(page), nil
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
func (a *api) told(r *http.Request, v *base.Viewer, sent []byte, out any) (any, error) {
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
	if len(answer) == 0 {
		return map[string]string{"url": page}, nil
	}
	head, _ := json.Marshal(page)
	return json.RawMessage(append(append([]byte(`{"url":`), head...), append([]byte(","), raw[1:]...)...)), nil
}

// kept reads a request's body so it can be read again: what an agent sent names the record a
// page is about.
func kept(r *http.Request) []byte {
	raw, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(raw))
	return raw
}
