-- What a file that is a picture shows where there are many: its size, whether it moves, and a small one of it. Small ones wait
-- here until enough have come for a file of their own, under the hash of its bytes as every file is.
CREATE TABLE picture (
  file_id     INTEGER PRIMARY KEY REFERENCES file(id) ON DELETE CASCADE,
  width       INTEGER NOT NULL CHECK (width BETWEEN 1 AND 100000),
  height      INTEGER NOT NULL CHECK (height BETWEEN 1 AND 100000),
  moves       INTEGER NOT NULL DEFAULT 0 CHECK (moves IN (0, 1)),
  media_type  TEXT,                                       -- the small one's. NULL: it has none, being small itself
  sha256      TEXT,                                       -- the file the small one went to
  start       INTEGER,                                    -- where in it
  size        INTEGER,
  small       BLOB
) STRICT;
CREATE INDEX picture_sha256 ON picture (sha256) WHERE sha256 IS NOT NULL;
CREATE INDEX picture_loose ON picture (file_id) WHERE small IS NOT NULL;
