-- Fields of several records, of a length of time and of an exact number: a field's types are a
-- check of the table's, so the table is made again with its rows. A choice may sit under another.
PRAGMA legacy_alter_table = ON;
ALTER TABLE _field RENAME TO _field_was;
DROP INDEX _field_named;
DROP INDEX _field_is_name;
CREATE TABLE _field (
  id                    INTEGER PRIMARY KEY,
  object_id             INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,
  name                  TEXT NOT NULL,              -- the field's name everywhere: 'close_date', 'renewal_date__c'
  column_name           TEXT,                       -- its column: given once, never renamed. NULL: a formula has none
  alias                 TEXT,                       -- Salesforce's name for it where no rule gives it: 'StageName' for stage_id
  only_for_id           INTEGER REFERENCES _object(id),   -- on a shared table: the one object that has this field
  label                 TEXT NOT NULL,
  help                  TEXT NOT NULL DEFAULT '',
  type                  TEXT NOT NULL CHECK (type IN ('text', 'long_text', 'rich_text', 'number', 'currency', 'percent', 'date', 'datetime',
                          'checkbox', 'picklist', 'multi_picklist', 'email', 'phone', 'url', 'lookup', 'stage', 'auto_number', 'formula', 'rollup',
                          'multi_lookup', 'duration', 'decimal')),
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
  formula_type          TEXT CHECK (formula_type IN ('text', 'number', 'currency', 'percent', 'date', 'datetime', 'checkbox')),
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
INSERT INTO _field SELECT id, object_id, name, column_name, alias, only_for_id, label, help, type, length, scale, lookup_object_id, on_delete, values_field_id, controlling_field_id, converts_to_id, format, next_number, formula, formula_type, rollup_fn, rollup_object_id, rollup_lookup_id, rollup_field_id, rollup_filter, default_value, is_required, is_unique, is_indexed, is_tracked, is_searchable, is_name, is_read_only, is_custom, removed_at, created_at, created_by FROM _field_was;
DROP TABLE _field_was;
PRAGMA legacy_alter_table = OFF;

ALTER TABLE _picklist_value ADD COLUMN parent_id INTEGER REFERENCES _picklist_value(id);

CREATE TABLE field_link (
  field_id   INTEGER NOT NULL REFERENCES _field(id) ON DELETE CASCADE,
  target     INTEGER NOT NULL,
  record_id  INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  PRIMARY KEY (field_id, target, record_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX field_link_record ON field_link (record_id, field_id);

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
