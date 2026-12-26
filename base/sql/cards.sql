-- News a linked app refuses waits by itself, and no longer holds up what comes after it for others of its records.
ALTER TABLE bond_news ADD COLUMN tries INTEGER NOT NULL DEFAULT 0;
ALTER TABLE bond_news ADD COLUMN wait_until TEXT CHECK (wait_until IS strftime('%Y-%m-%dT%H:%M:%SZ', wait_until));
CREATE INDEX bond_news_of ON bond_news (app, kind, ref, id);
DROP TRIGGER bond_deleted;
CREATE TRIGGER bond_deleted AFTER DELETE ON bond WHEN OLD.gone_at IS NULL BEGIN
  INSERT INTO bond_news (app, object, about, kind, ref, did, created_at) VALUES (OLD.app, OLD.object, OLD.record_id, OLD.kind, OLD.ref, 'gone', strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));
  INSERT INTO job (kind, about, run_at) VALUES ('bond_news', OLD.app, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (kind, about) DO UPDATE SET lease_ends_at = NULL, run_at = iif(progress ->> 'shut' > 0, run_at, min(run_at, excluded.run_at));
END;

-- The records a linked app shows its people, each by the address it was first given.
CREATE TABLE card_watch (
  app        TEXT NOT NULL,
  record_id  INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  address    TEXT NOT NULL,
  PRIMARY KEY (app, record_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX card_watch_record ON card_watch (record_id);

-- What such an app is still to be told of them: that something happened, where to read of it, and by whom. Never a word of it.
CREATE TABLE card_news (
  id          INTEGER PRIMARY KEY,
  app         TEXT NOT NULL,
  address     TEXT NOT NULL,
  did         TEXT NOT NULL,                 -- moved, changed, said, done or gone
  line        INTEGER NOT NULL DEFAULT 0,    -- the line of history it left, or the note; 0 for neither
  by_id       INTEGER REFERENCES _user(id),
  cause       TEXT NOT NULL DEFAULT '',      -- what set it off, if a linked app's call did
  created_at  TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  tries       INTEGER NOT NULL DEFAULT 0,    -- how often it was refused, and until when it waits
  wait_until  TEXT CHECK (wait_until IS strftime('%Y-%m-%dT%H:%M:%SZ', wait_until))
) STRICT;
CREATE INDEX card_news_app ON card_news (app, id);
CREATE INDEX card_news_by ON card_news (by_id);
CREATE UNIQUE INDEX card_news_changed ON card_news (app, address) WHERE did = 'changed' AND line = 0;

-- Whatever deletes a record outright, whoever shows it is told.
CREATE TRIGGER card_watch_deleted AFTER DELETE ON card_watch WHEN NOT EXISTS (SELECT 1 FROM record WHERE id = OLD.record_id) BEGIN
  INSERT INTO card_news (app, address, did, created_at) VALUES (OLD.app, OLD.address, 'gone', strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));
  INSERT INTO job (kind, about, run_at) VALUES ('card_news', OLD.app, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (kind, about) DO UPDATE SET lease_ends_at = NULL, run_at = iif(progress ->> 'shut' > 0, run_at, min(run_at, excluded.run_at));
END;
