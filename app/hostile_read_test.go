package app

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/llocal-app/crm/engine"
)

// A case form takes any address, so the page its sender is shown is theirs only for what they
// wrote there: a stranger who typed a customer's address never reads that customer's other
// requests, whichever way an agent merges the two, nor reaches them through a rating's link.
func TestAFormsSenderReadsOnlyWhatTheyWrote(t *testing.T) {
	c := start(t)
	c.roster(ana, sue)
	c.mailbox("support@northwind.example", "Support")
	c.get(ana, "POST", "/api/setup/forms", map[string]any{"name": "Contact us", "object": "case",
		"fields": []map[string]any{{"field": "supplied_name"}, {"field": "supplied_email", "required": true}, {"field": "subject"}, {"field": "description"}}})
	receipt := regexp.MustCompile(`href="(/help/requests/[0-9]+-[0-9a-f]+)"`)
	for i, into := range []string{"the stranger's", "Dana's"} {
		subject := "Dana's invoice " + into
		c.e.StandIn.Deliver("support@northwind.example", engine.Message{ID: fmt.Sprintf("<d%d@acme.example>", i), From: "dana@acme.example", Subject: subject, Text: "Where is my invoice?"})
		c.work()
		danas := c.caseOf(subject)
		c.get(sue, "POST", fmt.Sprintf("/api/cases/%.0f/reply", danas["id"]), map[string]any{"body": "Secretmark: your account number is 4242."})
		c.work()
		_, body, _ := c.visit("POST", "/forms/contact-us", url.Values{"supplied_name": {"Dana"}, "supplied_email": {"dana@acme.example"},
			"subject": {"Eve asks " + into}, "description": {"Evemark: what did you tell me?"}}, "198.51.100.60")
		link := receipt.FindStringSubmatch(body)
		if link == nil {
			t.Fatalf("the form's receipt has no link: %.400s", body)
		}
		eves := c.caseOf("Eve asks " + into)
		from, to := eves["id"], danas["id"]
		if into == "the stranger's" {
			from, to = to, from
		}
		c.get(ana, "POST", fmt.Sprintf("/api/cases/%.0f/merge", from), map[string]any{"into": to})
		if _, body, _ := c.visit("GET", link[1], nil, "198.51.100.60"); strings.Contains(body, "Secretmark") || !strings.Contains(body, "Evemark") {
			t.Errorf("merged into %s case, the form's link shows: %.300s", into, body[strings.Index(body, "<body"):])
		}
		if into != "the stranger's" {
			continue
		}
		// Solved, the stranger's page asks for a rating, whose page leads back to theirs alone.
		c.get(ana, "POST", fmt.Sprintf("/api/cases/%.0f/solve", to), map[string]any{"body": "Solved."})
		c.work()
		_, body, _ = c.visit("GET", link[1], nil, "198.51.100.60")
		rate := regexp.MustCompile(`/help/rate/[0-9]+-[0-9a-f]+`).FindString(body)
		_, page, _ := c.visit("GET", rate, nil, "198.51.100.60")
		back := receipt.FindStringSubmatch(page)
		if back == nil {
			t.Fatalf("the rating %q leads nowhere: %.300s", rate, page)
		}
		if _, body, _ := c.visit("GET", back[1], nil, "198.51.100.60"); strings.Contains(body, "Secretmark") {
			t.Errorf("the rating's way back shows Dana's request: %.300s", body[strings.Index(body, "<body"):])
		}
	}
}

// A form that asks for a field no two records may share tells its sender only that the value
// is taken, never the name of the record in the Recycle Bin that holds it.
func TestAFormNamesNoRecordInTheBin(t *testing.T) {
	c := start(t)
	c.roster(ana)
	c.get(ana, "POST", "/api/setup/fields", map[string]any{"object": "lead", "label": "Member number", "type": "text", "is_unique": true})
	c.get(ana, "POST", "/api/setup/forms", map[string]any{"name": "Join", "object": "lead",
		"fields": []map[string]any{{"field": "last_name"}, {"field": "company"}, {"field": "member_number__c"}}})
	lead := c.get(ana, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"last_name": "Binnedmark", "company": "Zebra", "member_number__c": "M-77"}})
	c.ask(ana, "DELETE", fmt.Sprintf("/api/records/lead/%.0f", lead["id"]), nil)
	status, body, _ := c.visit("POST", "/forms/join", url.Values{"last_name": {"Eve"}, "company": {"Evil"}, "member_number__c": {"M-77"}}, "198.51.100.61")
	if status != 400 || strings.Contains(body, "Binnedmark") || !strings.Contains(body, "already has this Member number") {
		t.Errorf("a stranger sent a value a binned lead holds: %d %s", status, regexp.MustCompile(`<p class="said"[^<]*</p>`).FindString(body))
	}
}

// An Admin reading the CRM as a role sees it reads as one who holds the role, but never that
// person's private meetings.
func TestAsARoleSeesNothingPrivate(t *testing.T) {
	c := start(t)
	c.roster(ana, ben)
	meeting := c.get(ben, "POST", "/api/records/event", map[string]any{"values": map[string]any{"subject": "Dentistmark", "start_at": "2026-12-10T15:00:00Z", "end_at": "2026-12-10T16:00:00Z", "is_private": true}})
	path := fmt.Sprintf("/api/records/event/%.0f", meeting["id"])
	if got := c.get(ana, "GET", path, nil); got["subject"] != "Dentistmark" {
		t.Fatalf("the Admin reads every meeting: %v", got)
	}
	if status, said, _ := c.ask(ana, "GET", path+"?as_role=manager", nil); status != 404 || strings.Contains(said, "Dentistmark") {
		t.Errorf("as a manager, the Admin reads Ben's private meeting: %d %s", status, said)
	}
}
