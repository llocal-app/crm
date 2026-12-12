-- Mail and calendar through a company's own Google or Microsoft app: the sign-in a person
-- starts and only they finish; the thread a conversation is at its mailbox, so a reply read
-- later joins it; and the senders nobody
-- knows at a known account's domain, offered as contacts.
CREATE TABLE connect_state (
  id          INTEGER PRIMARY KEY,
  state_hash  TEXT NOT NULL UNIQUE,         -- SHA-256 of the state sent to Google or Microsoft; the state itself is never kept
  user_id     INTEGER NOT NULL REFERENCES _user(id),   -- who started it: only they finish it
  kind        TEXT NOT NULL CHECK (kind IN ('google', 'microsoft')),
  mailbox     TEXT NOT NULL CHECK (mailbox IN ('personal', 'support', 'test')),   -- what it connects; test: the Admin's Test of the app
  team_id     INTEGER REFERENCES _group(id),   -- support: the team its cases go to
  verifier    TEXT NOT NULL DEFAULT '',     -- PKCE's verifier, for Microsoft: useless without the code only the person's browser is given
  created_at  TEXT NOT NULL CHECK (created_at IS strftime('%Y-%m-%dT%H:%M:%SZ', created_at)),
  used_at     TEXT CHECK (used_at IS strftime('%Y-%m-%dT%H:%M:%SZ', used_at))
) STRICT;
CREATE INDEX connect_state_user ON connect_state (user_id);
CREATE INDEX connect_state_team ON connect_state (team_id) WHERE team_id IS NOT NULL;

ALTER TABLE conversation ADD COLUMN thread_ref TEXT;   -- its thread at the mailbox it was read from: 'gmail:<thread id>', 'graph:<conversation id>'
CREATE INDEX conversation_thread ON conversation (thread_ref) WHERE thread_ref IS NOT NULL;

CREATE TABLE contact_offer (            -- a sender nobody knows, at a known account's domain: offered as a contact
  endpoint_id   INTEGER PRIMARY KEY REFERENCES endpoint(id) ON DELETE CASCADE,
  account_id    INTEGER NOT NULL REFERENCES account(id) ON DELETE CASCADE,
  user_id       INTEGER REFERENCES _user(id),   -- whose mailbox it was seen in
  seen_at       TEXT NOT NULL CHECK (seen_at IS strftime('%Y-%m-%dT%H:%M:%SZ', seen_at)),
  dismissed_at  TEXT CHECK (dismissed_at IS strftime('%Y-%m-%dT%H:%M:%SZ', dismissed_at))
) STRICT;
CREATE INDEX contact_offer_account ON contact_offer (account_id);
CREATE INDEX contact_offer_user    ON contact_offer (user_id) WHERE user_id IS NOT NULL;
