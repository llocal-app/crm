package app

import (
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// Whatever a stranger's link holds, a page of meetings or mail says what happened and offers
// what a stranger can do: pick another time, or write to the company at its public address.
// It never leads into the CRM (its Help included) and never shows what the link held.

var inward = regexp.MustCompile(`(?:href|action)="(/[^"]*)"`)

func strangerSees(t *testing.T, what, page string) {
	t.Helper()
	for _, m := range inward.FindAllStringSubmatch(page, -1) {
		if !strings.HasPrefix(m[1], "/book/") && !strings.HasPrefix(m[1], "/unsubscribe/") {
			t.Errorf("%s leads a stranger to %s", what, m[1])
		}
	}
	for _, inside := range []string{"Go to Help", "<script>alert", "/etc/", "Secretmark", "/api/"} {
		if strings.Contains(page, inside) {
			t.Errorf("%s shows %q", what, inside)
		}
	}
}

func TestAStrangerIsNeverLeftAtADeadEnd(t *testing.T) {
	c, _ := google(t)
	if _, err := c.DB.Exec(`UPDATE company SET document_email = 'hello@northwind.example'`); err != nil {
		t.Fatal(err)
	}
	c.get(ana, "POST", "/api/booking-pages", map[string]any{"slug": "ana", "name": "Intro call", "minutes": []int{30}, "notice_minutes": 0, "days_ahead": 14, "meeting": "none"})
	reach := `href="mailto:hello@northwind.example"`
	for _, v := range []struct{ method, path string }{
		{"GET", "/book/nobody-here"}, {"GET", "/book/%3Cscript%3Ealert(1)%3C%2Fscript%3E"}, {"GET", "/book/manage/1-00"}, {"GET", "/book/manage/999999-0123456789abcdef0123456789abcdef"},
		{"GET", "/book/manage/1-00/meeting.ics"}, {"POST", "/book/manage/1-00"}, {"POST", "/unsubscribe/12-0123456789abcdef0123456789abcdef"}, {"POST", "/unsubscribe/..%2F..%2Fetc%2Fpasswd"},
	} {
		var form url.Values
		if v.method == "POST" {
			form = url.Values{"start": {"x"}, "tz": {"<script>alert(1)</script>"}}
		}
		status, page, _ := c.visit(v.method, v.path, form, "203.0.113.50")
		if status != 404 || !strings.Contains(page, reach) {
			t.Errorf("%s %s: %d, and no way to write to the company", v.method, v.path, status)
		}
		strangerSees(t, v.path, page)
	}

	// The visitor's own zone, chosen and in words, and hours as the product writes them; every script the page's own; a zone the CRM doesn't know is the company's.
	_, page, _ := c.visit("GET", "/book/ana?tz=America%2FDenver", nil, "203.0.113.51")
	if !strings.Contains(page, `value="America/Denver" selected>Denver time<`) || strings.Contains(page, "· America/Denver") || !regexp.MustCompile(`>\d{1,2}:\d\d [AP]M<`).MatchString(page) ||
		strings.Count(page, "<script") != strings.Count(page, "<script nonce=") {
		t.Error("the page does not say its times in the visitor's zone, in words, on the product's clock")
	}
	for _, tz := range []string{"../../etc/passwd", "<script>alert(1)</script>", "Local", strings.Repeat("A/b", 60)} {
		_, page, _ := c.visit("GET", "/book/ana?tz="+url.QueryEscape(tz), nil, "203.0.113.51")
		if !strings.Contains(page, `value="UTC" selected>UTC time<`) || strings.Contains(page, "alert(1)") {
			t.Errorf("a zone of %q was not the company's", tz)
		}
		strangerSees(t, tz, page)
	}
	_, page, _ = c.visit("GET", "/book/ana", nil, "203.0.113.51")
	if !strings.Contains(page, `<script nonce="`) {
		t.Error("a page with no zone yet does not ask the browser for it")
	}

	// A time just taken: the page's free times again, on that page, to pick another in one press.
	times := c.times(page)
	form := url.Values{"minutes": {"30"}, "start": {times[0]}, "name": {"Kim Park"}, "email": {"kim@kim.example"}, "tz": {"UTC"}}
	_, _, to := c.visit("POST", "/book/ana", form, "203.0.113.52")
	token := managed.FindStringSubmatch(to)[1]
	status, page, _ := c.visit("POST", "/book/ana", form, "203.0.113.53")
	if status != 409 || !strings.Contains(page, "just taken") || len(c.times(page)) == 0 || strings.Contains(page, times[0]+`"`) {
		t.Errorf("a time just taken: %d, %d times offered", status, len(c.times(page)))
	}
	strangerSees(t, "taken", page)
	// Moving to a time just taken: the times to move to, again.
	status, page, _ = c.visit("POST", "/book/manage/"+token, url.Values{"start": {"2020-01-01T09:00:00Z"}, "tz": {"UTC"}}, "203.0.113.52")
	if status != 409 || !strings.Contains(page, "just taken") || !strings.Contains(page, `name="start"`) {
		t.Errorf("moving to a time just taken: %d", status)
	}

	// Cancelled, and its page switched off since: no booking another time there, but whom to ask and where.
	c.visit("POST", "/book/manage/"+token, url.Values{"do": {"cancel"}}, "203.0.113.52")
	if _, page, _ := c.visit("GET", "/book/manage/"+token+"?tz=UTC", nil, "203.0.113.52"); !strings.Contains(page, `href="/book/ana?tz=UTC"`) {
		t.Error("a cancelled meeting on an open page offers no other time")
	}
	if _, err := c.DB.Exec(`UPDATE booking_page SET is_active = 0`); err != nil {
		t.Fatal(err)
	}
	_, page, _ = c.visit("GET", "/book/manage/"+token+"?tz=UTC", nil, "203.0.113.52")
	if strings.Contains(page, `href="/book/ana`) || !strings.Contains(page, reach) || !strings.Contains(page, "Ana") {
		t.Error("a cancelled meeting whose page is off sends the stranger to it, or names nobody to ask")
	}
	strangerSees(t, "cancelled", page)
}

// A meeting's link that isn't a plain web address, however it came to be kept, writes no line
// of its own into the calendar file a booker takes away.
func TestACalendarFileTakesNoLineFromALink(t *testing.T) {
	c, _ := google(t)
	c.get(ana, "POST", "/api/booking-pages", map[string]any{"slug": "visit", "name": "Site visit", "minutes": []int{60}, "notice_minutes": 0, "days_ahead": 14})
	_, page, _ := c.visit("GET", "/book/visit?tz=UTC", nil, "203.0.113.70")
	_, _, to := c.visit("POST", "/book/visit", url.Values{"minutes": {"60"}, "start": {c.times(page)[0]}, "name": {"Kim Park"}, "email": {"kim@kim.example"}}, "203.0.113.71")
	if _, err := c.DB.Exec(`UPDATE event SET meeting_url = 'https://meet.example/x' || char(13, 10) || 'ATTENDEE:mailto:mallory@evil.example' WHERE booking_page_id IS NOT NULL`); err != nil {
		t.Fatal(err)
	}
	_, file, _ := c.visit("GET", "/book/manage/"+managed.FindStringSubmatch(to)[1]+"/meeting.ics", nil, "203.0.113.71")
	if !strings.Contains(file, "BEGIN:VEVENT") || strings.Contains(file, "\r\nATTENDEE") {
		t.Errorf("the calendar file: %q", file)
	}
}
