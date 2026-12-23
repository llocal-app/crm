package app

import (
	"github.com/llocal-app/crm/base/app"
	"llocal.app/kit"
)

// The mail and calendar tools a person's AI agent has, each one of the routes in mail.go,
// called as that person.

func (a *api) mailTools() {
	a.Tool("GET /api/setup/connections", kit.Tool{Name: "connection_setup", Title: "What to enter at Google or Microsoft",
		Description: "For an Admin: what to make at Google Cloud's console or Microsoft Entra so the company's own mail and calendar connect: each app's name, the return address to enter, " +
			"the permissions to add, and notes (Google: a consent screen of type Personal for one person with a gmail.com address, Internal for a Workspace; Microsoft: the certificate to upload, " +
			"so no secret crosses). The same for Slack (the manifest to make its app from, and whether a sleeping app can miss Slack's three seconds), Zoom (its Server-to-Server OAuth app's scopes), " +
			"and Teams (its channels, and how a channel's workflow address is made). Also whether secrets can be kept yet (sealing: CRM_SEAL_KEY is set), and the mail settings. Nothing here is a secret."})
	a.Tool("GET /api/connections", kit.Tool{Name: "connection_status", Title: "See connected mailboxes",
		Description: "The person's connections (every one, for an Admin): system, address, who connected it, what was granted, its state (connected, failing, reconnect, disconnected) " +
			"and error, and each mailbox's sync: when it last read, how far back its first sync has got, and slices that failed with when they are tried again. Tokens are never shown."})
	a.Tool("POST /api/mail/draft", kit.Tool{Name: "draft_email", Title: "Draft an email",
		Description: "Fills in an email from a record without sending it: a template's words or the ones given, merge fields like {{Contact.FirstName}} worked out on the record, " +
			"the person's signature, the address it would go from and to (writers: every address of theirs it could go from). A merge field the record has nothing for is left as written and named in unfilled: " +
			"write it in or take it out, since send_email refuses while one is left. Show it to the person before send_email.",
		Input: app.Args("record_id integer: the record it is written on", "person_id? integer: a lead or contact it is to", "to? strings: addresses it goes to",
			"cc? strings: addresses to copy", "bcc? strings: addresses to copy unseen by the rest", "subject? string: the subject", "body? string: the words, as plain text",
			"reply_to? integer: the message it answers: it goes from the address that was written to", "from? string: another of the person's own addresses",
			"template_id? integer: a template, from list_templates", "quote_id? integer: a quote it sends, written on its opportunity: with no words given, the quote's own, {{Quote.Link}} where its link will go")})
	a.Tool("POST /api/mail/send", kit.Tool{Name: "send_email", Title: "Send an email",
		Description: "Sends an email from a record through the person's own connected mailbox: logged on the record at once and sent within a minute, or at send_at. " +
			"No tracking is added. Replies thread when reply_to names the message answered. With quote_id the mail sends that quote: it is shared as it goes (a Draft becomes Sent) and " +
			"{{Quote.Link}} in the words becomes its customer's link; attach its PDF from quote_pdf. Always show the person the draft and ask before sending.",
		Input: app.Args("record_id integer: the record it is written on", "person_id? integer: a lead or contact it is to", "to? strings: addresses it goes to",
			"cc? strings: addresses to copy", "bcc? strings: addresses to copy unseen by the rest", "subject? string: the subject", "body? string: the words, as plain text",
			"template_id? integer: a template, from list_templates", "file_ids? integers: files on the record to attach", "reply_to? integer: the message it answers",
			"from? string: another of the person's own addresses, from draft_email's writers", "remind_days? integer: with no answer in so many days, 1 to 90, a task to follow up is made for the person",
			"send_at? string: send later, like 2026-12-08T15:00:00Z", "key? string: a key of your own for this message: sent again with the same key, it goes once",
			"quote_id? integer: a quote the mail sends")})
	a.Tool("DELETE /api/mail/{item}", kit.Tool{Name: "take_back_email", Title: "Take back an email that hasn't gone",
		Description: "Takes back a message the person sent for later, before it goes: nothing is sent, and it leaves the record. Answers what it was (record_id, from, to, cc, bcc, " +
			"subject, body, file_ids, reply_to, remind_days), to write again or send with send_email. Ask the person first.",
		Input: app.Args("item integer: the message, from the record's timeline")})
	a.Tool("GET /api/templates", kit.Tool{Name: "list_templates", Title: "List email templates",
		Description: "The email templates the person may use: their own, and those in shared folders, each with its subject, body with merge fields, and whose fields they are."})
	a.Tool("POST /api/templates", kit.Tool{Name: "make_template", Title: "Make an email template",
		Description: "Makes an email template. A folder shares it with everyone; with none it is the person's own. Merge fields like {{Contact.FirstName}} are checked against the object's fields.",
		Input: app.Args("name string: its name", "folder? string: a shared folder to put it in", "object? string: whose fields its merge fields are: contact, lead, account, opportunity, case",
			"subject string: the subject", "body string: the words, as plain text")})
	a.Tool("PATCH /api/templates/{id}", kit.Tool{Name: "change_template", Title: "Change an email template",
		Description: "Changes an email template: send it whole, as list_templates gives it, changed. Its maker's to change, or an Admin's. Ask the person first.",
		Input:       app.Args("id integer: the template, from list_templates", "name string", "folder? string", "object? string", "subject string", "body string")})
	sequence := []string{"name string: its name, unique", "steps objects: in order, each {kind: mail, wait_days, email_template_id: from list_templates or make_template, is_reply: " +
		"true to send in the thread of the mail before} or {kind: task, wait_days, task_subject, task_type?: one of the task's Types, Call for a call}; wait_days is after the step " +
		"before, 0 to 90", "is_active? boolean: false makes it switched off, so nobody can be enrolled until it is switched on; true unless set",
		"send_days? string: the weekdays it sends on, digits 0 (Sunday) to 6, like 12345; the company's working days unless set",
		"from_minute? integer: sending starts, minutes after midnight in the sender's time zone", "to_minute? integer: sending ends"}
	a.Tool("POST /api/sequences", kit.Tool{Name: "make_sequence", Title: "Make a sequence",
		Description: "Makes a sequence: steps of mail from templates and tasks, with waits of days, sent from the mailbox of whoever enrols someone, inside its sending hours. " +
			"Making one enrols nobody: enrol does. Answers its id. Ask the person first.", Input: app.Args(sequence...)})
	a.Tool("PATCH /api/sequences/{id}", kit.Tool{Name: "change_sequence", Title: "Change a sequence",
		Description: "Changes a sequence: send it whole, as list_sequences gives it, changed; is_active false switches it off. A step that was there keeps its report. " +
			"Its maker's to change, or an Admin's. Ask the person first.", Input: app.Args(append([]string{"id integer: the sequence, from list_sequences"}, sequence...)...)})
	a.Tool("GET /api/sequences", kit.Tool{Name: "list_sequences", Title: "List sequences",
		Description: "Every sequence: its steps (mail from a template, or a task, each after a wait of days), each step's report (sent, replied, booked), how many are in it now and why people stopped. " +
			"With people named, which of them are in each now, and how many of its steps are done for them: never enrol someone already in.",
		Input: app.Args("people? string: leads' and contacts' ids, separated by commas")})
	a.Tool("POST /api/sequences/{id}/enrol", kit.Tool{Name: "enrol", Title: "Enrol people in a sequence",
		Description: "Puts leads or contacts in a sequence; its mail goes from the person's own mailbox, spaced, inside sending hours, up to the mailbox's day's number, and stops on a reply, " +
			"a bounce, a booked meeting or an unsubscribe. 250 at a time at most: it is not a newsletter tool. Answers who was skipped and why. Ask the person first.",
		Input: app.Args("id integer: the sequence, from list_sequences", "people integers: the leads' and contacts' ids")})
	a.Tool("GET /api/sequences/{id}/people", kit.Tool{Name: "sequence_people", Title: "See who is in a sequence",
		Description: "Who is and was in a sequence, the newest first: each lead or contact the person may read, how many of its steps are done for them, when the next is due, " +
			"and why they stopped (replied, bounced, booked, unsubscribed, by_hand, or support_mailbox: the address it sent from became a support mailbox).",
		Input: app.Args("id integer: the sequence, from list_sequences")})
	a.Tool("GET /api/calendar/free", kit.Tool{Name: "free_times", Title: "Find free times",
		Description: "When the person is free for a meeting of a length over the next days, inside the company's business hours, from their connected calendar and their events here, as UTC times. " +
			"With colleagues named, when all of them are free.",
		Input: app.Args("days? integer: how many days ahead, 1 to 14; 7 unless set", "minutes? integer: the meeting's length; 30 unless set", "with? string: colleagues' ids, separated by commas")})
	a.Tool("POST /api/connections/practice", kit.Tool{Name: "connect_practice_mailbox", Title: "Connect a practice mailbox",
		Description: "For an Admin: connects a practice mailbox and calendar at their own address, for trying mail out before Google or Microsoft is set up. " +
			"Mail written through it is kept on its record and goes to nobody. Ask the person first."})
	a.Tool("POST /api/connections/ask", kit.Tool{Name: "ask_for_mail", Title: "Ask an Admin to set up mail",
		Description: "For a person who can't write from the CRM because nobody has joined it to the company's Google or Microsoft 365 yet: tells every Admin, in their bell and by mail, " +
			"once a day at most; with about chat, it asks for Slack, Teams or Zoom instead. It answers when they were asked. Ask the person first.",
		Input: app.Args("about? string: chat to ask for Slack, Teams or Zoom; mail unless set")})
	a.Tool("GET /api/booking-pages", kit.Tool{Name: "booking_pages", Title: "List booking pages",
		Description: "The person's booking pages and their teams': each one's address to give a stranger, what to expect and where, its lengths, hours, gap, questions and meeting link, " +
			"and for each kind of link (meet, teams, zoom) whether its bookings would get one now (ready, practice, or off with why)."})
	a.Tool("GET /api/events/{id}/booking", kit.Tool{Name: "event_booking", Title: "Read an event's booking",
		Description: "Whether an event was booked by a stranger on a booking page: the page's name and address, whether the person may move or cancel it, whether what the booker is sent reaches them " +
			"(mailed is false while the host's mail is a practice one, which goes to nobody), and for who may change it the booker's own page. Null when nobody booked it.",
		Input: app.Args("id integer: the event")})
	a.Tool("POST /api/events/{id}/booking/move", kit.Tool{Name: "move_booking", Title: "Move a booked meeting",
		Description: "Moves a meeting a stranger booked to another time still to come, keeping its length; the booker is mailed the new time with their link to move or cancel, where the host's mail sends. Ask the person first.",
		Input:       app.Args("id integer: the event", "start string: the new start, a UTC time like 2026-12-15T17:00:00Z")})
	a.Tool("POST /api/events/{id}/booking/cancel", kit.Tool{Name: "cancel_booking", Title: "Cancel a booked meeting",
		Description: "Cancels a meeting a stranger booked: it leaves the host's calendar, the event goes to the Recycle Bin, and the booker is mailed with a link to book another time, where the host's mail sends. Ask the person first.",
		Input:       app.Args("id integer: the event")})
	a.Tool("POST /api/mail/{item}/private", kit.Tool{Name: "mark_mail_private", Title: "Make a mail thread private",
		Description: "Makes a thread from the person's own mailbox theirs alone, or with private false, read as the company reads mail again.",
		Input:       app.Args("item integer: a message of the thread", "private boolean: true to make it private")})
	a.Tool("POST /api/mail/ignore", kit.Tool{Name: "stop_logging", Title: "Stop logging an address",
		Description: "Keeps every message to or from an address out of the CRM from now on, or with stop false lets it in again.",
		Input:       app.Args("address string: the email address", "stop boolean: true to stop logging it")})
}
