-- Slack, Teams and Zoom: each signed request Slack sends, remembered for the minutes it could
-- be replayed, so the same request twice does its work once.
CREATE TABLE chat_seen (
  signature  TEXT PRIMARY KEY,        -- Slack's X-Slack-Signature, which covers the timestamp and the whole body
  seen_at    TEXT NOT NULL CHECK (seen_at IS strftime('%Y-%m-%dT%H:%M:%SZ', seen_at))
) STRICT, WITHOUT ROWID;
CREATE INDEX chat_seen_at ON chat_seen (seen_at);
