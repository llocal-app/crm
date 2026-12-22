package app

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

// sending is when a report is sent and to whom: every day, every week on a weekday, or every
// month on its first day, at an hour of the company's day.
type sending struct {
	Every      string  `json:"every"`   // day, week or month
	Hour       int     `json:"hour"`    // 0 to 23
	Weekday    int     `json:"weekday"` // 0 is Sunday; a week's
	Recipients []int64 `json:"recipients"`
	Next       string  `json:"next_at,omitempty"`
	// Mail says a mailbox is connected, so it goes by mail as well as to the bell.
	Mail bool `json:"mail"`
}

func (s sending) cron() string {
	switch s.Every {
	case "week":
		return fmt.Sprintf("0 %d * * %d", s.Hour, s.Weekday)
	case "month":
		return fmt.Sprintf("0 %d 1 * *", s.Hour)
	}
	return fmt.Sprintf("0 %d * * *", s.Hour)
}

// due is the next time a schedule of these three shapes falls after a moment, in a zone.
func due(cron string, after time.Time, zone *time.Location) time.Time {
	part := strings.Fields(cron)
	hour, _ := strconv.Atoi(part[1])
	y, m, d := after.In(zone).Date()
	for i := 0; ; i++ {
		at := time.Date(y, m, d+i, hour, 0, 0, 0, zone)
		if at.After(after) && (part[2] == "*" || strconv.Itoa(at.Day()) == part[2]) && (part[4] == "*" || strconv.Itoa(int(at.Weekday())) == part[4]) {
			return at
		}
	}
}

func (a *App) zone() *time.Location {
	zone, err := time.LoadLocation(a.E.Catalog().Company.Zone)
	if err != nil {
		return time.UTC
	}
	return zone
}

type Mail struct {
	On   func(context.Context) (bool, error)
	Send func(context.Context, *sql.Tx, Letter) error
}

type Letter struct {
	From              int64
	To, Subject, Body string
	Notice            int64
}

// opens answers whether a person may open a report: it is theirs or in a shared folder, and of
// an object they may read. A report is sent to nobody else.
func (a *App) opens(ctx context.Context, user, report int64) (bool, error) {
	who, err := a.E.People(ctx, user)
	if errors.Is(err, sql.ErrNoRows) || err == nil && who == nil {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	rep, err := a.kept(ctx, who, report)
	if refusal := (*engine.Error)(nil); errors.As(err, &refusal) {
		return false, nil
	}
	return err == nil && a.reads(who)(rep.Object), err
}

// schedule is the person's own schedule for a report, or nothing; and who it may go to.
func (a *App) schedule(v *engine.Viewer, r *http.Request) (any, error) {
	if _, err := a.kept(r.Context(), v, ID(r)); err != nil {
		return nil, err
	}
	may := []int64{}
	rows, err := a.DB.QueryContext(r.Context(), `SELECT id FROM _user WHERE gone_at IS NULL ORDER BY id`)
	if err != nil {
		return nil, err
	}
	var everyone []int64
	for rows.Next() {
		var u int64
		if err := rows.Scan(&u); err != nil {
			rows.Close()
			return nil, err
		}
		everyone = append(everyone, u)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for _, u := range everyone {
		ok, err := a.opens(r.Context(), u, ID(r))
		if err != nil {
			return nil, err
		}
		if ok {
			may = append(may, u)
		}
	}
	out := map[string]any{"schedule": nil, "may": may}
	var cron, recipients string
	var sid int64
	err = a.DB.QueryRowContext(r.Context(), `SELECT id, cron, recipients FROM report_schedule WHERE report_id = ? AND user_id = ?`, ID(r), v.ID).Scan(&sid, &cron, &recipients)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	part := strings.Fields(cron)
	s := sending{Every: "day"}
	s.Hour, _ = strconv.Atoi(part[1])
	if part[4] != "*" {
		s.Every = "week"
		s.Weekday, _ = strconv.Atoi(part[4])
	} else if part[2] != "*" {
		s.Every = "month"
	}
	if err := json.Unmarshal([]byte(recipients), &s.Recipients); err != nil {
		return nil, err
	}
	a.DB.QueryRowContext(r.Context(), `SELECT run_at FROM job WHERE kind = 'report_send' AND about = ?`, strconv.FormatInt(sid, 10)).Scan(&s.Next)
	if a.Mail.On != nil {
		if s.Mail, err = a.Mail.On(r.Context()); err != nil {
			return nil, err
		}
	}
	out["schedule"] = s
	return out, nil
}

// setSchedule sets when the person has a report sent and to whom, or with no body's "every"
// stops it. A report that is its maker's alone goes only to its maker.
func (a *App) setSchedule(v *engine.Viewer, r *http.Request) (any, error) {
	var in sending
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	ctx := r.Context()
	rep, err := a.kept(ctx, v, ID(r))
	if err != nil {
		return nil, err
	}
	if in.Every == "" {
		return nil, a.E.Atomic(ctx, v, func(ctx context.Context, tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, `DELETE FROM job WHERE kind = 'report_send' AND about IN (SELECT CAST(id AS TEXT) FROM report_schedule WHERE report_id = ? AND user_id = ?)`, rep.ID, v.ID); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `DELETE FROM report_schedule WHERE report_id = ? AND user_id = ?`, rep.ID, v.ID)
			return err
		})
	}
	switch {
	case !slices.Contains([]string{"day", "week", "month"}, in.Every) || in.Hour < 0 || in.Hour > 23 || in.Weekday < 0 || in.Weekday > 6:
		return nil, engine.Refusing(400, i18n.T("schedule.when", "A report is sent every day, week or month, at an hour from 0 to 23, a week's on a weekday from 0 (Sunday) to 6."))
	case len(in.Recipients) == 0 || len(in.Recipients) > 50:
		return nil, engine.Refusing(400, i18n.T("schedule.many", "Send it to between 1 and 50 people."))
	case rep.Folder == "" && !slices.Equal(in.Recipients, []int64{v.ID}):
		return nil, engine.Refusing(400, i18n.T("schedule.own", "This report is yours alone, so only you could open it. Save it to a shared folder to send it to others."))
	}
	for _, u := range in.Recipients {
		ok, err := a.opens(ctx, u, rep.ID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, engine.Refusing(400, i18n.T("schedule.closed", "{person} can't open this report, so it isn't sent to them.", "person", a.nameOf(ctx, u)))
		}
	}
	recipients, _ := json.Marshal(in.Recipients)
	err = a.E.Atomic(ctx, v, func(ctx context.Context, tx *sql.Tx) error {
		for _, u := range in.Recipients {
			var here bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM _user WHERE id = ? AND gone_at IS NULL)`, u).Scan(&here); err != nil || !here {
				return cmp.Or[error](err, engine.Refusing(400, i18n.T("schedule.gone", "One of those people is not here any more.")))
			}
		}
		var sid int64
		err := tx.QueryRowContext(ctx, `SELECT id FROM report_schedule WHERE report_id = ? AND user_id = ?`, rep.ID, v.ID).Scan(&sid)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			res, err := tx.ExecContext(ctx, `INSERT INTO report_schedule (report_id, user_id, cron, recipients, created_at) VALUES (?, ?, ?, ?, ?)`, rep.ID, v.ID, in.cron(), string(recipients), a.E.Stamp())
			if err != nil {
				return err
			}
			sid, _ = res.LastInsertId()
		case err != nil:
			return err
		default:
			if _, err := tx.ExecContext(ctx, `UPDATE report_schedule SET cron = ?, recipients = ? WHERE id = ?`, in.cron(), string(recipients), sid); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM job WHERE kind = 'report_send' AND about = ?`, strconv.FormatInt(sid, 10)); err != nil {
			return err
		}
		return a.E.Queue(ctx, tx, "report_send", strconv.FormatInt(sid, 10), due(in.cron(), a.E.Now(), a.zone()))
	})
	if err != nil {
		return nil, err
	}
	return a.schedule(v, r)
}

// sendReport is a schedule come due: each person it goes to is told in their bell, with the
// report to open, and a mail to them waits in the outbox for a mailbox to send it. What the
// mail says of the figures is what that person may see; each is told of one sending once.
func (a *App) sendReport(ctx context.Context, j *engine.Job) error {
	sid, _ := strconv.ParseInt(j.About, 10, 64)
	var report, asker int64
	var cron, recipients, name, definition string
	err := a.DB.QueryRowContext(ctx, `SELECT s.report_id, s.user_id, s.cron, s.recipients, r.name, r.definition FROM report_schedule s JOIN report r ON r.id = s.report_id WHERE s.id = ?`, sid).
		Scan(&report, &asker, &cron, &recipients, &name, &definition)
	if errors.Is(err, sql.ErrNoRows) {
		j.Done = true
		return nil
	}
	if err != nil {
		return err
	}
	var to []int64
	var def engine.Report
	if err := cmp.Or(json.Unmarshal([]byte(recipients), &to), json.Unmarshal([]byte(definition), &def)); err != nil {
		j.Stop = true
		return err
	}
	now := a.E.Now()
	once := fmt.Sprintf("report:%d:%s", sid, now.In(a.zone()).Format("2006-01-02T15"))
	for _, user := range to {
		// Someone who can no longer open it (moved out of the role that reads it, or the report
		// made private since) is sent nothing of it.
		if ok, err := a.opens(ctx, user, report); err != nil || !ok {
			if err != nil {
				return err
			}
			continue
		}
		who, err := a.E.People(ctx, user)
		if err != nil {
			return err
		}
		body := name + "\n"
		if answer, err := a.E.Report(ctx, who, def); err == nil && len(answer.Hidden) == 0 {
			body += fmt.Sprintf("\n%d %s", answer.Count, answer.Noun[map[bool]int{true: 0, false: 1}[answer.Count == 1]])
			for i, m := range answer.Values {
				if len(answer.Apart) == 0 {
					body += fmt.Sprintf("\n%s: %s", m.Label, a.figure(m.Kind, answer.Totals.Values[i]))
				}
				// Open, won and lost each alone: one figure over all three would be none of them.
				for _, part := range answer.Apart {
					body += fmt.Sprintf("\n%s, %s: %s", m.Label, map[string]string{"open": "open", "won": "won", "lost": "lost"}[part.Tone], a.figure(m.Kind, part.Values[i]))
				}
			}
			body += "\n"
		}
		body += fmt.Sprintf("\nOpen it: /reports/%d\n", report)
		err = a.E.Atomic(ctx, nil, func(ctx context.Context, tx *sql.Tx) error {
			res, err := tx.ExecContext(ctx, `INSERT INTO notification (user_id, kind, report_id, actor_id, body, once, created_at) VALUES (?, 'report', ?, ?, '', ?, ?)
				ON CONFLICT (user_id, once) WHERE once IS NOT NULL DO NOTHING`, user, report, map[bool]any{true: nil, false: asker}[asker == user], once, now.UTC().Format(engine.Stamp))
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return nil
			}
			notice, _ := res.LastInsertId()
			if a.Mail.Send == nil {
				return nil
			}
			return a.Mail.Send(ctx, tx, Letter{From: asker, To: who.Email, Subject: name, Body: body, Notice: notice})
		})
		if err != nil {
			return err
		}
		a.E.Changed(engine.Event{Object: "notification", ID: user})
	}
	j.Next = due(cron, now, a.zone())
	return nil
}
