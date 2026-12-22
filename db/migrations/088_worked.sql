-- When each of what someone opened lately was last worked on by them: made, changed or written about.
ALTER TABLE recent_view ADD COLUMN worked_at TEXT CHECK (worked_at IS strftime('%Y-%m-%dT%H:%M:%SZ', worked_at));
