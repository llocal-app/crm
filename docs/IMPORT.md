# Moving in, and out

Every way into the CRM is one road: a **bundle** (or a spreadsheet read as one) is uploaded,
staged as it was, mapped onto the CRM's objects and fields, tried, loaded and checked. Setup's
Export writes the same bundle, so what leaves one CRM loads into another, this one included.
This page says what a bundle is, so anyone can make one, and what the CRM does with it.

## The bundle, version 3

A zip file:

```
manifest.json            what the bundle holds
objects/Account.ndjson   an object's records, one JSON object a line
objects/Contact.ndjson
...
files/...                the files the records carry, anywhere under files/
setup/flow.ndjson        how the CRM is set up, a table a file (from version 2)
...
```

### manifest.json

```json
{
  "version": 3,
  "source": "salesforce:00D5g0000012345",
  "name": "Salesforce (Northwind)",
  "exported_at": "2026-12-05T18:00:00Z",
  "currency": "USD",
  "users": [
    {"id": "0055g000001Erin", "name": "Erin Voss", "email": "erin@northwind.example"}
  ],
  "objects": [
    {"name": "Account", "label": "Account", "plural_label": "Accounts", "count": 1204,
     "fields": [
       {"name": "Name", "type": "text", "is_required": true},
       {"name": "Industry", "type": "picklist", "values": ["Agriculture", "Mining"]},
       {"name": "AnnualRevenue", "type": "currency"},
       {"name": "ParentId", "type": "lookup", "lookup": "Account"},
       {"name": "Tier__c", "label": "Tier", "type": "picklist", "values": ["Gold", "Silver"], "is_custom": true}
     ]},
    {"name": "Task", "count": 5300, "becomes": "activity", "fields": [
       {"name": "Subject", "type": "text"},
       {"name": "WhatId", "type": "lookup", "lookup": "*"}
     ]}
  ],
  "pipelines": [
    {"object": "Opportunity", "field": "StageName", "name": "Sales",
     "stages": [{"name": "Prospecting", "category": "open", "probability": 10},
                {"name": "Closed Won", "category": "won"}]}
  ],
  "automations": [
    {"name": "Big deal alert", "kind": "flow", "object": "Opportunity",
     "does": "mails the VP when an opportunity over $100,000 is made", "is_active": true}
  ]
}
```

- **`version`** is 3. A bundle of a later version is refused with a sentence. One of version 1
  is read as it always was, without setup, and one of version 2 with its records' history in
  `setup/field_history.ndjson`, where version 3 has it on each record's line.
- **`source`** names the system and which one of it: `salesforce:<org id>`, `hubspot:<portal>`,
  `zendesk:<subdomain>`. It is what every record's key starts with, so a second run of the same
  source finds the records the first made, and two orgs never collide. Keep it the same from
  run to run.
- **`users`** are the people (and, with `"is_team": true`, the teams) there; a person's
  `teams` name the teams there they are in, and `has_left` says they no longer sign in there. Each is matched by
  email to a person here, then by name; the rest keep their records under their name until they
  join, or until an Admin hands them to someone here. A record with no owner there is the
  person's who moved it.
- **`objects`** list each object's fields with their names there. `count` is how many records
  the source says it has: the check holds the bundle to it, so a file that comes up short
  shows. `becomes` is a hint: `activity` (calls, mail, notes, meetings: items on timelines),
  `file`, or the name of one of the CRM's objects. `is_custom` marks the company's own objects
  and fields, which the CRM offers to make. `not_read`, from a pull, says why an object it moves
  could not be read (the key lacks its scope): the map names it, with none to bring.
- **Field types**: `text`, `long_text`, `number`, `currency`, `percent`, `date`, `datetime`,
  `checkbox`, `picklist`, `multi_picklist`, `email`, `phone`, `url`, `lookup`, `stage`,
  `multi_lookup`, `duration` (seconds, or `1d 4h`), `decimal`.
  A `lookup` names the object it points at, or `"*"` when its value names it (`Account:001...`).
  A `multi_lookup` is the same with several ids joined by `;`, and its object may be `user` or
  `team` (a team by its name). A `picklist` chosen in two steps has `under`: each second
  choice, written `first/second`, and its first. A field of the company's own may also say its `kind` (`rating`, a number from
  1 to 5; `slider`, one from 0 to 100), its `help`, and in `looks` the `label`, `color`, `meaning` and `is_default` of a choice. One
  that is here already, by the name it had, takes the first three with its new label, unless somebody here renamed it.
  An object's `formulas` are its own fields that are worked out, each with its `name`, `label`, what it `gives` and its
  `formula`. One that reads a field left out stays out.
- **`pipelines`** give each stage's category (`open`, `won`, `lost`), so stages are matched by
  name and the open pipeline is compared stage by stage.
- **`automations`** (flows, rules, approvals, reports, dashboards, templates) do not move. They
  are listed under Not moved, each with what it did, to rebuild here. A rebuild adds `id`, the
  thing's id there, and `note`, what differs here or why it can't be made (`MOVING.md`,
  "Rebuilding what didn't move").

### objects/&lt;name&gt;.ndjson

One record a line:

```json
{"id": "0015g00000AbCdE", "fields": {"Name": "Granite Works", "AnnualRevenue": 2500000.5, "Industry": "Mining"},
 "refs": {"ParentId": "0015g00000ZzZzZ"}, "owner": "0055g000001Erin", "created_by": "0055g000001Erin",
 "created_at": "2024-03-11T09:00:00Z", "updated_at": "2025-01-02T10:00:00Z"}
```

- `id` is the record's id there, unique within its object.
- `fields` hold values by the field's name there. Money is in whole units of the currency, as
  the old system shows it (`2500000.5`), and becomes cents here exactly. A time is UTC
  (`2026-12-05T15:04:05Z`), a day `2026-12-05`. A multi-picklist is `"a;b"` or a list.
- `refs` hold lookups: the field's name and the id of what it points at there. A lookup a
  line doesn't name is left as it is on a record already here; one it names as empty is
  emptied. (In a spreadsheet, an empty cell names the field as empty.)
- `fields` may also carry, besides the object's fields: `_tags` (`"a;b"`, or a list), the
  record's tags; on a case, `_rating` (`{"score": "good", "comment": "…", "at": "…"}`), what
  the customer said when asked how the desk did, kept as the desk keeps one; and `_team`, a
  team's id from `users`, whose team of the same name here the record goes to.
- `owner` and `created_by` are user ids from the manifest. `created_at` and `updated_at` are kept.
- `same_as` (`"Contact:003..."`) says a record became another there: a converted lead joins
  its contact here.
- `file`, on a line of an object that becomes `file`, is the path in the bundle under `files/`;
  its `refs` say which record it is on. `address` is where to fetch it instead: a public
  address only, and one that asks for a sign-in is refused with that sentence.
- `_link` among a file's `fields` leaves it at its `address`, with a link to it here. `_picture` is what is known of a
  picture: `{"width": 2560, "height": 1920, "moves": false, "small": "<a small one, base64>"}`.
- `followers` are the user ids of who follows the record.
- `history` is what the record went through, oldest first: `{"at": "…", "by": "<user id>",
  "field": "StageName", "from": "Prospecting", "to": "Closed Won"}`, or an `event` (`created`,
  `merged`) in place of a field. It is written as history, at its own times, and never as a
  change made now: no flow runs and nobody is told.
- `also` lists other ids the record is pointed at by, there.
- `_audience` among an activity's `fields` keeps it to some of its readers, as `team:Legal`.
  One kept to a team that isn't here is refused, never shown to everyone.
- `_answers` among them is the id of the note it replies to, on the same record and earlier in the file. A reply is read by
  whoever reads that note; where the note isn't there it stands by itself.

## Spreadsheets

A CSV file (comma, semicolon or tab), or an Excel workbook (`.xlsx`) with an object a sheet,
is read into the same shape: the sheet is an object, its first row the fields, each row a
record. A column named `Id`, `Record Id` or `External Id` is the row's id; without one, the
row's number is. Each column's type is judged from its values, days in the common forms are
read as days, and a workbook's day cells as days. `5/12/2026` is read day first or month first by
what else its column holds; where all of it fits either way the mapping says so, and
`PUT /api/setup/imports/{id}/days` reads it the other way. In a file split by semicolons
`1.250,50` is a number too, its comma the decimal mark. A header that stands more than once
is one field with a value from each. A lookup column holds the name of what it
points at (`Account: Brightwater Hotel Group`); an owner column holds a person's email or
name. A row like a record already here (the same email for a person, the same name for
anything else) updates it, is left, or is added anyway: the mapping says which. A row that
is one earlier in the same file again is one with the record that row made (updated by it
in a sheet, joined to it in an export where it is a person with the same email), and the
check counts it as in the file twice and lists it with the rows that joined another record,
apart from the rows that updated what was here before: only those does Undo say it leaves. The id column fills no field unless the mapping gives it one, and
the mapping says it is kept as each record's id there, never that it is left out. A workbook
that carries something the CRM does not read safely (a DTD, a protected file, an old `.xls`)
is refused with a sentence that says to send CSV. A zip that is neither a bundle nor
Salesforce's Data Export (most often the export's files inside a folder) is refused with a
sentence that says to zip the files themselves.

## Pulled from another system

Setup's Import also pulls from Salesforce, HubSpot and Zendesk itself, with a key an Admin
pastes once (`MOVING.md` says what each system allows and how). A pull writes the same staging
a bundle does, so everything below holds for it too. Salesforce's own Data Export, a zip of
CSV files, can be dropped here as it is: it is read as a bundle, its custom fields known by
their `__c` headers.

A pull may wait. It tells what it found (`Pulling.Tell`) and stops at `Hold` until whoever began it goes on
(`POST /api/setup/imports/{id}/go`, with what they `chosen`). Until then `import_status` says who there isn't here, and
`POST /api/setup/imports/{id}/people` takes a CSV of user ids and emails for a system that hides them. A pull
brings Setup as `setup/` of a bundle has it (`Pulling.Setup`), but for one pulled again: that brings only records that
changed. Cut off in the middle of a page, by a limit or a restart, it goes on with what it was answered; one that failed
goes on from the page it was at when it is tried again, with another key too. A file goes to the disk as it comes, up to what
Company lets one be and never past the room there is; a large one comes a slice at a time where the system gives it from any
place in it, and goes on from where it was cut. One the system won't give, or one too large, ends nothing: it becomes a link
to it there and a line in the check, naming it.

An activity on a case joins the case's own conversation: mail as replies the customer saw,
and the rest (internal comments, notes) as notes for colleagues. A field mapped to an
activity's Public says which a mail was. The case keeps its replies' times as its desk would
have (the customer's last, the desk's last, and the desk's first, with how long that took), and
a case that comes solved was solved when it last changed there (its `updated_at`).

## What the CRM does with it

1. **Upload.** Setup's Import sends the file in 8 MB pieces. A piece sent from anywhere but
   where the upload is told where that is, so a refreshed page or a dropped connection carries
   on from there. Before it starts, the CRM refuses a file that would not fit on its disk.
2. **Read**, a few seconds at a time, into a staging file of the run's own
   (`$LLOCAL_DATA/files/import/<run>.db`), each line as it was. A line that is no record is kept as
   refused, with why; the rest of the file is read on.
3. **Map.** Objects and fields are matched by name and type, as other systems write them
   (`CloseDate`, `closedate` and `Close Date` are one); the company's own are offered to be
   made; picklist values the source has and the CRM lacks are added; stages are matched by
   name, and a stage with no match is red until one is picked; people by email. The mapping is
   kept for the source's next run. The mapping says, before anything runs, what it moves by
   kind (records, counted as the check counts them, with activities and files apart), where a
   file holds fewer rows than its source counted, and which lines can't be read. What it says
   to make (a custom object, a custom field, a picklist's new values) is made in Setup when it
   is saved, which starting a trial does too, and is named on the run from then on.
4. **Try.** A trial does every write and keeps none, and says what would be made, merged,
   skipped and refused, and why. A trial is of the mapping it ran with: a mapping saved with
   another choice in it puts the run back to be tried. A trial sent its mapping
   (`mapping` with `dry_run` on the load) keeps it and makes nothing in Setup until the move.
5. **Load**, as work in slices: records in the order of what points at what, each by its key
   (`<source>:<object>:<id>`, kept in `external_ref`), through the same writes a person's
   save makes, so access, validation rules, a record waiting for an approval, roll-ups,
   scores and search end as they would. While it loads the run says what it is doing
   (records, the links between them, files, setup, then the check) and how far, by kind; work
   that gave up part-way, or that an Admin stopped, is said on the run, with the job to try
   again: it carries on where it was. Two people with one email are one person; a lead
   whose email is a contact's stays a lead pointing at them; a converted lead joins its
   contact. Then the lookups the first pass could not fill, then activities as items, then
   files, then the setup a bundle carries. Flows and notifications are off while it loads unless the person turns them on.
6. **Check**: each object's count against the manifest; every money field's total and the open
   pipeline stage by stage, there and here; 25 records an object read back and compared field
   by field, a link by the name of what it points at; the people matched (a team there is
   not a person); lookups left empty; how many records that were here before it updated or
   joined; each part of setup's rows there and here; and every refused row, by its own name,
   with why, as a CSV.
   Its line says it at a glance: `12,418 of 12,431 came across. 13 need a look.`
7. **Again.** A second run of the same source loads only what changed: each record's last
   loaded content is kept, field by field. A field a person changed here since, or emptied, stays as they
   left it, and the check names it. A note edited there takes its new words, unless it was edited here
   after that; one deleted here stays deleted. A file comes once. What was deleted there stays.
8. **Undo**, for 14 days, removes what the run made (records, items, files; not the setup it
   put back, which stays to change in Setup), puts back what it changed in records that were
   here before, field by field, the newest change first, and leaves a record a person changed
   or wrote on since, and one that something staying points at, and says how many it kept.
   It also says what it never takes back: a change to a record that was here which was
   changed here again since, the objects and fields its mapping made that are still in
   Setup, and the rows of setup it put back.
9. **What was here stays.** A row that lands on a record that was here before (matched by
   email, by name in a sheet, or one the source made and someone has changed since) fills
   only what that record lacks, unless the mapping's object says `"fill": "replace"`.

## Measured

A generated bundle of 200,000 records (accounts with twenty fields of their own, contacts,
leads and opportunities with five each, two custom objects, calls), loaded on one CPU's worth
of the machine with the memory limit at 512 MB (`CRM_IMPORT_BIG=200000 go test -v -run
TestALargeMove .`):

| | 200,000 records | per 10,000 |
|---|---|---|
| The check's line | All 200,000 came across. | |
| Upload, in 8 MB pieces | 10 MB, 0.1 s | 0.5 MB |
| Reading it into staging | 29 s; 95 MB of staging | 4.8 MB |
| The load and its check | 7 min 53 s, in two ticks | 23.7 s |
| The records, their registry rows, keys and search | 131 MB | 6.6 MB |
| The longest tick | 4 min (the tick's own limit); the longest slice 9.0 s | |
| Memory at its peak | 85 MB of the 512 MB | |

So a move of 200,000 records takes about 236 MB at its height (the upload, staging and the
records), well inside Basic's 1 GB. Import's estimate before a load (half again what the
staged lines take, and as much again, up to 64 MB, for the write-ahead log's room) said 188 MB
for the records, more than they took, and a move it says will not fit is refused before it starts, naming Pro where Basic is
too small. Staging and the upload are removed a week after the move.

Measured on an Intel i9-9880H with other work running.

With the duplicate rules (every write keeps each record's normalised values and looks for
others with them, and sure matches are merged by the tick) the same load of 200,000 took
6 min 47 s, against 7 min 6 s with every rule switched off, run back to back on the same
machine (`CRM_SAME_OFF=1` turns them off): the difference is inside the run-to-run noise.
The records with their search and the rules' values took 140 MB, against 131 MB without.

## Sample data

A CRM with nothing in it offers its Admin "Try with sample data": a small kitchen equipment
dealer's accounts, contacts, leads, opportunities, cases, tasks, meetings and mail, all of it
the person's who loads it. It comes in by this same road: the CRM writes it as a bundle in its
own shape (source `sample:alderwood`), with every date set around the day it is loaded, so its
work is this week's and this quarter's figures are never empty, and stages by what they mean
in the company's own pipelines. It is staged, mapped, loaded and checked before the press
answers; the run is of kind `sample` and is listed with the moves.

While it is in, every record it brought is tagged Sample, every screen says so with the one
press that takes it out, and no move begins: a move is refused with a sentence until the
sample is out, so nothing moved in is ever mixed with it. Its removal is its Undo, with no last
day: every record it brought goes, with what was said on it, whatever was changed in it since;
what people made themselves stays, and a link of theirs to a sample record is emptied.

## Leaving

Setup's Export writes everything the company has, streamed, for an Admin: this bundle, or a
zip of CSV files, one an object. A company can leave whenever it likes, with all of it: each
record's stage by its name, and a deal's amount as it stands. Notes and records kept to people
the Admin isn't among are left out, and `kept_back` in the manifest counts them. Export's second
download takes them too, each with whom it is kept to, and the audit trail says who took it.

The bundle carries how the CRM is set up as well as its records, under `setup/`, a table a
file, a row a line: report folders, reports, dashboards and their tiles and schedules, email
templates, flows and their versions, validation rules, lead scoring rules, list views,
business hours and holidays, the company's own emoji with their pictures, response-time policies, saved replies, who may see what (each
role's access to each object, fields hidden or read-only, teams' objects) and the Setup audit
trail. A column that points at something names it, never by a
number that means nothing elsewhere: `{"object": "account"}`, `{"field": "account.tier__c"}`,
`{"user": "ana@acme.example"}`, `{"team": "Support"}`, `{"record": "account:1204"}`,
`{"stage": "opportunity/Prospecting"}`, or `{"row": 7}` for a row of another part. List
views' columns and conditions, and flows' steps, name their fields, people and templates the
same way. The rows every CRM starts with (its ready-made reports, standard views and flow
templates) are left out. Loading the bundle into another CRM puts each row back with what it
points at found there, a row just like one already there taking its place, and the check
counts each part, there and here, with the records. `setup` in the manifest names each file
there is; one it leaves out is refused. A flow lands switched off, unless whoever moves it in
says otherwise (`keep_on`, the ids of its flows in the trial's report), and the check names
each flow and each address outside that what comes writes to.

Nothing secret is ever in a bundle. `connect_again` in the manifest says what must be done
again after a move: mailboxes' connections to Google or Microsoft 365, the addresses flows
call (made again with new secrets, and flows' Call steps pointed at them), connections to
other systems and keys pasted to move in, and people, teams and roles, which llocal sets. The
CSV zip carries records only.
