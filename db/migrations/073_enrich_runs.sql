-- Each run of a company's own AI agent filling company data, as its page shows it: who asked,
-- through which agent, what for, and each record it looked at with what it filled, why it
-- skipped one, and the companies it was unsure of, waiting for the person to choose.
CREATE TABLE enrichment_run (
  id          INTEGER PRIMARY KEY,
  user_id     INTEGER NOT NULL REFERENCES _user(id),
  through     TEXT,
  asked       TEXT NOT NULL DEFAULT '',
  planned     INTEGER CHECK (planned > 0),
  started_at  TEXT NOT NULL CHECK (started_at IS strftime('%Y-%m-%dT%H:%M:%SZ', started_at)),
  worked_at   TEXT NOT NULL CHECK (worked_at IS strftime('%Y-%m-%dT%H:%M:%SZ', worked_at))
) STRICT;
CREATE INDEX enrichment_run_user ON enrichment_run (user_id, worked_at);
CREATE INDEX enrichment_run_worked ON enrichment_run (worked_at);

CREATE TABLE enrichment_line (
  id          INTEGER PRIMARY KEY,
  run_id      INTEGER NOT NULL REFERENCES enrichment_run(id) ON DELETE CASCADE,
  record_id   INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  state       TEXT NOT NULL CHECK (state IN ('filled', 'skipped', 'unsure')),
  reason      TEXT NOT NULL DEFAULT '',
  kept        TEXT NOT NULL DEFAULT '[]',
  domains     TEXT NOT NULL DEFAULT '[]',
  sources     TEXT NOT NULL DEFAULT '[]',
  matches     TEXT,
  looked_at   TEXT NOT NULL CHECK (looked_at IS strftime('%Y-%m-%dT%H:%M:%SZ', looked_at)),
  decided_by  INTEGER REFERENCES _user(id),
  decided_at  TEXT CHECK (decided_at IS strftime('%Y-%m-%dT%H:%M:%SZ', decided_at)),
  CHECK (state <> 'unsure' OR matches IS NOT NULL)
) STRICT;
CREATE UNIQUE INDEX enrichment_line_once ON enrichment_line (run_id, record_id);
CREATE INDEX enrichment_line_record ON enrichment_line (record_id);

CREATE TABLE enrichment_value (
  id          INTEGER PRIMARY KEY,
  line_id     INTEGER NOT NULL REFERENCES enrichment_line(id) ON DELETE CASCADE,
  change_id   INTEGER NOT NULL REFERENCES field_history(id) ON DELETE CASCADE,
  undone_at   TEXT CHECK (undone_at IS strftime('%Y-%m-%dT%H:%M:%SZ', undone_at))
) STRICT;
CREATE INDEX enrichment_value_line ON enrichment_value (line_id);
CREATE UNIQUE INDEX enrichment_value_change ON enrichment_value (change_id);
