package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

type Reply struct {
	Record int64
	Text   Prose
	At     time.Time
	// Audience is who what it answers is kept to, which the answer is too.
	Audience string
}

func (e *Engine) Answers(take func(*Work, Reply) (item int64, err error)) {
	e.takeAnswer = take
	e.Handle("answers", e.readAnswers)
	e.JobWords(map[string]string{"answers": "Reading answers to mail"})
	e.Joined(func(w *Work, b *Box) error {
		if b.Kind == "personal" || !b.vouches() {
			return nil
		}
		return e.Queue(w.Ctx, w.Tx, "answers", fmt.Sprint(b.ID), e.Now())
	})
	e.Start(func(ctx context.Context) error {
		_, err := e.db.ExecContext(ctx, `INSERT INTO job (kind, about, run_at) SELECT 'answers', m.id, ? FROM mailbox m JOIN connection n ON n.id = m.connection_id
			WHERE m.kind <> 'personal' AND m.is_active = 1 AND n.state = 'connected' AND NOT EXISTS (SELECT 1 FROM integration WHERE id = n.integration_id AND kind = 'imap' AND n.granted NOT LIKE '%vouched%') ON CONFLICT (kind, about) DO NOTHING`, e.Stamp())
		return err
	})
}

func (e *Engine) readAnswers(ctx context.Context, j *Job) error {
	b, box, err := e.JobBox(ctx, j, "")
	if err != nil || b == nil {
		return err
	}
	if !b.vouches() {
		j.Done = true
		return nil
	}
	_, err = e.ReadNew(ctx, j, b, box, time.Now().Add(Slice), func(m Message) error { return e.answered(ctx, b, m) })
	return err
}

func (e *Engine) answered(ctx context.Context, b *Box, m Message) error {
	if !m.Vouched || m.Automatic() || m.Header("X-Loop") == b.Address {
		return nil
	}
	record, user, audience, err := e.threadOf(ctx, m)
	if err != nil || record == 0 {
		return err
	}
	who, err := e.People(ctx, user)
	if err != nil {
		return err
	}
	as := *who
	as.Through = "mail"
	may, err := e.addsFiles(ctx, e.db, &as, record)
	if err != nil {
		return err
	}
	var kept []string
	if !may {
		for _, f := range m.Files {
			kept = append(kept, i18n.T("mail.files_not_theirs", "{name} was not kept: whoever sent it can't add files here.", "name", f.Name).String())
		}
		m.Files = nil
	}
	files, dropped, err := e.Arriving(ctx, m.Files)
	defer e.Unstage(files)
	if err != nil {
		return err
	}
	said := slices.Concat([]string{Written(m.Text)}, kept, dropped)
	if said[0] == "" {
		if len(files) == 0 {
			return nil
		}
		for _, f := range files {
			said = append(said, f.Name)
		}
	}
	Filing.Lock()
	defer Filing.Unlock()
	if err := e.KeepArrived(files); err != nil {
		return err
	}
	err = e.Write(ctx, &as, func(w *Work) error {
		ref := MailRef(m.ID)
		var seen bool
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT EXISTS (SELECT 1 FROM item WHERE ref_key = ? AND ref = ?)`, RefKey(ref), ref).Scan(&seen); err != nil || seen {
			return err
		}
		item, err := e.takeAnswer(w, Reply{record, Prose(strings.ToValidUTF8(Cut(strings.TrimSpace(strings.Join(said, "\n\n")), noteMost), "")), m.Date, audience})
		if err != nil {
			return err
		}
		for _, f := range files {
			f.Record = record
			if err := w.File(f.FileInfo, item); err != nil {
				return err
			}
		}
		return w.Exec(`UPDATE item SET ref = ?, ref_key = ? WHERE id = ?`, ref, RefKey(ref), item)
	})
	if TurnedDown(err) {
		return nil
	}
	return err
}

func (e *Engine) threadOf(ctx context.Context, m Message) (record, user int64, audience string, err error) {
	var ids []string
	for _, id := range append(m.References, m.InReplyTo) {
		ids = append(ids, messageOf(id))
	}
	named, _ := json.Marshal(ids)
	err = e.db.QueryRowContext(ctx, `SELECT x.record_id, u.id, coalesce(x.audience, '') FROM _user u CROSS JOIN json_each(?2) j CROSS JOIN external_ref x ON x.ref = 'mail:' || u.id || ':' || j.value
		WHERE lower(u.email) = ?1 AND u.gone_at IS NULL AND NOT EXISTS (SELECT 1 FROM external_ref WHERE ref = 'mail:' || u.id || ':' || ?3) ORDER BY j.key DESC LIMIT 1`,
		m.sender(), string(named), messageOf(m.ID)).Scan(&record, &user, &audience)
	return record, user, audience, Ignore(err, sql.ErrNoRows)
}

func (e *Engine) threads(o *Outgoing) bool {
	return e.takeAnswer != nil && o.record.Valid && o.reader.Valid
}

func threadRef(user int64, message string) string { return fmt.Sprintf("mail:%d:%s", user, message) }

func (e *Engine) thread(ctx context.Context, o *Outgoing) error {
	if !e.threads(o) {
		return nil
	}
	m, all := &o.Mail, threadRef(o.reader.Int64, "")
	if m.Headers["Auto-Submitted"] = "auto-generated"; m.From != "" {
		m.Headers["X-Loop"] = m.From
	}
	if err := e.before(ctx, m, `SELECT substr(ref, ?) FROM external_ref WHERE record_id = ? AND ref LIKE ? || '%' ORDER BY seen_at DESC, ref DESC LIMIT 10`,
		len(all)+1, o.record, all); err != nil || len(m.References) == 0 {
		return err
	}
	m.InReplyTo = m.References[len(m.References)-1]
	return nil
}

func (e *Engine) threaded(ctx context.Context, o *Outgoing, message string) error {
	if !e.threads(o) {
		return nil
	}
	_, err := e.db.ExecContext(ctx, `INSERT INTO external_ref (ref, record_id, seen_at, audience) VALUES (?, ?, ?, coalesce(nullif(?, ''), (SELECT c.audience FROM outbox b JOIN notification n ON n.id = b.notification_id
		JOIN item i ON i.id = CAST(substr(n.once, 6) AS INTEGER) AND n.once LIKE 'item:%' JOIN conversation c ON c.id = i.conversation_id WHERE b.id = ?))) ON CONFLICT DO NOTHING`, threadRef(o.reader.Int64, messageOf(message)), o.record, e.Stamp(), o.audience, o.ID)
	return err
}

func (e *Engine) trimMail(ctx context.Context, until time.Time) (bool, error) {
	done, err := e.Sliced(ctx, until, `DELETE FROM outbox WHERE id IN (SELECT id FROM outbox WHERE state = 'sent' AND sent_at < ? LIMIT 500)`, e.Now().AddDate(0, 0, -30).UTC().Format(Stamp))
	if err != nil || !done {
		return done, err
	}
	return e.Sliced(ctx, until, `DELETE FROM external_ref WHERE ref IN (SELECT ref FROM external_ref WHERE ref >= 'mail:' AND ref < 'mail;' AND seen_at < ? LIMIT 500)`, e.Now().AddDate(0, 0, -180).UTC().Format(Stamp))
}

var (
	attribution = regexp.MustCompile(`(?:[^\n>][^\n]*(?:\d{4}|@)[^\n]*\n)?[^\n>][^\n]*:[ \t]*\n\s*(>)`)
	earlier     = regexp.MustCompile(`(?m)^(?:(?:-----[^\n]+-----|_{20,}|--)[ \t]*$|[^\n:]{2,20}: [^\n]*@[^\n]*\n[^\n:]{2,20}: [^\n]+\n[^\n:]{2,20}: )`)
)

func Written(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if at := earlier.FindStringIndex(text); at != nil {
		text = text[:at[0]]
	}
	if at := attribution.FindStringSubmatchIndex(text); at != nil {
		text = text[:at[0]] + text[at[2]:]
	}
	lines := slices.DeleteFunc(strings.Split(text, "\n"), func(line string) bool { return strings.HasPrefix(strings.TrimSpace(line), ">") })
	return strings.TrimSpace(strings.Join(lines, "\n"))
}
