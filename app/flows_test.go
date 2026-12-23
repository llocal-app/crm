package app

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"llocal.app/kit/identity"
)

var vic = signed{ID: "v1c", Name: "Vic Lund", Email: "vic@northwind.example", Roles: []string{"viewer"}}

// number is a person's id in the CRM.
func (c *crm) number(who signed) float64 {
	var n float64
	c.DB.QueryRow(`SELECT id FROM _user WHERE llocal_id = ?`, who.ID).Scan(&n)
	return n
}

// drain asks for due work as an open page does, until none is due.
func (c *crm) drain() {
	c.t.Helper()
	for range 500 {
		if c.get(ana, "POST", "/api/work", nil)["more"] != true {
			return
		}
	}
	c.t.Fatal("the work never finished")
}

// listen opens someone's stream of what changes, and answers whether a line saying what
// comes within a moment.
func (c *crm) listen(who signed) func(string) bool {
	r := httptest.NewRequest("GET", "/api/events", nil)
	r.Header.Set("Accept", "text/event-stream")
	r.Header.Set(identity.Header, identity.Sign("k", c.key, identity.Claims{Subject: who.ID, Audience: "crm.example.llocal.app",
		Expires: time.Now().Add(time.Minute).Unix(), Name: who.Name, Email: who.Email, Groups: who.Groups, Roles: who.Roles, Owner: who.Owner}))
	ctx, stop := context.WithCancel(r.Context())
	c.t.Cleanup(stop)
	page := &streamPage{header: http.Header{}, heard: make(chan string, 256)}
	go c.ServeHTTP(page, r.WithContext(ctx))
	<-page.heard
	return func(what string) bool {
		for {
			select {
			case line := <-page.heard:
				if strings.Contains(line, what) {
					return true
				}
			case <-time.After(300 * time.Millisecond):
				return false
			}
		}
	}
}

// Flows through the API as the screens will use them: saved switched off, tried on a record,
// switched on; a run that asks, an approval answered by its approver alone, a failed run;
// each reaching only the open screens of those it is for; Run now and the state of work; and
// the tools.
func TestFlowsThroughTheAPI(t *testing.T) {
	c := start(t)
	c.roster(ana, rep, cy, vic)
	an := c.number(ana)
	spec := map[string]any{"name": "Discounts", "object": "opportunity", "trigger": "changed", "criteria": "ISCHANGED(Amount) && Amount < PRIORVALUE(Amount)",
		"steps": []map[string]any{{"do": "ask", "user": an, "message": "{{Name}} down to {{Amount}}"}, {"do": "set", "on": "approved", "values": map[string]any{"next_step": "Approved"}}}}
	flow := c.get(ana, "POST", "/api/setup/flows", spec)
	if flow["is_active"] != false || flow["live_version"] != nil || flow["latest_version"] != float64(1) || len(flow["versions"].([]any)) != 1 {
		t.Fatalf("a flow saved: %v", flow)
	}
	id := flow["id"].(float64)
	status, said, fields := c.ask(ana, "POST", "/api/setup/flows", map[string]any{"name": "Bad", "object": "lead", "trigger": "made", "criteria": "Emial = ''", "steps": []any{map[string]any{"do": "wait"}}})
	if status != 400 || fields != "criteria:1,steps.0" || !strings.HasPrefix(said, "Lead has no field Emial.") {
		t.Errorf("a bad flow: %d %q %s", status, fields, said)
	}
	deal := c.get(rep, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Seats", "amount": 500000, "close_date": "2027-01-31"}})
	tried := c.get(ana, "POST", "/api/setup/flows/try", map[string]any{"name": "Discounts", "object": "opportunity", "trigger": "changed", "steps": spec["steps"], "record_id": deal["id"]})["list"].([]any)
	if len(tried) != 2 || tried[0].(map[string]any)["did"] != "Would ask Ana Ortiz to approve, and wait" {
		t.Errorf("tried: %v", tried)
	}
	answer := maps.Clone(flow)
	answer["record_id"] = deal["id"]
	if saved := c.get(ana, "POST", "/api/setup/flows/try", answer)["list"].([]any); len(saved) != 1 || saved[0].(map[string]any)["step"] != float64(-1) {
		t.Errorf("what saving it answered, tried as it is, asks what it asks: %v", saved)
	}
	if status, _, _ := c.ask(ana, "POST", "/api/setup/flows/try", map[string]any{"id": id, "record_id": deal["id"], "name": "Discounts", "object": "opportunity", "trigger": "changed", "steps": []any{}}); status != 400 {
		t.Errorf("one left with no steps, tried as it stands: %d", status)
	}
	if on := c.get(ana, "POST", fmt.Sprintf("/api/setup/flows/%.0f/switch", id), map[string]any{"on": true}); on["is_active"] != true || on["live_version"] != float64(1) {
		t.Fatalf("switched on: %v", on)
	}

	bos, cys, anas := c.listen(rep), c.listen(cy), c.listen(ana)
	path := fmt.Sprintf("/api/records/opportunity/%.0f", deal["id"])
	// The Ask holds Bo's change: he is told whom it waits for, and the deal keeps its amount.
	if held := c.get(rep, "PATCH", path, map[string]any{"values": map[string]any{"amount": 400000}}); held["held"] != "Sent to Ana Ortiz to approve." || held["amount"] != float64(500000) {
		t.Errorf("Bo's change, held: %v %v", held["held"], held["amount"])
	}
	c.drain()
	if !anas(fmt.Sprintf("notification %.0f", an)) {
		t.Error("Ana's open screen did not hear of the approval asked of her")
	}
	if cys("notification") {
		t.Error("Cy's screen heard of someone else's approval")
	}
	if status, said, _ := c.ask(rep, "PATCH", path, map[string]any{"values": map[string]any{"name": "Mine"}}); status != 400 || said != "This opportunity waits for Ana Ortiz to approve it, and can't be changed until they answer." {
		t.Errorf("a change while it waits: %d %s", status, said)
	}
	// The record says whom it waits for, to whoever may read it; the answer is the approver's.
	asked := c.get(ana, "GET", path+"/approval", nil)["approval"].(map[string]any)
	if asked["approver_id.name"] != "Ana Ortiz" || asked["requested_by.name"] != "Bo Rhee" || asked["request"] != "Seats down to $4,000" || asked["is_yours"] != true {
		t.Errorf("what the record waits for, to an Admin: %v", asked)
	}
	if status, _, _ := c.ask(vic, "GET", path+"/approval", nil); status != 404 {
		t.Errorf("an approval on a record its reader may not see: %d", status)
	}
	waiting := c.get(ana, "GET", "/api/approvals", nil)["list"].([]any)
	if len(waiting) != 1 || waiting[0].(map[string]any)["name"] != "Seats" || waiting[0].(map[string]any)["request"] != "Seats down to $4,000" {
		t.Fatalf("Ana's approvals: %v", waiting)
	}
	approval := waiting[0].(map[string]any)["id"].(float64)
	if status, _, _ := c.ask(cy, "POST", fmt.Sprintf("/api/approvals/%.0f/approve", approval), nil); status != 404 {
		t.Errorf("Cy approved what was asked of Ana: %d", status)
	}
	if status, said, _ := c.ask(ana, "POST", fmt.Sprintf("/api/approvals/%.0f/approve", approval), map[string]any{"comment": "Fine"}); status != 204 {
		t.Fatalf("Ana's yes: %d %s", status, said)
	}
	c.drain()
	if got := c.get(rep, "GET", path, nil); got["next_step"] != "Approved" || got["amount"] != float64(400000) {
		t.Errorf("after the yes: %v %v", got["next_step"], got["amount"])
	}
	runs := c.get(ana, "GET", fmt.Sprintf("/api/setup/flows/%.0f/runs", id), nil)["list"].([]any)
	if run := runs[0].(map[string]any); len(runs) != 1 || run["state"] != "done" || run["name"] != "Seats" || len(run["steps"].([]any)) != 3 {
		t.Errorf("the runs: %v", runs)
	}

	// A run that fails reaches the screens of the Admins, who look after flows, and nobody else's.
	mail := map[string]any{"name": "Mail the deal", "object": "opportunity", "trigger": "made", "steps": []map[string]any{{"do": "mail", "template": 1, "to": "NextStep"}}}
	if status, said, fields := c.ask(ana, "POST", "/api/setup/flows", mail); status != 400 || fields != "steps.0.template,steps.0.template" || !strings.Contains(said, "Opportunity has no field CaseNumber") {
		t.Errorf("a flow whose template is another object's: %d %q %s", status, fields, said)
	}
	c.DB.Exec(`INSERT INTO email_template (id, name, object_id, subject, body) VALUES (2, 'Deal', 8, '{{Name}}', '')`)
	if listed := c.get(ana, "GET", "/api/setup/templates", nil)["list"].([]any); len(listed) != 2 || listed[1].(map[string]any)["name"] != "Deal" || listed[1].(map[string]any)["object"] != "opportunity" {
		t.Errorf("the templates a flow may send: %v", listed)
	}
	mail["steps"] = []map[string]any{{"do": "mail", "template": 2, "to": "NextStep"}}
	broken := c.get(ana, "POST", "/api/setup/flows", mail)
	c.get(ana, "POST", fmt.Sprintf("/api/setup/flows/%.0f/switch", broken["id"]), map[string]any{"on": true})
	for bos("") { // what Bo heard of the answer to his change
	}
	c.get(rep, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Another", "close_date": "2027-01-31"}})
	c.drain()
	if !anas(fmt.Sprintf("notification %.0f", c.number(ana))) {
		t.Error("the Admin's screen did not hear of the failed run")
	}
	if bos("notification") || cys("notification") {
		t.Error("someone who is no Admin heard of a failed run")
	}
	listed := c.get(ana, "GET", "/api/setup/flows", nil)["list"].([]any)
	for _, f := range listed {
		if f := f.(map[string]any); f["name"] == "Mail the deal" && (f["last_run_state"] != "failed" || f["failed_last_day"] != float64(1) || !strings.Contains(fmt.Sprint(f["last_run_error"]), "no email address")) {
			t.Errorf("the list's line for a failed flow: %v", f)
		}
	}

	if state := c.get(ana, "GET", "/api/setup/work", nil); state["runs_by_itself"] != false || state["ticked_at"] != nil {
		t.Errorf("before Go live: %v", state)
	}
	if ran := c.get(ana, "POST", "/api/setup/work/run", nil); ran["more"] != false {
		t.Errorf("Run now: %v", ran)
	}
	if jobs := c.get(ana, "GET", "/api/setup/jobs", nil)["list"].([]any); len(jobs) != 0 {
		t.Errorf("jobs that gave up: %v", jobs)
	}

	// The tools: the reading ones write nothing, and save_flow saves switched off.
	c.call(ana, "list_flows", nil)
	if c.writes(func() {
		for tool, arguments := range map[string]map[string]any{"list_flows": nil, "flow_runs": {"id": id}} {
			if text, failed := c.call(ana, tool, arguments); failed || !strings.Contains(text, "Discounts") && !strings.Contains(text, `"state":"done"`) {
				t.Errorf("%s: %s", tool, text)
			}
		}
	}) {
		t.Error("a tool that reads wrote")
	}
	text, failed := c.call(ana, "save_flow", map[string]any{"name": "From an agent", "object": "lead", "trigger": "made", "steps": []any{map[string]any{"do": "tell", "owner": true, "message": "New lead"}}})
	var saved struct {
		Active bool `json:"is_active"`
	}
	if json.Unmarshal([]byte(text), &saved); failed || saved.Active {
		t.Errorf("save_flow: %s", text)
	}
	if text, failed := c.call(rep, "save_flow", map[string]any{"name": "Mine", "object": "lead", "trigger": "made", "steps": []any{map[string]any{"do": "wait", "days": 1}}}); !failed || text != "Only an Admin saves flows." {
		t.Errorf("save_flow for a rep: %s", text)
	}
}

// A Sales rep and a Viewer try everything automation offers that is not theirs: saving and
// switching flows, reading runs that touched a private deal, answering what was asked of
// someone else, making the call outside reach a private address, reading its secret back,
// and starting a loop. None of it works, and none of the answers says a word of the deal.
func TestNobodyButAnAdminDrivesFlows(t *testing.T) {
	c := start(t)
	c.roster(ana, rep, cy, vic)
	private := c.get(ana, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Privmark deal", "close_date": "2027-01-31", "amount": 7000000}})
	flow := c.get(ana, "POST", "/api/setup/flows", map[string]any{"name": "Ask Cy", "object": "opportunity", "trigger": "made_or_changed", "criteria": "Amount > 1000",
		"steps": []map[string]any{{"do": "ask", "user": c.number(cy), "message": "privmark request"}}})
	c.get(ana, "POST", fmt.Sprintf("/api/setup/flows/%.0f/switch", flow["id"]), map[string]any{"on": true})
	c.get(ana, "PATCH", fmt.Sprintf("/api/records/opportunity/%.0f", private["id"]), map[string]any{"values": map[string]any{"amount": 7000001}})
	c.drain()
	approval := c.get(cy, "GET", "/api/approvals", nil)["list"].([]any)[0].(map[string]any)["id"].(float64)
	hook := c.get(ana, "POST", "/api/setup/webhooks", map[string]any{"name": "Billing", "url": "https://93.184.215.14/hook"})
	secret := hook["secret"].(string)
	if len(secret) != 64 {
		t.Fatalf("a webhook made: %v", hook)
	}

	newFlow := map[string]any{"name": "Mine", "object": "lead", "trigger": "made", "steps": []any{map[string]any{"do": "wait", "days": 1}}}
	for _, who := range []signed{rep, vic} {
		for _, ask := range []struct {
			method, path string
			body         any
			want         int
		}{
			{"POST", "/api/setup/flows", newFlow, 403},
			{"POST", fmt.Sprintf("/api/setup/flows/%.0f/switch", flow["id"]), map[string]any{"on": false}, 403},
			{"DELETE", fmt.Sprintf("/api/setup/flows/%.0f", flow["id"]), nil, 403},
			{"POST", "/api/setup/flows/try", map[string]any{"name": "x", "object": "opportunity", "trigger": "made", "steps": []any{map[string]any{"do": "wait", "days": 1}}, "record_id": private["id"]}, 403},
			{"GET", "/api/setup/flows", nil, 403},
			{"GET", fmt.Sprintf("/api/setup/flows/%.0f", flow["id"]), nil, 403},
			{"GET", fmt.Sprintf("/api/setup/flows/%.0f/runs", flow["id"]), nil, 403},
			{"GET", "/api/setup/runs/1", nil, 403},
			{"POST", "/api/setup/runs/1/retry", nil, 403},
			{"GET", "/api/setup/webhooks", nil, 403},
			{"POST", "/api/setup/webhooks", map[string]any{"name": "Inside", "url": "http://127.0.0.1/"}, 403},
			{"DELETE", fmt.Sprintf("/api/setup/webhooks/%.0f", hook["id"]), nil, 403},
			{"GET", "/api/setup/jobs", nil, 403},
			{"POST", "/api/setup/work/run", nil, 403},
			{"POST", fmt.Sprintf("/api/approvals/%.0f/approve", approval), map[string]any{"comment": "mine"}, 404},
			{"POST", fmt.Sprintf("/api/approvals/%.0f/reject", approval), nil, 404},
			{"POST", "/api/approvals/999/approve", nil, 404},
			{"GET", "/api/approvals", nil, 200},
		} {
			status, said, _ := c.ask(who, ask.method, ask.path, ask.body)
			if status != ask.want || strings.Contains(strings.ToLower(said), "privmark") || strings.Contains(said, secret) || strings.Contains(said, "7000001") {
				t.Errorf("%s: %s %s answered %d: %.200s", who.Name, ask.method, ask.path, status, said)
			}
		}
		if text, failed := c.call(who, "remove_flow", map[string]any{"id": flow["id"]}); !failed || strings.Contains(text, "Ask Cy") {
			t.Errorf("remove_flow for %s: %s", who.Name, text)
		}
		if text, failed := c.call(who, "list_flows", nil); !failed || strings.Contains(text, "Ask Cy") {
			t.Errorf("list_flows for %s: %s", who.Name, text)
		}
		if text, failed := c.call(who, "flow_runs", map[string]any{"id": flow["id"]}); !failed || strings.Contains(strings.ToLower(text), "privmark") {
			t.Errorf("flow_runs for %s: %s", who.Name, text)
		}
	}
	if pending := c.get(cy, "GET", "/api/approvals", nil)["list"].([]any); len(pending) != 1 {
		t.Error("the approval was answered by someone it was not asked of")
	}

	// The call outside never reaches a private address, however it is written, and its secret
	// is never given back, to an Admin or a tool.
	for _, inside := range []string{"http://localhost:8080/", "http://127.0.0.1/", "http://[::1]/", "http://[::ffff:127.0.0.1]/", "http://[::ffff:7f00:1]/", "http://[0:0:0:0:0:ffff:7f00:1]/",
		"http://[fe80::1]/", "http://169.254.169.254/latest/meta-data", "http://192.168.1.1/", "http://[fc00::1]/", "http://0.0.0.0/", "http://2130706433/", "http://0x7f.0.0.1/"} {
		if status, said, fields := c.ask(ana, "POST", "/api/setup/webhooks", map[string]any{"name": "Inside", "url": inside}); status != 400 || fields != "url" {
			t.Errorf("%s was kept: %d %s", inside, status, said)
		}
	}
	for _, path := range []string{"/api/setup/webhooks", fmt.Sprintf("/api/setup/flows/%.0f", flow["id"])} {
		if _, said, _ := c.ask(ana, "GET", path, nil); strings.Contains(said, secret) {
			t.Errorf("%s gives the secret back", path)
		}
	}
	// An Admin removes the flow: the approval it asked is withdrawn and the deal can change.
	if status, said, _ := c.ask(ana, "DELETE", fmt.Sprintf("/api/setup/flows/%.0f", flow["id"]), nil); status != 200 && status != 204 {
		t.Fatalf("an Admin's removal: %d %s", status, said)
	}
	if pending := c.get(cy, "GET", "/api/approvals", nil)["list"].([]any); len(pending) != 0 {
		t.Error("the removed flow's approval still waits")
	}
	if status, _, _ := c.ask(ana, "GET", fmt.Sprintf("/api/setup/flows/%.0f", flow["id"]), nil); status != 404 {
		t.Errorf("the removed flow is still there: %d", status)
	}
	c.get(ana, "PATCH", fmt.Sprintf("/api/records/opportunity/%.0f", private["id"]), map[string]any{"values": map[string]any{"amount": 7000002}})
	if status, said, _ := c.ask(ana, "DELETE", "/api/setup/flows/1", nil); status != 400 || !strings.Contains(said, "Switch it off") {
		t.Errorf("a ready-made flow was removed: %d %s", status, said)
	}
	var stored []byte
	c.DB.QueryRow(`SELECT secret FROM webhook`).Scan(&stored)
	if strings.Contains(string(stored), secret) {
		t.Error("the secret is in the file in the clear")
	}

	// A rep's save starts two flows that start each other: the loop stops five deep, and
	// the save itself waits on none of it.
	c.get(ana, "POST", "/api/setup/fields", map[string]any{"object": "account", "label": "Ping", "type": "text"})
	c.get(ana, "POST", "/api/setup/fields", map[string]any{"object": "account", "label": "Pong", "type": "text"})
	for _, f := range [][3]string{{"Ping", "ping__c", "pong__c"}, {"Pong", "pong__c", "ping__c"}} {
		made := c.get(ana, "POST", "/api/setup/flows", map[string]any{"name": f[0], "object": "account", "trigger": "changed", "criteria": "ISCHANGED(" + f[1] + ")",
			"steps": []any{map[string]any{"do": "set", "values": map[string]any{f[2]: "=" + f[1] + ` & "."`}}}})
		c.get(ana, "POST", fmt.Sprintf("/api/setup/flows/%.0f/switch", made["id"]), map[string]any{"on": true})
	}
	acme := c.get(rep, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme"}})
	c.get(rep, "PATCH", fmt.Sprintf("/api/records/account/%.0f", acme["id"]), map[string]any{"values": map[string]any{"ping__c": "a"}})
	var runs, deepest int
	c.DB.QueryRow(`SELECT count(*), max(depth) FROM flow_run WHERE record_id = ? AND outcome <> 'unmet'`, acme["id"]).Scan(&runs, &deepest)
	if runs != 1 {
		t.Errorf("the save itself started %d runs", runs)
	}
	c.drain()
	c.DB.QueryRow(`SELECT count(*), max(depth) FROM flow_run WHERE record_id = ? AND outcome <> 'unmet'`, acme["id"]).Scan(&runs, &deepest)
	if runs != 6 || deepest != 5 {
		t.Errorf("the loop made %d runs, %d deep", runs, deepest)
	}
}

// What an idle CRM costs: llocal's schedule calls /_tick every fifteen minutes, four times an
// hour, and with nothing due each call notes that it came and finds nothing to do. The
// figures for the README: CRM_IDLE=1 go test -v -run TestAnIdleTick .
func TestAnIdleTick(t *testing.T) {
	c := start(t)
	c.roster(ana)
	tick := func() int {
		r := httptest.NewRequest("POST", "/_tick", nil)
		r.Header.Set(identity.ScheduleHeader, identity.SignSchedule("k", c.key, identity.Schedule{Audience: "crm.example.llocal.app", Path: "/_tick", Expires: time.Now().Add(time.Minute).Unix()}))
		w := httptest.NewRecorder()
		c.ServeHTTP(w, r)
		return w.Code
	}
	if code := tick(); code != 204 {
		t.Fatalf("the tick answered %d", code)
	}
	if state := c.get(ana, "GET", "/api/setup/work", nil); state["runs_by_itself"] != true {
		t.Errorf("after a tick: %v", state)
	}
	if os.Getenv("CRM_IDLE") == "" {
		return
	}
	// Nothing is due until the quiet hour's upkeep: four ticks, as in an hour.
	cpu := func() time.Duration {
		var u syscall.Rusage
		syscall.Getrusage(syscall.RUSAGE_SELF, &u)
		return time.Duration(u.Utime.Nano() + u.Stime.Nano())
	}
	const n = 1200
	began, used := time.Now(), cpu()
	for range n {
		tick()
	}
	wall, busy := time.Since(began)/n, (cpu()-used)/n
	t.Logf("one idle tick: %s of wall time, %s of CPU; four an hour: %s awake, %s of CPU", wall, busy, 4*wall, 4*busy)
	stopped := time.Now()
	app := start(t)
	t.Logf("a cold start on an empty file (migrations, catalog, reconcile): %s", time.Since(stopped))
	_ = app
}

// A run that fails because a rule wants a field its own Set step leaves alone is the flow's
// fault: the run says which step lacks what, in an Admin's words, beside what the save was told.
func TestAFailedRunNamesWhatItsStepLacks(t *testing.T) {
	c := start(t)
	c.roster(ana)
	flow := c.get(ana, "POST", "/api/setup/flows", map[string]any{"name": "Mark spam", "object": "lead", "trigger": "made", "criteria": `company = "Spam Co"`,
		"steps": []map[string]any{{"do": "tell", "owner": true, "message": "{{Name}} came in."}, {"do": "set", "values": map[string]any{"status": "Unqualified"}}}})
	c.get(ana, "POST", fmt.Sprintf("/api/setup/flows/%.0f/switch", flow["id"]), map[string]any{"on": true})
	c.get(ana, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"last_name": "Okonkwo", "company": "Spam Co"}})
	c.drain()
	runs := c.get(ana, "GET", fmt.Sprintf("/api/setup/flows/%.0f/runs", flow["id"]), nil)["list"].([]any)
	run := runs[0].(map[string]any)
	if run["state"] != "failed" || run["fix"] != "Step 2 needs Unqualified reason too." || run["error"] != "Say why it is unqualified." || run["can_retry"] != true {
		t.Errorf("the failed run: %v %v %v %v", run["state"], run["fix"], run["error"], run["can_retry"])
	}
	for _, f := range c.get(ana, "GET", "/api/setup/flows", nil)["list"].([]any) {
		if f := f.(map[string]any); f["name"] == "Mark spam" && f["last_run_error"] != "Step 2 needs Unqualified reason too." {
			t.Errorf("the list's line says: %v", f["last_run_error"])
		}
	}
}

// A flow run by hand, through the API and the tools: an Admin runs a flow switched on, on any
// record; someone holding a role the flow names, only on records they may change; nobody else,
// who is told there is no such flow. Its If is still asked, how often it runs for a record still
// kept, and its run says it was by hand and whose hand.
func TestAFlowRunByHand(t *testing.T) {
	c := start(t)
	c.roster(ana, rep, vic)
	spec := map[string]any{"name": "Escalate", "object": "opportunity", "trigger": "by_hand", "criteria": "Amount > 1000", "runs": "once",
		"steps": []map[string]any{{"do": "set", "values": map[string]any{"next_step": "Escalated"}}}}
	flow := c.get(ana, "POST", "/api/setup/flows", spec)
	run := fmt.Sprintf("/api/setup/flows/%.0f/run", flow["id"])
	deal := func(who signed, name string, amount int) float64 {
		return c.get(who, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": name, "close_date": "2027-01-31", "amount": amount}})["id"].(float64)
	}
	big, small, private := deal(ana, "Big", 500000), deal(ana, "Small", 5000), deal(ana, "Privmark deal", 900000)
	if status, said, _ := c.ask(ana, "POST", run, map[string]any{"record_ids": []float64{big}}); status != 400 || !strings.Contains(said, "Switch the flow on first") {
		t.Errorf("a flow switched off, run: %d %s", status, said)
	}
	c.get(ana, "POST", fmt.Sprintf("/api/setup/flows/%.0f/switch", flow["id"]), map[string]any{"on": true})
	if listed := c.get(ana, "GET", "/api/records/opportunity/flows", nil); fmt.Sprint(listed["flows"]) != fmt.Sprintf("[map[id:%v name:Escalate]]", flow["id"]) {
		t.Errorf("an Admin's flows to run: %v", listed)
	}
	ran := c.get(ana, "POST", run, map[string]any{"record_ids": []float64{big, small, 999999, big}})
	if ran["started"] != 1.0 || fmt.Sprint(ran["skipped"]) != fmt.Sprintf("[map[record_id:%v why:unmet] map[record_id:999999 why:gone]]", small) ||
		!strings.HasSuffix(ran["url"].(string), fmt.Sprintf("/setup/flows/%.0f?tab=runs", flow["id"])) {
		t.Errorf("an Admin's run: %v", ran)
	}
	if again := c.get(ana, "POST", run, map[string]any{"record_ids": []float64{big}}); again["started"] != 0.0 || fmt.Sprint(again["skipped"]) != fmt.Sprintf("[map[record_id:%v why:ran]]", big) {
		t.Errorf("a flow that runs once, run again: %v", again)
	}
	if status, _, field := c.ask(ana, "POST", run, map[string]any{"record_ids": make([]int, 251)}); status != 400 || field != "record_ids" {
		t.Errorf("251 at once: %d %s", status, field)
	}
	// Nobody else, until the flow names their role; then only on what they may change.
	mine := deal(rep, "Rep's", 700000)
	for _, who := range []signed{rep, vic} {
		if status, said, _ := c.ask(who, "POST", run, map[string]any{"record_ids": []float64{mine}}); status != 404 || strings.Contains(said, "Escalate") {
			t.Errorf("%s ran it: %d %s", who.Name, status, said)
		}
		if listed := c.get(who, "GET", "/api/records/opportunity/flows", nil); len(listed["flows"].([]any)) != 0 {
			t.Errorf("%s is offered %v", who.Name, listed)
		}
		if text, failed := c.call(who, "run_flow", map[string]any{"id": flow["id"], "record_ids": []float64{mine}}); !failed {
			t.Errorf("run_flow for %s: %s", who.Name, text)
		}
	}
	spec["id"], spec["run_by"] = flow["id"], []string{"sales"}
	c.get(ana, "POST", "/api/setup/flows", spec)
	c.get(ana, "POST", fmt.Sprintf("/api/setup/flows/%.0f/switch", flow["id"]), map[string]any{"on": true})
	text, failed := c.call(rep, "run_flow", map[string]any{"id": flow["id"], "record_ids": []float64{mine, private}})
	if failed || !strings.Contains(text, `"started":1`) || !strings.Contains(text, fmt.Sprintf(`{"record_id":%.0f,"why":"gone"}`, private)) || strings.Contains(strings.ToLower(text), "privmark") ||
		!strings.Contains(text, `"url":"https://crm.example.llocal.app/o/opportunity"`) {
		t.Errorf("run_flow for Bo: %s", text)
	}
	if status, _, _ := c.ask(vic, "POST", run, map[string]any{"record_ids": []float64{mine}}); status != 404 {
		t.Errorf("Vic, a viewer, ran it: %d", status)
	}
	if text, failed := c.call(rep, "flows_to_run", map[string]any{"object": "opportunity"}); failed || !strings.Contains(text, `"name":"Escalate"`) {
		t.Errorf("flows_to_run for Bo: %s", text)
	}
	c.drain()
	for id, want := range map[float64]any{big: "Escalated", small: nil, mine: "Escalated", private: nil} {
		if got := c.get(ana, "GET", fmt.Sprintf("/api/records/opportunity/%.0f", id), nil)["next_step"]; got != want {
			t.Errorf("deal %.0f's next step: %v", id, got)
		}
	}
	runs := c.get(ana, "GET", fmt.Sprintf("/api/setup/flows/%.0f/runs", flow["id"]), nil)["list"].([]any)
	if r := runs[0].(map[string]any); len(runs) != 2 || r["trigger"] != "by_hand" || fmt.Sprint(r["cause"]) != "map[hand:true]" || r["started_by.name"] != "Bo Rhee" || r["state"] != "done" {
		t.Errorf("the runs: %v", runs)
	}
}
