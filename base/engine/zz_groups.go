package engine

import (
	"strings"

	"github.com/llocal-app/crm/base/i18n"
)

func nested(op string) (holds, related bool) {
	switch word, _, _ := strings.Cut(op, " "); word {
	case "and", "or", "not":
		return true, false
	case "some", "all", "none", "count":
		return true, true
	}
	return false, false
}

func (f Filter) within() ([]Filter, error) {
	switch list := f.Value.(type) {
	case []Filter:
		return list, nil
	case []any:
		out := make([]Filter, len(list))
		for i, one := range list {
			m, ok := one.(map[string]any)
			if !ok {
				return nil, Refusing(400, i18n.T("query.group", `"{op}" takes a list of filters.`, "op", f.Op))
			}
			out[i] = Filter{Str(m["field"]), Str(m["op"]), m["value"]}
		}
		return out, nil
	}
	return nil, Refusing(400, i18n.T("query.group", `"{op}" takes a list of filters.`, "op", f.Op))
}
