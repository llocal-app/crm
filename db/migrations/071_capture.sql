-- Activity capture: one decision before every automatic write of mail, a calendar's events and
-- Zoom's meetings. What is internal, never captured, or noise is never written; a stranger who
-- wrote first is held a fortnight, private to the person, until they file it, make a lead of
-- them, or say it is not sales.

-- The company's role addresses that are not sales (jobs@, careers@ ..), by the part before the @.
ALTER TABLE company ADD COLUMN capture_roles TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(capture_roles) AND json_type(capture_roles) = 'array');

-- Never capture: an address or *@domain, the company's (no person) or one person's own.
CREATE TABLE capture_rule (
  id          INTEGER PRIMARY KEY,
  user_id     INTEGER REFERENCES _user(id),
  pattern     TEXT NOT NULL CHECK (pattern = lower(pattern)),
  created_at  TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at))
) STRICT;
CREATE UNIQUE INDEX capture_rule_one ON capture_rule (coalesce(user_id, 0), pattern);
CREATE INDEX capture_rule_user ON capture_rule (user_id) WHERE user_id IS NOT NULL;

-- A person's own other addresses: mail between them and the company is internal.
CREATE TABLE user_address (
  address  TEXT PRIMARY KEY CHECK (address = lower(address)),
  user_id  INTEGER NOT NULL REFERENCES _user(id)
) STRICT, WITHOUT ROWID;
CREATE INDEX user_address_user ON user_address (user_id);

-- What a person said is not sales, and a private event's meeting: never captured again.
CREATE TABLE capture_gone (
  ref      TEXT PRIMARY KEY,
  gone_at  TEXT NOT NULL CHECK (gone_at IS strftime('%Y-%m-%dT%H:%M:%SZ', gone_at))
) STRICT, WITHOUT ROWID;

-- A thread from a stranger who wrote first waits here until then, then goes for good.
ALTER TABLE conversation ADD COLUMN held_until TEXT CHECK (held_until IS strftime('%Y-%m-%dT%H:%M:%SZ', held_until));
CREATE INDEX conversation_held ON conversation (held_until) WHERE held_until IS NOT NULL;
CREATE INDEX conversation_private ON conversation (private_user_id) WHERE private_user_id IS NOT NULL;

-- A Zoom guest known only by name, guessed to be a contact: shown with a question mark until confirmed.
ALTER TABLE participant ADD COLUMN guess_person_id INTEGER REFERENCES person(id) ON DELETE SET NULL;
CREATE INDEX participant_guess ON participant (guess_person_id) WHERE guess_person_id IS NOT NULL;

-- A finished Zoom meeting with no invite, no outside address and only guests by name: its host is asked.
CREATE TABLE zoom_ask (
  id          INTEGER PRIMARY KEY,
  uuid        TEXT NOT NULL UNIQUE,
  meeting     INTEGER NOT NULL,
  user_id     INTEGER NOT NULL REFERENCES _user(id),
  topic       TEXT NOT NULL DEFAULT '',
  start_at    TEXT NOT NULL CHECK (start_at IS strftime('%Y-%m-%dT%H:%M:%SZ', start_at)),
  minutes     INTEGER NOT NULL DEFAULT 0,
  guests      TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(guests)),
  asked_at    TEXT NOT NULL CHECK (asked_at IS strftime('%Y-%m-%dT%H:%M:%SZ', asked_at))
) STRICT;
CREATE INDEX zoom_ask_user ON zoom_ask (user_id);

-- An account can be switched off for capture; a vendor is, unless someone switches it on.
ALTER TABLE account ADD COLUMN can_capture INTEGER NOT NULL DEFAULT 1 CHECK (can_capture IN (0, 1));
INSERT INTO _field (id, object_id, name, column_name, alias, only_for_id, label, type, scale, lookup_object_id, on_delete, format, next_number,
  formula, formula_type, rollup_fn, rollup_object_id, default_value, is_required, is_unique, is_tracked, is_searchable, is_name, is_read_only) VALUES
  (423, 4, 'can_capture', 'can_capture', NULL, NULL, 'Capture Activity', 'checkbox', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, '1', 0, 0, 1, 0, 0, 0);
UPDATE _field SET help = 'Mail, meetings and events with this account’s people are kept on its records. A vendor’s are not, unless this is on.' WHERE id = 423;
INSERT INTO _section_field (section_id, field_id, position) VALUES (1, 423, 13);
UPDATE _picklist_value SET position = position + 1 WHERE field_id = 403 AND value = 'Other';
INSERT INTO _picklist_value (field_id, value, label, position, meaning, is_default) VALUES (403, 'Vendor', 'Vendor', 5, NULL, 0) ON CONFLICT DO NOTHING;
