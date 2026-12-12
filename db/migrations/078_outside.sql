-- Outside systems, both ways. A flow may start when a record is deleted or restored, or at
-- any change of it (made, changed, deleted or restored): the trigger's kinds are a check of
-- the table's, so the table is made again with its rows. A flow's call outside is a delivery
-- kept until it is answered, tried again by itself for about a day; an address that fails
-- for a day is paused until an Admin starts it again. An address that takes data in writes
-- the records what arrives there says, and keeps a log of it. A key lets a machine call the
-- CRM's API with one of the CRM's roles; only its hash is kept.
PRAGMA legacy_alter_table = ON;
ALTER TABLE flow_version RENAME TO flow_version_was;
CREATE TABLE flow_version (
  id              INTEGER PRIMARY KEY,
  flow_id         INTEGER NOT NULL REFERENCES flow(id) ON DELETE CASCADE,
  number          INTEGER NOT NULL,
  trigger_kind    TEXT NOT NULL CHECK (trigger_kind IN ('made', 'changed', 'made_or_changed', 'field_becomes', 'date_near', 'time_of_day', 'form', 'mail_on_case', 'activity', 'response_time', 'by_hand', 'deleted', 'restored', 'any_change')),
  trigger_detail  TEXT NOT NULL DEFAULT '{}',
  criteria        TEXT NOT NULL DEFAULT '',
  runs            TEXT NOT NULL DEFAULT 'each' CHECK (runs IN ('each', 'once', 'day', 'week')),
  stop_when       TEXT NOT NULL DEFAULT '',
  run_by          TEXT NOT NULL DEFAULT '[]',
  steps           TEXT NOT NULL DEFAULT '[]',
  created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by      INTEGER REFERENCES _user(id),
  UNIQUE (flow_id, number)
) STRICT;
INSERT INTO flow_version (id, flow_id, number, trigger_kind, trigger_detail, criteria, runs, stop_when, run_by, steps, created_at, created_by)
  SELECT id, flow_id, number, trigger_kind, trigger_detail, criteria, runs, stop_when, run_by, steps, created_at, created_by FROM flow_version_was;
DROP TABLE flow_version_was;
PRAGMA legacy_alter_table = OFF;

ALTER TABLE webhook ADD COLUMN failing_since TEXT CHECK (failing_since IS strftime('%Y-%m-%dT%H:%M:%SZ', failing_since));
ALTER TABLE webhook ADD COLUMN paused_at TEXT CHECK (paused_at IS strftime('%Y-%m-%dT%H:%M:%SZ', paused_at));

CREATE TABLE delivery (
  id           INTEGER PRIMARY KEY,
  webhook_id   INTEGER NOT NULL REFERENCES webhook(id) ON DELETE CASCADE,
  ref          TEXT NOT NULL,
  flow_run_id  INTEGER REFERENCES flow_run(id) ON DELETE SET NULL,
  record_id    INTEGER REFERENCES record(id) ON DELETE SET NULL,
  about        TEXT NOT NULL DEFAULT '',
  body         TEXT NOT NULL,
  state        TEXT NOT NULL CHECK (state IN ('sent', 'waiting', 'held', 'failed')),
  tries        INTEGER NOT NULL DEFAULT 0,
  status       INTEGER,
  error        TEXT NOT NULL DEFAULT '',
  created_at   TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  tried_at     TEXT CHECK (tried_at IS strftime('%Y-%m-%dT%H:%M:%SZ', tried_at)),
  next_at      TEXT CHECK (next_at IS strftime('%Y-%m-%dT%H:%M:%SZ', next_at))
) STRICT;
CREATE UNIQUE INDEX delivery_ref ON delivery (ref);
CREATE INDEX delivery_webhook ON delivery (webhook_id, id);
CREATE INDEX delivery_run     ON delivery (flow_run_id) WHERE flow_run_id IS NOT NULL;
CREATE INDEX delivery_record  ON delivery (record_id) WHERE record_id IS NOT NULL;

CREATE TABLE inbound (
  id           INTEGER PRIMARY KEY,
  name         TEXT NOT NULL UNIQUE,
  object_id    INTEGER NOT NULL REFERENCES _object(id),
  mode         TEXT NOT NULL CHECK (mode IN ('create', 'update', 'upsert')),
  key_field    TEXT NOT NULL DEFAULT '',
  mapping      TEXT NOT NULL DEFAULT '[]',
  role         TEXT NOT NULL,
  token_hash   BLOB NOT NULL UNIQUE,
  signature    TEXT NOT NULL DEFAULT '',
  secret       BLOB,
  created_at   TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by   INTEGER REFERENCES _user(id),
  arrived_at   TEXT CHECK (arrived_at IS strftime('%Y-%m-%dT%H:%M:%SZ', arrived_at))
) STRICT;

CREATE TABLE inbound_log (
  id          INTEGER PRIMARY KEY,
  inbound_id  INTEGER NOT NULL REFERENCES inbound(id) ON DELETE CASCADE,
  arrived_at  TEXT NOT NULL CHECK (arrived_at IS strftime('%Y-%m-%dT%H:%M:%SZ', arrived_at)),
  outcome     TEXT NOT NULL CHECK (outcome IN ('made', 'changed', 'refused')),
  record_id   INTEGER REFERENCES record(id) ON DELETE SET NULL,
  said        TEXT NOT NULL DEFAULT '',
  body        TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX inbound_log_inbound ON inbound_log (inbound_id, id);
CREATE INDEX inbound_log_record  ON inbound_log (record_id) WHERE record_id IS NOT NULL;

CREATE TABLE machine_key (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL,
  role        TEXT NOT NULL,
  hash        BLOB NOT NULL UNIQUE,
  hint        TEXT NOT NULL,
  created_at  TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by  INTEGER REFERENCES _user(id),
  used_at     TEXT CHECK (used_at IS strftime('%Y-%m-%dT%H:%M:%SZ', used_at)),
  revoked_at  TEXT CHECK (revoked_at IS strftime('%Y-%m-%dT%H:%M:%SZ', revoked_at))
) STRICT;
CREATE UNIQUE INDEX machine_key_name ON machine_key (name) WHERE revoked_at IS NULL;
