package engine

import (
	"context"
	"database/sql"
	"strings"

	base "github.com/llocal-app/crm/base/engine"
)

// What a customer reaches without an account, by a link they were sent: their request, with
// our replies and their own messages and never a note, and the rating of it once it is
// solved. A link names one case or one rating, signed; anything else is no link.

// Request is a customer's request as their page shows it.
type Request struct {
	Number   string       `json:"number"`
	Subject  string       `json:"subject"`
	Status   string       `json:"status"` // open, pending, solved, closed: a category, which the page says in its own words
	Company  string       `json:"company"`
	Items    []PublicItem `json:"items"`
	CanReply bool         `json:"can_reply"`
	Joined   bool         `json:"is_joined"`        // merged into another request, whose answers come by mail
	Rating   string       `json:"rating,omitempty"` // the token to rate it with, while a rating waits
	Updated  string       `json:"updated_at"`       // when its last message was written
}

// PublicItem is one message of a request: ours or theirs.
type PublicItem struct {
	Ours bool   `json:"ours"`
	Name string `json:"name"` // who wrote ours: a first name, or the company's
	Body string `json:"body"`
	At   string `json:"occurred_at"`
}

// errNoLink is what any link that is not a good one gets, whatever is wrong with it.
var errNoLink = base.Refuse(404, "This link isn't one we sent, or what it named is gone.")

// expired is a link to a case closed over 30 days ago.
func (e *Engine) expired(k *kase) bool {
	return k.closedAt.Valid && instant(k.closedAt.String).Before(e.Now().AddDate(0, 0, -30))
}

// request is the case a request link names, unless it is gone or expired: a merged case's
// link lives as long as the case it was merged into. typed says the link is the one a web
// form's sender was shown, who only typed the customer's address: it opens what was said on
// that case alone, never what a merge joined to it, which a link mailed to the address does.
func (e *Engine) request(ctx context.Context, token string) (k *kase, typed bool, err error) {
	id := e.signed(requested[false], token)
	if id == 0 {
		id, typed = e.signed(requested[true], token), true
	}
	if id == 0 {
		return nil, false, errNoLink
	}
	if k, err = e.kase(ctx, e.DB(), id); err != nil || k == nil || k.deleted {
		return nil, false, base.CmpErr(err, errNoLink)
	}
	stays, err := e.survivor(ctx, e.DB(), k)
	if err != nil {
		return nil, false, err
	}
	if e.expired(stays) {
		return nil, false, base.Refuse(410, "This link has expired.")
	}
	return k, typed, nil
}

// A request's links are signed for the way their holder came by them: mailed to the case's
// address, or shown to whoever typed an address into a form.
var (
	requested = map[bool]string{false: "request", true: "typed"}
	rated     = map[bool]string{false: "rate", true: "typed rate"}
)

// RequestPage is the request a customer's link names. A request merged into another of the
// same customer's shows that one, unless its link is a form's.
func (e *Engine) RequestPage(ctx context.Context, token string) (*Request, error) {
	k, typed, err := e.request(ctx, token)
	if err != nil {
		return nil, err
	}
	shown, err := e.survivor(ctx, e.DB(), k)
	if err != nil {
		return nil, err
	}
	joined := apart(k, shown) || typed && shown.id != k.id
	if joined {
		shown = k
	}
	r := &Request{Number: shown.number, Subject: shown.subject, Status: category(stageFor(e.Catalog(), shown.stage)), Items: []PublicItem{}, Joined: joined}
	if r.Company, err = e.companyName(ctx); err != nil {
		return nil, err
	}
	r.CanReply = r.Status != "closed"
	if err := base.Each(ctx, e.DB(), `SELECT i.direction = 'out', coalesce(u.name, ''), i.body, i.occurred_at FROM conversation_link l JOIN support_case s ON s.conversation_id = l.conversation_id
		JOIN item i ON i.conversation_id = l.conversation_id LEFT JOIN _user u ON u.id = i.created_by
		WHERE l.record_id = ?1 AND l.reason = 'case' AND (s.id = ?1 OR s.contact_id IS ?2 AND s.contact_id IS NOT NULL AND NOT ?3)
		  AND i.is_public = 1 AND i.kind <> 'note' AND i.direction IN ('in', 'out') ORDER BY i.occurred_at, i.id LIMIT 500`, []any{shown.id, shown.contact, typed}, func(rows *sql.Rows) error {
		var p PublicItem
		if err := rows.Scan(&p.Ours, &p.Name, &p.Body, &p.At); err != nil {
			return err
		}
		if first, _, _ := strings.Cut(p.Name, " "); p.Ours {
			p.Name = first
			if p.Name == "" {
				p.Name = r.Company
			}
		} else {
			p.Name = ""
		}
		r.Items, r.Updated = append(r.Items, p), p.At
		return nil
	}); err != nil {
		return nil, err
	}
	var rating int64
	if err := e.DB().QueryRowContext(ctx, `SELECT id FROM csat WHERE case_id = ? AND answered_at IS NULL AND asked_at > ? ORDER BY id DESC LIMIT 1`,
		shown.id, e.Now().AddDate(0, 0, -30).UTC().Format(base.Stamp)).Scan(&rating); err == nil {
		if r.Rating, err = e.sign(rated[typed], rating); err != nil {
			return nil, err
		}
	} else if err != sql.ErrNoRows {
		return nil, err
	}
	return r, nil
}

// RequestReply is a customer's message from their page: it joins their case, or the case it
// was merged into, as a message from them.
func (e *Engine) RequestReply(ctx context.Context, token, body string) error {
	if body = strings.TrimSpace(body); body == "" || len(body) > 32<<10 {
		return &base.Error{Status: 400, Fields: []base.FieldError{{Field: "body", Text: "Write your message, under 32 KB."}}}
	}
	k, typed, err := e.request(ctx, token)
	if err != nil {
		return err
	}
	return e.write(ctx, &base.Viewer{Admin: true, Through: "customer"}, func(w *work) error {
		w.Join()
		target, err := e.survivor(w.Ctx, w.Tx, k)
		if err != nil {
			return err
		}
		if category(stageFor(w.C, target.stage)) == "closed" {
			return base.Refuse(409, "This request is closed.")
		}
		var from int64
		if k.email != "" {
			if from, _, _, err = w.address(k.email, ""); err != nil {
				return err
			}
		}
		into := target.conversation
		if apart(k, target) || typed {
			into = k.conversation
		}
		if _, err := w.say(into, said{kind: "form", direction: "in", public: true, at: w.Now, body: body, from: from}); err != nil {
			return err
		}
		if err := w.Exec(`UPDATE record SET last_activity_at = ? WHERE id = ?`, w.Now, target.id); err != nil {
			return err
		}
		return w.customerWrote(target)
	})
}

// Rating is a rating a customer's link names: the request it is about, and the answer if one
// was given.
type Rating struct {
	Number  string `json:"number"`
	Subject string `json:"subject"`
	Company string `json:"company"`
	Score   any    `json:"score"` // 5 Good, 1 Bad; nil until answered
	Remark  string `json:"remark"`
	Request string `json:"request"` // the path of the request's own page, to go back to
}

func (e *Engine) rating(ctx context.Context, token string) (int64, *Rating, error) {
	id, typed := e.signed(rated[false], token), false
	if id == 0 {
		id, typed = e.signed(rated[true], token), true
	}
	if id == 0 {
		return 0, nil, errNoLink
	}
	r := &Rating{}
	var asked string
	var kase int64
	err := e.DB().QueryRowContext(ctx, `SELECT s.id, s.number, coalesce(s.subject, ''), c.score, c.remark, c.asked_at FROM csat c JOIN support_case s ON s.id = c.case_id
		JOIN record rr ON rr.id = s.id WHERE c.id = ? AND rr.deleted_at IS NULL`, id).Scan(&kase, &r.Number, &r.Subject, &r.Score, &r.Remark, &asked)
	if err == sql.ErrNoRows {
		return 0, nil, errNoLink
	} else if err != nil {
		return 0, nil, err
	}
	if r.Company, err = e.companyName(ctx); err != nil {
		return 0, nil, err
	}
	token, err = e.sign(requested[typed], kase)
	if err != nil {
		return 0, nil, err
	}
	r.Request = "/help/requests/" + token
	if r.Score == nil && instant(asked).Before(e.Now().AddDate(0, 0, -30)) {
		return 0, nil, base.Refuse(410, "This link has expired.")
	}
	return id, r, nil
}

// RatingPage is the rating a link names.
func (e *Engine) RatingPage(ctx context.Context, token string) (*Rating, error) {
	_, r, err := e.rating(ctx, token)
	return r, err
}

// Rate takes a customer's answer, Good or Bad with a remark, once: it is kept on the case.
func (e *Engine) Rate(ctx context.Context, token string, good bool, remark string) error {
	id, r, err := e.rating(ctx, token)
	if err != nil {
		return err
	}
	if r.Score != nil {
		return base.Refuse(409, "This request was rated already.")
	}
	if remark = strings.TrimSpace(remark); len(remark) > 2000 {
		return &base.Error{Status: 400, Fields: []base.FieldError{{Field: "remark", Text: "Keep it under 2,000 characters."}}}
	}
	score := map[bool]int64{true: 5, false: 1}[good]
	return e.write(ctx, nil, func(w *work) error {
		var kase int64
		err := w.Tx.QueryRowContext(w.Ctx, `UPDATE csat SET score = ?, remark = ?, answered_at = ? WHERE id = ? AND answered_at IS NULL RETURNING case_id`,
			score, remark, w.Now, id).Scan(&kase)
		if err == sql.ErrNoRows {
			return base.Refuse(409, "This request was rated already.")
		} else if err != nil {
			return err
		}
		w.Events = append(w.Events, base.Event{Object: "case", ID: kase})
		return w.Exec(`UPDATE support_case SET satisfaction = ? WHERE id = ?`, map[bool]string{true: "Good", false: "Bad"}[good], kase)
	})
}

// CameFromTheWeb finishes a case a web form made, for someone who may change it: it is from
// the web, its sender becomes or matches a contact, and what they wrote, with the files they
// sent, is their first message. Their files are kept as mail's are, within the same limits.
func (e *Engine) CameFromTheWeb(ctx context.Context, v *base.Viewer, id int64, files ...Attachment) error {
	kept, dropped, err := e.arriving(ctx, files)
	defer e.unstage(kept)
	if err != nil {
		return err
	}
	base.Filing.Lock()
	defer base.Filing.Unlock()
	for _, f := range kept {
		if err := e.KeepFile(f.info, f.part); err != nil {
			return err
		}
	}
	return e.write(ctx, v, func(w *work) error {
		_, row, err := w.Mine("case", id)
		if err != nil {
			return err
		}
		k, err := e.kase(w.Ctx, w.Tx, id)
		if err != nil {
			return err
		}
		values := map[string]any{"origin": "Web"}
		var from int64
		if address := strings.ToLower(base.Str(row["supplied_email"])); address != "" {
			var person sql.NullInt64
			if from, person, _, err = w.address(address, base.Str(row["supplied_name"])); err != nil {
				return err
			}
			if row["contact_id"] == nil {
				if values["contact_id"], err = w.customer(address, base.Str(row["supplied_name"]), person); err != nil {
					return err
				}
				if row["account_id"] == nil {
					if values["account_id"], err = w.accountOf(values["contact_id"]); err != nil {
						return err
					}
				}
			}
		}
		if text := strings.TrimSpace(strings.Join(append([]string{base.Str(row["description"])}, dropped...), "\n\n")); text != "" || len(kept) > 0 {
			item, err := w.say(k.conversation, said{kind: "form", direction: "in", public: true, at: w.Now, body: text, from: from, files: len(kept) > 0})
			if err != nil {
				return err
			}
			for _, f := range kept {
				f.info.Record = id
				if err := w.File(f.info, item); err != nil {
					return err
				}
			}
		}
		if err := w.Exec(`UPDATE support_case SET customer_replied_at = ? WHERE id = ?`, w.Now, id); err != nil {
			return err
		}
		return w.Update("case", id, values, nil)
	})
}

// AnswersByMail says whether a case from a form would be answered by mail: a real support
// mailbox is connected. A practice one answers only the cases that came in through it.
func (e *Engine) AnswersByMail(ctx context.Context) (bool, error) {
	box, _, err := e.mailboxFor(ctx, e.DB(), &kase{})
	return box != 0, err
}

// Receipt is what a customer who has just sent a case's form is told: its number, the path of
// its own page, and the address our answer will be mailed to, empty when no mailbox would
// send one and the page is where they read it.
type Receipt struct {
	Number, Request, MailTo string
}

func (e *Engine) Receipt(ctx context.Context, id int64) (*Receipt, error) {
	k, err := e.kase(ctx, e.DB(), id)
	if err != nil {
		return nil, err
	}
	token, err := e.sign(requested[true], id)
	if err != nil {
		return nil, err
	}
	out := &Receipt{Number: k.number, Request: "/help/requests/" + token}
	if box, _, err := e.mailboxFor(ctx, e.DB(), k); err != nil {
		return nil, err
	} else if box != 0 {
		out.MailTo = k.email
	}
	return out, nil
}
