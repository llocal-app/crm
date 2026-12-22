package engine

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	base "github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

var bookingWords = map[string]i18n.Msg{
	"moved":     i18n.T("notice.moved", "A meeting with you was moved"),
	"cancelled": i18n.T("notice.cancelled", "A meeting with you was cancelled"),
}

func (e *Engine) noticeMail() {
	e.Notices(map[string]i18n.Msg{
		"task_due":    i18n.T("notice.task_due", "A task is due"),
		"sla_warning": i18n.T("notice.sla_warning", "A promise runs out soon"),
		"sla_breach":  i18n.T("notice.sla_breach", "A promise was broken"),
		"mail_asked":  i18n.T("notice.mail_asked", "Someone asks for the CRM's mail to be set up"),
		"booking":     i18n.T("notice.booking", "A meeting was booked with you"),
	})
	e.Untold("booking")
	e.Noticed(func(w *base.Work, id, user int64, kind string, record any) error {
		return e.with(w).mailNotice(id, user, kind, record)
	})
}

// mailNotice puts a notice in the outbox for a colleague who chose mail (or both) for its kind.
func (w *work) mailNotice(id, user int64, kind string, record any) error {
	var email, choice string
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT u.email, coalesce((SELECT s.notify->>? FROM user_setting s WHERE s.user_id = u.id), '') FROM _user u WHERE u.id = ? AND u.gone_at IS NULL`,
		kind, user).Scan(&email, &choice); err != nil || choice != "mail" && choice != "both" && !(kind == "mail_asked" && choice == "") || !base.EmailForm.MatchString(email) {
		return base.Ignore(err, sql.ErrNoRows)
	}
	words := w.e.NoticeWords(kind).String()
	if kind == "booking" {
		var about string
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT body FROM notification WHERE id = ?`, id).Scan(&about); err != nil {
			return err
		}
		var said struct {
			Did string `json:"did"`
		}
		json.Unmarshal([]byte(about), &said)
		if m, ok := bookingWords[said.Did]; ok {
			words = m.String()
		}
	}
	subject, body := words, words+"."
	if record != nil {
		var name, object string
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT r.name, o.name FROM record r JOIN _object o ON o.id = r.object_id WHERE r.id = ?`, record).Scan(&name, &object); err != nil {
			return base.Ignore(err, sql.ErrNoRows)
		}
		subject += ": " + name
		body = fmt.Sprintf("%s: %s\n\nOpen it: %s/o/%s/%v", words, name, strings.TrimSuffix(w.e.URL, "/"), object, record)
	}
	if kind == "mail_asked" {
		var who string
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT name FROM _user WHERE id = ?`, w.Me()).Scan(&who); err != nil {
			return err
		}
		var about string
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT body FROM notification WHERE id = ?`, id).Scan(&about); err != nil {
			return err
		}
		body = fmt.Sprintf("%s asks for the CRM to be joined to your company's mail, so they can write from it.\n\nSet it up: %s/setup/connections", who, strings.TrimSuffix(w.e.URL, "/"))
		if about == "chat" {
			subject = "Someone asks about Slack, Teams or Zoom"
			body = fmt.Sprintf("%s asks for the CRM to be joined to the company's Slack, Teams or Zoom, or to hear what it posts there.\n\nSet it up: %s/setup/connections", who, strings.TrimSuffix(w.e.URL, "/"))
		}
	}
	return w.Exec(`INSERT INTO outbox (purpose, user_id, to_addresses, subject, body, notification_id, created_at, send_at) VALUES ('notice', ?, json_array(?), ?, ?, ?, ?, ?6)`,
		user, email, cut(subject, 255), body, id, w.Now)
}
