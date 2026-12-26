# Parity: what a company switching in gets, and what it gives up

This CRM is for a small or mid company that sells and supports its customers: leads,
accounts, deals, a forecast, quotes, a support desk with promised response times, a help
center, flows, reports and dashboards, in one app with one database file. People, sign-in,
groups and roles come from the host it runs on, not from the CRM.

It is not a platform to program. It has no code language, no page builder, no territories,
no multiple currencies, no configure-price-quote, no marketing site or ads, no chat or phone
channel yet, and no bulk newsletters. Some of that is decided and stays out; the rest is
listed under "Not yet" at the end.

Each line below is something a small or mid company compares when it buys Salesforce's Sales
and Service editions for small business, Zendesk's Suite plans, or HubSpot's Sales Hub and
Service Hub at Starter and Professional. The lines were drawn from those vendors' pricing and
edition pages as they read on 2026-12-06. "From" says which of the three a buyer would look
for the line in: **S** Salesforce, **Z** Zendesk, **H** HubSpot. Nothing here says more about
the three than whether a line is something their pages offer at those editions.

Every mark was checked against this repository's code and tests, not its documents, on
2026-12-06 (commit `1ac1c07`). Marks:

- **Done**: there, with where and the test that proves it, and how it differs if it does.
- **Partly**: what works, and exactly what is missing.
- **On purpose**: left out by a decision; what a person does instead.
- **Being built**: not in this tree yet.
- **Planned**: e-signature, phone, chat and newsletters in a later set.
- **Missing**: not there, and no decision excuses it.

Paths are from the repository's root. Go tests are named by function; browser tests by their
file in `web/e2e/`. A line that names no test is seen on the screen before a release.

## Leads and accounts

| Line | From | Mark | Where, and how it differs |
|---|---|---|---|
| Leads with a status path | S Z H | Done | `record.ts`; `TestConvertIntoAContactAlreadyHere`, `record.spec`. Ends at Unqualified with a reason |
| Web-to-lead form, embeddable | S H | Done | `forms.go`; `TestFromAFormToAQuote`, `setup-a-pictures.spec`. A trap field and 10 sends an hour per address; no CAPTCHA |
| Lead assignment on arrival, round robin | S H | Done | a flow's Assign step or a form's team (`base/engine/flowrun.go`, `forms.go`); `TestAFormsLeadsHaveAnOwner`. Turn order skips people marked away; not balanced by load |
| Lead scoring by rules (fields and activity) | S H | Partly | `scoring.go`, `base/engine/tally.go`; `TestLeadScoring`. Works; the "replies to mail" and "books a meeting" rules always score 0 until mail is here, and the screen does not say so |
| Predictive or AI scoring | S H | Missing | point rules only |
| Convert a lead to account, contact and deal, matching what exists | S | Done | `convert.go`; `TestConvertIntoAContactAlreadyHere`, `record.spec`. Matches by domain, company or email; the lead keeps its id and history |
| Lead source carried by Convert | S | Done | `convert.go`; `TestConvertCarriesTheLeadsSource`. To the contact the lead becomes and the opportunity made with it, and to a contact already here that had none; one that had its own keeps it |
| Duplicate warning while typing a new record | S H | Partly | `GET /api/same/check/{object}` (`base/engine/same.go` `SameCheck`), by every rule of the object, in about a millisecond; `TestTheDuplicatesContract`. The form (`base/web/form/form.ts`) still warns on the same name only until its screen uses it |
| Duplicate rules that block a save | S | Done | rules per object (email, phone, domain, name, company or exact; merge, ask, warn or block), standard ones on from the start, at every way in (`base/engine/same.go`); `TestWhatARuleDoes`, `TestEveryWayInMeetsTheRules`, `TestAnImportMeetsTheRules`, `same.spec`. A block is said only to a person who may read the match; anyone else's save waits in the queue. On the form the refusal names the rule that stops it, a press from the rules page, where every rule that can stop a save stands under its object; Setup's month counts the pairs kept apart beside those merged and waiting |
| Find duplicates among records already here | S H | Done, no screen | a sweep in the tick's slices when a rule is made or changed, and nightly for what changed (`base/engine/samesweep.go`); the queue in groups, not the same remembered for good; `TestTheSweep`, `TestTheStandardRules` |
| Merge two leads, contacts or accounts, field by field | S Z H | Done | any object, by a rule's defaults or field by field, undone within 30 days (`base/engine/samemerge.go`); `TestMerge`, `TestAMergeThenAnUndoLeavesTheFileAsItWas`, `TestAPullAfterAMergeUpdatesTheSurvivor`, `same.spec`. On screen from a record's "…" and from a list's bar with exactly two ticked (`list.ts`, `base/web/same/merge.ts`). Says which record stays and that the other goes; every differing value, a blank one too, is a press to take, and the toast names the record by the name it will have. The record that stays keeps its own values unless another is picked, a blank filled from the other; why the other's may be the one to take is said beside it |
| A merge confirmed before it acts | S | Done | `base/web/same/duplicates.ts`, `base/web/same/merge.ts`. Merge asks once, its last press saying `Keep X, merge Y into it`, with Back; Undo stays after |
| Account hierarchy (parent account) | S H | Done | `accounts.go` `family`, `base/web/record/about.ts`; `TestAnAccountsFamily`, `sales.spec`. The tree from its top, each a press away, with the family's open pipeline summed from what the viewer may read; up to 200 accounts |
| One contact at several accounts | S | Done | `account_person`; `base/web/record/about.ts`; `TestAContactAtTwoAccounts`, `sales.spec`. Drawn on the account (People from other accounts, with their roles) and on the contact (Other accounts) |
| Contact roles on a deal | S H | Done | `opportunity_contact_role`; `TestFromAFormToAQuote`, `record.spec` |
| Account email domains | S H | Done | `accounts.go` `domains`, `base/web/record/about.ts`; `TestNoWayToAPrivateDeal`, `sales.spec`. Changed as chips with the account's details; read by Convert, support mail and the duplicate check |
| Company data enrichment | H | Done | by the company's own AI agent with its own web search, not a data vendor: the skill `crm-enrich-companies` and the tools `find_company_gaps` and `fill_company_data` (`enrich.go`, `engine/enrich.go`). Fills only blank company fields of accounts and open leads (website, email domains, industry, employees, phone, billing address, description, a parent already here, revenue a company publishes, and custom fields named), as the person; each value is a line of the record's history with Undo, and one note names the values and the pages they came from; a record looked for is left 30 days (`TestAnAgentFillsOnlyWhatIsBlank`, `TestAnAgentFillsOnlyWhatThePersonMay`, `enrich.spec`). Asked from Bring your agent, or for one record from an account's or a lead's menu; nothing runs by itself unless the agent can schedule its own runs, which the skill offers. Each run has its page, Company data (`/company-data`, `engine/enrichruns.go`), as an enrichment history: who asked, through which agent, what for and how far it got, live as the agent works; each record filled with its values and their pages, skipped with why, or waiting for the person to choose among the companies it could be; Undo for a value, a record or the run; a record's own agent-filled values each open on their pages and run (`TestARunIsSeenAsTheAgentWorks`, `TestARunShowsOnlyWhatThePersonMayRead`, `enrich.spec`) |
| An agent's work, linked | - | Done | every tool that changes something answers `url`, the whole address of the page where the person sees it (the record, the move's track, Connections, a company data run, the Prospecting page), worked out once from the tool's route (`links.go`, `TestEveryChangeSaysWhereToLook`); every skill ends by giving that page and opening it where the agent drives a browser |
| Saved list views: filters, sort, columns, shared or own | S Z H | Done | `base/engine/structure.go` `SaveView`; `base/engine/share.go`; `TestWhoOpensChangesAndStarsWhatIsShared`, `list.spec`. Shared with a person or a team by whoever owns it, with everyone by an Admin |
| Whose records a view holds, on its face and changed there | S | Done | `list.ts` `whose`. A saved view says `Mine`, `My team's` or `Everyone's` as its first chip, which offers the others; the Owner column can be added to any view, Mine too |
| Mass update from a list view | S Z H | Done | `base/engine/write.go` `Bulk`; `list.spec`. Up to 200 ticked rows, all or nothing |
| Mass change owner | S Z H | Done | same; `list.spec` |
| Mass delete | S Z H | Done | same; to the Recycle Bin |
| Mass add to a campaign | S | Done | `list.ts`; `list.spec` |
| Edit in a list's cell | S H | Done | `base/web/list/table.ts`; `record.spec`. A clash with someone's change is shown, not lost |
| Export a list to CSV | S H | Done | `list.spec`. The button says how many rows it will write and that they go as CSV, and the toast names the file; none is offered while there is nothing to write |
| A list too large to read at once still shows its first rows | S | Done | `list.ts`, `base/web/list/table.ts`; `list.spec`. Counting it may run out of time: the first rows show with what is open among them; reading it in the order asked may too, and it is read in the order kept |
| Open records only, in one press | S H | Done | `list.ts` `onlyOpen`. Any object that closes offers "Open only" beside its filters; it adds the filter, which stays editable. Not offered while the stages chosen are all open |
| An account's won and lost deals on its page | S H | Done | `accounts.go` `closed`, `base/web/record/about.ts`. Open ones first, the closed folded under "Won and lost", all one press away |
| Hand a record to someone the giver can't read for | S | Done | `base/app/records.go` `change` (`out_of_sight`). Said as done, with who has it now, and the list opens |
| Change owner tells the new owner and moves the record's open tasks | S H | Done | `record.ts` `changeOwner`. The dialog says the new owner is told in their notifications (the bell's "assigned"); its open tasks of the old owner's go too unless unticked. No mail is sent: the bell is the notice |
| Undo a hand-over | S | Done | `record.ts` `changeOwner`. Held for the toast's moment, so Undo works even when the new owner's records are not the giver's to read |
| Save and Save as new on a changed list view | S | Done | `list.ts`; `list.spec`. Save keeps the change in a view of one's own; Save as new names another; a standard view offers only Save as new |
| A filter edited where its chip stands | S H | Done | `list.ts`, `base/web/list/filters.ts`. The chip's body opens it filled in; its cross removes it. Open or closed opens as the stage's picklist |
| Email Opt Out from the record's menu, kept with who and when | S H | Done | `record.ts`, `066_booking_told.sql`, `launcher.go`; `TestAnOptOutIsInThePersonsChanges`. A lead's or contact's menu turns it on and off as All fields does; the field is tracked, so its changes say who turned it and when (an unsubscribe link is nobody here); search finds it by Salesforce's words |
| Records where a customer waits on a reply | S H | Done | the `waiting` scope of the query builder (`base/engine/query.go`), the standard view "Waiting for reply" of open deals, leads and contacts, a mark on its rows and a line on Home; `TestWaitingForReplyListsWhereACustomerWroteLast`. The customer wrote last on a linked mail thread the reader may read, in the last 14 days; the reader's own first, the longest wait next |
| Kanban board by stage | S H | Done | `engine` board; `TestABoardIsByAStageOrAPicklist`, `board.spec`. Deals and cases; other objects only by a view saved through the API |
| Tags | Z H | Done | `base/engine/tags.go`; `TestTags` |
| Follow a record | S Z H | Done | `base/app/screens.go`; `TestTheBell`, `record.spec` |
| Files on a record | S Z H | Done | `base/engine/files.go`; `TestFiles`, `TestAFileComesInPieces`, `record.spec`. Up to 2 GB a file, 250 MB unless the company says so |
| Recently viewed | S H | Done | `base/engine/write.go` `Viewed`; `TestTheAPI` |
| Global search | S Z H | Partly | `base/engine/query.go`; `TestSearch`, `screens.spec`. Every object's fields; notes, calls and replies are indexed but never searched. Cases come open first, the most pressing first |
| Campaigns with members and statuses | S | Partly | `accounts.go`; `TestFromAFormToAQuote`. Statuses and results are API only; no cost or return |
| Email opt-out and do-not-call | S H | Partly | the fields exist; nothing reads them, and a flow's mail goes to someone who opted out |
| Account and deal teams | S | On purpose | design section 11. A record can be owned by a team, whose members see it |
| Territories | S | On purpose | decided; use teams |
| Person accounts (a customer who is a person) | S | Missing | a contact with no account stands in |
| Account health, customer since | H | Missing | neither is kept (design section 13) |
| Clone a record | S | Done | `record.spec` |

## Opportunities and forecasting

| Line | From | Mark | Where, and how it differs |
|---|---|---|---|
| Several pipelines | S H | Done | `base/engine/pipelines.go`; `TestASecondPipeline`. In place of record types (decided) |
| Stages with probability and forecast category | S H | Done | `sales.go`; `TestFromAFormToAQuote`, `board.spec` |
| A manager's Home names who is furthest behind their quota | S | Done | `home.ts`. Under the team's figure, the person with the least of their quota won this quarter; both lines open the team's forecast, which says why someone not on the manager's teams is not there |
| Guidance for each stage on the path | S | Done | `record.ts`; `sales.spec`. Its first line under the current step, the rest behind its (i) |
| Fields required at a stage | S H | Done | `sales.go` needs; `TestASecondPipeline`. Fields only, not acts |
| Drag on the board, refused while needs are unmet | S H | Done | `board.spec`. The need is filled where it is asked |
| Stalled deals marked | S H | Done | `stage.stall_days`; `TestAStageSaysWhenADealStalls`, `sales.spec`. Days without activity, set per stage in Setup's Pipelines (14 unless set); worked out in the browser from the catalog. Home's Stalled link lists by the shortest stage's days |
| Won and lost reasons | S H | Done | `record.spec` |
| Next Step on the deal, kept with its tasks | S H | Done | `engine/tasks.go` `completed`, `opened`; `TestTheNextStepFollowsItsTasks`, `record.spec`, `board.spec`. A field as Salesforce's is, read under the path while a stage asks for it (`Next step: Call Dana Reyes`) and among the deal's fields; a task made or opened again on a deal with none becomes it, and done it moves on to the next open one |
| Closing sets the close date to today | S H | Done | `base/web/record/closing.ts`. Said in the close form, and changed there; Lost asks its reason, Won none |
| Forecast by period and category | S H | Done | `forecast.go`; `TestTheForecastIsASumByHand`, `forecast.spec` |
| Quotas | S H | Done | same. Monthly, revenue only. Set month by month from a person's row on the forecast (a Manager for the people in their teams, an Admin for anyone), each shown as a figure with the share won; `set_quota` for an agent; `TestTheForecastIsASumByHand`, `forecast.spec`. A dashboard's hero says the share of a quota in words and whose quotas it adds up, behind its (i) (`TestEachReadyMadeReportByHand`, `dashboards.spec`); within a hundredth of the pace it says On pace, in ink |
| Target and pace on the first page, the person's own and a manager's team's | S H | Done | `home.ts`. Each says whose (`of your $3.4M target`, `Your team: … of your team's … target`) |
| Manager's adjustment | S | Done | `forecast.go` `setCall`; `forecast.spec`. Per person, said as `Adjusted by you` beside the figure; the forecast's one expected figure counts it, at the top and in the team alike; `call_forecast` for an agent |
| Forecast rolled up by team | S H | Done | one level, a team; no hierarchy. The team's card says whom it covers and where teams are kept |
| Fiscal year | S H | Done | `base/engine/values.go`, `crm/setup/company.ts`; `TestTheYearStartsInAnyMonth`, `sales.spec`. The start month picked on a drawn year; the forecast, Home, every relative date in lists, reports and dashboards follow it. A report grouped by quarter still groups by calendar quarters |
| Fiscal and calendar quarters side by side in filters and dashboards | S | Done | `base/engine/values.go`, `base/web/list/filters.ts`, `dashboards.ts`; `TestFiscalAndCalendarQuartersSideBySide`. A year starting after January calls its quarters and years fiscal (This fiscal quarter, Last fiscal quarter, This fiscal year) and offers the calendar's beside them; the API also takes this_fiscal_quarter and this_calendar_year |
| Forecast history and trend | S | Missing | |
| Opportunity splits | S | On purpose | design section 11 |
| Deal history and time in stage | S H | Done | field history; time-in-stage report; `TestHistory` |
| AI deal insights or win likelihood | S H | Missing | the stage's probability only |
| Goals | H | Missing | quotas only |
| Deal and discount approvals | S H | Done | a flow's Ask (`base/engine/hold.go`); `TestAnAskHoldsTheChangeThatSetItOff` |

## Products and quotes

| Line | From | Mark | Where, and how it differs |
|---|---|---|---|
| Product catalog | S H | Done | generic list and record |
| Price books, several | S | Done | `products.go`; `TestFromAFormToAQuote`. One book a deal |
| Line items with quantity and discount; amount follows them | S H | Done | `products.go`, `crm/lines.ts`; `TestFromAFormToAQuote`, `TestAQuoteIsADocument`, `sales.spec`. Picked from the deal's price book (the standard one until it has one), quantity and discount typed in place, totals kept as one types; on a quote too. The first product says what the amount became and was, with Undo; the amount carries the products' mark and Edit says why it is not typed |
| Quote made from a deal | S H | Done | `products.go`; `TestFromAFormToAQuote`, `sales.spec` |
| Quote seen as its customer sees it | S | Done | `quote-life.ts`: See it as the customer opens the customer's page, which a colleague's look never counts as a view; a sent quote whose amount before tax differs from its open deal's says so, and brings the deal in line in a press |
| Quote as a printable page or PDF | S H | Done | `quotes.go`; `TestAQuoteIsADocument`, `TestAQuotesLinkShowsOnlyThatQuote`, `sales.spec`. A page that prints on as many sheets as it needs; the browser's print makes the PDF, and the server makes one to attach to mail (`quote_pdf`). The customer's signed link under `/quotes` is read-only, read as the quote's owner, and ends when the quote expires or is deleted. A look after it ran out is counted, not a view (`TestALookAfterAQuoteRanOutIsNoView`) |
| Branded quote templates | S H | Partly | `quotes.go`: the company's name and colour and the terms written once in Setup's Company; no logo, and one layout |
| Send a quote by email, its PDF attached | S H | Done | `quotes.go` `quotePDF`, `quotepdf.go`, `engine/compose.go`, `crm/quote-life.ts`; `TestAQuoteGoesByMail`, `sales.spec`. Send the quote opens the mail on its opportunity, to its contact, in the quote's words; its PDF is made into the opportunity's files and attached; its link is made as the mail goes, which marks it Sent. Copying the link stays beside it. Without a mailbox the composer says so and offers to connect one or ask an Admin. The PDF is drawn in Helvetica: a letter outside Western European ones is written as its plain Latin letter, and no logo is drawn in it |
| Quote signed online | H | Planned | e-signature is in a later set |
| Quote approval | S H | Done | a flow's Ask on a quote; no test of its own |
| Tax and shipping | S H | Partly | typed by hand; no tax rates |
| Several currencies | S H | On purpose | one currency |
| Recurring revenue and schedules | S H | Missing | |
| Orders and contracts | S | Missing | |
| Payments | H | Missing | |
| Configure-price-quote | S | On purpose | decided |

## Activities

| Line | From | Mark | Where, and how it differs |
|---|---|---|---|
| Tasks with due date, owner, priority | S Z H | Done | `engine/tasks.go`; `TestTasks`, `tasks.spec` |
| Task reminder at a time | S H | Partly | a reminder reaches the bell; no screen sets one, and a task has a day, not a time |
| Recurring tasks | S | Done | `TestTasks`, `tasks.spec` |
| Log a call, meeting or note | S H | Done | `base/engine/talk.go`; `TestActivitiesThroughTheAPI`, `record.spec`. A call and its follow-up in one act, and the open call task with the person called ticked by it, which a press leaves open |
| Change or delete a logged activity | S H | Done | `base/engine/talk.go`, `base/engine/talkbin.go`, `base/web/talk/timeline.ts`; `TestATimelineShowsEachKindInOrder`, `TestNobodyReadsAPrivateDealsNotesAnotherWay`. A note's, call's or meeting's words, from its line's "…", by whoever wrote it or an Admin; deleted, it waits 30 days in the Recycle Bin and comes back whole. Mail is not changed |
| Notes in rich text | S Z H | Done | `base/web/editor`, `base/engine/prose.go`; `TestARichField`, `editor.spec`. Headings, lists, checklists that tick in place, tables, code, quotes, panels, folds, links, dates, status marks, mentions of a person or a team, emoji, pictures and files; Markdown as it is typed and pasted; a case's number becomes its link; a draft is kept until it is saved. An agent or a key gives and takes Markdown |
| React to a note, link to it, read the oldest first | S Z H | Done | `base/web/talk`; `editor.spec` |
| Every emoji by group, name and word; skin tones; the company's own, still or moving, with other names | S | Done | `base/web/emoji`, `base/engine/emoji.go`; `TestACompanysOwnEmoji`, `emoji.spec`. Everyone adds one, or Admins alone |
| An event's clash said before it is saved | S H | Done | `base/web/form/form.ts`. The person's own events at the same time, under its end; a moved start keeps its length |
| Calendar by day, week and month | S H | Done | `TestTheCalendar`, `calendar.spec` |
| Invite people to an event | S H | Partly | attendees kept and shown; no invitation goes out |
| Timeline of everything on a record | S Z H | Done | `base/engine/timeline.go`; `TestATimelineShowsEachKindInOrder` |
| An account's activity history rolls up its contacts' and opportunities' | S H | Done | `base/engine/timeline.go` `TimelineOf`, `base/web/talk/timeline.ts`; `TestAnAccountsOwnTimeline`. Mail, calls, notes, meetings, tasks and events, each line naming the person or deal it came through; `This account only` shows its own alone |
| Complete a task with Undo, where it stands | S H | Done | `home.ts`, `tasks.ts`. On Home and Tasks the row stays, drawn done, until the page is left |
| Comments and @mentions | S H | Done | `record.spec`, `bell.spec`. In place of a social feed (decided) |
| Notifications | S Z H | Done | `base/engine/notify.go`; `TestTheBell`, `bell.spec`. Live, grouped; in the app only. Mail from a lead or a contact rings once a thread (`engine/awaited.go`). A note deleted takes its mentions with it (`TestADeletedNoteTakesBackItsMentions`) |
| Email kept on the record | S H | Done | `base/engine/gmail.go`, `engine/google.go`, `engine/sync.go`, `engine/calsync.go`; `connections_test.go`, `docs/integrations/GOOGLE.md`. Google is proven on a real account (December 10 and 11, 2026); Microsoft 365 is built (`base/engine/outlook.go`, `engine/microsoft.go`, `providers_test.go`) and has not run in a real tenant. Capture keeps what is sales and nothing else; of a personal address's mail with strangers, only what is to the person's business if they say so (`KeepStrangers`, `TestOneGmailAndADomainOfOnesOwn`), and a contact form's mail is its visitor's |
| Activity capture: mail, events and Zoom meetings logged by themselves (Einstein Activity Capture, email logging) | S H | Done | `engine/capture.go`, `engine/sync.go`, `engine/calsync.go`, `engine/zoom.go`; `TestCaptureKeepsWhatIsSalesAndNothingElse`, `TestZoomCaptureMatchesWhoCame`, `TestNothingInternalIsWritten`. One decision for each message and meeting: with a lead, a contact or someone at an account's domain it lands on them, their account and, from and to, its open deals; internal, automatic and list mail, role addresses Setup marks as not sales, and events of over 25 are never written, not even an address. Events marked private at the calendar, and their Zoom meetings, are never captured. Searching "Einstein Activity Capture" or "email logging" finds Setup's page |
| Excluded addresses and domains (never log list) | S H | Done | `engine/capture.go` `SetRules`, `SetMyRules`, `setup-capture.ts`, `connections.ts`; `TestCaptureKeepsWhatIsSalesAndNothingElse`, `capture.spec`. The company's, in Setup's Activity capture, with its own domains and role addresses; each person's own, with their other addresses, in My mailbox; an account switched off for capture (Capture Activity), a Vendor off unless switched on. Not retroactive: "Remove what the rules now leave out" deletes for good, in the audit trail, all but what was filed by hand |
| A stranger's mail not lost: held to file, or suggested as a lead | H | Done | `engine/capture.go` `Unfiled`, `DecideUnfiled`, `unfiled.ts`; `TestCaptureKeepsWhatIsSalesAndNothingElse`, `capture.spec`. Mail from someone not in the CRM who wrote first waits 14 days on its person's From outside list, theirs alone; mail and meetings with strangers they wrote to or met stay there until filed. File to a record, Add as a lead, or Not sales; the company's agent reviews it on the person's asking (`review_list`, `review_decide`), each decision in the audit trail |
| Remove captured mail that isn't sales | S H | Done | `engine/capture.go` `NotSales`, `crm/thread.ts`; `TestCaptureKeepsWhatIsSalesAndNothingElse`, `capture.spec`. From a timeline's thread or meeting, or the From outside list: deleted for good, never brought back by a sync, and a never rule for its address or domain one press more |
| Zoom guests matched without an email | H | Done | `engine/zoom.go`; `TestZoomCaptureMatchesWhoCame`, `capture.spec`. A synced invite with a Zoom link joins its meeting and names guests by name; a dial-in is the contact with that number; a whole name alone is a guess at the account's contact, confirmed by a press; a meeting of names alone with no invite is its host's question, its transcript read only on their yes |
| Email templates | S H | Partly | `templates.ts`, `mail.go`; `TestASequenceStopsOnAReply`, `mailpages.spec`. Made, shared by folder, their merge fields chips under labelled Subject and Merges from, previewed as a real record's mail. Plain words: a link pasted in is a link, files are attached when the mail is written; no bold |
| A prospecting agent (an AI SDR) | S H | Done | by the rep's own AI agent, with no model of the CRM's: the skill `crm-prospecting` and its tools (`prospecting.go`, `engine/prospecting.go`). An Admin's playbook (what the company sells, to whom, the problems it solves, proof, tone, what is never said; or the agent's draft from the company's site and won deals, which waits for an Admin) is what every rep's agent writes from (`TestThePlaybook`, `prospecting.spec`). The agent takes the rep's queue, researches each company from public pages and the person only by their work role, and leaves a short email that names why now: alone, as the answer in their thread, or as a sequence's first step held until the rep sends it; one note on the person with what it found and the pages (`TestADraftWaitsForItsRep`, `TestAHeldEnrolmentStartsOnlyWhenSent`). Nothing is sent by the agent: each rep's Prospecting page shows who it is working, live, with the research, the draft to change, Send, Discard and Send all (`prospecting.spec`); another rep's page only where the role reads their leads (`TestProspectingIsTheRepsOwn`). Runs when asked, or on the agent's own schedule where it can make one. Not here: sending without review, finding new contacts outside the CRM, a daily email of drafts waiting |
| Buying signals for outreach | S H | Done | the queue's cues, from what the CRM already knows: a customer's mail waiting on an answer, a form sent, a meeting booked, a quote opened, a reply, a deal of theirs stalled, someone new at an account with an open deal, never written to, gone quiet; each named only where the rep may read what it is about, in that order, by score within one; never someone opted out, Do Not Call, bounced, in a sequence or worked in the last 30 days (`TestTheProspectingQueue`, `TestNoWayToAPrivateDeal`). Not here: website visits and outside intent data |
| Sequences of follow-up mail | H | Done | `sequences.ts`, `engine/sequence.go`; `TestASequenceStopsOnAReply`, `mailpages.spec`. Mail and tasks after waits of days, in the sender's own time; stops on a reply, a bounce, a booking or an unsubscribe, each always on and counted; 250 at a time, the day's number said as days; people brought from a list or a record see which sequences they are in already. A step can be a call to make (a task of type Call, `TestASequencesCountOfWhatWentNeverGoesDown`); each step counts mail once it went, never what waits, so a stop never lowers it, and says what a practice mailbox sent to nobody; each person's row says their step in words over a key to its dots; a lead's or contact's record lists the sequences they are in, at which step, with Stop |
| Meeting booking page | H | Done | `book.go`, `booking.ts`, `engine/booking.go`; `TestAStrangerBooksAMeeting`, `TestABookingPageNeverPromisesACallNothingWillMake`, `TestABookingPageSaysWhatAndWhere`, `booking.spec`. Hours painted to the half hour, lengths to 2 hours, what to expect and where; times in the visitor's zone, which they can change; a Meet, Teams or Zoom link only when the host's calendar or the company's Zoom makes one, said where it is chosen. A drag paints the block it covers; a day's hours, or every weekday's, can be typed. The booker's page after booking (also in the frame beside the settings) names the time with Move and Cancel; the host moves or cancels it from the event, and the booker is mailed (`TestABookedMeetingMovesOrCancelsFromEitherSide`) |
| The host told of a booking, a move and a cancel | H | Done | `engine/booking.go`, `base/web/shell/bell.ts`, `base/web/talk/timeline.ts`; `TestTheHostIsToldOfABookingMovedOrCancelled`, `TestAPracticeHostPromisesNoConfirmation`. A line in the host's bell for each, never for their own; a move or a cancel in the changes and meetings of whom it was with; the sequence it stopped says the meeting's time or that it was cancelled since; the booker's page says a confirmation is on its way only when the host's mail sends, and after a move says from when to when; the host opens the booker's page from the event |
| Calendar both ways with Google or Microsoft | S H | Done | `engine/google.go`, `engine/sync.go`, `engine/calsync.go`; `connections_test.go`, `docs/integrations/GOOGLE.md`. Google is proven on a real account (December 10 and 11, 2026); Microsoft 365 is built (`engine/microsoft.go`, `providers_test.go`) and has not run in a real tenant |
| Email open tracking | H | On purpose | no tracking pixels, and no click tracking: mail reads as the person's own. Searching "email tracking" or "open tracking" says so (`TestOtherSystemsWordsLandHere`) |
| Snippets | H | Partly | a template is put in where the caret is; a one-line template serves; searching "snippets" says so |
| Calling from the browser, recording | H | Partly | a phone number opens in the app the person calls with (Google Voice, Microsoft Teams, Dialpad or the computer's own; a phone dials itself), asked once on each device, and the call's log opens for whoever was called (`base/web/shell/dial.ts`, `calls.spec.ts`). Missing: a call placed inside the CRM, its recording and its transcript |
| Playbooks and call scripts | H | Missing | |
| Task queues for a team | H | Done | `engine/tasks.go`, `tasks.ts`; `TestTakeAndWhoMaySetSkills`. The Tasks page's My team's lists the tasks the person's teams hold with nobody on them yet beside their teammates', each with the team's square and Take, which makes it theirs with Undo, or says who took it a moment sooner. Which teams may hold tasks is a switch beside Leads and Cases under Access's teams that can own |

## Cases and the queue

| Line | From | Mark | Where, and how it differs |
|---|---|---|---|
| Cases with statuses new, open, pending, on hold, solved, closed | S Z H | Done | `engine/service.go`; `TestACaseIsNewUntilAnsweredOrOwned`. New only while nobody has it and nobody has answered; what a move brings across keeps its own status |
| Several case pipelines | H | Partly | the engine allows it; no test makes one, and a second pipeline's clocks are not drawn |
| Email to case | S Z H | Done | `engine/mail.go` (`TestTheSupportDesk`), over Google or Microsoft as above. An address that was a person's own becomes a support mailbox once it is disconnected, its old mail still theirs alone and its sequences stopped (`TestAPersonsAddressBecomesASupportMailbox`, `TestSequencesStopWhenTheirAddressIsTheDesks`) |
| Replies threaded into the right case | S Z H | Done | `engine/mail.go` `threadOf`; `TestTheSupportDesk`, `TestMailThatIsNotWhatItSeems`. A reply a person writes in Gmail itself is on its case too, and meets its clocks (`TestAReplyWrittenInGmailIsTheDesks`); one written in Outlook isn't, since the copy in Sent Items doesn't say what it answers |
| Web form makes a case | S Z H | Done | `forms.go`; `TestTheHelpCenter`, `help.spec`, `TestRoutingThroughTheAPI`. No file on the form; a form can name a team that holds cases, whose people get its cases in turn by routing (skills, away and most open cases at once), the case staying with the team and waiting there when nobody can take it; the case is filed under its contact's account |
| Customer sees their request online | S Z H | Partly | `engine/public.go`; `TestAStrangerGetsOnlyTheirOwnRequest`. One signed link a request; no sign-in and no list of all their requests |
| Acknowledgement to the customer | S Z | Done | ready-made flow "Reply to a new case"; `TestTheReadyMadeFlows`. Kept on the request page until a mailbox sends it |
| Live chat and messaging | Z H | Planned | chat is a later set |
| Phone | Z H | Planned | phone is a later set; log the call and make the case |
| Social channels | Z | Missing | |
| Queue views with counts | S Z H | Done | `engine/service.go` `CaseViews`; `desk.spec`. Mine, Unassigned, My skills (for someone who holds skills), All open, At risk, Recently solved, each in bands by its cases' clocks; the switch at the queue's head narrows every view, its counts and Next case to one team's cases, the person's own teams first with each one's open cases, and remembers it for them |
| What was last said, on each row of the queue | Z H | Done | `engine/service.go` `said`; `TestTheQueueSaysTheLastWords`, `desk.spec`. The last public words and whose they are, never a note's; agents get them too (`list_cases`) |
| Own saved queue views | Z H | Partly | `desk.ts`, `/o/case/views`. List views from the queue: any filters, columns and sort over cases, Save and Save as new as on every list; each saved view stands as a tab on the queue. Such a view is a list's table, with the columns it was saved with: no bands by clock, rings or last words, which the queue's own views keep, each narrowed to a team by the switch |
| Next case | S Z | Done | `NextCase`; `desk.spec`. Send says which case it goes on to (`Send and go to #531`), and the next case leads back to what was sent; `Send and stay` beside it, and a note stays on its case with `Add note and go to #531` the other press |
| Round-robin assignment | S Z H | Done | a flow's Assign In turn, a form's team, or a support address that gives its cases out; ready-made "Case assignment" (`engine/routing.go`, `base/engine/flowrun.go`); `TestTheTurnRespectsSkillsAwayAndLimits`, `TestALeadFollowedUpAfterThreeDays`, `TestAMailboxGivesItsCasesOut`. A case goes to the next of the team after whoever had the last, of those who are here, may work cases they own, hold every skill it needs and are under their most open cases at once, and stays with the team |
| Skills-based routing | S Z H | Done | Setup's Skills (`setup-skills.ts`, `engine/routing.go`); `TestTheTurnRespectsSkillsAwayAndLimits`, `TestFewestOpenAndOptionalSkills`. Kinds of skill each with values, made, renamed and retired; a person's skills on their page in People, or ticked from a skill; routing rules (a condition built as a flow's If, each skill required or wanted for some minutes) read as a case is made and as a field they read changes; skills by hand on the case and by a flow's step. A case's skills stand on it and, briefly, on its queue row; My skills on the queue lists the cases nobody has whose skills the person holds |
| Routing by capacity, omnichannel | S Z | Done | `engine/routing.go`; `TestFewestOpenAndOptionalSkills`, `TestTheTurnRespectsSkillsAwayAndLimits`, `TestAMailboxGivesItsCasesOut`. A person's most open cases at once (People; blank is no limit), past which routing passes them; the Assign step gives In turn or to whoever has Fewest open, and so does a support address with Give out automatically switched on in Setup's Support mail (off, its team holds its cases until someone takes one). A case nobody can take waits in its team's queue saying what for (`Waits for Spanish`, `Everyone is full`), the tick gives it out once someone can and drops its optional skills when their minutes are up, and its history says each. Work is given outright, not offered to accept or decline, and presence is Away alone; it routes cases, the one channel there is |
| Teams as queues | S Z H | Done | `engine/routing.go` `CaseTeams`, `desk.ts`. A team that holds cases is a queue: the queue's switch shows it, mailboxes and forms send to it, and a case nobody has offers Take on its row and on the case, with Undo, saying who was a moment sooner (`TestTakeAndWhoMaySetSkills`) |
| Escalation rules | S Z | Done | ready-made flow "Escalate a case left waiting"; `TestTheReadyMadeFlows`. A flow, by whole days |
| Public reply and internal note | S Z H | Done | `TestTheSupportDesk`, `desk.spec` |
| Files on a reply or a note | S Z H | Done | on a reply, up to 10, and in a note, where a picture is shown. One is drawn again in the browser first, for a screen and without where it was taken, unless the original is asked for; `emoji.spec`, `TestSmallPictures` |
| Copies (CC) and followers | Z H | Done | `crm/reply.ts`, `base/app/screens.go`. CC is per reply |
| Saved replies with placeholders, own or shared | S Z H | Done | `engine/macro.go`; `TestTheReplyBox`, `desk.spec`. Each says in words whom it is shared with; a page of their own (`saved-replies.ts`) lists, makes and changes them outside a case; one made from a reply goes into that reply, and the menu opens by the reply box every time |
| Saved replies that also set the status, fields, tags, a person and a team | Z H | Done | applied in the reply's own save; `TestADeskAnAgentFromAnotherFinds` |
| A saved reply on many cases at once | Z | Done | the queue's bulk bar, Saved reply: each case's own words filled in, after saying what it will set |
| Article put into a reply | S Z H | Done | `engine/knowledge.go`; `TestTheHelpCenter`, `desk.spec` |
| Side conversations | Z | Missing | |
| Possible duplicates on the case | Z | Done | `case.ts`: the customer's other open cases with a word of the subject in common, on the case, the merge one press away. No closeness of meaning beyond a shared word |
| Merge cases | S Z H | Done | `MergeCase`; `TestAMergedCustomerNeverWritesOnAnothersPage`, `desk.spec`. The one that stays keeps the higher priority, and says so; two customers' cases are merged only after the dialog says so (`TestADeskAnAgentFromAnotherFinds`). Cannot be undone |
| Escalate a case to engineering, and see how its issue goes | S Z H | Done | where an app that tracks issues is linked: Escalate on a case makes the issue as the agent, asking what its project asks, or links one with the customer’s words; the case says when the fix is planned, done, out or not coming, its owner and who escalated it are told, the queue has a view of those whose fix is out, and a note may go for engineering, or come back for support (`engine/escalate.go`, `base/engine/bond.go`); `TestWhatACaseTellsOfItsIssues`, `TestWhoSeesWhatIsLinked`. What a reader may not open there shows only as Hidden. With no such app there is no button |
| Split a case | Z | Done | `crm/split.ts`, `engine/split.go`; `TestASecondProblemIsSplitIntoACaseOfItsOwn`, `TestASplitIsUndone`, `split.spec`. A customer's message's "…" (any but the case's only one) offers Split into a new case: its subject from the message, the customer's later messages to tick, the case's team with nobody on it unless picked, and its priority. The messages move with their files, for the same customer and account; the case's first message is copied, never taken. The case keeps `Moved to #532` where each stood, the new one begins `Split from #529`, both in their history; it points back by Split From, a lookup apart from Parent Case. Its clocks count from the first message it took, and the case left waits only on what is left; later mail threads to the part it answers; each customer page shows its own; nobody is mailed, and the ready-made reply to a new case leaves a split out. Undo in the toast while nobody has written on it; agents have `split_case` and `undo_split`; "split", "split ticket" and "split case" in search lead to it |
| Who else has the case open, and is writing | S Z H | Done | `base/app/presence.go`, `base/app/live.go`; `desk.spec` |
| Held mail: loops, floods, blocked senders | Z | Done | `engine/mail.go`; `TestABackdatedFloodIsHeld`, `TestAStormOfSendersIsHeld`, `TestTheDesksOwnMailIsNotHeld`, `TestARealLoopIsStillHeld`. No scoring of content for spam |
| Tags on cases | Z H | Done | `TestTags` |
| Priority | S Z H | Done | changed from the case's head, where it is shown, a Normal case's too, or its menu; each level says what it would do to the promises before it is picked (`ClocksAt`, `TestCaseClocks`), and one that promises what the level before it does says `Same as Normal` |
| A case found by its number | S Z H | Done | `529` or `#529` in search or a list's search; a case found is called by its subject (`TestADeskAnAgentFromAnotherFinds`); one handed to another team too, where everyone in support reads every case (`TestASecondDayAtTheDesk`) |
| Hand a case over, and on to the next | S Z H | Done | `case.ts` `handOver`: held for the toast's moment, which says who has it now, with Undo, while the conversation shows the hand-over and its note at once and Mine counts it gone; from a view the agent goes on to its next case as Send does, the next one's bar leading back while the case is still theirs to read |
| Cases outside one's teams, readable | Z | Done | Access's case default Read: everyone in support reads every case and changes their teams'; the demo has it, and a hand-over says whether the agent will still see the case (`TestASecondDayAtTheDesk`) |
| How a case came in (Case Origin, a ticket's channel) | S Z | Done | `base/web/form/form.ts`: the new case form asks Origin among its first fields, Phone chosen for a case made by hand, which the case then says beside what the customer said (`by phone`); mail and the web form set their own |
| Team and person on a new case | S Z H | Done | the new case form: the person who makes it, with their team shown and kept unless another or none is picked (`TestACaseMadeByHandIsWithItsMakersTeam`); a team picked gives it to the team with nobody on it yet; a case takes its contact's account (`TestASecondDayAtTheDesk`) |
| Keyboard shortcuts | Z | Done | listed behind Shortcuts on the queue and a case; a key used the first time says what it did; "keyboard shortcuts" in search leads to them |
| Follow-up case from a solved one | Z | Done | Follow-up case on a solved or closed case: the same customer, with the case as its parent |
| Custom case fields | S Z H | Done | `TestACustomFieldIsAddedRenamedAndRemoved` |
| A form per kind of case | S Z | On purpose | a pipeline with its own fields in place of record types, and several web forms |
| Fields shown only when another has a value | Z H | Partly | dependent picklists (`TestDependentPicklists`); no show or hide rules |
| Problem and incidents linked | Z | Partly | a parent case; solving the problem does nothing to its incidents |
| Customer's account and other cases beside the case | S Z H | Partly | `case.ts`. Each other case dated with its word, the same date its rating gives (`Solved Nov 3`); counted as their page counts them, a case merged into this one among them and said so. No support plan, since an account keeps none |
| A customer added to a case where it is missing | S Z H | Done | `case.ts`: `Add a contact` in the customer's card is a lookup in place, a contact picked bringing their account, and last `New contact` from what was typed and the address the case came from; Edit still changes every field |
| Satisfaction rating with a comment | S Z H | Partly | `engine/public.go` `Rate`; `TestTheSupportDesk`. Asked on the customer's page when a case is solved; "CSAT" and "satisfaction" in search lead to it (`TestOtherSystemsWordsLandHere`). Good or bad and a remark; a case's customer's ratings open to each rated case and what they wrote; no reason picked, no five-point scale |
| NPS and effort surveys | H | Missing | |
| Customer's reply reopens it | S Z H | Done | `TestTheSupportDesk`. A closed case's reply makes a linked follow-up |
| A solved case opened again owes its solution again | Z | Done | `engine/service.go` `clockCase`: the solve clock runs on from the counted time it had, by a reopening or by the customer writing (`TestCaseClocks`) |
| Time tracking on a case | Z | Missing | search for it says so (`TestOtherSystemsWordsLandHere`) |
| Solved cases close after some days | Z H | Partly | `engine/service.go` `upkeep`, 4 days; nothing sets the number, no test |
| Read-only colleagues on cases (light agents) | Z | Partly | the viewer role reads cases; it cannot add a note |
| Entitlements and support plans | S | Missing | |
| Several brands | Z | Missing | one company, one help center |
| Bulk update in the queue | S Z H | Done | `desk.spec`; a change to many is undone from its toast |
| A case's history | S Z H | Done | `TestHistory` |

## Response times

| Line | From | Mark | Where, and how it differs |
|---|---|---|---|
| Promises for first reply, next reply, solving | S Z H | Done | `engine/service.go`; `TestCaseClocks` |
| A promise per priority or other condition | S Z H | Done | `engine/slasetup.go`; any formula, account fields too |
| Business hours | S Z H | Done | `base/engine/calendar.go`; `TestBusinessTime` |
| Several schedules (by team or region) | S Z H | Done | `base/engine/hours.go`, `engine/hours.go`, Setup's Business hours (`setup-hours.ts`), found too by Schedules, Holidays and Time zone. Each with its name, time zone, week and holidays; one the default, which can't be removed while it is. A team's cases take its hours, else the default's, as each is made or handed on, unless someone chose the case's `Business Hours` (a field on the case, set by a person, a flow or `set_case_hours`). A response time counts every hour, each case's own hours, or hours it names. A change to a set works out again only the clocks that count in it; removing one says how many open cases go to the default first (`TestTwoSchedulesInTwoZones`, `TestACaseTakesItsTeamsHours`, `TestAScheduleChangesOnlyItsCases`, `TestBusinessHoursAreSetAndChosen`). A flow sets a case's hours as a trigger would |
| Holidays | S Z H | Done | `TestCaseClocks`, `TestAScheduleChangesOnlyItsCases`. Typed once and kept by as many sets of hours as are pressed beside it; the clocks that count in those are worked again when one is added or changed |
| Clocks on the queue and the case | S Z H | Done | `engine/service.go` `CaseQueue`; `TestCaseClocks`, `desk.spec`. The queue's stopwatch and the case's fill alike, by the time the promise counts; what is left and what is late are both the promise's own hours, with when it runs out by the wall its title and in its panel; the queue says which promise each time is (`Reply in 3h`, `Solve late by 20m`; `TestASecondDayAtTheDesk`). Amber within four hours of running out, so At risk counts exactly what is drawn red or amber, and a promise the bell says was missed is late on the queue |
| Warning before a breach, and acting on one | S Z H | Done | a bell notice once, dated when it came true however late the tick ran (`TestABreachIsToldOnce`); a flow starts on a promise's warning or its breach, once for the case and the promise, and the ready-made "Escalate a breached case" makes it Urgent, tells its owner and gives the owner's manager a task (`TestABreachStartsAFlowOnce`) |
| Clock pauses while waiting on the customer | Z H | Done | `TestCaseClocks`. Running or paused, a promise says what it has left in the hours it counts, so the figure never jumps (`Solve: 4h 38m of open hours left`, then `… · paused`), on the case, the queue and Home alike; its panel says when it runs out by the wall, and the queue's band and key name the statuses that pause it, as the reply box names them (`Pending and On hold`) |
| Which response time a case runs under, on the case | S Z | Done | the head's countdown opens it: its name, the business hours it counts by name with their time zone and the time there (picked there where they are the case's own), each promise's length and from when it counts, and the marks (`Clocks` `rule`, `hours`; `TestCaseClocks`). A priority that makes a case late at once says why in a toast |
| Report of promises kept | S Z H | Partly | breach counts and average times; no share met per promise |

## Knowledge and the help center

| Line | From | Mark | Where, and how it differs |
|---|---|---|---|
| Articles in rich text | S Z H | Partly | everything a note has but pictures and files |
| Versions with what changed | S Z | Partly | versions and word diffs (`knowledge.spec`); no restore of an old one |
| Draft, publish, unpublish | S Z H | Done | `TestTheHelpCenter` |
| Review before publishing | S Z | Missing | |
| Categories and sections | S Z H | Partly | one level of category |
| Public help center | S Z H | Done | `help.go`; `TestTheHelpCenter`, `help.spec` |
| Help center search | S Z H | Done | every word, titles first; no stemming or typo tolerance |
| "Was this helpful" | Z H | Done | counts only |
| Internal-only articles | S Z H | Done | `TestTheHelpCenter` |
| Several languages | S Z H | Missing | |
| Theme, logo, own domain | Z H | Partly | the company's name and initial; no logo, colours or domain |
| Articles suggested while a customer writes in | S Z H | Done | `help.go` `helpSuggest`; `help.spec` |
| Community forums | Z | Missing | |
| Found by search engines | Z H | Partly | pages drawn by the server; no sitemap or descriptions |
| AI answers for customers | S Z H | Missing | |
| Which article answered which case | S Z | Partly | only as text in the reply |
| Articles to check again by a date | Z | Missing | |
| Help center figures: views, failed searches | Z H | Partly | helpful counts only |

## Automation and approvals

| Line | From | Mark | Where, and how it differs |
|---|---|---|---|
| Flow when a record is made or changed, with conditions | S Z H | Done | `base/engine/flow.go`, `base/engine/flowrun.go`; `TestEachTrigger`, `setup-b-flows.spec`. Runs in the save's own transaction |
| Flow when a field becomes a value | S Z H | Done | `TestEachTrigger` |
| Start a flow only when a field changes to a value, picked in one press | S | Done | "changes a field to a value" among the starts in sight; a condition that only asks a value on a flow started by every change offers it |
| Flow some days before or after a date | S Z H | Done | `base/engine/flowclock.go`; `TestEachTrigger`. Whole days |
| Flow at a time of day | S H | Done | `TestEachTrigger` |
| Flow when a form is sent | S H | Done | `TestEachTrigger` |
| Flow when mail arrives on a case | Z H | Done | a flow that starts on an activity, mail in, on cases (`TestMailWrittenToSetOffAFlow`) |
| Flow when an activity is logged: mail in or out, a Slack message in or out, a call, a meeting, a note | S H | Done | `base/engine/flowstart.go`; `TestAnActivityStartsAFlow`, `setup-b-flows.spec`, `slack.spec` (Slack in and Slack out among its kinds). Started in the transaction that writes it, once its links are made; mail kept to one person, and anything written more than a day after it happened (a mailbox's past), starts nothing. Calendar events are records, which start flows as any record does |
| Keyword alerts, trigger on reply: start when an activity says given words | S H | Done | whole words or phrases, in any case, in its subject or its own new words, never the thread it quotes (`TestAnActivityStartsAFlow`, `TestMailWrittenToSetOffAFlow`) |
| Start when an account has at least N such activities in D days | H | Done | counted on the record's account, or the record itself with none (`TestAnActivityStartsAFlow`) |
| Re-enrollment: a flow runs each time, once per record, or at most once a day or week | S H | Done | a flow's When (`TestAFlowRunsOncePerRecord`); calendar days and ISO weeks in the company's zone; kept across versions, and a run kept once is never trimmed |
| Unenrollment and goals: a run stops once its record meets a condition | S H | Done | a flow's Stop when (`TestAWaitingRunStopsWhenMet`): as the record is saved, as an activity is logged on it, and before each step; an approval it waits on is withdrawn. What it did stays done |
| Manual enrollment: run a flow on a record or a list's selection | S H | Done | Run a flow, in a record's and a case's menu and on a list's bulk bar, 250 at most; `run_flow` (`TestAFlowRunByHand`, `setup-b-flows.spec`). For Admins and the roles the flow names, on records they may change; its If and how often it runs still kept. A flow may start only by hand |
| Each run says why it started and why it ended | S H | Done | a run's lines on the flow's Runs: the change, the activity and its words, the promise, by whose hand; done, failed with its step, or stopped by what held |
| Set fields, with formulas | S Z H | Done | `TestEachStep` |
| Make a record | S H | Done | `TestEachStep`, `TestExactlyOnceAcrossACrash` |
| Create a task for the record's owner, their manager, a person or a team in turn, tied to the record, due some days on | S H | Done | a flow's "Create a task" step; `TestATaskStep`. The manager is a Manager who shares a team with the owner |
| Send an email from a template | S Z H | Partly | on a case it becomes a reply; elsewhere it waits in the outbox until a mailbox sends it; templates are made on their own page; whoever opted out is not sent it (`engine/mail.go`) |
| Tell people | S Z H | Done | `TestEachStep`, `bell.spec`, `TestSlackConnectsAndAnswers`: the bell, the owner's manager, Slack (a channel, or a person by email) and Teams channels, each chosen in the Tell step's form |
| Alert in Slack at most once per record in a time | H | Done | a Tell step's Once per record (an hour, a day, a week), its sentence ending `at most once a day`; what it holds back is a line of the alert log (`TestSlackAlertsAreHeldAndLogged`, `slack.spec`) |
| Ready-made Slack alerts | S H | Done | deal won, deal gone quiet, a case near its promise, a new lead from a form, a shared channel's first word; each card's channel is the picker in its sentence, and it says when Slack isn't connected (`base/web/flows/flows.ts`, `slack.spec`) |
| A log of what was posted to Slack | S H | Done | Setup's Alert log (`/setup/alerts`, from Slack's card and search): each line sent, failed with Slack's reason, or held back, its record, flow or person, where it went, Open in Slack; Failed and Held back as chips (`TestSlackAlertsAreHeldAndLogged`, `slack.spec`) |
| Assign to a person, team, or in turn | S Z H | Done | `TestTryRunsAndTrim` |
| Wait | S H | Done | `TestALeadFollowedUpAfterThreeDays` |
| Wait in business hours | S H | Done | hours open, or open days to the same time of day, in the case's business hours or the company's (`TestAWaitCountsOpenHours`) |
| Wait until a condition holds, at most so long | S H | Done | the run stays on its step, looked at as the record is saved and each hour, and goes on either way (`TestAWaitEndsWhenItsConditionHolds`) |
| Enrol in a sequence from a flow | H | Done | a flow's Enrol step, on leads and contacts, from the owner's mailbox (`setup-b-flows.spec`) |
| Call an outside address (webhook out) | S Z H | Done | `base/engine/outside.go`, `base/engine/deliver.go`; `TestCallingOut`, `TestCallsOutAreTriedAgain`, `TestAnAddressFailingForADayIsPaused`, `TestAHeaderGoesToItsAddressAlone`. Signed, with headers of your own if the other end asks for them, sealed and never shown again; tried again by itself for a day on a timeout, a refused connection, a 5xx or a 429 (growing waits, `Retry-After` honoured), under one `X-CRM-Delivery`, while the run goes on and its line says where the call stands; never on another 4xx. Each address's calls in a log with Resend (Setup, API and webhooks); an address failing for a day is paused, and its Admins told on the bell with Start again |
| Every change of an object sent to an address (webhook subscriptions) | S H | Done | Send changes on an address, or `send_changes`: a flow an object on any change (made, changed, deleted or restored), each call saying which and each field before and after (`TestEveryChangeIsSentOut`) |
| Flow when a record is deleted or restored | S H | Done | the `deleted`, `restored` and `any_change` triggers; a deleted record is read from the bin (`TestEveryChangeIsSentOut`) |
| Addresses that take data in (webhook in) | S Z H | Done | `base/engine/inbound.go`, Setup's API and webhooks, In; `TestAnAddressTakesDataIn`, `TestAnAddressTakesPostsFromOutside`. Make, change by a key (an email, a unique field, the CRM's id, or the sender's own id) or both; the mapping made from a pasted sample and tried before saving; written through the role's access, rules, duplicate rules and flows, as `Inbound: <name>` in history; a log of each record with refusals in plain words; an optional HMAC-SHA256 signature checked (`TestAnAddressChecksItsSendersSignature`); 256 KB, 100 records and 120 posts a minute |
| Approval, one step | S Z H | Done | `base/engine/approval.go`; `TestApprovals`. Only through a flow's Ask; no Submit button |
| Every approval rule in one list | S | Done | Flows' Approvals: each flow with an Ask step; "Approval Processes" in search leads there |
| Approval, several steps | S H | Partly | Asks one after another; untested; cannot be recalled |
| Record locked while it waits | S | Done | `TestApprovals`: edit, delete, bulk, merge and other flows refused |
| Approver by role or by the asker's manager | S | Partly | a person, the owner, the owner's manager (a Manager who shares a team with them; with none, the run says so) or a team; not by role (`TestAnAskGoesToTheOwnersManager`) |
| Validation rules by formula | S H | Done | `TestRulesAndDefaults`. Tried on a real record before saving |
| Conditions written with AND, OR and NOT as words, as in Salesforce's condition logic | S | Done | `base/formula/`; `TestSpelledOperators`. A refusal says what may come where it stopped; the box offers the functions and joins a press each |
| Conditions built by pressing: a field, a test, a value, joined by and or or | S H | Done | a flow's If and a rule's condition (`base/web/flows/condition.ts`); the formula box stays a press away and either way saves the same formula |
| Where a rule's message shows, said before saving | S | Done | the fields it asks about offered as chips |
| Formula fields | S H | Done | `base/formula/`; `TestFormulaFields` |
| Roll-up fields | S H | Done | `TestRollUpsFollowWhatGoesWithARecord`. Over any lookup; no average |
| Versions of a flow | S | Done | `TestAFlowIsCheckedWhenSaved` |
| A run's steps, and retry | S Z H | Done | `base/engine/flowlog.go`; `setup-b-flows.spec`. Kept 90 days, beside every change to a flow |
| Try a flow on a record before switching it on | S H | Done | `TryFlow`; `TestTryRunsAndTrim` |
| If, else if and else inside a flow, one inside another | S H | Done | an If step with its ways, each a list of steps, and a condition on each step (`TestWhatAFlowDoes`, `flows.spec`) |
| Loops over related records | S | Done | For each, over related records, what a filter finds or what was just made, 1,000 at most, worked in slices; not one inside another (`TestAForEachIsWorkedInSlices`, `flows.spec`) |
| Time-based rules on cases (hours since pending) | Z | Partly | by whole days from a date; no "hours since status" |
| Code | S | On purpose | no code language; formulas, flows, calls out and agents instead |
| AI step in a flow | S H | Missing | an agent can write and save flows |
| Flows that start flows are stopped | S | Done | `TestFlowsStartingFlowsStop`, `TestAFlowThatWouldLoop`; one made in Setup starts no others until its Admin lets it |

## Reports and dashboards

| Line | From | Mark | Where, and how it differs |
|---|---|---|---|
| Report on any object, custom ones too | S Z H | Done | `base/engine/report.go`; `TestWhatAReportReaches`, `reports.spec`. No test on a custom object |
| Group by rows and a column | S Z H | Done | `TestAMatrixOfTwoByOne` |
| Sum, average, smallest, largest, count | S Z H | Done | also share filled and time between dates. An average worked from fewer records than its row counts says how many (`of 251`), in the table and the tooltip, so a total of averages can be worked out from its rows (`TestAnAverageSaysWhatItIsOf`, `reports.spec`); a dashboard's average says `on average` |
| Relative date filters | S Z H | Done | `base/engine/values.go`; `TestATimeIsFilteredByDays`. In lists and reports a date or a time filters by a named span (this or last week, month, quarter, year), in the last N days, more than N days ago, on or before and after a day, and never |
| Number filters in words | S Z H | Done | `base/web/list/filters.ts`. More than, less than, at least, at most, between and equals; any field of the object is a filter without being a column, the columns listed first and the rest A to Z, and Enter takes the first match; a report's filter chip opens to be changed, its cross removes it |
| A dashboard card says the day its figures are counted by | S | Done | `dashboards.ts`. The report's own day, else the first day it is filtered by (`close date this quarter`), else `made` |
| A related object in the report | S Z H | Done | one at a time |
| Joined and multi-object reports | S H | Partly | one related object |
| Charts | S Z H | Done | number, bars, stacked, line, ring, funnel, pairs, bands, heat map, calendar, road map, burndown, dots, table; `reports.spec`, `dashboards.spec`. Parts with no meaning of their own are blues a person tells apart: the lightest 3:1 on white, each 1.6:1 from the next for up to four |
| Open the records behind a figure | S Z H | Done | `reports.spec`, `dashboards.spec` |
| Folders and sharing | S Z H | Done | with everyone, a team or a person, to open or to change, an owner an Admin can hand on (`TestWhoOpensChangesAndStarsWhatIsShared`); a folder is a heading, with no rights of its own |
| Report sent on a schedule | S Z H | Partly | `TestReportsAreKeptRunExportedAndSent`, `reports.spec`. The bell now; the mail waits in the outbox until a mailbox is connected, which the schedule says beside itself |
| Export a report | S Z H | Partly | CSV, guarded against formula injection; no Excel |
| Dashboards | S Z H | Done | `TestDashboards`, `dashboards.spec` |
| Dashboard filters | S Z H | Partly | period and whose; no field filters |
| Show a dashboard as one person sees it to others | S | Missing | each viewer sees their own records only |
| Each viewer's own figures | S | Done | `dashboards.spec` |
| Time in stage | S H | Done | stages only; other fields' history cannot be reported |
| Snapshots and trends over time | S Z H | Partly | the open pipeline by week and what is left to close by day, from the stages' history (`app/drawn.go`); nothing else is kept as it was |
| Ready-made reports | S Z H | Done | 15 and 2 dashboards (`readymade.go`); `TestEachReadyMadeReportByHand` |
| Support figures: first reply, solve time, rating | Z H | Done | `TestSupportReportsReadTheDesk`. In working hours |
| Live dashboards | Z | Done | `dashboards.ts`; `dashboards.spec`. A change anywhere asks the tiles again a few seconds later, on a wall too |
| Calculated columns in a report | S Z H | Missing | a formula field instead |
| Funnel and conversion | S H | Partly | from today's stages, not their history |
| Report on activities | S H | Done | ready-made "Activities by person" |

## Setup and customizing

| Line | From | Mark | Where, and how it differs |
|---|---|---|---|
| Custom fields of the usual types | S Z H | Done | `base/engine/structure.go`; `TestFieldTypes`. Text, long and rich text, number, currency, percent, date, time, picklists, checkbox, email, phone, link, lookup |
| Formula, roll-up and auto-number fields | S H | Done | `TestACustomObject`, `TestARollUpOfRollUps` |
| Location fields | S | Missing | a Salesforce location field does not come across either |
| Custom objects with lists, records, reports, flows, import | S H | Done | `TestACustomObject`, `TestAMoveComesAcrossExactly`, `setup.spec` |
| A custom object's own fields on its form and in its lists, in the order made | S | Done | up to eight columns (`TestACustomObjectsFieldsAreInItsLists`) |
| Picklists and dependent picklists | S Z H | Done | `TestDependentPicklists` |
| A warning for a picklist value that repeats another but for capitals or spaces | S | Done | said beside it; it can still be kept |
| A field being made outlives a closed panel | S | Done | Escape asks first; a close keeps what was typed for Undo |
| Retire a picklist value, records keep it | S H | Done | no test of the keeping |
| Change a field's type | S | Partly | with a preview of what converts (`TestAFieldChangesType`); custom fields only, up to 50,000 records |
| Sections and field order | S Z H | Done | `TestSectionsAndTheCompany`. A field on no section waits in a dashed tray under the last, counted, and says `not on the page` in the fields list |
| A field's API name, shown and copied | S | Done | in its row of Object Manager's fields and on its panel, each a press to copy that says Copied there |
| Find a field among an object's fields | S | Done | a box over the fields, by a word of the label or of the API name, said while it filters and empty again on another object |
| Required from a stage, one setting in two places | S | Done | a stage's need that stops the move is the field's `* from Closed Lost`; one that only reminds says `reminder at Closed Lost` in both, and saving the field leaves a reminder as it was |
| Required fields, default values, help text | S Z H | Done | `TestRulesAndDefaults` |
| Unique fields | S H | Partly | custom fields only |
| Lookup fields | S H | Done | no filter on which records may be picked |
| Master-detail: a lookup that goes to the bin with its parent and back | S | Done | the field type Master-detail, a lookup with "Delete this too" (`on_delete` cascade) and required; or a lookup can stop the delete. Named Master-detail on its panel and in the fields list, its delete rule said (`TestAMasterDetailGoesWithItsParent`). No sharing that follows the parent |
| Map lead fields: where Convert copies each | S | Partly | a lead field's panel says the field Convert copies it to; the mapping is the CRM's and cannot be changed |
| Global value sets: one picklist shared by several objects | S | Missing | each picklist keeps its own values |
| Related list columns chosen per parent | S | Missing | a child's related list shows its name |
| Custom fiscal years (4-4-5) and the year's naming | S | Missing | the year starts in any month (Company); search says so for "custom fiscal year" |
| Restore a removed field or object | S | Done | 30 days; `setup.spec` |
| Currency, time zone, hours | S Z H | Done | one currency |
| Apps and tabs | S | Partly | two apps, fixed; a new object's tab is set when it is made, after Reports and Dashboards so no tab moves. More keeps one order in every app, another app's places saying which; opening one says the app changed, with Undo. A person opens in the app their role works in (Service for support, their `home_app` once set), then in the one they last used. |
| Page builder | S | On purpose | decided; Sections and Columns instead |
| A test copy (sandbox) | S Z H | Missing | |
| The interface in other languages | S Z H | Missing | English only |
| Logo and colours | S Z H | Missing | |
| Move settings from one copy to another | S | Partly | the bundle carries your own objects and fields, flows, rules, reports and dashboards, list views, templates, every set of business hours (which is the default, the holidays each keeps, each team's) and response times, saved replies and who may see what, and a load puts them back (`TestAnExportComesBackEven`). A pipeline's stages are matched by name, not made; nothing secret travels |
| Storage used | S | Done | `setup.spec` |

## Access and audit

| Line | From | Mark | Where, and how it differs |
|---|---|---|---|
| Users, sign-in, groups, roles | S Z H | On purpose | given by the host; the CRM holds none |
| A list of users, each with roles, groups and whether they have visited | S Z H | Done | Setup's People (`base/web/setup/people.ts`); `TestWhoHasVisited`. Read from the host, changed there |
| What one user may do, and which role gives it | S | Done | a person's page in People, with their own records and a colleague's each in words; more for one person is a second role, since roles combine (in place of permission sets): the page says where it is given, llocal's People page (its link) or, run with llocal-dev, its people file |
| Find a user by name from search | S | Done | an Admin's "Search or go to"; `TestWhatTheScreensAsk` |
| Salesforce's names find what does their job here | S | Done | "Search or go to": record types, page layouts, permission sets, profiles, master-detail, validation rules, workflow, Process Builder, approval processes, queues, login history, map lead fields, duplicate jobs and more, each with one line saying what does it here or that it is not here (`launcher.go` `elsewhere`, in the catalog; `TestTheAPI`) |
| Single sign-on, two-step, sign-in history, session length, IP limits | S Z H | On purpose | the host's; People says so in one line with the way to llocal, and what holds when the CRM runs alone |
| What each role may do with each object | S Z H | Done | `setup_access.go`; `TestEveryCaseOfAccess`. Roles combine, in place of profiles (decided); five roles. Each cell says its steps and whose records in words, and what the role may do with a colleague's records where that is less, as the engine answers it (`TestAccessSaysWhatARoleMayDoWithAColleaguesRecords`). What belongs to a record (quotes, products, contact roles, campaign members) has its row under it, saying whose way it follows |
| A field's rights never past its object's | S | Done | `TestAFieldsRightNeverWidensItsObjects`. A field's panel offers a role only what it may do with the object, says why the rest is not there, and a formula is See at most (`setup.spec`) |
| Fields hidden or read-only by role, everywhere | S H | Done | `base/engine/access.go`; `engine/leaks_test.go`, `roles.spec` |
| Records: own, team, everyone | S Z H | Done | `TestEveryCaseOfAccess`, `roles.spec` |
| See everyone's records, change and delete only one's own (read-only sharing) | S | Done | a cell's Whose: See everyone's, change only their own; or Everyone's, to change and delete too (`TestAccessSaysWhatARoleMayDoWithAColleaguesRecords`) |
| Sharing rules | S | On purpose | teams, managers' reach and "view all" instead; search says so for "sharing rules" (`TestOtherSystemsWordsLandHere`) |
| Share one record with one person | S H | Missing | |
| See the CRM as a role sees it | S | Done | `?as_role=`; `TestAccessThroughTheAPI`, `TestASellerReachesOnlyTheirOwnDeals`, `setup.spec`. Reading only, as one of the people who hold the role (named), with the acts the server allows on that record; one of their own or a colleague's, or in words that a colleague's can't be opened; a hidden field says the role sees nothing of it. No logging in as a user |
| Hand on a leaver's records | S H | Done | `TestAGonePersonsRecordsAreHandedOn` |
| Setup audit trail | S Z H | Partly | `TestTheAuditKeepsOnlyRealChanges`. Each line names who, and says values as people read them. Forms, saved replies, shared views, report sharing, imports and pulls, and exports are not recorded; no download of the trail |
| Field history | S Z H | Done | any field, no cap; `TestHistory`. Says which agent made a change |
| Undo a change from history | S | Partly | the screen offers it only for an agent's change |
| Recycle Bin | S | Done | 30 days; `TestTheBinRestoreAndPurge`. Restored one at a time: no ticks, Restore all, or Empty now |
| Erase a person | S Z H | Done | `engine/erase.go`, `setup-erase.ts`; `TestErasingAPerson`, `TestActivitiesThroughTheAPI`, `sales.spec`. Who, what goes (every kind counted, mail, calls and meetings apart, none too) and what stays, a confirmation typed as their name, and the result; from Setup or a person's "…" |
| Export everything | S Z H | Done | records, timelines, files and how Setup is arranged, with the audit trail and field history (`TestAnExportComesBackEven`); the CSV zip carries records only. Never a secret: keys and mailbox connections are connected again. The page says what each download carries (`import.spec`) |
| Secrets sealed | S Z H | Done | `TestNoKeyNoSecrets` |
| Limits on API calls | S Z H | Done | a machine's key: 600 requests and 120 changes a minute, then `429` with `Retry-After` (`TestTheAPIForMachines`); an address that takes data in: 120 posts a minute; a person's own requests are not limited |

## Import and moving in

| Line | From | Mark | Where, and how it differs |
|---|---|---|---|
| CSV import with mapping | S Z H | Done | `base/bundle/sheet.go`; `TestACSVIsASheet`, `import.spec` |
| Excel import | S H | Done | `TestAnXLSXIsSheets` |
| Update what exists instead of adding | S Z H | Partly | by email, exact name or the source's id; no chosen match field. A row that is one earlier in the same file again is counted and named as that, never as an update of what was here (`TestARowTwiceInAFileIsSaidSo`). A file's id column is said to be kept as each record's id there, not left out (`TestAnIdColumnIsSaidToBeKept`) |
| What was here is safe: fill only what is empty, or replace, chosen on the map | S | Done | `base/engine/load.go` `change`; `TestASheetLeavesWhatIsHereAsItWas`, `TestReplacingIsChosen`, `import.spec`. Asked on Map for each object with records here already (Data Loader's update has no such choice: it overwrites); the trial and the check list each record already here that would change, or changed, with what it had and what it has |
| Undo puts back what a move changed in records that were here | - | Done | `import_changed`; `TestASheetLeavesWhatIsHereAsItWas`, `TestReplacingIsChosen`. A field changed here again since is left, and the record counted; the map says so before the move |
| A column with a whole name split into first and last | S H | Done | `TestASheetLeavesWhatIsHereAsItWas`. Offered as "Full name, split into first and last"; the last word is the last name |
| A sheet's row matched by what identifies it, never its place | S | Done | `base/engine/load.go` `key`; `TestASheetsRowIsNotItsPlace`, `import.spec`. With no id column, a row is matched by email or name; another file of the same name is never taken for the first, and Undo of one never takes the other's records. The map says which |
| Two companies' Data Exports never take each other's records | S | Done | `base/engine/import.go` `exportOrg`; `TestTwoOrgsExportsAreTwoSources`, `TestAnExportWithNoOrgInItsNameIsItsOwn`, `import.spec`. Known by the org in the file's name, or its Organization.csv; one that says neither is a source of its own, and where an earlier move from Salesforce exists the Map step asks whether it is from the same Salesforce (default: another) |
| Columns matched by the words people type | S Z H | Done | `base/engine/importmap.go` `fieldWords`; `TestASheetLeavesWhatIsHereAsItWas`. Case, hyphens and spaces aside, and common words for one thing (E-mail, Cell, Job title, Company); a sheet named "trade show contacts" is of contacts. An object given another target is matched afresh on the page |
| A field this CRM requires, asked for on the map | S | Done | `base/engine/importmap.go` `needs`; `TestAStagesNeedIsAskedOnTheMap`, `import.spec`. Every record's required field, or one a stage asks for (Closed reason at Closed Lost): a value for each that lacks one, or the column to take it from |
| A refused row put right where it is refused | S | Done | `RetryImportRow`; `TestARefusedRowIsTriedAgain`, `import.spec`. It opens to the fields its refusal names, and is tried again by itself, in the trial or after the move (Undo takes it too); the CSV is still there |
| Tasks keep their status, owner and due day; records their created date | S | Done | `TestTasksAndDatesComeAcross`. A Salesforce task is a task here, done or open; a created-date column is said on the map to be kept as when each record was made |
| Which records a person there owned, before handing them on | S | Done | `ImportOwned`; `TestAPersonsRecordsAreListed`, `import.spec`. One press on their count under People |
| What came across, record by record | S | Done | `ImportRows`; `TestWhatCameIsListed`, `import.spec`. Each counted row of the check opens its records, each a link, with how it landed |
| Trial run that keeps nothing | - | Done | `TestAMoveComesAcrossExactly`. A trial is of the mapping it ran with: a mapping changed since puts the move back to be tried (`TestATrialIsOfItsMapping`) |
| Undo an import | H | Done | 14 days; spares what was changed since, puts back records that were here and that it changed, and says what it never takes back: the fields and objects its mapping made, the setup a bundle put back (`TestWhatAMappingMakesIsSaidAndWhatUndoLeaves`, `import.spec`) |
| The move on one track, every source | - | Done | `base/web/import/track.ts`; `import.spec`, `pull.spec`. Connect or Upload, Pull or Read, Map, Trial run, Move, Check, Finish: where it is, what is done, each step's figure, and one filled button a screen. While it works it says what it is doing and whether the page may be left (`TestOneCountOnEveryStep`) |
| What a mapping will make, said before it is made | S | Done | `base/web/import/map.ts`; `import.spec`. New objects, fields and stages by name before the trial, saying they stay even if the move is undone; `Made for this move` after. Salesforce's import makes no fields |
| A stage there with none here: the nearest, or a new one | S H | Done | `base/engine/importmap.go` `nearest`, `addStage`; `TestTheSeedsBecomeOne`. Matched by name, or by meaning where one here plainly is it (hold, On hold); one with none offers the stage here nearest it by probability, else by its place, a press away, and New stage makes it in the object's default pipeline among its open stages by probability |
| Work that stopped says how to go on | - | Done | an upload cut off, a pull waiting on a limit, a pull that stopped (Pull again with the key it kept, or Connect again when the system no longer takes it), a pull whose key was removed, work that gave up, a zip that is no export: each with its next act (`TestALoadThatStoppedSaysSo`, `TestAPullThatStoppedSaysSo`, `TestAWrongZipSaysWhatToDo`, `pull.spec`) |
| Bring everything from Salesforce by its API | - | Done | `engine/pull_salesforce.go`; `TestSalesforceComesAcrossByItsAPI`. Not field history, location fields, old-style attachments, or business hours and holidays. The page lists what comes across, object by object, what is listed to rebuild and what stays behind, before a key is asked for (`pull.spec`) |
| Bring everything from HubSpot by its key | - | Partly | `engine/pull_hubspot.go`; `TestHubSpotComesAcrossByItsKey`. Lifecycle stage makes a lead or a contact; associations become lookups, a deal's contacts its contact roles; choices by their labels. Files on notes and mail up to what Company lets one be, a larger one listed; not workflows, sequences, forms or marketing email. Its page says what comes across before a key is asked for (`pull.spec`). A pull, its trial, the move, its check, Pull what changed and Undo run against a real free account (MOVING.md); a file on a note not yet seen there |
| Bring everything from Zendesk by its token | - | Partly | `engine/pull_zendesk.go`; `TestSalesforceAndZendeskBecomeOne`, `TestTheSeedsBecomeOne`. Archived tickets come too, said as such; Zendesk's own built-in fields start left out. A person keeps their name and stands on their organization's account; attachments up to what Company lets one be, a larger one listed by name with why; a rating with its comment; not help center categories or sections, chats or calls, or schedules and their holidays (an SLA policy comes as a draft, without its hours). Its page says what comes across (`pull.spec`). Run to the trial against a real trial account on 2026-12-11 |
| Pull what changed during the switch | - | Partly | done for Salesforce and Zendesk; see HubSpot above. A field changed there comes and one changed here stays; changed on both sides, here wins and the check lists it (`TestAFieldChangedThereComesAndOneChangedHereStays`) |
| Check the move against the source | - | Done | `base/engine/check.go`, `base/web/import/check.ts`; `TestAManifestThatLies`, `TestOneCountOnEveryStep`, `import.spec`. Every object counted there and here with why one is short, rows there against the records they became (a row in the file twice, or joined to another, is not a record more); money and the open pipeline by stage to the cent; a record read back field by field, a link by the name of what it points at, and its owner; whose records wait for whom; each row that needs a look by its own name, and each value that differs by its record and field; Count again once rows are put right (`TestCountingAgainSaysWhenItNoLongerCan`) |
| Owners matched to people, even later | - | Done | by email, then by name; records follow a person who joins later, or are handed to someone here on the map or after the move ("Whose records", `hand_waiting_records`); a record with no owner there is the mover's |
| One account from two systems | - | Done | `engine/match.go`; `TestTheSeedsBecomeOne`, `pull.spec`. Shown on the map before the trial, each taken as the same unless the Admin says Another: nothing is made twice; people are one by their email |
| A spreadsheet's person found again by name and company | S H | Done | `base/engine/load.go` `twin`; `TestTheTradeShowSheet`. By email, else by name with the company (or account); a row the file holds twice keeps the first row's values, a better-written one, and both notes |
| Automation brought as drafts to rebuild | - | Done | `setup-rebuild.ts`; `pull.spec`. Switched off; the button counts only what it can draft (nothing about an object the mapping left out); each draft opens where it is, and one that can't be drafted says why and where to make it by hand. A group there is listed as a team to make at llocal. After a Data Export, which carries no rules or flows, To rebuild says so and lists what its Setup held |
| Automation rebuilt whole by the company's agent | - | Partly | `engine/rebuild.go`, skill `crm-rebuild-automations`; `TestTheRebuildTools`, `TestARebuildReadsTheSystemWithTheMovesKey`. HubSpot's workflows, sequences with their templates, forms, reports and dashboards, Salesforce's flows, rules, templates and reports, Zendesk's triggers, macros, SLAs and views: read with the move's key (`read_old_system`), planned exact, close or can't, made switched off, each listed on To rebuild with its link and what differs (`keep_rebuilt`), and removed in one go but for what was switched on since (`undo_rebuild`). Not yet run against a real account |
| Leave with a bundle or CSV files | S Z H | Done | `TestAnExportComesBackEven`. Stages by name and deals' amounts with the rest. See Export everything |
| Try it first with sample data | - | Done | `engine/sample.go`; `TestSampleData`. On the first run, for an Admin, beside the way in: a small company's accounts, contacts, leads, deals, cases, tasks, meetings and mail, dated around the day it is loaded, filling Home and both ready-made dashboards. Loaded as a move, and checked. Each record tagged Sample, and every screen says it is in; a move waits until it is out; one press removes all it brought, changed or not, and keeps what people made |
| A moved case keeps when it was answered and solved | - | Done | `base/engine/load.go` `replied`, `settled`; `TestSampleData`. Its first reply and how long that took, the last replies both ways, and solved when it last changed there |

## Mail and calendar

| Line | From | Mark | Where, and how it differs |
|---|---|---|---|
| Connect Google or Microsoft 365 | S Z H | Done | `base/engine/gmail.go`, `engine/google.go`, `engine/sync.go`, `engine/calsync.go`; `connections_test.go`, `docs/integrations/GOOGLE.md`. Google is proven on a real account (December 10 and 11, 2026); Microsoft 365 is built (`base/engine/outlook.go`, `engine/microsoft.go`, `providers_test.go`) and has not run in a real tenant |
| Connect any other mailbox, by IMAP and SMTP | S Z H | Done | `base/engine/imapbox.go`, `smtp.go`, `password.go`; `password_test.go`, `password_mail_test.go`, `password.spec`. With its address and an app password; an address of one's own may send through its own server. Proven against stand-ins, not yet on a real mailbox |
| Mail logged on records | S H | Done | `engine/capture.go`, `TestCaptureKeepsWhatIsSalesAndNothingElse`; support mail becomes the case's conversation |
| Send from a record | S H | Done | `engine/compose.go`, `mail.spec`; sent through the connected mailbox, from any address it may write as (`engine/from.go`, `TestOneGmailAndADomainOfOnesOwn`, `alone.spec`): an answer from the one that was written to |
| Reminder when nobody answers a mail | H | Done | `engine/awaited.go`, `crm/mail.ts`; `TestOneGmailAndADomainOfOnesOwn`, `alone.spec`. Picked beside Send; with no answer by its day, a task to follow up on the record |
| A draft kept, and said to be | S H | Done | `crm/mail.ts`; `mail.spec`. A draft put away comes back saying when it was written, with Throw it away; a second template takes the place of the first's words, never adds to them |
| Practice mail said as practice | S H | Done | `connections.ts`, `crm/thread.ts`, `sequences.ts`; `mailpages.spec`, `mail.spec`. A practice mailbox reads Practice, goes to nobody, never Working; its mail never Sent |
| Mail sent for later taken back to be written again | S H | Done | `engine/compose.go` `CancelSend`, `base/web/talk/timeline.ts`; `TestMailTakenBackIsGivenBack`, `mail.spec`. It comes back to its composer as it was written (to whom, subject, words, files, the message it answers), with no time; Undo sends it then |
| Templates | S Z H | Partly | see Activities |
| Sequences | H | Done | see Activities |
| Booking page | H | Done | see Activities |
| Calendar both ways | S H | Done | `engine/calsync.go`; events are read from Google and written back, Microsoft as above |
| Unsubscribe link | H | Done | `book.go`; `TestASequenceStopsOnAReply`, `mailpages.spec`. Every sequence mail carries one and List-Unsubscribe; the page asks first, names the address hidden but for its first letter, and once done says so with the company's address for a mistake |
| A failed sync says why | S Z H | Done | `base/engine/provider.go` `ProviderSaid`, `connections.ts`; `TestAFailedWeekIsRetried`, `TestAZoomMeetingShowsWhoCame`, `mailpages.spec`, `chat.spec`. What could not be read, why in the provider's words (its side or a refusal), and the one act: Try again, Connect again, or Paste them again |
| Bounces detected | S Z H | Missing | the desk can draw Bounced and Resend; nothing finds a bounce |
| Mail retried, loops refused | Z | Done | five tries; `engine/mail.go`; `hostile_mail_test.go` |
| A received mail's attachments named in its thread | S H | Done | `engine/sync.go` `attachedOf`, `crm/thread.ts`; `TestAMailKeepsTheNamesOfItsFiles`, `mail.spec`. Each by kind, name and size, opening the original at Google or Microsoft; the files stay there unless the mail is saved to the record |

## Integrations

| Line | From | Mark | Where, and how it differs |
|---|---|---|---|
| Slack | S H | Done | `TestSlackConnectsAndAnswers`, `TestSlackIsHeardOnlyWhenSigned`: the company's own app from a manifest; /crm find, link previews, Create case, Log to record, Take it and Done. A real workspace proved the manifest, installing, Test, reading a channel with its edits and deletes, and alerts (SLACK.md); /crm, the shortcuts, Take it and previews wait for a CRM Slack can reach |
| Slack conversations captured onto accounts | S H | Done | `TestSlackConversationsLandOnTheirAccount`, `TestSlackReadsOnlyWhatItShould`, `slack.spec`: each conversation the app is in (one it is invited to listed within seconds), shared channels and group messages landing on the account their outside members' domain names, any tied to an account by hand or never read, from Slack's card in Connections; each message on the timeline with who wrote it, its channel, its files as links and Open in Slack, Not sales as for mail; an app made from an older manifest says to update it, the steps in sight |
| Microsoft Teams | S H | Partly | `TestATeamsChannelGetsCards`: cards to a channel through its Workflows address; no commands inside Teams yet |
| What the CRM is joined to, for everyone | S H | Done | `connections.ts` (`/joined`), `engine/compose.go` `joinedTo`; `TestAnyoneLearnsWhatTheCRMIsJoinedTo`, `mailpages.spec`. Mail, Slack, Teams and Zoom, how each stands and what it posts; who sets them up by name, and Ask an Admin; found by searching Slack, Teams, Zoom, Integrations or Connections |
| Zoom | H | Done | `TestAZoomMeetingShowsWhoCame`, `TestZoomStaysOnZoom`, `TestAZoomMeetingFollowsItsEvent`, `TestZoomSaysWhatItHostsAndForHowLong`, `chat.spec`: links on events (the event form's Zoom link, and `zoom_link`) and booking pages, each meeting moved, renamed and deleted with its event, from either side of a booking; Zoom's Basic 40 minutes said in amber where a length is chosen; finished meetings with who came, recording and transcript (Pro plans; a free plan is said in amber, never as a failure, at Test for an account of Basic users alone); a person whose address isn't the Zoom account's linked by an Admin to one of its users on Zoom's card (Who hosts; one press on an account of one user, offered in the composer too; `TestAnAdminLinksSomeoneToAZoomUser`); proven on a real free account (`ZOOM.md`) |
| Gmail or Outlook add-in | S H | Missing | |
| App marketplace | S Z H | Missing | |
| Zapier and the like | S Z H | Done | out by a flow's Call or Send changes, in by an address that takes data in, and the API with a key (`INTEGRATIONS.md`, `skills/crm-connect-anything`); no listing in Zapier's own directory |
| Accounting (QuickBooks, Xero) | S H | Missing | |
| E-signature | S H | Planned | a later set |
| Telephony | S Z H | Planned | a later set |

## Mobile

| Line | From | Mark | Where, and how it differs |
|---|---|---|---|
| Every screen on a phone's browser | S Z H | Done | every browser test also runs at 390 pixels wide; `board.spec`, `desk.spec` |
| Sort a list on a phone | S Z H | Done | `list.ts`, the Filters sheet. Any of the view's columns, each way in words; nothing in the sheet moves as a choice changes it |
| A tap opens the record tapped, even while the list is read again | S H | Done | `base/web/list/table.ts`. Rows read again under a press never send it to another; another view's rows stand faded until its own come |
| A record's stage or status changed on a phone | S H | Done | `record.ts`, the stage card. Pressed, it lists the steps by their marks, as the board's Move to does |
| An app from the App Store and Google Play | S Z H | Missing | |
| Working offline | S | Missing | |
| Notifications on the phone | S Z H | Missing | the bell is in the app |
| Installable to the home screen | - | Missing | no web manifest |

## The API and agents

| Line | From | Mark | Where, and how it differs |
|---|---|---|---|
| A REST API over every object | S Z H | Done | `base/app/records.go`; `TestTheAPI`, `TestAccessThroughTheAPI`. One set of routes for every object, custom ones too |
| API reference documents | S Z H | Done | `INTEGRATIONS.md` (served at `/skills/integrations.md`) and OpenAPI 3.1 at `/api/v1/openapi`, made from the catalog as the key's role sees it, custom objects and fields included (`TestTheAPIForMachines`) |
| API keys for a machine | S Z H | Done | Setup's API and webhooks, Keys; `make_key`. A named machine with one of the CRM's roles, shown once and kept as a hash, revoked at once, its last use shown; it calls `/api/v1` (the record routes the screens use, upsert, describe, search, the Recycle Bin, files whole or in pieces, followers, dashboards, reports, the audit trail for an Admin's) as `API: <name>` in history (`TestAKeyForAMachine`, `TestTheAPIForMachines`, `TestOutsideSystemsGetOnlyWhatTheyAreGiven`) |
| Webhooks out | S Z H | Done | a flow's Call step, and Send changes; `TestCallingOut`, `TestCallsOutAreTriedAgain` |
| A stream of live changes | S | Done | `base/app/live.go`; `TestAPageHearsOnlyWhatItsPersonMayRead` |
| Tools for AI agents | S Z H | Done | 265 tools (beside their routes in `base/app/` and `app/`); `TestTheTools`. As the person, with their access; reads are not logged |
| Setup done by the company's own AI agent | - | Done | `skills/`: thirteen skills in the open SKILL.md format (the rules, installing, Google, Microsoft 365 and Teams, Slack, Zoom, Salesforce, HubSpot, Zendesk, a spreadsheet, company data, prospecting, any other system by webhooks and keys), each naming the version it was written for (`TestEachSkillIsWrittenForThisVersion`). Served open at `/skills`, as a zip and as a Claude plugin (`TestTheSkillsAreServedOpen`, `TestTheSkillsGiveNothingElse`), and to an agent by `read_skill`. The agent stops at sign-ins, codes, consent and prices; opens the vendor's page that shows each secret beside the CRM's form (Connections' guides link straight to it by the app's id), where the person, or the agent by the vendor's Copy and a paste, moves it unread, and the CRM's secret boxes empty the clipboard. Not yet run against real accounts: `evals/skills/README.md` says how a run is judged |
| A setup checklist | S H | Done | Setup's Bring your agent (`crm/agent.ts`): the line to paste into any agent; Bring your data, Email and calendar, Slack or Teams, Zoom, and on llocal Invite your team, each ticking itself from what the CRM knows, whoever did it (`TestTheChecklistTicksItself`); each with its own line and Do it yourself, the same step on the CRM's screens. The same line on each Connections and Import card; first on Setup's home until all are set up; `setup_checklist` for an agent |
| Bulk API | S Z H | Partly | 200 records at a time, one change or delete; bulk making only through import |
| A developer test copy | S Z H | Missing | |
| Libraries for programmers | S Z H | Missing | |
| Search or go to anywhere, by other systems' names too | S Z | Done | `launcher.go`; `shell.spec`, `screens.spec`. A Zendesk word (macro, ticket, view, SLA, SLA policy, CSAT, satisfaction, follow-up, side conversation, time tracking, suspended tickets, trigger, automation, group, organization, pending) leads to what does its job here, or says it is not here yet, for an agent as for an Admin (`TestADeskAnAgentFromAnotherFinds`, `TestOtherSystemsWordsLandHere`) |
| Open work found before closed | S Z H | Done | `base/engine/query.go` `overLast`: a solved or closed case, a won or lost deal, after open records in search (`TestSearchFindsOpenWorkFirst`) |
| Keyboard shortcuts | S Z | Done | `base/web/marks/keys.ts`; `board.spec`, `desk.spec` |
| Two people editing one field | S Z H | Done | `TestTwoPeopleEditingOneRecord`, `record.spec`. Use theirs or Keep mine, per field |

## More than they have

Only what the code does, with why it is more.

1. **A hidden field stays hidden everywhere, including in what is worked out from it.**
   One query builder is the only code that reads record tables, and a test fails on any
   query elsewhere. A field hidden from a role is left out of lists, search, reports,
   dashboards, exports, the live stream and agents; a formula or roll-up that reads it is
   hidden too, and a "must be unique" or "required" refusal does not give it away
   (`base/engine/access.go`, `engine/leaks_test.go`).
2. **An approval holds the change itself.** The record keeps its old values until the
   change is approved, then the change is made as the person who asked, with every rule
   checked again; every way of writing (edit, bulk, merge, delete, convert, other flows)
   is refused meanwhile (`base/engine/hold.go`, `TestAnAskHoldsTheChangeThatSetItOff`,
   `TestApprovals`).
3. **The move in is checked, tried first, and undone safely.** A trial run makes every
   write and keeps none; the check compares counts, money totals and the open pipeline
   stage by stage and reads back samples; Undo spares what someone changed since; two
   systems' accounts become one only when confirmed (`base/engine/check.go`, `engine/match.go`,
   `TestAMoveComesAcrossExactly`, `TestAManifestThatLies`).
4. **A flow's step happens exactly once,** even across a crash: the step and the run
   moving past it are one write (`TestExactlyOnceAcrossACrash`).
5. **Every screen's action is an agent's tool, under the same rules.** An agent acts as
   the person, sees what they may see, is named in the history of each change, and its
   change can be undone from the record (`TestAnAgentsChangeIsUndone`).
6. **The desk's reply is all or nothing.** Reply, status, a saved reply's fields, tag and
   owner, and any other field are one save; one refusal writes none
   (`engine/service.go` `Submit`, `TestTheReplyBox`).
7. **Forged mail cannot join a case,** and merged cases never show one customer
   another's messages (`threadOf`, `TestAMergedCustomerNeverWritesOnAnothersPage`).
8. **Response-time clocks follow changed rules.** Change a set of hours, a promise or a
   holiday and every open clock that counts in it is worked again, and no other
   (`TestCaseClocks`, `TestBusinessTime`, `TestAScheduleChangesOnlyItsCases`).
9. **A lead becomes the contact,** same id, its history and score kept.
10. **Field history on any field, with no limit on how many.**
11. **Calls to outside addresses refuse private ones,** checked after the name resolves
    and after redirects (`base/engine/outside.go`, `TestCallingOut`).
12. **Leaving is the same file as arriving:** an export loads back as it is
    (`TestAnExportComesBackEven`).

## Not yet

Missing and Partly lines, in one list, roughly in the order a company switching in would
meet them.

**Missing**

- Rich text in email templates (bold, a link under words)
- Bounces detected
- Branded quote templates beyond the company's name, colour and terms; a logo and every alphabet in the mailed PDF
- Screens for duplicate rules, the queue and the merge (the API and the tools do them)
- The queue's bands, rings and last words in views of one's own
- Side conversations
- Approver by role or by manager
- Snapshots of anything but a stage; calculated report columns; a dashboard shown as one person sees it
- Loops in flows; an AI step
- A test copy (sandbox)
- Phone app from the stores, offline, push notifications, home-screen install
- Interface in other languages; help center in other languages
- Logo and colours, for the app and the help center
- Article review before publishing; article check-by dates; community forums; AI answers
- NPS and effort surveys
- Entitlements and support plans; several brands
- Forecast history; goals; AI insights and scoring
- Orders, contracts, recurring revenue, payments
- Person accounts; account health
- Share one record with one person
- Playbooks
- Location fields
- Global value sets; related list columns per parent; custom fiscal years
- Social channels; Gmail or Outlook add-in; app marketplace; accounting

**Partly**

- HubSpot's files not yet seen on a real account; Zendesk run only on a trial account
- Lead scoring rules on replies and meetings score nothing
- Task reminders cannot be set on screen; tasks have no time
- Event invitations are not sent
- The queue's clock ring ignores working hours; a breach can only notify
- Solved-to-closed days cannot be set
- The case form takes no file
- Ratings are good or bad only
- Viewers cannot add a note
- Search does not read notes, calls or replies
- Articles: no images, no restore of a version, one level of category
- Setup audit misses forms, saved replies, shared views, imports, pulls and exports
- Undo from history only for agents' changes
- Export carries no secret (connections are made again) and no people, teams or roles (llocal's); a pipeline's stages are matched by name when it loads back, not made
- Dashboard filters by period and owner only; reports export to CSV only; one related object a report
- Approvals of several steps untested and cannot be recalled
- Type change only for custom fields up to 50,000 records; unique only on custom fields
- Several case pipelines untested
- Apps and tabs fixed
- Lead field mapping shown, not changed
