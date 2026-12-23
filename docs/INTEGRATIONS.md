# Connecting anything

The CRM talks to other systems three ways, all set up in Setup, API and webhooks (or by the
company's own AI agent, with the tools named below):

| Way | What it is | Setup | Tools |
|---|---|---|---|
| Calls out | A flow sends a record to an address of yours, signed, and tries again by itself | Calls out | `make_call_address`, `send_changes`, `call_log`, `resend_call`, `start_call_address` |
| Addresses in | Something outside posts JSON to an address here, and it becomes records | Addresses in | `try_inbound`, `make_inbound`, `inbound_log`, `new_inbound_address` |
| Keys | A machine uses the CRM's API with one of its roles | Keys | `make_key`, `list_keys`, `revoke_key` |

Zapier, Make, n8n and a company's own code use the same three: "Webhooks by Zapier", Make's
HTTP module and n8n's Webhook and HTTP Request nodes each take an address and a header.

Every secret (an address's signing secret, an address in, a key) is shown once, with Copy,
and kept only sealed or as a hash. An agent that makes one is never told it: its answer's
`url` opens the page that shows it once, for its person to copy.

## Calls out

An address is a name and an `https` address outside, which must be public: a name that
resolves to a private, loopback or link-local address is refused, as is a redirect to another
host. A flow's Call step sends it the record; Send changes (`send_changes`) makes, for each
object you pick, a flow that sends every change of its records, the way other CRMs' webhook
subscriptions do. Those flows are ordinary flows: switch one off, or add an If, in Flows.

### What is sent

A `POST` of JSON, at most 10 seconds:

```http
POST /crm HTTP/1.1
Content-Type: application/json
User-Agent: llocal-crm
X-CRM-Delivery: 812.0
X-CRM-Timestamp: 1765033200
X-CRM-Signature: sha256=5d1f…

{
  "flow": "Send leads to Warehouse",
  "run": 812,
  "step": 1,
  "event": "changed",
  "changed": {"status": ["Open", "Working"]},
  "record": {"object": "lead", "id": 4411, "name": "Dana Reyes", "email": "dana@acme.example", "status": "Working", "owner_id": 2, "...": "..."},
  "sent_at": "2026-12-05T15:00:00Z"
}
```

- `event` is `made`, `changed`, `deleted` or `restored`, for a flow a save starts. A deleted
  record is sent as it was when it went to the Recycle Bin.
- `changed` is each field a change changed, before and after; a lookup by the name of what it
  points at. It is left out when nothing is.
- `record` is every field as stored: money in the currency's smallest unit (`1250` for 12.50),
  a lookup as the id it points at, a time as `2026-12-05T15:04:05Z`.

### Headers of your own

An address may be sent headers too, like an `Authorization` its other end asks for: Setup, API and webhooks, open the
address, Headers; or in a flow's Call step. A value is typed once. It is sealed with the address, goes to that address and
no other, and is never shown again: not in Setup, a log, an export or the audit trail, which say its name alone. An
address's own `https` address can't be changed, so another one starts with none. What such an address answers isn't
kept, as some say back what they were sent: later steps may use it while the run lasts, and the log has its status, its
length and what kind of answer it was.

### When a setting changes

A flow about no record may start when a setting changes: the company's settings here. `{{setup.what}}`, `{{setup.did}}`,
`{{setup.name}}` and `{{setup.changed}}`, the names of the settings, say what; a Call step that says nothing of its own sends them as `setup`.
What a setting was or is isn't told.

### Checking the signature

`X-CRM-Signature` is `sha256=` and the hex of HMAC-SHA256, keyed with the address's secret, of
`X-CRM-Timestamp`, a dot, and the body as it arrived. Refuse a timestamp more than five
minutes old, so a call copied later can't be sent again.

Go:

```go
func signed(r *http.Request, body []byte, secret string) bool {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(r.Header.Get("X-CRM-Timestamp") + "." + string(body)))
	want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	at, _ := strconv.ParseInt(r.Header.Get("X-CRM-Timestamp"), 10, 64)
	return hmac.Equal([]byte(want), []byte(r.Header.Get("X-CRM-Signature"))) && time.Since(time.Unix(at, 0)).Abs() < 5*time.Minute
}
```

Node:

```js
import { createHmac, timingSafeEqual } from 'node:crypto';
function signed(headers, body, secret) { // body: the raw Buffer
  const stamp = headers['x-crm-timestamp'];
  const want = Buffer.from('sha256=' + createHmac('sha256', secret).update(`${stamp}.`).update(body).digest('hex'));
  const got = Buffer.from(headers['x-crm-signature'] ?? '');
  return got.length === want.length && timingSafeEqual(got, want) && Math.abs(Date.now() / 1000 - stamp) < 300;
}
```

Python:

```python
import hashlib, hmac, time
def signed(headers, body: bytes, secret: str) -> bool:
    stamp = headers["X-CRM-Timestamp"]
    want = "sha256=" + hmac.new(secret.encode(), stamp.encode() + b"." + body, hashlib.sha256).hexdigest()
    return hmac.compare_digest(want, headers.get("X-CRM-Signature", "")) and abs(time.time() - int(stamp)) < 300
```

### When it doesn't answer

Answer any `2xx` once you have the call. Then:

- A timeout, a refused connection, a `5xx` or a `429` is tried again by itself, after a
  minute, then 5, 15 and 30 minutes, then 1, 2, 4 and 8 hours, for a day, with
  `Retry-After` honoured when it asks for longer. Every try carries the same
  `X-CRM-Delivery` and body, so drop one you have already had. A new timestamp signs each.
- Any other answer (`400`, `401`, `404`, …), a redirect to another host, or an address that
  is no longer public is final: the flow's run fails with the sentence, as any failed step does,
  and its Admins are told.
- The run goes on while a call is tried again; its line in the flow's Runs says where the call
  stands, and leads to the address's log.
- An address whose calls have failed for a day, with no success between, is paused: calls for
  it are held, and the CRM's Admins are told on the bell. Start again, on the address, sends
  what was held. Resend, on any call in the log, sends it again now.

On llocal a CRM nobody has open wakes every 15 minutes, so a wait shorter than that becomes the
next quarter hour.

## Addresses in

An address in is for one object: it makes a record from each post (Make), changes the record
a key finds (Change), or does whichever fits (Make or change). The key is an email field, a
field marked unique, the CRM's own `id`, or the id the sending system gives the record, which
the address remembers. It writes with one of the CRM's roles: the object's access, validation
rules, duplicate rules and flows all apply, as to anything else, and history says it came in
by the address. What it makes is owned by the Admin who made the address, unless the mapping
gives `owner_id`.

The mapping is made by pasting one post as the sender sends it: for each field, pick where in
it the value is (`customer.email`, `items.0.sku`), or a value it always gets. Try shows what the
sample would write, and whether it would make a record, change one, or be refused, before
anything is saved. Values are read as an import reads them: `12.50` and `$12,500.50` are money,
`yes` and `true` a checkbox, most ways of writing a date a date.

### Sending

```sh
curl -X POST 'https://crm.example.com/in/3q9X…' \
  -H 'Content-Type: application/json' \
  -d '{"customer": {"email": "dana@acme.example", "first": "Dana", "last": "Reyes"}}'
```

The body is a JSON object, a list of up to 100 of them, or a form's fields
(`application/x-www-form-urlencoded`). The answer:

- one object: `200` and `{"outcome": "made", "id": 4411}` (or `changed`), or `400` and the
  sentence that says why it was refused;
- a list: `200` and `{"records": [{"outcome": "made", "id": 4411}, {"outcome": "refused", "said": "…"}]}`;
- `401` when the signature doesn't match, `404` for no address, `413` over 256 KB, `429` past
  120 posts a minute, with `Retry-After`.

Every record of every post is a line of the address's log, with what arrived (its first 4 KB),
what it did, and a refusal's sentence. If the address may have leaked, New address gives it
another, and the old stops at once.

### A signature, when the sender gives one

Many senders sign what they post with a secret you both hold. Give the address the header it
signs in and the secret: the CRM checks that the header holds HMAC-SHA256 of the body, keyed
with the secret, in hex or base64, with or without `sha256=` before it (as GitHub, Shopify and
most others do), and refuses anything else before reading it. A sender with a scheme of its own
(a timestamp in the signed text, several signatures) is checked by the address's token alone.

## Keys and the API

A key is made for a named machine with one of the CRM's roles (Admin, Manager, Sales, Support,
Viewer): the machine may do what that role may and no more. A change it makes to a field that
keeps history (the field's Keep history) is marked there as `API: <name>`, as a person's is
with their name; making a record, or changing a field that keeps none, leaves no line. The
records it makes are owned by the Admin who made the key unless it names another owner. Setup lists each key by its last four characters, who made it,
and when it was last used; Revoke stops it at once.

```sh
curl 'https://crm.example.com/api/v1/records/lead?filter=status%20%3D%20Open&limit=50' \
  -H 'Authorization: Bearer crm_…'
```

| Route | Does |
|---|---|
| `GET /api/v1/describe` | the objects; with `?object=lead`, its fields |
| `GET /api/v1/records/{object}` | a page of records: `fields`, `filter` (`amount > 100000`, repeated), `q`, `sort`, `after`, `limit` (200 at most) |
| `POST /api/v1/records/{object}` | make one: `{"values": {…}}` |
| `POST /api/v1/records/{object}/upsert` | change the record `key` finds, or make one: `{"key": "email", "values": {…}}` |
| `POST /api/v1/records/{object}/bulk` | change or delete up to 200, all or none: `{"ids": […], "values": {…}}` or `"delete": true` |
| `GET`, `PATCH`, `DELETE /api/v1/records/{object}/{id}` | read, change (`{"values": {…}, "was": {…}}`), move to the Recycle Bin |
| `GET /api/v1/records/{object}/{id}/history`, `/related` | what happened to it; what looks up to it |
| `GET /api/v1/search?q=` | records of any object by name |
| `GET /api/v1/bin`, `POST /api/v1/bin/{id}/restore` | the Recycle Bin |
| `GET`, `POST /api/v1/records/{object}/{id}/files` | a record's files; add one: the body is the file, `?name=` what it is called |
| `GET`, `DELETE /api/v1/files/{id}` | the file itself, in ranges if asked; take it off |
| `POST /api/v1/records/{object}/{id}/uploads`, `PUT`, `GET`, `DELETE /api/v1/uploads/{id}` | a large file, a piece at a time: below |
| `GET /api/v1/records/{object}/{id}/followers`, `POST`, `DELETE …/followers/{person}` | who follows it |
| `GET /api/v1/dashboards`, `/dashboards/{id}`, `/gadgets/{kind}`, `/reports`, `/reports/{id}`, `/reports/run` | those shared with everyone, or with a team or role of the key's |
| `GET /api/v1/setup/audit` | the audit trail, for an Admin's key |
| `GET /api/v1/openapi` | all of these as OpenAPI 3.1, for this CRM's objects and fields, custom ones too, as the key's role sees them |

These are the routes the CRM's own screens use, so they do exactly what a person in that role
can. A refusal is `400`, `403`, `404` or `409` with a sentence a person can read, one to a
line; `X-Fields` names the field each line is about. A field of rich text is read and written as Markdown;
`rich_text=document` in the address reads it as the document it is kept as, which a write may give back. A record's answer carries `url`, its page
in the CRM.

### Large files

One request carries 50 MB at most. A larger file, or any on a poor line, goes a piece at a time:

1. `POST /api/v1/records/{object}/{id}/uploads` with `{"name": "demo.mov", "total_bytes": 180000000, "mark": "demo-1"}`.
   A file that is too large, or that there is no room for, is refused here, before any of it is sent. The answer has the
   upload's `id` and `received_bytes`. Begun again with the same `mark`, it goes on where it was.
2. `PUT /api/v1/uploads/{id}?offset=0` with up to 32 MB of it, then the next from `received_bytes`. What came of a piece
   that was cut off is kept: `GET /api/v1/uploads/{id}` says how far it is.
3. The answer to the last piece has `file`. An upload nobody finishes is thrown away after a day.

## An app linked by the host

The host the CRM runs on may link it to another app of the company's, as llocal does with two made to work together. There is
nothing to set up and no key: each call is the person's own, or the app's with nobody there, in the `link_roles` of
`llocal.json`. Where an app that keeps issues is linked, a case can be escalated to it; "Search or go to" finds what is in
either; a flow's Escalate step does what the button does, with nobody there; and its "Do in another app" step uses one of the other
app's tools. The other app keeps what it holds: a case has only which
issue it goes with and how that stands, and asks for the rest as whoever looks.

| Tool | |
|---|---|
| `draft_escalation`, `escalate_case` | A case's issue, filled in and then made there as the person |
| `find_like_issues` | The issues there that may be about the same as a case |
| `link_case` | A case linked to an issue that exists, by its key, with what the customer wrote |
| `read_linked`, `unlink_record` | What a record is linked to, and a link taken away on both sides |

## Limits

| What | Limit |
|---|---|
| A key | 600 requests a minute, 120 of them changes; then `429` with `Retry-After` |
| Requests at once | 200 of one key’s or person’s, of which 3 go on together and the rest wait their turn; then `429` |
| An address in | 120 posts a minute, 256 KB a post, 100 records a post |
| A call out | 10 seconds, 64 KB of answer read, three redirects on the same host |
| A call tried again | for a day; an address failing for a day is paused |
| Logs | an address in keeps its newest 500 lines; calls out are kept 30 days |

## Where it runs

On llocal, `/in` and `/api/v1` are among the paths `llocal.json` opens to requests with no
one signed in (llocal shows them to the CRM's owner at Go live, and limits each such caller
to 600 reads and 60 other requests a minute). The CRM's own token or key is what lets a
request do anything there. Run by itself with `llocal-serve`, the same paths are open the same
way. Behind a proxy of your own, pass `/in` and `/api/v1` through to the CRM.
