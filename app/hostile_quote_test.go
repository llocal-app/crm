package app

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

// A quote's page driven by someone out to break it: what they type, how often, how big, from
// which address they claim to be, and two acceptances at once.

// What a stranger types is limited and never markup: a name of control characters, of text
// that turns around, or too long is refused; one with markup in it is kept as text and shown
// as text.
func TestWhatAStrangerTypesOnAQuoteIsText(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	q := c.aQuote("Typemark", nil)
	page := c.shareQuote(ben, q["id"])
	for i, name := range []string{"\x00\x01", "Dana‮YeR", strings.Repeat("D", 121), "", "‏‎"} {
		if status, _, _ := c.visit("POST", page+"/accept", url.Values{"name": {name}}, fmt.Sprint("198.51.100.", 60+i)); status != 400 {
			t.Errorf("a name %q: %d", name, status)
		}
	}
	for i, question := range []string{strings.Repeat("why ", 600), " \n\t ", "\x07bell"} {
		if status, _, _ := c.visit("POST", page+"/ask", url.Values{"question": {question}}, fmt.Sprint("198.51.100.", 70+i)); status != 400 {
			t.Errorf("a question %.20q: %d", question, status)
		}
	}
	if status, _, _ := c.visit("POST", page+"/ask", url.Values{"question": {strings.Repeat("x", 40<<10)}}, "198.51.100.75"); status != 400 {
		t.Errorf("a body over the limit: %d", status)
	}
	if n := c.count(`SELECT count(*) FROM item i JOIN conversation_link l ON l.conversation_id = i.conversation_id WHERE l.record_id = ?`, q["id"]); n != 0 {
		t.Errorf("%d refused questions were kept", n)
	}
	c.visit("POST", page+"/accept", url.Values{"name": {`<script>alert(1)</script> Dana`}}, "198.51.100.76")
	_, body, _ := c.visit("GET", page, nil, "198.51.100.76")
	if strings.Contains(body, "<script>alert(1)") || !strings.Contains(body, "&lt;script&gt;alert(1)&lt;/script&gt; Dana") {
		t.Errorf("a name with markup on the page: %.200s", body[strings.Index(body, "band"):])
	}
}

// The address an answer is kept with is the one nginx saw, never one the request names; a
// flood from one address is stopped; a version takes twenty questions at most.
func TestAQuotesAnswersAreLimited(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	q := c.aQuote("Floodmark", nil)
	page := c.shareQuote(ben, q["id"])
	limited := 0
	for range 25 {
		if status, _, _ := c.visit("POST", page+"/ask", url.Values{"question": {"Again?"}}, "198.51.100.80"); status == 429 {
			limited++
		}
	}
	if limited != 5 {
		t.Errorf("25 questions from one address in an hour: %d stopped", limited)
	}
	for i := range 5 {
		if status, body, _ := c.visit("POST", page+"/ask", url.Values{"question": {"More?"}}, fmt.Sprint("198.51.100.", 90+i)); status != 429 {
			t.Errorf("question %d past twenty on a version: %d %.100s", 21+i, status, body)
		}
	}
	if n := c.count(`SELECT questions FROM quote_version WHERE quote_id = ?`, q["id"]); n != 20 {
		t.Errorf("a version took %d questions", n)
	}
	if n := c.count(`SELECT count(*) FROM notification WHERE kind = 'quote' AND record_id = ?`, q["id"]); n != 20 {
		t.Errorf("its owner was told %d times", n)
	}
	r := httptest.NewRequest("POST", page+"/accept", strings.NewReader(url.Values{"name": {"Dana Reyes"}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("X-Real-IP", "198.51.100.99")
	r.Header.Set("X-Forwarded-For", "10.0.0.1")
	c.ServeHTTP(httptest.NewRecorder(), r)
	if v := c.get(ben, "GET", fmt.Sprint("/api/quotes/", q["id"], "/life"), nil)["versions"].([]any)[0].(map[string]any); v["answered_from"] != "198.51.100.99" {
		t.Errorf("the acceptance was kept from %v", v["answered_from"])
	}
}

// Two acceptances at once, by two people: one is kept, and its owner is told once.
func TestAQuoteIsAcceptedOnce(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	q := c.aQuote("Racemark", nil)
	page := c.shareQuote(ben, q["id"])
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := httptest.NewRequest("POST", page+[]string{"/accept", "/decline"}[i%2], strings.NewReader(url.Values{"name": {fmt.Sprint("Taker ", i)}}.Encode()))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			r.Header.Set("X-Real-IP", fmt.Sprint("198.51.100.", 110+i))
			c.ServeHTTP(httptest.NewRecorder(), r)
		}()
	}
	wg.Wait()
	if n := c.count(`SELECT count(*) FROM quote_version WHERE quote_id = ? AND answer IS NOT NULL`, q["id"]); n != 1 {
		t.Errorf("%d answers kept", n)
	}
	if n := c.count(`SELECT count(*) FROM notification WHERE kind = 'quote' AND record_id = ?`, q["id"]); n != 1 {
		t.Errorf("its owner was told %d times", n)
	}
	// A second share of the same quote is the same version: nothing answered is opened again.
	again := c.shareQuote(ben, q["id"])
	if again != page {
		t.Errorf("sharing an answered quote again made a new link")
	}
}
