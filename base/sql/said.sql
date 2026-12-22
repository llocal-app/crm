-- What is said on a record may be a document, be kept to an audience and be answered with an emoji,
-- and a file may wait in a draft.
ALTER TABLE item ADD COLUMN doc TEXT;                -- its words as a document, where they are more than body's plain ones
ALTER TABLE conversation ADD COLUMN audience TEXT;   -- who alone reads it, of the audiences the app has: 'team:12'. NULL: whoever reads its record
ALTER TABLE external_ref ADD COLUMN audience TEXT;   -- on mail about what is kept to an audience: an answer is kept to it too
ALTER TABLE file ADD COLUMN is_draft INTEGER NOT NULL DEFAULT 0 CHECK (is_draft IN (0, 1));   -- put in something not saved yet: only whoever added it sees it
CREATE INDEX file_draft ON file (created_at) WHERE is_draft = 1;

CREATE TABLE item_reaction (
  item_id     INTEGER NOT NULL REFERENCES item(id) ON DELETE CASCADE,
  emoji       TEXT NOT NULL,
  user_id     INTEGER NOT NULL REFERENCES _user(id),
  created_at  TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  PRIMARY KEY (item_id, emoji, user_id)
) STRICT, WITHOUT ROWID;
