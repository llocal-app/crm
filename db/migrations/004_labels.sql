-- Each label an admin sees is its object's alone. A line of an opportunity is an Opportunity
-- Product, beside the Product it is of; when a deal or a case closed, and when a lead was
-- converted, is "Closed At" and "Converted At", beside the checkbox that says it did.
UPDATE _object SET label = 'Opportunity Product', plural_label = 'Opportunity Products' WHERE name = 'opportunity_line_item';
UPDATE _field SET label = 'Closed At' WHERE name = 'closed_at' AND object_id IN (SELECT id FROM _object WHERE name IN ('opportunity', 'case'));
UPDATE _field SET label = 'Converted At' WHERE name = 'converted_at' AND object_id = (SELECT id FROM _object WHERE name = 'person');
