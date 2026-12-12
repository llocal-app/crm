-- The files a mail arrived with, by name and size, so its thread can name each one: the files
-- themselves stay at Google or Microsoft unless the mail is saved to a record. ADD COLUMN
-- touches no row, which the item table, at millions of rows, needs.
ALTER TABLE item ADD COLUMN attached TEXT NOT NULL DEFAULT '[]';
