package engine

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

type untelling struct{}

// Untelling is a context whose writes ring no bell. What else follows from a change still does.
func Untelling(ctx context.Context) context.Context {
	return context.WithValue(ctx, untelling{}, true)
}

func (w *Work) Notify(user int64, kind string, record any, once string) error {
	return w.NotifyWith(user, kind, record, once, "")
}

func (w *Work) NotifyWith(user int64, kind string, record any, once, body string) error {
	if user == 0 || w.V != nil && w.V.ID == user || !w.Tells() {
		return nil
	}
	return w.Ring(user, kind, record, w.Me(), once, body)
}

// Tells is whether what this write does is told to anyone.
func (w *Work) Tells() bool { return !hushed(w.Ctx) && w.Ctx.Value(untelling{}) == nil }

// Hushed is whether a write sets nothing off, as what a move brings in.
func (w *Work) Hushed() bool { return hushed(w.Ctx) }

// Ring tells someone of what somebody did, as they chose to hear of that kind of thing.
func (w *Work) Ring(user int64, kind string, record, by any, once, body string) error {
	return w.ring(user, kind, record, by, once, body, false)
}

func (w *Work) ring(user int64, kind string, record, by any, once, body string, always bool) error {
	choices, err := w.e.NoticeChoices(w.Ctx, w.Tx, user)
	if err != nil || choices[kind] == "off" && !always {
		return err
	}
	read := any(nil)
	if choices[kind] == "mail" {
		read = w.Now
	}
	res, err := w.Tx.ExecContext(w.Ctx, `INSERT INTO notification (user_id, kind, record_id, actor_id, once, body, created_at, read_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id, once) WHERE once IS NOT NULL DO NOTHING`, user, kind, record, by, Nullable(once), body, w.Now, read)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 1 {
		w.Events = append(w.Events, Event{Object: "notification", ID: user})
		id, _ := res.LastInsertId()
		for _, step := range w.e.notices.noticed {
			if err := step(w, id, user, kind, record); err != nil {
				return err
			}
		}
	}
	return nil
}

func (w *Work) reads(user, record int64) (bool, error) {
	them, err := w.person(user)
	if err != nil {
		return false, Ignore(err, sql.ErrNoRows)
	}
	was := w.V
	w.V = them
	defer func() { w.V = was }()
	_, err = w.Readable(record)
	return err == nil, turnedDown(err)
}

func turnedDown(err error) error {
	if TurnedDown(err) {
		return nil
	}
	return err
}

func (w *Work) TellFollowers(records []int64, kind, once string) error {
	return w.tellFollowers(records, kind, once, func(int64) (bool, error) { return true, nil })
}

func (w *Work) tellFollowers(records []int64, kind, once string, may func(user int64) (bool, error)) error {
	var users []int64
	err := Each(w.Ctx, w.Tx, fmt.Sprintf(`SELECT DISTINCT user_id FROM follower WHERE record_id IN (%s)`, Ints(records)), nil, func(rows *sql.Rows) error {
		var u int64
		err := rows.Scan(&u)
		users = append(users, u)
		return err
	})
	for _, u := range users {
		told := false
		if err == nil {
			told, err = may(u)
		}
		if err == nil && told {
			err = w.Notify(u, kind, records[0], once)
		}
	}
	return err
}

func (w *Work) told(ch *Change, changed []*Field) error {
	for _, f := range changed {
		switch {
		case f.Name == "owner_id" && f.Object.Name == "record":
			if owner, ok := ch.Values["owner_id"].(int64); ok && !w.e.notices.own[ch.Object.Name] && (w.V == nil || !w.e.notices.untold[w.V.Doing]) {
				if err := w.Notify(owner, "assigned", ch.ID, fmt.Sprintf("assigned:%d:%s", ch.ID, w.Now)); err != nil {
					return err
				}
			}
		case f.Type == "stage" && !ch.New && !w.e.notices.own[ch.Object.Name]:
			if err := w.TellFollowers([]int64{ch.ID}, "followed", fmt.Sprintf("stage:%d:%v:%s", ch.ID, ch.Values[f.Name], w.Now)); err != nil {
				return err
			}
		}
	}
	for _, step := range w.e.hook(ch.Object.Name).after {
		if err := step(w, ch); err != nil {
			return err
		}
	}
	return nil
}

type Notice struct {
	ID        int64     `json:"id"`
	Kind      string    `json:"kind"`
	Record    any       `json:"record_id"`
	Object    string    `json:"object,omitempty"`
	Name      string    `json:"name,omitempty"`
	Subject   string    `json:"subject,omitempty"`
	Due       string    `json:"due_date,omitempty"`
	About     string    `json:"about,omitempty"`
	Actor     any       `json:"actor_id"`
	ActorName any       `json:"actor_id.name"`
	Body      string    `json:"body,omitempty"`
	Report    any       `json:"report_id,omitempty"`
	Merge     any       `json:"merge_id,omitempty"`
	At        string    `json:"created_at"`
	Read      any       `json:"read_at"`
	Says      any       `json:"says,omitempty"`
	Teller    string    `json:"teller,omitempty"` // the flow whose words these are
	Page      string    `json:"page,omitempty"`   // where what it tells of is read, or what an Admin is asked for done
	Flow      *FlowNews `json:"flow,omitempty"`
	Ask       *Wish     `json:"ask,omitempty"`
	Once      string    `json:"-"`
}

// Rung is which of someone's notices are asked for: all, or those for them or those Apart, unread ones alone or not.
type Rung struct {
	Part   string
	Unread bool
	Before int64
	Limit  int
}

func (e *Engine) rung(r Rung) string {
	cond := ""
	if len(e.notices.apart) > 0 && r.Part != "" {
		cond = " AND kind " + map[bool]string{true: "IN", false: "NOT IN"}[r.Part == "apart"] + " (" + inList(e.notices.apart) + ")"
	}
	if r.Unread {
		cond += " AND read_at IS NULL"
	}
	return cond
}

func (e *Engine) Bell(ctx context.Context, v *Viewer, before int64, limit int) ([]Notice, int64, error) {
	all, err := e.Rang(ctx, v, Rung{Before: before, Limit: limit})
	if err != nil {
		return nil, 0, err
	}
	unread, err := e.Unread(ctx, v)
	return all, unread, err
}

func (e *Engine) Rang(ctx context.Context, v *Viewer, r Rung) ([]Notice, error) {
	before, limit := r.Before, r.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if before <= 0 {
		before = 1 << 62
	}
	query, args := e.pageSQL(v, e.BellLines(e.Catalog(), v), e.rung(r), before, limit)
	return e.noticesOf(ctx, v, query, args)
}

func (e *Engine) noticesOf(ctx context.Context, v *Viewer, query string, args []any) ([]Notice, error) {
	c := e.Catalog()
	out := []Notice{}
	err := Each(ctx, e.db, query, args, func(rows *sql.Rows) error {
		var n Notice
		var kind any
		var name sql.NullString
		var once, subject, due, about sql.NullString
		if err := rows.Scan(&n.ID, &n.Kind, &n.Record, &kind, &name, &n.Actor, &n.ActorName, &n.Body, &n.At, &n.Read, &n.Report, &once, &subject, &due, &about); err != nil {
			return err
		}
		n.Once = once.String
		if merge, ok := strings.CutPrefix(once.String, "merge:"); ok && n.Kind == "merged" {
			n.Merge, _ = strconv.ParseInt(merge, 10, 64)
		} else if n.Ask = wishIn(n.Body); n.Ask != nil {
			n.Page, n.Body = n.Ask.Page, ""
		} else if n.Flow = newsIn(n.Body); n.Flow != nil {
			n.Page, n.Body = n.Flow.Page, n.Flow.Why
		}
		if o := c.ByID[Num(kind)]; o != nil {
			n.Object, n.Name, n.Subject, n.Due, n.About = o.Name, e.Called(v, o, name.String), subject.String, due.String, about.String
		} else if n.Report != nil {
			n.Name = name.String
		}
		out = append(out, n)
		return nil
	})
	if err == nil {
		err = e.tellers(ctx, out)
	}
	for _, fill := range e.notices.says {
		if err == nil {
			err = fill(ctx, v, out)
		}
	}
	return out, err
}

// tellers names the flow that said each of these, where one did.
func (e *Engine) tellers(ctx context.Context, all []Notice) error {
	of, runs := map[int64][]*Notice{}, []int64{0}
	for i, n := range all {
		if run, said := strings.CutPrefix(n.Once, "flow_run:"); said {
			run, _, _ = strings.Cut(run, ":")
			id, _ := strconv.ParseInt(run, 10, 64)
			of[id], runs = append(of[id], &all[i]), append(runs, id)
		}
	}
	if len(of) == 0 {
		return nil
	}
	return Each(ctx, e.db, `SELECT r.id, f.name FROM flow_run r JOIN flow_version v ON v.id = r.flow_version_id JOIN flow f ON f.id = v.flow_id WHERE r.id IN (`+Ints(runs)+`)`, nil, func(rows *sql.Rows) error {
		var id int64
		var name string
		err := rows.Scan(&id, &name)
		for _, n := range of[id] {
			n.Teller = name
		}
		return err
	})
}

func (e *Engine) BellLines(c *Catalog, v *Viewer) string {
	due, about := "NULL", "NULL"
	for _, line := range e.notices.lines {
		due, about = line(c, v)
	}
	return "n.id, n.kind, n.record_id, r.object_id, coalesce(r.name, rp.name), n.actor_id, u.name, n.body, n.created_at, n.read_at, n.report_id, n.once, " + cmp.Or(e.title(c, v, "r"), "NULL") + ", " + due + ", " + about
}

func (e *Engine) Unread(ctx context.Context, v *Viewer) (int64, error) { return e.unread(ctx, v, "") }

func (e *Engine) unreadOf(ctx context.Context, person int64) (int64, error) {
	v, err := e.People(ctx, person)
	if err != nil {
		return 0, err
	}
	return e.Unread(ctx, v)
}

// UnreadApart is how many wait of the kinds the bell keeps Apart.
func (e *Engine) UnreadApart(ctx context.Context, v *Viewer) (int64, error) {
	return e.unread(ctx, v, " AND n.kind IN ("+inList(e.notices.apart)+")")
}

func (e *Engine) unread(ctx context.Context, v *Viewer, of string) (int64, error) {
	query, args := e.BellSQL(v, "count(*)", "notification", " AND n.read_at IS NULL"+of)
	var n int64
	err := e.db.QueryRowContext(ctx, query, args...).Scan(&n)
	return n, err
}

func (e *Engine) BellPageSQL(v *Viewer, selects string, before int64, limit int) (string, []any) {
	return e.pageSQL(v, selects, "", before, limit)
}

func (e *Engine) pageSQL(v *Viewer, selects, of string, before int64, limit int) (string, []any) {
	if before < 1<<62 {
		of += fmt.Sprintf(" AND (created_at, id) < (SELECT created_at, id FROM notification WHERE id = %d)", before)
	}
	newest := fmt.Sprintf("(SELECT * FROM notification WHERE user_id = %d%s ORDER BY created_at DESC, id DESC LIMIT %d)", me(v), of, 4*limit)
	return e.BellSQL(v, selects, newest, fmt.Sprintf(" ORDER BY n.created_at DESC, n.id DESC LIMIT %d", limit))
}

func (e *Engine) BellSQL(v *Viewer, selects, from, tail string) (string, []any) {
	c := e.Catalog()
	s := e.Select(c, v, c.ByName["record"], false)
	may := s.Whichever("r")
	return fmt.Sprintf(`SELECT %s FROM %s n LEFT JOIN record r ON r.id = n.record_id LEFT JOIN report rp ON rp.id = n.report_id LEFT JOIN _user u ON u.id = n.actor_id
		WHERE n.user_id = %d AND (n.record_id IS NULL OR r.deleted_at IS NULL AND (%s) IS 1)%s`, selects, from, me(v), may, tail), e.Params(c, v)
}

func me(v *Viewer) int64 {
	if v == nil {
		return 0
	}
	return v.ID
}

func (e *Engine) Read(ctx context.Context, v *Viewer, id int64) error {
	if v == nil || v.ID == 0 {
		return Refusing(403, i18n.T("bell.signed_in", "Only someone signed in has a bell."))
	}
	return e.Write(ctx, v, func(w *Work) error {
		which := fmt.Sprint(" AND id = ", id)
		if id == 0 {
			which = ""
		}
		if err := w.Exec(`UPDATE notification SET read_at = ? WHERE user_id = ? AND read_at IS NULL`+which, w.Now, v.ID); err != nil {
			return err
		}
		var n int
		if id != 0 {
			if err := w.Tx.QueryRowContext(w.Ctx, `SELECT count(*) FROM notification WHERE id = ? AND user_id = ?`, id, v.ID).Scan(&n); err != nil || n == 0 {
				return CmpErr(err, Refusing(404, i18n.T("bell.not_there", "There's no such notification.")))
			}
		}
		w.Events = append(w.Events, Event{Object: "notification", ID: v.ID})
		return nil
	})
}

const FollowersSQL = `SELECT u.id, u.name FROM follower f JOIN _user u ON u.id = f.user_id WHERE f.record_id = ? AND u.gone_at IS NULL ORDER BY u.name`

type Follower struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func (e *Engine) Followers(ctx context.Context, v *Viewer, object string, id int64) ([]Follower, error) {
	if err := e.IsRecord(ctx, v, object, id); err != nil {
		return nil, err
	}
	out := []Follower{}
	err := Each(ctx, e.db, strings.Replace(FollowersSQL, " ORDER", e.scopedRows("follower", "f", v)+" ORDER", 1), []any{id}, func(rows *sql.Rows) error {
		var f Follower
		err := rows.Scan(&f.ID, &f.Name)
		out = append(out, f)
		return err
	})
	return out, err
}

// Watching says who may have someone else follow a record, or stop: whoever may change it, unless an app says otherwise.
func (e *Engine) Watching(may func(w *Work, object string, record int64) error) { e.watching = may }

func (e *Engine) Follow(ctx context.Context, v *Viewer, object string, id, person int64, on bool) error {
	if err := e.IsRecord(ctx, v, object, id); err != nil {
		return err
	}
	return e.Write(ctx, v, func(w *Work) error {
		if v == nil || v.ID == 0 && w.Ctx.Value(running{}) == nil {
			return Refusing(403, i18n.T("follow.signed_in", "Only someone signed in follows a record."))
		}
		if _, err := w.Readable(id); err != nil {
			return err
		}
		if person != v.Self() {
			if err := w.e.watching(w, object, id); err != nil {
				return err
			}
		}
		if err := w.guarded(id); err != nil {
			return err
		}
		w.Events = append(w.Events, Event{Object: object, ID: id})
		if !on {
			return w.Exec(`DELETE FROM follower WHERE record_id = ? AND user_id = ?`, id, person)
		}
		finds, err := w.e.finds(w.Ctx, w.Tx, w.C, w.V)
		if err != nil {
			return err
		}
		if reads, err := w.readBy(person, id); err != nil || !reads || person != v.Self() && !finds(person) {
			return CmpErr(err, Refusing(400, i18n.T("follow.unseen", "They can't see this record, so they can't follow it.")))
		}
		return w.Exec(`INSERT INTO follower (record_id, user_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, id, person)
	})
}

func (w *Work) readBy(person, record int64) (bool, error) {
	as := *w
	var err error
	if as.V, err = w.e.People(w.Ctx, person); err != nil {
		return false, Ignore(err, sql.ErrNoRows)
	}
	if _, err = as.Readable(record); TurnedDown(err) {
		return false, nil
	}
	return err == nil, err
}

type Colleague struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Reads bool   `json:"reads"`
	Team  bool   `json:"team,omitempty"`
}

// Readers are the colleagues who may be told of what is written on a record, and the teams they are in.
func (e *Engine) Readers(ctx context.Context, v *Viewer, object string, id int64, audience string) ([]Colleague, error) {
	if err := e.IsRecord(ctx, v, object, id); err != nil {
		return nil, err
	}
	finds, err := e.finds(ctx, e.db, e.Catalog(), v)
	if err != nil {
		return nil, err
	}
	var all []Colleague
	if err := Each(ctx, e.db, `SELECT id, name FROM _user WHERE gone_at IS NULL ORDER BY name`, nil, func(rows *sql.Rows) error {
		var r Colleague
		err := rows.Scan(&r.ID, &r.Name)
		if finds(r.ID) {
			all = append(all, r)
		}
		return err
	}); err != nil {
		return nil, err
	}
	o := e.Catalog().ByName[object]
	out, teams := []Colleague{}, []int64{0}
	for _, r := range all {
		them, err := e.People(ctx, r.ID)
		if err != nil {
			return nil, err
		}
		_, err = e.Get(ctx, them, object, id, []string{"id"})
		var refused *Error
		if r.Reads = err == nil; err != nil && !errors.As(err, &refused) {
			return nil, err
		}
		if r.Reads && audience != "" {
			kept, err := e.among(ctx, e.db, them, id, func(a Audience, _ *Viewer) string { return a.Named })
			if err != nil {
				return nil, err
			}
			r.Reads = slices.ContainsFunc(kept, func(k Kept) bool { return k.Key == audience })
		}
		if r.Reads {
			teams = append(teams, them.Teams...)
		}
		reach := e.Access.Reach(them, o, false)
		if r.Reads || o.Kind == "record" && (reach.All || slices.Contains(reach.Users, them.ID)) {
			out = append(out, r)
		}
	}
	return out, Each(ctx, e.db, fmt.Sprintf(`SELECT id, name FROM _group WHERE gone_at IS NULL AND id IN (%s) ORDER BY name`, Ints(teams)), nil, func(rows *sql.Rows) error {
		r := Colleague{Reads: true, Team: true}
		err := rows.Scan(&r.ID, &r.Name)
		out = append(out, r)
		return err
	})
}

func (e *Engine) TrimBell(ctx context.Context, j *Job) error {
	until := time.Now().Add(Slice)
	done, err := e.Sliced(ctx, until, `DELETE FROM notification WHERE id IN (SELECT id FROM notification ORDER BY id LIMIT 500) AND created_at < ?`, e.Now().AddDate(0, 0, -90).UTC().Format(Stamp))
	if done {
		done, err = e.trimMail(ctx, until)
	}
	if done {
		j.Next = e.Quiet(e.Catalog(), e.Now().Add(time.Hour))
	}
	return err
}

func (e *Engine) Today(ctx context.Context, v *Viewer) (string, error) {
	zone, err := e.ZoneOf(ctx, v.ID)
	return e.Now().In(zone).Format(time.DateOnly), err
}

func (e *Engine) ZoneOf(ctx context.Context, user int64) (*time.Location, error) {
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

func (e *Engine) bell() {
	e.Handle("sweep_files", e.sweepFiles)
	e.Standing("sweep_files")
	e.Repeat("trim_bell", e.TrimBell, e.Tonight)
	e.Noticed((*Work).MailNotice)
}
