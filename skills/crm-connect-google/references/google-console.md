# Google Cloud's console: the click path

Run by an agent against a real account on 2026-12-11 (a gmail.com account, External in Testing,
a project in another organisation than the mailbox), from Google's documents read on 2026-12-06
and 2026-12-08 (the CRM's `docs/integrations/GOOGLE.md` has the rest, with each page it was read from).

| Goal | Address | What to press |
|---|---|---|
| A project | `https://console.cloud.google.com/projectcreate` | Project name, Location (the company's organisation, or "No organization" for gmail.com), Create; then pick it in the project picker. A kept project: pick it |
| Gmail API | `https://console.cloud.google.com/apis/library/gmail.googleapis.com?project=<project id>` | Enable |
| Calendar API | `https://console.cloud.google.com/apis/library/calendar-json.googleapis.com?project=<project id>` | Enable |
| The sign-in screen | `https://console.cloud.google.com/auth/overview?project=<project id>` | Get started; App information (name, user support email); Audience; Contact information; Finish (agree to the Google API Services User Data Policy); Create |
| Its name, on a kept project | `https://console.cloud.google.com/auth/branding?project=<project id>` | App name; Save |
| The permissions | `https://console.cloud.google.com/auth/scopes?project=<project id>` | Add or remove scopes; Manually add scopes; paste; Add to table; Update; Save |
| The client | `https://console.cloud.google.com/auth/clients/create?project=<project id>` | Application type: Web application; Authorized redirect URIs: Add URI; "Use this client for an AI-powered agent" left unticked; Create; Download JSON |
| The client, later | `https://console.cloud.google.com/auth/clients/<client id>?project=<project id>` | Its redirect URIs; Delete |
| Out of Testing (External) | `https://console.cloud.google.com/auth/audience?project=<project id>` | Publish app |
| Test users (External, in Testing) | the same page | Test users, Add users |
| One person's own app (*not walked yet*) | `https://support.google.com/cloud/answer/15544987`, its link to the Personal mode onboarding page | Web application; Authorized redirect URIs: Add URI; the AI agent box unticked; Create; Download JSON. Then the two APIs above, in the project it made |

What was learned walking it:

- Audience on a project in another organisation offers **Make internal**. Pressed, every mailbox
  outside that organisation (a gmail.com one) is refused with `org_internal`: never press it then.
- A kept project keeps its sign-in screen's old name until Branding changes it, and people see
  that name on Google's screens.
- Download JSON saves `client_secret_<client id>.json` straight into the Downloads folder, beside
  any older one: the client id in its name tells them apart.
- In Testing, Google first shows "Google hasn't verified this app" (Continue), then each
  permission with a box of its own: Select all. One left unticked is said by the CRM, by name.
- Test leaves the CRM's tab for Google and comes back to Connections, to Google's card.

The client file is JSON with a top-level `web` holding `client_id`, `project_id`,
`client_secret`, `redirect_uris`, `auth_uri` and `token_uri`. The CRM keeps the id and the
secret, sealed, and the project's id for its links, and refuses a file whose `redirect_uris` lack
its return address.

The scopes to add are the ones `connection_setup` lists for `google`, and only those. Google's
console lists `email` as `.../auth/userinfo.email`, and the others by their ends
(`.../auth/gmail.readonly`); `openid` as it is. Gmail's are restricted and sensitive: an External
app in production works unverified for up to 100 people, each past Google's warning; Internal and
Personal need nothing.
