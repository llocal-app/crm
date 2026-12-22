package engine

import (
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/bundle"
	"github.com/llocal-app/crm/dataexport"
)

var zendeskHost = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}\.zendesk\.com$`)

// exportOrg is the org Salesforce names a Data Export by: WE_00D…_1.zip.
var exportOrg = regexp.MustCompile(`^WE_(00D[A-Za-z0-9]+)_\d+`)

func under(host string, of ...string) bool {
	return !strings.ContainsAny(host, ":/@") && slices.ContainsFunc(of, func(domain string) bool { return strings.HasSuffix(host, "."+domain) })
}

func (e *Engine) systems() {
	e.Words(base.Words{
		Objects: map[string]string{
			"organization": "account", "organisation": "account", "company": "account", "customer": "account", "deal": "opportunity", "ticket": "case",
			"incident": "case", "person": "contact", "people": "contact", "enduser": "contact", "ticketcomment": "activity", "casecomment": "activity",
			"opportunitylineitem": "opportunity_line_item", "lineitem": "opportunity_line_item", "dealproduct": "opportunity_line_item", "campaignmember": "campaign_member",
			"accountcontactrelation": "account_person", "pricebook": "price_book", "pricebook2": "price_book", "pricebookentry": "price_book_entry", "opportunitycontactrole": "opportunity_contact_role",
			"quotelineitem": "quote_line_item",
		},
		Fields: map[string]string{
			"dealname": "name", "accountname": "name", "companyname": "name", "organizationname": "name", "dealstage": "stage_id", "hubspotownerid": "owner_id",
			"leadsource": "source", "organization": "account_id", "organizationid": "account_id", "numberofemployees": "employees", "annualrevenue": "annual_revenue",
			"contactname": "_name", "contact": "_name", "company": "account_id", "employer": "account_id", "hspipelinestage": "stage_id", "hstasksubject": "subject",
			"hstaskbody": "description", "hstaskstatus": "status", "hstasktype": "type",
		},
		Own: map[string]map[string]string{"account": {"company": "name", "organization": "name", "employer": "name"}, "case": {"content": "description"}},
	})
	e.Vendor(base.Vendor{Kind: "salesforce", Name: "Salesforce", Pull: salesforce{},
		Host: func(host string) bool { return under(host, "my.salesforce.com") },
		Limits: func(h http.Header) time.Duration {
			var used, of float64
			if _, err := fmt.Sscanf(h.Get("Sforce-Limit-Info"), "api-usage=%g/%g", &used, &of); err == nil && of > 0 && used/of >= 0.9 {
				return time.Hour
			}
			return 0
		},
		Export: "Salesforce’s Data Export",
		Read:   func(r io.ReaderAt, size int64) (bundle.Source, error) { return dataexport.Read(r, size) },
		Org: func(file string) string {
			if org := exportOrg.FindStringSubmatch(file); org != nil {
				return org[1]
			}
			return ""
		},
		Second: map[string]bool{"Opportunity.ForecastCategory": true, "Case.Comments": true, "Case.SuppliedCompany": true, "EmailMessage.Incoming": true, "EmailMessage.HtmlBody": true}})
	e.Vendor(base.Vendor{Kind: "hubspot", Name: "HubSpot", Pull: hubspot{},
		Host: func(host string) bool { return host == "api.hubapi.com" },
		Files: func(host string) bool {
			return under(host, "hubspotusercontent-na1.net", "hubspotusercontent-eu1.net", "hubspotusercontent.com", "hubspotusercontent00.net")
		},
		Limits: func(h http.Header) time.Duration {
			if left, err := strconv.Atoi(h.Get("X-HubSpot-RateLimit-Remaining")); err == nil && left < 10 {
				ms, _ := strconv.Atoi(h.Get("X-HubSpot-RateLimit-Interval-Milliseconds"))
				return time.Duration(max(ms, 1000)) * time.Millisecond
			}
			return 0
		},
		Second: map[string]bool{"companies.domain": true, "contacts.company": true, "leads.hs_content_membership_status": true, "quotes.hs_deal_name": true,
			"notes.hs_timestamp": true, "calls.hs_timestamp": true, "emails.hs_timestamp": true, "meetings.hs_timestamp": true, "emails.hs_email_text": true}})
	e.Vendor(base.Vendor{Kind: "zendesk", Name: "Zendesk", Pull: zendesk{},
		Host:  zendeskHost.MatchString,
		Files: func(host string) bool { return zendeskHost.MatchString(host) || under(host, "zdusercontent.com") },
		Limits: func(h http.Header) time.Duration {
			if left, err := strconv.Atoi(h.Get("X-Rate-Limit-Remaining")); err == nil && left < 5 {
				return time.Minute
			}
			return 0
		}})
}
