-- A flow may be kept to records of one object, as to a project, and has a name of its own there.
CREATE TABLE flow_kept (
  id           INTEGER PRIMARY KEY,
  name         TEXT NOT NULL,
  within       TEXT NOT NULL DEFAULT '[]',   -- JSON, the ids of the records it is kept to, in order; []: the company's
  object_id    INTEGER REFERENCES _object(id) ON DELETE CASCADE,
  version_id   INTEGER REFERENCES flow_version(id),
  is_active    INTEGER NOT NULL DEFAULT 0 CHECK (is_active IN (0, 1)),
  template     TEXT,
  last_run_at  TEXT CHECK (last_run_at IS strftime('%Y-%m-%dT%H:%M:%SZ', last_run_at)),
  turns        TEXT NOT NULL DEFAULT '{}',
  token_hash   BLOB,
  created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by   INTEGER REFERENCES _user(id),
  UNIQUE (within, name),
  UNIQUE (within, template)
) STRICT;
INSERT INTO flow_kept (id, name, object_id, version_id, is_active, template, last_run_at, turns, token_hash, created_at, created_by)
  SELECT id, name, object_id, version_id, is_active, template, last_run_at, turns, token_hash, created_at, created_by FROM flow;
DROP TABLE flow;
ALTER TABLE flow_kept RENAME TO flow;
CREATE UNIQUE INDEX flow_token ON flow (token_hash) WHERE token_hash IS NOT NULL;
