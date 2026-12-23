---
name: crm-connect-zoom
description: Connect llocal CRM to the company's Zoom through its own Server-to-Server OAuth app in Zoom's App Marketplace, its secret moved into the CRM by copy and paste unread, then tested. Meeting links appear on events and booking pages, and after each meeting who came, for how long, the recording and its transcript land on the timeline. Use when asked to connect Zoom to llocal CRM.
license: MIT
metadata:
  crm-version: "0.11.0"
  checked: "2026-12-11"
---

# Connect Zoom

Written for llocal CRM 0.11.0. First follow `crm-agent-setup` (at `<crm>/skills/crm-agent-setup`,
or `../crm-agent-setup/SKILL.md` beside this file): find your tools, check the CRM's version, and
keep its rules. `references/zoom-marketplace.md` has the click
path as an agent last walked it.

**Keys and secrets.** Wherever a key, a secret or a file that holds one moves, open the exact page at the vendor that holds it and the CRM page it goes into, side by side in two tabs, scrolled to the value and the box. The person only presses Copy and pastes: nothing to hunt for, and you never read it (`crm-agent-setup`, Secrets).

## Who must be there

- The CRM's Admin, signed in to the CRM.
- An admin of the company's Zoom account (a role that may make Server-to-Server OAuth apps and
  holds the scopes below), signed in at Zoom in the browser.
- Meeting links work on every Zoom plan, and a free (Basic) account can make this kind of app:
  one did on December 9, 2026. On Basic a meeting ends after 40 minutes. Who came, recordings and
  transcripts need Pro or higher, transcripts with cloud recording on. Say this before starting.
- **Who Zoom hosts for.** Zoom makes a person's meeting as the user in the account with their
  address. Ask whose address signs in to the CRM and who the Zoom account's users are. Where they
  differ (the CRM's owner signs in as a gmail.com address and the Zoom account's one user is
  another address, say), say so now: after the Test, an Admin links each such person to one of
  the Zoom account's users (step 6), or Zoom can't host their meetings.

## What the CRM gives you

`connection_setup` gives, for `zoom`: the app's name (`app_name`) and its scopes (`scopes`), each
as Zoom names it. Without the CRM's tools (a browser alone), the same is on the screen: Setup's
Connections, Zoom, **Set up** (`<crm>/setup/connections?guide=zoom`), which shows the name with
its **Copy**, and each scope in words beside Zoom's name for it; Test, what it was tested as, and
who Zoom hosts for are on Zoom's card. If `sealing` is false, or the screen says "Nothing can be
connected until this CRM has its key", stop: see `crm-install`'s known failures.

Tell the person the plan: "In your Zoom account I'll build a Server-to-Server OAuth app named
<app_name> with these scopes (make, move and cancel meetings, list users, read reports, past
participants and recordings) and activate it. Undo: deactivate or delete the app."

## The steps, each with its check

1. **The app.** At `https://marketplace.zoom.us/develop/create`, **Server to server OAuth app**
   (Zoom's words), Create, named as `app_name` (the CRM's **Copy** beside Name). No terms screen
   appeared on December 11, 2026; if one does, it is a stop. Zoom opens the new app on its **App
   Credentials**, with the Client Secret on the screen: from here on take no picture of that page
   and don't read it. Keep this tab: its address is the app's own, and step 5 comes back to it.
   Check: the app's name stands at the top.
2. **Information.** A short description, the company's name, and the developer contact's name and
   email: the person's own, as Zoom's avatar menu (top corner) shows who is signed in; the page
   itself doesn't. Zoom activates the app only with these. Check: nothing on Information is
   marked missing (it gets no tick when done).
3. **Scopes.** Scopes, Add Scopes: search for each of `scopes` by Zoom's name for it (the CRM
   shows each beside it, like `user:read:list_users:admin`; Zoom's own labels differ, "View a
   user" for the CRM's "See users"), tick it, and Done. Leave the Optional column as it is.
   Check: the list shows every one, and no others.
4. **Activate.** Activation, **Activate your app**. Check: it says the app is activated.
5. **The three values, into the CRM.** In the CRM's step "Bring back its three values", with the
   app's App Credentials open in its own tab beside the CRM. Zoom has a **Copy** beside each:
   say in one line which tab, which Copy and which box, then each moves by that Copy and a paste,
   the person's or yours (`crm-agent-setup`, Secrets):
   - **Account ID** into Account ID, **Client ID** into Client ID: identifiers, but copied and
     pasted all the same, so nothing is misread;
   - **Client Secret** into Client Secret (it shows dots): a secret. If you can't press its Copy
     without seeing it, the person does this one.

   The CRM's secret box empties the clipboard as soon as it takes the paste. Then **Save and
   test**. Check: the card says Working and "Tested as" the Zoom account's owner's address,
   which says it is the account just set up; the checklist's Zoom is ticked. On an account whose
   every user is on Basic, the card says at once that who came needs Pro.
6. **Who hosts.** Zoom's card lists **Who hosts**: each person in the CRM whose address isn't a
   user's in the Zoom account. On an account of one user, **Host as <that user>** beside each is
   one press; otherwise pick the Zoom user in the box beside them. With the CRM's tools,
   `zoom_hosts` lists the users and the people, and `zoom_link_person` links one. Ask the person
   first, naming the Zoom user: from then on that person's meeting links are made for that user,
   and its finished meetings are read as theirs. An Admin who is not a Zoom user is also offered
   **Host as** beside the composer's Zoom link chip. Check: `zoom_host` (or the card) says the
   person is hosted.
7. **Where it shows.** A booking page can now give Zoom links (Booking pages, its meeting). An
   event gets one from a record: open the account, contact or lead, **Add an event** in its
   composer, the day and time (the day strip shows working days; a weekend day is under
   **Another time**), then the **Zoom link** chip, and Add event. The CRM's tool `zoom_link` makes
   one for an event too. Either is hosted by the event's owner's Zoom user (`zoom_host` says
   whether Zoom hosts the person's meetings, and for how long). Each meeting follows its event:
   moved, renamed, or deleted when the event is cancelled or deleted. Once a meeting two or more
   people joined ends, who came arrives on the event's timeline by itself, checked every 15
   minutes. Tell the person.

## End with its page

Give the person Connections' card, `<crm>/setup/connections` (the `url` `connection_setup` and
`test_connection` answer), as a link, and open it in the browser you drive, if you drive one: the
card says Working, what it was tested as, who Zoom hosts for, and **Disconnect**, the undo.

## Known failures

- **"Invalid client_id or client_secret"**: a value was pasted into the wrong field, or with a
  space; paste them again (**Change**).
- **"The application is disabled"**: the app isn't activated (step 4), or was deactivated.
- **Test names a missing scope** ("The app in Zoom lacks these scopes: ..."): add each on Scopes,
  then Test again. An app made for an earlier version lacks the two that move and cancel meetings.
- **Connections says finished meetings need Pro**: Zoom answered that the account's plan has no
  reports. Links still work; changing Zoom's plan has a price, the person's choice.
- **"… isn't a Zoom user in the company's account"** (a meeting, a booking page, or the composer):
  the person's address isn't a user's in the Zoom account. An Admin links them to one of its
  users on Zoom's card, **Who hosts** (step 6), or adds their address as a user at Zoom (a
  licence may have a price: the person's choice).
- **Who came never arrives on a Basic account**: Zoom keeps no reports without a paid plan, even
  though it let the app take the report scopes. The card says so after Test.

## Undo

In the CRM, **Disconnect** on Zoom's card. A person's link to a Zoom user comes off with **No
Zoom user** beside them under Who hosts. At Zoom, the app's page: deactivate it (its tokens stop
at once), or delete it. Say which before doing it.
