package app

import (
	"github.com/llocal-app/crm/base/app"
	"llocal.app/kit"
)

// The service tools a person's AI agent has, each one of the routes in service.go, called as
// that person.

const kase = "id integer: the case's id, from list_cases or find_records on case"

func (a *api) serviceTools() {
	a.Tool("GET /api/cases/views", kit.Tool{Name: "case_views", Title: "Count the case queue's views",
		Description: "How many cases the person may read are in each of the queue's views: mine (theirs and not closed), unassigned (their teams', with nobody yet), " +
			"skills (for someone who holds skills: open cases nobody has whose every skill they hold), open (every case not solved or closed), breaching (at risk: open cases late on a promise or within four hours of it, late first) and solved (solved in the last 7 days). " +
			"With team, of that team's queue alone (unassigned is then that team's with nobody yet).",
		Input: app.Args("team? integer: a team's id, from case_teams")})
	a.Tool("GET /api/cases", kit.Tool{Name: "list_cases", Title: "List a view of cases",
		Description: "A page of one of the queue's views: cases with a promise running, late first and then soonest to run out, then the rest, those waiting longest first. Each case has its number, " +
			"subject, priority, status, contact, account, owner and team, when its first promise runs out (sla_due_at), the counted minutes its first promise has left, running or stopped while the customer is asked something (clock_left), whether those are open hours only (clock_in_hours), when the customer last wrote, " +
			"and the last thing the customer and the company said to each other: its first words (said), who of the company wrote it (said_by, nothing when the customer did) and when (said_at); " +
			"the skills it needs (skills, ids from list_routing_skills) and, while it waits in its team's queue for someone who can take it, what for (waits: skills with lacking, full, away or nobody).",
		Input: app.Args("view string: mine, unassigned, skills, open, breaching or solved", "team? integer: a team's id, from case_teams, for that team's queue", "fields? string: other fields to return, separated by commas",
			"after? string: the next value of the answer before", "limit? integer: how many, 50 unless set")})
	a.Tool("GET /api/cases/next", kit.Tool{Name: "next_case", Title: "Find the next case",
		Description: "The case to work on after one in a view: its id (0 when none is left), its place in the view and how many there are; here is the place of the case " +
			"asked after and previous_id the one before it. With after left out, the view's first.",
		Input: app.Args("view string: mine, unassigned, skills, open, breaching or solved", "team? integer: a team's id, from case_teams", "after? integer: the case just worked on",
			"seen? string: ids of cases already worked on in this run, separated by commas, to pass over")})
	a.Tool("GET /api/cases/{id}/conversation", kit.Tool{Name: "read_conversation", Title: "Read a case's conversation",
		Description: "A case's conversation, oldest first: the customer's messages (kind customer), our replies (kind reply, with mail: sent, waiting, failed or none) and internal " +
			"notes (kind note, which the customer never sees), each with who wrote it, when, its addresses and its files; where a split moved one of the customer's messages to another case, a line of kind moved in its place, with that case (moved_to). A reply's system is the mail system it went through; standin is a practice mailbox, which answers only the cases that came in through it and mails nobody. A page is 50; earlier is the id to ask before for the page before.",
		Input: app.Args(kase, "before? integer: an item's id, for the page before it", "limit? integer: how many, 100 at most")})
	a.Tool("POST /api/cases/{id}/replies/{item}/resend", kit.Tool{Name: "resend_reply", Title: "Send a reply again",
		Description: "Puts a reply that did not reach the customer by mail (its mail is failed or bounced) in the outbox again, to the address the case has now: fix a wrong address first. " +
			"Ask the person first.",
		Input: app.Args(kase, "item integer: the reply's id, from read_conversation")})
	a.Tool("GET /api/cases/{id}/clocks", kit.Tool{Name: "case_clocks", Title: "Read a case's promises",
		Description: "A case's promises (first reply, next reply, solution): how many minutes each gives, when it runs out (null while it is stopped, waiting on the customer, or met), " +
			"how many counted minutes are left and how many it has run (once met, how long it took), when it was met, and whether it was breached. Worked out in the company's business hours as they are now. " +
			"With priority, the promises it would still run if it were changed to that priority, changing nothing: say what a change does to them before making it.",
		Input: app.Args(kase, "priority? string: Low, Normal, High or Urgent")})
	a.Tool("POST /api/cases/{id}/reply", kit.Tool{Name: "reply_to_case", Title: "Reply to a case's customer",
		Description: "Writes a reply to the customer on a case. It goes out by mail from the address the case came in on when a mailbox is connected and the customer has an address, " +
			"and is always shown on the customer's own page; the answer's mail says which (waiting: it goes by mail; none: kept on the case and their page). status submits the case " +
			"as open, pending (waiting on the customer) or solved in the same act. Ask the person before sending anything to a customer.",
		Input: app.Args(kase, "body string: the reply, as plain text", "status? string: open, pending, on_hold or solved", "cc? strings: other addresses to copy",
			"file_ids? integers: files already on the case to send with it", "macro_id? integer: a saved reply whose fields, tags and assignment to apply too",
			"values? object: other fields of the case to set, by name", "was? object: the values you last read for those fields")})
	a.Tool("POST /api/cases/{id}/note", kit.Tool{Name: "add_note", Title: "Add an internal note to a case",
		Description: "Writes an internal note on a case, for colleagues: the customer never sees it, by mail or on their page. mentions tells those colleagues.",
		Input: app.Args(kase, "body string: the note", "mentions? integers: colleagues to tell, by their number, who may read the case", "values? object: fields of the case to set too, by name",
			"passes? boolean: said on the issues linked to the case too, as a comment there for those who mend it")})
	a.Tool("POST /api/cases/{id}/solve", kit.Tool{Name: "solve_case", Title: "Solve a case",
		Description: "Marks a case Solved, with a last reply to the customer when body is given. The customer is asked how it went; it closes by itself some days later, and their " +
			"writing again opens it. Ask the person first.",
		Input: app.Args(kase, "body? string: a last reply to the customer", "values? object: fields of the case to set too, by name")})
	a.Tool("POST /api/cases/{id}/submit", kit.Tool{Name: "submit_case", Title: "Submit a case",
		Description: "The reply box in one act: a reply (to the customer) or a note (internal), the status to submit as, a saved reply's fields, tags and assignment, and other " +
			"fields, all or none. Prefer reply_to_case, add_note and solve_case; use this for a status or fields alone.",
		Input: app.Args(kase, "kind? string: reply, note, or left out", "body? string", "status? string: open, pending, on_hold or solved", "cc? strings", "file_ids? integers",
			"mentions? integers", "macro_id? integer", "values? object", "was? object")})
	a.Tool("POST /api/cases/{id}/merge", kit.Tool{Name: "merge_cases", Title: "Merge two cases",
		Description: "Folds one case into another: it is closed and points at the one that stays, both conversations are kept and shown on the one that stays, and the customer's " +
			"later messages to it go there. The one that stays takes the higher priority of the two. Two customers' cases each keep only their own messages on their pages: say so to the person. " +
			"It cannot be undone: ask the person first.",
		Input: app.Args("id integer: the case to fold in and close", "into integer: the case that stays")})
	a.Tool("GET /api/cases/{id}/escalate", kit.Tool{Name: "draft_escalation", Title: "See where a case may be escalated",
		Description: "An escalation of a case filled in but not sent: where its team sent the last one (project, type), the case's subject as summary, what the customer wrote as a quotation in description, and the priority there that is nearest. " +
			"projects are those the person may make issues in, each with its types; priorities are the names there. needs are the fields the project won't do without, each with its choices: ask the person for them. files stay with the case. Only where an app that tracks issues is linked.",
		Input: app.Args(kase, "project? string: another project's key, to read what it needs", "type? string: another type there, by name")})
	a.Tool("GET /api/cases/{id}/issues", kit.Tool{Name: "find_like_issues", Title: "Find issues about the same",
		Description: "The issues in the linked app that share most of a case's subject, best first, as the person may read them there: look here before escalating, and link_case to one that is the same.", Input: app.Args(kase)})
	a.Tool("POST /api/cases/{id}/escalate", kit.Tool{Name: "escalate_case", Title: "Escalate a case",
		Description: "Makes an issue of a case in the linked app that tracks issues, as the person, and links the two: the case then shows how the issue stands, and the issue that a customer waits. " +
			"What is left out is as draft_escalation fills it in. The customer's name isn't sent: whoever may read the case sees it by the link. Ask the person first.",
		Input: app.Args(kase, "project? string: a project's key", "type? string: a type of issue there, by name", "summary? string", "description? string: Markdown", "priority? string: a priority there, by name", "fields? object: what else the project needs, by the names in draft_escalation's needs")})
	a.Tool("POST /api/cases/{id}/issues", kit.Tool{Name: "link_case", Title: "Link a case to an issue",
		Description: "Links a case to an issue that exists in the linked app, by its key. Many cases may point at one issue. read_linked says what a case is linked to, and unlink_record takes a link away.",
		Input:       app.Args(kase, "key string: the issue's key, like PAY-12", "words? string: what the customer wrote that the issue should know, as Markdown: the person's comment there")})
	a.Tool("POST /api/cases/{id}/split", kit.Tool{Name: "split_case", Title: "Split a case",
		Description: "Makes a new case of some of the customer's messages on a case, for a second problem they raised there: the same customer and account, owned and timed on its own. " +
			"item_ids are the customer's messages to take (kind customer in read_conversation, on this case itself); the case's first message, if taken, is copied and stays. " +
			"The case keeps a line where each one stood (kind moved), the new case's promises count from when the first of them came in, and a later mail answering one of them goes to the new case. " +
			"Nobody is mailed, and the ready-made reply to a new case leaves it out. values sets the new case's subject (the first message's own, or its first words, unless set), " +
			"priority (the case's unless set), owner_team_id (the case's team unless set) and owner_id (nobody on the team unless set). Answers the new case's id and number. Ask the person first.",
		Input: app.Args(kase, "item_ids integers: the customer's messages to take, from read_conversation", "values? object: the new case's subject, priority, owner_team_id and owner_id, by name")})
	a.Tool("POST /api/cases/{id}/split/undo", kit.Tool{Name: "undo_split", Title: "Undo a split",
		Description: "Takes a split back while nothing but what it brought is on the case it made: every message goes back where it stood, and the case it made is removed outright, " +
			"with nothing left of it. Once anyone has written on that case it stays; merge it back instead. Answers the case it was split from.",
		Input: app.Args("id integer: the case the split made")})
	a.Tool("GET /api/cases/{id}/ratings", kit.Tool{Name: "case_ratings", Title: "Read a case's ratings",
		Description: "What a case's customer answered to \"How did we do?\", oldest first: Good or not (is_good), their words (remark) and when.", Input: app.Args(kase)})
	a.Tool("GET /api/cases/{id}/customer-links", kit.Tool{Name: "customer_links", Title: "Read a case's customer links",
		Description: "The address of the customer's own page for a case (their conversation, without notes, and a reply box) and, while it waits, of their rating, for someone who may " +
			"change the case; and, where a reply would be mailed, the address it goes from (mail) and through which system (mail_system). Give the links to the customer only when the person says so.",
		Input: app.Args(kase)})
	a.Tool("GET /api/macros", kit.Tool{Name: "list_macros", Title: "List saved replies",
		Description: "The saved replies the person may use: each with its id, name, whose it is (mine, team, everyone) and its steps (text with merge fields, fields to set, a tag, whom to assign)."})
	a.Tool("GET /api/cases/{id}/macros/{macro}", kit.Tool{Name: "preview_macro", Title: "Preview a saved reply on a case",
		Description: "What a saved reply would do to a case, writing nothing: its text with the case's merge fields filled in, the fields it sets, its tags and whom it assigns. " +
			"To use it, send the text with reply_to_case and its id as macro_id.",
		Input: app.Args(kase, "macro integer: the saved reply's id")})
	macro := []string{"name string: what it is called", "whose string: mine, team or everyone; a team's or everyone's is an Admin's", "team_id? integer: the team, for whose team",
		`actions objects: its steps in order, each {"do": "text", "text": "Hi {{Contact.FirstName}},"}, {"do": "set", "values": {"priority": "High", "stage_id": 11}} (stage_id: the status a reply leaves the case at), {"do": "tag", "tag": "warranty"} or {"do": "assign", "team": 2, "user": 5}`}
	a.Tool("POST /api/macros", kit.Tool{Name: "save_macro", Title: "Save a reply", Description: "Makes a saved reply. Answers its id. Ask the person first.", Input: app.Args(macro...)})
	a.Tool("PATCH /api/macros/{id}", kit.Tool{Name: "change_macro", Title: "Change a saved reply",
		Description: "Changes a saved reply: the person's own, or for an Admin any. Send the whole of it.", Input: app.Args(append([]string{"id integer: the saved reply's id"}, macro...)...)})
	a.Tool("DELETE /api/macros/{id}", kit.Tool{Name: "remove_macro", Title: "Remove a saved reply",
		Description: "Switches a saved reply off: the person's own, or for an Admin any.", Input: app.Args("id integer: the saved reply's id")})
	a.Tool("GET /api/articles/search", kit.Tool{Name: "search_articles", Title: "Search knowledge articles",
		Description: "Published articles the person may read whose words match, best first: each with its id, title, address (slug), category, visibility (public: in the help " +
			"center; internal: for colleagues) and when it was published. Use insert_article for one's words.",
		Input: app.Args("q string: the words", "limit? integer: how many, 50 unless set")})
	a.Tool("GET /api/articles/{id}/insert", kit.Tool{Name: "insert_article", Title: "Read an article to insert",
		Description: "An article's published words as plain text, to put in a reply, and its address in the help center if it is public.", Input: app.Args("id integer: the article's id")})
	a.Tool("GET /api/articles/{id}/versions", kit.Tool{Name: "article_versions", Title: "Read an article's versions",
		Description: "An article's published versions, newest first, with which one readers see. Its draft is the article itself, read with get_record.", Input: app.Args("id integer: the article's id")})
	a.Tool("POST /api/articles/{id}/publish", kit.Tool{Name: "publish_article", Title: "Publish an article",
		Description: "Makes an article's draft (its title and body as they are now) a new published version, which readers see: in the help center too, if it is public. Ask the person first.",
		Input:       app.Args("id integer: the article's id")})
	a.Tool("POST /api/articles/{id}/unpublish", kit.Tool{Name: "unpublish_article", Title: "Unpublish an article",
		Description: "Takes an article out of readers' sight, and out of the help center; its versions are kept.", Input: app.Args("id integer: the article's id")})
	a.Tool("GET /api/suspended", kit.Tool{Name: "list_held_mail", Title: "List held mail",
		Description: "Mail a support mailbox received and did not make a case of, newest first, and why: blocked (its sender is blocked), automatic (an automatic reply), loop (our own " +
			"mail come back), too_many (over 20 from one sender, or over 200 new cases at one address, in an hour) or unreadable (the desk could not take it; reason says why). " +
			"Past 500 in a day at one mailbox, is_cut says its words were not kept; dropped names the attachments held mail does not keep. Held mail goes after 14 days."})
	a.Tool("POST /api/suspended/{id}/release", kit.Tool{Name: "release_mail", Title: "Release held mail",
		Description: "Makes held mail the case, or the reply on its case, it would have been, and lets a blocked sender in again. Ask the person first.", Input: app.Args("id integer: the held mail's id")})
	a.Tool("DELETE /api/suspended/{id}", kit.Tool{Name: "discard_mail", Title: "Delete held mail",
		Description: "Deletes held mail; with block, its sender's mail is held from now on. Ask the person first.",
		Input:       app.Args("id integer: the held mail's id", "block? string: true to hold its sender's mail from now on")})
	policy := []string{"name string", "criteria? string: a formula over the case that it fits, like ISPICKVAL(priority, \"Urgent\"); empty for every case",
		"position? integer: a case takes the first promise that fits, lowest first", "first_reply_minutes? integer", "next_reply_minutes? integer: each later reply, from the customer's message",
		"resolution_minutes? integer: solved within", "warning_minutes? integer: warn this long before a breach, 30 unless set",
		"business_hours? boolean: count only business hours, without nights, weekends and holidays: each case's own, unless business_hours_id names others",
		"business_hours_id? integer: the business hours its clocks count, from read_business_hours; leave it out for each case's own", "is_active? boolean"}
	a.Tool("GET /api/setup/sla", kit.Tool{Name: "read_sla_policies", Title: "Read the promises",
		Description: "For an Admin: the promises (SLA policies), in the order a case is fitted to them, each with what it promises in minutes, whether it counts business hours, and which (business_hours_id; none for each case's own)."})
	a.Tool("POST /api/setup/sla", kit.Tool{Name: "save_sla_policy", Title: "Make a promise",
		Description: "For an Admin: makes a promise; every open case's clocks are worked out again. Ask the person first.", Input: app.Args(policy...)})
	a.Tool("PATCH /api/setup/sla/{id}", kit.Tool{Name: "change_sla_policy", Title: "Change a promise",
		Description: "For an Admin: changes a promise; send the whole of it. Every open case's clocks are worked out again. Ask the person first.",
		Input:       app.Args(append([]string{"id integer: the promise's id"}, policy...)...)})
	a.Tool("DELETE /api/setup/sla/{id}", kit.Tool{Name: "remove_sla_policy", Title: "Remove a promise",
		Description: "For an Admin: deletes a promise; its cases are fitted to the others. Ask the person first.", Input: app.Args("id integer: the promise's id")})
	holiday := []string{"name string", "start_date string: like 2026-12-25", "end_date? string: the last day, if more than one",
		"business_hours_ids? integers: the business hours that keep it, from read_business_hours; a new holiday is kept by every one when this is left out, a change keeps those it had"}
	a.Tool("GET /api/setup/holidays", kit.Tool{Name: "read_holidays", Title: "Read the holidays",
		Description: "For an Admin: the days business hours do not count, which stop a promise's clock, each with the business hours that keep it (business_hours_ids)."})
	a.Tool("POST /api/setup/holidays", kit.Tool{Name: "save_holiday", Title: "Add a holiday",
		Description: "For an Admin: adds a holiday, typed once, to as many business hours as keep it. The clocks that count in them are worked out again. Ask the person first.", Input: app.Args(holiday...)})
	a.Tool("PATCH /api/setup/holidays/{id}", kit.Tool{Name: "change_holiday", Title: "Change a holiday",
		Description: "For an Admin: changes a holiday, and with business_hours_ids which business hours keep it.", Input: app.Args(append([]string{"id integer: the holiday's id"}, holiday...)...)})
	a.Tool("DELETE /api/setup/holidays/{id}", kit.Tool{Name: "remove_holiday", Title: "Remove a holiday",
		Description: "For an Admin: removes a holiday from every business hours that kept it.", Input: app.Args("id integer: the holiday's id")})
	schedule := []string{"name string: like Weekdays or Europe", "time_zone string: an IANA name like America/Denver or Europe/Berlin",
		"week objects: each open stretch of the week, {weekday: 0 Sunday to 6 Saturday, from_minute, to_minute: minutes after midnight}, like {\"weekday\": 1, \"from_minute\": 540, \"to_minute\": 1020} for Monday 9 to 5; none open counts every hour"}
	a.Tool("GET /api/setup/hours", kit.Tool{Name: "read_business_hours", Title: "Read the business hours",
		Description: "For an Admin: every set of business hours (schedules), the default first: its name, time zone and week, the holidays it keeps, the teams whose cases take it, " +
			"the response times that name it, and how many open cases have a clock that counts in it."})
	a.Tool("POST /api/setup/hours", kit.Tool{Name: "save_business_hours", Title: "Make business hours",
		Description: "For an Admin: makes a set of business hours, for a team or a region. The first a company makes is its default. Ask the person first.", Input: app.Args(schedule...)})
	a.Tool("PATCH /api/setup/hours/{id}", kit.Tool{Name: "change_business_hours", Title: "Change business hours",
		Description: "For an Admin: changes business hours' name, time zone and week; send the whole of them. The clocks that count in them are worked out again. Ask the person first.",
		Input:       app.Args(append([]string{"id integer: the business hours' id"}, schedule...)...)})
	a.Tool("DELETE /api/setup/hours/{id}", kit.Tool{Name: "remove_business_hours", Title: "Remove business hours",
		Description: "For an Admin: removes business hours that are not the default. The cases that count in them count in the default from then on, and their clocks are worked out again. " +
			"Say how many open cases that is (read_business_hours) and ask the person first.", Input: app.Args("id integer: the business hours' id")})
	a.Tool("POST /api/setup/hours/{id}/default", kit.Tool{Name: "make_default_hours", Title: "Make business hours the default",
		Description: "For an Admin: makes business hours the default, which a case counts in when its team has none. Cases keep the hours they have. Ask the person first.",
		Input:       app.Args("id integer: the business hours' id")})
	a.Tool("PUT /api/setup/teams/{id}/hours", kit.Tool{Name: "set_team_hours", Title: "Set a team's business hours",
		Description: "For an Admin: the business hours a team's cases count in, taken by each case made in the team or handed to it. Ask the person first.",
		Input:       app.Args("id integer: the team's id", "business_hours_id? integer: from read_business_hours; leave it out for the default")})
	a.Tool("PUT /api/cases/{id}/hours", kit.Tool{Name: "set_case_hours", Title: "Set a case's business hours",
		Description: "The business hours a case's promises count in, chosen by hand, so a team it is handed to leaves them. Answers its promises, worked out again.",
		Input:       app.Args("id integer: the case's id", "business_hours_id? integer: the business hours, from find_records on business_hours; leave it out to give it its team's again")})
	// How a support mailbox's team gets the cases its mail makes.
	giveOut := "give_out? string: turn or fewest gives each case its mail makes to someone in the team at once, in turn or to whoever has fewest open, of those here who hold every skill it needs and are under their most open cases at once, else it waits in the team's queue; empty: the team holds it until someone takes it; left out: as it was"
	a.Tool("GET /api/setup/mailboxes", kit.Tool{Name: "read_mailboxes", Title: "Read the support mailboxes",
		Description: "For an Admin: the support mailboxes, each with its address, the team its cases go to, give_out (turn or fewest: each case its mail makes is given out in the team at once; null: the team holds it until someone takes it), the system it is connected through and its state."})
	a.Tool("POST /api/setup/mailboxes", kit.Tool{Name: "connect_mailbox", Title: "Connect a support mailbox",
		Description: "For an Admin: connects a support mailbox to the stand-in, the mail system for trying the desk out; Google and Microsoft mailboxes connect in Connections. Ask the person first.",
		Input:       app.Args("address string: like support@example.com", "team_id? integer: the team its cases go to", giveOut)})
	a.Tool("PATCH /api/setup/mailboxes/{id}", kit.Tool{Name: "change_mailbox", Title: "Change a support mailbox",
		Description: "For an Admin: the team a support mailbox's cases go to, whether they are given out automatically there (omnichannel routing for email, auto-assign), or switches it off or on. " +
			"Send team_id each time: left out, the mailbox goes to no team. Ask the person first.",
		Input: app.Args("id integer: the mailbox's id", "team_id? integer: the team", giveOut, "is_active? boolean")})
}
