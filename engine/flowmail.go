package engine

import (
	"cmp"
	"context"
	"database/sql"
	"slices"
	"strings"

	"github.com/llocal-app/crm/formula"
)

type MailStep struct {
	Template int64    `json:"template,omitempty"`
	Merges   []string `json:"merges,omitempty"` // set by the CRM: the template's merge fields when an Admin last saved the flow, which merges as its Admin; one a maker who isn't an Admin adds since is left out
	To       string   `json:"to,omitempty"`     // a formula giving the address; the record's Email when left out

	name          string
	to            *Formula
	subject, body []part
}

type EnrolStep struct {
	Sequence int64 `json:"sequence,omitempty"` // the lead or contact, from its owner's mailbox

	name string
}

func (e *Engine) mailFlows() {
	e.Step("mail", StepKind{Own: func() any { return new(MailStep) }, Names: map[string]string{"template": "email_template"}, Check: checkMail, Vouch: vouchMail, Do: doMail})
	e.Step("enrol", StepKind{Own: func() any { return new(EnrolStep) }, Check: checkEnrol, Do: doEnrol})
}

func checkMail(k *Checking) {
	if !k.About() {
		return
	}
	s := k.st.Own.(*MailStep)
	var subject, body string
	var maker sql.NullInt64
	if err := k.q.QueryRowContext(k.ctx, `SELECT name, subject, body, user_id FROM email_template WHERE id = ?`, s.Template).Scan(&s.name, &subject, &body, &maker); err != nil {
		k.Bad("template", refuse(400, "Pick an email template."))
		return
	}
	s.subject, s.body = k.Message("template", subject), k.Message("template", body)
	if maker.Valid {
		if who, err := k.e.People(k.ctx, maker.Int64); err != nil || who == nil || !who.Admin {
			s.subject, s.body = vouched(s.subject, s.Merges), vouched(s.body, s.Merges)
		}
	}
	s.to = k.Parse("to", cmp.Or(s.To, "Email"), formula.Text)
}

// vouched leaves out of a message each merge field not among those an Admin saw.
func vouched(parts []part, merges []string) []part {
	for i, p := range parts {
		if p.f != nil && !slices.Contains(merges, p.raw) {
			parts[i] = part{}
		}
	}
	return parts
}

// vouchMail sets the step's merge fields to its template's as they are now: what an Admin saving
// or trying the flow takes on.
func vouchMail(ctx context.Context, q queryer, own any) error {
	s := own.(*MailStep)
	var subject, body string
	if err := ignore(q.QueryRowContext(ctx, `SELECT subject, body FROM email_template WHERE id = ?`, s.Template).Scan(&subject, &body), sql.ErrNoRows); err != nil {
		return err
	}
	s.Merges = append(mergeField.FindAllString(subject, -1), mergeField.FindAllString(body, -1)...)
	return nil
}

func doMail(d *Doing) error {
	s := d.st.Own.(*MailStep)
	to, err := d.Eval(s.to)
	if err != nil {
		return err
	}
	address, _ := to.(string)
	if address = strings.ToLower(strings.TrimSpace(address)); !emailForm.MatchString(address) {
		return refuse(400, "The %s has no email address to send %s to.", d.label(), s.name)
	}
	if opted, err := d.e.optedOut(d.ctx, d.q, address); err != nil {
		return err
	} else if opted {
		d.Say("Would not send "+s.name+": "+address+" asked for no automatic mail", "Did not send "+s.name+": "+address+" asked for no automatic mail")
		return nil
	}
	if !d.dry && d.object().Name != "case" {
		var through sql.NullString
		if err := d.q.QueryRowContext(d.ctx, `SELECT created_through FROM record WHERE id = ?`, d.r.record).Scan(&through); err != nil {
			return err
		}
		if through.String == "form" {
			var allowed bool
			if d.plain, allowed, err = d.e.automatic(d.ctx, d.q, address); err != nil || !allowed {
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
	case d.dry:
		return nil
	case d.object().Name == "case":
		// Mail about a case is a reply on it, to its customer, threaded and on their page.
		k, err := d.e.kase(d.ctx, d.q, d.r.record)
		if err != nil {
			return err
		}
		_, _, _, err = d.w.reply(k, subject, body, nil, nil, "flow")
		return err
	}
	return d.w.exec(`INSERT INTO outbox (purpose, user_id, to_addresses, subject, body, created_at, send_at) VALUES ('flow', ?, json_array(?), ?, ?, ?, ?)`,
		d.row["owner_id"], address, subject, body, d.w.now, d.w.now)
}

func checkEnrol(k *Checking) {
	if !k.About() {
		return
	}
	if k.f.object.Name != "lead" && k.f.object.Name != "contact" {
		k.Bad("", refuse(400, "A flow enrols the lead or contact it is about: start it on leads or contacts."))
	}
	s := k.st.Own.(*EnrolStep)
	if err := k.q.QueryRowContext(k.ctx, `SELECT name FROM sequence WHERE id = ? AND is_active = 1`, s.Sequence).Scan(&s.name); err != nil {
		k.Bad("sequence", refuse(400, "Pick a sequence that is switched on."))
	}
}

func doEnrol(d *Doing) error {
	s := d.st.Own.(*EnrolStep)
	d.Say("Would enrol them in "+s.name, "Enrolled them in "+s.name)
	if d.dry {
		return nil
	}
	var box, first sql.NullInt64
	var wait, opted int
	var email sql.NullString
	if err := d.q.QueryRowContext(d.ctx, `SELECT (SELECT m.id FROM mailbox m JOIN connection n ON n.id = m.connection_id WHERE m.kind = 'personal' AND m.user_id = ?1 AND m.is_active = 1 AND n.state = 'connected' LIMIT 1),
		(SELECT id FROM sequence_step WHERE sequence_id = ?2 ORDER BY position LIMIT 1), coalesce((SELECT wait_days FROM sequence_step WHERE sequence_id = ?2 ORDER BY position LIMIT 1), 0),
		p.email, p.has_opted_out_of_email + (p.email_bounced_at IS NOT NULL) FROM person p WHERE p.id = ?3`, d.row["owner_id"], s.Sequence, d.r.record).Scan(&box, &first, &wait, &email, &opted); err != nil {
		return err
	}
	switch {
	case !box.Valid:
		return refuse(400, "The %s's owner has no mailbox connected, so %s can't send from it.", d.label(), s.name)
	case !email.Valid || opted > 0 || !first.Valid:
		d.out.d.Did = "Did not enrol them in " + s.name + ": no address to send to, or they unsubscribed"
		return nil
	}
	return d.w.exec(`INSERT INTO enrolment (sequence_id, person_id, user_id, mailbox_id, next_step_id, next_at, enrolled_at) VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		s.Sequence, d.r.record, d.row["owner_id"], box.Int64, first.Int64, d.e.Now().AddDate(0, 0, wait).UTC().Format(stamp), d.w.now)
}

// Template is an email template a flow's mail step may send.
type Template struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Object string `json:"object,omitempty"` // whose fields it merges
}

// Templates are the email templates, for an Admin choosing what a flow sends.
func (e *Engine) Templates(ctx context.Context, v *Viewer) ([]Template, error) {
	if err := admin(v); err != nil {
		return nil, err
	}
	out := []Template{}
	err := each(ctx, e.db, `SELECT t.id, t.name, coalesce(o.name, '') FROM email_template t LEFT JOIN _object o ON o.id = t.object_id ORDER BY t.name COLLATE NOCASE`, nil, func(rows *sql.Rows) error {
		var t Template
		err := rows.Scan(&t.ID, &t.Name, &t.Object)
		out = append(out, t)
		return err
	})
	return out, err
}
