package engine

import (
	"cmp"
	"database/sql"
	"fmt"
	"slices"

	"github.com/llocal-app/crm/base/i18n"
)

type Letter struct {
	Notice, From             int64
	To, Words, Subject, Body string
}

func (e *Engine) ByMail(kinds ...string) { e.notices.mailed = append(e.notices.mailed, kinds...) }

func (e *Engine) Wording(kind string, word func(*Work, *Letter) error) {
	e.notices.wording[kind] = word
}

func (w *Work) MailNotice(id, user int64, kind string, record any) error {
	var email, choice string
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT u.email, coalesce((SELECT s.notify->>? FROM user_setting s WHERE s.user_id = u.id), '') FROM _user u WHERE u.id = ? AND u.gone_at IS NULL`,
		kind, user).Scan(&email, &choice); err != nil {
		return Ignore(err, sql.ErrNoRows)
	}
	wanted := choice == "mail" || choice == "both" || choice == "" && slices.Contains(w.e.notices.mailed, kind)
	if !wanted || !EmailForm.MatchString(email) {
		return nil
	}
	if record != nil {
		if may, err := w.reads(user, Num(record)); err != nil || !may {
			return err
		}
	}
	l := &Letter{Notice: id, From: user, To: email, Words: w.e.NoticeWords(kind).String()}
	if word := w.e.notices.wording[kind]; word != nil {
		if err := word(w, l); err != nil {
			return err
		}
	}
	subject, body := l.Words, l.Words+"."
	if record != nil {
		var name, object string
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT r.name, o.name FROM record r JOIN _object o ON o.id = r.object_id WHERE r.id = ?`, record).Scan(&name, &object); err != nil {
			return Ignore(err, sql.ErrNoRows)
		}
		subject += ": " + name
		body = i18n.T("notice.letter", "{about}\n\nOpen it: {address}", "about", subject, "address", w.e.Address(fmt.Sprint("/o/", object, "/", record))).String()
	}
	l.Subject, l.Body = Cut(cmp.Or(l.Subject, subject), 255), cmp.Or(l.Body, body)
	return w.e.Post(w.Ctx, w.Tx, "notice", *l)
}
