package app

import "llocal.app/kit"

// The sales tools a person's AI agent has, each one of the routes in sales.go, called as that
// person.

func salesTools(app *kit.App) {
	app.Tool("POST /api/leads/{id}/convert", kit.Tool{Name: "convert_lead", Title: "Convert a lead",
		Description: "Turns a lead into a contact at an account, with an opportunity or none, in one step, as Salesforce's Convert does. Give account_id for an existing " +
			"account or account for a new one (its name and fields; left out, the lead's company and mapped fields), contact_id when the lead is a contact already here " +
			"(the lead then stays a lead, converted, and the contact takes its tasks and mail), and opportunity for a new deal (name and close_date at least) or leave it out " +
			"for none. Call find_duplicates first, or read GET /api/leads/{id}/convert, to find the account and contact it matches. Answers the account, contact and opportunity " +
			"made or used. Ask the person first.",
		Input: args("id integer: the lead's id", "account_id? integer: an existing account to convert into", "account? object: fields of a new account, by name",
			"contact_id? integer: an existing contact the lead is", "opportunity? object: fields of a new opportunity, by name, like {\"name\": \"Acme: 40 seats\", \"close_date\": \"2027-01-31\"}")})
	app.Tool("POST /api/records/{object}/{id}/move", kit.Tool{Name: "move_stage", Title: "Move a record to a stage",
		Description: "Moves an opportunity or a case to a stage of its pipeline, by the stage's name or id, setting any other fields given on the way. Answers " +
			"{moved: true, record} or, when the stage asks for something first or a rule refuses, {moved: false, needs}: each need a field, its label, a sentence and " +
			"whether the person can fill it in now. Fill those in through values and move again. Closing as lost asks for closed_reason.",
		Input: args(object, record, "stage string: the stage's name, like Negotiation/Review, or its id", "values? object: other fields to set in the same move, by name",
			"was? object: the values you last read for the fields you are changing")})
	app.Tool("POST /api/opportunities/{id}/products", kit.Tool{Name: "add_products", Title: "Add products to an opportunity",
		Description: "Adds lines to an opportunity: each from a price book entry (entry_id, from find_records on price_book_entry), at the book's price unless unit_price " +
			"is given, or typed by hand with a name and a unit_price. quantity is 1 unless given; discount_percent is 12.5 for 12.5%. Money is in the currency's smallest " +
			"unit. The opportunity is priced from one book; while it has lines its amount is their total, and can't be typed. Answers the opportunity and all its lines.",
		Input: args("id integer: the opportunity's id", `lines objects: each {"entry_id": 12, "quantity": 40, "discount_percent": 5} or {"name": "Onboarding", "unit_price": 50000}`)})
	app.Tool("POST /api/opportunities/{id}/quote", kit.Tool{Name: "make_quote", Title: "Make a quote",
		Description: "Makes a numbered quote, a Draft, from an opportunity's lines as they are now, addressed to its account and primary contact and expiring in 30 days; " +
			"the quote keeps its own copy of the lines. values may set its name, expiration_date, tax, shipping, terms, contact_id and status. Answers what its printed page " +
			"shows: the company, the quote with its totals, the account and the lines.",
		Input: args("id integer: the opportunity's id", "values? object: the quote's fields to set, by name")})
	app.Tool("POST /api/quotes/{id}/products", kit.Tool{Name: "add_quote_products", Title: "Add products to a quote",
		Description: "Adds lines to a quote, as add_products does to an opportunity: each from an entry of the price book its opportunity is priced from (entry_id), " +
			"at the book's price unless unit_price is given, or typed by hand with a name and a unit_price. Answers the quote and all its lines.",
		Input: args("id integer: the quote's id", `lines objects: each {"entry_id": 12, "quantity": 40, "discount_percent": 5} or {"name": "Onboarding", "unit_price": 50000}`)})
	app.Tool("POST /api/quotes/{id}/link", kit.Tool{Name: "quote_link", Title: "Share a quote with its customer",
		Description: "Shares a quote, for someone who may change it, and answers the address of its page for its customer and the day it stops working (expiration_date). " +
			"Sharing marks a Draft Sent. When the quote changed since it was last shared, a new version is kept and gets a new link; the old link then says the quote changed " +
			"and can no longer be accepted. On the page the customer accepts with their name, declines, or asks a question. Give the link to the person to send; it is not mailed from here.",
		Input: args("id integer: the quote's id")})
	app.Tool("POST /api/quotes/{id}/pdf", kit.Tool{Name: "quote_pdf", Title: "Make a quote's PDF",
		Description: "Makes a quote's PDF as its customer would read it and keeps it among its opportunity's files (the quote's own, when it has none), answering the file: " +
			"attach it with send_email's file_ids. The same quote made again is the file already there.",
		Input: args("id integer: the quote's id")})
	app.Tool("GET /api/quotes/{id}/life", kit.Tool{Name: "quote_answers", Title: "Read what a quote's customer did",
		Description: "Every version of a quote as it was shared, newest first: when it was sent, first viewed and how often, how many questions were asked (they are on the " +
			"quote's timeline), and its answer: accepted (by the name typed, when, from which address) or declined (with the reason, if given), or withdrawn. changed says " +
			"the quote now differs from its newest version, so it should be shared again before it can be accepted.",
		Input: args("id integer: the quote's id")})
	app.Tool("POST /api/quotes/{id}/withdraw", kit.Tool{Name: "withdraw_quote", Title: "Withdraw a quote",
		Description: "Takes back a shared quote that its customer has not answered, for someone who may change it: no link of it can be accepted any more, and it is a Draft again.",
		Input:       args("id integer: the quote's id")})
	app.Tool("POST /api/quotes/{id}/won", kit.Tool{Name: "mark_quote_won", Title: "Mark a deal won on its accepted quote",
		Description: "For a quote its customer accepted: the opportunity's products become the quote's lines, so its amount is their total, and it moves to its pipeline's " +
			"won stage, as one act. Answers as move_stage does; when the move can't be made, nothing changes.",
		Input: args("id integer: the quote's id")})
	app.Tool("GET /api/accounts/{id}/summary", kit.Tool{Name: "read_account", Title: "Read an account's page",
		Description: "What an account's page shows, in one read: the account, its domains, the accounts under it, its people (its own and those related to it in a " +
			"role), its open opportunities and open cases with their counts and total, its closed opportunities (won and lost, as closed), and its family (the tree of parent and child accounts it is in, with their " +
			"open pipeline summed). Only what the person may read is listed or counted.",
		Input: args("id integer: the account's id")})
	app.Tool("PUT /api/accounts/{id}/domains", kit.Tool{Name: "set_account_domains", Title: "Set an account's domains",
		Description: "Sets the web domains that are an account's, the whole list: mail from them is matched to it, Convert offers it to a lead at one, and the duplicate " +
			"check reads them. A domain is one account's; the company's own are nobody's. Ask the person first.",
		Input: args("id integer: the account's id", `domains strings: like ["acme.example", "acme-mail.example"]`)})
	app.Tool("GET /api/duplicates/{object}", kit.Tool{Name: "find_duplicates", Title: "Find duplicates",
		Description: "Records the person may read that look like one about to be made: for a lead or contact, the same email or the same name at the same account " +
			"(a lead's company); for an account, the same name or the domain of its website. Each match has its id, object, name, account and why it matched. " +
			"Use it before create_record or convert_lead, and offer the match to the person.",
		Input: args("object string: lead, contact or account", "email? string", "first_name? string", "last_name? string", "account_id? integer: a contact's account",
			"company? string: a lead's company", "name? string: an account's name", "website? string: an account's web address", "except? integer: a record to leave out, the one being checked")})
	app.Tool("GET /api/forecast", kit.Tool{Name: "read_forecast", Title: "Read the forecast",
		Description: "A person's or a team's forecast for a month or a quarter: how many deals and how much in each forecast category (closed is won, then commit, " +
			"best_case, pipeline, omitted; not added up), the quota, expected (won and commit, with a manager's adjustment counted in place of a person's own), a manager's call, the deals in commit and best case, and each person's own. Counts only deals the " +
			"person may read. Left out, it is their own, this fiscal quarter.",
		Input: args("start? string: a day in the period, like 2027-01-01", "months? integer: 1 for a month, 3 for a quarter", "user? integer: a person's id",
			"team? integer: a team's id, for a Manager's view of it")})
	app.Tool("PUT /api/forecast/quotas", kit.Tool{Name: "set_quota", Title: "Set a quota",
		Description: "Sets what a person is expected to close in one month, or with no amount takes it away. An Admin sets anyone's, a Manager those of the people in their " +
			"teams. A quarter's quota is its three months: set each. Ask the person first.",
		Input: args("user_id integer: the person's id, from read_forecast", "month_date string: the month's first day, like 2027-01-01",
			"amount? integer: money in the currency's smallest unit; left out, the month has no quota")})
	app.Tool("PUT /api/forecast/calls", kit.Tool{Name: "call_forecast", Title: "Adjust a forecast",
		Description: "A Manager's own figure for what a person in their teams will close in a month or a quarter, counted in place of that person's won and commit; " +
			"with no amount, the adjustment is taken away. Ask the person first.",
		Input: args("user_id integer: the person's id, from read_forecast", "start_date string: a day in the month or quarter, like 2027-01-01", "months integer: 1 for a month, 3 for a quarter",
			"amount? integer: money in the currency's smallest unit")})
	app.Tool("GET /api/setup/forms", kit.Tool{Name: "list_forms", Title: "List the web forms",
		Description: "The company's web forms, for an Admin: each its name, the object it makes, the fields it asks in order, its consent line and thanks, who gets " +
			"what it makes (owner_id, or owner_team_id for a team in turn), whether it is on, its link and the code that embeds it in a site.", Input: args()})
	formArgs := []string{"name string", "object string: lead or case", `fields objects: in order, each {"field": "email", "label": "Your email", "required": true}`,
		"consent_text? string: a line beside a tick box", "thanks_text? string: what a sender reads after", "campaign_id? integer: a campaign each sender joins",
		"owner_id? integer: the person who gets what it makes; left out, with no owner_team_id, the person saving it", "owner_team_id? integer: a team whose members get it in turn",
		"is_active? boolean"}
	app.Tool("POST /api/setup/forms", kit.Tool{Name: "make_form", Title: "Make a web form",
		Description: "Makes a web form that makes a lead (or a case) from a stranger on the company's site, for an Admin. Answers it with its link and embed code. Ask the person first.",
		Input:       args(formArgs...)})
	app.Tool("PATCH /api/setup/forms/{id}", kit.Tool{Name: "change_form", Title: "Change a web form",
		Description: "Changes a web form, for an Admin: send the whole form as list_forms gives it, changed. Ask the person first.",
		Input:       args(append([]string{"id integer: the form's id"}, formArgs...)...)})
	app.Tool("DELETE /api/setup/forms/{id}", kit.Tool{Name: "switch_off_form", Title: "Switch off a web form",
		Description: "Switches a web form off: its page is gone, and what was sent through it is kept. For an Admin. Ask the person first.",
		Input:       args("id integer: the form's id")})
}
