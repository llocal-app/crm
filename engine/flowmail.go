package engine

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
	"strings"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/formula"
)

type MailStep struct {
	Template int64    `json:"template,omitempty"`
	Merges   []string `json:"merges,omitempty"` // set by the CRM: the template's merge fields when an Admin last saved the flow, which merges as its Admin; one a maker who isn't an Admin adds since is left out
	To       string   `json:"to,omitempty"`     // a formula giving the address; the record's Email when left out

	name          string
	to            *base.Formula
	subject, body []base.MergePart
}

type EnrolStep struct {
	Sequence int64 `json:"sequence,omitempty"` // the lead or contact, from its owner's mailbox

	name string
}

func (e *Engine) mailFlows() {
	e.Step("mail", base.StepKind{Own: func() any { return new(MailStep) }, Names: map[string]string{"template": "email_template"}, Check: e.checkMail, Vouch: vouchMail, Do: e.doMail})
	e.Step("enrol", base.StepKind{Own: func() any { return new(EnrolStep) }, Check: checkEnrol, Do: e.doEnrol})
}

func (e *Engine) checkMail(k *base.Checking) {
	if !k.About() {
		return
	}
	s := k.Step().Own.(*MailStep)
	var subject, body string
	var maker sql.NullInt64
	if err := k.Q.QueryRowContext(k.Ctx, `SELECT name, subject, body, user_id FROM email_template WHERE id = ?`, s.Template).Scan(&s.name, &subject, &body, &maker); err != nil {
		k.Bad("template", base.Refuse(400, "Pick an email template."))
		return
	}
	s.subject, s.body = k.Message("template", subject), k.Message("template", body)
	if maker.Valid {
		if who, err := e.People(k.Ctx, maker.Int64); err != nil || who == nil || !who.Admin {
			s.subject, s.body = vouched(s.subject, s.Merges), vouched(s.body, s.Merges)
		}
	}
	s.to = k.Parse("to", cmp.Or(s.To, "Email"), formula.Text)
}

// vouched leaves out of a message each merge field not among those an Admin saw.
func vouched(parts []base.MergePart, merges []string) []base.MergePart {
	for i, p := range parts {
		if p.Formula != nil && !slices.Contains(merges, p.Raw) {
			parts[i] = base.MergePart{}
		}
	}
	return parts
}

// vouchMail sets the step's merge fields to its template's as they are now: what an Admin saving
// or trying the flow takes on.
func vouchMail(ctx context.Context, q base.Queryer, own any) error {
	s := own.(*MailStep)
	var subject, body string
	if err := base.Ignore(q.QueryRowContext(ctx, `SELECT subject, body FROM email_template WHERE id = ?`, s.Template).Scan(&subject, &body), sql.ErrNoRows); err != nil {
		return err
	}
	s.Merges = append(base.MergeMark.FindAllString(subject, -1), base.MergeMark.FindAllString(body, -1)...)
	return nil
}

func (e *Engine) doMail(d *base.Doing) error {
	s := d.Step().Own.(*MailStep)
	to, err := d.Eval(s.to)
	if err != nil {
		return err
	}
	address, _ := to.(string)
	if address = strings.ToLower(strings.TrimSpace(address)); !base.EmailForm.MatchString(address) {
		return base.Refuse(400, "The %s has no email address to send %s to.", d.Label(), s.name)
	}
	if opted, err := e.optedOut(d.Ctx, d.Q, address); err != nil {
		return err
	} else if opted {
		d.Say("Would not send "+s.name+": "+address+" asked for no automatic mail", "Did not send "+s.name+": "+address+" asked for no automatic mail")
		return nil
	}
	if !d.Dry && d.Object().Name != "case" {
		var through sql.NullString
		if err := d.Q.QueryRowContext(d.Ctx, `SELECT created_through FROM record WHERE id = ?`, d.Record()).Scan(&through); err != nil {
			return err
		}
		if through.String == "form" {
			var allowed bool
			if d.Plain, allowed, err = e.automatic(d.Ctx, d.Q, address); err != nil || !allowed {
				return err
			}
		}
	}
	subject, err := d.Render(s.subject)
	if err != nil {
		return err
	}
	body, err := d.Render(s.body)
	if err != nil {
		return err
	}
	d.Say("Would put "+s.name+" in the outbox", s.name+" waits in the outbox")
	switch {
	case d.Dry:
		return nil
	case d.Object().Name == "case":
		// Mail about a case is a reply on it, to its customer, threaded and on their page.
		k, err := e.kase(d.Ctx, d.Q, d.Record())
		if err != nil {
			return err
		}
		_, _, _, err = e.with(d.W).reply(k, subject, body, nil, nil, "flow")
		return err
	}
	return d.W.Exec(`INSERT INTO outbox (purpose, user_id, to_addresses, subject, body, created_at, send_at) VALUES ('flow', ?, json_array(?), ?, ?, ?, ?)`,
		d.Row["owner_id"], address, subject, body, d.W.Now, d.W.Now)
}

func checkEnrol(k *base.Checking) {
	if !k.About() {
		return
	}
	if k.Object().Name != "lead" && k.Object().Name != "contact" {
		k.Bad("", base.Refuse(400, "A flow enrols the lead or contact it is about: start it on leads or contacts."))
	}
	s := k.Step().Own.(*EnrolStep)
	if err := k.Q.QueryRowContext(k.Ctx, `SELECT name FROM sequence WHERE id = ? AND is_active = 1`, s.Sequence).Scan(&s.name); err != nil {
		k.Bad("sequence", base.Refuse(400, "Pick a sequence that is switched on."))
	}
}

func (e *Engine) doEnrol(d *base.Doing) error {
	s := d.Step().Own.(*EnrolStep)
	d.Say("Would enrol them in "+s.name, "Enrolled them in "+s.name)
	if d.Dry {
		return nil
	}
	var box, first sql.NullInt64
	var wait, opted int
	var email sql.NullString
	if err := d.Q.QueryRowContext(d.Ctx, `SELECT (SELECT m.id FROM mailbox m JOIN connection n ON n.id = m.connection_id WHERE m.kind = 'personal' AND m.user_id = ?1 AND m.is_active = 1 AND n.state = 'connected' LIMIT 1),
		(SELECT id FROM sequence_step WHERE sequence_id = ?2 ORDER BY position LIMIT 1), coalesce((SELECT wait_days FROM sequence_step WHERE sequence_id = ?2 ORDER BY position LIMIT 1), 0),
		p.email, p.has_opted_out_of_email + (p.email_bounced_at IS NOT NULL) FROM person p WHERE p.id = ?3`, d.Row["owner_id"], s.Sequence, d.Record()).Scan(&box, &first, &wait, &email, &opted); err != nil {
		return err
	}
	switch {
	case !box.Valid:
		return base.Refuse(400, "The %s's owner has no mailbox connected, so %s can't send from it.", d.Label(), s.name)
	case !email.Valid || opted > 0 || !first.Valid:
		d.Say("", "Did not enrol them in "+s.name+": no address to send to, or they unsubscribed")
		return nil
	}
	return d.W.Exec(`INSERT INTO enrolment (sequence_id, person_id, user_id, mailbox_id, next_step_id, next_at, enrolled_at) VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		s.Sequence, d.Record(), d.Row["owner_id"], box.Int64, first.Int64, e.Now().AddDate(0, 0, wait).UTC().Format(base.Stamp), d.W.Now)
}

// Template is an email template a flow's mail step may send.
type Template struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Object string `json:"object,omitempty"` // whose fields it merges
}

// Templates are the email templates, for an Admin choosing what a flow sends.
func (e *Engine) Templates(ctx context.Context, v *base.Viewer) ([]Template, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return nil, err
	}
	out := []Template{}
	err := base.Each(ctx, e.DB(), `SELECT t.id, t.name, coalesce(o.name, '') FROM email_template t LEFT JOIN _object o ON o.id = t.object_id ORDER BY t.name COLLATE NOCASE`, nil, func(rows *sql.Rows) error {
		var t Template
		err := rows.Scan(&t.ID, &t.Name, &t.Object)
		out = append(out, t)
		return err
	})
	return out, err
}
