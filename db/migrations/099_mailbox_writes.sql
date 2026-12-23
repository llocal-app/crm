-- A mailbox that ends goes on being its person's: which address a letter goes from is as it was once it is connected again.
-- The key of an address's own server is forgotten with it, and an empty one says that it must be given again.
DROP TRIGGER connection_ended;
CREATE TRIGGER connection_ended AFTER UPDATE OF state ON connection WHEN NEW.state = 'disconnected' BEGIN
  UPDATE mailbox SET is_active = 0 WHERE connection_id = NEW.id;
  UPDATE mailbox_address SET server = x'' WHERE server IS NOT NULL AND mailbox_id IN (SELECT id FROM mailbox WHERE connection_id = NEW.id);
END;
