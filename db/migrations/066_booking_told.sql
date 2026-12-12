-- A meeting booked on a page reaches its host when it is booked, moved or cancelled: a line in
-- their bell, and for a move or a cancel a line in the history of whom it is with. The bell's
-- kinds are a check of the table's, so the table is made again with its rows.
PRAGMA legacy_alter_table = ON;
ALTER TABLE notification RENAME TO notification_was;
CREATE TABLE notification (
  id          INTEGER PRIMARY KEY,
  user_id     INTEGER NOT NULL REFERENCES _user(id),
  kind        TEXT NOT NULL CHECK (kind IN ('assigned', 'mentioned', 'followed', 'task_due', 'approval', 'sla_warning', 'sla_breach', 'flow', 'import', 'failed_job', 'report', 'merged', 'quote', 'mail_asked', 'booking')),
  record_id   INTEGER REFERENCES record(id) ON DELETE CASCADE,
  report_id   INTEGER REFERENCES report(id) ON DELETE CASCADE,
  actor_id    INTEGER REFERENCES _user(id),
  body        TEXT NOT NULL DEFAULT '',
  once        TEXT,
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  read_at     TEXT CHECK (read_at IS strftime('%Y-%m-%dT%H:%M:%SZ', read_at)),
  mailed_at   TEXT CHECK (mailed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', mailed_at))
) STRICT;
INSERT INTO notification SELECT id, user_id, kind, record_id, report_id, actor_id, body, once, created_at, read_at, mailed_at FROM notification_was;
DROP TABLE notification_was;
PRAGMA legacy_alter_table = OFF;
CREATE INDEX notification_user ON notification (user_id, created_at, id);
CREATE UNIQUE INDEX notification_once ON notification (user_id, once) WHERE once IS NOT NULL;
CREATE INDEX notification_record ON notification (record_id) WHERE record_id IS NOT NULL;
CREATE INDEX notification_report ON notification (report_id) WHERE report_id IS NOT NULL;
CREATE INDEX notification_unread ON notification (user_id, record_id) WHERE read_at IS NULL;

DROP TRIGGER field_history_values;
DROP TRIGGER field_history_values_changed;
CREATE TRIGGER field_history_values BEFORE INSERT ON field_history
  WHEN NEW.event NOT IN ('changed', 'deleted', 'restored', 'converted', 'merged', 'unmerged', 'approval', 'meeting')
  BEGIN SELECT RAISE(ABORT, 'field_history: an event that is not allowed'); END;
CREATE TRIGGER field_history_values_changed BEFORE UPDATE OF event ON field_history
  WHEN NEW.event NOT IN ('changed', 'deleted', 'restored', 'converted', 'merged', 'unmerged', 'approval', 'meeting')
  BEGIN SELECT RAISE(ABORT, 'field_history: an event that is not allowed'); END;

-- Who turned a person's mail off, and when, is kept in their history.
UPDATE _field SET is_tracked = 1 WHERE name = 'has_opted_out_of_email' AND object_id = (SELECT id FROM _object WHERE name = 'person');
