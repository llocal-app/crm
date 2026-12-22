package app

import (
	"cmp"
	"net/http"
	"strconv"

	"github.com/llocal-app/crm/base/app"
	base "github.com/llocal-app/crm/base/engine"

	"llocal.app/kit"

	"github.com/llocal-app/crm/engine"
)

func (a *api) activities() {
	a.Post("/api/records/{object}/{id}/activities", a.As(a.logActivity))
	a.Post("/api/tasks", a.As(a.addTask))
	a.Get("/api/tasks", a.As(a.tasks))
	a.Post("/api/tasks/{id}/complete", a.As(a.completeTask))
	a.Get("/api/calendar", a.As(a.calendar))
	a.Get("/api/events/{id}/attendees", a.As(a.attendees))
	a.Put("/api/events/{id}/attendees", a.As(a.invite))
	a.Get("/api/records/{object}/{id}/erase", a.As(a.erasing))
	a.Post("/api/records/{object}/{id}/erase", a.As(a.erase))
	a.Get("/api/same/check/{object}", a.As(a.sameCheck))
	a.Tool("POST /api/records/{object}/{id}/activities", kit.Tool{Name: "log_activity", Title: "Log a note, call or meeting",
		Description: "Writes on a record's timeline what was said or done: a note, a logged call (with how it went and how long) or a meeting, as the person, on the " +
			"record given and on also_on. who are the leads or contacts it was with; mentions are colleagues to tell, who must be able to read the record. task makes a " +
			"follow-up task in the same act, about the same record and person. Answers the new activity's id and the task's. Mail is not sent this way.",
		Input: app.Args(app.Object, "id integer: the record it is about, from find_records or search", "kind string: note, call or meeting",
			"body? string: what was said, as plain text; a note needs it", "subject? string: a line that says what it was",
			"occurred_at? string: when it happened, like 2026-12-05T15:04:05Z; now unless given", "direction? string: a call: out (the default) or in",
			"outcome? string: a call: Reached, No answer, Left a message, or a few words", "duration_seconds? integer: how long the call or meeting took",
			"who? integers: ids of the leads or contacts it was with", "also_on? integers: ids of other records to put it on as well",
			"mentions? integers: colleagues' numbers (owner_id values) to tell of it", "task? object: a follow-up task's fields, as add_task takes them")})
	a.Tool("POST /api/tasks", kit.Tool{Name: "add_task", Title: "Add a task",
		Description: "Makes a task: what is next, for the person unless owner_id gives it to someone else (who is told). what_id is the record it is about, who_id the " +
			"lead or contact; its account is worked out from them. A recurring task makes its next when it is completed. Answers the task. Ask before making tasks the " +
			"person did not ask for.",
		Input: app.Args("subject string: what is to be done, like Call Dana about the delivery", "due_date? string: the day it is due, like 2026-12-05",
			"priority? string: High, Normal or Low", "status? string: Not Started, In Progress, Waiting, Deferred or Completed", "type? string: Call, Email, Meeting or Other",
			"what_id? integer: the record it is about", "who_id? integer: the lead or contact it is with", "owner_id? integer: whom it is assigned to, by their number",
			"description? string", "reminder_at? string: when to remind, like 2026-12-05T15:00:00Z", "recurrence? string: daily, weekly, monthly or yearly")})
	a.Tool("POST /api/tasks/{id}/complete", kit.Tool{Name: "complete_task", Title: "Complete a task",
		Description: "Marks a task Completed. A recurring task makes its next one; where the task was its record's next step, the record's next step moves on to the " +
			"record's next open task. Answers the task.",
		Input: app.Args("id integer: the task's id, from timeline or find_records with object task")})
	a.Tool("GET /api/records/{object}/{id}/erase", kit.Tool{Name: "read_erasure", Title: "Read what erasing a person would do",
		Description: "For an Admin answering a privacy request: the lead or contact, the sentence to confirm, and counted, what erasing them takes for good " +
			"(goes: their records, addresses, messages with nobody else from outside, files, history, campaign memberships, roles on deals, form sends) and what " +
			"stays (stays: messages others outside are on, without them; their cases; the deals they had a part in).",
		Input: app.Args("object string: lead or contact", "id integer: the person's id")})
	a.Tool("POST /api/records/{object}/{id}/erase", kit.Tool{Name: "erase_person", Title: "Erase a person",
		Description: "Erases a lead or contact for good, past the Recycle Bin, for an Admin answering a privacy request. Read read_erasure first, tell the person " +
			"what goes and what stays, and erase only when they confirm it by the person's name. Answers whether it is done; what is left finishes by itself.",
		Input: app.Args("object string: lead or contact", "id integer: the person's id")})
}

// logged is what the composer sends: a note, a call or a meeting on the record in the path,
// and on also_on too.
type logged struct {
	engine.Activity
	AlsoOn []int64 `json:"also_on"`
}

func (a *api) logActivity(v *base.Viewer, r *http.Request) (any, error) {
	var in logged
	if err := app.Sent(r, &in); err != nil {
		return nil, err
	}
	if _, err := a.e.Catalog().Object(r.PathValue("object")); err != nil {
		return nil, err
	}
	in.Records = append([]int64{app.ID(r)}, in.AlsoOn...)
	return a.e.LogActivity(r.Context(), v, in.Activity)
}

func (a *api) addTask(v *base.Viewer, r *http.Request) (any, error) {
	var in map[string]any
	if err := app.Sent(r, &in); err != nil {
		return nil, err
	}
	made, err := a.e.Create(r.Context(), v, "task", in)
	if err != nil {
		return nil, err
	}
	return a.e.Get(r.Context(), v, "task", made, nil)
}

func (a *api) tasks(v *base.Viewer, r *http.Request) (any, error) {
	in := r.URL.Query()
	limit, _ := strconv.Atoi(in.Get("limit"))
	return a.e.Tasks(r.Context(), v, in.Get("view"), in.Get("whose"), in.Get("after"), limit)
}

func (a *api) completeTask(v *base.Viewer, r *http.Request) (any, error) {
	if err := a.e.CompleteTask(r.Context(), v, app.ID(r)); err != nil {
		return nil, err
	}
	return a.e.Get(r.Context(), v, "task", app.ID(r), nil)
}

func (a *api) calendar(v *base.Viewer, r *http.Request) (any, error) {
	in := r.URL.Query()
	return a.e.Calendar(r.Context(), v, in.Get("view"), in.Get("date"), in.Get("whose"), in.Get("after"))
}

func (a *api) attendees(v *base.Viewer, r *http.Request) (any, error) {
	return a.e.Attendees(r.Context(), v, app.ID(r))
}

func (a *api) invite(v *base.Viewer, r *http.Request) (any, error) {
	var in struct {
		Users  []int64 `json:"users"`
		People []int64 `json:"people"`
	}
	if err := app.Sent(r, &in); err != nil {
		return nil, err
	}
	if err := a.e.Invite(r.Context(), v, app.ID(r), in.Users, in.People); err != nil {
		return nil, err
	}
	return a.e.Attendees(r.Context(), v, app.ID(r))
}

// erased is what an Admin is told before they erase someone, and after.
const erased = "This removes the person, their addresses, the mail and calls they were on with nobody else from outside, and their files, for good: " +
	"the Recycle Bin cannot bring them back. What colleagues wrote on other records stays as they wrote it, even where it names them."

// erasing is what an Admin confirms before erasing a lead or contact they may read: who, the
// sentence, and what would go and what would stay, counted.
func (a *api) erasing(v *base.Viewer, r *http.Request) (any, error) {
	if !v.Admin {
		return nil, &base.Error{Status: http.StatusForbidden, Text: "Only an Admin erases a person."}
	}
	if err := erasable(a, r); err != nil {
		return nil, err
	}
	o, _ := a.e.Catalog().Object(r.PathValue("object"))
	who, err := a.e.Get(r.Context(), v, o.Name, app.ID(r), a.Shown(v, o, "name", "title", "email", "phone", "account_id", "company"))
	if err != nil {
		return nil, err
	}
	counted, err := a.e.Erasing(r.Context(), v, app.ID(r))
	if err != nil {
		return nil, err
	}
	return map[string]any{"confirm": erased, "person": who, "goes": counted.Goes, "stays": counted.Stays, "kinds": counted.Kinds}, nil
}

func erasable(a *api, r *http.Request) error {
	if o, err := a.e.Catalog().Object(r.PathValue("object")); err != nil || o.Name != "lead" && o.Name != "contact" {
		return cmp.Or[error](err, &base.Error{Status: 400, Text: "Only a lead or a contact is erased: a person."})
	}
	return nil
}

func (a *api) erase(v *base.Viewer, r *http.Request) (any, error) {
	if err := erasable(a, r); err != nil {
		return nil, err
	}
	done, err := a.e.Erase(r.Context(), v, app.ID(r))
	return map[string]any{"done": done, "confirm": erased}, err
}

func (a *api) sameCheck(v *base.Viewer, r *http.Request) (any, error) {
	values, except := app.Checked(r)
	return a.e.SameCheck(r.Context(), v, r.PathValue("object"), values, except)
}
