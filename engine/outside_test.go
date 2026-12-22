package engine

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

// far is an address outside, stood up for a test: it answers each call as answer says, and
// keeps what it was sent.
type far struct {
	*httptest.Server
	mu     sync.Mutex
	got    []*http.Request
	bodies []string
	answer func(n int) (int, string) // the status for the nth call, from 1, and a Retry-After
}

func (e *Engine) far(t *testing.T, answer func(n int) (int, string)) *far {
	f := &far{answer: answer}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.got, f.bodies = append(f.got, r), append(f.bodies, string(body))
		status, after := f.answer(len(f.got))
		f.mu.Unlock()
		if after != "" {
			w.Header().Set("Retry-After", after)
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(f.Close)
	port := netip.MustParseAddrPort(strings.TrimPrefix(f.URL, "http://")).Port()
	e.Outside = func(ap netip.AddrPort) bool { return base.PublicAddress(ap) || ap.Port() == port }
	return f
}

func (f *far) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.got)
}

// onBy moves the engine's clock on, and works what is due then.
func (e *Engine) onBy(t *testing.T, d time.Duration) {
	t.Helper()
	at := e.Now().Add(d)
	e.Now = func() time.Time { return at }
	e.drain(t)
}

// A call that may work later is tried again by itself, with growing waits and the far end's
// Retry-After, under one X-CRM-Delivery, while the run goes on; one refused is not tried again.
func TestCallsOutAreTriedAgain(t *testing.T) {
	e := start(t)
	e.at("2026-12-05T15:00:00Z")
	f := e.far(t, func(n int) (int, string) {
		return map[int]int{1: 503, 2: 429, 3: 200}[n], map[int]string{2: "600"}[n]
	})
	hook, _ := must2(e.SaveWebhook(ctx, ana, "Billing", f.URL+"/crm"))(t)
	flow := e.switched(t, base.FlowSpec{Name: "Tell billing", Object: "account", Trigger: "made", Steps: []base.Step{{Do: "call", Webhook: hook}, {Do: "set", Values: map[string]any{"description": "Sent"}}}})
	acme := must(e.Create(ctx, ana, "account", map[string]any{"name": "Acme"}))(t)
	e.drain(t)
	run := must(e.Runs(ctx, ana, flow, 0, 1))(t)[0]
	if run.State != "done" || !strings.Contains(run.Steps[0].Did, "Billing answered 503, not a success: it is tried again by itself") || run.Steps[0].Sent == nil || run.Steps[0].Sent.State != "waiting" {
		t.Fatalf("the run while its call waits: %+v %+v", run, run.Steps[0].Sent)
	}
	if got := must(e.Get(ctx, ana, "account", acme, nil))(t)["description"]; got != "Sent" {
		t.Errorf("the steps after a call that waits did not run: %v", got)
	}
	e.onBy(t, 30*time.Second)
	if f.calls() != 1 {
		t.Fatalf("tried again before its wait: %d calls", f.calls())
	}
	e.onBy(t, time.Minute)
	if f.calls() != 2 {
		t.Fatalf("not tried again after a minute: %d calls", f.calls())
	}
	e.onBy(t, 5*time.Minute)
	if f.calls() != 2 {
		t.Fatal("a Retry-After of ten minutes was not honoured")
	}
	e.onBy(t, 6*time.Minute)
	if f.calls() != 3 {
		t.Fatalf("not tried after its Retry-After: %d calls", f.calls())
	}
	for i, r := range f.got {
		if r.Header.Get("X-CRM-Delivery") != f.got[0].Header.Get("X-CRM-Delivery") || f.bodies[i] != f.bodies[0] {
			t.Errorf("try %d was not the same delivery: %s", i+1, r.Header.Get("X-CRM-Delivery"))
		}
	}
	var body struct {
		Event  string         `json:"event"`
		Record map[string]any `json:"record"`
	}
	json.Unmarshal([]byte(f.bodies[0]), &body)
	if body.Event != "made" || body.Record["name"] != "Acme" {
		t.Errorf("what was sent: %s", f.bodies[0])
	}
	log := must(e.Deliveries(ctx, ana, hook, 0, 10))(t)
	if len(log) != 1 || log[0].State != "sent" || log[0].Tries != 3 || *log[0].Status != 200 || log[0].About != "Tell billing" || log[0].Name != "Acme" {
		t.Errorf("the address's log: %+v", log)
	}
	if run := must(e.Runs(ctx, ana, flow, 0, 1))(t)[0]; run.Steps[0].Sent.State != "sent" || run.Steps[0].Sent.Tries != 3 {
		t.Errorf("the run's line does not say where its call stands: %+v", run.Steps[0].Sent)
	}

	// Refused: not tried again; the run fails as before, and the log keeps it with Resend.
	f.answer = func(int) (int, string) { return 404, "" }
	must(e.Create(ctx, ana, "account", map[string]any{"name": "Globex"}))(t)
	e.drain(t)
	e.onBy(t, 2*time.Hour)
	if f.calls() != 4 {
		t.Errorf("a 404 was tried again: %d calls", f.calls())
	}
	if run := must(e.Runs(ctx, ana, flow, 0, 1))(t)[0]; run.State != "failed" || run.Error != "Billing answered 404, not a success." {
		t.Errorf("a refused call: %+v", run)
	}
	failed := must(e.Deliveries(ctx, ana, hook, 0, 10))(t)[0]
	if failed.State != "failed" || failed.Tries != 1 {
		t.Fatalf("the refused call's line: %+v", failed)
	}
	f.answer = func(int) (int, string) { return 204, "" }
	ok(t, e.ResendDelivery(ctx, ana, failed.ID))
	e.drain(t)
	if again := must(e.Deliveries(ctx, ana, hook, 0, 10))(t)[0]; f.calls() != 5 || again.State != "sent" || again.Tries != 2 || f.got[4].Header.Get("X-CRM-Delivery") != f.got[3].Header.Get("X-CRM-Delivery") {
		t.Errorf("Resend: %d calls, %+v", f.calls(), again)
	}
	refused(t, e.ResendDelivery(ctx, ben, failed.ID), 403, "")
}

// An address that fails for a day is paused and its Admins told; nothing is sent to it until
// one starts it again, and then what was held goes. A call given up after a day says so.
func TestAnAddressFailingForADayIsPaused(t *testing.T) {
	e := start(t)
	e.at("2026-12-05T15:00:00Z")
	f := e.far(t, func(int) (int, string) { return 500, "" })
	hook, _ := must2(e.SaveWebhook(ctx, ana, "Warehouse", f.URL))(t)
	e.switched(t, base.FlowSpec{Name: "Stock", Object: "account", Trigger: "made", Steps: []base.Step{{Do: "call", Webhook: hook}}})
	must(e.Create(ctx, ana, "account", map[string]any{"name": "Acme"}))(t)
	e.drain(t)
	for range 30 {
		e.onBy(t, time.Hour)
	}
	if n := f.calls(); n < 8 || n > 12 {
		t.Errorf("a day of growing waits made %d calls", n)
	}
	log := must(e.Deliveries(ctx, ana, hook, 0, 10))(t)
	if log[0].State != "failed" || !strings.Contains(log[0].Error, "Given up after a day of tries.") {
		t.Errorf("a call failing for a day: %+v", log[0])
	}
	h := must(e.Webhooks(ctx, ana))(t)[0]
	if h.Paused == "" {
		t.Fatalf("an address failing for a day was not paused: %+v", h)
	}
	if told := e.count(t, `SELECT count(*) FROM notification WHERE kind = 'failed_job' AND user_id = 1 AND body LIKE '%Warehouse%'`); told != 1 {
		t.Errorf("its Admins were told %d times", told)
	}
	calls := f.calls()
	must(e.Create(ctx, ana, "account", map[string]any{"name": "Globex"}))(t)
	e.drain(t)
	e.onBy(t, time.Hour)
	if f.calls() != calls {
		t.Error("a paused address was called")
	}
	held := must(e.Deliveries(ctx, ana, hook, 0, 10))(t)[0]
	if held.State != "held" {
		t.Errorf("a call to a paused address: %+v", held)
	}
	refused(t, e.ResendDelivery(ctx, ana, held.ID), 409, "start it again first")
	f.answer = func(int) (int, string) { return 200, "" }
	ok(t, e.StartWebhook(ctx, ana, hook))
	e.drain(t)
	if sent := must(e.Deliveries(ctx, ana, hook, 0, 10))(t)[0]; f.calls() != calls+1 || sent.State != "sent" {
		t.Errorf("what was held was not sent: %+v", sent)
	}
	if h := must(e.Webhooks(ctx, ana))(t)[0]; h.Paused != "" || h.Failing != "" {
		t.Errorf("started again: %+v", h)
	}
}

// A record deleted or restored starts the flows that wait for it, and every change starts a
// subscription's: each call says what happened, a deleted record read from the bin.
func TestEveryChangeIsSentOut(t *testing.T) {
	e := start(t)
	e.at("2026-12-05T15:00:00Z")
	f := e.far(t, func(int) (int, string) { return 204, "" })
	hook, _ := must2(e.SaveWebhook(ctx, ana, "Mirror", f.URL))(t)
	flows := must(e.SendChanges(ctx, ana, hook, []string{"account", "contact"}))(t)
	if again := must(e.SendChanges(ctx, ana, hook, []string{"account"}))(t); len(flows) != 2 || again[0] != flows[0] {
		t.Errorf("sending an object's changes twice made another flow: %v %v", flows, again)
	}
	if h := must(e.Webhooks(ctx, ana))(t)[0]; strings.Join(h.Sends, ",") != "account,contact" || h.UsedBy != 2 {
		t.Errorf("the address does not say what it is sent: %+v", h)
	}
	gone := e.switched(t, base.FlowSpec{Name: "Gone", Object: "account", Trigger: "deleted", Steps: []base.Step{{Do: "tell", Owner: true, Message: "{{Name}} was deleted"}}})
	back := e.switched(t, base.FlowSpec{Name: "Back", Object: "account", Trigger: "restored", Steps: []base.Step{{Do: "tell", Owner: true, Message: "{{Name}} is back"}}})
	acme := must(e.Create(ctx, ben, "account", map[string]any{"name": "Acme"}))(t)
	ok(t, e.Update(ctx, ben, "account", acme, map[string]any{"phone": "555"}, nil))
	ok(t, e.Delete(ctx, ben, "account", acme))
	ok(t, e.Restore(ctx, ben, acme))
	e.drain(t)
	var events []string
	for _, b := range f.bodies {
		var sent struct {
			Event   string               `json:"event"`
			Changed map[string][2]string `json:"changed"`
			Record  map[string]any       `json:"record"`
		}
		json.Unmarshal([]byte(b), &sent)
		events = append(events, sent.Event)
		if sent.Record["name"] != "Acme" || sent.Event == "changed" && sent.Changed["phone"][1] != "555" {
			t.Errorf("what was sent: %s", b)
		}
	}
	if strings.Join(events, ",") != "made,changed,deleted,restored" {
		t.Errorf("the events sent: %v", events)
	}
	if e.runStates(t, gone) != "done:1" || e.runStates(t, back) != "done:1" {
		t.Errorf("deleted and restored: %s %s", e.runStates(t, gone), e.runStates(t, back))
	}
	if told := e.count(t, `SELECT count(*) FROM notification WHERE user_id = 2 AND body IN ('Acme was deleted', 'Acme is back')`); told != 2 {
		t.Errorf("the owner was told %d times", told)
	}
}
