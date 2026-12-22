package engine

import (
	"strings"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/i18n"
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
	e.Step("tell", base.StepKind{Own: func() any { return new(TellStep) }, Check: checkPost, Do: doPost, Outside: func(s base.Step) func(*base.Doing) (string, error) {
		if s.Own.(*TellStep).where() == "" {
			return nil
		}
		return e.postStep
	}})
}

func toPeople(s base.Step) bool {
	return s.User != 0 || s.Owner || s.Manager || s.Team != 0 || s.Role != ""
}

func checkPost(k *base.Checking) {
	s := k.Step().Own.(*TellStep)
	switch {
	case toPeople(*k.Step()) || k.Step().Round != 0:
		k.Whom()
	case s.Slack == "" && s.Teams == 0:
		k.Bad("", base.Refuse(400, "Say whom, or pick a Slack or Teams channel to post to."))
	}
	base.CheckTold(k)
	connected := k.Exists(`SELECT 1 FROM integration WHERE kind = 'slack' AND secret IS NOT NULL`)
	if s.Slack != "" && (!slackChannel.MatchString(s.Slack) || len(s.SlackName) > 80 || !connected) {
		k.Bad("slack", base.Refuse(400, "Pick a Slack channel, once Slack is connected in Connections."))
	}
	if s.InSlack && (!toPeople(*k.Step()) || !connected) {
		k.Bad("in_slack", base.Refuse(400, "Telling people in Slack needs Slack connected in Connections, and someone named to tell."))
	}
	if _, ok := oncePer[s.OncePer]; s.OncePer != "" && (!ok || s.Slack == "" && !s.InSlack) {
		k.Bad("once_per", base.Refusing(400, i18n.T("flow.once_per", "Slack is told at most once an hour, a day or a week for a record, when the step posts to Slack.")))
	}
	if s.Teams != 0 && !k.Exists(`SELECT 1 FROM webhook WHERE id = ? AND kind = 'teams' AND is_active = 1`, s.Teams) {
		k.Bad("teams", base.Refuse(400, "Pick a Teams channel from Connections."))
	}
}

func doPost(d *base.Doing) error {
	where := d.Step().Own.(*TellStep).where()
	did, err := d.Ahead()
	if err != nil {
		return err
	}
	if !toPeople(*d.Step()) {
		d.Say("Would "+where, did)
		return nil
	}
	told, err := d.TellThem()
	if where == "" {
		d.Say("Would tell "+told, "Told "+told)
	} else {
		d.Say("Would tell "+told+" and "+where, "Told "+told+", "+did)
	}
	return err
}

// post does what a flow's tell step sends outside, before the step's transaction: the
// card to a Slack channel, to the people named in Slack, and to a Teams channel.
func (e *Engine) postStep(d *base.Doing) (string, error) {
	message, err := d.Message()
	if err != nil {
		return "", err
	}
	object, record, name := "", int64(0), ""
	if o := d.Object(); o != nil && d.Row != nil {
		object, record, name = o.Name, d.Record(), base.Str(d.Row["_name"])
	}
	s := d.Step().Own.(*TellStep)
	var did []string
	card := func() ([]any, error) {
		if record == 0 {
			return []any{map[string]any{"type": "section", "text": map[string]any{"type": "mrkdwn", "text": mrkdwn(message)}}}, nil
		}
		return e.cardFor(d.Ctx, d.V, object, record, message)
	}
	if s.Slack != "" {
		blocks, err := card()
		if err != nil {
			return "", err
		}
		a := alert{to: s.Slack, private: s.SlackPrivate, text: alertText(name, message), blocks: blocks, record: record, flow: d.Flow(), by: d.V}
		if s.SlackName != "" {
			a.toName = "#" + s.SlackName
		}
		if held, err := e.held(d.Ctx, a, s.OncePer); err != nil {
			return "", err
		} else if held {
			did = append(did, "held back: posted to Slack within the "+s.OncePer)
		} else if err := e.post(d.Ctx, a); err != nil {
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
			return "", base.Refuse(400, "A message in Slack to people is about a record: start the flow on one.")
		}
		said, err := e.slackTell(d.Ctx, d.V, d.Flow(), s.OncePer, emails, message, object, record, name)
		if err != nil {
			return "", err
		}
		did = append(did, said)
	}
	if s.Teams != 0 {
		link := ""
		if record != 0 {
			link = e.recordLink(object, record)
		}
		if err := e.teamsPost(d.Ctx, s.Teams, message, name, link); err != nil {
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
