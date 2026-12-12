-- The change that started a run, so an approval it asks for can show what is being approved.
ALTER TABLE flow_run ADD COLUMN changed TEXT NOT NULL DEFAULT '{}';
