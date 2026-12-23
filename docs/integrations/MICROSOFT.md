# Microsoft 365: what the CRM calls, as Microsoft's documents say

Read from learn.microsoft.com on 2026-12-06. `base/engine/connect.go`,
`base/engine/outlook.go` and `engine/microsoft.go` make
these calls and no others, to these hosts only: `login.microsoftonline.com`,
`graph.microsoft.com`, and an upload session's own address at `outlook.office.com`. A link Graph gives (`@odata.nextLink`, `@odata.deltaLink`) is followed
only when it is Graph's own. Where a document did not say something, it is marked *not
confirmed*.

## The customer's own app

- An app registration in the customer's own Entra tenant, for accounts in that directory only,
  with the CRM's `/api/connect/return` as a redirect URI of type Web, and delegated permissions
  `openid`, `email`, `offline_access`, `User.Read`, `Mail.ReadWrite` (a draft is a message
  made in the mailbox, and an upload session needs it), `Mail.Send`, `Calendars.ReadWrite`. `Mail.Read` needs no admin consent; `Calendars.ReadWrite` delegated
  needs none either (from the permissions reference's summary). *Not confirmed* from the page
  itself: `Mail.Send` and `User.Read`, and that a personal account (outlook.com) can't sign in
  to a single-tenant app (the supported-accounts page answered 404); Setup says it can't.
- **No secret crosses.** The CRM makes an RSA key and a self-signed certificate; the Admin
  uploads the certificate under Certificates & secrets (or as a `keyCredentials` entry of type
  `AsymmetricX509Cert`). The upload formats the portal takes are *not confirmed* from the page;
  the CRM gives PEM.

## Sign-in (authorization code flow, v2.0)

- Authorize: `https://login.microsoftonline.com/{tenant}/oauth2/v2.0/authorize` with
  `client_id`, `response_type=code`, `redirect_uri`, `scope` (with `offline_access` for a
  refresh token), `state`, `code_challenge` and `code_challenge_method=S256`, `prompt`,
  `login_hint`.
- Token: `POST https://login.microsoftonline.com/{tenant}/oauth2/v2.0/token`, the code with
  `code_verifier`; in place of a secret, `client_assertion_type=urn:ietf:params:oauth:client-assertion-type:jwt-bearer`
  and `client_assertion`, which "can be used anywhere a client secret would be used", refreshes
  included. The answer: `access_token`, `token_type`, `expires_in`, `scope`, `refresh_token`,
  `id_token`. A refresh token that expired or was revoked answers `invalid_grant`: the person
  connects again. (The AADSTS codes are not on these pages.)
- **The client assertion** (certificate-credentials page): header `alg` PS256, `typ` JWT,
  `x5t#S256` the certificate's base64url SHA-256 thumbprint; claims `aud` the token endpoint,
  `iss` and `sub` the client id, `jti` a unique id, `nbf`, `iat`, and `exp` five to ten minutes
  on. Signed RSA-PSS. (The auth-code page's example uses RS256 and `x5t`; the certificate page
  is the more specific, and the CRM follows it.)
- There is no call that revokes one delegated token; the CRM drops its refresh token when a
  mailbox is disconnected, and the person removes the app's consent at Microsoft to forget the
  rest. Setup says so.
- The address that connected: `GET https://graph.microsoft.com/v1.0/me` gives `mail` and
  `userPrincipalName` (needs `User.Read`).

## Mail (`https://graph.microsoft.com/v1.0/me`)

- Delta, per folder (there is no delta across folders): `GET /mailFolders/{inbox|sentitems}/messages/delta`,
  `$select`, `$filter` only `receivedDateTime ge|gt`, `Prefer: odata.maxpagesize=`;
  `@odata.nextLink` while a round is read, `@odata.deltaLink` at its end. A removed message
  comes as `@removed` (`reason: deleted`). The CRM starts each folder's delta with
  `receivedDateTime ge` now, so its first round is empty, and keeps both delta links as the
  mailbox's position.
- A first sync's week: `GET /messages?$filter=receivedDateTime ge {from} and receivedDateTime lt {to}&$orderby=receivedDateTime desc&$top=20`
  (`$top` 1 to 1,000; the `$orderby` property leads the `$filter`, or Graph answers
  `InefficientFilter`).
- A message: `id`, `internetMessageId`, `conversationId`, `subject`, `from`, `toRecipients`,
  `ccRecipients`, `receivedDateTime`, `body{contentType, content}`, `hasAttachments`, `webLink`,
  `isDraft`, `internetMessageHeaders` (only when selected). `Prefer: outlook.body-content-type="text"`
  asks for text; one page says bodies come only as HTML, so the CRM turns HTML into text itself.
  The copy in Sent Items has no headers, answers on Microsoft Q&A say (*not confirmed*), so it
  doesn't say what it answers: a reply written in Outlook from a support mailbox isn't put on
  its case.
- Attachments: `GET /messages/{id}/attachments?$select=id,name,size`, each read from
  `/attachments/{id}/$value`. The whole message: `GET /messages/{id}/$value`.
- Sending: `POST /sendMail` answers 202 with no body and no message id, so the CRM makes a
  draft (`POST /messages`, or `POST /messages/{id}/createReply` for a reply in its thread),
  attaches files (`POST /messages/{id}/attachments`, `#microsoft.graph.fileAttachment`), and
  sends it (`POST /messages/{id}/send`, 202): the draft says the `internetMessageId` it goes
  with. Custom headers (`internetMessageHeaders`) must start `x-`. A file under 3 MB goes in
  that one call; from 3 MB (to 150 MB, though a message is 35 MB at most unless an admin raises
  it) through an upload session: `POST /messages/{id}/attachments/createUploadSession` with
  `{"AttachmentItem": {"attachmentType": "file", "name", "size"}}` answers 201 with an
  `uploadUrl` at `https://outlook.office.com` (pre-authenticated: it is sent no
  `Authorization` header), to which the file is `PUT` in pieces of at most 4 MB with
  `Content-Range: bytes {start}-{end}/{total}`; 200 with `nextExpectedRanges` until the last,
  201. Then the draft is sent as any other. (learn.microsoft.com/graph/outlook-large-attachments,
  read 2026-12-06.) A letter's files are 25 MB at most here.

## Calendar

- `GET /calendarView/delta?startDateTime=&endDateTime=`, then its `@odata.deltaLink`; no
  `$select` or `$filter`. Removed events come as `@removed`.
- `POST /events` with `isOnlineMeeting: true` and `onlineMeetingProvider: "teamsForBusiness"`
  makes a Teams meeting; its link is `onlineMeeting.joinUrl`. `PATCH /events/{id}` changes one;
  keep the meeting's part of the body when changing the body, or the meeting is lost.
- `POST /calendar/getSchedule` with `schedules`, `startTime`, `endTime`,
  `availabilityViewInterval`: `scheduleItems[]` with `status` (busy, free, tentative, ...).
  Not for personal accounts.

- What capture reads of an event: `sensitivity` (`private`, `personal` and `confidential` are
  never captured), `responseStatus.response` (the person's own answer: `organizer`,
  `accepted`, `tentativelyAccepted`), and each attendee's `emailAddress.name`. Of a message's
  `internetMessageHeaders` it reads `List-Id` and `List-Unsubscribe` besides those a loop is
  known by.

## Limits

- A **429** carries `Retry-After` in seconds: wait that long. The CRM moves the slice to then.
- Outlook: 10,000 requests in 10 minutes and four at once per app and mailbox, 150 MB uploaded
  in 5 minutes (from the throttling-limits page's summary).

## Teams channels

Read from Microsoft's documents on 2026-12-06. Office 365 Connectors in Teams, incoming webhooks
among them, were retired in May 2026 (learn.microsoft.com/en-us/microsoftteams/platform/webhooks-and-connectors/how-to/add-incoming-webhook,
updated 2026-10-28). What a company sets up today is a workflow per channel:

- In the channel: More options (…), **Workflows**, the template **"Send webhook alerts to a
  channel"**, the team and channel, Save, and copy the webhook link it gives. No premium licence
  is needed. (same page; support.microsoft.com, "Send messages in Teams using incoming webhooks")
- Its trigger, "When a Teams webhook request is received", takes a POST; set to *Anyone*, the
  `sig` in the address is the only secret, so the CRM keeps the whole address sealed and never
  shows it again (learn.microsoft.com/en-us/connectors/teams/).
- The body: `{"type":"message","attachments":[{"contentType":"application/vnd.microsoft.card.adaptive","contentUrl":null,"content":{AdaptiveCard}}]}`.
  Teams shows Adaptive Cards up to 1.6; a webhook's card takes every element but
  `Action.Submit`, so the CRM's link back is `Action.OpenUrl`, in a card of version 1.4
  (learn.microsoft.com/en-us/microsoftteams/platform/task-modules-and-cards/cards/cards-reference).
  28 KB a message; more than 4 requests a second is throttled with 429.
- The answer on success is *not confirmed* (no page says 202): any 2xx is taken as sent.
- The address is not given on Microsoft's pages. Others' posts give
  `https://<env>.environment.api.powerplatform.com:443/powerautomate/automations/direct/.../workflows/<id>/triggers/manual/paths/invoke?api-version=1&sp=...&sv=1.0&sig=...`,
  and say the older `*.logic.azure.com` addresses stopped at the end of November 2025. The CRM
  takes only `https` addresses under `.environment.api.powerplatform.com`, and calls nothing else
  for Teams.
- A workflow belongs to whoever made it: if they leave it can stop. Setup says to add a co-owner.
- Posting through Graph (`POST /teams/{id}/channels/{id}/messages`) is delegated only
  (`ChannelMessage.Send`); its application permission is for migration alone
  (learn.microsoft.com/en-us/graph/api/channel-post-messages). So a card to a channel needs no
  Microsoft connection; Teams meeting links stay the calendar's (above).
- Commands typed inside Teams would need a bot app of the company's own; they are for a later
  version, and Connections says so (`teams.commands: false`).

What only a real tenant can prove: the workflow's address shape and its answer; a card of
version 1.4 with `Action.OpenUrl` drawn as written; private and shared channels.

## What only real accounts can prove

An app registration accepting the certificate the CRM makes and its PS256 assertion; the
delegated permissions' consent without an admin; a draft's `internetMessageId` before it is
sent; delta links' lifetimes; Teams links on a tenant with Teams; personal accounts refused; which
headers a message in Sent Items has.
