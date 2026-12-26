---
name: crm-migrate-zendesk
description: Move a company's support desk from Zendesk into llocal CRM: organizations as accounts, end users as contacts, tickets with public replies and internal notes as cases, ratings, tags, attachments, custom fields and help center articles. A Zendesk OAuth client is made by the agent in Admin Center and its secret moved into the CRM by copy and paste unread; then the mapping, accounts matched with another system's, a trial, the move, the check read back in plain words, macros, SLAs, views and triggers to rebuild, and the day of the switch. Use when asked to move, migrate, import or switch from Zendesk to llocal CRM.
license: MIT
metadata:
  crm-version: "0.12.1"
  checked: "2026-12-11"
---

# Move from Zendesk

Written for llocal CRM 0.12.1. First follow `crm-agent-setup` (at `<crm>/skills/crm-agent-setup`,
or `../crm-agent-setup/SKILL.md` beside this file): find your tools, check the CRM's version, and
keep its rules. Once the pull has started, every move takes the same road: `crm-agent-setup`'s
`references/moving.md`. `references/zendesk.md` has the click path, as last checked.

**Keys and secrets.** Wherever a key, a secret or a file that holds one moves, open the exact page at the vendor that holds it and the CRM page it goes into, side by side in two tabs, scrolled to the value and the box. The person only presses Copy and pastes: nothing to hunt for, and you never read it (`crm-agent-setup`, Secrets).

## Who must be there

- The CRM's Admin, signed in to the CRM.
- A Zendesk admin, signed in to Zendesk in the browser. The CRM reads Zendesk as the admin who
  makes the client, so it sees what they see.

## The road

Zendesk is retiring API tokens: since 2026-10-27 no account can make one, and every one stops
working on 2027-04-30. The CRM reads Zendesk through an **OAuth client** with the client
credentials grant, read only. An API token made before still works until then ("I have an API
token" on the CRM's page).

Tell the person the plan: "In Zendesk's Admin Center I'll add an OAuth client named llocal CRM,
which the CRM uses to read your Zendesk as you, and nothing more. Undo: delete the client."

1. **The CRM's form first.** Open it in a tab of its own: Setup's Import, **From Zendesk**
   (`<crm>/setup/import/from/zendesk`). Type the account's address (`acme.zendesk.com`, as the
   browser shows it) into Zendesk address: the form then offers **Open its OAuth clients**, the
   page of step 2. Zendesk shows the secret once, so this tab must be ready before it does.
2. **The client.** In another tab, open
   `https://<subdomain>.zendesk.com/admin/apps-integrations/apis/oauth-clients`. The first visit
   asks to tick that access is governed by the Zendesk Developer Terms, then Get started: a terms
   screen, so the person ticks it. If Zendesk's admin copilot panel opens over the page, close it.
   **Add OAuth client**:
   - Name `llocal CRM`; the Identifier fills itself from the name. A short Description. Company,
     Logo and Redirect URLs may stay empty.
   - Client kind: **Confidential** (it starts on Public). If the select doesn't take a click or
     the arrow keys, set the select's value.
   - Allowed scopes: **read**. Empty means every scope, and the client would not be read only.
   Save. The page stays on the form (its address still ends `/new`) and shows the secret, once,
   with a Copy button: "It won't be shown in full again after you click Save or leave this page".
3. **Into the CRM.** Say in one line what goes where: "In the Zendesk tab, Copy beside the
   secret, into Client secret in the CRM tab." Then the person moves it, or you press Copy and
   paste with the keyboard into Client secret (the one box with dots), never reading the secret
   or taking a picture of that tab; if you can't, ask the person. The Identifier isn't secret:
   type it into Client identifier. If the secret was lost, make a new one on the client's Edit
   page (Regenerate). **Connect and pull**. Check: the move's page shows "Reading what is there",
   then each object.

## Then: the one road

`references/moving.md` in `crm-agent-setup`, from its step 1. What is particular to Zendesk:

- **Tickets become cases**, their status matched to a status here (hold to On hold; one with no
  match red, with the nearest suggested), priority, type and tags kept; public comments become
  the replies the customer saw, internal ones notes; a good or bad rating comes with its comment.
- **Archived tickets come too.** Zendesk archives closed tickets with old dates and leaves them
  out of its own count; the pull page says so, like "36 (33 active, 3 archived)".
- **Zendesk's built-in fields** (named `standard::…`) are left out unless the person asks for one.
- **A person's name** is one field there: here it is parted at the first space.
- **Agents and admins** are matched to people here by email, then by full name; the map's People
  card shows each match and how, even when one person is here. Anyone unmatched is "Kept as
  <name>, until they join", or the person picks someone here to have their records; after the
  move, the check's "Whose records" can still hand them over.
- **Groups**: on llocal a ticket's group becomes the team of the same name, where llocal has one;
  teams are made at llocal. A CRM run by itself (`llocal-dev`, `llocal-serve`) has no teams: the
  group's tickets come with no team, and the group stays on To rebuild with its people.
- **Help center articles** become knowledge articles. Categories and sections stay behind.
- **Two systems into one**: moving Zendesk beside Salesforce or HubSpot, each organization that
  looks like an account already here (by an id one holds of the other, then domain, then name)
  shows under "Same accounts" while the mapping is looked over. Each pair starts as Same; press
  Another for one that isn't. Read each pair to the person before the trial (`import_matches`,
  `decide_match`): the trial and the move take each pair as it is then, so nothing is made twice.
  People are joined by email.
- **The trial makes fields.** Starting the trial (or the move) makes in Setup each field, choice
  and status the mapping marks New, and they stay, with or without a move, and after Undo. The
  page lists them above Start trial run: when it lists any, read them to the person and ask first.
- **To rebuild**: macros (drafted as saved replies), SLA policies (as response-time policies),
  views, triggers, automations and ticket forms. After the move, `crm-rebuild-automations`
  rebuilds each whole (a trigger's conditions and actions, a macro's every action), switched off,
  with business hours, reading with the client the move holds: do it before Finish.
- **Rate limits**: Zendesk's incremental exports allow 10 calls a minute, so the CRM spaces them;
  a large desk takes hours. Say so; it carries on by itself on llocal.
- **The day of the switch**: Pull what changed; then Zendesk's support address forwarded to the
  CRM's support mailbox (`crm-connect-google` or `crm-connect-microsoft` connect one) and Zendesk
  made read-only, both the person's choice (say what you'd change first); then **Finish**, which
  removes the secret from the CRM for good.

## End with its page

Give the person the move's page, `<crm>/setup/import/<its id>` (the `url` every tool of the move
answers), as a link, and open it in the browser you drive, if you drive one: its track, what came
across, what is left to look at, and Undo.

## Known failures

- **Connect says the client is refused**: the identifier or secret went in the wrong field, the
  client isn't Confidential, or the address isn't the account's `….zendesk.com`.
- **Fewer tickets than Zendesk shows**: the admin who made the client can't see them all.
- **An API token is refused after 2027-04-30**: Zendesk ended them; make an OAuth client.

## Undo

The move: "Undo the move" within 14 days (`references/moving.md`); the fields the mapping made
stay. In Zendesk: Admin Center, OAuth clients, the client, delete it (after saying so). "Finish"
already removed the CRM's copy, so a later pull needs a new secret (Regenerate).
