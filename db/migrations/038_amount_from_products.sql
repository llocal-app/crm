-- An opportunity's amount is its products' total while it has any, and may be typed only while
-- it has none. Manual Amount says which, and only the engine sets it.
UPDATE _field SET default_value = '1', is_read_only = 1 WHERE id = 805;
UPDATE opportunity SET has_manual_amount = NOT EXISTS (
  SELECT 1 FROM line_item l JOIN record r ON r.id = l.id WHERE l.opportunity_id = opportunity.id AND l.quote_id IS NULL AND r.deleted_at IS NULL);
UPDATE opportunity SET amount = (
  SELECT sum(l.total) FROM line_item l JOIN record r ON r.id = l.id WHERE l.opportunity_id = opportunity.id AND l.quote_id IS NULL AND r.deleted_at IS NULL)
WHERE has_manual_amount = 0;
