-- A note, call or meeting deleted from a timeline waits in the Recycle Bin for 30 days, as a
-- record does, and comes back whole.
CREATE TABLE item_bin (
  id          INTEGER PRIMARY KEY,               -- the item's own id, which Restore gives back
  kind        TEXT NOT NULL,                     -- the item's: note, call, meeting
  record_id   INTEGER REFERENCES record(id) ON DELETE CASCADE,   -- the record it was written on, to name in the bin
  said        TEXT NOT NULL DEFAULT '',          -- its subject or first words, for the bin's row
  created_by  INTEGER REFERENCES _user(id),      -- who wrote it
  deleted_by  INTEGER REFERENCES _user(id),
  deleted_at  TEXT NOT NULL CHECK (deleted_at IS strftime('%Y-%m-%dT%H:%M:%SZ', deleted_at)),
  endpoints   TEXT NOT NULL DEFAULT '[]',        -- JSON: the endpoints it was with, so erasing a person reaches it here too
  kept        TEXT NOT NULL                      -- JSON: the item, whom it mentions and was with, and its thread and links when they went with it
) STRICT;
CREATE INDEX item_bin_record  ON item_bin (record_id);
CREATE INDEX item_bin_deleted ON item_bin (deleted_at);
