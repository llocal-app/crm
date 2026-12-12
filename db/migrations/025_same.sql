-- Records that are the same person or company: the rules that say so, the normalised values
-- they compare, the pairs waiting for a person, the pairs a person said are not the same, and
-- every merge with what it needs to be taken apart again.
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

-- A merge a rule made by itself is a line in the bell, with Undo on it. The kinds are a check
-- of the table's, so the table is made again with its rows; the outbox's key to it keeps its name.
PRAGMA legacy_alter_table = ON;
ALTER TABLE notification RENAME TO notification_was;
CREATE TABLE notification (
  id          INTEGER PRIMARY KEY,
  user_id     INTEGER NOT NULL REFERENCES _user(id),
  kind        TEXT NOT NULL CHECK (kind IN ('assigned', 'mentioned', 'followed', 'task_due', 'approval', 'sla_warning', 'sla_breach', 'flow', 'import', 'failed_job', 'report', 'merged')),
  record_id   INTEGER REFERENCES record(id) ON DELETE CASCADE,
  report_id   INTEGER REFERENCES report(id) ON DELETE CASCADE,
  actor_id    INTEGER REFERENCES _user(id),
  body        TEXT NOT NULL DEFAULT '',
  once        TEXT,
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  read_at     TEXT CHECK (read_at IS strftime('%Y-%m-%dT%H:%M:%SZ', read_at)),
  mailed_at   TEXT CHECK (mailed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', mailed_at))
) STRICT;
INSERT INTO notification SELECT id, user_id, kind, record_id, report_id, actor_id, body, once, created_at, read_at, mailed_at FROM notification_was;
DROP TABLE notification_was;
PRAGMA legacy_alter_table = OFF;
CREATE INDEX notification_user ON notification (user_id);
CREATE UNIQUE INDEX notification_once ON notification (user_id, once) WHERE once IS NOT NULL;
CREATE INDEX notification_record ON notification (record_id) WHERE record_id IS NOT NULL;
CREATE INDEX notification_report ON notification (report_id) WHERE report_id IS NOT NULL;
CREATE INDEX notification_unread ON notification (user_id, record_id) WHERE read_at IS NULL;

-- A merge taken apart again says so in the record's history.
DROP TRIGGER field_history_values;
DROP TRIGGER field_history_values_changed;
CREATE TRIGGER field_history_values BEFORE INSERT ON field_history
  WHEN NEW.event NOT IN ('changed', 'deleted', 'restored', 'converted', 'merged', 'unmerged', 'approval')
  BEGIN SELECT RAISE(ABORT, 'field_history: an event that is not allowed'); END;
CREATE TRIGGER field_history_values_changed BEFORE UPDATE OF event ON field_history
  WHEN NEW.event NOT IN ('changed', 'deleted', 'restored', 'converted', 'merged', 'unmerged', 'approval')
  BEGIN SELECT RAISE(ABORT, 'field_history: an event that is not allowed'); END;

-- What every CRM starts with: an address is one person; the rest goes to a person to decide.
INSERT INTO _same_rule (object_id, name, parts, does, sureness, is_standard, swept_at)
SELECT o.id, r.name, json_array(json_object('fields', (SELECT json_group_array(f.id) FROM _field f JOIN json_each(r.fields) j ON j.value = f.name
    WHERE f.object_id IN (o.id, o.base_id, (SELECT id FROM _object WHERE name = 'record')) AND (f.only_for_id IS NULL OR f.only_for_id = o.id) AND f.removed_at IS NULL), 'how', r.how)), r.action, r.sureness, 1, CASE WHEN EXISTS (SELECT 1 FROM record x WHERE x.object_id = o.id) THEN NULL ELSE strftime('%Y-%m-%dT%H:%M:%SZ', 'now') END
FROM (SELECT 'lead' AS object, 'Same email' AS name, '["email"]' AS fields, 'email' AS how, 'merge' AS action, 100 AS sureness
  UNION ALL SELECT 'lead', 'Same phone', '["phone", "mobile"]', 'phone', 'ask', 80
  UNION ALL SELECT 'contact', 'Same email', '["email"]', 'email', 'merge', 100
  UNION ALL SELECT 'contact', 'Same phone', '["phone", "mobile"]', 'phone', 'ask', 80
  UNION ALL SELECT 'account', 'Same website', '["website"]', 'domain', 'ask', 85
  UNION ALL SELECT 'account', 'Same name', '["name"]', 'company', 'ask', 75) r
JOIN _object o ON o.name = r.object;
-- Two-part rules: a name together with where the person is.
INSERT INTO _same_rule (object_id, name, parts, does, sureness, is_standard, swept_at)
SELECT o.id, r.name, json_array(
    json_object('fields', json_array((SELECT f.id FROM _field f WHERE f.object_id = o.base_id AND f.name = 'name')), 'how', 'name'),
    json_object('fields', json_array((SELECT f.id FROM _field f WHERE f.object_id = o.base_id AND f.name = r.field AND (f.only_for_id IS NULL OR f.only_for_id = o.id))), 'how', r.how)),
  'ask', 70, 1, CASE WHEN EXISTS (SELECT 1 FROM record x WHERE x.object_id = o.id) THEN NULL ELSE strftime('%Y-%m-%dT%H:%M:%SZ', 'now') END
FROM (SELECT 'lead' AS object, 'Same name at the same company' AS name, 'company' AS field, 'company' AS how
  UNION ALL SELECT 'contact', 'Same name at the same account', 'account_id', 'exact') r
JOIN _object o ON o.name = r.object;
