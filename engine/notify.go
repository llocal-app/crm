package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

// notify puts a line on a colleague's bell. once is what it is about, when they are told of
// it once: a second line with the same once is not made, whatever retries. Nobody is told
// what they did themselves. Whoever chose mail for its kind is also mailed it, through the
// mailbox Setup names for notices; sending it sets mailed_at.
func (w *work) notify(user int64, kind string, record any, once string) error {
	return w.notifyWith(user, kind, record, once, "")
}

// notifyWith is notify with a word of its own kept on the line: what a person asks about.
func (w *work) notifyWith(user int64, kind string, record any, once, body string) error {
	if user == 0 || w.v != nil && w.v.ID == user || hushed(w.ctx) {
		return nil
	}
	res, err := w.tx.ExecContext(w.ctx, `INSERT INTO notification (user_id, kind, record_id, actor_id, once, body, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id, once) WHERE once IS NOT NULL DO NOTHING`, user, kind, record, w.me(), nullable(once), body, w.now)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 1 {
		w.events = append(w.events, Event{"notification", user})
		id, _ := res.LastInsertId()
		return w.mailNotice(id, user, kind, record)
	}
	return nil
}

// noticeWords are what a notice's mail says it is.
var noticeWords = map[string]string{"assigned": "Given to you", "mentioned": "You were mentioned", "followed": "A record you follow changed", "task_due": "A task is due",
	"approval": "An approval waits for you", "sla_warning": "A promise runs out soon", "sla_breach": "A promise was broken", "flow": "A flow tells you", "import": "An import finished",
	"failed_job": "Work in the CRM failed", "merged": "Records were merged", "mail_asked": "Someone asks for the CRM's mail to be set up",
	"booking": "A meeting was booked with you"}

// bookingWords are what a booking notice's mail says happened.
var bookingWords = map[string]string{"booked": "A meeting was booked with you", "moved": "A meeting with you was moved", "cancelled": "A meeting with you was cancelled"}

// mailNotice puts a notice in the outbox for a colleague who chose mail (or both) for its kind.
func (w *work) mailNotice(id, user int64, kind string, record any) error {
	var email, choice string
	if err := w.tx.QueryRowContext(w.ctx, `SELECT u.email, coalesce((SELECT s.notify->>? FROM user_setting s WHERE s.user_id = u.id), '') FROM _user u WHERE u.id = ? AND u.gone_at IS NULL`,
		kind, user).Scan(&email, &choice); err != nil || choice != "mail" && choice != "both" && !(kind == "mail_asked" && choice == "") || !emailForm.MatchString(email) {
		return ignore(err, sql.ErrNoRows)
	}
	words := noticeWords[kind]
	if kind == "booking" {
		var about string
		if err := w.tx.QueryRowContext(w.ctx, `SELECT body FROM notification WHERE id = ?`, id).Scan(&about); err != nil {
			return err
		}
		var said struct {
			Did string `json:"did"`
		}
		json.Unmarshal([]byte(about), &said)
		words = cmp.Or(bookingWords[said.Did], words)
	}
	subject, body := words, words+"."
	if record != nil {
		var name, object string
		if err := w.tx.QueryRowContext(w.ctx, `SELECT r.name, o.name FROM record r JOIN _object o ON o.id = r.object_id WHERE r.id = ?`, record).Scan(&name, &object); err != nil {
			return ignore(err, sql.ErrNoRows)
		}
		subject += ": " + name
		body = fmt.Sprintf("%s: %s\n\nOpen it: %s/o/%s/%v", words, name, strings.TrimSuffix(w.e.URL, "/"), object, record)
	}
	if kind == "mail_asked" {
		var who string
		if err := w.tx.QueryRowContext(w.ctx, `SELECT name FROM _user WHERE id = ?`, w.me()).Scan(&who); err != nil {
			return err
		}
		var about string
		if err := w.tx.QueryRowContext(w.ctx, `SELECT body FROM notification WHERE id = ?`, id).Scan(&about); err != nil {
			return err
		}
		body = fmt.Sprintf("%s asks for the CRM to be joined to your company's mail, so they can write from it.\n\nSet it up: %s/setup/connections", who, strings.TrimSuffix(w.e.URL, "/"))
		if about == "chat" {
			subject = "Someone asks about Slack, Teams or Zoom"
			body = fmt.Sprintf("%s asks for the CRM to be joined to the company's Slack, Teams or Zoom, or to hear what it posts there.\n\nSet it up: %s/setup/connections", who, strings.TrimSuffix(w.e.URL, "/"))
		}
	}
	return w.exec(`INSERT INTO outbox (purpose, user_id, to_addresses, subject, body, notification_id, created_at, send_at) VALUES ('notice', ?, json_array(?), ?, ?, ?, ?, ?6)`,
		user, email, cut(subject, 255), body, id, w.now)
}

// toFollowers tells everyone who follows the records.
func (w *work) toFollowers(records []int64, kind, once string) error {
	var users []int64
	err := each(w.ctx, w.tx, fmt.Sprintf(`SELECT DISTINCT user_id FROM follower WHERE record_id IN (%s)`, ints(records)), nil, func(rows *sql.Rows) error {
		var u int64
		err := rows.Scan(&u)
		users = append(users, u)
		return err
	})
	for _, u := range users {
		if err == nil {
			err = w.notify(u, kind, records[0], once)
		}
	}
	return err
}

// told is what a record's write tells people, and what it starts: whoever it is newly
// given to; its followers, when its stage moves; and for a task, what completing it does.
func (w *work) told(ch *Change, changed []*Field) error {
	for _, f := range changed {
		switch {
		case f.Name == "owner_id" && f.object.Name == "record":
			// A meeting booked on a page tells its host as a booking, never as something handed over.
			if owner, ok := ch.Values["owner_id"].(int64); ok && (w.v == nil || w.v.Through != "booking") {
				if err := w.notify(owner, "assigned", ch.ID, fmt.Sprintf("assigned:%d:%s", ch.ID, w.now)); err != nil {
					return err
				}
			}
		case f.Type == "stage" && !ch.New:
			if err := w.toFollowers([]int64{ch.ID}, "followed", fmt.Sprintf("stage:%d:%v:%s", ch.ID, ch.Values[f.Name], w.now)); err != nil {
				return err
			}
		}
	}
	if ch.Object.Name == "task" && ch.Values["completed_at"] != nil && ch.Changed("completed_at") {
		return w.completed(ch)
	}
	if ch.Object.Name == "task" && ch.Values["completed_at"] == nil && (ch.New || ch.Changed("completed_at")) {
		return w.opened(ch)
	}
	return nil
}

// Notice is one line of the bell.
type Notice struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"` // assigned, mentioned, followed, task_due, ..
	Record    any    `json:"record_id"`
	Object    string `json:"object,omitempty"`
	Name      string `json:"name,omitempty"`
	Subject   string `json:"subject,omitempty"`  // a case's, beside the number it is named by
	Due       string `json:"due_date,omitempty"` // a task's, while it is open
	About     string `json:"about,omitempty"`    // what a task is about, by name: two tasks of one name are told apart
	Actor     any    `json:"actor_id"`
	ActorName any    `json:"actor_id.name"`
	Body      string `json:"body,omitempty"`
	// Report is the report a line of kind report is about, which Name then names.
	Report any `json:"report_id,omitempty"`
	// Merge is the merge a line of kind merged is about, which may be undone from it.
	Merge any    `json:"merge_id,omitempty"`
	At    string `json:"created_at"`
	Read  any    `json:"read_at"`
}

// Bell is the viewer's notifications, newest first, before the one with the id given (or
// the newest), and how many are unread. A line about a record they may no longer read is
// not theirs any more.
func (e *Engine) Bell(ctx context.Context, v *Viewer, before int64, limit int) (_ []Notice, unread int64, err error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if before <= 0 {
		before = 1 << 62
	}
	c := e.Catalog()
	query, args := e.bellPageSQL(v, e.bellLines(c, v), before, limit)
	out := []Notice{}
	err = each(ctx, e.db, query, args, func(rows *sql.Rows) error {
		var n Notice
		var kind any
		var name sql.NullString
		var once, subject, due, about sql.NullString
		if err := rows.Scan(&n.ID, &n.Kind, &n.Record, &kind, &name, &n.Actor, &n.ActorName, &n.Body, &n.At, &n.Read, &n.Report, &once, &subject, &due, &about); err != nil {
			return err
		}
		if merge, ok := strings.CutPrefix(once.String, "merge:"); ok && n.Kind == "merged" {
			n.Merge, _ = strconv.ParseInt(merge, 10, 64)
		}
		if o := c.byID[num(kind)]; o != nil {
			n.Object, n.Name, n.Subject, n.Due, n.About = o.Name, e.called(v, o, name.String), subject.String, due.String, about.String
		} else if n.Report != nil {
			n.Name = name.String
		}
		out = append(out, n)
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	unread, err = e.Unread(ctx, v)
	return out, unread, err
}

// bellLines are what a line of the bell reads: with a case, its subject, and with a task, its
// day while it is open and what it is about, each where the viewer may read that field and record.
func (e *Engine) bellLines(c *Catalog, v *Viewer) string {
	subject, due, about := "NULL", "NULL", "NULL"
	if task := c.objects["task"]; e.Access.Field(v, task.Field("what_id")) != "hidden" {
		about = fmt.Sprintf("(SELECT wr.name FROM task t JOIN record wr ON wr.id = coalesce(t.what_id, t.who_id) WHERE t.id = r.id AND wr.deleted_at IS NULL AND (%s) IS 1)", e.sel(c, v, c.objects["record"], false).whichever("wr"))
	}
	if o := c.objects["case"]; o != nil && o.Field("subject") != nil && e.Access.Field(v, o.Field("subject")) != "hidden" {
		subject = "(SELECT sc.subject FROM support_case sc WHERE sc.id = r.id)"
	}
	if e.Access.Field(v, c.objects["task"].Field("due_date")) != "hidden" {
		due = "(SELECT t.due_date FROM task t WHERE t.id = r.id AND t.completed_at IS NULL)"
	}
	return "n.id, n.kind, n.record_id, r.object_id, coalesce(r.name, rp.name), n.actor_id, u.name, n.body, n.created_at, n.read_at, n.report_id, n.once, " + subject + ", " + due + ", " + about
}

// Unread is the bell's count.
func (e *Engine) Unread(ctx context.Context, v *Viewer) (int64, error) {
	query, args := e.bellSQL(v, "count(*)", "notification", " AND n.read_at IS NULL")
	var n int64
	err := e.db.QueryRowContext(ctx, query, args...).Scan(&n)
	return n, err
}

// bellPageSQL is a page of the bell, newest first by when each line was made: the lines
// before the one given, read from no more of the newest than a few pages' worth, so a page
// costs what it shows however many notices a person has had.
func (e *Engine) bellPageSQL(v *Viewer, selects string, before int64, limit int) (string, []any) {
	after := ""
	if before < 1<<62 {
		after = fmt.Sprintf(" AND (created_at, id) < (SELECT created_at, id FROM notification WHERE id = %d)", before)
	}
	newest := fmt.Sprintf("(SELECT * FROM notification WHERE user_id = %d%s ORDER BY created_at DESC, id DESC LIMIT %d)", me(v), after, 4*limit)
	return e.bellSQL(v, selects, newest, fmt.Sprintf(" ORDER BY n.created_at DESC, n.id DESC LIMIT %d", limit))
}

func (e *Engine) bellSQL(v *Viewer, selects, from, tail string) (string, []any) {
	c := e.Catalog()
	s := e.sel(c, v, c.objects["record"], false)
	may := s.whichever("r")
	return fmt.Sprintf(`SELECT %s FROM %s n LEFT JOIN record r ON r.id = n.record_id LEFT JOIN report rp ON rp.id = n.report_id LEFT JOIN _user u ON u.id = n.actor_id
		WHERE n.user_id = %d AND (n.record_id IS NULL OR r.deleted_at IS NULL AND (%s) IS 1)%s`, selects, from, me(v), may, tail), e.named(c, v)
}

func me(v *Viewer) int64 {
	if v == nil {
		return 0
	}
	return v.ID
}

// Read marks one of the viewer's notifications read, or with id 0 every one.
func (e *Engine) Read(ctx context.Context, v *Viewer, id int64) error {
	if v == nil || v.ID == 0 {
		return refuse(403, "Only someone signed in has a bell.")
	}
	return e.write(ctx, v, func(w *work) error {
		which := fmt.Sprint(" AND id = ", id)
		if id == 0 {
			which = ""
		}
		if err := w.exec(`UPDATE notification SET read_at = ? WHERE user_id = ? AND read_at IS NULL`+which, w.now, v.ID); err != nil {
			return err
		}
		var n int
		if id != 0 {
			if err := w.tx.QueryRowContext(w.ctx, `SELECT count(*) FROM notification WHERE id = ? AND user_id = ?`, id, v.ID).Scan(&n); err != nil || n == 0 {
				return cmpErr(err, refuse(404, "There's no such notification."))
			}
		}
		w.events = append(w.events, Event{"notification", v.ID})
		return nil
	})
}

const followersSQL = `SELECT u.id, u.name FROM follower f JOIN _user u ON u.id = f.user_id WHERE f.record_id = ? AND u.gone_at IS NULL ORDER BY u.name`

// Follower is someone who follows a record.
type Follower struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Followers are who follows a record the viewer may read: colleagues, by name.
func (e *Engine) Followers(ctx context.Context, v *Viewer, object string, id int64) ([]Follower, error) {
	if _, err := e.get(ctx, v, object, id, []string{"id"}); err != nil {
		return nil, err
	}
	out := []Follower{}
	err := each(ctx, e.db, followersSQL, []any{id}, func(rows *sql.Rows) error {
		var f Follower
		err := rows.Scan(&f.ID, &f.Name)
		out = append(out, f)
		return err
	})
	return out, err
}

// Colleague is someone a record can be handed to, and whether they may read it as it is.
type Colleague struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Reads bool   `json:"reads"`
}

// Readers are the colleagues who may read a record the viewer may read (Reads: whom a
// mention may name), and those whose role reads what they own, to whom it can be handed.
// Each is asked of the rules as that colleague, as a mention is.
func (e *Engine) Readers(ctx context.Context, v *Viewer, object string, id int64) ([]Colleague, error) {
	if _, err := e.get(ctx, v, object, id, []string{"id"}); err != nil {
		return nil, err
	}
	var all []Colleague
	if err := each(ctx, e.db, `SELECT id, name FROM _user WHERE gone_at IS NULL ORDER BY name`, nil, func(rows *sql.Rows) error {
		var r Colleague
		err := rows.Scan(&r.ID, &r.Name)
		all = append(all, r)
		return err
	}); err != nil {
		return nil, err
	}
	o := e.Catalog().objects[object]
	out := []Colleague{}
	for _, r := range all {
		them, err := e.People(ctx, r.ID)
		if err != nil {
			return nil, err
		}
		_, err = e.get(ctx, them, object, id, []string{"id"})
		var refused *Error
		if r.Reads = err == nil; err != nil && !errors.As(err, &refused) {
			return nil, err
		}
		reach := e.Access.Reach(them, o, false)
		if r.Reads || o.Kind == "record" && (reach.All || slices.Contains(reach.Users, them.ID)) {
			out = append(out, r)
		}
	}
	return out, nil
}

// trimBell deletes notifications older than 90 days, oldest first by id, which runs in the
// order of time, a slice at a time; then sleeps until the next quiet hour.
func (e *Engine) trimBell(ctx context.Context, j *Job) error {
	done, err := e.sliced(ctx, time.Now().Add(slice), `DELETE FROM notification WHERE id IN (SELECT id FROM notification ORDER BY id LIMIT 500) AND created_at < ?`,
		e.Now().AddDate(0, 0, -90).UTC().Format(stamp))
	if done {
		j.Next = e.quiet(e.Catalog(), e.Now().Add(time.Hour))
	}
	return err
}

// Today is the day it is for the viewer, in their own time zone: what overdue is against.
func (e *Engine) Today(ctx context.Context, v *Viewer) (string, error) {
	zone, err := e.zone(ctx, v.ID)
	return e.Now().In(zone).Format(time.DateOnly), err
}

// zone is a person's time zone: their own setting, or the company's.
func (e *Engine) zone(ctx context.Context, user int64) (*time.Location, error) {
	c := e.Catalog()
	var name sql.NullString
	if err := e.db.QueryRowContext(ctx, `SELECT time_zone FROM user_setting WHERE user_id = ?`, user).Scan(&name); err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	if !name.Valid {
		return c.zone, nil
	}
	return time.LoadLocation(name.String)
}

// personNeeds holds a lead or a contact to the one thing a person needs: a name or an email,
// either. A viewer the email is hidden from is not refused over it: that would tell them it is blank.
func (e *Engine) personNeeds(_ context.Context, _ *sql.Tx, ch *Change) error {
	if !ch.New && !ch.Changed("first_name") && !ch.Changed("last_name") && !ch.Changed("email") {
		return nil
	}
	for _, name := range []string{"first_name", "last_name", "email"} {
		if strings.TrimSpace(str(ch.Values[name])) != "" {
			return nil
		}
	}
	if f := ch.Object.Field("email"); !ch.New && f != nil && e.Access.Field(ch.Viewer, f) == "hidden" {
		return nil
	}
	return refusingOn("first_name", i18n.T("record.person_needs_one", "Add a name or an email."))
}

// activities makes ready what activities need: the steps a task and an event take on every
// write, and the jobs that tell people of what is due and trim the bell, queued once.
func (e *Engine) activities(ctx context.Context) error {
	e.Before("task", e.taskSteps)
	e.Before("event", e.accountSteps)
	e.Before("contact", e.personNeeds)
	e.Before("lead", e.personNeeds)
	e.jobs["due"], e.jobs["trim_bell"], e.jobs["erase"], e.jobs["sweep_files"] = e.due, e.trimBell, e.erase, e.sweepFiles
	for _, j := range []struct {
		kind string
		at   time.Time
	}{{"due", e.Now().Add(5 * time.Minute)}, {"trim_bell", e.quiet(e.Catalog(), e.Now())}} {
		if _, err := e.db.ExecContext(ctx, `INSERT INTO job (kind, about, run_at) VALUES (?, '', ?) ON CONFLICT (kind, about) DO NOTHING`, j.kind, j.at.UTC().Format(stamp)); err != nil {
			return err
		}
	}
	return nil
}
