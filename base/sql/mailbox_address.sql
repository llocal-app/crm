-- What a mailbox may write as, which of them a letter goes from, and the id a message was written with.
CREATE TABLE mailbox_address (
  mailbox_id  INTEGER NOT NULL REFERENCES mailbox(id) ON DELETE CASCADE,
  address     TEXT NOT NULL CHECK (address = lower(address)),
  name        TEXT NOT NULL DEFAULT '',   -- what its system puts beside it
  is_default  INTEGER NOT NULL DEFAULT 0 CHECK (is_default IN (0, 1)),
  PRIMARY KEY (mailbox_id, address)
) STRICT, WITHOUT ROWID;
INSERT INTO mailbox_address (mailbox_id, address, is_default) SELECT id, address, 1 FROM mailbox;
CREATE TRIGGER mailbox_own AFTER INSERT ON mailbox
  BEGIN INSERT INTO mailbox_address (mailbox_id, address, is_default) VALUES (NEW.id, NEW.address, 1); END;

ALTER TABLE outbox ADD COLUMN from_address TEXT;   -- one of its mailbox's. NULL: the mailbox's own
ALTER TABLE item ADD COLUMN first_key INTEGER;     -- the key of the id it was written with, where it left under another: an answer may name either
CREATE INDEX item_first ON item (first_key) WHERE first_key IS NOT NULL;
