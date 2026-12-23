-- What a flow is found by among many, and the names of the headers an address is sent, whose values are sealed with it.
ALTER TABLE flow    ADD COLUMN labels  TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(labels) AND json_type(labels) = 'array');
ALTER TABLE webhook ADD COLUMN headers TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(headers) AND json_type(headers) = 'array');
