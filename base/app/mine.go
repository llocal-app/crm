package app

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"

	"llocal.app/kit"
)

type Setting struct {
	Name  string
	Start func(*engine.Viewer) any
	Keep  func(json.RawMessage) (any, *i18n.Msg)
	Show  func(kept any) any
}

func (a *App) Setting(s Setting) { a.settings = append(a.settings, s) }

func Read[T any](raw json.RawMessage) (v T, ok bool) {
	return v, json.Unmarshal(raw, &v) == nil
}

func bad(m i18n.Msg) (any, *i18n.Msg) { return nil, &m }

// EnterSends is for an app whose people write a line at a time: whether Enter sends it, or starts another line.
var EnterSends = Setting{Name: "enter_sends", Start: func(*engine.Viewer) any { return int64(1) }, Show: func(kept any) any { return kept == int64(1) },
	Keep: func(raw json.RawMessage) (any, *i18n.Msg) {
		sends, ok := Read[bool](raw)
		if !ok {
			return bad(i18n.T("me.enter_sends", "Enter sends what you write, true, or starts a new line, false."))
		}
		return map[bool]int64{false: 0, true: 1}[sends], nil
	}}

func (a *App) mySettings() []Setting {
	return append([]Setting{
		{Name: "is_away", Start: func(*engine.Viewer) any { return int64(0) }, Show: func(kept any) any { return kept == int64(1) },
			Keep: func(raw json.RawMessage) (any, *i18n.Msg) {
				away, ok := Read[bool](raw)
				if !ok {
					return bad(i18n.T("me.away", "Away is true or false."))
				}
				return map[bool]int64{true: 1}[away], nil
			}},
		{Name: "time_zone", Keep: func(raw json.RawMessage) (any, *i18n.Msg) {
			zone, ok := Read[*string](raw)
			if ok && zone == nil {
				return nil, nil
			}
			if ok = ok && *zone != "" && *zone != "Local"; ok {
				_, err := time.LoadLocation(*zone)
				ok = err == nil
			}
			if !ok {
				return bad(i18n.T("me.zone", "A time zone is a name like America/Denver, or null for the company's."))
			}
			return *zone, nil
		}},
		{Name: "signature", Start: func(*engine.Viewer) any { return "" }, Keep: func(raw json.RawMessage) (any, *i18n.Msg) {
			signature, ok := Read[string](raw)
			if !ok {
				return bad(i18n.T("me.signature", "A signature is text."))
			}
			if len(signature) > 4000 {
				return bad(i18n.T("me.signature_long", "A signature is 4,000 characters at most."))
			}
			return signature, nil
		}},
		{Name: "notify", Start: func(*engine.Viewer) any { return "{}" }, Show: func(kept any) any { return json.RawMessage(kept.(string)) },
			Keep: func(raw json.RawMessage) (any, *i18n.Msg) {
				notify, ok := Read[map[string]string](raw)
				for kind, how := range notify {
					ok = ok && kind != "" && slices.Contains([]string{"bell", "mail", "both", "off"}, how)
				}
				if !ok {
					return bad(i18n.T("me.notify", "What you are told about is each kind of notice with bell, mail, both or off: {example}.", "example", `{"mention": "both"}`))
				}
				kept, _ := json.Marshal(notify)
				return string(kept), nil
			}},
		{Name: "home_app", Start: func(v *engine.Viewer) any { return a.Home(v) }, Keep: func(raw json.RawMessage) (any, *i18n.Msg) {
			home, _ := Read[string](raw)
			homes := a.homes()
			if !slices.Contains(homes, home) {
				return bad(i18n.T("me.home", "Home is one of: {homes}.", "homes", strings.Join(homes, ", ")))
			}
			return home, nil
		}},
		{Name: "language", Keep: func(raw json.RawMessage) (any, *i18n.Msg) {
			language, ok := Read[*string](raw)
			if ok && language == nil {
				return nil, nil
			}
			if !ok || !slices.Contains(append([]string{i18n.Pseudo, i18n.Mirror}, a.E.Catalog().Company.Languages...), *language) {
				return bad(i18n.T("me.language", "A language is one the company offers, like en, or null for your browser's."))
			}
			return *language, nil
		}},
		{Name: "csv_separator", Keep: func(raw json.RawMessage) (any, *i18n.Msg) {
			mark, ok := Read[*string](raw)
			if ok && mark == nil {
				return nil, nil
			}
			if !ok || *mark != "," && *mark != ";" {
				return bad(i18n.T("me.csv_separator", "CSV files are split by , or ; or null for what your language's spreadsheets expect."))
			}
			return *mark, nil
		}},
		{Name: "look", Keep: func(raw json.RawMessage) (any, *i18n.Msg) {
			look, ok := Read[*string](raw)
			if ok && look == nil {
				return nil, nil
			}
			if !ok || *look != "light" && *look != "dark" {
				return bad(i18n.T("me.look", "The theme is light or dark, or null for as your device says."))
			}
			return *look, nil
		}},
		{Name: "emoji", Start: func(*engine.Viewer) any { return "{}" }, Show: func(kept any) any { return json.RawMessage(kept.(string)) }, Keep: keepEmoji},
	}, a.settings...)
}

func names(settings []Setting) []string {
	out := make([]string, len(settings))
	for i, s := range settings {
		out[i] = s.Name
	}
	return out
}

func (a *App) keptOf(ctx context.Context, v *engine.Viewer, all []Setting) ([]any, error) {
	kept, into := make([]any, len(all)), make([]any, len(all))
	for i, s := range all {
		if s.Start != nil {
			kept[i] = s.Start(v)
		}
		into[i] = &kept[i]
	}
	err := a.DB.QueryRowContext(ctx, `SELECT `+strings.Join(names(all), ", ")+` FROM user_setting WHERE user_id = ?`, v.ID).Scan(into...)
	for i, s := range all {
		if kept[i] == "" {
			kept[i] = s.Start(v)
		}
	}
	return kept, engine.Ignore(err, sql.ErrNoRows)
}

func shown(all []Setting, kept []any) map[string]any {
	out := map[string]any{}
	for i, s := range all {
		if out[s.Name] = kept[i]; s.Show != nil {
			out[s.Name] = s.Show(kept[i])
		}
	}
	return out
}

func (a *App) mine(ctx context.Context, v *engine.Viewer) (map[string]any, error) {
	all := a.mySettings()
	kept, err := a.keptOf(ctx, v, all)
	return shown(all, kept), err
}

func (a *App) myRoutes(on shared) {
	on.Get("/api/me/settings", a.As(func(v *engine.Viewer, r *http.Request) (any, error) { return a.mine(r.Context(), v) }))
	on.Patch("/api/me/settings", a.As(a.changeMine))
	on.Tool("GET /api/me/settings", kit.Tool{Name: "read_my_settings", Title: "Read your own settings",
		Description: "The person's own settings: whether they are away (skipped when work is handed round their team), their time zone, their signature, what they are told about and how and their home app."})
	on.Tool("PATCH /api/me/settings", kit.Tool{Name: "change_my_settings", Title: "Change your own settings",
		Description: "Changes the person's own settings given, and nobody else's. Ask the person first.",
		Input: Args("is_away? boolean", "time_zone? string: like America/Denver; null for the company's", "signature? string",
			`notify? object: for each kind of notice, bell, mail, both or off, like {"mention": "both"}`, "home_app? string: {homes}", "csv_separator? string: , or ; between the cells of the CSV files they take out; null for their language's own", "look? string: light or dark; null for as their device says")})
}

func (a *App) changeMine(v *engine.Viewer, r *http.Request) (any, error) {
	if v.ID == 0 {
		return nil, engine.Refusing(http.StatusForbidden, i18n.T("me.first", "Open {app} once yourself before you set your own settings."))
	}
	raw := map[string]json.RawMessage{}
	if err := Sent(r, &raw); err != nil {
		return nil, err
	}
	all := a.mySettings()
	kept, err := a.keptOf(r.Context(), v, all)
	if err != nil {
		return nil, err
	}
	var problems []engine.FieldError
	for key, value := range raw {
		i := slices.IndexFunc(all, func(s Setting) bool { return s.Name == key })
		if i < 0 {
			problems = append(problems, engine.Wrong(key, i18n.T("me.none", "{name} is not a setting of yours. They are {names}.", "name", key, "names", strings.Join(names(all), ", "))))
			continue
		}
		to, bad := all[i].Keep(value)
		if bad != nil {
			problems = append(problems, engine.Wrong(key, *bad))
			continue
		}
		kept[i] = to
	}
	if len(problems) > 0 {
		slices.SortFunc(problems, func(x, y engine.FieldError) int { return cmp.Compare(x.Field, y.Field) })
		return nil, &engine.Error{Status: http.StatusBadRequest, Fields: problems}
	}
	columns := append(names(all), "updated_at", "user_id")
	set := make([]string, len(columns))
	for i, c := range columns {
		set[i] = c + " = excluded." + c
	}
	_, err = a.DB.ExecContext(r.Context(), `INSERT INTO user_setting (`+strings.Join(columns, ", ")+`) VALUES (?`+strings.Repeat(", ?", len(columns)-1)+`)
		ON CONFLICT (user_id) DO UPDATE SET `+strings.Join(set, ", "), append(kept, a.E.Stamp(), v.ID)...)
	return shown(all, kept), err
}
