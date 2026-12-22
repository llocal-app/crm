-- kit: foreign_key_check=enrolment,enrolment_step,outbox,prospect
-- A sequence stops when the address it sends from becomes a support mailbox, and says so. Why one
-- stopped is a check of the table's, so the table is made again with its rows.
PRAGMA legacy_alter_table = ON;
ALTER TABLE enrolment RENAME TO enrolment_was;
CREATE TABLE enrolment (
  id               INTEGER PRIMARY KEY,
  sequence_id      INTEGER NOT NULL REFERENCES sequence(id) ON DELETE CASCADE,
  person_id        INTEGER NOT NULL REFERENCES person(id) ON DELETE CASCADE,
  user_id          INTEGER NOT NULL REFERENCES _user(id),       -- who enrolled them; mail goes from their mailbox
  mailbox_id       INTEGER REFERENCES mailbox(id),
  conversation_id  INTEGER REFERENCES conversation(id) ON DELETE SET NULL,   -- the thread its mail is in
  state            TEXT NOT NULL DEFAULT 'active' CHECK (state IN ('active', 'finished', 'stopped')),
  stop_reason      TEXT CHECK (stop_reason IN ('replied', 'bounced', 'booked', 'unsubscribed', 'by_hand', 'support_mailbox')),
  next_step_id     INTEGER REFERENCES sequence_step(id) ON DELETE SET NULL,
  next_at          TEXT CHECK (next_at IS strftime('%Y-%m-%dT%H:%M:%SZ', next_at)),   -- when the next step is due
  enrolled_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%SZ', 'now')) CHECK (enrolled_at IS strftime('%Y-%m-%dT%H:%M:%SZ', enrolled_at)),
  ended_at         TEXT CHECK (ended_at IS strftime('%Y-%m-%dT%H:%M:%SZ', ended_at))
) STRICT;
INSERT INTO enrolment (id, sequence_id, person_id, user_id, mailbox_id, conversation_id, state, stop_reason, next_step_id, next_at, enrolled_at, ended_at)
  SELECT id, sequence_id, person_id, user_id, mailbox_id, conversation_id, state, stop_reason, next_step_id, next_at, enrolled_at, ended_at FROM enrolment_was;
DROP TABLE enrolment_was;
PRAGMA legacy_alter_table = OFF;
CREATE UNIQUE INDEX enrolment_active ON enrolment (sequence_id, person_id) WHERE state = 'active';
CREATE INDEX enrolment_sequence     ON enrolment (sequence_id);
CREATE INDEX enrolment_person       ON enrolment (person_id);
CREATE INDEX enrolment_conversation ON enrolment (conversation_id) WHERE conversation_id IS NOT NULL;
CREATE INDEX enrolment_next_step    ON enrolment (next_step_id) WHERE next_step_id IS NOT NULL;
CREATE INDEX enrolment_due          ON enrolment (next_at) WHERE state = 'active';
CREATE INDEX enrolment_mailbox      ON enrolment (mailbox_id) WHERE mailbox_id IS NOT NULL;
