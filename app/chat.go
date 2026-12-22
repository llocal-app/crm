package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/llocal-app/crm/base/app"
	base "github.com/llocal-app/crm/base/engine"

	"llocal.app/kit"

	"github.com/llocal-app/crm/engine"
)

// Slack, Teams and Zoom: each the company's own app or workflow, a row under Connections with
// Test, what was granted, failures and Retry; and Slack's way in, the open path /slack. What
// changes reaches open pages through live as "connection" events. GET /api/connections (mail.go)
// carries all of it: the slack and zoom apps (manifest, request address, scopes, notes, whether a
// cold start can miss Slack's three seconds), teams (its channels, how one is made, and commands
// inside Teams: false, for a later version), and the slack and zoom connections with their state,
// error, granted and failed slices.
//
//	PUT    /api/setup/connections/slack            {bot_token, signing_secret, client_id}: the secrets kept sealed, never shown again; client_id the app's id there (or an address of one of its pages), for the guide's links; for an Admin
//	PUT    /api/setup/connections/zoom             {account_id, client_id, client_secret}: the secret sealed; for an Admin
//	POST   /api/setup/connections/{kind}/test      slack or zoom: asks who the app is there; the connection made, with what was granted
//	DELETE /api/connections/{id}                   disconnect (mail.go): for Slack and Zoom the sealed secrets go too
//	POST   /api/connections/failures/{id}/retry    a failed slice again (mail.go): for Zoom, the window of finished meetings
//	GET    /api/setup/slack/channels               the channels a flow's message may go to: [{id, name, is_private, is_shared}], a private one once the app is in it
//	GET    /api/setup/slack/reading                what the CRM reads from Slack: {rooms, lacks, ready}; for an Admin
//	PUT    /api/setup/slack/reading/{id}           {account_id | off | auto, reason}: a conversation tied to an account, never read, or left to its members' domains
//	GET    /api/setup/slack/alerts                 ?before=&state=: the alert log, newest first: {lines, failed_last_day, more}; for an Admin
//	GET    /api/records/{object}/{id}/slack        the Slack messages on a record the person may read, as its timeline has them
//	POST   /api/setup/teams                        {name, url}: a Teams channel's workflow address, kept sealed; answers {id}
//	DELETE /api/setup/teams/{id}                   a Teams channel forgotten; flows that tell it then fail with a sentence
//	POST   /api/setup/teams/{id}/test              a card that says so, posted to the channel
//	GET    /api/zoom/me                            whether the company's Zoom hosts the person's meetings, and how long they run: {host, as, longest, why, only}
//	GET    /api/setup/zoom/hosts                   the Zoom account's users, and each person here with the Zoom user who hosts their meetings: {users, people}; for an Admin
//	PUT    /api/setup/zoom/hosts/{id}              {zoom_email}: a person's meetings hosted by that user of the account; empty: by their own address again; for an Admin
//	POST   /api/events/{id}/zoom                   a Zoom meeting for an event, hosted by its owner: answers {meeting_url}
//	POST   /api/notify                             {record_id, message, user_id, in_slack, slack, teams}: tell a colleague (their bell, and Slack with in_slack), a Slack channel or a Teams channel; answers {did}
//
// A flow's tell step takes slack (a channel's id), teams (a channel above) and in_slack.
//
// The open path, for Slack alone: POST /slack takes the slash command /crm, interactions (Create
// case and Log to record from a message, a card's Take it and Done) and the link_shared event,
// each refused unless signed with the app's signing secret, within five minutes and not seen
// before. It answers at once, then does the work and replies through Slack's delayed reply.
func (a *api) chatRoutes() {
	a.Post("/slack", a.slack)
	a.Post("/api/setup/connections/{kind}/test", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		if err := a.e.TestApp(r.Context(), v, r.PathValue("kind")); err != nil {
			return nil, err
		}
		return a.e.ConnectionsOf(r.Context(), v)
	}))
	a.Get("/api/setup/slack/channels", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.SlackChannels(r.Context(), v) }))
	a.Get("/api/setup/slack/reading", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.SlackReading(r.Context(), v) }))
	a.Put("/api/setup/slack/reading/{id}", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in engine.SlackTie
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		return a.e.TieSlack(r.Context(), v, r.PathValue("id"), in)
	}))
	a.Get("/api/setup/slack/alerts", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
		return a.e.SlackAlerts(r.Context(), v, before, r.URL.Query().Get("state"))
	}))
	a.Get("/api/records/{object}/{id}/slack", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		return a.e.TimelineOf(r.Context(), v, r.PathValue("object"), app.ID(r), []string{"chat"}, r.URL.Query().Get("after"), 50, false)
	}))
	a.Post("/api/setup/teams", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in struct {
			Name string `json:"name"`
			URL  string `json:"url"`
		}
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		made, err := a.e.SaveTeamsChannel(r.Context(), v, in.Name, in.URL)
		return map[string]int64{"id": made}, err
	}))
	a.Delete("/api/setup/teams/{id}", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		return nil, a.e.RemoveTeamsChannel(r.Context(), v, app.ID(r))
	}))
	a.Post("/api/setup/teams/{id}/test", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		return nil, a.e.TestTeamsChannel(r.Context(), v, app.ID(r))
	}))
	a.Get("/api/zoom/me", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.ZoomHost(r.Context(), v) }))
	a.Get("/api/setup/zoom/hosts", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.ZoomHosts(r.Context(), v) }))
	a.Put("/api/setup/zoom/hosts/{id}", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in struct {
			Email string `json:"zoom_email"`
		}
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		if err := a.e.LinkZoomHost(r.Context(), v, app.ID(r), in.Email); err != nil {
			return nil, err
		}
		return a.e.ZoomHosts(r.Context(), v)
	}))
	a.Post("/api/events/{id}/zoom", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		link, err := a.e.ZoomLink(r.Context(), v, app.ID(r))
		return map[string]string{"meeting_url": link}, err
	}))
	a.Post("/api/notify", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in engine.Tell
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		did, err := a.e.Notify(r.Context(), v, in)
		return map[string]string{"did": did}, err
	}))
	a.chatTools()
}

// slackLimit is how many requests an address may send to /slack in an hour: Slack sends a
// company's from a few addresses, so it is generous; what passes still needs a signature.
var slackLimit = &limiter{sent: map[[32]byte][]time.Time{}, most: 3000}

// slack takes a request from Slack: checked, kept and answered at once, then worked here, after
// the answer has gone, so the person need not wait for the tick. A reply that misses Slack's
// three seconds (an app just woken) still arrives, through Slack's delayed reply.
func (a *api) slack(w http.ResponseWriter, r *http.Request) {
	private(w)
	if !slackLimit.allow(sender(r), time.Now()) {
		http.Error(w, "Too many requests.", http.StatusTooManyRequests)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 256<<10))
	if err != nil {
		http.Error(w, "That is more than Slack sends.", http.StatusRequestEntityTooLarge)
		return
	}
	answer, job, err := a.e.Heard(r.Context(), r.Header, body)
	var refusal *base.Error
	if errors.As(err, &refusal) {
		w.Header().Set("X-Slack-No-Retry", "1")
		http.Error(w, refusal.Error(), refusal.Status)
		return
	} else if err != nil {
		app.Failed(w, r, err, false)
		return
	}
	if len(answer) > 0 {
		w.Header().Set("Content-Type", "application/json")
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(answer)))
	w.WriteHeader(http.StatusOK)
	w.Write(answer)
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	if job != 0 {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 25*time.Second)
		defer cancel()
		if err := a.e.WorkOn(ctx, job); err != nil {
			app.Failed(unread{}, r, err, false)
		}
	}
}

// unread is a response nobody reads: what goes wrong after Slack was answered is only logged.
type unread struct{}

func (unread) Header() http.Header         { return http.Header{} }
func (unread) Write(b []byte) (int, error) { return len(b), nil }
func (unread) WriteHeader(int)             {}

func (a *api) chatTools() {
	a.Tool("POST /api/notify", kit.Tool{Name: "notify", Title: "Tell someone about a record",
		Description: "Tells a colleague about a record the person may read (a line on their bell, and with in_slack a card in their messages from the CRM's Slack app, found by their email), " +
			"or posts the record as a card with its key facts and Open, Take it and Done buttons to a Slack channel (a private one once the app is invited there) or a Teams channel. " +
			"Each Slack message is a line of the alert log (slack_alerts), with Slack's reason when it did not take it. The colleague must be able to read the record. Ask the person before posting to a channel.",
		Input: app.Args("record_id integer: the record it is about", "message string: what to tell them, as plain text", "user_id? integer: a colleague's number (an owner_id value)",
			"in_slack? boolean: also tell the colleague in Slack", "slack? string: a Slack channel's id, from slack_channels", "teams? integer: a Teams channel's id, from connection_setup")})
	a.Tool("GET /api/setup/slack/channels", kit.Tool{Name: "slack_channels", Title: "List Slack channels",
		Description: "For an Admin: the Slack channels a flow's message or notify may post to, each with its id, name, whether it is private and whether it is shared with another company. " +
			"A private channel is listed only once the CRM's app is invited to it: in the channel, /invite and the app's name."})
	a.Tool("GET /api/setup/slack/reading", kit.Tool{Name: "slack_reading", Title: "What the CRM reads from Slack",
		Description: "For an Admin: each Slack conversation the CRM's app is in (shared with another company, the company's own, a group message), whether the CRM reads it, the account it is tied to " +
			"and why (domain: its outside members' email domains; put: an Admin's pick; off: never read), who in it is outside, how many messages it kept, and when it was last read. " +
			"lacks names the permissions an app made from an older manifest still needs: then the person pastes the manifest from connection_setup again at Slack and reinstalls the app. " +
			"The app reads only conversations it is in: a person invites it to each, with /invite in the channel."})
	a.Tool("PUT /api/setup/slack/reading/{id}", kit.Tool{Name: "slack_tie", Title: "Tie a Slack channel to an account",
		Description: "For an Admin: ties a Slack conversation to an account, so its threads land on that account's timeline (a company's own channel is read only once tied), or says never read it (off), " +
			"or leaves it to its outside members' email domains (auto). What it kept already stays. Say why in reason. Ask the person before tying a channel of the company's own: everything said in it is kept.",
		Input: app.Args("id string: the conversation's id, from slack_reading", "account_id? integer: the account", "off? boolean: never read it", "auto? boolean: back to its members' domains", "reason string: why, in a sentence")})
	a.Tool("GET /api/setup/slack/alerts", kit.Tool{Name: "slack_alerts", Title: "Read the Slack alert log",
		Description: "For an Admin: what the CRM posted to Slack, newest first: about which record, from which flow or person, to which channel or person, when, and whether Slack took it " +
			"(sent; failed, with Slack's reason in words; held: a flow's message held back because one went for the record within its once_per). A hundred at a time: pass before, the last line's id, for more.",
		Input: app.Args("before? integer: a line's id, for the lines before it", "state? string: sent, failed or held")})
	a.Tool("GET /api/records/{object}/{id}/slack", kit.Tool{Name: "slack_conversations", Title: "Read a record's Slack conversations",
		Description: "The Slack messages on a record the person may read, newest first, as its timeline has them: who wrote each, when, what it says, its files' names and links, and its link in Slack (url). " +
			"A channel tied to an account puts its threads on that account; a message from a lead or contact puts it on them too.",
		Input: app.Args("object string: the record's object", "id integer: the record", "after? string: the cursor the last page gave, for more")})
	a.Tool("POST /api/setup/connections/{kind}/test", kit.Tool{Name: "test_connection", Title: "Test Slack or Zoom",
		Description: "For an Admin: checks the company's Slack or Zoom app with the secrets a person pasted in Connections, and answers what Connections shows. Secrets are never given to an agent: a person pastes them.",
		Input:       app.Args("kind string: slack or zoom")})
	a.Tool("POST /api/setup/teams/{id}/test", kit.Tool{Name: "test_teams_channel", Title: "Test a Teams channel",
		Description: "For an Admin: posts a card to a Teams channel saying the CRM can reach it.", Input: app.Args("id integer: the channel, from connection_setup's teams.channels")})
	a.Tool("DELETE /api/setup/teams/{id}", kit.Tool{Name: "remove_teams_channel", Title: "Remove a Teams channel",
		Description: "For an Admin: forgets a Teams channel's address. Flows that tell it then fail with a sentence. Ask the person first.", Input: app.Args("id integer: the channel")})
	a.Tool("GET /api/zoom/me", kit.Tool{Name: "zoom_host", Title: "Whether Zoom hosts your meetings",
		Description: "Whether the company's Zoom can host the person's meetings (they are a user in its account), and if their plan ends a meeting early, after how many minutes (40 on Zoom's Basic plan). " +
			"Refused while Zoom isn't connected. Read it before making a Zoom link for a meeting longer than that, and tell the person."})
	a.Tool("GET /api/setup/zoom/hosts", kit.Tool{Name: "zoom_hosts", Title: "Who Zoom hosts meetings for",
		Description: "For an Admin: the company's Zoom account's users (email, name, whether on Basic), and each person in the CRM with the Zoom user who hosts their meetings (host; empty when none does, " +
			"since their address isn't a Zoom user's; linked when an Admin linked them to one). Read it after Zoom's Test, and offer to link whoever has no host."})
	a.Tool("PUT /api/setup/zoom/hosts/{id}", kit.Tool{Name: "zoom_link_person", Title: "Link a person to a Zoom user",
		Description: "For an Admin: a person's Zoom meetings are hosted by this user of the company's Zoom account, whatever the person's own address (a gmail.com sign-in on an account of one user, say): " +
			"their meeting links are made for that user, and that user's finished meetings are read as theirs (once, as the first one's, when two share a user). An empty zoom_email takes the link off. Ask the person first, naming the Zoom user.",
		Input: app.Args("id integer: the person, from zoom_hosts' people", "zoom_email string: one of zoom_hosts' users, or empty")})
	a.Tool("POST /api/events/{id}/zoom", kit.Tool{Name: "zoom_link", Title: "Make a Zoom link for an event",
		Description: "Makes a Zoom meeting for an event the person may change, hosted by the event's owner (a Zoom user in the company's account, by email, or the one an Admin linked them to with zoom_link_person), and puts its link on the event. " +
			"Once the meeting ends, who came, the recording's link and the transcript arrive on the event's timeline by themselves.", Input: app.Args("id integer: the event")})
}
