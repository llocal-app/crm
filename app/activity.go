package app

import (
	"context"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"os"
	"strconv"
	"time"

	"llocal.app/kit"

	"github.com/llocal-app/crm/engine"
)

// What was said and what is next, on any record: notes, logged calls and meetings, tasks,
// events and the calendar, a record's timeline, the bell, followers, files, tags, and
// erasing a person. Every read and write is the engine's, as the person asking.

func activityRoutes(app *kit.App, a *api) {
	app.Post("/api/records/{object}/{id}/activities", a.as(a.logActivity))
	app.Patch("/api/activities/{id}", a.as(a.changeActivity))
	app.Delete("/api/activities/{id}", a.as(a.deleteActivity))
	app.Get("/api/activities/bin", a.as(a.binnedActivities))
	app.Post("/api/activities/{id}/restore", a.as(a.restoreActivity))
	app.Get("/api/records/{object}/{id}/timeline", a.as(a.timeline))
	app.Post("/api/records/{object}/{id}/history/{change}/undo", a.as(a.undo))
	app.Post("/api/tasks", a.as(a.addTask))
	app.Get("/api/tasks", a.as(a.tasks))
	app.Post("/api/tasks/{id}/complete", a.as(a.completeTask))
	app.Get("/api/calendar", a.as(a.calendar))
	app.Get("/api/events/{id}/attendees", a.as(a.attendees))
	app.Put("/api/events/{id}/attendees", a.as(a.invite))
	app.Get("/api/notifications", a.as(a.bell))
	app.Get("/api/notifications/count", a.as(a.unread))
	app.Post("/api/notifications/read", a.as(a.read))
	app.Post("/api/notifications/{id}/read", a.as(a.read))
	app.Get("/api/records/{object}/{id}/followers", a.as(a.followers))
	app.Get("/api/records/{object}/{id}/readers", a.as(a.readers))
	app.Get("/api/records/{object}/{id}/files", a.as(a.files))
	app.Post("/api/records/{object}/{id}/files", a.as(a.addFile))
	app.Get("/api/files/{id}", a.download)
	app.Delete("/api/files/{id}", a.as(a.removeFile))
	app.Get("/api/records/{object}/{id}/tags", a.as(a.tags))
	app.Post("/api/records/{object}/{id}/tags", a.as(a.tag))
	app.Delete("/api/records/{object}/{id}/tags/{name}", a.as(a.untag))
	app.Get("/api/tags", a.as(a.tagNames))
	app.Get("/api/records/{object}/{id}/erase", a.as(a.erasing))
	app.Post("/api/records/{object}/{id}/erase", a.as(a.erase))
	app.Get("/api/setup/storage", a.as(a.storage))
	activityTools(app)
}

// logged is what the composer sends: a note, a call or a meeting on the record in the path,
// and on also_on too.
type logged struct {
	engine.Activity
	AlsoOn []int64 `json:"also_on"`
}

func (a *api) logActivity(v *engine.Viewer, r *http.Request) (any, error) {
	var in logged
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	if _, err := a.e.Catalog().Object(r.PathValue("object")); err != nil {
		return nil, err
	}
	in.Records = append([]int64{id(r)}, in.AlsoOn...)
	return a.e.LogActivity(r.Context(), v, in.Activity)
}

func (a *api) changeActivity(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Subject *string `json:"subject"`
		Body    *string `json:"body"`
	}
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	return nil, a.e.ChangeActivity(r.Context(), v, id(r), in.Subject, in.Body)
}

func (a *api) deleteActivity(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.e.DeleteActivity(r.Context(), v, id(r))
}

func (a *api) binnedActivities(v *engine.Viewer, r *http.Request) (any, error) {
	return a.e.BinnedActivities(r.Context(), v)
}

func (a *api) restoreActivity(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.e.RestoreActivity(r.Context(), v, id(r))
}

// several reads a list given as one value with commas, or as the value repeated.
func several(r *http.Request, name string) []string {
	var out []string
	for _, v := range r.URL.Query()[name] {
		out = append(out, list(v)...)
	}
	return out
}

func (a *api) timeline(v *engine.Viewer, r *http.Request) (any, error) {
	in := r.URL.Query()
	limit, _ := strconv.Atoi(in.Get("limit"))
	return a.e.TimelineOf(r.Context(), v, r.PathValue("object"), id(r), several(r, "kind"), in.Get("after"), limit, in.Get("own") == "true")
}

func (a *api) undo(v *engine.Viewer, r *http.Request) (any, error) {
	change, _ := strconv.ParseInt(r.PathValue("change"), 10, 64)
	if err := a.e.Undo(r.Context(), v, r.PathValue("object"), id(r), change); err != nil {
		return nil, err
	}
	return a.e.Get(r.Context(), v, r.PathValue("object"), id(r), nil)
}

func (a *api) addTask(v *engine.Viewer, r *http.Request) (any, error) {
	var in map[string]any
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	made, err := a.e.Create(r.Context(), v, "task", in)
	if err != nil {
		return nil, err
	}
	return a.e.Get(r.Context(), v, "task", made, nil)
}

func (a *api) tasks(v *engine.Viewer, r *http.Request) (any, error) {
	in := r.URL.Query()
	limit, _ := strconv.Atoi(in.Get("limit"))
	return a.e.Tasks(r.Context(), v, in.Get("view"), in.Get("whose"), in.Get("after"), limit)
}

func (a *api) completeTask(v *engine.Viewer, r *http.Request) (any, error) {
	if err := a.e.CompleteTask(r.Context(), v, id(r)); err != nil {
		return nil, err
	}
	return a.e.Get(r.Context(), v, "task", id(r), nil)
}

func (a *api) calendar(v *engine.Viewer, r *http.Request) (any, error) {
	in := r.URL.Query()
	return a.e.Calendar(r.Context(), v, in.Get("view"), in.Get("date"), in.Get("whose"), in.Get("after"))
}

func (a *api) attendees(v *engine.Viewer, r *http.Request) (any, error) {
	return a.e.Attendees(r.Context(), v, id(r))
}

func (a *api) invite(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Users  []int64 `json:"users"`
		People []int64 `json:"people"`
	}
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	if err := a.e.Invite(r.Context(), v, id(r), in.Users, in.People); err != nil {
		return nil, err
	}
	return a.e.Attendees(r.Context(), v, id(r))
}

func (a *api) bell(v *engine.Viewer, r *http.Request) (any, error) {
	in := r.URL.Query()
	before, _ := strconv.ParseInt(in.Get("before"), 10, 64)
	limit, _ := strconv.Atoi(in.Get("limit"))
	notices, unread, err := a.e.Bell(r.Context(), v, before, limit)
	return map[string]any{"notifications": notices, "unread": unread}, err
}

func (a *api) unread(v *engine.Viewer, r *http.Request) (any, error) {
	n, err := a.e.Unread(r.Context(), v)
	return map[string]int64{"unread": n}, err
}

func (a *api) read(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.e.Read(r.Context(), v, id(r))
}

func (a *api) followers(v *engine.Viewer, r *http.Request) (any, error) {
	return a.e.Followers(r.Context(), v, r.PathValue("object"), id(r))
}

// readers are the colleagues who may read a record, and to whom it may be handed: whom @
// offers, and Change owner.
func (a *api) readers(v *engine.Viewer, r *http.Request) (any, error) {
	return a.e.Readers(r.Context(), v, r.PathValue("object"), id(r))
}

func (a *api) files(v *engine.Viewer, r *http.Request) (any, error) {
	return a.e.Files(r.Context(), v, r.PathValue("object"), id(r))
}

// addFile takes a file's bytes as the request's body, and what it was called as ?name=.
func (a *api) addFile(v *engine.Viewer, r *http.Request) (any, error) {
	return a.e.AddFile(r.Context(), v, r.PathValue("object"), id(r), r.URL.Query().Get("name"), r.Body)
}

// download gives a file's bytes as a download. Only an image (never SVG) is let show in the
// page; nothing else is ever rendered, whatever it is or was called.
func (a *api) download(w http.ResponseWriter, r *http.Request) {
	v, err := a.people.viewer(r)
	if err == nil && v == nil {
		err = &engine.Error{Status: http.StatusUnauthorized, Text: "Sign in to use the CRM."}
	}
	var f *engine.FileInfo
	var file *os.File
	if err == nil {
		f, file, err = a.e.File(r.Context(), v, id(r))
	}
	var refusal *engine.Error
	switch {
	case errors.As(err, &refusal):
		http.Error(w, refusal.Error(), refusal.Status)
		return
	case err != nil:
		failed(w, r, err, false)
		return
	}
	defer file.Close()
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cache-Control", "private, no-cache")
	disposition, kind := "attachment", "application/octet-stream"
	if f.Inline {
		disposition, kind = "inline", f.Type
	}
	h.Set("Content-Type", kind)
	h.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": f.Name}))
	at, _ := time.Parse(time.RFC3339, f.At)
	http.ServeContent(w, r, "", at, file)
}

func (a *api) removeFile(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.e.RemoveFile(r.Context(), v, id(r))
}

func (a *api) tags(v *engine.Viewer, r *http.Request) (any, error) {
	return a.e.Tags(r.Context(), v, r.PathValue("object"), id(r))
}

func (a *api) tag(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Name string `json:"name"`
	}
	if err := sent(r, &in); err != nil {
		return nil, err
	}
	if err := a.e.Tag(r.Context(), v, r.PathValue("object"), id(r), in.Name); err != nil {
		return nil, err
	}
	return a.e.Tags(r.Context(), v, r.PathValue("object"), id(r))
}

func (a *api) untag(v *engine.Viewer, r *http.Request) (any, error) {
	if err := a.e.Untag(r.Context(), v, r.PathValue("object"), id(r), r.PathValue("name")); err != nil {
		return nil, err
	}
	return a.e.Tags(r.Context(), v, r.PathValue("object"), id(r))
}

func (a *api) tagNames(v *engine.Viewer, r *http.Request) (any, error) {
	return a.e.TagNames(r.Context(), v, r.URL.Query().Get("q"))
}

// erased is what an Admin is told before they erase someone, and after.
const erased = "This removes the person, their addresses, the mail and calls they were on with nobody else from outside, and their files, for good: " +
	"the Recycle Bin cannot bring them back. What colleagues wrote on other records stays as they wrote it, even where it names them."

// erasing is what an Admin confirms before erasing a lead or contact they may read: who, the
// sentence, and what would go and what would stay, counted.
func (a *api) erasing(v *engine.Viewer, r *http.Request) (any, error) {
	if !v.Admin {
		return nil, &engine.Error{Status: http.StatusForbidden, Text: "Only an Admin erases a person."}
	}
	if err := erasable(a, r); err != nil {
		return nil, err
	}
	o, _ := a.e.Catalog().Object(r.PathValue("object"))
	who, err := a.e.Get(r.Context(), v, o.Name, id(r), a.shown(v, o, "name", "title", "email", "phone", "account_id", "company"))
	if err != nil {
		return nil, err
	}
	counted, err := a.e.Erasing(r.Context(), v, id(r))
	if err != nil {
		return nil, err
	}
	return map[string]any{"confirm": erased, "person": who, "goes": counted.Goes, "stays": counted.Stays, "kinds": counted.Kinds}, nil
}

func erasable(a *api, r *http.Request) error {
	if o, err := a.e.Catalog().Object(r.PathValue("object")); err != nil || o.Name != "lead" && o.Name != "contact" {
		return cmpErr(err, &engine.Error{Status: 400, Text: "Only a lead or a contact is erased: a person."})
	}
	return nil
}

func (a *api) erase(v *engine.Viewer, r *http.Request) (any, error) {
	if err := erasable(a, r); err != nil {
		return nil, err
	}
	done, err := a.e.Erase(r.Context(), v, id(r))
	return map[string]any{"done": done, "confirm": erased}, err
}

func (a *api) storage(v *engine.Viewer, r *http.Request) (any, error) {
	return a.e.Storage(r.Context(), v)
}

// number is a colleague as the engine knows them, by their number: their roles and teams as
// llocal last said. A mention asks whether they may read what it is on.
func (p *people) number(ctx context.Context, id int64) (*engine.Viewer, error) {
	var name, email, held string
	var owner bool
	if err := p.db.QueryRowContext(ctx, `SELECT name, email, is_owner, (SELECT json_group_array(role) FROM _user_role WHERE user_id = _user.id) FROM _user WHERE id = ?`, id).
		Scan(&name, &email, &owner, &held); err != nil {
		return nil, err
	}
	var roles []string
	if err := json.Unmarshal([]byte(held), &roles); err != nil {
		return nil, err
	}
	return p.as(ctx, id, name, email, "", roles, owner)
}

func activityTools(app *kit.App) {
	app.Tool("POST /api/records/{object}/{id}/activities", kit.Tool{Name: "log_activity", Title: "Log a note, call or meeting",
		Description: "Writes on a record's timeline what was said or done: a note, a logged call (with how it went and how long) or a meeting, as the person, on the " +
			"record given and on also_on. who are the leads or contacts it was with; mentions are colleagues to tell, who must be able to read the record. task makes a " +
			"follow-up task in the same act, about the same record and person. Answers the new activity's id and the task's. Mail is not sent this way.",
		Input: args(object, "id integer: the record it is about, from find_records or search_crm", "kind string: note, call or meeting",
			"body? string: what was said, as plain text; a note needs it", "subject? string: a line that says what it was",
			"occurred_at? string: when it happened, like 2026-12-05T15:04:05Z; now unless given", "direction? string: a call: out (the default) or in",
			"outcome? string: a call: Reached, No answer, Left a message, or a few words", "duration_seconds? integer: how long the call or meeting took",
			"who? integers: ids of the leads or contacts it was with", "also_on? integers: ids of other records to put it on as well",
			"mentions? integers: colleagues' numbers (owner_id values) to tell of it", "task? object: a follow-up task's fields, as add_task takes them")})
	app.Tool("PATCH /api/activities/{id}", kit.Tool{Name: "change_activity", Title: "Change a note or a logged call",
		Description: "Changes the words of a note, a logged call or a meeting written here: its subject or what was said. Only whoever wrote it may, or an Admin. " +
			"Mail is not changed. Ask the person first.",
		Input: args("id integer: the activity's id, from timeline", "subject? string: the line that says what it was", "body? string: what was said, as plain text")})
	app.Tool("DELETE /api/activities/{id}", kit.Tool{Name: "delete_activity", Title: "Delete a note or a logged call",
		Description: "Moves a note, a logged call or a meeting written here to the Recycle Bin, where restore_activity brings it back for 30 days. Only whoever wrote it " +
			"may, or an Admin. Ask the person first.",
		Input: args("id integer: the activity's id, from timeline")})
	app.Tool("GET /api/activities/bin", kit.Tool{Name: "list_activity_bin", Title: "List deleted notes and calls",
		Description: "The notes, logged calls and meetings in the Recycle Bin that the person wrote or deleted (an Admin's: all of them), newest first: each with its id, " +
			"kind, first words, when it went and who deleted it, and the record it was on where the person may read that. These ids are not records': restore them " +
			"with restore_activity, never restore_record.",
		Input: args()})
	app.Tool("POST /api/activities/{id}/restore", kit.Tool{Name: "restore_activity", Title: "Restore a note or a logged call",
		Description: "Puts a deleted note, call or meeting back on the timelines it was on, as it was.", Input: args("id integer: its id, from list_activity_bin")})
	app.Tool("POST /api/tasks", kit.Tool{Name: "add_task", Title: "Add a task",
		Description: "Makes a task: what is next, for the person unless owner_id gives it to someone else (who is told). what_id is the record it is about, who_id the " +
			"lead or contact; its account is worked out from them. A recurring task makes its next when it is completed. Answers the task. Ask before making tasks the " +
			"person did not ask for.",
		Input: args("subject string: what is to be done, like Call Dana about the delivery", "due_date? string: the day it is due, like 2026-12-05",
			"priority? string: High, Normal or Low", "status? string: Not Started, In Progress, Waiting, Deferred or Completed", "type? string: Call, Email, Meeting or Other",
			"what_id? integer: the record it is about", "who_id? integer: the lead or contact it is with", "owner_id? integer: whom it is assigned to, by their number",
			"description? string", "reminder_at? string: when to remind, like 2026-12-05T15:00:00Z", "recurrence? string: daily, weekly, monthly or yearly")})
	app.Tool("POST /api/tasks/{id}/complete", kit.Tool{Name: "complete_task", Title: "Complete a task",
		Description: "Marks a task Completed. A recurring task makes its next one; where the task was its record's next step, the record's next step moves on to the " +
			"record's next open task. Answers the task.",
		Input: args("id integer: the task's id, from timeline or find_records with object task")})
	app.Tool("GET /api/records/{object}/{id}/timeline", kit.Tool{Name: "timeline", Title: "Read a record's timeline",
		Description: "What was said and done on a record, and what is next: next is its open tasks (overdue first, with overdue true) and events to come; past is " +
			"newest first: notes, calls, meetings, mail, tasks done, events held, and changes to its fields with who made them and through which agent. An account's " +
			"includes its contacts' and its opportunities', each naming the record it came through (via, or what_id for a task), unless own is true. Each entry has its kind and at. " +
			"For more, pass after from the answer before.",
		Input: args(object, record, "kind? strings: only these kinds: note, call, meeting, email, chat, sms, form, task, event, change",
			"own? boolean: an account's own only, without what came through its contacts and opportunities",
			"after? string: the after of the answer before, for the next page", "limit? integer: how many, 50 unless set and 100 at most")})
}
