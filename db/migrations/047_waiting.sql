-- A list of the records a customer's mail waits on an answer at: the customer wrote last on a
-- mail thread linked to the record. Its scope is a check of the table's, so the table is made
-- again with its rows; each deal (open ones), lead and contact list gets it as a standard view.
PRAGMA legacy_alter_table = ON;
ALTER TABLE _list_view RENAME TO _list_view_was;
CREATE TABLE _list_view (
  id              INTEGER PRIMARY KEY,
  object_id       INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,
  name            TEXT NOT NULL,
  user_id         INTEGER REFERENCES _user(id),   -- whose it is; NULL: everyone's
  scope           TEXT NOT NULL DEFAULT 'all' CHECK (scope IN ('all', 'mine', 'my_teams', 'recent', 'waiting')),
  filters         TEXT NOT NULL DEFAULT '[]',     -- JSON: [{"field": <_field.id>, "op": "=", "value": ..}], all of them must hold
  columns         TEXT NOT NULL DEFAULT '[]',     -- JSON: [<_field.id>, ..] in order
  sort            TEXT NOT NULL DEFAULT '[]',     -- JSON: [{"field": <_field.id>, "desc": false}]
  layout          TEXT NOT NULL DEFAULT 'table' CHECK (layout IN ('table', 'board')),
  board_field_id  INTEGER REFERENCES _field(id),  -- a board's columns: a stage or a picklist
  position        INTEGER NOT NULL DEFAULT 0,
  is_standard     INTEGER NOT NULL DEFAULT 0 CHECK (is_standard IN (0, 1)),   -- All, Mine, Recently viewed: made with the object, never removed
  created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  updated_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at))
) STRICT;
INSERT INTO _list_view SELECT id, object_id, name, user_id, scope, filters, columns, sort, layout, board_field_id, position, is_standard, created_at, updated_at FROM _list_view_was;
DROP TABLE _list_view_was;
PRAGMA legacy_alter_table = OFF;
UPDATE _list_view SET position = position + 1 WHERE object_id IN (6, 7, 8) AND position > 3;
INSERT INTO _list_view (object_id, name, scope, filters, columns, layout, position, is_standard)
  SELECT object_id, 'Waiting for reply', 'waiting', CASE object_id WHEN 8 THEN '[{"field": 817, "op": "=", "value": false}]' ELSE '[]' END, columns, 'table', 4, 1
  FROM _list_view WHERE object_id IN (6, 7, 8) AND name = 'Mine' AND is_standard = 1;
