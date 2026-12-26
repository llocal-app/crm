-- Whether the person has the pages light or dark: NULL is as their device says.
ALTER TABLE user_setting ADD COLUMN look TEXT CHECK (look IN ('light', 'dark'));
