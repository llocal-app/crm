package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/i18n"
)

// Slack in: the conversations with people outside the company, read by the tick as mail is,
// since a CRM on llocal runs only on its ticks and one run privately cannot take Slack's events.
// Every 15 minutes slack_watch lists the conversations the company's app is in and, for a
// channel shared with another company or a group message, who in it is outside, by their team
// and their address; such a channel is its account's by those addresses' domains, unless an Admin
// picked one, and the company's own channels are read only once an Admin ties one to an account.
// Each conversation read is a slack_read job with its own place: a pass reads from the last whole
// pass's newest message, less a week for edits and deletes, to now (back to the company's
// mail_days the first time), each thread whose replies changed with it. Every message is put
// through capture's decision (capture.go) as mail is. An event from Slack only makes its
// conversation's reading due. docs/integrations/SLACK.md says what Slack's documents say of each call.

const (
	slackEvery   = 5 * time.Minute    // how often a conversation is read without an event
	slackLook    = 15 * time.Minute   // how often the app's conversations are listed
	slackFollow  = 7 * 24 * time.Hour // how far back each pass reads again, for edits and deletes
	slackMembers = 6 * time.Hour      // how often a channel's members are asked again
)

// slackHistory are the scopes reading needs: an app made from an older manifest lacks them.
var slackHistory = []string{"channels:history", "groups:read", "groups:history", "mpim:read", "mpim:history"}

// slackReads is the condition, on slack_channel, that the CRM reads a conversation: the app is in
// it, no Admin said never, and it is with people outside, or an Admin tied it to an account.
const slackReads = `is_member = 1 AND coalesce(reason, '') <> 'off' AND (coalesce(reason, '') = 'put' OR kind IN ('shared', 'mpim') AND outside <> '[]')`

// slackStamp is a ts as Slack gives one: seconds, a point and microseconds.
var slackStamp = regexp.MustCompile(`^[0-9]{9,11}\.[0-9]{6}$`)

// slackTS is a time as Slack's ts writes it, which sorts as text.
func slackTS(t time.Time) string { return fmt.Sprintf("%d.%06d", t.Unix(), t.Nanosecond()/1000) }

// slackAt is when a ts was: the zero time for none.
func slackAt(ts string) time.Time {
	s, frac, _ := strings.Cut(ts, ".")
	sec, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return time.Time{}
	}
	micro, _ := strconv.ParseInt((frac + "000000")[:6], 10, 64)
	return time.Unix(sec, micro*1000).UTC()
}

// slackWorkspace is the workspace the app is connected to: its team, its address, the scopes
// granted, and who connected it. ok is false while it is not connected.
type slackWorkspace struct {
	team, host, granted string
	by                  sql.NullInt64
}

func (e *Engine) slackReady(ctx context.Context) (*slackWorkspace, error) {
	w := &slackWorkspace{}
	err := e.DB().QueryRowContext(ctx, `SELECT g.tenant, n.account, n.granted, n.user_id FROM integration g JOIN connection n ON n.integration_id = g.id
		WHERE g.kind = 'slack' AND g.secret IS NOT NULL AND g.state = 'ready' AND n.state = 'connected' ORDER BY n.id DESC LIMIT 1`).Scan(&w.team, &w.host, &w.granted, &w.by)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return w, err
}

// lacks are the scopes reading needs that the app was not granted.
func (w *slackWorkspace) lacks() []string {
	have := strings.Fields(strings.ReplaceAll(w.granted, ",", " "))
	return slices.DeleteFunc(slices.Clone(slackHistory), func(s string) bool { return slices.Contains(have, s) })
}

// slackUser is someone in Slack, as users.info says.
type slackUser struct {
	id, team, email, name string
	bot, gone, outside    bool
}

// slackPeople are who each Slack id is, asked once a slice.
type slackPeople struct {
	e     *Engine
	team  string
	known map[string]*slackUser
}

func (e *Engine) slackPeople(team string) *slackPeople {
	return &slackPeople{e: e, team: team, known: map[string]*slackUser{}}
}

// get is who an id is: someone from another company's team, a stranger to the workspace or one
// of its guests is outside it.
func (p *slackPeople) get(ctx context.Context, id string) (*slackUser, error) {
	if u, ok := p.known[id]; ok {
		return u, nil
	}
	var got struct {
		User struct {
			Team       string `json:"team_id"`
			Name       string `json:"name"`
			Real       string `json:"real_name"`
			Deleted    bool   `json:"deleted"`
			Bot        bool   `json:"is_bot"`
			Stranger   bool   `json:"is_stranger"`
			Guest      bool   `json:"is_restricted"`
			SingleSeat bool   `json:"is_ultra_restricted"`
			Profile    struct {
				Email   string `json:"email"`
				Real    string `json:"real_name"`
				Display string `json:"display_name"`
			} `json:"profile"`
		} `json:"user"`
	}
	err := p.e.slackCall(ctx, "users.info", url.Values{"user": {id}}, &got)
	var refusal *base.Error
	if errors.As(err, &refusal) && err != errSlackGone {
		u := &slackUser{id: id, gone: true}
		p.known[id] = u
		return u, nil
	} else if err != nil {
		return nil, err
	}
	g := got.User
	u := &slackUser{id: id, team: g.Team, email: strings.ToLower(strings.TrimSpace(g.Profile.Email)), name: base.Cut(cmp.Or(g.Profile.Real, g.Real, g.Profile.Display, g.Name), 255),
		bot: g.Bot || id == "USLACKBOT", gone: g.Deleted}
	u.outside = g.Stranger || g.Guest || g.SingleSeat || g.Team != "" && g.Team != p.team
	if !base.EmailForm.MatchString(u.email) {
		u.email = ""
	}
	p.known[id] = u
	return u, nil
}

// The conversations the app is in ---------------------------------------------------------------

// slackWatch lists the conversations the app is in, asks who is outside in those that may be with
// another company, ties each to its account, and keeps a reading job for each the CRM reads.
func (e *Engine) slackWatch(ctx context.Context, j *base.Job) error {
	j.Next = e.Now().Add(slackLook)
	ws, err := e.slackReady(ctx)
	if err != nil || ws == nil || len(ws.lacks()) > 0 {
		return err
	}
	now := e.Stamp()
	if j.Progress["listed"] == 0 {
		cursor := ""
		for range 20 {
			var got struct {
				Channels []struct {
					ID       string `json:"id"`
					Name     string `json:"name"`
					Private  bool   `json:"is_private"`
					Member   bool   `json:"is_member"`
					Group    bool   `json:"is_mpim"`
					Shared   bool   `json:"is_ext_shared"`
					Pending  bool   `json:"is_pending_ext_shared"`
					Archived bool   `json:"is_archived"`
				} `json:"channels"`
				Meta struct {
					Next string `json:"next_cursor"`
				} `json:"response_metadata"`
			}
			if err := e.slackCall(ctx, "conversations.list", url.Values{"types": {"public_channel,private_channel,mpim"}, "exclude_archived": {"true"}, "limit": {"200"}, "cursor": {cursor}}, &got); err != nil {
				return e.slackWait(j, err)
			}
			for _, c := range got.Channels {
				kind := "internal"
				switch {
				case c.Group:
					kind = "mpim"
				case c.Shared || c.Pending:
					kind = "shared"
				}
				if !slackChannel.MatchString(c.ID) || c.Archived {
					continue
				}
				if _, err := e.DB().ExecContext(ctx, `INSERT INTO slack_channel (id, kind, name, is_private, is_member, seen_at) VALUES (?, ?, ?, ?, ?, ?)
					ON CONFLICT (id) DO UPDATE SET kind = excluded.kind, name = excluded.name, is_private = excluded.is_private, is_member = excluded.is_member, seen_at = excluded.seen_at`,
					c.ID, kind, base.Cut(c.Name, 255), c.Private || c.Group, c.Member, now); err != nil {
					return err
				}
			}
			if cursor = got.Meta.Next; cursor == "" {
				break
			}
		}
		// What Slack no longer lists, the app left or it was archived: it is read no more.
		if _, err := e.DB().ExecContext(ctx, `UPDATE slack_channel SET is_member = 0 WHERE seen_at < ?`, now); err != nil {
			return err
		}
		j.Progress["listed"] = 1
	}
	people := e.slackPeople(ws.team)
	until := time.Now().Add(fetchFor)
	for time.Now().Before(until) {
		var id string
		err := e.DB().QueryRowContext(ctx, `SELECT id FROM slack_channel WHERE is_member = 1 AND kind IN ('shared', 'mpim') AND coalesce(reason, '') <> 'off' AND (checked_at IS NULL OR checked_at < ?)
			ORDER BY checked_at IS NOT NULL, id LIMIT 1`, e.Now().Add(-slackMembers).UTC().Format(base.Stamp)).Scan(&id)
		if err == sql.ErrNoRows {
			break
		} else if err != nil {
			return err
		}
		if err := e.slackMembers(ctx, ws, people, id); err != nil {
			return e.slackWait(j, err)
		}
	}
	if time.Now().After(until) {
		j.Next = e.Now()
		return nil
	}
	j.Progress = map[string]int64{}
	if _, err := e.DB().ExecContext(ctx, `INSERT INTO job (kind, about, run_at) SELECT 'slack_read', id, ? FROM slack_channel WHERE `+slackReads+` ON CONFLICT (kind, about) DO NOTHING`, now); err != nil {
		return err
	}
	// The alert log keeps ninety days.
	_, err = e.DB().ExecContext(ctx, `DELETE FROM slack_alert WHERE sent_at < ?`, e.Now().AddDate(0, 0, -90).UTC().Format(base.Stamp))
	e.Changed(base.Event{Object: "connection", ID: 0})
	return err
}

// slackWait is a job's answer to Slack asking it to wait, or no longer taking the app.
func (e *Engine) slackWait(j *base.Job, err error) error {
	var wait *base.RateLimited
	switch {
	case errors.As(err, &wait):
		j.Next = e.Now().Add(wait.After)
		return nil
	case err == errSlackGone:
		j.Next = e.Now().Add(slackLook)
		return nil
	}
	return err
}

// slackMembers asks who is in a channel: those outside the company are kept, and a channel no
// Admin tied is its account's when their domains are one account's.
func (e *Engine) slackMembers(ctx context.Context, ws *slackWorkspace, people *slackPeople, channel string) error {
	var got struct {
		Members []string `json:"members"`
	}
	if err := e.slackCall(ctx, "conversations.members", url.Values{"channel": {channel}, "limit": {"200"}}, &got); err != nil {
		var refusal *base.Error
		if errors.As(err, &refusal) && err != errSlackGone {
			_, err = e.DB().ExecContext(ctx, `UPDATE slack_channel SET checked_at = ?, error = ? WHERE id = ?`, e.Stamp(), refusal.Error(), channel)
		}
		return err
	}
	var k *capturer
	outside, inside := []string{}, []int64{}
	for _, id := range got.Members {
		u, err := people.get(ctx, id)
		if err != nil {
			return err
		}
		if u.bot || u.gone {
			continue
		}
		if k == nil {
			if k, err = e.capturing(ctx, 0); err != nil {
				return err
			}
		}
		if u.outside && (u.email == "" || !k.inside(u.email)) {
			outside = append(outside, cmp.Or(u.email, "slack:"+u.id))
			continue
		}
		var person int64
		if u.email != "" && e.DB().QueryRowContext(ctx, `SELECT id FROM _user WHERE lower(email) = ? AND gone_at IS NULL`, u.email).Scan(&person) == nil {
			inside = append(inside, person)
		}
	}
	slices.Sort(outside)
	listed, _ := json.Marshal(slices.Compact(outside))
	// The outside members' domains, at one account, are that account; at none or at several, none.
	var account sql.NullInt64
	accounts := map[int64]bool{}
	for _, a := range outside {
		if _, d, ok := strings.Cut(a, "@"); ok && !slices.Contains(base.FreeMailDomains, d) {
			if id, _, err := e.accountAt(ctx, a); err != nil {
				return err
			} else if id != 0 {
				accounts[id] = true
				account = sql.NullInt64{Int64: id, Valid: true}
			}
		}
	}
	if len(accounts) != 1 {
		account = sql.NullInt64{}
	}
	whose := ws.by
	if len(inside) > 0 {
		whose = sql.NullInt64{Int64: inside[0], Valid: true}
	}
	_, err := e.DB().ExecContext(ctx, `UPDATE slack_channel SET outside = ?, checked_at = ?, error = '', user_id = coalesce(user_id, ?),
		account_id = CASE WHEN reason IS NULL OR reason = 'domain' THEN ? ELSE account_id END,
		reason = CASE WHEN reason IS NULL OR reason = 'domain' THEN CASE WHEN ? IS NULL THEN NULL ELSE 'domain' END ELSE reason END WHERE id = ?`,
		string(listed), e.Stamp(), whose, account, account, channel)
	return err
}

// slackHeard is what an event from Slack does: its conversation's reading is due now, with the
// thread it named read again; a conversation the CRM has not listed yet is listed.
func (e *Engine) slackHeard(ctx context.Context, channel, thread string) error {
	return e.write(ctx, nil, func(w *work) error {
		if slackStamp.MatchString(thread) {
			if err := w.Exec(`UPDATE slack_channel SET recheck = json_insert(recheck, '$[#]', ?) WHERE id = ?1 AND NOT EXISTS (SELECT 1 FROM json_each(recheck) WHERE value = ?2) AND json_array_length(recheck) < 50`,
				thread, channel); err != nil {
				return err
			}
		}
		res, err := w.Tx.ExecContext(w.Ctx, `UPDATE job SET run_at = ? WHERE kind = 'slack_read' AND about = ?`, w.Now, channel)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 && w.e.Exists(w.Ctx, w.Tx, `SELECT 1 FROM slack_channel WHERE id = ?`, channel) != nil {
			_, err = w.slackWatchNow()
		}
		return err
	})
}

// slackJoined is someone joining or leaving a conversation the app is in: when it is the app
// itself, the app's conversations are listed again now, and the answer is that job, which the
// way in works once Slack has its answer.
func (e *Engine) slackJoined(ctx context.Context, user string) (int64, error) {
	var job int64
	return job, e.write(ctx, nil, func(w *work) error {
		if user == "" || w.e.Exists(w.Ctx, w.Tx, `SELECT 1 FROM integration WHERE kind = 'slack' AND bot_user = ?`, user) != nil {
			return nil
		}
		var err error
		job, err = w.slackWatchNow()
		return err
	})
}

// slackWatchNow makes the listing of the app's conversations due now, from its start.
func (w *work) slackWatchNow() (int64, error) {
	var job int64
	return job, w.Tx.QueryRowContext(w.Ctx, `INSERT INTO job (kind, about, run_at) VALUES ('slack_watch', '', ?1)
		ON CONFLICT (kind, about) DO UPDATE SET run_at = ?1, progress = '{}', lease_ends_at = NULL, failed_at = NULL, tries = 0 RETURNING id`, w.Now).Scan(&job)
}

// Reading a conversation -----------------------------------------------------------------------

// slackRoom is a conversation the CRM reads, as its row has it.
type slackRoom struct {
	id, kind, name, reason, passFrom, passTo, cursor, readTo string
	outside, recheck                                         []string
	account, user                                            sql.NullInt64
	pass                                                     int64
	off                                                      bool // its account is switched off for capture
}

// slackMsg is a message as conversations.history and conversations.replies give it.
type slackMsg struct {
	Subtype string `json:"subtype"`
	User    string `json:"user"`
	Bot     string `json:"bot_id"`
	Text    string `json:"text"`
	TS      string `json:"ts"`
	Thread  string `json:"thread_ts"`
	Replies int    `json:"reply_count"`
	Latest  string `json:"latest_reply"`
	Files   []struct {
		Name      string `json:"name"`
		Title     string `json:"title"`
		Size      int64  `json:"size"`
		Permalink string `json:"permalink"`
	} `json:"files"`
}

// slackRead is a slice of a conversation's reading: the threads an event named, then the pass
// under way, or a new one. It comes back in five minutes, at once while there is more.
func (e *Engine) slackRead(ctx context.Context, j *base.Job) error {
	ws, err := e.slackReady(ctx)
	if err != nil || ws == nil || len(ws.lacks()) > 0 {
		j.Next = e.Now().Add(slackLook)
		return err
	}
	room, err := e.slackRoom(ctx, j.About)
	if err != nil || room == nil {
		j.Done = room == nil
		return err
	}
	r := &slackReader{e: e, ws: ws, room: room, people: e.slackPeople(ws.team)}
	if r.k, err = e.capturing(ctx, room.user.Int64); err != nil {
		return err
	}
	if err := e.DB().QueryRowContext(ctx, `SELECT coalesce(personal_mail, '') = 'shared' FROM company`).Scan(&r.shared); err != nil && err != sql.ErrNoRows {
		return err
	}
	err = r.read(ctx, j)
	var refusal *base.Error
	if errors.As(err, &refusal) && err != errSlackGone {
		// Slack refused this conversation (the app was taken out of it, say): it says why in Connections, and is tried again later.
		if _, err := e.DB().ExecContext(ctx, `UPDATE slack_channel SET error = ? WHERE id = ?`, refusal.Error(), room.id); err != nil {
			return err
		}
		e.Changed(base.Event{Object: "connection", ID: 0})
		j.Next = e.Now().Add(slackLook)
		return nil
	}
	return e.slackWait(j, err)
}

func (e *Engine) slackRoom(ctx context.Context, id string) (*slackRoom, error) {
	r := &slackRoom{id: id}
	var outside, recheck string
	err := e.DB().QueryRowContext(ctx, `SELECT s.kind, s.name, coalesce(s.reason, ''), s.pass_from, s.pass_to, s.place, s.read_to, s.outside, s.recheck, s.account_id, s.user_id, s.pass,
		coalesce(a.can_capture, 1) = 0 FROM slack_channel s LEFT JOIN account a ON a.id = s.account_id WHERE s.id = ? AND `+slackReads, id).Scan(
		&r.kind, &r.name, &r.reason, &r.passFrom, &r.passTo, &r.cursor, &r.readTo, &outside, &recheck, &r.account, &r.user, &r.pass, &r.off)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	json.Unmarshal([]byte(outside), &r.outside)
	json.Unmarshal([]byte(recheck), &r.recheck)
	return r, err
}

// slackReader reads one conversation for one slice.
type slackReader struct {
	e      *Engine
	ws     *slackWorkspace
	room   *slackRoom
	people *slackPeople
	k      *capturer
	shared bool
}

func (r *slackReader) read(ctx context.Context, j *base.Job) error {
	e, room := r.e, r.room
	for _, thread := range room.recheck {
		if err := r.thread(ctx, thread, ""); err != nil {
			return err
		}
	}
	if len(room.recheck) > 0 {
		if _, err := e.DB().ExecContext(ctx, `UPDATE slack_channel SET recheck = '[]' WHERE id = ?`, room.id); err != nil {
			return err
		}
	}
	if room.passFrom == "" {
		var days int
		if err := e.DB().QueryRowContext(ctx, `SELECT mail_days FROM company`).Scan(&days); err != nil {
			return err
		}
		from := e.Now().AddDate(0, 0, -days)
		if again := slackAt(room.readTo).Add(-slackFollow); room.readTo != "" && again.After(from) {
			from = again
		}
		room.passFrom, room.passTo, room.cursor, room.pass = slackTS(from), slackTS(e.Now()), "", room.pass+1
		if _, err := e.DB().ExecContext(ctx, `UPDATE slack_channel SET pass_from = ?, pass_to = ?, place = '', pass = ? WHERE id = ?`, room.passFrom, room.passTo, room.pass, room.id); err != nil {
			return err
		}
	}
	for until := time.Now().Add(fetchFor); time.Now().Before(until); {
		var got struct {
			Messages []slackMsg `json:"messages"`
			Meta     struct {
				Next string `json:"next_cursor"`
			} `json:"response_metadata"`
		}
		if err := e.slackCall(ctx, "conversations.history", url.Values{"channel": {room.id}, "oldest": {room.passFrom}, "latest": {room.passTo}, "inclusive": {"true"},
			"limit": {"200"}, "cursor": {room.cursor}}, &got); err != nil {
			return err
		}
		for _, m := range got.Messages {
			if m.Thread != "" && m.Thread != m.TS && m.Subtype != "thread_broadcast" || !slackStamp.MatchString(m.TS) {
				continue
			}
			if m.Subtype == "thread_broadcast" {
				// A reply also sent to the channel is kept in its thread.
				if _, err := r.keep(ctx, m, m.Thread); err != nil {
					return err
				}
				continue
			}
			if _, err := r.keep(ctx, m, m.TS); err != nil {
				return err
			}
			if m.Replies > 0 && m.Latest >= room.passFrom {
				if err := r.thread(ctx, m.TS, fmt.Sprintf("%d:%s", m.Replies, m.Latest)); err != nil {
					return err
				}
			}
		}
		room.cursor = got.Meta.Next
		if room.cursor != "" {
			if _, err := e.DB().ExecContext(ctx, `UPDATE slack_channel SET place = ? WHERE id = ?`, room.cursor, room.id); err != nil {
				return err
			}
			continue
		}
		// A whole pass: a first message of the stretch it read that Slack no longer has was deleted there.
		if err := e.write(ctx, &base.Viewer{Admin: true, Through: "slack"}, func(w *work) error {
			w.Events = append(w.Events, base.Event{Object: "activity", ID: 0})
			return w.forget(fmt.Sprintf(`SELECT item_id FROM slack_message WHERE channel_id = '%s' AND ts = thread_ts AND ts >= '%s' AND ts <= '%s' AND pass < %d`,
				room.id, room.passFrom, room.passTo, room.pass))
		}); err != nil {
			return err
		}
		if _, err := e.DB().ExecContext(ctx, `UPDATE slack_channel SET read_to = pass_to, pass_from = '', pass_to = '', place = '', error = '', read_at = ? WHERE id = ?`, e.Stamp(), room.id); err != nil {
			return err
		}
		e.Changed(base.Event{Object: "connection", ID: 0})
		j.Next = e.Now().Add(slackEvery)
		return nil
	}
	j.Next = e.Now()
	return nil
}

// thread reads a thread's replies again when they changed since the last read (state is its
// first message's reply count and latest reply, "" to read it whatever): each is kept, and one
// Slack no longer has was deleted there.
func (r *slackReader) thread(ctx context.Context, thread, state string) error {
	e, room := r.e, r.room
	var was string
	if e.DB().QueryRowContext(ctx, `SELECT replies FROM slack_message WHERE channel_id = ? AND ts = ?`, room.id, thread).Scan(&was) == nil && state != "" && was == state {
		return nil
	}
	seen := []string{thread}
	cursor := ""
	for range 10 {
		var got struct {
			Messages []slackMsg `json:"messages"`
			Meta     struct {
				Next string `json:"next_cursor"`
			} `json:"response_metadata"`
		}
		if err := e.slackCall(ctx, "conversations.replies", url.Values{"channel": {room.id}, "ts": {thread}, "limit": {"200"}, "cursor": {cursor}}, &got); err != nil {
			return err
		}
		for _, m := range got.Messages {
			if m.TS == thread {
				if state == "" {
					state = fmt.Sprintf("%d:%s", m.Replies, m.Latest)
				}
				continue
			}
			seen = append(seen, m.TS)
			if _, err := r.keep(ctx, m, thread); err != nil {
				return err
			}
		}
		if cursor = got.Meta.Next; cursor == "" {
			break
		}
	}
	listed, _ := json.Marshal(seen)
	return e.write(ctx, &base.Viewer{Admin: true, Through: "slack"}, func(w *work) error {
		if err := w.Exec(`UPDATE slack_message SET replies = ? WHERE channel_id = ? AND ts = ?`, state, room.id, thread); err != nil {
			return err
		}
		w.Events = append(w.Events, base.Event{Object: "activity", ID: 0})
		return w.forget(fmt.Sprintf(`SELECT item_id FROM slack_message WHERE channel_id = '%s' AND thread_ts = '%s' AND ts NOT IN (SELECT value FROM json_each('%s'))`,
			room.id, thread, strings.ReplaceAll(string(listed), "'", "''")))
	})
}

// slackKept are the subtypes of message that are someone saying something: the rest are joins,
// leaves, topics, a bot's, a deleted message's place in its thread.
var slackKept = []string{"", "thread_broadcast", "file_share", "me_message"}

// keep keeps one message if capture's decision keeps it: in a channel tied to an account, on the
// account; from a lead or contact, on them; from strangers only, as its person's alone, held a
// while. One kept already is changed to what it now says. It answers the item, 0 for none.
func (r *slackReader) keep(ctx context.Context, m slackMsg, thread string) (int64, error) {
	e, room := r.e, r.room
	if !slices.Contains(slackKept, m.Subtype) || m.Bot != "" || m.User == "" || !slackStamp.MatchString(m.TS) || !slackStamp.MatchString(thread) {
		return 0, nil
	}
	ref, threadRef := "slack:"+room.id+":"+m.TS, "slack:"+room.id+":"+thread
	var item int64
	var body, attached string
	err := e.DB().QueryRowContext(ctx, `SELECT id, body, attached FROM item WHERE ref_key = ? AND ref = ?`, base.RefKey(ref), ref).Scan(&item, &body, &attached)
	if err != nil && err != sql.ErrNoRows {
		return 0, err
	}
	text, err := r.words(ctx, m.Text)
	if err != nil {
		return 0, err
	}
	files := r.files(m)
	if item != 0 {
		// Seen again: what it says now, if it was edited there.
		return item, e.write(ctx, &base.Viewer{Admin: true, Through: "slack"}, func(w *work) error {
			if err := w.Exec(`UPDATE slack_message SET pass = ? WHERE item_id = ?`, room.pass, item); err != nil || body == base.Cut(text, 32<<10) && attached == files {
				return err
			}
			w.Events = append(w.Events, base.Event{Object: "activity", ID: item})
			if err := w.Exec(`UPDATE item SET body = ?, attached = ?, has_attachments = ? WHERE id = ?`, base.Cut(text, 32<<10), files, files != "[]", item); err != nil {
				return err
			}
			if err := w.Exec(`UPDATE item SET updated_at = ? WHERE id = ?`, w.Now, item); err != nil {
				return err
			}
			return w.Exec(`UPDATE item_search SET body = trim((SELECT subject FROM conversation WHERE id = (SELECT conversation_id FROM item WHERE id = ?1)) || ' ' || ?2) WHERE rowid = ?1`, item, base.Cut(text, 32<<10))
		})
	}
	if strings.TrimSpace(text) == "" && files == "[]" {
		return 0, nil
	}
	if gone, err := e.gone(ctx, ref, threadRef); err != nil || gone {
		return 0, err
	}
	u, err := r.people.get(ctx, m.User)
	if err != nil || u.bot || u.gone {
		return 0, err
	}
	k := r.k
	speaks := u.outside && (u.email == "" || !k.inside(u.email))
	var outside []string
	if speaks {
		outside = append(outside, cmp.Or(u.email, "slack:"+u.id))
	}
	for _, a := range room.outside {
		if !slices.Contains(outside, a) {
			outside = append(outside, a)
		}
	}
	var addresses []string
	for _, a := range outside {
		if base.EmailForm.MatchString(a) {
			addresses = append(addresses, a)
		}
	}
	listed, _ := json.Marshal(addresses)
	// Internal, never, noise: nothing is written. A channel an Admin tied is read whoever speaks in it.
	switch {
	case len(outside) == 0 && room.reason != "put", room.off:
		return 0, nil
	case slices.ContainsFunc(addresses, k.shut) || u.email != "" && (k.shut(u.email) || k.noisy(u.email)):
		return 0, nil
	case e.Exists(ctx, e.DB(), `SELECT 1 FROM endpoint WHERE kind = 'email' AND is_ignored = 1 AND address IN (SELECT value FROM json_each(?))`, string(listed)) == nil:
		return 0, nil
	}
	var person *known
	account := room.account.Int64
	if speaks && u.email != "" {
		p, ok, err := e.whose(ctx, u.email)
		if err != nil {
			return 0, err
		}
		if ok && p.off {
			return 0, nil
		}
		if ok {
			person = &p
		} else if account == 0 {
			if at, on, err := e.accountAt(ctx, u.email); err != nil || !on {
				return 0, err
			} else if at != 0 {
				account = at
			}
		}
	}
	strangers := account == 0 && person == nil
	at := slackAt(m.TS)
	var conversation sql.NullInt64
	if err := base.Ignore(e.DB().QueryRowContext(ctx, `SELECT id FROM conversation WHERE thread_ref = ? AND kind = 'chat'`, threadRef).Scan(&conversation), sql.ErrNoRows); err != nil {
		return 0, err
	}
	if strangers && speaks && !conversation.Valid && at.Before(e.Now().Add(-heldFor)) {
		// A stranger's first word is held a fortnight from when it was said: older words read back are not held at all.
		return 0, nil
	}
	link := "https://" + r.ws.host + "/archives/" + room.id + "/p" + strings.ReplaceAll(m.TS, ".", "")
	if thread != m.TS {
		link += "?thread_ts=" + thread + "&cid=" + room.id
	}
	err = e.write(ctx, &base.Viewer{Admin: true, Through: "slack"}, func(w *work) error {
		id := conversation.Int64
		if !conversation.Valid {
			var private, held any
			// With strangers, or only someone at an account's domain, it is its person's alone; a group message is as personal mail is.
			if strangers || person == nil && !room.account.Valid || room.kind == "mpim" && !r.shared {
				private = room.user
			}
			if strangers && speaks {
				held = at.Add(heldFor).UTC().Format(base.Stamp)
			}
			// A group message is named by who is in it, as Slack's own name for it lists them: mpdm-maya--dana-1.
			subject := "#" + room.name
			if room.kind == "mpim" {
				subject = strings.Join(strings.Split(regexp.MustCompile(`^mpdm-|-[0-9]+$`).ReplaceAllString(room.name, ""), "--"), ", ")
			}
			if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO conversation (kind, subject, private_user_id, thread_ref, held_until, created_at) VALUES ('chat', ?, ?, ?, ?, ?) RETURNING id`,
				base.Cut(subject, 255), private, threadRef, held, w.Now).Scan(&id); err != nil {
				return err
			}
		} else if !strangers || !speaks {
			if err := w.Exec(`UPDATE conversation SET held_until = NULL WHERE id = ? AND held_until IS NOT NULL`, id); err != nil {
				return err
			}
		}
		var from int64
		var err error
		if u.email != "" {
			if from, _, _, err = w.address(u.email, u.name); err == nil && !speaks {
				err = w.Exec(`UPDATE endpoint SET user_id = (SELECT id FROM _user WHERE lower(email) = ?1 AND gone_at IS NULL) WHERE kind = 'email' AND address = ?1 AND person_id IS NULL AND user_id IS NULL`, u.email)
			}
		} else {
			err = w.Tx.QueryRowContext(w.Ctx, `INSERT INTO endpoint (kind, address, name, created_at) VALUES ('other', ?, ?, ?) ON CONFLICT (kind, address) DO UPDATE SET name = excluded.name RETURNING id`,
				"slack:"+u.id, u.name, w.Now).Scan(&from)
		}
		if err != nil {
			return err
		}
		direction := "out"
		if speaks {
			direction = "in"
		}
		if item, err = w.say(id, said{kind: "chat", direction: direction, public: true, at: at.Format(base.Stamp), ref: ref, body: base.Cut(text, 32<<10), files: files != "[]", attached: files, from: from}); err != nil || item == 0 {
			return err
		}
		if err := w.Exec(`UPDATE item SET url = ? WHERE id = ?`, link, item); err != nil {
			return err
		}
		if err := w.Exec(`INSERT INTO slack_message (item_id, channel_id, ts, thread_ts, pass) VALUES (?, ?, ?, ?, ?)`, item, room.id, m.TS, thread, room.pass); err != nil {
			return err
		}
		if strangers {
			w.Events = append(w.Events, base.Event{Object: "unfiled", ID: room.user.Int64})
			return nil
		}
		linked := []int64{}
		if room.account.Valid {
			reason := map[string]string{"put": "put", "domain": "source"}[room.reason]
			if err := w.link(id, room.account.Int64, reason, nil); err != nil {
				return err
			}
			linked = append(linked, room.account.Int64)
		} else if account != 0 && person == nil {
			if err := w.link(id, account, "domain", nil); err != nil {
				return err
			}
		}
		if person != nil {
			if err := w.Exec(`UPDATE endpoint SET person_id = ? WHERE id = ? AND person_id IS NULL AND user_id IS NULL`, person.id, from); err != nil {
				return err
			}
			if err := w.link(id, person.id, "participant", nil); err != nil {
				return err
			}
			linked = append(linked, person.id)
			if person.account.Valid && person.account.Int64 != room.account.Int64 {
				if err := w.link(id, person.account.Int64, "account", person.id); err != nil {
					return err
				}
				linked = append(linked, person.account.Int64)
			}
		}
		w.Events = append(w.Events, base.Event{Object: "activity", ID: 0})
		if len(linked) == 0 {
			return nil
		}
		return w.Exec(fmt.Sprintf(`UPDATE record SET last_activity_at = ? WHERE id IN (%s) AND (last_activity_at IS NULL OR last_activity_at < ?)`, base.Ints(linked)), at.Format(base.Stamp), at.Format(base.Stamp))
	})
	return item, err
}

// slackMarkup is Slack's own markup in a message: <@U123>, <#C123|name>, <https://..|label>, <!here>.
var slackMarkup = regexp.MustCompile(`<([^<>]+)>`)

// words are what a message says, as plain text: a person named by their name, a link as its
// label and address.
func (r *slackReader) words(ctx context.Context, text string) (string, error) {
	var failed error
	out := slackMarkup.ReplaceAllStringFunc(text, func(m string) string {
		inner := m[1 : len(m)-1]
		target, label, _ := strings.Cut(inner, "|")
		switch {
		case strings.HasPrefix(target, "@U") || strings.HasPrefix(target, "@W"):
			if label != "" {
				return "@" + label
			}
			u, err := r.people.get(ctx, target[1:])
			if err != nil {
				failed = err
				return m
			}
			return "@" + cmp.Or(u.name, target[1:])
		case strings.HasPrefix(target, "#"):
			return "#" + cmp.Or(label, target[1:])
		case strings.HasPrefix(target, "!"):
			return "@" + cmp.Or(strings.TrimPrefix(label, "@"), strings.TrimPrefix(strings.SplitN(target, "^", 2)[0], "!"))
		case strings.HasPrefix(target, "mailto:"):
			return cmp.Or(label, strings.TrimPrefix(target, "mailto:"))
		case label != "" && label != target:
			return label + " (" + target + ")"
		}
		return target
	})
	return strings.NewReplacer("&lt;", "<", "&gt;", ">", "&amp;", "&").Replace(out), failed
}

// files are what is kept of a message's files: each one's name, size and link in Slack, as
// JSON; the files stay in Slack.
func (r *slackReader) files(m slackMsg) string {
	type one struct {
		Name string `json:"name"`
		Size int64  `json:"size"`
		URL  string `json:"url,omitempty"`
	}
	out := []one{}
	for _, f := range m.Files[:min(len(m.Files), 50)] {
		link := ""
		if u, err := url.Parse(f.Permalink); err == nil && u.Scheme == "https" && (u.Hostname() == "slack.com" || strings.HasSuffix(u.Hostname(), ".slack.com")) {
			link = base.Cut(f.Permalink, 2000)
		}
		out = append(out, one{base.Cut(strings.Join(strings.Fields(cmp.Or(f.Name, f.Title)), " "), 255), max(f.Size, 0), link})
	}
	raw, _ := json.Marshal(out)
	return string(raw)
}

// Setup ----------------------------------------------------------------------------------------

// SlackRoom is a conversation the app is in, as Connections shows it: whether the CRM reads it,
// the account it is tied to and why, who is outside in it, and how its reading stands.
type SlackRoom struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"` // shared, internal, mpim
	Name      string   `json:"name"`
	Private   bool     `json:"is_private"`
	Member    bool     `json:"is_member"`
	Reads     bool     `json:"reads"`
	Account   *int64   `json:"account_id"`
	Named     *string  `json:"account_id.name"`
	Reason    *string  `json:"reason"` // domain, put, off
	Outside   []string `json:"outside"`
	Kept      int      `json:"kept"` // messages kept from it
	ReadAt    *string  `json:"read_at"`
	Filling   bool     `json:"filling"` // a pass is under way
	Error     string   `json:"error"`
	CheckedAt *string  `json:"checked_at"`
}

// SlackReading is what the CRM reads from Slack, for an Admin: the conversations the app is in,
// shared ones first, and the scopes an app made from an older manifest still lacks.
type SlackReading struct {
	Rooms []SlackRoom `json:"rooms"`
	Lacks []string    `json:"lacks"`
	Ready bool        `json:"ready"` // Slack is connected and tested
}

func (e *Engine) SlackReading(ctx context.Context, v *base.Viewer) (*SlackReading, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return nil, err
	}
	out := &SlackReading{Rooms: []SlackRoom{}, Lacks: []string{}}
	ws, err := e.slackReady(ctx)
	if err != nil {
		return nil, err
	}
	if ws != nil {
		out.Ready, out.Lacks = true, ws.lacks()
	}
	return out, base.Each(ctx, e.DB(), `SELECT s.id, s.kind, s.name, s.is_private, s.is_member, `+slackReads+`, s.account_id, r.name, s.reason, s.outside,
		(SELECT count(*) FROM slack_message m WHERE m.channel_id = s.id), s.read_at, s.pass_from <> '', s.error, s.checked_at
		FROM slack_channel s LEFT JOIN record r ON r.id = s.account_id WHERE s.is_member = 1 ORDER BY s.kind <> 'shared', s.kind <> 'mpim', NOT (`+slackReads+`), s.name LIMIT 500`, nil, func(rows *sql.Rows) error {
		var s SlackRoom
		var outside string
		err := rows.Scan(&s.ID, &s.Kind, &s.Name, &s.Private, &s.Member, &s.Reads, &s.Account, &s.Named, &s.Reason, &outside, &s.Kept, &s.ReadAt, &s.Filling, &s.Error, &s.CheckedAt)
		json.Unmarshal([]byte(outside), &s.Outside)
		out.Rooms = append(out.Rooms, s)
		return err
	})
}

// SlackTie is what an Admin says of a conversation: the account it is tied to, never read
// (off), or back to its outside members' domains (auto).
type SlackTie struct {
	Account int64  `json:"account_id"`
	Off     bool   `json:"off"`
	Auto    bool   `json:"auto"`
	Reason  string `json:"reason"` // why, in words: an agent says it, and the audit trail keeps it
}

// TieSlack ties a conversation to an account, says never read it, or gives it back to its
// members' domains. What it kept stays where it is. For an Admin.
func (e *Engine) TieSlack(ctx context.Context, v *base.Viewer, channel string, t SlackTie) (*SlackRoom, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return nil, err
	}
	if t.Account != 0 && e.objectOf(ctx, t.Account) != "account" {
		return nil, base.RefusingOn("account_id", i18n.T("slack.tie_account", "Tie it to an account."))
	}
	if t.Account != 0 {
		if _, err := e.Get(ctx, v, "account", t.Account, []string{"id"}); err != nil {
			return nil, base.RefusingOn("account_id", i18n.T("slack.tie_account", "Tie it to an account."))
		}
	}
	var name string
	if err := e.DB().QueryRowContext(ctx, `SELECT name FROM slack_channel WHERE id = ? AND is_member = 1`, channel).Scan(&name); err != nil {
		return nil, base.CmpErr(base.Ignore(err, sql.ErrNoRows), base.Refusing(404, i18n.T("slack.no_room", "The CRM’s app isn’t in that conversation.")))
	}
	reason, account := any("put"), any(t.Account)
	switch {
	case t.Off:
		reason, account = "off", nil
	case t.Auto:
		reason, account = nil, nil
	case t.Account == 0:
		return nil, base.RefusingOn("account_id", i18n.T("slack.tie_what", "Tie it to an account, never read it, or let its members’ domains decide."))
	}
	if err := e.write(ctx, v, func(w *work) error {
		if err := w.Exec(`UPDATE slack_channel SET account_id = ?, reason = ?, tied_by = ?, checked_at = NULL WHERE id = ?`, account, reason, w.Me(), channel); err != nil {
			return err
		}
		if _, err := w.slackWatchNow(); err != nil {
			return err
		}
		w.Events = append(w.Events, base.Event{Object: "connection", ID: 0})
		return w.Audit("connection", "changed", "slack #"+name, map[string]any{"account_id": account, "reason": reason, "why": base.Cut(strings.TrimSpace(t.Reason), 500)})
	}); err != nil {
		return nil, err
	}
	reading, err := e.SlackReading(ctx, v)
	if err != nil {
		return nil, err
	}
	for _, s := range reading.Rooms {
		if s.ID == channel {
			return &s, nil
		}
	}
	return nil, nil
}

// slacks readies Slack's reading: its jobs, and the watch while Slack is connected.
func (e *Engine) slacks() {
	e.Handle("slack_watch", e.slackWatch)
	e.Handle("slack_read", e.slackRead)
	e.Standing("slack_watch", "slack_read")
}
