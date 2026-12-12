-- Flows start and stop the way other systems' workflows do. A version says how often it may
-- start for one record (each time, once, at most once a calendar day or week), a condition
-- that stops a run waiting on the record once it holds, and which roles besides Admins may
-- start it by hand. It may start when an activity is logged on a record (mail in or out, a
-- call, a meeting, a note), when a case's promise warns or breaks, or only by hand. A run
-- keeps what started it. The trigger's kinds are a check of the table's, so the table is
-- made again with its rows.
PRAGMA legacy_alter_table = ON;
ALTER TABLE flow_version RENAME TO flow_version_was;
CREATE TABLE flow_version (
  id              INTEGER PRIMARY KEY,
  flow_id         INTEGER NOT NULL REFERENCES flow(id) ON DELETE CASCADE,
  number          INTEGER NOT NULL,
  trigger_kind    TEXT NOT NULL CHECK (trigger_kind IN ('made', 'changed', 'made_or_changed', 'field_becomes', 'date_near', 'time_of_day', 'form', 'mail_on_case', 'activity', 'response_time', 'by_hand')),
  trigger_detail  TEXT NOT NULL DEFAULT '{}',
  criteria        TEXT NOT NULL DEFAULT '',
  runs            TEXT NOT NULL DEFAULT 'each' CHECK (runs IN ('each', 'once', 'day', 'week')),
  stop_when       TEXT NOT NULL DEFAULT '',
  run_by          TEXT NOT NULL DEFAULT '[]',
  steps           TEXT NOT NULL DEFAULT '[]',
  created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by      INTEGER REFERENCES _user(id),
  UNIQUE (flow_id, number)
) STRICT;
INSERT INTO flow_version (id, flow_id, number, trigger_kind, trigger_detail, criteria, steps, created_at, created_by)
  SELECT id, flow_id, number, trigger_kind, trigger_detail, criteria, steps, created_at, created_by FROM flow_version_was;
DROP TABLE flow_version_was;
PRAGMA legacy_alter_table = OFF;

ALTER TABLE flow_run ADD COLUMN cause TEXT NOT NULL DEFAULT '{}';

-- A ready-made flow for a case whose promise broke: Urgent, its owner told, and a task for the
-- owner's manager. Switched off; a company that has a flow of that name keeps its own.
INSERT INTO flow (name, object_id, template)
  SELECT CASE WHEN EXISTS (SELECT 1 FROM flow WHERE name = 'Escalate a breached case') THEN 'Escalate a breached case (ready-made)' ELSE 'Escalate a breached case' END,
    id, 'case_breach' FROM _object WHERE name = 'case';
INSERT INTO flow_version (flow_id, number, trigger_kind, trigger_detail, criteria, steps)
  SELECT id, 1, 'response_time', '{}', '',
    '[{"do":"set","values":{"priority":"Urgent"}},{"do":"tell","owner":true,"message":"Case {{CaseNumber}} missed its promise: {{Subject}}"},{"do":"task","manager":true,"message":"Look at case {{CaseNumber}}: its promise was broken"}]'
  FROM flow WHERE template = 'case_breach';
