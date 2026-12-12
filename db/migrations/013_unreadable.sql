-- Held mail: a message the desk could not take is held as unreadable with why; past a day's
-- share, a held mail keeps no words (is_cut); and the attachments a held mail could not keep
-- are named, so releasing it says so.
PRAGMA legacy_alter_table = ON;
ALTER TABLE suspended_mail RENAME TO suspended_mail_was;
DROP INDEX suspended_mail_mailbox;
CREATE TABLE suspended_mail (
  id            INTEGER PRIMARY KEY,
  mailbox_id    INTEGER NOT NULL REFERENCES mailbox(id),
  cause         TEXT NOT NULL CHECK (cause IN ('blocked', 'automatic', 'loop', 'too_many', 'unreadable')),
  reason        TEXT NOT NULL DEFAULT '',   -- unreadable: why the desk could not take it
  from_address  TEXT NOT NULL,
  from_name     TEXT NOT NULL DEFAULT '',
  subject       TEXT NOT NULL DEFAULT '',
  body          TEXT NOT NULL DEFAULT '',
  is_cut        INTEGER NOT NULL DEFAULT 0 CHECK (is_cut IN (0, 1)),   -- held past the mailbox's share for a day: its words were not kept
  dropped       TEXT NOT NULL DEFAULT '',   -- the names of the attachments it came with, one a line, which held mail does not keep
  ref           TEXT,                       -- its key, so that releasing it makes the item it would have been
  reply_to_ref  TEXT,
  url           TEXT,
  received_at   TEXT NOT NULL CHECK (received_at IS strftime('%Y-%m-%dT%H:%M:%SZ', received_at))
) STRICT;
INSERT INTO suspended_mail (id, mailbox_id, cause, from_address, from_name, subject, body, ref, reply_to_ref, url, received_at)
  SELECT id, mailbox_id, cause, from_address, from_name, subject, body, ref, reply_to_ref, url, received_at FROM suspended_mail_was;
DROP TABLE suspended_mail_was;
CREATE INDEX suspended_mail_mailbox ON suspended_mail (mailbox_id, received_at);
PRAGMA legacy_alter_table = OFF;
