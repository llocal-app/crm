-- Other languages and places. The company's own language and those it offers its people and
-- its customers, the day its week starts, and a person's own choice of language. The company's
-- currency, time zone and fiscal year are already its own; a person's place is their language.
ALTER TABLE company ADD COLUMN language TEXT NOT NULL DEFAULT 'en';    -- BCP 47: what a reader whose browser asks for nothing offered gets
ALTER TABLE company ADD COLUMN languages TEXT NOT NULL DEFAULT '["en"]' CHECK (json_valid(languages) AND json_type(languages) = 'array');   -- offered to people and customers; the person's menu lists them when there is more than one
ALTER TABLE company ADD COLUMN week_start INTEGER CHECK (week_start BETWEEN 1 AND 7);   -- 1 Monday to 7 Sunday; NULL: as the reader's language has it
ALTER TABLE user_setting ADD COLUMN language TEXT;   -- NULL: the browser's, where the company offers it, else the company's
