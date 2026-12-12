-- When each person first and last opened the CRM: Setup's People page says who has visited.
-- The page's own request for due work writes it, each minute it is open.
CREATE TABLE user_seen (
  user_id   INTEGER PRIMARY KEY REFERENCES _user(id),
  first_at  TEXT NOT NULL CHECK (first_at IS strftime('%Y-%m-%dT%H:%M:%SZ', first_at)),
  last_at   TEXT NOT NULL CHECK (last_at IS strftime('%Y-%m-%dT%H:%M:%SZ', last_at))
) STRICT;
