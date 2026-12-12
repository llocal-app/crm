package app

import (
	"fmt"
	"testing"
)

// A lead's source goes with it when it is converted, as Salesforce carries it: to the contact
// it becomes, to the opportunity made with it, and to a contact already here that had none.
func TestConvertCarriesTheLeadsSource(t *testing.T) {
	c := start(t)
	c.roster(ana)
	lead := c.get(ana, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"first_name": "Agnes", "last_name": "Mbeki", "company": "Mbeki Grill", "source": "Partner Referral"}})
	got := c.get(ana, "POST", fmt.Sprintf("/api/leads/%.0f/convert", lead["id"]), map[string]any{"opportunity": map[string]any{"name": "Mbeki Grill: ovens", "amount": 1_200_000, "close_date": "2027-01-31"}})
	contact, deal := got["contact"].(map[string]any), got["opportunity"].(map[string]any)
	if s := c.get(ana, "GET", fmt.Sprintf("/api/records/contact/%.0f", contact["id"]), nil)["source"]; s != "Partner Referral" {
		t.Errorf("the contact's source: %v", s)
	}
	if s := c.get(ana, "GET", fmt.Sprintf("/api/records/opportunity/%.0f", deal["id"]), nil)["source"]; s != "Partner Referral" {
		t.Errorf("the opportunity's source: %v", s)
	}

	// Into a contact already here: one with no source takes the lead's, one with its own keeps it.
	for _, kept := range []any{nil, "Web"} {
		values := map[string]any{"first_name": "Bo", "last_name": "Rhee", "email": fmt.Sprintf("bo%v@rhee.example", kept)}
		if kept != nil {
			values["source"] = kept
		}
		there := c.get(ana, "POST", "/api/records/contact", map[string]any{"values": values})
		again := c.get(ana, "POST", "/api/records/lead", map[string]any{"values": map[string]any{"first_name": "Bo", "last_name": "Rhee", "company": "Rhee Deli", "source": "Phone Inquiry"}})
		c.get(ana, "POST", fmt.Sprintf("/api/leads/%.0f/convert", again["id"]), map[string]any{"contact_id": there["id"], "account": map[string]any{"name": fmt.Sprintf("Rhee Deli %v", kept)}})
		want := "Phone Inquiry"
		if kept != nil {
			want = "Web"
		}
		if s := c.get(ana, "GET", fmt.Sprintf("/api/records/contact/%.0f", there["id"]), nil)["source"]; s != want {
			t.Errorf("a contact already here, with %v: %v", kept, s)
		}
	}
}
