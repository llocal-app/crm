package app

import (
	"slices"
	"strings"

	base "github.com/llocal-app/crm/base/engine"

	"github.com/llocal-app/crm/base/i18n"
)

// place is somewhere "Search or go to" can take a person: an object's list, an app, a page
// of Setup, the Recycle Bin, or the people at llocal. Also are the other names it answers
// to: what the same thing is called where they came from.
type place struct {
	Kind   string   `json:"kind"` // object, page, app, setup, bin, home, people (at llocal) or person (a colleague, in Setup's People)
	Name   string   `json:"name"` // the object's, the app's or the page's
	Label  string   `json:"label"`
	Also   []string `json:"also,omitempty"`
	Within string   `json:"within,omitempty"` // "Setup", "Object Manager"
	Glyph  string   `json:"glyph,omitempty"`
	About  string   `json:"about,omitempty"`
	Says   string   `json:"says,omitempty"` // what the word typed is called or done by here, when that is not plain from the place's name
}

// elsewhere says, for a word from another desk or CRM, what does its job here, or that it is
// not here: one line, under the place the word leads to. The words stand in each place's Also.
var elsewhere = map[string]i18n.Msg{
	"Record Types":              i18n.T("launcher.sf.record_types", "Record types: a pipeline, with the fields a record on it shows, does this here"),
	"Page Layouts":              i18n.T("launcher.sf.page_layouts", "Page layouts: an object’s Sections are its one layout, for every role"),
	"Lightning Record Pages":    i18n.T("launcher.sf.page_layouts", "Page layouts: an object’s Sections are its one layout, for every role"),
	"Profiles":                  i18n.T("launcher.sf.profiles", "Profiles: a role’s column in Access is what its profile was"),
	"Permission Sets":           i18n.T("launcher.sf.permission_sets", "Permission sets: give the person a second role at llocal; roles add up"),
	"Permission Set Groups":     i18n.T("launcher.sf.permission_sets", "Permission sets: give the person a second role at llocal; roles add up"),
	"Login As":                  i18n.T("launcher.sf.login_as", "Log in as is not here: See it as, in Access, shows a record of their own and a colleague’s as a role is given it"),
	"View as User":              i18n.T("launcher.sf.login_as", "Log in as is not here: See it as, in Access, shows a record of their own and a colleague’s as a role is given it"),
	"Sharing Rules":             i18n.T("launcher.sf.sharing", "Sharing rules are not here: each cell of Access says whose records a role reaches, its own, its teams’ or everyone’s, to see or to change too"),
	"Field-Level Security":      i18n.T("launcher.sf.field_security", "Field-level security: a field’s panel in Object Manager sets which roles see and change it; Access shows what each role is kept from"),
	"Queues":                    i18n.T("launcher.sf.queues", "Queues: a team that can own records holds them until someone takes them; switch it on in Access, and the case queue shows one team’s"),
	"Skills-based routing":      i18n.T("launcher.routing.skills", "Skills-based routing: a case goes to someone who holds every skill it needs; Setup’s Skills makes them, and My skills on the queue lists what you can take"),
	"Routing attributes":        i18n.T("launcher.routing.attributes", "Routing attributes: skills, each a kind and its values; routing rules give them to cases"),
	"Routing rules":             i18n.T("launcher.routing.rules", "Routing rules: when a case needs which skills, under Setup’s Skills"),
	"Omnichannel routing":       i18n.T("launcher.routing.omni", "Omnichannel routing: a flow’s Assign gives cases out in turn or to whoever has fewest open, by skills, away and most open cases at once"),
	"Omni-Channel":              i18n.T("launcher.routing.omni", "Omnichannel routing: a flow’s Assign gives cases out in turn or to whoever has fewest open, by skills, away and most open cases at once"),
	"Capacity":                  i18n.T("launcher.routing.capacity", "Capacity: each person’s most open cases at once, on their page in Setup’s People"),
	"Accept":                    i18n.T("launcher.routing.accept", "Accept: Take, on a case nobody has yet, makes it yours at once"),
	"Take it":                   i18n.T("launcher.routing.accept", "Accept: Take, on a case nobody has yet, makes it yours at once"),
	"My skills":                 i18n.T("launcher.routing.my_skills", "My skills: the queue’s view of cases nobody has yet that need skills you hold"),
	"Territories":               i18n.T("launcher.sf.territories", "Territories are not here: teams, and a Manager’s teams, divide the records"),
	"Master-Detail":             i18n.T("launcher.sf.master_detail", "Master-detail: a field of the type Master-detail, a lookup deleted with what it points at"),
	"Master Detail":             i18n.T("launcher.sf.master_detail", "Master-detail: a field of the type Master-detail, a lookup deleted with what it points at"),
	"Roll-Up Summary":           i18n.T("launcher.sf.rollup", "Roll-up summary: a field of the type Roll-up"),
	"Global Value Sets":         i18n.T("launcher.sf.global_values", "Global value sets are not here yet: each picklist keeps its own values"),
	"Validation Rules":          i18n.T("launcher.sf.validation", "Validation rules: each object’s Rules, in Object Manager"),
	"Workflow Rules":            i18n.T("launcher.sf.workflow", "Workflow rules and Process Builder: both are Flows here"),
	"Process Builder":           i18n.T("launcher.sf.workflow", "Workflow rules and Process Builder: both are Flows here"),
	"Approval Processes":        i18n.T("launcher.sf.approvals", "Approval processes: every flow with an Ask step, listed together"),
	"Chatter":                   i18n.T("launcher.sf.chatter", "Chatter is not here as a feed: a note with an @mention on a record tells a colleague"),
	"Sandboxes":                 i18n.T("launcher.sf.sandbox", "Sandboxes are not here yet: export a bundle and load it into a CRM of your own to try changes first"),
	"Change Sets":               i18n.T("launcher.sf.sandbox", "Sandboxes are not here yet: export a bundle and load it into a CRM of your own to try changes first"),
	"Quotas":                    i18n.T("launcher.sf.quotas", "Quotas: each person’s, month by month, set from their row on the forecast"),
	"Quota":                     i18n.T("launcher.sf.quotas", "Quotas: each person’s, month by month, set from their row on the forecast"),
	"My team":                   i18n.T("launcher.sf.my_team", "My team: the forecast shows the people in the teams you manage; teams are kept at llocal"),
	"Forecast Categories":       i18n.T("launcher.sf.forecast_categories", "Forecast categories: each deal’s is put in place on the forecast; a stage’s own is set in Setup’s Pipelines"),
	"Report Types":              i18n.T("launcher.sf.report_types", "Report types: What is it about? on a new report picks the object, and one beside it"),
	"Dashboard folders":         i18n.T("launcher.sf.dashboard_folders", "Dashboard folders are not here as such: a dashboard is yours alone or everyone’s, chosen as it is made"),
	"List Email":                i18n.T("launcher.sf.list_email", "List email: a sequence mails each person put in it; a list view’s people can be put in one"),
	"Mass Email":                i18n.T("launcher.sf.list_email", "List email: a sequence mails each person put in it; a list view’s people can be put in one"),
	"Duplicate Rules":           i18n.T("launcher.sf.duplicate_rules", "Duplicate rules: Duplicates shows the ones on; an Admin changes them in Setup"),
	"Matching Rules":            i18n.T("launcher.sf.duplicate_rules", "Duplicate rules: Duplicates shows the ones on; an Admin changes them in Setup"),
	"Stalled deals":             i18n.T("launcher.sf.stalled", "Stalled deals: an open deal stalls after its stage’s days without activity, 14 unless set; Home counts yours"),
	"Login History":             i18n.T("launcher.sf.sign_in", "Sign-in is llocal’s, not the CRM’s: People says where it is kept"),
	"Session Settings":          i18n.T("launcher.sf.sign_in", "Sign-in is llocal’s, not the CRM’s: People says where it is kept"),
	"Password Policies":         i18n.T("launcher.sf.sign_in", "Sign-in is llocal’s, not the CRM’s: People says where it is kept"),
	"Login IP Ranges":           i18n.T("launcher.sf.sign_in", "Sign-in is llocal’s, not the CRM’s: People says where it is kept"),
	"Network Access":            i18n.T("launcher.sf.sign_in", "Sign-in is llocal’s, not the CRM’s: People says where it is kept"),
	"Single Sign-On":            i18n.T("launcher.sf.sign_in", "Sign-in is llocal’s, not the CRM’s: People says where it is kept"),
	"Custom Fiscal Years":       i18n.T("launcher.sf.fiscal", "Fiscal year: Company sets the month it starts; custom years like 4-4-5 are not here"),
	"Fiscal Year":               i18n.T("launcher.sf.fiscal", "Fiscal year: Company sets the month it starts; custom years like 4-4-5 are not here"),
	"Map Lead Fields":           i18n.T("launcher.sf.lead_map", "Map lead fields: a lead field’s panel says which field Convert copies it to"),
	"Lead Field Mapping":        i18n.T("launcher.sf.lead_map", "Map lead fields: a lead field’s panel says which field Convert copies it to"),
	"Duplicate Jobs":            i18n.T("launcher.sf.duplicate_jobs", "Duplicate jobs: a rule sweeps the records already here when it is made or changed, and what changed each night; what it finds waits in Duplicates"),
	"Macros":                    i18n.T("launcher.zd.macros", "Macros: saved replies, which also set the status, fields, a tag and who has the case"),
	"Tickets":                   i18n.T("launcher.zd.tickets", "Tickets: cases, worked from the queue"),
	"Views":                     i18n.T("launcher.zd.views", "Views: the queue’s tabs, Mine to Recently solved; views of your own are not here yet"),
	"SLA":                       i18n.T("launcher.zd.sla_case", "SLA: each case’s promised times, on the case and the queue; Setup’s Response times sets them"),
	"SLA Policies":              i18n.T("launcher.zd.sla", "SLA policies: Response times, drawn on every case and the queue"),
	"Satisfaction":              i18n.T("launcher.zd.satisfaction", "Satisfaction: each case’s rating, under its customer; a report of Cases by Satisfaction counts them"),
	"CSAT":                      i18n.T("launcher.zd.satisfaction", "Satisfaction: each case’s rating, under its customer; a report of Cases by Satisfaction counts them"),
	"Follow-up":                 i18n.T("launcher.zd.follow_up", "Follow-up: Follow-up case, on a solved case, makes a new one linked to it"),
	"Split":                     i18n.T("launcher.zd.split", "Split: on a case, the three dots on a customer’s message make a new case of it and what they wrote after"),
	"Split ticket":              i18n.T("launcher.zd.split", "Split: on a case, the three dots on a customer’s message make a new case of it and what they wrote after"),
	"Split case":                i18n.T("launcher.zd.split", "Split: on a case, the three dots on a customer’s message make a new case of it and what they wrote after"),
	"Side conversations":        i18n.T("launcher.zd.side", "Side conversations are not here: a note with an @mention asks a colleague"),
	"Suspended tickets":         i18n.T("launcher.zd.suspended", "Suspended tickets: Held mail, a tab of the queue"),
	"Triggers":                  i18n.T("launcher.zd.triggers", "Triggers and automations: both are Flows here"),
	"Automations":               i18n.T("launcher.zd.triggers", "Triggers and automations: both are Flows here"),
	"Keyboard shortcuts":        i18n.T("launcher.keys", "Keyboard shortcuts: ? lists them on the queue and on a case"),
	"Time tracking":             i18n.T("launcher.zd.time", "Time tracking is not here yet: a case keeps when it came in, was first answered and was solved"),
	"SLA policy":                i18n.T("launcher.zd.sla_policy", "SLA policy: a response time; a case’s countdown, pressed, names the one it runs under"),
	"Groups":                    i18n.T("launcher.zd.groups", "Groups: teams, which llocal keeps; a case’s team stands beside its owner, and the case queue shows one team’s"),
	"Organizations":             i18n.T("launcher.zd.organizations", "Organizations: accounts, each with its people and their cases"),
	"Pending":                   i18n.T("launcher.zd.pending", "Pending: a case waiting on its customer, its clocks paused; it stands last in each view of the queue"),
	"Snippets":                  i18n.T("launcher.hs.snippets", "Snippets: a template puts its words in a mail where you write; a line of its own is a short template"),
	"Workflows":                 i18n.T("launcher.hs.workflows", "Workflows: a sequence sends your own follow-ups; Flows, which an Admin makes in Setup, do the rest"),
	"Email tracking":            i18n.T("launcher.hs.tracking", "Open and click tracking are left out on purpose: nothing is added to mail you write, so it reads as yours"),
	"Open tracking":             i18n.T("launcher.hs.tracking", "Open and click tracking are left out on purpose: nothing is added to mail you write, so it reads as yours"),
	"Click tracking":            i18n.T("launcher.hs.tracking", "Open and click tracking are left out on purpose: nothing is added to mail you write, so it reads as yours"),
	"Unsubscribe":               i18n.T("launcher.hs.unsubscribe", "Unsubscribe: every sequence mail ends with the link; Email opt out on a person stops all of it"),
	"Deals board":               i18n.T("launcher.hs.board", "Deals board: Opportunities, then Board"),
	"Email Opt Out":             i18n.T("launcher.sf.opt_out", "Email Opt Out: on a lead or contact, its menu (the three dots) turns all mail to them off; its changes say who did it and when"),
	"Meetings link":             i18n.T("launcher.hs.meetings", "Meetings link: a booking page is the link you give, with your free times"),
	"Einstein Activity Capture": i18n.T("launcher.sf.activity_capture", "Einstein Activity Capture: mail, events and Zoom meetings with people outside the company land on their records by themselves; Setup’s rules leave out the rest"),
	"Never log":                 i18n.T("launcher.hs.never_log", "Never log: addresses and domains never captured, the company’s in Setup and your own in My mailbox"),
	"Integrations":              i18n.T("launcher.joined", "What the CRM is joined to: mail, Slack, Teams and Zoom, and what each posts"),
	"Slack":                     i18n.T("launcher.joined", "What the CRM is joined to: mail, Slack, Teams and Zoom, and what each posts"),
	"Microsoft Teams":           i18n.T("launcher.joined", "What the CRM is joined to: mail, Slack, Teams and Zoom, and what each posts"),
	"Zoom":                      i18n.T("launcher.joined", "What the CRM is joined to: mail, Slack, Teams and Zoom, and what each posts"),
	"Enrichment":                i18n.T("launcher.enrich", "Enrichment: your own AI agent fills in company data from public pages; Company data shows each run, with what it filled and from where"),
	"Data enrichment":           i18n.T("launcher.enrich", "Enrichment: your own AI agent fills in company data from public pages; Company data shows each run, with what it filled and from where"),
	"Enrich":                    i18n.T("launcher.enrich", "Enrichment: your own AI agent fills in company data from public pages; Company data shows each run, with what it filled and from where"),
	"Clearbit":                  i18n.T("launcher.enrich", "Enrichment: your own AI agent fills in company data from public pages; Company data shows each run, with what it filled and from where"),
	"Breeze Intelligence":       i18n.T("launcher.enrich", "Enrichment: your own AI agent fills in company data from public pages; Company data shows each run, with what it filled and from where"),
	"ZoomInfo":                  i18n.T("launcher.enrich", "Enrichment: your own AI agent fills in company data from public pages; Company data shows each run, with what it filled and from where"),
	"Data.com":                  i18n.T("launcher.enrich", "Enrichment: your own AI agent fills in company data from public pages; Company data shows each run, with what it filled and from where"),
	"Data agent":                i18n.T("launcher.enrich", "Enrichment: your own AI agent fills in company data from public pages; Company data shows each run, with what it filled and from where"),
	"Enrichment history":        i18n.T("launcher.enrich", "Enrichment: your own AI agent fills in company data from public pages; Company data shows each run, with what it filled and from where"),
	"Company insights":          i18n.T("launcher.enrich", "Enrichment: your own AI agent fills in company data from public pages; Company data shows each run, with what it filled and from where"),

	"Omnichannel routing for email": i18n.T("launcher.routing.mail", "Omnichannel routing for email: a support address’s Give out automatically, in Setup’s Support mail, hands each case its mail makes to someone in its team"),
	"Auto-assign":                   i18n.T("launcher.routing.mail", "Omnichannel routing for email: a support address’s Give out automatically, in Setup’s Support mail, hands each case its mail makes to someone in its team"),

	"Re-enrollment":      i18n.T("launcher.hs.reenroll", "Re-enrollment: a flow’s When says how often it runs for a record: each time, once, or once a day or a week"),
	"Unenroll":           i18n.T("launcher.hs.unenroll", "Unenrollment and goals: a flow’s Stop when ends a run once its record meets it"),
	"Unenrollment":       i18n.T("launcher.hs.unenroll", "Unenrollment and goals: a flow’s Stop when ends a run once its record meets it"),
	"Goals":              i18n.T("launcher.hs.unenroll", "Unenrollment and goals: a flow’s Stop when ends a run once its record meets it"),
	"Manual enrollment":  i18n.T("launcher.hs.manual", "Manual enrollment: Run a flow, in a record’s menu (the three dots) or on a list’s selection"),
	"Enroll in workflow": i18n.T("launcher.hs.manual", "Manual enrollment: Run a flow, in a record’s menu (the three dots) or on a list’s selection"),
	"Trigger on reply":   i18n.T("launcher.hs.activity", "A reply or a keyword: a flow can start when mail, a call, a meeting or a note is logged, saying any of its words"),
	"Keyword alerts":     i18n.T("launcher.hs.activity", "A reply or a keyword: a flow can start when mail, a call, a meeting or a note is logged, saying any of its words"),
	"Escalation":         i18n.T("launcher.escalation", "Escalation: a flow can start when a case’s promise warns or breaks; Escalate a breached case is ready-made"),
}

// enriching are the names company data enrichment goes by elsewhere.
var enriching = []string{"Enrichment", "Data enrichment", "Enrich", "Clearbit", "Breeze Intelligence", "ZoomInfo", "Data.com", "Company insights", "Data agent", "Enrichment history"}

var fixed = []place{
	{Kind: "home", Name: "home", Label: "Home", Also: []string{"Chatter", "Stalled deals"}},
	{Kind: "app", Name: "sales", Label: "Sales", Also: []string{"App Launcher"}},
	{Kind: "app", Name: "service", Label: "Service", Also: []string{"App Launcher"}},
	{Kind: "app", Name: "setup", Label: "Setup", Also: []string{"App Launcher"}},
	{Kind: "page", Name: "forecast", Label: "Forecast", Also: []string{"Forecasts", "Quotas", "Quota", "Collaborative Forecasts", "Forecast Categories", "My team"}},
	{Kind: "page", Name: "calendar", Label: "Calendar", Also: []string{"Activities"}},
	{Kind: "page", Name: "reports", Label: "Reports", Also: []string{"Report Builder", "Report Types", "Analytics", "Explore", "Insights", "Satisfaction", "CSAT"}},
	{Kind: "page", Name: "dashboards", Label: "Dashboards", Also: []string{"Dashboard Builder", "Dashboard folders", "Analytics", "Insights", "Charts"}},
	{Kind: "page", Name: "connections", Label: "My mailbox", Also: []string{"Email Integration", "Activity Capture", "Gmail", "Outlook", "Calendar Sync", "Connect my mailbox", "Email tracking", "Open tracking", "Click tracking", "Never log", "My other addresses"}},
	{Kind: "page", Name: "unfiled", Label: "From outside", Also: []string{"Not filed", "Held mail", "Activity Capture", "Email logging", "Unlogged email", "Suggested leads"}},
	// What the company is joined to, for everyone: an Admin finds it in Setup.
	{Kind: "page", Name: "joined", Label: "Connections", Also: []string{"Integrations", "Slack", "Microsoft Teams", "Zoom", "Connected Apps", "Apps"}},
	{Kind: "page", Name: "saved-replies", Label: "Saved replies", Also: []string{"Macros", "Canned responses", "Quick Text"}},
	{Kind: "page", Name: "o/case", Label: "Keyboard shortcuts", Also: []string{"Shortcuts", "Hotkeys", "Keyboard shortcuts"}},
	{Kind: "page", Name: "prospecting", Label: "Prospecting", Also: []string{"Prospecting agent", "Breeze", "Breeze Prospecting Agent", "Agentforce SDR", "Agentforce Sales Development", "AI SDR", "SDR agent", "Sales agent", "Outreach", "Buying signals", "Intent signals"}},
	{Kind: "page", Name: "templates", Label: "Templates", Also: []string{"Email Templates", "Classic Email Templates", "Lightning Email Templates", "Snippets"}},
	{Kind: "page", Name: "sequences", Label: "Sequences", Also: []string{"Cadences", "Sales Engagement", "Sales Cadences", "Drip", "List Email", "Mass Email", "Workflows", "Unsubscribe"}},
	{Kind: "page", Name: "booking", Label: "Booking pages", Also: []string{"Scheduler", "Meetings", "Meeting links", "Inbound scheduling", "Meetings link"}},
	{Kind: "page", Name: "company-data", Label: "Company data", Also: enriching},
	{Kind: "page", Name: "duplicates", Label: "Duplicates", Also: []string{"Duplicate Record Sets", "Possible duplicates", "Merge records", "Dedupe", "Duplicate Rules", "Matching Rules"}},
	{Kind: "bin", Name: "bin", Label: "Recycle Bin"},
	{Kind: "setup", Name: "people", Label: "People", Within: "Setup", Also: []string{"Users", "User Management", "Active Users", "Login History", "Session Settings", "Password Policies", "Login IP Ranges", "Network Access", "Single Sign-On", "Capacity", "Presence Configurations"}},
	{Kind: "people", Name: "people", Label: "People at llocal", Also: []string{"Users", "Invite", "Roles", "Queues", "Groups", "Public Groups"}},
	{Kind: "setup", Name: "objects", Label: "Object Manager", Within: "Setup", Also: []string{"Custom Objects", "Objects", "Schema Builder"}},
	{Kind: "setup", Name: "fields", Label: "Fields", Within: "Object Manager", Also: []string{"Fields & Relationships", "Custom Fields", "Picklist Value Sets", "Field Dependencies", "Set History Tracking", "Master-Detail", "Master Detail", "Roll-Up Summary", "Global Value Sets", "Map Lead Fields", "Lead Field Mapping"}},
	{Kind: "setup", Name: "sections", Label: "Sections", Within: "Object Manager", Also: []string{"Page Layouts", "Lightning Record Pages", "Record Page"}},
	{Kind: "setup", Name: "columns", Label: "Columns", Within: "Object Manager", Also: []string{"Compact Layouts", "Search Layouts", "List view columns"}},
	{Kind: "setup", Name: "rules", Label: "Rules", Within: "Object Manager", Also: []string{"Validation Rules"}},
	{Kind: "setup", Name: "access", Label: "Access", Within: "Setup", Also: []string{"Profiles", "Permission Sets", "Permission Set Groups", "User permissions", "Sharing Rules", "Role Hierarchy", "Org-wide defaults", "Login As", "View as User", "Field-Level Security", "Queues", "Territories"}},
	{Kind: "setup", Name: "flows", Label: "Flows", Within: "Setup", Also: []string{"Flow Builder", "Process Builder", "Workflow Rules", "Assignment Rules", "Auto-Response Rules", "Escalation Rules", "Automation", "Automations", "Triggers", "Workflows",
		"Re-enrollment", "Unenroll", "Unenrollment", "Goals", "Manual enrollment", "Enroll in workflow", "Trigger on reply", "Keyword alerts", "Escalation"}},
	{Kind: "setup", Name: "approvals", Label: "Approvals", Within: "Flows", Also: []string{"Approval Processes", "Approvals"}},
	{Kind: "setup", Name: "work", Label: "Work", Within: "Flows", Also: []string{"Scheduled Jobs", "Apex Jobs", "Background Jobs", "Paused Flow Interviews"}},
	{Kind: "setup", Name: "api", Label: "Addresses to call", Within: "API and webhooks", Also: []string{"Webhooks", "Outbound Messages", "Named Credentials", "Remote Site Settings", "Webhook subscriptions", "Outbound webhooks"}},
	{Kind: "setup", Name: "api/in", Label: "Addresses that take data in", Within: "API and webhooks", Also: []string{"Inbound webhooks", "Webhooks in", "Catch hook", "Zapier", "Make", "n8n", "Web-to-anything"}},
	{Kind: "setup", Name: "api/keys", Label: "Keys for machines", Within: "API and webhooks", Also: []string{"API", "API keys", "API tokens", "Private apps", "Integration users", "Access tokens", "OpenAPI", "REST API"}},
	{Kind: "setup", Name: "pipelines", Label: "Pipelines", Within: "Setup", Also: []string{"Record Types", "Sales Processes", "Support Processes", "Path", "Forecast Categories"}},
	{Kind: "setup", Name: "agent", Label: "Bring your agent", Within: "Setup", Also: []string{"Setup Assistant", "Guidance Center", "Onboarding", "Getting started", "AI agent", "Skills", "Checklist", "Migration Assistant"}},
	{Kind: "setup", Name: "connections", Label: "Connections", Within: "Setup", Also: []string{"Connected Apps", "Email Integration", "Google Workspace", "Microsoft 365", "Auth. Providers", "Slack", "Microsoft Teams", "Zoom", "Integrations"}},
	{Kind: "setup", Name: "alerts", Label: "Alert log", Within: "Connections", Also: []string{"Slack alerts", "Alert history", "Notification log", "Slack log", "Sent alerts"}},
	{Kind: "setup", Name: "capture", Label: "Activity capture", Within: "Setup", Also: []string{"Einstein Activity Capture", "Activity Capture", "Email logging", "Never log", "Excluded domains", "Excluded addresses", "Internal email", "Log email"}},
	{Kind: "setup", Name: "company", Label: "Company", Within: "Setup", Also: []string{"Company Information", "Currency", "Time Zone", "Fiscal Year", "Custom Fiscal Years"}},
	{Kind: "setup", Name: "storage", Label: "Storage", Within: "Setup", Also: []string{"Storage Usage", "Data Storage", "File Storage"}},
	{Kind: "setup", Name: "audit", Label: "Audit trail", Within: "Setup", Also: []string{"View Setup Audit Trail", "Setup Audit Trail"}},
	{Kind: "setup", Name: "prospecting", Label: "Prospecting", Within: "Setup", Also: []string{"Playbook", "Prospecting playbook", "Prospecting agent", "Seller profile", "Brand voice", "Value proposition"}},
	{Kind: "setup", Name: "scoring", Label: "Lead scoring", Within: "Setup", Also: []string{"Einstein Lead Scoring", "Lead Score"}},
	{Kind: "setup", Name: "duplicates", Label: "Duplicate rules", Within: "Setup", Also: []string{"Matching Rules", "Duplicate Management", "Duplicate Jobs"}},
	{Kind: "setup", Name: "forms", Label: "Forms", Within: "Setup", Also: []string{"Web-to-Lead", "Web-to-Case", "Web Forms"}},
	{Kind: "setup", Name: "promises", Label: "Response times", Within: "Setup", Also: []string{"SLA Policies", "SLA policy", "Entitlements", "Milestones", "Service Level Agreements"}},
	{Kind: "setup", Name: "hours", Label: "Business hours", Within: "Setup", Also: []string{"Business Hours", "Schedules", "Schedule", "Multiple schedules", "Holidays", "Time zones", "Time zone", "Working hours", "Hours of operation", "Opening hours"}},
	{Kind: "setup", Name: "skills", Label: "Skills", Within: "Setup", Also: []string{"Skills-based routing", "Routing attributes", "Routing rules", "Omnichannel routing", "Omni-Channel", "Skill Types", "Routing Configurations", "Service Resources"}},
	{Kind: "setup", Name: "mail", Label: "Support mail", Within: "Setup", Also: []string{"Email-to-Case", "Support Addresses", "Mailboxes", "Suspended Tickets", "Omnichannel routing for email", "Auto-assign"}},
	{Kind: "setup", Name: "import", Label: "Import", Within: "Setup", Also: []string{"Data Import Wizard", "Data Loader", "Import Wizard", "Mass Import", "Migration", "Migrate", "Move from Salesforce"}},
	{Kind: "setup", Name: "export", Label: "Export", Within: "Setup", Also: []string{"Data Export", "Export Backup Data", "Weekly Export", "Backup", "Sandboxes", "Change Sets"}},
	{Kind: "setup", Name: "bin", Label: "Recycle Bin", Within: "Setup", Also: []string{"Deleted Fields", "Deleted Objects", "Removed"}},
	{Kind: "setup", Name: "about", Label: "About", Within: "Setup", Also: []string{"Version", "Release"}},
}

var abouts = map[string]struct {
	glyph string
	line  i18n.Msg
}{
	"home":         {"home", i18n.T("launcher.about.home", "Your day")},
	"sales":        {"crm", i18n.T("launcher.about.sales", "Leads, accounts and opportunities")},
	"service":      {"crm", i18n.T("launcher.about.service", "Cases and customers")},
	"setup":        {"setup", i18n.T("launcher.about.setup", "Make the CRM yours")},
	"bin":          {"bin", i18n.T("launcher.about.bin", "What was deleted, to restore")},
	"at llocal":    {"people", i18n.T("launcher.about.people", "Add people and give them roles")},
	"people":       {"people", i18n.T("launcher.about.people_setup", "Who may open the CRM, and what each may do")},
	"person":       {"person", i18n.T("launcher.about.person", "What they may do, and why")},
	"objects":      {"objects", i18n.T("launcher.about.objects", "Every object and its fields")},
	"fields":       {"objects", i18n.T("launcher.about.fields", "Object Manager · what a record holds")},
	"sections":     {"objects", i18n.T("launcher.about.sections", "Object Manager · how a record is laid out")},
	"columns":      {"columns", i18n.T("launcher.about.columns", "Object Manager · what a list shows")},
	"rules":        {"rules", i18n.T("launcher.about.rules", "Object Manager · stop a save that breaks a rule")},
	"access":       {"access", i18n.T("launcher.about.access", "What each role may do")},
	"flows":        {"flow", i18n.T("launcher.about.flows", "What the CRM does by itself")},
	"pipelines":    {"adjust", i18n.T("launcher.about.pipelines", "What each stage needs")},
	"forecast":     {"chart-bars", i18n.T("launcher.about.forecast", "Won and committed against the quota")},
	"calendar":     {"calendar", i18n.T("launcher.about.calendar", "Your day, week and month")},
	"joined":       {"chat", i18n.T("launcher.about.joined", "Mail, Slack, Teams and Zoom, and who sets them up")},
	"company":      {"company", i18n.T("launcher.about.company", "Name, currency, time zone and hours")},
	"hours":        {"date", i18n.T("launcher.about.hours", "Each team’s hours and holidays, in its own time zone")},
	"storage":      {"doc", i18n.T("launcher.about.storage", "How much room is used")},
	"audit":        {"history", i18n.T("launcher.about.audit", "Who changed which setting, and when")},
	"scoring":      {"chart-bars", i18n.T("launcher.about.scoring", "Points that rank your leads")},
	"forms":        {"web", i18n.T("launcher.about.forms", "A form on your site that makes leads")},
	"import":       {"records", i18n.T("launcher.about.import", "Bring records in from another system or a sheet")},
	"export":       {"export", i18n.T("launcher.about.export", "Everything, as a bundle or CSV files")},
	"about":        {"info", i18n.T("launcher.about.about", "This CRM and its version")},
	"company-data": {"agent", i18n.T("launcher.about.company_data", "What your agent filled in, run by run")},
}

func (p *place) describe(lang string) {
	key := p.Name
	switch p.Kind {
	case "object":
		return
	case "people":
		key = "at llocal"
	case "person":
		key = "person"
	}
	if known, ok := abouts[key]; ok {
		p.Glyph, p.About = known.glyph, known.line.In(lang)
	}
}

// pageOf is the object a page reads: who may not read it has no such page. Reports and
// dashboards read whatever their person may.
var pageOf = map[string]string{"prospecting": "lead", "forecast": "opportunity", "calendar": "event", "saved-replies": "case", "o/case": "case", "company-data": "account"}

// places are the places a person may go whose name, or one of whose other names, has a word
// that starts with what they typed: the objects they may read first, then the fixed ones.
// Setup's pages are an Admin's.
func places(c *base.Catalog, typed string, admin bool, lang string) []place {
	typed = strings.ToLower(strings.TrimSpace(typed))
	found := []place{}
	if typed == "" {
		return found
	}
	starts := func(name string) bool {
		name = strings.ToLower(name)
		for at := 0; at >= 0 && at < len(name); {
			if strings.HasPrefix(name[at:], typed) {
				return true
			}
			next := strings.IndexAny(name[at:], " -&")
			if next < 0 {
				break
			}
			at += next + 1
		}
		return false
	}
	all, reads := []place{}, map[string]bool{}
	for _, o := range c.Objects {
		reads[o.Name] = true
		if o.Name == "article" {
			// Articles are known by where they are kept.
			all = append(all, place{Kind: "object", Name: o.Name, Label: "Knowledge", Also: []string{o.Plural, o.Label, "Help Center"}})
		} else if o.Kind == "record" {
			also := []string{o.Label}
			if o.Name == "opportunity" {
				also = append(also, "Deals", "Deals board")
			}
			if o.Name == "case" {
				// The desk, by the names its agents bring from other desks.
				also = append(also, "Tickets", "Queue", "Queues", "Views", "SLA", "Suspended tickets", "Follow-up", "Split", "Split ticket", "Split case", "Side conversations", "Time tracking", "Pending", "Accept", "Take it", "My skills")
				if !admin {
					// Setup's places are an Admin's: an agent's words for them lead to the desk, which says where they are.
					also = append(also, "SLA policy", "Triggers", "Automations", "Skills-based routing", "Routing attributes", "Omnichannel routing", "Omni-Channel", "Capacity")
				}
			}
			if o.Name == "account" {
				also = append(also, "Organizations")
			}
			if o.Name == "lead" || o.Name == "contact" {
				also = append(also, "Email Opt Out")
			}
			all = append(all, place{Kind: "object", Name: o.Name, Label: o.Plural, Also: also})
		}
	}
	// A place found only by another product's name for enrichment comes after the rest: "zoom"
	// is Zoom before it is ZoomInfo.
	var later []place
	for _, p := range append(all, fixed...) {
		var also []string
		says := ""
		for _, other := range p.Also {
			// An Admin's Workflows are Flows; anyone else's, the follow-ups a sequence sends.
			if admin && p.Name == "sequences" && other == "Workflows" {
				continue
			}
			if starts(other) {
				also = append(also, other)
				if m, ok := elsewhere[other]; ok && says == "" {
					says = m.In(lang)
				}
			}
		}
		if (starts(p.Label) || len(also) > 0) && (admin || p.Kind != "setup" && p.Name != "setup") && !(admin && p.Name == "joined") && (p.Kind != "page" || pageOf[p.Name] == "" || reads[pageOf[p.Name]]) {
			only := !starts(p.Label) && !slices.ContainsFunc(also, func(w string) bool { return !slices.Contains(enriching, w) })
			if p.Also, p.Says = also, says; p.Kind == "object" {
				p.Also = nil
			}
			if only {
				later = append(later, p)
			} else {
				found = append(found, p)
			}
		}
	}
	return append(found, later...)
}
