# Zendesk: the click path

From Zendesk's own pages read on 2026-12-06 (the CRM's `docs/MOVING.md`, "Zendesk", names each). Run
by an agent against a real account on 2026-12-11, a Zendesk trial, as far as the trial run in the
CRM; the move itself was not run. The table is as that run found it.

| Goal | Where | What to press |
|---|---|---|
| The client | `https://<subdomain>.zendesk.com/admin/apps-integrations/apis/oauth-clients` (Admin Center, Apps and integrations, APIs, OAuth clients) | The first visit: tick that access is governed by the Zendesk Developer Terms, Get started. Then Add OAuth client; Name; Description; Company, Logo and Redirect URLs may stay empty; Identifier* fills from the name; Client kind: Confidential (it starts on Public); Allowed scopes: read (empty is every scope); Save |
| Its secret | the same form, after Save; the address still ends `/new` | Copy. "It won't be shown in full again after you click Save or leave this page" |
| A new secret, if lost | the client's Edit page | Regenerate (the old one stops) |
| An older API token | Admin Center, Apps and integrations, APIs | the token made before 2026-10-27, with the admin's email |

What the run met:

- Zendesk's trial sign-up refuses Gmail addresses ("Enter a business email address").
- Zendesk's admin copilot panel opened over Add OAuth client: close it.
- Client kind is Zendesk's own select, which ignored clicks and arrow keys under automation;
  setting the select's value worked.
- Zendesk archives closed tickets with old dates at once, and its ticket count leaves them out
  (36 tickets, 33 counted): the CRM reads archived ones too, and says "36 (33 active, 3
  archived)".

The CRM asks `POST https://<subdomain>.zendesk.com/oauth/tokens` with
`grant_type=client_credentials` and `scope=read`, for a token that lasts 30 minutes, and asks again
when it ends. The token acts as the admin who made the client. Plans with the API: Suite Team,
Growth, Professional, Enterprise and Enterprise Plus, and Support Team, Professional and
Enterprise.
