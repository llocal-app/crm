-- What a person has written and not sent, one a place, for nobody but them, and whether Enter sends it.
CREATE TABLE draft (
  user_id     INTEGER NOT NULL REFERENCES _user(id),
  place       TEXT NOT NULL,                              -- where it is being written, as the app names it
  doc         TEXT NOT NULL,                              -- the document
  files       TEXT NOT NULL DEFAULT '[]',                 -- JSON: the files beside it
  changed_at  TEXT NOT NULL CHECK (changed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', changed_at)),
  PRIMARY KEY (user_id, place)
) STRICT, WITHOUT ROWID;
ALTER TABLE user_setting ADD COLUMN enter_sends INTEGER NOT NULL DEFAULT 1 CHECK (enter_sends IN (0, 1));
