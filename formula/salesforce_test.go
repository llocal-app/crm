package formula

import "testing"

// Formulas as an org pastes them from Salesforce, with Salesforce's field names, and the
// answers the document's rules give on the sample records.
func TestPastedFromSalesforce(t *testing.T) {
	at := func(object string) Place { return Place{Object: object, User: true, Before: true} }
	worksOut(t, at("opportunity"), []answer{
		// Discount tiers.
		{`CASE(Type, "New Business", 0.10, "Existing Business - Upgrade", 0.05, 0)`, 0.10, nil},
		{`IF(Amount >= 100000, 0.15, IF(Amount >= 10000, 0.10, IF(Amount >= 1000, 0.05, 0)))`, 0.05, nil},
		// The close date cannot be in the past unless the stage is closed.
		{`AND(CloseDate < TODAY(), NOT(IsClosed))`, false, nil},
		{`AND(CloseDate < TODAY(), NOT(IsClosed))`, true, map[string]any{"close_date": "2026-11-01"}},
		{`AND(CloseDate < TODAY(), NOT(IsClosed))`, false, map[string]any{"close_date": "2026-11-01", "stage_id.category": "won"}},
		// A won deal cannot be reopened; the probability cannot drop as the stage moves.
		{`AND(ISCHANGED(StageName), ISPICKVAL(PRIORVALUE(StageName), "Closed Won"), NOT(ISPICKVAL(StageName, "Closed Won")))`, false, nil},
		{`ISCHANGED(StageName) && Probability < PRIORVALUE(Probability)`, false, nil},
		{`IF(ISNEW(), TRUE, ISCHANGED(Amount))`, true, nil},
		// Text tests.
		{`BEGINS(Account.BillingState, "C")`, true, nil},
		{`CONTAINS(LOWER(Name), "renewal")`, false, nil},
		{`CONTAINS(Name, ":") && BEGINS(Name, Account.Name)`, true, nil},
		// A multi-select.
		{`INCLUDES(Regions__c, "West") && NOT(INCLUDES(Regions__c, "East"))`, true, nil},
		// A late stage needs a next step.
		{`AND(OR(ISPICKVAL(StageName, "Negotiation/Review"), ISPICKVAL(StageName, "Proposal/Price Quote")), ISBLANK(NextStep))`, true, nil},
		{`AND(ISPICKVAL(StageName, "Closed Lost"), Probability > 0)`, false, nil},
		{`AND(Discount_Percent__c > 0.2, LEN(Discount_Reason__c) < 10)`, true, map[string]any{"discount_percent__c": int64(25)}},
		// Flags and figures.
		{`Amount > 50000 || Account.AnnualRevenue >= 1000000`, true, nil},
		{`IF(Amount > 0, Amount * Probability, 0)`, 3510.0, nil},
		{`IF(TODAY() - DATEVALUE(CreatedDate) <= 30, "0-30", IF(TODAY() - DATEVALUE(CreatedDate) <= 60, "31-60", "60+"))`, "0-30", nil},
		{`(NOW() - CreatedDate) * 24`, 74.5, nil},
		{`"FY" & TEXT(YEAR(CloseDate))`, "FY2027", nil},
		{`ADDMONTHS(CloseDate, 12)`, "2028-01-31", nil},
		{`Owner.Email = $User.Email`, true, nil},
		{`OwnerId <> Account.OwnerId`, false, nil},
		{`CASE(Account.Rating, "Hot", "🔥", "Warm", "Warm lead", "Cold")`, "Warm lead", nil},
		{`NULLVALUE(Account.NumberOfEmployees, 0) > 100`, true, nil},
	})
	worksOut(t, at("lead"), []answer{
		{`FirstName & " " & LastName`, "Dana Reyes", nil},
		{`AND(ISPICKVAL(LeadSource, "Partner"), ISBLANK(Title))`, false, nil},
		{`NOT(ISBLANK(Email)) && NOT(CONTAINS(Email, "@"))`, false, nil},
		{`IF(IsConverted, "Converted", "Open")`, "Open", nil},
	})
	worksOut(t, at("case"), []answer{
		{`IF(IsClosed, NULL, TODAY() - DATEVALUE(CreatedDate))`, 1.0, nil},
		{`ISPICKVAL(Priority, "High") && TODAY() - DATEVALUE(CreatedDate) > 2`, false, nil},
		{`IF(ISBLANK(ClosedDate), "Open", "Closed")`, "Open", nil},
		{`Contact.Account.AnnualRevenue > 1000000`, true, nil},
		{`ISPICKVAL(Status, "Open") && NOT(IsClosed)`, true, nil},
	})
	worksOut(t, at("opportunity_line_item"), []answer{
		{`Opportunity.Account.Name`, "Acme Supply", nil},
		{`TotalPrice / Quantity`, 117.0, nil},
	})
}
