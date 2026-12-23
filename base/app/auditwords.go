package app

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"
)

// SettingWords are what an app's settings are called where the sheet of the audit trail says what they were and became.
func (a *App) SettingWords(words map[string]i18n.Msg) { maps.Copy(a.says, words) }

// inWords says the detail of an entry of the audit trail: each thing that changed with what it was and is, or all that it holds.
func (a *App) inWords(raw json.RawMessage, lang string) string {
	var detail map[string]any
	if json.Unmarshal(raw, &detail) != nil {
		return string(raw)
	}
	was, changed := detail["was"].(map[string]any)
	now, _ := detail["now"].(map[string]any)
	if !changed && now == nil {
		now = detail
	}
	out := []string{}
	for _, key := range slices.Sorted(maps.Keys(now)) {
		name := strings.ReplaceAll(strings.TrimSuffix(key, "__c"), "_", " ")
		name = strings.ToUpper(name[:1]) + name[1:]
		if m, ok := a.says[key]; ok {
			name = m.In(lang)
		}
		switch before, after := inPlain(was[key], lang), inPlain(now[key], lang); {
		case !changed:
			out = append(out, name+": "+after)
		case before != after:
			out = append(out, name+": "+before+" > "+after)
		}
	}
	return strings.Join(out, "; ")
}

func inPlain(v any, lang string) string {
	switch v := v.(type) {
	case string:
		if v != "" {
			return v
		}
	case bool:
		if v {
			return i18n.T("audit.yes", "yes").In(lang)
		}
		return i18n.T("audit.no", "no").In(lang)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case map[string]any:
		for _, name := range []string{"label", "name", "value"} {
			if said := engine.Str(v[name]); said != "" {
				return said
			}
		}
		return i18n.T("audit.set", "{n} set", "n", len(v)).In(lang)
	case []any:
		names := make([]string, len(v))
		for i, one := range v {
			names[i] = inPlain(one, lang)
		}
		if len(names) > 0 {
			return strings.Join(names, ", ")
		}
	}
	return i18n.T("audit.nothing", "nothing").In(lang)
}
