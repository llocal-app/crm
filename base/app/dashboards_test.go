package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/llocal-app/crm/base/engine"
)

func TestTwoChangeOneDashboard(t *testing.T) {
	h := newHarbor(t, func(*engine.Engine) {}, func(*App) {})
	note := func(title string) map[string]any {
		return map[string]any{"kind": "note", "settings": map[string]any{"text": title}, "title": title, "width": 1, "height": 1}
	}
	board := h.ask(ada, "POST", "/api/dashboards", map[string]any{"name": "Harbor", "tiles": []any{note("Tides"), note("Crew"), note("Fuel")}})
	path, had := fmt.Sprint("/api/dashboards/", board["id"]), []any{}
	for _, tile := range board["tiles"].([]any) {
		had = append(had, tile.(map[string]any)["id"])
	}
	left := func(i int) map[string]any { return map[string]any{"id": had[i]} }
	renamed := note("Crew list")
	renamed["id"] = had[1]
	for _, x := range []struct {
		what string
		sent map[string]any
		want string
	}{
		{"one renames a tile and the dashboard, takes one off and adds one", map[string]any{"name": "Harbour", "had": had, "tiles": []any{left(0), renamed, note("Slips")}}, "Harbour: Tides, Crew list, Slips"},
		{"another began before that, moves them and adds one", map[string]any{"had": had, "tiles": []any{left(2), left(1), left(0), note("Weather")}}, "Harbour: Crew list, Tides, Weather, Slips"},
		{"an agent says what is on it, whole", map[string]any{"name": "Harbor", "tiles": []any{note("Tides")}}, "Harbor: Tides"},
	} {
		now := h.ask(ada, "PUT", path, x.sent)
		var titles []string
		for _, tile := range now["tiles"].([]any) {
			titles = append(titles, tile.(map[string]any)["title"].(string))
		}
		if got := fmt.Sprint(now["name"], ": ", strings.Join(titles, ", ")); got != x.want {
			t.Errorf("%s: %s; want %s", x.what, got, x.want)
		}
	}
	if status, said := h.try(ada, "", "PUT", path, nil, map[string]any{"name": " ", "tiles": []any{}}); status != 400 {
		t.Errorf("a dashboard with no name: %d %s", status, said)
	}
	if status, _ := h.try(ada, "", "POST", path+"/tiles", nil, map[string]any{"id": json.Number("1"), "kind": "note", "settings": map[string]any{"text": "Fuel"}}); status >= 300 {
		t.Errorf("a tile added with a number of its own: %d", status)
	}
}
