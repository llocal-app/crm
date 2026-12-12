package engine

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// What Slack, Teams and Zoom share: Test, the measure of a cold start, the jobs, and telling
// someone or somewhere about a record.

// ColdStart is how long this CRM takes from a cold start to answering, as measured, against
// Slack's three seconds: whether an app llocal has put to sleep can miss them. A late answer is
// still delivered, through Slack's delayed reply; the person waits for it.
type ColdStart struct {
	Measured int    `json:"measured_ms"` // the binary's start to its first answer, with 200,000 records
	On       string `json:"measured_on"` // what it was measured on
	Limit    int    `json:"limit_ms"`    // Slack's
	MayMiss  bool   `json:"may_miss"`    // a cold start can take longer than Slack waits
	Awake    string `json:"awake"`       // what keeps the app awake, so it never starts cold
}

// coldStart is scripts/coldstart.sh's figure, 2026-12-06: 190,001 records in a 131 MB file, the
// server in a container of 512 MB and one CPU, about a second to Slack's answer with the file
// already read once by the machine (0.76 to 1.17 s), and 8.9 s the first time, the file read
// from disk. On a laptop outside a container, 0.23 to 0.25 s, and 1.4 s the first time. llocal
// waking a container under its sandbox adds its own time, not measured here.
var coldStart = ColdStart{Measured: 8918, On: "a container of 512 MB and one CPU with 190,001 records, the file read from disk; about 1 s once it has been read", Limit: 3000, MayMiss: true, Awake: "Pro, which stays awake"}

// chats readies Slack's and Zoom's jobs, and Zoom's meetings following their events.
func (e *Engine) chats() {
	e.jobs["slack"], e.jobs["zoom_meetings"], e.jobs["zoom_event"] = e.slackJob, e.zoomMeetings, e.zoomFollow
	e.slacks()
	e.Before("event", e.zoomSteps)
}

// TestApp checks the company's Slack or Zoom app with the secrets pasted: who it is there,
// kept as the connection with what was granted. For an Admin.
func (e *Engine) TestApp(ctx context.Context, v *Viewer, kind string) error {
	if err := admin(v); err != nil {
		return err
	}
	switch kind {
	case "slack":
		if err := e.testSlack(ctx, v); err != nil {
			return err
		}
		// What a Test finds is in sight when it answers: the app's conversations are listed now.
		var watch int64
		if err := e.db.QueryRowContext(ctx, `SELECT id FROM job WHERE kind = 'slack_watch' AND about = ''`).Scan(&watch); err != nil {
			return err
		}
		return e.WorkOn(ctx, watch)
	case "zoom":
		return e.testZoom(ctx, v)
	}
	return refuse(404, "Slack and Zoom are tested here; Google and Microsoft by signing in.")
}

// TeamsSetup is what Connections shows of Teams: the channels flows may tell, how a channel's
// address is made, and that commands inside Teams are for a later version.
type TeamsSetup struct {
	Channels []TeamsChannel `json:"channels"`
	Notes    []string       `json:"notes"`
	Commands bool           `json:"commands"` // false: nothing typed in Teams reaches the CRM yet
}

func (e *Engine) teamsSetup(ctx context.Context, v *Viewer) (*TeamsSetup, error) {
	channels, err := e.TeamsChannels(ctx, v)
	return &TeamsSetup{Channels: channels, Notes: []string{
		"In the Teams channel: More options (…), Workflows, then \"Send webhook alerts to a channel\". Pick the team and channel, save, and copy the webhook link it gives.",
		"Paste it here with a name for the channel. The link is a secret: it is kept sealed and never shown again.",
		"The workflow belongs to whoever made it in Teams: add a co-owner there, so it doesn't stop when they leave.",
		"Cards from the CRM appear in the channel as the Workflows bot. Commands typed inside Teams come in a later version.",
	}}, err
}

// Tell is a message about a record, to colleagues or a channel: a colleague's bell (and their
// messages from the app in Slack, found by their email, when in_slack), a Slack channel, or a
// Teams channel.
type Tell struct {
	Record  int64  `json:"record_id"`
	Message string `json:"message"`
	User    int64  `json:"user_id"`
	InSlack bool   `json:"in_slack"`
	Slack   string `json:"slack"` // a channel's id
	Teams   int64  `json:"teams"` // a Teams channel from Connections
}

// Notify tells colleagues or a channel about a record the viewer may read, as the viewer.
func (e *Engine) Notify(ctx context.Context, v *Viewer, t Tell) (string, error) {
	if v == nil || v.ID == 0 {
		return "", refuse(403, "Only someone signed in tells people about a record.")
	}
	t.Message = strings.TrimSpace(t.Message)
	switch {
	case t.Message == "" || len(t.Message) > 3000:
		return "", &Error{Status: 400, Fields: []FieldError{{"message", "Say what to tell them, in 3,000 characters at most."}}}
	case t.User == 0 && t.Slack == "" && t.Teams == 0:
		return "", refuse(400, "Say whom to tell: a colleague, a Slack channel or a Teams channel.")
	case t.Slack != "" && !slackChannel.MatchString(t.Slack):
		return "", &Error{Status: 400, Fields: []FieldError{{"slack", "A Slack channel is its id, like C0123ABCD."}}}
	}
	object, name, err := e.readableName(ctx, v, t.Record)
	if err != nil {
		return "", err
	}
	words := v.Name + ": " + t.Message
	var did []string
	if t.User != 0 {
		colleague, err := e.People(ctx, t.User)
		if err == sql.ErrNoRows || err == nil && colleague == nil {
			return "", &Error{Status: 400, Fields: []FieldError{{"user_id", "That person is not in the CRM."}}}
		} else if err != nil {
			return "", err
		}
		if _, err := e.Get(ctx, colleague, object, t.Record, []string{"id"}); err != nil {
			return "", &Error{Status: 400, Fields: []FieldError{{"user_id", colleague.Name + " can't see this record, so they can't be told of it."}}}
		}
		if err := e.write(ctx, v, func(w *work) error { return w.tell(t.User, "flow", t.Record, words, "notify:"+randomID()) }); err != nil {
			return "", err
		}
		did = append(did, "told "+colleague.Name)
		if t.InSlack {
			said, err := e.slackTell(ctx, v, 0, "", []string{colleague.Email}, words, object, t.Record, name)
			if err != nil {
				return strings.Join(did, ", "), err
			}
			did = append(did, said)
		}
	}
	if t.Slack != "" {
		blocks, err := e.cardFor(ctx, v, object, t.Record, words)
		if err != nil {
			return "", err
		}
		if err := e.post(ctx, alert{to: t.Slack, text: alertText(name, words), blocks: blocks, record: t.Record, by: v}); err != nil {
			return strings.Join(did, ", "), err
		}
		did = append(did, "posted to Slack")
	}
	if t.Teams != 0 {
		if err := e.teamsPost(ctx, t.Teams, words, name, e.recordLink(object, t.Record)); err != nil {
			return strings.Join(did, ", "), err
		}
		did = append(did, "posted to Teams")
	}
	return strings.Join(did, ", "), nil
}

// readableName is a record's object and what it is called to the viewer (its object's label
// where its name is hidden from them), when they may read it.
func (e *Engine) readableName(ctx context.Context, v *Viewer, id int64) (string, string, error) {
	var object int64
	var name string
	if err := e.db.QueryRowContext(ctx, `SELECT object_id, name FROM record WHERE id = ? AND deleted_at IS NULL`, id).Scan(&object, &name); err != nil {
		return "", "", cmpErr(ignore(err, sql.ErrNoRows), refuse(404, "There's no such record, or it isn't yours to see."))
	}
	o := e.Catalog().byID[object]
	if o == nil || !o.stored() {
		return "", "", refuse(404, "There's no such record, or it isn't yours to see.")
	}
	if _, err := e.Get(ctx, v, o.Name, id, []string{"id"}); err != nil {
		return "", "", refuse(404, "There's no such record, or it isn't yours to see.")
	}
	return o.Name, cmp.Or(e.called(v, o, name), o.Label), nil
}

// slackTell posts a card about a record to people's messages from the app, each found in Slack
// by their email; it says who was told and who isn't in Slack. A flow's, at most once a period.
func (e *Engine) slackTell(ctx context.Context, by *Viewer, flow int64, per string, emails []string, words, object string, record int64, name string) (string, error) {
	var told, missing int
	for _, email := range emails {
		if email == "" {
			missing++
			continue
		}
		who, err := e.slackPerson(ctx, email)
		if err != nil {
			return "", err
		}
		if who == "" {
			missing++
			continue
		}
		blocks, err := e.cardFor(ctx, flowViewer("tell"), object, record, words)
		if err != nil {
			return "", err
		}
		a := alert{to: who, toName: toName(ctx, e, email), text: alertText(name, words), blocks: blocks, record: record, flow: flow, by: by}
		if held, err := e.held(ctx, a, per); err != nil || held {
			if err != nil {
				return "", err
			}
			continue
		}
		if err := e.post(ctx, a); err != nil {
			return "", err
		}
		told++
	}
	said := fmt.Sprintf("told %d in Slack", told)
	if missing > 0 {
		said += fmt.Sprintf(" (%d not in Slack)", missing)
	}
	return said, nil
}

// tellOutside does what a flow's tell step sends outside, before the step's transaction: the
// card to a Slack channel, to the people named in Slack, and to a Teams channel.
func (x *exec) tellOutside(ctx context.Context, st step, row map[string]any) (string, error) {
	message, err := x.render(ctx, x.e.db, st.message, row)
	if err != nil {
		return "", err
	}
	object, record, name := "", int64(0), ""
	if o := x.r.f.object; o != nil && row != nil {
		object, record, name = o.Name, x.r.record, str(row["_name"])
	}
	var did []string
	card := func() ([]any, error) {
		if record == 0 {
			return []any{map[string]any{"type": "section", "text": map[string]any{"type": "mrkdwn", "text": mrkdwn(message)}}}, nil
		}
		return x.e.cardFor(ctx, x.v, object, record, message)
	}
	if st.Slack != "" {
		blocks, err := card()
		if err != nil {
			return "", err
		}
		a := alert{to: st.Slack, private: st.SlackPrivate, text: alertText(name, message), blocks: blocks, record: record, flow: x.r.f.id, by: x.v}
		if st.SlackName != "" {
			a.toName = "#" + st.SlackName
		}
		if held, err := x.e.held(ctx, a, st.OncePer); err != nil {
			return "", err
		} else if held {
			did = append(did, "held back: posted to Slack within the "+st.OncePer)
		} else if err := x.e.post(ctx, a); err != nil {
			return "", err
		} else {
			did = append(did, "posted to Slack")
		}
	}
	if st.InSlack {
		people, err := x.whom(ctx, x.e.db, st, row)
		if err != nil {
			return "", err
		}
		var emails []string
		for _, p := range people {
			emails = append(emails, x.name(ctx, x.e.db, `SELECT email FROM _user WHERE id = ?`, p))
		}
		if record == 0 {
			return "", refuse(400, "A message in Slack to people is about a record: start the flow on one.")
		}
		said, err := x.e.slackTell(ctx, x.v, x.r.f.id, st.OncePer, emails, message, object, record, name)
		if err != nil {
			return "", err
		}
		did = append(did, said)
	}
	if st.Teams != 0 {
		link := ""
		if record != 0 {
			link = x.e.recordLink(object, record)
		}
		if err := x.e.teamsPost(ctx, st.Teams, message, name, link); err != nil {
			return "", err
		}
		did = append(did, "posted to Teams")
	}
	return strings.Join(did, ", "), nil
}
