-- A bond is a record here and one of a linked app's. Each app keeps its own half, and of the other's record only how it stands.
CREATE TABLE bond (
  id          INTEGER PRIMARY KEY,
  object      TEXT NOT NULL,
  record_id   INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  app         TEXT NOT NULL,      -- the linked app, what it calls the record, and its id there
  kind        TEXT NOT NULL,
  ref         INTEGER NOT NULL,
  tone        TEXT NOT NULL,      -- how it last stood there: todo, progress, done, out (done, and where it was meant to go), dropped (over, not done) or same (closed as the same as one that isn't over)
  is_over     INTEGER NOT NULL DEFAULT 0 CHECK (is_over IN (0, 1)),
  moved_at    TEXT NOT NULL CHECK (moved_at IS strftime('%Y-%m-%dT%H:%M:%SZ', moved_at)),   -- since when
  ends        TEXT NOT NULL DEFAULT '[]',   -- JSON: each time it was over, and how: [{"at", "tone"}]
  gone_at     TEXT CHECK (gone_at IS strftime('%Y-%m-%dT%H:%M:%SZ', gone_at)),   -- parted there, or deleted
  called      TEXT,               -- what it was called there, once it is deleted: for its last readers
  created_at  TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by  INTEGER REFERENCES _user(id),
  UNIQUE (record_id, app, kind, ref)
) STRICT;
CREATE INDEX bond_there ON bond (app, kind, ref);
CREATE INDEX bond_created_by ON bond (created_by);

-- Whom the other app said may read which, asked as them, and until when that stands. Of what is gone it is what it last said.
CREATE TABLE bond_reader (
  bond_id  INTEGER NOT NULL REFERENCES bond(id) ON DELETE CASCADE,
  user_id  INTEGER NOT NULL REFERENCES _user(id),
  PRIMARY KEY (bond_id, user_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX bond_reader_user ON bond_reader (user_id);
CREATE TABLE bond_asked (
  user_id   INTEGER NOT NULL REFERENCES _user(id),
  app       TEXT NOT NULL,
  until_at  TEXT NOT NULL CHECK (until_at IS strftime('%Y-%m-%dT%H:%M:%SZ', until_at)),
  PRIMARY KEY (user_id, app)
) STRICT, WITHOUT ROWID;

-- Which notes came from a linked app, and what they were said on there; with no app, one said here that went there too.
CREATE TABLE bond_item (
  item_id    INTEGER NOT NULL REFERENCES item(id) ON DELETE CASCADE,
  record_id  INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  app        TEXT,
  kind       TEXT,
  ref        INTEGER,
  PRIMARY KEY (item_id, record_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX bond_item_record ON bond_item (record_id);

-- The apps there have been links to, by a number of ours, for what is given to one.
CREATE TABLE linked_app (
  id    INTEGER PRIMARY KEY,
  slug  TEXT NOT NULL UNIQUE,
  name  TEXT NOT NULL
) STRICT;

-- What a linked app is still to be told, in order. It outlives the record it is of.
CREATE TABLE bond_news (
  id          INTEGER PRIMARY KEY,
  app         TEXT NOT NULL,
  object      TEXT NOT NULL,
  about       INTEGER NOT NULL,              -- the record here, and what it is bound to there
  kind        TEXT NOT NULL,
  ref         INTEGER NOT NULL,
  did         TEXT NOT NULL,                 -- changed, parted, gone, became, said, or a word of the app's own
  words       TEXT NOT NULL DEFAULT '',      -- said: a note's, in Markdown. gone: what it was called
  by_name     TEXT NOT NULL DEFAULT '',      -- said, parted: whose doing
  became      INTEGER,                       -- became: the record it was merged into
  cause       TEXT NOT NULL DEFAULT '',      -- what set it off, if a linked app's call did
  created_at  TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at))
) STRICT;
CREATE INDEX bond_news_app ON bond_news (app, id);
CREATE UNIQUE INDEX bond_news_changed ON bond_news (app, about, kind, ref) WHERE did = 'changed';

-- Whatever deletes a record outright, whoever holds the other half of its bonds is told.
CREATE TRIGGER bond_deleted AFTER DELETE ON bond WHEN OLD.gone_at IS NULL BEGIN
  INSERT INTO bond_news (app, object, about, kind, ref, did, created_at) VALUES (OLD.app, OLD.object, OLD.record_id, OLD.kind, OLD.ref, 'gone', strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));
  INSERT INTO job (kind, about, run_at) VALUES ('bond_news', OLD.app, strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) ON CONFLICT (kind, about) DO NOTHING;
END;
