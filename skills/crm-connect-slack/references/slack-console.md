# Slack's app pages: the click path

Run by an agent against a real (free) workspace on 2026-12-11, against a CRM at a laptop's
address; from the CRM's own Connections guide and Slack's documents (docs.slack.dev) read on
2026-12-06. The CRM's `docs/integrations/SLACK.md` has the calls, the scopes and each page. An app's pages are at
`https://api.slack.com/apps/<App ID>/…` (they open `app.slack.com/app-settings/<team>/<App ID>/…`,
the same pages); `https://api.slack.com/apps` lists the apps.

| Goal | Where | What to press |
|---|---|---|
| Make and install the app | `https://api.slack.com/apps?new_app=1` | Create new app: Paste a manifest (under From scratch); Continue; paste over the editor's text; the workspace; Next; Review your app: Create and Install. It installs at once: no Allow window |
| The app's id | the address of any of its pages, or Basic Information, App ID | starts with A; no secret |
| The bot token | `https://api.slack.com/apps/<App ID>/install-on-team` (Install App) | Bot User OAuth Token, Copy. Shown in plain text: press Copy only, never photograph or read it |
| The signing secret | `https://api.slack.com/apps/<App ID>/general` (Basic Information), App Credentials | Signing Secret: Show, Copy |
| Verify the events address | `https://api.slack.com/apps/<App ID>/event-subscriptions` | Request URL: Verify, or Retry |
| Update an older app (2026-12-10) | `https://api.slack.com/apps/<App ID>/app-manifest` | select all, paste the CRM's manifest, Save Changes; then Install App, Reinstall to Workspace, Allow |
| A manifest at a bare address | the manifest editor | "Invalid unfurl domains provided": copy the CRM's manifest again, which leaves previews out there |
| Let it read a conversation | in the channel or group message | `/invite @<app name>` |
| Delete it | `https://api.slack.com/apps/<App ID>/general`, at the foot | Delete App |

What was learned walking it:

- Create new app has a "With a coding agent" panel pointing agents at docs.slack.dev, and Your
  Apps may show a Slack Marketplace banner with I Agree: neither is part of this; ignore both.
- After Create and Install, a dialog "… is ready!" shows "Your app credentials" and Slack CLI
  steps: not read, not pictured; closed.
- Test's "Tested as" is the workspace's name.
- At a laptop's address Slack can't call the CRM: Verify fails, `/crm` answers `invalid_url`
  (Slack takes an `http` address in the manifest but refuses it when the command runs), and a
  conversation the app is invited to is listed on the CRM's Test rather than at once.
- With no accounts in the CRM yet, a shared channel has nothing to land on: tie it after the move.

The manifest sets `token_rotation_enabled: false`, so the bot token doesn't expire. Slack checks
the events address with a `url_verification` request, which the CRM answers only once it holds the
signing secret: that is why Verify comes last.
