ALTER TABLE flow ADD COLUMN token_hash BLOB;
CREATE UNIQUE INDEX flow_token ON flow (token_hash) WHERE token_hash IS NOT NULL;

ALTER TABLE flow_version ADD COLUMN terms TEXT NOT NULL DEFAULT '{}';

ALTER TABLE flow_run ADD COLUMN kept TEXT NOT NULL DEFAULT '{}';
ALTER TABLE flow_run ADD COLUMN turn INTEGER NOT NULL DEFAULT 0;
ALTER TABLE flow_run ADD COLUMN worked_ms INTEGER NOT NULL DEFAULT 0;
ALTER TABLE flow_run ADD COLUMN outcome TEXT NOT NULL DEFAULT '';
CREATE INDEX flow_run_started ON flow_run (started_at, id);

CREATE TABLE flow_line (
  id           INTEGER PRIMARY KEY,
  flow_run_id  INTEGER NOT NULL REFERENCES flow_run(id) ON DELETE CASCADE,
  step         INTEGER NOT NULL,
  record_id    INTEGER REFERENCES record(id) ON DELETE SET NULL,
  line         TEXT NOT NULL
) STRICT;
CREATE INDEX flow_line_run ON flow_line (flow_run_id, id);
CREATE INDEX flow_line_record ON flow_line (record_id) WHERE record_id IS NOT NULL;

ALTER TABLE delivery ADD COLUMN how TEXT NOT NULL DEFAULT '{}';
