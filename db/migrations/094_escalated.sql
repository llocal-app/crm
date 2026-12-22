-- Where a team's cases last went when they were escalated, for its next one to start with.
CREATE TABLE escalated (
  team_id  INTEGER PRIMARY KEY REFERENCES _group(id),
  project  TEXT NOT NULL,   -- by its key in the app that keeps the issues
  type     TEXT NOT NULL    -- and the type of issue, by its name there
) STRICT;
