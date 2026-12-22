package engine

import (
	"slices"
	"strings"
	"unicode"

	base "github.com/llocal-app/crm/base/engine"
)

// joiningThread places an item a move brings: on a case, it joins the case's own conversation, mail both
// ways as replies and the rest as notes for colleagues; anywhere else it is a conversation of its
// own on timelines.
func (w *work) joiningThread(a *base.Brought) error {
	a.Kind = kindOf(a.Kind)
	if a.Kind == "call" || a.Kind == "email" {
		a.Direction = a.Values["direction"]
	}
	for _, id := range a.On {
		if o, err := w.Kind(id); err != nil {
			return err
		} else if o.Table != "support_case" {
			continue
		}
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT conversation_id FROM support_case WHERE id = ?`, id).Scan(&a.Conversation); err != nil {
			return err
		}
		if (a.Kind == "email" || a.Kind == "chat" || a.Kind == "sms") && a.Values["is_public"] != false {
			a.Public = true
			return w.replied(id, a.Direction, a.At)
		}
		return nil
	}
	return nil
}

// withPeople keeps who an item a move brought was with: a mail's from and to by their addresses there,
// and the people it was on.
func (w *work) withPeople(a *base.Brought) error {
	for _, role := range []string{"from", "to", "cc"} {
		for _, at := range strings.FieldsFunc(base.Str(a.Values[role]), func(r rune) bool { return r == ';' || r == ',' || unicode.IsSpace(r) }) {
			if !strings.Contains(at, "@") {
				continue
			}
			endpoint, _, _, err := w.address(strings.Trim(at, "<>\""), "")
			if err != nil {
				return err
			}
			if err := w.Exec(`INSERT INTO participant (item_id, endpoint_id, role) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, a.Item, endpoint, role); err != nil {
				return err
			}
		}
	}
	role := map[string]string{"call": "to", "meeting": "attendee", "email": "to"}[a.Kind]
	if a.Direction == "in" {
		role = "from"
	}
	if role == "" {
		return nil
	}
	for _, id := range a.On {
		o, err := w.Kind(id)
		if err != nil {
			return err
		}
		if o.Table != "person" {
			continue
		}
		row, err := w.Row(o, id, "")
		if err != nil {
			return err
		}
		if err := w.present(a.Item, id, row, role); err != nil {
			return err
		}
	}
	return nil
}

// replied keeps a case's replies as its desk would have: the customer's last, the desk's
// last, and the desk's first with how long it took from when the case came in.
func (w *work) replied(id int64, direction any, at string) error {
	switch {
	case direction == "in":
		return w.Exec(`UPDATE support_case SET customer_replied_at = max(coalesce(customer_replied_at, ''), ?) WHERE id = ?`, at, id)
	case direction != "out":
		return nil
	}
	var first, policy any
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT first_replied_at, sla_policy_id FROM support_case WHERE id = ?`, id).Scan(&first, &policy); err != nil {
		return err
	}
	if err := w.Exec(`UPDATE support_case SET agent_replied_at = max(coalesce(agent_replied_at, ''), ?) WHERE id = ?`, at, id); err != nil || first != nil && base.Str(first) <= at {
		return err
	}
	took, err := w.e.workMinutes(w.Ctx, w.Tx, id, policy, nil, at)
	if err != nil {
		return err
	}
	return w.Exec(`UPDATE support_case SET first_replied_at = ?, first_reply_minutes = ? WHERE id = ?`, at, took, id)
}

// kindOf is the kind of activity a word of another system's is.
func kindOf(text string) string {
	l := strings.ToLower(strings.TrimSpace(text))
	switch {
	case slices.Contains([]string{"email", "note", "call", "meeting", "chat", "sms", "form"}, l):
		return l
	case strings.Contains(l, "call") || strings.Contains(l, "phone"):
		return "call"
	case strings.Contains(l, "mail"):
		return "email"
	case strings.Contains(l, "meet") || strings.Contains(l, "event"):
		return "meeting"
	}
	return "note"
}
