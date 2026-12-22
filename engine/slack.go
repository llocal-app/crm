package engine

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

// Slack, through the company's own app, made from the manifest the CRM writes with its own
// addresses. Out: a flow's message, to a channel or to a person found by their email, as a card
// with a link back. In, at the open path /slack: every request checked against the app's
// signing secret, refused when older than five minutes or seen before, kept as a job and
// answered at once; the work (/crm find, a pasted link's preview, Create case and Log to record
// from a message, a card's Take it and Done) is done by the job, as the CRM person with the
// Slack person's email, and answered through Slack's delayed reply. docs/integrations/SLACK.md says what Slack's
// documents say each call is.

// slackScopes are what the bot is granted: messages to channels it is not in and to people (a
// message to a person's id lands in their messages with the app), people's addresses, the command and the message shortcuts, link previews, the channels
// to pick from, and the history of the channels and group messages it is in, which the CRM reads.
var slackScopes = []string{"chat:write", "chat:write.public", "users:read", "users:read.email", "commands", "links:read", "links:write", "channels:read",
	"channels:history", "groups:read", "groups:history", "mpim:read", "mpim:history"}

// slackEvents are what Slack tells the CRM of: a pasted link; a message in a conversation the app
// is in, which only makes that conversation's reading due; and someone joining or leaving one,
// which lists the app's conversations again when it is the app.
var slackEvents = []string{"link_shared", "message.channels", "message.groups", "message.mpim", "member_joined_channel", "member_left_channel"}

// slackChannel is a channel's id as Slack gives it: public (C), private (G) or a person's own (D).
var slackChannel = regexp.MustCompile(`^[CGD][A-Z0-9]{6,20}$`)

// slackSecrets are what the company's Slack app gave back, kept sealed together.
type slackSecrets struct {
	Signing string `json:"signing_secret"`
	Bot     string `json:"bot_token"`
}

var (
	slackToken   = regexp.MustCompile(`^xoxb-[A-Za-z0-9-]{20,250}$`)
	slackSigning = regexp.MustCompile(`^[0-9a-f]{32}$`)
	// slackApp is an app's id at Slack, alone or in the address of one of its pages
	// (api.slack.com/apps/A0…/general, app.slack.com/app-settings/T0…/A0…/…).
	slackApp = regexp.MustCompile(`(?:^|/)(A[0-9A-Z]{8,14})(?:$|[/?#])`)
)

// errSlackGone is a token Slack no longer honours: the app was removed or the token revoked.
var errSlackGone = refuse(409, "Slack no longer accepts the app's token: make or reinstall the app, and paste its new token in Connections.")

// slackManifest is the app to make in Slack, with this CRM's own addresses.
func (e *Engine) slackManifest() string {
	here := strings.TrimSuffix(e.URL, "/")
	host := here
	if u, err := url.Parse(here); err == nil {
		host = u.Hostname()
	}
	name := base.Cut(cmp.Or(e.Catalog().Company.Name, "Our")+" CRM", 35)
	features := map[string]any{
		"app_home":       map[string]any{"home_tab_enabled": false, "messages_tab_enabled": true, "messages_tab_read_only_enabled": true},
		"bot_user":       map[string]any{"display_name": name, "always_online": true},
		"slash_commands": []any{map[string]any{"command": "/crm", "url": here + "/slack", "description": "Find a record in the CRM", "usage_hint": "find acme", "should_escape": false}},
		"shortcuts": []any{
			map[string]any{"name": "Create case", "type": "message", "callback_id": "create_case", "description": "Make a case of this message"},
			map[string]any{"name": "Log to record", "type": "message", "callback_id": "log_to_record", "description": "Put this message on a record's timeline"},
		},
	}
	// Slack refuses an address or a name with no dot as a domain to preview, and could not reach one anyway.
	if net.ParseIP(host) == nil && strings.Contains(host, ".") {
		features["unfurl_domains"] = []string{host}
	}
	m := map[string]any{
		"_metadata":           map[string]any{"major_version": 2, "minor_version": 1},
		"display_information": map[string]any{"name": name, "description": "Records, cases and deals from the CRM, where the team talks.", "background_color": "#2f5bd3"},
		"features":            features,
		"oauth_config":        map[string]any{"scopes": map[string]any{"bot": slackScopes}},
		"settings": map[string]any{
			"event_subscriptions":    map[string]any{"request_url": here + "/slack", "bot_events": slackEvents},
			"interactivity":          map[string]any{"is_enabled": true, "request_url": here + "/slack"},
			"org_deploy_enabled":     false,
			"socket_mode_enabled":    false,
			"token_rotation_enabled": false,
		},
	}
	raw, _ := json.MarshalIndent(m, "", "  ")
	return string(raw)
}

// saveSlack keeps the bot token and signing secret pasted back, sealed, and the app's id if it
// was given, for the guide's links to its pages. Test checks them.
func (e *Engine) saveSlack(ctx context.Context, v *base.Viewer, a AppSpec) error {
	token, secret := strings.TrimSpace(a.BotToken), strings.TrimSpace(a.SigningSecret)
	var bad []base.FieldError
	app := ""
	if id := strings.TrimSpace(a.ClientID); id != "" {
		if m := slackApp.FindStringSubmatch(id); m != nil {
			app = m[1]
		} else {
			bad = append(bad, base.FieldError{Field: "client_id", Text: "The App ID is on the app's Basic Information page at Slack, and starts with A; the address of any of the app's pages has it too."})
		}
	}
	if !slackToken.MatchString(token) {
		bad = append(bad, base.FieldError{Field: "bot_token", Text: "The Bot User OAuth Token is on the app's Install App page, and starts xoxb-."})
	}
	if !slackSigning.MatchString(secret) {
		bad = append(bad, base.FieldError{Field: "signing_secret", Text: "The Signing Secret is on the app's Basic Information page: 32 letters and digits."})
	}
	if len(bad) > 0 {
		return &base.Error{Status: 400, Fields: bad}
	}
	raw, _ := json.Marshal(slackSecrets{secret, token})
	sealed, err := e.Seal(raw, "integration slack")
	if err != nil {
		return err
	}
	return e.write(ctx, v, func(w *work) error {
		if err := w.Exec(`INSERT INTO integration (kind, client_id, secret, state, created_by, created_at, updated_at) VALUES ('slack', ?, ?, 'draft', ?, ?4, ?4)
			ON CONFLICT (kind) DO UPDATE SET client_id = coalesce(nullif(excluded.client_id, ''), client_id), secret = excluded.secret, state = 'draft', tested_at = NULL, tested_as = NULL,
			updated_at = excluded.updated_at`, app, sealed, w.Me(), w.Now); err != nil {
			return err
		}
		w.Events = append(w.Events, base.Event{Object: "connection", ID: 0})
		return w.Audit("connection", "changed", "slack app", map[string]any{})
	})
}

// slackKeys are the company's Slack secrets, unsealed, and the workspace a Test found.
func (e *Engine) slackKeys(ctx context.Context) (*slackSecrets, string, error) {
	var sealed []byte
	var team string
	err := e.DB().QueryRowContext(ctx, `SELECT secret, tenant FROM integration WHERE kind = 'slack' AND secret IS NOT NULL`).Scan(&sealed, &team)
	if err == sql.ErrNoRows {
		return nil, "", refuse(409, "Slack isn't connected: an Admin connects it in Connections.")
	} else if err != nil {
		return nil, "", err
	}
	plain, err := e.Unseal(sealed, "integration slack")
	if err != nil {
		return nil, "", err
	}
	var s slackSecrets
	return &s, team, json.Unmarshal(plain, &s)
}

// slackCall is one call to Slack's Web API with the bot's token: a form in, the JSON answer
// read into out. Slack asking to wait is a rateLimited; a token it no longer honours marks the
// connection to be made again and is errSlackGone.
func (e *Engine) slackCall(ctx context.Context, method string, form url.Values, out any) error {
	keys, _, err := e.slackKeys(ctx)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://slack.com/api/"+method, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+keys.Bot)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := e.Provider("slack").Do(req)
	if err != nil {
		return refuse(400, "Slack could not be reached.")
	}
	defer resp.Body.Close()
	if resp.StatusCode == 429 {
		wait, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
		return &base.RateLimited{After: time.Duration(max(wait, 1)) * time.Second}
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	var said struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if json.Unmarshal(raw, &said) != nil {
		return refuse(400, "Slack answered %d with something that isn't its JSON.", resp.StatusCode)
	}
	if !said.OK {
		if slices.Contains([]string{"token_revoked", "invalid_auth", "account_inactive", "not_authed", "token_expired", "no_permission", "team_access_not_granted", "missing_scope"}, said.Error) {
			e.slackFailed(ctx, said.Error)
			return errSlackGone
		}
		return refuse(400, "Slack refused it: %s.", slackWords(said.Error))
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("slack's answer to %s could not be read: %w", method, err)
		}
	}
	return nil
}

// slackWords says Slack's commonest refusals in plain words.
func slackWords(code string) string {
	if said, ok := map[string]string{"channel_not_found": "there's no such channel, or the app can't see it", "not_in_channel": "the app isn't in that private channel: invite it there with /invite",
		"is_archived": "the channel is archived", "users_not_found": "nobody in Slack has that address", "msg_too_long": "the message is too long",
		"cannot_unfurl_url": "that link can't be previewed", "token_revoked": "its token was revoked, or the app was taken out of the workspace",
		"invalid_auth": "the token isn't one Slack knows", "account_inactive": "the app or the workspace was deactivated", "not_authed": "no token was sent",
		"token_expired": "its token expired", "no_permission": "the app lacks a permission it needs", "missing_scope": "the app lacks a permission it needs",
		"team_access_not_granted": "the app isn't allowed in this workspace"}[code]; ok {
		return said
	}
	return base.Cut(regexp.MustCompile(`[^a-z_]`).ReplaceAllString(code, ""), 60)
}

// slackFailed marks the Slack connection to be made again, saying why.
func (e *Engine) slackFailed(ctx context.Context, code string) {
	e.DB().ExecContext(ctx, `UPDATE connection SET state = 'reconnect', error = ? WHERE state <> 'disconnected' AND integration_id = (SELECT id FROM integration WHERE kind = 'slack')`,
		"Slack no longer accepts the app: "+slackWords(code)+". Reinstall it at Slack, and paste its new token in Connections.")
	e.DB().ExecContext(ctx, `UPDATE integration SET state = 'failing' WHERE kind = 'slack'`)
	e.Changed(base.Event{Object: "connection", ID: 0})
}

// testSlack asks Slack who the token is: the workspace, kept as the connection, with the scopes
// it was granted.
func (e *Engine) testSlack(ctx context.Context, v *base.Viewer) error {
	keys, _, err := e.slackKeys(ctx)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://slack.com/api/auth.test", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+keys.Bot)
	resp, err := e.Provider("slack").Do(req)
	if err != nil {
		return refuse(400, "Slack could not be reached.")
	}
	defer resp.Body.Close()
	var got struct {
		OK     bool   `json:"ok"`
		Error  string `json:"error"`
		URL    string `json:"url"`
		Team   string `json:"team"`
		TeamID string `json:"team_id"`
		UserID string `json:"user_id"`
		BotID  string `json:"bot_id"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&got); err != nil || !got.OK || got.TeamID == "" {
		return refuse(400, "Slack didn't take the token: %s. Paste the Bot User OAuth Token from the app's Install App page.", slackWords(cmp.Or(got.Error, "no answer")))
	}
	account := strings.TrimSuffix(strings.TrimPrefix(got.URL, "https://"), "/")
	granted := strings.Join(strings.FieldsFunc(resp.Header.Get("X-OAuth-Scopes"), func(r rune) bool { return r == ',' || r == ' ' }), " ")
	// The app's own person in Slack: it joining a conversation lists the app's conversations again at once.
	// Its id at Slack, which its bot names, takes the guide's links straight to its pages.
	if _, err := e.DB().ExecContext(ctx, `UPDATE integration SET bot_user = ?, client_id = coalesce(nullif(?, ''), client_id) WHERE kind = 'slack'`, base.Cut(got.UserID, 40), e.slackAppOf(ctx, keys.Bot, got.BotID)); err != nil {
		return err
	}
	return e.connected(ctx, v, "slack", base.Cut(cmp.Or(account, got.TeamID), 255), base.Cut(got.TeamID, 40), base.Cut(cmp.Or(got.Team, account), 255), granted, nil)
}

// slackAppOf is the id at Slack of the app a bot is, or empty when Slack doesn't say: it only
// makes links, so nothing fails without it.
func (e *Engine) slackAppOf(ctx context.Context, token, bot string) string {
	if bot == "" {
		return ""
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://slack.com/api/bots.info", strings.NewReader(url.Values{"bot": {bot}}.Encode()))
	if err != nil {
		return ""
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := e.Provider("slack").Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var got struct {
		Bot struct {
			App string `json:"app_id"`
		} `json:"bot"`
	}
	json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&got)
	if !slackApp.MatchString(got.Bot.App) {
		return ""
	}
	return got.Bot.App
}

// connected keeps a system whose Test passed as a connection: the workspace or account it is.
func (e *Engine) connected(ctx context.Context, v *base.Viewer, kind, account, tenant, as, granted string, token []byte) error {
	return e.write(ctx, v, func(w *work) error {
		if err := w.Exec(`UPDATE integration SET state = 'ready', tenant = ?, tested_at = ?, tested_as = ?, updated_at = ?2 WHERE kind = ?`, tenant, w.Now, as, kind); err != nil {
			return err
		}
		if err := w.Exec(`UPDATE connection SET state = 'disconnected', token = NULL, disconnected_at = ? WHERE state <> 'disconnected' AND account <> ?
			AND integration_id = (SELECT id FROM integration WHERE kind = ?)`, w.Now, account, kind); err != nil {
			return err
		}
		if err := w.Exec(`INSERT INTO connection (integration_id, user_id, account, granted, token, state, connected_at) VALUES ((SELECT id FROM integration WHERE kind = ?1), ?2, ?3, ?4, nullif(?5, x''), 'connected', ?6)
			ON CONFLICT (integration_id, account) WHERE state <> 'disconnected' DO UPDATE SET granted = excluded.granted, token = coalesce(excluded.token, token), state = 'connected', error = ''`,
			kind, w.Me(), account, granted, token, w.Now); err != nil {
			return err
		}
		if kind == "zoom" {
			if err := e.Queue(w.Ctx, w.Tx, "zoom_meetings", "", e.Now()); err != nil {
				return err
			}
		}
		if kind == "slack" {
			// A Test may follow an update of the app at Slack: its conversations are listed again now.
			if _, err := w.slackWatchNow(); err != nil {
				return err
			}
		}
		w.Events = append(w.Events, base.Event{Object: "connection", ID: 0})
		return w.Audit("connection", "made", kind+" "+account, map[string]any{"granted": granted})
	})
}

// The way in ---------------------------------------------------------------------------------

// slackIn is what a request from Slack asks, as its job keeps it.
type slackIn struct {
	Kind     string   `json:"kind"` // command, action, shortcut, unfurl; heard and joined are done at once
	Team     string   `json:"team"`
	User     string   `json:"user"`
	Text     string   `json:"text"`
	Reply    string   `json:"reply"` // the response_url: where the answer goes, for half an hour
	Action   string   `json:"action"`
	Value    string   `json:"value"`
	Channel  string   `json:"channel"`
	TS       string   `json:"ts"`
	UnfurlID string   `json:"unfurl_id"`
	Source   string   `json:"source"`
	Links    []string `json:"links"`
}

// slackMost is the most of a request from Slack that is read.
const slackMost = 256 << 10

// Heard takes a request Slack sent to /slack: its signature checked against the app's signing
// secret in constant time, refused when more than five minutes from now either way, or when the
// same request came before; then kept as a job. It answers what to say back at once (the
// challenge of Slack's check of the address, else nothing) and the job that does the work.
func (e *Engine) Heard(ctx context.Context, header http.Header, body []byte) ([]byte, int64, error) {
	keys, team, err := e.slackKeys(ctx)
	if err != nil {
		return nil, 0, refuse(401, "This request isn't signed by the company's Slack app.")
	}
	sent, err := strconv.ParseInt(header.Get("X-Slack-Request-Timestamp"), 10, 64)
	if err != nil || len(body) > slackMost {
		return nil, 0, refuse(401, "This request isn't signed by the company's Slack app.")
	}
	if age := e.Now().Sub(time.Unix(sent, 0)); age > 5*time.Minute || age < -5*time.Minute {
		return nil, 0, refuse(401, "This request is more than five minutes old.")
	}
	mac := hmac.New(sha256.New, []byte(keys.Signing))
	fmt.Fprintf(mac, "v0:%d:", sent)
	mac.Write(body)
	want := "v0=" + hex.EncodeToString(mac.Sum(nil))
	signature := header.Get("X-Slack-Signature")
	if !hmac.Equal([]byte(signature), []byte(want)) {
		return nil, 0, refuse(401, "This request isn't signed by the company's Slack app.")
	}
	in, answer, err := readSlack(header.Get("Content-Type"), body)
	if err != nil || answer != nil {
		return answer, 0, err
	}
	if team != "" && in.Team != team {
		return nil, 0, refuse(403, "This request is from another Slack workspace.")
	}
	if in.Reply != "" && !strings.HasPrefix(in.Reply, "https://hooks.slack.com/") {
		return nil, 0, refuse(400, "That isn't a reply address of Slack's.")
	}
	switch in.Kind {
	case "heard":
		return nil, 0, e.slackHeard(ctx, in.Channel, in.TS)
	case "joined":
		job, err := e.slackJoined(ctx, in.User)
		return nil, job, err
	}
	raw, _ := json.Marshal(in)
	sealed, err := e.Seal(raw, "slack job")
	if err != nil {
		return nil, 0, err
	}
	var job int64
	now := e.Now()
	err = e.write(ctx, nil, func(w *work) error {
		if err := w.Exec(`DELETE FROM chat_seen WHERE seen_at < ?`, now.Add(-10*time.Minute).UTC().Format(base.Stamp)); err != nil {
			return err
		}
		res, err := w.Tx.ExecContext(w.Ctx, `INSERT INTO chat_seen (signature, seen_at) VALUES (?, ?) ON CONFLICT DO NOTHING`, signature, w.Now)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return refuse(409, "This request came before.")
		}
		about := "slack:" + signature[3:19]
		if in.Kind == "unfurl" {
			// Slack sends an event again when it heard no answer: an event is done once.
			about = "slack:" + in.Source + ":" + in.UnfurlID
		}
		return w.Tx.QueryRowContext(w.Ctx, `INSERT INTO job (kind, about, payload, run_at) VALUES ('slack', ?, ?, ?) ON CONFLICT (kind, about) DO UPDATE SET kind = kind RETURNING id`,
			about, base64.StdEncoding.EncodeToString(sealed), w.Now).Scan(&job)
	})
	return nil, job, err
}

// readSlack reads what a signed request asks: a slash command and an interaction are forms, an
// event is JSON. answer is what to say back at once, for Slack's check of the address.
func readSlack(kind string, body []byte) (*slackIn, []byte, error) {
	bad := refuse(400, "That isn't a request Slack sends.")
	if strings.HasPrefix(kind, "application/json") {
		var ev struct {
			Type      string `json:"type"`
			Challenge string `json:"challenge"`
			Team      string `json:"team_id"`
			Event     struct {
				Type     string `json:"type"`
				User     string `json:"user"`
				Channel  string `json:"channel"`
				TS       string `json:"message_ts"`
				Thread   string `json:"thread_ts"`
				UnfurlID string `json:"unfurl_id"`
				Source   string `json:"source"`
				Links    []struct {
					URL string `json:"url"`
				} `json:"links"`
				Message struct {
					Thread string `json:"thread_ts"`
				} `json:"message"`
				Previous struct {
					Thread string `json:"thread_ts"`
				} `json:"previous_message"`
			} `json:"event"`
		}
		if json.Unmarshal(body, &ev) != nil {
			return nil, nil, bad
		}
		switch {
		case ev.Type == "url_verification" && ev.Challenge != "" && len(ev.Challenge) < 200:
			raw, _ := json.Marshal(map[string]string{"challenge": ev.Challenge})
			return nil, raw, nil
		case ev.Type == "event_callback" && ev.Event.Type == "message" && slackChannel.MatchString(ev.Event.Channel):
			// A message says only that its conversation has something to read: the reading gets it.
			return &slackIn{Kind: "heard", Team: ev.Team, Channel: ev.Event.Channel, TS: cmp.Or(ev.Event.Thread, ev.Event.Message.Thread, ev.Event.Previous.Thread)}, nil, nil
		case ev.Type == "event_callback" && (ev.Event.Type == "member_joined_channel" || ev.Event.Type == "member_left_channel"):
			return &slackIn{Kind: "joined", Team: ev.Team, User: ev.Event.User}, nil, nil
		case ev.Type != "event_callback" || ev.Event.Type != "link_shared" || len(ev.Event.Links) == 0:
			return nil, []byte{}, nil
		}
		in := &slackIn{Kind: "unfurl", Team: ev.Team, User: ev.Event.User, Channel: ev.Event.Channel, TS: ev.Event.TS, UnfurlID: ev.Event.UnfurlID, Source: ev.Event.Source}
		for _, l := range ev.Event.Links[:min(len(ev.Event.Links), 5)] {
			in.Links = append(in.Links, base.Cut(l.URL, 2000))
		}
		return in, nil, nil
	}
	form, err := url.ParseQuery(string(body))
	if err != nil {
		return nil, nil, bad
	}
	if form.Get("command") != "" {
		return &slackIn{Kind: "command", Team: form.Get("team_id"), User: form.Get("user_id"), Text: base.Cut(form.Get("text"), 500), Reply: form.Get("response_url")}, nil, nil
	}
	var p struct {
		Type string `json:"type"`
		Team struct {
			ID string `json:"id"`
		} `json:"team"`
		User struct {
			ID string `json:"id"`
		} `json:"user"`
		CallbackID string `json:"callback_id"`
		Reply      string `json:"response_url"`
		Channel    struct {
			ID string `json:"id"`
		} `json:"channel"`
		Message struct {
			Text string `json:"text"`
			TS   string `json:"ts"`
		} `json:"message"`
		Actions []struct {
			ActionID string `json:"action_id"`
			Value    string `json:"value"`
		} `json:"actions"`
	}
	if json.Unmarshal([]byte(form.Get("payload")), &p) != nil {
		return nil, nil, bad
	}
	in := &slackIn{Team: p.Team.ID, User: p.User.ID, Reply: p.Reply, Channel: p.Channel.ID}
	switch {
	case p.Type == "message_action" && (p.CallbackID == "create_case" || p.CallbackID == "log_to_record"):
		in.Kind, in.Action, in.Text, in.TS = "shortcut", p.CallbackID, base.Cut(p.Message.Text, 32<<10), p.Message.TS
	case p.Type == "block_actions" && len(p.Actions) == 1 && p.Actions[0].ActionID == "open":
		// Open is a link: Slack opens it, and tells the CRM only that it was pressed.
		return nil, []byte{}, nil
	case p.Type == "block_actions" && len(p.Actions) == 1:
		in.Kind, in.Action, in.Value = "action", p.Actions[0].ActionID, base.Cut(p.Actions[0].Value, 2000)
	default:
		return nil, []byte{}, nil
	}
	return in, nil, nil
}

// slackJob does what a request from Slack asked, as the CRM person with the Slack person's
// email, and answers through Slack's delayed reply.
func (e *Engine) slackJob(ctx context.Context, j *base.Job) error {
	j.Done = true
	var payload string
	if err := e.DB().QueryRowContext(ctx, `SELECT payload FROM job WHERE id = ?`, j.ID).Scan(&payload); err != nil {
		return err
	}
	var in slackIn
	sealed, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return err
	}
	plain, err := e.Unseal(sealed, "slack job")
	if err != nil {
		return err
	}
	if err := json.Unmarshal(plain, &in); err != nil {
		return err
	}
	err = e.slackDo(ctx, &in)
	var wait *base.RateLimited
	switch {
	case errors.As(err, &wait):
		j.Done, j.Next = false, e.Now().Add(wait.After)
		return nil
	case err == errSlackGone:
		return nil
	case err != nil:
		j.Done = false
	}
	return err
}

// slackAs is the CRM person a Slack person is, by the email Slack has for them: nil when the
// CRM has nobody here with it.
func (e *Engine) slackAs(ctx context.Context, user string) (*base.Viewer, error) {
	var got struct {
		User struct {
			Deleted bool `json:"deleted"`
			IsBot   bool `json:"is_bot"`
			Profile struct {
				Email string `json:"email"`
			} `json:"profile"`
		} `json:"user"`
	}
	if err := e.slackCall(ctx, "users.info", url.Values{"user": {user}}, &got); err != nil {
		return nil, err
	}
	email := strings.ToLower(strings.TrimSpace(got.User.Profile.Email))
	if email == "" || got.User.Deleted || got.User.IsBot {
		return nil, nil
	}
	var id int64
	if err := e.DB().QueryRowContext(ctx, `SELECT id FROM _user WHERE lower(email) = ? AND gone_at IS NULL ORDER BY id LIMIT 1`, email).Scan(&id); err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	v, err := e.People(ctx, id)
	if v != nil {
		v.Through = "slack"
	}
	return v, err
}

const slackStranger = "Nobody in the CRM has the email address your Slack profile gives, so nothing was done."

func (e *Engine) slackDo(ctx context.Context, in *slackIn) error {
	v, err := e.slackAs(ctx, in.User)
	if err != nil {
		return err
	}
	if in.Kind == "unfurl" {
		if v == nil {
			return nil
		}
		return e.unfurl(ctx, v, in)
	}
	if v == nil {
		return e.slackReply(ctx, in.Reply, slackStranger, nil)
	}
	switch in.Kind {
	case "command":
		return e.slackFind(ctx, v, in)
	case "shortcut":
		return e.slackShortcut(ctx, v, in)
	}
	return e.slackAct(ctx, v, in)
}

// slackReply answers a person through the reply address Slack gave: seen by them alone.
func (e *Engine) slackReply(ctx context.Context, address, text string, blocks []any) error {
	if address == "" {
		return nil
	}
	body := map[string]any{"response_type": "ephemeral", "replace_original": false, "text": text}
	if blocks != nil {
		body["blocks"] = blocks
	}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(string(raw)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := e.Provider("slack").Do(req)
	if err != nil {
		return fmt.Errorf("slack's reply address could not be reached: %w", err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	switch {
	case resp.StatusCode == 429:
		wait, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
		return &base.RateLimited{After: time.Duration(max(wait, 1)) * time.Second}
	case resp.StatusCode == 404 || resp.StatusCode == 410:
		// Its half hour, or its five answers, are over: nobody is waiting any more.
		return nil
	case resp.StatusCode > 299:
		return fmt.Errorf("slack's reply address answered %d", resp.StatusCode)
	}
	return nil
}

// recordLink is a record's page in the CRM.
func (e *Engine) recordLink(object string, id int64) string {
	return fmt.Sprintf("%s/o/%s/%d", strings.TrimSuffix(e.URL, "/"), object, id)
}

// mrkdwn is text made safe to put in Slack's own markup: its three control characters escaped.
func mrkdwn(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// slackFind is /crm find: the records the person may read that match, each a link.
func (e *Engine) slackFind(ctx context.Context, v *base.Viewer, in *slackIn) error {
	words := strings.TrimSpace(in.Text)
	if verb, rest, _ := strings.Cut(words, " "); strings.EqualFold(verb, "find") {
		words = strings.TrimSpace(rest)
	} else if words == "" || strings.EqualFold(verb, "help") {
		return e.slackReply(ctx, in.Reply, "Try /crm find acme: records you can see in the CRM whose names or fields say acme.", nil)
	}
	if words == "" {
		return e.slackReply(ctx, in.Reply, "Say what to find: /crm find acme.", nil)
	}
	hits, err := e.Find(ctx, v, words, "", false, 8)
	if err != nil {
		return err
	}
	if len(hits) == 0 {
		return e.slackReply(ctx, in.Reply, "Nothing you can see in the CRM matches "+mrkdwn(base.Cut(words, 80))+".", nil)
	}
	lines := make([]string, len(hits))
	c := e.Catalog()
	for i, h := range hits {
		label := h.Object
		if o, err := c.Object(h.Object); err == nil {
			label = o.Label
		}
		lines[i] = fmt.Sprintf("<%s|%s>  %s", e.recordLink(h.Object, h.ID), mrkdwn(cmp.Or(h.Name, "(no name)")), mrkdwn(label))
	}
	text := strings.Join(lines, "\n")
	return e.slackReply(ctx, in.Reply, text, []any{map[string]any{"type": "section", "text": map[string]any{"type": "mrkdwn", "text": text}}})
}

// linked are the records a text links to on this CRM, as object and id.
func (e *Engine) linked(text string) [][2]string {
	base := regexp.QuoteMeta(strings.TrimSuffix(e.URL, "/"))
	var out [][2]string
	for _, m := range regexp.MustCompile(base+`/o/([a-z0-9_]{1,80})/([0-9]{1,18})\b`).FindAllStringSubmatch(text, 20) {
		if !slices.Contains(out, [2]string{m[1], m[2]}) {
			out = append(out, [2]string{m[1], m[2]})
		}
	}
	return out
}

// unfurl previews the links to records a person pasted, those they may read and no others: a
// link to a record they may not read, or to none, is left as it is, alike.
func (e *Engine) unfurl(ctx context.Context, v *base.Viewer, in *slackIn) error {
	unfurls := map[string]any{}
	for _, link := range in.Links {
		found := e.linked(link)
		if len(found) != 1 || strings.TrimSuffix(link, "/") != e.recordLink(found[0][0], must64(found[0][1])) {
			continue
		}
		object, id := found[0][0], must64(found[0][1])
		card, err := e.card(ctx, v, object, id, "", false)
		if err != nil {
			continue
		}
		unfurls[link] = map[string]any{"blocks": card}
	}
	if len(unfurls) == 0 {
		return nil
	}
	raw, _ := json.Marshal(unfurls)
	return e.slackCall(ctx, "chat.unfurl", url.Values{"unfurl_id": {in.UnfurlID}, "source": {in.Source}, "unfurls": {string(raw)}}, nil)
}

func must64(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

// card is a record as a viewer may read it, in Slack's blocks: its name linking back, what it
// is, and words given; with buttons, Take it, and Done for a task or a case.
func (e *Engine) card(ctx context.Context, v *base.Viewer, object string, id int64, words string, buttons bool) ([]any, error) {
	o, err := e.Catalog().Object(object)
	if err != nil {
		return nil, err
	}
	fields := []string{"id"}
	for _, f := range []string{"owner_id"} {
		if o.Field(f) != nil && e.Access.Field(v, o.Field(f)) != "hidden" {
			fields = append(fields, f)
		}
	}
	row, err := e.Get(ctx, v, object, id, fields)
	if err != nil {
		return nil, err
	}
	var name string
	if err := e.DB().QueryRowContext(ctx, `SELECT name FROM record WHERE id = ?`, id).Scan(&name); err != nil {
		return nil, err
	}
	name = cmp.Or(e.Called(v, o, name), o.Label)
	text := fmt.Sprintf("*<%s|%s>*\n%s", e.recordLink(object, id), mrkdwn(base.Cut(name, 200)), mrkdwn(o.Label))
	if owner := base.Str(row["owner_id.name"]); owner != "" {
		text += " · " + mrkdwn(owner)
	}
	if words != "" {
		text += "\n" + mrkdwn(base.Cut(words, 2500))
	}
	blocks := []any{map[string]any{"type": "section", "text": map[string]any{"type": "mrkdwn", "text": text}}}
	if buttons {
		value := fmt.Sprintf("%s:%d", object, id)
		row := []any{map[string]any{"type": "button", "action_id": "open", "text": map[string]any{"type": "plain_text", "text": "Open"}, "url": e.recordLink(object, id)},
			map[string]any{"type": "button", "action_id": "take", "text": map[string]any{"type": "plain_text", "text": "Take it"}, "value": value}}
		if object == "task" || object == "case" {
			row = append(row, map[string]any{"type": "button", "action_id": "done", "style": "primary", "text": map[string]any{"type": "plain_text", "text": "Done"}, "value": value})
		}
		blocks = append(blocks, map[string]any{"type": "actions", "elements": row})
	}
	return blocks, nil
}

// slackShortcut is Create case or Log to record, from a message.
func (e *Engine) slackShortcut(ctx context.Context, v *base.Viewer, in *slackIn) error {
	text := strings.TrimSpace(in.Text)
	if text == "" {
		return e.slackReply(ctx, in.Reply, "That message has no words to use.", nil)
	}
	if in.Action == "create_case" {
		first, _, _ := strings.Cut(text, "\n")
		id, err := e.Create(ctx, v, "case", map[string]any{"subject": base.Cut(first, 255), "description": base.Cut(text, 32<<10), "origin": "Chat"})
		var refusal *base.Error
		if errors.As(err, &refusal) {
			return e.slackReply(ctx, in.Reply, "No case was made: "+refusal.Error(), nil)
		} else if err != nil {
			return err
		}
		var number string
		e.DB().QueryRowContext(ctx, `SELECT name FROM record WHERE id = ?`, id).Scan(&number)
		return e.slackReply(ctx, in.Reply, fmt.Sprintf("Case <%s|%s> made.", e.recordLink("case", id), mrkdwn(number)), nil)
	}
	found := e.linked(text)
	if len(found) == 0 {
		return e.slackReply(ctx, in.Reply, "Log to record puts a message on the records it links to: this one links to none. Paste a record's link into the message, then try again.", nil)
	}
	var placed []string
	var records []int64
	for _, f := range found {
		id := must64(f[1])
		if _, err := e.Get(ctx, v, f[0], id, []string{"id"}); err == nil {
			records = append(records, id)
			placed = append(placed, fmt.Sprintf("<%s|%s>", e.recordLink(f[0], id), f[0]))
		}
	}
	if len(records) == 0 {
		return e.slackReply(ctx, in.Reply, "There's no such record, or it isn't yours to see.", nil)
	}
	_, err := e.LogActivity(ctx, v, Activity{Kind: "note", Records: records, Body: base.Prose(base.Cut(text, 32<<10))})
	var refusal *base.Error
	if errors.As(err, &refusal) {
		return e.slackReply(ctx, in.Reply, "Nothing was logged: "+refusal.Error(), nil)
	} else if err != nil {
		return err
	}
	return e.slackReply(ctx, in.Reply, "Logged on "+strings.Join(placed, ", ")+".", nil)
}

// slackAct is a card's button: Take it makes the record the person's, Done completes a task or
// solves a case. Each is the person's own change, refused as the CRM refuses it.
func (e *Engine) slackAct(ctx context.Context, v *base.Viewer, in *slackIn) error {
	object, raw, _ := strings.Cut(in.Value, ":")
	id := must64(raw)
	const unseen = "There's no such record, or it isn't yours to see."
	if id == 0 || in.Action != "take" && in.Action != "done" {
		return e.slackReply(ctx, in.Reply, unseen, nil)
	}
	if _, err := e.Get(ctx, v, object, id, []string{"id"}); err != nil {
		return e.slackReply(ctx, in.Reply, unseen, nil)
	}
	var err error
	said := "It's yours now."
	switch {
	case in.Action == "take":
		err = e.Update(ctx, v, object, id, map[string]any{"owner_id": v.ID}, nil)
	case object == "task":
		err, said = e.CompleteTask(ctx, v, id), "Done."
	case object == "case":
		err, said = e.Update(ctx, v, object, id, map[string]any{"stage_id": "solved"}, nil), "Solved."
	default:
		return e.slackReply(ctx, in.Reply, "Only a task or a case is done from Slack.", nil)
	}
	var refusal *base.Error
	if errors.As(err, &refusal) {
		return e.slackReply(ctx, in.Reply, refusal.Error(), nil)
	} else if err != nil {
		return err
	}
	return e.slackReply(ctx, in.Reply, said, nil)
}

// Out ----------------------------------------------------------------------------------------

// slackPerson is the Slack person with an email address: "" when there is none.
func (e *Engine) slackPerson(ctx context.Context, email string) (string, error) {
	var got struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	err := e.slackCall(ctx, "users.lookupByEmail", url.Values{"email": {email}}, &got)
	var refusal *base.Error
	if errors.As(err, &refusal) && strings.Contains(refusal.Text, slackWords("users_not_found")) {
		return "", nil
	}
	return got.User.ID, err
}

// SlackChannels are the channels a flow's message may go to, for an Admin picking one: the
// public ones, and the private ones the app was invited to.
func (e *Engine) SlackChannels(ctx context.Context, v *base.Viewer) ([]SlackPlace, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return nil, err
	}
	return e.slackPlaces(ctx)
}
