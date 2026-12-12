-- Service's bar is a support person's four places: Cases, Knowledge, Contacts and Accounts.
UPDATE _tab SET position = position + 1 WHERE app = 'service' AND object_id IN (SELECT id FROM _object WHERE name IN ('contact', 'account'));
INSERT INTO _tab (app, object_id, position) SELECT 'service', id, 2 FROM _object WHERE name = 'article';
