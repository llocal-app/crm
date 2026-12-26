package app

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"

	"llocal.app/kit"
	"llocal.app/kit/identity"
)

var machineAt = []string{
	"GET /api/describe", "GET /api/search", "GET /api/cards", "GET /api/openapi",
	"GET /api/records/{object}", "POST /api/records/{object}", "POST /api/records/{object}/upsert", "POST /api/records/{object}/bulk",
	"GET /api/records/{object}/{id}", "PATCH /api/records/{object}/{id}", "DELETE /api/records/{object}/{id}",
	"GET /api/records/{object}/{id}/related", "GET /api/records/{object}/{id}/history",
	"GET /api/bin", "POST /api/bin/{id}/restore",
}

const (
	KeyAsks   = 600
	KeyWrites = 120
	Arrivals  = 120
	Arriving  = 256 << 10
)

type machineKey struct{}

// limits hold what is counted for a minute, and forget it after: countsMost at once, so that nobody fills the memory with names.
type limits struct {
	mu    sync.Mutex
	swept time.Time
	count map[string]*window
	shown map[string]stashed
}

func newLimits() *limits { return &limits{count: map[string]*window{}, shown: map[string]stashed{}} }

const countsMost = 10_000

type window struct {
	from time.Time
	n    int
}

type stashed struct {
	secret string
	until  time.Time
}

func (o *limits) allow(what string, most int) (bool, time.Duration) {
	o.mu.Lock()
	defer o.mu.Unlock()
	now := time.Now()
	if now.Sub(o.swept) >= time.Minute {
		o.swept = now
		maps.DeleteFunc(o.count, func(_ string, w *window) bool { return now.Sub(w.from) >= time.Minute })
	}
	w := o.count[what]
	if w == nil && len(o.count) >= countsMost {
		return false, time.Minute - now.Sub(o.swept)
	} else if w == nil || now.Sub(w.from) >= time.Minute {
		w = &window{from: now}
		o.count[what] = w
	}
	if w.n >= most {
		return false, time.Minute - now.Sub(w.from)
	}
	w.n++
	return true, 0
}

func (o *limits) stash(secret string) string {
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

func fromAgent(r *http.Request) bool {
	u := kit.CurrentUser(r)
	return u != nil && u.Agent != ""
}

func (a *App) secret(r *http.Request, id int64, field, secret, page string) map[string]any {
	if !fromAgent(r) {
		return map[string]any{"id": id, field: secret}
	}
	return map[string]any{"id": id, "url": a.E.Address(page + "?shown=" + a.limits.stash(secret)),
		"said": i18n.T("shown.agent", "Made. Its {field} is shown once, on the page at url: open it for the person to copy, and never read it yourself.", "field", field).String()}
}

func (a *App) integrationRoutes(on shared) {
	o := a.limits

	on.Get("/api/setup/webhooks/{id}/deliveries", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return a.E.Deliveries(r.Context(), v, ID(r), Query(r, "before"), int(Query(r, "limit")))
	}))
	on.Post("/api/setup/webhooks/{id}/start", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return nil, a.E.StartWebhook(r.Context(), v, ID(r))
	}))
	on.Put("/api/setup/webhooks/{id}/headers", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Headers []engine.CallHeader `json:"headers"`
		}
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		return nil, a.E.SetCallHeaders(r.Context(), v, ID(r), in.Headers)
	}))
	on.Post("/api/setup/webhooks/{id}/changes", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Objects []string `json:"objects"`
		}
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		flows, err := a.E.SendChanges(r.Context(), v, ID(r), in.Objects)
		return map[string]any{"flows": flows}, err
	}))
	on.Post("/api/setup/deliveries/{id}/resend", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return nil, a.E.ResendDelivery(r.Context(), v, ID(r))
	}))

	on.Get("/api/setup/inbound", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.Inbounds(r.Context(), v) }))
	on.Post("/api/setup/inbound", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in engine.InboundSpec
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		in.ID = 0
		made, address, err := a.E.SaveInbound(r.Context(), v, in)
		if err != nil {
			return nil, err
		}
		return a.secret(r, made, "address", address, "/setup/api/in"), nil
	}))
	on.Put("/api/setup/inbound/{id}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in engine.InboundSpec
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		in.ID = ID(r)
		_, _, err := a.E.SaveInbound(r.Context(), v, in)
		return map[string]int64{"id": in.ID}, err
	}))
	on.Delete("/api/setup/inbound/{id}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return nil, a.E.RemoveInbound(r.Context(), v, ID(r))
	}))
	on.Post("/api/setup/inbound/{id}/address", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		address, err := a.E.NewInboundAddress(r.Context(), v, ID(r))
		if err != nil {
			return nil, err
		}
		return a.secret(r, ID(r), "address", address, "/setup/api/in"), nil
	}))
	on.Get("/api/setup/inbound/{id}/log", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return a.E.InboundLog(r.Context(), v, ID(r), Query(r, "before"), int(Query(r, "limit")))
	}))
	on.Post("/api/setup/inbound/try", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			engine.InboundSpec
			Sample json.RawMessage `json:"sample"`
		}
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		return a.E.TryInbound(r.Context(), v, in.InboundSpec, in.Sample)
	}))

	on.Get("/api/setup/keys", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.E.Keys(r.Context(), v) }))
	on.Post("/api/setup/keys", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Name string `json:"name"`
			Role string `json:"role"`
		}
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		made, key, err := a.E.MakeKey(r.Context(), v, in.Name, in.Role)
		if err != nil {
			return nil, err
		}
		out := a.secret(r, made, "key", key, "/setup/api/keys")
		out["api"] = a.E.Address("/api/v1")
		return out, nil
	}))
	on.Delete("/api/setup/keys/{id}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return nil, a.E.RevokeKey(r.Context(), v, ID(r))
	}))
	on.Post("/api/setup/shown/{code}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		if err := admin(v); err != nil || fromAgent(r) {
			return nil, cmp.Or[error](err, engine.Refusing(http.StatusForbidden, i18n.T("shown.screen", "A secret is shown at a screen, never to an agent.")))
		}
		o.mu.Lock()
		s, ok := o.shown[r.PathValue("code")]
		delete(o.shown, r.PathValue("code"))
		o.mu.Unlock()
		if !ok || time.Now().After(s.until) {
			return nil, engine.Refusing(http.StatusGone, i18n.T("shown.gone", "It was shown already, or half an hour passed: make a new one."))
		}
		return map[string]string{"secret": s.secret, "api": a.E.Address("/api/v1")}, nil
	}))

	on.Post("/api/records/{object}/upsert", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		var in struct {
			Key    string         `json:"key"`
			Values map[string]any `json:"values"`
		}
		if err := Sent(r, &in); err != nil {
			return nil, err
		}
		made, outcome, err := a.E.Upsert(r.Context(), v, r.PathValue("object"), in.Key, in.Values)
		if err != nil {
			return nil, err
		}
		record, err := a.E.Get(r.Context(), v, r.PathValue("object"), made, nil)
		if err == nil {
			record["outcome"] = outcome
		}
		return record, err
	}))
	on.Get("/api/openapi", a.As(a.openAPI))
	a.machineRoutes()

	on.Post("/in/{token}", func(w http.ResponseWriter, r *http.Request) {
		token := r.PathValue("token")
		var refusal *engine.Error
		if err := a.E.Arrives(r.Context(), token); errors.As(err, &refusal) {
			http.Error(w, refusal.Error(), refusal.Status)
			return
		} else if err != nil {
			Failed(w, r, err, false)
			return
		}
		if ok, wait := o.allow("in:"+token, Arrivals); !ok {
			w.Header().Set("Retry-After", seconds(wait))
			http.Error(w, i18n.T("inbound.busy", "This address took {n} posts in the last minute, the most it takes: send again in a minute.", "n", Arrivals).String(), http.StatusTooManyRequests)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, Arriving))
		if err != nil {
			http.Error(w, i18n.T("inbound.large", "Send 256 KB at most at once.").String(), http.StatusRequestEntityTooLarge)
			return
		}
		took, err := a.E.Receive(r.Context(), token, r.Header.Get("Content-Type"), r.Header.Get, body)
		switch {
		case errors.As(err, &refusal):
			http.Error(w, refusal.Error(), refusal.Status)
		case err != nil:
			Failed(w, r, err, false)
		case len(took) == 1 && took[0].Outcome == "refused" && !strings.HasPrefix(strings.TrimSpace(string(body)), "["):
			http.Error(w, took[0].Said, http.StatusBadRequest)
		case strings.HasPrefix(strings.TrimSpace(string(body)), "["):
			kit.JSON(w, http.StatusOK, map[string]any{"records": took})
		default:
			kit.JSON(w, http.StatusOK, took[0])
		}
	})

	a.HandleFunc("/api/v1/*", func(w http.ResponseWriter, r *http.Request) {
		key, bearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !bearer {
			key = ""
		}
		v, err := a.Keyed(w, r, strings.TrimSpace(key), r.Method != http.MethodGet)
		path := "/api" + strings.TrimPrefix(r.URL.Path, "/api/v1")
		if err == nil && !a.forMachines(r.Method, path) {
			err = engine.Refusing(http.StatusNotFound, i18n.T("key.no_route", "The API has no such route: /api/v1/openapi lists them."))
		}
		var refusal *engine.Error
		if errors.As(err, &refusal) {
			http.Error(w, refusal.Error(), refusal.Status)
			return
		} else if err != nil {
			Failed(w, r, err, false)
			return
		}
		in := r.Clone(context.WithValue(context.WithValue(r.Context(), chi.RouteCtxKey, nil), machineKey{}, v))
		in.URL.Path, in.URL.RawPath = path, ""
		in.RequestURI = in.URL.RequestURI()
		in.Header.Del(identity.Header)
		a.ServeHTTP(w, in)
	})
	a.integrationTools(on)
}

// Keyed is the machine a key stands for, held to what one key may ask in a minute. Only the key says who this is: a person's
// session that came along is no part of it.
func (a *App) Keyed(w http.ResponseWriter, r *http.Request, key string, writes bool) (*engine.Viewer, error) {
	if key == "" {
		w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer realm=%q`, a.Name))
		return nil, engine.Refusing(http.StatusUnauthorized, i18n.T("key.none_sent", "Send a key from Setup’s API and webhooks as Authorization: Bearer <key>."))
	}
	v, id, err := a.E.Holder(r.Context(), key)
	if engine.TurnedDown(err) {
		w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer realm=%q, error="invalid_token"`, a.Name))
	}
	if err != nil {
		return nil, err
	}
	ok, wait := a.limits.allow(fmt.Sprint("key:", id), KeyAsks)
	if ok && writes {
		ok, wait = a.limits.allow(fmt.Sprint("key-w:", id), KeyWrites)
	}
	if !ok {
		w.Header().Set("Retry-After", seconds(wait))
		return nil, engine.Refusing(http.StatusTooManyRequests, i18n.T("key.busy", "This key asked more than it may in a minute: {asks} requests, {writes} of them changes. Wait, then send again.", "asks", KeyAsks, "writes", KeyWrites))
	}
	return v, nil
}

// Machines are routes a key may call too, each described by the tool on it.
func (a *App) Machines(routes ...string) { a.machines = append(a.machines, routes...) }

// Machine is one that is no tool, with what it would say as one. What an argument of the type binary holds is the whole body.
func (a *App) Machine(route string, t kit.Tool) {
	a.machines, a.toolOf[route] = append(a.machines, route), a.worded(t)
}

const uploading = "a file over 8 MB, or on a poor line, goes a piece at a time: start_upload, then send_piece from where it is until the answer has file"

func (a *App) machineRoutes() {
	a.Machines("GET /api/dashboards", "GET /api/dashboards/{id}", "GET /api/gadgets/{kind}", "GET /api/reports", "GET /api/reports/run", "GET /api/setup/audit",
		"GET /api/shared", "GET /api/shared/{kind}/{id}", "PUT /api/shared/{kind}/{id}")
	file, upload := "id integer: the file's id, from list_files", "id string: the upload's id, from start_upload"
	a.Machine("GET /api/reports/{id}", kit.Tool{Name: "get_report", Title: "Read a saved report", Description: "A saved report: its name, folder, definition and whom it is shared with. run_report has its figures.", Input: Args("id integer: the report's id, from list_reports")})
	a.Machine("GET /api/records/{object}/{id}/files", kit.Tool{Name: "list_files", Title: "List a record's files",
		Description: "The files on a record, newest first, each with its id, name, size in bytes, type, when it came and who added it.", Input: Args(Object, Record)})
	a.Machine("POST /api/records/{object}/{id}/files", kit.Tool{Name: "attach_file", Title: "Attach a file",
		Description: "Puts a file on a record: the body is the file itself. 50 MB at most in one request, and no more than the company lets a file be; " + uploading + ".",
		Input:       Args(Object, Record, "name string: what the file is called", "file binary: the file")})
	a.Machine("GET /api/files/{id}", kit.Tool{Name: "get_file", Title: "Fetch a file", Description: "The file itself. Range is answered.", Input: Args(file)})
	a.Machine("DELETE /api/files/{id}", kit.Tool{Name: "remove_file", Title: "Remove a file", Description: "Takes a file off its record, for good.", Input: Args(file)})
	a.Machine("POST /api/records/{object}/{id}/uploads", kit.Tool{Name: "start_upload", Title: "Begin a file that comes in pieces",
		Description: "Answers the upload's id and received_bytes, or why the file isn't taken before any of it is sent. One that isn't finished is kept for a day.",
		Input:       Args(Object, Record, "name string: what the file is called", "total_bytes integer: its size", "mark? string: your own name for this very file: begun again with the same one, it goes on where it was")})
	a.Machine("PUT /api/uploads/{id}", kit.Tool{Name: "send_piece", Title: "Send the next piece of a file",
		Description: "The body is the bytes from offset on, 32 MB at most. What came of one that was cut off is kept. The answer has received_bytes, where the next begins, and file once it is whole; 409 says it is elsewhere.",
		Input:       Args(upload, "offset integer: where the piece begins", "file binary: the bytes")})
	a.Machine("GET /api/uploads/{id}", kit.Tool{Name: "get_upload", Title: "Read how far an upload is", Description: "received_bytes, total_bytes, and file once it is whole.", Input: Args(upload)})
	a.Machine("DELETE /api/uploads/{id}", kit.Tool{Name: "drop_upload", Title: "Give up an upload", Description: "Throws away what came of it.", Input: Args(upload)})
	person := "person integer: the colleague's number"
	a.Machine("GET /api/records/{object}/{id}/followers", kit.Tool{Name: "list_followers", Title: "List who follows a record", Description: "The colleagues who hear of a record's changes, as far as the key may read them.", Input: Args(Object, Record)})
	a.Machine("POST /api/records/{object}/{id}/followers/{person}", kit.Tool{Name: "add_follower", Title: "Have someone follow a record", Description: "From then on they hear of its changes. They must be able to read it.", Input: Args(Object, Record, person)})
	a.Machine("DELETE /api/records/{object}/{id}/followers/{person}", kit.Tool{Name: "remove_follower", Title: "Have someone stop following a record", Description: "They hear of it no more.", Input: Args(Object, Record, person)})
}

// Across is how a linked app's flows are told of a tool, where that is less than an agent is: its title, and what it takes.
func (a *App) Across(route, title string, takes json.RawMessage) {
	if a.across == nil {
		a.across = map[string]kit.Tool{}
	}
	a.across[route] = kit.Tool{Title: title, Input: takes}
}

func (a *App) forMachines(method, path string) bool {
	return isAmong(machineAt, method, path) || isAmong(a.machines, method, path)
}

func isAmong(routes []string, method, path string) bool {
	return slices.ContainsFunc(routes, func(route string) bool {
		m, pattern, _ := strings.Cut(route, " ")
		return m == method && fits(pattern, path)
	})
}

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

func admin(v *engine.Viewer) error {
	if v == nil || !v.Admin {
		return engine.Refusing(http.StatusForbidden, i18n.T("shown.admin", "Only an Admin sees a secret Setup made."))
	}
	return nil
}

const inboundShape = `object is what it makes or changes, from describe_{name}. mode is create (always make one), update (change the record key_field finds, or refuse) or upsert (change it, or make one when none is found). ` +
	`key_field is what finds that record: an email field, a unique field, id ({app}'s own) or outside_id (an id from the sending system, which the address remembers). ` +
	`mapping is each field it writes, {"field": "email", "from": "data.email"} (a path in what arrives, items.0.sku for a list's first) or {"field": "source", "value": "Zapier"} ` +
	`(a value it always gets); a key_field of id or outside_id is mapped like a field. Values are read as an import reads them: 12.50 is money, "yes" a checkbox, most ways of writing a date. ` +
	`role is the one whose access it writes with ({roles}). signature_header and secret, when the sender signs what it posts: ` +
	`the header it signs in, holding HMAC-SHA256 of the body keyed with the secret, in hex or base64, with or without sha256= before it. The records it makes are owned by the Admin who made it unless mapped.`

func (a *App) integrationTools(on shared) {
	on.Tool("GET /api/setup/webhooks", kit.Tool{Name: "list_call_addresses", Title: "List the addresses flows call",
		Description: "For an Admin: the addresses outside {app} a flow's Call step sends records to (webhooks out), each with its id, name, where it goes (scheme and host only), " +
			"how many flows call it, its last call and how it ended, whether it is paused after failing for a day, and how many calls wait to be tried again. It changes nothing."})
	on.Tool("POST /api/setup/webhooks", kit.Tool{Name: "make_call_address", Title: "Add an address flows call",
		Description: "For an Admin: keeps an address outside {app} that flows may call with a record as JSON, signed with a secret made for it. Many services' hook addresses are themselves secrets: " +
			"one that is never goes in this tool's arguments; the person pastes it into Setup's API and webhooks, New address, instead. The signing secret is never in the answer: " +
			"the answer's url opens the page that shows it once, for the person to copy into the other system. Then send_changes, or a flow's call step, sends it records. Ask the person first.",
		Input: Args("name string: what it is called, like Zapier: new records", "url string: its whole https address, like https://hooks.zapier.com/hooks/catch/1/abc; a public address only")})
	on.Tool("DELETE /api/setup/webhooks/{id}", kit.Tool{Name: "remove_call_address", Title: "Remove an address flows call",
		Description: "For an Admin: stops an address being called; a flow step that calls it then fails with a sentence. Ask the person first.",
		Input:       Args("id integer: the address's id, from list_call_addresses")})
	on.Tool("POST /api/setup/webhooks/{id}/changes", kit.Tool{Name: "send_changes", Title: "Send every change of some objects to an address",
		Description: "For an Admin: makes, for each object, a flow switched on that sends every change of its records (made, changed, deleted or restored) to the address, each call saying " +
			"which in event and, for a change, each field before and after: a webhook subscription. An object that already has one keeps it. Answers the flows' ids and url. Ask the person first.",
		Input: Args("id integer: the address's id, from list_call_addresses", "objects strings: the objects' names, from describe_{name}")})
	on.Tool("GET /api/setup/webhooks/{id}/deliveries", kit.Tool{Name: "call_log", Title: "Read an address's calls",
		Description: "For an Admin: an address's calls, newest first: when, the flow that sent it and its record, how it stands (sent: it answered with a success; waiting: tried again by itself, " +
			"next at next_at; held: the address is paused; failed: refused for good or given up after a day), its tries and the last answer's status and sentence. It changes nothing.",
		Input: Args("id integer: the address's id", "before? integer: a call's id, for those before it", "limit? integer: how many, 100 at most")})
	on.Tool("POST /api/setup/deliveries/{id}/resend", kit.Tool{Name: "resend_call", Title: "Send a call again",
		Description: "For an Admin: tries a call again now, with the same id in its Delivery header, whatever it came to. Not while its address is paused: start it again first.",
		Input:       Args("id integer: the call's id, from call_log")})
	on.Tool("POST /api/setup/webhooks/{id}/start", kit.Tool{Name: "start_call_address", Title: "Start a paused address again",
		Description: "For an Admin: starts an address that was paused after failing for a day; what was held for it is sent now. Ask the person first.",
		Input:       Args("id integer: the address's id")})

	on.Tool("GET /api/setup/inbound", kit.Tool{Name: "list_inbound", Title: "List the addresses that take data in",
		Description: "For an Admin: the addresses that take data in (webhooks in), each with its id, name, the object it writes, how (create, update or upsert, and the field that finds a record), " +
			"its mapping, the role it writes with, whether it checks a signature, when something last arrived, and what arrived in the last day (made, changed, refused). Never the address itself. It changes nothing."})
	on.Tool("POST /api/setup/inbound/try", kit.Tool{Name: "try_inbound", Title: "Try an address that takes data in on a sample",
		Description: "For an Admin, before making one: what a sample of what the sender posts would write, field by field as it would be kept, and whether it would make a record, change one " +
			"(named) or be refused and why, through the same checks; it keeps nothing. " + inboundShape,
		Input: Args("name string", "object string", "mode string", "key_field? string", "mapping objects", "role string", "signature_header? string", "sample object: one post as the sender sends it")})
	on.Tool("POST /api/setup/inbound", kit.Tool{Name: "make_inbound", Title: "Make an address that takes data in",
		Description: "For an Admin: makes an address anything outside (a form, Zapier, Make, n8n, the company's own code) can post JSON to, one record or a list of up to 100, which it writes " +
			"as the mapping says, through {app}'s access, rules, duplicate rules and flows, marked in history as Inbound: <name>. Try it with try_inbound first. The address carries a secret token, " +
			"so it is never in the answer: the answer's url opens the page that shows it once, for the person to copy into the sender. " + inboundShape + " Ask the person first.",
		Input: Args("name string", "object string", "mode string", "key_field? string", "mapping objects", "role string", "signature_header? string", "secret? string: the secret the sender signs with")})
	on.Tool("PUT /api/setup/inbound/{id}", kit.Tool{Name: "change_inbound", Title: "Change an address that takes data in",
		Description: "For an Admin: changes an address's settings; its address stays the same. Leave secret out to keep the one kept; an empty signature_header stops checking. " + inboundShape + " Ask the person first.",
		Input:       Args("id integer: the address's id, from list_inbound", "name string", "object string", "mode string", "key_field? string", "mapping objects", "role string", "signature_header? string", "secret? string")})
	on.Tool("DELETE /api/setup/inbound/{id}", kit.Tool{Name: "remove_inbound", Title: "Remove an address that takes data in",
		Description: "For an Admin: removes an address and its log; what posts to it is refused from then on. Ask the person first.",
		Input:       Args("id integer: the address's id")})
	on.Tool("POST /api/setup/inbound/{id}/address", kit.Tool{Name: "new_inbound_address", Title: "Give an address that takes data in a new address",
		Description: "For an Admin: a new address in place of the old, which stops at once, for when the old one may have leaked. The answer's url shows it once. Ask the person first.",
		Input:       Args("id integer: the address's id")})
	on.Tool("GET /api/setup/inbound/{id}/log", kit.Tool{Name: "inbound_log", Title: "Read what arrived at an address",
		Description: "For an Admin: what arrived at an address, newest first, a line a record: made or changed (with the record), or refused and why in plain words, and what arrived (its first 4 KB). It changes nothing.",
		Input:       Args("id integer: the address's id", "before? integer: a line's id, for those before it", "limit? integer: how many, 100 at most")})

	on.Tool("GET /api/setup/keys", kit.Tool{Name: "list_keys", Title: "List the keys for machines",
		Description: "For an Admin: the keys machines call {app}'s API with, each with its id, the machine's name, its role, its last four characters, who made it and when it was last used. Never a key. It changes nothing."})
	on.Tool("POST /api/setup/keys", kit.Tool{Name: "make_key", Title: "Make a key for a machine",
		Description: "For an Admin: makes a key for a named machine (Zapier, a warehouse system, the company's own code) with one of {app}'s roles: with it the machine calls the API at " +
			"<{app}'s address>/api/v1, as Authorization: Bearer <key>, with that role's access, its changes to fields that keep history marked there as API: <name>. The key is never in the answer: the answer's url opens " +
			"the page that shows it once, for the person to copy into the machine. Ask the person first.",
		Input: Args("name string: the machine that uses it", "role string: one of {roles}: the least that does the job")})
	on.Tool("DELETE /api/setup/keys/{id}", kit.Tool{Name: "revoke_key", Title: "Revoke a key",
		Description: "For an Admin: stops a key at once. Ask the person first.", Input: Args("id integer: the key's id, from list_keys")})

	on.Tool("POST /api/records/{object}/upsert", kit.Tool{Name: "upsert_record", Title: "Change the record a key finds, or make one",
		Description: "Finds the record of the object whose key field holds the value values give it (an email, a unique field, or id), and changes it; or makes one when none does. " +
			"Answers the record, with outcome made or changed. Refused when more than one record has the value. Ask the person before making records they did not ask for.",
		Input: Args(Object, "key string: the field that finds the record: an email field, a unique field, or id", Values)})
}
