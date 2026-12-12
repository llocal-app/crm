-- The first migration: every statement of docs/SCHEMA.md, then the standard catalog. A test holds
-- this file's tables to that document's.

CREATE TABLE _object (
  id               INTEGER PRIMARY KEY,
  name             TEXT NOT NULL UNIQUE,          -- 'account', 'lead', 'case', 'project__c'
  table_name       TEXT NOT NULL,                 -- 'account', 'person', 'support_case', 'project__c'
  kind             TEXT NOT NULL DEFAULT 'record' CHECK (kind IN ('record', 'detail', 'base', 'kit', 'talk')),
  base_id          INTEGER REFERENCES _object(id),   -- the object whose table and fields this one shares
  parent_field_id  INTEGER REFERENCES _field(id),    -- the lookup to the record it belongs to, or takes its access from
  default_access   TEXT CHECK (default_access IN ('edit', 'read', 'private', 'parent')),
  label            TEXT NOT NULL,                 -- 'Account'
  plural_label     TEXT NOT NULL,                 -- 'Accounts'
  icon             TEXT NOT NULL DEFAULT '',
  is_custom        INTEGER NOT NULL DEFAULT 0 CHECK (is_custom IN (0, 1)),
  removed_at       TEXT CHECK (removed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', removed_at)),   -- in Setup's bin; its table is dropped 30 days later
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
  name                  TEXT NOT NULL,              -- the field's name everywhere: 'close_date', 'renewal_date__c'
  column_name           TEXT,                       -- its column: given once, never renamed. NULL: a formula has none
  alias                 TEXT,                       -- Salesforce's name for it where no rule gives it: 'StageName' for stage_id
  only_for_id           INTEGER REFERENCES _object(id),   -- on a shared table: the one object that has this field
  label                 TEXT NOT NULL,
  help                  TEXT NOT NULL DEFAULT '',
  type                  TEXT NOT NULL CHECK (type IN ('text', 'long_text', 'rich_text', 'number', 'currency', 'percent', 'date', 'datetime',
                          'checkbox', 'picklist', 'multi_picklist', 'email', 'phone', 'url', 'lookup', 'stage', 'auto_number', 'formula', 'rollup')),
  length                INTEGER,
  scale                 INTEGER,
  lookup_object_id      INTEGER REFERENCES _object(id),
  on_delete             TEXT CHECK (on_delete IN ('clear', 'cascade', 'restrict')),
  values_field_id       INTEGER REFERENCES _field(id),    -- a picklist that uses another field's list of values
  controlling_field_id  INTEGER REFERENCES _field(id),    -- a picklist whose choices depend on this field's value
  converts_to_id        INTEGER REFERENCES _field(id),    -- a lead's field: the account's, contact's or opportunity's field Convert fills from it
  format                TEXT,
  next_number           INTEGER,
  formula               TEXT,
  formula_type          TEXT CHECK (formula_type IN ('text', 'number', 'currency', 'percent', 'date', 'datetime', 'checkbox')),
  rollup_fn             TEXT CHECK (rollup_fn IN ('count', 'sum', 'min', 'max')),
  rollup_object_id      INTEGER REFERENCES _object(id),
  rollup_lookup_id      INTEGER REFERENCES _field(id),
  rollup_field_id       INTEGER REFERENCES _field(id),
  rollup_filter         TEXT,
  default_value         TEXT,                       -- a value, or a formula when it starts with '='
  is_required           INTEGER NOT NULL DEFAULT 0 CHECK (is_required IN (0, 1)),
  is_unique             INTEGER NOT NULL DEFAULT 0 CHECK (is_unique IN (0, 1)),
  is_indexed            INTEGER NOT NULL DEFAULT 0 CHECK (is_indexed IN (0, 1)),   -- "filtered often"
  is_tracked            INTEGER NOT NULL DEFAULT 0 CHECK (is_tracked IN (0, 1)),   -- its changes go to field_history
  is_searchable         INTEGER NOT NULL DEFAULT 0 CHECK (is_searchable IN (0, 1)), -- its text goes into search
  is_name               INTEGER NOT NULL DEFAULT 0 CHECK (is_name IN (0, 1)),      -- the record's name, copied to record.name
  is_read_only          INTEGER NOT NULL DEFAULT 0 CHECK (is_read_only IN (0, 1)), -- only the engine writes it
  is_custom             INTEGER NOT NULL DEFAULT 0 CHECK (is_custom IN (0, 1)),
  removed_at            TEXT CHECK (removed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', removed_at)),   -- in Setup's bin for 30 days
  created_at            TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by            INTEGER REFERENCES _user(id),
  UNIQUE (object_id, column_name),
  CHECK (is_custom = (name GLOB '*__c')),
  CHECK ((type = 'formula') = (column_name IS NULL)),
  CHECK (column_name IS NULL OR is_custom = (column_name GLOB '*__c')),
  CHECK (is_custom = 1 OR column_name IS NULL OR column_name = name),
  CHECK ((type = 'lookup') = (lookup_object_id IS NOT NULL)),
  CHECK ((type = 'formula') = (formula IS NOT NULL)),
  CHECK ((type = 'formula') = (formula_type IS NOT NULL)),
  CHECK ((type = 'rollup') = (rollup_fn IS NOT NULL)),
  CHECK ((type = 'auto_number') = (format IS NOT NULL))
) STRICT;
CREATE UNIQUE INDEX _field_named   ON _field (object_id, coalesce(only_for_id, 0), name) WHERE removed_at IS NULL;
CREATE UNIQUE INDEX _field_is_name ON _field (object_id) WHERE is_name = 1;

CREATE TABLE _picklist_value (
  id          INTEGER PRIMARY KEY,
  field_id    INTEGER NOT NULL REFERENCES _field(id) ON DELETE CASCADE,
  value       TEXT NOT NULL CHECK (value NOT LIKE '%;%'),
  label       TEXT NOT NULL,
  position    INTEGER NOT NULL DEFAULT 0,
  color       TEXT NOT NULL DEFAULT '',
  meaning     TEXT CHECK (meaning IN ('closed', 'converted')),
  is_default  INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0, 1)),
  is_active   INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  UNIQUE (field_id, value)
) STRICT;
CREATE UNIQUE INDEX _picklist_value_default ON _picklist_value (field_id) WHERE is_default = 1;

CREATE TABLE _picklist_dependency (
  value_id              INTEGER NOT NULL REFERENCES _picklist_value(id) ON DELETE CASCADE,   -- this choice is offered
  controlling_value_id  INTEGER NOT NULL REFERENCES _picklist_value(id) ON DELETE CASCADE,   -- when the controlling field has this value
  PRIMARY KEY (value_id, controlling_value_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE _section (                -- a block of fields on a record's page and its form
  id          INTEGER PRIMARY KEY,
  object_id   INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,
  label       TEXT NOT NULL,
  position    INTEGER NOT NULL DEFAULT 0,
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
  user_id         INTEGER REFERENCES _user(id),   -- whose it is; NULL: everyone's
  scope           TEXT NOT NULL DEFAULT 'all' CHECK (scope IN ('all', 'mine', 'my_teams', 'recent')),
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

CREATE TABLE _tab (                    -- which objects are tabs, in which app, in what order
  app         TEXT NOT NULL CHECK (app IN ('sales', 'service')),
  object_id   INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,
  position    INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (app, object_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE _validation_rule (
  id          INTEGER PRIMARY KEY,
  object_id   INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,
  name        TEXT NOT NULL,
  criteria    TEXT NOT NULL,           -- a formula: when it is true the save is refused
  message     TEXT NOT NULL,           -- the sentence shown
  field_id    INTEGER REFERENCES _field(id) ON DELETE SET NULL,   -- shown beside this field; NULL: at the top
  is_active   INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  UNIQUE (object_id, name)
) STRICT;

CREATE TABLE record (
  id                INTEGER PRIMARY KEY AUTOINCREMENT,
  object_id         INTEGER NOT NULL REFERENCES _object(id),
  name              TEXT NOT NULL DEFAULT '' COLLATE NOCASE,   -- the record's name field, copied here by the engine on every write of it
  owner_id          INTEGER REFERENCES _user(id),    -- the person who has it
  owner_team_id     INTEGER REFERENCES _group(id),   -- the team it is with
  created_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by        INTEGER REFERENCES _user(id),    -- NULL: nobody here (a form, mail, an import, a flow)
  created_through   TEXT,                            -- what it came through when not a person at a screen: 'Claude', 'import', 'form', 'flow'
  updated_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at)),
  updated_by        INTEGER REFERENCES _user(id),
  last_activity_at  TEXT CHECK (last_activity_at IS strftime('%Y-%m-%dT%H:%M:%SZ', last_activity_at)),   -- the latest thing said or done about it
  deleted_at        TEXT CHECK (deleted_at IS strftime('%Y-%m-%dT%H:%M:%SZ', deleted_at)),   -- in the Recycle Bin since then
  deleted_by        INTEGER REFERENCES _user(id),
  deleted_with_id   INTEGER REFERENCES record(id) ON DELETE CASCADE   -- deleted because that record was: restored and purged with it
) STRICT;
CREATE INDEX record_owner        ON record (object_id, owner_id, updated_at) WHERE deleted_at IS NULL AND owner_id IS NOT NULL;
CREATE INDEX record_team         ON record (object_id, owner_team_id) WHERE deleted_at IS NULL AND owner_team_id IS NOT NULL;
CREATE INDEX record_name         ON record (object_id, name) WHERE deleted_at IS NULL;
CREATE INDEX record_updated      ON record (object_id, updated_at) WHERE deleted_at IS NULL;
CREATE INDEX record_created      ON record (object_id, created_at) WHERE deleted_at IS NULL;
CREATE INDEX record_deleted      ON record (deleted_at) WHERE deleted_at IS NOT NULL;
CREATE INDEX record_deleted_with ON record (deleted_with_id) WHERE deleted_with_id IS NOT NULL;

CREATE TABLE record_link (
  record_id   INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  related_id  INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  label       TEXT,                    -- what the tie is, where the source said: 'Billing contact'
  PRIMARY KEY (record_id, related_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX record_link_related ON record_link (related_id, record_id);

CREATE TABLE company (
  id                    INTEGER PRIMARY KEY CHECK (id = 1),
  name                  TEXT NOT NULL DEFAULT '',
  currency              TEXT NOT NULL DEFAULT 'USD',       -- ISO 4217; every amount in the file is in it
  currency_digits       INTEGER NOT NULL DEFAULT 2 CHECK (currency_digits BETWEEN 0 AND 4),
  time_zone             TEXT NOT NULL DEFAULT 'UTC',       -- IANA, for people who set none and for days in reports
  fiscal_year_month     INTEGER NOT NULL DEFAULT 1 CHECK (fiscal_year_month BETWEEN 1 AND 12),   -- the forecast's quarters start here
  business_hours_id     INTEGER REFERENCES business_hours(id) ON DELETE SET NULL,
  notice_mailbox_id     INTEGER REFERENCES mailbox(id),    -- sends notices and scheduled reports
  mail_days             INTEGER NOT NULL DEFAULT 90 CHECK (mail_days IN (30, 90, 365)),   -- how far back a mailbox's first sync goes
  personal_mail         TEXT CHECK (personal_mail IN ('shared', 'owner')),   -- mail synced from a person's own mailbox: read as any mail is, or only by them. NULL: not chosen yet
  sequence_daily_limit  INTEGER NOT NULL DEFAULT 100,      -- sequence mail a mailbox may send in a day
  case_close_days       INTEGER NOT NULL DEFAULT 4,        -- a solved case closes after this many days
  ticked_at             TEXT CHECK (ticked_at IS strftime('%Y-%m-%dT%H:%M:%SZ', ticked_at)),   -- llocal's schedule last called /_tick: whether due work runs by itself yet
  updated_at            TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at)),
  updated_by            INTEGER REFERENCES _user(id)
) STRICT;
INSERT INTO company (id) VALUES (1);

CREATE TABLE company_domain (
  domain  TEXT PRIMARY KEY CHECK (domain = lower(domain))
) STRICT, WITHOUT ROWID;

CREATE TABLE user_setting (
  user_id            INTEGER PRIMARY KEY REFERENCES _user(id),
  is_away            INTEGER NOT NULL DEFAULT 0 CHECK (is_away IN (0, 1)),   -- skipped when work is handed round a team
  time_zone          TEXT,                            -- NULL: the company's
  signature          TEXT NOT NULL DEFAULT '',
  notify             TEXT NOT NULL DEFAULT '{}',      -- JSON: for each kind of notice, 'bell', 'mail', 'both' or 'off'
  home_app           TEXT NOT NULL DEFAULT 'sales' CHECK (home_app IN ('sales', 'service')),
  home_dashboard_id  INTEGER REFERENCES dashboard(id) ON DELETE SET NULL,   -- the dashboard on Home; NULL: the app's ready-made one
  updated_at         TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at))
) STRICT;

CREATE TABLE object_access (
  role            TEXT NOT NULL,           -- 'manager', 'sales', 'support', 'viewer'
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

CREATE TABLE team_object (               -- records of this object may be with this team: it is a queue for them
  team_id    INTEGER NOT NULL REFERENCES _group(id),
  object_id  INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,
  PRIMARY KEY (team_id, object_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE setup_audit (
  id          INTEGER PRIMARY KEY,
  changed_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (changed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', changed_at)),
  user_id     INTEGER REFERENCES _user(id),
  through     TEXT,                        -- the AI connection it came through, if one
  area        TEXT NOT NULL,               -- 'object', 'field', 'picklist', 'access', 'pipeline', 'flow', 'connection', 'company', ..
  operation   TEXT NOT NULL CHECK (operation IN ('made', 'changed', 'removed', 'restored', 'erased')),
  target      TEXT NOT NULL,               -- what, by name: 'account.renewal_date__c'
  detail      TEXT NOT NULL DEFAULT '{}'   -- JSON: what it was and what it is now
) STRICT;

CREATE TABLE account (
  id                    INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  name                  TEXT NOT NULL,        -- text; the name field
  parent_id             INTEGER REFERENCES account(id) ON DELETE SET NULL,   -- lookup: account
  type                  TEXT,                 -- picklist: Prospect, Customer, Partner, Reseller, Other
  industry              TEXT,                 -- picklist
  rating                TEXT,                 -- picklist: Hot, Warm, Cold
  source                TEXT,                 -- picklist; shares the lead source list ('AccountSource')
  phone                 TEXT,                 -- phone
  website               TEXT,                 -- url
  employees             INTEGER,              -- number ('NumberOfEmployees')
  annual_revenue        INTEGER,              -- currency
  billing_street        TEXT,                 -- text
  billing_city          TEXT,                 -- text
  billing_state         TEXT,                 -- text
  billing_postal_code   TEXT,                 -- text
  billing_country       TEXT,                 -- text
  shipping_street       TEXT,                 -- text
  shipping_city         TEXT,                 -- text
  shipping_state        TEXT,                 -- text
  shipping_postal_code  TEXT,                 -- text
  shipping_country      TEXT,                 -- text
  description           TEXT                  -- long_text
) STRICT;
CREATE INDEX account_parent ON account (parent_id) WHERE parent_id IS NOT NULL;
CREATE TRIGGER account_gone AFTER DELETE ON account BEGIN DELETE FROM record WHERE id = OLD.id; END;

CREATE TABLE account_domain (
  domain      TEXT PRIMARY KEY CHECK (domain = lower(domain)),   -- 'acme.com'
  account_id  INTEGER NOT NULL REFERENCES account(id) ON DELETE CASCADE
) STRICT, WITHOUT ROWID;
CREATE INDEX account_domain_account ON account_domain (account_id);

CREATE TABLE person (
  id                        INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  first_name                TEXT,             -- text
  last_name                 TEXT,             -- text
  title                     TEXT,             -- text
  email                     TEXT CHECK (email = lower(email)),   -- email
  phone                     TEXT,             -- phone
  mobile                    TEXT,             -- phone ('MobilePhone')
  street                    TEXT,             -- text (a contact's: 'MailingStreet', and so on down to the country)
  city                      TEXT,             -- text
  state                     TEXT,             -- text
  postal_code               TEXT,             -- text
  country                   TEXT,             -- text
  source                    TEXT,             -- picklist: Web, Phone Inquiry, Partner Referral, Purchased List, Other ('LeadSource')
  description               TEXT,             -- long_text
  has_opted_out_of_email    INTEGER NOT NULL DEFAULT 0 CHECK (has_opted_out_of_email IN (0, 1)),   -- checkbox; set by an unsubscribe link
  is_do_not_call            INTEGER NOT NULL DEFAULT 0 CHECK (is_do_not_call IN (0, 1)),           -- checkbox ('DoNotCall')
  email_bounced_at          TEXT CHECK (email_bounced_at IS strftime('%Y-%m-%dT%H:%M:%SZ', email_bounced_at)),   -- datetime; read only ('EmailBouncedDate')
  score                     INTEGER NOT NULL DEFAULT 0,   -- number; read only, kept by the scoring job
  converted_at              TEXT CHECK (converted_at IS strftime('%Y-%m-%dT%H:%M:%SZ', converted_at)),   -- datetime; read only. Set once, by Convert
  converted_opportunity_id  INTEGER REFERENCES opportunity(id) ON DELETE SET NULL,   -- lookup: opportunity; read only
  -- for leads
  company                   TEXT,             -- text: where they work, before there is an account
  status                    TEXT,             -- picklist: New, Working, Nurturing, Unqualified, Qualified (meaning: converted)
  rating                    TEXT,             -- picklist: Hot, Warm, Cold
  industry                  TEXT,             -- picklist; shares the account's list
  website                   TEXT,             -- url
  employees                 INTEGER,          -- number ('NumberOfEmployees')
  annual_revenue            INTEGER,          -- currency
  contact_id                INTEGER REFERENCES person(id) ON DELETE SET NULL,        -- lookup: contact; read only. The contact this lead became, or is
  -- for contacts
  account_id                INTEGER REFERENCES account(id) ON DELETE SET NULL,       -- lookup: account
  reports_to_id             INTEGER REFERENCES person(id) ON DELETE SET NULL,        -- lookup: contact
  department                TEXT,             -- text
  birth_date                TEXT CHECK (birth_date IS date(birth_date))              -- date ('Birthdate')
) STRICT;
CREATE INDEX person_account    ON person (account_id) WHERE account_id IS NOT NULL;
CREATE INDEX person_email      ON person (email) WHERE email IS NOT NULL;
CREATE INDEX person_contact    ON person (contact_id) WHERE contact_id IS NOT NULL;
CREATE INDEX person_reports_to ON person (reports_to_id) WHERE reports_to_id IS NOT NULL;
CREATE INDEX person_converted  ON person (converted_opportunity_id) WHERE converted_opportunity_id IS NOT NULL;
CREATE TRIGGER person_gone AFTER DELETE ON person BEGIN DELETE FROM record WHERE id = OLD.id; END;

CREATE TABLE account_person (            -- a person's tie to a second account, in a role (Salesforce's AccountContactRelation)
  id          INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  account_id  INTEGER NOT NULL REFERENCES account(id) ON DELETE CASCADE,   -- lookup: account; the parent
  person_id   INTEGER NOT NULL REFERENCES person(id) ON DELETE CASCADE,    -- lookup: contact
  roles       TEXT,                      -- multi_picklist: Decision Maker, Influencer, Economic Buyer, ..
  is_active   INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),      -- checkbox
  start_date  TEXT CHECK (start_date IS date(start_date)),                 -- date
  end_date    TEXT CHECK (end_date IS date(end_date)),                     -- date
  UNIQUE (account_id, person_id)
) STRICT;
CREATE INDEX account_person_person ON account_person (person_id);
CREATE TRIGGER account_person_gone AFTER DELETE ON account_person BEGIN DELETE FROM record WHERE id = OLD.id; END;

CREATE TABLE pipeline (
  id          INTEGER PRIMARY KEY,
  object_id   INTEGER NOT NULL REFERENCES _object(id),    -- opportunity or case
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
  name               TEXT NOT NULL,                -- 'Negotiation', 'Pending'
  position           INTEGER NOT NULL DEFAULT 0,
  category           TEXT NOT NULL CHECK (category IN ('open', 'won', 'lost', 'new', 'pending', 'on_hold', 'solved', 'closed')),
  probability        INTEGER CHECK (probability BETWEEN 0 AND 100),
  forecast_category  TEXT CHECK (forecast_category IN ('omitted', 'pipeline', 'best_case', 'commit', 'closed')),
  guidance           TEXT NOT NULL DEFAULT '',     -- the line Path shows
  color              TEXT NOT NULL DEFAULT '',
  is_active          INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  UNIQUE (pipeline_id, name)
) STRICT;

CREATE TABLE stage_field (               -- what a record must have filled in to be moved to this stage
  stage_id  INTEGER NOT NULL REFERENCES stage(id) ON DELETE CASCADE,
  field_id  INTEGER NOT NULL REFERENCES _field(id) ON DELETE CASCADE,
  PRIMARY KEY (stage_id, field_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE opportunity (
  id                 INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  name               TEXT NOT NULL,           -- text; the name field
  account_id         INTEGER REFERENCES account(id) ON DELETE SET NULL,      -- lookup: account
  stage_id           INTEGER NOT NULL REFERENCES stage(id),                  -- stage ('StageName'); tracked always
  amount             INTEGER,                 -- rollup: the sum of its line items' totals, unless set by hand
  has_manual_amount  INTEGER NOT NULL DEFAULT 0 CHECK (has_manual_amount IN (0, 1)),   -- checkbox: the amount was typed, and no longer follows the products
  close_date         TEXT CHECK (close_date IS date(close_date)),            -- date; required
  probability        INTEGER CHECK (probability BETWEEN 0 AND 100),          -- percent; from the stage when it changes, then editable
  forecast_category  TEXT CHECK (forecast_category IN ('omitted', 'pipeline', 'best_case', 'commit', 'closed')),   -- picklist; from the stage likewise ('ForecastCategoryName')
  next_step          TEXT,                    -- text
  type               TEXT,                    -- picklist: New Business, Existing Business
  source             TEXT,                    -- picklist; shares the lead source list ('LeadSource')
  campaign_id        INTEGER REFERENCES campaign(id) ON DELETE SET NULL,     -- lookup: campaign; its primary campaign
  price_book_id      INTEGER REFERENCES price_book(id) ON DELETE SET NULL,   -- lookup: price_book ('Pricebook2Id')
  closed_reason      TEXT,                    -- picklist: why it was won or lost
  closed_at          TEXT CHECK (closed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', closed_at)),   -- datetime; read only. Set when it enters a won or lost stage
  description        TEXT                     -- long_text
) STRICT;
CREATE INDEX opportunity_account    ON opportunity (account_id) WHERE account_id IS NOT NULL;
CREATE INDEX opportunity_stage      ON opportunity (stage_id);
CREATE INDEX opportunity_close_date ON opportunity (close_date);
CREATE INDEX opportunity_campaign   ON opportunity (campaign_id) WHERE campaign_id IS NOT NULL;
CREATE INDEX opportunity_price_book ON opportunity (price_book_id) WHERE price_book_id IS NOT NULL;
CREATE TRIGGER opportunity_gone AFTER DELETE ON opportunity BEGIN DELETE FROM record WHERE id = OLD.id; END;

CREATE TABLE opportunity_contact_role (
  id              INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  opportunity_id  INTEGER NOT NULL REFERENCES opportunity(id) ON DELETE CASCADE,   -- lookup: opportunity; the parent
  contact_id      INTEGER NOT NULL REFERENCES person(id) ON DELETE CASCADE,        -- lookup: contact
  role            TEXT,                       -- picklist: Decision Maker, Economic Buyer, Evaluator, Influencer, Executive Sponsor, ..
  is_primary      INTEGER NOT NULL DEFAULT 0 CHECK (is_primary IN (0, 1))          -- checkbox
) STRICT;
CREATE UNIQUE INDEX opportunity_contact_role_once    ON opportunity_contact_role (opportunity_id, contact_id, coalesce(role, ''));
CREATE UNIQUE INDEX opportunity_contact_role_primary ON opportunity_contact_role (opportunity_id) WHERE is_primary = 1;
CREATE INDEX opportunity_contact_role_contact ON opportunity_contact_role (contact_id);
CREATE TRIGGER opportunity_contact_role_gone AFTER DELETE ON opportunity_contact_role BEGIN DELETE FROM record WHERE id = OLD.id; END;

CREATE TABLE product (
  id           INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  name         TEXT NOT NULL,              -- text; the name field
  code         TEXT,                       -- text ('ProductCode')
  family       TEXT,                       -- picklist
  unit         TEXT,                       -- picklist: Each, Hour, Month, .. ('QuantityUnitOfMeasure')
  description  TEXT,                       -- long_text
  is_active    INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1))   -- checkbox
) STRICT;
CREATE TRIGGER product_gone AFTER DELETE ON product BEGIN DELETE FROM record WHERE id = OLD.id; END;

CREATE TABLE price_book (
  id           INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  name         TEXT NOT NULL,              -- text; the name field
  description  TEXT,                       -- long_text
  is_active    INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),     -- checkbox
  is_standard  INTEGER NOT NULL DEFAULT 0 CHECK (is_standard IN (0, 1))    -- checkbox; read only. The one every product's list price is in
) STRICT;
CREATE UNIQUE INDEX price_book_standard ON price_book (is_standard) WHERE is_standard = 1;
CREATE TRIGGER price_book_gone AFTER DELETE ON price_book BEGIN DELETE FROM record WHERE id = OLD.id; END;

CREATE TABLE price_book_entry (
  id             INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  price_book_id  INTEGER NOT NULL REFERENCES price_book(id) ON DELETE CASCADE,   -- lookup: price_book; the parent
  product_id     INTEGER NOT NULL REFERENCES product(id) ON DELETE CASCADE,      -- lookup: product
  unit_price     INTEGER NOT NULL,         -- currency: the list price in this book
  is_active      INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),         -- checkbox
  UNIQUE (price_book_id, product_id)
) STRICT;
CREATE INDEX price_book_entry_product ON price_book_entry (product_id);
CREATE TRIGGER price_book_entry_gone AFTER DELETE ON price_book_entry BEGIN DELETE FROM record WHERE id = OLD.id; END;

CREATE TABLE line_item (
  id                INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  opportunity_id    INTEGER NOT NULL REFERENCES opportunity(id) ON DELETE CASCADE,   -- lookup: opportunity; an opportunity line's parent
  quote_id          INTEGER REFERENCES quote(id) ON DELETE CASCADE,                  -- lookup: quote; a quote line's parent
  product_id        INTEGER REFERENCES product(id) ON DELETE SET NULL,               -- lookup: product
  name              TEXT NOT NULL,          -- text; the name field. The product's name when it was added
  description       TEXT,                   -- text
  quantity          REAL NOT NULL DEFAULT 1 CHECK (quantity > 0),                    -- number
  list_price        INTEGER,                -- currency; read only: the book's price when it was added
  unit_price        INTEGER NOT NULL DEFAULT 0,                                      -- currency: the sales price
  discount_percent  REAL NOT NULL DEFAULT 0 CHECK (discount_percent BETWEEN 0 AND 100),   -- percent ('Discount')
  subtotal          INTEGER NOT NULL DEFAULT 0,   -- currency; read only: quantity x unit_price, rounded
  total             INTEGER NOT NULL DEFAULT 0,   -- currency; read only: subtotal less the discount, rounded ('TotalPrice')
  service_date      TEXT CHECK (service_date IS date(service_date)),                 -- date
  position          INTEGER NOT NULL DEFAULT 0    -- number: its place in the list ('SortOrder')
) STRICT;
CREATE INDEX line_item_opportunity ON line_item (opportunity_id, quote_id);
CREATE INDEX line_item_quote       ON line_item (quote_id) WHERE quote_id IS NOT NULL;
CREATE INDEX line_item_product     ON line_item (product_id) WHERE product_id IS NOT NULL;
CREATE TRIGGER line_item_gone AFTER DELETE ON line_item BEGIN DELETE FROM record WHERE id = OLD.id; END;

CREATE TABLE quote (
  id                    INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  number                TEXT NOT NULL,      -- auto_number 'Q-{00000}' ('QuoteNumber')
  name                  TEXT NOT NULL,      -- text; the name field
  opportunity_id        INTEGER NOT NULL REFERENCES opportunity(id) ON DELETE CASCADE,   -- lookup: opportunity; the parent
  contact_id            INTEGER REFERENCES person(id) ON DELETE SET NULL,                -- lookup: contact
  status                TEXT NOT NULL DEFAULT 'Draft',   -- picklist: Draft, Needs Review, In Review, Approved, Rejected, Presented, Accepted, Denied
  expiration_date       TEXT CHECK (expiration_date IS date(expiration_date)),           -- date
  subtotal              INTEGER NOT NULL DEFAULT 0,      -- rollup: sum of its lines' subtotal
  total                 INTEGER NOT NULL DEFAULT 0,      -- rollup: sum of its lines' total ('TotalPrice')
  tax                   INTEGER NOT NULL DEFAULT 0,      -- currency
  shipping              INTEGER NOT NULL DEFAULT 0,      -- currency ('ShippingHandling')
  terms                 TEXT,               -- long_text
  description           TEXT,               -- long_text
  email                 TEXT,               -- email
  phone                 TEXT,               -- phone
  billing_name          TEXT,               -- text
  billing_street        TEXT,               -- text
  billing_city          TEXT,               -- text
  billing_state         TEXT,               -- text
  billing_postal_code   TEXT,               -- text
  billing_country       TEXT,               -- text
  shipping_name         TEXT,               -- text
  shipping_street       TEXT,               -- text
  shipping_city         TEXT,               -- text
  shipping_state        TEXT,               -- text
  shipping_postal_code  TEXT,               -- text
  shipping_country      TEXT                -- text
) STRICT;
CREATE UNIQUE INDEX quote_number ON quote (number);
CREATE INDEX quote_opportunity ON quote (opportunity_id);
CREATE INDEX quote_contact     ON quote (contact_id) WHERE contact_id IS NOT NULL;
CREATE TRIGGER quote_gone AFTER DELETE ON quote BEGIN DELETE FROM record WHERE id = OLD.id; END;

CREATE TABLE campaign (
  id                INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  name              TEXT NOT NULL,          -- text; the name field
  parent_id         INTEGER REFERENCES campaign(id) ON DELETE SET NULL,   -- lookup: campaign
  type              TEXT,                   -- picklist: Email, Webinar, Conference, Advertisement, Referral Program, Other
  status            TEXT,                   -- picklist: Planned, In Progress, Completed, Aborted
  is_active         INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),   -- checkbox
  start_date        TEXT CHECK (start_date IS date(start_date)),              -- date
  end_date          TEXT CHECK (end_date IS date(end_date)),                  -- date
  budgeted_cost     INTEGER,                -- currency
  actual_cost       INTEGER,                -- currency
  expected_revenue  INTEGER,                -- currency
  description       TEXT                    -- long_text
) STRICT;
CREATE INDEX campaign_parent ON campaign (parent_id) WHERE parent_id IS NOT NULL;
CREATE TRIGGER campaign_gone AFTER DELETE ON campaign BEGIN DELETE FROM record WHERE id = OLD.id; END;

CREATE TABLE campaign_member_status (    -- the statuses a member of this campaign can have
  campaign_id   INTEGER NOT NULL REFERENCES campaign(id) ON DELETE CASCADE,
  value         TEXT NOT NULL,           -- 'Sent', 'Registered', 'Attended'
  position      INTEGER NOT NULL DEFAULT 0,
  is_responded  INTEGER NOT NULL DEFAULT 0 CHECK (is_responded IN (0, 1)),   -- it counts as a response
  is_default    INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0, 1)),
  PRIMARY KEY (campaign_id, value)
) STRICT, WITHOUT ROWID;
CREATE UNIQUE INDEX campaign_member_status_default ON campaign_member_status (campaign_id) WHERE is_default = 1;

CREATE TABLE campaign_member (
  id            INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  campaign_id   INTEGER NOT NULL REFERENCES campaign(id) ON DELETE CASCADE,   -- lookup: campaign; the parent
  person_id     INTEGER NOT NULL REFERENCES person(id) ON DELETE CASCADE,     -- lookup: a lead or a contact
  status        TEXT NOT NULL,              -- picklist: one of the campaign's own statuses
  responded_at  TEXT CHECK (responded_at IS strftime('%Y-%m-%dT%H:%M:%SZ', responded_at)),   -- datetime; read only: when its status first counted as a response
  UNIQUE (campaign_id, person_id),
  FOREIGN KEY (campaign_id, status) REFERENCES campaign_member_status (campaign_id, value) ON UPDATE CASCADE
) STRICT;
CREATE INDEX campaign_member_person ON campaign_member (person_id);
CREATE INDEX campaign_member_by_status ON campaign_member (campaign_id, status);
CREATE TRIGGER campaign_member_gone AFTER DELETE ON campaign_member BEGIN DELETE FROM record WHERE id = OLD.id; END;

CREATE TABLE quota (                     -- what a person is expected to close in a month; the forecast compares
  user_id     INTEGER NOT NULL REFERENCES _user(id),
  month_date  TEXT NOT NULL CHECK (month_date IS date(month_date, 'start of month')),   -- the first day of the month
  amount      INTEGER NOT NULL,
  PRIMARY KEY (user_id, month_date)
) STRICT, WITHOUT ROWID;

CREATE TABLE score_rule (                -- points towards person.score
  id         INTEGER PRIMARY KEY,
  name       TEXT NOT NULL,
  criteria   TEXT,                       -- a formula over the person: the points count while it is true
  activity   TEXT CHECK (activity IN ('replied', 'booked', 'submitted_form', 'joined_campaign', 'had_activity')),   -- or: each time they did this
  points     INTEGER NOT NULL,
  is_active  INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  CHECK ((criteria IS NULL) <> (activity IS NULL))
) STRICT;

CREATE TABLE task (
  id            INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  subject       TEXT NOT NULL,             -- text; the name field
  type          TEXT,                      -- picklist: Call, Email, Meeting, Other
  due_date      TEXT CHECK (due_date IS date(due_date)),   -- date ('ActivityDate')
  status        TEXT NOT NULL DEFAULT 'Not Started',   -- picklist: Not Started, In Progress, Waiting, Deferred, Completed (meaning: closed)
  priority      TEXT NOT NULL DEFAULT 'Normal',        -- picklist: High, Normal, Low
  who_id        INTEGER REFERENCES person(id) ON DELETE SET NULL,    -- lookup: a lead or a contact ('WhoId', shown as Name)
  what_id       INTEGER REFERENCES record(id) ON DELETE SET NULL,    -- lookup: any record ('WhatId', shown as Related To)
  account_id    INTEGER REFERENCES account(id) ON DELETE SET NULL,   -- lookup: account; read only, worked out from who and what
  description   TEXT,                      -- long_text
  reminder_at   TEXT CHECK (reminder_at IS strftime('%Y-%m-%dT%H:%M:%SZ', reminder_at)),   -- datetime ('ReminderDateTime')
  recurrence    TEXT CHECK (recurrence IN ('daily', 'weekly', 'monthly', 'yearly')),   -- picklist: the next one is made when this one is done
  completed_at  TEXT CHECK (completed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', completed_at))   -- datetime; read only. Set when its status first means closed ('CompletedDateTime')
) STRICT;
CREATE INDEX task_due      ON task (due_date) WHERE completed_at IS NULL;
CREATE INDEX task_reminder ON task (reminder_at) WHERE completed_at IS NULL AND reminder_at IS NOT NULL;
CREATE INDEX task_who      ON task (who_id) WHERE who_id IS NOT NULL;
CREATE INDEX task_what     ON task (what_id) WHERE what_id IS NOT NULL;
CREATE INDEX task_account  ON task (account_id) WHERE account_id IS NOT NULL;
CREATE TRIGGER task_gone AFTER DELETE ON task BEGIN DELETE FROM record WHERE id = OLD.id; END;

CREATE TABLE event (
  id               INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  subject          TEXT NOT NULL,          -- text; the name field
  type             TEXT,                   -- picklist: Call, Email, Meeting, Other
  start_at         TEXT NOT NULL CHECK (start_at IS strftime('%Y-%m-%dT%H:%M:%SZ', start_at)),   -- datetime ('StartDateTime')
  end_at           TEXT NOT NULL CHECK (end_at IS strftime('%Y-%m-%dT%H:%M:%SZ', end_at)),       -- datetime ('EndDateTime')
  is_all_day       INTEGER NOT NULL DEFAULT 0 CHECK (is_all_day IN (0, 1)),   -- checkbox: then both times are midnight UTC and mean days ('IsAllDayEvent')
  location         TEXT,                   -- text
  meeting_url      TEXT,                   -- url: the Meet, Teams or Zoom link
  who_id           INTEGER REFERENCES person(id) ON DELETE SET NULL,    -- lookup: a lead or a contact
  what_id          INTEGER REFERENCES record(id) ON DELETE SET NULL,    -- lookup: any record
  account_id       INTEGER REFERENCES account(id) ON DELETE SET NULL,   -- lookup: account; read only
  show_as          TEXT NOT NULL DEFAULT 'busy' CHECK (show_as IN ('busy', 'free')),   -- picklist
  is_private       INTEGER NOT NULL DEFAULT 0 CHECK (is_private IN (0, 1)),            -- checkbox: others see only that the time is taken
  description      TEXT,                   -- long_text
  booking_page_id  INTEGER REFERENCES booking_page(id) ON DELETE SET NULL,             -- internal: booked through this page
  CHECK (end_at >= start_at)
) STRICT;
CREATE INDEX event_start   ON event (start_at);
CREATE INDEX event_who     ON event (who_id) WHERE who_id IS NOT NULL;
CREATE INDEX event_what    ON event (what_id) WHERE what_id IS NOT NULL;
CREATE INDEX event_account ON event (account_id) WHERE account_id IS NOT NULL;
CREATE INDEX event_booking ON event (booking_page_id) WHERE booking_page_id IS NOT NULL;
CREATE TRIGGER event_gone AFTER DELETE ON event BEGIN DELETE FROM record WHERE id = OLD.id; END;

CREATE TABLE event_attendee (
  event_id     INTEGER NOT NULL REFERENCES event(id) ON DELETE CASCADE,
  endpoint_id  INTEGER NOT NULL REFERENCES endpoint(id) ON DELETE CASCADE,   -- a colleague, a contact, a lead, or just an address
  response     TEXT NOT NULL DEFAULT 'none' CHECK (response IN ('none', 'accepted', 'declined', 'tentative')),
  PRIMARY KEY (event_id, endpoint_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX event_attendee_endpoint ON event_attendee (endpoint_id);

CREATE TABLE endpoint (
  id          INTEGER PRIMARY KEY,
  kind        TEXT NOT NULL CHECK (kind IN ('email', 'phone', 'other')),
  address     TEXT NOT NULL,           -- an email in lower case; a phone as +13075550100; other: 'slack:U02AB3', 'zoom:kR4x..'
  domain      TEXT GENERATED ALWAYS AS (CASE WHEN kind = 'email' THEN substr(address, instr(address, '@') + 1) END) STORED,
  name        TEXT NOT NULL DEFAULT '',   -- the name last seen with it
  person_id   INTEGER REFERENCES person(id) ON DELETE SET NULL,   -- the lead or contact it belongs to, once known
  user_id     INTEGER REFERENCES _user(id),                       -- or the colleague
  is_ignored  INTEGER NOT NULL DEFAULT 0 CHECK (is_ignored IN (0, 1)),   -- nothing to or from it is stored
  is_blocked  INTEGER NOT NULL DEFAULT 0 CHECK (is_blocked IN (0, 1)),   -- mail from it to a support mailbox is held back
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  UNIQUE (kind, address),
  CHECK (person_id IS NULL OR user_id IS NULL)
) STRICT;
CREATE INDEX endpoint_person  ON endpoint (person_id) WHERE person_id IS NOT NULL;
CREATE INDEX endpoint_unknown ON endpoint (domain) WHERE person_id IS NULL AND user_id IS NULL AND domain IS NOT NULL;

CREATE TABLE conversation (
  id               INTEGER PRIMARY KEY,
  kind             TEXT NOT NULL,                -- email, case, note, call, meeting, chat, sms: held by conversation_values
  subject          TEXT NOT NULL DEFAULT '',
  private_user_id  INTEGER REFERENCES _user(id), -- only this person reads it: they marked it private, or the company keeps personal mail to its owner
  item_count       INTEGER NOT NULL DEFAULT 0,
  last_item_at     TEXT CHECK (last_item_at IS strftime('%Y-%m-%dT%H:%M:%SZ', last_item_at)),
  created_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at))
) STRICT;
CREATE TRIGGER conversation_values BEFORE INSERT ON conversation
  WHEN NEW.kind NOT IN ('email', 'case', 'note', 'call', 'meeting', 'chat', 'sms')
  BEGIN SELECT RAISE(ABORT, 'conversation: a kind that is not allowed'); END;
CREATE TRIGGER conversation_values_changed BEFORE UPDATE OF kind ON conversation
  WHEN NEW.kind NOT IN ('email', 'case', 'note', 'call', 'meeting', 'chat', 'sms')
  BEGIN SELECT RAISE(ABORT, 'conversation: a kind that is not allowed'); END;

CREATE TABLE item (
  id                INTEGER PRIMARY KEY AUTOINCREMENT,
  conversation_id   INTEGER NOT NULL REFERENCES conversation(id) ON DELETE CASCADE,
  kind              TEXT NOT NULL,           -- email, note, call, meeting, chat, sms, form: held by item_values
  direction         TEXT,                    -- in, out; NULL: neither (a note)
  is_public         INTEGER NOT NULL DEFAULT 1 CHECK (is_public IN (0, 1)),   -- on a case: the customer sees it (a reply), or not (a note)
  occurred_at       TEXT NOT NULL CHECK (occurred_at IS strftime('%Y-%m-%dT%H:%M:%SZ', occurred_at)),   -- when it was said, by the sender's clock for mail
  subject           TEXT,                    -- NULL: the conversation's
  ref               TEXT,                    -- the one key of the thing outside: 'rfc822:<message-id>', 'zoom:<meeting uuid>'
  ref_key           INTEGER,                 -- the first 64 bits of SHA-256(ref): what is indexed
  reply_to_ref      TEXT,                    -- the ref of what it answers
  url               TEXT,                    -- where the whole of it is: Open in Gmail, the recording
  mailbox_id        INTEGER REFERENCES mailbox(id),   -- the mailbox it was read from or sent through
  has_attachments   INTEGER NOT NULL DEFAULT 0 CHECK (has_attachments IN (0, 1)),   -- it has files, left at the provider
  delivery          TEXT,                    -- mail written here: waiting, sent, failed, bounced
  duration_seconds  INTEGER,                 -- a call, a meeting
  outcome           TEXT,                    -- a call: Connected, Left voicemail, No answer, ..
  created_by        INTEGER REFERENCES _user(id),   -- the person here who wrote or logged it; NULL: it arrived
  created_through   TEXT,                    -- the AI connection or the flow it came through, if one
  created_at        TEXT CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),   -- when it was written or logged here; NULL: it arrived, and occurred_at says when
  updated_at        TEXT CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at)),
  body              TEXT NOT NULL DEFAULT '',   -- text only, and only what this message added: 32 KB at most. Last, so nothing sits behind it
  CHECK ((ref IS NULL) = (ref_key IS NULL))
) STRICT;
CREATE INDEX item_conversation ON item (conversation_id, occurred_at);
CREATE UNIQUE INDEX item_ref ON item (ref_key) WHERE ref_key IS NOT NULL;
CREATE TRIGGER item_values BEFORE INSERT ON item
  WHEN NEW.kind NOT IN ('email', 'note', 'call', 'meeting', 'chat', 'sms', 'form')
    OR NEW.direction NOT IN ('in', 'out') OR NEW.delivery NOT IN ('waiting', 'sent', 'failed', 'bounced')
  BEGIN SELECT RAISE(ABORT, 'item: a kind, direction or delivery that is not allowed'); END;
CREATE TRIGGER item_values_changed BEFORE UPDATE OF kind, direction, delivery ON item
  WHEN NEW.kind NOT IN ('email', 'note', 'call', 'meeting', 'chat', 'sms', 'form')
    OR NEW.direction NOT IN ('in', 'out') OR NEW.delivery NOT IN ('waiting', 'sent', 'failed', 'bounced')
  BEGIN SELECT RAISE(ABORT, 'item: a kind, direction or delivery that is not allowed'); END;

CREATE TABLE item_mention (              -- a colleague named in a note with @
  item_id  INTEGER NOT NULL REFERENCES item(id) ON DELETE CASCADE,
  user_id  INTEGER NOT NULL REFERENCES _user(id),
  PRIMARY KEY (item_id, user_id)
) STRICT, WITHOUT ROWID;

CREATE TABLE participant (
  item_id      INTEGER NOT NULL REFERENCES item(id) ON DELETE CASCADE,
  endpoint_id  INTEGER NOT NULL REFERENCES endpoint(id) ON DELETE CASCADE,
  role         TEXT NOT NULL,              -- from, to, cc, bcc, attendee: held by participant_values
  seconds      INTEGER,                    -- a meeting: how long they were there
  PRIMARY KEY (item_id, endpoint_id, role)
) STRICT, WITHOUT ROWID;
CREATE INDEX participant_endpoint ON participant (endpoint_id, item_id);
CREATE TRIGGER participant_values BEFORE INSERT ON participant
  WHEN NEW.role NOT IN ('from', 'to', 'cc', 'bcc', 'attendee')
  BEGIN SELECT RAISE(ABORT, 'participant: a role that is not allowed'); END;
CREATE TRIGGER participant_values_changed BEFORE UPDATE OF role ON participant
  WHEN NEW.role NOT IN ('from', 'to', 'cc', 'bcc', 'attendee')
  BEGIN SELECT RAISE(ABORT, 'participant: a role that is not allowed'); END;

CREATE TABLE conversation_link (
  conversation_id  INTEGER NOT NULL REFERENCES conversation(id) ON DELETE CASCADE,
  record_id        INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  reason           TEXT NOT NULL,          -- put, case, source, participant, account, domain, opportunity: held by conversation_link_values
  via_record_id    INTEGER REFERENCES record(id) ON DELETE CASCADE,   -- the record this link was worked out from
  created_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by       INTEGER REFERENCES _user(id),
  PRIMARY KEY (conversation_id, record_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX conversation_link_record ON conversation_link (record_id, conversation_id);
CREATE INDEX conversation_link_via    ON conversation_link (via_record_id) WHERE via_record_id IS NOT NULL;
CREATE TRIGGER conversation_link_values BEFORE INSERT ON conversation_link
  WHEN NEW.reason NOT IN ('put', 'case', 'source', 'participant', 'account', 'domain', 'opportunity')
  BEGIN SELECT RAISE(ABORT, 'conversation_link: a reason that is not allowed'); END;
CREATE TRIGGER conversation_link_values_changed BEFORE UPDATE OF reason ON conversation_link
  WHEN NEW.reason NOT IN ('put', 'case', 'source', 'participant', 'account', 'domain', 'opportunity')
  BEGIN SELECT RAISE(ABORT, 'conversation_link: a reason that is not allowed'); END;

CREATE TABLE external_ref (
  ref            TEXT PRIMARY KEY,         -- '<system>:<which one>:<kind>:<id there>': 'salesforce:00D5g0000012345:Account:0015g00000AbCdE'
  record_id      INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  import_run_id  INTEGER REFERENCES import_run(id),   -- the run that made the record; NULL: it was matched to one already here
  url            TEXT,                     -- the record's page there
  content_hash   TEXT,                     -- of the record as last loaded: a rerun skips what has not changed
  seen_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (seen_at IS strftime('%Y-%m-%dT%H:%M:%SZ', seen_at))
) STRICT, WITHOUT ROWID;
CREATE INDEX external_ref_record ON external_ref (record_id);
CREATE INDEX external_ref_run    ON external_ref (import_run_id) WHERE import_run_id IS NOT NULL;

CREATE TABLE file (
  id               INTEGER PRIMARY KEY,
  record_id        INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  item_id          INTEGER REFERENCES item(id) ON DELETE SET NULL,   -- the message it came with
  name             TEXT NOT NULL,          -- what it was called where it came from; never trusted for its type
  sha256           TEXT NOT NULL,          -- of its bytes: files/crm/<first two characters>/<sha256>
  size             INTEGER NOT NULL,
  media_type       TEXT NOT NULL,          -- what its bytes are
  created_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by       INTEGER REFERENCES _user(id),
  created_through  TEXT
) STRICT;
CREATE INDEX file_record ON file (record_id);
CREATE INDEX file_sha256 ON file (sha256);
CREATE INDEX file_item   ON file (item_id) WHERE item_id IS NOT NULL;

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

CREATE TABLE follower (                  -- told when the record changes stage or a note is written on it
  record_id  INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  user_id    INTEGER NOT NULL REFERENCES _user(id),
  PRIMARY KEY (record_id, user_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX follower_user ON follower (user_id, record_id);

CREATE TABLE recent_view (               -- "Recently viewed": written by a request of its own, never by a read
  record_id  INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  user_id    INTEGER NOT NULL REFERENCES _user(id),
  viewed_at  TEXT NOT NULL CHECK (viewed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', viewed_at)),
  PRIMARY KEY (record_id, user_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX recent_view_user ON recent_view (user_id, viewed_at);

CREATE TABLE field_history (
  id          INTEGER PRIMARY KEY,
  record_id   INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  field_id    INTEGER REFERENCES _field(id),   -- NULL: the event is about the whole record
  event       TEXT NOT NULL DEFAULT 'changed', -- changed, deleted, restored, converted, merged, approval: held by field_history_values
  old_value   TEXT,                      -- as stored: a picklist's value, a lookup's id, cents. Both NULL for long text
  new_value   TEXT,
  changed_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (changed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', changed_at)),
  changed_by  INTEGER REFERENCES _user(id),
  through     TEXT,                      -- the AI connection, flow or import it came through: "by Dana, through Claude"
  CHECK ((event = 'changed') = (field_id IS NOT NULL))
) STRICT;
CREATE INDEX field_history_record ON field_history (record_id, changed_at);
CREATE INDEX field_history_field  ON field_history (field_id, changed_at) WHERE field_id IS NOT NULL;
CREATE TRIGGER field_history_values BEFORE INSERT ON field_history
  WHEN NEW.event NOT IN ('changed', 'deleted', 'restored', 'converted', 'merged', 'approval')
  BEGIN SELECT RAISE(ABORT, 'field_history: an event that is not allowed'); END;
CREATE TRIGGER field_history_values_changed BEFORE UPDATE OF event ON field_history
  WHEN NEW.event NOT IN ('changed', 'deleted', 'restored', 'converted', 'merged', 'approval')
  BEGIN SELECT RAISE(ABORT, 'field_history: an event that is not allowed'); END;

CREATE TABLE notification (
  id          INTEGER PRIMARY KEY,
  user_id     INTEGER NOT NULL REFERENCES _user(id),
  kind        TEXT NOT NULL CHECK (kind IN ('assigned', 'mentioned', 'followed', 'task_due', 'approval', 'sla_warning', 'sla_breach', 'flow', 'import', 'failed_job')),
  record_id   INTEGER REFERENCES record(id) ON DELETE CASCADE,
  actor_id    INTEGER REFERENCES _user(id),  -- who caused it
  body        TEXT NOT NULL DEFAULT '',      -- the line, where the kind and the record do not say it all
  once        TEXT,                          -- what it is about, when a person is told of it once: 'item:412', 'sla_timer:77:breach'
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  read_at     TEXT CHECK (read_at IS strftime('%Y-%m-%dT%H:%M:%SZ', read_at)),
  mailed_at   TEXT CHECK (mailed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', mailed_at))   -- it also went by mail, for those who chose that
) STRICT;
CREATE INDEX notification_user ON notification (user_id);
CREATE UNIQUE INDEX notification_once ON notification (user_id, once) WHERE once IS NOT NULL;
CREATE INDEX notification_record ON notification (record_id) WHERE record_id IS NOT NULL;

CREATE TABLE integration (
  id          INTEGER PRIMARY KEY,
  kind        TEXT NOT NULL UNIQUE CHECK (kind IN ('google', 'microsoft', 'slack', 'zoom', 'salesforce', 'hubspot', 'zendesk')),
  client_id   TEXT NOT NULL DEFAULT '',     -- the app's id there
  tenant      TEXT NOT NULL DEFAULT '',     -- which tenant, account, org or subdomain there
  secret      BLOB,                         -- sealed: a client secret, a private key, a signing secret
  public_key  TEXT,                         -- Microsoft: the certificate to upload there, so no secret crosses
  state       TEXT NOT NULL DEFAULT 'draft' CHECK (state IN ('draft', 'ready', 'failing')),
  tested_at   TEXT CHECK (tested_at IS strftime('%Y-%m-%dT%H:%M:%SZ', tested_at)),   -- Test last turned green
  tested_as   TEXT,                         -- the address or account that answered
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by  INTEGER REFERENCES _user(id),
  updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at))
) STRICT;

CREATE TABLE connection (
  id               INTEGER PRIMARY KEY,
  integration_id   INTEGER NOT NULL REFERENCES integration(id),
  user_id          INTEGER REFERENCES _user(id),    -- who connected it
  account          TEXT NOT NULL,                -- who it is there: an address, a workspace, an org id
  granted          TEXT NOT NULL DEFAULT '',     -- what was granted, as that system names it
  token            BLOB,                         -- sealed; NULL once revoked or removed
  expires_at       TEXT CHECK (expires_at IS strftime('%Y-%m-%dT%H:%M:%SZ', expires_at)),   -- Google in "Testing" mode: must be connected again by then
  state            TEXT NOT NULL DEFAULT 'connected' CHECK (state IN ('connected', 'failing', 'reconnect', 'disconnected')),
  error            TEXT NOT NULL DEFAULT '',     -- in plain words, for Setup
  sync_position    TEXT NOT NULL DEFAULT '',     -- where its own sync got to (Zoom: the end of the last meeting read)
  synced_at        TEXT CHECK (synced_at IS strftime('%Y-%m-%dT%H:%M:%SZ', synced_at)),
  connected_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (connected_at IS strftime('%Y-%m-%dT%H:%M:%SZ', connected_at)),
  disconnected_at  TEXT CHECK (disconnected_at IS strftime('%Y-%m-%dT%H:%M:%SZ', disconnected_at))
) STRICT;
CREATE UNIQUE INDEX connection_account ON connection (integration_id, account) WHERE state <> 'disconnected';

CREATE TABLE mailbox (
  id                 INTEGER PRIMARY KEY,
  connection_id      INTEGER NOT NULL REFERENCES connection(id),
  address            TEXT NOT NULL UNIQUE CHECK (address = lower(address)),
  kind               TEXT NOT NULL DEFAULT 'personal' CHECK (kind IN ('personal', 'support')),
  user_id            INTEGER REFERENCES _user(id),     -- personal: whose
  team_id            INTEGER REFERENCES _group(id),    -- support: the team its cases go to
  mail_position      TEXT NOT NULL DEFAULT '',      -- Gmail's history id, Graph's delta link
  calendar_position  TEXT NOT NULL DEFAULT '',      -- Calendar's sync token, Graph's delta link
  filled_back_to_at  TEXT CHECK (filled_back_to_at IS strftime('%Y-%m-%dT%H:%M:%SZ', filled_back_to_at)),   -- the first sync works backwards a week a slice: how far it has got
  fill_back_to_at    TEXT CHECK (fill_back_to_at IS strftime('%Y-%m-%dT%H:%M:%SZ', fill_back_to_at)),   -- and where it stops
  daily_limit        INTEGER,                       -- sequence mail a day; NULL: the company's
  failures           INTEGER NOT NULL DEFAULT 0,    -- slices failed in a row; it is left alone after five
  error              TEXT NOT NULL DEFAULT '',
  synced_at          TEXT CHECK (synced_at IS strftime('%Y-%m-%dT%H:%M:%SZ', synced_at)),
  is_active          INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  CHECK (kind = 'support' OR team_id IS NULL)
) STRICT;
CREATE INDEX mailbox_connection ON mailbox (connection_id);

CREATE TABLE sync_failure (
  id             INTEGER PRIMARY KEY,
  connection_id  INTEGER NOT NULL REFERENCES connection(id),
  mailbox_id     INTEGER REFERENCES mailbox(id),
  stream         TEXT NOT NULL,              -- 'mail', 'calendar', 'meetings', or an object's name in a pull
  slice_from     TEXT NOT NULL,              -- the slice that failed: two times, or two positions
  slice_to       TEXT NOT NULL,
  error          TEXT NOT NULL,
  tries          INTEGER NOT NULL DEFAULT 1,
  failed_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (failed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', failed_at)),
  retry_at       TEXT CHECK (retry_at IS strftime('%Y-%m-%dT%H:%M:%SZ', retry_at))   -- NULL: given up; it waits for Retry in Setup
) STRICT;
CREATE UNIQUE INDEX sync_failure_slice ON sync_failure (connection_id, coalesce(mailbox_id, 0), stream, slice_from, slice_to);
CREATE INDEX sync_failure_retry ON sync_failure (retry_at) WHERE retry_at IS NOT NULL;

CREATE TABLE outbox (
  id            INTEGER PRIMARY KEY,
  purpose       TEXT NOT NULL CHECK (purpose IN ('message', 'case_reply', 'sequence', 'flow', 'notice', 'report', 'booking', 'csat')),
  mailbox_id    INTEGER REFERENCES mailbox(id),   -- the mailbox it goes out through; NULL: the first that fits, once one is connected
  user_id       INTEGER REFERENCES _user(id),     -- who it is from
  to_addresses  TEXT NOT NULL,              -- JSON: ["dana@acme.com"]
  cc_addresses  TEXT NOT NULL DEFAULT '[]',
  subject       TEXT NOT NULL,
  body          TEXT NOT NULL,              -- its text
  body_html     TEXT NOT NULL DEFAULT '',   -- as formatted: bold, lists, links. Kept only until it is sent
  file_ids      TEXT NOT NULL DEFAULT '[]', -- JSON: files to attach
  reply_to_ref  TEXT,                       -- the message it answers, so it threads there
  item_id       INTEGER REFERENCES item(id) ON DELETE CASCADE,          -- the item that logs it, written when it was
  enrolment_id  INTEGER REFERENCES enrolment(id) ON DELETE CASCADE,     -- sequence mail
  send_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (send_at IS strftime('%Y-%m-%dT%H:%M:%SZ', send_at)),   -- "send later"
  state         TEXT NOT NULL DEFAULT 'waiting' CHECK (state IN ('waiting', 'sent', 'failed')),
  tries         INTEGER NOT NULL DEFAULT 0,
  error         TEXT NOT NULL DEFAULT '',
  sent_at       TEXT CHECK (sent_at IS strftime('%Y-%m-%dT%H:%M:%SZ', sent_at)),
  created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at))
) STRICT;
CREATE INDEX outbox_waiting   ON outbox (send_at) WHERE state = 'waiting';
CREATE INDEX outbox_item      ON outbox (item_id) WHERE item_id IS NOT NULL;
CREATE INDEX outbox_enrolment ON outbox (enrolment_id) WHERE enrolment_id IS NOT NULL;

CREATE TABLE suspended_mail (
  id            INTEGER PRIMARY KEY,
  mailbox_id    INTEGER NOT NULL REFERENCES mailbox(id),
  cause         TEXT NOT NULL CHECK (cause IN ('blocked', 'automatic', 'loop', 'too_many')),
  from_address  TEXT NOT NULL,
  from_name     TEXT NOT NULL DEFAULT '',
  subject       TEXT NOT NULL DEFAULT '',
  body          TEXT NOT NULL DEFAULT '',
  ref           TEXT,                       -- its key, so that releasing it makes the item it would have been
  reply_to_ref  TEXT,
  url           TEXT,
  received_at   TEXT NOT NULL CHECK (received_at IS strftime('%Y-%m-%dT%H:%M:%SZ', received_at))
) STRICT;
CREATE INDEX suspended_mail_mailbox ON suspended_mail (mailbox_id, received_at);

CREATE TABLE job (
  id            INTEGER PRIMARY KEY,
  kind          TEXT NOT NULL,              -- 'sync_mail', 'flow_run', 'import_load', 'sla_watch', 'purge_bin', ..
  about         TEXT NOT NULL DEFAULT '',   -- what it is for: 'mailbox:3', 'flow_run:881'. With kind, the key no two jobs share
  payload       TEXT NOT NULL DEFAULT '{}', -- JSON: what it was asked to do
  progress      TEXT NOT NULL DEFAULT '{}', -- JSON: where it got to
  run_at        TEXT NOT NULL CHECK (run_at IS strftime('%Y-%m-%dT%H:%M:%SZ', run_at)),   -- not before
  lease_ends_at TEXT CHECK (lease_ends_at IS strftime('%Y-%m-%dT%H:%M:%SZ', lease_ends_at)),   -- the lease: being worked until then, by whoever set it
  tries         INTEGER NOT NULL DEFAULT 0, -- failures in a row
  error         TEXT NOT NULL DEFAULT '',   -- the last one, in plain words
  failed_at     TEXT CHECK (failed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', failed_at)),   -- it gave up: shown in Setup, with Retry
  created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  UNIQUE (kind, about)
) STRICT;
CREATE INDEX job_due ON job (run_at) WHERE failed_at IS NULL;

CREATE TABLE flow (
  id           INTEGER PRIMARY KEY,
  name         TEXT NOT NULL UNIQUE,
  object_id    INTEGER REFERENCES _object(id) ON DELETE CASCADE,   -- what kind of record it is about; NULL: a time of day only
  version_id   INTEGER REFERENCES flow_version(id),               -- the version that runs
  is_active    INTEGER NOT NULL DEFAULT 0 CHECK (is_active IN (0, 1)),
  template     TEXT UNIQUE,                 -- a ready-made flow's own name: 'lead_assignment', 'case_escalation', ..
  last_run_at  TEXT CHECK (last_run_at IS strftime('%Y-%m-%dT%H:%M:%SZ', last_run_at)),
  turns        TEXT NOT NULL DEFAULT '{}',  -- JSON: for each team its steps hand records round, whom it gave the last one: {"1": 2}
  created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by   INTEGER REFERENCES _user(id)
) STRICT;

CREATE TABLE flow_version (
  id              INTEGER PRIMARY KEY,
  flow_id         INTEGER NOT NULL REFERENCES flow(id) ON DELETE CASCADE,
  number          INTEGER NOT NULL,
  trigger_kind    TEXT NOT NULL CHECK (trigger_kind IN ('made', 'changed', 'made_or_changed', 'field_becomes', 'date_near', 'time_of_day', 'form', 'mail_on_case')),
  trigger_detail  TEXT NOT NULL DEFAULT '{}',   -- JSON: the field and value, the date field and how many days, the hour
  criteria        TEXT NOT NULL DEFAULT '',     -- a formula; empty: always
  steps           TEXT NOT NULL DEFAULT '[]',   -- JSON, in order: [{"do": "set", ..}, {"do": "wait", "days": 3}, {"do": "mail", "template": 12}, ..]
  created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by      INTEGER REFERENCES _user(id),
  UNIQUE (flow_id, number)
) STRICT;

CREATE TABLE flow_run (
  id               INTEGER PRIMARY KEY,
  flow_version_id  INTEGER NOT NULL REFERENCES flow_version(id) ON DELETE CASCADE,
  record_id        INTEGER REFERENCES record(id) ON DELETE CASCADE,   -- the record it is about
  state            TEXT NOT NULL DEFAULT 'running' CHECK (state IN ('running', 'waiting', 'done', 'failed', 'stopped')),
  step             INTEGER NOT NULL DEFAULT 0,   -- the next step to do, counted from 0
  wake_at          TEXT CHECK (wake_at IS strftime('%Y-%m-%dT%H:%M:%SZ', wake_at)),   -- waiting: when it carries on
  depth            INTEGER NOT NULL DEFAULT 0 CHECK (depth BETWEEN 0 AND 5),   -- how many flows' writes led to it
  started_by       INTEGER REFERENCES _user(id),   -- whose change started it: who an approval it asks for is asked by. NULL: a form, the clock
  once             TEXT,                         -- what the clock started it for, so it starts once: 'date:<flow>:<record>:2026-12-08'
  steps_done       TEXT NOT NULL DEFAULT '[]',   -- JSON: what each step did and when, for Setup's "runs, step by step"
  error            TEXT NOT NULL DEFAULT '',
  started_at       TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (started_at IS strftime('%Y-%m-%dT%H:%M:%SZ', started_at)),
  ended_at         TEXT CHECK (ended_at IS strftime('%Y-%m-%dT%H:%M:%SZ', ended_at))
) STRICT;
CREATE INDEX flow_run_version ON flow_run (flow_version_id);
CREATE INDEX flow_run_record  ON flow_run (record_id) WHERE record_id IS NOT NULL;
CREATE UNIQUE INDEX flow_run_once ON flow_run (once) WHERE once IS NOT NULL;

CREATE TABLE webhook (
  id          INTEGER PRIMARY KEY,
  kind        TEXT NOT NULL CHECK (kind IN ('call', 'teams')),
  name        TEXT NOT NULL UNIQUE,
  url         TEXT,                       -- call: where to. A public address only
  secret      BLOB NOT NULL,              -- sealed. call: what its requests are signed with, shown once. teams: the channel's whole address
  is_active   INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by  INTEGER REFERENCES _user(id),
  CHECK ((kind = 'call') = (url IS NOT NULL))
) STRICT;

CREATE TABLE approval (
  id                INTEGER PRIMARY KEY,
  record_id         INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  flow_run_id       INTEGER REFERENCES flow_run(id) ON DELETE SET NULL,   -- the run that waits on it
  requested_by      INTEGER REFERENCES _user(id),
  approver_id       INTEGER REFERENCES _user(id),   -- a person, or
  approver_team_id  INTEGER REFERENCES _group(id),     -- anyone in a team, or
  approver_role     TEXT,                           -- anyone who holds a role ('manager') and may read the record
  state             TEXT NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'approved', 'rejected', 'withdrawn')),
  request           TEXT NOT NULL DEFAULT '',       -- what is asked
  answer            TEXT NOT NULL DEFAULT '',       -- the approver's comment
  requested_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (requested_at IS strftime('%Y-%m-%dT%H:%M:%SZ', requested_at)),
  decided_at        TEXT CHECK (decided_at IS strftime('%Y-%m-%dT%H:%M:%SZ', decided_at)),
  decided_by        INTEGER REFERENCES _user(id)
) STRICT;
CREATE INDEX approval_record ON approval (record_id);
CREATE UNIQUE INDEX approval_pending ON approval (record_id) WHERE state = 'pending';
CREATE INDEX approval_flow_run ON approval (flow_run_id) WHERE flow_run_id IS NOT NULL;
CREATE INDEX approval_waiting ON approval (approver_id) WHERE state = 'pending';

CREATE TABLE support_case (
  id                   INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  number               TEXT NOT NULL,          -- auto_number '{00000000}'; the name field
  subject              TEXT,                   -- text
  description          TEXT,                   -- long_text
  stage_id             INTEGER NOT NULL REFERENCES stage(id),   -- stage ('Status'); tracked always
  priority             TEXT,                   -- picklist: Low, Normal, High, Urgent
  type                 TEXT,                   -- picklist: Question, Problem, Incident, Task
  origin               TEXT,                   -- picklist: Email, Web, Phone, Chat
  reason               TEXT,                   -- picklist
  contact_id           INTEGER REFERENCES person(id) ON DELETE SET NULL,         -- lookup: contact
  account_id           INTEGER REFERENCES account(id) ON DELETE SET NULL,        -- lookup: account
  parent_id            INTEGER REFERENCES support_case(id) ON DELETE SET NULL,   -- lookup: case
  merged_into_id       INTEGER REFERENCES support_case(id) ON DELETE SET NULL,   -- lookup: case; read only
  conversation_id      INTEGER NOT NULL REFERENCES conversation(id),             -- internal: its one conversation
  mailbox_id           INTEGER REFERENCES mailbox(id),                           -- internal: the address it came in on, and replies go out from
  sla_policy_id        INTEGER REFERENCES sla_policy(id) ON DELETE SET NULL,     -- internal: the policy that fits it
  sla_due_at           TEXT CHECK (sla_due_at IS strftime('%Y-%m-%dT%H:%M:%SZ', sla_due_at)),   -- datetime; read only: the soonest of its running timers
  customer_replied_at  TEXT CHECK (customer_replied_at IS strftime('%Y-%m-%dT%H:%M:%SZ', customer_replied_at)),   -- datetime; read only: the customer's last message
  agent_replied_at     TEXT CHECK (agent_replied_at IS strftime('%Y-%m-%dT%H:%M:%SZ', agent_replied_at)),   -- datetime; read only: our last public reply
  first_replied_at     TEXT CHECK (first_replied_at IS strftime('%Y-%m-%dT%H:%M:%SZ', first_replied_at)),   -- datetime; read only
  solved_at            TEXT CHECK (solved_at IS strftime('%Y-%m-%dT%H:%M:%SZ', solved_at)),   -- datetime; read only ('ClosedDate')
  closed_at            TEXT CHECK (closed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', closed_at)),   -- datetime; read only
  satisfaction         INTEGER CHECK (satisfaction BETWEEN 1 AND 5)   -- number; read only: the customer's last rating, 1 to 5
) STRICT;
CREATE UNIQUE INDEX support_case_number       ON support_case (number);
CREATE UNIQUE INDEX support_case_conversation ON support_case (conversation_id);
CREATE INDEX support_case_stage   ON support_case (stage_id);
CREATE INDEX support_case_contact ON support_case (contact_id) WHERE contact_id IS NOT NULL;
CREATE INDEX support_case_account ON support_case (account_id) WHERE account_id IS NOT NULL;
CREATE INDEX support_case_parent  ON support_case (parent_id) WHERE parent_id IS NOT NULL;
CREATE INDEX support_case_merged  ON support_case (merged_into_id) WHERE merged_into_id IS NOT NULL;
CREATE INDEX support_case_policy  ON support_case (sla_policy_id) WHERE sla_policy_id IS NOT NULL;
CREATE INDEX support_case_due     ON support_case (sla_due_at) WHERE sla_due_at IS NOT NULL;
CREATE TRIGGER support_case_gone AFTER DELETE ON support_case BEGIN DELETE FROM record WHERE id = OLD.id; END;

CREATE TABLE sla_policy (
  id                   INTEGER PRIMARY KEY,
  name                 TEXT NOT NULL UNIQUE,
  position             INTEGER NOT NULL DEFAULT 0,   -- a case takes the first policy that fits it
  criteria             TEXT NOT NULL DEFAULT '',     -- a formula over the case: Priority = "Urgent" AND Account.Tier__c = "Gold". Empty: every case
  first_reply_minutes  INTEGER,                      -- first reply within
  next_reply_minutes   INTEGER,                      -- each later reply within, counted from the customer's message
  resolution_minutes   INTEGER,                      -- solved within
  warning_minutes      INTEGER NOT NULL DEFAULT 30,  -- warn this long before a breach
  business_hours_id    INTEGER REFERENCES business_hours(id) ON DELETE SET NULL,   -- NULL: the clock runs all day, every day
  is_active            INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1))
) STRICT;

CREATE TABLE sla_timer (
  id                 INTEGER PRIMARY KEY,
  case_id            INTEGER NOT NULL REFERENCES support_case(id) ON DELETE CASCADE,
  metric             TEXT NOT NULL CHECK (metric IN ('first_reply', 'next_reply', 'resolution')),
  sla_policy_id      INTEGER REFERENCES sla_policy(id) ON DELETE SET NULL,
  target_minutes     INTEGER NOT NULL,
  started_at         TEXT NOT NULL CHECK (started_at IS strftime('%Y-%m-%dT%H:%M:%SZ', started_at)),
  used_minutes       INTEGER NOT NULL DEFAULT 0,   -- minutes that counted before its last pause
  running_since_at   TEXT CHECK (running_since_at IS strftime('%Y-%m-%dT%H:%M:%SZ', running_since_at)),   -- NULL: paused (Pending, On hold) or finished
  due_at             TEXT CHECK (due_at IS strftime('%Y-%m-%dT%H:%M:%SZ', due_at)),   -- when it breaches if nothing changes; NULL while paused or finished
  met_at             TEXT CHECK (met_at IS strftime('%Y-%m-%dT%H:%M:%SZ', met_at)),   -- finished: the reply went, the case was solved
  warned_at          TEXT CHECK (warned_at IS strftime('%Y-%m-%dT%H:%M:%SZ', warned_at)),   -- the tick sent the warning
  breached_at        TEXT CHECK (breached_at IS strftime('%Y-%m-%dT%H:%M:%SZ', breached_at))   -- the tick sent the breach
) STRICT;
CREATE INDEX sla_timer_case ON sla_timer (case_id);
CREATE UNIQUE INDEX sla_timer_running ON sla_timer (case_id, metric) WHERE met_at IS NULL;
CREATE INDEX sla_timer_due ON sla_timer (due_at) WHERE due_at IS NOT NULL AND met_at IS NULL;
CREATE INDEX sla_timer_policy ON sla_timer (sla_policy_id) WHERE sla_policy_id IS NOT NULL;

CREATE TABLE business_hours (
  id         INTEGER PRIMARY KEY,
  name       TEXT NOT NULL UNIQUE,
  time_zone  TEXT NOT NULL                  -- IANA
) STRICT;

CREATE TABLE business_hours_interval (
  business_hours_id  INTEGER NOT NULL REFERENCES business_hours(id) ON DELETE CASCADE,
  weekday            INTEGER NOT NULL CHECK (weekday BETWEEN 0 AND 6),   -- 0 is Sunday
  from_minute        INTEGER NOT NULL CHECK (from_minute BETWEEN 0 AND 1439),   -- minutes after midnight
  to_minute          INTEGER NOT NULL CHECK (to_minute BETWEEN 1 AND 1440),
  PRIMARY KEY (business_hours_id, weekday, from_minute),
  CHECK (to_minute > from_minute)
) STRICT, WITHOUT ROWID;

CREATE TABLE holiday (
  id                 INTEGER PRIMARY KEY,
  business_hours_id  INTEGER NOT NULL REFERENCES business_hours(id) ON DELETE CASCADE,
  name               TEXT NOT NULL,
  start_date         TEXT NOT NULL CHECK (start_date IS date(start_date)),
  end_date           TEXT NOT NULL CHECK (end_date IS date(end_date)),
  CHECK (end_date >= start_date)
) STRICT;

CREATE TABLE macro (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL,
  user_id     INTEGER REFERENCES _user(id), -- one person's, or
  team_id     INTEGER REFERENCES _group(id),-- one team's; both NULL: everyone's
  actions     TEXT NOT NULL DEFAULT '[]',   -- JSON, in order: insert text (with merge fields), set fields, tag, assign
  is_active   INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at)),
  CHECK (user_id IS NULL OR team_id IS NULL)
) STRICT;

CREATE TABLE csat (                      -- a customer's answer to "how did we do?", asked when a case is solved
  id           INTEGER PRIMARY KEY,
  case_id      INTEGER NOT NULL REFERENCES support_case(id) ON DELETE CASCADE,
  person_id    INTEGER REFERENCES person(id) ON DELETE SET NULL,
  asked_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (asked_at IS strftime('%Y-%m-%dT%H:%M:%SZ', asked_at)),
  score        INTEGER CHECK (score BETWEEN 1 AND 5),   -- 5 is Good and 1 is Bad, where only those two are asked. NULL: asked, not answered
  reason       TEXT,                                    -- why it was low, where they picked one
  remark       TEXT NOT NULL DEFAULT '',
  answered_at  TEXT CHECK (answered_at IS strftime('%Y-%m-%dT%H:%M:%SZ', answered_at))
) STRICT;
CREATE INDEX csat_case   ON csat (case_id);
CREATE INDEX csat_person ON csat (person_id) WHERE person_id IS NOT NULL;

CREATE TABLE article (
  id                    INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  title                 TEXT NOT NULL,       -- text; the name field
  slug                  TEXT NOT NULL,       -- text: its address under /help
  category              TEXT,                -- picklist: the help center's sections
  body                  TEXT,                -- rich_text: the draft
  visibility            TEXT NOT NULL DEFAULT 'internal' CHECK (visibility IN ('internal', 'public')),   -- picklist
  published_version_id  INTEGER REFERENCES article_version(id) ON DELETE SET NULL,    -- internal: what readers see; NULL: a draft
  published_at          TEXT CHECK (published_at IS strftime('%Y-%m-%dT%H:%M:%SZ', published_at)),   -- datetime; read only
  helpful               INTEGER NOT NULL DEFAULT 0,   -- number; read only: "Was this helpful?" Yes
  unhelpful             INTEGER NOT NULL DEFAULT 0    -- number; read only: No
) STRICT;
CREATE UNIQUE INDEX article_slug ON article (slug);
CREATE INDEX article_published ON article (published_version_id) WHERE published_version_id IS NOT NULL;
CREATE TRIGGER article_gone AFTER DELETE ON article BEGIN DELETE FROM record WHERE id = OLD.id; END;

CREATE TABLE article_version (
  id          INTEGER PRIMARY KEY,
  article_id  INTEGER NOT NULL REFERENCES article(id) ON DELETE CASCADE,
  number      INTEGER NOT NULL,
  title       TEXT NOT NULL,
  body        TEXT NOT NULL,
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by  INTEGER REFERENCES _user(id),
  UNIQUE (article_id, number)
) STRICT;

CREATE TABLE folder (                    -- a shared folder. Something in no folder is its maker's alone
  id    INTEGER PRIMARY KEY,
  kind  TEXT NOT NULL CHECK (kind IN ('report', 'dashboard', 'email_template')),
  name  TEXT NOT NULL,
  UNIQUE (kind, name)
) STRICT;

CREATE TABLE report (
  id                INTEGER PRIMARY KEY,
  name              TEXT NOT NULL,
  folder_id         INTEGER REFERENCES folder(id) ON DELETE SET NULL,
  user_id           INTEGER REFERENCES _user(id),       -- who made it
  object_id         INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,
  related_field_id  INTEGER REFERENCES _field(id) ON DELETE SET NULL,  -- the lookup that joins one related object: on this object (up) or on the other (down)
  definition        TEXT NOT NULL DEFAULT '{}',         -- JSON: columns, filters, up to two row groupings and one column grouping, summaries, the chart
  template          TEXT UNIQUE,                        -- a ready-made report's own name: 'pipeline_by_stage', 'cases_by_status', ..
  created_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  updated_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at))
) STRICT;

CREATE TABLE report_schedule (
  id          INTEGER PRIMARY KEY,
  report_id   INTEGER NOT NULL REFERENCES report(id) ON DELETE CASCADE,
  user_id     INTEGER NOT NULL REFERENCES _user(id),   -- who asked: it is run as them, and holds only what they may read
  cron        TEXT NOT NULL,                        -- five fields, in the company's time zone
  recipients  TEXT NOT NULL DEFAULT '[]',           -- JSON: _user ids
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at))
) STRICT;

CREATE TABLE dashboard (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL,
  folder_id   INTEGER REFERENCES folder(id) ON DELETE SET NULL,
  user_id     INTEGER REFERENCES _user(id),
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at))
) STRICT;

CREATE TABLE dashboard_tile (
  id            INTEGER PRIMARY KEY,
  dashboard_id  INTEGER NOT NULL REFERENCES dashboard(id) ON DELETE CASCADE,
  report_id     INTEGER NOT NULL REFERENCES report(id) ON DELETE CASCADE,
  title         TEXT NOT NULL DEFAULT '',
  chart         TEXT NOT NULL DEFAULT '{}',   -- JSON: where it differs from the report's own
  position      INTEGER NOT NULL DEFAULT 0,
  width         INTEGER NOT NULL DEFAULT 1 CHECK (width BETWEEN 1 AND 4),
  height        INTEGER NOT NULL DEFAULT 1 CHECK (height BETWEEN 1 AND 4)
) STRICT;

CREATE TABLE email_template (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL,
  folder_id   INTEGER REFERENCES folder(id) ON DELETE SET NULL,
  user_id     INTEGER REFERENCES _user(id),
  object_id   INTEGER REFERENCES _object(id) ON DELETE SET NULL,   -- whose fields its merge fields come from
  subject     TEXT NOT NULL DEFAULT '',
  body        TEXT NOT NULL DEFAULT '',    -- simple formatted text with merge fields: {{Contact.FirstName}}
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at))
) STRICT;

CREATE TABLE form (
  id            INTEGER PRIMARY KEY,
  name          TEXT NOT NULL,
  slug          TEXT NOT NULL UNIQUE,        -- /forms/<slug>
  object_id     INTEGER NOT NULL REFERENCES _object(id) ON DELETE CASCADE,   -- lead or case
  fields        TEXT NOT NULL DEFAULT '[]',  -- JSON: [{"field": <_field.id>, "label": .., "required": true}]
  consent_text  TEXT NOT NULL DEFAULT '',    -- a line with a tick box, where wanted
  thanks_text   TEXT NOT NULL DEFAULT '',
  campaign_id   INTEGER REFERENCES campaign(id) ON DELETE SET NULL,   -- whoever submits it joins this campaign
  is_active     INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  created_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  updated_at    TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at))
) STRICT;

CREATE TABLE form_submission (
  id            INTEGER PRIMARY KEY,
  form_id       INTEGER NOT NULL REFERENCES form(id) ON DELETE CASCADE,
  record_id     INTEGER REFERENCES record(id) ON DELETE SET NULL,   -- the lead or case it made or matched
  answers       TEXT NOT NULL,               -- JSON, as sent
  consent_text  TEXT,                        -- the consent line as it read when ticked; NULL: none was shown or it was not ticked
  submitted_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (submitted_at IS strftime('%Y-%m-%dT%H:%M:%SZ', submitted_at))
) STRICT;
CREATE INDEX form_submission_form   ON form_submission (form_id);
CREATE INDEX form_submission_record ON form_submission (record_id) WHERE record_id IS NOT NULL;

CREATE TABLE sequence (
  id           INTEGER PRIMARY KEY,
  name         TEXT NOT NULL UNIQUE,
  user_id      INTEGER REFERENCES _user(id),    -- who made it
  send_days    TEXT NOT NULL DEFAULT '12345' CHECK (send_days NOT GLOB '*[^0-6]*'),   -- the weekdays it may send on; 0 is Sunday
  from_minute  INTEGER NOT NULL DEFAULT 480 CHECK (from_minute BETWEEN 0 AND 1439),   -- sending hours, in the sender's time zone
  to_minute    INTEGER NOT NULL DEFAULT 1020 CHECK (to_minute BETWEEN 1 AND 1440),
  is_active    INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at))
) STRICT;

CREATE TABLE sequence_step (
  id                 INTEGER PRIMARY KEY,
  sequence_id        INTEGER NOT NULL REFERENCES sequence(id) ON DELETE CASCADE,
  position           INTEGER NOT NULL,
  kind               TEXT NOT NULL CHECK (kind IN ('mail', 'task')),
  wait_days          INTEGER NOT NULL DEFAULT 0 CHECK (wait_days >= 0),   -- after the step before
  email_template_id  INTEGER REFERENCES email_template(id) ON DELETE SET NULL,   -- mail
  is_reply           INTEGER NOT NULL DEFAULT 1 CHECK (is_reply IN (0, 1)),      -- mail: in the thread of the step before
  task_subject       TEXT,                                                       -- task
  UNIQUE (sequence_id, position)
) STRICT;

CREATE TABLE enrolment (
  id               INTEGER PRIMARY KEY,
  sequence_id      INTEGER NOT NULL REFERENCES sequence(id) ON DELETE CASCADE,
  person_id        INTEGER NOT NULL REFERENCES person(id) ON DELETE CASCADE,
  user_id          INTEGER NOT NULL REFERENCES _user(id),       -- who enrolled them; mail goes from their mailbox
  mailbox_id       INTEGER REFERENCES mailbox(id),
  conversation_id  INTEGER REFERENCES conversation(id) ON DELETE SET NULL,   -- the thread its mail is in
  state            TEXT NOT NULL DEFAULT 'active' CHECK (state IN ('active', 'finished', 'stopped')),
  stop_reason      TEXT CHECK (stop_reason IN ('replied', 'bounced', 'booked', 'unsubscribed', 'by_hand')),
  next_step_id     INTEGER REFERENCES sequence_step(id) ON DELETE SET NULL,
  next_at          TEXT CHECK (next_at IS strftime('%Y-%m-%dT%H:%M:%SZ', next_at)),   -- when the next step is due
  enrolled_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (enrolled_at IS strftime('%Y-%m-%dT%H:%M:%SZ', enrolled_at)),
  ended_at         TEXT CHECK (ended_at IS strftime('%Y-%m-%dT%H:%M:%SZ', ended_at))
) STRICT;
CREATE UNIQUE INDEX enrolment_active ON enrolment (sequence_id, person_id) WHERE state = 'active';
CREATE INDEX enrolment_sequence     ON enrolment (sequence_id);
CREATE INDEX enrolment_person       ON enrolment (person_id);
CREATE INDEX enrolment_conversation ON enrolment (conversation_id) WHERE conversation_id IS NOT NULL;
CREATE INDEX enrolment_next_step    ON enrolment (next_step_id) WHERE next_step_id IS NOT NULL;
CREATE INDEX enrolment_due          ON enrolment (next_at) WHERE state = 'active';
CREATE INDEX enrolment_mailbox      ON enrolment (mailbox_id) WHERE mailbox_id IS NOT NULL;

CREATE TABLE enrolment_step (            -- what was done for one person at one step
  enrolment_id      INTEGER NOT NULL REFERENCES enrolment(id) ON DELETE CASCADE,
  sequence_step_id  INTEGER NOT NULL REFERENCES sequence_step(id) ON DELETE CASCADE,
  done_at           TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (done_at IS strftime('%Y-%m-%dT%H:%M:%SZ', done_at)),
  item_id           INTEGER REFERENCES item(id) ON DELETE SET NULL,   -- the mail sent
  task_id           INTEGER REFERENCES task(id) ON DELETE SET NULL,   -- or the task made
  outcome           TEXT CHECK (outcome IN ('replied', 'booked')),    -- what this step's mail led to
  PRIMARY KEY (enrolment_id, sequence_step_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX enrolment_step_step ON enrolment_step (sequence_step_id);
CREATE INDEX enrolment_step_item ON enrolment_step (item_id) WHERE item_id IS NOT NULL;
CREATE INDEX enrolment_step_task ON enrolment_step (task_id) WHERE task_id IS NOT NULL;

CREATE TABLE booking_page (
  id                 INTEGER PRIMARY KEY,
  slug               TEXT NOT NULL UNIQUE,     -- /book/<slug>
  name               TEXT NOT NULL,
  user_id            INTEGER REFERENCES _user(id),     -- a person's page, or
  team_id            INTEGER REFERENCES _group(id),    -- a team's, its members taken in turn
  minutes            TEXT NOT NULL DEFAULT '[30]',  -- JSON: the lengths offered
  business_hours_id  INTEGER REFERENCES business_hours(id) ON DELETE SET NULL,   -- when it offers times; NULL: the company's
  gap_minutes        INTEGER NOT NULL DEFAULT 0,    -- kept free before and after
  notice_minutes     INTEGER NOT NULL DEFAULT 240,  -- the soonest a time is offered
  days_ahead         INTEGER NOT NULL DEFAULT 30,
  questions          TEXT NOT NULL DEFAULT '[]',    -- JSON
  meeting            TEXT NOT NULL DEFAULT 'none' CHECK (meeting IN ('none', 'meet', 'teams', 'zoom')),
  last_user_id       INTEGER REFERENCES _user(id),     -- a team's page: who took the last one
  is_active          INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  created_at         TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  CHECK ((user_id IS NULL) <> (team_id IS NULL))
) STRICT;

CREATE TABLE import_run (
  id              INTEGER PRIMARY KEY,
  kind            TEXT NOT NULL CHECK (kind IN ('bundle', 'spreadsheet', 'salesforce', 'hubspot', 'zendesk', 'sample')),
  source          TEXT NOT NULL,              -- where from, as its keys start: 'salesforce:00D5g0000012345'. A second run of the same source finds the first's records
  connection_id   INTEGER REFERENCES connection(id),
  state           TEXT NOT NULL DEFAULT 'receiving' CHECK (state IN ('receiving', 'mapping', 'ready', 'loading', 'checking', 'done', 'failed', 'undone')),
  is_dry_run      INTEGER NOT NULL DEFAULT 0 CHECK (is_dry_run IN (0, 1)),       -- everything but the writes
  has_flows_on    INTEGER NOT NULL DEFAULT 0 CHECK (has_flows_on IN (0, 1)),     -- flows and notices run for what it loads
  manifest        TEXT NOT NULL DEFAULT '{}', -- JSON: the source's objects, fields, picklists, pipelines, users, counts
  received_bytes  INTEGER NOT NULL DEFAULT 0, -- of an upload sent in pieces, which can carry on
  summary         TEXT NOT NULL DEFAULT '{}', -- JSON: the check, and its one line at the top
  error           TEXT NOT NULL DEFAULT '',
  started_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (started_at IS strftime('%Y-%m-%dT%H:%M:%SZ', started_at)),
  started_by      INTEGER REFERENCES _user(id),
  finished_at     TEXT CHECK (finished_at IS strftime('%Y-%m-%dT%H:%M:%SZ', finished_at))
) STRICT;

CREATE TABLE import_mapping (            -- how a source's objects, fields, values, stages and owners map, kept for its next run
  source      TEXT PRIMARY KEY,
  mapping     TEXT NOT NULL DEFAULT '{}',
  updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at)),
  updated_by  INTEGER REFERENCES _user(id)
) STRICT, WITHOUT ROWID;

CREATE TABLE source_owner (              -- a person or a team of the system the data came from: an owner, an author
  id          INTEGER PRIMARY KEY,
  source      TEXT NOT NULL,
  source_id   TEXT NOT NULL,
  kind        TEXT NOT NULL DEFAULT 'user' CHECK (kind IN ('user', 'team')),
  name        TEXT NOT NULL DEFAULT '',
  email       TEXT NOT NULL DEFAULT '',
  user_id     INTEGER REFERENCES _user(id),     -- the person here, once there is one
  team_id     INTEGER REFERENCES _group(id),    -- or the team
  matched_at  TEXT CHECK (matched_at IS strftime('%Y-%m-%dT%H:%M:%SZ', matched_at)),
  UNIQUE (source, source_id)
) STRICT;

CREATE TABLE pending_user (              -- a record's lookup to a person or a team who is not here yet
  record_id        INTEGER NOT NULL REFERENCES record(id) ON DELETE CASCADE,
  field_id         INTEGER NOT NULL REFERENCES _field(id) ON DELETE CASCADE,       -- owner_id, owner_team_id, created_by, or a custom lookup to a user
  source_owner_id  INTEGER NOT NULL REFERENCES source_owner(id) ON DELETE CASCADE, -- who it will be
  PRIMARY KEY (record_id, field_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX pending_user_source ON pending_user (source_owner_id, field_id);
CREATE INDEX pending_user_field  ON pending_user (field_id);

CREATE VIRTUAL TABLE search USING fts5 (
  name, body,
  content = '', contentless_delete = 1,
  tokenize = 'unicode61 remove_diacritics 2'
);
INSERT INTO search (search, rank) VALUES ('secure-delete', 1);

CREATE VIRTUAL TABLE item_search USING fts5 (
  body,
  content = '', contentless_delete = 1, detail = none,
  tokenize = 'unicode61 remove_diacritics 2'
);
INSERT INTO item_search (item_search, rank) VALUES ('secure-delete', 1);

CREATE TRIGGER record_unsearch AFTER DELETE ON record BEGIN DELETE FROM search WHERE rowid = OLD.id; END;
CREATE TRIGGER item_unsearch   AFTER DELETE ON item   BEGIN DELETE FROM item_search WHERE rowid = OLD.id; END;

-- The standard catalog.

INSERT INTO _object (id, name, table_name, kind, base_id, default_access, label, plural_label) VALUES
  (1, 'record', 'record', 'base', NULL, NULL, 'Record', 'Records'),
  (2, 'user', '_user', 'kit', NULL, NULL, 'User', 'Users'),
  (3, 'team', '_group', 'kit', NULL, NULL, 'Team', 'Teams'),
  (4, 'account', 'account', 'record', NULL, 'edit', 'Account', 'Accounts'),
  (5, 'person', 'person', 'base', NULL, NULL, 'Person', 'People'),
  (6, 'lead', 'person', 'record', 5, 'edit', 'Lead', 'Leads'),
  (7, 'contact', 'person', 'record', 5, 'parent', 'Contact', 'Contacts'),
  (8, 'opportunity', 'opportunity', 'record', NULL, 'private', 'Opportunity', 'Opportunities'),
  (9, 'opportunity_contact_role', 'opportunity_contact_role', 'detail', NULL, NULL, 'Contact Role', 'Contact Roles'),
  (10, 'product', 'product', 'record', NULL, 'read', 'Product', 'Products'),
  (11, 'price_book', 'price_book', 'record', NULL, 'read', 'Price Book', 'Price Books'),
  (12, 'price_book_entry', 'price_book_entry', 'detail', NULL, NULL, 'Price Book Entry', 'Price Book Entries'),
  (13, 'line_item', 'line_item', 'base', NULL, NULL, 'Line Item', 'Line Items'),
  (14, 'quote', 'quote', 'detail', NULL, NULL, 'Quote', 'Quotes'),
  (15, 'opportunity_line_item', 'line_item', 'detail', 13, NULL, 'Product', 'Products'),
  (16, 'quote_line_item', 'line_item', 'detail', 13, NULL, 'Quote Line Item', 'Quote Line Items'),
  (17, 'case', 'support_case', 'record', NULL, 'private', 'Case', 'Cases'),
  (18, 'task', 'task', 'record', NULL, 'edit', 'Task', 'Tasks'),
  (19, 'activity', 'item', 'talk', NULL, NULL, 'Activity', 'Activities'),
  (20, 'account_person', 'account_person', 'detail', NULL, NULL, 'Related Account', 'Related Accounts'),
  (21, 'campaign', 'campaign', 'record', NULL, 'read', 'Campaign', 'Campaigns'),
  (22, 'campaign_member', 'campaign_member', 'detail', NULL, NULL, 'Campaign Member', 'Campaign Members'),
  (23, 'event', 'event', 'record', NULL, 'edit', 'Event', 'Events'),
  (24, 'article', 'article', 'record', NULL, 'read', 'Article', 'Articles');

INSERT INTO _field (id, object_id, name, column_name, alias, only_for_id, label, type, scale, lookup_object_id, on_delete, format, next_number,
  formula, formula_type, rollup_fn, rollup_object_id, default_value, is_required, is_unique, is_tracked, is_searchable, is_name, is_read_only) VALUES
  (401, 4, 'name', 'name', NULL, NULL, 'Account Name', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1, 0, 0, 0, 1, 0),
  (402, 4, 'parent_id', 'parent_id', NULL, NULL, 'Parent Account', 'lookup', NULL, 4, 'clear', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (403, 4, 'type', 'type', NULL, NULL, 'Type', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (404, 4, 'industry', 'industry', NULL, NULL, 'Industry', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (405, 4, 'rating', 'rating', NULL, NULL, 'Rating', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (406, 4, 'source', 'source', 'AccountSource', NULL, 'Account Source', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (407, 4, 'phone', 'phone', NULL, NULL, 'Phone', 'phone', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 1, 0, 0),
  (408, 4, 'website', 'website', NULL, NULL, 'Website', 'url', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 1, 0, 0),
  (409, 4, 'employees', 'employees', 'NumberOfEmployees', NULL, 'Employees', 'number', 0, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (410, 4, 'annual_revenue', 'annual_revenue', NULL, NULL, 'Annual Revenue', 'currency', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (411, 4, 'billing_street', 'billing_street', NULL, NULL, 'Billing Street', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (412, 4, 'billing_city', 'billing_city', NULL, NULL, 'Billing City', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 1, 0, 0),
  (413, 4, 'billing_state', 'billing_state', NULL, NULL, 'Billing State', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (414, 4, 'billing_postal_code', 'billing_postal_code', NULL, NULL, 'Billing Postal Code', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (415, 4, 'billing_country', 'billing_country', NULL, NULL, 'Billing Country', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (416, 4, 'shipping_street', 'shipping_street', NULL, NULL, 'Shipping Street', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (417, 4, 'shipping_city', 'shipping_city', NULL, NULL, 'Shipping City', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (418, 4, 'shipping_state', 'shipping_state', NULL, NULL, 'Shipping State', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (419, 4, 'shipping_postal_code', 'shipping_postal_code', NULL, NULL, 'Shipping Postal Code', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (420, 4, 'shipping_country', 'shipping_country', NULL, NULL, 'Shipping Country', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (421, 4, 'description', 'description', NULL, NULL, 'Description', 'long_text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (501, 5, 'first_name', 'first_name', NULL, NULL, 'First Name', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 1, 0, 0),
  (502, 5, 'last_name', 'last_name', NULL, NULL, 'Last Name', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 1, 0, 0),
  (503, 5, 'title', 'title', NULL, NULL, 'Title', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 1, 0, 0),
  (504, 5, 'email', 'email', NULL, NULL, 'Email', 'email', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 1, 0, 0),
  (505, 5, 'phone', 'phone', NULL, NULL, 'Phone', 'phone', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 1, 0, 0),
  (506, 5, 'mobile', 'mobile', 'MobilePhone', NULL, 'Mobile', 'phone', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 1, 0, 0),
  (507, 5, 'street', 'street', 'MailingStreet', NULL, 'Street', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (508, 5, 'city', 'city', 'MailingCity', NULL, 'City', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (509, 5, 'state', 'state', 'MailingState', NULL, 'State', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (510, 5, 'postal_code', 'postal_code', 'MailingPostalCode', NULL, 'Postal Code', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (511, 5, 'country', 'country', 'MailingCountry', NULL, 'Country', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (512, 5, 'source', 'source', 'LeadSource', NULL, 'Lead Source', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (513, 5, 'description', 'description', NULL, NULL, 'Description', 'long_text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (514, 5, 'has_opted_out_of_email', 'has_opted_out_of_email', NULL, NULL, 'Email Opt Out', 'checkbox', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, '0', 0, 0, 0, 0, 0, 0),
  (515, 5, 'is_do_not_call', 'is_do_not_call', 'DoNotCall', NULL, 'Do Not Call', 'checkbox', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, '0', 0, 0, 0, 0, 0, 0),
  (516, 5, 'email_bounced_at', 'email_bounced_at', 'EmailBouncedDate', NULL, 'Email Bounced', 'datetime', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (517, 5, 'score', 'score', NULL, NULL, 'Score', 'number', 0, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (518, 5, 'converted_at', 'converted_at', NULL, NULL, 'Converted', 'datetime', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (519, 5, 'converted_opportunity_id', 'converted_opportunity_id', NULL, NULL, 'Converted Opportunity', 'lookup', NULL, 8, 'clear', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (520, 5, 'company', 'company', NULL, 6, 'Company', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 1, 0, 0),
  (521, 5, 'status', 'status', NULL, 6, 'Lead Status', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 1, 0, 0, 0),
  (522, 5, 'rating', 'rating', NULL, 6, 'Rating', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (523, 5, 'industry', 'industry', NULL, 6, 'Industry', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (524, 5, 'website', 'website', NULL, 6, 'Website', 'url', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (525, 5, 'employees', 'employees', 'NumberOfEmployees', 6, 'Employees', 'number', 0, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (526, 5, 'annual_revenue', 'annual_revenue', NULL, 6, 'Annual Revenue', 'currency', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (527, 5, 'contact_id', 'contact_id', 'ConvertedContactId', 6, 'Contact', 'lookup', NULL, 7, 'clear', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (528, 5, 'account_id', 'account_id', NULL, 7, 'Account', 'lookup', NULL, 4, 'cascade', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (529, 5, 'reports_to_id', 'reports_to_id', NULL, 7, 'Reports To', 'lookup', NULL, 7, 'clear', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (530, 5, 'department', 'department', NULL, 7, 'Department', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (531, 5, 'birth_date', 'birth_date', NULL, 7, 'Birth Date', 'date', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (2001, 20, 'account_id', 'account_id', NULL, NULL, 'Account', 'lookup', NULL, 4, 'cascade', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1, 0, 0, 0, 0, 0),
  (2002, 20, 'person_id', 'person_id', NULL, NULL, 'Contact', 'lookup', NULL, 7, 'cascade', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1, 0, 0, 0, 0, 0),
  (2003, 20, 'roles', 'roles', NULL, NULL, 'Roles', 'multi_picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (2004, 20, 'is_active', 'is_active', NULL, NULL, 'Active', 'checkbox', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, '1', 0, 0, 0, 0, 0, 0),
  (2005, 20, 'start_date', 'start_date', NULL, NULL, 'Start Date', 'date', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (2006, 20, 'end_date', 'end_date', NULL, NULL, 'End Date', 'date', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (801, 8, 'name', 'name', NULL, NULL, 'Opportunity Name', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1, 0, 0, 0, 1, 0),
  (802, 8, 'account_id', 'account_id', NULL, NULL, 'Account', 'lookup', NULL, 4, 'cascade', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (803, 8, 'stage_id', 'stage_id', 'StageName', NULL, 'Stage', 'stage', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 1, 0, 0, 0),
  (804, 8, 'amount', 'amount', NULL, NULL, 'Amount', 'rollup', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 'sum', 15, NULL, 0, 0, 1, 0, 0, 1),
  (805, 8, 'has_manual_amount', 'has_manual_amount', NULL, NULL, 'Manual Amount', 'checkbox', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, '0', 0, 0, 0, 0, 0, 0),
  (806, 8, 'close_date', 'close_date', NULL, NULL, 'Close Date', 'date', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1, 0, 1, 0, 0, 0),
  (807, 8, 'probability', 'probability', NULL, NULL, 'Probability', 'percent', 0, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (808, 8, 'forecast_category', 'forecast_category', 'ForecastCategoryName', NULL, 'Forecast Category', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (809, 8, 'next_step', 'next_step', NULL, NULL, 'Next Step', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 1, 0, 0),
  (810, 8, 'type', 'type', NULL, NULL, 'Type', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (811, 8, 'source', 'source', 'LeadSource', NULL, 'Lead Source', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (812, 8, 'campaign_id', 'campaign_id', NULL, NULL, 'Campaign', 'lookup', NULL, 21, 'clear', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (813, 8, 'price_book_id', 'price_book_id', 'Pricebook2Id', NULL, 'Price Book', 'lookup', NULL, 11, 'clear', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (814, 8, 'closed_reason', 'closed_reason', NULL, NULL, 'Closed Reason', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (815, 8, 'closed_at', 'closed_at', NULL, NULL, 'Closed', 'datetime', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (816, 8, 'description', 'description', NULL, NULL, 'Description', 'long_text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (901, 9, 'opportunity_id', 'opportunity_id', NULL, NULL, 'Opportunity', 'lookup', NULL, 8, 'cascade', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1, 0, 0, 0, 0, 0),
  (902, 9, 'contact_id', 'contact_id', NULL, NULL, 'Contact', 'lookup', NULL, 7, 'cascade', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1, 0, 0, 0, 0, 0),
  (903, 9, 'role', 'role', NULL, NULL, 'Role', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (904, 9, 'is_primary', 'is_primary', NULL, NULL, 'Primary', 'checkbox', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, '0', 0, 0, 0, 0, 0, 0),
  (1001, 10, 'name', 'name', NULL, NULL, 'Product Name', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1, 0, 0, 0, 1, 0),
  (1002, 10, 'code', 'code', 'ProductCode', NULL, 'Product Code', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 1, 0, 0),
  (1003, 10, 'family', 'family', NULL, NULL, 'Product Family', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1004, 10, 'unit', 'unit', 'QuantityUnitOfMeasure', NULL, 'Unit', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1005, 10, 'description', 'description', NULL, NULL, 'Description', 'long_text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1006, 10, 'is_active', 'is_active', NULL, NULL, 'Active', 'checkbox', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, '1', 0, 0, 0, 0, 0, 0),
  (1101, 11, 'name', 'name', NULL, NULL, 'Price Book Name', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1, 0, 0, 0, 1, 0),
  (1102, 11, 'description', 'description', NULL, NULL, 'Description', 'long_text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1103, 11, 'is_active', 'is_active', NULL, NULL, 'Active', 'checkbox', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, '1', 0, 0, 0, 0, 0, 0),
  (1104, 11, 'is_standard', 'is_standard', NULL, NULL, 'Standard', 'checkbox', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, '0', 0, 0, 0, 0, 0, 1),
  (1201, 12, 'price_book_id', 'price_book_id', 'Pricebook2Id', NULL, 'Price Book', 'lookup', NULL, 11, 'cascade', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1, 0, 0, 0, 0, 0),
  (1202, 12, 'product_id', 'product_id', 'Product2Id', NULL, 'Product', 'lookup', NULL, 10, 'cascade', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1, 0, 0, 0, 0, 0),
  (1203, 12, 'unit_price', 'unit_price', NULL, NULL, 'List Price', 'currency', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1, 0, 0, 0, 0, 0),
  (1204, 12, 'is_active', 'is_active', NULL, NULL, 'Active', 'checkbox', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, '1', 0, 0, 0, 0, 0, 0),
  (1301, 13, 'opportunity_id', 'opportunity_id', NULL, NULL, 'Opportunity', 'lookup', NULL, 8, 'cascade', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1, 0, 0, 0, 0, 0),
  (1302, 13, 'quote_id', 'quote_id', NULL, 16, 'Quote', 'lookup', NULL, 14, 'cascade', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1303, 13, 'product_id', 'product_id', 'Product2Id', NULL, 'Product', 'lookup', NULL, 10, 'clear', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1304, 13, 'name', 'name', NULL, NULL, 'Name', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1, 0, 0, 0, 1, 0),
  (1305, 13, 'description', 'description', NULL, NULL, 'Description', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1306, 13, 'quantity', 'quantity', NULL, NULL, 'Quantity', 'number', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1307, 13, 'list_price', 'list_price', NULL, NULL, 'List Price', 'currency', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (1308, 13, 'unit_price', 'unit_price', NULL, NULL, 'Sales Price', 'currency', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1309, 13, 'discount_percent', 'discount_percent', 'Discount', NULL, 'Discount', 'percent', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1310, 13, 'subtotal', 'subtotal', NULL, NULL, 'Subtotal', 'currency', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (1311, 13, 'total', 'total', 'TotalPrice', NULL, 'Total', 'currency', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (1312, 13, 'service_date', 'service_date', NULL, NULL, 'Service Date', 'date', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1313, 13, 'position', 'position', 'SortOrder', NULL, 'Position', 'number', 0, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1401, 14, 'number', 'number', 'QuoteNumber', NULL, 'Quote Number', 'auto_number', NULL, NULL, NULL, 'Q-{00000}', 1, NULL, NULL, NULL, NULL, NULL, 0, 1, 0, 1, 0, 1),
  (1402, 14, 'name', 'name', NULL, NULL, 'Quote Name', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1, 0, 0, 1, 1, 0),
  (1403, 14, 'opportunity_id', 'opportunity_id', NULL, NULL, 'Opportunity', 'lookup', NULL, 8, 'cascade', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1, 0, 0, 0, 0, 0),
  (1404, 14, 'contact_id', 'contact_id', NULL, NULL, 'Contact', 'lookup', NULL, 7, 'clear', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1405, 14, 'status', 'status', NULL, NULL, 'Status', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 'Draft', 0, 0, 0, 0, 0, 0),
  (1406, 14, 'expiration_date', 'expiration_date', NULL, NULL, 'Expiration Date', 'date', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1407, 14, 'subtotal', 'subtotal', NULL, NULL, 'Subtotal', 'rollup', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 'sum', 16, NULL, 0, 0, 0, 0, 0, 1),
  (1408, 14, 'total', 'total', 'TotalPrice', NULL, 'Total', 'rollup', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 'sum', 16, NULL, 0, 0, 0, 0, 0, 1),
  (1409, 14, 'tax', 'tax', NULL, NULL, 'Tax', 'currency', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1410, 14, 'shipping', 'shipping', 'ShippingHandling', NULL, 'Shipping', 'currency', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1411, 14, 'terms', 'terms', NULL, NULL, 'Terms', 'long_text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1412, 14, 'description', 'description', NULL, NULL, 'Description', 'long_text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1413, 14, 'email', 'email', NULL, NULL, 'Email', 'email', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1414, 14, 'phone', 'phone', NULL, NULL, 'Phone', 'phone', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1415, 14, 'billing_name', 'billing_name', NULL, NULL, 'Billing Name', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1416, 14, 'billing_street', 'billing_street', NULL, NULL, 'Billing Street', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1417, 14, 'billing_city', 'billing_city', NULL, NULL, 'Billing City', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1418, 14, 'billing_state', 'billing_state', NULL, NULL, 'Billing State', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1419, 14, 'billing_postal_code', 'billing_postal_code', NULL, NULL, 'Billing Postal Code', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1420, 14, 'billing_country', 'billing_country', NULL, NULL, 'Billing Country', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1421, 14, 'shipping_name', 'shipping_name', NULL, NULL, 'Shipping Name', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1422, 14, 'shipping_street', 'shipping_street', NULL, NULL, 'Shipping Street', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1423, 14, 'shipping_city', 'shipping_city', NULL, NULL, 'Shipping City', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1424, 14, 'shipping_state', 'shipping_state', NULL, NULL, 'Shipping State', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1425, 14, 'shipping_postal_code', 'shipping_postal_code', NULL, NULL, 'Shipping Postal Code', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1426, 14, 'shipping_country', 'shipping_country', NULL, NULL, 'Shipping Country', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (2101, 21, 'name', 'name', NULL, NULL, 'Campaign Name', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1, 0, 0, 0, 1, 0),
  (2102, 21, 'parent_id', 'parent_id', NULL, NULL, 'Parent Campaign', 'lookup', NULL, 21, 'clear', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (2103, 21, 'type', 'type', NULL, NULL, 'Type', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (2104, 21, 'status', 'status', NULL, NULL, 'Status', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (2105, 21, 'is_active', 'is_active', NULL, NULL, 'Active', 'checkbox', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, '1', 0, 0, 0, 0, 0, 0),
  (2106, 21, 'start_date', 'start_date', NULL, NULL, 'Start Date', 'date', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (2107, 21, 'end_date', 'end_date', NULL, NULL, 'End Date', 'date', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (2108, 21, 'budgeted_cost', 'budgeted_cost', NULL, NULL, 'Budgeted Cost', 'currency', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (2109, 21, 'actual_cost', 'actual_cost', NULL, NULL, 'Actual Cost', 'currency', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (2110, 21, 'expected_revenue', 'expected_revenue', NULL, NULL, 'Expected Revenue', 'currency', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (2111, 21, 'description', 'description', NULL, NULL, 'Description', 'long_text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (2201, 22, 'campaign_id', 'campaign_id', NULL, NULL, 'Campaign', 'lookup', NULL, 21, 'cascade', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1, 0, 0, 0, 0, 0),
  (2202, 22, 'person_id', 'person_id', NULL, NULL, 'Lead or Contact', 'lookup', NULL, 5, 'cascade', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1, 0, 0, 0, 0, 0),
  (2203, 22, 'status', 'status', NULL, NULL, 'Status', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1, 0, 0, 0, 0, 0),
  (2204, 22, 'responded_at', 'responded_at', NULL, NULL, 'Responded', 'datetime', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (1801, 18, 'subject', 'subject', NULL, NULL, 'Subject', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1, 0, 0, 0, 1, 0),
  (1802, 18, 'type', 'type', NULL, NULL, 'Type', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1803, 18, 'due_date', 'due_date', 'ActivityDate', NULL, 'Due Date', 'date', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1804, 18, 'status', 'status', NULL, NULL, 'Status', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 'Not Started', 0, 0, 1, 0, 0, 0),
  (1805, 18, 'priority', 'priority', NULL, NULL, 'Priority', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 'Normal', 0, 0, 0, 0, 0, 0),
  (1806, 18, 'who_id', 'who_id', NULL, NULL, 'Name', 'lookup', NULL, 5, 'clear', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1807, 18, 'what_id', 'what_id', NULL, NULL, 'Related To', 'lookup', NULL, 1, 'clear', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1808, 18, 'account_id', 'account_id', NULL, NULL, 'Account', 'lookup', NULL, 4, 'clear', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (1809, 18, 'description', 'description', NULL, NULL, 'Description', 'long_text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1810, 18, 'reminder_at', 'reminder_at', 'ReminderDateTime', NULL, 'Reminder', 'datetime', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1811, 18, 'recurrence', 'recurrence', NULL, NULL, 'Recurrence', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1812, 18, 'completed_at', 'completed_at', 'CompletedDateTime', NULL, 'Completed', 'datetime', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (2301, 23, 'subject', 'subject', NULL, NULL, 'Subject', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1, 0, 0, 0, 1, 0),
  (2302, 23, 'type', 'type', NULL, NULL, 'Type', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (2303, 23, 'start_at', 'start_at', 'StartDateTime', NULL, 'Start', 'datetime', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1, 0, 0, 0, 0, 0),
  (2304, 23, 'end_at', 'end_at', 'EndDateTime', NULL, 'End', 'datetime', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1, 0, 0, 0, 0, 0),
  (2305, 23, 'is_all_day', 'is_all_day', 'IsAllDayEvent', NULL, 'All-Day Event', 'checkbox', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, '0', 0, 0, 0, 0, 0, 0),
  (2306, 23, 'location', 'location', NULL, NULL, 'Location', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 1, 0, 0),
  (2307, 23, 'meeting_url', 'meeting_url', NULL, NULL, 'Meeting URL', 'url', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (2308, 23, 'who_id', 'who_id', NULL, NULL, 'Name', 'lookup', NULL, 5, 'clear', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (2309, 23, 'what_id', 'what_id', NULL, NULL, 'Related To', 'lookup', NULL, 1, 'clear', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (2310, 23, 'account_id', 'account_id', NULL, NULL, 'Account', 'lookup', NULL, 4, 'clear', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (2311, 23, 'show_as', 'show_as', NULL, NULL, 'Show As', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 'busy', 0, 0, 0, 0, 0, 0),
  (2312, 23, 'is_private', 'is_private', NULL, NULL, 'Private', 'checkbox', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, '0', 0, 0, 0, 0, 0, 0),
  (2313, 23, 'description', 'description', NULL, NULL, 'Description', 'long_text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1701, 17, 'number', 'number', 'CaseNumber', NULL, 'Case Number', 'auto_number', NULL, NULL, NULL, '{00000000}', 1, NULL, NULL, NULL, NULL, NULL, 0, 1, 0, 0, 1, 1),
  (1702, 17, 'subject', 'subject', NULL, NULL, 'Subject', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 1, 0, 0),
  (1703, 17, 'description', 'description', NULL, NULL, 'Description', 'long_text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1704, 17, 'stage_id', 'stage_id', 'Status', NULL, 'Status', 'stage', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 1, 0, 0, 0),
  (1705, 17, 'priority', 'priority', NULL, NULL, 'Priority', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 1, 0, 0, 0),
  (1706, 17, 'type', 'type', NULL, NULL, 'Type', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1707, 17, 'origin', 'origin', NULL, NULL, 'Origin', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1708, 17, 'reason', 'reason', NULL, NULL, 'Reason', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1709, 17, 'contact_id', 'contact_id', NULL, NULL, 'Contact', 'lookup', NULL, 7, 'clear', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1710, 17, 'account_id', 'account_id', NULL, NULL, 'Account', 'lookup', NULL, 4, 'restrict', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1711, 17, 'parent_id', 'parent_id', NULL, NULL, 'Parent Case', 'lookup', NULL, 17, 'clear', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (1712, 17, 'merged_into_id', 'merged_into_id', NULL, NULL, 'Merged Into', 'lookup', NULL, 17, 'clear', NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (1713, 17, 'sla_due_at', 'sla_due_at', NULL, NULL, 'SLA Due', 'datetime', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (1714, 17, 'customer_replied_at', 'customer_replied_at', NULL, NULL, 'Customer Replied', 'datetime', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (1715, 17, 'agent_replied_at', 'agent_replied_at', NULL, NULL, 'Agent Replied', 'datetime', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (1716, 17, 'first_replied_at', 'first_replied_at', NULL, NULL, 'First Replied', 'datetime', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (1717, 17, 'solved_at', 'solved_at', 'ClosedDate', NULL, 'Solved', 'datetime', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (1718, 17, 'closed_at', 'closed_at', NULL, NULL, 'Closed', 'datetime', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (1719, 17, 'satisfaction', 'satisfaction', NULL, NULL, 'Satisfaction', 'number', 0, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (2401, 24, 'title', 'title', NULL, NULL, 'Title', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1, 0, 0, 0, 1, 0),
  (2402, 24, 'slug', 'slug', NULL, NULL, 'Slug', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 1, 1, 0, 0, 0, 0),
  (2403, 24, 'category', 'category', NULL, NULL, 'Category', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 0),
  (2404, 24, 'body', 'body', NULL, NULL, 'Body', 'rich_text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 1, 0, 0),
  (2405, 24, 'visibility', 'visibility', NULL, NULL, 'Visibility', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 'internal', 0, 0, 0, 0, 0, 0),
  (2406, 24, 'published_at', 'published_at', NULL, NULL, 'Published', 'datetime', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (2407, 24, 'helpful', 'helpful', NULL, NULL, 'Helpful', 'number', 0, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (2408, 24, 'unhelpful', 'unhelpful', NULL, NULL, 'Not Helpful', 'number', 0, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (101, 1, 'owner_id', 'owner_id', NULL, NULL, 'Owner', 'lookup', NULL, 2, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 1, 0, 0, 0),
  (102, 1, 'owner_team_id', 'owner_team_id', NULL, NULL, 'Team', 'lookup', NULL, 3, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 1, 0, 0, 0),
  (103, 1, 'created_at', 'created_at', 'CreatedDate', NULL, 'Created', 'datetime', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (104, 1, 'created_by', 'created_by', 'CreatedById', NULL, 'Created By', 'lookup', NULL, 2, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (105, 1, 'updated_at', 'updated_at', 'LastModifiedDate', NULL, 'Last Modified', 'datetime', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (106, 1, 'updated_by', 'updated_by', 'LastModifiedById', NULL, 'Last Modified By', 'lookup', NULL, 2, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (107, 1, 'last_activity_at', 'last_activity_at', NULL, NULL, 'Last Activity', 'datetime', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (108, 1, 'last_activity_date', NULL, NULL, NULL, 'Last Activity Date', 'formula', NULL, NULL, NULL, NULL, NULL, 'DATEVALUE(last_activity_at)', 'date', NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (201, 2, 'name', 'name', NULL, NULL, 'Name', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 1, 1),
  (202, 2, 'email', 'email', NULL, NULL, 'Email', 'email', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (301, 3, 'name', 'name', NULL, NULL, 'Name', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 1, 1),
  (1901, 19, 'kind', 'kind', 'Type', NULL, 'Type', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (1902, 19, 'direction', 'direction', NULL, NULL, 'Direction', 'picklist', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (1903, 19, 'occurred_at', 'occurred_at', NULL, NULL, 'Date', 'datetime', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (1904, 19, 'subject', 'subject', NULL, NULL, 'Subject', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 1, 1),
  (1905, 19, 'duration_seconds', 'duration_seconds', 'CallDurationInSeconds', NULL, 'Duration', 'number', 0, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (1906, 19, 'outcome', 'outcome', 'CallDisposition', NULL, 'Outcome', 'text', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (1907, 19, 'created_by', 'created_by', NULL, NULL, 'Created By', 'lookup', NULL, 2, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (532, 5, 'name', NULL, NULL, NULL, 'Name', 'formula', NULL, NULL, NULL, NULL, NULL, 'IF(ISBLANK(last_name), BLANKVALUE(first_name, email), IF(ISBLANK(first_name), last_name, first_name & " " & last_name))', 'text', NULL, NULL, NULL, 0, 0, 0, 0, 1, 1),
  (533, 5, 'is_converted', NULL, NULL, NULL, 'Converted', 'formula', NULL, NULL, NULL, NULL, NULL, 'NOT(ISBLANK(converted_at))', 'checkbox', NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (534, 5, 'converted_date', NULL, NULL, NULL, 'Converted Date', 'formula', NULL, NULL, NULL, NULL, NULL, 'DATEVALUE(converted_at)', 'date', NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (817, 8, 'is_closed', NULL, NULL, NULL, 'Closed', 'formula', NULL, NULL, NULL, NULL, NULL, 'Stage.Category <> "open"', 'checkbox', NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (818, 8, 'is_won', NULL, NULL, NULL, 'Won', 'formula', NULL, NULL, NULL, NULL, NULL, 'Stage.Category = "won"', 'checkbox', NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (819, 8, 'expected_revenue', NULL, NULL, NULL, 'Expected Revenue', 'formula', NULL, NULL, NULL, NULL, NULL, 'Amount * Probability', 'currency', NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (1427, 14, 'discount', NULL, NULL, NULL, 'Discount', 'formula', NULL, NULL, NULL, NULL, NULL, 'subtotal - total', 'currency', NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (1428, 14, 'grand_total', NULL, NULL, NULL, 'Grand Total', 'formula', NULL, NULL, NULL, NULL, NULL, 'total + tax + shipping', 'currency', NULL, NULL, NULL, 0, 0, 0, 0, 0, 1),
  (1720, 17, 'is_closed', NULL, NULL, NULL, 'Closed', 'formula', NULL, NULL, NULL, NULL, NULL, 'OR(Stage.Category = "solved", Stage.Category = "closed")', 'checkbox', NULL, NULL, NULL, 0, 0, 0, 0, 0, 1);

UPDATE _field SET values_field_id = 512 WHERE id = 406;
UPDATE _field SET converts_to_id = 811 WHERE id = 512;
UPDATE _field SET converts_to_id = 401 WHERE id = 520;
UPDATE _field SET values_field_id = 404 WHERE id = 523;
UPDATE _field SET converts_to_id = 404 WHERE id = 523;
UPDATE _field SET converts_to_id = 408 WHERE id = 524;
UPDATE _field SET converts_to_id = 409 WHERE id = 525;
UPDATE _field SET converts_to_id = 410 WHERE id = 526;
UPDATE _field SET rollup_lookup_id = 1301, rollup_field_id = 1311 WHERE id = 804;
UPDATE _field SET values_field_id = 512 WHERE id = 811;
UPDATE _field SET rollup_lookup_id = 1302, rollup_field_id = 1310 WHERE id = 1407;
UPDATE _field SET rollup_lookup_id = 1302, rollup_field_id = 1311 WHERE id = 1408;
UPDATE _object SET parent_field_id = 528 WHERE id = 7;
UPDATE _object SET parent_field_id = 901 WHERE id = 9;
UPDATE _object SET parent_field_id = 1201 WHERE id = 12;
UPDATE _object SET parent_field_id = 1403 WHERE id = 14;
UPDATE _object SET parent_field_id = 1301 WHERE id = 15;
UPDATE _object SET parent_field_id = 1302 WHERE id = 16;
UPDATE _object SET parent_field_id = 2001 WHERE id = 20;
UPDATE _object SET parent_field_id = 2201 WHERE id = 22;

INSERT INTO _picklist_value (field_id, value, label, position, meaning, is_default) VALUES
  (403, 'Prospect', 'Prospect', 1, NULL, 0),
  (403, 'Customer', 'Customer', 2, NULL, 0),
  (403, 'Partner', 'Partner', 3, NULL, 0),
  (403, 'Reseller', 'Reseller', 4, NULL, 0),
  (403, 'Other', 'Other', 5, NULL, 0),
  (404, 'Agriculture', 'Agriculture', 1, NULL, 0),
  (404, 'Banking', 'Banking', 2, NULL, 0),
  (404, 'Construction', 'Construction', 3, NULL, 0),
  (404, 'Consulting', 'Consulting', 4, NULL, 0),
  (404, 'Education', 'Education', 5, NULL, 0),
  (404, 'Energy', 'Energy', 6, NULL, 0),
  (404, 'Finance', 'Finance', 7, NULL, 0),
  (404, 'Government', 'Government', 8, NULL, 0),
  (404, 'Healthcare', 'Healthcare', 9, NULL, 0),
  (404, 'Hospitality', 'Hospitality', 10, NULL, 0),
  (404, 'Insurance', 'Insurance', 11, NULL, 0),
  (404, 'Manufacturing', 'Manufacturing', 12, NULL, 0),
  (404, 'Media', 'Media', 13, NULL, 0),
  (404, 'Not For Profit', 'Not For Profit', 14, NULL, 0),
  (404, 'Retail', 'Retail', 15, NULL, 0),
  (404, 'Technology', 'Technology', 16, NULL, 0),
  (404, 'Telecommunications', 'Telecommunications', 17, NULL, 0),
  (404, 'Transportation', 'Transportation', 18, NULL, 0),
  (404, 'Utilities', 'Utilities', 19, NULL, 0),
  (404, 'Other', 'Other', 20, NULL, 0),
  (405, 'Hot', 'Hot', 1, NULL, 0),
  (405, 'Warm', 'Warm', 2, NULL, 0),
  (405, 'Cold', 'Cold', 3, NULL, 0),
  (512, 'Web', 'Web', 1, NULL, 0),
  (512, 'Phone Inquiry', 'Phone Inquiry', 2, NULL, 0),
  (512, 'Partner Referral', 'Partner Referral', 3, NULL, 0),
  (512, 'Purchased List', 'Purchased List', 4, NULL, 0),
  (512, 'Other', 'Other', 5, NULL, 0),
  (521, 'New', 'New', 1, NULL, 1),
  (521, 'Working', 'Working', 2, NULL, 0),
  (521, 'Nurturing', 'Nurturing', 3, NULL, 0),
  (521, 'Unqualified', 'Unqualified', 4, NULL, 0),
  (521, 'Qualified', 'Qualified', 5, 'converted', 0),
  (522, 'Hot', 'Hot', 1, NULL, 0),
  (522, 'Warm', 'Warm', 2, NULL, 0),
  (522, 'Cold', 'Cold', 3, NULL, 0),
  (2003, 'Decision Maker', 'Decision Maker', 1, NULL, 0),
  (2003, 'Influencer', 'Influencer', 2, NULL, 0),
  (2003, 'Economic Buyer', 'Economic Buyer', 3, NULL, 0),
  (2003, 'Business User', 'Business User', 4, NULL, 0),
  (2003, 'Technical Buyer', 'Technical Buyer', 5, NULL, 0),
  (2003, 'Other', 'Other', 6, NULL, 0),
  (808, 'omitted', 'Omitted', 1, NULL, 0),
  (808, 'pipeline', 'Pipeline', 2, NULL, 0),
  (808, 'best_case', 'Best Case', 3, NULL, 0),
  (808, 'commit', 'Commit', 4, NULL, 0),
  (808, 'closed', 'Closed', 5, NULL, 0),
  (810, 'New Business', 'New Business', 1, NULL, 0),
  (810, 'Existing Business', 'Existing Business', 2, NULL, 0),
  (814, 'Price', 'Price', 1, NULL, 0),
  (814, 'Product Fit', 'Product Fit', 2, NULL, 0),
  (814, 'Timing', 'Timing', 3, NULL, 0),
  (814, 'Competitor', 'Competitor', 4, NULL, 0),
  (814, 'No Decision', 'No Decision', 5, NULL, 0),
  (814, 'Other', 'Other', 6, NULL, 0),
  (903, 'Decision Maker', 'Decision Maker', 1, NULL, 0),
  (903, 'Economic Buyer', 'Economic Buyer', 2, NULL, 0),
  (903, 'Evaluator', 'Evaluator', 3, NULL, 0),
  (903, 'Influencer', 'Influencer', 4, NULL, 0),
  (903, 'Executive Sponsor', 'Executive Sponsor', 5, NULL, 0),
  (903, 'Business User', 'Business User', 6, NULL, 0),
  (903, 'Technical Buyer', 'Technical Buyer', 7, NULL, 0),
  (903, 'Other', 'Other', 8, NULL, 0),
  (1004, 'Each', 'Each', 1, NULL, 0),
  (1004, 'Hour', 'Hour', 2, NULL, 0),
  (1004, 'Day', 'Day', 3, NULL, 0),
  (1004, 'Month', 'Month', 4, NULL, 0),
  (1004, 'Year', 'Year', 5, NULL, 0),
  (1405, 'Draft', 'Draft', 1, NULL, 1),
  (1405, 'Needs Review', 'Needs Review', 2, NULL, 0),
  (1405, 'In Review', 'In Review', 3, NULL, 0),
  (1405, 'Approved', 'Approved', 4, NULL, 0),
  (1405, 'Rejected', 'Rejected', 5, NULL, 0),
  (1405, 'Presented', 'Presented', 6, NULL, 0),
  (1405, 'Accepted', 'Accepted', 7, NULL, 0),
  (1405, 'Denied', 'Denied', 8, NULL, 0),
  (2103, 'Email', 'Email', 1, NULL, 0),
  (2103, 'Webinar', 'Webinar', 2, NULL, 0),
  (2103, 'Conference', 'Conference', 3, NULL, 0),
  (2103, 'Advertisement', 'Advertisement', 4, NULL, 0),
  (2103, 'Referral Program', 'Referral Program', 5, NULL, 0),
  (2103, 'Other', 'Other', 6, NULL, 0),
  (2104, 'Planned', 'Planned', 1, NULL, 0),
  (2104, 'In Progress', 'In Progress', 2, NULL, 0),
  (2104, 'Completed', 'Completed', 3, NULL, 0),
  (2104, 'Aborted', 'Aborted', 4, NULL, 0),
  (1802, 'Call', 'Call', 1, NULL, 0),
  (1802, 'Email', 'Email', 2, NULL, 0),
  (1802, 'Meeting', 'Meeting', 3, NULL, 0),
  (1802, 'Other', 'Other', 4, NULL, 0),
  (1804, 'Not Started', 'Not Started', 1, NULL, 1),
  (1804, 'In Progress', 'In Progress', 2, NULL, 0),
  (1804, 'Waiting', 'Waiting', 3, NULL, 0),
  (1804, 'Deferred', 'Deferred', 4, NULL, 0),
  (1804, 'Completed', 'Completed', 5, 'closed', 0),
  (1805, 'High', 'High', 1, NULL, 0),
  (1805, 'Normal', 'Normal', 2, NULL, 1),
  (1805, 'Low', 'Low', 3, NULL, 0),
  (1811, 'daily', 'Daily', 1, NULL, 0),
  (1811, 'weekly', 'Weekly', 2, NULL, 0),
  (1811, 'monthly', 'Monthly', 3, NULL, 0),
  (1811, 'yearly', 'Yearly', 4, NULL, 0),
  (2302, 'Call', 'Call', 1, NULL, 0),
  (2302, 'Email', 'Email', 2, NULL, 0),
  (2302, 'Meeting', 'Meeting', 3, NULL, 0),
  (2302, 'Other', 'Other', 4, NULL, 0),
  (2311, 'busy', 'Busy', 1, NULL, 1),
  (2311, 'free', 'Free', 2, NULL, 0),
  (1705, 'Low', 'Low', 1, NULL, 0),
  (1705, 'Normal', 'Normal', 2, NULL, 1),
  (1705, 'High', 'High', 3, NULL, 0),
  (1705, 'Urgent', 'Urgent', 4, NULL, 0),
  (1706, 'Question', 'Question', 1, NULL, 0),
  (1706, 'Problem', 'Problem', 2, NULL, 0),
  (1706, 'Incident', 'Incident', 3, NULL, 0),
  (1706, 'Task', 'Task', 4, NULL, 0),
  (1707, 'Email', 'Email', 1, NULL, 0),
  (1707, 'Web', 'Web', 2, NULL, 0),
  (1707, 'Phone', 'Phone', 3, NULL, 0),
  (1707, 'Chat', 'Chat', 4, NULL, 0),
  (1708, 'Installation', 'Installation', 1, NULL, 0),
  (1708, 'Performance', 'Performance', 2, NULL, 0),
  (1708, 'Breakdown', 'Breakdown', 3, NULL, 0),
  (1708, 'Feedback', 'Feedback', 4, NULL, 0),
  (1708, 'Other', 'Other', 5, NULL, 0),
  (2405, 'internal', 'Internal', 1, NULL, 1),
  (2405, 'public', 'Public', 2, NULL, 0),
  (1901, 'email', 'Email', 1, NULL, 0),
  (1901, 'note', 'Note', 2, NULL, 0),
  (1901, 'call', 'Call', 3, NULL, 0),
  (1901, 'meeting', 'Meeting', 4, NULL, 0),
  (1901, 'chat', 'Chat', 5, NULL, 0),
  (1901, 'sms', 'SMS', 6, NULL, 0),
  (1901, 'form', 'Form', 7, NULL, 0),
  (1902, 'in', 'Inbound', 1, NULL, 0),
  (1902, 'out', 'Outbound', 2, NULL, 0);

INSERT INTO _section (id, object_id, label, position) VALUES
  (1, 4, 'Details', 1),
  (2, 4, 'Address', 2),
  (3, 4, 'Description', 3),
  (4, 4, 'System', 4),
  (5, 6, 'Details', 1),
  (6, 6, 'Address', 2),
  (7, 6, 'Description', 3),
  (8, 6, 'System', 4),
  (9, 7, 'Details', 1),
  (10, 7, 'Address', 2),
  (11, 7, 'Description', 3),
  (12, 7, 'System', 4),
  (13, 8, 'Details', 1),
  (14, 8, 'Description', 3),
  (15, 8, 'System', 4),
  (16, 9, 'Details', 1),
  (17, 9, 'System', 4),
  (18, 10, 'Details', 1),
  (19, 10, 'Description', 3),
  (20, 10, 'System', 4),
  (21, 11, 'Details', 1),
  (22, 11, 'Description', 3),
  (23, 11, 'System', 4),
  (24, 12, 'Details', 1),
  (25, 12, 'System', 4),
  (26, 14, 'Details', 1),
  (27, 14, 'Address', 2),
  (28, 14, 'Description', 3),
  (29, 14, 'System', 4),
  (30, 15, 'Details', 1),
  (31, 15, 'System', 4),
  (32, 16, 'Details', 1),
  (33, 16, 'System', 4),
  (34, 17, 'Details', 1),
  (35, 17, 'Description', 3),
  (36, 17, 'System', 4),
  (37, 18, 'Details', 1),
  (38, 18, 'Description', 3),
  (39, 18, 'System', 4),
  (40, 20, 'Details', 1),
  (41, 20, 'System', 4),
  (42, 21, 'Details', 1),
  (43, 21, 'Description', 3),
  (44, 21, 'System', 4),
  (45, 22, 'Details', 1),
  (46, 22, 'System', 4),
  (47, 23, 'Details', 1),
  (48, 23, 'Description', 3),
  (49, 23, 'System', 4),
  (50, 24, 'Details', 1),
  (51, 24, 'Description', 3),
  (52, 24, 'System', 4);

INSERT INTO _section_field (section_id, field_id, position) VALUES
  (1, 401, 1), (1, 402, 2), (1, 403, 3), (1, 404, 4), (1, 405, 5), (1, 406, 6), (1, 407, 7), (1, 408, 8),
  (1, 409, 9), (1, 410, 10), (1, 101, 11), (1, 102, 12), (2, 411, 1), (2, 412, 2), (2, 413, 3), (2, 414, 4),
  (2, 415, 5), (2, 416, 6), (2, 417, 7), (2, 418, 8), (2, 419, 9), (2, 420, 10), (3, 421, 1), (4, 103, 1),
  (4, 104, 2), (4, 105, 3), (4, 106, 4), (5, 501, 1), (5, 502, 2), (5, 503, 3), (5, 504, 4), (5, 505, 5),
  (5, 506, 6), (5, 512, 7), (5, 514, 8), (5, 515, 9), (5, 520, 10), (5, 521, 11), (5, 522, 12), (5, 523, 13),
  (5, 524, 14), (5, 525, 15), (5, 526, 16), (5, 532, 17), (5, 101, 18), (5, 102, 19), (6, 507, 1), (6, 508, 2),
  (6, 509, 3), (6, 510, 4), (6, 511, 5), (7, 513, 1), (8, 516, 1), (8, 517, 2), (8, 518, 3), (8, 519, 4),
  (8, 527, 5), (8, 533, 6), (8, 534, 7), (8, 103, 8), (8, 104, 9), (8, 105, 10), (8, 106, 11), (9, 501, 1),
  (9, 502, 2), (9, 503, 3), (9, 504, 4), (9, 505, 5), (9, 506, 6), (9, 512, 7), (9, 514, 8), (9, 515, 9),
  (9, 528, 10), (9, 529, 11), (9, 530, 12), (9, 531, 13), (9, 532, 14), (9, 101, 15), (9, 102, 16), (10, 507, 1),
  (10, 508, 2), (10, 509, 3), (10, 510, 4), (10, 511, 5), (11, 513, 1), (12, 516, 1), (12, 517, 2), (12, 518, 3),
  (12, 519, 4), (12, 533, 5), (12, 534, 6), (12, 103, 7), (12, 104, 8), (12, 105, 9), (12, 106, 10), (13, 801, 1),
  (13, 802, 2), (13, 803, 3), (13, 806, 4), (13, 807, 5), (13, 808, 6), (13, 809, 7), (13, 810, 8), (13, 811, 9),
  (13, 812, 10), (13, 813, 11), (13, 814, 12), (13, 101, 13), (13, 102, 14), (14, 816, 1), (15, 804, 1), (15, 815, 2),
  (15, 817, 3), (15, 818, 4), (15, 819, 5), (15, 103, 6), (15, 104, 7), (15, 105, 8), (15, 106, 9), (16, 901, 1),
  (16, 902, 2), (16, 903, 3), (16, 904, 4), (17, 103, 1), (17, 104, 2), (17, 105, 3), (17, 106, 4), (18, 1001, 1),
  (18, 1002, 2), (18, 1003, 3), (18, 1004, 4), (18, 1006, 5), (18, 101, 6), (18, 102, 7), (19, 1005, 1), (20, 103, 1),
  (20, 104, 2), (20, 105, 3), (20, 106, 4), (21, 1101, 1), (21, 1103, 2), (21, 101, 3), (21, 102, 4), (22, 1102, 1),
  (23, 1104, 1), (23, 103, 2), (23, 104, 3), (23, 105, 4), (23, 106, 5), (24, 1201, 1), (24, 1202, 2), (24, 1203, 3),
  (24, 1204, 4), (25, 103, 1), (25, 104, 2), (25, 105, 3), (25, 106, 4), (26, 1401, 1), (26, 1402, 2), (26, 1403, 3),
  (26, 1404, 4), (26, 1405, 5), (26, 1406, 6), (26, 1409, 7), (26, 1410, 8), (26, 1413, 9), (26, 1414, 10), (27, 1415, 1),
  (27, 1416, 2), (27, 1417, 3), (27, 1418, 4), (27, 1419, 5), (27, 1420, 6), (27, 1421, 7), (27, 1422, 8), (27, 1423, 9),
  (27, 1424, 10), (27, 1425, 11), (27, 1426, 12), (28, 1411, 1), (28, 1412, 2), (29, 1407, 1), (29, 1408, 2), (29, 1427, 3),
  (29, 1428, 4), (29, 103, 5), (29, 104, 6), (29, 105, 7), (29, 106, 8), (30, 1301, 1), (30, 1303, 2), (30, 1304, 3),
  (30, 1305, 4), (30, 1306, 5), (30, 1308, 6), (30, 1309, 7), (30, 1312, 8), (30, 1313, 9), (31, 1307, 1), (31, 1310, 2),
  (31, 1311, 3), (31, 103, 4), (31, 104, 5), (31, 105, 6), (31, 106, 7), (32, 1301, 1), (32, 1302, 2), (32, 1303, 3),
  (32, 1304, 4), (32, 1305, 5), (32, 1306, 6), (32, 1308, 7), (32, 1309, 8), (32, 1312, 9), (32, 1313, 10), (33, 1307, 1),
  (33, 1310, 2), (33, 1311, 3), (33, 103, 4), (33, 104, 5), (33, 105, 6), (33, 106, 7), (34, 1701, 1), (34, 1702, 2),
  (34, 1704, 3), (34, 1705, 4), (34, 1706, 5), (34, 1707, 6), (34, 1708, 7), (34, 1709, 8), (34, 1710, 9), (34, 1711, 10),
  (34, 101, 11), (34, 102, 12), (35, 1703, 1), (36, 1712, 1), (36, 1713, 2), (36, 1714, 3), (36, 1715, 4), (36, 1716, 5),
  (36, 1717, 6), (36, 1718, 7), (36, 1719, 8), (36, 1720, 9), (36, 103, 10), (36, 104, 11), (36, 105, 12), (36, 106, 13),
  (37, 1801, 1), (37, 1802, 2), (37, 1803, 3), (37, 1804, 4), (37, 1805, 5), (37, 1806, 6), (37, 1807, 7), (37, 1810, 8),
  (37, 1811, 9), (37, 101, 10), (37, 102, 11), (38, 1809, 1), (39, 1808, 1), (39, 1812, 2), (39, 103, 3), (39, 104, 4),
  (39, 105, 5), (39, 106, 6), (40, 2001, 1), (40, 2002, 2), (40, 2003, 3), (40, 2004, 4), (40, 2005, 5), (40, 2006, 6),
  (41, 103, 1), (41, 104, 2), (41, 105, 3), (41, 106, 4), (42, 2101, 1), (42, 2102, 2), (42, 2103, 3), (42, 2104, 4),
  (42, 2105, 5), (42, 2106, 6), (42, 2107, 7), (42, 2108, 8), (42, 2109, 9), (42, 2110, 10), (42, 101, 11), (42, 102, 12),
  (43, 2111, 1), (44, 103, 1), (44, 104, 2), (44, 105, 3), (44, 106, 4), (45, 2201, 1), (45, 2202, 2), (45, 2203, 3),
  (46, 2204, 1), (46, 103, 2), (46, 104, 3), (46, 105, 4), (46, 106, 5), (47, 2301, 1), (47, 2302, 2), (47, 2303, 3),
  (47, 2304, 4), (47, 2305, 5), (47, 2306, 6), (47, 2307, 7), (47, 2308, 8), (47, 2309, 9), (47, 2311, 10), (47, 2312, 11),
  (47, 101, 12), (47, 102, 13), (48, 2313, 1), (49, 2310, 1), (49, 103, 2), (49, 104, 3), (49, 105, 4), (49, 106, 5),
  (50, 2401, 1), (50, 2402, 2), (50, 2403, 3), (50, 2405, 4), (50, 101, 5), (50, 102, 6), (51, 2404, 1), (52, 2406, 1),
  (52, 2407, 2), (52, 2408, 3), (52, 103, 4), (52, 104, 5), (52, 105, 6), (52, 106, 7);

INSERT INTO _list_view (object_id, name, scope, columns, layout, board_field_id, position, is_standard) VALUES
  (4, 'All', 'all', '[401, 403, 404, 407, 101]', 'table', NULL, 1, 1),
  (4, 'Mine', 'mine', '[401, 403, 404, 407, 101]', 'table', NULL, 2, 1),
  (4, 'Recently viewed', 'recent', '[401, 403, 404, 407, 101]', 'table', NULL, 3, 1),
  (6, 'All', 'all', '[532, 520, 521, 504, 101]', 'table', NULL, 1, 1),
  (6, 'Mine', 'mine', '[532, 520, 521, 504, 101]', 'table', NULL, 2, 1),
  (6, 'Recently viewed', 'recent', '[532, 520, 521, 504, 101]', 'table', NULL, 3, 1),
  (7, 'All', 'all', '[532, 528, 503, 504, 505, 101]', 'table', NULL, 1, 1),
  (7, 'Mine', 'mine', '[532, 528, 503, 504, 505, 101]', 'table', NULL, 2, 1),
  (7, 'Recently viewed', 'recent', '[532, 528, 503, 504, 505, 101]', 'table', NULL, 3, 1),
  (8, 'All', 'all', '[801, 802, 804, 803, 806, 101]', 'table', NULL, 1, 1),
  (8, 'Mine', 'mine', '[801, 802, 804, 803, 806, 101]', 'table', NULL, 2, 1),
  (8, 'Recently viewed', 'recent', '[801, 802, 804, 803, 806, 101]', 'table', NULL, 3, 1),
  (8, 'Board', 'all', '[801, 802, 804, 803, 806, 101]', 'board', 803, 4, 0),
  (9, 'All', 'all', '[902, 903, 904]', 'table', NULL, 1, 1),
  (9, 'Recently viewed', 'recent', '[902, 903, 904]', 'table', NULL, 3, 1),
  (10, 'All', 'all', '[1001, 1002, 1003, 1006]', 'table', NULL, 1, 1),
  (10, 'Mine', 'mine', '[1001, 1002, 1003, 1006]', 'table', NULL, 2, 1),
  (10, 'Recently viewed', 'recent', '[1001, 1002, 1003, 1006]', 'table', NULL, 3, 1),
  (11, 'All', 'all', '[1101, 1103, 1104]', 'table', NULL, 1, 1),
  (11, 'Mine', 'mine', '[1101, 1103, 1104]', 'table', NULL, 2, 1),
  (11, 'Recently viewed', 'recent', '[1101, 1103, 1104]', 'table', NULL, 3, 1),
  (12, 'All', 'all', '[1202, 1203, 1204]', 'table', NULL, 1, 1),
  (12, 'Recently viewed', 'recent', '[1202, 1203, 1204]', 'table', NULL, 3, 1),
  (14, 'All', 'all', '[1401, 1402, 1405, 1408, 1406]', 'table', NULL, 1, 1),
  (14, 'Recently viewed', 'recent', '[1401, 1402, 1405, 1408, 1406]', 'table', NULL, 3, 1),
  (15, 'All', 'all', '[1304, 1306, 1308, 1309, 1311]', 'table', NULL, 1, 1),
  (15, 'Recently viewed', 'recent', '[1304, 1306, 1308, 1309, 1311]', 'table', NULL, 3, 1),
  (16, 'All', 'all', '[1304, 1306, 1308, 1309, 1311]', 'table', NULL, 1, 1),
  (16, 'Recently viewed', 'recent', '[1304, 1306, 1308, 1309, 1311]', 'table', NULL, 3, 1),
  (17, 'All', 'all', '[1701, 1702, 1704, 1705, 1709, 101]', 'table', NULL, 1, 1),
  (17, 'Mine', 'mine', '[1701, 1702, 1704, 1705, 1709, 101]', 'table', NULL, 2, 1),
  (17, 'Recently viewed', 'recent', '[1701, 1702, 1704, 1705, 1709, 101]', 'table', NULL, 3, 1),
  (17, 'Board', 'all', '[1701, 1702, 1704, 1705, 1709, 101]', 'board', 1704, 4, 0),
  (18, 'All', 'all', '[1801, 1803, 1804, 1805, 1806, 1807, 101]', 'table', NULL, 1, 1),
  (18, 'Mine', 'mine', '[1801, 1803, 1804, 1805, 1806, 1807, 101]', 'table', NULL, 2, 1),
  (18, 'Recently viewed', 'recent', '[1801, 1803, 1804, 1805, 1806, 1807, 101]', 'table', NULL, 3, 1),
  (20, 'All', 'all', '[2001, 2002, 2003, 2004]', 'table', NULL, 1, 1),
  (20, 'Recently viewed', 'recent', '[2001, 2002, 2003, 2004]', 'table', NULL, 3, 1),
  (21, 'All', 'all', '[2101, 2103, 2104, 2106, 101]', 'table', NULL, 1, 1),
  (21, 'Mine', 'mine', '[2101, 2103, 2104, 2106, 101]', 'table', NULL, 2, 1),
  (21, 'Recently viewed', 'recent', '[2101, 2103, 2104, 2106, 101]', 'table', NULL, 3, 1),
  (22, 'All', 'all', '[2202, 2203, 2204]', 'table', NULL, 1, 1),
  (22, 'Recently viewed', 'recent', '[2202, 2203, 2204]', 'table', NULL, 3, 1),
  (23, 'All', 'all', '[2301, 2303, 2304, 2308, 2309, 101]', 'table', NULL, 1, 1),
  (23, 'Mine', 'mine', '[2301, 2303, 2304, 2308, 2309, 101]', 'table', NULL, 2, 1),
  (23, 'Recently viewed', 'recent', '[2301, 2303, 2304, 2308, 2309, 101]', 'table', NULL, 3, 1),
  (24, 'All', 'all', '[2401, 2403, 2405, 2406]', 'table', NULL, 1, 1),
  (24, 'Mine', 'mine', '[2401, 2403, 2405, 2406]', 'table', NULL, 2, 1),
  (24, 'Recently viewed', 'recent', '[2401, 2403, 2405, 2406]', 'table', NULL, 3, 1);

INSERT INTO _tab (app, object_id, position) VALUES
  ('sales', 6, 1), ('sales', 4, 2), ('sales', 7, 3), ('sales', 8, 4), ('sales', 18, 5), ('sales', 21, 6), ('sales', 10, 7), ('sales', 11, 8), ('sales', 14, 9), ('sales', 23, 10),
  ('service', 17, 1), ('service', 7, 2), ('service', 4, 3), ('service', 24, 4), ('service', 18, 5);

INSERT INTO object_access (role, object_id, can_create, can_read, can_edit, can_delete) VALUES
  ('manager', 4, 1, 1, 1, 1), ('manager', 6, 1, 1, 1, 1), ('manager', 7, 1, 1, 1, 1), ('manager', 8, 1, 1, 1, 1), ('manager', 10, 1, 1, 1, 1), ('manager', 11, 1, 1, 1, 1),
  ('manager', 17, 1, 1, 1, 1), ('manager', 18, 1, 1, 1, 1), ('manager', 21, 1, 1, 1, 1), ('manager', 23, 1, 1, 1, 1), ('manager', 24, 1, 1, 1, 1), ('sales', 4, 1, 1, 1, 0),
  ('sales', 6, 1, 1, 1, 1), ('sales', 7, 1, 1, 1, 0), ('sales', 8, 1, 1, 1, 1), ('sales', 10, 0, 1, 0, 0), ('sales', 11, 0, 1, 0, 0), ('sales', 18, 1, 1, 1, 1),
  ('sales', 21, 1, 1, 1, 0), ('sales', 23, 1, 1, 1, 1), ('sales', 24, 0, 1, 0, 0), ('support', 4, 0, 1, 1, 0), ('support', 7, 1, 1, 1, 0), ('support', 10, 0, 1, 0, 0),
  ('support', 17, 1, 1, 1, 0), ('support', 18, 1, 1, 1, 1), ('support', 23, 1, 1, 1, 1), ('support', 24, 1, 1, 1, 0), ('viewer', 4, 0, 1, 0, 0), ('viewer', 6, 0, 1, 0, 0),
  ('viewer', 7, 0, 1, 0, 0), ('viewer', 8, 0, 1, 0, 0), ('viewer', 10, 0, 1, 0, 0), ('viewer', 11, 0, 1, 0, 0), ('viewer', 17, 0, 1, 0, 0), ('viewer', 18, 0, 1, 0, 0),
  ('viewer', 21, 0, 1, 0, 0), ('viewer', 23, 0, 1, 0, 0), ('viewer', 24, 0, 1, 0, 0);

-- A pipeline for opportunities and one for cases, and the standard price book.
INSERT INTO pipeline (id, object_id, name, is_default) VALUES (1, 8, 'Sales', 1), (2, 17, 'Support', 1);
INSERT INTO stage (pipeline_id, name, position, category, probability, forecast_category) VALUES
  (1, 'Prospecting', 1, 'open', 10, 'pipeline'), (1, 'Qualification', 2, 'open', 20, 'pipeline'), (1, 'Needs Analysis', 3, 'open', 40, 'pipeline'),
  (1, 'Proposal/Price Quote', 4, 'open', 75, 'best_case'), (1, 'Negotiation/Review', 5, 'open', 90, 'commit'),
  (1, 'Closed Won', 6, 'won', 100, 'closed'), (1, 'Closed Lost', 7, 'lost', 0, 'omitted');
INSERT INTO stage (pipeline_id, name, position, category) VALUES
  (2, 'New', 1, 'new'), (2, 'Open', 2, 'open'), (2, 'Pending', 3, 'pending'), (2, 'On hold', 4, 'on_hold'), (2, 'Solved', 5, 'solved'), (2, 'Closed', 6, 'closed');
INSERT INTO record (id, object_id, name) VALUES (1, 11, 'Standard');
INSERT INTO price_book (id, name, is_standard) VALUES (1, 'Standard', 1);
INSERT INTO search (rowid, name, body) VALUES (1, 'Standard', '');

-- The ready-made flows, switched off: what other systems keep as separate kinds of rule. The
-- two that hand records round a team wait for the team to be chosen.
INSERT INTO email_template (id, name, object_id, subject, body) VALUES
  (1, 'Case received', 17, 'We have your request: case {{CaseNumber}}', 'Hello,

Thank you for writing. Your request is case {{CaseNumber}}, "{{Subject}}", and someone will answer you soon.');
INSERT INTO flow (id, name, object_id, template) VALUES
  (1, 'Lead assignment', 6, 'lead_assignment'), (2, 'Case assignment', 17, 'case_assignment'), (3, 'Reply to a new case', 17, 'case_reply'),
  (4, 'Escalate a case left waiting', 17, 'case_escalation'), (5, 'Large deal alert', 8, 'large_deal'), (6, 'Task on a stage change', 8, 'stage_task');
INSERT INTO flow_version (flow_id, number, trigger_kind, trigger_detail, criteria, steps) VALUES
  (1, 1, 'made', '{}', '', '[{"do":"assign"}]'),
  (2, 1, 'made', '{}', '', '[{"do":"assign"}]'),
  (3, 1, 'made', '{}', 'NOT(ISBLANK(Contact.Email))', '[{"do":"mail","template":1,"to":"Contact.Email"}]'),
  (4, 1, 'date_near', '{"field":"updated_at","days":-2,"hour":9}', 'NOT(IsClosed)',
    '[{"do":"set","values":{"priority":"High"}},{"do":"tell","owner":true,"message":"Case {{CaseNumber}} has waited two days: {{Subject}}"}]'),
  (5, 1, 'made_or_changed', '{}', 'Amount >= 100000 && (ISNEW() || ISCHANGED(Amount))', '[{"do":"tell","role":"manager","message":"{{Name}} is worth {{Amount}}."}]'),
  (6, 1, 'changed', '{}', 'ISCHANGED(StageName)',
    '[{"do":"create","object":"task","values":{"subject":"=\"Follow up: \" & TEXT(StageName)","what_id":"=Id","due_date":"=TODAY() + 2"}}]');
