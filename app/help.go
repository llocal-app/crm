package app

import (
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"errors"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/app"
	base "github.com/llocal-app/crm/base/engine"

	"llocal.app/kit"

	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/engine"
)

// The pages a company's customers see, on the open path /help that llocal.json names: the
// help center (categories, search, articles, "Was this helpful?", Contact us), a customer's
// request behind the link they were mailed, and the rating of it. Rendered here, so they are
// quick and search engines read them; light and quiet, in the company's name and the CRM's
// one colour. Everything a stranger sends is hostile: a link names one case or one rating,
// signed; what they may post is limited by address; nothing they reach reads a note, a draft
// or an internal article.

var figtree []byte

// accent is the CRM's one colour, as web/src/styles.css sets it.
const accent = "#2f5bd3"

var (
	replies = &limiter{sent: map[[32]byte][]time.Time{}, most: 20}
	ratings = &limiter{sent: map[[32]byte][]time.Time{}, most: 10}
	votes   = &limiter{sent: map[[32]byte][]time.Time{}, most: 30}
)

func (a *api) help() {
	a.Get("/help", a.helpHome)
	a.Get("/help/figtree.woff2", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "font/woff2")
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Write(figtree)
	})
	a.Get("/help/search", a.helpSearch)
	a.Get("/help/suggest", a.helpSuggest)
	a.Get("/help/categories/{name}", a.helpCategory)
	a.Get("/help/articles/{slug}", a.helpArticle)
	a.Post("/help/articles/{slug}/helpful", a.helpful)
	a.Get("/help/contact", a.helpContact)
	a.Get("/help/requests/{token}", a.requestPage)
	a.Post("/help/requests/{token}", a.requestReply)
	a.Get("/help/rate/{token}", a.ratePage)
	a.Post("/help/rate/{token}", a.rate)
}

// sender is who sent a request: the address nginx saw, never one the request names itself.
func sender(r *http.Request) string {
	if address := r.Header.Get("X-Real-IP"); address != "" {
		return address
	}
	address, _, _ := net.SplitHostPort(r.RemoteAddr)
	return address
}

// shown is what every public page is drawn with.
type shown struct {
	Company, Title, Accent, Nonce, Zone string
	Lang                                string
	Search                              string
	State                               *state
	Help                                *engine.Help
	Category                            *engine.HelpCategory
	Found                               []engine.HelpArticle
	Article                             *engine.HelpArticle
	Near                                []engine.HelpArticle
	Voted                               string
	Request                             *engine.Request
	Token                               string
	Sent, Writing                       bool
	Said                                string
	Rating                              *engine.Rating
	Good                                string
	Form                                *formShown
	Book                                *booking
	Booked                              *bookedShown
	Quote                               *paper
	// Stranger is a page of meetings or mail a stranger opens: it leads nowhere in the CRM,
	// only to the company's public address (Reach).
	Stranger bool
	Reach    engine.Documents
}

// state is a page that says one thing and offers one next step: not found, expired, sent.
type state struct {
	Mark, Title, Line, Next, Go string
}

func (a *api) draw(w http.ResponseWriter, r *http.Request, status int, page string, s shown) {
	s.Accent, s.Zone, s.Lang = accent, a.e.Catalog().Company.Zone, a.Lang(r, nil)
	script := "'none'"
	if s.Stranger = strings.HasPrefix(r.URL.Path, "/book/") || strings.HasPrefix(r.URL.Path, "/unsubscribe/"); s.Stranger {
		seller, err := a.e.Seller(r.Context())
		if err != nil {
			app.Failed(w, r, err, false)
			return
		}
		s.Reach = seller.Documents
	}
	if s.Form != nil && s.Form.Case || s.Quote != nil || s.Book != nil || s.Booked != nil {
		nonce := make([]byte, 12)
		rand.Read(nonce)
		s.Nonce = base64.RawStdEncoding.EncodeToString(nonce)
		script = "'nonce-" + s.Nonce + "'"
	}
	if s.Company == "" {
		s.Company = a.e.Catalog().Company.Name
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	policy := "default-src 'none'; style-src 'unsafe-inline'; font-src 'self'; img-src 'self' data:; form-action 'self'; connect-src 'self'; base-uri 'none'; script-src " + script
	switch { // a form is made to be embedded; a booking page, and what booking on it leads to, is shown beside its settings, by the CRM alone; no other page is ever framed
	case s.Form != nil:
	case strings.HasPrefix(r.URL.Path, "/book/"):
		policy += "; frame-ancestors 'self'"
	default:
		policy += "; frame-ancestors 'none'"
	}
	if strings.HasPrefix(r.URL.Path, "/help/requests/") || strings.HasPrefix(r.URL.Path, "/help/rate/") || s.Quote != nil {
		h.Set("Cache-Control", "no-store")
		h.Set("X-Robots-Tag", "noindex")
	}
	h.Set("Content-Security-Policy", policy)
	w.WriteHeader(status)
	if err := pages.ExecuteTemplate(w, page, s); err != nil {
		app.Failed(w, r, err, false)
	}
}

// refused draws what a stranger is told when the engine refuses: one page for each kind of
// refusal, saying nothing about why a link is no good beyond that it is not.
func (a *api) refused(w http.ResponseWriter, r *http.Request, err error, s shown) {
	var refusal *base.Error
	if !errors.As(err, &refusal) {
		app.Failed(w, r, err, false)
		return
	}
	switch refusal.Status {
	case http.StatusGone:
		s.State = &state{"clock", "This link has expired", "Write to us again and we'll pick it up.", "Contact us", "/help/contact"}
	case http.StatusTooManyRequests:
		s.State = &state{"pause", "That's a lot at once", "Try again in an hour.", "Go to Help", "/help"}
	case http.StatusConflict:
		s.State = &state{"done", refusal.Error(), "Anything else, write to us.", "Contact us", "/help/contact"}
	default:
		s.State = &state{"gone", "This page isn't here", "The link may be old, or mistyped.", "Go to Help", "/help"}
	}
	a.draw(w, r, refusal.Status, "state", s)
}

func (a *api) helpHome(w http.ResponseWriter, r *http.Request) {
	h, err := a.e.HelpCenter(r.Context())
	if err != nil {
		app.Failed(w, r, err, false)
		return
	}
	a.draw(w, r, http.StatusOK, "home", shown{Company: h.Company, Title: i18n.T("help.title", "Help").In(a.Lang(r, nil)), Help: h})
}

func (a *api) helpSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) > 200 {
		q = q[:200]
	}
	found, err := a.e.HelpSearch(r.Context(), q, 50)
	if err != nil {
		app.Failed(w, r, err, false)
		return
	}
	a.draw(w, r, http.StatusOK, "search", shown{Title: "Search", Search: q, Found: found})
}

// helpSuggest answers a case form's subject, as it is typed, with the articles that match.
func (a *api) helpSuggest(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	if len(q) > 200 {
		q = q[:200]
	}
	found, err := a.e.HelpSearch(r.Context(), q, 4)
	if err != nil {
		app.Failed(w, r, err, false)
		return
	}
	type hit struct {
		Title   string `json:"title"`
		URL     string `json:"url"`
		Snippet string `json:"snippet"`
	}
	out := []hit{}
	for _, f := range found {
		out = append(out, hit{f.Title, "/help/articles/" + url.PathEscape(f.Slug), f.Snippet})
	}
	w.Header().Set("Cache-Control", "no-store")
	kit.JSON(w, http.StatusOK, out)
}

func (a *api) helpCategory(w http.ResponseWriter, r *http.Request) {
	h, err := a.e.HelpCenter(r.Context())
	if err != nil {
		app.Failed(w, r, err, false)
		return
	}
	for _, c := range h.Categories {
		if c.Name == r.PathValue("name") && c.Name != "" {
			a.draw(w, r, http.StatusOK, "category", shown{Company: h.Company, Title: c.Name, Category: &c})
			return
		}
	}
	a.refused(w, r, &base.Error{Status: 404}, shown{Title: "Not found"})
}

func (a *api) helpArticle(w http.ResponseWriter, r *http.Request) {
	art, near, err := a.e.HelpArticleBySlug(r.Context(), r.PathValue("slug"))
	if err != nil {
		a.refused(w, r, err, shown{Title: "Not found"})
		return
	}
	a.draw(w, r, http.StatusOK, "article", shown{Title: art.Title, Article: art, Near: near, Voted: r.URL.Query().Get("voted")})
}

func (a *api) helpful(w http.ResponseWriter, r *http.Request) {
	if !votes.allow(sender(r), time.Now()) {
		a.refused(w, r, &base.Error{Status: http.StatusTooManyRequests}, shown{Title: "Later"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<10)
	r.ParseForm()
	yes := r.PostForm.Get("helpful") == "yes"
	if err := a.e.Helpful(r.Context(), r.PathValue("slug"), yes); err != nil {
		a.refused(w, r, err, shown{Title: "Not found"})
		return
	}
	http.Redirect(w, r, "/help/articles/"+url.PathEscape(r.PathValue("slug"))+"?voted="+map[bool]string{true: "yes", false: "no"}[yes], http.StatusSeeOther)
}

// helpContact leads to the first form that makes a case.
func (a *api) helpContact(w http.ResponseWriter, r *http.Request) {
	forms, err := a.loadForms(r.Context(), "f.is_active = 1 AND o.name = 'case'")
	if err != nil {
		app.Failed(w, r, err, false)
		return
	}
	if len(forms) == 0 {
		a.draw(w, r, http.StatusNotFound, "state", shown{Title: "Contact us", State: &state{"gone", "There's no way to write to us here yet", "Look for an answer in Help.", "Go to Help", "/help"}})
		return
	}
	http.Redirect(w, r, "/forms/"+url.PathEscape(forms[0].Slug), http.StatusSeeOther)
}

func (a *api) requestPage(w http.ResponseWriter, r *http.Request) {
	req, err := a.e.RequestPage(r.Context(), r.PathValue("token"))
	if err != nil {
		a.refused(w, r, err, shown{Title: "Your request"})
		return
	}
	a.draw(w, r, http.StatusOK, "request", shown{Company: req.Company, Title: "Request #" + called(req.Number), Request: req, Token: r.PathValue("token"), Sent: r.URL.Query().Get("sent") == "1"})
}

func (a *api) requestReply(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	if !replies.allow(sender(r), time.Now()) {
		a.refused(w, r, &base.Error{Status: http.StatusTooManyRequests}, shown{Title: "Later"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 40<<10)
	if err := r.ParseForm(); err != nil {
		a.refused(w, r, &base.Error{Status: http.StatusBadRequest}, shown{Title: "Your request"})
		return
	}
	err := a.e.RequestReply(r.Context(), token, r.PostForm.Get("body"))
	var refusal *base.Error
	if errors.As(err, &refusal) && refusal.Status == http.StatusBadRequest {
		req, err := a.e.RequestPage(r.Context(), token)
		if err != nil {
			a.refused(w, r, err, shown{Title: "Your request"})
			return
		}
		a.draw(w, r, http.StatusBadRequest, "request", shown{Company: req.Company, Title: "Request #" + called(req.Number), Request: req, Token: token, Said: refusal.Error(), Writing: true})
		return
	} else if err != nil {
		a.refused(w, r, err, shown{Title: "Your request"})
		return
	}
	http.Redirect(w, r, "/help/requests/"+url.PathEscape(token)+"?sent=1#reply", http.StatusSeeOther)
}

func (a *api) ratePage(w http.ResponseWriter, r *http.Request) {
	rating, err := a.e.RatingPage(r.Context(), r.PathValue("token"))
	if err != nil {
		a.refused(w, r, err, shown{Title: "How did we do?"})
		return
	}
	good := r.URL.Query().Get("score")
	if good != "good" && good != "bad" {
		good = ""
	}
	a.draw(w, r, http.StatusOK, "rate", shown{Company: rating.Company, Title: "How did we do?", Rating: rating, Token: r.PathValue("token"), Good: good, Sent: r.URL.Query().Get("sent") == "1"})
}

func (a *api) rate(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	if !ratings.allow(sender(r), time.Now()) {
		a.refused(w, r, &base.Error{Status: http.StatusTooManyRequests}, shown{Title: "Later"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	r.ParseForm()
	score := r.PostForm.Get("score")
	if score != "good" && score != "bad" {
		rating, err := a.e.RatingPage(r.Context(), token)
		if err != nil {
			a.refused(w, r, err, shown{Title: "How did we do?"})
			return
		}
		a.draw(w, r, http.StatusBadRequest, "rate", shown{Company: rating.Company, Title: "How did we do?", Rating: rating, Token: token, Said: "Pick Good or Bad."})
		return
	}
	if err := a.e.Rate(r.Context(), token, score == "good", r.PostForm.Get("remark")); err != nil {
		var refusal *base.Error
		if errors.As(err, &refusal) && refusal.Status == http.StatusBadRequest {
			rating, _ := a.e.RatingPage(r.Context(), token)
			a.draw(w, r, http.StatusBadRequest, "rate", shown{Title: "How did we do?", Rating: rating, Token: token, Good: score, Said: refusal.Error()})
			return
		}
		if errors.As(err, &refusal) && refusal.Status == http.StatusConflict {
			http.Redirect(w, r, "/help/rate/"+url.PathEscape(token), http.StatusSeeOther)
			return
		}
		a.refused(w, r, err, shown{Title: "How did we do?"})
		return
	}
	http.Redirect(w, r, "/help/rate/"+url.PathEscape(token)+"?sent=1", http.StatusSeeOther)
}

// when is a moment as a customer reads it, in the company's time zone: today's time, this
// year's day, else the date.
func when(zone, at string) string {
	t, err := time.Parse(time.RFC3339, at)
	loc, lerr := time.LoadLocation(zone)
	if err != nil || lerr != nil {
		return ""
	}
	t, now := t.In(loc), time.Now().In(loc)
	switch {
	case t.YearDay() == now.YearDay() && t.Year() == now.Year():
		return t.Format("3:04 PM")
	case t.Year() == now.Year():
		return t.Format("Jan 2, 3:04 PM")
	}
	return t.Format("Jan 2, 2006")
}

// day is a date as a customer reads it, never only a time: this year's without the year.
func day(zone, at string) string {
	t, err := time.Parse(time.RFC3339, at)
	loc, lerr := time.LoadLocation(zone)
	if err != nil || lerr != nil {
		return ""
	}
	if t = t.In(loc); t.Year() == time.Now().In(loc).Year() {
		return t.Format("Jan 2")
	}
	return t.Format("Jan 2, 2006")
}

func called(n string) string {
	if short := strings.TrimLeft(n, "0"); short != "" {
		return short
	}
	return n
}

// titled is an article put into a reply, its title and then its path on a line of their own;
// linked is any other link in a message.
var (
	titled = regexp.MustCompile(`(?m)^([^\n:]{1,160}): (/help/articles/[^\s<>"]+)$`)
	linked = regexp.MustCompile(`https?://[^\s<>"]*[^\s<>".,;:!?)]|(?:^|[\s(])/help/[^\s<>"]*[^\s<>".,;:!?)]`)
)

// talk is a message as a customer's page shows it: its words, with an article put in as its
// title, linked, and every other link a link.
func talk(body string) template.HTML {
	var out strings.Builder
	last := 0
	for _, m := range titled.FindAllStringSubmatchIndex(body, -1) {
		out.WriteString(links(body[last:m[0]]))
		out.WriteString(`<a href="` + template.HTMLEscapeString(body[m[4]:m[5]]) + `">` + template.HTMLEscapeString(body[m[2]:m[3]]) + `</a>`)
		last = m[1]
	}
	out.WriteString(links(body[last:]))
	return template.HTML(out.String())
}

func links(text string) string {
	var out strings.Builder
	last := 0
	for _, m := range linked.FindAllStringIndex(text, -1) {
		at := m[0] + strings.IndexAny(text[m[0]:m[1]], "h/")
		out.WriteString(template.HTMLEscapeString(text[last:at]))
		url := text[at:m[1]]
		words := url
		if strings.HasPrefix(url, "/") {
			words = "the article"
		}
		out.WriteString(`<a href="` + template.HTMLEscapeString(url) + `" rel="noopener">` + template.HTMLEscapeString(words) + `</a>`)
		last = m[1]
	}
	out.WriteString(template.HTMLEscapeString(text[last:]))
	return out.String()
}

var pages = template.Must(template.New("").Funcs(template.FuncMap{
	"when": when,
	"t":    func(lang, key, english string, pairs ...any) string { return i18n.T(key, english, pairs...).In(lang) },
	"dir": func(lang string) string {
		if i18n.RTL(lang) {
			return "rtl"
		}
		return "ltr"
	},
	"day": day,
	"initial": func(s string) string {
		for _, r := range s {
			return strings.ToUpper(string(r))
		}
		return "?"
	},
	"talk": talk,
	"rich": func(s string) template.HTML { return template.HTML(s) }, // sanitized by the engine as it was saved and again as it was read
	"path": url.PathEscape,
	"status": func(s string) string {
		return map[string]string{"new": "We're on it", "open": "We're on it", "pending": "Waiting for your reply", "on_hold": "We're on it", "solved": "Solved", "closed": "Closed"}[s]
	},
	// A case's number as people say it: "00000514" is 514.
	"number": called,
	"plural": func(n int, one, many string) string {
		if n == 1 {
			return one
		}
		return many
	},
}).Parse(layout))

const layout = `{{define "head"}}<!doctype html>
<html lang="{{.Lang}}" dir="{{dir .Lang}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}} · {{.Company}}</title>
<style>
@font-face{font-family:Figtree;font-weight:300 900;font-display:swap;src:url(/help/figtree.woff2) format("woff2")}
:root{--accent:{{.Accent}};--ground:color-mix(in oklch,var(--accent) 2.5%,#f6f7f9);--ink:#15171c;--soft:#41464f;--mute:#5d6370;--rule:rgb(21 23 28/.08);--edge:#8c929c;
--wash:color-mix(in oklch,var(--accent) 8%,#fff);--tint:color-mix(in oklch,var(--accent) 15%,#fff);--good:#16794a;--good-wash:#e6f4ec;--warn:#8a5300;--warn-wash:#fbf0d9;--bad:#c0283a;
--shadow:0 0 0 1px rgb(21 23 28/.06),0 1px 2px rgb(21 23 28/.04);--r:16px}
@supports (color:oklch(from red l c h)){:root{--fill:oklch(from var(--accent) min(l,.52) c h);--aink:oklch(from var(--accent) min(l,.5) c h)}}
*{box-sizing:border-box}html{-webkit-text-size-adjust:100%}
body{margin:0;background:var(--ground);color:var(--ink);font:450 15px/1.5 Figtree,ui-sans-serif,system-ui,-apple-system,"Segoe UI",sans-serif;min-height:100dvh}
a{color:var(--aink,var(--accent));text-decoration:none}a:hover{text-decoration:underline;text-underline-offset:.2em}
:focus-visible{outline:2px solid var(--aink,var(--accent));outline-offset:2px;border-radius:6px}
.bar{max-width:760px;margin:0 auto;padding:20px clamp(16px,4vw,32px) 0;display:flex;align-items:center;gap:12px;min-height:64px}
.brand{display:flex;align-items:center;gap:10px;color:var(--ink);font-weight:650;font-size:16px}
.brand i{width:28px;height:28px;border-radius:9px;background:var(--fill,var(--accent));color:#fff;display:grid;place-items:center;font-style:normal;font-size:14px;font-weight:700}
.bar .end{margin-inline-start:auto}
main{max-width:760px;margin:0 auto;padding:16px clamp(16px,4vw,32px) 56px;display:grid;gap:16px}
.card{background:#fff;border-radius:var(--r);box-shadow:var(--shadow);padding:20px}
@media (max-width:639.98px){.card{padding:16px}}
h1{font-size:clamp(22px,1.2rem + .6vw,28px);line-height:1.2;font-weight:650;margin:0;letter-spacing:-.01em}
h2{font-size:15px;font-weight:650;margin:0}
.meta{font-size:12px;color:var(--mute)}
.search{position:relative}
.search input{width:100%;font:inherit;font-size:16px;padding:14px 16px;padding-inline-start:46px;border:1px solid var(--edge);border-radius:999px;background:#fff;color:var(--ink);min-height:48px}
.search input:focus-visible{outline:none;border-color:var(--aink,var(--accent));box-shadow:0 0 0 3px var(--tint)}
.search svg{position:absolute;inset-inline-start:16px;top:50%;transform:translateY(-50%);color:var(--mute)}
.cats{display:grid;grid-template-columns:repeat(auto-fill,minmax(300px,1fr));gap:16px}
@media (max-width:639.98px){.cats{grid-template-columns:1fr}}
.list{list-style:none;margin:8px 0 0;padding:0}.card>.list:first-child{margin:-8px 0}
.list li a{display:flex;align-items:center;gap:10px;min-height:44px;color:var(--ink);border-top:1px solid var(--rule);padding:10px 0}
.list li:first-child a{border-top:0}
.list li a span{flex:1}.list li a:hover{text-decoration:none;color:var(--aink,var(--accent))}
.list small{display:block;color:var(--mute);font-size:12px;margin-top:2px}
.chev{color:var(--mute);flex:none}[dir=rtl] .chev{transform:scaleX(-1)}
.head{display:flex;align-items:center;justify-content:space-between;gap:12px}
.count{font-size:12px;color:var(--mute);white-space:nowrap}
.crumbs{font-size:12px;color:var(--mute);display:flex;gap:6px;flex-wrap:wrap}
.body{font-size:15px;line-height:1.65;overflow-wrap:anywhere}
.body p,.body ul,.body ol{margin:0 0 .9em}.body h2,.body h3{font-size:16px;margin:1.2em 0 .5em}
.body a{text-decoration:underline;text-underline-offset:.2em}.body code{background:var(--ground);padding:1px 5px;border-radius:6px}
.btn{display:inline-flex;align-items:center;justify-content:center;gap:8px;min-height:44px;padding:0 20px;border-radius:999px;font:inherit;font-weight:650;cursor:pointer;border:1px solid var(--rule);background:#fff;color:var(--ink);text-decoration:none}
.btn:hover{text-decoration:none;background:var(--ground)}
.btn.fill{background:var(--fill,var(--accent));border-color:transparent;color:#fff}.btn.fill:hover{filter:brightness(.94)}
.row{display:flex;gap:8px;align-items:center;flex-wrap:wrap}
.ask{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap}
.thanks{color:var(--good);font-weight:650;display:flex;align-items:center;gap:6px}
.pill{display:inline-flex;align-items:center;gap:4px;padding:2px 10px;border-radius:999px;font-size:12px;font-weight:650;background:var(--wash);color:var(--aink,var(--accent))}
.pill.pending{background:var(--warn-wash);color:var(--warn)}.pill.solved{background:var(--good-wash);color:var(--good)}.pill.closed{background:#eef0f3;color:var(--mute)}
.talk{display:grid;gap:12px}
.msg{max-width:min(560px,86%);display:grid;gap:4px}
.msg .say{padding:12px 14px;border-radius:16px;white-space:pre-wrap;overflow-wrap:anywhere;background:#fff;box-shadow:var(--shadow)}
.msg.mine{justify-self:end}.msg.mine .say{background:var(--tint);box-shadow:inset 0 0 0 1px color-mix(in oklch,var(--accent) 28%,transparent);border-end-end-radius:6px}
.msg.ours{justify-self:start}.msg.ours .say{border-end-start-radius:6px}.msg.mine .meta{text-align:end}
.wait{text-align:center;padding:8px 0}
.again summary{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap;list-style:none;cursor:pointer;color:var(--mute);font-size:13px}
.again summary::-webkit-details-marker{display:none}
.again[open] summary .btn{display:none}.again[open] summary{margin-bottom:14px}
.again summary:focus-visible{outline:none}.again summary:focus-visible .btn{outline:2px solid var(--aink,var(--accent));outline-offset:2px}
textarea,input[type=text],input[type=email],input[type=tel],input[type=url],input[type=number],input[type=date],select{width:100%;font:inherit;font-size:16px;padding:12px 14px;border:1px solid var(--edge);border-radius:12px;background:#fff;color:var(--ink)}
textarea:focus-visible,input:focus-visible,select:focus-visible{outline:none;border-color:var(--aink,var(--accent));box-shadow:0 0 0 3px var(--tint)}
textarea{min-height:110px;resize:none}
select{appearance:none;-webkit-appearance:none;padding-inline-end:42px;background:#fff url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='16' height='16' fill='none' stroke='%235d6370' stroke-width='1.6' stroke-linecap='round' stroke-linejoin='round'%3E%3Cpath d='M4 6l4 4 4-4'/%3E%3C/svg%3E") no-repeat right 14px center;cursor:pointer}
[dir=rtl] select{background-position:left 14px center}
.drop{position:relative;display:flex;align-items:center;gap:10px;min-height:56px;padding:12px 14px;border:1.5px dashed var(--edge);border-radius:12px;color:var(--mute);font-weight:550;cursor:pointer}
.drop:hover,.drop:focus-within{border-color:var(--aink,var(--accent));color:var(--aink,var(--accent))}
.drop input{position:absolute;inset:0;opacity:0;cursor:pointer}
.sendrow{justify-content:flex-end}.sendrow .meta{flex:1;min-width:12em}
form.stack{display:grid;gap:14px}
label{display:grid;gap:6px;font-weight:550;font-size:13px;color:var(--soft)}
.said{color:var(--bad);font-size:13px;margin:0}
.note{display:flex;align-items:center;gap:8px;color:var(--good);background:var(--good-wash);border-radius:12px;padding:10px 14px;font-weight:550}
.faces{display:grid;grid-template-columns:1fr 1fr;gap:12px}
.face{position:relative}.face input{position:absolute;opacity:0;inset:0}
.face span{display:grid;justify-items:center;gap:6px;padding:18px 8px;border:1px solid var(--rule);border-radius:16px;background:#fff;font-weight:650;color:var(--soft);cursor:pointer;min-height:44px}
.face input:checked+span{border-color:var(--aink,var(--accent));background:var(--wash);color:var(--aink,var(--accent))}
.face input:focus-visible+span{outline:2px solid var(--aink,var(--accent));outline-offset:2px}
.state{text-align:center;display:grid;justify-items:center;gap:10px;padding:40px 20px}
.state .mk{width:56px;height:56px;border-radius:18px;background:var(--wash);color:var(--aink,var(--accent));display:grid;place-items:center}
.state p{margin:0;color:var(--mute)}
.trap{position:absolute;left:-9999px}
.tick{display:flex;gap:10px;align-items:flex-start;font-weight:450}.tick input{width:20px;height:20px;margin:2px 0 0}
.suggest{display:none;border-radius:12px;background:var(--ground);padding:6px 14px}
.suggest.on{display:block}
.foot{display:flex;justify-content:center;gap:8px;align-items:center;color:var(--mute);font-size:13px}
@media (prefers-reduced-motion:no-preference){.note{animation:in .32s cubic-bezier(.16,1,.3,1)}@keyframes in{from{opacity:0;transform:translateY(-4px)}}}
</style></head><body>
<header class="bar">{{if .Stranger}}<span class="brand"><i aria-hidden="true">{{initial .Company}}</i>{{.Company}}</span>{{else}}<a class="brand" href="/help"><i aria-hidden="true">{{initial .Company}}</i>{{.Company}}</a>{{end}}</header><main>{{end}}

{{define "tail"}}</main></body></html>{{end}}

{{define "chev"}}<svg class="chev" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M6 3.5 10.5 8 6 12.5"/></svg>{{end}}

{{define "searchbox"}}<form class="search" action="/help/search" role="search"><svg width="18" height="18" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><circle cx="9" cy="9" r="6"/><path d="m13.5 13.5 4 4"/></svg>
<input type="search" name="q" value="{{.Search}}" placeholder="{{t .Lang "help.search" "Search help"}}" aria-label="{{t .Lang "help.search" "Search help"}}" autocomplete="off" maxlength="200"></form>{{end}}

{{define "contact"}}<div class="foot"><span>{{t .Lang "help.stuck" "Still stuck?"}}</span><a class="btn" href="/help/contact">{{t .Lang "help.contact" "Contact us"}}</a></div>{{end}}

{{define "home"}}{{template "head" .}}
<h1>{{t .Lang "help.home.title" "How can we help?"}}</h1>
{{template "searchbox" .}}
{{if .Help.Categories}}<div class="cats">{{range .Help.Categories}}<section class="card">
<div class="head"><h2>{{if .Name}}<a href="/help/categories/{{path .Name}}">{{.Name}}</a>{{else}}{{t $.Lang "help.home.more" "More"}}{{end}}</h2><span class="count">{{t $.Lang "help.home.articles" "{n, plural, one {# article} other {# articles}}" "n" (len .Articles)}}</span></div>
<ul class="list">{{range $i, $a := .Articles}}{{if lt $i 5}}<li><a href="/help/articles/{{path $a.Slug}}"><span>{{$a.Title}}</span>{{template "chev"}}</a></li>{{end}}{{end}}</ul>
</section>{{end}}</div>
{{else}}<section class="card state"><div class="mk">{{template "mark" "book"}}</div><h2>{{t .Lang "help.home.none" "No articles yet"}}</h2><p>{{t .Lang "help.home.write" "Write to us and we'll answer."}}</p><a class="btn fill" href="/help/contact">{{t .Lang "help.contact" "Contact us"}}</a></section>{{end}}
{{if .Help.Categories}}{{template "contact" .}}{{end}}
{{template "tail"}}{{end}}

{{define "category"}}{{template "head" .}}
<nav class="crumbs"><a href="/help">Help</a><span aria-hidden="true">›</span><span>{{.Category.Name}}</span></nav>
<h1>{{.Category.Name}}</h1>
<section class="card"><ul class="list">{{range .Category.Articles}}<li><a href="/help/articles/{{path .Slug}}"><span>{{.Title}}<small>{{.Snippet}}</small></span>{{template "chev"}}</a></li>{{end}}</ul></section>
{{template "contact" .}}
{{template "tail"}}{{end}}

{{define "search"}}{{template "head" .}}
<nav class="crumbs"><a href="/help">Help</a><span aria-hidden="true">›</span><span>Search</span></nav>
{{template "searchbox" .}}
{{if .Found}}<p class="meta">{{len .Found}} {{plural (len .Found) "result" "results"}} for “{{.Search}}”</p>
<section class="card"><ul class="list">{{range .Found}}<li><a href="/help/articles/{{path .Slug}}"><span>{{.Title}}<small>{{.Snippet}}</small></span>{{template "chev"}}</a></li>{{end}}</ul></section>
{{template "contact" .}}
{{else if .Search}}<section class="card state"><div class="mk">{{template "mark" "search"}}</div><h2>Nothing found for “{{.Search}}”</h2><p>Try fewer words, or write to us.</p><a class="btn fill" href="/help/contact">Contact us</a></section>
{{else}}<section class="card state"><div class="mk">{{template "mark" "search"}}</div><h2>Type what you're looking for</h2></section>{{end}}
{{template "tail"}}{{end}}

{{define "article"}}{{template "head" .}}
<nav class="crumbs"><a href="/help">Help</a>{{if .Article.Category}}<span aria-hidden="true">›</span><a href="/help/categories/{{path .Article.Category}}">{{.Article.Category}}</a>{{end}}</nav>
<article class="card"><h1>{{.Article.Title}}</h1><p class="meta">Updated {{day $.Zone .Article.Published}}</p><div class="body">{{rich .Article.Body}}</div></article>
<section class="card ask" id="helpful">{{if .Voted}}<span class="thanks">{{template "mark" "check"}}Thanks for telling us.</span><span class="row">{{if eq .Voted "no"}}<a class="btn fill" href="/help/contact">Contact us</a>{{end}}<a class="btn" href="{{if .Article.Category}}/help/categories/{{path .Article.Category}}{{else}}/help{{end}}">Back to {{if .Article.Category}}{{.Article.Category}}{{else}}Help{{end}}</a></span>
{{else}}<h2>Was this helpful?</h2><form class="row" method="post" action="/help/articles/{{path .Article.Slug}}/helpful"><button class="btn" name="helpful" value="yes">{{template "mark" "good"}}Yes</button><button class="btn" name="helpful" value="no">{{template "mark" "bad"}}No</button></form>{{end}}</section>
{{if .Near}}<section class="card"><h2>Related</h2><ul class="list">{{range .Near}}<li><a href="/help/articles/{{path .Slug}}"><span>{{.Title}}</span>{{template "chev"}}</a></li>{{end}}</ul></section>{{end}}
{{if not .Voted}}{{template "contact" .}}{{end}}
{{template "tail"}}{{end}}

{{define "request"}}{{template "head" .}}
<section class="card"><div class="head"><span class="meta">#{{number .Request.Number}}{{with .Request.Updated}} · Updated {{day $.Zone .}}{{end}}</span><span class="pill {{.Request.Status}}">{{if eq .Request.Status "solved"}}{{template "mark" "check"}}{{end}}{{status .Request.Status}}</span></div>
<h1>{{.Request.Subject}}</h1></section>
{{if .Request.Joined}}<p class="note">This request was joined with another. We'll answer there by mail.</p>{{end}}
{{if .Request.Items}}<div class="talk">{{range .Request.Items}}<div class="msg {{if .Ours}}ours{{else}}mine{{end}}"><span class="meta">{{if .Ours}}{{.Name}}{{else}}You{{end}} · {{when $.Zone .At}}</span><div class="say">{{talk .Body}}</div></div>{{end}}</div>
{{else}}<p class="meta wait">We have your request and will answer here.</p>{{end}}
{{if .Request.Rating}}<section class="card ask"><h2>How did we do?</h2><div class="row"><a class="btn" href="/help/rate/{{.Request.Rating}}?score=good">{{template "mark" "good"}}Good</a><a class="btn" href="/help/rate/{{.Request.Rating}}?score=bad">{{template "mark" "bad"}}Bad</a></div></section>{{end}}
{{if not .Request.CanReply}}<section class="card ask"><h2>This request is closed</h2><a class="btn" href="/help/contact">Write to us again</a></section>
{{else if and (eq .Request.Status "solved") (not .Writing)}}<details class="card again"><summary><span>Not solved yet?</span><span class="btn">Reply to reopen</span></summary>
<form class="stack" method="post" action="/help/requests/{{.Token}}"><textarea name="body" required maxlength="32000" placeholder="Tell us what is still wrong" aria-label="Your reply"></textarea>
<div class="row" style="justify-content:flex-end"><button class="btn fill" type="submit">Send and reopen</button></div></form></details>
{{else}}<form class="card stack" method="post" action="/help/requests/{{.Token}}" id="reply">
{{with .Said}}<p class="said" role="alert">{{.}}</p>{{end}}
<textarea name="body" required maxlength="32000" placeholder="Write a reply" aria-label="Your reply"></textarea>
<div class="row" style="justify-content:flex-end"><button class="btn fill" type="submit">Send</button></div></form>{{end}}
{{template "tail"}}{{end}}

{{define "rate"}}{{template "head" .}}
{{if .Rating.Score}}<section class="card state"><div class="mk">{{if eq (printf "%v" .Rating.Score) "5"}}{{template "mark" "good"}}{{else}}{{template "mark" "bad"}}{{end}}</div>
<h2>{{if .Sent}}Thanks for telling us{{else}}You rated this {{if eq (printf "%v" .Rating.Score) "5"}}Good{{else}}Bad{{end}}{{end}}</h2><p>#{{number .Rating.Number}} · {{.Rating.Subject}}</p><a class="btn" href="{{.Rating.Request}}">Back to your request</a></section>
{{else}}<form class="card stack" method="post" action="/help/rate/{{.Token}}"><a class="meta" href="{{.Rating.Request}}">#{{number .Rating.Number}} · {{.Rating.Subject}}</a><h1>How did we do?</h1>
{{with .Said}}<p class="said" role="alert">{{.}}</p>{{end}}
<div class="faces" role="radiogroup" aria-label="Your rating"><label class="face"><input type="radio" name="score" value="good"{{if eq .Good "good"}} checked{{end}}><span>{{template "mark" "good"}}Good</span></label>
<label class="face"><input type="radio" name="score" value="bad"{{if eq .Good "bad"}} checked{{end}}><span>{{template "mark" "bad"}}Bad</span></label></div>
<textarea name="remark" maxlength="2000" placeholder="Anything to add?" aria-label="Anything to add?"></textarea>
<div class="row" style="justify-content:flex-end"><button class="btn fill" type="submit">Send</button></div></form>{{end}}
{{template "tail"}}{{end}}

{{define "state"}}{{template "head" .}}
<section class="card state"><div class="mk">{{template "mark" .State.Mark}}</div><h2>{{.State.Title}}</h2><p>{{.State.Line}}</p><a class="btn fill" href="{{.State.Go}}">{{.State.Next}}</a></section>
{{template "tail"}}{{end}}

{{define "mark"}}<svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">{{if eq . "good"}}<circle cx="12" cy="12" r="9"/><path d="M8.5 14a4 4 0 0 0 7 0"/><path d="M9 9.5h.01M15 9.5h.01"/>{{else if eq . "bad"}}<circle cx="12" cy="12" r="9"/><path d="M8.5 16a4 4 0 0 1 7 0"/><path d="M9 9.5h.01M15 9.5h.01"/>{{else if eq . "check"}}<path d="m5 12.5 4.5 4.5L19 7.5"/>{{else if eq . "clock"}}<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>{{else if eq . "search"}}<circle cx="11" cy="11" r="6.5"/><path d="m16 16 4 4"/>{{else if eq . "book"}}<path d="M5 4.5h9a3 3 0 0 1 3 3V20H8a3 3 0 0 1-3-3z"/><path d="M5 17a3 3 0 0 1 3-3h9"/>{{else if eq . "pause"}}<path d="M9 6v12M15 6v12"/>{{else if eq . "blocks"}}<circle cx="12" cy="12" r="9"/><path d="m5.7 5.7 12.6 12.6"/>{{else if eq . "cancel"}}<circle cx="12" cy="12" r="9"/><path d="m9 9 6 6M15 9l-6 6"/>{{else if eq . "sent"}}<path d="M4 12 20 4l-4 16-4-7z"/><path d="m12 13 8-9"/>{{else if eq . "refresh"}}<path d="M20 11a8 8 0 1 0-2.3 5.7"/><path d="M20 5v6h-6"/>{{else if eq . "phone"}}<path d="M6.5 4h3l1.5 4-2 1.5a11 11 0 0 0 5.5 5.5l1.5-2 4 1.5v3a2 2 0 0 1-2 2A16 16 0 0 1 4.5 6a2 2 0 0 1 2-2"/>{{else if eq . "mail"}}<rect x="3.5" y="5.5" width="17" height="13" rx="2"/><path d="m4 7 8 6 8-6"/>{{else if eq . "done"}}<circle cx="12" cy="12" r="9"/><path d="m8 12.5 3 3 5-6"/>{{else if eq . "place"}}<path d="M12 21s-6.5-6.2-6.5-11a6.5 6.5 0 0 1 13 0c0 4.8-6.5 11-6.5 11z"/><circle cx="12" cy="10" r="2.3"/>{{else if eq . "attach"}}<path d="m19 11.5-6.6 6.6a4.2 4.2 0 0 1-6-6l7.1-7a2.8 2.8 0 0 1 4 4l-7 7a1.4 1.4 0 0 1-2-2l6.4-6.4"/>{{else}}<circle cx="12" cy="12" r="9"/><path d="M9.5 9.5a2.5 2.5 0 1 1 3.5 2.3c-.7.3-1 .9-1 1.6v.6"/><path d="M12 17h.01"/>{{end}}</svg>{{end}}

{{define "form"}}{{template "head" .}}
{{if .Form.Thanks}}<section class="card state"><div class="mk">{{template "mark" "sent"}}</div><h2>{{.Form.Thanks}}</h2>
{{with .Form.Receipt}}<p>Your request is <b>#{{number .Number}}</b>. {{if .MailTo}}Our answer comes by mail to {{.MailTo}}, and to its page.{{else}}We'll answer on its page: keep the link to come back to it.{{end}}</p>
<div class="row" style="justify-content:center"><a class="btn fill" href="{{.Request}}" id="mine">Open your request</a>{{if not .MailTo}}<button class="btn" type="button" id="keep">Copy the link</button>{{end}}</div>
{{else}}<a class="btn fill" href="/help">Go to Help</a>{{end}}</section>
{{with .Form.Receipt}}{{if not .MailTo}}<script nonce="{{$.Nonce}}">document.getElementById('keep').addEventListener('click',async e=>{await navigator.clipboard.writeText(document.getElementById('mine').href);e.target.textContent='Copied'})</script>{{end}}{{end}}
{{else}}<form class="card stack" method="post" action="/forms/{{path .Form.Slug}}"{{if .Form.Case}} enctype="multipart/form-data"{{end}}><h1>{{.Form.Name}}</h1>
{{range .Form.Said}}<p class="said" role="alert">{{.}}</p>{{end}}
{{range .Form.Fields}}<label>{{.Label}}{{if .Required}} *{{end}}
{{if eq .Type "long_text"}}<textarea name="{{.Name}}" rows="5"{{if .Required}} required{{end}}>{{.Value}}</textarea>
{{else if .Values}}<select name="{{.Name}}"{{if .Required}} required{{end}}><option value="">Choose one</option>{{$v := .Value}}{{range .Values}}<option{{if eq . $v}} selected{{end}}>{{.}}</option>{{end}}</select>
{{else if eq .Type "checkbox"}}<input type="checkbox" name="{{.Name}}" value="true">
{{else}}<input name="{{.Name}}" id="f-{{.Name}}" type="{{.Input}}" value="{{.Value}}"{{if .Required}} required{{end}} autocomplete="{{if eq .Input "email"}}email{{else}}off{{end}}">{{end}}</label>
{{if and $.Form.Case (eq .Name "subject")}}<div class="suggest" id="suggest" aria-live="polite"><span class="meta">These may answer it</span><ul class="list" id="hits"></ul><template id="chev">{{template "chev"}}</template></div>{{end}}
{{end}}<label class="trap" aria-hidden="true">Leave this empty <input name="homepage" tabindex="-1" autocomplete="off"></label>
{{if .Form.Case}}<label class="drop">{{template "mark" "attach"}}<span id="picked">A photo or a file, if it helps</span><input type="file" name="file" id="file"></label>{{end}}
{{if .Form.Consent}}<label class="tick"><input type="checkbox" name="consent" value="true"> {{.Form.Consent}}</label>{{end}}
<div class="row sendrow">{{if .Form.Case}}<span class="meta">{{if .Form.ByMail}}We'll answer by mail and on your request's page.{{else}}We'll answer on your request's page.{{end}}</span>{{end}}<button class="btn fill" type="submit">Send</button></div></form>
{{if .Form.Case}}<script nonce="{{.Nonce}}">(()=>{const file=document.getElementById('file'),picked=document.getElementById('picked');file.addEventListener('change',()=>{if(file.files[0])picked.textContent=file.files[0].name})})()</script>
<script nonce="{{.Nonce}}">(()=>{const s=document.getElementById('f-subject'),box=document.getElementById('suggest'),hits=document.getElementById('hits'),chev=document.getElementById('chev');if(!s)return;let t,n=0;
s.addEventListener('input',()=>{clearTimeout(t);t=setTimeout(async()=>{const q=s.value.trim(),k=++n;if(q.length<3){box.classList.remove('on');return}
const r=await fetch('/help/suggest?q='+encodeURIComponent(q));if(!r.ok||k!==n)return;const found=await r.json();hits.replaceChildren(...found.map(f=>{const li=document.createElement('li'),a=document.createElement('a'),sp=document.createElement('span'),sm=document.createElement('small');
a.href=f.url;a.target='_blank';a.rel='noopener';sp.textContent=f.title;sm.textContent=f.snippet;sp.append(sm);a.append(sp,chev.content.cloneNode(true));li.append(a);return li}));box.classList.toggle('on',found.length>0)},250)})})()</script>{{end}}{{end}}
{{template "tail"}}{{end}}`
