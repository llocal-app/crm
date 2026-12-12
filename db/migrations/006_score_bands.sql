-- Where a lead's score turns Warm and Hot is the company's to set, in Setup's Lead scoring.
ALTER TABLE company ADD COLUMN score_warm INTEGER NOT NULL DEFAULT 40;
ALTER TABLE company ADD COLUMN score_hot INTEGER NOT NULL DEFAULT 70;
