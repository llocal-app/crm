-- More than one set of business hours. A schedule is a row of business_hours no booking page
-- keeps for itself, and the company's (company.business_hours_id) is the default. A holiday
-- belongs to as many schedules as it is kept by, a team's cases count in its schedule, and a
-- case counts in its own: its team's or the default when it is made or handed on, unless
-- someone chose them. A response time counts every hour, the case's hours, or hours it names.
ALTER TABLE business_hours ADD COLUMN is_booking INTEGER NOT NULL DEFAULT 0 CHECK (is_booking IN (0, 1));
UPDATE business_hours SET is_booking = 1 WHERE name GLOB 'Booking page *' AND id IN (SELECT business_hours_id FROM booking_page WHERE business_hours_id IS NOT NULL);

PRAGMA legacy_alter_table = ON;
ALTER TABLE holiday RENAME TO holiday_was;
CREATE TABLE holiday (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL,
  start_date  TEXT NOT NULL CHECK (start_date IS date(start_date)),
  end_date    TEXT NOT NULL CHECK (end_date IS date(end_date)),
  CHECK (end_date >= start_date)
) STRICT;
CREATE TABLE holiday_hours (
  holiday_id         INTEGER NOT NULL REFERENCES holiday(id) ON DELETE CASCADE,
  business_hours_id  INTEGER NOT NULL REFERENCES business_hours(id) ON DELETE CASCADE,
  PRIMARY KEY (holiday_id, business_hours_id)
) STRICT, WITHOUT ROWID;
INSERT INTO holiday SELECT id, name, start_date, end_date FROM holiday_was;
INSERT INTO holiday_hours SELECT id, business_hours_id FROM holiday_was;
DROP TABLE holiday_was;
PRAGMA legacy_alter_table = OFF;
CREATE INDEX holiday_hours_schedule ON holiday_hours (business_hours_id);

CREATE TABLE team_hours (
  team_id            INTEGER PRIMARY KEY REFERENCES _group(id),
  business_hours_id  INTEGER NOT NULL REFERENCES business_hours(id) ON DELETE CASCADE
) STRICT;
CREATE INDEX team_hours_schedule ON team_hours (business_hours_id);

ALTER TABLE sla_policy ADD COLUMN is_all_day INTEGER NOT NULL DEFAULT 0 CHECK (is_all_day IN (0, 1));
UPDATE sla_policy SET is_all_day = 1 WHERE business_hours_id IS NULL;
UPDATE sla_policy SET business_hours_id = NULL WHERE business_hours_id = (SELECT business_hours_id FROM company);

ALTER TABLE support_case ADD COLUMN business_hours_id INTEGER REFERENCES business_hours(id) ON DELETE SET NULL;
ALTER TABLE support_case ADD COLUMN is_hours_chosen INTEGER NOT NULL DEFAULT 0 CHECK (is_hours_chosen IN (0, 1));
CREATE INDEX support_case_hours ON support_case (business_hours_id) WHERE business_hours_id IS NOT NULL;
UPDATE support_case SET business_hours_id = (SELECT business_hours_id FROM company);

INSERT INTO _object (name, table_name, kind, label, plural_label) VALUES ('business_hours', 'business_hours', 'kit', 'Business Hours', 'Business Hours');
INSERT INTO _field (object_id, name, column_name, label, type, is_name, is_read_only)
  SELECT id, 'name', 'name', 'Name', 'text', 1, 1 FROM _object WHERE name = 'business_hours'
  UNION ALL SELECT id, 'time_zone', 'time_zone', 'Time Zone', 'text', 0, 1 FROM _object WHERE name = 'business_hours';
INSERT INTO _field (id, object_id, name, column_name, label, help, type, lookup_object_id, on_delete, is_tracked)
  SELECT 1726, 17, 'business_hours_id', 'business_hours_id', 'Business Hours', 'The hours its promises count: its team’s, or the company’s, unless someone picks others.', 'lookup', id, 'clear', 1
  FROM _object WHERE name = 'business_hours';
INSERT INTO _section_field (section_id, field_id, position) VALUES (34, 1726, 15);
