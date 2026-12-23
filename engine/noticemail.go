package engine

import (
	"encoding/json"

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
		"wrote":       i18n.T("notice.wrote", "A lead or contact wrote to you"),
		"stranger":    i18n.T("notice.stranger", "Someone new wrote to your business address"),
	})
	e.Untold("booking")
	e.ByMail("mail_asked")
	e.Wording("booking", bookingLetter)
	e.Wording("mail_asked", e.askLetter)
}

func bookingLetter(w *base.Work, l *base.Letter) error {
	about, err := aboutNotice(w, l.Notice)
	var said struct {
		Did string `json:"did"`
	}
	json.Unmarshal([]byte(about), &said)
	if m, ok := bookingWords[said.Did]; ok {
		l.Words = m.String()
	}
	return err
}

func (e *Engine) askLetter(w *base.Work, l *base.Letter) error {
	var who string
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT name FROM _user WHERE id = ?`, w.Me()).Scan(&who); err != nil {
		return err
	}
	about, err := aboutNotice(w, l.Notice)
	asks := who + " asks for the CRM to be joined to your company's mail, so they can write from it."
	if about == "chat" {
		l.Subject, asks = "Someone asks about Slack, Teams or Zoom", who+" asks for the CRM to be joined to the company's Slack, Teams or Zoom, or to hear what it posts there."
	}
	l.Body = asks + "\n\nSet it up: " + e.Address("/setup/connections")
	return err
}

func aboutNotice(w *base.Work, id int64) (about string, err error) {
	err = w.Tx.QueryRowContext(w.Ctx, `SELECT body FROM notification WHERE id = ?`, id).Scan(&about)
	return about, err
}
