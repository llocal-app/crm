# Google Workspace: what the CRM calls, as Google's documents say

Read from Google's own documents on 2026-12-06. `base/engine/connect.go`,
`base/engine/gmail.go` and `engine/google.go` make these calls and no others, to these hosts only: `accounts.google.com`,
`oauth2.googleapis.com`, `openidconnect.googleapis.com`, `gmail.googleapis.com`,
`www.googleapis.com`. Where a document did not say something, it is marked *not confirmed*.

## The customer's own app

- A project in Google Cloud's console, the Gmail API and the Calendar API switched on, an
  OAuth consent screen, and an OAuth client of type **Web application** whose authorized
  redirect URI is the CRM's `/api/connect/return`.
- **The consent screen's Get started** asks, in turn: the app's name and a user support email
  (the signed-in person's own address, or a Google Group they manage); the audience; contact
  information, an address Google writes to about the app; and agreement to the Google API
  Services User Data Policy, then Create. (developers.google.com/workspace/guides/configure-oauth-consent,
  support.google.com/cloud/answer/15544987, read 2026-12-08)
- **The client's secret** is shown only when the client is made: download its JSON then.
  (developers.google.com/identity/protocols/oauth2/web-server)
- **User type.** *Internal* restricts the app to the users of the Google Cloud organisation it
  belongs to; anyone else is refused with `org_internal`. It needs no verification by Google.
  A personal gmail.com account belongs to no organisation, so it can't use Internal.
  (support.google.com/cloud/answer/15549945)
- **Personal** is the type for one person's own use: no verification, no cap, no 7-day end and no
  warning screen. Only the Google account that made the app can connect. One page, the Personal
  mode onboarding page, makes the project and a Web client with its redirect URI, and shows the
  client's file once. The type is for good: an app of another type can't become Personal, nor a
  Personal one anything else. Setup offers it first to one person with a gmail.com address.
  (support.google.com/cloud/answer/15549945, support.google.com/cloud/answer/15544987; read through
  a search on 2026-12-23, not on the pages, and *not walked yet* with this CRM)
- **Testing.** An app of user type External in publishing status *Testing* is issued refresh
  tokens that expire 7 days after consent, unless it asks only for `openid`, `email` and
  `profile`; any Gmail scope keeps the 7 days. Up to 100 test users, listed on the consent
  screen; they see an "unverified app" warning. Where the token's answer says when it ends
  (`refresh_token_expires_in`), the CRM keeps that as `connection.expires_at` and shows it.
  (developers.google.com/identity/protocols/oauth2, support.google.com/cloud/answer/15549945)
- **Publish app**, under Audience, ends the 7 days for whoever connects after it, with no review:
  the warning screen stays, and at most 100 people can ever connect. (support.google.com/cloud/answer/7454865,
  support.google.com/cloud/answer/13464323, read as above)
- A refresh token also stops working when the person revokes access, after six months unused,
  after a password change (with Gmail scopes), and past 100 refresh tokens per account per
  client, the oldest going first without warning.
- **The client file** downloaded from the client's page is JSON with a top-level `web` holding
  `client_id`, `client_secret`, `redirect_uris`, `auth_uri` and `token_uri`
  (github.com/googleapis/google-api-python-client/blob/main/docs/client-secrets.md). The secret
  can be downloaded only when the client is made. The CRM keeps the id and the sealed secret,
  and refuses a file whose redirect URIs lack its return address.

## Sign-in (OAuth 2.0 for web server apps)

- Authorize: `https://accounts.google.com/o/oauth2/v2/auth` with `client_id`, `redirect_uri`,
  `response_type=code`, `scope`, `state`, `access_type=offline` (for a refresh token),
  `prompt=consent`, `include_granted_scopes=true`, `login_hint`.
- Token: `POST https://oauth2.googleapis.com/token`; the answer has `access_token`,
  `expires_in`, `refresh_token` (with offline access), `scope`, `token_type`, and `id_token`
  when `openid` was asked. Refresh with `grant_type=refresh_token`. `invalid_grant` means the
  token expired or was revoked: the person connects again.
- Revoke: `POST https://oauth2.googleapis.com/revoke` with `token` (an access or refresh token;
  revoking either revokes the grant). 200 on success.
- PKCE: documented for installed apps; *not confirmed* for web server clients, so the CRM
  relies on its client secret and its one-time state there.
- The address that connected: scope `openid email`; the CRM asks
  `https://openidconnect.googleapis.com/v1/userinfo` (the discovery document's
  `userinfo_endpoint`; the exact value is *not confirmed* verbatim) for `email`.

## Scopes

`openid`, `email`, `https://www.googleapis.com/auth/gmail.readonly` (restricted),
`https://www.googleapis.com/auth/gmail.send` (sensitive),
`https://www.googleapis.com/auth/calendar.events`,
`https://www.googleapis.com/auth/calendar.freebusy`. Restricted and sensitive scopes are what
make an External app need Google's verification; Internal needs none.

## Gmail API v1 (`https://gmail.googleapis.com/gmail/v1/users/me`)

- `GET /profile`: `emailAddress`, `messagesTotal`, `threadsTotal`, `historyId`. Where a mailbox
  starts: its history id now.
- `GET /history?startHistoryId=&historyTypes=messageAdded&maxResults=`: `history[]` (each `id`
  and `messagesAdded[].message`), `nextPageToken`, `historyId`. Records come after the start;
  the CRM keeps the last record's id as its position while more wait. An out-of-date start
  answers **404**: start again from now. A history id is valid for at least a week, sometimes
  only hours.
- `GET /messages?q=&maxResults=&pageToken=`: `messages[]` of `id` and `threadId` only,
  `nextPageToken`. `maxResults` up to 500. `q` takes `after:` and `before:` in epoch seconds
  (a date alone means midnight Pacific), and `rfc822msgid:`.
- `GET /messages/{id}?format=full`: `id`, `threadId`, `labelIds`, `historyId`, `internalDate`
  (epoch ms), `payload` (MessagePart: `mimeType`, `filename`, `headers[{name, value}]`,
  `body{attachmentId, size, data}`, `parts[]`), `sizeEstimate`. `format=metadata` gives
  headers, `format=raw` the RFC 2822 message base64url in `raw`.
- `GET /messages/{id}/attachments/{attachmentId}`: the bytes base64url in `data`; the CRM
  decodes them as a stream.
- Send: `POST https://gmail.googleapis.com/upload/gmail/v1/users/me/messages/send?uploadType=multipart`,
  the metadata (`threadId`) then the message as `message/rfc822`. A message joins a thread when
  `threadId` is given, `References` and `In-Reply-To` follow RFC 2822, and the `Subject`
  matches. Gmail sends a message under a Message-ID of its own.
- `GET /settings/sendAs`, which `gmail.readonly` allows: the addresses the person may write as,
  each `sendAsEmail`, `displayName`, `isPrimary`, `isDefault` and `verificationStatus` (`accepted`
  once verified). One with a relay of its own (`smtpMsa`) goes out through that relay, which may
  give the message a third id: so a first letter names itself in `References`, and each id it was
  written or kept under is matched. (developers.google.com/workspace/gmail/api/reference/rest/v1/users.settings.sendAs)
- **Limits:** 6,000 quota units a minute per user per project, 1,200,000 per project.
  `messages.list` 5, `messages.get` 20 (60 with `full` or `raw`), `history.list` 2,
  `messages.send` 100, `getProfile` 1. Too many answers **429**, or **403** with reason
  `userRateLimitExceeded` / `rateLimitExceeded`; back off from one second, growing.
  A first sync of 1,000 messages costs about 61,000 units, so a mailbox is read back over
  about ten minutes of calls at most; the CRM waits whenever Gmail asks it to.
  (developers.google.com/gmail/api/reference/quota)

## Calendar API v3 (`https://www.googleapis.com/calendar/v3`)

- `GET /calendars/primary/events?syncToken=` (or a first read with `timeMin`): `items[]`,
  `nextPageToken`, and `nextSyncToken` on the last page. `syncToken` can't be combined with
  `timeMin`, `timeMax` and the like. An expired token answers **410 Gone**: read in full again.
- `POST /calendars/primary/events?conferenceDataVersion=1&sendUpdates=all` with
  `conferenceData.createRequest{requestId, conferenceSolutionKey{type: "hangoutsMeet"}}` makes
  a Meet link, given back as `hangoutLink` and in `conferenceData.entryPoints[]`; it may be
  `pending` at first. `PATCH /calendars/primary/events/{id}` changes one (three quota units).
- `POST /freeBusy` with `timeMin`, `timeMax`, `items[{id}]`: `calendars{id}.busy[{start, end}]`.

- What capture reads of an event: `visibility` (`private` and `confidential` are never
  captured), `organizer.self` and each attendee's `self` and `responseStatus` (the person's own
  answer), each attendee's `displayName`, and a conference's `entryPoints[]` of
  `entryPointType` `video`, where a Zoom meeting added by its add-on keeps its link. Of a
  message it reads `List-Id` and `List-Unsubscribe` besides the headers a loop is known by, and
  `labelIds`: a stranger's first mail that Gmail filed under `CATEGORY_UPDATES`,
  `CATEGORY_PROMOTIONS`, `CATEGORY_SOCIAL` or `CATEGORY_FORUMS` is not kept. `SPAM` and `TRASH`
  are never read. A form's mail, sent by a machine or from an address of the company's own with
  one person outside in `Reply-To`, is that person's.

## What only real accounts can prove

A consent screen of type Internal accepting the scopes above without review; Gmail keeping the
Message-ID the CRM writes or giving its own (the CRM reads back the one kept either way); the
history and sync tokens' real lifetimes; the Meet link's `pending` state; the 7-day expiry in
Testing mode; an app of type Personal, from its page to a mailbox still connected after a week; a
letter written as an address at the person's own domain, through that domain's relay, signed for
it and its answer in its thread.

## Proven against a real Google account (December 10, 2026)

A Google Cloud project in Testing mode, its client given to a CRM whose only mail was this one
mailbox: its owner's personal Gmail, connected with every scope above. It was driven through the
CRM's own API and screens, as its Admin; the times Google kept were read from Google's answers
and from Google Calendar itself. Mail went only to the owner's own addresses.

The first sync read 90 days back, 648 messages, in about seven minutes of work, with no 429 and
no failed week; what it kept took 0.8 MB of the file and the server stayed near 60 MB of memory.
Capture's decisions, before and after what this found:

| Decision | As built | Now |
|---|---|---|
| Two-way: kept, the owner's alone, offered to file or make a lead | 262 messages | 283 messages, 154 threads |
| A stranger who wrote first: held a fortnight | 36 messages, 31 threads | 3 messages, 2 threads |
| Noise: a list, an automatic reply, a machine's address | 208 | 257 |
| A stranger's first mail Gmail filed under Updates and the like | (held) | 6 |
| A stranger's mail older than a fortnight | 99 | 56 |
| Internal; never captured; someone the CRM knows | 43; 0; 0 | 43; 0; 0 |

What it found, each now with its test (`TestCaptureKeepsWhatIsSalesAndNothingElse`,
`TestMailAPersonWroteFromTheirOwnGmailIsTwoWay`):

- Mail the owner wrote from the Gmail address itself to someone outside was judged as a
  stranger writing first, and read back older than a fortnight it was dropped: 13 such messages
  and the 8 answers to them. The mailbox's own address is now the person's, and an answer read
  back before what it answers (the read back goes newest first) asks the mailbox who wrote that.
- Google's own notices come from `<service>-noreply@google.com` (`cloudplatform-noreply`,
  `payments-noreply`, `drive-shares-dm-noreply`), which the machine addresses did not cover: 23 of
  the 31 held threads.
- Receipts, alerts, statements and a vendor's support system wrote from addresses no rule can
  name. Gmail had filed every one of them under Updates, and every person who wrote first under
  Primary (`CATEGORY_PERSONAL`): a stranger's first mail Gmail filed away is no longer held.

Then, from a contact made for an outside address of the owner's:

| Done here | Google answered | Seen at Google |
|---|---|---|
| Mail from the contact's record, copied to the owner's company address | sent; Gmail kept its own Message-ID, which the CRM took | one message, labelled `SENT` and `INBOX`: the copy that came back was not a second one |
| The next syncs | the message in history | read as already kept: one item, on the contact |
| Reply all from that thread | sent in Gmail's thread, found by `rfc822msgid:` | one thread of two messages; one conversation here |
| A sequence of one step | sent once, its unsubscribe line in the words and `List-Unsubscribe` in the headers | one message |
| An event with the contact, Dec 14, 17:00 UTC, 30 minutes | `10:00:00-07:00`, `timeZone` America/Denver, the contact `needsAction`, and a Meet link Google added by itself, which the CRM kept | 10:00 to 10:30 Mountain |
| Moved here to 18:00 for an hour | PATCH: `11:00:00-07:00` to `12:00:00-07:00` | 11:00 to 12:00 |
| Cancelled here | DELETE | gone |
| An event made in Google Calendar with the contact, Dec 15, 14:00 Mountain | the next sync, two minutes on | on the contact at 21:00 UTC, with its Meet link |
| A booking page, weekdays 9 to 5 | freeBusy: that hour busy | Dec 15 offers 9:00 to 13:30 and 15:00 to 16:30 |
| That event deleted in Google Calendar | the next sync: `cancelled` | the event in the bin here; the page offers 14:00 again |

Google's answers differ from the stand-in's in three places it now copies or the tests now use:
a read back lists the person's sent mail too; `format=raw` is the whole message with every
header; every message carries a category label. A fourth the CRM already read right: an
event's times come back in the calendar's own zone with its offset, whatever zone they were
sent in, and Google may add a Meet link nobody asked for.
