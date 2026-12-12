package app

import (
	"fmt"
	"strings"
	"testing"
)

// An account's family: from any account in it, the tree from its top, each with its parent,
// and the open pipeline of all of them, summed from what the viewer may read. Wes, in
// another team, sees the same tree and only his own deal in its sum, as Ben sees only his; where amounts are hidden
// from him, the sum is a count.
func TestAnAccountsFamily(t *testing.T) {
	c := start(t)
	wes := signed{ID: "w35", Name: "Wes Tran", Email: "wes@northwind.example", Groups: []string{"East"}, Roles: []string{"sales"}}
	c.roster(ana, ben, wes)
	account := func(name string, parent any) any {
		values := map[string]any{"name": name}
		if parent != nil {
			values["parent_id"] = parent
		}
		return c.get(ben, "POST", "/api/records/account", map[string]any{"values": values})["id"]
	}
	top := account("Globex", nil)
	west := account("Globex West", top)
	retail := account("Globex West Retail", west)
	east := account("Globex East", top)
	account("Initech", nil)
	for i, at := range []any{top, west, retail, east} {
		c.get(ben, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": fmt.Sprint("Deal ", i), "close_date": "2099-01-31", "account_id": at, "amount": 1000 * (i + 1)}})
	}
	c.get(ben, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Won", "close_date": "2099-01-31", "account_id": retail, "amount": 99999, "stage_id": "Closed Won"}})
	c.get(wes, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Wes's", "close_date": "2099-01-31", "account_id": east, "amount": 70}})

	tree := func(who signed, at any) (string, map[string]any) {
		t.Helper()
		f, _ := c.get(who, "GET", fmt.Sprint("/api/accounts/", at, "/summary"), nil)["family"].(map[string]any)
		if f == nil {
			return "", nil
		}
		names := map[any]string{}
		out := ""
		for _, a := range f["accounts"].([]any) {
			a := a.(map[string]any)
			names[a["id"]] = a["name"].(string)
			out += fmt.Sprintf("%s<%s ", a["name"], names[a["parent_id"]])
		}
		return out, f["open"].(map[string]any)
	}
	want := "Globex< Globex East<Globex Globex West<Globex Globex West Retail<Globex West "
	for _, at := range []any{top, west, retail} {
		if got, open := tree(ben, at); got != want || open["count"] != float64(4) || open["sums"].(map[string]any)["amount"] != float64(10000) {
			t.Errorf("Ben, from %v: %s %v", at, got, open)
		}
	}
	if got, open := tree(wes, retail); got != want || open["count"] != float64(1) || open["sums"].(map[string]any)["amount"] != float64(70) {
		t.Errorf("Wes: %s %v", got, open)
	}
	if status, said, _ := c.ask(ana, "PATCH", "/api/setup/access/fields/opportunity/amount", map[string]any{"roles": map[string]string{"sales": "hidden"}}); status != 204 {
		t.Fatal(said)
	}
	if _, open := tree(wes, retail); open["count"] != float64(1) || open["sums"].(map[string]any)["amount"] != nil {
		t.Errorf("Wes, amounts hidden: %v", open)
	}
	if got, _ := tree(ben, account("Alone", nil)); got != "" {
		t.Errorf("an account in no family: %s", got)
	}
}

// A contact at a second account, in a role: the account lists them among its related people,
// and the contact lists the account, each as the reader may read it.
func TestAContactAtTwoAccounts(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	home := c.get(ben, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Globex"}})
	other := c.get(ben, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": "Initech"}})
	dana := c.get(ben, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"last_name": "Reyes", "account_id": home["id"]}})
	c.get(ben, "POST", "/api/records/account_person", map[string]any{"values": map[string]any{"account_id": other["id"], "person_id": dana["id"], "roles": []string{"Decision Maker"}}})
	related := c.get(ben, "GET", fmt.Sprint("/api/accounts/", other["id"], "/summary"), nil)["related_people"].(map[string]any)
	if related["count"] != float64(1) || related["records"].([]any)[0].(map[string]any)["person_id"] != dana["id"] {
		t.Errorf("Initech's related people: %v", related)
	}
	lists := c.get(ben, "GET", fmt.Sprint("/api/records/contact/", dana["id"], "/related"), nil)["list"].([]any)
	found := false
	for _, l := range lists {
		l := l.(map[string]any)
		if l["object"] == "account_person" && l["count"] == float64(1) {
			found = l["records"].([]any)[0].(map[string]any)["account_id"] == other["id"]
		}
	}
	if !found {
		t.Errorf("Dana's other accounts: %v", lists)
	}
}

// A stage says how many quiet days stall a deal there; the catalog carries it to every
// screen, and a number of days it cannot be is refused.
func TestAStageSaysWhenADealStalls(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	pipes := c.get(ana, "GET", "/api/setup/pipelines/opportunity", nil)["list"].([]any)
	p := pipes[0].(map[string]any)
	stage := p["stages"].([]any)[1].(map[string]any)
	stage["stall_days"] = 3
	c.get(ana, "PUT", "/api/setup/pipelines", p)
	for _, x := range c.get(ben, "GET", "/api/catalog", nil)["pipelines"].([]any) {
		for _, s := range x.(map[string]any)["stages"].([]any) {
			if s := s.(map[string]any); s["id"] == stage["id"] && s["stall_days"] != float64(3) {
				t.Errorf("the stage in the catalog: %v", s)
			}
		}
	}
	stage["stall_days"] = 0
	if status, said, _ := c.ask(ana, "PUT", "/api/setup/pipelines", p); status != 400 || !strings.Contains(said, "stalls after 1 to 365 days") {
		t.Errorf("a stage that stalls after no days: %d %s", status, said)
	}
	stage["stall_days"] = 3
	if status, _, _ := c.ask(ben, "PUT", "/api/setup/pipelines", p); status != 403 {
		t.Errorf("Ben set a stage's stall: %d", status)
	}
}
