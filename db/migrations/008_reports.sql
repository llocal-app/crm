-- A report sent on a schedule lands in the bell as a line of its own kind, which points at the
-- report and goes when the report does. The kinds are a check of the table's, so the table is
-- made again with its rows.
ALTER TABLE notification RENAME TO notification_was;
CREATE TABLE notification (
  id          INTEGER PRIMARY KEY,
  user_id     INTEGER NOT NULL REFERENCES _user(id),
  kind        TEXT NOT NULL CHECK (kind IN ('assigned', 'mentioned', 'followed', 'task_due', 'approval', 'sla_warning', 'sla_breach', 'flow', 'import', 'failed_job', 'report')),
  record_id   INTEGER REFERENCES record(id) ON DELETE CASCADE,
  report_id   INTEGER REFERENCES report(id) ON DELETE CASCADE,   -- a report sent on a schedule
  actor_id    INTEGER REFERENCES _user(id),  -- who caused it
  body        TEXT NOT NULL DEFAULT '',      -- the line, where the kind and the record do not say it all
  once        TEXT,                          -- what it is about, when a person is told of it once: 'item:412', 'sla_timer:77:breach'
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  read_at     TEXT CHECK (read_at IS strftime('%Y-%m-%dT%H:%M:%SZ', read_at)),
  mailed_at   TEXT CHECK (mailed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', mailed_at))   -- it also went by mail, for those who chose that
) STRICT;
INSERT INTO notification (id, user_id, kind, record_id, actor_id, body, once, created_at, read_at, mailed_at)
  SELECT id, user_id, kind, record_id, actor_id, body, once, created_at, read_at, mailed_at FROM notification_was;
DROP TABLE notification_was;
CREATE INDEX notification_user ON notification (user_id);
CREATE UNIQUE INDEX notification_once ON notification (user_id, once) WHERE once IS NOT NULL;
CREATE INDEX notification_record ON notification (record_id) WHERE record_id IS NOT NULL;
CREATE INDEX notification_report ON notification (report_id) WHERE report_id IS NOT NULL;

-- A ready-made dashboard is known by its own name, as a ready-made report is.
ALTER TABLE dashboard ADD COLUMN template TEXT;
CREATE UNIQUE INDEX dashboard_template ON dashboard (template) WHERE template IS NOT NULL;
CREATE INDEX report_schedule_report ON report_schedule (report_id);
CREATE INDEX dashboard_tile_dashboard ON dashboard_tile (dashboard_id, position);
CREATE INDEX dashboard_tile_report ON dashboard_tile (report_id);
