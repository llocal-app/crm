-- A mailbox opened with a password may write as an address that has a sending server of its own.
ALTER TABLE mailbox_address ADD COLUMN server BLOB;                      -- sealed: that server, its user and its key. NULL: the mailbox's own
ALTER TABLE mailbox_address ADD COLUMN error TEXT NOT NULL DEFAULT '';   -- why that server would not take the key: nothing goes out through it until it has another

-- However a connection ends, its mailboxes stop and no key of theirs is kept.
CREATE TRIGGER connection_ended AFTER UPDATE OF state ON connection WHEN NEW.state = 'disconnected' BEGIN
  UPDATE mailbox SET is_active = 0 WHERE connection_id = NEW.id;
  DELETE FROM mailbox_address WHERE server IS NOT NULL AND mailbox_id IN (SELECT id FROM mailbox WHERE connection_id = NEW.id);
  UPDATE mailbox_address SET is_default = address = (SELECT address FROM mailbox WHERE id = mailbox_id) WHERE mailbox_id IN (SELECT id FROM mailbox WHERE connection_id = NEW.id);
END;

-- Somebody who leaves takes their own mailboxes with them.
CREATE TRIGGER user_left AFTER UPDATE OF gone_at ON _user WHEN NEW.gone_at IS NOT NULL BEGIN
  UPDATE connection SET state = 'disconnected', token = NULL, disconnected_at = NEW.gone_at, error = ''
    WHERE state <> 'disconnected' AND id IN (SELECT connection_id FROM mailbox WHERE kind = 'personal' AND user_id = NEW.id);
END;
UPDATE _user SET gone_at = gone_at WHERE gone_at IS NOT NULL;
