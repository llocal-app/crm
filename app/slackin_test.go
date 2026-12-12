package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Slack in and out against the stand-in, as Slack's documents say each call answers (docs/integrations/SLACK.md):
// a channel shared with a customer lands on its account and its people, through capture's
// decision; a stranger's first word is held; the company's own channel is read only once tied;
// edits and deletes follow; an event only makes reading due; alerts carry their facts, are held
// within a flow's period and logged, sent, failed or held.

// fakeRoom is a conversation the app is in, as conversations.list, .members, .history and
// .replies give it.
type fakeRoom struct {
	id, name                      string
	private, mpim, shared, member bool
	members                       []string
	messages                      []map[string]any // newest last
	replies                       map[string][]map[string]any
}

func (f *fakeSlack) room(id string) *fakeRoom {
	for _, r := range f.rooms {
		if r.id == id {
			return r
		}
	}
	return nil
}

func (f *fakeSlack) list(form url.Values, answer func(map[string]any)) {
	types := form.Get("types")
	out := []any{}
	for _, r := range f.rooms {
		kind := "public_channel"
		if r.mpim {
			kind = "mpim"
		} else if r.private {
			kind = "private_channel"
		}
		// A private channel or a group message is listed only to an app that is in it.
		if !strings.Contains(or(types, "public_channel"), kind) || kind != "public_channel" && !r.member {
			continue
		}
		out = append(out, map[string]any{"id": r.id, "name": r.name, "is_private": r.private || r.mpim, "is_member": r.member, "is_mpim": r.mpim, "is_ext_shared": r.shared, "is_shared": r.shared})
	}
	answer(map[string]any{"channels": out, "response_metadata": map[string]any{"next_cursor": ""}})
}

func or(s, alt string) string {
	if s == "" {
		return alt
	}
	return s
}

func (f *fakeSlack) read(w http.ResponseWriter, method string, form url.Values, answer func(map[string]any)) {
	r := f.room(form.Get("channel"))
	if r == nil || !r.member {
		json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": map[bool]string{true: "not_in_channel", false: "channel_not_found"}[r != nil]})
		return
	}
	switch method {
	case "conversations.members":
		answer(map[string]any{"members": r.members, "response_metadata": map[string]any{"next_cursor": ""}})
	case "conversations.replies":
		var parent map[string]any
		for _, m := range r.messages {
			if m["ts"] == form.Get("ts") {
				parent = m
			}
		}
		if parent == nil {
			json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "thread_not_found"})
			return
		}
		answer(map[string]any{"messages": append([]map[string]any{parent}, r.replies[form.Get("ts")]...), "has_more": false})
	default:
		// Newest first, between oldest and latest, a page of limit at a time.
		var got []map[string]any
		for i := len(r.messages) - 1; i >= 0; i-- {
			ts := r.messages[i]["ts"].(string)
			if ts >= form.Get("oldest") && (form.Get("latest") == "" || ts <= form.Get("latest")) {
				got = append(got, r.messages[i])
			}
		}
		from, _ := strconv.Atoi(form.Get("cursor"))
		limit, _ := strconv.Atoi(form.Get("limit"))
		next := ""
		if limit > 0 && from+limit < len(got) {
			next = strconv.Itoa(from + limit)
			got = got[from : from+limit]
		} else {
			got = got[min(from, len(got)):]
		}
		answer(map[string]any{"messages": got, "has_more": next != "", "response_metadata": map[string]any{"next_cursor": next}})
	}
}

// said is a message as Slack keeps it, said a while ago.
func slackSaid(ago time.Duration, user, text string, more ...any) map[string]any {
	at := time.Now().Add(-ago)
	m := map[string]any{"type": "message", "user": user, "text": text, "ts": fmt.Sprintf("%d.%06d", at.Unix(), at.Nanosecond()/1000)}
	for i := 0; i+1 < len(more); i += 2 {
		m[more[i].(string)] = more[i+1]
	}
	return m
}

const slackAll = "chat:write,chat:write.public,users:read,users:read.email,commands,links:read,links:write,channels:read,channels:history,groups:read,groups:history,mpim:read,mpim:history"

func outsider(id, team, email, name string) map[string]any {
	return map[string]any{"id": id, "team_id": team, "is_stranger": true, "name": name, "profile": map[string]any{"email": email, "real_name": name}}
}

func TestSlackConversationsLandOnTheirAccount(t *testing.T) {
	c, s, _ := slackCRM(t)
	// An app made from the first manifest lacks what reading needs: Connections says so, and nothing is read.
	if app := slackAppOf(c); fmt.Sprint(app["lacks"]) != "[channels:history groups:read groups:history mpim:read mpim:history]" || !strings.Contains(app["manifest"].(string), "message.channels") {
		t.Fatalf("an older app's lacks: %v", app["lacks"])
	}
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme"}})
	c.DB.Exec(`INSERT INTO account_domain (account_id, domain) VALUES (?, 'acme.example')`, acme["id"])
	dana := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Diaz", "first_name": "Dana", "email": "dana@acme.example", "account_id": acme["id"]}})
	s.mu.Lock()
	s.scopes = slackAll
	s.people = map[string]map[string]any{"UDANA": outsider("UDANA", "T0ACME", "dana@acme.example", "Dana Diaz"), "UPAT": outsider("UPAT", "T0ACME", "pat@acme.example", "Pat Kim"),
		"USAM": outsider("USAM", "T0NEW", "sam@newco.example", "Sam Lee"), "UBOT": {"id": "UBOT", "team_id": "T0NORTH", "is_bot": true}}
	parent := slackSaid(3*time.Hour, "UDANA", "Can we move the delivery to <!here> Friday? <@UANA>", "reply_count", 2)
	reply1, reply2 := slackSaid(2*time.Hour, "UANA", "Yes, Friday works"), slackSaid(time.Hour, "UPAT", "Thanks, see <https://acme.example/po|the PO>")
	parent["thread_ts"], parent["latest_reply"] = parent["ts"], reply2["ts"]
	reply1["thread_ts"], reply2["thread_ts"] = parent["ts"], parent["ts"]
	files := slackSaid(30*time.Minute, "UANA", "The drawings", "files", []any{map[string]any{"name": "drawings.pdf", "size": 2048, "permalink": "https://northwind.slack.com/files/UANA/F1/drawings.pdf"}})
	acmeRoom := &fakeRoom{id: "C0ACME01", name: "acme-northwind", shared: true, member: true, members: []string{"UANA", "UDANA", "UPAT", "UBOT"},
		messages: []map[string]any{parent, slackSaid(150*time.Minute, "UPAT", "", "subtype", "channel_join"), slackSaid(140*time.Minute, "UBOT", "Deploy done", "bot_id", "B1"), files},
		replies:  map[string][]map[string]any{parent["ts"].(string): {reply1, reply2}}}
	newRoom := &fakeRoom{id: "C0NEWCO1", name: "newco", shared: true, member: true, members: []string{"UBEN", "USAM"}, messages: []map[string]any{slackSaid(time.Hour, "USAM", "Hi! Do you ship to Oslo?")}}
	inside := &fakeRoom{id: "C0OPS001", name: "acme-account", member: true, members: []string{"UANA", "UBEN"}, messages: []map[string]any{slackSaid(time.Hour, "UBEN", "Acme wants a discount")}}
	shut := &fakeRoom{id: "G0SECRET", name: "deals", private: true, member: false}
	elsewhere := &fakeRoom{id: "C0RANDOM", name: "random", member: false}
	s.rooms = []*fakeRoom{acmeRoom, newRoom, inside, shut, elsewhere}
	s.mu.Unlock()
	c.get(ana, "POST", "/api/setup/connections/slack/test", nil)
	if app := slackAppOf(c); app["lacks"] != nil {
		t.Fatalf("after updating the app, it still lacks %v", app["lacks"])
	}
	// Test lists the app's conversations before it answers: the press shows them.
	reading := c.get(ana, "GET", "/api/setup/slack/reading", nil)
	rooms := map[string]map[string]any{}
	for _, r := range reading["rooms"].([]any) {
		rooms[r.(map[string]any)["id"].(string)] = r.(map[string]any)
	}
	if len(rooms) != 3 || rooms["C0ACME01"] == nil {
		t.Errorf("the conversations right after Test: %v", rooms)
	}
	if _, listed := rooms["C0RANDOM"]; listed {
		t.Error("a channel the app isn't in was listed among its conversations")
	}
	if status, _, _ := c.ask(ana, "PUT", "/api/setup/slack/reading/C0RANDOM", map[string]any{"account_id": acme["id"], "reason": "x"}); status != 404 {
		t.Errorf("a channel the app isn't in was tied: %d", status)
	}
	c.drain()
	c.drain()

	reading = c.get(ana, "GET", "/api/setup/slack/reading", nil)
	rooms = map[string]map[string]any{}
	for _, r := range reading["rooms"].([]any) {
		rooms[r.(map[string]any)["id"].(string)] = r.(map[string]any)
	}
	if r := rooms["C0ACME01"]; r["reads"] != true || r["reason"] != "domain" || r["account_id"] != acme["id"] || r["kind"] != "shared" || fmt.Sprint(r["outside"]) != "[dana@acme.example pat@acme.example]" {
		t.Errorf("the shared channel: %v", r)
	}
	if r := rooms["C0OPS001"]; r["reads"] != false || r["kind"] != "internal" {
		t.Errorf("the company's own channel is read untied: %v", r)
	}
	if _, listed := rooms["G0SECRET"]; listed {
		t.Error("a private channel the app isn't in was listed")
	}
	// The thread is one conversation on Acme (the channel's) and on Dana (who wrote); the join and the bot are left out.
	var conversation int64
	c.DB.QueryRow(`SELECT id FROM conversation WHERE thread_ref = ?`, "slack:C0ACME01:"+parent["ts"].(string)).Scan(&conversation)
	if n := c.count(`SELECT count(*) FROM item WHERE conversation_id = ? AND kind = 'chat'`, conversation); n != 3 {
		t.Errorf("the thread kept %d messages", n)
	}
	if n := c.count(`SELECT count(*) FROM conversation_link WHERE conversation_id = ? AND (record_id = ? AND reason = 'source' OR record_id = ? AND reason = 'participant')`, conversation, acme["id"], dana["id"]); n != 2 {
		t.Errorf("the thread's links: %d", n)
	}
	if n := c.count(`SELECT count(*) FROM item WHERE body LIKE '%Deploy done%' OR ref LIKE 'slack:C0ACME01:%' AND body = ''`); n != 0 {
		t.Error("a bot's message or a join was kept")
	}
	var body, link, direction string
	c.DB.QueryRow(`SELECT body, url, direction FROM item WHERE ref = ?`, "slack:C0ACME01:"+parent["ts"].(string)).Scan(&body, &link, &direction)
	if body != "Can we move the delivery to @here Friday? @UANA" || direction != "in" ||
		link != "https://northwind.slack.com/archives/C0ACME01/p"+strings.ReplaceAll(parent["ts"].(string), ".", "") {
		t.Errorf("the first message: %q %q %q", body, direction, link)
	}
	c.DB.QueryRow(`SELECT body FROM item WHERE ref = ?`, "slack:C0ACME01:"+reply2["ts"].(string)).Scan(&body)
	if body != "Thanks, see the PO (https://acme.example/po)" {
		t.Errorf("a link in a reply: %q", body)
	}
	var attached string
	c.DB.QueryRow(`SELECT attached FROM item WHERE ref = ?`, "slack:C0ACME01:"+files["ts"].(string)).Scan(&attached)
	if !strings.Contains(attached, `"name":"drawings.pdf"`) || !strings.Contains(attached, `"url":"https://northwind.slack.com/files/UANA/F1/drawings.pdf"`) {
		t.Errorf("a file: %s", attached)
	}
	// On the account's timeline, through the tool, each with who wrote it and its link in Slack.
	said, failed := c.call(ana, "slack_conversations", map[string]any{"object": "account", "id": acme["id"]})
	if failed || !strings.Contains(said, "Yes, Friday works") || !strings.Contains(said, "Dana Diaz") || !strings.Contains(said, `"url":"https://crm.example.llocal.app/o/account/`) {
		t.Errorf("slack_conversations: %s", said)
	}
	// A stranger's first word waits on the list of the colleague in the channel, theirs alone.
	unfiled := c.get(ben, "GET", "/api/unfiled", nil)["items"].([]any)
	if len(unfiled) != 1 || unfiled[0].(map[string]any)["chat"] != true || unfiled[0].(map[string]any)["held_until"] == nil || unfiled[0].(map[string]any)["address"] != "sam@newco.example" {
		t.Errorf("Ben's From outside: %v", unfiled)
	}
	if n := len(c.get(ana, "GET", "/api/unfiled", nil)["items"].([]any)); n != 0 {
		t.Errorf("Ana sees %d of Ben's", n)
	}
	// Filed to an account, the thread goes there, and the channel with it: what comes next lands there too.
	newco := c.get(ben, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Newco"}})
	c.get(ben, "POST", fmt.Sprintf("/api/unfiled/thread/%.0f", unfiled[0].(map[string]any)["id"]), map[string]any{"act": "file", "record_id": newco["id"]})
	if n := c.count(`SELECT count(*) FROM slack_channel WHERE id = 'C0NEWCO1' AND account_id = ? AND reason = 'put'`, newco["id"]); n != 1 {
		t.Error("filing the thread didn't tie its channel")
	}

	// The company's own channel is read once an Admin ties it, whoever speaks there.
	tied, failed := c.call(ana, "slack_tie", map[string]any{"id": "C0OPS001", "account_id": acme["id"], "reason": "Our account team talks about Acme here"})
	if failed || !strings.Contains(tied, `"reason":"put"`) || !strings.Contains(tied, "/setup/connections") {
		t.Errorf("slack_tie: %s", tied)
	}
	c.drain()
	c.drain()
	if n := c.count(`SELECT count(*) FROM item i JOIN conversation_link l ON l.conversation_id = i.conversation_id WHERE i.body = 'Acme wants a discount' AND l.record_id = ? AND l.reason = 'put'`, acme["id"]); n != 1 {
		t.Error("the tied channel's message didn't land on Acme")
	}

	// An edit there changes what is kept; a deleted message goes; an event only makes reading due.
	s.mu.Lock()
	parent["text"], parent["edited"] = "Can we move the delivery to Monday?", map[string]any{"ts": "1"}
	acmeRoom.messages = slices.DeleteFunc(acmeRoom.messages, func(m map[string]any) bool { return m["ts"] == files["ts"] })
	s.mu.Unlock()
	c.DB.Exec(`UPDATE job SET run_at = ? WHERE kind = 'slack_read'`, time.Now().Add(time.Hour).UTC().Format(time.RFC3339))
	event, _ := json.Marshal(map[string]any{"type": "event_callback", "team_id": "T0NORTH", "event": map[string]any{"type": "message", "subtype": "message_changed", "channel": "C0ACME01",
		"message": map[string]any{"ts": parent["ts"], "thread_ts": parent["ts"]}}})
	if status, answer, _ := c.slack(slackSigning, time.Now(), string(event)); status != 200 || answer != "" {
		t.Fatalf("a message event: %d %s", status, answer)
	}
	if n := c.count(`SELECT count(*) FROM job WHERE kind = 'slack_read' AND about = 'C0ACME01' AND run_at <= ?`, time.Now().UTC().Format(time.RFC3339)); n != 1 {
		t.Error("the event didn't make the channel's reading due")
	}
	c.drain()
	c.DB.QueryRow(`SELECT body FROM item WHERE ref = ?`, "slack:C0ACME01:"+parent["ts"].(string)).Scan(&body)
	if body != "Can we move the delivery to Monday?" || c.count(`SELECT count(*) FROM item WHERE ref = ?`, "slack:C0ACME01:"+files["ts"].(string)) != 0 {
		t.Errorf("after an edit and a delete there: %q, the deleted one kept: %d", body, c.count(`SELECT count(*) FROM item WHERE ref = ?`, "slack:C0ACME01:"+files["ts"].(string)))
	}
	// An event from a conversation the CRM hasn't listed asks for the list again.
	event, _ = json.Marshal(map[string]any{"type": "event_callback", "team_id": "T0NORTH", "event": map[string]any{"type": "message", "channel": "C0BRANDNEW", "ts": "1700000000.000200"}})
	c.slack(slackSigning, time.Now(), string(event))
	if n := c.count(`SELECT count(*) FROM job WHERE kind = 'slack_watch' AND run_at <= ?`, time.Now().UTC().Format(time.RFC3339)); n != 1 {
		t.Error("an unknown channel's event didn't ask for the list")
	}
	// Someone joining a channel lists nothing; the app invited to one lists its conversations at once, before the next tick.
	c.drain()
	s.mu.Lock()
	s.rooms = append(s.rooms, &fakeRoom{id: "C0JOINED", name: "acme-launch", member: true})
	s.mu.Unlock()
	joined := func(user string) string {
		raw, _ := json.Marshal(map[string]any{"type": "event_callback", "team_id": "T0NORTH", "event": map[string]any{"type": "member_joined_channel", "user": user, "channel": "C0JOINED", "channel_type": "C", "team": "T0NORTH"}})
		return string(raw)
	}
	c.DB.Exec(`UPDATE job SET run_at = ? WHERE kind = 'slack_watch'`, time.Now().Add(time.Hour).UTC().Format(time.RFC3339))
	if status, _, _ := c.slack(slackSigning, time.Now(), joined("UPAT")); status != 200 || c.count(`SELECT count(*) FROM job WHERE kind = 'slack_watch' AND run_at <= ?`, time.Now().UTC().Format(time.RFC3339)) != 0 {
		t.Errorf("someone else joining a channel: %d", status)
	}
	if status, _, _ := c.slack(slackSigning, time.Now(), joined("U0BOT")); status != 200 || c.count(`SELECT count(*) FROM slack_channel WHERE id = 'C0JOINED' AND is_member = 1`) != 1 {
		t.Errorf("the app invited to a channel: %d, listed %d", status, c.count(`SELECT count(*) FROM slack_channel WHERE id = 'C0JOINED'`))
	}

	// Erasing Dana takes her messages and her address from the channel, and a later pass doesn't bring them back.
	danaSaid := slackSaid(20*time.Minute, "UDANA", "One more thing")
	s.mu.Lock()
	acmeRoom.messages = append(acmeRoom.messages, danaSaid)
	s.mu.Unlock()
	c.DB.Exec(`UPDATE job SET run_at = ? WHERE kind = 'slack_read'`, time.Now().UTC().Format(time.RFC3339))
	c.drain()
	if n := c.count(`SELECT count(*) FROM item WHERE ref = ?`, "slack:C0ACME01:"+danaSaid["ts"].(string)); n != 1 {
		t.Fatal("Dana's new message wasn't read")
	}
	c.get(ana, "POST", fmt.Sprintf("/api/records/contact/%.0f/erase", dana["id"]), map[string]any{})
	c.drain()
	c.DB.Exec(`UPDATE job SET run_at = ? WHERE kind = 'slack_read'`, time.Now().UTC().Format(time.RFC3339))
	c.drain()
	if n := c.count(`SELECT count(*) FROM item WHERE ref = ?`, "slack:C0ACME01:"+danaSaid["ts"].(string)); n != 0 || c.count(`SELECT count(*) FROM slack_channel WHERE outside LIKE '%dana@%'`) != 0 {
		t.Errorf("after erasing Dana, %d of her messages, and her address in the channel %d", n, c.count(`SELECT count(*) FROM slack_channel WHERE outside LIKE '%dana@%'`))
	}

	// Not sales: the thread goes for good, and is never read again.
	var item float64
	c.DB.QueryRow(`SELECT id FROM item WHERE ref = ?`, "slack:C0ACME01:"+reply2["ts"].(string)).Scan(&item)
	c.get(ana, "POST", fmt.Sprintf("/api/mail/%.0f/not-sales", item), map[string]any{})
	c.drain()
	if n := c.count(`SELECT count(*) FROM item WHERE ref LIKE ?`, "slack:C0ACME01:"+parent["ts"].(string)+"%"); n != 0 {
		t.Errorf("not sales left %d", n)
	}
	c.DB.Exec(`UPDATE job SET run_at = ? WHERE kind = 'slack_read'`, time.Now().UTC().Format(time.RFC3339))
	c.DB.Exec(`UPDATE slack_channel SET recheck = json_array(?) WHERE id = 'C0ACME01'`, parent["ts"])
	c.drain()
	if n := c.count(`SELECT count(*) FROM item WHERE ref = ?`, "slack:C0ACME01:"+reply1["ts"].(string)); n != 0 {
		t.Error("a thread said to be not sales came back")
	}
}

func slackAppOf(c *crm) map[string]any {
	for _, a := range c.get(ana, "GET", "/api/connections", nil)["apps"].([]any) {
		if a.(map[string]any)["kind"] == "slack" {
			return a.(map[string]any)
		}
	}
	return nil
}

func TestSlackAlertsAreHeldAndLogged(t *testing.T) {
	c, s, _ := slackCRM(t)
	s.mu.Lock()
	s.scopes = slackAll
	board := &fakeRoom{id: "G0BOARD", name: "board", private: true, member: true}
	s.rooms = []*fakeRoom{{id: "C0DEALS", name: "deals", member: true}, board, {id: "G0HIDDEN", name: "hidden", private: true}}
	s.mu.Unlock()
	c.get(ana, "POST", "/api/setup/connections/slack/test", nil)
	// The picker lists a private channel once the app is in it.
	var names []string
	for _, ch := range c.get(ana, "GET", "/api/setup/slack/channels", nil)["list"].([]any) {
		names = append(names, fmt.Sprintf("%v %v", ch.(map[string]any)["name"], ch.(map[string]any)["is_private"]))
	}
	if fmt.Sprint(names) != "[deals false board true]" {
		t.Errorf("the channels to pick: %v", names)
	}
	// A deal won: one card in #deals with its facts and Open, then nothing more within the day; a private channel the app left fails, with Slack's reason.
	deal := c.get(ana, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Acme ovens", "close_date": "2027-01-31", "stage_id": "Prospecting", "amount": 4800000}})
	flow := c.get(ana, "POST", "/api/setup/flows", map[string]any{"name": "Changes to Slack", "object": "opportunity", "trigger": "changed",
		"steps": []map[string]any{{"do": "tell", "slack": "C0DEALS", "once_per": "day", "message": "{{Name}} changed"}, {"do": "tell", "slack": "G0HIDDEN", "slack_name": "hidden", "slack_private": true, "message": "{{Name}} changed"}}})
	if status, said, field := c.ask(ana, "POST", "/api/setup/flows", map[string]any{"name": "Bad", "object": "opportunity", "trigger": "changed",
		"steps": []map[string]any{{"do": "tell", "owner": true, "once_per": "fortnight", "message": "x"}}}); status != 400 || !strings.Contains(field, "once_per") {
		t.Errorf("a period that isn't one: %d %s %s", status, field, said)
	}
	c.get(ana, "POST", fmt.Sprintf("/api/setup/flows/%.0f/switch", flow["id"]), map[string]any{"on": true})
	for _, amount := range []int{5000000, 5100000} {
		c.get(ana, "PATCH", fmt.Sprintf("/api/records/opportunity/%.0f", deal["id"]), map[string]any{"values": map[string]any{"amount": amount}})
		c.work()
	}
	s.mu.Lock()
	posts := s.posts
	s.mu.Unlock()
	if len(posts) != 1 || posts[0].Get("channel") != "C0DEALS" || !strings.Contains(posts[0].Get("blocks"), `"action_id":"open"`) || !strings.Contains(posts[0].Get("blocks"), "*Amount*") ||
		!strings.Contains(posts[0].Get("blocks"), "$51,000") && !strings.Contains(posts[0].Get("blocks"), "$50,000") {
		t.Errorf("the posts: %v", posts)
	}
	log := c.get(ana, "GET", "/api/setup/slack/alerts", nil)
	var states []string
	for _, l := range log["lines"].([]any) {
		l := l.(map[string]any)
		states = append(states, fmt.Sprintf("%v %v", l["state"], l["to_name"]))
		if l["state"] == "failed" && !strings.Contains(l["error"].(string), "invite it there") {
			t.Errorf("a failure's reason: %v", l)
		}
		if l["state"] == "sent" && (l["slack_url"] == nil || l["record_id.name"] != "Acme ovens" || l["flow_id.name"] != "Changes to Slack") {
			t.Errorf("a line that went: %v", l)
		}
	}
	slices.Sort(states)
	// The private channel the app was taken out of is named as it was picked, and the log says to invite the app.
	if fmt.Sprint(states) != "[failed #hidden failed #hidden held #deals sent #deals]" || log["failed_last_day"] != 2.0 {
		t.Errorf("the alert log: %v, %v failed", states, log["failed_last_day"])
	}
	// A private channel the CRM listed, which the app has since left: Slack no longer finds it, and the log says why.
	s.mu.Lock()
	board.member = false
	s.mu.Unlock()
	if status, _, _ := c.ask(ana, "POST", "/api/notify", map[string]any{"record_id": deal["id"], "message": "Look", "slack": "G0BOARD"}); status != 400 {
		t.Errorf("a post to a channel the app left: %d", status)
	}
	if l := c.get(ana, "GET", "/api/setup/slack/alerts", nil)["lines"].([]any)[0].(map[string]any); l["to_name"] != "#board" || !strings.Contains(l["error"].(string), "invite it there") {
		t.Errorf("the line for a channel the app left: %v", l)
	}
	if said, failed := c.call(ana, "slack_alerts", map[string]any{"state": "held"}); failed || !strings.Contains(said, "within the day") || !strings.Contains(said, "/setup/alerts") {
		t.Errorf("slack_alerts: %s", said)
	}
	if status, _, _ := c.ask(ben, "GET", "/api/setup/slack/alerts", nil); status != 403 {
		t.Errorf("someone not an Admin read the alert log: %d", status)
	}

	// The ready-made alerts wait for a channel; given one, each switches on.
	for _, f := range c.get(ana, "GET", "/api/setup/flows", nil)["list"].([]any) {
		f := f.(map[string]any)
		if !strings.HasPrefix(fmt.Sprint(f["template"]), "slack_") {
			continue
		}
		if status, _, _ := c.ask(ana, "POST", fmt.Sprintf("/api/setup/flows/%.0f/switch", f["id"]), map[string]any{"on": true}); status != 400 {
			t.Errorf("%s switched on with no channel", f["name"])
		}
		v := c.get(ana, "GET", fmt.Sprintf("/api/setup/flows/%.0f", f["id"]), nil)["versions"].([]any)[0].(map[string]any)
		steps := v["steps"].([]any)
		steps[0].(map[string]any)["slack"] = "C0DEALS"
		c.get(ana, "POST", "/api/setup/flows", map[string]any{"id": f["id"], "name": f["name"], "object": v["object"], "trigger": v["trigger"], "trigger_detail": v["trigger_detail"],
			"criteria": v["criteria"], "runs": v["runs"], "steps": steps})
		if status, said, _ := c.ask(ana, "POST", fmt.Sprintf("/api/setup/flows/%.0f/switch", f["id"]), map[string]any{"on": true}); status != 200 {
			t.Errorf("%s with a channel: %d %s", f["name"], status, said)
		}
	}
}

// A group message with someone outside is kept as personal mail is: its colleague's alone until
// the company keeps personal mail shared. A reply also sent to the channel stays in its thread.
// An Admin's never stops the reading, and what was kept stays.
func TestASlackGroupMessageIsKeptAsPersonalMailIs(t *testing.T) {
	c, s, _ := slackCRM(t)
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme"}})
	c.DB.Exec(`INSERT INTO account_domain (account_id, domain) VALUES (?, 'acme.example')`, acme["id"])
	c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Diaz", "email": "dana@acme.example", "account_id": acme["id"]}})
	first := slackSaid(2*time.Hour, "UDANA", "Quick question about the invoice", "reply_count", 1)
	answer := slackSaid(time.Hour, "UBEN", "Sent it again", "subtype", "thread_broadcast")
	first["thread_ts"], first["latest_reply"], answer["thread_ts"] = first["ts"], answer["ts"], first["ts"]
	s.mu.Lock()
	s.scopes = slackAll
	s.people = map[string]map[string]any{"UDANA": outsider("UDANA", "T0ACME", "dana@acme.example", "Dana Diaz")}
	group := &fakeRoom{id: "G0GROUP01", name: "mpdm-ben--dana-1", mpim: true, member: true, members: []string{"UBEN", "UDANA"},
		messages: []map[string]any{first, answer}, replies: map[string][]map[string]any{first["ts"].(string): {answer}}}
	s.rooms = []*fakeRoom{group}
	s.mu.Unlock()
	c.get(ana, "POST", "/api/setup/connections/slack/test", nil)
	c.drain()
	c.drain()
	var private any
	var items int
	c.DB.QueryRow(`SELECT private_user_id, item_count FROM conversation WHERE thread_ref = ?`, "slack:G0GROUP01:"+first["ts"].(string)).Scan(&private, &items)
	if private != int64(c.number(ben)) || items != 2 {
		t.Errorf("the group message: private to %v, %d messages", private, items)
	}
	if got := c.get(ana, "GET", fmt.Sprintf("/api/records/account/%.0f/slack", acme["id"]), nil); len(got["past"].([]any)) != 0 {
		t.Errorf("Ana read Ben's group message: %v", got["past"])
	}
	if got := c.get(ben, "GET", fmt.Sprintf("/api/records/account/%.0f/slack", acme["id"]), nil); len(got["past"].([]any)) != 2 {
		t.Errorf("Ben's own group message on Acme: %v", got["past"])
	}
	// Never read: nothing more comes, and what came stays.
	c.get(ana, "PUT", "/api/setup/slack/reading/G0GROUP01", map[string]any{"off": true, "reason": "Personal"})
	s.mu.Lock()
	group.messages = append(group.messages, slackSaid(time.Minute, "UDANA", "Thanks!"))
	s.mu.Unlock()
	c.DB.Exec(`UPDATE job SET run_at = ? WHERE kind LIKE 'slack%'`, time.Now().UTC().Format(time.RFC3339))
	c.drain()
	if n := c.count(`SELECT count(*) FROM item WHERE ref LIKE 'slack:G0GROUP01:%'`); n != 2 {
		t.Errorf("after never read, %d messages", n)
	}
}

// Slack's manifest editor refuses an address or a name with no dot as a domain to preview:
// the manifest leaves link previews out there, and keeps everything else, its addresses included.
func TestTheSlackManifestAtABareAddress(t *testing.T) {
	c := start(t)
	c.roster(ana)
	was := c.e.URL
	t.Cleanup(func() { c.e.URL = was })
	for at, previews := range map[string]bool{"http://127.0.0.1:8395": false, "http://localhost:8080": false, "http://crm:8080": false, "http://[::1]:8080": false,
		"https://crm.example.llocal.app": true, "http://crm.acme.internal:8080": true} {
		c.e.URL = at
		var m struct {
			Features struct {
				Unfurl []string `json:"unfurl_domains"`
			} `json:"features"`
			Settings struct {
				Events struct {
					URL    string   `json:"request_url"`
					Events []string `json:"bot_events"`
				} `json:"event_subscriptions"`
			} `json:"settings"`
		}
		json.Unmarshal([]byte(slackAppOf(c)["manifest"].(string)), &m)
		host, _ := url.Parse(at)
		if previews != (fmt.Sprint(m.Features.Unfurl) == "["+host.Hostname()+"]") || !previews && m.Features.Unfurl != nil || m.Settings.Events.URL != at+"/slack" ||
			!slices.Contains(m.Settings.Events.Events, "member_joined_channel") {
			t.Errorf("the manifest at %s: %+v", at, m)
		}
	}
}
