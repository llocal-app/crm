-- What a person asks of their own work: when this visit of theirs began and the one before it, and
-- who changed what. And the words written here, for one looked for with letters left out.
ALTER TABLE user_seen ADD COLUMN came_at TEXT CHECK (came_at IS strftime('%Y-%m-%dT%H:%M:%SZ', came_at));
ALTER TABLE user_seen ADD COLUMN came_before_at TEXT CHECK (came_before_at IS strftime('%Y-%m-%dT%H:%M:%SZ', came_before_at));
CREATE INDEX field_history_by ON field_history (changed_by, changed_at) WHERE field_id IS NOT NULL;
CREATE VIRTUAL TABLE text_word USING fts5vocab (text_start, row);
