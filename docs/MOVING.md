# Moving from Salesforce, HubSpot and Zendesk

The CRM fetches a company's data itself, from the other system's own API, with credentials
an Admin pastes into Setup's Import. No file passes through anyone's laptop. Each pull writes
the same staging rows a bundle does (`IMPORT.md`), and goes on through the same mapping,
trial, load, check and Undo.

What follows was read from each vendor's own documents on **2026-12-06**. Vendors change
these pages: read them again before relying on a detail, and change this page when they
differ.

## Salesforce

- **Which editions have the API.** Enterprise, Performance, Unlimited and Developer Edition
  have it by default. Professional has it only with the Web Services API add-on. Essentials
  has none, and it can't be bought. Starter Suite and Pro Suite: their pages don't say, so
  treat them as having no API. Each user also needs the API Enabled permission.
  developer.salesforce.com/docs/platform/api-rest/guide/intro-rest-compatible-editions.html,
  help.salesforce.com/s/articleView?id=000385436
- **The customer's own app is an External Client App.** Spring '26 stopped people creating
  new connected apps by default, in Setup and through the Metadata API. Existing connected
  apps still work. New integrations use External Client Apps: in Setup, open External Client
  App Manager, then New External Client App, and enable OAuth.
  salesforce.com/blog/spring-26-release-architect-highlights/,
  help.salesforce.com/s/articleView?id=xcloud.configure_external_client_app_oauth_settings.htm
- **How the CRM is authorised: the client credentials flow.** The Admin turns it on for the
  External Client App and names a run-as user, an integration user who can read everything to
  move. In Setup's Import they paste three things: the org's My Domain address, the consumer
  key and the consumer secret. The CRM asks
  `POST https://<my domain>/services/oauth2/token` (`grant_type=client_credentials`) for an
  access token whenever it needs one. No refresh token exists to keep, and no browser
  round trip is needed. The web server flow with PKCE is the other way an admin's browser can
  authorise; PKCE is now required on every authorization-code flow. The CRM doesn't use it,
  since client credentials needs no address of the CRM's own registered at Salesforce.
  help.salesforce.com/s/articleView?id=sf.meta_configure_client_credentials_flow_for_external_client_apps.htm,
  help.salesforce.com/s/articleView?id=xcloud.remoteaccess_oauth_web_server_flow.htm
- **Hosts.** Production is `https://<name>.my.salesforce.com`. A sandbox is
  `<name>--<sandbox>.sandbox.my.salesforce.com`. Developer Edition is
  `<name>-dev-ed.develop.my.salesforce.com`, or `<name>.develop.my.salesforce.com` for an org
  made by Salesforce's newer sign-up (the real org of December 2026). Setup's My Domain shows
  the org's own. The CRM calls only an address that ends in `.my.salesforce.com`, and only over
  https.
- **API version.** The newest is v68.0 (Winter '27). The CRM asks v66.0, which every org has
  had since Spring '26.
- **Bulk API 2.0 query jobs.** `POST /services/data/v66.0/jobs/query` with
  `{"operation":"query","query":…}` (`query`, so deleted records stay behind). The job's state runs UploadComplete, InProgress, then
  JobComplete, or Failed or Aborted. Results are CSV only, fetched at `/results` with
  `maxRecords`. `Sforce-Locator` names the next page (`null` at the end), and
  `Sforce-NumberOfRecords` gives the count in each page. The limits: 10,000 query jobs and
  1 TB of results in a rolling 24 hours, and results kept 7 days. Compound fields (addresses,
  geolocation), `FIELDS(ALL)`, aggregates and OFFSET aren't allowed, so the CRM names each
  field the describe gives, without compound ones. A file's body is
  `GET /sobjects/ContentVersion/<id>/VersionData`, one file per call.
  developer.salesforce.com/docs/platform/api-asynch/guide/query-create-job.html,
  …/query-get-job-results.html,
  developer.salesforce.com/docs/platform/salesforce-app-limits-cheatsheet/guide/salesforce-app-limits-platform-bulkapi.html,
  developer.salesforce.com/docs/platform/api-rest/guide/resources-sobject-blob-retrieve.html
- **What else the CRM reads.** `/sobjects` and `/sobjects/<name>/describe`. The Tooling API's
  `ValidationRule` and `FlowDefinitionView` (`ProcessDefinition` for approvals is SOQL on the
  standard object; its page wasn't confirmed). `/sobjects/<name>/listviews` and
  `/listviews/<id>/describe`. Reports and dashboards are listed by SOQL on `Report` and
  `Dashboard`, since `/analytics/reports` gives only the 200 viewed most recently.
- **What a real org showed (a Developer Edition, December 2026).** The token, the describe
  and all 18 Bulk query jobs were taken as the CRM asks them, every field it names included.
  A job took from 2 to 26 seconds to complete, so each object is three or more slices some
  seconds apart: the schedule's tick waits those seconds out, and an open import page asks
  for each. Results came as the documents say: one CSV page, `true`/`false`, times as
  `2026-12-01T12:27:19.000Z`, money as `100000.0`, an empty body for no rows, and
  `Sforce-Locator: null` at the end. `FlowDefinitionView` also lists every flow Salesforce's
  own features and packages put in an org (117 there, 93 active), so the CRM asks only for
  flows that are no template and in no package. `User` holds Salesforce's own users too:
  Automated Process and Data.com Clean (`UserType` AutomatedProcess), the Platform
  Integration User (CloudIntegrationUser), Chatter Expert (CsnOnly, a Chatter Free user, who
  owns no records), and the Integration and Security users of Analytics, Standard users whose
  licence is `INSIGHTS_INTEGRATION_USER`. The CRM keeps their names, for what they made, and
  never offers them on the map's People. Every org has three pairs of stock fields that fill
  one field here (ForecastCategory and ForecastCategoryName, a case's Description and its
  Internal Comments, its Account and the Company typed on the web): the map takes
  ForecastCategoryName, Description and the Account, and leaves the other to choose instead.
  A picklist isn't restricted unless it says so, so a record may hold a value its picklist
  doesn't list (an account in Mining): the map reads the values the records hold too. A
  mail on a case brings a task of its own ("Email: Noise", In Progress), and a task's
  `CompletedDateTime` isn't kept: a task done there is done here from the move's time.
  Counts and records are what the run-as user may see.
- **Rate limits.** The daily API allowance is 100,000 plus 1,000 a licence (Enterprise),
  1,000 a licence (Professional) and 15,000 (Developer Edition). The allowance is soft; past
  it, a protection limit answers 403 `REQUEST_LIMIT_EXCEEDED` until the 24-hour use falls.
  Every answer carries `Sforce-Limit-Info: api-usage=<used>/<limit>`. The CRM stops for an
  hour whenever use passes 90%, and on `REQUEST_LIMIT_EXCEEDED`. An expired session answers
  401 `INVALID_SESSION_ID`, and the CRM asks for a new token once.
  developer.salesforce.com/docs/platform/salesforce-app-limits-cheatsheet/guide/salesforce-app-limits-platform-api.html,
  help.salesforce.com/s/articleView?id=000382493,
  developer.salesforce.com/docs/platform/api-rest/guide/headers-api-usage.html
- **Without the API: Data Export.** Setup > Data Export makes a zip of CSV files, one per
  object, weekly on Enterprise, Performance and Unlimited, and monthly on most editions. An
  export over about 512 MB is split into several zips. The files go 48 hours after the mail.
  Encodings are UTF-8 or UTF-16. The CRM reads each CSV as an object, its headers as field
  names (custom fields end `__c`), and each column's type from its values. Ids tell what a
  lookup points at by their first three characters. The pages don't say how the CSVs are
  named or how attachments are laid out; the reader follows the export as Salesforce has long
  made it (`Account.csv`, `Attachment.csv` with an `Attachments/` folder of bodies named by
  id). Confirm this on a real export.
  help.salesforce.com/s/articleView?id=sf.admin_exportdata.htm, help.salesforce.com/s/articleView?id=000383962
- **Converted leads.** `IsConverted`, `ConvertedContactId`, `ConvertedAccountId` and
  `ConvertedOpportunityId`. A converted lead joins its contact here.
  developer.salesforce.com/docs/platform/object-reference/references/standard-objects/object-lead.html

## HubSpot

- **"Private apps" are now "legacy apps".** Since 2026-10-26 no account can create one;
  those made before still work. HubSpot's way for an account's own integration is now a
  **service key**: Settings > Integrations > Service Keys. It is in public beta since
  2026-02-10, isn't tied to a user, doesn't expire by itself, and gets only scopes its maker
  holds. The Admin pastes a service key, or a legacy app's token, and the CRM sends it as
  `Authorization: Bearer`. Which plans can make a service key isn't stated.
  developers.hubspot.com/docs/apps/legacy-apps/private-apps/overview,
  developers.hubspot.com/changelog/legacy-private-app-creation-sunset,
  developers.hubspot.com/changelog/service-keys,
  developers.hubspot.com/docs/apps/developer-platform/build-apps/authentication/account-service-keys.md
- **Scopes to give it.** `crm.objects.contacts.read`, `crm.objects.companies.read`,
  `crm.objects.deals.read`, `crm.objects.tickets.read`, `crm.objects.owners.read`,
  `crm.objects.products.read`, `crm.objects.line_items.read`, `crm.objects.quotes.read`,
  `crm.schemas.contacts.read` (and the other objects' schema scopes), `crm.objects.custom.read` (Enterprise),
  `crm.lists.read`, and `sales-email-read`; and, for rebuilding workflows and forms afterwards,
  `automation` and `forms` ("Rebuilding what didn't move", below).
  developers.hubspot.com/docs/apps/developer-platform/build-apps/authentication/scopes
- **API.** All requests go to `https://api.hubapi.com`. Paths carry a date version, and the
  newest is `2026-09`. A list is `GET /crm/objects/2026-09/<type>?limit=100&associations=…`, with
  `&after=…` from the second page on, which answers `results[{id, properties, createdAt,
  updatedAt, archived, associations}]` and `paging.next.after`. A record's properties are read by
  `POST /crm/objects/2026-09/<type>/batch/read` (up to 100 ids, the property names in the body),
  since a list's address can't name them all. The rest the CRM reads: properties
  (`/crm/properties/2026-09/<type>`), pipelines (`/crm/pipelines/2026-09/<type>`, deal stages
  with `metadata.probability`, ticket stages with `ticketState`), owners (`/crm/owners/2026-09`), lists, schemas, and
  `/account-info/2026-09/details` (`portalId`, `companyCurrency`). "What changed since" uses
  search, at 5 requests a second, with 10,000 results to a query at most, so the CRM sorts by
  the time each was changed and, before reaching 10,000, begins a new search from the last
  time reached: a larger change is split by date. Search answers no associations, so the CRM
  asks for those of what changed in a batch (`POST /crm/associations/2026-09/<from>/<to>/batch/read`;
  that path was read from a search of HubSpot's pages, not the page itself).
- **Files.** A note's, mail's, call's or meeting's `hs_attachment_ids` are each read at
  `GET /files/v3/files/<id>`, then fetched at the address `GET /files/v3/files/<id>/signed-url`
  gives, up to what Company lets a file be (250 MB unless changed); a larger one is listed on the check. The signed address is on
  HubSpot's file host, not `api.hubapi.com`: the CRM fetches only from a host ending
  `.hubspotusercontent-na1.net`, `.hubspotusercontent-eu1.net`, `.hubspotusercontent.com` or
  `.hubspotusercontent00.net`, without the key. Those names are what HubSpot's file
  addresses have long looked like, not a list its pages give: confirm them on a real account.
  developers.hubspot.com/docs/api-reference/overview, …/latest/crm/search-the-crm.md
- **Rate limits.** A private or privately distributed app may make 100 requests in 10 seconds
  and 250,000 a day on Free and Starter, and 190 in 10 seconds on Professional and
  Enterprise (625,000 and 1,000,000 a day). The headers are `X-HubSpot-RateLimit-Max`,
  `-Remaining`, `-Interval-Milliseconds`, `-Daily` and `-Daily-Remaining`. A 429 answers
  `errorType: "RATE_LIMIT"`, and the page doesn't promise `Retry-After`. The CRM stops when
  fewer than 10 requests are left in the window, and waits out a 429 (by `Retry-After` when
  sent, else 10 seconds).
  developers.hubspot.com/docs/developer-tooling/platform/usage-guidelines
- **Lifecycle stage.** Its labels are Subscriber, Lead, Marketing Qualified Lead, Sales
  Qualified Lead, Opportunity, Customer, Evangelist and Other. The CRM reads its internal
  values from the property's own options, rather than assuming them. A contact before
  Opportunity becomes a lead here; one at Opportunity or later becomes a contact.
  knowledge.hubspot.com/records/use-lifecycle-stages
- **What a real account showed (a free account, December 2026).** An empty `after` is refused
  (400), so a first page names none. A free account's contacts have 410 properties; a list's
  address of 12.5 KB was taken and one of 25 KB refused (414), while a batch read took 8,000
  names in its body. A choice is held on records by its own value (`COMPUTER_SOFTWARE`, `gold`)
  and shown by its label, which is what comes here. Notes, calls, meetings and a mail's body are
  formatted (HTML), and some mail has only that: their words come as plain text. A company with
  no name is shown there by its domain: HubSpot makes one of each new contact's address unless
  its setting is off. Several stock properties fill one field here: a company's domain and
  website, a contact's Company Name and its association, a lead's Lead Status and its membership
  Status, an activity's date and a mail's text and the pull's own, a quote's Title and Deal Name.
  The map takes one (the website, the association, Lead Status, the pull's own, the Title) and
  leaves the other to choose. A new account holds HubSpot's samples (two contacts, the company
  HubSpot, and their calls, mail, meetings and tasks). A service key without a product scope is
  refused products' properties (403), so a free account's products are left out.

## Zendesk

- **API tokens are being retired.** Since 2026-07-28 new accounts can't make or use one,
  and since 2026-10-27 no account can make one. Every API token stops working on
  2027-04-30. developer.zendesk.com/documentation/authentication/oauth-migration/
- **So the CRM uses an OAuth client and the client credentials grant.** The Admin makes an
  OAuth client in Admin Center > Apps and integrations > APIs > OAuth clients (its secret is
  shown once), then pastes the subdomain, the client's identifier and its secret. The CRM
  asks `POST https://<subdomain>.zendesk.com/oauth/tokens` (`grant_type=client_credentials`,
  `scope=read`) for a token that lasts 30 minutes by default, and asks again when it ends.
  The token acts as the admin who made the client. An existing API token still works until
  its end (the email, then `/token:` and the token, as Basic). The plans are Suite Team,
  Growth, Professional, Enterprise and Enterprise Plus, and Support Team, Professional and
  Enterprise. developer.zendesk.com/documentation/authentication/api-tokens-to-oauth/,
  support.zendesk.com/hc/en-us/articles/4408845965210,
  support.zendesk.com/hc/en-us/articles/4408889192858
- **Incremental exports.**
  - `GET /api/v2/incremental/tickets/cursor?start_time=` answers `tickets`, `after_cursor`
    and `end_of_stream`.
  - `GET /api/v2/incremental/users/cursor` answers `users`.
  - `GET /api/v2/incremental/organizations?start_time=` is time based: it answers
    `organizations`, `next_page`, `end_time` and `end_of_stream`.
  - Each page holds up to 1000 records. `start_time` must be over a minute in the past.
  - The rate is 10 requests a minute (30 with High Volume); users is 20 a minute.
  developer.zendesk.com/api-reference/ticketing/ticket-management/incremental_exports/
- **The rest of what the CRM reads.**
  - A person's `name` is one field there: here it is a first name and a last, parted at the
    first space, a single word being the last name; their organization is their account.
  - Comments: `GET /api/v2/tickets/<id>/comments`, where `public` false is an internal note.
  - `ticket_fields`, `organization_fields`, `user_fields`, `ticket_forms`, `macros`,
    `slas/policies`, `views`, `triggers`, `automations`, `groups` and `group_memberships`.
  - `satisfaction_ratings`: each good or bad rating, with its comment, lands on its case as the
    desk's own Good or Bad.
  - Tags are read where they are, on each ticket, organization and person, and become tags.
  - A group's members can't be placed in teams by the CRM (llocal sets people and teams): each
    group is listed to rebuild with its people, and a ticket's group becomes the team of the
    same name here where there is one.
  - A comment's attachments come up to what Company lets a file be, the rest listed on the check. Their
    `content_url` is on the account's own host, and redirects once to `*.zdusercontent.com`,
    which the CRM follows without the key.
  - The help center's `articles`, `sections` and `categories`.
  - Cursor pages use `page[size]` up to 100 and run while `meta.has_more` is true, with
    `links.next` as the next page.
  developer.zendesk.com/api-reference/introduction/pagination/
- **Rate limits.** Per minute: Team 200, Growth and Professional 400, Enterprise 700,
  Enterprise Plus and High Volume 2,500. A 429 carries `Retry-After` in seconds, which the CRM
  waits out. The CRM also spaces incremental calls 6 seconds apart. Its own pages don't give
  a 401's body.
  developer.zendesk.com/api-reference/introduction/rate-limits/
- **Hosts.** The API is at `https://<subdomain>.zendesk.com`; files' bodies come from there or
  `*.zdusercontent.com`, and the CRM calls nothing else.

## Rebuilding what didn't move

A pull lists, on the move's To rebuild, what the system did that isn't a record. The skill
`crm-rebuild-automations` has the company's own agent rebuild each one here, switched off, as
faithfully as the CRM allows, before the move is finished. The agent reads the system through the
CRM, with the key the move holds: `read_old_system` sends one GET to an address of the system's
automations, templates, forms or reports (`rebuildReads` in `engine/rebuild.go`), and answers what
it said, in parts of 16 KB where it is longer. The agent never holds the key. What it makes it
notes against the move (`keep_rebuilt`): To rebuild lists each with its link and what differs, a
rebuild done again changes what it made, and `undo_rebuild` removes it all but what was switched
on or used since. Where no API reads a thing, the agent reads the system's own screens in the
person's browser. Read on **2026-12-14**:

- **HubSpot.**
  - Workflows: `GET /automation/v4/flows` and `/automation/v4/flows/<id>`, in beta, with the scope
    `automation`, on Professional and Enterprise of any hub; a newer beta is at
    `/automation/workflows/2027-03-beta` with `workflows.read`.
    developers.hubspot.com/docs/guides/api/automation/workflows-v4,
    developers.hubspot.com/docs/api-reference/2026-09-beta/automation/workflows/guide.md,
    knowledge.hubspot.com/workflows/create-workflows
  - Sequences: `GET /automation/v4/sequences/?userId=` and `/automation/v4/sequences/<id>?userId=`,
    or `/automation/sequences/2026-09/…`, with `automation.sequences.read`, on Sales or Service Hub
    Professional and Enterprise. A step names its template's id only. The 2026-09 pages say only an
    app a user installs may call them, so a service key is likely refused.
    developers.hubspot.com/docs/api-reference/legacy/automation/sequences/guide.md,
    developers.hubspot.com/docs/api-reference/latest/automation/sequences/guide.md
  - Sales email templates: `GET /automation/email-templates/2026-09/<id>`, its name, subject and
    body, by a user's app only.
    developers.hubspot.com/docs/api-reference/latest/automation/email-templates/guide.md
  - Forms: `GET /marketing/v3/forms` and `/marketing/v3/forms/<id>`, with `forms`, on every account,
    free included. developers.hubspot.com/docs/api-reference/legacy/marketing/forms/get-forms.md
  - Reports and dashboards: no API reads their definitions. The beta Reporting API
    (`/analytics/reporting/2027-03-beta`, `reporting.full.read`) gives their names and owners only.
    The agent reads each report in the report builder: data sources, fields, filters,
    visualization. developers.hubspot.com/docs/api-reference/2027-03-beta/reporting/guide.md,
    knowledge.hubspot.com/reports/create-reports-with-the-custom-report-builder
  - Scopes: `automation` and `forms` are added to the move's service key on its page (Edit, Save
    changes?), and `crm-migrate-hubspot` asks for them up front. The page doesn't say whether the
    key's value changes. developers.hubspot.com/docs/apps/developer-platform/build-apps/authentication/account-service-keys.md,
    developers.hubspot.com/docs/apps/developer-platform/build-apps/authentication/scopes.md
  - Rate limits: as above, with nothing of their own.
- **Salesforce.** Its pages refused an automated read that day. What follows is from their search
  excerpts, and from what the pull already asks.
  - Flows: the Tooling API's `Flow`, whose `Metadata` is read one flow to a query.
    developer.salesforce.com/docs/platform/api-tooling/references/tooling-objects/tooling-flow.html
  - Workflow rules, field updates, alerts and validation rules: Tooling `WorkflowRule`,
    `WorkflowFieldUpdate`, `WorkflowAlert` and `ValidationRule`.
    developer.salesforce.com/docs/atlas.en-us.api_tooling.meta/api_tooling/tooling_api_objects_validationrule.htm
  - Reports: `GET …/analytics/reports/<id>/describe`, its columns, groupings down and across,
    filters. developer.salesforce.com/docs/analytics/salesforce-analytics-rest-api/guide/sforce-analytics-rest-api-getbasic-reportmetadata.html
  - Dashboards: `GET …/analytics/dashboards/<id>/describe`, each component's report, title and
    visualization. developer.salesforce.com/docs/analytics/salesforce-analytics-rest-api/guide/analytics-api-dashboard-describe-resource.html
  - Email templates: SOQL on `EmailTemplate` (`Subject`, `Body`, `HtmlValue`, `TemplateType`).
    developer.salesforce.com/docs/atlas.en-us.object_reference.meta/object_reference/sforce_api_objects_emailtemplate.htm
  - Cadences: `ActionCadence` and `ActionCadenceStep`, under Sales Engagement's licence.
    developer.salesforce.com/docs/sales/sales-engagement/guide/sales-cadence-objects.html
  - Approval processes' approvers and Web-to-Lead's form: no API, so Setup's screens.
  - Every read counts against the daily allowance above.
- **Zendesk.**
  - The client's `read` scope reads every GET.
    support.zendesk.com/hc/en-us/articles/4408845965210
  - Triggers, automations, macros and views: every plan, pages of up to 100.
    developer.zendesk.com/api-reference/ticketing/business-rules/triggers/,
    …/automations/, …/macros/, …/views/
  - SLA policies: Support Professional, Suite Growth and up.
    developer.zendesk.com/api-reference/ticketing/business-rules/sla_policies/
  - Ticket forms: Suite Growth and up, Support Enterprise.
    developer.zendesk.com/api-reference/ticketing/tickets/ticket_forms/
  - Business hours schedules: admins only.
    developer.zendesk.com/api-reference/ticketing/ticket-management/schedules/
  - Rate limits: as above.

## Where this differs from what was planned

- HubSpot: a service key, not a private app. A legacy private app's token still works.
- Zendesk: an OAuth client's credentials, not an API token. An existing token still works
  until 2027-04-30.
- Salesforce: an External Client App with the client credentials flow, rather than a
  connected app and a browser round trip.

## What a pull does

- **Each pull keeps to the vendor's rate limits.** The rules are above. A wait is a job
  waiting, never a held connection.
- **A pull carries on.** Where each object got to (a locator, a cursor, an `after`) is kept
  after each page is staged. An interrupted pull starts again at the page it was on, and a
  page staged twice changes nothing.
- **Progress shows on Import:** how many of each object have come of how many the vendor
  says it has, each under the CRM's own noun with the vendor's behind it; why it waits, when
  it does; and whether the page may be left (it may wherever a schedule runs the CRM's work).
- **A file that didn't come says why.** One larger than Company lets a file be, or one the vendor no longer has, is
  listed on the check by its own name, with which it was and that it is still there.
- **What changed.** "Pull what changed" asks only for records changed since the last pull
  began: `SystemModstamp` in Salesforce, `lastmodifieddate` search in HubSpot, and
  `start_time` in Zendesk. Do it again on the day of the switch, then make the old system
  read-only there. A record that came takes each field changed there since, and keeps each
  field changed here since: one changed on both sides keeps what it has here, and the check
  lists it. A record moved before the CRM kept what it loaded only fills what it lacks, once
  someone here has changed it, until a whole pull starts it from what it holds.
- **The credentials are sealed, never shown again and never logged.** They go when the
  import is marked finished, or when its last run is forgotten.
- **A link the system didn't name is left as it is.** A record pulled again keeps a lookup
  its line says nothing of; one it names as empty is emptied.
- **Custom objects and fields** become the CRM's own, which reports, views and flows use like
  any other. HubSpot's custom object takes its primary display property as its name.
- **Two systems become one.** Zendesk's organizations and Salesforce's accounts (or any
  second source's accounts and the first's) are matched by an id one holds of the other,
  then by domain, then by name. Each pair is shown on the map, before the trial, and taken as
  the same unless the Admin says Another, so cases land on the right accounts and nothing is
  made twice; people are one by their email. Proven with the seeds' own world
  (`TestTheSeedsBecomeOne`, `engine/twoseeds_test.go`): Salesforce moved, then Zendesk, whose 27
  organizations are 27 of Salesforce's accounts by domain; the trial would join all 27 and
  make only the stand-in's own, and so did the move.
- **People.** Each person there is matched to a person here by email, then by name; one not
  here keeps their records under their name until they join, or is handed to someone here, on
  the map or after the move. A record with no owner there is the mover's.
- **What a trial makes.** A trial keeps no record. Starting it, as starting the move, makes in
  Setup the fields, choices and stages the mapping marks New, and they stay; the map lists them
  above the button.

## Seeding test accounts

`scripts/seed/` fills a Salesforce Developer Edition, a HubSpot account and a Zendesk trial
through their APIs with the history of the CRM's own sample company, Alderwood Kitchen Co.
(`scripts/seed/alderwood`: `engine/sample.go`'s world grown to a real small company's size,
dated around the day it runs, the same names every time):

- **Salesforce:** 40 accounts (restaurants, hotels, hospitals, schools, breweries, caterers
  and bakeries on the Front Range and in Wyoming), 120 contacts, 18 leads from the web, trade
  shows, referrals and the phone (three converted into their contacts), a price book of 12
  products, 60 opportunities in all ten stages of the default sales process ($2,400 to
  $118,000, closing over the last six months and the next four, 32 open, 20 won, 8 lost, each
  closed one with its reason) with contact roles, 26 of them with line items; 30 cases with their
  comments and mail; about 400 calls, mails, meetings, open tasks and notes; custom fields
  (an account's Tier, Kitchen size and Service plan, a deal's Closed Reason) and the
  validation rule. The Wyoming accounts belong to the org's other user.
- **HubSpot:** 28 companies (20 accounts and the companies of 8 leads), 68 contacts at their
  lifecycle stages, 35 deals across the default pipeline, 15 tickets, about 300 notes, calls,
  emails, meetings and tasks on their timelines, and the Tier and Kitchen size properties.
- **Zendesk:** 27 organizations, 40 of their people, 40 tickets imported with their requests,
  internal notes and replies (new to closed, every priority and type, tagged by equipment),
  three macros, and a help center category of five articles where the plan has one.

Each script takes its credentials from the environment and says which at its top, or borrows
the connection a CRM already pulls with (`-crm <its data folder>`, with the `CRM_SEAL_KEY` it
runs with), unsealed in memory and never shown. `-look` says what the system holds and its
pipeline, `-change` changes one deal or ticket to prove a pull of what changed, and `-clear`
removes what the seed made, the first version's records included. A run makes only what the
system lacks, so it can be run again. `TestThe*SeedMovesAcross` (`engine/seeders_test.go`)
runs each script against the pulls' stand-in of its system, then moves it into a CRM.

## Proven against a real org (December 9, 2026)

A Salesforce Developer Edition, its run-as user a System Administrator, seeded by
`scripts/seed/salesforce` and moved into a CRM with nothing in it, through the screens' own
API as its Admin would: the org's products first, then "Pull what changed" for the seeded
records, a trial, the move, the check, one change pulled again, and Undo.

| In Salesforce | There | Here |
|---|---|---|
| Accounts, two with the custom Tier (Gold, Silver), one with Zendesk Id 9003 | 3 | 3, Tier and Zendesk Id made in Setup and filled |
| Contacts | 3 | 3 |
| Leads, one converted into its contact | 2 | 1 lead; the converted one joined Dana Reyes, one person |
| Opportunities: Prospecting, Qualification, Proposal/Price Quote, Closed Won, Closed Lost | 5 | 5, each in its stage |
| Open pipeline | 106,334.73 | 106,334.73, by stage and to the cent |
| Won, lost | 9,000.00, 1,250.10 | the same; the lost one with the closed reason the map gave |
| Opportunity products (2 × 25,000.33, 1 × 4,999.99, the deal's amount 55,000.65) | 2 | 2 |
| Contact roles, cases, case comments, mails, events, files | 1 each | 1 each |
| Tasks: one done, one open owned by another user, one a mail's own | 3 | 3, done and open as there |
| Products, price books, price book entries | 17, 2, 34 | 17, 2 more, 34 |

Owners: the Admin handed the org owner's 14 records to a person here, and the other user's 5
(an account, a contact, two deals and a task) waited under their name, as the map says, until
they join. The check said "All 20 rows came across, as 19 records". Three values differ from
Salesforce, all here only: a deal's next step the CRM fills from its open task, and two line
items' position 0 where Salesforce has none. One account came only once the map named its
industry (Mining, which Salesforce's picklist doesn't list; the map now reads it).

Then one deal's next step changed in Salesforce, and the same deal's description here. "Pull
what changed" brought that one deal: it was updated, its new next step came across, its
description here stayed, and no count moved. Undo, the newest move first, removed the 72
records, 3 activities and the file; what the moves made in Setup (25 fields, 79 picklist
values) stayed, as the screen says, and so did the case's emptied conversation (Undo now takes
a conversation left on nothing with the record it was on).

Again on December 10, 2026, a whole pull of the same org into a CRM with nothing in it, products
and all: the map's three stages the CRM lacks and two case statuses each given one here, and the
lost deal's closed reason; "All 73 rows would come across, as 72 records", then "All 73 rows came
across, as 72 records. 3 values differ" (the same three as above), the open pipeline 106,334.73
on both sides, the converted lead one person with its contact, and the other user's five records
waiting under their name. Then a deal's next step changed in Salesforce and its description
here: the pull brought the next step and kept the description, the check listing it as kept.
Then its next step changed on both sides: the pull kept this one's, and the check listed both
fields as kept here.

## Proven against a real HubSpot account (December 9, 2026)

A free HubSpot account with a read-only service key, seeded by `scripts/seed/hubspot` and moved
into a CRM with nothing in it, through the screens' own API as its Admin would: the pull, the
map (the deal and ticket stages HubSpot has and the CRM hasn't each given one here), a trial,
the move and the check.

| In HubSpot | There | Here |
|---|---|---|
| Companies: two with the custom Tier (Gold, Silver), HubSpot's sample, and one HubSpot made of a contact's address | 4 | 4, Tier made in Setup and filled; the nameless one named by its domain |
| Contacts: one Customer, three at Lead (two HubSpot's samples), one Subscriber | 5 | 1 contact, 4 leads |
| Deals: Appointment Scheduled, Closed Won | 2 | 2, the open one in the stage the map gave it |
| Open pipeline | 12,000.25 | 12,000.25, to the cent |
| Won | 800.00 | 800.00 |
| A deal's contact | 1 | 1 contact role |
| Ticket on its company and contact, with its mail | 1 | 1 case, New, its mail its reply |
| Notes, calls, mails, meetings | 1, 3, 3, 2 | the same, each on its records, the samples' on their leads |
| Tasks (HubSpot's samples) | 2 | 2, Not Started, each to its lead |

Owners: no record there has one (the seed sets none, nor do HubSpot's samples), so none here
has one, and the account's one user, who owns nothing, waits unmatched. The check said "All 15
records came across. 2 values differ": both deals' forecast category, empty there, which the
CRM fills from the stage here.

The first pull stopped at once: its first call named an empty `after`. Before the move came
right, a contact's last name and lifecycle stage never came (the list named only 300 of its 410
properties), choices came as HubSpot's own values, six stock properties each filled a field
twice, a ticket's description and status and a task's title filled nothing, and the samples'
activities, on contacts that are leads here, were on nothing. "What a real account showed",
above, says how each is now.

Then one deal's description changed here, and its amount in HubSpot (12,000.25 to 12,500.75).
"Pull what changed" (search, then the associations in a batch, as the documents say) brought
the deal, its contact role and its company, whose totals HubSpot works out had changed with
it: nothing more. The deal stayed at 12,000.25 with its new description, the check listing the
amount as kept: a record changed here took only what it lacked. So a pull now takes each field
changed there and keeps each changed here (`loaded`, `SCHEMA.md`). This was proven from a fresh
move, since one record moved before it was kept only fills what it lacks until a whole pull.
Undo, the newest first, removed 0 records, then 13 with their 9 activities, keeping the deal
(changed here) and Bighorn Outfitters, which it points at; a whole pull and move brought the
rest again. Its description was changed here once more, and its amount in HubSpot to 13,000.50.
"Pull what changed" updated the one deal: its amount came, 13,000.50 in the open pipeline on
both sides to the cent, its description here stayed (the check lists it as kept), and no count
moved: 4 accounts, 1 contact, 4 leads, 2 opportunities, a contact role, a case, 2 tasks and 9
activities. Undo, the newest first, put the amount back (12,000.25, "restored 1") and then
removed the 13 records and 9 activities the whole pull made. What stays is what the first Undo
kept: the deal and its account, and what the moves made in Setup (the Tier field and the
choices they added). Undo left the ticket's emptied threads on the deal they were also on; it
now takes such a thread with its ticket.

