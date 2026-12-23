---
name: crm-migrate-hubspot
description: Move a company from HubSpot into llocal CRM: companies, contacts (leads or contacts by lifecycle stage), deals and tickets with their pipelines, products, line items, quotes, notes, calls, mail, meetings, tasks, custom objects and properties. A HubSpot service key is made by the agent in the person's browser and moved into the CRM by copy and paste unread; then the mapping, a trial, the move, the check read back in plain words, what to rebuild, and the day of the switch. Use when asked to move, migrate, import or switch from HubSpot to llocal CRM.
license: MIT
metadata:
  crm-version: "0.11.0"
  checked: "2026-12-11"
---

# Move from HubSpot

Written for llocal CRM 0.11.0. First follow `crm-agent-setup` (at `<crm>/skills/crm-agent-setup`,
or `../crm-agent-setup/SKILL.md` beside this file): find your tools, check the CRM's version, and
keep its rules. Once the pull has started, every move takes the same road: `crm-agent-setup`'s
`references/moving.md`. `references/hubspot.md` has the click path and the scopes, as run for real
on 2026-12-11.

**Keys and secrets.** Wherever a key, a secret or a file that holds one moves, open the exact page at the vendor that holds it and the CRM page it goes into, side by side in two tabs, scrolled to the value and the box. The person only presses Copy and pastes: nothing to hunt for, and you never read it (`crm-agent-setup`, Secrets).

## Who must be there

- The CRM's Admin, signed in to the CRM.
- A HubSpot user who may make service keys and can read everything to move (a super admin is
  surest; a key gets only scopes its maker holds), signed in to HubSpot in the browser.

## The road

HubSpot stopped new private apps on 2026-10-26. An account's own integration is now a **service
key** (in public beta since 2026-02-10): not tied to a user, and it doesn't expire by itself. A
private app made before still works: its token goes in the same box.

Tell the person the plan: "In HubSpot I'll make a service key named llocal CRM that can only
read: contacts, companies, deals, tickets, owners, products, line items, quotes, lists, files, the
objects' properties and sales email, and, for rebuilding them here afterwards, workflows and forms.
Undo: delete the key."

1. **The key.** Open `https://app.hubspot.com/service-keys/<hub id>` (in HubSpot's menus:
   Development, Keys, Service Keys). The host's region part may differ (`app-na2`, `app-eu1`):
   read it, and the hub id (the number after the host), from the address bar of any HubSpot page.
   Create a key (`…/service-keys/<hub id>/create`) named `llocal CRM`; if HubSpot says the name
   "must be unique to this account", name it `llocal CRM 2`. Tick each read scope in
   `references/hubspot.md`; the picker's "Find a scope" box finds each. Create, and confirm
   HubSpot's "Are you sure you want to create this service key?". HubSpot shows the key: a secret.
   Check: Service Keys lists it. If Service Keys isn't there, the account's plan or HubSpot's beta
   doesn't offer it: ask whether they have a legacy private app, and use its access token instead
   (Settings, Integrations, Private Apps or Legacy apps, the app, Auth).
2. **The key, into the CRM.** Open the CRM's form in a tab of its own: Setup's Import, **From
   HubSpot** (`<crm>/setup/import/from/hubspot`). Leave HubSpot's tab on the new key's page,
   scrolled to the key, and say in one line what goes where: "In the HubSpot tab, Copy beside the
   key (not Show), into Service key in the CRM tab." Then the person moves it, or you press Copy
   and paste with the keyboard into the box (it shows dots), never reading the key or taking a
   picture of that tab; if you can't, ask the person. **Connect and pull**. Check: the move's page
   shows "Reading what is there", then each object coming in.

## Then: the one road

`references/moving.md` in `crm-agent-setup`, from its step 1. What is particular to HubSpot:

- **Lead or contact** is decided by lifecycle stage: before Opportunity a lead, at Opportunity or
  later a contact. The CRM reads the stage's values from the account itself, and the check says
  how many came as each.
- **Deal stages**: each stage there is matched by name; one with no match is red with the nearest
  stage here suggested (by probability and order): use it, pick another, or make it a new stage
  here. **Ticket pipelines** map onto the case's Status.
- **Owners** are matched to people here by email, then by full name; the map's People card shows
  each match and how, even when one person is here. Anyone unmatched is "Kept as <name>, until
  they join", or the person picks someone here to have their records; after the move, the
  check's "Whose records" can still hand them over.
- **Associations** become lookups: a contact on its company's account, a deal on its account,
  a deal's contacts its contact roles, a task to its contact or lead and about its deal, ticket
  or company, and a note, call, mail or meeting on each record it was on, a lead's included.
- **Choices** come by the labels people see there ("Computer Software", not `COMPUTER_SOFTWARE`).
- **Products** come only if the key has `crm.objects.products.read`; without it they are left out.
- **HubSpot's own sample records** (two contacts marked "Sample Contact", the company HubSpot,
  and their calls, mail, meetings and tasks) are records like any other: they come unless the
  person deletes them in HubSpot first. Ask before the pull.
- **Files** on notes, mail, calls and meetings come up to what Company lets a file be, 250 MB unless changed; larger ones are listed on
  the check by name.
- **Another system already here**: accounts that look like ones it brought show as "Same
  accounts" while the mapping is looked over. Read each pair to the person before the trial
  (`import_matches`, `decide_match`; `references/moving.md`, "Two systems into one").
- **The trial makes fields.** Starting the trial (or the move) makes in Setup each property,
  choice and stage the mapping marks New, and they stay, with or without a move, and after Undo.
  The page lists them above Start trial run: when it lists any, read them to the person and ask
  first.
- **The check** counts only real differences: a value the CRM fills itself where HubSpot had none
  (Forecast Category, worked out from the deal's stage) isn't one.
- **To rebuild**: lists come as views, when the account has lists and the key has
  `crm.lists.read`. Workflows, sequences with their email templates, forms, reports and
  dashboards are rebuilt after the move by `crm-rebuild-automations`, switched off, with the key
  the move holds: do it before Finish. Marketing mail stays behind.
- **Rate limits**: the CRM keeps under HubSpot's per-ten-seconds limit and waits out a 429 by
  itself. A large account takes a while: say so.
- **The day of the switch**: Pull what changed, then HubSpot made read-only (the person's choice
  of how; say what you'd change first), then **Finish**, which removes the key from the CRM for good.

## End with its page

Give the person the move's page, `<crm>/setup/import/<its id>` (the `url` every tool of the move
answers), as a link, and open it in the browser you drive, if you drive one: its track, what came
across, what is left to look at, and Undo.

## Known failures

- **Connect says the key is refused**: it was pasted with a space, or it is another kind of
  token. Copy it again.
- **An object comes in empty, or the check says it couldn't read one**: the key lacks that scope
  (products: `crm.objects.products.read`). Add it to the key's scopes at HubSpot and confirm
  "Save changes?", then **Pull what changed**.
- **Custom objects don't come**: their scope is Enterprise's; on other plans there are none.

## Undo

The move: "Undo the move" within 14 days (`references/moving.md`); the properties the mapping made
stay. At HubSpot: Service Keys, the key, delete it (after saying so). "Finish" already removed the
CRM's copy, so a later pull needs a key again.
