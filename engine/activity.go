package engine

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/i18n"
)

var written = []string{"note", "call", "meeting"}

func (e *Engine) talks() {
	e.Talk(base.Talk{
		Kinds:   []string{"note", "call", "meeting", "email", "chat", "sms", "form"},
		Written: written,
		Starts:  []string{"email_in", "email_out", "call", "meeting", "note", "chat_in", "chat_out"},
		Placed:  []string{"case"}, Matched: []string{"participant", "account", "opportunity"}, Moved: []string{"participant"}, Through: "account",
		Above: func(o *base.Object, row map[string]any) int64 {
			if f := o.Field("account_id"); f != nil && f.Target != nil && f.Target.Name == "account" {
				return base.Num(row["account_id"])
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
		Binned: func(w *base.Work, item int64) error {
			return w.Exec(`UPDATE item_bin SET endpoints = (SELECT json_group_array(endpoint_id) FROM participant WHERE item_id = ?1) WHERE id = ?1`, item)
		},
		Joining: func(w *base.Work, a *base.Brought) error { return e.with(w).joiningThread(a) },
		Joined:  func(w *base.Work, a *base.Brought) error { return e.with(w).withPeople(a) },
	})
}

type Activity struct {
	Kind       string         `json:"kind"`
	Records    []int64        `json:"records"`
	Who        []int64        `json:"who"`
	Subject    string         `json:"subject"`
	Body       string         `json:"body"`
	OccurredAt string         `json:"occurred_at"`
	Direction  string         `json:"direction"`
	Duration   *int64         `json:"duration_seconds"`
	Outcome    string         `json:"outcome"`
	Mentions   []int64        `json:"mentions"`
	Task       map[string]any `json:"task"`
}

type Logged struct {
	Item int64 `json:"id"`
	Task int64 `json:"task_id,omitempty"`
}

func (e *Engine) LogActivity(ctx context.Context, v *base.Viewer, a Activity) (got Logged, err error) {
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

func (w *work) logActivity(a Activity, mentioned map[int64]*base.Viewer) (got Logged, err error) {
	a.Outcome = strings.TrimSpace(a.Outcome)
	switch {
	case !slices.Contains(written, a.Kind):
		return got, base.Refusing(400, i18n.T("activity.kinds", "Log a note, a call or a meeting. Mail, case replies and chat arrive through their own channels."))
	case a.Kind != "call" && (a.Direction != "" || a.Outcome != ""):
		return got, base.Refusing(400, i18n.T("activity.call_only", "Only a call has a direction and an outcome."))
	case a.Kind == "note" && (a.Duration != nil || len(a.Who) > 0):
		return got, base.Refusing(400, i18n.T("activity.note_plain", "A note has no length and no people on it: mention colleagues, or log a call or a meeting."))
	case a.Duration != nil && (*a.Duration < 0 || *a.Duration > 86400):
		return got, base.RefusingOn("duration_seconds", i18n.T("activity.length", "A length is 0 to 86,400 seconds."))
	case len(a.Who) > 20:
		return got, base.Refusing(400, i18n.T("activity.people_most", "Name 20 people at most."))
	}
	how, role := base.Manner{Kind: a.Kind, Duration: a.Duration, Outcome: a.Outcome}, map[string]string{"call": "to", "meeting": "attendee"}[a.Kind]
	if a.Kind == "call" {
		if how.Direction = cmp.Or(a.Direction, "out"); how.Direction != "out" && how.Direction != "in" {
			return got, base.RefusingOn("direction", i18n.T("activity.direction", "A call is in or out."))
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
				return base.RefusingOn("who", i18n.T("activity.with", "Who it was with are leads and contacts."))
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
	if got.Item, err = w.Note(base.Note{Records: a.Records, Subject: a.Subject, Body: a.Body, OccurredAt: a.OccurredAt, Mentions: a.Mentions}, how, mentioned); err != nil || a.Task == nil {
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

func (w *work) present(item, person int64, row map[string]any, role string) error {
	endpoint, err := w.endpoint(person, row)
	if err != nil || endpoint == 0 {
		return err
	}
	return w.Exec(`INSERT INTO participant (item_id, endpoint_id, role) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, item, endpoint, role)
}

func (w *work) endpoint(person int64, row map[string]any) (int64, error) {
	kind, address := "email", strings.ToLower(base.Str(row["email"]))
	if address == "" {
		kind, address = "phone", dialable(cmp.Or(base.Str(row["phone"]), base.Str(row["mobile"])))
	}
	if strings.Trim(address, "+") == "" {
		return 0, nil
	}
	var id int64
	err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO endpoint (kind, address, name, person_id, created_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (kind, address) DO UPDATE SET person_id = CASE WHEN endpoint.user_id IS NULL THEN coalesce(endpoint.person_id, excluded.person_id) END RETURNING id`,
		kind, address, base.Str(row["_name"]), person, w.Now).Scan(&id)
	return id, err
}

func dialable(s string) string {
	out := ""
	for _, r := range s {
		if r >= '0' && r <= '9' || r == '+' && out == "" {
			out += string(r)
		}
	}
	return out
}

func awaited(me int64, now string) string {
	from, _ := time.Parse(time.RFC3339, now)
	return fmt.Sprintf(`SELECT l.record_id, min(c.last_item_at) AS since FROM conversation_link l
		JOIN conversation c ON c.id = l.conversation_id AND c.kind = 'email' AND (c.private_user_id IS NULL OR c.private_user_id = %d) AND c.last_item_at >= '%s'
		WHERE (SELECT i.direction FROM item i WHERE i.conversation_id = c.id ORDER BY i.occurred_at DESC, i.id DESC LIMIT 1) = 'in'
		GROUP BY l.record_id`, me, from.AddDate(0, 0, -14).UTC().Format(time.RFC3339))
}
