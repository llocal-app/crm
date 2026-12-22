package app

import (
	"database/sql"
	"log"
	"net/http"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

func (a *App) Lang(r *http.Request, v *engine.Viewer) string {
	lang, _ := a.language(r, v)
	return lang
}

func (a *App) language(r *http.Request, v *engine.Viewer) (string, bool) {
	var choice sql.NullString
	if v != nil && v.ID != 0 {
		if err := a.DB.QueryRowContext(r.Context(), `SELECT language FROM user_setting WHERE user_id = ?`, v.ID).Scan(&choice); err != nil && err != sql.ErrNoRows {
			log.Printf("language of %d: %v", v.ID, err)
		}
	}
	co := a.E.Catalog().Company
	lang := i18n.Pick(choice.String, r.Header.Get("Accept-Language"), co.Languages, co.Language)
	return lang, lang == choice.String
}

type me struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	Roles     []string `json:"roles"`
	Teams     []int64  `json:"teams"`
	Admin     bool     `json:"is_admin"`
	Language  string   `json:"language"`
	Chosen    bool     `json:"language_chosen"`
	Home      string   `json:"home_app"`
	QueueTeam *int64   `json:"queue_team_id"`
}
