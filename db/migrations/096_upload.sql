-- The most one file may be, in megabytes, and a file on its way here a piece at a time.
ALTER TABLE company ADD COLUMN largest_file INTEGER NOT NULL DEFAULT 250 CHECK (largest_file BETWEEN 1 AND 2048);
CREATE TABLE upload (
  id          TEXT PRIMARY KEY,                                              -- what has come of it is files/<app>/<id>.part
  record_id   INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  name        TEXT NOT NULL,
  size        INTEGER NOT NULL,
  mark        TEXT NOT NULL DEFAULT '',                                      -- what its sender knows the same file by, to go on with it
  is_draft    INTEGER NOT NULL DEFAULT 0 CHECK (is_draft IN (0, 1)),
  file_id     INTEGER REFERENCES file(id) ON DELETE CASCADE,                 -- once it is whole
  machine     TEXT NOT NULL DEFAULT '',                                      -- the key it comes by
  created_at  TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by  INTEGER REFERENCES _user(id)
) STRICT, WITHOUT ROWID;
CREATE INDEX upload_record ON upload (record_id);
CREATE INDEX upload_file ON upload (file_id) WHERE file_id IS NOT NULL;
