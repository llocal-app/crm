# The proof

Before the schema was written, a throwaway app was built on the published kit to show that
what the design leans on holds: custom fields and objects made at run time, an upgrade over
them, a failed upgrade put back, a copy carried to another install, and the speeds and
sizes that decide how the tables are laid out. This is what was measured, and how. The
proof's code was thrown away; `SCHEMA.md` cites these figures.

Measured on 2026-12-05.

## What ran where

- **The app:** one Go server on `llocal.app/kit` v0.1.9, which brings SQLite 3.49.1
  (`modernc.org/sqlite` v1.37.0, pure Go). It had a registry table (`record`), a catalog
  (`_object`, `_field`), `account` and `person`, and endpoints that made custom objects and
  fields, loaded rows, timed queries and reported sizes. Everything it wrote went through
  the kit's `app.DB`, so through the kit's one writer.
- **The container:** as llocal's smallest size runs an app. A static Linux binary in an
  image built from nothing, run with `--memory=512m --memory-swap=512m --cpus=1
  --read-only --tmpfs /tmp:size=64m`, `/data` on a Docker volume. llocal gives 512 MB of
  swap as well; none was allowed here.
- **The machine:** a Mac (Intel, 16 threads) with Docker Desktop 29.9.3. Not the same as
  llocal: there the app runs under gVisor on an ARM server, where file reads and writes cost
  more. Times here say what is cheap and what is dear, not what a customer will see to the
  millisecond.
- **Start time** is given two ways: from `docker run` until `/healthz` answers (which
  includes Docker making the container), and inside the process, from its first line to
  ready to listen.
- Three side experiments, marked "on the Mac", ran the same SQLite build outside the
  container, for query plans and sizes rather than times.

## What was asked, and what happened

| Asked | Result |
|---|---|
| 200 custom fields and 5 custom objects made at run time through the kit's one writer | Done. Each field is one transaction: a `_field` row and `ALTER TABLE .. ADD COLUMN` (and `CREATE INDEX` for a lookup). 200 fields took 452 ms in all, 2 ms each at the median, 22 ms at worst. An object (`_object` row and `CREATE TABLE`) took 3 ms |
| 100,000 rows, one with a custom lookup pointing at nothing | 100,000 accounts each with a registry row, 20,000 people, 10,001 rows in the custom objects; one custom-object row's `account__c` holds an id no account has |
| An upgrade whose migration adds a standard column, a table and an index, and that the upgrade starts | It starts: 513 ms from `docker run` to healthy, 282 ms in the process, of which the migration and the kit's check of every foreign key were 280. The stray custom lookup is still there afterwards and stops nothing, because it is not a foreign key |
| The control | The same stray id put into a real foreign key (`person.account_id`): the same upgrade refuses to start, with the kit's `migrations left rows in person that point at rows that do not exist` |
| Reconcile runs twice | With everything in place it made nothing, twice: 2.8 ms and 2.3 ms. It runs at every start (3 to 6 ms) |
| Start in under 2 seconds in 512 MB | 250 to 360 ms from `docker run` to healthy over ten cold starts on the 100,000-row file; 6 to 10 ms in the process (migrate 3, reconcile 3 to 5, catalog 1). 12 MB of memory after start. The same on a 410 MB file and on a 2.6 GB one (13 ms): start does not grow with the data when there is nothing to migrate |
| A version made to fail restores cleanly through a copy of `/data` taken before the switch | Three ways, each as llocal's runner does it (stop the old version, copy `/data` aside, start the new one; when it never answers, empty `/data`, copy back, start the old one). A migration that fails after an earlier one committed; a version that rewrites half the accounts, deletes a custom table's rows and exits; a version that does the same and hangs in the middle of a write until it is killed. Each left changes in `/data` (a 2 to 69 MB write-ahead log beside the file). After each restore the file's SHA-256 was the snapshot's, and every table's row count, a sum over the accounts, the schema, `integrity_check` and `foreign_key_check` were what they were before the switch. The old version was back up in about 255 ms |
| A copy of `/data` dropped into a fresh install rebuilds every custom table | Three ways. (a) The whole folder into a fresh install: it starts in 8 ms with all 5 custom tables, 211 columns and every row; reconcile makes nothing. (b) Only the rows, copied by table and column name into a fresh file that has only the standard tables (how llocal's own data copy moves a SQLite file): the catalog's rows arrive, the next start's reconcile makes 5 tables, 215 columns and 6 indexes from them in 180 ms, and a second copy then fills them; counts and sums match the source. (c) A custom table and a custom column dropped from the file behind the catalog's back: the next start puts them back (empty) |
| FTS5 in the kit's SQLite build | Yes: `sqlite_compileoption_used('ENABLE_FTS5')` is 1 and a table was made, filled and searched. `ENABLE_DBSTAT_VTAB`, `ENABLE_MATH_FUNCTIONS` and JSON are in too; `MAX_COLUMN` is 2000 |

Nothing that was asked failed.

## Lists and filters on 100,000 rows with 200 custom columns

Each query was run 30 times with changing values, through the kit's pool. Every list joins
the account to its registry row and leaves out deleted records. "Sparse" has 20 of the 200
custom fields filled on each row; "dense" has all 200. Times are the median, then the 95th
percentile, in ms.

| The read | Sparse | Dense |
|---|---|---|
| First 50 by name (an index) | 0.28, 0.32 | 0.34, 0.44 |
| The same with no registry join | 0.17, 0.28 | 0.23, 0.30 |
| The next page by key (`name > ?`) | 0.39, 0.69 | 0.73, 1.11 |
| Page 1,000 by `OFFSET 50000` | 90, 105 | 120, 177 |
| First 50 by `updated_at`, no index for it | 50, 64 | 214, 240 |
| The same once the registry has `(object_id, updated_at)` | | 0.2 to 0.5 |
| Filter on a standard column, by name | 1.4, 1.7 | 35, 41 |
| Filter on a custom picklist that 1 row in 100 matches, by name | 11, 16 | 16, 23 |
| Filter on a custom text nothing matches, by name: reads every row | 219, 238 | 311, 338 |
| Filter and sort on the last custom date column, no index | 104, 132 | 266, 289 |
| Name contains (`LIKE '%x%'`), by name | 1.5, 5.1 | 1.4, 2.2 |
| Count all, joined to the registry | 21, 27 | 130, 145 |
| Count all from the registry alone | | 14 |
| "Mine": one owner in 50, by name | 4.9, 6.4 | 7.1, 8.9 |
| Owned by any of 8 people, newest first | 51, 61 | 64, 79 |
| The same once the registry has `(object_id, updated_at)` | | 0.14 |
| A report: group by industry, count and sum, every row | 130, 143 | 333, 363 |
| The same with no registry join | 114, 128 | 252, 272 |
| A report: group by owner and a custom field, 5,000 groups | 160, 180 | 348, 385 |
| One record, every column, by id | 0.40, 0.50 | 0.47, 0.60 |
| An account's people (a standard lookup) | 0.04, 0.09 | 0.04, 0.07 |
| An account's custom-object rows (a custom lookup, indexed) | 0.03, 0.05 | 0.08, 0.16 |
| Custom-object rows with their account's name | 0.14, 0.21 | 0.17, 0.42 |

What this says:

- A page of a list is under a millisecond when an index gives its order, with or without
  200 custom columns. The registry join costs about 0.1 ms a page.
- Paging by `OFFSET` gets slower with depth; paging by key does not.
- A filter or sort with no index reads every row: 0.2 to 0.3 seconds at this size. That is
  what "filtered often" is for.
- A report over all 100,000 rows is 0.13 to 0.35 seconds.
- Inside an app's limits (a Linux container of 512 MB with no swap and one CPU, `GOMEMLIMIT=400MiB`,
  the engine's large-file test run there on 2026-12-06), the report over 100,000 accounts grouped two
  by one with three figures answered in 1.34 seconds, and the test's peak memory, the file's page
  cache included, was 212 MB. On one CPU in that container some single reads ran a few
  milliseconds over the limits the test holds them to on a computer.
- Counts and "newest first" belong to the registry: asked of it alone they are 14 ms and
  under 1 ms; asked through the wide table they are ten to a thousand times slower.

## The file's size

| | Size |
|---|---|
| 100,000 accounts (20 of 200 custom fields filled), 20,000 people, 10,001 custom rows, their registry rows | 73 MB |
| of which the `account` table | 56 MB: 562 bytes an account |
| The same after every one of the 200 fields was filled in place | 430 MB |
| of which the `account` table | 411 MB: 4,106 bytes an account |
| A search table (FTS5) over the 120,000 names with a few words each, keeping a copy of the text | 17 MB; 32 MB with 2- and 3-letter prefix indexes; 13 MB with `detail = none`; 46 MB with trigrams |

With `SCHEMA.md`'s own tables filled with made-up rows (on the Mac): the registry is 336
bytes a record with its five indexes, about 130 of them the three 32-character ids of
people, and 165 for a detail record with no owner and no name; an account with a dozen
fields is 117; a contact 160; a contentless row in `search` 56. A mail of 1,600 bytes of text is 2,245 bytes in `item`, 310 in its indexes, participants
and links, and in `item_search` 869 with word positions or 202 without.

Measured again once people were integers, the shape `SCHEMA.md` settled on (on the Mac,
200,000 rows each): the registry is 246 bytes a record with its indexes and 148 a detail
record, and a unique index of `item` on the first 64 bits of each Message-ID's SHA-256 is
19 bytes an entry.

The file never shrinks: the kit makes it without auto-vacuum. After the trial search tables
were dropped the file was still 208 MB, 126 MB of it pages free inside it.

## Changing a table at that size

| Statement, on the 100,000-row account table | Sparse | Dense |
|---|---|---|
| `ALTER TABLE .. ADD COLUMN` (20 times) | 2.4 ms each | 3.1 ms each |
| `ADD COLUMN .. NOT NULL DEFAULT ''` | 2.5 ms | 2.7 ms |
| `RENAME COLUMN` | 3.9 ms | 5.1 ms |
| `CREATE INDEX` on a custom column | 119 ms | 274 ms |
| `CREATE UNIQUE INDEX .. WHERE x IS NOT NULL` | 125 ms | 278 ms |
| `DROP INDEX` | 2.5 ms | 2.5 ms |
| `ALTER TABLE .. DROP COLUMN` | 0.9 to 1.2 s | 3.5 to 6.2 s |
| `DROP COLUMN` of a column that has an index | refused until the index is dropped | the same |
| `UPDATE account SET one_column = NULL`, every row | 1.0 s | 5.7 s |
| A read started while a `DROP COLUMN` ran | 2.3 ms | 2.6 ms |

Adding is free; dropping rewrites every row and holds the one writer while it does. The kit
gives a waiting write 5 seconds, so a 6-second drop makes other people's saves fail. Readers
are not held up.

## Keeping search current

A thousand one-row writes, each its own transaction, took 1.14 s; with the row's search
entry deleted and written again in the same transaction, 1.89 s: 0.75 ms more a write. A
contentless table with `contentless_delete = 1` takes a delete and a replace by id (on the
Mac).

## Four things that were not asked and matter

**SQLite's temporary files are in `/tmp`, which is 64 MB.** A statement that needs more
fails with `database or disk is full`, though the disk is not. An export of all 100,000
dense accounts sorted by a column with no index failed that way; so did one `UPDATE .. FROM`
over 100,000 wide rows (in slices of 5,000 it ran); so did `CREATE INDEX` on a text column
of 5 million rows, inside a migration, which means that upgrade could never start. Three
ways round were tried on the same export: `PRAGMA temp_store = MEMORY` on the connection
(7.8 s, and the container reached its 512 MB); `PRAGMA temp_store_directory` (11.2 s, and it
is deprecated); and `os.Setenv("SQLITE_TMPDIR", <data folder>/tmp)` before `kit.New()` (7.4
s), which also covers migrations. The kit now does the last.

**The kit's sweep of unused files reads the whole database.** Once one file that
`app.SaveFile` made is in `/data/files`, the kit looks through every text column of every
table for names still in use: at start, a minute after any write, and hourly. On the 430 MB
file that took 66 seconds of the one CPU. With no such file it does nothing. The CRM keeps
its files in a folder of its own, which the sweep does not list.

**The kit's foreign key check grows with the file.** It runs after any start that applied a
migration. See the next section.

**How the private filter is written decides its speed** (on the Mac, 300,000 registry rows
with 32-character owner ids, 100,000 of the object asked for). "Owned by one of six people or
by one of two teams", counted:

| Written as | Plan | Time |
|---|---|---|
| `object = ? AND not deleted AND (owner IN (..) OR team IN (..))` | walks every record of the object | 720 to 890 ms |
| `(object = ? AND not deleted AND owner IN (..)) OR (object = ? AND not deleted AND team IS NOT NULL AND team IN (..))` | `MULTI-INDEX OR`: both indexes | 8 ms |
| Two counts added, one for each index | two index ranges | 4.5 to 5 ms |

A page of 50 in name or newest-first order, with that filter, walked the order's index and
tested each row: 1.3 to 4.5 ms when an eighth of the rows are visible, 14 ms for a reader
with fewer. A partial index (`WHERE x IS NOT NULL`) is used for a foreign key's child rows:
deleting 20 parents of a 500,000-row child took 7.0 s with no index, 40 ms with a partial
one, 92 ms with a full one.

## At five million items

A copy of the sparse data was given the talk tables with real foreign keys and 5 million
items of 300 bytes, 4 to a conversation, 3 participants each, every conversation linked to
a record; one record was given 10,056 items.

| | |
|---|---|
| Making them, in transactions of 20,000 conversations | 50 minutes on the one CPU: about 7,500 rows a second overall, slowing as the indexes outgrew memory |
| The file | 2.6 GB |
| Start, nothing to migrate | 486 ms from `docker run`; 13 ms in the process |
| A timeline's newest 50 for a record with 48 items | 0.6 ms (5.8 at worst) |
| The same for the record with 10,056 items | 17 ms (40 at worst) |
| `ALTER TABLE item ADD COLUMN` | 6 ms |
| The kit's check of every foreign key in the file | 36.9 s |
| An upgrade: a column, an index on an integer column of `item`, then the check | 65 s to healthy |
| An upgrade: an index on a 20-character text column of `item`, temporary files in `/tmp` | never starts: `database or disk is full` |
| The same with temporary files under `/data` | 80 s to healthy |

llocal's runner waits one minute for a new version to answer. At this size the check alone
is over half of it, and either index puts the start past it. On the Mac, the same load of a
million rows into an index in random order took 60 s with SQLite's own cache at the kit's 2
MB and 21 s at 64 MB, so a job that loads a great deal should raise it on its connection.
