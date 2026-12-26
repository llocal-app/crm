# The database

Every table, column, index, trigger and constraint of llocal CRM, and why each is the way it
is. The later work adds behaviour to these tables, not tables. `docs/PROOF.md` has the
measurements this document leans on; a figure quoted here is from there.

The SQL in this document runs. A block marked `sql` makes its tables on an empty database, a
block marked `sql kit` makes the tables the kit keeps, a block marked `sql import` makes an
import's staging file, and a block marked `sql example` is a worked example that must fit
them. `schema_test.go` runs them all and holds the names, types, indexes, triggers and time
checks to the conventions below. The first migration is this document's `sql` blocks plus
the standard catalog rows, and a test will hold it to them.

Contents: [conventions](#conventions) · [kept by the kit](#kept-by-the-kit) ·
[the catalog](#the-catalog) · [records](#records) · [the company and access](#the-company-and-access) ·
[sales](#sales) · [tasks and events](#tasks-and-events) · [talk](#talk) ·
[on any record](#on-any-record) · [connections](#connections) · [work](#work) ·
[service](#service) · [reports](#reports) · [outreach](#outreach) · [import](#import) ·
[search](#search) · [who may read what](#who-may-read-what) · [worked examples](#worked-examples) ·
[size](#size-and-what-stays-out-of-the-file) · [settings and upkeep](#settings-and-upkeep) ·
[decided otherwise](#decided-otherwise)

## Conventions

**Names.** Tables and columns are singular snake_case. None is a keyword of SQLite or a
reserved word of PostgreSQL or MySQL, so no name ever needs quoting, here or in whatever
tool opens the file. That is why the Case object's table is `support_case`, a job's key is
`about`, and a formula that decides something is `criteria`. A custom field's column and a
custom object's table end `__c`, as Salesforce's do, so a standard name added in a later
version can never clash with a customer's. Tables whose names start with `_` are not data:
they are the kit's (`_migrations`, `_user`, `_user_role`, `_group`, `_user_group`) or the
catalog's (`_object`, `_field` and the tables beside them).

**Every table is `STRICT`.** A column holds its declared type or the write fails: `'12.50'`
can never land in a column of cents.

**Values.**

| The value | Its column |
|---|---|
| A time | `TEXT`, UTC, `2026-12-05T15:04:05Z`, in a column ending `_at`, with a `CHECK` that it is exactly that form. Twenty characters, so text order is time order |
| A day | `TEXT`, `2026-12-05`, in a column ending `_date`, with a `CHECK` likewise |
| Money | `INTEGER`, a whole number of the company's currency's smallest unit (cents). There is one currency, named in `company` |
| A percentage | `REAL`, `12.5` for 12.5% (`INTEGER` where it is always whole, as a probability is) |
| Yes or no | `INTEGER NOT NULL`, `0` or `1`, in a column named `is_`, `has_` or `can_` |
| One of a list people change | `TEXT`: the picklist value's `value`, as the catalog has it |
| Several of such a list | `TEXT`: the values in the list's order, joined with `;` (as Salesforce exports them) |
| One of a fixed few | `TEXT` with a `CHECK`, or on `item` and `participant` a pair of triggers. Where the few are an app's own, the engine holds them ([shared tables](#shared-tables)) |
| A record | `INTEGER`: its id in `record` |
| A person who uses the CRM | `INTEGER`: their `id` in the kit's `_user`. Never a copy of the name or email |
| A small document only code reads | `TEXT` holding JSON. Only for settings read whole (a view's filters, a flow's steps), never for something a query filters or joins on |
| Nothing | `NULL`. An empty text is `NULL` too, never `''`, in a record's own columns, so "is blank" is one test |

**Times are checked.** One stray format (a driver's own rendering of a time, an export's
`.000+0000`) breaks ordering, a job's lease and every range, and mending it later means
rewriting the largest tables. So every `_at` column carries `CHECK (x IS
strftime('%Y-%m-%dT%H:%M:%SZ', x))` and every `_date` column `CHECK (x IS date(x))`: the
value must be what SQLite itself would write for that moment, which also refuses a
thirteenth month. The engine has one formatter and never hands the driver a time value. A
custom field's column, added at run time, takes no check (see the catalog); the same
formatter writes it.

**Ids.** Every record, of every object, has one row in `record`, and its id there is its id
everywhere: one id space. Ids are never reused (`AUTOINCREMENT`, on `record` and on `item`),
because links, mail, search rows and other systems keep them. Tables that are not records
have ids of their own.

**Lookups.** A standard lookup is a real foreign key. A custom lookup is a plain `INTEGER`
column with an index, checked by the engine when it is written and treated as blank when
what it points at is gone, so that nothing a customer makes at run time can stand between
the app and an upgrade (`docs/PROOF.md` has the upgrade and its control).

**Every foreign key column is indexed**, or leads its table's primary key. When a row is
deleted SQLite looks for the rows that point at it; without an index that reads the whole
child table: 7 seconds for 20 deletes against 500,000 rows, against 40 ms with an index. A
column that is mostly empty gets a partial index (`WHERE x IS NOT NULL`), which SQLite uses
for this too. The exceptions are listed in `schema_test.go`: a parent whose rows are never
deleted (the kit's people and teams, connections, mailboxes), a child table only Setup
writes, a few hundred rows at most, and `record.object_id`, whose parent is removed only by
a job, after its records.

**At most one** of something is a partial unique index (`CREATE UNIQUE INDEX .. WHERE ..`),
not a check in code: one default pipeline for an object, one primary contact on an
opportunity, one pending approval on a record.

**A fixed list is a `CHECK`**, except on two tables that grow without bound (`item` and
`participant`). SQLite cannot alter a `CHECK`, so a new value would mean making the table again,
and those are never made again ([size](#size-and-what-stays-out-of-the-file)). Their lists are
held by a pair of triggers each, before insert and before update, which a migration drops and
makes again in milliseconds.

<a id="shared-tables"></a>**The shared tables hold no list of the CRM's.** The catalog, the registry, talk, jobs, flows,
reports, imports, connections and the rest that any app over a catalog needs are the foundation's:
`base/sql/base.sql` is their SQL, and a file beside it each change since, which
`go run github.com/llocal-app/crm/base/cmd/copy` takes into `db/migrations/` under the next number.
The CRM adds columns of its own to them, and a test holds the rest to those files. What a tab's group,
a stage's category, or the kind of a notice, a connection, an import, a folder, a trigger or a moment
in the history may be is an app's to say (`engine/shape.go`), so none of those columns has a `CHECK`.

**One soft delete.** `record.deleted_at` is the Recycle Bin, and the only "deleted" there is.
A deleted record keeps its row and everything pointing at it; 30 days later a job deletes
the `record` row, and the foreign keys take the rest (`ON DELETE CASCADE` for what belongs to
it, `ON DELETE SET NULL` for what only pointed at it). Nothing else has a deleted flag: a
row that is not a record is either there or gone, and what is switched off instead of
removed says so in its own word (`is_active`, `removed_at`, `gone_at`).

**No record row is left behind.** Each record table has a trigger, `<table>_gone`, that
deletes the `record` row when the table's own row goes, whatever made it go: SQLite runs it
inside a foreign key's cascade too. So an opportunity's line items, deleted by the key on
`opportunity_id`, take their registry rows with them. The engine makes the same trigger for
every custom object's table, and reconcile makes it where it is missing.

**Audit.** A record's "who and when" is in `record`. A table that is not a record has
`created_at` and, where a person makes it, `created_by`; one that is edited has `updated_at`.
Changes in Setup are also written to `setup_audit`.

**A read never writes, and never takes the writer.** Nothing here is updated by looking at
it: "last viewed" is the table `recent_view`, written by a request of its own. The kit gives
every transaction the one writer, a read-only one included, so the engine reads with single
statements, exports in slices by key (`id > ? LIMIT 5000`), and asks `SELECT 1 FROM job ..`
before it takes a job's lease.

## Kept by the kit

The CRM keeps no people, no teams and no list of who holds which role. They are the kit's:
on llocal it fills them from llocal's People screen; run by itself the kit has one person,
who holds every role. This section is the shape the CRM relies on. The tables are the kit's
to make, fill and change, and these are the kit's own statements (a test holds them to what
the kit makes). The CRM only reads them, and its own tables point at `_user.id` and
`_group.id`.

```sql kit
CREATE TABLE _user (
  id         INTEGER PRIMARY KEY,           -- the person's number in this file: what an app's rows point at. Never reused
  llocal_id  TEXT NOT NULL UNIQUE,          -- the stable id the identity carries
  name       TEXT NOT NULL DEFAULT '',      -- blanked when their account is deleted
  email      TEXT NOT NULL DEFAULT '',      -- a contact detail, never a key; blanked likewise
  is_owner   INTEGER NOT NULL DEFAULT 0 CHECK (is_owner IN (0, 1)),   -- an owner of the app: always an Admin here
  gone_at    TEXT CHECK (gone_at IS strftime('%Y-%m-%dT%H:%M:%SZ', gone_at)),  -- set when the person may no longer open the app. The row stays
  outside    INTEGER NOT NULL DEFAULT 0 CHECK (outside IN (0, 1)),   -- from outside the company
  title      TEXT NOT NULL DEFAULT '',      -- what they do there, in their own words
  photo      TEXT NOT NULL DEFAULT ''       -- which version of their photo llocal has, blank for none
) STRICT;

CREATE TABLE _user_role (
  user_id    INTEGER NOT NULL REFERENCES _user(id),
  role       TEXT NOT NULL,                 -- a role's name, as llocal.json declares it
  PRIMARY KEY (user_id, role)
) STRICT, WITHOUT ROWID;

CREATE TABLE _group (
  id         INTEGER PRIMARY KEY,
  llocal_id  TEXT NOT NULL UNIQUE,
  name       TEXT NOT NULL,
  gone_at    TEXT CHECK (gone_at IS strftime('%Y-%m-%dT%H:%M:%SZ', gone_at)),  -- set when the group is removed. The row stays
  handle     TEXT NOT NULL DEFAULT ''       -- what it is mentioned by
) STRICT;

CREATE TABLE _user_group (
  user_id    INTEGER NOT NULL REFERENCES _user(id),
  group_id   INTEGER NOT NULL REFERENCES _group(id),
  PRIMARY KEY (user_id, group_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX _user_group_group ON _user_group (group_id, user_id);
```

Why these names: `person` is already the CRM's table of leads and contacts, the kit's own
type for someone signed in is `User`, and Salesforce's word for one is User. A team is one of
llocal's groups, so the kit's table is `_group` and the CRM's columns that point at it are
named `team_id`.

Why a number beside the id: the identity's id is 32 characters, and a record names three
people (who owns it, who made it, who last changed it). As text those were 130 of a registry
row's 336 bytes and the widest part of its busiest index; a note, a line of history and a
notification each name one more.

What the CRM reads, and what it needs to stay true:

| It reads | For |
|---|---|
| `_user.id`, `name`, `email` | every "who": an owner, an assignee, the author of a note, a mention. Joined, never copied |
| `_user.gone_at` | leaving a person who is gone out of pickers, round-robin and mentions, and offering an Admin their records to hand on |
| `_user.is_owner` | Admin, whatever `_user_role` says |
| `_user_role` | the roles of someone who is not the one asking: a report sent on a schedule runs as its owner, a flow asks "a Manager" to approve |
| `_group`, `_user_group` | teams: who may read a record a team has, whom a Manager shares a team with, whose turn it is |

- **A row is never deleted or replaced** in `_user` or `_group`, because the CRM's rows point
  at them with real foreign keys. The kit writes them with `INSERT .. ON CONFLICT (llocal_id)
  DO UPDATE`, never `REPLACE`, which deletes first. A person or group that goes is marked
  `gone_at`; it may lose its rows in `_user_role` and `_user_group`.
- **The person signed in is handed over with their number**: `kit.CurrentUser(r)` carries
  `_user.id` beside the identity's id.
- **`_user_role` holds what the identity would carry** for that person: the default role
  for someone given none, and every role for an owner. Then the CRM has one way to ask
  "what may this person do", signed in or not.
- **One person is enough.** Nothing below needs a second `_user` row, any `_group` row or any
  `_user_group` row. With one person, who holds every role, every access test passes and no
  screen about access shows.

**How the CRM reads them** (`base/app/people.go`): the kit hands over the person signed in with their
number and roles (`kit.CurrentUser(r)`), and records them, or what changed of them, before
the request reaches the CRM; llocal's roster fills everyone else, visited or not, with their
groups. On each request the CRM reads the person's roles as the kit recorded them, from
`_user_role`, their teams from `_user_group` and, for a Manager, everyone who shares one:
that and the access settings in memory are all a request needs to decide what it may see.
Someone whose identity carries no role holds the default, Viewer. A page's stream of what
changes asks this again at each change, so it follows the roster: someone who leaves a team
hears nothing more of its records, and someone gone has their stream ended.

The roles the CRM declares in `llocal.json`. They are fixed by a version of the CRM; an admin
does not make roles up. llocal gives them out, and the app's owners hold every one.

| `name` | Title | For |
|---|---|---|
| `admin` | Admin | Everything, Setup included. The app's owner always is one |
| `manager` | Manager | What Sales and Support do, and the records of the people they share a team with |
| `sales` | Sales | Leads, accounts, contacts, opportunities, quotes, campaigns |
| `support` | Support | Cases, contacts, accounts, knowledge |
| `viewer` | Viewer | Reading what everyone can read. What a person given no role holds |

## The catalog

The catalog says what objects there are and what fields each has. List views, record pages,
reports, import, export, flows, the API and the tools read it and nothing else, so a custom
object gets every one of them the moment it is made. A standard object and a custom one are
described by the same rows; the only difference is who made the table (a migration, or the
engine at run time) and the `__c` on the name. The engine holds the whole catalog in memory
(230 fields load in 1 ms) and reads it again when Setup changes it.

### _object

One row per object. `name` is what the API, the tools, formulas, reports and import call it;
`table_name` is where its rows are. They differ where the table could not take the name
(`case` is `support_case`) and where two objects share a table (`lead` and `contact` are
both rows of `person`).

```sql
CREATE TABLE _object (
  id               INTEGER PRIMARY KEY,
  name             TEXT NOT NULL UNIQUE,          -- 'account', 'lead', 'case', 'project__c'
  table_name       TEXT NOT NULL,                 -- 'account', 'person', 'support_case', 'project__c'
  kind             TEXT NOT NULL DEFAULT 'record' CHECK (kind IN ('record', 'detail', 'base', 'kit', 'talk')),
  base_id          INTEGER REFERENCES _object(id),   -- the object whose table and fields this one shares
  parent_field_id  INTEGER REFERENCES _field(id),    -- the lookup to the record it belongs to, or takes its access from
  default_access   TEXT CHECK (default_access IN ('edit', 'read', 'private', 'parent')),
  label            TEXT NOT NULL,                 -- 'Account'
  plural_label     TEXT NOT NULL,                 -- 'Accounts'
  icon             TEXT NOT NULL DEFAULT '',
  is_custom        INTEGER NOT NULL DEFAULT 0 CHECK (is_custom IN (0, 1)),
  removed_at       TEXT CHECK (removed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', removed_at)),   -- in Setup's bin; its table is dropped 30 days later
  created_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by       INTEGER REFERENCES _user(id),
  defined          TEXT,                       -- JSON: the app's own definition of it, as last carried in; NULL: made by a migration, or in Setup
  CHECK (is_custom = (name GLOB '*__c')),
  CHECK ((kind = 'record') = (default_access IS NOT NULL)),
  CHECK (parent_field_id IS NULL OR kind = 'detail' OR default_access = 'parent'),
  CHECK (base_id IS NULL OR kind IN ('record', 'detail'))
) STRICT;
```

| `kind` | What it is | In `record` | Who may read a row |
|---|---|---|---|
| `record` | An object with rows of its own and an owner: account, lead, contact, opportunity, case, task, a custom object | yes | `default_access`, then the owner and team ([who may read what](#who-may-read-what)) |
| `detail` | An object whose rows belong to another's: a line item, a contact role, a campaign member, a quote. No owner and no access of its own | yes | whoever may read the record `parent_field_id` points at; a change needs edit on that record |
| `base` | A table that is not an object by itself: `person` (shown as Leads and Contacts), `line_item` (an opportunity's and a quote's) and `record` (the fields every record has) | no | |
| `kit` | `user` and `team`: the kit's `_user` and `_group`, and `business_hours`, the sets of business hours a case counts in (those no booking page keeps for itself), in the catalog so that a lookup, a report and a formula (`Owner.Name`) reach them like any other object. Read only, no custom fields | no | everyone |
| `talk` | `activity`: the `item` table, in the catalog so that a report counts calls by person and a logged call or a meeting can carry the customer's own fields. Its rows are written by the composer, sync and import, never by the generic "new record" | no | the rule for talk |

`default_access` is the object's default for everyone who may read the object at all:
`edit` (everyone can change every record), `read` (everyone can read, the owner changes),
`private`, or `parent`: a record is read and changed by whoever may read and change the
record its `parent_field_id` points at (a contact follows its account), and by the private
rule when that lookup is blank. A detail object always asks its parent, so one decision
covers an opportunity, its products, its contact roles and its quotes.

The standard objects, by `name` (and `table_name` where it differs): `account`, `lead` and
`contact` (`person`), `account_person`, `opportunity`, `opportunity_contact_role`, `product`,
`price_book`, `price_book_entry`, `opportunity_line_item` and `quote_line_item`
(`line_item`), `quote`, `campaign`, `campaign_member`, `case` (`support_case`), `task`,
`event`, `article`, `activity` (`item`); the bases `person`, `line_item` and `record`; and
the kit's `user` (`_user`) and `team` (`_group`).

### _field

One row per field. `type` is one of:

| `type` | Column | Notes |
|---|---|---|
| `text` | `TEXT` | one line; `length` is the most characters (255 unless set) |
| `long_text` | `TEXT` | many lines, 131,072 characters at most. History records that it changed, not the text |
| `rich_text` | `TEXT` | a document, as JSON (`base/rich/README.md`), 1 MB at most: checked against its few kinds of block and mark when it is written, given to a screen whole and to everything else as Markdown, and searched, sorted and compared by its words. A column may still hold the HTML of before, read as the document it makes. A picture or file in it is a [`file`](#file) of the record |
| `number` | `REAL` | `scale` is the decimal places kept |
| `currency` | `INTEGER` | minor units |
| `percent` | `REAL` | |
| `date` | `TEXT` | a day |
| `datetime` | `TEXT` | a time, UTC |
| `checkbox` | `INTEGER NOT NULL DEFAULT 0` | |
| `picklist` | `TEXT` | one `_picklist_value.value` |
| `multi_picklist` | `TEXT` | values joined with `;` |
| `email`, `phone`, `url` | `TEXT` | text with a check on its form and a link on screen |
| `lookup` | `INTEGER` | `lookup_object_id` says at what: an object, `person` (a lead or a contact), `record` (any record at all), `user` or `team`. `on_delete` says what happens to this record when that one is deleted |
| `stage` | `INTEGER` | a [stage](#pipeline-and-stage) of one of the object's pipelines. Shown as Path and as a board's columns; in a formula it reads as the stage's name |
| `multi_lookup` | `TEXT` | several people, teams or records: their ids in order, joined with `;`. `field_link` is its index |
| `duration` | `INTEGER` | seconds, written and read by the company's working day and week (`1d 4h`) |
| `decimal` | `INTEGER` | an exact number, `scale` places after the point (6 unless set) counted as whole units: a value with more is refused, never rounded |
| `rank` | `TEXT` | the object's own order (`base/rank`): a new record goes last, a move puts it between two others, and a job evens the keys out. Never typed, and no history |
| `auto_number` | `TEXT` | `format` (`Q-{00000}`) and `next_number`. Unique |
| `formula` | none | worked out when read, from `formula` (see `base/formula/FORMULAS.md`); `formula_type` is what it returns |
| `rollup` | `REAL`, or `INTEGER` for a count or a sum of currency | kept current when a child is written, goes to the bin or comes back, and when a roll-up it sums changes: `rollup_fn` over `rollup_field_id` of the `rollup_object_id` records whose `rollup_lookup_id` points here and that pass `rollup_filter`. Beside a checkbox named `has_manual_<its name>` it may be typed over: typed, the checkbox is set and it no longer follows its records; blanked, it does again |

```sql
CREATE TABLE _field (
  id                    INTEGER PRIMARY KEY,
  object_id             INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,
  name                  TEXT NOT NULL,              -- the field's name everywhere: 'close_date', 'renewal_date__c'
  column_name           TEXT,                       -- its column: given once, never renamed. NULL: a formula has none
  alias                 TEXT,                       -- Salesforce's name for it where no rule gives it: 'StageName' for stage_id
  only_for_id           INTEGER REFERENCES _object(id),   -- on a shared table: the one object that has this field
  label                 TEXT NOT NULL,
  help                  TEXT NOT NULL DEFAULT '',
  type                  TEXT NOT NULL,              -- text, long_text, rich_text, number, currency, percent, date, datetime, checkbox, picklist,
                                                    -- multi_picklist, email, phone, url, lookup, stage, auto_number, formula, rollup,
                                                    -- multi_lookup, duration, decimal, rank
  length                INTEGER,
  scale                 INTEGER,
  lookup_object_id      INTEGER REFERENCES _object(id),
  on_delete             TEXT CHECK (on_delete IN ('clear', 'cascade', 'restrict')),
  values_field_id       INTEGER REFERENCES _field(id),    -- a picklist that uses another field's list of values
  controlling_field_id  INTEGER REFERENCES _field(id),    -- a picklist whose choices depend on this field's value
  converts_to_id        INTEGER REFERENCES _field(id),    -- a lead's field: the account's, contact's or opportunity's field Convert fills from it
  format                TEXT,
  next_number           INTEGER,
  formula               TEXT,
  formula_type          TEXT,   -- text, number, currency, percent, date, datetime, checkbox
  rollup_fn             TEXT CHECK (rollup_fn IN ('count', 'sum', 'min', 'max')),
  rollup_object_id      INTEGER REFERENCES _object(id),
  rollup_lookup_id      INTEGER REFERENCES _field(id),
  rollup_field_id       INTEGER REFERENCES _field(id),
  rollup_filter         TEXT,
  default_value         TEXT,                       -- a value, or a formula when it starts with '='
  is_required           INTEGER NOT NULL DEFAULT 0 CHECK (is_required IN (0, 1)),
  is_unique             INTEGER NOT NULL DEFAULT 0 CHECK (is_unique IN (0, 1)),
  is_indexed            INTEGER NOT NULL DEFAULT 0 CHECK (is_indexed IN (0, 1)),   -- "filtered often"
  is_tracked            INTEGER NOT NULL DEFAULT 0 CHECK (is_tracked IN (0, 1)),   -- its changes go to field_history
  is_searchable         INTEGER NOT NULL DEFAULT 0 CHECK (is_searchable IN (0, 1)), -- its text goes into search
  is_name               INTEGER NOT NULL DEFAULT 0 CHECK (is_name IN (0, 1)),      -- the record's name, copied to record.name
  is_read_only          INTEGER NOT NULL DEFAULT 0 CHECK (is_read_only IN (0, 1)), -- only the engine writes it
  is_custom             INTEGER NOT NULL DEFAULT 0 CHECK (is_custom IN (0, 1)),
  removed_at            TEXT CHECK (removed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', removed_at)),   -- in Setup's bin for 30 days
  created_at            TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by            INTEGER REFERENCES _user(id),
  kind                  TEXT,                       -- what an app calls it where a type has several kinds
  UNIQUE (object_id, column_name),
  CHECK (is_custom = (name GLOB '*__c')),
  CHECK ((type = 'formula') = (column_name IS NULL)),
  CHECK (column_name IS NULL OR is_custom = (column_name GLOB '*__c')),
  CHECK (is_custom = 1 OR column_name IS NULL OR column_name = name),
  CHECK ((type IN ('lookup', 'multi_lookup')) = (lookup_object_id IS NOT NULL)),
  CHECK ((type = 'formula') = (formula IS NOT NULL)),
  CHECK ((type = 'formula') = (formula_type IS NOT NULL)),
  CHECK ((type = 'rollup') = (rollup_fn IS NOT NULL)),
  CHECK ((type = 'auto_number') = (format IS NOT NULL))
) STRICT;
CREATE UNIQUE INDEX _field_named   ON _field (object_id, coalesce(only_for_id, 0), name) WHERE removed_at IS NULL;
CREATE UNIQUE INDEX _field_is_name ON _field (object_id) WHERE is_name = 1;
```

- **Where a field lives.** `object_id` is the object, except on a shared table, where it is
  the base: a field of `person` belongs to leads and contacts both unless `only_for_id`
  names one of them, and a field of `line_item` to an opportunity's lines and a quote's
  likewise. The fields of `record` (`owner_id`, `owner_team_id`, `created_at`, `created_by`,
  `updated_at`, `updated_by`, `last_activity_at`) belong to every record and detail object.
- **A name and a column.** `name` is what people, formulas, the API and import call the
  field, and an admin may change a custom field's. `column_name` is where its values are, given when the
  field is made and never changed: a standard field's is its name; a custom field's is its
  name if no column of the table has that name, else the name with `_2`, `_3` before the
  `__c` (`region__c`, then `region_2__c`). So renaming a field touches no column and no
  index, a downloaded copy of the file still reads sensibly, and two fields may share a
  name where they do not share an object: `region__c` a picklist on leads and `region__c` a
  text on contacts are two rows here, `only_for_id` apart, over two columns of `person`.
  The engine refuses a name that an object would then see twice.
- **A label is its object's alone.** No two fields an object shows share a label, whatever
  the case, and no two objects share a label or a plural: the engine refuses a field or an
  object, made, relabelled or restored, whose label is taken there, with a sentence. It is a
  check and not an index, so a row a customer's file already holds can never stop the app
  starting. A later migration (`004_labels.sql`) relabels what the first one wrote twice:
  `opportunity_line_item` is Opportunity Product, and `closed_at` and `converted_at` are
  Closed At and Converted At beside the checkboxes Closed and Converted.
- **A person's own deals lead with the open ones.** `005_open_first.sql` sorts the standard
  Mine view of opportunities by Closed, then Close Date: the soonest to close at the top, the
  closed ones after.
- **`alias`.** A formula pasted from Salesforce says `StageName`, `CloseDate`,
  `Account.Industry`. Most of its names map by rule (`CloseDate` is `close_date`); `alias`
  holds the ones that do not, and is looked up among the fields the object has, so a lead's
  alias and a contact's never meet. Import uses the same names to suggest a mapping, and
  gives the alias to a custom field it makes for a source's standard one (`Fax`,
  `OtherStreet`). `base/formula/FORMULAS.md` lists the standard aliases.
- **`converts_to_id`.** What Convert carries from a lead: its Industry to the new account's,
  a custom "Product interest" to the opportunity's field of that name. Import sets it from
  the source's own lead mapping.
- **Required and unique.** `is_required` is checked by the engine on every write a person or
  a tool makes, and not by the column, so a field can become required while old rows are
  blank and an import can bring rows that lack it (it reports them). A change by someone
  the field is hidden from is not refused over it, which would tell them it is blank; a
  record they make still needs it. `is_unique` is a
  partial unique index on the column, so it holds whatever writes.
- **`on_delete`.** `cascade`: this record goes to the bin with that one, and comes back with
  it (line items with their opportunity; an account's contacts and opportunities with the
  account). `restrict`: that one cannot be deleted while this points at it (an account with
  cases). `clear`: the lookup is emptied when that one is purged from the bin. For a
  standard lookup the foreign key says what the purge does.
- Every text, number, date and picklist value a formula or a validation rule refers to is a
  field here, so a field cannot be removed while a formula names it: the engine reads the
  formulas (a few hundred at most) when asked to remove one.

### _picklist_value

The values of a picklist or multi-picklist field. Rows hold `value`; people see `label`.
Renaming a label touches no row. Renaming a `value` is a job that rewrites the column in
slices. A retired value (`is_active = 0`) stays on the rows that have it and is no longer
offered. A picklist with no values yet takes whatever text it is given: a list whose values
are kept elsewhere (a campaign member's status) is held by that table's own key.

```sql
CREATE TABLE _picklist_value (
  id          INTEGER PRIMARY KEY,
  field_id    INTEGER NOT NULL REFERENCES _field(id) ON DELETE CASCADE,
  value       TEXT NOT NULL CHECK (value NOT LIKE '%;%'),
  label       TEXT NOT NULL,
  position    INTEGER NOT NULL DEFAULT 0,
  color       TEXT NOT NULL DEFAULT '',
  meaning     TEXT,   -- closed, converted
  is_default  INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0, 1)),
  is_active   INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  parent_id   INTEGER REFERENCES _picklist_value(id),   -- a choice in two steps: the first choice this one sits under
  UNIQUE (field_id, value)
) STRICT;
CREATE UNIQUE INDEX _picklist_value_default ON _picklist_value (field_id) WHERE is_default = 1;

CREATE TABLE _picklist_dependency (
  value_id              INTEGER NOT NULL REFERENCES _picklist_value(id) ON DELETE CASCADE,   -- this choice is offered
  controlling_value_id  INTEGER NOT NULL REFERENCES _picklist_value(id) ON DELETE CASCADE,   -- when the controlling field has this value
  PRIMARY KEY (value_id, controlling_value_id)
) STRICT, WITHOUT ROWID;
```

A picklist whose `controlling_field_id` names another picklist of the object depends on it:
each of its values with rows in `_picklist_dependency` is offered, and accepted on a write,
only while the controlling field holds one of those values; a value with none is offered
always. A write that leaves a dependent value the controlling field no longer offers it with
is refused beside the dependent field, unless either of the two is hidden from the person
writing: the refusal would tell them its value. Setup sets both with the field's values, each with
its `when`, and the controlling field cannot be removed while one depends on it.

`meaning` is what the engine must know about a value that an admin may rename: which task
statuses count as done (`closed`), and which lead status Convert sets (`converted`). Two
lists are not picklist values, because records point at them and they carry more: stages
are rows of [`stage`](#pipeline-and-stage), and a campaign's member statuses are rows of
[`campaign_member_status`](#campaign-campaign_member_status-campaign_member).

### field_link

What a `multi_lookup`'s column says, one row an id, so "whose crew has Bo" is answered by an
index. Two triggers on the field's table write it, made with the field, so the column is the
only place anything else writes. `target` is a record's, a person's or a team's id, as the
field's `lookup_object_id` says. A record purged from the bin is taken out of the columns that
hold it.

```sql
CREATE TABLE field_link (
  field_id   INTEGER NOT NULL REFERENCES _field(id) ON DELETE CASCADE,
  target     INTEGER NOT NULL,
  record_id  INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  PRIMARY KEY (field_id, target, record_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX field_link_record ON field_link (record_id, field_id);
```

### _section, _section_field, _list_view, view_columns, _tab, _validation_rule

How an object is laid out and listed. All of it is Setup's and none of it is large.

```sql
CREATE TABLE _section (                -- a block of fields on a record's page and its form
  id          INTEGER PRIMARY KEY,
  object_id   INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,
  label       TEXT NOT NULL,
  position    INTEGER NOT NULL DEFAULT 0,
  UNIQUE (object_id, label)
) STRICT;

CREATE TABLE _section_field (
  section_id  INTEGER NOT NULL REFERENCES _section(id) ON DELETE CASCADE,
  field_id    INTEGER NOT NULL REFERENCES _field(id) ON DELETE CASCADE,
  position    INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (section_id, field_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE _list_view (
  id              INTEGER PRIMARY KEY,
  object_id       INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,
  name            TEXT NOT NULL,
  user_id         INTEGER REFERENCES _user(id),   -- whose it is; NULL: the CRM's own. `share` says who else sees it
  scope           TEXT NOT NULL DEFAULT 'all',   -- all, mine, my_teams, recent, watched, waiting
  filters         TEXT NOT NULL DEFAULT '[]',     -- JSON: [{"field": <_field.id>, "op": "=", "value": ..}], all of them must hold
  columns         TEXT NOT NULL DEFAULT '[]',     -- JSON: [<_field.id>, ..] in order
  sort            TEXT NOT NULL DEFAULT '[]',     -- JSON: [{"field": <_field.id>, "desc": false}]
  layout          TEXT NOT NULL DEFAULT 'table',   -- table, board
  board_field_id  INTEGER REFERENCES _field(id),  -- a board's columns: a stage or a picklist
  position        INTEGER NOT NULL DEFAULT 0,
  is_standard     INTEGER NOT NULL DEFAULT 0 CHECK (is_standard IN (0, 1)),   -- All, Mine, Recently viewed: made with the object, never removed
  created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  updated_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at))
, group_field_id INTEGER REFERENCES _field(id)) STRICT;   -- its rows are in groups by it; a lookup to the object itself: each under its parent

CREATE TABLE view_columns (            -- the columns one person wants in a view, in place of the view's
  user_id       INTEGER NOT NULL REFERENCES _user(id),
  list_view_id  INTEGER NOT NULL REFERENCES _list_view(id) ON DELETE CASCADE,
  columns       TEXT NOT NULL,         -- JSON, as _list_view.columns
  PRIMARY KEY (user_id, list_view_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX view_columns_view ON view_columns (list_view_id);

CREATE TABLE _tab (                    -- which objects are tabs, in which app, in what order
  app         TEXT NOT NULL,   -- sales, service
  object_id   INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,
  position    INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (app, object_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE _validation_rule (
  id          INTEGER PRIMARY KEY,
  object_id   INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,
  name        TEXT NOT NULL,
  criteria    TEXT NOT NULL,           -- a formula: when it is true the save is refused
  message     TEXT NOT NULL,           -- the sentence shown
  field_id    INTEGER REFERENCES _field(id) ON DELETE SET NULL,   -- shown beside this field; NULL: at the top
  is_active   INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  UNIQUE (object_id, name)
) STRICT;
```

- A list view is one of the two kinds of list the CRM has: it keeps itself current. (The
  other is a campaign's members, which are fixed.) Its JSON names fields by id, so renaming a
  field breaks nothing; a field of a record this one looks up to is the ids along the way,
  `[<the lookup's id>, <the field's id>]`. "Default columns" in Setup are the `columns` of
  the object's standard All view.
- A view's `scope` is whose records it lists: all, mine, my teams', those the person opened
  lately, or `waiting`: those a customer's mail waits on an answer at, where the customer wrote
  last on a mail thread linked to the record in the last 14 days, the person's own first and
  the longest wait first. Deals, leads and contacts each have it as the standard view
  "Waiting for reply".
- A layout is the object's sections and the fields in each. There is one layout per object:
  no record types, no page builder. A field of `person` can sit in a section of `lead` and a
  section of `contact`.
- A validation rule is saved through Setup (`POST /api/setup/rules/<object>`), which reads
  its criteria as a formula that gives yes or no before keeping it, and refuses
  `ISCHANGED` or `PRIORVALUE` of a roll-up that cannot be typed over: roll-ups are worked
  out after the rules, so a rule never sees what a save changes of one. Every active rule of
  the object, and of the table it shares, is tested on every create and change; a rule whose
  criteria can no longer be read is shown as broken and refuses nothing. A save that points
  a lookup at a record the person may not read is refused for that alone, with no rule
  tested, since a rule's answer would tell them of that record. The catalog gives an
  object's rules to Admins only.
- Related lists are not stored. A record's page lists, for each lookup that points at its
  object, the records that point at it, in the order of the tabs, with the columns of that
  object's All view.

### How a custom field or object becomes real

Setup, import and the tools all call the same engine functions, and each does its work in
one transaction on the kit's one writer, so the catalog and the file cannot disagree after
it commits:

| Asked for | Catalog | File |
|---|---|---|
| A custom object "Project" | a `_object` row `project__c`; `_field` rows for `name` (text, or `auto_number`) and anything else asked; its standard list views, a section, and a `_tab` row if it is a tab; `object_access` rows | `CREATE TABLE project__c (id INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE, name TEXT) STRICT` and its trigger `project__c_gone` |
| A custom field | a `_field` row, with its `column_name` | `ALTER TABLE t ADD COLUMN <column_name> <type>` (2 ms on a table of 100,000 rows, 6 ms on `item` at 5 million: the rows are not touched). A formula field has no column |
| A custom lookup | the same, with `lookup_object_id` | the column, with no `REFERENCES`, and `CREATE INDEX t__<column> ON t (<column>)` |
| Unique, or "filtered often" | `is_unique`, `is_indexed` | `CREATE UNIQUE INDEX t__<column>__u ON t (<column>) WHERE <column> IS NOT NULL`, or `CREATE INDEX t__<column> ON t (<column>)` (120 to 270 ms at 100,000 rows) |
| A field renamed | `_field.name`, and every formula that names it rewritten | nothing |
| A field removed | `removed_at` set. It is gone from every screen at once, its name is free at once, and it can be put back for 30 days | nothing yet. Then a job, in slices: its `field_history` rows deleted, its column emptied, its indexes dropped; then the column dropped if the table has under 50,000 rows, and otherwise renamed `gone_<field id>__c` and left, empty; then the `_field` row deleted |
| An object removed | `removed_at` set, likewise | 30 days on a job deletes its records in slices, drops the table, and deletes the catalog rows |
| A type changed | in place only where the stored form is the same (text, email, phone, a web address or a picklist to text or long text; a number to a percent and back). Any other, on a table of 50,000 rows or fewer, is in one transaction: the old `_field` row removed, a new one of the same name, label, help and settings over a new column, its `_section_field`, `field_access`, `stage_field`, `pipeline_field` and `field_history` rows moved to it, and every value that converts copied in; a larger table is refused | the old field and the values that did not convert are dropped as a removed field is |

Rules for what is made at run time:

- **A column added at run time takes no `CHECK`**, and no default but a checkbox's `0`.
  Adding a column is quick because no row is read; a check would read them all, with the
  writer held.
- **An index on a table of over 200,000 rows is made by a job**, at a quiet hour, not in
  Setup's transaction. Until a unique field's index exists the engine checks for the value
  itself on each write. If the index cannot be made because values repeat, the job fails
  with that sentence, the catalog gives it as the field's `problem` for Setup to show, and
  nothing else stops. A job asked for again after it gave up is tried again, and every
  start asks again for each missing index.
- **Dropping a column rewrites every row**: 1 second at 100,000 sparse rows and 6 when all
  200 fields are full, with the writer held, where the kit gives a waiting save 5. Hence the
  50,000 rows above, and the quiet hour.

**Reconcile** runs at every start, after the kit's migrations and before the first request.
It reads the file's tables, columns, indexes and triggers once (`sqlite_schema` and
`pragma_table_info`), walks the catalog, and makes whatever the catalog names and the file
lacks: a custom object's table and its trigger, a field's column. A missing index it queues
as a job. It never drops anything and never fails a start. With nothing to do it takes 3 to
5 ms, so it can run every time; it found nothing on its second run; and it rebuilt 5 custom
tables, 215 columns and 6 indexes from the catalog alone in 180 ms when only the rows of one
install were copied into another. So a customer's own fields and objects are data: wherever
the catalog's rows go, the tables follow.

## Records

### record

The registry: one row for every record of every `record` and `detail` object. It is what
makes the rest small. A record's table holds only its own fields; who has it, who made and
changed it and when, and whether it is in the bin are here, once, in the same columns for
every object, custom ones included. And anything that can hang on "a record" (a task's
subject, a file, a tag, a follower, a line of history, a link from a mail thread) points at
`record.id` with a real foreign key, whatever the record is.

```sql
CREATE TABLE record (
  id                INTEGER PRIMARY KEY AUTOINCREMENT,
  object_id         INTEGER NOT NULL REFERENCES _object(id),
  name              TEXT NOT NULL DEFAULT '' COLLATE NOCASE,   -- the record's name field, copied here by the engine on every write of it
  owner_id          INTEGER REFERENCES _user(id),    -- the person who has it
  owner_team_id     INTEGER REFERENCES _group(id),   -- the team it is with
  created_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by        INTEGER REFERENCES _user(id),    -- NULL: nobody here (a form, mail, an import, a flow)
  created_through   TEXT,                            -- what it came through when not a person at a screen: 'Claude', 'import', 'form', 'flow'
  updated_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at)),
  updated_by        INTEGER REFERENCES _user(id),
  last_activity_at  TEXT CHECK (last_activity_at IS strftime('%Y-%m-%dT%H:%M:%SZ', last_activity_at)),   -- the latest thing said or done about it
  deleted_at        TEXT CHECK (deleted_at IS strftime('%Y-%m-%dT%H:%M:%SZ', deleted_at)),   -- in the Recycle Bin since then
  deleted_by        INTEGER REFERENCES _user(id),
  deleted_with_id   INTEGER REFERENCES record(id) ON DELETE CASCADE   -- deleted because that record was: restored and purged with it
) STRICT;
CREATE INDEX record_owner        ON record (object_id, owner_id, updated_at) WHERE deleted_at IS NULL AND owner_id IS NOT NULL;
CREATE INDEX record_team         ON record (object_id, owner_team_id) WHERE deleted_at IS NULL AND owner_team_id IS NOT NULL;
CREATE INDEX record_name         ON record (object_id, name) WHERE deleted_at IS NULL;
CREATE INDEX record_updated      ON record (object_id, updated_at) WHERE deleted_at IS NULL;
CREATE INDEX record_created      ON record (object_id, created_at) WHERE deleted_at IS NULL;
CREATE INDEX record_deleted      ON record (deleted_at) WHERE deleted_at IS NOT NULL;
CREATE INDEX record_deleted_with ON record (deleted_with_id) WHERE deleted_with_id IS NOT NULL;
```

- **Every record table** starts `id INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE
  CASCADE` and has the trigger `<table>_gone`. The engine writes the `record` row and the
  object's row in one transaction. Deleting either deletes the other: the key one way, the
  trigger the other.
- **`object_id`** says what the record is. A lead and a contact are both rows of `person` and
  differ only here: converting a lead into a new contact changes `object_id` from `lead` to
  `contact`, and nothing that points at the person has to move.
- **`name`** is a copy, the one deliberate one. With it, whatever points at a `record_id`
  can show what the record is called with one join and no knowledge of its table: a
  timeline, the bell, the bin, search results, "recently viewed". And the commonest list of
  all, an object's records by name, is one walk of `record_name`. The column folds case
  (`NOCASE`), so that list and `name LIKE 'ab%'` both use the index.
- **Who has it.** `owner_team_id` is the team it is with and `owner_id` the person who has
  it: either, both or neither. A new case sits with Support and nobody; taken, it is Cy's and
  still Support's, so the team's view, its numbers and a reopened case's way back all hold.
  Detail objects have neither. An imported record whose owner is not here yet has no
  `owner_id` and a row in [`pending_user`](#import), so it follows that person the day they
  are let in.
- **`last_activity_at`** is kept by the engine: when an item is written on a conversation
  linked to the record, a task about it is completed, or an event about it passes. It is the
  "not touched in 90 days" filter, and changes neither `updated_at` nor any index.
- **The Recycle Bin** is `deleted_at IS NOT NULL AND deleted_with_id IS NULL`: what someone
  deleted, without what went with it. Deleting a record sets `deleted_at` on it and on every
  record whose lookup to it says `cascade` (an opportunity's line items, an account's
  contacts), each with `deleted_with_id`; restoring clears them all. A unique value stays
  the binned record's: a unique index is on the object's own table, which does not know
  `deleted_at`, so a second record with that value is refused with a sentence that names the
  one in the bin, and an import that meets its key restores it instead. A restore therefore
  never meets its value taken. A detail record deleted by itself (a line removed from an opportunity, a member from a campaign) is
  not binned: its row is deleted, so the same contact can be put back on the campaign.
- **The purge**, 30 days on, is a job. For each record it first deletes what hangs on it in
  number (`conversation_link`, `field_history`, `record_link`), a slice at a time, then the
  `record` row, whose keys take the rest.
- **What the indexes are for.** `record_owner`: "mine", newest first, straight off the index,
  and one arm of the private filter. `record_team`: a team's queue, and the other arm.
  `record_name` and `record_updated`: a list in its two usual orders, walked 50 rows at a
  time, and "changed since" for export and sync. `record_created`: reports by the day a
  record was made. The rest are the bin, and foreign keys. Every query names `object_id` and
  says `deleted_at IS NULL`, so every index starts with one and leaves out the other.
- **What it costs.** 246 bytes a record with its indexes, and 148 for a detail record (no
  owner, no name): 49 MB for 200,000 records. People are integers here; with the identity's
  32-character ids the proof's registry was 336 bytes. A join from a record's table to here
  is a lookup by rowid, about 1 microsecond a row in the proof.

### record_link

A tie between two records that no lookup holds: the second and third contact on a task or
an event (its `who_id` and `what_id` stay the first), and another system's labelled
associations between any two objects.

```sql
CREATE TABLE record_link (
  record_id   INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  related_id  INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  label       TEXT,                    -- what the tie is, where the source said: 'Billing contact'
  PRIMARY KEY (record_id, related_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX record_link_related ON record_link (related_id, record_id);
```

A link shows on both records, to whoever may read both. The engine reads a task's and an
event's links, with `who_id` and `what_id`, when it works out the account they belong to.

## The company and access

### company, company_domain

One row of settings, made by the migration. A domain listed here is the company's own:
mail between its addresses is never a customer's, and nobody at them is offered as a lead.
An Admin who connects a mailbox adds its domain, unless anyone can have an address there
(gmail.com): nobody else's word for it is taken, since mail with a domain listed here is not
kept. An Admin keeps the list in Setup's Activity capture.

```sql
CREATE TABLE company (
  id                    INTEGER PRIMARY KEY CHECK (id = 1),
  name                  TEXT NOT NULL DEFAULT '',
  currency              TEXT NOT NULL DEFAULT 'USD',       -- ISO 4217; every amount in the file is in it
  currency_digits       INTEGER NOT NULL DEFAULT 2 CHECK (currency_digits BETWEEN 0 AND 4),
  time_zone             TEXT NOT NULL DEFAULT 'UTC',       -- IANA, for people who set none and for days in reports
  fiscal_year_month     INTEGER NOT NULL DEFAULT 1 CHECK (fiscal_year_month BETWEEN 1 AND 12),   -- the year starts here: the forecast's quarters, and every this_quarter and this_year
  business_hours_id     INTEGER REFERENCES business_hours(id) ON DELETE SET NULL,
  notice_mailbox_id     INTEGER REFERENCES mailbox(id),    -- sends notices and scheduled reports
  mail_days             INTEGER NOT NULL DEFAULT 90 CHECK (mail_days IN (30, 90, 365)),   -- how far back a mailbox's first sync goes
  personal_mail         TEXT CHECK (personal_mail IN ('shared', 'owner')),   -- mail synced from a person's own mailbox: read as any mail is, or only by them. NULL: not chosen yet
  sequence_daily_limit  INTEGER NOT NULL DEFAULT 100,      -- sequence mail a mailbox may send in a day
  case_close_days       INTEGER NOT NULL DEFAULT 4,        -- a solved case closes after this many days
  ticked_at             TEXT CHECK (ticked_at IS strftime('%Y-%m-%dT%H:%M:%SZ', ticked_at)),   -- llocal's schedule last called /_tick: whether due work runs by itself yet
  updated_at            TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at)),
  updated_by            INTEGER REFERENCES _user(id)
, score_warm            INTEGER NOT NULL DEFAULT 40, score_hot INTEGER NOT NULL DEFAULT 70, language TEXT NOT NULL DEFAULT 'en', languages TEXT NOT NULL DEFAULT '["en"]' CHECK (json_valid(languages) AND json_type(languages) = 'array'), week_start INTEGER CHECK (week_start BETWEEN 1 AND 7), quote_terms TEXT NOT NULL DEFAULT '', document_address TEXT NOT NULL DEFAULT '', document_phone TEXT NOT NULL DEFAULT '', document_email TEXT NOT NULL DEFAULT '', document_tax_number TEXT NOT NULL DEFAULT '', logo BLOB CHECK (length(logo) <= 102400), logo_type TEXT CHECK (logo_type IN ('image/png', 'image/jpeg', 'image/webp', 'image/gif')), tax_rate INTEGER NOT NULL DEFAULT 0 CHECK (tax_rate BETWEEN 0 AND 10000), capture_roles TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(capture_roles) AND json_type(capture_roles) = 'array'), largest_file INTEGER NOT NULL DEFAULT 250 CHECK (largest_file BETWEEN 1 AND 2048), emoji_open INTEGER NOT NULL DEFAULT 1 CHECK (emoji_open IN (0, 1))) STRICT;
-- score_warm, score_hot: a lead's score is Warm from the first, Hot from the second, Cold under both.
-- language: BCP 47, what a reader whose browser asks for nothing offered gets; languages: those offered
-- to people and customers; week_start: 1 Monday to 7 Sunday, NULL as the reader's language has it.
-- quote_terms: what every new quote's terms start as, written once in Setup.
-- document_*: what the company signs a quote with (its address as it writes it, phone, email, and
-- registration or tax number), written once in Setup; logo: its mark on them, 100 KB at most.
-- tax_rate: the sales tax on every quote, in hundredths of a percent (881 is 8.81%); 0 charges none.
-- capture_roles: JSON, the company's role addresses that are not sales, by the part before the @ ('jobs'):
-- mail to or from one at any of its domains is never captured (Activity capture, below).
-- largest_file: the most one file may be, in megabytes. emoji_open: whether everyone may add an emoji, or an Admin alone.
INSERT INTO company (id) VALUES (1);

CREATE TABLE company_domain (
  domain  TEXT PRIMARY KEY CHECK (domain = lower(domain))
) STRICT, WITHOUT ROWID;
```

`personal_mail` has no default here: connecting the first personal mailbox asks for it.
Under `owner`, a thread synced from a person's mailbox is made with `private_user_id` set
to them, and they may share it; changing the setting changes what happens to threads synced
after.

### user_setting

A person's own settings. There is a row only once they change one; without it the defaults
hold, so a person the kit lists can be given a record or mentioned before their first visit.

```sql
CREATE TABLE user_setting (
  user_id            INTEGER PRIMARY KEY REFERENCES _user(id),
  is_away            INTEGER NOT NULL DEFAULT 0 CHECK (is_away IN (0, 1)),   -- skipped when work is handed round a team
  time_zone          TEXT,                            -- NULL: the company's
  signature          TEXT NOT NULL DEFAULT '',
  notify             TEXT NOT NULL DEFAULT '{}',      -- JSON: for each kind of notice, 'bell', 'mail', 'both' or 'off'
  home_app           TEXT NOT NULL DEFAULT '',        -- sales, service; '': not chosen
  home_dashboard_id  INTEGER REFERENCES dashboard(id) ON DELETE SET NULL,   -- the dashboard on Home; NULL: the app's ready-made one
  updated_at         TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at))
, language TEXT, most_open INTEGER CHECK (most_open > 0), queue_team_id INTEGER REFERENCES _group(id), csv_separator TEXT CHECK (csv_separator IN (',', ';')), enter_sends INTEGER NOT NULL DEFAULT 1 CHECK (enter_sends IN (0, 1)), emoji TEXT NOT NULL DEFAULT '{}', push_words INTEGER NOT NULL DEFAULT 1 CHECK (push_words IN (0, 1)), install_offered TEXT NOT NULL DEFAULT '', look TEXT CHECK (look IN ('light', 'dark'))) STRICT;
```

The columns after `updated_at` came later, each by `ALTER TABLE`, so their line starts with a comma.
`language` is NULL for the browser's, where the company offers it, else the company's (`027_languages.sql`).
`most_open` is the most open cases the person is given at once by routing (NULL: no limit), set
by an Admin on their page in Setup's People; `queue_team_id` is the team the person's queue last
showed (NULL: every team), set from the switcher at the queue's head (`067_routing.sql`).
`csv_separator` is what splits the CSV files the person takes out (NULL: a semicolon where their
language's decimal mark is a comma, else a comma; `100_separator.sql`). `enter_sends` is whether Enter
sends what is written a line at a time, or starts another line (`103_drafts.sql`). `emoji` is JSON: the
person's skin tone and how much they use each emoji, which the page tells as it is left (`104_emoji.sql`).
`push_words` is whether what was written shows in the notifications on the person's devices, and
`install_offered` where installing the app was offered to them, once each: phone, computer (`109_device.sql`). `look` is
whether the pages are light or dark (NULL: as the person's device says; `110_look.sql`).

### push_device, push and push_key

For an app that is installed and tells people with its pages closed; the CRM doesn't yet, and holds none.
`push_device` is a browser somebody asked to be told on, by the address its maker gave it: it goes with the
sign-in it came by, and with its person. `push` is what is told there, one row a topic, which waits while
`due_at` is set and can be taken back while `told_at` is: its words are gone once they are told, the row a
week later. `push_key` signs. None of the three is in an export.

```sql
CREATE TABLE push_key (
  id          INTEGER PRIMARY KEY CHECK (id = 1),
  secret      BLOB NOT NULL                               -- sealed: what the app signs with
) STRICT;
CREATE TABLE push_device (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,          -- never another's: its browser keeps it
  user_id     INTEGER NOT NULL REFERENCES _user(id),
  session     TEXT NOT NULL,                              -- the sign-in it came by, and goes with
  address     TEXT NOT NULL UNIQUE,                       -- where its browser's maker takes what is for it
  public_key  BLOB NOT NULL,                              -- what is encrypted for it alone
  auth        BLOB NOT NULL,
  browser     TEXT NOT NULL,                              -- by the names people know them: Chrome
  system_name TEXT NOT NULL,                              -- Windows
  is_app      INTEGER NOT NULL CHECK (is_app IN (0, 1)),  -- installed there, not a page in a tab
  state       TEXT NOT NULL DEFAULT 'on' CHECK (state IN ('on', 'lost', 'removed')),  -- lost: its maker knows it no more, until it is saved again. removed: by the person, until it hears of it
  seen_at     TEXT NOT NULL CHECK (seen_at IS strftime('%Y-%m-%dT%H:%M:%SZ', seen_at))
) STRICT;
CREATE INDEX push_device_user ON push_device (user_id);
CREATE TABLE push (
  device_id   INTEGER NOT NULL REFERENCES push_device(id) ON DELETE CASCADE,
  topic       TEXT NOT NULL,
  turn        INTEGER NOT NULL,                           -- any number: which of the topic's this is
  say         TEXT NOT NULL,                              -- JSON, blank once it is told
  tries       INTEGER NOT NULL DEFAULT 0,
  made_at     TEXT NOT NULL CHECK (made_at IS strftime('%Y-%m-%dT%H:%M:%SZ', made_at)),
  due_at      TEXT CHECK (due_at IS strftime('%Y-%m-%dT%H:%M:%SZ', due_at)),   -- NULL: nothing waits
  told_at     TEXT CHECK (told_at IS strftime('%Y-%m-%dT%H:%M:%SZ', told_at)), -- NULL: nothing of the topic is there
  PRIMARY KEY (device_id, topic)
) STRICT, WITHOUT ROWID;
CREATE INDEX push_due ON push (due_at) WHERE due_at IS NOT NULL;
CREATE TRIGGER push_device_left AFTER UPDATE OF gone_at ON _user WHEN NEW.gone_at IS NOT NULL BEGIN
  DELETE FROM push_device WHERE user_id = NEW.id;
END;
```

### draft

What a person has written and not sent, in an app where it is written a line at a time: one a
place, read and changed by nobody but them, and in no export. The page keeps it as it is typed and
tells the server once they pause, so what is begun on one device goes on at another.

```sql
CREATE TABLE draft (
  user_id     INTEGER NOT NULL REFERENCES _user(id),
  place       TEXT NOT NULL,                              -- where it is being written, as the app names it
  doc         TEXT NOT NULL,                              -- the document
  files       TEXT NOT NULL DEFAULT '[]',                 -- JSON: the files beside it
  changed_at  TEXT NOT NULL CHECK (changed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', changed_at)),
  PRIMARY KEY (user_id, place)
) STRICT, WITHOUT ROWID;
```

### emoji

The company's own emoji, beside those everyone has: a picture, or another name for one. Its files are
kept as every file is, so none is stored twice and none is left once nothing names it. Whoever added one takes it
away, or an Admin; where it was used, `:party:` is left. A bundle carries them, their pictures with them.

```sql
CREATE TABLE emoji (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL UNIQUE,                       -- without its colons
  means       TEXT,                                       -- another name for: 🎉, or :party:
  sha256      TEXT,                                       -- its picture, kept as every file is
  still       TEXT,                                       -- the same standing still, where it moves
  created_at  TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by  INTEGER REFERENCES _user(id)
) STRICT;
```

### user_seen

When each person first and last had the CRM open, for Setup's People page. It is written as the first
of their pages opens its stream of live changes and as each one's ends; whoever has one open is here now. An agent's
request writes nothing, and nor does llocal's schedule.

```sql
CREATE TABLE user_seen (
  user_id   INTEGER PRIMARY KEY REFERENCES _user(id),
  first_at  TEXT NOT NULL CHECK (first_at IS strftime('%Y-%m-%dT%H:%M:%SZ', first_at)),
  last_at   TEXT NOT NULL CHECK (last_at IS strftime('%Y-%m-%dT%H:%M:%SZ', last_at))
, came_at TEXT CHECK (came_at IS strftime('%Y-%m-%dT%H:%M:%SZ', came_at)), came_before_at TEXT CHECK (came_before_at IS strftime('%Y-%m-%dT%H:%M:%SZ', came_before_at))) STRICT;
```

`came_at` is when this visit of theirs began and `came_before_at` the one before it, a visit being all
they do with no four hours' rest in it (`asked.sql`).

A person's language is theirs (`user_setting.language`, else their browser's); the company's
currency, time zone, fiscal year and the day its week starts are the company's, whoever
reads. A customer on the help center or a booking page gets their browser's language where
the company offers it. `LANGUAGES.md` has the whole design.

### object_access, field_access, team_object

What the CRM itself decides about access: what a role may do with each object, which fields
a role does not see or cannot change, and which teams records of which objects may be with.
Who holds a role and who is in a team is the kit's.

```sql
CREATE TABLE object_access (
  role            TEXT NOT NULL,           -- 'manager', 'sales', 'support', 'viewer'
  object_id       INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,
  can_create      INTEGER NOT NULL DEFAULT 0 CHECK (can_create IN (0, 1)),
  can_read        INTEGER NOT NULL DEFAULT 0 CHECK (can_read IN (0, 1)),
  can_edit        INTEGER NOT NULL DEFAULT 0 CHECK (can_edit IN (0, 1)),
  can_delete      INTEGER NOT NULL DEFAULT 0 CHECK (can_delete IN (0, 1)),
  can_view_all    INTEGER NOT NULL DEFAULT 0 CHECK (can_view_all IN (0, 1)),
  can_modify_all  INTEGER NOT NULL DEFAULT 0 CHECK (can_modify_all IN (0, 1)),
  PRIMARY KEY (role, object_id),
  CHECK (can_read = 1 OR can_create + can_edit + can_delete + can_view_all + can_modify_all = 0),
  CHECK (can_edit = 1 OR can_delete = 0),
  CHECK (can_modify_all = 0 OR can_edit + can_delete + can_view_all = 3)
) STRICT, WITHOUT ROWID;

CREATE TABLE field_access (
  role      TEXT NOT NULL,
  field_id  INTEGER NOT NULL REFERENCES _field(id) ON DELETE CASCADE,
  access    TEXT NOT NULL CHECK (access IN ('hidden', 'read_only')),
  PRIMARY KEY (role, field_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE team_object (               -- records of this object may be with this team: it is a queue for them
  team_id    INTEGER NOT NULL REFERENCES _group(id),
  object_id  INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,
  PRIMARY KEY (team_id, object_id)
) STRICT, WITHOUT ROWID;
```

- There are rows only for `record` objects, and none for `admin`: an Admin may do everything,
  so no setting can lock the last Admin out. A role with no row for an object has no access
  to it. The migration writes rows that need no setup (Manager, Sales and Support read and
  change what their work touches; Viewer reads), and making a custom object writes the
  same for it.
- **Roles add up.** A person may do what any of their roles may. A field counts only those
  of their roles that may read its object: it is hidden from them only if every such role
  hides it, and read-only unless one of those roles may change the object's records and has
  the field neither hidden nor read-only. A Support role that cannot read opportunities does
  not show a Sales person the amount hidden from Sales. A field of every object (the owner,
  the dates) counts every role, and so does a formula's way through a lookup to an object
  none of their roles reads.
- `role` is a name from `llocal.json`, not a foreign key: the roles are fixed by the CRM's
  version, and a row for a role a later version drops is ignored.
- [Who may read what](#who-may-read-what) puts these together with the owner and the teams.

### setup_audit

Who changed what in Setup, and when: an object, a field, a picklist, access, a pipeline, a
flow, a connection, the company. Kept for good; it is small, and read newest first by its
id. It also holds the one note that outlives an erased person: that someone was erased, by
whom and when, and nothing of who.

```sql
CREATE TABLE setup_audit (
  id          INTEGER PRIMARY KEY,
  changed_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (changed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', changed_at)),
  user_id     INTEGER REFERENCES _user(id),
  through     TEXT,                        -- the AI connection it came through, if one
  area        TEXT NOT NULL,               -- 'object', 'field', 'picklist', 'access', 'pipeline', 'flow', 'connection', 'company', ..
  operation   TEXT NOT NULL CHECK (operation IN ('made', 'changed', 'removed', 'restored', 'erased')),
  target      TEXT NOT NULL,               -- what, by name: 'account.renewal_date__c'
  detail      TEXT NOT NULL DEFAULT '{}'   -- JSON: what it was and what it is now
) STRICT;
```

## Sales

In the record tables below, the word that starts a column's comment is its `_field.type`.
Each column has a `_field` row of the same name, made by the migration that makes the
column; a column marked `internal` is the engine's own and has none. Names follow
Salesforce's where it has the field (`close_date` is CloseDate, `next_step` is NextStep); a
lookup is the thing's name with `_id`; a name in brackets is the field's `alias`.

Some standard fields are formulas, with no column:

| Object | Field | Formula |
|---|---|---|
| lead, contact | `name` | `IF(ISBLANK(last_name), BLANKVALUE(first_name, email), IF(ISBLANK(first_name), last_name, first_name & " " & last_name))` |
| lead, contact | `is_converted`, `converted_date` | `NOT(ISBLANK(converted_at))`, `DATEVALUE(converted_at)` |
| opportunity | `is_closed`, `is_won` | `Stage.Category <> "open"`, `Stage.Category = "won"` |
| opportunity | `expected_revenue` | `Amount * Probability` |
| quote | `discount`, `grand_total` | `subtotal - total`, `total + tax + shipping` |
| case | `is_closed` | `OR(Stage.Category = "solved", Stage.Category = "closed")` |
| every record | `last_activity_date` | `DATEVALUE(last_activity_at)` |

### account, account_domain

A company the customer deals with. `account_domain` is what matches mail to an account when
the sender is not yet a known person: a domain belongs to one account.

```sql
CREATE TABLE account (
  id                    INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  name                  TEXT NOT NULL,        -- text; the name field
  parent_id             INTEGER REFERENCES account(id) ON DELETE SET NULL,   -- lookup: account
  type                  TEXT,                 -- picklist: Prospect, Customer, Partner, Reseller, Vendor, Other
  industry              TEXT,                 -- picklist
  rating                TEXT,                 -- picklist: Hot, Warm, Cold
  source                TEXT,                 -- picklist; shares the lead source list ('AccountSource')
  phone                 TEXT,                 -- phone
  website               TEXT,                 -- url
  employees             INTEGER,              -- number ('NumberOfEmployees')
  annual_revenue        INTEGER,              -- currency
  billing_street        TEXT,                 -- text
  billing_city          TEXT,                 -- text
  billing_state         TEXT,                 -- text
  billing_postal_code   TEXT,                 -- text
  billing_country       TEXT,                 -- text
  shipping_street       TEXT,                 -- text
  shipping_city         TEXT,                 -- text
  shipping_state        TEXT,                 -- text
  shipping_postal_code  TEXT,                 -- text
  shipping_country      TEXT,                 -- text
  description           TEXT                  -- long_text
, is_tax_exempt INTEGER NOT NULL DEFAULT 0 CHECK (is_tax_exempt IN (0, 1)), can_capture INTEGER NOT NULL DEFAULT 1 CHECK (can_capture IN (0, 1))) STRICT;
-- is_tax_exempt: checkbox, its quotes carry no tax. can_capture: checkbox, Capture Activity: mail, events and
-- meetings with its people are captured; a Vendor is made with it off, unless whoever makes it says otherwise.
CREATE INDEX account_parent ON account (parent_id) WHERE parent_id IS NOT NULL;
CREATE TRIGGER account_gone AFTER DELETE ON account BEGIN DELETE FROM record WHERE id = OLD.id; END;

CREATE TABLE account_domain (
  domain      TEXT PRIMARY KEY CHECK (domain = lower(domain)),   -- 'acme.com'
  account_id  INTEGER NOT NULL REFERENCES account(id) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
CREATE INDEX account_domain_account ON account_domain (account_id);
```

There is no index on `account.name`: `record_name` is it. Deleting an account takes its
contacts and opportunities to the bin with it and restoring brings them back (their
`account_id` says `cascade`); an account with cases cannot be deleted (`restrict`).

### person, account_person

One table for every human the company deals with, shown under two tabs. A lead is a person
whose `record.object_id` is `lead`; a contact is one whose `object_id` is `contact`.

```sql
CREATE TABLE person (
  id                        INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  first_name                TEXT,             -- text
  last_name                 TEXT,             -- text
  title                     TEXT,             -- text
  email                     TEXT CHECK (email = lower(email)),   -- email
  phone                     TEXT,             -- phone
  mobile                    TEXT,             -- phone ('MobilePhone')
  street                    TEXT,             -- text (a contact's: 'MailingStreet', and so on down to the country)
  city                      TEXT,             -- text
  state                     TEXT,             -- text
  postal_code               TEXT,             -- text
  country                   TEXT,             -- text
  source                    TEXT,             -- picklist: Web, Phone Inquiry, Partner Referral, Purchased List, Other ('LeadSource')
  description               TEXT,             -- long_text
  has_opted_out_of_email    INTEGER NOT NULL DEFAULT 0 CHECK (has_opted_out_of_email IN (0, 1)),   -- checkbox; set by an unsubscribe link; tracked
  is_do_not_call            INTEGER NOT NULL DEFAULT 0 CHECK (is_do_not_call IN (0, 1)),           -- checkbox ('DoNotCall')
  email_bounced_at          TEXT CHECK (email_bounced_at IS strftime('%Y-%m-%dT%H:%M:%SZ', email_bounced_at)),   -- datetime; read only ('EmailBouncedDate')
  score                     INTEGER NOT NULL DEFAULT 0,   -- number; read only, kept by the scoring job
  converted_at              TEXT CHECK (converted_at IS strftime('%Y-%m-%dT%H:%M:%SZ', converted_at)),   -- datetime; read only. Set once, by Convert
  converted_opportunity_id  INTEGER REFERENCES opportunity(id) ON DELETE SET NULL,   -- lookup: opportunity; read only
  -- for leads
  company                   TEXT,             -- text: where they work, before there is an account
  status                    TEXT,             -- picklist: New, Working, Nurturing, Unqualified, Qualified (meaning: converted)
  rating                    TEXT,             -- picklist: Hot, Warm, Cold
  industry                  TEXT,             -- picklist; shares the account's list
  website                   TEXT,             -- url
  employees                 INTEGER,          -- number ('NumberOfEmployees')
  annual_revenue            INTEGER,          -- currency
  contact_id                INTEGER REFERENCES person(id) ON DELETE SET NULL,        -- lookup: contact; read only. The contact this lead became, or is
  -- for contacts
  account_id                INTEGER REFERENCES account(id) ON DELETE SET NULL,       -- lookup: account
  reports_to_id             INTEGER REFERENCES person(id) ON DELETE SET NULL,        -- lookup: contact
  department                TEXT,             -- text
  birth_date                TEXT CHECK (birth_date IS date(birth_date))              -- date ('Birthdate')
, unqualified_reason        TEXT) STRICT;                                            -- picklist, for leads: Junk, No budget, Wrong person, Went elsewhere
CREATE INDEX person_account    ON person (account_id) WHERE account_id IS NOT NULL;
CREATE INDEX person_email      ON person (email) WHERE email IS NOT NULL;
CREATE INDEX person_contact    ON person (contact_id) WHERE contact_id IS NOT NULL;
CREATE INDEX person_reports_to ON person (reports_to_id) WHERE reports_to_id IS NOT NULL;
CREATE INDEX person_converted  ON person (converted_opportunity_id) WHERE converted_opportunity_id IS NOT NULL;
CREATE TRIGGER person_gone AFTER DELETE ON person BEGIN DELETE FROM record WHERE id = OLD.id; END;

CREATE TABLE account_person (            -- a person's tie to a second account, in a role (Salesforce's AccountContactRelation)
  id          INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  account_id  INTEGER NOT NULL REFERENCES account(id) ON DELETE CASCADE,   -- lookup: account; the parent
  person_id   INTEGER NOT NULL REFERENCES person(id) ON DELETE CASCADE,    -- lookup: contact
  roles       TEXT,                      -- multi_picklist: Decision Maker, Influencer, Economic Buyer, ..
  is_active   INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),      -- checkbox
  start_date  TEXT CHECK (start_date IS date(start_date)),                 -- date
  end_date    TEXT CHECK (end_date IS date(end_date)),                     -- date
  UNIQUE (account_id, person_id)
) STRICT;
CREATE INDEX account_person_person ON account_person (person_id);
CREATE TRIGGER account_person_gone AFTER DELETE ON account_person BEGIN DELETE FROM record WHERE id = OLD.id; END;
```

- **Nobody needs a last name.** Other systems hold people who are only an address. The name
  is the formula above: what there is of first and last name, and the address when there is
  neither.
- **Convert has two ends.** Into a new contact, the lead's own row becomes the contact:
  `record.object_id` changes, `account_id` and `converted_at` are set, and nothing else
  moves, so their mail, tasks, campaign memberships and history are where they were. Into a
  contact who is already here, the lead's row stays a lead, with `converted_at` and
  `contact_id` set and its own owner, source, status and dates kept; what hung on it (its
  threads, tasks and memberships) is moved to the contact.
- **An open lead may be someone who is already a contact** (a customer asking again).
  `contact_id` says who, and import sets it where a lead's address is a contact's. It never
  folds the lead into the contact: the enquiry is a record of its own.
- **Leads in lists and in reports.** The Leads tab lists people whose `object_id` is `lead`
  and whose `converted_at` is blank. A report on leads counts everyone who is or was one:
  `object_id` is `lead`, or `converted_at` is set. So "leads by source, with conversion"
  has its whole denominator.
- `person.account_id` is the account a contact belongs to. `account_person` holds only the
  other accounts, so there is one place that says where someone works.
- **Unqualified** is the lead status that ends a lead that is no good. A validation rule the
  sales migration writes asks for `unqualified_reason` with it.
- The fields under "for leads" and "for contacts" have `only_for_id` set; the rest show on
  both tabs. A lead's fields carry `converts_to_id` where Convert copies them on: `company`
  to the account's name, `industry`, `website`, `employees` and `annual_revenue` to the
  account's, `source` to the opportunity's.
- `email` is also an [endpoint](#endpoint) pointing at the person, which is what mail is
  matched on. The column is what people read, filter and import; the engine keeps the two in
  step. `person_email` is for the duplicate check ("this looks like Dana Reyes at Acme"),
  which is also made on name within an account, through `person_account`. Two people may
  share an address; the endpoint then points at the contact among them, or the first.

### pipeline and stage

A pipeline is a set of stages for opportunities or for cases. An opportunity or a case
points at its stage, and the stage says which pipeline it is in. What another system keeps
as record types, sales processes or ticket pipelines is imported as pipelines; a record
type on an object that has no stages is imported as a picklist field.

```sql
CREATE TABLE pipeline (
  id          INTEGER PRIMARY KEY,
  object_id   INTEGER NOT NULL REFERENCES _object(id),    -- opportunity or case
  name        TEXT NOT NULL,
  position    INTEGER NOT NULL DEFAULT 0,
  is_default  INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0, 1)),
  is_active   INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  UNIQUE (object_id, name)
) STRICT;
CREATE UNIQUE INDEX pipeline_default ON pipeline (object_id) WHERE is_default = 1;

CREATE TABLE stage (
  id                 INTEGER PRIMARY KEY,
  pipeline_id        INTEGER NOT NULL REFERENCES pipeline(id) ON DELETE CASCADE,
  name               TEXT NOT NULL,                -- 'Negotiation', 'Pending'
  position           INTEGER NOT NULL DEFAULT 0,
  category           TEXT NOT NULL,   -- open, won, lost, new, pending, on_hold, solved, closed
  probability        INTEGER CHECK (probability BETWEEN 0 AND 100),
  forecast_category  TEXT,   -- omitted, pipeline, best_case, commit, closed
  guidance           TEXT NOT NULL DEFAULT '',     -- the line Path shows
  color              TEXT NOT NULL DEFAULT '',
  is_active          INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  stall_days         INTEGER CHECK (stall_days BETWEEN 1 AND 365),   -- days a record may sit here unchanged before it is stalled; NULL: 14
  label              TEXT,   -- what it is called, where another stage has its name: name tells it from every other
  said               TEXT GENERATED ALWAYS AS (coalesce(label, name)) VIRTUAL,   -- what people read
  UNIQUE (pipeline_id, name)
) STRICT;

CREATE TABLE stage_field (               -- what a record must have filled in to be moved to this stage
  stage_id  INTEGER NOT NULL REFERENCES stage(id) ON DELETE CASCADE,
  field_id  INTEGER NOT NULL REFERENCES _field(id) ON DELETE CASCADE,
  is_blocking INTEGER NOT NULL DEFAULT 1 CHECK (is_blocking IN (0, 1)),   -- the move waits for it; 0: it only reminds
  PRIMARY KEY (stage_id, field_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE pipeline_field (            -- the fields a record on this pipeline shows, in order; none: every field
  pipeline_id  INTEGER NOT NULL REFERENCES pipeline(id) ON DELETE CASCADE,
  field_id     INTEGER NOT NULL REFERENCES _field(id) ON DELETE CASCADE,
  position     INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (pipeline_id, field_id)
) STRICT, WITHOUT ROWID;
```

`category` is what the engine knows about a stage whatever it is called. For an
opportunity: `open`, `won` or `lost`. For a case: `new`, `open`, `pending`, `on_hold`,
`solved` or `closed`; SLA clocks stop in `pending` and `on_hold`, a customer's reply reopens
`solved`, and `closed` is final. "Is closed" and "is won" are the formula fields above, over
it; a case is closed from `solved` on, which is what another system's "closed" means. A
stage that records use cannot be deleted, only switched off. The opportunity pipeline the
migration makes runs from Prospecting to Closed Won and Closed Lost; the case pipeline has
one stage for each of the six categories.

- **What a stage asks for.** A `stage_field` row with `is_blocking` set is a field a record
  must have filled in (a checkbox ticked) to be moved to that stage, and to any later stage
  of its pipeline that is not lost: a field asked for at Proposal is asked for from Proposal
  on. A lost stage asks only its own. A row without `is_blocking` only reminds: Path shows it
  and nothing waits for it. The migration makes Closed Lost ask for the reason, and remind of
  whom it was lost to. A validation rule refuses a move as it refuses any save.
- **A pipeline's fields.** `pipeline_field` lists the fields a record on that pipeline shows
  on its page, in order; a pipeline with none shows every field. That is how a second
  pipeline has fields of its own without record types.
- **From the stage.** A record's `probability` and `forecast_category` are its stage's when
  it is made and whenever its stage changes, unless the same save sets them by hand; `closed_at`
  is set when it enters a won or lost stage and emptied when it leaves one. The CRM's own step
  on every save of an opportunity keeps these, so they hold however the stage was changed.

### opportunity, opportunity_contact_role

```sql
CREATE TABLE opportunity (
  id                 INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  name               TEXT NOT NULL,           -- text; the name field
  account_id         INTEGER REFERENCES account(id) ON DELETE SET NULL,      -- lookup: account
  stage_id           INTEGER NOT NULL REFERENCES stage(id),                  -- stage ('StageName'); tracked always
  amount             INTEGER,                 -- rollup: the sum of its line items' totals while it has any; typed while it has none
  has_manual_amount  INTEGER NOT NULL DEFAULT 0 CHECK (has_manual_amount IN (0, 1)),   -- checkbox; read only: it has no products, so its amount is typed (the engine's, 1 on a new one)
  close_date         TEXT CHECK (close_date IS date(close_date)),            -- date; required
  probability        INTEGER CHECK (probability BETWEEN 0 AND 100),          -- percent; from the stage when it changes, then editable
  forecast_category  TEXT CHECK (forecast_category IN ('omitted', 'pipeline', 'best_case', 'commit', 'closed')),   -- picklist; from the stage likewise ('ForecastCategoryName')
  next_step          TEXT,                    -- text
  type               TEXT,                    -- picklist: New Business, Existing Business
  source             TEXT,                    -- picklist; shares the lead source list ('LeadSource')
  campaign_id        INTEGER REFERENCES campaign(id) ON DELETE SET NULL,     -- lookup: campaign; its primary campaign
  price_book_id      INTEGER REFERENCES price_book(id) ON DELETE SET NULL,   -- lookup: price_book ('Pricebook2Id')
  closed_reason      TEXT,                    -- picklist: why it was won or lost
  closed_at          TEXT CHECK (closed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', closed_at)),   -- datetime; read only. Set when it enters a won or lost stage
  description        TEXT                     -- long_text
, lost_to            TEXT) STRICT;            -- text: whom it was lost to, when it was
CREATE INDEX opportunity_account    ON opportunity (account_id) WHERE account_id IS NOT NULL;
CREATE INDEX opportunity_stage      ON opportunity (stage_id);
CREATE INDEX opportunity_close_date ON opportunity (close_date);
CREATE INDEX opportunity_campaign   ON opportunity (campaign_id) WHERE campaign_id IS NOT NULL;
CREATE INDEX opportunity_price_book ON opportunity (price_book_id) WHERE price_book_id IS NOT NULL;
CREATE TRIGGER opportunity_gone AFTER DELETE ON opportunity BEGIN DELETE FROM record WHERE id = OLD.id; END;

CREATE TABLE opportunity_contact_role (
  id              INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  opportunity_id  INTEGER NOT NULL REFERENCES opportunity(id) ON DELETE CASCADE,   -- lookup: opportunity; the parent
  contact_id      INTEGER NOT NULL REFERENCES person(id) ON DELETE CASCADE,        -- lookup: contact
  role            TEXT,                       -- picklist: Decision Maker, Economic Buyer, Evaluator, Influencer, Executive Sponsor, ..
  is_primary      INTEGER NOT NULL DEFAULT 0 CHECK (is_primary IN (0, 1))          -- checkbox
) STRICT;
CREATE UNIQUE INDEX opportunity_contact_role_once    ON opportunity_contact_role (opportunity_id, contact_id, coalesce(role, ''));
CREATE UNIQUE INDEX opportunity_contact_role_primary ON opportunity_contact_role (opportunity_id) WHERE is_primary = 1;
CREATE INDEX opportunity_contact_role_contact ON opportunity_contact_role (contact_id);
CREATE TRIGGER opportunity_contact_role_gone AFTER DELETE ON opportunity_contact_role BEGIN DELETE FROM record WHERE id = OLD.id; END;
```

- Days in each stage, and "time in stage" in reports, come from `field_history` rows for
  `stage_id`, which is always tracked. There is no second history table.
- `opportunity_stage` is the Board's index and the open pipeline's: "open" is `stage_id IN`
  the open stages, which the engine knows. `opportunity_close_date` is the forecast's.
- The forecast reads opportunities; the only things it stores are a [quota](#quota-score_rule)
  and a manager's call (`forecast_call`).
- `lost_to` is added by a later migration, so its line starts with a comma, as SQLite writes
  an added column into the table's statement; `person.unqualified_reason` likewise. Free text
  for now: there is no object of competitors.
- A contact may hold several roles on one opportunity, each once, and one contact at most
  is primary: both are constraints.

### product, price_book, price_book_entry

```sql
CREATE TABLE product (
  id           INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  name         TEXT NOT NULL,              -- text; the name field
  code         TEXT,                       -- text ('ProductCode')
  family       TEXT,                       -- picklist
  unit         TEXT,                       -- picklist: Each, Hour, Month, .. ('QuantityUnitOfMeasure')
  description  TEXT,                       -- long_text
  is_active    INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1))   -- checkbox
) STRICT;
CREATE TRIGGER product_gone AFTER DELETE ON product BEGIN DELETE FROM record WHERE id = OLD.id; END;

CREATE TABLE price_book (
  id           INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  name         TEXT NOT NULL,              -- text; the name field
  description  TEXT,                       -- long_text
  is_active    INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),     -- checkbox
  is_standard  INTEGER NOT NULL DEFAULT 0 CHECK (is_standard IN (0, 1))    -- checkbox; read only. The one every product's list price is in
) STRICT;
CREATE UNIQUE INDEX price_book_standard ON price_book (is_standard) WHERE is_standard = 1;
CREATE TRIGGER price_book_gone AFTER DELETE ON price_book BEGIN DELETE FROM record WHERE id = OLD.id; END;

CREATE TABLE price_book_entry (
  id             INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  price_book_id  INTEGER NOT NULL REFERENCES price_book(id) ON DELETE CASCADE,   -- lookup: price_book; the parent
  product_id     INTEGER NOT NULL REFERENCES product(id) ON DELETE CASCADE,      -- lookup: product
  unit_price     INTEGER NOT NULL,         -- currency: the list price in this book
  is_active      INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),         -- checkbox
  UNIQUE (price_book_id, product_id)
) STRICT;
CREATE INDEX price_book_entry_product ON price_book_entry (product_id);
CREATE TRIGGER price_book_entry_gone AFTER DELETE ON price_book_entry BEGIN DELETE FROM record WHERE id = OLD.id; END;
```

The migration makes the standard price book. A book lists the products it prices; nothing
requires a product to be in the standard book first.

### line_item, quote

A line item is a product on an opportunity. A quote is made from an opportunity's lines: it
gets its own copies (`quote_id` set), so what was sent does not change when the opportunity
does. Like `person`, the table is two objects, told apart by `record.object_id`:
`opportunity_line_item` (the opportunity's own lines, `quote_id` blank) and
`quote_line_item` (a quote's).

```sql
CREATE TABLE line_item (
  id                INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  opportunity_id    INTEGER NOT NULL REFERENCES opportunity(id) ON DELETE CASCADE,   -- lookup: opportunity; an opportunity line's parent
  quote_id          INTEGER REFERENCES quote(id) ON DELETE CASCADE,                  -- lookup: quote; a quote line's parent
  product_id        INTEGER REFERENCES product(id) ON DELETE SET NULL,               -- lookup: product
  name              TEXT NOT NULL,          -- text; the name field. The product's name when it was added
  description       TEXT,                   -- text
  quantity          REAL NOT NULL DEFAULT 1 CHECK (quantity > 0),                    -- number
  list_price        INTEGER,                -- currency; read only: the book's price when it was added
  unit_price        INTEGER NOT NULL DEFAULT 0,                                      -- currency: the sales price
  discount_percent  REAL NOT NULL DEFAULT 0 CHECK (discount_percent BETWEEN 0 AND 100),   -- percent ('Discount')
  subtotal          INTEGER NOT NULL DEFAULT 0,   -- currency; read only: quantity x unit_price, rounded
  total             INTEGER NOT NULL DEFAULT 0,   -- currency; read only: subtotal less the discount, rounded ('TotalPrice')
  service_date      TEXT CHECK (service_date IS date(service_date)),                 -- date
  position          INTEGER NOT NULL DEFAULT 0    -- number: its place in the list ('SortOrder')
, is_tax_exempt INTEGER NOT NULL DEFAULT 0 CHECK (is_tax_exempt IN (0, 1))) STRICT;   -- checkbox: no tax on this line
CREATE INDEX line_item_opportunity ON line_item (opportunity_id, quote_id);
CREATE INDEX line_item_quote       ON line_item (quote_id) WHERE quote_id IS NOT NULL;
CREATE INDEX line_item_product     ON line_item (product_id) WHERE product_id IS NOT NULL;
CREATE TRIGGER line_item_gone AFTER DELETE ON line_item BEGIN DELETE FROM record WHERE id = OLD.id; END;

CREATE TABLE quote (
  id                    INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  number                TEXT NOT NULL,      -- auto_number 'Q-{0}' ('QuoteNumber'): Q-7, as people write it
  name                  TEXT NOT NULL,      -- text; the name field
  opportunity_id        INTEGER NOT NULL REFERENCES opportunity(id) ON DELETE CASCADE,   -- lookup: opportunity; the parent
  contact_id            INTEGER REFERENCES person(id) ON DELETE SET NULL,                -- lookup: contact
  status                TEXT NOT NULL DEFAULT 'Draft',   -- picklist: Draft, Sent, Viewed, Accepted, Declined, Expired (and, kept inactive, the review steps a move may bring)
  expiration_date       TEXT CHECK (expiration_date IS date(expiration_date)),           -- date
  subtotal              INTEGER NOT NULL DEFAULT 0,      -- rollup: sum of its lines' subtotal
  total                 INTEGER NOT NULL DEFAULT 0,      -- rollup: sum of its lines' total ('TotalPrice')
  tax                   INTEGER NOT NULL DEFAULT 0,      -- currency; read only: worked out (quote_tax)
  shipping              INTEGER NOT NULL DEFAULT 0,      -- currency ('ShippingHandling')
  terms                 TEXT,               -- long_text
  description           TEXT,               -- long_text
  email                 TEXT,               -- email
  phone                 TEXT,               -- phone
  billing_name          TEXT,               -- text
  billing_street        TEXT,               -- text
  billing_city          TEXT,               -- text
  billing_state         TEXT,               -- text
  billing_postal_code   TEXT,               -- text
  billing_country       TEXT,               -- text
  shipping_name         TEXT,               -- text
  shipping_street       TEXT,               -- text
  shipping_city         TEXT,               -- text
  shipping_state        TEXT,               -- text
  shipping_postal_code  TEXT,               -- text
  shipping_country      TEXT                -- text
, tax_rate REAL NOT NULL DEFAULT 0 CHECK (tax_rate BETWEEN 0 AND 100)) STRICT;   -- percent; read only: the rate it was taxed at
CREATE UNIQUE INDEX quote_number ON quote (number);
CREATE INDEX quote_opportunity ON quote (opportunity_id);
CREATE INDEX quote_contact     ON quote (contact_id) WHERE contact_id IS NOT NULL;
CREATE TRIGGER quote_gone AFTER DELETE ON quote BEGIN DELETE FROM record WHERE id = OLD.id; END;

-- A quote's tax is worked out, never typed, to the currency's smallest unit, half up: the
-- company's rate on its lines that are taxed, none when its customer is exempt; tax_rate keeps
-- the rate. It follows its lines' total, a line or its customer turning exempt or back, and,
-- while it is a draft, the rate: what was sent stays as it was sent.
CREATE VIEW quote_tax AS
SELECT q.id, iif(coalesce(a.is_tax_exempt, 0), 0, c.tax_rate / 100.0) AS rate,
  iif(coalesce(a.is_tax_exempt, 0), 0, CAST(round(c.tax_rate * coalesce((
    SELECT sum(l.total) FROM line_item l JOIN record r ON r.id = l.id WHERE l.quote_id = q.id AND r.deleted_at IS NULL AND l.is_tax_exempt = 0), 0)
    / 10000.0) AS INTEGER)) AS tax
FROM quote q JOIN opportunity o ON o.id = q.opportunity_id LEFT JOIN account a ON a.id = o.account_id, company c;
CREATE TRIGGER quote_taxed AFTER UPDATE OF total ON quote BEGIN
  UPDATE quote SET (tax, tax_rate) = (SELECT tax, rate FROM quote_tax WHERE id = NEW.id) WHERE id = NEW.id;
END;
CREATE TRIGGER quote_line_taxed AFTER UPDATE OF is_tax_exempt ON line_item WHEN NEW.quote_id IS NOT NULL BEGIN
  UPDATE quote SET (tax, tax_rate) = (SELECT tax, rate FROM quote_tax WHERE id = NEW.quote_id) WHERE id = NEW.quote_id;
END;
CREATE TRIGGER quote_customer_taxed AFTER UPDATE OF is_tax_exempt ON account BEGIN
  UPDATE quote SET (tax, tax_rate) = (SELECT t.tax, t.rate FROM quote_tax t WHERE t.id = quote.id)
  WHERE status NOT IN ('Accepted', 'Declined') AND opportunity_id IN (SELECT id FROM opportunity WHERE account_id = NEW.id);
END;
CREATE TRIGGER quote_rate_taxed AFTER UPDATE OF tax_rate ON company BEGIN
  UPDATE quote SET (tax, tax_rate) = (SELECT t.tax, t.rate FROM quote_tax t WHERE t.id = quote.id) WHERE status = 'Draft';
END;
```

- `subtotal` and `total` are stored on the line, worked out by the engine on every write, so
  that the sums above them are plain rollups: `opportunity.amount` is the sum of `total` over
  its `opportunity_line_item` records while it has any, and an amount typed over them is
  refused; with none, it is typed, and when its last line goes it keeps the amount it had.
  `has_manual_amount` says which, so a screen offers to type it only where it may be;
  `quote.subtotal` and `quote.total` are the sums over its `quote_line_item` records.
- A line may have no product: a line typed by hand has a name and a price.

A quote's life: a Draft until its owner shares it (its customer's link copied, or sent by
mail), then Sent; Viewed the first time its link is opened by someone not signed in to the
CRM; Accepted or Declined by its customer on that page; Expired when its day passes unanswered
(the `quote_expiry` job, daily). Each share of a quote whose content changed since the last is
a new version: what the customer was shown, kept whole, so a link never shows a moving target.

```sql
CREATE TABLE quote_version (
  id               INTEGER PRIMARY KEY,
  quote_id         INTEGER NOT NULL REFERENCES quote(id) ON DELETE CASCADE,
  n                INTEGER NOT NULL CHECK (n > 0),                     -- 1, 2, ..: its place among the quote's versions
  sheet            TEXT NOT NULL CHECK (json_valid(sheet)),            -- the page as shared: lines, totals, terms, whom it is for, read as the quote's owner
  fingerprint      TEXT NOT NULL,                                      -- SHA-256 of what the customer agrees to; the quote now is compared with it
  language         TEXT NOT NULL DEFAULT 'en',                         -- the language its words are in
  expiration_date  TEXT CHECK (expiration_date IS date(expiration_date)),
  amount           INTEGER,                                            -- its lines' total as shared; NULL: hidden from its owner
  sent_at          TEXT NOT NULL CHECK (sent_at IS strftime('%Y-%m-%dT%H:%M:%SZ', sent_at)),
  sent_by          INTEGER REFERENCES _user(id),
  viewed_at        TEXT CHECK (viewed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', viewed_at)),   -- first opened by someone not signed in
  views            INTEGER NOT NULL DEFAULT 0,
  questions        INTEGER NOT NULL DEFAULT 0,                         -- asked from its page; at most 20
  answer           TEXT CHECK (answer IN ('accepted', 'declined')),
  answered_at      TEXT CHECK (answered_at IS strftime('%Y-%m-%dT%H:%M:%SZ', answered_at)),
  answered_by      TEXT,                                               -- the name the customer typed to accept
  answered_from    TEXT,                                               -- the address the answer came from
  reason           TEXT,                                               -- why it was declined, if they said
  withdrawn_at     TEXT CHECK (withdrawn_at IS strftime('%Y-%m-%dT%H:%M:%SZ', withdrawn_at)),
  UNIQUE (quote_id, n),
  CHECK ((answer IS NULL) = (answered_at IS NULL))
) STRICT;
CREATE UNIQUE INDEX quote_version_answer ON quote_version (quote_id) WHERE answer = 'accepted';
```

- A customer's link names one version, signed. It may be accepted only while it is the
  newest, unexpired, not withdrawn, and the quote still says what it said; otherwise its page
  says which, and shows it marked so.
- A version is answered once, and a quote accepted once: `quote_version_answer`. An acceptance keeps what was accepted (the
  version), who (the name typed), when and from which address. It is an acceptance on the
  record, not an electronic signature.
- A question asked from the page is an item on the quote's timeline, from the customer, and
  its owner is told; so are an acceptance and a decline (`notification.kind` `quote`, `body`
  `accepted`, `declined` or `asked`).
- Two objects on one table is what lets an import bring a custom field of one name and two
  types, one from each kind of line: two `_field` rows, `only_for_id` apart, over two
  columns.

### campaign, campaign_member_status, campaign_member

```sql
CREATE TABLE campaign (
  id                INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  name              TEXT NOT NULL,          -- text; the name field
  parent_id         INTEGER REFERENCES campaign(id) ON DELETE SET NULL,   -- lookup: campaign
  type              TEXT,                   -- picklist: Email, Webinar, Conference, Advertisement, Referral Program, Other
  status            TEXT,                   -- picklist: Planned, In Progress, Completed, Aborted
  is_active         INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),   -- checkbox
  start_date        TEXT CHECK (start_date IS date(start_date)),              -- date
  end_date          TEXT CHECK (end_date IS date(end_date)),                  -- date
  budgeted_cost     INTEGER,                -- currency
  actual_cost       INTEGER,                -- currency
  expected_revenue  INTEGER,                -- currency
  description       TEXT                    -- long_text
) STRICT;
CREATE INDEX campaign_parent ON campaign (parent_id) WHERE parent_id IS NOT NULL;
CREATE TRIGGER campaign_gone AFTER DELETE ON campaign BEGIN DELETE FROM record WHERE id = OLD.id; END;

CREATE TABLE campaign_member_status (    -- the statuses a member of this campaign can have
  campaign_id   INTEGER NOT NULL REFERENCES campaign(id) ON DELETE CASCADE,
  value         TEXT NOT NULL,           -- 'Sent', 'Registered', 'Attended'
  position      INTEGER NOT NULL DEFAULT 0,
  is_responded  INTEGER NOT NULL DEFAULT 0 CHECK (is_responded IN (0, 1)),   -- it counts as a response
  is_default    INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0, 1)),
  PRIMARY KEY (campaign_id, value)
) STRICT, WITHOUT ROWID;
CREATE UNIQUE INDEX campaign_member_status_default ON campaign_member_status (campaign_id) WHERE is_default = 1;

CREATE TABLE campaign_member (
  id            INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  campaign_id   INTEGER NOT NULL REFERENCES campaign(id) ON DELETE CASCADE,   -- lookup: campaign; the parent
  person_id     INTEGER NOT NULL REFERENCES person(id) ON DELETE CASCADE,     -- lookup: a lead or a contact
  status        TEXT NOT NULL,              -- picklist: one of the campaign's own statuses
  responded_at  TEXT CHECK (responded_at IS strftime('%Y-%m-%dT%H:%M:%SZ', responded_at)),   -- datetime; read only: when its status first counted as a response
  UNIQUE (campaign_id, person_id),
  FOREIGN KEY (campaign_id, status) REFERENCES campaign_member_status (campaign_id, value) ON UPDATE CASCADE
) STRICT;
CREATE INDEX campaign_member_person ON campaign_member (person_id);
CREATE INDEX campaign_member_by_status ON campaign_member (campaign_id, status);
CREATE TRIGGER campaign_member_gone AFTER DELETE ON campaign_member BEGIN DELETE FROM record WHERE id = OLD.id; END;
```

- Each campaign has its own statuses and says which count as a response: Sent and Responded
  for a mailing, Registered, Attended and No show for a webinar. A new campaign is given
  Sent (the default) and Responded. The key to `campaign_member_status` keeps a member's
  status one of its campaign's, and renaming a status renames it on every member.
- A member is a person, lead or contact alike, so a lead who converts is still a member and
  the campaign's count of conversions is its members with `converted_at` set.
- A campaign's members are the other kind of list: fixed, added from a list view or a form.
- What a campaign's page counts (members, responses, converted leads, opportunities, won
  amount) is read when the page is, from `campaign_member`, `person` and
  `opportunity.campaign_id`. None of it is stored.

### quota, score_rule

```sql
CREATE TABLE quota (                     -- what a person is expected to close in a month; the forecast compares
  user_id     INTEGER NOT NULL REFERENCES _user(id),
  month_date  TEXT NOT NULL CHECK (month_date IS date(month_date, 'start of month')),   -- the first day of the month
  amount      INTEGER NOT NULL,
  PRIMARY KEY (user_id, month_date)
) STRICT, WITHOUT ROWID;

CREATE TABLE forecast_call (             -- a manager's own figure for what a person will close in a month or a quarter
  user_id     INTEGER NOT NULL REFERENCES _user(id),
  start_date  TEXT NOT NULL CHECK (start_date IS date(start_date, 'start of month')),   -- the period's first day
  months      INTEGER NOT NULL CHECK (months IN (1, 3)),
  amount      INTEGER NOT NULL,
  called_by   INTEGER NOT NULL REFERENCES _user(id),
  called_at   TEXT NOT NULL CHECK (called_at IS strftime('%Y-%m-%dT%H:%M:%SZ', called_at)),
  PRIMARY KEY (user_id, start_date, months)
) STRICT, WITHOUT ROWID;

CREATE TABLE score_rule (                -- points towards person.score
  id         INTEGER PRIMARY KEY,
  name       TEXT NOT NULL,
  criteria   TEXT,                       -- a formula over the person: the points count while it is true
  activity   TEXT CHECK (activity IN ('replied', 'booked', 'submitted_form', 'joined_campaign', 'had_activity')),   -- or: each time they did this
  points     INTEGER NOT NULL,
  is_active  INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  CHECK ((criteria IS NULL) <> (activity IS NULL))
) STRICT;
```

- **A quota** is a month's. A quarter's is the sum of its three months, from the month
  `company.fiscal_year_month` says the year starts in.
- **A call** is a manager's own figure for what one person will close in a month or a
  quarter, shown over the person's commit. One per person and period; the last manager to set
  it is `called_by`. It is set for someone a Manager shares a team with, or by an Admin.
- **The score** is kept by the job `score`, in slices of 500 people by id, and again every
  hour: the sum of each active rule's points, a criteria rule's while its formula holds of the
  person, an activity rule's once for each time. `joined_campaign` counts `campaign_member`
  rows, `submitted_form` counts `form_submission` rows and `had_activity` counts the
  activities on the person (`conversation_link` rows); `replied` and `booked` count
  nothing until the tables they read are written. What earned a person's score is worked out
  when it is asked for, rule by rule, leaving out a rule that reads a field hidden from the
  one asking. A score is Hot from `company.score_hot`, Warm from `company.score_warm` and
  Cold under it: the `score_bands` migration adds the two, so their lines start with a comma.

## Tasks and events

What is next, and what is in the calendar. Both are records. What was said (a note, a
logged call, mail, a finished meeting) is not a task: it is an [item](#item), and an import
turns another system's completed call and email tasks into items.

```sql
CREATE TABLE task (
  id            INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  subject       TEXT NOT NULL,             -- text; the name field
  type          TEXT,                      -- picklist: Call, Email, Meeting, Other
  due_date      TEXT CHECK (due_date IS date(due_date)),   -- date ('ActivityDate')
  status        TEXT NOT NULL DEFAULT 'Not Started',   -- picklist: Not Started, In Progress, Waiting, Deferred, Completed (meaning: closed)
  priority      TEXT NOT NULL DEFAULT 'Normal',        -- picklist: High, Normal, Low
  who_id        INTEGER REFERENCES person(id) ON DELETE SET NULL,    -- lookup: a lead or a contact ('WhoId', shown as Name)
  what_id       INTEGER REFERENCES record(id) ON DELETE SET NULL,    -- lookup: any record ('WhatId', shown as Related To)
  account_id    INTEGER REFERENCES account(id) ON DELETE SET NULL,   -- lookup: account; read only, worked out from who and what
  description   TEXT,                      -- long_text
  reminder_at   TEXT CHECK (reminder_at IS strftime('%Y-%m-%dT%H:%M:%SZ', reminder_at)),   -- datetime ('ReminderDateTime')
  recurrence    TEXT CHECK (recurrence IN ('daily', 'weekly', 'monthly', 'yearly')),   -- picklist: the next one is made when this one is done
  completed_at  TEXT CHECK (completed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', completed_at))   -- datetime; read only. Set when its status first means closed ('CompletedDateTime')
) STRICT;
CREATE INDEX task_due      ON task (due_date) WHERE completed_at IS NULL;
CREATE INDEX task_reminder ON task (reminder_at) WHERE completed_at IS NULL AND reminder_at IS NOT NULL;
CREATE INDEX task_who      ON task (who_id) WHERE who_id IS NOT NULL;
CREATE INDEX task_what     ON task (what_id) WHERE what_id IS NOT NULL;
CREATE INDEX task_account  ON task (account_id) WHERE account_id IS NOT NULL;
CREATE TRIGGER task_gone AFTER DELETE ON task BEGIN DELETE FROM record WHERE id = OLD.id; END;

CREATE TABLE event (
  id               INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  subject          TEXT NOT NULL,          -- text; the name field
  type             TEXT,                   -- picklist: Call, Email, Meeting, Other
  start_at         TEXT NOT NULL CHECK (start_at IS strftime('%Y-%m-%dT%H:%M:%SZ', start_at)),   -- datetime ('StartDateTime')
  end_at           TEXT NOT NULL CHECK (end_at IS strftime('%Y-%m-%dT%H:%M:%SZ', end_at)),       -- datetime ('EndDateTime')
  is_all_day       INTEGER NOT NULL DEFAULT 0 CHECK (is_all_day IN (0, 1)),   -- checkbox: then both times are midnight UTC and mean days ('IsAllDayEvent')
  location         TEXT,                   -- text
  meeting_url      TEXT,                   -- url: the Meet, Teams or Zoom link
  who_id           INTEGER REFERENCES person(id) ON DELETE SET NULL,    -- lookup: a lead or a contact
  what_id          INTEGER REFERENCES record(id) ON DELETE SET NULL,    -- lookup: any record
  account_id       INTEGER REFERENCES account(id) ON DELETE SET NULL,   -- lookup: account; read only
  show_as          TEXT NOT NULL DEFAULT 'busy' CHECK (show_as IN ('busy', 'free')),   -- picklist
  is_private       INTEGER NOT NULL DEFAULT 0 CHECK (is_private IN (0, 1)),            -- checkbox: others see only that the time is taken
  description      TEXT,                   -- long_text
  booking_page_id  INTEGER REFERENCES booking_page(id) ON DELETE SET NULL,             -- internal: booked through this page
  CHECK (end_at >= start_at)
) STRICT;
CREATE INDEX event_start   ON event (start_at);
CREATE INDEX event_who     ON event (who_id) WHERE who_id IS NOT NULL;
CREATE INDEX event_what    ON event (what_id) WHERE what_id IS NOT NULL;
CREATE INDEX event_account ON event (account_id) WHERE account_id IS NOT NULL;
CREATE INDEX event_booking ON event (booking_page_id) WHERE booking_page_id IS NOT NULL;
CREATE TRIGGER event_gone AFTER DELETE ON event BEGIN DELETE FROM record WHERE id = OLD.id; END;

CREATE TABLE event_attendee (
  event_id     INTEGER NOT NULL REFERENCES event(id) ON DELETE CASCADE,
  endpoint_id  INTEGER NOT NULL REFERENCES endpoint(id) ON DELETE CASCADE,   -- a colleague, a contact, a lead, or just an address
  response     TEXT NOT NULL DEFAULT 'none' CHECK (response IN ('none', 'accepted', 'declined', 'tentative')),
  PRIMARY KEY (event_id, endpoint_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX event_attendee_endpoint ON event_attendee (endpoint_id);
```

- A task's or an event's owner (`record.owner_id`) is who it is assigned to. "My tasks
  today" is `record_owner` joined to `task_due`.
- `what_id` points at any record at all with a real foreign key: that is what the one id
  space buys. A task or an event about more than one person or record keeps the first in
  `who_id` and `what_id` and the rest in [`record_link`](#record_link).
- `completed_at` is set when the status comes to mean closed, and emptied if it is opened
  again, so the open tasks are always `task_due`'s. Completing a task with a `recurrence`
  makes the next, due one period after this one's day; completing the task whose subject is
  its record's `next_step` moves that next step on to the record's next open task, or empties
  it; a task made, or opened again, about a record whose `next_step` is empty becomes it.
- An all-day event's `start_at` and `end_at` are the midnights, in UTC, of its first and its
  last day: a one-day event has both the same.
- `account_id` is worked out by the engine from `who_id`, `what_id` and the links (the
  contact's account, the opportunity's account) each time one is written, so an account's
  page lists the tasks and events of its people and opportunities with one index.
- An event that came from or went to a calendar has an [`external_ref`](#external_ref) with
  the calendar's id for it, and one `zoom:meeting:<number>` when a Zoom link is in its place,
  its words or its conference, so its meeting joins it once held. A calendar's event is stored
  only when [activity capture](#activity-capture) keeps it; the rest count only as busy time,
  asked of the calendar when it is needed.
- Attendees are endpoints, so a colleague, a contact and an address nobody knows are one
  kind of row.

## Talk

Everything that was said, in one shape: mail, notes, logged calls, case replies, chat,
finished meetings. An **endpoint** is an address someone can be reached at or known by. A
**conversation** is one thread. An **item** is one thing said in it. A **participant** ties
an item to an endpoint. A **conversation_link** ties a thread to a record, with the reason.
A record's timeline is its tasks and events and the items of the conversations linked to
it. Nothing here is a record: these tables have their own ids and their own rules for who
may read them, set out under [who may read what](#who-may-read-what).

A logged call or a meeting with a lead or contact has that person's address as a
participant: their email, or else their phone, made an endpoint if it is new. So erasing them
takes the call with them, as it takes their mail.

There is one kind of note. What a colleague writes on a record, with or without an
@mention, is a note item on a conversation placed on that record: it is on the timeline,
read by whoever may read the record, and never seen by a customer.

### endpoint

```sql
CREATE TABLE endpoint (
  id          INTEGER PRIMARY KEY,
  kind        TEXT NOT NULL CHECK (kind IN ('email', 'phone', 'other')),
  address     TEXT NOT NULL,           -- an email in lower case; a phone as +13075550100; other: 'slack:U02AB3', 'zoom:kR4x..'
  domain      TEXT GENERATED ALWAYS AS (CASE WHEN kind = 'email' THEN substr(address, instr(address, '@') + 1) END) STORED,
  name        TEXT NOT NULL DEFAULT '',   -- the name last seen with it
  person_id   INTEGER REFERENCES person(id) ON DELETE SET NULL,   -- the lead or contact it belongs to, once known
  user_id     INTEGER REFERENCES _user(id),                       -- or the colleague
  is_ignored  INTEGER NOT NULL DEFAULT 0 CHECK (is_ignored IN (0, 1)),   -- nothing to or from it is stored
  is_blocked  INTEGER NOT NULL DEFAULT 0 CHECK (is_blocked IN (0, 1)),   -- mail from it to a support mailbox is held back
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  UNIQUE (kind, address),
  CHECK (person_id IS NULL OR user_id IS NULL)
) STRICT;
CREATE INDEX endpoint_person  ON endpoint (person_id) WHERE person_id IS NOT NULL;
CREATE INDEX endpoint_unknown ON endpoint (domain) WHERE person_id IS NULL AND user_id IS NULL AND domain IS NOT NULL;
```

- One human seen in three systems is one `person` with three endpoints: an email, a phone, a
  Slack id.
- **A sender nobody knows** is an endpoint with no `person_id`. Its mail is stored only if
  the thread is otherwise worth keeping (someone else on it is a person here, or it came to
  a support mailbox). When someone presses "Add as a lead" or "as a contact", or an import
  brings a person with that address, `person_id` is set and the threads it is on are linked
  to the person. No item is touched: items point at endpoints, never at people.
- `endpoint_unknown` answers "who at acme.com has written to us that we do not know?", which
  is how an unknown sender at a known account's domain is offered as a contact.
- `(kind, address)` is unique, so one address is one endpoint whatever mailbox saw it.

### conversation

```sql
CREATE TABLE conversation (
  id               INTEGER PRIMARY KEY,
  kind             TEXT NOT NULL,                -- email, case, note, call, meeting, chat, sms
  subject          TEXT NOT NULL DEFAULT '',
  private_user_id  INTEGER REFERENCES _user(id), -- only this person reads it: they marked it private, or the company keeps personal mail to its owner
  item_count       INTEGER NOT NULL DEFAULT 0,
  last_item_at     TEXT CHECK (last_item_at IS strftime('%Y-%m-%dT%H:%M:%SZ', last_item_at)),
  created_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at))
, thread_ref       TEXT, held_until TEXT CHECK (held_until IS strftime('%Y-%m-%dT%H:%M:%SZ', held_until)), audience TEXT) STRICT;
-- thread_ref: its thread at the mailbox it was read from: 'gmail:<thread id>', 'graph:<conversation id>'.
-- held_until: a stranger who wrote first is held, its person's alone and on no record, until then; then it goes for good.
-- audience: who alone reads it, of the audiences the app has: 'team:12'. NULL: whoever reads its record.
CREATE INDEX conversation_thread ON conversation (thread_ref) WHERE thread_ref IS NOT NULL;
CREATE INDEX conversation_held ON conversation (held_until) WHERE held_until IS NOT NULL;
CREATE INDEX conversation_private ON conversation (private_user_id) WHERE private_user_id IS NOT NULL;
```

A note or a logged call is a conversation of one item, and of the replies to it. A mail thread is one of many. A case
owns exactly one (`support_case.conversation_id`), which holds its mail both ways and its
internal notes. `item_count` and `last_item_at` are kept by the engine when an item is
written.

### item

```sql
CREATE TABLE item (
  id                INTEGER PRIMARY KEY AUTOINCREMENT,
  conversation_id   INTEGER NOT NULL REFERENCES conversation(id) ON DELETE CASCADE,
  kind              TEXT NOT NULL,           -- email, note, call, meeting, chat, sms, form
  direction         TEXT,                    -- in, out; NULL: neither (a note)
  is_public         INTEGER NOT NULL DEFAULT 1 CHECK (is_public IN (0, 1)),   -- on a case: the customer sees it (a reply), or not (a note)
  occurred_at       TEXT NOT NULL CHECK (occurred_at IS strftime('%Y-%m-%dT%H:%M:%SZ', occurred_at)),   -- when it was said, by the sender's clock for mail
  subject           TEXT,                    -- NULL: the conversation's
  ref               TEXT,                    -- the one key of the thing outside: 'rfc822:<message-id>', 'zoom:<meeting uuid>'
  ref_key           INTEGER,                 -- the first 64 bits of SHA-256(ref): what is indexed
  reply_to_ref      TEXT,                    -- the ref of what it answers
  url               TEXT,                    -- where the whole of it is: Open in Gmail, the recording
  mailbox_id        INTEGER REFERENCES mailbox(id),   -- the mailbox it was read from or sent through
  has_attachments   INTEGER NOT NULL DEFAULT 0 CHECK (has_attachments IN (0, 1)),   -- it has files, left at the provider
  delivery          TEXT,                    -- mail written here: waiting, sent, failed, bounced
  duration_seconds  INTEGER,                 -- a call, a meeting
  outcome           TEXT,                    -- a call: Connected, Left voicemail, No answer, ..
  created_by        INTEGER REFERENCES _user(id),   -- the person here who wrote or logged it; NULL: it arrived
  created_through   TEXT,                    -- the AI connection or the flow it came through, if one
  created_at        TEXT CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),   -- when it was written, logged or arrived here, by the CRM's clock; NULL only on rows from before arrivals kept it
  updated_at        TEXT CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at)),
  body              TEXT NOT NULL DEFAULT '',   -- text only, and only what this message added: 32 KB at most. Last but for what a migration could only add after it
  attached          TEXT NOT NULL DEFAULT '[]',   -- JSON: [{"name": "Contract redlines.pdf", "size": 24585}], the files it arrived with, left at the provider
  doc               TEXT,                    -- a note's words as a document, where they are more than body's plain ones
  source_owner_id   INTEGER REFERENCES source_owner(id),   -- who wrote what a move brought, while they are not here
  first_key         INTEGER,                 -- the key of the id it was written with, where it left under another: an answer may name either
  answers_id        INTEGER,                 -- a note: the one it replies to, in the same conversation, which may be in the bin
  CHECK ((ref IS NULL) = (ref_key IS NULL))
) STRICT;
CREATE INDEX item_conversation ON item (conversation_id, occurred_at);
CREATE INDEX item_waits ON item (source_owner_id) WHERE source_owner_id IS NOT NULL;
CREATE UNIQUE INDEX item_ref ON item (ref_key) WHERE ref_key IS NOT NULL;
CREATE INDEX item_first ON item (first_key) WHERE first_key IS NOT NULL;
CREATE TRIGGER item_values BEFORE INSERT ON item
  WHEN NEW.direction NOT IN ('in', 'out') OR NEW.delivery NOT IN ('waiting', 'sent', 'failed', 'bounced')
  BEGIN SELECT RAISE(ABORT, 'item: a direction or delivery that is not allowed'); END;
CREATE TRIGGER item_values_changed BEFORE UPDATE OF direction, delivery ON item
  WHEN NEW.direction NOT IN ('in', 'out') OR NEW.delivery NOT IN ('waiting', 'sent', 'failed', 'bounced')
  BEGIN SELECT RAISE(ABORT, 'item: a direction or delivery that is not allowed'); END;

CREATE TABLE item_mention (              -- a colleague named in a note with @
  item_id  INTEGER NOT NULL REFERENCES item(id) ON DELETE CASCADE,
  user_id  INTEGER NOT NULL REFERENCES _user(id),
  PRIMARY KEY (item_id, user_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE item_reaction (             -- an emoji a colleague put on a note
  item_id     INTEGER NOT NULL REFERENCES item(id) ON DELETE CASCADE,
  emoji       TEXT NOT NULL,
  user_id     INTEGER NOT NULL REFERENCES _user(id),
  created_at  TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  PRIMARY KEY (item_id, emoji, user_id)
) STRICT, WITHOUT ROWID;
```

- **A note's words** are in `body`, plain, for whatever searches or counts them; `doc` is there only
  when they are more than that: a heading, a list, a mention, a picture. Naming a team in a note writes
  an `item_mention` for each of its members who may read it.
- **One deterministic key.** `ref` is made from what the thing is, never from where it was
  seen: a message's own Message-ID, not a mailbox's number for it. The same mail read from
  two colleagues' mailboxes, or loaded by an import and then seen by a sync, is one item,
  because the second insert meets the unique index.
- **The index is on a number.** A Message-ID is some 75 bytes, and an index of them was 81
  bytes a mail. `ref_key` is the first 64 bits of its SHA-256, 19 bytes a mail: 95 MB at
  5 million items, not 400. The chance that any two of 5 million refs share a key is about
  one in a million; a lookup compares `ref` itself, and one that finds a stranger there
  takes the next 64 bits.
- **Threading.** A reply joins the conversation of the item whose `ref` is its
  `reply_to_ref` or any id in its References header, found by the same hash. A letter may leave
  under an id its mailbox gives it, and pass a relay that gives it a third: so a first one names
  itself in References, `first_key` keeps that id, and an answer that names neither is found by
  the mailbox's own thread (`conversation.thread_ref`). If two threads
  turn out to be one, the engine moves the items and links of one into the other and deletes
  the emptied one; it never moves a case's conversation into another.
- **What is kept of mail** is its text: the part this message added, without the quoted
  thread, 32 KB at most. The formatted mail and its attachments stay at the provider, behind
  `url`, unless someone saves an attachment to a record (then it is a [file](#file)). What a
  customer attaches to a case is saved, since an agent may not have the mailbox. `subject`
  is stored only where it differs from the conversation's.
- **Who it is from and to** is in `participant`, not here, so an address is stored once.
- A note can be edited (`updated_at`); mail cannot.
- **Two times**: `occurred_at` is when it was said, by the sender's clock for mail, which a
  sender can set to anything; `created_at` is when the CRM wrote or received it, by its own
  clock. Limits on how much a sender sends in an hour count `created_at`. Mail that arrived
  before this was kept has none, and is counted by `occurred_at`.
- **It is in the catalog**, as the object `activity`: its `kind` (alias `Type`),
  `direction`, `occurred_at`, `subject`, `duration_seconds`, `outcome` and `created_by` are
  fields, so a report counts calls by person and week through the same builder as any other.
  A customer's own fields on calls and meetings are columns added here as on any table,
  after `body`. Its rows are read by the rule for talk, whatever asks.

### participant

```sql
CREATE TABLE participant (
  item_id      INTEGER NOT NULL REFERENCES item(id) ON DELETE CASCADE,
  endpoint_id  INTEGER NOT NULL REFERENCES endpoint(id) ON DELETE CASCADE,
  role         TEXT NOT NULL,              -- from, to, cc, bcc, attendee: held by participant_values
  seconds      INTEGER, guess_person_id INTEGER REFERENCES person(id) ON DELETE SET NULL,   -- seconds: a meeting, how long they were there; guess_person_id: a Zoom guest known only by name, guessed to be this contact until confirmed
  PRIMARY KEY (item_id, endpoint_id, role)
) STRICT, WITHOUT ROWID;
CREATE INDEX participant_endpoint ON participant (endpoint_id, item_id);
CREATE INDEX participant_guess ON participant (guess_person_id) WHERE guess_person_id IS NOT NULL;
CREATE TRIGGER participant_values BEFORE INSERT ON participant
  WHEN NEW.role NOT IN ('from', 'to', 'cc', 'bcc', 'attendee')
  BEGIN SELECT RAISE(ABORT, 'participant: a role that is not allowed'); END;
CREATE TRIGGER participant_values_changed BEFORE UPDATE OF role ON participant
  WHEN NEW.role NOT IN ('from', 'to', 'cc', 'bcc', 'attendee')
  BEGIN SELECT RAISE(ABORT, 'participant: a role that is not allowed'); END;
```

`participant_endpoint` answers "everything this address is on", which is what resolving an
unknown sender, erasing a person and "has this person replied?" all ask. Both foreign keys
are real: deleting an item, merging two people and erasing one all lean on them.

### conversation_link

```sql
CREATE TABLE conversation_link (
  conversation_id  INTEGER NOT NULL REFERENCES conversation(id) ON DELETE CASCADE,
  record_id        INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  reason           TEXT NOT NULL,          -- put, case, source, participant, account, domain, opportunity
  via_record_id    INTEGER REFERENCES record(id) ON DELETE CASCADE,   -- the record this link was worked out from
  created_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by       INTEGER REFERENCES _user(id),
  PRIMARY KEY (conversation_id, record_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX conversation_link_record ON conversation_link (record_id, conversation_id);
CREATE INDEX conversation_link_via    ON conversation_link (via_record_id) WHERE via_record_id IS NOT NULL;
```

Why a thread shows on a record is stored, so the screen can say it and so it can be undone
when the reason goes:

| `reason` | The conversation is on this record because | Kind |
|---|---|---|
| `put` | a person put it there: wrote the note on it, logged the call on it, sent the mail from it, pressed "Log to record" | placed |
| `case` | it is this case's own conversation, or that of a case merged into it | placed |
| `source` | the system it came from said so: a Salesforce task's Related To, a Zoom meeting's own event, a Slack channel shared with the account's company | placed |
| `participant` | this person is on it: one of their endpoints is a participant | matched |
| `account` | someone on it is a contact of this account (`via_record_id` is the person), or it was placed on one of the account's opportunities or cases (`via_record_id` is that record) | matched |
| `opportunity` | this was an open opportunity of the account, or of a contact with a role on it, when the mail arrived (`via_record_id` is the person) | matched |
| `domain` | someone on it writes from this account's domain and is no known person. It puts the thread on the account's page for those who may read it some other way; by itself it lets nobody read it | matched |

- One row per conversation and record: the strongest reason wins, placed over matched.
- **Matched links are stored, not worked out each time**, so that an account's timeline (its
  own items, its people's and its opportunities') is one index range, and so that the reason
  is on record. When what a link was worked out from changes (a contact moves to another
  account, a person is merged), the engine deletes the links with that `via_record_id` and
  makes them again.
- The difference between placed and matched decides who may read a thread; see below.

### external_ref

The one deterministic key of a record that also exists somewhere else: an account in the old
Salesforce, a ticket in Zendesk, an event in a calendar. It is how a second import run, or a
sync after an import, finds the record it already made.

```sql
CREATE TABLE external_ref (
  ref            TEXT PRIMARY KEY,         -- '<system>:<which one>:<kind>:<id there>': 'salesforce:00D5g0000012345:Account:0015g00000AbCdE'
  record_id      INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  import_run_id  INTEGER REFERENCES import_run(id),   -- the run that made the record; NULL: it was matched to one already here
  url            TEXT,                     -- the record's page there
  content_hash   TEXT,                     -- of the record as last loaded: a rerun skips what has not changed
  seen_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (seen_at IS strftime('%Y-%m-%dT%H:%M:%SZ', seen_at))
, loaded         TEXT, audience TEXT) STRICT, WITHOUT ROWID;   -- JSON: each field a load from there wrote, as it left it. NULL: a record matched to one here, or loaded before it was kept
-- audience: on mail about what is kept to an audience; an answer to it is kept to it too.
CREATE INDEX external_ref_record ON external_ref (record_id);
CREATE INDEX external_ref_run    ON external_ref (import_run_id) WHERE import_run_id IS NOT NULL;
```

- The key names the system and which account or org of it, so two Salesforce orgs loaded
  into one CRM cannot collide, and never names the connection or the run that fetched it.
- A record may have several: the account that is `0015g..` in Salesforce and organization
  `3611` in Zendesk is one record with two refs, which is what puts Zendesk's cases on
  Salesforce's accounts.
- **A merge moves the refs** of the record that goes to the one that stays, before anything
  else, so the next import run finds the one that stayed and does not make the other again.
- "Undo this import" deletes the records whose ref names the run (`external_ref_run`), and
  leaves alone the ones the run only matched.
- **A field changed there comes; one changed here stays.** A record a source made takes from
  a later pull each field that still holds what `loaded` says the last load left it, and keeps
  one changed here since: one changed on both sides keeps what it has here, and the check lists
  it. A field `loaded` doesn't name only fills what the record lacks. A record with no `loaded`
  (moved before it was kept) is written whole while nobody here has changed it, and only filled
  once someone has, until a whole pull or file starts it from what it holds. Undo puts `loaded` back with the values it puts
  back. `loaded` is added by a later migration, hence the line that starts with a comma.
- Things that are not records carry their key themselves: `item.ref`, and an endpoint of
  kind `other`.

### item_bin

A note, call or meeting written here and then deleted waits 30 days in the Recycle Bin, as a
record does, and Restore puts it back under its own id. Talk is not a record, so it waits
beside the records rather than as a `deleted_at` on `item`: every read of talk stays as it
is, and nothing that reads `item` has to learn to leave the bin out.

```sql
CREATE TABLE item_bin (
  id          INTEGER PRIMARY KEY,               -- the item's own id, which Restore gives back
  kind        TEXT NOT NULL,                     -- the item's: note, call, meeting
  record_id   INTEGER REFERENCES record(id) ON DELETE CASCADE,   -- the record it was written on, to name in the bin
  said        TEXT NOT NULL DEFAULT '',          -- its subject or first words, for the bin's row
  created_by  INTEGER REFERENCES _user(id),      -- who wrote it
  deleted_by  INTEGER REFERENCES _user(id),
  deleted_at  TEXT NOT NULL CHECK (deleted_at IS strftime('%Y-%m-%dT%H:%M:%SZ', deleted_at)),
  endpoints   TEXT NOT NULL DEFAULT '[]',        -- JSON: the endpoints it was with, so erasing a person reaches it here too
  kept        TEXT NOT NULL                      -- JSON: the item, whom it mentions and was with, and its thread and links when they went with it
) STRICT;
CREATE INDEX item_bin_record  ON item_bin (record_id);
CREATE INDEX item_bin_deleted ON item_bin (deleted_at);
```

- `kept` is the rows as they were: the item, its `item_mention` and `participant` rows, and
  its `conversation` and `conversation_link` rows when the thread went with it (nothing else
  was in it). Restore writes them back, leaving out a link to a record deleted for good
  meanwhile and a participant whose endpoint is gone, and refuses when nothing it was on is
  left.
- It is listed to whoever wrote or deleted it, and to an Admin; the record it was on is named
  only to someone who may read that record.
- The tick's bin job deletes the rows 30 days after `deleted_at`; erasing a person deletes the
  rows whose `endpoints` hold one of theirs, at once.

### Erasing a person

A privacy request is not the Recycle Bin. An Admin's "Erase" deletes, for good, by the job
`erase` (step 1 a few hundred items a slice, then what hangs on the person's records in number,
a bite at a time, as the purge does, then the rest in one transaction):

1. each item that has one of the person's endpoints as a participant and nobody else from
   outside the company on it (a mail between them and colleagues goes; a mail someone else
   outside is also on stays, without them on it);
2. their endpoints, and with them, by the foreign keys, every `participant` and
   `event_attendee` row left;
3. each conversation that then has no item, unless a case points at it;
4. the person's `record` row, and with it the `person` row, their history, files, tags,
   links, campaign memberships, contact roles, enrolments and refs;
5. what holds their words outside those: their `form_submission`, `csat`, `suspended_mail`
   and `outbox` rows.

The triggers take their rows out of `search` and `item_search`; file bytes no row names any
more are removed from disk. A note a colleague wrote is never touched by step 1: it has no
participants and never had the person as one. A case's conversation is never deleted: it
stays, with the case's own notes, until the case is. What remains of the person is one line
in `setup_audit` that says an erase was done, by whom and when. The
[worked example](#erase-a-person) runs it.

## On any record

Each of these hangs on `record_id`, so it works for every object, custom ones included, and
goes when the record is purged. Reading any of them needs read on the record. A note on a
record is not here: it is an [item](#item).

### file

A file someone attached. The bytes are on disk under `$LLOCAL_DATA/files/crm/`, named by
their SHA-256, so the same attachment on forty mails is stored once; this table says which
record each belongs to. A job removes bytes no row names.

```sql
CREATE TABLE file (
  id               INTEGER PRIMARY KEY,
  record_id        INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  item_id          INTEGER REFERENCES item(id) ON DELETE SET NULL,   -- the message it came with
  name             TEXT NOT NULL,          -- what it was called where it came from; never trusted for its type
  sha256           TEXT NOT NULL,          -- of its bytes: files/crm/<first two characters>/<sha256>
  size             INTEGER NOT NULL,
  media_type       TEXT NOT NULL,          -- what its bytes are
  created_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by       INTEGER REFERENCES _user(id),
  created_through  TEXT
, is_draft         INTEGER NOT NULL DEFAULT 0 CHECK (is_draft IN (0, 1)),  -- put in something not saved yet: only whoever added it sees it
  source_owner_id  INTEGER REFERENCES source_owner(id)) STRICT;   -- who added what a move brought, while they are not here
CREATE INDEX file_waits  ON file (source_owner_id) WHERE source_owner_id IS NOT NULL;
CREATE INDEX file_record ON file (record_id);
CREATE INDEX file_sha256 ON file (sha256);
CREATE INDEX file_item   ON file (item_id) WHERE item_id IS NOT NULL;
CREATE INDEX file_draft  ON file (created_at) WHERE is_draft = 1;
```

Any type is taken, checked by content: 250 MB at most unless the company says another size in Setup, and
never more than the room there is. What comes by mail or with a form is 25 MB at most. Only an image or a video is ever shown in
the page; everything else downloads. A picture put in a note or a document is a draft until that is
saved, and a draft nobody saved goes after 30 days. A file of a note kept to an audience is read by it alone. Why not the kit's `SaveFile`: it takes nine types of file,
and once one of its files exists its sweep reads every text column of every table
to see what still names it, which took 66 seconds on the proof's 430 MB file
(`docs/PROOF.md`). The CRM's folder is one the sweep does not look in.

### picture

What a page said of a file that is a picture as it added it: its size, whether it moves, and a small one
(640 pixels, about 25 KB) to show it by where there are many. The page makes it: the server opens no picture. A file
that came another way has no row, and is shown itself.

The small ones wait in the table. Each night those that make 8 MB go into one file under the hash of its bytes, and only
where in it each lies stays here. Kept in the table, 20,000 of 15 KB were 313 MB more in every copy of the database;
kept a file each, they were 20,000 files; so, they are 39 files that never change, read as quickly (50 in 2.5 ms). A
file of which half is gone, or anything for a month, gives back the rest, to go into the next.

```sql
CREATE TABLE picture (
  file_id     INTEGER PRIMARY KEY REFERENCES file(id) ON DELETE CASCADE,
  width       INTEGER NOT NULL CHECK (width BETWEEN 1 AND 100000),
  height      INTEGER NOT NULL CHECK (height BETWEEN 1 AND 100000),
  moves       INTEGER NOT NULL DEFAULT 0 CHECK (moves IN (0, 1)),
  media_type  TEXT,                                       -- the small one's. NULL: it has none, being small itself
  sha256      TEXT,                                       -- the file the small one went to
  start       INTEGER,                                    -- where in it
  size        INTEGER,
  small       BLOB
) STRICT;
CREATE INDEX picture_sha256 ON picture (sha256) WHERE sha256 IS NOT NULL;
CREATE INDEX picture_loose ON picture (file_id) WHERE small IS NOT NULL;
```

### upload

A file over 8 MB on its way here a piece at a time, so that a lost connection loses little: what has come
of it is `files/crm/<id>.part`, whose length says where to go on from. Whole, it becomes a `file`; one
nobody finishes goes after a day. `picture` is JSON, what is known of one that is a picture, until it is whole (`106_upload_picture.sql`).

```sql
CREATE TABLE upload (
  id          TEXT PRIMARY KEY,
  record_id   INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  name        TEXT NOT NULL,
  size        INTEGER NOT NULL,
  mark        TEXT NOT NULL DEFAULT '',     -- what its sender knows the same file by, to go on with it
  is_draft    INTEGER NOT NULL DEFAULT 0 CHECK (is_draft IN (0, 1)),
  file_id     INTEGER REFERENCES file(id) ON DELETE CASCADE,   -- once it is whole
  machine     TEXT NOT NULL DEFAULT '',     -- the key it comes by
  created_at  TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by  INTEGER REFERENCES _user(id)
, picture     TEXT) STRICT, WITHOUT ROWID;
CREATE INDEX upload_record ON upload (record_id);
CREATE INDEX upload_file ON upload (file_id) WHERE file_id IS NOT NULL;
```

### tag, record_tag, follower, recent_view, recent_work

```sql
CREATE TABLE tag (
  id     INTEGER PRIMARY KEY,
  name   TEXT NOT NULL UNIQUE COLLATE NOCASE,
  color  TEXT NOT NULL DEFAULT ''
) STRICT;

CREATE TABLE record_tag (
  record_id  INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  tag_id     INTEGER NOT NULL REFERENCES tag(id) ON DELETE CASCADE,
  PRIMARY KEY (record_id, tag_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX record_tag_tag ON record_tag (tag_id, record_id);

CREATE TABLE follower (                  -- told when the record changes stage or a note is written on it
  record_id  INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  user_id    INTEGER NOT NULL REFERENCES _user(id),
  PRIMARY KEY (record_id, user_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX follower_user ON follower (user_id, record_id);

CREATE TABLE recent_view (               -- "Recently viewed": written by a request of its own, never by a read
  record_id  INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  user_id    INTEGER NOT NULL REFERENCES _user(id),
  viewed_at  TEXT NOT NULL CHECK (viewed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', viewed_at)),
  PRIMARY KEY (record_id, user_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX recent_view_user ON recent_view (user_id, viewed_at);

CREATE TABLE recent_work (               -- what they last made, changed or wrote on, by the write itself
  record_id  INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  user_id    INTEGER NOT NULL REFERENCES _user(id),
  worked_at  TEXT NOT NULL CHECK (worked_at IS strftime('%Y-%m-%dT%H:%M:%SZ', worked_at)),
  PRIMARY KEY (record_id, user_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX recent_work_user ON recent_work (user_id, worked_at);
```

What writes a view or a piece of work trims that person's to the newest 200.

### enrichment

When a company's own AI agent last looked for an account's or an open lead's company data on
public pages (`070_enrich.sql`). The CRM has no data vendor: the agent searches, and fills
only what is blank, through one tool. A record it looked for, whether it found anything or
not, is not offered to it again for 30 days, so a run of many goes on to the next and a
company that publishes nothing is not searched for every night.

```sql
CREATE TABLE enrichment (
  record_id  INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  tried_at   TEXT NOT NULL CHECK (tried_at IS strftime('%Y-%m-%dT%H:%M:%SZ', tried_at))
) STRICT;
```

What it filled is the record's own: each value is a line of [`field_history`](#field_history)
by the person, through their agent, whether the field is tracked or not (a description's
words too), which Undo takes back; and one note on the record names each value and the pages
it came from.

### enrichment_run, enrichment_line, enrichment_value

Each run of the agent, as its page in the CRM shows it (`073_enrich_runs.sql`), the way a
vendor's enrichment history does: who asked, through which agent, what they asked for and how
many records they agreed to, and each record it looked at. A fill joins the run it names, or
the person's last through that agent within the hour, or starts one.

```sql
CREATE TABLE enrichment_run (
  id          INTEGER PRIMARY KEY,
  user_id     INTEGER NOT NULL REFERENCES _user(id),   -- who asked: the person the agent works as
  through     TEXT,                      -- the agent: "Claude"
  asked       TEXT NOT NULL DEFAULT '',  -- what the person asked for, as the agent put it
  planned     INTEGER CHECK (planned > 0),   -- how many records they agreed to, when said
  started_at  TEXT NOT NULL CHECK (started_at IS strftime('%Y-%m-%dT%H:%M:%SZ', started_at)),
  worked_at   TEXT NOT NULL CHECK (worked_at IS strftime('%Y-%m-%dT%H:%M:%SZ', worked_at))
) STRICT;
CREATE INDEX enrichment_run_user ON enrichment_run (user_id, worked_at);
CREATE INDEX enrichment_run_worked ON enrichment_run (worked_at);

CREATE TABLE enrichment_line (
  id          INTEGER PRIMARY KEY,
  run_id      INTEGER NOT NULL REFERENCES enrichment_run(id) ON DELETE CASCADE,
  record_id   INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  state       TEXT NOT NULL CHECK (state IN ('filled', 'skipped', 'unsure')),
  reason      TEXT NOT NULL DEFAULT '',  -- why it skipped the company, or is unsure of it, in the agent's words
  kept        TEXT NOT NULL DEFAULT '[]',   -- JSON: fields it found that were filled already, left as they were
  domains     TEXT NOT NULL DEFAULT '[]',   -- JSON: an account's email domains it added
  sources     TEXT NOT NULL DEFAULT '[]',   -- JSON: the pages the values came from
  matches     TEXT,                      -- JSON: the companies it could be, [{name, values, domains, sources}], kept once chosen
  looked_at   TEXT NOT NULL CHECK (looked_at IS strftime('%Y-%m-%dT%H:%M:%SZ', looked_at)),
  decided_by  INTEGER REFERENCES _user(id),   -- who took one of the matches, or none
  decided_at  TEXT CHECK (decided_at IS strftime('%Y-%m-%dT%H:%M:%SZ', decided_at)),
  CHECK (state <> 'unsure' OR matches IS NOT NULL)
) STRICT;
CREATE UNIQUE INDEX enrichment_line_once ON enrichment_line (run_id, record_id);
CREATE INDEX enrichment_line_record ON enrichment_line (record_id);

CREATE TABLE enrichment_value (
  id          INTEGER PRIMARY KEY,
  line_id     INTEGER NOT NULL REFERENCES enrichment_line(id) ON DELETE CASCADE,
  change_id   INTEGER NOT NULL REFERENCES field_history(id) ON DELETE CASCADE,   -- the value, before and after, is the history's
  undone_at   TEXT CHECK (undone_at IS strftime('%Y-%m-%dT%H:%M:%SZ', undone_at))
) STRICT;
CREATE INDEX enrichment_value_line ON enrichment_value (line_id);
CREATE UNIQUE INDEX enrichment_value_change ON enrichment_value (change_id);
```

- A line is `filled` when anything of it went in, `skipped` when nothing did (with the agent's
  reason, or the fields it found filled already), and `unsure` while the companies it could be
  wait for a person: taking one fills that one's values as the person, under the run, and
  makes it `filled`; None of these makes it `skipped`. Either way `decided_by` says who.
- A value holds no copy of what it set: its history line has the field and both values. It is
  the agent's while the record still holds that value; Undo, from the run's page or the
  record's history, sets `undone_at`.
- Who reads a run reads only the lines of records they may read, and values of fields they may
  see: the run's own row names nothing of any record.

### field_history

One row for each change to a field marked `is_tracked` (to every field of an object that
asks for its `History`, and to any an agent's company data fill changes,
[`enrichment`](#enrichment)), and for each thing that happens to a record as a whole. It is the audit of the data, the source of "days in each stage", and
what an SLA clock is rebuilt from if business hours change.

```sql
CREATE TABLE field_history (
  id          INTEGER PRIMARY KEY,
  record_id   INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  field_id    INTEGER REFERENCES _field(id),   -- NULL: the event is about the whole record
  event       TEXT NOT NULL DEFAULT 'changed', -- changed, deleted, restored, converted, merged, unmerged, approval, meeting, routing, split
  old_value   TEXT,                      -- as stored: a picklist's value, a lookup's id, cents. Both NULL for long text
  new_value   TEXT,
  changed_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (changed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', changed_at)),
  changed_by  INTEGER REFERENCES _user(id),
  through     TEXT,                      -- the AI connection, flow or import it came through: "by Dana, through Claude"
  source_owner_id  INTEGER REFERENCES source_owner(id),   -- who made a change a move brought, while they are not here
  CHECK ((event = 'changed') = (field_id IS NOT NULL))
) STRICT;
CREATE INDEX history_waits ON field_history (source_owner_id) WHERE source_owner_id IS NOT NULL;
CREATE INDEX field_history_record ON field_history (record_id, changed_at);
CREATE INDEX field_history_field  ON field_history (field_id, changed_at) WHERE field_id IS NOT NULL;
CREATE INDEX field_history_by     ON field_history (changed_by, changed_at) WHERE field_id IS NOT NULL;
```

- `stage_id` on opportunities and cases, and `owner_id`, are always tracked. A change of
  owner is a `changed` row for the registry's `owner_id` field.
- `field_history_by` is for what someone changed, whichever record it was.
- `field_history_field` is for reports across records: every stage change in a quarter is
  one range of it.
- **The key to `_field` does nothing on delete.** A tracked field may have millions of rows
  here, and a cascade would delete them in one statement with the writer held. The job that
  removes a field deletes its history first, a slice at a time, through
  `field_history_field`; the `_field` row cannot go before it has.
- A merge writes a `merged` row on the record that stays, with the other's id and name in
  `old_value`, and its undo an `unmerged` row likewise; Convert writes `converted`; an
  approval's answer writes `approval`. A meeting booked on a page and then moved or cancelled
  writes `meeting` on the lead or contact it is with (`066_booking_told.sql`): `old_value` its
  time before and the page's name, as `2026-12-10T20:00:00Z Intro call`, `new_value` its time
  after, or NULL when it was cancelled; `changed_by` the colleague (from the CRM, or signed in on
  the booker's page), or NULL when the customer did it.
- `has_opted_out_of_email` is tracked (since `066_booking_told.sql`): who turned a person's mail
  off, or that an unsubscribe link did, and when.
- What routing did to a case writes `routing` on it (`067_routing.sql`), `new_value` a small JSON
  document: `{"given": [3], "rule": 2}` (skills a rule, a flow or a person gave), `{"taken": [3]}`
  (taken off by hand), `{"waits": "skills", "lacking": [3], "team": 4}` (it waits in a team's queue,
  and for what: `skills`, `full`, `away`, `nobody`), `{"dropped": [3]}` (optional skills whose
  minutes were up). A case given out by the tick once someone can take it is a `changed` row for
  `owner_id` with `through` set to `routing`.
- A split (`069_split.sql`) writes `split` on both cases: on the one split from, `new_value` the
  case it made as `<id> <number>`; on the one it made, `old_value` the one it came from, likewise.
  Its Undo removes the case it made, and the line on the other with it.

### field_span

For the fields an object names (its `Spans`), which value a record held from when to
when, beside its history and written with it: a row a value, so a field of several has several
open at once. A question about the past (what was at Review last week, what Bo ever had) is
answered by `field_span_held`; a change to one value from another is a row whose `was` says it.
An object with none has no rows here. `Replay` writes a record's rows again from its history.

```sql
CREATE TABLE field_span (
  id         INTEGER PRIMARY KEY,
  record_id  INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  field_id   INTEGER NOT NULL REFERENCES _field(id) ON DELETE CASCADE,
  value      TEXT NOT NULL,          -- one value, as field_history writes it; '': blank
  was        TEXT,                   -- what it took the place of; NULL: the record began with it
  from_at    TEXT NOT NULL CHECK (from_at IS strftime('%Y-%m-%dT%H:%M:%SZ', from_at)),
  from_by    INTEGER REFERENCES _user(id),
  until_at   TEXT CHECK (until_at IS strftime('%Y-%m-%dT%H:%M:%SZ', until_at)),   -- NULL: it holds it still
  until_by   INTEGER REFERENCES _user(id)
) STRICT;
CREATE INDEX field_span_record ON field_span (record_id, field_id, until_at);
CREATE INDEX field_span_held   ON field_span (field_id, value, from_at, until_at, record_id);
```

### notification

What the bell shows, newest first by when each line was made, never by id. Rows older than 90
days are deleted by a job, by id, in slices: ids run in the order rows were written, so the
trim keeps no index on a time. The same goes for every table that is trimmed by age.

```sql
CREATE TABLE notification (
  id          INTEGER PRIMARY KEY,
  user_id     INTEGER NOT NULL REFERENCES _user(id),
  kind        TEXT NOT NULL,   -- assigned, mentioned, followed, task_due, approval, sla_warning, sla_breach, flow, import, failed_job, report, merged, quote, mail_asked, booking
  record_id   INTEGER REFERENCES record(id) ON DELETE CASCADE,
  report_id   INTEGER REFERENCES report(id) ON DELETE CASCADE,   -- a report sent on a schedule
  actor_id    INTEGER REFERENCES _user(id),  -- who caused it
  body        TEXT NOT NULL DEFAULT '',      -- the line, where the kind and the record do not say it all
  once        TEXT,                          -- what it is about, when a person is told of it once: 'item:412', 'sla_timer:77:breach'
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  read_at     TEXT CHECK (read_at IS strftime('%Y-%m-%dT%H:%M:%SZ', read_at)),
  mailed_at   TEXT CHECK (mailed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', mailed_at))   -- it also went by mail, for those who chose that: set when its outbox row is sent
, carried_at TEXT CHECK (carried_at IS strftime('%Y-%m-%dT%H:%M:%SZ', carried_at))) STRICT;   -- a linked app that rings for them had it, so it goes by mail no more (`108_carried.sql`)
CREATE INDEX notification_user ON notification (user_id, created_at, id);
CREATE UNIQUE INDEX notification_once ON notification (user_id, once) WHERE once IS NOT NULL;
CREATE INDEX notification_record ON notification (record_id) WHERE record_id IS NOT NULL;
CREATE INDEX notification_report ON notification (report_id) WHERE report_id IS NOT NULL;
CREATE INDEX notification_unread ON notification (user_id, record_id) WHERE read_at IS NULL;
```

`booking` is a meeting booked on a page, moved or cancelled, told to its host (from
`066_booking_told.sql`): `record_id` the lead or contact it is with, `body` JSON with what
happened (`booked`, `moved`, `cancelled`), the page's name and the times, `actor_id` the colleague
who did it (from the CRM, or signed in on the page), or none when the customer did. Nobody is
told of their own act.

`mail_asked` is a person asking the company's Admins to connect the CRM to its mail: one line
in each Admin's bell, its `actor_id` the person, at most once a day (`once` is
`mail_asked:<person>:<day>`), and mailed to Admins too unless they turned it off.

The bell's count reads `notification_unread`, which holds only what is unread and the record
each line is about, so it costs what waits rather than every line a person has ever had; a
page of the bell reads no more than the newest few pages' worth (`notification_user`, in
the order of time) before it asks which of them its person may still read.

The `reports` migration makes the table again with its rows, to add the kind `report` and
`report_id`: a report sent on a schedule is a line that names the report, opens it, and goes
when the report is deleted.

`once` for what activities tell: `item:<id>` for a mention and for a note or call on a
followed record (so a mention and a follow are one line), `stage:<record>:<stage>:<time>`
for a followed record's move, `assigned:<record>:<time>` for a record given to someone,
`task:<id>:<reminder or day>` for a task come due. Nobody is told what they did themselves.
`body` stays empty for these: the bell names the record from the registry, so nothing about a
person is copied here and an erase leaves no line about them. The bell lists only lines about
records its person may read now.

"A mention notifies once" and "a breach notifies once" are `notification_once`: the second
insert is refused by the index, whatever tick or retry makes it.

## The same record twice

Records that are the same person or company: the rules that say so, what each rule keeps of
every record, the pairs that wait for a person, the pairs a person said are two, and each
merge with what it takes to undo it. The engine's `same.go`, `samekey.go`, `samemerge.go`
and `samesweep.go` keep them.

```sql
CREATE TABLE _same_rule (
  id           INTEGER PRIMARY KEY,
  object_id    INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,
  name         TEXT NOT NULL,
  parts        TEXT NOT NULL,           -- JSON: [{"fields": [<_field.id>, ..], "how": "email"}], every part must match; a part's fields are alternatives
  does         TEXT NOT NULL CHECK (does IN ('merge', 'ask', 'warn', 'block')),   -- what a match does
  sureness     INTEGER NOT NULL CHECK (sureness BETWEEN 1 AND 100),
  survivor     TEXT NOT NULL DEFAULT 'older' CHECK (survivor IN ('older', 'newer')),
  source       TEXT,                    -- a system whose values win a merge: 'salesforce'
  is_active    INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  is_standard  INTEGER NOT NULL DEFAULT 0 CHECK (is_standard IN (0, 1)),
  swept_at     TEXT CHECK (swept_at IS strftime('%Y-%m-%dT%H:%M:%SZ', swept_at)),   -- every record changed before then is in same_key. NULL: a whole sweep is due
  removed_at   TEXT CHECK (removed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', removed_at)),   -- its keys are being taken out; then the row goes
  created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  updated_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at)),
  updated_by   INTEGER REFERENCES _user(id)
) STRICT;
CREATE UNIQUE INDEX _same_rule_named ON _same_rule (object_id, name) WHERE removed_at IS NULL;
CREATE INDEX _same_rule_object ON _same_rule (object_id);

CREATE TABLE same_key (
  rule_id    INTEGER NOT NULL REFERENCES _same_rule(id) ON DELETE CASCADE,
  hash       INTEGER NOT NULL,          -- the first 64 bits of SHA-256 of the rule's normalised values
  record_id  INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  PRIMARY KEY (rule_id, hash, record_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX same_key_record ON same_key (record_id, rule_id);

CREATE TABLE same_pair (
  id         INTEGER PRIMARY KEY,
  rule_id    INTEGER NOT NULL REFERENCES _same_rule(id) ON DELETE CASCADE,
  record_id  INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,   -- the lower id of the two
  other_id   INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  sureness   INTEGER NOT NULL,
  is_sure    INTEGER NOT NULL DEFAULT 0 CHECK (is_sure IN (0, 1)),      -- the rule merges it by itself, at the next slice of work
  found_at   TEXT NOT NULL CHECK (found_at IS strftime('%Y-%m-%dT%H:%M:%SZ', found_at)),
  CHECK (record_id < other_id),
  UNIQUE (record_id, other_id)
) STRICT;
CREATE INDEX same_pair_other ON same_pair (other_id);
CREATE INDEX same_pair_rule  ON same_pair (rule_id);
CREATE INDEX same_pair_sure  ON same_pair (id) WHERE is_sure = 1;

CREATE TABLE same_apart (
  record_id   INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,   -- the lower id
  other_id    INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  decided_by  INTEGER REFERENCES _user(id),
  decided_at  TEXT NOT NULL CHECK (decided_at IS strftime('%Y-%m-%dT%H:%M:%SZ', decided_at)),
  PRIMARY KEY (record_id, other_id),
  CHECK (record_id < other_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX same_apart_other ON same_apart (other_id);

CREATE TABLE same_merge (
  id            INTEGER PRIMARY KEY,
  object_id     INTEGER NOT NULL REFERENCES _object(id),
  keep_id       INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  lose_id       INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  rule_id       INTEGER REFERENCES _same_rule(id) ON DELETE SET NULL,   -- the rule that merged it by itself; NULL: a person did
  merged_by     INTEGER REFERENCES _user(id),
  through       TEXT,
  merged_at     TEXT NOT NULL CHECK (merged_at IS strftime('%Y-%m-%dT%H:%M:%SZ', merged_at)),
  keep_before   TEXT NOT NULL,          -- JSON: the survivor's registry and table rows, column by column, before
  keep_after    TEXT NOT NULL,          -- and after
  lose_before   TEXT NOT NULL,          -- the other's, before
  history_from  INTEGER,                -- the survivor's field_history rows the merge wrote: from this id
  history_to    INTEGER,                -- to this one
  undone_at     TEXT CHECK (undone_at IS strftime('%Y-%m-%dT%H:%M:%SZ', undone_at)),
  undone_by     INTEGER REFERENCES _user(id)
) STRICT;
CREATE INDEX same_merge_object ON same_merge (object_id);
CREATE INDEX same_merge_keep ON same_merge (keep_id);
CREATE INDEX same_merge_lose ON same_merge (lose_id);
CREATE INDEX same_merge_rule ON same_merge (rule_id) WHERE rule_id IS NOT NULL;
CREATE INDEX same_merge_at   ON same_merge (merged_at);

CREATE TABLE same_moved (                -- a row a merge pointed at the survivor
  merge_id     INTEGER NOT NULL REFERENCES same_merge(id) ON DELETE CASCADE,
  table_name   TEXT NOT NULL,
  column_name  TEXT NOT NULL,
  row_key      TEXT NOT NULL,           -- JSON: the row's primary key as it is after the move, or [rowid]
  PRIMARY KEY (merge_id, table_name, column_name, row_key)
) STRICT, WITHOUT ROWID;
```

- **A rule is data in the catalog's style.** `parts` names fields by id, so a field renamed
  breaks nothing; a part's fields are alternatives (a phone or a mobile), and every part must
  match. `how` is `email` (case, plus-tags and Gmail's dots set aside; a team's, a role's or a
  machine's address such as `info@` or `no-reply@` is nobody's), `phone` (the digits after the
  country code and the trunk prefix, eight at least), `domain` (the host without `www.`, never a
  free-mail domain or the company's own; a subdomain is its own), `name` (marks, punctuation,
  spacing, titles and generational suffixes set aside, letters of every script kept),
  `company` (the same, with the words that only say what kind of company it is) or `exact`.
  `does` is `merge` (only an exact address on a lead or a contact, and never two different
  first names), `ask`, `warn` or `block`. Every CRM starts with rules for leads, contacts and
  accounts switched on (`is_standard`), which can be switched off, not removed.
- **A check is a lookup.** `same_key` holds, for each rule, the first 64 bits of SHA-256 of a
  record's normalised values: one row per way its parts can be read. The write path (settle)
  keeps a record's rows for every rule whose fields the write touched, and looks up the
  others with the same hash in one probe of the primary key. A converted lead keeps none.
- **Who sees what.** A block names the match only to someone who may read it and every field
  the rule compares; for anyone else the save goes through and the pair waits for a person who
  may read both, so a refusal never tells of a record. The queue shows a pair only to someone
  who may read both records, by a rule that compares no field hidden from them.
- **The sweep** is the job `same_sweep`: a rule new or changed (`swept_at` NULL) reads every
  record of its object by id, a slice at a time, its progress the job's; each night every rule
  reads what changed since its last sweep. Changing what a rule compares makes a new row and
  marks the old `removed_at`; its hashes go in slices, then the row.
- **Not the same** is `same_apart`, for good: no rule offers the pair again. An undone merge
  is one too.
- **A merge** moves every row that points at the record that goes (by a foreign key or a
  custom lookup, its field history included, these tables' own rows apart) to the survivor, noting each in
  `same_moved` by its primary key; a row that would clash stays where it was. The record that
  goes stays in the registry with `deleted_with_id` its own id, out of every list and the bin,
  until the purge takes it after 30 days, and its note with it. `keep_before`, `keep_after`
  and `lose_before` are both rows, every column, as JSON.
- **An undo** puts back each noted row still where the merge left it, both records' rows as
  they were (a value of the survivor's changed since stays as it is now), and for a person a
  thread matched to the survivor since by an address that is the other's again. What was added
  to the survivor by hand since cannot be told apart, and stays.

## Connections

Nothing is listed in anyone's marketplace: each customer makes its own private app in its
own Google, Microsoft, Slack or Zoom account. An **integration** is that app, set up once by
an admin. A **connection** is one authorisation under it: a person's mailbox, the Slack
workspace, the Zoom account, a token for the old Salesforce. Secrets are sealed (AES-GCM,
with a key that is not in the file) before they are stored, so a copy of the data holds
none in the clear. Each is sealed for its place (what it is, and for a mailbox's token its
system, account and person): moved to another row or column, it does not open.

```sql
CREATE TABLE integration (
  id          INTEGER PRIMARY KEY,
  kind        TEXT NOT NULL UNIQUE,   -- google, microsoft, slack, zoom, salesforce, hubspot, zendesk, standin, imap (mailboxes by password: no app, and 'draft' is switched off)
  client_id   TEXT NOT NULL DEFAULT '',     -- the app's id there
  tenant      TEXT NOT NULL DEFAULT '',     -- which tenant, account, org or subdomain there
  secret      BLOB,                         -- sealed: a client secret, a private key, a signing secret
  public_key  TEXT,                         -- Microsoft: the certificate to upload there, so no secret crosses
  state       TEXT NOT NULL DEFAULT 'draft' CHECK (state IN ('draft', 'ready', 'failing')),
  tested_at   TEXT CHECK (tested_at IS strftime('%Y-%m-%dT%H:%M:%SZ', tested_at)),   -- Test last turned green
  tested_as   TEXT,                         -- the address or account that answered
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by  INTEGER REFERENCES _user(id),
  updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at))
, bot_user TEXT NOT NULL DEFAULT '') STRICT;   -- Slack: the app's own person there, as Test found it: it joining a conversation lists them again. The slack_bot migration adds it, so its line starts with a comma

CREATE TABLE connection (
  id               INTEGER PRIMARY KEY,
  integration_id   INTEGER NOT NULL REFERENCES integration(id),
  user_id          INTEGER REFERENCES _user(id),    -- who connected it
  account          TEXT NOT NULL,                -- who it is there: an address, a workspace, an org id
  granted          TEXT NOT NULL DEFAULT '',     -- what was granted, as that system names it
  token            BLOB,                         -- sealed: tokens, or a mailbox's servers and password; NULL once revoked or removed
  expires_at       TEXT CHECK (expires_at IS strftime('%Y-%m-%dT%H:%M:%SZ', expires_at)),   -- must be connected again by then, where the system said so
  state            TEXT NOT NULL DEFAULT 'connected' CHECK (state IN ('connected', 'failing', 'reconnect', 'disconnected')),
  error            TEXT NOT NULL DEFAULT '',     -- in plain words, for Setup
  sync_position    TEXT NOT NULL DEFAULT '',     -- where its own sync got to (Zoom: the end of the last meeting read)
  synced_at        TEXT CHECK (synced_at IS strftime('%Y-%m-%dT%H:%M:%SZ', synced_at)),
  connected_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (connected_at IS strftime('%Y-%m-%dT%H:%M:%SZ', connected_at)),
  disconnected_at  TEXT CHECK (disconnected_at IS strftime('%Y-%m-%dT%H:%M:%SZ', disconnected_at))
) STRICT;
CREATE UNIQUE INDEX connection_account ON connection (integration_id, account) WHERE state <> 'disconnected';

CREATE TABLE mailbox (
  id                 INTEGER PRIMARY KEY,
  connection_id      INTEGER NOT NULL REFERENCES connection(id),
  address            TEXT NOT NULL UNIQUE CHECK (address = lower(address)),
  kind               TEXT NOT NULL DEFAULT 'personal',   -- personal, support
  user_id            INTEGER REFERENCES _user(id),     -- personal: whose
  team_id            INTEGER REFERENCES _group(id),    -- support: the team its cases go to
  mail_position      TEXT NOT NULL DEFAULT '',      -- Gmail's history id, Graph's delta link; by password, each folder's validity and next number
  calendar_position  TEXT NOT NULL DEFAULT '',      -- Calendar's sync token, Graph's delta link
  filled_back_to_at  TEXT CHECK (filled_back_to_at IS strftime('%Y-%m-%dT%H:%M:%SZ', filled_back_to_at)),   -- the first sync works backwards a week a slice: how far it has got
  fill_back_to_at    TEXT CHECK (fill_back_to_at IS strftime('%Y-%m-%dT%H:%M:%SZ', fill_back_to_at)),   -- and where it stops
  daily_limit        INTEGER,                       -- sequence mail a day; NULL: the company's
  failures           INTEGER NOT NULL DEFAULT 0,    -- slices failed in a row, shown with error; a slice that works sets it back to 0
  error              TEXT NOT NULL DEFAULT '',
  synced_at          TEXT CHECK (synced_at IS strftime('%Y-%m-%dT%H:%M:%SZ', synced_at)),
  is_active          INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  give_out           TEXT CHECK (give_out IN ('turn', 'fewest')),   -- support: its cases given out in its team, in turn or to whoever has fewest open; NULL: the team holds them
  turn_id            INTEGER REFERENCES _user(id) ON DELETE SET NULL,   -- who had the last, in turn
  strangers          TEXT,                          -- personal: of mail with people the CRM doesn't know, only what is to or from these is kept: JSON, ["ada@pine.example", "*@pine.example"]; NULL: all of it
  CHECK (kind <> 'personal' OR team_id IS NULL)
) STRICT;
CREATE INDEX mailbox_connection ON mailbox (connection_id);
CREATE INDEX mailbox_turn ON mailbox (turn_id) WHERE turn_id IS NOT NULL;

CREATE TABLE mailbox_address (            -- what a mailbox may write as: its own address, and what Gmail's Send mail as holds
  mailbox_id  INTEGER NOT NULL REFERENCES mailbox(id) ON DELETE CASCADE,
  address     TEXT NOT NULL CHECK (address = lower(address)),
  name        TEXT NOT NULL DEFAULT '',   -- what its system puts beside it; empty: the person's own
  is_default  INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0, 1)),   -- what a new letter goes from
  server      BLOB,                       -- sealed: a sending server of its own, its user and its key; empty: forgotten, to be given again. NULL: the mailbox's own
  error       TEXT NOT NULL DEFAULT '',   -- why nothing goes from it: its server would not take the key, or Gmail puts another address in its place
  PRIMARY KEY (mailbox_id, address)
) STRICT, WITHOUT ROWID;
CREATE TRIGGER mailbox_own AFTER INSERT ON mailbox
  BEGIN INSERT INTO mailbox_address (mailbox_id, address, is_default) VALUES (NEW.id, NEW.address, 1); END;

-- However a connection ends, its mailboxes stop and no key of theirs is kept.
CREATE TRIGGER connection_ended AFTER UPDATE OF state ON connection WHEN NEW.state = 'disconnected' BEGIN
  UPDATE mailbox SET is_active = 0 WHERE connection_id = NEW.id;
  UPDATE mailbox_address SET server = x'' WHERE server IS NOT NULL AND mailbox_id IN (SELECT id FROM mailbox WHERE connection_id = NEW.id);
END;

-- Somebody who leaves takes their own mailboxes with them.
CREATE TRIGGER user_left AFTER UPDATE OF gone_at ON _user WHEN NEW.gone_at IS NOT NULL BEGIN
  UPDATE connection SET state = 'disconnected', token = NULL, disconnected_at = NEW.gone_at, error = ''
    WHERE state <> 'disconnected' AND id IN (SELECT connection_id FROM mailbox WHERE kind = 'personal' AND user_id = NEW.id);
END;

CREATE TABLE sync_failure (
  id             INTEGER PRIMARY KEY,
  connection_id  INTEGER NOT NULL REFERENCES connection(id),
  mailbox_id     INTEGER REFERENCES mailbox(id),
  stream         TEXT NOT NULL,              -- 'mail', 'calendar', 'meetings', or an object's name in a pull
  slice_from     TEXT NOT NULL,              -- the slice that failed: two times, or two positions
  slice_to       TEXT NOT NULL,
  error          TEXT NOT NULL,
  tries          INTEGER NOT NULL DEFAULT 1,
  failed_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (failed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', failed_at)),
  retry_at       TEXT CHECK (retry_at IS strftime('%Y-%m-%dT%H:%M:%SZ', retry_at))   -- NULL: given up; it waits for Retry in Setup
) STRICT;
CREATE UNIQUE INDEX sync_failure_slice ON sync_failure (connection_id, coalesce(mailbox_id, 0), stream, slice_from, slice_to);
CREATE INDEX sync_failure_retry ON sync_failure (retry_at) WHERE retry_at IS NOT NULL;

CREATE TABLE connect_state (
  id          INTEGER PRIMARY KEY,
  state_hash  TEXT NOT NULL UNIQUE,         -- SHA-256 of the state sent to Google or Microsoft; the state itself is never kept
  user_id     INTEGER NOT NULL REFERENCES _user(id),   -- who started it: only they finish it
  kind        TEXT NOT NULL,   -- google, microsoft
  mailbox     TEXT NOT NULL,   -- personal, support, test: what it connects; test: the Admin's Test of the app
  team_id     INTEGER REFERENCES _group(id),   -- support: the team its cases go to
  verifier    TEXT NOT NULL DEFAULT '',     -- PKCE's verifier, for Microsoft: useless without the code only the person's browser is given
  created_at  TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  used_at     TEXT CHECK (used_at IS strftime('%Y-%m-%dT%H:%M:%SZ', used_at))
) STRICT;
CREATE INDEX connect_state_user ON connect_state (user_id);
CREATE INDEX connect_state_team ON connect_state (team_id) WHERE team_id IS NOT NULL;

CREATE TABLE contact_offer (            -- a sender nobody knows, at a known account's domain: offered as a contact
  endpoint_id   INTEGER PRIMARY KEY REFERENCES endpoint(id) ON DELETE CASCADE,
  account_id    INTEGER NOT NULL REFERENCES account(id) ON DELETE CASCADE,
  user_id       INTEGER REFERENCES _user(id),   -- whose mailbox it was seen in
  seen_at       TEXT NOT NULL CHECK (seen_at IS strftime('%Y-%m-%dT%H:%M:%SZ', seen_at)),
  dismissed_at  TEXT CHECK (dismissed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', dismissed_at))
) STRICT;
CREATE INDEX contact_offer_account ON contact_offer (account_id);
CREATE INDEX contact_offer_user    ON contact_offer (user_id) WHERE user_id IS NOT NULL;
```

- **Connecting** is OAuth's code flow against the company's own app. The state sent is
  random; only its hash is kept, with who started it, and it is good once, for ten minutes,
  for that person alone: the return address answers whoever else brings it with a refusal,
  and goes back only to the CRM's own `/connections`, never an address the request names.
  `GOOGLE.md` and `MICROSOFT.md` hold what the vendors' documents say, with the date read.
- **A mailbox's first sync** goes back `company.mail_days`, newest first, a week a slice;
  `filled_back_to_at` is how far it has got, and its connection's `sync_position` its place
  inside that week (the system's page token). New
  mail is read before each backfill slice, so a mailbox being filled still shows today's.
- **What a personal mailbox keeps** is [activity capture](#activity-capture)'s decision, made
  for each message. An address someone stopped logging (`endpoint.is_ignored`) keeps out every
  message it is on. `company.personal_mail` decides whether what is kept on records is read as
  any mail is or only by its mailbox's person (`conversation.private_user_id`); until an Admin
  chooses, only by its person. Mail with strangers alone is its person's whatever it says.

- **A connection has its own position.** A sync reads from `sync_position` (or the
  mailbox's two) to now in slices, and moves the position only past a slice that worked.
- **A slice that failed** does not hold the position back: it becomes a `sync_failure` row
  with its bounds, and the sync goes on. The row is retried with a growing wait and deleted
  when it works. One broken week of one mailbox never stops the rest.
- **Disconnecting** sets `state`, clears `token` and keeps the row, so what it brought in
  still says where it came from. A row is never deleted from these four tables. Connected again
  as it was, a mailbox goes on from its positions. An address connected again as the other kind
  of mailbox, or by another person, takes the new kind, person and team and starts as a new
  one does: what it kept as personal mail stays its person's (`conversation.private_user_id`),
  and no mail from before becomes a case.
- A mailbox is a row of its own with its own two positions; today each authorisation reads
  one mailbox (a shared Microsoft 365 mailbox read through a person's connection is not
  built). `integration.state` is `draft` until an Admin's Test passes, then `ready`; nothing
  sets `failing` yet. A connection is `reconnect` once its provider stops honouring its token
  (with `error` in words) and `disconnected` when someone disconnects it; nothing sets
  `failing`: a mailbox's own `error` says why a slice failed. A support mailbox sends
  its mail to its team as cases; a personal one logs mail with people the CRM knows.
- `standin` is a mail system held in the CRM's memory that answers as Google's and
  Microsoft's do (fetch what is new since a position; send a message, threaded). Tests and the
  demo connect support mailboxes to it; a real install connects Google or Microsoft.
- A token pasted for a move from an old system is a connection too, and its `token` is
  cleared when the import is marked finished.

### Activity capture

One decision before every automatic write: a personal mailbox's mail, its calendar's events
and Zoom's finished meetings (`engine/capture.go`). It is made for each message and each
meeting, never inherited from its thread, and the first step that matches decides:

1. **Internal**: nobody on it is outside the company: its domains (`company_domain`), the
   domains of the addresses of the people who use the CRM unless anyone can have one there, those
   addresses, and each person's own other addresses (`user_address`). Nothing is written, not
   even addresses, in a thread that is kept or not.
2. **Never**: an address or `*@domain` in `capture_rule`, the company's or the person's own; a
   lead or contact at an account switched off (`account.can_capture`), or anyone at its
   domain; something a person said is not sales (`capture_gone`). Nothing is written.
3. **Noise**: `Auto-Submitted` other than `no`, `Precedence` bulk, list or junk, `X-Autoreply`,
   `List-Id`, `List-Unsubscribe`; a sender no person reads (noreply, donotreply,
   notifications, mailer-daemon, bounce); the company's role addresses that are not sales
   (`company.capture_roles`); an event with over 25 people, or a machine's. The person's own
   address at a domain anyone can have one at, by their name, counts as no one outside.
4. **Known**: someone outside is a lead or contact, or at an account's domain: kept on them,
   their accounts and, for those it is from or to, their accounts' open opportunities; on the
   account by `domain` only when nobody on it is known.
5. **Two-way**: strangers the person wrote to, asked to an event, accepted one from, or met on
   Zoom: kept, `private_user_id` theirs, on no record, until they file it or make a lead.
6. **Inbound**: a stranger who wrote first: held (`conversation.held_until`, a fortnight from
   when it came), theirs alone and on no record. What is older when read back is not held.

The person's **From outside** list is what of theirs is on no record: those threads, the
events kept for them with strangers, and the Zoom meetings they are asked about. File to a
record links it (`put`); Add as a lead makes the lead and links it to them; **Not sales**,
there or on a timeline, deletes what came by itself for good (a note or mail written here
stays), remembers its refs and its thread's in `capture_gone`, and may add a never rule for
the address or its domain. The hourly `capture_upkeep` job deletes what was held past its
fortnight, and the Zoom questions unanswered as long. A rule changed is not retroactive by
itself: an Admin's "Remove what the rules now leave out" (`capture_sweep`, in slices, in the
audit trail) deletes for good what came by itself and the rules now leave out, never what a
person filed by hand.

A Zoom guest with no address is who the invite of the meeting's event names by the same name,
or the lead or contact whose number they dialled in from; one known only by whole name may be
a guess (`participant.guess_person_id`) at the one contact of that name at the meeting's
account, shown with a question mark and confirmed by a press, and never deciding whether it is
kept. A meeting with only such guests and no invite is not read further: its host is asked
(`zoom_ask`), and its transcript is fetched only on their yes.

```sql
CREATE TABLE capture_rule (               -- never captured: an address or *@domain
  id          INTEGER PRIMARY KEY,
  user_id     INTEGER REFERENCES _user(id),   -- whose own rule; NULL: the company's
  pattern     TEXT NOT NULL CHECK (pattern = lower(pattern)),   -- 'dana@acme.com' or '*@acme.com'
  created_at  TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at))
) STRICT;
CREATE UNIQUE INDEX capture_rule_one ON capture_rule (coalesce(user_id, 0), pattern);
CREATE INDEX capture_rule_user ON capture_rule (user_id) WHERE user_id IS NOT NULL;

CREATE TABLE user_address (               -- a person's own other addresses: mail with only them and the company is internal
  address  TEXT PRIMARY KEY CHECK (address = lower(address)),
  user_id  INTEGER NOT NULL REFERENCES _user(id)
) STRICT, WITHOUT ROWID;
CREATE INDEX user_address_user ON user_address (user_id);

CREATE TABLE capture_gone (               -- never captured again: what a person said is not sales, a private event's Zoom meeting
  ref      TEXT PRIMARY KEY,              -- an item's ref, a thread's ('gmail:..'), an event's, 'zoom:<uuid>', 'zoom:meeting:<number>'
  gone_at  TEXT NOT NULL CHECK (gone_at IS strftime('%Y-%m-%dT%H:%M:%SZ', gone_at))
) STRICT, WITHOUT ROWID;

CREATE TABLE zoom_ask (                   -- a finished Zoom meeting with only guests known by name and no invite: its host is asked
  id          INTEGER PRIMARY KEY,
  uuid        TEXT NOT NULL UNIQUE,
  meeting     INTEGER NOT NULL,           -- Zoom's number for it
  user_id     INTEGER NOT NULL REFERENCES _user(id),   -- its host
  topic       TEXT NOT NULL DEFAULT '',
  start_at    TEXT NOT NULL CHECK (start_at IS strftime('%Y-%m-%dT%H:%M:%SZ', start_at)),
  minutes     INTEGER NOT NULL DEFAULT 0,
  guests      TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(guests)),   -- JSON: each guest's name and seconds
  asked_at    TEXT NOT NULL CHECK (asked_at IS strftime('%Y-%m-%dT%H:%M:%SZ', asked_at))   -- forgotten a fortnight after
) STRICT;
CREATE INDEX zoom_ask_user ON zoom_ask (user_id);
```

### Slack: slack_channel, slack_message, slack_alert

What the CRM reads from Slack, and what it posts there (`engine/slackread.go`, `engine/slackout.go`;
`SLACK.md` has Slack's own words). Slack's messages are talk like any other: a thread is a
`conversation` of kind `chat` with `thread_ref` `slack:<channel>:<thread ts>`, each message an
`item` of kind `chat` with `ref` `slack:<channel>:<ts>`, its link in Slack as `url` and its files'
names, sizes and links in `attached`. Who wrote it is its `from` participant: their email's
endpoint when Slack gives one, else an endpoint of kind `other`, `slack:<user id>`.

```sql
CREATE TABLE slack_channel (
  id          TEXT PRIMARY KEY,               -- Slack's own id: C.., G..
  kind        TEXT NOT NULL CHECK (kind IN ('shared', 'internal', 'mpim')),   -- shared with another company, the company's own, a group message
  name        TEXT NOT NULL DEFAULT '',
  is_private  INTEGER NOT NULL DEFAULT 0 CHECK (is_private IN (0, 1)),
  is_member   INTEGER NOT NULL DEFAULT 0 CHECK (is_member IN (0, 1)),   -- the app is in it: only then can it read or post to a private one
  outside     TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(outside)),   -- JSON: the outside members' addresses, as last checked
  account_id  INTEGER REFERENCES account(id) ON DELETE SET NULL,
  reason      TEXT CHECK (reason IN ('domain', 'put', 'off')),   -- domain: its outside members'; put: an Admin's pick; off: an Admin said never read it
  tied_by     INTEGER REFERENCES _user(id),
  user_id     INTEGER REFERENCES _user(id),   -- whose list a stranger's first message waits on; a group message's person here
  read_to     TEXT NOT NULL DEFAULT '',       -- Slack's ts of the newest message a whole pass read
  pass_from   TEXT NOT NULL DEFAULT '',       -- the pass under way reads from this ts ..
  pass_to     TEXT NOT NULL DEFAULT '',       -- .. to this one
  place       TEXT NOT NULL DEFAULT '',       -- Slack's cursor inside the pass
  pass        INTEGER NOT NULL DEFAULT 0,     -- the passes begun: what each message was last seen in
  recheck     TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(recheck)),   -- JSON: threads an event named, read again at the next slice
  error       TEXT NOT NULL DEFAULT '',
  read_at     TEXT CHECK (read_at IS strftime('%Y-%m-%dT%H:%M:%SZ', read_at)),
  checked_at  TEXT CHECK (checked_at IS strftime('%Y-%m-%dT%H:%M:%SZ', checked_at)),   -- its members, last asked
  seen_at     TEXT NOT NULL CHECK (seen_at IS strftime('%Y-%m-%dT%H:%M:%SZ', seen_at))   -- last listed by Slack
) STRICT, WITHOUT ROWID;
CREATE INDEX slack_channel_account ON slack_channel (account_id) WHERE account_id IS NOT NULL;
CREATE INDEX slack_channel_tied ON slack_channel (tied_by) WHERE tied_by IS NOT NULL;
CREATE INDEX slack_channel_user ON slack_channel (user_id) WHERE user_id IS NOT NULL;

CREATE TABLE slack_message (
  item_id     INTEGER PRIMARY KEY REFERENCES item(id) ON DELETE CASCADE,
  channel_id  TEXT NOT NULL REFERENCES slack_channel(id),
  ts          TEXT NOT NULL,                  -- Slack's: '1733829000.000100'
  thread_ts   TEXT NOT NULL,                  -- its thread's first message; its own ts when it starts one
  replies     TEXT NOT NULL DEFAULT '',       -- a thread's first: its reply count and latest reply as last read
  pass        INTEGER NOT NULL
) STRICT;
CREATE INDEX slack_message_channel ON slack_message (channel_id, ts);

CREATE TABLE slack_alert (
  id         INTEGER PRIMARY KEY,
  record_id  INTEGER REFERENCES record(id) ON DELETE SET NULL,
  flow_id    INTEGER REFERENCES flow(id) ON DELETE SET NULL,
  sent_by    INTEGER REFERENCES _user(id),    -- who posted it by hand or through their agent; NULL: a flow
  through    TEXT,                            -- the AI connection it came through, if one
  sent_to    TEXT NOT NULL,                   -- the channel's id, or the person's in Slack
  sent_to_name TEXT NOT NULL DEFAULT '',      -- #deals, or the colleague
  state      TEXT NOT NULL CHECK (state IN ('sent', 'failed', 'held')),   -- held: one was sent for the record within the flow's period
  error      TEXT NOT NULL DEFAULT '',        -- why Slack did not take it, in plain words
  ts         TEXT,                            -- Slack's ts for the message it took
  sent_at    TEXT NOT NULL CHECK (sent_at IS strftime('%Y-%m-%dT%H:%M:%SZ', sent_at))
) STRICT;
CREATE INDEX slack_alert_sent ON slack_alert (sent_at);
CREATE INDEX slack_alert_once ON slack_alert (flow_id, record_id, sent_to, sent_at) WHERE flow_id IS NOT NULL;
CREATE INDEX slack_alert_record ON slack_alert (record_id) WHERE record_id IS NOT NULL;
CREATE INDEX slack_alert_by ON slack_alert (sent_by) WHERE sent_by IS NOT NULL;
```

- **Which conversations.** Those the app is in (`is_member`): a channel shared with another
  company (`shared`) or a group message (`mpim`) with someone outside, and a channel of the
  company's own (`internal`) only once an Admin ties it (`reason` `put`). `off` is an Admin's
  never. Who is outside is asked every six hours: someone of another team, a stranger to the
  workspace or a guest, not at the company's domains; `outside` keeps their addresses.
- **Tied by its outside members.** A channel nobody tied is its account's when its outside
  members' domains are one account's (`reason` `domain`), and none when they are no account's or
  several. Its threads link to the account as `source` (tied by domain) or `put` (by hand): placed,
  so read by whoever may read the account. A Slack thread filed from From outside to an account
  ties its untied channel there.
- **Each message** goes through [activity capture](#activity-capture)'s decision, as a mail does:
  in a conversation with nobody outside and not tied by hand, nothing; never rules, an account
  switched off, noise (a bot, a join), nothing; a lead or contact who wrote it is a `participant`;
  only strangers, its colleague's (`user_id`) alone and on no record, held a fortnight when the
  stranger spoke first. A group message is its colleague's alone unless the company keeps
  personal mail `shared`.
- **Reading** is a `slack_read` job per conversation, `slack_watch` every 15 minutes listing them.
  A pass reads from `read_to` less a week (to `mail_days` back the first time) to when it began,
  saving `place` (Slack's cursor) as it goes; `pass` counts them, and `slack_message.pass` says which last saw each
  message. At a pass's end a first message of its stretch not seen was deleted in Slack and goes
  (`forget`, as Not sales takes mail out); a thread read again drops the replies Slack no longer
  has. One seen again whose words changed is changed (`item.updated_at`). An event from Slack
  only makes its conversation's job due now, and `recheck` the thread it named.
- **The alert log** keeps every post a flow, a person or their agent made, what came of it, and
  each held back within a flow's `once_per` (`slack_alert_once` answers that). Lines older than
  90 days are deleted by `slack_watch`.

### outbox, outside_address, suspended_mail

Mail waiting to go, and mail held back on the way in.

```sql
CREATE TABLE outbox (
  id            INTEGER PRIMARY KEY,
  purpose       TEXT NOT NULL,   -- message, case_reply, sequence, flow, notice, report, booking, csat
  mailbox_id    INTEGER REFERENCES mailbox(id),   -- the mailbox it goes out through; NULL: the first that fits, once one is connected
  user_id       INTEGER REFERENCES _user(id),     -- who it is from
  to_addresses  TEXT NOT NULL,              -- JSON: ["dana@acme.com"]
  cc_addresses  TEXT NOT NULL DEFAULT '[]',
  subject       TEXT NOT NULL,
  body          TEXT NOT NULL,              -- its text
  body_html     TEXT NOT NULL DEFAULT '',   -- as formatted: bold, lists, links. Kept only until it is sent
  file_ids      TEXT NOT NULL DEFAULT '[]', -- JSON: files to attach
  reply_to_ref  TEXT,                       -- the message it answers, so it threads there
  item_id       INTEGER REFERENCES item(id) ON DELETE CASCADE,          -- the item that logs it, written when it was
  enrolment_id  INTEGER REFERENCES enrolment(id) ON DELETE CASCADE,     -- sequence mail
  send_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (send_at IS strftime('%Y-%m-%dT%H:%M:%SZ', send_at)),   -- "send later"
  state         TEXT NOT NULL DEFAULT 'waiting' CHECK (state IN ('waiting', 'sent', 'failed')),
  tries         INTEGER NOT NULL DEFAULT 0,
  error         TEXT NOT NULL DEFAULT '',
  sent_at       TEXT CHECK (sent_at IS strftime('%Y-%m-%dT%H:%M:%SZ', sent_at)),
  created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at))
, notification_id INTEGER REFERENCES notification(id) ON DELETE CASCADE, bcc_addresses TEXT NOT NULL DEFAULT '[]', send_key TEXT,
  record_id INTEGER REFERENCES record(id) ON DELETE CASCADE, flow_id INTEGER REFERENCES flow(id) ON DELETE CASCADE, from_address TEXT) STRICT;
-- notification_id: a notice, the bell's line it mails. bcc_addresses: JSON, who else it goes to, unseen by the rest.
-- send_key: the composer's own key for a message: sent twice with one key, it goes once.
-- from_address: which of its mailbox's addresses it goes from, asked again as it leaves. NULL: the mailbox's own choice.
-- record_id: what it tells of, which whoever here it goes to must still see; a message's, the record it was written on. flow_id: the flow kept to a place that wrote it.
CREATE UNIQUE INDEX outbox_send_key ON outbox (user_id, send_key) WHERE send_key IS NOT NULL;
CREATE INDEX outbox_waiting   ON outbox (send_at) WHERE state = 'waiting';
CREATE INDEX outbox_item      ON outbox (item_id) WHERE item_id IS NOT NULL;
CREATE INDEX outbox_enrolment ON outbox (enrolment_id) WHERE enrolment_id IS NOT NULL;
CREATE INDEX outbox_notification ON outbox (notification_id) WHERE notification_id IS NOT NULL;
CREATE INDEX outbox_record    ON outbox (record_id) WHERE record_id IS NOT NULL;
CREATE INDEX outbox_flow      ON outbox (flow_id) WHERE flow_id IS NOT NULL;

CREATE TABLE outside_address (
  id          INTEGER PRIMARY KEY,
  address     TEXT NOT NULL UNIQUE,   -- in small letters: till@shop.example, or shop.example for everyone there
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by  INTEGER REFERENCES _user(id)
) STRICT;

CREATE TABLE suspended_mail (
  id            INTEGER PRIMARY KEY,
  mailbox_id    INTEGER NOT NULL REFERENCES mailbox(id),
  cause         TEXT NOT NULL CHECK (cause IN ('blocked', 'automatic', 'loop', 'too_many', 'unreadable')),
  reason        TEXT NOT NULL DEFAULT '',   -- unreadable: why the desk could not take it
  from_address  TEXT NOT NULL,
  from_name     TEXT NOT NULL DEFAULT '',
  subject       TEXT NOT NULL DEFAULT '',
  body          TEXT NOT NULL DEFAULT '',
  is_cut        INTEGER NOT NULL DEFAULT 0 CHECK (is_cut IN (0, 1)),   -- held past the mailbox's share for a day: its words were not kept
  dropped       TEXT NOT NULL DEFAULT '',   -- the names of the attachments it came with, one a line, which held mail does not keep
  ref           TEXT,                       -- its key, so that releasing it makes the item it would have been
  reply_to_ref  TEXT,
  url           TEXT,
  received_at   TEXT NOT NULL CHECK (received_at IS strftime('%Y-%m-%dT%H:%M:%SZ', received_at))
) STRICT;
CREATE INDEX suspended_mail_mailbox ON suspended_mail (mailbox_id, received_at);
```

- Every mail the CRM sends goes through `outbox`, whoever wrote it: a person at the
  composer, a flow, a sequence, a case reply, the bell's mail, a scheduled report. Until a
  mailbox is connected the rows wait, and tests read them. Mail a person wrote is logged at
  once as an item with `delivery = 'waiting'`; the row here carries what the item does not
  keep (the formatting, the attachments, when to send). Sent rows are deleted after 30 days.
- `outside_address` is whom an app's Admins let a flow kept to a place write to outside the company. No flow here is kept to
  one, so nothing here asks it.
- `suspended_mail` holds what a support mailbox received and did not turn into a case: from
  a blocked sender, an automatic reply, a loop, too many in an hour (from one sender, or new
  cases at one address), or a message the desk could not take (`unreadable`, with its
  `reason`), which never stops the mailbox. Past 500 held at one mailbox in a day, a row keeps
  only who, when, the subject and why (`is_cut`). Held mail keeps no attachments; `dropped`
  names them, and releasing it says so in its message. Released, it becomes the item and case
  it would have been, and the row goes; unreleased, it goes after 14 days. What the mailbox
  itself sent (Gmail's `SENT` label, Outlook's Sent Items) is never held: a reply a person wrote
  there to a case's customer is an `out` item on that case, known by the message it answers;
  the rest is not kept. A loop is our own mail arriving.

## Work

### job

There are no background workers. Every sync, wait, timer and send is a row here, worked by
the scheduled call to `/_tick` and by the page's own request for due work while someone has
the CRM open. A job does one **slice**, saves where it got to, and sets itself to run again.

```sql
CREATE TABLE job (
  id            INTEGER PRIMARY KEY,
  kind          TEXT NOT NULL,              -- 'sync_mail', 'flow_run', 'import_load', 'sla_watch', 'purge_bin', ..
  about         TEXT NOT NULL DEFAULT '',   -- what it is for: 'mailbox:3', 'flow_run:881'. With kind, the key no two jobs share
  payload       TEXT NOT NULL DEFAULT '{}', -- JSON: what it was asked to do
  progress      TEXT NOT NULL DEFAULT '{}', -- JSON: where it got to
  run_at        TEXT NOT NULL CHECK (run_at IS strftime('%Y-%m-%dT%H:%M:%SZ', run_at)),   -- not before
  lease_ends_at TEXT CHECK (lease_ends_at IS strftime('%Y-%m-%dT%H:%M:%SZ', lease_ends_at)),   -- the lease: being worked until then, by whoever set it
  tries         INTEGER NOT NULL DEFAULT 0, -- failures in a row
  error         TEXT NOT NULL DEFAULT '',   -- the last one, in plain words
  failed_at     TEXT CHECK (failed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', failed_at)),   -- it gave up: shown in Setup, with Retry
  created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  ran_at        TEXT CHECK (ran_at IS strftime('%Y-%m-%dT%H:%M:%SZ', ran_at)),   -- when it last did a slice and set itself to run again: what Work in Setup says it last did (added by the job_ran migration)
  UNIQUE (kind, about)
) STRICT;
CREATE INDEX job_due ON job (run_at) WHERE failed_at IS NULL;
```

- **The lease.** A tick takes the oldest due job with one statement, `UPDATE job SET
  lease_ends_at = <five minutes on> WHERE id = (SELECT id FROM job WHERE failed_at IS NULL AND
  run_at <= <now> AND (lease_ends_at IS NULL OR lease_ends_at < <now>) ORDER BY run_at LIMIT 1)
  RETURNING ..`. SQLite has one writer, so two ticks at once cannot take the same job. A job
  cut off mid-slice is simply due again when its lease lapses, and carries on from
  `progress`.
- **Asking is a read.** That `UPDATE` takes the writer even when nothing is due, and a page
  asks every minute. So the request first reads `SELECT 1 FROM job WHERE failed_at IS NULL
  AND run_at <= <now> LIMIT 1`, and takes the lease only when that finds a row.
- **A slice is bounded by time, not by rows**: about 200 ms of writing, then it commits and
  lets others in. The kit gives a waiting save 5 seconds; a slice of "5,000 rows" can be 50
  ms on one table and 5 seconds on another.
- **Done** is the row deleted, in the transaction that finishes the last slice. A job that
  repeats (a mailbox's sync) sets `run_at` instead. A failure adds to `tries` and moves
  `run_at` out; after the last try `failed_at` is set and the row waits for a person.
- `(kind, about)` unique is what makes queueing safe to repeat: asking twice for the same
  mailbox to sync is one job. Asked again, it starts over: `progress` is emptied and the
  lease let go, and the slice being worked then saves nothing of where it got to, since
  what it does after a slice holds only while its lease is the one it took. So writing an
  object's records into search again, asked a second time, writes the ones already done too.
- Heavy work that holds the writer for seconds (dropping a removed field's column, emptying
  the bin) is a job whose `run_at` is set to a quiet hour of the company's night.
- **The tick** works due jobs oldest first (`run_at`, then `id`, so jobs queued in one second
  go in the order they were queued) for four minutes at most, and notes that it came in
  `company.ticked_at`: the app cannot ask llocal whether it is live, and a tick in the last
  twenty minutes (the schedule calls every fifteen) is how it knows its schedule runs. Before then Setup's Run now works
  the same runner inside the request for 20 seconds. A failure waits `tries` squared
  minutes; after five, `failed_at` is set and Setup lists the job with its error and Retry,
  which clears `failed_at` and `tries` and leaves `progress` where it was.

### flow, flow_version, flow_run, flow_line

"When this, if that, then do these." A flow is a name and a switch; what it does is a
**version**, which is never edited: saving a flow makes a new version. A run belongs to the
version it started on, so a flow changed while a run waits three days does not change under
that run.

```sql
CREATE TABLE "flow" (
  id           INTEGER PRIMARY KEY,
  name         TEXT NOT NULL,
  within       TEXT NOT NULL DEFAULT '[]',  -- JSON: the ids of the places an app keeps it to; none: the whole company's, as here
  object_id    INTEGER REFERENCES _object(id) ON DELETE CASCADE,   -- what kind of record it is about; NULL: a time of day only
  version_id   INTEGER REFERENCES flow_version(id),               -- the version that runs
  is_active    INTEGER NOT NULL DEFAULT 0 CHECK (is_active IN (0, 1)),
  template     TEXT,                        -- a ready-made flow's own name: 'lead_assignment', 'case_escalation', ..
  last_run_at  TEXT CHECK (last_run_at IS strftime('%Y-%m-%dT%H:%M:%SZ', last_run_at)),
  turns        TEXT NOT NULL DEFAULT '{}',  -- JSON: for each team its steps hand records round, whom it gave the last one: {"1": 2}
  token_hash   BLOB,                        -- a called flow's address: the SHA-256 of its token, shown once
  created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by   INTEGER REFERENCES _user(id),
  day          TEXT,                        -- the last day a flow kept to a place made or sent something,
  day_did      INTEGER NOT NULL DEFAULT 0,  -- and how much
  labels       TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(labels) AND json_type(labels) = 'array'),   -- JSON: what it is found by among many
  UNIQUE (within, name),
  UNIQUE (within, template)
) STRICT;
CREATE UNIQUE INDEX flow_token ON flow (token_hash) WHERE token_hash IS NOT NULL;

CREATE TABLE flow_version (
  id              INTEGER PRIMARY KEY,
  flow_id         INTEGER NOT NULL REFERENCES flow(id) ON DELETE CASCADE,
  number          INTEGER NOT NULL,
  trigger_kind    TEXT NOT NULL,   -- made, changed, made_or_changed, field_becomes, date_near, time_of_day, form, mail_on_case, activity, response_time, by_hand, deleted, restored, any_change, assigned, linked, unlinked, called
  trigger_detail  TEXT NOT NULL DEFAULT '{}',   -- JSON: the field and value, the date field and how many days, the hour
  criteria        TEXT NOT NULL DEFAULT '',     -- a formula; empty: always
  runs            TEXT NOT NULL DEFAULT 'each' CHECK (runs IN ('each', 'once', 'day', 'week')),   -- how often it may start for one record
  stop_when       TEXT NOT NULL DEFAULT '',     -- a formula: a run under way stops once it holds; empty: never
  run_by          TEXT NOT NULL DEFAULT '[]',   -- JSON: the roles besides Admins who may start it by hand, ["sales"]
  steps           TEXT NOT NULL DEFAULT '[]',   -- JSON, in order: [{"do": "set", ..}, {"do": "wait", "days": 3}, {"do": "mail", "template": 12}, ..]
  created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by      INTEGER REFERENCES _user(id),
  terms           TEXT NOT NULL DEFAULT '{}',   -- JSON: {"match": [..], "as_person": true, "roles": ["sales"], "alone": true, "run_by_teams": [1]}
  by_admin        INTEGER NOT NULL DEFAULT 0 CHECK (by_admin IN (0, 1)),   -- an Admin saved it
  UNIQUE (flow_id, number)
) STRICT;

CREATE TABLE flow_run (
  id               INTEGER PRIMARY KEY,
  flow_version_id  INTEGER NOT NULL REFERENCES flow_version(id) ON DELETE CASCADE,
  record_id        INTEGER REFERENCES record(id) ON DELETE CASCADE,   -- the record it is about
  state            TEXT NOT NULL DEFAULT 'running' CHECK (state IN ('running', 'waiting', 'done', 'failed', 'stopped')),
  step             INTEGER NOT NULL DEFAULT 0,   -- the next step to do, counted from 0
  wake_at          TEXT CHECK (wake_at IS strftime('%Y-%m-%dT%H:%M:%SZ', wake_at)),   -- waiting: when it carries on
  depth            INTEGER NOT NULL DEFAULT 0 CHECK (depth BETWEEN 0 AND 5),   -- how many flows' writes led to it
  started_by       INTEGER REFERENCES _user(id),   -- whose change started it: who an approval it asks for is asked by. NULL: a form, the clock
  once             TEXT,                         -- what the clock started it for, so it starts once: 'date:<flow>:<record>:2026-12-08'
  steps_done       TEXT NOT NULL DEFAULT '[]',   -- JSON: what each step did and when, for Setup's "runs, step by step"
  error            TEXT NOT NULL DEFAULT '',
  started_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (started_at IS strftime('%Y-%m-%dT%H:%M:%SZ', started_at)),
  ended_at         TEXT CHECK (ended_at IS strftime('%Y-%m-%dT%H:%M:%SZ', ended_at))
, changed          TEXT NOT NULL DEFAULT '{}',   -- JSON: the change that started it, {"next_step": ["Call them", "Offer 15% off"]}, a lookup by name: what an approval it asks for shows. The run_change migration adds it, so its line starts with a comma
  cause            TEXT NOT NULL DEFAULT '{}',   -- JSON: what else started it: {"hand": true}, {"item": 81, "kind": "email_in", "words": ["cancel"]}, {"metric": "first_reply", "warning": true}
  kept             TEXT NOT NULL DEFAULT '{}',   -- JSON: what later steps read (found, made, answer, what was kept) and a For each's place. What an address with headers of its own answered goes as the run ends
  turn             INTEGER NOT NULL DEFAULT 0,   -- how many steps it has done, those of a For each counted for every record
  worked_ms        INTEGER NOT NULL DEFAULT 0,   -- how long it worked
  outcome          TEXT NOT NULL DEFAULT '') STRICT;   -- done, unmet (its If turned the record away), nothing, errors, loop, held, failed, stopped
CREATE INDEX flow_run_version ON flow_run (flow_version_id);
CREATE INDEX flow_run_record  ON flow_run (record_id) WHERE record_id IS NOT NULL;
CREATE UNIQUE INDEX flow_run_once ON flow_run (once) WHERE once IS NOT NULL;
CREATE INDEX flow_run_started ON flow_run (started_at, id);

CREATE TABLE flow_line (                       -- what a step inside a For each did, a row for each record
  id           INTEGER PRIMARY KEY,
  flow_run_id  INTEGER NOT NULL REFERENCES flow_run(id) ON DELETE CASCADE,
  step         INTEGER NOT NULL,
  record_id    INTEGER REFERENCES record(id) ON DELETE SET NULL,
  line         TEXT NOT NULL                   -- JSON, as a line of steps_done
) STRICT;
CREATE INDEX flow_line_run ON flow_line (flow_run_id, id);
CREATE INDEX flow_line_record ON flow_line (record_id) WHERE record_id IS NOT NULL;
```

- **The trigger**: `made`, `changed` and `made_or_changed` start a run in the transaction of
  the write that meets them; `deleted` and `restored` in the transaction that moves the record
  to the Recycle Bin or brings it back (the record itself, not what goes with it), and
  `any_change` at any of the four, a webhook subscription's flow. Each such run keeps what
  happened in `cause` (`{"event": "deleted"}`), which a call sends, and a run of `deleted` or
  `any_change` reads its record in the bin; `field_becomes` (`{"field": "status", "value": "Working"}`)
  when a write changes the field to the value, or whichever way with none; `date_near` (`{"field": "close_date",
  "days": 7, "hour": 9}`: the date is seven days from today; `-2` two days past) and
  `time_of_day` (`{"hour": 7, "minute": 30}`, with or without an object) are each worked by
  a job of the flow's own (`flow_clock`), in the company's time zone; `form` (`{"form": 3}`)
  in the transaction that keeps the submission. `activity` (`{"kinds": ["email_in", "call"],
  "words": ["cancel", "price increase"], "at_least": 3, "days": 7}`) when an item of one of the
  kinds (none: any of mail in, mail out, a call, a meeting, a note, a Slack message from outside
  `chat_in` or from here `chat_out`) is written on a record of
  the flow's object, in the transaction that writes it, once its links are made: saying any
  of the words or phrases, whole and in any case, in its subject or its own new words, and
  with `at_least` such items in the last `days` on the record's account (the record itself
  when it has none). An item kept to one person, or written more than a day after it
  happened (a mailbox's past brought in), starts nothing. `response_time` (`{"metric":
  "first_reply", "warning": true}`; no metric: any) when a case's promise warns, or breaks,
  as the tick tells the bell: once for each promise (`sla:<flow>:<timer>:breach`). `by_hand`
  only when someone starts it, which any flow may also be. `mail_on_case` waits for
  mailboxes, and is the `activity` trigger on cases, mail in. `assigned` (`{"field": "owner_id"}`),
  `linked` and `unlinked` in the write that does it; `changed` may name its `fields`, and
  `field_becomes` take a list and a `from`; `time_of_day` may carry a `cron` line instead of an
  hour, `since` for only what changed since the last time, and is about each record `match`
  finds; `called` when JSON is posted to the flow's own address, `/in/<token>`. `by_hand`
  may ask for `inputs` first.
- `match` is a list of filters, as a list view's, that must hold too; besides fields and
  related records it asks `@person` (who set it off), `@files`, and two values compared.
- `criteria` may ask `ISNEW`, `ISCHANGED`, `PRIORVALUE` and `$User` (the person whose write
  it is) for the record triggers, and none of them for the clock and forms. It is checked
  against the catalog when the version is saved, and again when it is switched on.
- **A step** is one of these, each with an optional `if` (a formula, on the record as it is
  when the step's turn comes) and `on` (`approved` or `rejected`: only after that answer to
  the run's last ask). A value that starts with `=` is a formula on the run's record; a
  message may hold merge fields, `{{Account.Name}}`.
  `{"do": "set", "values": {"status": "Working"}}`,
  `{"do": "create", "object": "task", "values": {"subject": "Call", "who_id": "=Id"}}` (owned
  by the record's owner unless it says otherwise),
  `{"do": "mail", "template": 12, "to": "Contact.Email"}` (the record's `Email` when `to` is
  left out; into `outbox`. A flow merges as its Admin, so saving it also keeps the template's
  merge fields as `merges`: one its maker, not an Admin, adds afterwards is left out until an
  Admin saves the flow again),
  `{"do": "tell", "user": 2 | "owner": true | "team": 1 | "role": "manager", "message": ".."}`
  (the bell),
  `{"do": "assign", "user": 2 | "team": 1 | "round": 1}` (`round`: the team's members in
  turn, skipping anyone gone or whose own settings say away; whose turn was last is
  `flow.turns`),
  `{"do": "wait", "days": 3 | "hours": 2 | "until": "CloseDate - 7"}` (with `"open_hours":
  true` days and hours count only the case's business hours, or the company's: a day is an
  open day, at the same time of day), `{"do": "wait", "holds": "IsClosed", "days": 5}` (until
  the condition holds, five days at most: the run stays on the step, looked at when the record
  is saved and each hour, and goes on either way),
  `{"do": "ask", "user": 2 | "owner": true | "manager": true | "team": 1, "message": ".."}`
  (`manager`: a Manager who shares a team with the record's owner; with none, the step fails),
  `{"do": "if", "ways": [{"if": "Amount > 100000", "steps": [..]}, {"steps": [..]}]}` (the first
  way that holds; a way that asks nothing is the Else. An older flow's `branch`, with the steps
  after it `"on": "yes"` or `"no"`, runs as it did),
  `{"do": "each", "over": "contact:account_id" | "found" | "made", "steps": [..]}` or with
  `object`, `where`, `sort` and `most` (never one inside another),
  `find`, `keep`, `clone`, `delete`, `link`, `unlink`, `comment`, `watch`, `unwatch`, `log`,
  `{"do": "enrol", "sequence": 3}`,
  `{"do": "call", "webhook": 4}`. The steps are a list in JSON because they are read whole,
  in order, by one piece of code, and nothing queries inside them.
- **Values**: `{{...}}` in a text is a field or a formula as before, or a value: `{{person.name}}`,
  `{{change.from}}`, `{{input.reason}}`, `{{#found}}{{Name}} {{/}}` (`base/values`). What can't be
  read is refused when the flow is saved.
- **A For each** keeps its records' ids and its place in `kept` and does a slice of them a
  turn, so hundreds finish across ticks. A record refused is a `flow_line` with its error, and
  the rest go on. A run does 10,000 steps and ten minutes of work at most, then ends `held`.
- **A step is one transaction**: what it does, and the run moved past it (`step`, a line of
  `steps_done`), commit together, and only while `step` is still the one it read. So a step
  is done once whatever stops the app between two of them, and a save's runs, started in
  the save's own transaction, follow it exactly once. A call outside is made just before
  its step's transaction, never inside one; it is the one step that can be made twice, and
  its `X-CRM-Delivery` says so to the far end.
- **A flow acts as itself**, with the right to every record unless `terms` give it `roles` of
  its own (it then sees and changes what they may) or `as_person` (whoever set it off), and
  every write it makes is marked in history `through` `flow: <its name>`. Only an Admin saves a flow,
  switches it, or reads its runs.
- **A step that fails** ends the run `failed` with the sentence in `error` and on its line,
  and tells the Admins' bells. Tried again, it goes on from that step on its own version.
- Runs about one record go in the order they started.
- `once` is what the clock started a run for (`date:<flow>:<record>:<date>`,
  `day:<flow>:<record>:<day>`): the unique index makes each record start once per flow and
  date, whatever slice is done again. A version whose `runs` is not `each` keys every run it
  starts for a record instead, `one:<flow>:<record>` or `rec:<flow>:<record>:2026-12-08`
  (a calendar day in the company's zone) or `rec:<flow>:<record>:2026-W50` (an ISO week), so
  a flow changed to a new version keeps what it ran. The runs `one:` keys are never trimmed:
  they are the record of what ran once.
- **Stopping**: a run `running` or `waiting` whose version's `stop_when` holds of its record
  becomes `stopped`, with a line that says so, when the record is saved, when an activity is
  written on it, and before each step; an approval it waits on is withdrawn. Nothing else a
  run did is undone.
- **By hand**: whoever may change the record, and is an Admin or holds a role of `run_by`,
  starts the live version on up to 250 records at once; `started_by` is them, `cause`
  `{"hand": true}`, its criteria still asked, and `runs` still kept.
- **By a machine**: a key or an inbound address is not whoever made it. `started_by` is null and
  `cause` names it (`{"by": "key:3", "by_name": "API: Till"}`). A flow that acts as whoever set it
  off acts as that key or address, with the role it has then, and a change an Ask held is made as
  it too. One revoked or removed since is refused.
- **A wait** is the run set to `waiting` with `wake_at`, and a `job` (`flow_run`, about the
  run's id) with `run_at` at the same time. Both are rows, so a restart loses nothing.
- **A flow's own writes do not start it again**: the engine passes the run along with each
  write it makes, starts no run of the same flow from it, and starts other flows' runs at
  `depth + 1`, none past five: the step that would have started a sixth says so on its line,
  and the run ends as `loop`. With `alone` in `terms` its writes start none.
  The `CHECK` holds it too.
- The flows migration adds a seventh, `case_breach`: a case whose promise broke is made Urgent,
  its owner told, and a task made for the owner's manager.
- The first migration makes six ready-made flows, switched off, each with a `template`:
  lead and case assignment (they hand records round a team, and refuse to be switched on
  until one is chosen), a reply to a new case (with the email template it sends), the
  escalation of a case left waiting two days, a large-deal alert to the Managers, and a
  task on a stage change.
- Runs are kept 90 days after they end, then deleted by a job; the changes made to a flow are in
  `setup_audit`, and the log shows them for as long.

### webhook

Somewhere outside that a flow tells: an address it calls with JSON. The `teams` kind is
kept for a Teams channel's address, which nothing makes yet: a flow can't post to Teams or
Slack today.

```sql
CREATE TABLE webhook (
  id          INTEGER PRIMARY KEY,
  kind        TEXT NOT NULL,   -- call, teams
  name        TEXT NOT NULL UNIQUE,
  url         TEXT,                       -- call: where to, its scheme and host only. A public address only
  secret      BLOB NOT NULL,              -- sealed. call: the whole address, what its requests are signed with, shown once, and its headers. teams: the channel's whole address
  is_active   INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by  INTEGER REFERENCES _user(id), failing_since TEXT CHECK (failing_since IS strftime('%Y-%m-%dT%H:%M:%SZ', failing_since)),   -- call: when its calls began to fail, with no success since. The outside migration adds it and paused_at, which SQLite writes on this line
  paused_at   TEXT CHECK (paused_at IS strftime('%Y-%m-%dT%H:%M:%SZ', paused_at)),   -- call: when a day of failing paused it; nothing is sent until an Admin starts it again
  headers     TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(headers) AND json_type(headers) = 'array'),   -- call: JSON, the names of the headers it is sent. Their values are sealed in secret and shown nowhere
  CHECK ((kind = 'call') = (url IS NOT NULL))
) STRICT;
```

A flow's step names one by id, so no secret is ever inside a flow's JSON. A Slack channel
needs no row: the step names the channel, and the bot's token is the Slack app's.

A call is a POST of JSON (the flow, the run, the step and the record as stored), with
`X-CRM-Timestamp`, and `X-CRM-Signature`: `sha256=` and the hex of HMAC-SHA256, keyed with
the secret, of the timestamp, a dot and the body. Every connection is checked as it is
made, after the name is resolved: an address that is not public (private, loopback,
link-local, carrier-grade, the documentation and translation ranges, an IPv4 one written as
IPv6) is refused, so a name that resolves to one and a redirect to one are refused alike.
No proxy, three redirects on the same host (a signed delivery never goes to another, which
could replay it), ten seconds and 64 KB of answer at most. The whole address is sealed with
the secret, since many services' addresses are themselves a password: Setup, the audit and the
tools show only its scheme and host. Removing one clears its
secret and keeps the row, so a step that names it fails with a sentence. The secret is
sealed (AES-256-GCM) with the key from `CRM_SEAL_KEY`, a secret the environment gives and
never anything in the data folder, so a copy of the data holds no key beside what it seals.

A Teams row's secret is the channel's whole workflow address, an `https` one under
`.environment.api.powerplatform.com`; removing one empties it and renames the row, so the name
can be used again. A flow's tell step names a Slack channel by its id (`slack`), a Teams row
(`teams`), and with `in_slack` reaches the people it names in Slack too, by their email; with
`once_per` (`hour`, `day`, `week`) Slack is told of one record at most once in that time, one held
back being a line of `slack_alert`. What it sends outside is sent before the step's transaction, as
a call is. Five ready-made flows post to Slack (`slack_won`, `slack_quiet`, `slack_promise`,
`slack_form_lead`, `slack_first_word`) and wait, switched off, for a channel.

### delivery

A flow's call outside, kept with what it sends until the address answers: Setup's log of an
address's calls, and what is tried again by itself.

```sql
CREATE TABLE delivery (
  id           INTEGER PRIMARY KEY,
  webhook_id   INTEGER NOT NULL REFERENCES webhook(id) ON DELETE CASCADE,
  ref          TEXT NOT NULL,                       -- its X-CRM-Delivery, the same on every try: '<run>.<step>'
  flow_run_id  INTEGER REFERENCES flow_run(id) ON DELETE SET NULL,   -- the run whose step made it
  record_id    INTEGER REFERENCES record(id) ON DELETE SET NULL,     -- the record it carries
  about        TEXT NOT NULL DEFAULT '',            -- the flow that sent it, by name, as the log says it
  body         TEXT NOT NULL,                       -- the JSON it sends, the same on every try. Empty once it is sent or given up where it says what an address with headers of its own answered
  state        TEXT NOT NULL CHECK (state IN ('sent', 'waiting', 'held', 'failed')),   -- answered with a success; to be tried again; its address is paused; refused for good or given up
  tries        INTEGER NOT NULL DEFAULT 0,
  status       INTEGER,                             -- the last answer's HTTP status; NULL when none came
  error        TEXT NOT NULL DEFAULT '',            -- the last try's sentence, when it failed
  created_at   TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  tried_at     TEXT CHECK (tried_at IS strftime('%Y-%m-%dT%H:%M:%SZ', tried_at)),
  next_at      TEXT CHECK (next_at IS strftime('%Y-%m-%dT%H:%M:%SZ', next_at))   -- waiting: its next try
, how          TEXT NOT NULL DEFAULT '{}') STRICT;   -- JSON: its method and path, when a step names them
CREATE UNIQUE INDEX delivery_ref ON delivery (ref);
CREATE INDEX delivery_webhook ON delivery (webhook_id, id);
CREATE INDEX delivery_run     ON delivery (flow_run_id) WHERE flow_run_id IS NOT NULL;
CREATE INDEX delivery_record  ON delivery (record_id) WHERE record_id IS NOT NULL;
```

- The first try is made as the step runs, before its transaction, and the row is written by
  its `ref`: a step done again, or a run tried again, is the same delivery. A success is
  `sent`; a timeout, a refusal to connect, a 5xx or a 429 is `waiting`, with a `job`
  (`delivery`, about its id) at `next_at`, and the run goes on; any other answer, a redirect
  to another host or an address no longer public is `failed`, and fails the run as before.
- Waits grow (a minute, 5, 15 and 30 minutes, then an hour, 2, 4 and 8 hours), a
  `Retry-After` longer than the wait is honoured, and a delivery still failing a day after it
  was made is given up, `failed`. Each try is signed afresh with its own timestamp.
- An address whose calls have failed since `failing_since`, a day ago, is paused: what waits
  for it becomes `held`, new calls are held without a try, and its Admins are told on the bell
  (a `failed_job` notice whose body names it). Starting it again sends what was held. Any
  success clears `failing_since`.
- Resend sends one again now, whatever it came to, under the same `ref`. Deliveries `sent` or
  `failed` are trimmed 90 days on with the runs, by `trim_runs`.

### inbound

An address that takes data in: anything outside posts JSON to `/in/<token>`, and each record
it carries is written to `object` as `mapping` says.

```sql
CREATE TABLE inbound (
  id           INTEGER PRIMARY KEY,
  name         TEXT NOT NULL UNIQUE,
  object_id    INTEGER NOT NULL REFERENCES _object(id),
  mode         TEXT NOT NULL CHECK (mode IN ('create', 'update', 'upsert')),   -- always make one; change the one key_field finds; or make one when none is found
  key_field    TEXT NOT NULL DEFAULT '',            -- what finds the record: an email or unique field, 'id' (the CRM's) or 'outside_id' (the sender's, kept in external_ref)
  mapping      TEXT NOT NULL DEFAULT '[]',          -- JSON: [{"field": "email", "from": "data.email"}, {"field": "lead_source", "value": "Zapier"}]
  role         TEXT NOT NULL,                       -- the CRM role whose access it writes with
  token_hash   BLOB NOT NULL UNIQUE,                -- SHA-256 of the address's token, shown once and never kept
  signature    TEXT NOT NULL DEFAULT '',            -- the header its sender signs in; empty: none is checked
  secret       BLOB,                                -- sealed: what the sender signs with, HMAC-SHA256 of the body
  created_at   TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by   INTEGER REFERENCES _user(id),        -- the Admin who made it: the records it makes are theirs unless mapped
  arrived_at   TEXT CHECK (arrived_at IS strftime('%Y-%m-%dT%H:%M:%SZ', arrived_at))
) STRICT;

CREATE TABLE inbound_log (
  id          INTEGER PRIMARY KEY,
  inbound_id  INTEGER NOT NULL REFERENCES inbound(id) ON DELETE CASCADE,
  arrived_at  TEXT NOT NULL CHECK (arrived_at IS strftime('%Y-%m-%dT%H:%M:%SZ', arrived_at)),
  outcome     TEXT NOT NULL CHECK (outcome IN ('made', 'changed', 'refused')),
  record_id   INTEGER REFERENCES record(id) ON DELETE SET NULL,
  said        TEXT NOT NULL DEFAULT '',             -- why it was refused, in plain words
  body        TEXT NOT NULL DEFAULT ''              -- what arrived for this record: its first 4 KB
) STRICT;
CREATE INDEX inbound_log_inbound ON inbound_log (inbound_id, id);
CREATE INDEX inbound_log_record  ON inbound_log (record_id) WHERE record_id IS NOT NULL;
```

- What arrives is a JSON object, a list of up to 100, or a form's fields, 256 KB at most, 120
  posts a minute an address. A signature, when the address checks one, is the hex or base64
  of HMAC-SHA256 of the body, with or without `sha256=`, in the header named; a post that
  fails it is refused before anything is read.
- Each value is read as an import reads one (`12.50` is money, `yes` a checkbox, most ways of
  writing a date), and the record is written through the engine as the machine `Inbound:
  <name>` with the address's role: the object's access, rules, duplicate rules and flows, and
  history `through` it. An item's write and its log line are one transaction; a refused item
  gets its line alone. A log keeps its newest 500 lines.
- `outside_id` is kept in `external_ref` as `inbound:<address>:<id there>`, so the next post
  with that id changes the same record.

### machine_key

A key a machine calls the API with: `/api/v1`, as `Authorization: Bearer crm_…`.

```sql
CREATE TABLE machine_key (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL,                        -- the machine that uses it
  role        TEXT NOT NULL,                        -- the CRM role whose access it has
  hash        BLOB NOT NULL UNIQUE,                 -- SHA-256 of the key, shown once and never kept
  hint        TEXT NOT NULL,                        -- its last four characters, to tell keys apart
  created_at  TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by  INTEGER REFERENCES _user(id),         -- the records it makes are theirs unless named
  used_at     TEXT CHECK (used_at IS strftime('%Y-%m-%dT%H:%M:%SZ', used_at)),   -- noted at most once an hour, so a machine that only reads hardly writes
  revoked_at  TEXT CHECK (revoked_at IS strftime('%Y-%m-%dT%H:%M:%SZ', revoked_at))
) STRICT;
CREATE UNIQUE INDEX machine_key_name ON machine_key (name) WHERE revoked_at IS NULL;
```

A request with a key is that machine, with its role's access and no person's: its writes are
marked in history `through` `API: <name>`. A key opens the record routes, describe, search, the
Recycle Bin and the OpenAPI description, 600 requests a minute and 120 of them changes.

### bond, bond_reader, bond_asked, bond_item, bond_news, linked_app

A record here may be bound to one of a linked app's: another app on the same host that its owner
linked to this one. Each app keeps its own half, and never the other's record: no title, no name,
only its id there and how it stands.

```sql
-- A bond is a record here and one of a linked app's. Each app keeps its own half, and of the other's record only how it stands.
CREATE TABLE bond (
  id          INTEGER PRIMARY KEY,
  object      TEXT NOT NULL,
  record_id   INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  app         TEXT NOT NULL,      -- the linked app, what it calls the record, and its id there
  kind        TEXT NOT NULL,
  ref         INTEGER NOT NULL,
  tone        TEXT NOT NULL,      -- how it last stood there: todo, progress, done, out (done, and where it was meant to go), dropped (over, not done) or same (closed as the same as one that isn't over)
  is_over     INTEGER NOT NULL DEFAULT 0 CHECK (is_over IN (0, 1)),
  moved_at    TEXT NOT NULL CHECK (moved_at IS strftime('%Y-%m-%dT%H:%M:%SZ', moved_at)),   -- since when
  ends        TEXT NOT NULL DEFAULT '[]',   -- JSON: each time it was over, and how: [{"at", "tone"}]
  gone_at     TEXT CHECK (gone_at IS strftime('%Y-%m-%dT%H:%M:%SZ', gone_at)),   -- parted there, or deleted
  called      TEXT,               -- what it was called there, once it is deleted: for its last readers
  created_at  TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by  INTEGER REFERENCES _user(id),
  UNIQUE (record_id, app, kind, ref)
) STRICT;
CREATE INDEX bond_there ON bond (app, kind, ref);
CREATE INDEX bond_created_by ON bond (created_by);

-- Whom the other app said may read which, asked as them, and until when that stands. Of what is gone it is what it last said.
CREATE TABLE bond_reader (
  bond_id  INTEGER NOT NULL REFERENCES bond(id) ON DELETE CASCADE,
  user_id  INTEGER NOT NULL REFERENCES _user(id),
  PRIMARY KEY (bond_id, user_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX bond_reader_user ON bond_reader (user_id);
CREATE TABLE bond_asked (
  user_id   INTEGER NOT NULL REFERENCES _user(id),
  app       TEXT NOT NULL,
  until_at  TEXT NOT NULL CHECK (until_at IS strftime('%Y-%m-%dT%H:%M:%SZ', until_at)),
  PRIMARY KEY (user_id, app)
) STRICT, WITHOUT ROWID;

-- Which notes came from a linked app, and what they were said on there; with no app, one said here that went there too.
CREATE TABLE bond_item (
  item_id    INTEGER NOT NULL REFERENCES item(id) ON DELETE CASCADE,
  record_id  INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  app        TEXT,
  kind       TEXT,
  ref        INTEGER,
  PRIMARY KEY (item_id, record_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX bond_item_record ON bond_item (record_id);

-- The apps there have been links to, by a number of ours, for what is given to one.
CREATE TABLE linked_app (
  id    INTEGER PRIMARY KEY,
  slug  TEXT NOT NULL UNIQUE,
  name  TEXT NOT NULL
) STRICT;

-- What a linked app is still to be told, in order. It outlives the record it is of.
CREATE TABLE bond_news (
  id          INTEGER PRIMARY KEY,
  app         TEXT NOT NULL,
  object      TEXT NOT NULL,
  about       INTEGER NOT NULL,              -- the record here, and what it is bound to there
  kind        TEXT NOT NULL,
  ref         INTEGER NOT NULL,
  did         TEXT NOT NULL,                 -- changed, parted, gone, became, said, or a word of the app's own
  words       TEXT NOT NULL DEFAULT '',      -- said: a note's, in Markdown. gone: what it was called
  by_name     TEXT NOT NULL DEFAULT '',      -- said, parted: whose doing
  became      INTEGER,                       -- became: the record it was merged into
  cause       TEXT NOT NULL DEFAULT '',      -- what set it off, if a linked app's call did
  created_at  TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at))
, tries       INTEGER NOT NULL DEFAULT 0, wait_until TEXT CHECK (wait_until IS strftime('%Y-%m-%dT%H:%M:%SZ', wait_until))) STRICT;   -- how often it was refused, and until when it waits
CREATE INDEX bond_news_app ON bond_news (app, id);
CREATE INDEX bond_news_of ON bond_news (app, kind, ref, id);
CREATE UNIQUE INDEX bond_news_changed ON bond_news (app, about, kind, ref) WHERE did = 'changed';

-- Whatever deletes a record outright, whoever holds the other half of its bonds is told.
CREATE TRIGGER bond_deleted AFTER DELETE ON bond WHEN OLD.gone_at IS NULL BEGIN
  INSERT INTO bond_news (app, object, about, kind, ref, did, created_at) VALUES (OLD.app, OLD.object, OLD.record_id, OLD.kind, OLD.ref, 'gone', strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));
  INSERT INTO job (kind, about, run_at) VALUES ('bond_news', OLD.app, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (kind, about) DO UPDATE SET lease_ends_at = NULL, run_at = iif(progress ->> 'shut' > 0, run_at, min(run_at, excluded.run_at));
END;
```

- **Who sees what is the other app's to say.** A record's page asks it live, as the person, for each
  record bound; one that isn't answered is shown as hidden, once, never how many. A field that counts
  them (an object says one with `define.Bound`) counts, in the query builder's own SQL, only those in
  `bond_reader` for its reader, and nothing once `until_at` is past: five minutes after the app last
  answered as them. So a list, an order, a filter, a report, an export and an agent all count the
  same, and a flow, a key and a scheduled export, being nobody, count none. An open app asks every few
  minutes, about what isn't over yet or ended in the last 90 days; the readers of the rest go each night.
- **Who hears of it, too.** That something was bound or parted is live news to whoever reads the
  record here. That the other record moved on is so only to its readers in `bond_reader`.
- **How it ended.** `tone` tells what was really done from what was only closed: `done`, `out` once it
  is where it was meant to go, and `dropped`, over without being done. `support_case.fix` says the
  furthest from done of a case's issues, by `bond_reader` as the count does, and `ends` when each ended.
- **History holds ids alone.** Binding and parting are lines of `field_history`, `event` `bond`: `old_value`
  is the app, the kind and the id, and `new_value` `made`, `bound`, `parted`, `gone` or `back`. The id is
  never given out; the page's own live question names each line, and each note in `bond_item`, to who may read it there.
- **What crosses goes in order.** A write that touches a bound record leaves a row in `bond_news`,
  and a job tells the other app, as this app with nobody there: how the record stands (`changed`), that
  it is parted or deleted (`gone`, which a trigger sees to however the record goes), merged into
  another (`became`), or words written for the app they name (`said`), which arrive as a note. Several
  changes not told yet are one. An app that doesn't answer, or isn't linked just then, is told later: for
  30 days. What it answers and refuses waits by itself (`wait_until`), with only what came after it of the
  same two records, is tried three times more and then dropped.
- Only a person's own press makes a bond, and both apps must let them. News of one that isn't known
  is answered so, and the teller marks its half `gone_at`; an app that says it knows no such bonds, as an
  older version does, changes nothing by it. A bond that is gone counts nowhere, and is
  deleted after 30 days; those who could read the record there are told that it is gone.
- `cause` is what set the news off, where a linked app's own call did: it goes along on the call, so
  two apps that set each other off are stopped.

### card_watch, card_news

What a page's address shows wherever somebody pasted it is its card, worked out for whoever looks each time and kept nowhere.
Another app that shows a record asks once to hear of it, as somebody who may read it, and is then told each time it moves on.

```sql
-- The records a linked app shows its people, each by the address it was first given.
CREATE TABLE card_watch (
  app        TEXT NOT NULL,
  record_id  INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  address    TEXT NOT NULL,
  PRIMARY KEY (app, record_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX card_watch_record ON card_watch (record_id);

-- What such an app is still to be told of them: that something happened, where to read of it, and by whom. Never a word of it.
CREATE TABLE card_news (
  id          INTEGER PRIMARY KEY,
  app         TEXT NOT NULL,
  address     TEXT NOT NULL,
  did         TEXT NOT NULL,                 -- moved, changed, said, done or gone
  line        INTEGER NOT NULL DEFAULT 0,    -- the line of history it left, or the note; 0 for neither
  by_id       INTEGER REFERENCES _user(id),
  cause       TEXT NOT NULL DEFAULT '',      -- what set it off, if a linked app's call did
  created_at  TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  tries       INTEGER NOT NULL DEFAULT 0,    -- how often it was refused, and until when it waits
  wait_until  TEXT CHECK (wait_until IS strftime('%Y-%m-%dT%H:%M:%SZ', wait_until))
) STRICT;
CREATE INDEX card_news_app ON card_news (app, id);
CREATE INDEX card_news_by ON card_news (by_id);
CREATE UNIQUE INDEX card_news_changed ON card_news (app, address) WHERE did = 'changed' AND line = 0;

-- Whatever deletes a record outright, whoever shows it is told.
CREATE TRIGGER card_watch_deleted AFTER DELETE ON card_watch WHEN NOT EXISTS (SELECT 1 FROM record WHERE id = OLD.record_id) BEGIN
  INSERT INTO card_news (app, address, did, created_at) VALUES (OLD.app, OLD.address, 'gone', strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));
  INSERT INTO job (kind, about, run_at) VALUES ('card_news', OLD.app, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (kind, about) DO UPDATE SET lease_ends_at = NULL, run_at = iif(progress ->> 'shut' > 0, run_at, min(run_at, excluded.run_at));
END;
```

- **One row a record and an app**, however many of its pages show it. `address` is how that app knows the record, and stays when a
  key changes.
- **No words cross.** The app is told where, one word of what happened, which line of history or note to ask for, and whose
  doing it was. Each of its readers asks for the card again, and is answered as they may see it. Of a note kept to some it hears nothing.
- `card_news` goes many at a time, as this app with nobody there. A call that is refused waits by itself (`wait_until`), and
  what isn't taken in 30 days is dropped. A record deleted outright takes its rows with it, and the app hears that it is `gone`.

### notice_carrier

```sql
-- For whom a linked app rings: what is new here for them reaches them by it, and no letter of theirs leaves once it says it has it.
CREATE TABLE notice_carrier (
  user_id  INTEGER NOT NULL REFERENCES _user(id),
  app      TEXT NOT NULL,
  PRIMARY KEY (user_id, app)
) STRICT, WITHOUT ROWID;
```

- That app says so itself, and says it again each time it was rung: that marks what they have not read as `notification.carried_at`. Until then a
  letter of theirs waits two minutes in `outbox`, and leaves after them as if there were no such app.
- A row for an app that is linked no more counts for nothing.

### chat_seen

Each signed request Slack sends to `/slack`, by its signature, for ten minutes: a request whose
signature is here already is a replay and is refused. Rows older than ten minutes are deleted
as each new one comes. The work a request asks is a `job` of kind `slack`, its request kept
sealed in `payload`; an event is one job by its unfurl id, whatever Slack retries.

```sql
CREATE TABLE chat_seen (
  signature  TEXT PRIMARY KEY,        -- Slack's X-Slack-Signature, which covers the timestamp and the whole body
  seen_at    TEXT NOT NULL CHECK (seen_at IS strftime('%Y-%m-%dT%H:%M:%SZ', seen_at))
) STRICT, WITHOUT ROWID;
CREATE INDEX chat_seen_at ON chat_seen (seen_at);
```

Slack's and Zoom's secrets are their `integration` row's: Slack's bot token and signing secret
sealed together, Zoom's client secret (its account id in `tenant`); Zoom's hour-long token is
kept sealed in its `connection.token`. Disconnecting either empties them. A Zoom meeting the
CRM made for an event is the `external_ref` `zoom:meeting:<id>`, which a `zoom_event` job (about
the meeting's id) keeps in line with the event: moved and renamed with it, and deleted at Zoom when
the event goes to the bin, the ref and the event's link then gone too. A finished meeting kept is an
`item` of kind `meeting` with `ref` `zoom:<uuid>`, each who came a `participant` with their
`seconds`, placed on its event (`source`) and on the leads and contacts who came.

Slack's app id at Slack, which a Test finds (or the Admin pastes), is its `integration.client_id`;
Google's project, from the client file, is its `tenant`: each makes the guide's links go straight
to the app's own pages there.

Zoom hosts a person's meetings as the user in the company's Zoom account with their address. A
person whose address isn't one (a gmail.com sign-in on a one-user account, say) is linked by an
Admin to one of the account's users: their meetings are made for that user, and that user's
finished meetings are read as theirs. Two people may share one Zoom user, whose finished meetings
are then read once, as the first one's.

```sql
CREATE TABLE zoom_host (
  user_id    INTEGER PRIMARY KEY REFERENCES _user(id),
  zoom_email TEXT NOT NULL CHECK (zoom_email = lower(zoom_email) AND zoom_email LIKE '%_@_%'),   -- the Zoom user, by the address Zoom lists them at
  linked_by  INTEGER REFERENCES _user(id),
  linked_at  TEXT NOT NULL CHECK (linked_at IS strftime('%Y-%m-%dT%H:%M:%SZ', linked_at))
) STRICT;
CREATE INDEX zoom_host_linked_by ON zoom_host (linked_by) WHERE linked_by IS NOT NULL;
```

### approval

```sql
CREATE TABLE approval (
  id                INTEGER PRIMARY KEY,
  record_id         INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  flow_run_id       INTEGER REFERENCES flow_run(id) ON DELETE SET NULL,   -- the run that waits on it
  requested_by      INTEGER REFERENCES _user(id),
  approver_id       INTEGER REFERENCES _user(id),   -- a person, or
  approver_team_id  INTEGER REFERENCES _group(id),     -- anyone in a team, or
  approver_role     TEXT,                           -- anyone who holds a role ('manager') and may read the record
  state             TEXT NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'approved', 'rejected', 'withdrawn')),
  request           TEXT NOT NULL DEFAULT '',       -- what is asked
  answer            TEXT NOT NULL DEFAULT '',       -- the approver's comment
  requested_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (requested_at IS strftime('%Y-%m-%dT%H:%M:%SZ', requested_at)),
  decided_at        TEXT CHECK (decided_at IS strftime('%Y-%m-%dT%H:%M:%SZ', decided_at)),
  decided_by        INTEGER REFERENCES _user(id)
, held TEXT, kind TEXT, round INTEGER) STRICT;   -- JSON: the change an Ask holds, as it was sent ({"stage_id": 6}), made as requested_by when approved; NULL when the record was already changed or made. The held_change migration adds it, so its line starts with a comma
-- kind: what an app's own step asked for, of several people at once, a round; NULL: a flow asked
CREATE INDEX approval_record ON approval (record_id);
CREATE UNIQUE INDEX approval_pending ON approval (record_id, coalesce(kind, ''), coalesce(round, 0), iif(kind IS NULL, 0, approver_id)) WHERE state = 'pending';
CREATE INDEX approval_flow_run ON approval (flow_run_id) WHERE flow_run_id IS NOT NULL;
CREATE INDEX approval_waiting ON approval (approver_id) WHERE state = 'pending';
```

While a record has a pending approval the engine refuses edits to it with a sentence:
`approval_pending` is the test, and makes two pending at once impossible. The refusal is in
the one place every change, deletion, merge and conversion finds the record it changes, so
no way of writing passes it, a flow's included. With one person in the CRM, that person is
the approver of their own request.

The approver, anyone in the team asked, or an Admin (so none waits on someone gone)
answers: `approved` or `rejected` with a comment. The answer is an `approval` line in
`field_history` (`old_value` the answer, `new_value` the comment), the asker (`requested_by`,
whose change started the run) is told on the bell, and the run is queued again to go on
down the steps for that answer. `approval_waiting` is the approver's list on Home.

## Service

### support_case

The Case object. `case` is a keyword, so the table is `support_case`; everywhere a person
or a tool looks it is Case, and columns that point at it are `case_id`.

```sql
CREATE TABLE support_case (
  id                   INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  number               TEXT NOT NULL,          -- auto_number '{00000000}'; the name field
  subject              TEXT,                   -- text
  description          TEXT,                   -- long_text
  stage_id             INTEGER NOT NULL REFERENCES stage(id),   -- stage ('Status'); tracked always
  priority             TEXT,                   -- picklist: Low, Normal, High, Urgent
  type                 TEXT,                   -- picklist: Question, Problem, Incident, Task
  origin               TEXT,                   -- picklist: Email, Web, Phone, Chat
  reason               TEXT,                   -- picklist
  contact_id           INTEGER REFERENCES person(id) ON DELETE SET NULL,         -- lookup: contact
  account_id           INTEGER REFERENCES account(id) ON DELETE SET NULL,        -- lookup: account
  parent_id            INTEGER REFERENCES support_case(id) ON DELETE SET NULL,   -- lookup: case
  merged_into_id       INTEGER REFERENCES support_case(id) ON DELETE SET NULL,   -- lookup: case; read only
  conversation_id      INTEGER NOT NULL REFERENCES conversation(id),             -- internal: its one conversation
  mailbox_id           INTEGER REFERENCES mailbox(id),                           -- internal: the address it came in on, and replies go out from
  sla_policy_id        INTEGER REFERENCES sla_policy(id) ON DELETE SET NULL,     -- internal: the policy that fits it
  sla_due_at           TEXT CHECK (sla_due_at IS strftime('%Y-%m-%dT%H:%M:%SZ', sla_due_at)),   -- datetime; read only: the soonest of its running timers
  customer_replied_at  TEXT CHECK (customer_replied_at IS strftime('%Y-%m-%dT%H:%M:%SZ', customer_replied_at)),   -- datetime; read only: the customer's last message
  agent_replied_at     TEXT CHECK (agent_replied_at IS strftime('%Y-%m-%dT%H:%M:%SZ', agent_replied_at)),   -- datetime; read only: our last public reply
  first_replied_at     TEXT CHECK (first_replied_at IS strftime('%Y-%m-%dT%H:%M:%SZ', first_replied_at)),   -- datetime; read only
  solved_at            TEXT CHECK (solved_at IS strftime('%Y-%m-%dT%H:%M:%SZ', solved_at)),   -- datetime; read only ('ClosedDate')
  closed_at            TEXT CHECK (closed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', closed_at)),   -- datetime; read only
  supplied_email       TEXT,                   -- email: the address a customer gave on a form (Web Email)
  supplied_name        TEXT,                   -- text: the name they gave there (Web Name)
  first_reply_minutes  INTEGER,                -- number; read only: business minutes from when it came in to our first reply
  solve_minutes        INTEGER,                -- number; read only: business minutes from when it came in to when it was solved
  breached_at          TEXT CHECK (breached_at IS strftime('%Y-%m-%dT%H:%M:%SZ', breached_at)),   -- datetime; read only: when one of its promises first ran out
  satisfaction         TEXT,                   -- picklist: Good, Bad; read only: what the customer pressed when asked how we did
  business_hours_id    INTEGER REFERENCES business_hours(id) ON DELETE SET NULL,   -- lookup: business_hours; the hours its promises count
  is_hours_chosen      INTEGER NOT NULL DEFAULT 0 CHECK (is_hours_chosen IN (0, 1)),   -- internal: someone chose its hours, so another team leaves them
  split_from_id        INTEGER REFERENCES support_case(id) ON DELETE SET NULL,   -- lookup: case; read only: the case it was split from
  escalated_by_id      INTEGER REFERENCES _user(id),   -- lookup: user; read only: who linked it to an issue last, while it is linked
  fix                  TEXT) STRICT;           -- picklist: open, done, out, dropped; read only, and always empty: worked out for each reader from `bond`
CREATE UNIQUE INDEX support_case_number       ON support_case (number);
CREATE UNIQUE INDEX support_case_conversation ON support_case (conversation_id);
CREATE INDEX support_case_stage   ON support_case (stage_id);
CREATE INDEX support_case_contact ON support_case (contact_id) WHERE contact_id IS NOT NULL;
CREATE INDEX support_case_account ON support_case (account_id) WHERE account_id IS NOT NULL;
CREATE INDEX support_case_parent  ON support_case (parent_id) WHERE parent_id IS NOT NULL;
CREATE INDEX support_case_merged  ON support_case (merged_into_id) WHERE merged_into_id IS NOT NULL;
CREATE INDEX support_case_policy  ON support_case (sla_policy_id) WHERE sla_policy_id IS NOT NULL;
CREATE INDEX support_case_due     ON support_case (sla_due_at) WHERE sla_due_at IS NOT NULL;
CREATE INDEX support_case_breached ON support_case (breached_at) WHERE breached_at IS NOT NULL;
CREATE INDEX support_case_hours   ON support_case (business_hours_id) WHERE business_hours_id IS NOT NULL;
CREATE INDEX support_case_split   ON support_case (split_from_id) WHERE split_from_id IS NOT NULL;
CREATE INDEX support_case_escalated ON support_case (escalated_by_id) WHERE escalated_by_id IS NOT NULL;
CREATE TRIGGER support_case_gone AFTER DELETE ON support_case BEGIN DELETE FROM record WHERE id = OLD.id; END;
```

- Its status is its stage: New, Open, Pending, On hold, Solved, Closed in the pipeline the
  migration makes, and whatever an admin's own pipelines call them, each with one of those
  six as its `category`.
- It is with a team, a person, or both (`record.owner_team_id`, `owner_id`). Mail to a
  support mailbox makes a case that is with that mailbox's team and nobody; taking it sets
  the person and keeps the team. A mailbox whose `give_out` is set gives each such case out at
  once, in turn (`turn_id` is who had the last) or to whoever has fewest open, as a form's
  team does, or leaves it waiting in the team's queue (`case_wait.mailbox_id`). "Unassigned in my teams" is `record_team` with no owner. A
  support mailbox with no team, as in a CRM of one person, gives its cases to whoever
  connected it.
- Every case has a conversation from the moment it is made, by mail, by form or by hand,
  and that conversation is never deleted or folded into another while the case is there.
  Merging two cases keeps both: the one merged gets `merged_into_id` and a closed stage, and
  its conversation is also linked to the one that stays (`reason = 'case'`).
- `support_case_due` is the "soonest to breach" view and what the tick reads.
- `supplied_email` and `supplied_name` are what a customer typed on a web form (Salesforce's
  Web Email and Web Name). The form's case is then finished by the engine: its sender becomes
  or matches a contact, and what they wrote is the conversation's first item, of kind `form`.
- **What a customer reaches.** Every mail to a case's customer carries a link to their page,
  `/help/requests/<case id>-<signature>`, and a rating mail `/help/rate/<csat id>-<signature>`.
  The signature is the first 128 bits of HMAC-SHA256 of the purpose and the id, keyed with a
  key worked out from `CRM_SEAL_KEY`; nothing is stored for it, a link for one
  case or rating is no link for another, and it is compared in constant time. A request link
  stops working 30 days after its case closed, a rating link 30 days after it was asked. The
  page reads only items with `is_public = 1` that are not notes; a note is written with
  `is_public = 0` whatever is asked.
- **Threading mail in.** A message joins the case of the item whose `ref` is its In-Reply-To
  or one of its References, then of the number in a `[#00001042]` marker in its subject, and
  only if its sender is already on that case (its contact's address, or a participant of its
  conversation); otherwise it is a new case. A case that was merged is followed to the one it
  was merged into; a Closed one gets a new case with `parent_id` set to it.
- **Splitting a case.** A second problem a customer raises on an open case becomes a case of its
  own: the messages of theirs picked move, item and files, into the new case's conversation, so a
  later mail answering one of them threads there by its `ref`, and each case's page reads only
  its own. The case's first message is never taken: picked, it is copied (without its `ref`, so
  mail answering it stays where it is). The new case has the same contact and account and
  `split_from_id`, a lookup apart from `parent_id`: a split is where a case came from, not a
  hierarchy a team builds, and the ready-made reply to a new case reads it to leave a split out
  while it still answers a follow-up. Its first-reply and solve clocks are set back to when the
  first message it took came in; the case it left has its next reply worked out again from what
  is left of the customer's. `split_item` keeps what the split took:

```sql
CREATE TABLE split_item (
  item_id     INTEGER NOT NULL REFERENCES item(id) ON DELETE CASCADE,          -- a message the split moved, or the copy of the first
  case_id     INTEGER NOT NULL REFERENCES support_case(id) ON DELETE CASCADE,  -- the case it was split from, which keeps a line where a moved one stood
  to_case_id  INTEGER NOT NULL REFERENCES support_case(id) ON DELETE CASCADE,  -- the case the split made
  is_copy     INTEGER NOT NULL DEFAULT 0 CHECK (is_copy IN (0, 1)),
  PRIMARY KEY (item_id, to_case_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX split_item_case ON split_item (case_id);
CREATE INDEX split_item_to   ON split_item (to_case_id);
```

- A moved message keeps its id, so the line `Moved to #532` on the case it left stands where it
  did, in order. Undo, while nothing but what the split brought is on the new case, moves each
  back, and deletes the new case, its conversation and its row in the history of the other,
  for good: a split undone a moment later leaves nothing behind.

### sla_policy, sla_timer

```sql
CREATE TABLE sla_policy (
  id                   INTEGER PRIMARY KEY,
  name                 TEXT NOT NULL UNIQUE,
  position             INTEGER NOT NULL DEFAULT 0,   -- a case takes the first policy that fits it
  criteria             TEXT NOT NULL DEFAULT '',     -- a formula over the case: Priority = "Urgent" AND Account.Tier__c = "Gold". Empty: every case
  first_reply_minutes  INTEGER,                      -- first reply within
  next_reply_minutes   INTEGER,                      -- each later reply within, counted from the customer's message
  resolution_minutes   INTEGER,                      -- solved within
  warning_minutes      INTEGER NOT NULL DEFAULT 30,  -- warn this long before a breach
  business_hours_id    INTEGER REFERENCES business_hours(id) ON DELETE SET NULL,   -- the hours it counts; NULL: the case's own
  is_active            INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1))
, is_all_day           INTEGER NOT NULL DEFAULT 0 CHECK (is_all_day IN (0, 1))) STRICT;   -- 1: its clocks run every hour of every day

CREATE TABLE sla_timer (
  id                 INTEGER PRIMARY KEY,
  case_id            INTEGER NOT NULL REFERENCES support_case(id) ON DELETE CASCADE,
  metric             TEXT NOT NULL CHECK (metric IN ('first_reply', 'next_reply', 'resolution')),
  sla_policy_id      INTEGER REFERENCES sla_policy(id) ON DELETE SET NULL,
  target_minutes     INTEGER NOT NULL,
  started_at         TEXT NOT NULL CHECK (started_at IS strftime('%Y-%m-%dT%H:%M:%SZ', started_at)),
  used_minutes       INTEGER NOT NULL DEFAULT 0,   -- minutes that counted before its last pause
  running_since_at   TEXT CHECK (running_since_at IS strftime('%Y-%m-%dT%H:%M:%SZ', running_since_at)),   -- NULL: paused (Pending, On hold) or finished
  due_at             TEXT CHECK (due_at IS strftime('%Y-%m-%dT%H:%M:%SZ', due_at)),   -- when it breaches if nothing changes; NULL while paused or finished
  met_at             TEXT CHECK (met_at IS strftime('%Y-%m-%dT%H:%M:%SZ', met_at)),   -- finished: the reply went, the case was solved
  warned_at          TEXT CHECK (warned_at IS strftime('%Y-%m-%dT%H:%M:%SZ', warned_at)),   -- the tick sent the warning
  breached_at        TEXT CHECK (breached_at IS strftime('%Y-%m-%dT%H:%M:%SZ', breached_at))   -- when it ran out: set by the tick, or as it stops if it ran out first
) STRICT;
CREATE INDEX sla_timer_case ON sla_timer (case_id);
CREATE UNIQUE INDEX sla_timer_running ON sla_timer (case_id, metric) WHERE met_at IS NULL;
CREATE INDEX sla_timer_due ON sla_timer (due_at) WHERE due_at IS NOT NULL AND met_at IS NULL;
CREATE INDEX sla_timer_policy ON sla_timer (sla_policy_id) WHERE sla_policy_id IS NOT NULL;
```

- **A late tick never shows a wrong time.** `due_at` is not a countdown kept by the tick.
  It is written at the moment something happens to the case (it is made, it changes stage,
  a reply goes) and says when the clock runs out if nothing else happens, counted in the
  policy's business hours. Whether a case has breached is `due_at < now`, asked when it is
  read. The tick's only part is to send the warning and the breach once each (`warned_at`,
  `breached_at`, and `notification_once` behind them).
- **Pausing.** Entering a `pending` or `on_hold` stage adds the minutes that counted since
  `running_since_at` to `used_minutes` and clears `running_since_at` and `due_at`. Leaving
  it sets `running_since_at` to now and `due_at` to now plus `target_minutes - used_minutes`
  of the policy's business time.
- **One unfinished timer of a kind** on a case (`sla_timer_running`). First reply and
  resolution have one row each for the case's life; next reply starts a new row at each
  message from the customer and finishes it at our answer, so a case has as many of those as
  it had turns.
- `support_case.sla_due_at` is the smallest `due_at` of the case's unfinished timers, kept
  with them, so a list of cases sorts by it without a join.
- **What the desk writes for its reports**, each in the transaction of the event:
  `support_case.breached_at` is the earliest `breached_at` of its timers, set when the tick
  sends a breach or when a clock that ran out stops (a reply, a solution, a pause), so a reply
  a minute late is a breach whether or not the tick came first. `first_reply_minutes` is
  written with our first public reply by an agent (an automatic answer is not one) and
  `solve_minutes` whenever `solved_at` is: the business time from when the case was made, in
  the hours its promise counts (all day for a promise that runs all day; the case's own hours
  where no promise fits), Pending and On hold included. A case opened again loses
  `solved_at` and `solve_minutes` until it is solved again.
- If business hours or holidays change, a job works every unfinished timer that counts in
  them out again from `started_at` and the case's stage history.

### business_hours, business_hours_interval, holiday

```sql
CREATE TABLE business_hours (
  id         INTEGER PRIMARY KEY,
  name       TEXT NOT NULL UNIQUE,
  time_zone  TEXT NOT NULL                  -- IANA
, is_booking INTEGER NOT NULL DEFAULT 0 CHECK (is_booking IN (0, 1))) STRICT;   -- 1: a booking page's own, never a schedule

CREATE TABLE business_hours_interval (
  business_hours_id  INTEGER NOT NULL REFERENCES business_hours(id) ON DELETE CASCADE,
  weekday            INTEGER NOT NULL CHECK (weekday BETWEEN 0 AND 6),   -- 0 is Sunday
  from_minute        INTEGER NOT NULL CHECK (from_minute BETWEEN 0 AND 1439),   -- minutes after midnight
  to_minute          INTEGER NOT NULL CHECK (to_minute BETWEEN 1 AND 1440),
  PRIMARY KEY (business_hours_id, weekday, from_minute),
  CHECK (to_minute > from_minute)
) STRICT, WITHOUT ROWID;

CREATE TABLE holiday (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL,
  start_date  TEXT NOT NULL CHECK (start_date IS date(start_date)),
  end_date    TEXT NOT NULL CHECK (end_date IS date(end_date)),
  CHECK (end_date >= start_date)
) STRICT;

CREATE TABLE holiday_hours (               -- the schedules that keep a holiday
  holiday_id         INTEGER NOT NULL REFERENCES holiday(id) ON DELETE CASCADE,
  business_hours_id  INTEGER NOT NULL REFERENCES business_hours(id) ON DELETE CASCADE,
  PRIMARY KEY (holiday_id, business_hours_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX holiday_hours_schedule ON holiday_hours (business_hours_id);

CREATE TABLE team_hours (                  -- the schedule a team's cases count in
  team_id            INTEGER PRIMARY KEY REFERENCES _group(id),
  business_hours_id  INTEGER NOT NULL REFERENCES business_hours(id) ON DELETE CASCADE
) STRICT;
CREATE INDEX team_hours_schedule ON team_hours (business_hours_id);
```

- **A schedule** is a row of `business_hours` that is no booking page's own: a name, a time
  zone, a week of intervals and the holidays it keeps. `company.business_hours_id` is the
  default, which is never removed while it is one. A holiday is typed once and kept by as many
  schedules as `holiday_hours` says.
- **Which hours a clock counts.** A response time with `is_all_day` counts every hour; one
  that names a schedule counts that one; any other counts the case's own,
  `support_case.business_hours_id`. A case takes its team's schedule (`team_hours`), else the
  default, when it is made and when it is handed to another team, unless someone (a person, a
  flow, an import) chose its hours (`is_hours_chosen`); choosing none gives it its team's
  again. A case with none counts in the default.
- A change to a case's hours works its clocks out again as it is saved. A change to a
  schedule's week, zone or holidays works out again, a slice at a time, the clocks that count
  in it and no others. Removing a schedule moves the cases that count in it to the default,
  and a response time that named it counts the case's hours.
### skill_type, skill, user_skill, routing_rule, case_skill, case_wait

Routing: what Zendesk calls skills-based and omnichannel routing and Salesforce Omni-Channel's
skills and capacity. A skill is one value of a kind (Language: English, Spanish; Product: Combi
ovens); a person holds some; a case needs some, given by routing rules, by hand or by a flow.
Wherever a case is given out in turn (a flow's Assign, a form's team), only people of the team
who are here, may work cases they own, hold every skill it needs and are under their most open
cases at once are in the turn. With nobody, the case waits in the team's queue, saying why, and
the tick gives it out as soon as someone can take it.

```sql
CREATE TABLE skill_type (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL UNIQUE,         -- Language, Product
  position    INTEGER NOT NULL DEFAULT 0,
  is_active   INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),   -- retired: its skills are given no more
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at))
) STRICT;

CREATE TABLE skill (
  id             INTEGER PRIMARY KEY,
  skill_type_id  INTEGER NOT NULL REFERENCES skill_type(id),
  name           TEXT NOT NULL,             -- Spanish
  position       INTEGER NOT NULL DEFAULT 0,
  is_active      INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),   -- retired: kept where it stands, given no more
  created_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  UNIQUE (skill_type_id, name)
) STRICT;

CREATE TABLE user_skill (                 -- who holds a skill
  user_id   INTEGER NOT NULL REFERENCES _user(id),
  skill_id  INTEGER NOT NULL REFERENCES skill(id),
  PRIMARY KEY (user_id, skill_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX user_skill_skill ON user_skill (skill_id, user_id);

CREATE TABLE routing_rule (               -- when a case meets its criteria, it needs these skills
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL UNIQUE,
  criteria    TEXT NOT NULL,              -- a formula over the case, as a flow's If is
  skills      TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(skills) AND json_type(skills) = 'array'),   -- JSON: [{"skill": 3}, {"skill": 5, "minutes": 30}]: required, or wanted only for so many minutes
  position    INTEGER NOT NULL DEFAULT 0,
  is_active   INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by  INTEGER REFERENCES _user(id),
  updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at))
) STRICT;

CREATE TABLE case_skill (                 -- what a case needs of whoever takes it
  case_id   INTEGER NOT NULL REFERENCES support_case(id) ON DELETE CASCADE,
  skill_id  INTEGER NOT NULL REFERENCES skill(id),
  rule_id   INTEGER REFERENCES routing_rule(id) ON DELETE SET NULL,   -- the rule that gave it; NULL: a person or a flow
  drop_at   TEXT CHECK (drop_at IS strftime('%Y-%m-%dT%H:%M:%SZ', drop_at)),   -- optional: dropped then, while nobody has the case; NULL: required
  PRIMARY KEY (case_id, skill_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX case_skill_skill ON case_skill (skill_id);
CREATE INDEX case_skill_rule  ON case_skill (rule_id) WHERE rule_id IS NOT NULL;
CREATE INDEX case_skill_drop  ON case_skill (drop_at) WHERE drop_at IS NOT NULL;

CREATE TABLE case_wait (                  -- a case routing could give nobody yet, in its team's queue
  case_id   INTEGER PRIMARY KEY REFERENCES support_case(id) ON DELETE CASCADE,
  team_id   INTEGER NOT NULL REFERENCES _group(id),
  how       TEXT NOT NULL DEFAULT 'turn' CHECK (how IN ('turn', 'fewest')),   -- in turn, or to whoever has fewest open
  flow_id   INTEGER REFERENCES flow(id) ON DELETE SET NULL,   -- whose turns it keeps: the flow that gave it out, or
  form_id   INTEGER REFERENCES form(id) ON DELETE SET NULL,   -- the form whose team it went to, or
  mailbox_id INTEGER REFERENCES mailbox(id) ON DELETE SET NULL,   -- the support mailbox that gives its cases out
  reason    TEXT NOT NULL CHECK (reason IN ('skills', 'full', 'away', 'nobody')),   -- nobody here has its skills; all who do are full; all are away; nobody works cases
  lacking   TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(lacking) AND json_type(lacking) = 'array'),   -- JSON: the skills nobody here holds, for "Waits for Spanish"
  since_at  TEXT NOT NULL CHECK (since_at IS strftime('%Y-%m-%dT%H:%M:%SZ', since_at))
) STRICT;
CREATE INDEX case_wait_flow ON case_wait (flow_id) WHERE flow_id IS NOT NULL;
CREATE INDEX case_wait_form ON case_wait (form_id) WHERE form_id IS NOT NULL;
CREATE INDEX case_wait_mailbox ON case_wait (mailbox_id) WHERE mailbox_id IS NOT NULL;
CREATE INDEX case_wait_since ON case_wait (since_at);
```

- A skill and a kind are retired, never deleted, so a case and a person keep what they were
  given; a retired skill is offered nowhere and given by no rule.
- Rules are read when a case is made and when a field one of them reads changes (a field of the
  contact or account it reads counts as the case's lookup to it): a rule that now holds gives its
  skills, and one that no longer holds takes back the skills it gave. A skill given by hand or by a
  flow (`rule_id` NULL) stays until a person takes it off.
- An optional skill's `drop_at` is when it was given and its minutes; the tick drops it then from a
  case nobody has, and routing tries again without it.
- A person's open cases are those they own that are neither Solved nor Closed, Pending and On hold
  among them, which is what All open counts.
- A `case_wait` row goes when the case is given to someone (by the tick, Take, or by hand), is
  with another team, or is solved or closed.

### macro, csat

```sql
CREATE TABLE macro (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL,
  user_id     INTEGER REFERENCES _user(id), -- one person's, or
  team_id     INTEGER REFERENCES _group(id),-- one team's; both NULL: everyone's
  actions     TEXT NOT NULL DEFAULT '[]',   -- JSON, in order: insert text (with merge fields), set fields, tag, assign
  is_active   INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at)),
  CHECK (user_id IS NULL OR team_id IS NULL)
) STRICT;

CREATE TABLE csat (                      -- a customer's answer to "how did we do?", asked when a case is solved
  id           INTEGER PRIMARY KEY,
  case_id      INTEGER NOT NULL REFERENCES support_case(id) ON DELETE CASCADE,
  person_id    INTEGER REFERENCES person(id) ON DELETE SET NULL,
  asked_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (asked_at IS strftime('%Y-%m-%dT%H:%M:%SZ', asked_at)),
  score        INTEGER CHECK (score BETWEEN 1 AND 5),   -- 5 is Good and 1 is Bad, where only those two are asked. NULL: asked, not answered
  reason       TEXT,                                    -- why it was low, where they picked one
  remark       TEXT NOT NULL DEFAULT '',
  answered_at  TEXT CHECK (answered_at IS strftime('%Y-%m-%dT%H:%M:%SZ', answered_at))
) STRICT;
CREATE INDEX csat_case   ON csat (case_id);
CREATE INDEX csat_person ON csat (person_id) WHERE person_id IS NOT NULL;
```

The mail's Good and Bad links carry the row's id, signed. An answer is taken once: the
engine writes `score` only `WHERE answered_at IS NULL`, and copies the words pressed, Good or
Bad, to `support_case.satisfaction`. A case solved again after reopening asks again, in a new row.
The score is a number so that a five-point rating from another system comes across whole.

### article, article_version

Knowledge. An article is a record, so it has an owner, list views, search and the bin.

```sql
CREATE TABLE article (
  id                    INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  title                 TEXT NOT NULL,       -- text; the name field
  slug                  TEXT NOT NULL,       -- text: its address under /help
  category              TEXT,                -- picklist: the help center's sections
  body                  TEXT,                -- rich_text: the draft
  visibility            TEXT NOT NULL DEFAULT 'internal' CHECK (visibility IN ('internal', 'public')),   -- picklist
  published_version_id  INTEGER REFERENCES article_version(id) ON DELETE SET NULL,    -- internal: what readers see; NULL: a draft
  published_at          TEXT CHECK (published_at IS strftime('%Y-%m-%dT%H:%M:%SZ', published_at)),   -- datetime; read only
  helpful               INTEGER NOT NULL DEFAULT 0,   -- number; read only: "Was this helpful?" Yes
  unhelpful             INTEGER NOT NULL DEFAULT 0    -- number; read only: No
) STRICT;
CREATE UNIQUE INDEX article_slug ON article (slug);
CREATE INDEX article_published ON article (published_version_id) WHERE published_version_id IS NOT NULL;
CREATE TRIGGER article_gone AFTER DELETE ON article BEGIN DELETE FROM record WHERE id = OLD.id; END;

CREATE TABLE article_version (
  id          INTEGER PRIMARY KEY,
  article_id  INTEGER NOT NULL REFERENCES article(id) ON DELETE CASCADE,
  number      INTEGER NOT NULL,
  title       TEXT NOT NULL,
  body        TEXT NOT NULL,
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by  INTEGER REFERENCES _user(id),
  UNIQUE (article_id, number)
) STRICT;
```

Publishing copies the draft into a new version and points `published_version_id` at it. The
help center at `/help` serves only versions that are pointed at, of articles that are
`public` and not in the bin, so a draft never shows, and editing a published article changes
nothing readers see until it is published again. Its categories are the values of the
`category` picklist, in their order.

### escalated

A case is escalated to the linked app that keeps issues (`projects`): the issue is made there as
the person, with what they may do there, and a `bond` links the two. What goes along is the
subject, what the customer wrote as a quotation, and the priority there that is nearest; the
account's name doesn't, and whoever may read the case sees it by the link. A case merged into
another hands its issues on.

```sql
-- Where a team's cases last went when they were escalated, for its next one to start with.
CREATE TABLE escalated (
  team_id  INTEGER PRIMARY KEY REFERENCES _group(id),
  project  TEXT NOT NULL,   -- by its key in the app that keeps the issues
  type     TEXT NOT NULL    -- and the type of issue, by its name there
) STRICT;
```

An issue that moves on, or that a release brings out, sets off the flows that start on it
(`issue_moved`, `issue_released`), which are told of no word of it. What is written there for
support arrives as an internal note, by whoever wrote it and the app's name, and its owner is told.

## Reports

```sql
CREATE TABLE folder (                    -- a heading saved things are listed under
  id    INTEGER PRIMARY KEY,
  kind  TEXT NOT NULL,   -- report, dashboard, email_template
  name  TEXT NOT NULL,
  UNIQUE (kind, name)
) STRICT;

CREATE TABLE report (
  id                INTEGER PRIMARY KEY,
  name              TEXT NOT NULL,
  folder_id         INTEGER REFERENCES folder(id) ON DELETE SET NULL,
  user_id           INTEGER REFERENCES _user(id),       -- who made it
  object_id         INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,
  related_field_id  INTEGER REFERENCES _field(id) ON DELETE SET NULL,  -- the lookup that joins one related object: on this object (up) or on the other (down)
  definition        TEXT NOT NULL DEFAULT '{}',         -- JSON: columns, filters, up to two row groupings and one column grouping, summaries, the chart
  template          TEXT UNIQUE,                        -- a ready-made report's own name: 'pipeline_by_stage', 'cases_by_status', ..
  created_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  updated_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at))
) STRICT;

CREATE TABLE report_schedule (
  id          INTEGER PRIMARY KEY,
  report_id   INTEGER NOT NULL REFERENCES report(id) ON DELETE CASCADE,
  user_id     INTEGER NOT NULL REFERENCES _user(id),   -- who asked: it is run as them, and holds only what they may read
  cron        TEXT NOT NULL,                        -- five fields, in the company's time zone
  recipients  TEXT NOT NULL DEFAULT '[]',           -- JSON: _user ids
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at))
) STRICT;

CREATE TABLE dashboard (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL,
  folder_id   INTEGER REFERENCES folder(id) ON DELETE SET NULL,
  user_id     INTEGER REFERENCES _user(id),
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at))
, template TEXT, is_start INTEGER NOT NULL DEFAULT 0 CHECK (is_start IN (0, 1)), period TEXT NOT NULL DEFAULT 'this_quarter') STRICT;
-- template: a ready-made dashboard's own name, 'sales' or 'support'; is_start: the one everyone
-- starts with; period: the one it opens with, '' where each tile keeps its own
CREATE UNIQUE INDEX dashboard_template ON dashboard (template) WHERE template IS NOT NULL;
CREATE UNIQUE INDEX dashboard_start ON dashboard (is_start) WHERE is_start = 1;

CREATE TABLE dashboard_tile (
  id            INTEGER PRIMARY KEY,
  dashboard_id  INTEGER NOT NULL REFERENCES dashboard(id) ON DELETE CASCADE,
  kind          TEXT NOT NULL DEFAULT 'report',   -- the gadget it holds
  report_id     INTEGER REFERENCES report(id) ON DELETE CASCADE,   -- NULL: another gadget, or a report asked in its settings
  settings      TEXT NOT NULL DEFAULT '{}',       -- JSON: what the gadget was told
  title         TEXT NOT NULL DEFAULT '',
  chart         TEXT NOT NULL DEFAULT '{}',       -- JSON: where it differs from the report's own
  position      INTEGER NOT NULL DEFAULT 0,
  width         INTEGER NOT NULL DEFAULT 1 CHECK (width BETWEEN 1 AND 4),
  height        INTEGER NOT NULL DEFAULT 1 CHECK (height BETWEEN 1 AND 4)
) STRICT;
CREATE INDEX report_schedule_report ON report_schedule (report_id);
CREATE INDEX dashboard_tile_dashboard ON dashboard_tile (dashboard_id, position);
CREATE INDEX dashboard_tile_report ON dashboard_tile (report_id);

CREATE TABLE share (                     -- whom a saved thing is shared with, beside its owner
  kind      TEXT NOT NULL,               -- report, dashboard, view
  thing     INTEGER NOT NULL,            -- its row: a trigger on its table takes this when it goes
  audience  TEXT NOT NULL,               -- everyone, user, team
  whom      TEXT NOT NULL DEFAULT '',    -- which of them; '' for everyone
  can_edit  INTEGER NOT NULL DEFAULT 0 CHECK (can_edit IN (0, 1)),
  PRIMARY KEY (kind, thing, audience, whom)
) STRICT, WITHOUT ROWID;

CREATE TABLE star (                      -- what a person keeps first in their lists
  user_id  INTEGER NOT NULL REFERENCES _user(id),
  kind     TEXT NOT NULL,
  thing    INTEGER NOT NULL,
  PRIMARY KEY (user_id, kind, thing)
) STRICT, WITHOUT ROWID;
```

A report, a dashboard or a list view is its owner's (`user_id`), who shares it (`share`). One
that came with the CRM is everyone's to open. An Admin opens and changes whatever is shared
with anyone, or whose owner is gone; what a person keeps to themselves stays theirs. A row's
number is given out again once it is gone, so the engine puts a trigger, `<table>_unshared`, on
each such table at start, which takes its `share` and `star` rows with it.

A report is a saved question for the query builder, so it obeys the reader's access like any
list, and has no SQL of its own. `definition` is the question as it is asked (`engine.Report`):
`object`; `with`, the one related object (`account_id`: the record a lookup points at;
`opportunity.account_id`: the records that point here, a row for each; `history`: each stay
in a stage, from `field_history`); `columns`; `filters`, as a list view's; `scope` (all, mine,
my_teams); `rows`, up to two `{field, by}`, and `across`, one (a day is cut by day, week,
month, quarter, year or age); `values`, each `{fn, field}` with fn count, sum, avg, min, max
or share, and with `since` the time from that day to the field's; `sort`; `chart` and
`running`; and `date`, the field a dashboard's period is put on. Fields are named, not
numbered, so a report whose field was removed says which when it is run. `related_field_id`
is the lookup `with` names, for whoever asks which reports a field is in. A report the CRM works
out itself has its `kind`, its `inputs` and, where it takes a stretch of time, `during`. A field of
several values grouped by counts a record under each, and the totals count it once.

The ready-made reports and the two ready-made dashboards are put in place at each start from
the code (`readymade.go`), by `template`: a report as it is written there, a dashboard only
where there is none yet, since once made it is its company's to arrange.

A schedule is a job (`report_send`, about the schedule's id): come due, each recipient is told
in the bell (`notification.report_id`, once a sending) and a mail to them waits in `outbox`
with purpose `report`, holding the figures as that person may see them. A dashboard is a grid of tiles, each a report or another
gadget with what it was told; whose records it shows, and another period, are the viewer's, not stored. Nothing a report shows is kept: there are no summary tables.
An admin who marks a field "filtered often" (`_field.is_indexed`) gives it an index, and
that is the whole of tuning. A report whose field has been removed is kept and shown as
broken, with the field's name, never deleted with it.

## Outreach

### email_template

```sql
CREATE TABLE email_template (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL,
  folder_id   INTEGER REFERENCES folder(id) ON DELETE SET NULL,
  user_id     INTEGER REFERENCES _user(id),
  object_id   INTEGER REFERENCES _object(id) ON DELETE SET NULL,   -- whose fields its merge fields come from
  subject     TEXT NOT NULL DEFAULT '',
  body        TEXT NOT NULL DEFAULT '',    -- simple formatted text with merge fields: {{Contact.FirstName}}
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at))
) STRICT;
```

Used by the composer (`template_id` of `/api/mail/draft` and `/send`), a flow's mail step,
a sequence's mail steps and a case's saved replies (a `template` step inserts its words): one
home for words written to be sent. A template a sequence or a flow sends can't be removed.
A folder shares it; with none it is its maker's own.

### form, form_submission

A form on an open page that makes a lead or a case.

```sql
CREATE TABLE form (
  id            INTEGER PRIMARY KEY,
  name          TEXT NOT NULL,
  slug          TEXT NOT NULL UNIQUE,        -- /forms/<slug>
  object_id     INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,   -- lead or case
  fields        TEXT NOT NULL DEFAULT '[]',  -- JSON: [{"field": <_field.id>, "label": .., "required": true}]
  consent_text  TEXT NOT NULL DEFAULT '',    -- a line with a tick box, where wanted
  thanks_text   TEXT NOT NULL DEFAULT '',
  campaign_id   INTEGER REFERENCES campaign(id) ON DELETE SET NULL,   -- whoever submits it joins this campaign
  is_active     INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  updated_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at))
, owner_id INTEGER REFERENCES _user(id) ON DELETE SET NULL, owner_team_id INTEGER REFERENCES _group(id) ON DELETE SET NULL, turn_id INTEGER REFERENCES _user(id) ON DELETE SET NULL) STRICT;   -- who gets what it makes: a person, or a team in turn (turn_id had the last). The form_owner migration adds them, so their line starts with a comma
CREATE INDEX form_owner      ON form (owner_id) WHERE owner_id IS NOT NULL;
CREATE INDEX form_owner_team ON form (owner_team_id) WHERE owner_team_id IS NOT NULL;
CREATE INDEX form_turn       ON form (turn_id) WHERE turn_id IS NOT NULL;

CREATE TABLE form_submission (
  id            INTEGER PRIMARY KEY,
  form_id       INTEGER NOT NULL REFERENCES form(id) ON DELETE CASCADE,
  record_id     INTEGER REFERENCES record(id) ON DELETE SET NULL,   -- the lead or case it made or matched
  answers       TEXT NOT NULL,               -- JSON, as sent
  consent_text  TEXT,                        -- the consent line as it read when ticked; NULL: none was shown or it was not ticked
  submitted_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (submitted_at IS strftime('%Y-%m-%dT%H:%M:%SZ', submitted_at))
) STRICT;
CREATE INDEX form_submission_form   ON form_submission (form_id);
CREATE INDEX form_submission_record ON form_submission (record_id) WHERE record_id IS NOT NULL;
```

A submission is kept because it is the proof of what someone agreed to and when. The
sender's address is never stored: what limits a sender to ten an hour is held in memory, by a
hash of it. A form is switched off, never deleted, so its submissions stay. A submission
whose email is an open record's matches that record and makes none; what was sent is checked
as if it made one, so the sender is told the same either way. A lead made by a form whose
sender is already a contact has `contact_id` set to them. What a form makes goes to its owner,
a person, or the next of a team in turn; a form saved naming neither goes to whoever saved it,
so a web lead is never unowned.

### sequence, sequence_step, enrolment, enrolment_step

One-to-one follow-up from a person's own mailbox: steps of mail and tasks, with waits.

```sql
CREATE TABLE sequence (
  id           INTEGER PRIMARY KEY,
  name         TEXT NOT NULL UNIQUE,
  user_id      INTEGER REFERENCES _user(id),    -- who made it
  send_days    TEXT NOT NULL DEFAULT '12345' CHECK (send_days NOT GLOB '*[^0-6]*'),   -- the weekdays it may send on; 0 is Sunday
  from_minute  INTEGER NOT NULL DEFAULT 480 CHECK (from_minute BETWEEN 0 AND 1439),   -- sending hours, in the sender's time zone
  to_minute    INTEGER NOT NULL DEFAULT 1020 CHECK (to_minute BETWEEN 1 AND 1440),
  is_active    INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at))
) STRICT;

CREATE TABLE sequence_step (
  id                 INTEGER PRIMARY KEY,
  sequence_id        INTEGER NOT NULL REFERENCES sequence(id) ON DELETE CASCADE,
  position           INTEGER NOT NULL,
  kind               TEXT NOT NULL CHECK (kind IN ('mail', 'task')),
  wait_days          INTEGER NOT NULL DEFAULT 0 CHECK (wait_days >= 0),   -- after the step before
  email_template_id  INTEGER REFERENCES email_template(id) ON DELETE SET NULL,   -- mail
  is_reply           INTEGER NOT NULL DEFAULT 1 CHECK (is_reply IN (0, 1)),      -- mail: in the thread of the step before
  task_subject       TEXT,                                                       -- task
  task_type          TEXT,                                                       -- task: its Type, Call for a call to make
  UNIQUE (sequence_id, position)
) STRICT;

CREATE TABLE enrolment (
  id               INTEGER PRIMARY KEY,
  sequence_id      INTEGER NOT NULL REFERENCES sequence(id) ON DELETE CASCADE,
  person_id        INTEGER NOT NULL REFERENCES person(id) ON DELETE CASCADE,
  user_id          INTEGER NOT NULL REFERENCES _user(id),       -- who enrolled them; mail goes from their mailbox
  mailbox_id       INTEGER REFERENCES mailbox(id),
  conversation_id  INTEGER REFERENCES conversation(id) ON DELETE SET NULL,   -- the thread its mail is in
  state            TEXT NOT NULL DEFAULT 'active' CHECK (state IN ('active', 'finished', 'stopped')),
  stop_reason      TEXT CHECK (stop_reason IN ('replied', 'bounced', 'booked', 'unsubscribed', 'by_hand', 'support_mailbox')),
  next_step_id     INTEGER REFERENCES sequence_step(id) ON DELETE SET NULL,
  next_at          TEXT CHECK (next_at IS strftime('%Y-%m-%dT%H:%M:%SZ', next_at)),   -- when the next step is due
  enrolled_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (enrolled_at IS strftime('%Y-%m-%dT%H:%M:%SZ', enrolled_at)),
  ended_at         TEXT CHECK (ended_at IS strftime('%Y-%m-%dT%H:%M:%SZ', ended_at))
) STRICT;
CREATE UNIQUE INDEX enrolment_active ON enrolment (sequence_id, person_id) WHERE state = 'active';
CREATE INDEX enrolment_sequence     ON enrolment (sequence_id);
CREATE INDEX enrolment_person       ON enrolment (person_id);
CREATE INDEX enrolment_conversation ON enrolment (conversation_id) WHERE conversation_id IS NOT NULL;
CREATE INDEX enrolment_next_step    ON enrolment (next_step_id) WHERE next_step_id IS NOT NULL;
CREATE INDEX enrolment_due          ON enrolment (next_at) WHERE state = 'active';
CREATE INDEX enrolment_mailbox      ON enrolment (mailbox_id) WHERE mailbox_id IS NOT NULL;

CREATE TABLE enrolment_step (            -- what was done for one person at one step
  enrolment_id      INTEGER NOT NULL REFERENCES enrolment(id) ON DELETE CASCADE,
  sequence_step_id  INTEGER NOT NULL REFERENCES sequence_step(id) ON DELETE CASCADE,
  done_at           TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (done_at IS strftime('%Y-%m-%dT%H:%M:%SZ', done_at)),
  item_id           INTEGER REFERENCES item(id) ON DELETE SET NULL,   -- the mail sent
  task_id           INTEGER REFERENCES task(id) ON DELETE SET NULL,   -- or the task made
  outcome           TEXT CHECK (outcome IN ('replied', 'booked')),    -- what this step's mail led to
  PRIMARY KEY (enrolment_id, sequence_step_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX enrolment_step_step ON enrolment_step (sequence_step_id);
CREATE INDEX enrolment_step_item ON enrolment_step (item_id) WHERE item_id IS NOT NULL;
CREATE INDEX enrolment_step_task ON enrolment_step (task_id) WHERE task_id IS NOT NULL;
```

`sequence_step.task_type` (null for a mail step or a task of no kind) arrived in
`063_sequence_task_type.sql`: the task's Type a task step makes, `Call` for a call to make. A
step's report counts mail as sent once its outbox row went, never while it waits, so a stop,
which takes back only what waits, never lowers it.

- `enrolment_active`: a person is in a sequence at most once at a time.
- A reply on `conversation_id`, a bounce, a meeting booked or an unsubscribe stops it, with
  the reason; the step whose mail was answered gets `outcome`, which is the report per step
  (sent, replied, booked) with no tracking pixel and no rewritten link.
- An address a person's sequences send from that becomes a support mailbox stops them
  (`support_mailbox`, which arrived in `082_sequence_stopped.sql`), those whose last mail still
  waits among them, and what they had waiting in `outbox` is taken back. A support mailbox never
  sends a sequence's mail, so one that becomes a person's own has none to stop.
- The daily number a mailbox may send is counted from its `outbox` rows of purpose
  `sequence` made since the enroller's midnight, against `mailbox.daily_limit` or the
  company's; a mailbox's sequence mail goes two minutes apart at least.
- An unsubscribe link (or its one-click `List-Unsubscribe-Post`) sets
  `person.has_opted_out_of_email` and stops every sequence the person is in. Whoever has it
  set is sent no automatic mail: no enrolment takes them, a sequence step stops instead, a
  flow's mail step is skipped and its run says why, a rating is not asked by mail, a flow's
  reply on a case is kept on the case only, and the outbox itself refuses a flow's,
  a sequence's or a rating's row to them. Mail a person writes at the composer still goes,
  and the draft names them (`opted_out`). A booking's own mail, which they asked for, goes.
- A delivery report (RFC 3464: `multipart/report; report-type=delivery-status`) read from a
  connected mailbox marks the message it names (its `text/rfc822-headers` part's Message-ID)
  `bounced`, sets `person.email_bounced_at` for each `Final-Recipient` whose `Action` is
  `failed`, and stops their sequences. It is never a case, held mail or an item.

### booking_page

```sql
CREATE TABLE booking_page (
  id                 INTEGER PRIMARY KEY,
  slug               TEXT NOT NULL UNIQUE,     -- /book/<slug>
  name               TEXT NOT NULL,
  user_id            INTEGER REFERENCES _user(id),     -- a person's page, or
  team_id            INTEGER REFERENCES _group(id),    -- a team's, its members taken in turn
  minutes            TEXT NOT NULL DEFAULT '[30]',  -- JSON: the lengths offered
  business_hours_id  INTEGER REFERENCES business_hours(id) ON DELETE SET NULL,   -- when it offers times; NULL: the company's
  gap_minutes        INTEGER NOT NULL DEFAULT 0,    -- kept free before and after
  notice_minutes     INTEGER NOT NULL DEFAULT 240,  -- the soonest a time is offered
  days_ahead         INTEGER NOT NULL DEFAULT 30,
  questions          TEXT NOT NULL DEFAULT '[]',    -- JSON
  meeting            TEXT NOT NULL DEFAULT 'none' CHECK (meeting IN ('none', 'meet', 'teams', 'zoom')),
  last_user_id       INTEGER REFERENCES _user(id),     -- a team's page: who took the last one
  is_active          INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  created_at         TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  about              TEXT NOT NULL DEFAULT '',      -- what to expect, as the stranger reads it
  place              TEXT NOT NULL DEFAULT '',      -- where it happens, when in person: the event's location
  CHECK ((user_id IS NULL) <> (team_id IS NULL))
) STRICT;
```

`about` and `place` arrived in `055_booking_about.sql`. A booking is an `event` with
`booking_page_id` set, its `location` the page's place, a lead made or matched, and mail in the
outbox. The links to move or cancel carry the event's id, signed. With one person and no
teams, every page is that person's.

### playbook, prospect

Prospecting by the company's own AI agent (`072_prospecting.sql`): the CRM has no model of its
own. The playbook is what every rep's agent writes from. An Admin writes it in Setup, in use at
once; an agent drafts it (from the company's site and the CRM's won deals), and it waits until
an Admin approves it. The one in use is the newest approved; at most one draft waits, and a new
one takes its place.

```sql
CREATE TABLE playbook (
  id               INTEGER PRIMARY KEY,
  sells            TEXT NOT NULL DEFAULT '',    -- what the company sells
  buyers           TEXT NOT NULL DEFAULT '',    -- who it sells to
  problems         TEXT NOT NULL DEFAULT '',    -- the problems it solves
  proof            TEXT NOT NULL DEFAULT '',    -- proof points the mail may name
  tone             TEXT NOT NULL DEFAULT '',    -- how the mail sounds
  never            TEXT NOT NULL DEFAULT '',    -- what the mail never says or promises
  sources          TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(sources)),   -- JSON: the pages an agent's draft came from
  written_by       INTEGER REFERENCES _user(id),
  written_through  TEXT,                        -- the AI connection that drafted it; NULL: an Admin at a screen
  written_at       TEXT NOT NULL CHECK (written_at IS strftime('%Y-%m-%dT%H:%M:%SZ', written_at)),
  approved_by      INTEGER REFERENCES _user(id),
  approved_at      TEXT CHECK (approved_at IS strftime('%Y-%m-%dT%H:%M:%SZ', approved_at))   -- NULL: a draft waiting for an Admin
) STRICT;
CREATE UNIQUE INDEX playbook_waiting ON playbook (coalesce(approved_at, '')) WHERE approved_at IS NULL;
```

A prospect is one person a rep's agent works: being researched, a draft waiting for the rep,
sent, discarded, or skipped with why; what it found, the pages it read, and the mail it wrote,
from the rep's mailbox, alone, as their answer in a thread (`reply_to_id`), or as the first step
of a sequence. That last holds an [enrolment](#sequence-sequence_step-enrolment-enrolment_step)
`active` with no mailbox and no `next_at`, so nothing of it runs: sending the draft gives it the
rep's mailbox and makes it due, and its first mail is the draft's words, not its template's;
discarding the draft deletes it, never having started. A reply, an unsubscribe or a booking
stops it as any other, and a draft whose held sequence stopped cannot be sent.

```sql
CREATE TABLE prospect (
  id            INTEGER PRIMARY KEY,
  person_id     INTEGER NOT NULL REFERENCES person(id) ON DELETE CASCADE,
  user_id       INTEGER NOT NULL REFERENCES _user(id),   -- the rep: whose agent works them, whose mailbox sends
  state         TEXT NOT NULL DEFAULT 'researching' CHECK (state IN ('researching', 'waiting', 'sent', 'discarded', 'skipped')),
  cue           TEXT CHECK (cue IN ('waiting', 'form', 'booked', 'quote', 'replied', 'stalled', 'new_at_account', 'untouched', 'quiet')),   -- why now, as the queue gave it
  why           TEXT NOT NULL DEFAULT '',     -- the agent's line: why now and why this mail; or why it skipped them
  found         TEXT NOT NULL DEFAULT '',     -- what it found about the company and their role
  sources       TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(sources)),   -- JSON: the pages it read
  subject       TEXT NOT NULL DEFAULT '',
  body          TEXT NOT NULL DEFAULT '',
  language      TEXT NOT NULL DEFAULT 'en',   -- the language the mail is written in
  reply_to_id   INTEGER REFERENCES item(id) ON DELETE SET NULL,
  enrolment_id  INTEGER REFERENCES enrolment(id) ON DELETE SET NULL,
  through       TEXT,                         -- the AI connection it came through
  created_at    TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  updated_at    TEXT NOT NULL CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at)),
  decided_at    TEXT CHECK (decided_at IS strftime('%Y-%m-%dT%H:%M:%SZ', decided_at))   -- sent, discarded or skipped
) STRICT;
CREATE UNIQUE INDEX prospect_open ON prospect (person_id) WHERE state IN ('researching', 'waiting');
CREATE INDEX prospect_person    ON prospect (person_id, created_at);
CREATE INDEX prospect_user      ON prospect (user_id, updated_at);
CREATE INDEX prospect_reply_to  ON prospect (reply_to_id) WHERE reply_to_id IS NOT NULL;
CREATE INDEX prospect_enrolment ON prospect (enrolment_id) WHERE enrolment_id IS NOT NULL;
```

- `prospect_open`: one draft at a time for a person, whoever's agent writes it.
- **The queue** is a rep's own leads and contacts, read through the builder, that have an
  address, are not opted out, not marked Do Not Call and not bounced, open leads, in no sequence
  and with no prospect in the last 30 days; and that have a cue (their message last in a mail
  thread of the last 14 days, a form in the last 30, a booking, a quote first opened, a mail of
  theirs, a deal of theirs past its stage's stall days, new at an account with an open deal),
  or no mail, call or meeting ever, or none in 30 days. In the cues' order, by score within one.
  A cue that names a deal, a quote or a booking names only one the reader may read.
- **Replied** is not a state kept: a sent prospect whose person wrote after it went, or whose
  held sequence a reply stopped, reads as replied.
- One note on the person, Prospecting, says what was found, why now (or why skipped) and the
  pages read, through the agent.

## Import

Every way in (a bundle, a spreadsheet, a pull from Salesforce, HubSpot or Zendesk, and the
sample data) is one road: rows are staged as they were, mapped, loaded as jobs, and checked.

```sql
CREATE TABLE import_run (
  id              INTEGER PRIMARY KEY,
  kind            TEXT NOT NULL,   -- bundle, spreadsheet, salesforce, hubspot, zendesk, sample
  source          TEXT NOT NULL,              -- where from, as its keys start: 'salesforce:00D5g0000012345'. A second run of the same source finds the first's records
  connection_id   INTEGER REFERENCES connection(id),
  state           TEXT NOT NULL DEFAULT 'receiving' CHECK (state IN ('receiving', 'mapping', 'ready', 'loading', 'checking', 'done', 'failed', 'undone')),
  is_dry_run      INTEGER NOT NULL DEFAULT 0 CHECK (is_dry_run IN (0, 1)),       -- everything but the writes
  has_flows_on    INTEGER NOT NULL DEFAULT 0 CHECK (has_flows_on IN (0, 1)),     -- flows and notices run for what it loads
  manifest        TEXT NOT NULL DEFAULT '{}', -- JSON: the source's objects, fields, picklists, pipelines, users, counts
  received_bytes  INTEGER NOT NULL DEFAULT 0, -- of an upload sent in pieces, which can carry on
  summary         TEXT NOT NULL DEFAULT '{}', -- JSON: the check, and its one line at the top
  error           TEXT NOT NULL DEFAULT '',
  started_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (started_at IS strftime('%Y-%m-%dT%H:%M:%SZ', started_at)),
  started_by      INTEGER REFERENCES _user(id),
  finished_at     TEXT CHECK (finished_at IS strftime('%Y-%m-%dT%H:%M:%SZ', finished_at))
, file_name TEXT NOT NULL DEFAULT '', total_bytes INTEGER NOT NULL DEFAULT 0, since_at TEXT CHECK (since_at IS strftime('%Y-%m-%dT%H:%M:%SZ', since_at)), waiting TEXT NOT NULL DEFAULT '') STRICT;   -- what the upload is called and how large it will be; a pull's time it asks for changes since, and why it waits: migrations add them, so the line starts with a comma

CREATE TABLE import_mapping (            -- how a source's objects, fields, values, stages and owners map, kept for its next run
  source      TEXT PRIMARY KEY,
  mapping     TEXT NOT NULL DEFAULT '{}',
  updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at)),
  updated_by  INTEGER REFERENCES _user(id)
) STRICT, WITHOUT ROWID;

CREATE TABLE source_owner (              -- a person or a team of the system the data came from: an owner, an author
  id          INTEGER PRIMARY KEY,
  source      TEXT NOT NULL,
  source_id   TEXT NOT NULL,
  kind        TEXT NOT NULL DEFAULT 'user' CHECK (kind IN ('user', 'team')),
  name        TEXT NOT NULL DEFAULT '',
  email       TEXT NOT NULL DEFAULT '',
  user_id     INTEGER REFERENCES _user(id),     -- the person here, once there is one
  team_id     INTEGER REFERENCES _group(id),    -- or the team
  matched_at  TEXT CHECK (matched_at IS strftime('%Y-%m-%dT%H:%M:%SZ', matched_at)),
  UNIQUE (source, source_id)
) STRICT;

CREATE TABLE pending_user (              -- a record's lookup to a person or a team who is not here yet
  record_id        INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  field_id         INTEGER NOT NULL REFERENCES _field(id) ON DELETE CASCADE,       -- owner_id, owner_team_id, created_by, or a custom lookup to a user
  source_owner_id  INTEGER NOT NULL REFERENCES source_owner(id) ON DELETE CASCADE, -- who it will be
  PRIMARY KEY (record_id, field_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX pending_user_source ON pending_user (source_owner_id, field_id);
CREATE INDEX pending_user_field  ON pending_user (field_id);

CREATE TABLE import_made (               -- what a run made that is no record: an item from an activity, a file
  id             INTEGER PRIMARY KEY,
  import_run_id  INTEGER NOT NULL REFERENCES import_run(id) ON DELETE CASCADE,
  item_id        INTEGER REFERENCES item(id) ON DELETE CASCADE,
  file_id        INTEGER REFERENCES file(id) ON DELETE CASCADE,
  CHECK ((item_id IS NULL) <> (file_id IS NULL))
) STRICT;
CREATE INDEX import_made_run  ON import_made (import_run_id);
CREATE INDEX import_made_item ON import_made (item_id) WHERE item_id IS NOT NULL;
CREATE INDEX import_made_file ON import_made (file_id) WHERE file_id IS NOT NULL;

CREATE TABLE import_pull (               -- a pull from another system: where each object got to there, so a pull carries on
  import_run_id  INTEGER NOT NULL REFERENCES import_run(id) ON DELETE CASCADE,
  step           INTEGER NOT NULL,       -- the order objects are pulled in
  object         TEXT NOT NULL,          -- the object there: 'Account', 'tickets'
  position       TEXT NOT NULL DEFAULT '',   -- where it got to: a Bulk job and its locator, a cursor, an address of the next page
  fetched        INTEGER NOT NULL DEFAULT 0, -- staged so far
  total          INTEGER,                -- what the system says it has; NULL: it doesn't say
  is_done        INTEGER NOT NULL DEFAULT 0 CHECK (is_done IN (0, 1)),
  PRIMARY KEY (import_run_id, step)
) STRICT, WITHOUT ROWID;

CREATE TABLE import_match (              -- an account a second system brings, and the one here a person said it is, or isn't
  import_run_id  INTEGER NOT NULL REFERENCES import_run(id) ON DELETE CASCADE,
  source_object  TEXT NOT NULL,
  source_ref     TEXT NOT NULL,           -- its id there
  record_id      INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  is_same        INTEGER NOT NULL CHECK (is_same IN (0, 1)),
  PRIMARY KEY (import_run_id, source_object, source_ref)
) STRICT, WITHOUT ROWID;
CREATE INDEX import_match_record ON import_match (record_id);

CREATE TABLE import_changed (            -- a record that was here before a move, and what a row of the move changed in it: Undo puts it back, the newest first
  id             INTEGER PRIMARY KEY,
  import_run_id  INTEGER NOT NULL REFERENCES import_run(id) ON DELETE CASCADE,
  record_id      INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  ref            TEXT NOT NULL,           -- the row's key in external_ref
  had_ref        INTEGER NOT NULL DEFAULT 0 CHECK (had_ref IN (0, 1)),   -- the key was there before the move: Undo puts its hash back, else removes it
  ref_hash       TEXT,                    -- the key's content_hash before the move
  was            TEXT NOT NULL,           -- JSON: each field the row changed, as it was
  now            TEXT NOT NULL,           -- JSON: the same fields as the row left them
  UNIQUE (import_run_id, ref)
) STRICT;
CREATE INDEX import_changed_record ON import_changed (record_id);
CREATE TABLE import_set (                -- a row of Setup a move made, as it was then: its undo takes it away while nobody has changed it
  id             INTEGER PRIMARY KEY,
  import_run_id  INTEGER NOT NULL REFERENCES import_run(id) ON DELETE CASCADE,
  tbl            TEXT NOT NULL,
  made           INTEGER NOT NULL,       -- the row's id
  was            TEXT CHECK (json_valid(was))
) STRICT;
```

- **A pull** (Salesforce, HubSpot, Zendesk; `MOVING.md`) is a run whose `connection_id` names
  the connection holding the pasted key, sealed. The job `import_pull` describes everything
  there into `manifest`, then stages each object a page at a time, keeping `import_pull.position`
  after each page is staged: cut off, it starts again at that page, and a page staged twice
  changes nothing. A rate limit sets the job's next time, never a held connection. A run with
  `since_at` asks only for what changed there since. Marking the move finished, or forgetting
  its last run, sets the connection's `token` to NULL; a pull of it never runs again.
- **Two systems into one**: a yes in `import_match` keeps the second system's key in
  `external_ref` on the record here with `content_hash` starting `same:`, and `import_run_id`
  NULL, so the run fills only what that record lacks, its cases land on it, and Undo leaves it.

Staging is a file of its own for each run, `$LLOCAL_DATA/files/import/<run id>.db`, with one
table. It is not in the CRM's file: a staged import of 200,000 records is hundreds of
megabytes written once and thrown away, and in the main file that would hold the one writer
through the load, swell the write-ahead log and leave the space behind. Removing staging is
deleting the file.

```sql import
CREATE TABLE import_row (                -- one row per record of the source, as it was there
  id             INTEGER PRIMARY KEY,
  source_object  TEXT NOT NULL,          -- 'Account', 'ticket'
  source_id      TEXT NOT NULL,
  content        TEXT NOT NULL,          -- JSON: its fields and the ids it points at
  state          TEXT NOT NULL DEFAULT 'staged' CHECK (state IN ('staged', 'made', 'updated', 'unchanged', 'merged', 'skipped', 'refused')),
  note           TEXT NOT NULL DEFAULT '',   -- why it was merged, skipped or refused
  record_id      INTEGER,                -- what it became, in the CRM's file
  is_waiting     INTEGER NOT NULL DEFAULT 0 CHECK (is_waiting IN (0, 1)),   -- a lookup the first pass could not fill yet: the second fills it
  empty_lookups  INTEGER NOT NULL DEFAULT 0,   -- lookups left empty: what they point at did not come across
  changed        TEXT NOT NULL DEFAULT '',   -- JSON: what it changed in a record that was here before, each field as it was and as it is
  wants          TEXT NOT NULL DEFAULT '',   -- JSON: of a refused row, each field its refusal names and the value the row has for it
  lacks          TEXT NOT NULL DEFAULT '[]', -- JSON: what of a row that comes stays empty, a sentence each
  stays          TEXT NOT NULL DEFAULT '',   -- JSON: of a later pull's row, the fields changed here since, which are left as they are
  turn           INTEGER NOT NULL DEFAULT 0,   -- how many of its own kind it is under: those above come in first
  seat           INTEGER,                -- its place in its object's own order, where the source says it another way than the file's
  UNIQUE (source_object, source_id)
) STRICT;
CREATE INDEX import_row_state  ON import_row (state);
CREATE INDEX import_row_object ON import_row (source_object, turn, id);
CREATE INDEX import_row_wait   ON import_row (source_object, turn, id) WHERE is_waiting = 1;
CREATE TABLE import_also (               -- the other ids a row is pointed at by there: a number beside a key
  source_object  TEXT NOT NULL,
  also           TEXT NOT NULL,
  source_id      TEXT NOT NULL,
  PRIMARY KEY (source_object, also)
) STRICT, WITHOUT ROWID;
CREATE TABLE import_setup (        -- a pull's rows of Setup, as setup/ of a bundle has them
  id       INTEGER PRIMARY KEY,
  tbl      TEXT NOT NULL,
  ref      TEXT NOT NULL,          -- its id there, or the whole row where it has none: a page read again brings none twice
  content  TEXT NOT NULL,          -- JSON
  UNIQUE (tbl, ref)
) STRICT;
CREATE TABLE import_answer (       -- what a page of a pull had been answered when it was cut off, for it to go on from there
  asked   TEXT PRIMARY KEY,
  answer  BLOB NOT NULL
) STRICT;
CREATE TABLE setup_id (                  -- a bundle's setup row, and the row it became here: what later rows point at
  tbl  TEXT NOT NULL,
  old  INTEGER NOT NULL,
  new  INTEGER NOT NULL,
  PRIMARY KEY (tbl, old)
) STRICT, WITHOUT ROWID;
CREATE TABLE setup_fix (                 -- a row put back that points at a row of a part put back after it
  tbl  TEXT NOT NULL,
  new  INTEGER NOT NULL,
  col  TEXT NOT NULL,
  ref  INTEGER NOT NULL,
  PRIMARY KEY (tbl, new, col)
) STRICT, WITHOUT ROWID;
CREATE TABLE setup_left (                -- a row of Setup an app would not have, and why
  id    INTEGER PRIMARY KEY,
  tbl   TEXT NOT NULL,
  name  TEXT NOT NULL,
  note  TEXT NOT NULL
) STRICT;
CREATE TABLE setup_count (               -- how many rows of each part were put back, for the check
  tbl  TEXT PRIMARY KEY,
  n    INTEGER NOT NULL DEFAULT 0
) STRICT, WITHOUT ROWID;
```

- **A second run is safe** because of `external_ref`: the first pass looks each row's key up
  and inserts or updates; `content_hash` lets it skip what has not changed; the second pass
  fills the lookups. `import_row.state` says what happened to each row, and the refused ones
  are the CSV of "these need a look".
- **Staging is not kept.** The run's file, and the pieces of its upload beside it, are
  deleted once the check is accepted, or a week after a run that was left.
- **An open lead is never folded into a contact.** A lead whose address is a contact's is
  loaded as a lead with `contact_id` set; only two leads, or two contacts, with one address
  are offered as one person.
- **What was done comes as items.** Mail, notes, case comments and past events become
  items: the source's type picks `kind`, its call result goes to `outcome`, its contacts and
  what it was related to to its conversation's links (`source`), and its custom fields to the `activity` object's fields of the
  same names, made as any custom field is. A Salesforce task, done or open, stays a task:
  its status (Completed is done here too), its owner matched as a record's is, its due day
  and what it is about.
- **What was here stays.** A row that lands on a record that was here before, and is not
  the source's own record nobody has changed since, fills only what that record lacks,
  unless the mapping says `fill: replace`. Each field it changes is kept in staging's
  `changed`, for the trial and the check to show, and in `import_changed`, for Undo to put
  back, the newest change first, unless the field was changed here again since.
- **People who are not here yet.** The old system's users are matched by email to `_user`,
  and its teams by name to `_group`; the rest are `source_owner` rows. Where a record's
  owner, its author or a custom lookup to a user is one of those, the column is left empty
  and a `pending_user` row says who it will be, unless the person importing hands that
  person's records to someone here. Until then the name shown, and the name a report groups
  by, is `source_owner.name`: years of deals won by people who have left are still "won by
  Erin". A job looks, each tick, for a `source_owner` whose email has appeared in `_user`:
  it sets `user_id`, fills the columns that waited, in slices, and deletes their
  `pending_user` rows.
- "Undo this import" and "remove the sample data" are the same thing: delete what the run
  made, found through `external_ref_run`, and the items and files it made, found through
  `import_made`, with any conversation left on nothing. A record a person changed
  (`updated_by`) or wrote on since, and one a record that stays points at, is left and
  counted; the sample's records (`kind` `sample`) go whatever was done to them, and a link to
  one from a record that stays is emptied. While a sample run is not undone, no other run
  begins.
- `is_waiting` marks a row whose lookup points at a record that comes later (a ring, or the
  same object); the second pass fills it. `empty_lookups` counts what a row pointed at that
  did not come across: the check's "lookups left empty".

## Search

```sql
CREATE VIRTUAL TABLE search USING fts5 (
  name, body,
  content = '', contentless_delete = 1,
  tokenize = 'unicode61 remove_diacritics 2'
);
INSERT INTO search (search, rank) VALUES ('secure-delete', 1);

CREATE VIRTUAL TABLE item_search USING fts5 (
  body,
  content = '', contentless_delete = 1, detail = none,
  tokenize = 'unicode61 remove_diacritics 2'
);
INSERT INTO item_search (item_search, rank) VALUES ('secure-delete', 1);

CREATE TRIGGER record_unsearch AFTER DELETE ON record BEGIN DELETE FROM search WHERE rowid = OLD.id; END;
CREATE TRIGGER item_unsearch   AFTER DELETE ON item   BEGIN DELETE FROM item_search WHERE rowid = OLD.id; END;
```

- `search` has one row per record, `rowid = record.id`: its name, and the text of its fields
  marked `is_searchable`. `item_search` has one per item, `rowid = item.id`: its subject and
  body as one text. Two tables because the two id spaces differ, and because mail is most of
  the text and may be capped or dropped without touching the search for records.
- Both are contentless: they hold the index and no second copy of the text (56 bytes a
  record). `item_search` also keeps no word positions, so it finds the mail that has all the
  words asked for, not an exact phrase, newest first, and is 13% of the size of the text it
  covers where a full index was 54%.
- **Nothing outlives its row.** The two triggers take a row out of the index when its
  record or item is deleted by anything at all, a cascade included, and ids are never
  reused, so a new mail can never answer to an erased one's words. `secure-delete` makes
  the index drop the words themselves at once, not at its next merge.
- The engine writes a row in the transaction that writes the record or item (0.75 ms more a
  write in the proof). After a load it asks the index to merge a little each tick
  (`'merge', 500`); it never asks for `'optimize'`, which rewrites the whole index in one
  transaction.
- **A search is one statement**: the index joined to `record` (or to `item` and its
  conversation's links) with the reader's access and the object asked for, then the limit.
  Never the limit first and the filter after, which would come back short. What is shown is
  read through the query builder, so search can never show a row or a field the reader may
  not see.
- **Type-ahead** in a lookup is a prefix query on `search`'s `name` (`name : acm*`), joined
  the same way. It folds case and accents in any alphabet, which the `NOCASE` index on
  `record.name` does only for the 26 letters. It takes the first names that match and does
  not rank them; a search ranks, a word in a name counting for ten in a field.
- A record that belongs to another (a line, a member) has a row in `search` only if one of
  its object's fields is marked `is_searchable`: quotes are found, product lines are not.

### text_stem, text_start, text_word

For an object that asks for its `Words`, each text of a record (its `is_searchable` fields, its long texts,
and the texts Setup added) is a row
of its own in both, `rowid = record.id * 1048576 + _field.id`, and each item one at the last
place, `item.id * 1048576 + 1048575`. So a filter asks for words in one field, in any of those
the reader may see, or in what was said. `text_stem` finds a word by its stem ("paint" finds
"painting") and a phrase; `text_start` holds words as written, for a word begun (`manag*`), which
a stem would miss, and `text_word` lists those words, for one with a letter left out (`gr?y`). An object
that does not ask has no rows here.

```sql
CREATE VIRTUAL TABLE text_stem USING fts5 (
  text,
  content = '', contentless_delete = 1,
  tokenize = 'porter unicode61 remove_diacritics 2'
);
INSERT INTO text_stem (text_stem, rank) VALUES ('secure-delete', 1);

CREATE VIRTUAL TABLE text_start USING fts5 (
  text,
  content = '', contentless_delete = 1, detail = none,
  tokenize = 'unicode61 remove_diacritics 2'
);
INSERT INTO text_start (text_start, rank) VALUES ('secure-delete', 1);

CREATE VIRTUAL TABLE text_word USING fts5vocab (text_start, row);

CREATE TRIGGER record_unworded AFTER DELETE ON record BEGIN
  DELETE FROM text_stem WHERE rowid BETWEEN OLD.id * 1048576 AND OLD.id * 1048576 + 1048574;
  DELETE FROM text_start WHERE rowid BETWEEN OLD.id * 1048576 AND OLD.id * 1048576 + 1048574;
END;
CREATE TRIGGER item_unworded AFTER DELETE ON item BEGIN
  DELETE FROM text_stem WHERE rowid = OLD.id * 1048576 + 1048575;
  DELETE FROM text_start WHERE rowid = OLD.id * 1048576 + 1048575;
END;
```

## Who may read what

All of it is decided in one place, the query builder, from five things: the reader's roles
(the identity carries them; for someone not signed in, `_user_role`), their teams
(`_user_group`), `object_access`, the object's `default_access`, and who has the record.

**An object.** A reader may read an object if any of their roles has `can_read` on it. An
Admin (the role, or `_user.is_owner`) may do everything. No read on an object means no rows
of it anywhere: lists, lookups, search, reports, the timeline, tools.

**A record.** Then, by the object's `default_access`:

| `default_access` | May read | May change |
|---|---|---|
| `edit` | everyone who may read the object | everyone whose role has `can_edit` |
| `read` | everyone who may read the object | the people in the `private` row, if their role has `can_edit` |
| `private` | the person who has it; the members of the team it is with; a Manager who is in a team with the person who has it; anyone whose role has `can_view_all` | the same people, if their role has `can_edit`; anyone with `can_modify_all` |
| `parent` | whoever may read the record its `parent_field_id` points at; by the `private` row when that lookup is blank | whoever may change that record, likewise |

There is no hierarchy of roles and no "reports to": a Manager's reach is the teams they are
in. A detail record follows the record it belongs to. A record with nobody and no team
(imported, its owner not here yet) is read under `private` only by those with
`can_view_all`.

**The private filter**, for a reader with ids `:me` and teams `:t1, :t2`, who as a Manager
shares those teams with `:a, :b, :c`:

```
SELECT r.id, r.name, o.amount, o.close_date
FROM record r JOIN opportunity o ON o.id = r.id
WHERE (r.object_id = :opportunity AND r.deleted_at IS NULL AND r.owner_id IN (:me, :a, :b, :c))
   OR (r.object_id = :opportunity AND r.deleted_at IS NULL AND r.owner_team_id IS NOT NULL AND r.owner_team_id IN (:t1, :t2))
ORDER BY r.updated_at DESC LIMIT 50
```

- The two lists come from `_user_group`: my teams are `SELECT group_id .. WHERE user_id =
  :me`, and the people I share one with are a self-join through `_user_group_group`. Someone
  who is not a Manager has only `:me` in the first.
- **The indexes for it** are `record_owner (object_id, owner_id, updated_at)` and
  `record_team (object_id, owner_team_id)`, both without deleted rows. The filter is written
  as two whole arms, each naming the object and `deleted_at IS NULL`, because that is the
  form SQLite answers with both indexes at once (its plan says `MULTI-INDEX OR`), counting a
  record that is in both arms once. Counted, that took 8 ms in the proof; the same test
  written as one arm with an `OR` inside walked every record of the object, 720 to 890 ms.
  Two counts added, one for each index, took 4.5 ms, but count twice a record that is with
  a person and a team at once, which a record may be.
- **A sorted page** is found in two steps: first the page's ids, in order, from the registry
  and whatever the conditions need of the object's own table; then the columns, for those
  ids only. The two arms stand beside the object's own test, so SQLite takes the page
  whichever way is cheaper by its statistics: it walks the order (`record_name` or
  `record_updated`) and tests each row, 0.5 ms where a sixth is visible, or it takes the
  ids from the two owner indexes and sorts them, 1 ms for a rep. Counted, the arms stand
  alone and both indexes answer: 1.2 ms. Nothing reads the object's own table until it has
  its 50 ids.
- A filter or sort on the object's own columns joins that table by rowid. An unindexed
  filter that nothing matches reads every row the reader may see: 220 to 310 ms at 100,000
  accounts of 200 custom fields. "Filtered often" exists for those. A list, a count or a search that
  runs over 2 seconds is stopped (SQLite is interrupted) and refused with a sentence that
  says how to narrow it, so one person's odd filter on millions of records cannot hold the
  server's reads.
- With one person, who holds every role, the builder adds none of this.

**A field.** A field hidden from every role the reader holds that reads its object is left
out of what the builder selects, of what it lets a filter or a sort name, and so of the API, lists, exports,
reports and tools. Read-only is refused on write. A field that is hidden from any role is
never put into `search`, so a match can never give away what a hidden field holds. From the
moment a field is hidden, the records of its object are left out of every search until the
job `reindex` has written them there again without it.

- **What is worked out from a hidden field is hidden too**: a formula that names it (or names
  a lookup or a formula that does) and a roll-up that sums it, counts by it or filters on it.
  The catalog keeps, for each formula and roll-up, the fields it reads.
- **A filter, a sort, a sum or a group on a hidden field is refused** with 400, as a field
  that is not there, since its answer would give the value away. A saved view that filters,
  sorts or groups by one is not offered to that reader; a hidden column is left out of it.
- A record whose name field is hidden from the reader is shown without its name wherever the
  registry's copy would show it: search, the bin, a refusal, a merge in its history, the
  name beside a lookup to it. A list of such records is not in name order for that reader,
  since a page's cursor carries the values it is ordered by.

**Writing.** Making a record needs `can_create`, deleting or restoring it `can_delete`, and
changing it the table above; a record that belongs to another is made, changed and removed by
whoever may change that one. A record put with a team needs a `team_object` row for that
team and object: Setup says which teams hold which records. A refusal that would show a
record the reader may not read is 404, never 403, and no refusal counts or names records the
reader may not read.

**Nobody.** A write or read with no person (a job, a form) may do nothing through the
rules; the engine's own work reads without them, as a formula's reading does.

**Talk.** Conversations and items are not records and nobody has them. Who may read an item
follows from the records its conversation is linked to, and from how:

1. If the conversation has a `private_user_id`, only that person. They set it by marking a
   thread private; or the sync set it, because the company keeps mail from a person's own
   mailbox to that person (`company.personal_mail`). If it has an `audience`, only whoever
   wrote in it and those the app says are in that audience, an Admin no more than anyone, and
   of them only those the rules below let in. The CRM has no audiences.
2. A person always reads what they wrote, sent or were sent: an item they made, or one with
   an endpoint of theirs among its participants.
3. If the conversation was **placed** on records (`reason` is `put`, `case` or `source`):
   those who may read every record it was placed on.
4. Otherwise (it is only **matched**: mail linked by who is on it): those who may read at
   least one record it is linked to as `participant`, `account` or `opportunity`. A `domain`
   link alone lets nobody in: a stranger at a customer's domain is not yet that customer's
   business.

So a note written on a private opportunity, or the mail of a private case, is read only by
those who may read that opportunity or case, including where it shows on the account's
timeline: the account's link is a matched one and gives nobody anything. Ordinary mail with
a contact is read by whoever may read the contact, and whoever wants a thread kept to
themselves marks it private or sends it from the record it belongs to. On a case, an item
with `is_public = 0` is a note for colleagues and is never in what the customer is sent or
shown. A note, call or meeting written or logged in the CRM is stored with `is_public = 0`:
only a reply sent to the customer as mail is public.

In SQL, for one conversation `c`, with `:all` the objects the reader reads every record of
and `:some` the private ones they read in part:

```
c.private_user_id IS NULL AND CASE
  WHEN EXISTS (SELECT 1 FROM conversation_link l WHERE l.conversation_id = c.id AND l.reason IN ('put', 'case', 'source'))
  THEN NOT EXISTS (SELECT 1 FROM conversation_link l JOIN record r ON r.id = l.record_id
                   WHERE l.conversation_id = c.id AND l.reason IN ('put', 'case', 'source')
                     AND NOT (r.object_id IN (:all) OR (r.object_id IN (:some) AND (r.owner_id IN (:me, :a, :b, :c) OR r.owner_team_id IN (:t1, :t2)))))
  ELSE EXISTS (SELECT 1 FROM conversation_link l JOIN record r ON r.id = l.record_id
               WHERE l.conversation_id = c.id AND l.reason IN ('participant', 'account', 'opportunity') AND r.deleted_at IS NULL
                 AND (r.object_id IN (:all) OR (r.object_id IN (:some) AND (r.owner_id IN (:me, :a, :b, :c) OR r.owner_team_id IN (:t1, :t2)))))
END
```

A record a thread is placed on counts while it is in the bin: a note on a private deal that
was deleted stays that deal's readers', and does not fall to whoever reads its account. A
matched record in the bin gives nobody anything. A record of any object is tested by its own
object's rule only (`CASE r.object_id WHEN ..`), so the test of what belongs to another is
never worked out for the whole file. On a timeline the part that is the thread's is worked
out once a thread, and only who wrote an item or was on it once an item.

A conversation has a handful of links, all found by its primary key, so the test costs a
few row lookups for each thread on the page. A report on the `activity` object is the same
test joined to `item`: whatever asks for an item, it is this rule that answers.

**Everything else** (files, tags, links, followers, history, approvals) is read by whoever
may read the record it hangs on. Setup's tables are an Admin's.

**A person who is gone** keeps everything: their `_user` row stays, so their records, notes
and history still say who they were. Setup lists the records whose `owner_id` is someone
with `gone_at` set (one range of `record_owner` for each) and offers an Admin to hand them
on: one act, done by the job `hand_on` in bites of 500, out of the bin by `record_owner` and
in it by `record_deleted`, each change a line of the record's history, the act a line of
`setup_audit`.

## Worked examples

Each block is what the engine writes, as rows, and each runs against the tables above in
the test, one after the other on the same database. Ids are written out so the rows can be
followed; times are UTC. Three people use this CRM: Ana (an Admin, the owner), Ben (Sales)
and Cy (Support); Ben and Cy would not exist in a CRM run by itself, and nothing here needs
them to. Where a block says what must now be true, it says it as a row of `expect`, whose
`CHECK` fails the test if it is not.

### The rows the examples start from

What the kit has filled in, and a little of what the first migration writes: some of the
catalog, two pipelines. The last statements make custom things the way Setup does: an
object, and two fields of one name on the two objects that share `person`.

```sql example
CREATE TEMP TABLE expect (what TEXT NOT NULL, ok INTEGER NOT NULL CHECK (ok = 1));

-- the kit's
INSERT INTO _user (id, llocal_id, name, email, is_owner) VALUES
  (1, '5f0c1a9e3b7d4c62a8e1f04b9d2c7a31', 'Ana Ortiz', 'ana@northwind.example', 1),
  (2, '9a3e7c15d0b84f26b1c95e8a47d3f0c2', 'Ben Hale',  'ben@northwind.example', 0),
  (3, 'c47d2b8f6e1a4093a5d7c0e9b3f18a64', 'Cy Marsh',  'cy@northwind.example',  0);
INSERT INTO _user_role (user_id, role) VALUES
  (1, 'admin'), (1, 'manager'), (1, 'sales'), (1, 'support'), (1, 'viewer'), (2, 'sales'), (3, 'support');
INSERT INTO _group (id, llocal_id, name) VALUES (1, 'e81b5d07c3a94f1e9b62d4a0f7c35e18', 'Sales'), (2, '2d6f9a41b8c7403e85a1e7d3c90b4f56', 'Support');
INSERT INTO _user_group (user_id, group_id) VALUES (1, 1), (2, 1), (3, 2);
INSERT INTO company_domain (domain) VALUES ('northwind.example');

-- the catalog: objects
INSERT INTO _object (id, name, table_name, kind, base_id, default_access, label, plural_label) VALUES
  (1,  'record',      'record',       'base',   NULL, NULL,      'Record',      'Records'),
  (2,  'user',        '_user',        'kit',    NULL, NULL,      'User',        'Users'),
  (3,  'team',        '_group',       'kit',    NULL, NULL,      'Team',        'Teams'),
  (4,  'account',     'account',      'record', NULL, 'edit',    'Account',     'Accounts'),
  (5,  'person',      'person',       'base',   NULL, NULL,      'Person',      'People'),
  (6,  'lead',        'person',       'record', 5,    'edit',    'Lead',        'Leads'),
  (7,  'contact',     'person',       'record', 5,    'parent',  'Contact',     'Contacts'),
  (8,  'opportunity', 'opportunity',  'record', NULL, 'private', 'Opportunity', 'Opportunities'),
  (9,  'opportunity_contact_role', 'opportunity_contact_role', 'detail', NULL, NULL, 'Contact Role', 'Contact Roles'),
  (10, 'product',     'product',      'record', NULL, 'read',    'Product',     'Products'),
  (11, 'price_book',  'price_book',   'record', NULL, 'read',    'Price Book',  'Price Books'),
  (12, 'price_book_entry', 'price_book_entry', 'detail', NULL, NULL, 'Price Book Entry', 'Price Book Entries'),
  (13, 'line_item',   'line_item',    'base',   NULL, NULL,      'Line Item',   'Line Items'),
  (14, 'quote',       'quote',        'detail', NULL, NULL,      'Quote',       'Quotes'),
  (15, 'opportunity_line_item', 'line_item', 'detail', 13, NULL, 'Product',     'Products'),
  (16, 'quote_line_item', 'line_item', 'detail', 13,  NULL,      'Quote Line Item', 'Quote Line Items'),
  (17, 'case',        'support_case', 'record', NULL, 'private', 'Case',        'Cases'),
  (18, 'task',        'task',         'record', NULL, 'edit',    'Task',        'Tasks'),
  (19, 'activity',    'item',         'talk',   NULL, NULL,      'Activity',    'Activities');

-- the catalog: a few of the fields. A standard field's column is its name; a formula has none
INSERT INTO _field (id, object_id, name, column_name, alias, only_for_id, label, type, lookup_object_id, on_delete, converts_to_id, is_tracked, is_name, is_read_only) VALUES
  (1,  1,  'owner_id',       'owner_id',       NULL,          NULL, 'Owner',        'lookup',   2,    NULL,      NULL, 1, 0, 0),
  (2,  1,  'owner_team_id',  'owner_team_id',  NULL,          NULL, 'Team',         'lookup',   3,    NULL,      NULL, 1, 0, 0),
  (3,  1,  'created_at',     'created_at',     'CreatedDate', NULL, 'Created',      'datetime', NULL, NULL,      NULL, 0, 0, 1),
  (10, 4,  'name',           'name',           NULL,          NULL, 'Account Name', 'text',     NULL, NULL,      NULL, 0, 1, 0),
  (11, 4,  'industry',       'industry',       NULL,          NULL, 'Industry',     'picklist', NULL, NULL,      NULL, 0, 0, 0),
  (20, 5,  'last_name',      'last_name',      NULL,          NULL, 'Last Name',    'text',     NULL, NULL,      NULL, 0, 0, 0),
  (21, 5,  'status',         'status',         NULL,          6,    'Lead Status',  'picklist', NULL, NULL,      NULL, 1, 0, 0),
  (22, 5,  'account_id',     'account_id',     NULL,          7,    'Account',      'lookup',   4,    'cascade', NULL, 0, 0, 0),
  (24, 5,  'industry',       'industry',       NULL,          6,    'Industry',     'picklist', NULL, NULL,      11,   0, 0, 0),
  (30, 8,  'name',           'name',           NULL,          NULL, 'Opportunity Name', 'text', NULL, NULL,      NULL, 0, 1, 0),
  (31, 8,  'stage_id',       'stage_id',       'StageName',   NULL, 'Stage',        'stage',    NULL, NULL,      NULL, 1, 0, 0),
  (32, 8,  'account_id',     'account_id',     NULL,          NULL, 'Account',      'lookup',   4,    'cascade', NULL, 0, 0, 0),
  (40, 13, 'opportunity_id', 'opportunity_id', NULL,          NULL, 'Opportunity',  'lookup',   8,    'cascade', NULL, 0, 0, 0),
  (41, 13, 'total',          'total',          'TotalPrice',  NULL, 'Total Price',  'currency', NULL, NULL,      NULL, 0, 0, 1),
  (42, 13, 'quote_id',       'quote_id',       NULL,          16,   'Quote',        'lookup',   14,   'cascade', NULL, 0, 0, 0),
  (50, 17, 'stage_id',       'stage_id',       'Status',      NULL, 'Status',       'stage',    NULL, NULL,      NULL, 1, 0, 0);
INSERT INTO _field (id, object_id, name, label, type, formula, formula_type, is_name, is_read_only) VALUES
  (23, 5, 'name', 'Name', 'formula', 'IF(ISBLANK(last_name), BLANKVALUE(first_name, email), IF(ISBLANK(first_name), last_name, first_name & " " & last_name))', 'text', 1, 1),
  (25, 5, 'converted_date', 'Converted Date', 'formula', 'DATEVALUE(converted_at)', 'date', 0, 1);
INSERT INTO _field (id, object_id, name, column_name, label, type, rollup_fn, rollup_object_id, rollup_lookup_id, rollup_field_id) VALUES
  (33, 8, 'amount', 'amount', 'Amount', 'rollup', 'sum', 15, 40, 41);
UPDATE _object SET parent_field_id = 22 WHERE id = 7;      -- a contact is read by whoever reads its account
UPDATE _object SET parent_field_id = 40 WHERE id = 15;
UPDATE _object SET parent_field_id = 42 WHERE id = 16;
INSERT INTO _picklist_value (field_id, value, label, position, meaning) VALUES
  (21, 'New', 'New', 1, NULL), (21, 'Working', 'Working', 2, NULL), (21, 'Qualified', 'Qualified', 3, 'converted');

-- two pipelines
INSERT INTO pipeline (id, object_id, name, is_default) VALUES (1, 8, 'Sales', 1), (2, 17, 'Support', 1);
INSERT INTO stage (id, pipeline_id, name, position, category, probability, forecast_category) VALUES
  (1, 1, 'Prospecting', 1, 'open', 10, 'pipeline'), (2, 1, 'Proposal/Price Quote', 2, 'open', 75, 'best_case'),
  (3, 1, 'Negotiation/Review', 3, 'open', 90, 'commit'), (4, 1, 'Closed Won', 4, 'won', 100, 'closed'), (5, 1, 'Closed Lost', 5, 'lost', 0, 'omitted');
INSERT INTO stage (id, pipeline_id, name, position, category) VALUES
  (11, 2, 'New', 1, 'new'), (12, 2, 'Open', 2, 'open'), (13, 2, 'Pending', 3, 'pending'),
  (14, 2, 'On hold', 4, 'on_hold'), (15, 2, 'Solved', 5, 'solved'), (16, 2, 'Closed', 6, 'closed');

-- access: what Sales and Support may do; opportunities and cases are private
INSERT INTO object_access (role, object_id, can_create, can_read, can_edit, can_delete) VALUES
  ('sales', 4, 1, 1, 1, 0), ('sales', 6, 1, 1, 1, 1), ('sales', 7, 1, 1, 1, 0), ('sales', 8, 1, 1, 1, 1),
  ('support', 4, 0, 1, 1, 0), ('support', 7, 1, 1, 1, 0), ('support', 17, 1, 1, 1, 0);
INSERT INTO team_object (team_id, object_id) VALUES (2, 17), (1, 6);

-- a custom object, "Project", with a lookup to Account: what Setup's "new object" writes, in one transaction
INSERT INTO _object (id, name, table_name, kind, default_access, label, plural_label, is_custom, created_by)
  VALUES (100, 'project__c', 'project__c', 'record', 'edit', 'Project', 'Projects', 1, 1);
INSERT INTO _field (id, object_id, name, column_name, label, type, lookup_object_id, on_delete, is_name, is_custom, created_by) VALUES
  (1000, 100, 'name',       'name',       'Project Name', 'text',     NULL, NULL,    1, 0, 1),
  (1001, 100, 'account__c', 'account__c', 'Account',      'lookup',   4,    'clear', 0, 1, 1),
  (1002, 100, 'budget__c',  'budget__c',  'Budget',       'currency', NULL, NULL,    0, 1, 1);
CREATE TABLE project__c (id INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE, name TEXT) STRICT;
CREATE TRIGGER project__c_gone AFTER DELETE ON project__c BEGIN DELETE FROM record WHERE id = OLD.id; END;
ALTER TABLE project__c ADD COLUMN account__c INTEGER;      -- a custom lookup: no REFERENCES
CREATE INDEX project__c__account__c ON project__c (account__c);
ALTER TABLE project__c ADD COLUMN budget__c INTEGER;
INSERT INTO _tab (app, object_id, position) VALUES ('sales', 100, 9);
INSERT INTO object_access (role, object_id, can_create, can_read, can_edit, can_delete) VALUES ('sales', 100, 1, 1, 1, 1);
INSERT INTO setup_audit (user_id, area, operation, target) VALUES (1, 'object', 'made', 'project__c');

-- an import brings "Region" as a picklist on leads and as text on contacts: two fields of one name, two columns
INSERT INTO _field (id, object_id, name, column_name, only_for_id, label, type, is_custom) VALUES
  (1010, 5, 'region__c', 'region__c',   6, 'Region', 'picklist', 1),
  (1011, 5, 'region__c', 'region_2__c', 7, 'Region', 'text',     1);
ALTER TABLE person ADD COLUMN region__c TEXT;
ALTER TABLE person ADD COLUMN region_2__c TEXT;
-- the lead's is later renamed "Territory": the catalog changes and the column does not
UPDATE _field SET name = 'territory__c', label = 'Territory' WHERE id = 1010;
```

### Convert a lead

Dana Reyes came in through a form and has written once. Converting her changes what she is,
not where she is.

```sql example
-- before: a lead, her address, one mail
INSERT INTO record (id, object_id, name, owner_id, created_through, last_activity_at) VALUES (1001, 6, 'Dana Reyes', 2, 'form', '2026-12-01T17:02:11Z');
INSERT INTO person (id, first_name, last_name, email, company, status, source) VALUES (1001, 'Dana', 'Reyes', 'dana@acme.example', 'Acme Supply', 'Working', 'Web');
INSERT INTO search (rowid, name, body) VALUES (1001, 'Dana Reyes', 'dana@acme.example Acme Supply');
INSERT INTO endpoint (id, kind, address, name, person_id) VALUES (1, 'email', 'dana@acme.example', 'Dana Reyes', 1001);
INSERT INTO endpoint (id, kind, address, name, user_id) VALUES (2, 'email', 'ben@northwind.example', 'Ben Hale', 2);
INSERT INTO conversation (id, kind, subject, item_count, last_item_at) VALUES (1, 'email', 'Pricing for 40 seats', 1, '2026-12-01T17:02:11Z');
INSERT INTO item (id, conversation_id, kind, direction, occurred_at, ref, ref_key, body)
  VALUES (1, 1, 'email', 'in', '2026-12-01T17:02:11Z', 'rfc822:<a1@mail.acme.example>', 3802776681009817373, 'Could you send pricing for 40 seats?');
INSERT INTO item_search (rowid, body) VALUES (1, 'Pricing for 40 seats Could you send pricing for 40 seats?');
INSERT INTO participant (item_id, endpoint_id, role) VALUES (1, 1, 'from'), (1, 2, 'to');
INSERT INTO conversation_link (conversation_id, record_id, reason) VALUES (1, 1001, 'participant');

-- Convert, as Ben, to a new account and an opportunity: one transaction
INSERT INTO record (id, object_id, name, owner_id, created_by) VALUES (1002, 4, 'Acme Supply', 2, 2);
INSERT INTO account (id, name) VALUES (1002, 'Acme Supply');
INSERT INTO account_domain (domain, account_id) VALUES ('acme.example', 1002);
INSERT INTO record (id, object_id, name, owner_id, created_by) VALUES (1003, 8, 'Acme Supply: 40 seats', 2, 2);
INSERT INTO opportunity (id, name, account_id, stage_id, probability, forecast_category, close_date, source)
  VALUES (1003, 'Acme Supply: 40 seats', 1002, 1, 10, 'pipeline', '2027-01-31', 'Web');
UPDATE record SET object_id = 7, updated_at = '2026-12-02T16:00:00Z', updated_by = 2 WHERE id = 1001;   -- a lead becomes a contact
UPDATE person SET account_id = 1002, status = 'Qualified', converted_at = '2026-12-02T16:00:00Z', converted_opportunity_id = 1003 WHERE id = 1001;
INSERT INTO record (id, object_id, created_by) VALUES (1004, 9, 2);
INSERT INTO opportunity_contact_role (id, opportunity_id, contact_id, role, is_primary) VALUES (1004, 1003, 1001, 'Decision Maker', 1);
INSERT INTO conversation_link (conversation_id, record_id, reason, via_record_id) VALUES (1, 1002, 'account', 1001);   -- her mail now shows on the account
INSERT INTO field_history (record_id, event, changed_at, changed_by) VALUES (1001, 'converted', '2026-12-02T16:00:00Z', 2);
INSERT INTO field_history (record_id, field_id, old_value, new_value, changed_at, changed_by) VALUES (1001, 21, 'Working', 'Qualified', '2026-12-02T16:00:00Z', 2);

-- A month on Dana fills in the form again. She is a contact now; the enquiry is a lead of its own that says who she is.
INSERT INTO record (id, object_id, name, owner_team_id, created_at, updated_at, created_through) VALUES (1006, 6, 'Dana Reyes', 1, '2027-01-04T10:00:00Z', '2027-01-04T10:00:00Z', 'form');
INSERT INTO person (id, first_name, last_name, email, company, status, source, contact_id) VALUES (1006, 'Dana', 'Reyes', 'dana@acme.example', 'Acme Supply', 'New', 'Web', 1001);
-- Ben converts it into the contact she already is: the lead stays a lead, converted, and keeps its own source and dates
UPDATE person SET status = 'Qualified', converted_at = '2027-01-05T09:00:00Z' WHERE id = 1006;
UPDATE record SET owner_id = 2, updated_at = '2027-01-05T09:00:00Z', updated_by = 2 WHERE id = 1006;

INSERT INTO expect (what, ok) VALUES
  ('the Leads tab is empty', (SELECT count(*) = 0 FROM record r JOIN person p ON p.id = r.id WHERE r.object_id = 6 AND p.converted_at IS NULL)),
  ('a report on leads counts both enquiries', (SELECT count(*) = 2 FROM record r JOIN person p ON p.id = r.id WHERE r.object_id = 6 OR p.converted_at IS NOT NULL));
```

Record 1001 is the same row of `person` it was. Her mail, her endpoint and anything else
that pointed at 1001 did not move; the Leads tab no longer lists her and the Contacts tab
does, because `record.object_id` changed. Her second enquiry, 1006, is still a lead in
every report, with the team it came to and the person who took it.

### An email from a sender nobody knows, who later becomes a contact

```sql example
-- Pat Li writes to Ben and copies Dana. Pat is unknown; the thread is kept because Dana is a person here.
INSERT INTO endpoint (id, kind, address, name) VALUES (3, 'email', 'pat@newco.example', 'Pat Li');
INSERT INTO conversation (id, kind, subject, item_count, last_item_at) VALUES (2, 'email', 'Intro: Acme and NewCo', 1, '2026-12-03T15:20:00Z');
INSERT INTO item (id, conversation_id, kind, direction, occurred_at, ref, ref_key, url, body)
  VALUES (2, 2, 'email', 'in', '2026-12-03T15:20:00Z', 'rfc822:<p7@newco.example>', 9213796835903570105, 'https://mail.google.com/mail/u/0/#inbox/18c2f', 'Dana suggested I get in touch.');
INSERT INTO participant (item_id, endpoint_id, role) VALUES (2, 3, 'from'), (2, 2, 'to'), (2, 1, 'cc');
INSERT INTO conversation_link (conversation_id, record_id, reason) VALUES (2, 1001, 'participant');
INSERT INTO conversation_link (conversation_id, record_id, reason, via_record_id) VALUES (2, 1002, 'account', 1001);

-- The same message is then read from Ana's mailbox. Its key is its own Message-ID, so nothing is added.
INSERT INTO item (conversation_id, kind, direction, occurred_at, ref, ref_key, body)
  VALUES (2, 'email', 'in', '2026-12-03T15:20:00Z', 'rfc822:<p7@newco.example>', 9213796835903570105, 'Dana suggested I get in touch.')
  ON CONFLICT (ref_key) WHERE ref_key IS NOT NULL DO NOTHING;
INSERT INTO expect (what, ok) VALUES ('one mail, however many mailboxes saw it', (SELECT count(*) = 1 FROM item WHERE conversation_id = 2));

-- Until someone acts, the timeline shows "Pat Li <pat@newco.example>" with "Add as a lead" and "as a contact":
--   SELECT e.* FROM endpoint e WHERE e.person_id IS NULL AND e.user_id IS NULL;

-- Ben presses "Add as a contact". A record is made, the endpoint gets its person, and the threads Pat is on are linked.
INSERT INTO record (id, object_id, name, owner_id, created_by) VALUES (1005, 7, 'Pat Li', 2, 2);
INSERT INTO person (id, first_name, last_name, email) VALUES (1005, 'Pat', 'Li', 'pat@newco.example');
UPDATE endpoint SET person_id = 1005 WHERE id = 3;
INSERT INTO conversation_link (conversation_id, record_id, reason, created_by)
  SELECT DISTINCT i.conversation_id, 1005, 'participant', 2
  FROM participant p JOIN item i ON i.id = p.item_id WHERE p.endpoint_id = 3
  ON CONFLICT DO NOTHING;
```

No item and no participant row was touched to make Pat a contact. A thread on which nobody
is a person the CRM knows, and which did not come to a support mailbox, is never written at
all: `SELECT count(*) FROM item` is unchanged by it.

### A case with SLA timers and a reply

Support works 9 to 5, Monday to Friday, in Denver. Dana writes to support@ on Friday at
16:30 her time (23:30 UTC). The policy is: first reply within 60 minutes, solved within 480.

```sql example
INSERT INTO business_hours (id, name, time_zone) VALUES (1, 'Weekdays', 'America/Denver');
INSERT INTO business_hours_interval (business_hours_id, weekday, from_minute, to_minute) VALUES (1, 1, 540, 1020), (1, 2, 540, 1020), (1, 3, 540, 1020), (1, 4, 540, 1020), (1, 5, 540, 1020);
INSERT INTO sla_policy (id, name, position, criteria, first_reply_minutes, resolution_minutes, business_hours_id) VALUES (1, 'Standard', 1, '', 60, 480, 1);
INSERT INTO integration (id, kind, client_id, state) VALUES (1, 'google', '4321.apps.example', 'ready');
INSERT INTO connection (id, integration_id, user_id, account, granted) VALUES (1, 1, 1, 'support@northwind.example', 'gmail.modify calendar.events');
INSERT INTO mailbox (id, connection_id, address, kind, team_id) VALUES (1, 1, 'support@northwind.example', 'support', 2);
INSERT INTO endpoint (id, kind, address, name, user_id) VALUES (4, 'email', 'cy@northwind.example', 'Cy Marsh', 3);

-- Friday 23:30Z: the mail arrives. A new thread to a support mailbox is a case, with the mailbox's team and nobody yet.
INSERT INTO conversation (id, kind, subject, item_count, last_item_at) VALUES (3, 'case', 'Cannot export invoices', 1, '2026-12-04T23:30:00Z');
INSERT INTO item (id, conversation_id, kind, direction, occurred_at, ref, ref_key, mailbox_id, body)
  VALUES (3, 3, 'email', 'in', '2026-12-04T23:30:00Z', 'rfc822:<m9@mail.acme.example>', 7845711337667811166, 1, 'The export button does nothing since this morning.');
INSERT INTO item_search (rowid, body) VALUES (3, 'Cannot export invoices The export button does nothing since this morning.');
INSERT INTO participant (item_id, endpoint_id, role) VALUES (3, 1, 'from');
INSERT INTO record (id, object_id, name, owner_team_id, created_at, updated_at, created_through) VALUES (1010, 17, '00001001', 2, '2026-12-04T23:30:00Z', '2026-12-04T23:30:00Z', 'mail');
INSERT INTO support_case (id, number, subject, stage_id, priority, origin, contact_id, account_id, conversation_id, mailbox_id, sla_policy_id, sla_due_at, customer_replied_at)
  VALUES (1010, '00001001', 'Cannot export invoices', 11, 'Normal', 'Email', 1001, 1002, 3, 1, 1, '2026-12-07T16:30:00Z', '2026-12-04T23:30:00Z');
INSERT INTO conversation_link (conversation_id, record_id, reason) VALUES (3, 1010, 'case'), (3, 1001, 'participant');
INSERT INTO conversation_link (conversation_id, record_id, reason, via_record_id) VALUES (3, 1002, 'account', 1010);
-- 30 business minutes are left on Friday, so 60 minutes runs out Monday 09:30 Denver (16:30Z), and 480 on Monday 16:30 (23:30Z).
INSERT INTO sla_timer (id, case_id, metric, sla_policy_id, target_minutes, started_at, running_since_at, due_at) VALUES
  (1, 1010, 'first_reply', 1, 60,  '2026-12-04T23:30:00Z', '2026-12-04T23:30:00Z', '2026-12-07T16:30:00Z'),
  (2, 1010, 'resolution',  1, 480, '2026-12-04T23:30:00Z', '2026-12-04T23:30:00Z', '2026-12-07T23:30:00Z');

-- Monday 16:10Z (09:10 Denver): Cy takes it, replies, and submits as Pending. It is Cy's now, and still Support's.
UPDATE record SET owner_id = 3, updated_at = '2026-12-07T16:10:00Z', updated_by = 3 WHERE id = 1010;
INSERT INTO field_history (record_id, field_id, old_value, new_value, changed_at, changed_by) VALUES
  (1010, 1, NULL, '3', '2026-12-07T16:10:00Z', 3), (1010, 50, '11', '13', '2026-12-07T16:10:00Z', 3);
INSERT INTO item (id, conversation_id, kind, direction, is_public, occurred_at, ref, ref_key, reply_to_ref, mailbox_id, delivery, created_by, created_at, body)
  VALUES (4, 3, 'email', 'out', 1, '2026-12-07T16:10:00Z', 'rfc822:<n1@northwind.example>', 6643764137274919973, 'rfc822:<m9@mail.acme.example>', 1, 'waiting', 3, '2026-12-07T16:10:00Z', 'Which browser are you using?');
INSERT INTO participant (item_id, endpoint_id, role) VALUES (4, 4, 'from'), (4, 1, 'to');
INSERT INTO outbox (purpose, mailbox_id, user_id, to_addresses, subject, body, body_html, reply_to_ref, item_id)
  VALUES ('case_reply', 1, 3, '["dana@acme.example"]', 'Re: Cannot export invoices', 'Which browser are you using?', '<p>Which browser are you using?</p>', 'rfc822:<m9@mail.acme.example>', 4);
UPDATE conversation SET item_count = 2, last_item_at = '2026-12-07T16:10:00Z' WHERE id = 3;
-- the first reply is met with 20 minutes to spare; the resolution clock has used 30 + 10 minutes and stops while Pending
UPDATE sla_timer SET met_at = '2026-12-07T16:10:00Z', running_since_at = NULL, due_at = NULL WHERE id = 1;
UPDATE sla_timer SET used_minutes = 40, running_since_at = NULL, due_at = NULL WHERE id = 2;
UPDATE support_case SET stage_id = 13, first_replied_at = '2026-12-07T16:10:00Z', agent_replied_at = '2026-12-07T16:10:00Z', sla_due_at = NULL WHERE id = 1010;

-- Monday 20:00Z (13:00 Denver): Dana answers. Her reply joins the case by its In-Reply-To; the case reopens and the clock runs again.
INSERT INTO item (id, conversation_id, kind, direction, occurred_at, ref, ref_key, reply_to_ref, mailbox_id, body)
  VALUES (5, 3, 'email', 'in', '2026-12-07T20:00:00Z', 'rfc822:<m10@mail.acme.example>', 4370287181078853921, 'rfc822:<n1@northwind.example>', 1, 'Firefox 133.');
INSERT INTO participant (item_id, endpoint_id, role) VALUES (5, 1, 'from');
UPDATE conversation SET item_count = 3, last_item_at = '2026-12-07T20:00:00Z' WHERE id = 3;
INSERT INTO field_history (record_id, field_id, old_value, new_value, changed_at, through) VALUES (1010, 50, '13', '12', '2026-12-07T20:00:00Z', 'mail');
-- 440 minutes remain: 240 of Monday afternoon, then 200 on Tuesday from 09:00, so 12:20 Denver (19:20Z)
UPDATE sla_timer SET running_since_at = '2026-12-07T20:00:00Z', due_at = '2026-12-08T19:20:00Z' WHERE id = 2;
UPDATE support_case SET stage_id = 12, customer_replied_at = '2026-12-07T20:00:00Z', sla_due_at = '2026-12-08T19:20:00Z' WHERE id = 1010;

-- Tuesday 17:00Z: Cy writes a note for colleagues, naming Ana, and solves it. The customer is asked how it went.
INSERT INTO item (id, conversation_id, kind, is_public, occurred_at, created_by, created_at, body) VALUES (6, 3, 'note', 0, '2026-12-08T16:55:00Z', 3, '2026-12-08T16:55:00Z', '@Ana known Firefox bug, fixed in today''s release.');
INSERT INTO item_search (rowid, body) VALUES (6, '@Ana known Firefox bug, fixed in today''s release.');
INSERT INTO item_mention (item_id, user_id) VALUES (6, 1);
INSERT INTO notification (user_id, kind, record_id, actor_id, once) VALUES (1, 'mentioned', 1010, 3, 'item:6');
UPDATE sla_timer SET used_minutes = 340, met_at = '2026-12-08T17:00:00Z', running_since_at = NULL, due_at = NULL WHERE id = 2;
UPDATE support_case SET stage_id = 15, solved_at = '2026-12-08T17:00:00Z', sla_due_at = NULL WHERE id = 1010;
INSERT INTO field_history (record_id, field_id, old_value, new_value, changed_at, changed_by) VALUES (1010, 50, '12', '15', '2026-12-08T17:00:00Z', 3);
INSERT INTO csat (id, case_id, person_id, asked_at) VALUES (1, 1010, 1001, '2026-12-08T17:00:00Z');
UPDATE csat SET score = 5, remark = 'Fast.', answered_at = '2026-12-08T18:12:00Z' WHERE id = 1 AND answered_at IS NULL;
UPDATE support_case SET satisfaction = 5 WHERE id = 1010;
```

While the case was open, "has it breached?" was `sla_due_at < now`, asked when the case was
read. Ben, who is in Sales and has no read on cases, sees none of this on Acme's timeline:
the conversation was placed on a case he may not read.

### An opportunity with products, a quote and stage history

```sql example
-- a price book with one product in it
INSERT INTO record (id, object_id, name, created_by) VALUES (1020, 11, 'Standard', NULL), (1021, 10, 'Seat, annual', 1), (1022, 12, '', 1);
INSERT INTO price_book (id, name, is_standard) VALUES (1020, 'Standard', 1);
INSERT INTO product (id, name, code, unit) VALUES (1021, 'Seat, annual', 'SEAT-Y', 'Each');
INSERT INTO price_book_entry (id, price_book_id, product_id, unit_price) VALUES (1022, 1020, 1021, 12000);

-- Ben adds 40 seats at $110.00 to the opportunity from "Convert a lead", with 5% off, and an onboarding line typed by hand
UPDATE opportunity SET price_book_id = 1020 WHERE id = 1003;
INSERT INTO record (id, object_id, name, created_by) VALUES (1023, 15, 'Seat, annual', 2), (1024, 15, 'Onboarding', 2);
INSERT INTO line_item (id, opportunity_id, product_id, name, quantity, list_price, unit_price, discount_percent, subtotal, total, position) VALUES
  (1023, 1003, 1021, 'Seat, annual', 40, 12000, 11000, 5, 440000, 418000, 1),
  (1024, 1003, NULL, 'Onboarding',   1,  NULL,  50000, 0, 50000,  50000,  2);
UPDATE opportunity SET amount = 468000 WHERE id = 1003;                  -- the rollup: the sum of its own lines' totals
UPDATE record SET updated_at = '2026-12-03T18:00:00Z', updated_by = 2 WHERE id = 1003;

-- 3 December: moved to Proposal/Price Quote. The stage's probability and forecast category come with it.
UPDATE opportunity SET stage_id = 2, probability = 75, forecast_category = 'best_case' WHERE id = 1003;
INSERT INTO field_history (record_id, field_id, old_value, new_value, changed_at, changed_by) VALUES (1003, 31, '1', '2', '2026-12-03T18:05:00Z', 2);

-- a quote from the lines as they are now: the quote and its own copies of the lines, which are quote lines
INSERT INTO record (id, object_id, name, created_by) VALUES (1025, 14, 'Acme Supply: 40 seats', 2), (1026, 16, 'Seat, annual', 2), (1027, 16, 'Onboarding', 2);
INSERT INTO quote (id, number, name, opportunity_id, contact_id, status, expiration_date, subtotal, total, tax, shipping, billing_name, billing_city)
  VALUES (1025, 'Q-00001', 'Acme Supply: 40 seats', 1003, 1001, 'Draft', '2027-01-02', 490000, 468000, 0, 0, 'Acme Supply', 'Boise');
INSERT INTO line_item (id, opportunity_id, quote_id, product_id, name, quantity, list_price, unit_price, discount_percent, subtotal, total, position)
  SELECT CASE id WHEN 1023 THEN 1026 ELSE 1027 END, opportunity_id, 1025, product_id, name, quantity, list_price, unit_price, discount_percent, subtotal, total, position
  FROM line_item WHERE opportunity_id = 1003 AND quote_id IS NULL;

-- 10 December: won
UPDATE quote SET status = 'Accepted' WHERE id = 1025;
UPDATE opportunity SET stage_id = 4, probability = 100, forecast_category = 'closed', closed_at = '2026-12-10T21:00:00Z', closed_reason = 'Price' WHERE id = 1003;
INSERT INTO field_history (record_id, field_id, old_value, new_value, changed_at, changed_by) VALUES (1003, 31, '2', '4', '2026-12-10T21:00:00Z', 2);
UPDATE record SET updated_at = '2026-12-10T21:00:00Z', updated_by = 2 WHERE id = 1003;

INSERT INTO expect (what, ok) VALUES
  ('the amount is the sum of the opportunity''s own lines', (SELECT o.amount = (SELECT sum(l.total) FROM line_item l JOIN record r ON r.id = l.id WHERE l.opportunity_id = o.id AND r.object_id = 15) FROM opportunity o WHERE o.id = 1003));
```

Days in each stage, from history alone (the first stage runs from the record's making):

```
SELECT s.name, round(julianday(coalesce(lead(h.changed_at) OVER (ORDER BY h.changed_at), 'now')) - julianday(h.changed_at), 1) AS days
FROM (SELECT created_at AS changed_at, (SELECT old_value FROM field_history WHERE record_id = 1003 AND field_id = 31 ORDER BY changed_at LIMIT 1) AS stage FROM record WHERE id = 1003
      UNION ALL SELECT changed_at, new_value FROM field_history WHERE record_id = 1003 AND field_id = 31) h
JOIN stage s ON s.id = h.stage
```

### An import run that is repeated

Two rows come from the old Salesforce: an account, and a contact owned there by Erin, who is
not in the CRM yet. They are staged in the run's own file:

```sql import example
INSERT INTO import_row (source_object, source_id, content) VALUES
  ('Account', '0015g00000AbCdE', '{"Name": "Granite Works", "Industry": "Construction", "OwnerId": "0055g000001Erin"}'),
  ('Contact', '0035g00000XyZ12', '{"FirstName": "Lou", "LastName": "Park", "Email": "lou@granite.example", "AccountId": "0015g00000AbCdE", "OwnerId": "0055g000001Erin"}');
-- after the load below
UPDATE import_row SET state = 'made', record_id = CASE source_object WHEN 'Account' THEN 1030 ELSE 1031 END;
```

```sql example
INSERT INTO import_run (id, kind, source, state, started_by) VALUES (1, 'salesforce', 'salesforce:00D5g0000012345', 'loading', 1);
INSERT INTO source_owner (id, source, source_id, name, email) VALUES (1, 'salesforce:00D5g0000012345', '0055g000001Erin', 'Erin Voss', 'erin@northwind.example');

-- first pass: each row is looked up by its key, not found, and made. Nobody has them yet: pending_user says who will.
INSERT INTO record (id, object_id, name, created_at, created_through) VALUES
  (1030, 4, 'Granite Works', '2024-03-11T09:00:00Z', 'import'), (1031, 7, 'Lou Park', '2024-05-02T14:30:00Z', 'import');
INSERT INTO account (id, name, industry) VALUES (1030, 'Granite Works', 'Construction');
INSERT INTO person (id, first_name, last_name, email) VALUES (1031, 'Lou', 'Park', 'lou@granite.example');
INSERT INTO pending_user (record_id, field_id, source_owner_id) VALUES (1030, 1, 1), (1031, 1, 1);
INSERT INTO external_ref (ref, record_id, import_run_id, content_hash) VALUES
  ('salesforce:00D5g0000012345:Account:0015g00000AbCdE', 1030, 1, 'h-acc-1'),
  ('salesforce:00D5g0000012345:Contact:0035g00000XyZ12', 1031, 1, 'h-con-1');
-- second pass: the lookups, now that everything they point at exists
UPDATE person SET account_id = 1030 WHERE id = 1031;
INSERT INTO endpoint (id, kind, address, name, person_id) VALUES (5, 'email', 'lou@granite.example', 'Lou Park', 1031);
UPDATE import_run SET state = 'done', finished_at = '2026-12-05T18:00:00Z', summary = '{"line": "2 of 2 came across."}' WHERE id = 1;

-- "won by" and every list show who had them there, until that person is here
INSERT INTO expect (what, ok) VALUES ('the account''s owner reads as Erin Voss',
  (SELECT coalesce(u.name, so.name) = 'Erin Voss' FROM record r LEFT JOIN _user u ON u.id = r.owner_id
     LEFT JOIN pending_user p ON p.record_id = r.id AND p.field_id = 1 LEFT JOIN source_owner so ON so.id = p.source_owner_id WHERE r.id = 1030));

-- the same source is run again a week later, into a staging file of its own. Lou has a new title there; nothing else changed.
INSERT INTO import_run (id, kind, source, state, started_by) VALUES (2, 'salesforce', 'salesforce:00D5g0000012345', 'loading', 1);
-- the account's key is found and its hash is the same: untouched
UPDATE external_ref SET seen_at = '2026-12-12T18:00:00Z' WHERE ref = 'salesforce:00D5g0000012345:Account:0015g00000AbCdE' AND content_hash = 'h-acc-1';
-- the contact's key is found and its hash differs: the record it already made is updated
UPDATE person SET title = 'Plant Manager' WHERE id = 1031;
UPDATE record SET updated_at = '2026-12-12T18:00:00Z' WHERE id = 1031;
UPDATE external_ref SET content_hash = 'h-con-2', seen_at = '2026-12-12T18:00:00Z' WHERE ref = 'salesforce:00D5g0000012345:Contact:0035g00000XyZ12';
UPDATE import_run SET state = 'done', finished_at = '2026-12-12T18:00:10Z', summary = '{"line": "2 of 2 came across. 1 changed."}' WHERE id = 2;

-- later Erin is let in. The kit adds her; the next tick finds her email and gives her what was hers.
INSERT INTO _user (id, llocal_id, name, email) VALUES (4, '71c0e5a9d2b34f8697a3e1c8b05d4f20', 'Erin Voss', 'erin@northwind.example');
UPDATE source_owner SET user_id = 4, matched_at = '2026-12-15T09:05:00Z' WHERE id = 1 AND user_id IS NULL;
UPDATE record SET owner_id = 4 WHERE id IN (SELECT record_id FROM pending_user WHERE source_owner_id = 1 AND field_id = 1);
DELETE FROM pending_user WHERE source_owner_id = 1 AND field_id = 1;

INSERT INTO expect (what, ok) VALUES
  ('two runs made one account and one contact', (SELECT count(*) = 2 FROM external_ref WHERE import_run_id = 1) AND (SELECT count(*) = 0 FROM external_ref WHERE import_run_id = 2)),
  ('Erin has what was hers', (SELECT count(*) = 2 FROM record WHERE owner_id = 4));
```

After two runs there is one Granite Works and one Lou Park. The refs still name run 1, the
run that made them, so "Undo this import" on run 1 is `DELETE FROM record WHERE id IN (SELECT
record_id FROM external_ref WHERE import_run_id = 1)`, and undoing run 2 removes nothing.

### A Flow that waits three days

"When a lead is made: give it to someone in Sales in turn, make a task to call, wait three
days, and if the lead is still not converted, send the follow-up."

```sql example
INSERT INTO email_template (id, name, object_id, subject, body) VALUES (1, 'Lead follow-up', 6, 'Still interested, {{Lead.FirstName}}?', 'Hi {{Lead.FirstName}}, ...');
INSERT INTO flow (id, name, object_id, is_active, created_by) VALUES (1, 'New lead follow-up', 6, 0, 1);
INSERT INTO flow_version (id, flow_id, number, trigger_kind, criteria, steps, created_by) VALUES (1, 1, 1, 'made', 'NOT(ISBLANK(Email))',
  '[{"do": "assign", "round": 1}, {"do": "create", "object": "task", "values": {"subject": "Call the new lead", "who_id": "=Id", "due_date": "=TODAY() + 1"}},
    {"do": "wait", "days": 3}, {"do": "mail", "template": 1, "if": "ISBLANK(ConvertedDate)"}]', 1);
UPDATE flow SET version_id = 1, is_active = 1 WHERE id = 1;

-- 5 December 15:00Z: a lead is made from a form, with nobody yet. The flow starts in the same transaction as the write.
INSERT INTO record (id, object_id, name, created_at, updated_at, created_through) VALUES (1040, 6, 'Sam Ito', '2026-12-05T15:00:00Z', '2026-12-05T15:00:00Z', 'form');
INSERT INTO person (id, first_name, last_name, email, status) VALUES (1040, 'Sam', 'Ito', 'sam@ito.example', 'New');
INSERT INTO endpoint (id, kind, address, name, person_id) VALUES (6, 'email', 'sam@ito.example', 'Sam Ito', 1040);
INSERT INTO flow_run (id, flow_version_id, record_id, state, step, started_at) VALUES (1, 1, 1040, 'running', 0, '2026-12-05T15:00:00Z');
INSERT INTO job (kind, about, run_at) VALUES ('flow_run', '1', '2026-12-05T15:00:00Z');

-- the next request for due work finds a job due, takes it (the lease) and does steps 0, 1 and 2
UPDATE job SET lease_ends_at = '2026-12-05T15:06:00Z' WHERE id = (SELECT id FROM job WHERE failed_at IS NULL AND run_at <= '2026-12-05T15:01:00Z' AND (lease_ends_at IS NULL OR lease_ends_at < '2026-12-05T15:01:00Z') ORDER BY run_at LIMIT 1);
UPDATE record SET owner_id = 2, updated_at = '2026-12-05T15:01:00Z' WHERE id = 1040;   -- Ben's turn: Ana had the last one, and neither is away
INSERT INTO field_history (record_id, field_id, old_value, new_value, changed_at, through) VALUES (1040, 1, NULL, '2', '2026-12-05T15:01:00Z', 'flow: New lead follow-up');
INSERT INTO notification (user_id, kind, record_id, once) VALUES (2, 'assigned', 1040, 'assigned:1040:2');
INSERT INTO record (id, object_id, name, owner_id, created_through) VALUES (1041, 18, 'Call the new lead', 2, 'flow: New lead follow-up');
INSERT INTO task (id, subject, type, due_date, who_id) VALUES (1041, 'Call the new lead', 'Call', '2026-12-06', 1040);
-- step 2 is the wait: the run and its job both say when, and the lease is given back
UPDATE flow_run SET state = 'waiting', step = 3, wake_at = '2026-12-08T15:01:00Z',
  steps_done = '[{"step": 0, "at": "2026-12-05T15:01:00Z", "did": "Gave it to Ben Hale, whose turn it was", "ms": 3}, {"step": 1, "at": "2026-12-05T15:01:00Z", "did": "Made a task", "record_id": 1041, "ms": 4},
    {"step": 2, "at": "2026-12-05T15:01:00Z", "did": "Waiting until 2026-12-08T15:01:00Z", "waiting": "2026-12-08T15:01:00Z", "ms": 0}]' WHERE id = 1;
UPDATE flow SET turns = '{"1": 2}' WHERE id = 1;
UPDATE job SET run_at = '2026-12-08T15:01:00Z', lease_ends_at = NULL WHERE kind = 'flow_run' AND about = '1';

-- the app sleeps, is updated, restarts. Nothing was in memory. On 8 December a tick finds the job due and carries on at step 3.
UPDATE job SET lease_ends_at = '2026-12-08T15:10:00Z' WHERE id = (SELECT id FROM job WHERE failed_at IS NULL AND run_at <= '2026-12-08T15:05:00Z' AND (lease_ends_at IS NULL OR lease_ends_at < '2026-12-08T15:05:00Z') ORDER BY run_at LIMIT 1);
INSERT INTO outbox (purpose, user_id, to_addresses, subject, body) VALUES ('flow', 2, '["sam@ito.example"]', 'Still interested, Sam?', 'Hi Sam, ...');
UPDATE flow_run SET state = 'done', step = 4, wake_at = NULL, ended_at = '2026-12-08T15:05:00Z' WHERE id = 1;
UPDATE flow SET last_run_at = '2026-12-08T15:05:00Z' WHERE id = 1;
DELETE FROM job WHERE kind = 'flow_run' AND about = '1';
```

The wait is two rows, so it survives anything short of losing the file. Had the admin
changed the flow on 6 December, that would have been version 2, and this run would still
have finished on version 1. The mail waits in `outbox` with no mailbox until one is
connected.

### Erase a person

Dana asks to be forgotten. She is contact 1001 and lead 1006; she wrote one mail to Ben,
was copied on Pat's, and has a case with three mails and a colleague's note.

```sql example
CREATE TEMP TABLE her AS SELECT id FROM person WHERE id = 1001 OR contact_id = 1001;
CREATE TEMP TABLE her_address AS SELECT id, address FROM endpoint WHERE person_id IN (SELECT id FROM her);
-- 1. the items she is on with nobody else from outside the company: 1, 3, 4 and 5. Not 2, which Pat wrote. Not 6, a note, which nobody is "on".
CREATE TEMP TABLE her_item AS
  SELECT DISTINCT i.id, i.conversation_id FROM participant p JOIN item i ON i.id = p.item_id
  WHERE p.endpoint_id IN (SELECT id FROM her_address)
    AND NOT EXISTS (SELECT 1 FROM participant o JOIN endpoint e ON e.id = o.endpoint_id
                    WHERE o.item_id = i.id AND e.id NOT IN (SELECT id FROM her_address) AND e.user_id IS NULL
                      AND NOT EXISTS (SELECT 1 FROM company_domain d WHERE d.domain = e.domain));
DELETE FROM item WHERE id IN (SELECT id FROM her_item);
-- 2. her endpoints, and with them what is left of her on other people's mail
DELETE FROM endpoint WHERE id IN (SELECT id FROM her_address);
-- 3. a conversation left with nothing in it goes, unless it is a case's
DELETE FROM conversation WHERE id IN (SELECT conversation_id FROM her_item)
  AND NOT EXISTS (SELECT 1 FROM item WHERE conversation_id = conversation.id)
  AND NOT EXISTS (SELECT 1 FROM support_case WHERE conversation_id = conversation.id);
UPDATE conversation SET item_count = (SELECT count(*) FROM item WHERE conversation_id = conversation.id) WHERE id IN (SELECT conversation_id FROM her_item);
-- 5. her words outside those (before step 4, while the rows still say whose they are)
DELETE FROM form_submission WHERE record_id IN (SELECT id FROM her);
DELETE FROM csat WHERE person_id IN (SELECT id FROM her);
DELETE FROM suspended_mail WHERE from_address IN (SELECT address FROM her_address);
DELETE FROM outbox WHERE EXISTS (SELECT 1 FROM json_each(outbox.to_addresses) j WHERE j.value IN (SELECT address FROM her_address));
-- 4. her records, and by the keys and triggers everything that hung on them
DELETE FROM record WHERE id IN (SELECT id FROM her);
INSERT INTO setup_audit (user_id, area, operation, target) VALUES (1, 'person', 'erased', 'a contact');

INSERT INTO expect (what, ok) VALUES
  ('she is in no table of people', (SELECT count(*) = 0 FROM person WHERE id IN (1001, 1006)) AND (SELECT count(*) = 0 FROM record WHERE id IN (1001, 1006))),
  ('her address is nowhere', (SELECT count(*) = 0 FROM endpoint WHERE address = 'dana@acme.example')),
  ('her mail is gone', (SELECT count(*) = 0 FROM item WHERE id IN (1, 3, 4, 5))),
  ('her mail with Ben was the whole thread, so the thread is gone', (SELECT count(*) = 0 FROM conversation WHERE id = 1)),
  ('Pat''s mail stays, without her on it', (SELECT count(*) = 2 FROM participant WHERE item_id = 2)),
  ('the note a colleague wrote stays', (SELECT count(*) = 1 FROM item WHERE id = 6)),
  ('the case and its conversation stay', (SELECT count(*) = 1 FROM support_case s JOIN conversation c ON c.id = s.conversation_id WHERE s.id = 1010 AND s.contact_id IS NULL AND c.item_count = 1)),
  ('her contact role went, and its registry row with it', (SELECT count(*) = 0 FROM record WHERE id = 1004)),
  ('search no longer finds her', (SELECT count(*) = 0 FROM search WHERE search MATCH 'dana OR reyes')),
  ('nor her words', (SELECT count(*) = 0 FROM item_search WHERE item_search MATCH 'button OR pricing')),
  ('the colleague''s note is still found', (SELECT count(*) = 1 FROM item_search WHERE item_search MATCH 'firefox'));
```

The contact role went by the foreign key on `contact_id`, and its `record` row by the
trigger, inside that cascade. The mail's rows in `item_search` went by `item_unsearch`. What
is left of her is one line in `setup_audit` that names nobody.

## Size, and what stays out of the file

The smallest plan gives the CRM 512 MB of memory and 1 GB of disk for everything: the file,
its search tables, attached files, and SQLite's temporary space. So the schema is built to
keep the file small, and to have nothing in it that grows without a job that trims it.

**What a row weighs** (from `docs/PROOF.md`, with these tables' own SQL):

| | Bytes |
|---|---|
| The registry's row for a record, with its indexes | 246 |
| The registry's row for a detail record (a line item, a campaign member: no owner, no name) | 148 |
| A record in `search` | 56 |
| An account's own row, a dozen standard fields filled | 117 |
| A contact's own row, with its indexes | 160 |
| An account's own row with 20 of 200 custom fields filled as well | 560 |
| An account's own row with all 200 filled | 4,100 |
| So an ordinary record, all told | 420 to 860 |
| A mail of 1,600 bytes of text: its `item` row | 2,245 |
| its two indexes, three participants, its share of a conversation and two links | 310 |
| its row in `item_search` | 200 |
| So a mail, all told | about 2,750: its text and 1,150 more |

So 200,000 ordinary records are 85 to 175 MB, and 1,000 mails of that length are about
2.8 MB: Basic's gigabyte holds 200,000 records and some 250,000 such mails with room for
files. A customer with a wide, full account table or years of mail needs a larger plan, and
Storage says so before the disk is full, from `page_count`, `freelist_count` and the size
of `files/crm`.

**What is never put in the file:**

- The formatted mail and its attachments. They stay at the provider, behind `item.url`
  ("Open in Gmail"). A file comes in only when someone saves it to a record, or a customer
  attaches it to a case, and then its bytes are on disk, once, not in the file.
- The quoted thread under a reply. An item holds what that message added, 32 KB at most.
- Mail with nobody the CRM knows on it, and mail between colleagues. It is never written.
- Mail older than the first sync goes back (`company.mail_days`).
- Calendar events that are not about a record.
- A second copy of any text: `search` and `item_search` keep the index only. `item_search`
  keeps no positions either (`detail = none`), which makes it 13% of the text it indexes and
  not 54%; it finds mail by the words in it, in any order.
- Totals, counts and read models. Reports, the forecast, a campaign's numbers and a board's
  sums are worked out when asked: 130 to 350 ms over 100,000 records.
- A copy of a person's name or email on the rows that point at them.

**What is trimmed, each by a job:** done jobs (at once); sent `outbox` rows and ended
`flow_run` rows (30 days, but for a run a flow that starts once per record keeps); `notification` rows (90 days); `suspended_mail` (14 days);
`import_row` (when the check is accepted); `recent_view` and `recent_work` (the newest 200 a person); the
Recycle Bin (30 days); a removed field's column and a removed object's table (30 days).
`field_history` is written only for fields marked tracked, and `setup_audit` is the one
table kept for good.

**The file gives space back.** It is made with `auto_vacuum = INCREMENTAL`, so the pages a
purge, an emptied outbox or a removed field leave free can be returned to the disk a few at
a time, by a job ([settings and upkeep](#settings-and-upkeep)). `VACUUM`, which needs the
file's size again in free space, is never run. Storage reports used pages, not the file's
length.

### At five million items

The proof built 5 million items, 15 million participants and 1.25 million conversations
(a 2.6 GB file, with short bodies) and ran the CRM against it in 512 MB.

| What | At 5 million items |
|---|---|
| Start, nothing to migrate | 13 ms in the process: the same as empty |
| A record's timeline, 48 items linked | 0.6 ms |
| A record's timeline, 10,056 items linked | 17 ms (40 at worst) |
| `ALTER TABLE item ADD COLUMN` | 6 ms |
| The kit's check of every foreign key after a migration | 37 seconds |
| A migration that adds an index on a text column of `item` | fails: "database or disk is full" (SQLite sorts in `/tmp`, which is 64 MB) |
| The same with SQLite's temporary files under the data folder | 80 seconds, the check included |

What follows from it, in the schema and around it:

- **Reads hold.** A timeline is one range of `conversation_link_record` and, for each
  conversation, one range of `item_conversation`, sorted for the newest 50. Nothing reads
  `item` whole: there is no query on it without a conversation, a `ref` or an id, and no
  count of it (Storage uses SQLite's own statistics).
- **llocal waits one minute for a new version to answer.** After any start that applied a
  migration, the kit checks every foreign key in the file: 7 seconds for each million items
  here, most of it `participant`'s two keys. Past about 8 million items no upgrade that has
  a migration could start in time, whatever the migration does. The foreign keys stay,
  because they are what makes deleting, merging and erasing safe. The ceiling is the kit's
  to lift, by checking only what a migration could have broken
  ([settings and upkeep](#settings-and-upkeep)), and it must be lifted before a customer
  nears it: a support desk of twenty writes 5 million items in two to three years.
- **A migration never builds an index on, or rewrites, `item`, `participant`,
  `conversation_link` or `field_history`.** If a later version needs an index on one of
  them, it is made after the start, by a job, where the minute does not apply.
- **SQLite's temporary files go under the data folder** (the kit sets `SQLITE_TMPDIR`
  before it opens the file), so a large sort or an index being built is bounded by the
  disk and not by 64 MB of memory.
- **Anything over many rows is done in slices** by a job: a backfill a week at a time,
  retention, a picklist value renamed, a team's records handed on. One statement over
  100,000 wide rows needed more temporary space than `/tmp` had; in slices of 5,000 it ran.
- **Loading slows as indexes outgrow memory.** The 5 million items took 50 minutes to make
  on one CPU, a third of it at the end. Import and backfill are jobs for that reason, and
  show their progress.

## Settings and upkeep

How the file is opened and kept. Most of it is the kit's, which makes the file, opens it and
runs the migrations. Where the kit falls short the CRM does what an app can (`main.go`).

| Setting | Value | Set by |
|---|---|---|
| `auto_vacuum` | `INCREMENTAL`. It can be chosen only when the file is made, before its first table | the kit |
| `journal_mode` | `WAL` | the kit |
| `synchronous` | `NORMAL`: safe with WAL, and about half the fsyncs under gVisor | the kit |
| `foreign_keys` | on, migrations included | the kit |
| `busy_timeout` | 5000 | the kit |
| `journal_size_limit` | 67108864: the `-wal` file is cut back to 64 MB after a checkpoint | the kit |
| `secure_delete` | `FAST`: an erased person's bytes are not left in pages reused in place | the kit |
| `cache_size` | `-8000` (8 MB) a connection, with 4 to 6 connections at most | the kit |
| `temp_store` | `FILE`, with `SQLITE_TMPDIR` the data folder's `tmp`, emptied at each start and counted in Storage | the kit |
| `page_size`, `mmap_size`, `wal_autocheckpoint` | 4096, 0 and 1000: SQLite's own | nobody |

Every per-connection setting goes in the kit's connection string: a `PRAGMA` run through the
pool reaches one connection of it.

The jobs that keep the file:

- **Space back.** While `freelist_count` is over a tenth of `page_count`, a job runs
  `PRAGMA incremental_vacuum(2000)` a slice at a time, at a quiet hour.
- **Checkpoints.** After each slice of an import, and from the tick whenever the `-wal`
  file is over 64 MB, `PRAGMA wal_checkpoint(TRUNCATE)`. No read stays open longer than
  about a second, or checkpoints never catch up.
- **Statistics.** `PRAGMA optimize = 0x10002` at start, and `PRAGMA analysis_limit = 400;
  PRAGMA optimize;` daily and after an import. Without them the planner guesses between the
  partial indexes on `record`.
- **Search.** `('merge', 500)` on both search tables each tick after a load; never
  `'optimize'`.
- **A large job's cache.** An import or an index being built holds one connection
  (`db.Conn`), sets `cache_size = -65536` on it and sets it back after: a million rows went
  into an index in 21 s with 64 MB of cache and in 60 s with 2 MB.
- **A slice is bounded by time**, about 200 ms, never by a count of rows.

**Done by the kit** (v0.4.1): the file made with `auto_vacuum = INCREMENTAL`; every
connection's settings in its connection string; migrations run with foreign keys on where
they say `-- kit: foreign_keys=on`, and after one that rebuilds tables only the tables named
by `-- kit: foreign_key_check=..` are checked, not the whole file; `SQLITE_TMPDIR` set to the
data folder's emptied `tmp` before the file opens; connections opened with the SQLite driver
an app registers functions on, so the formula language's functions (`base/formula/FORMULAS.md`) reach every
one, a roll-up's filter worked out inside a write included; a statement whose request is cut
off stopped and its connection left as it was found; and the people and groups kept as
[kept by the kit](#kept-by-the-kit) says. A later migration of the CRM's that adds or
changes rows without rebuilding a table starts `-- kit: foreign_keys=on`.

**Asked of the kit**, a change only the kit can make:

1. It lets a read-only transaction (`sql.TxOptions{ReadOnly: true}`) start without the one
   writer. Until then the engine reads with single statements.

## Decided otherwise

Where a reader of this schema asked for something and it was done another way, or a
question left open was settled, and why.

- **Who may read mail** is [the rule above](#who-may-read-what): placed means read on every
  record it was placed on, matched means read on any record it is matched to. Mail synced
  from a person's own mailbox is shared or kept to them by a company setting
  (`company.personal_mail`), applied as `private_user_id` when it is synced; its default is
  chosen later. A `domain` link alone lets nobody read.
- **`participant` keeps its real foreign keys.** Deleting, merging and erasing lean on them.
  The whole-file check they slow is the kit's to narrow, above.
- **The registry keeps its weight**: it buys one id space, the bin, and real keys from
  everything that hangs on a record. `last_activity_at` is on it.
- **Anyone who may change a record may put it with any team Setup lets hold its object**,
  their own or not: that is how a case is handed to another team.
- **A unique value stays taken while its record is in the bin**, where a reader asked for
  it to be freed and the restore refused: a unique index is on the object's own table,
  which has no `deleted_at`. A detail row deleted by itself is deleted for good, so it holds
  nothing.
- **Erase removes more mail than asked**: every item the person is on with nobody else from
  outside the company, not only the items left with no participant. A mail between them
  and a colleague holds their words, and the colleague's participant row would keep it.
- **`record.name` folds case with `NOCASE` and has no folded copy.** `NOCASE` folds the 26
  letters, so a name that starts with an accented or non-Latin letter sorts after Z, in its
  own script's order. Type-ahead, which must match whatever the case and accents, goes
  through `search`'s prefix query; a folded copy would buy only that order, at some 20 bytes
  a record.
- **The time check is `x IS strftime('%Y-%m-%dT%H:%M:%SZ', x)`, not a `GLOB`.** It takes the
  same form and also refuses a month or a day that does not exist.
- **`item.ref_key` may be NULL**: a note has no outside key.
- **Staging is in `$LLOCAL_DATA/files/import/`, not in `tmp`**, which is emptied at each start;
  a staged import outlives a restart.
- **A removed column is renamed `gone_<field id>__c`**, not `_gone_..`: names that start
  with `_` are the kit's and the catalog's.
- **The private filter is counted as one query of two arms**, which SQLite answers as a
  union of the two indexes' ids: 8 ms in the proof. Two counts added were 4.5 ms, and count
  twice a record that is with a person and a team.
- **An event's attendees and a meeting's participants stay two tables**: who was asked, and
  who was there.
- **An opportunity's amount is a `rollup` in its column's comment**, where it said
  `currency`: its catalog row is a roll-up, as the worked example's is, and the test holds a
  column's comment to its field's type.
- **A roll-up that may be typed over is found by name**, the checkbox `has_manual_<its
  name>` beside it, so the engine has no line about opportunities and an admin's own
  roll-up can have the same.
- **A list view's path is a list of field ids**, where the JSON had only single ids: a
  column or a filter on a field of the record looked up to (`Account.Industry`) has to be
  saved somehow, and ids keep a rename from breaking it.
- **The page is SQLite's to choose, not the builder's by a count**: the two arms are
  written as this document has them and the planner picks between the order's index and
  the two owner indexes, which measured faster than counting first.
- **Recently viewed is trimmed by the write that adds to it**, not by a job: one statement
  on an index, and one job fewer.
- **A record merged away is deleted for good, not binned**: everything that hung on it has
  moved to the one that stays, which may need a unique value it held.
- **A picklist with no values takes any text**: `campaign_member.status` is a picklist whose
  values are another table's rows, and a list an admin has not filled yet should not refuse
  every record.
- **Record access does not pass through a formula; field hiding does.** A formula that reads
  a looked-up record shows its value even to someone who could not open that record, as in
  Salesforce: it is the record's own field. One that reads a hidden field is hidden.
- **A roll-up shows the true total** to anyone who may read it, over records they may not
  open: a count of an account's deals is a fact about the account.
- **Deleting a record bins what belongs to it** even where the person could not change those
  records themselves: delete on the parent is what it takes.
- **`was` stays optional on a change**: the screens send it; an agent or an import may leave
  it out, and the last write wins, with history kept.
- **A unique value says another record has it** even to someone who may not read that
  record; it names the record only to those who may. Uniqueness cannot be kept otherwise.
- **Teams own only what Setup says**, per object (`team_object`), and none ships: a team is a
  queue once an Admin makes it one.
- **A thread placed on a record in the bin is still that record's**, where the SQL first
  written here let it go: the rule skipped binned records, so a note on a deleted private
  deal would have been read by anyone who reads its account.
- **Erase is a job in slices**, where it was written as one transaction: a person with years
  of mail would hold the one writer for seconds.
- **A note's mentions are given by the composer as people's numbers**, not found in its text:
  a name typed after @ is not a key, and the server checks each may read the record.
- **Tag names are a shared word list**: anyone signed in sees which tags exist, as they see a
  picklist's values, but never what a tag is on beyond what they may read.
