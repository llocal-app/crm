package engine

import (
	"cmp"
	"database/sql"
	"fmt"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

type Letter struct {
	Notice, From                   int64
	To, Words, Subject, Body, HTML string
	// Name is whose a gathered letter is, beside the address it leaves from.
	Name string
	// Audience is who what a gathered letter says is kept to, which an answer to it is too.
	Audience string
	// About is the record it tells of, which whoever here it goes to must still see as it leaves, and Flow the flow kept to a place that wrote it.
	About, Flow int64
	Wait        time.Duration
}

func (e *Engine) ByMail(kinds ...string) { e.notices.mailed = append(e.notices.mailed, kinds...) }

func (e *Engine) Wording(kind string, word func(*Work, *Letter) error) {
	e.notices.wording[kind] = word
}

func (w *Work) MailNotice(id, user int64, kind string, record any) error {
	var email string
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT email FROM _user WHERE id = ? AND gone_at IS NULL`, user).Scan(&email); err != nil {
		return Ignore(err, sql.ErrNoRows)
	}
	choices, err := w.e.NoticeChoices(w.Ctx, w.Tx, user)
	if err != nil || !w.e.byMail(choices, kind) || !EmailForm.MatchString(email) {
		return err
	}
	if record != nil {
		if may, err := w.reads(user, Num(record)); err != nil || !may {
			return err
		}
	}
	wait, err := w.waits(user, kind, choices[kind])
	if err != nil {
		return err
	} else if w.e.notices.gathering != nil {
		return w.gather(id, user, email, kind, record, wait)
	}
	l := &Letter{Notice: id, From: user, To: email, Words: w.e.NoticeWords(kind).String(), Wait: wait}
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
