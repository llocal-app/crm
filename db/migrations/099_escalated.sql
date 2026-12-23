-- Where a team's cases last went when they were escalated, for its next one to start with.
CREATE TABLE escalated (
  team_id  INTEGER PRIMARY KEY REFERENCES _group(id),
  project  TEXT NOT NULL,   -- by its key in the app that keeps the issues
  type     TEXT NOT NULL    -- and the type of issue, by its name there
) STRICT;

-- Who linked a case to an issue last, which the engine alone writes, and how its issues stand. The second is worked out for each
-- reader from the issues they may read, so its column stays empty. Both are there only while the app that keeps issues is linked.
ALTER TABLE support_case ADD COLUMN escalated_by_id INTEGER REFERENCES _user(id);
ALTER TABLE support_case ADD COLUMN fix TEXT;
CREATE INDEX support_case_escalated ON support_case (escalated_by_id) WHERE escalated_by_id IS NOT NULL;
INSERT INTO _field (id, object_id, name, column_name, label, help, type, lookup_object_id, on_delete, is_read_only) VALUES
  (1728, 17, 'escalated_by_id', 'escalated_by_id', 'Escalated By', 'Who last linked it to an issue.', 'lookup', 2, NULL, 1),
  (1729, 17, 'fix', 'fix', 'Fix', 'How the issues it is linked to stand, of those you may read.', 'picklist', NULL, NULL, 1);
INSERT INTO _picklist_value (field_id, value, label, position) VALUES
  (1729, 'open', 'On its way', 1), (1729, 'done', 'Done, not out yet', 2), (1729, 'out', 'Out', 3), (1729, 'dropped', 'Not coming', 4);
