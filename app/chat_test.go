package app

import (
	"cmp"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Slack, Teams and Zoom against stand-ins written from their documents' own requests and
// answers (docs/integrations/SLACK.md, docs/integrations/MICROSOFT.md, docs/integrations/ZOOM.md): a flow posts a won deal to a channel, to its owner
// and to a Teams channel; /crm find answers; Create case, Log to record, Take it and Done act as
// the person; a pasted link is previewed; a Zoom meeting made from an event shows who came once
// it ends; Slack and Zoom asking to wait are waited out; a revoked token is a failed connection.

const (
	slackBot     = "xoxb-FAKE-test-bot-token-for-the-screens-only"
	slackSigning = "8f742231b10e8888abcd990011ee85a5"
)

// fakeSlack answers as Slack's Web API and its reply addresses do.
type fakeSlack struct {
	t       *testing.T
	srv     *httptest.Server
	mu      sync.Mutex
	users   map[string]string // Slack id to email
	posts   []url.Values      // chat.postMessage, as sent
	unfurls []url.Values
	replies []map[string]any // what went to reply addresses
	calls   map[string]int
	limited int // the next chat.postMessage calls answer 429
	revoked bool
	// What reading Slack meets: the scopes the app was granted (the first manifest's when empty), people from
	// another company or none, and the conversations the app is in (one public channel when none).
	scopes string
	people map[string]map[string]any
	rooms  []*fakeRoom
}

func newSlack(t *testing.T) *fakeSlack {
	f := &fakeSlack{t: t, calls: map[string]int{}, users: map[string]string{"UANA": ana.Email, "UBEN": ben.Email, "UCY": cy.Email, "UBO": rep.Email,
		"UVIC": vic.Email, "USTRANGE": "stranger@elsewhere.example"}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeSlack) hosts() map[string]string {
	return map[string]string{"slack.com": f.srv.URL, "hooks.slack.com": f.srv.URL}
}

func (f *fakeSlack) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if strings.HasPrefix(r.URL.Path, "/commands/") || strings.HasPrefix(r.URL.Path, "/actions/") || strings.HasPrefix(r.URL.Path, "/app-actions/") {
		var said map[string]any
		json.NewDecoder(r.Body).Decode(&said)
		f.replies = append(f.replies, said)
		io.WriteString(w, "ok")
		return
	}
	method := strings.TrimPrefix(r.URL.Path, "/api/")
	f.calls[method]++
	r.ParseForm()
	answer := func(v map[string]any) {
		v["ok"] = true
		json.NewEncoder(w).Encode(v)
	}
	switch {
	case r.Header.Get("Authorization") != "Bearer "+slackBot:
		json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "invalid_auth"})
		return
	case f.revoked:
		json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "token_revoked"})
		return
	}
	switch method {
	case "auth.test":
		w.Header().Set("X-OAuth-Scopes", cmp.Or(f.scopes, "chat:write,chat:write.public,users:read,users:read.email,commands,links:read,links:write,channels:read"))
		answer(map[string]any{"url": "https://northwind.slack.com/", "team": "Northwind", "user": "crm", "team_id": "T0NORTH", "user_id": "U0BOT", "bot_id": "B0BOT"})
	case "bots.info":
		answer(map[string]any{"bot": map[string]any{"id": r.Form.Get("bot"), "deleted": false, "name": "crm", "app_id": "A0CRMAPP01", "user_id": "U0BOT"}})
	case "users.info":
		if p, ok := f.people[r.Form.Get("user")]; ok {
			answer(map[string]any{"user": p})
			return
		}
		email, ok := f.users[r.Form.Get("user")]
		if !ok {
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "user_not_found"})
			return
		}
		answer(map[string]any{"user": map[string]any{"id": r.Form.Get("user"), "team_id": "T0NORTH", "deleted": false, "is_bot": false, "profile": map[string]any{"email": email}}})
	case "users.lookupByEmail":
		for id, email := range f.users {
			if email == r.Form.Get("email") {
				answer(map[string]any{"user": map[string]any{"id": id}})
				return
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "users_not_found"})
	case "chat.postMessage":
		if f.limited > 0 {
			f.limited--
			w.Header().Set("Retry-After", "60")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		// A private channel the app isn't in is one Slack doesn't show it, as a real workspace answered.
		if room := f.room(r.Form.Get("channel")); room != nil && room.private && !room.member {
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "channel_not_found"})
			return
		}
		f.posts = append(f.posts, r.Form)
		answer(map[string]any{"channel": r.Form.Get("channel"), "ts": "1700000000.000100"})
	case "chat.unfurl":
		f.unfurls = append(f.unfurls, r.Form)
		answer(map[string]any{})
	case "conversations.list":
		if f.rooms == nil {
			answer(map[string]any{"channels": []any{map[string]any{"id": "C0SALES", "name": "sales"}}, "response_metadata": map[string]any{"next_cursor": ""}})
			return
		}
		f.list(r.Form, answer)
	case "conversations.members", "conversations.history", "conversations.replies":
		f.read(w, method, r.Form, answer)
	default:
		json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "unknown_method"})
	}
}

func (f *fakeSlack) lastReply() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.replies) == 0 {
		return ""
	}
	raw, _ := json.Marshal(f.replies[len(f.replies)-1])
	return string(raw)
}

// flushed is a response that notes when its answer went: what Slack waits for.
type flushed struct {
	*httptest.ResponseRecorder
	at time.Time
}

func (f *flushed) Flush() {
	if f.at.IsZero() {
		f.at = time.Now()
	}
	f.ResponseRecorder.Flush()
}

// slack sends /slack a request as Slack does: signed with secret at a time, the body a form
// unless it is JSON. It answers the status, the body, and how long the answer took to go.
func (c *crm) slack(secret string, at time.Time, body string) (int, string, time.Duration) {
	c.t.Helper()
	r := httptest.NewRequest("POST", "/slack", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if strings.HasPrefix(body, "{") {
		r.Header.Set("Content-Type", "application/json")
	}
	stamp := strconv.FormatInt(at.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("v0:" + stamp + ":" + body))
	r.Header.Set("X-Slack-Request-Timestamp", stamp)
	r.Header.Set("X-Slack-Signature", "v0="+hex.EncodeToString(mac.Sum(nil)))
	w := &flushed{ResponseRecorder: httptest.NewRecorder()}
	began := time.Now()
	c.ServeHTTP(w, r)
	took := time.Since(began)
	if !w.at.IsZero() {
		took = w.at.Sub(began)
	}
	return w.Code, w.Body.String(), took
}

var slackReplies = 0

// command is a slash command's form, as Slack posts it, with its own reply address.
func command(user, text string) string {
	slackReplies++
	return url.Values{"token": {"x"}, "team_id": {"T0NORTH"}, "team_domain": {"northwind"}, "channel_id": {"C0SALES"}, "user_id": {user}, "command": {"/crm"}, "text": {text},
		"response_url": {fmt.Sprintf("https://hooks.slack.com/commands/T0NORTH/%d/x", slackReplies)}, "trigger_id": {"1.2.3"}, "api_app_id": {"A0CRM"}}.Encode()
}

// interaction is an interactivity payload's form.
func interaction(payload map[string]any) string {
	slackReplies++
	payload["team"] = map[string]any{"id": "T0NORTH", "domain": "northwind"}
	payload["response_url"] = fmt.Sprintf("https://hooks.slack.com/actions/T0NORTH/%d/x", slackReplies)
	raw, _ := json.Marshal(payload)
	return url.Values{"payload": {string(raw)}}.Encode()
}

func button(user, action, value string) string {
	return interaction(map[string]any{"type": "block_actions", "user": map[string]any{"id": user}, "channel": map[string]any{"id": "C0SALES"},
		"actions": []any{map[string]any{"action_id": action, "value": value, "type": "button"}}})
}

func shortcut(user, callback, text string) string {
	return interaction(map[string]any{"type": "message_action", "callback_id": callback, "user": map[string]any{"id": user}, "channel": map[string]any{"id": "C0SALES"},
		"message": map[string]any{"type": "message", "user": "UBEN", "ts": "1516229207.000133", "text": text}})
}

func linkShared(user string, links ...string) string {
	var l []any
	for _, link := range links {
		l = append(l, map[string]any{"domain": "crm.example.llocal.app", "url": link})
	}
	slackReplies++
	raw, _ := json.Marshal(map[string]any{"type": "event_callback", "team_id": "T0NORTH", "api_app_id": "A0CRM", "event_id": fmt.Sprintf("Ev%d", slackReplies),
		"event": map[string]any{"type": "link_shared", "channel": "C0SALES", "user": user, "message_ts": "123.456", "unfurl_id": fmt.Sprintf("U%d", slackReplies), "source": "conversations_history", "links": l}})
	return string(raw)
}

// slackCRM is a CRM with Slack connected and Teams channel "Wins" made.
func slackCRM(t *testing.T) (*crm, *fakeSlack, *fakeTeams) {
	c := start(t)
	c.roster(ana, ben, cy, rep, vic)
	s, tm := newSlack(t), newTeams(t)
	c.e.Hosts = map[string]string{}
	for k, v := range s.hosts() {
		c.e.Hosts[k] = v
	}
	for k, v := range tm.hosts() {
		c.e.Hosts[k] = v
	}
	c.get(ana, "PUT", "/api/setup/connections/slack", map[string]any{"bot_token": slackBot, "signing_secret": slackSigning})
	c.get(ana, "POST", "/api/setup/connections/slack/test", nil)
	return c, s, tm
}

// The app's id, pasted beside its secrets alone or in the address of one of its pages, is kept
// for the guide's links to them; anything else is refused at its field, and the secrets pasted
// again without it keep it.
func TestSlacksAppIDComesFromItsAddress(t *testing.T) {
	c := start(t)
	c.roster(ana)
	put := func(id string) (int, string) {
		status, _, field := c.ask(ana, "PUT", "/api/setup/connections/slack", map[string]any{"bot_token": slackBot, "signing_secret": slackSigning, "client_id": id})
		return status, field
	}
	app := func() any {
		for _, a := range c.get(ana, "GET", "/api/setup/connections", nil)["apps"].([]any) {
			if a.(map[string]any)["kind"] == "slack" {
				return a.(map[string]any)["client_id"]
			}
		}
		return nil
	}
	if status, field := put("https://example.com/somewhere/else"); status != 400 || field != "client_id" {
		t.Errorf("an address of no Slack app: %d %s", status, field)
	}
	for _, x := range [][2]string{{"https://api.slack.com/apps/A0ALDER1234/install-on-team?", "A0ALDER1234"}, {"https://app.slack.com/app-settings/T0NORTH01/A0ALDER5678/general", "A0ALDER5678"}, {"", "A0ALDER5678"}} {
		if status, _ := put(x[0]); status != 200 || app() != x[1] {
			t.Errorf("%q: %d, kept %v", x[0], status, app())
		}
	}
}

func TestSlackConnectsAndAnswers(t *testing.T) {
	c, s, tm := slackCRM(t)
	setup := c.get(ana, "GET", "/api/connections", nil)
	var slackApp map[string]any
	for _, a := range setup["apps"].([]any) {
		if a.(map[string]any)["kind"] == "slack" {
			slackApp = a.(map[string]any)
		}
	}
	manifest, _ := slackApp["manifest"].(string)
	// Its id at Slack, which its bot names, for the guide's links to its pages.
	if slackApp["state"] != "ready" || slackApp["tested_as"] != "Northwind" || slackApp["request_address"] != "https://crm.example.llocal.app/slack" || slackApp["client_id"] != "A0CRMAPP01" ||
		!strings.Contains(manifest, `"url": "https://crm.example.llocal.app/slack"`) || !strings.Contains(manifest, `"crm.example.llocal.app"`) || slackApp["cold_start"] == nil {
		t.Errorf("the Slack app after Test: %v", slackApp)
	}
	var conn map[string]any
	for _, x := range setup["connections"].([]any) {
		if x.(map[string]any)["system"] == "slack" {
			conn = x.(map[string]any)
		}
	}
	if conn == nil || conn["account"] != "northwind.slack.com" || conn["state"] != "connected" || len(conn["granted"].([]any)) != 8 {
		t.Errorf("the Slack connection: %v", conn)
	}
	if text, _ := json.Marshal(setup); strings.Contains(string(text), slackBot) || strings.Contains(string(text), slackSigning) {
		t.Error("Connections gave a Slack secret back")
	}
	if got := c.get(ana, "GET", "/api/setup/slack/channels", nil)["list"].([]any); len(got) != 1 {
		t.Errorf("the channels: %v", got)
	}

	// A flow tells #sales, the deal's owner in Slack, and a Teams channel, when a deal is won.
	wins := c.get(ana, "POST", "/api/setup/teams", map[string]any{"name": "Wins", "url": tm.address()})["id"]
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme"}})
	deal := c.get(ana, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Acme ovens", "account_id": acme["id"], "close_date": "2027-01-31", "stage_id": "Prospecting", "amount": 4800000}})
	flow := c.get(ana, "POST", "/api/setup/flows", map[string]any{"name": "Wins to Slack", "object": "opportunity", "trigger": "field_becomes",
		"trigger_detail": map[string]any{"field": "stage_id", "value": "Closed Won"},
		"steps":          []map[string]any{{"do": "tell", "owner": true, "in_slack": true, "slack": "C0SALES", "teams": wins, "message": "Won: {{Name}}"}}})
	c.get(ana, "POST", fmt.Sprintf("/api/setup/flows/%.0f/switch", flow["id"]), map[string]any{"on": true})
	s.mu.Lock()
	s.limited = 1
	s.mu.Unlock()
	c.get(ana, "PATCH", fmt.Sprintf("/api/records/opportunity/%.0f", deal["id"]), map[string]any{"values": map[string]any{"stage_id": "Closed Won", "closed_reason": "Price"}})
	c.work()
	// Slack asked to wait once: the run waited, then went on.
	if n := c.count(`SELECT count(*) FROM flow_run WHERE state = 'running' OR state = 'waiting'`); n != 1 {
		t.Fatalf("after Slack asked to wait, %d runs wait", n)
	}
	c.DB.Exec(`UPDATE job SET run_at = ? WHERE kind = 'flow_run'`, time.Now().UTC().Format(time.RFC3339))
	c.work()
	var run string
	c.DB.QueryRow(`SELECT state || ' ' || steps_done FROM flow_run`).Scan(&run)
	link := fmt.Sprintf("https://crm.example.llocal.app/o/opportunity/%.0f", deal["id"])
	s.mu.Lock()
	posts := s.posts
	s.mu.Unlock()
	if len(posts) != 2 || posts[0].Get("channel") != "C0SALES" || posts[1].Get("channel") != "UANA" || !strings.Contains(posts[0].Get("blocks"), link) ||
		!strings.Contains(posts[0].Get("blocks"), "Won: Acme ovens") || !strings.Contains(posts[0].Get("blocks"), `"action_id":"take"`) || !strings.HasPrefix(run, "done") ||
		!strings.Contains(run, "Told Ana Ortiz, posted to Slack, told 1 in Slack, posted to Teams") {
		t.Errorf("the won deal in Slack: %v; the run: %s", posts, run)
	}
	if cards := tm.cards(); len(cards) != 1 || !strings.Contains(cards[0], "Won: Acme ovens") || !strings.Contains(cards[0], link) || !strings.Contains(cards[0], "application/vnd.microsoft.card.adaptive") {
		t.Errorf("the Teams channel's cards: %v", cards)
	}

	// /crm find acme: answered at once, the answer through the reply address.
	status, said, took := c.slack(slackSigning, time.Now(), command("UBEN", "find acme"))
	if status != 200 || said != "" || !testing.Short() && took > 500*time.Millisecond {
		t.Errorf("/crm find answered %d %q in %s", status, said, took)
	}
	if reply := s.lastReply(); !strings.Contains(reply, "Acme") || !strings.Contains(reply, `"response_type":"ephemeral"`) ||
		!strings.Contains(reply, fmt.Sprintf("/o/account/%.0f", acme["id"])) {
		t.Errorf("/crm find acme's answer: %s", reply)
	}
	c.slack(slackSigning, time.Now(), command("UBEN", "nothinglikethis"))
	if reply := s.lastReply(); !strings.Contains(reply, "Nothing you can see") {
		t.Errorf("a find of nothing: %s", reply)
	}

	// Create case from a message: a case that links back, made as Cy.
	c.slack(slackSigning, time.Now(), shortcut("UCY", "create_case", "The oven door sticks\nSince Tuesday."))
	var caseID float64
	var subject, description, through string
	c.DB.QueryRow(`SELECT s.id, s.subject, s.description, coalesce(r.created_through, '') FROM support_case s JOIN record r ON r.id = s.id ORDER BY s.id DESC LIMIT 1`).Scan(&caseID, &subject, &description, &through)
	if subject != "The oven door sticks" || !strings.Contains(description, "Since Tuesday") || !strings.Contains(s.lastReply(), fmt.Sprintf("/o/case/%.0f", caseID)) {
		t.Errorf("Create case made %q %q, %s", subject, description, s.lastReply())
	}
	if got := c.get(cy, "GET", fmt.Sprintf("/api/records/case/%.0f", caseID), nil); got["owner_id"] != c.number(cy) {
		t.Errorf("the case is %v's", got["owner_id"])
	}
	// Take it, then Done, from a card about the case.
	c.slack(slackSigning, time.Now(), button("UCY", "done", fmt.Sprintf("case:%.0f", caseID)))
	if reply := s.lastReply(); !strings.Contains(reply, "Solved") {
		t.Errorf("Done on a case: %s", reply)
	}
	task := c.get(ana, "POST", "/api/records/task", map[string]any{"values": map[string]any{"subject": "Call Acme back", "what_id": deal["id"]}})
	c.slack(slackSigning, time.Now(), button("UBEN", "take", fmt.Sprintf("task:%.0f", task["id"])))
	if got := c.get(ana, "GET", fmt.Sprintf("/api/records/task/%.0f", task["id"]), nil); got["owner_id"] != c.number(ben) {
		t.Errorf("Take it left the task with %v: %s", got["owner_id"], s.lastReply())
	}

	// Log to record: the message on the deal it links to, as Ana.
	c.slack(slackSigning, time.Now(), shortcut("UANA", "log_to_record", "They signed! "+link))
	if n := c.count(`SELECT count(*) FROM item i JOIN conversation_link l ON l.conversation_id = i.conversation_id WHERE l.record_id = ? AND i.body LIKE 'They signed!%' AND i.created_by = ?`,
		deal["id"], c.number(ana)); n != 1 || !strings.Contains(s.lastReply(), "Logged on") {
		t.Errorf("Log to record: %d items, %s", n, s.lastReply())
	}

	// A pasted link to the deal is previewed for Ana.
	c.slack(slackSigning, time.Now(), linkShared("UANA", link))
	s.mu.Lock()
	unfurls := s.unfurls
	s.mu.Unlock()
	if len(unfurls) != 1 || !strings.Contains(unfurls[0].Get("unfurls"), "Acme ovens") || unfurls[0].Get("source") != "conversations_history" {
		t.Errorf("the preview: %v", unfurls)
	}

	// Through the tools: notify, as the person.
	if text, failed := c.call(ana, "notify", map[string]any{"record_id": deal["id"], "message": "Look at this", "slack": "C0SALES"}); failed || !strings.Contains(text, "posted to Slack") {
		t.Errorf("notify: %s", text)
	}

	// A revoked token is a connection to make again, and a run that fails with a sentence.
	s.mu.Lock()
	s.revoked = true
	s.mu.Unlock()
	other := c.get(ana, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Beta", "close_date": "2027-01-31", "stage_id": "Prospecting"}})
	c.get(ana, "PATCH", fmt.Sprintf("/api/records/opportunity/%.0f", other["id"]), map[string]any{"values": map[string]any{"stage_id": "Closed Won", "closed_reason": "Price"}})
	c.work()
	var failed string
	c.DB.QueryRow(`SELECT state || ': ' || error FROM flow_run WHERE record_id = ?`, other["id"]).Scan(&failed)
	if !strings.Contains(failed, "failed: Slack no longer accepts the app's token") {
		t.Errorf("a run after the token was revoked: %s", failed)
	}
	for _, x := range c.get(ana, "GET", "/api/connections", nil)["connections"].([]any) {
		if x := x.(map[string]any); x["system"] == "slack" && (x["state"] != "reconnect" || !strings.Contains(x["error"].(string), "was revoked") || strings.Contains(x["error"].(string), "token_revoked")) {
			t.Errorf("the Slack connection after its token was revoked: %v", x)
		}
	}

	// Disconnecting forgets the sealed secrets.
	c.ask(ana, "DELETE", fmt.Sprintf("/api/connections/%.0f", conn["id"]), nil)
	if n := c.count(`SELECT count(*) FROM integration WHERE kind = 'slack' AND secret IS NOT NULL`); n != 0 {
		t.Error("disconnecting Slack kept its secrets")
	}
	if status, _, _ := c.slack(slackSigning, time.Now(), command("UBEN", "find acme")); status != 401 {
		t.Errorf("after disconnecting, /slack answered %d", status)
	}
}

// fakeTeams answers as a Teams workflow's address does: it takes a card and answers 202.
type fakeTeams struct {
	srv    *httptest.Server
	mu     sync.Mutex
	posted []string
	gone   bool
}

func newTeams(t *testing.T) *fakeTeams {
	f := &fakeTeams{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.gone || r.URL.Query().Get("sig") != "s3cr3tsig" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		f.posted = append(f.posted, string(raw))
		w.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeTeams) hosts() map[string]string {
	return map[string]string{"default1234.ab.environment.api.powerplatform.com": f.srv.URL}
}

func (f *fakeTeams) address() string {
	return "https://default1234.ab.environment.api.powerplatform.com:443/powerautomate/automations/direct/workflows/5d2f/triggers/manual/paths/invoke?api-version=1&sp=%2Ftriggers%2Fmanual%2Frun&sv=1.0&sig=s3cr3tsig"
}

func (f *fakeTeams) cards() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string{}, f.posted...)
}

func TestATeamsChannelGetsCards(t *testing.T) {
	c, _, tm := slackCRM(t)
	for _, bad := range []string{"http://default1234.ab.environment.api.powerplatform.com/x", "https://prod-12.westus.logic.azure.com:443/workflows/1/triggers/manual/paths/invoke?sig=x",
		"https://evil.example/?environment.api.powerplatform.com", "https://environment.api.powerplatform.com.evil.example/x", "https://user:pw@default1234.ab.environment.api.powerplatform.com/x"} {
		if status, _, fields := c.ask(ana, "POST", "/api/setup/teams", map[string]any{"name": "Bad", "url": bad}); status != 400 || fields != "url" {
			t.Errorf("%s was taken: %d", bad, status)
		}
	}
	id := c.get(ana, "POST", "/api/setup/teams", map[string]any{"name": "Wins", "url": tm.address()})["id"]
	if status, said, _ := c.ask(ben, "POST", "/api/setup/teams", map[string]any{"name": "Mine", "url": tm.address()}); status != 403 {
		t.Errorf("a sales rep made a Teams channel: %d %s", status, said)
	}
	teams := c.get(ana, "GET", "/api/connections", nil)["teams"].(map[string]any)
	channels := teams["channels"].([]any)
	if len(channels) != 1 || teams["commands"] != false || channels[0].(map[string]any)["host"] != "default1234.ab.environment.api.powerplatform.com" ||
		strings.Contains(fmt.Sprint(teams), "s3cr3tsig") {
		t.Errorf("Teams in Connections: %v", teams)
	}
	if status, said, _ := c.ask(ana, "POST", fmt.Sprintf("/api/setup/teams/%.0f/test", id), nil); status != 204 || len(tm.cards()) != 1 {
		t.Errorf("Test: %d %s, %d cards", status, said, len(tm.cards()))
	}
	tm.mu.Lock()
	tm.gone = true
	tm.mu.Unlock()
	if status, said, _ := c.ask(ana, "POST", fmt.Sprintf("/api/setup/teams/%.0f/test", id), nil); status != 400 || !strings.Contains(said, "no longer takes cards") {
		t.Errorf("Test of a removed workflow: %d %s", status, said)
	}
	c.ask(ana, "DELETE", fmt.Sprintf("/api/setup/teams/%.0f", id), nil)
	if n := c.count(`SELECT count(*) FROM webhook WHERE kind = 'teams' AND length(secret) > 0`); n != 0 {
		t.Error("a removed Teams channel kept its address")
	}
}

// fakeZoom answers as Zoom's OAuth and API hosts do, in the words a real free account
// answered on December 9, 2026 (docs/integrations/ZOOM.md).
type fakeZoom struct {
	t        *testing.T
	srv      *httptest.Server
	mu       sync.Mutex
	users    []string
	basic    []string // the users on Zoom's Basic plan (type 1), whose meetings end after 40 minutes
	scopes   []string // what the app was given in Zoom's Marketplace
	made     []map[string]any
	held     map[int64]map[string]any    // each scheduled meeting as Zoom holds it, by its id
	meetings map[string][]map[string]any // a host's email to their finished meetings
	people   map[string][]map[string]any // a meeting's UUID to who came
	files    map[string][]map[string]any // a meeting's UUID to its recording's files
	tokens   int
	minted   map[string][]string // each token's scopes, as the app had them when it was asked for
	paid     bool
	limited  int    // the next report calls answer 429
	broken   int    // the next report calls fail on Zoom's side
	nextPage string // what a report names as its next page, once
	asked    []string
	joinAt   string // the host its meeting links are at
}

func newZoom(t *testing.T) *fakeZoom {
	f := &fakeZoom{t: t, users: []string{ana.Email, ben.Email}, paid: true, joinAt: "us06web.zoom.us", meetings: map[string][]map[string]any{}, people: map[string][]map[string]any{}, files: map[string][]map[string]any{},
		held: map[int64]map[string]any{}, minted: map[string][]string{}, scopes: []string{"user:read:list_users:admin", "user:read:user:admin", "meeting:write:meeting:admin", "meeting:update:meeting:admin", "meeting:delete:meeting:admin",
			"meeting:read:list_past_participants:admin", "report:read:user:admin", "cloud_recording:read:list_recording_files:admin"}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeZoom) hosts() map[string]string {
	return map[string]string{"zoom.us": f.srv.URL, "api.zoom.us": f.srv.URL, "us06web.zoom.us": f.srv.URL, "ssrweb.zoom.us": f.srv.URL}
}

func (f *fakeZoom) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, r.Method+" "+r.URL.Path)
	w.Header().Set("Content-Type", "application/json")
	write := func(status int, v any) {
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(v)
	}
	if r.URL.Path == "/oauth/token" {
		if id, secret, _ := r.BasicAuth(); id != "zoomClient01" || secret != "zoomSecret0123456789abcd" || r.FormValue("grant_type") != "account_credentials" || r.FormValue("account_id") != "zoomAccount01" {
			write(400, map[string]any{"reason": "Invalid client_id or client_secret", "error": "invalid_client"})
			return
		}
		f.tokens++
		f.minted[fmt.Sprint("zoom-token-", f.tokens)] = slices.Clone(f.scopes)
		write(200, map[string]any{"access_token": fmt.Sprint("zoom-token-", f.tokens), "token_type": "bearer", "expires_in": 3599, "scope": strings.Join(f.scopes, " "), "api_url": "https://api.zoom.us"})
		return
	}
	switch path := r.URL.Path; {
	case strings.HasPrefix(path, "/rec/download/"):
		if r.Header.Get("Authorization") == "" {
			write(401, map[string]any{"code": 124, "message": "Invalid access token."})
			return
		}
		if path == "/rec/download/first" {
			http.Redirect(w, r, "https://ssrweb.zoom.us/rec/download/second", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/vtt")
		io.WriteString(w, "WEBVTT\n\n1\n00:00:01.000 --> 00:00:04.000\nAna Ortiz: Thanks for coming, Dana.\n\n2\n00:00:05.000 --> 00:00:09.000\nDana Diaz: Transcriptmark, the ovens look right.\n")
		return
	case !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer zoom-token-"):
		write(401, map[string]any{"code": 124, "message": "Invalid access token."})
	case lacks(f.minted[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")], r.Method, path) != "":
		need := lacks(f.minted[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")], r.Method, path)
		write(400, map[string]any{"code": 4711, "message": fmt.Sprintf("Invalid access token, does not contain scopes:[%s, %s:admin].", need, need)})
	case path == "/v2/users":
		var users []any
		// The first is the account's owner (role 0), each named as its address's first part.
		for i, u := range f.users {
			users = append(users, map[string]any{"email": u, "status": "active", "type": map[bool]int{true: 1, false: 2}[slices.Contains(f.basic, u)],
				"first_name": strings.Split(u, "@")[0], "last_name": "", "role_id": map[bool]string{true: "0", false: "2"}[i == 0]})
		}
		write(200, map[string]any{"total_records": len(users), "users": users, "next_page_token": ""})
	case strings.HasPrefix(path, "/v2/users/") && strings.HasSuffix(path, "/meetings") && r.Method == "POST":
		var in map[string]any
		json.NewDecoder(r.Body).Decode(&in)
		in["host"] = strings.TrimSuffix(strings.TrimPrefix(path, "/v2/users/"), "/meetings")
		if !slices.Contains(f.users, in["host"].(string)) {
			write(404, map[string]any{"code": 1001, "message": fmt.Sprintf("User does not exist: %s.", in["host"])})
			return
		}
		f.made = append(f.made, in)
		id := int64(85000000000 + len(f.made))
		f.held[id] = map[string]any{"topic": in["topic"], "start_time": in["start_time"], "duration": in["duration"], "timezone": in["timezone"]}
		write(201, map[string]any{"id": id, "uuid": fmt.Sprintf("uuid%d==", id), "join_url": fmt.Sprintf("https://%s/j/%d?pwd=abc", f.joinAt, id), "start_url": "https://us06web.zoom.us/s/x",
			"topic": in["topic"], "type": 2, "start_time": in["start_time"], "duration": in["duration"], "timezone": in["timezone"]})
	case strings.HasPrefix(path, "/v2/meetings/") && (r.Method == "PATCH" || r.Method == "DELETE"):
		id, _ := strconv.ParseInt(strings.TrimPrefix(path, "/v2/meetings/"), 10, 64)
		held, ok := f.held[id]
		switch {
		case !ok:
			write(404, map[string]any{"code": 3001, "message": fmt.Sprintf("Meeting does not exist: %d.", id)})
		case r.Method == "DELETE":
			delete(f.held, id)
			w.WriteHeader(204)
		default:
			json.NewDecoder(r.Body).Decode(&held)
			w.WriteHeader(204)
		}
	case strings.HasPrefix(path, "/v2/report/users/"):
		if !f.paid {
			write(400, map[string]any{"code": 200, "message": "Only available for Paid or ZMP account: zoomAccount01."})
			return
		}
		if f.broken > 0 {
			f.broken--
			write(500, map[string]any{"code": 500, "message": "Internal error"})
			return
		}
		if f.limited > 0 {
			f.limited--
			w.Header().Set("Retry-After", "1")
			write(429, map[string]any{"code": 429, "message": "You have reached the maximum per-second rate limit for this API. Try again later."})
			return
		}
		email := strings.TrimSuffix(strings.TrimPrefix(path, "/v2/report/users/"), "/meetings")
		next := ""
		if r.URL.Query().Get("next_page_token") == "" {
			next, f.nextPage = f.nextPage, ""
		}
		meetings := f.meetings[email]
		if r.URL.Query().Get("next_page_token") != "" {
			meetings = nil
		}
		write(200, map[string]any{"meetings": meetings, "next_page_token": next})
	case strings.HasPrefix(path, "/v2/past_meetings/") && strings.HasSuffix(path, "/participants"):
		uuid, _ := url.PathUnescape(strings.TrimSuffix(strings.TrimPrefix(r.URL.EscapedPath(), "/v2/past_meetings/"), "/participants"))
		uuid, _ = url.PathUnescape(uuid)
		write(200, map[string]any{"participants": f.people[uuid], "next_page_token": ""})
	case strings.HasPrefix(path, "/v2/meetings/") && strings.HasSuffix(path, "/recordings"):
		uuid, _ := url.PathUnescape(strings.TrimSuffix(strings.TrimPrefix(r.URL.EscapedPath(), "/v2/meetings/"), "/recordings"))
		uuid, _ = url.PathUnescape(uuid)
		files, ok := f.files[uuid]
		if !ok {
			write(404, map[string]any{"code": 3301, "message": "This recording does not exist."})
			return
		}
		write(200, map[string]any{"uuid": uuid, "share_url": "https://us06web.zoom.us/rec/share/abc", "recording_files": files})
	default:
		write(404, map[string]any{"code": 300, "message": "No such thing."})
	}
}

// lacks is the scope a call needs that a token doesn't have, without its ":admin", as Zoom
// names the pair in its refusal; empty when it has it.
func lacks(scopes []string, method, path string) string {
	need := ""
	switch {
	case method == "POST" && strings.HasSuffix(path, "/meetings"):
		need = "meeting:write:meeting"
	case method == "PATCH" && strings.HasPrefix(path, "/v2/meetings/"):
		need = "meeting:update:meeting"
	case method == "DELETE" && strings.HasPrefix(path, "/v2/meetings/"):
		need = "meeting:delete:meeting"
	}
	if need == "" || slices.Contains(scopes, need+":admin") {
		return ""
	}
	return need
}

// zoomCRM is a CRM with Zoom connected.
func zoomCRM(t *testing.T) (*crm, *fakeZoom) {
	c := start(t)
	c.roster(ana, ben, rep, vic)
	z := newZoom(t)
	c.e.Hosts = z.hosts()
	c.get(ana, "PUT", "/api/setup/connections/zoom", map[string]any{"account_id": "zoomAccount01", "client_id": "zoomClient01", "client_secret": "zoomSecret0123456789abcd"})
	c.get(ana, "POST", "/api/setup/connections/zoom/test", nil)
	return c, z
}

// meetings works the Zoom job until it waits for its next fifteen minutes.
func (c *crm) meetings() {
	c.t.Helper()
	for range 5 {
		c.DB.Exec(`UPDATE job SET run_at = ? WHERE kind = 'zoom_meetings'`, time.Now().UTC().Format(time.RFC3339))
		for c.get(ana, "POST", "/api/work", nil)["more"] == true {
		}
		var next string
		c.DB.QueryRow(`SELECT run_at FROM job WHERE kind = 'zoom_meetings'`).Scan(&next)
		if at, _ := time.Parse(time.RFC3339, next); at.After(time.Now().Add(10 * time.Minute)) {
			return
		}
	}
}

func TestAZoomMeetingShowsWhoCame(t *testing.T) {
	c, z := zoomCRM(t)
	var zoomConn map[string]any
	for _, x := range c.get(ana, "GET", "/api/connections", nil)["connections"].([]any) {
		if x.(map[string]any)["system"] == "zoom" {
			zoomConn = x.(map[string]any)
		}
	}
	if zoomConn == nil || zoomConn["account"] != "zoomAccount01" || zoomConn["state"] != "connected" || len(zoomConn["granted"].([]any)) != 8 {
		t.Fatalf("the Zoom connection: %v", zoomConn)
	}
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme"}})
	dana := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"first_name": "Dana", "last_name": "Diaz", "email": "dana@acme.example", "account_id": acme["id"]}})
	start := time.Now().Add(-2 * time.Hour).UTC().Truncate(time.Minute)
	event := c.get(ana, "POST", "/api/records/event", map[string]any{"values": map[string]any{"subject": "Ovens demo", "type": "Meeting", "start_at": start.Format(time.RFC3339),
		"end_at": start.Add(45 * time.Minute).Format(time.RFC3339), "who_id": dana["id"]}})
	made := c.get(ana, "POST", fmt.Sprintf("/api/events/%.0f/zoom", event["id"]), nil)
	link, _ := made["meeting_url"].(string)
	if !strings.HasPrefix(link, "https://us06web.zoom.us/j/85000000001") || z.made[0]["host"] != ana.Email || z.made[0]["duration"] != float64(45) {
		t.Fatalf("the Zoom link: %v; made %v", made, z.made)
	}
	if got := c.get(ana, "GET", fmt.Sprintf("/api/records/event/%.0f", event["id"]), nil); got["meeting_url"] != link {
		t.Errorf("the event's link: %v", got["meeting_url"])
	}
	if status, _, _ := c.ask(ana, "POST", fmt.Sprintf("/api/events/%.0f/zoom", event["id"]), nil); status != 409 {
		t.Errorf("a second Zoom link was made: %d", status)
	}
	other := c.get(ana, "POST", "/api/records/event", map[string]any{"values": map[string]any{"subject": "Ana's own", "start_at": start.Format(time.RFC3339), "end_at": start.Add(time.Hour).Format(time.RFC3339)}})
	if status, _, _ := c.ask(vic, "POST", fmt.Sprintf("/api/events/%.0f/zoom", other["id"]), nil); status != 403 && status != 404 || len(z.made) != 1 {
		t.Errorf("Vic made a link on Ana's event: %d, %d meetings made", status, len(z.made))
	}

	// It ends: who came and for how long, the recording and its transcript, on the event, on
	// Dana and on Acme; a slash in its UUID taken as Zoom says.
	uuid := "4444AAA/BBBcccDDD//EE=="
	z.mu.Lock()
	z.meetings[ana.Email] = []map[string]any{{"uuid": uuid, "id": 85000000001, "topic": "Ovens demo", "start_time": start.Format(time.RFC3339), "duration": 42, "participants_count": 2}}
	z.people[uuid] = []map[string]any{{"name": "Ana Ortiz", "user_email": ana.Email, "duration": 2520}, {"name": "Dana Diaz", "user_email": "dana@acme.example", "duration": 1500},
		{"name": "Dana Diaz", "user_email": "dana@acme.example", "duration": 900}, {"name": "Phone caller", "user_email": "", "duration": 600}}
	z.files[uuid] = []map[string]any{{"file_type": "MP4", "play_url": "https://us06web.zoom.us/rec/play/abc", "download_url": "https://us06web.zoom.us/rec/download/mp4"},
		{"file_type": "TRANSCRIPT", "download_url": "https://us06web.zoom.us/rec/download/first"}}
	z.limited = 1
	z.mu.Unlock()
	c.meetings()
	var body, rec string
	var seconds int
	c.DB.QueryRow(`SELECT i.body, coalesce(i.url, ''), coalesce(i.duration_seconds, 0) FROM item i WHERE i.ref = ?`, "zoom:"+uuid).Scan(&body, &rec, &seconds)
	if !strings.Contains(body, "Dana Diaz · 40 min") || !strings.Contains(body, "Ana Ortiz · 42 min") || !strings.Contains(body, "Phone caller · 10 min") ||
		!strings.Contains(body, "Dana Diaz: Transcriptmark") || strings.Contains(body, "-->") || rec != "https://us06web.zoom.us/rec/share/abc" || seconds != 42*60 {
		t.Errorf("the meeting kept: %q %q %d", body, rec, seconds)
	}
	for _, on := range []string{fmt.Sprintf("event/%.0f", event["id"]), fmt.Sprintf("contact/%.0f", dana["id"]), fmt.Sprintf("account/%.0f", acme["id"])} {
		if line := c.get(ana, "GET", "/api/records/"+on+"/timeline", nil); !strings.Contains(fmt.Sprint(line), "Transcriptmark") {
			t.Errorf("%s's timeline lacks the meeting: %v", on, line)
		}
	}
	// Read again, it is kept once.
	c.DB.Exec(`UPDATE connection SET sync_position = '' WHERE integration_id = (SELECT id FROM integration WHERE kind = 'zoom')`)
	c.meetings()
	if n := c.count(`SELECT count(*) FROM item WHERE ref = ?`, "zoom:"+uuid); n != 1 {
		t.Errorf("the meeting was kept %d times", n)
	}
	// A meeting with strangers only is its host's alone, on nothing, to file.
	z.mu.Lock()
	z.meetings[ben.Email] = []map[string]any{{"uuid": "strangers==", "id": 9, "topic": "Lunch", "start_time": start.Format(time.RFC3339), "duration": 30}}
	z.people["strangers=="] = []map[string]any{{"name": "Somebody", "user_email": "somebody@elsewhere.example", "duration": 1800}}
	z.mu.Unlock()
	c.meetings()
	if n := c.count(`SELECT count(*) FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.ref = 'zoom:strangers==' AND c.private_user_id = (SELECT id FROM _user WHERE email = ?)
		AND NOT EXISTS (SELECT 1 FROM conversation_link WHERE conversation_id = c.id)`, ben.Email); n != 1 {
		t.Error("a meeting with strangers is not its host's alone")
	}

	// A booking page set to Zoom books with a Zoom link.
	page := c.get(ana, "POST", "/api/booking-pages", map[string]any{"slug": "ana-zoom", "name": "Intro", "minutes": []int{30}, "meeting": "zoom", "notice_minutes": 0, "days_ahead": 14})
	_, shown, _ := c.visit("GET", "/book/ana-zoom", nil, "203.0.113.9")
	times := c.times(shown)
	if len(times) == 0 {
		t.Fatalf("the page %v offers no times", page)
	}
	if status, said, _ := c.visit("POST", "/book/ana-zoom", url.Values{"start": {times[0]}, "minutes": {"30"}, "name": {"Lee Chen"}, "email": {"lee@chen.example"}}, "203.0.113.9"); status >= 400 {
		t.Fatalf("booking: %d %s", status, said)
	}
	var booked string
	c.DB.QueryRow(`SELECT coalesce(meeting_url, '') FROM event WHERE booking_page_id = ?`, page["id"]).Scan(&booked)
	if !strings.HasPrefix(booked, "https://us06web.zoom.us/j/") {
		t.Errorf("the booked meeting's link: %q", booked)
	}

	// A free account: nothing failed. Links work, and who came is said to need a paid plan,
	// with no stretch to try again, since trying again can't help.
	z.mu.Lock()
	z.paid = false
	z.mu.Unlock()
	c.DB.Exec(`UPDATE connection SET sync_position = '' WHERE integration_id = (SELECT id FROM integration WHERE kind = 'zoom')`)
	c.meetings()
	zoomNow := func() (map[string]any, map[string]any) {
		var conn, app map[string]any
		got := c.get(ana, "GET", "/api/connections", nil)
		for _, x := range got["connections"].([]any) {
			if x := x.(map[string]any); x["system"] == "zoom" {
				conn = x
			}
		}
		for _, x := range got["apps"].([]any) {
			if x := x.(map[string]any); x["kind"] == "zoom" {
				app = x
			}
		}
		return conn, app
	}
	if conn, app := zoomNow(); conn["state"] != "connected" || app["state"] != "ready" || !strings.Contains(conn["error"].(string), "Pro plan") || len(conn["failures"].([]any)) != 0 {
		t.Errorf("Zoom on a free plan: %v; its app %v", conn, app["state"])
	}
	free := c.get(ana, "POST", "/api/records/event", map[string]any{"values": map[string]any{"subject": "On the free plan", "type": "Meeting", "start_at": start.AddDate(0, 0, 3).Format(time.RFC3339),
		"end_at": start.AddDate(0, 0, 3).Add(30 * time.Minute).Format(time.RFC3339)}})
	if made := c.get(ana, "POST", fmt.Sprintf("/api/events/%.0f/zoom", free["id"]), nil); !strings.HasPrefix(fmt.Sprint(made["meeting_url"]), "https://us06web.zoom.us/j/") {
		t.Errorf("a meeting link on a free plan: %v", made)
	}
	// Paid again, the next pass reads who came, and the plan's line goes.
	z.mu.Lock()
	z.paid = true
	z.mu.Unlock()
	c.meetings()
	if conn, _ := zoomNow(); conn["error"] != "" {
		t.Errorf("Zoom paid again still says %q", conn["error"])
	}
	// Zoom failing on its side: a stretch said in plain words, which Retry reads again.
	z.mu.Lock()
	z.broken = 3
	z.mu.Unlock()
	c.DB.Exec(`UPDATE connection SET sync_position = '' WHERE integration_id = (SELECT id FROM integration WHERE kind = 'zoom')`)
	c.meetings()
	if conn, _ := zoomNow(); len(conn["failures"].([]any)) == 0 || !strings.HasSuffix(conn["failures"].([]any)[0].(map[string]any)["error"].(string), "Zoom had a problem on its side: Internal error.") {
		t.Errorf("a stretch Zoom failed on its side: %v", conn["failures"])
	}
	// It reads every quarter of an hour, so a stretch that failed says when it is tried again, never that it was given up.
	if n := c.count(`SELECT count(*) FROM sync_failure WHERE stream = 'meetings' AND retry_at IS NULL`); n != 0 {
		t.Errorf("%d stretches of meetings say they were given up while Zoom is still read", n)
	}
	// Retry reads the window again.
	z.mu.Lock()
	z.broken = 0
	z.mu.Unlock()
	var failure float64
	c.DB.QueryRow(`SELECT id FROM sync_failure WHERE stream = 'meetings'`).Scan(&failure)
	if status, said, _ := c.ask(ana, "POST", fmt.Sprintf("/api/connections/failures/%.0f/retry", failure), nil); status != 204 {
		t.Errorf("Retry: %d %s", status, said)
	}
	c.meetings()
	if n := c.count(`SELECT count(*) FROM sync_failure WHERE stream = 'meetings'`); n != 0 {
		t.Errorf("%d failures are left after a pass that read everyone", n)
	}

	// Credentials Zoom no longer takes: a connection to make again, not a crash.
	c.DB.Exec(`UPDATE connection SET token = NULL`)
	c.get(ana, "PUT", "/api/setup/connections/zoom", map[string]any{"account_id": "zoomAccount01", "client_id": "zoomClient01", "client_secret": "zoomSecretWRONGWRONGWRONG"})
	if status, said, _ := c.ask(ana, "POST", "/api/setup/connections/zoom/test", nil); status != 409 || !strings.Contains(said, "no longer accepts") {
		t.Errorf("Test with a wrong secret: %d %s", status, said)
	}
	c.meetings()
	for _, x := range c.get(ana, "GET", "/api/connections", nil)["connections"].([]any) {
		if x := x.(map[string]any); x["system"] == "zoom" && x["state"] != "reconnect" {
			t.Errorf("Zoom after its secret changed: %v", x)
		}
	}
}

// Zoom's meetings, captured: one joins the invite synced from Google by the number in its link,
// whose names say who a guest with no address was; a guest dialling in is the contact with that
// number; colleagues alone leave nothing, on an event made here or when a colleague is also a
// contact; a guest known only by whole name is a guess at the account's contact, confirmed by a
// press; and guests known only by name, with no invite, are their host's question, whose
// transcript is read only on their yes.
func TestZoomCaptureMatchesWhoCame(t *testing.T) {
	c, g := google(t)
	z := newZoom(t)
	for host, at := range z.hosts() {
		c.e.Hosts[host] = at
	}
	c.get(ana, "PUT", "/api/setup/connections/zoom", map[string]any{"account_id": "zoomAccount01", "client_id": "zoomClient01", "client_secret": "zoomSecret0123456789abcd"})
	c.get(ana, "POST", "/api/setup/connections/zoom/test", nil)
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme"}})
	dana := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"first_name": "Dana", "last_name": "Diaz", "email": "dana@acme.example", "account_id": acme["id"]}})
	marcus := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"first_name": "Marcus", "last_name": "Lee", "phone": "(307) 555-0100", "account_id": acme["id"]}})
	paul := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"first_name": "Paul", "last_name": "Grant", "email": "paul@acme.example", "account_id": acme["id"]}})
	// Ben is a colleague, and a contact too, from before he joined.
	c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Hale", "email": ben.Email}})
	start := time.Now().Add(-3 * time.Hour).UTC().Truncate(time.Minute)
	g.mu.Lock()
	g.events = append(g.events, &fakeEvent{ID: "zinv", Summary: "Ovens review", Start: start.Format(time.RFC3339), End: start.Add(time.Hour).Format(time.RFC3339), Busy: true,
		Location: "https://us06web.zoom.us/j/81234567890?pwd=Zm9v", Attendees: []string{ana.Email, "dana@acme.example", "lee@chen.example"},
		Names: map[string]string{"lee@chen.example": "Lee Chen", "dana@acme.example": "Dana Diaz"}})
	g.eventLog = append(g.eventLog, "zinv")
	g.mu.Unlock()
	c.sync()
	var invite float64
	if err := c.DB.QueryRow(`SELECT record_id FROM external_ref WHERE ref = 'zoom:meeting:81234567890'`).Scan(&invite); err != nil {
		t.Fatalf("the synced invite does not know its Zoom meeting: %v", err)
	}
	made := c.get(ana, "POST", "/api/records/event", map[string]any{"values": map[string]any{"subject": "Team stand-up", "type": "Meeting", "start_at": start.Format(time.RFC3339), "end_at": start.Add(15 * time.Minute).Format(time.RFC3339)}})
	c.get(ana, "POST", fmt.Sprintf("/api/events/%.0f/zoom", made["id"]), nil)

	z.mu.Lock()
	z.meetings[ana.Email] = []map[string]any{
		{"uuid": "invited==", "id": 81234567890, "topic": "Ovens review", "start_time": start.Format(time.RFC3339), "duration": 50},
		{"uuid": "standup==", "id": 85000000001, "topic": "Team stand-up", "start_time": start.Format(time.RFC3339), "duration": 15},
		{"uuid": "twohats==", "id": 11, "topic": "Catch-up", "start_time": start.Format(time.RFC3339), "duration": 20},
		{"uuid": "names==", "id": 12, "topic": "Walkthrough", "start_time": start.Format(time.RFC3339), "duration": 40},
		{"uuid": "forget==", "id": 13, "topic": "Coffee", "start_time": start.Format(time.RFC3339), "duration": 20},
	}
	z.people["invited=="] = []map[string]any{{"name": "Ana Ortiz", "user_email": ana.Email, "duration": 3000}, {"name": "Dana Diaz", "user_email": "dana@acme.example", "duration": 2900},
		{"name": "Lee Chen", "user_email": "", "duration": 2400}, {"name": "+1 307-555-0100", "user_email": "", "duration": 1200}, {"name": "Paul Grant", "user_email": "", "duration": 600}}
	z.people["standup=="] = []map[string]any{{"name": "Ana Ortiz", "user_email": ana.Email, "duration": 900}, {"name": "Ben Hale", "user_email": ben.Email, "duration": 900}}
	z.people["twohats=="] = []map[string]any{{"name": "Ana Ortiz", "user_email": ana.Email, "duration": 1200}, {"name": "Ben Hale", "user_email": ben.Email, "duration": 1200}}
	z.people["names=="] = []map[string]any{{"name": "Ana Ortiz", "user_email": ana.Email, "duration": 2400}, {"name": "Sam Rivers", "user_email": "", "duration": 2400}}
	z.people["forget=="] = []map[string]any{{"name": "Ana Ortiz", "user_email": ana.Email, "duration": 1200}, {"name": "Iris", "user_email": "", "duration": 1200}}
	z.files["names=="] = []map[string]any{{"file_type": "TRANSCRIPT", "download_url": "https://us06web.zoom.us/rec/download/first"}}
	z.mu.Unlock()
	c.meetings()

	var item, conversation float64
	if err := c.DB.QueryRow(`SELECT id, conversation_id FROM item WHERE ref = 'zoom:invited=='`).Scan(&item, &conversation); err != nil {
		t.Fatalf("the meeting of the synced invite was not kept: %v", err)
	}
	if n := c.count(`SELECT count(*) FROM conversation_link WHERE conversation_id = ? AND record_id IN (?, ?, ?)`, conversation, invite, dana["id"], marcus["id"]); n != 3 {
		t.Errorf("the meeting is on %d of its event, Dana and Marcus (by his number)", n)
	}
	if n := c.count(`SELECT count(*) FROM participant p JOIN endpoint ep ON ep.id = p.endpoint_id WHERE p.item_id = ? AND ep.address = 'lee@chen.example' AND p.seconds = 2400`, item); n != 1 {
		t.Error("the guest with no address is not the invite's Lee Chen")
	}
	for _, uuid := range []string{"standup==", "twohats=="} {
		if n := c.count(`SELECT count(*) FROM item WHERE ref = ?`, "zoom:"+uuid); n != 0 {
			t.Errorf("a meeting of colleagues alone, %s, was kept", uuid)
		}
	}
	// Paul is a guess, said with a question mark, until it is confirmed; then the meeting is on him.
	timeline := c.get(ana, "GET", fmt.Sprintf("/api/records/event/%.0f/timeline", invite), nil)
	var guessed float64
	for _, line := range timeline["past"].([]any) {
		for _, who := range asList(line.(map[string]any)["attended"]) {
			if g, ok := who.(map[string]any)["guess"].(map[string]any); ok && g["id"] == paul["id"] {
				guessed = who.(map[string]any)["endpoint_id"].(float64)
			}
		}
	}
	if guessed == 0 || c.count(`SELECT count(*) FROM conversation_link WHERE conversation_id = ? AND record_id = ?`, conversation, paul["id"]) != 0 {
		t.Fatalf("Paul is not a guess on the timeline, or is taken as him already: %v", timeline["past"])
	}
	confirmed, _ := c.call(ana, "confirm_guest", map[string]any{"item": item, "endpoint": guessed, "yes": true})
	if !strings.Contains(confirmed, fmt.Sprintf(`/o/contact/%.0f"`, paul["id"])) || c.count(`SELECT count(*) FROM conversation_link WHERE conversation_id = ? AND record_id = ?`, conversation, paul["id"]) != 1 {
		t.Errorf("confirming Paul: %v", confirmed)
	}

	// Guests known only by name, and no invite: nothing is kept, and Ana is asked; the transcript is read only on her yes.
	if n := c.count(`SELECT count(*) FROM item WHERE ref IN ('zoom:names==', 'zoom:forget==')`); n != 0 {
		t.Error("a meeting of guests known only by name was kept before its host said so")
	}
	for _, asked := range z.asked {
		if strings.Contains(asked, "names") && strings.Contains(asked, "recordings") {
			t.Error("its transcript was read before its host said so")
		}
	}
	asks := c.get(ana, "GET", "/api/unfiled", nil)["asks"].([]any)
	if len(asks) != 2 || len(c.get(ben, "GET", "/api/unfiled", nil)["asks"].([]any)) != 0 {
		t.Fatalf("Ana's questions: %v", asks)
	}
	for _, a := range asks {
		a := a.(map[string]any)
		c.get(ana, "POST", fmt.Sprintf("/api/unfiled/zoom/%.0f", a["id"]), map[string]any{"keep": a["topic"] == "Walkthrough"})
	}
	if n := c.count(`SELECT count(*) FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.ref = 'zoom:names==' AND i.body LIKE '%Transcriptmark%' AND c.private_user_id IS NOT NULL`); n != 1 {
		t.Error("the meeting Ana kept is not hers, with its transcript")
	}
	c.DB.Exec(`UPDATE connection SET sync_position = '' WHERE integration_id = (SELECT id FROM integration WHERE kind = 'zoom')`)
	c.meetings()
	if n := c.count(`SELECT count(*) FROM zoom_ask`) + c.count(`SELECT count(*) FROM item WHERE ref = 'zoom:forget=='`); n != 0 {
		t.Error("the meeting Ana forgot was asked about or kept again")
	}
}

// A Zoom meeting follows its event, as a real account showed it must: a booker's move and the
// host's, a change of time or subject made here, and a cancel or a delete, which deletes it at
// Zoom; an event brought back from the bin has no link that leads nowhere. A host who isn't a
// Zoom user is told so and nothing is made, and an app without a scope the CRM needs is said at Test.
func TestAZoomMeetingFollowsItsEvent(t *testing.T) {
	c, z := zoomCRM(t)
	joined := regexp.MustCompile(`/j/(\d+)`)
	held := func(link string) map[string]any {
		t.Helper()
		id, _ := strconv.ParseInt(joined.FindStringSubmatch(link)[1], 10, 64)
		z.mu.Lock()
		defer z.mu.Unlock()
		return maps.Clone(z.held[id])
	}
	c.get(ana, "POST", "/api/booking-pages", map[string]any{"slug": "ana-zoom", "name": "Intro", "minutes": []int{30}, "meeting": "zoom", "notice_minutes": 0, "days_ahead": 14})
	day := time.Now().UTC().AddDate(0, 0, 2)
	for day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
		day = day.AddDate(0, 0, 1)
	}
	_, shown, _ := c.visit("GET", "/book/ana-zoom?tz=UTC&day="+day.Format(time.DateOnly), nil, "203.0.113.9")
	times := c.times(shown)
	if len(times) < 3 {
		t.Fatalf("the page offers %v", times)
	}
	_, _, to := c.visit("POST", "/book/ana-zoom", url.Values{"start": {times[0]}, "minutes": {"30"}, "name": {"Lee Chen"}, "email": {"lee@chen.example"}, "tz": {"Asia/Tokyo"}}, "203.0.113.9")
	token := managed.FindStringSubmatch(to)[1]
	var event float64
	var link string
	c.DB.QueryRow(`SELECT id, meeting_url FROM event WHERE booking_page_id IS NOT NULL`).Scan(&event, &link)
	if m := held(link); m["start_time"] != times[0] || m["duration"] != float64(30) || m["topic"] != "Intro with Lee Chen" || m["timezone"] != "UTC" {
		t.Fatalf("the booked meeting at Zoom: %v", m)
	}

	// The booker moves it, then the host does: Zoom's meeting follows each.
	if status, said, _ := c.visit("POST", "/book/manage/"+token, url.Values{"start": {times[2]}, "tz": {"Asia/Tokyo"}}, "203.0.113.9"); status != 303 {
		t.Fatalf("the booker moving it: %d %s", status, said)
	}
	c.drain()
	if m := held(link); m["start_time"] != times[2] || m["duration"] != float64(30) {
		t.Errorf("Zoom after the booker moved it: %v", m)
	}
	at := time.Now().UTC().Add(72 * time.Hour).Truncate(time.Hour).Format(time.RFC3339)
	if status, said, _ := c.ask(ana, "POST", fmt.Sprintf("/api/events/%.0f/booking/move", event), map[string]any{"start": at}); status != 204 {
		t.Fatalf("the host moving it: %d %s", status, said)
	}
	c.drain()
	if m := held(link); m["start_time"] != at || m["duration"] != float64(30) {
		t.Errorf("Zoom after the host moved it: %v", m)
	}
	// The booker cancels: the meeting is deleted at Zoom, and its link goes from the binned event.
	c.visit("POST", "/book/manage/"+token, url.Values{"do": {"cancel"}}, "203.0.113.9")
	c.drain()
	if m := held(link); m != nil {
		t.Errorf("a cancelled booking's meeting is still at Zoom: %v", m)
	}
	if got := c.text(`SELECT coalesce(meeting_url, '') FROM event WHERE id = ?`, event); got != "" {
		t.Errorf("a cancelled booking keeps the link of a meeting Zoom deleted: %s", got)
	}

	// An event of its own: renamed and moved here, Zoom follows; deleted, it is deleted there;
	// brought back from the bin, it has no link.
	start := time.Now().UTC().Add(96 * time.Hour).Truncate(time.Hour)
	demo := c.get(ana, "POST", "/api/records/event", map[string]any{"values": map[string]any{"subject": "Ovens demo", "type": "Meeting", "start_at": start.Format(time.RFC3339), "end_at": start.Add(time.Hour).Format(time.RFC3339)}})
	path := fmt.Sprintf("/api/records/event/%.0f", demo["id"])
	link = c.get(ana, "POST", fmt.Sprintf("/api/events/%.0f/zoom", demo["id"]), nil)["meeting_url"].(string)
	later := start.Add(26 * time.Hour)
	c.get(ana, "PATCH", path, map[string]any{"values": map[string]any{"subject": "Ovens demo, the second", "start_at": later.Format(time.RFC3339), "end_at": later.Add(45 * time.Minute).Format(time.RFC3339)}})
	c.drain()
	if m := held(link); m["start_time"] != later.Format(time.RFC3339) || m["duration"] != float64(45) || m["topic"] != "Ovens demo, the second" {
		t.Errorf("Zoom after the event changed: %v", m)
	}
	c.ask(ana, "DELETE", path, nil)
	c.drain()
	if m := held(link); m != nil {
		t.Errorf("a deleted event's meeting is still at Zoom: %v", m)
	}
	c.ask(ana, "POST", fmt.Sprintf("/api/bin/%.0f/restore", demo["id"]), nil)
	if got := c.get(ana, "GET", path, nil); got["meeting_url"] != nil {
		t.Errorf("an event back from the bin links to a meeting Zoom deleted: %v", got["meeting_url"])
	}

	// A meeting its host deleted at Zoom: the event moving is no failure.
	lunch := c.get(ana, "POST", "/api/records/event", map[string]any{"values": map[string]any{"subject": "Lunch", "start_at": start.Format(time.RFC3339), "end_at": start.Add(time.Hour).Format(time.RFC3339)}})
	link = c.get(ana, "POST", fmt.Sprintf("/api/events/%.0f/zoom", lunch["id"]), nil)["meeting_url"].(string)
	id, _ := strconv.ParseInt(joined.FindStringSubmatch(link)[1], 10, 64)
	z.mu.Lock()
	delete(z.held, id)
	z.mu.Unlock()
	c.get(ana, "PATCH", fmt.Sprintf("/api/records/event/%.0f", lunch["id"]), map[string]any{"values": map[string]any{"start_at": later.Format(time.RFC3339), "end_at": later.Add(time.Hour).Format(time.RFC3339)}})
	c.drain()
	if n := c.count(`SELECT count(*) FROM job WHERE kind = 'zoom_event' OR failed_at IS NOT NULL`); n != 0 {
		t.Errorf("%d jobs failed or wait over a meeting Zoom no longer has", n)
	}

	// Someone who isn't a Zoom user: said plainly, and nothing made.
	theirs := c.get(rep, "POST", "/api/records/event", map[string]any{"values": map[string]any{"subject": "Bo's call", "start_at": start.Format(time.RFC3339), "end_at": start.Add(time.Hour).Format(time.RFC3339)}})
	made := len(z.made)
	if status, said, _ := c.ask(rep, "POST", fmt.Sprintf("/api/events/%.0f/zoom", theirs["id"]), nil); status != 400 || !strings.Contains(said, "Bo Rhee isn't a Zoom user") || len(z.made) != made {
		t.Errorf("a meeting for someone who isn't a Zoom user: %d %s", status, said)
	}

	// An app without the scopes to move and delete meetings is said at Test, each by Zoom's name.
	z.mu.Lock()
	z.scopes = slices.DeleteFunc(z.scopes, func(s string) bool {
		return strings.HasPrefix(s, "meeting:update") || strings.HasPrefix(s, "meeting:delete")
	})
	z.mu.Unlock()
	if status, said, _ := c.ask(ana, "POST", "/api/setup/connections/zoom/test", nil); status != 400 || !strings.Contains(said, "meeting:update:meeting:admin, meeting:delete:meeting:admin") {
		t.Errorf("Test with scopes missing: %d %s", status, said)
	}
	// The scopes added at Zoom meanwhile: the token kept from before lacks them, and Zoom says so
	// (400, code 4711), so a new one is asked for and the move goes through.
	call := c.get(ana, "POST", "/api/records/event", map[string]any{"values": map[string]any{"subject": "Call", "start_at": start.Format(time.RFC3339), "end_at": start.Add(time.Hour).Format(time.RFC3339)}})
	link = c.get(ana, "POST", fmt.Sprintf("/api/events/%.0f/zoom", call["id"]), nil)["meeting_url"].(string)
	z.mu.Lock()
	z.scopes = append(z.scopes, "meeting:update:meeting:admin", "meeting:delete:meeting:admin")
	z.mu.Unlock()
	c.get(ana, "PATCH", fmt.Sprintf("/api/records/event/%.0f", call["id"]), map[string]any{"values": map[string]any{"start_at": later.Format(time.RFC3339), "end_at": later.Add(time.Hour).Format(time.RFC3339)}})
	c.drain()
	if m := held(link); m["start_time"] != later.Format(time.RFC3339) {
		t.Errorf("Zoom after a scope was added: %v", m)
	}
	// Zoom refusing to make one for a scope the app lacks names it, to whoever asked: no failure of the CRM's.
	z.mu.Lock()
	z.scopes = slices.DeleteFunc(z.scopes, func(s string) bool { return s == "meeting:write:meeting:admin" })
	z.mu.Unlock()
	c.DB.Exec(`UPDATE connection SET token = NULL`)
	another := c.get(ana, "POST", "/api/records/event", map[string]any{"values": map[string]any{"subject": "Another", "start_at": start.Format(time.RFC3339), "end_at": start.Add(time.Hour).Format(time.RFC3339)}})
	if status, said, _ := c.ask(ana, "POST", fmt.Sprintf("/api/events/%.0f/zoom", another["id"]), nil); status != 400 || !strings.Contains(said, "The app in Zoom lacks these scopes: meeting:write:meeting:admin.") {
		t.Errorf("a meeting Zoom refuses to make: %d %s", status, said)
	}

	// A booking page never offers Zoom for someone Zoom can't host.
	if status, said, fields := c.ask(rep, "POST", "/api/booking-pages", map[string]any{"slug": "bo-zoom", "name": "Intro", "minutes": []int{30}, "meeting": "zoom", "notice_minutes": 0, "days_ahead": 14}); status != 400 || fields != "meeting" || !strings.Contains(said, "Bo Rhee isn't a Zoom user") {
		t.Errorf("a booking page of Zoom for someone who isn't a Zoom user: %d %s %s", status, said, fields)
	}
}

// What Zoom does for each person is said where they choose a meeting: whether it can host
// them, and, on Zoom's Basic plan (a user of type 1), that a meeting ends after 40 minutes, said
// where a length is chosen and never refused. A booking page whose host Zoom no longer has says so.
func TestZoomSaysWhatItHostsAndForHowLong(t *testing.T) {
	c, z := zoomCRM(t)
	z.mu.Lock()
	z.basic = []string{ben.Email}
	z.mu.Unlock()
	if got := c.get(ana, "GET", "/api/zoom/me", nil); got["host"] != true || got["longest"] != nil {
		t.Errorf("Zoom for Ana, a licensed user: %v", got)
	}
	if got := c.get(ben, "GET", "/api/zoom/me", nil); got["host"] != true || got["longest"] != float64(40) {
		t.Errorf("Zoom for Ben, on Basic: %v", got)
	}
	if got := c.get(rep, "GET", "/api/zoom/me", nil); got["host"] != false || !strings.Contains(fmt.Sprint(got["why"]), "aren't a Zoom user") {
		t.Errorf("Zoom for Bo, no user there: %v", got)
	}
	zoomOf := func(who signed, slug string) map[string]any {
		t.Helper()
		var pages []BookingPageView
		raw, _ := json.Marshal(c.get(who, "GET", "/api/booking-pages", nil)["list"])
		json.Unmarshal(raw, &pages)
		for _, p := range pages {
			for _, l := range p.Links {
				if p.Slug == slug && l["kind"] == "zoom" {
					return l
				}
			}
		}
		return nil
	}
	// An hour on Basic is kept: the 40 minutes are said, nothing refused.
	c.get(ben, "POST", "/api/booking-pages", map[string]any{"slug": "ben-zoom", "name": "Demo", "minutes": []int{30, 60}, "meeting": "zoom", "notice_minutes": 0, "days_ahead": 14})
	if l := zoomOf(ben, "ben-zoom"); l["state"] != "ready" || l["longest"] != float64(40) {
		t.Errorf("Ben's page's Zoom: %v", l)
	}
	c.get(ana, "POST", "/api/booking-pages", map[string]any{"slug": "ana-zoom", "name": "Intro", "minutes": []int{60}, "meeting": "zoom", "notice_minutes": 0, "days_ahead": 14})
	if l := zoomOf(ana, "ana-zoom"); l["state"] != "ready" || l["longest"] != nil {
		t.Errorf("Ana's page's Zoom: %v", l)
	}
	// Ben taken out of the company's Zoom: his page says Zoom can't host his bookings.
	z.mu.Lock()
	z.users = []string{ana.Email}
	z.mu.Unlock()
	if l := zoomOf(ben, "ben-zoom"); l["state"] != "off" || !strings.Contains(fmt.Sprint(l["why"]), "Ben Hale isn't a Zoom user") {
		t.Errorf("the page of someone Zoom no longer has: %v", l)
	}
	// Without Zoom connected, nothing is said to host.
	none := start(t)
	none.roster(ana)
	if status, _, _ := none.ask(ana, "GET", "/api/zoom/me", nil); status != 409 {
		t.Errorf("Zoom's hosting without Zoom: %d", status)
	}
}

// Someone whose address isn't a user's in the company's Zoom (a gmail.com sign-in, say) is told
// that an Admin fixes it, and an Admin links them to one of the account's users: their links are
// then made for that user, and their booking pages may use Zoom. On an account of one user, an
// Admin Zoom can't host for is offered that user at once. Test names the account by its owner.
func TestAnAdminLinksSomeoneToAZoomUser(t *testing.T) {
	c, z := zoomCRM(t)
	if as := c.get(ana, "GET", "/api/setup/connections", nil)["apps"].([]any)[3].(map[string]any)["tested_as"]; as != ana.Email {
		t.Errorf("Zoom tested as %v, not the account's owner", as)
	}
	got := c.get(rep, "GET", "/api/zoom/me", nil)
	if got["host"] != false || !strings.Contains(fmt.Sprint(got["why"]), "An Admin links you to one of its users in Connections") || got["only"] != nil {
		t.Errorf("Zoom for Bo, no user there: %v", got)
	}
	bo := c.number(rep)
	person := func(id float64) map[string]any {
		for _, p := range c.get(ana, "GET", "/api/setup/zoom/hosts", nil)["people"].([]any) {
			if p := p.(map[string]any); p["id"] == id {
				return p
			}
		}
		return nil
	}
	hosts := c.get(ana, "GET", "/api/setup/zoom/hosts", nil)
	if users := hosts["users"].([]any); len(users) != 2 || users[0].(map[string]any)["email"] != ana.Email || users[0].(map[string]any)["name"] != "ana" {
		t.Errorf("the Zoom account's users: %v", users)
	}
	if p := person(bo); p["host"] != "" || p["linked"] != false {
		t.Errorf("Bo before a link: %v", p)
	}
	if p := person(c.number(ben)); p["host"] != ben.Email || p["linked"] != false {
		t.Errorf("Ben, a Zoom user by his own address: %v", p)
	}
	if status, _, field := c.ask(ana, "PUT", fmt.Sprintf("/api/setup/zoom/hosts/%.0f", bo), map[string]any{"zoom_email": "stranger@elsewhere.example"}); status != 400 || field != "zoom_email" {
		t.Errorf("a link to no user of the account: %d %s", status, field)
	}
	if status, _, _ := c.ask(rep, "PUT", fmt.Sprintf("/api/setup/zoom/hosts/%.0f", bo), map[string]any{"zoom_email": ben.Email}); status != 403 {
		t.Errorf("Bo linked himself: %d", status)
	}
	if status, _, _ := c.ask(ana, "PUT", "/api/setup/zoom/hosts/987654", map[string]any{"zoom_email": ben.Email}); status != 404 {
		t.Errorf("a link for nobody: %d", status)
	}
	c.get(ana, "PUT", fmt.Sprintf("/api/setup/zoom/hosts/%.0f", bo), map[string]any{"zoom_email": strings.ToUpper(ben.Email)})
	if p := person(bo); p["host"] != ben.Email || p["linked"] != true {
		t.Errorf("Bo once linked: %v", p)
	}
	if got := c.get(rep, "GET", "/api/zoom/me", nil); got["host"] != true || got["as"] != ben.Email {
		t.Errorf("Zoom for Bo, linked: %v", got)
	}
	start := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Minute)
	event := c.get(rep, "POST", "/api/records/event", map[string]any{"values": map[string]any{"subject": "Bo's demo", "start_at": start.Format(time.RFC3339), "end_at": start.Add(30 * time.Minute).Format(time.RFC3339)}})
	c.get(rep, "POST", fmt.Sprintf("/api/events/%.0f/zoom", event["id"]), nil)
	if made := z.made[len(z.made)-1]; made["host"] != ben.Email {
		t.Errorf("Bo's meeting was made for %v", made["host"])
	}
	c.get(rep, "POST", "/api/booking-pages", map[string]any{"slug": "bo-zoom", "name": "Intro", "minutes": []int{30}, "meeting": "zoom", "notice_minutes": 0, "days_ahead": 14})
	// The link taken off: Zoom knows Bo by his own address again, and can't host him.
	c.get(ana, "PUT", fmt.Sprintf("/api/setup/zoom/hosts/%.0f", bo), map[string]any{"zoom_email": ""})
	if got := c.get(rep, "GET", "/api/zoom/me", nil); got["host"] != false {
		t.Errorf("Zoom for Bo, unlinked: %v", got)
	}

	// An account of one user, not the Admin's address: that user is offered to the Admin, and to nobody else.
	z.mu.Lock()
	z.users = []string{ben.Email}
	z.mu.Unlock()
	if got := c.get(ana, "GET", "/api/zoom/me", nil); got["host"] != false || got["only"] != ben.Email {
		t.Errorf("Zoom for Ana on Ben's one-user account: %v", got)
	}
	if got := c.get(rep, "GET", "/api/zoom/me", nil); got["only"] != nil {
		t.Errorf("the only user offered to someone who can't link: %v", got)
	}
	c.get(ana, "PUT", fmt.Sprintf("/api/setup/zoom/hosts/%.0f", c.number(ana)), map[string]any{"zoom_email": ben.Email})
	if got := c.get(ana, "GET", "/api/zoom/me", nil); got["host"] != true || got["as"] != ben.Email {
		t.Errorf("Zoom for Ana, linked to the only user: %v", got)
	}
}

// BookingPageView is a booking page as its list answers it, for the tests that read its links.
type BookingPageView struct {
	Slug  string           `json:"slug"`
	Links []map[string]any `json:"links"`
}

// slackRaw is a request's body as Slack would send it, for tests that change it.
func slackRaw(secret string, at time.Time, body string) *http.Request {
	r := httptest.NewRequest("POST", "/slack", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	stamp := strconv.FormatInt(at.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("v0:" + stamp + ":" + body))
	r.Header.Set("X-Slack-Request-Timestamp", stamp)
	r.Header.Set("X-Slack-Signature", "v0="+hex.EncodeToString(mac.Sum(nil)))
	return r
}

var _ = base64.StdEncoding
