# Zoom's App Marketplace: the click path

Run by an agent against a real free (Basic) account on 2026-12-11, from the CRM's own Connections
guide and Zoom's documents read on 2026-12-06, and its internal-apps page read again on 2026-12-08
(the CRM's `docs/integrations/ZOOM.md` has the calls, scopes, plans and pages).

| Goal | Where | What to press |
|---|---|---|
| Make the app | `https://marketplace.zoom.us/develop/create` | Server to server OAuth app; Create; the name |
| Its three values | App Credentials (where Create lands) | Account ID, Client ID, Client Secret, each with Copy |
| Who it is from | Information | a short description, company name, developer contact's name and email |
| Scopes | Scopes | Add Scopes; search each; tick; Done |
| Turn it on | Activation | Activate your app |

What was learned walking it:

- Create lands on App Credentials with the Client Secret on the screen: no picture of that page.
- No terms screen appeared for a new developer.
- Information shows no tick when filled, and the page doesn't say who is signed in: Zoom's avatar
  menu does.
- Zoom's scope labels aren't the CRM's words ("View a user"); search by the scope's own name.
  There is an Optional column: leave it.
- A Basic account let the app take the report and recording scopes, though Zoom keeps no reports
  without a paid plan.
- The account's only user was another address than the CRM's owner's sign-in (a gmail.com one):
  Zoom can host for her only once an Admin links her to that user on Zoom's card.

The CRM asks Zoom for a token with the three values whenever it needs one (an hour each; there is
no refresh token). A deactivated app's tokens stop at once.
