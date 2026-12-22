package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"llocal.app/kit"
	"llocal.app/kit/identity"

	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/engine"
)

// Outside systems, both ways, for whatever a company wires the CRM to: the addresses its
// flows call and each call's log, addresses that take data in, and keys for machines. A
// machine with a key calls the API at /api/v1: the same routes the screens use for records,
// with nothing to keep in step, under a prefix llocal opens to requests with no session and
// the CRM guards with its own key. What an address takes in arrives at /in/<token>, also open.
// A secret is shown once: to a person at a screen in the answer, and for one their AI agent
// made, on the page its answer's url opens, so the agent never reads it.

// machineAt are the routes a key opens under /api/v1, as they are registered under /api.
var machineAt = []string{
	"GET /api/describe", "GET /api/search", "GET /api/openapi",
	"GET /api/records/{object}", "POST /api/records/{object}", "POST /api/records/{object}/upsert", "POST /api/records/{object}/bulk",
	"GET /api/records/{object}/{id}", "PATCH /api/records/{object}/{id}", "DELETE /api/records/{object}/{id}",
	"GET /api/records/{object}/{id}/related", "GET /api/records/{object}/{id}/history",
	"GET /api/bin", "POST /api/bin/{id}/restore",
}

// Limits: a key's requests and writes a minute, and an address's arrivals a minute.
const (
	keyAsks   = 600
	keyWrites = 120
	arrivals  = 120
	arriving  = 256 << 10
)

type machineKey struct{}

// outside holds what the routes below share in memory: how much each key and address has
// asked this minute, and secrets an agent made, waiting for their one showing.
type outside struct {
	a     *api
	mu    sync.Mutex
	count map[string]*window
	shown map[string]stashed
}

type window struct {
	from time.Time
	n    int
}

type stashed struct {
	secret string
	until  time.Time
}

// allow counts one more ask against a limit a minute, and says how long to wait when it is spent.
func (o *outside) allow(what string, most int) (bool, time.Duration) {
	o.mu.Lock()
	defer o.mu.Unlock()
	now := time.Now()
	w := o.count[what]
	if w == nil || now.Sub(w.from) >= time.Minute {
		w = &window{from: now}
		o.count[what] = w
	}
	if w.n >= most {
		return false, time.Minute - now.Sub(w.from)
	}
	w.n++
	return true, 0
}

// stash keeps a secret an agent made for its one showing, at the screen its url opens, for
// half an hour; it answers the code that shows it.
func (o *outside) stash(secret string) string {
	b := make([]byte, 16)
	rand.Read(b)
	code := hex.EncodeToString(b)
	o.mu.Lock()
	defer o.mu.Unlock()
	for c, s := range o.shown {
		if time.Now().After(s.until) {
			delete(o.shown, c)
		}
	}
	o.shown[code] = stashed{secret, time.Now().Add(30 * time.Minute)}
	return code
}

// fromAgent says the request is a tool a person's AI agent called.
func fromAgent(r *http.Request) bool {
	u := kit.CurrentUser(r)
	return u != nil && u.Agent != ""
}

// secret is what answers a request that made a secret: the secret itself to a person at a
// screen; to an agent, where its person sees it once.
func (o *outside) secret(r *http.Request, id int64, field, secret, page string) map[string]any {
	if !fromAgent(r) {
		return map[string]any{"id": id, field: secret}
	}
	return map[string]any{"id": id, "url": o.a.e.Address(page + "?shown=" + o.stash(secret)),
		"said": i18n.T("shown.agent", "Made. Its {field} is shown once, on the page at url: open it for the person to copy, and never read it yourself.", "field", field).String()}
}

func integrationRoutes(app *kit.App, a *api) {
	o := &outside{a: a, count: map[string]*window{}, shown: map[string]stashed{}}
	a.outside = o
	setup := func(do func(*engine.Viewer, *http.Request) (any, error)) http.HandlerFunc { return a.as(do) }

	app.Get("/api/setup/webhooks/{id}/deliveries", setup(func(v *engine.Viewer, r *http.Request) (any, error) {
		return a.e.Deliveries(r.Context(), v, id(r), query(r, "before"), int(query(r, "limit")))
	}))
	app.Post("/api/setup/webhooks/{id}/start", setup(func(v *engine.Viewer, r *http.Request) (any, error) {
		return nil, a.e.StartWebhook(r.Context(), v, id(r))
	}))
	app.Post("/api/setup/webhooks/{id}/changes", setup(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Objects []string `json:"objects"`
		}
		if err := sent(r, &in); err != nil {
			return nil, err
		}
		flows, err := a.e.SendChanges(r.Context(), v, id(r), in.Objects)
		return map[string]any{"flows": flows}, err
	}))
	app.Post("/api/setup/deliveries/{id}/resend", setup(func(v *engine.Viewer, r *http.Request) (any, error) {
		return nil, a.e.ResendDelivery(r.Context(), v, id(r))
	}))

	app.Get("/api/setup/inbound", setup(func(v *engine.Viewer, r *http.Request) (any, error) { return a.e.Inbounds(r.Context(), v) }))
	app.Post("/api/setup/inbound", setup(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in engine.InboundSpec
		if err := sent(r, &in); err != nil {
			return nil, err
		}
		in.ID = 0
		made, address, err := a.e.SaveInbound(r.Context(), v, in)
		if err != nil {
			return nil, err
		}
		return o.secret(r, made, "address", address, "/setup/api/in"), nil
	}))
	app.Put("/api/setup/inbound/{id}", setup(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in engine.InboundSpec
		if err := sent(r, &in); err != nil {
			return nil, err
		}
		in.ID = id(r)
		_, _, err := a.e.SaveInbound(r.Context(), v, in)
		return map[string]int64{"id": in.ID}, err
	}))
	app.Delete("/api/setup/inbound/{id}", setup(func(v *engine.Viewer, r *http.Request) (any, error) {
		return nil, a.e.RemoveInbound(r.Context(), v, id(r))
	}))
	app.Post("/api/setup/inbound/{id}/address", setup(func(v *engine.Viewer, r *http.Request) (any, error) {
		address, err := a.e.NewInboundAddress(r.Context(), v, id(r))
		if err != nil {
			return nil, err
		}
		return o.secret(r, id(r), "address", address, "/setup/api/in"), nil
	}))
	app.Get("/api/setup/inbound/{id}/log", setup(func(v *engine.Viewer, r *http.Request) (any, error) {
		return a.e.InboundLog(r.Context(), v, id(r), query(r, "before"), int(query(r, "limit")))
	}))
	app.Post("/api/setup/inbound/try", setup(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			engine.InboundSpec
			Sample json.RawMessage `json:"sample"`
		}
		if err := sent(r, &in); err != nil {
			return nil, err
		}
		return a.e.TryInbound(r.Context(), v, in.InboundSpec, in.Sample)
	}))

	app.Get("/api/setup/keys", setup(func(v *engine.Viewer, r *http.Request) (any, error) { return a.e.Keys(r.Context(), v) }))
	app.Post("/api/setup/keys", setup(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Name string `json:"name"`
			Role string `json:"role"`
		}
		if err := sent(r, &in); err != nil {
			return nil, err
		}
		made, key, err := a.e.MakeKey(r.Context(), v, in.Name, in.Role)
		if err != nil {
			return nil, err
		}
		out := o.secret(r, made, "key", key, "/setup/api/keys")
		out["api"] = a.e.Address("/api/v1")
		return out, nil
	}))
	app.Delete("/api/setup/keys/{id}", setup(func(v *engine.Viewer, r *http.Request) (any, error) {
		return nil, a.e.RevokeKey(r.Context(), v, id(r))
	}))
	// A secret an agent made, shown once to its person at the screen its answer's url opened.
	app.Post("/api/setup/shown/{code}", setup(func(v *engine.Viewer, r *http.Request) (any, error) {
		if err := engineAdmin(v); err != nil || fromAgent(r) {
			return nil, cmpErr(err, refusing(http.StatusForbidden, i18n.T("shown.screen", "A secret is shown at a screen, never to an agent.")))
		}
		o.mu.Lock()
		s, ok := o.shown[r.PathValue("code")]
		delete(o.shown, r.PathValue("code"))
		o.mu.Unlock()
		if !ok || time.Now().After(s.until) {
			return nil, refusing(http.StatusGone, i18n.T("shown.gone", "It was shown already, or half an hour passed: make a new one."))
		}
		return map[string]string{"secret": s.secret, "api": a.e.Address("/api/v1")}, nil
	}))

	app.Post("/api/records/{object}/upsert", a.as(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Key    string         `json:"key"`
			Values map[string]any `json:"values"`
		}
		if err := sent(r, &in); err != nil {
			return nil, err
		}
		made, outcome, err := a.e.Upsert(r.Context(), v, r.PathValue("object"), in.Key, in.Values)
		if err != nil {
			return nil, err
		}
		record, err := a.e.Get(r.Context(), v, r.PathValue("object"), made, nil)
		if err == nil {
			record["outcome"] = outcome
		}
		return record, err
	}))
	app.Get("/api/openapi", a.as(a.openAPI))

	app.Post("/in/{token}", func(w http.ResponseWriter, r *http.Request) {
		token := r.PathValue("token")
		if ok, wait := o.allow("in:"+token, arrivals); !ok {
			w.Header().Set("Retry-After", seconds(wait))
			http.Error(w, i18n.T("inbound.busy", "This address took {n} posts in the last minute, the most it takes: send again in a minute.", "n", arrivals).String(), http.StatusTooManyRequests)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, arriving))
		if err != nil {
			http.Error(w, i18n.T("inbound.large", "Send 256 KB at most at once.").String(), http.StatusRequestEntityTooLarge)
			return
		}
		took, err := a.e.Receive(r.Context(), token, r.Header.Get("Content-Type"), r.Header.Get, body)
		var refusal *engine.Error
		switch {
		case errors.As(err, &refusal):
			http.Error(w, refusal.Error(), refusal.Status)
		case err != nil:
			failed(w, r, err, false)
		case len(took) == 1 && took[0].Outcome == "refused" && !strings.HasPrefix(strings.TrimSpace(string(body)), "["):
			http.Error(w, took[0].Said, http.StatusBadRequest)
		case strings.HasPrefix(strings.TrimSpace(string(body)), "["):
			kit.JSON(w, http.StatusOK, map[string]any{"records": took})
		default:
			kit.JSON(w, http.StatusOK, took[0])
		}
	})

	app.HandleFunc("/api/v1/*", func(w http.ResponseWriter, r *http.Request) {
		key, bearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !bearer {
			w.Header().Set("WWW-Authenticate", `Bearer realm="crm"`)
			http.Error(w, i18n.T("key.none_sent", "Send a key from Setup’s API and webhooks as Authorization: Bearer <key>.").String(), http.StatusUnauthorized)
			return
		}
		v, keyID, err := a.e.Holder(r.Context(), strings.TrimSpace(key))
		var refusal *engine.Error
		switch {
		case errors.As(err, &refusal):
			w.Header().Set("WWW-Authenticate", `Bearer realm="crm", error="invalid_token"`)
			http.Error(w, refusal.Error(), refusal.Status)
			return
		case err != nil:
			failed(w, r, err, false)
			return
		}
		path := "/api" + strings.TrimPrefix(r.URL.Path, "/api/v1")
		if !opens(r.Method, path) {
			http.Error(w, i18n.T("key.no_route", "The API has no such route: /api/v1/openapi lists them.").String(), http.StatusNotFound)
			return
		}
		limit, writes := keyAsks, r.Method != http.MethodGet
		if ok, wait := o.allow("key:"+strconv.FormatInt(keyID, 10), limit); !ok || writes && !func() bool { ok, wait = o.allow("key-w:"+strconv.FormatInt(keyID, 10), keyWrites); return ok }() {
			w.Header().Set("Retry-After", seconds(wait))
			http.Error(w, i18n.T("key.busy", "This key asked more than it may in a minute: {asks} requests, {writes} of them changes. Wait, then send again.", "asks", keyAsks, "writes", keyWrites).String(), http.StatusTooManyRequests)
			return
		}
		in := r.Clone(context.WithValue(context.WithValue(r.Context(), chi.RouteCtxKey, nil), machineKey{}, v))
		in.URL.Path, in.URL.RawPath = path, ""
		in.RequestURI = in.URL.RequestURI()
		// Only the key says who this is: a person's session that came along is no part of it.
		in.Header.Del(identity.Header)
		app.ServeHTTP(w, in)
	})
	integrationTools(app)
}

// opens says a key opens a route: one of machineAt.
func opens(method, path string) bool {
	for _, route := range machineAt {
		m, pattern, _ := strings.Cut(route, " ")
		if m == method && fits(pattern, path) {
			return true
		}
	}
	return false
}

// fits says a path is one a pattern with {names} in it makes.
func fits(pattern, path string) bool {
	want, got := strings.Split(pattern, "/"), strings.Split(path, "/")
	if len(want) != len(got) {
		return false
	}
	for i := range want {
		if want[i] != got[i] && !(strings.HasPrefix(want[i], "{") && got[i] != "" && got[i] != "." && got[i] != "..") {
			return false
		}
	}
	return true
}

func query(r *http.Request, name string) int64 {
	n, _ := strconv.ParseInt(r.URL.Query().Get(name), 10, 64)
	return n
}

func seconds(d time.Duration) string { return strconv.Itoa(int(d.Seconds()) + 1) }

func engineAdmin(v *engine.Viewer) error {
	if v == nil || !v.Admin {
		return refusing(http.StatusForbidden, i18n.T("shown.admin", "Only an Admin sees a secret Setup made."))
	}
	return nil
}

const inboundShape = `object is what it makes or changes, from describe_crm. mode is create (always make one), update (change the record key_field finds, or refuse) or upsert (change it, or make one when none is found). ` +
	`key_field is what finds that record: an email field, a unique field, id (the CRM's own) or outside_id (an id from the sending system, which the address remembers). ` +
	`mapping is each field it writes, {"field": "email", "from": "data.email"} (a path in what arrives, items.0.sku for a list's first) or {"field": "lead_source", "value": "Zapier"} ` +
	`(a value it always gets); a key_field of id or outside_id is mapped like a field. Values are read as an import reads them: 12.50 is money, "yes" a checkbox, most ways of writing a date. ` +
	`role is the CRM role whose access it writes with (admin, manager, sales, support, viewer). signature_header and secret, when the sender signs what it posts: ` +
	`the header it signs in, holding HMAC-SHA256 of the body keyed with the secret, in hex or base64, with or without sha256= before it. The records it makes are owned by the Admin who made it unless mapped.`

func integrationTools(app *kit.App) {
	app.Tool("GET /api/setup/webhooks", kit.Tool{Name: "list_call_addresses", Title: "List the addresses flows call",
		Description: "For an Admin: the addresses outside the CRM a flow's Call step sends records to (webhooks out), each with its id, name, where it goes (scheme and host only), " +
			"how many flows call it, its last call and how it ended, whether it is paused after failing for a day, and how many calls wait to be tried again. It changes nothing."})
	app.Tool("POST /api/setup/webhooks", kit.Tool{Name: "make_call_address", Title: "Add an address flows call",
		Description: "For an Admin: keeps an address outside the CRM that flows may call with a record as JSON, signed with a secret made for it. Many services' hook addresses are themselves secrets: " +
			"one that is never goes in this tool's arguments; the person pastes it into Setup's API and webhooks, New address, instead. The signing secret is never in the answer: " +
			"the answer's url opens the page that shows it once, for the person to copy into the other system. Then send_changes, or a flow's call step, sends it records. Ask the person first.",
		Input: args("name string: what it is called, like Zapier: new deals", "url string: its whole https address, like https://hooks.zapier.com/hooks/catch/1/abc; a public address only")})
	app.Tool("DELETE /api/setup/webhooks/{id}", kit.Tool{Name: "remove_call_address", Title: "Remove an address flows call",
		Description: "For an Admin: stops an address being called; a flow step that calls it then fails with a sentence. Ask the person first.",
		Input:       args("id integer: the address's id, from list_call_addresses")})
	app.Tool("POST /api/setup/webhooks/{id}/changes", kit.Tool{Name: "send_changes", Title: "Send every change of some objects to an address",
		Description: "For an Admin: makes, for each object, a flow switched on that sends every change of its records (made, changed, deleted or restored) to the address, each call saying " +
			"which in event and, for a change, each field before and after: a webhook subscription. An object that already has one keeps it. Answers the flows' ids and url. Ask the person first.",
		Input: args("id integer: the address's id, from list_call_addresses", "objects strings: the objects' names, from describe_crm")})
	app.Tool("GET /api/setup/webhooks/{id}/deliveries", kit.Tool{Name: "call_log", Title: "Read an address's calls",
		Description: "For an Admin: an address's calls, newest first: when, the flow that sent it and its record, how it stands (sent: it answered with a success; waiting: tried again by itself, " +
			"next at next_at; held: the address is paused; failed: refused for good or given up after a day), its tries and the last answer's status and sentence. It changes nothing.",
		Input: args("id integer: the address's id", "before? integer: a call's id, for those before it", "limit? integer: how many, 100 at most")})
	app.Tool("POST /api/setup/deliveries/{id}/resend", kit.Tool{Name: "resend_call", Title: "Send a call again",
		Description: "For an Admin: tries a call again now, with the same X-CRM-Delivery, whatever it came to. Not while its address is paused: start it again first.",
		Input:       args("id integer: the call's id, from call_log")})
	app.Tool("POST /api/setup/webhooks/{id}/start", kit.Tool{Name: "start_call_address", Title: "Start a paused address again",
		Description: "For an Admin: starts an address that was paused after failing for a day; what was held for it is sent now. Ask the person first.",
		Input:       args("id integer: the address's id")})

	app.Tool("GET /api/setup/inbound", kit.Tool{Name: "list_inbound", Title: "List the addresses that take data in",
		Description: "For an Admin: the addresses that take data in (webhooks in), each with its id, name, the object it writes, how (create, update or upsert, and the field that finds a record), " +
			"its mapping, the role it writes with, whether it checks a signature, when something last arrived, and what arrived in the last day (made, changed, refused). Never the address itself. It changes nothing."})
	app.Tool("POST /api/setup/inbound/try", kit.Tool{Name: "try_inbound", Title: "Try an address that takes data in on a sample",
		Description: "For an Admin, before making one: what a sample of what the sender posts would write, field by field as it would be kept, and whether it would make a record, change one " +
			"(named) or be refused and why, through the same checks; it keeps nothing. " + inboundShape,
		Input: args("name string", "object string", "mode string", "key_field? string", "mapping objects", "role string", "signature_header? string", "sample object: one post as the sender sends it")})
	app.Tool("POST /api/setup/inbound", kit.Tool{Name: "make_inbound", Title: "Make an address that takes data in",
		Description: "For an Admin: makes an address anything outside (a form, Zapier, Make, n8n, the company's own code) can post JSON to, one record or a list of up to 100, which it writes " +
			"as the mapping says, through the CRM's access, rules, duplicate rules and flows, marked in history as Inbound: <name>. Try it with try_inbound first. The address carries a secret token, " +
			"so it is never in the answer: the answer's url opens the page that shows it once, for the person to copy into the sender. " + inboundShape + " Ask the person first.",
		Input: args("name string", "object string", "mode string", "key_field? string", "mapping objects", "role string", "signature_header? string", "secret? string: the secret the sender signs with")})
	app.Tool("PUT /api/setup/inbound/{id}", kit.Tool{Name: "change_inbound", Title: "Change an address that takes data in",
		Description: "For an Admin: changes an address's settings; its address stays the same. Leave secret out to keep the one kept; an empty signature_header stops checking. " + inboundShape + " Ask the person first.",
		Input:       args("id integer: the address's id, from list_inbound", "name string", "object string", "mode string", "key_field? string", "mapping objects", "role string", "signature_header? string", "secret? string")})
	app.Tool("DELETE /api/setup/inbound/{id}", kit.Tool{Name: "remove_inbound", Title: "Remove an address that takes data in",
		Description: "For an Admin: removes an address and its log; what posts to it is refused from then on. Ask the person first.",
		Input:       args("id integer: the address's id")})
	app.Tool("POST /api/setup/inbound/{id}/address", kit.Tool{Name: "new_inbound_address", Title: "Give an address that takes data in a new address",
		Description: "For an Admin: a new address in place of the old, which stops at once, for when the old one may have leaked. The answer's url shows it once. Ask the person first.",
		Input:       args("id integer: the address's id")})
	app.Tool("GET /api/setup/inbound/{id}/log", kit.Tool{Name: "inbound_log", Title: "Read what arrived at an address",
		Description: "For an Admin: what arrived at an address, newest first, a line a record: made or changed (with the record), or refused and why in plain words, and what arrived (its first 4 KB). It changes nothing.",
		Input:       args("id integer: the address's id", "before? integer: a line's id, for those before it", "limit? integer: how many, 100 at most")})

	app.Tool("GET /api/setup/keys", kit.Tool{Name: "list_keys", Title: "List the keys for machines",
		Description: "For an Admin: the keys machines call the CRM's API with, each with its id, the machine's name, its role, its last four characters, who made it and when it was last used. Never a key. It changes nothing."})
	app.Tool("POST /api/setup/keys", kit.Tool{Name: "make_key", Title: "Make a key for a machine",
		Description: "For an Admin: makes a key for a named machine (Zapier, a warehouse system, the company's own code) with one of the CRM's roles: with it the machine calls the API at " +
			"<the CRM's address>/api/v1, as Authorization: Bearer <key>, with that role's access, its changes to fields that keep history marked there as API: <name>. The key is never in the answer: the answer's url opens " +
			"the page that shows it once, for the person to copy into the machine. Ask the person first.",
		Input: args("name string: the machine that uses it", "role string: admin, manager, sales, support or viewer: the least that does the job")})
	app.Tool("DELETE /api/setup/keys/{id}", kit.Tool{Name: "revoke_key", Title: "Revoke a key",
		Description: "For an Admin: stops a key at once. Ask the person first.", Input: args("id integer: the key's id, from list_keys")})

	app.Tool("POST /api/records/{object}/upsert", kit.Tool{Name: "upsert_record", Title: "Change the record a key finds, or make one",
		Description: "Finds the record of the object whose key field holds the value values give it (an email, a unique field, or id), and changes it; or makes one when none does. " +
			"Answers the record, with outcome made or changed. Refused when more than one record has the value. Ask the person before making records they did not ask for.",
		Input: args(object, "key string: the field that finds the record: an email field, a unique field, or id", values)})
}
