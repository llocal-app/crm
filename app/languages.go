package app

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"net/url"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/i18n"
)

// lang is the language a person reads the CRM in: their own choice, else their browser's
// where the company offers it, else the company's. A customer (v nil) has no choice of their own.
func (a *api) lang(r *http.Request, v *base.Viewer) string {
	lang, _ := a.language(r, v)
	return lang
}

// language is lang, and whether it is the person's own choice.
func (a *api) language(r *http.Request, v *base.Viewer) (string, bool) {
	var choice sql.NullString
	if v != nil && v.ID != 0 {
		if err := a.people.db.QueryRowContext(r.Context(), `SELECT language FROM user_setting WHERE user_id = ?`, v.ID).Scan(&choice); err != nil && err != sql.ErrNoRows {
			log.Printf("language of %d: %v", v.ID, err)
		}
	}
	co := a.e.Catalog().Company
	lang := i18n.Pick(choice.String, r.Header.Get("Accept-Language"), co.Languages, co.Language)
	return lang, lang == choice.String
}

// say writes a refusal in the reader's language. Where it was written as a message, X-Said
// carries its pattern in that language and its values, so the screen formats a date, a number
// or an amount in it its own way.
func (a *api) say(w http.ResponseWriter, r *http.Request, v *base.Viewer, refusal *base.Error) string {
	lang := a.lang(r, v)
	if refusal.Msg != nil {
		said, _ := json.Marshal(map[string]any{"pattern": refusal.Msg.Pattern(lang), "args": refusal.Msg.Args})
		w.Header().Set("X-Said", url.QueryEscape(string(said)))
	}
	return refusal.In(lang)
}
