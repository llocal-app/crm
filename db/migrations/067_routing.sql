-- Routing: skills (kinds of them, each with its values), who holds each, the rules that give a
-- case its skills, the skills each case needs, the cases that wait in a team's queue for someone
-- who can take them, how many open cases a person takes at once, and the team a person's queue
-- shows. A case's history says what routing did, as a routing line: the event list is held by
-- triggers, so they are made again.
CREATE TABLE skill_type (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL UNIQUE,
  position    INTEGER NOT NULL DEFAULT 0,
  is_active   INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at))
) STRICT;

CREATE TABLE skill (
  id             INTEGER PRIMARY KEY,
  skill_type_id  INTEGER NOT NULL REFERENCES skill_type(id),
  name           TEXT NOT NULL,
  position       INTEGER NOT NULL DEFAULT 0,
  is_active      INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  created_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  UNIQUE (skill_type_id, name)
) STRICT;

CREATE TABLE user_skill (
  user_id   INTEGER NOT NULL REFERENCES _user(id),
  skill_id  INTEGER NOT NULL REFERENCES skill(id),
  PRIMARY KEY (user_id, skill_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX user_skill_skill ON user_skill (skill_id, user_id);

CREATE TABLE routing_rule (
  id          INTEGER PRIMARY KEY,
  name        TEXT NOT NULL UNIQUE,
  criteria    TEXT NOT NULL,
  skills      TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(skills) AND json_type(skills) = 'array'),
  position    INTEGER NOT NULL DEFAULT 0,
  is_active   INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  created_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  created_by  INTEGER REFERENCES _user(id),
  updated_at  TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at))
) STRICT;

CREATE TABLE case_skill (
  case_id   INTEGER NOT NULL REFERENCES support_case(id) ON DELETE CASCADE,
  skill_id  INTEGER NOT NULL REFERENCES skill(id),
  rule_id   INTEGER REFERENCES routing_rule(id) ON DELETE SET NULL,
  drop_at   TEXT CHECK (drop_at IS strftime('%Y-%m-%dT%H:%M:%SZ', drop_at)),
  PRIMARY KEY (case_id, skill_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX case_skill_skill ON case_skill (skill_id);
CREATE INDEX case_skill_rule  ON case_skill (rule_id) WHERE rule_id IS NOT NULL;
CREATE INDEX case_skill_drop  ON case_skill (drop_at) WHERE drop_at IS NOT NULL;

CREATE TABLE case_wait (
  case_id   INTEGER PRIMARY KEY REFERENCES support_case(id) ON DELETE CASCADE,
  team_id   INTEGER NOT NULL REFERENCES _group(id),
  how       TEXT NOT NULL DEFAULT 'turn' CHECK (how IN ('turn', 'fewest')),
  flow_id   INTEGER REFERENCES flow(id) ON DELETE SET NULL,
  form_id   INTEGER REFERENCES form(id) ON DELETE SET NULL,
  mailbox_id INTEGER REFERENCES mailbox(id) ON DELETE SET NULL,
  reason    TEXT NOT NULL CHECK (reason IN ('skills', 'full', 'away', 'nobody')),
  lacking   TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(lacking) AND json_type(lacking) = 'array'),
  since_at  TEXT NOT NULL CHECK (since_at IS strftime('%Y-%m-%dT%H:%M:%SZ', since_at))
) STRICT;
CREATE INDEX case_wait_flow ON case_wait (flow_id) WHERE flow_id IS NOT NULL;
CREATE INDEX case_wait_form ON case_wait (form_id) WHERE form_id IS NOT NULL;
CREATE INDEX case_wait_mailbox ON case_wait (mailbox_id) WHERE mailbox_id IS NOT NULL;
CREATE INDEX case_wait_since ON case_wait (since_at);

ALTER TABLE mailbox ADD COLUMN give_out TEXT CHECK (give_out IN ('turn', 'fewest'));
ALTER TABLE mailbox ADD COLUMN turn_id INTEGER REFERENCES _user(id) ON DELETE SET NULL;
CREATE INDEX mailbox_turn ON mailbox (turn_id) WHERE turn_id IS NOT NULL;

ALTER TABLE user_setting ADD COLUMN most_open INTEGER CHECK (most_open > 0);
ALTER TABLE user_setting ADD COLUMN queue_team_id INTEGER REFERENCES _group(id);

DROP TRIGGER field_history_values;
DROP TRIGGER field_history_values_changed;
CREATE TRIGGER field_history_values BEFORE INSERT ON field_history
  WHEN NEW.event NOT IN ('changed', 'deleted', 'restored', 'converted', 'merged', 'unmerged', 'approval', 'meeting', 'routing')
  BEGIN SELECT RAISE(ABORT, 'field_history: an event that is not allowed'); END;
CREATE TRIGGER field_history_values_changed BEFORE UPDATE OF event ON field_history
  WHEN NEW.event NOT IN ('changed', 'deleted', 'restored', 'converted', 'merged', 'unmerged', 'approval', 'meeting', 'routing')
  BEGIN SELECT RAISE(ABORT, 'field_history: an event that is not allowed'); END;
