package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	base "github.com/llocal-app/crm/base/engine"
)

// What a person's other apps show of the CRM: what waits for them today, the most pressing first and five at most, and each kind of
// notice in words, with the page it opens.
func TestWhatOtherAppsAreToldOfAPersonsDay(t *testing.T) {
	c := start(t)
	c.e.Now = func() time.Time { return time.Date(2026, 12, 8, 16, 0, 0, 0, time.UTC) }
	c.roster(ana, sue, rep)
	c.ask(ana, "PATCH", "/api/me/settings", map[string]any{"time_zone": "America/Denver"})
	c.ask(ana, "PATCH", fmt.Sprintf("/api/setup/access/teams/%d", c.team("Support")), map[string]any{"objects": []string{"case"}})
	make := func(object string, values map[string]any) int64 {
		if values["owner_id"] == nil {
			values["owner_id"] = c.number(ana)
		}
		return int64(c.get(ana, "POST", "/api/records/"+object, map[string]any{"values": values})["id"].(float64))
	}
	make("task", map[string]any{"subject": "Call Dana", "due_date": "2026-12-03"})
	make("task", map[string]any{"subject": "Send the quote", "due_date": "2026-12-08"})
	make("task", map[string]any{"subject": "Late as well", "due_date": "2026-12-04"})
	make("task", map[string]any{"subject": "Next week’s", "due_date": "2026-12-15"})
	done := make("task", map[string]any{"subject": "Done with", "due_date": "2026-12-08"})
	c.ask(ana, "POST", fmt.Sprintf("/api/tasks/%d/complete", done), nil)
	make("task", map[string]any{"subject": "Not hers", "due_date": "2026-12-01", "owner_id": c.number(rep)})
	make("event", map[string]any{"subject": "Look at the plans", "start_at": "2026-12-08T22:00:00Z", "end_at": "2026-12-08T23:00:00Z"})
	make("event", map[string]any{"subject": "Tomorrow’s", "start_at": "2026-12-09T22:00:00Z", "end_at": "2026-12-09T23:00:00Z"})
	make("case", map[string]any{"subject": "Wrong tax rate"})
	said, _ := c.call(ana, "day", nil)
	var day []struct {
		Title, Line, Address string
		Act                  *base.CardAct
	}
	if err := json.Unmarshal([]byte(said), &day); err != nil {
		t.Fatal(said)
	}
	got := ""
	for _, one := range day {
		got += one.Title + ": " + one.Line
		if one.Act != nil {
			got += " (" + one.Act.Title + ")"
		}
		got += "\n"
		if !strings.HasPrefix(one.Address, "https://crm.example.llocal.app/o/") {
			t.Errorf("%s is at %s", one.Title, one.Address)
		}
	}
	const want = "Call Dana: Late since Dec 3 (Complete)\nSend the quote: Due today (Complete)\nLook at the plans: Starts at 3:00 PM\nLate as well: Late since Dec 4 (Complete)\n#1 Wrong tax rate: Waits for your answer\n"
	if got != want {
		t.Errorf("Ana's day:\n%swant:\n%s", got, want)
	}

	to, acme := base.Reader{Lang: "en", Zone: time.UTC}, make("account", map[string]any{"name": "Acme"})
	for _, x := range []struct{ kind, body, due, want string }{
		{"assigned", "", "", "Bo gave you Acme"},
		{"wrote", "Is it here yet?", "", "Acme wrote to you; Is it here yet?"},
		{"task_due", "", "2026-12-08", "Acme is due"},
		{"task_due", "", "2026-12-07", "Acme is late"},
		{"booking", `{"did": "moved", "page": "Site visit", "at": "2026-12-09T15:30:00Z", "was": "2026-12-08T15:30:00Z"}`, "", "Bo moved Site visit with Acme; From Dec 8, 3:30 PM to Dec 9, 3:30 PM"},
		{"same_issue", "", "", "The issue for Acme was closed as the same as another"},
		{"mailbox", "ana@acme.example", "", "ana@acme.example must be connected again at /connections"},
		{"passwords_off", "ana@acme.example", "", "An Admin switched mailboxes by password off: ana@acme.example stopped at /connections"},
		{"from_another", "ana@acme.example", "", "Gmail puts another address in place of ana@acme.example at /connections"},
		{"unsent", "Your quote", "", "Your letter to Acme was not sent; Your quote"},
		{"stranger", `{"who": "Lee", "subject": "Hello"}`, "", "Lee wrote to you, from outside; Hello at /unfiled"},
		{"quote", "accepted", "", "The customer accepted Acme"},
		{"sla_warning", "", "", "Close to its promise: Acme"},
		{"sla_breach", "", "", "Missed its promise: Acme"},
		{"mail_asked", "chat", "", "Bo asks for Slack, Teams or Zoom at /setup/connections"},
	} {
		is := c.e.InWords(base.Notice{Kind: x.kind, Body: x.body, Due: x.due, Object: "account", Record: acme, Name: "Acme", ActorName: "Bo Rhee"}, to)
		got := is.Title.In("en")
		if is.Line != "" {
			got += "; " + is.Line
		}
		if is.Page != fmt.Sprint("/o/account/", acme) {
			got += " at " + is.Page
		}
		if got != x.want {
			t.Errorf("%s is told as %q, want %q", x.kind, got, x.want)
		}
	}
}
