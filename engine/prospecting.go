package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/i18n"
)

// Prospecting by the company's own AI agent: the CRM has no model of its own. An Admin's
// playbook says what the company sells and how it speaks; the queue gives a rep's agent their
// leads and contacts to work, in order, each with why now; the agent researches each from
// public pages and leaves a draft for the rep, alone or held as the first step of a sequence,
// with one note on the person. Nothing goes until the rep sends it.

// quietAfter is how long without mail, a call or a meeting before a person has gone quiet, and
// how long a person the agent worked is left out of the queue.
const quietAfter = 30 * 24 * time.Hour

// Cues are why now, strongest first: they wait on a reply, sent a form, booked a meeting, looked
// at a quote, replied, a deal of theirs stalled, they are new at an account with an open deal,
// nobody has written to them yet, or they have gone quiet.
var Cues = []string{"waiting", "form", "booked", "quote", "replied", "stalled", "new_at_account", "untouched", "quiet"}

// Playbook is what every rep's agent writes from.
type Playbook struct {
	ID         int64    `json:"id,omitempty"`
	Sells      string   `json:"sells"`
	Buyers     string   `json:"buyers"`
	Problems   string   `json:"problems"`
	Proof      string   `json:"proof"`
	Tone       string   `json:"tone"`
	Never      string   `json:"never"`
	Sources    []string `json:"sources"`
	By         *int64   `json:"written_by,omitempty"`
	Through    *string  `json:"written_through,omitempty"`
	At         string   `json:"written_at,omitempty"`
	ApprovedBy *int64   `json:"approved_by,omitempty"`
	ApprovedAt *string  `json:"approved_at,omitempty"`
}

// Playbooks are the playbook in use, and an agent's draft waiting for an Admin.
type Playbooks struct {
	InUse   *Playbook `json:"in_use"`
	Waiting *Playbook `json:"waiting"`
}

// mayProspect says the viewer works leads or contacts: whoever makes them.
func (e *Engine) mayProspect(v *base.Viewer) error {
	c := e.Catalog()
	if v == nil || v.ID == 0 || !e.Access.May(v, c.ByName["lead"], "create") && !e.Access.May(v, c.ByName["contact"], "create") {
		return base.Refusing(403, i18n.T("prospect.who", "Prospecting is for whoever makes leads or contacts."))
	}
	return nil
}

// Playbook is the playbook in use and the draft waiting, for whoever prospects and an Admin.
func (e *Engine) Playbook(ctx context.Context, v *base.Viewer) (*Playbooks, error) {
	if v == nil || !v.Admin {
		if err := e.mayProspect(v); err != nil {
			return nil, err
		}
	}
	return e.playbooks(ctx)
}

func (e *Engine) playbooks(ctx context.Context) (*Playbooks, error) {
	out := &Playbooks{}
	err := base.Each(ctx, e.DB(), `SELECT id, sells, buyers, problems, proof, tone, never, sources, written_by, written_through, written_at, approved_by, approved_at FROM playbook
		WHERE approved_at IS NULL OR id = (SELECT id FROM playbook WHERE approved_at IS NOT NULL ORDER BY approved_at DESC, id DESC LIMIT 1)`, nil, func(rows *sql.Rows) error {
		var p Playbook
		var sources string
		if err := rows.Scan(&p.ID, &p.Sells, &p.Buyers, &p.Problems, &p.Proof, &p.Tone, &p.Never, &sources, &p.By, &p.Through, &p.At, &p.ApprovedBy, &p.ApprovedAt); err != nil {
			return err
		}
		if p.ApprovedAt == nil {
			out.Waiting = &p
		} else {
			out.InUse = &p
		}
		return json.Unmarshal([]byte(sources), &p.Sources)
	})
	return out, err
}

// SavePlaybook keeps a playbook. An Admin at a screen puts it in use at once, and it takes the
// place of any draft; through an AI agent, an Admin's or a rep's, it is a draft that waits for
// an Admin, in place of the one that waited.
func (e *Engine) SavePlaybook(ctx context.Context, v *base.Viewer, p Playbook) (*Playbooks, error) {
	switch {
	case v != nil && v.Through != "":
		if err := e.mayProspect(v); err != nil && !v.Admin {
			return nil, err
		}
	case v == nil || !v.Admin:
		return nil, base.Refusing(403, i18n.T("prospect.playbook_admin", "An Admin writes the playbook; your agent can draft one for them."))
	}
	var bad []base.FieldError
	for _, f := range []struct {
		name string
		text *string
	}{{"sells", &p.Sells}, {"buyers", &p.Buyers}, {"problems", &p.Problems}, {"proof", &p.Proof}, {"tone", &p.Tone}, {"never", &p.Never}} {
		*f.text = strings.TrimSpace(*f.text)
		if utf8.RuneCountInString(*f.text) > 2000 {
			bad = append(bad, base.FieldError{Field: f.name, Text: i18n.T("prospect.playbook_long", "2,000 characters at most.").String()})
		}
	}
	if p.Sells == "" {
		bad = append(bad, base.FieldError{Field: "sells", Text: i18n.T("prospect.playbook_sells", "Say what the company sells.").String()})
	}
	if p.Buyers == "" {
		bad = append(bad, base.FieldError{Field: "buyers", Text: i18n.T("prospect.playbook_buyers", "Say who it sells to.").String()})
	}
	if len(bad) > 0 {
		return nil, &base.Error{Status: 400, Fields: bad}
	}
	if err := pagesRead("sources", p.Sources); err != nil {
		return nil, err
	}
	sources, _ := json.Marshal(append([]string{}, p.Sources...))
	err := e.write(ctx, v, func(w *work) error {
		var by, at any
		if v.Through == "" {
			by, at = v.ID, w.Now
		}
		w.Events = append(w.Events, base.Event{Object: "playbook", ID: 0})
		return w.Exec(`DELETE FROM playbook WHERE approved_at IS NULL;
			INSERT INTO playbook (sells, buyers, problems, proof, tone, never, sources, written_by, written_through, written_at, approved_by, approved_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, nullif(?, ''), ?, ?, ?)`,
			p.Sells, p.Buyers, p.Problems, p.Proof, p.Tone, p.Never, string(sources), v.ID, v.Through, w.Now, by, at)
	})
	if err != nil {
		return nil, err
	}
	return e.playbooks(ctx)
}

// DecidePlaybook is an Admin's answer to the draft that waits: in use, or gone.
func (e *Engine) DecidePlaybook(ctx context.Context, v *base.Viewer, approve bool) (*Playbooks, error) {
	if err := base.OnlyAdmin(v); err != nil {
		return nil, err
	}
	err := e.write(ctx, v, func(w *work) error {
		query := `DELETE FROM playbook WHERE approved_at IS NULL`
		if approve {
			query = `UPDATE playbook SET approved_by = ?, approved_at = ? WHERE approved_at IS NULL`
		}
		res, err := w.Tx.ExecContext(w.Ctx, query, v.ID, w.Now)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return base.Refusing(404, i18n.T("prospect.no_draft_playbook", "No draft of the playbook waits."))
		}
		w.Events = append(w.Events, base.Event{Object: "playbook", ID: 0})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return e.playbooks(ctx)
}

// readsWhose says the viewer may read the prospecting of owner: their own, or another's whose
// leads or contacts their role reads.
func (e *Engine) readsWhose(v *base.Viewer, owner int64) error {
	if err := e.mayProspect(v); err != nil || owner == v.ID {
		return err
	}
	c := e.Catalog()
	for _, name := range []string{"lead", "contact"} {
		if r := e.Access.Reach(v, c.ByName[name], false); r.All || slices.Contains(r.Users, owner) {
			return nil
		}
	}
	return base.Refusing(403, i18n.T("prospect.not_yours", "Another person’s prospecting is theirs, unless your role reads their leads and contacts."))
}

// Cue is one reason to write now: what, when, and the record it was about (a quote, a deal);
// for a form, what they wrote in it, but for their own name and how to reach them.
type Cue struct {
	Kind   string         `json:"kind"`
	At     string         `json:"at,omitempty"`
	About  string         `json:"about,omitempty"`
	Record int64          `json:"record_id,omitempty"`
	Said   map[string]any `json:"said,omitempty"`
}

// ownFields are a person's own fields, which a form's answers are given without.
var ownFields = []string{"first_name", "last_name", "email", "phone", "mobile", "street", "city", "state", "postal_code", "country", "birth_date"}

// ToWork is a rep's leads and contacts to work: how many in all, whether there is a playbook to
// write from, and the first of them, each with who they are at work (never the person's own
// address, phone or home), their score and their cues.
type ToWork struct {
	Count    int64            `json:"count"`
	Owner    int64            `json:"owner_id"`
	Playbook bool             `json:"playbook"`
	People   []map[string]any `json:"people"`
	URL      string           `json:"url"`
}

// queued is a person as the queue's statement ranks them.
type queued struct {
	id, rank, score              int64
	waiting, stalled, joined     sql.NullInt64
	form, booked, quote, replied sql.NullString
	at, made                     sql.NullString
	object                       string
}

// WorkQueue is owner's leads and contacts the viewer may read that are worth writing to now:
// each with an address, not opted out, not to be contacted and not bounced, an open lead, in no
// sequence, and not worked by an agent in the last 30 days; with a cue, never written to, or
// quiet for 30 days. In the cues' order, by score within each, then the newest. A limit of 0
// counts them.
func (e *Engine) WorkQueue(ctx context.Context, v *base.Viewer, owner int64, limit int) (_ *ToWork, err error) {
	owner = cmp.Or(owner, v.ID)
	if err := e.readsWhose(v, owner); err != nil {
		return nil, err
	}
	c := e.Catalog()
	limit = min(max(limit, 0), 50)
	out := &ToWork{Owner: owner, People: []map[string]any{}, URL: e.Address("/prospecting")}
	if owner != v.ID {
		out.URL += fmt.Sprintf("?owner=%d", owner)
	}
	books, err := e.playbooks(ctx)
	if err != nil {
		return nil, err
	}
	out.Playbook = books.InUse != nil
	ctx, done := base.Bounded(ctx, &err)
	defer done()
	var all []queued
	for _, object := range []string{"lead", "contact"} {
		page, count, args, err := e.queueSQL(c, v, c.ByName[object], owner, limit)
		if err != nil {
			return nil, err
		}
		var n int64
		if err := e.DB().QueryRowContext(ctx, count, args...).Scan(&n); err != nil {
			return nil, err
		}
		out.Count += n
		if err := base.Each(ctx, e.DB(), page, args, func(rows *sql.Rows) error {
			q := queued{object: object}
			err := rows.Scan(&q.id, &q.waiting, &q.form, &q.booked, &q.quote, &q.replied, &q.stalled, &q.joined, &q.at, &q.score, &q.made, &q.rank)
			all = append(all, q)
			return err
		}); err != nil {
			return nil, err
		}
	}
	slices.SortFunc(all, func(a, b queued) int {
		return cmp.Or(cmp.Compare(a.rank, b.rank), cmp.Compare(b.score, a.score), cmp.Compare(b.id, a.id))
	})
	all = all[:min(len(all), limit)]
	byObject := map[string][]any{}
	for _, q := range all {
		byObject[q.object] = append(byObject[q.object], q.id)
	}
	people := map[int64]map[string]any{}
	for object, ids := range byObject {
		o := c.ByName[object]
		asked := []string{"name", "first_name", "title", "email", "score"}
		if object == "lead" {
			asked = append(asked, "company", "website", "industry")
		} else {
			asked = append(asked, "department", "account_id", "account_id.website", "account_id.industry")
		}
		var shown []string
		for _, name := range asked {
			f, last := o, name
			if head, tail, ok := strings.Cut(name, "."); ok {
				f, last = o.Field(head).Target, tail
			}
			if g := f.Field(last); g != nil && e.Access.Field(v, g) != "hidden" || last == "name" {
				shown = append(shown, name)
			}
		}
		page, err := e.ListIn(ctx, e.DB(), c, v, base.Query{Object: object, Fields: shown, Filters: []base.Filter{{Field: "id", Op: "in", Value: ids}}, Limit: 50})
		if err != nil {
			return nil, err
		}
		for _, r := range page.Records {
			r["object"] = object
			people[r["id"].(int64)] = r
		}
	}
	for _, q := range all {
		r := people[q.id]
		if r == nil {
			continue
		}
		if address, ok := r["email"].(string); ok {
			// Where they work, from their address: the address itself is theirs, and the draft goes to it.
			if _, d, _ := strings.Cut(address, "@"); !slices.Contains(base.FreeMailDomains, d) {
				r["email_domain"] = d
			}
		}
		delete(r, "email")
		delete(r, "_may")
		if r["cues"], err = e.cues(ctx, v, q); err != nil {
			return nil, err
		}
		if q.waiting.Valid {
			r["reply_to"] = q.waiting.Int64
		}
		r["url"] = e.Address(fmt.Sprintf("/o/%s/%d", q.object, q.id))
		out.People = append(out.People, r)
	}
	return out, nil
}

// queueSQL is the statements for one object of a queue: its page, ranked, and how many.
func (e *Engine) queueSQL(c *base.Catalog, v *base.Viewer, o *base.Object, owner int64, limit int) (page, count string, args []any, err error) {
	q := base.Query{Object: o.Name}
	s, err := e.Prepare(c, v, &q)
	if err != nil {
		return "", "", nil, err
	}
	col := s.Col
	may := func(object, rec string) string { return cmp.Or(s.Test(c.ByName[object], rec, false), "1") }
	now := e.Now()
	month, fortnight, at := s.Arg(now.Add(-quietAfter).UTC().Format(base.Stamp)), s.Arg(now.AddDate(0, 0, -14).UTC().Format(base.Stamp)), s.Arg(now.UTC().Format(base.Stamp))
	s.Where = append(s.Where, fmt.Sprintf("r.owner_id = %d", owner), col("email")+" IS NOT NULL", col("has_opted_out_of_email")+" = 0", col("is_do_not_call")+" = 0",
		col("email_bounced_at")+" IS NULL", "NOT EXISTS (SELECT 1 FROM enrolment n WHERE n.person_id = r.id AND n.state = 'active')",
		"NOT EXISTS (SELECT 1 FROM prospect x WHERE x.person_id = r.id AND (x.state IN ('researching', 'waiting') OR x.created_at >= "+month+"))")
	stalled, joined := "NULL", "NULL"
	if o.Name == "lead" {
		s.Where = append(s.Where, col("converted_at")+" IS NULL", col("status")+" IS NOT 'Unqualified'")
	} else {
		deals := `FROM opportunity o JOIN record orr ON orr.id = o.id AND orr.deleted_at IS NULL JOIN stage st ON st.id = o.stage_id AND st.category = 'open' WHERE ` + may("opportunity", "orr")
		stalled = `(SELECT o.id ` + deals + ` AND (o.account_id = ` + col("account_id") + ` OR o.id IN (SELECT ocr.opportunity_id FROM opportunity_contact_role ocr WHERE ocr.contact_id = r.id))
			AND orr.last_activity_at < strftime('%Y-%m-%dT%H:%M:%SZ', ` + at + `, '-' || coalesce(nullif(st.stall_days, 0), 14) || ' days') ORDER BY orr.last_activity_at LIMIT 1)`
		joined = `CASE WHEN r.created_at >= ` + month + ` THEN (SELECT o.id ` + deals + ` AND o.account_id = ` + col("account_id") + ` ORDER BY o.id LIMIT 1) END`
	}
	said := fmt.Sprintf(`FROM conversation_link l JOIN conversation c ON c.id = l.conversation_id AND (c.private_user_id IS NULL OR c.private_user_id = %d)
		JOIN item i ON i.conversation_id = c.id WHERE l.record_id = r.id`, v.Self())
	inner, args := s.SQL("r.id AS id, "+strings.Join([]string{
		// Their message last in a mail thread of the last 14 days, which waits on an answer.
		`(SELECT i.id ` + said + ` AND c.kind = 'email' AND c.last_item_at >= ` + fortnight + ` AND i.direction = 'in'
			AND i.id = (SELECT x.id FROM item x WHERE x.conversation_id = c.id ORDER BY x.occurred_at DESC, x.id DESC LIMIT 1) ORDER BY i.occurred_at DESC LIMIT 1) AS waiting`,
		`(SELECT max(fs.submitted_at) FROM form_submission fs WHERE fs.record_id = r.id AND fs.submitted_at >= ` + month + `) AS form`,
		`(SELECT max(er.created_at) FROM event ev JOIN record er ON er.id = ev.id AND er.deleted_at IS NULL WHERE ev.who_id = r.id AND ev.booking_page_id IS NOT NULL
			AND er.created_at >= ` + month + ` AND ` + may("event", "er") + `) AS booked`,
		`(SELECT max(qv.viewed_at) FROM quote q JOIN record qr ON qr.id = q.id AND qr.deleted_at IS NULL JOIN quote_version qv ON qv.quote_id = q.id
			WHERE q.contact_id = r.id AND qv.viewed_at >= ` + month + ` AND ` + may("quote", "qr") + `) AS quote`,
		`(SELECT max(i.occurred_at) ` + said + ` AND i.kind = 'email' AND i.direction = 'in' AND i.occurred_at >= ` + month + `) AS replied`,
		stalled + ` AS stalled`, joined + ` AS joined`,
		`(SELECT max(i.occurred_at) ` + said + ` AND i.kind IN ('email', 'call', 'meeting')) AS touched`,
		col("score") + ` AS score`, `r.created_at AS made`,
	}, ", "), "")
	rank := `CASE WHEN waiting IS NOT NULL THEN 1 WHEN form IS NOT NULL THEN 2 WHEN booked IS NOT NULL THEN 3 WHEN quote IS NOT NULL THEN 4 WHEN replied IS NOT NULL THEN 5
		WHEN stalled IS NOT NULL THEN 6 WHEN joined IS NOT NULL THEN 7 WHEN touched IS NULL THEN 8 WHEN touched < ` + month + ` THEN 9 END`
	ranked := `SELECT * FROM (SELECT id, waiting, form, booked, quote, replied, stalled, joined, coalesce(touched, made), score, made, ` + rank + ` AS rank FROM (` + inner + `)) WHERE rank IS NOT NULL`
	return ranked + fmt.Sprintf(" ORDER BY rank, score DESC, id DESC LIMIT %d", limit), "SELECT count(*) FROM (" + ranked + ")", args, nil
}

// cues are a queued person's reasons to write now, strongest first, each with when and what
// it was about, named only where the viewer may read it.
func (e *Engine) cues(ctx context.Context, v *base.Viewer, q queued) ([]Cue, error) {
	out := []Cue{}
	if q.waiting.Valid {
		var at string
		if err := e.DB().QueryRowContext(ctx, `SELECT occurred_at FROM item WHERE id = ?`, q.waiting.Int64).Scan(&at); err != nil {
			return nil, err
		}
		out = append(out, Cue{Kind: "waiting", At: at})
	}
	if q.form.Valid {
		cue := Cue{Kind: "form", At: q.form.String}
		var answers string
		if err := e.DB().QueryRowContext(ctx, `SELECT f.name, fs.answers FROM form_submission fs JOIN form f ON f.id = fs.form_id WHERE fs.record_id = ? ORDER BY fs.submitted_at DESC LIMIT 1`, q.id).Scan(&cue.About, &answers); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(answers), &cue.Said); err != nil {
			return nil, err
		}
		o := e.Catalog().ByName[q.object]
		for name := range cue.Said {
			if f := o.Field(name); slices.Contains(ownFields, name) || f == nil || e.Access.Field(v, f) == "hidden" {
				delete(cue.Said, name)
			}
		}
		out = append(out, cue)
	}
	if q.booked.Valid {
		out = append(out, Cue{Kind: "booked", At: q.booked.String})
	}
	if q.quote.Valid {
		cue := Cue{Kind: "quote", At: q.quote.String}
		if err := e.DB().QueryRowContext(ctx, `SELECT q.id FROM quote q JOIN quote_version qv ON qv.quote_id = q.id WHERE q.contact_id = ? AND qv.viewed_at = ?`, q.id, q.quote.String).Scan(&cue.Record); err != nil {
			return nil, err
		}
		if r, err := e.Get(ctx, v, "quote", cue.Record, []string{"name"}); err == nil {
			cue.About = base.Str(r["name"])
		}
		out = append(out, cue)
	}
	if q.replied.Valid {
		out = append(out, Cue{Kind: "replied", At: q.replied.String})
	}
	for kind, deal := range map[string]sql.NullInt64{"stalled": q.stalled, "new_at_account": q.joined} {
		if !deal.Valid {
			continue
		}
		cue := Cue{Kind: kind, Record: deal.Int64}
		r, err := e.Get(ctx, v, "opportunity", deal.Int64, []string{"name", "last_activity_at"})
		if err != nil {
			return nil, err
		}
		cue.About, cue.At = base.Str(r["name"]), base.Str(r["last_activity_at"])
		if kind == "new_at_account" {
			cue.At = q.made.String
		}
		out = append(out, cue)
	}
	switch {
	case q.rank == 8:
		out = append(out, Cue{Kind: "untouched", At: q.at.String})
	case q.rank == 9:
		out = append(out, Cue{Kind: "quiet", At: q.at.String})
	}
	slices.SortStableFunc(out, func(a, b Cue) int { return cmp.Compare(slices.Index(Cues, a.Kind), slices.Index(Cues, b.Kind)) })
	return out, nil
}

// Outreach is what an agent leaves for a rep about one person: a draft (to go alone, as an
// answer in their thread, or as the first step of a sequence), or why it skipped them; what it
// found and the pages it read. The CRM writes the note on the person from it.
type Outreach struct {
	Person   int64    `json:"person_id"`
	Cue      string   `json:"cue"`
	Subject  string   `json:"subject"`
	Body     string   `json:"body"`
	Why      string   `json:"why"`
	Found    string   `json:"found"`
	Sources  []string `json:"sources"`
	Sequence int64    `json:"sequence_id"`
	ReplyTo  int64    `json:"reply_to"`
	Language string   `json:"language"`
	Skip     string   `json:"skip"`
}

// Worked is what an act on a prospect answers: its id, its state, and where the rep sees it.
type Worked struct {
	ID    int64  `json:"id"`
	State string `json:"state"`
	Note  int64  `json:"note_id,omitempty"`
}

var language = regexp.MustCompile(`^[a-z]{2,3}(-[A-Z]{2})?$`)

// person is a lead's or contact's object, refusing anything else, and whether they may be
// written to: an address, not opted out, not to be contacted, not bounced.
func (w *work) person(id int64) (string, map[string]any, error) {
	object := w.e.objectOf(w.Ctx, id)
	if object != "lead" && object != "contact" {
		return "", nil, base.RefusingOn("person_id", i18n.T("prospect.person", "Name a lead or a contact."))
	}
	_, row, err := w.Mine(object, id)
	if err != nil {
		return "", nil, err
	}
	var email sql.NullString
	var opted, dnc, bounced bool
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT email, has_opted_out_of_email, is_do_not_call, email_bounced_at IS NOT NULL FROM person WHERE id = ?`, id).Scan(&email, &opted, &dnc, &bounced); err != nil {
		return "", nil, err
	}
	switch {
	case !email.Valid:
		return "", nil, base.RefusingOn("person_id", i18n.T("prospect.no_email", "They have no email address."))
	case opted || dnc:
		return "", nil, base.RefusingOn("person_id", i18n.T("prospect.opted_out", "They asked not to be contacted."))
	case bounced:
		return "", nil, base.RefusingOn("person_id", i18n.T("prospect.bounced", "Mail to their address bounced."))
	case object == "lead" && row["converted_at"] != nil:
		return "", nil, base.RefusingOn("person_id", i18n.T("prospect.converted", "This lead was converted: work the contact."))
	}
	return object, row, nil
}

// StartProspect marks a person as being researched by the viewer's agent, so the rep sees it
// at work; a person already being researched is the viewer's from now on.
func (e *Engine) StartProspect(ctx context.Context, v *base.Viewer, person int64, cue string) (*Worked, error) {
	if err := e.mayProspect(v); err != nil {
		return nil, err
	}
	if cue != "" && !slices.Contains(Cues, cue) {
		return nil, base.RefusingOn("cue", i18n.T("prospect.cue", "A cue is one the queue gives: {cues}.", "cues", strings.Join(Cues, ", ")))
	}
	out := &Worked{State: "researching"}
	err := e.write(ctx, v, func(w *work) error {
		if _, _, err := w.person(person); err != nil {
			return err
		}
		if err := w.notWaiting(person); err != nil {
			return err
		}
		w.Events = append(w.Events, base.Event{Object: "prospect", ID: 0})
		return w.Tx.QueryRowContext(w.Ctx, `INSERT INTO prospect (person_id, user_id, cue, through, created_at, updated_at) VALUES (?1, ?2, nullif(?3, ''), nullif(?4, ''), ?5, ?5)
			ON CONFLICT (person_id) WHERE state IN ('researching', 'waiting') DO UPDATE SET user_id = ?2, cue = coalesce(nullif(?3, ''), cue), updated_at = ?5 RETURNING id`,
			person, v.ID, cue, v.Through, w.Now).Scan(&out.ID)
	})
	return out, err
}

// notWaiting refuses a person a draft already waits for.
func (w *work) notWaiting(person int64) error {
	if waits, err := w.some(`SELECT 1 FROM prospect WHERE person_id = ? AND state = 'waiting'`, person); err != nil || !waits {
		return err
	}
	return base.RefusingOn("person_id", i18n.T("prospect.waits", "A draft to them already waits for their rep: send or discard it first."))
}

// some says a query finds a row.
func (w *work) some(query string, args ...any) (bool, error) {
	var yes bool
	err := w.Tx.QueryRowContext(w.Ctx, "SELECT EXISTS ("+query+")", args...).Scan(&yes)
	return yes, err
}

// inSequence refuses a person who is in a sequence now.
func (w *work) inSequence(person int64) error {
	if in, err := w.some(`SELECT 1 FROM enrolment WHERE person_id = ? AND state = 'active'`, person); err != nil || !in {
		return err
	}
	return base.RefusingOn("person_id", i18n.T("prospect.in_sequence", "They are in a sequence already."))
}

// DraftOutreach leaves an agent's draft for the viewer to send, or with Skip says why it
// passed a person over; either way with one note on the person of what it found, why, and the
// pages it read. A draft is written from the playbook in use, so there must be one. With a
// sequence, the person is enrolled in it held: its first step is this mail, and nothing of it
// runs until the rep sends it.
func (e *Engine) DraftOutreach(ctx context.Context, v *base.Viewer, d Outreach) (*Worked, error) {
	if err := e.mayProspect(v); err != nil {
		return nil, err
	}
	c := e.Catalog()
	d.Subject, d.Body, d.Why, d.Found, d.Skip = strings.TrimSpace(d.Subject), strings.TrimSpace(d.Body), strings.TrimSpace(d.Why), strings.TrimSpace(d.Found), strings.TrimSpace(d.Skip)
	d.Language = cmp.Or(d.Language, c.Company.Language)
	var bad []base.FieldError
	say := func(field string, m i18n.Msg) { bad = append(bad, base.FieldError{Field: field, Text: m.String()}) }
	if d.Cue != "" && !slices.Contains(Cues, d.Cue) {
		say("cue", i18n.T("prospect.cue", "A cue is one the queue gives: {cues}.", "cues", strings.Join(Cues, ", ")))
	}
	if utf8.RuneCountInString(d.Found) > 2000 {
		say("found", i18n.T("prospect.found_long", "Keep what you found to a few lines: 2,000 characters at most."))
	}
	if d.Skip != "" {
		if utf8.RuneCountInString(d.Skip) > 300 {
			say("skip", i18n.T("prospect.why_long", "Say why in a line: 300 characters at most."))
		}
	} else {
		switch {
		case d.Subject == "" || utf8.RuneCountInString(d.Subject) > 255:
			say("subject", i18n.T("prospect.subject", "A subject, of 255 characters at most."))
		case strings.ContainsAny(d.Subject, "\r\n"):
			say("subject", i18n.T("prospect.subject_line", "A subject is one line."))
		}
		if d.Body == "" || utf8.RuneCountInString(d.Body) > 5000 {
			say("body", i18n.T("prospect.body", "A short email: 5,000 characters at most."))
		}
		if d.Why == "" || utf8.RuneCountInString(d.Why) > 300 {
			say("why", i18n.T("prospect.why", "Say in a line why now and why this email: 300 characters at most."))
		}
		if d.Found == "" {
			say("found", i18n.T("prospect.found", "Say what you found, in a few lines, for the note."))
		}
		if !language.MatchString(d.Language) {
			say("language", i18n.T("prospect.language", "A language is its code, like en or pt-BR."))
		}
		if d.Sequence != 0 && d.ReplyTo != 0 {
			say("reply_to", i18n.T("prospect.reply_or_sequence", "An answer in their thread goes alone, not as a sequence’s first step."))
		}
	}
	if len(bad) > 0 {
		return nil, &base.Error{Status: 400, Fields: bad}
	}
	if err := pagesRead("sources", d.Sources); err != nil {
		return nil, err
	}
	if d.Skip == "" {
		books, err := e.playbooks(ctx)
		if err != nil {
			return nil, err
		}
		if books.InUse == nil {
			return nil, base.Refusing(409, i18n.T("prospect.no_playbook", "There is no playbook to write from yet: an Admin writes it, or approves your draft, in Setup’s Prospecting."))
		}
		if d.ReplyTo != 0 && !e.Hears(ctx, v, d.ReplyTo) {
			return nil, base.RefusingOn("reply_to", i18n.T("prospect.reply_to", "Answer a message of theirs you can read: the queue’s reply_to."))
		}
	}
	out := &Worked{State: "waiting"}
	if d.Skip != "" {
		out.State = "skipped"
	}
	err := e.write(ctx, v, func(w *work) error {
		if _, _, err := w.person(d.Person); err != nil {
			return err
		}
		if err := w.notWaiting(d.Person); err != nil {
			return err
		}
		var enrolment any
		if d.Sequence != 0 && d.Skip == "" {
			id, err := w.holdIn(d.Sequence, d.Person)
			if err != nil {
				return err
			}
			enrolment = id
		} else if d.Skip == "" {
			if err := w.inSequence(d.Person); err != nil {
				return err
			}
		}
		var replyTo any
		if d.ReplyTo != 0 && d.Skip == "" {
			replyTo = d.ReplyTo
		}
		why := cmp.Or(d.Skip, d.Why)
		sources, _ := json.Marshal(append([]string{}, d.Sources...))
		if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO prospect (person_id, user_id, state, cue, why, found, sources, subject, body, language, reply_to_id, enrolment_id, through, created_at, updated_at, decided_at)
			VALUES (?1, ?2, ?3, nullif(?4, ''), ?5, ?6, ?7, ?8, ?9, ?10, ?11, ?12, nullif(?13, ''), ?14, ?14, CASE WHEN ?3 = 'skipped' THEN ?14 END)
			ON CONFLICT (person_id) WHERE state IN ('researching', 'waiting') DO UPDATE SET user_id = ?2, state = ?3, cue = coalesce(nullif(?4, ''), cue), why = ?5, found = ?6, sources = ?7,
				subject = ?8, body = ?9, language = ?10, reply_to_id = ?11, enrolment_id = ?12, through = nullif(?13, ''), updated_at = ?14, decided_at = excluded.decided_at RETURNING id`,
			d.Person, v.ID, out.State, d.Cue, why, d.Found, string(sources), d.Subject, d.Body, d.Language, replyTo, enrolment, v.Through, w.Now).Scan(&out.ID); err != nil {
			return err
		}
		lang := c.Company.Language
		lines := []string{}
		if d.Found != "" {
			lines = append(lines, d.Found, "")
		}
		if d.Skip != "" {
			lines = append(lines, i18n.T("prospect.note_skipped", "Skipped: {why}", "why", d.Skip).In(lang))
		} else {
			lines = append(lines, i18n.T("prospect.note_why", "Why now: {why}", "why", d.Why).In(lang), i18n.T("prospect.note_drafted", "Drafted for you to send: {subject}", "subject", d.Subject).In(lang))
		}
		if len(d.Sources) > 0 {
			lines = append(lines, "", i18n.T("prospect.note_sources", "Pages read:").In(lang))
		}
		note, err := w.logActivity(Activity{Kind: "note", Records: []int64{d.Person}, Subject: i18n.T("prospect.note_subject", "Prospecting").In(lang),
			Body: strings.Join(append(lines, d.Sources...), "\n")}, nil)
		out.Note = note.Item
		w.Events = append(w.Events, base.Event{Object: "prospect", ID: 0})
		return err
	})
	return out, err
}

// holdIn enrols a person in a sequence whose first step is mail, held: no mailbox and nothing
// due until their rep sends the draft that is that step.
func (w *work) holdIn(sequence, person int64) (int64, error) {
	var first sql.NullInt64
	var kind sql.NullString
	var active bool
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT s.is_active, t.id, t.kind FROM sequence s LEFT JOIN sequence_step t ON t.sequence_id = s.id AND t.position = (SELECT min(position) FROM sequence_step WHERE sequence_id = s.id)
		WHERE s.id = ?`, sequence).Scan(&active, &first, &kind); err != nil {
		return 0, base.CmpErr(base.Ignore(err, sql.ErrNoRows), base.RefusingOn("sequence_id", i18n.T("prospect.no_sequence", "There’s no such sequence.")))
	}
	switch {
	case !active:
		return 0, base.RefusingOn("sequence_id", i18n.T("prospect.sequence_off", "This sequence is switched off."))
	case kind.String != "mail":
		return 0, base.RefusingOn("sequence_id", i18n.T("prospect.sequence_mail", "Pick a sequence whose first step is mail: your draft is that mail."))
	}
	if err := w.inSequence(person); err != nil {
		return 0, err
	}
	var id int64
	err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO enrolment (sequence_id, person_id, user_id, next_step_id, enrolled_at) VALUES (?, ?, ?, ?, ?) RETURNING id`,
		sequence, person, w.V.ID, first.Int64, w.Now).Scan(&id)
	w.Events = append(w.Events, base.Event{Object: "sequence", ID: 0})
	return id, err
}

// Prospect is one person an agent worked, as the Prospecting page shows them.
type Prospect struct {
	ID         int64    `json:"id"`
	Person     int64    `json:"person_id"`
	Object     string   `json:"object"`
	Name       string   `json:"name"`
	Title      any      `json:"title"`
	Company    any      `json:"company"`
	To         any      `json:"to"`
	State      string   `json:"state"` // researching, waiting, sent, replied, discarded, skipped
	Cue        *string  `json:"cue"`
	Why        string   `json:"why"`
	Found      string   `json:"found"`
	Sources    []string `json:"sources"`
	Subject    string   `json:"subject"`
	Body       string   `json:"body"`
	Language   string   `json:"language"`
	ReplyTo    *int64   `json:"reply_to"`
	Sequence   *string  `json:"sequence"`
	SequenceID *int64   `json:"sequence_id"`
	Stopped    *string  `json:"stopped"` // why a held enrolment stopped before it was sent
	User       int64    `json:"user_id"`
	Through    *string  `json:"through"`
	Created    string   `json:"created_at"`
	Updated    string   `json:"updated_at"`
	Decided    *string  `json:"decided_at"`
	URL        string   `json:"url"`
}

// Prospects is a rep's Prospecting page: everyone their agent is working or worked in the last
// 30 days, and every draft still waiting, the latest first, with how many in each state.
type Prospects struct {
	Owner    int64          `json:"owner_id"`
	Playbook bool           `json:"playbook"`
	Counts   map[string]int `json:"counts"`
	People   []Prospect     `json:"people"`
}

// Prospecting is owner's page as the viewer may read it: only people they may read. With one,
// that prospect alone, however old.
func (e *Engine) Prospecting(ctx context.Context, v *base.Viewer, owner, one int64) (*Prospects, error) {
	owner = cmp.Or(owner, v.ID)
	if err := e.readsWhose(v, owner); err != nil {
		return nil, err
	}
	books, err := e.playbooks(ctx)
	if err != nil {
		return nil, err
	}
	out := &Prospects{Owner: owner, Playbook: books.InUse != nil, Counts: map[string]int{}, People: []Prospect{}}
	var all []Prospect
	by := map[string][]any{}
	if err := base.Each(ctx, e.DB(), `SELECT x.id, x.person_id, o.name, x.state, x.cue, x.why, x.found, x.sources, x.subject, x.body, x.language, x.reply_to_id, n.sequence_id, s.name,
			CASE WHEN n.state = 'stopped' AND x.state = 'waiting' THEN n.stop_reason END, x.user_id, x.through, x.created_at, x.updated_at, x.decided_at,
			x.state = 'sent' AND (n.stop_reason IS 'replied' OR EXISTS (SELECT 1 FROM conversation_link l JOIN conversation c ON c.id = l.conversation_id AND (c.private_user_id IS NULL OR c.private_user_id = ?3)
				JOIN item i ON i.conversation_id = c.id AND i.kind = 'email' AND i.direction = 'in' WHERE l.record_id = x.person_id AND coalesce(i.created_at, i.occurred_at) >= x.decided_at))
		FROM prospect x JOIN record pr ON pr.id = x.person_id AND pr.deleted_at IS NULL JOIN _object o ON o.id = pr.object_id
		LEFT JOIN enrolment n ON n.id = x.enrolment_id LEFT JOIN sequence s ON s.id = n.sequence_id
		WHERE x.user_id = ?1 AND (x.id = ?2 OR ?2 = 0 AND (x.state IN ('researching', 'waiting') OR x.updated_at >= ?4)) ORDER BY x.updated_at DESC, x.id DESC LIMIT 200`,
		[]any{owner, one, v.Self(), e.Now().Add(-quietAfter).UTC().Format(base.Stamp)}, func(rows *sql.Rows) error {
			var p Prospect
			var sources string
			var replied bool
			if err := rows.Scan(&p.ID, &p.Person, &p.Object, &p.State, &p.Cue, &p.Why, &p.Found, &sources, &p.Subject, &p.Body, &p.Language, &p.ReplyTo, &p.SequenceID, &p.Sequence,
				&p.Stopped, &p.User, &p.Through, &p.Created, &p.Updated, &p.Decided, &replied); err != nil {
				return err
			}
			if replied {
				p.State = "replied"
			}
			all, by[p.Object] = append(all, p), append(by[p.Object], p.Person)
			return json.Unmarshal([]byte(sources), &all[len(all)-1].Sources)
		}); err != nil {
		return nil, err
	}
	c := e.Catalog()
	people := map[int64]map[string]any{}
	for object, ids := range by {
		o := c.ByName[object]
		asked := []string{"name"}
		for _, name := range []string{"title", "email", map[string]string{"lead": "company", "contact": "account_id"}[object]} {
			if e.Access.Field(v, o.Field(name)) != "hidden" {
				asked = append(asked, name)
			}
		}
		for at := 0; at < len(ids); at += 200 {
			page, err := e.List(ctx, v, base.Query{Object: object, Fields: asked, Filters: []base.Filter{{Field: "id", Op: "in", Value: ids[at:min(at+200, len(ids))]}}, Limit: 200})
			if err != nil {
				return nil, err
			}
			for _, r := range page.Records {
				people[r["id"].(int64)] = r
			}
		}
	}
	for _, p := range all {
		r := people[p.Person]
		if r == nil {
			continue
		}
		p.Name, p.Title, p.To, p.Company = base.Str(r["name"]), r["title"], r["email"], cmp.Or(r["company"], r["account_id.name"])
		p.URL = e.Address(fmt.Sprintf("/o/%s/%d", p.Object, p.Person))
		out.Counts[p.State]++
		out.People = append(out.People, p)
	}
	return out, nil
}

// draftOf is a waiting draft of the viewer's, as it is sent.
type draftOf struct {
	person, enrolment, replyTo sql.NullInt64
	subject, body, stopped     sql.NullString
}

// ChangeOutreach changes the words of a draft of the viewer's that waits.
func (e *Engine) ChangeOutreach(ctx context.Context, v *base.Viewer, id int64, subject, body string) (*Worked, error) {
	if err := e.mayProspect(v); err != nil {
		return nil, err
	}
	if err := words(subject, body); err != nil {
		return nil, err
	}
	err := e.write(ctx, v, func(w *work) error {
		res, err := w.Tx.ExecContext(w.Ctx, `UPDATE prospect SET subject = ?, body = ?, updated_at = ? WHERE id = ? AND user_id = ? AND state = 'waiting'`, strings.TrimSpace(subject), strings.TrimSpace(body), w.Now, id, v.ID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return noDraft()
		}
		w.Events = append(w.Events, base.Event{Object: "prospect", ID: 0})
		return nil
	})
	return &Worked{ID: id, State: "waiting"}, err
}

func noDraft() error {
	return base.Refusing(404, i18n.T("prospect.no_draft", "There’s no such draft of yours waiting."))
}

func words(subject, body string) error {
	var bad []base.FieldError
	if s := strings.TrimSpace(subject); s == "" || utf8.RuneCountInString(s) > 255 || strings.ContainsAny(s, "\r\n") {
		bad = append(bad, base.FieldError{Field: "subject", Text: i18n.T("prospect.subject", "A subject, of 255 characters at most.").String()})
	}
	if b := strings.TrimSpace(body); b == "" || utf8.RuneCountInString(b) > 5000 {
		bad = append(bad, base.FieldError{Field: "body", Text: i18n.T("prospect.body", "A short email: 5,000 characters at most.").String()})
	}
	if len(bad) > 0 {
		return &base.Error{Status: 400, Fields: bad}
	}
	return nil
}

// Refusal is why one of several was not done.
type Refusal struct {
	ID  int64  `json:"id"`
	Why string `json:"why"`
}

// SentOutreach is what sending did: the drafts that went, and those refused with why.
type SentOutreach struct {
	Sent    []int64   `json:"sent"`
	Refused []Refusal `json:"refused"`
}

// SendOutreach sends the viewer's waiting drafts as they stand: one alone from their mailbox,
// or a held enrolment started, its first mail these words, inside its sending hours. A person
// who since asked not to be contacted, or whose held sequence stopped, is refused. lang is
// the viewer's, for the refusals.
func (e *Engine) SendOutreach(ctx context.Context, v *base.Viewer, ids []int64, lang string) (*SentOutreach, error) {
	if err := e.mayProspect(v); err != nil {
		return nil, err
	}
	if len(ids) == 0 || len(ids) > 50 {
		return nil, base.RefusingOn("ids", i18n.T("prospect.send_many", "Send 1 to 50 drafts at a time."))
	}
	out := &SentOutreach{Sent: []int64{}, Refused: []Refusal{}}
	for _, id := range ids {
		if err := e.sendOne(ctx, v, id); err != nil {
			refusal, is := err.(*base.Error)
			if !is {
				return nil, err
			}
			out.Refused = append(out.Refused, Refusal{id, refusal.In(lang)})
			continue
		}
		out.Sent = append(out.Sent, id)
	}
	return out, nil
}

func (e *Engine) sendOne(ctx context.Context, v *base.Viewer, id int64) error {
	var d draftOf
	if err := e.DB().QueryRowContext(ctx, `SELECT x.person_id, x.enrolment_id, x.reply_to_id, x.subject, x.body, CASE WHEN n.state <> 'active' THEN coalesce(n.stop_reason, n.state) END
		FROM prospect x LEFT JOIN enrolment n ON n.id = x.enrolment_id WHERE x.id = ? AND x.user_id = ? AND x.state = 'waiting'`, id, v.ID).Scan(&d.person, &d.enrolment, &d.replyTo, &d.subject, &d.body, &d.stopped); err != nil {
		return base.CmpErr(base.Ignore(err, sql.ErrNoRows), noDraft())
	}
	var opted bool
	if err := e.DB().QueryRowContext(ctx, `SELECT has_opted_out_of_email OR is_do_not_call OR email_bounced_at IS NOT NULL FROM person WHERE id = ?`, d.person.Int64).Scan(&opted); err != nil {
		return err
	}
	switch {
	case opted:
		return base.Refusing(409, i18n.T("prospect.opted_out_since", "They asked not to be contacted, or their address bounced, since this was drafted: discard it."))
	case d.stopped.Valid:
		return base.Refusing(409, i18n.T("prospect.stopped", "Its sequence stopped for them ({why}) since this was drafted: discard it.", "why", d.stopped.String))
	}
	if !d.enrolment.Valid {
		if _, err := e.SendEmail(ctx, v, Draft{Record: d.person.Int64, Person: d.person.Int64, Subject: d.subject.String, Body: d.body.String, ReplyTo: d.replyTo.Int64, Key: fmt.Sprint("prospect-", id)}); err != nil {
			return err
		}
		return e.decided(ctx, v, id, "sent")
	}
	var box int64
	if err := e.DB().QueryRowContext(ctx, `SELECT m.id FROM mailbox m JOIN connection n ON n.id = m.connection_id WHERE m.kind = 'personal' AND m.user_id = ? AND m.is_active = 1 AND n.state = 'connected'
		ORDER BY m.id LIMIT 1`, v.ID).Scan(&box); err != nil {
		return base.CmpErr(base.Ignore(err, sql.ErrNoRows), base.Refusing(409, i18n.T("prospect.no_mailbox", "Connect your mailbox in Connections first: the sequence’s mail goes from it.")))
	}
	if err := e.write(ctx, v, func(w *work) error {
		w.Events = append(w.Events, base.Event{Object: "sequence", ID: 0})
		return w.Exec(`UPDATE enrolment SET mailbox_id = ?, next_at = ? WHERE id = ? AND state = 'active'`, box, w.Now, d.enrolment.Int64)
	}); err != nil {
		return err
	}
	if err := e.decided(ctx, v, id, "sent"); err != nil {
		return err
	}
	return e.soon(ctx, "sequence", "")
}

// decided puts a waiting draft in its end state.
func (e *Engine) decided(ctx context.Context, v *base.Viewer, id int64, state string) error {
	return e.write(ctx, v, func(w *work) error {
		w.Events = append(w.Events, base.Event{Object: "prospect", ID: 0})
		return w.Exec(`UPDATE prospect SET state = ?, updated_at = ?2, decided_at = ?2 WHERE id = ?3 AND state = 'waiting'`, state, w.Now, id)
	})
}

// DiscardOutreach throws away a waiting draft of the viewer's; a held enrolment goes with it,
// never having started.
func (e *Engine) DiscardOutreach(ctx context.Context, v *base.Viewer, id int64) (*Worked, error) {
	if err := e.mayProspect(v); err != nil {
		return nil, err
	}
	err := e.write(ctx, v, func(w *work) error {
		var enrolment sql.NullInt64
		if err := w.Tx.QueryRowContext(w.Ctx, `UPDATE prospect SET state = 'discarded', updated_at = ?1, decided_at = ?1 WHERE id = ?2 AND user_id = ?3 AND state = 'waiting' RETURNING enrolment_id`,
			w.Now, id, v.ID).Scan(&enrolment); err != nil {
			return base.CmpErr(base.Ignore(err, sql.ErrNoRows), noDraft())
		}
		w.Events = append(w.Events, base.Event{Object: "prospect", ID: 0}, base.Event{Object: "sequence", ID: 0})
		return w.Exec(`DELETE FROM enrolment WHERE id = ? AND state = 'active' AND NOT EXISTS (SELECT 1 FROM enrolment_step WHERE enrolment_id = ?1)`, enrolment)
	})
	return &Worked{ID: id, State: "discarded"}, err
}
