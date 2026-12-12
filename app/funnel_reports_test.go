package app

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"
)

// A funnel is each deal counted in every stage up to the furthest it reached, read from its
// history: one lost at a stage counts in that stage and every one before it, one that skipped
// a stage counts in it too, and one made where it was lost, with no history, reached the first.
// The chart, its table and the records behind each step are one answer, checked by hand.
func TestTheFunnelIsWhatReachedEachStage(t *testing.T) {
	c := start(t)
	c.roster(ana)
	now := time.Date(2027, 2, 15, 18, 0, 0, 0, time.UTC)
	at := func(daysAgo int) { c.e.Now = func() time.Time { return now.AddDate(0, 0, -daysAgo) } }
	deal := func(name, stage string, amount int, then ...string) {
		at(10)
		id := c.get(ana, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": name, "stage_id": stage, "amount": amount, "close_date": "2027-03-01", "closed_reason": "Price"}})["id"]
		for i, next := range then {
			at(9 - i)
			c.get(ana, "PATCH", fmt.Sprint("/api/records/opportunity/", id), map[string]any{"values": map[string]any{"stage_id": next}})
		}
	}
	deal("A", "Prospecting", 1)
	deal("B", "Prospecting", 2, "Qualification", "Needs Analysis")
	deal("C", "Prospecting", 4, "Proposal/Price Quote", "Closed Lost") // skipped two, then lost
	deal("D", "Closed Lost", 8)                                        // made lost
	deal("E", "Prospecting", 16, "Qualification", "Closed Lost")
	deal("F", "Negotiation/Review", 32, "Closed Won") // made late in the path
	deal("G", "Closed Won", 64)
	at(0)

	def := map[string]any{"object": "opportunity", "rows": []any{map[string]any{"field": "stage_id"}}, "values": []any{map[string]any{"fn": "sum", "field": "amount"}}, "chart": "funnel"}
	raw, _ := json.Marshal(def)
	q := "definition=" + url.QueryEscape(string(raw))
	want := "Prospecting: 7 [127]\nQualification: 5 [118]\nNeeds Analysis: 4 [102]\nProposal/Price Quote: 3 [100]\nNegotiation/Review: 2 [96]\nClosed Won: 2 [96]\nall: 7 [127]"
	answer := c.get(ana, "GET", "/api/reports/run?"+q, nil)
	if got := figures(answer); got != want {
		t.Fatalf("the funnel:\n%s\nby hand:\n%s", got, want)
	}
	// Behind each step, exactly the deals it counts.
	for _, r := range answer["rows"].([]any) {
		row := r.(map[string]any)
		at, _ := json.Marshal([]any{map[string]any{"value": row["value"]}})
		listed := c.get(ana, "GET", "/api/reports/rows?limit=50&"+q+"&at="+url.QueryEscape(string(at)), nil)["records"].([]any)
		if float64(len(listed)) != row["count"] {
			t.Errorf("%s counts %v and lists %d", row["label"], row["count"], len(listed))
		}
	}
	// The same report drawn as bars is where each deal is now.
	delete(def, "chart")
	if status, said := ask(c, ana, def, ""); status != 200 {
		t.Fatal(said)
	}
	raw, _ = json.Marshal(def)
	if got := figures(c.get(ana, "GET", "/api/reports/run?definition="+url.QueryEscape(string(raw)), nil)); got != "Prospecting: 1 [1]\nNeeds Analysis: 1 [2]\nClosed Won: 2 [96]\nClosed Lost: 3 [28]\nall: 7 [127]" {
		t.Errorf("where the deals are now:\n%s", got)
	}
}

// Figures that are true or not shown: a quota laid only against the money it is a quota of,
// with its pace worked out once at the server's moment; open, won and lost money never added
// into one total; a figure hidden from a reader named by the words it has everywhere else; and
// a report sent on a schedule only to people who may open it.
func TestReportsSayOnlyWhatIsTrue(t *testing.T) {
	c := start(t)
	c.roster(ana, ben, rep, cy)
	now := time.Date(2027, 2, 15, 12, 0, 0, 0, time.UTC)
	c.e.Now = func() time.Time { return now }
	for _, d := range []struct {
		stage  string
		amount int
	}{{"Prospecting", 1000}, {"Proposal/Price Quote", 2000}, {"Closed Won", 4000}, {"Closed Won", 8000}, {"Closed Lost", 16000}} {
		c.get(rep, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Deal", "stage_id": d.stage, "amount": d.amount, "close_date": "2027-02-10", "closed_reason": "Price"}})
	}
	for _, month := range []string{"2027-01-01", "2027-02-01", "2027-03-01"} {
		c.ask(ana, "PUT", "/api/forecast/quotas", map[string]any{"user_id": userID(c, rep), "month_date": month, "amount": 30000})
	}
	ids := map[string]any{}
	for _, r := range c.get(ana, "GET", "/api/reports", nil)["reports"].([]any) {
		ids[r.(map[string]any)["template"].(string)] = r.(map[string]any)["id"]
	}
	won := fmt.Sprint("/api/reports/run?period=this_quarter&target=quota&id=", ids["won_by_week"])
	// 45 of the quarter's 90 days have gone by 12:00 on 15 February: the pace is half the quota.
	if got := c.get(ana, "GET", won, nil); got["target"] != float64(90000) || got["pace"] != float64(int64(90000*(45.5/90))) {
		t.Errorf("won against the quota: target %v pace %v", got["target"], got["pace"])
	}

	pipeline := c.get(ana, "GET", "/api/reports/run?definition="+url.QueryEscape(`{"object":"opportunity","rows":[{"field":"stage_id"}],"values":[{"fn":"sum","field":"amount"},{"fn":"sum","field":"expected_revenue","label":"Weighted"}]}`), nil)
	parts, _ := json.Marshal(pipeline["apart"])
	if string(parts) != `[{"count":2,"tone":"open","values":[3000,1600]},{"count":2,"tone":"won","values":[12000,12000]},{"count":1,"tone":"lost","values":[16000,0]}]` {
		t.Errorf("open, won and lost apart: %s", parts)
	}
	if open := c.get(ana, "GET", "/api/reports/run?id="+fmt.Sprint(ids["pipeline_by_stage"]), nil); open["apart"] != nil {
		t.Errorf("open stages alone are one total: %v", open["apart"])
	}

	// Amount hidden from Sales: Bo's tile counts his deals, and is laid against no quota.
	if status, said, _ := c.ask(ana, "PATCH", "/api/setup/access/fields/opportunity/amount", map[string]any{"roles": map[string]string{"sales": "hidden"}}); status != 204 {
		t.Fatal(said)
	}
	if got := c.get(rep, "GET", won, nil); got["target"] != nil || got["pace"] != nil || got["count"] != float64(2) {
		t.Errorf("a count laid against a quota of money: %v", got)
	}
	if got := c.get(rep, "GET", "/api/reports/run?id="+fmt.Sprint(ids["pipeline_by_stage"]), nil)["unseen"]; fmt.Sprint(got) != "[Amount Weighted]" {
		t.Errorf("what is left out, in the words it has everywhere: %v", got)
	}
	c.ask(ana, "PATCH", "/api/setup/access/fields/opportunity/amount", map[string]any{"roles": map[string]string{"sales": ""}})

	// A shared report of deals is not sent to Cy, in Support, who may not read a deal.
	shared := c.get(ben, "POST", "/api/reports", map[string]any{"name": "Deals", "folder": "Sales", "definition": map[string]any{"object": "opportunity"}})
	sched := fmt.Sprint("/api/reports/", shared["id"], "/schedule")
	may := fmt.Sprint(c.get(ben, "GET", sched, nil)["may"])
	if strings.Contains(may, fmt.Sprint(userID(c, cy))) || !strings.Contains(may, fmt.Sprint(userID(c, rep))) {
		t.Errorf("who may be sent it: %s", may)
	}
	if status, said, _ := c.ask(ben, "PUT", sched, map[string]any{"every": "day", "hour": 7, "recipients": []int64{userID(c, ben), userID(c, cy)}}); status != 400 || !strings.Contains(said, "Cy Marsh can't open") {
		t.Errorf("sent to someone who can't open it: %d %s", status, said)
	}
}
