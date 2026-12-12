-- What a move changed in a record that was here before it, field by field and row by row, so
-- Undo puts the record back as it was, the newest change first, and the key the row gave it
-- as it found it.
CREATE TABLE import_changed (
  id             INTEGER PRIMARY KEY,
  import_run_id  INTEGER NOT NULL REFERENCES import_run(id) ON DELETE CASCADE,
  record_id      INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  ref            TEXT NOT NULL,
  had_ref        INTEGER NOT NULL DEFAULT 0 CHECK (had_ref IN (0, 1)),
  ref_hash       TEXT,
  was            TEXT NOT NULL,
  now            TEXT NOT NULL,
  UNIQUE (import_run_id, ref)
) STRICT;
CREATE INDEX import_changed_record ON import_changed (record_id);
