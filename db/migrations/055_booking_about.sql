-- What a booking page says about its meeting to a stranger choosing a time: a line or two of
-- what to expect, and where it happens when it is in person (an address, a site). ADD COLUMN
-- touches no row.
ALTER TABLE booking_page ADD COLUMN about TEXT NOT NULL DEFAULT '';
ALTER TABLE booking_page ADD COLUMN place TEXT NOT NULL DEFAULT '';
