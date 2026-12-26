package app

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/base/rich"

	"llocal.app/kit"
)

func (a *App) timelineRoutes(on shared) {
	on.Post("/api/records/{object}/{id}/activities", a.As(a.note))
	on.Patch("/api/activities/{id}", a.As(a.changeActivity))
	on.Delete("/api/activities/{id}", a.As(a.deleteActivity))
	on.Get("/api/activities/bin", a.As(a.binnedActivities))
	on.Post("/api/activities/{id}/restore", a.As(a.restoreActivity))
	on.Post("/api/activities/{id}/reactions", a.As(a.react))
	on.Delete("/api/activities/{id}/reactions/{emoji}", a.As(a.unreact))
	on.Get("/api/records/{object}/{id}/audiences", a.As(a.audiences))
	on.Get("/api/names", a.As(a.names))
	on.Post("/api/rich", a.As(a.rich))
	on.Get("/api/records/{object}/{id}/timeline", a.As(a.timeline))
	on.Post("/api/records/{object}/{id}/history/{change}/undo", a.As(a.undo))
	on.Get("/api/notifications", a.As(a.bell))
	on.Get("/api/notifications/count", a.As(a.unread))
	on.Post("/api/notifications/read", a.As(a.read))
	on.Post("/api/notifications/{id}/read", a.As(a.read))
	on.Get("/api/records/{object}/{id}/followers", a.As(a.followers))
	on.Get("/api/records/{object}/{id}/readers", a.As(a.readers))
	on.Get("/api/records/{object}/{id}/files", a.As(a.files))
	on.Post("/api/records/{object}/{id}/files", a.As(a.addFile))
	on.Get("/api/records/{object}/{id}/files.zip", a.Stream(a.allFiles))
	on.Post("/api/records/{object}/{id}/uploads", a.As(a.startUpload))
	on.Get("/api/uploads/{id}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return a.E.Upload(r.Context(), v, r.PathValue("id"))
	}))
	on.Put("/api/uploads/{id}", a.As(a.addPiece))
	on.Delete("/api/uploads/{id}", a.As(func(v *engine.Viewer, r *http.Request) (any, error) {
		return nil, a.E.DropUpload(r.Context(), v, r.PathValue("id"))
	}))
	on.Get("/api/files/{id}", a.Stream(a.Download))
	on.Get("/api/files/{id}/small", a.Stream(a.Small))
	on.Delete("/api/files/{id}", a.As(a.removeFile))
	on.Get("/api/records/{object}/{id}/tags", a.As(a.tags))
	on.Post("/api/records/{object}/{id}/tags", a.As(a.tag))
	on.Delete("/api/records/{object}/{id}/tags/{name}", a.As(a.untag))
	on.Get("/api/tags", a.As(a.tagNames))
	on.Get("/api/setup/storage", a.As(a.storage))
	a.timelineTools(on)
}

func (a *App) note(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		engine.Note
		AlsoOn []int64 `json:"also_on"`
	}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	if err := a.E.IsRecord(r.Context(), v, r.PathValue("object"), ID(r)); err != nil {
		return nil, err
	}
	in.Records = append([]int64{ID(r)}, in.AlsoOn...)
	made, err := a.E.WriteNote(r.Context(), v, in.Note)
	return map[string]int64{"id": made}, err
}

func (a *App) changeActivity(v *engine.Viewer, r *http.Request) (any, error) {
	var in engine.Edit
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	return nil, a.E.ChangeActivity(r.Context(), v, ID(r), in)
}

func (a *App) react(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Emoji string `json:"emoji"`
	}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	return nil, a.E.React(r.Context(), v, ID(r), in.Emoji, true)
}

func (a *App) unreact(v *engine.Viewer, r *http.Request) (any, error) {
	emoji, err := url.PathUnescape(r.PathValue("emoji"))
	if err != nil {
		return nil, engine.Refusing(http.StatusBadRequest, i18n.T("talk.emoji", "React with one emoji."))
	}
	return nil, a.E.React(r.Context(), v, ID(r), emoji, false)
}

func (a *App) audiences(v *engine.Viewer, r *http.Request) (any, error) {
	return a.E.Audiences(r.Context(), v, r.PathValue("object"), ID(r))
}

func (a *App) names(v *engine.Viewer, r *http.Request) (any, error) {
	return a.E.Names(r.Context(), v, Several(r, "of"))
}

func (a *App) rich(_ *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Markdown string `json:"markdown"`
	}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	doc, err := rich.Sent(in.Markdown)
	if err != nil {
		return nil, engine.Refusing(http.StatusBadRequest, i18n.T("talk.not_a_document", "These words can't be read: {why}.", "why", err.Error()))
	}
	return doc, nil
}

func (a *App) deleteActivity(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.E.DeleteActivity(r.Context(), v, ID(r))
}

func (a *App) binnedActivities(v *engine.Viewer, r *http.Request) (any, error) {
	return a.E.BinnedActivities(r.Context(), v)
}

func (a *App) restoreActivity(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.E.RestoreActivity(r.Context(), v, ID(r))
}

func (a *App) timeline(v *engine.Viewer, r *http.Request) (any, error) {
	in := r.URL.Query()
	limit, _ := strconv.Atoi(in.Get("limit"))
	return a.E.TimelineOf(r.Context(), v, r.PathValue("object"), ID(r), Several(r, "kind"), in.Get("after"), limit, in.Get("own") == "true")
}

func (a *App) undo(v *engine.Viewer, r *http.Request) (any, error) {
	change, _ := strconv.ParseInt(r.PathValue("change"), 10, 64)
	if err := a.E.Undo(r.Context(), v, r.PathValue("object"), ID(r), change); err != nil {
		return nil, err
	}
	return a.E.Get(r.Context(), v, r.PathValue("object"), ID(r), nil)
}

func (a *App) bell(v *engine.Viewer, r *http.Request) (any, error) {
	in := r.URL.Query()
	limit, _ := strconv.Atoi(in.Get("limit"))
	notices, err := a.E.Rang(r.Context(), v, engine.Rung{Part: in.Get("part"), Unread: in.Get("unread") != "", Before: asked(r, "before"), Limit: limit})
	if err != nil {
		return nil, err
	}
	n, apart, err := a.waiting(r.Context(), v)
	return map[string]any{"notifications": notices, "unread": n, "apart": apart}, err
}

// waiting is how many notices someone has not read: those for them, and those the bell keeps apart.
func (a *App) waiting(ctx context.Context, v *engine.Viewer) (n, apart int64, err error) {
	if n, err = a.E.Unread(ctx, v); err == nil {
		apart, err = a.E.UnreadApart(ctx, v)
	}
	return n - apart, apart, err
}

func (a *App) unread(v *engine.Viewer, r *http.Request) (any, error) {
	n, apart, err := a.waiting(r.Context(), v)
	return map[string]int64{"unread": n, "apart": apart}, err
}

func (a *App) read(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.E.Read(r.Context(), v, ID(r))
}

func (a *App) followers(v *engine.Viewer, r *http.Request) (any, error) {
	return a.E.Followers(r.Context(), v, r.PathValue("object"), ID(r))
}

func (a *App) readers(v *engine.Viewer, r *http.Request) (any, error) {
	return a.E.Readers(r.Context(), v, r.PathValue("object"), ID(r), r.URL.Query().Get("audience"))
}

func (a *App) files(v *engine.Viewer, r *http.Request) (any, error) {
	return a.E.Files(r.Context(), v, r.PathValue("object"), ID(r))
}

func (a *App) addFile(v *engine.Viewer, r *http.Request) (any, error) {
	add := a.E.AddFile
	if r.URL.Query().Get("draft") == "true" {
		add = a.E.DraftFile
	}
	body, picture, err := withPicture(r)
	if err != nil {
		return nil, err
	}
	return add(r.Context(), v, r.PathValue("object"), ID(r), r.URL.Query().Get("name"), body, picture)
}

// withPicture is the file a request brings: its body, or of a form the part "file", after a part "picture" that says what it shows.
func withPicture(r *http.Request) (io.Reader, *engine.Picture, error) {
	parts, err := r.MultipartReader()
	if err != nil {
		return r.Body, nil, nil
	}
	var picture *engine.Picture
	said, err := parts.NextPart()
	if err == nil {
		err = json.NewDecoder(io.LimitReader(said, 1<<20)).Decode(&picture)
	}
	file, last := parts.NextPart()
	if err = engine.CmpErr(err, last); err != nil {
		return nil, nil, engine.Refusing(http.StatusBadRequest, i18n.T("file.form", "Send a picture’s form as two parts: picture, in JSON, then file."))
	}
	return file, picture, nil
}

// Small answers with the picture itself where it has no smaller one.
func (a *App) Small(v *engine.Viewer, w http.ResponseWriter, r *http.Request) error {
	small, f, err := a.E.Small(r.Context(), v, ID(r))
	if err != nil {
		return err
	} else if small == nil {
		return a.Download(v, w, r)
	}
	pictureHead(w, f.Type, "private, max-age=86400")
	http.ServeContent(w, r, "", time.Time{}, small)
	return nil
}

func (a *App) startUpload(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Name  string `json:"name"`
		Size  int64  `json:"total_bytes"`
		Mark  string `json:"mark"`
		Draft bool   `json:"is_draft"`

		Picture *engine.Picture `json:"picture"`
	}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	return a.E.StartUpload(r.Context(), v, r.PathValue("object"), ID(r), in.Name, in.Size, in.Mark, in.Draft, in.Picture)
}

func (a *App) addPiece(v *engine.Viewer, r *http.Request) (any, error) {
	at, err := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
	if err != nil || at < 0 {
		return nil, engine.Refusing(http.StatusBadRequest, i18n.T("import.offset", "Say where the piece starts, as ?offset= in bytes."))
	}
	return a.E.AddPiece(r.Context(), v, r.PathValue("id"), at, http.MaxBytesReader(nil, arriving{r.Body, r.Context()}, engine.UploadPiece))
}

// Only a picture, a video and a sound show in the page: nothing else is ever rendered, whatever it is called.
func (a *App) Download(v *engine.Viewer, w http.ResponseWriter, r *http.Request) error {
	f, file, err := a.E.File(r.Context(), v, ID(r))
	if err != nil {
		return err
	}
	defer file.Close()
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cache-Control", "private, no-cache")
	disposition, kind := "attachment", "application/octet-stream"
	if f.Inline || engine.Sound(f.Type) {
		disposition, kind = "inline", f.Type
	} else if f.Type == "application/pdf" && r.URL.Query().Has("look") {
		// The browser's own reader draws it apart from this app's pages, and doesn't start in a sandbox.
		disposition, kind = "inline", f.Type
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'self'")
	}
	h.Set("Content-Type", kind)
	h.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": f.Name}))
	at, _ := time.Parse(time.RFC3339, f.At)
	http.ServeContent(w, r, "", at, file)
	return nil
}

func (a *App) allFiles(v *engine.Viewer, w http.ResponseWriter, r *http.Request) error {
	files, err := a.E.Files(r.Context(), v, r.PathValue("object"), ID(r))
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": fmt.Sprint(r.PathValue("object"), "-", ID(r), ".zip")}))
	z, named := zip.NewWriter(w), map[string]int{}
	for _, one := range files {
		_, file, err := a.E.File(r.Context(), v, one.ID)
		if err != nil {
			return err
		}
		name, ending := one.Name, path.Ext(one.Name)
		if n := named[name]; n > 0 {
			name = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ending), n, ending)
		}
		named[one.Name]++
		at, _ := time.Parse(time.RFC3339, one.At)
		to, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: at})
		if err == nil {
			_, err = io.Copy(to, file)
		}
		file.Close()
		if err != nil {
			return err
		}
	}
	return z.Close()
}

func (a *App) removeFile(v *engine.Viewer, r *http.Request) (any, error) {
	return nil, a.E.RemoveFile(r.Context(), v, ID(r))
}

func (a *App) tags(v *engine.Viewer, r *http.Request) (any, error) {
	return a.E.Tags(r.Context(), v, r.PathValue("object"), ID(r))
}

func (a *App) tag(v *engine.Viewer, r *http.Request) (any, error) {
	var in struct {
		Name string `json:"name"`
	}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	if err := a.E.Tag(r.Context(), v, r.PathValue("object"), ID(r), in.Name); err != nil {
		return nil, err
	}
	return a.E.Tags(r.Context(), v, r.PathValue("object"), ID(r))
}

func (a *App) untag(v *engine.Viewer, r *http.Request) (any, error) {
	if err := a.E.Untag(r.Context(), v, r.PathValue("object"), ID(r), r.PathValue("name")); err != nil {
		return nil, err
	}
	return a.E.Tags(r.Context(), v, r.PathValue("object"), ID(r))
}

func (a *App) tagNames(v *engine.Viewer, r *http.Request) (any, error) {
	return a.E.TagNames(r.Context(), v, r.URL.Query().Get("q"))
}

func (a *App) storage(v *engine.Viewer, r *http.Request) (any, error) {
	return a.E.Storage(r.Context(), v)
}

const Mentioning = "[@Ana](mention:12) names the colleague whose number is 12 and tells them, [@Billing](mention:team-3) a team"

func (a *App) timelineTools(on shared) {
	on.Tool("POST /api/records/{object}/{id}/activities", kit.Tool{Name: "add_note", Title: "Write a note on a record",
		Description: "Writes a note on a record's timeline, as the person, and on also_on too. mentions are colleagues to tell, who must be able to read the record. Answers its id.",
		Input: Args(Object, Record, "body string: what it says, as Markdown; "+Mentioning, "subject? string: a line that says what it is",
			"also_on? integers: ids of other records to put it on as well", "mentions? integers: colleagues' numbers (owner_id values) to tell of it",
			"audience? string: keep it to some of those who read the record: a key from list_audiences",
			"answers? integer: the id of the note it replies to, from timeline: it stands under that one, and whoever reads that one reads it")})
	on.Tool("GET /api/records/{object}/{id}/audiences", kit.Tool{Name: "list_audiences", Title: "Who a note may be kept to",
		Description: "The groups of people the person is in that a note on this record may be kept to, each with its key and name. Empty: everyone who reads the record reads its notes.",
		Input:       Args(Object, Record)})
	on.Tool("GET /api/notifications", kit.Tool{Name: "list_notifications", Title: "Read the person's notifications",
		Description: "What the person was told in the bell, newest first: each with its id, its kind, the record it is about, who did it, when, and read_at once it is read. unread is how many wait for them, " +
			"and apart how many wait of what they only follow. It changes nothing.",
		Input: Args("part? string: direct, what is for them, or apart, what they only follow; both without it", "unread? string: yes for those not read yet alone", "before? integer: a notification's id, for the ones before it", "limit? integer: how many, 100 at most")})
	on.Tool("POST /api/notifications/{id}/read", kit.Tool{Name: "mark_read", Title: "Mark a notification read",
		Description: "Marks one of the person's own notifications read, or every one.", Input: Args("id integer: the notification's id, from list_notifications, or 0 for every one")})
	on.Tool("POST /api/activities/{id}/reactions", kit.Tool{Name: "react", Title: "React to a note",
		Description: "Puts one emoji on a note as the person.", Input: Args("id integer: the activity's id, from timeline", "emoji string: one emoji, like 👍")})
	on.Tool("DELETE /api/activities/{id}/reactions/{emoji}", kit.Tool{Name: "remove_reaction", Title: "Take back a reaction",
		Description: "Takes the person's own emoji off a note.", Input: Args("id integer: the activity's id, from timeline", "emoji string: the emoji to take off")})
	on.Tool("PATCH /api/activities/{id}", kit.Tool{Name: "change_activity", Title: "Change a note",
		Description: "Changes the words of a note or of anything else logged by hand: its subject or what was said. Only whoever wrote it may, or an Admin. " +
			"Ask the person first.",
		Input: Args("id integer: the activity's id, from timeline", "subject? string: the line that says what it was", "body? string: what was said, as Markdown", "audience? string: whom it is kept to: a key from list_audiences, or empty for everyone who reads the record")})
	on.Tool("DELETE /api/activities/{id}", kit.Tool{Name: "delete_activity", Title: "Delete a note",
		Description: "Moves a note, or anything else logged by hand, to the Recycle Bin, where restore_activity brings it back for 30 days. Replies to it stay. Only whoever wrote it " +
			"may, or an Admin. Ask the person first.",
		Input: Args("id integer: the activity's id, from timeline")})
	on.Tool("GET /api/activities/bin", kit.Tool{Name: "list_activity_bin", Title: "List deleted notes",
		Description: "The notes and other things logged by hand in the Recycle Bin that the person wrote or deleted (an Admin's: all of them), newest first: each with its id, " +
			"kind, first words, when it went and who deleted it, and the record it was on where the person may read that. These ids are not records': restore them " +
			"with restore_activity, never restore_record.",
		Input: Args()})
	on.Tool("POST /api/activities/{id}/restore", kit.Tool{Name: "restore_activity", Title: "Restore a note",
		Description: "Puts a deleted note back on the timelines it was on, as it was.", Input: Args("id integer: its id, from list_activity_bin")})
	on.Tool("GET /api/records/{object}/{id}/timeline", kit.Tool{Name: "timeline", Title: "Read a record's timeline",
		Description: "What was said and done on a record, and what is next: next is what is to come; past is " +
			"newest first: what was said, and changes to its fields with who made them and through which agent. What came through a record under it names that record (via), and is left out when own is true. Each entry has its kind and at; body is Markdown. A note has the replies to it, oldest first; is_gone says it was deleted, and they stay. " +
			"For more, pass after from the answer before.",
		Input: Args(Object, Record, "kind? strings: only these kinds, as entries name theirs: note, change",
			"own? boolean: the record's own only, without what came through the records under it",
			"after? string: the after of the answer before, for the next page", "limit? integer: how many, 50 unless set and 100 at most")})
}
