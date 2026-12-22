-- Who wrote what a move brought, while they are not here: their name stays on it, and it is theirs the day they join.
ALTER TABLE item          ADD COLUMN source_owner_id INTEGER REFERENCES source_owner(id);
ALTER TABLE field_history ADD COLUMN source_owner_id INTEGER REFERENCES source_owner(id);
ALTER TABLE file          ADD COLUMN source_owner_id INTEGER REFERENCES source_owner(id);
CREATE INDEX item_waits    ON item (source_owner_id)          WHERE source_owner_id IS NOT NULL;
CREATE INDEX history_waits ON field_history (source_owner_id) WHERE source_owner_id IS NOT NULL;
CREATE INDEX file_waits    ON file (source_owner_id)          WHERE source_owner_id IS NOT NULL;

-- What a move put in Setup, as it was then: its undo takes away what nobody has changed since.
CREATE TABLE import_set (
  id             INTEGER PRIMARY KEY,
  import_run_id  INTEGER NOT NULL REFERENCES import_run(id) ON DELETE CASCADE,
  tbl            TEXT NOT NULL,
  made           INTEGER NOT NULL,
  was            TEXT CHECK (json_valid(was))
) STRICT;
