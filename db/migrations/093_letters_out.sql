-- Whom outside the company the letters of a flow kept to a place, and others kept to this list, may go to.
CREATE TABLE outside_address (
  id          INTEGER PRIMARY KEY,
  address     TEXT NOT NULL UNIQUE,   -- in small letters: till@shop.example, or shop.example for everyone there
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by  INTEGER REFERENCES _user(id)
) STRICT;

ALTER TABLE outbox ADD COLUMN record_id INTEGER REFERENCES record(id) ON DELETE CASCADE;
ALTER TABLE outbox ADD COLUMN flow_id INTEGER REFERENCES flow(id) ON DELETE CASCADE;
CREATE INDEX outbox_record ON outbox (record_id) WHERE record_id IS NOT NULL;
CREATE INDEX outbox_flow ON outbox (flow_id) WHERE flow_id IS NOT NULL;

ALTER TABLE flow ADD COLUMN day TEXT;
ALTER TABLE flow ADD COLUMN day_did INTEGER NOT NULL DEFAULT 0;
ALTER TABLE flow_version ADD COLUMN by_admin INTEGER NOT NULL DEFAULT 0 CHECK (by_admin IN (0, 1));
