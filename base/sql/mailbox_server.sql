-- A mailbox opened with a password may write as an address that has a sending server of its own.
ALTER TABLE mailbox_address ADD COLUMN server BLOB;                      -- sealed: that server, its user and its key. NULL: the mailbox's own
ALTER TABLE mailbox_address ADD COLUMN error TEXT NOT NULL DEFAULT '';   -- why that server would not take the key: nothing goes out through it until it has another
