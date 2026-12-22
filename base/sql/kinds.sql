-- A choice may sit under another. A field of several records has an index of what it holds, and the
-- fields an object names have which value each record held from when to when.
ALTER TABLE _picklist_value ADD COLUMN parent_id INTEGER REFERENCES _picklist_value(id);

CREATE TABLE field_link (
  field_id   INTEGER NOT NULL REFERENCES _field(id) ON DELETE CASCADE,
  target     INTEGER NOT NULL,
  record_id  INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  PRIMARY KEY (field_id, target, record_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX field_link_record ON field_link (record_id, field_id);

CREATE TABLE field_span (
  id         INTEGER PRIMARY KEY,
  record_id  INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  field_id   INTEGER NOT NULL REFERENCES _field(id) ON DELETE CASCADE,
  value      TEXT NOT NULL,          -- one value, as field_history writes it; '': blank
  was        TEXT,                   -- what it took the place of; NULL: the record began with it
  from_at    TEXT NOT NULL CHECK (from_at IS strftime('%Y-%m-%dT%H:%M:%SZ', from_at)),
  from_by    INTEGER REFERENCES _user(id),
  until_at   TEXT CHECK (until_at IS strftime('%Y-%m-%dT%H:%M:%SZ', until_at)),   -- NULL: it holds it still
  until_by   INTEGER REFERENCES _user(id)
) STRICT;
CREATE INDEX field_span_record ON field_span (record_id, field_id, until_at);
CREATE INDEX field_span_held   ON field_span (field_id, value, from_at, until_at, record_id);

-- The words of each field by their stem, and as they are written for a word begun.
CREATE VIRTUAL TABLE text_stem USING fts5 (
  text,
  content = '', contentless_delete = 1,
  tokenize = 'porter unicode61 remove_diacritics 2'
);
INSERT INTO text_stem (text_stem, rank) VALUES ('secure-delete', 1);

CREATE VIRTUAL TABLE text_start USING fts5 (
  text,
  content = '', contentless_delete = 1, detail = none,
  tokenize = 'unicode61 remove_diacritics 2'
);
INSERT INTO text_start (text_start, rank) VALUES ('secure-delete', 1);

CREATE TRIGGER record_unworded AFTER DELETE ON record BEGIN
  DELETE FROM text_stem WHERE rowid BETWEEN OLD.id * 1048576 AND OLD.id * 1048576 + 1048574;
  DELETE FROM text_start WHERE rowid BETWEEN OLD.id * 1048576 AND OLD.id * 1048576 + 1048574;
END;
CREATE TRIGGER item_unworded AFTER DELETE ON item BEGIN
  DELETE FROM text_stem WHERE rowid = OLD.id * 1048576 + 1048575;
  DELETE FROM text_start WHERE rowid = OLD.id * 1048576 + 1048575;
END;
