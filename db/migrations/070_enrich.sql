-- When a company's own AI agent last looked for an account's or a lead's company data on
-- public pages: a record it has looked for is not offered to it again for 30 days.
CREATE TABLE enrichment (
  record_id  INTEGER PRIMARY KEY REFERENCES record(id) ON DELETE CASCADE,
  tried_at   TEXT NOT NULL CHECK (tried_at IS strftime('%Y-%m-%dT%H:%M:%SZ', tried_at))
) STRICT;
