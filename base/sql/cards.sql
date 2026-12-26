-- News a linked app refuses waits by itself, and no longer holds up what comes after it for others of its records.
ALTER TABLE bond_news ADD COLUMN tries INTEGER NOT NULL DEFAULT 0;
ALTER TABLE bond_news ADD COLUMN wait_until TEXT CHECK (wait_until IS strftime('%Y-%m-%dT%H:%M:%SZ', wait_until));
CREATE INDEX bond_news_of ON bond_news (app, kind, ref, id);
DROP TRIGGER bond_deleted;
CREATE TRIGGER bond_deleted AFTER DELETE ON bond WHEN OLD.gone_at IS NULL BEGIN
  INSERT INTO bond_news (app, object, about, kind, ref, did, created_at) VALUES (OLD.app, OLD.object, OLD.record_id, OLD.kind, OLD.ref, 'gone', strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));
  INSERT INTO job (kind, about, run_at) VALUES ('bond_news', OLD.app, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'))
    ON CONFLICT (kind, about) DO UPDATE SET run_at = iif(progress ->> 'shut' > 0, run_at, min(run_at, excluded.run_at));
END;
