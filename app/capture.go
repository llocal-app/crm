package app

import (
	"net/http"
	"strconv"

	"github.com/llocal-app/crm/base/app"
	base "github.com/llocal-app/crm/base/engine"

	"llocal.app/kit"

	"github.com/llocal-app/crm/engine"
)

// Activity capture (engine/capture.go): the company's rules in Setup, a person's own, their
// From outside list of what was captured on no record, and taking out what is not sales. A
// change reaches open pages through live as "unfiled", to the person whose list it is. Every
// answer that changes something says where a person sees it (url).
//
//	GET    /api/setup/capture                      the company's rules: domains, never, roles, offered_roles, accounts_off; an Admin's
//	PUT    /api/setup/capture                      {domains, never, roles}: each list whole; an Admin's, in the audit trail
//	POST   /api/setup/capture/sweep                take out, for good, what the rules now leave out; an Admin's, in the audit trail
//	GET    /api/capture/mine                       the person's own: their other addresses, what they never capture, and the company's never list
//	PUT    /api/capture/mine                       {addresses, never}: each list whole
//	PUT    /api/capture/mailboxes/{id}             {only}: of mail with people the CRM doesn't know, a mailbox of one's own keeps what is to or from these addresses and *@domains alone; null: all of it
//	GET    /api/unfiled                            the person's From outside list: items (held a fortnight, or kept to file) and asks (Zoom meetings with guests known by name)
//	POST   /api/unfiled/{kind}/{id}                {act: file | lead | not_sales, record_id, never: address | domain, reason}: filed, a lead made, or deleted for good; in the audit trail
//	POST   /api/unfiled/zoom/{id}                  {keep}: a Zoom meeting its host was asked about kept, with its transcript, to file; or forgotten
//	POST   /api/mail/{item}/not-sales              {never: address | domain}: a captured thread or meeting deleted for good, never brought back
//	POST   /api/meetings/{item}/guests/{endpoint}  {yes}: a Zoom guest guessed by name confirmed as the contact, or not
func (a *api) captureRoutes() {
	a.captureTools()
	a.Get("/api/setup/capture", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.Rules(r.Context(), v) }))
	a.Put("/api/setup/capture", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in engine.CaptureRules
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		return a.e.SetRules(r.Context(), v, in)
	}))
	a.Post("/api/setup/capture/sweep", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.LeaveOut(r.Context(), v) }))
	a.Get("/api/capture/mine", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.MyRules(r.Context(), v) }))
	a.Put("/api/capture/mine", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in engine.MyCapture
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		return a.e.SetMyRules(r.Context(), v, in)
	}))
	a.Put("/api/capture/mailboxes/{id}", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in struct {
			Only []string `json:"only"`
		}
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		return nil, a.e.KeepStrangers(r.Context(), v, app.ID(r), in.Only)
	}))
	a.Get("/api/unfiled", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.Unfiled(r.Context(), v) }))
	a.Post("/api/unfiled/{kind}/{id}", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in engine.Decision
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		in.Kind, in.ID = r.PathValue("kind"), app.ID(r)
		return a.e.DecideUnfiled(r.Context(), v, in)
	}))
	a.Post("/api/unfiled/zoom/{id}", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in struct {
			Keep bool `json:"keep"`
		}
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		return a.e.AnswerZoom(r.Context(), v, app.ID(r), in.Keep)
	}))
	a.Post("/api/mail/{item}/not-sales", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in struct {
			Never string `json:"never"`
		}
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		item, _ := strconv.ParseInt(r.PathValue("item"), 10, 64)
		return a.e.NotSales(r.Context(), v, item, in.Never)
	}))
	a.Post("/api/meetings/{item}/guests/{endpoint}", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in struct {
			Yes bool `json:"yes"`
		}
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		item, _ := strconv.ParseInt(r.PathValue("item"), 10, 64)
		endpoint, _ := strconv.ParseInt(r.PathValue("endpoint"), 10, 64)
		return a.e.ConfirmGuest(r.Context(), v, item, endpoint, in.Yes)
	}))
}

// captureTools are capture's tools for a person's AI agent: the company's own agent reviews
// the person's From outside list on their asking, as them, and each decision is in the audit
// trail. The CRM holds no model: the judging is the agent's.
func (a *api) captureTools() {
	a.Tool("GET /api/unfiled", kit.Tool{Name: "review_list", Title: "List mail from outside, not filed",
		Description: "The person's From outside list: mail and meetings captured with people who aren't in the CRM, on no record. Each item: kind (thread or event), id, who it is with " +
			"(address, name), subject, said (its newest words, the first 300 characters), when, and held_until: a stranger who wrote first is held until then and then deleted for good; " +
			"without it, the person wrote to them or met them and it stays until filed. asks are Zoom meetings whose guests Zoom knows only by name: answer them with answer_zoom_meeting. " +
			"url is the list's page: give it to the person after a review."})
	a.Tool("POST /api/unfiled/{kind}/{id}", kit.Tool{Name: "review_decide", Title: "File, make a lead of, or remove mail from outside",
		Description: "Decides one item of the person's From outside list, as the person, kept in the audit trail with the reason: file puts it on a record they may read (record_id); " +
			"lead makes a lead of who it is with and puts it on them; not_sales deletes it for good and no sync brings it back, with never address or domain to stop capturing them too. " +
			"Only after the person asked for a review. Answers url: the record it was filed to, the lead, or the list.",
		Input: app.Args("kind string: thread or event, from review_list", "id integer: from review_list", "act string: file, lead or not_sales",
			"record_id? integer: file: the record it goes on", "never? string: not_sales: address or domain", "reason string: why, in a sentence, kept in the audit trail")})
	a.Tool("POST /api/unfiled/zoom/{id}", kit.Tool{Name: "answer_zoom_meeting", Title: "Keep or forget a Zoom meeting",
		Description: "A finished Zoom meeting whose guests Zoom knows only by name, with no invite to say who they were, is kept only when its host says so: keep true reads its transcript " +
			"and puts it on their From outside list to file; false forgets it for good. Ask the person first. Answers url, the list.",
		Input: app.Args("id integer: from asks in review_list", "keep boolean")})
	a.Tool("POST /api/mail/{item}/not-sales", kit.Tool{Name: "not_sales", Title: "Remove captured mail that isn't sales",
		Description: "Deletes for good a thread of mail or a Zoom meeting that was captured by itself, wherever it is filed, and no sync brings it back; with never, its sender's address " +
			"or domain is never captured again for the person. What was written in the CRM stays. Ask the person first. Answers url: the record it was on.",
		Input: app.Args("item integer: a message or meeting, from a record's timeline", "never? string: address or domain")})
	a.Tool("POST /api/meetings/{item}/guests/{endpoint}", kit.Tool{Name: "confirm_guest", Title: "Confirm who a Zoom guest was",
		Description: "A Zoom guest known only by name may be guessed to be a contact at the meeting's account; the timeline shows it with a question mark. yes puts the meeting on that contact; " +
			"no leaves the guest a name. Answers url, the contact.",
		Input: app.Args("item integer: the meeting, from a timeline", "endpoint integer: the guest, endpoint_id in the meeting's attended", "yes boolean")})
	a.Tool("GET /api/capture/mine", kit.Tool{Name: "my_capture_rules", Title: "See what is never captured for me",
		Description: "The person's own capture rules: their other addresses (mail with only them and colleagues is internal) and the addresses and domains they never capture; the company's never list beside them."})
	a.Tool("PUT /api/capture/mine", kit.Tool{Name: "set_my_capture_rules", Title: "Change what is never captured for me",
		Description: "Sets the person's own capture rules, each list whole: read my_capture_rules first and send it back changed. Not retroactive. Answers the rules and url, their mailbox's page.",
		Input:       app.Args("addresses strings: their own other addresses", "never strings: addresses, or *@domain")})
	a.Tool("PUT /api/capture/mailboxes/{id}", kit.Tool{Name: "keep_strangers_mail", Title: "Choose which strangers' mail is kept",
		Description: "Sets which mail with people the CRM doesn't know a mailbox of the person's own keeps: what is to or from the addresses and *@domains in only, or with none given all of it. " +
			"Mail with people in the CRM is kept either way. What that leaves out goes from their From outside list at once; it stays in the mailbox. Ask the person first.",
		Input: app.Args("id integer: the mailbox, from connection_status", "only? strings: their business's addresses, or *@domain")})
	a.Tool("GET /api/setup/capture", kit.Tool{Name: "capture_rules", Title: "See the company's capture rules",
		Description: "For an Admin: the company's activity capture rules: its own domains (mail only among them is internal), the addresses and domains never captured, " +
			"and the role addresses that aren't sales (jobs@, careers@ ..), with how many accounts are switched off for capture (a vendor is, by default). url is Setup's page."})
	a.Tool("PUT /api/setup/capture", kit.Tool{Name: "set_capture_rules", Title: "Change the company's capture rules",
		Description: "For an Admin: sets the company's capture rules, each list whole: read capture_rules first and send it back changed. Not retroactive: remove_left_out takes out what " +
			"they now leave out. Kept in the audit trail. Answers the rules and url.",
		Input: app.Args("domains strings: the company's own domains", "never strings: addresses, or *@domain", "roles strings: the part before the @ of role addresses that aren't sales, like jobs")})
	a.Tool("POST /api/setup/capture/sweep", kit.Tool{Name: "remove_left_out", Title: "Remove what the capture rules leave out",
		Description: "For an Admin: deletes for good, in the background, every message and meeting captured by itself that the rules now leave out: internal, never captured, or noise. " +
			"What a person filed by hand stays. Kept in the audit trail. Ask first. Answers url."})
}
