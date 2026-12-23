-- What a flow is found by among many.
ALTER TABLE flow ADD COLUMN labels TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(labels) AND json_type(labels) = 'array');
