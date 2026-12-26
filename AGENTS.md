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
   someone has the CRM open, by a page's request for due work, which it makes when the server
   said some falls due.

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

The foundation is `base/`, a Go module of its own that `go.mod` replaces with the folder. Other
apps are built on it, so what is there reads the catalog and works for every object, or knows no
object at all, and is held by both modules' tests. What only a CRM has is outside it. Where a
shared part must do something for one of the CRM's objects, the CRM registers it there, and
`base/` never asks which app it is in (`base/AGENTS.md` has every place to register).

| The CRM's own | On the foundation's | What |
|---|---|---|
| `engine/` | `base/engine/` | the data: the catalog, the query builder, every write, access, flows, jobs, moves, mail. `engine.go` registers each of the CRM's parts; a part's writes are in an `e.write` |
| `app/` | `base/app/` | the server: routes under `/api/`, the tools beside them, live changes, the pages strangers open. `main.go` lists the CRM's parts; the head comment of each says its routes |
| `web/src/app/`, `web/src/app/crm/` | `base/web/` | the screens. `crm/manifest.ts` says what the CRM is, and names the parts it registers |
| `db/migrations/` | `base/sql/` | the tables. One any app shares is changed by a new file in `base/sql/` first |
| `i18n/` | `base/i18n/` | the words, one file a language |
| | `base/formula/`, `base/bundle/` | the formula language; the file a move comes in (`docs/IMPORT.md`), which `dataexport/` makes from Salesforce's own export |

- `web/src/app/base/`, `web/src/app/ui/` and `web/src/styles/` are copies, of `base/web/` and of the
  kit's design system. Never change them: change `base/web/`, then `go run
  github.com/llocal-app/crm/base/cmd/copy`. A test holds each to its source.
- A route answers 400 with a sentence a person can read, one to a line, with `X-Fields` naming the
  field each is about; 403 when the person may not, 404 when a record isn't there, 409 when what
  they are changing changed meanwhile, and 500 only when something failed.
- A screen is a standalone component in its own file, its state in signals. It calls `Api`, or
  `SalesApi` and `MailApi`, which are kept out of the first screen's load; never `HttpClient`.
- `docs/INTEGRATIONS.md`: outside systems, both ways. `/in` and `/api/v1` are public paths in
  `llocal.json`, where the CRM's own token or key is the only way in.
- `skills/`: what a company's own agent follows to set the CRM up, served open at `/skills`. A skill
  names the version it was written for, so a change to a screen it walks changes it in the same commit.
- Tests that hold a rule for all of it: `engine/rules_test.go` (who may see what, for every role and
  every way of reading), `engine/plan_test.go` (each statement's index, on a large file: a new shape
  of query gets a line there), `engine/base_test.go` (the foundation names nothing of the CRM's).

## Every language and place

The CRM is written in English and built for every language (`docs/LANGUAGES.md` has the design and
what is left to do). A word a person reads goes through the catalog; a date, a number or an amount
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
what needs explaining sits behind a tooltip or an (i). Light and dark: a screen writes a colour by its name, never
by hand (`base/AGENTS.md`, "Light and dark").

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
export CRM_SEAL_KEY="$(openssl rand -hex 32)"   # seals tokens and signs customers' links; the same value every start
go run llocal.app/kit/cmd/llocal-dev     # builds it, and serves it signed in as a test person
CRM_SEED=/an/empty/folder go test -v -run TestSeed ./app   # a demo company; it prints how to run it
go run llocal.app/kit/cmd/llocal-check . # what llocal checks before each version starts

scripts/gate.sh                          # everything a change must pass; GATE=go, web or e2e for one part
scripts/timed.sh                         # what is held to a clock or takes minutes, before a release
scripts/update.py                        # the newest release's data opened by this version, and put back
```
