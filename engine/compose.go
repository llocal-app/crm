package engine

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

// Writing from the CRM: a message on a record, from a template or not, with merge fields, the
// person's signature, files from the record and "send later"; logged at once, sent through
// the person's own mailbox by the outbox, never SMTP. Templates are one home for the
// composer, flows, sequences and case replies. And what a person does with mail the CRM kept:
// mark a thread private, stop logging an address, save the whole of a message to a record,
// make a contact of a sender at a known account.

// Draft is a message as the composer sends it.
type Draft struct {
	Record   int64    `json:"record_id"` // the record it is written on
	Person   int64    `json:"person_id"` // a lead or contact it is to, whose address it goes to
	To       []string `json:"to"`
	Cc       []string `json:"cc"`
	Bcc      []string `json:"bcc"`
	Subject  string   `json:"subject"`
	Body     string   `json:"body"`
	Template *int64   `json:"template_id"`
	Files    []int64  `json:"file_ids"` // files on the record
	ReplyTo  int64    `json:"reply_to"` // a message it answers, in its thread
	SendAt   string   `json:"send_at"`  // send later: 2026-12-08T15:00:00Z
	Key      string   `json:"key"`      // the composer's own for this message: sent twice with one key, it goes once
	// Quote is a quote the message sends, written on its opportunity (or on the quote, when it
	// has none): sending shares it, and QuoteLink in the words becomes its customer's link.
	// Share is the quote as its owner reads it, which the main package draws.
	Quote  int64                                     `json:"quote_id"`
	Share  func(owner *base.Viewer) (*Shared, error) `json:"-"`
	Object string                                    `json:"-"`
}

// QuoteLink is where a quote's link goes in the words of the mail that sends it.
const QuoteLink = "{{Quote.Link}}"

// Drafted is a message filled in: its merge fields worked out, the signature under it.
type Drafted struct {
	From    string   `json:"from"`
	System  string   `json:"system"` // the system the mailbox it goes from is at: google, microsoft, or standin, which mails nobody
	To      []string `json:"to"`
	Cc      []string `json:"cc"`
	Bcc     []string `json:"bcc"`
	Subject string   `json:"subject"`
	Body    string   `json:"body"`
	// Unfilled are the merge fields the record has nothing for, each left as it was written
	// ({{Lead.FirstName}}): the composer shows it as a chip to write over, and nothing is sent
	// while one is left.
	Unfilled []string `json:"unfilled"`
	// OptedOut are the addresses it goes to whose people asked for no automatic mail: mail
	// written by hand still goes, and the composer shows it beside the To line.
	OptedOut []string `json:"opted_out"`
}

// fill works out a text's merge fields on a record as the viewer reads it. With gaps, a field
// the record has nothing for stays as it was written and is named there.
func (e *Engine) fill(ctx context.Context, v *base.Viewer, object string, id int64, text string, gaps *[]string) (string, error) {
	c := e.Catalog()
	o := c.ByName[object]
	if o == nil || !strings.Contains(text, "{{") {
		return text, nil
	}
	parts, err := e.MergeParts(c, o, text)
	if err != nil {
		return "", err
	}
	if _, err := e.Get(ctx, v, object, id, []string{"id"}); err != nil {
		return "", err
	}
	on := e.OnRecord(ctx, c, v, o, id)
	var b strings.Builder
	for _, p := range parts {
		if p.Formula == nil {
			b.WriteString(p.Text)
			continue
		}
		said := ""
		if p.Field != nil && p.Field.Type == "lookup" {
			// What it points at is named only when it is theirs to read.
			got, err := on.Value(base.Ref{Path: []string{p.Field.Name}, Field: "name"})
			if err != nil {
				return "", err
			}
			said = base.Str(got)
		} else if p.Field != nil {
			got, err := on.Value(base.Ref{Field: p.Field.Name})
			if err != nil {
				return "", err
			}
			said = c.Said(ctx, e.DB(), p.Field, got)
		} else if got, err := p.Formula.Eval(on); err != nil {
			return "", err
		} else if got != nil {
			said = fmt.Sprint(got)
		}
		if said == "" && gaps != nil {
			if said = p.Raw; !slices.Contains(*gaps, p.Raw) {
				*gaps = append(*gaps, p.Raw)
			}
		}
		b.WriteString(said)
	}
	return b.String(), nil
}

// Draft fills in a message, writing nothing: a template's words or the person's own, merge
// fields worked out on the record (or on the person it is to, when the template is theirs),
// and their signature under it. A merge field the record has nothing for is left as written
// and named in Unfilled.
func (e *Engine) Draft(ctx context.Context, v *base.Viewer, d Draft) (*Drafted, error) {
	return e.draft(ctx, v, d, true)
}

// draft is Draft; without gaps a merge field with nothing to fill it is left out, as mail no
// person reads before it goes must be.
func (e *Engine) draft(ctx context.Context, v *base.Viewer, d Draft, gaps bool) (*Drafted, error) {
	if v == nil || v.ID == 0 {
		return nil, base.Refuse(403, "Sign in to write mail.")
	}
	object := cmp.Or(d.Object, e.objectOf(ctx, d.Record))
	if object == "" {
		return nil, &base.Error{Status: 400, Fields: []base.FieldError{{Field: "record_id", Text: "Write mail on a record."}}}
	}
	if _, err := e.Get(ctx, v, object, d.Record, []string{"id"}); err != nil {
		return nil, err
	}
	out := &Drafted{To: []string{}, Cc: []string{}, Bcc: []string{}, Unfilled: []string{}, Subject: d.Subject, Body: d.Body}
	if d.Quote != 0 {
		q, err := e.Get(ctx, v, "quote", d.Quote, []string{"opportunity_id"})
		if err != nil {
			return nil, err
		}
		if on, _ := q["opportunity_id"].(int64); d.Record != d.Quote && d.Record != on {
			return nil, &base.Error{Status: 400, Fields: []base.FieldError{{Field: "quote_id", Text: "Send a quote from its own opportunity."}}}
		}
	}
	var unfilled *[]string
	if gaps {
		unfilled = &out.Unfilled
	}
	on, id := object, d.Record
	if d.Template != nil {
		var subject, body string
		var of sql.NullString
		if err := e.DB().QueryRowContext(ctx, `SELECT t.subject, t.body, o.name FROM email_template t LEFT JOIN _object o ON o.id = t.object_id WHERE t.id = ? AND (t.user_id = ? OR t.user_id IS NULL OR t.folder_id IS NOT NULL)`,
			*d.Template, v.ID).Scan(&subject, &body, &of); err != nil {
			return nil, base.CmpErr(base.Ignore(err, sql.ErrNoRows), &base.Error{Status: 400, Fields: []base.FieldError{{Field: "template_id", Text: "Pick one of your templates or a shared one."}}})
		}
		out.Subject, out.Body = cmp.Or(d.Subject, subject), cmp.Or(d.Body, body)
		if of.Valid && of.String != object {
			if d.Person == 0 || e.objectOf(ctx, d.Person) != of.String {
				return nil, &base.Error{Status: 400, Fields: []base.FieldError{{Field: "template_id", Text: "This template's merge fields are a " + strings.ReplaceAll(of.String, "_", " ") + "'s: write it to one."}}}
			}
			on, id = of.String, d.Person
		}
	}
	var err error
	if out.Subject, err = e.fill(ctx, v, on, id, out.Subject, unfilled); err != nil {
		return nil, &base.Error{Status: 400, Fields: []base.FieldError{{Field: "subject", Text: err.Error()}}}
	}
	// The quote's link is no field of the record: it is made as the mail goes.
	parts := []string{out.Body}
	if d.Quote != 0 {
		parts = strings.Split(out.Body, QuoteLink)
	}
	for i := range parts {
		if parts[i], err = e.fill(ctx, v, on, id, parts[i], unfilled); err != nil {
			return nil, &base.Error{Status: 400, Fields: []base.FieldError{{Field: "body", Text: err.Error()}}}
		}
	}
	out.Body = strings.Join(parts, QuoteLink)
	var signature string
	if err := base.Ignore(e.DB().QueryRowContext(ctx, `SELECT signature FROM user_setting WHERE user_id = ?`, v.ID).Scan(&signature), sql.ErrNoRows); err != nil {
		return nil, err
	}
	if signature = strings.TrimSpace(signature); signature != "" && !strings.Contains(out.Body, signature) {
		out.Body = strings.TrimRight(out.Body, "\n ") + "\n\n" + signature
	}
	for _, list := range []struct {
		in  []string
		out *[]string
	}{{d.To, &out.To}, {d.Cc, &out.Cc}, {d.Bcc, &out.Bcc}} {
		for _, a := range list.in {
			if a = strings.ToLower(strings.TrimSpace(a)); a != "" && !slices.Contains(*list.out, a) {
				*list.out = append(*list.out, a)
			}
		}
	}
	for _, p := range []int64{d.Person, d.Record} {
		o := e.Catalog().ByName[e.objectOf(ctx, p)]
		if o != nil && o.Table == "person" && (len(out.To) == 0 || p == d.Person) {
			// A lead's or contact's address, as the writer may read it.
			if _, err := e.Get(ctx, v, o.Name, p, []string{"id"}); err != nil {
				return nil, err
			}
			email, err := e.ValueAt(ctx, e.DB(), e.Catalog(), v, o, p, "email")
			if err != nil {
				return nil, err
			}
			if a := base.Str(email); a != "" && !slices.Contains(out.To, a) {
				out.To = append(out.To, a)
			}
		}
	}
	if err := base.Ignore(e.DB().QueryRowContext(ctx, `SELECT m.address, g.kind FROM mailbox m JOIN connection n ON n.id = m.connection_id JOIN integration g ON g.id = n.integration_id
		WHERE m.kind = 'personal' AND m.user_id = ? AND m.is_active = 1 AND n.state = 'connected' ORDER BY m.id LIMIT 1`, v.ID).Scan(&out.From, &out.System), sql.ErrNoRows); err != nil {
		return nil, err
	}
	out.OptedOut = []string{}
	for _, a := range slices.Concat(out.To, out.Cc, out.Bcc) {
		if no, err := e.optedOut(ctx, e.DB(), a); err != nil {
			return nil, err
		} else if no {
			out.OptedOut = append(out.OptedOut, a)
		}
	}
	return out, nil
}

// Sent is what sending did: the item that logs it, when it goes, and in words what happens.
type Sent struct {
	Item   int64  `json:"id"`
	SendAt string `json:"send_at"`
	Says   string `json:"says"`
}

// SendEmail writes a message from a record, logs it on the record at once, and puts it in the
// outbox to go from the person's own mailbox, now or at send_at.
func (e *Engine) SendEmail(ctx context.Context, v *base.Viewer, d Draft) (*Sent, error) {
	got, err := e.Draft(ctx, v, d)
	if err != nil {
		return nil, err
	}
	if got.From == "" {
		return nil, base.Refuse(409, "Connect your mailbox in Connections first: mail goes from it.")
	}
	if len(d.Key) > 64 {
		return nil, &base.Error{Status: 400, Fields: []base.FieldError{{Field: "key", Text: "A message's key is 64 characters at most."}}}
	}
	if d.Key != "" {
		// The same message sent again (a second press, a request tried again) is the one already written.
		out := &Sent{}
		err := e.DB().QueryRowContext(ctx, `SELECT item_id, send_at FROM outbox WHERE user_id = ? AND send_key = ? AND item_id IS NOT NULL`, v.ID, d.Key).Scan(&out.Item, &out.SendAt)
		if err == nil {
			out.Says = "Goes from " + got.From + "."
			return out, nil
		} else if err != sql.ErrNoRows {
			return nil, err
		}
	}
	var bad []base.FieldError
	everyone := slices.Concat(got.To, got.Cc, got.Bcc)
	if len(got.To) == 0 || len(everyone) > 50 || slices.ContainsFunc(everyone, func(a string) bool { return !base.EmailForm.MatchString(a) || len(a) > 254 }) {
		bad = append(bad, base.FieldError{Field: "to", Text: "Send to one to fifty email addresses."})
	}
	if len(got.Unfilled) > 0 {
		bad = append(bad, base.FieldError{Field: "body", Text: "This record has nothing for " + strings.Join(got.Unfilled, ", ") + ": write it in, or take it out."})
	}
	if strings.TrimSpace(got.Subject) == "" || len(got.Subject) > 255 {
		bad = append(bad, base.FieldError{Field: "subject", Text: "A subject, of 255 characters at most."})
	}
	if len(got.Body) > 64<<10 {
		bad = append(bad, base.FieldError{Field: "body", Text: "A message is 64 KB of text at most."})
	}
	at := e.Now()
	if d.SendAt != "" {
		if t, err := time.Parse(time.RFC3339, d.SendAt); err != nil || t.After(e.Now().AddDate(1, 0, 0)) {
			bad = append(bad, base.FieldError{Field: "send_at", Text: "Send later at a time within a year, like 2026-12-08T15:00:00Z."})
		} else {
			at = later(t, e.Now())
		}
	}
	if len(d.Files) > 10 {
		bad = append(bad, base.FieldError{Field: "file_ids", Text: "Attach ten files at most."})
	}
	if len(bad) > 0 {
		return nil, &base.Error{Status: 400, Fields: bad}
	}
	var conversation int64
	var replyRef string
	if d.ReplyTo != 0 {
		if !e.Hears(ctx, v, d.ReplyTo) {
			return nil, &base.Error{Status: 400, Fields: []base.FieldError{{Field: "reply_to", Text: "Answer a message you can read."}}}
		}
		var r sql.NullString
		if err := e.DB().QueryRowContext(ctx, `SELECT i.conversation_id, i.ref FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.id = ? AND i.kind = 'email' AND c.kind = 'email'`, d.ReplyTo).Scan(
			&conversation, &r); err != nil {
			return nil, base.CmpErr(base.Ignore(err, sql.ErrNoRows), &base.Error{Status: 400, Fields: []base.FieldError{{Field: "reply_to", Text: "Answer a message in a mail thread."}}})
		}
		replyRef = r.String
	}
	var box int64
	if err := e.DB().QueryRowContext(ctx, `SELECT m.id FROM mailbox m WHERE m.address = ?`, got.From).Scan(&box); err != nil {
		return nil, err
	}
	var quote *aShare
	if d.Quote != 0 {
		if quote, err = e.sharing(ctx, v, d.Quote, d.Share); err != nil {
			return nil, err
		}
	}
	out := &Sent{SendAt: at.UTC().Format(base.Stamp)}
	err = e.write(ctx, v, func(w *work) error {
		// A quote goes shared: its newest version's link stands where the words left room for it.
		if quote != nil {
			version, err := w.share(quote)
			if err != nil {
				return err
			}
			link, err := e.link("quote", version)
			if err != nil {
				return err
			}
			got.Body = strings.ReplaceAll(got.Body, QuoteLink, link)
		}
		for _, f := range d.Files {
			var on int64
			if err := w.Tx.QueryRowContext(w.Ctx, `SELECT record_id FROM file WHERE id = ?`, f).Scan(&on); err != nil || on != d.Record {
				return base.CmpErr(base.Ignore(err, sql.ErrNoRows), &base.Error{Status: 400, Fields: []base.FieldError{{Field: "file_ids", Text: "Attach files that are on this record."}}})
			}
		}
		var err error
		if out.Item, err = w.compose(got.To, got.Cc, got.Subject, got.Body, d.Files, conversation, replyRef, []int64{d.Record}, at, "message", box); err != nil {
			return err
		}
		for _, a := range got.Bcc {
			end, _, _, err := w.address(a, "")
			if err != nil {
				return err
			}
			if err := w.Exec(`INSERT INTO participant (item_id, endpoint_id, role) VALUES (?, ?, 'bcc') ON CONFLICT DO NOTHING`, out.Item, end); err != nil {
				return err
			}
		}
		bcc, _ := json.Marshal(got.Bcc)
		return w.Exec(`UPDATE outbox SET bcc_addresses = ?, send_key = nullif(?, '') WHERE item_id = ?`, string(bcc), d.Key, out.Item)
	})
	if err != nil {
		return nil, err
	}
	if !at.After(e.Now()) {
		if err := e.soon(ctx, "send_mail", ""); err != nil {
			return nil, err
		}
	}
	out.Says = "Goes from " + got.From + " within a minute."
	if at.After(e.Now().Add(time.Minute)) {
		out.Says = "Goes from " + got.From + " at " + out.SendAt + "."
	}
	return out, nil
}

// compose writes a message the CRM sends: its thread (a new one, or the one it answers), the
// item that logs it as waiting, the records it is put on and the people it is to with their
// accounts, and its row in the outbox.
func (w *work) compose(to, cc []string, subject, body string, files []int64, conversation int64, replyRef string, on []int64, at time.Time, purpose string, box int64) (int64, error) {
	var from string
	if err := w.Tx.QueryRowContext(w.Ctx, `SELECT address FROM mailbox WHERE id = ?`, box).Scan(&from); err != nil {
		return 0, err
	}
	if conversation == 0 {
		if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO conversation (kind, subject, created_at) VALUES ('email', ?, ?) RETURNING id`, cut(strings.Join(strings.Fields(subject), " "), 255), w.Now).Scan(&conversation); err != nil {
			return 0, err
		}
	}
	end := func(list []string) ([]int64, error) {
		var out []int64
		for _, a := range list {
			id, person, _, err := w.address(a, "")
			if err != nil {
				return nil, err
			}
			out = append(out, id)
			if person.Valid {
				on = append(on, -person.Int64)
			} else {
				var p int64
				if err := w.Tx.QueryRowContext(w.Ctx, `SELECT p.id FROM person p JOIN record r ON r.id = p.id WHERE p.email = ? AND r.deleted_at IS NULL LIMIT 1`, a).Scan(&p); err == nil {
					on = append(on, -p)
					if err := w.Exec(`UPDATE endpoint SET person_id = ? WHERE id = ? AND user_id IS NULL AND person_id IS NULL`, p, id); err != nil {
						return nil, err
					}
				} else if err != sql.ErrNoRows {
					return nil, err
				}
			}
		}
		return out, nil
	}
	toEnds, err := end(to)
	if err != nil {
		return 0, err
	}
	ccEnds, err := end(cc)
	if err != nil {
		return 0, err
	}
	sender, _, _, err := w.address(from, w.V.Name)
	if err != nil {
		return 0, err
	}
	item, err := w.say(conversation, said{kind: "email", direction: "out", public: true, at: w.Now, ref: "rfc822:" + messageID(from), replyTo: replyRef, mailbox: box, delivery: "waiting",
		files: len(files) > 0, body: body, from: sender, to: toEnds, cc: ccEnds})
	if err != nil {
		return 0, err
	}
	for _, r := range on {
		if r > 0 {
			if err := w.link(conversation, r, "put", nil); err != nil {
				return 0, err
			}
			continue
		}
		person := -r
		if err := w.link(conversation, person, "participant", nil); err != nil {
			return 0, err
		}
		var account sql.NullInt64
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT account_id FROM person WHERE id = ?`, person).Scan(&account); err != nil {
			return 0, err
		}
		if account.Valid {
			if err := w.link(conversation, account.Int64, "account", person); err != nil {
				return 0, err
			}
		}
	}
	for _, r := range on {
		if r > 0 {
			if err := w.Exec(`UPDATE record SET last_activity_at = ? WHERE id = ?`, w.Now, r); err != nil {
				return 0, err
			}
		}
	}
	raw, _ := json.Marshal(append([]int64{}, files...))
	toJSON, _ := json.Marshal(to)
	ccJSON, _ := json.Marshal(append([]string{}, cc...))
	return item, w.Exec(`INSERT INTO outbox (purpose, mailbox_id, user_id, to_addresses, cc_addresses, subject, body, file_ids, reply_to_ref, item_id, created_at, send_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, nullif(?, ''), ?, ?, ?)`, purpose, box, w.Me(), string(toJSON), string(ccJSON), strings.Join(strings.Fields(subject), " "), body, string(raw), replyRef, item, w.Now, at.UTC().Format(base.Stamp))
}

// TakenBack is a message taken back before it went, as it was written, with the object of
// the record it was written on.
type TakenBack struct {
	Draft
	Object string `json:"object"`
}

// CancelSend takes a message the person wrote out of the outbox before it goes, and the item
// that logged it with it, and gives back what it was: the record it was written on, whom it
// was to, its subject, words and files, and the message it answered. Nothing written is lost.
func (e *Engine) CancelSend(ctx context.Context, v *base.Viewer, item int64) (*TakenBack, error) {
	if v == nil || v.ID == 0 {
		return nil, base.Refuse(403, "Sign in to change your mail.")
	}
	back := &TakenBack{}
	d := &back.Draft
	err := e.write(ctx, v, func(w *work) error {
		var conversation int64
		var to, cc, bcc, files string
		var ref sql.NullString
		if err := w.Tx.QueryRowContext(w.Ctx, `DELETE FROM outbox WHERE item_id = ? AND user_id = ? AND state = 'waiting' AND purpose = 'message'
			RETURNING (SELECT conversation_id FROM item WHERE id = ?1), to_addresses, cc_addresses, coalesce(bcc_addresses, '[]'), subject, body, file_ids, reply_to_ref`,
			item, v.ID).Scan(&conversation, &to, &cc, &bcc, &d.Subject, &d.Body, &files, &ref); err != nil {
			return base.CmpErr(base.Ignore(err, sql.ErrNoRows), base.Refuse(409, "Only your own mail that hasn't gone yet can be taken back."))
		}
		for _, kept := range []struct {
			raw  string
			into any
		}{{to, &d.To}, {cc, &d.Cc}, {bcc, &d.Bcc}, {files, &d.Files}} {
			if err := json.Unmarshal([]byte(kept.raw), kept.into); err != nil {
				return err
			}
		}
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT l.record_id, o.name FROM conversation_link l JOIN record r ON r.id = l.record_id JOIN _object o ON o.id = r.object_id
			WHERE l.conversation_id = ? AND l.reason = 'put' ORDER BY l.created_at DESC, l.record_id LIMIT 1`, conversation).Scan(&d.Record, &back.Object); err != nil {
			return err
		}
		if ref.Valid {
			if err := w.Tx.QueryRowContext(w.Ctx, `SELECT id FROM item WHERE conversation_id = ? AND ref = ? AND id <> ?`, conversation, ref.String, item).Scan(&d.ReplyTo); err != nil && err != sql.ErrNoRows {
				return err
			}
		}
		w.Events = append(w.Events, base.Event{Object: "activity", ID: item})
		if err := w.Exec(`DELETE FROM item WHERE id = ?`, item); err != nil {
			return err
		}
		return w.Exec(`UPDATE conversation SET item_count = item_count - 1 WHERE id = ?`, conversation)
	})
	if err != nil {
		return nil, err
	}
	return back, nil
}

// Templates ---------------------------------------------------------------------------------

// EmailTemplate is a template as the composer, sequences and flows pick it: a person's own,
// or shared in a folder.
type EmailTemplate struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Folder  string `json:"folder"` // "": the person's own
	Object  string `json:"object"` // whose fields its merge fields are: "" for none
	Subject string `json:"subject"`
	Body    string `json:"body"`
	Mine    bool   `json:"is_mine"`
	Updated string `json:"updated_at"`
}

// EmailTemplates are the templates the person may use: their own, and those in shared folders.
func (e *Engine) EmailTemplates(ctx context.Context, v *base.Viewer) ([]EmailTemplate, error) {
	if v == nil || v.ID == 0 {
		return nil, base.Refuse(403, "Sign in to use templates.")
	}
	out := []EmailTemplate{}
	err := base.Each(ctx, e.DB(), `SELECT t.id, t.name, coalesce(f.name, ''), coalesce(o.name, ''), t.subject, t.body, t.user_id IS ?, t.updated_at FROM email_template t LEFT JOIN folder f ON f.id = t.folder_id
		LEFT JOIN _object o ON o.id = t.object_id WHERE t.user_id = ?1 OR t.user_id IS NULL OR t.folder_id IS NOT NULL ORDER BY coalesce(f.name, ''), t.name COLLATE NOCASE`, []any{v.ID}, func(rows *sql.Rows) error {
		var t EmailTemplate
		err := rows.Scan(&t.ID, &t.Name, &t.Folder, &t.Object, &t.Subject, &t.Body, &t.Mine, &t.Updated)
		out = append(out, t)
		return err
	})
	return out, err
}

// SaveTemplate makes or changes a template. A folder shares it; its merge fields are checked
// against its object's fields. A template is changed by its maker, or an Admin.
func (e *Engine) SaveTemplate(ctx context.Context, v *base.Viewer, t EmailTemplate) (int64, error) {
	if v == nil || v.ID == 0 {
		return 0, base.Refuse(403, "Sign in to make templates.")
	}
	var bad []base.FieldError
	t.Name, t.Folder = strings.TrimSpace(t.Name), strings.TrimSpace(t.Folder)
	if t.Name == "" || len(t.Name) > 120 {
		bad = append(bad, base.FieldError{Field: "name", Text: "A template needs a name, of 120 characters at most."})
	}
	if len(t.Folder) > 120 || len(t.Subject) > 255 || len(t.Body) > 64<<10 {
		bad = append(bad, base.FieldError{Field: "body", Text: "A folder's name is 120 characters at most, a subject 255 and a body 64 KB."})
	}
	c := e.Catalog()
	var object any
	if t.Object != "" {
		o, err := c.Object(t.Object)
		if err != nil {
			bad = append(bad, base.FieldError{Field: "object", Text: err.Error()})
		} else {
			object = o.ID
			for field, text := range map[string]string{"subject": t.Subject, "body": t.Body} {
				if _, err := e.MergeParts(c, o, text); err != nil {
					bad = append(bad, base.FieldError{Field: field, Text: err.(*base.Error).Text})
				}
			}
		}
	}
	if len(bad) > 0 {
		return 0, &base.Error{Status: 400, Fields: bad}
	}
	id := t.ID
	err := e.write(ctx, v, func(w *work) error {
		var folder any
		if t.Folder != "" {
			if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO folder (kind, name) VALUES ('email_template', ?) ON CONFLICT (kind, name) DO UPDATE SET name = excluded.name RETURNING id`, t.Folder).Scan(&folder); err != nil {
				return err
			}
		}
		if id == 0 {
			return w.Tx.QueryRowContext(w.Ctx, `INSERT INTO email_template (name, folder_id, user_id, object_id, subject, body, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?7) RETURNING id`,
				t.Name, folder, v.ID, object, t.Subject, t.Body, w.Now).Scan(&id)
		}
		res, err := w.Tx.ExecContext(w.Ctx, `UPDATE email_template SET name = ?, folder_id = ?, object_id = ?, subject = ?, body = ?, updated_at = ? WHERE id = ? AND (user_id = ? OR ?)`,
			t.Name, folder, object, t.Subject, t.Body, w.Now, id, v.ID, v.Admin)
		if n, _ := res.RowsAffected(); err == nil && n == 0 {
			return base.Refuse(404, "There's no such template of yours.")
		}
		return err
	})
	return id, err
}

// RemoveTemplate removes a template no sequence or flow sends.
func (e *Engine) RemoveTemplate(ctx context.Context, v *base.Viewer, id int64) error {
	if v == nil || v.ID == 0 {
		return base.Refuse(403, "Sign in to change templates.")
	}
	return e.write(ctx, v, func(w *work) error {
		var used int
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT (SELECT count(*) FROM sequence_step WHERE email_template_id = ?1) + (SELECT count(*) FROM flow_version v, json_each(v.steps) s
			WHERE s.value->>'do' = 'mail' AND s.value->>'template' = ?1)`, id).Scan(&used); err != nil {
			return err
		}
		if used > 0 {
			return base.Refuse(409, "A sequence or a flow sends this template: take it out of them first.")
		}
		res, err := w.Tx.ExecContext(w.Ctx, `DELETE FROM email_template WHERE id = ? AND (user_id = ? OR ?)`, id, v.ID, v.Admin)
		if n, _ := res.RowsAffected(); err == nil && n == 0 {
			return base.Refuse(404, "There's no such template of yours.")
		}
		return err
	})
}

// What a person does with kept mail ------------------------------------------------------------

// MarkPrivate makes a thread from the person's own mailbox theirs alone, or with private
// false, read as the company reads mail again.
func (e *Engine) MarkPrivate(ctx context.Context, v *base.Viewer, item int64, private bool) error {
	if v == nil || v.ID == 0 {
		return base.Refuse(403, "Sign in to change your mail.")
	}
	return e.write(ctx, v, func(w *work) error {
		var conversation int64
		var owner sql.NullInt64
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT c.id, c.private_user_id FROM item i JOIN conversation c ON c.id = i.conversation_id WHERE i.id = ? AND c.kind = 'email'
			AND EXISTS (SELECT 1 FROM item x JOIN mailbox m ON m.id = x.mailbox_id WHERE x.conversation_id = c.id AND m.kind = 'personal' AND m.user_id = ?)`, item, v.ID).Scan(&conversation, &owner); err != nil {
			return base.CmpErr(base.Ignore(err, sql.ErrNoRows), base.Refuse(404, "Only mail from your own mailbox can be made private."))
		}
		if owner.Valid && owner.Int64 != v.ID {
			return base.Refuse(404, "Only mail from your own mailbox can be made private.")
		}
		w.Events = append(w.Events, base.Event{Object: "activity", ID: item})
		return w.Exec(`UPDATE conversation SET private_user_id = ? WHERE id = ?`, map[bool]any{true: v.ID, false: nil}[private], conversation)
	})
}

// StopLogging keeps an address's mail out of the CRM from now on, or with stop false lets it
// in again.
func (e *Engine) StopLogging(ctx context.Context, v *base.Viewer, address string, stop bool) error {
	if v == nil || v.ID == 0 {
		return base.Refuse(403, "Sign in to change what is logged.")
	}
	if address = strings.ToLower(strings.TrimSpace(address)); !base.EmailForm.MatchString(address) {
		return &base.Error{Status: 400, Fields: []base.FieldError{{Field: "address", Text: "An email address, like dana@acme.com."}}}
	}
	return e.write(ctx, v, func(w *work) error {
		id, _, _, err := w.address(address, "")
		if err == nil {
			err = w.Exec(`UPDATE endpoint SET is_ignored = ? WHERE id = ?`, stop, id)
		}
		if err == nil {
			err = w.Audit("connection", map[bool]string{true: "changed", false: "changed"}[stop], address, map[string]bool{"is_ignored": stop})
		}
		return err
	})
}

// SaveToRecord keeps the whole of a message from the person's own mailbox (its formatted
// mail and its attachments, as one .eml file) on a record they may read.
func (e *Engine) SaveToRecord(ctx context.Context, v *base.Viewer, item, record int64) (*base.FileInfo, error) {
	if v == nil || v.ID == 0 {
		return nil, base.Refuse(403, "Sign in to save mail.")
	}
	var ref, subject string
	var box int64
	if err := e.DB().QueryRowContext(ctx, `SELECT i.ref, coalesce(i.subject, c.subject), m.id FROM item i JOIN conversation c ON c.id = i.conversation_id JOIN mailbox m ON m.id = i.mailbox_id
		WHERE i.id = ? AND i.ref LIKE 'rfc822:%' AND m.kind = 'personal' AND m.user_id = ?`, item, v.ID).Scan(&ref, &subject, &box); err != nil {
		return nil, base.CmpErr(base.Ignore(err, sql.ErrNoRows), base.Refuse(404, "Only mail from your own mailbox is saved from it."))
	}
	b, err := e.boxOf(ctx, box, "personal")
	if err != nil {
		return nil, err
	}
	if b == nil {
		return nil, base.Refuse(409, "Your mailbox isn't connected: connect it again to save its mail.")
	}
	mb, err := e.open(ctx, b)
	if err != nil {
		return nil, err
	}
	raw, err := mb.Raw(ctx, strings.TrimPrefix(ref, "rfc822:"))
	if err != nil {
		return nil, err
	}
	defer raw.Close()
	name := strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) {
			return '-'
		}
		return r
	}, cut(cmp.Or(strings.TrimSpace(subject), "Message"), 100)) + ".eml"
	return e.AddFile(ctx, v, e.objectOf(ctx, record), record, name, io.LimitReader(raw, base.FileMost+1))
}

// Offer is a sender nobody knows, at a known account's domain.
type Offer struct {
	Endpoint int64  `json:"id"`
	Address  string `json:"address"`
	Name     string `json:"name"`
	Account  int64  `json:"account_id"`
	SeenAt   string `json:"seen_at"`
}

// ContactOffers are the senders seen in the person's mailbox (every mailbox's, for an Admin)
// at accounts they may read, not yet contacts nor waved away.
func (e *Engine) ContactOffers(ctx context.Context, v *base.Viewer) ([]Offer, error) {
	if v == nil || v.ID == 0 {
		return nil, base.Refuse(403, "Sign in to see who's new.")
	}
	var all []Offer
	if err := base.Each(ctx, e.DB(), `SELECT o.endpoint_id, ep.address, ep.name, o.account_id, o.seen_at FROM contact_offer o JOIN endpoint ep ON ep.id = o.endpoint_id
		WHERE o.dismissed_at IS NULL AND ep.person_id IS NULL AND (o.user_id = ? OR ?) ORDER BY o.seen_at DESC LIMIT 100`, []any{v.ID, v.Admin}, func(rows *sql.Rows) error {
		var o Offer
		err := rows.Scan(&o.Endpoint, &o.Address, &o.Name, &o.Account, &o.SeenAt)
		all = append(all, o)
		return err
	}); err != nil {
		return nil, err
	}
	out := []Offer{}
	for _, o := range all {
		if _, err := e.Get(ctx, v, "account", o.Account, []string{"id"}); err == nil {
			out = append(out, o)
		}
	}
	return out, nil
}

// AnswerOffer makes the contact a sender was offered as, at their account, or with take false
// waves the offer away.
func (e *Engine) AnswerOffer(ctx context.Context, v *base.Viewer, endpoint int64, take bool) (int64, error) {
	offers, err := e.ContactOffers(ctx, v)
	if err != nil {
		return 0, err
	}
	at := slices.IndexFunc(offers, func(o Offer) bool { return o.Endpoint == endpoint })
	if at < 0 {
		return 0, base.Refuse(404, "There's no such offer.")
	}
	o := offers[at]
	var id int64
	if take {
		first, last, _ := strings.Cut(strings.TrimSpace(o.Name), " ")
		if last == "" {
			first, last = "", cmp.Or(first, strings.SplitN(o.Address, "@", 2)[0])
		}
		if id, err = e.Create(ctx, v, "contact", map[string]any{"first_name": base.Nullable(first), "last_name": cut(last, 80), "email": o.Address, "account_id": o.Account}); err != nil {
			return 0, err
		}
	}
	_, err = e.DB().ExecContext(ctx, `UPDATE contact_offer SET dismissed_at = ? WHERE endpoint_id = ?`, e.Stamp(), endpoint)
	if err == nil && take {
		_, err = e.DB().ExecContext(ctx, `UPDATE endpoint SET person_id = ? WHERE id = ? AND user_id IS NULL`, id, endpoint)
	}
	return id, err
}

// Mail settings, connections ----------------------------------------------------------------

// MailSettings are the company's choices about mail.
type MailSettings struct {
	NoticeMailbox *int64  `json:"notice_mailbox_id"` // sends notices and scheduled reports
	Days          int     `json:"mail_days"`         // how far back a first sync goes: 30, 90 or 365
	PersonalMail  *string `json:"personal_mail"`     // shared, owner; null: not chosen, read as owner
	DailyLimit    int     `json:"sequence_daily_limit"`
}

func (e *Engine) mailSettings(ctx context.Context) (MailSettings, error) {
	var s MailSettings
	err := e.DB().QueryRowContext(ctx, `SELECT notice_mailbox_id, mail_days, personal_mail, sequence_daily_limit FROM company`).Scan(&s.NoticeMailbox, &s.Days, &s.PersonalMail, &s.DailyLimit)
	return s, err
}

// SetMailSettings changes them. For an Admin.
func (e *Engine) SetMailSettings(ctx context.Context, v *base.Viewer, s MailSettings) error {
	if err := base.OnlyAdmin(v); err != nil {
		return err
	}
	var bad []base.FieldError
	if !slices.Contains([]int{30, 90, 365}, s.Days) {
		bad = append(bad, base.FieldError{Field: "mail_days", Text: "A first sync goes back 30, 90 or 365 days."})
	}
	if s.PersonalMail != nil && *s.PersonalMail != "shared" && *s.PersonalMail != "owner" {
		bad = append(bad, base.FieldError{Field: "personal_mail", Text: "Mail from a person's own mailbox is read as any mail is (shared) or by them alone (owner)."})
	}
	if s.DailyLimit < 1 || s.DailyLimit > 2000 {
		bad = append(bad, base.FieldError{Field: "sequence_daily_limit", Text: "A mailbox sends 1 to 2,000 sequence mails a day."})
	}
	if s.NoticeMailbox != nil && e.Exists(ctx, e.DB(), `SELECT 1 FROM mailbox WHERE id = ? AND is_active = 1`, *s.NoticeMailbox) != nil {
		bad = append(bad, base.FieldError{Field: "notice_mailbox_id", Text: "Pick a connected mailbox."})
	}
	if len(bad) > 0 {
		return &base.Error{Status: 400, Fields: bad}
	}
	return e.write(ctx, v, func(w *work) error {
		if err := w.Exec(`UPDATE company SET notice_mailbox_id = ?, mail_days = ?, personal_mail = ?, sequence_daily_limit = ?, updated_at = ?, updated_by = ?`,
			s.NoticeMailbox, s.Days, s.PersonalMail, s.DailyLimit, w.Now, w.Me()); err != nil {
			return err
		}
		w.Events = append(w.Events, base.Event{Object: "connection", ID: 0})
		return w.Audit("company", "changed", "mail", s)
	})
}

// Connection is one authorisation, with its mailboxes and its failed slices.
type Connection struct {
	ID           int64           `json:"id"`
	System       string          `json:"system"`
	Account      string          `json:"account"`
	User         *int64          `json:"user_id"`
	UserName     *string         `json:"user_id.name"`
	Granted      []string        `json:"granted"`
	State        string          `json:"state"` // connected, failing, reconnect, disconnected
	Error        string          `json:"error"`
	ConnectedAt  string          `json:"connected_at"`
	ExpiresAt    *string         `json:"expires_at"` // Google's Testing mode: connect again by then
	Disconnected *string         `json:"disconnected_at"`
	Mailboxes    []MailboxStatus `json:"mailboxes"`
	Failures     []SliceFailure  `json:"failures"`
}

// MailboxStatus is where a mailbox's sync got to.
type MailboxStatus struct {
	ID          int64   `json:"id"`
	Address     string  `json:"address"`
	Kind        string  `json:"kind"` // personal, support
	Team        *int64  `json:"team_id"`
	Active      bool    `json:"is_active"`
	SyncedAt    *string `json:"synced_at"`
	FilledBack  *string `json:"filled_back_to_at"` // the first sync has read back to here
	FillBackTo  *string `json:"fill_back_to_at"`   // and stops here
	Error       string  `json:"error"`
	DailyLimit  *int64  `json:"daily_limit"`
	SentToday   int     `json:"sequence_sent_today"`
	KeptThreads int     `json:"kept_threads"`
}

// SliceFailure is a slice of a sync that failed, and when it is tried again (never: it waits
// for Retry).
type SliceFailure struct {
	ID       int64   `json:"id"`
	Mailbox  *int64  `json:"mailbox_id"`
	Stream   string  `json:"stream"`
	From     string  `json:"slice_from"`
	To       string  `json:"slice_to"`
	Error    string  `json:"error"`
	Tries    int     `json:"tries"`
	FailedAt string  `json:"failed_at"`
	RetryAt  *string `json:"retry_at"`
}

// Connections is what Connections shows a person: whether secrets can be kept, the company's
// apps and mail settings (an Admin's), and the connections they made (every one, for an Admin).
type Connections struct {
	Sealing bool `json:"sealing"`
	// Systems are the company's apps that are set up and tested: what a person can connect
	// their own mailbox to.
	Systems []string `json:"systems"`
	// DailyLimit is how many sequence mails a mailbox sends in a day, unless it has a number of its own.
	DailyLimit int `json:"sequence_daily_limit"`
	// Sends is when a new sequence sends: the company's working days and hours.
	Sends       Sending       `json:"sequence_sends"`
	Apps        []App         `json:"apps,omitempty"`
	Teams       *TeamsSetup   `json:"teams,omitempty"`
	Settings    *MailSettings `json:"settings,omitempty"`
	Connections []Connection  `json:"connections"`
	Offers      int           `json:"contact_offers"`
	// Asked is when the person last asked the Admins to set mail up, within a day; ChatAsked, Slack, Teams or Zoom.
	Asked     *string `json:"mail_asked_at"`
	ChatAsked *string `json:"chat_asked_at"`
	// Joined is what the company is joined to, for everyone to read: each system and how it stands.
	Joined []Joined `json:"joined"`
	// Admins are who may change what the company is joined to, by name.
	Admins []string `json:"admins"`
}

func (e *Engine) ConnectionsOf(ctx context.Context, v *base.Viewer) (*Connections, error) {
	if v == nil || v.ID == 0 {
		return nil, base.Refuse(403, "Sign in to see your connections.")
	}
	out := &Connections{Sealing: e.Sealing(), Systems: []string{}, Connections: []Connection{}}
	if err := e.DB().QueryRowContext(ctx, `SELECT sequence_daily_limit FROM company`).Scan(&out.DailyLimit); err != nil {
		return nil, err
	}
	var err error
	if out.Sends, err = e.Sends(ctx); err != nil {
		return nil, err
	}
	if out.Asked, err = e.mailAsked(ctx, v, ""); err != nil {
		return nil, err
	}
	if out.ChatAsked, err = e.mailAsked(ctx, v, "chat"); err != nil {
		return nil, err
	}
	if out.Joined, err = e.joinedTo(ctx); err != nil {
		return nil, err
	}
	if err := base.Each(ctx, e.DB(), `SELECT name FROM _user u WHERE gone_at IS NULL AND (is_owner = 1 OR EXISTS (SELECT 1 FROM _user_role WHERE user_id = u.id AND role = 'admin')) ORDER BY name LIMIT 20`, nil, func(rows *sql.Rows) error {
		var name string
		err := rows.Scan(&name)
		out.Admins = append(out.Admins, name)
		return err
	}); err != nil {
		return nil, err
	}
	if err := base.Each(ctx, e.DB(), `SELECT kind FROM integration WHERE kind IN ('google', 'microsoft') AND state = 'ready' ORDER BY kind`, nil, func(rows *sql.Rows) error {
		var kind string
		err := rows.Scan(&kind)
		out.Systems = append(out.Systems, kind)
		return err
	}); err != nil {
		return nil, err
	}
	if v.Admin {
		var err error
		if out.Apps, err = e.Apps(ctx, v); err != nil {
			return nil, err
		}
		s, err := e.mailSettings(ctx)
		if err != nil {
			return nil, err
		}
		out.Settings = &s
		if out.Teams, err = e.teamsSetup(ctx, v); err != nil {
			return nil, err
		}
	}
	if err := base.Each(ctx, e.DB(), `SELECT n.id, g.kind, n.account, n.user_id, u.name, n.granted, n.state, n.error, n.connected_at, n.expires_at, n.disconnected_at FROM connection n
		JOIN integration g ON g.id = n.integration_id LEFT JOIN _user u ON u.id = n.user_id WHERE g.kind IN ('google', 'microsoft', 'standin', 'slack', 'zoom') AND (n.user_id = ? OR ?)
		ORDER BY n.state = 'disconnected', n.connected_at DESC, n.id DESC LIMIT 500`, []any{v.ID, v.Admin}, func(rows *sql.Rows) error {
		var c Connection
		var granted string
		err := rows.Scan(&c.ID, &c.System, &c.Account, &c.User, &c.UserName, &granted, &c.State, &c.Error, &c.ConnectedAt, &c.ExpiresAt, &c.Disconnected)
		c.Granted, c.Mailboxes, c.Failures = strings.Fields(granted), []MailboxStatus{}, []SliceFailure{}
		if c.Granted == nil {
			c.Granted = []string{}
		}
		out.Connections = append(out.Connections, c)
		return err
	}); err != nil {
		return nil, err
	}
	for i := range out.Connections {
		c := &out.Connections[i]
		day, err := e.sequenceDay(ctx, c.User)
		if err != nil {
			return nil, err
		}
		if err := base.Each(ctx, e.DB(), `SELECT m.id, m.address, m.kind, m.team_id, m.is_active, m.synced_at, m.filled_back_to_at, m.fill_back_to_at, m.error, m.daily_limit,
			(SELECT count(*) FROM outbox WHERE purpose = 'sequence' AND mailbox_id = m.id AND created_at >= ?2 AND state = 'sent'), (SELECT count(DISTINCT conversation_id) FROM item WHERE mailbox_id = m.id)
			FROM mailbox m WHERE m.connection_id = ?1 ORDER BY m.address`, []any{c.ID, day}, func(rows *sql.Rows) error {
			var m MailboxStatus
			err := rows.Scan(&m.ID, &m.Address, &m.Kind, &m.Team, &m.Active, &m.SyncedAt, &m.FilledBack, &m.FillBackTo, &m.Error, &m.DailyLimit, &m.SentToday, &m.KeptThreads)
			c.Mailboxes = append(c.Mailboxes, m)
			return err
		}); err != nil {
			return nil, err
		}
		if err := base.Each(ctx, e.DB(), `SELECT id, mailbox_id, stream, slice_from, slice_to, error, tries, failed_at, retry_at FROM sync_failure WHERE connection_id = ? ORDER BY failed_at DESC LIMIT 50`,
			[]any{c.ID}, func(rows *sql.Rows) error {
				var f SliceFailure
				err := rows.Scan(&f.ID, &f.Mailbox, &f.Stream, &f.From, &f.To, &f.Error, &f.Tries, &f.FailedAt, &f.RetryAt)
				c.Failures = append(c.Failures, f)
				return err
			}); err != nil {
			return nil, err
		}
	}
	offers, err := e.ContactOffers(ctx, v)
	out.Offers = len(offers)
	return out, err
}

// Joined is one system the company may be joined to, as anyone may read it: working, failing,
// or off (not set up).
type Joined struct {
	Kind  string `json:"kind"` // google, microsoft, slack, teams, zoom
	State string `json:"state"`
}

// joinedTo is how each system the company may be joined to stands. Teams is joined by its
// channels, each a workflow's address an Admin pasted.
func (e *Engine) joinedTo(ctx context.Context) ([]Joined, error) {
	states := map[string]string{}
	if err := base.Each(ctx, e.DB(), `SELECT kind, state FROM integration WHERE kind IN ('google', 'microsoft', 'slack', 'zoom')`, nil, func(rows *sql.Rows) error {
		var kind, state string
		err := rows.Scan(&kind, &state)
		states[kind] = map[string]string{"ready": "working", "failing": "failing"}[state]
		return err
	}); err != nil {
		return nil, err
	}
	var channels int
	if err := e.DB().QueryRowContext(ctx, `SELECT count(*) FROM webhook WHERE kind = 'teams' AND is_active = 1`).Scan(&channels); err != nil {
		return nil, err
	}
	if channels > 0 {
		states["teams"] = "working"
	}
	out := []Joined{}
	for _, kind := range []string{"google", "microsoft", "slack", "teams", "zoom"} {
		out = append(out, Joined{kind, cmp.Or(states[kind], "off")})
	}
	return out, nil
}

// mailAsked is when the person last asked the company's Admins to set mail up (about ""), or
// to join Slack, Teams or Zoom ("chat"), if within a day.
func (e *Engine) mailAsked(ctx context.Context, v *base.Viewer, about string) (*string, error) {
	var at *string
	err := e.DB().QueryRowContext(ctx, `SELECT max(created_at) FROM notification WHERE kind = 'mail_asked' AND actor_id = ? AND body = ? AND created_at > ?`,
		v.ID, about, e.Now().Add(-24*time.Hour).UTC().Format(base.Stamp)).Scan(&at)
	return at, err
}

// AskForMail tells the company's Admins that the person wants to write from the CRM and can't
// until mail is set up: a line in each Admin's bell, and a mail unless they turned that off.
// At most once a day; asked again within it, nothing more is sent. It answers when they asked.
// About "chat", it asks for Slack, Teams or Zoom instead.
func (e *Engine) AskForMail(ctx context.Context, v *base.Viewer, about string) (string, error) {
	if v == nil || v.ID == 0 {
		return "", base.Refuse(403, "Sign in to ask for mail.")
	}
	if about != "" && about != "chat" {
		return "", &base.Error{Status: 400, Fields: []base.FieldError{{Field: "about", Text: "Ask about mail, or about chat."}}}
	}
	if at, err := e.mailAsked(ctx, v, about); err != nil {
		return "", err
	} else if at != nil {
		return *at, nil
	}
	now := e.Stamp()
	err := e.write(ctx, v, func(w *work) error {
		admins, err := w.IDs(`SELECT id FROM _user u WHERE gone_at IS NULL AND (is_owner = 1 OR EXISTS (SELECT 1 FROM _user_role WHERE user_id = u.id AND role = 'admin'))`)
		if err != nil {
			return err
		}
		for _, admin := range admins {
			if err := w.NotifyWith(admin, "mail_asked", nil, fmt.Sprintf("mail_asked:%s%d:%s", about, v.ID, now[:10]), about); err != nil {
				return err
			}
		}
		return nil
	})
	return now, err
}
