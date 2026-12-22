package engine

import (
	"strings"

	"github.com/llocal-app/crm/i18n"
)

// TellStep is where else a tell step says its message.
type TellStep struct {
	Slack        string `json:"slack,omitempty"`         // a channel's id, which gets the message as a card
	SlackName    string `json:"slack_name,omitempty"`    // the channel's name as it was picked, which the alert log says even once Slack hides the channel from the app
	SlackPrivate bool   `json:"slack_private,omitempty"` // it was a private channel when picked: Slack not finding it means the app isn't in it
	Teams        int64  `json:"teams,omitempty"`         // a Teams channel, by its row in Setup's Connections
	InSlack      bool   `json:"in_slack,omitempty"`      // the people named are told in Slack too, found there by their email
	OncePer      string `json:"once_per,omitempty"`      // Slack is told of one record at most once an hour, a day or a week
}

func (e *Engine) tellFlows() {
	e.Step("tell", StepKind{Own: func() any { return new(TellStep) }, Check: checkPost, Do: doPost, Outside: func(s Step) func(*Doing) (string, error) {
		if s.Own.(*TellStep).where() == "" {
			return nil
		}
		return post
	}})
}

func toPeople(s Step) bool { return s.User != 0 || s.Owner || s.Manager || s.Team != 0 || s.Role != "" }

func checkPost(k *Checking) {
	s := k.st.Own.(*TellStep)
	switch {
	case toPeople(k.st.Step) || k.st.Round != 0:
		k.Whom()
	case s.Slack == "" && s.Teams == 0:
		k.Bad("", refuse(400, "Say whom, or pick a Slack or Teams channel to post to."))
	}
	checkTold(k)
	connected := k.Exists(`SELECT 1 FROM integration WHERE kind = 'slack' AND secret IS NOT NULL`)
	if s.Slack != "" && (!slackChannel.MatchString(s.Slack) || len(s.SlackName) > 80 || !connected) {
		k.Bad("slack", refuse(400, "Pick a Slack channel, once Slack is connected in Connections."))
	}
	if s.InSlack && (!toPeople(k.st.Step) || !connected) {
		k.Bad("in_slack", refuse(400, "Telling people in Slack needs Slack connected in Connections, and someone named to tell."))
	}
	if _, ok := oncePer[s.OncePer]; s.OncePer != "" && (!ok || s.Slack == "" && !s.InSlack) {
		k.Bad("once_per", refusing(400, i18n.T("flow.once_per", "Slack is told at most once an hour, a day or a week for a record, when the step posts to Slack.")))
	}
	if s.Teams != 0 && !k.Exists(`SELECT 1 FROM webhook WHERE id = ? AND kind = 'teams' AND is_active = 1`, s.Teams) {
		k.Bad("teams", refuse(400, "Pick a Teams channel from Connections."))
	}
}

func doPost(d *Doing) error {
	where := d.st.Own.(*TellStep).where()
	did := ""
	if d.ahead != nil {
		if d.ahead.err != nil {
			return d.ahead.err
		}
		did = d.ahead.did
	}
	if !toPeople(d.st.Step) {
		d.Say("Would "+where, did)
		return nil
	}
	told, err := d.tellThem()
	if where == "" {
		d.Say("Would tell "+told, "Told "+told)
	} else {
		d.Say("Would tell "+told+" and "+where, "Told "+told+", "+did)
	}
	return err
}

// post does what a flow's tell step sends outside, before the step's transaction: the
// card to a Slack channel, to the people named in Slack, and to a Teams channel.
func post(d *Doing) (string, error) {
	message, err := d.Render(d.st.message)
	if err != nil {
		return "", err
	}
	object, record, name := "", int64(0), ""
	if o := d.object(); o != nil && d.row != nil {
		object, record, name = o.Name, d.r.record, str(d.row["_name"])
	}
	s := d.st.Own.(*TellStep)
	var did []string
	card := func() ([]any, error) {
		if record == 0 {
			return []any{map[string]any{"type": "section", "text": map[string]any{"type": "mrkdwn", "text": mrkdwn(message)}}}, nil
		}
		return d.e.cardFor(d.ctx, d.v, object, record, message)
	}
	if s.Slack != "" {
		blocks, err := card()
		if err != nil {
			return "", err
		}
		a := alert{to: s.Slack, private: s.SlackPrivate, text: alertText(name, message), blocks: blocks, record: record, flow: d.r.f.id, by: d.v}
		if s.SlackName != "" {
			a.toName = "#" + s.SlackName
		}
		if held, err := d.e.held(d.ctx, a, s.OncePer); err != nil {
			return "", err
		} else if held {
			did = append(did, "held back: posted to Slack within the "+s.OncePer)
		} else if err := d.e.post(d.ctx, a); err != nil {
			return "", err
		} else {
			did = append(did, "posted to Slack")
		}
	}
	if s.InSlack {
		people, err := d.Whom()
		if err != nil {
			return "", err
		}
		var emails []string
		for _, p := range people {
			emails = append(emails, d.Name(`SELECT email FROM _user WHERE id = ?`, p))
		}
		if record == 0 {
			return "", refuse(400, "A message in Slack to people is about a record: start the flow on one.")
		}
		said, err := d.e.slackTell(d.ctx, d.v, d.r.f.id, s.OncePer, emails, message, object, record, name)
		if err != nil {
			return "", err
		}
		did = append(did, said)
	}
	if s.Teams != 0 {
		link := ""
		if record != 0 {
			link = d.e.recordLink(object, record)
		}
		if err := d.e.teamsPost(d.ctx, s.Teams, message, name, link); err != nil {
			return "", err
		}
		did = append(did, "posted to Teams")
	}
	return strings.Join(did, ", "), nil
}

// where is where it posts outside, as a dry run says it: "tell in Slack and post
// to a Slack channel".
func (s *TellStep) where() string {
	var parts []string
	if s.InSlack {
		parts = append(parts, "tell in Slack")
	}
	if s.Slack != "" {
		parts = append(parts, "post to a Slack channel")
	}
	if s.Teams != 0 {
		parts = append(parts, "post to a Teams channel")
	}
	return strings.Join(parts, " and ")
}
