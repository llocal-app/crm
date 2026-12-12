-- A case split: a customer's second problem, raised on an open case, made a case of its own.
-- The new case points at the one it was split from (a lookup only the engine writes; ADD
-- COLUMN touches no row). Each message a split moved keeps its place on the case it left, as
-- a line saying where it went; the copy of a case's first message is kept beside them, so an
-- Undo knows what the split brought and nothing else. Both cases' histories say who split it
-- and when.
ALTER TABLE support_case ADD COLUMN split_from_id INTEGER REFERENCES support_case(id) ON DELETE SET NULL;
CREATE INDEX support_case_split ON support_case (split_from_id) WHERE split_from_id IS NOT NULL;
INSERT INTO _field (id, object_id, name, column_name, label, help, type, lookup_object_id, on_delete, is_read_only) VALUES
  (1727, 17, 'split_from_id', 'split_from_id', 'Split From', 'The case this one was split from: the customer’s messages it began with were moved here from that case.', 'lookup', 17, 'clear', 1);
INSERT INTO _section_field (section_id, field_id, position) VALUES (36, 1727, 17);

CREATE TABLE split_item (
  item_id     INTEGER NOT NULL REFERENCES item(id) ON DELETE CASCADE,
  case_id     INTEGER NOT NULL REFERENCES support_case(id) ON DELETE CASCADE,
  to_case_id  INTEGER NOT NULL REFERENCES support_case(id) ON DELETE CASCADE,
  is_copy     INTEGER NOT NULL DEFAULT 0 CHECK (is_copy IN (0, 1)),
  PRIMARY KEY (item_id, to_case_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX split_item_case ON split_item (case_id);
CREATE INDEX split_item_to   ON split_item (to_case_id);

DROP TRIGGER field_history_values;
DROP TRIGGER field_history_values_changed;
CREATE TRIGGER field_history_values BEFORE INSERT ON field_history
  WHEN NEW.event NOT IN ('changed', 'deleted', 'restored', 'converted', 'merged', 'unmerged', 'approval', 'meeting', 'routing', 'split')
  BEGIN SELECT RAISE(ABORT, 'field_history: an event that is not allowed'); END;
CREATE TRIGGER field_history_values_changed BEFORE UPDATE OF event ON field_history
  WHEN NEW.event NOT IN ('changed', 'deleted', 'restored', 'converted', 'merged', 'unmerged', 'approval', 'meeting', 'routing', 'split')
  BEGIN SELECT RAISE(ABORT, 'field_history: an event that is not allowed'); END;

-- The ready-made reply to a new case leaves out a case made by a split: its customer is already
-- being answered on the case it came from. Said in its condition, as a version of its own; a
-- company that made the flow its own keeps what it made.
INSERT INTO flow_version (flow_id, number, trigger_kind, trigger_detail, criteria, steps)
  SELECT f.id, 2, v.trigger_kind, v.trigger_detail, 'NOT(ISBLANK(Contact.Email)) && ISBLANK(SplitFromId)', v.steps
  FROM flow f JOIN flow_version v ON v.flow_id = f.id AND v.number = 1
  WHERE f.template = 'case_reply' AND v.criteria = 'NOT(ISBLANK(Contact.Email))' AND NOT EXISTS (SELECT 1 FROM flow_version x WHERE x.flow_id = f.id AND x.number > 1);
UPDATE flow SET version_id = (SELECT id FROM flow_version WHERE flow_id = flow.id AND number = 2)
  WHERE template = 'case_reply' AND version_id = (SELECT id FROM flow_version WHERE flow_id = flow.id AND number = 1)
    AND EXISTS (SELECT 1 FROM flow_version WHERE flow_id = flow.id AND number = 2 AND criteria LIKE '%SplitFromId%');
