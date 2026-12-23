package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	base "github.com/llocal-app/crm/base/engine"
)

// Sequences: steps of mail and tasks with waits, run for each person enrolled from their
// enroller's own mailbox, spaced, inside sending hours, up to a day's number per mailbox. A
// reply, a bounce, a booked meeting or an unsubscribe stops it. Every mail carries a link to
// unsubscribe. It is not a newsletter tool: it enrols a few hundred people at a time at most.

// enrolMost is the most people enrolled in one go.
const enrolMost = 250

// SequenceStep is one step: mail from a template, or a task; each waits its days after the
// step before.
type SequenceStep struct {
	ID       int64   `json:"id"`
	Kind     string  `json:"kind"` // mail or task
	WaitDays int     `json:"wait_days"`
	Template *int64  `json:"email_template_id"`
	IsReply  bool    `json:"is_reply"` // mail: in the thread of the mail before
	Task     *string `json:"task_subject"`
	TaskType *string `json:"task_type"` // task: the kind of task it makes, a value of the task's Type (Call, Email, Meeting, Other)
	// The report: mail gone (a count that never goes down), of it what a practice mailbox kept
	// and sent to nobody, mail still waiting to go, replied to and leading to a booked meeting, at this step.
	Sent     int `json:"sent"`
	Practice int `json:"practice"`
	Waiting  int `json:"waiting"`
	Replied  int `json:"replied"`
	Booked   int `json:"booked"`
}

// Sequence is a sequence with its steps, and how many people are in it now.
type Sequence struct {
	ID         int64          `json:"id"`
	Name       string         `json:"name"`
	User       *int64         `json:"user_id"`
	SendDays   string         `json:"send_days"`
	FromMinute int            `json:"from_minute"`
	ToMinute   int            `json:"to_minute"`
	Active     bool           `json:"is_active"`
	Steps      []SequenceStep `json:"steps"`
	Enrolled   int            `json:"active_enrolments"`
	Stopped    map[string]int `json:"stopped"` // by why: replied, bounced, booked, unsubscribed, by_hand, support_mailbox
	// Among are the people asked about who are in it now.
	Among []Among `json:"among,omitempty"`
}

// mayEnrol says the viewer makes and runs sequences: whoever makes leads or contacts.
func (e *Engine) mayEnrol(v *base.Viewer) error {
	c := e.Catalog()
	if v == nil || v.ID == 0 || !e.Access.May(v, c.ByName["lead"], "create") && !e.Access.May(v, c.ByName["contact"], "create") {
		return refuse(403, "Only someone who makes leads or contacts uses sequences.")
	}
	return nil
}

// Among is one of the people asked about who is in a sequence now, and how many of its steps
// are done for them.
type Among struct {
	ID   int64 `json:"id"`
	Done int   `json:"steps_done"`
}

// Sequences are every sequence, with its steps and their reports; and, of the leads and
// contacts named in people that the viewer may read, who is in each now.
func (e *Engine) Sequences(ctx context.Context, v *base.Viewer, people ...int64) ([]Sequence, error) {
	if err := e.mayEnrol(v); err != nil {
		return nil, err
	}
	var readable []int64
	for _, id := range people[:min(len(people), enrolMost)] {
		for _, o := range []string{"lead", "contact"} {
			if _, err := e.Get(ctx, v, o, id, []string{"id"}); err == nil {
				readable = append(readable, id)
				break
			}
		}
	}
	among := map[int64][]Among{}
	if err := base.Each(ctx, e.DB(), `SELECT n.sequence_id, n.person_id, (SELECT count(*) FROM enrolment_step x WHERE x.enrolment_id = n.id) FROM enrolment n
		WHERE n.state = 'active' AND n.person_id IN (SELECT value FROM json_each(?)) ORDER BY n.id`, []any{jsonInts(readable)}, func(rows *sql.Rows) error {
		var sequence int64
		var a Among
		err := rows.Scan(&sequence, &a.ID, &a.Done)
		among[sequence] = append(among[sequence], a)
		return err
	}); err != nil {
		return nil, err
	}
	out := []Sequence{}
	if err := base.Each(ctx, e.DB(), `SELECT s.id, s.name, s.user_id, s.send_days, s.from_minute, s.to_minute, s.is_active, (SELECT count(*) FROM enrolment n WHERE n.sequence_id = s.id AND n.state = 'active')
		FROM sequence s ORDER BY s.name COLLATE NOCASE`, nil, func(rows *sql.Rows) error {
		var s Sequence
		err := rows.Scan(&s.ID, &s.Name, &s.User, &s.SendDays, &s.FromMinute, &s.ToMinute, &s.Active, &s.Enrolled)
		s.Steps, s.Stopped, s.Among = []SequenceStep{}, map[string]int{}, among[s.ID]
		out = append(out, s)
		return err
	}); err != nil {
		return nil, err
	}
	for i := range out {
		s := &out[i]
		// Mail counts as sent once it went, never while it waits: a stop takes back only what waits.
		if err := base.Each(ctx, e.DB(), `SELECT t.id, t.kind, t.wait_days, t.email_template_id, t.is_reply, t.task_subject, t.task_type,
			(SELECT count(*) FROM enrolment_step x WHERE x.sequence_step_id = t.id AND (x.item_id IS NULL AND x.task_id IS NOT NULL OR x.item_id IS NOT NULL
				AND NOT EXISTS (SELECT 1 FROM outbox o WHERE o.item_id = x.item_id AND o.state <> 'sent'))),
			(SELECT count(*) FROM enrolment_step x JOIN outbox o ON o.item_id = x.item_id JOIN mailbox m ON m.id = o.mailbox_id JOIN connection n ON n.id = m.connection_id
				JOIN integration g ON g.id = n.integration_id WHERE x.sequence_step_id = t.id AND o.state = 'sent' AND g.kind = 'standin'),
			(SELECT count(*) FROM enrolment_step x JOIN outbox o ON o.item_id = x.item_id WHERE x.sequence_step_id = t.id AND o.state = 'waiting'),
			(SELECT count(*) FROM enrolment_step x WHERE x.sequence_step_id = t.id AND x.outcome = 'replied'),
			(SELECT count(*) FROM enrolment_step x WHERE x.sequence_step_id = t.id AND x.outcome = 'booked')
			FROM sequence_step t WHERE t.sequence_id = ? ORDER BY t.position`, []any{s.ID}, func(rows *sql.Rows) error {
			var t SequenceStep
			err := rows.Scan(&t.ID, &t.Kind, &t.WaitDays, &t.Template, &t.IsReply, &t.Task, &t.TaskType, &t.Sent, &t.Practice, &t.Waiting, &t.Replied, &t.Booked)
			s.Steps = append(s.Steps, t)
			return err
		}); err != nil {
			return nil, err
		}
		if err := base.Each(ctx, e.DB(), `SELECT stop_reason, count(*) FROM enrolment WHERE sequence_id = ? AND state = 'stopped' GROUP BY stop_reason`, []any{s.ID}, func(rows *sql.Rows) error {
			var why string
			var n int
			err := rows.Scan(&why, &n)
			s.Stopped[why] = n
			return err
		}); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Sending is the days (digits, 0 Sunday) and hours a sequence sends in.
type Sending struct {
	Days string `json:"send_days"`
	From int    `json:"from_minute"`
	To   int    `json:"to_minute"`
}

// Sends is when a new sequence sends unless its owner says otherwise: on the company's working
// days, from its earliest start to its latest end, so nobody is written to at night or at the
// weekend; Monday to Friday, 8 to 5, for a company that keeps no hours.
func (e *Engine) Sends(ctx context.Context) (Sending, error) {
	out := Sending{From: 1440}
	err := base.Each(ctx, e.DB(), `SELECT weekday, min(from_minute), max(to_minute) FROM business_hours_interval WHERE business_hours_id = (SELECT business_hours_id FROM company)
		GROUP BY weekday ORDER BY weekday`, nil, func(rows *sql.Rows) error {
		var day, from, to int
		err := rows.Scan(&day, &from, &to)
		out.Days, out.From, out.To = out.Days+strconv.Itoa(day), min(out.From, from), max(out.To, to)
		return err
	})
	if out.Days == "" {
		out = Sending{"12345", 480, 1020}
	}
	return out, err
}

// SaveSequence makes a sequence, or changes one: its name, sending days and hours, and its
// steps in order, each kept where it stands so its report stays with it.
func (e *Engine) SaveSequence(ctx context.Context, v *base.Viewer, s Sequence) (int64, error) {
	if err := e.mayEnrol(v); err != nil {
		return 0, err
	}
	var bad []base.FieldError
	if s.Name = strings.TrimSpace(s.Name); s.Name == "" || len(s.Name) > 120 {
		bad = append(bad, base.FieldError{Field: "name", Text: "A sequence needs a name, of 120 characters at most."})
	}
	s.SendDays = cmp.Or(s.SendDays, "12345")
	if strings.Trim(s.SendDays, "0123456") != "" || len(s.SendDays) > 7 || s.FromMinute < 0 || s.ToMinute > 1440 || s.FromMinute >= s.ToMinute {
		bad = append(bad, base.FieldError{Field: "send_days", Text: "Sending days are digits 0 (Sunday) to 6, and sending hours start before they end."})
	}
	if len(s.Steps) == 0 || len(s.Steps) > 20 {
		bad = append(bad, base.FieldError{Field: "steps", Text: "A sequence has one to twenty steps."})
	}
	for i, t := range s.Steps {
		switch {
		case t.Kind == "mail" && t.Template == nil, t.Kind == "task" && (t.Task == nil || strings.TrimSpace(*t.Task) == ""), t.Kind != "mail" && t.Kind != "task":
			bad = append(bad, base.FieldError{Field: fmt.Sprintf("steps.%d", i), Text: "Each step is mail from a template, or a task with a subject."})
		case t.WaitDays < 0 || t.WaitDays > 90:
			bad = append(bad, base.FieldError{Field: fmt.Sprintf("steps.%d", i), Text: "A step waits 0 to 90 days."})
		case t.Kind == "task" && t.TaskType != nil && !slices.ContainsFunc(taskTypes(e.Catalog()), func(v string) bool { return v == *t.TaskType }):
			bad = append(bad, base.FieldError{Field: fmt.Sprintf("steps.%d", i), Text: "A task's kind is one of the task's Types."})
		}
		if t.Kind != "task" {
			s.Steps[i].TaskType = nil
		}
	}
	if len(bad) > 0 {
		return 0, &base.Error{Status: 400, Fields: bad}
	}
	id := s.ID
	err := e.write(ctx, v, func(w *work) error {
		for i, t := range s.Steps {
			if t.Template != nil {
				if err := w.e.Exists(w.Ctx, w.Tx, `SELECT 1 FROM email_template WHERE id = ? AND (user_id = ? OR user_id IS NULL OR folder_id IS NOT NULL)`, *t.Template, v.ID); err != nil {
					return &base.Error{Status: 400, Fields: []base.FieldError{{Field: fmt.Sprintf("steps.%d", i), Text: "Pick one of your templates or a shared one."}}}
				}
			}
		}
		var err error
		if id == 0 {
			err = w.Tx.QueryRowContext(w.Ctx, `INSERT INTO sequence (name, user_id, send_days, from_minute, to_minute, is_active, created_at) VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id`,
				s.Name, v.ID, s.SendDays, s.FromMinute, s.ToMinute, s.Active, w.Now).Scan(&id)
		} else {
			var res sql.Result
			if res, err = w.Tx.ExecContext(w.Ctx, `UPDATE sequence SET name = ?, send_days = ?, from_minute = ?, to_minute = ?, is_active = ? WHERE id = ? AND (user_id = ? OR ?)`,
				s.Name, s.SendDays, s.FromMinute, s.ToMinute, s.Active, id, v.ID, v.Admin); err == nil {
				if n, _ := res.RowsAffected(); n == 0 {
					return refuse(404, "There's no such sequence of yours.")
				}
			}
		}
		if err != nil && strings.Contains(err.Error(), "UNIQUE") {
			return &base.Error{Status: 400, Fields: []base.FieldError{{Field: "name", Text: "Another sequence has this name."}}}
		} else if err != nil {
			return err
		}
		if err := w.Exec(`UPDATE sequence_step SET position = -position - 1 WHERE sequence_id = ?`, id); err != nil {
			return err
		}
		// A step that was there keeps its row, and so its report; one beyond them is new.
		for i, t := range s.Steps {
			res, err := w.Tx.ExecContext(w.Ctx, `UPDATE sequence_step SET position = ?2, kind = ?3, wait_days = ?4, email_template_id = ?5, is_reply = ?6, task_subject = ?7, task_type = ?8 WHERE sequence_id = ?1 AND position = -?2 - 1`,
				id, i, t.Kind, t.WaitDays, t.Template, t.IsReply, t.Task, t.TaskType)
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n > 0 {
				continue
			}
			if err := w.Exec(`INSERT INTO sequence_step (sequence_id, position, kind, wait_days, email_template_id, is_reply, task_subject, task_type) VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8)`,
				id, i, t.Kind, t.WaitDays, t.Template, t.IsReply, t.Task, t.TaskType); err != nil {
				return err
			}
		}
		return w.Exec(`DELETE FROM sequence_step WHERE sequence_id = ? AND position < 0`, id)
	})
	return id, err
}

// Enrolled is what an enrolment did: who is in now, and who was not put in and why.
type Enrolled struct {
	Enrolled int       `json:"enrolled"`
	Skipped  []Skipped `json:"skipped"`
}

type Skipped struct {
	ID  int64  `json:"id"`
	Why string `json:"why"`
}

// Enrol puts leads and contacts the viewer may read into a sequence, its mail to go from the
// viewer's own mailbox.
func (e *Engine) Enrol(ctx context.Context, v *base.Viewer, sequence int64, people []int64) (*Enrolled, error) {
	if err := e.mayEnrol(v); err != nil {
		return nil, err
	}
	if len(people) > enrolMost {
		return nil, refuse(400, "A sequence is for people you write to yourself, %d at a time at most: it isn't a newsletter tool, and mail to thousands from your own mailbox would harm its name with every mail system.", enrolMost)
	}
	var box int64
	if err := e.DB().QueryRowContext(ctx, `SELECT m.id FROM mailbox m JOIN connection n ON n.id = m.connection_id WHERE m.kind = 'personal' AND m.user_id = ? AND m.is_active = 1 AND n.state = 'connected'
		ORDER BY m.id LIMIT 1`, v.ID).Scan(&box); err == sql.ErrNoRows {
		return nil, refuse(409, "Connect your mailbox in Connections first: a sequence's mail goes from it.")
	} else if err != nil {
		return nil, err
	}
	var first sql.NullInt64
	var wait int
	var active bool
	if err := e.DB().QueryRowContext(ctx, `SELECT s.is_active, (SELECT id FROM sequence_step WHERE sequence_id = s.id ORDER BY position LIMIT 1), coalesce((SELECT wait_days FROM sequence_step WHERE sequence_id = s.id ORDER BY position LIMIT 1), 0)
		FROM sequence s WHERE s.id = ?`, sequence).Scan(&active, &first, &wait); err != nil {
		return nil, base.CmpErr(base.Ignore(err, sql.ErrNoRows), refuse(404, "There's no such sequence."))
	}
	if !active || !first.Valid {
		return nil, refuse(409, "This sequence is switched off or has no steps.")
	}
	out := &Enrolled{Skipped: []Skipped{}}
	for _, id := range people {
		why := ""
		var email sql.NullString
		var opted, bounced, in int
		err := e.DB().QueryRowContext(ctx, `SELECT p.email, p.has_opted_out_of_email, p.email_bounced_at IS NOT NULL, EXISTS (SELECT 1 FROM enrolment WHERE sequence_id = ? AND person_id = p.id AND state = 'active')
			FROM person p WHERE p.id = ?`, sequence, id).Scan(&email, &opted, &bounced, &in)
		readable := err == nil
		if readable {
			readable = false
			for _, o := range []string{"lead", "contact"} {
				if _, gerr := e.Get(ctx, v, o, id, []string{"id"}); gerr == nil {
					readable = true
				}
			}
		}
		switch {
		case err != nil && err != sql.ErrNoRows:
			return nil, err
		case !readable:
			why = "not a lead or contact of yours"
		case !email.Valid:
			why = "no email address"
		case opted == 1:
			why = "unsubscribed"
		case bounced == 1:
			why = "their address bounced"
		case in == 1:
			why = "already in this sequence"
		}
		if why != "" {
			out.Skipped = append(out.Skipped, Skipped{id, why})
			continue
		}
		if _, err := e.DB().ExecContext(ctx, `INSERT INTO enrolment (sequence_id, person_id, user_id, mailbox_id, next_step_id, next_at, enrolled_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			sequence, id, v.ID, box, first.Int64, e.Now().AddDate(0, 0, wait).UTC().Format(base.Stamp), e.Stamp()); err != nil {
			return nil, err
		}
		out.Enrolled++
	}
	e.Changed(base.Event{Object: "sequence", ID: 0})
	// A first step with no wait is due at once: the page's next request for due work takes it.
	return out, e.soon(ctx, "sequence", "")
}

// StopEnrolment takes a person out of a sequence by hand: the enroller's, or an Admin's.
func (e *Engine) StopEnrolment(ctx context.Context, v *base.Viewer, id int64) error {
	if err := e.mayEnrol(v); err != nil {
		return err
	}
	res, err := e.DB().ExecContext(ctx, `UPDATE enrolment SET state = 'stopped', stop_reason = 'by_hand', ended_at = ?, next_at = NULL WHERE id = ? AND state = 'active' AND (user_id = ? OR ?)`, e.Stamp(), id, v.ID, v.Admin)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return refuse(404, "There's no such enrolment of yours running.")
	}
	e.Changed(base.Event{Object: "sequence", ID: 0})
	return unqueue(ctx, e.DB(), id)
}

// Enrolment is one person in a sequence, as their record shows it.
type Enrolment struct {
	ID       int64   `json:"id"`
	Sequence string  `json:"sequence"`
	State    string  `json:"state"`
	Stop     *string `json:"stop_reason"`
	NextAt   *string `json:"next_at"`
	User     int64   `json:"user_id"`
	// Which sequence, and where in it: steps done, of how many.
	SequenceID int64 `json:"sequence_id"`
	Done       int   `json:"steps_done"`
	Steps      int   `json:"steps"`
	// Meeting is, where a booking stopped it, that meeting as it stands now: when, and whether it was cancelled since.
	Meeting json.RawMessage `json:"meeting,omitempty"`
	// Held is an enrolment that waits for its rep to send a prospecting agent's draft, its first step.
	Held bool `json:"held"`
}

// heldSQL says an enrolment n waits for its rep to send the draft that is its first step.
const heldSQL = `EXISTS (SELECT 1 FROM prospect x WHERE x.enrolment_id = n.id AND x.state = 'waiting')`

// bookedSQL is, for an enrolment n a booking stopped, the meeting that stopped it: its time,
// and whether it was cancelled since.
const bookedSQL = `CASE WHEN n.stop_reason = 'booked' THEN (SELECT json_object('start_at', x.start_at, 'cancelled', json(iif(r.deleted_at IS NULL, 'false', 'true'))) FROM event x JOIN record r ON r.id = x.id
	WHERE x.who_id = n.person_id AND x.booking_page_id IS NOT NULL AND r.created_at <= n.ended_at ORDER BY r.created_at DESC, x.id DESC LIMIT 1) END`

// Enrolments are the sequences a lead or contact the viewer may read is or was in.
func (e *Engine) Enrolments(ctx context.Context, v *base.Viewer, person int64) ([]Enrolment, error) {
	readable := false
	for _, o := range []string{"lead", "contact"} {
		if _, err := e.Get(ctx, v, o, person, []string{"id"}); err == nil {
			readable = true
		}
	}
	if !readable {
		return nil, refuse(404, "There's no such lead or contact.")
	}
	out := []Enrolment{}
	err := base.Each(ctx, e.DB(), `SELECT n.id, s.name, n.state, n.stop_reason, n.next_at, n.user_id, s.id, (SELECT count(*) FROM enrolment_step x WHERE x.enrolment_id = n.id),
		(SELECT count(*) FROM sequence_step t WHERE t.sequence_id = s.id), `+bookedSQL+`, `+heldSQL+` FROM enrolment n JOIN sequence s ON s.id = n.sequence_id WHERE n.person_id = ? ORDER BY n.state <> 'active', n.id DESC`,
		[]any{person}, func(rows *sql.Rows) error {
			var n Enrolment
			var meeting sql.NullString
			err := rows.Scan(&n.ID, &n.Sequence, &n.State, &n.Stop, &n.NextAt, &n.User, &n.SequenceID, &n.Done, &n.Steps, &meeting, &n.Held)
			if meeting.Valid {
				n.Meeting = json.RawMessage(meeting.String)
			}
			out = append(out, n)
			return err
		})
	return out, err
}

// Enrolee is one person in a sequence, as the sequence's own page shows them: how many of its
// steps are done for them, when the next is due, and why they stopped.
type Enrolee struct {
	ID       int64   `json:"id"`
	Person   int64   `json:"person_id"`
	Object   string  `json:"object"`
	Name     string  `json:"name"`
	State    string  `json:"state"` // active, finished, stopped
	Stop     *string `json:"stop_reason"`
	Done     int     `json:"steps_done"`
	NextAt   *string `json:"next_at"`
	Enrolled string  `json:"enrolled_at"`
	User     int64   `json:"user_id"`
	// Meeting is, where a booking stopped it, that meeting as it stands now.
	Meeting json.RawMessage `json:"meeting,omitempty"`
	Held    bool            `json:"held"`
}

// SequencePeople are who is and was in a sequence, the newest first: the leads and contacts
// the viewer may read, and how many more they may not.
func (e *Engine) SequencePeople(ctx context.Context, v *base.Viewer, sequence int64) (map[string]any, error) {
	if err := e.mayEnrol(v); err != nil {
		return nil, err
	}
	var all []Enrolee
	by := map[string][]any{}
	if err := base.Each(ctx, e.DB(), `SELECT n.id, n.person_id, o.name, n.state, n.stop_reason, (SELECT count(*) FROM enrolment_step x WHERE x.enrolment_id = n.id), n.next_at, n.enrolled_at, n.user_id, `+bookedSQL+`, `+heldSQL+`
		FROM enrolment n JOIN record pr ON pr.id = n.person_id JOIN _object o ON o.id = pr.object_id WHERE n.sequence_id = ? AND pr.deleted_at IS NULL ORDER BY n.id DESC LIMIT 500`, []any{sequence}, func(rows *sql.Rows) error {
		var n Enrolee
		var meeting sql.NullString
		err := rows.Scan(&n.ID, &n.Person, &n.Object, &n.State, &n.Stop, &n.Done, &n.NextAt, &n.Enrolled, &n.User, &meeting, &n.Held)
		if meeting.Valid {
			n.Meeting = json.RawMessage(meeting.String)
		}
		all = append(all, n)
		by[n.Object] = append(by[n.Object], n.Person)
		return err
	}); err != nil {
		return nil, err
	}
	names := map[int64]string{}
	for object, ids := range by {
		for at := 0; at < len(ids); at += 200 {
			page, err := e.List(ctx, v, base.Query{Object: object, Fields: []string{"name"}, Filters: []base.Filter{{Field: "id", Op: "in", Value: ids[at:min(at+200, len(ids))]}}, Limit: 200})
			if err != nil {
				return nil, err
			}
			for _, r := range page.Records {
				names[r["id"].(int64)] = base.Str(r["name"])
			}
		}
	}
	people := []Enrolee{}
	for _, n := range all {
		if name, ok := names[n.Person]; ok {
			n.Name = name
			people = append(people, n)
		}
	}
	return map[string]any{"people": people, "hidden": len(all) - len(people)}, nil
}

// stopFor stops every sequence a person is in, for a reason; a reply or a booking counts
// towards the step whose mail went last.
func (e *Engine) stopFor(ctx context.Context, person int64, why string, item int64) error {
	var ids []int64
	if err := base.Each(ctx, e.DB(), `SELECT id FROM enrolment WHERE person_id = ? AND state = 'active'`, []any{person}, func(rows *sql.Rows) error {
		var id int64
		err := rows.Scan(&id)
		ids = append(ids, id)
		return err
	}); err != nil || len(ids) == 0 {
		return err
	}
	for _, id := range ids {
		if _, err := e.DB().ExecContext(ctx, `UPDATE enrolment SET state = 'stopped', stop_reason = ?, ended_at = ?, next_at = NULL WHERE id = ?`, why, e.Stamp(), id); err != nil {
			return err
		}
		if err := unqueue(ctx, e.DB(), id); err != nil {
			return err
		}
		if why == "replied" || why == "booked" {
			if _, err := e.DB().ExecContext(ctx, `UPDATE enrolment_step SET outcome = ? WHERE enrolment_id = ?2 AND sequence_step_id = (SELECT sequence_step_id FROM enrolment_step
				WHERE enrolment_id = ?2 AND item_id IS NOT NULL ORDER BY done_at DESC LIMIT 1)`, why, id); err != nil {
				return err
			}
		}
	}
	e.Changed(base.Event{Object: "sequence", ID: 0})
	return nil
}

// stopFrom stops every sequence still sending from a mailbox that is now a support one: the ones
// under way, and the ones at their end whose last mail has not gone.
func (w *work) stopFrom(mailbox int64) error {
	var ids []int64
	if err := base.Each(w.Ctx, w.Tx, `SELECT n.id FROM enrolment n WHERE n.mailbox_id = ? AND (n.state = 'active' OR EXISTS (SELECT 1 FROM outbox WHERE enrolment_id = n.id AND state = 'waiting'))`,
		[]any{mailbox}, func(rows *sql.Rows) error {
			var id int64
			err := rows.Scan(&id)
			ids = append(ids, id)
			return err
		}); err != nil {
		return err
	}
	for _, id := range ids {
		if err := w.Exec(`UPDATE enrolment SET state = 'stopped', stop_reason = 'support_mailbox', ended_at = ?, next_at = NULL WHERE id = ? AND state <> 'stopped'`, w.Now, id); err != nil {
			return err
		}
		if err := unqueue(w.Ctx, w.Tx, id); err != nil {
			return err
		}
	}
	w.Events = append(w.Events, base.Event{Object: "sequence", ID: 0})
	return nil
}

// taskTypes are the values a task's Type may hold, as the catalog has them now.
func taskTypes(c *base.Catalog) []string {
	o, err := c.Object("task")
	if err != nil {
		return nil
	}
	f := o.Field("type")
	if f == nil {
		return nil
	}
	var out []string
	for _, v := range f.Values {
		out = append(out, v.Value)
	}
	return out
}

// unqueue takes back a stopped enrolment's mail that has not gone: out of the outbox, off the
// timeline, and out of its step's report, so nothing says it was sent.
func unqueue(ctx context.Context, q base.Queryer, enrolment int64) error {
	_, err := q.ExecContext(ctx, `DELETE FROM enrolment_step WHERE enrolment_id = ?1 AND item_id IN (SELECT item_id FROM outbox WHERE enrolment_id = ?1 AND state = 'waiting');
		UPDATE conversation SET item_count = item_count - (SELECT count(*) FROM outbox o JOIN item i ON i.id = o.item_id WHERE o.enrolment_id = ?1 AND o.state = 'waiting' AND i.conversation_id = conversation.id)
			WHERE id IN (SELECT i.conversation_id FROM outbox o JOIN item i ON i.id = o.item_id WHERE o.enrolment_id = ?1 AND o.state = 'waiting');
		DELETE FROM item WHERE id IN (SELECT item_id FROM outbox WHERE enrolment_id = ?1 AND state = 'waiting');
		DELETE FROM outbox WHERE enrolment_id = ?1 AND state = 'waiting'`, enrolment)
	return err
}

// sequenceDay is when today began for a sender, in their own time zone: what a mailbox's
// number of sequence mail a day is counted from.
func (e *Engine) sequenceDay(ctx context.Context, user *int64) (string, error) {
	var id int64
	if user != nil {
		id = *user
	}
	zone, err := e.ZoneOf(ctx, id)
	if err != nil {
		return "", err
	}
	now := e.Now().In(zone)
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, zone).UTC().Format(base.Stamp), nil
}

// unsubscribeLink is the link a sequence's mail carries, naming its person, signed.
func (e *Engine) unsubscribeLink(ctx context.Context, enrolment int64) (string, error) {
	var person int64
	if err := e.DB().QueryRowContext(ctx, `SELECT person_id FROM enrolment WHERE id = ?`, enrolment).Scan(&person); err != nil {
		return "", err
	}
	token, err := e.sign("unsubscribe", person)
	return strings.TrimSuffix(e.URL, "/") + "/unsubscribe/" + token, err
}

// Unsubscribe is a person's click on the link in a sequence's mail: no more mail from any
// sequence. It answers whether the link was good; it says nothing of whose it is.
func (e *Engine) Unsubscribe(ctx context.Context, token string) (bool, error) {
	person := e.signed("unsubscribe", token)
	if person == 0 {
		return false, nil
	}
	var object string
	if err := e.DB().QueryRowContext(ctx, `SELECT o.name FROM record r JOIN _object o ON o.id = r.object_id WHERE r.id = ? AND r.deleted_at IS NULL`, person).Scan(&object); err == sql.ErrNoRows {
		return true, nil
	} else if err != nil {
		return false, err
	}
	if err := e.write(ctx, &base.Viewer{Admin: true, Through: "unsubscribe"}, func(w *work) error {
		return w.Update(object, person, map[string]any{"has_opted_out_of_email": true}, nil)
	}); err != nil {
		return false, err
	}
	return true, e.stopFor(ctx, person, "unsubscribed", 0)
}

// Unsubscriber is the address a signed link's mail went to, with all but the first letter of
// its name hidden, so its reader can tell it is theirs; "" for a link the CRM never signed.
func (e *Engine) Unsubscriber(ctx context.Context, token string) (string, error) {
	person := e.signed("unsubscribe", token)
	if person == 0 {
		return "", nil
	}
	var email string
	if err := base.Ignore(e.DB().QueryRowContext(ctx, `SELECT coalesce(email, '') FROM person WHERE id = ?`, person).Scan(&email), sql.ErrNoRows); err != nil {
		return "", err
	}
	name, domain, ok := strings.Cut(email, "@")
	if !ok || name == "" {
		return "", nil
	}
	first, _ := utf8.DecodeRuneInString(name)
	return string(first) + "•••@" + domain, nil
}

// runSequences does each enrolment's due step: mail inside its sending hours and its
// mailbox's day's number, spaced two minutes apart; a task at once. It comes back in a minute.
func (e *Engine) runSequences(ctx context.Context, j *base.Job) error {
	j.Next = e.Now().Add(time.Minute)
	type due struct {
		id, person, user, step, sequence int64
		box                              sql.NullInt64
	}
	var all []due
	if err := base.Each(ctx, e.DB(), `SELECT n.id, n.person_id, n.user_id, n.next_step_id, n.sequence_id, n.mailbox_id FROM enrolment n JOIN sequence s ON s.id = n.sequence_id
		WHERE n.state = 'active' AND n.next_at <= ? AND s.is_active = 1 ORDER BY n.next_at, n.id LIMIT 50`, []any{e.Stamp()}, func(rows *sql.Rows) error {
		var d due
		err := rows.Scan(&d.id, &d.person, &d.user, &d.step, &d.sequence, &d.box)
		all = append(all, d)
		return err
	}); err != nil {
		return err
	}
	until := time.Now().Add(base.Slice)
	for _, d := range all {
		if !time.Now().Before(until) {
			j.Next = e.Now()
			return nil
		}
		if err := e.sequenceStep(ctx, d.id, d.person, d.user, d.step, d.sequence, d.box); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) sequenceStep(ctx context.Context, enrolment, person, user, step, sequence int64, box sql.NullInt64) error {
	var kind string
	var template sql.NullInt64
	var reply bool
	var task, taskType sql.NullString
	var position int
	var days string
	var from, to int
	if err := e.DB().QueryRowContext(ctx, `SELECT t.kind, t.email_template_id, t.is_reply, t.task_subject, t.task_type, t.position, s.send_days, s.from_minute, s.to_minute FROM sequence_step t
		JOIN sequence s ON s.id = t.sequence_id WHERE t.id = ?`, step).Scan(&kind, &template, &reply, &task, &taskType, &position, &days, &from, &to); err != nil {
		return err
	}
	zone, err := e.ZoneOf(ctx, user)
	if err != nil {
		return err
	}
	who, err := e.People(ctx, user)
	if err != nil || who == nil {
		_, err := e.DB().ExecContext(ctx, `UPDATE enrolment SET state = 'stopped', stop_reason = 'by_hand', ended_at = ?, next_at = NULL WHERE id = ?`, e.Stamp(), enrolment)
		return err
	}
	var sendAt time.Time
	var opted int
	if err := e.DB().QueryRowContext(ctx, `SELECT has_opted_out_of_email FROM person WHERE id = ?`, person).Scan(&opted); err != nil {
		return err
	}
	if opted == 1 {
		return e.stopFor(ctx, person, "unsubscribed", 0)
	}
	if kind == "mail" {
		now := e.Now().In(zone)
		window := func(t time.Time) time.Time {
			for n := 0; n < 8; n++ {
				day := time.Date(t.Year(), t.Month(), t.Day()+n, 0, 0, 0, 0, zone)
				open, shut := day.Add(time.Duration(from)*time.Minute), day.Add(time.Duration(to)*time.Minute)
				if strings.ContainsRune(days, rune('0'+int(day.Weekday()))) && t.Before(shut) {
					if t.Before(open) {
						return open
					}
					return t
				}
			}
			return t.AddDate(0, 0, 7)
		}
		if at := window(now); at.After(now) {
			_, err := e.DB().ExecContext(ctx, `UPDATE enrolment SET next_at = ? WHERE id = ?`, at.UTC().Format(base.Stamp), enrolment)
			return err
		}
		var sent, limit int
		var last sql.NullString
		dayStart, err := e.sequenceDay(ctx, &user)
		if err != nil {
			return err
		}
		if err := e.DB().QueryRowContext(ctx, `SELECT (SELECT count(*) FROM outbox WHERE purpose = 'sequence' AND mailbox_id = ?1 AND created_at >= ?2),
			coalesce((SELECT daily_limit FROM mailbox WHERE id = ?1), (SELECT sequence_daily_limit FROM company)), (SELECT max(send_at) FROM outbox WHERE purpose = 'sequence' AND mailbox_id = ?1)`,
			box, dayStart).Scan(&sent, &limit, &last); err != nil {
			return err
		}
		if sent >= limit {
			_, err := e.DB().ExecContext(ctx, `UPDATE enrolment SET next_at = ? WHERE id = ?`, window(time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, zone)).UTC().Format(base.Stamp), enrolment)
			return err
		}
		sendAt = e.Now()
		if last.Valid && instant(last.String).Add(2*time.Minute).After(sendAt) {
			sendAt = instant(last.String).Add(2 * time.Minute)
		}
	}
	var next sql.NullInt64
	var wait int
	if err := base.Ignore(e.DB().QueryRowContext(ctx, `SELECT id, wait_days FROM sequence_step WHERE sequence_id = ? AND position > ? ORDER BY position LIMIT 1`, sequence, position).Scan(&next, &wait), sql.ErrNoRows); err != nil {
		return err
	}
	var draft *Drafted
	if kind == "mail" {
		d := Draft{Record: person, Object: e.objectOf(ctx, person), Template: &template.Int64, Person: person}
		// An enrolment a prospecting agent's draft held sends that draft first, as its rep sent it.
		if err := e.DB().QueryRowContext(ctx, `SELECT subject, body FROM prospect WHERE enrolment_id = ?1 AND state = 'sent'
			AND NOT EXISTS (SELECT 1 FROM enrolment_step WHERE enrolment_id = ?1 AND item_id IS NOT NULL)`, enrolment).Scan(&d.Subject, &d.Body); err == nil {
			d.Template = nil
		} else if err != sql.ErrNoRows {
			return err
		}
		if draft, err = e.draft(ctx, who, d, false); err != nil {
			_, uerr := e.DB().ExecContext(ctx, `UPDATE enrolment SET state = 'stopped', stop_reason = 'by_hand', ended_at = ?, next_at = NULL WHERE id = ?`, e.Stamp(), enrolment)
			return uerr
		}
	}
	err = e.write(ctx, &base.Viewer{ID: user, Admin: true, Through: "sequence"}, func(w *work) error {
		var item, taskID any
		if kind == "mail" {
			link, err := e.unsubscribeLink(w.Ctx, enrolment)
			if err != nil {
				return err
			}
			var conversation sql.NullInt64
			var lastRef, firstSubject sql.NullString
			if err := w.Tx.QueryRowContext(w.Ctx, `SELECT n.conversation_id, (SELECT ref FROM item WHERE conversation_id = n.conversation_id AND ref IS NOT NULL ORDER BY id DESC LIMIT 1),
				(SELECT subject FROM conversation WHERE id = n.conversation_id) FROM enrolment n WHERE n.id = ?`, enrolment).Scan(&conversation, &lastRef, &firstSubject); err != nil {
				return err
			}
			subject := draft.Subject
			if !reply || !conversation.Valid {
				conversation, lastRef = sql.NullInt64{}, sql.NullString{}
			} else {
				subject = "Re: " + firstSubject.String
			}
			id, err := w.compose("", draft.To, nil, subject, draft.Body+"\n\n--\nUnsubscribe: "+link, nil, conversation.Int64, lastRef.String, []int64{person}, sendAt, "sequence", box.Int64)
			if err != nil {
				return err
			}
			item = id
			if err := w.Exec(`UPDATE outbox SET enrolment_id = ? WHERE item_id = ?`, enrolment, id); err != nil {
				return err
			}
			if err := w.Exec(`UPDATE enrolment SET conversation_id = coalesce(conversation_id, (SELECT conversation_id FROM item WHERE id = ?)) WHERE id = ?`, id, enrolment); err != nil {
				return err
			}
		} else {
			made := map[string]any{"subject": base.Cut(task.String, 255), "who_id": person, "owner_id": user, "due_date": e.Now().In(zone).Format(time.DateOnly)}
			if taskType.Valid {
				made["type"] = taskType.String
			}
			id, err := w.Create("task", made)
			if err != nil {
				return err
			}
			taskID = id
		}
		if err := w.Exec(`INSERT INTO enrolment_step (enrolment_id, sequence_step_id, done_at, item_id, task_id) VALUES (?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`, enrolment, step, w.Now, item, taskID); err != nil {
			return err
		}
		if !next.Valid {
			return w.Exec(`UPDATE enrolment SET state = 'finished', ended_at = ?, next_step_id = NULL, next_at = NULL WHERE id = ?`, w.Now, enrolment)
		}
		w.Events = append(w.Events, base.Event{Object: "sequence", ID: 0})
		return w.Exec(`UPDATE enrolment SET next_step_id = ?, next_at = ? WHERE id = ?`, next.Int64, later(sendAt, e.Now()).AddDate(0, 0, wait).UTC().Format(base.Stamp), enrolment)
	})
	// Mail due now goes at once, as mail a person writes does.
	if err == nil && kind == "mail" && !sendAt.After(e.Now()) {
		err = e.soon(ctx, "send_mail", "")
	}
	return err
}

// objectOf is the name of a record's object.
func (e *Engine) objectOf(ctx context.Context, id int64) string {
	var name string
	e.DB().QueryRowContext(ctx, `SELECT o.name FROM record r JOIN _object o ON o.id = r.object_id WHERE r.id = ?`, id).Scan(&name)
	return name
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// optedOut says an address is a lead's or a contact's who asked for no automatic mail. Mail a
// person writes themselves still goes to them; a flow's, a sequence's, a rating asked does not.
func (e *Engine) optedOut(ctx context.Context, q base.Queryer, address string) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT count(*) FROM person p JOIN record r ON r.id = p.id WHERE p.email = ? AND p.has_opted_out_of_email = 1 AND r.deleted_at IS NULL`,
		strings.ToLower(strings.TrimSpace(address))).Scan(&n)
	return n > 0, err
}
