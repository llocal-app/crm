package app

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/llocal-app/crm/base/app"
	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/engine"
)

// Service: what a case, a saved reply, an article and a support mailbox do that no other
// record does. These are the reply box's, the queue's, knowledge's and Setup's endpoints;
// the case itself is read and changed through /api/records/case like any record. Every read
// here is the engine's, as the person asking.
//
//	GET    /api/cases/views?team=                  the queue's views with their counts: mine, unassigned, skills, open, breaching, solved; with team, of that team's cases
//	GET    /api/cases?view=&team=&fields=&after=&limit=  a page of a view's cases, soonest to run out first, then the rest by when they changed
//	GET    /api/cases/next?view=&team=&after=&seen=  the case after one in a view (passing over those in seen), the one before, its place and the view's count: Next, "3 of 12"
//	GET    /api/cases/{id}/conversation?before=    a case's conversation, oldest first, a page at a time: replies, the customer's messages, notes
//	POST   /api/cases/{id}/submit                  a reply or a note, a status, fields and a saved reply's steps, in one act
//	POST   /api/cases/{id}/reply, /note, /solve    the same, as a reply, as a note, or as Solved (with a reply when body is given)
//	GET    /api/cases/{id}/clocks?priority=        the case's promises: due, stopped, left, met, breached; with priority, those it would run under it, written nowhere
//	PUT    /api/cases/{id}/hours                   {business_hours_id}: the hours the case counts in; none for its team's; answers its promises
//	POST   /api/cases/{id}/merge                   {into}: fold this case into another; both conversations are kept
//	POST   /api/cases/{id}/split                   {item_ids, values}: some of the customer's messages made a new case of their own; answers its id and number
//	POST   /api/cases/{id}/split/undo              the case a split made taken back, while nothing but what it brought is on it; answers the case it came from
//	GET    /api/cases/{id}/ratings                 what the customer answered to "How did we do?", with their words
//	GET    /api/cases/{id}/customer-links          the customer's page and rating, and the address a reply is mailed from, for someone who may change the case
//	GET    /api/cases/{id}/presence                who else has the case open, and who is writing a reply or a note
//	POST   /api/cases/{id}/presence                {typing: "", "reply" or "note"}: I am here; sent again every 20 seconds
//	DELETE /api/cases/{id}/presence                I have left
//	GET    /api/cases/{id}/macros/{macro}          what a saved reply would insert and set on this case, writing nothing
//	GET    /api/macros                             the saved replies the person may use
//	POST   /api/macros, PATCH /api/macros/{id}     a saved reply: name, whose (mine, team, everyone), team_id, actions
//	DELETE /api/macros/{id}                        a saved reply switched off
//	GET    /api/articles/search?q=                 published articles to insert into a reply
//	GET    /api/articles/{id}/insert               an article's published words as plain text, and its help center address
//	GET    /api/articles/{id}/versions             an article's published versions
//	POST   /api/articles/{id}/publish              the draft becomes a new published version
//	POST   /api/articles/{id}/unpublish            readers no longer see it
//	GET    /api/suspended                          mail held back: blocked, automatic, loop, too_many, unreadable
//	POST   /api/suspended/{id}/release             held mail becomes the case or reply it would have been
//	DELETE /api/suspended/{id}?block=true          held mail deleted, its sender held from now on with block
//	GET    /api/setup/sla, POST, PATCH /{id}, DELETE /{id}       promises, for an Admin
//	GET    /api/setup/holidays, POST, PATCH /{id}, DELETE /{id}  holidays, each with the business hours that keep it, for an Admin
//	GET    /api/setup/hours, POST, PATCH /{id}, DELETE /{id}     business hours: a name, a time zone and a week, with what uses them, for an Admin
//	POST   /api/setup/hours/{id}/default                         those hours become the default
//	PUT    /api/setup/teams/{id}/hours                           {business_hours_id}: the hours a team's cases count in; none for the default
//	GET    /api/setup/mailboxes, POST, PATCH /{id}               support mailboxes, for an Admin
func (a *api) service() {
	a.Get("/api/cases/views", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		return a.e.CaseViews(r.Context(), v, queueTeam(r))
	}))
	a.Get("/api/cases", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		in := r.URL.Query()
		limit, _ := strconv.Atoi(in.Get("limit"))
		return a.e.CaseQueue(r.Context(), v, in.Get("view"), queueTeam(r), app.List(in.Get("fields")), in.Get("after"), limit)
	}))
	a.Get("/api/cases/next", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
		var seen []int64
		for _, s := range app.List(r.URL.Query().Get("seen")) {
			if n, err := strconv.ParseInt(s, 10, 64); err == nil {
				seen = append(seen, n)
			}
		}
		return a.e.NextCase(r.Context(), v, r.URL.Query().Get("view"), queueTeam(r), after, seen)
	}))
	a.Get("/api/cases/{id}/conversation", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		return a.e.CaseConversation(r.Context(), v, app.ID(r), before, limit)
	}))
	a.Post("/api/cases/{id}/submit", a.As(a.submitCase(nil)))
	a.Post("/api/cases/{id}/reply", a.As(a.submitCase(func(s *engine.Submission) { s.Kind = "reply" })))
	a.Post("/api/cases/{id}/note", a.As(a.submitCase(func(s *engine.Submission) { s.Kind, s.Status = "note", "" })))
	a.Post("/api/cases/{id}/solve", a.As(a.submitCase(func(s *engine.Submission) {
		if s.Kind = ""; s.Body != "" {
			s.Kind = "reply"
		}
		s.Status = "solved"
	})))
	a.Post("/api/cases/{id}/replies/{item}/resend", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		item, _ := strconv.ParseInt(r.PathValue("item"), 10, 64)
		return nil, a.e.Resend(r.Context(), v, app.ID(r), item)
	}))
	a.Get("/api/cases/{id}/clocks", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		if r.URL.Query().Has("priority") {
			return a.e.ClocksAt(r.Context(), v, app.ID(r), map[string]any{"priority": r.URL.Query().Get("priority")})
		}
		return a.e.Clocks(r.Context(), v, app.ID(r))
	}))
	a.Post("/api/cases/{id}/merge", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in struct {
			Into int64 `json:"into"`
		}
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		if err := a.e.MergeCase(r.Context(), v, app.ID(r), in.Into); err != nil {
			return nil, err
		}
		return a.e.Get(r.Context(), v, "case", in.Into, nil)
	}))
	a.Post("/api/cases/{id}/split", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in engine.Split
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		return a.e.SplitCase(r.Context(), v, app.ID(r), in)
	}))
	a.Post("/api/cases/{id}/split/undo", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		from, err := a.e.UndoSplit(r.Context(), v, app.ID(r))
		if err != nil {
			return nil, err
		}
		return a.e.Get(r.Context(), v, "case", from, nil)
	}))
	a.Get("/api/cases/{id}/ratings", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.Ratings(r.Context(), v, app.ID(r)) }))
	a.Get("/api/cases/{id}/customer-links", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		return a.e.CustomerLinks(r.Context(), v, app.ID(r))
	}))
	a.Get("/api/cases/{id}/presence", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		if _, err := a.e.Get(r.Context(), v, "case", app.ID(r), []string{"id"}); err != nil {
			return nil, err
		}
		return a.Live.Present(base.Event{Object: "case", ID: app.ID(r)}, v.ID), nil
	}))
	a.Post("/api/cases/{id}/presence", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in struct {
			Typing string `json:"typing"`
		}
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		if in.Typing != "" && in.Typing != "reply" && in.Typing != "note" {
			return nil, &base.Error{Status: 400, Text: `Typing is "", "reply" or "note".`}
		}
		if _, err := a.e.Get(r.Context(), v, "case", app.ID(r), []string{"id"}); err != nil {
			return nil, err
		}
		a.Live.Arrive(base.Event{Object: "case", ID: app.ID(r)}, v, in.Typing)
		return nil, nil
	}))
	a.Delete("/api/cases/{id}/presence", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		a.Live.Leave(base.Event{Object: "case", ID: app.ID(r)}, v.ID)
		return nil, nil
	}))
	a.Get("/api/cases/{id}/macros/{macro}", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		macro, _ := strconv.ParseInt(r.PathValue("macro"), 10, 64)
		return a.e.ApplyMacro(r.Context(), v, app.ID(r), macro)
	}))
	a.Get("/api/macros", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.Macros(r.Context(), v) }))
	saveMacro := a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in engine.Macro
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		in.ID = app.ID(r)
		saved, err := a.e.SaveMacro(r.Context(), v, in)
		return map[string]int64{"id": saved}, err
	})
	a.Post("/api/macros", saveMacro)
	a.Patch("/api/macros/{id}", saveMacro)
	a.Delete("/api/macros/{id}", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		return nil, a.e.RemoveMacro(r.Context(), v, app.ID(r))
	}))
	a.Get("/api/articles/search", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		return a.e.SearchArticles(r.Context(), v, r.URL.Query().Get("q"), limit)
	}))
	a.Get("/api/articles/{id}/insert", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		return a.e.InsertArticle(r.Context(), v, app.ID(r))
	}))
	a.Get("/api/articles/{id}/versions", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		return a.e.ArticleVersions(r.Context(), v, app.ID(r))
	}))
	a.Post("/api/articles/{id}/publish", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		if err := a.e.Publish(r.Context(), v, app.ID(r)); err != nil {
			return nil, err
		}
		return a.e.Get(r.Context(), v, "article", app.ID(r), nil)
	}))
	a.Post("/api/articles/{id}/unpublish", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		if err := a.e.Unpublish(r.Context(), v, app.ID(r)); err != nil {
			return nil, err
		}
		return a.e.Get(r.Context(), v, "article", app.ID(r), nil)
	}))
	a.Get("/api/suspended", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.Suspended(r.Context(), v) }))
	a.Post("/api/suspended/{id}/release", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return nil, a.e.Release(r.Context(), v, app.ID(r)) }))
	a.Delete("/api/suspended/{id}", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		return nil, a.e.Discard(r.Context(), v, app.ID(r), r.URL.Query().Get("block") == "true")
	}))
	a.Get("/api/setup/sla", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.SLAPolicies(r.Context(), v) }))
	saveSLA := a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in engine.SLAPolicy
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		in.ID = app.ID(r)
		saved, err := a.e.SaveSLAPolicy(r.Context(), v, in)
		return map[string]int64{"id": saved}, err
	})
	a.Post("/api/setup/sla", saveSLA)
	a.Patch("/api/setup/sla/{id}", saveSLA)
	a.Delete("/api/setup/sla/{id}", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		return nil, a.e.RemoveSLAPolicy(r.Context(), v, app.ID(r))
	}))
	a.Get("/api/setup/holidays", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.Holidays(r.Context(), v) }))
	saveHoliday := a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in engine.Holiday
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		in.ID = app.ID(r)
		saved, err := a.e.SaveHoliday(r.Context(), v, in)
		return map[string]int64{"id": saved}, err
	})
	a.Post("/api/setup/holidays", saveHoliday)
	a.Patch("/api/setup/holidays/{id}", saveHoliday)
	a.Delete("/api/setup/holidays/{id}", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		return nil, a.e.RemoveHoliday(r.Context(), v, app.ID(r))
	}))
	a.Get("/api/setup/hours", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.Schedules(r.Context(), v) }))
	saveHours := a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in engine.Schedule
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		in.ID = app.ID(r)
		saved, err := a.e.SaveSchedule(r.Context(), v, in)
		return map[string]int64{"id": saved}, err
	})
	a.Post("/api/setup/hours", saveHours)
	a.Patch("/api/setup/hours/{id}", saveHours)
	a.Delete("/api/setup/hours/{id}", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		return nil, a.e.RemoveSchedule(r.Context(), v, app.ID(r))
	}))
	a.Post("/api/setup/hours/{id}/default", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		return nil, a.e.MakeDefault(r.Context(), v, app.ID(r))
	}))
	a.Put("/api/setup/teams/{id}/hours", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in struct {
			Hours *int64 `json:"business_hours_id"`
		}
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		return nil, a.e.SetTeamHours(r.Context(), v, app.ID(r), in.Hours)
	}))
	a.Put("/api/cases/{id}/hours", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in struct {
			Hours *int64 `json:"business_hours_id"`
		}
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		var to any
		if in.Hours != nil {
			to = *in.Hours
		}
		if err := a.e.Update(r.Context(), v, "case", app.ID(r), map[string]any{"business_hours_id": to}, nil); err != nil {
			return nil, err
		}
		return a.e.Clocks(r.Context(), v, app.ID(r))
	}))
	a.Get("/api/setup/mailboxes", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.Mailboxes(r.Context(), v) }))
	saveMailbox := a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in engine.MailboxSpec
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		in.ID = app.ID(r)
		saved, err := a.e.SaveMailbox(r.Context(), v, in)
		return map[string]int64{"id": saved}, err
	})
	a.Post("/api/setup/mailboxes", saveMailbox)
	a.Patch("/api/setup/mailboxes/{id}", saveMailbox)
	a.help()
	a.serviceTools()
}

// submitCase is the reply box's one act, answered with what it did and the case as it is
// now (null when the act gave it to someone and it is no longer the person's to read); fixed
// sets what the reply, note and solve routes always are.
func (a *api) submitCase(fixed func(*engine.Submission)) func(*base.Viewer, *http.Request) (any, error) {
	return func(v *base.Viewer, r *http.Request) (any, error) {
		var in engine.Submission
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		if fixed != nil {
			fixed(&in)
		}
		did, err := a.e.Submit(r.Context(), v, app.ID(r), in)
		if err != nil {
			return nil, err
		}
		kase, err := a.e.Get(r.Context(), v, "case", app.ID(r), nil)
		// Handed to someone the person shares no team with, it is no longer theirs to read: it was done all the same.
		if refusal := (*base.Error)(nil); errors.As(err, &refusal) && refusal.Status == http.StatusNotFound {
			return map[string]any{"submitted": did, "case": nil}, nil
		}
		return map[string]any{"submitted": did, "case": kase}, err
	}
}
