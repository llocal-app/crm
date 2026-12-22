package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/i18n"
)

// Slack out: every message the CRM posts goes through post, which keeps a line of the alert log
// (what, to where, when, and whether Slack took it, in its words when it did not). A flow's Tell
// may post at most once a period for a record: one held back within it is a line too, so a busy
// record never floods a channel and the log says why nothing came.

// oncePer are the periods a flow's Slack message may be limited to, for one record.
var oncePer = map[string]time.Duration{"hour": time.Hour, "day": 24 * time.Hour, "week": 7 * 24 * time.Hour}

// alert is one message to post: to a channel or a person's messages with the app, about a
// record or none, from a flow or a person. A channel's name and whether it is private are as its
// flow's step picked it, or as the CRM last listed it.
type alert struct {
	to, toName string
	private    bool
	text       string
	blocks     []any
	record     int64
	flow       int64
	by         *base.Viewer
}

// post posts an alert and keeps its line of the log, whether Slack took it or not.
func (e *Engine) post(ctx context.Context, a alert) error {
	raw, _ := json.Marshal(a.blocks)
	var got struct {
		TS string `json:"ts"`
	}
	err := e.slackCall(ctx, "chat.postMessage", url.Values{"channel": {a.to}, "text": {base.Cut(a.text, 3000)}, "blocks": {string(raw)}, "unfurl_links": {"false"}}, &got)
	var wait *base.RateLimited
	if errors.As(err, &wait) {
		// Slack asked to wait: the run waits and tries again, and only what came of that is logged.
		return err
	}
	state, why := "sent", ""
	var refusal *base.Error
	if errors.As(err, &refusal) {
		state, why = "failed", refusal.Error()
		// Slack hides a private channel from an app that isn't in it: it is not found, rather than not joined.
		if strings.Contains(why, slackWords("channel_not_found")) && (a.private || e.Exists(ctx, e.DB(), `SELECT 1 FROM slack_channel WHERE id = ? AND is_private = 1`, a.to) == nil) {
			why = strings.Replace(why, slackWords("channel_not_found"), slackWords("not_in_channel"), 1)
		}
	} else if err != nil {
		state, why = "failed", i18n.T("slack.unreachable", "Slack could not be reached.").String()
	}
	if logged := e.logAlert(ctx, a, state, why, got.TS); logged != nil {
		return logged
	}
	return err
}

// logAlert keeps a line of the alert log.
func (e *Engine) logAlert(ctx context.Context, a alert, state, why, ts string) error {
	var by, through any
	if a.by != nil && a.by.ID != 0 {
		by = a.by.ID
	}
	if a.by != nil && a.by.Through != "" && a.flow == 0 {
		through = a.by.Through
	}
	name := a.toName
	if name == "" {
		e.DB().QueryRowContext(ctx, `SELECT '#' || name FROM slack_channel WHERE id = ?`, a.to).Scan(&name)
		name = cmp.Or(name, a.to)
	}
	_, err := e.DB().ExecContext(ctx, `INSERT INTO slack_alert (record_id, flow_id, sent_by, through, sent_to, sent_to_name, state, error, ts, sent_at) VALUES (nullif(?, 0), nullif(?, 0), ?, ?, ?, ?, ?, ?, nullif(?, ''), ?)`,
		a.record, a.flow, by, through, a.to, base.Cut(name, 255), state, base.Cut(why, 500), ts, e.Stamp())
	e.Changed(base.Event{Object: "connection", ID: 0})
	return err
}

// held says a flow posted about a record to somewhere within its period: then this one is held
// back, and the log says so.
func (e *Engine) held(ctx context.Context, a alert, per string) (bool, error) {
	period, ok := oncePer[per]
	if !ok || a.flow == 0 || a.record == 0 {
		return false, nil
	}
	if e.Exists(ctx, e.DB(), `SELECT 1 FROM slack_alert WHERE flow_id = ? AND record_id = ? AND sent_to = ? AND state = 'sent' AND sent_at > ?`,
		a.flow, a.record, a.to, e.Now().Add(-period).UTC().Format(base.Stamp)) != nil {
		return false, nil
	}
	return true, e.logAlert(ctx, a, "held", i18n.T("slack.held", "{per, select, hour {One was posted about it within the hour.} day {One was posted about it within the day.} other {One was posted about it within the week.}}",
		"per", per).String(), "")
}

// keyFacts are the fields a card shows of a record, those its object has, in this order, at
// most four: what a person would ask first.
var keyFacts = []string{"amount", "stage_id", "close_date", "priority", "company", "source", "account_id", "due_date", "email"}

// facts are a record's key facts as its viewer may read them: each its label and value, said as
// the CRM says them.
func (e *Engine) facts(ctx context.Context, v *base.Viewer, o *base.Object, id int64) ([]any, error) {
	var names []string
	for _, n := range keyFacts {
		if f := o.Field(n); f != nil && e.Access.Field(v, f) != "hidden" && len(names) < 4 {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return nil, nil
	}
	row, err := e.Get(ctx, v, o.Name, id, names)
	if err != nil {
		return nil, err
	}
	c := e.Catalog()
	var out []any
	for _, n := range names {
		said := base.Str(row[n+".name"])
		if said == "" {
			said = c.Said(ctx, e.DB(), o.Field(n), row[n])
		}
		if said != "" {
			out = append(out, map[string]any{"type": "mrkdwn", "text": "*" + mrkdwn(o.Field(n).Label) + "*\n" + mrkdwn(base.Cut(said, 200))})
		}
	}
	return out, nil
}

// AlertLine is a line of the alert log, as Setup shows it.
type AlertLine struct {
	ID       int64   `json:"id"`
	Record   *int64  `json:"record_id"`
	Object   *string `json:"object"`
	Named    *string `json:"record_id.name"`
	Flow     *int64  `json:"flow_id"`
	FlowName *string `json:"flow_id.name"`
	By       *int64  `json:"sent_by"`
	ByName   *string `json:"sent_by.name"`
	Through  *string `json:"through"`
	To       string  `json:"to_id"`
	ToName   string  `json:"to_name"`
	State    string  `json:"state"` // sent, failed, held
	Error    string  `json:"error"`
	SentAt   string  `json:"sent_at"`
	Link     *string `json:"slack_url"` // the message in Slack, once it took it
}

// AlertLog is what the CRM posted to Slack, newest first, a hundred at a time before a line;
// with how many failed in the last day. For an Admin.
type AlertLog struct {
	Lines  []AlertLine `json:"lines"`
	Failed int         `json:"failed_last_day"`
	More   bool        `json:"more"`
}

func (e *Engine) SlackAlerts(ctx context.Context, v *base.Viewer, before int64, state string) (*AlertLog, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return nil, err
	}
	if state != "" && state != "sent" && state != "failed" && state != "held" {
		return nil, base.RefusingOn("state", i18n.T("slack.alert_states", "An alert was sent, failed or held back."))
	}
	if before <= 0 {
		before = 1 << 62
	}
	out := &AlertLog{Lines: []AlertLine{}}
	if err := e.DB().QueryRowContext(ctx, `SELECT count(*) FROM slack_alert WHERE state = 'failed' AND sent_at > ?`, e.Now().Add(-24*time.Hour).UTC().Format(base.Stamp)).Scan(&out.Failed); err != nil {
		return nil, err
	}
	var host sql.NullString
	if ws, err := e.slackReady(ctx); err != nil {
		return nil, err
	} else if ws != nil {
		host = sql.NullString{String: ws.host, Valid: true}
	}
	c := e.Catalog()
	err := base.Each(ctx, e.DB(), `SELECT a.id, a.record_id, r.object_id, r.name, a.flow_id, f.name, a.sent_by, u.name, a.through, a.sent_to, a.sent_to_name, a.state, a.error, a.sent_at, coalesce(a.ts, '')
		FROM slack_alert a LEFT JOIN record r ON r.id = a.record_id LEFT JOIN flow f ON f.id = a.flow_id LEFT JOIN _user u ON u.id = a.sent_by
		WHERE a.id < ? AND (? = '' OR a.state = ?) ORDER BY a.id DESC LIMIT 101`, []any{before, state, state}, func(rows *sql.Rows) error {
		var l AlertLine
		var object sql.NullInt64
		var ts string
		if err := rows.Scan(&l.ID, &l.Record, &object, &l.Named, &l.Flow, &l.FlowName, &l.By, &l.ByName, &l.Through, &l.To, &l.ToName, &l.State, &l.Error, &l.SentAt, &ts); err != nil {
			return err
		}
		if o := c.ByID[object.Int64]; o != nil {
			l.Object = &o.Name
			if l.Named != nil {
				named := e.Called(v, o, *l.Named)
				l.Named = &named
			}
		}
		if ts != "" && host.Valid {
			link := "https://" + host.String + "/archives/" + l.To + "/p" + strings.ReplaceAll(ts, ".", "")
			l.Link = &link
		}
		out.Lines = append(out.Lines, l)
		return nil
	})
	if len(out.Lines) > 100 {
		out.Lines, out.More = out.Lines[:100], true
	}
	return out, err
}

// SlackPlace is a channel a message may go to, for an Admin picking one: private ones only
// once the app is in them, which the picker says.
type SlackPlace struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Private bool   `json:"is_private"`
	Shared  bool   `json:"is_shared"` // shared with another company
}

// slackPlaces lists the channels a message may go to: public ones, and the private ones the
// app is in, once it may see them.
func (e *Engine) slackPlaces(ctx context.Context) ([]SlackPlace, error) {
	types := "public_channel"
	if ws, err := e.slackReady(ctx); err != nil {
		return nil, err
	} else if ws != nil && len(ws.lacks()) == 0 {
		types = "public_channel,private_channel"
	}
	out := []SlackPlace{}
	cursor := ""
	for range 10 {
		var got struct {
			Channels []struct {
				ID      string `json:"id"`
				Name    string `json:"name"`
				Private bool   `json:"is_private"`
				Shared  bool   `json:"is_ext_shared"`
			} `json:"channels"`
			Meta struct {
				Next string `json:"next_cursor"`
			} `json:"response_metadata"`
		}
		if err := e.slackCall(ctx, "conversations.list", url.Values{"exclude_archived": {"true"}, "types": {types}, "limit": {"200"}, "cursor": {cursor}}, &got); err != nil {
			return nil, err
		}
		for _, c := range got.Channels {
			out = append(out, SlackPlace{c.ID, c.Name, c.Private, c.Shared})
		}
		if cursor = got.Meta.Next; cursor == "" {
			break
		}
	}
	return out, nil
}

// cardFor is a record's card as a flow or a person posts it: its name linking back, its key
// facts, the words, and buttons: Open, Take it, and Done for a task or a case.
func (e *Engine) cardFor(ctx context.Context, v *base.Viewer, object string, id int64, words string) ([]any, error) {
	blocks, err := e.card(ctx, v, object, id, words, true)
	if err != nil {
		return nil, err
	}
	o, _ := e.Catalog().Object(object)
	facts, err := e.facts(ctx, v, o, id)
	if err != nil {
		return nil, err
	}
	if len(facts) > 0 {
		blocks = append(blocks[:1], append([]any{map[string]any{"type": "section", "fields": facts}}, blocks[1:]...)...)
	}
	return blocks, nil
}

// alertText is the words a notification of a card shows: the record's name, then what was said.
func alertText(name, words string) string {
	return strings.TrimPrefix(cmp.Or(name, "")+": "+words, ": ")
}

// toName is how the log names a person told in Slack.
func toName(ctx context.Context, e *Engine, email string) string {
	var name string
	e.DB().QueryRowContext(ctx, `SELECT name FROM _user WHERE lower(email) = lower(?)`, email).Scan(&name)
	return cmp.Or(name, email)
}
