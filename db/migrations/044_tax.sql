-- A quote's tax is the company's rate on its lines, worked out, never typed, to the currency's
-- smallest unit, half up (to the cent): a customer that is exempt pays none, and nor does a line
-- that is. The rate is kept in hundredths of a percent (881 is 8.81%), and a quote keeps the rate
-- it was taxed at.
-- A quote is taxed again when its lines' total moves, when a line or its customer turns exempt
-- or back, and, while it is a draft, when the rate changes: what was sent stays as it was sent.
ALTER TABLE company ADD COLUMN tax_rate INTEGER NOT NULL DEFAULT 0 CHECK (tax_rate BETWEEN 0 AND 10000);
ALTER TABLE account ADD COLUMN is_tax_exempt INTEGER NOT NULL DEFAULT 0 CHECK (is_tax_exempt IN (0, 1));
ALTER TABLE line_item ADD COLUMN is_tax_exempt INTEGER NOT NULL DEFAULT 0 CHECK (is_tax_exempt IN (0, 1));
ALTER TABLE quote ADD COLUMN tax_rate REAL NOT NULL DEFAULT 0 CHECK (tax_rate BETWEEN 0 AND 100);
INSERT INTO _field (id, object_id, name, column_name, alias, only_for_id, label, type, scale, lookup_object_id, on_delete, format, next_number,
  formula, formula_type, rollup_fn, rollup_object_id, default_value, is_required, is_unique, is_tracked, is_searchable, is_name, is_read_only) VALUES
  (422, 4, 'is_tax_exempt', 'is_tax_exempt', NULL, NULL, 'Tax Exempt', 'checkbox', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, '0', 0, 0, 1, 0, 0, 0),
  (1314, 13, 'is_tax_exempt', 'is_tax_exempt', NULL, NULL, 'Tax Exempt', 'checkbox', NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, '0', 0, 0, 0, 0, 0, 0),
  (1429, 14, 'tax_rate', 'tax_rate', NULL, NULL, 'Tax Rate', 'percent', 2, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, 0, 0, 0, 0, 0, 1);
UPDATE _field SET is_read_only = 1, help = 'The company’s rate on the lines that are taxed; none when the customer is exempt.' WHERE id = 1409;

CREATE VIEW quote_tax AS
SELECT q.id, iif(coalesce(a.is_tax_exempt, 0), 0, c.tax_rate / 100.0) AS rate,
  iif(coalesce(a.is_tax_exempt, 0), 0, CAST(round(c.tax_rate * coalesce((
    SELECT sum(l.total) FROM line_item l JOIN record r ON r.id = l.id WHERE l.quote_id = q.id AND r.deleted_at IS NULL AND l.is_tax_exempt = 0), 0)
    / 10000.0) AS INTEGER)) AS tax
FROM quote q JOIN opportunity o ON o.id = q.opportunity_id LEFT JOIN account a ON a.id = o.account_id, company c;

CREATE TRIGGER quote_taxed AFTER UPDATE OF total ON quote BEGIN
  UPDATE quote SET (tax, tax_rate) = (SELECT tax, rate FROM quote_tax WHERE id = NEW.id) WHERE id = NEW.id;
END;
CREATE TRIGGER quote_line_taxed AFTER UPDATE OF is_tax_exempt ON line_item WHEN NEW.quote_id IS NOT NULL BEGIN
  UPDATE quote SET (tax, tax_rate) = (SELECT tax, rate FROM quote_tax WHERE id = NEW.quote_id) WHERE id = NEW.quote_id;
END;
CREATE TRIGGER quote_customer_taxed AFTER UPDATE OF is_tax_exempt ON account BEGIN
  UPDATE quote SET (tax, tax_rate) = (SELECT t.tax, t.rate FROM quote_tax t WHERE t.id = quote.id)
  WHERE status NOT IN ('Accepted', 'Declined') AND opportunity_id IN (SELECT id FROM opportunity WHERE account_id = NEW.id);
END;
CREATE TRIGGER quote_rate_taxed AFTER UPDATE OF tax_rate ON company BEGIN
  UPDATE quote SET (tax, tax_rate) = (SELECT t.tax, t.rate FROM quote_tax t WHERE t.id = quote.id) WHERE status = 'Draft';
END;

-- A quote is known by what it asks for: its list and its head show the grand total, tax included.
UPDATE _list_view SET columns = replace(columns, ', 1408,', ', 1428,') WHERE object_id = 14 AND columns LIKE '%, 1408,%';
