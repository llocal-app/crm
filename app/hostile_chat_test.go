package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Slack, Teams and Zoom driven by someone out to break them: requests signed with another
// workspace's secret, changed after signing, from the future, sent twice, oversized or
// nonsense; a Slack person the CRM doesn't know, or one who may not read the record named, and
// a link preview used to learn whether a record exists; Zoom naming pages and files on another
// host; and every secret looked for in what is answered and logged.

// capture collects what the server logs while the test runs.
func capture(t *testing.T) *bytes.Buffer {
	var b bytes.Buffer
	log.SetOutput(&b)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &b
}

func TestSlackIsHeardOnlyWhenSigned(t *testing.T) {
	out := capture(t)
	c, s, _ := slackCRM(t)
	jobs := func() int {
		return c.count(`SELECT count(*) FROM job WHERE kind = 'slack'`) + c.count(`SELECT count(*) FROM chat_seen`)
	}
	before, replies := jobs(), len(s.replies)
	// Another workspace's secret, a body changed after signing, a time from the future or the past.
	if status, said, _ := c.slack("0123456789abcdef0123456789abcdef", time.Now(), command("UBEN", "find acme")); status != 401 || strings.Contains(said, slackSigning) {
		t.Errorf("another app's signature: %d %s", status, said)
	}
	r := slackRaw(slackSigning, time.Now(), command("UBEN", "find acme"))
	changed := strings.Replace(command("UBEN", "find acme"), "UBEN", "UANA", 1)
	r.Body, r.ContentLength = httpBody(changed), int64(len(changed))
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Errorf("a body changed after signing: %d", w.Code)
	}
	for _, at := range []time.Time{time.Now().Add(6 * time.Minute), time.Now().Add(-6 * time.Minute), {}} {
		if status, _, _ := c.slack(slackSigning, at, command("UBEN", "find acme")); status != 401 {
			t.Errorf("a request signed at %s: %d", at, status)
		}
	}
	unsigned := httptest.NewRequest("POST", "/slack", strings.NewReader(command("UBEN", "find acme")))
	w = httptest.NewRecorder()
	c.ServeHTTP(w, unsigned)
	if w.Code != 401 {
		t.Errorf("a request with no signature: %d", w.Code)
	}
	if jobs() != before || len(s.replies) != replies {
		t.Errorf("refused requests left %d jobs and sent %d replies", jobs()-before, len(s.replies)-replies)
	}
	// The same request twice does its work once.
	same := command("UBEN", "find acme")
	at := time.Now()
	if status, _, _ := c.slack(slackSigning, at, same); status != 200 {
		t.Fatalf("a request: %d", status)
	}
	if status, said, _ := c.slack(slackSigning, at, same); status != 409 || !strings.Contains(said, "came before") {
		t.Errorf("the same request again: %d %s", status, said)
	}
	if len(s.replies) != replies+1 {
		t.Errorf("a request sent twice was answered %d times", len(s.replies)-replies)
	}
	// Signed, but from another workspace; or naming a reply address that isn't Slack's.
	other := strings.ReplaceAll(command("UBEN", "find acme"), "T0NORTH", "T0EVIL")
	if status, _, _ := c.slack(slackSigning, time.Now(), other); status != 403 {
		t.Errorf("another workspace's request: %d", status)
	}
	elsewhere := url.Values{"team_id": {"T0NORTH"}, "user_id": {"UBEN"}, "command": {"/crm"}, "text": {"find acme"}, "response_url": {"https://evil.example/hook"}}.Encode()
	if status, _, _ := c.slack(slackSigning, time.Now(), elsewhere); status != 400 {
		t.Errorf("a reply address that isn't Slack's: %d", status)
	}
	// Too big, or nonsense.
	if status, _, _ := c.slack(slackSigning, time.Now(), "text="+strings.Repeat("a", 300<<10)); status != 413 {
		t.Errorf("a huge body: %d", status)
	}
	for _, nonsense := range []string{`{"type": "event_callback", "event": [`, "payload=%7Bnot%20json", "%zz=1", `{"type":"url_verification","challenge":"` + strings.Repeat("c", 500) + `"}`} {
		if status, said, _ := c.slack(slackSigning, time.Now(), nonsense); status != 400 && !(status == 200 && said == "") {
			t.Errorf("%.30q answered %d %.60s", nonsense, status, said)
		}
	}
	if status, said, _ := c.slack(slackSigning, time.Now(), `{"token":"x","challenge":"ch4llenge","type":"url_verification"}`); status != 200 || said != `{"challenge":"ch4llenge"}` {
		t.Errorf("Slack's check of the address: %d %s", status, said)
	}

	// Someone the CRM doesn't know is told so, and nothing is done.
	cases := c.count(`SELECT count(*) FROM support_case`)
	c.slack(slackSigning, time.Now(), shortcut("USTRANGE", "create_case", "Make me a case"))
	if c.count(`SELECT count(*) FROM support_case`) != cases || !strings.Contains(s.lastReply(), "Nobody in the CRM has the email address") {
		t.Errorf("a stranger's Create case: %s", s.lastReply())
	}
	c.slack(slackSigning, time.Now(), command("USTRANGE", "find acme"))
	if reply := s.lastReply(); !strings.Contains(reply, "Nobody in the CRM") || strings.Contains(reply, "Acme") {
		t.Errorf("a stranger's find: %s", reply)
	}

	// Someone who may not read a record learns nothing of it: not its name, not that it is there.
	deal := c.get(ana, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Hiddenmark deal", "close_date": "2027-01-31", "stage_id": "Prospecting"}})
	kase := c.get(cy, "POST", "/api/records/case", map[string]any{"values": map[string]any{"subject": "Hiddenmark case"}})
	link := fmt.Sprintf("https://crm.example.llocal.app/o/opportunity/%.0f", deal["id"])
	none := "https://crm.example.llocal.app/o/opportunity/987654"
	var said []string
	for _, ask := range []string{button("UVIC", "take", fmt.Sprintf("opportunity:%.0f", deal["id"])), button("UVIC", "take", "opportunity:987654"),
		button("UBO", "done", fmt.Sprintf("case:%.0f", kase["id"])), button("UBO", "done", "case:987654"),
		shortcut("UVIC", "log_to_record", "Look "+link), shortcut("UVIC", "log_to_record", "Look "+none)} {
		c.slack(slackSigning, time.Now(), ask)
		said = append(said, s.lastReply())
	}
	for i := 0; i < len(said); i += 2 {
		if said[i] != said[i+1] || strings.Contains(said[i], "Hiddenmark") {
			t.Errorf("a record they may not read was told apart from none:\n%s\n%s", said[i], said[i+1])
		}
	}
	if got := c.get(ana, "GET", fmt.Sprintf("/api/records/opportunity/%.0f", deal["id"]), nil); got["owner_id"] != c.number(ana) {
		t.Errorf("Vic took Ana's deal: %v", got["owner_id"])
	}
	c.slack(slackSigning, time.Now(), command("UVIC", "find hiddenmark"))
	if strings.Contains(s.lastReply(), "Hiddenmark") {
		t.Errorf("Vic's find gave him Ana's deal: %s", s.lastReply())
	}
	unfurled := len(s.unfurls)
	c.slack(slackSigning, time.Now(), linkShared("UVIC", link))
	c.slack(slackSigning, time.Now(), linkShared("UVIC", none))
	c.slack(slackSigning, time.Now(), linkShared("USTRANGE", link))
	c.slack(slackSigning, time.Now(), linkShared("UANA", none, "https://crm.example.llocal.app.evil.example/o/opportunity/1", link+"/../../x"))
	if len(s.unfurls) != unfurled {
		t.Errorf("a link was previewed for someone who may not read it, or for nothing: %v", s.unfurls[unfurled:])
	}

	// No secret is in anything answered or logged.
	setup, _, _ := c.ask(ana, "GET", "/api/connections", nil)
	_, body, _ := c.ask(ana, "GET", "/api/connections", nil)
	text, _ := c.call(ana, "connection_setup", map[string]any{})
	for _, where := range []string{body, text, out.String(), fmt.Sprint(setup)} {
		if strings.Contains(where, slackBot) || strings.Contains(where, slackSigning) {
			t.Errorf("a Slack secret is in %.200s", where)
		}
	}
	if n := c.count(`SELECT count(*) FROM job WHERE kind = 'slack' AND (payload LIKE '%hooks.slack.com%' OR payload LIKE '%find%')`); n != 0 {
		t.Errorf("%d of Slack's jobs keep its request in the clear", n)
	}
}

func httpBody(s string) *readCloser { return &readCloser{strings.NewReader(s)} }

type readCloser struct{ *strings.Reader }

func (readCloser) Close() error { return nil }

func TestZoomStaysOnZoom(t *testing.T) {
	out := capture(t)
	c, z := zoomCRM(t)
	var reached atomic.Int32
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached.Add(1)
		w.Write([]byte("WEBVTT\n\nEvilmark words"))
	}))
	defer evil.Close()
	c.e.Hosts["evil.example"] = evil.URL
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme"}})
	c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Diaz", "email": "dana@acme.example", "account_id": acme["id"]}})
	start := time.Now().Add(-3 * time.Hour).UTC().Truncate(time.Minute).Format(time.RFC3339)
	z.mu.Lock()
	z.nextPage = "https://evil.example/next?steal=1"
	z.meetings[ana.Email] = []map[string]any{{"uuid": "abc==", "id": 1, "topic": "Call", "start_time": start, "duration": 20}}
	z.people["abc=="] = []map[string]any{{"name": "Dana", "user_email": "dana@acme.example", "duration": 1200}}
	z.files["abc=="] = []map[string]any{{"file_type": "TRANSCRIPT", "download_url": "https://evil.example/rec/download/x"}, {"file_type": "MP4", "play_url": "https://evil.example/play"}}
	z.mu.Unlock()
	c.meetings()
	var body, at string
	c.DB.QueryRow(`SELECT body, coalesce(url, '') FROM item WHERE ref = 'zoom:abc=='`).Scan(&body, &at)
	if reached.Load() != 0 || strings.Contains(body, "Evilmark") || body == "" || strings.Contains(at, "evil") {
		t.Errorf("Zoom's answers sent the CRM elsewhere: %d requests there; kept %q at %q", reached.Load(), body, at)
	}
	// A join link on another host is no link.
	z.mu.Lock()
	z.joinAt = "evil.example"
	z.mu.Unlock()
	event := c.get(ana, "POST", "/api/records/event", map[string]any{"values": map[string]any{"subject": "Demo", "start_at": start, "end_at": start}})
	if status, said, _ := c.ask(ana, "POST", fmt.Sprintf("/api/events/%.0f/zoom", event["id"]), nil); status != 400 || strings.Contains(said, "evil") {
		t.Errorf("a join link at another host: %d %s", status, said)
	}
	if got := c.get(ana, "GET", fmt.Sprintf("/api/records/event/%.0f", event["id"]), nil); got["meeting_url"] != nil {
		t.Errorf("the event took a link at another host: %v", got["meeting_url"])
	}
	// No secret is in anything answered or logged, even when Zoom refuses it.
	c.get(ana, "PUT", "/api/setup/connections/zoom", map[string]any{"account_id": "zoomAccount01", "client_id": "zoomClient01", "client_secret": "zoomSecretWRONGmark12345"})
	_, said, _ := c.ask(ana, "POST", "/api/setup/connections/zoom/test", nil)
	_, conns, _ := c.ask(ana, "GET", "/api/connections", nil)
	for _, where := range []string{said, conns, out.String()} {
		if strings.Contains(where, "zoomSecret") || strings.Contains(where, "zoom-token-") {
			t.Errorf("a Zoom secret is in %.200s", where)
		}
	}
	if status, _, _ := c.ask(ben, "PUT", "/api/setup/connections/zoom", map[string]any{"account_id": "a", "client_id": "b", "client_secret": "c"}); status != 403 {
		t.Errorf("a sales rep set up Zoom: %d", status)
	}
	if status, _, _ := c.ask(ben, "POST", "/api/setup/connections/zoom/test", nil); status != 403 {
		t.Errorf("a sales rep tested Zoom: %d", status)
	}
}

// A record's name hidden from someone is never said for them outside the CRM: not on the
// preview of a link they paste, nor in what they tell a Slack or Teams channel about it.
func TestAHiddenNameStaysInTheCRM(t *testing.T) {
	c, s, tm := slackCRM(t)
	if status, said, _ := c.ask(ana, "PATCH", "/api/setup/access/fields/opportunity/name", map[string]any{"roles": map[string]string{"sales": "hidden"}}); status != 204 {
		t.Fatalf("hiding the name: %d %s", status, said)
	}
	deal := c.get(ana, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Namemark ovens", "close_date": "2027-01-31", "stage_id": "Prospecting", "owner_id": c.number(rep)}})
	wins := c.get(ana, "POST", "/api/setup/teams", map[string]any{"name": "Wins", "url": tm.address()})["id"]
	c.slack(slackSigning, time.Now(), linkShared("UBO", fmt.Sprintf("https://crm.example.llocal.app/o/opportunity/%.0f", deal["id"])))
	if status, said, _ := c.ask(rep, "POST", "/api/notify", map[string]any{"record_id": deal["id"], "message": "Look at this", "slack": "C0SALES", "teams": wins}); status != 200 {
		t.Fatalf("Bo tells the channels: %d %s", status, said)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tm.mu.Lock()
	defer tm.mu.Unlock()
	said := fmt.Sprint(s.unfurls, s.posts, tm.posted)
	if len(s.unfurls) != 1 || len(s.posts) != 1 || len(tm.posted) != 1 || strings.Contains(said, "Namemark") || !strings.Contains(said, "Look at this") {
		t.Errorf("what Slack and Teams were sent for Bo: %s", said)
	}
}

// Reading Slack against someone out to abuse it: an event from another workspace, a thread's ts
// that is not one, a file whose link leads off Slack, a channel's message from an address the
// company never captures, a bot dressed as a person, and a conversation the app was never in.
func TestSlackReadsOnlyWhatItShould(t *testing.T) {
	c, s, _ := slackCRM(t)
	c.get(ana, "PUT", "/api/setup/capture", map[string]any{"domains": []string{}, "never": []string{"*@spy.example"}, "roles": []string{}})
	s.mu.Lock()
	s.scopes = slackAll
	s.people = map[string]map[string]any{"USPY": outsider("USPY", "T0SPY", "eve@spy.example", "Eve"), "UOUT": outsider("UOUT", "T0OUT", "olly@out.example", "Olly")}
	evil := slackSaid(time.Hour, "UOUT", "See the file", "files", []any{map[string]any{"name": "x.pdf", "size": 1, "permalink": "https://evil.example/x.pdf"}})
	s.rooms = []*fakeRoom{
		{id: "C0SPY0001", name: "spy", shared: true, member: true, members: []string{"UANA", "USPY"}, messages: []map[string]any{slackSaid(time.Hour, "USPY", "Hello")}},
		{id: "C0OUT0001", name: "out", shared: true, member: true, members: []string{"UANA", "UOUT"},
			messages: []map[string]any{evil, slackSaid(50*time.Minute, "UOUT", "I am a person", "bot_id", "B9"), slackSaid(40*time.Minute, "UOUT", "x", "ts", "1'; DROP TABLE item; --")}},
	}
	s.mu.Unlock()
	c.get(ana, "POST", "/api/setup/connections/slack/test", nil)
	c.drain()
	c.drain()
	if n := c.count(`SELECT count(*) FROM item WHERE ref LIKE 'slack:C0SPY0001:%'`); n != 0 {
		t.Error("a message from an address never captured was kept")
	}
	if n := c.count(`SELECT count(*) FROM endpoint WHERE address = 'eve@spy.example'`); n != 0 {
		t.Error("even the address of someone never captured was kept")
	}
	var attached string
	c.DB.QueryRow(`SELECT attached FROM item WHERE ref = ?`, "slack:C0OUT0001:"+evil["ts"].(string)).Scan(&attached)
	if attached == "" || strings.Contains(attached, "evil.example") {
		t.Errorf("a file's link off Slack: %q", attached)
	}
	if n := c.count(`SELECT count(*) FROM item WHERE ref LIKE 'slack:C0OUT0001:%'`); n != 1 {
		t.Errorf("a bot's message or a ts that is none was kept: %d", n)
	}
	// An event from another workspace is refused; one naming a thread that is no ts, or a channel that is no id, does nothing;
	// nor does someone with no id, or another app's person, joining or leaving.
	c.DB.Exec(`UPDATE job SET run_at = ? WHERE kind = 'slack_watch'`, time.Now().Add(time.Hour).UTC().Format(time.RFC3339))
	for _, ev := range []map[string]any{
		{"type": "event_callback", "team_id": "T0OTHER", "event": map[string]any{"type": "message", "channel": "C0OUT0001", "thread_ts": "1700000000.000100"}},
		{"type": "event_callback", "team_id": "T0NORTH", "event": map[string]any{"type": "message", "channel": "C0OUT0001", "thread_ts": "1'); DELETE FROM item; --"}},
		{"type": "event_callback", "team_id": "T0NORTH", "event": map[string]any{"type": "message", "channel": "../../etc"}},
		{"type": "event_callback", "team_id": "T0OTHER", "event": map[string]any{"type": "member_joined_channel", "user": "U0BOT", "channel": "C0OUT0001"}},
		{"type": "event_callback", "team_id": "T0NORTH", "event": map[string]any{"type": "member_left_channel", "user": "", "channel": "C0OUT0001"}},
		{"type": "event_callback", "team_id": "T0NORTH", "event": map[string]any{"type": "member_joined_channel", "user": "U0BOT' OR '1'='1", "channel": "C0OUT0001"}},
	} {
		raw, _ := json.Marshal(ev)
		status, _, _ := c.slack(slackSigning, time.Now(), string(raw))
		if ev["team_id"] == "T0OTHER" && status != 403 || ev["team_id"] != "T0OTHER" && status != 200 {
			t.Errorf("the event %v answered %d", ev, status)
		}
	}
	if n := c.count(`SELECT count(*) FROM slack_channel WHERE recheck <> '[]'`); n != 0 {
		t.Error("a thread that is no ts was kept to read again")
	}
	if n := c.count(`SELECT count(*) FROM job WHERE kind = 'slack_watch' AND run_at <= ?`, time.Now().UTC().Format(time.RFC3339)); n != 0 {
		t.Error("a join that isn't the app's listed the conversations again")
	}
	// Tying a conversation the app was never in, or to what is not an account, is refused.
	if status, _, _ := c.ask(ana, "PUT", "/api/setup/slack/reading/C0NEVER01", map[string]any{"off": true}); status != 404 {
		t.Errorf("tying a conversation the app isn't in: %d", status)
	}
	lead := c.get(ana, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"last_name": "Ng", "company": "Ng Co"}})
	if status, _, field := c.ask(ana, "PUT", "/api/setup/slack/reading/C0OUT0001", map[string]any{"account_id": lead["id"]}); status != 400 || field != "account_id" {
		t.Errorf("tying a channel to a lead: %d %s", status, field)
	}
}
