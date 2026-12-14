# Where each thing is read

From each vendor's developer and help pages, read on 2026-12-14 (the CRM's `docs/MOVING.md`,
"Rebuilding what didn't move", names each page). Not yet run against a real account: where a page
and a real account differ, the account wins, and this page is changed.

`read_old_system` takes the path below (with its query) and the move's id. It answers what the
system said, read with the move's own key, GET only, and only at these addresses.

## HubSpot

All at `https://api.hubapi.com`. 100 calls in 10 seconds on Free and Starter, 190 on Professional
and Enterprise, shared with the move's own pulls.

| What | Read it at | Scope | Which plans |
|---|---|---|---|
| Workflows | `/automation/v4/flows?limit=100` (then `&after=`), each whole at `/automation/v4/flows/<id>` (beta) | `automation` | Professional or Enterprise of any hub |
| Sequences | `/automation/v4/sequences/?limit=100&userId=<an owner's userId>`, each at `/automation/v4/sequences/<id>?userId=<it>` | `automation.sequences.read` | Sales or Service Hub, Professional or Enterprise |
| Sales email templates | `/automation/email-templates/2026-09/<id>` (`name`, `subject`, `body`) | not stated | not stated |
| Forms | `/marketing/v3/forms?limit=50`, each at `/marketing/v3/forms/<id>`: `fieldGroups`, `configuration`, `displayOptions`, `legalConsentOptions` | `forms` | every account |
| Reports and dashboards | Names only: `/analytics/reporting/2027-03-beta/reports` and `/dashboards` (beta) | `reporting.full.read` | custom reports: Professional or Enterprise |
| What they name | `/crm/properties/2026-09/<object>`, `/crm/pipelines/2026-09/<object>`, `/crm/owners/2026-09`, `/crm/lists/2026-09/<id>` | the move's | |

A workflow's JSON: `type` (`CONTACT_FLOW`, `PLATFORM_FLOW`), `objectTypeId` (`0-1` contacts, `0-2`
companies, `0-3` deals, `0-5` tickets), `isEnabled`, `enrollmentCriteria` (`shouldReEnroll`, its
filter branches), `startActionId`, and `actions`, each with `actionId`, `actionTypeId`, `fields`
and `connection` to the next. A sequence's email step carries only its template's id
(`emailPattern.templateId`); a task step its `subject` and `notes`.

Sequences and sales email templates are read only by an app a user installs, HubSpot's pages say;
a service key belongs to the account, so expect them refused, and read their screens.

**On the screens** (`https://app.hubspot.com`, the account signed in):

- Workflows: Automation, Workflows; open each. Its trigger card (enrollment triggers, re-enrollment),
  each action in order, each branch, and Settings (unenrollment, goals, when it may run).
- Sequences: Automation (or CRM), Sequences; open each. Each step: its kind, delay, template or
  task, and Settings (send window, business days, threading, unenroll on reply or meeting).
- Templates: the template a step names, opened from the step or from the templates library: its
  subject and body as written, tokens included.
- Reports: Reporting, Reports; open each, then Edit: its data sources, fields, filters and
  visualization (the custom report builder's four stages).
- Dashboards: Reporting, Dashboards; each one's reports, in order, and their sizes.
- Adding scopes to a service key: Development (or Settings, Integrations), Service Keys, the key,
  Edit, then Save changes?. HubSpot's page doesn't say whether the key's value changes: if
  `read_old_system` then says HubSpot didn't accept the key, move it again as `crm-migrate-hubspot`
  step 2 does.

## Salesforce

At the org's My Domain, through `/services/data/v66.0`. Each call counts against the org's daily
API allowance; the CRM waits when it is 90% used. The query paths take SOQL as `?q=`, spaces as `+`.

| What | Read it at |
|---|---|
| Flows and Process Builder | `tooling/query?q=SELECT+Id,MasterLabel,ProcessType,Status,VersionNumber+FROM+Flow+WHERE+Status='Active'`, then each one's `Metadata`, one flow a query: `tooling/query?q=SELECT+Metadata+FROM+Flow+WHERE+Id='<id>'` |
| Workflow rules | `tooling/query?q=SELECT+Id,Name,TableEnumOrId+FROM+WorkflowRule`, each one's `Metadata` the same way; their field updates and alerts in `WorkflowFieldUpdate` and `WorkflowAlert` |
| Validation rules | `tooling/query?q=SELECT+Id,ValidationName,Active,EntityDefinition.QualifiedApiName+FROM+ValidationRule`, each one's `Metadata` (its formula and message) the same way |
| Approval processes | `query?q=SELECT+Id,Name,TableEnumOrId,State+FROM+ProcessDefinition` and `ProcessNode` for its steps; who approves and what each answer does, on the screens |
| Email templates | `query?q=SELECT+Id,Name,Subject,Body,HtmlValue,TemplateType,UiType,FolderName+FROM+EmailTemplate` |
| Reports | `query?q=SELECT+Id,Name,FolderName+FROM+Report`, each at `analytics/reports/<id>/describe`: `reportMetadata`'s `detailColumns`, `groupingsDown`, `groupingsAcross`, `reportFilters`, `aggregates`, `chart` |
| Dashboards | `query?q=SELECT+Id,Title,FolderName+FROM+Dashboard`, each at `analytics/dashboards/<id>/describe`: its components, each with `reportId`, `title` and its visualization |
| List views | Listed on To rebuild already; `sobjects/<object>/listviews/<id>/describe` for one |
| Cadences | `query?q=SELECT+Id,Name,State+FROM+ActionCadence` and `ActionCadenceStep`, where Sales Engagement is licensed; else the screens |

Salesforce's pages refused an automated read on 2026-12-14; the paths above are as their search
excerpts give them and as the CRM's pull already asks (`ValidationRule`, `FlowDefinitionView`,
`ProcessDefinition`, `Report`, `Dashboard`).

**On the screens** (Setup, Quick Find): Flows, open in Flow Builder; Process Automation, Workflow
Rules; Approval Processes, each one's steps and actions; Web-to-Lead, Create Web-to-Lead Form, whose
HTML names each field; Sales Engagement, Cadences, each one's steps. On an edition without the API
(a move by Data Export) every one is read this way, and reports and dashboards from their tabs.

## Zendesk

At `https://<subdomain>.zendesk.com`. The move's OAuth client has the `read` scope, which reads
every one of these, as the admin who made it. Pages of up to 100 (`?page[size]=100`, then
`links.next`).

| What | Read it at | Which plans |
|---|---|---|
| Triggers | `/api/v2/triggers` (`conditions` `all` and `any`, each `field`, `operator`, `value`; `actions`, each `field`, `value`) and `/api/v2/trigger_categories` | every plan |
| Automations | `/api/v2/automations`, shaped as triggers, run hourly | every plan |
| Macros | `/api/v2/macros` (`actions`, `restriction`) | every plan |
| Views | `/api/v2/views` (`conditions`, and `execution`'s `columns`, `group`, `sort`) | every plan |
| SLA policies | `/api/v2/slas/policies` (`filter`, and `policy_metrics`: `priority`, `metric`, `target` in minutes, `business_hours`) | Support Professional, Suite Growth and up |
| Ticket forms | `/api/v2/ticket_forms` (`ticket_field_ids`, `end_user_visible`, conditions) with `/api/v2/ticket_fields` | Suite Growth and up, Support Enterprise |
| Groups | `/api/v2/groups` | every plan |
| Business hours | `/api/v2/business_hours/schedules` (`time_zone`, `intervals` in minutes from Sunday midnight) | admins only |

Each minute: Team 200 calls, Growth and Professional 400, Enterprise 700, shared with the move's
pulls.
