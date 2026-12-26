-- A company's own emoji: a picture, or another name for one that is here or that everyone has. And what each person uses most.
CREATE TABLE emoji (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL UNIQUE,                       -- without its colons
  means       TEXT,                                       -- another name for: 🎉, or :party:
  sha256      TEXT,                                       -- its picture, kept as every file is
  still       TEXT,                                       -- the same standing still, where it moves
  created_at  TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by  INTEGER REFERENCES _user(id)
) STRICT;
ALTER TABLE company ADD COLUMN emoji_open INTEGER NOT NULL DEFAULT 1 CHECK (emoji_open IN (0, 1));   -- whether everyone may add one
ALTER TABLE user_setting ADD COLUMN emoji TEXT NOT NULL DEFAULT '{}';                                -- JSON: their skin tone, and how much they use each
