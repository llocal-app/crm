package app

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/llocal-app/crm/base/engine"
	"github.com/llocal-app/crm/base/i18n"

	"llocal.app/kit"
)

// An agent is refused an answer over 32 KB. This is as much of one as goes out, with room for what is added to it.
const takes = 30 << 10

// lengthy lets a reading tool with nothing to narrow it by be read a piece at a time.
func (a *App) lengthy(route string, t kit.Tool) kit.Tool {
	given, _ := t.Input.(json.RawMessage)
	args := schema{}
	json.Unmarshal(given, &args)
	if !strings.HasPrefix(route, "GET ") || len(args.Properties) > len(args.Required) {
		return t
	}
	a.long[route] = true
	t.Input = Args("rest? string: where an answer too long to give whole says rest, one of those, to read on from there")
	if given != nil {
		t.Input = joined(given, t.Input.(json.RawMessage))
	}
	return t
}

// shortened takes from an answer that is too long the ends of its longest lists, and says in rest where each goes on, like issues:40.
func shortened(out any, from string) (any, error) {
	raw, err := json.Marshal(out)
	if err != nil || len(raw) <= takes && from == "" {
		return out, err
	}
	parts, lists := map[string]json.RawMessage{}, map[string][]json.RawMessage{}
	if json.Unmarshal(raw, &parts) != nil {
		parts["answer"] = raw
	}
	for name, part := range parts {
		var list []json.RawMessage
		if json.Unmarshal(part, &list) == nil && list != nil {
			lists[name] = list
			delete(parts, name)
		}
	}
	name, at, _ := strings.Cut(from, ":")
	begins, _ := strconv.Atoi(at)
	if from != "" {
		if begins < 1 || begins >= len(lists[name]) {
			return nil, engine.Refusing(http.StatusBadRequest, i18n.T("agent.rest", "rest is one that an answer of this tool gave, as it gave it."))
		}
		parts, lists = map[string]json.RawMessage{}, map[string][]json.RawMessage{name: lists[name][begins:]}
	}
	stops := map[string]int{}
	for {
		size, longest, most := 0, "", 0
		for _, part := range parts {
			size += len(part)
		}
		for name, list := range lists {
			long := 0
			for _, one := range list {
				long += len(one) + 1
			}
			if size += long; long > most && len(list) > 1 {
				longest, most = name, long
			}
		}
		if size <= takes || most == 0 {
			break
		}
		lists[longest] = lists[longest][:len(lists[longest])-1]
		stops[longest] = begins + len(lists[longest])
	}
	rest := []string{}
	for name, list := range lists {
		if stops[name] > 0 {
			rest = append(rest, name+":"+strconv.Itoa(stops[name]))
		}
		parts[name], _ = json.Marshal(list)
	}
	if slices.Sort(rest); len(rest) > 0 {
		parts["rest"], _ = json.Marshal(rest)
	}
	return parts, nil
}
