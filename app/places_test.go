package app

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
)

// The words people bring from other systems lead to what does the job here: first in the list, or
// among what is found. A name that ends in a space here has a line that says so.
func TestOtherSystemsWordsLandHere(t *testing.T) {
	c := start(t)
	c.roster(ana, ben, rep, sue)
	enrich := "page company-data Enrichment: your own AI agent"
	desk := map[string]string{"CSAT": "page reports Satisfaction", "satisfaction": "page reports Satisfaction", "side conversation": "object case Side conversations are not here",
		"time tracking": "object case Time tracking is not here yet", "trigger": "Triggers and automations", "group": "people people Groups: teams", "organization": "object account Organizations: accounts",
		"suspended tickets": "object case Suspended tickets", "pending": "object case Pending: a case waiting", "SLA policy": "SLA policy"}
	for _, of := range []struct {
		who   signed
		first bool
		lands map[string]string
	}{
		{sue, true, desk}, {ana, true, desk},
		{sue, false, map[string]string{"tickets": "object case", "queue": "object case", "suspended": "object case", "case": "object case"}},
		{ben, true, map[string]string{"slack": "page joined ", "teams": "page joined ", "zoom": "page joined ", "integrations": "page joined ", "connections": "page joined", "meetings link": "page booking ",
			"meeting link": "page booking", "deals board": "object opportunity ", "workflows": "page sequences ", "email tracking": "page connections ", "open tracking": "page connections ",
			"snippets": "page templates ", "unsubscribe": "page sequences "}},
		{ana, false, map[string]string{"slack": "setup connections", "workflows": "setup flows", "integrations": "setup connections", "login as": "setup access ", "view as user": "setup access ",
			"sharing rules": "setup access ", "field-level security": "setup access ", "profiles": "setup access ", "login history": "setup people ", "custom fiscal year": "setup company ",
			"enrich": enrich, "data enrichment": enrich, "clearbit": enrich, "breeze intelligence": enrich, "zoominfo": enrich, "data.com": enrich, "company insights": enrich, "data agent": enrich}},
		{rep, false, map[string]string{"clearbit": enrich}},
	} {
		for typed, want := range of.lands {
			var found []string
			for _, p := range c.get(of.who, "GET", "/api/search?q="+url.QueryEscape(typed), nil)["go"].([]any) {
				p := p.(map[string]any)
				found = append(found, strings.TrimSuffix(fmt.Sprint(p["kind"], " ", p["name"], " ", p["says"]), " <nil>"))
			}
			at := slices.IndexFunc(found, func(p string) bool { return strings.Contains(p, want) })
			if at < 0 || of.first && at > 0 {
				t.Errorf("%s: %q lands on %q, want %s", of.who.Name, typed, found, want)
			}
		}
	}
}
