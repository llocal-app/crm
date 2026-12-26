package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	base "github.com/llocal-app/crm/base/engine"
)

// Each act a card offers is one of the tools, takes what the card gives it, and is offered no more once it is done.
func TestWhatACardOffersIsDone(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	c.ask(ana, "PATCH", fmt.Sprintf("/api/setup/access/teams/%d", c.team("Support")), map[string]any{"objects": []string{"case"}})
	make := func(object string, values map[string]any) string {
		values["owner_id"] = nil
		if object == "case" {
			values["owner_team_id"] = c.team("Support")
		} else {
			values["owner_id"] = c.number(ana)
		}
		return fmt.Sprintf("/o/%s/%.0f", object, c.get(ana, "POST", "/api/records/"+object, map[string]any{"values": values})["id"])
	}
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme"}})
	card := func(who signed, address string) *base.Card {
		t.Helper()
		said, failed := c.call(who, "cards", map[string]any{"addresses": []string{address}})
		var cards []*base.Card
		if err := json.Unmarshal([]byte(said), &cards); failed || err != nil {
			t.Fatalf("the card of %s: %s", address, said)
		}
		return cards[0]
	}
	for _, x := range []struct {
		who       signed
		address   string
		want, now string
	}{
		{sue, make("case", map[string]any{"subject": "Invoice shows the wrong tax rate", "priority": "High", "account_id": acme["id"]}), "New progress [[Account Acme] [Priority High]] take_record solve_case add_note", "Solved done [[Account Acme] [Priority High]] add_note"},
		{ana, make("opportunity", map[string]any{"name": "Acme renewal", "amount": 4000000, "close_date": "2031-01-14", "account_id": acme["id"]}), "Prospecting progress [[Account Acme] [Amount $40,000] [Close date Jan 14 2031]] move_stage log_activity", "Qualification progress [[Account Acme] [Amount $40,000] [Close date Jan 14 2031]] move_stage log_activity"},
		{ana, make("task", map[string]any{"subject": "Call Dana"}), "complete_task", ""},
	} {
		said := func() string {
			is := card(x.who, x.address)
			tools := ""
			for _, act := range is.Acts {
				tools += " " + act.Tool
			}
			if strings.Contains(x.address, "task") {
				return strings.TrimSpace(tools)
			}
			return fmt.Sprint(is.Status, " ", is.Tone, " ", is.Facts, tools)
		}
		if got := said(); got != x.want {
			t.Errorf("%s shows %s; want %s", x.address, got, x.want)
		}
		for _, act := range card(x.who, x.address).Acts {
			for _, ask := range act.Asks {
				act.Args[ask.Name] = append(ask.Values, "Looked into it")[0]
			}
			if said, failed := c.call(x.who, act.Tool, act.Args); failed || strings.Contains(said, `"moved":false`) {
				t.Errorf("%s of %s with %v: %s", act.Tool, x.address, act.Args, said)
			}
		}
		if got := said(); !strings.HasSuffix(got, x.now) {
			t.Errorf("once all of it is done %s shows %s; want %s", x.address, got, x.now)
		}
	}
	if is := card(sue, make("lead", map[string]any{"last_name": "Reyes", "company": "Acme"})); is != nil && len(is.Acts) > 0 {
		t.Errorf("Sue, who changes no lead, is offered %+v", is.Acts)
	}
}
