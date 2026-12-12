-- Prospecting by the company's own AI agent. The playbook every rep's agent writes from: what
-- the company sells, to whom, the problems it solves, its proof, its tone and what is never
-- said. An Admin writes it, or an agent drafts it and an Admin approves; the one in use is the
-- newest approved, and at most one draft waits.
CREATE TABLE playbook (
  id               INTEGER PRIMARY KEY,
  sells            TEXT NOT NULL DEFAULT '',
  buyers           TEXT NOT NULL DEFAULT '',
  problems         TEXT NOT NULL DEFAULT '',
  proof            TEXT NOT NULL DEFAULT '',
  tone             TEXT NOT NULL DEFAULT '',
  never            TEXT NOT NULL DEFAULT '',
  sources          TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(sources)),
  written_by       INTEGER REFERENCES _user(id),
  written_through  TEXT,
  written_at       TEXT NOT NULL CHECK (written_at IS strftime('%Y-%m-%dT%H:%M:%SZ', written_at)),
  approved_by      INTEGER REFERENCES _user(id),
  approved_at      TEXT CHECK (approved_at IS strftime('%Y-%m-%dT%H:%M:%SZ', approved_at))
) STRICT;
CREATE UNIQUE INDEX playbook_waiting ON playbook (coalesce(approved_at, '')) WHERE approved_at IS NULL;

-- Each person a rep's agent works: researching, a draft waiting for the rep, sent, discarded,
-- or skipped with why; its research, the pages it read, and the mail it wrote. A draft held as
-- the first step of a sequence holds its enrolment, which starts only when the rep sends it.
CREATE TABLE prospect (
  id            INTEGER PRIMARY KEY,
  person_id     INTEGER NOT NULL REFERENCES person(id) ON DELETE CASCADE,
  user_id       INTEGER NOT NULL REFERENCES _user(id),
  state         TEXT NOT NULL DEFAULT 'researching' CHECK (state IN ('researching', 'waiting', 'sent', 'discarded', 'skipped')),
  cue           TEXT CHECK (cue IN ('waiting', 'form', 'booked', 'quote', 'replied', 'stalled', 'new_at_account', 'untouched', 'quiet')),
  why           TEXT NOT NULL DEFAULT '',
  found         TEXT NOT NULL DEFAULT '',
  sources       TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(sources)),
  subject       TEXT NOT NULL DEFAULT '',
  body          TEXT NOT NULL DEFAULT '',
  language      TEXT NOT NULL DEFAULT 'en',
  reply_to_id   INTEGER REFERENCES item(id) ON DELETE SET NULL,
  enrolment_id  INTEGER REFERENCES enrolment(id) ON DELETE SET NULL,
  through       TEXT,
  created_at    TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  updated_at    TEXT NOT NULL CHECK (updated_at IS strftime('%Y-%m-%dT%H:%M:%SZ', updated_at)),
  decided_at    TEXT CHECK (decided_at IS strftime('%Y-%m-%dT%H:%M:%SZ', decided_at))
) STRICT;
CREATE UNIQUE INDEX prospect_open ON prospect (person_id) WHERE state IN ('researching', 'waiting');
CREATE INDEX prospect_person    ON prospect (person_id, created_at);
CREATE INDEX prospect_user      ON prospect (user_id, updated_at);
CREATE INDEX prospect_reply_to  ON prospect (reply_to_id) WHERE reply_to_id IS NOT NULL;
CREATE INDEX prospect_enrolment ON prospect (enrolment_id) WHERE enrolment_id IS NOT NULL;
