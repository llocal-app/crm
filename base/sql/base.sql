CREATE TABLE _object (
  id               INTEGER PRIMARY KEY,
  name             TEXT NOT NULL UNIQUE,
  table_name       TEXT NOT NULL,
  kind             TEXT NOT NULL DEFAULT 'record' CHECK (kind IN ('record', 'detail', 'base', 'kit', 'talk')),
  base_id          INTEGER REFERENCES _object(id),
  parent_field_id  INTEGER REFERENCES _field(id),
  default_access   TEXT CHECK (default_access IN ('edit', 'read', 'private', 'parent')),
  label            TEXT NOT NULL,
  plural_label     TEXT NOT NULL,
  icon             TEXT NOT NULL DEFAULT '',
  is_custom        INTEGER NOT NULL DEFAULT 0 CHECK (is_custom IN (0, 1)),
  defined          TEXT,
  removed_at       TEXT CHECK (removed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', removed_at)),
  created_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by       INTEGER REFERENCES _user(id),
  CHECK (is_custom = (name GLOB '*__c')),
  CHECK ((kind = 'record') = (default_access IS NOT NULL)),
  CHECK (parent_field_id IS NULL OR kind = 'detail' OR default_access = 'parent'),
  CHECK (base_id IS NULL OR kind IN ('record', 'detail'))
) STRICT;

CREATE TABLE _field (
  id                    INTEGER PRIMARY KEY,
  object_id             INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,
  name                  TEXT NOT NULL,
  column_name           TEXT,
  alias                 TEXT,
  only_for_id           INTEGER REFERENCES _object(id),
  label                 TEXT NOT NULL,
  help                  TEXT NOT NULL DEFAULT '',
  type                  TEXT NOT NULL,
  length                INTEGER,
  scale                 INTEGER,
  lookup_object_id      INTEGER REFERENCES _object(id),
  on_delete             TEXT CHECK (on_delete IN ('clear', 'cascade', 'restrict')),
  values_field_id       INTEGER REFERENCES _field(id),
  controlling_field_id  INTEGER REFERENCES _field(id),
  format                TEXT,
  next_number           INTEGER,
  formula               TEXT,
  formula_type          TEXT,
  rollup_fn             TEXT CHECK (rollup_fn IN ('count', 'sum', 'min', 'max')),
  rollup_object_id      INTEGER REFERENCES _object(id),
  rollup_lookup_id      INTEGER REFERENCES _field(id),
  rollup_field_id       INTEGER REFERENCES _field(id),
  rollup_filter         TEXT,
  default_value         TEXT,
  is_required           INTEGER NOT NULL DEFAULT 0 CHECK (is_required IN (0, 1)),
  is_unique             INTEGER NOT NULL DEFAULT 0 CHECK (is_unique IN (0, 1)),
  is_indexed            INTEGER NOT NULL DEFAULT 0 CHECK (is_indexed IN (0, 1)),
  is_tracked            INTEGER NOT NULL DEFAULT 0 CHECK (is_tracked IN (0, 1)),
  is_searchable         INTEGER NOT NULL DEFAULT 0 CHECK (is_searchable IN (0, 1)),
  is_name               INTEGER NOT NULL DEFAULT 0 CHECK (is_name IN (0, 1)),
  is_read_only          INTEGER NOT NULL DEFAULT 0 CHECK (is_read_only IN (0, 1)),
  is_custom             INTEGER NOT NULL DEFAULT 0 CHECK (is_custom IN (0, 1)),
  removed_at            TEXT CHECK (removed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', removed_at)),
  created_at            TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by            INTEGER REFERENCES _user(id),
  UNIQUE (object_id, column_name),
  CHECK (is_custom = (name GLOB '*__c')),
  CHECK ((type = 'formula') = (column_name IS NULL)),
  CHECK (column_name IS NULL OR is_custom = (column_name GLOB '*__c')),
  CHECK (is_custom = 1 OR column_name IS NULL OR column_name = name),
  CHECK ((type IN ('lookup', 'multi_lookup')) = (lookup_object_id IS NOT NULL)),
  CHECK ((type = 'formula') = (formula IS NOT NULL)),
  CHECK ((type = 'formula') = (formula_type IS NOT NULL)),
  CHECK ((type = 'rollup') = (rollup_fn IS NOT NULL)),
  CHECK ((type = 'auto_number') = (format IS NOT NULL))
) STRICT;
CREATE UNIQUE INDEX _field_is_name ON _field (object_id) WHERE is_name = 1;
CREATE UNIQUE INDEX _field_named ON _field (object_id, coalesce(only_for_id, 0), name) WHERE removed_at IS NULL;

CREATE TABLE _picklist_value (
  id          INTEGER PRIMARY KEY,
  field_id    INTEGER NOT NULL REFERENCES _field(id) ON DELETE CASCADE,
  value       TEXT NOT NULL CHECK (value NOT LIKE '%;%'),
  label       TEXT NOT NULL,
  position    INTEGER NOT NULL DEFAULT 0,
  color       TEXT NOT NULL DEFAULT '',
  meaning     TEXT,
  is_default  INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0, 1)),
  is_active   INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  UNIQUE (field_id, value)
) STRICT;
CREATE UNIQUE INDEX _picklist_value_default ON _picklist_value (field_id) WHERE is_default = 1;

CREATE TABLE _picklist_dependency (
  value_id              INTEGER NOT NULL REFERENCES _picklist_value(id) ON DELETE CASCADE,
  controlling_value_id  INTEGER NOT NULL REFERENCES _picklist_value(id) ON DELETE CASCADE,
  PRIMARY KEY (value_id, controlling_value_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE _section (
  id         INTEGER PRIMARY KEY,
  object_id  INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,
  label      TEXT NOT NULL,
  position   INTEGER NOT NULL DEFAULT 0,
  UNIQUE (object_id, label)
) STRICT;

CREATE TABLE _section_field (
  section_id  INTEGER NOT NULL REFERENCES _section(id) ON DELETE CASCADE,
  field_id    INTEGER NOT NULL REFERENCES _field(id) ON DELETE CASCADE,
  position    INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (section_id, field_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE _list_view (
  id              INTEGER PRIMARY KEY,
  object_id       INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,
  name            TEXT NOT NULL,
  user_id         INTEGER REFERENCES _user(id),
  scope           TEXT NOT NULL DEFAULT 'all',
  filters         TEXT NOT NULL DEFAULT '[]',
  columns         TEXT NOT NULL DEFAULT '[]',
  sort            TEXT NOT NULL DEFAULT '[]',
  layout          TEXT NOT NULL DEFAULT 'table',
  board_field_id  INTEGER REFERENCES _field(id),
  position        INTEGER NOT NULL DEFAULT 0,
  is_standard     INTEGER NOT NULL DEFAULT 0 CHECK (is_standard IN (0, 1)),
  created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  updated_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at))
) STRICT;

CREATE TABLE _tab (
  app        TEXT NOT NULL,
  object_id  INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,
  position   INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (app, object_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE _validation_rule (
  id         INTEGER PRIMARY KEY,
  object_id  INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,
  name       TEXT NOT NULL,
  criteria   TEXT NOT NULL,
  message    TEXT NOT NULL,
  field_id   INTEGER REFERENCES _field(id) ON DELETE SET NULL,
  is_active  INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  UNIQUE (object_id, name)
) STRICT;

CREATE TABLE company (
  id                 INTEGER PRIMARY KEY CHECK (id = 1),
  name               TEXT NOT NULL DEFAULT '',
  currency           TEXT NOT NULL DEFAULT 'USD',
  currency_digits    INTEGER NOT NULL DEFAULT 2 CHECK (currency_digits BETWEEN 0 AND 4),
  time_zone          TEXT NOT NULL DEFAULT 'UTC',
  fiscal_year_month  INTEGER NOT NULL DEFAULT 1 CHECK (fiscal_year_month BETWEEN 1 AND 12),
  business_hours_id  INTEGER REFERENCES business_hours(id) ON DELETE SET NULL,
  notice_mailbox_id  INTEGER REFERENCES mailbox(id),
  ticked_at          TEXT CHECK (ticked_at IS strftime('%Y-%m-%dT%H:%M:%SZ', ticked_at)),
  updated_at         TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at)),
  updated_by         INTEGER REFERENCES _user(id),
  language           TEXT NOT NULL DEFAULT 'en',
  languages          TEXT NOT NULL DEFAULT '["en"]' CHECK (json_valid(languages) AND json_type(languages) = 'array'),
  week_start         INTEGER CHECK (week_start BETWEEN 1 AND 7)
) STRICT;

CREATE TABLE company_domain (
  domain  TEXT PRIMARY KEY CHECK (domain = lower(domain))
) STRICT, WITHOUT ROWID;

CREATE TABLE user_setting (
  user_id            INTEGER PRIMARY KEY REFERENCES _user(id),
  is_away            INTEGER NOT NULL DEFAULT 0 CHECK (is_away IN (0, 1)),
  time_zone          TEXT,
  signature          TEXT NOT NULL DEFAULT '',
  notify             TEXT NOT NULL DEFAULT '{}',
  home_app           TEXT NOT NULL DEFAULT '',
  home_dashboard_id  INTEGER REFERENCES dashboard(id) ON DELETE SET NULL,
  updated_at         TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at)),
  language           TEXT
) STRICT;

CREATE TABLE user_seen (
  user_id   INTEGER PRIMARY KEY REFERENCES _user(id),
  first_at  TEXT NOT NULL CHECK (first_at IS strftime('%Y-%m-%dT%H:%M:%SZ', first_at)),
  last_at   TEXT NOT NULL CHECK (last_at IS strftime('%Y-%m-%dT%H:%M:%SZ', last_at))
) STRICT;

CREATE TABLE object_access (
  role            TEXT NOT NULL,
  object_id       INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,
  can_create      INTEGER NOT NULL DEFAULT 0 CHECK (can_create IN (0, 1)),
  can_read        INTEGER NOT NULL DEFAULT 0 CHECK (can_read IN (0, 1)),
  can_edit        INTEGER NOT NULL DEFAULT 0 CHECK (can_edit IN (0, 1)),
  can_delete      INTEGER NOT NULL DEFAULT 0 CHECK (can_delete IN (0, 1)),
  can_view_all    INTEGER NOT NULL DEFAULT 0 CHECK (can_view_all IN (0, 1)),
  can_modify_all  INTEGER NOT NULL DEFAULT 0 CHECK (can_modify_all IN (0, 1)),
  PRIMARY KEY (role, object_id),
  CHECK (can_read = 1 OR can_create + can_edit + can_delete + can_view_all + can_modify_all = 0),
  CHECK (can_edit = 1 OR can_delete = 0),
  CHECK (can_modify_all = 0 OR can_edit + can_delete + can_view_all = 3)
) STRICT, WITHOUT ROWID;

CREATE TABLE field_access (
  role      TEXT NOT NULL,
  field_id  INTEGER NOT NULL REFERENCES _field(id) ON DELETE CASCADE,
  access    TEXT NOT NULL CHECK (access IN ('hidden', 'read_only')),
  PRIMARY KEY (role, field_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE team_object (
  team_id    INTEGER NOT NULL REFERENCES _group(id),
  object_id  INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,
  PRIMARY KEY (team_id, object_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE setup_audit (
  id          INTEGER PRIMARY KEY,
  changed_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (changed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', changed_at)),
  user_id     INTEGER REFERENCES _user(id),
  through     TEXT,
  area        TEXT NOT NULL,
  operation   TEXT NOT NULL CHECK (operation IN ('made', 'changed', 'removed', 'restored', 'erased')),
  target      TEXT NOT NULL,
  detail      TEXT NOT NULL DEFAULT '{}'
) STRICT;

CREATE TABLE record (
  id                INTEGER PRIMARY KEY AUTOINCREMENT,
  object_id         INTEGER NOT NULL REFERENCES _object(id),
  name              TEXT NOT NULL DEFAULT '' COLLATE NOCASE,
  owner_id          INTEGER REFERENCES _user(id),
  owner_team_id     INTEGER REFERENCES _group(id),
  created_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by        INTEGER REFERENCES _user(id),
  created_through   TEXT,
  updated_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at)),
  updated_by        INTEGER REFERENCES _user(id),
  last_activity_at  TEXT CHECK (last_activity_at IS strftime('%Y-%m-%dT%H:%M:%SZ', last_activity_at)),
  deleted_at        TEXT CHECK (deleted_at IS strftime('%Y-%m-%dT%H:%M:%SZ', deleted_at)),
  deleted_by        INTEGER REFERENCES _user(id),
  deleted_with_id   INTEGER REFERENCES record(id) ON DELETE CASCADE
) STRICT;
CREATE INDEX record_created ON record (object_id, created_at) WHERE deleted_at IS NULL;
CREATE INDEX record_deleted ON record (deleted_at) WHERE deleted_at IS NOT NULL;
CREATE INDEX record_deleted_with ON record (deleted_with_id) WHERE deleted_with_id IS NOT NULL;
CREATE INDEX record_name ON record (object_id, name) WHERE deleted_at IS NULL;
CREATE INDEX record_owner ON record (object_id, owner_id, updated_at) WHERE deleted_at IS NULL AND owner_id IS NOT NULL;
CREATE INDEX record_team ON record (object_id, owner_team_id) WHERE deleted_at IS NULL AND owner_team_id IS NOT NULL;
CREATE INDEX record_updated ON record (object_id, updated_at) WHERE deleted_at IS NULL;
CREATE TRIGGER record_unsearch AFTER DELETE ON record BEGIN DELETE FROM search WHERE rowid = OLD.id; END;

CREATE TABLE record_link (
  record_id   INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  related_id  INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  label       TEXT,
  PRIMARY KEY (record_id, related_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX record_link_related ON record_link (related_id, record_id);

CREATE TABLE pipeline (
  id          INTEGER PRIMARY KEY,
  object_id   INTEGER NOT NULL REFERENCES _object(id),
  name        TEXT NOT NULL,
  position    INTEGER NOT NULL DEFAULT 0,
  is_default  INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0, 1)),
  is_active   INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  UNIQUE (object_id, name)
) STRICT;
CREATE UNIQUE INDEX pipeline_default ON pipeline (object_id) WHERE is_default = 1;

CREATE TABLE stage (
  id                 INTEGER PRIMARY KEY,
  pipeline_id        INTEGER NOT NULL REFERENCES pipeline(id) ON DELETE CASCADE,
  name               TEXT NOT NULL,
  position           INTEGER NOT NULL DEFAULT 0,
  category           TEXT NOT NULL,
  probability        INTEGER CHECK (probability BETWEEN 0 AND 100),
  forecast_category  TEXT,
  guidance           TEXT NOT NULL DEFAULT '',
  color              TEXT NOT NULL DEFAULT '',
  is_active          INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  stall_days         INTEGER CHECK (stall_days BETWEEN 1 AND 365),
  UNIQUE (pipeline_id, name)
) STRICT;

CREATE TABLE stage_field (
  stage_id     INTEGER NOT NULL REFERENCES stage(id) ON DELETE CASCADE,
  field_id     INTEGER NOT NULL REFERENCES _field(id) ON DELETE CASCADE,
  is_blocking  INTEGER NOT NULL DEFAULT 1 CHECK (is_blocking IN (0, 1)),
  PRIMARY KEY (stage_id, field_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE pipeline_field (
  pipeline_id  INTEGER NOT NULL REFERENCES pipeline(id) ON DELETE CASCADE,
  field_id     INTEGER NOT NULL REFERENCES _field(id) ON DELETE CASCADE,
  position     INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (pipeline_id, field_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE conversation (
  id               INTEGER PRIMARY KEY,
  kind             TEXT NOT NULL,
  subject          TEXT NOT NULL DEFAULT '',
  private_user_id  INTEGER REFERENCES _user(id),
  item_count       INTEGER NOT NULL DEFAULT 0,
  last_item_at     TEXT CHECK (last_item_at IS strftime('%Y-%m-%dT%H:%M:%SZ', last_item_at)),
  created_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at))
) STRICT;
CREATE INDEX conversation_private ON conversation (private_user_id) WHERE private_user_id IS NOT NULL;

CREATE TABLE item (
  id                INTEGER PRIMARY KEY AUTOINCREMENT,
  conversation_id   INTEGER NOT NULL REFERENCES conversation(id) ON DELETE CASCADE,
  kind              TEXT NOT NULL,
  direction         TEXT,
  is_public         INTEGER NOT NULL DEFAULT 1 CHECK (is_public IN (0, 1)),
  occurred_at       TEXT NOT NULL CHECK (occurred_at IS strftime('%Y-%m-%dT%H:%M:%SZ', occurred_at)),
  subject           TEXT,
  ref               TEXT,
  ref_key           INTEGER,
  reply_to_ref      TEXT,
  url               TEXT,
  mailbox_id        INTEGER REFERENCES mailbox(id),
  has_attachments   INTEGER NOT NULL DEFAULT 0 CHECK (has_attachments IN (0, 1)),
  delivery          TEXT,
  duration_seconds  INTEGER,
  outcome           TEXT,
  created_by        INTEGER REFERENCES _user(id),
  created_through   TEXT,
  created_at        TEXT CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  updated_at        TEXT CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at)),
  body              TEXT NOT NULL DEFAULT '',
  CHECK ((ref IS NULL) = (ref_key IS NULL))
) STRICT;
CREATE INDEX item_conversation ON item (conversation_id, occurred_at);
CREATE UNIQUE INDEX item_ref ON item (ref_key) WHERE ref_key IS NOT NULL;
CREATE TRIGGER item_unsearch AFTER DELETE ON item BEGIN DELETE FROM item_search WHERE rowid = OLD.id; END;
CREATE TRIGGER item_values BEFORE INSERT ON item
  WHEN NEW.direction NOT IN ('in', 'out') OR NEW.delivery NOT IN ('waiting', 'sent', 'failed', 'bounced')
  BEGIN SELECT RAISE(ABORT, 'item: a direction or delivery that is not allowed'); END;
CREATE TRIGGER item_values_changed BEFORE UPDATE OF direction, delivery ON item
  WHEN NEW.direction NOT IN ('in', 'out') OR NEW.delivery NOT IN ('waiting', 'sent', 'failed', 'bounced')
  BEGIN SELECT RAISE(ABORT, 'item: a direction or delivery that is not allowed'); END;

CREATE TABLE item_mention (
  item_id  INTEGER NOT NULL REFERENCES item(id) ON DELETE CASCADE,
  user_id  INTEGER NOT NULL REFERENCES _user(id),
  PRIMARY KEY (item_id, user_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE conversation_link (
  conversation_id  INTEGER NOT NULL REFERENCES conversation(id) ON DELETE CASCADE,
  record_id        INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  reason           TEXT NOT NULL,
  via_record_id    INTEGER REFERENCES record(id) ON DELETE CASCADE,
  created_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by       INTEGER REFERENCES _user(id),
  PRIMARY KEY (conversation_id, record_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX conversation_link_record ON conversation_link (record_id, conversation_id);
CREATE INDEX conversation_link_via ON conversation_link (via_record_id) WHERE via_record_id IS NOT NULL;

CREATE TABLE item_bin (
  id          INTEGER PRIMARY KEY,
  kind        TEXT NOT NULL,
  record_id   INTEGER REFERENCES record(id) ON DELETE CASCADE,
  said        TEXT NOT NULL DEFAULT '',
  created_by  INTEGER REFERENCES _user(id),
  deleted_by  INTEGER REFERENCES _user(id),
  deleted_at  TEXT NOT NULL CHECK (deleted_at IS strftime('%Y-%m-%dT%H:%M:%SZ', deleted_at)),
  endpoints   TEXT NOT NULL DEFAULT '[]',
  kept        TEXT NOT NULL
) STRICT;
CREATE INDEX item_bin_deleted ON item_bin (deleted_at);
CREATE INDEX item_bin_record ON item_bin (record_id);

CREATE TABLE external_ref (
  ref            TEXT PRIMARY KEY,
  record_id      INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  import_run_id  INTEGER REFERENCES import_run(id),
  url            TEXT,
  content_hash   TEXT,
  seen_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (seen_at IS strftime('%Y-%m-%dT%H:%M:%SZ', seen_at)),
  loaded         TEXT
) STRICT, WITHOUT ROWID;
CREATE INDEX external_ref_record ON external_ref (record_id);
CREATE INDEX external_ref_run ON external_ref (import_run_id) WHERE import_run_id IS NOT NULL;

CREATE TABLE file (
  id               INTEGER PRIMARY KEY,
  record_id        INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  item_id          INTEGER REFERENCES item(id) ON DELETE SET NULL,
  name             TEXT NOT NULL,
  sha256           TEXT NOT NULL,
  size             INTEGER NOT NULL,
  media_type       TEXT NOT NULL,
  created_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by       INTEGER REFERENCES _user(id),
  created_through  TEXT
) STRICT;
CREATE INDEX file_item ON file (item_id) WHERE item_id IS NOT NULL;
CREATE INDEX file_record ON file (record_id);
CREATE INDEX file_sha256 ON file (sha256);

CREATE TABLE tag (
  id     INTEGER PRIMARY KEY,
  name   TEXT NOT NULL UNIQUE COLLATE NOCASE,
  color  TEXT NOT NULL DEFAULT ''
) STRICT;

CREATE TABLE record_tag (
  record_id  INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  tag_id     INTEGER NOT NULL REFERENCES tag(id) ON DELETE CASCADE,
  PRIMARY KEY (record_id, tag_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX record_tag_tag ON record_tag (tag_id, record_id);

CREATE TABLE follower (
  record_id  INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  user_id    INTEGER NOT NULL REFERENCES _user(id),
  PRIMARY KEY (record_id, user_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX follower_user ON follower (user_id, record_id);

CREATE TABLE recent_view (
  record_id  INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  user_id    INTEGER NOT NULL REFERENCES _user(id),
  viewed_at  TEXT NOT NULL CHECK (viewed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', viewed_at)),
  PRIMARY KEY (record_id, user_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX recent_view_user ON recent_view (user_id, viewed_at);

CREATE TABLE field_history (
  id          INTEGER PRIMARY KEY,
  record_id   INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  field_id    INTEGER REFERENCES _field(id),
  event       TEXT NOT NULL DEFAULT 'changed',
  old_value   TEXT,
  new_value   TEXT,
  changed_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (changed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', changed_at)),
  changed_by  INTEGER REFERENCES _user(id),
  through     TEXT,
  CHECK ((event = 'changed') = (field_id IS NOT NULL))
) STRICT;
CREATE INDEX field_history_field ON field_history (field_id, changed_at) WHERE field_id IS NOT NULL;
CREATE INDEX field_history_record ON field_history (record_id, changed_at);

CREATE TABLE notification (
  id          INTEGER PRIMARY KEY,
  user_id     INTEGER NOT NULL REFERENCES _user(id),
  kind        TEXT NOT NULL,
  record_id   INTEGER REFERENCES record(id) ON DELETE CASCADE,
  report_id   INTEGER REFERENCES report(id) ON DELETE CASCADE,
  actor_id    INTEGER REFERENCES _user(id),
  body        TEXT NOT NULL DEFAULT '',
  once        TEXT,
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  read_at     TEXT CHECK (read_at IS strftime('%Y-%m-%dT%H:%M:%SZ', read_at)),
  mailed_at   TEXT CHECK (mailed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', mailed_at))
) STRICT;
CREATE UNIQUE INDEX notification_once ON notification (user_id, once) WHERE once IS NOT NULL;
CREATE INDEX notification_record ON notification (record_id) WHERE record_id IS NOT NULL;
CREATE INDEX notification_report ON notification (report_id) WHERE report_id IS NOT NULL;
CREATE INDEX notification_unread ON notification (user_id, record_id) WHERE read_at IS NULL;
CREATE INDEX notification_user ON notification (user_id, created_at, id);

CREATE TABLE job (
  id             INTEGER PRIMARY KEY,
  kind           TEXT NOT NULL,
  about          TEXT NOT NULL DEFAULT '',
  payload        TEXT NOT NULL DEFAULT '{}',
  progress       TEXT NOT NULL DEFAULT '{}',
  run_at         TEXT NOT NULL CHECK (run_at IS strftime('%Y-%m-%dT%H:%M:%SZ', run_at)),
  lease_ends_at  TEXT CHECK (lease_ends_at IS strftime('%Y-%m-%dT%H:%M:%SZ', lease_ends_at)),
  tries          INTEGER NOT NULL DEFAULT 0,
  error          TEXT NOT NULL DEFAULT '',
  failed_at      TEXT CHECK (failed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', failed_at)),
  created_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  ran_at         TEXT CHECK (ran_at IS strftime('%Y-%m-%dT%H:%M:%SZ', ran_at)),
  UNIQUE (kind, about)
) STRICT;
CREATE INDEX job_due ON job (run_at) WHERE failed_at IS NULL;

CREATE TABLE flow (
  id           INTEGER PRIMARY KEY,
  name         TEXT NOT NULL UNIQUE,
  object_id    INTEGER REFERENCES _object(id) ON DELETE CASCADE,
  version_id   INTEGER REFERENCES flow_version(id),
  is_active    INTEGER NOT NULL DEFAULT 0 CHECK (is_active IN (0, 1)),
  template     TEXT UNIQUE,
  last_run_at  TEXT CHECK (last_run_at IS strftime('%Y-%m-%dT%H:%M:%SZ', last_run_at)),
  turns        TEXT NOT NULL DEFAULT '{}',
  created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by   INTEGER REFERENCES _user(id)
) STRICT;

CREATE TABLE flow_version (
  id              INTEGER PRIMARY KEY,
  flow_id         INTEGER NOT NULL REFERENCES flow(id) ON DELETE CASCADE,
  number          INTEGER NOT NULL,
  trigger_kind    TEXT NOT NULL,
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

CREATE TABLE flow_run (
  id               INTEGER PRIMARY KEY,
  flow_version_id  INTEGER NOT NULL REFERENCES flow_version(id) ON DELETE CASCADE,
  record_id        INTEGER REFERENCES record(id) ON DELETE CASCADE,
  state            TEXT NOT NULL DEFAULT 'running' CHECK (state IN ('running', 'waiting', 'done', 'failed', 'stopped')),
  step             INTEGER NOT NULL DEFAULT 0,
  wake_at          TEXT CHECK (wake_at IS strftime('%Y-%m-%dT%H:%M:%SZ', wake_at)),
  depth            INTEGER NOT NULL DEFAULT 0 CHECK (depth BETWEEN 0 AND 5),
  started_by       INTEGER REFERENCES _user(id),
  once             TEXT,
  steps_done       TEXT NOT NULL DEFAULT '[]',
  error            TEXT NOT NULL DEFAULT '',
  started_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (started_at IS strftime('%Y-%m-%dT%H:%M:%SZ', started_at)),
  ended_at         TEXT CHECK (ended_at IS strftime('%Y-%m-%dT%H:%M:%SZ', ended_at)),
  changed          TEXT NOT NULL DEFAULT '{}',
  cause            TEXT NOT NULL DEFAULT '{}'
) STRICT;
CREATE UNIQUE INDEX flow_run_once ON flow_run (once) WHERE once IS NOT NULL;
CREATE INDEX flow_run_record ON flow_run (record_id) WHERE record_id IS NOT NULL;
CREATE INDEX flow_run_version ON flow_run (flow_version_id);

CREATE TABLE approval (
  id                INTEGER PRIMARY KEY,
  record_id         INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  flow_run_id       INTEGER REFERENCES flow_run(id) ON DELETE SET NULL,
  requested_by      INTEGER REFERENCES _user(id),
  approver_id       INTEGER REFERENCES _user(id),
  approver_team_id  INTEGER REFERENCES _group(id),
  approver_role     TEXT,
  state             TEXT NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'approved', 'rejected', 'withdrawn')),
  request           TEXT NOT NULL DEFAULT '',
  answer            TEXT NOT NULL DEFAULT '',
  requested_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (requested_at IS strftime('%Y-%m-%dT%H:%M:%SZ', requested_at)),
  decided_at        TEXT CHECK (decided_at IS strftime('%Y-%m-%dT%H:%M:%SZ', decided_at)),
  decided_by        INTEGER REFERENCES _user(id),
  held              TEXT
) STRICT;
CREATE INDEX approval_flow_run ON approval (flow_run_id) WHERE flow_run_id IS NOT NULL;
CREATE UNIQUE INDEX approval_pending ON approval (record_id) WHERE state = 'pending';
CREATE INDEX approval_record ON approval (record_id);
CREATE INDEX approval_waiting ON approval (approver_id) WHERE state = 'pending';

CREATE TABLE webhook (
  id             INTEGER PRIMARY KEY,
  kind           TEXT NOT NULL,
  name           TEXT NOT NULL UNIQUE,
  url            TEXT,
  secret         BLOB NOT NULL,
  is_active      INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  created_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by     INTEGER REFERENCES _user(id),
  failing_since  TEXT CHECK (failing_since IS strftime('%Y-%m-%dT%H:%M:%SZ', failing_since)),
  paused_at      TEXT CHECK (paused_at IS strftime('%Y-%m-%dT%H:%M:%SZ', paused_at)),
  CHECK ((kind = 'call') = (url IS NOT NULL))
) STRICT;

CREATE TABLE delivery (
  id           INTEGER PRIMARY KEY,
  webhook_id   INTEGER NOT NULL REFERENCES webhook(id) ON DELETE CASCADE,
  ref          TEXT NOT NULL,
  flow_run_id  INTEGER REFERENCES flow_run(id) ON DELETE SET NULL,
  record_id    INTEGER REFERENCES record(id) ON DELETE SET NULL,
  about        TEXT NOT NULL DEFAULT '',
  body         TEXT NOT NULL,
  state        TEXT NOT NULL CHECK (state IN ('sent', 'waiting', 'held', 'failed')),
  tries        INTEGER NOT NULL DEFAULT 0,
  status       INTEGER,
  error        TEXT NOT NULL DEFAULT '',
  created_at   TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  tried_at     TEXT CHECK (tried_at IS strftime('%Y-%m-%dT%H:%M:%SZ', tried_at)),
  next_at      TEXT CHECK (next_at IS strftime('%Y-%m-%dT%H:%M:%SZ', next_at))
) STRICT;
CREATE INDEX delivery_record ON delivery (record_id) WHERE record_id IS NOT NULL;
CREATE UNIQUE INDEX delivery_ref ON delivery (ref);
CREATE INDEX delivery_run ON delivery (flow_run_id) WHERE flow_run_id IS NOT NULL;
CREATE INDEX delivery_webhook ON delivery (webhook_id, id);

CREATE TABLE inbound (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL UNIQUE,
  object_id   INTEGER NOT NULL REFERENCES _object(id),
  mode        TEXT NOT NULL CHECK (mode IN ('create', 'update', 'upsert')),
  key_field   TEXT NOT NULL DEFAULT '',
  mapping     TEXT NOT NULL DEFAULT '[]',
  role        TEXT NOT NULL,
  token_hash  BLOB NOT NULL UNIQUE,
  signature   TEXT NOT NULL DEFAULT '',
  secret      BLOB,
  created_at  TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by  INTEGER REFERENCES _user(id),
  arrived_at  TEXT CHECK (arrived_at IS strftime('%Y-%m-%dT%H:%M:%SZ', arrived_at))
) STRICT;

CREATE TABLE inbound_log (
  id          INTEGER PRIMARY KEY,
  inbound_id  INTEGER NOT NULL REFERENCES inbound(id) ON DELETE CASCADE,
  arrived_at  TEXT NOT NULL CHECK (arrived_at IS strftime('%Y-%m-%dT%H:%M:%SZ', arrived_at)),
  outcome     TEXT NOT NULL CHECK (outcome IN ('made', 'changed', 'refused')),
  record_id   INTEGER REFERENCES record(id) ON DELETE SET NULL,
  said        TEXT NOT NULL DEFAULT '',
  body        TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX inbound_log_inbound ON inbound_log (inbound_id, id);
CREATE INDEX inbound_log_record ON inbound_log (record_id) WHERE record_id IS NOT NULL;

CREATE TABLE machine_key (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL,
  role        TEXT NOT NULL,
  hash        BLOB NOT NULL UNIQUE,
  hint        TEXT NOT NULL,
  created_at  TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by  INTEGER REFERENCES _user(id),
  used_at     TEXT CHECK (used_at IS strftime('%Y-%m-%dT%H:%M:%SZ', used_at)),
  revoked_at  TEXT CHECK (revoked_at IS strftime('%Y-%m-%dT%H:%M:%SZ', revoked_at))
) STRICT;
CREATE UNIQUE INDEX machine_key_name ON machine_key (name) WHERE revoked_at IS NULL;

CREATE TABLE business_hours (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL UNIQUE,
  time_zone   TEXT NOT NULL,
  is_booking  INTEGER NOT NULL DEFAULT 0 CHECK (is_booking IN (0, 1))
) STRICT;

CREATE TABLE business_hours_interval (
  business_hours_id  INTEGER NOT NULL REFERENCES business_hours(id) ON DELETE CASCADE,
  weekday            INTEGER NOT NULL CHECK (weekday BETWEEN 0 AND 6),
  from_minute        INTEGER NOT NULL CHECK (from_minute BETWEEN 0 AND 1439),
  to_minute          INTEGER NOT NULL CHECK (to_minute BETWEEN 1 AND 1440),
  PRIMARY KEY (business_hours_id, weekday, from_minute),
  CHECK (to_minute > from_minute)
) STRICT, WITHOUT ROWID;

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
CREATE INDEX holiday_hours_schedule ON holiday_hours (business_hours_id);

CREATE TABLE team_hours (
  team_id            INTEGER PRIMARY KEY REFERENCES _group(id),
  business_hours_id  INTEGER NOT NULL REFERENCES business_hours(id) ON DELETE CASCADE
) STRICT;
CREATE INDEX team_hours_schedule ON team_hours (business_hours_id);

CREATE TABLE integration (
  id          INTEGER PRIMARY KEY,
  kind        TEXT NOT NULL UNIQUE,
  client_id   TEXT NOT NULL DEFAULT '',
  tenant      TEXT NOT NULL DEFAULT '',
  secret      BLOB,
  public_key  TEXT,
  state       TEXT NOT NULL DEFAULT 'draft' CHECK (state IN ('draft', 'ready', 'failing')),
  tested_at   TEXT CHECK (tested_at IS strftime('%Y-%m-%dT%H:%M:%SZ', tested_at)),
  tested_as   TEXT,
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by  INTEGER REFERENCES _user(id),
  updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at))
) STRICT;

CREATE TABLE connection (
  id               INTEGER PRIMARY KEY,
  integration_id   INTEGER NOT NULL REFERENCES integration(id),
  user_id          INTEGER REFERENCES _user(id),
  account          TEXT NOT NULL,
  granted          TEXT NOT NULL DEFAULT '',
  token            BLOB,
  expires_at       TEXT CHECK (expires_at IS strftime('%Y-%m-%dT%H:%M:%SZ', expires_at)),
  state            TEXT NOT NULL DEFAULT 'connected' CHECK (state IN ('connected', 'failing', 'reconnect', 'disconnected')),
  error            TEXT NOT NULL DEFAULT '',
  sync_position    TEXT NOT NULL DEFAULT '',
  synced_at        TEXT CHECK (synced_at IS strftime('%Y-%m-%dT%H:%M:%SZ', synced_at)),
  connected_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (connected_at IS strftime('%Y-%m-%dT%H:%M:%SZ', connected_at)),
  disconnected_at  TEXT CHECK (disconnected_at IS strftime('%Y-%m-%dT%H:%M:%SZ', disconnected_at))
) STRICT;
CREATE UNIQUE INDEX connection_account ON connection (integration_id, account) WHERE state <> 'disconnected';

CREATE TABLE mailbox (
  id                 INTEGER PRIMARY KEY,
  connection_id      INTEGER NOT NULL REFERENCES connection(id),
  address            TEXT NOT NULL UNIQUE CHECK (address = lower(address)),
  kind               TEXT NOT NULL DEFAULT 'personal',
  user_id            INTEGER REFERENCES _user(id),
  team_id            INTEGER REFERENCES _group(id),
  mail_position      TEXT NOT NULL DEFAULT '',
  calendar_position  TEXT NOT NULL DEFAULT '',
  filled_back_to_at  TEXT CHECK (filled_back_to_at IS strftime('%Y-%m-%dT%H:%M:%SZ', filled_back_to_at)),
  fill_back_to_at    TEXT CHECK (fill_back_to_at IS strftime('%Y-%m-%dT%H:%M:%SZ', fill_back_to_at)),
  failures           INTEGER NOT NULL DEFAULT 0,
  error              TEXT NOT NULL DEFAULT '',
  synced_at          TEXT CHECK (synced_at IS strftime('%Y-%m-%dT%H:%M:%SZ', synced_at)),
  is_active          INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  CHECK (kind <> 'personal' OR team_id IS NULL)
) STRICT;
CREATE INDEX mailbox_connection ON mailbox (connection_id);

CREATE TABLE connect_state (
  id          INTEGER PRIMARY KEY,
  state_hash  TEXT NOT NULL UNIQUE,
  user_id     INTEGER NOT NULL REFERENCES _user(id),
  kind        TEXT NOT NULL,
  mailbox     TEXT NOT NULL,
  team_id     INTEGER REFERENCES _group(id),
  verifier    TEXT NOT NULL DEFAULT '',
  created_at  TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  used_at     TEXT CHECK (used_at IS strftime('%Y-%m-%dT%H:%M:%SZ', used_at))
) STRICT;
CREATE INDEX connect_state_team ON connect_state (team_id) WHERE team_id IS NOT NULL;
CREATE INDEX connect_state_user ON connect_state (user_id);

CREATE TABLE sync_failure (
  id             INTEGER PRIMARY KEY,
  connection_id  INTEGER NOT NULL REFERENCES connection(id),
  mailbox_id     INTEGER REFERENCES mailbox(id),
  stream         TEXT NOT NULL,
  slice_from     TEXT NOT NULL,
  slice_to       TEXT NOT NULL,
  error          TEXT NOT NULL,
  tries          INTEGER NOT NULL DEFAULT 1,
  failed_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (failed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', failed_at)),
  retry_at       TEXT CHECK (retry_at IS strftime('%Y-%m-%dT%H:%M:%SZ', retry_at))
) STRICT;
CREATE INDEX sync_failure_retry ON sync_failure (retry_at) WHERE retry_at IS NOT NULL;
CREATE UNIQUE INDEX sync_failure_slice ON sync_failure (connection_id, coalesce(mailbox_id, 0), stream, slice_from, slice_to);

CREATE TABLE outbox (
  id               INTEGER PRIMARY KEY,
  purpose          TEXT NOT NULL,
  mailbox_id       INTEGER REFERENCES mailbox(id),
  user_id          INTEGER REFERENCES _user(id),
  to_addresses     TEXT NOT NULL,
  cc_addresses     TEXT NOT NULL DEFAULT '[]',
  subject          TEXT NOT NULL,
  body             TEXT NOT NULL,
  body_html        TEXT NOT NULL DEFAULT '',
  file_ids         TEXT NOT NULL DEFAULT '[]',
  reply_to_ref     TEXT,
  item_id          INTEGER REFERENCES item(id) ON DELETE CASCADE,
  send_at          TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (send_at IS strftime('%Y-%m-%dT%H:%M:%SZ', send_at)),
  state            TEXT NOT NULL DEFAULT 'waiting' CHECK (state IN ('waiting', 'sent', 'failed')),
  tries            INTEGER NOT NULL DEFAULT 0,
  error            TEXT NOT NULL DEFAULT '',
  sent_at          TEXT CHECK (sent_at IS strftime('%Y-%m-%dT%H:%M:%SZ', sent_at)),
  created_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  notification_id  INTEGER REFERENCES notification(id) ON DELETE CASCADE,
  bcc_addresses    TEXT NOT NULL DEFAULT '[]',
  send_key         TEXT
) STRICT;
CREATE INDEX outbox_item ON outbox (item_id) WHERE item_id IS NOT NULL;
CREATE INDEX outbox_notification ON outbox (notification_id) WHERE notification_id IS NOT NULL;
CREATE UNIQUE INDEX outbox_send_key ON outbox (user_id, send_key) WHERE send_key IS NOT NULL;
CREATE INDEX outbox_waiting ON outbox (send_at) WHERE state = 'waiting';

CREATE TABLE folder (
  id    INTEGER PRIMARY KEY,
  kind  TEXT NOT NULL,
  name  TEXT NOT NULL,
  UNIQUE (kind, name)
) STRICT;

CREATE TABLE report (
  id                INTEGER PRIMARY KEY,
  name              TEXT NOT NULL,
  folder_id         INTEGER REFERENCES folder(id) ON DELETE SET NULL,
  user_id           INTEGER REFERENCES _user(id),
  object_id         INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,
  related_field_id  INTEGER REFERENCES _field(id) ON DELETE SET NULL,
  definition        TEXT NOT NULL DEFAULT '{}',
  template          TEXT UNIQUE,
  created_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  updated_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at))
) STRICT;

CREATE TABLE report_schedule (
  id          INTEGER PRIMARY KEY,
  report_id   INTEGER NOT NULL REFERENCES report(id) ON DELETE CASCADE,
  user_id     INTEGER NOT NULL REFERENCES _user(id),
  cron        TEXT NOT NULL,
  recipients  TEXT NOT NULL DEFAULT '[]',
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at))
) STRICT;
CREATE INDEX report_schedule_report ON report_schedule (report_id);

CREATE TABLE dashboard (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL,
  folder_id   INTEGER REFERENCES folder(id) ON DELETE SET NULL,
  user_id     INTEGER REFERENCES _user(id),
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at)),
  template    TEXT
) STRICT;
CREATE UNIQUE INDEX dashboard_template ON dashboard (template) WHERE template IS NOT NULL;

CREATE TABLE dashboard_tile (
  id            INTEGER PRIMARY KEY,
  dashboard_id  INTEGER NOT NULL REFERENCES dashboard(id) ON DELETE CASCADE,
  report_id     INTEGER NOT NULL REFERENCES report(id) ON DELETE CASCADE,
  title         TEXT NOT NULL DEFAULT '',
  chart         TEXT NOT NULL DEFAULT '{}',
  position      INTEGER NOT NULL DEFAULT 0,
  width         INTEGER NOT NULL DEFAULT 1 CHECK (width BETWEEN 1 AND 4),
  height        INTEGER NOT NULL DEFAULT 1 CHECK (height BETWEEN 1 AND 4)
) STRICT;
CREATE INDEX dashboard_tile_dashboard ON dashboard_tile (dashboard_id, position);
CREATE INDEX dashboard_tile_report ON dashboard_tile (report_id);

CREATE TABLE import_run (
  id              INTEGER PRIMARY KEY,
  kind            TEXT NOT NULL,
  source          TEXT NOT NULL,
  connection_id   INTEGER REFERENCES connection(id),
  state           TEXT NOT NULL DEFAULT 'receiving' CHECK (state IN ('receiving', 'mapping', 'ready', 'loading', 'checking', 'done', 'failed', 'undone')),
  is_dry_run      INTEGER NOT NULL DEFAULT 0 CHECK (is_dry_run IN (0, 1)),
  has_flows_on    INTEGER NOT NULL DEFAULT 0 CHECK (has_flows_on IN (0, 1)),
  manifest        TEXT NOT NULL DEFAULT '{}',
  received_bytes  INTEGER NOT NULL DEFAULT 0,
  summary         TEXT NOT NULL DEFAULT '{}',
  error           TEXT NOT NULL DEFAULT '',
  started_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (started_at IS strftime('%Y-%m-%dT%H:%M:%SZ', started_at)),
  started_by      INTEGER REFERENCES _user(id),
  finished_at     TEXT CHECK (finished_at IS strftime('%Y-%m-%dT%H:%M:%SZ', finished_at)),
  file_name       TEXT NOT NULL DEFAULT '',
  total_bytes     INTEGER NOT NULL DEFAULT 0,
  since_at        TEXT CHECK (since_at IS strftime('%Y-%m-%dT%H:%M:%SZ', since_at)),
  waiting         TEXT NOT NULL DEFAULT ''
) STRICT;

CREATE TABLE import_mapping (
  source      TEXT PRIMARY KEY,
  mapping     TEXT NOT NULL DEFAULT '{}',
  updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at)),
  updated_by  INTEGER REFERENCES _user(id)
) STRICT, WITHOUT ROWID;

CREATE TABLE source_owner (
  id          INTEGER PRIMARY KEY,
  source      TEXT NOT NULL,
  source_id   TEXT NOT NULL,
  kind        TEXT NOT NULL DEFAULT 'user' CHECK (kind IN ('user', 'team')),
  name        TEXT NOT NULL DEFAULT '',
  email       TEXT NOT NULL DEFAULT '',
  user_id     INTEGER REFERENCES _user(id),
  team_id     INTEGER REFERENCES _group(id),
  matched_at  TEXT CHECK (matched_at IS strftime('%Y-%m-%dT%H:%M:%SZ', matched_at)),
  UNIQUE (source, source_id)
) STRICT;

CREATE TABLE pending_user (
  record_id        INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  field_id         INTEGER NOT NULL REFERENCES _field(id) ON DELETE CASCADE,
  source_owner_id  INTEGER NOT NULL REFERENCES source_owner(id) ON DELETE CASCADE,
  PRIMARY KEY (record_id, field_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX pending_user_field ON pending_user (field_id);
CREATE INDEX pending_user_source ON pending_user (source_owner_id, field_id);

CREATE TABLE import_made (
  id             INTEGER PRIMARY KEY,
  import_run_id  INTEGER NOT NULL REFERENCES import_run(id) ON DELETE CASCADE,
  item_id        INTEGER REFERENCES item(id) ON DELETE CASCADE,
  file_id        INTEGER REFERENCES file(id) ON DELETE CASCADE,
  CHECK ((item_id IS NULL) <> (file_id IS NULL))
) STRICT;
CREATE INDEX import_made_file ON import_made (file_id) WHERE file_id IS NOT NULL;
CREATE INDEX import_made_item ON import_made (item_id) WHERE item_id IS NOT NULL;
CREATE INDEX import_made_run ON import_made (import_run_id);

CREATE TABLE import_pull (
  import_run_id  INTEGER NOT NULL REFERENCES import_run(id) ON DELETE CASCADE,
  step           INTEGER NOT NULL,
  object         TEXT NOT NULL,
  position       TEXT NOT NULL DEFAULT '',
  fetched        INTEGER NOT NULL DEFAULT 0,
  total          INTEGER,
  is_done        INTEGER NOT NULL DEFAULT 0 CHECK (is_done IN (0, 1)),
  PRIMARY KEY (import_run_id, step)
) STRICT, WITHOUT ROWID;

CREATE TABLE import_changed (
  id             INTEGER PRIMARY KEY,
  import_run_id  INTEGER NOT NULL REFERENCES import_run(id) ON DELETE CASCADE,
  record_id      INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  ref            TEXT NOT NULL,
  had_ref        INTEGER NOT NULL DEFAULT 0 CHECK (had_ref IN (0, 1)),
  ref_hash       TEXT,
  was            TEXT NOT NULL,
  now            TEXT NOT NULL,
  UNIQUE (import_run_id, ref)
) STRICT;
CREATE INDEX import_changed_record ON import_changed (record_id);

CREATE TABLE _same_rule (
  id           INTEGER PRIMARY KEY,
  object_id    INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,
  name         TEXT NOT NULL,
  parts        TEXT NOT NULL,
  does         TEXT NOT NULL CHECK (does IN ('merge', 'ask', 'warn', 'block')),
  sureness     INTEGER NOT NULL CHECK (sureness BETWEEN 1 AND 100),
  survivor     TEXT NOT NULL DEFAULT 'older' CHECK (survivor IN ('older', 'newer')),
  source       TEXT,
  is_active    INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  is_standard  INTEGER NOT NULL DEFAULT 0 CHECK (is_standard IN (0, 1)),
  swept_at     TEXT CHECK (swept_at IS strftime('%Y-%m-%dT%H:%M:%SZ', swept_at)),
  removed_at   TEXT CHECK (removed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', removed_at)),
  created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  updated_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at)),
  updated_by   INTEGER REFERENCES _user(id)
) STRICT;
CREATE UNIQUE INDEX _same_rule_named ON _same_rule (object_id, name) WHERE removed_at IS NULL;
CREATE INDEX _same_rule_object ON _same_rule (object_id);

CREATE TABLE same_key (
  rule_id    INTEGER NOT NULL REFERENCES _same_rule(id) ON DELETE CASCADE,
  hash       INTEGER NOT NULL,
  record_id  INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  PRIMARY KEY (rule_id, hash, record_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX same_key_record ON same_key (record_id, rule_id);

CREATE TABLE same_pair (
  id         INTEGER PRIMARY KEY,
  rule_id    INTEGER NOT NULL REFERENCES _same_rule(id) ON DELETE CASCADE,
  record_id  INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  other_id   INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  sureness   INTEGER NOT NULL,
  is_sure    INTEGER NOT NULL DEFAULT 0 CHECK (is_sure IN (0, 1)),
  found_at   TEXT NOT NULL CHECK (found_at IS strftime('%Y-%m-%dT%H:%M:%SZ', found_at)),
  CHECK (record_id < other_id),
  UNIQUE (record_id, other_id)
) STRICT;
CREATE INDEX same_pair_other ON same_pair (other_id);
CREATE INDEX same_pair_rule ON same_pair (rule_id);
CREATE INDEX same_pair_sure ON same_pair (id) WHERE is_sure = 1;

CREATE TABLE same_apart (
  record_id   INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  other_id    INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  decided_by  INTEGER REFERENCES _user(id),
  decided_at  TEXT NOT NULL CHECK (decided_at IS strftime('%Y-%m-%dT%H:%M:%SZ', decided_at)),
  PRIMARY KEY (record_id, other_id),
  CHECK (record_id < other_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX same_apart_other ON same_apart (other_id);

CREATE TABLE same_merge (
  id            INTEGER PRIMARY KEY,
  object_id     INTEGER NOT NULL REFERENCES _object(id),
  keep_id       INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  lose_id       INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  rule_id       INTEGER REFERENCES _same_rule(id) ON DELETE SET NULL,
  merged_by     INTEGER REFERENCES _user(id),
  through       TEXT,
  merged_at     TEXT NOT NULL CHECK (merged_at IS strftime('%Y-%m-%dT%H:%M:%SZ', merged_at)),
  keep_before   TEXT NOT NULL,
  keep_after    TEXT NOT NULL,
  lose_before   TEXT NOT NULL,
  history_from  INTEGER,
  history_to    INTEGER,
  undone_at     TEXT CHECK (undone_at IS strftime('%Y-%m-%dT%H:%M:%SZ', undone_at)),
  undone_by     INTEGER REFERENCES _user(id)
) STRICT;
CREATE INDEX same_merge_at ON same_merge (merged_at);
CREATE INDEX same_merge_keep ON same_merge (keep_id);
CREATE INDEX same_merge_lose ON same_merge (lose_id);
CREATE INDEX same_merge_object ON same_merge (object_id);
CREATE INDEX same_merge_rule ON same_merge (rule_id) WHERE rule_id IS NOT NULL;

CREATE TABLE same_moved (
  merge_id     INTEGER NOT NULL REFERENCES same_merge(id) ON DELETE CASCADE,
  table_name   TEXT NOT NULL,
  column_name  TEXT NOT NULL,
  row_key      TEXT NOT NULL,
  PRIMARY KEY (merge_id, table_name, column_name, row_key)
) STRICT, WITHOUT ROWID;

CREATE VIRTUAL TABLE search USING fts5 (
  name, body,
  content = '', contentless_delete = 1,
  tokenize = 'unicode61 remove_diacritics 2'
);

CREATE VIRTUAL TABLE item_search USING fts5 (
  body,
  content = '', contentless_delete = 1, detail = none,
  tokenize = 'unicode61 remove_diacritics 2'
);

INSERT INTO company (id) VALUES (1);

INSERT INTO _object (id, name, table_name, kind, label, plural_label) VALUES
  (1, 'record', 'record', 'base', 'Record', 'Records'),
  (2, 'user', '_user', 'kit', 'User', 'Users'),
  (3, 'team', '_group', 'kit', 'Team', 'Teams'),
  (4, 'activity', 'item', 'talk', 'Activity', 'Activities');

INSERT INTO _field (id, object_id, name, column_name, label, type, lookup_object_id, is_tracked, is_name, is_read_only) VALUES
  (101, 1, 'owner_id', 'owner_id', 'Owner', 'lookup', 2, 1, 0, 0),
  (102, 1, 'owner_team_id', 'owner_team_id', 'Team', 'lookup', 3, 1, 0, 0),
  (103, 1, 'created_at', 'created_at', 'Created', 'datetime', NULL, 0, 0, 1),
  (104, 1, 'created_by', 'created_by', 'Created By', 'lookup', 2, 0, 0, 1),
  (105, 1, 'updated_at', 'updated_at', 'Last Modified', 'datetime', NULL, 0, 0, 1),
  (106, 1, 'updated_by', 'updated_by', 'Last Modified By', 'lookup', 2, 0, 0, 1),
  (107, 1, 'last_activity_at', 'last_activity_at', 'Last Activity', 'datetime', NULL, 0, 0, 1),
  (201, 2, 'name', 'name', 'Name', 'text', NULL, 0, 1, 1),
  (202, 2, 'email', 'email', 'Email', 'email', NULL, 0, 0, 1),
  (301, 3, 'name', 'name', 'Name', 'text', NULL, 0, 1, 1),
  (401, 4, 'kind', 'kind', 'Type', 'picklist', NULL, 0, 0, 1),
  (402, 4, 'direction', 'direction', 'Direction', 'picklist', NULL, 0, 0, 1),
  (403, 4, 'occurred_at', 'occurred_at', 'Date', 'datetime', NULL, 0, 0, 1),
  (404, 4, 'subject', 'subject', 'Subject', 'text', NULL, 0, 1, 1),
  (405, 4, 'duration_seconds', 'duration_seconds', 'Duration', 'number', NULL, 0, 0, 1),
  (406, 4, 'outcome', 'outcome', 'Outcome', 'text', NULL, 0, 0, 1),
  (407, 4, 'created_by', 'created_by', 'Created By', 'lookup', 2, 0, 0, 1);

INSERT INTO _field (id, object_id, name, label, type, formula, formula_type, is_read_only) VALUES
  (108, 1, 'last_activity_date', 'Last Activity Date', 'formula', 'DATEVALUE(last_activity_at)', 'date', 1);

INSERT INTO _picklist_value (field_id, value, label, position) VALUES
  (401, 'note', 'Note', 1), (402, 'in', 'Inbound', 1), (402, 'out', 'Outbound', 2);
