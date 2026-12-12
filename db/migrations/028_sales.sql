-- Sales: the terms every new quote starts with, written once in Setup's Company; and how many
-- days a deal may sit in a stage unchanged before it is marked stalled there (none: 14).
ALTER TABLE company ADD COLUMN quote_terms TEXT NOT NULL DEFAULT '';
ALTER TABLE stage ADD COLUMN stall_days INTEGER CHECK (stall_days BETWEEN 1 AND 365);
