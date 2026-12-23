-- What splits the CSV files a person takes out: NULL is what their language's decimal mark leaves free.
ALTER TABLE user_setting ADD COLUMN csv_separator TEXT CHECK (csv_separator IN (',', ';'));
