package engine

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

// Gathering has what someone is told of one record within a while leave as one letter. It is written as it leaves, for
// what they may still see and still want. A kind AtOnce takes along whatever waited. Write gives nil for nothing left to say.
// Shown is one of a made-up record, for whoever asks for a test.
type Gathering struct {
	Wait   time.Duration
	AtOnce []string
	Write  func(ctx context.Context, v *Viewer, notices []Notice, answers bool) (*Letter, error)
	Shown  func(ctx context.Context, v *Viewer) (*Letter, error)
}

func (e *Engine) Gathers(g Gathering) { e.notices.gathering = &g }

func (w *Work) gather(id, user int64, email, kind string, record any, wait time.Duration) error {
	if box, host, err := w.e.goesBy(w.Ctx, w.Tx, "notice", user); err != nil || box == 0 && !host {
		return err
	}
	g := w.e.notices.gathering
	once := slices.Contains(g.AtOnce, kind)
	if !once {
		wait = max(wait, g.Wait)
	}
	at := w.e.Now().Add(wait)
	if once {
		w.soon = true
		if err := w.Exec(`UPDATE job SET run_at = min(run_at, ?) WHERE kind = 'send_mail'`, at.Add(aMoment).UTC().Format(Stamp)); err != nil {
			return err
		}
	}
	res, err := w.Tx.ExecContext(w.Ctx, `UPDATE outbox SET send_at = min(send_at, ?) WHERE state = 'waiting' AND body = '' AND user_id = ? AND notification_id IN (SELECT id FROM notification WHERE user_id = ?2 AND record_id = ?)`,
		at.UTC().Format(Stamp), user, record)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return nil
	}
	return w.Exec(`INSERT INTO outbox (purpose, user_id, to_addresses, subject, body, notification_id, created_at, send_at) VALUES ('notice', ?, json_array(?), '', '', ?, ?, ?)`, user, email, id, w.Now, at.UTC().Format(Stamp))
}

// written fills in a letter that says what was gathered. It is false when there is nothing left of it to say.
func (e *Engine) written(ctx context.Context, o *Outgoing, answers bool) (bool, error) {
	if o.Mail.Text != "" || !o.notice.Valid || e.notices.gathering == nil {
		return true, nil
	}
	v, err := e.People(ctx, o.reader.Int64)
	if err != nil {
		return false, err
	}
	query, args := e.BellSQL(v, e.BellLines(e.Catalog(), v), fmt.Sprintf(`(SELECT * FROM notification WHERE user_id = %d AND mailed_at IS NULL AND carried_at IS NULL AND id >= %d AND (id = %[2]d OR record_id = (SELECT record_id FROM notification WHERE id = %[2]d)))`, o.reader.Int64, o.notice.Int64), " ORDER BY n.id")
	notices, err := e.noticesOf(ctx, v, query, args)
	if err != nil {
		return false, err
	}
	choices, err := e.NoticeChoices(ctx, e.db, o.reader.Int64)
	if err != nil {
		return false, err
	}
	notices = slices.DeleteFunc(notices, func(n Notice) bool { return !e.byMail(choices, n.Kind) })
	if len(notices) == 0 {
		return false, nil
	}
	l, err := e.notices.gathering.Write(ctx, v, notices, answers)
	if err != nil || l == nil {
		return false, err
	}
	o.Mail.Subject, o.Mail.Text, o.Mail.HTML, o.Mail.Name, o.audience = Cut(l.Subject, 255), l.Body, l.HTML, l.Name, l.Audience
	for _, n := range notices {
		o.told = append(o.told, n.ID)
	}
	return true, nil
}

// MailState is how letters leave here, and what came of them.
type MailState struct {
	By      string       `json:"by"` // mailbox, practice (a stand-in, which mails nobody), host, or nothing at all
	Address string       `json:"address,omitempty"`
	Answers bool         `json:"answers"`
	Waiting int          `json:"waiting"`
	Sent    int          `json:"sent"` // in the last day
	Failed  []FailedMail `json:"failed"`
	Kept    []KeptMail   `json:"kept,omitempty"` // what the stand-in has, newest first
	// Outside are whom outside an Admin allows, where letters are kept to that.
	Outside []OutsideAddress `json:"outside,omitempty"`
}

type KeptMail struct {
	To      string    `json:"to"`
	Subject string    `json:"subject"`
	Text    string    `json:"text"`
	HTML    string    `json:"html,omitempty"`
	At      time.Time `json:"at"`
}

type FailedMail struct {
	ID      int64  `json:"id"`
	To      string `json:"to"`
	Subject string `json:"subject"`
	Error   string `json:"error"`
	At      string `json:"created_at"`
}

func (e *Engine) MailState(ctx context.Context, v *Viewer) (*MailState, error) {
	if err := OnlyAdmin(v); err != nil {
		return nil, err
	}
	m := &MailState{Failed: []FailedMail{}}
	box, host, err := e.goesBy(ctx, e.db, "notice", 0)
	if err != nil {
		return nil, err
	}
	if m.Outside, err = e.outsideAddresses(ctx); err != nil {
		return nil, err
	}
	if box != 0 {
		b, err := e.BoxOf(ctx, box, "")
		if err != nil {
			return nil, err
		}
		m.Address, m.By, m.Answers = b.Address, "mailbox", e.takeAnswer != nil && b.vouches()
		if b.System == "standin" {
			m.By = "practice"
		}
		if m.By == "practice" {
			for _, sent := range slices.Backward(e.StandIn.Sent(m.Address)) {
				m.Kept = append(m.Kept, KeptMail{strings.Join(sent.To, ", "), sent.Subject, sent.Text, sent.HTML, sent.Date})
			}
		}
	} else if host {
		m.By = "host"
	}
	if err := e.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM outbox WHERE state = 'waiting'), (SELECT count(*) FROM outbox WHERE state = 'sent' AND sent_at > ?)`, e.Now().Add(-24*time.Hour).UTC().Format(Stamp)).Scan(&m.Waiting, &m.Sent); err != nil {
		return nil, err
	}
	if m.By == "practice" {
		m.Sent = 0
	}
	return m, Each(ctx, e.db, `SELECT id, (SELECT group_concat(value, ', ') FROM json_each(to_addresses)), subject, error, created_at FROM outbox WHERE state = 'failed' AND item_id IS NULL ORDER BY id DESC LIMIT 50`, nil, func(rows *sql.Rows) error {
		var f FailedMail
		err := rows.Scan(&f.ID, &f.To, &f.Subject, &f.Error, &f.At)
		m.Failed = append(m.Failed, f)
		return err
	})
}

// TestMail sends whoever asks a letter now, and says why it could not.
func (e *Engine) TestMail(ctx context.Context, v *Viewer) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	body := i18n.T("mail.test_body", "This is the test you asked {app} for. Letters arrive as this one did.")
	o := &Outgoing{Purpose: "notice", Mail: Message{To: []string{v.Email}, Headers: map[string]string{}, Subject: i18n.T("mail.test", "{app} can send mail").String(), Text: body.String()}, files: "[]"}
	if g := e.notices.gathering; g != nil && g.Shown != nil {
		l, err := g.Shown(ctx, v)
		if err != nil {
			return err
		}
		o.Mail.Subject, o.Mail.Text, o.Mail.HTML = l.Subject, l.Body, l.HTML
	}
	road, box, err := e.sender(ctx, o)
	if err != nil {
		return err
	} else if road == nil {
		return Refusing(409, i18n.T("mail.no_road", "{app} has no way to send mail yet: connect a mailbox first."))
	}
	if err = e.dress(ctx, o, box); err == nil {
		_, err = road.Send(ctx, o.Mail)
	}
	if err == nil && (box == nil || box.System != "standin") {
		_, err = e.db.ExecContext(ctx, `INSERT INTO outbox (purpose, user_id, to_addresses, subject, body, state, send_at, sent_at, created_at) VALUES ('notice', ?, json_array(?), ?, ?, 'sent', ?5, ?5, ?5)`, v.ID, v.Email, o.Mail.Subject, o.Mail.Text, e.Stamp())
	}
	if err != nil && !TurnedDown(err) {
		err = Refusing(502, i18n.T("mail.test_failed", "It could not be sent: {why}", "why", err.Error()))
	}
	return err
}

// CanMail is whether a notice can leave at all, and to an address outside where that is asked.
func (e *Engine) CanMail(ctx context.Context, outside bool) (bool, error) {
	may, err := e.Mails(ctx, "notice")
	return may.Outside || may.People && !outside, err
}

// Mailing is whom letters of a purpose can reach as things stand: people here, and anyone outside.
type Mailing struct {
	People  bool `json:"people"`
	Outside bool `json:"outside"`
}

func (e *Engine) Mails(ctx context.Context, purpose string) (Mailing, error) {
	box, host, err := e.goesBy(ctx, e.db, purpose, 0)
	return Mailing{box != 0 || host, box != 0}, err
}

func (e *Engine) RetryMail(ctx context.Context, v *Viewer, id int64) error {
	if err := OnlyAdmin(v); err != nil {
		return err
	}
	_, err := e.db.ExecContext(ctx, `UPDATE outbox SET state = 'waiting', tries = 0, error = '', send_at = ? WHERE state = 'failed' AND item_id IS NULL AND ? IN (0, id)`, e.Stamp(), id)
	return err
}

// goesBy is how a letter of a purpose leaves: from which mailbox, or by the host, or neither.
func (e *Engine) goesBy(ctx context.Context, q Queryer, purpose string, user int64) (box int64, host bool, err error) {
	roads := e.roads[purpose]
	if roads == nil {
		roads = []Road{BySharedBox}
	}
	for _, road := range roads {
		if road == ByHost {
			return 0, e.Host != nil, nil
		}
		err := q.QueryRowContext(ctx, `SELECT m.id FROM mailbox m JOIN connection n ON n.id = m.connection_id WHERE m.is_active = 1 AND n.state = 'connected'
			AND CASE ?1 WHEN 'own' THEN m.kind = 'personal' AND m.user_id = ?2 WHEN 'notices' THEN m.id = (SELECT notice_mailbox_id FROM company) ELSE m.kind = 'support' END ORDER BY m.id LIMIT 1`,
			string(road), user).Scan(&box)
		if Ignore(err, sql.ErrNoRows) != nil || box != 0 {
			return box, false, err
		}
	}
	return 0, false, nil
}

func (e *Engine) ours(ctx context.Context, to []string) (bool, error) {
	for _, address := range to {
		if person, err := whose(ctx, e.db, address); err != nil || person == 0 {
			return false, err
		}
	}
	return true, nil
}

// NoticeChoices are how someone wants each kind of notice: bell, mail, both or off. One not there is as the app has it.
func (e *Engine) NoticeChoices(ctx context.Context, q Queryer, user int64) (map[string]string, error) {
	kept := "{}"
	if err := q.QueryRowContext(ctx, `SELECT notify FROM user_setting WHERE user_id = ?`, user).Scan(&kept); Ignore(err, sql.ErrNoRows) != nil {
		return nil, err
	}
	out := map[string]string{}
	return out, decode(cmp.Or(kept, "{}"), &out)
}

func (e *Engine) byMail(choices map[string]string, kind string) bool {
	how := choices[kind]
	return how == "mail" || how == "both" || how == "" && slices.Contains(e.notices.mailed, kind)
}
