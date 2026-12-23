package app

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// sendRaw sends a body as it is, as a person's browser.
func (c *crm) sendRaw(who signed, method, path, body string) (int, string, string) {
	c.t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	c.sign(r, who)
	w := httptest.NewRecorder()
	c.ServeHTTP(w, r)
	return w.Code, strings.TrimSpace(w.Body.String()), w.Header().Get("X-Fields")
}

// shareQuote shares a quote as someone who may change it and answers its customer's path.
func (c *crm) shareQuote(who signed, quote any) string {
	c.t.Helper()
	link := c.get(who, "POST", fmt.Sprint("/api/quotes/", quote, "/link"), nil)
	return strings.TrimPrefix(link["url"].(string), "https://crm.example.llocal.app")
}

// aQuote is a quote of Ben's for Acme, from a price book line at 5% off and a line by hand.
func (c *crm) aQuote(name string, values map[string]any) map[string]any {
	c.t.Helper()
	seat := c.get(ana, "POST", "/api/records/product", map[string]any{"values": map[string]any{"name": name + " seat"}})
	entry := c.get(ana, "POST", "/api/records/price_book_entry", map[string]any{"values": map[string]any{"price_book_id": 1, "product_id": seat["id"], "unit_price": 12000}})
	acme := c.get(ben, "POST", "/api/records/account", map[string]any{"values": map[string]any{"name": name + " Inc", "billing_city": "Denver", "billing_state": "CO"}})
	deal := c.get(ben, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": name, "close_date": "2099-01-31", "account_id": acme["id"]}})
	c.get(ben, "POST", fmt.Sprint("/api/opportunities/", deal["id"], "/products"), map[string]any{"lines": []map[string]any{{"entry_id": entry["id"], "quantity": 40, "discount_percent": 5}, {"name": "Onboarding", "unit_price": 50000}}})
	return c.get(ben, "POST", fmt.Sprint("/api/opportunities/", deal["id"], "/quote"), map[string]any{"values": values})["quote"].(map[string]any)
}

func (c *crm) quoteStatus(id any) string {
	c.t.Helper()
	return c.get(ben, "GET", fmt.Sprint("/api/records/quote/", id, "?fields=status"), nil)["status"].(string)
}

// A quote is a document its customer reads: the seller as Setup wrote it once, the buyer, its
// number as people write one, its days labelled, the lines with a discount only where there is
// one, the totals with tax, the terms, and a place to sign when it is printed.
func TestAQuoteIsADocument(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	settings := c.get(ana, "GET", "/api/setup/company", nil)
	settings["name"] = "Northwind"
	settings["quote_terms"] = "Net 30. Prices hold while the quote does."
	settings["document_address"] = "12 Ivinson Ave\nLaramie, WY 82070"
	settings["document_phone"] = "(307) 555-0142"
	settings["document_email"] = "sales@northwind.example"
	settings["document_tax_number"] = "EIN 12-3456789"
	settings["tax_rate"] = 6.6
	c.get(ana, "PUT", "/api/setup/company", settings)
	if status, said, field := c.ask(ana, "PUT", "/api/setup/company", map[string]any{"name": "N", "currency": "USD", "time_zone": "UTC", "document_email": "not an address"}); status != 400 || field != "document_email" {
		t.Errorf("a document email that is no address: %d %s %s", status, field, said)
	}
	if got := c.get(ana, "PUT", "/api/setup/company", map[string]any{"name": "Northwind", "currency": "USD", "time_zone": "UTC", "hours": []any{}}); got["document_address"] != settings["document_address"] || got["tax_rate"] != 6.6 {
		t.Errorf("what wasn't sent of the company's papers: %v", got)
	}
	q := c.aQuote("Acme: 40 seats", nil)
	if q["terms"] != "Net 30. Prices hold while the quote does." || !strings.HasPrefix(q["number"].(string), "Q-") || strings.HasPrefix(q["number"].(string), "Q-0") {
		t.Errorf("a new quote: %v %v", q["terms"], q["number"])
	}
	_, page, _ := c.ask(ben, "GET", fmt.Sprint("/api/quotes/", q["id"], "/page"), nil)
	for _, want := range []string{"Northwind", "12 Ivinson Ave", "Laramie, WY 82070", "(307) 555-0142", "sales@northwind.example", "Tax no. EIN 12-3456789", ">" + q["number"].(string) + "<",
		"Prepared", "Good until", "Acme: 40 seats Inc", "Denver, CO", "40 seats seat", "5% off", "$4,560", "Subtotal", "Tax at 6.6%", "$333.96", "Total", "Net 30. Prices hold",
		"Accepted by (name)", "Signature", "Page", "counter(pages)", "Print or save as PDF", "Ben Hale"} {
		if !strings.Contains(page, want) {
			t.Errorf("the quote's page lacks %q", want)
		}
	}
	// Prepared is the company's day: an evening in Denver is already tomorrow in UTC.
	settings["time_zone"] = "America/Denver"
	c.get(ana, "PUT", "/api/setup/company", settings)
	c.e.Now = func() time.Time { return time.Date(2026, 12, 7, 3, 0, 0, 0, time.UTC) }
	evening := c.aQuote("Eveningmark", nil)
	link := c.shareQuote(ben, evening["id"])
	c.visit("POST", link+"/accept", url.Values{"name": {"Dana Reyes"}}, "198.51.100.40")
	_, theirs, _ := c.visit("GET", link, nil, "198.51.100.40")
	c.e.Now = time.Now
	if !strings.Contains(theirs, "Dec 6, 2026") || strings.Contains(theirs, "Dec 7, 2026") {
		t.Errorf("a quote accepted on a Denver evening is not accepted that day: %.300s", theirs[strings.Index(theirs, "Accepted by"):])
	}
	if _, page, _ := c.ask(ben, "GET", fmt.Sprint("/api/quotes/", evening["id"], "/page"), nil); !strings.Contains(page, "Dec 6, 2026") || strings.Contains(page, "Dec 7, 2026") || !strings.Contains(page, "Jan 5, 2027") {
		t.Errorf("a quote made on a Denver evening is not prepared that day: %.400s", page[strings.Index(page, "Prepared"):])
	}
	// The line typed by hand has no discount: no "0% off", no minus.
	if strings.Contains(page, "0% off") || strings.Contains(page, "−") {
		t.Error("a line with no discount shows one")
	}
	// A logo, told by its bytes: an image is put on the page, anything else refused.
	png := "\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 64)
	if status, said, _ := c.sendRaw(ana, "PUT", "/api/setup/company/logo", "<svg onload=alert(1)>"); status != 400 {
		t.Errorf("an SVG as a logo: %d %s", status, said)
	}
	if status, said, _ := c.sendRaw(ana, "PUT", "/api/setup/company/logo", strings.Repeat("\x89PNG\r\n\x1a\n", 20000)); status != 400 {
		t.Errorf("a logo over 100 KB: %d %s", status, said)
	}
	if status, _, _ := c.sendRaw(ben, "PUT", "/api/setup/company/logo", png); status != 403 {
		t.Errorf("a rep set the logo: %d", status)
	}
	if status, said, _ := c.sendRaw(ana, "PUT", "/api/setup/company/logo", png); status != 204 {
		t.Fatalf("a logo: %d %s", status, said)
	}
	if _, page, _ := c.ask(ben, "GET", fmt.Sprint("/api/quotes/", q["id"], "/page"), nil); !strings.Contains(page, `src="data:image/png;base64,`) {
		t.Error("the logo is not on the page")
	}
	if c.get(ana, "GET", "/api/setup/company", nil)["has_logo"] != true {
		t.Error("Setup doesn't know there is a logo")
	}
}

// Every quote carries the company's tax: its rate on the lines that are taxed, worked out to the
// cent and never typed; a line or a customer that is exempt pays none, and the page says so. A draft
// follows a new rate; a quote already sent keeps the tax it was sent with.
func TestEveryQuoteCarriesTheCompanysTax(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	settings := c.get(ana, "GET", "/api/setup/company", nil)
	settings["tax_rate"] = 8.81
	c.get(ana, "PUT", "/api/setup/company", settings)
	if rate := c.get(ben, "GET", "/api/catalog", nil)["company"].(map[string]any)["tax_rate"]; rate != 8.81 {
		t.Errorf("a quote's lines are shown a tax of %v%%, not 8.81%%", rate)
	}
	if status, _, field := c.ask(ana, "PUT", "/api/setup/company", map[string]any{"name": "N", "currency": "USD", "time_zone": "UTC", "tax_rate": 8.815}); status != 400 || field != "tax_rate" {
		t.Errorf("a rate past two places: %d %s", status, field)
	}
	tax := func(q any) int64 {
		t.Helper()
		return int64(c.get(ben, "GET", fmt.Sprint("/api/records/quote/", q, "?fields=tax"), nil)["tax"].(float64))
	}
	// 40 seats at $120 less 5%, and $500 by hand: $5,060, and 8.81% of it.
	q := c.aQuote("Taxmark", nil)
	if got := tax(q["id"]); got != 44579 {
		t.Errorf("a quote's tax is %d, not 8.81%% of $5,060 to the cent", got)
	}
	if status, _, _ := c.ask(ben, "PATCH", fmt.Sprint("/api/records/quote/", q["id"]), map[string]any{"values": map[string]any{"tax": 1}, "was": map[string]any{}}); status != 400 {
		t.Errorf("a tax typed over the rate: %d", status)
	}
	lines := c.get(ben, "GET", fmt.Sprint("/api/records/quote_line_item?filter=", url.QueryEscape(fmt.Sprintf(`[{"field":"quote_id","op":"=","value":%v}]`, q["id"])), "&fields=name&sort=position"), nil)["records"].([]any)
	onboarding := lines[1].(map[string]any)["id"]
	c.get(ben, "PATCH", fmt.Sprint("/api/records/quote_line_item/", onboarding), map[string]any{"values": map[string]any{"is_tax_exempt": true}, "was": map[string]any{}})
	if got := tax(q["id"]); got != 40174 {
		t.Errorf("with Onboarding exempt the tax is %d, not 8.81%% of $4,560", got)
	}
	if _, page, _ := c.ask(ben, "GET", fmt.Sprint("/api/quotes/", q["id"], "/page"), nil); !strings.Contains(page, "No tax") || !strings.Contains(page, "Tax at 8.81%") || !strings.Contains(page, "$401.74") {
		t.Error("the page does not say which line is untaxed, or the rate on the rest")
	}
	// Sent, it keeps its tax through a new rate; a draft follows it.
	c.shareQuote(ben, q["id"])
	draft := c.aQuote("Draftmark", nil)
	settings["tax_rate"] = 5
	c.get(ana, "PUT", "/api/setup/company", settings)
	if sent, now := tax(q["id"]), tax(draft["id"]); sent != 40174 || now != 25300 {
		t.Errorf("after the rate moved to 5%%: the sent quote's tax is %d, the draft's %d", sent, now)
	}
	// A customer that is exempt: no tax on any of its quotes, and the page says why.
	account := c.get(ben, "GET", fmt.Sprint("/api/records/quote/", draft["id"], "?fields=opportunity_id.account_id"), nil)["opportunity_id.account_id"]
	c.get(ben, "PATCH", fmt.Sprint("/api/records/account/", account), map[string]any{"values": map[string]any{"is_tax_exempt": true}, "was": map[string]any{}})
	if got := tax(draft["id"]); got != 0 {
		t.Errorf("an exempt customer's quote is taxed %d", got)
	}
	if _, page, _ := c.ask(ben, "GET", fmt.Sprint("/api/quotes/", draft["id"], "/page"), nil); !strings.Contains(page, "Exempt") || strings.Contains(page, "Tax at") {
		t.Error("an exempt customer's page does not say it is exempt")
	}
}

// A quote's money is exact: 8.81% of $8,800 is $775.28, kept to the cent, and its total is its
// subtotal, tax and shipping to the cent, written with its cents wherever a customer reads it.
func TestAQuotesTaxIsToTheCent(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	settings := c.get(ana, "GET", "/api/setup/company", nil)
	settings["tax_rate"] = 8.81
	c.get(ana, "PUT", "/api/setup/company", settings)
	deal := c.get(ben, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Bar refit", "close_date": "2099-01-31"}})
	c.get(ben, "POST", fmt.Sprint("/api/opportunities/", deal["id"], "/products"), map[string]any{"lines": []map[string]any{{"name": "Install", "unit_price": 240000}, {"name": "Ice machine", "unit_price": 640000}}})
	q := c.get(ben, "POST", fmt.Sprint("/api/opportunities/", deal["id"], "/quote"), map[string]any{"values": map[string]any{"shipping": 12345}})["quote"].(map[string]any)
	got := c.get(ben, "GET", fmt.Sprint("/api/records/quote/", q["id"], "?fields=total,tax,shipping,grand_total"), nil)
	if got["tax"] != float64(77528) {
		t.Errorf("8.81%% of $8,800 is stored as %v, not 77528", got["tax"])
	}
	if got["grand_total"] != got["total"].(float64)+got["tax"].(float64)+got["shipping"].(float64) || got["grand_total"] != float64(969873) {
		t.Errorf("subtotal, tax and shipping %v + %v + %v come to %v", got["total"], got["tax"], got["shipping"], got["grand_total"])
	}
	_, page, _ := c.ask(ben, "GET", fmt.Sprint("/api/quotes/", q["id"], "/page"), nil)
	for _, want := range []string{"$8,800.00", "$775.28", "$123.45", "$9,698.73", "$2,400.00", "Tax at 8.81%"} {
		if !strings.Contains(page, want) {
			t.Errorf("the quote's page lacks %q", want)
		}
	}
}

// A quote's life: shared it is Sent, opened by a stranger it is Viewed (a colleague opening it
// is no view), a question lands on its timeline and its owner's bell, and an acceptance with
// a typed name makes it Accepted, keeping who, when and from where, once.
func TestAQuotesLife(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	q := c.aQuote("Lifemark", nil)
	if s := c.quoteStatus(q["id"]); s != "Draft" {
		t.Fatalf("a new quote is %s", s)
	}
	page := c.shareQuote(ben, q["id"])
	if s := c.quoteStatus(q["id"]); s != "Sent" {
		t.Errorf("a shared quote is %s", s)
	}
	if again := c.shareQuote(ben, q["id"]); again != page {
		t.Errorf("the same quote shared twice is two links: %s %s", page, again)
	}
	c.ask(ben, "POST", page+"/seen", nil)
	if s := c.quoteStatus(q["id"]); s != "Sent" {
		t.Errorf("a colleague's look made it %s", s)
	}
	status, body, _ := c.visit("GET", page, nil, "198.51.100.20")
	if status != 200 || !strings.Contains(body, "Accept quote") || !strings.Contains(body, "Ask a question") || !strings.Contains(body, "Decline") {
		t.Fatalf("the customer's page: %d %.400s", status, body)
	}
	for _, claim := range []string{"signature is binding", "legally", "e-sign", "electronic signature"} {
		if strings.Contains(strings.ToLower(body), claim) {
			t.Errorf("the page claims %q", claim)
		}
	}
	c.visit("POST", page+"/seen", url.Values{}, "198.51.100.20")
	c.visit("POST", page+"/seen", url.Values{}, "198.51.100.20")
	life := c.get(ben, "GET", fmt.Sprint("/api/quotes/", q["id"], "/life"), nil)
	v := life["versions"].([]any)[0].(map[string]any)
	if c.quoteStatus(q["id"]) != "Viewed" || v["views"] != float64(2) || v["viewed_at"] == nil || life["changed"] != false {
		t.Errorf("after two looks: %s %v", c.quoteStatus(q["id"]), life)
	}

	if status, _, to := c.visit("POST", page+"/ask", url.Values{"question": {"Can the install be the week of January 11?"}}, "198.51.100.20"); status != 303 || !strings.Contains(to, "done=asked") {
		t.Errorf("a question: %d %s", status, to)
	}
	timeline := fmt.Sprint(c.get(ben, "GET", fmt.Sprint("/api/records/quote/", q["id"], "/timeline"), nil))
	if !strings.Contains(timeline, "week of January 11") {
		t.Errorf("the question is not on the quote's timeline: %.600s", timeline)
	}
	if !strings.Contains(fmt.Sprint(c.get(ben, "GET", fmt.Sprint("/api/records/opportunity/", q["opportunity_id"], "/timeline"), nil)), "week of January 11") {
		t.Error("the question is not on the deal's timeline")
	}
	bell := fmt.Sprint(c.get(ben, "GET", "/api/notifications", nil))
	if !strings.Contains(bell, "kind:quote") || !strings.Contains(bell, "body:asked") {
		t.Errorf("Ben was not told of the question: %.400s", bell)
	}

	if status, body, _ := c.visit("POST", page+"/accept", url.Values{"name": {"   "}}, "198.51.100.20"); status != 400 || !strings.Contains(body, "Type your name") {
		t.Errorf("an acceptance with no name: %d", status)
	}
	if status, _, _ := c.visit("POST", page+"/accept", url.Values{"name": {"Dana Reyes"}}, "198.51.100.20"); status != 303 {
		t.Fatalf("an acceptance: %d", status)
	}
	if s := c.quoteStatus(q["id"]); s != "Accepted" {
		t.Errorf("an accepted quote is %s", s)
	}
	v = c.get(ben, "GET", fmt.Sprint("/api/quotes/", q["id"], "/life"), nil)["versions"].([]any)[0].(map[string]any)
	if v["answer"] != "accepted" || v["answered_by"] != "Dana Reyes" || v["answered_from"] != "198.51.100.20" || v["answered_at"] == nil || v["amount"] != float64(506000) {
		t.Errorf("what is kept of the acceptance: %v", v)
	}
	if !strings.Contains(fmt.Sprint(c.get(ben, "GET", "/api/notifications", nil)), "body:accepted") {
		t.Error("Ben was not told of the acceptance")
	}
	_, body, _ = c.visit("GET", page, nil, "198.51.100.20")
	if !strings.Contains(body, "Accepted by Dana Reyes") || !strings.Contains(body, "Print the accepted copy") || strings.Contains(body, `action="`+page+`/accept"`) {
		t.Errorf("the page after the acceptance: %.300s", body)
	}
	// Once: neither a second acceptance nor a decline changes what was agreed.
	c.visit("POST", page+"/accept", url.Values{"name": {"Someone Else"}}, "198.51.100.21")
	c.visit("POST", page+"/decline", url.Values{"reason": {"Changed my mind"}}, "198.51.100.21")
	if v := c.get(ben, "GET", fmt.Sprint("/api/quotes/", q["id"], "/life"), nil)["versions"].([]any)[0].(map[string]any); v["answered_by"] != "Dana Reyes" || c.quoteStatus(q["id"]) != "Accepted" {
		t.Errorf("a second answer changed the first: %v", v)
	}
	// What was agreed stands: the quote changed is not shared again.
	line := c.get(ben, "GET", fmt.Sprint("/api/records/quote_line_item?filter=", url.QueryEscape(fmt.Sprintf(`[{"field":"quote_id","op":"=","value":%v}]`, q["id"]))), nil)["records"].([]any)[0].(map[string]any)
	c.get(ben, "PATCH", fmt.Sprint("/api/records/quote_line_item/", line["id"]), map[string]any{"values": map[string]any{"quantity": 41}})
	if status, _, _ := c.ask(ben, "POST", fmt.Sprint("/api/quotes/", q["id"], "/link"), nil); status != 409 {
		t.Errorf("an accepted quote changed and shared again: %d", status)
	}
}

// Changing a shared quote's lines makes the next share a new version. The old link shows what
// it was sent with, marked changed, and can't be accepted; declining with a reason puts the
// reason on the timeline; a quote withdrawn or expired can't be accepted either.
func TestAChangedQuoteIsANewVersion(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	q := c.aQuote("Versionmark", nil)
	old := c.shareQuote(ben, q["id"])
	line := c.get(ben, "GET", fmt.Sprint("/api/records/quote_line_item?filter=", url.QueryEscape(fmt.Sprintf(`[{"field":"quote_id","op":"=","value":%v}]`, q["id"]))), nil)["records"].([]any)[0].(map[string]any)
	c.get(ben, "PATCH", fmt.Sprint("/api/records/quote_line_item/", line["id"]), map[string]any{"values": map[string]any{"quantity": 50}})
	if life := c.get(ben, "GET", fmt.Sprint("/api/quotes/", q["id"], "/life"), nil); life["changed"] != true {
		t.Errorf("a quote changed since it was sent: %v", life)
	}
	_, body, _ := c.visit("GET", old, nil, "198.51.100.30")
	if !strings.Contains(body, "changed since it was sent") || !strings.Contains(body, "$500") || strings.Contains(body, "$25,000") || strings.Contains(body, "Accept quote") {
		t.Errorf("the old link after a change: %.500s", body)
	}
	if status, _, _ := c.visit("POST", old+"/accept", url.Values{"name": {"Dana"}}, "198.51.100.30"); status != 303 || c.quoteStatus(q["id"]) == "Accepted" {
		t.Errorf("a changed quote was accepted: %d %s", status, c.quoteStatus(q["id"]))
	}
	fresh := c.shareQuote(ben, q["id"])
	if fresh == old {
		t.Fatal("a changed quote shared again kept its link")
	}
	if life := c.get(ben, "GET", fmt.Sprint("/api/quotes/", q["id"], "/life"), nil); len(life["versions"].([]any)) != 2 || life["changed"] != false {
		t.Errorf("two versions: %v", life)
	}
	if _, body, _ := c.visit("GET", old, nil, "198.51.100.30"); !strings.Contains(body, "changed since it was sent") || strings.Contains(body, "$25,000") {
		t.Error("the old link after the new version moved")
	}
	if _, body, _ := c.visit("GET", fresh, nil, "198.51.100.30"); !strings.Contains(body, "$25,000") || !strings.Contains(body, "Accept quote") {
		t.Errorf("the new link: %s", body[strings.Index(body, "<body"):])
	}
	c.visit("POST", fresh+"/decline", url.Values{"reason": {"Over our budget this quarter."}}, "198.51.100.30")
	if c.quoteStatus(q["id"]) != "Declined" || !strings.Contains(fmt.Sprint(c.get(ben, "GET", fmt.Sprint("/api/records/quote/", q["id"], "/timeline"), nil)), "Over our budget") {
		t.Errorf("a decline with a reason: %s", c.quoteStatus(q["id"]))
	}

	// Withdrawn: the link says so and takes no acceptance.
	w := c.aQuote("Withdrawmark", nil)
	link := c.shareQuote(ben, w["id"])
	if status, said, _ := c.ask(ben, "POST", fmt.Sprint("/api/quotes/", w["id"], "/withdraw"), nil); status != 204 {
		t.Fatalf("withdraw: %d %s", status, said)
	}
	if _, body, _ := c.visit("GET", link, nil, "198.51.100.31"); !strings.Contains(body, "withdrew this quote") || strings.Contains(body, "Accept quote") {
		t.Errorf("a withdrawn quote's link: %.300s", body)
	}
	c.visit("POST", link+"/accept", url.Values{"name": {"Dana"}}, "198.51.100.31")
	if c.quoteStatus(w["id"]) != "Draft" {
		t.Errorf("a withdrawn quote is %s", c.quoteStatus(w["id"]))
	}

	// Expired: the quote stays readable, says when it ran out and how to reach the seller.
	// Made in early January 2020, good for the month: a quote is never good until before the day it is prepared.
	if status, said, _ := c.ask(ben, "POST", fmt.Sprint("/api/opportunities/", c.aQuote("Earlymark", nil)["opportunity_id"], "/quote"), map[string]any{"values": map[string]any{"expiration_date": "2020-01-31"}}); status != 400 || !strings.Contains(said, "Good until can’t be before") {
		t.Errorf("a quote good until a day before it was prepared: %d %s", status, said)
	}
	c.e.Now = func() time.Time { return time.Date(2020, 1, 3, 15, 0, 0, 0, time.UTC) }
	x := c.aQuote("Expiremark", map[string]any{"expiration_date": "2020-01-31"})
	c.e.Now = time.Now
	link = c.shareQuote(ben, x["id"])
	_, body, _ = c.visit("GET", link, nil, "198.51.100.32")
	if !strings.Contains(body, "Expired on Jan 31, 2020") || !strings.Contains(body, "Expiremark seat") || !strings.Contains(body, "Ask for a new one") || strings.Contains(body, "Accept quote") {
		t.Errorf("an expired quote's link: %.300s", body)
	}
	c.visit("POST", link+"/accept", url.Values{"name": {"Dana"}}, "198.51.100.32")
	if c.quoteStatus(x["id"]) == "Accepted" {
		t.Error("an expired quote was accepted")
	}
	// The night's job marks it Expired.
	if _, err := c.DB.Exec(`UPDATE job SET run_at = ? WHERE kind = 'quote_expiry'`, time.Now().UTC().Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	c.work()
	if s := c.quoteStatus(x["id"]); s != "Expired" {
		t.Errorf("after the night's job an expired quote is %s", s)
	}
}

// A quote's link, as a stranger tries it: a forged or changed token, another quote's, a write
// where none is taken; and a field hidden from the quote's owner, which neither their page nor
// the customer's shows. Someone who may not change the quote shares nothing, withdraws nothing,
// and someone who may not read it reads nothing of its life.
func TestAQuotesLinkShowsOnlyThatQuote(t *testing.T) {
	c := start(t)
	wes := signed{ID: "w35", Name: "Wes Tran", Email: "wes@northwind.example", Groups: []string{"East"}, Roles: []string{"sales"}}
	c.roster(ana, ben, wes)
	quote := func(name string) map[string]any {
		deal := c.get(ben, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": name, "close_date": "2099-01-31"}})
		c.get(ben, "POST", fmt.Sprint("/api/opportunities/", deal["id"], "/products"), map[string]any{"lines": []map[string]any{{"name": name + " line", "unit_price": 100}}})
		return c.get(ben, "POST", fmt.Sprint("/api/opportunities/", deal["id"], "/quote"), map[string]any{"values": map[string]any{"shipping": 98765}})["quote"].(map[string]any)
	}
	mine, theirs := quote("Mine"), quote("Privmark")
	if status, said, _ := c.ask(ana, "PATCH", "/api/setup/access/fields/quote/shipping", map[string]any{"roles": map[string]string{"sales": "hidden", "manager": "hidden"}}); status != 204 {
		t.Fatal(said)
	}
	page := c.shareQuote(ben, mine["id"])
	status, body, _ := c.visit("GET", page, nil, "198.51.100.3")
	if status != 200 || !strings.Contains(body, "Mine line") || strings.Contains(body, "987.65") || strings.Contains(body, "Shipping") {
		t.Fatalf("the customer's page, with shipping hidden from its owner: %d %s", status, body[strings.Index(body, "<article"):])
	}
	if _, own, _ := c.ask(ben, "GET", fmt.Sprint("/api/quotes/", mine["id"], "/page"), nil); strings.Contains(own, "987.65") {
		t.Error("the owner's page shows what is hidden from them")
	}
	token := strings.TrimPrefix(page, "/quotes/")
	id, mac, _ := strings.Cut(token, "-")
	forged := []string{fmt.Sprintf("%.0f-%s", theirs["id"], mac), "0" + token, id + "-" + mac[:16], id + "-" + strings.ToUpper(mac), id + "-", token + "0", id, "-" + mac,
		"../" + token, fmt.Sprintf("%.0f-%s", theirs["id"], strings.Repeat("0", 32)), strings.Repeat("9", 70)}
	for i, f := range forged {
		if status, body, _ := c.visit("GET", "/quotes/"+url.PathEscape(f), nil, "198.51.100.4"); status != 404 || strings.Contains(body, "Privmark") || strings.Contains(body, "Mine") {
			t.Errorf("GET /quotes/%s: %d %.200s", f, status, body)
		}
		for _, act := range []string{"/accept", "/decline", "/ask", "/seen"} {
			if status, _, _ := c.visit("POST", "/quotes/"+url.PathEscape(f)+act, url.Values{"name": {"Eve"}, "question": {"Evemark"}}, fmt.Sprint("203.0.113.", i)); status != 404 {
				t.Errorf("POST /quotes/%s%s: %d", f, act, status)
			}
		}
	}
	if n := c.count(`SELECT count(*) FROM item WHERE body = 'Evemark'`); n != 0 || c.quoteStatus(theirs["id"]) != "Draft" {
		t.Errorf("a forged link wrote: %d items, %s", n, c.quoteStatus(theirs["id"]))
	}
	if status, _, _ := c.visit("POST", page, url.Values{"x": {"y"}}, "198.51.100.4"); status != 405 {
		t.Errorf("a write to a quote's page: %d", status)
	}
	w := httptest.NewRecorder()
	c.ServeHTTP(w, httptest.NewRequest("GET", page, nil))
	headers := w.Header()
	if !strings.Contains(headers.Get("Content-Security-Policy"), "frame-ancestors 'none'") || headers.Get("Cache-Control") != "no-store" || headers.Get("X-Robots-Tag") != "noindex" {
		t.Errorf("the page's headers: %v", headers)
	}
	// Wes, in another team, may not read Ben's quote: no page, no share, no life, no withdraw, no PDF.
	for _, p := range []string{"GET /page", "POST /link", "GET /life", "POST /withdraw", "POST /pdf"} {
		method, path, _ := strings.Cut(p, " ")
		if status, said, _ := c.ask(wes, method, fmt.Sprint("/api/quotes/", mine["id"], path), nil); status != 404 || strings.Contains(said, "Mine") {
			t.Errorf("Wes, %s: %d %s", p, status, said)
		}
	}
	if status, _, _ := c.ask(signed{}, "GET", fmt.Sprint("/api/quotes/", mine["id"], "/page"), nil); status != 401 {
		t.Errorf("nobody signed in, the owner's page: %d", status)
	}
	// Deleted: the link stops, and takes nothing.
	c.ask(ben, "DELETE", fmt.Sprint("/api/records/quote/", mine["id"]), nil)
	if status, body, _ := c.visit("GET", page, nil, "198.51.100.3"); status != 404 || strings.Contains(body, "Mine line") {
		t.Errorf("a deleted quote's page: %d %.200s", status, body)
	}
	if status, _, _ := c.visit("POST", page+"/ask", url.Values{"question": {"Evemark"}}, "198.51.100.41"); status != 404 {
		t.Errorf("a question on a deleted quote: %d", status)
	}
}

// A deal marked won on its accepted quote takes the quote's lines as its products, a line added
// to the quote after it was made included, and its amount is their total. A quote its
// customer has not accepted marks nothing.
func TestADealWonOnItsAcceptedQuote(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	deal := c.get(ben, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Kiosks", "close_date": "2099-01-31"}})
	c.get(ben, "POST", fmt.Sprint("/api/opportunities/", deal["id"], "/products"), map[string]any{"lines": []map[string]any{{"name": "Kiosk", "quantity": 2, "unit_price": 30000}}})
	q := c.get(ben, "POST", fmt.Sprint("/api/opportunities/", deal["id"], "/quote"), map[string]any{"values": map[string]any{}})["quote"].(map[string]any)
	c.get(ben, "POST", fmt.Sprint("/api/quotes/", q["id"], "/products"), map[string]any{"lines": []map[string]any{{"name": "Install", "unit_price": 15000}}})
	products := func() (names []any) {
		for _, l := range c.get(ben, "GET", fmt.Sprint("/api/records/opportunity_line_item?sort=position&filter=", url.QueryEscape(fmt.Sprintf(`[{"field":"opportunity_id","op":"=","value":%v}]`, deal["id"]))), nil)["records"].([]any) {
			names = append(names, l.(map[string]any)["name"])
		}
		return names
	}
	read := func() map[string]any {
		return c.get(ben, "GET", fmt.Sprint("/api/records/opportunity/", deal["id"], "?fields=amount,is_closed,is_won"), nil)
	}
	won := fmt.Sprint("/api/quotes/", q["id"], "/won")

	c.shareQuote(ben, q["id"])
	if status, said, _ := c.ask(ben, "POST", won, nil); status != 409 || fmt.Sprint(products()) != "[Kiosk]" || read()["is_closed"] != false || read()["amount"] != float64(60000) {
		t.Errorf("won on a quote not accepted: %d %s, the deal %v %v", status, said, products(), read())
	}
	if status, _, _ := c.visit("POST", c.shareQuote(ben, q["id"])+"/accept", url.Values{"name": {"Dana Reyes"}}, "198.51.100.20"); status != 303 {
		t.Fatalf("an acceptance: %d", status)
	}
	got := c.get(ben, "POST", won, nil)
	if record := got["record"].(map[string]any); got["moved"] != true || record["is_won"] != true || record["amount"] != float64(75000) {
		t.Errorf("won on the accepted quote: %v", got)
	}
	if fmt.Sprint(products()) != "[Kiosk Install]" || read()["amount"] != float64(75000) {
		t.Errorf("the won deal's products: %v %v", products(), read())
	}
	if status, said, _ := c.ask(ben, "POST", won, nil); status != 409 {
		t.Errorf("won again: %d %s", status, said)
	}
}

// Send the quote: the mail is written on its opportunity to its contact, in the quote's words
// with a place where its link goes, and its PDF is a file on the opportunity, made once for the
// quote as it is. Sending shares the quote, so it is Sent, the link in the mail opens the version
// sent, and the PDF goes with it. Without a mailbox the send is refused and the quote stays a
// Draft.
func TestAQuoteGoesByMail(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	q := c.aQuote("Mailmark ovens", nil)
	quote, deal, number := q["id"], q["opportunity_id"], q["number"].(string)
	dana := c.get(ben, "POST", "/api/records/contact", map[string]any{"values": map[string]any{"first_name": "Dana", "last_name": "Diaz", "email": "dana@acme.example"}})
	c.get(ben, "PATCH", fmt.Sprint("/api/records/quote/", quote), map[string]any{"values": map[string]any{"contact_id": dana["id"]}})

	pdf := c.get(ben, "POST", fmt.Sprint("/api/quotes/", quote, "/pdf"), nil)
	if pdf["record_id"] != deal || pdf["name"] != number+" Mailmark ovens.pdf" || pdf["media_type"] != "application/pdf" {
		t.Fatalf("the quote's PDF: %v", pdf)
	}
	if again := c.get(ben, "POST", fmt.Sprint("/api/quotes/", quote, "/pdf"), nil); again["id"] != pdf["id"] {
		t.Errorf("the same PDF made twice is two files: %v and %v", pdf["id"], again["id"])
	}
	body := c.raw(ben, fmt.Sprint("/api/files/", pdf["id"]))
	for _, want := range []string{"%PDF-1.4", "/Count 1", "(" + number + ")", "(Mailmark ovens)", "(Onboarding)", "(Total)", "(Page 1 of 1)", "%%EOF"} {
		if !strings.Contains(body, want) {
			t.Errorf("the PDF lacks %q", want)
		}
	}

	draft := c.get(ben, "POST", "/api/mail/draft", map[string]any{"record_id": deal, "person_id": dana["id"], "quote_id": quote})
	if draft["subject"] != "Quote "+number+": Mailmark ovens" || !strings.HasPrefix(draft["body"].(string), "Hello Dana,") || !strings.Contains(draft["body"].(string), "{{Quote.Link}}") ||
		fmt.Sprint(draft["unfilled"]) != "[]" || fmt.Sprint(draft["to"]) != "[dana@acme.example]" {
		t.Errorf("the quote's mail as it is drafted: %v", draft)
	}
	other := c.get(ben, "POST", "/api/records/opportunity", map[string]any{"values": map[string]any{"name": "Another", "close_date": "2099-01-31"}})
	if status, _, field := c.ask(ben, "POST", "/api/mail/draft", map[string]any{"record_id": other["id"], "quote_id": quote}); status != 400 || field != "quote_id" {
		t.Errorf("a quote sent from another opportunity: %d %s", status, field)
	}
	send := map[string]any{"record_id": deal, "to": []string{"dana@acme.example"}, "subject": draft["subject"], "body": draft["body"], "quote_id": quote, "file_ids": []any{pdf["id"]}}
	if status, _, _ := c.ask(ben, "POST", "/api/mail/send", send); status != 409 || c.quoteStatus(quote) != "Draft" {
		t.Errorf("sent with no mailbox: %d, the quote %s", status, c.quoteStatus(quote))
	}

	c.get(ana, "POST", "/api/connections/practice", map[string]any{})
	c.get(ana, "POST", "/api/mail/send", send)
	if c.quoteStatus(quote) != "Sent" {
		t.Errorf("a quote mailed is %s", c.quoteStatus(quote))
	}
	c.sync()
	went := c.e.StandIn.Sent("ana@northwind.example")
	if len(went) != 1 || strings.Contains(went[0].Text, "{{") || len(went[0].Files) != 1 || went[0].Files[0].Name != number+" Mailmark ovens.pdf" {
		t.Fatalf("what went: %+v", went)
	}
	at := strings.Index(went[0].Text, "https://crm.example.llocal.app/quotes/")
	if at < 0 {
		t.Fatalf("the mail has no link: %s", went[0].Text)
	}
	link := strings.TrimPrefix(strings.Fields(went[0].Text[at:])[0], "https://crm.example.llocal.app")
	if status, page, _ := c.visit("GET", link, nil, "198.51.100.7"); status != 200 || !strings.Contains(page, number) {
		t.Errorf("the link in the mail: %d", status)
	}
	if !strings.Contains(c.raw(ben, fmt.Sprint("/api/records/opportunity/", deal, "/timeline")), "Quote "+number) {
		t.Error("the mail is not on the opportunity's timeline")
	}
}

// A look at a quote after it ran out is counted, but it is no view of it while it stood: its
// path keeps its days in order (Sent, then Expired), and it never becomes Viewed.
func TestALookAfterAQuoteRanOutIsNoView(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	c.e.Now = func() time.Time { return time.Date(2026, 11, 20, 17, 0, 0, 0, time.UTC) }
	q := c.aQuote("Lookmark", map[string]any{"expiration_date": "2026-12-01"})
	path := c.shareQuote(ben, q["id"])
	c.e.Now = func() time.Time { return time.Date(2026, 12, 8, 17, 0, 0, 0, time.UTC) }
	if status, _, _ := c.visit("POST", path+"/seen", nil, "198.51.100.8"); status >= 300 {
		t.Fatalf("the look: %d", status)
	}
	v := c.get(ben, "GET", fmt.Sprint("/api/quotes/", q["id"], "/life"), nil)["versions"].([]any)[0].(map[string]any)
	if v["views"] != float64(1) || v["viewed_at"] != nil || c.quoteStatus(q["id"]) == "Viewed" {
		t.Errorf("looked at after it ran out: %v views, viewed %v, %s", v["views"], v["viewed_at"], c.quoteStatus(q["id"]))
	}
}
