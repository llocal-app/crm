package engine

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/i18n"
)

// A quote's life. Its owner shares it (a link copied now, mail later: both through ShareQuote);
// what was shared is kept whole as a version, so a customer's link never shows a moving target.
// The customer views it, asks about it, and accepts or declines it once, on the page the link
// opens; each is kept, put on the quote's timeline where it is words, and told to its owner.

// QuoteShared is a quote as just shared: the link that opens its version for its customer.
type QuoteShared struct {
	URL     string `json:"url"`
	Version int64  `json:"version"`
	Expires any    `json:"expiration_date"`
}

// Shared is a quote as its customer will read it, worked out as the quote's owner: the page
// (Sheet), what they would agree to (Fingerprint), its lines' total and its last day, and the
// language its words are in.
type Shared struct {
	Sheet           []byte
	Fingerprint     string
	Amount, Expires any
	Language        string
}

// ShareQuote shares a quote, for someone who may change it; build is the quote as its owner
// reads it. When the quote says what its newest version said, that version is shared again;
// otherwise a new one is kept. A Draft becomes Sent. A quote already accepted is not shared
// changed: what was agreed stands. Copying the customer's link and sending it by mail both
// come here.
func (e *Engine) ShareQuote(ctx context.Context, v *base.Viewer, id int64, build func(owner *base.Viewer) (*Shared, error)) (*QuoteShared, error) {
	share, err := e.sharing(ctx, v, id, build)
	if err != nil {
		return nil, err
	}
	out := &QuoteShared{Expires: share.now.Expires}
	err = e.write(ctx, v, func(w *work) error {
		out.Version, err = w.share(share)
		return err
	})
	if err != nil {
		return nil, err
	}
	out.URL, err = e.link("quote", out.Version)
	return out, err
}

// aShare is a quote ready to be shared: as it is now, and its status.
type aShare struct {
	id     int64
	status string
	now    *Shared
}

// sharing reads a quote as its customer would be shown it, for someone who may change it.
func (e *Engine) sharing(ctx context.Context, v *base.Viewer, id int64, build func(owner *base.Viewer) (*Shared, error)) (*aShare, error) {
	mine, err := e.ListIn(ctx, e.DB(), e.Catalog(), v, base.Query{Object: "quote", Fields: []string{"status"}, ID: id, Sort: []string{"id"}, Change: true})
	if err != nil {
		return nil, err
	} else if len(mine.Records) == 0 {
		if _, err := e.Get(ctx, v, "quote", id, []string{"id"}); err != nil {
			return nil, err
		}
		return nil, base.Refusing(403, i18n.T("quote.share_refused", "Only someone who may change this quote shares it."))
	}
	owner, err := e.ownerOf(ctx, id)
	if err != nil {
		return nil, err
	}
	now, err := build(owner)
	if err != nil {
		return nil, err
	}
	return &aShare{id: id, status: base.Str(mine.Records[0]["status"]), now: now}, nil
}

// share keeps a version of a quote, or names the newest when nothing changed, and marks a Draft Sent.
func (w *work) share(s *aShare) (int64, error) {
	var last struct {
		id, n               int64
		fingerprint, answer string
		withdrawn           sql.NullString
	}
	err := w.Tx.QueryRowContext(w.Ctx, `SELECT id, n, fingerprint, coalesce(answer, ''), withdrawn_at FROM quote_version WHERE quote_id = ? ORDER BY n DESC LIMIT 1`, s.id).
		Scan(&last.id, &last.n, &last.fingerprint, &last.answer, &last.withdrawn)
	if err != nil && err != sql.ErrNoRows {
		return 0, err
	}
	version, status := last.id, s.status
	if last.id == 0 || last.fingerprint != s.now.Fingerprint || last.withdrawn.Valid {
		if last.answer == "accepted" {
			return 0, base.Refusing(409, i18n.T("quote.accepted_stands", "This quote was accepted as it was. Make a new quote for a change."))
		}
		if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO quote_version (quote_id, n, sheet, fingerprint, language, expiration_date, amount, sent_at, sent_by) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
			s.id, last.n+1, string(s.now.Sheet), s.now.Fingerprint, s.now.Language, s.now.Expires, s.now.Amount, w.Now, w.Me()).Scan(&version); err != nil {
			return 0, err
		}
		status = "Draft"
	}
	if status == "Draft" {
		if err := w.Update("quote", s.id, map[string]any{"status": "Sent"}, nil); err != nil {
			return 0, err
		}
	}
	w.Events = append(w.Events, base.Event{Object: "quote", ID: s.id})
	return version, nil
}

// WithdrawQuote takes back what a quote's customer was shown, for someone who may change it:
// no link of it may be accepted any more, and it is a Draft again.
func (e *Engine) WithdrawQuote(ctx context.Context, v *base.Viewer, id int64) error {
	return e.write(ctx, v, func(w *work) error {
		if _, _, err := w.Mine("quote", id); err != nil {
			return err
		}
		res, err := w.Tx.ExecContext(w.Ctx, `UPDATE quote_version SET withdrawn_at = ? WHERE quote_id = ? AND withdrawn_at IS NULL AND answer IS NULL`, w.Now, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return base.Refusing(409, i18n.T("quote.nothing_to_withdraw", "Nothing of this quote waits on its customer."))
		}
		return w.Update("quote", id, map[string]any{"status": "Draft"}, nil)
	})
}

// QuoteVersion is a version of a quote as it was shared, and what its customer did with it.
type QuoteVersion struct {
	ID          int64           `json:"-"`
	Quote       int64           `json:"-"`
	N           int64           `json:"n"`
	Sheet       json.RawMessage `json:"-"`
	Fingerprint string          `json:"-"`
	Language    string          `json:"-"`
	Expires     string          `json:"expiration_date,omitempty"`
	Amount      any             `json:"amount"`
	SentAt      string          `json:"sent_at"`
	SentBy      any             `json:"sent_by"`
	ViewedAt    string          `json:"viewed_at,omitempty"`
	Views       int64           `json:"views"`
	Questions   int64           `json:"questions"`
	Answer      string          `json:"answer,omitempty"`
	AnsweredAt  string          `json:"answered_at,omitempty"`
	AnsweredBy  string          `json:"answered_by,omitempty"`
	From        string          `json:"answered_from,omitempty"`
	Reason      string          `json:"reason,omitempty"`
	WithdrawnAt string          `json:"withdrawn_at,omitempty"`
	// Newest: no later version of the quote was shared. Expired: its day has passed, in the
	// company's time zone.
	Newest  bool `json:"newest"`
	Expired bool `json:"expired"`
	// Owner is whom the quote is read as, for what it says now; Opportunity is its deal.
	Owner       *base.Viewer `json:"-"`
	Opportunity int64        `json:"-"`
}

const versionColumns = `v.id, v.quote_id, v.n, v.sheet, v.fingerprint, v.language, coalesce(v.expiration_date, ''), v.amount, v.sent_at, v.sent_by, coalesce(v.viewed_at, ''), v.views,
	v.questions, coalesce(v.answer, ''), coalesce(v.answered_at, ''), coalesce(v.answered_by, ''), coalesce(v.answered_from, ''), coalesce(v.reason, ''), coalesce(v.withdrawn_at, ''),
	NOT EXISTS (SELECT 1 FROM quote_version l WHERE l.quote_id = v.quote_id AND l.n > v.n)`

func (e *Engine) scanVersion(row interface{ Scan(...any) error }, more ...any) (*QuoteVersion, error) {
	q := &QuoteVersion{}
	var sheet string
	err := row.Scan(append([]any{&q.ID, &q.Quote, &q.N, &sheet, &q.Fingerprint, &q.Language, &q.Expires, &q.Amount, &q.SentAt, &q.SentBy, &q.ViewedAt, &q.Views, &q.Questions, &q.Answer,
		&q.AnsweredAt, &q.AnsweredBy, &q.From, &q.Reason, &q.WithdrawnAt, &q.Newest}, more...)...)
	q.Sheet = json.RawMessage(sheet)
	q.Expired = q.Expires != "" && q.Expires < e.Now().In(e.Catalog().Zone()).Format(time.DateOnly)
	return q, err
}

// QuoteFor is the version of a quote a customer's link names, and the person the quote is read
// as: its owner (or whoever made it, when a team has it). A link to a quote that is gone, or
// in the Recycle Bin, is no link.
func (e *Engine) QuoteFor(ctx context.Context, token string) (*QuoteVersion, error) {
	q, as, err := e.versionFor(ctx, e.DB(), token)
	if err != nil {
		return nil, err
	}
	if q.Owner, err = e.People(ctx, as); err == sql.ErrNoRows || err == nil && q.Owner == nil {
		return nil, errNoLink
	}
	return q, err
}

func (e *Engine) versionFor(ctx context.Context, db base.Queryer, token string) (*QuoteVersion, int64, error) {
	id := e.signed("quote", token)
	if id == 0 {
		return nil, 0, errNoLink
	}
	var as sql.NullInt64
	var deal int64
	q, err := e.scanVersion(db.QueryRowContext(ctx, `SELECT `+versionColumns+`, coalesce(r.owner_id, r.created_by), qq.opportunity_id
		FROM quote_version v JOIN quote qq ON qq.id = v.quote_id JOIN record r ON r.id = v.quote_id WHERE v.id = ? AND r.deleted_at IS NULL`, id), &as, &deal)
	if err == sql.ErrNoRows || err == nil && !as.Valid {
		return nil, 0, errNoLink
	}
	q.Opportunity = deal
	return q, as.Int64, err
}

// QuoteSeen counts a look at a version by someone not signed in: the first while it stands is
// when it was viewed, and moves a Sent quote whose newest version it is to Viewed. A look after
// it ran out is only counted: it was never viewed while it could be accepted.
func (e *Engine) QuoteSeen(ctx context.Context, token string) error {
	return e.write(ctx, &base.Viewer{Admin: true}, func(w *work) error {
		q, _, err := e.versionFor(w.Ctx, w.Tx, token)
		if err != nil {
			return err
		}
		if err := w.Exec(`UPDATE quote_version SET views = views + 1, viewed_at = CASE WHEN ? THEN viewed_at ELSE coalesce(viewed_at, ?) END WHERE id = ?`, q.Expired, w.Now, q.ID); err != nil {
			return err
		}
		w.Events = append(w.Events, base.Event{Object: "quote", ID: q.Quote})
		if q.Expired {
			return nil
		}
		var status string
		if err := w.Tx.QueryRowContext(w.Ctx, `SELECT status FROM quote WHERE id = ?`, q.Quote).Scan(&status); err != nil || status != "Sent" || !q.Newest || q.WithdrawnAt != "" {
			return err
		}
		return w.Update("quote", q.Quote, map[string]any{"status": "Viewed"}, nil)
	})
}

// QuoteAnswer is a customer's answer: an acceptance with the name they typed, or a decline with
// why, if they said; from the address it came from. Fingerprint is what the quote says now.
type QuoteAnswer struct {
	Accept             bool
	Name, Reason, From string
	Fingerprint        string
	// Who the quote is for, as its timeline names them.
	Who string
}

// typed is what a stranger typed, trimmed, when it is words of at most most letters with no
// control characters and nothing that turns text around.
func typed(s string, most int) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" || utf8.RuneCountInString(s) > most || !utf8.ValidString(s) {
		return s, false
	}
	for _, r := range s {
		if unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' || unicode.In(r, unicode.Bidi_Control) {
			return s, false
		}
	}
	return s, true
}

// why says which reason a version may no longer be answered for: replaced, withdrawn,
// expired or already answered; "" when it may.
func (q *QuoteVersion) why(fingerprint string) *base.Error {
	switch {
	case q.Answer != "":
		return base.Refusing(409, i18n.T("quote.answered", "This quote was answered already."))
	case q.WithdrawnAt != "":
		return base.Refusing(409, i18n.T("quote.withdrawn", "This quote was withdrawn."))
	case !q.Newest || q.Fingerprint != fingerprint:
		return base.Refusing(409, i18n.T("quote.replaced", "This quote was changed since it was sent."))
	case q.Expired:
		return base.Refusing(410, i18n.T("quote.expired", "This quote has expired."))
	}
	return nil
}

// AnswerQuote takes a customer's answer, once: the version keeps it, the quote is Accepted or
// Declined, a reason given goes on its timeline, and its owner is told.
func (e *Engine) AnswerQuote(ctx context.Context, token string, a QuoteAnswer) error {
	var ok bool
	if a.Accept {
		if a.Name, ok = typed(a.Name, 120); !ok {
			return base.RefusingOn("name", i18n.T("quote.name_needed", "Type your name, as you would sign it."))
		}
	} else if a.Reason != "" {
		if a.Reason, ok = typed(a.Reason, 2000); !ok {
			return base.RefusingOn("reason", i18n.T("quote.reason_long", "Keep it under 2,000 characters."))
		}
	}
	return e.write(ctx, &base.Viewer{Admin: true}, func(w *work) error {
		q, owner, err := e.versionFor(w.Ctx, w.Tx, token)
		if err != nil {
			return err
		}
		fingerprint := q.Fingerprint
		if a.Accept {
			fingerprint = a.Fingerprint
		}
		if refusal := q.why(fingerprint); refusal != nil {
			return refusal
		}
		answer := map[bool]string{true: "accepted", false: "declined"}[a.Accept]
		res, err := w.Tx.ExecContext(w.Ctx, `UPDATE quote_version SET answer = ?, answered_at = ?, answered_by = nullif(?, ''), answered_from = nullif(?, ''), reason = nullif(?, '')
			WHERE id = ? AND answer IS NULL`, answer, w.Now, a.Name, a.From, a.Reason, q.ID)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE") {
				return base.Refusing(409, i18n.T("quote.answered", "This quote was answered already."))
			}
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return base.Refusing(409, i18n.T("quote.answered", "This quote was answered already."))
		}
		if err := w.Update("quote", q.Quote, map[string]any{"status": map[bool]string{true: "Accepted", false: "Declined"}[a.Accept]}, nil); err != nil {
			return err
		}
		if a.Reason != "" {
			if err := w.customerSays(q, a.Who, a.Reason); err != nil {
				return err
			}
		}
		return w.notifyNow(owner, "quote", q.Quote, answer, fmt.Sprint("quote:", q.ID, ":answer"))
	})
}

// AskAboutQuote puts a customer's question on the quote's timeline, from them, and tells its
// owner: twenty to a version at most.
func (e *Engine) AskAboutQuote(ctx context.Context, token, text, who string) error {
	text, ok := typed(text, 2000)
	if !ok {
		return base.RefusingOn("question", i18n.T("quote.question", "Write your question, under 2,000 characters."))
	}
	return e.write(ctx, &base.Viewer{Admin: true}, func(w *work) error {
		q, owner, err := e.versionFor(w.Ctx, w.Tx, token)
		if err != nil {
			return err
		}
		res, err := w.Tx.ExecContext(w.Ctx, `UPDATE quote_version SET questions = questions + 1 WHERE id = ? AND questions < 20`, q.ID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return base.Refusing(429, i18n.T("quote.many_questions", "That's a lot of questions. Call or write to us instead."))
		}
		if err := w.customerSays(q, who, text); err != nil {
			return err
		}
		return w.notifyNow(owner, "quote", q.Quote, "asked", fmt.Sprint("quote:", q.ID, ":asked:", q.Questions+1))
	})
}

// customerSays puts what a customer wrote on the quote's timeline and its deal's.
func (w *work) customerSays(q *QuoteVersion, who, text string) error {
	var conversation int64
	if err := w.Tx.QueryRowContext(w.Ctx, `INSERT INTO conversation (kind, subject, created_at) VALUES ('note', '', ?) RETURNING id`, w.Now).Scan(&conversation); err != nil {
		return err
	}
	if _, err := w.say(conversation, said{kind: "form", direction: "in", public: true, at: w.Now, body: text, subject: who}); err != nil {
		return err
	}
	if err := w.link(conversation, q.Quote, "put", nil); err != nil {
		return err
	}
	w.Events = append(w.Events, base.Event{Object: "quote", ID: q.Quote})
	return w.link(conversation, q.Opportunity, "opportunity", q.Quote)
}

// notifyNow tells a person something no colleague did: a line with a body.
func (w *work) notifyNow(user int64, kind string, record int64, body, once string) error {
	res, err := w.Tx.ExecContext(w.Ctx, `INSERT INTO notification (user_id, kind, record_id, body, once, created_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id, once) WHERE once IS NOT NULL DO NOTHING`, user, kind, record, body, once, w.Now)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 1 {
		w.Events = append(w.Events, base.Event{Object: "notification", ID: user})
		id, _ := res.LastInsertId()
		return w.MailNotice(id, user, kind, record)
	}
	return nil
}

// Life is a quote's versions, newest first, and whether the quote says something else now
// than its newest version does.
type Life struct {
	Versions []*QuoteVersion `json:"versions"`
	Changed  bool            `json:"changed"`
}

// ownerOf is whom a quote is read as for its customer: its owner, or whoever made it when a
// team has it.
func (e *Engine) ownerOf(ctx context.Context, id int64) (*base.Viewer, error) {
	var as sql.NullInt64
	if err := e.DB().QueryRowContext(ctx, `SELECT coalesce(owner_id, created_by) FROM record WHERE id = ?`, id).Scan(&as); err != nil {
		return nil, err
	}
	owner, err := e.People(ctx, as.Int64)
	if err == nil && owner == nil {
		err = sql.ErrNoRows
	}
	return owner, err
}

// QuoteLife is every version of a quote as it was shared, with what its customer did with
// each, for someone who may read the quote; fingerprint is what the quote says now, read as
// its owner. An amount hidden from the reader is left out.
func (e *Engine) QuoteLife(ctx context.Context, v *base.Viewer, id int64, fingerprint func(owner *base.Viewer) (string, error)) (*Life, error) {
	if _, err := e.Get(ctx, v, "quote", id, []string{"id"}); err != nil {
		return nil, err
	}
	versions, err := e.versions(ctx, v, id)
	if err != nil || len(versions) == 0 {
		return &Life{Versions: versions}, err
	}
	owner, err := e.ownerOf(ctx, id)
	if err != nil {
		return nil, err
	}
	now, err := fingerprint(owner)
	return &Life{Versions: versions, Changed: now != versions[0].Fingerprint}, err
}

func (e *Engine) versions(ctx context.Context, v *base.Viewer, id int64) ([]*QuoteVersion, error) {
	hidden := e.Access.Field(v, e.Catalog().ByName["quote"].Field("total")) == "hidden"
	out := []*QuoteVersion{}
	err := base.Each(ctx, e.DB(), `SELECT `+versionColumns+` FROM quote_version v WHERE v.quote_id = ? ORDER BY v.n DESC`, []any{id}, func(rows *sql.Rows) error {
		q, err := e.scanVersion(rows)
		if hidden {
			q.Amount = nil
		}
		out = append(out, q)
		return err
	})
	return out, err
}

// quoteExpiry marks quotes Expired whose day has passed while they waited on their customer,
// once a day at the quiet hour, a slice at a time.
func (e *Engine) quoteExpiry(ctx context.Context, j *base.Job) error {
	today := e.Now().In(e.Catalog().Zone()).Format(time.DateOnly)
	var ids []int64
	err := base.Each(ctx, e.DB(), `SELECT q.id FROM quote q JOIN record r ON r.id = q.id WHERE q.status IN ('Sent', 'Viewed') AND q.expiration_date < ? AND r.deleted_at IS NULL LIMIT 200`,
		[]any{today}, func(rows *sql.Rows) error {
			var id int64
			err := rows.Scan(&id)
			ids = append(ids, id)
			return err
		})
	if err != nil {
		return err
	}
	if err := e.write(ctx, &base.Viewer{Admin: true}, func(w *work) error {
		for _, id := range ids {
			if err := w.Update("quote", id, map[string]any{"status": "Expired"}, nil); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	if len(ids) < 200 {
		j.Next = e.Quiet(e.Catalog(), e.Now().Add(time.Hour))
	}
	return nil
}

func (e *Engine) quotes() {
	e.JobWords(map[string]string{"quote_expiry": "Marking quotes expired"})
	e.Repeat("quote_expiry", e.quoteExpiry, e.Tonight)
}

// Seller is the company as its documents name it: its name, what Setup's "On documents" holds,
// and its logo with the logo's type.
type Seller struct {
	Name string
	base.Documents
	Logo     []byte
	LogoType string
}

func (e *Engine) Seller(ctx context.Context) (*Seller, error) {
	s := &Seller{Name: e.Catalog().Company.Name}
	var kind sql.NullString
	err := e.DB().QueryRowContext(ctx, `SELECT document_address, document_phone, document_email, document_tax_number, logo, logo_type FROM company`).
		Scan(&s.Address, &s.Phone, &s.Email, &s.TaxNumber, &s.Logo, &kind)
	s.LogoType = kind.String
	return s, err
}

// SetLogo puts the company's logo on its documents, for an Admin: a PNG, JPEG, WebP or GIF of
// 100 KB at most, told by its bytes, never by what it is called. None takes it off.
func (e *Engine) SetLogo(ctx context.Context, v *base.Viewer, image []byte) error {
	if err := base.OnlyAdmin(v); err != nil {
		return err
	}
	var kind any
	if len(image) > 0 {
		t := http.DetectContentType(image)
		if !slices.Contains([]string{"image/png", "image/jpeg", "image/webp", "image/gif"}, t) {
			return base.RefusingOn("logo", i18n.T("company.logo_kind", "A logo is a PNG, JPEG, WebP or GIF image."))
		}
		if len(image) > 100<<10 {
			return base.RefusingOn("logo", i18n.T("company.logo_big", "A logo is 100 KB at most."))
		}
		kind = t
	} else {
		image = nil
	}
	return e.ChangeAs(ctx, v, "company", "changed", func(tx *sql.Tx, c *base.Catalog) (string, any, error) {
		_, err := tx.ExecContext(ctx, `UPDATE company SET logo = ?, logo_type = ?, updated_at = ?, updated_by = nullif(?, 0)`, image, kind, e.Stamp(), v.ID)
		return "logo", nil, err
	})
}
