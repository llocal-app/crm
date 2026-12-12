# Slack: what the CRM calls and takes, as Slack's documents say

Read from Slack's own documents (docs.slack.dev) on 2026-12-06; reading conversations and the
limits on 2026-12-10; Slack's own screens and what a real workspace answered on 2026-12-11 (the
last section). `engine/slack.go` makes these
calls and no others, to `slack.com` and `hooks.slack.com` only, and takes Slack's requests at
the open path `/slack`. Where a document did not say something, it is marked *not confirmed*.

## The company's own app, from a manifest

- At `api.slack.com/apps?new_app=1`, as Slack showed it on 2026-12-11: the dialog **Create new
  app**, **Paste a manifest** (under From scratch), **Continue**; the editor, where the manifest is
  pasted over what is there; the workspace, **Next**; **Review your app**, then one button,
  **Create and Install**, which makes the app and installs it at once ("created and installed to
  the selected workspace"), with no Allow window, then a dialog of its credentials and Slack CLI
  steps. (docs.slack.dev/app-manifests/configuring-apps-with-app-manifests describes the older
  path.) The app's pages are at `api.slack.com/apps/<App ID>/...` (`install-on-team`, `general`,
  `event-subscriptions`, `app-manifest`), which open `app.slack.com/app-settings/<team>/<App ID>/...`;
  `api.slack.com/apps` lists the apps. The CRM keeps the App ID (pasted, or from `bots.info` at
  Test) to link straight to them.
- The **Signing Secret** is under Basic Information (docs.slack.dev/authentication/verifying-requests-from-slack).
  The **Bot User OAuth Token** (`xoxb-`) is under Install App, and under OAuth & Permissions
  (docs.slack.dev/authentication/tokens). Install App shows the token in plain text: an agent
  copies it with Slack's Copy button and never reads or photographs that page. The manifest sets
  `token_rotation_enabled: false`, so the pasted token does not expire.
- **The manifest** (docs.slack.dev/reference/app-manifest): `_metadata` with `major_version` 1
  or 2 (the CRM writes 2.1, as Slack's example does); `display_information.name` at most 35
  characters; `features.bot_user.display_name`; `features.app_home.messages_tab_enabled`;
  `features.slash_commands[]` with `command` (at most 32 characters with the slash), `url`,
  `description`, `usage_hint`, `should_escape`; `features.shortcuts[]` with `name` (at most 24),
  `type: message`, `callback_id`, `description` (at most 150); `features.unfurl_domains` (at most
  5; Slack's editor refuses an IP address, "Invalid unfurl domains provided `127.0.0.1`", so the
  CRM leaves it out at an IP address, `localhost` or a name without a dot, where Slack could not
  reach a link anyway); `oauth_config.scopes.bot`; `settings.event_subscriptions.request_url` and `bot_events`;
  `settings.interactivity.is_enabled` and `request_url`; `org_deploy_enabled`,
  `socket_mode_enabled`, `token_rotation_enabled`. The CRM points all three addresses at its
  `/slack`.
- The events address "must be verified manually in the App Manifest section". Slack checks it
  with a `url_verification` request, which the CRM answers only once it has the signing secret:
  so the Admin pastes the secrets, presses Test, then presses Verify in Slack. Setup says so.

## Scopes

| Need | Scope | Page |
|---|---|---|
| Post to a channel, and to channels the bot is not in | `chat:write`, `chat:write.public` | reference/methods/chat.postMessage |
| Post to a person: `channel` set to their user id lands in their Messages tab with the app | `chat:write` | same |
| A person by their email | `users:read.email` (lookupByEmail), `users:read` (users.info) | reference/methods/users.lookupByEmail, users.info |
| `/crm`, and the message shortcuts | `commands` | interactivity/implementing-shortcuts |
| Link previews: `link_shared`, then `chat.unfurl` | `links:read`, `links:write` | messaging/unfurling-links-in-messages |
| Channels to pick from | `channels:read` (conversations.list) | reference/methods/conversations.list |
| Read the conversations the app is in: public and private channels, group messages | `channels:history`, `groups:history`, `mpim:history`; listing private ones and group messages `groups:read`, `mpim:read` | reference/methods/conversations.history, conversations.replies; the scope pages |
| Test (`auth.test`) | none | reference/methods/auth.test |

Bot events: `link_shared`, `message.channels` (needs `channels:history`), `message.groups`
(`groups:history`), `message.mpim` (`mpim:history`), `member_joined_channel` and
`member_left_channel` (`channels:read`, `groups:read`). A message event only makes its
conversation's reading due (reference/events/message). A member joining or leaving is sent for a
conversation the app is in ("Bot users will receive this event when a new member joins a channel
your bot or app is already a member of", reference/events/member_joined_channel); when the member
is the app's own bot user (`auth.test`'s `user_id`, kept at Test), the CRM lists the app's
conversations again at once, so a channel it was just invited to shows within seconds, not at the
next 15-minute listing. That Slack sends the app its own joining is *not confirmed*. A Test lists
them at once too, before it answers.

An app made from the first manifest lacks the five reading scopes: `auth.test`'s granted scopes
say so, nothing is read, and Connections says to paste the manifest again at the app's App
Manifest page, Save Changes, Reinstall to Workspace and Allow, then Test. An app made before the
two member events lacks only them: nothing asks it to update, since it reads everything without
them (a message in a new channel lists it, as does Test and the listing every 15 minutes), and
Slack does not say which events an app subscribed to. Pasting the manifest again adds them.

A message shortcut's payload carries the message itself (`message.text`, `message.ts`,
`message.user`), so no history scope is needed (reference/interaction-payloads/shortcuts-interaction-payload).

## Signed requests and the three seconds

- Headers `X-Slack-Signature` and `X-Slack-Request-Timestamp`. The base string is
  `v0:<timestamp>:<raw body>`; HMAC-SHA256 keyed with the signing secret, hex, prefixed `v0=`;
  compared in constant time; refused when the timestamp is more than five minutes from now.
  (authentication/verifying-requests-from-slack). The CRM refuses five minutes either way, and
  remembers each signature for ten minutes, so a replay inside the window is refused too
  (`chat_seen`).
- A slash command is answered with HTTP 200 within 3,000 ms or the person sees
  `operation_timeout` (interactivity/implementing-slash-commands); interactions and shortcuts
  within 3 seconds (interactivity/handling-user-interaction); events with any 2xx within 3
  seconds (apis/events-api).
- `response_url` takes up to 5 answers within 30 minutes: `text`, `blocks`, `response_type`
  (`ephemeral`, the default, or `in_channel`), `replace_original`, `delete_original`. The CRM
  answers ephemeral, so only the person sees what the CRM says to them.
- `url_verification`: `{"type":"url_verification","challenge":...}`, answered with
  `{"challenge": ...}`. Whether it is signed is *not confirmed*; the CRM requires a signature.
- Events are retried up to three times (at once, after a minute, after five minutes) with
  `X-Slack-Retry-Num` and `X-Slack-Retry-Reason`. `X-Slack-No-Retry: 1` on a refusal stops
  them; the CRM sends it with every refusal, and does an event once by its unfurl id.

## What arrives

- Slash command, a form: `team_id`, `channel_id`, `user_id`, `command`, `text`,
  `response_url`, `trigger_id`, `api_app_id` (`token` is deprecated and unused).
- Interactions, a form with one field `payload` holding JSON: `block_actions` (`user.id`,
  `team.id`, `actions[].action_id` and `value`, `response_url`, `container`, `message`) and
  `message_action` (`callback_id`, `team.id`, `user.id`, `channel.id`, `message.text`,
  `message.ts`, `response_url`).
- `link_shared`, JSON: `type: event_callback`, `team_id`, `event_id`, and `event` with `user`,
  `channel`, `message_ts`, `unfurl_id`, `source` (`composer` or `conversations_history`) and
  `links[]{domain,url}`. Its message's text is not included. In the composer `channel` is
  `COMPOSER`; the CRM previews by `unfurl_id` and `source`, which works for both.

## Calls

- `POST https://slack.com/api/<method>` with `Authorization: Bearer xoxb-...`, form-encoded
  (the CRM sends every call as a form; `blocks` and `unfurls` as JSON strings in it).
- The answer is `{"ok": true, ...}` or `{"ok": false, "error": "..."}` with HTTP 200: `ok` is
  always read. `invalid_auth`, `not_authed`, `token_revoked`, `token_expired`,
  `account_inactive` mean the token is dead: the connection is marked to be made again.
- `chat.postMessage`: `channel`, `text` (the notification's words when blocks are given),
  `blocks`, `unfurl_links`. About one message a second a channel.
- `users.info` (Tier 4) gives `user.deleted`, `user.is_bot`, `user.profile.email`;
  `users.lookupByEmail` (Tier 3) answers `users_not_found` for nobody, or someone deactivated.
- `chat.unfurl` (Tier 3): `unfurl_id` and `source`, or `channel` and `ts`; `unfurls` a map of
  each URL to `{"blocks": [...]}`.
- **429** with `Retry-After` in seconds, per method, workspace and app. The CRM waits that long:
  a flow's run waits, and a job answering Slack moves to then.
- `auth.test` answers `url`, `team`, `team_id`, `user_id`, `bot_id`; the granted scopes are in
  its `X-OAuth-Scopes` header (*not confirmed* on the reference page; the CRM shows them as
  given).

## Reading conversations (since 2026-12-10)

- **Which.** A bot reads "any conversation the relevant bot is a member of"
  (reference/methods/conversations.history): channels it is invited to, private ones included,
  and group messages it is added to. A direct message between two people has no app in it, so it
  is not read; Log to record puts one message on a record.
- **Listing.** Connections shows only the conversations the app is in (`is_member`): Slack lists
  every public channel to the app, member or not.
  `conversations.list` with `types=public_channel,private_channel,mpim`,
  `exclude_archived`, `limit` 200, paged by `response_metadata.next_cursor` (Tier 2). Each has
  `is_member`, `is_private`, `is_mpim`, `is_ext_shared` ("part of a Shared Channel with a remote
  organization"), `is_pending_ext_shared`; Slack advises telling kinds apart by `is_ext_shared`,
  `is_private` and `is_mpim` alone (apis/slack-connect). `conversations.members` (Tier 4) lists
  external members too.
- **Who is outside.** `users.info` (Tier 4) gives `team_id`, `is_stranger` for someone of another
  organization in a shared channel, `is_restricted` and `is_ultra_restricted` for guests, `is_bot`,
  `deleted`, and `profile.email` with `users:read.email`. An external person's email is shown to
  organizations they work with by default, but their company can hide it (slack.com/help/articles/228020667):
  then the CRM knows them by their Slack id and name, and an Admin ties the channel by hand.
- **History.** `conversations.history` takes `channel`, `oldest`, `latest`, `inclusive`, `limit`
  ("Maximum of 999"; Slack recommends no more than 200) and `cursor`. A thread's first message
  has `thread_ts` equal to its `ts`, `reply_count` and `latest_reply`; `conversations.replies`
  (`channel`, `ts`, `cursor`, `limit` up to 1,000) answers the first message, then the replies
  (messaging/retrieving-messages). An edited message carries `edited`; edits and deletes are not
  in history as messages of their own ("They will also not return in calls to
  `conversations.history`", reference/events/message), so the CRM reads a week back again each
  pass: one whose words changed is changed here, and a first message Slack no longer has was
  deleted there. A thread's replies are read again when its first message's reply count or
  latest reply changed, or when an event names the thread.
- **Limits for the company's own app.** Since 2025-05-29 apps "commercially distributed outside of
  the Marketplace" get 1 request a minute and 15 messages a call for these two methods; "internal
  customer-built apps are not impacted and retain their current, higher rate limits"
  (changelog/2025/05/29/rate-limit-changes-for-non-marketplace-apps). An internal app is "installed
  in their own org" (app-management/distribution): the app made from the CRM's manifest is one. So
  `conversations.history` and `conversations.replies` are Tier 3, "50+ per minute", per method,
  workspace and app, with a `limit` of 999 and 1,000 (apis/web-api/rate-limits). A slice reads for
  three seconds; every 5 minutes a quiet conversation costs one history call.
- **Files** are their name, size and `permalink`, kept as a link; nothing is downloaded.
- **A message's link** is built as `https://<workspace>/archives/<channel>/p<ts without the point>`,
  with `?thread_ts=<thread>&cid=<channel>` on a reply: the form `chat.getPermalink` answers,
  *not confirmed* to be the same in every case; the CRM does not call it, to spare a call a message.
- **Who a message's subtype is.** Kept: none, `thread_broadcast`, `file_share`, `me_message`.
  Left out: every other (joins, leaves, topics), any message with `bot_id`, and `tombstone` (a
  deleted first message whose replies remain).

## Alerts out

- `chat.postMessage` ("1 message per second to a specific channel") answers `ts`; each post is a
  line of the alert log with Slack's refusal in words. A private channel takes a post only from a
  member; a real workspace answered `channel_not_found` for a private channel the app had been
  taken out of, not `not_in_channel`. A flow's step keeps the channel's name and whether it is
  private as it was picked (`slack_name`, `slack_private`), so the log names `#the-channel` even
  once Slack hides it; `channel_not_found` on a channel the CRM knew as private is said as
  `not_in_channel` is: "the app isn't in that private channel: invite it there with /invite".
  `chat:write.public` covers channels the app is not in, which are public ones.
- The picker lists private channels only once the app is in them (`groups:read`: "private
  channels that your Slack app has been added to").

## A free workspace

Read on slack.com's help pages on 2026-12-10:

- **History**: "You can view and search messages and files from the last 90 days"; older ones are
  hidden, and those over a year old deleted (help/articles/115002422943). `conversations.history`
  marks `is_limited` past the limit, so the CRM reads back at most 90 days there whatever
  `mail_days` says. *Not confirmed* on a real free workspace.
- **Slack Connect**: "To work in channels together, each organization must be using a paid Slack
  plan"; "On any Slack plan, you can start a DM" with someone outside (help/articles/115004151203).
  A free workspace cannot have a shared channel, and a Slack Connect DM between two people has no
  app in it, so on a free workspace only group messages the app is added to and the company's own
  channels tied by hand are read.
- **Apps**: up to 10 third-party or custom apps (help/articles/115002422943).

## Proven against a real workspace

On 2026-12-11, a free workspace on a Business+ trial Slack gave it, one person in it, and a CRM
at `http://127.0.0.1:<port>` (so Slack could reach none of the CRM's addresses):

- **The app.** Made from the CRM's manifest with `unfurl_domains` taken out by hand (the editor
  refused `127.0.0.1`, which the CRM now leaves out by itself); everything else was accepted, the
  `http://127.0.0.1:<port>/slack` request addresses included. Create and Install, Allow; the two
  secrets pasted; Test passed, and `X-OAuth-Scopes` named every scope the manifest asks for.
- **Reading.** A public channel, the app invited, three messages, a reply in a thread and a file:
  listed, tied to an account by hand, four messages kept; the account's timeline showed each
  `in #<channel>`, the file as a link, and Open in Slack reached Slack's page for the message, the
  `thread_ts` form for the reply included. An edit and a delete in Slack followed on the next pass.
- **Alerts.** Deal won, in Slack, to a public channel the app was not in (`chat:write.public`):
  a card with Amount, Stage, Close Date, Open and Take it. A private channel showed in the flow's
  picker only once the app was invited. Taken out of it, Slack answered `channel_not_found`. Once
  a day held back the third post ("One was posted about it within the day"), and a failed post did
  not use up the day.
- **What it showed to fix.** The manifest at a bare address; Slack's own steps, now Paste a
  manifest and Create and Install; Connections listing channels the app was not in beside the one
  it was in; a channel just invited to waiting for the 15-minute listing; the alert log naming a
  private channel by its id and calling `channel_not_found` no such channel; and Connections
  moving under the pointer as Slack's card grew after Save and test.

Not provable there, since Slack could not reach the CRM: Verify of the events address, `/crm`,
the shortcuts, Take it, link previews, and message and member events. Not provable with one
person: group messages. Not provable without a paid partner: a shared channel. Not provable on a
trial: the free plan's 90 days.

## What only a real workspace can prove

Verify of the events address after the secrets are pasted; a message to a person's id landing in
their Messages tab; previews of an llocal host listed exactly in `unfurl_domains`; and the time
from a cold start to Slack's three seconds, through llocal's gateway. For reading: an older app
updated by pasting the manifest again and reinstalling (whether the bot token stays the same); a
group message's history read by the app once added; `is_ext_shared` and an outside person's
email through a real shared channel (a paid plan on both sides); a free workspace's 90 days and
`is_limited`; the message events arriving and making reading due; the app's own
`member_joined_channel` arriving when it is invited.

## Proving it in a real workspace

A free workspace proves all but a shared channel; a paid one, or a partner's, proves that. In
Chrome, signed in to the workspace as someone who may install apps, with the CRM live at an
address Slack can reach (an agent copies the bot token with Slack's Copy button and never reads
or photographs the Install App page, which shows it in plain text):

1. **An older app updated.** If the app was made before 2026-12-10: the Slack card says it lacks
   permissions to read. Copy manifest; at api.slack.com/apps, the app, App Manifest, select all,
   paste, Save Changes; Install App, Reinstall to Workspace, Allow. Note whether the Bot User OAuth
   Token changed (paste it if it did). Test. Check: the card's update line is gone, and Event
   Subscriptions shows `message.channels`, `message.groups`, `message.mpim`,
   `member_joined_channel` and `member_left_channel` subscribed.
2. **The company's own channel, tied.** Make `#acme-test`, `/invite` the app, post two messages
   and a reply in a thread, one with a file. In Connections the channel is listed within seconds
   (the app's own `member_joined_channel`), not read, and no channel the app isn't in is; tie it
   to an account. Within five minutes (or at once, events reaching the CRM) the account's timeline
   shows the thread: who wrote each, `in #acme-test`, the file as a link, Open in Slack opening the
   message itself.
3. **Edits and deletes.** Edit one message and delete another in Slack. Check: the timeline shows
   the new words and no longer the deleted one, within five minutes.
4. **A group message.** Start a group message with two colleagues and add the app (if Slack
   offers it there); with nobody outside it stays unread. Note what Slack allows.
5. **A shared channel** (paid workspaces on both sides): a Slack Connect channel with a partner
   whose email domain is an account's. Invite the app. Check: the channel is tied `by domain`, a
   partner's message lands on the account and on the contact with that address; note whether
   `users.info` gave the partner's email. A partner whose domain is no account's: their first
   message waits on From outside.
6. **Alerts.** Switch on Deal won, in Slack with a public channel; win a deal: the card shows its
   facts and Open, Take it; Open opens the deal. Pick a private channel in a flow, then take the
   app out of it: the alert log names the channel and says to invite the app; `/invite` it and post
   again: sent. A flow with Once a day on a
   changing deal: the second change is Held in the log.
7. **The free plan's 90 days.** On the free workspace, a channel with messages older than 90 days
   (if any): note whether history answers `is_limited`, and that nothing older is read.
