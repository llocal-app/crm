-- The browsers each person is told on with the app's pages closed, and what is told there, one a topic.
CREATE TABLE push_key (
  id          INTEGER PRIMARY KEY CHECK (id = 1),
  secret      BLOB NOT NULL                               -- sealed: what the app signs with
) STRICT;
CREATE TABLE push_device (
  id          INTEGER PRIMARY KEY AUTOINCREMENT,          -- never another's: its browser keeps it
  user_id     INTEGER NOT NULL REFERENCES _user(id),
  session     TEXT NOT NULL,                              -- the sign-in it came by, and goes with
  address     TEXT NOT NULL UNIQUE,                       -- where its browser's maker takes what is for it
  public_key  BLOB NOT NULL,                              -- what is encrypted for it alone
  auth        BLOB NOT NULL,
  browser     TEXT NOT NULL,                              -- by the names people know them: Chrome
  system_name TEXT NOT NULL,                              -- Windows
  is_app      INTEGER NOT NULL CHECK (is_app IN (0, 1)),  -- installed there, not a page in a tab
  state       TEXT NOT NULL DEFAULT 'on' CHECK (state IN ('on', 'lost', 'removed')),  -- lost: its maker knows it no more, until it is saved again. removed: by the person, until it hears of it
  seen_at     TEXT NOT NULL CHECK (seen_at IS strftime('%Y-%m-%dT%H:%M:%SZ', seen_at))
) STRICT;
CREATE INDEX push_device_user ON push_device (user_id);
CREATE TABLE push (
  device_id   INTEGER NOT NULL REFERENCES push_device(id) ON DELETE CASCADE,
  topic       TEXT NOT NULL,
  turn        INTEGER NOT NULL,                           -- any number: which of the topic's this is
  say         TEXT NOT NULL,                              -- JSON, blank once it is told
  tries       INTEGER NOT NULL DEFAULT 0,
  made_at     TEXT NOT NULL CHECK (made_at IS strftime('%Y-%m-%dT%H:%M:%SZ', made_at)),
  due_at      TEXT CHECK (due_at IS strftime('%Y-%m-%dT%H:%M:%SZ', due_at)),   -- NULL: nothing waits
  told_at     TEXT CHECK (told_at IS strftime('%Y-%m-%dT%H:%M:%SZ', told_at)), -- NULL: nothing of the topic is there
  PRIMARY KEY (device_id, topic)
) STRICT, WITHOUT ROWID;
CREATE INDEX push_due ON push (due_at) WHERE due_at IS NOT NULL;
ALTER TABLE user_setting ADD COLUMN push_words INTEGER NOT NULL DEFAULT 1 CHECK (push_words IN (0, 1));   -- whether what was written shows there
ALTER TABLE user_setting ADD COLUMN install_offered TEXT NOT NULL DEFAULT '';                             -- where installing the app was offered: phone, computer
CREATE TRIGGER push_device_left AFTER UPDATE OF gone_at ON _user WHEN NEW.gone_at IS NOT NULL BEGIN
  DELETE FROM push_device WHERE user_id = NEW.id;
END;
