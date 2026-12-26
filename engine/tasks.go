package engine

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/i18n"
)

// activities are the CRM's tasks and events: what each does on a write, what a line of the bell
// says of a task, and the job that tells people what is due.
func (e *Engine) activities() {
	e.Before("task", e.taskSteps)
	e.Before("event", e.accountSteps)
	e.Before("contact", e.personNeeds)
	e.Before("lead", e.personNeeds)
	e.After("task", func(b *base.Work, ch *base.Change) error {
		w := e.with(b)
		switch {
		case ch.Values["completed_at"] != nil && ch.Changed("completed_at"):
			return w.completed(ch)
		case ch.Values["completed_at"] == nil && (ch.New || ch.Changed("completed_at")):
			return w.opened(ch)
		}
		return nil
	})
	e.BellLine(e.taskLine)
	e.Trait("event", base.Trait{Private: "is_private"})
	e.Coming(base.Coming{Object: "task", Fields: TaskFields, At: "completed_at", ToDo: true,
		Over:  func(col func(string) string) string { return col("completed_at") + " IS NOT NULL" },
		Ahead: func(col func(string) string) string { return col("completed_at") + " IS NULL" },
		Order: func(col func(string) string) string { return col("due_date") + " IS NULL, " + col("due_date") },
		About: func(rec string, own bool) string { return about("task", rec, own) },
		Day:   func(one map[string]any, _ *time.Location) string { return cmp.Or(base.Str(one["due_date"]), "9999") },
		Dress: func(one map[string]any, today string) {
			one["overdue"] = one["due_date"] != nil && base.Str(one["due_date"]) < today
		}})
	// A booked meeting moved or cancelled is a change of the record's, and a meeting's too.
	e.Coming(base.Coming{Object: "event", Fields: EventFields, History: "meeting", At: "start_at",
		Over:  func(col func(string) string) string { return col("end_at") + " < :moment" },
		Ahead: func(col func(string) string) string { return col("end_at") + " >= :moment" },
		Order: func(col func(string) string) string { return col("start_at") },
		About: func(rec string, own bool) string { return about("event", rec, own) },
		Day: func(one map[string]any, zone *time.Location) string {
			at, _ := time.Parse(base.Stamp, base.Str(one["start_at"]))
			return at.In(zone).Format(time.DateOnly) + "~"
		}})
	e.Step("task", base.StepKind{Check: checkTask, Do: e.doTask})
	e.Handle("erase", e.erase)
	e.JobWords(map[string]string{"due": "Telling people what is due", "erase": "Erasing a person"})
	e.Repeat("due", e.due, e.In(5*time.Minute))
	e.Falls("due", `SELECT min(reminder_at) FROM task WHERE completed_at IS NULL AND reminder_at > (SELECT strftime('%Y-%m-%dT%H:%M:%SZ', coalesce(progress ->> '$.at', 0), 'unixepoch') FROM job WHERE kind = 'due')`)
}

// about is the tasks or events of a record: those about it, with it, of its account, or
// linked to it as a second person or record; or with own only those about the record itself.
func about(table, rec string, own bool) string {
	if own {
		return fmt.Sprintf(`SELECT id FROM %s WHERE what_id = %s`, table, rec)
	}
	return fmt.Sprintf(`SELECT id FROM %[1]s WHERE what_id = %[2]s UNION SELECT id FROM %[1]s WHERE who_id = %[2]s UNION SELECT id FROM %[1]s WHERE account_id = %[2]s
		UNION SELECT record_id FROM record_link WHERE related_id = %[2]s`, table, rec)
}

func checkTask(k *base.Checking) {
	if !k.About() {
		return
	}
	s := k.Step()
	k.Whom()
	if s.Role != "" || s.Team != 0 {
		k.Bad("", refuse(400, "A task is for one person, the record's owner, their manager or a team's members in turn."))
	}
	if strings.TrimSpace(s.Message) == "" {
		k.Bad("message", refuse(400, "Say what the task is."))
	}
	if s.Days < 0 || s.Days > 366 || s.Days != float64(int(s.Days)) {
		k.Bad("days", refuse(400, "A task is due from 0 to 366 days after it is made."))
	}
	k.Worded()
}

func (e *Engine) doTask(d *base.Doing) error {
	s := d.Step()
	subject, err := d.Message()
	if err != nil {
		return err
	}
	// Tied to the record that started the flow: a lead or contact as whom it is with.
	about := "what_id"
	if d.Object().Table == "person" {
		about = "who_id"
	}
	values := map[string]any{"subject": subject, "due_date": e.Now().In(d.C.Zone()).AddDate(0, 0, int(s.Days)).Format(time.DateOnly), "owner_id": s.User, about: d.Record()}
	owner := d.Row["owner_id"]
	switch {
	case s.Round != 0:
		if values["owner_id"], err = d.Taking(s.Round); err != nil {
			return err
		}
	case s.Owner || s.Manager:
		values["owner_id"], values["owner_team_id"] = owner, nil
		if owner == nil {
			values["owner_team_id"] = d.Row["owner_team_id"]
		} else if s.Manager {
			if boss, err := base.ManagerOf(d.Ctx, d.Q, owner); err != nil {
				return err
			} else if boss != 0 {
				values["owner_id"] = boss
			}
		}
	}
	to := "the team " + d.Team(base.Num(values["owner_team_id"]))
	if values["owner_id"] != nil {
		to = d.User(base.Num(values["owner_id"]))
	}
	d.Say("Would make the task "+subject+" for "+to, "Made the task "+subject+" for "+to)
	return d.Make("task", values)
}

// taskLine is a task's day while it is open, and what it is about.
func (e *Engine) taskLine(c *base.Catalog, v *base.Viewer) (due, about string) {
	due, about = "NULL", "NULL"
	task := c.ByName["task"]
	if e.Access.Field(v, task.Field("what_id")) != "hidden" {
		about = fmt.Sprintf("(SELECT wr.name FROM task t JOIN record wr ON wr.id = coalesce(t.what_id, t.who_id) WHERE t.id = r.id AND wr.deleted_at IS NULL AND (%s) IS 1)", e.Select(c, v, c.ByName["record"], false).Whichever("wr"))
	}
	if e.Access.Field(v, task.Field("due_date")) != "hidden" {
		due = "(SELECT t.due_date FROM task t WHERE t.id = r.id AND t.completed_at IS NULL)"
	}
	return due, about
}

// personNeeds holds a lead or a contact to the one thing a person needs: a name or an email,
// either. A viewer the email is hidden from is not refused over it: that would tell them it is blank.
func (e *Engine) personNeeds(_ context.Context, _ *sql.Tx, ch *base.Change) error {
	if !ch.New && !ch.Changed("first_name") && !ch.Changed("last_name") && !ch.Changed("email") {
		return nil
	}
	for _, name := range []string{"first_name", "last_name", "email"} {
		if strings.TrimSpace(base.Str(ch.Values[name])) != "" {
			return nil
		}
	}
	if f := ch.Object.Field("email"); !ch.New && f != nil && e.Access.Field(ch.Viewer, f) == "hidden" {
		return nil
	}
	return base.RefusingOn("first_name", i18n.T("record.person_needs_one", "Add a name or an email."))
}

// taskSteps are what every write of a task does: completed_at is set when its status comes
// to mean closed, and emptied when it is opened again; and its account is worked out.
func (e *Engine) taskSteps(ctx context.Context, tx *sql.Tx, ch *base.Change) error {
	closed := false
	for _, v := range ch.Object.Field("status").Values {
		closed = closed || v.Value == ch.Values["status"] && v.Meaning == "closed"
	}
	switch {
	case closed && ch.Values["completed_at"] == nil:
		ch.Values["completed_at"] = e.Stamp()
	case !closed:
		ch.Values["completed_at"] = nil
	}
	return e.accountSteps(ctx, tx, ch)
}

// accountSteps work out the account a task or an event belongs to, from what it is about
// and then whom: so an account's page lists its people's and its deals' with one index.
func (e *Engine) accountSteps(ctx context.Context, tx *sql.Tx, ch *base.Change) error {
	if !ch.New && !ch.Changed("what_id") && !ch.Changed("who_id") {
		return nil
	}
	c := e.Catalog()
	var account any
	for _, name := range []string{"what_id", "who_id"} {
		id, ok := ch.Values[name].(int64)
		if !ok || account != nil {
			continue
		}
		var object int64
		if err := tx.QueryRowContext(ctx, `SELECT object_id FROM record WHERE id = ?`, id).Scan(&object); err != nil {
			return base.Ignore(err, sql.ErrNoRows)
		}
		o := c.ByID[object]
		if f := o.Field("account_id"); o.Name == "account" {
			account = id
		} else if f != nil && f.Target != nil && f.Target.Name == "account" && f.Column != "" {
			if err := tx.QueryRowContext(ctx, fmt.Sprintf(`SELECT %s FROM %s WHERE id = ?`, base.Ident(f.Column), base.Ident(f.Object.Table)), id).Scan(&account); err != nil {
				return err
			}
		}
	}
	ch.Values["account_id"] = account
	return nil
}

// completed is what completing a task does: what it was about was last touched now; a
// repeating one makes its next; and where it was its record's next step, the next step
// moves on to the record's next open task, or is emptied, for someone who may change it.
func (w *work) completed(ch *base.Change) error {
	var about []int64
	for _, name := range []string{"what_id", "who_id", "account_id"} {
		if id, ok := ch.Values[name].(int64); ok {
			about = append(about, id)
		}
	}
	if len(about) > 0 {
		if err := w.Exec(fmt.Sprintf(`UPDATE record SET last_activity_at = ? WHERE id IN (%s) AND (last_activity_at IS NULL OR last_activity_at < ?)`, base.Ints(about)), w.Now, w.Now); err != nil {
			return err
		}
	}
	if every := base.Str(ch.Values["recurrence"]); every != "" {
		zone, err := w.e.ZoneOf(w.Ctx, base.Num(ch.Values["owner_id"]))
		if err != nil {
			return err
		}
		from := w.e.Now().In(zone)
		if due, err := time.ParseInLocation(time.DateOnly, base.Str(ch.Values["due_date"]), zone); err == nil {
			from = due
		}
		step := map[string][3]int{"daily": {0, 0, 1}, "weekly": {0, 0, 7}, "monthly": {0, 1, 0}, "yearly": {1, 0, 0}}[every]
		y, m, d := step[0], step[1], step[2]
		next := map[string]any{"subject": ch.Values["subject"], "type": ch.Values["type"], "priority": ch.Values["priority"], "who_id": ch.Values["who_id"],
			"what_id": ch.Values["what_id"], "description": ch.Values["description"], "recurrence": every, "due_date": from.AddDate(y, m, d).Format(time.DateOnly)}
		if owner := ch.Values["owner_id"]; owner != nil {
			next["owner_id"] = owner
		} else if team := ch.Values["owner_team_id"]; team != nil {
			next["owner_team_id"] = team
		}
		if at, err := time.Parse(base.Stamp, base.Str(ch.Values["reminder_at"])); err == nil {
			next["reminder_at"] = at.AddDate(y, m, d).Format(base.Stamp)
		}
		for k, v := range next {
			if v == nil {
				delete(next, k)
			}
		}
		if _, err := w.Create("task", next); err != nil {
			return err
		}
	}
	what, ok := ch.Values["what_id"].(int64)
	if !ok {
		return nil
	}
	o, err := w.Kind(what)
	if err != nil || o.Field("next_step") == nil {
		return err
	}
	row, err := w.Row(o, what, "change")
	if err != nil || row == nil || row["_deleted_at"] != nil || !strings.EqualFold(strings.TrimSpace(base.Str(row["next_step"])), strings.TrimSpace(base.Str(ch.Values["subject"]))) {
		return err
	}
	var next any
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT t.subject FROM task t JOIN record r ON r.id = t.id WHERE t.what_id = ? AND t.completed_at IS NULL AND r.deleted_at IS NULL
		ORDER BY t.due_date IS NULL, t.due_date, t.id LIMIT 1`, what).Scan(&next); err != nil && err != sql.ErrNoRows {
		return err
	}
	return w.Update(o.Name, what, map[string]any{"next_step": next}, nil)
}

// opened is what a task made or opened again does: a record with no next step takes it as its
// next step, so a deal never says it has none while a task about it is open.
func (w *work) opened(ch *base.Change) error {
	what, ok := ch.Values["what_id"].(int64)
	if !ok || strings.TrimSpace(base.Str(ch.Values["subject"])) == "" {
		return nil
	}
	o, err := w.Kind(what)
	if err != nil || o.Field("next_step") == nil {
		return err
	}
	row, err := w.Row(o, what, "change")
	if err != nil || row == nil || row["_deleted_at"] != nil || strings.TrimSpace(base.Str(row["next_step"])) != "" {
		return err
	}
	return w.Update(o.Name, what, map[string]any{"next_step": ch.Values["subject"]}, nil)
}

// CompleteTask marks a task done: Completed, with what that starts (told).
func (e *Engine) CompleteTask(ctx context.Context, v *base.Viewer, id int64) error {
	c := e.Catalog()
	status := ""
	for _, value := range c.ByName["task"].Field("status").Values {
		if value.Meaning == "closed" && value.Active && status == "" {
			status = value.Value
		}
	}
	return e.Update(ctx, v, "task", id, map[string]any{"status": status}, nil)
}

// TaskFields are what a list of tasks gives for each.
var TaskFields = []string{"subject", "type", "due_date", "status", "priority", "who_id", "what_id", "account_id", "owner_id", "reminder_at", "recurrence", "completed_at"}

// Tasks is one of the views Home and the Tasks tab need, in the viewer's own time zone: today
// (due today and still open, and whatever was ticked today, with how many of them are done),
// overdue, upcoming, or done (newest first); the viewer's own, or with team those of everyone
// in their teams and those their teams hold with nobody on them yet, which one of them takes.
type Tasks struct {
	base.Page
	Done  *int64 `json:"done,omitempty"`
	Total *int64 `json:"total,omitempty"`
}

func (e *Engine) Tasks(ctx context.Context, v *base.Viewer, view, whose, after string, limit int) (*Tasks, error) {
	q, err := e.tasksQuery(ctx, v, view, whose)
	if err != nil {
		return nil, err
	}
	q.After, q.Limit = after, limit
	page, err := e.List(ctx, v, q)
	if err != nil {
		return nil, err
	}
	out := &Tasks{Page: *page}
	if view == "today" {
		total, err := e.Totals(ctx, v, q, nil, "")
		if err != nil {
			return nil, err
		}
		q.Filters = append(q.Filters, base.Filter{Field: "completed_at", Op: "not_blank", Value: nil})
		done, err := e.Totals(ctx, v, q, nil, "")
		if err != nil {
			return nil, err
		}
		out.Total, out.Done = &total.Count, &done.Count
	}
	return out, nil
}

func (e *Engine) tasksQuery(ctx context.Context, v *base.Viewer, view, whose string) (base.Query, error) {
	q := base.Query{Object: "task", Fields: TaskFields}
	if v == nil {
		return q, refuse(403, "Only someone signed in has tasks.")
	}
	zone, err := e.ZoneOf(ctx, v.ID)
	if err != nil {
		return q, err
	}
	now := e.Now().In(zone)
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, zone)
	today := start.Format(time.DateOnly)
	switch whose {
	case "", "mine":
		q.Scope = "mine"
	case "team":
		mates, err := e.teammates(ctx, v)
		if err != nil {
			return q, err
		}
		// Where a team of theirs may hold tasks, those it holds too, for one of them to take.
		if !slices.ContainsFunc(v.Teams, func(t int64) bool { return slices.Contains(e.Catalog().ByName["task"].Teams, t) }) {
			q.Filters = append(q.Filters, base.Filter{Field: "owner_id", Op: "in", Value: mates})
			break
		}
		for _, m := range mates {
			q.Crew = append(q.Crew, m.(int64))
		}
		q.Scope = "team"
	default:
		return q, refuse(400, "Tasks are mine or my team's: whose is mine or team.")
	}
	switch view {
	case "today":
		q.Filters, q.Sort = append(q.Filters, base.Filter{Op: "or", Value: []base.Filter{
			{Op: "and", Value: []base.Filter{{Field: "due_date", Op: "=", Value: today}, {Field: "completed_at", Op: "blank"}}},
			{Op: "and", Value: []base.Filter{{Field: "completed_at", Op: ">=", Value: start.UTC().Format(base.Stamp)}, {Field: "completed_at", Op: "<", Value: start.AddDate(0, 0, 1).UTC().Format(base.Stamp)}}}}}), []string{"subject"}
	case "overdue":
		q.Filters, q.Sort = append(q.Filters, base.Filter{Field: "due_date", Op: "<", Value: today}, base.Filter{Field: "completed_at", Op: "blank", Value: nil}), []string{"due_date"}
	case "upcoming":
		q.Filters, q.Sort = append(q.Filters, base.Filter{Field: "due_date", Op: ">", Value: today}, base.Filter{Field: "completed_at", Op: "blank", Value: nil}), []string{"due_date"}
	case "done":
		q.Filters, q.Sort = append(q.Filters, base.Filter{Field: "completed_at", Op: "not_blank", Value: nil}), []string{"-completed_at"}
	default:
		return q, refuse(400, "A view of tasks is today, overdue, upcoming or done.")
	}
	return q, nil
}

// teammates are the viewer and everyone in a team with them.
func (e *Engine) teammates(ctx context.Context, v *base.Viewer) ([]any, error) {
	mates := []any{v.ID}
	err := base.Each(ctx, e.DB(), fmt.Sprintf(`SELECT DISTINCT user_id FROM _user_group WHERE group_id IN (%s) AND user_id <> ?`, base.Ints(append([]int64{0}, v.Teams...))), []any{v.ID}, func(rows *sql.Rows) error {
		var id int64
		err := rows.Scan(&id)
		mates = append(mates, id)
		return err
	})
	return mates, err
}

// EventFields are what the calendar gives for each event.
var EventFields = []string{"subject", "type", "start_at", "end_at", "is_all_day", "location", "meeting_url", "who_id", "what_id", "account_id", "owner_id", "show_as", "is_private"}

// longest is how long before a range an event may start and still be in it: one that runs
// longer shows only from the day it starts.
const longest = 31

// calendarQuery is the list read of a calendar, and the span it shows: from and to, and the
// same as days for all-day events.
func (e *Engine) calendarQuery(ctx context.Context, v *base.Viewer, view, date, whose string) (base.Query, [4]time.Time, error) {
	var span [4]time.Time
	if v == nil {
		return base.Query{}, span, refuse(403, "Only someone signed in has a calendar.")
	}
	zone, err := e.ZoneOf(ctx, v.ID)
	if err != nil {
		return base.Query{}, span, err
	}
	day := e.Now().In(zone)
	if date != "" {
		if day, err = time.ParseInLocation(time.DateOnly, date, zone); err != nil {
			return base.Query{}, span, refuse(400, "A calendar's date is a day like 2026-12-05.")
		}
	}
	day = time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, zone)
	from, to := day, day.AddDate(0, 0, 1)
	switch view {
	case "", "day":
	case "week":
		from = day.AddDate(0, 0, -int(day.Weekday()))
		to = from.AddDate(0, 0, 7)
	case "month":
		first := day.AddDate(0, 0, 1-day.Day())
		last := first.AddDate(0, 1, -1)
		from, to = first.AddDate(0, 0, -int(first.Weekday())), last.AddDate(0, 0, 7-int(last.Weekday()))
	default:
		return base.Query{}, span, refuse(400, "A calendar shows a day, a week or a month.")
	}
	// An all-day event's times are midnights in UTC that mean days: its first and its last.
	days := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }
	dayFrom, dayTo := days(from), days(to)
	start, end := from.UTC(), to.UTC()
	if dayFrom.Before(start) {
		start = dayFrom
	}
	if dayTo.After(end) {
		end = dayTo
	}
	q := base.Query{Object: "event", Fields: EventFields, Sort: []string{"start_at"}, Limit: 200, Busy: true, Filters: []base.Filter{
		{Field: "start_at", Op: ">=", Value: start.AddDate(0, 0, -longest).Format(base.Stamp)},
		{Field: "start_at", Op: "<", Value: end.Format(base.Stamp)},
		{Field: "end_at", Op: ">=", Value: start.Format(base.Stamp)},
	}}
	if whose == "team" {
		mates, err := e.teammates(ctx, v)
		if err != nil {
			return base.Query{}, span, err
		}
		q.Filters = append(q.Filters, base.Filter{Field: "owner_id", Op: "in", Value: mates})
	} else if whose == "" || whose == "mine" {
		q.Scope = "mine"
	} else {
		return base.Query{}, span, refuse(400, "A calendar is mine or my team's: whose is mine or team.")
	}
	return q, [4]time.Time{from, to, dayFrom, dayTo}, nil
}

// Calendar is the events of a day, a week (Sunday to Saturday) or a month's grid of whole
// weeks, about date, in the viewer's time zone: theirs, or with team those of everyone in
// their teams. One list read, up to 200 events, then the next. An all-day event is days, not
// times. Another person's private event says only that the time is taken.
func (e *Engine) Calendar(ctx context.Context, v *base.Viewer, view, date, whose, after string) (*base.Page, error) {
	q, span, err := e.calendarQuery(ctx, v, view, date, whose)
	if err != nil {
		return nil, err
	}
	q.After = after
	from, to, dayFrom, dayTo := span[0], span[1], span[2], span[3]
	page, err := e.List(ctx, v, q)
	if err != nil {
		return nil, err
	}
	shown := page.Records[:0]
	for _, ev := range page.Records {
		start, _ := time.Parse(base.Stamp, base.Str(ev["start_at"]))
		end, _ := time.Parse(base.Stamp, base.Str(ev["end_at"]))
		if ev["is_all_day"] == true && (!start.Before(dayTo) || end.Before(dayFrom)) || ev["is_all_day"] != true && (!start.Before(to) || !end.After(from)) {
			continue
		}
		if ev["is_private"] == true && ev["owner_id"] != v.Self() {
			for _, k := range []string{"type", "location", "meeting_url", "who_id", "who_id.name", "who_id.object", "what_id", "what_id.name", "what_id.object", "account_id", "account_id.name"} {
				delete(ev, k)
			}
			ev["subject"] = "Busy"
		}
		shown = append(shown, ev)
	}
	page.Records = shown
	return page, nil
}

// Attendee is someone asked to an event: a colleague, a lead or contact, or an address.
type Attendee struct {
	Endpoint int64  `json:"endpoint_id"`
	Address  string `json:"address"`
	Name     string `json:"name"`
	Person   any    `json:"person_id"`
	User     any    `json:"user_id"`
	Response string `json:"response"`
}

// Attendees are who is asked to an event the viewer may read. A lead or contact they may
// not read is there without a name.
func (e *Engine) Attendees(ctx context.Context, v *base.Viewer, event int64) ([]Attendee, error) {
	if _, err := e.Get(ctx, v, "event", event, []string{"id"}); err != nil {
		return nil, err
	}
	c := e.Catalog()
	s := e.Select(c, v, c.ByName["record"], false)
	may := s.Test(c.ByName["person"], "pr", false)
	if may == "" {
		may = "1"
	}
	out := []Attendee{}
	err := base.Each(ctx, e.DB(), fmt.Sprintf(`SELECT a.endpoint_id, p.address, p.person_id, p.user_id, a.response,
		coalesce(CASE WHEN p.user_id IS NOT NULL THEN u.name WHEN p.person_id IS NULL THEN p.name WHEN (%s) IS 1 THEN pr.name END, '')
		FROM event_attendee a JOIN endpoint p ON p.id = a.endpoint_id LEFT JOIN _user u ON u.id = p.user_id LEFT JOIN record pr ON pr.id = p.person_id AND pr.deleted_at IS NULL
		WHERE a.event_id = ? ORDER BY a.endpoint_id`, may), append([]any{event}, e.Params(c, v)...), func(rows *sql.Rows) error {
		var a Attendee
		err := rows.Scan(&a.Endpoint, &a.Address, &a.Person, &a.User, &a.Response, &a.Name)
		if a.Name == "" && a.Person != nil {
			a.Address, a.Person = "", nil
		}
		out = append(out, a)
		return err
	})
	return out, err
}

// Invite sets who is asked to an event the viewer may change: colleagues by their number,
// and leads and contacts they may read, each by their address. Who was asked and is no
// longer is taken off.
func (e *Engine) Invite(ctx context.Context, v *base.Viewer, event int64, users, people []int64) error {
	if len(users)+len(people) > 100 {
		return refuse(400, "Ask 100 people at most.")
	}
	return e.write(ctx, v, func(w *work) error {
		if _, _, err := w.Mine("event", event); err != nil {
			return err
		}
		keep := []int64{0}
		for _, u := range users {
			var email, name string
			if err := w.Tx.QueryRowContext(w.Ctx, `SELECT email, name FROM _user WHERE id = ? AND gone_at IS NULL AND email <> ''`, u).Scan(&email, &name); err != nil {
				return base.CmpErr(base.Ignore(err, sql.ErrNoRows), &base.Error{Status: 400, Fields: []base.FieldError{{Field: "users", Text: "Ask colleagues who may open the CRM."}}})
			}
			var id int64
			if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO endpoint (kind, address, name, user_id, created_at) VALUES ('email', ?, ?, ?, ?)
				ON CONFLICT (kind, address) DO UPDATE SET user_id = CASE WHEN endpoint.person_id IS NULL THEN excluded.user_id END RETURNING id`, strings.ToLower(email), name, u, w.Now).Scan(&id); err != nil {
				return err
			}
			keep = append(keep, id)
		}
		for _, p := range people {
			o, err := w.Readable(p)
			if err != nil {
				return err
			}
			if o.Table != "person" {
				return &base.Error{Status: 400, Fields: []base.FieldError{{Field: "people", Text: "Ask leads and contacts."}}}
			}
			row, err := w.Row(o, p, "")
			if err != nil {
				return err
			}
			id, err := w.endpoint(p, row)
			if err != nil {
				return err
			}
			if id == 0 {
				return &base.Error{Status: 400, Fields: []base.FieldError{{Field: "people", Text: base.Str(row["_name"]) + " has no email or phone to be asked at."}}}
			}
			keep = append(keep, id)
		}
		if err := w.Exec(fmt.Sprintf(`DELETE FROM event_attendee WHERE event_id = ? AND endpoint_id NOT IN (%s)`, base.Ints(keep)), event); err != nil {
			return err
		}
		for _, id := range keep[1:] {
			if err := w.Exec(`INSERT INTO event_attendee (event_id, endpoint_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, event, id); err != nil {
				return err
			}
		}
		w.Events = append(w.Events, base.Event{Object: "event", ID: event})
		return nil
	})
}

// dueSQL finds the tasks that came due: by their reminders, and by their days.
const dueSQL = `SELECT t.id, r.owner_id, 'task:' || t.id || ':' || t.reminder_at, '' FROM task t JOIN record r ON r.id = t.id
		WHERE t.completed_at IS NULL AND t.reminder_at IS NOT NULL AND t.reminder_at > ? AND t.reminder_at <= ? AND r.deleted_at IS NULL AND r.owner_id IS NOT NULL
		UNION ALL SELECT t.id, r.owner_id, 'task:' || t.id || ':' || t.due_date, t.due_date FROM task t JOIN record r ON r.id = t.id
		WHERE t.completed_at IS NULL AND t.due_date BETWEEN ? AND ? AND t.reminder_at IS NULL AND r.deleted_at IS NULL AND r.owner_id IS NOT NULL`

// due tells people of what came due since it last ran, every five minutes: a task's
// reminder, or where it has none, the day it is due beginning in its assignee's time zone;
// and what an event that has just passed was about was last touched then.
func (e *Engine) due(ctx context.Context, j *base.Job) error {
	now := e.Now().UTC()
	last := time.Unix(j.Progress["at"], 0).UTC()
	if j.Progress["at"] == 0 {
		last = now.Add(-24 * time.Hour)
	}
	type due struct {
		task, owner int64
		once, day   string
	}
	var found []due
	err := base.Each(ctx, e.DB(), dueSQL,
		[]any{last.Format(base.Stamp), now.Format(base.Stamp), now.AddDate(0, 0, -1).Format(time.DateOnly), now.AddDate(0, 0, 1).Format(time.DateOnly)}, func(rows *sql.Rows) error {
			var d due
			err := rows.Scan(&d.task, &d.owner, &d.once, &d.day)
			found = append(found, d)
			return err
		})
	if err != nil {
		return err
	}
	err = e.write(ctx, nil, func(w *work) error {
		for _, d := range found {
			if d.day != "" {
				zone, err := e.ZoneOf(ctx, d.owner)
				if err != nil {
					return err
				}
				if d.day > now.In(zone).Format(time.DateOnly) {
					continue
				}
			}
			if err := w.Notify(d.owner, "task_due", d.task, d.once); err != nil {
				return err
			}
		}
		for _, about := range []string{"what_id", "who_id", "account_id"} {
			if err := w.Exec(fmt.Sprintf(`UPDATE record SET last_activity_at = x.end_at FROM (SELECT ev.%[1]s AS id, max(ev.end_at) AS end_at FROM event ev
				WHERE ev.start_at BETWEEN ?1 AND ?3 AND ev.end_at > ?2 AND ev.end_at <= ?3 AND ev.%[1]s IS NOT NULL GROUP BY ev.%[1]s) x
				WHERE record.id = x.id AND (record.last_activity_at IS NULL OR record.last_activity_at < x.end_at)`, about),
				last.AddDate(0, 0, -longest).Format(base.Stamp), last.Format(base.Stamp), now.Format(base.Stamp)); err != nil {
				return err
			}
		}
		return nil
	})
	j.Progress["at"], j.Next = now.Unix(), e.Now().Add(5*time.Minute)
	return err
}
