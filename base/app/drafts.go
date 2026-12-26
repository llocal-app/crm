package app

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"regexp"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/base/rich"
)

type draft struct {
	Place string          `json:"place"`
	Doc   json.RawMessage `json:"doc"`
	Files []draftFile     `json:"files"`
	At    string          `json:"changed_at"`
}

type draftFile struct {
	File  int64  `json:"file"`
	Name  string `json:"name"`
	Shown bool   `json:"shown"`
}

func (a *App) draftRoutes(on shared) {
	on.Get("/api/drafts", a.As(a.myDrafts))
	on.Put("/api/drafts/{place}", a.As(a.keepDraft))
	on.Delete("/api/drafts/{place}", a.As(a.dropDraft))
}

func (a *App) myDrafts(v *engine.Viewer, r *http.Request) (any, error) {
	out := []draft{}
	return out, engine.Each(r.Context(), a.DB, `SELECT place, doc, files, changed_at FROM draft WHERE user_id = ? ORDER BY changed_at DESC, place`, []any{v.Self()}, func(rows *sql.Rows) error {
		var d draft
		var doc, files string
		if err := rows.Scan(&d.Place, &doc, &files, &d.At); err != nil {
			return err
		}
		d.Doc = json.RawMessage(doc)
		out = append(out, d)
		return json.Unmarshal([]byte(files), &out[len(out)-1].Files)
	})
}

var draftPlace = regexp.MustCompile(`^[a-z0-9][a-z0-9:._-]{0,99}$`)

// It is kept as the page sent it, so that the page knows it for its own when it comes back.
func (a *App) keepDraft(v *engine.Viewer, r *http.Request) (any, error) {
	in := draft{Files: []draftFile{}}
	if err := Sent(r, &in); err != nil {
		return nil, err
	}
	if v.Self() == 0 {
		return nil, engine.Refusing(http.StatusForbidden, i18n.T("draft.whose", "A draft is a person’s own."))
	}
	if !draftPlace.MatchString(r.PathValue("place")) {
		return nil, engine.RefusingOn("place", i18n.T("draft.place", "A draft’s place is a short name, like channel:12."))
	}
	if _, err := rich.Read(in.Doc); err != nil {
		return nil, engine.RefusingOn("doc", i18n.T("talk.not_a_document", "These words can't be read: {why}.", "why", err.Error()))
	}
	files, _ := json.Marshal(in.Files)
	_, err := a.DB.ExecContext(r.Context(), `INSERT INTO draft (user_id, place, doc, files, changed_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT DO UPDATE SET doc = excluded.doc, files = excluded.files, changed_at = excluded.changed_at`, v.Self(), r.PathValue("place"), string(in.Doc), string(files), a.E.Stamp())
	return a.drafted(v, err)
}

func (a *App) dropDraft(v *engine.Viewer, r *http.Request) (any, error) {
	_, err := a.DB.ExecContext(r.Context(), `DELETE FROM draft WHERE user_id = ? AND place = ?`, v.Self(), r.PathValue("place"))
	return a.drafted(v, err)
}

func (a *App) drafted(v *engine.Viewer, err error) (any, error) {
	if err == nil {
		a.E.Changed(engine.Event{Object: "draft", ID: v.Self()})
	}
	return nil, err
}
