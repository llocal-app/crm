-- When each job last did a slice and set itself to run again: what Setup's Work says it last did.
ALTER TABLE job ADD COLUMN ran_at TEXT CHECK (ran_at IS strftime('%Y-%m-%dT%H:%M:%SZ', ran_at));
