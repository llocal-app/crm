# Salesforce Setup: the click path, as done for real

Done in a person's own Chrome, by an agent, on a Developer Edition org (Winter '27), on
2026-12-08; the CRM then pulled from it (the CRM's `docs/MOVING.md`, "Proven against a real org").
Salesforce's documents on External Client Apps and the client credentials flow were read the same
week; `docs/MOVING.md` names them. Run by an agent against a real account again on 2026-12-11, into
a CRM on `http://127.0.0.1:<port>`: what that run learned is below, with its date.

## What needed no person

- Setup, Quick Find "External Client App", External Client App Manager, New External Client App.
  The Guidance Center panel on the right covered New on a fresh org: its x, top right, closes it.
  Setup opens at `https://<my domain>/lightning/setup/SetupOneHome/home`; once the manager is open,
  its own address is the one to come back by.
- The create form: External Client App Name (the API Name fills itself); Contact Email
  (required, and nothing fills it); Distribution State: Local. Open "API (Enable OAuth Settings)"
  and tick Enable OAuth. Callback URL is required even for the client credentials flow; any https
  address, or `http://localhost:<port>/…`, was taken; `http://127.0.0.1:<port>/` was refused on
  2026-12-11 ("Cannot be an HTTP URL"). OAuth Scopes: "Manage user data via APIs (api)" to
  Selected (press it, then the right arrow). Flow Enablement: Enable Client Credentials Flow; a
  dialog warns that anyone with the key and secret can act as the run-as user: OK. Create.
- The flow must also be on in the app's Policies: Policies, Edit, open "OAuth Policies", then
  "OAuth Flows and External Client App Enhancements" (on 2026-12-11 it was open already), tick
  Enable Client Credentials Flow (its label took the press; the box did not). Run As (Username)
  then appears, and is required; its hint says "Enter an email address", but it wants the
  username. Save.
- The run-as username isn't on the profile menu, and Lightning's Setup, Users list is inside a
  frame an agent couldn't read. On 2026-12-08 the classic list,
  `https://<my domain>.my.salesforce.com/005?isUserEntityOverride=1`, showed a Username column (on
  a Developer Edition, like `name.dc<digits>@agentforce.com`); on 2026-12-11 it gave the agent no
  text, and the user's record (Setup, Users, Users, their name: the Username field) is the way. A
  System Administrator; not the "Integration" user, whose profile is Analytics Cloud Integration.
- My Domain for the CRM is the org's API host. On that org it was
  `<name>.develop.my.salesforce.com`; Lightning's host was `….develop.lightning.force.com`, and
  Setup moved to `….develop.my.salesforce-setup.com`. Neither of those is the API host. Older
  Developer Edition orgs are `<name>-dev-ed.develop.my.salesforce.com`.
- An External Client App already in the org can serve, if it is Local, its client credentials
  flow is on with a run-as user, and the person agrees.

## The one stop, and why

The app's Settings tab, OAuth Settings, "Consumer Key and Secret" opens a new tab on "Verify Your
Identity", and shows the key and secret only after Salesforce emails a verification code to the
signed-in Salesforce user's own address: on a Developer Edition that may not be the mailbox the
person reads most, so name it before. The code is the person's, and an agent never reads or types
one. After it, that tab shows each value with a Copy button beside it (confirmed on 2026-12-11):
the tab to leave open beside the CRM's form.

## After the key

- A pull of the seeded org (about 900 rows) took about 3 minutes with the move's page open.
- Finish removes the CRM's key, so a later pull, or the repository's seed run with `-crm` (which
  borrows the CRM's connection), needs the key again, with a new code.

## The road being prepared, without that stop

Researched on 2026-12-08, not yet built or proven. A Local External Client App works only in its
own org, so an app for every company's org must be a Packaged External Client App in a
second-generation managed package, installed in each org (an install link, sign in, Install). The
CRM's Connect would then be the web server flow with PKCE and no secret, as Salesforce's own Data
Loader does it, and the admin presses Allow: two presses, both consent, and nothing to paste. Open:
one unconfirmed report of "Cross-org OAuth flows are not supported" for a packaged External Client
App in another org, which needs a second org to test; and one fixed callback on llocal's side to
hand the code to the right CRM. It isn't part of CRM 0.10.0: an install link a page offers is never
it, and a later version's skill will name it.

## Data a new org has

A fresh Developer Edition org has no accounts, contacts, leads or opportunities: only 17 products
and 2 price books. The CRM's repository has a script that seeds one for a proof
(`scripts/seed/salesforce`).
