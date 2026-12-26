---
name: crm-connect-google
description: Connect llocal CRM to Gmail and Google Calendar (Google Workspace or a gmail.com account) through the company's own app in Google Cloud, made by the agent in the person's browser: a project, the two APIs, the sign-in screen and a Web client with the CRM's return address. The client file goes to the CRM unread, then is tested. Use when asked to connect Gmail, Google Calendar, Google Workspace or a Google mailbox to llocal CRM.
license: MIT
metadata:
  crm-version: "0.12.1"
  checked: "2026-12-11"
---

# Connect Google Workspace

Written for llocal CRM 0.12.1. First follow `crm-agent-setup` (at `<crm>/skills/crm-agent-setup`,
or `../crm-agent-setup/SKILL.md` beside this file): find your tools, check the CRM's version, and
keep its rules. `references/google-console.md` has the click path
as an agent last walked it.

**Keys and secrets.** Wherever a key, a secret or a file that holds one moves, open the exact page at the vendor that holds it and the CRM page it goes into, side by side in two tabs, scrolled to the value and the box. The person only presses Copy and pastes: nothing to hunt for, and you never read it (`crm-agent-setup`, Secrets).

## Who must be there

- The CRM's Admin, signed in to the CRM. They are a person too: their own mailbox connects at
  the end like everyone's.
- Someone who can make a project in the company's Google Cloud, or use one the company already
  keeps for the CRM, signed in to Google. In most companies anyone can; some keep it to
  Workspace admins.
- Where the mailboxes are matters, so ask before starting, and say what it means:
  - **One person, with a gmail.com address**: an app of type **Personal**: no review, no warning
    screen, connected once. Follow "One person, on gmail.com" below in place of steps 1 to 5.
  - **All in one Google Workspace, and the project in that Workspace's organisation**: Audience
    can be **Internal**: no review by Google, and each mailbox connects once.
  - **Several gmail.com addresses**, or **a project in another organisation than the mailboxes** (a
    developer's own, say): Audience is **External**, and **Publish app** once it is made. Google
    shows each person an unverified-app screen they press past. Left in Testing, each must be
    listed as a test user and connect again every 7 days. A gmail.com account has no organisation
    at all ("No organization").

## What the CRM gives you

`connection_setup` gives, for `google`: the app's name (`app_name`), the return address to enter
(`return_address`), the permissions (`scopes`), and notes; once the client file is in, the
client's id (`client_id`) and its project (`tenant`). Nothing there is a secret. Without the
CRM's tools, the same is on the screen: Setup's Connections, Google, **Set up**
(`<crm>/setup/connections?guide=google`), each value with its own **Copy** (named "Copy the
name" and "Copy the return address" to a screen reader) and the permissions' **Copy all**, each
permission shown in words beside the name Google's console lists it by. If `sealing` is false,
or the screen says "Nothing can be connected until this CRM has its key", the CRM can't keep
keys yet: see `crm-install`'s known failures, and stop here.

Tell the person the plan (`crm-agent-setup`, section 4): "In your Google Cloud I'll make a
project for the CRM (or use <the one you keep>), switch on the Gmail and Calendar APIs, set up
its sign-in screen as <Internal or External>, and make a web client for the CRM. Undo: delete
the client, or shut the project down."

## One person, on gmail.com

Google's documents say this; nobody has walked it with this CRM yet, so trust the screen over it.

1. **The app.** The person signs in to Google as the gmail.com address they write from, and no
   other: only the account that makes the app can connect to it, and its type can't be changed
   later. From `https://support.google.com/cloud/answer/15544987` open the **Personal mode
   onboarding page**. Application type **Web application**; under Authorized redirect URIs exactly
   the `return_address`; **Use this client for an AI-powered agent** unticked; Create; then
   **Download JSON**, which Google offers only then. The file is a secret: step 6 below.
2. **The Gmail API and the Google Calendar API**, enabled in the project that made.
3. Step 6 below. With one person in the CRM there is no Test: the path's last step, **Connect my
   mailbox**, is it. Check: `connection_status` says connected, with no `expires_at`.

They have an app in Testing already: make the Personal one and bring its file in the same way, then
Connect my mailbox once more. Everything kept stays.

**They write from an address at their own domain too.** Gmail holds it: Settings, Accounts, Send
mail as. A minute after it is verified there, My mailbox lists it under **Writes as**; a new mail
goes from Gmail's default, an answer from the address it was written to. On the same card,
**Strangers' mail, Only to…** keeps their family's mail out of the CRM: ask them, it is their choice.

## The steps, each with its check

1. **A project for the CRM.** At `https://console.cloud.google.com/projectcreate`, a new project
   (any name; `app_name` is a good one), in the company's organisation where it has one; or pick
   the project the company already keeps for the CRM in the project picker, if they say so. A
   first visit to the console may show Google Cloud's terms: a stop. Check: the project picker at
   the top shows it, selected. Every step below is in this project: each address below takes
   `?project=<its id>`, which keeps it so.
2. **The Gmail API and the Google Calendar API, enabled.** Check: APIs & Services, Enabled APIs,
   lists both.
3. **The sign-in screen.** At `https://console.cloud.google.com/auth/overview`:
   - **A project without one**: Get started: the app's name (`app_name`), the person's own address
     as the support email, Audience as agreed above, their address again as the contact, and the
     box that agrees to Google's API Services User Data Policy. Ticking that box is an agreement
     in the company's name: a stop.
   - **A project that has one already** (a kept project): Branding, App name: change it to
     `app_name`, Save. Its old name is what people would see on Google's screens otherwise.
   - **Audience**: Internal only as said above. With a gmail.com mailbox, or the project in
     another organisation, Audience offers **Make internal**: never press it. Google would refuse
     every such mailbox (`org_internal`). For External press **Publish app** there; where it is
     greyed out, Branding wants a home page and a privacy link first.

   Check: Branding shows `app_name`, and Audience says what was agreed (Internal, or External, In
   production).
4. **The permissions.** At `https://console.cloud.google.com/auth/scopes`: Add or remove scopes,
   then under Manually add scopes paste the `scopes` (the CRM's **Copy all**), Add to table,
   Update, Save. Check: the list shows each one as Google names it: `openid`,
   `.../auth/userinfo.email`, `.../auth/gmail.readonly` and `.../auth/gmail.send` (restricted and
   sensitive), `.../auth/calendar.events` and `.../auth/calendar.freebusy`.
5. **The client.** Open `https://console.cloud.google.com/auth/clients/create?project=<project id>`
   in a tab of its own beside the CRM's guide: it is the page that shows the secret. Application
   type **Web application**, any name, and under Authorized redirect URIs exactly the
   `return_address` (the CRM's **Copy**). Leave **Use this client for an AI-powered agent**
   unticked. Create. Google then shows the new client once with **Download JSON**: press it, or
   have the person press it. The file goes straight into the Downloads folder as
   `client_secret_<client id>.json`; it holds the client's secret, which Google never shows
   again. Don't open it. Check: Clients lists the client, and its client id (not a secret) is
   the one in the file's name.
6. **The client file, into the CRM.** In the CRM's Connections, Google's path, the step "Bring
   back its client file". Either way is allowed:
   - ask the person to drag `client_secret_<client id>.json` from their Downloads onto the box
     that says "Drop the client file Google gave you"; or
   - set it, by its path, on the file box named "The client file" (it sits behind that drop
     area).

   Find the file with a listing of the Downloads folder, never by reading it. An older
   `client_secret_….json` there is another client's: take the one whose name holds the client id
   you just made. Check: the box shows that client's id, the step stays where it was on the
   screen, and the next step, Test it, is the one marked.
7. **Test.** Press **Test**. The CRM's tab goes to Google and comes back to Connections. Google
   asks the person to sign in if they aren't (a stop). In Testing mode it then says "Google hasn't
   verified this app": it is the company's own, and the person presses **Continue** (theirs).
   Google lists each permission with a box of its own: the person ticks **Select all** and
   presses Continue; it is their consent. Check: the card says Working and "Tested as" their
   address; `connection_status` agrees, and the checklist's Email and calendar is ticked. A
   permission left unticked comes back as "Google wasn't given every permission the CRM asks
   for (…): on Google's screen tick Select all, then try again": Test again.

## Then, for each person and the support desk

- **The Admin**: Test kept nothing. Their own mailbox connects with the path's last step,
  **Connect my mailbox** (or their menu's My mailbox, `<crm>/connections`), with the same
  sign-in, Continue and Select all.
- **Each person** connects their own mailbox the same way: their own sign-in and consent. Tell
  the Admin to tell them.
- **External, left in Testing**: before anyone connects, list each person's address as a test user
  at `https://console.cloud.google.com/auth/audience?project=<project id>`, Test users, Add users
  (ask for the list). Each connects again every 7 days, and once more after the app is published.
- **A shared support address**: Connections, Support inbox, **Connect a support mailbox**, then
  sign in at Google as that address: a stop. Its new mail becomes cases.

## End with its page

Give the person Connections' card, `<crm>/setup/connections` (the `url` `connection_setup` and
`test_connection` answer), as a link, and open it in the browser you drive, if you drive one: the
card says Working, what it was tested as, and how to undo it (**Undo at Google**, the client's
own page there).

## Known failures

- **"Error 403: org_internal"** at Test or Connect: the Audience is Internal and the address is
  outside the project's organisation (a gmail.com address, or a project in another organisation).
  Audience, **Make external**, add the person as a test user, and try again.
- **"Error 400: redirect_uri_mismatch"**: the client's redirect URI isn't exactly
  `return_address`. Fix it on the client's page
  (`https://console.cloud.google.com/auth/clients/<client id>?project=<project id>`, which the
  path's **Open its client at Google** opens), then Test again: the file needn't change.
- **The CRM refuses the file**, saying its return address is missing: the file was downloaded
  before the redirect URI was right, and it carries the old list. Google shows a client's secret
  only once, so make another client with the right redirect URI, bring its file, and delete the
  first client.
- **"Google wasn't given every permission"**: a box was left unticked on Google's screen. Test or
  connect again, and tick Select all.
- **"Access blocked: … has not completed the Google verification process"**: an External app
  whose person isn't a test user. Add them.
- **"… is blocked by your admin"**: the company's Workspace limits apps. Its admin trusts the app
  in the Google Admin console (Security, Access and data control, API controls): their console,
  their yes; say what it changes first.
- **A mailbox later says Needs you, or "Connect again"**: Google ended the grant (7 days in
  Testing; a password change; revoked); the bell told them. The person presses Connect again.

## Undo

- In the CRM: each mailbox's **Disconnect**, under Mailboxes (its token revoked at Google; what
  came in is kept).
- At Google: the card's **Undo at Google** opens the client's page: **Delete** there stops every
  mailbox. Or shut the whole project down (IAM and admin, Settings, Shut down), only if it was
  made for the CRM. Say which before doing it.
