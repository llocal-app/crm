# llocal CRM

An open-source CRM for sales and support: one Go server on llocal's kit (`llocal.app/kit`),
one SQLite file, an Angular front end prerendered to plain files when it is built. One
install is one company: there is no tenant column anywhere. Sign-in, people, teams and who
holds which role are not the CRM's: they come from the kit. Run by itself the CRM has one
person, who holds every role, so nothing may assume there is more than one.

Read before you change anything:

- `docs/SCHEMA.md`: every table, column, index and constraint, and why. The database is the
  foundation. A change to a table changes `docs/SCHEMA.md` in the same commit.
- `base/formula/FORMULAS.md`: the one formula language (formula fields, validation rules, conditions).
- `DESIGN.md`: the kit's design system, which every screen is made of.
- `base/AGENTS.md`: what is the foundation's, which other apps are built on, and what is the CRM's.
- `docs/PROOF.md`: what was measured before the schema was written, and how.

## Three rules

1. **The catalog first.** The catalog (`_object`, `_field`, `_picklist_value` and the tables
   beside them) describes every object, standard and custom alike. A screen, a report, an
   import, an export and a tool read the catalog and work for every object. Code for one
   object is written only where that object behaves unlike any other: converting a lead, a
   quote's totals, a case's replies.
2. **One query builder.** `base/engine` and the CRM's `engine` are the only code that names a record
   table in SQL. Everything else asks the builder, and the builder always adds what the reader may
   see: the object's access, the record's owner and team, and the fields hidden from the
   reader's roles. A filter that cannot be skipped is the whole of the CRM's access control.
   A test reads the Go source and fails on a query that names a record table anywhere else.
3. **No work outside the tick.** No goroutine timers and no background loops: llocal puts an
   app to sleep when nobody uses it. Every sync, wait, timer and send is a row in `job`, done
   in slices that save where they got to, by the scheduled call to `/_tick` and, while
   someone has the CRM open, by the page's own request for due work.

## The data's conventions

`docs/SCHEMA.md` has them in full. In short:

- Names are singular snake_case and never an SQL keyword (the Case object's table is
  `support_case`). A custom field's column and a custom object's table end `__c`, so a
  standard name added later can never clash with a customer's.
- A time is UTC text, `2026-12-05T15:04:05Z`, in a column ending `_at`. A day is
  `2026-12-05` in a column ending `_date`. Money is a whole number of the company's
  currency's smallest unit; there is one currency. Yes or no is `0` or `1` in a column named
  `is_`, `has_` or `can_`.
- Every record has a row in `record`: its id (one id space for every object), its owner, who
  made and last changed it and when, and `deleted_at`, the only soft delete there is.
- A standard lookup is a real foreign key, and every foreign key column is indexed. A custom
  lookup is a plain column the engine checks, so one stray customer row can never stop the
  app starting.
- "At most one" is a partial unique index, not a check in code.
- A person who uses the CRM is a row the kit keeps (`_user`); the CRM's tables hold that id
  and never a copy of the name or email. The kit marks a person gone and never deletes one.
- Custom fields and objects are data. Setup, import and the tools make them through the
  engine: the catalog row and its `ALTER TABLE` or `CREATE TABLE` in one transaction, on the
  kit's one writer. Reconcile, at start, makes whatever the catalog names and the file lacks.
- A table changes in a new numbered file in `db/migrations/`, never by editing one that has
  run. A standard column arrives with its catalog rows in the same migration.
- A request that only reads never writes. "Recently viewed" is a `POST` of its own.
- A statement that touches every row of a large table (dropping a column, changing a value
  everywhere) holds the one writer for seconds: it is a job, at a quiet hour, never part of
  a request. Anything over many rows is done in slices.
- Secrets (tokens, client secrets) are sealed before they are stored, and never logged. The key
  is `CRM_SEAL_KEY`, a secret `llocal.json` declares and the environment gives, or the file
  `CRM_SEAL_KEY_FILE` names (`sealKey`), read once at start; never a file in the data folder,
  which a backup and "Download data" hand over.
- Files people attach live under `$LLOCAL_DATA/files/crm/`, stored and removed by the CRM.
  Not `app.SaveFile`: the kit's sweep of files no record names reads every text column of
  every table whenever it finds one of its own files, which on a CRM's database is minutes.
- SQLite's temporary files go under `$LLOCAL_DATA/tmp` (the kit), not `/tmp`.

## Where things go

- `base/`: the foundation, a Go module of its own that `go.mod` replaces with this folder
  (`base/AGENTS.md`). `base/engine/` is the data layer for any catalog of objects: the catalog,
  the query builder, every write, who may see what, custom fields and objects, jobs, flows,
  duplicates, reports, notes and files, notifications, importing and exporting, outside systems.
  `base/formula/` is the formula language, and `base/bundle/` the move's file, as `docs/IMPORT.md`
  describes it; `dataexport/` reads Salesforce's Data Export into it.
- `engine/`: the CRM's own, built on that one. `engine.go` opens it, and each part registers what
  is its own there: `people.go` (leads, contacts and how they match), `activity.go`, `service.go`
  (cases), `mail.go`, `chat.go`, `quote.go`, `flowcase.go`, `flowmail.go` and `flowtell.go` (the
  flows' starts and steps), `vendors.go` (what a move comes from) and the rest. A part's writes
  are in an `e.write`, whose `work` is the foundation's with the CRM's `Engine` beside it.
  `rules_test.go` holds every case of who may see what, for every role and every way of reading;
  `plan_test.go` pins each statement the builder makes to its index on a large file: a new shape of
  query gets a line there; `base_test.go` fails when the foundation names something of the CRM's.
- `main.go`, `live.go`: the kit's start and the stream that tells open pages what changed,
  each page only of what its person may read.
- `api.go`: registers every endpoint, under `/api/`, none written for one object. Answer 400
  with a sentence a person can read, one to a line, with `X-Fields` naming the field each
  line is about; 403 when the person may not, 404 when a record isn't there, 409 when what
  they are changing changed meanwhile, and 500 only when something failed.
- `access.go`: Setup's Access screen, its audit, and a person's own settings. `languages.go`:
  which language a person or a customer reads. `people.go`
  also lets an Admin read the CRM as a role sees it (`?as_role=sales`).
- `i18n/`: the CRM's catalogs (`en.json` extracted from the code, one file a language), laid over
  the foundation's in `base/i18n/`, whose Go says a message in a language;
  `base/web/i18n.ts` is the screens' side of it.
- `integrations.go`: outside systems, both ways (`docs/INTEGRATIONS.md`): the addresses flows call and
  each call's log (the engine's `outside.go` and `deliver.go`), addresses that take data in at
  `/in/<token>` (`inbound.go`), and keys for machines (`keys.go`), which call the API at `/api/v1`
  (the record routes the screens use; `openapi.go` describes them from the catalog). `/in` and
  `/api/v1` are public paths in `llocal.json`: the CRM's own token or key is the only way in.
- `tools.go`: each tool for people's AI agents, one of `api.go`'s routes named and described.
  `skills/`: the skills a company's own agent follows to set the CRM up, which `skills.go` serves
  open at `/skills` with Setup's Bring your agent checklist; a skill names the version it was
  written for, so a change to a screen or a flow they walk changes them in the same commit.
  `launcher.go`: the places "Search or go to" knows, with the names they also answer to.
- `mail.go`: mail and calendar's endpoints (its head comment lists every one), with `book.go`
  for the pages a stranger opens. Their client on the front end is `web/src/app/mail-api.ts`,
  kept out of the first screen's load; `crm/mail.ts` is mail in the record's composer,
  `crm/thread.ts` a thread on a timeline, and `templates.ts`, `sequences.ts`, `booking.ts` and
  `connections.ts` their pages.
- `people.go`: who is asking, read from the kit's people, roles and groups, which the CRM
  never writes.
- `db/migrations/`: the tables. The first migration is held to `docs/SCHEMA.md` by a test.
- `web/src/app/`: the screens, each a standalone component in its own file, state in
  signals. Screens call `Api`, never `HttpClient`; what only a record's or a sales screen's
  parts ask (a path and its moves, Convert, tags, an entry changed, the forecast) is
  `SalesApi` in `sales-api.ts`, kept out of the first screen's load as `MailApi` is.
- `base/web/`: the screens any app over the catalog would have, a folder a part (the shell, lists,
  a board, forms, a record, what was said on it, reports, Setup, flows, moving in, duplicates,
  the marks). Change them there, then `go run github.com/llocal-app/crm/base/cmd/copy` writes
  them into `web/src/app/base/`, which the CRM compiles: a test holds the copy to its source.
- `web/src/styles/` and `web/src/app/ui/` are the kit's design system, copied by the same
  command and held by the same test: use them, never change them. A component the kit lacks (a
  table with many rows selected, a board, a chart) is in `base/web/`; one only a CRM has is in
  `web/src/app/crm/`. Both are made of the same variables.

## Every language and place

The CRM is written in English and built for every language (`docs/LANGUAGES.md` has the design and
the sweep). A word a person reads goes through the catalog; a date, a number or an amount
goes through `base/web/format.ts`; a layout reads the same from either side.

- A sentence is one message, keyed where it is used, its English beside the key:
  `{{ t('list.none_yet', 'No {plural, lower} yet', { plural: o.plural_label }) }}`. In Go,
  `i18n.T("approval.waits", "…", "whom", name)`, said at the edge in the reader's language.
- Never join words in code, add an "s", or lean on English order. A count is a plural:
  `t('table.deals', '{n, plural, one {# deal} other {# deals}}', { n })`. A choice is a select:
  `{by, select, yes {{actor} gave you {record}} other {{record} is yours now}}`.
- A sentence holding an element names its place, and the language puts it where it goes:
  `parts('bell.line', '{actor} updated {record}', { actor: slot('actor'), record: slot('record') })`.
- Values are formatted before they go in: `t('record.solve_by', 'Solve by {when}', { when: when(due) })`,
  `{ amount: api.money(x) }`. Never `Intl`, `toLocaleString` or `'en-US'` in a screen.
- The company's words (object and field labels, picklist values, stage names, view names)
  are data: pass them in as values, never as keys, and never lower or inflect them in code
  beyond `{label, lower}`.
- Layout is logical: `margin-inline-start`, `inset-inline-end`, `text-align: start`,
  `border-start-end-radius`; an arrow that points onwards flips with `[dir=rtl]`. Leave room
  for words a third longer than English.
- English uses ’ (never `\'`) so a message can sit in a template. Keys are
  `area.thing` in lower case; one key says one sentence everywhere.
- `I18N_WRITE=1 go test -run TestTheCatalog ./app` extracts the English: `base/`'s into
  `base/i18n/en.json`, the rest into `i18n/en.json`. A message both say is the foundation's alone.
  `TestNoWordsOutsideTheCatalog` fails on words written outside them, except in the files each
  one's `unconverted.txt` lists, whose words may only get fewer.

## The look

Salesforce's names and where things are; the kit's look; few words. One colour, one filled
button a view, four states for everything that loads (loading, failed, empty, the records),
and every screen right at 390 and 1280 pixels wide. Icons, shape and colour carry meaning;
what needs explaining sits behind a tooltip or an (i).

## Never

- A sign-in, a password, an invitation, or a screen that adds people or gives roles. The kit
  says who the people are and which of the CRM's roles each holds; Setup's People only reads
  them, and says where they are changed.
- Another database, or a file anywhere but `$LLOCAL_DATA`.
- A timer or a background job in the server.
- A write in a request that only reads.
- A secret in the code, a log, or an answer to a tool call.
- A request to an address a person supplied that is not a public one.
- A new dependency, in `web/package.json` or the server, unless the CRM can't do without it.
- A ticket, decision or rule number from llocal's own planning, in code, a comment, a commit
  message or a document. This repository is public.
- A claim about another product. Other systems are named only as plain facts, in words and
  without logos: what the CRM imports from, and in `docs/PARITY.md` which lines their own pages
  offer, and nothing more about them than that.

## Run and check it

Angular needs Node 22.22.3 or 24.15 and later.

```bash
(cd web && npm ci)
scripts/gate.sh                          # vet, both modules' tests, the web build and the specs; GATE=go, web or e2e for one
export CRM_SEAL_KEY="$(openssl rand -hex 32)"   # seals tokens and signs customers' links; the same value every start
go run llocal.app/kit/cmd/llocal-dev     # builds it, and serves it signed in as a test person
CRM_SEED=/an/empty/folder go test -v -run TestSeed ./app   # a demo company; it prints how to run it
go run llocal.app/kit/cmd/llocal-check . # what llocal checks before each version starts
```
