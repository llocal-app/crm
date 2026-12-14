# HubSpot: the click path and the scopes

From HubSpot's developer pages read on 2026-12-06 (the CRM's `docs/MOVING.md`, "HubSpot", names each
page). Run by an agent against a real account on 2026-12-11 (a free account): the click path and
scopes below are as that run found them.

## Where

- Service keys: `https://app.hubspot.com/service-keys/<hub id>`, and a new one at
  `…/service-keys/<hub id>/create`. The host's region part may differ (`app-na2.hubspot.com`,
  `app-eu1.hubspot.com`): read it, and the hub id, from the address bar. Settings, Integrations,
  Service Keys opens the same page, under Development, Keys, Service Keys. In public beta since
  2026-02-10; HubSpot's pages don't say which plans have it.
- A key's name must be unique in the account: where `llocal CRM` is taken, `llocal CRM 2`.
- Create asks a second time, "Are you sure you want to create this service key?". Changing a
  key's scopes later asks "Save changes?".
- A legacy private app's token: Settings, Integrations, Private Apps (or Legacy apps), the app,
  Auth, its access token.

## The scopes to tick, all read

The picker is a long list in groups, with a "Find a scope" box.

- `crm.objects.contacts.read`, `crm.objects.companies.read`, `crm.objects.deals.read`,
  `crm.objects.tickets.read`, `crm.objects.owners.read`, `crm.objects.products.read`,
  `crm.objects.line_items.read`, `crm.objects.quotes.read`
- `crm.schemas.contacts.read`, `crm.schemas.companies.read`, `crm.schemas.deals.read`, and
  `crm.schemas.tickets.read` where the picker offers it
- `crm.objects.custom.read` (Enterprise)
- `crm.lists.read`
- `sales-email-read`, in the "Other" group, which starts folded
- `files.read`, in the "Files" group, for the files on notes and mail
- `automation` (workflows, on Professional and Enterprise) and `forms`, where the picker offers them:
  the move doesn't use them, `crm-rebuild-automations` reads with them afterwards

Notes, calls, meetings and tasks need no scope of their own: they came with the contacts' scope.
The free account offered no `crm.objects.emails.*` scope. Without `crm.objects.products.read`,
products are left out.

## What the run found

- Contacts split by lifecycle stage: 60 contacts and 8 leads.
- Ticket pipelines' stages map onto the case's Status; deal stages onto stages here.
- Forecast Category, empty in HubSpot, is worked out here from the deal's stage.
- Lists come as views on To rebuild only where the account has lists and the key has
  `crm.lists.read`.
- HubSpot refuses a contact email at a reserved domain (`.example`) as `INVALID_EMAIL`; it
  matters only to test data.

## What the CRM calls

All at `https://api.hubapi.com`, with paths dated `2026-09`; files' bodies from HubSpot's file
hosts, fetched without the key. The CRM's `docs/MOVING.md` has every call and limit.
