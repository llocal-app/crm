-- Pulling from another system: where each object's pull got to, so a pull carries on where it
-- was; how many of each have come of how many the system said it had; a run that asks only for
-- what changed since; why a pull waits; and the accounts two systems share, each shown for a yes.
CREATE TABLE import_pull (
  import_run_id  INTEGER NOT NULL REFERENCES import_run(id) ON DELETE CASCADE,
  step           INTEGER NOT NULL,
  object         TEXT NOT NULL,
  position       TEXT NOT NULL DEFAULT '',
  fetched        INTEGER NOT NULL DEFAULT 0,
  total          INTEGER,
  is_done        INTEGER NOT NULL DEFAULT 0 CHECK (is_done IN (0, 1)),
  PRIMARY KEY (import_run_id, step)
) STRICT, WITHOUT ROWID;
ALTER TABLE import_run ADD COLUMN since_at TEXT CHECK (since_at IS strftime('%Y-%m-%dT%H:%M:%SZ', since_at));
ALTER TABLE import_run ADD COLUMN waiting TEXT NOT NULL DEFAULT '';
CREATE TABLE import_match (
  import_run_id  INTEGER NOT NULL REFERENCES import_run(id) ON DELETE CASCADE,
  source_object  TEXT NOT NULL,
  source_ref     TEXT NOT NULL,           -- its id there
  record_id      INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  is_same        INTEGER NOT NULL CHECK (is_same IN (0, 1)),
  PRIMARY KEY (import_run_id, source_object, source_ref)
) STRICT, WITHOUT ROWID;
CREATE INDEX import_match_record ON import_match (record_id);
