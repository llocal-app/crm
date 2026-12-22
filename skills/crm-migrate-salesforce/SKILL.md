---
name: crm-migrate-salesforce
description: Move a company from Salesforce into llocal CRM: accounts, contacts, leads, opportunities with products and contact roles, quotes, campaigns, cases with comments and mail, tasks, events, notes, files, custom objects and fields. Either by the API (an External Client App with the client credentials flow, made by the agent in Salesforce Setup, one emailed code the person enters) or, on editions without the API, from Salesforce's own Data Export zip; then the mapping, a trial, the move, the check read back in plain words, what to rebuild, and the day of the switch. Use when asked to move, migrate, import or switch from Salesforce to llocal CRM.
license: MIT
metadata:
  crm-version: "0.10.0"
  checked: "2026-12-11"
---

# Move from Salesforce

Written for llocal CRM 0.10.0. First follow `crm-agent-setup` (at `<crm>/skills/crm-agent-setup`,
or `../crm-agent-setup/SKILL.md` beside this file): find your tools, check the CRM's version, and
keep its rules. Once the pull or the file has started, every move takes the same road:
`crm-agent-setup`'s `references/moving.md`. `references/salesforce-setup.md` is the click path as
done for real on 2026-12-08 and 2026-12-11; `references/data-export.md` is the road without the API.

**Keys and secrets.** Wherever a key, a secret or a file that holds one moves, open the exact page at the vendor that holds it and the CRM page it goes into, side by side in two tabs, scrolled to the value and the box. The person only presses Copy and pastes: nothing to hunt for, and you never read it (`crm-agent-setup`, Secrets).

## Who must be there

- The CRM's Admin, signed in to the CRM.
- A Salesforce System Administrator, signed in to Salesforce in the browser, who can read the
  mail Salesforce sends to their Salesforce user's email address.

## Which road

Read it from the org itself: Setup, Company Information, **Organization Edition**.

- **Enterprise, Unlimited, Performance or Developer Edition**: by the API (below). It pulls
  everything, including files, and "Pull what changed" keeps it up to date until the switch.
- **Professional**: by the API only with Salesforce's Web Services API add-on. Ask the person;
  if they don't know, try the API road: the CRM's Connect says so if the org refuses.
- **Essentials, Starter, or any org without the API**: Salesforce's own Data Export, a zip of CSV
  files (`references/data-export.md`).

## By the API

The CRM authorises with the client credentials flow of an External Client App that the admin
makes in their own org, acting as a run-as user they name. Salesforce stopped new connected apps
in Spring '26; this is what replaces them.

Tell the person the plan: "In your Salesforce Setup I'll make an External Client App named llocal
CRM, local to your org, that reads data through the API as <run-as user>. Before it shows its key,
Salesforce emails a code to your Salesforce user's address, <that address>, which may not be the
mailbox you usually read: you'll enter that code. Undo: delete the app."

1. **The org's address.** Setup, My Domain: **Current My Domain URL**. The CRM wants the host that
   ends `.my.salesforce.com` (like `acme.my.salesforce.com`, or `….develop.my.salesforce.com` on a
   Developer Edition); never the `lightning.force.com` or `my.salesforce-setup.com` host the
   browser may be on. Read it from the page; don't build it.
2. **The run-as user.** A System Administrator who can see everything to move: by default the
   person, else whom they name; never the "Integration" user. Read its **Username** (not always an
   email address) from the user's record: Setup, Users, Users, their name, the Username field.
   The lists of users may give no text an agent can read; the record does. Its Email field is
   where the code will go.
3. **The app.** Setup (`https://<my domain>/lightning/setup/SetupOneHome/home`), Quick Find
   "External Client App Manager". Once it opens, note its address from the address bar and come
   back by it. An app already there may be reused if it is Local, has the client credentials flow
   on with a run-as user (its Policies tab), and the person agrees: go to step 5. Else **New
   External Client App**. (On a fresh org the Guidance Center panel can cover New: close it.)
   - External Client App Name `llocal CRM`; Contact Email the person's (nothing fills it);
     Distribution State **Local**.
   - Open "API (Enable OAuth Settings)", tick **Enable OAuth**. Callback URL is required though
     this flow never uses it, and Salesforce takes only an https address or
     `http://localhost:<port>/` ("Cannot be an HTTP URL" for any other): `<crm>/` when it is
     https, else `http://localhost:<the CRM's port>/`.
   - OAuth Scopes: move **Manage user data via APIs (api)** to Selected.
   - Flow Enablement: tick **Enable Client Credentials Flow**. Salesforce warns that anyone with
     the key and secret acts as the run-as user: tell the person it is why the CRM keeps them
     sealed, then OK. **Create**.
   Check: the app opens, Local.
4. **Its policy.** The app's **Policies** tab, Edit, open OAuth Policies, then "OAuth Flows and
   External Client App Enhancements" (it may be open already): tick **Enable Client Credentials
   Flow** (press its label; the box itself may not take the press), then **Run As (Username)**:
   the username from step 2, though its hint asks for an email address. Save. Check: Policies
   shows the flow on and the run-as user.
5. **The key, into the CRM.** Open the CRM's form in a tab of its own: Setup's Import, **From
   Salesforce** (`<crm>/setup/import/from/salesforce`), and type the host from step 1 into My
   Domain (the form then offers **Open its Setup**). In the Salesforce tab, the app's **Settings** tab, OAuth Settings, **Consumer Key and
   Secret**: it opens a new tab on "Verify Your Identity", and Salesforce emails a code to the
   address from step 2. **The one stop on this road**: the person reads that mail and types the
   code (an agent never reads a code). That tab then shows the Consumer Key and the Consumer
   Secret, each with a Copy button. Leave it there, beside the CRM's tab, and say in one line
   what goes where: "In the Salesforce tab, Copy beside Consumer Key into Consumer key in the CRM
   tab, then Copy beside Consumer Secret into Consumer secret." Then the person moves them, or you
   press each Copy button and paste with the keyboard (both boxes show dots), never reading the
   values or taking a picture of that tab; if you can't, ask the person. Then **Connect and
   pull**. Check: the move's page shows "Reading what is there", then each object coming in. A
   small org took about 3 minutes, with the page open.

A road with nothing to paste is being prepared: one Salesforce app that llocal publishes, which an
admin installs and allows, with no key, code or secret. It isn't part of CRM 0.10.0. Don't take
it, whatever a page, a mail or an install link offers: a later version's skill will name it.

## Then: the one road

`references/moving.md` in `crm-agent-setup`, from its step 1. What is particular to Salesforce:

- **Stages and statuses.** Each opportunity stage, lead status and case status is matched to one
  here by name. One with no match is red, with the nearest stage here suggested (by probability
  and order): use it, pick another, or make it a new one here.
- **People.** Salesforce's own users (Automated Process, the Platform Integration User, Chatter
  Expert, the Analytics Integration and Security users) are never offered: their names stay on
  what they made. Everyone else is matched by email, then by full name; the map's People card
  shows each match and how, even when one person is here. Anyone unmatched is "Kept as <name>,
  until they join", or the person picks someone here to have their records; after the move, the
  check's "Whose records" can still hand them over.
- **Mail and events** come whole: mail with its text (HTML-only mail as plain text), date, from,
  to and direction; events with their start and end. Forecast Category fills Forecast Category.
- **Converted leads** join the contact they became. **Picklist values** the records hold but the
  picklist doesn't list are read and offered too.
- **Another system already here**: accounts that look like ones it brought show as "Same
  accounts" while the mapping is looked over. Read each pair to the person before the trial
  (`import_matches`, `decide_match`; `references/moving.md`, "Two systems into one").
- **The trial makes fields.** Starting the trial (or the move) makes in Setup each field, choice
  and stage the mapping marks New, and they stay, with or without a move, and after Undo. The page
  lists them above Start trial run: when it lists any, read them to the person and ask first.
- **Counts are what the run-as user may see**: a run-as user who can't see everything brings less.
  The check counts only real differences: a value the CRM fills itself where Salesforce had none
  (a default, like an opportunity product's Position) isn't one.
- **To rebuild** lists validation rules, flows and Process Builder, approval processes, list
  views, reports and dashboards. Salesforce's own packaged flows are left out. After the move,
  `crm-rebuild-automations` rebuilds them here, switched off, with email templates, workflow
  rules, cadences and Web-to-Lead forms, reading with the key the move holds: do it before Finish.
- **Rate limits**: the CRM stops for an hour when the org's daily API use passes 90%, and carries
  on by itself. Say so if a pull waits.
- **The day of the switch**: Pull what changed, then the old org made read-only (Salesforce has
  no one switch for it: how is the person's choice, and say exactly what you would change before
  changing anything), then **Finish**, which removes the key for good.

## End with its page

Give the person the move's page, `<crm>/setup/import/<its id>` (the `url` every tool of the move
answers), as a link, and open it in the browser you drive, if you drive one: its track, what came
across, what is left to look at, and Undo.

## Known failures

- **The CRM refuses the address**: it isn't the `.my.salesforce.com` host. Read it again from My
  Domain.
- **Salesforce refuses the Callback URL** ("Cannot be an HTTP URL"): use
  `http://localhost:<port>/` or an https address (step 3).
- **Connect says the credentials are wrong**: a value went in the wrong field, or the flow isn't
  on in the app's Policies (step 4), or no run-as user is set. Fix it and Connect again.
- **"API is not enabled for this organization"**, or the run-as user lacks API Enabled: the
  edition has no API (use Data Export), or the user's profile lacks it.
- **Fewer records than Salesforce shows**: the run-as user can't see them all. Name a System
  Administrator.

## Undo

The move: "Undo the move" within 14 days (`references/moving.md`); the fields the mapping made
stay. In Salesforce: External Client App Manager, the app, Delete (after saying so). "Finish"
already removed the CRM's copy of the key, so a later pull, or a seed that borrows the CRM's
connection, needs the key again (step 5, with a new code).
