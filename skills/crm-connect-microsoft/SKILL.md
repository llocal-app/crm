---
name: crm-connect-microsoft
description: Connect llocal CRM to Microsoft 365 (Outlook mail and calendar, Teams meeting links) through an app registration in the company's own Entra tenant that uses a certificate the CRM makes, so no secret crosses; and give Teams channels the CRM's cards through a channel workflow each. Use when asked to connect Outlook, Exchange, Microsoft 365, Office 365 or Microsoft Teams to llocal CRM.
license: MIT
metadata:
  crm-version: "0.12.1"
  checked: "2026-12-11"
---

# Connect Microsoft 365, and Teams channels

Written for llocal CRM 0.12.1. First follow `crm-agent-setup` (at `<crm>/skills/crm-agent-setup`,
or `../crm-agent-setup/SKILL.md` beside this file): find your tools, check the CRM's version, and
keep its rules. `references/entra.md` and `references/teams.md` have the click paths as last
checked; `manifests/permissions.json` is the permissions as Entra's manifest writes them.

Mail and calendar, and Teams channels, are separate: do either or both, as the person asks.
Cards in a Teams channel need no Microsoft 365 connection at all.

**Keys and secrets.** Wherever a key, a secret or a file that holds one moves, open the exact page at the vendor that holds it and the CRM page it goes into, side by side in two tabs, scrolled to the value and the box. The person only presses Copy and pastes: nothing to hunt for, and you never read it (`crm-agent-setup`, Secrets).

## Mail and calendar

### Who must be there

- The CRM's Admin, signed in to the CRM.
- An admin of the company's Microsoft 365 who can register apps and grant admin consent in
  Microsoft Entra (a Global Administrator can do both), signed in with their work account.
  Personal outlook.com accounts can't connect: say so if that is what they have.

### What the CRM gives you

`connection_setup` (or Setup's Connections, Microsoft 365, **Set up**, at
`<crm>/setup/connections?guide=microsoft`) gives, for `microsoft`: the app's name (`app_name`), the
return address (`return_address`), the permissions (`scopes`), and, once the two IDs are saved,
the certificate to upload (`certificate`, public, not a secret). If `sealing` is false, stop: see
`crm-install`'s known failures.

Tell the person the plan: "In your Microsoft Entra I'll register an app named <app_name> for your
organisation only, give it these delegated permissions, and upload the CRM's certificate to it.
You'll grant admin consent. Undo: delete the app registration."

### The steps, each with its check

1. **The app registration.** Entra admin center, App registrations, New registration: the name
   (`app_name`), Supported account types **Accounts in this organizational directory only**,
   Redirect URI of type **Web**, exactly `return_address`. Register. Check: its Overview shows the
   name, and Supported account types says My organization only.
2. **The IDs, into the CRM.** On its Overview, the **Directory (tenant) ID** and the
   **Application (client) ID** are identifiers, not secrets: read them from the page and type them
   into the CRM's step "Bring back its two IDs" (Setup's Connections, Microsoft's path), then Save.
   Check: the CRM's next step offers the certificate.
3. **The permissions.** API permissions, Add a permission, Microsoft Graph, Delegated permissions:
   tick each of `scopes` (openid, email, offline_access, User.Read, Mail.ReadWrite, Mail.Send,
   Calendars.ReadWrite), Add permissions. Or, where your tools can edit Entra's Manifest page,
   set its `requiredResourceAccess` to `manifests/permissions.json`'s and Save. Check: API
   permissions lists exactly these seven, all Delegated, under Microsoft Graph.
4. **Admin consent.** On API permissions, **Grant admin consent for** the organisation, then Yes.
   It grants the app for everyone in the company: a consent, the admin's press. Without it each
   person is asked themselves, and a company that limits that refuses them. Check: each line's
   Status says Granted.
5. **The certificate.** In the CRM, the step "Upload the certificate there": **Download**
   (`crm-certificate.pem`). In Entra, Certificates & secrets, Certificates, Upload certificate:
   set the downloaded file by its path, Add. The CRM keeps the private half and signs with it,
   so no secret ever crosses. Check: Certificates lists one, with a thumbprint and an expiry.
6. **Test.** In the CRM press **Test**. Microsoft asks the person to sign in if they aren't (a
   stop). Check: the card says Working and "Tested as" their address; the checklist's Email and
   calendar is ticked.

### Then

Each person connects their own mailbox (**Connect my mailbox**, under My mailbox in their own
menu); a shared support address is connected by an Admin (Connections, Support inbox, **Connect a
support mailbox**, signing in at Microsoft as that address: a stop).

### Known failures

- **Microsoft says the redirect URI doesn't match**: the registration's Web redirect URI isn't
  exactly `return_address`. Fix it under Authentication.
- **Test fails about the client's credentials or its assertion**: the certificate isn't uploaded,
  or another one is. Upload the one the CRM shows now.
- **"Need admin approval"** at sign-in: admin consent wasn't granted (step 4).
- **A personal account is refused**: the app is for the organisation's accounts only, by design.
- **A mailbox later says Needs you**: Microsoft ended the grant; the person presses Connect again.

### Undo

In the CRM, each mailbox's **Disconnect** (its refresh token dropped; Microsoft has no call that
revokes one). In Entra, delete the app registration, which ends its consent everywhere.

## Teams channels

Flows and the `notify` tool post cards to a Teams channel through a workflow made in that channel.
Commands typed inside Teams aren't part of this version.

### Who must be there

A member of each channel who may add workflows there, signed in to Teams in the browser.

### For each channel

Say the plan first: "In <channel> I'll add a workflow from Teams' template 'Send webhook alerts
to a channel'. Undo: delete the workflow."

1. **The workflow.** In Teams, the channel's More options (…), **Workflows**, the template **Send
   webhook alerts to a channel**, the team and channel, then save it. Teams then shows the
   workflow's link, which ends in a signature: a secret. Keep that Teams tab open beside the
   CRM's Connections, Microsoft Teams, **Set up** (or **Channels**), and say in one line which
   tab, which Copy and which box (`crm-agent-setup`, Secrets). Check: the channel's Workflows
   lists it.
2. **Into the CRM.** Type the channel's name; then the link moves by Teams' Copy beside it and a
   paste into "Webhook link from the channel's workflow" (it shows dots, and empties the
   clipboard as it takes the paste), the person's or yours. **Add**. Check: the channel appears
   in the list.
3. **Test** beside the channel: the CRM posts a card there. Check: the card is in the channel; the
   checklist's Slack or Teams is ticked.

A workflow belongs to whoever made it and can stop if they leave: suggest a co-owner, in the
workflow's settings in Teams.

### Known failures and undo

- **The CRM refuses the link**: it takes only an https address under
  `.environment.api.powerplatform.com`; the older `logic.azure.com` ones stopped working. Make the
  workflow again from the template.
- Undo: **Remove** beside the channel in the CRM (flows that tell it then fail, saying so), and
  delete the workflow in Teams.

## End with its page

Give the person Connections' card, `<crm>/setup/connections` (the `url` `connection_setup` and
the Teams tools answer), as a link, and open it in the browser you drive, if you drive one: the
mail card says Working and what it was tested as, and each Teams channel stands under it with Test
and Remove.
