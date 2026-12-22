package app

import (
	"net/http"
	"strconv"

	"github.com/llocal-app/crm/base/app"
	base "github.com/llocal-app/crm/base/engine"

	"llocal.app/kit"

	"github.com/llocal-app/crm/engine"
)

// Prospecting by the company's own AI agent (the skill crm-prospecting), as HubSpot's
// prospecting agent and Salesforce's SDR agent do it, with no model of the CRM's own. The agent
// works as the rep; these hold the rules whatever it does, and nothing goes until the rep sends.
//
//	GET  /api/prospecting/playbook          the playbook in use, and a draft waiting for an Admin
//	PUT  /api/prospecting/playbook          an Admin's, in use at once; an agent's, a draft
//	POST /api/prospecting/playbook/decide   an Admin's answer to the draft: {approve}
//	GET  /api/prospecting/queue             ?owner= limit=: the rep's leads and contacts to work, each with why now
//	POST /api/prospecting/start             {person_id, cue}: the agent is researching them
//	POST /api/prospecting/draft             a draft for the rep, or why they were skipped; one note on the person
//	GET  /api/prospecting                   ?owner= id=: the Prospecting page
//	PUT  /api/prospecting/{id}              a waiting draft's words
//	POST /api/prospecting/send              {ids}: send waiting drafts
//	POST /api/prospecting/{id}/discard      throw one away

func (a *api) prospectingRoutes() {
	a.Get("/api/prospecting/playbook", a.As(func(v *base.Viewer, r *http.Request) (any, error) { return a.e.Playbook(r.Context(), v) }))
	a.Put("/api/prospecting/playbook", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in engine.Playbook
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		return a.e.SavePlaybook(r.Context(), v, in)
	}))
	a.Post("/api/prospecting/playbook/decide", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in struct{ Approve bool }
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		return a.e.DecidePlaybook(r.Context(), v, in.Approve)
	}))
	a.Get("/api/prospecting/queue", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		in := r.URL.Query()
		limit := 20
		if in.Has("limit") {
			limit, _ = strconv.Atoi(in.Get("limit"))
		}
		return a.e.WorkQueue(r.Context(), v, whole(in.Get("owner")), limit)
	}))
	a.Post("/api/prospecting/start", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in engine.Outreach
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		return a.e.StartProspect(r.Context(), v, in.Person, in.Cue)
	}))
	a.Post("/api/prospecting/draft", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in engine.Outreach
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		return a.e.DraftOutreach(r.Context(), v, in)
	}))
	a.Get("/api/prospecting", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		return a.e.Prospecting(r.Context(), v, whole(r.URL.Query().Get("owner")), whole(r.URL.Query().Get("id")))
	}))
	a.Put("/api/prospecting/{id}", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in struct{ Subject, Body string }
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		return a.e.ChangeOutreach(r.Context(), v, app.ID(r), in.Subject, in.Body)
	}))
	a.Post("/api/prospecting/send", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		var in struct{ IDs []int64 }
		if err := app.Sent(r, &in); err != nil {
			return nil, err
		}
		return a.e.SendOutreach(r.Context(), v, in.IDs, a.Lang(r, v))
	}))
	a.Post("/api/prospecting/{id}/discard", a.As(func(v *base.Viewer, r *http.Request) (any, error) {
		return a.e.DiscardOutreach(r.Context(), v, app.ID(r))
	}))

	const owner = "owner? integer: another rep's number, for their page; only where the person's role reads that rep's leads and contacts. Left out: the person's own"
	a.Tool("GET /api/prospecting/playbook", kit.Tool{Name: "read_playbook", Title: "Read the prospecting playbook",
		Description: "The company's prospecting playbook, which every rep's agent writes from: in_use (what it sells, who it sells to, the problems it solves, proof points, " +
			"the tone, and what is never said) and waiting (an agent's draft an Admin has yet to approve), and url, Setup's page for it. Write no outreach while in_use is null.",
		Input: app.Args()})
	a.Tool("PUT /api/prospecting/playbook", kit.Tool{Name: "write_playbook", Title: "Draft the prospecting playbook",
		Description: "Drafts the playbook from the company's own site and the CRM's won deals, for an Admin to approve at url (Setup's Prospecting): through you it is never in use until an Admin approves it there. " +
			"It takes the place of any draft waiting. sells and buyers are needed; each field is plain words, 2,000 characters at most; proof only what the company's own pages or the CRM's won deals show. " +
			"Answers in_use, waiting and url.",
		Input: app.Args("sells string: what the company sells, in a few lines", "buyers string: who it sells to: industries, sizes, roles", "problems? string: the problems it solves for them",
			"proof? string: customers, results and numbers the company itself publishes", "tone? string: how its mail sounds", "never? string: what its mail never says or promises",
			"sources? strings: the address of each page it came from")})
	a.Tool("POST /api/prospecting/playbook/decide", kit.Tool{Name: "approve_playbook", Title: "Approve or discard the playbook's draft",
		Description: "An Admin's answer to the draft that waits: approve puts it in use for every rep's agent; false throws it away. Only when the Admin, having read the draft, told you to. Answers in_use, waiting and url.",
		Input:       app.Args("approve boolean: true puts the draft in use, false throws it away")})
	a.Tool("GET /api/prospecting/queue", kit.Tool{Name: "prospecting_queue", Title: "List leads and contacts to prospect",
		Description: "The person's own leads and contacts worth writing to now, best first, with count (how many in all), playbook (whether there is one to write from) and url (their Prospecting page). " +
			"Only people with an email address, not opted out, not marked do not call, not bounced, open leads, in no sequence, and not worked by an agent in the last 30 days. Each person: id, object, " +
			"name, first_name, title, department, company or account_id with its name, website and industry, email_domain (where they work; never their address), score, url (their record), reply_to " +
			"(their message waiting on an answer, if any), and cues, why now, strongest first: waiting (they wait on a reply), form (sent a form, about names it, said is what they wrote in it), booked (booked a meeting), quote " +
			"(looked at a quote, record_id), replied (wrote in the last 30 days), stalled (a deal of theirs, record_id and about, has had no activity past its stage's days), new_at_account (new " +
			"in the last 30 days at an account with an open deal), untouched (nobody has written to them), quiet (nothing for 30 days, at is when last). Writes nothing.",
		Input: app.Args(owner, "limit? integer: how many, 20 unless set and 50 at most; 0 for only how many")})
	a.Tool("POST /api/prospecting/start", kit.Tool{Name: "start_prospect", Title: "Mark a person as being researched",
		Description: "Tells the person's Prospecting page you are researching this lead or contact now, before you read anything about them, so they watch it as it happens. Then draft_outreach. " +
			"Answers id, state and url (the page, open at them).",
		Input: app.Args("person_id integer: the lead's or contact's id, from prospecting_queue", "cue? string: the queue's first cue for them")})
	a.Tool("POST /api/prospecting/draft", kit.Tool{Name: "draft_outreach", Title: "Leave an email draft for the rep",
		Description: "Leaves an email to a lead or contact for the person to read, change and send on their Prospecting page: never sent by itself. Written from the playbook in use, in its voice, short, " +
			"naming why now. Alone; or, with reply_to, as their answer in the thread that waits; or, with sequence_id, as the first step of that sequence (its first step must be mail), the person " +
			"enrolled and held so nothing of it runs until the rep sends the draft. With skip instead of an email, says why you passed them over. Either way one note on the person, Prospecting, " +
			"holds found, why or skip, and the pages read, and they are not offered again for 30 days. Refused while there is no playbook in use, or for someone opted out, not to be called, bounced, " +
			"in a sequence, or with a draft waiting. Answers id, state, note_id and url (the Prospecting page open at them): give the person that address.",
		Input: app.Args("person_id integer: the lead's or contact's id", "cue? string: the queue's cue you wrote for", "subject? string: one line, 255 characters at most",
			"body? string: the email's words, plain text, 5,000 characters at most; the person's signature is added when it goes", "why? string: one line the rep reads first: why now and why this email",
			"found? string: what you found about the company and their role, a few lines, for the note", "sources? strings: the address of each page you read, 10 at most",
			"sequence_id? integer: hold it as the first step of this sequence", "reply_to? integer: the queue's reply_to, to answer in their thread",
			"language? string: the language you wrote in, like en; the company's unless set", "skip? string: instead of an email, why you passed them over, in a line")})
	a.Tool("GET /api/prospecting", kit.Tool{Name: "list_prospects", Title: "Read the Prospecting page",
		Description: "Everyone the person's agent is working or worked in the last 30 days, and every draft still waiting, the latest first: each with id, person_id, object, name, title, company, " +
			"state (researching, waiting, sent, replied, discarded, skipped), cue, why, found, sources, subject, body, sequence, stopped (why a held sequence stopped before it was sent) and url (the " +
			"person's record); with counts by state and url (the page). Writes nothing.",
		Input: app.Args(owner, "id? integer: one prospect, however old")})
	a.Tool("PUT /api/prospecting/{id}", kit.Tool{Name: "change_outreach", Title: "Change a waiting draft",
		Description: "Changes the subject and words of a draft of the person's that waits, as they asked. Answers id, state and url.",
		Input:       app.Args("id integer: the prospect's id", "subject string: one line", "body string: the words")})
	a.Tool("POST /api/prospecting/send", kit.Tool{Name: "send_outreach", Title: "Send waiting drafts",
		Description: "Sends drafts of the person's that wait: one alone from their mailbox at once, a held sequence started with it as its first mail, inside its sending hours. Only drafts the " +
			"person read and told you to send, never on your own. Answers sent, refused (each id with why) and url.",
		Input: app.Args("ids integers: the prospects' ids, 50 at most")})
	a.Tool("POST /api/prospecting/{id}/discard", kit.Tool{Name: "discard_outreach", Title: "Discard a waiting draft",
		Description: "Throws away a draft of the person's that waits, as they asked; a held sequence goes with it, never having started. Answers id, state and url.",
		Input:       app.Args("id integer: the prospect's id")})
}

func whole(text string) int64 {
	n, _ := strconv.ParseInt(text, 10, 64)
	return n
}
