package app

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/llocal-app/crm/base/engine"
)

func TestADraftIsItsWritersAlone(t *testing.T) {
	h := newHarbor(t, func(*engine.Engine) {}, func(a *App) { a.Setting(EnterSends) })
	var told []engine.Event
	h.E.Changed = func(all ...engine.Event) { told = append(told, all...) }
	doc := func(words string) string {
		return fmt.Sprintf(`{"type":"doc","content":[{"type":"paragraph","content":[{"type":"text","text":%q,"marks":[{"type":"strong"}]}]}]}`, words)
	}
	put := func(who person, place, doc string) int {
		status, _ := h.try(who, "", "PUT", "/api/drafts/"+place, nil, json.RawMessage(`{"doc": `+doc+`, "files": [{"file": 7, "name": "a.png", "shown": true}]}`))
		return status
	}
	reads := func(who person) string {
		_, said := h.try(who, "", "GET", "/api/drafts", nil, nil)
		var all []draft
		json.Unmarshal([]byte(said), &all)
		out := ""
		for _, d := range all {
			out += fmt.Sprintf("%s %s %v;", d.Place, d.Doc, d.Files)
		}
		return out
	}
	kept := func(place, words string) string { return fmt.Sprintf("%s %s [{7 a.png true}];", place, doc(words)) }
	for _, x := range []struct {
		does          string
		status, wants int
	}{
		{"kept", put(bo, "channel:1", doc("To Cal")), 204},
		{"written over", put(bo, "channel:1", doc("To Cal, later")), 204},
		{"another's, at the same place", put(cal, "channel:1", doc("To Bo")), 204},
		{"not a document", put(bo, "channel:2", `{"type":"doc","content":[{"type":"script"}]}`), 400},
		{"not a place", put(bo, "channel%2F2", doc("x")), 400},
		{"as a role, by an Admin", put(ada, "channel:1?as_role=viewer", doc("x")), 400},
	} {
		if x.status != x.wants {
			t.Errorf("%s: %d, not %d", x.does, x.status, x.wants)
		}
	}
	same := func(who person, want string) {
		t.Helper()
		if got := reads(who); got != want {
			t.Errorf("%s reads %s, not %s", who.name, got, want)
		}
	}
	same(bo, kept("channel:1", "To Cal, later"))
	same(cal, kept("channel:1", "To Bo"))
	same(ada, "")
	h.ask(bo, "DELETE", "/api/drafts/channel:1", nil)
	same(bo, "")
	same(cal, kept("channel:1", "To Bo"))
	for i, whose := range []int64{2, 2, 3, 2} {
		if told[i].Object != "draft" || told[i].ID != whose || told[i].Say != nil || h.E.Sees(t.Context(), &engine.Viewer{ID: 1, Admin: true}, told[i]) || !h.E.Sees(t.Context(), &engine.Viewer{ID: whose}, told[i]) {
			t.Errorf("of change %d are told %v", i, told[i])
		}
	}
	if set := h.ask(bo, "PATCH", "/api/me/settings", map[string]any{"enter_sends": false}); set["enter_sends"] != false || h.ask(cal, "GET", "/api/me/settings", nil)["enter_sends"] != true {
		t.Error("which key sends is not each person's own")
	}
}
