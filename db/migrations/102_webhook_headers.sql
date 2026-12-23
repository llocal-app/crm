-- The names of the headers an address is sent. Their values are sealed with it.
ALTER TABLE webhook ADD COLUMN headers TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(headers) AND json_type(headers) = 'array');
