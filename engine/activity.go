package engine

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/i18n"
)

// written are the kinds people log themselves.
var written = []string{"note", "call", "meeting"}

// talks says how the CRM's people and customers speak beside notes: calls, meetings, mail, cases'
// replies, chat and forms, each with the leads and contacts it was with.
func (e *Engine) talks() {
	e.Talk(Talk{
		Kinds:   []string{"note", "call", "meeting", "email", "chat", "sms", "form"},
		Written: written,
		Starts:  []string{"email_in", "email_out", "call", "meeting", "note", "chat_in", "chat_out"},
		Placed:  []string{"case"}, Matched: []string{"participant", "account", "opportunity"}, Moved: []string{"participant"}, Through: "account",
		// The account of what it is on, or of whom it was with, has it too: an account's page is
		// the timeline of its people and its deals.
		Above: func(o *Object, row map[string]any) int64 {
			if f := o.Field("account_id"); f != nil && f.Target != nil && f.Target.Name == "account" {
				return Num(row["account_id"])
			}
			return 0
		},
		Holders: []string{"support_case"}, Kept: []string{"participant"},
		Present: func(item string, user int64) string {
			return fmt.Sprintf(`EXISTS (SELECT 1 FROM participant p JOIN endpoint pe ON pe.id = p.endpoint_id WHERE p.item_id = %s.id AND pe.user_id = %d)`, item, user)
		},
		Author: func(item string) string {
			return fmt.Sprintf(`(SELECT x.name FROM participant p JOIN endpoint x ON x.id = p.endpoint_id WHERE p.item_id = %s.id AND p.role = 'from' LIMIT 1)`, item)
		},
		Waiting: awaited, Dress: e.mailOf,
		Binned: func(w *work, item int64) error {
			return w.Exec(`UPDATE item_bin SET endpoints = (SELECT json_group_array(endpoint_id) FROM participant WHERE item_id = ?1) WHERE id = ?1`, item)
		},
		Joining: joiningThread, Joined: withPeople,
	})
}

// Activity is something said or done, written here: a note, a logged call or a meeting.
// Mail, a case's replies and chat arrive through their channels, not this way.
type Activity struct {
	Kind       string  `json:"kind"`    // note, call or meeting
	Records    []int64 `json:"records"` // the records it is put on, the one it was written on first
	Who        []int64 `json:"who"`     // the leads and contacts it was with
	Subject    string  `json:"subject"`
	Body       string  `json:"body"`
	OccurredAt string  `json:"occurred_at"` // when it happened; now unless said
	Direction  string  `json:"direction"`   // a call: out (the default) or in
	Duration   *int64  `json:"duration_seconds"`
	Outcome    string  `json:"outcome"`  // a call: Reached, No answer, Left a message, or any words
	Mentions   []int64 `json:"mentions"` // colleagues named with @, by their number
	// Task is a follow-up task made in the same act, as create_record takes its values; it is
	// about the first record and the first person unless it says otherwise.
	Task map[string]any `json:"task"`
}

// Logged is what LogActivity made.
type Logged struct {
	Item int64 `json:"id"`
	Task int64 `json:"task_id,omitempty"`
}

// LogActivity writes a note, a logged call or a meeting on records the viewer may read, with
// the people it was with, the colleagues it mentions and a follow-up task, in one act.
func (e *Engine) LogActivity(ctx context.Context, v *Viewer, a Activity) (got Logged, err error) {
	mentioned, err := e.Mentioned(ctx, a.Mentions)
	if err != nil {
		return got, err
	}
	err = e.write(ctx, v, func(w *work) error {
		got, err = w.logActivity(a, mentioned)
		return err
	})
	return got, err
}

func (w *work) logActivity(a Activity, mentioned map[int64]*Viewer) (got Logged, err error) {
	a.Outcome = strings.TrimSpace(a.Outcome)
	switch {
	case !slices.Contains(written, a.Kind):
		return got, Refusing(400, i18n.T("activity.kinds", "Log a note, a call or a meeting. Mail, case replies and chat arrive through their own channels."))
	case a.Kind != "call" && (a.Direction != "" || a.Outcome != ""):
		return got, Refusing(400, i18n.T("activity.call_only", "Only a call has a direction and an outcome."))
	case a.Kind == "note" && (a.Duration != nil || len(a.Who) > 0):
		return got, Refusing(400, i18n.T("activity.note_plain", "A note has no length and no people on it: mention colleagues, or log a call or a meeting."))
	case a.Duration != nil && (*a.Duration < 0 || *a.Duration > 86400):
		return got, &Error{Status: 400, Fields: []FieldError{{"duration_seconds", "A length is 0 to 86,400 seconds."}}}
	case len(a.Who) > 20:
		return got, Refusing(400, i18n.T("activity.people_most", "Name 20 people at most."))
	}
	how, role := Manner{Kind: a.Kind, Duration: a.Duration, Outcome: a.Outcome}, map[string]string{"call": "to", "meeting": "attendee"}[a.Kind]
	if a.Kind == "call" {
		if how.Direction = cmp.Or(a.Direction, "out"); how.Direction != "out" && how.Direction != "in" {
			return got, &Error{Status: 400, Fields: []FieldError{{"direction", "A call is in or out."}}}
		}
		if how.Direction == "in" {
			role = "from"
		}
	}
	how.With = func(item int64, link func(record int64, reason string, via any) error) error {
		for _, id := range a.Who {
			o, err := w.Readable(id)
			if err != nil {
				return err
			}
			if o.Table != "person" {
				return &Error{Status: 400, Fields: []FieldError{{"who", "Who it was with are leads and contacts."}}}
			}
			row, err := w.Row(o, id, "")
			if err != nil {
				return err
			}
			if err := w.present(item, id, row, role); err != nil {
				return err
			}
			if err := link(id, "participant", nil); err != nil {
				return err
			}
			if err := w.Above(o, id, row, link); err != nil {
				return err
			}
		}
		return nil
	}
	if got.Item, err = w.Note(Note{a.Records, a.Subject, a.Body, a.OccurredAt, a.Mentions}, how, mentioned); err != nil || a.Task == nil {
		return got, err
	}
	values := map[string]any{"what_id": a.Records[0]}
	if len(a.Who) > 0 {
		values["who_id"] = a.Who[0]
	}
	maps.Copy(values, a.Task)
	got.Task, err = w.Create("task", values)
	return got, err
}

// present puts a person on an item in a role, at the address they are reached at if they have one.
func (w *work) present(item, person int64, row map[string]any, role string) error {
	endpoint, err := w.endpoint(person, row)
	if err != nil || endpoint == 0 {
		return err
	}
	return w.Exec(`INSERT INTO participant (item_id, endpoint_id, role) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, item, endpoint, role)
}

// endpoint is the address a person is reached at, made if it is new: their email, or their
// phone. 0 when they have neither.
func (w *work) endpoint(person int64, row map[string]any) (int64, error) {
	kind, address := "email", strings.ToLower(Str(row["email"]))
	if address == "" {
		kind, address = "phone", dialable(cmp.Or(Str(row["phone"]), Str(row["mobile"])))
	}
	if strings.Trim(address, "+") == "" {
		return 0, nil
	}
	var id int64
	err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO endpoint (kind, address, name, person_id, created_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (kind, address) DO UPDATE SET person_id = CASE WHEN endpoint.user_id IS NULL THEN coalesce(endpoint.person_id, excluded.person_id) END RETURNING id`,
		kind, address, Str(row["_name"]), person, w.Now).Scan(&id)
	return id, err
}

// dialable is a number as an endpoint keeps it: its digits, after a leading +.
func dialable(s string) string {
	out := ""
	for _, r := range s {
		if r >= '0' && r <= '9' || r == '+' && out == "" {
			out += string(r)
		}
	}
	return out
}

// awaited are the records a customer's mail waits on an answer
// at: a mail thread linked to the record, which the reader may read, whose last message came
// in within the last 14 days, with nothing of ours after it, not even waiting to go; since is
// when the oldest of those came.
func awaited(me int64, now string) string {
	from, _ := time.Parse(time.RFC3339, now)
	return fmt.Sprintf(`SELECT l.record_id, min(c.last_item_at) AS since FROM conversation_link l
		JOIN conversation c ON c.id = l.conversation_id AND c.kind = 'email' AND (c.private_user_id IS NULL OR c.private_user_id = %d) AND c.last_item_at >= '%s'
		WHERE (SELECT i.direction FROM item i WHERE i.conversation_id = c.id ORDER BY i.occurred_at DESC, i.id DESC LIMIT 1) = 'in'
		GROUP BY l.record_id`, me, from.AddDate(0, 0, -14).UTC().Format(time.RFC3339))
}
