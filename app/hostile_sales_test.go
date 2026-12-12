package app

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
)

// A Viewer and a rep in another team try to learn a private deal's amount, or that it is
// there at all, through every way sales gives figures out: a board's totals, the forecast, a
// campaign's won amount, an account's totals, the duplicate check, Convert's account match, a
// quote, and a public form. Ana, who may read it, is told of it through each, so each probe
// would see a leak.
func TestNoWayToAPrivateDeal(t *testing.T) {
	c := start(t)
	vic := signed{ID: "v1c", Name: "Vic Lund", Email: "vic@northwind.example", Roles: []string{"viewer"}}
	wes := signed{ID: "w35", Name: "Wes Tran", Email: "wes@northwind.example", Groups: []string{"East"}, Roles: []string{"sales"}}
	c.roster(ana, rep, vic, wes)
	if status, said, _ := c.ask(ana, "PATCH", "/api/setup/access/objects/account", map[string]any{"default_access": "private"}); status != 204 {
		t.Fatal(said)
	}
	campaign := c.get(ana, "POST", "/api/records/campaign", map[string]any{"values": map[string]any{"name": "Spring"}})
	hers := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Zorblax Holdings"}})
	c.get(ana, "PUT", fmt.Sprint("/api/accounts/", hers["id"], "/domains"), map[string]any{"domains": []string{"zorblax.example"}})
	c.get(ana, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"first_name": "Zed", "last_name": "Zorblax", "email": "zed@zorblax.example", "account_id": hers["id"]}})
	his := c.get(wes, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Wes Supply"}})
	// Wes's contact there is new at an account with her open deal: his queue's cues name no deal of hers.
	c.get(wes, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Sol", "email": "sol@wessupply.example", "account_id": his["id"]}})
	deal := c.get(ana, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Zorblax deal", "amount": 7777777, "account_id": his["id"],
		"campaign_id": campaign["id"], "stage_id": "Closed Won", "close_date": "2027-01-15"}})
	c.get(ana, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Zorblax open", "amount": 7777777, "account_id": his["id"],
		"campaign_id": campaign["id"], "stage_id": "Negotiation/Review", "close_date": "2027-02-15"}})
	quote := c.get(ana, "POST", fmt.Sprint("/api/opportunities/", deal["id"], "/quote"), map[string]any{"values": map[string]any{"shipping": 7777777}})["quote"].(map[string]any)
	c.get(ana, "POST", "/api/setup/forms", map[string]any{"name": "Contact us", "object": "lead", "fields": []map[string]any{{"field": "last_name"}, {"field": "email"}, {"field": "company"}}})

	probes := []string{
		"/api/board/opportunity",
		"/api/board/opportunity?filter=amount+>+1000000",
		"/api/forecast?start=2027-01-01&months=3",
		fmt.Sprint("/api/campaigns/", campaign["id"], "/summary"),
		fmt.Sprint("/api/accounts/", his["id"], "/summary"),
		fmt.Sprint("/api/accounts/", hers["id"], "/summary"),
		"/api/duplicates/contact?email=zed%40zorblax.example&first_name=Zed&last_name=Zorblax",
		"/api/duplicates/account?name=Zorblax+Holdings&website=zorblax.example",
		"/api/duplicates/lead?email=zed%40zorblax.example",
		fmt.Sprint("/api/quotes/", quote["id"], "/print"),
		fmt.Sprint("/api/quotes/", quote["id"], "/page"),
		fmt.Sprint("/api/quotes/", quote["id"], "/life"),
		fmt.Sprint("/api/records/opportunity/", deal["id"], "/path"),
		fmt.Sprint("/api/records/opportunity/", deal["id"], "/next"),
		fmt.Sprint("/api/records/opportunity/", deal["id"], "/score"),
		"/api/enrich/account",
		fmt.Sprint("/api/enrich/account?id=", hers["id"]),
		"/api/enrich/account?filter=name+starts+Zorblax",
		"/api/enrich/runs",
		"/api/prospecting/queue",
		"/api/prospecting",
	}
	// And through a report: grouped by its account, summed, from its account's side, by its
	// stays in each stage, as rows and as a file.
	for how, def := range map[string]string{
		"run":                 `{"object": "opportunity", "with": "account_id", "rows": [{"field": "account_id"}, {"field": "name"}], "values": [{"fn": "sum", "field": "amount"}, {"fn": "max", "field": "amount"}]}`,
		"run?":                `{"object": "account", "with": "opportunity.account_id", "rows": [{"field": "opportunity.name"}], "across": {"field": "name"}, "values": [{"fn": "sum", "field": "opportunity.amount"}]}`,
		"run?sample=1":        `{"object": "opportunity", "with": "history", "rows": [{"field": "name"}, {"field": "history.stage"}], "values": [{"fn": "avg", "field": "history.days"}, {"fn": "min", "field": "amount"}]}`,
		"rows":                `{"object": "opportunity", "columns": ["name", "amount", "account_id"]}`,
		"export":              `{"object": "opportunity", "columns": ["name", "amount", "campaign_id"]}`,
		"export?what=figures": `{"object": "campaign", "with": "opportunity.campaign_id", "rows": [{"field": "name"}, {"field": "opportunity.name"}], "values": [{"fn": "sum", "field": "opportunity.amount"}]}`,
	} {
		probes = append(probes, "/api/reports/"+how+map[bool]string{true: "&", false: "?"}[strings.Contains(how, "?")]+"definition="+url.QueryEscape(def))
	}
	leaks := func(said string) bool {
		return strings.Contains(strings.ToLower(said), "zorblax") || strings.Contains(said, "7777777") || strings.Contains(said, "15555554")
	}
	told := 0
	for _, path := range probes {
		if _, said, _ := c.ask(ana, "GET", path, nil); leaks(said) {
			told++
		}
	}
	if told < 16 {
		t.Fatalf("Ana was told of her own deal by only %d of %d probes: they test nothing", told, len(probes))
	}
	for _, who := range []signed{vic, wes} {
		for _, path := range probes {
			status, said, _ := c.ask(who, "GET", path, nil)
			if leaks(said) || status >= 500 {
				t.Errorf("%s asked %s and was told (%d): %.300s", who.Name, path, status, said)
			}
		}
		for _, path := range []string{fmt.Sprint("/api/quotes/", quote["id"], "/print"), fmt.Sprint("/api/quotes/", quote["id"], "/life"), fmt.Sprint("/api/records/opportunity/", deal["id"], "/path")} {
			if status, _, _ := c.ask(who, "GET", path, nil); status != 404 {
				t.Errorf("%s asked %s: %d, not 404", who.Name, path, status)
			}
		}
		for _, write := range []string{fmt.Sprint("/api/opportunities/", deal["id"], "/quote"), fmt.Sprint("/api/opportunities/", deal["id"], "/products"),
			fmt.Sprint("/api/records/opportunity/", deal["id"], "/move"), fmt.Sprint("/api/quotes/", quote["id"], "/link"), fmt.Sprint("/api/quotes/", quote["id"], "/withdraw"), fmt.Sprint("/api/quotes/", quote["id"], "/won")} {
			status, said, _ := c.ask(who, "POST", write, map[string]any{"stage": "Closed Lost", "lines": []map[string]any{{"name": "x", "unit_price": 1}}})
			if status != 404 || leaks(said) {
				t.Errorf("%s posted to %s: %d %s", who.Name, write, status, said)
			}
		}
	}
	// Wes's own lead is at her domain, with her account's name: Convert offers him nothing of hers.
	lead := c.get(wes, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"last_name": "Pat", "email": "pat@zorblax.example", "company": "Zorblax Holdings"}})
	offer := c.get(wes, "GET", fmt.Sprint("/api/leads/", lead["id"], "/convert"), nil)
	if len(offer["accounts"].([]any)) != 0 || len(offer["contacts"].([]any)) != 0 {
		t.Errorf("Convert offered Wes what is Ana's: %v", offer)
	}
	if mine := c.get(ana, "GET", fmt.Sprint("/api/leads/", lead["id"], "/convert"), nil); len(mine["accounts"].([]any)) != 1 {
		t.Errorf("Convert offers Ana her account: %v", mine)
	}
	// The open form says the same whether its sender is someone the CRM knows.
	known, saidKnown := c.send("contact-us", url.Values{"last_name": {"Zorblax"}, "email": {"zed@zorblax.example"}}, "192.0.2.1")
	unknown, saidUnknown := c.send("contact-us", url.Values{"last_name": {"Nobody"}, "email": {"nobody@else.example"}}, "192.0.2.2")
	if known != unknown || saidKnown != saidUnknown || leaks(saidKnown) {
		t.Errorf("the form told a known sender something else: %d %s / %d %s", known, saidKnown, unknown, saidUnknown)
	}
}

// An account's domains are its website's: someone from whom the website is hidden is given
// none of them, on the account's page, in Convert's offer, by the duplicate check or by the
// check a contact's address makes, and can't set them blind.
func TestAHiddenWebsiteKeepsItsDomains(t *testing.T) {
	c := start(t)
	c.roster(ana, rep)
	if status, said, _ := c.ask(ana, "PATCH", "/api/setup/access/fields/account/website", map[string]any{"roles": map[string]string{"sales": "hidden"}}); status != 204 {
		t.Fatalf("hiding the website: %d %s", status, said)
	}
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Webmark Corp", "website": "https://webmark.example", "owner_id": c.number(rep)}})
	at := fmt.Sprintf("/api/accounts/%.0f", acme["id"])
	c.get(ana, "PUT", at+"/domains", map[string]any{"domains": []string{"webmark.example"}})
	lead := c.get(ana, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"last_name": "Lane", "company": "Other Co", "email": "lane@webmark.example", "owner_id": c.number(rep)}})
	page := c.get(rep, "GET", at+"/summary", nil)
	convert := c.get(rep, "GET", fmt.Sprintf("/api/leads/%.0f/convert", lead["id"]), nil)
	same := c.get(rep, "GET", "/api/duplicates/account?name=Something&website=https://webmark.example", nil)
	contact := c.get(rep, "GET", "/api/same/check/contact?last_name=Xu&email=xu@webmark.example", nil)
	if said := fmt.Sprint(page["domains"], convert["accounts"], same, contact); strings.Contains(said, "webmark") || strings.Contains(said, "Webmark") {
		t.Errorf("Bo was given the account's domains: %s", said)
	}
	if status, said, _ := c.ask(rep, "PUT", at+"/domains", map[string]any{"domains": []string{"other.example"}}); status != 403 {
		t.Errorf("Bo set the domains he can't see: %d %s", status, said)
	}
	// Nor does his agent, offered the account or filling it.
	if offered := c.gaps(rep, map[string]any{"object": "account", "id": acme["id"]}); len(offered.Records) != 1 || strings.Contains(fmt.Sprint(offered), "webmark") {
		t.Errorf("Bo's agent was offered %+v", offered)
	}
	if _, refused := c.fill(rep, map[string]any{"object": "account", "id": acme["id"], "domains": []string{"other.example"}, "sources": []string{"https://other.example"}}); refused == "" {
		t.Error("Bo's agent set the domains he can't see")
	}
	if got := c.get(ana, "GET", at+"/summary", nil)["domains"]; fmt.Sprint(got) != "[webmark.example]" {
		t.Errorf("Ana's page gives the domains %v", got)
	}
}
