package app

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

// Someone with a login who reads the network tab: a Viewer throws every list, filter, sort,
// group, total, page cursor, search and report (its groups, figures, rows and exports) the API
// takes at private deals and at a field hidden from them, and no answer ever carries a word of either. CRM_FUZZ sets how long (2s unless
// set, like CRM_FUZZ=10m).
func TestAViewerFuzzingTheAPIIsGivenNothing(t *testing.T) {
	c := start(t)
	vic := signed{ID: "v1c", Name: "Vic Lund", Email: "vic@northwind.example", Roles: []string{"viewer"}}
	c.roster(ana, rep, cy, dee, vic)
	c.get(ana, "POST", "/api/setup/fields", map[string]any{"object": "opportunity", "label": "Secret", "type": "text", "is_searchable": true})
	c.get(ana, "POST", "/api/setup/fields", map[string]any{"object": "opportunity", "label": "Margin", "type": "number"})
	c.get(ana, "POST", "/api/setup/fields", map[string]any{"object": "opportunity", "label": "Margin Twice", "type": "formula", "formula": "Margin__c * 2", "formula_type": "number"})
	for _, f := range []string{"secret__c", "margin__c"} {
		if status, said, _ := c.ask(ana, "PATCH", "/api/setup/access/fields/opportunity/"+f, map[string]any{"roles": map[string]string{"viewer": "hidden"}}); status != 204 {
			t.Fatal(said)
		}
	}
	for c.get(ana, "POST", "/api/work", nil)["more"] == true {
	}
	var vicNumber float64
	c.DB.QueryRow(`SELECT id FROM _user WHERE llocal_id = ?`, vic.ID).Scan(&vicNumber)
	acme := c.get(ana, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Acme"}})
	var private []float64
	for i := range 12 {
		deal := c.get(ana, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{
			"name": fmt.Sprintf("Privmark deal %d", i), "close_date": "2027-01-31", "amount": 7000000 + i, "account_id": acme["id"],
			"next_step": "privmark step", "description": "privmark words", "secret__c": "privmark secret", "margin__c": 31337 + i}})
		private = append(private, deal["id"].(float64))
	}
	for i := range 3 {
		c.get(ana, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{
			"name": fmt.Sprintf("Vic's deal %d", i), "close_date": "2027-02-28", "amount": 100 + i, "account_id": acme["id"], "owner_id": vicNumber,
			"secret__c": "hidmark secret", "margin__c": 4242 + i}})
	}
	c.ask(ana, "DELETE", fmt.Sprintf("/api/records/opportunity/%.0f", private[0]), nil)
	// A case of Ana's, nobody's team's, that needs a skill: no queue, team or view gives it him.
	language := c.get(ana, "POST", "/api/setup/skills/types", map[string]any{"name": "Language"})["id"]
	spanish := c.get(ana, "POST", "/api/setup/skills", map[string]any{"skill_type_id": language, "name": "Spanish", "people": []float64{vicNumber}})["id"]
	kase := c.get(ana, "POST", "/api/records/case", map[string]any{"values": map[string]any{"subject": "Privmark case", "owner_id": nil, "owner_team_id": nil}})
	c.get(ana, "PUT", fmt.Sprintf("/api/cases/%.0f/skills", kase["id"]), map[string]any{"skills": []any{spanish}})

	fields := []string{"id", "name", "amount", "close_date", "stage_id", "account_id", "owner_id", "owner_team_id", "next_step", "description", "secret__c",
		"margin__c", "margin_twice__c", "expected_revenue", "probability", "is_won", "created_at", "updated_at", "account_id.name", "account_id.owner_id",
		"owner_id.name", "stage_id.name", "account_id.owner_id.name", "nope", "name.name", "secret__c.x", ""}
	ops := []string{"=", "!=", "<", "<=", ">", ">=", "contains", "starts", "in", "includes", "blank", "not_blank", "like", ""}
	// What is sent is said back in a refusal, so nothing sent is a whole marker: each is a start of one.
	values := []any{"privm", "Privmar dea", "hidma", "p", "h", "%", "_", "", nil, 0, 31330, 31340, 7000000, 4240, "me", "this_month", "2027-01-31",
		[]any{"privm", "x"}, true, "Prospecting", 1, private[3], "privmar secre"}
	words := []string{"privm", "priv", "hidma", "hid", "secret", "deal", "acme", "vic", "step", "words", `" OR privm`, "*", "p"}
	pick := func(rng *rand.Rand, of []string) string { return of[rng.Intn(len(of))] }

	budget := 2 * time.Second
	if d, err := time.ParseDuration(os.Getenv("CRM_FUZZ")); err == nil {
		budget = d
	}
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	var cursors []string
	asked, refused := 0, map[int]int{}
	for until := time.Now().Add(budget); time.Now().Before(until); asked++ {
		q := url.Values{}
		path := "/api/records/opportunity"
		switch rng.Intn(10) {
		case 0:
			path, q = "/api/search", url.Values{"q": {pick(rng, words)}}
			if rng.Intn(2) == 0 {
				q.Set("object", pick(rng, []string{"opportunity", "record", "account", "user"}))
			}
			if rng.Intn(3) == 0 {
				q.Set("names", "true")
			}
		case 1:
			id := private[rng.Intn(len(private))]
			path = fmt.Sprintf("/api/records/opportunity/%.0f%s", id, pick(rng, []string{"", "/related", "/history", "/follow"}))
			if rng.Intn(2) == 0 {
				q.Set("fields", pick(rng, fields)+","+pick(rng, fields))
			}
		case 2:
			path = pick(rng, []string{"/api/bin", "/api/catalog", "/api/describe?object=opportunity", fmt.Sprintf("/api/records/account/%.0f/related", acme["id"]), "/api/reports", "/api/dashboards",
				"/api/connections", "/api/mail/offers", "/api/templates", "/api/sequences", "/api/sequences/1/people", "/api/booking-pages", "/api/calendar/free", "/api/calendar/free?with=1,2", "/api/setup/agent", "/api/skills", "/api/skills?name=crm-agent-setup", "/skills", "/api/unfiled", "/api/capture/mine", "/api/setup/capture", fmt.Sprintf("/api/records/contact/%.0f/enrolments", private[1]),
				"/api/routing/skills", "/api/cases/teams", "/api/cases/views", "/api/cases/views?team=1", "/api/cases?view=skills", "/api/cases?view=open&team=1", "/api/cases/next?view=skills",
				fmt.Sprintf("/api/cases/%.0f/routing", kase["id"]), "/api/setup/routing", "/api/records/opportunity/flows", "/api/records/case/flows"})
		case 3, 4:
			// A report of his own making: any field as a group, a figure, a filter or a column,
			// with any object beside it, read as figures, as rows and as a file.
			def := map[string]any{"object": pick(rng, []string{"opportunity", "opportunity", "account", "activity", "task"})}
			names := append([]string{"opportunity.amount", "opportunity.margin__c", "opportunity.secret__c", "opportunity.name", "history.stage", "history.days", "account_id.name", "stage_id.category"}, fields...)
			by := func() map[string]any {
				return map[string]any{"field": pick(rng, names), "by": pick(rng, []string{"", "", "month", "age", "week", "year"})}
			}
			if rng.Intn(3) > 0 {
				def["with"] = pick(rng, []string{"account_id", "history", "opportunity.account_id", "owner_id", "task.what_id", "nope"})
			}
			var rows, figures, filters []any
			for range rng.Intn(3) {
				rows = append(rows, by())
			}
			if rng.Intn(3) == 0 {
				def["across"] = by()
			}
			for range rng.Intn(3) {
				figures = append(figures, map[string]any{"fn": pick(rng, []string{"sum", "avg", "min", "max", "count", "share", "median"}), "field": pick(rng, names),
					"since": pick(rng, []string{"", "", "created_at", "margin__c"})})
			}
			for range rng.Intn(3) {
				filters = append(filters, map[string]any{"field": pick(rng, names), "op": pick(rng, ops), "value": values[rng.Intn(len(values))]})
			}
			def["rows"], def["values"], def["filters"] = rows, figures, filters
			if rng.Intn(2) == 0 {
				def["columns"] = []string{pick(rng, names), pick(rng, names), pick(rng, names)}
			}
			def["sort"] = pick(rng, []string{"", "-value", "value"})
			raw, _ := json.Marshal(def)
			path, q = pick(rng, []string{"/api/reports/run", "/api/reports/run", "/api/reports/rows", "/api/reports/export", "/api/reports/export?what=figures"}), url.Values{"definition": {string(raw)}}
			if rng.Intn(3) == 0 {
				at, _ := json.Marshal([]any{map[string]any{"value": values[rng.Intn(len(values))]}, nil, map[string]any{"value": values[rng.Intn(len(values))]}})
				q.Set("at", string(at))
			}
			if rng.Intn(4) == 0 {
				q.Set("whose", pick(rng, []string{"mine", "my_teams", "user:1", "team:1", "all"}))
			}
			if rng.Intn(4) == 0 {
				q.Set("period", pick(rng, []string{"this_quarter", "last_90_days", "this_year"}))
			}
			if rng.Intn(4) == 0 {
				q.Set("sort", pick(rng, []string{"", "-"})+pick(rng, names))
			}
		}
		if strings.HasPrefix(path, "/api/records/opportunity") && !strings.Contains(path, "/api/records/opportunity/") {
			for range rng.Intn(4) {
				f := map[string]any{"field": pick(rng, fields), "op": pick(rng, ops), "value": values[rng.Intn(len(values))]}
				if rng.Intn(3) == 0 {
					q.Add("filter", fmt.Sprintf("%s %s %v", f["field"], f["op"], f["value"]))
				} else {
					raw, _ := json.Marshal([]any{f})
					q.Add("filter", string(raw))
				}
			}
			if rng.Intn(2) == 0 {
				q.Set("sort", pick(rng, []string{"", "-"})+pick(rng, fields)+","+pick(rng, []string{"", "-"})+pick(rng, fields))
			}
			if rng.Intn(2) == 0 {
				q.Set("fields", pick(rng, fields)+","+pick(rng, fields)+","+pick(rng, fields))
			}
			if rng.Intn(4) == 0 {
				q.Set("q", pick(rng, words))
			}
			if rng.Intn(4) == 0 {
				q.Set("scope", pick(rng, []string{"all", "mine", "my_teams", "recent", "everyone"}))
			}
			switch rng.Intn(6) {
			case 0:
				q.Set("totals", pick(rng, fields)+","+pick(rng, fields))
			case 1:
				q.Set("group", pick(rng, append(fields, "forecast_category", "source")))
				q.Set("totals", pick(rng, []string{"", "amount", "margin__c", "margin_twice__c"}))
			}
			if len(cursors) > 0 && rng.Intn(3) == 0 {
				cursor := cursors[rng.Intn(len(cursors))]
				if rng.Intn(2) == 0 {
					// A cursor of one's own making: a guess at what follows a hidden value.
					raw, _ := json.Marshal([]any{values[rng.Intn(len(values))], rng.Intn(100)})
					cursor = base64.RawURLEncoding.EncodeToString(raw)
				}
				q.Set("after", cursor)
			}
			q.Set("limit", fmt.Sprint(rng.Intn(4)))
		}
		if strings.Contains(path, "?") {
			path += "&" + q.Encode()
		} else if len(q) > 0 {
			path += "?" + q.Encode()
		}
		status, said, fields := c.ask(vic, "GET", path, nil)
		refused[status]++
		if lower := strings.ToLower(said + fields); strings.Contains(lower, "privmark") || strings.Contains(lower, "hidmark") ||
			strings.Contains(said, "31337") || strings.Contains(said, "31338") || strings.Contains(said, "7000003") || strings.Contains(said, "4242") || strings.Contains(said, "8484") {
			t.Fatalf("GET %s gave Vic what is not his (%d): %.400s", path, status, said)
		}
		if status >= 500 {
			t.Fatalf("GET %s failed (%d): %.300s", path, status, said)
		}
		var page struct {
			Next string `json:"next"`
		}
		if json.Unmarshal([]byte(said), &page) == nil && page.Next != "" {
			cursors = append(cursors, page.Next)
		}
	}
	t.Logf("%d asked, by status %v", asked, refused)
}

// Someone who isn't an Admin, or an agent through the tools, at every way into a pull: none
// starts one, reads whether keys can be kept, pulls again, finishes, matches or drafts; and a
// key sent to a system that isn't the vendor's is refused before anything is called, without
// the key in what is said.
func TestAPullIsAnAdminsAlone(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	for _, w := range []struct{ method, path string }{{"GET", "/api/setup/pulls"}, {"POST", "/api/setup/pulls"}, {"POST", "/api/setup/imports/1/again"},
		{"POST", "/api/setup/imports/1/finish"}, {"GET", "/api/setup/imports/1/matches"}, {"PUT", "/api/setup/imports/1/matches"}, {"POST", "/api/setup/imports/1/drafts"}} {
		if status, said, _ := c.ask(ben, w.method, w.path, map[string]any{"from": "hubspot", "token": "pat-keymark", "source_object": "a", "source_id": "1", "record_id": 1}); status != 403 || strings.Contains(said, "keymark") {
			t.Errorf("%s %s answered a sales rep %d: %s", w.method, w.path, status, said)
		}
	}
	if text, failed := c.call(ben, "pull_from", map[string]any{"from": "zendesk", "address": "acme.zendesk.com", "client_id": "x", "secret": "s3cretkeymark"}); !failed || strings.Contains(text, "keymark") {
		t.Errorf("a sales rep's agent pulled: %s", text)
	}
	for _, address := range []string{"https://acme.zendesk.com.evil.example", "https://acme.zendesk.com@evil.example", "https://10.0.0.1"} {
		status, said, _ := c.ask(ana, "POST", "/api/setup/pulls", map[string]any{"from": "zendesk", "address": address, "client_id": "x", "secret": "s3cretkeymark"})
		if status != 400 || strings.Contains(said, "keymark") {
			t.Errorf("%s answered %d: %s", address, status, said)
		}
	}
	if status, said, _ := c.ask(ana, "GET", "/api/setup/pulls", nil); status != 200 || !strings.Contains(said, `"can_keep_keys":true`) {
		t.Errorf("an Admin asked whether keys can be kept: %d %s", status, said)
	}
}
