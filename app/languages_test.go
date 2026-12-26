package app

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/llocal-app/crm/base/i18n"
	"github.com/llocal-app/crm/base/i18n/words"
)

// Words are kept in two layers: the foundation's in base/i18n and the CRM's over them in i18n.
var layers = []words.Layer{
	{Dir: "base", Not: []string{"i18n"}},
	{Dir: ".", Not: []string{"base", "evals", "scripts", "web/dist", "web/e2e", "web/example", "web/node_modules", "web/src/app/base", "web/src/app/ui"}},
}

func TestTheCatalog(t *testing.T) { words.Hold(t, nil, layers...) }

func TestNoWordsOutsideTheCatalog(t *testing.T) { words.Swept(t, 1846, layers...) }

// TestPolishSaysTheProof: the proof's second language has its own plurals and order.
func TestPolishSaysTheProof(t *testing.T) {
	waits := func(object string) i18n.Msg {
		return i18n.T("approval.waits", i18n.English()["approval.waits"], "object", object, "whom", "Bo Rhee", "team", "no", "days", 3)
	}
	if got, want := waits("Opportunity").In("en"), "This opportunity has waited 3 days for Bo Rhee to approve it, and can't be changed until they answer."; got != want {
		t.Errorf("en: %q, want %q", got, want)
	}
	if got, want := waits("Szansa").In("pl"), "Rekord „Szansa” od 3 dni czeka na zatwierdzenie i nie można go zmienić, dopóki nie padnie odpowiedź. Zatwierdza: Bo Rhee."; got != want {
		t.Errorf("pl: %q, want %q", got, want)
	}
	for n, want := range map[int]string{1: "1 artykuł", 3: "3 artykuły", 5: "5 artykułów", 22: "22 artykuły", 12: "12 artykułów"} {
		if got := i18n.T("help.home.articles", "", "n", n).In("pl"); got != want {
			t.Errorf("%d: %q, want %q", n, got, want)
		}
	}
	if got := i18n.Number("pl", 48500); got != "48 500" {
		t.Errorf("pl groups 48500 as %q", got)
	}
	if got := i18n.T("help.home.articles", "{n, plural, one {# article} other {# articles}}", "n", 2).In(i18n.Pseudo); !strings.HasPrefix(got, "[2 ȧřŧīƈŀḗş") {
		t.Errorf("the pseudo-locale says %q", got)
	}
}

// TestTheServerSpeaksTheReadersLanguage: a company that offers Polish has its refusals said in
// Polish to a person whose browser asks for it or who chose it, with the pattern and values for
// the screen to format; its help center in a customer's browser's language; and English to
// everyone else.
func TestTheServerSpeaksTheReadersLanguage(t *testing.T) {
	c := start(t)
	c.roster(ana, rep)
	week := []map[string]int{{"weekday": 1, "from_minute": 540, "to_minute": 1020}}
	if status, said, field := c.ask(ana, "PUT", "/api/setup/company", map[string]any{"name": "Northwind", "currency": "USD", "time_zone": "UTC", "hours": week, "languages": []string{"en", "xx"}}); status != 400 || field != "languages" {
		t.Errorf("a language the CRM has no words in: %d %s %s", status, field, said)
	}
	c.get(ana, "PUT", "/api/setup/company", map[string]any{"name": "Northwind", "currency": "USD", "time_zone": "UTC", "hours": week, "languages": []string{"en", "pl"}})
	if co := c.get(ana, "GET", "/api/catalog", nil)["company"].(map[string]any); co["language"] != "en" || fmt.Sprint(co["languages"]) != "[en pl]" {
		t.Errorf("the company's languages: %v", co)
	}
	c.get(ana, "PUT", "/api/setup/company", map[string]any{"name": "Northwind", "currency": "USD", "time_zone": "UTC", "hours": week})
	if co := c.get(ana, "GET", "/api/catalog", nil)["company"].(map[string]any); fmt.Sprint(co["languages"]) != "[en pl]" {
		t.Errorf("a save that leaves languages out kept them: %v", co)
	}

	an := c.number(ana)
	flow := c.get(ana, "POST", "/api/setup/flows", map[string]any{"name": "Discounts", "object": "opportunity", "trigger": "changed", "criteria": "ISCHANGED(Amount)",
		"steps": []map[string]any{{"do": "ask", "user": an, "message": "{{Name}}"}}})
	c.get(ana, "POST", fmt.Sprintf("/api/setup/flows/%.0f/switch", flow["id"]), map[string]any{"on": true})
	deal := c.get(rep, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Seats", "amount": 500000, "close_date": "2027-01-31"}})
	path := fmt.Sprintf("/api/records/opportunity/%.0f", deal["id"])
	c.get(rep, "PATCH", path, map[string]any{"values": map[string]any{"amount": 400000}})
	c.drain()
	if _, err := c.DB.Exec(`UPDATE approval SET requested_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now', '-3 days')`); err != nil {
		t.Fatal(err)
	}

	change := func(lang string) (string, string) {
		raw, _ := json.Marshal(map[string]any{"values": map[string]any{"name": "Mine"}})
		r := httptest.NewRequest("PATCH", path, strings.NewReader(string(raw)))
		c.sign(r, rep)
		r.Header.Set("Accept-Language", lang)
		w := httptest.NewRecorder()
		c.ServeHTTP(w, r)
		said, _ := url.QueryUnescape(w.Header().Get("X-Said"))
		return strings.TrimSpace(w.Body.String()), said
	}
	if body, said := change("de-DE,de"); body != "This opportunity has waited 3 days for Ana Ortiz to approve it, and can't be changed until they answer." ||
		!strings.Contains(said, `"days":3`) || !strings.Contains(said, `"whom":"Ana Ortiz"`) {
		t.Errorf("in English: %s / %s", body, said)
	}
	if body, said := change("pl-PL,pl;q=0.9"); body != "Rekord „Opportunity” od 3 dni czeka na zatwierdzenie i nie można go zmienić, dopóki nie padnie odpowiedź. Zatwierdza: Ana Ortiz." || !strings.Contains(said, "Zatwierdza: {team, select") {
		t.Errorf("in Polish: %s / %s", body, said)
	}
	c.get(rep, "PATCH", "/api/me/settings", map[string]any{"language": "en"})
	if body, _ := change("pl-PL"); !strings.HasPrefix(body, "This opportunity") {
		t.Errorf("a person's own choice is over their browser's: %s", body)
	}
	if status, _, field := c.ask(rep, "PATCH", "/api/me/settings", map[string]any{"language": "fr"}); status != 400 || field != "language" {
		t.Errorf("a language the company doesn't offer: %d %s", status, field)
	}
	c.get(rep, "PATCH", "/api/me/settings", map[string]any{"language": i18n.Pseudo})
	if body, _ := change(""); !strings.HasPrefix(body, "[Ŧħīş opportunity ħȧş ẇȧīŧḗḓ 3 ḓȧẏş ƒǿř Ana Ortiz") {
		t.Errorf("in the pseudo-locale: %s", body)
	}
	if me := c.get(rep, "GET", "/api/catalog", nil)["me"].(map[string]any); me["language"] != i18n.Pseudo || me["language_chosen"] != true {
		t.Errorf("the catalog says the person's language: %v", me)
	}

	help := func(lang string) string {
		r := httptest.NewRequest("GET", "/help", nil)
		r.Header.Set("Accept-Language", lang)
		r.Header.Set("X-Real-IP", "198.51.100.1")
		w := httptest.NewRecorder()
		c.ServeHTTP(w, r)
		return w.Body.String()
	}
	if page := help("pl"); !strings.Contains(page, `<html lang="pl" dir="ltr">`) || !strings.Contains(page, "<title>Pomoc · Northwind</title>") || !strings.Contains(page, "Nie ma jeszcze artykułów") || !strings.Contains(page, `placeholder="Szukaj w pomocy"`) {
		t.Errorf("the help center in Polish: %.2000s", page)
	}
	if page := help("fr-FR,fr"); !strings.Contains(page, `<html lang="en"`) || !strings.Contains(page, "How can we help?") {
		t.Errorf("the help center in English for a language not offered: %.600s", page)
	}
}
