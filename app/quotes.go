package app

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/app"
	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/engine"
)

// A quote as a document: one sheet in the company's name, the seller and the buyer, the lines,
// the totals, the terms and a place to sign, that prints with real margins on as many pages as
// it needs. Its owner opens it from the quote. Its customer opens the version they were sent
// by a signed link under /quotes, where they accept it with their name, decline it, or ask a
// question; a version replaced, withdrawn or expired says which, and how to reach the seller.
// Everything the customer sends is hostile: limited by address, by size, and to one answer.

var (
	quoteAnswers = &limiter{sent: map[[32]byte][]time.Time{}, most: 20}
	looks        = &limiter{sent: map[[32]byte][]time.Time{}, most: 120}
)

func (a *api) quotes() {
	a.Get("/api/quotes/{id}/page", a.quotePage)
	a.Post("/api/quotes/{id}/link", a.As(a.shareQuote))
	a.Post("/api/quotes/{id}/withdraw", a.As(a.withdrawQuote))
	a.Post("/api/quotes/{id}/won", a.As(a.wonQuote))
	a.Get("/api/quotes/{id}/life", a.As(a.quoteLife))
	a.Post("/api/quotes/{id}/pdf", a.As(a.quotePDF))
	a.Get("/quotes/{token}", a.customerQuote)
	a.Post("/quotes/{token}/seen", a.quoteSeen)
	a.Post("/quotes/{token}/accept", a.quoteAnswer)
	a.Post("/quotes/{token}/decline", a.quoteAnswer)
	a.Post("/quotes/{token}/ask", a.quoteAsk)
}

// sheet is a quote as its customer reads it: values, never words, so a version kept is said in
// whichever language reads it. An amount is absent where the quote's owner may not see it.
type sheet struct {
	Number, Name      string
	Prepared, Expires string
	To                []string
	Contact, Email    string
	Phone             string
	Lines             []sheetLine
	Subtotal          *int64
	Discount          *int64
	Tax, Shipping     *int64
	Total             *int64
	// TaxRate is the rate the tax was worked out at; Exempt a customer the company's tax does not
	// reach: the sheet says so where the tax would be.
	TaxRate float64 `json:",omitempty"`
	Exempt  bool
	Terms   string
	// Owner is who prepared it: not part of what the customer agrees to.
	Owner, OwnerEmail string
}

type sheetLine struct {
	Name, Description string
	Quantity          *float64
	Price, Total      *int64
	Discount          float64
	NoTax             bool `json:",omitempty"`
}

// dayOf is the day of a moment in a quote's life, in the company's time zone: when it was made, or answered.
func dayOf(zone *time.Location, at string) string {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return ""
	}
	return t.In(zone).Format(time.DateOnly)
}

func (a *api) sheet(ctx context.Context, v *base.Viewer, id int64) (*sheet, error) {
	got, err := a.quote(ctx, v, id)
	if err != nil {
		return nil, err
	}
	all := got.(map[string]any)
	q := all["quote"].(map[string]any)
	money := func(m map[string]any, k string) *int64 {
		if n, ok := m[k].(int64); ok {
			return &n
		}
		return nil
	}
	text := func(m map[string]any, k string) string { s, _ := m[k].(string); return s }
	s := &sheet{Number: text(q, "number"), Name: text(q, "name"), Prepared: dayOf(a.e.Catalog().Zone(), text(q, "created_at")), Expires: text(q, "expiration_date"),
		Contact: text(q, "contact_id.name"), Email: text(q, "email"), Phone: text(q, "phone"), Terms: text(q, "terms"), Subtotal: money(q, "subtotal"), Owner: v.Name, OwnerEmail: v.Email}
	if to := text(q, "billing_name"); to != "" {
		s.To = append(s.To, to)
	} else if account, _ := all["account"].(map[string]any)["name"].(string); account != "" {
		s.To = append(s.To, account)
	}
	place := strings.Join(filled(text(q, "billing_city"), strings.Join(filled(text(q, "billing_state"), text(q, "billing_postal_code")), " ")), ", ")
	s.To = append(s.To, filled(text(q, "billing_street"), place, text(q, "billing_country"))...)
	total := money(q, "total")
	s.Subtotal = total
	tax, taxed := q["tax"].(int64)
	shipping, shipped := q["shipping"].(int64)
	if taxed && tax != 0 {
		s.Tax = &tax
	}
	if shipped && shipping != 0 {
		s.Shipping = &shipping
	}
	rate := a.e.Catalog().Company.TaxRate
	s.Exempt = rate > 0 && all["account"].(map[string]any)["is_tax_exempt"] == true
	if taxed && tax != 0 {
		s.TaxRate = number(q["tax_rate"])
	}
	if total != nil && taxed && shipped {
		s.Total = ref(*total + tax + shipping)
	}
	for _, l := range all["lines"].([]map[string]any) {
		line := sheetLine{Name: text(l, "name"), Description: text(l, "description"), Price: money(l, "unit_price"), Total: money(l, "total"), Discount: number(l["discount_percent"]), NoTax: rate > 0 && !s.Exempt && l["is_tax_exempt"] == true}
		if l["quantity"] != nil {
			line.Quantity = ref(number(l["quantity"]))
		}
		s.Lines = append(s.Lines, line)
	}
	return s, nil
}

func ref[T any](v T) *T { return &v }

func filled(parts ...string) []string {
	var out []string
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// fingerprint is what a customer agrees to: the sheet without who prepared it.
func (s *sheet) fingerprint() string {
	agreed := *s
	agreed.Owner, agreed.OwnerEmail = "", ""
	b, _ := json.Marshal(agreed)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// shared is a quote as its owner reads it, ready to be kept as a version.
func (a *api) shared(ctx context.Context, id int64) func(owner *base.Viewer) (*engine.Shared, error) {
	return func(owner *base.Viewer) (*engine.Shared, error) {
		s, err := a.sheet(ctx, owner, id)
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(s)
		var amount, expires any
		if len(s.Lines) > 0 && s.Lines[0].Total != nil {
			var sum int64
			for _, l := range s.Lines {
				sum += *l.Total
			}
			amount = sum
		}
		if s.Expires != "" {
			expires = s.Expires
		}
		return &engine.Shared{Sheet: b, Fingerprint: s.fingerprint(), Amount: amount, Expires: expires, Language: a.e.Catalog().Company.Language}, nil
	}
}

func (a *api) shareQuote(v *base.Viewer, r *http.Request) (any, error) {
	return a.e.ShareQuote(r.Context(), v, app.ID(r), a.shared(r.Context(), app.ID(r)))
}

func (a *api) withdrawQuote(v *base.Viewer, r *http.Request) (any, error) {
	return nil, a.e.WithdrawQuote(r.Context(), v, app.ID(r))
}

func (a *api) quoteLife(v *base.Viewer, r *http.Request) (any, error) {
	return a.e.QuoteLife(r.Context(), v, app.ID(r), func(owner *base.Viewer) (string, error) {
		s, err := a.sheet(r.Context(), owner, app.ID(r))
		if err != nil {
			return "", err
		}
		return s.fingerprint(), nil
	})
}

// quotePDF makes a quote's PDF as its customer would read it, and keeps it among its
// opportunity's files (the quote's own, when it has none), to go with the mail that sends it.
// The same PDF made again is the file already there.
func (a *api) quotePDF(v *base.Viewer, r *http.Request) (any, error) {
	s, err := a.sheet(r.Context(), v, app.ID(r))
	if err != nil {
		return nil, err
	}
	p, err := a.paper(r.Context(), a.e.Catalog().Company.Language, s)
	if err != nil {
		return nil, err
	}
	q, err := a.e.Get(r.Context(), v, "quote", app.ID(r), []string{"opportunity_id"})
	if err != nil {
		return nil, err
	}
	object, on := "quote", app.ID(r)
	if deal, ok := q["opportunity_id"].(int64); ok {
		object, on = "opportunity", deal
	}
	body, name := p.pdf(), strings.Join(filled(s.Number, strings.NewReplacer("/", "-", "\\", "-").Replace(s.Name)), " ")+".pdf"
	there, err := a.e.Files(r.Context(), v, object, on)
	if err != nil {
		return nil, err
	}
	for _, f := range there {
		if f.Name == name && f.Size == int64(len(body)) {
			return f, nil
		}
	}
	return a.e.AddFile(r.Context(), v, object, on, name, bytes.NewReader(body))
}

// quoteWords are the words of the mail that sends a quote, in its customer's language: whom it
// greets, the quote by number and name, the day it stops, and the place its link goes.
func (a *api) quoteWords(ctx context.Context, v *base.Viewer, id int64) (string, string, error) {
	q, err := a.e.Get(ctx, v, "quote", id, []string{"number", "name", "expiration_date", "contact_id.first_name"})
	if err != nil {
		return "", "", err
	}
	lang, text := a.e.Catalog().Company.Language, func(k string) string { s, _ := q[k].(string); return s }
	subject := i18n.T("quote.mail_subject", "Quote {number}: {name}", "number", text("number"), "name", text("name")).In(lang)
	body := i18n.T("quote.mail_body", "{named, select, yes {Hello {who},} other {Hello,}}\n\nHere is our quote {number} for {name}{dated, select, yes {, good until {until}} other {}}. Read it, ask us anything and accept it here:\n{link}\n\nThe quote is attached as a PDF too.",
		"named", map[bool]string{true: "yes", false: "no"}[text("contact_id.first_name") != ""], "who", text("contact_id.first_name"), "number", text("number"), "name", text("name"),
		"dated", map[bool]string{true: "yes", false: "no"}[text("expiration_date") != ""], "until", onDay(lang, text("expiration_date")), "link", engine.QuoteLink).In(lang)
	return subject, body, nil
}

// paper is a sheet as a page draws it, in its reader's language: every amount, number and day
// already formatted.
type paper struct {
	Seller                         *engine.Seller
	Lang                           string
	Logo                           template.URL
	Address                        []string
	Number, Name, Prepared, Expire string
	To                             []string
	Contact, Email, Phone          string
	Owner, OwnerEmail              string
	Lines                          []paperLine
	Discounts                      bool
	Subtotal, Discount, Tax        string
	TaxRate                        float64 // the tax as a percent of the lines it is on, to two places
	Exempt                         bool
	Shipping, Total                string
	Terms                          string
	PageCount                      template.CSS
	// What the customer may do and has done, on their page only: State is open, accepted,
	// declined, expired, withdrawn or replaced; Token their link's.
	Customer        bool
	State, Token    string
	Answered, By    string
	Asked, Said     string
	Failed          string
	Name1, Question string
}

type paperLine struct {
	Name, Description, Quantity, Price, Discount, Total string
	NoTax                                               bool
}

func (a *api) paper(ctx context.Context, lang string, s *sheet) (*paper, error) {
	seller, err := a.e.Seller(ctx)
	if err != nil {
		return nil, err
	}
	c := a.e.Catalog()
	amount := func(n *int64) string {
		if n == nil {
			return ""
		}
		return c.Exact(*n)
	}
	p := &paper{Seller: seller, Lang: lang, Address: filled(strings.Split(seller.Address, "\n")...), Number: s.Number, Name: s.Name, Prepared: onDay(lang, s.Prepared), Expire: onDay(lang, s.Expires),
		To: s.To, Contact: s.Contact, Email: s.Email, Phone: s.Phone, Owner: s.Owner, OwnerEmail: s.OwnerEmail, Terms: s.Terms,
		Tax: amount(s.Tax), Shipping: amount(s.Shipping), Total: amount(s.Total), Discount: amount(s.Discount), PageCount: pageCount(lang)}
	if len(seller.Logo) > 0 {
		p.Logo = template.URL("data:" + seller.LogoType + ";base64," + base64.StdEncoding.EncodeToString(seller.Logo))
	}
	if s.Tax != nil || s.Shipping != nil || s.Exempt {
		p.Subtotal, p.Exempt = amount(s.Subtotal), s.Exempt
	}
	p.TaxRate = s.TaxRate
	for _, l := range s.Lines {
		line := paperLine{Name: l.Name, Description: l.Description, Price: amount(l.Price), Total: amount(l.Total), NoTax: l.NoTax}
		if l.Quantity != nil {
			line.Quantity = i18n.Format(lang, "{n, number}", map[string]any{"n": *l.Quantity})
		}
		if l.Discount != 0 {
			line.Discount, p.Discounts = i18n.T("quote.off", "{p, number}% off", "p", l.Discount).In(lang), true
		}
		p.Lines = append(p.Lines, line)
	}
	return p, nil
}

var months = [...]i18n.Msg{i18n.T("format.month.1", "Jan"), i18n.T("format.month.2", "Feb"), i18n.T("format.month.3", "Mar"), i18n.T("format.month.4", "Apr"),
	i18n.T("format.month.5", "May"), i18n.T("format.month.6", "Jun"), i18n.T("format.month.7", "Jul"), i18n.T("format.month.8", "Aug"), i18n.T("format.month.9", "Sep"),
	i18n.T("format.month.10", "Oct"), i18n.T("format.month.11", "Nov"), i18n.T("format.month.12", "Dec")}

// onDay is a day on a document, with its year, since a quote is kept: the catalog's month names
// and its order of day, month and year.
func onDay(lang, day string) string {
	t, err := time.Parse(time.DateOnly, day[:min(len(day), 10)])
	if err != nil {
		return ""
	}
	month := months[t.Month()-1].In(lang)
	return i18n.T("format.day", "{month} {day}, {year}", "month", month, "day", strconv.Itoa(t.Day()), "year", strconv.Itoa(t.Year())).In(lang)
}

// pageCount is a printed page's "Page 1 of 2", as CSS a page's margin draws: the language's
// words, with the counters where its pattern puts them.
func pageCount(lang string) template.CSS {
	pattern := i18n.T("quote.page", "Page {page} of {pages}").Pattern(lang)
	quote := func(s string) string {
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", " ", "<", `\3c `).Replace(s) + `"`
	}
	var out []string
	for pattern != "" {
		at := strings.IndexByte(pattern, '{')
		end := strings.IndexByte(pattern, '}')
		if at < 0 || end < at {
			out = append(out, quote(pattern))
			break
		}
		out = append(out, quote(pattern[:at]), "counter("+map[bool]string{true: "pages", false: "page"}[pattern[at+1:end] == "pages"]+")")
		pattern = pattern[end+1:]
	}
	return template.CSS(strings.Join(out, " "))
}

// quotePage is the page for someone signed in who may read the quote, as it is now.
func (a *api) quotePage(w http.ResponseWriter, r *http.Request) {
	v, err := a.Viewer(r)
	if err == nil && v == nil {
		http.Error(w, "Sign in to use the CRM.", http.StatusUnauthorized)
		return
	}
	var s *sheet
	if err == nil {
		s, err = a.sheet(r.Context(), v, app.ID(r))
	}
	var p *paper
	if err == nil {
		p, err = a.paper(r.Context(), a.Lang(r, v), s)
	}
	if err != nil {
		a.refused(w, r, err, shown{Title: i18n.T("quote.title", "Quote").In(a.Lang(r, v))})
		return
	}
	a.draw(w, r, http.StatusOK, "quote", shown{Title: s.Number, Quote: p})
}

// customerPage is the version a link names as its customer reads it, and what they may do.
func (a *api) customerPage(r *http.Request, token string) (*paper, int64, error) {
	q, err := a.e.QuoteFor(r.Context(), token)
	if err != nil {
		return nil, 0, err
	}
	var s sheet
	if err := json.Unmarshal(q.Sheet, &s); err != nil {
		return nil, 0, err
	}
	lang := a.Lang(r, nil)
	p, err := a.paper(r.Context(), lang, &s)
	if err != nil {
		return nil, 0, err
	}
	p.Customer, p.Token = true, token
	now, err := a.sheet(r.Context(), q.Owner, q.Quote)
	changed := err != nil || now.fingerprint() != q.Fingerprint
	switch {
	case q.Answer != "":
		p.State, p.Answered, p.By = q.Answer, onDay(lang, dayOf(a.e.Catalog().Zone(), q.AnsweredAt)), q.AnsweredBy
	case q.WithdrawnAt != "":
		p.State = "withdrawn"
	case !q.Newest || changed:
		p.State = "replaced"
	case q.Expired:
		p.State = "expired"
	default:
		p.State = "open"
	}
	return p, q.Questions, nil
}

func (a *api) customerQuote(w http.ResponseWriter, r *http.Request) {
	lang := a.Lang(r, nil)
	p, _, err := a.customerPage(r, r.PathValue("token"))
	if err != nil {
		a.refused(w, r, err, shown{Title: i18n.T("quote.title", "Quote").In(lang)})
		return
	}
	p.Asked = r.URL.Query().Get("done")
	a.draw(w, r, http.StatusOK, "quote", shown{Company: p.Seller.Name, Title: p.Number, Quote: p})
}

// quoteSeen is the page's own word that it was opened. A colleague who may read the quote is
// not its customer, so their look makes nothing Viewed; nor does a link preview, which runs no
// script.
func (a *api) quoteSeen(w http.ResponseWriter, r *http.Request) {
	if !looks.allow(sender(r), time.Now()) {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	q, err := a.e.QuoteFor(r.Context(), r.PathValue("token"))
	if err == nil {
		if v, _ := a.Viewer(r); v != nil {
			if _, mine := a.e.Get(r.Context(), v, "quote", q.Quote, []string{"id"}); mine == nil {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		err = a.e.QuoteSeen(r.Context(), r.PathValue("token"))
	}
	var refusal *base.Error
	switch {
	case errors.As(err, &refusal):
		w.WriteHeader(refusal.Status)
	case err != nil:
		app.Failed(w, r, err, false)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// quoteAnswer takes an acceptance, with the name typed, or a decline, with why if said.
func (a *api) quoteAnswer(w http.ResponseWriter, r *http.Request) {
	token, lang := r.PathValue("token"), a.Lang(r, nil)
	if !quoteAnswers.allow(sender(r), time.Now()) {
		a.refused(w, r, &base.Error{Status: http.StatusTooManyRequests}, shown{Title: i18n.T("quote.title", "Quote").In(lang)})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		a.refused(w, r, &base.Error{Status: http.StatusBadRequest}, shown{Title: i18n.T("quote.title", "Quote").In(lang)})
		return
	}
	accept := strings.HasSuffix(r.URL.Path, "/accept")
	q, err := a.e.QuoteFor(r.Context(), token)
	var fingerprint, who string
	if err == nil {
		var s sheet
		json.Unmarshal(q.Sheet, &s)
		who = cmp.Or(s.Contact, first(s.To))
		if now, err := a.sheet(r.Context(), q.Owner, q.Quote); err == nil {
			fingerprint = now.fingerprint()
		}
		err = a.e.AnswerQuote(r.Context(), token, engine.QuoteAnswer{Accept: accept, Name: r.PostForm.Get("name"), Reason: r.PostForm.Get("reason"), From: sender(r), Fingerprint: fingerprint, Who: who})
	}
	a.answered(w, r, token, err, func(p *paper) { p.Name1, p.Question = r.PostForm.Get("name"), r.PostForm.Get("reason") }, "")
}

func (a *api) quoteAsk(w http.ResponseWriter, r *http.Request) {
	token, lang := r.PathValue("token"), a.Lang(r, nil)
	if !quoteAnswers.allow(sender(r), time.Now()) {
		a.refused(w, r, &base.Error{Status: http.StatusTooManyRequests}, shown{Title: i18n.T("quote.title", "Quote").In(lang)})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		a.refused(w, r, &base.Error{Status: http.StatusBadRequest}, shown{Title: i18n.T("quote.title", "Quote").In(lang)})
		return
	}
	q, err := a.e.QuoteFor(r.Context(), token)
	if err == nil {
		var s sheet
		json.Unmarshal(q.Sheet, &s)
		err = a.e.AskAboutQuote(r.Context(), token, r.PostForm.Get("question"), cmp.Or(s.Contact, first(s.To)))
	}
	a.answered(w, r, token, err, func(p *paper) { p.Question = r.PostForm.Get("question") }, "asked")
}

// answered sends the customer back to their page: what they sent kept and said wrong when it
// was, the page itself when the version can no longer take it (it says why).
func (a *api) answered(w http.ResponseWriter, r *http.Request, token string, err error, kept func(*paper), done string) {
	var refusal *base.Error
	lang := a.Lang(r, nil)
	if errors.As(err, &refusal) && refusal.Status == http.StatusBadRequest {
		p, _, err := a.customerPage(r, token)
		if err != nil {
			a.refused(w, r, err, shown{Title: i18n.T("quote.title", "Quote").In(lang)})
			return
		}
		kept(p)
		p.Failed, p.Said = strings.TrimPrefix(r.URL.Path[strings.LastIndexByte(r.URL.Path, '/'):], "/"), refusal.In(lang)
		a.draw(w, r, http.StatusBadRequest, "quote", shown{Company: p.Seller.Name, Title: p.Number, Quote: p})
		return
	}
	if err != nil && !(errors.As(err, &refusal) && (refusal.Status == http.StatusConflict || refusal.Status == http.StatusGone)) {
		a.refused(w, r, err, shown{Title: i18n.T("quote.title", "Quote").In(lang)})
		return
	}
	to := "/quotes/" + url.PathEscape(token)
	if done != "" && err == nil {
		to += "?done=" + done + "#answer"
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

var _ = template.Must(pages.Parse(`{{define "quote"}}{{template "head" .}}{{with .Quote}}
<style>
main{max-width:880px}.bar{display:none}
.band{display:flex;align-items:center;gap:12px;flex-wrap:wrap;border-radius:14px;padding:12px 16px;font-weight:600;background:var(--warn-wash);color:var(--warn)}
.band.accepted{background:var(--good-wash);color:var(--good)}.band.declined,.band.withdrawn{background:#eef0f3;color:var(--soft)}
.band span{flex:1;min-width:200px}.band small{display:block;font-weight:450;color:var(--soft);margin-top:2px}
.doc{background:#fff;border-radius:8px;box-shadow:0 0 0 1px rgb(21 23 28/.05),0 2px 4px rgb(21 23 28/.04),0 18px 40px -12px rgb(21 23 28/.12);padding:clamp(20px,6vw,56px);display:grid;gap:28px;position:relative}
.doc.dim>*{opacity:.72;filter:grayscale(1)}
.doc-h{display:flex;justify-content:space-between;gap:24px;flex-wrap:wrap;align-items:flex-start}
.seller{display:grid;gap:2px;font-size:13px;color:var(--soft);max-width:320px}.seller b{font-size:16px;color:var(--ink);margin-top:10px}
.seller .logo{max-height:48px;max-width:180px;object-fit:contain;justify-self:start}
.tile{width:40px;height:40px;border-radius:12px;background:var(--fill,var(--accent));color:#fff;display:grid;place-items:center;font-style:normal;font-weight:700;font-size:18px}
.ident{display:grid;gap:6px;justify-items:end;text-align:end}
.ident .kind{font-size:12px;letter-spacing:.08em;text-transform:uppercase;color:var(--mute);font-weight:650}
.ident .num{font-size:26px;font-weight:700;letter-spacing:-.01em;line-height:1}
.ident dl{display:grid;grid-template-columns:auto auto;gap:2px 14px;margin:6px 0 0;font-size:13px}.ident dt{color:var(--mute)}.ident dd{margin:0;font-weight:600}
.parties{display:grid;grid-template-columns:1fr 1fr;gap:24px;font-size:14px}.parties div{display:grid;gap:1px;align-content:start}
.lbl{font-size:12px;color:var(--mute);font-weight:600;margin-bottom:4px}
.doc h1{font-size:22px}
.ln{width:100%;border-collapse:collapse;font-size:14px}
.ln th{font-size:12px;font-weight:600;color:var(--mute);text-align:end;padding:0 0 8px 12px;border-bottom:1px solid var(--ink)}
.ln th:first-child{text-align:start;padding-inline-start:0}
.ln td{padding:12px 0 12px 12px;border-bottom:1px solid var(--rule);text-align:end;vertical-align:top;font-variant-numeric:tabular-nums;white-space:nowrap}
.ln tr:last-child td{border-bottom:0}
.ln td:first-child{text-align:start;padding-inline-start:0;white-space:normal;overflow-wrap:anywhere}
.ln td small{display:block;color:var(--mute);font-size:12px;margin-top:2px}.ln .t{font-weight:650}.ln .d{color:var(--good)}
.ln-n{display:none}
.sums{display:grid;grid-template-columns:1fr auto;gap:6px 0;margin:0;margin-inline-start:auto;min-width:min(300px,100%);font-variant-numeric:tabular-nums;padding-top:12px;border-top:1px solid var(--rule)}
.sums dt{color:var(--soft);padding-inline-end:24px}.sums dd{margin:0;text-align:end}
.sums .all{font-weight:700;font-size:18px;padding-top:10px;margin-top:4px;border-top:1px solid var(--ink)}
.sums.only .all{border-top:0;margin-top:0}
.terms h2{font-size:12px;color:var(--mute);margin-bottom:4px}.terms p{margin:0;white-space:pre-wrap;color:var(--soft);font-size:12.5px;line-height:1.6}
.sign{display:none;grid-template-columns:2fr 1fr 2fr;gap:24px;padding-top:28px}.sign div{border-top:1px solid var(--ink);padding-top:6px;font-size:11px;color:var(--mute)}
.stamp{display:none;gap:12px;align-items:center;border:1.5px solid var(--good);color:var(--good);border-radius:12px;padding:10px 14px;justify-self:start;font-weight:650}
.stamp small{display:block;font-weight:450;color:var(--soft)}
.answer{display:grid;gap:16px}
.answer h2{font-size:17px}
.accept{display:grid;grid-template-columns:1fr auto;gap:10px;align-items:end}
.accept label{grid-column:1}.accept .btn{min-width:180px;min-height:50px}
.more{display:flex;gap:8px;flex-wrap:wrap}.more details:not([open]){background:none;box-shadow:none;padding:0;flex:none}.more details[open]{flex:1 1 100%}
.more summary{list-style:none;cursor:pointer}.quiet-btn{border-color:transparent;background:none;color:var(--mute)}.more summary::-webkit-details-marker{display:none}
.more details[open]{flex-basis:100%}.more details[open] summary{margin-bottom:12px}
.who{display:flex;gap:12px;align-items:center;flex-wrap:wrap}.who .face{font-style:normal;width:40px;height:40px;border-radius:50%;background:var(--wash);color:var(--aink,var(--accent));display:grid;place-items:center;font-weight:700}
.who span{flex:1;min-width:160px;display:grid}.who small{color:var(--mute);font-size:12px}
.quiet{background:none;border:0;color:var(--mute);font:inherit;font-size:13px;cursor:pointer;min-height:44px;padding:0 8px}
.acts{display:flex;justify-content:flex-end;gap:8px}
.who a.btn{white-space:nowrap}
.pin{display:none}
@media print{.pin{display:none!important}}
.sums{margin-top:12px}
@media (max-width:639.98px){
.pin{display:flex;position:sticky;bottom:0;z-index:2;align-items:center;gap:8px;background:#fff;box-shadow:0 -1px 0 var(--rule),0 -8px 24px -12px rgb(21 23 28/.18);transition:transform .2s,opacity .2s}
.pin.away{transform:translateY(110%);opacity:0;pointer-events:none}
.pin span{flex:1;min-width:0;display:grid}.pin b{font-size:18px;font-variant-numeric:tabular-nums}.pin small{color:var(--mute);font-size:12px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.pin.late b{color:var(--warn)}.pin .btn{min-height:44px;white-space:nowrap}
.pin{bottom:0;margin:0 -16px -16px;border-radius:16px 16px 0 0;padding:10px 16px calc(10px + env(safe-area-inset-bottom))}
.doc{border-radius:6px}.ident{justify-items:start;text-align:start}.ident dd{text-align:start}
.parties{grid-template-columns:1fr}
.ln thead{display:none}.ln,.ln tbody,.ln tr,.ln td{display:block}
.ln tr{display:grid;grid-template-columns:1fr auto;gap:2px 12px;padding:12px 0;border-bottom:1px solid var(--rule)}
.ln td{border:0;padding:0}.ln td.q,.ln td.p,.ln td.d{display:none}
.ln td:first-child{grid-column:1;grid-row:1}.ln td.t{grid-column:2;grid-row:1}.ln-n{display:block;color:var(--mute);font-size:12px}
.ln tr:last-child{border-bottom:0}.sums{margin-top:0;min-width:100%}.sums dt{padding-inline-end:0}
.accept{grid-template-columns:1fr}.accept .btn{width:100%}.who a.btn{flex:1}}
@page{margin:22mm 18mm 20mm;
@top-left{content:"{{.Seller.Name}}";font:500 8pt Figtree,sans-serif;color:#555}
@top-right{content:"{{t $.Lang "quote.kind" "Quote"}} {{.Number}}";font:500 8pt Figtree,sans-serif;color:#555}
@bottom-left{content:"{{.Number}} · {{.Name}}";font:500 8pt Figtree,sans-serif;color:#555}
@bottom-right{content:{{.PageCount}};font:500 8pt Figtree,sans-serif;color:#555}}
@page:first{@top-left{content:none}@top-right{content:none}}
@media print{
body{background:#fff;min-height:0;font-size:10.5pt;color:#000}main{padding:0;max-width:none;display:block}
.band,.answer,.acts,.dim-note{display:none}
.doc,.doc.dim{box-shadow:none;padding:0;border-radius:0;gap:18pt}.doc.dim>*{opacity:1;filter:none}
.doc,.doc *{color:#000!important}.tile{background:none;box-shadow:inset 0 0 0 1.5px #000}.ln th,.ln td{border-color:#000}.ln td{border-bottom-color:#bbb}
.ln thead{display:table-header-group}.ln tr{break-inside:avoid}.doc-h,.parties,.sums,.terms,.sign,.stamp{break-inside:avoid}.terms p{orphans:3;widows:3}
.sign,.stamp{display:grid}.stamp{display:flex;border-color:#000;color:#000}
a{color:inherit;text-decoration:none}}
</style>
{{if .Customer}}{{if eq .State "accepted"}}<div class="band accepted" role="status">{{template "mark" "done"}}<span>{{t $.Lang "quote.accepted_by" "Accepted by {name} on {day}" "name" .By "day" .Answered}}</span><button class="btn fill" type="button" data-print>{{t $.Lang "quote.print_accepted" "Print the accepted copy"}}</button></div>
{{else if eq .State "declined"}}<div class="band declined" role="status">{{template "mark" "cancel"}}<span>{{t $.Lang "quote.declined_on" "Declined on {day}" "day" .Answered}}</span></div>
{{else if eq .State "expired"}}<div class="band" role="status">{{template "mark" "clock"}}<span>{{t $.Lang "quote.expired_on" "Expired on {day}" "day" .Expire}}<small>{{t $.Lang "quote.ask_new" "Ask {company} for a new one." "company" .Seller.Name}}</small></span></div>
{{else if eq .State "withdrawn"}}<div class="band withdrawn" role="status">{{template "mark" "cancel"}}<span>{{t $.Lang "quote.withdrawn_band" "{company} withdrew this quote" "company" .Seller.Name}}<small>{{t $.Lang "quote.cannot_accept" "It can no longer be accepted."}}</small></span></div>
{{else if eq .State "replaced"}}<div class="band" role="status">{{template "mark" "refresh"}}<span>{{t $.Lang "quote.replaced_band" "This quote changed since it was sent"}}<small>{{t $.Lang "quote.ask_latest" "Ask {company} for the latest version." "company" .Seller.Name}}</small></span></div>{{end}}{{end}}
<article class="doc{{if or (eq .State "expired") (eq .State "withdrawn") (eq .State "replaced")}} dim{{end}}">
<header class="doc-h"><div class="seller">{{if .Logo}}<img class="logo" src="{{.Logo}}" alt="{{.Seller.Name}}">{{else}}<i class="tile" aria-hidden="true">{{initial .Seller.Name}}</i>{{end}}<b>{{.Seller.Name}}</b>
{{range .Address}}<span>{{.}}</span>{{end}}{{with .Seller.Phone}}<span>{{.}}</span>{{end}}{{with .Seller.Email}}<span>{{.}}</span>{{end}}{{with .Seller.TaxNumber}}<span>{{t $.Lang "quote.tax_number" "Tax no. {n}" "n" .}}</span>{{end}}</div>
<div class="ident"><span class="kind">{{t $.Lang "quote.kind" "Quote"}}</span><b class="num">{{.Number}}</b>
<dl>{{with .Prepared}}<dt>{{t $.Lang "quote.prepared" "Prepared"}}</dt><dd>{{.}}</dd>{{end}}{{with .Expire}}<dt>{{t $.Lang "quote.good_until" "Good until"}}</dt><dd>{{.}}</dd>{{end}}</dl></div></header>
<section class="parties"><div><span class="lbl">{{t $.Lang "quote.for" "For"}}</span>{{range $i, $l := .To}}{{if eq $i 0}}<b>{{$l}}</b>{{else}}<span>{{$l}}</span>{{end}}{{end}}{{with .Contact}}<span>{{.}}</span>{{end}}{{with .Email}}<span>{{.}}</span>{{end}}{{with .Phone}}<span>{{.}}</span>{{end}}</div>
{{with .Owner}}<div><span class="lbl">{{t $.Lang "quote.prepared_by" "Prepared by"}}</span><b>{{.}}</b>{{with $.Quote.OwnerEmail}}<span>{{.}}</span>{{end}}</div>{{end}}</section>
<h1>{{.Name}}</h1>
<table class="ln"><thead><tr><th scope="col">{{t $.Lang "quote.item" "Item"}}</th><th scope="col">{{t $.Lang "quote.qty" "Qty"}}</th><th scope="col">{{t $.Lang "quote.price" "Price"}}</th>{{if .Discounts}}<th scope="col">{{t $.Lang "quote.discount" "Discount"}}</th>{{end}}<th scope="col">{{t $.Lang "quote.line_total" "Amount"}}</th></tr></thead><tbody>
{{range .Lines}}<tr><td>{{.Name}}{{with .Description}}<small>{{.}}</small>{{end}}{{if .NoTax}}<small class="nt">{{t $.Lang "quote.line_no_tax" "No tax"}}</small>{{end}}{{if .Quantity}}<span class="ln-n">{{.Quantity}} × {{.Price}}{{with .Discount}} · {{.}}{{end}}</span>{{end}}</td><td class="q">{{.Quantity}}</td><td class="p">{{.Price}}</td>{{if $.Quote.Discounts}}<td class="d">{{.Discount}}</td>{{end}}<td class="t">{{.Total}}</td></tr>
{{end}}</tbody></table>
<dl class="sums{{if not .Subtotal}} only{{end}}">{{with .Subtotal}}<dt>{{t $.Lang "quote.subtotal" "Subtotal"}}</dt><dd>{{.}}</dd>{{end}}{{with .Discount}}<dt>{{t $.Lang "quote.discount" "Discount"}}</dt><dd>{{.}}</dd>{{end}}{{with .Tax}}<dt>{{with $.Quote.TaxRate}}{{t $.Lang "quote.tax_rate" "Tax at {p, number}%" "p" .}}{{else}}{{t $.Lang "quote.tax" "Tax"}}{{end}}</dt><dd>{{.}}</dd>{{else}}{{if $.Quote.Exempt}}<dt>{{t $.Lang "quote.tax" "Tax"}}</dt><dd>{{t $.Lang "quote.exempt" "Exempt"}}</dd>{{end}}{{end}}{{with .Shipping}}<dt>{{t $.Lang "quote.shipping" "Shipping"}}</dt><dd>{{.}}</dd>{{end}}{{with .Total}}<dt class="all">{{t $.Lang "quote.total" "Total"}}</dt><dd class="all">{{.}}</dd>{{end}}</dl>
{{with .Terms}}<section class="terms"><h2>{{t $.Lang "quote.terms" "Terms"}}</h2><p>{{.}}</p></section>{{end}}
{{if eq .State "accepted"}}<div class="stamp">{{template "mark" "done"}}<span>{{t $.Lang "quote.accepted_stamp" "Accepted by {name}" "name" .By}}<small>{{t $.Lang "quote.accepted_online" "Accepted on the quote’s page, {day}" "day" .Answered}}</small></span></div>
{{else}}<section class="sign" aria-label="{{t $.Lang "quote.sign" "To accept"}}"><div>{{t $.Lang "quote.sign_name" "Accepted by (name)"}}</div><div>{{t $.Lang "quote.sign_date" "Date"}}</div><div>{{t $.Lang "quote.sign_signature" "Signature"}}</div></section>{{end}}
</article>
{{if .Customer}}<section class="answer" id="answer">
{{if eq .Asked "asked"}}<p class="note" role="status">{{template "mark" "check"}}{{t $.Lang "quote.asked" "Sent. {name} will answer you." "name" (or .Owner .Seller.Name)}}</p>{{end}}
{{if eq .State "open"}}<form class="card accept" id="accept" method="post" action="/quotes/{{.Token}}/accept"><h2 style="grid-column:1/-1">{{t $.Lang "quote.accept_title" "Accept this quote"}}</h2>
{{if eq .Failed "accept"}}<p class="said" role="alert" style="grid-column:1/-1">{{.Said}}</p>{{end}}
<label>{{t $.Lang "quote.your_name" "Your name"}}<input type="text" name="name" required maxlength="120" autocomplete="name" placeholder="{{t $.Lang "quote.name_hint" "As you would sign it"}}" value="{{.Name1}}"></label>
<button class="btn fill" type="submit">{{t $.Lang "quote.accept" "Accept quote"}}</button>
<p class="meta" style="grid-column:1/-1;margin:0">{{t $.Lang "quote.kept" "Your name, the time and the address you answer from are kept with your answer."}}</p></form>{{end}}
<div class="more">
{{if eq .State "open"}}<details class="card"{{if eq .Failed "decline"}} open{{end}}><summary class="btn quiet-btn">{{t $.Lang "quote.decline" "Decline"}}</summary><form class="stack" method="post" action="/quotes/{{.Token}}/decline">
{{if eq .Failed "decline"}}<p class="said" role="alert">{{.Said}}</p>{{end}}<textarea name="reason" maxlength="2000" placeholder="{{t $.Lang "quote.why" "Anything you'd like us to know? (optional)"}}" aria-label="{{t $.Lang "quote.why_label" "Why you decline"}}">{{.Question}}</textarea>
<div class="row" style="justify-content:flex-end"><button class="btn" type="submit">{{t $.Lang "quote.decline_quote" "Decline quote"}}</button></div></form></details>{{end}}
{{if or (eq .State "open") (eq .State "accepted") (eq .State "declined")}}<details class="card"{{if eq .Failed "ask"}} open{{end}}><summary class="btn">{{t $.Lang "quote.ask" "Ask a question"}}</summary>{{template "quote-ask" .}}</details></div>
{{else}}</div><section class="card stack"><h2>{{if eq .State "expired"}}{{t $.Lang "quote.ask_for_new" "Ask for a new one"}}{{else}}{{t $.Lang "quote.ask" "Ask a question"}}{{end}}</h2>{{template "quote-ask" .}}</section>{{end}}
<div class="card who"><i class="face" aria-hidden="true">{{initial (or .Owner .Seller.Name)}}</i><span><b>{{or .Owner .Seller.Name}}</b><small>{{.Seller.Name}}</small></span>
{{with .Seller.Phone}}<a class="btn" href="tel:{{.}}">{{template "mark" "phone"}}{{.}}</a>{{end}}{{with (or .OwnerEmail .Seller.Email)}}<a class="btn" href="mailto:{{.}}">{{template "mark" "mail"}}{{t $.Lang "quote.write" "Write"}}</a>{{end}}</div>
{{if ne .State "accepted"}}<div class="acts"><button class="quiet" type="button" data-print>{{t $.Lang "quote.print" "Print or save as PDF"}}</button></div>{{end}}
</section>
{{if eq .State "open"}}<nav class="pin" aria-label="{{t $.Lang "quote.answer" "Your answer"}}"><span>{{with .Total}}<b>{{.}}</b>{{end}}{{with .Expire}}<small>{{t $.Lang "quote.good_until_day" "Good until {day}" "day" .}}</small>{{end}}</span><a class="btn" href="#ask" data-to="ask">{{t $.Lang "quote.ask_short" "Ask"}}</a><a class="btn fill" href="#accept" data-to="accept">{{t $.Lang "quote.accept_short" "Accept"}}</a></nav>
{{else if eq .State "expired"}}<nav class="pin late" aria-label="{{t $.Lang "quote.answer" "Your answer"}}"><span><b>{{t $.Lang "quote.expired_short" "Expired"}}</b><small>{{.Expire}}</small></span><a class="btn fill" href="#ask" data-to="ask">{{t $.Lang "quote.ask_for_new" "Ask for a new one"}}</a></nav>{{end}}
<script nonce="{{$.Nonce}}">document.querySelectorAll('[data-print]').forEach(b=>b.addEventListener('click',()=>print()));fetch(location.pathname+'/seen',{method:'POST',keepalive:true}).catch(()=>{})
const pin=document.querySelector('.pin'),answer=document.getElementById('answer');
if(pin&&answer)new IntersectionObserver(([e])=>pin.classList.toggle('away',e.isIntersecting),{rootMargin:'0px 0px -35% 0px'}).observe(answer);
document.querySelectorAll('[data-to]').forEach(a=>a.addEventListener('click',e=>{e.preventDefault();const to=document.getElementById(a.dataset.to),box=to.closest('details');if(box)box.open=true;to.scrollIntoView({behavior:'smooth',block:'center'});to.querySelector('input,textarea')?.focus({preventScroll:true})}))</script>
{{else}}<div class="acts"><button class="btn fill" type="button" data-print>{{t $.Lang "quote.print" "Print or save as PDF"}}</button></div>
<script nonce="{{$.Nonce}}">document.querySelectorAll('[data-print]').forEach(b=>b.addEventListener('click',()=>print()))</script>{{end}}
{{end}}{{template "tail"}}{{end}}

{{define "quote-ask"}}<form class="stack" id="ask" method="post" action="/quotes/{{.Token}}/ask">
{{if eq .Failed "ask"}}<p class="said" role="alert">{{.Said}}</p>{{end}}<textarea name="question" required maxlength="2000" placeholder="{{if eq .State "expired"}}{{t .Lang "quote.new_hint" "What should the new one say?"}}{{else}}{{t .Lang "quote.question_hint" "Write your question"}}{{end}}" aria-label="{{t .Lang "quote.your_question" "Your question"}}">{{if ne .Failed "decline"}}{{.Question}}{{end}}</textarea>
<div class="row" style="justify-content:flex-end"><button class="btn{{if ne .State "open"}} fill{{end}}" type="submit">{{t .Lang "quote.send" "Send"}}</button></div></form>{{end}}`))
