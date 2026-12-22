-- What each person last made, changed or wrote on.
CREATE TABLE recent_work (
  record_id  INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  user_id    INTEGER NOT NULL REFERENCES _user(id),
  worked_at  TEXT NOT NULL CHECK (worked_at IS strftime('%Y-%m-%dT%H:%M:%SZ', worked_at)),
  PRIMARY KEY (record_id, user_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX recent_work_user ON recent_work (user_id, worked_at);
