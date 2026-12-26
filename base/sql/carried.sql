-- For whom a linked app rings: what is new here for them reaches them by it, and no letter of theirs leaves once it says it has it.
CREATE TABLE notice_carrier (
  user_id  INTEGER NOT NULL REFERENCES _user(id),
  app      TEXT NOT NULL,
  PRIMARY KEY (user_id, app)
) STRICT, WITHOUT ROWID;
ALTER TABLE notification ADD COLUMN carried_at TEXT CHECK (carried_at IS strftime('%Y-%m-%dT%H:%M:%SZ', carried_at));   -- when such an app had it
