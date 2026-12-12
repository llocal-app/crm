package app

import (
	"fmt"
	"net/url"
	"os"
	"regexp"
	"runtime/debug"
	"strings"
	"testing"
)

// What the screens ask beyond the records: what the person may do with each object, whether
// they are the only one, Follow, and the names other systems use for the places.
func TestWhatTheScreensAsk(t *testing.T) {
	c := start(t)
	c.roster(ana)
	catalog := c.get(ana, "GET", "/api/catalog", nil)
	if catalog["alone"] != true {
		t.Errorf("one person has opened the CRM, and alone is %v", catalog["alone"])
	}
	for _, o := range catalog["objects"].([]any) {
		object := o.(map[string]any)
		may, ok := object["may"].(map[string]any)
		if !ok || may["create"] != true || may["change"] != true || may["delete"] != true {
			t.Errorf("%v: an Admin may %v", object["name"], object["may"])
		}
		if object["read_only"] == nil || object["hidden"] == nil || len(object["hidden"].([]any)) != 0 {
			t.Errorf("%v: read_only %v, hidden %v", object["name"], object["read_only"], object["hidden"])
		}
	}

	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme Supply"}})
	follow := fmt.Sprintf("/api/records/account/%.0f/follow", acme["id"])
	for _, step := range []struct {
		method string
		want   bool
	}{{"GET", false}, {"POST", true}, {"POST", true}, {"GET", true}, {"DELETE", false}, {"GET", false}} {
		if got := c.get(ana, step.method, follow, nil)["following"]; got != step.want {
			t.Errorf("%s follow: following is %v", step.method, got)
		}
	}
	if status, _, _ := c.ask(ana, "POST", "/api/records/account/999999/follow", nil); status != 404 {
		t.Errorf("following a record that isn't there answered %d", status)
	}

	for typed, place := range map[string]string{"validation": "Rules", "record types": "Pipelines", "role hier": "Access", "web-to-lead": "Forms", "setup audit": "Audit trail", "business hours": "Business hours", "schedules": "Business hours", "multiple sched": "Business hours", "holidays": "Business hours",
		"workflow": "Flows", "approval pro": "Approvals", "assignment": "Flows", "outbound mess": "Addresses to call", "scheduled jobs": "Work", "deleted fields": "Recycle Bin", "users": "People", "user manage": "People"} {
		found := c.get(ana, "GET", "/api/search?q="+url.QueryEscape(typed), nil)["go"].([]any)
		if len(found) == 0 || found[0].(map[string]any)["label"] != place {
			t.Errorf("%q goes to %v, not %s", typed, found, place)
		}
	}
	// A time zone is the company's and each set of business hours' own: both are found.
	if found := fmt.Sprint(c.get(ana, "GET", "/api/search?q=time+zone", nil)["go"]); !strings.Contains(found, "label:Business hours") || !strings.Contains(found, "label:Company") {
		t.Errorf("\"time zone\" goes to %s", found)
	}
	// About: the CRM's own version, and the kit it was built on as the binary knows it (the one
	// go.mod requires, never typed), for an Admin alone.
	mod, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	kit := regexp.MustCompile(`llocal\.app/kit (v\S+)`).FindSubmatch(mod)
	// A test binary of a package that is not main carries no module list, so the kit is read only where there is one.
	info, _ := debug.ReadBuildInfo()
	if built := c.get(ana, "GET", "/api/setup/about", nil); len(info.Deps) > 0 && built["kit"] != string(kit[1]) || built["version"] != Version || !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(Version) || built["built_at"] == nil {
		t.Errorf("about: %v, and go.mod requires the kit at %s", built, kit[1])
	}
	c.roster(ana, vic)
	if status, _, _ := c.ask(vic, "GET", "/api/setup/about", nil); status != 403 {
		t.Errorf("about, for someone who is no Admin: %d", status)
	}
	// An Admin finds a colleague by a word of their name, and opens their page in Setup's People; nobody else does.
	c.roster(ana, rep)
	found, bo := c.get(ana, "GET", "/api/search?q=rhe", nil)["go"].([]any), false
	for _, p := range found {
		p := p.(map[string]any)
		bo = bo || p["kind"] == "person" && p["label"] == "Bo Rhee" && p["name"] == fmt.Sprint(c.number(rep))
	}
	if !bo {
		t.Errorf("an Admin typing rhe finds %v, not Bo Rhee", found)
	}
	for _, p := range c.get(rep, "GET", "/api/search?q=ana", nil)["go"].([]any) {
		if p.(map[string]any)["kind"] == "person" {
			t.Errorf("someone who is no Admin finds a colleague in Setup: %v", p)
		}
	}
	// Macros and quick text are saved replies, which have a page of their own.
	for _, typed := range []string{"macros", "quick text"} {
		if found := c.get(ana, "GET", "/api/search?q="+url.QueryEscape(typed), nil)["go"].([]any); len(found) != 1 || found[0].(map[string]any)["name"] != "saved-replies" {
			t.Errorf("%q goes to %v, not Saved replies", typed, found)
		}
	}
}
