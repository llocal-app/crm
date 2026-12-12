-- A quote's life: what the company signs its documents with, written once in Setup; each
-- version of a quote as it was shared, never changed after, with what its customer did with
-- it; the statuses a quote moves through; a number as people write one.
ALTER TABLE company ADD COLUMN document_address TEXT NOT NULL DEFAULT '';
ALTER TABLE company ADD COLUMN document_phone TEXT NOT NULL DEFAULT '';
ALTER TABLE company ADD COLUMN document_email TEXT NOT NULL DEFAULT '';
ALTER TABLE company ADD COLUMN document_tax_number TEXT NOT NULL DEFAULT '';
ALTER TABLE company ADD COLUMN logo BLOB CHECK (length(logo) <= 102400);
ALTER TABLE company ADD COLUMN logo_type TEXT CHECK (logo_type IN ('image/png', 'image/jpeg', 'image/webp', 'image/gif'));

CREATE TABLE quote_version (
  id               INTEGER PRIMARY KEY,
  quote_id         INTEGER NOT NULL REFERENCES quote(id) ON DELETE CASCADE,
  n                INTEGER NOT NULL CHECK (n > 0),
  sheet            TEXT NOT NULL CHECK (json_valid(sheet)),
  fingerprint      TEXT NOT NULL,
  language         TEXT NOT NULL DEFAULT 'en',
  expiration_date  TEXT CHECK (expiration_date IS date(expiration_date)),
  amount           INTEGER,
  sent_at          TEXT NOT NULL CHECK (sent_at IS strftime('%Y-%m-%dT%H:%M:%SZ', sent_at)),
  sent_by          INTEGER REFERENCES _user(id),
  viewed_at        TEXT CHECK (viewed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', viewed_at)),
  views            INTEGER NOT NULL DEFAULT 0,
  questions        INTEGER NOT NULL DEFAULT 0,
  answer           TEXT CHECK (answer IN ('accepted', 'declined')),
  answered_at      TEXT CHECK (answered_at IS strftime('%Y-%m-%dT%H:%M:%SZ', answered_at)),
  answered_by      TEXT,
  answered_from    TEXT,
  reason           TEXT,
  withdrawn_at     TEXT CHECK (withdrawn_at IS strftime('%Y-%m-%dT%H:%M:%SZ', withdrawn_at)),
  UNIQUE (quote_id, n),
  CHECK ((answer IS NULL) = (answered_at IS NULL))
) STRICT;
CREATE UNIQUE INDEX quote_version_answer ON quote_version (quote_id) WHERE answer = 'accepted';

UPDATE _picklist_value SET is_active = 0, position = position + 20 WHERE field_id = 1405 AND value NOT IN ('Draft', 'Accepted');
UPDATE _picklist_value SET position = 4, meaning = 'closed' WHERE field_id = 1405 AND value = 'Accepted';
INSERT INTO _picklist_value (field_id, value, label, position, meaning) VALUES
  (1405, 'Sent', 'Sent', 2, NULL), (1405, 'Viewed', 'Viewed', 3, NULL), (1405, 'Declined', 'Declined', 5, 'closed'), (1405, 'Expired', 'Expired', 6, 'closed');
UPDATE quote SET status = CASE status WHEN 'Presented' THEN 'Sent' WHEN 'Denied' THEN 'Declined' ELSE 'Draft' END WHERE status NOT IN ('Draft', 'Accepted');
UPDATE _field SET is_tracked = 1 WHERE id = 1405;

UPDATE _field SET format = 'Q-{0}' WHERE id = 1401;
UPDATE quote SET number = 'Q-' || CAST(substr(number, 3) AS INTEGER) WHERE number GLOB 'Q-0*';

-- A customer's answer to a quote is a line in its owner's bell. The kinds are a check of the
-- table's, so the table is made again with its rows.
PRAGMA legacy_alter_table = ON;
ALTER TABLE notification RENAME TO notification_was;
CREATE TABLE notification (
  id          INTEGER PRIMARY KEY,
  user_id     INTEGER NOT NULL REFERENCES _user(id),
  kind        TEXT NOT NULL CHECK (kind IN ('assigned', 'mentioned', 'followed', 'task_due', 'approval', 'sla_warning', 'sla_breach', 'flow', 'import', 'failed_job', 'report', 'merged', 'quote')),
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
