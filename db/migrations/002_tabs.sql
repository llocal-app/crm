-- An app's bar holds the places its people open every day; every other object waits under
-- More. Sales: Leads, Accounts, Contacts, Opportunities, Tasks. Service: Cases, Contacts,
-- Accounts.
DELETE FROM _tab WHERE app = 'sales' AND object_id IN (SELECT id FROM _object WHERE name IN ('campaign', 'product', 'price_book', 'quote', 'event'));
DELETE FROM _tab WHERE app = 'service' AND object_id IN (SELECT id FROM _object WHERE name IN ('article', 'task'));
