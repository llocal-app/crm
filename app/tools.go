package app

func (a *api) tools() {
	a.Alias("search", "search_crm")
	a.Adds("find_records", "A record it looks up to is read through its lookup: account_id.industry.")
	a.Adds("search", "A case answers with its subject as title.")
	a.Adds("change_my_settings", "queue_team_id is the team whose cases the case queue shows, from case_teams; null for every team.",
		"queue_team_id? integer: the team whose queue the case queue shows")
	a.Adds("read_company", "Also the terms every new quote starts with.")
	a.Adds("change_company", "The forecast's quarters follow fiscal_year_month too.", "quote_terms? string: what every new quote's terms start as")
	a.Adds("add_pipeline", "Opportunities, cases and leads have stages. A stage's category is open, won, lost or closed, or for a case on_hold or solved; one of opportunities has a "+
		"probability from 0 to 100 and a forecast_category (pipeline, best_case, commit, closed, omitted).")
	a.Adds("move_stage", "Closing an opportunity as lost asks for closed_reason.")
	a.Adds("timeline", "Next holds open tasks (overdue first, with overdue true) and events to come; past also calls, meetings, mail, tasks done and events held. An account's includes its "+
		"contacts' and its opportunities', a task naming its record in what_id. Its kinds are note, call, meeting, email, chat, sms, form, task, event and change.")
	a.Adds("check_duplicates", "account is the account a contact's email domain is.", "first_name? string", "last_name? string", "mobile? string", "company? string", "account_id? integer", "website? string")
	a.Adds("draft_rebuild", "Macros are made as saved replies and SLA policies as response-time policies.")
	a.Adds("load_sample_data", "It has accounts, contacts, leads, opportunities, cases, tasks, meetings and mail.")
	a.Adds("pull_from", "Salesforce: address (the org's My Domain), client_id and secret (an External Client App's consumer key and secret, with the client credentials flow on). "+
		"HubSpot: token (a service key). Zendesk: address (acme.zendesk.com), client_id and secret (an OAuth client's), or email and token for an API token made before they were retired. "+
		"docs/MOVING.md says what each allows.")
	a.Adds("setup_checklist", "The steps: data (records moved in), mail (Google or Microsoft 365 connected), chat (Slack or a Teams channel), zoom, and team (someone besides the owner may open the CRM, on llocal only).")
	a.Adds("read_skill", "They connect Google, Microsoft 365, Slack, Teams and Zoom, and any other system through webhooks and keys; move from Salesforce, HubSpot, Zendesk or a spreadsheet; "+
		"fill in accounts' and leads' company data from public pages; and work a rep's leads as a prospecting agent.")
	a.Adds("save_flow", flowAdds)
}

const flowAdds = `Here trigger is also form ({form}), when a web form is sent, and response_time ({metric?: first_reply, next_reply or resolution, none for any; warning?: true for its warning, else its breach}): ` +
	`a case's promise, once each; an escalation. activity's kinds are email_in, email_out, call, meeting, note, chat_in (a Slack message from outside) and chat_out, counted on the record's account. ` +
	`Steps are also: task {owner: true | manager: true | user | round, message: its subject, days?: due that many days on}: a task tied to the record; mail {template, to?: a formula giving the address}; ` +
	`enrol {sequence}: the lead or contact, from its owner's mailbox; skills {skills: ids from list_routing_skills}: what a case needs of whoever takes it. tell also takes slack?: a Slack channel's id (from slack_channels; ` +
	`a private one once the app is invited to it), slack_name? and slack_private?: that channel's name and is_private as slack_channels gave them, so the alert log names it even once Slack hides it from the app, ` +
	`teams?: a Teams channel's id, in_slack?: true to tell the people named in Slack too, once_per?: hour, day or week: Slack is told of one record at most once in that time, and one held back is in the alert log. ` +
	`assign with round, on a case, takes how: turn or fewest (to whoever has fewest open), and only those holding every skill it needs and under their most open cases at once take it, else it waits in the team's queue. ` +
	`wait counts the case's business hours, or the company's.`
