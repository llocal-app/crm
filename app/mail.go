package app

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/llocal-app/crm/base/app"
	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/engine"
)

// Mail and calendar: Connections (the company's own Google or Microsoft app, each person's
// mailbox and calendar, shared support mailboxes), the composer, templates, sequences, booking
// pages and what a person does with kept mail. Every read is the engine's, as the person
// asking; what changes reaches open pages through live as "connection", "sequence" and
// "activity" events.
//
//	GET    /api/connections                        what Connections shows: sealing (CRM_SEAL_KEY set), systems (the company's apps a person can connect to), apps and settings (an Admin's), connections with their mailboxes and failed slices, contact_offers
//	GET    /api/setup/connections                  the same, for Setup
//	PUT    /api/setup/connections/{kind}           the company's app at google ({client_file}) or microsoft ({tenant, client_id}; the first save makes the certificate to upload), for an Admin
//	PUT    /api/setup/mail                         {notice_mailbox_id, mail_days, personal_mail, sequence_daily_limit}, for an Admin
//	POST   /api/connections/{kind}/start           {mailbox: personal | support | test, team_id}: the address to send the browser to; support and test are an Admin's
//	GET    /api/connect/return?state=&code=&error= the provider's return: finishes the sign-in the same person started, then back to /connections
//	POST   /api/connections/practice               a practice mailbox and calendar at the person's own address: what is written through it goes to nobody; for an Admin
//	POST   /api/connections/ask                    {about: "" | chat}: tell every Admin, once a day at most, that the person asks for mail (or Slack, Teams or Zoom) to be set up: {asked_at}
//	POST   /api/practice/mail                      {to, from, name, subject, text, reply_to}: a message made to arrive in a practice mailbox; for an Admin
//	DELETE /api/connections/{id}                   disconnect: the token forgotten (revoked at Google), what it brought in kept; the person's own, or an Admin
//	POST   /api/connections/failures/{id}/retry    a failed slice of a sync read again now
//	GET    /api/mail/offers                        senders nobody knows at known accounts' domains, offered as contacts
//	POST   /api/mail/offers/{id}                   {take}: make the contact, or wave the offer away
//	POST   /api/mail/draft                         {record_id, person_id, to, cc, bcc, subject, body, template_id, quote_id}: the message filled in (merge fields, signature, from), writing nothing; unfilled names the merge fields the record has nothing for; with quote_id and no words, the quote's own, its link's place marked {{Quote.Link}}
//	POST   /api/mail/send                          the same with file_ids, reply_to, send_at and key (sent twice with one key, it goes once): logged at once, sent from the person's own mailbox; with quote_id, the quote is shared as it goes and its link put in its place
//	DELETE /api/mail/{item}                        take back a message of one's own that hasn't gone yet: what it was, {record_id, to, cc, bcc, subject, body, file_ids, reply_to}, to write again
//	POST   /api/mail/{item}/private                {private}: a thread from one's own mailbox read by them alone, or not
//	POST   /api/mail/{item}/save                   {record_id}: the whole message, as an .eml file, on a record
//	POST   /api/mail/ignore                        {address, stop}: an address's mail kept out of the CRM, or let in again
//	GET    /api/templates                          the templates the person may use: their own and those in shared folders
//	POST   /api/templates, PATCH /api/templates/{id}   {name, folder, object, subject, body}: a folder shares it
//	DELETE /api/templates/{id}                     a template no sequence or flow sends
//	GET    /api/sequences?people=                  every sequence with its steps, each step's report (sent, replied, booked), who is in and why people stopped; of the leads and contacts named, who is in each now
//	POST   /api/sequences, PATCH /api/sequences/{id}   {name, send_days, from_minute, to_minute, is_active, steps: [{kind, wait_days, email_template_id, is_reply, task_subject}]}
//	POST   /api/sequences/{id}/enrol               {people: [ids]}: up to 250 leads and contacts, from the person's own mailbox; who was skipped and why
//	GET    /api/sequences/{id}/people              who is and was in a sequence: steps done, when the next is due, why they stopped
//	DELETE /api/enrolments/{id}                    take a person out of a sequence by hand
//	GET    /api/records/{object}/{id}/enrolments   the sequences a lead or contact is or was in
//	GET    /api/calendar/free?days=&minutes=&with= when the person is free (and the colleagues named in with), from their connected calendars and their events here
//	GET    /api/booking-pages                      the person's booking pages and their teams' (every one, for an Admin)
//	POST   /api/booking-pages, PATCH /api/booking-pages/{id}   {slug, name, team_id, minutes, week (its own hours; null: the company's), gap_minutes, notice_minutes, days_ahead, questions, meeting, is_active}: the whole page
//	DELETE /api/booking-pages/{id}                 a booking page removed; meetings booked through it stay
//	GET    /api/events/{id}/booking                the booking page behind an event, whether the person may move or cancel it, whether the booker's mail reaches them, and their own page; null when nobody booked it
//	POST   /api/events/{id}/booking/move           {start}: a booked meeting moved by its host to any time still to come; the booker is mailed
//	POST   /api/events/{id}/booking/cancel         a booked meeting cancelled by its host; the booker is mailed
//
// The open paths, for strangers (book.go): /book/<slug>, /book/manage/<token>, /unsubscribe/<token>.
func (a *api) mailRoutes() {
	a.bookRoutes()
	a.captureRoutes()
	a.mailTools()
	connections := a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.ConnectionsOf(r.Context(), v) })
	a.Get("/api/connections", connections)
	a.Get("/api/setup/connections", connections)
	a.Put("/api/setup/connections/{kind}", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in engine.AppSpec
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		if err := a.e.SaveApp(r.Context(), v, r.PathValue("kind"), in); err != nil {
			return nil, err
		}
		return a.e.ConnectionsOf(r.Context(), v)
	}))
	a.Put("/api/setup/mail", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in engine.MailSettings
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		return nil, a.e.SetMailSettings(r.Context(), v, in)
	}))
	a.Post("/api/connections/{kind}/start", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in struct {
			Mailbox string `json:"mailbox"`
			Team    *int64 `json:"team_id"`
		}
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		address, err := a.e.Connect(r.Context(), v, r.PathValue("kind"), in.Mailbox, in.Team)
		return map[string]string{"url": address}, err
	}))
	a.Get("/api/connect/return", func(w http.ResponseWriter, r *http.Request) {
		v, err := a.Viewer(r)
		if err == nil && v == nil {
			err = &base.Error{Status: http.StatusUnauthorized, Text: "Sign in to connect a mailbox."}
		}
		var id int64
		if err == nil {
			q := r.URL.Query()
			id, err = a.e.Connected(r.Context(), v, q.Get("state"), q.Get("code"), q.Get("error"))
		}
		// Back only to the CRM's own page, whatever the request names.
		to := "/connections?connected=" + strconv.FormatInt(id, 10)
		if refusal, ok := err.(*base.Error); ok {
			to = "/connections?refused=" + url.QueryEscape(refusal.Error())
		} else if err != nil {
			app.Failed(w, r, err, v != nil && v.Admin)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		http.Redirect(w, r, to, http.StatusSeeOther)
	})
	a.Post("/api/connections/practice", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		made, err := a.e.Practice(r.Context(), v)
		return map[string]int64{"id": made}, err
	}))
	a.Post("/api/connections/ask", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in struct {
			About string `json:"about"`
		}
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		at, err := a.e.AskForMail(r.Context(), v, in.About)
		return map[string]string{"asked_at": at}, err
	}))
	a.Post("/api/practice/mail", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in engine.PracticeMail
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		return nil, a.e.Arrive(r.Context(), v, in)
	}))
	a.Delete("/api/connections/{id}", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		return nil, a.e.Disconnect(r.Context(), v, app.ID(r))
	}))
	a.Post("/api/connections/failures/{id}/retry", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		return nil, a.e.RetrySlice(r.Context(), v, app.ID(r))
	}))
	a.Get("/api/mail/offers", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.ContactOffers(r.Context(), v) }))
	a.Post("/api/mail/offers/{id}", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in struct {
			Take bool `json:"take"`
		}
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		contact, err := a.e.AnswerOffer(r.Context(), v, app.ID(r), in.Take)
		return map[string]int64{"contact_id": contact}, err
	}))
	a.Post("/api/mail/draft", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in engine.Draft
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		if in.Quote != 0 && in.Subject == "" && in.Body == "" && in.Template == nil {
			var err error
			if in.Subject, in.Body, err = a.quoteWords(r.Context(), v, in.Quote); err != nil {
				return nil, err
			}
		}
		return a.e.Draft(r.Context(), v, in)
	}))
	a.Post("/api/mail/send", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in engine.Draft
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		if in.Quote != 0 {
			in.Share = a.shared(r.Context(), in.Quote)
		}
		return a.e.SendEmail(r.Context(), v, in)
	}))
	item := func(r *http.Request) int64 {
		n, _ := strconv.ParseInt(r.PathValue("item"), 10, 64)
		return n
	}
	a.Delete("/api/mail/{item}", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		return a.e.CancelSend(r.Context(), v, item(r))
	}))
	a.Post("/api/mail/{item}/private", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in struct {
			Private bool `json:"private"`
		}
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		return nil, a.e.MarkPrivate(r.Context(), v, item(r), in.Private)
	}))
	a.Post("/api/mail/{item}/save", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in struct {
			Record int64 `json:"record_id"`
		}
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		return a.e.SaveToRecord(r.Context(), v, item(r), in.Record)
	}))
	a.Post("/api/mail/ignore", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in struct {
			Address string `json:"address"`
			Stop    bool   `json:"stop"`
		}
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		return nil, a.e.StopLogging(r.Context(), v, in.Address, in.Stop)
	}))
	a.Get("/api/templates", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.EmailTemplates(r.Context(), v) }))
	saveTemplate := a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in engine.EmailTemplate
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		in.ID = app.ID(r)
		made, err := a.e.SaveTemplate(r.Context(), v, in)
		return map[string]int64{"id": made}, err
	})
	a.Post("/api/templates", saveTemplate)
	a.Patch("/api/templates/{id}", saveTemplate)
	a.Delete("/api/templates/{id}", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		return nil, a.e.RemoveTemplate(r.Context(), v, app.ID(r))
	}))
	a.Get("/api/sequences", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var people []int64
		for _, n := range strings.Split(r.URL.Query().Get("people"), ",") {
			if id, err := strconv.ParseInt(n, 10, 64); err == nil {
				people = append(people, id)
			}
		}
		return a.e.Sequences(r.Context(), v, people...)
	}))
	saveSequence := a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		sends, err := a.e.Sends(r.Context())
		if err != nil {
			return nil, err
		}
		in := engine.Sequence{Active: true, SendDays: sends.Days, FromMinute: sends.From, ToMinute: sends.To}
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		in.ID = app.ID(r)
		made, err := a.e.SaveSequence(r.Context(), v, in)
		return map[string]int64{"id": made}, err
	})
	a.Post("/api/sequences", saveSequence)
	a.Patch("/api/sequences/{id}", saveSequence)
	a.Post("/api/sequences/{id}/enrol", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in struct {
			People []int64 `json:"people"`
		}
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		return a.e.Enrol(r.Context(), v, app.ID(r), in.People)
	}))
	a.Get("/api/sequences/{id}/people", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		return a.e.SequencePeople(r.Context(), v, app.ID(r))
	}))
	a.Delete("/api/enrolments/{id}", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		return nil, a.e.StopEnrolment(r.Context(), v, app.ID(r))
	}))
	a.Get("/api/records/{object}/{id}/enrolments", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.Enrolments(r.Context(), v, app.ID(r)) }))
	a.Get("/api/calendar/free", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		days, _ := strconv.Atoi(r.URL.Query().Get("days"))
		minutes, _ := strconv.Atoi(r.URL.Query().Get("minutes"))
		var with []int64
		for _, n := range strings.Split(r.URL.Query().Get("with"), ",") {
			if id, err := strconv.ParseInt(n, 10, 64); err == nil {
				with = append(with, id)
			}
		}
		return a.e.FreeTimes(r.Context(), v, days, minutes, with)
	}))
	a.Get("/api/booking-pages", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.BookingPages(r.Context(), v) }))
	savePage := a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		in := engine.BookingPage{Minutes: []int{30}, Notice: 240, DaysAhead: 30, Meeting: "none", Active: true, Questions: []engine.Question{}}
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		in.ID = app.ID(r)
		made, err := a.e.SaveBookingPage(r.Context(), v, in)
		return map[string]int64{"id": made}, err
	})
	a.Post("/api/booking-pages", savePage)
	a.Patch("/api/booking-pages/{id}", savePage)
	a.Delete("/api/booking-pages/{id}", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		return nil, a.e.RemoveBookingPage(r.Context(), v, app.ID(r))
	}))
	a.Get("/api/events/{id}/booking", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.BookingOf(r.Context(), v, app.ID(r)) }))
	a.Post("/api/events/{id}/booking/move", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in struct {
			Start string `json:"start"`
		}
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		return nil, a.e.MoveBookingAs(r.Context(), v, app.ID(r), in.Start)
	}))
	a.Post("/api/events/{id}/booking/cancel", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		return nil, a.e.CancelBookingAs(r.Context(), v, app.ID(r))
	}))
}
