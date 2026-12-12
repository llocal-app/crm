-- Sales: what a stage asks for, the fields a pipeline shows, a manager's call on the forecast,
-- whom a deal was lost to and why a lead is no good.

ALTER TABLE stage_field ADD COLUMN is_blocking INTEGER NOT NULL DEFAULT 1 CHECK (is_blocking IN (0, 1));

CREATE TABLE pipeline_field (            -- the fields a record on this pipeline shows, in order; none: every field
  pipeline_id  INTEGER NOT NULL REFERENCES pipeline(id) ON DELETE CASCADE,
  field_id     INTEGER NOT NULL REFERENCES _field(id) ON DELETE CASCADE,
  position     INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (pipeline_id, field_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE forecast_call (             -- a manager's own figure for what a person will close in a month or a quarter
  user_id     INTEGER NOT NULL REFERENCES _user(id),
  start_date  TEXT NOT NULL CHECK (start_date IS date(start_date, 'start of month')),   -- the period's first day
  months      INTEGER NOT NULL CHECK (months IN (1, 3)),
  amount      INTEGER NOT NULL,
  called_by   INTEGER NOT NULL REFERENCES _user(id),
  called_at   TEXT NOT NULL CHECK (called_at IS strftime('%Y-%m-%dT%H:%M:%SZ', called_at)),
  PRIMARY KEY (user_id, start_date, months)
) STRICT, WITHOUT ROWID;

ALTER TABLE opportunity ADD COLUMN lost_to TEXT;
ALTER TABLE person ADD COLUMN unqualified_reason TEXT;

INSERT INTO _field (id, object_id, name, column_name, alias, only_for_id, label, type, is_tracked) VALUES
  (820, 8, 'lost_to', 'lost_to', NULL, NULL, 'Lost To', 'text', 0),
  (535, 5, 'unqualified_reason', 'unqualified_reason', NULL, 6, 'Unqualified Reason', 'picklist', 1);
INSERT INTO _picklist_value (field_id, value, label, position) VALUES
  (535, 'Junk', 'Junk', 1), (535, 'No budget', 'No budget', 2), (535, 'Wrong person', 'Wrong person', 3), (535, 'Went elsewhere', 'Went elsewhere', 4);
INSERT INTO _section_field (section_id, field_id, position) VALUES (13, 820, 15), (5, 535, 20);

-- Closing as lost asks why, and reminds to say whom to.
INSERT INTO stage_field (stage_id, field_id, is_blocking) SELECT id, 814, 1 FROM stage WHERE pipeline_id = 1 AND category = 'lost';
INSERT INTO stage_field (stage_id, field_id, is_blocking) SELECT id, 820, 0 FROM stage WHERE pipeline_id = 1 AND category = 'lost';

INSERT INTO _validation_rule (object_id, name, criteria, message, field_id) VALUES
  (6, 'An unqualified lead says why', 'AND(ISPICKVAL(status, "Unqualified"), ISBLANK(unqualified_reason))', 'Say why it is unqualified.', 535);
