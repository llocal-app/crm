-- The tables the CRM shares with the other apps on its foundation hold no list of the CRM's own:
-- the engine knows what each may say. Only the checks go, in place, so no row is touched.
ALTER TABLE _object ADD COLUMN defined TEXT;

DROP TRIGGER conversation_values;
DROP TRIGGER conversation_values_changed;
DROP TRIGGER conversation_link_values;
DROP TRIGGER conversation_link_values_changed;
DROP TRIGGER field_history_values;
DROP TRIGGER field_history_values_changed;
DROP TRIGGER item_values;
DROP TRIGGER item_values_changed;
CREATE TRIGGER item_values BEFORE INSERT ON item
  WHEN NEW.direction NOT IN ('in', 'out') OR NEW.delivery NOT IN ('waiting', 'sent', 'failed', 'bounced')
  BEGIN SELECT RAISE(ABORT, 'item: a direction or delivery that is not allowed'); END;
CREATE TRIGGER item_values_changed BEFORE UPDATE OF direction, delivery ON item
  WHEN NEW.direction NOT IN ('in', 'out') OR NEW.delivery NOT IN ('waiting', 'sent', 'failed', 'bounced')
  BEGIN SELECT RAISE(ABORT, 'item: a direction or delivery that is not allowed'); END;

PRAGMA writable_schema = ON;
UPDATE sqlite_schema SET sql = replace(sql, 'home_app           TEXT NOT NULL DEFAULT ''sales''', 'home_app           TEXT NOT NULL DEFAULT ''''') WHERE name = 'user_setting';
UPDATE sqlite_schema SET sql = replace(sql, 'CHECK ((type = ''lookup'') =', 'CHECK ((type IN (''lookup'', ''multi_lookup'')) =') WHERE name = '_field';
UPDATE sqlite_schema SET sql = replace(sql, 'CHECK (kind = ''support'' OR', 'CHECK (kind <> ''personal'' OR') WHERE name = 'mailbox';
UPDATE sqlite_schema SET sql = substr(sql, 1, list.at - 1) || substr(sql, list.at + instr(substr(sql, list.at), '))') + 1)
  FROM (SELECT m.name, instr(m.sql, ' CHECK (' || column2 || ' IN (') AS at FROM sqlite_schema m JOIN (VALUES
    ('_field', 'type'), ('_list_view', 'scope'), ('_picklist_value', 'meaning'), ('_tab', 'app'), ('user_setting', 'home_app'),
    ('stage', 'category'), ('notification', 'kind'), ('flow_version', 'trigger_kind'), ('folder', 'kind'), ('webhook', 'kind'),
    ('integration', 'kind'), ('connect_state', 'kind'), ('mailbox', 'kind'), ('import_run', 'kind'), ('outbox', 'purpose')) ON m.name = column1) list
  WHERE sqlite_schema.name = list.name AND list.at > 0;
UPDATE sqlite_schema SET sql = substr(sql, 1, list.at - 1) || substr(sql, list.at + instr(substr(sql, list.at), '))') + 1)
  FROM (SELECT m.name, instr(m.sql, ' CHECK (' || column2 || ' IN (') AS at FROM sqlite_schema m JOIN (VALUES
    ('_field', 'formula_type'), ('_list_view', 'layout'), ('stage', 'forecast_category'), ('connect_state', 'mailbox')) ON m.name = column1) list
  WHERE sqlite_schema.name = list.name AND list.at > 0;
PRAGMA writable_schema = RESET;

-- What a picklist's value means is said beside it, which is where a report takes its colour from.
UPDATE _picklist_value SET meaning = lower(value) WHERE field_id = 1719;
UPDATE _picklist_value SET meaning = 'won' WHERE field_id = 808 AND value = 'closed';
