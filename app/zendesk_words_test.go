package app

import (
	"fmt"
	"strings"
	"testing"
)

// The words an agent from Zendesk types each lead somewhere that does the job here, or say
// plainly that it is not here yet: for an agent, who has no Setup, as for an Admin.
func TestZendeskWordsLandSomewhere(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	for _, who := range []signed{sue, ana} {
		for typed, want := range map[string]string{"CSAT": "page reports Satisfaction", "satisfaction": "page reports Satisfaction", "side conversation": "object case Side conversations are not here",
			"time tracking": "object case Time tracking is not here yet", "trigger": "Triggers and automations", "group": "people people Groups: teams", "organization": "object account Organizations: accounts",
			"suspended tickets": "object case Suspended tickets", "pending": "object case Pending: a case waiting", "SLA policy": "SLA policy"} {
			places := c.get(who, "GET", "/api/search?q="+strings.ReplaceAll(typed, " ", "+"), nil)["go"].([]any)
			if len(places) == 0 {
				t.Errorf("%s: %q leads nowhere", who.Name, typed)
				continue
			}
			p := places[0].(map[string]any)
			if got := fmt.Sprint(p["kind"], " ", p["name"], " ", p["says"]); !strings.Contains(got, want) {
				t.Errorf("%s: %q goes to %s, want %s", who.Name, typed, got, want)
			}
		}
	}
}
