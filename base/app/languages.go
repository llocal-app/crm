package app

import (
	"database/sql"
	"log"
	"net/http"

	"github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/i18n"
)

// lang is the language a person reads the CRM in: their own choice, else their browser's
// where the company offers it, else the company's. A customer (v nil) has no choice of their own.
func (a *App) Lang(r *http.Request, v *engine.Viewer) string {
	lang, _ := a.language(r, v)
	return lang
}

// language is lang, and whether it is the person's own choice.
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

// me is who is asking, as the screens need to know them.
type me struct {
	ID    int64    `json:"id"`
	Name  string   `json:"name"`
	Roles []string `json:"roles"`
	Teams []int64  `json:"teams"`
	Admin bool     `json:"is_admin"`
	// Language is the one the person reads the CRM in, and Chosen whether they chose it.
	Language string `json:"language"`
	Chosen   bool   `json:"language_chosen"`
	// Home is the app they open in until they use another: their setting, else the one their role works in.
	Home string `json:"home_app"`
	// QueueTeam is the team whose cases their queue shows; nil: every team.
	QueueTeam *int64 `json:"queue_team_id"`
}
