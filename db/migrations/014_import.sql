-- The move: what an upload is called and how large it will be, so a refreshed page carries on
-- where it was; and what a run made that is no record (an item from an activity, a file), so
-- Undo takes those too.
ALTER TABLE import_run ADD COLUMN file_name TEXT NOT NULL DEFAULT '';
ALTER TABLE import_run ADD COLUMN total_bytes INTEGER NOT NULL DEFAULT 0;
CREATE TABLE import_made (
  id             INTEGER PRIMARY KEY,
  import_run_id  INTEGER NOT NULL REFERENCES import_run(id) ON DELETE CASCADE,
  item_id        INTEGER REFERENCES item(id) ON DELETE CASCADE,
  file_id        INTEGER REFERENCES file(id) ON DELETE CASCADE,
  CHECK ((item_id IS NULL) <> (file_id IS NULL))
) STRICT;
CREATE INDEX import_made_run  ON import_made (import_run_id);
CREATE INDEX import_made_item ON import_made (item_id) WHERE item_id IS NOT NULL;
CREATE INDEX import_made_file ON import_made (file_id) WHERE file_id IS NOT NULL;
