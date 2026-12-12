# Zoom: what the CRM calls, as Zoom's documents say

Read from Zoom's own documents on 2026-12-06 (developers.zoom.us, its reference read from the
Markdown copies at developers.zoom.us/docs/api/meetings.md and users.md, and support.zoom.com),
the move and delete calls on 2026-12-09, and then proven against a real free account (the last
section). `engine/zoom.go` makes these calls and no others, to `zoom.us` and its subdomains only.
Where neither a document nor the account said something, it is marked *not confirmed*.

## The company's own app

- Still named a **Server-to-Server OAuth app**. In Zoom's App Marketplace: Developers, Created
  Apps, Build an app, Server-to-Server OAuth app. Its App Credentials are the **Account ID**,
  **Client ID** and **Client Secret**; then Information, Scopes, and **Activation**: no token
  is given before it is activated, and deactivating it stops its tokens. The Information page
  takes a short description, a company name and the developer contact's name and email; the
  name and email are required for activation. Add Scopes is a search; the guide shows each
  scope's string beside its plain words, since the picker's own wording is *not confirmed*.
  (developers.zoom.us/docs/internal-apps/create/, read again 2026-12-08)
- Making one needs the role permission to view and edit Server-to-Server OAuth apps, and the
  permission of each scope; an admin's scopes need an admin's role, and are taken off the app if
  its maker's role is lowered.
- A free (Basic) account can make one, with every scope the CRM asks for, and activate it
  (December 9, 2026), though Zoom's forum said Basic accounts lack the scopes. Pro is still the
  least plan that does everything: who came, recordings and transcripts need it.

## The token

`POST https://zoom.us/oauth/token` with `Authorization: Basic base64(client_id:client_secret)`
and the form `grant_type=account_credentials&account_id=...`. It answers `access_token`,
`token_type: bearer`, `expires_in` (an hour), `scope` and `api_url`. There is no refresh token:
another is asked for, and a new one does not end the old. (docs/internal-apps/s2s-oauth/) The
CRM keeps the token sealed on the connection until a minute before it ends. Such an app names a
user by id or email, never `me` (docs/api/using-zoom-apis/).

Bad credentials answer 400 `{"reason":"Invalid client_id or client_secret","error":"invalid_client"}`,
a deactivated app 404 `{"reason":"The application is disabled","error":"invalid_client"}`
(from Zoom's forum and blog, *not confirmed* on a reference page). The CRM treats a refused token
as a connection to make again.

## Calls, scopes and plans

Base `https://api.zoom.us/v2`. Scopes are the granular ones, `:admin` for this kind of app.

| Need | Call | Scope | Rate | Plan |
|---|---|---|---|---|
| Test; who here is a Zoom user, and on which plan; whether Zoom can host everyone a booking page books | `GET /users?status=active&page_size&next_page_token`: each user's `email` and `type` (1 Basic, 2 Licensed) | `user:read:list_users:admin` | Medium | any |
| A meeting for an event or a booking | `POST /users/{email}/meetings` answers 201 with `id`, `uuid`, `join_url`, and the `topic`, `start_time`, `duration` and `timezone` it keeps | `meeting:write:meeting:admin` | Light; 100 a host a day | any |
| The meeting moved or renamed with its event | `PATCH /meetings/{id}` with `topic`, `start_time` (UTC, ending `Z`), `duration`, `timezone`: 204; a `start_time` gone by is ignored | `meeting:update:meeting:admin` | Light; 100 a meeting a day | any |
| The meeting gone with its event | `DELETE /meetings/{id}`: 204; 404 `code 3001` when Zoom has it no more | `meeting:delete:meeting:admin` | Light | any |
| A person's finished meetings | `GET /report/users/{email}/meetings?from&to&type=past` (dates, a month at most, in the last six months; only meetings two or more people joined) | `report:read:user:admin` | Heavy | Pro or higher |
| Who came, and for how long | `GET /past_meetings/{uuid}/participants`: `name`, `user_email`, `join_time`, `leave_time`, `duration` (seconds), one row each time someone joins | `meeting:read:list_past_participants:admin` | Medium | Pro or higher |
| The recording, its link and its files | `GET /meetings/{uuid}/recordings`: `share_url`, `recording_files[]` with `file_type` (MP4, M4A, TRANSCRIPT, CHAT, ...), `download_url`, `play_url` | `cloud_recording:read:list_recording_files:admin` | Light | Pro or higher, with cloud recording |

- A UUID that starts with `/` or holds `//` is encoded twice in a path; the participants and
  transcript pages say any `/`, so the CRM encodes twice whenever there is one.
- A download is `GET download_url` with `Authorization: Bearer`, following its redirect. The CRM
  follows redirects only to Zoom's own hosts, and fetches nothing at any other host a file or a
  page names. The transcript is WebVTT; the CRM keeps its words without numbers and times.
- Pages: `next_page_token`, good for 15 minutes; `page_size` 30 unless set. The CRM asks for 100;
  that 300 is the most is *not confirmed*. The token is sent as a value, never followed as an
  address.
- Errors are `{"code": ..., "message": ...}`. 400 with `code 200` and "Only available for Paid
  or ZMP account: {account id}." is the plan's limit: the CRM says Pro is needed and keeps the
  meeting links working. 401 with `code 124` or `4700` is a token Zoom no longer takes: asked
  for again once, then the connection is made again. 400 with `code 4711` and "Invalid access
  token, does not contain scopes:[meeting:read:meeting, meeting:read:meeting:admin]." is a
  scope the token lacks: a token kept from before the scope was added lacks it too, so a new
  one is asked for once, and then the CRM names the `:admin` scope to add. A meeting for someone
  who isn't a user in the account is 404 `code 1001`. Any other refusal is said to whoever asked,
  in Zoom's words; Zoom failing on its side is a failure of the CRM's to try again.

- Capture matches who came by `user_email`; one with none, by the same name on the invite of
  the meeting's event (an event whose place or words hold `zoom.us/j/<number>` or
  `confno=<number>`), or as the lead or contact whose number their `name` is when they dialled
  in. A meeting whose guests are only names, with no invite, is not read further until its
  host says so: its recording and transcript are asked for only then.

## A free account

Meeting links (and users) work on every plan. Reports, who came and recordings need "Pro or
higher"; transcripts need a Pro, Business, Education or Enterprise account with cloud recording
on, in English, from cloud recordings only (support.zoom.com, KB0065911). So on a free account
the CRM makes links and says, under Connections, why no finished meetings arrive.

A Basic user's meeting ends after 40 minutes: Zoom's own Meetings page says "Your current Basic
plan allows you to schedule meetings for up to 40 minutes each", and still schedules a longer one.
A user's `type` is 1 on Basic. The CRM makes a longer meeting all the same, and says so in amber
where its length is chosen: the event form (from `GET /api/zoom/me`, also the `zoom_host` tool)
and a booking page's lengths.

## Limits

Per account, shared by every app in it (docs/api/rate-limits/): Light 4 a second on a free
account, 30 on Pro; Medium 2 and 20; Heavy 1 and 10, with Heavy calls also limited per day
(Pro 30,000). A 429 says so in words; `Retry-After` is in Zoom's forum as seconds or as a time,
and sometimes missing (*not confirmed*). The CRM waits what it says, or a minute.

## What only a real account can prove

What a Pro account answers: the report's shape and its delay after a meeting ends; one
participant's rows when they rejoin; a transcript's redirect host. And the 429 headers.

## Proven against a real Zoom account (December 9, 2026)

A free (Basic) Zoom Workplace account with one user, its Server-to-Server OAuth app given the
CRM's eight scopes and activated, connected to a CRM with nothing in it, whose company time is
Denver's. It was driven through the CRM's own API, its tools and its screens, as its Admin, as a
stranger on a booking page, and as the test company's people. Zoom's answers are as it gave them;
the times in the last column were checked on Zoom's own Meetings page, which shows UTC.

| Done here | Zoom answered | On Zoom's own list |
|---|---|---|
| Test | a token holding the eight scopes; one user, of `type` 1 | |
| `zoom_link` (through the CRM's MCP door) on the host's event, Dec 11, 17:00 UTC, 45 minutes | 201: meeting 81000000001, `start_time` 2026-12-11T17:00:00Z, `duration` 45, the topic, `timezone` UTC; the join link at `us05web.zoom.us` | |
| That event moved to 18:00 for an hour and renamed, here | PATCH 204 | Dec 11, 18:00–19:00, the new name |
| An event typed as 09:00 in Tokyo (`+09:00`), with `zoom_link` | 201: 81000000002 at 2026-12-16T00:00:00Z, 50 minutes | Dec 16, 00:00–00:50 |
| The event form's Zoom link chip, on an account | 201: 81000000003 at 2026-12-10T16:00:00Z, 30 minutes; Join on the timeline | Dec 10, 16:00–16:30 |
| A stranger in Tokyo books the host's Zoom page, 45 minutes | 201: 81000000004 at 2026-12-14T17:00:00Z, "Intro call with Kenji Sato"; the booker's page (02:00 Tokyo time), the host's event and the calendar file carry the link | |
| The booker moves it, then the host moves it | PATCH 204, PATCH 204 | |
| The booker cancels | DELETE 204; the binned event's link and the meeting's ref go | absent |
| A stranger in Berlin books; the host cancels from the event | 201: 81000000005 at 2026-12-15T16:00:00Z; DELETE 204 | absent |
| `zoom_link` on an event of Sam's, who isn't a Zoom user | 404 `code 1001` "User does not exist: sam@…" | the CRM says so, and makes nothing |
| A booking page of Zoom for Luis, who isn't one | his address not in the users list | refused where its link is chosen, by name |
| The event form opened by the host, then by Sam (`GET /api/zoom/me`) | the host's `type` 1 | Host: Zoom hosts, 40 minutes; Sam: why it can't |
| Booking pages in their editor | the same list | the host's 45-minute length: Basic's 40 minutes said; Sam's page: Zoom off, with why |
| The users list asked three times within a second | the third: 429, "You have reached the maximum per-second rate limit for this API." (Medium is 2 a second on a free account) | the editor's advice left out that once, nothing failed |
| Finished meetings, read every 15 minutes | 400 `code 200` "Only available for Paid or ZMP account: {account id}." | Connections: Working, the Pro line in amber, no failure and no Try again |
| A call needing a scope the app lacks | 400 `code 4711` "Invalid access token, does not contain scopes:[meeting:read:meeting, meeting:read:meeting:admin]." | |

What this found, each now with its test (`TestAZoomMeetingFollowsItsEvent`,
`TestZoomSaysWhatItHostsAndForHowLong`, `chat.spec`):

- A moved booking never reached Zoom: the first move here left Zoom's meeting at 17:00 while the
  CRM said 18:00, and a cancel left the meeting at Zoom. Each meeting now follows its event
  (`zoom_event`), whoever changes it, and the app needs the two scopes that allow it; Test names
  any scope the app lacks.
- A booking page of Zoom for someone who isn't a Zoom user promised the stranger a video call and
  booked none. It is now refused where it is chosen, and a page whose host Zoom no longer has says
  so in its editor.
- Zoom refusing a meeting answered the person "Something went wrong" (500). Zoom's refusal is now
  said to whoever asked, a missing scope named, and a token kept from before a scope was added is
  replaced once.
- A person could make a Zoom link only through an agent's tool: the event form had no Zoom choice.
- Zoom's Basic plan ends a meeting after 40 minutes, which nothing said. It is now said in amber
  where a length is chosen, and never refused.

Walked again on 2026-12-11 by an agent, against a free account whose one user was another address
than the CRM owner's (a gmail.com) sign-in. What it found, each with its test
(`TestAnAdminLinksSomeoneToAZoomUser`, `chat.spec`):

- Nobody here could host: Zoom knows a person by their address, and hers was no user's. An Admin
  now links a person to one of the account's users (`zoom_host`), on Zoom's card or with
  `zoom_link_person`; on an account of one user it is one press, offered beside the composer's
  Zoom chip too.
- Test said "1 Zoom users", which confirmed nothing. It now says the account owner's address.
- A Basic account let the app take the report scopes, and nothing said who came needs Pro. An
  account whose every user is on Basic is now said to need it at Test.

Zoom's own words differ from its documents in two places the stand-in now copies: the plan's
limit is "Only available for Paid or ZMP account: {account id}." with HTTP 400, and a missing
scope is HTTP 400 with `code 4711`, not 401. The three meetings left were deleted at the end through the CRM, each
event put in the bin (DELETE 204 each); one brought back from the bin had no link.
